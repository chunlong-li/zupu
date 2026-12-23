package handler

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"familytree/internal/config"
	"familytree/internal/db"

	"github.com/gin-gonic/gin"
)

// 世代防御回归测试（2026-12-24）：
// 老前端 `props.members || [].find(...)` 优先级 bug 让选生父时 generation=NaN → JSON null
// → Go int 0，一次误保存就把成员世代清零（李渊 id=1，测试库 entity_versions v43/v44 可证）。
// 新口径：内纪必须 ≥1；外纪从 0 起编（外纪 1 世 = 0）允许 0；
// PUT 传 0/null/省略 → 保留库中原值；POST 内纪 0 → 400「世代必须 ≥ 1」。

func newGenerationTestEnv(t *testing.T) (*MemberHandler, *sql.DB) {
	t.Helper()
	cfg := &config.Config{DataDir: t.TempDir(), AdminUser: "admin", AdminPass: "pass"}
	database, err := db.Init(cfg)
	if err != nil {
		t.Fatalf("初始化测试库失败: %v", err)
	}
	t.Cleanup(func() { _ = database.Close() })
	return &MemberHandler{DB: database}, database
}

func newGenerationRouter(h *MemberHandler) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("role", RoleSuperAdmin)
		c.Set("user_id", 1)
		c.Set("username", "tester")
		c.Next()
	})
	r.POST("/api/members", h.Create)
	r.PUT("/api/members/:id", h.Update)
	return r
}

func doMemberJSON(t *testing.T, r http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	w := httptest.NewRecorder()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	return w
}

func memberGeneration(t *testing.T, database *sql.DB, id int64) int {
	t.Helper()
	var g int
	if err := database.QueryRow(`SELECT generation FROM members WHERE id = ?`, id).Scan(&g); err != nil {
		t.Fatalf("读成员 %d 世代失败: %v", id, err)
	}
	return g
}

func TestUpdateGenerationZeroKeepsOldValue(t *testing.T) {
	h, database := newGenerationTestEnv(t)
	mustExec(t, database, `INSERT INTO members (id, generation, surname, given_name, name, gender, record_type, clan_type) VALUES
		(1, 1, '李', '渊', '李渊', 1, '内纪', '本生'),
		(2, 0, '李', '渊博', '李渊博', 1, '外纪', '本生')`)
	r := newGenerationRouter(h)

	cases := []struct {
		name string
		id   int64
		body string
		want int
	}{
		{"内纪 generation:0 保留原值", 1, `{"id":1,"generation":0,"surname":"李","given_name":"渊","name":"李渊","gender":1,"record_type":"内纪","clan_type":"本生"}`, 1},
		{"内纪 generation:null 保留原值", 1, `{"id":1,"generation":null,"surname":"李","given_name":"渊","name":"李渊","gender":1,"record_type":"内纪","clan_type":"本生"}`, 1},
		{"内纪 漏传 generation 保留原值", 1, `{"id":1,"surname":"李","given_name":"渊","name":"李渊","gender":1,"record_type":"内纪","clan_type":"本生"}`, 1},
		{"内纪 generation:-3 保留原值", 1, `{"id":1,"generation":-3,"surname":"李","given_name":"渊","name":"李渊","gender":1,"record_type":"内纪","clan_type":"本生"}`, 1},
		{"内纪 合法 generation:2 生效", 1, `{"id":1,"generation":2,"surname":"李","given_name":"渊","name":"李渊","gender":1,"record_type":"内纪","clan_type":"本生"}`, 2},
		{"内纪 改回 generation:1 生效", 1, `{"id":1,"generation":1,"surname":"李","given_name":"渊","name":"李渊","gender":1,"record_type":"内纪","clan_type":"本生"}`, 1},
		{"外纪 generation:0 合法", 2, `{"id":2,"generation":0,"surname":"李","given_name":"渊博","name":"李渊博","gender":1,"record_type":"外纪","clan_type":"本生"}`, 0},
	}
	for _, tc := range cases {
		w := doMemberJSON(t, r, http.MethodPut, "/api/members/"+strconv.FormatInt(tc.id, 10), tc.body)
		if w.Code != http.StatusOK {
			t.Fatalf("%s：状态码 = %d（body=%s）", tc.name, w.Code, w.Body.String())
		}
		if got := memberGeneration(t, database, tc.id); got != tc.want {
			t.Fatalf("%s：库里世代 = %d，want %d", tc.name, got, tc.want)
		}
	}
	// 响应里的 generation 也应是规整后的值（前端不必刷新也能看到原值）
	w := doMemberJSON(t, r, http.MethodPut, "/api/members/1", `{"id":1,"generation":0,"surname":"李","given_name":"渊","name":"李渊","gender":1,"record_type":"内纪","clan_type":"本生"}`)
	var resp Member
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("响应解析失败: %v（%s）", err, w.Body.String())
	}
	if resp.Generation != 1 {
		t.Fatalf("响应 generation = %d，want 1", resp.Generation)
	}
}

