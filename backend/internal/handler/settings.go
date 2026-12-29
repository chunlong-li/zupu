package handler

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"

	dbpkg "familytree/internal/db"
	"familytree/internal/discovery"

	"github.com/gin-gonic/gin"
)

// SettingsHandler 系统设置
type SettingsHandler struct {
	DB      *sql.DB
	DataDir string // 数据根目录（属主覆盖：<DataDir>/config/menu.json，升级不覆盖）
	WebDir  string // 前端静态目录（随更新包下发的默认菜单：<WebDir>/menu.json）
}

// FamilyName 获取/设置家族名称
func (h *SettingsHandler) GetFamilyName(c *gin.Context) {
	var val string
	h.DB.QueryRow(`SELECT value FROM settings WHERE key = 'family_name'`).Scan(&val)
	c.JSON(http.StatusOK, gin.H{"family_name": val})
}

// UpdateFamilyName 更新家族名称
func (h *SettingsHandler) UpdateFamilyName(c *gin.Context) {
	var body struct {
		FamilyName string `json:"family_name"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	h.DB.Exec(`INSERT OR REPLACE INTO settings (key, value) VALUES ('family_name', ?)`, body.FamilyName)
	c.JSON(http.StatusOK, gin.H{"family_name": body.FamilyName})
}

// GetLoginSecurity 获取登录防爆破配置
func (h *SettingsHandler) GetLoginSecurity(c *gin.Context) {
	maxF, lockMin := GetLoginConfig()
	c.JSON(http.StatusOK, gin.H{"max_failures": maxF, "lock_minutes": lockMin})
}

// UpdateLoginSecurity 更新登录防爆破配置
func (h *SettingsHandler) UpdateLoginSecurity(c *gin.Context) {
	var body struct {
		MaxFailures int `json:"max_failures"`
		LockMinutes int `json:"lock_minutes"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if body.MaxFailures < 1 || body.MaxFailures > 100 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "失败次数阈值需在 1~100 之间"})
		return
	}
	if body.LockMinutes < 1 || body.LockMinutes > 1440 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "锁定时长需在 1~1440 分钟之间"})
		return
	}
	h.DB.Exec(`INSERT OR REPLACE INTO settings (key, value) VALUES ('login_max_failures', ?)`, strconv.Itoa(body.MaxFailures))
	h.DB.Exec(`INSERT OR REPLACE INTO settings (key, value) VALUES ('login_lock_minutes', ?)`, strconv.Itoa(body.LockMinutes))
	// 重新加载到内存
	LoadLoginConfig(h.DB)
	c.JSON(http.StatusOK, gin.H{"max_failures": body.MaxFailures, "lock_minutes": body.LockMinutes})
}

// GetLocalNoAuth 读取「本机（127.0.0.1）访问免登录」开关（默认关）
func (h *SettingsHandler) GetLocalNoAuth(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"enabled": LocalNoAuthEnabled(h.DB)})
}

// UpdateLocalNoAuth 开/关「本机免登录」。仅理事长与超级管理员可改（路由用 system_settings 权限项）。
func (h *SettingsHandler) UpdateLocalNoAuth(c *gin.Context) {
	var body struct {
		Enabled bool `json:"enabled"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	v := "0"
	if body.Enabled {
		v = "1"
	}
	h.DB.Exec(`INSERT OR REPLACE INTO settings (key, value) VALUES ('local_no_auth', ?)`, v)
	c.JSON(http.StatusOK, gin.H{"enabled": body.Enabled})
}

// MDNSSetting 读取「局域网自动发现（mDNS）」设置（默认关）。
func MDNSSetting(db *sql.DB) bool {
	var v string
	db.QueryRow(`SELECT COALESCE((SELECT value FROM settings WHERE key = 'mdns_enabled'), '0')`).Scan(&v)
	return v == "1" || v == "true"
}

// GetMDNS 读取「局域网自动发现（mDNS）」开关（默认关）。
// env_override=true 表示启动时环境变量 FAMILY_TREE_MDNS 显式指定了 0/1，会覆盖这里的设置。
func (h *SettingsHandler) GetMDNS(c *gin.Context) {
	env, overridden := discovery.MDNSEnvOverride()
	c.JSON(http.StatusOK, gin.H{
		"enabled":      MDNSSetting(h.DB),
		"effective":    discovery.MDNSEnabled(h.DB),
		"env_override": overridden,
		"env_value":    env,
	})
}

// UpdateMDNS 保存「局域网自动发现（mDNS）」开关，落库 settings.mdns_enabled（0/1）。
// 仅理事长/超级管理员可改（路由用 system_settings 权限项）；监听在启动时建立，需重启应用生效。
func (h *SettingsHandler) UpdateMDNS(c *gin.Context) {
	var body struct {
		Enabled bool `json:"enabled"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	v := "0"
	if body.Enabled {
		v = "1"
	}
	if _, err := h.DB.Exec(`INSERT OR REPLACE INTO settings (key, value) VALUES ('mdns_enabled', ?)`, v); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "保存失败：" + err.Error()})
		return
	}
	env, overridden := discovery.MDNSEnvOverride()
	c.JSON(http.StatusOK, gin.H{
		"enabled":          body.Enabled,
		"effective":        discovery.MDNSEnabled(h.DB),
		"env_override":     overridden,
		"env_value":        env,
		"restart_required": true,
		"message":          "已保存，重启应用后生效",
	})
}

