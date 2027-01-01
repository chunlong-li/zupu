// 主根（始祖 / 外纪始祖）选择：只在真正的主根上标「始祖」，其余同纪的断代根标「开基祖」。
//
// 候选根 = 在本纪（record_type 相同）内没有在册上辈的人：
//   · 无父无母；
//   · 或上辈在另一纪（例如内纪第一人，父亲在外纪）—— 传统上也算「本支开基」。
// 入赘/招赘者不算根；出赘者（本姓男出赘外族）也不算根（见 utils/ruzhui.js）。
// 排序：世代最上（generation 最小）→ 支系后代最多（主支）→ id 最小。
// 返回：每个纪别的主根 id 集合（大小 0~2）。
import { lineageParentId } from './lineage.js'
import { isRuzhui, isChuzhui } from './ruzhui.js'

function recordTypeOf(m) {
  return m && m.record_type === '外纪' ? '外纪' : '内纪'
}

export function pickMainRootIds(list) {
  const arr = Array.isArray(list) ? list : []
  const idMap = new Map()
  for (const m of arr) {
    if (!m) continue
    idMap.set(Number(m.id), m)
  }
  // 世系挂树上辈 → 子女索引（用于比较支系大小）
  const kids = new Map()
  for (const m of arr) {
    const id = Number(m && m.id)
    const pid = lineageParentId(m)
    if (!pid || pid === id || !idMap.has(pid)) continue
    if (!kids.has(pid)) kids.set(pid, [])
    kids.get(pid).push(id)
  }
  const descCount = (id) => {
    let n = 0
    const seen = new Set([id])
    const stack = [...(kids.get(id) || [])]
    while (stack.length) {
      const cur = stack.pop()
      if (seen.has(cur)) continue
      seen.add(cur)
      n++
      for (const k of kids.get(cur) || []) stack.push(k)
    }
    return n
  }
  const best = new Map()
  for (const m of arr) {
    if (!m || isRuzhui(m) || isChuzhui(m)) continue
    const id = Number(m.id)
    const pid = lineageParentId(m)
    const dad = pid ? idMap.get(pid) : null
    if (dad && dad !== m && recordTypeOf(dad) === recordTypeOf(m)) continue // 有同纪在册上辈 → 不是开基根
    const type = recordTypeOf(m)
    const cand = { id, gen: Number(m.generation) || 0, desc: descCount(id) }
    const cur = best.get(type)
    if (!cur ||
      cand.gen < cur.gen ||
      (cand.gen === cur.gen && (cand.desc > cur.desc ||
        (cand.desc === cur.desc && cand.id < cur.id)))) {
      best.set(type, cand)
    }
  }
  const out = new Set()
  for (const v of best.values()) out.add(v.id)
  return out
}
