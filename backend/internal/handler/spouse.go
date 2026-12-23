package handler

import (
	"database/sql"
	"net/http"
	"strconv"
	"strings"
	"time"

	"familytree/internal/lunar"

	"github.com/gin-gonic/gin"
)

// Spouse 配偶结构体
type Spouse struct {
	ID        int64  `json:"id"`
	MemberID  int64  `json:"member_id"`
	Surname   string `json:"surname"`
	GivenName string `json:"given_name"`
	Name      string `json:"name"`
	Type      string `json:"type"` // 正配/继配/侧室
	// 婚姻状态：""=未填（有卒年自动推断丧偶）/在婚/丧偶/离婚/改嫁/未详
	MaritalStatus    string `json:"marital_status"`
	MaritalEffective string `json:"marital_effective"` // 有效状态（未填+有卒年→丧偶）
	MaritalMark      string `json:"marital_mark"`      // 显示括注：卒/离/改适/未详
	MaritalAuto      bool   `json:"marital_auto"`      // 是否自动推断（未填+有卒年）
	SortOrder        int    `json:"sort_order"`        // 婚次（第 N 任，1 起）
	Family           string `json:"family"`
	BirthCalendar    string `json:"birth_calendar"` // "solar" or "lunar"：录入/显示口径
	BirthHour        string `json:"birth_hour"`     // 时辰：子/丑/…/亥（空=不详）
	DeathHour        string `json:"death_hour"`
	DeathCalendar    string `json:"death_calendar"`
	BirthGregorian   string `json:"birth_gregorian"`
	BirthLunar       string `json:"birth_lunar"`
	BirthGanzhi      string `json:"birth_ganzhi"`
	BirthEra         string `json:"birth_era"`
	DeathGregorian   string `json:"death_gregorian"`
	DeathLunar       string `json:"death_lunar"`
	DeathGanzhi      string `json:"death_ganzhi"`
	DeathEra         string `json:"death_era"`
	Zi               string `json:"zi"`
	Hao              string `json:"hao"`
	NativePlace      string `json:"native_place"`
	CurrentPlace     string `json:"current_place"`
	BurialPlace      string `json:"burial_place"`
	Zodiac           string `json:"zodiac"` // 生肖（按生年，农历精确）
	Occupation       string `json:"occupation"`
	Education        string `json:"education"`
	Biography        string `json:"biography"`
	Remark           string `json:"remark"`
	Portrait         string `json:"portrait"`
	Phone            string `json:"phone"`
	DNAHaploid       string `json:"dna_haploid"`
	DNADiploid       string `json:"dna_diploid"`
	DNAMito          string `json:"dna_mito"`
	HasBio           bool   `json:"has_bio"` // 是否有名人传记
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
			&s.Zi, &s.Hao, &s.NativePlace, &s.CurrentPlace, &s.BurialPlace,
			&s.MaritalStatus, &s.SortOrder); err != nil {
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
		COALESCE(birth_hour,''), COALESCE(death_hour,''), COALESCE(death_calendar,'lunar'), COALESCE(occupation,''), COALESCE(education,''), COALESCE(biography,''), COALESCE(remark,''), COALESCE(portrait,''), COALESCE(phone,''), COALESCE(dna_haploid,''), COALESCE(dna_diploid,''), COALESCE(dna_mito,''), COALESCE(zi,''), COALESCE(hao,''), COALESCE(native_place,''), COALESCE(current_place,''), COALESCE(burial_place,''), COALESCE(marital_status,''), COALESCE(sort_order,0)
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
	c.JSON(http.StatusOK, list)
}