// GetVersion 获取版本号
func (h *SettingsHandler) GetVersion(c *gin.Context) {
	var val string
	h.DB.QueryRow(`SELECT value FROM settings WHERE key = 'version'`).Scan(&val)
	if val == "" {
		val = "1.4.7"
	}
	var sinceStr string
	h.DB.QueryRow(`SELECT value FROM settings WHERE key = 'deployed_at'`).Scan(&sinceStr)
	since, _ := strconv.ParseInt(sinceStr, 10, 64)
	c.JSON(http.StatusOK, gin.H{"version": val, "since": since})
}

// settingDefaultOn 默认开的显示开关：settings 里没存过或存的不是 0/false 都算开。
func settingDefaultOn(db *sql.DB, key string) bool {
	var v string
	db.QueryRow(`SELECT COALESCE((SELECT value FROM settings WHERE key = ?), '1')`, key).Scan(&v)
	return v != "0" && v != "false"
}

// RuzhuiHangFatherInLaw 入赘挂岳父显示开关，默认开。只影响显示（赘婿挂岳父名下）。
// 本批只带后端读取（岳父子女栏女婿行）；设置页开关与各视图接线在世系筛选批补齐。
func RuzhuiHangFatherInLaw(db *sql.DB) bool {
	return settingDefaultOn(db, "ruzhui_hang_father_in_law")
}

// AdoptionDualHang 过继双挂显示开关，默认开。
// 开=本人挂承嗣父、生父下另挂「出继」副本（兼祧每位嗣父下都挂）；关=只挂承嗣父一边。只影响显示。
// 本批只带后端读取（详情子女栏/亲属区随开关同步）；设置页开关与各视图接线在世系筛选批补齐。
func AdoptionDualHang(db *sql.DB) bool {
	return settingDefaultOn(db, "adoption_dual_hang")
}

// AllowForeignSurname 外姓入谱（外姓同宗）开关，默认关。
// 含义：关=成员姓氏固定为本族姓（新成员不填姓自动填本族姓）；
// 开=成员可用非本族姓氏，且姓氏可自由修改。已有外姓成员数据在开关关闭后照常保留。
func AllowForeignSurname(db *sql.DB) bool {
	var v string
	db.QueryRow(`SELECT COALESCE((SELECT value FROM settings WHERE key = 'allow_foreign_surname'), '0')`).Scan(&v)
	return v == "1" || v == "true"
}

// TreeQuickAdd 宝塔式「选中人物 → 四周方位快捷添加」开关（settings.tree_quick_add），默认关。
// 关 = 点击节点仍直接打开资料卡（改前行为）；开 = 点击节点先选中，四周出现 上父/左兄妹/右配偶/下子女。
// 本开关只影响前端宝塔式（/tree）的交互，不改任何成员/配偶数据。
func TreeQuickAdd(db *sql.DB) bool {
	var v string
	db.QueryRow(`SELECT COALESCE((SELECT value FROM settings WHERE key = 'tree_quick_add'), '0')`).Scan(&v)
	return v == "1" || v == "true"
}

// DateDisplayMode 日期显示口径（settings.date_display_mode，默认 auto）：
//
//	auto  = 按各人记录自己的历法（birth_calendar/death_calendar='solar' 显示公历，空/其它按农历）；
//	solar = 全站成员/配偶一律按公历/公元显示；
//	lunar = 全站成员/配偶一律按农历行文显示。
//
// 迁移兼容：新键缺失时回退旧键 date_display_lunar（1/true → lunar，0/无 → auto）。
// 只影响显示与谱书行文，不修改数据库里的任何日期值。
func DateDisplayMode(db *sql.DB) string {
	return dbpkg.DateDisplayMode(db)
}

// FixedInitialPasswordMinLen 固定初始密码的最短长度（按字符计，至少 6 位）。
const FixedInitialPasswordMinLen = 6

// UseFixedInitialPassword 「固定初始密码」开关（默认关）。
// 开 = 新建用户/自动建号等初始密码场合统一用 settings.fixed_initial_password；
// 关 = 保持原行为（自动建号按姓名派生 12 位、重置/随机类场合随机 12 位数字）。
func UseFixedInitialPassword(db *sql.DB) bool {
	var v string
	db.QueryRow(`SELECT COALESCE((SELECT value FROM settings WHERE key = 'use_fixed_initial_password'), '0')`).Scan(&v)
	return v == "1" || v == "true"
}

// fixedInitialPasswordStored 只读设置里的固定密码原文（不看开关），供「是否已设置」判定用。
func fixedInitialPasswordStored(db *sql.DB) string {
	var v string
	db.QueryRow(`SELECT COALESCE((SELECT value FROM settings WHERE key = 'fixed_initial_password'), '')`).Scan(&v)
	return strings.TrimSpace(v)
}

