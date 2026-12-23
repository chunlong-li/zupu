package handler

import (
	"strings"
	"testing"
)

func TestCnLifespan(t *testing.T) {
	cases := map[int]string{
		3: "三", 9: "九", 10: "十", 17: "十七", 20: "二十", 21: "二十一",
		63: "六十三", 77: "七十七", 98: "九十八",
		100: "一百", 102: "一百零二", 110: "一百一十", 123: "一百二十三",
	}
	for n, want := range cases {
		if got := cnLifespan(n); got != want {
			t.Errorf("cnLifespan(%d) = %q, want %q", n, got, want)
		}
	}
	if got := cnLifespan(0); got != "" {
		t.Errorf("cnLifespan(0) 应为空，实际 %q", got)
	}
}

func TestHasLifespanInText(t *testing.T) {
	yes := []string{
		"……时卒 寿九十八岁 葬鹤羽岭",
		"……卒寿六十三 岁",
		"……时卒寿七十 岁葬",
		"……时卒年 五十九岁",
		"享年九十八岁",
		"壽九十歲",
	}
	for _, s := range yes {
		if !hasLifespanInText(s) {
			t.Errorf("应识别出寿数: %q", s)
		}
	}
	no := []string{
		"",
		"……一四四〇年十月十四日亥时卒",
		"一四一二年五月十一日酉时生 一四七一年三月二日寅时卒",
		"寿字未详",
		"卒年不详",
	}
	for _, s := range no {
		if hasLifespanInText(s) {
			t.Errorf("不应识别出寿数: %q", s)
		}
	}
}

func TestLifespanFromYears(t *testing.T) {
	if got := lifespanFromYears("1331-03-27", "1428-08-15"); got != 98 {
		t.Errorf("益公虚岁应为 98，实际 %d", got)
	}
	if got := lifespanFromYears("", "1459-08-12"); got != 0 {
		t.Errorf("缺生年应为 0，实际 %d", got)
	}
	if got := lifespanFromYears("1963-04-01", "1440-10-14"); got != 0 {
		t.Errorf("卒早于生应为 0，实际 %d", got)
	}
	if got := lifespanFromYears("1950", "1990"); got != 41 {
		t.Errorf("纯年份应为 41，实际 %d", got)
	}
}

func TestBirthDeathWithAge(t *testing.T) {
	bd := "生一三三一年二月十九。卒宣德三年七月初五"
	// 小传没写寿数 → 补上
	if got := birthDeathWithAge(bd, 98, "封始祖 益公 …… 迁居武冈"); got != bd+"。寿九十八岁" {
		t.Errorf("应补寿数，实际 %q", got)
	}
	// 小传已写寿数 → 不重复
	if got := birthDeathWithAge(bd, 98, "……寿九十八岁 葬鹤羽岭"); got != bd {
		t.Errorf("小传已有寿数时不应重复，实际 %q", got)
	}
	// 只有生、没有卒 → 不算已故
	if got := birthDeathWithAge("生一九五〇年", 98, ""); got != "生一九五〇年" {
		t.Errorf("未载卒年不应补寿，实际 %q", got)
	}
	// 寿数未知 → 不补
	if got := birthDeathWithAge(bd, 0, ""); got != bd {
		t.Errorf("寿数未知不应补，实际 %q", got)
	}
	// 空串原样返回
	if got := birthDeathWithAge("", 98, ""); got != "" {
		t.Errorf("空串应原样返回，实际 %q", got)
	}
}

func TestSpouseBirthDeath(t *testing.T) {
	cases := []struct{ bd, burial, want string }{
		{"生一三三五。卒一四二五。寿九十一岁", "青螺山背后野猪林", "生一三三五。卒一四二五。寿九十一岁。葬青螺山背后野猪林"},
		{"生一三六二。卒一四六八", "", "生一三六二。卒一四六八"},
		{"", "老祖坪头排", "葬老祖坪头排"},
	}
	for _, c := range cases {
		if got := spouseBirthDeath(c.bd, c.burial); got != c.want {
			t.Errorf("spouseBirthDeath(%q,%q) = %q, want %q", c.bd, c.burial, got, c.want)
		}
	}
}

func TestStripBurialClause(t *testing.T) {
	bio := "妣肖氏 一三四八年六月十五日子时生一 四三二年七月十五日子时卒寿八十四岁葬青螺山背后野猪林 辛乙向兼癸酉卯 生子五尧用 明 亮 庆"
	if got := stripBurialClause(bio, "青螺山背后野猪林辛乙向兼癸酉卯"); strings.Contains(got, "葬青螺山") {
		t.Errorf("重复葬地未删除: %q", got)
	} else if !strings.Contains(got, "生子五尧用") {
		t.Errorf("误删后段文字: %q", got)
	}
	plain := "梁氏 勤俭持家 寿八十六岁"
	if got := stripBurialClause(plain, "高庙后虎形头排"); got != plain {
		t.Errorf("无葬地不应改动: %q", got)
	}
	if got := stripBurialClause("", "某地"); got != "" {
		t.Errorf("空生平应返回空: %q", got)
	}
}
