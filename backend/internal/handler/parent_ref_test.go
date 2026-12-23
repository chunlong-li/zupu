package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

// seedParentRefFamily 造一家人（2026-12-24 父母字段规范化回归）：
//
//	1 李祖父（男，第1世）
//	2 李母（女，第2世，父=1，无配偶）
//	3 李女（女，第3世）—— 历史脏数据：father_id 指向女性 2
//	4 李子（男，第3世）—— 新数据：mother_id=2，father_id=0
//	5 李旧（男，第3世）—— 有 mother_spouse_id 的历史数据：不自动迁移，只标记
func seedParentRefFamily(t *testing.T, h *MemberHandler) {
	t.Helper()
	mustExec(t, h.DB, `INSERT INTO members (id, generation, surname, given_name, name, gender, father_id, mother_id, mother_spouse_id, record_type, clan_type) VALUES
		(1, 1, '李', '祖父', '李祖父', 1, 0, 0, 0, '内纪', '本生'),
		(2, 2, '李', '母', '李母', 2, 1, 0, 0, '内纪', '本生'),
		(3, 3, '李', '女', '李女', 2, 2, 0, 0, '内纪', '本生'),
		(4, 3, '李', '子', '李子', 1, 0, 2, 0, '内纪', '本生'),
		(5, 3, '李', '旧', '李旧', 1, 2, 0, 99, '内纪', '本生')`)
}

func findMember(list []Member, id int64) *Member {
	for i := range list {
		if list[i].ID == id {
			return &list[i]
		}
	}
	return nil
}

// 读接口：father_id 指向女性且无母记录 → 响应按生母返回（不改库）
func TestReadParentRefFixKeepsDBUnchanged(t *testing.T) {
	h, database := newGenerationTestEnv(t)
	seedParentRefFamily(t, h)

	// GET /api/members
	w := callHandler(h.List, httptest.NewRequest(http.MethodGet, "/api/members", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("List 状态码 = %d body=%s", w.Code, w.Body.String())
	}
	var list []Member
	if err := json.Unmarshal(w.Body.Bytes(), &list); err != nil {
		t.Fatalf("List 解码失败: %v", err)
	}
	m3 := findMember(list, 3)
	if m3 == nil {
		t.Fatal("List 缺少成员 3")
	}
	if m3.FatherID != 0 || m3.MotherID != 2 || !m3.ParentRefFixed {
		t.Fatalf("List 成员3 father=%d mother=%d fixed=%v，want 0/2/true", m3.FatherID, m3.MotherID, m3.ParentRefFixed)
	}
	// 有 mother_spouse_id 的历史数据：不改字段，只标记
	m5 := findMember(list, 5)
	if m5 == nil {
		t.Fatal("List 缺少成员 5")
	}
	if m5.FatherID != 2 || m5.MotherID != 0 || !m5.FatherRefIsFemale {
		t.Fatalf("List 成员5 father=%d mother=%d flag=%v，want 2/0/true", m5.FatherID, m5.MotherID, m5.FatherRefIsFemale)
	}
	// 新数据 mother_id=2 原样
	m4 := findMember(list, 4)
	if m4 == nil || m4.FatherID != 0 || m4.MotherID != 2 {
		t.Fatalf("List 成员4 = %+v", m4)
	}
	// 库里不能改
	var fatherID, motherID int64
	if err := database.QueryRow(`SELECT father_id, mother_id FROM members WHERE id=3`).Scan(&fatherID, &motherID); err != nil {
		t.Fatal(err)
	}
	if fatherID != 2 || motherID != 0 {
		t.Fatalf("读接口不应改库：DB father=%d mother=%d，want 2/0", fatherID, motherID)
	}

	// GET /api/members/3
	w = callHandlerWithParams(h.Get, httptest.NewRequest(http.MethodGet, "/api/members/3", nil), gin.Params{{Key: "id", Value: "3"}})
	var got Member
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatalf("Get 解码失败: %v", err)
	}
	if got.FatherID != 0 || got.MotherID != 2 || !got.ParentRefFixed {
		t.Fatalf("Get 成员3 father=%d mother=%d fixed=%v", got.FatherID, got.MotherID, got.ParentRefFixed)
	}

	// GET /api/members/3/detail
	w = callHandlerWithParams(h.GetWithSpouses, httptest.NewRequest(http.MethodGet, "/api/members/3/detail", nil), gin.Params{{Key: "id", Value: "3"}})
	var detail MemberWithSpouses
	if err := json.Unmarshal(w.Body.Bytes(), &detail); err != nil {
		t.Fatalf("detail 解码失败: %v", err)
	}
	if detail.FatherID != 0 || detail.MotherID != 2 || !detail.ParentRefFixed {
		t.Fatalf("detail 成员3 father=%d mother=%d fixed=%v", detail.FatherID, detail.MotherID, detail.ParentRefFixed)
	}

	// GET /api/members/with-spouses
	w = callHandler(h.ListWithSpouses, httptest.NewRequest(http.MethodGet, "/api/members/with-spouses", nil))
	var withSpouses []MemberWithSpouseList
	if err := json.Unmarshal(w.Body.Bytes(), &withSpouses); err != nil {
		t.Fatalf("with-spouses 解码失败: %v", err)
	}
	found3 := false
	for _, m := range withSpouses {
		if m.ID == 3 {
			found3 = true
			if m.FatherID != 0 || m.MotherID != 2 || !m.ParentRefFixed {
				t.Fatalf("with-spouses 成员3 father=%d mother=%d fixed=%v", m.FatherID, m.MotherID, m.ParentRefFixed)
			}
		}
	}
	if !found3 {
		t.Fatal("with-spouses 缺少成员 3")
	}

	// GET /api/members/2/children：father_id 命中 + mother_id 命中都要返回
	w = callHandlerWithParams(h.Children, httptest.NewRequest(http.MethodGet, "/api/members/2/children", nil), gin.Params{{Key: "id", Value: "2"}})
	var children []Member
	if err := json.Unmarshal(w.Body.Bytes(), &children); err != nil {
		t.Fatalf("children 解码失败: %v", err)
	}
	ids := map[int64]bool{}
	for _, c := range children {
		ids[c.ID] = true
	}
	if !ids[3] || !ids[4] {
		t.Fatalf("children 应含 3(脏数据 father_id) 与 4(mother_id)，实际 %v", ids)
	}
	if c3 := findMember(children, 3); c3 == nil || c3.FatherID != 0 || c3.MotherID != 2 {
		t.Fatalf("children 成员3 未规范化: %+v", c3)
	}
}

