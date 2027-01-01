package handler

import (
	"context"
	"crypto/tls"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"familytree/internal/config"

	"github.com/gin-gonic/gin"
)

// 「关于我们 → 赞助名单 / 感谢名单」：名单由更新网关管理后台维护，客户端从网关读取。
// 为什么由后端代理而不是前端直连网关：
//  1. 族谱多为内网/离线部署，浏览器直连公网网关会被 CORS / 证书 / 内网策略拦；
//  2. 复用服务端配置的更新源（FAMILY_TREE_UPDATE_URL / 数据库里的 update_sources）与
//     FAMILY_TREE_UPDATE_INSECURE（自签名证书），不必在前端再配一遍；
//  3. 名单缓存落服务器数据库（settings 表），同一个系统下多人/多浏览器共享：
//     按服务器本地日期「一天只去网关拉一次」，网关不可达时最多等一个短超时，页面其余部分不受影响。
//
// 网关不可达 / 返回异常时：返回库里最近一次成功的名单（stale=true）；库里也没有时返回
// source="none" + 空名单，前端 AboutView 保留内置静态名单（离线也能正常显示），不会白屏。

// SponsorItem 赞助人（与网关 /api/sponsors 字段对齐）
type SponsorItem struct {
	Name   string `json:"name"`
	Amount string `json:"amount,omitempty"`
	Date   string `json:"date,omitempty"`
	Note   string `json:"note,omitempty"`
}

// ThanksItem 感谢名单条目（与网关 /api/sponsors 字段对齐）
type ThanksItem struct {
	Name   string   `json:"name"`
	Github string   `json:"github,omitempty"`
	Tag    string   `json:"tag,omitempty"`
	Works  []string `json:"works,omitempty"`
}

// SponsorPayload /api/about/sponsors 的响应体
type SponsorPayload struct {
	OK          bool          `json:"ok"`
	Source      string        `json:"source"` // gateway（来自更新网关）| none（库里也没有可用名单，前端用内置静态）
	Sponsors    []SponsorItem `json:"sponsors"`
	Thanks      []ThanksItem  `json:"thanks"`
	UpdatedAt   string        `json:"updated_at,omitempty"`
	HasSponsors bool          `json:"has_sponsors"`         // 网关响应里带了赞助名单（前端据此决定是否覆盖内置名单）
	HasThanks   bool          `json:"has_thanks"`           // 网关响应里带了感谢名单
	Reason      string        `json:"reason,omitempty"`     // 本次没有可用名单时的原因（便于排查，不含敏感信息）
	Stale       bool          `json:"stale,omitempty"`      // 本次跨天拉取失败，返回的是库里最近一次成功名单
	FetchedAt   string        `json:"fetched_at,omitempty"` // 这份名单最近一次成功从网关拉取的时间（服务端本地时区 RFC3339）
}

// 名单缓存落 settings 表（无需改表结构，老库直接可用；重启后仍有效）：
//
//	about_sponsors_payload      最近一次成功从网关拉到的名单 JSON（SponsorPayload，source=gateway）
//	about_sponsors_fetched_at   最近一次成功拉取的时间（服务端本地时区 RFC3339）
//	about_sponsors_attempt_day  最近一次尝试拉取的本地日期 YYYY-MM-DD（成功/失败都记，保证一天只打一次网关）
//
// 为什么用 settings 表而不是新表：缓存只有一份全局数据（不分用户/家族），
// settings 已是 key/value 表，写入用 INSERT OR REPLACE，老库无需迁移、幂等。
const (
	sponsorCachePayloadKey    = "about_sponsors_payload"
	sponsorCacheFetchedAtKey  = "about_sponsors_fetched_at"
	sponsorCacheAttemptDayKey = "about_sponsors_attempt_day"
)

// SponsorsHandler 赞助/感谢名单读取（服务端代理更新网关）
type SponsorsHandler struct {
	DB  *sql.DB
	Cfg *config.Config

	// fetchMu 单飞：跨天/无缓存时只让一个请求去网关拉，其余请求等它写完库后直接读库
	fetchMu sync.Mutex

	// 内存兜底：DB 为 nil（单测 / 数据库异常）时按进程内缓存工作；正常部署以 settings 表为准
	mu            sync.Mutex
	memPayload    *SponsorPayload
	memFetchedAt  time.Time
	memHasFetched bool
	memAttemptDay string

	// 测试可注入当前时间；nil 用 time.Now
	now func() time.Time
}

