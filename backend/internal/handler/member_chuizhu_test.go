package handler

import "testing"

// 排行解析：阿拉伯数字、行N、中文数字、长子/次子 都要认。
// 曾经纯数字（1/2/3）返回 0 → 被当成"没排行"，谱书里排序退回出生日期/id，表现为"写数字无效"。
func TestRankNumFor(t *testing.T) {
	cases := map[string]int{
		"1":   1,
		"3":   3,
		"12":  12,
		"行3":  3,
		"行十二": 12,
		"十二":  12,
		"十五":  15,
		"二十":  20,
		"长":   1,
		"長":   1,
		"长子":  1,
		"次":   2,
		"次子":  2,
		"三":   3,
		"三子":  3,
		"幼":   99,
		"末":   99,
		"":    0,
		"无":   0,
	}
	for in, want := range cases {
		if got := rankNumFor(in); got != want {
			t.Errorf("rankNumFor(%q) = %d, want %d", in, got, want)
		}
	}
}

// 兄弟排序：按排行序数升序；没排行的排最后（其后仍按出生、id 兜底）
func TestSortChildrenByRank(t *testing.T) {
	n1 := &chuiZhuNode{id: 11, rank: "3"}
	n2 := &chuiZhuNode{id: 12, rank: "1"}
	n3 := &chuiZhuNode{id: 13, rank: "2"}
	n4 := &chuiZhuNode{id: 14, rank: ""}
	nodes := []*chuiZhuNode{n1, n2, n3, n4}
	sortChildren(nodes)

	want := []int64{12, 13, 11, 14}
	for i, w := range want {
		if nodes[i].id != w {
			got := make([]int64, 0, len(nodes))
			for _, n := range nodes {
				got = append(got, n.id)
			}
			t.Fatalf("排序结果 %v, want %v", got, want)
		}
	}
}

// 中文/传统写法与阿拉伯数字混用，也应得到同一顺序
func TestSortChildrenMixedWriting(t *testing.T) {
	a := &chuiZhuNode{id: 1, rank: "长子"}
	b := &chuiZhuNode{id: 2, rank: "2"}
	c := &chuiZhuNode{id: 3, rank: "三"}
	nodes := []*chuiZhuNode{c, b, a}
	sortChildren(nodes)
	if nodes[0].id != 1 || nodes[1].id != 2 || nodes[2].id != 3 {
		t.Fatalf("混用写法排序错误: ids = %d,%d,%d", nodes[0].id, nodes[1].id, nodes[2].id)
	}
}

// 兼祧（嗣父 ≥ 2 位）：行传说明在句末加「（兼祧）」，单嗣父逐字不变。
func TestAdoptionTextJianTiao(t *testing.T) {
	inBook := func(n *chuiZhuNode, names ...string) []Adoption {
		ads := make([]Adoption, 0, len(names))
		for i, nm := range names {
			ads = append(ads, Adoption{FatherID: int64(100 + i), FatherName: nm, Kind: "嗣父"})
		}
		return ads
	}
	cases := []struct {
		name      string
		node      *chuiZhuNode
		ads       []Adoption
		wantAdopt string
	}{
		{"单嗣父-出继", &chuiZhuNode{}, inBook(nil, "瑞兴"), "出继瑞兴为嗣"},
		{"单嗣父-收养", &chuiZhuNode{adoptedIn: true, birthFatherText: "城东王氏 王某某"}, inBook(nil, "瑞兴"), "自城东王氏 王某某收养，为瑞兴嗣子"},
		{"兼祧-出继", &chuiZhuNode{}, inBook(nil, "瑞兴", "瑞祥"), "出继瑞兴、瑞祥为嗣（兼祧）"},
		{"兼祧-收养", &chuiZhuNode{adoptedIn: true, birthFatherText: "城东王氏 王某某"}, inBook(nil, "瑞兴", "瑞祥"), "自城东王氏 王某某收养，为瑞兴、瑞祥嗣子（兼祧）"},
		{"单嗣父+养父", &chuiZhuNode{}, append(inBook(nil, "瑞兴"), Adoption{FatherID: 200, FatherName: "某养父", Kind: "养父"}), "出继瑞兴为嗣，某养父养子"},
	}
	for _, c := range cases {
		if got := adoptionText(c.node, c.ads); got != c.wantAdopt {
			t.Errorf("%s: adoptionText = %q, want %q", c.name, got, c.wantAdopt)
		}
	}
}

