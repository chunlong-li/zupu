package handler

import (
	"bytes"
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"familytree/internal/config"
	"familytree/internal/db"

	"github.com/gin-gonic/gin"
)

// 兼祧成员 CSV 导入/导出「归属」（lineage_side）回归测试。

func newIOTestEnv(t *testing.T) (*MemberIOHandler, *sql.DB) {
	t.Helper()
	cfg := &config.Config{DataDir: t.TempDir(), AdminUser: "admin", AdminPass: "pass"}
	database, err := db.Init(cfg)
	if err != nil {
		t.Fatalf("初始化测试库失败: %v", err)
	}
	t.Cleanup(func() { _ = database.Close() })
	return &MemberIOHandler{DB: database, DataDir: cfg.DataDir}, database
}

func mustExec(t *testing.T, database *sql.DB, q string, args ...interface{}) {
	t.Helper()
	if _, err := database.Exec(q, args...); err != nil {
		t.Fatalf("SQL 失败: %v\n%s", err, q)
	}
}

// seedJiantiao 造一个兼祧家庭：
//
//	李瑞风、李瑞兴、李瑞祥（第10世）
//	李承祧（第11世）＝李瑞风之子，兼祧李瑞兴、李瑞祥两房（2 条嗣父）
//	李归生（第12世，lineage_side=生父）、李归嗣（第12世，lineage_side=嗣父）
func seedJiantiao(t *testing.T, database *sql.DB) {
	t.Helper()
	mustExec(t, database, `INSERT OR REPLACE INTO settings(key, value) VALUES('family_surname', '李')`)
	mustExec(t, database, `INSERT INTO members (id, generation, surname, given_name, name, gender, father_id, lineage_side) VALUES
		(1, 10, '李', '瑞风', '李瑞风', 1, 0, ''),
		(2, 10, '李', '瑞兴', '李瑞兴', 1, 0, ''),
		(3, 10, '李', '瑞祥', '李瑞祥', 1, 0, ''),
		(4, 11, '李', '承祧', '李承祧', 1, 1, ''),
		(5, 12, '李', '归生', '李归生', 1, 4, '生父'),
		(6, 12, '李', '归嗣', '李归嗣', 1, 4, '嗣父')`)
	mustExec(t, database, `INSERT INTO member_adoptions (member_id, father_id, kind, sort_order) VALUES
		(4, 2, '嗣父', 0), (4, 3, '嗣父', 1)`)
}

func callHandler(h gin.HandlerFunc, req *http.Request) *httptest.ResponseRecorder {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = req
	c.Set("role", "超级管理员")
	c.Set("username", "tester")
	c.Set("user_id", 1)
	h(c)
	return w
}

func parseCSV(t *testing.T, s string) [][]string {
	t.Helper()
	s = strings.TrimPrefix(s, "\uFEFF")
	rows, err := csv.NewReader(strings.NewReader(s)).ReadAll()
	if err != nil {
		t.Fatalf("解析 CSV 失败: %v\n%s", err, s)
	}
	return rows
}

func encodeCSV(rows [][]string) string {
	var b bytes.Buffer
	b.WriteString("\xEF\xBB\xBF")
	w := csv.NewWriter(&b)
	_ = w.WriteAll(rows)
	w.Flush()
	return b.String()
}

func headerIndex(t *testing.T, rows [][]string, name string) int {
	t.Helper()
	for i, h := range rows[0] {
		if strings.TrimSpace(h) == name {
			return i
		}
	}
	t.Fatalf("CSV 缺少列「%s」，表头=%v", name, rows[0])
	return -1
}

func rowByName(t *testing.T, rows [][]string, name string) []string {
	t.Helper()
	ni := headerIndex(t, rows, "姓名")
	for _, r := range rows[1:] {
		if ni < len(r) && r[ni] == name {
			return r
		}
	}
	t.Fatalf("CSV 缺少成员「%s」", name)
	return nil
}

func setCell(t *testing.T, rows [][]string, name, col, val string) {
	t.Helper()
	ci := headerIndex(t, rows, col)
	r := rowByName(t, rows, name)
	r[ci] = val
}

func clearColumns(t *testing.T, rows [][]string, cols ...string) {
	t.Helper()
	for _, col := range cols {
		ci := headerIndex(t, rows, col)
		for _, r := range rows[1:] {
			if ci < len(r) {
				r[ci] = ""
			}
		}
	}
}

