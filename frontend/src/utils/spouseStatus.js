/**
 * 配偶婚姻状态公共口径（与后端 handler/spouse_status.go 一致）
 *
 * 存储值 marital_status：
 *   ''     = 未填（老数据；这一行有卒年 → 自动推断为「丧偶」）
 *   '在婚' = 显式在婚（用于覆盖自动推断；手动设了就以手动为准）
 *   '丧偶' / '离婚' / '改嫁' / '未详'
 *
 * 显示括注 marital_mark：离婚→离、改嫁→改适、未详→未详、在婚/丧偶→空。
 * 属主定论（2026-12-29）：视图内「（卒）」一律不显示（标记型/具体卒年都一样）；
 * 具体卒年在生卒文字里照常显示，婚姻状态文字（丧偶）在列表/详情保留。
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
  // 后端已算好 marital_mark 时以它为准，空串也是合法结果（丧偶不再出「卒」括注），
  // 不能再按本地口径兜底把「卒」加回来；只有旧接口没这个字段时才本地算。
  if (s && s.marital_mark !== undefined && s.marital_mark !== null) {
    return String(s.marital_mark).trim()
  }
  const eff = spouseEffectiveStatus(s)
  if (eff === '离婚') return '离'
  if (eff === '改嫁') return '改适'
  if (eff === '未详') return '未详'
  return '' // 在婚/丧偶：无括注
}

// 「（离）」「（改适）」「（未详）」（丧偶无括注）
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

// 名分优先级（与后端 spouseTypeRank / spouseOrderColumns 同口径）：
// 正配（原配）永远排最前，其次继配、侧室，其它名分垫底。
// 婚次只在同一名分类别里争顺序；想排到第 1 任必须先把名分改为「正配」。
export const SPOUSE_TYPE_ORDER = { 正配: 1, 原配: 1, 继配: 2, 繼配: 2, 侧室: 3, 側室: 3, 妾: 4 }
export function spouseTypeRank(type) {
  return SPOUSE_TYPE_ORDER[String(type == null ? '' : type).trim()] || 4
}

// 某名分在当前成员配偶列表里可占的婚次区间 [min, max]（1 起；排除自己）。
// 与后端 spouseOrderRange 同口径：正配区块 → 继配区块 → 侧室区块。
export function spouseOrderRange(list = [], type = '', excludeId = 0) {
  const r = spouseTypeRank(type)
  const others = (list || []).filter(s => !excludeId || Number(s && s.id) !== Number(excludeId))
  let lt = 0
  let le = 0
  for (const s of others) {
    const tr = spouseTypeRank(s && s.type)
    if (tr < r) lt++
    if (tr <= r) le++
  }
  return { min: lt + 1, max: le + 1 }
}

// 婚次输入校验（表单里是字符串；留空 = 0 表示未指定）。
// max：允许的最大名次（新增=现有配偶数+1，编辑=现有配偶数；<=0 不校验上限）。
// opts.list/type/excludeId：额外按名分区块校验（继配/侧室不能排第 1 任、不能越过正配）。
// opts.keep：名分与婚次都没变（保持原值）时不按区块拦截，兼容老数据里唯一的继配原本排第 1。
// 返回 { ok, value, message }；value=0 表示留空（新增自动排最后 / 编辑保持原值）。
export function parseSpouseSortOrder(raw, max = 0, opts = {}) {
  const s = String(raw == null ? '' : raw).trim()
  if (!s) return { ok: true, value: 0, message: '' }
  if (!/^[1-9]\d*$/.test(s)) {
    return { ok: false, value: 0, message: '婚次只能是正整数（1~N）；留空 = 自动排最后' }
  }
  const n = Number(s)
  if (!Number.isSafeInteger(n) || n < 1) {
    return { ok: false, value: 0, message: '婚次只能是正整数（1~N）' }
  }
  if (max > 0 && n > max) {
    return { ok: false, value: 0, message: `婚次必须在 1~${max} 之间` }
  }
  if (opts && opts.keep) return { ok: true, value: n, message: '' }
  // 女儿（女性成员）的配偶只显示「入赘/女婿」、不显示名分，婚次就是 1..N（第 1、2…任）；
  // 这里跳过名分区块校验与提示，避免界面再冒出「正配/继配/侧室」字样。
  if (opts && opts.femaleOwner) {
    if (max > 0 && n > max) return { ok: false, value: 0, message: `婚次必须在 1~${max} 之间` }
    return { ok: true, value: n, message: '' }
  }
  const { list = null, type = '', excludeId = 0 } = opts || {}
  if (list && list.length) {
    const r = spouseOrderRange(list, type, excludeId)
    if (n === 1 && spouseTypeRank(type) !== 1) {
      return { ok: false, value: 0, message: '第 1 任只能由正配担任；要排到第 1 任，请先把名分改为正配' }
    }
    if (n < r.min || n > r.max) {
      if (spouseTypeRank(type) !== 1 && n < r.min) {
        return { ok: false, value: 0, message: `继配/侧室不能排在正配之前；该名分可填第 ${r.min}~${r.max} 任，要排到第一请先把名分改为正配` }
      }
      return { ok: false, value: 0, message: `该名分只能排在第 ${r.min}~${r.max} 任（名分顺序：正配→继配→侧室，正配永远在最前）` }
    }
  }
  return { ok: true, value: n, message: '' }
}

// 配偶列表排序：先按名分类别（正配→继配→侧室→其它），再按婚次（无婚次排最后），再按 id。
// 与后端 spouseOrderColumns 同口径：正配永远排在继配/侧室之前。
export function sortSpousesByOrder(list = []) {
  return [...list].sort((a, b) => {
    const ta = spouseTypeRank(a && a.type)
    const tb = spouseTypeRank(b && b.type)
    if (ta !== tb) return ta - tb
    const oa = Number(a && a.sort_order) || 0
    const ob = Number(b && b.sort_order) || 0
    if (oa !== ob) {
      if (!oa) return 1
      if (!ob) return -1
      return oa - ob
    }
    return (Number(a && a.id) || 0) - (Number(b && b.id) || 0)
  })
}
