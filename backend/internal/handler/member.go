package handler

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"familytree/internal/lunar"

	"github.com/gin-gonic/gin"
)

// Member 成员结构体（对应 members 表）
type Member struct {
	ID                int64              `json:"id"`
	Zodiac            string             `json:"zodiac"` // 生肖（按生年换算）
	Generation        int                `json:"generation"`
	Branch            string             `json:"branch"`
	BranchID          int64              `json:"branch_id"`
	Surname           string             `json:"surname"`
	GivenName         string             `json:"given_name"`
	Name              string             `json:"name"`
	Zi                string             `json:"zi"`
	Hao               string             `json:"hao"`
	GenerationWord    string             `json:"generation_word"`
	Rank              string             `json:"rank"`
	Gender            int                `json:"gender"`
	FatherID          int64              `json:"father_id"`
	FatherName        string             `json:"father_name"` // 只读：生父姓名（下拉标签「姓名（父名之子/女）」区分同名用）
	MotherID          int64              `json:"mother_id"`
	MotherSpouseID    int64              `json:"mother_spouse_id"`
	MotherSpouseName  string             `json:"mother_spouse_name"`
	ClanType          string             `json:"clan_type"`
	RecordType        string             `json:"record_type"`
	FosterFatherID    int64              `json:"foster_father_id"`             // 兼容旧逻辑：= 第一个「嗣父」的成员 id（图谱「出」标记/谱书仍读它）
	BirthFatherText   string             `json:"birth_father_text"`            // 入继：生父在谱外时的文本（如「城东王氏 王某某」）
	Adoptions         []Adoption         `json:"adoptions"`                    // 过继/收养关系（嗣父/养父，可多个；兼祧＝多个嗣父）
	AdoptFatherID     int64              `json:"adopt_father_id"`              // 承嗣父（首个「嗣父」，没有则「养父」）——树图双向挂载用
	AdoptKind         string             `json:"adopt_kind"`                   // 承嗣关系：「嗣父」/「养父」
	ChildAdoptKind    string             `json:"child_adopt_kind,omitempty"`   // 只读（子女列表）：与列表主人的承嗣关系「嗣父」/「养父」/「嗣母」/「养母」，亲生已出继为「出继」
	ChildSortOrder    *int               `json:"child_sort_order,omitempty"`   // 只读：生父名下手动长幼序（详情页拖动保存，树图/谱书共用）
	ChildMotherLabel  string             `json:"child_mother_label,omitempty"` // 只读（子女列表）：母亲称呼 生母/嗣母/养母（查询时推导，不写库）
	ChildMotherName   string             `json:"child_mother_name,omitempty"`
	ChildMotherID     int64              `json:"child_mother_member_id,omitempty"` // 母亲为族内成员时直达成员页（一人一页）
	ChildMotherSpouse int64              `json:"child_mother_spouse_id,omitempty"` // 母亲只有配偶记录时跳配偶页
	SonID             int64              `json:"son_id"`                           // 外纪：选儿子联动，非DB字段
	AccountPassword   string             `json:"account_password,omitempty"`       // 新增成员时按姓名算出的初始密码（非DB字段，仅在创建响应里返回；账号在首次登录时才建）
	BirthCalendar     string             `json:"birth_calendar"`                   // "solar" or "lunar"：录入/显示口径
	DirectAncestor    bool               `json:"direct_ancestor,omitempty"`
	BirthGregorian    string             `json:"birth_gregorian"`
	BirthLunar        string             `json:"birth_lunar"`
	BirthGanzhi       string             `json:"birth_ganzhi"`
	BirthEra          string             `json:"birth_era"`
	BirthHour         string             `json:"birth_hour"` // 时辰：子/丑/…/亥（空=不详）
	DeathHour         string             `json:"death_hour"`
	DeathCalendar     string             `json:"death_calendar"` // "solar" or "lunar"
	DeathGregorian    string             `json:"death_gregorian"`
	DeathLunar        string             `json:"death_lunar"`
	DeathGanzhi       string             `json:"death_ganzhi"`
	DeathEra          string             `json:"death_era"`
	Lifespan          int                `json:"lifespan"`
	NativePlace       string             `json:"native_place"`
	CurrentPlace      string             `json:"current_place"`
	Title             string             `json:"title"`
	Occupation        string             `json:"occupation"`
	Education         string             `json:"education"`
	Biography         string             `json:"biography"`     // 展示用生平：有 member_bio_entries 时为条目聚合文本，否则为 members.biography 原值
	BiographyRaw      string             `json:"biography_raw"` // members.biography 库中原值（仅接口返回；编辑成员其他字段时原样回写，避免聚合文本覆盖旧字段）
	BurialPlace       string             `json:"burial_place"`
	BurialLng         float64            `json:"burial_lng"` // 葬地经度（0=未打点）
	BurialLat         float64            `json:"burial_lat"` // 葬地纬度（0=未打点）
	Portrait          string             `json:"portrait"`
	MarriedOut        string             `json:"married_out"`
	FormerName        string             `json:"former_name"`
	Phone             string             `json:"phone"`
	DNAHaploid        string             `json:"dna_haploid"`
	DNADiploid        string             `json:"dna_diploid"`
	DNAMito           string             `json:"dna_mito"`
	HasBio            bool               `json:"has_bio"`                        // 是否有名人传记（世系图右上角金色卷轴标记）
	NoHeir            int                `json:"no_heir"`                        // 无嗣（1=无嗣，禁止新增子女，图谱标注「无嗣」）
	LostContact       int                `json:"lost_contact"`                   // 迁居外地失联（1=存殁未详，不进生日/祭日，图谱标注「存殁未详，子女未详」）
	LineageSide       string             `json:"lineage_side"`                   // 兼祧子女归属：生父 / 嗣父（空=老数据不分线，单线显示）
	LineageAdoptionID int64              `json:"lineage_adoption_id"`            // 兼祧子女「按房」归属：0=本生/生父房；>0=member_adoptions.id（指父亲那一房）
	ParentRefFixed    bool               `json:"parent_ref_fixed,omitempty"`     // 只读：原 father_id 指向女性，响应已按生母纠正（保存后写回）
	FatherRefIsFemale bool               `json:"father_ref_is_female,omitempty"` // 只读：father_id 仍指向女性（有母记录时不自动迁移）
	GenerationChanges []GenerationChange `json:"generation_changes,omitempty"`   // 只读：本次保存自动顺移的世代变化（谁从几世变几世）
}

// MemberHandler 成员处理器
type MemberHandler struct {
	DataDir string
	DB      *sql.DB
	EncKey  string // AES-256 加密密钥（hex 编码）
}

