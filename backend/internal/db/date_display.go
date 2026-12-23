package db

import (
	"database/sql"
	"strings"
)

// 日期显示口径（settings.date_display_mode）三态取值：
//
//	auto  = 按各人记录自己的历法（birth_calendar/death_calendar='solar' 显示公历，空/其它按农历）
//	solar = 全部按公历/公元显示
//	lunar = 全部按农历行文显示
//
// 只影响显示与谱书行文，不修改 members/spouses 里的任何日期值。
const (
	DateDisplayAuto  = "auto"
	DateDisplaySolar = "solar"
	DateDisplayLunar = "lunar"
)

// NormalizeDateDisplayMode 规范化三态设置值；非法或空串返回空串。
func NormalizeDateDisplayMode(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case DateDisplayAuto:
		return DateDisplayAuto
	case DateDisplaySolar:
		return DateDisplaySolar
	case DateDisplayLunar:
		return DateDisplayLunar
	}
	return ""
}

// DateDisplayMode 读取日期显示口径（settings.date_display_mode，默认 auto）。
// 迁移兼容：新键缺失/非法时回退旧键 date_display_lunar（1/true → lunar，0/无 → auto），
// 保证老库升级后行为不突变。
func DateDisplayMode(database *sql.DB) string {
	var v string
	if err := database.QueryRow(`SELECT COALESCE((SELECT value FROM settings WHERE key = 'date_display_mode'), '')`).Scan(&v); err == nil {
		if m := NormalizeDateDisplayMode(v); m != "" {
			return m
		}
	}
	var old string
	if err := database.QueryRow(`SELECT COALESCE((SELECT value FROM settings WHERE key = 'date_display_lunar'), '')`).Scan(&old); err == nil {
		if IsSettingTruthy(old) {
			return DateDisplayLunar
		}
	}
	return DateDisplayAuto
}

// IsSettingTruthy 兼容 0/1 与 true/false 两种存法。
func IsSettingTruthy(v string) bool {
	v = strings.ToLower(strings.TrimSpace(v))
	return v == "1" || v == "true"
}

// migrateDateDisplayMode 把老库的旧键 date_display_lunar 固化到新键 date_display_mode（幂等）。
// 新键已存在且合法时不动；否则旧键 1/true → lunar，其余（0/无）→ auto。
func migrateDateDisplayMode(database *sql.DB) {
	var current string
	if err := database.QueryRow(`SELECT value FROM settings WHERE key = 'date_display_mode'`).Scan(&current); err == nil {
		if NormalizeDateDisplayMode(current) != "" {
			return
		}
	}
	mode := DateDisplayAuto
	var old string
	if err := database.QueryRow(`SELECT value FROM settings WHERE key = 'date_display_lunar'`).Scan(&old); err == nil && IsSettingTruthy(old) {
		mode = DateDisplayLunar
	}
	database.Exec(`INSERT OR REPLACE INTO settings (key, value) VALUES ('date_display_mode', ?)`, mode)
}
