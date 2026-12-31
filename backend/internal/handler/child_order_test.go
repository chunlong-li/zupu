package handler

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func childIDs(list []Member) []int64 {
	ids := []int64{}
	for _, m := range list {
		ids = append(ids, m.ID)
	}
	return ids
}

func equalIDs(a, b []int64) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestChildrenSeniorityOrder(t *testing.T) {
	h, database := newGenerationTestEnv(t)
	// 虚构：父1；子2长子(无生年) 子3次子(1990) 女4(1988) 女5长女(无生年)
	// 自动：出生混排骨架 女4(1988) 子3(1990) 无生年按id 子2 女5；
	// 同性rank校正：子位[子3,子2]→[子2,子3]，女位[女4,女5]→[女5,女4]
	// 结果 [5,2,3,4]（长女、长子、次子、次女）——男女混排、rank 只校正同性。
	mustExec(t, database, `INSERT INTO members (id, generation, surname, given_name, name, gender, father_id, rank, birth_gregorian, record_type, clan_type) VALUES
		(1, 20, '某', '父甲', '某父甲', 1, 0, '', '', '内纪', '本生'),
		(2, 21, '某', '长子甲', '某长子甲', 1, 1, '长子', '', '内纪', '本生'),
		(3, 21, '某', '次子甲', '某次子甲', 1, 1, '次子', '1990', '内纪', '本生'),
		(4, 21, '某', '次女甲', '某次女甲', 2, 1, '次女', '1988', '内纪', '本生'),
		(5, 21, '某', '长女甲', '某长女甲', 2, 1, '长女', '', '内纪', '本生'),
		(6, 21, '某', '外人甲', '某外人甲', 1, 0, '', '', '内纪', '本生')`)
	children, err := childrenOf(database, 1)
	if err != nil {
		t.Fatal(err)
	}
	if got := childIDs(children); !equalIDs(got, []int64{5, 2, 3, 4}) {
		t.Fatalf("自动长幼=%v want [5 2 3 4]", got)
	}

	// 手动保存 [3,2,5,4]
	body := bytes.NewBufferString(`{"child_ids":[3,2,5,4]}`)
	w := callHandlerWithParams(h.SaveChildrenOrder, httptest.NewRequest(http.MethodPut, "/x", body), gin.Params{{Key: "id", Value: "1"}})
	if w.Code != http.StatusOK {
		t.Fatalf("保存手动序 code=%d body=%s", w.Code, w.Body.String())
	}
	children, _ = childrenOf(database, 1)
	if got := childIDs(children); !equalIDs(got, []int64{3, 2, 5, 4}) {
		t.Fatalf("手动序=%v want [3 2 5 4]", got)
	}

	// 新子女7无手动记录：接在手动组之后
	mustExec(t, database, `INSERT INTO members (id, generation, surname, given_name, name, gender, father_id, rank, record_type, clan_type)
		VALUES (7, 21, '某', '幼子甲', '某幼子甲', 1, 1, '三子', '内纪', '本生')`)
	children, _ = childrenOf(database, 1)
	if got := childIDs(children); !equalIDs(got, []int64{3, 2, 5, 4, 7}) {
		t.Fatalf("新子女接后=%v want [3 2 5 4 7]", got)
	}

	// 非法 child_id（外人6）拒绝且原序不变
	body = bytes.NewBufferString(`{"child_ids":[3,6]}`)
	w = callHandlerWithParams(h.SaveChildrenOrder, httptest.NewRequest(http.MethodPut, "/x", body), gin.Params{{Key: "id", Value: "1"}})
	if w.Code != http.StatusBadRequest {
		t.Fatalf("非法 child_id code=%d want 400", w.Code)
	}
	children, _ = childrenOf(database, 1)
	if got := childIDs(children); !equalIDs(got, []int64{3, 2, 5, 4, 7}) {
		t.Fatalf("拒绝后顺序被改=%v", got)
	}
	// 重复拒绝
	body = bytes.NewBufferString(`{"child_ids":[3,3]}`)
	w = callHandlerWithParams(h.SaveChildrenOrder, httptest.NewRequest(http.MethodPut, "/x", body), gin.Params{{Key: "id", Value: "1"}})
	if w.Code != http.StatusBadRequest {
		t.Fatalf("重复 child_id code=%d want 400", w.Code)
	}

	// 入赘女婿：女儿8招婿9，女婿排子女之后且不可入手动序
	mustExec(t, database, `INSERT INTO members (id, generation, surname, given_name, name, gender, father_id, mother_id, clan_type, record_type) VALUES
		(8, 21, '某', '招女甲', '某招女甲', 2, 1, 0, '本生', '内纪'),
		(9, 21, '王', '婿甲', '王婿甲', 1, 0, 0, '入赘', '内纪'),
		(10, 22, '王', '孙甲', '王孙甲', 1, 9, 8, '本生', '内纪')`)
	children, _ = childrenOf(database, 1)
	got := childIDs(children)
	if len(got) == 0 || got[len(got)-1] != 9 {
		t.Fatalf("入赘应排最后=%v", got)
	}
	for _, ch := range children {
		if ch.ID == 9 && ch.ChildAdoptKind != "入赘" {
			t.Fatalf("女婿标签=%q want 入赘", ch.ChildAdoptKind)
		}
	}
	body = bytes.NewBufferString(`{"child_ids":[3,9]}`)
	w = callHandlerWithParams(h.SaveChildrenOrder, httptest.NewRequest(http.MethodPut, "/x", body), gin.Params{{Key: "id", Value: "1"}})
	if w.Code != http.StatusBadRequest {
		t.Fatalf("入赘入手动序 code=%d want 400", w.Code)
	}

	// 成员列表带生父名下手动序（树图共用）
	w = callHandler(h.List, httptest.NewRequest(http.MethodGet, "/api/members", nil))
	var members []Member
	if err := json.Unmarshal(w.Body.Bytes(), &members); err != nil {
		t.Fatal(err)
	}
	for _, m := range members {
		if m.ID == 3 && (m.ChildSortOrder == nil || *m.ChildSortOrder != 0) {
			t.Fatalf("子3 child_sort_order=%v want 0", m.ChildSortOrder)
		}
		if m.ID == 7 && m.ChildSortOrder != nil {
			t.Fatalf("新子女不应有手动序=%v", *m.ChildSortOrder)
		}
	}
}

