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
	// 世系视图传 include_ancestors=1：房支范围外补直系祖先链（单线到始祖，标 direct_ancestor）
	scopeIDs, ancestorIDs := branchScopeWithAncestors(c, h.DB)
	if len(ancestorIDs) > 0 {
		ids := append([]int64{}, scopeIDs...)
		for id := range ancestorIDs {
			ids = append(ids, id)
		}
		bargs = make([]interface{}, len(ids))
		for i, id := range ids {
			bargs[i] = id
		}
		bcond = "id IN " + sqlInPlaceholders(len(ids))
	}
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

		m.DirectAncestor = ancestorIDs[m.ID]
		spouses := allSpouses[m.ID]
		if spouses == nil {
			spouses = []Spouse{}
		}
		members = append(members, MemberWithSpouseList{Member: m, Spouses: spouses})
	}

	// 手动长幼序（详情页拖动保存）：树图/谱书 compareSiblings 同父优先用。
	// 在父母字段规范化前附加，father_id 误写女性时按该母亲上下文取序。
	{
		ms := make([]Member, len(members))
		for i := range members {
			ms[i] = members[i].Member
		}
		attachChildSortOrders(h.DB, ms)
		for i := range members {
			members[i].Member.ChildSortOrder = ms[i].ChildSortOrder
		}
	}
	// linked/partner 读时归一（一次解析，不回写改库）：同谱夫妻配偶记录未回填
	// linked_member_id 时靠互证认定，前端 areSpouses 靠它认夫妻（无子女也不误报）。
	// 只补已有记录的 linked/partner，不给另一侧合成推导记录（双向补记录不在本批）。
	resolved := dbpkg.ResolveSpouseLinkedMembers(h.DB)
	for i := range members {
		for j := range members[i].Spouses {
			sp := &members[i].Spouses[j]
			if resolved[sp.ID] > 0 {
				sp.LinkedMemberID = resolved[sp.ID]
			}
			sp.PartnerMemberID = sp.LinkedMemberID
		}
	}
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