// List 返回全部成员
func (h *MemberHandler) List(c *gin.Context) {
	branchID, _ := strconv.ParseInt(c.Query("branch_id"), 10, 64)
	includeChildren := c.Query("include_children") == "1" || c.Query("include_children") == "true"

	q := `SELECT id, generation, branch, branch_id, surname, given_name, name, zi, hao, generation_word,
		rank, gender, father_id, mother_id, mother_spouse_id, clan_type, record_type, foster_father_id, birth_father_text,
		birth_calendar, birth_gregorian, birth_lunar, birth_ganzhi, birth_era, death_gregorian, death_lunar, death_ganzhi, death_era,
		COALESCE(birth_hour,''), COALESCE(death_hour,''), COALESCE(death_calendar,'lunar'), lifespan, native_place, current_place, title, occupation, education, biography, burial_place, COALESCE(burial_lng,0), COALESCE(burial_lat,0), portrait, married_out, former_name, phone, dna_haploid, dna_diploid, dna_mito, lineage_side, COALESCE(lineage_adoption_id,0)
		FROM members`
	args := []interface{}{}
	if branchID > 0 {
		done := false
		if includeChildren {
			var p string
			if err := h.DB.QueryRow(`SELECT COALESCE(path,'') FROM branches WHERE id=?`, branchID).Scan(&p); err == nil && p != "" {
				q += ` WHERE branch_id IN (SELECT id FROM branches WHERE path = ? OR path LIKE ?)`
				args = append(args, p, p+".%")
				done = true
			}
		}
		if !done {
			q += ` WHERE branch_id = ?`
			args = append(args, branchID)
		}
	}
	q += ` ORDER BY generation, id`
	rows, err := h.DB.Query(q, args...)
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
			&m.DeathGregorian, &m.DeathLunar, &m.DeathGanzhi, &m.DeathEra,
			&m.BirthHour, &m.DeathHour, &m.DeathCalendar, &m.Lifespan,
			&m.NativePlace, &m.CurrentPlace, &m.Title, &m.Occupation, &m.Education, &m.Biography, &m.BurialPlace, &m.BurialLng, &m.BurialLat, &m.Portrait, &m.MarriedOut, &m.FormerName, &m.Phone, &m.DNAHaploid, &m.DNADiploid, &m.DNAMito, &m.LineageSide, &m.LineageAdoptionID); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		members = append(members, m)
	}
	// 只读生父名（下拉标签区分同名同辈用）
	attachFatherNames(h.DB, memberPtrs(members))
	// 生平统一：以 member_bio_entries 聚合文本为准，无条目时回退 members.biography（一次批量查询，不做 N+1）
	applyMemberBioTexts(members, memberBioTextMap(h.DB))
	// 批量附加过继关系（树图要用「承嗣父」做双向挂载）
	if len(members) > 0 {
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
		for i := range members {
			if ads, ok := adoptByMember[members[i].ID]; ok {
				members[i].Adoptions = ads
			}
			members[i].fillAdoptFather()
		}
	}

	// 父母字段规范化（只改响应，不改库）：father_id 指向女性的历史数据按生母返回
	attachChildSortOrders(h.DB, members)
	applyParentRefFixList(h.DB, members)
	// 解密敏感字段（出库后解密，再脱敏）
	DecryptMembers(members, h.EncKey)
	attachMemberFlags(h.DB, members)
	bioSet := bioFlagSet(h.DB)
	for i := range members {
		members[i].HasBio = bioSet[members[i].ID]
	}
	viewerID := FindMemberByName(h.DB, c.GetString("username"))
	SanitizeMembers(members, c.GetString("role"), viewerID, c.GetString("branch"), h.DB)
	c.JSON(http.StatusOK, members)
}

// attachFatherNames 批量填充只读字段 father_name（下拉/候选统一标签用：姓名（父名之子/女））。
// 只查本次用到的 father_id，一次查询；不修改成员真实姓名与库数据。
func attachFatherNames(db *sql.DB, members []*Member) {
	ids := make([]int64, 0)
	seen := map[int64]bool{}
	for _, m := range members {
		if m != nil && m.FatherID > 0 && !seen[m.FatherID] {
			seen[m.FatherID] = true
			ids = append(ids, m.FatherID)
		}
	}
	if len(ids) == 0 {
		return
	}
	ph := make([]string, len(ids))
	args := make([]interface{}, len(ids))
	for i, id := range ids {
		ph[i] = "?"
		args[i] = id
	}
	names := map[int64]string{}
	rows, err := db.Query(`SELECT id, COALESCE(name,'') FROM members WHERE id IN (`+strings.Join(ph, ",")+`)`, args...)
	if err != nil {
		return
	}
	for rows.Next() {
		var id int64
		var name string
		if rows.Scan(&id, &name) == nil {
			names[id] = name
		}
	}
	rows.Close()
	for _, m := range members {
		if m != nil && m.FatherID > 0 {
			if name, ok := names[m.FatherID]; ok {
				m.FatherName = name
			}
		}
	}
}

func memberPtrs(list []Member) []*Member {
	out := make([]*Member, len(list))
	for i := range list {
		out[i] = &list[i]
	}
	return out
}

// Get 返回单个成员
func (h *MemberHandler) Get(c *gin.Context) {
	id, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	var m Member
	err := h.DB.QueryRow(`SELECT id, generation, branch, branch_id, surname, given_name, name, zi, hao, generation_word,
		rank, gender, father_id, mother_id, mother_spouse_id, clan_type, record_type, foster_father_id, birth_father_text,
		birth_calendar, birth_gregorian, birth_lunar, birth_ganzhi, birth_era, death_gregorian, death_lunar, death_ganzhi, death_era,
		COALESCE(birth_hour,''), COALESCE(death_hour,''), COALESCE(death_calendar,'lunar'), lifespan, native_place, current_place, title, occupation, education, biography, burial_place, COALESCE(burial_lng,0), COALESCE(burial_lat,0), portrait, married_out, former_name, phone, dna_haploid, dna_diploid, dna_mito, lineage_side, COALESCE(lineage_adoption_id,0)
		FROM members WHERE id = ?`, id).Scan(&m.ID, &m.Generation, &m.Branch, &m.BranchID, &m.Surname, &m.GivenName, &m.Name, &m.Zi, &m.Hao,
		&m.GenerationWord, &m.Rank, &m.Gender, &m.FatherID, &m.MotherID, &m.MotherSpouseID,
		&m.ClanType, &m.RecordType, &m.FosterFatherID, &m.BirthFatherText, &m.BirthCalendar, &m.BirthGregorian, &m.BirthLunar, &m.BirthGanzhi, &m.BirthEra,
		&m.DeathGregorian, &m.DeathLunar, &m.DeathGanzhi, &m.DeathEra,
		&m.BirthHour, &m.DeathHour, &m.DeathCalendar, &m.Lifespan,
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
	attachFatherNames(h.DB, []*Member{&m})

	// 生平统一：有 member_bio_entries 用聚合文本，没有则保留 members.biography 原值
	m.BiographyRaw = m.Biography
	if bio := memberBioText(h.DB, m.ID); bio != "" {
		m.Biography = bio
	}

	// 生肖：按农历年算（有完整公历日期就精确到日，只有年份则按该年年中近似）
	m.Zodiac = zodiacOf(m.BirthGregorian, m.BirthLunar)

	// 解密敏感字段
	m.DecryptSensitive(h.EncKey)

	// 过继/收养关系（嗣父/养父，可多个）
	m.Adoptions = loadAdoptions(h.DB, m.ID)
	m.fillAdoptFather()

	// 隐私脱敏（超管/理事长/理事全可见，房支理事按房支，族员按五服）
	role := c.GetString("role")
	viewerID := FindMemberByName(h.DB, c.GetString("username"))
	SanitizeMember(&m, nil, role, viewerID, c.GetString("branch"), h.DB)

	// 访问审计：仅记录会触发脱敏的角色（非超管/理事长/理事）的敏感信息查看
	if viewerID > 0 && viewerSensitivity(role) < SensAdmin {
		distance := RelationDistance(h.DB, viewerID, id)
		LogPrivacyAccess(h.DB, c.GetString("username"), viewerID, id, distance)
	}

	c.JSON(http.StatusOK, m)
}

// ===== 世代防御（2026-12-24）=====
// 背景：老前端的 `props.members || [].find(...)` 运算符优先级 bug 让选生父时
// generation 变成 NaN，JSON 序列化成 null，Go 反序列化进 int 就是 0 ——
// 一次误保存把成员世代清零（李渊 id=1，证据：测试库 entity_versions v43/v44）。
// 口径：内纪世代必须 ≥ 1；外纪世代从 0 起编（外纪 1 世 = 0，李渊博 id=137 就是 0），允许 0。
// 处理：更新时请求里的世代非法（0/负数/漏传）→ 保留库中原值；库中原值也不合法 → 报错要求显式填对；
// 新增时内纪世代非法 → 400「世代必须 ≥ 1」。
func isWaijiRecord(recordType string) bool { return strings.TrimSpace(recordType) == "外纪" }

// generationValid 世代是否合法（外纪 ≥0；内纪及其它 ≥1）
func generationValid(recordType string, gen int) bool {
	if isWaijiRecord(recordType) {
		return gen >= 0
	}
	return gen >= 1
}

// generationErr 不合法世代的提示
func generationErr(recordType string) error {
	if isWaijiRecord(recordType) {
		return errors.New("世代不能为负数")
	}
	return errors.New("世代必须 ≥ 1")
}

// checkUpdateGeneration 更新前规整世代：非法请求值保留库中原值，原值也不合法才报错。
// m.RecordType 为空（精简/部分更新）时沿用库里的记录类型。
func checkUpdateGeneration(m *Member, old *Member) error {
	oldType, oldGen := "", 0
	if old != nil {
		oldType, oldGen = old.RecordType, old.Generation
	}
	rt := m.RecordType
	if strings.TrimSpace(rt) == "" {
		rt = oldType
	}
	if generationValid(rt, m.Generation) {
		return nil
	}
	if old != nil && generationValid(rt, oldGen) {
		m.Generation = oldGen // 不传/0/null → 保留原值，避免一次误提交把世代清零
		return nil
	}
	return generationErr(rt)
}

// Create 新增成员
func (h *MemberHandler) Create(c *gin.Context) {
	var m Member
	if err := c.ShouldBindJSON(&m); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	// 世代防御：新增时内纪必须给 ≥1 的世代（外纪允许 0）
	if !generationValid(m.RecordType, m.Generation) {
		c.JSON(http.StatusBadRequest, gin.H{"error": generationErr(m.RecordType).Error()})
		return
	}
	// 房支隔离：理事只能新增到自己房支或未分配
	if !checkCreateBranchAccess(c, h.DB, m.BranchID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "无权向其他房支新增成员"})
		return
	}
	// DNA 编码仅超级管理员/理事长可录入
	if r := c.GetString("role"); r != RoleSuperAdmin && r != RoleChief {
		m.DNAHaploid = ""
		m.DNADiploid = ""
		m.DNAMito = ""
	}
	// 理事提交 → 进入审核队列（理事长/超级管理员直接写库）
	if isElder(c) {
		submitDraft(h.DB, "member", "create", 0, m, c)
		return
	}
	uid, uname := currentUser(c)
	created, err := h.applyCreate(&m, uid, uname)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, created)
}

