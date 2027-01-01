// 牒记/五世一提书页窗口化单测（虚构数据）
// 运行：node --test frontend/tests/pageWindow.test.mjs
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { isPageOn, mergeNearPending, forcePageOn } from '../src/utils/pageWindow.js'

test('150 页整本：窗口恒定约 5 页，滚动近挂远卸', () => {
  let near = new Set()
  const flush = (pending) => { const r = mergeNearPending(near, pending); near = r.next; return r.changed }
  // 首屏：近阈值内 0..4 页挂载
  flush(new Map([0, 1, 2, 3, 4].map(k => [k, true])))
  assert.equal(near.size, 5)
  assert.ok(isPageOn(false, near, 2) && !isPageOn(false, near, 100))
  // 滚到中段：5..9 近、0..4 远（双阈值迟滞：一帧内批量合并）
  const pending = new Map()
  for (let k = 0; k < 5; k++) pending.set(k, false)
  for (let k = 5; k < 10; k++) pending.set(k, true)
  assert.ok(flush(pending))
  assert.deepEqual([...near].sort((a, b) => a - b), [5, 6, 7, 8, 9])
  // 同状态重复回报不触发重渲染（changed=false 且集合引用不变）
  const before = near
  assert.equal(flush(new Map([[5, true], [0, false]])), false)
  assert.equal(near, before)
})

test('同页一帧内近→远以最后一次为准，远→近同理', () => {
  const pending = new Map()
  pending.set('sheet3', true); pending.set('sheet3', false)
  assert.equal(mergeNearPending(new Set(), pending).changed, false)
  const pending2 = new Map()
  pending2.set('sheet3', false); pending2.set('sheet3', true)
  const r = mergeNearPending(new Set(), pending2)
  assert.ok(r.changed && r.next.has('sheet3'))
})

test('打印 renderAll 全量展开，印后恢复窗口集合不变', () => {
  const near = new Set([10, 11, 12])
  for (let k = 0; k < 150; k++) assert.ok(isPageOn(true, near, k), `打印时第 ${k} 页应渲染`)
  assert.ok(isPageOn(false, near, 11) && !isPageOn(false, near, 0), '印后只剩窗口页')
})

test('目录跳转强制挂目标页，且清掉待处理卸载防刚挂又卸', () => {
  const near = new Set([0, 1, 2])
  const pending = new Map([['sheet80', false]]) // IO 刚回报远离、还没 flush
  const next = forcePageOn(near, pending, 'sheet80')
  assert.ok(next.has('sheet80') && isPageOn(false, next, 'sheet80'))
  assert.equal(pending.size, 0)
  const r = mergeNearPending(next, pending)
  assert.ok(r.next.has('sheet80'), 'flush 不卸跳转目标页')
  // 已在窗口内：原样返回不触发重渲染
  assert.equal(forcePageOn(next, null, 'sheet80'), next)
})

test('空 pending / 空集合不报错', () => {
  assert.deepEqual(mergeNearPending(new Set([1]), null), { next: new Set([1]), changed: false })
  assert.equal(mergeNearPending(null, new Map([[1, true]])).next.has(1), true)
  assert.equal(isPageOn(false, null, 1), false)
})
