package handler

import (
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"familytree/internal/config"
	dbpkg "familytree/internal/db"

	"github.com/gin-gonic/gin"
)

func init() { gin.SetMode(gin.TestMode) }

const sponsorGWBody = `{
	"ok": true,
	"updated_at": "2027-01-01T10:00:00+08:00",
	"sponsors": [
		{"name": "张三", "amount": "¥10.00", "date": "2027-01-01"},
		{"name": "   "},
		{"name": "李四", "note": "加油"}
	],
	"thanks": [
		{"name": "alice", "github": "https://github.com/alice", "tag": "PR #1", "works": ["修复 A", " "]},
		{"name": "bob", "github": "javascript:alert(1)"}
	]
}`

// sponsorMock 假更新网关：统计被请求次数，可切换失败/延迟
type sponsorMock struct {
	server *httptest.Server
	hits   atomic.Int64
	fail   atomic.Bool
	delay  time.Duration
	body   string
}

func newSponsorMock(t *testing.T, body string) *sponsorMock {
	t.Helper()
	m := &sponsorMock{body: body}
	m.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		m.hits.Add(1)
		if r.URL.Path != "/api/sponsors" {
			http.NotFound(w, r)
			return
		}
		if m.delay > 0 {
			time.Sleep(m.delay)
		}
		if m.fail.Load() {
			http.Error(w, "gateway down", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, m.body)
	}))
	t.Cleanup(m.server.Close)
	return m
}

func newSponsorsTestDB(t *testing.T) *sql.DB {
	t.Helper()
	cfg := &config.Config{DataDir: t.TempDir(), AdminUser: "admin", AdminPass: "pass"}
	database, err := dbpkg.Init(cfg)
	if err != nil {
		t.Fatalf("初始化测试库失败: %v", err)
	}
	t.Cleanup(func() { _ = database.Close() })
	return database
}

func getSponsorsJSON(t *testing.T, h *SponsorsHandler, target string) SponsorPayload {
	t.Helper()
	r := gin.New()
	r.GET("/api/about/sponsors", h.Get)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, target, nil))
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}
	var out SponsorPayload
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatalf("响应不是 JSON：%v (%s)", err, w.Body.String())
	}
	return out
}

// 网关可达：读取名单、清洗数据、内存缓存生效；?refresh=1 也不能绕过「一天一次」
func TestSponsorsFromGatewayWithCache(t *testing.T) {
	gw := newSponsorMock(t, sponsorGWBody)

	h := &SponsorsHandler{Cfg: &config.Config{UpdateURL: gw.server.URL, UpdateInsecure: true}}

	out := getSponsorsJSON(t, h, "/api/about/sponsors")
	if out.Source != "gateway" || !out.HasSponsors || !out.HasThanks {
		t.Fatalf("source=%s has_sponsors=%v has_thanks=%v", out.Source, out.HasSponsors, out.HasThanks)
	}
	if out.UpdatedAt != "2027-01-01T10:00:00+08:00" {
		t.Fatalf("updated_at = %q", out.UpdatedAt)
	}
	if out.FetchedAt == "" {
		t.Fatal("首次拉取应带 fetched_at")
	}
	if out.Stale {
		t.Fatal("首次拉取不应标记 stale")
	}
	if len(out.Sponsors) != 2 || out.Sponsors[0].Name != "张三" || out.Sponsors[0].Amount != "¥10.00" || out.Sponsors[0].Date != "2027-01-01" {
		t.Fatalf("sponsors = %+v", out.Sponsors)
	}
	if out.Sponsors[1].Name != "李四" || out.Sponsors[1].Note != "加油" {
		t.Fatalf("sponsors[1] = %+v", out.Sponsors[1])
	}
	if len(out.Thanks) != 2 {
		t.Fatalf("thanks = %+v", out.Thanks)
	}
	if out.Thanks[0].Github != "https://github.com/alice" || len(out.Thanks[0].Works) != 1 || out.Thanks[0].Works[0] != "修复 A" {
		t.Fatalf("thanks[0] = %+v", out.Thanks[0])
	}
	if out.Thanks[1].Github != "" {
		t.Fatalf("非 http(s) 链接应被丢弃，实际 %q", out.Thanks[1].Github)
	}

	// 第二次命中缓存，不再请求网关
	getSponsorsJSON(t, h, "/api/about/sponsors")
	if gw.hits.Load() != 1 {
		t.Fatalf("命中缓存后网关请求次数 = %d, want 1", gw.hits.Load())
	}

	// ?refresh=1 不再强制重新拉取：当天只去网关一次
	out2 := getSponsorsJSON(t, h, "/api/about/sponsors?refresh=1")
	if gw.hits.Load() != 1 {
		t.Fatalf("refresh 后网关请求次数 = %d, want 1（当天只拉一次）", gw.hits.Load())
	}
	if out2.Sponsors[0].Name != "张三" || out2.FetchedAt != out.FetchedAt {
		t.Fatalf("refresh 后名单/时间异常：%+v", out2)
	}
}

