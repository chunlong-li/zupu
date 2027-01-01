package handler

import (
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
)

// 微信数据采集（族人自助填报）
//
// 设计：
//   - 管理员（理事长/超管）在系统设置里生成采集链接 token（可设备注、有效期、是否允许补充已有成员）；
//     一个 token 可多人复用（适合发到各房微信群），也可按支系/人分别生成多个；
//     防滥用靠「token 有效期 + 每 IP 每分钟限流 + 同 token 同姓名同生父防重复」。
//   - 公开页只调用：校验 token、提交、查自己的提交进度；不提供任何管理接口/成员列表/搜索。
//   - 提交进现有 edit_drafts 审核队列（entity_type=member），审核通过才写入正式成员；
//     采集附带的配偶/子女在审核通过时一并创建；生父/生母按姓名在「世代 = 本人世代 - 1」的成员里唯一匹配。
//   - 不采集 DNA 等敏感项。

const (
	collectIPLimitPerMin   = 6  // 每 IP 每分钟最多提交次数
	collectTokenPerMin     = 60 // 每 token 每分钟最多提交次数（防止换 IP 刷同一链接）
	collectMaxBodyBytes    = 2 << 20
	collectMaxSpouses      = 10
	collectMaxChildren     = 20
	collectMaxRelatives    = 60
	collectMaxName         = 60
	collectMaxPlace        = 120
	collectMaxBio          = 2000
	collectMaxPhone        = 40
	collectMaxNote         = 200
	collectMaxBranch       = 60
	collectMaxTokenExpDays = 3650
)

// CollectHandler 微信数据采集处理器
type CollectHandler struct {
	DB     *sql.DB
	EncKey string
}

// CollectToken 采集链接
type CollectToken struct {
	ID            int64  `json:"id"`
	Token         string `json:"token"`
	Note          string `json:"note"`
	ExpiresAt     string `json:"expires_at"` // RFC3339；空=永久
	AllowAppend   bool   `json:"allow_append"`
	Disabled      bool   `json:"disabled"`
	CreatedBy     int    `json:"created_by"`
	CreatedByName string `json:"created_by_name"`
	CreatedAt     string `json:"created_at"`
	UseCount      int    `json:"use_count"`
	// URL 采集页完整链接：系统设置里填了「外网访问地址」(settings.public_base_url) 时为
	// 该地址 + /collect/<token>；未填写时为空串，由前端用当前访问地址（location.origin）拼接。
	// 与外网地址保持一致：管理员从局域网 IP 访问后台也不会再生成局域网链接。
	URL string `json:"url"`
}

// collectTokenURL 拼采集页完整链接；base 为空（未设置外网访问地址）时返回空，交给前端兜底。
// 唯一拼接处：所有返回 CollectToken 的管理接口都走它，保证各处链接一致。
func collectTokenURL(base, token string) string {
	if base == "" || token == "" {
		return ""
	}
	return base + "/collect/" + token
}

// CollectSpouseReq 采集表单里的配偶
type CollectSpouseReq struct {
	Surname   string `json:"surname"`
	GivenName string `json:"given_name"`
	Type      string `json:"type"`
	// 女儿配偶的婚配类型（spouses.son_in_law_type）：入赘/招赘/嫖赘/由聘子/女婿（普通出嫁）。
	// 采集表单可选；作为男性成员配偶提交时后端按所属成员性别归一为空（spouseSonInLawType）。
	SonInLawType string `json:"son_in_law_type"`
	Birth        string `json:"birth"`
	Death        string `json:"death"`
	Remark       string `json:"remark"`
}

// CollectChildReq 采集表单里的子女
type CollectChildReq struct {
	Surname   string `json:"surname"`
	GivenName string `json:"given_name"`
	Gender    int    `json:"gender"`
	Rank      string `json:"rank"`
	Birth     string `json:"birth"`
	Death     string `json:"death"`
}

// CollectBranchOption 公开采集页可选的房支（只暴露房支结构名称，不暴露成员数据）
type CollectBranchOption struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Subtitle string `json:"subtitle"`
	ParentID int64  `json:"parent_id"`
	Path     string `json:"path"`
	Level    int    `json:"level"`
}

// CollectRelativeReq 亲属自述：关系词 + 对方姓名 +（可选）对方父亲名/备注/排行/所属房支
// 例：{relation:"伯父", name:"张大山"} / {relation:"兄弟", name:"张三", rank:"长子"}
type CollectRelativeReq struct {
	Relation   string `json:"relation"`
	Name       string `json:"name"`
	FatherName string `json:"father_name"`
	Note       string `json:"note"`
	Rank       string `json:"rank"`
	BranchID   int64  `json:"branch_id"` // 对方所属房支 id；留空=继承提交人房支
	Branch     string `json:"branch"`    // 对方所属房支名称；留空=继承提交人房支
}

// CollectSubmitReq 公开提交请求（只接受白名单字段；不接收 DNA、肖像、账号等）
type CollectSubmitReq struct {
	Surname          string               `json:"surname"`
	GivenName        string               `json:"given_name"`
	Gender           int                  `json:"gender"`
	Generation       int                  `json:"generation"`
	FatherName       string               `json:"father_name"`
	MotherName       string               `json:"mother_name"`
	Birth            string               `json:"birth"`
	Death            string               `json:"death"`
	NativePlace      string               `json:"native_place"`
	CurrentPlace     string               `json:"current_place"`
	Biography        string               `json:"biography"`
	Phone            string               `json:"phone"`
	Spouses          []CollectSpouseReq   `json:"spouses"`
	Children         []CollectChildReq    `json:"children"`
	Relatives        []CollectRelativeReq `json:"relatives"`
	BranchID         int64                `json:"branch_id"` // 房支 id（0=未分房/手填名称）
	Branch           string               `json:"branch"`    // 房支名称文本（与 branch_id 同时保存，防重名房支）
	TargetMemberName string               `json:"target_member_name"`
	TargetGeneration int                  `json:"target_generation"`
}

// CollectExtra 随草稿 payload 一起存的采集附加信息（审核页/审核通过时用）
type CollectExtra struct {
	Token      string               `json:"collect_token"`
	Note       string               `json:"collect_note"`
	FatherName string               `json:"collect_father_name"`
	MotherName string               `json:"collect_mother_name"`
	BirthMark  string               `json:"collect_birth_mark"`
	Spouses    []CollectSpouseReq   `json:"collect_spouses"`
	Children   []CollectChildReq    `json:"collect_children"`
	Relatives  []CollectRelativeReq `json:"collect_relatives"`
}

// ===== 采集链接管理（需登录，理事长/超级管理员）=====

func (h *CollectHandler) scanTokenRow(scanner interface{ Scan(...interface{}) error }) (CollectToken, error) {
	var t CollectToken
	var allowAppend, disabled int
	err := scanner.Scan(&t.ID, &t.Token, &t.Note, &t.ExpiresAt, &allowAppend, &disabled,
		&t.CreatedBy, &t.CreatedByName, &t.CreatedAt, &t.UseCount)
	t.AllowAppend = allowAppend != 0
	t.Disabled = disabled != 0
	return t, err
}

const collectTokenSelect = `SELECT t.id, t.token, COALESCE(t.note,''), COALESCE(t.expires_at,''),
	COALESCE(t.allow_append,0), COALESCE(t.disabled,0), COALESCE(t.created_by,0), COALESCE(t.created_by_name,''),
	COALESCE(t.created_at,''), (SELECT COUNT(*) FROM collect_submissions s WHERE s.token = t.token)
	FROM collect_tokens t`