// GetAll 获取全部配偶（供前端生母查找用）
// GET /api/spouses
func (h *SpouseHandler) GetAll(c *gin.Context) {
	rows, err := h.DB.Query(`SELECT id, member_id, surname, given_name, name, type, family,
		birth_calendar, birth_gregorian, birth_lunar, birth_ganzhi, birth_era,
		death_gregorian, death_lunar, death_ganzhi, death_era,
		COALESCE(birth_hour,''), COALESCE(death_hour,''), COALESCE(death_calendar,'lunar'), COALESCE(occupation,''), COALESCE(education,''), COALESCE(biography,''), COALESCE(remark,''), COALESCE(portrait,''), COALESCE(phone,''), COALESCE(dna_haploid,''), COALESCE(dna_diploid,''), COALESCE(dna_mito,''), COALESCE(zi,''), COALESCE(hao,''), COALESCE(native_place,''), COALESCE(current_place,''), COALESCE(burial_place,''), COALESCE(marital_status,''), COALESCE(sort_order,0)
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
	c.JSON(http.StatusOK, list)
}

// Get 获取单个配偶
// GET /api/spouses/:id
func (h *SpouseHandler) Get(c *gin.Context) {
	id, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	row := h.DB.QueryRow(`SELECT id, member_id, surname, given_name, name, type, family,
		birth_calendar, birth_gregorian, birth_lunar, birth_ganzhi, birth_era,
		death_gregorian, death_lunar, death_ganzhi, death_era,
		COALESCE(birth_hour,''), COALESCE(death_hour,''), COALESCE(death_calendar,'lunar'), COALESCE(occupation,''), COALESCE(education,''), COALESCE(biography,''), COALESCE(remark,''), COALESCE(portrait,''), COALESCE(phone,''), COALESCE(dna_haploid,''), COALESCE(dna_diploid,''), COALESCE(dna_mito,''), COALESCE(zi,''), COALESCE(hao,''), COALESCE(native_place,''), COALESCE(current_place,''), COALESCE(burial_place,''), COALESCE(marital_status,''), COALESCE(sort_order,0)
		FROM spouses WHERE id = ?`, id)
	var s Spouse
	if err := row.Scan(&s.ID, &s.MemberID, &s.Surname, &s.GivenName, &s.Name, &s.Type, &s.Family,
		&s.BirthCalendar, &s.BirthGregorian, &s.BirthLunar, &s.BirthGanzhi, &s.BirthEra,
		&s.DeathGregorian, &s.DeathLunar, &s.DeathGanzhi, &s.DeathEra,
		&s.BirthHour, &s.DeathHour, &s.DeathCalendar,
		&s.Occupation, &s.Education, &s.Biography, &s.Remark, &s.Portrait, &s.Phone, &s.DNAHaploid, &s.DNADiploid, &s.DNAMito,
		&s.Zi, &s.Hao, &s.NativePlace, &s.CurrentPlace, &s.BurialPlace,
		&s.MaritalStatus, &s.SortOrder); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "未找到该配偶"})
		return
	}
	s.Zodiac = zodiacOf(s.BirthGregorian, s.BirthLunar)
	s.fillMaritalDerived()
	_ = s.DecryptSensitive(h.EncKey)
	sanitizeSpouseByRole(&s, c.GetString("role"))
	c.JSON(http.StatusOK, s)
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
	// 婚次校验：只能是正整数（留空/0 = 自动排最后）；超出现有配偶数 + 1 或该名分可占区间给提示
	if err := validateSpouseSortOrder(h.DB, s.MemberID, 0, s.Type, s.SortOrder); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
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
	// 自动设置全名 = 姓氏 + 名字
	s.Name = s.Surname + s.GivenName
	// 婚姻状态归一（未填留空；在婚/丧偶/离婚/改嫁/未详）
	s.MaritalStatus = normalizeMaritalStatus(s.MaritalStatus)
	// 婚次：请求里带了正整数就按「目标名次」插入；未指定/0 则自动排到本名分类别最后。
	// apply 层再兜底校验一次（草稿审核 / 内部调用同样受名分优先规则约束）。
	if err := validateSpouseSortOrder(h.DB, s.MemberID, 0, s.Type, s.SortOrder); err != nil {
		return nil, err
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
		zi, hao, native_place, current_place, burial_place, marital_status, sort_order)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		s.MemberID, s.Surname, s.GivenName, s.Name, s.Type, s.Family,
		s.BirthCalendar, s.BirthGregorian, s.BirthLunar, s.BirthGanzhi, s.BirthEra,
		s.DeathGregorian, s.DeathLunar, s.DeathGanzhi, s.DeathEra,
		s.BirthHour, s.DeathHour, s.DeathCalendar, s.Occupation, s.Education, s.Biography, s.Remark, s.Portrait, s.Phone, s.DNAHaploid, s.DNADiploid, s.DNAMito,
		s.Zi, s.Hao, s.NativePlace, s.CurrentPlace, s.BurialPlace, s.MaritalStatus, s.SortOrder)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	s.ID = id
	// 重排：指定婚次 → 放到第 N 位（其余顺延）；未指定 → 追加最后；最终统一编号 1..N
	position := requestedOrder
	if position <= 0 {
		position = -1
	}
	if err := reorderSpousesTx(tx, s.MemberID, id, position); err != nil {
		return nil, err
	}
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
	// 婚次校验：只能是正整数；编辑时上限为现有配偶数 / 原值（留空/0 = 保持原值）；
	// 继配/侧室不能排到第 1 任，也不能越过正配（要排第一请先把名分改为正配）。
	if err := validateSpouseSortOrder(h.DB, mid, id, s.Type, s.SortOrder); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	// DNA：仅超级管理员/理事长可改，其余角色保持库中原值（手机号理事及以上可改）
	if r := c.GetString("role"); r != RoleSuperAdmin && r != RoleChief {
		var e1, e2, e3, z1, z2, z3, z4, z5 string
		if err := h.DB.QueryRow(`SELECT COALESCE(dna_haploid,''), COALESCE(dna_diploid,''), COALESCE(dna_mito,''), COALESCE(zi,''), COALESCE(hao,''), COALESCE(native_place,''), COALESCE(current_place,''), COALESCE(burial_place,'') FROM spouses WHERE id = ?`, id).
			Scan(&e1, &e2, &e3, &z1, &z2, &z3, &z4, &z5); err == nil {
			s.DNAHaploid = DecryptValue(e1, h.EncKey)
			s.DNADiploid = DecryptValue(e2, h.EncKey)
			s.DNAMito = DecryptValue(e3, h.EncKey)
			s.Zi, s.Hao, s.NativePlace, s.CurrentPlace, s.BurialPlace = z1, z2, z3, z4, z5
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
	// 名分/婚次兜底校验（与入口同口径：第 1 任只能正配，继配/侧室不能越过正配）
	if err := validateSpouseSortOrder(h.DB, memberID, id, s.Type, s.SortOrder); err != nil {
		return err
	}
	typeChanged := oldType != s.Type
	// 自动设置全名 = 姓氏 + 名字
	s.Name = s.Surname + s.GivenName
	// 婚姻状态归一（未填留空；在婚/丧偶/离婚/改嫁/未详）
	s.MaritalStatus = normalizeMaritalStatus(s.MaritalStatus)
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
		zi=?, hao=?, native_place=?, current_place=?, burial_place=?, marital_status=?, sort_order=?
		WHERE id=?`,
		s.Surname, s.GivenName, s.Name, s.Type, s.Family,
		s.BirthCalendar, s.BirthGregorian, s.BirthLunar, s.BirthGanzhi, s.BirthEra,
		s.DeathGregorian, s.DeathLunar, s.DeathGanzhi, s.DeathEra,
		s.BirthHour, s.DeathHour, s.DeathCalendar, s.Occupation, s.Education, s.Biography, s.Remark, s.Portrait, s.Phone, s.DNAHaploid, s.DNADiploid, s.DNAMito,
		s.Zi, s.Hao, s.NativePlace, s.CurrentPlace, s.BurialPlace, s.MaritalStatus, s.SortOrder, id)
	if err != nil {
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