// child_sort_order 补齐 with-spouses 与 chuizhu（虚构数据）：
// 父1 子2长子/3次子/4三子，手动序保存 [4,2]（3 无手动序接后）。
// with-spouses 带序；垂珠后端排序手动优先且关系格随手动序（4 作长子）。
func TestChildSortOrderWithSpousesAndChuiZhu(t *testing.T) {
	h, database := newGenerationTestEnv(t)
	mustExec(t, database, `INSERT INTO members (id, generation, surname, given_name, name, gender, father_id, rank, record_type, clan_type) VALUES
		(1, 1, '某', '父甲', '某父甲', 1, 0, '', '内纪', '本生'),
		(2, 2, '某', '子甲', '某子甲', 1, 1, '长子', '内纪', '本生'),
		(3, 2, '某', '子乙', '某子乙', 1, 1, '次子', '内纪', '本生'),
		(4, 2, '某', '子丙', '某子丙', 1, 1, '三子', '内纪', '本生')`)
	ensureChildOrderTable(database)
	mustExec(t, database, `INSERT INTO member_child_order (parent_id, child_id, sort_order) VALUES (1, 4, 0), (1, 2, 1)`)

	w := callHandler(h.ListWithSpouses, httptest.NewRequest(http.MethodGet, "/api/members/with-spouses", nil))
	var list []MemberWithSpouseList
	if err := json.Unmarshal(w.Body.Bytes(), &list); err != nil {
		t.Fatalf("with-spouses 解析失败: %v %s", err, w.Body.String())
	}
	orders := map[int64]*int{}
	for _, m := range list {
		orders[m.ID] = m.ChildSortOrder
	}
	if orders[4] == nil || *orders[4] != 0 || orders[2] == nil || *orders[2] != 1 || orders[3] != nil {
		t.Fatalf("with-spouses child_sort_order 不对: 4=%v 2=%v 3=%v", orders[4], orders[2], orders[3])
	}

	w = callHandler(h.ListChuiZhu, httptest.NewRequest(http.MethodGet, "/api/members/chuizhu", nil))
	var resp ChuiZhuResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("chuizhu 解析失败: %v %s", err, w.Body.String())
	}
	var gen2 []ChuiZhuMember
	for _, pg := range resp.Pages {
		for _, g := range pg.Generations {
			if g.Gen == 2 {
				gen2 = append(gen2, g.Members...)
			}
		}
	}
	if len(gen2) != 3 || gen2[0].ID != 4 || gen2[1].ID != 2 || gen2[2].ID != 3 {
		t.Fatalf("垂珠手动序应为 [4 2 3]，got %+v", gen2)
	}
	if gen2[0].ChildSortOrder == nil || *gen2[0].ChildSortOrder != 0 ||
		gen2[1].ChildSortOrder == nil || *gen2[1].ChildSortOrder != 1 ||
		gen2[2].ChildSortOrder != nil {
		t.Fatalf("垂珠 child_sort_order 不对: %+v", gen2)
	}
	// 关系格随手动序：4 长子、2 次子、3 三子（父名 + 排行）
	wantRel := []string{"長子", "次子", "三子"} // 垂珠关系格用繁体長
	for i, m := range gen2 {
		if len(m.Rel) < len(wantRel[i]) || m.Rel[len(m.Rel)-len(wantRel[i]):] != wantRel[i] {
			t.Fatalf("垂珠关系格[%d]=%q want 以 %q 结尾", i, m.Rel, wantRel[i])
		}
	}
}

