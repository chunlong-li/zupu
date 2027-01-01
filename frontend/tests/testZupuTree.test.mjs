// 传代树建树/同步规划/同步防护单测（含入赘挂岳父不写生父、1800 人量化）
// 运行：node --test frontend/tests/testZupuTree.test.mjs
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import vm from 'node:vm'
import {
  buildTree, buildZupuTree, planTree, syncGuardKind, normalizeTreeForDirty
} from '../src/utils/testZupuTree.js'

const M = (o) => ({
  spouses: [], adoptions: [], record_type: '内纪', branch_id: 0,
  gender: 1, father_id: 0, mother_id: 0, generation: 1, rank: '',
  surname: '张', given_name: '', name: '', clan_type: '', ...o
})

// 岳父(1,10世) ─ 女儿/妻(2,11世) + 儿子(3,11世)；入赘女婿(4,库内5世,无父母)
// 挂岳父显示应为 11 世；其子(5,库内6世，母=妻)。
function family() {
  return [
    M({ id: 1, name: '张岳父', generation: 10, branch_id: 1 }),
    M({ id: 2, name: '张女儿', gender: 2, father_id: 1, generation: 11, rank: '1', branch_id: 1 }),
    M({ id: 3, name: '张儿子', father_id: 1, generation: 11, rank: '2', branch_id: 1 }),
    M({ id: 4, name: '李女婿', surname: '李', generation: 5, clan_type: '入赘', birth_gregorian: '1970' }),
    M({ id: 5, name: '张外孙', father_id: 4, mother_id: 2, generation: 6, rank: '1' })
  ]
}
const find = (nodes, id) => {
  for (const n of nodes || []) {
    if (n.id === id) return n
    const r = find(n.children, id)
    if (r) return r
  }
  return null
}

test('入赘挂岳父显示：女婿挂岳父名下队尾、标赘、妻子节点保留、配偶不被显示层补写', () => {
  const members = family()
  const roots = buildTree(members, '内纪', 'all', [])
  const fil = find(roots, 'm1')
  assert.ok(fil)
  assert.deepEqual(fil.children.map(c => c.id), ['m2', 'm3', 'm4'], '女婿排岳父子女队尾')
  const sil = find(roots, 'm4')
  assert.equal(sil.ruzhuiHang, true)
  assert.equal(sil.ruzhuiFatherId, 'm1')
  assert.equal(sil.ruzhuiWifeId, 'm2')
  assert.equal(sil.gen, 11, '显示世代=岳父+1')
  assert.deepEqual(sil.spouses, [], '库里无配偶记录时显示层不补配偶（防同步新增配偶）')
  assert.ok(find(roots, 'm2'), '妻子节点保留（可编辑树不能 mergeWife，否则同步误判删除）')
  assert.deepEqual(sil.children.map(c => c.id), ['m5'], '子女随女婿线')
  // 原成员对象不被装饰污染
  assert.equal(members[3].generation, 5)
  assert.equal(members[3]._ruzhui_father_id, undefined)
})

test('同步防护：planTree 不把岳父当生父——女婿世代/排行按库内规划，子嗣不顺移，新加子女按显示世代', () => {
  const members = family()
  const tree = buildZupuTree(members, [], '张氏族谱', '内纪', 'all', [])
  const sil = find(tree.children, 'm4')
  sil.children.push({ id: 'c_new', name: '张新子', spouses: [], children: [] })
  const existing = new Map(members.map(m => [m.id, m]))
  const { plan } = planTree(tree, existing, 1)
  assert.equal(plan.get('m4').gen, 5, '女婿世代保留库内 5，不写显示 11')
  assert.equal(plan.get('m4').rank, undefined, '女婿不写排行')
  assert.equal(plan.get('m5').gen, 6, '已有子嗣世代不被挂靠顺移')
  assert.equal(plan.get('c_new').gen, 12, '新加子女按显示世代 11+1')
  assert.equal(plan.get('m2').rank, undefined, '岳父真子女排行不受女婿插入影响')
  assert.equal(plan.get('m3').rank, undefined)
  assert.equal(syncGuardKind(sil, 1), 'ruzhui')
  assert.equal(syncGuardKind(sil, 3), null, '被拖到别人名下后不再按挂靠防护（真实换父）')
  assert.equal(syncGuardKind(sil, 0), null)
})

