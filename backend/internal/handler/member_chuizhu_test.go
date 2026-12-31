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

// 嗣祖（孙辈过继给祖辈承嗣）：行传写「出继X为嗣孙」，多个祖辈用「、」；
// 生父在谱外沿用「收养」口径但写「为X嗣孙」；嗣祖不能算进「嗣父/兼祧」。
func TestAdoptionTextSiZu(t *testing.T) {
	zu := func(nm string) Adoption {
		return Adoption{FatherID: int64(len(nm) + 300), FatherName: nm, Kind: "嗣祖"}
	}
	cases := []struct {
		name      string
		node      *chuiZhuNode
		ads       []Adoption
		wantAdopt string
	}{
		{"单嗣祖-出继", &chuiZhuNode{fatherID: 1}, []Adoption{zu("瑞兴")}, "出继瑞兴为嗣孙"},
		{"单嗣祖-生父谱外收养", &chuiZhuNode{fatherID: 0, birthFatherText: "城东王氏 王某某"}, []Adoption{zu("瑞兴")}, "自城东王氏 王某某收养，为瑞兴嗣孙"},
		{"双嗣祖-多个用顿号", &chuiZhuNode{fatherID: 1}, []Adoption{zu("瑞兴"), zu("瑞祥")}, "出继瑞兴、瑞祥为嗣孙"},
		{"嗣父+嗣祖", &chuiZhuNode{fatherID: 1}, append([]Adoption{{FatherID: 200, FatherName: "瑞兴", Kind: "嗣父"}}, zu("瑞祥")), "出继瑞兴为嗣，出继瑞祥为嗣孙"},
		{"嗣祖+养父", &chuiZhuNode{fatherID: 1}, append([]Adoption{zu("瑞兴")}, Adoption{FatherID: 200, FatherName: "某养父", Kind: "养父"}), "出继瑞兴为嗣孙，某养父养子"},
	}
	for _, c := range cases {
		if got := adoptionText(c.node, c.ads); got != c.wantAdopt {
			t.Errorf("%s: adoptionText = %q, want %q", c.name, got, c.wantAdopt)
		}
	}
	// 嗣祖不算嗣父：1 位嗣父 + 1 位嗣祖 仍是单嗣父（不触发兼祧）
	ads := []Adoption{{FatherID: 200, FatherName: "瑞兴", Kind: "嗣父"}, zu("瑞祥")}
	if got := fosterNames(ads); len(got) != 1 || got[0] != "瑞兴" {
		t.Errorf("fosterNames 应只看嗣父，得到 %v", got)
	}
	if got := zuNames(ads); len(got) != 1 || got[0] != "瑞祥" {
		t.Errorf("zuNames = %v, want [瑞祥]", got)
	}
	// kind 为空按历史默认「嗣父」
	if got := adoptionKind(Adoption{FatherName: "旧数据", Kind: ""}); got != "嗣父" {
		t.Errorf("adoptionKind(空) = %q, want 嗣父", got)
	}
}

// 五世图承嗣孙计数：嗣孙N
func TestFormatAdoptSunChildren(t *testing.T) {
	if got := formatAdoptSunChildren(0); got != "" {
		t.Errorf("0 → %q", got)
	}
	if got := formatAdoptSunChildren(2); got != "嗣孙2" {
		t.Errorf("2 → %q, want 嗣孙2", got)
	}
}