func TestUpdateLegacyZeroGenerationRequiresFix(t *testing.T) {
	h, database := newGenerationTestEnv(t)
	mustExec(t, database, `INSERT INTO members (id, generation, surname, given_name, name, gender, record_type, clan_type) VALUES
		(3, 0, '李', '旧脏', '李旧脏', 1, '内纪', '本生')`)
	r := newGenerationRouter(h)
	w := doMemberJSON(t, r, http.MethodPut, "/api/members/3", `{"id":3,"generation":0,"surname":"李","given_name":"旧脏","name":"李旧脏","gender":1,"record_type":"内纪","clan_type":"本生"}`)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("老脏数据(内纪 0) 再传 0：状态码 = %d，want 400（body=%s）", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), "世代必须 ≥ 1") {
		t.Fatalf("提示不对：%s", w.Body.String())
	}
	if got := memberGeneration(t, database, 3); got != 0 {
		t.Fatalf("被拒后库里世代被改动：%d", got)
	}
	// 显式填对（1）后可以保存
	w = doMemberJSON(t, r, http.MethodPut, "/api/members/3", `{"id":3,"generation":1,"surname":"李","given_name":"旧脏","name":"李旧脏","gender":1,"record_type":"内纪","clan_type":"本生"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("显式填 1 保存失败：%d %s", w.Code, w.Body.String())
	}
	if got := memberGeneration(t, database, 3); got != 1 {
		t.Fatalf("显式填 1 后库里世代 = %d，want 1", got)
	}
}

func TestCreateGenerationValidation(t *testing.T) {
	h, database := newGenerationTestEnv(t)
	r := newGenerationRouter(h)

	// 内纪 0 / 漏传 → 400，不落库
	for _, body := range []string{
		`{"surname":"李","given_name":"甲","record_type":"内纪","generation":0,"gender":1}`,
		`{"surname":"李","given_name":"乙","record_type":"内纪","gender":1}`,
	} {
		w := doMemberJSON(t, r, http.MethodPost, "/api/members", body)
		if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "世代必须 ≥ 1") {
			t.Fatalf("内纪非法世代新增应 400：code=%d body=%s", w.Code, w.Body.String())
		}
	}
	var cnt int
	_ = database.QueryRow(`SELECT COUNT(*) FROM members`).Scan(&cnt)
	if cnt != 0 {
		t.Fatalf("被拒后仍写入 %d 条", cnt)
	}

	// 外纪 0 允许新增
	w := doMemberJSON(t, r, http.MethodPost, "/api/members", `{"surname":"李","given_name":"外祖","record_type":"外纪","generation":0,"gender":1}`)
	if w.Code != http.StatusOK {
		t.Fatalf("外纪 0 新增失败：%d %s", w.Code, w.Body.String())
	}
	var resp Member
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.ID == 0 {
		t.Fatalf("外纪新增未返回 id：%s", w.Body.String())
	}
	if got := memberGeneration(t, database, resp.ID); got != 0 {
		t.Fatalf("外纪新增世代 = %d，want 0", got)
	}

	// 内纪 1 正常新增
	w = doMemberJSON(t, r, http.MethodPost, "/api/members", `{"surname":"李","given_name":"始祖","record_type":"内纪","generation":1,"gender":1}`)
	if w.Code != http.StatusOK {
		t.Fatalf("内纪 1 新增失败：%d %s", w.Code, w.Body.String())
	}
}

// 导入：内纪「世代」列写 0 → 不覆盖原值；新建行写 0 → 按第 1 世入库
func TestImportGenerationZeroDefended(t *testing.T) {
	env, database := newIOTestEnv(t)
	seedJiantiao(t, database)

	rows := exportCSV(t, env)
	setCell(t, rows, "李归生", "世代", "0")
	// 再造一行内纪新成员，世代写 0
	newRow := append([]string{}, rowByName(t, rows, "李归生")...)
	newRow[headerIndex(t, rows, "ID")] = ""
	newRow[headerIndex(t, rows, "生父ID")] = ""
	newRow[headerIndex(t, rows, "姓名")] = "李新造"
	newRow[headerIndex(t, rows, "姓")] = "李"
	newRow[headerIndex(t, rows, "名")] = "新造"
	newRow[headerIndex(t, rows, "世代")] = "0"
	newRow[headerIndex(t, rows, "类型")] = "内纪"
	rows = append(rows, newRow)

	w := importCSV(t, env, encodeCSV(rows), map[string]string{"mode": "abort"})
	if w.Code != http.StatusOK {
		t.Fatalf("导入失败：%d %s", w.Code, w.Body.String())
	}
	var oldGen int
	if err := database.QueryRow(`SELECT generation FROM members WHERE name = '李归生'`).Scan(&oldGen); err != nil {
		t.Fatal(err)
	}
	if oldGen != 12 {
		t.Fatalf("导入世代 0 覆盖了内纪原值：got %d，want 12", oldGen)
	}
	var newGen int
	if err := database.QueryRow(`SELECT generation FROM members WHERE name = '李新造'`).Scan(&newGen); err != nil {
		t.Fatalf("新建行未导入：%v", err)
	}
	if newGen != 1 {
		t.Fatalf("内纪导入世代 0 应按 1 入库：got %d", newGen)
	}
}
