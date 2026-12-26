package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// 自动识别「疑似入赘（赘婿）未标入赘」的判定单元测试（与前端 utils/ruzhui.js 同口径）。
func TestRuzhuiSuspectWifeID(t *testing.T) {
	byID := map[int64]ruzhuiSuspectPerson{
		1: {ID: 1, Gender: 1, FatherID: 0, ClanType: "本生"},
		2: {ID: 2, Gender: 2, FatherID: 0, ClanType: "本生"},
		3: {ID: 3, Gender: 1, FatherID: 0, ClanType: "本生"},
		4: {ID: 4, Gender: 1, FatherID: 9, ClanType: "本生"},
	}
	kids := []ruzhuiSuspectChild{
		{FatherID: 1, MotherID: 2},
		{FatherID: 1, MotherID: 2},
		{FatherID: 1, MotherID: 0},
	}

	m := byID[1]
	wife, n := ruzhuiSuspectWifeID(m, byID, kids)
	if wife != 2 || n != 2 {
		t.Fatalf("男+无生父+子女母亲为本谱女性 → wife=%d n=%d，期望 2/2", wife, n)
	}

	cases := []struct {
		name   string
		mutate func(*ruzhuiSuspectPerson)
		kids   []ruzhuiSuspectChild
	}{
		{"有本谱生父", func(p *ruzhuiSuspectPerson) { p.FatherID = 4 }, kids},
		{"女性", func(p *ruzhuiSuspectPerson) { p.Gender = 2 }, kids},
		{"已标入赘", func(p *ruzhuiSuspectPerson) { p.ClanType = "入赘" }, kids},
		{"已被过继", func(p *ruzhuiSuspectPerson) { p.HasAdoptFather = true }, kids},
		{"没有子女", func(p *ruzhuiSuspectPerson) {}, nil},
		{"子女无生母", func(p *ruzhuiSuspectPerson) {}, []ruzhuiSuspectChild{{FatherID: 1, MotherID: 0}}},
		{"子女母亲指向男性", func(p *ruzhuiSuspectPerson) {}, []ruzhuiSuspectChild{{FatherID: 1, MotherID: 3}}},
	}
	for _, tc := range cases {
		p := byID[1]
		tc.mutate(&p)
		if w, c := ruzhuiSuspectWifeID(p, byID, tc.kids); w != 0 || c != 0 {
			t.Errorf("%s：不应命中，实际 wife=%d n=%d", tc.name, w, c)
		}
	}
}

// 数据体检：warning 级「疑似入赘（赘婿）未标入赘」列出候选，且不自动改任何数据。
func TestCheckRuzhuiSuspectCategory(t *testing.T) {
	h, database := newIOTestEnv(t)
	mustExec(t, database, `INSERT INTO members (id, generation, surname, given_name, name, gender, father_id, mother_id, clan_type, record_type) VALUES
		(1, 1, '王', '赘', '王赘', 1, 0, 0, '本生', '内纪'),
		(2, 1, '李', '秀', '李秀', 2, 0, 0, '本生', '内纪'),
		(3, 2, '王', '甲', '王甲', 1, 1, 2, '本生', '内纪'),
		(4, 1, '李', '根', '李根', 1, 0, 0, '本生', '内纪'),
		(5, 1, '石', '赘', '石赘', 1, 0, 0, '入赘', '内纪'),
		(6, 2, '石', '儿', '石儿', 1, 5, 2, '本生', '内纪'),
		(7, 1, '周', '男', '周男', 1, 0, 0, '本生', '内纪'),
		(8, 2, '周', '儿', '周儿', 1, 7, 0, '本生', '内纪'),
		(9, 2, '王', '承', '王承', 1, 1, 0, '本生', '内纪'),
		(10, 3, '王', '孙', '王孙', 1, 9, 2, '本生', '内纪'),
		(11, 2, '王', '嗣', '王嗣', 1, 0, 0, '嗣子', '内纪'),
		(12, 3, '王', '嗣子', '王嗣子', 1, 11, 2, '本生', '内纪')`)
	mustExec(t, database, `INSERT INTO member_adoptions (member_id, father_id, kind, sort_order) VALUES (11, 4, '嗣父', 0)`)

	w := callHandler(h.Check, httptest.NewRequest(http.MethodGet, "/api/members/check", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("Check 状态码 = %d body=%s", w.Code, w.Body.String())
	}
	var resp struct {
		Categories  []checkCategory `json:"categories"`
		TotalIssues int             `json:"total_issues"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("Check 响应解码失败: %v（%s）", err, w.Body.String())
	}
	var cat *checkCategory
	for i := range resp.Categories {
		if resp.Categories[i].Key == "ruzhui_suspect" {
			cat = &resp.Categories[i]
			break
		}
	}
	if cat == nil {
		t.Fatalf("体检缺少 ruzhui_suspect 类目：%s", w.Body.String())
	}
	if cat.Severity != "warning" {
		t.Errorf("severity = %q，期望 warning", cat.Severity)
	}
	if cat.Count != 1 || len(cat.Items) != 1 {
		t.Fatalf("疑似入赘候选数 = %d（items=%d），期望仅 1 条（成员 1）：%+v", cat.Count, len(cat.Items), cat.Items)
	}
	item := cat.Items[0]
	if item.MemberID != 1 {
		t.Errorf("候选 member_id = %d，期望 1", item.MemberID)
	}
	if !strings.Contains(item.Detail, "李秀") || !strings.Contains(item.Detail, "入赘") {
		t.Errorf("说明应含妻姓名与入赘：%q", item.Detail)
	}
	if len(item.Related) != 1 || item.Related[0].MemberID != 2 {
		t.Errorf("关联人物应为妻（成员 2）：%+v", item.Related)
	}
	// 不自动改数据：成员 1 宗法仍为本生
	var ct string
	if err := database.QueryRow(`SELECT clan_type FROM members WHERE id = 1`).Scan(&ct); err != nil {
		t.Fatalf("读成员 1 宗法失败: %v", err)
	}
	if ct != "本生" {
		t.Errorf("体检不得改数据：成员 1 clan_type 变成了 %q", ct)
	}
}
