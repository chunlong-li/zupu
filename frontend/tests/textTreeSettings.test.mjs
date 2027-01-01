import { test } from 'node:test'
import assert from 'node:assert/strict'
import {
  TEXT_TREE_TOGGLE_KEYS as K,
  TEXT_TREE_TOGGLE_DEFAULTS as D,
  readTextTreeToggle,
  writeTextTreeToggle
} from '../src/utils/textTreeSettings.js'

function memStorage(init = {}) {
  const data = new Map(Object.entries(init))
  return {
    data,
    getItem(k) { return data.has(k) ? data.get(k) : null },
    setItem(k, v) { data.set(k, String(v)) },
    removeItem(k) { data.delete(k) }
  }
}
const throwing = {
  getItem() { throw new Error('blocked') },
  setItem() { throw new Error('blocked') }
}

test('五个开关的 localStorage 键与默认值（卒标开 / 已逝加框关 / 加框底色开 / 世代开 / 字辈开）', () => {
  assert.deepEqual({ ...K }, {
    deadBadge: 'texttree_dead_badge',
    deadFrame: 'texttree_dead_frame',
    deadFrameFill: 'texttree_dead_frame_fill',
    showGeneration: 'texttree_show_generation',
    showWord: 'texttree_show_word'
  })
  assert.deepEqual({ ...D }, {
    deadBadge: true,
    deadFrame: false,
    deadFrameFill: true,
    showGeneration: true,
    showWord: true
  })
})

test('未写过的键按各自默认值（不落盘也能保持默认）', () => {
  const st = memStorage()
  assert.equal(readTextTreeToggle(K.deadBadge, D.deadBadge, st), true)
  assert.equal(readTextTreeToggle(K.deadFrame, D.deadFrame, st), false)
  assert.equal(readTextTreeToggle(K.deadFrameFill, D.deadFrameFill, st), true)
  assert.equal(readTextTreeToggle(K.showGeneration, D.showGeneration, st), true)
  assert.equal(readTextTreeToggle(K.showWord, D.showWord, st), true)
  assert.equal(st.data.size, 0)
})

test("存储值 '1' / '0' 覆盖默认值（两个方向都生效）", () => {
  const st = memStorage({
    [K.deadBadge]: '0',
    [K.deadFrame]: '1',
    [K.deadFrameFill]: '0',
    [K.showGeneration]: '0',
    [K.showWord]: '0'
  })
  assert.equal(readTextTreeToggle(K.deadBadge, D.deadBadge, st), false)
  assert.equal(readTextTreeToggle(K.deadFrame, D.deadFrame, st), true)
  assert.equal(readTextTreeToggle(K.deadFrameFill, D.deadFrameFill, st), false)
  assert.equal(readTextTreeToggle(K.showGeneration, D.showGeneration, st), false)
  assert.equal(readTextTreeToggle(K.showWord, D.showWord, st), false)
})

test('非法存储值回落到对应默认值（旧值/损坏值不会误开或误关）', () => {
  const st = memStorage({
    [K.deadBadge]: 'true',
    [K.deadFrame]: '2',
    [K.deadFrameFill]: 'off',
    [K.showGeneration]: '',
    [K.showWord]: 'on'
  })
  assert.equal(readTextTreeToggle(K.deadBadge, D.deadBadge, st), true)
  assert.equal(readTextTreeToggle(K.deadFrame, D.deadFrame, st), false)
  assert.equal(readTextTreeToggle(K.deadFrameFill, D.deadFrameFill, st), true)
  assert.equal(readTextTreeToggle(K.showGeneration, D.showGeneration, st), true)
  assert.equal(readTextTreeToggle(K.showWord, D.showWord, st), true)
})

test("写开关统一存 '1' / '0'，只改自己的键", () => {
  const st = memStorage({ [K.deadBadge]: '1' })
  writeTextTreeToggle(K.showWord, false, st)
  writeTextTreeToggle(K.deadFrame, true, st)
  assert.equal(st.data.get(K.showWord), '0')
  assert.equal(st.data.get(K.deadFrame), '1')
  assert.equal(st.data.get(K.deadBadge), '1')
  writeTextTreeToggle(K.deadBadge, false, st)
  writeTextTreeToggle(K.deadBadge, true, st)
  assert.equal(st.data.get(K.deadBadge), '1')
  assert.equal(st.data.size, 3)
})

test('localStorage 抛错（被禁/配额满）时：读回落默认、写不抛错', () => {
  assert.equal(readTextTreeToggle(K.deadBadge, D.deadBadge, throwing), true)
  assert.equal(readTextTreeToggle(K.deadFrame, D.deadFrame, throwing), false)
  assert.doesNotThrow(() => writeTextTreeToggle(K.deadBadge, false, throwing))
})

test('旧「已逝加框」键 texttree_dead_frame 语义不变（默认关，1=开）', () => {
  assert.equal(K.deadFrame, 'texttree_dead_frame')
  assert.equal(D.deadFrame, false)
  assert.equal(readTextTreeToggle(K.deadFrame, D.deadFrame, memStorage()), false)
  assert.equal(readTextTreeToggle(K.deadFrame, D.deadFrame, memStorage({ [K.deadFrame]: '1' })), true)
})

test('新「已逝加框底色」键 texttree_dead_frame_fill：默认开（老用户未设置时保持带底色），1=带底色/0=纯框线', () => {
  assert.equal(K.deadFrameFill, 'texttree_dead_frame_fill')
  assert.equal(D.deadFrameFill, true)
  assert.equal(readTextTreeToggle(K.deadFrameFill, D.deadFrameFill, memStorage()), true)
  assert.equal(readTextTreeToggle(K.deadFrameFill, D.deadFrameFill, memStorage({ [K.deadFrameFill]: '0' })), false)
  assert.equal(readTextTreeToggle(K.deadFrameFill, D.deadFrameFill, memStorage({ [K.deadFrameFill]: '1' })), true)
  // 只开了旧「已逝加框」、没有新键 → 底色按默认开（升级后外观不变）
  const legacy = memStorage({ [K.deadFrame]: '1' })
  assert.equal(readTextTreeToggle(K.deadFrame, D.deadFrame, legacy), true)
  assert.equal(readTextTreeToggle(K.deadFrameFill, D.deadFrameFill, legacy), true)
})
