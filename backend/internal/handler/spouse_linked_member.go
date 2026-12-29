package handler

import (
	"database/sql"
	"strings"

	dbpkg "familytree/internal/db"
)

// 配偶记录与族内成员记录是同一个人时的关联（上门女婿 / 族内女儿外嫁等）：
// 导入配偶列时只在 spouses 表建一条只有姓名的配偶记录，而本人在 members 表
// 另有一条信息完整的成员记录。spouses.linked_member_id 指向本人成员记录，
// 由互证规则读时归一（不启动回填、不改老数据，规则唯一实现
// 在 db/spouse_link.go：姓名一致 + 互为对方配偶记录或子女父母互证，
// 唯一候选才认定，防同名误合并）。
//
// 配偶详情页据此用成员记录补齐空字段显示、带回子女（子女的生父/生母可能
// 指向成员记录 father_id/mother_id，而不是 mother_spouse_id）。

// spouseChild 配偶详情页子女栏的最小字段集（不带电话/DNA 等敏感字段）
type spouseChild struct {
	ID             int64  `json:"id"`
	Surname        string `json:"surname"`
	GivenName      string `json:"given_name"`
	Name           string `json:"name"`
	Gender         int    `json:"gender"`
	Generation     int    `json:"generation"`
	FatherID       int64  `json:"father_id"`
	MotherID       int64  `json:"mother_id"`
	MotherSpouseID int64  `json:"mother_spouse_id"`
	// 归属口径：explicit=生母记录明确指向本配偶/关联成员；
	// inferred=未记生母、按所属成员唯一配偶推定（单配偶家庭）。
	Attribution string `json:"attribution"`
	// 过继关系（相对本配偶）：嗣父/嗣母/养父/养母/义父/义母…；亲生为空
	AdoptKind string `json:"adopt_kind,omitempty"`
	// 养/义/嗣子女的生父母名字（与成员详情子女栏同口径一并显示）
	BirthFatherName string `json:"birth_father_name,omitempty"`
	BirthMotherName string `json:"birth_mother_name,omitempty"`
	// 子女的配偶（儿媳/女婿）：夫妻互链一环，点进其配偶页
	Spouses []spouseRelationPerson `json:"spouses"`
}

// spouseRelationPerson 配偶页关联关系中的一个人（配偶成员/公婆/岳父母）。
// Kind=member 跳成员页，Kind=spouse 跳配偶页（母亲只有配偶记录时）。
type spouseRelationPerson struct {
	ID         int64  `json:"id"`
	Kind       string `json:"kind"`  // member / spouse
	Label      string `json:"label"` // 丈夫/妻子/公公/婆婆/岳父/岳母…
	Name       string `json:"name"`
	Gender     int    `json:"gender"`
	Generation int    `json:"generation"`
	Note       string `json:"note,omitempty"` // 如「唯一配偶推定」
}

// spouseDetailResponse GET /api/spouses/:id 的响应：配偶记录本身（含
// linked_member_id）+ 关联成员姓名/性别 + 子女。filled_fields 是本次用
// 成员记录补齐的字段名，前端编辑配偶记录时据此还原空值，避免把补齐值
// 写回 spouses 表造成双份数据。
type spouseDetailResponse struct {
	Spouse
	LinkedMemberName string        `json:"linked_member_name"` // 关联成员姓名
	Gender           int           `json:"gender"`             // 关联成员性别（1 男 / 2 女，0 = 未认定）
	FilledFields     []string      `json:"filled_fields"`      // 用成员记录补齐显示的字段
	Children         []spouseChild `json:"children"`           // 该配偶与所属成员的子女
	// 关联关系：谱外配偶本人只有姓名，关系全靠这几项撑起页面——
	// 配偶成员（丈夫/妻子）、其父母（公婆/岳父母），均可跳转。
	OwnerMember  *spouseRelationPerson  `json:"owner_member"`  // 所属成员（丈夫/妻子）
	OwnerParents []spouseRelationPerson `json:"owner_parents"` // 所属成员的父母（公婆/岳父母）
	// 已关联族内成员时本人的父母/兄弟姐妹（与成员页一致；如某甲妻页父某父、母赵氏）
	LinkedParents  []spouseRelationPerson `json:"linked_parents"`
	LinkedSiblings []spouseRelationPerson `json:"linked_siblings"`
	// 所属成员多位配偶时未记生母的子女：不硬分给某一位，单列待核定。
	ChildrenMotherUnrecorded []spouseChild `json:"children_mother_unrecorded"`
}

