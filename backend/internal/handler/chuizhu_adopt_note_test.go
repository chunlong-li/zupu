package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// 行传末列「名下承嗣」（2026-12-31 属主定）：
//   - 兼祧子 / 嗣子 / 养子 / 嗣孙 四类各按「名下」列在承嗣方那一格（行传末列）；
//   - 兼祧 = 被过继者有多位嗣父 → 每位嗣父名下都列「兼祧子 X」，本人仍只挂第一位嗣父；
//   - 养父（含老写法义父）→ 养子；嗣祖 → 嗣孙；
//   - 本人出继/入继/养子/嗣孙 仍写在本人正文 adopt（出继X为嗣 / 为X嗣孙），末列不重复；
//   - 没有名下承嗣的成员 adopt_note 为空（前端不出这一列，与改前逐字一致）。
func TestChuiZhuAdoptNoteColumn(t *testing.T) {
	_, database := newIOTestEnv(t)
	h := &MemberHandler{DB: database}
	mustExec(t, database, `INSERT OR REPLACE INTO settings(key, value) VALUES('family_surname', '李')`)
	mustExec(t, database, `INSERT INTO members (id, generation, surname, given_name, name, gender, father_id, mother_id, mother_spouse_id, record_type, birth_father_text) VALUES
		(1, 1, '李', '甲父', '李甲父', 1, 0, 0, 0, '内纪', ''),
		(2, 1, '李', '乙父', '李乙父', 1, 0, 0, 0, '内纪', ''),
		(11, 2, '李', '亲儿', '李亲儿', 1, 1, 0, 0, '内纪', ''),
		(12, 2, '李', '承一', '李承一', 1, 0, 0, 0, '内纪', '谱外某氏'),
		(13, 2, '李', '养一', '李养一', 1, 0, 0, 0, '内纪', '谱外某氏'),
		(14, 3, '李', '孙一', '李孙一', 1, 0, 0, 0, '内纪', '谱外某氏'),
		(15, 2, '李', '兼一', '李兼一', 1, 0, 0, 0, '内纪', '谱外某氏'),
		(16, 2, '李', '义一', '李义一', 1, 0, 0, 0, '内纪', '谱外某氏'),
		(18, 3, '李', '承二', '李承二', 1, 0, 0, 0, '内纪', '谱外某氏'),
		(20, 2, '李', '无事', '李无事', 1, 1, 0, 0, '内纪', '')`)
	mustExec(t, database, `INSERT INTO member_adoptions (member_id, father_id, kind, sort_order) VALUES
		(12, 1, '嗣父', 0),
		(13, 1, '养父', 0),
		(14, 1, '嗣祖', 0),
		(15, 1, '嗣父', 0),
		(15, 2, '嗣父', 1),
		(16, 1, '义父', 0),
		(18, 12, '嗣父', 0)`)

	w := callHandler(h.ListChuiZhu, httptest.NewRequest(http.MethodGet, "/api/members/chuizhu", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("ListChuiZhu 状态码 = %d body=%s", w.Code, w.Body.String())
	}
	var resp ChuiZhuResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("解码失败: %v", err)
	}
	byID := map[int64]ChuiZhuMember{}
	for pi := range resp.Pages {
		for gi := range resp.Pages[pi].Generations {
			for mi := range resp.Pages[pi].Generations[gi].Members {
				m := resp.Pages[pi].Generations[gi].Members[mi]
				if _, ok := byID[m.ID]; !ok {
					byID[m.ID] = m
				}
			}
		}
	}
	must := func(id int64) ChuiZhuMember {
		t.Helper()
		m, ok := byID[id]
		if !ok {
			t.Fatalf("行传响应里找不到成员 %d", id)
		}
		return m
	}

	// 甲父：兼祧子 + 嗣子 + 养子（养父/义父）+ 嗣孙，各按固定次序「兼祧子→嗣子→养子→嗣孙」。
	m1 := must(1)
	want1 := "兼祧子　兼一　嗣子　承一　养子　养一、义一　嗣孙　孙一"
	if m1.AdoptNote != want1 {
		t.Errorf("甲父 adopt_note = %q，want %q", m1.AdoptNote, want1)
	}
	// 结构化明细：类别/姓名与文案同口径。
	wantKinds := []string{"兼祧子", "嗣子", "养子", "养子", "嗣孙"}
	wantIDs := []int64{15, 12, 13, 16, 14}
	wantNames := []string{"兼一", "承一", "养一", "义一", "孙一"}
	if len(m1.AdoptNoteList) != len(wantKinds) {
		t.Fatalf("甲父 adopt_note_list = %+v，want %d 条", m1.AdoptNoteList, len(wantKinds))
	}
	for i, e := range m1.AdoptNoteList {
		if e.Kind != wantKinds[i] || e.ID != wantIDs[i] || e.Name != wantNames[i] {
			t.Errorf("甲父 adopt_note_list[%d] = %+v，want kind=%s id=%d name=%s", i, e, wantKinds[i], wantIDs[i], wantNames[i])
		}
	}

	// 乙父：兼祧 2 房的另一位嗣父也列「兼祧子 兼一」（同一条关系两边各挂名下，不重复写在同一格）。
	m2 := must(2)
	if m2.AdoptNote != "兼祧子　兼一" {
		t.Errorf("乙父 adopt_note = %q，want %q", m2.AdoptNote, "兼祧子　兼一")
	}

	// 兼祧子本人：正文仍写本人出继（收养→为两房嗣子（兼祧））；末列不重复写「本人归属」，名下为空。
	m15 := must(15)
	if !strings.Contains(m15.Adopt, "为李甲父、李乙父嗣子（兼祧）") {
		t.Errorf("兼一正文 adopt 应写本人出继兼祧，实际 %q", m15.Adopt)
	}
	if m15.AdoptNote != "" {
		t.Errorf("兼一本人没有名下承嗣，adopt_note 应为空，实际 %q", m15.AdoptNote)
	}

	// 嗣子本人：正文写为甲父嗣子；自己名下另有嗣子承二 → 末列只列名下（不重复本人归属）。
	m12 := must(12)
	if !strings.Contains(m12.Adopt, "为李甲父嗣子") {
		t.Errorf("承一正文 adopt = %q，want 含「为李甲父嗣子」", m12.Adopt)
	}
	if m12.AdoptNote != "嗣子　承二" {
		t.Errorf("承一 adopt_note = %q，want 名下嗣子承二", m12.AdoptNote)
	}
	if strings.Contains(m12.AdoptNote, "甲父") {
		t.Errorf("承一 adopt_note 不应重复本人出继（%q）", m12.AdoptNote)
	}

	// 没有名下承嗣（且无出继）的成员：末列为空，保证前端不出这一列。
	for _, id := range []int64{11, 20} {
		if m := must(id); m.AdoptNote != "" || len(m.AdoptNoteList) != 0 {
			t.Errorf("成员 %d 无承嗣关系，adopt_note 应为空：%q %+v", id, m.AdoptNote, m.AdoptNoteList)
		}
	}

	// 既有「名下承嗣」接口字段（五世图用）不受影响：甲父仍 2 位嗣子（承一/兼一）+ 1 嗣孙。
	// （养一/义一 的 kind=养父/义父、生父在谱外，本轮不改五世图口径；行传末列照常列出养子。）
	if m1.AdoptChildren != "嗣子2（兼祧）" {
		t.Errorf("甲父 adopt_children = %q，want 嗣子2（兼祧）（五世图口径不变）", m1.AdoptChildren)
	}
	if m1.AdoptSunChildren != "嗣孙1" {
		t.Errorf("甲父 adopt_sun_children = %q，want 嗣孙1", m1.AdoptSunChildren)
	}
}
