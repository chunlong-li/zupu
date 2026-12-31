/**
 * 生卒日期格式化工具（繁体中文）
 *
 * 规则：
 * 1. 生完全为空/标记为"不详" → "生年未詳"
 * 2. 仅生不详 → "生年未詳" + 完整卒日；标记型已故（已故/失考等、无具体去世日期）
 *    不写「卒年未詳/卒年失考」空标记，有具体去世日期才写卒年
 * 3. 仅知年份、不知月日 → "生於××年"，不补默认值
 * 4. 仅知大致朝代/时期 → "生於××年間""卒於××季"
 * 5. 统一用繁体汉字
 */

import { dateDisplayMode } from './dateDisplay.js' // 带扩展名：node 单测可直接加载

// 该侧日期是否按公历行文：
//   solar → 一律公历；lunar → 一律农历；auto → 按该人记录自己的历法（空当农历）。
export function preferSolarCalendar(cal) {
  const mode = dateDisplayMode.value
  if (mode === 'solar') return true
  if (mode === 'lunar') return false
  return cal === 'solar'
}

function preferSolar(cal) {
  return preferSolarCalendar(cal)
}

// 按显示口径取某侧「原样日期文本」（不拼「生於/卒於」）：
// solar 口径 → 公历优先；lunar 口径 → 农历优先；auto → 按该人这侧记录历法（空当农历）。
function rawDateByMode(o, gKey, lKey, eKey, calKey) {
  const preferG = preferSolarCalendar(o[calKey])
  if (preferG) return o[gKey] || o[lKey] || o[eKey] || ''
  return o[lKey] || o[eKey] || o[gKey] || ''
}

function isEmpty(val) {
  return !val || !val.trim() || val.trim() === '不详' || val.trim() === '不詳'
}

// 从农历字符串提取月日部分（去掉年份），如"一九九三年七月廿八" → "七月廿八"
function lunarMonthDay(lunarStr) {
  if (!lunarStr) return ''
  const idx = lunarStr.indexOf('年')
  if (idx < 0) return ''
  return lunarStr.slice(idx + 1)
}

// 去世标记：表示「已知去世但日期不详」。谱面不写「卒年未詳/卒年失考」空标记
// （属主定论 2026-12-29）；列表/详情仍按标记显示已故状态。
const DEATH_MARKS = ['已逝', '已故', '逝世', '已卒', '殁', '病故', '亡故', '去世', '失考', '不详', '不詳', '未详', '未詳']

// 判断某个字段值是否为去世标记
export function isDeathMark(val) {
  if (!val) return false
  return DEATH_MARKS.includes(val.trim())
}

// 规范化卒年字段：death_gregorian 填了去世标记 → 转存到 death_era 并清空日期字段
// （留空 = 在世，清空所有卒日期字段）
export function normalizeDeathFields(p) {
  const dg = (p.death_gregorian || '').trim()
  if (!dg) {
    p.death_gregorian = ''
    p.death_lunar = ''
    p.death_ganzhi = ''
    p.death_era = ''
  } else if (isDeathMark(dg)) {
    p.death_era = dg
    p.death_gregorian = ''
    p.death_lunar = ''
    p.death_ganzhi = ''
  }
}

function isBirthEmpty(p) {
  return isEmpty(p.birth_gregorian) && isEmpty(p.birth_lunar) && isEmpty(p.birth_era) && isEmpty(p.birth_ganzhi)
}

function isDeathEmpty(p) {
  return isEmpty(p.death_gregorian) && isEmpty(p.death_lunar) && isEmpty(p.death_era) && isEmpty(p.death_ganzhi)
}

// 时辰后缀：午 → 午时（已带「时」不重复）
function hourSuffix(hour) {
  const h = (hour || '').trim()
  if (!h) return ''
  return /[时時]$/.test(h) ? h : `${h}时`
}

// 公历串转谱面文字：1981-11-14 → 公元1981年11月14日；仅年份 → 公元1981年。
// 非日期（「已逝」等殁年标记）返回空，交给农历/年份兜底。
function solarText(g) {
  const d = (g || '').trim()
  if (!d) return ''
  if (/^\d{4}$/.test(d)) return `公元${d}年`
  const m = d.match(/^(\d{4})[-/](\d{1,2})[-/](\d{1,2})/)
  if (m) return `公元${m[1]}年${parseInt(m[2], 10)}月${parseInt(m[3], 10)}日`
  return ''
}

