// 过继/收养统一口径（树图 / 世系图 / 书页多视图共用）
//
// kind 三类：嗣父（上一世代承嗣）/ 养父 / 嗣祖（孙辈过继给祖辈承嗣）。
// 兼祧 = 同一人有多位「嗣父」（仅 kind=嗣父；本谱看 father_name，谱外看 father_text）。
// 与后端 member_chuizhu.go 的 fosterNames / zuNames 口径一致：只看关系的显示姓名字段。
// 树图/世系图的左侧标注在「入继 / 收养」后加一个字「兼」（不超一列宽）；
// 行传/谱书正文由后端输出「（兼祧）」，此处不重复拼正文。
//
// 嗣祖（孙辈→祖辈，至少上两代）：不改本人世代、不改树挂载（仍跟生父），
// 只在图上标「嗣孙」，承嗣祖辈名下由后端补「嗣孙Y」。

import { lineageParentId } from './lineage.js'

// ── 兼祧子女「按房线」归属（2026-12-22 属主定；2026-12-26 挂载也按它分）──────────
// 值只两种（空 = 老数据没填）：生父线（归生父房）/ 嗣父线（归嗣父房）。
// 定义放这里（adoptInfo 不依赖 spouseGroups，避免循环引用），spouseGroups 再导出给各视图。
export const LINE_BIRTH = '生父'
export const LINE_FOSTER = '嗣父'

export function normalizeLineSide(v) {
  const s = String(v == null ? '' : v).trim()
  if (s === '生父' || s === '生父线' || s === 'birth') return LINE_BIRTH
  if (s === '嗣父' || s === '嗣父线' || s === 'foster') return LINE_FOSTER
  return ''
}

// 该成员作为「子女」归哪条线：没填 / 生父 → 生父线；嗣父 → 嗣父线
export function childLineOf(m) {
  return normalizeLineSide(m && m.lineage_side) === LINE_FOSTER ? LINE_FOSTER : LINE_BIRTH
}

function adoptKind(a) {
  const k = String((a && a.kind) || '').trim()
  return k || '嗣父'
}

export function isFosterRow(a) {
  if (!a) return false
  if (adoptKind(a) !== '嗣父') return false
  const name = String(a.father_name || '').trim() || String(a.father_text || '').trim()
  return !!name
}

// 嗣祖关系（本人是孙辈、被过继给祖辈承嗣）：谱内/谱外都要有名字才显示
export function zuRows(m) {
  const ads = Array.isArray(m && m.adoptions) ? m.adoptions : []
  return ads.filter(a => a && adoptKind(a) === '嗣祖' &&
    (String(a.father_name || '').trim() || String(a.father_text || '').trim()))
}

export function zuNames(m) {
  return zuRows(m)
    .map(a => String(a.father_name || '').trim() || String(a.father_text || '').trim())
    .filter(Boolean)
}

export function hasZu(m) {
  return zuRows(m).length > 0
}

export function fosterRows(m) {
  const ads = Array.isArray(m && m.adoptions) ? m.adoptions : []
  return ads.filter(isFosterRow)
}

export function isJiantiao(m) {
  return fosterRows(m).length >= 2
}

export function fosterNames(m) {
  return fosterRows(m)
    .map(a => String(a.father_name || '').trim() || String(a.father_text || '').trim())
    .filter(Boolean)
}

// 承嗣父侧标注：生父在谱内=入继、生父在谱外=收养；兼祧加「兼」。
// opts.trad 繁体；opts.short 世代分层图用单字「入/收」。
export function adoptInMark(m, bioInBook, opts = {}) {
  const short = !!opts.short
  const trad = !!opts.trad
  const base = short
    ? (bioInBook ? '入' : '收')
    : (bioInBook ? (trad ? '入繼' : '入继') : (trad ? '收養' : '收养'))
  return base + (isJiantiao(m) ? '兼' : '')
}

// 嗣孙标注（谱图/世系图/书页）：与「入继」同一条标注位，两字「嗣孙」不超宽，
// 一眼能看出是孙辈过继给祖辈承嗣（不是本人入继到嗣父）。
export function zuMark(m, opts = {}) {
  return opts.trad ? '嗣孫' : '嗣孙'
}

// 行传/牒记正文用（仅在前端自拼时用）
export function jianTiaoSuffix(m) {
  return isJiantiao(m) ? '（兼祧）' : ''
}

