package handler

import (
	"database/sql"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	dbpkg "familytree/internal/db"

	"github.com/gin-gonic/gin"
)

// Search 全文检索成员
// GET /api/members/search?q=xxx
func (h *MemberHandler) Search(c *gin.Context) {
	q := "%" + c.Query("q") + "%"
	rows, err := h.DB.Query(`SELECT id, generation, branch, branch_id, surname, given_name, name, zi, hao, generation_word,
		rank, gender, father_id, mother_id, mother_spouse_id, clan_type, record_type, foster_father_id, birth_father_text,
		birth_calendar, birth_gregorian, birth_lunar, birth_ganzhi, birth_era, death_gregorian, death_lunar, death_ganzhi, death_era,
		lifespan, native_place, current_place, title, occupation, education, biography, burial_place, COALESCE(burial_lng,0), COALESCE(burial_lat,0), portrait, married_out, former_name, phone, lineage_side, COALESCE(lineage_adoption_id,0)
		FROM members WHERE
		name LIKE ? OR surname LIKE ? OR given_name LIKE ? OR zi LIKE ? OR hao LIKE ? OR generation_word LIKE ? OR
		native_place LIKE ? OR current_place LIKE ? OR title LIKE ? OR occupation LIKE ? OR education LIKE ? OR biography LIKE ? OR
		birth_gregorian LIKE ? OR death_gregorian LIKE ?
		ORDER BY generation, id
		LIMIT 50`, q, q, q, q, q, q, q, q, q, q, q, q, q, q)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	defer rows.Close()

	members := []Member{}
	for rows.Next() {
		var m Member
		if err := rows.Scan(&m.ID, &m.Generation, &m.Branch, &m.BranchID, &m.Surname, &m.GivenName, &m.Name, &m.Zi, &m.Hao,
			&m.GenerationWord, &m.Rank, &m.Gender, &m.FatherID, &m.MotherID, &m.MotherSpouseID,
			&m.ClanType, &m.RecordType, &m.FosterFatherID, &m.BirthFatherText, &m.BirthCalendar, &m.BirthGregorian, &m.BirthLunar, &m.BirthGanzhi, &m.BirthEra,
			&m.DeathGregorian, &m.DeathLunar, &m.DeathGanzhi, &m.DeathEra, &m.Lifespan,
			&m.NativePlace, &m.CurrentPlace, &m.Title, &m.Occupation, &m.Education, &m.Biography, &m.BurialPlace, &m.BurialLng, &m.BurialLat, &m.Portrait, &m.MarriedOut, &m.FormerName, &m.Phone, &m.LineageSide, &m.LineageAdoptionID); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		members = append(members, m)
	}
	applyMemberBioTexts(members, memberBioTextMap(h.DB))
	applyParentRefFixList(h.DB, members) // father_id 指向女性 → 按生母返回（只改响应）
	attachFatherNames(h.DB, memberPtrs(members))
	viewerID := FindMemberByName(h.DB, c.GetString("username"))
	SanitizeMembers(members, c.GetString("role"), viewerID, c.GetString("branch"), h.DB)
	c.JSON(http.StatusOK, members)
}

type childAdoptRow struct {
	kind           string
	fatherID       int64
	motherID       int64
	motherSpouseID int64
	motherLinkedID int64 // 读时归一后的 mother_spouse_id 关联成员（嗣母本人）
	motherOwnerID  int64 // mother_spouse_id 记录所属成员（嗣父本人，father_id 未记时靠它认）
	motherSpouseNm string
}

// Children 获取某成员的子女列表（按长幼排序，含嫡庶标记）
// GET /api/members/:id/children
//
// 拉取口径（查询时推导，不改个人数据）：
//   - 亲生子女：father_id/mother_id = 本人；
//   - 嗣子/义子：过继记录挂本人（嗣父/嗣母，嗣母可为配偶记录
//     mother_spouse_id 且该记录关联本人）或挂本人的配偶（另一侧自动
//     带出：嗣父的唯一配偶即嗣母、嗣母的唯一配偶即嗣父，多配偶且
//     母亲未记不硬分）；kind 的养/义/继等写法同口径，只挂母亲一侧
//     （father_id=0）也进子女栏；
//   - 子女母亲称呼分清生母/嗣母/养母（child_mother_*），母亲为族内
//     成员时带成员 id 直达成员页（一人一页）；养/义/嗣子女另带
//     生父（father_id/birth_father_text）与生母名（mother_spouse_name）
//     供前端与类型标签一并显示生父母名字。
func (h *MemberHandler) Children(c *gin.Context) {
	id, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	children, err := childrenOf(h.DB, id)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	applyMemberBioTexts(children, memberBioTextMap(h.DB))
	applyParentRefFixList(h.DB, children) // 父母字段规范化（只改响应）
	viewerID := FindMemberByName(h.DB, c.GetString("username"))
	SanitizeMembers(children, c.GetString("role"), viewerID, c.GetString("branch"), h.DB)
	c.JSON(http.StatusOK, children)
}

