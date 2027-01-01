// 入赘夫妻树图只出一组单测（虚构数据）
// 运行：node --test frontend/tests/ruzhuiMerge.test.mjs
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { decorateRuzhuiHang } from '../src/utils/ruzhui.js'

// 甲(1)─乙(2)；戊(5)入赘娶己(6，乙之女)；癸(10)为戊己之子
const M = [
  { id: 1, name: '甲', gender: 1, generation: 1, father_id: 0 },
  { id: 2, name: '乙', gender: 1, generation: 2, father_id: 1 },
  { id: 5, name: '戊', gender: 1, generation: 3, father_id: 0, clan_type: '入赘',
    spouses: [{ id: 501, name: '旧名', type: '正配', linked_member_id: 6 }] },
  { id: 6, name: '己', gender: 2, generation: 3, father_id: 2,
    spouses: [{ id: 502, name: '戊', linked_member_id: 5 }] },
  { id: 10, name: '癸', gender: 1, generation: 4, father_id: 5, mother_id: 6 }
]

test('入赘树图只出一组：妻子并入女婿组、配偶名以成员名为准、子女随组', () => {
  const out = decorateRuzhuiHang(M, M, { mergeWife: true })
  assert.ok(!out.some(m => m.id === 6), '妻子主节点不再单列')
  const husband = out.find(m => m.id === 5)
  assert.equal(husband._ruzhui_father_id, 2)
  assert.equal(husband.spouses[0].name, '己')
  assert.ok(out.some(m => m.id === 10 && m.father_id === 5), '子女随女婿组')
  // 不合并口径（书页/筛选等）妻子仍在
  assert.ok(decorateRuzhuiHang(M, M).some(m => m.id === 6))
})

test('妻另有他夫子女时不合并，防丢支', () => {
  const data = [...M, { id: 11, name: '子', gender: 1, generation: 4, father_id: 2, mother_id: 6 }]
  const out = decorateRuzhuiHang(data, data, { mergeWife: true })
  assert.ok(out.some(m => m.id === 6), '妻子主节点保留')
})

test('锚点子女外另有 father_id=0 子女时不合并，防无母孤儿', () => {
  const data = [...M, { id: 12, name: '孤', gender: 1, generation: 4, father_id: 0, mother_id: 6 }]
  const out = decorateRuzhuiHang(data, data, { mergeWife: true })
  assert.ok(out.some(m => m.id === 6), '妻子主节点保留')
  assert.ok(out.some(m => m.id === 12), '无父子女保留')
})

test('father_id=0 且只填 mother_spouse_id（女婿名下妻行）时不合并', () => {
  const data = [...M, { id: 13, name: '孤', gender: 1, generation: 4, father_id: 0, mother_id: 0, mother_spouse_id: 501 }]
  const out = decorateRuzhuiHang(data, data, { mergeWife: true })
  assert.ok(out.some(m => m.id === 6), '妻子主节点保留')
  assert.ok(out.some(m => m.id === 13), '无父子女保留')
})

test('father_id=0 且 mother_spouse_id 指妻自己名下配偶行时不合并', () => {
  const data = [...M, { id: 14, name: '孤', gender: 2, generation: 4, father_id: 0, mother_id: 0, mother_spouse_id: 502 }]
  const out = decorateRuzhuiHang(data, data, { mergeWife: true })
  assert.ok(out.some(m => m.id === 6), '妻子主节点保留')
})

test('他夫子女只填 mother_spouse_id 时不合并，防丢支', () => {
  const data = [...M, { id: 15, name: '子', gender: 1, generation: 4, father_id: 2, mother_id: 0, mother_spouse_id: 501 }]
  const out = decorateRuzhuiHang(data, data, { mergeWife: true })
  assert.ok(out.some(m => m.id === 6), '妻子主节点保留')
})

test('锚点子女填 mother_spouse_id 仍正常合并（不误阻）', () => {
  const data = M.map(m => m.id === 10 ? { ...m, mother_spouse_id: 501 } : m) // mother_id 仍在：妻推断靠它，mother_spouse_id 只作归组
  const out = decorateRuzhuiHang(data, data, { mergeWife: true })
  assert.ok(!out.some(m => m.id === 6), '妻子并入女婿组')
  assert.ok(out.some(m => m.id === 10 && m.father_id === 5), '子女随女婿组')
})

test('子女挂妻名下（father_id=妻）时不合并，防丢父线', () => {
  const data = [...M, { id: 16, name: '子', gender: 1, generation: 4, father_id: 6, mother_id: 0, mother_spouse_id: 502 }]
  const out = decorateRuzhuiHang(data, data, { mergeWife: true })
  assert.ok(out.some(m => m.id === 6), '妻子主节点保留')
})