// Adoption 过继/收养关系（一人可多条：兼祧＝多个嗣父；养子＝养父）
type Adoption struct {
	ID             int64  `json:"id"`               // 关系主键（配对颜色按它稳定取模；编辑保存保留原 id）
	MemberID       int64  `json:"member_id"`        // 只读：被过继者（member_adoptions.member_id）
	FatherID       int64  `json:"father_id"`        // 嗣父/养父/嗣祖（本谱成员 id，0＝谱外）
	FatherName     string `json:"father_name"`      // 只读：联表取的名字
	FatherText     string `json:"father_text"`      // 谱外对象的姓名/出处
	MotherID       int64  `json:"mother_id"`        // 嗣母/养母（本谱女性成员 id，0=未填；配偶型嗣母见 MotherSpouseID）
	MotherSpouseID int64  `json:"mother_spouse_id"` // 嗣母/养母（嗣父配偶的 spouses.id，0=未填）
	MotherName     string `json:"mother_name"`      // 只读：联表取的名字（配偶优先，其次女性成员）
	Kind           string `json:"kind"`             // 嗣父 / 养父 / 嗣祖
	Note           string `json:"note"`
	RelKey         string `json:"rel_key"` // 只读：稳定键 member_id|father_id|kind|father_text（缺 id 时的兜底色号）
}

// adoptionRelKey 稳定配对键：一次过继 = member_id + father_id + kind（谱外再把 father_text 带上区分）
func adoptionRelKey(memberID int64, a Adoption) string {
	kind := strings.TrimSpace(a.Kind)
	if kind == "" {
		kind = "嗣父"
	}
	return strconv.FormatInt(memberID, 10) + "|" + strconv.FormatInt(a.FatherID, 10) + "|" + kind + "|" + strings.TrimSpace(a.FatherText)
}

// adoptionSig 关系签名（保存时在没有带 id 的老客户端请求里按它找回原行，尽量不换 id）
func adoptionSig(fatherID int64, fatherText, kind string) string {
	kind = strings.TrimSpace(kind)
	if kind == "" {
		kind = "嗣父"
	}
	return strconv.FormatInt(fatherID, 10) + "|" + kind + "|" + strings.TrimSpace(fatherText)
}

// markAdoptionReadFields 填只读字段（id 之外再给 member_id / rel_key，供各客户端做同色配对）
func markAdoptionReadFields(memberID int64, a *Adoption) {
	a.MemberID = memberID
	a.RelKey = adoptionRelKey(memberID, *a)
}

// fillAdoptFather 依据过继关系算出「承嗣父」：优先第一个本谱「嗣父」，其次「养父」
func (m *Member) fillAdoptFather() {
	m.AdoptFatherID = 0
	m.AdoptKind = ""
	for _, a := range m.Adoptions {
		if a.FatherID > 0 && a.Kind == "嗣父" {
			m.AdoptFatherID, m.AdoptKind = a.FatherID, "嗣父"
			return
		}
	}
	for _, a := range m.Adoptions {
		if a.FatherID > 0 && a.Kind == "养父" {
			m.AdoptFatherID, m.AdoptKind = a.FatherID, "养父"
			return
		}
	}
}

// saveAdoptions 保存某成员的过继/收养关系（整体替换），并把「第一个本谱嗣父」回写到
// members.foster_father_id（老逻辑：图谱「出」标记、谱书都读它）。
// 与旧实现的区别：尽量复用原来的 member_adoptions 行 id（请求带了 id 就用 id；老客户端没带 id
// 就按 father_id+kind+father_text 签名找回），只删除本次去掉的行。这样「同色配对」的色号
// 不会因为编辑保存而整体换号，刷新/翻页/再次编辑都稳定。
func saveAdoptions(db *sql.DB, memberID int64, list []Adoption) {
	tx, err := db.Begin()
	if err != nil {
		return
	}
	saveAdoptionsTx(tx, memberID, list)
	tx.Commit()
}