// normalizeSpouseLinks 读取归一：把互证推导的关联成员填进响应（不写库）。
func normalizeSpouseLinks(db *sql.DB, list []Spouse) {
	if len(list) == 0 {
		return
	}
	resolved := dbpkg.ResolveSpouseLinkedMembers(db)
	for i := range list {
		list[i].LinkedMemberID = resolved[list[i].ID]
	}
}

// spouseBidirectionalWhere 双向配偶查询条件：本人名下记录 + 关联成员为本人的
// 记录（库中 linked_member_id 或读时互证认定均含）。返回 WHERE 片段与参数。
func spouseBidirectionalWhere(db *sql.DB, memberID int64) (string, []interface{}) {
	args := []interface{}{memberID, memberID}
	where := "member_id = ? OR linked_member_id = ?"
	for sid, linked := range dbpkg.ResolveSpouseLinkedMembers(db) {
		if linked == memberID {
			where += " OR id = ?"
			args = append(args, sid)
		}
	}
	return where, args
}

// personName 姓名全称：优先 name 列，空则姓+名拼接
func personName(name, surname, givenName string) string {
	if n := strings.TrimSpace(name); n != "" {
		return n
	}
	return strings.TrimSpace(surname + givenName)
}

// memberDisplayName 取成员姓名（查不到返回空）
func memberDisplayName(db *sql.DB, id int64) string {
	var name, surname, givenName string
	if err := db.QueryRow(`SELECT COALESCE(name,''), COALESCE(surname,''), COALESCE(given_name,'')
		FROM members WHERE id = ?`, id).Scan(&name, &surname, &givenName); err != nil {
		return ""
	}
	return personName(name, surname, givenName)
}

// loadMemberForSpouseFill 读关联成员记录中可补齐配偶页的字段；查不到返回 nil
func loadMemberForSpouseFill(db *sql.DB, id int64) *Member {
	var m Member
	err := db.QueryRow(`SELECT id, surname, given_name, name, gender, zi, hao,
		COALESCE(birth_calendar,''), birth_gregorian, birth_lunar, birth_ganzhi, birth_era, COALESCE(birth_hour,''),
		death_gregorian, death_lunar, death_ganzhi, death_era, COALESCE(death_hour,''), COALESCE(death_calendar,''),
		native_place, current_place, burial_place, occupation, education, biography, portrait,
		COALESCE(phone,''), COALESCE(dna_haploid,''), COALESCE(dna_diploid,''), COALESCE(dna_mito,'')
		FROM members WHERE id = ?`, id).Scan(&m.ID, &m.Surname, &m.GivenName, &m.Name, &m.Gender, &m.Zi, &m.Hao,
		&m.BirthCalendar, &m.BirthGregorian, &m.BirthLunar, &m.BirthGanzhi, &m.BirthEra, &m.BirthHour,
		&m.DeathGregorian, &m.DeathLunar, &m.DeathGanzhi, &m.DeathEra, &m.DeathHour, &m.DeathCalendar,
		&m.NativePlace, &m.CurrentPlace, &m.BurialPlace, &m.Occupation, &m.Education, &m.Biography, &m.Portrait,
		&m.Phone, &m.DNAHaploid, &m.DNADiploid, &m.DNAMito)
	if err != nil {
		return nil
	}
	return &m
}