// 无生父、只挂生母的子女：手动序存生母上下文，with-spouses/chuizhu 都带出。
func TestChildSortOrderMotherOnly(t *testing.T) {
	h, database := newGenerationTestEnv(t)
	mustExec(t, database, `INSERT INTO members (id, generation, surname, given_name, name, gender, father_id, mother_id, rank, record_type, clan_type) VALUES
		(10, 1, '某', '母甲', '某母甲', 2, 0, 0, '', '内纪', '本生'),
		(11, 2, '某', '子甲', '某子甲', 1, 0, 10, '长子', '内纪', '本生'),
		(12, 2, '某', '子乙', '某子乙', 1, 0, 10, '次子', '内纪', '本生')`)
	ensureChildOrderTable(database)
	mustExec(t, database, `INSERT INTO member_child_order (parent_id, child_id, sort_order) VALUES (10, 12, 0), (10, 11, 1)`)

	w := callHandler(h.ListWithSpouses, httptest.NewRequest(http.MethodGet, "/api/members/with-spouses", nil))
	var list []MemberWithSpouseList
	if err := json.Unmarshal(w.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	orders := map[int64]*int{}
	for _, m := range list {
		orders[m.ID] = m.ChildSortOrder
	}
	if orders[12] == nil || *orders[12] != 0 || orders[11] == nil || *orders[11] != 1 {
		t.Fatalf("生母上下文 child_sort_order 不对: 12=%v 11=%v", orders[12], orders[11])
	}

	w = callHandler(h.ListChuiZhu, httptest.NewRequest(http.MethodGet, "/api/members/chuizhu", nil))
	var resp ChuiZhuResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	var gen2 []ChuiZhuMember
	for _, pg := range resp.Pages {
		for _, g := range pg.Generations {
			if g.Gen == 2 {
				gen2 = append(gen2, g.Members...)
			}
		}
	}
	if len(gen2) != 2 || gen2[0].ID != 12 || gen2[1].ID != 11 {
		t.Fatalf("垂珠生母挂靠手动序应为 [12 11]，got %+v", gen2)
	}
}

// 过继双上下文（虚构）：子2 生父1、嗣父3；嗣父页手动序 [4,2]、生父页 [2]。
// 垂珠本人挂嗣父取嗣父上下文序（1），生父下出继副本取生父上下文序（0）。
func TestChildSortOrderChuiZhuAdoptContexts(t *testing.T) {
	h, database := newGenerationTestEnv(t)
	mustExec(t, database, `INSERT INTO members (id, generation, surname, given_name, name, gender, father_id, rank, record_type, clan_type) VALUES
		(1, 1, '某', '生父甲', '某生父甲', 1, 0, '', '内纪', '本生'),
		(3, 1, '某', '嗣父甲', '某嗣父甲', 1, 0, '', '内纪', '本生'),
		(2, 2, '某', '子甲', '某子甲', 1, 1, '长子', '内纪', '嗣子'),
		(4, 2, '某', '子乙', '某子乙', 1, 3, '长子', '内纪', '本生')`)
	mustExec(t, database, `INSERT INTO member_adoptions (member_id, father_id, kind) VALUES (2, 3, '嗣父')`)
	ensureChildOrderTable(database)
	mustExec(t, database, `INSERT INTO member_child_order (parent_id, child_id, sort_order) VALUES (3, 4, 0), (3, 2, 1), (1, 2, 0)`)

	w := callHandler(h.ListChuiZhu, httptest.NewRequest(http.MethodGet, "/api/members/chuizhu", nil))
	var resp ChuiZhuResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	var self, outCopy *ChuiZhuMember
	for _, pg := range resp.Pages {
		for _, g := range pg.Generations {
			for i := range g.Members {
				m := &g.Members[i]
				if m.ID != 2 {
					continue
				}
				if m.OutCopy {
					outCopy = m
				} else {
					self = m
				}
			}
		}
	}
	if self == nil || outCopy == nil {
		t.Fatalf("垂珠应同时有本人与出继副本: self=%v out=%v", self, outCopy)
	}
	if self.ChildSortOrder == nil || *self.ChildSortOrder != 1 {
		t.Fatalf("本人应取嗣父上下文序 1，got %v", self.ChildSortOrder)
	}
	if outCopy.ChildSortOrder == nil || *outCopy.ChildSortOrder != 0 {
		t.Fatalf("出继副本应取生父上下文序 0，got %v", outCopy.ChildSortOrder)
	}
}