// ListTokens 列出采集链接
// GET /api/collect-tokens
func (h *CollectHandler) ListTokens(c *gin.Context) {
	rows, err := h.DB.Query(collectTokenSelect + ` ORDER BY t.id DESC`)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	defer rows.Close()
	base := PublicBaseURL(h.DB) // 外网访问地址（空=未设置，前端回退当前访问地址）
	list := []CollectToken{}
	for rows.Next() {
		t, err := h.scanTokenRow(rows)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		t.URL = collectTokenURL(base, t.Token)
		list = append(list, t)
	}
	c.JSON(http.StatusOK, list)
}

func newCollectToken() (string, error) {
	b := make([]byte, 18)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// CreateToken 生成采集链接
// POST /api/collect-tokens  body: {note, expires_days, expires_at?, allow_append}
func (h *CollectHandler) CreateToken(c *gin.Context) {
	var body struct {
		Note        string `json:"note"`
		ExpiresDays int    `json:"expires_days"`
		ExpiresAt   string `json:"expires_at"`
		AllowAppend bool   `json:"allow_append"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误"})
		return
	}
	note := strings.TrimSpace(body.Note)
	if utf8.RuneCountInString(note) > collectMaxNote {
		c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("备注不能超过 %d 字", collectMaxNote)})
		return
	}
	expiresAt := ""
	if strings.TrimSpace(body.ExpiresAt) != "" {
		t, err := parseCollectTime(strings.TrimSpace(body.ExpiresAt))
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "有效期格式不正确"})
			return
		}
		expiresAt = t.Format(time.RFC3339)
	} else if body.ExpiresDays > 0 {
		if body.ExpiresDays > collectMaxTokenExpDays {
			c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("有效期不能超过 %d 天", collectMaxTokenExpDays)})
			return
		}
		expiresAt = time.Now().AddDate(0, 0, body.ExpiresDays).Format(time.RFC3339)
	}
	uid, uname := currentUser(c)
	var id int64
	for i := 0; i < 5; i++ {
		tok, err := newCollectToken()
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "生成链接失败"})
			return
		}
		res, err := h.DB.Exec(`INSERT INTO collect_tokens (token, note, expires_at, allow_append, created_by, created_by_name) VALUES (?,?,?,?,?,?)`,
			tok, note, expiresAt, boolInt(body.AllowAppend), uid, uname)
		if err == nil {
			id, _ = res.LastInsertId()
			break
		}
		if !strings.Contains(strings.ToLower(err.Error()), "unique") {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
	}
	if id == 0 {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "生成链接失败，请重试"})
		return
	}
	t, err := h.scanTokenRow(h.DB.QueryRow(collectTokenSelect+` WHERE t.id = ?`, id))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	t.URL = collectTokenURL(PublicBaseURL(h.DB), t.Token)
	c.JSON(http.StatusOK, t)
}

// UpdateToken 修改采集链接（停用/启用、备注、允许补充）
// PUT /api/collect-tokens/:id
func (h *CollectHandler) UpdateToken(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误"})
		return
	}
	var body struct {
		Disabled    *bool   `json:"disabled"`
		Note        *string `json:"note"`
		AllowAppend *bool   `json:"allow_append"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误"})
		return
	}
	if body.Disabled != nil {
		h.DB.Exec(`UPDATE collect_tokens SET disabled = ? WHERE id = ?`, boolInt(*body.Disabled), id)
	}
	if body.AllowAppend != nil {
		h.DB.Exec(`UPDATE collect_tokens SET allow_append = ? WHERE id = ?`, boolInt(*body.AllowAppend), id)
	}
	if body.Note != nil {
		note := strings.TrimSpace(*body.Note)
		if utf8.RuneCountInString(note) > collectMaxNote {
			c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("备注不能超过 %d 字", collectMaxNote)})
			return
		}
		h.DB.Exec(`UPDATE collect_tokens SET note = ? WHERE id = ?`, note, id)
	}
	t, err := h.scanTokenRow(h.DB.QueryRow(collectTokenSelect+` WHERE t.id = ?`, id))
	if err == sql.ErrNoRows {
		c.JSON(http.StatusNotFound, gin.H{"error": "采集链接不存在"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	t.URL = collectTokenURL(PublicBaseURL(h.DB), t.Token)
	c.JSON(http.StatusOK, t)
}

// DeleteToken 删除采集链接（已提交的审核记录保留）
// DELETE /api/collect-tokens/:id
func (h *CollectHandler) DeleteToken(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误"})
		return
	}
	res, err := h.DB.Exec(`DELETE FROM collect_tokens WHERE id = ?`, id)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "采集链接不存在"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func parseCollectTime(s string) (time.Time, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, errors.New("empty")
	}
	for _, layout := range []string{time.RFC3339, time.RFC3339Nano, "2006-01-02 15:04:05", "2006-01-02T15:04:05", "2006-01-02"} {
		if t, err := time.ParseInLocation(layout, s, time.Local); err == nil {
			return t, nil
		}
	}
	return time.Time{}, errors.New("bad time")
}

// findCollectToken 校验 token 并返回原因（原因为空=可用）
func (h *CollectHandler) findCollectToken(token string) (*CollectToken, string) {
	token = strings.TrimSpace(token)
	if token == "" || len(token) > 128 {
		return nil, "采集链接无效"
	}
	t, err := h.scanTokenRow(h.DB.QueryRow(collectTokenSelect+` WHERE t.token = ?`, token))
	if err == sql.ErrNoRows {
		return nil, "采集链接无效"
	}
	if err != nil {
		return nil, "采集链接查询失败"
	}
	if t.Disabled {
		return &t, "采集链接已停用"
	}
	if t.ExpiresAt != "" {
		if exp, err := parseCollectTime(t.ExpiresAt); err == nil && time.Now().After(exp) {
			return &t, "采集链接已过期，请联系理事会重新生成"
		}
	}
	return &t, ""
}

func (h *CollectHandler) familyLookup() (string, string) {
	var name, surname string
	h.DB.QueryRow(`SELECT COALESCE((SELECT value FROM settings WHERE key = 'family_name'),'')`).Scan(&name)
	h.DB.QueryRow(`SELECT COALESCE((SELECT value FROM settings WHERE key = 'family_surname'),'')`).Scan(&surname)
	return strings.TrimSpace(name), strings.TrimSpace(surname)
}

// ===== 公开接口（无需登录）=====

// collectBranchOptions 房支列表（只返回 id/名称/层级路径，不返回成员数量等成员数据）
func (h *CollectHandler) collectBranchOptions() []CollectBranchOption {
	list := []CollectBranchOption{}
	rows, err := h.DB.Query(`SELECT id, COALESCE(name,''), COALESCE(subtitle,''), COALESCE(parent_id,0), COALESCE(path,''), COALESCE(level,1)
		FROM branches ORDER BY COALESCE(path,''), sort_order, id`)
	if err != nil {
		return list
	}
	defer rows.Close()
	for rows.Next() {
		var b CollectBranchOption
		if rows.Scan(&b.ID, &b.Name, &b.Subtitle, &b.ParentID, &b.Path, &b.Level) == nil {
			list = append(list, b)
		}
	}
	return list
}

// PublicInfo 校验采集链接（只返回族名/姓氏、房支列表与 token 选项，不暴露任何成员数据）
// GET /api/collect/:token
func (h *CollectHandler) PublicInfo(c *gin.Context) {
	t, reason := h.findCollectToken(c.Param("token"))
	if reason != "" || t == nil {
		c.JSON(http.StatusOK, gin.H{"valid": false, "reason": reason})
		return
	}
	familyName, familySurname := h.familyLookup()
	if familyName == "" && familySurname != "" {
		familyName = familySurname + "氏族谱"
	}
	c.JSON(http.StatusOK, gin.H{
		"valid":          true,
		"family_name":    familyName,
		"family_surname": familySurname,
		"note":           t.Note,
		"allow_append":   t.AllowAppend,
		"expires_at":     t.ExpiresAt,
		"branches":       h.collectBranchOptions(),
	})
}

func (h *CollectHandler) collectLimit(c *gin.Context, token string) (bool, int) {
	ipKey := "ip:" + c.ClientIP()
	if ok, wait := collectRateAllow(ipKey, collectIPLimitPerMin, time.Minute); !ok {
		return false, wait
	}
	if token != "" {
		if ok, wait := collectRateAllow("token:"+token, collectTokenPerMin, time.Minute); !ok {
			return false, wait
		}
	}
	return true, 0
}

// normalizeCollectBranch 规范化提交的房支：
//   - branch_id > 0：必须在房支表里存在，名称以房支表为准（id + 名称文本都存）
//   - branch_id = 0 且填了名称：名称匹配到唯一房支则补上 branch_id，否则保留文本（手填房支）
//   - 都没填：未分房（0 / ""）
func (h *CollectHandler) normalizeCollectBranch(branchID int64, branch string) (int64, string, error) {
	name := strings.TrimSpace(branch)
	if branchID > 0 {
		var n string
		err := h.DB.QueryRow(`SELECT COALESCE(name,'') FROM branches WHERE id = ?`, branchID).Scan(&n)
		if err == sql.ErrNoRows {
			return 0, "", errors.New("所选房支不存在，请刷新页面后重新选择")
		}
		if err != nil {
			return 0, "", errors.New("房支查询失败，请稍后再试")
		}
		return branchID, strings.TrimSpace(n), nil
	}
	if utf8.RuneCountInString(name) > collectMaxBranch {
		return 0, "", fmt.Errorf("房支名称不能超过 %d 字", collectMaxBranch)
	}
	if name == "" {
		return 0, "", nil
	}
	// 手填名称：若与房支表里的某个房支同名且唯一，则同时记录 branch_id
	rows, err := h.DB.Query(`SELECT id FROM branches WHERE name = ? ORDER BY id`, name)
	if err == nil {
		ids := []int64{}
		for rows.Next() {
			var id int64
			if rows.Scan(&id) == nil {
				ids = append(ids, id)
			}
		}
		rows.Close()
		if len(ids) == 1 {
			return ids[0], name, nil
		}
	}
	return 0, name, nil
}

// collectBranchKey 采集防重复/比对用的房支消歧键：有 id 用 id（防重名房支），否则用名称文本
func collectBranchKey(branchID int64, branch string) string {
	if branchID > 0 {
		return "id:" + strconv.FormatInt(branchID, 10)
	}
	branch = strings.TrimSpace(branch)
	if branch == "" {
		return ""
	}
	return "name:" + branch
}

// Submit 提交采集表单 → 写入审核队列（edit_drafts），不直接进正式数据
// POST /api/collect/:token/submit
func (h *CollectHandler) Submit(c *gin.Context) {
	tokenStr := strings.TrimSpace(c.Param("token"))
	t, reason := h.findCollectToken(tokenStr)
	if reason != "" || t == nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": reason})
		return
	}
	if c.Request.ContentLength > collectMaxBodyBytes {
		c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "提交内容过大"})
		return
	}
	if ok, wait := h.collectLimit(c, t.Token); !ok {
		c.JSON(http.StatusTooManyRequests, gin.H{"error": fmt.Sprintf("提交过于频繁，请 %d 秒后再试", wait), "retry_after": wait})
		return
	}
	var req CollectSubmitReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "提交内容格式不正确"})
		return
	}
	// 房支：id + 名称文本都存；id 必须存在，名称以房支表为准；空=未分房
	branchID, branchName, berr := h.normalizeCollectBranch(req.BranchID, req.Branch)
	if berr != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": berr.Error()})
		return
	}
	req.BranchID, req.Branch = branchID, branchName

	// 补充已有成员：按姓名（+ 可选世代 + 可选房支）唯一匹配，防误改；匹配不到/同名多位直接提示
	var targetID int64
	action := "create"
	entityID := int64(0)
	familyName, familySurname := h.familyLookup()
	_ = familyName
	var m Member
	var extra CollectExtra
	var memberName, fatherKey string

	if req.TargetMemberName != "" {
		if !t.AllowAppend {
			c.JSON(http.StatusBadRequest, gin.H{"error": "该采集链接不允许补充已有成员"})
			return
		}
		tid, msg := h.resolveAppendTarget(req.TargetMemberName, req.TargetGeneration, req.BranchID, req.Branch)
		if msg != "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": msg})
			return
		}
		targetID = tid
		action = "update"
		entityID = tid
		existing, err := loadMemberFull(h.DB, h.EncKey, tid)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "未找到该成员"})
			return
		}
		if err := validateCollectText(req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		spouses, msg := normalizeCollectSpouses(req.Spouses)
		if msg != "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": msg})
			return
		}
		children, msg := normalizeCollectChildren(req.Children)
		if msg != "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": msg})
			return
		}
		relatives, msg := normalizeCollectRelatives(req.Relatives)
		if msg != "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": msg})
			return
		}
		req.Spouses = spouses
		req.Children = children
		req.Relatives = relatives
		if err := applyCollectAppend(existing, &req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		for i := range children {
			if strings.TrimSpace(children[i].Surname) == "" {
				children[i].Surname = existing.Surname
			}
		}
		req.Children = children
		// 亲属自述未单独填房支时，继承本次/成员房支
		for i := range relatives {
			// 显式填写了房支（名称或 id）的亲属保留原值，只给完全没填的继承
			if strings.TrimSpace(relatives[i].Branch) == "" && relatives[i].BranchID == 0 {
				relatives[i].Branch = strings.TrimSpace(existing.Branch)
				relatives[i].BranchID = existing.BranchID
			}
		}
		extra = CollectExtra{Token: t.Token, Note: t.Note, Spouses: spouses, Children: children, Relatives: relatives}
		m = *existing
		memberName = existing.Name
	} else {
		// 新增：严格白名单 + 字段校验
		if utf8.RuneCountInString(strings.TrimSpace(req.Surname)) > collectMaxName ||
			utf8.RuneCountInString(strings.TrimSpace(req.GivenName)) > collectMaxName {
			c.JSON(http.StatusBadRequest, gin.H{"error": "姓名过长"})
			return
		}
		given := strings.TrimSpace(req.GivenName)
		if given == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "请填写姓名"})
			return
		}
		surname := strings.TrimSpace(req.Surname)
		if surname == "" {
			surname = familySurname
		}
		if req.Gender != 1 && req.Gender != 2 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "请选择性别"})
			return
		}
		if req.Generation < 1 || req.Generation > 200 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "请填写正确的世代（1 以上）"})
			return
		}
		fatherName := strings.TrimSpace(req.FatherName)
		motherName := strings.TrimSpace(req.MotherName)
		if utf8.RuneCountInString(fatherName) > collectMaxName || utf8.RuneCountInString(motherName) > collectMaxName {
			c.JSON(http.StatusBadRequest, gin.H{"error": "父母姓名过长"})
			return
		}
		birthG, _, birthMarked, err := parseCollectDate(req.Birth, false)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "出生：" + err.Error()})
			return
		}
		deathG, deathEra, _, err := parseCollectDate(req.Death, true)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "卒年：" + err.Error()})
			return
		}
		if err := validateCollectText(req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		spouses, msg := normalizeCollectSpouses(req.Spouses)
		if msg != "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": msg})
			return
		}
		children, msg := normalizeCollectChildren(req.Children)
		if msg != "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": msg})
			return
		}
		relatives, msg := normalizeCollectRelatives(req.Relatives)
		if msg != "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": msg})
			return
		}
		m = Member{
			Surname:        surname,
			GivenName:      given,
			Name:           surname + given,
			Gender:         req.Gender,
			Generation:     req.Generation,
			RecordType:     "内纪",
			ClanType:       "本生",
			BirthCalendar:  "solar",
			DeathCalendar:  "solar",
			BirthGregorian: birthG,
			DeathGregorian: deathG,
			DeathEra:       deathEra,
			NativePlace:    strings.TrimSpace(req.NativePlace),
			CurrentPlace:   strings.TrimSpace(req.CurrentPlace),
			Biography:      strings.TrimSpace(req.Biography),
			Phone:          strings.TrimSpace(req.Phone),
			BranchID:       branchID,
			Branch:         branchName,
		}
		// 亲属自述未单独填房支时，继承提交人所选房支（便于交叉比对消歧）
		for i := range relatives {
			// 显式填写了房支（名称或 id）的亲属保留原值，只给完全没填的继承
			if strings.TrimSpace(relatives[i].Branch) == "" && relatives[i].BranchID == 0 {
				relatives[i].Branch = branchName
				relatives[i].BranchID = branchID
			}
		}
		for i := range children {
			if strings.TrimSpace(children[i].Surname) == "" {
				children[i].Surname = surname
			}
		}
		extra = CollectExtra{Token: t.Token, Note: t.Note, FatherName: fatherName, MotherName: motherName, Spouses: spouses, Children: children, Relatives: relatives}
		if birthMarked {
			extra.BirthMark = strings.TrimSpace(req.Birth)
		}
		// 父母按姓名唯一匹配（只认「世代 = 本人世代 - 1」，避免因世代填错触发整支顺移）
		h.resolveCollectParents(&m, extra)
		// 生母未匹配到本谱/生父配偶时，把姓名记进备注，避免信息丢失
		if motherName != "" && m.MotherID == 0 && m.MotherSpouseID == 0 && !strings.Contains(m.Biography, "生母："+motherName) {
			m.Biography = appendCollectNote(m.Biography, "生母："+motherName+"（采集时未匹配到本谱成员）")
		}
		memberName = m.Name
		fatherKey = fatherName
	}

	// 防重复：同 token + 同姓名 + 同生父 + 同房支（新增）；同 token + 同成员（补充）
	// 房支不同视为不同人，不会被当成重复提交；房支缺失按原规则（空房支互相去重）
	if h.collectDuplicateExists(t.Token, memberName, fatherKey, collectBranchKey(req.BranchID, req.Branch), targetID) {
		c.JSON(http.StatusConflict, gin.H{"error": "您已提交过，正在等待审核，请勿重复提交"})
		return
	}

	payloadBytes, err := mergeCollectPayload(&m, extra)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "提交内容序列化失败"})
		return
	}
	payload := string(payloadBytes)
	changes := computeChanges(h.DB, "member", action, entityID, payload)
	changesJSON, _ := json.Marshal(changes)
	submitterName := "微信采集"
	res, err := h.DB.Exec(`INSERT INTO edit_drafts (entity_type, action, entity_id, payload, changes, submitted_by, submitted_by_name, status)
		VALUES ('member', ?, ?, ?, ?, 0, ?, 'pending')`, action, entityID, payload, string(changesJSON), submitterName)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "提交失败，请稍后再试"})
		return
	}
	draftID, _ := res.LastInsertId()
	subRes, err := h.DB.Exec(`INSERT INTO collect_submissions (token, draft_id, member_name, father_key, branch_id, branch, branch_key, target_member_id, ip, status)
		VALUES (?,?,?,?,?,?,?,?,?,'pending')`, t.Token, draftID, memberName, fatherKey, req.BranchID, req.Branch,
		collectBranchKey(req.BranchID, req.Branch), targetID, c.ClientIP())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "提交失败，请稍后再试"})
		return
	}
	subID, _ := subRes.LastInsertId()
	h.saveCollectRelatives(draftID, subID, memberName, m.Generation, collectOwnerFatherName(h.DB, &m, extra), strings.TrimSpace(m.Branch), extra.Relatives)
	c.JSON(http.StatusOK, gin.H{
		"ok":            true,
		"submission_id": subID,
		"status":        "pending",
		"message":       "已提交，待理事会审核通过后写入族谱",
	})
}