const (
	sponsorFetchBudget = 3 * time.Second // 网关不可达时最多等这么久（所有更新源合计）
	sponsorBodyLimit   = 1 << 20         // 网关响应体上限 1MB
	maxSponsorItems    = 500
	maxThanksItems     = 500
	maxSponsorNameLen  = 120
	maxSponsorMetaLen  = 200
	maxThanksTagLen    = 120
	maxThanksWorks     = 50
	maxWorkLen         = 500
)

// Get GET /api/about/sponsors（公开接口，只暴露名单本身）
//
// 一天只打一次网关（按数据库里的日期，服务端本地时区）：
//   - 库里当天已经尝试过（成功 → 有当天名单；失败 → 只有 attempt_day）→ 直接返回库里的，
//     连 ?refresh=1 也不再访问网关（多人 / 多浏览器 / 反复刷新都一样）；
//   - 库里没有或已跨天 → 单飞（fetchMu）只放一个请求去网关，成功写库并返回；
//   - 拉取失败 → 库里最近一次成功的名单照常返回（stale=true），库里也没有才返回 source=none。
func (h *SponsorsHandler) Get(c *gin.Context) {
	now := h.nowTime().In(time.Local)
	today := sponsorDay(now)

	if out, ok := h.cachedToday(today); ok {
		writeSponsorJSON(c, out)
		return
	}

	h.fetchMu.Lock()
	defer h.fetchMu.Unlock()

	// 等锁期间已有请求拉完并写库（成功或失败）→ 直接读库，避免并发重复打网关
	if out, ok := h.cachedToday(today); ok {
		writeSponsorJSON(c, out)
		return
	}

	out := h.fetch(c.Request.Context())
	if out.Source == "gateway" {
		out.Stale = false
		out.FetchedAt = now.Format(time.RFC3339)
		h.saveSuccess(out, now, today)
		writeSponsorJSON(c, out)
		return
	}

	// 失败也记当天：当天不再反复访问网关；有旧成功名单就返回它（stale=true），没有才 none
	h.saveAttemptDay(today)
	if stale, ok := h.lastSuccess(); ok {
		stale.Stale = true
		if stale.Reason == "" {
			stale.Reason = out.Reason
		}
		writeSponsorJSON(c, stale)
		return
	}
	out.Source = "none"
	out.OK = true
	writeSponsorJSON(c, out)
}

func writeSponsorJSON(c *gin.Context, out SponsorPayload) {
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, out)
}

// sponsorDay 服务端本地时区的日期串（YYYY-MM-DD）；24 点按服务器本地时区翻篇
func sponsorDay(t time.Time) string {
	return t.In(time.Local).Format("2006-01-02")
}

func (h *SponsorsHandler) nowTime() time.Time {
	if h.now != nil {
		return h.now()
	}
	return time.Now()
}

// sponsorCache 从 settings 表（或内存兜底）读出的缓存快照
type sponsorCache struct {
	payload      *SponsorPayload // 最近一次成功名单；nil = 库里没有
	fetchedAt    time.Time       // 该名单的成功拉取时间
	hasFetchedAt bool
	attemptDay   string // 最近一次尝试拉取的本地日期（成功/失败都算）
}

// cachedToday 当天已经尝试过则返回可直接响应的结果（true）：
//   - 当天成功拉过 → 当天的名单，stale=false；
//   - 当天尝试失败、库里还有更早的成功名单 → 旧名单 + stale=true；
//   - 当天尝试失败且库里什么都没有 → source=none。
func (h *SponsorsHandler) cachedToday(today string) (SponsorPayload, bool) {
	c := h.loadCache()
	successDay := ""
	if c.hasFetchedAt {
		successDay = sponsorDay(c.fetchedAt)
	}
	if c.attemptDay != today && successDay != today {
		return SponsorPayload{}, false
	}
	if c.payload != nil {
		out := *c.payload
		out.OK = true
		out.Source = "gateway"
		out.Reason = ""
		out.Stale = successDay != today
		if c.hasFetchedAt {
			out.FetchedAt = c.fetchedAt.In(time.Local).Format(time.RFC3339)
		}
		if out.Stale {
			out.Reason = "今日已尝试读取更新网关名单但失败，使用最近一次成功名单"
		}
		return out, true
	}
	return noneSponsorPayload("今日已尝试读取更新网关名单但失败（当天不再请求网关）"), true
}

