package handler

import "strings"

// 婚姻状态（spouses.marital_status）口径：
//
//	""      = 未填（老数据；有卒年 → 自动推断为「丧偶」）
//	"在婚"  = 显式在婚（用于覆盖自动推断，手动设了就以手动为准）
//	"丧偶" / "离婚" / "改嫁" / "未详"
//
// 「在婚」单独存值是为了能和「未填」区分：未填 + 有卒年 → 自动丧偶；
// 用户手动改为「在婚」后必须保持「在婚」，不能被卒年重新自动推断成丧偶。
const (
	SpouseMaritalMarried   = "在婚"
	SpouseMaritalWidowed   = "丧偶"
	SpouseMaritalDivorced  = "离婚"
	SpouseMaritalRemarried = "改嫁"
	SpouseMaritalUnknown   = "未详"
)

// normalizeMaritalStatus 归一婚姻状态：繁体/别名 → 标准值；非法值当未填。
func normalizeMaritalStatus(v string) string {
	s := strings.TrimSpace(v)
	switch s {
	case "", "未填", "未填/在婚":
		return ""
	case "在婚", "已婚", "婚内":
		return SpouseMaritalMarried
	case "丧偶", "喪偶", "鳏", "寡":
		return SpouseMaritalWidowed
	case "离婚", "離婚", "离异", "離異", "离":
		return SpouseMaritalDivorced
	case "改嫁", "改适", "改適", "再嫁":
		return SpouseMaritalRemarried
	case "未详", "未詳", "不详", "不詳":
		return SpouseMaritalUnknown
	}
	return ""
}

// spouseHasDeathInfo 配偶这一行是否有卒年信息（含「已故/失考」等去世标记）。
func spouseHasDeathInfo(deathG, deathL, deathE string) bool {
	return strings.TrimSpace(deathG) != "" || strings.TrimSpace(deathL) != "" || strings.TrimSpace(deathE) != ""
}

// effectiveSpouseMarital 有效婚姻状态：
//   - 显式填了（在婚/丧偶/离婚/改嫁/未详）→ 以填写为准；
//   - 未填 + 有卒年 → 自动推断「丧偶」；
//   - 未填 + 无卒年 → 在婚。
//
// auto 表示是自动推断出来的（未填 + 有卒年）。
func effectiveSpouseMarital(status, deathG, deathL, deathE string) (effective string, auto bool) {
	st := normalizeMaritalStatus(status)
	if st != "" {
		return st, false
	}
	if spouseHasDeathInfo(deathG, deathL, deathE) {
		return SpouseMaritalWidowed, true
	}
	return SpouseMaritalMarried, false
}

// spouseMaritalMark 显示括注：丧偶→卒、离婚→离、改嫁→改适、未详→未详、在婚→空。
func spouseMaritalMark(effective string) string {
	switch effective {
	case SpouseMaritalWidowed:
		return "卒"
	case SpouseMaritalDivorced:
		return "离"
	case SpouseMaritalRemarried:
		return "改适"
	case SpouseMaritalUnknown:
		return "未详"
	}
	return ""
}

// spouseStatusClosed 是否属于「已结束的婚姻」（丧偶/离婚/改嫁，含自动推断的丧偶）。
// 用于数据体检：有这类记录的，多个「正配」不算异常。
func spouseStatusClosed(status, deathG, deathL, deathE string) bool {
	eff, _ := effectiveSpouseMarital(status, deathG, deathL, deathE)
	return eff == SpouseMaritalWidowed || eff == SpouseMaritalDivorced || eff == SpouseMaritalRemarried
}

// fillMaritalDerived 计算接口返回的派生字段（marital_effective / marital_mark / marital_auto）。
func (s *Spouse) fillMaritalDerived() {
	s.MaritalStatus = normalizeMaritalStatus(s.MaritalStatus)
	eff, auto := effectiveSpouseMarital(s.MaritalStatus, s.DeathGregorian, s.DeathLunar, s.DeathEra)
	s.MaritalEffective = eff
	s.MaritalAuto = auto
	s.MaritalMark = spouseMaritalMark(eff)
}

// spouseOrderClause 配偶排序 SQL：按婚次（sort_order）升序；没有婚次的老/导入数据排最后，
// 再按传统名分（正配→继配→侧室）与 id 兜底，保证老数据顺序与改前一致。
const spouseOrderColumns = `CASE WHEN COALESCE(sort_order,0) > 0 THEN 0 ELSE 1 END, COALESCE(sort_order,0),` +
	` CASE type WHEN '正配' THEN 1 WHEN '继配' THEN 2 WHEN '繼配' THEN 2 WHEN '侧室' THEN 3 WHEN '側室' THEN 3 ELSE 4 END, id`

const spouseOrderClause = ` ORDER BY ` + spouseOrderColumns
