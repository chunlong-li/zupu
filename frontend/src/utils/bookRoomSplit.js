// 五世一图「房」拆分（DiejiBookPages 用）：一房太宽装不进半幅时按分支拆段。
//
// 丢人根因（2026-12-29 属主报「有 11 人没排进书页」）：旧拆分默认一房只有一个根，
// 从根沿单传链找到分叉点后，只把分叉点各子的子树装箱，链上祖先进 chain。
// 但「rest 房」是把窗口内所有没被房头子树覆盖的人塞在一起的集合，里面可以有
// 多个互不相连的根（断线/占位/父辈不在名单/世代与父辈不一致被窗口切断的支系）。
// 旧逻辑只保留第一个根那一支，其余根整支被丢弃 → 横幅报没排进书页。
// 这里保证：拆分后每个 id 要么在某段 ids 里，要么在某段 chain（祖先链）里，
// 多根先按根分区、覆盖不到的 leftover 单独成段，绝不静默丢弃。
//
// opts:
//   kidsIn(id, set) -> 本段 ids 集合内子女 id 数组
//   parentIdOf(id) -> 父 id（0 = 无/不在名单）
//   subtreeIds(id) -> 后代 id 数组（含自身，防环）
//   layoutOf(ids) -> { w, ... } 本房排版结果（宽度判断用）
//   maxWidth -> 一段可用宽度；gap -> 段内房距
// 返回 pieces: [{ ids, L, cont, parent, chain }]
export function splitRoomPieces(idsIn, opts) {
  const { kidsIn, parentIdOf, subtreeIds, layoutOf, maxWidth, gap = 34, depth = 0, prefix = [] } = opts
  const ids = [...new Set(idsIn)]
  if (!ids.length) return []
  const L = layoutOf(ids)
  // 装得下 / 不可再拆：原样成段（prefix 是本段的祖先链，[] = 房首段）
  if (L.w <= maxWidth || ids.length <= 1 || depth > 6) {
    return [{ ids, L, cont: false, parent: prefix[prefix.length - 1] || 0, chain: prefix }]
  }
  const set = new Set(ids)
  const roots = ids.filter(id => !set.has(parentIdOf(id)))
  const subOpts = { ...opts, depth: depth + 1 }
  if (roots.length !== 1) {
    // 多根（rest 房/窗口切断的支系）或无根（成环残余）：按根分区逐支拆，
    // 谁也覆盖不到的人单独成段——旧逻辑在这里把非首根整支丢掉。
    const covered = new Set()
    const out = []
    roots.forEach((r) => {
      const sub = subtreeIds(r).filter(id => set.has(id) && !covered.has(id))
      sub.forEach(id => covered.add(id))
      if (sub.length) out.push(...splitRoomPieces(sub, { ...subOpts, prefix }))
    })
    const leftover = ids.filter(id => !covered.has(id))
    if (leftover.length) out.push(...splitRoomPieces(leftover, { ...subOpts, prefix }))
    return out.length ? out : [{ ids, L, cont: false, parent: prefix[prefix.length - 1] || 0, chain: prefix }]
  }
  const root = roots[0]
  let node = root
  let guard = 0
  while (node && guard++ < 40) {
    const ch = kidsIn(node, set)
    if (ch.length >= 2) break
    if (!ch.length) { node = null; break }
    node = ch[0]
  }
  const ch = node ? kidsIn(node, set) : []
  if (!node || ch.length < 2) {
    return [{ ids, L, cont: false, parent: prefix[prefix.length - 1] || 0, chain: prefix }]
  }
  // 本房祖先链：房首 → 本次拆分点（含）
  const localChain = []
  {
    let c2 = root
    let g2 = 0
    while (c2 && c2 !== node && g2++ < 40) {
      localChain.push(c2)
      const ks2 = kidsIn(c2, set)
      if (ks2.length !== 1) break
      c2 = ks2[0]
    }
    localChain.push(node)
  }
  const chain = prefix.concat(localChain)
  // 子房按排行贪心装箱
  const chunks = []
  let cur = []
  let curW = 0
  const covered = new Set(localChain)
  ch.forEach((c) => {
    const sub = subtreeIds(c).filter(id => set.has(id))
    sub.forEach(id => covered.add(id))
    const Lc = layoutOf(sub)
    if (!cur.length || curW + gap + Lc.w <= maxWidth) {
      cur.push(sub)
      curW += (cur.length > 1 ? gap : 0) + Lc.w
    } else {
      chunks.push(cur)
      cur = [sub]
      curW = Lc.w
    }
  })
  if (cur.length) chunks.push(cur)
  const out = []
  chunks.forEach((chunk, i) => {
    const parts = splitRoomPieces(chunk.flat(), { ...subOpts, prefix: chain })
    parts.forEach((pc, j) => out.push({ ...pc, cont: i > 0 || j > 0 || pc.cont }))
  })
  // 兜底：不在祖先链、也不在任何子房里的人（挂接异常/跨支引用）单独成段，不丢
  const leftover = ids.filter(id => !covered.has(id))
  if (leftover.length) out.push(...splitRoomPieces(leftover, { ...subOpts, prefix }))
  return out
}
