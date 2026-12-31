// 已故判定（成员/配偶共用）：卒年四列（公历/农历/干支/年号含去世标记）
// 任一非空即已故，四列皆空才是在世。与后端 aliveCondSQL 同口径。
export function isDeceased(p) {
  if (!p) return false
  return ['death_gregorian', 'death_lunar', 'death_ganzhi', 'death_era']
    .some(k => String(p[k] || '').trim() !== '')
}

// 标记型已故（点「设已故」误点可撤销）：death_era='已故' 且无具体去世日期。
// 有具体日期/失考等标记的撤销不了，去编辑里改。
export function isMarkerOnlyDeceased(p) {
  if (!p) return false
  return String(p.death_era || '').trim() === '已故' &&
    ['death_gregorian', 'death_lunar', 'death_ganzhi'].every(k => String(p[k] || '').trim() === '')
}
