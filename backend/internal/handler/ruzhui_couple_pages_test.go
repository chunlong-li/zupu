package handler

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

// 李乙夫/某甲妻/嗣女形态（2026-12-27 21:31 实测）：入赘夫妻双方配偶列
// 各建一条配偶记录（836 李乙夫记在某甲妻名下、837 某甲妻记在李乙夫名下，
// 均已关联本人成员）；嗣女为兄之女遗继，过继只挂嗣父李乙夫一侧、
// 母亲未记。四页（两成员页+两配偶页）信息应一致：
//   - 李乙夫成员页配偶栏有妻子某甲妻（去重一条、对方成员 id）；
//   - 某甲妻成员页配偶栏有丈夫李乙夫；曾用名「某某甲妻」artifact 不显示；
//   - 两人子女栏都含李子丁（亲生）+某嗣女（嗣女，母亲标嗣母某甲妻非生母）；
//   - 两配偶页子女都含嗣女（嗣女）；某甲妻配偶页带本人父母某父/赵氏。
func TestRuzhuiCouplePagesConsistent(t *testing.T) {
	h, database := newGenerationTestEnv(t)
	mustExec(t, database, `INSERT INTO members
		(id, generation, surname, given_name, name, gender, father_id, mother_id, mother_spouse_id, record_type, clan_type, former_name) VALUES
		(1100, 21, '张', '父', '某父', 1, 0, 0, 0, '内纪', '本生', ''),
		(1138, 22, '某', '甲妻', '某甲妻', 2, 1100, 0, 0, '内纪', '本生', '某某甲妻'),
		(1139, 22, '李', '乙夫', '李乙夫', 1, 0, 0, 0, '内纪', '入赘', ''),
		(1141, 22, '张', '兄', '某兄', 1, 1100, 0, 0, '内纪', '本生', ''),
		(1264, 23, '张', '嗣女', '某嗣女', 2, 1141, 0, 0, '内纪', '嗣子', ''),
		(1265, 23, '李', '子丁', '李子丁', 1, 1139, 1138, 0, '内纪', '本生', '')`)
	mustExec(t, database, `INSERT INTO spouses (id, member_id, surname, given_name, name, type, sort_order, linked_member_id) VALUES
		(800, 1100, '赵', '氏', '赵氏', '正配', 1, 0),
		(836, 1138, '李', '乙夫', '李乙夫', '正配', 1, 1139),
		(837, 1139, '某', '甲妻', '某甲妻', '正配', 1, 1138)`)
	// 过继只挂嗣父一侧，母亲未记（不走 saveAdoptions 的自动匹配，复现实测形态）
	mustExec(t, database, `INSERT INTO member_adoptions (member_id, father_id, kind, mother_id, mother_spouse_id)
		VALUES (1264, 1139, '嗣父', 0, 0)`)

	detail := func(id int64) MemberWithSpouses {
		t.Helper()
		w := callHandlerWithParams(h.GetWithSpouses,
			httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/members/%d/detail", id), nil),
			gin.Params{{Key: "id", Value: fmt.Sprint(id)}})
		var resp MemberWithSpouses
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatalf("detail(%d) 解析失败: %v body=%s", id, err, w.Body.String())
		}
		return resp
	}
	childrenOf := func(id int64) map[int64]Member {
		t.Helper()
		w := callHandlerWithParams(h.Children,
			httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/members/%d/children", id), nil),
			gin.Params{{Key: "id", Value: fmt.Sprint(id)}})
		var children []Member
		if err := json.Unmarshal(w.Body.Bytes(), &children); err != nil {
			t.Fatalf("children(%d) 解析失败: %v body=%s", id, err, w.Body.String())
		}
		out := map[int64]Member{}
		for _, ch := range children {
			out[ch.ID] = ch
		}
		return out
	}

	// 李乙夫成员页：配偶去重一条，妻子某甲妻、对方成员 1138
	d := detail(1139)
	if len(d.Spouses) != 1 || d.Spouses[0].PartnerMemberID != 1138 || d.Spouses[0].PartnerName != "某甲妻" {
		t.Fatalf("李乙夫配偶栏应去重为妻子某甲妻一条: %+v", d.Spouses)
	}
	// 某甲妻成员页：丈夫李乙夫一条；曾用名 artifact 不显示
	d = detail(1138)
	if len(d.Spouses) != 1 || d.Spouses[0].PartnerMemberID != 1139 || d.Spouses[0].PartnerName != "李乙夫" {
		t.Fatalf("某甲妻配偶栏应为丈夫李乙夫一条: %+v", d.Spouses)
	}
	if d.FormerName != "" {
		t.Fatalf("曾用名「某某甲妻」是导入重复 artifact，不应显示: %q", d.FormerName)
	}

	// 两人子女栏一致：李子丁亲生 + 嗣女嗣女，嗣女母亲标嗣母某甲妻（非生母）
	for _, id := range []int64{1139, 1138} {
		kids := childrenOf(id)
		if len(kids) != 2 {
			t.Fatalf("成员 %d 子女应为李子丁+嗣女两人: %+v", id, kids)
		}
		my := kids[1264]
		wantKind := "嗣父"
		if id == 1138 {
			wantKind = "嗣母"
		}
		if my.ChildAdoptKind != wantKind {
			t.Fatalf("成员 %d 页嗣女应标 %s: %+v", id, wantKind, my)
		}
		if my.ChildMotherLabel != "嗣母" || my.ChildMotherID != 1138 || my.ChildMotherName != "某甲妻" {
			t.Fatalf("成员 %d 页嗣女母亲应标嗣母某甲妻: label=%q id=%d name=%q",
				id, my.ChildMotherLabel, my.ChildMotherID, my.ChildMotherName)
		}
		if kids[1265].ChildMotherLabel != "生母" || kids[1265].ChildMotherID != 1138 {
			t.Fatalf("成员 %d 页李子丁母亲应标生母某甲妻: %+v", id, kids[1265])
		}
	}

	// 两配偶页：子女都含嗣女嗣女；某甲妻页带本人父母
	sh := &SpouseHandler{DB: database}
	spouseDetail := func(id int64) spouseDetailResponse {
		t.Helper()
		w := callHandlerWithParams(sh.Get,
			httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/spouses/%d", id), nil),
			gin.Params{{Key: "id", Value: fmt.Sprint(id)}})
		var resp spouseDetailResponse
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatalf("spouse(%d) 解析失败: %v body=%s", id, err, w.Body.String())
		}
		return resp
	}
	for _, sid := range []int64{836, 837} {
		r := spouseDetail(sid)
		found := false
		for _, ch := range r.Children {
			if ch.ID == 1264 && ch.AdoptKind != "" {
				found = true
			}
		}
		if !found || len(r.Children) != 2 {
			t.Fatalf("配偶页 %d 子女应含李子丁+嗣女嗣女: %+v", sid, r.Children)
		}
	}
	r := spouseDetail(837)
	if len(r.LinkedParents) != 2 || r.LinkedParents[0].Name != "某父" || r.LinkedParents[0].Label != "父亲" ||
		r.LinkedParents[1].Name != "赵氏" || r.LinkedParents[1].Label != "母亲" {
		t.Fatalf("某甲妻配偶页应带本人父母某父/赵氏: %+v", r.LinkedParents)
	}
	if len(r.LinkedSiblings) != 1 || r.LinkedSiblings[0].Name != "某兄" {
		t.Fatalf("某甲妻配偶页应带兄弟某兄: %+v", r.LinkedSiblings)
	}
}
