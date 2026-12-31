package handler

import (
	"database/sql"
	"net/http"

	dbpkg "familytree/internal/db"

	"github.com/gin-gonic/gin"
)

// MemberWithSpouseList 成员含配偶列表
type MemberWithSpouseList struct {
	Member
	Spouses []Spouse `json:"spouses"`
}

// ListWithSpouses 返回所有成员，每个成员附带配偶列表
// GET /api/members/with-spouses
func (h *MemberHandler) ListWithSpouses(c *gin.Context) {
	bcond, bargs := BranchScope(c, h.DB, "branch_id")
	mq := `SELECT id, generation, branch, branch_id, surname, given_name, name, zi, hao, generation_word,
		rank, gender, father_id, mother_id, mother_spouse_id, clan_type, record_type, foster_father_id, birth_father_text,
		birth_calendar, birth_gregorian, birth_lunar, birth_ganzhi, birth_era, death_gregorian, death_lunar, death_ganzhi, death_era,
		COALESCE(birth_hour,''), COALESCE(death_hour,''), COALESCE(death_calendar,'lunar'), lifespan, native_place, current_place, title, occupation, education, biography, burial_place, COALESCE(burial_lng,0), COALESCE(burial_lat,0), portrait, married_out, former_name, phone, dna_haploid, dna_diploid, dna_mito, lineage_side, COALESCE(lineage_adoption_id,0)
		FROM members`
	if bcond != "" {
		mq += " WHERE " + bcond
	}
	mq += " ORDER BY generation, id"
	rows, err := h.DB.Query(mq, bargs...)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	defer rows.Close()

	// 配偶一次查全（按成员分组）：原先是每个成员执行一条 SQL，500 人就是 500 条，
	// 在 520 人的库上实测这一项占了整个接口 3/4 的时间。
	allSpouses := map[int64][]Spouse{}
	if spRows, spErr := h.DB.Query(`SELECT id, member_id, surname, given_name, name, type, family,
		birth_calendar, birth_gregorian, birth_lunar, birth_ganzhi, birth_era,
		death_gregorian, death_lunar, death_ganzhi, death_era,
		COALESCE(birth_hour,''), COALESCE(death_hour,''), COALESCE(death_calendar,'lunar'),
		COALESCE(occupation,''), COALESCE(education,''), COALESCE(biography,''), COALESCE(remark,''), COALESCE(portrait,''), COALESCE(phone,''), COALESCE(dna_haploid,''), COALESCE(dna_diploid,''), COALESCE(dna_mito,''), COALESCE(marital_status,''), COALESCE(sort_order,0), COALESCE(son_in_law_type,''), COALESCE(burial_place,''), COALESCE(burial_lng,0), COALESCE(burial_lat,0), COALESCE(linked_member_id,0)
		FROM spouses ORDER BY member_id, ` + spouseOrderColumns); spErr == nil {
		for spRows.Next() {
			var s Spouse
			if spRows.Scan(&s.ID, &s.MemberID, &s.Surname, &s.GivenName, &s.Name, &s.Type, &s.Family,
				&s.BirthCalendar, &s.BirthGregorian, &s.BirthLunar, &s.BirthGanzhi, &s.BirthEra,
				&s.DeathGregorian, &s.DeathLunar, &s.DeathGanzhi, &s.DeathEra,
				&s.BirthHour, &s.DeathHour, &s.DeathCalendar,
				&s.Occupation, &s.Education, &s.Biography, &s.Remark, &s.Portrait, &s.Phone, &s.DNAHaploid, &s.DNADiploid, &s.DNAMito,
				&s.MaritalStatus, &s.SortOrder, &s.SonInLawType, &s.BurialPlace, &s.BurialLng, &s.BurialLat, &s.LinkedMemberID) == nil {
				s.fillMaritalDerived()
				allSpouses[s.MemberID] = append(allSpouses[s.MemberID], s)
			}
		}
		spRows.Close()
	}

	members := []MemberWithSpouseList{}
	for rows.Next() {
		var m Member
		if err := rows.Scan(&m.ID, &m.Generation, &m.Branch, &m.BranchID, &m.Surname, &m.GivenName, &m.Name, &m.Zi, &m.Hao,
			&m.GenerationWord, &m.Rank, &m.Gender, &m.FatherID, &m.MotherID, &m.MotherSpouseID,
			&m.ClanType, &m.RecordType, &m.FosterFatherID, &m.BirthFatherText, &m.BirthCalendar, &m.BirthGregorian, &m.BirthLunar, &m.BirthGanzhi, &m.BirthEra,
			&m.DeathGregorian, &m.DeathLunar, &m.DeathGanzhi, &m.DeathEra,
			&m.BirthHour, &m.DeathHour, &m.DeathCalendar, &m.Lifespan,
			&m.NativePlace, &m.CurrentPlace, &m.Title, &m.Occupation, &m.Education, &m.Biography, &m.BurialPlace, &m.BurialLng, &m.BurialLat, &m.Portrait, &m.MarriedOut, &m.FormerName, &m.Phone, &m.DNAHaploid, &m.DNADiploid, &m.DNAMito, &m.LineageSide, &m.LineageAdoptionID); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}

		spouses := allSpouses[m.ID]
		if spouses == nil {
			spouses = []Spouse{}
		}
		members = append(members, MemberWithSpouseList{Member: m, Spouses: spouses})
	}
	rows.Close()

	// PR #8 后续：linked/partner 读时归一 + 双向去重 + children_count。
	// 必须在脱敏/解密之前做：派生反向记录与真实记录走同一套脱敏。
	normalizeWithSpousesLinks(h.DB, members)

	// 只读生父名（下拉/候选标签区分同名同辈用）
	ptrs := make([]*Member, len(members))
	for i := range members {
		ptrs[i] = &members[i].Member
	}
	attachFatherNames(h.DB, ptrs)
	// 传记正文以「生平条目」为准，覆盖遗留的 biography 列（谱树卡片读的是这个字段）
	overlayBioForList(h.DB, members)

	// 过继/收养关系（树图要按「承嗣父」双向挂载，并标出继/入继）
	adoptByMember := map[int64][]Adoption{}
	if ars, aerr := h.DB.Query(`SELECT a.id, a.member_id, a.father_id, COALESCE(f.name,''), COALESCE(a.father_text,''),
		CASE WHEN mo.id IS NOT NULL THEN COALESCE(a.mother_id,0) ELSE 0 END,
		CASE WHEN ms.id IS NOT NULL THEN COALESCE(a.mother_spouse_id,0) WHEN msb.id IS NOT NULL AND mo.id IS NULL THEN COALESCE(a.mother_id,0) ELSE 0 END,
		COALESCE(NULLIF(ms.name,''), mo.name, msb.name, ''), COALESCE(a.kind,'嗣父'), COALESCE(a.note,'')
		FROM member_adoptions a LEFT JOIN members f ON f.id = a.father_id
		LEFT JOIN members mo ON mo.id = a.mother_id AND mo.gender = 2
		LEFT JOIN spouses ms ON ms.id = a.mother_spouse_id AND ms.member_id = a.father_id
		LEFT JOIN spouses msb ON msb.id = a.mother_id AND msb.member_id = a.father_id
		ORDER BY a.member_id, a.sort_order, a.id`); aerr == nil {
		for ars.Next() {
			var mid int64
			var a Adoption
			if ars.Scan(&a.ID, &mid, &a.FatherID, &a.FatherName, &a.FatherText, &a.MotherID, &a.MotherSpouseID, &a.MotherName, &a.Kind, &a.Note) == nil {
				markAdoptionReadFields(mid, &a)
				adoptByMember[mid] = append(adoptByMember[mid], a)
			}
		}
		ars.Close()
	}

	// 解密敏感字段 + 隐私脱敏
	viewerID := FindMemberByName(h.DB, c.GetString("username"))
	flags := memberFlagsMap(h.DB)
	bioSet := bioFlagSet(h.DB)
	bioSpouseSet := bioSpouseFlagSet(h.DB)
	bioTexts := memberBioTextMap(h.DB)
	parentGenders := memberGenderMap(h.DB) // 父母字段规范化（father_id 指向女性 → 按生母返回）
	for i := range members {
		applyParentRefFix(&members[i].Member, parentGenders)
		// 生平统一：有 member_bio_entries 用聚合文本，没有则保留 members.biography 原值
		members[i].Member.BiographyRaw = members[i].Member.Biography
		if text, ok := bioTexts[members[i].ID]; ok && text != "" {
			members[i].Member.Biography = text
		}
		if v, ok := flags[members[i].ID]; ok {
			members[i].Member.NoHeir = v[0]
			members[i].Member.LostContact = v[1]
		}
		members[i].Member.HasBio = bioSet[members[i].ID]
		if ads, ok := adoptByMember[members[i].ID]; ok {
			members[i].Member.Adoptions = ads
		}
		members[i].Member.fillAdoptFather()
		for j := range members[i].Spouses {
			members[i].Spouses[j].HasBio = bioSpouseSet[members[i].Spouses[j].ID]
		}
		members[i].Member.DecryptSensitive(h.EncKey)
		decryptSpousesInPlace(members[i].Spouses, h.EncKey)
		SanitizeMember(&members[i].Member, &members[i].Spouses, c.GetString("role"), viewerID, c.GetString("branch"), h.DB)
	}
	c.JSON(http.StatusOK, members)
}

