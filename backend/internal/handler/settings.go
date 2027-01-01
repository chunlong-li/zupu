package handler

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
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

// ======================== 外网访问地址（采集链接前缀）========================

// PublicBaseURLKey 设置键：外网访问地址（settings.public_base_url）。
//
//	空 = 跟随「当前访问地址」（浏览器 location.origin；没有浏览器时用请求的 scheme+Host）；
//	非空 = 如 https://zupu.example.com:8443（可带端口、可带路径前缀，如 https://example.com/zupu）。
//
// 用途：管理员常从局域网 IP（如 http://192.168.1.5:8080）访问后台，生成的采集链接在别人手机微信里打不开；
// 填了这个外网地址后，采集链接一律用它做前缀。
// 注意：服务端在本机，无法知道自己被映射成的公网域名/端口——这个值只能人工填（或从反代头里识别到公网域名时提示）。
const PublicBaseURLKey = "public_base_url"

// publicBaseURLMaxLen 外网访问地址长度上限（防误贴一大段文本）
const publicBaseURLMaxLen = 200

// NormalizePublicBaseURL 校验并规范化「外网访问地址」：
//   - 空串 = 合法（表示「跟随当前访问地址」，用于清空设置）
//   - 必须以 http:// 或 https:// 开头（scheme 统一小写入库）
//   - 必须有主机名；主机名统一小写（域名不区分大小写），端口可选（1~65535）
//   - 可带路径前缀，结尾多余的斜杠一律去掉（空/"/" → 无路径）
//   - 不接受空格、用户名密码、? 查询串、# 片段（会拼出坏链接）
func NormalizePublicBaseURL(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", nil
	}
	if len(s) > publicBaseURLMaxLen {
		return "", fmt.Errorf("外网访问地址过长（最多 %d 个字符）", publicBaseURLMaxLen)
	}
	if strings.ContainsAny(s, " \t\r\n") {
		return "", errors.New("外网访问地址不能包含空格（如 https://zupu.example.com:8443）")
	}
	lower := strings.ToLower(s)
	if !strings.HasPrefix(lower, "http://") && !strings.HasPrefix(lower, "https://") {
		return "", errors.New("外网访问地址必须以 http:// 或 https:// 开头（如 https://zupu.example.com:8443）")
	}
	u, err := url.Parse(s)
	if err != nil {
		return "", errors.New("外网访问地址格式不正确（如 https://zupu.example.com:8443）")
	}
	if u.Host == "" || u.Hostname() == "" {
		return "", errors.New("外网访问地址缺少主机名（如 https://zupu.example.com:8443）")
	}
	if u.User != nil {
		return "", errors.New("外网访问地址不要包含用户名/密码")
	}
	if u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return "", errors.New("外网访问地址不要带 ? 查询串或 # 片段")
	}
	// 尾随冒号（http://x: ）留空端口 → 视为非法
	if strings.HasSuffix(u.Host, ":") {
		return "", errors.New("外网访问地址的端口格式不正确（如 https://zupu.example.com:8443）")
	}
	if port := u.Port(); port != "" {
		n, err := strconv.Atoi(port)
		if err != nil || n < 1 || n > 65535 {
			return "", errors.New("外网访问地址的端口需为 1~65535 的数字")
		}
	}
	scheme := strings.ToLower(u.Scheme)
	host := strings.ToLower(u.Host)
	// 路径前缀：保留大小写与转义，去掉结尾多余的斜杠（"/zupu/" → "/zupu"，"/" → ""）
	path := strings.TrimRight(u.EscapedPath(), "/")
	out := scheme + "://" + host + path
	if _, err := url.Parse(out); err != nil {
		return "", errors.New("外网访问地址格式不正确（如 https://zupu.example.com:8443）")
	}
	return out, nil
}

