package handler

import "testing"

// 显示通则（问题4+5）：
//   - 岳父子女栏：上门女婿标「入赘」（前端显示女婿（入赘））、不计长幼排尾；
//   - 养/义/嗣子女都进子女栏与亲属「子女」模块并标注类型，生父母名字也带出。
//     例：张姑嗣女小女——过继只挂嗣母张姑一侧（father_id=0）、生父是张姑之兄，
//     亲属栏不能只在「侄女」栏，必须进「子女」栏标嗣女并带生父母名。
func TestAdoptChildrenDisplayRule(t *testing.T) {
	_, database := newGenerationTestEnv(t)
	mustExec(t, database, `INSERT INTO members
		(id, generation, surname, given_name, name, gender, father_id, mother_id, mother_spouse_id, record_type, clan_type, birth_father_text) VALUES
		(1, 20, '张', '父', '张父', 1, 0, 0, 0, '内纪', '本生', ''),
		(2, 21, '张', '兄', '张兄', 1, 1, 0, 0, '内纪', '本生', ''),
		(3, 21, '张', '姑', '张姑', 2, 1, 0, 0, '内纪', '本生', ''),
		(4, 22, '张', '小女', '张小女', 2, 2, 0, 50, '内纪', '嗣子', ''),
		(5, 21, '张', '长子', '张长子', 1, 1, 0, 0, '内纪', '本生', ''),
		(6, 21, '张', '女', '张女', 2, 1, 0, 0, '内纪', '本生', ''),
		(7, 21, '李', '婿', '李婿', 1, 0, 0, 0, '内纪', '入赘', ''),
		(8, 22, '李', '孙', '李孙', 1, 7, 6, 0, '内纪', '本生', ''),
		(10, 21, '张', '养父', '张养父', 1, 1, 0, 0, '内纪', '本生', ''),
		(11, 22, '王', '义女', '王义女', 2, 0, 0, 0, '内纪', '养子', '王生父'),
		(12, 21, '张', '义父', '张义父', 1, 1, 0, 0, '内纪', '本生', ''),
		(13, 22, '赵', '义子', '赵义子', 1, 2, 0, 51, '内纪', '养子', ''),
		(14, 21, '张', '嗣父甲', '张嗣父甲', 1, 1, 0, 0, '内纪', '本生', ''),
		(15, 21, '张', '嗣父乙', '张嗣父乙', 1, 1, 0, 0, '内纪', '本生', ''),
		(16, 22, '张', '兼祧子', '张兼祧子', 1, 2, 0, 51, '内纪', '兼祧', '')`)
	mustExec(t, database, `INSERT INTO spouses (id, member_id, surname, given_name, name, type, sort_order, linked_member_id) VALUES
		(50, 2, '刘', '氏', '刘氏', '正配', 1, 0),
		(51, 2, '刘', '氏', '刘氏', '正配', 1, 0),
		(60, 10, '陈', '氏', '陈氏', '正配', 1, 0),
		(61, 12, '陈', '氏', '陈氏', '正配', 1, 0)`)
	// 小女：只挂嗣母张姑（father_id=0）；义女：养父；义子：kind 写「义父」的老写法；
	// 兼祧子：两位嗣父都要能看到。
	mustExec(t, database, `INSERT INTO member_adoptions (member_id, father_id, kind, mother_id, mother_spouse_id) VALUES
		(4, 0, '嗣父', 3, 0),
		(11, 10, '养父', 0, 0),
		(13, 12, '义父', 0, 0),
		(16, 14, '嗣父', 0, 0),
		(16, 15, '嗣父', 0, 0)`)

	children := func(id int64) []Member {
		t.Helper()
		list, err := childrenOf(database, id)
		if err != nil {
			t.Fatalf("childrenOf(%d): %v", id, err)
		}
		return list
	}
	childOf := func(id, childID int64) *Member {
		for _, ch := range children(id) {
			if ch.ID == childID {
				c := ch
				return &c
			}
		}
		return nil
	}
	kin := func(id int64) map[string][]RelationInfo {
		t.Helper()
		idx := buildKinIndex(database)
		return collectKinDual(idx, idx.members[id], true).finish()
	}
	kinEntry := func(id int64, group string, otherID int64) *RelationInfo {
		for _, r := range kin(id)[group] {
			if r.MemberID == otherID {
				rr := r
				return &rr
			}
		}
		return nil
	}

	// 问题4：岳父(1)子女栏女婿排尾、标入赘（不是嗣子），长幼只数亲生
	kids := children(1)
	if len(kids) == 0 || kids[len(kids)-1].ID != 7 || kids[len(kids)-1].ChildAdoptKind != "入赘" {
		t.Fatalf("岳父子女栏女婿应排尾标入赘: %+v", kids)
	}

	// 问题5 例：张姑子女栏含小女（嗣母），带生母配偶名
	my := childOf(3, 4)
	if my == nil || my.ChildAdoptKind != "嗣母" {
		t.Fatalf("张姑子女栏应含嗣女小女标嗣母: %+v", my)
	}
	if my.MotherSpouseName != "刘氏" {
		t.Fatalf("小女生母名应带出刘氏: mother_spouse_name=%q", my.MotherSpouseName)
	}
	// 张姑亲属栏：小女进「子女」标嗣女、带生父母名；不在「侄女」栏
	r := kinEntry(3, "子女", 4)
	if r == nil || r.Relation != "嗣女" {
		t.Fatalf("张姑亲属子女应含小女标嗣女: %+v (全部=%v)", r, kin(3))
	}
	if r.BirthFatherName != "张兄" || r.BirthMotherName != "刘氏" {
		t.Fatalf("小女亲属条目应带生父母名张兄/刘氏: %+v", r)
	}
	if kinEntry(3, "侄女", 4) != nil {
		t.Fatalf("小女不应只/再出现在侄女栏: %v", kin(3)["侄女"])
	}
	// 嗣母不能因嗣女把其生父（张姑之兄）误认成丈夫/公婆一系
	if kinEntry(3, "丈夫", 2) != nil || kinEntry(3, "公婆", 1) != nil {
		t.Fatalf("张姑不应把生父张兄认成丈夫: %v", kin(3))
	}
	// 嗣母之父页：小女是孙女，不是经女儿一系的外孙女
	if r := kinEntry(1, "孙子女", 4); r == nil || r.Relation != "孙女" {
		t.Fatalf("张父亲属小女应孙女: %+v (全部=%v)", r, kin(1))
	}
	// 生父张兄页：子女栏标出继；亲属子女标出继并带生母名
	if c := childOf(2, 4); c == nil || c.ChildAdoptKind != "出继" {
		t.Fatalf("生父子女栏小女应标出继: %+v", c)
	}
	if r := kinEntry(2, "子女", 4); r == nil || r.Relation != "女儿（出继）" || r.BirthMotherName != "刘氏" {
		t.Fatalf("生父亲属子女小女应标出继带生母名: %+v", r)
	}

	// 养父页：义女进子女栏+亲属子女，标义女，谱外生父名带出
	if c := childOf(10, 11); c == nil || c.ChildAdoptKind != "养父" || c.BirthFatherText != "王生父" {
		t.Fatalf("养父子女栏应含义女标养父带谱外生父: %+v", c)
	}
	if r := kinEntry(10, "子女", 11); r == nil || r.Relation != "义女" || r.BirthFatherName != "王生父" {
		t.Fatalf("养父亲属子女应含义女标义女带生父名: %+v", r)
	}
	// kind=义父老写法：同样进两栏标义子
	if c := childOf(12, 13); c == nil || c.ChildAdoptKind != "义父" {
		t.Fatalf("义父子女栏应含义子: %+v", c)
	}
	if r := kinEntry(12, "子女", 13); r == nil || r.Relation != "义子" || r.BirthFatherName != "张兄" || r.BirthMotherName != "刘氏" {
		t.Fatalf("义父亲属子女应含义子标义子带生父母名: %+v", r)
	}
	// 配偶页子女栏同口径：养母/义母页含义女/义子并带生父母名
	spouseKids := func(sid int64) map[int64]spouseChild {
		t.Helper()
		var s Spouse
		if err := database.QueryRow(`SELECT id, member_id, surname, given_name, name, type,
			COALESCE(sort_order,0), COALESCE(linked_member_id,0) FROM spouses WHERE id=?`, sid).
			Scan(&s.ID, &s.MemberID, &s.Surname, &s.GivenName, &s.Name, &s.Type, &s.SortOrder, &s.LinkedMemberID); err != nil {
			t.Fatalf("spouse %d: %v", sid, err)
		}
		kids, _ := spouseChildrenOf(database, &s, "", 0)
		out := map[int64]spouseChild{}
		for _, ch := range kids {
			out[ch.ID] = ch
		}
		return out
	}
	if c := spouseKids(60)[11]; c.AdoptKind != "养母" || c.BirthFatherName != "王生父" {
		t.Fatalf("养母配偶页应含义女标养母带生父名: %+v", c)
	}
	if c := spouseKids(61)[13]; c.AdoptKind != "义母" || c.BirthFatherName != "张兄" || c.BirthMotherName != "刘氏" {
		t.Fatalf("义母配偶页应含义子标义母带生父母名: %+v", c)
	}
	// 兼祧：两位嗣父两栏都含兼祧子标嗣子
	for _, fid := range []int64{14, 15} {
		if c := childOf(fid, 16); c == nil || c.ChildAdoptKind != "嗣父" {
			t.Fatalf("嗣父%d子女栏应含兼祧子: %+v", fid, c)
		}
		if r := kinEntry(fid, "子女", 16); r == nil || r.Relation != "嗣子" || r.BirthFatherName != "张兄" {
			t.Fatalf("嗣父%d亲属子女应含兼祧子标嗣子带生父名: %+v", fid, r)
		}
	}
}
