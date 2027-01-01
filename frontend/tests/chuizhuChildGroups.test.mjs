import { test } from 'node:test'
import assert from 'node:assert/strict'
import { bioChildGroups, cnChildText, legacyChildText } from '../src/utils/chuizhuChildGroups.js'

// 父：正配 1 王氏（2 子）、继配 53 李氏（1 子）、侧室 77 张氏（1 女）
const father = {
  id: 1, gender: 1,
  spouses: [
    { id: 1, type: '正配', rel: '配', sort_order: 1 },
    { id: 53, type: '继配', rel: '繼配', sort_order: 2 },
    { id: 77, type: '侧室', rel: '側室', sort_order: 3 },
  ],
  sons: [
    { id: 11, name: '甲', mother_spouse_id: 1 },
    { id: 12, name: '乙', mother_spouse_id: 1 },
    { id: 13, name: '丙', mother_spouse_id: 53 },
  ],
  daughters: [
    { id: 14, name: '丁', mother_spouse_id: 77 },
  ],
}

test('多配偶：每位配偶后面只跟她的子女（正配→继配→侧室）', () => {
  const r = bioChildGroups(father, { infer: false })
  assert.equal(r.grouped, true)
  assert.equal(r.groups.length, 3)
  assert.deepEqual(r.groups.map((g) => g.text), ['生子二　甲　乙', '生子一　丙', '生女一　丁'])
  assert.equal(r.direct.text, '')
})

test('无母信息：mother_default 开归正配，关则留父亲直连组', () => {
  const m = { ...father, sons: [...father.sons, { id: 15, name: '戊' }], daughters: [] }
  const off = bioChildGroups(m, { infer: false })
  assert.deepEqual(off.groups.map((g) => g.text), ['生子二　甲　乙', '生子一　丙', ''])
  assert.equal(off.direct.text, '生子一　戊')
  const on = bioChildGroups(m, { infer: true })
  assert.deepEqual(on.groups.map((g) => g.text), ['生子三　甲　乙　戊', '生子一　丙', ''])
  assert.equal(on.direct.text, '')
})

test('子女都有：生子二女一（子先女后、按已排好的长幼序）；无子女的配偶不出列', () => {
  assert.equal(cnChildText([{ name: '甲' }, { name: '乙' }], [{ name: '丁' }]), '生子二女一　甲　乙　丁')
  assert.equal(cnChildText([], [{ name: '丁' }]), '生女一　丁')
  assert.equal(cnChildText([{ name: '甲' }], []), '生子一　甲')
  assert.equal(cnChildText([], []), '')
})

test('单配偶/无配偶/女性成员沿用旧口径（老库逐字不变）', () => {
  const single = { ...father, spouses: [father.spouses[0]] }
  const a = bioChildGroups(single, { infer: false })
  assert.equal(a.grouped, false)
  assert.equal(a.legacyText, '生子三　甲　乙　丙') // 旧口径：配偶列之后一列列全部儿子，不列女
  assert.equal(a.legacyText, legacyChildText(single))

  const noSpouse = { ...father, spouses: [] }
  assert.deepEqual(bioChildGroups(noSpouse, { infer: true }), { grouped: false, legacyText: '生子三　甲　乙　丙' })

  const female = { ...father, gender: 2 }
  assert.equal(bioChildGroups(female, { infer: true }).grouped, false)
})

test('显式 mother_spouse_id 命中优先；指向不存在的配偶且 infer=开 → 仍按正配', () => {
  const m = {
    ...father,
    sons: [
      { id: 21, name: '子一', mother_spouse_id: 53 }, // 显式归继配
      { id: 22, name: '子二', mother_spouse_id: 999 }, // 无效 → 按 mother_default 归正配
    ],
    daughters: [],
  }
  const off = bioChildGroups(m, { infer: false })
  assert.deepEqual(off.groups.map((g) => g.text), ['', '生子一　子一', ''])
  assert.equal(off.direct.text, '生子一　子二')
  const on = bioChildGroups(m, { infer: true })
  assert.deepEqual(on.groups.map((g) => g.text), ['生子一　子二', '生子一　子一', ''])
  assert.equal(on.direct.text, '')
})