// FixedInitialPassword 生效的固定初始密码：开关开 且 已配置了 >=6 位的密码时返回它，否则返回空串。
func FixedInitialPassword(db *sql.DB) string {
	if !UseFixedInitialPassword(db) {
		return ""
	}
	v := fixedInitialPasswordStored(db)
	if utf8.RuneCountInString(v) < FixedInitialPasswordMinLen {
		return ""
	}
	return v
}

// InitialPassword 初始密码统一入口：开关开 + 已设固定密码 → 用固定密码；否则用 fallback 生成
// （自动建号传「姓名派生 12 位」，重置/随机类场合传「随机 12 位数字」）。
// 注意：只对「初始/临时」密码生效，用户自己设定的密码不受影响。
func InitialPassword(db *sql.DB, fallback func() string) string {
	if v := FixedInitialPassword(db); v != "" {
		return v
	}
	if fallback == nil {
		return ""
	}
	return fallback()
}

// ======================== 世系图节点配色 ========================
// 宝塔式 / 纯文字 / 苏式垂吊 / 苏式垂丝 共用（世代分层图自带「女」标记，不读这两项）。
// settings 表只存「主色」（在世底色 #rrggbb，键 tree_male_color / tree_female_color）；
// 已逝色、描边由前端 utils/treePalette.js 按主色自动推导（不另存一套色值）。
const (
	DefaultTreeMaleColor   = "#e8d5b8" // 男（儿子）· 改前宣纸色
	DefaultTreeFemaleColor = "#f6dce2" // 女（女儿）· 改前粉色
)

// isHexColor 判断是否为 #rrggbb 形式（大小写均可）
func isHexColor(s string) bool {
	if len(s) != 7 || s[0] != '#' {
		return false
	}
	for i := 1; i < 7; i++ {
		c := s[i]
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F') {
			return false
		}
	}
	return true
}

// normalizeTreeColor 规范化主色：#rrggbb 小写；空/非法回落默认值
func normalizeTreeColor(v, def string) string {
	s := strings.ToLower(strings.TrimSpace(v))
	if !isHexColor(s) {
		return def
	}
	return s
}

func treeColorSetting(db *sql.DB, key, def string) string {
	var v string
	db.QueryRow(`SELECT COALESCE((SELECT value FROM settings WHERE key = ?), '')`, key).Scan(&v)
	return normalizeTreeColor(v, def)
}

// TreeMaleColor 儿子（男）节点主色（settings.tree_male_color，默认 #e8d5b8）
func TreeMaleColor(db *sql.DB) string {
	return treeColorSetting(db, "tree_male_color", DefaultTreeMaleColor)
}

// TreeFemaleColor 女儿（女）节点主色（settings.tree_female_color，默认 #f6dce2）
func TreeFemaleColor(db *sql.DB) string {
	return treeColorSetting(db, "tree_female_color", DefaultTreeFemaleColor)
}