// ── 配对颜色（方案 A：同色标记，不画跨支虚线）──────────────────────────────
// 一条 member_adoptions 记录 = 一次过继（member_id=被过继者，father_id=承嗣父/嗣祖/养父）。
// 生父侧「出继」与承嗣父侧「入继/收养/嗣孙」用同一颜色；不同关系用不同颜色。
// 色号只由关系本身决定 → 跨页面、刷新、编辑保存都稳定：
//   · 优先用后端 member_adoptions.id（保存时保留原 id，不再删了重建）；
//   · 老接口缺 id 时退化为稳定键 member_id|father_id|kind|father_text 的哈希。
// 同一个人有多条关系（兼祧）时按 id/键排序后跳过已占色，保证各条不同色。
export const ADOPT_COLORS = [
  '#c62828', '#d84315', '#b26a00', '#558b2f', '#2e7d32',
  '#00796b', '#0277bd', '#303f9f', '#6a1b9a', '#ad1457'
]

function adoptName(a) {
  return String((a && a.father_name) || '').trim() || String((a && a.father_text) || '').trim()
}

// 该成员所有有实际承嗣对象的关系（含嗣父/养父/嗣祖；空行不算）
export function adoptRowsAll(m) {
  const ads = Array.isArray(m && m.adoptions) ? m.adoptions : []
  return ads.filter(a => a && (Number(a.father_id) > 0 || adoptName(a)))
}

// 稳定配对键：优先用后端给的 rel_key（member_id|father_id|kind|father_text）
export function adoptRowKey(m, a) {
  if (a && a.rel_key) return String(a.rel_key)
  const mid = Number((a && a.member_id) || (m && m.id) || 0)
  return [mid, Number((a && a.father_id) || 0), adoptKind(a), String((a && a.father_text) || '').trim()].join('|')
}

export function adoptRowLabel(a) {
  if (!a) return ''
  const kind = adoptKind(a)
  const nm = adoptName(a)
  return kind + (nm ? ' ' + nm : '')
}

function adoptHashKey(s) {
  let h = 2166136261
  const str = String(s || '')
  for (let i = 0; i < str.length; i++) {
    h ^= str.charCodeAt(i)
    h = Math.imul(h, 16777619)
  }
  return h >>> 0
}

function adoptBaseIndex(m, a, total) {
  const id = Number(a && a.id) || 0
  if (id > 0) return ((id % total) + total) % total
  return adoptHashKey(adoptRowKey(m, a)) % total
}

// 当前视图主标注（入继/收养/嗣孙）对应的那条关系：与后端 fillAdoptFather 同口径
export function adoptDisplayRow(m) {
  const ads = adoptRowsAll(m)
  for (const a of ads) if (adoptKind(a) === '嗣父' && Number(a.father_id) > 0) return a
  for (const a of ads) if (adoptKind(a) === '养父' && Number(a.father_id) > 0) return a
  for (const a of ads) if (adoptKind(a) === '嗣祖' && adoptName(a)) return a
  return null
}

// 这条关系在该成员所有关系里的颜色（同一成员的多条关系保证不同色）
export function adoptRowColor(m, row, rows) {
  if (!row) return ''
  const list = (Array.isArray(rows) && rows.length ? rows : adoptRowsAll(m)).slice()
  const target = adoptRowKey(m, row)
  list.sort((x, y) => {
    const xi = Number(x && x.id) || 0
    const yi = Number(y && y.id) || 0
    if (xi && yi && xi !== yi) return xi - yi
    return adoptRowKey(m, x).localeCompare(adoptRowKey(m, y))
  })
  const used = new Set()
  for (const r of list) {
    let idx = adoptBaseIndex(m, r, ADOPT_COLORS.length)
    while (used.has(idx)) idx = (idx + 1) % ADOPT_COLORS.length
    used.add(idx)
    if (adoptRowKey(m, r) === target) return ADOPT_COLORS[idx]
  }
  return ADOPT_COLORS[adoptBaseIndex(m, row, ADOPT_COLORS.length)]
}

