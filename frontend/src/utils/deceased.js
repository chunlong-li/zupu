// 已故判定（成员/配偶共用）：与后端统计口径一致（member_extra.go Stats 的
// alive = death_gregorian 与 death_era 皆空）。去世标记（已故/已逝/失考等）
// 存放在 death_era，年号纪年卒年也存 death_era，均算已故；
// death_lunar/death_ganzhi 是日期的派生列，不单独作为判定依据。
export function isDeceased(p) {
  if (!p) return false
  return String(p.death_gregorian || '').trim() !== '' || String(p.death_era || '').trim() !== ''
}