// SubmitStatus 查询自己的提交进度（凭 token + submission_id）
// GET /api/collect/:token/status?id=123
func (h *CollectHandler) SubmitStatus(c *gin.Context) {
	tokenStr := strings.TrimSpace(c.Param("token"))
	if _, reason := h.findCollectToken(tokenStr); reason == "采集链接无效" {
		c.JSON(http.StatusNotFound, gin.H{"error": reason})
		return
	}
	id, _ := strconv.ParseInt(c.Query("id"), 10, 64)
	if id <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "缺少提交编号"})
		return
	}
	var status, reason string
	err := h.DB.QueryRow(`SELECT CASE WHEN d.id IS NOT NULL THEN d.status ELSE s.status END, COALESCE(d.reason,'')
		FROM collect_submissions s LEFT JOIN edit_drafts d ON d.id = s.draft_id
		WHERE s.id = ? AND s.token = ?`, id, tokenStr).Scan(&status, &reason)
	if err == sql.ErrNoRows {
		c.JSON(http.StatusNotFound, gin.H{"error": "未找到该提交记录"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询失败"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": status, "reason": reason})
}

// ===== 限流（内存级，每 IP / 每 token 每分钟）=====

var collectRateMu sync.Mutex
var collectRateHits = map[string][]time.Time{}

