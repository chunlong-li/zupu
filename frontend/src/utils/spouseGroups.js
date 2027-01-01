/**
 * 「同父不同母」子女分组 / 连线分层的公共口径。
 *
 * 世系图书页（DiejiBookPages）与各世系视图（宝塔式 / 纯文字连线 / 苏式垂吊图 /
 * 苏式垂丝图 / 世代分层图）共用本模块，避免各处规则漂移。
 *
 * 分组优先级：
 *   1) 子女填了 mother_spouse_id，且能在父亲配偶里找到 → 归该配偶；
 *   2) 没填 / 找不到：
 *      - 父亲只有 1 位配偶 → 自动归她（老库普遍只录配偶、不录生母）；
 *      - 父亲有多位配偶且 options.infer 为 true → 默认归「正配」（无正配归第一位）；
 *      - 否则 → 父亲直连组（与改动前完全一致）；
 *   3) 父亲没有配偶 → 父亲直连组。
 *
 * 默认 options.infer = false：不猜母亲，保持既有页面外观；由全局设置
 * `mother_default`（苏氏垂珠体「谱书设置」→ 無母歸正配）控制打开。
 *
 * 视图的「配偶显示过滤」通过 options.spouses（可见的配偶，按显示顺序）传入，
 * options.allSpouses 可传父亲全部配偶（用于判断「单配偶」与显式指向被隐藏配偶）。
 * 若显式指向的配偶被视图过滤掉，则该子女不做推断、归父亲直连（避免错归到别的配偶名下）。
 */

import { isJiantiao, LINE_BIRTH, LINE_FOSTER, normalizeLineSide } from './adoptInfo.js'
import { SPOUSE_TYPE_ORDER, spouseTypeRank } from './spouseStatus.js'

// 房线口径定义在 adoptInfo（那边不依赖本模块，避免循环引用）；这里再导出给各视图沿用旧路径
export { LINE_BIRTH, LINE_FOSTER, normalizeLineSide }

/* =====================================================================
 * 兼祧子女「按归属分两房」（2026-12-22 属主定）
 *
 *   兼祧者（≥2 位嗣父）的子女可标 lineage_side = '生父' / '嗣父'：
 *   - 生父线（以及没填归属的老数据）走原有画法；
 *   - 嗣父线在更高一层单独连线（与「继配/侧室」同一套分层机制）；
 *   - 所有子女都没填归属 → 不分线，外观与改前完全一致（老数据回退）。
 * ===================================================================== */
// 已经按房落位的子女（lineage_adoption_id>0）在树上是挂在「那一房副本」下的：
// 该副本本身就是一个独立的房，所以房内不再按旧「生父线/嗣父线」再分两条线，
// 按正常父子主线画（新的按房挂载 / 母亲分组照旧）。老数据没有房号，仍走旧的 lineage_side 分线。
function roomResolved(child) {
  return !!(child && child._roomResolved)
}

// 是否启用两房分线：父亲是兼祧，且至少一个子女填了（旧的、未落房的）归属
export function lineSplitActive(children = [], father = null) {
  if (!isJiantiao(father)) return false
  return (children || []).some(c => !roomResolved(c) && normalizeLineSide(c && c.lineage_side) !== '')
}

// 子女的房属线：没填按生父线；父亲不是兼祧 / 老数据没有归属时不分线
export function childLineSide(child, father, children = null) {
  if (!isJiantiao(father)) return ''
  if (children && !lineSplitActive(children, father)) return ''
  if (roomResolved(child)) return LINE_BIRTH
  return normalizeLineSide(child && child.lineage_side) || LINE_BIRTH
}

export function isFosterLineGroup(g) {
  return !!(g && g.line === LINE_FOSTER)
}

// 子女所属房线序号：生父线=0，嗣父线=1（父亲非兼祧 / 已按房落位 / 未填归属一律 0）
export function lineGroupRank(child, father) {
  if (!isJiantiao(father)) return 0
  if (roomResolved(child)) return 0
  return normalizeLineSide(child && child.lineage_side) === LINE_FOSTER ? 1 : 0
}

