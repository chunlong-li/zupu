import { test } from 'node:test'
import assert from 'node:assert/strict'
import { splitRoomPieces } from '../src/utils/bookRoomSplit.js'
import { bookBirthDeathCols, bookBirthDeathPhrases } from '../src/utils/bookBirthDeath.js'
import { unplacedBookNote, classifyUnplaced } from '../src/utils/bookLayoutSafe.js'

// 构造一房：members [{id,parent}]，layoutOf 宽度 = 叶子数 * 90（模拟真实排版量级）
function harness(members) {
  const byId = new Map(members.map(m => [m.id, m]))
  const kids = new Map()
  members.forEach(m => {
    if (!m.parent) return
    if (!kids.has(m.parent)) kids.set(m.parent, [])
    kids.get(m.parent).push(m.id)
  })
  const subtreeIds = (id) => {
    const out = []
    const seen = new Set()
    const st = [id]
    while (st.length) {
      const c = st.pop()
      if (seen.has(c)) continue
      seen.add(c)
      out.push(c)
      ;(kids.get(c) || []).forEach(k => st.push(k))
    }
    return out
  }
  return {
    kidsIn: (id, set) => (kids.get(id) || []).filter(k => set.has(k)),
    parentIdOf: (id) => byId.get(id)?.parent || 0,
    subtreeIds,
    layoutOf: (ids) => {
      const set = new Set(ids)
      const leaves = ids.filter(id => !(kids.get(id) || []).some(k => set.has(k))).length
      return { w: Math.max(70, leaves * 90) }
    },
    maxWidth: 661,
    gap: 34
  }
}
const coveredIds = (pieces) => new Set(pieces.flatMap(p => [...p.ids, ...(p.chain || [])]))

test('多根 rest 房太宽时按根分区，11 人断线支系不被整支丢弃', () => {
  // 主房：1 号根带 10 个子（宽 > 半幅）；另有两条断线支系共 11 人混在同一 rest 房
  const members = [{ id: 1, parent: 0 }]
  for (let i = 0; i < 10; i++) members.push({ id: 100 + i, parent: 1 })
  // 断线支 A：元亭/元奇一支 5 人；支 B：会/运一支 6 人（父辈不在名单，parent 指向不存在 id 的
  // 情形在组件层 parentOf 已归 0，这里以独立根模拟）
  members.push(
    { id: 201, parent: 0 }, { id: 202, parent: 201 }, { id: 203, parent: 201 },
    { id: 204, parent: 202 }, { id: 205, parent: 202 },
    { id: 301, parent: 0 }, { id: 302, parent: 301 }, { id: 303, parent: 301 },
    { id: 304, parent: 302 }, { id: 305, parent: 303 }, { id: 306, parent: 303 }
  )
  const ids = members.map(m => m.id)
  const pieces = splitRoomPieces(ids, harness(members))
  const covered = coveredIds(pieces)
  assert.equal(covered.size, ids.length)
  ids.forEach(id => assert.ok(covered.has(id), `id ${id} 没排进任何段`))
})

test('单根宽房拆分：祖先链 + 各子房覆盖全员', () => {
  const members = [{ id: 1, parent: 0 }, { id: 2, parent: 1 }]
  for (let i = 0; i < 12; i++) {
    members.push({ id: 10 + i, parent: 2 })
    members.push({ id: 100 + i, parent: 10 + i })
  }
  const ids = members.map(m => m.id)
  const pieces = splitRoomPieces(ids, harness(members))
  const covered = coveredIds(pieces)
  assert.equal(covered.size, ids.length)
  assert.ok(pieces.length > 1)
  assert.ok(pieces.every(p => (p.chain || []).includes(1) && (p.chain || []).includes(2)))
})

test('生卒简式：开关开显示到年，关不显示，标记型已故不写空标记', () => {
  const m = { birth_gregorian: '1950-03-02', death_gregorian: '2020-01-01' }
  assert.deepEqual(bookBirthDeathPhrases(m), ['生1950年', '卒2020年'])
  assert.equal(bookBirthDeathCols(m, true).length, 2)
  assert.deepEqual(bookBirthDeathCols(m, false), [])
  assert.deepEqual(
    bookBirthDeathPhrases({ birth_death_short: '生一九五〇年。卒一九八五' }),
    ['生一九五〇年', '卒一九八五']
  )
  assert.deepEqual(bookBirthDeathPhrases({ birth_lunar: '一九五〇年三月', death_era: '失考' }), ['生一九五〇年', '卒'])
  assert.deepEqual(bookBirthDeathPhrases({}), [])
  assert.deepEqual(bookBirthDeathPhrases({ death_gregorian: '2020' }), ['生年未詳', '卒2020年'])
})

test('警告文案说明哪部分没排入与原因分类', () => {
  const miss = [
    { id: 1, name: '张元亭', generation: 15, father_id: 999 },
    { id: 2, name: '张会群', generation: 16, father_id: 0 },
    { id: 3, name: '张运克', generation: 20, father_id: 4 }
  ]
  const byId = new Map([[4, { id: 4, name: '父', generation: 15 }], ...miss.map(m => [m.id, m])])
  const ctx = { byId, nameOf: m => m.name, parentIdOf: m => m.father_id || 0 }
  const groups = classifyUnplaced(miss, ctx)
  assert.equal(groups.parentMissing.length, 1)
  assert.equal(groups.noParent.length, 1)
  assert.equal(groups.genMismatch.length, 1)
  const note = unplacedBookNote(miss, ctx, true)
  assert.match(note, /未能按房支排入世系图（五世一图），已补排在世系图末尾/)
  assert.match(note, /父辈不在当前名单（断线\/未挂接） 1 人/)
  assert.match(note, /世代与父辈不一致 1 人/)
  assert.match(note, /张元亭/)
})
