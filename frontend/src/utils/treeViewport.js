// 世系图视口裁剪（虚拟化）纯计算：垂丝/世代分层共用。
//
// 背景：宝塔式/垂吊/纯文字在 1.4.8 已有 viewRect 视野内渲染，垂丝图与
// 世代分层图仍整树挂 DOM（1800 人 = 每人框/圈+逐字 text+配偶+标注，
// 几万 SVG 节点），拖动/缩放明显卡。本工具与既有三视图同一口径：
// 只渲染「当前视野 + 四周留 VIEW_MARGIN 内容单位」的节点/连线，
// 导出与分页打印期间 exportAll=true 临时全量（调用方负责）。
// 连线包围盒走 utils/svgBounds.pathBounds 预计算，pan/zoom 每帧只做数值比较。

export const VIEW_MARGIN = 400 // 与 TreeView/SuTreeView 一致（内容坐标单位）

// pan/zoom（SVG g transform translate+scale）下的可见内容矩形。
export function viewRectFromPanZoom({ panX = 0, panY = 0, zoom = 1, viewW = 0, viewH = 0, margin = VIEW_MARGIN } = {}) {
  const z = Number(zoom) > 0 ? Number(zoom) : 1
  const m = Number(margin) || 0
  return {
    x0: (0 - panX) / z - m,
    y0: (0 - panY) / z - m,
    x1: ((Number(viewW) || 0) - panX) / z + m,
    y1: ((Number(viewH) || 0) - panY) / z + m
  }
}

export function rectIntersects(a, b) {
  return !!a && !!b && a.x1 > b.x0 && a.x0 < b.x1 && a.y1 > b.y0 && a.y0 < b.y1
}

// items: 节点数组；boundsOf(item) -> {x0,y0,x1,y1}（内容坐标，须含配偶/标注延伸，
// 宁多画不漏画）。renderAll（导出/打印临时全量）或无 rect 时原样返回。
export function filterVisible(items, rect, boundsOf, renderAll = false) {
  const list = items || []
  if (renderAll || !rect) return list
  return list.filter((it) => rectIntersects(boundsOf(it), rect))
}

// 连线：boxes 与 edges 一一对应（pathBounds 预计算）；包围盒缺失/无限大视为可见。
export function filterVisibleEdges(edges, boxes, rect, renderAll = false) {
  const list = edges || []
  if (renderAll || !rect) return list
  const out = []
  for (let i = 0; i < list.length; i++) {
    const b = boxes && boxes[i]
    if (!b || rectIntersects(b, rect)) out.push(list[i])
  }
  return out
}