// 去世标记（已故/失考/不详…）：谱书写「卒失考」，不把标记当成年号。
func TestDeathMarkBookText(t *testing.T) {
	cases := []struct {
		name string
		got  string
		want string
	}{
		{"失考-行传", formatBirthDeathCN("1950", "", "", "", "", "", "", "", "", "失考", "", ""), "生一九五〇。卒失考"},
		{"失考-简式", formatBirthDeathShort("", "一九五〇", "", "失考"), "生一九五〇年。卒失考"},
		{"已故-行传", formatBirthDeathCN("1950", "", "", "", "", "", "", "", "", "已故", "", ""), "生一九五〇。卒失考"},
		{"标记-已在公历列", formatBirthDeathCN("1950", "", "", "", "", "", "不详", "", "", "", "", ""), "生一九五〇。卒失考"},
		{"标记-DeathStr留空", deathOnlyCN("", "", "", "失考", ""), ""},
		{"正常卒年不变", formatBirthDeathCN("1950", "", "", "", "", "", "1985", "", "", "", "", ""), "生一九五〇。卒一九八五"},
		{"正常简式不变", formatBirthDeathShort("", "一九五〇", "1985", ""), "生一九五〇年。卒一九八五"},
	}
	for _, c := range cases {
		if c.got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, c.got, c.want)
		}
	}
}

// 后端兜底：death_gregorian 填标记 → 转存 death_era 并清空日期；标记优先于旧日期。
func TestFillLunarInfoDeathMark(t *testing.T) {
	m := &Member{BirthGregorian: "1950", DeathGregorian: "失考", DeathEra: "乾隆五十年", DeathLunar: "旧农历", DeathGanzhi: "甲子"}
	m.fillLunarInfo()
	if m.DeathEra != "失考" || m.DeathGregorian != "" || m.DeathLunar != "" || m.DeathGanzhi != "" {
		t.Errorf("标记应转存 death_era 并清空日期: era=%q greg=%q lunar=%q ganzhi=%q", m.DeathEra, m.DeathGregorian, m.DeathLunar, m.DeathGanzhi)
	}
	m2 := &Member{DeathGregorian: "1985", DeathEra: "已故"}
	m2.fillLunarInfo()
	if m2.DeathEra != "已故" || m2.DeathGregorian != "" || m2.DeathLunar != "" || m2.DeathGanzhi != "" {
		t.Errorf("既存标记应优先于旧日期: era=%q greg=%q lunar=%q ganzhi=%q", m2.DeathEra, m2.DeathGregorian, m2.DeathLunar, m2.DeathGanzhi)
	}
}

// 导入识别与前端 DEATH_MARKS 同口径：已故/已逝/殁/亡故/去世/失考/不详/未详…
func TestImportDeathMarkAliases(t *testing.T) {
	yes := []string{"已故", "已逝", "殁", "亡故", "去世", "逝世", "已卒", "病故", "失考", "不详", "不詳", "未详", "未詳"}
	for _, s := range yes {
		if !isImportDeathMark(s) {
			t.Errorf("isImportDeathMark(%q) = false, want true", s)
		}
	}
	no := []string{"", "乾隆五十九", "1985", "1985-07-02", "失", "不详之年"}
	for _, s := range no {
		if isImportDeathMark(s) {
			t.Errorf("isImportDeathMark(%q) = true, want false", s)
		}
	}
}