// PublicBaseURL 读取生效的「外网访问地址」（settings.public_base_url）。
// 空串 = 未设置（采集链接回退到当前访问地址）。库里若有历史非法值，按未设置处理，避免拼出坏链接。
func PublicBaseURL(db *sql.DB) string {
	var v string
	db.QueryRow(`SELECT COALESCE((SELECT value FROM settings WHERE key = ?), '')`, PublicBaseURLKey).Scan(&v)
	norm, err := NormalizePublicBaseURL(v)
	if err != nil {
		return ""
	}
	return norm
}

// firstHeaderToken 取请求头里逗号分隔列表的第一个值（多级反代时最左边 = 客户端访问的原始值）
func firstHeaderToken(v string) string {
	if i := strings.IndexByte(v, ','); i >= 0 {
		v = v[:i]
	}
	return strings.TrimSpace(v)
}

// requestBaseURL 用当前请求推导「访问基地址」（等同浏览器 location.origin 的来源）：
// 优先反向代理带的 X-Forwarded-Proto / X-Forwarded-Host，否则用请求自身 scheme + Host。
// 只用于展示与自动识别，不落库。
func requestBaseURL(r *http.Request) string {
	scheme := "http"
	if r != nil && r.TLS != nil {
		scheme = "https"
	}
	host := ""
	if r != nil {
		host = strings.TrimSpace(r.Host)
		if p := strings.ToLower(firstHeaderToken(r.Header.Get("X-Forwarded-Proto"))); p == "http" || p == "https" {
			scheme = p
		}
		if h := firstHeaderToken(r.Header.Get("X-Forwarded-Host")); h != "" {
			host = h
		}
	}
	if host == "" {
		return ""
	}
	norm, err := NormalizePublicBaseURL(scheme + "://" + host)
	if err != nil {
		return ""
	}
	return norm
}

// hostIsPrivate 判断 Host（可带端口）是否为内网/本机地址：
// 内网 IP（IPv4 私有 / IPv6 ULA / 回环 / 链路本地 / 100.64.0.0/10 CGNAT）与 localhost / *.local /
// 不带点的内网短名都算「非公网」——这种地址不能当外网地址自动填。
func hostIsPrivate(hostport string) (bool, string) {
	h := strings.TrimSpace(hostport)
	if h == "" {
		return true, ""
	}
	if hostStr, _, err := net.SplitHostPort(h); err == nil {
		h = hostStr
	} else {
		// 没有端口；IPv6 裸地址（如 [::1] 或 ::1）
		h = strings.Trim(h, "[]")
	}
	h = strings.TrimSuffix(strings.ToLower(h), ".")
	if h == "" {
		return true, h
	}
	if ip := net.ParseIP(h); ip != nil {
		if ip.IsLoopback() || ip.IsPrivate() || ip.IsUnspecified() ||
			ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsMulticast() {
			return true, h
		}
		// 100.64.0.0/10（运营商级 NAT / 内网穿透服务常用）同样不是公网地址
		if ip4 := ip.To4(); ip4 != nil && ip4[0] == 100 && ip4[1] >= 64 && ip4[1] <= 127 {
			return true, h
		}
		return false, h
	}
	// 主机名：localhost / *.localhost / *.local / 不带点的内网短名都不算公网域名
	if h == "localhost" || strings.HasSuffix(h, ".localhost") ||
		strings.HasSuffix(h, ".local") || !strings.Contains(h, ".") {
		return true, h
	}
	return false, h
}

// GetPublicBaseURL 读取「外网访问地址」设置。
// GET /api/settings/public-base-url
func (h *SettingsHandler) GetPublicBaseURL(c *gin.Context) {
	pub := PublicBaseURL(h.DB)
	reqBase := requestBaseURL(c.Request)
	eff := pub
	source := "setting"
	if eff == "" {
		eff = reqBase
		source = "request"
	}
	c.JSON(http.StatusOK, gin.H{
		"public_base_url":    pub,
		"request_base_url":   reqBase,
		"effective_base_url": eff,
		"source":             source,
	})
}