func dropColumn(t *testing.T, rows [][]string, col string) [][]string {
	t.Helper()
	ci := headerIndex(t, rows, col)
	out := make([][]string, len(rows))
	for i, r := range rows {
		nr := make([]string, 0, len(r)-1)
		for j, v := range r {
			if j != ci {
				nr = append(nr, v)
			}
		}
		out[i] = nr
	}
	return out
}

func exportCSV(t *testing.T, h *MemberIOHandler) [][]string {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/api/members/export?format=csv&scope=all", nil)
	w := callHandler(h.Export, req)
	if w.Code != http.StatusOK {
		t.Fatalf("导出失败: %d %s", w.Code, w.Body.String())
	}
	return parseCSV(t, w.Body.String())
}

func templateCSV(t *testing.T, h *MemberIOHandler) [][]string {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/api/members/import/template?format=csv", nil)
	w := callHandler(h.Template, req)
	if w.Code != http.StatusOK {
		t.Fatalf("下载模板失败: %d %s", w.Code, w.Body.String())
	}
	return parseCSV(t, w.Body.String())
}

func multipartPost(t *testing.T, h gin.HandlerFunc, path, csvText string, form map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, err := mw.CreateFormFile("file", "members.csv")
	if err != nil {
		t.Fatalf("构造表单失败: %v", err)
	}
	_, _ = fw.Write([]byte(csvText))
	for k, v := range form {
		_ = mw.WriteField(k, v)
	}
	_ = mw.Close()
	req := httptest.NewRequest(http.MethodPost, path, &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	return callHandler(h, req)
}

type previewResp struct {
	OK   bool `json:"ok"`
	Rows []struct {
		Name     string   `json:"name"`
		Action   string   `json:"action"`
		Reasons  []string `json:"reasons"`
		Warnings []string `json:"warnings"`
		Changes  []string `json:"changes"`
	} `json:"rows"`
	Stats struct {
		Total   int `json:"total"`
		Valid   int `json:"valid"`
		Invalid int `json:"invalid"`
		Create  int `json:"create"`
		Update  int `json:"update"`
	} `json:"stats"`
	Warnings []string `json:"warnings"`
}

func previewCSV(t *testing.T, h *MemberIOHandler, csvText string) previewResp {
	t.Helper()
	w := multipartPost(t, h.Preview, "/api/members/import/preview", csvText, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("预览失败: %d %s", w.Code, w.Body.String())
	}
	var pv previewResp
	if err := json.Unmarshal(w.Body.Bytes(), &pv); err != nil {
		t.Fatalf("解析预览结果失败: %v", err)
	}
	return pv
}

func importCSV(t *testing.T, h *MemberIOHandler, csvText string, form map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	return multipartPost(t, h.Import, "/api/members/import", csvText, form)
}

func lineageOf(t *testing.T, database *sql.DB, name string) string {
	t.Helper()
	var v string
	if err := database.QueryRow(`SELECT COALESCE(lineage_side,'') FROM members WHERE name=?`, name).Scan(&v); err != nil {
		t.Fatalf("查询 %s 的归属失败: %v", name, err)
	}
	return v
}

func TestExportAndTemplateIncludeLineageSide(t *testing.T) {
	h, _ := newIOTestEnv(t)
	seedJiantiao(t, h.DB)

	rows := exportCSV(t, h)
	header := rows[0]
	if header[len(header)-1] != "归属" {
		t.Fatalf("导出表头最后一列应为「归属」，实际 %v", header)
	}
	li := headerIndex(t, rows, "归属")
	for _, tc := range []struct{ name, want string }{
		{"李归生", "生父"},
		{"李归嗣", "嗣父"},
		{"李承祧", ""},
		{"李瑞风", ""},
	} {
		got := rowByName(t, rows, tc.name)[li]
		if got != tc.want {
			t.Errorf("%s 归属导出值 = %q，期望 %q", tc.name, got, tc.want)
		}
	}

	tpl := templateCSV(t, h)
	if tpl[0][len(tpl[0])-1] != "归属" {
		t.Fatalf("导入模板最后一列应含「归属」，实际 %v", tpl[0])
	}
}

func TestImportLineageSideIntoNewDB(t *testing.T) {
	src, _ := newIOTestEnv(t)
	seedJiantiao(t, src.DB)
	rows := exportCSV(t, src)
	// 新库没有这些 ID/生父ID → 清空，按姓名/生父姓名重新匹配（等同跨库迁移）
	clearColumns(t, rows, "ID", "生父ID", "生母ID")

	dst, dstDB := newIOTestEnv(t)
	w := importCSV(t, dst, encodeCSV(rows), map[string]string{"mode": "abort"})
	if w.Code != http.StatusOK {
		t.Fatalf("导入失败: %d %s", w.Code, w.Body.String())
	}
	for _, tc := range []struct{ name, want string }{
		{"李归生", "生父"},
		{"李归嗣", "嗣父"},
		{"李承祧", ""},
	} {
		if got := lineageOf(t, dstDB, tc.name); got != tc.want {
			t.Errorf("新库 %s 归属 = %q，期望 %q", tc.name, got, tc.want)
		}
	}
}

func TestImportLineageSideUpdateAndEmptyPreserve(t *testing.T) {
	src, _ := newIOTestEnv(t)
	seedJiantiao(t, src.DB)
	rows := exportCSV(t, src)

	// 目标库：同 ID 同姓名，但归属都是老数据空值 → 导入应恢复归属
	dst, dstDB := newIOTestEnv(t)
	seedJiantiao(t, dst.DB)
	mustExec(t, dst.DB, `UPDATE members SET lineage_side=''`)

	w := importCSV(t, dst, encodeCSV(rows), map[string]string{"mode": "abort"})
	if w.Code != http.StatusOK {
		t.Fatalf("更新导入失败: %d %s", w.Code, w.Body.String())
	}
	if got := lineageOf(t, dstDB, "李归生"); got != "生父" {
		t.Errorf("更新后 李归生 归属 = %q，期望 生父", got)
	}
	if got := lineageOf(t, dstDB, "李归嗣"); got != "嗣父" {
		t.Errorf("更新后 李归嗣 归属 = %q，期望 嗣父", got)
	}

	// 已有归属，文件该列为空、但同时改了别的字段 → 该行会真正执行 UPDATE，归属仍要保留原值
	rows2 := exportCSV(t, src)
	setCell(t, rows2, "李归生", "归属", "")
	setCell(t, rows2, "李归生", "字", "归生字")
	w = importCSV(t, dst, encodeCSV(rows2), map[string]string{"mode": "abort"})
	if w.Code != http.StatusOK {
		t.Fatalf("空值更新导入失败: %d %s", w.Code, w.Body.String())
	}
	if got := lineageOf(t, dstDB, "李归生"); got != "生父" {
		t.Errorf("归属列为空时 李归生 被改成 %q，应保留 生父", got)
	}
	var zi string
	if err := dstDB.QueryRow(`SELECT COALESCE(zi,'') FROM members WHERE name='李归生'`).Scan(&zi); err != nil {
		t.Fatal(err)
	}
	if zi != "归生字" {
		t.Errorf("同一次更新应写入字=归生字，实际 %q", zi)
	}
	if got := lineageOf(t, dstDB, "李归嗣"); got != "嗣父" {
		t.Errorf("归属列为空时 李归嗣 被改成 %q，应保留 嗣父", got)
	}
}

func TestImportOldCSVWithoutLineageColumn(t *testing.T) {
	src, _ := newIOTestEnv(t)
	seedJiantiao(t, src.DB)
	oldRows := dropColumn(t, exportCSV(t, src), "归属")

	// 1) 旧 CSV 导入新库：行为与改前一致，归属保持空
	newH, newDB := newIOTestEnv(t)
	oldForNew := make([][]string, len(oldRows))
	for i, r := range oldRows {
		oldForNew[i] = append([]string(nil), r...)
	}
	clearColumns(t, oldForNew, "ID", "生父ID", "生母ID")
	w := importCSV(t, newH, encodeCSV(oldForNew), map[string]string{"mode": "abort"})
	if w.Code != http.StatusOK {
		t.Fatalf("旧 CSV 导入新库失败: %d %s", w.Code, w.Body.String())
	}
	if got := lineageOf(t, newDB, "李归生"); got != "" {
		t.Errorf("旧 CSV 不应新增归属字段，实际 %q", got)
	}

	// 2) 旧 CSV 更新已有归属的库：没有该列，同时改了别的字段 → UPDATE 后仍保留原值
	keepH, keepDB := newIOTestEnv(t)
	seedJiantiao(t, keepH.DB)
	oldForUpdate := make([][]string, len(oldRows))
	for i, r := range oldRows {
		oldForUpdate[i] = append([]string(nil), r...)
	}
	setCell(t, oldForUpdate, "李归生", "字", "旧模板字")
	w = importCSV(t, keepH, encodeCSV(oldForUpdate), map[string]string{"mode": "abort"})
	if w.Code != http.StatusOK {
		t.Fatalf("旧 CSV 更新导入失败: %d %s", w.Code, w.Body.String())
	}
	if got := lineageOf(t, keepDB, "李归生"); got != "生父" {
		t.Errorf("旧 CSV 导入不应清空已有归属，实际 %q", got)
	}
}

func TestImportInvalidLineageSideWarnsAndIgnores(t *testing.T) {
	src, _ := newIOTestEnv(t)
	seedJiantiao(t, src.DB)
	rows := exportCSV(t, src)
	clearColumns(t, rows, "ID", "生父ID", "生母ID")
	setCell(t, rows, "李归生", "归属", "未知")

	dst, dstDB := newIOTestEnv(t)
	pv := previewCSV(t, dst, encodeCSV(rows))
	if !pv.OK || pv.Stats.Invalid != 0 {
		t.Fatalf("非法归属不应导致整行失败: ok=%v invalid=%d", pv.OK, pv.Stats.Invalid)
	}
	foundWarn := false
	for _, r := range pv.Rows {
		if r.Name != "李归生" {
			continue
		}
		if r.Action == "error" {
			t.Fatalf("非法归属导致整行失败: %v", r.Reasons)
		}
		for _, w := range r.Warnings {
			if strings.Contains(w, "归属") {
				foundWarn = true
			}
		}
	}
	if !foundWarn {
		t.Fatalf("非法归属应记入导入警告，预览=%+v", pv.Rows)
	}

	w := importCSV(t, dst, encodeCSV(rows), map[string]string{"mode": "abort"})
	if w.Code != http.StatusOK {
		t.Fatalf("含非法归属的 CSV 导入失败（应忽略该列）: %d %s", w.Code, w.Body.String())
	}
	if got := lineageOf(t, dstDB, "李归生"); got != "" {
		t.Errorf("非法归属「未知」不应进库，实际 %q", got)
	}
}

func TestImportLineageSideAliases(t *testing.T) {
	for _, h := range []string{"归属", "lineage_side", "生父线", "嗣父线"} {
		cols, colOf, err := mapImportColumns([]string{"姓名", h})
		if err != nil {
			t.Fatalf("表头 %q 识别失败: %v", h, err)
		}
		if colOf[1] != "lineage_side" {
			t.Errorf("表头 %q 应映射到 lineage_side，实际 %q", h, colOf[1])
		}
		if cols[1].Status != "ok" || cols[1].Label != "归属" {
			t.Errorf("表头 %q 识别结果异常: %+v", h, cols[1])
		}
	}

	// 单元格值容忍「生父线」「嗣父线」→ 归一成 生父/嗣父
	src, _ := newIOTestEnv(t)
	seedJiantiao(t, src.DB)
	rows := exportCSV(t, src)
	clearColumns(t, rows, "ID", "生父ID", "生母ID")
	setCell(t, rows, "李归生", "归属", "生父线")
	setCell(t, rows, "李归嗣", "归属", "嗣父线")
	dst, dstDB := newIOTestEnv(t)
	w := importCSV(t, dst, encodeCSV(rows), map[string]string{"mode": "abort"})
	if w.Code != http.StatusOK {
		t.Fatalf("别名值导入失败: %d %s", w.Code, w.Body.String())
	}
	if got := lineageOf(t, dstDB, "李归生"); got != "生父" {
		t.Errorf("「生父线」应归一为 生父，实际 %q", got)
	}
	if got := lineageOf(t, dstDB, "李归嗣"); got != "嗣父" {
		t.Errorf("「嗣父线」应归一为 嗣父，实际 %q", got)
	}
}