// collectRateAllow 返回是否放行；不放行时第二个返回值是建议等待秒数
func collectRateAllow(key string, limit int, window time.Duration) (bool, int) {
	now := time.Now()
	collectRateMu.Lock()
	defer collectRateMu.Unlock()
	if len(collectRateHits) > 2000 {
		for k, v := range collectRateHits {
			if len(v) == 0 || now.Sub(v[len(v)-1]) > window*2 {
				delete(collectRateHits, k)
			}
		}
	}
	arr := collectRateHits[key]
	cutoff := now.Add(-window)
	keep := make([]time.Time, 0, len(arr)+1)
	for _, t := range arr {
		if t.After(cutoff) {
			keep = append(keep, t)
		}
	}
	if len(keep) >= limit {
		collectRateHits[key] = keep
		wait := int(time.Until(keep[0].Add(window)).Seconds()) + 1
		if wait < 1 {
			wait = 1
		}
		return false, wait
	}
	collectRateHits[key] = append(keep, now)
	return true, 0
}

// ===== 校验/解析辅助 =====

func parseCollectDate(raw string, isDeath bool) (gregorian, era string, marked bool, err error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", "", false, nil
	}
	if isDeathMarkText(s) {
		if isDeath {
			return "", s, true, nil
		}
		// 出生年填「失考」：按「生年未詳」入库（空日期），由调用方把原词放进采集备注
		return "", "", true, nil
	}
	if len(s) == 4 {
		if y, e := strconv.Atoi(s); e == nil && y >= 1 && y <= 2100 {
			return s, "", false, nil
		}
	}
	if t, e := time.Parse("2006-01-02", s); e == nil && t.Year() >= 1 && t.Year() <= 2100 {
		return t.Format("2006-01-02"), "", false, nil
	}
	return "", "", false, errors.New("请填写年份（如 1951）或日期（如 1951-03-15），也可留空或填「失考」")
}