// 去世标记（已故/失考/不详…）：标记型已故（无具体去世日期）不写「卒失考」，
// 只写裸「卒」标（垂珠生卒开关开时显示、关时前端整段不取；不写则开关开/关无区别）；
// 有具体去世日期写卒时（含时辰），标记与具体日期并存时按具体日期。
func TestDeathMarkBookText(t *testing.T) {
	cases := []struct {
		name string
		got  string
		want string
	}{
		{"失考-行传只写卒标", formatBirthDeathCN("1950", "", "", "", "", "", "", "", "", "失考", "", "", "auto"), "生一九五〇。卒"},
		{"失考-简式只写卒标", formatBirthDeathShort("", "一九五〇", "", "", "", "失考", "", "", "auto"), "生一九五〇年。卒"},
		{"已故-行传只写卒标", formatBirthDeathCN("1950", "", "", "", "", "", "", "", "", "已故", "", "", "auto"), "生一九五〇。卒"},
		{"标记-已在公历列", formatBirthDeathCN("1950", "", "", "", "", "", "不详", "", "", "", "", "", "auto"), "生一九五〇。卒"},
		{"标记-DeathStr留空", deathOnlyCN("", "", "", "失考", "", "", "auto"), ""},
		{"正常卒年不变", formatBirthDeathCN("1950", "", "", "", "", "", "1985", "", "", "", "", "", "auto"), "生一九五〇。卒一九八五"},
		{"生卒含时辰", formatBirthDeathCN("1950-03-02", "", "", "", "午", "solar", "1985-04-03", "", "", "", "子", "solar", "auto"), "生公元1950年3月2日午时。卒公元1985年4月3日子时"},
		{"正常简式不变", formatBirthDeathShort("", "一九五〇", "1985", "", "", "", "", "", "auto"), "生一九五〇年。卒一九八五"},
		{"标记与具体公历并存按具体", formatBirthDeathCN("1950", "", "", "", "", "", "1985", "", "", "已故", "", "", "auto"), "生一九五〇。卒一九八五"},
		{"标记与具体公历并存简式", formatBirthDeathShort("", "一九五〇", "1985", "", "", "已故", "", "", "auto"), "生一九五〇年。卒一九八五"},
		{"只有农历具体卒年简式", formatBirthDeathShort("", "一九五〇", "", "一九八五年十月", "", "失考", "", "", "auto"), "生一九五〇年。卒一九八五年"},
		{"只有已故标记也写卒标", formatBirthDeathCN("", "", "", "", "", "", "", "", "", "已故", "", "", "auto"), "卒"},
		{"在世无生卒不写卒标", formatBirthDeathCN("", "", "", "", "", "", "", "", "", "", "", "", "auto"), ""},
		{"在世只有生年不写卒标", formatBirthDeathCN("1950", "", "", "", "", "", "", "", "", "", "", "", "auto"), "生一九五〇"},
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

// 日期显示口径三态：auto=按各自记录历法（solar 显示公元）；lunar=统一农历；solar=统一公历。
func TestDateDisplayModeBookText(t *testing.T) {
	const (
		gBirth = "1981-11-14"
		lBirth = "一九八一年十月十八"
		zBirth = "辛酉"
		eBirth = "共和七十"
		hour   = "午"
	)
	// 默认关：该人记录为公历 → 谱书写公元日期
	if got := formatBirthDeathCN(gBirth, lBirth, zBirth, eBirth, hour, "solar", "", "", "", "", "", "", "auto"); got != "生公元1981年11月14日午时" {
		t.Errorf("solar/关：got %q", got)
	}
	// 打开农历显示：忽略个人记录历法，统一写农历
	if got := formatBirthDeathCN(gBirth, lBirth, zBirth, eBirth, hour, "solar", "", "", "", "", "", "", "lunar"); got != "生共和七十年辛酉十月十八日午时" {
		t.Errorf("solar/开：got %q", got)
	}
	// 图上简式同上：关按公历、开按农历
	if got := formatBirthDeathShort(gBirth, eBirth, "", "", "", "", "solar", "", "auto"); got != "生公元1981年" {
		t.Errorf("简式/solar/关：got %q", got)
	}
	if got := formatBirthDeathShort(gBirth, eBirth, "", "", "", "", "solar", "", "lunar"); got != "生共和七十年" {
		t.Errorf("简式/solar/开：got %q", got)
	}
	// 记录为空（旧数据默认）时，auto=沿用旧谱农历口径
	if got := formatBirthDeathCN(gBirth, lBirth, zBirth, eBirth, hour, "", "", "", "", "", "", "", "auto"); got != "生共和七十年辛酉十月十八日午时" {
		t.Errorf("空历法/auto：got %q", got)
	}
	if got := birthOnlyCN(gBirth, lBirth, zBirth, eBirth, hour, "solar", "auto"); got != "生公元1981年11月14日午时" {
		t.Errorf("birthOnlyCN/solar/auto：got %q", got)
	}
	if got := birthOnlyCN(gBirth, lBirth, zBirth, eBirth, hour, "solar", "lunar"); got != "生共和七十年辛酉十月十八日午时" {
		t.Errorf("birthOnlyCN/solar/lunar：got %q", got)
	}
	// 强制公历：即使该人记录为农历（或空），也按公历/公元显示
	if got := formatBirthDeathCN(gBirth, lBirth, zBirth, eBirth, hour, "lunar", "", "", "", "", "", "", "solar"); got != "生公元1981年11月14日午时" {
		t.Errorf("lunar 记录/solar 口径：got %q", got)
	}
	if got := formatBirthDeathShort(gBirth, eBirth, "", "", "", "", "lunar", "", "solar"); got != "生公元1981年" {
		t.Errorf("简式/lunar 记录/solar 口径：got %q", got)
	}
}