// 亲属索引：女性在 father_id 时不能当父亲，按母亲处理
func TestKinIndexParentRefFix(t *testing.T) {
	h, _ := newGenerationTestEnv(t)
	seedParentRefFamily(t, h)
	idx := buildKinIndex(h.DB)
	n3 := idx.members[3]
	if n3 == nil {
		t.Fatal("索引缺成员 3")
	}
	if f := idx.fatherOf(n3); f != nil {
		t.Fatalf("fatherOf(3) 不应是女性成员，实际 id=%d gender=%d", f.id, f.gender)
	}
	if m := idx.motherOf(n3); m == nil || m.id != 2 {
		t.Fatalf("motherOf(3) 应为 2，实际 %+v", m)
	}
	// 新数据：mother_id=2
	if m := idx.motherOf(idx.members[4]); m == nil || m.id != 2 {
		t.Fatalf("motherOf(4) 应为 2，实际 %+v", m)
	}
	// 有 mother_spouse_id 的历史数据（成员5）：父亲不能是女性，母亲取 mother_spouse_id
	if f := idx.fatherOf(idx.members[5]); f != nil {
		t.Fatalf("fatherOf(5) 不应是女性成员，实际 id=%d", f.id)
	}
	if idx.children[2] == nil {
		t.Fatal("children[2] 应含子女")
	}
}