// 视图直接用：主标注颜色 + 所有关系的同色圆点（含主关系，便于与前者的文字颜色互相对照）
export function adoptMarksOf(m) {
  const primary = adoptDisplayRow(m)
  if (!primary) return { color: '', primaryKey: '', dots: [] }
  const rows = adoptRowsAll(m)
  return {
    color: adoptRowColor(m, primary, rows),
    primaryKey: adoptRowKey(m, primary),
    dots: rows.map(a => ({
      color: adoptRowColor(m, a, rows),
      key: adoptRowKey(m, a),
      kind: adoptKind(a),
      title: adoptRowLabel(a)
    }))
  }
}

// 可见性判定（has 可以是函数或 Set；不传 = 都算可见）
export function adoptCanSee(has) {
  return (fid) => {
    if (!fid) return false
    if (typeof has === 'function') return !!has(fid)
    if (has && typeof has.has === 'function') return has.has(fid)
    return true
  }
}

// ── 承嗣挂载计划（2026-12-25 属主定：兼祧要在生父 + 每位嗣父下都看到人）──────
//
// 双挂的做法（看清它挂的是什么）：
//   · 本人那份（带配偶列）只挂一家：后端 adopt_father_id 指向的首位本谱嗣父（没有嗣父才取养父）；
//   · 生父下挂「出继」副本 —— 只复制**本人节点**（含配偶列），不是把整支子树复制一遍；
//   · 其余每位本谱承嗣父（嗣父/养父）下也各挂一个同人副本。
// 每份副本用「那一条关系」自己的颜色，多份之间靠同名 + 同色圆点 + 标注里的「兼」看出是同一人。
// 子嗣不复制到每份里：**按 lineage_side 只挂到父亲对应的那一份**（见下面 adoptHangSlots），
// 所以节点数只多出「每人副本数」，不随子树/页数爆炸。
//
// has(id)：该承嗣父是否在当前视图可见（房支/纪别筛选后）；不传 = 都算可见。
// 返回：
//   bioId   生父（无生父取生母，同 lineageParentId）
//   points  所有本谱承嗣点（只 kind=嗣父/养父，father_id>0 且可见；同一位多行只留第一条）
//   primary 本人（带子嗣）挂到的那条（= 后端 adopt_father_id：首个本谱嗣父 > 养父）
//   home    承嗣父就是生父本人的那条（如「一子兼承父房与叔房」）：本人仍挂生父，
//           不另挂副本，只在生父这支的本人节点上加「入继兼」标记
//   extras  除 primary/home 外、需要各挂一个同人副本的承嗣点（兼祧其余每位嗣父）
export function adoptHangPlan(m, has) {
  const bioId = lineageParentId(m)
  const rows = adoptRowsAll(m)
  const canSee = adoptCanSee(has)
  const points = []
  const seen = new Set()
  for (const a of rows) {
    const kind = adoptKind(a)
    if (kind !== '嗣父' && kind !== '养父') continue
    const fid = Number(a.father_id) || 0
    if (!fid || seen.has(fid) || !canSee(fid)) continue
    seen.add(fid)
    points.push({
      fatherId: fid,
      row: a,
      kind,
      key: adoptRowKey(m, a),
      color: adoptRowColor(m, a, rows),
      isHome: fid === bioId
    })
  }
  // 主关系与后端 fillAdoptFather 同口径：优先用 adopt_father_id；
  // 老接口没带该字段时退回「首个本谱嗣父 > 养父」
  const oldId = Number(m && m.adopt_father_id) || 0
  let primary = null
  if (oldId && oldId !== bioId) primary = points.find(p => p.fatherId === oldId) || null
  if (!primary && !oldId) {
    primary = points.find(p => p.kind === '嗣父' && !p.isHome) ||
      points.find(p => p.kind === '养父' && !p.isHome) || null
  }
  const home = points.find(p => p.isHome) || null
  const extras = points.filter(p => !p.isHome && (!primary || p.fatherId !== primary.fatherId))
  return { bioId, points, primary, home, extras }
}

