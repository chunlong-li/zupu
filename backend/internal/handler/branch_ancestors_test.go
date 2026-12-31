package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

// 房支世系图补直系祖先链（虚构数据）：
// 始祖1 → 祖2（另有旁支子3）→ 父4 → 支根5（房支10）→ 子6（房支10）；
// 旁支子3 的后代7 不应被带进来；祖先只带 1、2、4 单线。
func TestComputeDirectAncestors(t *testing.T) {
	persons := map[int64]*ancestorPerson{}
	add := func(id, father, mother, gender int64, clan string) {
		persons[id] = &ancestorPerson{id: id, fatherID: father, motherID: mother, gender: gender, clanType: clan}
	}
	add(1, 0, 0, 1, "本生")
	add(2, 1, 0, 1, "本生")
	add(3, 2, 0, 1, "本生") // 祖2 的旁支子
	add(4, 2, 0, 1, "本生")
	add(5, 4, 0, 1, "本生") // 支根（房支内）
	add(6, 5, 0, 1, "本生") // 房支内
	add(7, 3, 0, 1, "本生") // 旁支后代
	scope := map[int64]bool{5: true, 6: true}
	got := computeDirectAncestors(persons, nil, nil, scope, true, true)
	want := map[int64]bool{1: true, 2: true, 4: true}
	if len(got) != len(want) {
		t.Fatalf("ancestors=%v want %v", got, want)
	}
	for id := range want {
		if !got[id] {
			t.Fatalf("缺直系祖先 %d，got %v", id, got)
		}
	}
	if got[3] || got[7] {
		t.Fatalf("不应带祖先的其他子孙: %v", got)
	}
}

// 过继沿嗣父上行、入赘沿岳父上行、防环截断（虚构数据）。
func TestComputeDirectAncestorsAdoptRuzhuiCycle(t *testing.T) {
	persons := map[int64]*ancestorPerson{}
	add := func(id, father, mother, gender int64, clan string) {
		persons[id] = &ancestorPerson{id: id, fatherID: father, motherID: mother, gender: gender, clanType: clan}
	}
	// 过继：生父20→子21（房支内），嗣父22（其父23）；双挂开沿嗣父链 22、23
	add(20, 0, 0, 1, "本生")
	add(21, 20, 0, 1, "嗣子")
	add(22, 23, 0, 1, "本生")
	add(23, 0, 0, 1, "本生")
	adoptions := map[int64][]ancestorAdoption{21: {{fatherID: 22, kind: "嗣父"}}}
	got := computeDirectAncestors(persons, adoptions, nil, map[int64]bool{21: true}, true, true)
	if !got[22] || !got[23] || got[20] {
		t.Fatalf("过继应沿嗣父上行: %v", got)
	}
	// 双挂关：沿生父
	got = computeDirectAncestors(persons, adoptions, nil, map[int64]bool{21: true}, false, true)
	if !got[20] || got[22] {
		t.Fatalf("双挂关应沿生父上行: %v", got)
	}
	// 入赘：女婿30（房支内，无生父，标入赘）妻31（岳父32←祖33），子34 母31
	add(30, 0, 0, 1, "入赘")
	add(31, 32, 0, 2, "本生")
	add(32, 33, 0, 1, "本生")
	add(33, 0, 0, 1, "本生")
	add(34, 30, 31, 1, "本生")
	got = computeDirectAncestors(persons, nil, nil, map[int64]bool{30: true, 34: true}, true, true)
	if !got[32] || !got[33] || got[31] {
		t.Fatalf("入赘应沿岳父上行且不带妻: %v", got)
	}
	// 防环：40 父41、41 父40
	add(40, 41, 0, 1, "本生")
	add(41, 40, 0, 1, "本生")
	got = computeDirectAncestors(persons, nil, nil, map[int64]bool{40: true}, true, true)
	if !got[41] || len(got) != 1 {
		t.Fatalf("成环应截断: %v", got)
	}
}

