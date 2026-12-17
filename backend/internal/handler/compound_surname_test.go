package handler

import (
	"testing"
	"unicode/utf8"
)

// 复姓表自检：只收两字、无重复；判定函数只认「前两字 + 后面还有名」。
func TestCompoundSurnameList(t *testing.T) {
	seen := map[string]bool{}
	for _, s := range compoundSurnameList {
		if n := utf8.RuneCountInString(s); n != 2 {
			t.Errorf("复姓表含非两字条目：%q（%d 字）", s, n)
		}
		if seen[s] {
			t.Errorf("复姓表重复条目：%q", s)
		}
		seen[s] = true
		if !IsCompoundSurname(s) {
			t.Errorf("IsCompoundSurname 漏判：%q", s)
		}
	}
	if len(compoundSurnameList) < 60 {
		t.Errorf("复姓表条目过少：%d", len(compoundSurnameList))
	}
}

func TestSplitCompoundSurname(t *testing.T) {
	cases := []struct {
		name    string
		wantSur string
		wantGiv string
		ok      bool
	}{
		{"欧阳修", "欧阳", "修", true},
		{"司马光", "司马", "光", true},
		{"上官婉儿", "上官", "婉儿", true},
		{"李陈某某", "", "", false}, // 四字但前两字不是复姓
		{"李国栋", "", "", false},
		{"欧阳", "", "", false}, // 只有两字，不当人名做复姓提示
		{"欧", "", "", false},
		{"", "", "", false},
	}
	for _, c := range cases {
		sur, giv, ok := SplitCompoundSurname(c.name)
		if sur != c.wantSur || giv != c.wantGiv || ok != c.ok {
			t.Errorf("SplitCompoundSurname(%q) = (%q,%q,%v)，期望 (%q,%q,%v)",
				c.name, sur, giv, ok, c.wantSur, c.wantGiv, c.ok)
		}
	}
}

func TestNormalizeCompoundMode(t *testing.T) {
	for in, want := range map[string]string{
		"apply": compoundModeApply, "是的": "", "ignore": compoundModeIgnore,
		"": "", "bogus": "",
	} {
		if got := normalizeCompoundMode(in); got != want {
			t.Errorf("normalizeCompoundMode(%q) = %q，期望 %q", in, got, want)
		}
	}
}