// ── 子嗣按房挂载（2026-12-26 属主定：兼祧几房就挂几条后代线，每房都要有自己的子嗣）
//
// 兼祧者（≥2 位嗣父）在树上有多份**同人节点**（沿用上一轮口径，不新增整支复制）：
//   self   本人那份（带配偶列；挂在主嗣父 = adopt_father_id / 首位本谱嗣父下；
//          兼承本房「嗣父=生父本人」时就在生父下）
//   bio    生父支那份（生父下的「出继」副本；本人就在生父下时没有独立副本）
//   extras 其余每位本谱嗣父下的同人副本
// 每个 slot 带 roomId = 这一份对应该父亲的哪一房（member_adoptions.id；0 = 本生/生父房）。
// 子嗣的归属：
//   · 新数据用 lineage_adoption_id 指明「父亲的那一房」→ 精确挂到该房副本下；
//   · 老数据没有 lineage_adoption_id：lineage_side=生父/空 → 生父支那份（没有独立生父支 → 本人那份）；
//     lineage_side=嗣父 → 本人那份（= 主嗣父位，兼容映射）；
//   · 父亲不是兼祧（无嗣父 / 只有 1 位嗣父 / 养父 / 老数据）→ 一律本人那份（与改前一致）。
// 每个子嗣只挂一份 → 人数、页数不变（不会在多份里重复挂同一批子嗣）。

/** 关系行 id（老接口缺 id 时为 0） */
function adoptRowID(p) {
  return Number(p && p.row && p.row.id) || 0
}

/**
 * 该成员自己在树上的全部挂载位（1 份本人 + 需要时的副本），以及每份与上辈的关系。
 * 返回 { plan, bioId, bioDistinct, selfAtBio, slots:[{slot,fatherId,rel,point,roomId}] }
 *   slot  : 'self' 本人那份 | 'bio' 生父支副本 | 'extra' 兼祧其余嗣父副本
 *   rel   : '生父' | '嗣父'（该份挂到「父亲」的哪一份，用 adoptHangTarget 解析）
 *   roomId: 这一份代表的房（member_adoptions.id；0 = 本生/生父房），供 views 建房间索引
 */
export function adoptHangSlots(m, has) {
  const plan = adoptHangPlan(m, has)
  const canSee = adoptCanSee(has)
  const bioId = plan.bioId
  const bioInTree = bioId > 0 && canSee(bioId)
  const slots = []
  if (plan.primary) {
    // 出继/入继：本人那份挂主嗣父，生父下另挂一份（独立生父支）
    slots.push({ slot: 'self', fatherId: plan.primary.fatherId, rel: LINE_FOSTER, point: plan.primary, roomId: adoptRowID(plan.primary) })
    if (bioInTree) slots.push({ slot: 'bio', fatherId: bioId, rel: childLineOf(m), point: null, roomId: 0 })
  } else if (bioInTree) {
    // 本人就在生父下（含兼承本房：嗣父=生父本人）：没有独立生父支副本
    slots.push({ slot: 'self', fatherId: bioId, rel: plan.home ? LINE_FOSTER : childLineOf(m), point: plan.home || null, roomId: adoptRowID(plan.home) })
  } else {
    slots.push({ slot: 'self', fatherId: 0, rel: '', point: plan.home || null, roomId: adoptRowID(plan.home) })
  }
  plan.extras.forEach((p, j) => {
    slots.push({ slot: 'extra', idx: j, fatherId: p.fatherId, rel: LINE_FOSTER, point: p, roomId: adoptRowID(p) })
  })
  return {
    plan, bioId,
    bioDistinct: !!(plan.primary && bioInTree),
    selfAtBio: !plan.primary && bioInTree,
    slots
  }
}

/**
 * 子嗣挂到「父亲」的哪一份（按房/按线分开挂）：
 *   posOf  父亲 id → { self, bio, rooms }（rooms: 房号 member_adoptions.id → 该房副本；
 *          bio = 独立的生父支那份，没有则 null / 缺省）
 *   rel    与该父亲的关系（'生父' | '嗣父'，见 adoptHangSlots）
 *   roomId 子嗣的 lineage_adoption_id（0/缺省 = 没指定，走老规则）
 * 优先级：指定了房号且父亲确有这一房 → 该房副本；否则老规则（生父线→生父支那份，其余→本人那份）。
 * 返回 null = 没挂上（调用方当根处理，不丢人）。
 */
export function adoptHangTarget(fatherId, rel, posOf, getFather, roomId) {
  if (!fatherId || !posOf) return null
  const pos = typeof posOf.get === 'function' ? posOf.get(fatherId) : posOf[fatherId]
  if (!pos) return null
  const rid = Number(roomId) || 0
  if (rid > 0 && pos.rooms) {
    const hit = typeof pos.rooms.get === 'function' ? pos.rooms.get(rid) : pos.rooms[rid]
    if (hit != null) return hit
  }
  const father = typeof getFather === 'function'
    ? getFather(fatherId)
    : (getFather && typeof getFather.get === 'function' ? getFather.get(fatherId) : null)
  if (rel === LINE_BIRTH && pos.bio && isJiantiao(father)) return pos.bio
  return pos.self != null ? pos.self : null
}

