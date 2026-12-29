package handler

import (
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
		COALESCE(birth_hour,''), COALESCE(death_hour,''), COALESCE(death_calendar,'lunar'), lifespan, native_place, current_place, title, occupation, education, biography, burial_place, portrait, married_out, former_name, phone, dna_haploid, dna_diploid, dna_mito, lineage_side, COALESCE(lineage_adoption_id,0)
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
		COALESCE(occupation,''), COALESCE(education,''), COALESCE(biography,''), COALESCE(remark,''), COALESCE(portrait,''), COALESCE(phone,''), COALESCE(dna_haploid,''), COALESCE(dna_diploid,''), COALESCE(dna_mito,''), COALESCE(marital_status,''), COALESCE(sort_order,0), COALESCE(son_in_law_type,''), COALESCE(linked_member_id,0)
		FROM spouses ORDER BY member_id, ` + spouseOrderColumns); spErr == nil {
		for spRows.Next() {
			var s Spouse
			if spRows.Scan(&s.ID, &s.MemberID, &s.Surname, &s.GivenName, &s.Name, &s.Type, &s.Family,
				&s.BirthCalendar, &s.BirthGregorian, &s.BirthLunar, &s.BirthGanzhi, &s.BirthEra,
				&s.DeathGregorian, &s.DeathLunar, &s.DeathGanzhi, &s.DeathEra,
				&s.BirthHour, &s.DeathHour, &s.DeathCalendar,
				&s.Occupation, &s.Education, &s.Biography, &s.Remark, &s.Portrait, &s.Phone, &s.DNAHaploid, &s.DNADiploid, &s.DNAMito,
				&s.MaritalStatus, &s.SortOrder, &s.SonInLawType, &s.LinkedMemberID) == nil {
				s.fillMaritalDerived()
				allSpouses[s.MemberID] = append(allSpouses[s.MemberID], s)
			}
		}
		spRows.Close()
	}

	// 配偶关联成员读时归一（不写库）：全量只解析一次再分发到各成员。
	// 切勿逐成员调用 normalizeSpouseLinks——它每次都全表扫描 members+spouses
	// 重新互证匹配，700 位有配偶成员就是 700 次全量解析，1400 人库实测
	// 接口耗时约 5 秒，用户服务器更慢时超过前端 10 秒超时，各世系视图
	// 全部空白、搜索定位无结果（实测）。
	resolvedLinks := dbpkg.ResolveSpouseLinkedMembers(h.DB)
	for mid := range allSpouses {
		for i := range allSpouses[mid] {
			allSpouses[mid][i].LinkedMemberID = resolvedLinks[allSpouses[mid][i].ID]
		}
	}

	members := []MemberWithSpouseList{}
	for rows.Next() {
		var m Member
		if err := rows.Scan(&m.ID, &m.Generation, &m.Branch, &m.BranchID, &m.Surname, &m.GivenName, &m.Name, &m.Zi, &m.Hao,
			&m.GenerationWord, &m.Rank, &m.Gender, &m.FatherID, &m.MotherID, &m.MotherSpouseID,
			&m.ClanType, &m.RecordType, &m.FosterFatherID, &m.BirthFatherText, &m.BirthCalendar, &m.BirthGregorian, &m.BirthLunar, &m.BirthGanzhi, &m.BirthEra,
			&m.DeathGregorian, &m.DeathLunar, &m.DeathGanzhi, &m.DeathEra,
			&m.BirthHour, &m.DeathHour, &m.DeathCalendar, &m.Lifespan,
			&m.NativePlace, &m.CurrentPlace, &m.Title, &m.Occupation, &m.Education, &m.Biography, &m.BurialPlace, &m.Portrait, &m.MarriedOut, &m.FormerName, &m.Phone, &m.DNAHaploid, &m.DNADiploid, &m.DNAMito, &m.LineageSide, &m.LineageAdoptionID); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}

		spouses := allSpouses[m.ID]
		if spouses == nil {
			spouses = []Spouse{}
		}
		members = append(members, MemberWithSpouseList{Member: m, Spouses: spouses})
	}

	// 传记正文以「生平条目」为准，覆盖遗留的 biography 列（谱树卡片读的是这个字段）
	overlayBioForList(h.DB, members)

	// 过继/收养关系（树图要按「承嗣父」双向挂载，并标出继/入继）
	adoptByMember := map[int64][]Adoption{}
	if ars, aerr := h.DB.Query(`SELECT a.id, a.member_id, a.father_id, COALESCE(f.name,''), COALESCE(a.father_text,''), COALESCE(a.mother_id,0), COALESCE(mo.name,''), COALESCE(a.kind,'嗣父'), COALESCE(a.note,'')
		FROM member_adoptions a LEFT JOIN members f ON f.id = a.father_id LEFT JOIN members mo ON mo.id = a.mother_id
		ORDER BY a.member_id, a.sort_order, a.id`); aerr == nil {
		for ars.Next() {
			var mid int64
			var a Adoption
			if ars.Scan(&a.ID, &mid, &a.FatherID, &a.FatherName, &a.FatherText, &a.MotherID, &a.MotherName, &a.Kind, &a.Note) == nil {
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
	// 配偶子女数（配偶资料列表页）：展平全部配偶一次填充，再按 id 写回
	{
		flat := []Spouse{}
		for _, sps := range allSpouses {
			flat = append(flat, sps...)
		}
		fillSpouseChildrenCounts(h.DB, flat)
		countByID := map[int64]int{}
		for _, sp := range flat {
			countByID[sp.ID] = sp.ChildrenCount
		}
		for i := range members {
			for j := range members[i].Spouses {
				members[i].Spouses[j].ChildrenCount = countByID[members[i].Spouses[j].ID]
			}
		}
	}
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