// resolveLinkedMember 取配偶对应的族内成员记录；未认定返回 nil。
// 优先用已存的 linked_member_id；无关联（或关联指向已删成员/本人）时
// 按互证规则读时匹配，只填响应不回写改库。
func resolveLinkedMember(db *sql.DB, s *Spouse) *Member {
	if s.LinkedMemberID > 0 && s.LinkedMemberID != s.MemberID {
		if m := loadMemberForSpouseFill(db, s.LinkedMemberID); m != nil {
			return m
		}
	}
	linkedID := dbpkg.MatchSpouseLinkedMember(db, s.MemberID, personName(s.Name, s.Surname, s.GivenName))
	if linkedID == 0 {
		s.LinkedMemberID = 0
		return nil
	}
	m := loadMemberForSpouseFill(db, linkedID)
	if m == nil {
		s.LinkedMemberID = 0
		return nil
	}
	s.LinkedMemberID = linkedID
	return m
}

// fillSpouseFromMember 用关联成员记录补齐配偶记录的空字段（只补空、不覆盖
// 配偶记录已有值），返回被补齐的字段名。rawBirthCal/rawDeathCal 是 spouses
// 表中历法列的原始值（Get 扫描时 death_calendar 被 COALESCE 成 'lunar'，
// 无法区分「库里为空」与「明确填了农历」，故单独查原始值判断是否可补）。
func fillSpouseFromMember(s *Spouse, m *Member, rawBirthCal, rawDeathCal string) []string {
	filled := []string{}
	fill := func(dst *string, src, field string) {
		if strings.TrimSpace(*dst) == "" && strings.TrimSpace(src) != "" {
			*dst = src
			filled = append(filled, field)
		}
	}
	fill(&s.Surname, m.Surname, "surname")
	fill(&s.GivenName, m.GivenName, "given_name")
	fill(&s.Zi, m.Zi, "zi")
	fill(&s.Hao, m.Hao, "hao")
	if strings.TrimSpace(rawBirthCal) == "" && strings.TrimSpace(m.BirthCalendar) != "" {
		s.BirthCalendar = m.BirthCalendar
		filled = append(filled, "birth_calendar")
	}
	fill(&s.BirthGregorian, m.BirthGregorian, "birth_gregorian")
	fill(&s.BirthLunar, m.BirthLunar, "birth_lunar")
	fill(&s.BirthGanzhi, m.BirthGanzhi, "birth_ganzhi")
	fill(&s.BirthEra, m.BirthEra, "birth_era")
	fill(&s.BirthHour, m.BirthHour, "birth_hour")
	if strings.TrimSpace(rawDeathCal) == "" && strings.TrimSpace(m.DeathCalendar) != "" {
		s.DeathCalendar = m.DeathCalendar
		filled = append(filled, "death_calendar")
	}
	fill(&s.DeathGregorian, m.DeathGregorian, "death_gregorian")
	fill(&s.DeathLunar, m.DeathLunar, "death_lunar")
	fill(&s.DeathGanzhi, m.DeathGanzhi, "death_ganzhi")
	fill(&s.DeathEra, m.DeathEra, "death_era")
	fill(&s.DeathHour, m.DeathHour, "death_hour")
	fill(&s.NativePlace, m.NativePlace, "native_place")
	fill(&s.CurrentPlace, m.CurrentPlace, "current_place")
	fill(&s.BurialPlace, m.BurialPlace, "burial_place")
	fill(&s.Occupation, m.Occupation, "occupation")
	fill(&s.Education, m.Education, "education")
	fill(&s.Biography, m.Biography, "biography")
	fill(&s.Portrait, m.Portrait, "portrait")
	// 电话/DNA 在两表同为加密存储：原样搬运密文，随后统一 DecryptSensitive
	fill(&s.Phone, m.Phone, "phone")
	fill(&s.DNAHaploid, m.DNAHaploid, "dna_haploid")
	fill(&s.DNADiploid, m.DNADiploid, "dna_diploid")
	fill(&s.DNAMito, m.DNAMito, "dna_mito")
	return filled
}

