// 垂丝/世代分层视口裁剪单测（虚构数据）
// 运行：node --test frontend/tests/treeViewport.test.mjs
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { viewRectFromPanZoom, filterVisible, filterVisibleEdges, VIEW_MARGIN } from '../src/utils/treeViewport.js'
import { pathBounds } from '../src/utils/svgBounds.js'

test('viewRect：pan/zoom 换算 + 四周留白与宝塔/垂吊同口径', () => {
  const r = viewRectFromPanZoom({ panX: 40, panY: 40, zoom: 1, viewW: 1400, viewH: 900 })
  assert.deepEqual(r, { x0: -40 - VIEW_MARGIN, y0: -40 - VIEW_MARGIN, x1: 1360 + VIEW_MARGIN, y1: 860 + VIEW_MARGIN })
  const r2 = viewRectFromPanZoom({ panX: -1000, panY: -500, zoom: 2, viewW: 1000, viewH: 600, margin: 0 })
  assert.deepEqual(r2, { x0: 500, y0: 250, x1: 1000, y1: 550 })
  // zoom 异常不除零
  assert.ok(Number.isFinite(viewRectFromPanZoom({ zoom: 0, viewW: 100, viewH: 100 }).x1))
})

test('1800 人量化：可读缩放下只挂视口附近一小片，导出全量不裁', () => {
  // 虚构大树：60 列 × 30 行，列距 120、行距 110（垂丝/世代量级）
  const nodes = []
  for (let row = 0; row < 30; row++) {
    for (let col = 0; col < 60; col++) nodes.push({ id: row * 60 + col, x: col * 120, y: row * 110 })
  }
  const boundsOf = (n) => ({ x0: n.x - 92, y0: n.y, x1: n.x + 92, y1: n.y + 58 }) // 含左侧配偶框延伸
  const rect = viewRectFromPanZoom({ panX: 40, panY: 40, zoom: 1, viewW: 1400, viewH: 900 })
  const vis = filterVisible(nodes, rect, boundsOf)
  assert.ok(vis.length < nodes.length / 4, `可见 ${vis.length}/1800 应远小于全量`)
  assert.ok(vis.some(n => n.id === 0), '左上始祖在视口内')
  assert.ok(!vis.some(n => n.x > 6000 && n.y > 2500), '远端节点被裁')
  assert.equal(filterVisible(nodes, rect, boundsOf, true).length, 1800, 'exportAll 全量')
  assert.equal(filterVisible(nodes, null, boundsOf).length, 1800, '无 rect 不裁')
})

test('定位后目标必在可见集（pan 居中目标）', () => {
  const target = { id: 999, x: 5000, y: 2200 }
  const zoom = 1.5, viewW = 1200, viewH = 800
  const rect = viewRectFromPanZoom({ panX: viewW / 2 - target.x * zoom, panY: viewH / 2 - target.y * zoom, zoom, viewW, viewH })
  const vis = filterVisible([target], rect, (n) => ({ x0: n.x - 16, y0: n.y - 16, x1: n.x + 16, y1: n.y + 90 }))
  assert.equal(vis.length, 1)
})

test('连线按预计算包围盒裁剪，解析失败的线宁多画不漏画', () => {
  const edges = [{ d: 'M0 0 L100 0 L100 80' }, { d: 'M9000 9000 L9100 9000' }, { d: '' }]
  const boxes = edges.map(e => pathBounds(e.d))
  const rect = viewRectFromPanZoom({ panX: 0, panY: 0, zoom: 1, viewW: 1000, viewH: 800, margin: 0 })
  const vis = filterVisibleEdges(edges, boxes, rect)
  assert.deepEqual(vis, [edges[0], edges[2]])
  assert.equal(filterVisibleEdges(edges, boxes, rect, true).length, 3)
})