// sanitizeAdoptionMother 校验嗣母/养母两个 id 的口径，杜绝把配偶 id 当成员 id 存：
//   - mother_spouse_id 必须是嗣父本人的配偶，否则清掉；
//   - mother_id 必须是女性成员；若它其实是嗣父配偶的 spouses.id（旧版编辑页的误写），挪到 mother_spouse_id；
//   - 指向男性/不存在成员的 mother_id 清掉，宁可空着也不显示无关的人。
//
// 注意：这里只做校验纠正，不自动补空（用户清空嗣母后不会被后端填回）。
func sanitizeAdoptionMother(tx *sql.Tx, a Adoption) (motherID, motherSpouseID int64) {
	motherID, motherSpouseID = a.MotherID, a.MotherSpouseID
	if motherSpouseID > 0 {
		var owner int64
		if err := tx.QueryRow(`SELECT member_id FROM spouses WHERE id = ?`, motherSpouseID).Scan(&owner); err != nil || owner != a.FatherID {
			motherSpouseID = 0
		}
	}
	if motherID > 0 {
		var gender int
		err := tx.QueryRow(`SELECT COALESCE(gender,0) FROM members WHERE id = ?`, motherID).Scan(&gender)
		if err != nil || gender != 2 {
			if motherSpouseID == 0 && a.FatherID > 0 {
				var owner int64
				if err := tx.QueryRow(`SELECT member_id FROM spouses WHERE id = ?`, motherID).Scan(&owner); err == nil && owner == a.FatherID {
					motherSpouseID = motherID
				}
			}
			motherID = 0
		}
	}
	return motherID, motherSpouseID
}

// saveAdoptionsTx 在既有事务内整体替换过继/收养关系（导入落库与 saveAdoptions 共用），
// 并回写 members.foster_father_id。调用方负责提交/回滚。
func saveAdoptionsTx(tx *sql.Tx, memberID int64, list []Adoption) {
	type rowInfo struct {
		id  int64
		sig string
	}
	existing := []rowInfo{}
	if rows, err := tx.Query(`SELECT id, COALESCE(father_id,0), COALESCE(father_text,''), COALESCE(kind,'嗣父') FROM member_adoptions WHERE member_id=? ORDER BY id`, memberID); err == nil {
		for rows.Next() {
			var id, fid int64
			var ft, kind string
			if rows.Scan(&id, &fid, &ft, &kind) == nil {
				existing = append(existing, rowInfo{id: id, sig: adoptionSig(fid, ft, kind)})
			}
		}
		rows.Close()
	}
	byID := map[int64]bool{}
	for _, r := range existing {
		byID[r.id] = true
	}
	used := map[int64]bool{}
	firstFoster := int64(0)
	order := 0
	for _, a := range list {
		kind := strings.TrimSpace(a.Kind)
		if kind == "" {
			kind = "嗣父"
		}
		ft := strings.TrimSpace(a.FatherText)
		if a.FatherID == 0 && ft == "" {
			continue // 空行
		}
		reuseID := int64(0)
		if a.ID > 0 && byID[a.ID] && !used[a.ID] {
			reuseID = a.ID
		}
		if reuseID == 0 {
			sig := adoptionSig(a.FatherID, ft, kind)
			for _, r := range existing {
				if !used[r.id] && r.sig == sig {
					reuseID = r.id
					break
				}
			}
		}
		motherID, motherSpouseID := sanitizeAdoptionMother(tx, a)
		if reuseID > 0 {
			used[reuseID] = true
			tx.Exec(`UPDATE member_adoptions SET father_id=?, father_text=?, kind=?, mother_id=?, mother_spouse_id=?, note=?, sort_order=? WHERE id=? AND member_id=?`,
				a.FatherID, ft, kind, motherID, motherSpouseID, strings.TrimSpace(a.Note), order, reuseID, memberID)
		} else {
			tx.Exec(`INSERT INTO member_adoptions (member_id, father_id, father_text, kind, mother_id, mother_spouse_id, note, sort_order)
				VALUES (?,?,?,?,?,?,?,?)`, memberID, a.FatherID, ft, kind, motherID, motherSpouseID, strings.TrimSpace(a.Note), order)
		}
		order++
		if kind == "嗣父" && a.FatherID > 0 && firstFoster == 0 {
			firstFoster = a.FatherID
		}
	}
	for _, r := range existing {
		if !used[r.id] {
			tx.Exec(`DELETE FROM member_adoptions WHERE id=? AND member_id=?`, r.id, memberID)
		}
	}
	tx.Exec(`UPDATE members SET foster_father_id = ? WHERE id = ?`, firstFoster, memberID)
}

// loadAdoptions 读取某成员的全部过继/收养关系（含嗣父姓名）
func loadAdoptions(db *sql.DB, memberID int64) []Adoption {
	out := []Adoption{}
	rows, err := db.Query(`SELECT a.id, a.father_id, COALESCE(m.name,''), a.father_text,
		CASE WHEN mo.id IS NOT NULL THEN COALESCE(a.mother_id,0) ELSE 0 END,
		CASE WHEN ms.id IS NOT NULL THEN COALESCE(a.mother_spouse_id,0) WHEN msb.id IS NOT NULL AND mo.id IS NULL THEN COALESCE(a.mother_id,0) ELSE 0 END,
		COALESCE(NULLIF(ms.name,''), mo.name, msb.name, ''), a.kind, a.note
		FROM member_adoptions a
		LEFT JOIN members m ON m.id = a.father_id
		LEFT JOIN members mo ON mo.id = a.mother_id AND mo.gender = 2
		LEFT JOIN spouses ms ON ms.id = a.mother_spouse_id AND ms.member_id = a.father_id
		LEFT JOIN spouses msb ON msb.id = a.mother_id AND msb.member_id = a.father_id
		WHERE a.member_id = ? ORDER BY a.sort_order, a.id`, memberID)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var a Adoption
		if rows.Scan(&a.ID, &a.FatherID, &a.FatherName, &a.FatherText, &a.MotherID, &a.MotherSpouseID, &a.MotherName, &a.Kind, &a.Note) == nil {
			markAdoptionReadFields(memberID, &a)
			out = append(out, a)
		}
	}
	return out
}

// applyAdoptions 保存过继关系：请求里带了 adoptions（哪怕是空数组）才整体替换；
// 没带（例如成员列表那种精简表单）就保持原样，避免把已有关系清空。
// 新增时如果只给了旧的 foster_father_id，也补一条「嗣父」。
func applyAdoptions(db *sql.DB, memberID int64, m *Member) {
	if m.Adoptions == nil {
		if m.FosterFatherID > 0 {
			saveAdoptions(db, memberID, []Adoption{{FatherID: m.FosterFatherID, Kind: "嗣父"}})
		}
		return
	}
	saveAdoptions(db, memberID, m.Adoptions)
}