// spouseChildrenOf 该配偶与所属成员的子女，返回（归本配偶的子女，
// 生母未记待核定的子女）。归属口径：
//   - explicit：mother_spouse_id = 本配偶；或认定关联成员时父母为
//     「所属成员 + 关联成员」组合、或 mother_spouse_id 指向对侧互为
//     配偶记录（子女只挂了对侧记录的情形）。
//   - inferred：所属成员只有本配偶一位配偶、子女未记生母（生父为
//     所属成员，或生母为所属成员而生父未记）→ 按唯一配偶推定归本
//     配偶，标注 attribution=inferred 不冒充明记。启动/导入回填后
//     前一种情形已写入 mother_spouse_id 转为 explicit，此处兜底
//     回填前与生母为成员、无父配偶字段可写的情形。
//   - 所属成员多位配偶且子女未记生母 → 不硬分，单列 unrecorded。
func spouseChildrenOf(db *sql.DB, s *Spouse, ownerName string, linkedID int64) ([]spouseChild, []spouseChild) {
	children := []spouseChild{}
	unrecorded := []spouseChild{}
	seen := map[int64]bool{}
	scan := func(q string, args []interface{}, attribution string, dst *[]spouseChild) {
		rows, err := db.Query(q, args...)
		if err != nil {
			return
		}
		defer rows.Close()
		for rows.Next() {
			var ch spouseChild
			if err := rows.Scan(&ch.ID, &ch.Surname, &ch.GivenName, &ch.Name, &ch.Gender, &ch.Generation,
				&ch.FatherID, &ch.MotherID, &ch.MotherSpouseID); err == nil && !seen[ch.ID] {
				seen[ch.ID] = true
				ch.Attribution = attribution
				*dst = append(*dst, ch)
			}
		}
	}
	const cols = `SELECT id, surname, given_name, name, gender, generation,
		COALESCE(father_id,0), COALESCE(mother_id,0), COALESCE(mother_spouse_id,0)
		FROM members WHERE `
	q := cols + `mother_spouse_id = ?`
	args := []interface{}{s.ID}
	if linkedID > 0 {
		q += ` OR (father_id = ? AND mother_id = ?) OR (father_id = ? AND mother_id = ?)
			OR mother_spouse_id IN (SELECT id FROM spouses
				WHERE member_id = ? AND (name = ? OR surname || given_name = ?))`
		args = append(args, s.MemberID, linkedID, linkedID, s.MemberID, linkedID, ownerName, ownerName)
	}
	scan(q+` ORDER BY gender DESC, id`, args, "explicit", &children)

	// 所属成员配偶数决定未记生母子女的去向：唯一配偶推定归本配偶，
	// 多位配偶单列待核定（每位配偶页都可见，但明确标注未归属）。
	var spouseCount int
	_ = db.QueryRow(`SELECT COUNT(*) FROM spouses WHERE member_id = ?`, s.MemberID).Scan(&spouseCount)
	// 两查：生父为所属成员未记生母；生母为所属成员未记生父。
	queries := []struct {
		q    string
		args []interface{}
	}{
		{cols + `father_id = ? AND COALESCE(mother_id,0) = 0 AND COALESCE(mother_spouse_id,0) = 0
			ORDER BY gender DESC, id`, []interface{}{s.MemberID}},
		{cols + `mother_id = ? AND COALESCE(father_id,0) = 0 AND COALESCE(mother_spouse_id,0) = 0
			ORDER BY gender DESC, id`, []interface{}{s.MemberID}},
	}
	for _, qu := range queries {
		if spouseCount == 1 {
			scan(qu.q, qu.args, "inferred", &children)
		} else if spouseCount > 1 {
			scan(qu.q, qu.args, "unrecorded", &unrecorded)
		}
	}
	// 嗣子/义子：过继挂嗣父或嗣母一侧，另一侧配偶自动带出。
	// 本配偶的人 = linked 成员（族内）或配偶记录本身（谱外）；对方 = 所属成员。
	// 嗣女式形态：过继只挂嗣父李乙夫、母亲未记，某甲妻（唯一配偶）页与
	// 李乙夫配偶记录页都应看到嗣女嗣女。开关关且生亲同侧已知时不列（与成员页一致）。
	{
		dualHang := AdoptionDualHang(db)
		personIDs := map[int64]bool{}
		if linkedID > 0 {
			personIDs[linkedID] = true
		}
		resolvedLinks := dbpkg.ResolveSpouseLinkedMembers(db)
		rows, err := db.Query(`SELECT a.member_id, COALESCE(NULLIF(TRIM(a.kind),''),'嗣父'), COALESCE(a.father_id,0),
			COALESCE(a.mother_id,0), COALESCE(a.mother_spouse_id,0), COALESCE(a.mother_spouse_id,0),
			ch.surname, ch.given_name, ch.name, ch.gender, ch.generation,
			COALESCE(ch.father_id,0), COALESCE(ch.mother_id,0), COALESCE(ch.mother_spouse_id,0),
			COALESCE(NULLIF(bf.name,''), bf.surname || bf.given_name, ''),
			COALESCE(ch.birth_father_text,''),
			COALESCE(NULLIF(bm.name,''), bm.surname || bm.given_name,
				NULLIF(bms.name,''), bms.surname || bms.given_name, '')
			FROM member_adoptions a JOIN members ch ON ch.id = a.member_id
			LEFT JOIN spouses ms ON ms.id = a.mother_spouse_id
			LEFT JOIN members bf ON bf.id = ch.father_id
			LEFT JOIN members bm ON bm.id = ch.mother_id
			LEFT JOIN spouses bms ON bms.id = ch.mother_spouse_id
			WHERE COALESCE(NULLIF(TRIM(a.kind),''),'嗣父') <> '嗣祖'
			ORDER BY ch.gender DESC, ch.id`)
		if err == nil {
			for rows.Next() {
				var ch spouseChild
				var kind, birthFatherText string
				var aFather, aMother, aMotherSpouse, aMotherLinked int64
				if rows.Scan(&ch.ID, &kind, &aFather, &aMother, &aMotherSpouse, &aMotherLinked,
					&ch.Surname, &ch.GivenName, &ch.Name, &ch.Gender, &ch.Generation,
					&ch.FatherID, &ch.MotherID, &ch.MotherSpouseID,
					&ch.BirthFatherName, &birthFatherText, &ch.BirthMotherName) != nil {
					continue
				}
				if ch.BirthFatherName == "" {
					ch.BirthFatherName = strings.TrimSpace(birthFatherText)
				}
				aMotherLinked = resolvedLinks[aMotherLinked] // 读时归一
				motherLabel := adoptMotherLabel(kind)
				rel := ""
				switch {
				case personIDs[aFather]:
					rel = adoptFatherLabel(kind)
				case personIDs[aMother] || personIDs[aMotherLinked] || aMotherSpouse == s.ID:
					rel = motherLabel
				case aFather == s.MemberID && aMother == 0 && aMotherSpouse == 0 &&
					(linkedID > 0 && isSoleSpousePerson(db, linkedID, s.MemberID) ||
						linkedID == 0 && spouseCount == 1):
					// 只挂嗣父一侧：唯一配偶自动带出为嗣母
					rel = motherLabel
				case (aMother == s.MemberID || aMotherLinked == s.MemberID) && aFather == 0 &&
					linkedID > 0 && isSoleSpousePerson(db, linkedID, s.MemberID):
					rel = adoptFatherLabel(kind)
				}
				if rel == "" {
					continue
				}
				if !dualHang {
					fatherSide := rel == adoptFatherLabel(rel)
					bioKnown := fatherSide && ch.FatherID != 0 ||
						!fatherSide && (ch.MotherID != 0 || ch.MotherSpouseID != 0)
					if bioKnown {
						continue
					}
				}
				if seen[ch.ID] {
					for i := range children {
						if children[i].ID == ch.ID && children[i].AdoptKind == "" {
							children[i].AdoptKind = rel
							children[i].BirthFatherName = ch.BirthFatherName
							children[i].BirthMotherName = ch.BirthMotherName
						}
					}
					continue
				}
				seen[ch.ID] = true
				ch.Attribution = "explicit"
				ch.AdoptKind = rel
				children = append(children, ch)
			}
			rows.Close()
		}
	}
	// 儿媳/女婿：子女名下的配偶记录，称呼按子女性别（子之妻=儿媳，
	// 女之夫=女婿），链接到其配偶页，夫妻互链闭环。
	fillChildSpouses(db, children)
	fillChildSpouses(db, unrecorded)
	return children, unrecorded
}

