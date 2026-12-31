// 世系筛选纯函数单测（node --test frontend/tests/）
// 虚构数据：甲(1)─乙(2)─丙(3)、丁(4 乙之弟)；戊(5)入赘娶己(6，乙之女)；
// 庚(7)同谱夫妻辛(8)无子女，配偶记录 id 与成员 id 不同、靠 linked_member_id 认定。
import { test } from 'node:test'
import assert from 'node:assert/strict'
import {
  buildParentMap, buildChildrenMap, generationRangeIds, ancestorChain,
  neighborhoodIds, kinshipTitle, wufuSet, jiuzuSet, memberOptionLabels, intersectIdSets
} from '../src/utils/lineageFilter.js'

const M = [
  { id: 1, name: '甲', gender: 1, generation: 1, father_id: 0 },
  { id: 2, name: '乙', gender: 1, generation: 2, father_id: 1 },
  { id: 3, name: '丙', gender: 1, generation: 3, father_id: 2 },
  { id: 4, name: '丁', gender: 1, generation: 2, father_id: 1 },
  { id: 5, name: '戊', gender: 1, generation: 3, father_id: 0, clan_type: '入赘',
    spouses: [{ id: 501, name: '己', linked_member_id: 6 }] },
  { id: 6, name: '己', gender: 2, generation: 3, father_id: 2,
    spouses: [{ id: 502, name: '戊', linked_member_id: 5 }] },
  { id: 7, name: '庚', gender: 1, generation: 3, father_id: 4,
    spouses: [{ id: 503, name: '辛', linked_member_id: 8 }] },
  { id: 8, name: '辛', gender: 2, generation: 3, father_id: 2,
    spouses: [{ id: 504, name: '庚', linked_member_id: 7 }] },
  // 壬(9)：只有嗣祖记录，嗣祖不当承嗣父，上行父应为生父丁
  { id: 9, name: '壬', gender: 1, generation: 3, father_id: 4,
    adoptions: [{ kind: '嗣祖', father_id: 1 }] },
  // 癸(10)：戊己之子（作者口径靠子女 mother_id 推断赘婿之妻）
  { id: 10, name: '癸', gender: 1, generation: 4, father_id: 5, mother_id: 6 }
]
const pm = buildParentMap(M)
const cm = buildChildrenMap(pm)

test('世代范围', () => {
  assert.deepEqual([...generationRangeIds(M, 2, 2)].sort(), [2, 4])
  assert.equal(generationRangeIds(M, null, null), null)
})

test('上行线与前后辈', () => {
  assert.deepEqual(ancestorChain(pm, 3), [3, 2, 1])
  const nb = neighborhoodIds(pm, cm, 2, 1, 1, M)
  for (const id of [1, 2, 3, 6]) assert.ok(nb.has(id), `含 ${id}`)
  assert.ok(!nb.has(9))
})

test('入赘挂岳父开关：开挂乙、关独立', () => {
  assert.equal(pm.get(5), 2)
  assert.equal(buildParentMap(M, { ruzhuiHangOn: false }).get(5), 0)
})

test('嗣祖不当承嗣父', () => {
  assert.equal(pm.get(9), 4)
})

test('同谱无子女夫妻称谓（linked_member_id 认定）', () => {
  const t = kinshipTitle(M, pm, 7, 8)
  assert.equal(t.bOfA, '妻子')
  assert.equal(t.aOfB, '丈夫')
})

test('赘婿随妻称谓：乙是戊的岳父', () => {
  const t = kinshipTitle(M, pm, 5, 2)
  assert.equal(t.bOfA, '岳父')
})

test('五服/九族含本人近亲', () => {
  const wf = wufuSet(pm, cm, 3, M)
  assert.ok(wf.has(2) && wf.has(1))
  const jz = jiuzuSet(pm, cm, 3, M)
  assert.ok(jz.size >= wf.size)
})

test('同名选人标签带最近关系', () => {
  const labels = memberOptionLabels(M)
  const bing = labels.find(x => x.id === 3)
  assert.match(bing.label, /丙.*父：乙/)
})

test('交集 null 不过滤', () => {
  assert.equal(intersectIdSets([null, null]), null)
  assert.deepEqual([...intersectIdSets([new Set([1, 2]), new Set([2, 3])])], [2])
})

test('spouse_id 撞号不认夫妻（配偶记录编号≠成员 id）', () => {
  // 子(20) 的配偶记录 spouse_id=22 恰与无关成员丑(22) 撞号，无 linked/partner、无共同子女
  const list = [
    { id: 20, name: '子', gender: 1, generation: 3, father_id: 0,
      spouses: [{ id: 21, name: '某氏', spouse_id: 22 }] },
    { id: 22, name: '丑', gender: 2, generation: 3, father_id: 0 }
  ]
  const t = kinshipTitle(list, buildParentMap(list), 20, 22)
  assert.equal(t.bOfA, '')
  assert.equal(t.aOfB, '')
})

test('partner_member_id 单侧记录认夫妻', () => {
  const list = [
    { id: 30, name: '寅', gender: 1, generation: 3, father_id: 0,
      spouses: [{ id: 31, name: '卯', partner_member_id: 32 }] },
    { id: 32, name: '卯', gender: 2, generation: 3, father_id: 0 }
  ]
  const t = kinshipTitle(list, buildParentMap(list), 30, 32)
  assert.equal(t.bOfA, '妻子')
  assert.equal(t.aOfB, '丈夫')
})
