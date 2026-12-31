import { test } from 'node:test'
import assert from 'node:assert/strict'
import { oldestLiving } from '../src/utils/oldestLiving.js'

test('oldest living local: 只有农历卒年不算在世', () => {
  const r = oldestLiving([
    { id: 1, generation: 17, death_lunar: '农历卒', name: '祖甲' },
    { id: 2, generation: 18, generation_word: '敬', name: '父甲' },
    { id: 3, generation: 18, generation_word: '敬', surname: '某', given_name: '叔甲' },
    { id: 4, generation: 19, generation_word: '纯', name: '子甲' },
  ])
  assert.equal(r.generation, 18)
  assert.deepEqual(r.words, ['敬'])
  assert.deepEqual(r.members.map(m => m.name), ['父甲', '某叔甲'])
})

test('oldest living local: 空/全已故/世代无效返回空', () => {
  assert.deepEqual(oldestLiving([]), { generation: 0, words: [], members: [] })
  assert.deepEqual(oldestLiving(null), { generation: 0, words: [], members: [] })
  assert.equal(oldestLiving([{ id: 1, generation: 0 }, { id: 2, generation: 5, death_era: '已故' }]).generation, 0)
  // 卒年四列只有空白仍算在世
  assert.equal(oldestLiving([{ id: 3, generation: 5, death_era: ' ' }]).generation, 5)
})
