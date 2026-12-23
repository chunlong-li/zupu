package handler

import (
	"database/sql"
	"testing"

	_ "github.com/mattn/go-sqlite3"
)

func TestNormalizeMaritalStatus(t *testing.T) {
	cases := map[string]string{
		"": "", "  ": "", "未填": "", "未填/在婚": "",
		"在婚": "在婚", "已婚": "在婚",
		"丧偶": "丧偶", "喪偶": "丧偶",
		"离婚": "离婚", "離婚": "离婚", "离异": "离婚",
		"改嫁": "改嫁", "改适": "改嫁", "改適": "改嫁",
		"未详": "未详", "未詳": "未详", "不详": "未详",
		"乱七八糟": "",
	}
	for in, want := range cases {
		if got := normalizeMaritalStatus(in); got != want {
			t.Errorf("normalizeMaritalStatus(%q) = %q, want %q", in, got, want)
		}
	}
}

// 丧偶自动推断：未填 + 有卒年 → 丧偶；手动设「在婚」后以手动为准，不再自动丧偶。
func TestEffectiveSpouseMarital(t *testing.T) {
	cases := []struct {
		name      string
		status    string
		dg, dl, e string
		want      string
		wantAuto  bool
	}{
		{"未填无卒年→在婚", "", "", "", "", "在婚", false},
		{"未填有卒年→自动丧偶", "", "1990", "", "", "丧偶", true},
		{"未填有去世标记→自动丧偶", "", "", "", "已故", "丧偶", true},
		{"未填有农历卒年→自动丧偶", "", "", "一九九〇年", "", "丧偶", true},
		{"手动丧偶", "丧偶", "", "", "", "丧偶", false},
		{"手动在婚覆盖卒年", "在婚", "1990", "", "", "在婚", false},
		{"手动离婚", "离婚", "1990", "", "", "离婚", false},
		{"手动改嫁", "改嫁", "", "", "", "改嫁", false},
		{"手动未详", "未详", "", "", "", "未详", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, auto := effectiveSpouseMarital(c.status, c.dg, c.dl, c.e)
			if got != c.want || auto != c.wantAuto {
				t.Errorf("effectiveSpouseMarital(%q,%q,%q,%q) = (%q,%v), want (%q,%v)",
					c.status, c.dg, c.dl, c.e, got, auto, c.want, c.wantAuto)
			}
		})
	}
}

func TestSpouseMaritalMark(t *testing.T) {
	cases := map[string]string{
		"在婚": "", "丧偶": "卒", "离婚": "离", "改嫁": "改适", "未详": "未详",
	}
	for in, want := range cases {
		if got := spouseMaritalMark(in); got != want {
			t.Errorf("spouseMaritalMark(%q) = %q, want %q", in, got, want)
		}
	}
	// 自动推断的丧偶也标「卒」
	eff, _ := effectiveSpouseMarital("", "1990", "", "")
	if spouseMaritalMark(eff) != "卒" {
		t.Errorf("自动丧偶应标「卒」，got %q", spouseMaritalMark(eff))
	}
}

func TestSpouseStatusClosed(t *testing.T) {
	if spouseStatusClosed("", "", "", "") {
		t.Errorf("在婚不应算已结束婚姻")
	}
	for _, st := range []string{"丧偶", "离婚", "改嫁"} {
		if !spouseStatusClosed(st, "", "", "") {
			t.Errorf("%s 应算已结束婚姻", st)
		}
	}
	if !spouseStatusClosed("", "1990", "", "") {
		t.Errorf("未填+卒年（自动丧偶）应算已结束婚姻")
	}
	if spouseStatusClosed("在婚", "1990", "", "") {
		t.Errorf("手动在婚不应算已结束婚姻")
	}
}

// 排序：有婚次按 sort_order；没有婚次的（导入/老接口）排最后，再按 正配→继配→侧室→id。
func TestSpouseOrderClause(t *testing.T) {
	db, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`CREATE TABLE spouses (id INTEGER PRIMARY KEY, member_id INTEGER, type TEXT, sort_order INTEGER DEFAULT 0)`); err != nil {
		t.Fatal(err)
	}
	insert := func(id int, typ string, order int) {
		if _, err := db.Exec(`INSERT INTO spouses (id, member_id, type, sort_order) VALUES (?,1,?,?)`, id, typ, order); err != nil {
			t.Fatal(err)
		}
	}
	insert(1, "正配", 0)
	insert(2, "继配", 0)
	insert(3, "侧室", 0)
	insert(4, "继配", 2)
	insert(5, "正配", 1)
	rows, err := db.Query(`SELECT id FROM spouses` + spouseOrderClause)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	got := []int{}
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		got = append(got, id)
	}
	// 有婚次：5(sort=1) → 4(sort=2)；没婚次的排最后，按 正配→继配→侧室→id：1 → 2 → 3
	want := []int{5, 4, 1, 2, 3}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("order got %v, want %v", got, want)
		}
	}
	// 老数据（全部 sort_order=0）顺序与改前完全一致
	for _, id := range []int{1, 2, 3, 4, 5} {
		db.Exec(`UPDATE spouses SET sort_order=0 WHERE id=?`, id)
	}
	rows2, _ := db.Query(`SELECT id FROM spouses` + spouseOrderClause)
	defer rows2.Close()
	got2 := []int{}
	for rows2.Next() {
		var id int
		rows2.Scan(&id)
		got2 = append(got2, id)
	}
	want2 := []int{1, 5, 2, 4, 3}
	for i := range want2 {
		if got2[i] != want2[i] {
			t.Fatalf("老数据顺序 got %v, want %v", got2, want2)
		}
	}
}
