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

// 垂珠體「目錄顯示」隱藏章節設定（settings.suzhu_hidden_units）回歸測試：
// 未設置 → 空陣列（全部顯示）；PUT 數組/逗號串都可；去重去空白；未知 key 原樣保留；
// 髒值讀取容錯；非法提交 400 且不覆蓋原值。
func TestSuzhuHiddenUnitsSettings(t *testing.T) {
	cfg := &config.Config{DataDir: t.TempDir(), AdminUser: "admin", AdminPass: "pass"}
	database, err := dbpkg.Init(cfg)
	if err != nil {
		t.Fatalf("初始化测试库失败: %v", err)
	}
	t.Cleanup(func() { _ = database.Close() })

	gin.SetMode(gin.TestMode)
	h := &SettingsHandler{DB: database}
	r := gin.New()
	r.GET("/api/settings/suzhu-hidden-units", h.GetSuzhuHiddenUnits)
	r.PUT("/api/settings/suzhu-hidden-units", h.UpdateSuzhuHiddenUnits)

	put := func(body string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPut, "/api/settings/suzhu-hidden-units", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(w, req)
		return w
	}
	get := func() []string {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/settings/suzhu-hidden-units", nil))
		if w.Code != http.StatusOK {
			t.Fatalf("GET 失败: %d %s", w.Code, w.Body.String())
		}
		var out struct {
			Units []string `json:"units"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Fatalf("解析 GET 响应失败: %v", err)
		}
		return out.Units
	}

	// 1) 未设置过（老库）→ 空数组 = 全部显示
	if got := get(); len(got) != 0 {
		t.Fatalf("未设置时 units = %v, want []", got)
	}

	// 2) 保存 JSON 数组；重复/空白/引号项归一化，未知 key 保留
	if w := put(`{"units":[" bio ","wushi","bio","unknown-x","","  "]}  `); w.Code != http.StatusOK {
		t.Fatalf("保存失败: %d %s", w.Code, w.Body.String())
	}
	if got := get(); len(got) != 3 || got[0] != "bio" || got[1] != "wushi" || got[2] != "unknown-x" {
		t.Fatalf("归一化后 units = %v, want [bio wushi unknown-x]", got)
	}

	// 3) 兼容字符串包裹数组 / 逗号串
	if w := put(`{"units":"[\"bio\",\"four\"]"}`); w.Code != http.StatusOK {
		t.Fatalf("字符串数组保存失败: %d %s", w.Code, w.Body.String())
	}
	if got := get(); len(got) != 2 || got[0] != "bio" || got[1] != "four" {
		t.Fatalf("字符串数组解析 = %v, want [bio four]", got)
	}
	if w := put(`{"units":"bio, wushi ,bio"}`); w.Code != http.StatusOK {
		t.Fatalf("逗号串保存失败: %d %s", w.Code, w.Body.String())
	}
	if got := get(); len(got) != 2 || got[0] != "bio" || got[1] != "wushi" {
		t.Fatalf("逗号串解析 = %v, want [bio wushi]", got)
	}

	// 4) 清空 = 恢复全部显示
	if w := put(`{"units":[]}`); w.Code != http.StatusOK {
		t.Fatalf("清空失败: %d %s", w.Code, w.Body.String())
	}
	if got := get(); len(got) != 0 {
		t.Fatalf("清空后 units = %v, want []", got)
	}

	// 5) 非法提交 400，且不覆盖已存值
	if w := put(`{"units":["bio",123]}`); w.Code != http.StatusBadRequest {
		t.Fatalf("非字符串数组应 400，实际 %d %s", w.Code, w.Body.String())
	}
	if w := put(`{"units":{"a":1}}`); w.Code != http.StatusBadRequest {
		t.Fatalf("对象应 400，实际 %d %s", w.Code, w.Body.String())
	}

	// 6) 读已存值容错：直接写逗号串 / 带非字符串项的 JSON 数组
	if _, err := database.Exec(`INSERT OR REPLACE INTO settings (key, value) VALUES ('suzhu_hidden_units', ?)`, `bio, wushi,`); err != nil {
		t.Fatal(err)
	}
	if got := get(); len(got) != 2 || got[0] != "bio" || got[1] != "wushi" {
		t.Fatalf("旧逗号串读取 = %v, want [bio wushi]", got)
	}
	if _, err := database.Exec(`INSERT OR REPLACE INTO settings (key, value) VALUES ('suzhu_hidden_units', ?)`, `["bio",1,"wushi"]`); err != nil {
		t.Fatal(err)
	}
	if got := get(); len(got) != 2 || got[0] != "bio" || got[1] != "wushi" {
		t.Fatalf("脏数组读取 = %v, want [bio wushi]", got)
	}
}

func TestParseSuzhuHiddenUnits(t *testing.T) {
	cases := []struct {
		raw  string
		want []string
	}{
		{"", nil},
		{`["bio","wushi"]`, []string{"bio", "wushi"}},
		{`"[\"bio\",\"wushi\"]"`, []string{"bio", "wushi"}},
		{"bio,wushi", []string{"bio", "wushi"}},
		{`bio, "wushi" `, []string{"bio", "wushi"}},
		{`["bio","bio",""]`, []string{"bio"}},
		{`[1,"bio",null]`, []string{"bio"}},
		{strings.Repeat("x", suzhuHiddenUnitKeyMax+1) + ",bio", []string{"bio"}},
	}
	for _, c := range cases {
		got := parseSuzhuHiddenUnits(c.raw)
		if len(got) != len(c.want) {
			t.Fatalf("parseSuzhuHiddenUnits(%q) = %v, want %v", c.raw, got, c.want)
		}
		for i := range got {
			if got[i] != c.want[i] {
				t.Fatalf("parseSuzhuHiddenUnits(%q) = %v, want %v", c.raw, got, c.want)
			}
		}
	}
}
