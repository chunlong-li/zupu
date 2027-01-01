package handler

import (
	"database/sql"
	"net/http"
	"strconv"
	"strings"
	"time"

	dbpkg "familytree/internal/db"
	"familytree/internal/lunar"

	"github.com/gin-gonic/gin"
)

// Spouse 配偶结构体
type Spouse struct {
	ID       int64 `json:"id"`
	MemberID int64 `json:"member_id"`
	// 本人若同时是族内成员（上门女婿/族内女儿等），指向其 members 记录；0=谱外配偶/未认定。
	// 由互证规则读时归一（见 db/spouse_link.go），前端提交的值不直接入库。
	LinkedMemberID int64 `json:"linked_member_id"`
	// 「从已有成员选配偶」：本次保存明确选中的已有成员 id（0=未选，仍按互证规则读时归一）。
	// 与 linked_member_id 不同：linked_member_id 是读时归一结果、前端提交不直接入库；
	// link_member_id 是用户在弹窗里选了「从已有成员选」并选中某位成员后带上的，
	// 服务端校验成员存在且非本人后写成 linked_member_id（已有同名/已关联的配偶记录只补关联，
	// 不重复建记录）。只用于新增/编辑配偶的入参，不落库、不返回。
	LinkMemberID int64  `json:"link_member_id,omitempty"`
	Surname      string `json:"surname"`
	GivenName    string `json:"given_name"`
	Name         string `json:"name"`
	Type         string `json:"type"` // 正配/继配/侧室
	// 婚姻状态：""=未填（有卒年自动推断丧偶）/在婚/丧偶/离婚/改嫁/未详
	MaritalStatus    string `json:"marital_status"`
	MaritalEffective string `json:"marital_effective"` // 有效状态（未填+有卒年→丧偶）
	MaritalMark      string `json:"marital_mark"`      // 显示括注：卒/离/改适/未详
	MaritalAuto      bool   `json:"marital_auto"`      // 是否自动推断（未填+有卒年）
	SortOrder        int    `json:"sort_order"`        // 婚次（第 N 任，1 起）
	// 女儿配偶的「入赘 / 女婿」标记：""=未标（老数据）/ 入赘（招婿）/ 女婿（非入赘）。
	// 仅「所属成员是女性（女儿）」时有值；男性（儿子）的配偶恒为空。
	SonInLawType   string  `json:"son_in_law_type"`
	Family         string  `json:"family"`
	BirthCalendar  string  `json:"birth_calendar"` // "solar" or "lunar"：录入/显示口径
	BirthHour      string  `json:"birth_hour"`     // 时辰：子/丑/…/亥（空=不详）
	DeathHour      string  `json:"death_hour"`
	DeathCalendar  string  `json:"death_calendar"`
	BirthGregorian string  `json:"birth_gregorian"`
	BirthLunar     string  `json:"birth_lunar"`
	BirthGanzhi    string  `json:"birth_ganzhi"`
	BirthEra       string  `json:"birth_era"`
	DeathGregorian string  `json:"death_gregorian"`
	DeathLunar     string  `json:"death_lunar"`
	DeathGanzhi    string  `json:"death_ganzhi"`
	DeathEra       string  `json:"death_era"`
	Zi             string  `json:"zi"`
	Hao            string  `json:"hao"`
	NativePlace    string  `json:"native_place"`
	CurrentPlace   string  `json:"current_place"`
	BurialPlace    string  `json:"burial_place"`
	BurialLng      float64 `json:"burial_lng"` // 葬地经度（0=未打点）
	BurialLat      float64 `json:"burial_lat"` // 葬地纬度（0=未打点）
	Zodiac         string  `json:"zodiac"`     // 生肖（按生年，农历精确）
	Occupation     string  `json:"occupation"`
	Education      string  `json:"education"`
	Biography      string  `json:"biography"`
	Remark         string  `json:"remark"`
	Portrait       string  `json:"portrait"`
	Phone          string  `json:"phone"`
	DNAHaploid     string  `json:"dna_haploid"`
	DNADiploid     string  `json:"dna_diploid"`
	DNAMito        string  `json:"dna_mito"`
	HasBio         bool    `json:"has_bio"`                  // 是否有名人传记
	ChildrenCount  int     `json:"children_count,omitempty"` // 子女数（配偶列表页显示，GetAll 填充）
	// 成员详情配偶栏双向拉取（只读）：对方成员 id/姓名。member_id=本人时对方是
	// 关联成员；关联成员=本人时（本人被记在对方配偶列）对方是 member_id，
	// IsSelfRecord=true。前端据此一人一页直达对方成员页。
	PartnerMemberID   int64  `json:"partner_member_id,omitempty"`
	PartnerName       string `json:"partner_name,omitempty"`
	PartnerGeneration int    `json:"partner_generation,omitempty"`
	IsSelfRecord      bool   `json:"is_self_record,omitempty"`
}

