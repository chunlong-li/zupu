package handler

import (
	"testing"
)

// 过继关系 id 稳定性 + 只读字段（member_id / rel_key）+ 主关系选择口径。
// 这些 id 是前端「出继/入继同色配对」的色号来源，编辑保存不能整体换号。
func TestAdoptRelationIDsStable(t *testing.T) {
	_, database := newIOTestEnv(t)
	mustExec(t, database, `INSERT INTO members (id, generation, surname, given_name, name, gender, father_id) VALUES
		(1, 1, '李', '甲', '李甲', 1, 0),
		(2, 1, '李', '乙', '李乙', 1, 0),
		(3, 2, '李', '丙', '李丙', 1, 1)`)

	saveAdoptions(database, 3, []Adoption{
		{FatherID: 1, Kind: "嗣父", Note: "第一"},
		{FatherID: 2, Kind: "嗣父", Note: "第二"},
	})
	first := loadAdoptions(database, 3)
	if len(first) != 2 {
		t.Fatalf("期望 2 条过继关系，实际 %d", len(first))
	}
	if first[0].ID == 0 || first[1].ID == 0 || first[0].ID == first[1].ID {
		t.Fatalf("关系 id 应非 0 且互不相同：%+v", first)
	}
	if first[0].MemberID != 3 || first[1].MemberID != 3 {
		t.Fatalf("member_id 应回填为 3：%+v", first)
	}
	if first[0].RelKey == "" || first[0].RelKey == first[1].RelKey {
		t.Fatalf("rel_key 应非空且两条不同：%q / %q", first[0].RelKey, first[1].RelKey)
	}
	id0, id1 := first[0].ID, first[1].ID

	// 带 id 保存（前端编辑弹窗回传）：改备注/换序，id 必须保留
	saveAdoptions(database, 3, []Adoption{
		{ID: id1, FatherID: 2, Kind: "嗣父", Note: "改后备注"},
		{ID: id0, FatherID: 1, Kind: "嗣父", Note: "改后备注"},
	})
	second := loadAdoptions(database, 3)
	if len(second) != 2 {
		t.Fatalf("保存后应仍为 2 条：%+v", second)
	}
	got := map[int64]bool{}
	for _, a := range second {
		got[a.ID] = true
	}
	if !got[id0] || !got[id1] {
		t.Fatalf("带 id 保存后关系 id 变了：期望 %d,%d，实际 %+v", id0, id1, second)
	}

	// 老客户端不带 id：按 father_id+kind+father_text 签名也要找回原行，不换号
	saveAdoptions(database, 3, []Adoption{
		{FatherID: 2, Kind: "嗣父", Note: "老客户端"},
		{FatherID: 1, Kind: "嗣父", Note: "老客户端"},
	})
	third := loadAdoptions(database, 3)
	got = map[int64]bool{}
	for _, a := range third {
		got[a.ID] = true
	}
	if !got[id0] || !got[id1] {
		t.Fatalf("不带 id 保存后关系 id 也应变稳定：期望 %d,%d，实际 %+v", id0, id1, third)
	}

	// 只删除本次去掉的行（保留未删的 id）
	saveAdoptions(database, 3, []Adoption{{ID: id1, FatherID: 2, Kind: "嗣父"}})
	fourth := loadAdoptions(database, 3)
	if len(fourth) != 1 || fourth[0].ID != id1 {
		t.Fatalf("删除一行后应只保留原 id=%d：%+v", id1, fourth)
	}
}

func TestPrimaryAdoptionRow(t *testing.T) {
	ads := []Adoption{
		{FatherID: 9, FatherName: "祖", Kind: "嗣祖"},
		{FatherID: 8, FatherName: "养", Kind: "养父"},
		{FatherID: 7, FatherName: "嗣", Kind: "嗣父"},
		{FatherID: 6, FatherName: "嗣二", Kind: "嗣父"},
	}
	if got := primaryAdoptionRow(ads); got == nil || got.FatherID != 7 {
		t.Fatalf("应优先第一个本谱嗣父 7，实际 %+v", got)
	}
	if got := primaryAdoptionRow(ads[1:2]); got == nil || got.FatherID != 8 {
		t.Fatalf("无嗣父时应取第一个养父 8，实际 %+v", got)
	}
	if got := primaryAdoptionRow(ads[:1]); got == nil || got.FatherID != 9 {
		t.Fatalf("只有嗣祖时应取嗣祖 9，实际 %+v", got)
	}
	if got := primaryAdoptionRow([]Adoption{{FatherText: "谱外", Kind: "嗣父"}}); got != nil {
		t.Fatalf("谱外嗣父不挂树，不应作为主关系：%+v", got)
	}
}