// 房线组的引出端口：从父亲节点的基准 x 偏到「子女那一侧」8px（不写死左右）
export function linePortX(kidXs = [], baseX, gap = 8) {
  const xs = (kidXs || []).filter((v) => Number.isFinite(v))
  if (!xs.length || !Number.isFinite(baseX)) return baseX
  const avg = xs.reduce((a, b) => a + b, 0) / xs.length
  return baseX + (avg >= baseX ? gap : -gap)
}

function lineRank(line) {
  return line === LINE_FOSTER ? 1 : 0
}

// 配偶类型排序：正配 → 继配 → 侧室 → 其它（与后端 ORDER BY 一致）
export { SPOUSE_TYPE_ORDER }

export function sortSpousesByType(list = []) {
  return [...list].sort((a, b) =>
    spouseTypeRank(a && a.type) - spouseTypeRank(b && b.type) ||
    (Number(a && a.id) || 0) - (Number(b && b.id) || 0))
}

// 配偶排序（第 1 任、第 2 任…）：先按名分类别（正配→继配→侧室→其它），
// 再按婚次 sort_order（没有婚次的排最后），最后按 id。
// 与后端 spouseOrderColumns 同口径：正配永远排在继配/侧室之前，继配/侧室不能上移到第 1 任。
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

export function primarySpouse(list = []) {
  if (!list.length) return null
  return list.find((s) => s && s.type === '正配') || list[0]
}

function spouseListOf(father, options) {
  const all = options.allSpouses || options.spouses || (father && father.spouses) || []
  const visible = options.spouses || (father && father.spouses) || all
  return { all, visible }
}

function sameSpouse(a, b) {
  if (!a || !b) return false
  if (a.id != null && b.id != null) return Number(a.id) === Number(b.id)
  return a === b
}

/**
 * 求某子女应归到父亲的哪位配偶名下；返回配偶对象或 null（父亲直连组）。
 */
export function motherSpouseOf(child, father, options = {}) {
  const { all, visible } = spouseListOf(father, options)
  const mid = Number(child && child.mother_spouse_id) || 0
  if (mid) {
    const hitVisible = visible.find((s) => s && Number(s.id) === mid)
    if (hitVisible) return hitVisible
    // 显式指向的配偶存在但当前视图不显示她 → 不猜、不挪到别的配偶名下
    if (all.some((s) => s && Number(s.id) === mid)) return null
  }
  if (!options.infer) return null
  if (!all.length) return null
  const chosen = all.length === 1 ? all[0] : primarySpouse(all)
  if (!chosen) return null
  const hitVisible = visible.find((s) => sameSpouse(s, chosen))
  return hitVisible || null
}

/**
 * 子女所属「母亲组」序号：0 = 父亲直连组；1..n = 可见配偶顺序。
 * 用于同一父亲的兄弟排序（同组必须连续，否则连线必然交叉）。
 */
export function motherGroupIndex(child, father, options = {}) {
  const { visible } = spouseListOf(father, options)
  const sp = motherSpouseOf(child, father, options)
  // 兼祧两房：嗣父线的组整体排在生父线之后（×100 留出配偶组序号的空间）；
  // SuSiTreeView 的「长子居右」需要单独按房线排序（options.ignoreLine）时只看母亲组。
  const base = options.ignoreLine ? 0 : lineGroupRank(child, father) * 100
  if (!sp) return base
  const i = visible.findIndex((s) => sameSpouse(s, sp))
  return base + (i >= 0 ? i + 1 : 0)
}

/**
 * 按母亲分组（保持输入子女的组内顺序）。
 * 返回 [{ spouse, si, children }]，顺序：父亲直连组在前，其后按配偶显示顺序。
 */
export function groupChildrenByMother(children = [], father, options = {}) {
  const { visible } = spouseListOf(father, options)
  const split = lineSplitActive(children, father)
  const groups = []
  const byKey = new Map()
  children.forEach((ch) => {
    const sp = motherSpouseOf(ch, father, options)
    const si = sp ? visible.findIndex((s) => sameSpouse(s, sp)) : -1
    // 两房分线启用时：生父线（含未填归属的老数据）与嗣父线各自成组，组内再按母亲分
    const line = split ? (roomResolved(ch) ? LINE_BIRTH : (normalizeLineSide(ch && ch.lineage_side) || LINE_BIRTH)) : ''
    const key = (split ? line : '') + '|' + (si >= 0 ? 's' + si : 'd')
    let g = byKey.get(key)
    if (!g) {
      g = { spouse: si >= 0 ? visible[si] : null, si, line, children: [] }
      byKey.set(key, g)
      groups.push(g)
    }
    g.children.push(ch)
  })
  groups.sort((a, b) => lineRank(a.line) - lineRank(b.line) || (a.si + 1) - (b.si + 1))
  return groups
}

