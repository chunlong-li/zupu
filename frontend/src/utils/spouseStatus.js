/**
 * 配偶婚姻状态公共口径（与后端 handler/spouse_status.go 一致）
 *
 * 存储值 marital_status：
 *   ''     = 未填（老数据；这一行有卒年 → 自动推断为「丧偶」）
 *   '在婚' = 显式在婚（用于覆盖自动推断；手动设了就以手动为准）
 *   '丧偶' / '离婚' / '改嫁' / '未详'
 *
 * 显示括注 marital_mark：丧偶→卒、离婚→离、改嫁→改适、未详→未详、在婚→空。
 * 排序：婚次 sort_order（第 N 任，1 起）；老/导入数据没有婚次时排最后、按传统名分兜底。
 */

export const MARITAL_OPTIONS = [
  { label: '在婚', value: '在婚' },
  { label: '丧偶', value: '丧偶' },
  { label: '离婚', value: '离婚' },
  { label: '改嫁', value: '改嫁' },
  { label: '未详', value: '未详' }
]

const ALIAS = {
  '': '', '未填': '', '未填/在婚': '',
  '在婚': '在婚', '已婚': '在婚', '婚内': '在婚',
  '丧偶': '丧偶', '喪偶': '丧偶', '鳏': '丧偶', '寡': '丧偶',
  '离婚': '离婚', '離婚': '离婚', '离异': '离婚', '離異': '离婚', '离': '离婚',
  '改嫁': '改嫁', '改适': '改嫁', '改適': '改嫁', '再嫁': '改嫁',
  '未详': '未详', '未詳': '未详', '不详': '未详', '不詳': '未详'
}

export function normalizeMaritalStatus(v) {
  const s = String(v == null ? '' : v).trim()
  return Object.prototype.hasOwnProperty.call(ALIAS, s) ? ALIAS[s] : ''
}

// 配偶这一行有没有卒年信息（含「已故/失考」等去世标记）
export function spouseHasDeath(s) {
  if (!s) return false
  return !!(String(s.death_gregorian || '').trim() || String(s.death_lunar || '').trim() || String(s.death_era || '').trim())
}

// 有效婚姻状态：显式填写优先；未填+有卒年→丧偶；未填+无卒年→在婚
export function spouseEffectiveStatus(s) {
  const st = normalizeMaritalStatus(s && s.marital_status)
  if (st) return st
  return spouseHasDeath(s) ? '丧偶' : '在婚'
}

// 是否自动推断（未填 + 有卒年）
export function spouseStatusAuto(s) {
  return !normalizeMaritalStatus(s && s.marital_status) && spouseHasDeath(s)
}

// 显示括注：卒 / 离 / 改适 / 未详 / 空
export function spouseMaritalMark(s) {
  // 后端已在 /members/chuizhu、/members/with-spouses 等接口算好 marital_mark 时优先用它的口径；
  // 但注意空串也是合法结果，所以只在字段存在且非 undefined/null 时信任。
  if (s && s.marital_mark !== undefined && s.marital_mark !== null) {
    const m = String(s.marital_mark).trim()
    if (m) return m
    // 后端为空：只有显式在婚/未填无卒年才为空；仍按本地口径兜底（防止旧接口无字段）
  }
  const eff = spouseEffectiveStatus(s)
  if (eff === '丧偶') return '卒'
  if (eff === '离婚') return '离'
  if (eff === '改嫁') return '改适'
  if (eff === '未详') return '未详'
  return ''
}

// 「（卒）」「（离）」「（改适）」「（未详）」
export function spouseMarkSuffix(s) {
  const m = spouseMaritalMark(s)
  return m ? '（' + m + '）' : ''
}

// 状态展示文案：丧偶（自动）/ 在婚 / 丧偶 / 离婚 / 改嫁 / 未详
export function spouseStatusLabel(s) {
  if (spouseStatusAuto(s)) return '丧偶（自动）'
  return normalizeMaritalStatus(s && s.marital_status) || '在婚'
}

// 婚次序号：优先 sort_order；旧接口没给时用 list 内位置兜底
export function spouseOrderNo(s, fallbackIndex = 0) {
  const n = Number(s && s.sort_order) || 0
  return n > 0 ? n : fallbackIndex + 1
}

// 配偶列表按婚次排序（无婚次的排最后，再按名分/id 兜底，与后端 spouseOrderClause 同口径）
const TYPE_ORDER = { 正配: 1, 继配: 2, 繼配: 2, 侧室: 3, 側室: 3, 妾: 4 }
export function sortSpousesByOrder(list = []) {
  return [...list].sort((a, b) => {
    const oa = Number(a && a.sort_order) || 0
    const ob = Number(b && b.sort_order) || 0
    if (oa !== ob) {
      if (!oa) return 1
      if (!ob) return -1
      return oa - ob
    }
    return (TYPE_ORDER[a && a.type] || 9) - (TYPE_ORDER[b && b.type] || 9) ||
      (Number(a && a.id) || 0) - (Number(b && b.id) || 0)
  })
}