// UpdatePublicBaseURL 保存/清空「外网访问地址」。
// PUT /api/settings/public-base-url  body: {"public_base_url":"https://zupu.example.com:8443"}
// 空串 = 清空（采集链接回退跟随当前访问地址）；非法值 400 且不落库。
func (h *SettingsHandler) UpdatePublicBaseURL(c *gin.Context) {
	var body struct {
		PublicBaseURL *string `json:"public_base_url"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误"})
		return
	}
	if body.PublicBaseURL == nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "缺少 public_base_url 字段"})
		return
	}
	norm, err := NormalizePublicBaseURL(*body.PublicBaseURL)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if norm == "" {
		// 清空：删除该键（读取端默认空 = 跟随当前访问地址）
		if _, err := h.DB.Exec(`DELETE FROM settings WHERE key = ?`, PublicBaseURLKey); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "保存失败：" + err.Error()})
			return
		}
	} else if _, err := h.DB.Exec(`INSERT OR REPLACE INTO settings (key, value) VALUES (?, ?)`, PublicBaseURLKey, norm); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "保存失败：" + err.Error()})
		return
	}
	reqBase := requestBaseURL(c.Request)
	eff := norm
	source := "setting"
	if eff == "" {
		eff = reqBase
		source = "request"
	}
	c.JSON(http.StatusOK, gin.H{
		"public_base_url":    norm,
		"request_base_url":   reqBase,
		"effective_base_url": eff,
		"source":             source,
	})
}

// DetectPublicBaseURL 尝试自动识别「外网访问地址」。
// GET /api/settings/public-base-url/detect
//
// 服务端运行在本机，无法知道自己被映射成什么公网域名/端口；最多只能读本次请求的
// Host / X-Forwarded-Host（走反向代理时由代理带上来）。
// 规则：只有请求头里的主机是**公网域名**（非内网 IP / 非 localhost / 非内网短名）才给出候选值；
// 内网 IP 一律不自动填（绝不把内网地址当外网地址），改为提示用户手动填写，并说明服务端看不到映射。
func (h *SettingsHandler) DetectPublicBaseURL(c *gin.Context) {
	r := c.Request
	proto := "http"
	protoFrom := "请求协议"
	if r.TLS != nil {
		proto = "https"
	}
	if p := strings.ToLower(firstHeaderToken(r.Header.Get("X-Forwarded-Proto"))); p == "http" || p == "https" {
		proto = p
		protoFrom = "X-Forwarded-Proto"
	}
	hostRaw := strings.TrimSpace(r.Host)
	hostFrom := "Host"
	if fh := firstHeaderToken(r.Header.Get("X-Forwarded-Host")); fh != "" {
		hostRaw = fh
		hostFrom = "X-Forwarded-Host"
	}
	priv, host := hostIsPrivate(hostRaw)
	out := gin.H{
		"detected_base_url": "",
		"host":              hostRaw,
		"from":              hostFrom,
		"proto_from":        protoFrom,
		"is_private":        priv,
		"reason":            "",
	}
	if hostRaw == "" {
		out["reason"] = "没有读到访问地址，请手动填写公网地址（如 https://zupu.example.com:8443）"
		c.JSON(http.StatusOK, out)
		return
	}
	norm, err := NormalizePublicBaseURL(proto + "://" + hostRaw)
	if err != nil || norm == "" {
		out["reason"] = "当前访问地址无法识别，请手动填写公网地址（如 https://zupu.example.com:8443）"
		c.JSON(http.StatusOK, out)
		return
	}
	if priv {
		out["reason"] = "当前访问地址是局域网/本机地址（" + host + "），服务端在本机无法得知它被映射成什么公网域名/端口，" +
			"不会把内网地址当外网地址；请手动填写公网地址（如 https://zupu.example.com:8443，可带端口）"
		c.JSON(http.StatusOK, out)
		return
	}
	out["detected_base_url"] = norm
	out["reason"] = "已从请求头 " + hostFrom + " 识别到公网域名（" + protoFrom + "：" + proto + "），请确认无误后点「保存」"
	c.JSON(http.StatusOK, out)
}

// GetVersion 获取版本号
func (h *SettingsHandler) GetVersion(c *gin.Context) {
	var val string
	h.DB.QueryRow(`SELECT value FROM settings WHERE key = 'version'`).Scan(&val)
	if val == "" {
		val = "1.4.9"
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

// parseStoredSwitch 解析 settings 里存的开关字符串：'1'/'true' 为开、'0'/'false'
// 为关，其余（空串/没存过）用默认值。GET 回前端一律布尔，不让旧数据里的
// 'false' 被 != "0" 误读成开（垂珠世系圖/生卒开关问题2+3）。
func parseStoredSwitch(v string, defaultOn bool) bool {
	switch strings.TrimSpace(v) {
	case "1", "true":
		return true
	case "0", "false":
		return false
	}
	return defaultOn
}

// flexBool 开关字段的宽容布尔：PUT 既认 JSON 布尔 true/false，也认字符串
// "1"/"0"/"true"/"false" 与数字 1/0（旧客户端/脚本传字符串时以前直接 400，
// 开关看起来开启不了）。存库仍统一写 '1'/'0'。
type flexBool bool

func (b *flexBool) UnmarshalJSON(data []byte) error {
	s := strings.TrimSpace(string(data))
	switch s {
	case "true", "1", `"1"`, `"true"`:
		*b = true
	case "false", "0", `"0"`, `"false"`:
		*b = false
	default:
		return errors.New("开关值需为布尔或 \"1\"/\"0\"，实际 " + s)
	}
	return nil
}

// RuzhuiHangFatherInLaw 入赘挂岳父显示开关，默认开。只影响显示（复用作者 decorateRuzhuiHang）。
func RuzhuiHangFatherInLaw(db *sql.DB) bool {
	return settingDefaultOn(db, "ruzhui_hang_father_in_law")
}

// AdoptionDualHang 过继双挂显示开关，默认开。
// 开=本人挂承嗣父、生父下另挂「出继」副本（兼祧每位嗣父下都挂）；关=只挂承嗣父一边。只影响显示。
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
	var bookHuigong string
	var chuizhuShowDeathYear string
	var chuizhuShowFivefu string
	var chuizhuShowChart string
	var chuizhuShowWushi string
	var chuizhuShowBio string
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
	// 谱书已故者姓名是否写「公諱/諱」：默认开（老库没有该键 → 开；关掉恢复旧外观）
	h.DB.QueryRow(`SELECT COALESCE((SELECT value FROM settings WHERE key = 'book_huigong'), '1')`).Scan(&bookHuigong)
	// 苏氏垂珠体生卒开关（键沿用 chuizhu_show_death_year）：默认开，关时生年卒年都不显示
	h.DB.QueryRow(`SELECT COALESCE((SELECT value FROM settings WHERE key = 'chuizhu_show_death_year'), '1')`).Scan(&chuizhuShowDeathYear)
	// 苏氏垂珠体板块开关「五服圖」：默认开，关时不生成该板块、目录页码重算
	h.DB.QueryRow(`SELECT COALESCE((SELECT value FROM settings WHERE key = 'chuizhu_show_fivefu'), '1')`).Scan(&chuizhuShowFivefu)
	// 苏氏垂珠体板块开关「五世一圖」：默认开，关时不生成该板块、目录页码重算
	h.DB.QueryRow(`SELECT COALESCE((SELECT value FROM settings WHERE key = 'chuizhu_show_chart'), '1')`).Scan(&chuizhuShowChart)
	// 苏氏垂珠体板块开关「世系圖」：默认开，关时不生成该板块、目录页码重算
	h.DB.QueryRow(`SELECT COALESCE((SELECT value FROM settings WHERE key = 'chuizhu_show_wushi'), '1')`).Scan(&chuizhuShowWushi)
	// 苏氏垂珠体板块开关「行傳」：默认开，关时不生成该板块、目录页码重算
	h.DB.QueryRow(`SELECT COALESCE((SELECT value FROM settings WHERE key = 'chuizhu_show_bio'), (SELECT value FROM settings WHERE key = 'chuizhu_show_xingzhuan'), '1')`).Scan(&chuizhuShowBio)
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
		"totem_font_size":         totemFontSize,
		"dieji_show_sisters":      parseStoredSwitch(diejiShowSisters, true),
		"chuizhu_show_daughters":  parseStoredSwitch(chuizhuShowDaughters, true),
		"spouse_show_name":        parseStoredSwitch(spouseShowName, false),
		"book_huigong":            parseStoredSwitch(bookHuigong, true),
		"chuizhu_show_death_year": parseStoredSwitch(chuizhuShowDeathYear, true),
		"chuizhu_show_fivefu":     parseStoredSwitch(chuizhuShowFivefu, true),
		"chuizhu_show_chart":      parseStoredSwitch(chuizhuShowChart, true),
		"chuizhu_show_wushi":      parseStoredSwitch(chuizhuShowWushi, true),
		"chuizhu_show_bio":        parseStoredSwitch(chuizhuShowBio, true),
		"mother_default":          parseStoredSwitch(motherDefault, false),
		"date_display_mode":       dateDisplayMode,
		// 兼容旧前端/旧脚本：布尔值表示是否「全部按农历」
		"date_display_lunar":        dateDisplayMode == dbpkg.DateDisplayLunar,
		"allow_foreign_surname":     AllowForeignSurname(h.DB),
		"ruzhui_hang_father_in_law": RuzhuiHangFatherInLaw(h.DB),
		"adoption_dual_hang":        AdoptionDualHang(h.DB),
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
		"title_with_xiuci":  parseStoredSwitch(titleWithXiuci, false),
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
		Surname               *string   `json:"surname"`
		FamilyName            *string   `json:"family_name"`
		Tanghao               *string   `json:"tanghao"`
		Junwang               *string   `json:"junwang"`
		BranchDesignation     *string   `json:"branch_designation"`
		Zuji                  *string   `json:"zuji"`
		ShizuName             *string   `json:"shizu_name"`
		ShizuBio              *string   `json:"shizu_bio"`
		ShiqianzuName         *string   `json:"shiqianzu_name"`
		ShiqianzuPlace        *string   `json:"shiqianzu_place"`
		TotemImage            *string   `json:"totem_image"`
		TotemStyle            *string   `json:"totem_style"`
		TotemFontSize         *int      `json:"totem_font_size"`
		DiejiShowSisters      *bool     `json:"dieji_show_sisters"`
		ChuizhuShowDaughters  *bool     `json:"chuizhu_show_daughters"`
		SpouseShowName        *flexBool `json:"spouse_show_name"`
		BookHuigong           *flexBool `json:"book_huigong"` // 谱书已故者写「公諱/諱」（默认开）
		ChuizhuShowDeathYear  *flexBool `json:"chuizhu_show_death_year"`
		ChuizhuShowFivefu     *flexBool `json:"chuizhu_show_fivefu"` // 垂珠板块开关「五服圖」（默认开）
		ChuizhuShowChart      *flexBool `json:"chuizhu_show_chart"`  // 垂珠板块开关「五世一圖」（默认开）
		ChuizhuShowWushi      *flexBool `json:"chuizhu_show_wushi"`  // 垂珠板块开关「世系圖」（默认开）
		ChuizhuShowBio        *flexBool `json:"chuizhu_show_bio"`    // 垂珠板块开关「行傳」（默认开）
		MotherDefault         *bool     `json:"mother_default"`
		DateDisplayMode       *string   `json:"date_display_mode"`
		DateDisplayLunar      *bool     `json:"date_display_lunar"` // 兼容旧客户端（true→lunar，false→auto）
		AllowForeignSurname   *bool     `json:"allow_foreign_surname"`
		RuzhuiHangFatherInLaw *bool     `json:"ruzhui_hang_father_in_law"`
		AdoptionDualHang      *bool     `json:"adoption_dual_hang"`
		TreeQuickAdd          *bool     `json:"tree_quick_add"` // 宝塔式方位快捷添加（默认关）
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
		if bool(*body.SpouseShowName) {
			v = "1"
		}
		h.DB.Exec(`INSERT OR REPLACE INTO settings (key, value) VALUES ('spouse_show_name', ?)`, v)
	}
	// 谱书已故者写「公諱/諱」开关（不传则保持原值）；默认开：老库/新库缺键时返回 true
	if body.BookHuigong != nil {
		v := "0"
		if bool(*body.BookHuigong) {
			v = "1"
		}
		h.DB.Exec(`INSERT OR REPLACE INTO settings (key, value) VALUES ('book_huigong', ?)`, v)
	}
	// 苏氏垂珠体生卒开关（键沿用 chuizhu_show_death_year，不传则保持原值）；默认开，关时垂珠图/行传生年卒年都不显示
	if body.ChuizhuShowDeathYear != nil {
		v := "1"
		if !bool(*body.ChuizhuShowDeathYear) {
			v = "0"
		}
		h.DB.Exec(`INSERT OR REPLACE INTO settings (key, value) VALUES ('chuizhu_show_death_year', ?)`, v)
	}
	// 垂珠板块开关「五服圖」（不传则保持原值）；默认开，关时不生成该板块
	if body.ChuizhuShowFivefu != nil {
		v := "1"
		if !bool(*body.ChuizhuShowFivefu) {
			v = "0"
		}
		h.DB.Exec(`INSERT OR REPLACE INTO settings (key, value) VALUES ('chuizhu_show_fivefu', ?)`, v)
	}
	// 垂珠板块开关「五世一圖」（不传则保持原值）；默认开，关时不生成该板块
	if body.ChuizhuShowChart != nil {
		v := "1"
		if !bool(*body.ChuizhuShowChart) {
			v = "0"
		}
		h.DB.Exec(`INSERT OR REPLACE INTO settings (key, value) VALUES ('chuizhu_show_chart', ?)`, v)
	}
	// 垂珠板块开关「世系圖」（不传则保持原值）；默认开，关时不生成该板块
	if body.ChuizhuShowWushi != nil {
		v := "1"
		if !bool(*body.ChuizhuShowWushi) {
			v = "0"
		}
		h.DB.Exec(`INSERT OR REPLACE INTO settings (key, value) VALUES ('chuizhu_show_wushi', ?)`, v)
	}
	// 垂珠板块开关「行傳」（不传则保持原值）；默认开，关时不生成该板块
	if body.ChuizhuShowBio != nil {
		v := "1"
		if !bool(*body.ChuizhuShowBio) {
			v = "0"
		}
		h.DB.Exec(`INSERT OR REPLACE INTO settings (key, value) VALUES ('chuizhu_show_bio', ?)`, v)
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
	// 入赘挂岳父 / 过继双挂显示开关（不传则保持原值，默认开）
	for _, sw := range []struct {
		key string
		val *bool
	}{
		{"ruzhui_hang_father_in_law", body.RuzhuiHangFatherInLaw},
		{"adoption_dual_hang", body.AdoptionDualHang},
	} {
		if sw.val != nil {
			v := "0"
			if *sw.val {
				v = "1"
			}
			h.DB.Exec(`INSERT OR REPLACE INTO settings (key, value) VALUES (?, ?)`, sw.key, v)
		}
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

// ======================== 垂珠体「目录显示」：隐藏章节 ========================
// 存 settings.suzhu_hidden_units，当前格式为 JSON 字符串数组（如 ["bio","wushi"]）；
// 同时兼容逗号分隔串（手工改库/旧格式）——读取时两种都认。
// 未知 unit key 原样保留（前端忽略），章节改名/增删不会把已存的设置搞坏。

const (
	suzhuHiddenUnitKeyMax   = 64
	suzhuHiddenUnitsMax     = 200
	suzhuHiddenUnitsBodyMax = 4096
)

// parseSuzhuHiddenUnits 解析已存储的值：JSON 字符串数组 → 逗号串（含双重编码的 JSON 串）。
// 空项/超长项/重复项丢弃，保持首次出现的顺序；未知 key 不在这里过滤。
func parseSuzhuHiddenUnits(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return []string{}
	}
	var items []string
	var arr []interface{}
	var quoted string
	if err := json.Unmarshal([]byte(raw), &items); err == nil {
		// JSON 字符串数组
	} else if err := json.Unmarshal([]byte(raw), &quoted); err == nil {
		return parseSuzhuHiddenUnits(quoted)
	} else if err := json.Unmarshal([]byte(raw), &arr); err == nil {
		for _, v := range arr {
			if s, ok := v.(string); ok {
				items = append(items, s)
			}
		}
	} else {
		items = strings.Split(raw, ",")
	}
	return normalizeSuzhuHiddenUnits(items)
}

// normalizeSuzhuHiddenUnits 归一化一组 unit key（去空白/引号、去空、去重、截断，保持顺序）。
func normalizeSuzhuHiddenUnits(items []string) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, it := range items {
		it = strings.TrimSpace(strings.Trim(strings.TrimSpace(it), "\"'"))
		if it == "" || len(it) > suzhuHiddenUnitKeyMax || seen[it] {
			continue
		}
		seen[it] = true
		out = append(out, it)
		if len(out) >= suzhuHiddenUnitsMax {
			break
		}
	}
	return out
}

// GetSuzhuHiddenUnits 读取垂珠体要隐藏的章节（空数组 = 全部显示，老库默认）
// GET /api/settings/suzhu-hidden-units
func (h *SettingsHandler) GetSuzhuHiddenUnits(c *gin.Context) {
	var raw string
	h.DB.QueryRow(`SELECT COALESCE((SELECT value FROM settings WHERE key = 'suzhu_hidden_units'), '')`).Scan(&raw)
	c.JSON(http.StatusOK, gin.H{"units": parseSuzhuHiddenUnits(raw)})
}

// UpdateSuzhuHiddenUnits 保存垂珠体要隐藏的章节（JSON 数组；也接受字符串包裹的数组或逗号串）
// PUT /api/settings/suzhu-hidden-units  {"units":["bio","wushi"]}
func (h *SettingsHandler) UpdateSuzhuHiddenUnits(c *gin.Context) {
	var body struct {
		Units json.RawMessage `json:"units"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if len(body.Units) > suzhuHiddenUnitsBodyMax {
		c.JSON(http.StatusBadRequest, gin.H{"error": "units 过长"})
		return
	}
	raw := strings.TrimSpace(string(body.Units))
	var items []string
	switch {
	case raw == "" || raw == "null":
		items = []string{}
	case strings.HasPrefix(raw, "["):
		// 严格校验：必须是字符串数组（GET 那边可以宽容忽略脏项，写入不该悄悄丢数据）
		var arr []interface{}
		if err := json.Unmarshal(body.Units, &arr); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "units 需为字符串数组"})
			return
		}
		for _, v := range arr {
			s, ok := v.(string)
			if !ok {
				c.JSON(http.StatusBadRequest, gin.H{"error": "units 需为字符串数组"})
				return
			}
			items = append(items, s)
		}
	case strings.HasPrefix(raw, "\""):
		var s string
		if err := json.Unmarshal(body.Units, &s); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "units 需为字符串数组"})
			return
		}
		h.saveSuzhuHiddenUnits(c, parseSuzhuHiddenUnits(s))
		return
	default:
		// 逗号串（如 bio,wushi）——兼容手工调用
		if strings.ContainsAny(raw, "{}[]") {
			c.JSON(http.StatusBadRequest, gin.H{"error": "units 需为字符串数组"})
			return
		}
		items = parseSuzhuHiddenUnits(raw)
	}
	h.saveSuzhuHiddenUnits(c, normalizeSuzhuHiddenUnits(items))
}

func mustMarshalStrings(items []string) string {
	b, _ := json.Marshal(items)
	return string(b)
}

func (h *SettingsHandler) saveSuzhuHiddenUnits(c *gin.Context, units []string) {
	raw := mustMarshalStrings(units)
	if _, err := h.DB.Exec(`INSERT OR REPLACE INTO settings (key, value) VALUES ('suzhu_hidden_units', ?)`, raw); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"units": units})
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
