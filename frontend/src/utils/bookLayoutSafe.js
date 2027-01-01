// 书页排版防环/去重（垂珠内嵌世系图、纯文字书页共用）。
// 背景：选子分支带直系祖先链后，名单里可能同时有分支成员、房支外祖先、
// 占位断线（父未找到）与过继/入赘改挂；父位一旦成环或名单有重复行，
// 旧排版的递归 place / subtree 会无限展开（RangeError: Maximum call stack
// size exceeded），整支人全部没排进书页。这里在排版前统一：
//   1) 按 id 去重（祖先链与分支成员重复时保留先出现的一行，direct_ancestor 标记合并）；
//   2) 父位成环时切断环上的一条边（被切者按独立根排版，人不丢失）；
//   3) subtree 带 visited，环/重复子女不再无限展开。

export function dedupeMembersById(list) {
  const seen = new Map()
  const out = []
  for (const m of list || []) {
    if (!m) continue
    const id = Number(m.id)
    if (!id) { out.push(m); continue }
    const prev = seen.get(id)
    if (prev) {
      if (m.direct_ancestor && !prev.direct_ancestor) prev.direct_ancestor = true
      continue
    }
    seen.set(id, m)
    out.push(m)
  }
  return out
}

// parentOfRaw(m) -> 父 id（0 = 无）。返回 { parentOf, cutIds }：
// parentOf(m) 给出防环后的父 id（父不在名单内/自指/成环切边时为 0）。
export function safeParentOf(list, parentOfRaw) {
  const ids = new Set((list || []).map(m => Number(m && m.id)).filter(Boolean))
  const parent = new Map()
  for (const m of list || []) {
    const id = Number(m && m.id)
    if (!id) continue
    let pid = Number(parentOfRaw(m)) || 0
    if (pid === id || !ids.has(pid)) pid = 0
    parent.set(id, pid)
  }
  // 迭代找环：沿父链上行，颜色 1=本趟路径上，2=已确认无环
  const state = new Map()
  const cutIds = []
  for (const start of parent.keys()) {
    if (state.get(start) === 2) continue
    const path = []
    let cur = start
    while (cur && state.get(cur) !== 2) {
      if (state.get(cur) === 1) {
        // cur 在本趟路径上再次出现 → 成环，切断 cur 的父边，环上其余人照常挂链
        parent.set(cur, 0)
        cutIds.push(cur)
        break
      }
      state.set(cur, 1)
      path.push(cur)
      cur = parent.get(cur) || 0
    }
    path.forEach(id => state.set(id, 2))
  }
  const parentOf = (m) => {
    if (!m) return 0
    return parent.get(Number(m.id)) || 0
  }
  return { parentOf, cutIds }
}

// 带 visited 的后代展开（kidsOf(id) -> 成员数组）；环/重复子女只收一次。
export function safeSubtreeIds(kidsOf, rootId) {
  const out = []
  const seen = new Set()
  const st = [rootId]
  while (st.length) {
    const c = st.pop()
    if (seen.has(c)) continue
    seen.add(c)
    out.push(c)
    const ks = kidsOf(c) || []
    for (let i = ks.length - 1; i >= 0; i--) st.push(ks[i].id)
  }
  return out
}

// 未能按房支排入世系图的人：按挂接情况分类，警告文案要说清「哪部分、为什么」，
// 不能只报人数和名字（属主 2026-12-29：横幅只说 11 人没排进，看不出是哪部分出问题）。
// ctx: { byId: Map(id->member), parentIdOf(m)->父id, cutIds: 成环切边 id 数组, nameOf(m) }
export function classifyUnplaced(miss, ctx) {
  const { byId, parentIdOf, cutIds } = ctx || {}
  const cut = new Set(cutIds || [])
  const groups = { parentMissing: [], noParent: [], genMismatch: [], cycle: [], other: [] }
  ;(miss || []).forEach((m) => {
    const pid = parentIdOf ? Number(parentIdOf(m)) || 0 : 0
    const parent = pid && byId ? byId.get(pid) : null
    if (cut.has(Number(m.id))) groups.cycle.push(m)
    else if (pid && !parent) groups.parentMissing.push(m)
    else if (!pid) groups.noParent.push(m)
    else if (parent && (Number(m.generation) || 0) - (Number(parent.generation) || 0) !== 1) groups.genMismatch.push(m)
    else groups.other.push(m)
  })
  return groups
}

const UNPLACED_LABELS = [
  ['parentMissing', '父辈不在当前名单（断线/未挂接）'],
  ['noParent', '无父辈挂接（独立根/占位）'],
  ['genMismatch', '世代与父辈不一致'],
  ['cycle', '父位成环已切边'],
  ['other', '排版未覆盖']
]

// rescued=true：已补排在世系图末尾（人不丢，只提示核对挂接）；false：真没排进去。
export function unplacedBookNote(miss, ctx, rescued) {
  const list = miss || []
  if (!list.length) return ''
  const nameOf = (ctx && ctx.nameOf) || (m => m.name || '（无名）')
  const names = list.slice(0, 10).map(nameOf).join('、') + (list.length > 10 ? '…' : '')
  const groups = classifyUnplaced(list, ctx)
  const reasons = UNPLACED_LABELS
    .filter(([k]) => groups[k].length)
    .map(([k, label]) => `${label} ${groups[k].length} 人`)
    .join('、')
  const head = rescued
    ? `⚠ 有 ${list.length} 人未能按房支排入世系图（五世一图），已补排在世系图末尾「补排」段，人不丢失：${names}。`
    : `⚠ 有 ${list.length} 人没排进世系图（五世一图）书页：${names}。`
  return head + (reasons ? `原因分类：${reasons}。请核对这些人的父辈挂接与世代。` : '')
}

// 排版失败友好提示（堆栈只进控制台，不直接显示给用户）
export function bookLayoutErrorText(e) {
  try { console.error('[书页排版]', e) } catch (_) { /* ignore */ }
  return '世系图排版失败，其余内容不受影响。请刷新重试；若仍失败，请把浏览器控制台的报错信息发给维护者。'
}