// SpouseHandler 配偶处理器
type SpouseHandler struct {
	DB     *sql.DB
	EncKey string // AES-256 加密密钥（hex 编码）
}

// scanSpouses 通用：扫描配偶 rows（含解密与按角色脱敏）
func scanSpouses(rows *sql.Rows, encKey, role string) ([]Spouse, error) {
	defer rows.Close()
	list := []Spouse{}
	for rows.Next() {
		var s Spouse
		if err := rows.Scan(&s.ID, &s.MemberID, &s.Surname, &s.GivenName, &s.Name, &s.Type, &s.Family,
			&s.BirthCalendar, &s.BirthGregorian, &s.BirthLunar, &s.BirthGanzhi, &s.BirthEra,
			&s.DeathGregorian, &s.DeathLunar, &s.DeathGanzhi, &s.DeathEra,
			&s.BirthHour, &s.DeathHour, &s.DeathCalendar,
			&s.Occupation, &s.Education, &s.Biography, &s.Remark, &s.Portrait,
			&s.Phone, &s.DNAHaploid, &s.DNADiploid, &s.DNAMito,
			&s.Zi, &s.Hao, &s.NativePlace, &s.CurrentPlace, &s.BurialPlace, &s.BurialLng, &s.BurialLat,
			&s.MaritalStatus, &s.SortOrder, &s.SonInLawType, &s.LinkedMemberID); err != nil {
			return nil, err
		}
		s.Zodiac = zodiacOf(s.BirthGregorian, s.BirthLunar)
		s.fillMaritalDerived()
		_ = s.DecryptSensitive(encKey)
		sanitizeSpouseByRole(&s, role)
		list = append(list, s)
	}
	return list, nil
}