// normalizeWithSpousesLinks 给 with-spouses 列表做配偶关联归一（只读不写库）：
//
//   - linked_member_id：按互证规则读时归一（ResolveSpouseLinkedMembers 只解析
//     一次，复用给 children_count，不逐成员/逐配偶查库——规模回归见
//     member_with_spouses_scale_test.go）；
//   - partner_member_id/name/generation：对方成员（本人名下记录时对方是
//     linked 成员；派生反向记录时对方是原记录所属成员），前端据此认同谱
//     夫妻、一人一页直达对方成员页；
//   - 双向去重：夫妻只记一侧时给另一侧补一条派生记录（is_self_record=true，
//     id 沿用原配偶记录 id）；两侧都已记录时不补；同一成员名下多条记录指向
//     同一对方时只留第一条（与成员详情配偶栏口径一致）；
//   - children_count：复用配偶列表的索引桶口径（fillSpouseChildrenCountsWithLinks），
//     派生反向记录继承同一对夫妻的子女数。
//
// 派生记录的人物字段（姓名/生卒/字号/头像）取对方成员记录，不复制原配偶行
// 的人物字段（那是另一人的）；电话/DNA/生平/备注不带入。名分/婚次/婚姻状态
// 沿用原记录，son_in_law_type 清空（入赘标记是相对原所属成员的，反向不成立）。
// 对方不在本次返回范围内（房支过滤）时不派生，但 linked/partner id 仍带出。
func normalizeWithSpousesLinks(db *sql.DB, members []MemberWithSpouseList) {
	resolved := dbpkg.ResolveSpouseLinkedMembers(db)

	memberIdx := make(map[int64]int, len(members))
	for i := range members {
		memberIdx[members[i].ID] = i
	}

	// children_count：摊平后一次填充再写回（索引桶口径，见 spouse_linked_member.go）
	{
		flat := []Spouse{}
		pos := [][2]int{} // flat 下标 -> (成员下标, 配偶下标)
		for i := range members {
			for j := range members[i].Spouses {
				flat = append(flat, members[i].Spouses[j])
				pos = append(pos, [2]int{i, j})
			}
		}
		fillSpouseChildrenCountsWithLinks(db, flat, resolved)
		for k, p := range pos {
			members[p[0]].Spouses[p[1]].ChildrenCount = flat[k].ChildrenCount
		}
	}

	// linked/partner 归一，并记录已有的「成员 -> 对方」方向
	pairSeen := map[[2]int64]bool{}
	partnerMissing := false
	for i := range members {
		for j := range members[i].Spouses {
			sp := &members[i].Spouses[j]
			sp.LinkedMemberID = resolved[sp.ID]
			sp.PartnerMemberID = sp.LinkedMemberID
			if sp.PartnerMemberID > 0 {
				pairSeen[[2]int64{members[i].ID, sp.PartnerMemberID}] = true
				if idx, ok := memberIdx[sp.PartnerMemberID]; ok {
					pm := members[idx].Member
					sp.PartnerName = personName(pm.Name, pm.Surname, pm.GivenName)
					sp.PartnerGeneration = pm.Generation
				} else {
					partnerMissing = true
				}
			}
		}
	}
	if partnerMissing {
		// 房支过滤时对方不在列表内：一次扫描补 partner 姓名/世代（不逐条查）
		if rows, err := db.Query(`SELECT id, COALESCE(name,''), COALESCE(surname,''),
			COALESCE(given_name,''), COALESCE(generation,0) FROM members`); err == nil {
			names := map[int64]string{}
			gens := map[int64]int{}
			for rows.Next() {
				var mid int64
				var name, surname, given string
				var gen int
				if rows.Scan(&mid, &name, &surname, &given, &gen) == nil {
					names[mid] = personName(name, surname, given)
					gens[mid] = gen
				}
			}
			rows.Close()
			for i := range members {
				for j := range members[i].Spouses {
					sp := &members[i].Spouses[j]
					if sp.PartnerMemberID > 0 && sp.PartnerName == "" {
						sp.PartnerName = names[sp.PartnerMemberID]
						sp.PartnerGeneration = gens[sp.PartnerMemberID]
					}
				}
			}
		}
	}

	// 双向补齐：只记一侧时给另一侧补派生记录（已有反向不重复补）
	for i := range members {
		orig := append([]Spouse{}, members[i].Spouses...)
		for _, sp := range orig {
			linked := sp.LinkedMemberID
			if linked <= 0 || pairSeen[[2]int64{linked, members[i].ID}] {
				continue
			}
			idx, ok := memberIdx[linked]
			if !ok {
				continue
			}
			owner := members[i].Member
			rev := Spouse{
				ID:                sp.ID,
				MemberID:          linked,
				LinkedMemberID:    members[i].ID,
				Surname:           owner.Surname,
				GivenName:         owner.GivenName,
				Name:              owner.Name,
				Type:              sp.Type,
				MaritalStatus:     sp.MaritalStatus,
				SortOrder:         sp.SortOrder,
				BirthCalendar:     owner.BirthCalendar,
				BirthGregorian:    owner.BirthGregorian,
				BirthLunar:        owner.BirthLunar,
				BirthGanzhi:       owner.BirthGanzhi,
				BirthEra:          owner.BirthEra,
				BirthHour:         owner.BirthHour,
				DeathCalendar:     owner.DeathCalendar,
				DeathGregorian:    owner.DeathGregorian,
				DeathLunar:        owner.DeathLunar,
				DeathGanzhi:       owner.DeathGanzhi,
				DeathEra:          owner.DeathEra,
				DeathHour:         owner.DeathHour,
				Zi:                owner.Zi,
				Hao:               owner.Hao,
				Portrait:          owner.Portrait,
				ChildrenCount:     sp.ChildrenCount,
				PartnerMemberID:   members[i].ID,
				PartnerName:       personName(owner.Name, owner.Surname, owner.GivenName),
				PartnerGeneration: owner.Generation,
				IsSelfRecord:      true,
			}
			rev.fillMaritalDerived()
			members[idx].Spouses = append(members[idx].Spouses, rev)
			pairSeen[[2]int64{linked, members[i].ID}] = true
		}
	}

	// 同一成员名下多条记录指向同一对方：只留第一条（真实记录排在派生之前）
	for i := range members {
		seen := map[int64]bool{}
		kept := members[i].Spouses[:0]
		for _, sp := range members[i].Spouses {
			if sp.PartnerMemberID > 0 {
				if seen[sp.PartnerMemberID] {
					continue
				}
				seen[sp.PartnerMemberID] = true
			}
			kept = append(kept, sp)
		}
		members[i].Spouses = kept
	}
}