func validateCollectText(req CollectSubmitReq) error {
	if utf8.RuneCountInString(strings.TrimSpace(req.NativePlace)) > collectMaxPlace ||
		utf8.RuneCountInString(strings.TrimSpace(req.CurrentPlace)) > collectMaxPlace {
		return fmt.Errorf("籍贯/现居地不能超过 %d 字", collectMaxPlace)
	}
	if utf8.RuneCountInString(strings.TrimSpace(req.Biography)) > collectMaxBio {
		return fmt.Errorf("生平/备注不能超过 %d 字", collectMaxBio)
	}
	if utf8.RuneCountInString(strings.TrimSpace(req.Phone)) > collectMaxPhone {
		return fmt.Errorf("联系电话不能超过 %d 字", collectMaxPhone)
	}
	return nil
}

// ===== 亲属自述：关系词规范 / 校验 / 落索引表 =====

// collectRelationAliases 关系词别名归一（表单只发标准词；兼容手工接口/旧输入）
var collectRelationAliases = map[string]string{
	"父": "父", "父亲": "父", "爸": "父", "爸爸": "父",
	"母": "母", "母亲": "母", "妈": "母", "妈妈": "母",
	"祖父": "祖父", "爷爷": "祖父",
	"祖母": "祖母", "奶奶": "祖母",
	"伯父": "伯父", "伯伯": "伯父", "大伯": "伯父",
	"叔父": "叔父", "叔叔": "叔父",
	"姑母": "姑母", "姑妈": "姑母", "姑姑": "姑母",
	"舅": "舅", "舅舅": "舅",
	"姨": "姨", "姨妈": "姨", "姨母": "姨",
	"兄弟": "兄弟", "兄": "兄弟", "弟": "兄弟", "哥哥": "兄弟", "弟弟": "兄弟",
	"姐妹": "姐妹", "姐": "姐妹", "妹": "姐妹", "姐姐": "姐妹", "妹妹": "姐妹",
	"配偶": "配偶", "妻": "配偶", "妻子": "配偶", "夫": "配偶", "丈夫": "配偶",
	"子女": "子女", "儿子": "子女", "女儿": "子女",
	"其他": "其他",
}

// collectRelationAllowed 允许入库的关系词（白名单，防止任意文本进入比对/展示）
var collectRelationAllowed = map[string]bool{
	"父": true, "母": true, "祖父": true, "祖母": true,
	"伯父": true, "叔父": true, "姑母": true, "舅": true, "姨": true,
	"兄弟": true, "姐妹": true, "配偶": true, "子女": true, "其他": true,
}

// normalizeCollectRelation 归一关系词（未知词原样返回，交给白名单拒绝）
func normalizeCollectRelation(s string) string {
	s = strings.TrimSpace(s)
	if v, ok := collectRelationAliases[s]; ok {
		return v
	}
	return s
}

// normalizeCollectRelatives 清理/校验亲属自述列表；完全空白的行直接忽略
func normalizeCollectRelatives(list []CollectRelativeReq) ([]CollectRelativeReq, string) {
	out := make([]CollectRelativeReq, 0, len(list))
	seen := map[string]bool{}
	for _, r := range list {
		r.Relation = normalizeCollectRelation(r.Relation)
		r.Name = strings.TrimSpace(r.Name)
		r.FatherName = strings.TrimSpace(r.FatherName)
		r.Note = strings.TrimSpace(r.Note)
		r.Rank = strings.TrimSpace(r.Rank)
		r.Branch = strings.TrimSpace(r.Branch)
		if r.Relation == "" && r.Name == "" && r.FatherName == "" && r.Note == "" && r.Rank == "" && r.Branch == "" {
			continue
		}
		if r.Relation == "" {
			return nil, "亲属自述缺少关系词"
		}
		if !collectRelationAllowed[r.Relation] {
			return nil, fmt.Sprintf("亲属关系词「%s」不支持（可选：父/母/祖父/祖母/伯父/叔父/姑母/舅/姨/兄弟/姐妹/配偶/子女/其他）", r.Relation)
		}
		if r.Name == "" {
			return nil, "亲属自述缺少对方姓名"
		}
		if utf8.RuneCountInString(r.Name) > collectMaxName*2 {
			return nil, "亲属姓名过长"
		}
		if utf8.RuneCountInString(r.FatherName) > collectMaxName*2 {
			return nil, "亲属父亲姓名过长"
		}
		if utf8.RuneCountInString(r.Note) > 200 {
			return nil, "亲属备注不能超过 200 字"
		}
		if utf8.RuneCountInString(r.Rank) > 30 {
			return nil, "亲属排行不能超过 30 字"
		}
		if utf8.RuneCountInString(r.Branch) > collectMaxBranch {
			return nil, fmt.Sprintf("亲属所属房支不能超过 %d 字", collectMaxBranch)
		}
		if r.BranchID < 0 {
			r.BranchID = 0
		}
		key := r.Relation + "|" + r.Name + "|" + r.FatherName + "|" + r.Branch + "|" + strconv.FormatInt(r.BranchID, 10)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, r)
		if len(out) > collectMaxRelatives {
			return nil, fmt.Sprintf("亲属自述最多填写 %d 条", collectMaxRelatives)
		}
	}
	return out, ""
}

// collectOwnerFatherName 取提交人的生父姓名（采集表单填的优先，补充已有成员时按 father_id 反查）
func collectOwnerFatherName(db *sql.DB, m *Member, extra CollectExtra) string {
	if s := strings.TrimSpace(extra.FatherName); s != "" {
		return s
	}
	if m != nil && m.FatherID > 0 {
		var n string
		if db.QueryRow(`SELECT name FROM members WHERE id = ?`, m.FatherID).Scan(&n) == nil {
			return strings.TrimSpace(n)
		}
	}
	return ""
}

