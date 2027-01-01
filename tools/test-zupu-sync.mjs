// 传代树同步逻辑的离线回归测试（node tools/test-zupu-sync.mjs）：把 TestZupuView.vue 的 <script setup> 抠出来跑在 Node 里，
// 用假 api 记录调用，验证「拖动改次序 / 拖动过继 / 添加父母」写回后端时字段是否正确。
import fs from 'node:fs'
import { rankNum, compareSiblings } from '../frontend/src/utils/rank.js'
import { adoptMarksOf, adoptRowsAll, adoptRowColor, adoptRowLabel, adoptDisplayRow, isJiantiao, adoptHangSlots, adoptHangTarget } from '../frontend/src/utils/adoptInfo.js'
import { daughterSpouseLabel } from '../frontend/src/utils/sonInLaw.js'
import {
  buildZupuTree, buildTree, memberToNode, planTree, syncGuardKind, normalizeTreeForDirty,
  memberIdOfNodeId, isCopyNodeId, yearOf, kindOfAdopt, isTreeManagedAdopt, adoptRelFromRows, MEMBER_NODE_RE
} from '../frontend/src/utils/testZupuTree.js'

// 直接从 TestZupuView.vue 的 <script setup> 里抠出脚本（不依赖 /tmp 中间文件）
const vueSrc = fs.readFileSync(new URL('../frontend/src/views/TestZupuView.vue', import.meta.url), 'utf8')
let script = /<script setup>([\s\S]*?)<\/script>/.exec(vueSrc)[1]
// 去掉 Vue/Element/项目内 import，换成桩
script = script
  .replace(/import \{ ref, computed, onMounted, onBeforeUnmount \} from 'vue'/, '')
  .replace(/import \{ ElMessage, ElMessageBox \} from 'element-plus'/, '')
  .replace(/import api from '\.\.\/api'/, '')
  .replace(/import \{ canEdit \} from '\.\.\/utils\/auth'/, '')
  .replace(/import \{ findUnassignedDescendants \} from '\.\.\/utils\/branchTree'/, '')
  .replace(/import \{ safeGeneration \} from '\.\.\/utils\/memberGeneration'/, '')
  .replace(/import \{ lineageParentId \} from '\.\.\/utils\/lineage'/, '')
  .replace(/import \{ rankNum, compareSiblings \} from '\.\.\/utils\/rank'/, '')
  .replace(/import \{[^}]*\} from '\.\.\/utils\/adoptInfo'/, '')
  .replace(/import \{ daughterSpouseLabel \} from '\.\.\/utils\/sonInLaw'/, '')
  .replace(/import \{[\s\S]*?\} from '\.\.\/utils\/testZupuTree'/, '')

// 记录 api 调用
const calls = []
const store = new Map()
let nextId = 1000
function resetApi() { calls.length = 0 }

const api = {
  get: async (url) => {
    // members/with-spouses → 由测试用 db 提供
    if (url === '/members/with-spouses') return { data: JSON.parse(JSON.stringify(globalThis.__db.members)) }
    if (url === '/generation-words') return { data: [] }
    if (url === '/settings/family-name') return { data: { family_name: '李氏' } }
    if (url === '/settings/family-surname') return { data: { family_surname: '李' } }
    if (url === '/branches') return { data: [] }
    throw new Error('unexpected GET ' + url)
  },
  put: async (url, body) => {
    calls.push({ method: 'PUT', url, body: JSON.parse(JSON.stringify(body)) })
    const m = /^\/members\/(\d+)$/.exec(url)
    if (m) {
      const mem = globalThis.__db.members.find(x => x.id === Number(m[1]))
      if (mem) Object.assign(mem, body)
      return { data: body }
    }
    const sp = /^\/spouses\/(\d+)$/.exec(url)
    if (sp) {
      const ow = globalThis.__db.members.find(x => (x.spouses || []).some(s => s.id === Number(sp[1])))
      if (ow) ow.spouses = ow.spouses.map(s => s.id === Number(sp[1]) ? { ...s, ...body } : s)
      return { data: body }
    }
    return { data: body }
  },
  post: async (url, body) => {
    calls.push({ method: 'POST', url, body: JSON.parse(JSON.stringify(body)) })
    if (url === '/members') {
      const id = nextId++
      const created = { id, ...body, name: (body.surname || '') + (body.given_name || ''), spouses: [], no_heir: 0 }
      globalThis.__db.members.push(created)
      return { data: created }
    }
    if (url === '/spouses') {
      const id = nextId++
      const ow = globalThis.__db.members.find(x => x.id === body.member_id)
      if (ow) { ow.spouses = ow.spouses || []; ow.spouses.push({ id, ...body, name: (body.surname || '') + (body.given_name || '') }) }
      return { data: { id } }
    }
    return { data: {} }
  },
  delete: async (url) => {
    calls.push({ method: 'DELETE', url })
    const m = /^\/members\/(\d+)$/.exec(url)
    if (m) globalThis.__db.members = globalThis.__db.members.filter(x => x.id !== Number(m[1]))
    const sp = /^\/spouses\/(\d+)$/.exec(url)
    if (sp) {
      for (const mem of globalThis.__db.members) {
        if (mem.spouses) mem.spouses = mem.spouses.filter(s => s.id !== Number(sp[1]))
      }
    }
    return { data: {} }
  }
}

