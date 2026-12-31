package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// PR #8 后续：with-spouses 双向去重 + linked/partner + children_count。
// 同谱夫妻只记一侧时另一侧补派生记录（is_self_record）；两侧都记时不重复；
// 同一成员多条记录指向同一对方只留一条；子女数按配偶列表同一口径。

func TestListWithSpousesBidirectionalDedupLinkedPartnerChildrenCount(t *testing.T) {
	h, database := newGenerationTestEnv(t)
	mustExec(t, database, `INSERT INTO branches (id, name, parent_id, path, level) VALUES
		(1, '甲沟', 0, '1', 1), (2, '乙坡', 0, '2', 1)`)
	// 1 李甲夫 <-> 2 某甲妻：只在 1 名下记配偶（201），另有一条重复记录 205；
	// 子女 5（父母 1+2）、6（父 1 + mother_spouse_id=201）=> 子女数 2。
	// 3 李乙夫 <-> 4 王乙妻：两侧都记（202/203），子女 7 => 子女数 1，不派生。
	// 8 李丙夫 + 谱外配偶王氏（204，未关联），子女 9 未记生母、唯一配偶推定 => 1。
	mustExec(t, database, `INSERT INTO members
		(id, generation, surname, given_name, name, gender, father_id, mother_id, mother_spouse_id,
		 branch_id, branch, birth_gregorian, record_type, clan_type) VALUES
		(1, 10, '李', '甲夫', '李甲夫', 1, 0, 0, 0, 1, '甲沟', '1970-01-01', '内纪', '本生'),
		(2, 10, '某', '甲妻', '某甲妻', 2, 0, 0, 0, 2, '乙坡', '1972-01-01', '内纪', '本生'),
		(3, 10, '李', '乙夫', '李乙夫', 1, 0, 0, 0, 0, '', '1971-01-01', '内纪', '本生'),
		(4, 10, '王', '乙妻', '王乙妻', 2, 0, 0, 0, 0, '', '1973-01-01', '内纪', '本生'),
		(5, 11, '李', '甲子', '李甲子', 1, 1, 2, 0, 1, '甲沟', '', '内纪', '本生'),
		(6, 11, '李', '甲女', '李甲女', 2, 1, 0, 201, 1, '甲沟', '', '内纪', '本生'),
		(7, 11, '李', '乙子', '李乙子', 1, 3, 4, 0, 0, '', '', '内纪', '本生'),
		(8, 10, '李', '丙夫', '李丙夫', 1, 0, 0, 0, 0, '', '', '内纪', '本生'),
		(9, 11, '李', '丙子', '李丙子', 1, 8, 0, 0, 0, '', '', '内纪', '本生')`)
	mustExec(t, database, `INSERT INTO spouses
		(id, member_id, surname, given_name, name, type, sort_order, linked_member_id, birth_gregorian) VALUES
		(201, 1, '某', '甲妻', '某甲妻', '正配', 1, 2, '1972-01-01'),
		(205, 1, '某', '甲妻', '某甲妻', '正配', 2, 2, '1972-01-01'),
		(202, 3, '王', '乙妻', '王乙妻', '正配', 1, 4, '1973-01-01'),
		(203, 4, '李', '乙夫', '李乙夫', '正配', 1, 3, '1971-01-01'),
		(204, 8, '王', '', '王氏', '正配', 1, 0, '')`)

	w := callHandler(h.ListWithSpouses, httptest.NewRequest(http.MethodGet, "/api/members/with-spouses", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("with-spouses -> %d %s", w.Code, w.Body.String())
	}
	for _, want := range []string{`"linked_member_id":2`, `"partner_member_id":2`,
		`"partner_name":"某甲妻"`, `"children_count":2`, `"is_self_record":true`} {
		if !strings.Contains(w.Body.String(), want) {
			t.Fatalf("响应应含 %s，实际 %s", want, w.Body.String())
		}
	}
	var list []MemberWithSpouseList
	if err := json.Unmarshal(w.Body.Bytes(), &list); err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	byID := map[int64]MemberWithSpouseList{}
	for _, m := range list {
		byID[m.ID] = m
	}

	// 1：重复记录 205 去重，只留 201；linked/partner/子女数齐全
	if sp := byID[1].Spouses; len(sp) != 1 || sp[0].ID != 201 || sp[0].IsSelfRecord ||
		sp[0].LinkedMemberID != 2 || sp[0].PartnerMemberID != 2 ||
		sp[0].PartnerName != "某甲妻" || sp[0].PartnerGeneration != 10 ||
		sp[0].ChildrenCount != 2 {
		t.Fatalf("成员1配偶应去重为一条且带 linked/partner/children_count=2，实际 %+v", sp)
	}
	// 2：只记一侧 -> 派生反向记录，人物字段取对方成员（李甲夫，1970），
	// 不是复制原配偶行（某甲妻，1972）；子女数与对侧一致
	if sp := byID[2].Spouses; len(sp) != 1 || sp[0].ID != 201 || !sp[0].IsSelfRecord ||
		sp[0].MemberID != 2 || sp[0].LinkedMemberID != 1 || sp[0].PartnerMemberID != 1 ||
		sp[0].PartnerName != "李甲夫" || sp[0].Name != "李甲夫" ||
		sp[0].BirthGregorian != "1970-01-01" || sp[0].ChildrenCount != 2 {
		t.Fatalf("成员2应有一条派生反向记录，实际 %+v", sp)
	}
	// 3/4：两侧都记 -> 各一条真实记录，不派生、不重复
	if sp := byID[3].Spouses; len(sp) != 1 || sp[0].ID != 202 || sp[0].IsSelfRecord ||
		sp[0].LinkedMemberID != 4 || sp[0].PartnerMemberID != 4 || sp[0].ChildrenCount != 1 {
		t.Fatalf("成员3配偶不正确: %+v", sp)
	}
	if sp := byID[4].Spouses; len(sp) != 1 || sp[0].ID != 203 || sp[0].IsSelfRecord ||
		sp[0].LinkedMemberID != 3 || sp[0].PartnerMemberID != 3 || sp[0].ChildrenCount != 1 {
		t.Fatalf("成员4配偶不正确（不应再派生）: %+v", sp)
	}
	// 8：谱外配偶未关联，partner 为空，唯一配偶推定子女数 1
	if sp := byID[8].Spouses; len(sp) != 1 || sp[0].LinkedMemberID != 0 ||
		sp[0].PartnerMemberID != 0 || sp[0].ChildrenCount != 1 {
		t.Fatalf("成员8配偶不正确: %+v", sp)
	}

	// 房支过滤：只返回甲沟成员时，对方（乙坡）不在列表内不派生，
	// 但 linked/partner id 与姓名仍带出
	w = callHandler(h.ListWithSpouses, httptest.NewRequest(http.MethodGet,
		"/api/members/with-spouses?branch_id=1", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("房支过滤 with-spouses -> %d %s", w.Code, w.Body.String())
	}
	list = nil
	if err := json.Unmarshal(w.Body.Bytes(), &list); err != nil {
		t.Fatalf("房支过滤解析失败: %v", err)
	}
	for _, m := range list {
		if m.ID == 2 {
			t.Fatalf("房支过滤不应返回乙坡成员2: %+v", list)
		}
		if m.ID == 1 {
			if len(m.Spouses) != 1 || m.Spouses[0].PartnerMemberID != 2 ||
				m.Spouses[0].PartnerName != "某甲妻" {
				t.Fatalf("房支过滤下成员1 partner 应仍带出，实际 %+v", m.Spouses)
			}
		}
	}
}