// saveCollectRelatives 把亲属自述写入 collect_relatives 索引表（payload 里同时保留完整一份）
func (h *CollectHandler) saveCollectRelatives(draftID, submissionID int64, ownerName string, ownerGeneration int, ownerFather, ownerBranch string, list []CollectRelativeReq) {
	ownerBranch = strings.TrimSpace(ownerBranch)
	for _, r := range list {
		branch := strings.TrimSpace(r.Branch)
		if branch == "" {
			branch = ownerBranch
		}
		branchID := r.BranchID
		h.DB.Exec(`INSERT INTO collect_relatives
			(draft_id, submission_id, owner_name, owner_generation, owner_father, owner_branch, relation, target_name, target_father, branch_id, branch, note, rank)
			VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			draftID, submissionID, ownerName, ownerGeneration, ownerFather, ownerBranch,
			r.Relation, r.Name, r.FatherName, branchID, branch, r.Note, r.Rank)
	}
}

func normalizeCollectSpouses(list []CollectSpouseReq) ([]CollectSpouseReq, string) {
	out := make([]CollectSpouseReq, 0, len(list))
	for _, s := range list {
		s.Surname = strings.TrimSpace(s.Surname)
		s.GivenName = strings.TrimSpace(s.GivenName)
		s.Type = strings.TrimSpace(s.Type)
		s.SonInLawType = normalizeSonInLawType(s.SonInLawType)
		s.Birth = strings.TrimSpace(s.Birth)
		s.Death = strings.TrimSpace(s.Death)
		s.Remark = strings.TrimSpace(s.Remark)
		if s.Surname == "" && s.GivenName == "" && s.Birth == "" && s.Death == "" && s.Remark == "" {
			continue
		}
		if s.GivenName == "" {
			// 只填了姓：把整段当姓名（避免丢名字）
			if s.Surname == "" {
				continue
			}
			s.GivenName = s.Surname
			s.Surname = ""
		}
		if utf8.RuneCountInString(s.Surname)+utf8.RuneCountInString(s.GivenName) > collectMaxName*2 {
			return nil, "配偶姓名过长"
		}
		if s.Type == "" {
			s.Type = "正配"
		}
		switch s.Type {
		case "正配", "继配", "侧室":
		default:
			s.Type = "正配"
		}
		if utf8.RuneCountInString(s.Remark) > 200 {
			return nil, "配偶备注不能超过 200 字"
		}
		if _, _, _, err := parseCollectDate(s.Birth, false); err != nil {
			return nil, "配偶出生：" + err.Error()
		}
		if _, _, _, err := parseCollectDate(s.Death, true); err != nil {
			return nil, "配偶卒年：" + err.Error()
		}
		out = append(out, s)
		if len(out) > collectMaxSpouses {
			return nil, fmt.Sprintf("配偶最多填写 %d 位", collectMaxSpouses)
		}
	}
	return out, ""
}

func normalizeCollectChildren(list []CollectChildReq) ([]CollectChildReq, string) {
	out := make([]CollectChildReq, 0, len(list))
	for _, c := range list {
		c.Surname = strings.TrimSpace(c.Surname)
		c.GivenName = strings.TrimSpace(c.GivenName)
		c.Rank = strings.TrimSpace(c.Rank)
		c.Birth = strings.TrimSpace(c.Birth)
		c.Death = strings.TrimSpace(c.Death)
		if c.Surname == "" && c.GivenName == "" && c.Birth == "" && c.Death == "" && c.Rank == "" {
			continue
		}
		if c.GivenName == "" {
			if c.Surname == "" {
				continue
			}
			c.GivenName = c.Surname
			c.Surname = ""
		}
		if c.Gender != 1 && c.Gender != 2 {
			c.Gender = 1
		}
		if utf8.RuneCountInString(c.Surname)+utf8.RuneCountInString(c.GivenName) > collectMaxName*2 {
			return nil, "子女姓名过长"
		}
		if utf8.RuneCountInString(c.Rank) > 30 {
			return nil, "子女排行过长"
		}
		if _, _, _, err := parseCollectDate(c.Birth, false); err != nil {
			return nil, "子女生年：" + err.Error()
		}
		if _, _, _, err := parseCollectDate(c.Death, true); err != nil {
			return nil, "子女卒年：" + err.Error()
		}
		out = append(out, c)
		if len(out) > collectMaxChildren {
			return nil, fmt.Sprintf("子女最多填写 %d 位", collectMaxChildren)
		}
	}
	return out, ""
}

// resolveAppendTarget 补充已有成员：按姓名 +（可选）世代 +（可选）房支唯一匹配。
// 房支用于同名消歧：先按姓名/世代取候选，若选了房支则优先筛同房支（id 优先，其次名称文本）；
// 房支缺失或未选时保持原规则（保守：不因房支缺失放宽匹配）。
func (h *CollectHandler) resolveAppendTarget(name string, generation int, branchID int64, branch string) (int64, string) {
	name = strings.TrimSpace(name)
	branch = strings.TrimSpace(branch)
	if name == "" {
		return 0, "请填写要补充的成员姓名"
	}
	q := `SELECT id, COALESCE(generation,0), COALESCE(branch_id,0), COALESCE(branch,'') FROM members WHERE name = ?`
	args := []interface{}{name}
	if generation > 0 {
		q += ` AND generation = ?`
		args = append(args, generation)
	}
	rows, err := h.DB.Query(q+` ORDER BY id`, args...)
	if err != nil {
		return 0, "查询失败"
	}
	defer rows.Close()
	type cand struct {
		id       int64
		gen      int
		branchID int64
		branch   string
	}
	all := []cand{}
	for rows.Next() {
		var c cand
		if rows.Scan(&c.id, &c.gen, &c.branchID, &c.branch) == nil {
			all = append(all, c)
		}
	}
	if len(all) == 0 {
		if generation > 0 {
			return 0, "未找到该成员，请核对姓名与世代"
		}
		return 0, "未找到该成员，请核对姓名（同名可填写世代或房支）"
	}
	if branchID > 0 || branch != "" {
		// 房支消歧：只认同房支候选（有 id 比 id；否则比名称文本）
		matched := []cand{}
		for _, c := range all {
			if branchID > 0 && c.branchID > 0 {
				if c.branchID == branchID {
					matched = append(matched, c)
				}
				continue
			}
			if branch != "" && strings.TrimSpace(c.branch) == branch {
				matched = append(matched, c)
			}
		}
		if len(matched) == 0 {
			if len(all) == 1 {
				return 0, "所选房支与该成员不符，请核对房支"
			}
			return 0, fmt.Sprintf("所选房支下未找到该成员（同名 %d 位），请核对房支或填写世代", len(all))
		}
		if len(matched) == 1 {
			return matched[0].id, ""
		}
		return 0, fmt.Sprintf("该房支下有 %d 位同名成员，请填写世代精确匹配", len(matched))
	}
	if len(all) == 1 {
		return all[0].id, ""
	}
	return 0, fmt.Sprintf("有 %d 位同名成员，请填写世代或选择房支精确匹配", len(all))
}

// resolveCollectParents 按姓名唯一匹配生父/生母（只认上一世代，避免触发整支顺移）
func (h *CollectHandler) resolveCollectParents(m *Member, extra CollectExtra) {
	if m == nil {
		return
	}
	expected := m.Generation - 1
	branchID, branchName := m.BranchID, strings.TrimSpace(m.Branch)
	if m.FatherID == 0 && extra.FatherName != "" {
		if id := h.resolveUniqueMember(extra.FatherName, 1, expected, branchID, branchName); id > 0 {
			m.FatherID = id
		} else if strings.TrimSpace(m.BirthFatherText) == "" {
			m.BirthFatherText = extra.FatherName
		}
	}
	if m.MotherID == 0 && m.MotherSpouseID == 0 && extra.MotherName != "" {
		linked := false
		if m.FatherID > 0 {
			var sid int64
			if err := h.DB.QueryRow(`SELECT id FROM spouses WHERE member_id = ? AND name = ? ORDER BY id LIMIT 1`, m.FatherID, extra.MotherName).Scan(&sid); err == nil && sid > 0 {
				m.MotherSpouseID = sid
				linked = true
			}
		}
		if !linked {
			if id := h.resolveUniqueMember(extra.MotherName, 2, expected, branchID, branchName); id > 0 {
				m.MotherID = id
			}
		}
	}
}

func (h *CollectHandler) resolveUniqueMember(name string, gender, expectedGeneration int, branchID int64, branch string) int64 {
	name = strings.TrimSpace(name)
	branch = strings.TrimSpace(branch)
	if name == "" {
		return 0
	}
	// 先按「上一世代」匹配；同名多位时用提交人房支消歧（房支不同视为不同人）
	if expectedGeneration >= 0 {
		type cand struct {
			id       int64
			branchID int64
			branch   string
		}
		cands := []cand{}
		rows, err := h.DB.Query(`SELECT id, COALESCE(branch_id,0), COALESCE(branch,'') FROM members WHERE name = ? AND gender = ? AND generation = ? ORDER BY id`, name, gender, expectedGeneration)
		if err == nil {
			for rows.Next() {
				var c cand
				if rows.Scan(&c.id, &c.branchID, &c.branch) == nil {
					cands = append(cands, c)
				}
			}
			rows.Close()
		}
		if len(cands) == 1 {
			return cands[0].id
		}
		if len(cands) > 1 && (branchID > 0 || branch != "") {
			matched := []int64{}
			for _, c := range cands {
				if branchID > 0 && c.branchID > 0 {
					if c.branchID == branchID {
						matched = append(matched, c.id)
					}
					continue
				}
				if branch != "" && strings.TrimSpace(c.branch) == branch {
					matched = append(matched, c.id)
				}
			}
			if len(matched) == 1 {
				return matched[0]
			}
		}
	}
	// 世代对不上：只在全库同名同性别唯一时兜底（不触发顺移，因为 applyCreate 会看到世代冲突——所以这里不放宽）
	// 说明：为安全起见，采集只能关联到上一世代的成员；对不上就当谱外文本处理。
	return 0
}

func (h *CollectHandler) collectDuplicateExists(token, name, fatherKey, branchKey string, targetID int64) bool {
	var n int
	if targetID > 0 {
		h.DB.QueryRow(`SELECT COUNT(*) FROM collect_submissions WHERE token = ? AND target_member_id = ? AND status IN ('pending','approved')`, token, targetID).Scan(&n)
		return n > 0
	}
	name = crossNormName(name)
	fatherKey = crossNormName(fatherKey)
	h.DB.QueryRow(`SELECT COUNT(*) FROM collect_submissions WHERE token = ? AND target_member_id = 0 AND member_name = ? AND father_key = ? AND COALESCE(branch_key,'') = ? AND status IN ('pending','approved')`,
		token, name, fatherKey, branchKey).Scan(&n)
	return n > 0
}

// applyCollectAppend 把「补充已有成员」的提交合并进已有成员（仅覆盖提交里填写的字段）
func applyCollectAppend(m *Member, req *CollectSubmitReq) error {
	changed := false
	if s := strings.TrimSpace(req.Birth); s != "" {
		greg, _, marked, err := parseCollectDate(s, false)
		if err != nil {
			return errors.New("出生：" + err.Error())
		}
		if marked {
			// 出生失考：不动已有日期，也不写入无意义的年号
		} else if greg != "" {
			m.BirthGregorian = greg
			m.BirthCalendar = "solar"
			changed = true
		}
	}
	if s := strings.TrimSpace(req.Death); s != "" {
		greg, era, _, err := parseCollectDate(s, true)
		if err != nil {
			return errors.New("卒年：" + err.Error())
		}
		if era != "" {
			m.DeathEra = era
			m.DeathGregorian = ""
			m.DeathLunar = ""
			m.DeathGanzhi = ""
			changed = true
		} else if greg != "" {
			m.DeathGregorian = greg
			m.DeathEra = ""
			m.DeathCalendar = "solar"
			changed = true
		}
	}
	if s := strings.TrimSpace(req.NativePlace); s != "" && s != m.NativePlace {
		m.NativePlace = s
		changed = true
	}
	if s := strings.TrimSpace(req.CurrentPlace); s != "" && s != m.CurrentPlace {
		m.CurrentPlace = s
		changed = true
	}
	if s := strings.TrimSpace(req.Biography); s != "" {
		if m.Biography == "" {
			m.Biography = s
		} else if !strings.Contains(m.Biography, s) {
			m.Biography = appendCollectNote(m.Biography, s)
		}
		changed = true
	}
	if s := strings.TrimSpace(req.Phone); s != "" && s != m.Phone {
		m.Phone = s
		changed = true
	}
	// 房支：表单选了/填了才更新（未选不改动原房支）
	if req.BranchID > 0 || strings.TrimSpace(req.Branch) != "" {
		if m.BranchID != req.BranchID || strings.TrimSpace(m.Branch) != strings.TrimSpace(req.Branch) {
			m.BranchID = req.BranchID
			m.Branch = strings.TrimSpace(req.Branch)
			changed = true
		}
	}
	if len(req.Spouses) == 0 && len(req.Children) == 0 && len(req.Relatives) == 0 && !changed {
		return errors.New("请至少填写一项要补充的内容")
	}
	return nil
}

func appendCollectNote(existing, note string) string {
	existing = strings.TrimSpace(existing)
	note = strings.TrimSpace(note)
	if note == "" {
		return existing
	}
	if existing == "" {
		return note
	}
	if strings.Contains(existing, note) {
		return existing
	}
	return existing + "\n" + note
}

// mergeCollectPayload 把成员字段与采集附加信息合并成编辑草稿 payload（保持 Member 字段在顶层）
func mergeCollectPayload(m *Member, extra CollectExtra) ([]byte, error) {
	mb, err := json.Marshal(m)
	if err != nil {
		return nil, err
	}
	var obj map[string]interface{}
	if err := json.Unmarshal(mb, &obj); err != nil {
		return nil, err
	}
	if extra.Token != "" {
		obj["collect_token"] = extra.Token
	}
	if extra.Note != "" {
		obj["collect_note"] = extra.Note
	}
	if extra.FatherName != "" {
		obj["collect_father_name"] = extra.FatherName
	}
	if extra.MotherName != "" {
		obj["collect_mother_name"] = extra.MotherName
	}
	if extra.BirthMark != "" {
		obj["collect_birth_mark"] = extra.BirthMark
	}
	if len(extra.Spouses) > 0 {
		obj["collect_spouses"] = extra.Spouses
	}
	if len(extra.Children) > 0 {
		obj["collect_children"] = extra.Children
	}
	if len(extra.Relatives) > 0 {
		obj["collect_relatives"] = extra.Relatives
	}
	return json.Marshal(obj)
}

// collectExtraChanges 审核页「查看修改」展示采集来源/父母/配偶/子女等附加项
func collectExtraChanges(extra CollectExtra) []FieldChange {
	var out []FieldChange
	if extra.Token != "" {
		src := "微信采集"
		if strings.TrimSpace(extra.Note) != "" {
			src += " · " + strings.TrimSpace(extra.Note)
		}
		out = append(out, FieldChange{Field: "采集来源", From: "", To: src})
	}
	if strings.TrimSpace(extra.FatherName) != "" {
		out = append(out, FieldChange{Field: "采集：生父姓名", From: "", To: strings.TrimSpace(extra.FatherName)})
	}
	if strings.TrimSpace(extra.MotherName) != "" {
		out = append(out, FieldChange{Field: "采集：生母姓名", From: "", To: strings.TrimSpace(extra.MotherName)})
	}
	if strings.TrimSpace(extra.BirthMark) != "" {
		out = append(out, FieldChange{Field: "采集：出生", From: "", To: strings.TrimSpace(extra.BirthMark)})
	}
	if len(extra.Spouses) > 0 {
		names := make([]string, 0, len(extra.Spouses))
		for _, s := range extra.Spouses {
			full := strings.TrimSpace(s.Surname + s.GivenName)
			if full == "" {
				continue
			}
			if s.Type != "" {
				full += "（" + s.Type + "）"
			}
			names = append(names, full)
		}
		if len(names) > 0 {
			out = append(out, FieldChange{Field: "采集：配偶", From: "", To: strings.Join(names, "、")})
		}
	}
	if len(extra.Children) > 0 {
		names := make([]string, 0, len(extra.Children))
		for _, c := range extra.Children {
			full := strings.TrimSpace(c.Surname + c.GivenName)
			if full == "" {
				continue
			}
			if c.Gender == 2 {
				full += "（女）"
			}
			names = append(names, full)
		}
		if len(names) > 0 {
			out = append(out, FieldChange{Field: "采集：子女", From: "", To: strings.Join(names, "、")})
		}
	}
	if len(extra.Relatives) > 0 {
		items := make([]string, 0, len(extra.Relatives))
		for _, r := range extra.Relatives {
			txt := strings.TrimSpace(r.Relation) + "：" + strings.TrimSpace(r.Name)
			if strings.TrimSpace(r.FatherName) != "" {
				txt += "（父 " + strings.TrimSpace(r.FatherName) + "）"
			}
			if strings.TrimSpace(r.Rank) != "" {
				txt += "（" + strings.TrimSpace(r.Rank) + "）"
			}
			if strings.TrimSpace(r.Note) != "" {
				txt += "（" + strings.TrimSpace(r.Note) + "）"
			}
			items = append(items, txt)
		}
		if len(items) > 0 {
			out = append(out, FieldChange{Field: "采集：亲属自述", From: "", To: strings.Join(items, "；")})
		}
	}
	return out
}

// decodeCollectExtra 从草稿 payload 解析采集附加字段（无采集标记时 ok=false）
func decodeCollectExtra(payload string) (CollectExtra, bool) {
	var extra CollectExtra
	if strings.TrimSpace(payload) == "" {
		return extra, false
	}
	if err := json.Unmarshal([]byte(payload), &extra); err != nil {
		return extra, false
	}
	if strings.TrimSpace(extra.Token) == "" && len(extra.Spouses) == 0 && len(extra.Children) == 0 && len(extra.Relatives) == 0 {
		return extra, false
	}
	return extra, true
}

// loadMemberFull 读成员整行并解密（供补充已有成员时合并后回写；包含 DNA 字段，避免更新时被清空/二次加密）
func loadMemberFull(db *sql.DB, encKey string, id int64) (*Member, error) {
	var m Member
	err := db.QueryRow(`SELECT id, generation, branch, branch_id, surname, given_name, name, zi, hao, generation_word,
		rank, gender, father_id, mother_id, mother_spouse_id, clan_type, record_type, foster_father_id, birth_father_text,
		birth_calendar, birth_gregorian, birth_lunar, birth_ganzhi, birth_era, COALESCE(birth_hour,''), death_gregorian, death_lunar, death_ganzhi, death_era, COALESCE(death_hour,''), COALESCE(death_calendar,'lunar'),
		lifespan, COALESCE(native_place,''), COALESCE(current_place,''), COALESCE(title,''), COALESCE(occupation,''), COALESCE(education,''), COALESCE(biography,''), COALESCE(burial_place,''), COALESCE(portrait,''), COALESCE(married_out,''), COALESCE(former_name,''), COALESCE(phone,''),
		COALESCE(dna_haploid,''), COALESCE(dna_diploid,''), COALESCE(dna_mito,''), COALESCE(lineage_side,''), COALESCE(lineage_adoption_id,0)
		FROM members WHERE id = ?`, id).Scan(&m.ID, &m.Generation, &m.Branch, &m.BranchID, &m.Surname, &m.GivenName, &m.Name, &m.Zi, &m.Hao, &m.GenerationWord,
		&m.Rank, &m.Gender, &m.FatherID, &m.MotherID, &m.MotherSpouseID, &m.ClanType, &m.RecordType, &m.FosterFatherID, &m.BirthFatherText,
		&m.BirthCalendar, &m.BirthGregorian, &m.BirthLunar, &m.BirthGanzhi, &m.BirthEra, &m.BirthHour, &m.DeathGregorian, &m.DeathLunar, &m.DeathGanzhi, &m.DeathEra, &m.DeathHour, &m.DeathCalendar,
		&m.Lifespan, &m.NativePlace, &m.CurrentPlace, &m.Title, &m.Occupation, &m.Education, &m.Biography, &m.BurialPlace, &m.Portrait, &m.MarriedOut, &m.FormerName, &m.Phone,
		&m.DNAHaploid, &m.DNADiploid, &m.DNAMito, &m.LineageSide, &m.LineageAdoptionID)
	if err != nil {
		return nil, err
	}
	// 过继关系也要带上：applyUpdate 会按 m.Adoptions 回写（nil 时只按 FosterFatherID 补一条，会丢兼祧多条）
	m.Adoptions = loadAdoptions(db, id)
	m.DecryptSensitive(encKey)
	return &m, nil
}

// applyCollectFamily 审核通过后创建采集的配偶/子女（幂等：已存在同名配偶/同父母子女会跳过）
func applyCollectFamily(h *DraftHandler, mh *MemberHandler, parent *Member, extra CollectExtra, changedByName string) error {
	if parent == nil {
		return nil
	}
	parentID := parent.ID
	sh := &SpouseHandler{DB: h.DB, EncKey: h.EncKey}
	for _, sp := range extra.Spouses {
		name := strings.TrimSpace(sp.Surname + sp.GivenName)
		if strings.TrimSpace(sp.GivenName) == "" || name == "" {
			continue
		}
		var cnt int
		h.DB.QueryRow(`SELECT COUNT(*) FROM spouses WHERE member_id = ? AND name = ?`, parentID, name).Scan(&cnt)
		if cnt > 0 {
			continue
		}
		birthG, _, _, _ := parseCollectDate(sp.Birth, false)
		deathG, deathEra, _, _ := parseCollectDate(sp.Death, true)
		s := Spouse{
			MemberID:       parentID,
			Surname:        strings.TrimSpace(sp.Surname),
			GivenName:      strings.TrimSpace(sp.GivenName),
			Type:           strings.TrimSpace(sp.Type),
			SonInLawType:   normalizeSonInLawType(sp.SonInLawType),
			Remark:         strings.TrimSpace(sp.Remark),
			BirthCalendar:  "solar",
			BirthGregorian: birthG,
			DeathCalendar:  "solar",
			DeathGregorian: deathG,
			DeathEra:       deathEra,
		}
		if s.Type == "" {
			s.Type = "正配"
		}
		if _, err := sh.applyCreate(&s, 0, changedByName); err != nil {
			return fmt.Errorf("创建配偶「%s」失败：%w", name, err)
		}
	}
	// 主配偶（正配优先）用于给子女补生母/生父文本
	var mainSpouseID int64
	var mainSpouseName string
	_ = h.DB.QueryRow(`SELECT id, COALESCE(name,'') FROM spouses WHERE member_id = ?
		ORDER BY CASE WHEN type = '正配' THEN 0 ELSE 1 END, COALESCE(sort_order,0), id LIMIT 1`, parentID).Scan(&mainSpouseID, &mainSpouseName)
	for _, c := range extra.Children {
		given := strings.TrimSpace(c.GivenName)
		if given == "" {
			continue
		}
		surname := strings.TrimSpace(c.Surname)
		if surname == "" {
			surname = parent.Surname
		}
		full := surname + given
		var cnt int
		if parent.Gender == 2 {
			h.DB.QueryRow(`SELECT COUNT(*) FROM members WHERE name = ? AND mother_id = ?`, full, parentID).Scan(&cnt)
		} else {
			h.DB.QueryRow(`SELECT COUNT(*) FROM members WHERE name = ? AND father_id = ?`, full, parentID).Scan(&cnt)
		}
		if cnt > 0 {
			continue
		}
		birthG, _, _, _ := parseCollectDate(c.Birth, false)
		deathG, deathEra, _, _ := parseCollectDate(c.Death, true)
		gen := parent.Generation + 1
		if gen < 1 {
			gen = 1
		}
		ch := Member{
			Surname:        surname,
			GivenName:      given,
			Name:           full,
			Gender:         c.Gender,
			Rank:           strings.TrimSpace(c.Rank),
			Generation:     gen,
			RecordType:     "内纪",
			ClanType:       "本生",
			BranchID:       parent.BranchID,
			Branch:         parent.Branch,
			BirthCalendar:  "solar",
			BirthGregorian: birthG,
			DeathCalendar:  "solar",
			DeathGregorian: deathG,
			DeathEra:       deathEra,
		}
		if ch.Gender != 1 && ch.Gender != 2 {
			ch.Gender = 1
		}
		if parent.Gender == 2 {
			ch.MotherID = parentID
			if mainSpouseName != "" {
				ch.BirthFatherText = mainSpouseName
			}
		} else {
			ch.FatherID = parentID
			if mainSpouseID > 0 {
				ch.MotherSpouseID = mainSpouseID
			}
		}
		if _, err := mh.applyCreate(&ch, 0, changedByName); err != nil {
			return fmt.Errorf("创建子女「%s」失败：%w", full, err)
		}
	}
	return nil
}