// lastSuccess 库里最近一次成功的名单（不要求当天），用于跨天拉取失败时的 stale 回退
func (h *SponsorsHandler) lastSuccess() (SponsorPayload, bool) {
	c := h.loadCache()
	if c.payload == nil {
		return SponsorPayload{}, false
	}
	out := *c.payload
	out.OK = true
	out.Source = "gateway"
	out.Stale = true
	out.Reason = ""
	if c.hasFetchedAt {
		out.FetchedAt = c.fetchedAt.In(time.Local).Format(time.RFC3339)
	}
	return out, true
}

func (h *SponsorsHandler) loadCache() sponsorCache {
	if h.DB != nil {
		if c, ok := h.loadCacheDB(); ok {
			return c
		}
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	c := sponsorCache{attemptDay: h.memAttemptDay}
	if h.memPayload != nil {
		cp := *h.memPayload
		c.payload = &cp
	}
	if h.memHasFetched {
		c.fetchedAt = h.memFetchedAt
		c.hasFetchedAt = true
	}
	if c.attemptDay == "" && c.hasFetchedAt {
		c.attemptDay = sponsorDay(c.fetchedAt)
	}
	return c
}

// loadCacheDB 读 settings 表里的三个缓存键；查询失败返回 ok=false（调用方退回内存兜底）
func (h *SponsorsHandler) loadCacheDB() (sponsorCache, bool) {
	rows, err := h.DB.Query(
		`SELECT key, value FROM settings WHERE key IN (?, ?, ?)`,
		sponsorCachePayloadKey, sponsorCacheFetchedAtKey, sponsorCacheAttemptDayKey)
	if err != nil {
		return sponsorCache{}, false
	}
	defer rows.Close()
	vals := map[string]string{}
	for rows.Next() {
		var k string
		var v sql.NullString
		if err := rows.Scan(&k, &v); err != nil {
			return sponsorCache{}, false
		}
		if v.Valid {
			vals[k] = v.String
		}
	}
	if err := rows.Err(); err != nil {
		return sponsorCache{}, false
	}
	c := sponsorCache{attemptDay: strings.TrimSpace(vals[sponsorCacheAttemptDayKey])}
	if p := parseStoredSponsorPayload(vals[sponsorCachePayloadKey]); p != nil {
		c.payload = p
	}
	if t, ok := parseSponsorTime(vals[sponsorCacheFetchedAtKey]); ok {
		c.fetchedAt = t
		c.hasFetchedAt = true
	}
	// 老数据/升级兼容：只有成功时间、没有 attempt_day 时按成功当天算「已尝试」
	if c.attemptDay == "" && c.hasFetchedAt {
		c.attemptDay = sponsorDay(c.fetchedAt)
	}
	return c, true
}

// parseStoredSponsorPayload 解析库里的名单 JSON；空/损坏/没有可显示名单时返回 nil
func parseStoredSponsorPayload(raw string) *SponsorPayload {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	var p SponsorPayload
	if err := json.Unmarshal([]byte(raw), &p); err != nil {
		return nil
	}
	if !p.HasSponsors && !p.HasThanks && len(p.Sponsors) == 0 && len(p.Thanks) == 0 {
		return nil
	}
	p.OK = true
	p.Source = "gateway"
	p.Reason = ""
	p.Stale = false
	p.FetchedAt = ""
	if p.Sponsors == nil {
		p.Sponsors = []SponsorItem{}
	}
	if p.Thanks == nil {
		p.Thanks = []ThanksItem{}
	}
	return &p
}

func parseSponsorTime(s string) (time.Time, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, false
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02 15:04:05"} {
		if t, err := time.ParseInLocation(layout, s, time.Local); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

// saveSuccess 成功拉取后写库（payload + fetched_at + attempt_day 同一事务）+ 更新内存兜底
func (h *SponsorsHandler) saveSuccess(out SponsorPayload, fetchedAt time.Time, day string) {
	stored := out
	stored.OK = true
	stored.Source = "gateway"
	stored.Stale = false
	stored.FetchedAt = ""
	stored.Reason = ""
	if stored.Sponsors == nil {
		stored.Sponsors = []SponsorItem{}
	}
	if stored.Thanks == nil {
		stored.Thanks = []ThanksItem{}
	}
	raw, err := json.Marshal(stored)
	if err != nil {
		log.Printf("[about/sponsors] 序列化名单失败：%v", err)
		return
	}
	fetchedStr := fetchedAt.In(time.Local).Format(time.RFC3339)
	if h.DB != nil {
		if err := h.saveSuccessDB(string(raw), fetchedStr, day); err != nil {
			log.Printf("[about/sponsors] 写入数据库缓存失败：%v", err)
		}
	}
	h.mu.Lock()
	cp := stored
	h.memPayload = &cp
	h.memFetchedAt = fetchedAt
	h.memHasFetched = true
	h.memAttemptDay = day
	h.mu.Unlock()
}

func (h *SponsorsHandler) saveSuccessDB(raw, fetchedStr, day string) error {
	tx, err := h.DB.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for _, kv := range [][2]string{
		{sponsorCachePayloadKey, raw},
		{sponsorCacheFetchedAtKey, fetchedStr},
		{sponsorCacheAttemptDayKey, day},
	} {
		if _, err := tx.Exec(`INSERT OR REPLACE INTO settings (key, value) VALUES (?, ?)`, kv[0], kv[1]); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (h *SponsorsHandler) saveAttemptDay(day string) {
	if h.DB != nil {
		if _, err := h.DB.Exec(`INSERT OR REPLACE INTO settings (key, value) VALUES (?, ?)`, sponsorCacheAttemptDayKey, day); err != nil {
			log.Printf("[about/sponsors] 记录拉取日期失败：%v", err)
		}
	}
	h.mu.Lock()
	h.memAttemptDay = day
	h.mu.Unlock()
}

// httpClient 构建访问更新网关的 HTTP 客户端（自签名证书场景跟随 FAMILY_TREE_UPDATE_INSECURE）
func (h *SponsorsHandler) httpClient() *http.Client {
	tr := &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: h.Cfg.UpdateInsecure}} // #nosec G402 -- 由 FAMILY_TREE_UPDATE_INSECURE 显式开启
	return &http.Client{Timeout: sponsorFetchBudget, Transport: tr}
}

// sponsorURLs 候选名单接口地址：优先 FAMILY_TREE_SPONSORS_URL（完整 URL），
// 否则按更新源（数据库可配置源 + 内置 FAMILY_TREE_UPDATE_URL）推导 <源根>/api/sponsors
func (h *SponsorsHandler) sponsorURLs() []string {
	var urls []string
	if h.Cfg != nil && strings.TrimSpace(h.Cfg.SponsorURL) != "" {
		urls = append(urls, strings.TrimSpace(h.Cfg.SponsorURL))
	}
	if h.Cfg != nil {
		if h.DB != nil {
			uh := &UpdateHandler{DB: h.DB, Cfg: h.Cfg}
			for _, src := range uh.getUpdateSources() {
				if u := sponsorURLFromManifest(src); u != "" {
					urls = append(urls, u)
				}
			}
		} else if u := sponsorURLFromManifest(h.Cfg.UpdateURL); u != "" {
			urls = append(urls, u)
		}
	}
	return dedupeStrings(urls)
}

// sponsorURLFromManifest 把更新清单地址（.../latest.json）转成同源的名单接口地址（.../api/sponsors）
func sponsorURLFromManifest(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme == "" || u.Host == "" {
		return ""
	}
	p := strings.TrimRight(u.Path, "/")
	if strings.HasSuffix(p, "/latest.json") {
		p = strings.TrimSuffix(p, "/latest.json")
	} else if strings.HasSuffix(p, "latest.json") {
		p = strings.TrimSuffix(p, "latest.json")
	}
	u.Path = strings.TrimRight(p, "/") + "/api/sponsors"
	u.RawQuery = ""
	u.Fragment = ""
	return u.String()
}

func dedupeStrings(in []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(in))
	for _, s := range in {
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	return out
}

// fetch 依次尝试各候选源，任一个成功即返回；全部失败返回 source=none（无可用名单）
func (h *SponsorsHandler) fetch(ctx context.Context) SponsorPayload {
	urls := h.sponsorURLs()
	if len(urls) == 0 {
		return noneSponsorPayload("未配置更新网关地址（FAMILY_TREE_UPDATE_URL 为空）")
	}
	ctx, cancel := context.WithTimeout(ctx, sponsorFetchBudget)
	defer cancel()
	client := h.httpClient()
	lastErr := ""
	for _, u := range urls {
		p, err := fetchSponsorsFrom(ctx, client, u)
		if err == nil {
			return p
		}
		lastErr = err.Error()
	}
	return noneSponsorPayload("读取更新网关名单失败：" + lastErr)
}

// noneSponsorPayload 库里没有可用名单（且本次也没拉到）：前端用内置静态名单
func noneSponsorPayload(reason string) SponsorPayload {
	return SponsorPayload{
		OK:       true, // 接口本身正常返回，只是没有来自网关的名单
		Source:   "none",
		Sponsors: []SponsorItem{},
		Thanks:   []ThanksItem{},
		Reason:   reason,
	}
}

func fetchSponsorsFrom(ctx context.Context, client *http.Client, rawURL string) (SponsorPayload, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return SponsorPayload{}, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return SponsorPayload{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return SponsorPayload{}, fmt.Errorf("%s 返回 HTTP %d", rawURL, resp.StatusCode)
	}
	// 用指针区分「字段缺失」与「空名单」：字段都不存在说明这不是名单接口（如反代返回了登录页/别的 JSON）
	var raw struct {
		Sponsors  *[]SponsorItem `json:"sponsors"`
		Thanks    *[]ThanksItem  `json:"thanks"`
		UpdatedAt string         `json:"updated_at"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, sponsorBodyLimit)).Decode(&raw); err != nil {
		return SponsorPayload{}, fmt.Errorf("解析 %s 返回内容失败：%w", rawURL, err)
	}
	if raw.Sponsors == nil && raw.Thanks == nil {
		return SponsorPayload{}, fmt.Errorf("%s 返回内容不是赞助名单（缺少 sponsors/thanks 字段）", rawURL)
	}
	out := SponsorPayload{
		OK:          true,
		Source:      "gateway",
		Sponsors:    []SponsorItem{},
		Thanks:      []ThanksItem{},
		UpdatedAt:   clipListText(raw.UpdatedAt, 40),
		HasSponsors: raw.Sponsors != nil,
		HasThanks:   raw.Thanks != nil,
	}
	if raw.Sponsors != nil {
		out.Sponsors = sanitizeSponsors(*raw.Sponsors)
	}
	if raw.Thanks != nil {
		out.Thanks = sanitizeThanks(*raw.Thanks)
	}
	return out, nil
}

// sanitizeSponsors 清洗网关返回的赞助人（空名丢弃、长度截断、条数上限）
func sanitizeSponsors(in []SponsorItem) []SponsorItem {
	out := make([]SponsorItem, 0, len(in))
	for _, s := range in {
		name := clipListText(s.Name, maxSponsorNameLen)
		if name == "" {
			continue
		}
		out = append(out, SponsorItem{
			Name:   name,
			Amount: clipListText(s.Amount, 60),
			Date:   clipListText(s.Date, 40),
			Note:   clipListText(s.Note, maxSponsorMetaLen),
		})
		if len(out) >= maxSponsorItems {
			break
		}
	}
	return out
}

// sanitizeThanks 清洗网关返回的感谢名单（github 只保留 http/https 链接，防 javascript: 等）
func sanitizeThanks(in []ThanksItem) []ThanksItem {
	out := make([]ThanksItem, 0, len(in))
	for _, t := range in {
		name := clipListText(t.Name, maxSponsorNameLen)
		if name == "" {
			continue
		}
		item := ThanksItem{
			Name:   name,
			Github: safeHTTPURL(t.Github),
			Tag:    clipListText(t.Tag, maxThanksTagLen),
		}
		for _, w := range t.Works {
			w = clipListText(w, maxWorkLen)
			if w == "" {
				continue
			}
			item.Works = append(item.Works, w)
			if len(item.Works) >= maxThanksWorks {
				break
			}
		}
		out = append(out, item)
		if len(out) >= maxThanksItems {
			break
		}
	}
	return out
}

func clipListText(s string, max int) string {
	s = strings.TrimSpace(s)
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	return string([]rune(s)[:max])
}

// safeHTTPURL 只允许 http(s) 绝对地址，其余（javascript:/data:/相对路径）一律丢弃
func safeHTTPURL(s string) string {
	s = strings.TrimSpace(s)
	if s == "" || len(s) > 500 {
		return ""
	}
	u, err := url.Parse(s)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return ""
	}
	return s
}