// ListByMember 获取某成员的全部配偶
// GET /api/members/:id/spouses
func (h *SpouseHandler) ListByMember(c *gin.Context) {
	memberID, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	rows, err := h.DB.Query(`SELECT id, member_id, surname, given_name, name, type, family,
		birth_calendar, birth_gregorian, birth_lunar, birth_ganzhi, birth_era,
		death_gregorian, death_lunar, death_ganzhi, death_era,
		COALESCE(birth_hour,''), COALESCE(death_hour,''), COALESCE(death_calendar,'lunar'), COALESCE(occupation,''), COALESCE(education,''), COALESCE(biography,''), COALESCE(remark,''), COALESCE(portrait,''), COALESCE(phone,''), COALESCE(dna_haploid,''), COALESCE(dna_diploid,''), COALESCE(dna_mito,''), COALESCE(zi,''), COALESCE(hao,''), COALESCE(native_place,''), COALESCE(current_place,''), COALESCE(burial_place,''), COALESCE(burial_lng,0), COALESCE(burial_lat,0), COALESCE(marital_status,''), COALESCE(sort_order,0), COALESCE(son_in_law_type,''), COALESCE(linked_member_id,0)
		FROM spouses WHERE member_id = ?`+spouseOrderClause, memberID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	list, err := scanSpouses(rows, h.EncKey, c.GetString("role"))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	normalizeSpouseLinks(h.DB, list)
	c.JSON(http.StatusOK, list)
}

// GetAll 获取全部配偶（供前端生母查找用）
// GET /api/spouses
func (h *SpouseHandler) GetAll(c *gin.Context) {
	rows, err := h.DB.Query(`SELECT id, member_id, surname, given_name, name, type, family,
		birth_calendar, birth_gregorian, birth_lunar, birth_ganzhi, birth_era,
		death_gregorian, death_lunar, death_ganzhi, death_era,
		COALESCE(birth_hour,''), COALESCE(death_hour,''), COALESCE(death_calendar,'lunar'), COALESCE(occupation,''), COALESCE(education,''), COALESCE(biography,''), COALESCE(remark,''), COALESCE(portrait,''), COALESCE(phone,''), COALESCE(dna_haploid,''), COALESCE(dna_diploid,''), COALESCE(dna_mito,''), COALESCE(zi,''), COALESCE(hao,''), COALESCE(native_place,''), COALESCE(current_place,''), COALESCE(burial_place,''), COALESCE(burial_lng,0), COALESCE(burial_lat,0), COALESCE(marital_status,''), COALESCE(sort_order,0), COALESCE(son_in_law_type,''), COALESCE(linked_member_id,0)
		FROM spouses ORDER BY id`)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	list, err := scanSpouses(rows, h.EncKey, c.GetString("role"))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	resolved := normalizeSpouseLinks(h.DB, list)
	fillSpouseChildrenCountsWithLinks(h.DB, list, resolved)
	c.JSON(http.StatusOK, list)
}

// Get 获取单个配偶（详情页用：含关联族内成员识别、空字段补齐与子女，见 spouse_linked_member.go）
// GET /api/spouses/:id
func (h *SpouseHandler) Get(c *gin.Context) {
	id, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	row := h.DB.QueryRow(`SELECT id, member_id, surname, given_name, name, type, family,
		birth_calendar, birth_gregorian, birth_lunar, birth_ganzhi, birth_era,
		death_gregorian, death_lunar, death_ganzhi, death_era,
		COALESCE(birth_hour,''), COALESCE(death_hour,''), COALESCE(death_calendar,'lunar'), COALESCE(occupation,''), COALESCE(education,''), COALESCE(biography,''), COALESCE(remark,''), COALESCE(portrait,''), COALESCE(phone,''), COALESCE(dna_haploid,''), COALESCE(dna_diploid,''), COALESCE(dna_mito,''), COALESCE(zi,''), COALESCE(hao,''), COALESCE(native_place,''), COALESCE(current_place,''), COALESCE(burial_place,''), COALESCE(burial_lng,0), COALESCE(burial_lat,0), COALESCE(marital_status,''), COALESCE(sort_order,0), COALESCE(son_in_law_type,''), COALESCE(linked_member_id,0)
		FROM spouses WHERE id = ?`, id)
	var s Spouse
	if err := row.Scan(&s.ID, &s.MemberID, &s.Surname, &s.GivenName, &s.Name, &s.Type, &s.Family,
		&s.BirthCalendar, &s.BirthGregorian, &s.BirthLunar, &s.BirthGanzhi, &s.BirthEra,
		&s.DeathGregorian, &s.DeathLunar, &s.DeathGanzhi, &s.DeathEra,
		&s.BirthHour, &s.DeathHour, &s.DeathCalendar,
		&s.Occupation, &s.Education, &s.Biography, &s.Remark, &s.Portrait, &s.Phone, &s.DNAHaploid, &s.DNADiploid, &s.DNAMito,
		&s.Zi, &s.Hao, &s.NativePlace, &s.CurrentPlace, &s.BurialPlace, &s.BurialLng, &s.BurialLat,
		&s.MaritalStatus, &s.SortOrder, &s.SonInLawType, &s.LinkedMemberID); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "未找到该配偶"})
		return
	}
	// 同一人既有配偶记录又有族内成员记录（上门女婿/族内女儿等）：优先用
	// linked_member_id，无则读时互证匹配（不回写改库）；认定后用成员记录
	// 补齐配偶记录的空字段显示，并带回子女（见 spouse_linked_member.go）。
	// 未认定时行为与原来一致（普通谱外配偶），子女仍按 mother_spouse_id 取。
	//
	// 隐私（P1）：关联成员是另一条 members 记录，补齐展示前必须按成员
	// 脱敏口径（五服 + 隐私矩阵）先脱敏——不能只走 sanitizeSpouseByRole
	// 就把对方的电话/DNA/生卒/籍贯/葬地/职业/传记/照片带出来。
	resp := spouseDetailResponse{Spouse: s, FilledFields: []string{}}
	role := c.GetString("role")
	viewerID := FindMemberByName(h.DB, c.GetString("username"))
	viewerBranch := c.GetString("branch")
	resolved := dbpkg.ResolveSpouseLinkedMembers(h.DB)
	ownerName := memberDisplayName(h.DB, s.MemberID)
	if linked := resolveLinkedMember(h.DB, &resp.Spouse, resolved); linked != nil {
		resp.LinkedMemberName = personName(linked.Name, linked.Surname, linked.GivenName)
		resp.Gender = linked.Gender
		_ = linked.DecryptSensitive(h.EncKey)
		SanitizeMember(linked, nil, role, viewerID, viewerBranch, h.DB)
		var rawBirthCal, rawDeathCal string
		_ = h.DB.QueryRow(`SELECT COALESCE(birth_calendar,''), COALESCE(death_calendar,'')
			FROM spouses WHERE id = ?`, s.ID).Scan(&rawBirthCal, &rawDeathCal)
		resp.FilledFields = fillSpouseFromMember(&resp.Spouse, linked, rawBirthCal, rawDeathCal)
	}
	resp.Children, resp.ChildrenMotherUnrecorded = spouseChildrenOf(h.DB, &resp.Spouse, ownerName, resp.LinkedMemberID, resolved)
	resp.OwnerMember, resp.OwnerParents = spouseOwnerRelations(h.DB, &resp.Spouse)
	resp.LinkedParents, resp.LinkedSiblings = linkedMemberRelations(h.DB, resp.LinkedMemberID, resolved)
	// 补齐后再算生肖/婚姻状态（成员记录的卒年补进来后应能推断丧偶）
	resp.Zodiac = zodiacOf(resp.BirthGregorian, resp.BirthLunar)
	resp.fillMaritalDerived()
	_ = resp.DecryptSensitive(h.EncKey)
	sanitizeSpouseByRole(&resp.Spouse, role)
	c.JSON(http.StatusOK, resp)
}