// fillChildSpouses 给子女列表补其配偶（儿媳/女婿）
func fillChildSpouses(db *sql.DB, list []spouseChild) {
	if len(list) == 0 {
		return
	}
	byChild := map[int64]int{}
	for i := range list {
		list[i].Spouses = []spouseRelationPerson{}
		byChild[list[i].ID] = i
	}
	rows, err := db.Query(`SELECT id, member_id, COALESCE(name,''), COALESCE(surname,''),
		COALESCE(given_name,'') FROM spouses ORDER BY sort_order, id`)
	if err != nil {
		return
	}
	defer rows.Close()
	for rows.Next() {
		var sid, mid int64
		var name, surname, givenName string
		if rows.Scan(&sid, &mid, &name, &surname, &givenName) != nil {
			continue
		}
		i, ok := byChild[mid]
		if !ok {
			continue
		}
		label := "配偶"
		switch list[i].Gender {
		case 1:
			label = "儿媳"
		case 2:
			label = "女婿"
		}
		list[i].Spouses = append(list[i].Spouses, spouseRelationPerson{
			ID: sid, Kind: "spouse", Label: label,
			Name: personName(name, surname, givenName),
		})
	}
}

// spouseOwnerRelations 配偶页关联关系：所属成员（丈夫/妻子）与其父母
// （公公/婆婆或岳父/岳母）。谱外配偶本人字段多为空，页面靠关系立住；
// 母亲只有配偶记录时 Kind=spouse 跳配偶页，不造假成员。
func spouseOwnerRelations(db *sql.DB, s *Spouse) (*spouseRelationPerson, []spouseRelationPerson) {
	var name, surname, givenName string
	var gender, generation int
	var fatherID, motherID, motherSpouseID int64
	err := db.QueryRow(`SELECT COALESCE(name,''), COALESCE(surname,''), COALESCE(given_name,''),
		COALESCE(gender,0), COALESCE(generation,0),
		COALESCE(father_id,0), COALESCE(mother_id,0), COALESCE(mother_spouse_id,0)
		FROM members WHERE id = ?`, s.MemberID).
		Scan(&name, &surname, &givenName, &gender, &generation, &fatherID, &motherID, &motherSpouseID)
	if err != nil {
		return nil, []spouseRelationPerson{}
	}
	ownerLabel, fatherLabel, motherLabel := "配偶", "配偶之父", "配偶之母"
	switch gender {
	case 1: // 所属成员是丈夫，本配偶是妻子
		ownerLabel, fatherLabel, motherLabel = "丈夫", "公公", "婆婆"
	case 2: // 所属成员是妻子，本配偶是丈夫（上门女婿等）
		ownerLabel, fatherLabel, motherLabel = "妻子", "岳父", "岳母"
	}
	owner := &spouseRelationPerson{
		ID: s.MemberID, Kind: "member", Label: ownerLabel,
		Name: personName(name, surname, givenName), Gender: gender, Generation: generation,
	}
	parents := []spouseRelationPerson{}
	loadMember := func(id int64, label string) {
		var n, sn, gn string
		var g, gen int
		if db.QueryRow(`SELECT COALESCE(name,''), COALESCE(surname,''), COALESCE(given_name,''),
			COALESCE(gender,0), COALESCE(generation,0) FROM members WHERE id = ?`, id).
			Scan(&n, &sn, &gn, &g, &gen) == nil {
			parents = append(parents, spouseRelationPerson{
				ID: id, Kind: "member", Label: label,
				Name: personName(n, sn, gn), Gender: g, Generation: gen,
			})
		}
	}
	if fatherID > 0 {
		loadMember(fatherID, fatherLabel)
	}
	if motherID > 0 {
		loadMember(motherID, motherLabel)
	} else if motherSpouseID > 0 {
		var n, sn, gn string
		if db.QueryRow(`SELECT COALESCE(name,''), COALESCE(surname,''), COALESCE(given_name,'')
			FROM spouses WHERE id = ?`, motherSpouseID).Scan(&n, &sn, &gn) == nil {
			parents = append(parents, spouseRelationPerson{
				ID: motherSpouseID, Kind: "spouse", Label: motherLabel,
				Name: personName(n, sn, gn),
			})
		}
	}
	return owner, parents
}

