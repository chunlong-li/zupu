package handler

import (
	"database/sql"
	"strings"
	"testing"

	_ "github.com/mattn/go-sqlite3"
)

// newOverlayTestDB 建立只含传记相关列的内存库，用于验证「条目优先于遗留列」的覆盖逻辑。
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
		`INSERT INTO spouses (id, member_id, biography) VALUES (1, 1, 'SP-LEGACY'), (2, 2, 'SP-ONLY')`,
		`INSERT INTO spouse_bio_entries (id, spouse_id, title, content, sort_order) VALUES (1, 1, '生平', '配偶正文', 0)`,
	}
	for _, s := range stmts {
		if _, err := database.Exec(s); err != nil {
			t.Fatalf("初始化语句失败 %q: %v", s, err)
		}
	}
	return database
}

// 配偶侧：有条目用「标题：内容」拼接，无条目保留遗留列。
func TestOverlaySpouseBioUsesEntries(t *testing.T) {
	database := newOverlayTestDB(t)
	spouses := []Spouse{{ID: 1, Biography: "SP-LEGACY"}, {ID: 2, Biography: "SP-ONLY"}}
	overlaySpouseBio(database, spouses)
	if got := spouses[0].Biography; got != "生平：配偶正文" {
		t.Fatalf("有条目者应使用条目拼接，实际 %q", got)
	}
	if got := spouses[1].Biography; got != "SP-ONLY" {
		t.Fatalf("无条目者应保留遗留列，实际 %q", got)
	}
}

// 谱树列表：成员由 ListWithSpouses 自身聚合（含 BiographyRaw），配偶由这里补齐。
func TestOverlayBioForListMembersAndSpouses(t *testing.T) {
	database := newOverlayTestDB(t)
	rows := []MemberWithSpouseList{
		{Member: Member{ID: 1, Biography: "LEGACY-OLD"}, Spouses: []Spouse{{ID: 1, Biography: "SP-LEGACY"}}},
		{Member: Member{ID: 2, Biography: "LEGACY-ONLY"}},
	}
	overlayBioForList(database, rows)

	if got := rows[0].Spouses[0].Biography; got != "生平：配偶正文" {
		t.Fatalf("配偶覆盖失败: %q", got)
	}
	if rows[0].Biography != "LEGACY-OLD" {
		t.Fatalf("成员侧不由本函数改写，实际 %q", rows[0].Biography)
	}
}

// 条目删空后应回落为遗留列（不把卡片正文变成空）——删库路径由 bio.go 同步清空遗留列。
func TestOverlayFallsBackWhenNoEntries(t *testing.T) {
	database := newOverlayTestDB(t)
	if _, err := database.Exec(`DELETE FROM spouse_bio_entries WHERE spouse_id = 1`); err != nil {
		t.Fatalf("删除条目失败: %v", err)
	}
	var got string
	if err := database.QueryRow(`SELECT COALESCE(biography,'') FROM spouses WHERE id=1`).Scan(&got); err != nil {
		t.Fatalf("读遗留列失败: %v", err)
	}
	if !strings.Contains(got, "SP-LEGACY") {
		t.Fatalf("遗留列不应被覆盖写库: %q", got)
	}
	spouses := []Spouse{{ID: 1, Biography: got}}
	overlaySpouseBio(database, spouses)
	if spouses[0].Biography != got {
		t.Fatalf("条目为空时应回落遗留列，实际 %q", spouses[0].Biography)
	}
}