// applyCreate 实际执行新增成员（供直接写入与审核通过合并共用）
func (h *MemberHandler) applyCreate(m *Member, changedBy int, changedByName string) (*Member, error) {
	// 世代防御：内纪必须 ≥1（草稿审核也走这里）；外纪负数按 0（与导入同口径）
	if !generationValid(m.RecordType, m.Generation) {
		if isWaijiRecord(m.RecordType) {
			m.Generation = 0
		} else {
			return nil, generationErr(m.RecordType)
		}
	}
	// 姓氏为空 → 自动填本族姓（外姓入谱开关开时也一样，留空即本族姓，省事；用户可自己填别的姓）。
	// 开关只管「是否允许非本族姓」，不改变这条兜底规则。
	if m.Surname == "" {
		var familySurname string
		h.DB.QueryRow(`SELECT value FROM settings WHERE key = 'family_surname'`).Scan(&familySurname)
		m.Surname = familySurname
	}
	// 自动设置全名 = 姓氏 + 名字
	m.Name = m.Surname + m.GivenName
	// 父母字段规范化（写库前）：女性成员 id 被误写进 father_id 时移到 mother_id
	normalizeParentRefOnWrite(h.DB, m)
	// 世代自动顺移（2026-12-25）：新成员的生父/生母世代 >= 本人（或父辈无世代）时，
	// 以父/母为根整支重排（父无世代按子 - 1），新成员世代可能被顺移调整。
	genPlan, genErr := planGenerationShift(h.DB, 0, m)
	if genErr != nil {
		return nil, genErr
	}
	if genPlan != nil {
		m.Generation = genPlan.SelfGeneration
	}
	// 自动继承父亲的房支：新增成员未指定房支时，继承其生父（无生父时继承生母）的房支归属
	if m.BranchID == 0 && strings.TrimSpace(m.Branch) == "" {
		parentID := m.FatherID
		if parentID <= 0 {
			parentID = m.MotherID
		}
		if parentID > 0 {
			var fbid int64
			if err := h.DB.QueryRow(`SELECT COALESCE(branch_id,0) FROM members WHERE id = ?`, parentID).Scan(&fbid); err == nil && fbid > 0 {
				m.BranchID = fbid
			}
		}
	}
	// 同步房支：若 branch_id 给定则回填 branch 名称；否则若 branch 文本能匹配则回填 branch_id
	m.syncBranch(h.DB)
	// 自动根据名字和字辈派语适配字辈
	if m.GenerationWord == "" {
		m.GenerationWord = h.detectGenerationWord(m.GivenName, m.Branch, m.Generation)
	}
	// 自动填充农历和年号信息
	m.fillLunarInfo()
	// 加密敏感字段（入库）
	m.EncryptSensitive(h.EncKey)
	res, err := h.DB.Exec(`INSERT INTO members (generation, branch, branch_id, surname, given_name, name, zi, hao, generation_word,
		rank, gender, father_id, mother_id, mother_spouse_id, clan_type, record_type, foster_father_id, birth_father_text,
		birth_calendar, birth_gregorian, birth_lunar, birth_ganzhi, birth_era, death_gregorian, death_lunar, death_ganzhi, death_era,
		birth_hour, death_hour, death_calendar,
		lifespan, native_place, current_place, title, occupation, education, biography, burial_place, burial_lng, burial_lat, portrait, married_out, former_name, phone, dna_haploid, dna_diploid, dna_mito, lineage_side, lineage_adoption_id)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		m.Generation, m.Branch, m.BranchID, m.Surname, m.GivenName, m.Name, m.Zi, m.Hao, m.GenerationWord,
		m.Rank, m.Gender, m.FatherID, m.MotherID, m.MotherSpouseID, m.ClanType, m.RecordType, m.FosterFatherID, m.BirthFatherText,
		m.BirthCalendar, m.BirthGregorian, m.BirthLunar, m.BirthGanzhi, m.BirthEra, m.DeathGregorian, m.DeathLunar, m.DeathGanzhi, m.DeathEra,
		m.BirthHour, m.DeathHour, m.DeathCalendar,
		m.Lifespan, m.NativePlace, m.CurrentPlace, m.Title, m.Occupation, m.Education, m.Biography, m.BurialPlace, m.BurialLng, m.BurialLat, m.Portrait, m.MarriedOut, m.FormerName, m.Phone, m.DNAHaploid, m.DNADiploid, m.DNAMito, m.LineageSide, m.LineageAdoptionID)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	m.ID = id
	// 世代顺移落库（子树里其它成员；新成员本人的世代已随 INSERT 写入）
	if genPlan != nil && len(genPlan.Changes) > 0 {
		if err := applyGenerationPlan(h.DB, genPlan, id); err != nil {
			return nil, err
		}
		m.GenerationChanges = genPlan.Changes
	}
	// 外纪：选儿子联动，自动回填儿子的父母字段（女性成员选儿子 → 写 mother_id，不写 father_id）
	if m.SonID > 0 {
		if m.Gender == 2 {
			h.DB.Exec(`UPDATE members SET mother_id=? WHERE id=?`, id, m.SonID)
		} else {
			h.DB.Exec(`UPDATE members SET father_id=? WHERE id=?`, id, m.SonID)
			// 同时回填生母：取外纪成员的第一个正配
			var motherSpouseID sql.NullInt64
			h.DB.QueryRow(`SELECT id FROM spouses WHERE member_id=? AND type='正配' ORDER BY COALESCE(sort_order,0), id LIMIT 1`, id).Scan(&motherSpouseID)
			if motherSpouseID.Valid && motherSpouseID.Int64 > 0 {
				h.DB.Exec(`UPDATE members SET mother_spouse_id=? WHERE id=?`, motherSpouseID.Int64, m.SonID)
			}
		}
	}
	// 过继/收养关系（嗣父/养父，可多个）
	applyAdoptions(h.DB, id, m)
	// 回读关系（带 id / member_id / rel_key）并重算承嗣父，创建响应就能给前端配对颜色
	m.Adoptions = loadAdoptions(h.DB, id)
	m.fillAdoptFather()
	// 记录版本：新增即 v1 快照
	_ = recordVersion(h.DB, "member", id, m, changedBy, changedByName, "新增")
	// 新增成员：算出初始密码返回给前端展示（不建号；首次登录时才自动建号）。
	// 家族设置开了「固定初始密码」→ 用固定值；否则按姓名派生 12 位（与自动建号保持一致）
	if n := strings.TrimSpace(m.Name); n != "" {
		m.AccountPassword = InitialPassword(h.DB, func() string { return deriveNamePassword(n, memberPwSalt(h.DB)) })
	}
	return m, nil
}

// Update 更新成员
func (h *MemberHandler) Update(c *gin.Context) {
	id, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	var m Member
	if err := c.ShouldBindJSON(&m); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	// 世代防御（含草稿：先规整再入库/进审核队列）：请求里 0/负数/漏传 → 保留库中原值
	var oldGenRow *Member
	if o, err := fetchMemberRow(h.DB, id); err == nil {
		oldGenRow = o
	}
	if err := checkUpdateGeneration(&m, oldGenRow); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	// 房支隔离：理事只能改自己房支的成员，且不能把成员转到其他房支
	if !checkMemberBranchAccess(c, h.DB, id) {
		c.JSON(http.StatusForbidden, gin.H{"error": "无权修改其他房支的成员"})
		return
	}
	if !checkCreateBranchAccess(c, h.DB, m.BranchID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "无权将成员转入其他房支"})
		return
	}
	// DNA 编码仅超级管理员/理事长可修改，其余角色保持库中原值
	if r := c.GetString("role"); r != RoleSuperAdmin && r != RoleChief {
		var e1, e2, e3 string
		if err := h.DB.QueryRow(`SELECT COALESCE(dna_haploid,''), COALESCE(dna_diploid,''), COALESCE(dna_mito,'') FROM members WHERE id = ?`, id).Scan(&e1, &e2, &e3); err == nil {
			m.DNAHaploid = DecryptValue(e1, h.EncKey)
			m.DNADiploid = DecryptValue(e2, h.EncKey)
			m.DNAMito = DecryptValue(e3, h.EncKey)
		}
	}
	// 理事提交 → 进入审核队列
	if isElder(c) {
		submitDraft(h.DB, "member", "update", id, m, c)
		return
	}
	uid, uname := currentUser(c)
	if err := h.applyUpdate(id, &m, uid, uname); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, m)
}

// applyUpdate 实际执行更新成员
func (h *MemberHandler) applyUpdate(id int64, m *Member, changedBy int, changedByName string) error {
	var oldBranchID int64
	var oldBio string
	var haveOld bool
	// 记录修改前快照（若有旧记录）
	old, oldErr := fetchMemberRow(h.DB, id)
	if oldErr == nil {
		oldBranchID = old.BranchID
		oldBio = old.Biography
		haveOld = true
		_ = recordVersion(h.DB, "member", id, old, changedBy, changedByName, "修改")
	}
	// 世代防御（草稿审核等其它入口也走这里）：请求里世代非法 → 保留库中原值
	if err := checkUpdateGeneration(m, old); err != nil {
		return err
	}
	// 父母字段规范化（写库前）：女性成员 id 被误写进 father_id 时移到 mother_id
	normalizeParentRefOnWrite(h.DB, m)
	// 兼容旧前端：/members 返回的 biography 是生平条目聚合文本（BiographyRaw 才是库中原值）。
	// 若客户端把聚合文本原样 PUT 回来，不要用它覆盖 members.biography 原值 —— 保留旧值作回退。
	if haveOld {
		if agg := memberBioText(h.DB, id); agg != "" && m.Biography == agg && m.Biography != oldBio {
			m.Biography = oldBio
		}
	}
	// 自动设置全名 = 姓氏 + 名字（姓氏用成员自己的，外姓不会被换成本族姓）；
	// 开关开时允许把姓氏清空 → 回落本族姓，避免出现「无姓」成员（关时保持原样，不加强限制）
	if m.Surname == "" && AllowForeignSurname(h.DB) {
		var familySurname string
		h.DB.QueryRow(`SELECT value FROM settings WHERE key = 'family_surname'`).Scan(&familySurname)
		m.Surname = familySurname
	}
	m.Name = m.Surname + m.GivenName
	// 世代自动顺移（2026-12-25）：只改名字等其它字段不触发；改了世代/父母关系时，
	// 父/母世代冲突则按父系整支重排，本人世代变化则后代按相对层数跟随。
	genPlan, genErr := planGenerationShift(h.DB, id, m)
	if genErr != nil {
		return genErr
	}
	if genPlan != nil {
		m.Generation = genPlan.SelfGeneration
	}
	// 同步房支：若 branch_id 给定则回填 branch 名称；否则若 branch 文本能匹配则回填 branch_id
	m.syncBranch(h.DB)
	// 自动根据名字和字辈派语适配字辈
	if m.GenerationWord == "" {
		m.GenerationWord = h.detectGenerationWord(m.GivenName, m.Branch, m.Generation)
	}
	// 自动填充农历和年号信息
	m.fillLunarInfo()
	// 加密敏感字段（入库）
	m.EncryptSensitive(h.EncKey)
	_, err := h.DB.Exec(`UPDATE members SET generation=?, branch=?, branch_id=?, surname=?, given_name=?, name=?, zi=?, hao=?, generation_word=?,
		rank=?, gender=?, father_id=?, mother_id=?, mother_spouse_id=?, clan_type=?, record_type=?, foster_father_id=?, birth_father_text=?,
		birth_calendar=?, birth_gregorian=?, birth_lunar=?, birth_ganzhi=?, birth_era=?, death_gregorian=?, death_lunar=?, death_ganzhi=?, death_era=?,
		birth_hour=?, death_hour=?, death_calendar=?,
		lifespan=?, native_place=?, current_place=?, title=?, occupation=?, education=?, biography=?, burial_place=?, burial_lng=?, burial_lat=?, portrait=?, married_out=?, former_name=?, phone=?, dna_haploid=?, dna_diploid=?, dna_mito=?, lineage_side=?, lineage_adoption_id=?,
		updated_at=CURRENT_TIMESTAMP WHERE id=?`,
		m.Generation, m.Branch, m.BranchID, m.Surname, m.GivenName, m.Name, m.Zi, m.Hao, m.GenerationWord,
		m.Rank, m.Gender, m.FatherID, m.MotherID, m.MotherSpouseID, m.ClanType, m.RecordType, m.FosterFatherID, m.BirthFatherText,
		m.BirthCalendar, m.BirthGregorian, m.BirthLunar, m.BirthGanzhi, m.BirthEra, m.DeathGregorian, m.DeathLunar, m.DeathGanzhi, m.DeathEra,
		m.BirthHour, m.DeathHour, m.DeathCalendar,
		m.Lifespan, m.NativePlace, m.CurrentPlace, m.Title, m.Occupation, m.Education, m.Biography, m.BurialPlace, m.BurialLng, m.BurialLat, m.Portrait, m.MarriedOut, m.FormerName, m.Phone, m.DNAHaploid, m.DNADiploid, m.DNAMito, m.LineageSide, m.LineageAdoptionID, id)
	if err != nil {
		return err
	}
	m.ID = id
	// 世代顺移落库（子树里其它成员；本成员世代已随上面的 UPDATE 写入）
	if genPlan != nil && len(genPlan.Changes) > 0 {
		if err := applyGenerationPlan(h.DB, genPlan, id); err != nil {
			return err
		}
		m.GenerationChanges = genPlan.Changes
	}
	// 外纪：选儿子联动，自动回填儿子的父母字段（女性成员选儿子 → 写 mother_id，不写 father_id）
	if m.SonID > 0 {
		if m.Gender == 2 {
			h.DB.Exec(`UPDATE members SET mother_id=? WHERE id=?`, id, m.SonID)
		} else {
			h.DB.Exec(`UPDATE members SET father_id=? WHERE id=?`, id, m.SonID)
			// 同时回填生母：取外纪成员的第一个正配
			var motherSpouseID sql.NullInt64
			h.DB.QueryRow(`SELECT id FROM spouses WHERE member_id=? AND type='正配' ORDER BY COALESCE(sort_order,0), id LIMIT 1`, id).Scan(&motherSpouseID)
			if motherSpouseID.Valid && motherSpouseID.Int64 > 0 {
				h.DB.Exec(`UPDATE members SET mother_spouse_id=? WHERE id=?`, motherSpouseID.Int64, m.SonID)
			}
		}
	}
	// 过继/收养关系（嗣父/养父，可多个）
	applyAdoptions(h.DB, id, m)
	// 回读关系（带 id / member_id / rel_key）并重算承嗣父，更新响应就能给前端配对颜色
	m.Adoptions = loadAdoptions(h.DB, id)
	m.fillAdoptFather()
	// 房支变更：级联到后代（跟随旧房支或未分房的后代一起改）
	if oldBranchID != m.BranchID {
		cascadeBranchToDescendants(h.DB, id, oldBranchID, m.BranchID, m.Branch)
	}
	return nil
}

// Rename 改名：仅可修改名字（姓氏不可改），同步更新同名登录账号，旧名存入 former_name
// PUT /api/members/:id/rename
// 请求体：{ "given_name": "新名" }（surname 字段忽略，强制沿用原姓）
func (h *MemberHandler) Rename(c *gin.Context) {
	id, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	var req struct {
		GivenName string `json:"given_name"`
		Surname   string `json:"surname"` // 仅「外姓入谱」开关开时生效；关时忽略，沿用原姓（保持改前行为）
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误"})
		return
	}
	req.GivenName = strings.TrimSpace(req.GivenName)
	req.Surname = strings.TrimSpace(req.Surname)
	if req.GivenName == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "名不能为空"})
		return
	}
	// 房支隔离：理事只能改自己房支的成员
	if !checkMemberBranchAccess(c, h.DB, id) {
		c.JSON(http.StatusForbidden, gin.H{"error": "无权修改其他房支的成员"})
		return
	}
	// 理事提交 → 进入审核队列
	if isElder(c) {
		submitDraft(h.DB, "member", "rename", id, req, c)
		return
	}
	uid, uname := currentUser(c)
	res, err := h.applyRename(id, req.Surname, req.GivenName, uid, uname)
	if err != nil {
		if err == sql.ErrNoRows {
			c.JSON(http.StatusNotFound, gin.H{"error": "成员不存在"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, res)
}

// applyRename 实际执行改名，返回结果 map。
// newSurname 仅在「外姓入谱」开关开且非空时生效；否则沿用原姓（改前行为：姓氏不可改）。
func (h *MemberHandler) applyRename(id int64, newSurname, givenName string, changedBy int, changedByName string) (gin.H, error) {
	// 读取当前成员
	var oldName, oldSurname, formerName string
	err := h.DB.QueryRow(`SELECT name, surname, COALESCE(former_name,'') FROM members WHERE id = ?`, id).
		Scan(&oldName, &oldSurname, &formerName)
	if err == sql.ErrNoRows {
		return nil, err
	}
	if err != nil {
		return nil, err
	}

	newSurname = strings.TrimSpace(newSurname)
	if newSurname == "" || !AllowForeignSurname(h.DB) {
		newSurname = oldSurname // 姓氏不可改：沿用原姓
	}
	newName := newSurname + givenName

	// 曾用名：旧名若与新名不同且尚未记录，则追加
	if oldName != "" && oldName != newName {
		if formerName == "" {
			formerName = oldName
		} else {
			parts := strings.Split(formerName, "、")
			exists := false
			for _, p := range parts {
				if strings.TrimSpace(p) == oldName {
					exists = true
					break
				}
			}
			if !exists {
				formerName = formerName + "、" + oldName
			}
		}
	}

	// 记录改名前的快照
	if old, err := fetchMemberRow(h.DB, id); err == nil {
		_ = recordVersion(h.DB, "member", id, old, changedBy, changedByName, "改名")
	}

	// 更新成员姓名与曾用名
	_, err = h.DB.Exec(`UPDATE members SET surname=?, given_name=?, name=?, former_name=?, updated_at=CURRENT_TIMESTAMP WHERE id=?`,
		newSurname, givenName, newName, formerName, id)
	if err != nil {
		return nil, err
	}

	// 同步更新同名登录账号（若有）
	res, err := h.DB.Exec(`UPDATE users SET username=? WHERE username=?`, newName, oldName)
	userRenamed := false
	if err == nil {
		if n, _ := res.RowsAffected(); n > 0 {
			userRenamed = true
		}
	}

	return gin.H{
		"ok":           true,
		"id":           id,
		"name":         newName,
		"former_name":  formerName,
		"user_renamed": userRenamed,
	}, nil
}

// Delete 删除成员
func (h *MemberHandler) Delete(c *gin.Context) {
	id, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	// 房支隔离：理事只能删自己房支的成员
	if !checkMemberBranchAccess(c, h.DB, id) {
		c.JSON(http.StatusForbidden, gin.H{"error": "无权删除其他房支的成员"})
		return
	}
	// 理事提交 → 进入审核队列
	if isElder(c) {
		submitDraft(h.DB, "member", "delete", id, gin.H{"id": id}, c)
		return
	}
	uid, uname := currentUser(c)
	if err := h.applyDelete(id, uid, uname); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// applyDelete 实际执行删除成员（含级联）
func (h *MemberHandler) applyDelete(id int64, changedBy int, changedByName string) error {
	// 记录删除前快照
	if old, err := fetchMemberRow(h.DB, id); err == nil {
		_ = recordVersion(h.DB, "member", id, old, changedBy, changedByName, "删除")
	}
	// 级联删除配偶
	h.DB.Exec(`DELETE FROM spouses WHERE member_id = ?`, id)
	// 本人作为配偶被关联的记录（对侧配偶行）：清掉悬空关联，避免指向已删成员
	h.DB.Exec(`UPDATE spouses SET linked_member_id = 0 WHERE linked_member_id = ?`, id)
	// 级联删除资料来源（成员页区块，独立子表；不留孤儿行）
	h.DB.Exec(`DELETE FROM member_sources WHERE member_id = ?`, id)
	// 级联删除附件（含物理文件）
	rows, _ := h.DB.Query(`SELECT path FROM attachments WHERE member_id = ?`, id)
	if rows != nil {
		for rows.Next() {
			var p string
			if rows.Scan(&p) == nil && p != "" {
				absPath := filepath.Join(h.DataDir, "upload", filepath.Base(p))
				os.Remove(absPath)
			}
		}
		rows.Close()
	}
	h.DB.Exec(`DELETE FROM attachments WHERE member_id = ?`, id)
	_, err := h.DB.Exec(`DELETE FROM members WHERE id = ?`, id)
	return err
}

// syncBranch 同步房支字段：
//   - 若 branch_id > 0：用该房支名称回填 branch 文本
//   - 否则若 branch 文本非空：尝试按名称匹配房支表回填 branch_id
func (m *Member) syncBranch(db *sql.DB) {
	if m.BranchID > 0 {
		var name string
		if err := db.QueryRow(`SELECT name FROM branches WHERE id = ?`, m.BranchID).Scan(&name); err == nil && name != "" {
			m.Branch = name
		}
		return
	}
	b := strings.TrimSpace(m.Branch)
	if b != "" {
		var id int64
		if err := db.QueryRow(`SELECT id FROM branches WHERE name = ?`, b).Scan(&id); err == nil {
			m.BranchID = id
		}
	}
}

// cascadeBranchToDescendants 将某成员的房支变更级联到其后代：
// 从 memberID 出发，凡「跟随旧房支(branch_id==oldBid)或未分房(branch_id==0)」的后代都改为新分支；
// 遇到已是其它房支的后代则停止该支（分房保护）。返回被更新的后代数。
func cascadeBranchToDescendants(db *sql.DB, memberID, oldBid, newBid int64, newName string) int {
	count := 0
	queue := []int64{memberID}
	for len(queue) > 0 {
		parent := queue[0]
		queue = queue[1:]
		rows, err := db.Query(`SELECT id, COALESCE(branch_id,0) FROM members WHERE father_id = ?`, parent)
		if err != nil {
			continue
		}
		type child struct {
			id  int64
			bid int64
		}
		var children []child
		for rows.Next() {
			var c child
			if rows.Scan(&c.id, &c.bid) == nil {
				children = append(children, c)
			}
		}
		rows.Close()
		for _, c := range children {
			if c.bid == oldBid || c.bid == 0 {
				db.Exec(`UPDATE members SET branch_id=?, branch=? WHERE id=?`, newBid, newName, c.id)
				count++
				queue = append(queue, c.id)
			}
		}
	}
	return count
}

// genWordRow 字辈派语一行（成员字辈检测 / 导入导出共用）
type genWordRow struct {
	ID              int64
	Branch          string
	Poem            string
	WordsArray      string
	StartGeneration int
}

// loadGenWordRows 读取全部字辈派语（按 id 顺序）
func loadGenWordRows(db *sql.DB) []genWordRow {
	out := []genWordRow{}
	rows, err := db.Query(`SELECT id, COALESCE(branch,''), COALESCE(poem,''), COALESCE(words_array,''), COALESCE(start_generation,1) FROM generation_words ORDER BY id`)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var g genWordRow
		if err := rows.Scan(&g.ID, &g.Branch, &g.Poem, &g.WordsArray, &g.StartGeneration); err != nil {
			continue
		}
		out = append(out, g)
	}
	return out
}

// detectGenerationWord 根据名字和字辈派语自动适配字辈
// 规则：
//  1. 根据成员的世代（generation）和字辈派语的起始世代（start_generation），
//     算出该成员应使用的第 N 个字辈字；
//  2. 如果名字（given_name）的首字正好是该字辈字，则返回该字；
//  3. 否则扫描所有字辈派语，若名字首字匹配某个字辈字，返回该字；
//  4. 都不匹配则返回空字符串。
func (h *MemberHandler) detectGenerationWord(givenName, branch string, generation int) string {
	return matchGenerationWord(loadGenWordRows(h.DB), givenName, branch, generation)
}

// detectGenerationWordWithPoems 导入时用：库里已有的派语 + 本次 CSV 带来的派语一起参与匹配
// （空库首次导入时库里的 generation_words 还没写，只靠库里查不到字辈）。
// 同一支系+起始世代以本次文件里的派语为准（预览时库里可能还是旧派语）。
func (h *MemberHandler) detectGenerationWordWithPoems(givenName, branch string, generation int, extra []generationPoemSpec) string {
	rows := loadGenWordRows(h.DB)
	for _, spec := range extra {
		arr, _ := json.Marshal(spec.Chars)
		replaced := false
		for i := range rows {
			if rows[i].Branch == spec.Branch && rows[i].StartGeneration == spec.StartGeneration {
				rows[i].WordsArray = string(arr)
				rows[i].Poem = spec.Poem
				replaced = true
				break
			}
		}
		if !replaced {
			rows = append(rows, genWordRow{Branch: spec.Branch, Poem: spec.Poem, WordsArray: string(arr), StartGeneration: spec.StartGeneration})
		}
	}
	return matchGenerationWord(rows, givenName, branch, generation)
}

// matchGenerationWord 在一组派语里按「世代索引优先、全字兜底」匹配名字首字
func matchGenerationWord(list []genWordRow, givenName, branch string, generation int) string {
	if givenName == "" {
		return ""
	}
	firstRune := []rune(givenName)[0]
	for _, g := range list {
		// 支系过滤：如果字辈派语有支系且与成员支系不匹配，跳过
		if g.Branch != "" && branch != "" && g.Branch != branch {
			continue
		}
		words := parseWordsArray(g.WordsArray)
		if len(words) == 0 {
			continue
		}
		// 根据世代计算应使用的字辈字索引
		idx := generation - g.StartGeneration
		if idx >= 0 && idx < len(words) {
			if string(firstRune) == words[idx] {
				return words[idx]
			}
		}
		// 兜底：扫描该派语所有字，看名字首字是否匹配
		for _, w := range words {
			if string(firstRune) == w {
				return w
			}
		}
	}
	return ""
}

// parseWordsArray 解析字辈数组（JSON 数组或逗号分隔字符串）
func parseWordsArray(s string) []string {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	var arr []string
	if strings.HasPrefix(s, "[") {
		if err := json.Unmarshal([]byte(s), &arr); err == nil {
			return arr
		}
	}
	// 逗号/顿号分隔
	fields := strings.FieldsFunc(s, func(r rune) bool {
		return r == ',' || r == '，' || r == '、' || r == ' ' || r == '\n'
	})
	return fields
}

// fillLunarInfo 根据公历日期自动填充农历、干支和年号信息
func (m *Member) fillLunarInfo() {
	m.BirthGregorian = strings.TrimSpace(m.BirthGregorian)
	m.DeathGregorian = strings.TrimSpace(m.DeathGregorian)
	// 去世标记（已故/失考/不详…）：统一存进 death_era、清空日期列；标记优先于旧日期。
	// 前端保存时会做同样的事；这里再兜一层，旧客户端/API 直接写 death_gregorian=失考 也能入库一致。
	if isDeathMarkText(m.DeathGregorian) {
		m.DeathEra = m.DeathGregorian
	}
	if isDeathMarkText(m.DeathEra) {
		m.DeathGregorian = ""
		m.DeathLunar = ""
		m.DeathGanzhi = ""
	}
	// 处理出生日期：有公历日期则重算农历、干支和年号（保证改公历后关联字段同步更新）
	if m.BirthGregorian != "" {
		if t, err := time.Parse("2006-01-02", m.BirthGregorian); err == nil {
			info := lunar.FromGregorian(t.Year(), int(t.Month()), t.Day())
			m.BirthLunar = info.Lunar
			m.BirthGanzhi = info.Ganzhi
			m.BirthEra = info.Era + info.EraYear
		} else if y, err2 := strconv.Atoi(m.BirthGregorian); err2 == nil {
			// 只填年份：只算年号（农历/干支需月日，留空）
			info := lunar.FromGregorianYear(y)
			m.BirthEra = info.Era + info.EraYear
		}
	}
	// 处理逝世日期
	if m.DeathGregorian != "" {
		if t, err := time.Parse("2006-01-02", m.DeathGregorian); err == nil {
			info := lunar.FromGregorian(t.Year(), int(t.Month()), t.Day())
			m.DeathLunar = info.Lunar
			m.DeathGanzhi = info.Ganzhi
			m.DeathEra = info.Era + info.EraYear
		} else if y, err2 := strconv.Atoi(m.DeathGregorian); err2 == nil {
			info := lunar.FromGregorianYear(y)
			m.DeathEra = info.Era + info.EraYear
		}
	}
	// 自动计算享年：逝世年份 - 出生年份 + 1（虚岁，中国传统）
	// 生年或卒年任一缺失时清空享年（避免删除生卒年后享年残留）
	// 支持完整日期（YYYY-MM-DD）或纯年份（YYYY）
	m.Lifespan = 0
	by, ok1 := extractYear(m.BirthGregorian)
	dy, ok2 := extractYear(m.DeathGregorian)
	if ok1 && ok2 && dy >= by {
		m.Lifespan = dy - by + 1
	}
}

// extractYear 从公历日期字符串提取年份（支持 YYYY-MM-DD 或纯 YYYY）
func extractYear(s string) (int, bool) {
	if s == "" {
		return 0, false
	}
	if t, err := time.Parse("2006-01-02", s); err == nil {
		return t.Year(), true
	}
	if y, err := strconv.Atoi(s); err == nil {
		return y, true
	}
	return 0, false
}

// zodiacOf 由生日推算生肖：
//
//	· 有完整公历（YYYY-MM-DD）→ 用当日农历生肖（精确，春节前会算到上一年）
//	· 只有年份 → 取该年年中（6/1）近似，避开年初边界
//	· 只有农历文本 → 尝试解析农历年，取该年农历生肖
func zodiacOf(gregorian, lunarStr string) string {
	g := strings.TrimSpace(gregorian)
	if m := regexp.MustCompile(`^(\d{4})-(\d{1,2})-(\d{1,2})`).FindStringSubmatch(g); m != nil {
		y, _ := strconv.Atoi(m[1])
		mo, _ := strconv.Atoi(m[2])
		d, _ := strconv.Atoi(m[3])
		if y > 0 && mo >= 1 && mo <= 12 && d >= 1 && d <= 31 {
			return lunar.FromGregorian(y, mo, d).Animal
		}
	}
	if m := regexp.MustCompile(`^(\d{4})`).FindStringSubmatch(g); m != nil {
		if y, err := strconv.Atoi(m[1]); err == nil && y > 0 {
			return lunar.ZodiacOfYear(y)
		}
	}
	// 农历文本（如「一九五〇年正月初一」）不解析：中文数字转公历不可靠，宁可留空也不猜
	_ = lunarStr
	return ""
}
