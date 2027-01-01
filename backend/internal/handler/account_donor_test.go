package handler

import (
	"bytes"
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

// 捐款人两用（2026-12-31 属主要求）：
//   - 自由输入 → member_id=0，donor 存文本；
//   - 选族内成员 → member_id 存 id，donor 存成员姓名快照；
//   - 成员不存在报错；编辑可来回切换；匿名成员记录不向非审核层泄露快照姓名。
func newAccountTestEnv(t *testing.T) *AccountHandler {
	t.Helper()
	cfg := &config.Config{DataDir: t.TempDir(), AdminUser: "admin", AdminPass: "pass"}
	database, err := db.Init(cfg)
	if err != nil {
		t.Fatalf("初始化测试库失败: %v", err)
	}
	t.Cleanup(func() { _ = database.Close() })
	mustExec(t, database, `INSERT INTO members (id, generation, surname, given_name, name, gender, branch) VALUES
		(1, 3, '李', '四', '李四', 1, '长房'),
		(2, 3, '李', '四', '李四', 1, '二房'),
		(3, 4, '李', '五', '李五', 1, '长房')`)
	mustExec(t, database, `INSERT INTO account_books (id, title, status, is_public, book_type) VALUES (1, '捐款账簿', 'open', 1, 'donation')`)
	return &AccountHandler{DB: database, Cfg: cfg}
}

func callAccount(h gin.HandlerFunc, role, method, target string, body interface{}, params gin.Params) *httptest.ResponseRecorder {
	gin.SetMode(gin.TestMode)
	var r *http.Request
	if body != nil {
		raw, _ := json.Marshal(body)
		r = httptest.NewRequest(method, target, bytes.NewReader(raw))
		r.Header.Set("Content-Type", "application/json")
	} else {
		r = httptest.NewRequest(method, target, nil)
	}
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = r
	c.Params = params
	c.Set("role", role)
	c.Set("username", "tester")
	c.Set("user_id", 1)
	h(c)
	return w
}

func accountEntryBySummary(t *testing.T, h *AccountHandler, role, summary string) AccountEntry {
	t.Helper()
	w := callAccount(h.ListEntries, role, http.MethodGet, "/api/accounts/books/1/entries", nil, gin.Params{{Key: "id", Value: "1"}})
	if w.Code != http.StatusOK {
		t.Fatalf("ListEntries 状态码 = %d body=%s", w.Code, w.Body.String())
	}
	var list []AccountEntry
	if err := json.Unmarshal(w.Body.Bytes(), &list); err != nil {
		t.Fatalf("ListEntries 解码失败: %v", err)
	}
	for _, e := range list {
		if e.Summary == summary {
			return e
		}
	}
	t.Fatalf("ListEntries 未找到摘要「%s」的账目，共 %d 条", summary, len(list))
	return AccountEntry{}
}

func TestAccountDonorFreeTextAndMember(t *testing.T) {
	h := newAccountTestEnv(t)

	// 1) 自由输入：首尾空格被裁剪，member_id=0，文本原样保存
	w := callAccount(h.CreateEntry, RoleSuperAdmin, http.MethodPost, "/api/accounts/books/1/entries", map[string]interface{}{
		"kind": "in", "amount": 100, "summary": "外姓捐款", "member_id": 0, "donor": " 张三（外姓） ", "donor_public": true,
	}, gin.Params{{Key: "id", Value: "1"}})
	if w.Code != http.StatusOK {
		t.Fatalf("自由输入创建失败: %d %s", w.Code, w.Body.String())
	}
	var created struct {
		Entry AccountEntry `json:"entry"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil {
		t.Fatalf("创建响应解码失败: %v", err)
	}
	if created.Entry.ID == 0 || created.Entry.MemberID != 0 || created.Entry.Donor != "张三（外姓）" {
		t.Fatalf("自由输入创建返回 = %+v", created.Entry)
	}

	// 2) 选族内成员：member_id 存 id，donor 存成员姓名快照（前端传来的文本不作数）
	w = callAccount(h.CreateEntry, RoleSuperAdmin, http.MethodPost, "/api/accounts/books/1/entries", map[string]interface{}{
		"kind": "in", "amount": 200, "summary": "成员捐款", "member_id": 1, "donor": "随便写的", "donor_public": true,
	}, gin.Params{{Key: "id", Value: "1"}})
	if w.Code != http.StatusOK {
		t.Fatalf("成员创建失败: %d %s", w.Code, w.Body.String())
	}
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil {
		t.Fatalf("创建响应解码失败: %v", err)
	}
	if created.Entry.MemberID != 1 || created.Entry.Donor != "李四" {
		t.Fatalf("成员创建返回 = %+v，期望 member_id=1 donor=李四", created.Entry)
	}

	// 3) 不存在的成员 → 400，不能存下空壳 id
	w = callAccount(h.CreateEntry, RoleSuperAdmin, http.MethodPost, "/api/accounts/books/1/entries", map[string]interface{}{
		"kind": "in", "amount": 50, "summary": "坏成员", "member_id": 999, "donor": "某某", "donor_public": true,
	}, gin.Params{{Key: "id", Value: "1"}})
	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "成员不存在") {
		t.Fatalf("不存在成员应 400，实际 %d %s", w.Code, w.Body.String())
	}

	// 4) 列表回读：自定义与成员各自字段正确
	custom := accountEntryBySummary(t, h, RoleSuperAdmin, "外姓捐款")
	if custom.MemberID != 0 || custom.Donor != "张三（外姓）" || custom.MemberName != "" {
		t.Fatalf("列表自定义账目 = %+v", custom)
	}
	member := accountEntryBySummary(t, h, RoleSuperAdmin, "成员捐款")
	if member.MemberID != 1 || member.MemberName != "李四" || member.Donor != "李四" {
		t.Fatalf("列表成员账目 = %+v", member)
	}

	// 5) 编辑：自定义 → 成员（donor 刷新为成员最新姓名）
	w = callAccount(h.UpdateEntry, RoleSuperAdmin, http.MethodPut, "/api/accounts/entries/"+strconv.FormatInt(custom.ID, 10), map[string]interface{}{
		"kind": "in", "amount": 100, "summary": "外姓捐款", "member_id": 3, "donor": "旧文本", "donor_public": true,
	}, gin.Params{{Key: "id", Value: strconv.FormatInt(custom.ID, 10)}})
	if w.Code != http.StatusOK {
		t.Fatalf("切换为成员失败: %d %s", w.Code, w.Body.String())
	}
	e := accountEntryBySummary(t, h, RoleSuperAdmin, "外姓捐款")
	if e.MemberID != 3 || e.MemberName != "李五" || e.Donor != "李五" {
		t.Fatalf("切换为成员后 = %+v", e)
	}

	// 6) 编辑：成员 → 自定义（member_id 清零，文本生效）
	w = callAccount(h.UpdateEntry, RoleSuperAdmin, http.MethodPut, "/api/accounts/entries/"+strconv.FormatInt(member.ID, 10), map[string]interface{}{
		"kind": "in", "amount": 200, "summary": "成员捐款", "member_id": 0, "donor": " 王五（外姓） ", "donor_public": true,
	}, gin.Params{{Key: "id", Value: strconv.FormatInt(member.ID, 10)}})
	if w.Code != http.StatusOK {
		t.Fatalf("切换为自定义失败: %d %s", w.Code, w.Body.String())
	}
	e = accountEntryBySummary(t, h, RoleSuperAdmin, "成员捐款")
	if e.MemberID != 0 || e.MemberName != "" || e.Donor != "王五（外姓）" {
		t.Fatalf("切换为自定义后 = %+v", e)
	}
}

func TestAccountDonorAnonymousSnapshotHidden(t *testing.T) {
	h := newAccountTestEnv(t)
	w := callAccount(h.CreateEntry, RoleSuperAdmin, http.MethodPost, "/api/accounts/books/1/entries", map[string]interface{}{
		"kind": "in", "amount": 300, "summary": "匿名成员捐款", "member_id": 1, "donor_public": false,
	}, gin.Params{{Key: "id", Value: "1"}})
	if w.Code != http.StatusOK {
		t.Fatalf("创建匿名成员捐款失败: %d %s", w.Code, w.Body.String())
	}
	// 审核层能看到真名 + 快照
	reviewer := accountEntryBySummary(t, h, RoleSuperAdmin, "匿名成员捐款")
	if reviewer.MemberName != "李四" || reviewer.Donor != "李四" {
		t.Fatalf("审核层匿名账目 = %+v，期望保留实名与快照", reviewer)
	}
	// 非审核层：既不能看到成员名，也不能从 donor 快照还原姓名
	w = callAccount(h.ListEntries, RoleMember, http.MethodGet, "/api/accounts/books/1/entries", nil, gin.Params{{Key: "id", Value: "1"}})
	if w.Code != http.StatusOK {
		t.Fatalf("族员 ListEntries 状态码 = %d %s", w.Code, w.Body.String())
	}
	var list []AccountEntry
	if err := json.Unmarshal(w.Body.Bytes(), &list); err != nil {
		t.Fatalf("族员 ListEntries 解码失败: %v", err)
	}
	if len(list) != 1 {
		t.Fatalf("族员应看到 1 条已审核账目，实际 %d", len(list))
	}
	if list[0].MemberName != "热心宗亲" || list[0].Donor != "" {
		t.Fatalf("族员看到的匿名账目 = %+v，期望 member_name=热心宗亲 donor 为空", list[0])
	}
}

// 确认账目表确实有 donor 列（接口读写依赖）
func TestAccountEntryHasDonorColumn(t *testing.T) {
	h := newAccountTestEnv(t)
	var n int
	if err := h.DB.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('account_entries') WHERE name='donor'`).Scan(&n); err != nil {
		t.Fatalf("查询表结构失败: %v", err)
	}
	if n != 1 {
		t.Fatalf("account_entries.donor 列缺失")
	}
}
