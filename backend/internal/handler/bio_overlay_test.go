package handler

import (
	"database/sql"
	"strings"
	"testing"

	_ "github.com/mattn/go-sqlite3"
)

// newOverlayTestDB 建立只含传记相关列的内存库，用于验证“条目优先于遗留列”的覆盖逻辑。
func newOverlayTestDB(t *testing.T) *sql.DB {
	t.Helper()
	database, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatalf("打开内存库失败: %v", err)
	}
	t.Cleanup(func() { _ = database.Close() })
	stmts := []string{
		`CREATE TABLE members (id INTEGER PRIMARY KEY, biography TEXT)`,
		`CREATE TABLE member_bio_entries (id INTEGER PRIMARY KEY, member_id INTEGER, title TEXT, content TEXT, sort_order INTEGER)`,
		`CREATE TABLE spouses (id INTEGER PRIMARY KEY, member_id INTEGER, biography TEXT)`,
		`CREATE TABLE spouse_bio_entries (id INTEGER PRIMARY KEY, spouse_id INTEGER, title TEXT, content TEXT, sort_order INTEGER)`,
		`INSERT INTO members (id, biography) VALUES (1, 'LEGACY-OLD'), (2, 'LEGACY-ONLY')`,
		`INSERT INTO member_bio_entries (id, member_id, title, content, sort_order) VALUES (1, 1, '生平', '正文一', 0), (2, 1, '考证', '考证二', 1)`,
		`INSERT INTO spouses (id, member_id, biography) VALUES (1, 1, 'SP-LEGACY')`,
		`INSERT INTO spouse_bio_entries (id, spouse_id, title, content, sort_order) VALUES (1, 1, '生平', '配偶正文', 0)`,
	}
	for _, s := range stmts {
		if _, err := database.Exec(s); err != nil {
			t.Fatalf("初始化语句失败 %q: %v", s, err)
		}
	}
	return database
}

func TestOverlayMemberBioUsesEntries(t *testing.T) {
	database := newOverlayTestDB(t)
	list := []Member{{ID: 1, Biography: "LEGACY-OLD"}, {ID: 2, Biography: "LEGACY-ONLY"}}
	overlayMemberBio(database, list)
	if got := list[0].Biography; got != "正文一\n考证二" {
		t.Fatalf("有条目者应使用条目拼接，实际 %q", got)
	}
	if got := list[1].Biography; got != "LEGACY-ONLY" {
		t.Fatalf("无条目者应保留遗留列，实际 %q", got)
	}
}

func TestOverlayMemberBioOne(t *testing.T) {
	database := newOverlayTestDB(t)
	m := Member{ID: 1, Biography: "LEGACY-OLD"}
	overlayMemberBioOne(database, &m)
	if m.Biography != "正文一\n考证二" {
		t.Fatalf("单条覆盖失败，实际 %q", m.Biography)
	}
}

func TestOverlayBioForListAndSpouse(t *testing.T) {
	database := newOverlayTestDB(t)
	rows := []MemberWithSpouseList{
		{Member: Member{ID: 1, Biography: "LEGACY-OLD"}, Spouses: []Spouse{{ID: 1, Biography: "SP-LEGACY"}}},
		{Member: Member{ID: 2, Biography: "LEGACY-ONLY"}},
	}
	overlayBioForList(database, rows)
	if !strings.Contains(rows[0].Biography, "正文一") || strings.Contains(rows[0].Biography, "LEGACY") {
		t.Fatalf("树图列表成员覆盖失败: %q", rows[0].Biography)
	}
	if rows[0].Spouses[0].Biography != "配偶正文" {
		t.Fatalf("配偶覆盖失败: %q", rows[0].Spouses[0].Biography)
	}
	if rows[1].Biography != "LEGACY-ONLY" {
		t.Fatalf("无条目者不应被清空: %q", rows[1].Biography)
	}
}

// 条目删空后，覆盖应回落为遗留列（不把卡片正文变成空）。
func TestOverlayFallsBackWhenNoEntries(t *testing.T) {
	database := newOverlayTestDB(t)
	if _, err := database.Exec(`DELETE FROM member_bio_entries WHERE member_id = 1`); err != nil {
		t.Fatalf("删除条目失败: %v", err)
	}
	m := Member{ID: 1, Biography: "LEGACY-OLD"}
	overlayMemberBioOne(database, &m)
	if m.Biography != "LEGACY-OLD" {
		t.Fatalf("条目为空时应回落遗留列，实际 %q", m.Biography)
	}
}
