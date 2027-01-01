/**
 * 垂珠体「行传」按生母分组的子女列（2026-12-31 属主定）。
 *
 * 行传每位配偶应「配偶资料 → 这位配偶生的子女」成组出现：先正配资料 + 正配所生，
 * 然后继配资料 + 继配所生……而不是把全部子女堆在最后一位配偶后面。
 *
 * 归属口径与各世系图/世系图书页共用 utils/spouseGroups.js 的 motherSpouseOf：
 *   1) 子女填了 mother_spouse_id 且命中本人配偶 → 归该配偶（无论 mother_default 开关）；
 *   2) 没填/找不到：mother_default（無母歸正配）开 → 单配偶归她、多配偶归正配；
 *      关 → 不猜，留在「父亲直连」组（列在全部配偶之后，与改前同位置）；
 *   3) 无配偶 → 父亲直连组。
 *
 * 只对「男性成员 + 两位及以上配偶」启用分组。单配偶 / 无配偶 / 女性成员的
 * 子女列沿用旧口径（`生子N　诸子名`，在全部配偶列之后）逐字不变 —— 老库外观不变。
 * 多配偶时，子女列里子先女后（各按后端已排好的长幼序），文案：
 *   - 只有子：`生子二　甲　乙`（与旧口径同格式）
 *   - 只有女：`生女一　丙`
 *   - 子女都有：`生子二女一　甲　乙　丙`
 */

import { motherSpouseOf } from './spouseGroups.js'

// 中文数字（行传生几子/女；与 SuZhuTiView 的行传世次同一套写法）
export function cnNum(n) {
  const d = ['', '一', '二', '三', '四', '五', '六', '七', '八', '九', '十']
  if (n <= 10) return d[n]
  if (n < 20) return '十' + d[n - 10]
  return d[Math.floor(n / 10)] + '十' + (n % 10 ? d[n % 10] : '')
}

// 一组子女的「生几子/女」列文案；无子女 → ''（不出现这一列）
export function cnChildText(sons = [], daughters = []) {
  const ss = (sons || []).filter(Boolean)
  const ds = (daughters || []).filter(Boolean)
  if (!ss.length && !ds.length) return ''
  let head = ''
  if (ss.length && ds.length) head = '生子' + cnNum(ss.length) + '女' + cnNum(ds.length)
  else if (ss.length) head = '生子' + cnNum(ss.length)
  else head = '生女' + cnNum(ds.length)
  const names = ss.map((s) => s.name).concat(ds.map((d) => d.name)).join('　')
  return names ? head + '　' + names : head
}

// 旧口径子女列（单配偶 / 无配偶 / 女性成员）：只列子、不列女；与改前逐字一致
export function legacyChildText(member) {
  const sons = Array.isArray(member && member.sons) ? member.sons : []
  if (!sons.length) return ''
  return '生子' + cnNum(sons.length) + '　' + sons.map((s) => s.name).join('　')
}

/**
 * 行传子女分组。
 * @param {object} member  /members/chuizhu 的成员（sons / daughters / spouses / gender）
 * @param {{infer?: boolean}} options  infer = 服务器设置 mother_default（無母歸正配）
 * @returns {{grouped: boolean, legacyText?: string,
 *            groups?: Array<{spouse: object, sons: Array, daughters: Array, text: string}>,
 *            direct?: {spouse: null, sons: Array, daughters: Array, text: string}}}
 *   grouped=false：沿用旧列（legacyText，列在全部配偶之后）。
 *   grouped=true：groups 与 member.spouses 一一对应（无子女的 text 为空串），direct 为未归属组。
 */
export function bioChildGroups(member, { infer = false } = {}) {
  const spouses = Array.isArray(member && member.spouses) ? member.spouses : []
  const sons = Array.isArray(member && member.sons) ? member.sons : []
  const daughters = Array.isArray(member && member.daughters) ? member.daughters : []
  const male = Number(member && member.gender) !== 2
  if (!(male && spouses.length > 1)) {
    return { grouped: false, legacyText: legacyChildText(member) }
  }
  const groups = spouses.map((s) => ({ spouse: s, sons: [], daughters: [], text: '' }))
  const byId = new Map()
  spouses.forEach((s, i) => { byId.set(String(s && s.id), i) })
  const direct = { spouse: null, sons: [], daughters: [], text: '' }
  const options = { spouses, allSpouses: spouses, infer: !!infer }
  for (const c of sons) {
    const sp = motherSpouseOf(c, member, options)
    const idx = sp ? byId.get(String(sp.id)) : undefined
    ;(idx === undefined ? direct : groups[idx]).sons.push(c)
  }
  for (const c of daughters) {
    const sp = motherSpouseOf(c, member, options)
    const idx = sp ? byId.get(String(sp.id)) : undefined
    ;(idx === undefined ? direct : groups[idx]).daughters.push(c)
  }
  groups.forEach((g) => { g.text = cnChildText(g.sons, g.daughters) })
  direct.text = cnChildText(direct.sons, direct.daughters)
  return { grouped: true, groups, direct }
}
