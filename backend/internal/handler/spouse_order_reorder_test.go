package handler

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	_ "github.com/mattn/go-sqlite3"
)

func openSpouseOrderTestDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if _, err := db.Exec(`CREATE TABLE spouses (id INTEGER PRIMARY KEY AUTOINCREMENT, member_id INTEGER, type TEXT, sort_order INTEGER DEFAULT 0)`); err != nil {
		t.Fatal(err)
	}
	return db
}

func addTestSpouse(t *testing.T, db *sql.DB, id, memberID int64, typ string, order int) {
	t.Helper()
	if _, err := db.Exec(`INSERT INTO spouses (id, member_id, type, sort_order) VALUES (?,?,?,?)`, id, memberID, typ, order); err != nil {
		t.Fatal(err)
	}
}

func spouseOrders(t *testing.T, db *sql.DB, memberID int64) (ids []int64, orders []int) {
	t.Helper()
	rows, err := db.Query(`SELECT id, COALESCE(sort_order,0) FROM spouses WHERE member_id=? ORDER BY `+spouseOrderColumns, memberID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var n int
		if err := rows.Scan(&id, &n); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
		orders = append(orders, n)
	}
	return ids, orders
}

func assertOrder(t *testing.T, db *sql.DB, memberID int64, wantIDs []int64) {
	t.Helper()
	ids, orders := spouseOrders(t, db, memberID)
	if len(ids) != len(wantIDs) {
		t.Fatalf("ids = %v, want %v", ids, wantIDs)
	}
	for i := range wantIDs {
		if ids[i] != wantIDs[i] {
			t.Fatalf("ids = %v, want %v", ids, wantIDs)
		}
		if orders[i] != i+1 {
			t.Fatalf("orders = %v, want 1..%d", orders, len(ids))
		}
	}
}

