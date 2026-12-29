package handler

import "testing"

// 人物页关系完整性审计（查询时动态拉取/推导，不改个人记录）：
// 生母未记+生父唯一配偶→母亲推导出现；女儿之子称外孙；
// 过继双显生/嗣父母与出继子，开关关只生父侧；配偶称妻子；
// 妻子为关联成员无子女也能查岳父母。
func TestKinRelationsAuditDynamic(t *testing.T) {
	_, database := newGenerationTestEnv(t)
	mustExec(t, database, `INSERT INTO members (id, generation, surname, given_name, name, gender, father_id, mother_id, mother_spouse_id, record_type, clan_type, birth_gregorian) VALUES
		(1, 1, '张', '祖', '张祖', 1, 0, 0, 0, '内纪', '本生', '1900'),
		(2, 2, '张', '父', '张父', 1, 1, 0, 0, '内纪', '本生', '1925'),
		(3, 3, '张', '子', '张子', 1, 2, 0, 0, '内纪', '本生', '1950'),
		(4, 3, '张', '女', '张女', 2, 2, 0, 0, '内纪', '本生', '1952'),
		(5, 4, '李', '外孙', '李外孙', 1, 0, 4, 0, '内纪', '本生', '1975'),
		(6, 4, '张', '孙', '张孙', 1, 3, 0, 0, '内纪', '本生', '1976'),
		(10, 2, '王', '生父', '王生父', 1, 0, 0, 0, '内纪', '本生', '1924'),
		(11, 2, '张', '嗣父', '张嗣父', 1, 1, 0, 0, '内纪', '本生', '1928'),
		(12, 3, '张', '继子', '张继子', 1, 10, 0, 0, '内纪', '嗣子', '1951'),
		(20, 2, '赵', '岳父', '赵岳父', 1, 0, 0, 0, '内纪', '本生', '1926'),
		(23, 2, '钱', '岳母', '钱岳母', 2, 24, 0, 0, '内纪', '本生', '1928'),
		(24, 1, '钱', '外祖', '钱外祖', 1, 0, 0, 0, '内纪', '本生', '1902'),
		(21, 3, '赵', '妻', '赵妻', 2, 20, 23, 0, '内纪', '本生', '1951'),
		(25, 3, '赵', '内兄', '赵内兄', 1, 20, 23, 0, '内纪', '本生', '1948'),
		(26, 3, '赵', '小姨', '赵小姨', 2, 20, 23, 0, '内纪', '本生', '1954'),
		(22, 3, '张', '夫', '张夫', 1, 0, 0, 0, '内纪', '入赘', '1950'),
		(27, 4, '张', '子', '张子二', 1, 22, 21, 0, '内纪', '本生', '1976')`)
	mustExec(t, database, `INSERT INTO spouses (id, member_id, surname, given_name, name, type, sort_order, linked_member_id) VALUES
		(101, 2, '刘', '氏', '刘氏', '正配', 1, 0),
		(102, 22, '赵', '妻', '赵妻', '正配', 1, 21),
		(103, 21, '张', '夫', '张夫', '正配', 1, 22),
		(104, 25, '孙', '嫂', '孙嫂', '正配', 1, 0),
		(105, 26, '周', '襟', '周襟', '正配', 1, 0)`)
	saveAdoptions(database, 12, []Adoption{{FatherID: 11, Kind: "嗣父"}})

	idx := buildKinIndex(database)
	relOf := func(selfID, otherID int64, dual bool) (string, string) {
		kc := collectKinDual(idx, idx.members[selfID], dual)
		for _, e := range kc.entries {
			if e.node != nil && (e.node.id == otherID || e.node.spouseID == otherID) {
				return e.group, e.relation
			}
		}
		return "", ""
	}
	// 生母动态推导：张子母亲=刘氏（配偶记录101），库中 mother_spouse_id 仍为0
	if g, r := relOf(3, 101, true); g != "父母" || r != "母亲" {
		t.Fatalf("生母推导应父母/母亲: %q %q", g, r)
	}
	var ms int64
	if err := database.QueryRow(`SELECT COALESCE(mother_spouse_id,0) FROM members WHERE id=3`).Scan(&ms); err != nil {
		t.Fatal(err)
	}
	if ms != 0 {
		t.Fatalf("推导不应写库: mother_spouse_id=%d", ms)
	}
	// 外孙 vs 孙子
	if _, r := relOf(2, 5, true); r != "外孙" {
		t.Fatalf("女儿之子对张父应外孙: %q", r)
	}
	if _, r := relOf(2, 6, true); r != "孙子" {
		t.Fatalf("儿子之子对张父应孙子: %q", r)
	}
	// 过继双显：继子页生父+嗣父；开关关只生父
	if _, r := relOf(12, 10, true); r != "生父" {
		t.Fatalf("双显继子对生父: %q", r)
	}
	if _, r := relOf(12, 11, true); r != "嗣父" {
		t.Fatalf("双显继子对嗣父: %q", r)
	}
	if _, r := relOf(12, 11, false); r != "" {
		t.Fatalf("开关关继子不应显嗣父: %q", r)
	}
	if _, r := relOf(12, 10, false); r != "生父" {
		t.Fatalf("开关关继子应显生父: %q", r)
	}
	// 出继子双挂：生父页标出继、嗣父页标类型嗣子；开关关嗣父页不显
	if _, r := relOf(10, 12, true); r != "儿子（出继）" {
		t.Fatalf("生父页出继子: %q", r)
	}
	if _, r := relOf(11, 12, true); r != "嗣子" {
		t.Fatalf("嗣父页继子应标嗣子: %q", r)
	}
	if _, r := relOf(11, 12, false); r != "" {
		t.Fatalf("开关关嗣父页不应显继子: %q", r)
	}
	// 配偶称妻子（组名），妻子关联成员无子女也能查岳父
	if g, _ := relOf(22, 102, true); g != "妻子" {
		t.Fatalf("配偶组应称妻子: %q", g)
	}
	if _, r := relOf(22, 20, true); r != "岳父" {
		t.Fatalf("关联妻子之父应岳父: %q", r)
	}
	if g, _ := relOf(21, 103, true); g != "丈夫" {
		t.Fatalf("配偶组应称丈夫: %q", g)
	}
	// 入赘随妻系组装：内兄/小姨/内嫂/连襟/岳外祖父，岳父反向女婿，
	// 子女对岳父称外孙（不按夫系模板硬套）
	for id, want := range map[int64]string{25: "内兄", 26: "小姨", 104: "内嫂", 105: "小姨夫（连襟）", 24: "岳外祖父", 23: "岳母"} {
		if _, r := relOf(22, id, true); r != want {
			t.Fatalf("赘婿对 %d 应 %s: %q", id, want, r)
		}
	}
	if _, r := relOf(20, 22, true); r != "女婿" {
		t.Fatalf("岳父对赘婿应女婿: %q", r)
	}
	if _, r := relOf(20, 27, true); r != "外孙" {
		t.Fatalf("赘婿之子对岳父应外孙: %q", r)
	}
}