// 数据库缓存：当天多人/多浏览器/刷新/?refresh=1 都只打一次网关；重启后仍命中；跨天再拉
func TestSponsorsDBDailyCacheAndRestart(t *testing.T) {
	gw := newSponsorMock(t, sponsorGWBody)
	database := newSponsorsTestDB(t)

	current := time.Date(2027, 1, 1, 9, 30, 0, 0, time.Local)
	nowFn := func() time.Time { return current }
	h := &SponsorsHandler{DB: database, Cfg: &config.Config{UpdateURL: gw.server.URL, UpdateInsecure: true}, now: nowFn}

	out := getSponsorsJSON(t, h, "/api/about/sponsors")
	if out.Source != "gateway" || len(out.Sponsors) != 2 || out.Sponsors[0].Name != "张三" {
		t.Fatalf("首次返回异常：%+v", out)
	}
	if gw.hits.Load() != 1 {
		t.Fatalf("首次网关请求次数 = %d, want 1", gw.hits.Load())
	}
	if out.FetchedAt == "" || out.Stale {
		t.Fatalf("首次应带 fetched_at 且非 stale：%+v", out)
	}

	// 同一天再访问（含 ?refresh=1）都不再打网关
	getSponsorsJSON(t, h, "/api/about/sponsors")
	outRefresh := getSponsorsJSON(t, h, "/api/about/sponsors?refresh=1")
	if gw.hits.Load() != 1 {
		t.Fatalf("同一天再访问后网关请求次数 = %d, want 1", gw.hits.Load())
	}
	if outRefresh.FetchedAt != out.FetchedAt {
		t.Fatalf("同日缓存 fetched_at 变了：%q -> %q", out.FetchedAt, outRefresh.FetchedAt)
	}

	// 校验确实写进 settings 表（payload + 时间 + 日期）
	var payloadRaw, fetchedAtRaw, attemptDay string
	if err := database.QueryRow(`SELECT value FROM settings WHERE key = ?`, sponsorCachePayloadKey).Scan(&payloadRaw); err != nil {
		t.Fatalf("库里没有 payload：%v", err)
	}
	if !strings.Contains(payloadRaw, "张三") {
		t.Fatalf("payload 内容异常：%s", payloadRaw)
	}
	if err := database.QueryRow(`SELECT value FROM settings WHERE key = ?`, sponsorCacheFetchedAtKey).Scan(&fetchedAtRaw); err != nil {
		t.Fatalf("库里没有 fetched_at：%v", err)
	}
	if err := database.QueryRow(`SELECT value FROM settings WHERE key = ?`, sponsorCacheAttemptDayKey).Scan(&attemptDay); err != nil {
		t.Fatalf("库里没有 attempt_day：%v", err)
	}
	if attemptDay != "2027-01-01" {
		t.Fatalf("attempt_day = %q, want 2027-01-01", attemptDay)
	}

	// 模拟重启：同一数据库新建 handler，当天仍不重复打网关
	h2 := &SponsorsHandler{DB: database, Cfg: &config.Config{UpdateURL: gw.server.URL, UpdateInsecure: true}, now: nowFn}
	outRestart := getSponsorsJSON(t, h2, "/api/about/sponsors")
	if gw.hits.Load() != 1 {
		t.Fatalf("重启后当天又请求网关：%d 次, want 1", gw.hits.Load())
	}
	if outRestart.Source != "gateway" || len(outRestart.Sponsors) != 2 || outRestart.FetchedAt != out.FetchedAt {
		t.Fatalf("重启后缓存返回异常：%+v", outRestart)
	}

	// 跨天（服务端本地日期到 2027-01-02）→ 再拉一次并更新缓存
	current = time.Date(2027, 1, 2, 0, 0, 5, 0, time.Local)
	outNext := getSponsorsJSON(t, h2, "/api/about/sponsors")
	if gw.hits.Load() != 2 {
		t.Fatalf("跨天网关请求次数 = %d, want 2", gw.hits.Load())
	}
	if outNext.Source != "gateway" || outNext.FetchedAt == out.FetchedAt || outNext.Stale {
		t.Fatalf("跨天应重新拉取并更新 fetched_at：old=%q new=%+v", out.FetchedAt, outNext)
	}
}