func runReorder(t *testing.T, db *sql.DB, memberID, spouseID int64, pos int) {
	t.Helper()
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if err := reorderSpousesTx(tx, memberID, spouseID, pos); err != nil {
		tx.Rollback()
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
}

// 继配就算请求第 1 任，重排也只能落在继配区块里（正配永远在最前）。
func TestReorderNonPrimaryCannotPassPrimary(t *testing.T) {
	db := openSpouseOrderTestDB(t)
	addTestSpouse(t, db, 1, 1, "正配", 1)
	addTestSpouse(t, db, 2, 1, "继配", 2)
	addTestSpouse(t, db, 3, 1, "继配", 3)
	runReorder(t, db, 1, 3, 1) // 继配请求第 1 → 夹到继配区块
	assertOrder(t, db, 1, []int64{1, 3, 2})
	// 幂等：同样再保存一次结果不变
	runReorder(t, db, 1, 3, 1)
	assertOrder(t, db, 1, []int64{1, 3, 2})
}

// 继配在同名分类别里调整顺序：第 3 任改第 2 任 → 其余同类顺延。
func TestReorderWithinSameType(t *testing.T) {
	db := openSpouseOrderTestDB(t)
	addTestSpouse(t, db, 1, 1, "正配", 1)
	addTestSpouse(t, db, 2, 1, "继配", 2)
	addTestSpouse(t, db, 3, 1, "继配", 3)
	runReorder(t, db, 1, 3, 2)
	assertOrder(t, db, 1, []int64{1, 3, 2})
	// 正配之间可互换（多名正配）
	addTestSpouse(t, db, 4, 2, "正配", 1)
	addTestSpouse(t, db, 5, 2, "正配", 2)
	runReorder(t, db, 2, 5, 1)
	assertOrder(t, db, 2, []int64{5, 4})
}

// 编辑弹窗把婚次改成与已有婚次撞车：不出现重复，同类重排后 1..N。
func TestReorderCollisionOnUpdate(t *testing.T) {
	db := openSpouseOrderTestDB(t)
	addTestSpouse(t, db, 1, 1, "正配", 1)
	addTestSpouse(t, db, 2, 1, "继配", 2)
	addTestSpouse(t, db, 3, 1, "继配", 3)
	// 模拟 UPDATE 先把 id=3 的 sort_order 直接写成 1（与 id=1 重复）
	if _, err := db.Exec(`UPDATE spouses SET sort_order=1 WHERE id=3`); err != nil {
		t.Fatal(err)
	}
	runReorder(t, db, 1, 3, 1)
	assertOrder(t, db, 1, []int64{1, 3, 2})
}

// 新增配偶填婚次 = 2（插到继配中间）：正配仍第 1，其余继配顺延。
func TestReorderInsertInMiddle(t *testing.T) {
	db := openSpouseOrderTestDB(t)
	addTestSpouse(t, db, 1, 1, "正配", 1)
	addTestSpouse(t, db, 2, 1, "继配", 2)
	addTestSpouse(t, db, 3, 1, "继配", 3)
	// 新增 id=4 继配，显式婚次 2（落库时与 id=2 重复，重排后应收敛）
	addTestSpouse(t, db, 4, 1, "继配", 2)
	runReorder(t, db, 1, 4, 2)
	assertOrder(t, db, 1, []int64{1, 4, 2, 3})
}

// 未填婚次（新增自动）：排到本名分类别最后，不会越过正配；超范围名次夹到本类末尾。
func TestReorderAutoAppendLast(t *testing.T) {
	db := openSpouseOrderTestDB(t)
	addTestSpouse(t, db, 1, 1, "正配", 0)
	addTestSpouse(t, db, 2, 1, "继配", 0)
	addTestSpouse(t, db, 3, 1, "正配", 4)
	runReorder(t, db, 1, 3, -1)
	assertOrder(t, db, 1, []int64{1, 3, 2}) // 正配区块：1,3；继配：2
	// 超范围名次自动夹到本类末尾，不报错
	runReorder(t, db, 1, 2, 99)
	assertOrder(t, db, 1, []int64{1, 3, 2})
}

// 删除后收口：剩余配偶仍按名分+原相对顺序编号 1..N，不留空洞。
func TestReorderAfterDeleteNoGap(t *testing.T) {
	db := openSpouseOrderTestDB(t)
	addTestSpouse(t, db, 1, 1, "正配", 1)
	addTestSpouse(t, db, 2, 1, "继配", 2)
	addTestSpouse(t, db, 3, 1, "继配", 3)
	if _, err := db.Exec(`DELETE FROM spouses WHERE id=2`); err != nil {
		t.Fatal(err)
	}
	runReorder(t, db, 1, 0, 0)
	assertOrder(t, db, 1, []int64{1, 3})
}

// 老数据（全部 sort_order=0）只重排编号、顺序沿用既有显示顺序（正配→继配→id）。
func TestReorderLegacyZeroPreservesDisplayOrder(t *testing.T) {
	db := openSpouseOrderTestDB(t)
	addTestSpouse(t, db, 10, 2, "继配", 0)
	addTestSpouse(t, db, 11, 2, "正配", 0)
	runReorder(t, db, 2, 0, 0)
	assertOrder(t, db, 2, []int64{11, 10})
}

// 继配改成正配 + 指定第 1 任：允许有多个正配，只改本人的名分，旧的别人名分不动；
// 排序稳定、不丢数据。
func TestChangeSpouseTypeToPrimaryKeepsData(t *testing.T) {
	db := openSpouseOrderTestDB(t)
	addTestSpouse(t, db, 1, 1, "正配", 1)
	addTestSpouse(t, db, 2, 1, "继配", 2)
	addTestSpouse(t, db, 3, 1, "继配", 3)
	// 模拟把 B（id=2，继配）改成正配，并填婚次 1
	if _, err := db.Exec(`UPDATE spouses SET type='正配', sort_order=1 WHERE id=2`); err != nil {
		t.Fatal(err)
	}
	runReorder(t, db, 1, 2, 1)
	assertOrder(t, db, 1, []int64{2, 1, 3})
	// 三个人的数据都在，其它人的名分没被改动
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM spouses WHERE member_id=1`).Scan(&n); err != nil || n != 3 {
		t.Fatalf("配偶数量 = %d, err=%v, want 3", n, err)
	}
	wantTypes := map[int64]string{1: "正配", 2: "正配", 3: "继配"}
	for id, want := range wantTypes {
		var got string
		if err := db.QueryRow(`SELECT type FROM spouses WHERE id=?`, id).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Errorf("spouse %d type = %q, want %q（不能擅自改别人的名分）", id, got, want)
		}
	}
}

// 只把 B 改成正配、不指定名次（保持原婚次 2）：多名正配按 sort_order 排 → A,B,C。
func TestChangeTypeToPrimaryKeepsOrder(t *testing.T) {
	db := openSpouseOrderTestDB(t)
	addTestSpouse(t, db, 1, 1, "正配", 1)
	addTestSpouse(t, db, 2, 1, "继配", 2)
	addTestSpouse(t, db, 3, 1, "继配", 3)
	if _, err := db.Exec(`UPDATE spouses SET type='正配' WHERE id=2`); err != nil {
		t.Fatal(err)
	}
	runReorder(t, db, 1, 2, 2)
	assertOrder(t, db, 1, []int64{1, 2, 3})
	// B 现在和 A 同为正配，可以合法地指定第 1 任（A 顺延为第 2）
	runReorder(t, db, 1, 2, 1)
	assertOrder(t, db, 1, []int64{2, 1, 3})
}

func TestValidateSpouseSortOrder(t *testing.T) {
	db := openSpouseOrderTestDB(t)
	addTestSpouse(t, db, 1, 1, "正配", 1)
	addTestSpouse(t, db, 2, 1, "继配", 2)
	addTestSpouse(t, db, 3, 1, "继配", 3)

	if err := validateSpouseSortOrder(db, 1, 0, "继配", 0); err != nil {
		t.Errorf("0（留空=自动）应合法，got %v", err)
	}
	if err := validateSpouseSortOrder(db, 1, 0, "继配", -1); err == nil {
		t.Errorf("负数婚次应报错")
	}
	if err := validateSpouseSortOrder(db, 1, 0, "继配", 4); err != nil {
		t.Errorf("新增继配填 4（3+1，且在继配区块 2~4）应合法，got %v", err)
	}
	if err := validateSpouseSortOrder(db, 1, 0, "继配", 5); err == nil {
		t.Errorf("新增继配填 5（超过 3+1）应报错")
	}
	if err := validateSpouseSortOrder(db, 1, 0, "继配", 1); err == nil {
		t.Errorf("继配填第 1 任应报错（第 1 任只能正配）")
	}
	if err := validateSpouseSortOrder(db, 1, 0, "正配", 1); err != nil {
		t.Errorf("新增正配填第 1 任应合法，got %v", err)
	}
	if err := validateSpouseSortOrder(db, 1, 0, "正配", 2); err != nil {
		t.Errorf("新增正配填第 2 任应合法（允许多个正配，正配区块 1~2），got %v", err)
	}
	if err := validateSpouseSortOrder(db, 1, 0, "正配", 3); err == nil {
		t.Errorf("新增正配填第 3 任应报错（不能排到继配之前）")
	}
	if err := validateSpouseSortOrder(db, 1, 0, "侧室", 4); err != nil {
		t.Errorf("新增侧室填 4（侧室区块 4~4）应合法，got %v", err)
	}
	if err := validateSpouseSortOrder(db, 1, 0, "侧室", 2); err == nil {
		t.Errorf("新增侧室填第 2 任应报错（不能排到继配之前）")
	}

	// 编辑：B（继配）填 1 被拒，填 2 允许
	if err := validateSpouseSortOrder(db, 1, 2, "继配", 1); err == nil {
		t.Errorf("编辑继配填第 1 任应报错")
	}
	if err := validateSpouseSortOrder(db, 1, 2, "继配", 2); err != nil {
		t.Errorf("编辑继配填 2 应合法，got %v", err)
	}
	if err := validateSpouseSortOrder(db, 1, 2, "继配", 3); err != nil {
		t.Errorf("编辑继配填 3（继配区块 2~3）应合法，got %v", err)
	}
	if err := validateSpouseSortOrder(db, 1, 2, "继配", 4); err == nil {
		t.Errorf("编辑继配填 4（超过现有 3 位）应报错")
	}
	// 正配不能往后越过继配
	if err := validateSpouseSortOrder(db, 1, 1, "正配", 2); err == nil {
		t.Errorf("编辑正配填 2（正配区块 1~1）应报错")
	}

	// 改名分：B 继配→正配，填 2（正配区块 1~2）允许、填 3 报错
	if err := validateSpouseSortOrder(db, 1, 2, "正配", 2); err != nil {
		t.Errorf("B 改成正配并保持第 2 任应合法，got %v", err)
	}
	if err := validateSpouseSortOrder(db, 1, 2, "正配", 3); err == nil {
		t.Errorf("B 改成正配填 3 应报错（正配区块 1~2）")
	}
	if err := validateSpouseSortOrder(db, 1, 2, "正配", 1); err != nil {
		t.Errorf("B 改成正配填 1 应合法（允许多个正配按 sort_order 排），got %v", err)
	}

	// 老数据兼容：成员 3 只有一位继配、原本就是第 1 任 → 只改其它字段保持原值不应被拦
	addTestSpouse(t, db, 20, 3, "继配", 1)
	if err := validateSpouseSortOrder(db, 3, 20, "继配", 1); err != nil {
		t.Errorf("老数据唯一继配原本第 1 任，保持原值应放行，got %v", err)
	}
	// 但把它改成侧室（名分变了、婚次仍是 1）应被拦
	if err := validateSpouseSortOrder(db, 3, 20, "侧室", 1); err == nil {
		t.Errorf("唯一继配改成侧室仍填第 1 任应报错")
	}
}

// 断言：把继配婚次填 1 被拦时，前后端都在写库前返回；这里走真实 handler（Create / Update），
// 期望 400 + 中文提示，且 spouses 表的 type / sort_order 逐行保持不变（包括草稿分支之前也不落库）。
func TestSpouseSortOrderRejectedBeforeAnyWrite(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := openSpouseOrderTestDB(t)
	addTestSpouse(t, db, 1, 1, "正配", 1)
	addTestSpouse(t, db, 2, 1, "继配", 2)

	snapshot := func() string {
		rows, err := db.Query(`SELECT id || ':' || member_id || ':' || type || ':' || sort_order FROM spouses ORDER BY id`)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var b strings.Builder
		for rows.Next() {
			var s string
			if err := rows.Scan(&s); err != nil {
				t.Fatal(err)
			}
			b.WriteString(s + "\n")
		}
		return b.String()
	}
	before := snapshot()

	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("role", RoleSuperAdmin)
		c.Set("user_id", 1)
		c.Set("username", "tester")
		c.Next()
	})
	h := &SpouseHandler{DB: db}
	r.POST("/api/spouses", h.Create)
	r.PUT("/api/spouses/:id", h.Update)

	cases := []struct {
		name, method, path, body string
	}{
		{"新增继配填第 1 任", http.MethodPost, "/api/spouses",
			`{"member_id":1,"surname":"王","given_name":"某","type":"继配","sort_order":1}`},
		{"编辑继配填第 1 任", http.MethodPut, "/api/spouses/2",
			`{"member_id":1,"surname":"孙","given_name":"某","type":"继配","sort_order":1}`},
	}
	for _, tc := range cases {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(w, req)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("%s：状态码 = %d，want 400（body=%s）", tc.name, w.Code, w.Body.String())
		}
		var resp map[string]interface{}
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatalf("%s：响应不是 JSON：%v", tc.name, err)
		}
		msg, _ := resp["error"].(string)
		if !strings.Contains(msg, "第 1 任只能由正配担任") || !strings.Contains(msg, "要排到第一，请先把名分改为正配") {
			t.Fatalf("%s：提示不对：%q", tc.name, msg)
		}
	}
	if after := snapshot(); after != before {
		t.Fatalf("被拦后数据被改动！\nbefore=%q\nafter =%q", before, after)
	}
}
