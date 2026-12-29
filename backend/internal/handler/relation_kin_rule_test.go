package handler

import "testing"

// 亲属关系口径（2026-12-27 用户定）：继子（含养子/嗣子）随父（养父/继父/嗣父）
// 显示亲属关系，上下辈都有；赘婿随老婆显示亲属关系（岳父/内兄/大姨…）。
func TestKinAdoptedFollowsAdoptFatherAndRuzhuiFollowsWife(t *testing.T) {
	_, database := newGenerationTestEnv(t)
	mustExec(t, database, `INSERT INTO members (id, generation, surname, given_name, name, gender, father_id, mother_id, record_type, clan_type, birth_gregorian) VALUES
		(1, 1, '张', '祖', '张祖', 1, 0, 0, '内纪', '本生', '1900'),
		(2, 2, '张', '伯', '张伯', 1, 1, 0, '内纪', '本生', '1925'),
		(3, 2, '张', '嗣父', '张嗣父', 1, 1, 0, '内纪', '本生', '1928'),
		(4, 3, '张', '继子', '张继子', 1, 0, 0, '内纪', '嗣子', '1950'),
		(5, 4, '张', '继孙', '张继孙', 1, 4, 0, '内纪', '本生', '1975'),
		(10, 2, '张', '岳父', '张岳父', 1, 0, 0, '内纪', '本生', '1926'),
		(13, 2, '王', '岳母', '王岳母', 2, 0, 0, '内纪', '本生', '1928'),
		(11, 3, '张', '内兄', '张内兄', 1, 10, 13, '内纪', '本生', '1948'),
		(12, 3, '张', '妻', '张妻', 2, 10, 13, '内纪', '本生', '1950'),
		(14, 3, '张', '小姨', '张小姨', 2, 10, 13, '内纪', '本生', '1953'),
		(20, 3, '李', '赘婿', '李赘婿', 1, 0, 0, '内纪', '入赘', '1949'),
		(21, 4, '张', '外孙', '张外孙', 1, 20, 12, '内纪', '本生', '1975')`)
	saveAdoptions(database, 4, []Adoption{{FatherID: 3, Kind: "嗣父"}})

	idx := buildKinIndex(database)
	relOf := func(selfID, otherID int64) string {
		kc := collectKin(idx, idx.members[selfID])
		for _, e := range kc.entries {
			if e.node != nil && e.node.id == otherID {
				return e.relation
			}
		}
		return ""
	}
	// 继子随嗣父：上辈祖父/伯父，下辈嗣父见继孙
	if got := relOf(4, 1); got != "祖父" {
		t.Fatalf("继子对嗣父之父应祖父: %q", got)
	}
	if got := relOf(4, 2); got != "伯父" {
		t.Fatalf("继子对嗣父之兄应伯父: %q", got)
	}
	if got := relOf(3, 5); got != "孙子" {
		t.Fatalf("继子之子对嗣父应孙子: %q", got)
	}
	// 赘婿随老婆：岳父/岳母/内兄/小姨；岳父页赘婿为女婿
	if got := relOf(20, 10); got != "岳父" {
		t.Fatalf("赘婿对岳父: %q", got)
	}
	if got := relOf(20, 13); got != "岳母" {
		t.Fatalf("赘婿对岳母: %q", got)
	}
	if got := relOf(20, 11); got != "内兄" {
		t.Fatalf("赘婿对妻兄应内兄: %q", got)
	}
	if got := relOf(20, 14); got != "小姨" {
		t.Fatalf("赘婿对妻妹应小姨: %q", got)
	}
	if got := relOf(10, 20); got != "女婿" {
		t.Fatalf("岳父对赘婿应女婿: %q", got)
	}
}