// ── 录入 UI：兼祧父亲的「按房」选项（2026-12-26）────────────────────────────
// 有几位本谱嗣父就几个选项 + 本房；value = 0（本房/生父房）或 member_adoptions.id（那一房）。
// 只需本谱承嗣父（father_id>0）——谱外嗣父在树上没有可挂的节点。
export function adoptRoomOptions(father, getMember) {
  const opts = []
  if (!father) return opts
  const bioId = lineageParentId(father)
  const bio = bioId && typeof getMember === 'function' ? getMember(bioId) : null
  const bioName = bio ? (bio.name || ((bio.surname || '') + (bio.given_name || ''))) : ''
  opts.push({
    value: 0, kind: '生父', fatherId: bioId, name: bioName,
    label: bioName ? `本房（生父 ${bioName}）` : '本房（生父未在谱）'
  })
  if (!isJiantiao(father)) return opts
  const plan = adoptHangPlan(father, () => true)
  const points = plan.points.slice().sort((a, b) => {
    const pa = plan.primary && a.fatherId === plan.primary.fatherId ? 0 : 1
    const pb = plan.primary && b.fatherId === plan.primary.fatherId ? 0 : 1
    if (pa !== pb) return pa - pb
    return (Number(a.row && a.row.id) || 0) - (Number(b.row && b.row.id) || 0)
  })
  const seen = new Set()
  for (const p of points) {
    const rid = adoptRowID(p)
    if (!rid || seen.has(rid)) continue
    seen.add(rid)
    let name = String((p.row && (p.row.father_name || p.row.father_text)) || '').trim()
    if (!name && p.fatherId && typeof getMember === 'function') {
      const fm = getMember(p.fatherId)
      name = fm ? (fm.name || ((fm.surname || '') + (fm.given_name || ''))) : ''
    }
    const kind = p.kind === '养父' ? '养父' : '嗣父'
    let label = `${kind}「${name || ('ID' + p.fatherId)}」房`
    if (plan.primary && p.fatherId === plan.primary.fatherId) label += '（主嗣父）'
    if (p.isHome) label += '（本房）'
    opts.push({
      value: rid, kind, fatherId: p.fatherId, name, label,
      primary: !!(plan.primary && p.fatherId === plan.primary.fatherId),
      home: !!p.isHome
    })
  }
  return opts
}

// 老数据兼容映射：只有 lineage_side=嗣父、没写 lineage_adoption_id → 主嗣父那一房
// （adopt_father_id / 首位本谱嗣父；兼承本房时 = 生父那一房）。生父/空 → 0（本房）。
export function legacyRoomIdOf(father, child) {
  if (!child || normalizeLineSide(child.lineage_side) !== LINE_FOSTER) return 0
  const plan = adoptHangPlan(father, () => true)
  const p = plan.primary || plan.home
  return adoptRowID(p)
}

// 该成员作为子女归哪一房（唯一入口）：显式房号优先；老数据按 lineage_side 兼容映射。0 = 本房。
export function childRoomIdOf(child, father) {
  const rid = Number(child && child.lineage_adoption_id) || 0
  if (rid > 0) return rid
  return legacyRoomIdOf(father, child)
}

// 子女归属显示文字（成员详情标签用）：房名，老数据按主嗣父映射。
export function childRoomLabel(father, child, getMember) {
  if (!father || !isJiantiao(father)) return ''
  const explicit = Number(child && child.lineage_adoption_id) > 0
  const side = normalizeLineSide(child && child.lineage_side)
  if (!explicit && !side) return ''   // 老数据没填过归属：不显示（不改变老库外观）
  const rid = childRoomIdOf(child, father)
  const opts = adoptRoomOptions(father, getMember)
  const hit = opts.find(o => Number(o.value) === Number(rid))
  if (hit) return hit.label
  if (side === LINE_FOSTER) return '嗣父线'
  if (side === LINE_BIRTH) return '本房'
  return ''
}