// Create 新增配偶
// POST /api/spouses
func (h *SpouseHandler) Create(c *gin.Context) {
	var s Spouse
	if err := c.ShouldBindJSON(&s); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	// 房支隔离：理事只能给本房支成员新增配偶
	if !checkMemberBranchAccess(c, h.DB, s.MemberID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "无权给其他房支的成员新增配偶"})
		return
	}
	// 女儿（女性成员）的配偶：名分固定为「正配」（界面不显示正配/继配/侧室，仍只存 入赘/女婿）
	s.Type = spouseTypeForOwner(h.DB, s.MemberID, s.Type)
	// 婚次校验：只能是正整数（留空/0 = 自动排最后）；超出现有配偶数 + 1 或该名分可占区间给提示
	if err := validateSpouseSortOrder(h.DB, s.MemberID, 0, s.Type, s.SortOrder); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	// 「从已有成员选配偶」：校验所选成员存在且不是本人
	if msg := h.linkMemberProblem(s.MemberID, s.LinkMemberID); msg != "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": msg})
		return
	}
	// 理事提交 → 进入审核队列
	if isElder(c) {
		submitDraft(h.DB, "spouse", "create", 0, s, c)
		return
	}
	uid, uname := currentUser(c)
	created, err := h.applyCreate(&s, uid, uname)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, created)
}