// 并发 10 个请求只打一次网关（单飞）：全部返回同一份成功名单
func TestSponsorsDBConcurrentSingleFlight(t *testing.T) {
	gw := newSponsorMock(t, sponsorGWBody)
	gw.delay = 150 * time.Millisecond
	database := newSponsorsTestDB(t)
	h := &SponsorsHandler{
		DB:  database,
		Cfg: &config.Config{UpdateURL: gw.server.URL, UpdateInsecure: true},
		now: func() time.Time { return time.Date(2027, 1, 1, 12, 0, 0, 0, time.Local) },
	}

	r := gin.New()
	r.GET("/api/about/sponsors", h.Get)

	var wg sync.WaitGroup
	errs := make(chan string, 10)
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			w := httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/about/sponsors", nil))
			if w.Code != http.StatusOK {
				errs <- "status != 200"
				return
			}
			var out SponsorPayload
			if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
				errs <- "bad json: " + err.Error()
				return
			}
			if out.Source != "gateway" || len(out.Sponsors) != 2 || out.Sponsors[0].Name != "张三" {
				errs <- "unexpected payload"
			}
		}()
	}
	wg.Wait()
	close(errs)
	for msg := range errs {
		t.Errorf("并发请求失败：%s", msg)
	}
	if got := gw.hits.Load(); got != 1 {
		t.Fatalf("10 个并发请求后网关请求次数 = %d, want 1", got)
	}
}

