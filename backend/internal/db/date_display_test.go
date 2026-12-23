package db

import (
	"database/sql"
	"testing"

	_ "github.com/mattn/go-sqlite3"
)

func openSettingsTestDB(t *testing.T) *sql.DB {
	t.Helper()
	database, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { database.Close() })
	if _, err := database.Exec(`CREATE TABLE settings (key VARCHAR(64) PRIMARY KEY, value TEXT DEFAULT '')`); err != nil {
		t.Fatalf("create settings: %v", err)
	}
	return database
}

func setSetting(t *testing.T, database *sql.DB, key, value string) {
	t.Helper()
	if _, err := database.Exec(`INSERT OR REPLACE INTO settings (key, value) VALUES (?, ?)`, key, value); err != nil {
		t.Fatalf("set %s: %v", key, err)
	}
}

func TestDateDisplayModeFallback(t *testing.T) {
	cases := []struct {
		name   string
		newKey string
		oldKey string
		hasOld bool
		want   string
	}{
		{"空库默认 auto", "", "", false, DateDisplayAuto},
		{"新键 solar", "solar", "", false, DateDisplaySolar},
		{"新键 lunar", "lunar", "", false, DateDisplayLunar},
		{"新键 auto", "auto", "", false, DateDisplayAuto},
		{"旧键 1 → lunar", "", "1", true, DateDisplayLunar},
		{"旧键 true → lunar", "", "true", true, DateDisplayLunar},
		{"旧键 0 → auto", "", "0", true, DateDisplayAuto},
		{"旧键缺失 → auto", "", "", false, DateDisplayAuto},
		{"新键优先于旧键", "solar", "1", true, DateDisplaySolar},
		{"新键非法回退旧键", "bogus", "1", true, DateDisplayLunar},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			database := openSettingsTestDB(t)
			if c.newKey != "" {
				setSetting(t, database, "date_display_mode", c.newKey)
			}
			if c.hasOld {
				setSetting(t, database, "date_display_lunar", c.oldKey)
			}
			if got := DateDisplayMode(database); got != c.want {
				t.Errorf("DateDisplayMode() = %q, want %q", got, c.want)
			}
		})
	}
}

func TestMigrateDateDisplayMode(t *testing.T) {
	cases := []struct {
		name   string
		oldKey string
		hasOld bool
		want   string
	}{
		{"旧键 1 → lunar", "1", true, DateDisplayLunar},
		{"旧键 0 → auto", "0", true, DateDisplayAuto},
		{"无旧键 → auto", "", false, DateDisplayAuto},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			database := openSettingsTestDB(t)
			if c.hasOld {
				setSetting(t, database, "date_display_lunar", c.oldKey)
			}
			migrateDateDisplayMode(database)
			var got string
			if err := database.QueryRow(`SELECT value FROM settings WHERE key = 'date_display_mode'`).Scan(&got); err != nil {
				t.Fatalf("read migrated mode: %v", err)
			}
			if got != c.want {
				t.Errorf("migrated mode = %q, want %q", got, c.want)
			}
			// 幂等：再跑一次不变
			migrateDateDisplayMode(database)
			if err := database.QueryRow(`SELECT value FROM settings WHERE key = 'date_display_mode'`).Scan(&got); err != nil {
				t.Fatalf("read migrated mode (second): %v", err)
			}
			if got != c.want {
				t.Errorf("migrated mode after second run = %q, want %q", got, c.want)
			}
		})
	}
}

func TestMigrateDateDisplayModeKeepsExistingNewKey(t *testing.T) {
	database := openSettingsTestDB(t)
	setSetting(t, database, "date_display_mode", "solar")
	setSetting(t, database, "date_display_lunar", "1")
	migrateDateDisplayMode(database)
	var got string
	if err := database.QueryRow(`SELECT value FROM settings WHERE key = 'date_display_mode'`).Scan(&got); err != nil {
		t.Fatalf("read: %v", err)
	}
	if got != DateDisplaySolar {
		t.Errorf("已存在的新键被覆盖：got %q, want %q", got, DateDisplaySolar)
	}
}
