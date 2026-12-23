package db

import (
	"database/sql"
	"testing"

	_ "github.com/mattn/go-sqlite3"
)

// 婚次回填：只处理 sort_order<=0 的行，按既有显示顺序（正配→继配→侧室→id）从 1 起追加；
// 已有婚次的行不动；幂等（再跑一遍不变）。
func TestMigrateSpouseOrder(t *testing.T) {
	database, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	if _, err := database.Exec(`CREATE TABLE spouses (
		id INTEGER PRIMARY KEY, member_id INTEGER, type TEXT, sort_order INTEGER DEFAULT 0)`); err != nil {
		t.Fatal(err)
	}
	ins := func(id, mid int, typ string, order int) {
		if _, err := database.Exec(`INSERT INTO spouses (id, member_id, type, sort_order) VALUES (?,?,?,?)`, id, mid, typ, order); err != nil {
			t.Fatal(err)
		}
	}
	// 成员1：老数据（全 0），录入顺序 继配在前、正配在后 → 回填后应按 正配→继配 排 1、2
	ins(1, 1, "继配", 0)
	ins(2, 1, "正配", 0)
	ins(3, 1, "侧室", 0)
	// 成员2：已有婚次 1，再来一条没婚次的 → 追加为 2
	ins(4, 2, "正配", 1)
	ins(5, 2, "继配", 0)

	migrateSpouseOrder(database)
	check := map[int]int{1: 2, 2: 1, 3: 3, 4: 1, 5: 2}
	for id, want := range check {
		var got int
		if err := database.QueryRow(`SELECT sort_order FROM spouses WHERE id=?`, id).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Errorf("spouse %d sort_order = %d, want %d", id, got, want)
		}
	}
	// 幂等
	migrateSpouseOrder(database)
	for id, want := range check {
		var got int
		database.QueryRow(`SELECT sort_order FROM spouses WHERE id=?`, id).Scan(&got)
		if got != want {
			t.Errorf("幂等后 spouse %d sort_order = %d, want %d", id, got, want)
		}
	}
}

// 名分优先规范：旧版遗留的「继配第 1 任、正配第 2 任」升级后正配回到第 1 任；
// 正常的「正配在前」数据顺序不变；只有一个继配（没有正配）的老数据仍保留第 1 任；幂等。
func TestNormalizeSpouseOrder(t *testing.T) {
	database, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	if _, err := database.Exec(`CREATE TABLE spouses (
		id INTEGER PRIMARY KEY, member_id INTEGER, type TEXT, sort_order INTEGER DEFAULT 0)`); err != nil {
		t.Fatal(err)
	}
	ins := func(id, mid int, typ string, order int) {
		if _, err := database.Exec(`INSERT INTO spouses (id, member_id, type, sort_order) VALUES (?,?,?,?)`, id, mid, typ, order); err != nil {
			t.Fatal(err)
		}
	}
	ins(1, 1, "继配", 1) // 旧版被上移到第 1 任的继配
	ins(2, 1, "正配", 2)
	ins(3, 2, "正配", 1) // 正常数据（顺序不变）
	ins(4, 2, "继配", 2)
	ins(5, 3, "正配", 0) // 老数据（无婚次）
	ins(6, 3, "继配", 0)
	ins(7, 4, "继配", 1) // 只有一个继配，保留第 1 任

	migrateSpouseOrder(database)
	normalizeSpouseOrder(database)
	want := map[int]int{1: 2, 2: 1, 3: 1, 4: 2, 5: 1, 6: 2, 7: 1}
	check := func(stage string) {
		t.Helper()
		for id, w := range want {
			var got int
			if err := database.QueryRow(`SELECT sort_order FROM spouses WHERE id=?`, id).Scan(&got); err != nil {
				t.Fatal(err)
			}
			if got != w {
				t.Errorf("%s：spouse %d sort_order = %d, want %d", stage, id, got, w)
			}
		}
	}
	check("名分规范后")
	normalizeSpouseOrder(database)
	check("幂等后")
}
