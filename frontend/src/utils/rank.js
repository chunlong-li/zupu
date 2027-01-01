/**
 * 排行 / 出生排序的公共口径（所有世系视图共用）
 *
 * 统一语义：rank = 1 永远是长子（排行最前），数值越大越幼；
 *   解析顺序与后端 handler.rankNumber 一致：
 *     阿拉伯数字优先（行12 → 12）→ 长/長/元 = 1 → 次 = 2 → 中文数字（一…十、十一…、廿三、卅、百）
 *     → 末/幼 = 99；解析不出返回 null（= 没排行，排在有排行者之后）。
 *   没排行时按出生日期（公历/农历里的年月日）升序；再没有就按 id（录入顺序）。
 *
 * 注意：各视图的「左右」是各自的谱式规则（苏式垂丝/垂珠/竖排牒记 = 长子居右；
 *   宝塔式/垂吊/纯文字/世代分层/垂珠体书页/传代树 = 长子居左），
 *   本工具只负责「谁更长」的排序，不决定画在哪边。
 */

const CN_DIGIT = { 零: 0, 〇: 0, 一: 1, 二: 2, 三: 3, 四: 4, 五: 5, 六: 6, 七: 7, 八: 8, 九: 9 }

// 中文数字 → 数值（与后端 cnNumeralValue 同口径：支持 十一 / 二十三 / 廿三 / 卅 / 百）
export function cnNumeralValue(str) {
  let total = 0
  let num = 0
  let seen = false
  for (const ch of String(str || '')) {
    if (ch === '零' || ch === '〇') {
      if (num !== 0) { total += num; num = 0 }
    } else if (CN_DIGIT[ch] > 0) {
      num = CN_DIGIT[ch]
      seen = true
    } else if (ch === '十') {
      if (num === 0) num = 1
      total += num * 10
      num = 0
      seen = true
    } else if (ch === '廿') {
      total += 20
      num = 0
      seen = true
    } else if (ch === '卅') {
      total += 30
      num = 0
      seen = true
    } else if (ch === '百') {
      if (num === 0) num = 1
      total += num * 100
      num = 0
      seen = true
    }
  }
  return seen ? total + num : 0
}

/** 排行文本 → 序数（1=长子/最前）。解析不出返回 null。 */
export function rankNum(r) {
  if (r == null) return null
  const s = String(r).trim()
  if (!s) return null
  // ① 阿拉伯数字优先：「1」「3」「行12」→ 12（与后端一致；0 视为没排行）
  const m = s.match(/\d+/)
  if (m) {
    const n = parseInt(m[0], 10)
    if (n > 0) return n
  }
  // ② 传统称谓（与后端 rankNumber 同顺序）
  if (/[长長元]/.test(s)) return 1
  if (s.includes('次')) return 2
  // ③ 中文数字：行一 → 1、十二 → 12、廿三 → 23
  const cn = cnNumeralValue(s)
  if (cn > 0) return cn
  // ④ 幼子/末子排最后（与后端 rankNumFor 一致）
  if (/[末幼]/.test(s)) return 99
  return null
}

/** 出生排序键：公历/农历 → yyyymmdd（取不到返回 null）。支持民国纪年。 */
export function birthKey(m) {
  if (!m) return null
  for (const raw of [m.birth_gregorian, m.birth_lunar]) {
    const s = String(raw || '').trim()
    if (!s) continue
    const my = s.match(/(?:民国|民國)\s*(\d{1,3})\s*年/)
    if (my) return (1911 + parseInt(my[1], 10)) * 10000
    const mm = s.match(/(\d{4})(?:[-/.年](\d{1,2}))?(?:[-/.月](\d{1,2}))?/)
    if (mm) return parseInt(mm[1], 10) * 10000 + parseInt(mm[2] || '0', 10) * 100 + parseInt(mm[3] || '0', 10)
  }
  return null
}

/**
 * 同父兄弟（同一母亲组内）长幼比较：
 *   有排行按排行 → 无排行按出生日期 → 再按 id。
 * 返回 <0 表示 a 更长（应排在前面）。
 */
export function compareSiblings(a, b) {
  // 手动长幼序（详情页拖动保存，生父名下、无生父时生母名下）：
  // 同父时优先；同为无生父且同母（女儿系）时同样优先，有手动序者在前
  const sameFather = a && b && a.father_id && a.father_id === b.father_id
  const sameMotherOnly = a && b && !a.father_id && !b.father_id && a.mother_id && a.mother_id === b.mother_id
  if (sameFather || sameMotherOnly) {
    const oa = a.child_sort_order, ob = b.child_sort_order
    if (oa != null && ob != null && oa !== ob) return oa - ob
    if (oa != null && ob == null) return -1
    if (oa == null && ob != null) return 1
  }
  const ra = rankNum(a && a.rank)
  const rb = rankNum(b && b.rank)
  if (ra != null && rb != null && ra !== rb) return ra - rb
  if (ra != null && rb == null) return -1
  if (ra == null && rb != null) return 1
  const ba = birthKey(a)
  const bb = birthKey(b)
  if (ba != null && bb != null && ba !== bb) return ba - bb
  if (ba != null && bb == null) return -1
  if (ba == null && bb != null) return 1
  return (Number(a && a.id) || 0) - (Number(b && b.id) || 0)
}