const ref = (v) => ({ value: v })
const computed = (fn) => ({ get value() { return fn() } })
const onMounted = () => {}
const onBeforeUnmount = () => {}
const ElMessage = { success: () => {}, error: () => {}, warning: () => {}, info: () => {} }
const ElMessageBox = { confirm: async () => {} }
const canEdit = () => true
const findUnassignedDescendants = () => []
// 与 frontend/src/utils/memberGeneration.js / lineage.js 同口径的最小桩
const safeGeneration = (value, recordType, fallback = 1) => {
  const floor = String(recordType || '').trim() === '外纪' ? 0 : 1
  const n = Number(value)
  if (Number.isFinite(n)) return Math.max(floor, Math.trunc(n))
  const f = Number(fallback)
  if (Number.isFinite(f)) return Math.max(floor, Math.trunc(f))
  return floor
}
const lineageParentId = (m) => {
  if (!m) return 0
  const f = Number(m.father_id) || 0
  if (f) return f
  return Number(m.mother_id) || 0
}
const localStorage = {
  _d: {},
  getItem(k) { return this._d[k] ?? null },
  setItem(k, v) { this._d[k] = String(v) }
}

const tail = `
return { doSync, planTree, buildTree, memberToNode, rankNum, byRankThenId: compareSiblings, syncToSystem, syncSpouses, updateMember, createMember,
         buildAdoptions, adoptionsChanged, adoptKeysOf, adoptRelFromRows,
         cachedMembers, viewMode, branchFilter, extraShowIds, familySurname, syncDeleted, dirty,
         setCachedMembers: (m) => { cachedMembers = m }, setFamilySurname: (s) => { familySurname = s } }
`

const runner = new Function(
  'api', 'ref', 'computed', 'onMounted', 'onBeforeUnmount', 'ElMessage', 'ElMessageBox', 'canEdit',
  'findUnassignedDescendants', 'localStorage', 'safeGeneration', 'lineageParentId', 'rankNum', 'compareSiblings',
  'adoptMarksOf', 'adoptRowsAll', 'adoptRowColor', 'adoptRowLabel', 'adoptDisplayRow', 'isJiantiao', 'adoptHangSlots', 'adoptHangTarget', 'daughterSpouseLabel',
  'buildZupuTree', 'buildTree', 'memberToNode', 'planTree', 'syncGuardKind', 'normalizeTreeForDirty',
  'memberIdOfNodeId', 'isCopyNodeId', 'yearOf', 'kindOfAdopt', 'isTreeManagedAdopt', 'adoptRelFromRows', 'MEMBER_NODE_RE',
  script + tail
)

const ctx = runner(api, ref, computed, onMounted, onBeforeUnmount, ElMessage, ElMessageBox, canEdit, findUnassignedDescendants, localStorage, safeGeneration, lineageParentId, rankNum, compareSiblings, adoptMarksOf, adoptRowsAll, adoptRowColor, adoptRowLabel, adoptDisplayRow, isJiantiao, adoptHangSlots, adoptHangTarget, daughterSpouseLabel, buildZupuTree, buildTree, memberToNode, planTree, syncGuardKind, normalizeTreeForDirty, memberIdOfNodeId, isCopyNodeId, yearOf, kindOfAdopt, isTreeManagedAdopt, adoptRelFromRows, MEMBER_NODE_RE)

// ────────────────────────────────────────────────────────────
function mkMember(o) {
  return { surname: '李', given_name: '甲', name: '李甲', gender: 1, generation: 1, father_id: 0, rank: '', record_type: '内纪', spouses: [], no_heir: 0, ...o }
}

function assert(cond, msg) {
  if (!cond) { console.error('❌ ' + msg); process.exitCode = 1 }
  else console.log('✅ ' + msg)
}

function runDoSync(tree) {
  ctx.viewMode.value = '内纪'
  ctx.branchFilter.value = 'all'
  ctx.extraShowIds.value = []
  ctx.familySurname = '李'
  localStorage._d.zupu_data_v4 = JSON.stringify(tree)
  ctx.syncDeleted.value = []
  // familySurname 是模块内 let，需通过 memberToNode 的 splitName 使用；把它设上
  return ctx.doSync()
}