// GetFamilySurname 获取家族姓氏
func (h *SettingsHandler) GetFamilySurname(c *gin.Context) {
	var surname, familyName, tanghao, junwang, branchDesignation, zuji string
	var shizuName, shizuBio, shiqianzuName, shiqianzuPlace string
	var diejiShowSisters string
	var chuizhuShowDaughters string
	var spouseShowName string
	var motherDefault string
	var dateDisplayMode string
	var xiuci, titleWithXiuci string
	var innerCoverTitle string
	// 牌記（版權頁）四行自定義文案：堂號／修次／紀年／藏板。
	// 空串 = 用前端預設生成邏輯（堂號、修次、歲次干支、X堂藏板）；舊庫沒有這些鍵時也返回空串。
	var coloTanghao, coloXiuci, coloYear, coloCang string
	var totemImage, totemStyle, totemFontSize string
	h.DB.QueryRow(`SELECT value FROM settings WHERE key = 'family_surname'`).Scan(&surname)
	h.DB.QueryRow(`SELECT value FROM settings WHERE key = 'family_name'`).Scan(&familyName)
	h.DB.QueryRow(`SELECT value FROM settings WHERE key = 'tanghao'`).Scan(&tanghao)
	h.DB.QueryRow(`SELECT value FROM settings WHERE key = 'junwang'`).Scan(&junwang)
	h.DB.QueryRow(`SELECT value FROM settings WHERE key = 'branch_designation'`).Scan(&branchDesignation)
	h.DB.QueryRow(`SELECT value FROM settings WHERE key = 'zuji'`).Scan(&zuji)
	h.DB.QueryRow(`SELECT value FROM settings WHERE key = 'shizu_name'`).Scan(&shizuName)
	h.DB.QueryRow(`SELECT value FROM settings WHERE key = 'shizu_bio'`).Scan(&shizuBio)
	h.DB.QueryRow(`SELECT value FROM settings WHERE key = 'shiqianzu_name'`).Scan(&shiqianzuName)
	h.DB.QueryRow(`SELECT value FROM settings WHERE key = 'shiqianzu_place'`).Scan(&shiqianzuPlace)
	// 牒记式本支条目是否显示姐妹/女儿：默认开（值为 '0' 时关闭）
	h.DB.QueryRow(`SELECT COALESCE((SELECT value FROM settings WHERE key = 'dieji_show_sisters'), '1')`).Scan(&diejiShowSisters)
	// 苏氏垂珠体是否显示女儿：默认开（值为 '0' 时关闭）
	h.DB.QueryRow(`SELECT COALESCE((SELECT value FROM settings WHERE key = 'chuizhu_show_daughters'), '1')`).Scan(&chuizhuShowDaughters)
	// 谱书配偶是否显示本人姓名：默认关（值是 '0' 或没有该键 → 仍写「王氏」）
	h.DB.QueryRow(`SELECT COALESCE((SELECT value FROM settings WHERE key = 'spouse_show_name'), '0')`).Scan(&spouseShowName)
	// 子女未填生母时是否按「单配偶自动 / 多配偶归正配」推断分组：默认关（不猜母亲，保持旧外观）
	h.DB.QueryRow(`SELECT COALESCE((SELECT value FROM settings WHERE key = 'mother_default'), '0')`).Scan(&motherDefault)
	// 日期显示口径：三态（auto 按各自记录 / solar 全部公历 / lunar 全部农历），默认 auto
	dateDisplayMode = DateDisplayMode(h.DB)
	// 修次（創修/初修/二修/三修/四修/五修/重修/續修/自定义）：默认「重修」，保持改动前外观
	h.DB.QueryRow(`SELECT COALESCE((SELECT value FROM settings WHERE key = 'xiuci'), '重修')`).Scan(&xiuci)
	// 题名是否含修次（默认关）：勾上后谱名如「李氏創修族譜」
	h.DB.QueryRow(`SELECT COALESCE((SELECT value FROM settings WHERE key = 'title_with_xiuci'), '0')`).Scan(&titleWithXiuci)
	// 内封面（书名页）标题：空串 = 用前端预设（房支名＋支谱／姓氏＋氏家谱），旧库没有该键时也返回空串
	h.DB.QueryRow(`SELECT COALESCE((SELECT value FROM settings WHERE key = 'inner_cover_title'), '')`).Scan(&innerCoverTitle)
	// 牌記四行：空串一律回落前端預設（不存「預設值」，只存用戶真正寫的文案）
	h.DB.QueryRow(`SELECT COALESCE((SELECT value FROM settings WHERE key = 'colophon_tanghao'), '')`).Scan(&coloTanghao)
	h.DB.QueryRow(`SELECT COALESCE((SELECT value FROM settings WHERE key = 'colophon_xiuci'), '')`).Scan(&coloXiuci)
	h.DB.QueryRow(`SELECT COALESCE((SELECT value FROM settings WHERE key = 'colophon_year'), '')`).Scan(&coloYear)
	h.DB.QueryRow(`SELECT COALESCE((SELECT value FROM settings WHERE key = 'colophon_cang'), '')`).Scan(&coloCang)
	h.DB.QueryRow(`SELECT value FROM settings WHERE key = 'totem_image'`).Scan(&totemImage)
	h.DB.QueryRow(`SELECT value FROM settings WHERE key = 'totem_style'`).Scan(&totemStyle)
	h.DB.QueryRow(`SELECT value FROM settings WHERE key = 'totem_font_size'`).Scan(&totemFontSize)
	c.JSON(http.StatusOK, gin.H{
		"family_surname": surname, "family_name": familyName,
		"tanghao": tanghao, "junwang": junwang, "branch_designation": branchDesignation, "zuji": zuji,
		"shizu_name": shizuName, "shizu_bio": shizuBio,
		"shiqianzu_name": shiqianzuName, "shiqianzu_place": shiqianzuPlace,
		"totem_image": totemImage, "totem_style": totemStyle,
		"totem_font_size":        totemFontSize,
		"dieji_show_sisters":     diejiShowSisters != "0",
		"chuizhu_show_daughters": chuizhuShowDaughters != "0",
		"spouse_show_name":       spouseShowName == "1" || spouseShowName == "true",
		"mother_default":         motherDefault == "1" || motherDefault == "true",
		"date_display_mode":      dateDisplayMode,
		// 兼容旧前端/旧脚本：布尔值表示是否「全部按农历」
		"date_display_lunar":    dateDisplayMode == dbpkg.DateDisplayLunar,
		"allow_foreign_surname": AllowForeignSurname(h.DB),
		// 宝塔式方位快捷添加开关（默认关）：开=点选人物后四周出现 上父/左兄妹/右配偶/下子女
		"tree_quick_add": TreeQuickAdd(h.DB),
		// 世系图节点主色（宝塔/纯文字/垂吊/垂丝共用；已逝色/描边由前端按主色自动推导）
		"tree_male_color":   TreeMaleColor(h.DB),
		"tree_female_color": TreeFemaleColor(h.DB),
		// 固定初始密码开关 + 是否已设置（不回显明文，安全优先；改密/清空走 PUT）
		"use_fixed_initial_password": UseFixedInitialPassword(h.DB),
		"fixed_initial_password_set": utf8.RuneCountInString(fixedInitialPasswordStored(h.DB)) >= FixedInitialPasswordMinLen,
		// 复姓表：前端新增/编辑成员时本地判定「疑似复姓」并弹一次提示（与导入预览共用同一份清单）
		"compound_surnames": CompoundSurnames(),
		"xiuci":             xiuci,
		"title_with_xiuci":  titleWithXiuci == "1",
		"inner_cover_title": innerCoverTitle,
		"colophon_tanghao":  coloTanghao,
		"colophon_xiuci":    coloXiuci,
		"colophon_year":     coloYear,
		"colophon_cang":     coloCang,
	})
}