/**
 * 给多组母子连线排「层」。每组需要：
 *   portX —— 该组连线从父亲 / 该配偶名下引出的 x
 *   dropX —— 该组从层横线落到子女横杠的 x（缺省时用 xMin/xMax）
 *   xMin/xMax —— 兼容旧参数：层横线的水平覆盖范围（一般 = port 到 dropX）
 * 返回 { ok, layers }：layers[i] 是第 i 组的层号（0 = 最上），或 ok=false（约束成环，调用方回退旧画法）。
 *
 * 约束（两组 i / j，各自的横线 span_i）：
 *   1) 横线 i 越过 j 的「端口竖线」→ j 必须在 i 上面；
 *   2) 横线 i 越过 j 的「落点竖线」→ i 必须在 j 上面。
 * 这样可同时避免「横线压另一组端口竖线」和「横线压另一组落点竖线」两类交叉。
 * 调用方保证组内的子女连续、组间不交错（各视图已按母亲组排序）。
 */
export function planMotherLayers(groups = []) {
  const n = groups.length
  if (n <= 1) return { ok: true, layers: groups.map(() => 0) }
  const span = (g) => {
    const d = g.dropX != null ? g.dropX : g.xMax
    const e = g.dropX != null ? g.portX : g.xMin
    return [Math.min(g.portX, d, e), Math.max(g.portX, d, e)]
  }
  const out = Array.from({ length: n }, () => [])
  const indeg = new Array(n).fill(0)
  const add = (a, b) => {
    if (a === b || out[a].includes(b)) return
    out[a].push(b)
    indeg[b]++
  }
  const spans = groups.map(span)
  for (let i = 0; i < n; i++) {
    for (let j = 0; j < n; j++) {
      if (i === j) continue
      const [lo, hi] = spans[i]
      const jPort = groups[j].portX
      if (jPort > lo + 0.5 && jPort < hi - 0.5) add(j, i)      // 横线 i 越过 j 的端口竖线 → j 在上
      const jDrop = groups[j].dropX
      if (jDrop != null && jDrop > lo + 0.5 && jDrop < hi - 0.5) add(i, j)  // 横线 i 越过 j 的落点竖线 → i 在上
    }
  }
  const used = new Array(n).fill(false)
  const layers = new Array(n).fill(-1)
  for (let k = 0; k < n; k++) {
    let pick = -1
    for (let i = 0; i < n; i++) {
      if (!used[i] && indeg[i] === 0) { pick = i; break }
    }
    if (pick < 0) return { ok: false, layers: null }
    used[pick] = true
    layers[pick] = k
    out[pick].forEach((c) => { indeg[c]-- })
  }
  return { ok: true, layers }
}

// 文本墨迹下沿估算（竖排最后一行基线 + 4）：各视图给多组连线留层时共用
export function inkBottom(top, count, lineHeight, start = 12) {
  return top + start + Math.max(0, (Number(count) || 1) - 1) * lineHeight + 4
}

/**
 * 一组横线段（或端口竖线：x1=x2）实际横跨到的竖排文字列的最低墨迹下沿。
 *
 * 多配偶分层时，各类竖排文字（姓名/类型/婚姻状态括注）下沿不一：
 * 只避让横线真正经过的文字列，不能把「横线并不经过、但比基准横杠还低」的列也算进来
 * （典型：正配的「正配（卒）」比基准横杠低，继配横线却在其右侧，不经过这一列）。
 * 返回 -Infinity 表示没有横跨任何文字列。
 */