// ── 场景 1：拖动改同辈次序（老二排到老大前面） → 应写 rank=1/2
async function scenarioReorder() {
  resetApi()
  globalThis.__db = { members: [
    mkMember({ id: 1, name: '李甲', surname: '李', given_name: '甲', generation: 1, father_id: 0 }),
    mkMember({ id: 2, name: '李乙', surname: '李', given_name: '乙', generation: 1, father_id: 0 }),
    mkMember({ id: 3, name: '李丙', surname: '李', given_name: '丙', generation: 1, father_id: 0 }),
  ] }
  ctx.setCachedMembers(globalThis.__db.members)
  ctx.setFamilySurname('李')
  // 树里顺序 = 甲、丙、乙（用户把乙拖到最后）
  const tree = { id: 'root', name: '李氏', children: [
    { id: 'm1', name: '李甲', spouses: [], birth: '', death: '', note: '', zi: '', hao: '', expanded: true, children: [] },
    { id: 'm3', name: '李丙', spouses: [], birth: '', death: '', note: '', zi: '', hao: '', expanded: true, children: [] },
    { id: 'm2', name: '李乙', spouses: [], birth: '', death: '', note: '', zi: '', hao: '', expanded: true, children: [] },
  ] }
  await runDoSync(tree)
  const ranks = Object.fromEntries(calls.filter(c => c.method === 'PUT' && /^\/members\//.test(c.url)).map(c => [c.url, c.body.rank]))
  // PR #14 口径：合成根下的各根不是真同辈，不规划排行（各支根不互相写 rank）
  assert(Object.keys(ranks).length === 0, '合成根下各根不写排行（PR14 口径，PUT=' + JSON.stringify(ranks) + '）')

  // 再次同步（已一致）→ 不应再写任何 PUT
  resetApi()
  const ranksAfter = globalThis.__db.members.map(m => ({ id: m.id, rank: m.rank }))
  const tree2 = { id: 'root', name: '李氏', children: [
    { id: 'm1', name: '李甲', spouses: [], expanded: true, children: [] },
    { id: 'm3', name: '李丙', spouses: [], expanded: true, children: [] },
    { id: 'm2', name: '李乙', spouses: [], expanded: true, children: [] },
  ] }
  await runDoSync(tree2)
  assert(calls.length === 0, '次序已一致时二次同步不重复写排行（调用数 ' + calls.length + '）')
}

// ── 场景 1b：中文排行优先于 id（行一/行二/行三），同步不因 id 顺序不同而乱写 rank ──
async function scenarioChineseRank() {
  resetApi()
  // 故意按 行三(id=1)、行一(id=2)、行二(id=3) 的 id 顺序建库
  globalThis.__db = { members: [
    mkMember({ id: 1, name: '李丙', surname: '李', given_name: '丙', generation: 1, father_id: 0, rank: '行三', birth_gregorian: '1930-01-01' }),
    mkMember({ id: 2, name: '李甲', surname: '李', given_name: '甲', generation: 1, father_id: 0, rank: '行一', birth_gregorian: '1920-01-01' }),
    mkMember({ id: 3, name: '李乙', surname: '李', given_name: '乙', generation: 1, father_id: 0, rank: '行二', birth_gregorian: '1925-01-01' }),
  ] }
  ctx.setCachedMembers(globalThis.__db.members)
  ctx.setFamilySurname('李')
  assert(ctx.byRankThenId({ id: 1, rank: '行二' }, { id: 2, rank: '行一' }) > 0, '中文排行比较：行一 在 行二 之前（与 id 无关）')
  assert(ctx.memberToNode({ id: 2, name: '李甲', rank: '行一', generation: 1 }).rank === '行一', 'memberToNode 带出库内排行（供传代树判断长幼）')
  assert(ctx.buildTree(globalThis.__db.members, '内纪', 'all', []).map(n => n.name).join(',') === '李甲,李乙,李丙', 'buildTree：行一、行二、行三 依次排前（与 id 顺序无关）')
  // 树顺序 = 行一、行二、行三（与库内排行一致，虽然 id 顺序不同）→ 同步不应改排行
  const tree = { id: 'root', name: '李氏', children: [
    { id: 'm2', name: '李甲', rank: '行一', birth: '1920', spouses: [], expanded: true, children: [] },
    { id: 'm3', name: '李乙', rank: '行二', birth: '1925', spouses: [], expanded: true, children: [] },
    { id: 'm1', name: '李丙', rank: '行三', birth: '1930', spouses: [], expanded: true, children: [] },
  ] }
  await runDoSync(tree)
  assert(calls.length === 0, '树顺序与中文排行一致时同步不重复写排行（调用数 ' + calls.length + '）')
  // 模拟拖动：把行二拖到最前 → 排行按新次序写 1/2/3，并回写树节点
  resetApi()
  const tree2 = { id: 'root', name: '李氏', children: [
    { id: 'm3', name: '李乙', rank: '1', birth: '1925', spouses: [], expanded: true, children: [] },
    { id: 'm2', name: '李甲', rank: '2', birth: '1920', spouses: [], expanded: true, children: [] },
    { id: 'm1', name: '李丙', rank: '3', birth: '1930', spouses: [], expanded: true, children: [] },
  ] }
  localStorage._d.zupu_data_v4 = JSON.stringify(tree2)
  await ctx.doSync()
  const ranks = Object.fromEntries(calls.filter(c => c.method === 'PUT' && /^\/members\//.test(c.url)).map(c => [c.url, c.body.rank]))
  // 合成根下各根不排排行：根级拖动不再写 rank（真同辈排行由 detail 页拖动/真实父子支负责）
  assert(Object.keys(ranks).length === 0, '合成根下根级拖动不写排行（PR14 口径，实际 ' + JSON.stringify(ranks) + '）')
  const saved = JSON.parse(localStorage._d.zupu_data_v4)
  assert(saved.children.find(c => c.id === 'm3').rank === '1' && saved.children.find(c => c.id === 'm2').rank === '2', '同步后树节点 rank 保持传入值（不被出生年重排覆盖）')
}

// ── 场景 2：拖动过继（把丙挂到甲名下）→ father_id + 世代 +1
async function scenarioReparent() {
  resetApi()
  globalThis.__db = { members: [
    mkMember({ id: 1, name: '李甲', surname: '李', given_name: '甲', generation: 1, father_id: 0 }),
    mkMember({ id: 2, name: '李乙', surname: '李', given_name: '乙', generation: 1, father_id: 0 }),
    mkMember({ id: 3, name: '李丙', surname: '李', given_name: '丙', generation: 1, father_id: 0 }),
    mkMember({ id: 4, name: '李丁', surname: '李', given_name: '丁', generation: 2, father_id: 3 }),
  ] }
  ctx.setCachedMembers(globalThis.__db.members)
  const tree = { id: 'root', name: '李氏', children: [
    { id: 'm1', name: '李甲', spouses: [], expanded: true, children: [
      { id: 'm3', name: '李丙', spouses: [], expanded: true, children: [
        { id: 'm4', name: '李丁', spouses: [], expanded: true, children: [] }
      ] }
    ] },
    { id: 'm2', name: '李乙', spouses: [], expanded: true, children: [] },
  ] }
  await runDoSync(tree)
  const put3 = calls.find(c => c.method === 'PUT' && c.url === '/members/3')
  const put4 = calls.find(c => c.method === 'PUT' && c.url === '/members/4')
  assert(put3 && put3.body.father_id === 1, '过继：丙的 father_id=1')
  assert(put3 && put3.body.generation === 2, '过继：丙的世代 1→2 (got ' + (put3 && put3.body.generation) + ')')
  assert(put4 && put4.body.generation === 3, '过继：其后代丁的世代 2→3 (got ' + (put4 && put4.body.generation) + ')')
}

// ── 场景 3：添加父母（给第 1 世的丙新建父亲节点）→ 新建父 gen=1，丙及后代整体后移 +1
async function scenarioAddParents() {
  resetApi()
  globalThis.__db = { members: [
    mkMember({ id: 1, name: '李甲', surname: '李', given_name: '甲', generation: 1, father_id: 0 }),
    mkMember({ id: 3, name: '李丙', surname: '李', given_name: '丙', generation: 1, father_id: 0 }),
    mkMember({ id: 4, name: '李丁', surname: '李', given_name: '丁', generation: 2, father_id: 3 }),
  ] }
  ctx.setCachedMembers(globalThis.__db.members)
  const tree = { id: 'root', name: '李氏', children: [
    { id: 'm1', name: '李甲', spouses: [], expanded: true, children: [] },
    // 新增的父节点（无 m<id>）：父=李父，配偶=王母，子=丙（已有成员）
    { id: 'p_1', name: '李父', spouses: ['王母'], expanded: true, children: [
      { id: 'm3', name: '李丙', spouses: [], expanded: true, children: [
        { id: 'm4', name: '李丁', spouses: [], expanded: true, children: [] }
      ] }
    ] },
  ] }
  await runDoSync(tree)
  const post = calls.find(c => c.method === 'POST' && c.url === '/members')
  assert(!!post, '添加父母：新建了父亲成员')
  assert(post && post.body.generation === 1, '添加父母：新父亲世代=1 (got ' + (post && post.body.generation) + ')')
  assert(post && post.body.father_id === 0, '添加父母：新父亲 father_id=0')
  const newId = globalThis.__db.members.find(m => m.name === '李父')?.id
  const put3 = calls.find(c => c.method === 'PUT' && c.url === '/members/3')
  assert(put3 && put3.body.father_id === newId, '添加父母：丙的 father_id 指向新父亲 ' + newId)
  assert(put3 && put3.body.generation === 2, '添加父母：丙的世代 1→2（整支后移） (got ' + (put3 && put3.body.generation) + ')')
  const put4 = calls.find(c => c.method === 'PUT' && c.url === '/members/4')
  assert(put4 && put4.body.generation === 3, '添加父母：后代丁的世代 2→3 (got ' + (put4 && put4.body.generation) + ')')
  const sp = calls.find(c => c.method === 'POST' && c.url === '/spouses')
  assert(!!sp && sp.body.member_id === newId && sp.body.given_name === '母', '添加父母：母亲作为父亲配偶保存')
  const putKids = calls.filter(c => c.method === 'PUT' && c.url === '/members/3' && c.body.mother_spouse_id)
  assert(putKids.length > 0, '添加父母：丙的 mother_spouse_id 回填为父亲的配偶 id')
}

// ── 场景 4：性别回写（女=2，男=1，历史 0 不误改）
async function scenarioGender() {
  resetApi()
  globalThis.__db = { members: [
    mkMember({ id: 1, name: '李甲', surname: '李', given_name: '甲', gender: 1, generation: 1 }),
    mkMember({ id: 2, name: '李乙', surname: '李', given_name: '乙', gender: 2, generation: 1 }),
  ] }
  ctx.setCachedMembers(globalThis.__db.members)
  const tree = { id: 'root', children: [
    // 甲改成女
    { id: 'm1', name: '李甲', gender: 'f', spouses: [], expanded: true, children: [] },
    // 乙不变（女）
    { id: 'm2', name: '李乙', gender: 'f', spouses: [], expanded: true, children: [] },
  ] }
  await runDoSync(tree)
  const put1 = calls.find(c => c.method === 'PUT' && c.url === '/members/1')
  const put2 = calls.find(c => c.method === 'PUT' && c.url === '/members/2')
  assert(put1 && put1.body.gender === 2, "性别：改为女写 2 (got " + (put1 && put1.body.gender) + ')')
  assert(!put2, '性别：女成员未改动就不应被写（避免无谓 PUT）')

  // 历史脏数据 gender=0：只改名字时不应被改成男
  resetApi()
  globalThis.__db = { members: [
    mkMember({ id: 9, name: '李旧', surname: '李', given_name: '旧', gender: 0, generation: 3, father_id: 1 }),
    mkMember({ id: 1, name: '李甲', surname: '李', given_name: '甲', gender: 1, generation: 2 }),
  ] }
  ctx.setCachedMembers(globalThis.__db.members)
  const tree2 = { id: 'root', children: [
    { id: 'm1', name: '李甲', spouses: [], expanded: true, children: [
      { id: 'm9', name: '李旧名', spouses: [], expanded: true, children: [] }
    ] },
  ] }
  await runDoSync(tree2)
  const put9 = calls.find(c => c.method === 'PUT' && c.url === '/members/9')
  assert(put9 && put9.body.gender === 0, '性别：历史 gender=0 不会被静默改成男 (got ' + (put9 && put9.body.gender) + ')')
  assert(put9 && put9.body.given_name === '旧名', '性别：同一次改动里名字正常更新')
}

// ── 场景 5：配偶改名/删除同步
async function scenarioSpouses() {
  resetApi()
  globalThis.__db = { members: [
    mkMember({ id: 1, name: '李甲', surname: '李', given_name: '甲', generation: 1, spouses: [
      { id: 11, member_id: 1, surname: '王', given_name: '一', name: '王一', type: '正配' },
      { id: 12, member_id: 1, surname: '赵', given_name: '二', name: '赵二', type: '继配' },
    ] }),
  ] }
  ctx.setCachedMembers(globalThis.__db.members)
  const tree = { id: 'root', children: [
    { id: 'm1', name: '李甲', spouses: ['王一改'], spRoles: { 0: '正配' }, expanded: true, children: [] },
  ] }
  await runDoSync(tree)
  const putSp = calls.find(c => c.method === 'PUT' && c.url === '/spouses/11')
  const delSp = calls.find(c => c.method === 'DELETE' && c.url === '/spouses/12')
  assert(putSp && putSp.body.given_name === '一改', '配偶：改名同步（PUT /spouses/11）')
  assert(!!delSp, '配偶：树里删掉的配偶同步删除（DELETE /spouses/12）')
}

// ── 场景 6：无嗣（止）标记同步到 flags 接口
async function scenarioNoHeir() {
  resetApi()
  globalThis.__db = { members: [
    mkMember({ id: 1, name: '李甲', surname: '李', given_name: '甲', generation: 1, no_heir: 0 }),
  ] }
  ctx.setCachedMembers(globalThis.__db.members)
  const tree = { id: 'root', children: [
    { id: 'm1', name: '李甲', spouses: [], zhi: true, expanded: true, children: [] },
  ] }
  await runDoSync(tree)
  const flag = calls.find(c => c.method === 'PUT' && /\/flags$/.test(c.url))
  assert(flag && flag.url === '/members/1/flags' && flag.body.no_heir === 1, '无嗣：zhi=true → PUT /members/1/flags {no_heir:1}')
}

// ── 场景 7：传代树读入时性别/世代/排行映射
function scenarioRead() {
  const f = ctx.memberToNode({ id: 1, name: '李女', gender: 2, generation: 4, rank: '行二', no_heir: 1, biographies: '' })
  assert(f.gender === 'f' && f.zhi === true, '读入：gender=2 → 节点 gender=f；no_heir=1 → zhi=true')
  assert(f.gen === 4, '读入：节点带库内世代 gen=4（传代树显示起点）')
  const m = ctx.memberToNode({ id: 2, name: '李男', gender: 1, generation: 4, rank: '行一' })
  assert(!m.gender, '读入：gender=1 → 不标女')
  const ext = ctx.memberToNode({ id: 3, name: '李外', gender: 1, generation: 0 })
  assert(ext.gen === 0, '读入：外纪 0 世保留 gen=0（显式 0 合法）')
  const blank = ctx.memberToNode({ id: 4, name: '李空', gender: 1, generation: null })
  assert(!('gen' in blank), '读入：库内世代为空时不写 gen（避免 Number(null)=0 被当成 0 世）')
  assert(ctx.rankNum('行二') === 2 && ctx.rankNum('长子') === 1 && ctx.rankNum('3') === 3 && ctx.rankNum('') === null, '排行解析：行二/长子/3/空')
  assert(ctx.byRankThenId({ id: 5, rank: '行二' }, { id: 2, rank: '行一' }) > 0, '兄弟排序：行一 在 行二 之前')
}

// ── 场景 8：名字含字辈字但与世系不符 → 同步回写仍按世系/库内世代，字辈/显示 gen 绝不入库
async function scenarioZibeiNoWriteback() {
  resetApi()
  globalThis.__db = { members: [
    mkMember({ id: 1, name: '李大山', surname: '李', given_name: '大山', generation: 1, father_id: 0 }),
    mkMember({ id: 2, name: '李见山', surname: '李', given_name: '见山', generation: 2, father_id: 1 }),
  ] }
  ctx.setCachedMembers(globalThis.__db.members)
  const n1 = ctx.memberToNode(globalThis.__db.members[0])
  const n2 = ctx.memberToNode(globalThis.__db.members[1])
  n2.note = '改备注触发同步'
  n2.gen = 99   // 故意把「显示世代」改坏：同步时也不能用它覆盖库
  n1.children = [n2]
  const tree = { id: 'root', name: '李氏', zibei: ['高', '瞻', '祁', '见', '祐'], children: [n1] }
  await runDoSync(tree)
  const put2 = calls.find(c => c.method === 'PUT' && c.url === '/members/2')
  assert(!!put2, '字辈场景：子节点备注改动触发 PUT')
  assert(put2 && put2.body.generation === 2, '字辈场景：名字含「见」（字辈第 4 字）但世代仍按世系=2（不是 4）(got ' + (put2 && put2.body.generation) + ')')
  assert(put2 && !('gen' in put2.body), '字辈场景：显示字段 gen 不会写回后端')
  const put1 = calls.find(c => c.method === 'PUT' && c.url === '/members/1')
  assert(!put1, '字辈场景：父节点无改动不应被写')
}

// ── 场景 9：拖拽（改父）名字含字辈字 → 世代按新父+1，字辈表不参与同步
async function scenarioZibeiDrag() {
  resetApi()
  globalThis.__db = { members: [
    mkMember({ id: 1, name: '李大山', surname: '李', given_name: '大山', generation: 1, father_id: 0 }),
    mkMember({ id: 2, name: '李二山', surname: '李', given_name: '二山', generation: 2, father_id: 1 }),
    mkMember({ id: 3, name: '李见山', surname: '李', given_name: '见山', generation: 2, father_id: 0 }),
  ] }
  ctx.setCachedMembers(globalThis.__db.members)
  const n1 = ctx.memberToNode(globalThis.__db.members[0])
  const n2 = ctx.memberToNode(globalThis.__db.members[1])
  const n3 = ctx.memberToNode(globalThis.__db.members[2])
  n2.children = [n3]   // 拖拽：把见山过继到二山名下
  n1.children = [n2]
  const tree = { id: 'root', name: '李氏', zibei: ['高', '瞻', '祁', '见', '祐'], children: [n1] }
  await runDoSync(tree)
  const put3 = calls.find(c => c.method === 'PUT' && c.url === '/members/3')
  assert(put3 && put3.body.father_id === 2, '拖拽字辈名：见山 father_id 改到二山 = 2')
  assert(put3 && put3.body.generation === 3, '拖拽字辈名：世代按新父+1 = 3（不是字辈第 4）(got ' + (put3 && put3.body.generation) + ')')
}

// ── 场景 10：读入过继关系 → 传代树节点 adoptRel（只含本谱嗣父/嗣祖）+ heir 口径
function scenarioAdoptRead() {
  const m = mkMember({ id: 9, name: '李出', surname: '李', given_name: '出', father_id: 1, generation: 2, adoptions: [
    { id: 11, member_id: 9, father_id: 2, father_name: '李嗣父', kind: '嗣父', note: 'n1' },
    { id: 12, member_id: 9, father_id: 3, father_name: '李养父', kind: '养父', note: 'n2' },
    { id: 13, member_id: 9, father_id: 0, father_text: '谱外王', kind: '养父', note: 'n3' },
    { id: 14, member_id: 9, father_id: 4, father_name: '李嗣祖', kind: '嗣祖', note: 'n4' }
  ] })
  const n = ctx.memberToNode(m)
  assert(n.adoptRel.length === 2, '读入：adoptRel 只放本谱嗣父/嗣祖（2 行，养父/谱外不进树）(got ' + JSON.stringify(n.adoptRel) + ')')
  assert(n.adoptRel[0].id === 11 && n.adoptRel[0].to === 'm2' && n.adoptRel[0].kind === '嗣父', '读入：嗣父行带 member_adoptions.id 与承嗣人节点 id')
  assert(n.adoptRel[1].id === 14 && n.adoptRel[1].to === 'm4' && n.adoptRel[1].kind === '嗣祖', '读入：嗣祖行带 id 与 kind=嗣祖')
  assert(n.heir === 'out' && n.hasYang === true, '读入：生父≠嗣父 → heir=out；有养父标记 hasYang (heir=' + n.heir + ', hasYang=' + n.hasYang + ')')
  const z = ctx.memberToNode(mkMember({ id: 10, name: '李孙', surname: '李', given_name: '孙', father_id: 1, generation: 3, adoptions: [
    { id: 15, member_id: 10, father_id: 4, father_name: '李嗣祖', kind: '嗣祖' }
  ] }))
  assert(z.heir === 'zu', '读入：只有嗣祖 → heir=zu（传代树「嗣孙」）(got ' + z.heir + ')')
  assert(ctx.memberToNode(mkMember({ id: 11, adoptions: [{ id: 16, member_id: 11, father_id: 5, father_name: '李嗣父', kind: '嗣父' }, { id: 17, member_id: 11, father_id: 6, father_name: '李嗣父2', kind: '嗣父' }] })).heir === 'jian', '读入：两条嗣父 → heir=jian（兼祧）')
}

function adoptPutOf(id) {
  return calls.filter(c => c.method === 'PUT' && c.url === '/members/' + id && c.body && Array.isArray(c.body.adoptions))
}

// ── 场景 11：传代树新增嗣父 → PUT adoptions 保留养父/谱外行、写 father_id + kind
async function scenarioAdoptAdd() {
  resetApi()
  globalThis.__db = { members: [
    mkMember({ id: 1, name: '李出', surname: '李', given_name: '出', father_id: 0, generation: 1, adoptions: [
      { id: 7, member_id: 1, father_id: 3, father_name: '李养父', kind: '养父', note: '养父备注' }
    ] }),
    mkMember({ id: 2, name: '李承', surname: '李', given_name: '承', generation: 1 }),
  ] }
  ctx.setCachedMembers(globalThis.__db.members)
  const n = ctx.memberToNode(globalThis.__db.members[0])
  n.adoptRel = [{ id: 0, to: 'm2', kind: '嗣父', name: '李承' }]
  await runDoSync({ id: 'root', name: '李氏', children: [n] })
  const puts = adoptPutOf(1)
  assert(puts.length === 1, '新增嗣父：只写一次 PUT /members/1（带 adoptions）(got ' + puts.length + ')')
  const ads = puts[0].body.adoptions || []
  assert(ads.some(a => Number(a.father_id) === 2 && a.kind === '嗣父'), '新增嗣父：adoptions 含 {father_id:2, kind:嗣父}')
  const yang = ads.find(a => a.kind === '养父')
  assert(yang && yang.id === 7 && yang.note === '养父备注', '新增嗣父：原养父行原样保留（id/备注不丢）')
  assert(ads.length === 2, '新增嗣父：共 2 条（养父 + 新嗣父）(got ' + ads.length + ')')
}

// ── 场景 12：改承嗣人（带 id）→ 复用原 member_adoptions.id，不换色
async function scenarioAdoptRetarget() {
  resetApi()
  globalThis.__db = { members: [
    mkMember({ id: 1, name: '李出', surname: '李', given_name: '出', father_id: 0, generation: 1, adoptions: [
      { id: 11, member_id: 1, father_id: 2, father_name: '李甲', kind: '嗣父', note: 'x' },
      { id: 12, member_id: 1, father_id: 3, father_name: '李乙', kind: '嗣父', note: 'y' },
    ] }),
    mkMember({ id: 2, name: '李甲', surname: '李', given_name: '甲', generation: 1 }),
    mkMember({ id: 3, name: '李乙', surname: '李', given_name: '乙', generation: 1 }),
    mkMember({ id: 4, name: '李丙', surname: '李', given_name: '丙', generation: 1 }),
  ] }
  ctx.setCachedMembers(globalThis.__db.members)
  const n = ctx.memberToNode(globalThis.__db.members[0])
  // 把第 2 条（id=12, ŉ乙）改成 李丙（father_id=4），保留旧 id
  n.adoptRel = n.adoptRel.map(r => r.id === 12 ? { ...r, to: 'm4', name: '李丙' } : r)
  await runDoSync({ id: 'root', name: '李氏', children: [n] })
  const puts = adoptPutOf(1)
  assert(puts.length === 1, '改承嗣人：写一次 PUT /members/1')
  const ads = puts[0].body.adoptions || []
  const a11 = ads.find(a => a.id === 11), a12 = ads.find(a => a.id === 12)
  assert(a11 && Number(a11.father_id) === 2, '改承嗣人：未改那条保留 id=11 与 father_id=2')
  assert(a12 && Number(a12.father_id) === 4 && a12.kind === '嗣父', '改承嗣人：改动那条复用 id=12，father_id 改为 4')
  assert(a12.note === '' || a12.note === undefined, '改承嗣人：换对象后旧关系的备注不带过去 (got ' + JSON.stringify(a12.note) + ')')
  assert(ads.length === 2, '改承嗣人：仍为 2 条，无多余插入/删除')
}

// ── 场景 13：兼祧两条嗣父一次保存；取消过继只删本谱嗣父/嗣祖、保留养父
async function scenarioAdoptJiantiaoCancel() {
  resetApi()
  globalThis.__db = { members: [
    mkMember({ id: 1, name: '李兼', surname: '李', given_name: '兼', father_id: 0, generation: 1 }),
    mkMember({ id: 2, name: '李长房', surname: '李', given_name: '长房', generation: 1 }),
    mkMember({ id: 3, name: '李二房', surname: '李', given_name: '二房', generation: 1 }),
  ] }
  ctx.setCachedMembers(globalThis.__db.members)
  const n = ctx.memberToNode(globalThis.__db.members[0])
  n.adoptRel = [
    { id: 0, to: 'm2', kind: '嗣父', name: '李长房' },
    { id: 0, to: 'm3', kind: '嗣父', name: '李二房' },
  ]
  await runDoSync({ id: 'root', name: '李氏', children: [n] })
  let puts = adoptPutOf(1)
  assert(puts.length === 1, '兼祧：写一次 PUT /members/1')
  let ads = puts[0].body.adoptions || []
  assert(ads.length === 2 && ads.every(a => a.kind === '嗣父'), '兼祧：两条嗣父都写入 (got ' + JSON.stringify(ads.map(a => a.father_id)) + ')')
  assert(ads.map(a => Number(a.father_id)).sort().join(',') === '2,3', '兼祧：father_id = 2,3')

  // 取消过继：库里已有两条嗣父 + 一条养父，树里 adoptRel=[] → 只删嗣父，养父保留
  resetApi()
  globalThis.__db.members[0].adoptions = [
    { id: 21, member_id: 1, father_id: 2, father_name: '李长房', kind: '嗣父' },
    { id: 22, member_id: 1, father_id: 3, father_name: '李二房', kind: '嗣父' },
    { id: 23, member_id: 1, father_id: 5, father_name: '李养父', kind: '养父', note: '保留' },
  ]
  ctx.setCachedMembers(globalThis.__db.members)
  const n2 = ctx.memberToNode(globalThis.__db.members[0])
  n2.adoptRel = []
  await runDoSync({ id: 'root', name: '李氏', children: [n2] })
  puts = adoptPutOf(1)
  assert(puts.length === 1, '取消过继：写一次 PUT /members/1')
  ads = puts[0].body.adoptions || []
  assert(ads.length === 1 && ads[0].id === 23 && ads[0].kind === '养父', '取消过继：嗣父/嗣祖删掉，养父 id=23 保留 (got ' + JSON.stringify(ads) + ')')
}

// ── 场景 14：嗣祖（给祖辈）→ kind=嗣祖；无变化时不重复写
async function scenarioAdoptZu() {
  resetApi()
  globalThis.__db = { members: [
    mkMember({ id: 1, name: '李孙', surname: '李', given_name: '孙', father_id: 0, generation: 3 }),
    mkMember({ id: 4, name: '李祖', surname: '李', given_name: '祖', generation: 1 }),
  ] }
  ctx.setCachedMembers(globalThis.__db.members)
  const n = ctx.memberToNode(globalThis.__db.members[0])
  n.adoptRel = [{ id: 0, to: 'm4', kind: '嗣祖', name: '李祖' }]
  await runDoSync({ id: 'root', name: '李氏', children: [n] })
  const puts = adoptPutOf(1)
  assert(puts.length === 1, '嗣祖：写一次 PUT /members/1')
  const ads = puts[0].body.adoptions || []
  assert(ads.length === 1 && Number(ads[0].father_id) === 4 && ads[0].kind === '嗣祖', '嗣祖：father_id=4, kind=嗣祖')

  // 第二次同步（关系未变，库里已有同一条）→ 不应再写
  resetApi()
  globalThis.__db.members[0].adoptions = [{ id: 31, member_id: 1, father_id: 4, father_name: '李祖', kind: '嗣祖' }]
  ctx.setCachedMembers(globalThis.__db.members)
  const n2 = ctx.memberToNode(globalThis.__db.members[0])
  await runDoSync({ id: 'root', name: '李氏', children: [n2] })
  assert(adoptPutOf(1).length === 0, '嗣祖：关系未变时二次同步不重复写 adoptions')
}

// ── 场景 15：不设过继的老数据同步行为不变（不产生任何 adoptions PUT）
async function scenarioAdoptLegacyNoop() {
  resetApi()
  globalThis.__db = { members: [
    mkMember({ id: 1, name: '李旧', surname: '李', given_name: '旧', father_id: 0, generation: 1 }),
  ] }
  ctx.setCachedMembers(globalThis.__db.members)
  const n = ctx.memberToNode(globalThis.__db.members[0])
  assert(Array.isArray(n.adoptRel) && n.adoptRel.length === 0, '老数据：无过继 → adoptRel=[]')
  n.note = '只改备注'
  await runDoSync({ id: 'root', name: '李氏', children: [n] })
  assert(calls.filter(c => c.method === 'PUT' && c.url === '/members/1').length === 1, '老数据：只改备注仍是一次 PUT')
  assert(adoptPutOf(1).length === 0, '老数据：不带 adoptions 的额外写入（不设过继时行为不变）')
}

await scenarioReorder()
await scenarioChineseRank()
await scenarioReparent()
await scenarioAddParents()
await scenarioGender()
await scenarioSpouses()
await scenarioNoHeir()
scenarioRead()
await scenarioZibeiNoWriteback()
await scenarioZibeiDrag()
scenarioAdoptRead()
await scenarioAdoptAdd()
await scenarioAdoptRetarget()
await scenarioAdoptJiantiaoCancel()
await scenarioAdoptZu()
await scenarioAdoptLegacyNoop()
console.log(process.exitCode ? '\n=== 有失败项 ===' : '\n=== 全部通过 ===')