// UpdateFamilySurname 更新家族姓氏
func (h *SettingsHandler) UpdateFamilySurname(c *gin.Context) {
	// 全部字段用指针：区分「未提交该字段」（保持原值）与「提交空串」（显式清空）。
	// 这样部分更新（如谱书封面页只提交 xiuci / title_with_xiuci）不会把堂号/郡望/祖籍等清空。
	var body struct {
		Surname              *string `json:"surname"`
		FamilyName           *string `json:"family_name"`
		Tanghao              *string `json:"tanghao"`
		Junwang              *string `json:"junwang"`
		BranchDesignation    *string `json:"branch_designation"`
		Zuji                 *string `json:"zuji"`
		ShizuName            *string `json:"shizu_name"`
		ShizuBio             *string `json:"shizu_bio"`
		ShiqianzuName        *string `json:"shiqianzu_name"`
		ShiqianzuPlace       *string `json:"shiqianzu_place"`
		TotemImage           *string `json:"totem_image"`
		TotemStyle           *string `json:"totem_style"`
		TotemFontSize        *int    `json:"totem_font_size"`
		DiejiShowSisters     *bool   `json:"dieji_show_sisters"`
		ChuizhuShowDaughters *bool   `json:"chuizhu_show_daughters"`
		SpouseShowName       *bool   `json:"spouse_show_name"`
		MotherDefault        *bool   `json:"mother_default"`
		DateDisplayMode      *string `json:"date_display_mode"`
		DateDisplayLunar     *bool   `json:"date_display_lunar"` // 兼容旧客户端（true→lunar，false→auto）
		AllowForeignSurname  *bool   `json:"allow_foreign_surname"`
		TreeQuickAdd         *bool   `json:"tree_quick_add"` // 宝塔式方位快捷添加（默认关）
		// 世系图节点主色（#rrggbb；不传=保持原值，空串=恢复默认；已逝色/描边由前端推导）
		TreeMaleColor   *string `json:"tree_male_color"`
		TreeFemaleColor *string `json:"tree_female_color"`
		// 固定初始密码：开关 + 固定密码（password 输入；空串=清除；至少 6 位）
		UseFixedInitialPassword *bool   `json:"use_fixed_initial_password"`
		FixedInitialPassword    *string `json:"fixed_initial_password"`
		Xiuci                   string  `json:"xiuci"`
		TitleWithXiuci          *bool   `json:"title_with_xiuci"`
		InnerCoverTitle         *string `json:"inner_cover_title"`
		// 牌記四行自定義文案（指針：未提交 = 保持原值，提交空串 = 清空並回落預設）
		ColophonTanghao *string `json:"colophon_tanghao"`
		ColophonXiuci   *string `json:"colophon_xiuci"`
		ColophonYear    *string `json:"colophon_year"`
		ColophonCang    *string `json:"colophon_cang"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	// 世系图主色先校验再写库（非法值直接 400，避免其它字段被半写入）：
	// 不传该字段 = 保持原值；传空串 = 恢复默认；其余必须为 #rrggbb（统一小写入库）。
	treeColorValue := func(v *string, def, name string) (string, bool) {
		if v == nil {
			return "", true
		}
		s := strings.ToLower(strings.TrimSpace(*v))
		if s == "" {
			return def, true
		}
		if !isHexColor(s) {
			c.JSON(http.StatusBadRequest, gin.H{"error": name + " 需为 #rrggbb 颜色值"})
			return "", false
		}
		return s, true
	}
	treeMaleValue, okMale := treeColorValue(body.TreeMaleColor, DefaultTreeMaleColor, "tree_male_color")
	if !okMale {
		return
	}
	treeFemaleValue, okFemale := treeColorValue(body.TreeFemaleColor, DefaultTreeFemaleColor, "tree_female_color")
	if !okFemale {
		return
	}
	// 仅当该字段被提交时才写入（未提交 → 保持原值，实现字段级部分更新）
	setStr := func(key string, v *string, allowEmpty bool) {
		if v == nil {
			return
		}
		if *v == "" && !allowEmpty {
			return
		}
		h.DB.Exec(`INSERT OR REPLACE INTO settings (key, value) VALUES (?, ?)`, key, *v)
	}
	setStr("family_surname", body.Surname, false) // 空串不覆盖（避免误清姓氏）
	setStr("family_name", body.FamilyName, false)
	setStr("tanghao", body.Tanghao, true) // 允许显式清空
	setStr("junwang", body.Junwang, true)
	setStr("branch_designation", body.BranchDesignation, true)
	setStr("zuji", body.Zuji, true)
	setStr("shizu_name", body.ShizuName, true)
	setStr("shizu_bio", body.ShizuBio, true)
	setStr("shiqianzu_name", body.ShiqianzuName, true)
	setStr("shiqianzu_place", body.ShiqianzuPlace, true)
	setStr("totem_image", body.TotemImage, true)
	setStr("totem_style", body.TotemStyle, true)
	// 内封面标题：允许显式清空（空串 = 前端回落默认标题）
	setStr("inner_cover_title", body.InnerCoverTitle, true)
	// 牌記四行：允许显式清空（空串 = 前端回落默认文案）
	setStr("colophon_tanghao", body.ColophonTanghao, true)
	setStr("colophon_xiuci", body.ColophonXiuci, true)
	setStr("colophon_year", body.ColophonYear, true)
	setStr("colophon_cang", body.ColophonCang, true)
	if body.TotemFontSize != nil && *body.TotemFontSize > 0 {
		h.DB.Exec(`INSERT OR REPLACE INTO settings (key, value) VALUES ('totem_font_size', ?)`, strconv.Itoa(*body.TotemFontSize))
	}
	// 牒记式本支显示姐妹/女儿开关（不传则保持原值）
	if body.DiejiShowSisters != nil {
		v := "1"
		if !*body.DiejiShowSisters {
			v = "0"
		}
		h.DB.Exec(`INSERT OR REPLACE INTO settings (key, value) VALUES ('dieji_show_sisters', ?)`, v)
	}
	// 修次（空串表示不改动，保持原值）
	if body.Xiuci != "" {
		h.DB.Exec(`INSERT OR REPLACE INTO settings (key, value) VALUES ('xiuci', ?)`, body.Xiuci)
	}
	// 题名含修次开关（不传则保持原值）
	if body.TitleWithXiuci != nil {
		v := "0"
		if *body.TitleWithXiuci {
			v = "1"
		}
		h.DB.Exec(`INSERT OR REPLACE INTO settings (key, value) VALUES ('title_with_xiuci', ?)`, v)
	}
	// 苏氏垂珠体显示女儿开关（不传则保持原值）
	if body.ChuizhuShowDaughters != nil {
		v := "1"
		if !*body.ChuizhuShowDaughters {
			v = "0"
		}
		h.DB.Exec(`INSERT OR REPLACE INTO settings (key, value) VALUES ('chuizhu_show_daughters', ?)`, v)
	}
	// 谱书配偶显示本人姓名开关（不传则保持原值）；0/1 存库，与其它开关一致
	if body.SpouseShowName != nil {
		v := "0"
		if *body.SpouseShowName {
			v = "1"
		}
		h.DB.Exec(`INSERT OR REPLACE INTO settings (key, value) VALUES ('spouse_show_name', ?)`, v)
	}
	// 子女未填生母时按正配归组开关（不传则保持原值）；默认关，打开后老库也能按母亲分开连线
	if body.MotherDefault != nil {
		v := "0"
		if *body.MotherDefault {
			v = "1"
		}
		h.DB.Exec(`INSERT OR REPLACE INTO settings (key, value) VALUES ('mother_default', ?)`, v)
	}
	// 日期显示口径三态（不传则保持原值）：只写显示口径设置，不动 members/spouses 的日期值。
	// 旧键 date_display_lunar 同步写成 0/1（lunar=1，其余=0），兼容旧前端/回滚。
	if body.DateDisplayMode != nil {
		mode := dbpkg.NormalizeDateDisplayMode(*body.DateDisplayMode)
		if mode == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "date_display_mode 只能是 auto / solar / lunar"})
			return
		}
		h.DB.Exec(`INSERT OR REPLACE INTO settings (key, value) VALUES ('date_display_mode', ?)`, mode)
		legacy := "0"
		if mode == dbpkg.DateDisplayLunar {
			legacy = "1"
		}
		h.DB.Exec(`INSERT OR REPLACE INTO settings (key, value) VALUES ('date_display_lunar', ?)`, legacy)
	} else if body.DateDisplayLunar != nil {
		// 兼容旧客户端（布尔开关）：开 → lunar，关 → auto
		mode := dbpkg.DateDisplayAuto
		legacy := "0"
		if *body.DateDisplayLunar {
			mode = dbpkg.DateDisplayLunar
			legacy = "1"
		}
		h.DB.Exec(`INSERT OR REPLACE INTO settings (key, value) VALUES ('date_display_mode', ?)`, mode)
		h.DB.Exec(`INSERT OR REPLACE INTO settings (key, value) VALUES ('date_display_lunar', ?)`, legacy)
	}
	// 外姓入谱开关（不传则保持原值）；0/1 存库，与其它开关一致
	if body.AllowForeignSurname != nil {
		v := "0"
		if *body.AllowForeignSurname {
			v = "1"
		}
		h.DB.Exec(`INSERT OR REPLACE INTO settings (key, value) VALUES ('allow_foreign_surname', ?)`, v)
	}
	// 宝塔式方位快捷添加开关（不传则保持原值）；默认关，0/1 存库
	if body.TreeQuickAdd != nil {
		v := "0"
		if *body.TreeQuickAdd {
			v = "1"
		}
		h.DB.Exec(`INSERT OR REPLACE INTO settings (key, value) VALUES ('tree_quick_add', ?)`, v)
	}
	// 世系图节点主色（不传则保持原值；空串已换算为默认值；只存主色，已逝/描边前端推导）
	if body.TreeMaleColor != nil {
		h.DB.Exec(`INSERT OR REPLACE INTO settings (key, value) VALUES ('tree_male_color', ?)`, treeMaleValue)
	}
	if body.TreeFemaleColor != nil {
		h.DB.Exec(`INSERT OR REPLACE INTO settings (key, value) VALUES ('tree_female_color', ?)`, treeFemaleValue)
	}
	// 固定初始密码密码本体：提交了就校验并落库（空串 = 清空，回落随机/姓名派生）；不回显明文
	if body.FixedInitialPassword != nil {
		pw := strings.TrimSpace(*body.FixedInitialPassword)
		if pw == "" {
			h.DB.Exec(`DELETE FROM settings WHERE key = 'fixed_initial_password'`)
		} else if utf8.RuneCountInString(pw) < FixedInitialPasswordMinLen {
			c.JSON(http.StatusBadRequest, gin.H{"error": "固定初始密码至少 6 位"})
			return
		} else if len([]byte(pw)) > 72 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "固定初始密码过长，最多 72 字节（约 24 个中文字符）"})
			return
		} else {
			h.DB.Exec(`INSERT OR REPLACE INTO settings (key, value) VALUES ('fixed_initial_password', ?)`, pw)
		}
	}
	// 固定初始密码开关（不传则保持原值）。开关开但没设密码时不允许（否则等于没开）
	if body.UseFixedInitialPassword != nil {
		if *body.UseFixedInitialPassword && utf8.RuneCountInString(fixedInitialPasswordStored(h.DB)) < FixedInitialPasswordMinLen {
			c.JSON(http.StatusBadRequest, gin.H{"error": "开启「固定初始密码」前请先设置至少 6 位的固定密码"})
			return
		}
		v := "0"
		if *body.UseFixedInitialPassword {
			v = "1"
		}
		h.DB.Exec(`INSERT OR REPLACE INTO settings (key, value) VALUES ('use_fixed_initial_password', ?)`, v)
	}
	deref := func(v *string) string {
		if v == nil {
			return ""
		}
		return *v
	}
	c.JSON(http.StatusOK, gin.H{
		"family_surname": deref(body.Surname), "family_name": deref(body.FamilyName),
		"tanghao": deref(body.Tanghao), "junwang": deref(body.Junwang), "branch_designation": deref(body.BranchDesignation), "zuji": deref(body.Zuji),
		"shizu_name": deref(body.ShizuName), "shizu_bio": deref(body.ShizuBio),
		"shiqianzu_name": deref(body.ShiqianzuName), "shiqianzu_place": deref(body.ShiqianzuPlace),
		"totem_image": deref(body.TotemImage), "totem_style": deref(body.TotemStyle),
		"date_display_mode":          DateDisplayMode(h.DB),
		"date_display_lunar":         DateDisplayMode(h.DB) == dbpkg.DateDisplayLunar,
		"use_fixed_initial_password": UseFixedInitialPassword(h.DB),
		"fixed_initial_password_set": utf8.RuneCountInString(fixedInitialPasswordStored(h.DB)) >= FixedInitialPasswordMinLen,
		"tree_male_color":            TreeMaleColor(h.DB),
		"tree_female_color":          TreeFemaleColor(h.DB),
	})
}

// ======================== 职位别名 ========================

// DefaultRoleNames 内部角色 → 默认显示名称
var DefaultRoleNames = map[string]string{
	RoleMember:      "族员",
	RoleElder:       "理事",
	RoleBranchElder: "房支理事",
	RoleFinance:     "财务管理",
	RoleChief:       "理事长",
	RoleSuperAdmin:  "超级管理员",
}

// LoadRoleAliases 从 settings 加载职位别名（仅返回与默认值不同的映射）
func LoadRoleAliases(db *sql.DB) map[string]string {
	var raw string
	db.QueryRow(`SELECT value FROM settings WHERE key = 'role_aliases'`).Scan(&raw)
	aliases := map[string]string{}
	if raw != "" {
		json.Unmarshal([]byte(raw), &aliases)
	}
	return aliases
}

// DisplayRole 返回角色的显示名称（优先别名）
func DisplayRole(aliases map[string]string, internal string) string {
	if a, ok := aliases[internal]; ok && a != "" {
		return a
	}
	if d, ok := DefaultRoleNames[internal]; ok {
		return d
	}
	return internal
}

// BuildRoleAliasesMap 构建完整显示名映射（别名优先，未设置用默认）
func BuildRoleAliasesMap(aliases map[string]string) map[string]string {
	m := make(map[string]string, len(DefaultRoleNames))
	for k := range DefaultRoleNames {
		if a, ok := aliases[k]; ok && a != "" {
			m[k] = a
		} else {
			m[k] = DefaultRoleNames[k]
		}
	}
	return m
}

// GetRoleAliases 获取职位别名（需登录）
func (h *SettingsHandler) GetRoleAliases(c *gin.Context) {
	aliases := LoadRoleAliases(h.DB)
	c.JSON(http.StatusOK, gin.H{
		"aliases":  BuildRoleAliasesMap(aliases),
		"defaults": DefaultRoleNames,
	})
}

// UpdateRoleAliases 更新职位别名
func (h *SettingsHandler) UpdateRoleAliases(c *gin.Context) {
	var body struct {
		Aliases map[string]string `json:"aliases"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误"})
		return
	}

	// 仅保存与默认值不同的别名
	filtered := map[string]string{}
	for k, v := range body.Aliases {
		if v == "" {
			continue
		}
		if d, ok := DefaultRoleNames[k]; !ok || d != v {
			filtered[k] = v
		}
	}

	raw, _ := json.Marshal(filtered)
	h.DB.Exec(`INSERT OR REPLACE INTO settings (key, value) VALUES ('role_aliases', ?)`, string(raw))
	c.JSON(http.StatusOK, gin.H{
		"message":  "职位别名已更新",
		"aliases":  BuildRoleAliasesMap(filtered),
		"defaults": DefaultRoleNames,
	})
}

