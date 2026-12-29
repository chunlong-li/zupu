// 详情子女栏/亲属子女显示通则单测（node --test frontend/tests/childAdoptDisplay.test.mjs）
// 问题4：岳父子女块上门女婿标「女婿（入赘）」不是嗣子（长幼标签格式在子女排序批对齐）。
// 问题5：养/义/嗣子女标注类型并显示生父母名字（张姑嗣女小女为例）。
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import {
  childAdoptLabel, isRuzhuiChild, childSeniorityMap,
  childBirthParents, relationBirthParents
} from '../src/utils/childAdoptDisplay.js'

test('入赘女婿标女婿（入赘），不误标嗣子', () => {
  assert.equal(childAdoptLabel({ child_adopt_kind: '入赘', gender: 1 }), '女婿（入赘）')
  assert.equal(isRuzhuiChild({ child_adopt_kind: '入赘' }), true)
  assert.equal(isRuzhuiChild({ child_adopt_kind: '嗣父' }), false)
})

test('养/义/嗣/继子女类型标签按性别', () => {
  assert.equal(childAdoptLabel({ child_adopt_kind: '嗣母', gender: 2 }), '嗣女')
  assert.equal(childAdoptLabel({ child_adopt_kind: '嗣父', gender: 1 }), '嗣子')
  assert.equal(childAdoptLabel({ child_adopt_kind: '养父', gender: 2 }), '义女')
  assert.equal(childAdoptLabel({ child_adopt_kind: '义母', gender: 1 }), '义子')
  assert.equal(childAdoptLabel({ child_adopt_kind: '继父', gender: 1 }), '继子')
  assert.equal(childAdoptLabel({ child_adopt_kind: '出继', gender: 2 }), '出继')
  assert.equal(childAdoptLabel({ gender: 1 }), '')
})

test('长幼不计入赘女婿（排尾由后端，标签计数跳过）', () => {
  const kids = [
    { id: 1, gender: 1 }, { id: 2, gender: 2 }, { id: 3, gender: 1 },
    { id: 9, gender: 1, child_adopt_kind: '入赘' }
  ]
  assert.deepEqual(childSeniorityMap(kids), { 1: '长子', 2: '长女', 3: '次子' })
})

test('子女栏生父母名字：嗣女小女显示生父张兄、生母刘氏', () => {
  const names = { 2: '张兄', 3: '张姑' }
  const ch = {
    id: 4, gender: 2, child_adopt_kind: '嗣母',
    father_id: 2, mother_id: 0, mother_spouse_id: 50, mother_spouse_name: '刘氏'
  }
  const got = childBirthParents(ch, {
    selfId: 3, nameOf: id => names[id] || '',
    shownMother: { label: '嗣母', memberId: 3, name: '张姑' }
  })
  assert.deepEqual(got.map(x => `${x.label}${x.name}`), ['生父张兄', '生母刘氏'])
})

test('子女栏生父母不与本人/已显示母亲重复，谱外生父用文本', () => {
  const ch = {
    id: 11, gender: 2, child_adopt_kind: '养父',
    father_id: 0, birth_father_text: '王生父', mother_id: 7
  }
  const got = childBirthParents(ch, {
    selfId: 10, nameOf: id => (id === 7 ? '王生母' : ''),
    shownMother: { label: '生母', memberId: 7, name: '王生母' }
  })
  assert.deepEqual(got.map(x => `${x.label}${x.name}`), ['生父王生父'])
  // 生父本人页（出继）：只补生母
  const out = childBirthParents(
    { id: 4, child_adopt_kind: '出继', father_id: 2, mother_spouse_id: 50, mother_spouse_name: '刘氏' },
    { selfId: 2, nameOf: () => '张兄', shownMother: { label: '生母', spouseId: 50, name: '刘氏' } })
  assert.deepEqual(out, [])
  // 亲生/入赘不额外显示生父母
  assert.deepEqual(childBirthParents({ father_id: 2 }, { selfId: 1, nameOf: () => 'x' }), [])
  assert.deepEqual(childBirthParents(
    { child_adopt_kind: '入赘', father_id: 2 }, { selfId: 1, nameOf: () => 'x' }), [])
})

test('亲属子女条目生父母名字过滤本人', () => {
  const r = {
    relation: '嗣女', birth_father_id: 2, birth_father_name: '张兄',
    birth_mother_spouse_id: 50, birth_mother_name: '刘氏'
  }
  assert.deepEqual(
    relationBirthParents(r, 3).map(x => `${x.label}${x.name}`),
    ['生父张兄', '生母刘氏'])
  assert.deepEqual(
    relationBirthParents({ ...r, relation: '女儿（出继）' }, 2).map(x => `${x.label}${x.name}`),
    ['生母刘氏'])
})

test('MemberDetail 模板：女婿标签走 childAdoptLabel、亲属子女带生父母', () => {
  const vue = readFileSync(new URL('../src/views/MemberDetail.vue', import.meta.url), 'utf8')
  // 女婿（入赘）与养/义/嗣子女统一走 childAdoptLabel，不再硬编码嗣子分支
  assert.match(vue, /child_adopt_kind[^>]*>\{\{ childAdoptLabel\(ch\) \}\}/)
  assert.doesNotMatch(vue, /ch\.gender === 2 \? '嗣女' : '嗣子'/)
  assert.match(vue, /childBirthParentsFor\(ch\)/)
  assert.match(vue, /relationBirthText\(r\)/)
})