// 写接口：旧前端仍把女性写进 father_id → 落库前规整为 mother_id；有配偶语境保持不变
func TestWriteParentRefNormalizesFemaleFather(t *testing.T) {
	h, database := newGenerationTestEnv(t)
	mustExec(t, database, `INSERT INTO members (id, generation, surname, given_name, name, gender, father_id, record_type, clan_type) VALUES
		(1, 1, '李', '祖父', '李祖父', 1, 0, '内纪', '本生'),
		(2, 2, '李', '母', '李母', 2, 1, '内纪', '本生'),
		(3, 3, '李', '女', '李女', 2, 0, '内纪', '本生')`)
	r := newGenerationRouter(h)

	// PUT： father_id=2（女性）→ mother_id=2
	w := doMemberJSON(t, r, http.MethodPut, "/api/members/3", `{"id":3,"generation":3,"surname":"李","given_name":"女","name":"李女","gender":2,"father_id":2,"mother_id":0,"mother_spouse_id":0,"record_type":"内纪","clan_type":"本生"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("PUT 状态码 = %d body=%s", w.Code, w.Body.String())
	}
	var resp Member
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("PUT 响应解码失败: %v", err)
	}
	if resp.FatherID != 0 || resp.MotherID != 2 {
		t.Fatalf("PUT 响应 father=%d mother=%d，want 0/2", resp.FatherID, resp.MotherID)
	}
	var fatherID, motherID int64
	if err := database.QueryRow(`SELECT father_id, mother_id FROM members WHERE id=3`).Scan(&fatherID, &motherID); err != nil {
		t.Fatal(err)
	}
	if fatherID != 0 || motherID != 2 {
		t.Fatalf("PUT 落库 father=%d mother=%d，want 0/2", fatherID, motherID)
	}

	// POST： father_id=2（女性）→ mother_id=2
	w = doMemberJSON(t, r, http.MethodPost, "/api/members", `{"generation":3,"surname":"李","given_name":"子","name":"李子","gender":1,"father_id":2,"mother_id":0,"mother_spouse_id":0,"record_type":"内纪","clan_type":"本生"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("POST 状态码 = %d body=%s", w.Code, w.Body.String())
	}
	var created Member
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil {
		t.Fatalf("POST 响应解码失败: %v", err)
	}
	if created.FatherID != 0 || created.MotherID != 2 {
		t.Fatalf("POST 响应 father=%d mother=%d，want 0/2", created.FatherID, created.MotherID)
	}
	if err := database.QueryRow(`SELECT father_id, mother_id FROM members WHERE id=?`, created.ID).Scan(&fatherID, &motherID); err != nil {
		t.Fatal(err)
	}
	if fatherID != 0 || motherID != 2 {
		t.Fatalf("POST 落库 father=%d mother=%d，want 0/2", fatherID, motherID)
	}

	// 有配偶时的既有行为不变：father_id=2 + mother_spouse_id=55 原样保留
	w = doMemberJSON(t, r, http.MethodPut, "/api/members/3", `{"id":3,"generation":3,"surname":"李","given_name":"女","name":"李女","gender":2,"father_id":2,"mother_id":0,"mother_spouse_id":55,"record_type":"内纪","clan_type":"本生"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("PUT(有配偶) 状态码 = %d body=%s", w.Code, w.Body.String())
	}
	if err := database.QueryRow(`SELECT father_id, mother_spouse_id FROM members WHERE id=3`).Scan(&fatherID, &motherID); err != nil {
		t.Fatal(err)
	}
	if fatherID != 2 || motherID != 55 {
		t.Fatalf("有配偶时不应改写 father_id/mother_spouse_id：got father=%d mother_spouse=%d", fatherID, motherID)
	}
}

// 行传：女性成员名下的子女（mother_id）也要挂在她名下，旧数据（father_id 指向女性）同理
func TestChuiZhuMountsChildrenUnderMother(t *testing.T) {
	h, _ := newGenerationTestEnv(t)
	seedParentRefFamily(t, h)
	w := callHandler(h.ListChuiZhu, httptest.NewRequest(http.MethodGet, "/api/members/chuizhu", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("ListChuiZhu 状态码 = %d body=%s", w.Code, w.Body.String())
	}
	var resp ChuiZhuResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("ListChuiZhu 解码失败: %v", err)
	}
	found := map[int64]ChuiZhuMember{}
	for _, pg := range resp.Pages {
		for _, gen := range pg.Generations {
			for _, m := range gen.Members {
				found[m.ID] = m
			}
		}
	}
	for _, id := range []int64{2, 3, 4, 5} {
		if _, ok := found[id]; !ok {
			t.Fatalf("行传缺成员 %d（应挂在母亲 2 名下）：found=%v", id, keysOfChuiZhu(found))
		}
	}
	if m2, ok := found[2]; ok && !strings.Contains(m2.Children, "生子") {
		t.Fatalf("母亲 2 应列出名下子女（生子N），实际 children=%q", m2.Children)
	}
}

func keysOfChuiZhu(m map[int64]ChuiZhuMember) []int64 {
	out := make([]int64, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