// ======================== 隐私与权限矩阵 ========================

// GetPrivacyMatrix 获取隐私与权限矩阵
func (h *SettingsHandler) GetPrivacyMatrix(c *gin.Context) {
	c.JSON(http.StatusOK, PrivacyView(h.DB))
}

// UpdatePrivacyMatrix 保存隐私与权限矩阵
func (h *SettingsHandler) UpdatePrivacyMatrix(c *gin.Context) {
	var body privacyConfig
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误"})
		return
	}
	if err := SavePrivacy(h.DB, body); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "隐私与权限已保存", "view": PrivacyView(h.DB)})
}

// SetDemoMode 设置演示模式（仅超级管理员）
// PUT /api/settings/demo-mode
func (h *SettingsHandler) SetDemoMode(c *gin.Context) {
	var body struct {
		Enabled bool `json:"enabled"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误"})
		return
	}
	v := "0"
	if body.Enabled {
		v = "1"
	}
	h.DB.Exec(`INSERT OR REPLACE INTO settings (key, value) VALUES ('demo_mode', ?)`, v)
	c.JSON(http.StatusOK, gin.H{"message": "演示模式已更新", "demo_mode": body.Enabled})
}

// GetDemoMode 获取演示模式状态
// GET /api/settings/demo-mode
func (h *SettingsHandler) GetDemoMode(c *gin.Context) {
	var v string
	h.DB.QueryRow(`SELECT value FROM settings WHERE key = 'demo_mode'`).Scan(&v)
	enabled := v == "1" || v == "true" || v == "yes"
	c.JSON(http.StatusOK, gin.H{"demo_mode": enabled})
}

// GetBookOrder 读取全书的章节顺序（目录拖动排序用）；空 = 用前端默认顺序
// GET /api/settings/book-order
func (h *SettingsHandler) GetBookOrder(c *gin.Context) {
	var val string
	h.DB.QueryRow(`SELECT value FROM settings WHERE key = 'book_order'`).Scan(&val)
	c.JSON(http.StatusOK, gin.H{"order": val})
}

// UpdateBookOrder 保存全书章节顺序（JSON 数组字符串）
// PUT /api/settings/book-order  {"order":"[\"biography\",\"preface\",...]"}
func (h *SettingsHandler) UpdateBookOrder(c *gin.Context) {
	var body struct {
		Order string `json:"order"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if len(body.Order) > 4096 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "order 过长"})
		return
	}
	h.DB.Exec(`INSERT OR REPLACE INTO settings (key, value) VALUES ('book_order', ?)`, body.Order)
	c.JSON(http.StatusOK, gin.H{"order": body.Order})
}

// GetMenu 读取「左侧菜单」：<WebDir>/menu.json —— 随更新包一起下发，多端共用同一份。
// 菜单改动 = 改仓库里的 frontend/public/menu.json → 发版 → 各端在线更新后自动生效。
// 读不到/格式错 → menu = null，各端用内置默认菜单兜底。
// GET /api/menu
func (h *SettingsHandler) GetMenu(c *gin.Context) {
	if h.WebDir == "" {
		c.JSON(http.StatusOK, gin.H{"menu": nil, "from": "default", "error": "未配置前端目录"})
		return
	}
	p := filepath.Join(h.WebDir, "menu.json")
	raw, err := os.ReadFile(p)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"menu": nil, "from": "default", "error": "更新包内没有 menu.json"})
		return
	}
	var menu any
	if err := json.Unmarshal(raw, &menu); err != nil {
		c.JSON(http.StatusOK, gin.H{"menu": nil, "from": "default", "error": "menu.json 格式错误: " + err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"menu": menu, "from": "package", "path": p})
}
