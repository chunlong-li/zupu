package handler

import (
	"strings"
	"testing"
)

// 配偶名稱关时传统写法：surname 空但 name 全名也要写「王氏」，否则开关看起来无效。
func TestChuiZhuSpouseTraditionalName(t *testing.T) {
	cases := []struct {
		name string
		in   chuiZhuSpouse
		want string
	}{
		{"有姓", chuiZhuSpouse{surname: "王", givenName: "秀兰", name: "王秀兰"}, "王氏"},
		{"无姓全名", chuiZhuSpouse{name: "王秀兰"}, "王氏"},
		{"无姓复姓全名", chuiZhuSpouse{name: "欧阳秀兰"}, "欧阳氏"},
		{"只记王氏", chuiZhuSpouse{surname: "王", givenName: "氏", name: "王氏"}, "王氏"},
		{"只记氏", chuiZhuSpouse{name: "氏"}, "氏"},
		{"空", chuiZhuSpouse{}, ""},
	}
	for _, c := range cases {
		if got := chuiZhuSpouseName(c.in); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
	if got := chuiZhuSpousePersonalName(chuiZhuSpouse{name: "王秀兰"}); got != "王秀兰" {
		t.Errorf("本人姓名应保留全名: %q", got)
	}
}

// 配偶名稱开时本人姓名：given_name 为空、name 只记「王氏」须保持王氏，
// 不能拿 surname 单字拼成「王」把氏丢掉；有 given_name 才拼全名。
func TestChuiZhuSpousePersonalName(t *testing.T) {
	cases := []struct {
		name string
		in   chuiZhuSpouse
		want string
	}{
		{"given空只记王氏", chuiZhuSpouse{surname: "王", givenName: "", name: "王氏"}, "王氏"},
		{"given为氏只记王氏", chuiZhuSpouse{surname: "王", givenName: "氏", name: "王氏"}, "王氏"},
		{"有given拼全名", chuiZhuSpouse{surname: "王", givenName: "秀兰", name: "王氏"}, "王秀兰"},
		{"name已是全名", chuiZhuSpouse{surname: "王", givenName: "秀兰", name: "王秀兰"}, "王秀兰"},
		{"无姓全名", chuiZhuSpouse{name: "王秀兰"}, "王秀兰"},
		{"只记氏", chuiZhuSpouse{name: "氏"}, "氏"},
		{"空", chuiZhuSpouse{}, ""},
	}
	for _, c := range cases {
		if got := chuiZhuSpousePersonalName(c.in); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

// 垂珠「显示卒年」关时用的无卒年文本：只生年，无卒年/寿数；葬地独立字段下发。
func TestChuiZhuNoDeathText(t *testing.T) {
	n := &chuiZhuNode{
		id: 1, name: "李甲", birth: "1950", death: "1985", burial: "祖茔",
		spouses: []chuiZhuSpouse{{id: 2, name: "王秀兰", birth: "1952", death: "1990", burial: "祖茔"}},
	}
	m := chuiZhuToMember(n, "auto")
	if !strings.Contains(m.BirthDeath, "卒") || !strings.Contains(m.BirthDeathShort, "卒") {
		t.Errorf("默认文本应含卒年: %q / %q", m.BirthDeath, m.BirthDeathShort)
	}
	for _, got := range []string{m.BirthDeathNoDeath, m.BirthDeathShortNoDeath} {
		if strings.Contains(got, "卒") || strings.Contains(got, "寿") || !strings.Contains(got, "生") {
			t.Errorf("无卒年文本不应含卒/寿且应保留生年: %q", got)
		}
	}
	if len(m.Spouses) != 1 {
		t.Fatalf("配偶数 %d", len(m.Spouses))
	}
	sp := m.Spouses[0]
	if sp.Name != "王氏" || sp.PersonalName != "王秀兰" {
		t.Errorf("配偶传统/本人姓名: %q / %q", sp.Name, sp.PersonalName)
	}
	if strings.Contains(sp.BirthDeathNoDeath, "卒") || strings.Contains(sp.BirthDeathNoDeath, "葬") || !strings.Contains(sp.Burial, "祖茔") {
		t.Errorf("配偶无卒年文本应去卒去葬、葬地独立下发: %q / %q", sp.BirthDeathNoDeath, sp.Burial)
	}
	if !m.Deceased || !sp.Deceased || !m.DeathKnown {
		t.Errorf("具体卒年应下发 deceased/death_known: m=%+v sp=%+v", m, sp)
	}
}

// 标记型已故（批量设已故 death_era='已故'、无具体日期）：垂珠接口必须下发
// deceased=true 且生卒文本带裸「卒」标，否则生卒开关开/关在垂珠毫无区别（问题3）。
// 无卒年文本（旧字段）仍不得带卒；在世者不得带卒标。
func TestChuiZhuMarkerDeceased(t *testing.T) {
	n := &chuiZhuNode{
		id: 1, name: "李甲", birthEra: "一九五〇", deathEra: "已故",
		spouses: []chuiZhuSpouse{{id: 2, name: "王氏", deathEra: "失考"}},
	}
	m := chuiZhuToMember(n, "auto")
	if !m.Deceased || m.DeathKnown {
		t.Errorf("标记型已故 deceased 应 true、death_known 应 false: %+v", m)
	}
	if !strings.Contains(m.BirthDeath, "卒") || strings.Contains(m.BirthDeath, "失考") || !strings.Contains(m.BirthDeathShort, "卒") {
		t.Errorf("标记型已故生卒应带卒标不带失考: bd=%q short=%q", m.BirthDeath, m.BirthDeathShort)
	}
	if strings.Contains(m.BirthDeathNoDeath, "卒") || strings.Contains(m.BirthDeathShortNoDeath, "卒") {
		t.Errorf("无卒年文本不应含卒: %q / %q", m.BirthDeathNoDeath, m.BirthDeathShortNoDeath)
	}
	if len(m.Spouses) != 1 || !m.Spouses[0].Deceased || m.Spouses[0].BirthDeath != "卒" {
		t.Errorf("标记型已故配偶应下发 deceased 且生卒=卒: %+v", m.Spouses)
	}
	alive := chuiZhuToMember(&chuiZhuNode{id: 3, name: "李乙", birth: "1980"}, "auto")
	if alive.Deceased || strings.Contains(alive.BirthDeath, "卒") || strings.Contains(alive.BirthDeathShort, "卒") {
		t.Errorf("在世者不应带卒标: %+v", alive)
	}
}
