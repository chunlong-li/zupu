// 可视化搜索候选单测（node --test frontend/tests/memberSearch.test.mjs）
// 同名消歧标签：姓名 · 父亲/生母/嗣父/岳父 · 第N世字辈 · 房支；匹配排序。
import { test } from 'node:test'
import assert from 'node:assert/strict'
import {
  searchMemberCandidates, directRelationLabel, generationLabel
} from '../src/utils/memberSearch.js'

const branches = [
  { id: 1, name: '张翰沟' },
  { id: 2, name: '铁山坡' }
]
// 两位同名「张建国」：父亲/世代/房支都不同，旧搜索取第一个必错
const members = [
  { id: 1, name: '张思忠', generation: 1, generation_word: '思', branch_id: 1 },
  { id: 10, name: '张大山', generation: 17, generation_word: '良', branch_id: 1 },
  { id: 11, name: '张建国', father_id: 10, generation: 18, generation_word: '敬', branch_id: 1, zi: '子强' },
  { id: 20, name: '张二河', generation: 16, generation_word: '庆', branch_id: 2 },
  { id: 21, name: '张建国', father_id: 20, generation: 17, generation_word: '良', branch_id: 2 }
]

test('同名消歧：两位张建国候选标签靠父亲/世代/房支区分', () => {
  const list = searchMemberCandidates(members, '张建国', { branches })
  assert.equal(list.length, 2)
  // 同档（姓名全等）按世代升序：17 世在前
  assert.deepEqual(list.map(c => c.id), [21, 11])
  assert.equal(list[0].label, '张建国 · 父亲 张二河 · 第17世良字辈 · 铁山坡')
  assert.equal(list[1].label, '张建国（字子强） · 父亲 张大山 · 第18世敬字辈 · 张翰沟')
  assert.equal(list[1].value, '张建国') // 填回输入框的是姓名
})

test('父亲被房支筛出候选池时，allMembers 仍能写出父亲名', () => {
  const pool = members.filter(m => m.branch_id === 1)
  const list = searchMemberCandidates(pool, '建国', { allMembers: members, branches })
  assert.equal(list.length, 1)
  assert.match(list[0].label, /父亲 张大山/)
})

test('无父依次退生母 / 嗣父（兼祧并列）/ 养父 / 岳父 / 始祖 / 未记', () => {
  const all = [
    ...members,
    { id: 30, name: '张小妹', mother_id: 31, generation: 18, branch_id: 1 },
    { id: 31, name: '张秀英', gender: 2, generation: 17, branch_id: 1 },
    { id: 32, name: '张承嗣', generation: 18, branch_id: 1, adoptions: [
      { kind: '嗣父', father_name: '张大山' }, { kind: '嗣父', father_name: '张二河' }] },
    { id: 33, name: '张养子', generation: 18, branch_id: 1, adoptions: [
      { kind: '养父', father_text: '李老汉' }] },
    // 入赘：无父无母无嗣父，妻（子女的生母）的父亲即岳父
    { id: 40, name: '王赘婿', gender: 1, clan_type: '入赘', generation: 18, branch_id: 1 },
    { id: 41, name: '张闺女', gender: 2, father_id: 10, generation: 18, branch_id: 1 },
    { id: 42, name: '张娃', father_id: 40, mother_id: 41, generation: 19, branch_id: 1 },
    { id: 50, name: '张孤儿', generation: 15, branch_id: 0 }
  ]
  const byName = n => searchMemberCandidates(all, n, { branches })[0]
  assert.equal(byName('张小妹').relation, '生母 张秀英')
  assert.equal(byName('张承嗣').relation, '嗣父 张大山、张二河')
  assert.equal(byName('张养子').relation, '养父 李老汉')
  assert.equal(byName('王赘婿').relation, '岳父 张大山')
  assert.equal(byName('张思忠').relation, '始祖')
  assert.equal(byName('张孤儿').relation, '未记父母')
  assert.equal(byName('张孤儿').branch, '未分房')
})

test('谱外生父、生母配偶名、嗣父按 id 查名', () => {
  const all = [
    { id: 1, name: '甲', birth_father_text: '谱外父', generation: 5 },
    { id: 2, name: '乙', mother_spouse_name: '刘氏', generation: 5 },
    { id: 3, name: '丙', generation: 5, adoptions: [{ kind: '嗣父', father_id: 9 }] },
    { id: 9, name: '嗣父九', generation: 4 }
  ]
  assert.equal(directRelationLabel(all[0], null, all), '生父 谱外父（谱外）')
  assert.equal(directRelationLabel(all[1], null, all), '生母 刘氏')
  assert.equal(directRelationLabel(all[2], null, all), '嗣父 嗣父九')
})

test('匹配排序：姓名全等 > 前缀 > 包含 > 字号全等 > 字号包含', () => {
  const pool = [
    { id: 1, name: '张子强人', generation: 10 },          // 姓名包含
    { id: 2, name: '李四', zi: '子强', generation: 9 },   // 字全等
    { id: 3, name: '子强', generation: 12 },              // 姓名全等
    { id: 4, name: '子强国', generation: 11 },            // 姓名前缀
    { id: 5, name: '王五', hao: '大子强居士', generation: 8 } // 号包含
  ]
  const list = searchMemberCandidates(pool, '子强')
  assert.deepEqual(list.map(c => c.id), [3, 4, 1, 2, 5])
})

test('空关键词/无匹配返回空；limit 截断但 Infinity 拿全量计数', () => {
  assert.deepEqual(searchMemberCandidates(members, '  '), [])
  assert.deepEqual(searchMemberCandidates(members, '不存在的人'), [])
  assert.equal(searchMemberCandidates(members, '张', { limit: 2 }).length, 2)
  assert.equal(searchMemberCandidates(members, '张', { limit: Infinity }).length, 5)
})

test('世代标签：字辈/无字辈/外纪/未记', () => {
  assert.equal(generationLabel({ generation: 18, generation_word: '敬' }), '第18世敬字辈')
  assert.equal(generationLabel({ generation: 18 }), '第18世')
  assert.equal(generationLabel({ generation: 0, record_type: '外纪' }), '外纪第1世')
  assert.equal(generationLabel({}), '世代未记')
})