// linkedMemberRelations 已关联族内成员时本人的父母与兄弟姐妹（与成员页
// 一致，查询时拉取）：父亲/母亲（母亲未记时按父亲唯一配偶推定并标注）、
// 哥哥/弟弟/姐姐/妹妹（同父或同母，按 id 先后分长幼）。
func linkedMemberRelations(db *sql.DB, linkedID int64) ([]spouseRelationPerson, []spouseRelationPerson) {
	parents := []spouseRelationPerson{}
	siblings := []spouseRelationPerson{}
	if linkedID <= 0 {
		return parents, siblings
	}
	var fatherID, motherID, motherSpouseID int64
	if db.QueryRow(`SELECT COALESCE(father_id,0), COALESCE(mother_id,0), COALESCE(mother_spouse_id,0)
		FROM members WHERE id = ?`, linkedID).Scan(&fatherID, &motherID, &motherSpouseID) != nil {
		return parents, siblings
	}
	load := func(id int64, label, note string) {
		var n, sn, gn string
		var g, gen int
		if db.QueryRow(`SELECT COALESCE(name,''), COALESCE(surname,''), COALESCE(given_name,''),
			COALESCE(gender,0), COALESCE(generation,0) FROM members WHERE id = ?`, id).
			Scan(&n, &sn, &gn, &g, &gen) == nil {
			parents = append(parents, spouseRelationPerson{
				ID: id, Kind: "member", Label: label, Note: note,
				Name: personName(n, sn, gn), Gender: g, Generation: gen,
			})
		}
	}
	if fatherID > 0 {
		load(fatherID, "父亲", "")
	}
	switch {
	case motherID > 0:
		load(motherID, "母亲", "")
	case motherSpouseID > 0:
		var linked int64
		var n, sn, gn string
		linked = dbpkg.ResolveSpouseLinkedMembers(db)[motherSpouseID] // 读时归一
		if db.QueryRow(`SELECT COALESCE(name,''),
			COALESCE(surname,''), COALESCE(given_name,'') FROM spouses WHERE id = ?`,
			motherSpouseID).Scan(&n, &sn, &gn) == nil {
			if linked > 0 {
				load(linked, "母亲", "")
			} else {
				parents = append(parents, spouseRelationPerson{
					ID: motherSpouseID, Kind: "spouse", Label: "母亲",
					Name: personName(n, sn, gn), Gender: 2,
				})
			}
		}
	case fatherID > 0:
		if mid, sid, name := soleSpouseOf(db, fatherID); mid > 0 {
			load(mid, "母亲", "唯一配偶推定")
		} else if sid > 0 {
			parents = append(parents, spouseRelationPerson{
				ID: sid, Kind: "spouse", Label: "母亲", Note: "唯一配偶推定",
				Name: name, Gender: 2,
			})
		}
	}
	if fatherID > 0 || motherID > 0 {
		rows, err := db.Query(`SELECT id, COALESCE(name,''), COALESCE(surname,''),
			COALESCE(given_name,''), COALESCE(gender,0), COALESCE(generation,0)
			FROM members WHERE id != ? AND ((? > 0 AND father_id = ?) OR (? > 0 AND mother_id = ?))
			ORDER BY id`, linkedID, fatherID, fatherID, motherID, motherID)
		if err == nil {
			defer rows.Close()
			for rows.Next() {
				var p spouseRelationPerson
				var sn, gn string
				if rows.Scan(&p.ID, &p.Name, &sn, &gn, &p.Gender, &p.Generation) != nil {
					continue
				}
				p.Kind = "member"
				p.Name = personName(p.Name, sn, gn)
				elder := p.ID < linkedID
				switch {
				case p.Gender == 1 && elder:
					p.Label = "哥哥"
				case p.Gender == 1:
					p.Label = "弟弟"
				case p.Gender == 2 && elder:
					p.Label = "姐姐"
				case p.Gender == 2:
					p.Label = "妹妹"
				default:
					p.Label = "兄弟姐妹"
				}
				siblings = append(siblings, p)
			}
		}
	}
	return parents, siblings
}
