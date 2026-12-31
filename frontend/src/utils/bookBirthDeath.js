// 世系图书页（五世一图）节点旁的生卒简式竖列。
// 背景：生卒开关（chuizhu_show_death_year）打开时，垂珠行传会写生卒，
// 但 DiejiBookPages/TextTreeBookPages 的图上节点只画姓名/排行/标注/配偶，
// 开关只影响失联标注文案，图上根本没有生卒日期（2026-12-29 属主报）。
// 这里统一生成简式：优先后端图上简式 birth_death_short（「生一九五〇年。卒一九八五」），
// 没有时从 /members/with-spouses 的原始字段拼到年为止（图上只到年，与后端简式同口径），
// 有时辰再缀时辰（生时/卒时）。
// 标记型已故（已故/失考等、无具体日期）不写「卒失考」，只写裸「卒」标——
// 多数人只有已故标记，不写卒标则生卒开关开/关在世系图毫无区别（问题3，
// 与垂珠后端 member_chuizhu.go formatBirthDeathCN/Short 同口径）；
// 开关关时 bookBirthDeathCols 返回 []，生时/卒时/卒标都不显示。
// 卒标记表与 utils/dateFormat.js 的 DEATH_MARKS 同口径（不直接 import：
// dateFormat 链到 vue/api，node 单测无法加载；改表时两边同步）。
const DEATH_MARKS = ['已逝', '已故', '逝世', '已卒', '殁', '病故', '亡故', '去世', '失考', '不详', '不詳', '未详', '未詳']
const isDeathMark = (v) => !!v && DEATH_MARKS.includes(String(v).trim())

function yearText(era, lunar, gregorian, ganzhi) {
  const e = String(era || '').trim()
  if (e && !isDeathMark(e) && e !== '不详' && e !== '不詳') {
    return /年$/.test(e) ? e : e + '年'
  }
  const l = String(lunar || '').trim()
  if (l && !isDeathMark(l)) {
    const i = l.indexOf('年')
    if (i > 0) return l.slice(0, i + 1)
    if (l.length <= 6) return l
  }
  const g = String(gregorian || '').trim()
  const m = g.match(/^(\d{3,4})/)
  if (m) return m[1] + '年'
  const z = String(ganzhi || '').trim()
  if (z && !isDeathMark(z)) return /年$/.test(z) ? z : z + '年'
  return ''
}

// 时辰后缀：午 → 午时（已带「时/時」不重复加，与后端 hourCN 同口径）
function hourText(hour) {
  const h = String(hour || '').trim()
  if (!h) return ''
  return /[时時]$/.test(h) ? h : h + '时'
}

// 已故判定：卒四列任一非空（含标记），或后端垂珠形状的 deceased 标记
function isDeceased(m) {
  if (!m) return false
  if (m.deceased) return true
  return ['death_gregorian', 'death_lunar', 'death_ganzhi', 'death_era']
    .some(k => String(m[k] || '').trim() !== '')
}

// 返回短语数组，如 ['生1950年午时', '卒2020年子时'] / 标记型已故 ['生1950年', '卒']；
// 在世且无生年返回 []
export function bookBirthDeathPhrases(m) {
  if (!m) return []
  const short = String(m.birth_death_short || '').trim()
  if (short) {
    const phrases = short.split(/[。；;]/).map(s => s.trim()).filter(Boolean)
    // 旧后端简式可能只有生年：已故者补卒标，不让开关开也看不出已故
    if (isDeceased(m) && !phrases.some(p => p.startsWith('卒'))) phrases.push('卒')
    return phrases
  }
  const birth = yearText(m.birth_era, m.birth_lunar, m.birth_gregorian, m.birth_ganzhi)
  const death = yearText(m.death_era, m.death_lunar, m.death_gregorian, m.death_ganzhi)
  const out = []
  if (birth) out.push('生' + birth + hourText(m.birth_hour))
  else if (death) out.push('生年未詳')
  if (death) out.push('卒' + death + hourText(m.death_hour))
  else if (isDeceased(m)) out.push('卒')
  return out
}

// 竖排分列：每短语一列起、超过 maxPerCol 字折下一列。返回字符列数组。
export function bookBirthDeathCols(m, show, maxPerCol = 6) {
  if (!show) return []
  const cols = []
  bookBirthDeathPhrases(m).forEach((ph) => {
    const cs = Array.from(ph)
    for (let i = 0; i < cs.length; i += maxPerCol) cols.push(cs.slice(i, i + maxPerCol))
  })
  return cols
}