export function crossedTextBottom(textCols = [], spans = [], halfW = 10) {
  let bottom = -Infinity
  for (const t of textCols || []) {
    if (!t || !Number.isFinite(t.x) || !Number.isFinite(t.bottom)) continue
    for (const s of spans || []) {
      if (!s) continue
      const a = Number.isFinite(s.x1) ? s.x1 : s.x
      const b = Number.isFinite(s.x2) ? s.x2 : s.x
      if (!Number.isFinite(a) || !Number.isFinite(b)) continue
      if (t.x >= Math.min(a, b) - halfW && t.x <= Math.max(a, b) + halfW) {
        bottom = Math.max(bottom, t.bottom)
        break
      }
    }
  }
  return bottom
}

/**
 * 给额外层留够 planExtraLayers 需要的纵向空间时，基准横杠至少应到的 y。
 * planExtraLayers 把 (baseY - topY) 分成 count + 1 段，要求每段 >= minGap。
 */
export function baseBarMinYForExtras(topY, count, minGap = 4) {
  const n = Math.max(0, Number(count) || 0)
  if (!n || !Number.isFinite(topY)) return -Infinity
  return topY + (n + 1) * minGap
}

/* =====================================================================
 * 正配 / 继配 母子连线分层（2026-12-21 属主定）
 *
 *   1) 正配组（以及父亲直连组）→ 完全沿用分组前的老画法：
 *      父（父单元）中心竖下来 → 一条横杠 → 各子女；
 *   2) 继配 / 侧室组 → 在正配线的更高一层（y 更小）各画一条独立横线，
 *      竖线从该配偶卡片引到横线，再落到本组子女；
 *   3) 多配偶按时配偶顺序逐层往上叠（y 依次减小、互不重合）；
 *   4) 额外横线若会压到正配父竖线（baseX），改走「上层短横线 + 基准线下方本组横杠」绕开，
 *      仍保持正交；绕不开（子女全在父竖线另一侧）返回 ok=false，由调用方回退老画法。
 * ===================================================================== */

export function spouseOfGroup(g) {
  return g ? (g.spouse || g.sp || null) : null
}

// 正配（原配）：老画法组；其余配偶（继配/侧室/…）走额外上层线
export function isPrimarySpouse(sp) {
  return !!sp && (sp.type === '正配' || sp.type === '原配')
}

/**
 * 把按母亲分组的组拆成：
 *   base   —— 父亲直连组（si<0）与**第一任**正配组（si===0，或没有直连组时的第一个正配组）
 *             走老父线（父线 / 父+正配合并成一条基准横杠）
 *   extras —— 其余所有组（继配、侧室、兼祧嗣父线，以及**第二位及以后的正配**），
 *             都在 base 线更高处各画一条独立横线
 *
 * 注：库里允许存在多位正配（「正配锁定第一」只保证正配排在继配前，不会把第二位移除）。
 * 旧实现把**所有** 正配组都并进 base，导致正配1/正配2 的子女共用一条横线、看起来「没分开」；
 * 这里只让第一任正配走老父线，后面的正配与继配/侧室一样单独分层。
 * 有父亲直连组时，第二任及以后的正配组即使名分是「正配」也不并进 base（否则老数据关推断时仍会并线）。
 */
export function splitMotherGroups(groups = []) {
  const base = []
  const extras = []
  let primaryTaken = false
  // 是否存在「父亲直连组」（子女未填生母，且未开启推断）。
  // 有直连组时，只有第一任配偶组（si===0）才与直连组合并成老父线；
  // 否则「直连组 + 第二位正配组」会被错并成一条线（关掉无母归正配时仍看起来没分开）。
  const hasDirect = (groups || []).some(g => g && g.si < 0 && g.line !== LINE_FOSTER)
  for (const g of groups || []) {
    if (!g) continue
    // 嗣父线始终单独连线（不并进父亲/正配的老画法横杠）
    if (g.line === LINE_FOSTER) { extras.push(g); continue }
    if (g.si < 0) { base.push(g); continue }
    const canBeBase = isPrimarySpouse(spouseOfGroup(g)) && !primaryTaken && (g.si === 0 || !hasDirect)
    if (canBeBase) {
      primaryTaken = true
      base.push(g)
      continue
    }
    extras.push(g)
  }
  return { base, extras }
}

