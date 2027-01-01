package handler

import "testing"

// 回归：开启「配偶显示本人姓名」后，name=王氏、given_name 空的配偶不能被退化成单姓「王」。
func TestChuiZhuSpousePersonalName(t *testing.T) {
	cases := []struct {
		name     string
		surname  string
		given    string
		fullName string
		want     string
	}{
		{"只写王氏", "王", "", "王氏", "王氏"},
		{"有名字", "王", "秀兰", "王氏", "王秀兰"},
		{"全名无氏", "", "", "公孙大娘", "公孙大娘"},
		{"只有姓", "王", "", "", "王氏"},
		// PR #9 兜底：given_name 只记「氏」或 name 只记「氏」时也不能丢氏
		{"given只记氏", "王", "氏", "", "王氏"},
		{"name只记氏", "", "", "氏", "氏"},
	}
	for _, c := range cases {
		got := chuiZhuSpousePersonalName(chuiZhuSpouse{name: c.fullName, surname: c.surname, givenName: c.given})
		if got != c.want {
			t.Errorf("%s: got %q want %q", c.name, got, c.want)
		}
	}
}