test('房支视图：岳父在房支内时女婿及后代一并显示；关开关则不挂', () => {
  const members = family()
  const roots = buildTree(members, '内纪', 1, [])
  const sil = find(roots, 'm4')
  assert.ok(sil && sil.ruzhuiHang, '女婿 branch_id=0 也应带入房支视图')
  assert.ok(find(roots, 'm5'), '女婿后代一并显示')
  const off = buildTree(members, '内纪', 'all', [], { ruzhuiHangOn: false })
  const silOff = find(off, 'm4')
  assert.equal(silOff.ruzhuiHang, undefined)
  assert.ok(off.some(r => r.id === 'm4'), '关开关时女婿独立成根（旧行为）')
})

test('上辈不在当前视图当根：带 hangGuard，同步规划保留世代/排行', () => {
  const members = [
    M({ id: 7, name: '张孤支', father_id: 999, generation: 3, rank: '2', branch_id: 1 }),
    M({ id: 8, name: '张子', father_id: 7, generation: 4, rank: '1', branch_id: 1 })
  ]
  const tree = buildZupuTree(members, [], '张氏', '内纪', 1, [])
  const n7 = find(tree.children, 'm7')
  assert.equal(n7.hangGuard, 'parent-not-in-view')
  assert.equal(syncGuardKind(n7, 0), 'guard')
  const { plan } = planTree(tree, new Map(members.map(m => [m.id, m])), 1)
  assert.equal(plan.get('m7').gen, 3)
  assert.equal(plan.get('m7').rank, undefined, '合成根下各根不规划排行')
  assert.equal(plan.get('m8').gen, 4)
})

test('数据成环不断页面：断边保留两人且可 JSON 序列化', () => {
  const members = [
    M({ id: 8, name: '张甲', father_id: 9, generation: 2 }),
    M({ id: 9, name: '张乙', father_id: 8, generation: 1 })
  ]
  const roots = buildTree(members, '内纪', 'all', [])
  assert.ok(find(roots, 'm8') && find(roots, 'm9'))
  assert.doesNotThrow(() => JSON.stringify(roots))
  const guarded = [find(roots, 'm8'), find(roots, 'm9')].filter(n => n.hangGuard === 'cycle')
  assert.equal(guarded.length, 1, '被断边者带防护标记，同步不清父')
})

test('dirty 归一化：展开/折叠与 iframe 默认值回写不算编辑，真改名才算', () => {
  const tree = buildZupuTree(family(), [], '张氏族谱', '内纪', 'all', [])
  const base = normalizeTreeForDirty(tree)
  const back = JSON.parse(JSON.stringify(tree))
  const sil = find(back.children, 'm4')
  sil.expanded = false
  sil.gender = ''; sil.heir = ''; sil.heirColor = ''; sil.zi = ''; sil.zhi = false
  back.children[0].expanded = false
  assert.equal(normalizeTreeForDirty(back), base)
  sil.name = '李改名'
  assert.notEqual(normalizeTreeForDirty(back), base)
})

test('iframe 脚本可编译且关键防护在位（适配基准/入赘禁拖/拖拽 Set 命中）', () => {
  const html = readFileSync(new URL('../public/zupu-test/index.html', import.meta.url), 'utf8')
  const scripts = [...html.matchAll(/<script>([\s\S]*?)<\/script>/g)].map(m => m[1])
  assert.ok(scripts.length >= 1)
  for (const code of scripts) new vm.Script(code) // 只编译不执行：语法错误在此暴露
  assert.match(html, /st\._baseW/, 'fit/导出用未缩放基准尺寸')
  assert.match(html, /READABLE_SCALE = 0\.5/, '大树聚焦顶部可读缩放')
  assert.match(html, /_dn\.ruzhuiHang\) return/, '入赘节点禁拖')
  assert.match(html, /drag\.idSet\.has\(nid\)/, '拖拽悬停 Set 命中（非子树递归）')
  assert.match(html, /dx \/ scale/, '拖动位移按缩放换算')
})

