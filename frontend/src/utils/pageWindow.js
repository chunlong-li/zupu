// 书页窗口化（虚拟化）纯状态逻辑：牒记式 DiejiDemoView 与五世一提
// DiejiBookPages 共用。IntersectionObserver 双阈值（近挂/远卸）的回调只把
// 「页 key -> 是否近」攒进 pending Map，一帧合并一次，避免滚动中逐页触发
// 整本书重渲染；打印/导出 renderAll 时全量展开，印后恢复窗口。
// key 类型不限：牒记式用 'sheet12' 等字符串，五世一提用页下标数字。

export function isPageOn(renderAll, nearSet, key) {
  return !!renderAll || !!(nearSet && nearSet.has(key))
}

// 把一帧攒下的 pending 合并进 near 集合。返回 { next, changed }：
// 无实际变化时 next 原样返回入参集合，调用方据 changed 决定是否赋值触发渲染。
// 同一页一帧内先近后远（或反之）以 pending 里最后一次为准（Map 覆盖语义）。
export function mergeNearPending(nearSet, pending) {
  const cur = nearSet || new Set()
  if (!pending || !pending.size) return { next: cur, changed: false }
  let next = null
  for (const [k, on] of pending) {
    if (on && !cur.has(k)) { if (!next) next = new Set(cur); next.add(k) }
    if (!on && cur.has(k)) { if (!next) next = new Set(cur); next.delete(k) }
  }
  return next ? { next, changed: true } : { next: cur, changed: false }
}

// 目录跳转/高亮目标页：窗口外也要立刻挂上；同时清掉 pending 里对该页的
// 待处理卸载，防刚挂上又被下一帧 flush 卸掉。返回新集合（已在窗口内原样返回）。
export function forcePageOn(nearSet, pending, key) {
  if (pending) pending.delete(key)
  const cur = nearSet || new Set()
  if (cur.has(key)) return cur
  return new Set(cur).add(key)
}
