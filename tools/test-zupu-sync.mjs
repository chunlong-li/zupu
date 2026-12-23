// 传代树同步逻辑的离线回归测试（node tools/test-zupu-sync.mjs）：把 TestZupuView.vue 的 <script setup> 抠出来跑在 Node 里，
// 用假 api 记录调用，验证「拖动改次序 / 拖动过继 / 添加父母」写回后端时字段是否正确。
import fs from 'node:fs'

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
const localStorage = {
  _d: {},
  getItem(k) { return this._d[k] ?? null },
  setItem(k, v) { this._d[k] = String(v) }
}

const tail = `
return { doSync, planTree, buildTree, memberToNode, rankNum, byRankThenId, syncToSystem, syncSpouses, updateMember, createMember,
         cachedMembers, viewMode, branchFilter, extraShowIds, familySurname, syncDeleted, dirty,
         setCachedMembers: (m) => { cachedMembers = m }, setFamilySurname: (s) => { familySurname = s } }
`

const runner = new Function(
  'api', 'ref', 'computed', 'onMounted', 'onBeforeUnmount', 'ElMessage', 'ElMessageBox', 'canEdit',
  'findUnassignedDescendants', 'localStorage',
  script + tail
)

const ctx = runner(api, ref, computed, onMounted, onBeforeUnmount, ElMessage, ElMessageBox, canEdit, findUnassignedDescendants, localStorage)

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
  assert(ranks['/members/1'] === '1', '拖动改次序：甲 rank=1 (got ' + ranks['/members/1'] + ')')
  assert(ranks['/members/3'] === '2', '拖动改次序：丙 rank=2 (got ' + ranks['/members/3'] + ')')
  assert(ranks['/members/2'] === '3', '拖动改次序：乙 rank=3 (got ' + ranks['/members/2'] + ')')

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
  const m = ctx.memberToNode({ id: 2, name: '李男', gender: 1, generation: 4, rank: '行一' })
  assert(!m.gender, '读入：gender=1 → 不标女')
  assert(ctx.rankNum('行二') === 2 && ctx.rankNum('长子') === 1 && ctx.rankNum('3') === 3 && ctx.rankNum('') === null, '排行解析：行二/长子/3/空')
  assert(ctx.byRankThenId({ id: 5, rank: '行二' }, { id: 2, rank: '行一' }) > 0, '兄弟排序：行一 在 行二 之前')
}

await scenarioReorder()
await scenarioReparent()
await scenarioAddParents()
await scenarioGender()
await scenarioSpouses()
await scenarioNoHeir()
scenarioRead()
console.log(process.exitCode ? '\n=== 有失败项 ===' : '\n=== 全部通过 ===')