// 网关失败 + 无缓存 → source=none，且当天不重复打网关；
// 有旧成功名单 → 返回旧名单 + stale=true；次日成功后恢复
func TestSponsorsDBFailureStaleAndNoCache(t *testing.T) {
	gw := newSponsorMock(t, sponsorGWBody)
	gw.fail.Store(true)
	database := newSponsorsTestDB(t)

	current := time.Date(2027, 1, 1, 8, 0, 0, 0, time.Local)
	nowFn := func() time.Time { return current }
	h := &SponsorsHandler{DB: database, Cfg: &config.Config{UpdateURL: gw.server.URL, UpdateInsecure: true}, now: nowFn}

	// 无缓存 + 网关失败 → none（前端用内置静态），当天再请求也不重复打网关
	out := getSponsorsJSON(t, h, "/api/about/sponsors")
	if out.Source != "none" || out.HasSponsors || out.HasThanks || len(out.Sponsors) != 0 || len(out.Thanks) != 0 {
		t.Fatalf("无缓存失败应返回 none+空名单：%+v", out)
	}
	if out.Reason == "" {
		t.Fatal("none 应带原因说明")
	}
	if gw.hits.Load() != 1 {
		t.Fatalf("首次失败网关请求次数 = %d, want 1", gw.hits.Load())
	}
	outAgain := getSponsorsJSON(t, h, "/api/about/sponsors")
	if gw.hits.Load() != 1 {
		t.Fatalf("当天失败后再请求又打网关：%d 次, want 1", gw.hits.Load())
	}
	if outAgain.Source != "none" {
		t.Fatalf("当天已尝试失败应继续返回 none：%s", outAgain.Source)
	}

	// 第二天网关恢复 → 成功写库
	gw.fail.Store(false)
	current = time.Date(2027, 1, 2, 8, 0, 0, 0, time.Local)
	outOK := getSponsorsJSON(t, h, "/api/about/sponsors")
	if gw.hits.Load() != 2 || outOK.Source != "gateway" || outOK.Stale || len(outOK.Sponsors) != 2 {
		t.Fatalf("次日恢复异常：hits=%d out=%+v", gw.hits.Load(), outOK)
	}
	goodFetchedAt := outOK.FetchedAt

	// 第三天网关又挂了 → 返回库里最近一次成功名单 + stale=true + 原 fetched_at
	gw.fail.Store(true)
	current = time.Date(2027, 1, 3, 8, 0, 0, 0, time.Local)
	outStale := getSponsorsJSON(t, h, "/api/about/sponsors")
	if gw.hits.Load() != 3 {
		t.Fatalf("跨天后失败网关请求次数 = %d, want 3", gw.hits.Load())
	}
	if outStale.Source != "gateway" || !outStale.Stale || len(outStale.Sponsors) != 2 || outStale.Sponsors[0].Name != "张三" {
		t.Fatalf("失败时应返回旧名单+stale：%+v", outStale)
	}
	if outStale.FetchedAt != goodFetchedAt {
		t.Fatalf("stale 的 fetched_at = %q, want %q", outStale.FetchedAt, goodFetchedAt)
	}
	// 当天再请求：仍返回旧名单，不再打网关
	outStale2 := getSponsorsJSON(t, h, "/api/about/sponsors")
	if gw.hits.Load() != 3 {
		t.Fatalf("失败当天再次请求又打网关：%d 次, want 3", gw.hits.Load())
	}
	if !outStale2.Stale || outStale2.Source != "gateway" {
		t.Fatalf("失败当天再次请求应继续返回 stale：%+v", outStale2)
	}
}

// 老库/升级兼容：只有 payload + fetched_at、没有 attempt_day 时按成功当天算已尝试，当天不重复拉
func TestSponsorsDBLegacyCacheWithoutAttemptDay(t *testing.T) {
	gw := newSponsorMock(t, sponsorGWBody)
	database := newSponsorsTestDB(t)
	now := time.Date(2027, 1, 1, 15, 0, 0, 0, time.Local)
	payload := `{"ok":true,"source":"gateway","sponsors":[{"name":"旧库名单"}],"thanks":[],"has_sponsors":true,"has_thanks":true}`
	if _, err := database.Exec(`INSERT OR REPLACE INTO settings (key, value) VALUES (?, ?)`, sponsorCachePayloadKey, payload); err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec(`INSERT OR REPLACE INTO settings (key, value) VALUES (?, ?)`, sponsorCacheFetchedAtKey, now.Format(time.RFC3339)); err != nil {
		t.Fatal(err)
	}
	h := &SponsorsHandler{DB: database, Cfg: &config.Config{UpdateURL: gw.server.URL, UpdateInsecure: true}, now: func() time.Time { return now }}
	out := getSponsorsJSON(t, h, "/api/about/sponsors")
	if gw.hits.Load() != 0 {
		t.Fatalf("有当天成功时间的老缓存不应再打网关，实际 %d 次", gw.hits.Load())
	}
	if out.Source != "gateway" || out.Stale || len(out.Sponsors) != 1 || out.Sponsors[0].Name != "旧库名单" {
		t.Fatalf("老缓存返回异常：%+v", out)
	}
	if out.FetchedAt == "" {
		t.Fatal("老缓存也应带 fetched_at")
	}
}