test('1800人：建树+同步规划线性量级，人数不丢', () => {
  const members = []
  for (let i = 1; i <= 1800; i++) {
    members.push(M({
      id: i, name: '张某' + i, father_id: i === 1 ? 0 : Math.floor(i / 2),
      generation: Math.floor(Math.log2(i)) + 1, rank: String((i % 2) + 1),
      spouses: i % 3 ? [{ name: '李氏', type: '正配' }] : []
    }))
  }
  const t0 = performance.now()
  const tree = buildZupuTree(members, [], '张氏族谱', '内纪', 'all', [])
  const { plan } = planTree(tree, new Map(members.map(m => [m.id, m])), 1)
  const ms = performance.now() - t0
  let count = 0
  ;(function w(n) { for (const c of n.children || []) { count++; w(c) } })(tree)
  console.log(`[传代树1800人] 建树+规划 ${ms.toFixed(1)}ms 节点=${count} JSON=${Math.round(JSON.stringify(tree).length / 1024)}KB`)
  assert.equal(count, 1800)
  assert.equal(plan.size, 1800)
  assert.ok(ms < 3000, `建树+规划应为线性量级，实际 ${ms.toFixed(1)}ms`)
})

test('字辈派语起始世代随树传递：13 世起欣字辈不按第 1 代对齐', () => {
  const gw = [{ words_array: JSON.stringify(['欣', '润', '洪']), start_generation: 13 }]
  const tree = buildZupuTree(family(), gw, '张氏族谱', '内纪', 'all', [])
  assert.deepEqual(tree.zibei, ['欣', '润', '洪'])
  assert.equal(tree.zibeiStart, 13)
  const tree1 = buildZupuTree(family(), [{ words_array: '["忠"]' }], '张氏', '内纪', 'all', [])
  assert.equal(tree1.zibeiStart, 1, '未填起始世代缺省 1')
  // 传代树页面取字辈必须带起始偏移（防回归到 zb[gen-1]）
  const html = readFileSync(new URL('../public/zupu-test/index.html', import.meta.url), 'utf8')
  assert.match(html, /gen: i \+ zbStart\(\)/)
  assert.doesNotMatch(html, /zb(?:List|Rows|X)?\[(?:g|gen|genInfo)\.gen - 1\]|zb(?:Rows|X)\[g - 1\]/)
})

test('字辈警告只认字辈字段：名字首字撞未来派语不误报，字段填错才报', () => {
  const members = [
    M({ id: 1, name: '张德海', generation: 14, generation_word: '' }),
    M({ id: 2, name: '张泰元', generation: 14, generation_word: '润' }),
    M({ id: 3, name: '张明辉', generation: 14, generation_word: '洪' })
  ]
  const gw = [{ words_array: JSON.stringify(['欣', '润', '洪']), start_generation: 13 }]
  const tree = buildZupuTree(members, gw, '张氏族谱', '内纪', 'all', [])
  assert.equal(find(tree.children, 'm1').gw, '', '字辈字段为空随节点传递')
  assert.equal(find(tree.children, 'm2').gw, '润')
  assert.equal(find(tree.children, 'm3').gw, '洪', '字段填错原样传递供页面提示')
  const html = readFileSync(new URL('../public/zupu-test/index.html', import.meta.url), 'utf8')
  assert.match(html, /const gw = String\(n\.gw \|\| ''\)\.trim\(\)/)
  assert.doesNotMatch(html, /else \{ e\.conflict = zm\.gen/)
  assert.match(html, /dbConflict/, '记录世代与世系不一致提示保留')
})