// 接口层：include_ancestors=1 时 with-spouses/chuizhu 带祖先且标 direct_ancestor；
// 不传参数时仍只返回房支内（管理视图不受影响）。虚构数据。
func TestBranchAncestorsAPI(t *testing.T) {
	h, database := newGenerationTestEnv(t)
	mustExec(t, database, `INSERT INTO branches (id, name, parent_id, path) VALUES (10, '某支', 0, '10')`)
	mustExec(t, database, `INSERT INTO members (id, generation, surname, given_name, name, gender, father_id, branch_id, record_type, clan_type) VALUES
		(1, 1, '某', '始祖', '某始祖', 1, 0, 0, '内纪', '本生'),
		(2, 2, '某', '祖甲', '某祖甲', 1, 1, 0, '内纪', '本生'),
		(3, 2, '某', '旁甲', '某旁甲', 1, 1, 0, '内纪', '本生'),
		(4, 3, '某', '父甲', '某父甲', 1, 2, 0, '内纪', '本生'),
		(5, 4, '某', '支根', '某支根', 1, 4, 10, '内纪', '本生'),
		(6, 5, '某', '子甲', '某子甲', 1, 5, 10, '内纪', '本生')`)
	// 支根配偶标记型已故：垂珠配偶括注不应出现「卒」，生卒不写「卒失考」
	mustExec(t, database, `INSERT INTO spouses (id, member_id, surname, name, type, death_era) VALUES (11, 5, '王', '王氏', '正配', '已故')`)

	// 不带参数：只有房支内 2 人
	w := callHandler(h.ListWithSpouses, httptest.NewRequest(http.MethodGet, "/api/members/with-spouses?branch_id=10&include_children=1", nil))
	var list []MemberWithSpouseList
	if err := json.Unmarshal(w.Body.Bytes(), &list); err != nil {
		t.Fatalf("解析失败: %v %s", err, w.Body.String())
	}
	if len(list) != 2 {
		t.Fatalf("不带 include_ancestors 应只有房支内2人，got %d", len(list))
	}

	// 带参数：2 房支内 + 3 直系祖先（1/2/4），旁支3 不带
	w = callHandler(h.ListWithSpouses, httptest.NewRequest(http.MethodGet, "/api/members/with-spouses?branch_id=10&include_children=1&include_ancestors=1", nil))
	list = nil
	if err := json.Unmarshal(w.Body.Bytes(), &list); err != nil {
		t.Fatalf("解析失败: %v %s", err, w.Body.String())
	}
	anc := map[int64]bool{}
	for _, m := range list {
		if m.DirectAncestor {
			anc[m.ID] = true
		}
		if m.ID == 3 {
			t.Fatalf("旁支不应被带入")
		}
	}
	if len(list) != 5 || !anc[1] || !anc[2] || !anc[4] || anc[5] || anc[6] {
		t.Fatalf("with-spouses 祖先链不对: total=%d anc=%v", len(list), anc)
	}

	// 垂珠：祖先链单线入页，关系格标直系祖先（始祖保留）
	w = callHandler(h.ListChuiZhu, httptest.NewRequest(http.MethodGet, "/api/members/chuizhu?branch_id=10&include_children=1&include_ancestors=1", nil))
	var resp ChuiZhuResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("chuizhu 解析失败: %v %s", err, w.Body.String())
	}
	seen := map[int64]ChuiZhuMember{}
	for _, pg := range resp.Pages {
		for _, g := range pg.Generations {
			for _, m := range g.Members {
				seen[m.ID] = m
			}
		}
	}
	for _, id := range []int64{1, 2, 4, 5, 6} {
		if _, ok := seen[id]; !ok {
			t.Fatalf("垂珠缺成员 %d，seen=%v", id, seen)
		}
	}
	if _, ok := seen[3]; ok {
		t.Fatalf("垂珠不应带旁支")
	}
	if seen[1].Rel != "始祖" || !seen[1].DirectAncestor {
		t.Fatalf("始祖标注不对: %+v", seen[1])
	}
	if seen[2].Rel != "直系祖先" || seen[4].Rel != "直系祖先" {
		t.Fatalf("直系祖先关系格不对: 2=%q 4=%q", seen[2].Rel, seen[4].Rel)
	}
}