// applyCreate 实际执行新增配偶
func (h *SpouseHandler) applyCreate(s *Spouse, changedBy int, changedByName string) (*Spouse, error) {
	if s.LinkMemberID > 0 {
		// 「从已有成员选配偶」：姓名取所选成员的档案（不另建成员档案）
		if err := h.applyLinkMemberIdentity(s); err != nil {
			return nil, err
		}
		if s.Name == "" {
			s.Name = s.Surname + s.GivenName
		}
	} else {
		// 自动设置全名 = 姓氏 + 名字
		s.Name = s.Surname + s.GivenName
	}
	// 婚姻状态归一（未填留空；在婚/丧偶/离婚/改嫁/未详）
	s.MaritalStatus = normalizeMaritalStatus(s.MaritalStatus)
	// 女儿（女性成员）的配偶：名分固定为「正配」（老数据/草稿可能带 继配，这里兜底归一）
	s.Type = spouseTypeForOwner(h.DB, s.MemberID, s.Type)
	// 女儿配偶的「入赘 / 女婿」标记：只有女性成员（女儿）的配偶保留；男性（儿子）的配偶恒为空
	s.SonInLawType = spouseSonInLawType(h.DB, s.MemberID, s.SonInLawType)
	// 婚次：请求里带了正整数就按「目标名次」插入；未指定/0 则自动排到本名分类别最后。
	// apply 层再兜底校验一次（草稿审核 / 内部调用同样受名分优先规则约束）。
	if err := validateSpouseSortOrder(h.DB, s.MemberID, 0, s.Type, s.SortOrder); err != nil {
		return nil, err
	}
	// 「从已有成员选配偶」：已互为配偶 / 名下有同名未关联记录 → 复用并补关联，不重复建
	if s.LinkMemberID > 0 {
		if reused, err := h.reuseSpouseForLink(s, changedBy, changedByName); err != nil {
			return nil, err
		} else if reused != nil {
			return reused, nil
		}
	}
	requestedOrder := s.SortOrder // >0 = 指定名次；<=0 = 自动排本类最后
	if requestedOrder <= 0 {
		var mx int
		_ = h.DB.QueryRow(`SELECT COALESCE(MAX(sort_order),0) FROM spouses WHERE member_id = ?`, s.MemberID).Scan(&mx)
		s.SortOrder = mx + 1
	}
	// 自动填充农历和年号信息
	s.fillLunarInfo()
	// 加密敏感字段（入库）
	if err := s.EncryptSensitive(h.EncKey); err != nil {
		return nil, err
	}
	tx, err := h.DB.Begin()
	if err != nil {
		return nil, err
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()
	res, err := tx.Exec(`INSERT INTO spouses (member_id, surname, given_name, name, type, family,
		birth_calendar, birth_gregorian, birth_lunar, birth_ganzhi, birth_era,
		death_gregorian, death_lunar, death_ganzhi, death_era, birth_hour, death_hour, death_calendar,
		occupation, education, biography, remark, portrait, phone, dna_haploid, dna_diploid, dna_mito,
		zi, hao, native_place, current_place, burial_place, burial_lng, burial_lat, marital_status, sort_order, son_in_law_type)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		s.MemberID, s.Surname, s.GivenName, s.Name, s.Type, s.Family,
		s.BirthCalendar, s.BirthGregorian, s.BirthLunar, s.BirthGanzhi, s.BirthEra,
		s.DeathGregorian, s.DeathLunar, s.DeathGanzhi, s.DeathEra,
		s.BirthHour, s.DeathHour, s.DeathCalendar, s.Occupation, s.Education, s.Biography, s.Remark, s.Portrait, s.Phone, s.DNAHaploid, s.DNADiploid, s.DNAMito,
		s.Zi, s.Hao, s.NativePlace, s.CurrentPlace, s.BurialPlace, s.BurialLng, s.BurialLat, s.MaritalStatus, s.SortOrder, s.SonInLawType)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	s.ID = id
	// 「从已有成员选配偶」：把所选成员写成关联（linked_member_id），一人两 ID 读时归一后
	// 夫妻双向互链、成员页/配偶页都直达对方
	if s.LinkMemberID > 0 {
		if _, err := tx.Exec(`UPDATE spouses SET linked_member_id = ? WHERE id = ?`, s.LinkMemberID, id); err != nil {
			return nil, err
		}
	}
	// 女儿（女性成员）名下配偶 type 一并归一为 正配（仅本次保存所属成员，不做全库迁移），
	// 这样老数据里遗留的「继配」不会把婚次排序/正配锁定第一位搞乱。
	if err := normalizeDaughterSpouseTypesTx(tx, s.MemberID); err != nil {
		return nil, err
	}
	// 重排：指定婚次 → 放到第 N 位（其余顺延）；未指定 → 追加最后；最终统一编号 1..N
	position := requestedOrder
	if position <= 0 {
		position = -1
	}
	if err := reorderSpousesTx(tx, s.MemberID, id, position); err != nil {
		return nil, err
	}
	// 关联成员读时归一：前端提交的 linked_member_id 不直接入库，
	// 响应里按互证规则推导（不回填改库，对侧旧记录同样读时认定）。
	// 例外：「从已有成员选配偶」明确选中的 link_member_id 已在上方写入，直接沿用。
	if s.LinkMemberID > 0 {
		s.LinkedMemberID = s.LinkMemberID
	} else {
		s.LinkedMemberID = dbpkg.MatchSpouseLinkedMember(tx, s.MemberID, personName(s.Name, s.Surname, s.GivenName))
	}
	s.LinkMemberID = 0 // 仅入参：不写进版本快照/响应
	if err := tx.QueryRow(`SELECT COALESCE(sort_order,0) FROM spouses WHERE id = ?`, id).Scan(&s.SortOrder); err != nil {
		return nil, err
	}
	s.fillMaritalDerived()
	// 记录版本：新增即 v1 快照（含重排后的最终婚次）
	if err := recordVersionTx(tx, "spouse", s.ID, s, changedBy, changedByName, "新增"); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	committed = true
	return s, nil
}

// Update 更新配偶
// PUT /api/spouses/:id
func (h *SpouseHandler) Update(c *gin.Context) {
	id, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	var s Spouse
	if err := c.ShouldBindJSON(&s); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	// 房支隔离：理事只能改本房支成员的配偶
	mid := spouseMemberID(h.DB, id)
	if !checkMemberBranchAccess(c, h.DB, mid) {
		c.JSON(http.StatusForbidden, gin.H{"error": "无权修改其他房支成员的配偶"})
		return
	}
	// 女儿（女性成员）的配偶：名分固定为「正配」（界面不显示正配/继配/侧室，老数据 继配 保存后归一）
	s.Type = spouseTypeForOwner(h.DB, mid, s.Type)
	// 婚次校验：只能是正整数；编辑时上限为现有配偶数 / 原值（留空/0 = 保持原值）；
	// 继配/侧室不能排到第 1 任，也不能越过正配（要排第一请先把名分改为正配）。
	if err := validateSpouseSortOrder(h.DB, mid, id, s.Type, s.SortOrder); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	// 「从已有成员选配偶」：校验所选成员存在且不是所属成员本人
	if msg := h.linkMemberProblem(mid, s.LinkMemberID); msg != "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": msg})
		return
	}
	// DNA：仅超级管理员/理事长可改，其余角色保持库中原值（手机号理事及以上可改）
	if r := c.GetString("role"); r != RoleSuperAdmin && r != RoleChief {
		var e1, e2, e3, z1, z2, z3, z4, z5 string
		var z6, z7 float64
		if err := h.DB.QueryRow(`SELECT COALESCE(dna_haploid,''), COALESCE(dna_diploid,''), COALESCE(dna_mito,''), COALESCE(zi,''), COALESCE(hao,''), COALESCE(native_place,''), COALESCE(current_place,''), COALESCE(burial_place,''), COALESCE(burial_lng,0), COALESCE(burial_lat,0) FROM spouses WHERE id = ?`, id).
			Scan(&e1, &e2, &e3, &z1, &z2, &z3, &z4, &z5, &z6, &z7); err == nil {
			s.DNAHaploid = DecryptValue(e1, h.EncKey)
			s.DNADiploid = DecryptValue(e2, h.EncKey)
			s.DNAMito = DecryptValue(e3, h.EncKey)
			s.Zi, s.Hao, s.NativePlace, s.CurrentPlace, s.BurialPlace = z1, z2, z3, z4, z5
			s.BurialLng, s.BurialLat = z6, z7
		}
	}
	// 理事提交 → 进入审核队列
	if isElder(c) {
		submitDraft(h.DB, "spouse", "update", id, s, c)
		return
	}
	uid, uname := currentUser(c)
	if err := h.applyUpdate(id, &s, uid, uname); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	s.fillDerivedForResponse()
	c.JSON(http.StatusOK, s)
}

// applyUpdate 实际执行更新配偶
func (h *SpouseHandler) applyUpdate(id int64, s *Spouse, changedBy int, changedByName string) error {
	old, oldErr := fetchSpouseRow(h.DB, id)
	memberID := s.MemberID
	oldType := ""
	if oldErr == nil && old != nil {
		memberID = old.MemberID
		oldType = old.Type
	}
	// 女儿（女性成员）的配偶：名分固定为「正配」（草稿审核/内部调用也兜底）
	s.Type = spouseTypeForOwner(h.DB, memberID, s.Type)
	// 名分/婚次兜底校验（与入口同口径：第 1 任只能正配，继配/侧室不能越过正配）
	if err := validateSpouseSortOrder(h.DB, memberID, id, s.Type, s.SortOrder); err != nil {
		return err
	}
	typeChanged := oldType != s.Type
	if s.LinkMemberID > 0 {
		// 「从已有成员选配偶」：姓名取所选成员的档案
		s.MemberID = memberID
		if err := h.applyLinkMemberIdentity(s); err != nil {
			return err
		}
		if s.Name == "" {
			s.Name = s.Surname + s.GivenName
		}
	} else {
		// 自动设置全名 = 姓氏 + 名字
		s.Name = s.Surname + s.GivenName
	}
	// 婚姻状态归一（未填留空；在婚/丧偶/离婚/改嫁/未详）
	s.MaritalStatus = normalizeMaritalStatus(s.MaritalStatus)
	// 女儿配偶的「入赘 / 女婿」标记：只有女性成员（女儿）的配偶保留；男性（儿子）的配偶恒为空
	s.SonInLawType = spouseSonInLawType(h.DB, memberID, s.SonInLawType)
	// 婚次：前端未传（<=0）时保留库中原值，避免编辑其他字段把婚次清零；
	// 传了正整数则按「目标名次」重排（冲突时其余顺延）
	requestedOrder := s.SortOrder
	if requestedOrder <= 0 {
		if oldErr == nil && old.SortOrder > 0 {
			s.SortOrder = old.SortOrder
		} else {
			s.SortOrder = 0
		}
	}
	// 自动填充农历和年号信息
	s.fillLunarInfo()
	// 加密敏感字段（入库）
	if err := s.EncryptSensitive(h.EncKey); err != nil {
		return err
	}
	tx, err := h.DB.Begin()
	if err != nil {
		return err
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()
	// 记录修改前快照（事务内，与更新一起提交/回滚）
	if oldErr == nil {
		if err := recordVersionTx(tx, "spouse", id, old, changedBy, changedByName, "修改"); err != nil {
			return err
		}
	}
	_, err = tx.Exec(`UPDATE spouses SET surname=?, given_name=?, name=?, type=?, family=?,
		birth_calendar=?, birth_gregorian=?, birth_lunar=?, birth_ganzhi=?, birth_era=?,
		death_gregorian=?, death_lunar=?, death_ganzhi=?, death_era=?,
		birth_hour=?, death_hour=?, death_calendar=?,
		occupation=?, education=?, biography=?, remark=?, portrait=?, phone=?, dna_haploid=?, dna_diploid=?, dna_mito=?,
		zi=?, hao=?, native_place=?, current_place=?, burial_place=?, burial_lng=?, burial_lat=?, marital_status=?, sort_order=?, son_in_law_type=?
		WHERE id=?`,
		s.Surname, s.GivenName, s.Name, s.Type, s.Family,
		s.BirthCalendar, s.BirthGregorian, s.BirthLunar, s.BirthGanzhi, s.BirthEra,
		s.DeathGregorian, s.DeathLunar, s.DeathGanzhi, s.DeathEra,
		s.BirthHour, s.DeathHour, s.DeathCalendar, s.Occupation, s.Education, s.Biography, s.Remark, s.Portrait, s.Phone, s.DNAHaploid, s.DNADiploid, s.DNAMito,
		s.Zi, s.Hao, s.NativePlace, s.CurrentPlace, s.BurialPlace, s.BurialLng, s.BurialLat, s.MaritalStatus, s.SortOrder, s.SonInLawType, id)
	if err != nil {
		return err
	}
	// 女儿（女性成员）名下配偶 type 一并归一为 正配（仅本次保存所属成员），保证排序/名分口径一致
	if err := normalizeDaughterSpouseTypesTx(tx, memberID); err != nil {
		return err
	}
	if requestedOrder > 0 || typeChanged {
		// 显式指定婚次或改了名分：按新名分把该配偶放到目标位置（夹在本名分区块内），
		// 其余顺延，再统一编号 1..N。改名分但没传婚次（<=0）时按原婚次名次放。
		position := requestedOrder
		if position <= 0 {
			position = s.SortOrder
		}
		if err := reorderSpousesTx(tx, memberID, id, position); err != nil {
			return err
		}
		if err := tx.QueryRow(`SELECT COALESCE(sort_order,0) FROM spouses WHERE id = ?`, id).Scan(&s.SortOrder); err != nil {
			return err
		}
	}
	// 关联成员：前端提交的 linked_member_id 不直接入库。未改名保留库中关联；
	// 改了名则旧关联可能已不成立，清零后按互证规则重新认定。
	// 「从已有成员选配偶」明确选中（link_member_id>0）时，以所选成员为准写入关联。
	s.LinkedMemberID = 0
	switch {
	case s.LinkMemberID > 0:
		if _, err := tx.Exec(`UPDATE spouses SET linked_member_id = ? WHERE id = ?`, s.LinkMemberID, id); err != nil {
			return err
		}
		s.LinkedMemberID = s.LinkMemberID
	case oldErr == nil && old != nil:
		s.LinkedMemberID = old.LinkedMemberID
		if personName(old.Name, old.Surname, old.GivenName) != s.Name {
			if _, err := tx.Exec(`UPDATE spouses SET linked_member_id = 0 WHERE id = ?`, id); err != nil {
				return err
			}
			s.LinkedMemberID = dbpkg.MatchSpouseLinkedMember(tx, memberID, s.Name)
		}
	}
	s.LinkMemberID = 0 // 仅入参：不写进响应/后续快照
	if err := tx.Commit(); err != nil {
		return err
	}
	committed = true
	s.ID = id
	s.MemberID = memberID
	return nil
}

// fillDerived 供 Update 返回前补齐派生字段（与 GET 同口径）
func (s *Spouse) fillDerivedForResponse() { s.fillMaritalDerived() }

// Delete 删除配偶
// DELETE /api/spouses/:id
func (h *SpouseHandler) Delete(c *gin.Context) {
	id, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	// 房支隔离：理事只能删本房支成员的配偶
	if !checkMemberBranchAccess(c, h.DB, spouseMemberID(h.DB, id)) {
		c.JSON(http.StatusForbidden, gin.H{"error": "无权删除其他房支成员的配偶"})
		return
	}
	// 理事提交 → 进入审核队列
	if isElder(c) {
		submitDraft(h.DB, "spouse", "delete", id, gin.H{"id": id}, c)
		return
	}
	uid, uname := currentUser(c)
	if err := h.applyDelete(id, uid, uname); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// applyDelete 实际执行删除配偶
func (h *SpouseHandler) applyDelete(id int64, changedBy int, changedByName string) error {
	old, oldErr := fetchSpouseRow(h.DB, id)
	tx, err := h.DB.Begin()
	if err != nil {
		return err
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()
	// 记录删除前快照
	if oldErr == nil {
		if err := recordVersionTx(tx, "spouse", id, old, changedBy, changedByName, "删除"); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`DELETE FROM spouses WHERE id = ?`, id); err != nil {
		return err
	}
	// 删除后把该成员剩余配偶婚次收口为 1..N（不重复、不留空洞）
	if oldErr == nil && old != nil && old.MemberID > 0 {
		if err := normalizeDaughterSpouseTypesTx(tx, old.MemberID); err != nil {
			return err
		}
		if err := reorderSpousesTx(tx, old.MemberID, 0, 0); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	committed = true
	return nil
}

// fillLunarInfo 根据公历日期自动填充农历、干支和年号信息
func (s *Spouse) fillLunarInfo() {
	// 去世标记（已故/失考/不详…）：统一存进 death_era、清空日期列；标记优先于旧日期
	s.DeathGregorian = strings.TrimSpace(s.DeathGregorian)
	if isDeathMarkText(s.DeathGregorian) {
		s.DeathEra = s.DeathGregorian
	}
	if isDeathMarkText(s.DeathEra) {
		s.DeathGregorian, s.DeathLunar, s.DeathGanzhi = "", "", ""
	}
	// 处理出生日期：有公历日期则重算农历、干支和年号
	if s.BirthGregorian != "" {
		if t, err := time.Parse("2006-01-02", s.BirthGregorian); err == nil {
			info := lunar.FromGregorian(t.Year(), int(t.Month()), t.Day())
			s.BirthLunar = info.Lunar
			s.BirthGanzhi = info.Ganzhi
			s.BirthEra = info.Era + info.EraYear
		} else if y, err2 := strconv.Atoi(s.BirthGregorian); err2 == nil {
			// 只填年份：只算年号（农历/干支需月日，留空）
			info := lunar.FromGregorianYear(y)
			s.BirthEra = info.Era + info.EraYear
		}
	}
	// 处理逝世日期
	if s.DeathGregorian != "" {
		if t, err := time.Parse("2006-01-02", s.DeathGregorian); err == nil {
			info := lunar.FromGregorian(t.Year(), int(t.Month()), t.Day())
			s.DeathLunar = info.Lunar
			s.DeathGanzhi = info.Ganzhi
			s.DeathEra = info.Era + info.EraYear
		} else if y, err2 := strconv.Atoi(s.DeathGregorian); err2 == nil {
			info := lunar.FromGregorianYear(y)
			s.DeathEra = info.Era + info.EraYear
		}
	}
}