// 网关接口返回旧版缺失字段 / 非名单 JSON → none（前端保留内置名单）
func TestSponsorsGatewayBadPayload(t *testing.T) {
	gw := newSponsorMock(t, `{"ok": true}`)
	h := &SponsorsHandler{Cfg: &config.Config{UpdateURL: gw.server.URL, UpdateInsecure: true}}
	out := getSponsorsJSON(t, h, "/api/about/sponsors")
	if out.Source != "none" || out.HasSponsors || out.HasThanks {
		t.Fatalf("source=%s has=%v/%v", out.Source, out.HasSponsors, out.HasThanks)
	}
	if len(out.Sponsors) != 0 || len(out.Thanks) != 0 {
		t.Fatalf("none 应返回空名单：%+v / %+v", out.Sponsors, out.Thanks)
	}
	if out.Reason == "" {
		t.Fatal("none 应带原因说明")
	}
}

// 网关不可达 / 返回 404 → none
func TestSponsorsGatewayUnreachable(t *testing.T) {
	gw := newSponsorMock(t, sponsorGWBody)
	gw.fail.Store(true)
	h := &SponsorsHandler{Cfg: &config.Config{UpdateURL: gw.server.URL, UpdateInsecure: true}}
	out := getSponsorsJSON(t, h, "/api/about/sponsors")
	if out.Source != "none" {
		t.Fatalf("网关 500 时应返回 none，实际 %s", out.Source)
	}

	// 连接被拒绝（网关没起来）
	dead := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	deadURL := dead.URL
	dead.Close()
	h2 := &SponsorsHandler{Cfg: &config.Config{UpdateURL: deadURL, UpdateInsecure: true}}
	out2 := getSponsorsJSON(t, h2, "/api/about/sponsors")
	if out2.Source != "none" {
		t.Fatalf("网关不可达时应返回 none，实际 %s", out2.Source)
	}
	if !strings.Contains(out2.Reason, "失败") {
		t.Fatalf("none 原因 = %q", out2.Reason)
	}
}

// 未配置更新网关 → none（不发起网络请求）
func TestSponsorsNoSource(t *testing.T) {
	h := &SponsorsHandler{Cfg: &config.Config{}}
	out := getSponsorsJSON(t, h, "/api/about/sponsors")
	if out.Source != "none" || out.OK != true {
		t.Fatalf("source=%s ok=%v", out.Source, out.OK)
	}
	if !strings.Contains(out.Reason, "未配置") {
		t.Fatalf("reason = %q", out.Reason)
	}
}

func TestSponsorURLFromManifest(t *testing.T) {
	cases := map[string]string{
		"https://example.com:4440/latest.json":       "https://example.com:4440/api/sponsors",
		"https://example.com:4440/sub/latest.json":   "https://example.com:4440/sub/api/sponsors",
		"https://example.com:4440/latest.json?x=1#f": "https://example.com:4440/api/sponsors",
		"https://example.com:4440":                   "https://example.com:4440/api/sponsors",
		"http://127.0.0.1:18080/latest.json":         "http://127.0.0.1:18080/api/sponsors",
		"":                                           "",
		"not a url":                                  "",
	}
	for in, want := range cases {
		if got := sponsorURLFromManifest(in); got != want {
			t.Errorf("sponsorURLFromManifest(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSponsorURLOverride(t *testing.T) {
	// FAMILY_TREE_SPONSORS_URL 是完整 URL，优先于按更新源推导
	h := &SponsorsHandler{Cfg: &config.Config{
		UpdateURL:  "https://unused.example.com/latest.json",
		SponsorURL: "https://sponsor.example.com/custom",
	}}
	urls := h.sponsorURLs()
	if len(urls) != 2 || urls[0] != "https://sponsor.example.com/custom" || urls[1] != "https://unused.example.com/api/sponsors" {
		t.Fatalf("sponsorURLs = %v", urls)
	}
}
