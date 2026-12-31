// 房支世系图直系祖先链（本地补链）单测
// 运行：node --test frontend/tests/directAncestors.test.mjs
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { withDirectAncestors, hasDirectAncestors } from '../src/utils/directAncestors.js'

// 虚构：始祖1 → 祖2（旁支子3→孙7）→ 父4 → 支根5（房支10）→ 子6（房支10）
const all = [
  { id: 1, father_id: 0, gender: 1, branch_id: 0 },
  { id: 2, father_id: 1, gender: 1, branch_id: 0 },
  { id: 3, father_id: 2, gender: 1, branch_id: 0 },
  { id: 4, father_id: 2, gender: 1, branch_id: 0 },
  { id: 5, father_id: 4, gender: 1, branch_id: 10 },
  { id: 6, father_id: 5, gender: 1, branch_id: 10 },
  { id: 7, father_id: 3, gender: 1, branch_id: 0 }
]

test('本地补链只补直系祖先单线，不带旁支', () => {
  const sel = all.filter(m => m.branch_id === 10)
  const got = withDirectAncestors(all, sel)
  assert.deepEqual(got.map(m => m.id).sort((a, b) => a - b), [1, 2, 4, 5, 6])
  assert.equal(hasDirectAncestors(got), true)
  assert.deepEqual(got.filter(m => m.direct_ancestor).map(m => m.id).sort((a, b) => a - b), [1, 2, 4])
  // 原成员不被改写 direct_ancestor
  assert.equal(all[0].direct_ancestor, undefined)
})

test('全量选择不补链、无选择不补链', () => {
  assert.equal(withDirectAncestors(all, all), all)
  assert.deepEqual(withDirectAncestors(all, []), [])
  assert.equal(hasDirectAncestors(all), false)
})

test('过继沿嗣父上行、双挂关沿生父', () => {
  const list = [
    { id: 20, father_id: 0, gender: 1 },
    { id: 21, father_id: 20, gender: 1, adoptions: [{ father_id: 22, kind: '嗣父' }] },
    { id: 22, father_id: 23, gender: 1 },
    { id: 23, father_id: 0, gender: 1 }
  ]
  const sel = [list[1]]
  assert.deepEqual(
    withDirectAncestors(list, sel).filter(m => m.direct_ancestor).map(m => m.id).sort((a, b) => a - b),
    [22, 23])
  assert.deepEqual(
    withDirectAncestors(list, sel, { dualHang: false }).filter(m => m.direct_ancestor).map(m => m.id),
    [20])
})

test('父位成环截断不死循环', () => {
  const list = [
    { id: 40, father_id: 41, gender: 1 },
    { id: 41, father_id: 40, gender: 1 }
  ]
  const got = withDirectAncestors(list, [list[0]])
  assert.deepEqual(got.map(m => m.id), [40, 41])
})