function formatBirthDate(p) {
  const hour = hourSuffix(p.birth_hour)
  // 显示口径＝公历：有公历日期就写公元…（农历字段仍在库里，只是不显示）
  if (preferSolar(p.birth_calendar)) {
    const s = solarText(p.birth_gregorian)
    if (s) return `生於${s}${hour}`
  }
  if (!isEmpty(p.birth_era)) {
    const md = lunarMonthDay(p.birth_lunar)
    return md ? `生於${p.birth_era.trim()}年${md}${hour}` : `生於${p.birth_era.trim()}${hour}`
  }
  if (!isEmpty(p.birth_lunar)) {
    return `生於${p.birth_lunar.trim()}${hour}`
  }
  if (!isEmpty(p.birth_gregorian)) {
    const d = p.birth_gregorian.trim()
    if (/^\d{4}$/.test(d)) {
      return `生於${d}年${hour}`
    }
    return `生於${d}${hour}`
  }
  // 只有干支年（如「甲子」）也是具体生年，图上要写（此前漏掉，开生卒也看不到）
  if (!isEmpty(p.birth_ganzhi)) return `生於${p.birth_ganzhi.trim()}${/年$/.test(p.birth_ganzhi.trim()) ? '' : '年'}${hour}`
  return ''
}

// 是否有具体去世日期（公历年份/农历/年号/干支任一非标记值）。
// 只有「已故/失考」等标记 = 标记型已故：不写卒年空标记。
export function hasConcreteDeath(p) {
  if (!p) return false
  const g = String(p.death_gregorian || '').trim()
  if (/\d/.test(g) && !isDeathMark(g)) return true
  return [p.death_lunar, p.death_ganzhi, p.death_era].some(v => {
    const t = String(v || '').trim()
    return t && !isDeathMark(t)
  })
}

function formatDeathDate(p) {
  // 标记型已故（无具体去世日期）不写「卒年未詳/卒年失考」；
  // 标记与具体日期并存的老数据按具体日期显示。
  if (!hasConcreteDeath(p)) return '' 
  const hour = hourSuffix(p.death_hour)
  if (preferSolar(p.death_calendar)) {
    const s = solarText(p.death_gregorian)
    if (s) return `卒於${s}${hour}`
  }
  if (!isEmpty(p.death_era) && !isDeathMark(p.death_era)) {
    const md = lunarMonthDay(p.death_lunar)
    return md ? `卒於${p.death_era.trim()}年${md}${hour}` : `卒於${p.death_era.trim()}${hour}`
  }
  if (!isEmpty(p.death_lunar)) {
    return `卒於${p.death_lunar.trim()}${hour}`
  }
  if (!isEmpty(p.death_gregorian)) {
    const d = p.death_gregorian.trim()
    if (/^\d{4}$/.test(d)) {
      return `卒於${d}年${hour}`
    }
    return `卒於${d}${hour}`
  }
  if (!isEmpty(p.death_ganzhi) && !isDeathMark(p.death_ganzhi)) return `卒於${p.death_ganzhi.trim()}${/年$/.test(p.death_ganzhi.trim()) ? '' : '年'}${hour}`
  return ''
}


// 中文数字（年份用）→ 数字
const CN_DIGIT = { '〇': 0, '零': 0, '○': 0, '一': 1, '壹': 1, '二': 2, '贰': 2, '三': 3, '叁': 3, '四': 4, '肆': 4, '五': 5, '伍': 5, '六': 6, '陆': 6, '七': 7, '柒': 7, '八': 8, '捌': 8, '九': 9, '玖': 9 }

function cnYearToNum(txt) {
  const t = (txt || '').trim()
  if (/^\d{4}$/.test(t)) return parseInt(t, 10)
  if (!t) return 0
  if (t.length !== 4) return 0
  let n = ''
  for (const ch of t) {
    if (CN_DIGIT[ch] === undefined) return 0
    n += String(CN_DIGIT[ch])
  }
  return parseInt(n, 10)
}

const CN_MONTH = { '正': 1, '一': 1, '二': 2, '三': 3, '四': 4, '五': 5, '六': 6, '七': 7, '八': 8, '九': 9, '十': 10, '冬': 11, '腊': 12, '臘': 12 }

function cnMonthToNum(txt) {
  let t = (txt || '').trim()
  if (!t) return 0
  t = t.replace(/^闰/, '').replace(/^閏/, '')
  if (/^\d{1,2}$/.test(t)) return parseInt(t, 10)
  if (t === '十一') return 11
  if (t === '十二') return 12
  return CN_MONTH[t] || 0
}

