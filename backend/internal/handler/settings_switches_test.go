package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"familytree/internal/config"
	dbpkg "familytree/internal/db"

	"github.com/gin-gonic/gin"
)

// 垂珠板块/生卒/配偶名稱开关回归（问题2+3）：
//   - 默认值：五服圖/五世一圖/世系圖/行傳/生卒默认开，配偶名稱默认关；
//   - PUT 布尔 true/false 可开可关（世系圖关后能再开启），不传字段保持原值；
//   - PUT 字符串 "1"/"0"/"true"/"false" 同样生效（旧客户端/脚本可能传字符串，
//     以前 *bool 绑定直接 400，开关看起来「开启不了」）；
//   - 库里存了 'false'/'true' 字符串时 GET 按真实含义返回布尔
//     （以前默认开的键用 != "0" 判断，'false' 会被读成开）。
func TestChuizhuSwitchSettings(t *testing.T) {
	cfg := &config.Config{DataDir: t.TempDir(), AdminUser: "admin", AdminPass: "pass"}
	database, err := dbpkg.Init(cfg)
	if err != nil {
		t.Fatalf("初始化测试库失败: %v", err)
	}
	t.Cleanup(func() { _ = database.Close() })

	gin.SetMode(gin.TestMode)
	h := &SettingsHandler{DB: database}
	r := gin.New()
	r.GET("/api/settings/family-surname", h.GetFamilySurname)
	r.PUT("/api/settings/family-surname", h.UpdateFamilySurname)

	put := func(body string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPut, "/api/settings/family-surname", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(w, req)
		return w
	}
	get := func() map[string]interface{} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/settings/family-surname", nil))
		if w.Code != http.StatusOK {
			t.Fatalf("GET 失败: %d %s", w.Code, w.Body.String())
		}
		var out map[string]interface{}
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Fatalf("解析 GET 响应失败: %v", err)
		}
		return out
	}
	wantBool := func(m map[string]interface{}, key string, want bool) {
		t.Helper()
		v, ok := m[key].(bool)
		if !ok || v != want {
			t.Fatalf("GET %s 应为布尔 %v，实际 %T %v", key, want, m[key], m[key])
		}
	}

	// 默认值
	m := get()
	for _, k := range []string{"chuizhu_show_fivefu", "chuizhu_show_chart", "chuizhu_show_wushi", "chuizhu_show_bio", "chuizhu_show_death_year"} {
		wantBool(m, k, true)
	}
	wantBool(m, "spouse_show_name", false)

	// 世系圖：布尔关 → 再布尔开（开启不了的回归）
	if w := put(`{"chuizhu_show_wushi":false}`); w.Code != http.StatusOK {
		t.Fatalf("关闭世系圖失败: %d %s", w.Code, w.Body.String())
	}
	wantBool(get(), "chuizhu_show_wushi", false)
	if w := put(`{"chuizhu_show_wushi":true}`); w.Code != http.StatusOK {
		t.Fatalf("开启世系圖失败: %d %s", w.Code, w.Body.String())
	}
	wantBool(get(), "chuizhu_show_wushi", true)

	// 字符串值同样生效（"0"/"1"/"false"/"true"）
	if w := put(`{"chuizhu_show_wushi":"0","chuizhu_show_death_year":"false","spouse_show_name":"1"}`); w.Code != http.StatusOK {
		t.Fatalf("字符串开关保存失败: %d %s", w.Code, w.Body.String())
	}
	m = get()
	wantBool(m, "chuizhu_show_wushi", false)
	wantBool(m, "chuizhu_show_death_year", false)
	wantBool(m, "spouse_show_name", true)
	if w := put(`{"chuizhu_show_wushi":"true","chuizhu_show_death_year":"1","spouse_show_name":"0"}`); w.Code != http.StatusOK {
		t.Fatalf("字符串开关开启失败: %d %s", w.Code, w.Body.String())
	}
	m = get()
	wantBool(m, "chuizhu_show_wushi", true)
	wantBool(m, "chuizhu_show_death_year", true)
	wantBool(m, "spouse_show_name", false)

	// 只改别的字段 → 开关保持原值，不误关/误开
	if w := put(`{"chuizhu_show_wushi":false,"chuizhu_show_death_year":false}`); w.Code != http.StatusOK {
		t.Fatalf("关闭失败: %d %s", w.Code, w.Body.String())
	}
	if w := put(`{"surname":"张"}`); w.Code != http.StatusOK {
		t.Fatalf("部分更新失败: %d %s", w.Code, w.Body.String())
	}
	m = get()
	wantBool(m, "chuizhu_show_wushi", false)
	wantBool(m, "chuizhu_show_death_year", false)

	// 库里直接存 'false'/'true' 字符串（旧数据/脚本写入）→ GET 按真实含义
	if _, err := database.Exec(`INSERT OR REPLACE INTO settings (key, value) VALUES ('chuizhu_show_wushi', 'false'), ('chuizhu_show_death_year', 'false'), ('spouse_show_name', 'true')`); err != nil {
		t.Fatalf("写旧格式设置失败: %v", err)
	}
	m = get()
	wantBool(m, "chuizhu_show_wushi", false)
	wantBool(m, "chuizhu_show_death_year", false)
	wantBool(m, "spouse_show_name", true)
}
