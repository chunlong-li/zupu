// 同名房支合并前端单测（node --test frontend/tests/branchMerge.test.mjs）
// 口径：候选目标只含同名、非自己、非源下级；多个候选由用户在弹窗选择
// （不默认取第一个直接合并），选定后 dry-run 预览确认才执行。
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { sameNameTargets, branchPathLabel, mergeTargetLabel } from '../src/utils/branchMerge.js'

const branches = [
  { id: 1, name: '长房', subtitle: '廷玉公', parent_id: 0, path: '1', count: 2 },
  { id: 3, name: '宗谱房', parent_id: 0, path: '3', count: 0 },
  { id: 2, name: '长房', subtitle: '正房', parent_id: 3, path: '3.2', count: 5 },
  { id: 9, name: '三房', parent_id: 0, path: '9', count: 0 },
  { id: 8, name: '长房', subtitle: '选定目标', parent_id: 9, path: '9.8', count: 1 },
  { id: 4, name: '长长房', parent_id: 1, path: '1.4', count: 1 },
  { id: 7, name: '长房', parent_id: 4, path: '1.4.7', count: 0 },
  { id: 10, name: ' 长房 ', parent_id: 9, path: '9.10', count: 0 }
]

test('同名候选：排除自己、不同名与源下级，保留多个候选供选择', () => {
  const targets = sameNameTargets(branches, branches[0])
  assert.deepEqual(targets.map(b => b.id), [2, 8, 10])
})

test('路径标签靠上级链与名讳区分同名房支', () => {
  assert.equal(branchPathLabel(branches, branches[2]), '宗谱房 / 长房 · 正房')
  assert.equal(branchPathLabel(branches, branches[4]), '三房 / 长房 · 选定目标')
  assert.match(mergeTargetLabel(branches, branches[2]), /直属 5 人，#2/)
})

test('房支页：目标可选择 + dry-run 预览后才确认，不默认取第一个目标合并', () => {
  const vue = readFileSync(new URL('../src/views/BranchView.vue', import.meta.url), 'utf8')
  assert.match(vue, /v-model="mergeTargetId"/)
  assert.match(vue, /dry_run: true/)
  assert.match(vue, /dry_run: false/)
  assert.match(vue, /mergePreviewTargetId\.value === mergeTargetId\.value/)
  assert.doesNotMatch(vue, /const target = targets\[0\]/)
})

test('配偶列表/传记下拉过滤派生反向记录（同 id 不重复）', () => {
  const list = readFileSync(new URL('../src/views/SpouseList.vue', import.meta.url), 'utf8')
  const panel = readFileSync(new URL('../src/components/BiographyPanel.vue', import.meta.url), 'utf8')
  assert.match(list, /filter\(s => !s\.is_self_record\)/)
  assert.match(panel, /filter\(s => !s\.is_self_record\)/)
})