function cnDayToNum(txt) {
  const t = (txt || '').trim()
  if (!t) return 0
  if (/^\d{1,2}$/.test(t)) return parseInt(t, 10)
  if (t === '初十') return 10
  if (t === '二十') return 20
  if (t === '三十') return 30
  if (t[0] === '初') return CN_DIGIT[t[1]] || 0
  if (t[0] === '廿') return 20 + (CN_DIGIT[t[1]] || 0)
  if (t[0] === '十') return 10 + (CN_DIGIT[t[1]] || 0)
  if (t[0] === '二' && t[1] === '十') return t[2] ? 20 + (CN_DIGIT[t[2]] || 0) : 20
  const n = CN_DIGIT[t[0]]
  return n === undefined ? 0 : n
}

/**
 * 农历文字 → 日期输入框值（YYYY-MM-DD / YYYY）。
 * 支持「一九八〇年腊月初八」「一三三一年二月十九」「1993年7月28日」等；
 * 年代记年（宣德三年、共和三十三年）无法还原公历，返回空，交给调用方兜底。
 */
export function lunarTextToInput(txt) {
  const t = (txt || '').trim()
  if (!t) return ''
  const m = t.match(/^([^年]+)年(.*)$/)
  if (!m) return ''
  const y = cnYearToNum(m[1])
  if (!y) return ''
  const rest = (m[2] || '').trim()
  if (!rest) return String(y)
  const md = rest.match(/^(闰?[正一二三四五六七八九十冬腊臘\d]{1,2})月(.+)$/)
  if (!md) return String(y)
  const mo = cnMonthToNum(md[1])
  const dd = cnDayToNum(md[2].replace(/日$/, ''))
  if (!mo || !dd) return String(y)
  return `${y}-${String(mo).padStart(2, '0')}-${String(dd).padStart(2, '0')}`
}

/**
 * 格式化生卒日期（组合显示）
 * @param {Object} p - 人物对象，含 birth_gregorian/birth_lunar/birth_era/death_gregorian/death_lunar/death_era
 * @returns {string} 格式化后的生卒字符串
 */
export function formatLifeDates(p) {
  const birth = formatBirthDate(p)
  const death = formatDeathDate(p) // 标记型已故为空（不写空标记）
  const birthUnknown = birth === '' // 生未详

  // 生未详 → 生年未詳（+ 卒年，若有具体日期）
  if (birthUnknown) return death ? `生年未詳　${death}` : '生年未詳'
  // 卒空（在世/标记型已故）→ 只写生年
  if (!death) return birth
  // 生卒都有 → 生於×× — 卒於××
  return `${birth} — ${death}`
}

/**
 * 格式化出生日期（单独显示）
 */
export function formatBirth(p) {
  return formatBirthDate(p) || '生年未詳'
}

/**
 * 格式化卒日期（单独显示）
 */
export function formatDeath(p) {
  return formatDeathDate(p) || ''
}

/**
 * 传记/资料行里的「生」「卒」原样日期文本（不拼「生於/卒於」）。
 * 按当前显示口径（auto 看该人这侧 calendar / solar 公历优先 / lunar 农历优先）取值。
 */
export function displayBirthRaw(p) {
  const o = p || {}
  const v = rawDateByMode(o, 'birth_gregorian', 'birth_lunar', 'birth_era', 'birth_calendar')
  return isEmpty(v) ? '' : v
}

export function displayDeathRaw(p) {
  const o = p || {}
  // 标记型已故（无具体去世日期）不显示「卒 已故」这类空标记
  if (!hasConcreteDeath(o)) return ''
  const v = rawDateByMode(o, 'death_gregorian', 'death_lunar', 'death_era', 'death_calendar')
  if (v && !isDeathMark(v)) return v
  // 首选列是标记、具体日期在其它列：退回具体值
  for (const k of ['death_gregorian', 'death_lunar', 'death_era', 'death_ganzhi']) {
    const t = String(o[k] || '').trim()
    if (t && !isDeathMark(t)) return t
  }
  return ''
}

// 树图节点生卒：只写具体日期（含时辰），无具体日期不写空标记；开关关时视图不调用
export function concreteLifeDates(p) {
  if (!p) return ''
  return [formatBirthDate(p), formatDeathDate(p)].filter(Boolean).join(' — ')
}