/**
 * 给 extras 分配横向层次 y：全部严格高于 baseY（y 更小）；
 * 第 0 个（先出现的继配）最靠近 baseY，之后逐层向上。
 * @returns {{ys:number[]}|null} null = 垂直空间不足，调用方回退老画法
 */
export function planExtraLayers(count, baseY, topY, minGap = 4) {
  const n = Math.max(0, Number(count) || 0)
  if (!n) return { ys: [] }
  const room = baseY - topY
  if (!(room > 0)) return null
  const step = room / (n + 1)
  if (step < minGap) return null
  return { ys: Array.from({ length: n }, (_, i) => baseY - (i + 1) * step) }
}

/**
 * 计算一个额外配偶组的正交走线（仅相对几何，落笔由调用方按各视图形制完成）。
 *
 * 默认 mode='bar'：在 yH 画一条横线覆盖 [portX, 子女 x 范围]，各子女从横线竖下来；
 * 若该横线会压到正配父竖线 baseX：mode='split' —— 上层短横线只走到端口这一侧的子女端点，
 * 再竖到 childBarY（必须在基准线 baseY 之下）画本组子女横杠，绕开父竖线。
 *
 * @returns {{ok:boolean, mode?:string, y?:number, x1?:number, x2?:number,
 *            dropX?:number|null, childBarY?:number|null, xs?:number[], kMin?:number, kMax?:number}}
 */
export function extraMotherLinePlan({ portX, kidXs = [], baseX = null, yH, baseY, childBarY, allowExtend = true }) {
  const xs = (kidXs || []).filter(v => Number.isFinite(v))
  if (!xs.length || !Number.isFinite(yH)) return { ok: false }
  const kMin = Math.min(...xs)
  const kMax = Math.max(...xs)
  const lo = Math.min(portX, kMin)
  const hi = Math.max(portX, kMax)
  const hitsBase = baseX != null && baseX >= lo - 0.5 && baseX <= hi + 0.5
  if (!hitsBase) {
    return { ok: true, mode: 'bar', y: yH, x1: lo, x2: hi, dropX: null, childBarY: null, xs, kMin, kMax, barX1: kMin, barX2: kMax }
  }
  // 上层横线只走「端口这一侧」，绕开父竖线；下层在 baseY 之下画本组横杠
  const toRight = portX >= baseX
  let dropX = toRight ? kMax : kMin
  let clear = toRight ? dropX > baseX + 0.5 : dropX < baseX - 0.5
  if (!clear && allowExtend) {
    // 子女最靠端口的一端正好/越过父竖线：上层竖线落在父竖线端口侧 4px 外，下层横杠略延长接上
    dropX = toRight ? baseX + 4 : baseX - 4
    clear = toRight ? dropX > baseX + 0.5 : dropX < baseX - 0.5
  }
  if (!clear) return { ok: false, mode: 'split' }
  if (!(childBarY > baseY + 0.5)) return { ok: false, mode: 'split' }
  return {
    ok: true, mode: 'split', y: yH,
    x1: Math.min(portX, dropX), x2: Math.max(portX, dropX),
    dropX, childBarY, xs, kMin, kMax,
    barX1: Math.min(kMin, dropX), barX2: Math.max(kMax, dropX)
  }
}

/**
 * 多个额外组若都走 split（下层本组横杠），必须把各自的 childBarY 错开：
 * 同一 y 上两组横杠若 x 区间重叠会共线（属主验收要求「无共线重叠」）。
 * 第 0 个在 baseY 下方 startOffset，其后每个再下移 gap；minChildEnd = 子女竖线末端，
 * 最后一个横杠必须至少留 minMargin 才不贴到子女。返回 false = 空间不够（调用方回退老画法）。
 */
export function staggerSplitChildBars(plans = [], { baseY, minChildEnd, startOffset = 4, gap = 3, minMargin = 1.5 }) {
  let k = 0
  for (const p of plans || []) {
    if (!p || p.mode !== 'split') continue
    p.childBarY = baseY + startOffset + k * gap
    k++
  }
  if (!k) return true
  return baseY + startOffset + (k - 1) * gap <= minChildEnd - minMargin
}