// childrenOf 子女栏成员（含过继/出继/入赘女婿，女婿排尾）。
// 子女集合/标签口径不变（作者统一口径）；返回前按长幼排序
// （手动序优先、自动长幼兜底、入赘恒排尾，见 child_order.go）。
func childrenOf(db *sql.DB, id int64) ([]Member, error) {
	h := &MemberHandler{DB: db}
	// 关联成员读时归一：本次请求只解析一次，后面唯一配偶判断/过继挂靠/
	// 母亲称呼都复用它（P1：避免循环里反复全表 Resolve）。
	resolved := dbpkg.ResolveSpouseLinkedMembers(db)
	partners := partnerMemberIDsWithLinks(db, id, resolved)
	ids := []int64{id}
	for pid := range partners {
		ids = append(ids, pid)
	}
	idSet := map[int64]bool{}
	for _, v := range ids {
		idSet[v] = true
	}
	idList := make([]string, len(ids))
	for i, v := range ids {
		idList[i] = strconv.FormatInt(v, 10)
	}
	inIDs := strings.Join(idList, ",")
	// 过继记录 mother_spouse_id 指向的配偶记录可能未回填 linked_member_id，
	// 必须把读时归一后关联到本人/配偶的配偶记录 id 也纳入查询，否则
	// 夫妻互指 + 过继挂 father_id+mother_spouse_id 时嗣母成员页会漏嗣子。
	spouseIDs := []string{"0"}
	if rows, err := db.Query(`SELECT id, member_id FROM spouses`); err == nil {
		for rows.Next() {
			var sid, owner int64
			if rows.Scan(&sid, &owner) != nil {
				continue
			}
			if idSet[owner] || idSet[resolved[sid]] {
				spouseIDs = append(spouseIDs, strconv.FormatInt(sid, 10))
			}
		}
		rows.Close()
	}
	spouseIn := strings.Join(spouseIDs, ",")
	rows, err := h.DB.Query(`SELECT id, generation, branch, branch_id, surname, given_name, name, zi, hao, generation_word,
		rank, gender, father_id, mother_id, mother_spouse_id, clan_type, record_type, foster_father_id, COALESCE(birth_father_text,''),
		birth_calendar, birth_gregorian, birth_lunar, birth_ganzhi, birth_era, death_gregorian, death_lunar, death_ganzhi, death_era,
		lifespan, native_place, current_place, title, occupation, education, biography, burial_place, COALESCE(burial_lng,0), COALESCE(burial_lat,0), portrait, married_out, former_name, phone, lineage_side, COALESCE(lineage_adoption_id,0)
		FROM members WHERE father_id = ? OR mother_id = ?
		OR id IN (SELECT member_id FROM member_adoptions
			WHERE (father_id IN (`+inIDs+`) OR mother_id IN (`+inIDs+`)
				OR mother_spouse_id IN (`+spouseIn+`))
			AND COALESCE(NULLIF(TRIM(kind),''),'嗣父') <> '嗣祖')
		ORDER BY gender DESC, id`, id, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	children := []Member{}
	for rows.Next() {
		var m Member
		if err := rows.Scan(&m.ID, &m.Generation, &m.Branch, &m.BranchID, &m.Surname, &m.GivenName, &m.Name, &m.Zi, &m.Hao,
			&m.GenerationWord, &m.Rank, &m.Gender, &m.FatherID, &m.MotherID, &m.MotherSpouseID,
			&m.ClanType, &m.RecordType, &m.FosterFatherID, &m.BirthFatherText, &m.BirthCalendar, &m.BirthGregorian, &m.BirthLunar, &m.BirthGanzhi, &m.BirthEra,
			&m.DeathGregorian, &m.DeathLunar, &m.DeathGanzhi, &m.DeathEra, &m.Lifespan,
			&m.NativePlace, &m.CurrentPlace, &m.Title, &m.Occupation, &m.Education, &m.Biography, &m.BurialPlace, &m.BurialLng, &m.BurialLat, &m.Portrait, &m.MarriedOut, &m.FormerName, &m.Phone, &m.LineageSide, &m.LineageAdoptionID); err != nil {
			return nil, err
		}
		children = append(children, m)
	}
	// 过继双向显示（1.4.7 过继双挂口径，始终开）：
	// 继父/嗣父/养父页、嗣母/养母页子女栏含继子/嗣子/义子并标关系；
	// 生父/生母页仍显示出继子并标「出继」。
	adoptsByChild := map[int64][]childAdoptRow{}
	if ars, aerr := h.DB.Query(`SELECT a.member_id, COALESCE(NULLIF(TRIM(a.kind),''),'嗣父'), COALESCE(a.father_id,0),
		COALESCE(a.mother_id,0), COALESCE(a.mother_spouse_id,0),
		COALESCE(ms.member_id,0), COALESCE(ms.name,'')
		FROM member_adoptions a LEFT JOIN spouses ms ON ms.id = a.mother_spouse_id
		WHERE COALESCE(NULLIF(TRIM(a.kind),''),'嗣父') <> '嗣祖' ORDER BY a.sort_order, a.id`); aerr == nil {
		for ars.Next() {
			var mid int64
			var ar childAdoptRow
			if ars.Scan(&mid, &ar.kind, &ar.fatherID, &ar.motherID, &ar.motherSpouseID,
				&ar.motherOwnerID, &ar.motherSpouseNm) == nil {
				// 读时归一：mother_spouse_id 记录关联的成员（P1）
				ar.motherLinkedID = resolved[ar.motherSpouseID]
				adoptsByChild[mid] = append(adoptsByChild[mid], ar)
			}
		}
		ars.Close()
	}
	motherLabelOf := adoptMotherLabel
	kept := children[:0]
	for _, ch := range children {
		isBio := ch.FatherID == id || ch.MotherID == id
		rel := ""
		var relAdopt *childAdoptRow
		for i := range adoptsByChild[ch.ID] {
			ar := &adoptsByChild[ch.ID][i]
			switch {
			case ar.fatherID == id:
				rel = adoptFatherLabel(ar.kind) // 嗣父/养父/义父/继父
			case ar.motherID == id || ar.motherLinkedID == id:
				// 只挂嗣母一侧（father_id=0）同样进子女栏
				rel = motherLabelOf(ar.kind)
			case ar.motherOwnerID == id && ar.fatherID == 0:
				// 嗣母是本人配偶记录、嗣父未记：本人即嗣父一侧
				rel = adoptFatherLabel(ar.kind)
			case partners[ar.fatherID] && ar.motherID == 0 && ar.motherSpouseID == 0 &&
				isSoleSpousePersonWithLinks(h.DB, id, ar.fatherID, resolved):
				// 过继只挂嗣父一侧：其唯一配偶自动带出为嗣母/养母
				rel = motherLabelOf(ar.kind)
			case ar.fatherID == 0 && partners[ar.motherID] &&
				isSoleSpousePersonWithLinks(h.DB, id, ar.motherID, resolved):
				rel = adoptFatherLabel(ar.kind)
			case ar.fatherID == 0 && partners[ar.motherLinkedID] &&
				isSoleSpousePersonWithLinks(h.DB, id, ar.motherLinkedID, resolved):
				rel = adoptFatherLabel(ar.kind)
			case ar.fatherID == 0 && partners[ar.motherOwnerID] &&
				isSoleSpousePersonWithLinks(h.DB, id, ar.motherOwnerID, resolved):
				// 嗣母配偶记录挂在配偶名下（配偶即嗣父），本人为嗣母一侧
				rel = motherLabelOf(ar.kind)
			}
			if rel != "" {
				relAdopt = ar
				break
			}
		}
		if rel == "" && !isBio {
			continue // 只是配偶的过继子女且母亲未记/多配偶：不硬分到本人名下
		}
		switch {
		case rel != "":
			ch.ChildAdoptKind = rel
		case isBio && len(adoptsByChild[ch.ID]) > 0:
			ch.ChildAdoptKind = "出继"
		}
		// 子女母亲显示（称呼分清生母/嗣母/养母，查询时推导不写库）
		fillChildMother(h.DB, id, &ch, relAdopt, motherLabelOf, resolved)
		// 生母为配偶记录时带出名字：前端显示养/义/嗣子女的生父母名字
		// （生父靠 father_id 查名或 birth_father_text，生母成员靠 mother_id 查名）
		if ch.MotherSpouseID > 0 && ch.MotherSpouseName == "" {
			linked := resolved[ch.MotherSpouseID]
			var nm, sn, gn string
			if h.DB.QueryRow(`SELECT COALESCE(name,''), COALESCE(surname,''), COALESCE(given_name,'')
				FROM spouses WHERE id = ?`, ch.MotherSpouseID).Scan(&nm, &sn, &gn) == nil {
				if linked > 0 {
					ch.MotherSpouseName = memberDisplayName(h.DB, linked)
				} else {
					ch.MotherSpouseName = personName(nm, sn, gn)
				}
			}
		}
		kept = append(kept, ch)
	}
	children = kept
	// 入赘挂岳父（显示层，始终开）：岳父页子女栏含女婿并标「入赘」，子女沿
	// 女婿线；女婿生父数据不动，只是显示层挂靠。
	{
		seen := map[int64]bool{}
		for _, ch := range children {
			seen[ch.ID] = true
		}
		for silID, info := range ruzhuiHangFromDB(h.DB) {
			if info.FatherInLawID != id || seen[silID] {
				continue
			}
			var m Member
			err := h.DB.QueryRow(`SELECT id, generation, branch, branch_id, surname, given_name, name, zi, hao, generation_word,
				rank, gender, father_id, mother_id, mother_spouse_id, clan_type, record_type, foster_father_id, COALESCE(birth_father_text,''),
				birth_calendar, birth_gregorian, birth_lunar, birth_ganzhi, birth_era, death_gregorian, death_lunar, death_ganzhi, death_era,
				lifespan, native_place, current_place, title, occupation, education, biography, burial_place, COALESCE(burial_lng,0), COALESCE(burial_lat,0), portrait, married_out, former_name, phone, lineage_side, COALESCE(lineage_adoption_id,0)
				FROM members WHERE id = ?`, silID).Scan(&m.ID, &m.Generation, &m.Branch, &m.BranchID, &m.Surname, &m.GivenName, &m.Name, &m.Zi, &m.Hao,
				&m.GenerationWord, &m.Rank, &m.Gender, &m.FatherID, &m.MotherID, &m.MotherSpouseID,
				&m.ClanType, &m.RecordType, &m.FosterFatherID, &m.BirthFatherText, &m.BirthCalendar, &m.BirthGregorian, &m.BirthLunar, &m.BirthGanzhi, &m.BirthEra,
				&m.DeathGregorian, &m.DeathLunar, &m.DeathGanzhi, &m.DeathEra, &m.Lifespan,
				&m.NativePlace, &m.CurrentPlace, &m.Title, &m.Occupation, &m.Education, &m.Biography, &m.BurialPlace, &m.BurialLng, &m.BurialLat, &m.Portrait, &m.MarriedOut, &m.FormerName, &m.Phone, &m.LineageSide, &m.LineageAdoptionID)
			if err != nil {
				continue
			}
			m.ChildAdoptKind = "入赘"
			children = append(children, m)
		}
	}
	sortChildList(db, id, children)
	return children, nil
}

// fillChildMother 子女列表母亲栏：过继子女标嗣母/养母（母亲未记时按
// 嗣父唯一配偶推导，如嗣女遗继某甲妻、过继只挂嗣父李乙夫一侧）；
// 亲生子女标生母（未记时按生父唯一配偶推定）。母亲为族内成员带
// 成员 id 直达成员页，只有配偶记录才带配偶记录 id。
// resolved 为读时归一的配偶↔成员关联表（P1：mother_spouse_id 记录自身
// 可能未回填 linked_member_id，必须用它把嗣母/生母解析到成员本人）。
func fillChildMother(db *sql.DB, selfID int64, ch *Member, ar *childAdoptRow, motherLabelOf func(string) string, resolved map[int64]int64) {
	set := func(label string, memberID, spouseID int64, name string) {
		if name == "" && memberID > 0 {
			name = memberDisplayName(db, memberID)
		}
		ch.ChildMotherLabel, ch.ChildMotherID, ch.ChildMotherSpouse, ch.ChildMotherName = label, memberID, spouseID, name
	}
	if ar != nil {
		label := motherLabelOf(ar.kind)
		switch {
		case ar.motherID > 0:
			set(label, ar.motherID, 0, "")
			return
		case ar.motherSpouseID > 0:
			linked := resolved[ar.motherSpouseID]
			if linked == 0 {
				linked = ar.motherLinkedID
			}
			if linked > 0 {
				set(label, linked, 0, "")
			} else {
				set(label, 0, ar.motherSpouseID, ar.motherSpouseNm)
			}
			return
		case ar.fatherID > 0:
			if mid, sid, name := soleSpouseOfWithLinks(db, ar.fatherID, resolved); mid > 0 || sid > 0 {
				// 推导出的嗣母恰是生母本人（生母改嫁嗣父等）：称生母不冒充嗣母
				if mid > 0 && mid == ch.MotherID {
					set("生母", mid, 0, name)
				} else {
					set(label, mid, sid, name)
				}
				return
			}
		}
	}
	// 亲生口径
	switch {
	case ch.MotherID > 0:
		set("生母", ch.MotherID, 0, "")
	case ch.MotherSpouseID > 0:
		linked := resolved[ch.MotherSpouseID]
		var name string
		if linked == 0 {
			_ = db.QueryRow(`SELECT COALESCE(name,'') FROM spouses WHERE id = ?`, ch.MotherSpouseID).Scan(&name)
		}
		if linked > 0 {
			set("生母", linked, 0, "")
		} else {
			set("生母", 0, ch.MotherSpouseID, name)
		}
	case ch.FatherID > 0:
		if mid, sid, name := soleSpouseOfWithLinks(db, ch.FatherID, resolved); mid > 0 || sid > 0 {
			set("生母", mid, sid, name)
		}
	}
}

// ruzhuiHangInfo 入赘挂岳父推断结果（显示层，不改数据）。
type ruzhuiHangInfo struct {
	WifeID        int64
	FatherInLawID int64
}

// ruzhuiHangFromDB 推断全部赘婿的妻与岳父：口径与前端 decorateRuzhuiHang 一致——
// clan_type 标入赘的男性，妻靠其子女 mother_id 指向的本谱女性推断（子女最多者，
// 并列取 id 小者）；已有本谱生父/生母者不挂（维持原挂法）。
func ruzhuiHangFromDB(db *sql.DB) map[int64]ruzhuiHangInfo {
	out := map[int64]ruzhuiHangInfo{}
	rows, err := db.Query(`SELECT id, COALESCE(clan_type,''), COALESCE(father_id,0), COALESCE(mother_id,0), gender FROM members`)
	if err != nil {
		return out
	}
	type person struct {
		clanType string
		fatherID int64
		motherID int64
		gender   int
	}
	byID := map[int64]person{}
	var silIDs []int64
	for rows.Next() {
		var id, fid, mid int64
		var ct string
		var gender int
		if err := rows.Scan(&id, &ct, &fid, &mid, &gender); err != nil {
			continue
		}
		byID[id] = person{ct, fid, mid, gender}
		if gender == 1 && isRuzhuiClanType(ct) {
			silIDs = append(silIDs, id)
		}
	}
	rows.Close()
	if len(silIDs) == 0 {
		return out
	}
	// 子女 mother_id 计数：father_id = 赘婿
	counts := map[int64]map[int64]int{}
	crows, err := db.Query(`SELECT COALESCE(father_id,0), COALESCE(mother_id,0) FROM members WHERE COALESCE(father_id,0) > 0 AND COALESCE(mother_id,0) > 0`)
	if err != nil {
		return out
	}
	for crows.Next() {
		var fid, mid int64
		if err := crows.Scan(&fid, &mid); err != nil {
			continue
		}
		if counts[fid] == nil {
			counts[fid] = map[int64]int{}
		}
		counts[fid][mid]++
	}
	crows.Close()
	for _, silID := range silIDs {
		self := byID[silID]
		if _, ok := byID[self.fatherID]; self.fatherID > 0 && ok {
			continue
		}
		if _, ok := byID[self.motherID]; self.motherID > 0 && ok {
			continue
		}
		var wifeID int64
		best := 0
		for mid, n := range counts[silID] {
			w, ok := byID[mid]
			if !ok || w.gender != 2 {
				continue
			}
			if n > best || (n == best && (wifeID == 0 || mid < wifeID)) {
				best, wifeID = n, mid
			}
		}
		if wifeID == 0 {
			continue
		}
		fil := byID[wifeID].fatherID
		if fil <= 0 || fil == silID {
			continue
		}
		if _, ok := byID[fil]; !ok {
			continue
		}
		out[silID] = ruzhuiHangInfo{WifeID: wifeID, FatherInLawID: fil}
	}
	return out
}

// MemberWithSpouses 成员详情（含配偶列表）
type MemberWithSpouses struct {
	Member
	Spouses []Spouse `json:"spouses"`
}

// GetWithSpouses 获取成员详情（含配偶列表）
// GET /api/members/:id/detail
func (h *MemberHandler) GetWithSpouses(c *gin.Context) {
	id, _ := strconv.ParseInt(c.Param("id"), 10, 64)

	var m Member
	err := h.DB.QueryRow(`SELECT id, generation, branch, branch_id, surname, given_name, name, zi, hao, generation_word,
		rank, gender, father_id, mother_id, mother_spouse_id, clan_type, record_type, foster_father_id, birth_father_text,
		birth_calendar, birth_gregorian, birth_lunar, birth_ganzhi, birth_era, birth_hour,
		death_gregorian, death_lunar, death_ganzhi, death_era, death_hour, death_calendar,
		lifespan, native_place, current_place, title, occupation, education, biography, burial_place, COALESCE(burial_lng,0), COALESCE(burial_lat,0), portrait, married_out, former_name, phone, dna_haploid, dna_diploid, dna_mito, lineage_side, COALESCE(lineage_adoption_id,0)
		FROM members WHERE id = ?`, id).Scan(&m.ID, &m.Generation, &m.Branch, &m.BranchID, &m.Surname, &m.GivenName, &m.Name, &m.Zi, &m.Hao,
		&m.GenerationWord, &m.Rank, &m.Gender, &m.FatherID, &m.MotherID, &m.MotherSpouseID,
		&m.ClanType, &m.RecordType, &m.FosterFatherID, &m.BirthFatherText, &m.BirthCalendar, &m.BirthGregorian, &m.BirthLunar, &m.BirthGanzhi, &m.BirthEra, &m.BirthHour,
		&m.DeathGregorian, &m.DeathLunar, &m.DeathGanzhi, &m.DeathEra, &m.DeathHour, &m.DeathCalendar, &m.Lifespan,
		&m.NativePlace, &m.CurrentPlace, &m.Title, &m.Occupation, &m.Education, &m.Biography, &m.BurialPlace, &m.BurialLng, &m.BurialLat, &m.Portrait, &m.MarriedOut, &m.FormerName, &m.Phone, &m.DNAHaploid, &m.DNADiploid, &m.DNAMito, &m.LineageSide, &m.LineageAdoptionID)
	if err == sql.ErrNoRows {
		c.JSON(http.StatusNotFound, gin.H{"error": "成员不存在"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	// 父母字段规范化（只改响应，不改库）
	applyParentRefFixOne(h.DB, &m)
	// 曾用名重复 artifact：导入姓名把姓重复了一遍（如姓张、名某甲妻→某某甲妻），
	// 用户改名后曾用名自动记成「姓+现名」，不是真曾用名，详情不显示（只改响应）
	if m.FormerName != "" && m.Surname != "" && m.FormerName == m.Surname+m.Name {
		m.FormerName = ""
	}
	attachFatherNames(h.DB, []*Member{&m})

	// 生平统一：有 member_bio_entries 用聚合文本，没有则保留 members.biography 原值
	m.BiographyRaw = m.Biography
	if bio := memberBioText(h.DB, m.ID); bio != "" {
		m.Biography = bio
	}

	// 生肖：详情页用的是这个接口（/members/:id/detail），和 Get 一样在这里算
	m.Zodiac = zodiacOf(m.BirthGregorian, m.BirthLunar)

	// 过继/收养关系（嗣父/养父，可多个）——详情页的编辑框和展示都靠它
	m.Adoptions = loadAdoptions(h.DB, m.ID)
	m.fillAdoptFather()

	// 无嗣 / 迁居失联 标记
	h.DB.QueryRow(`SELECT COALESCE(no_heir,0), COALESCE(lost_contact,0) FROM members WHERE id=?`, id).
		Scan(&m.NoHeir, &m.LostContact)

	// 解密敏感字段
	m.DecryptSensitive(h.EncKey)

	// 隐私脱敏（超管/理事长/理事全可见，房支理事按房支，族员按五服）
	role := c.GetString("role")
	viewerID := FindMemberByName(h.DB, c.GetString("username"))
	SanitizeMember(&m, nil, role, viewerID, c.GetString("branch"), h.DB)

	// 访问审计：仅记录会触发脱敏的角色
	if viewerID > 0 && viewerSensitivity(role) < SensAdmin {
		distance := RelationDistance(h.DB, viewerID, id)
		LogPrivacyAccess(h.DB, c.GetString("username"), viewerID, id, distance)
	}

	// 查询配偶（双向：本人名下 + 本人被记在对方配偶列，读时认定含）
	resolved := dbpkg.ResolveSpouseLinkedMembers(h.DB)
	spWhere, spArgs := spouseBidirectionalWhereWithLinks(resolved, id)
	spouseRows, _ := h.DB.Query(`SELECT id, member_id, surname, given_name, name, type, family,
		birth_calendar, birth_gregorian, birth_lunar, birth_ganzhi, birth_era, birth_hour,
		death_gregorian, death_lunar, death_ganzhi, death_era, death_hour, death_calendar, COALESCE(occupation,''), COALESCE(education,''), COALESCE(biography,''), COALESCE(remark,''), COALESCE(portrait,''), COALESCE(phone,''), COALESCE(dna_haploid,''), COALESCE(dna_diploid,''), COALESCE(dna_mito,''), COALESCE(marital_status,''), COALESCE(sort_order,0), COALESCE(son_in_law_type,''), COALESCE(burial_place,''), COALESCE(burial_lng,0), COALESCE(burial_lat,0), COALESCE(linked_member_id,0)
		FROM spouses WHERE `+spWhere+spouseOrderClause, spArgs...)
	defer spouseRows.Close()

	spouses := []Spouse{}
	for spouseRows.Next() {
		var s Spouse
		spouseRows.Scan(&s.ID, &s.MemberID, &s.Surname, &s.GivenName, &s.Name, &s.Type, &s.Family,
			&s.BirthCalendar, &s.BirthGregorian, &s.BirthLunar, &s.BirthGanzhi, &s.BirthEra, &s.BirthHour,
			&s.DeathGregorian, &s.DeathLunar, &s.DeathGanzhi, &s.DeathEra, &s.DeathHour, &s.DeathCalendar,
			&s.Occupation, &s.Education, &s.Biography, &s.Remark, &s.Portrait, &s.Phone, &s.DNAHaploid, &s.DNADiploid, &s.DNAMito,
			&s.MaritalStatus, &s.SortOrder, &s.SonInLawType, &s.BurialPlace, &s.BurialLng, &s.BurialLat, &s.LinkedMemberID)
		s.fillMaritalDerived()
		spouses = append(spouses, s)
	}

	applySpouseLinks(spouses, resolved) // 读时归一（复用本次解析结果，不重复 Resolve）

	// 配偶栏双向拉取去重：一对夫妻可能有两条配偶记录（双方配偶列各一条），
	// 也可能只有一条（只记在对方配偶列，linked_member_id=本人）。同一对方
	// 只显示一条（优先 member_id=本人的记录，名分/婚次以它为准），并带
	// 对方成员 id/姓名供前端一人一页直达成员页。
	{
		seen := map[int64]int{} // 对方键（成员 id 或负的记录 id）-> spouses 下标
		deduped := spouses[:0]
		for _, sp := range spouses {
			sp.IsSelfRecord = sp.LinkedMemberID == id && sp.MemberID != id
			if sp.IsSelfRecord {
				sp.PartnerMemberID = sp.MemberID
			} else if sp.LinkedMemberID > 0 {
				sp.PartnerMemberID = sp.LinkedMemberID
			}
			if sp.PartnerMemberID > 0 {
				sp.PartnerName = memberDisplayName(h.DB, sp.PartnerMemberID)
				_ = h.DB.QueryRow(`SELECT COALESCE(generation,0) FROM members WHERE id = ?`,
					sp.PartnerMemberID).Scan(&sp.PartnerGeneration)
			}
			key := sp.PartnerMemberID
			if key == 0 {
				key = -sp.ID
			}
			if idx, dup := seen[key]; dup {
				if deduped[idx].IsSelfRecord && !sp.IsSelfRecord {
					deduped[idx] = sp // 优先本人名下记录
				}
				continue
			}
			seen[key] = len(deduped)
			deduped = append(deduped, sp)
		}
		spouses = deduped
	}

	// 传记正文以「生平条目」为准（spouses.biography 为遗留列）
	overlaySpouseBio(h.DB, spouses)

	// 解密 + 按角色脱敏配偶敏感字段
	decryptSpousesInPlace(spouses, h.EncKey)
	for i := range spouses {
		sanitizeSpouseByRole(&spouses[i], role)
	}

	c.JSON(http.StatusOK, MemberWithSpouses{Member: m, Spouses: spouses})
}

// Stats 数据统计
// GET /api/members/stats
func (h *MemberHandler) Stats(c *gin.Context) {
	bcond, bargs := BranchScope(c, h.DB, "branch_id")
	w := ""
	if bcond != "" {
		w = " WHERE " + bcond
	}
	and := func(extra string) string {
		if bcond == "" {
			return " WHERE " + extra
		}
		return " WHERE " + extra + " AND " + bcond
	}

	var total, alive, male, female, spouseCount, spouseAlive, spouseDead int
	h.DB.QueryRow(`SELECT COUNT(*) FROM members`+w, bargs...).Scan(&total)
	h.DB.QueryRow(`SELECT COUNT(*) FROM members`+and("(COALESCE(death_gregorian,'') = '' AND COALESCE(death_era,'') = '')"), bargs...).Scan(&alive)
	h.DB.QueryRow(`SELECT COUNT(*) FROM members`+and("gender = 1"), bargs...).Scan(&male)
	h.DB.QueryRow(`SELECT COUNT(*) FROM members`+and("gender = 2"), bargs...).Scan(&female)

	// 配偶：随其所属成员一并过滤
	// 「配偶在世」排除已离婚 / 已改嫁（人家已不是这一房的在婚配偶）；
	// 丧偶按卒年计（与改前一致），未填状态的老数据仍按有无卒年判断。
	spW, spAliveW, spDeadW := "", "", ""
	if bcond != "" {
		sub := "member_id IN (SELECT id FROM members WHERE " + bcond + ")"
		spW = " WHERE " + sub
		spAliveW = " WHERE " + sub + " AND (COALESCE(death_gregorian,'') = '' AND COALESCE(death_era,'') = '') AND COALESCE(marital_status,'') NOT IN ('离婚','改嫁')"
		spDeadW = " WHERE " + sub + " AND (COALESCE(death_gregorian,'') <> '' OR COALESCE(death_era,'') <> '')"
	} else {
		spAliveW = " WHERE COALESCE(death_gregorian,'') = '' AND COALESCE(death_era,'') = '' AND COALESCE(marital_status,'') NOT IN ('离婚','改嫁')"
		spDeadW = " WHERE COALESCE(death_gregorian,'') <> '' OR COALESCE(death_era,'') <> ''"
	}
	h.DB.QueryRow(`SELECT COUNT(*) FROM spouses`+spW, bargs...).Scan(&spouseCount)
	h.DB.QueryRow(`SELECT COUNT(*) FROM spouses`+spAliveW, bargs...).Scan(&spouseAlive)
	h.DB.QueryRow(`SELECT COUNT(*) FROM spouses`+spDeadW, bargs...).Scan(&spouseDead)

	// 各世代人数
	genRows, _ := h.DB.Query(`SELECT generation, COUNT(*) as cnt FROM members`+w+` GROUP BY generation ORDER BY generation`, bargs...)
	defer genRows.Close()
	genStats := []map[string]interface{}{}
	for genRows.Next() {
		var gen, cnt int
		genRows.Scan(&gen, &cnt)
		genStats = append(genStats, map[string]interface{}{"generation": gen, "count": cnt})
	}

	// 平均寿命
	var avgLifespan float64
	h.DB.QueryRow(`SELECT AVG(lifespan) FROM members`+and("lifespan > 0"), bargs...).Scan(&avgLifespan)

	// ===== 职业占比（成员 + 配偶合并；未填职业归「未知」）=====
	// 默认只统计在世者；前端可切「全部」（含已逝）。两套数据一次返回，切换无需重新请求。
	type nameCnt struct {
		Name  string `json:"name"`
		Count int    `json:"count"`
	}
	normOcc := func(o string) string {
		if o = strings.TrimSpace(o); o == "" {
			return "未知"
		}
		return o
	}
	collectOcc := func(livingOnly bool) ([]nameCnt, int, int) {
		occMap := map[string]int{}
		mq := `SELECT COALESCE(occupation,'') o FROM members`
		if livingOnly {
			mq += and("(death_gregorian = '' OR death_gregorian IS NULL)")
		} else {
			mq += w
		}
		if rows, err := h.DB.Query(mq, bargs...); err == nil {
			for rows.Next() {
				var o string
				if rows.Scan(&o) == nil {
					occMap[normOcc(o)]++
				}
			}
			rows.Close()
		}
		sq := `SELECT COALESCE(occupation,'') o FROM spouses`
		conds := []string{}
		if livingOnly {
			// 在世统计里的「配偶」：已离婚 / 已改嫁的不再算本房在世配偶（与 spouse_alive 同口径）
			conds = append(conds, "(death_gregorian = '' OR death_gregorian IS NULL) AND COALESCE(marital_status,'') NOT IN ('离婚','改嫁')")
		}
		if bcond != "" {
			conds = append(conds, "member_id IN (SELECT id FROM members"+w+")")
		}
		if len(conds) > 0 {
			sq += " WHERE " + strings.Join(conds, " AND ")
		}
		if rows, err := h.DB.Query(sq, bargs...); err == nil {
			for rows.Next() {
				var o string
				if rows.Scan(&o) == nil {
					occMap[normOcc(o)]++
				}
			}
			rows.Close()
		}
		list := []nameCnt{}
		for k, v := range occMap {
			list = append(list, nameCnt{k, v})
		}
		sort.Slice(list, func(i, j int) bool {
			if list[i].Count != list[j].Count {
				return list[i].Count > list[j].Count
			}
			return list[i].Name < list[j].Name
		})
		total, unknown := 0, 0
		for _, o := range list {
			total += o.Count
			if o.Name == "未知" {
				unknown = o.Count
			}
		}
		const occTop = 12
		out := []nameCnt{}
		if len(list) > occTop {
			rest := 0
			for _, o := range list[occTop:] {
				rest += o.Count
			}
			out = append(out, list[:occTop]...)
			out = append(out, nameCnt{"其他", rest})
		} else {
			out = list
		}
		return out, total, unknown
	}
	occOut, occTotal, occUnknown := collectOcc(true)           // 在世（默认）
	occAllOut, occAllTotal, occAllUnknown := collectOcc(false) // 全部

	// ===== 年龄结构（在世者，按出生公历年份估算）=====
	type ageBucket struct {
		Label string `json:"label"`
		Count int    `json:"count"`
	}
	bounds := []struct {
		Label string
		Lo    int
		Hi    int
	}{
		{"0-17 岁", 0, 17}, {"18-30 岁", 18, 30}, {"31-45 岁", 31, 45},
		{"46-60 岁", 46, 60}, {"61-75 岁", 61, 75}, {"76 岁以上", 76, 200},
	}
	counts := make([]int, len(bounds))
	ageKnown, ageUnknown, ageSum := 0, 0, 0
	curYear := time.Now().Year()
	addAge := func(birth string) {
		y := birthYearOf(birth)
		if y <= 0 {
			ageUnknown++
			return
		}
		age := curYear - y
		if age < 0 || age > 130 {
			ageUnknown++
			return
		}
		ageKnown++
		ageSum += age
		for i, b := range bounds {
			if age >= b.Lo && age <= b.Hi {
				counts[i]++
				break
			}
		}
	}
	if rows, err := h.DB.Query(`SELECT COALESCE(birth_gregorian,'') b FROM members`+and("(death_gregorian = '' OR death_gregorian IS NULL)"), bargs...); err == nil {
		for rows.Next() {
			var b string
			if rows.Scan(&b) == nil {
				addAge(b)
			}
		}
		rows.Close()
	}
	{
		sq := `SELECT COALESCE(birth_gregorian,'') b FROM spouses WHERE (death_gregorian = '' OR death_gregorian IS NULL) AND COALESCE(marital_status,'') NOT IN ('离婚','改嫁')`
		if bcond != "" {
			sq += " AND member_id IN (SELECT id FROM members" + w + ")"
		}
		if rows, err := h.DB.Query(sq, bargs...); err == nil {
			for rows.Next() {
				var b string
				if rows.Scan(&b) == nil {
					addAge(b)
				}
			}
			rows.Close()
		}
	}
	ageGroups := []ageBucket{}
	for i, b := range bounds {
		ageGroups = append(ageGroups, ageBucket{b.Label, counts[i]})
	}
	avgAge := 0.0
	if ageKnown > 0 {
		avgAge = float64(ageSum) / float64(ageKnown)
	}

	// 字辈数
	var uniqueSurnames int
	h.DB.QueryRow(`SELECT COUNT(DISTINCT generation_word) FROM members`+and("generation_word != ''"), bargs...).Scan(&uniqueSurnames)

	// 支系数（当前房支范围内的房支数）
	var uniqueBranches int
	if branchID, _ := strconv.ParseInt(c.Query("branch_id"), 10, 64); branchID > 0 {
		if bcond2, bargs2 := BranchScope(c, h.DB, "id"); bcond2 != "" {
			h.DB.QueryRow(`SELECT COUNT(*) FROM branches WHERE `+bcond2, bargs2...).Scan(&uniqueBranches)
		}
	} else {
		h.DB.QueryRow(`SELECT COUNT(*) FROM branches`).Scan(&uniqueBranches)
	}

	c.JSON(http.StatusOK, gin.H{
		"total":                  total + spouseCount,
		"alive":                  alive + spouseAlive,
		"deceased":               (total - alive) + spouseDead,
		"male":                   male,
		"female":                 female,
		"spouses":                spouseCount,
		"spouse_alive":           spouseAlive,
		"spouse_deceased":        spouseDead,
		"generations":            genStats,
		"avg_lifespan":           avgLifespan,
		"unique_surnames":        uniqueSurnames,
		"unique_branches":        uniqueBranches,
		"occupations":            occOut,
		"occupation_total":       occTotal,
		"occupation_unknown":     occUnknown,
		"occupations_all":        occAllOut,
		"occupation_total_all":   occAllTotal,
		"occupation_unknown_all": occAllUnknown,
		"age_groups":             ageGroups,
		"age_known":              ageKnown,
		"age_unknown":            ageUnknown,
		"avg_age":                avgAge,
	})
}

// GetSpousesAsMothers 获取某成员的所有配偶（供子女选择生母用）
// GET /api/members/:id/spouses-for-mother
func (h *MemberHandler) GetSpousesAsMothers(c *gin.Context) {
	id, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	resolved := dbpkg.ResolveSpouseLinkedMembers(h.DB)
	spWhere, spArgs := spouseBidirectionalWhereWithLinks(resolved, id)
	rows, err := h.DB.Query(`SELECT id, member_id, surname, given_name, name, type, family,
		birth_calendar, birth_gregorian, birth_lunar, birth_ganzhi, birth_era,
		death_gregorian, death_lunar, death_ganzhi, death_era, COALESCE(occupation,''), COALESCE(education,''), COALESCE(biography,''), COALESCE(remark,''), COALESCE(portrait,''), COALESCE(phone,''), COALESCE(dna_haploid,''), COALESCE(dna_diploid,''), COALESCE(dna_mito,''), COALESCE(marital_status,''), COALESCE(sort_order,0), COALESCE(son_in_law_type,''), COALESCE(linked_member_id,0)
		FROM spouses WHERE `+spWhere+spouseOrderClause, spArgs...)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	defer rows.Close()

	list := []Spouse{}
	for rows.Next() {
		var s Spouse
		rows.Scan(&s.ID, &s.MemberID, &s.Surname, &s.GivenName, &s.Name, &s.Type, &s.Family,
			&s.BirthCalendar, &s.BirthGregorian, &s.BirthLunar, &s.BirthGanzhi, &s.BirthEra,
			&s.DeathGregorian, &s.DeathLunar, &s.DeathGanzhi, &s.DeathEra,
			&s.Occupation, &s.Education, &s.Biography, &s.Remark, &s.Portrait, &s.Phone, &s.DNAHaploid, &s.DNADiploid, &s.DNAMito,
			&s.MaritalStatus, &s.SortOrder, &s.SonInLawType, &s.LinkedMemberID)
		s.fillMaritalDerived()
		list = append(list, s)
	}
	decryptSpousesInPlace(list, h.EncKey)
	role := c.GetString("role")
	for i := range list {
		sanitizeSpouseByRole(&list[i], role)
	}
	applySpouseLinks(list, resolved)
	c.JSON(http.StatusOK, list)
}

// birthYearOf 从出生日期字符串里取年份（注意：与 member_chuizhu.go 里的 yearOf 不同，那个返回字符串）（容错 "1950-03-12"、"1950"、"1950年3月" 等）
func birthYearOf(s string) int {
	digits := make([]byte, 0, 4)
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= '0' && c <= '9' {
			digits = append(digits, c)
			if len(digits) == 4 {
				y, _ := strconv.Atoi(string(digits))
				if y >= 1000 && y <= 2200 {
					return y
				}
				digits = digits[:0]
			}
		} else {
			digits = digits[:0]
		}
	}
	return 0
}
