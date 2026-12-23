<template>
  <div class="test-zupu-page">
    <div class="toolbar">
      <span class="hint">🧪 传代树 · {{ canEdit() ? '数据联动自族谱系统，改动后点「同步到族谱」写回' : '数据联动自族谱系统（只读）' }}</span>
      <el-radio-group v-model="viewMode" size="small" @change="onViewModeChange">
        <el-radio-button value="内纪">内纪</el-radio-button>
        <el-radio-button value="外纪">外纪</el-radio-button>
      </el-radio-group>
      <el-select v-model="branchFilter" size="small" style="width:120px" @change="onBranchChange">
        <el-option label="全部" value="all" />
        <el-option label="未分房" value="unassigned" />
        <el-option v-for="b in branches" :key="b.id" :label="b.name" :value="b.id" />
      </el-select>
      <span v-if="dirty" class="dirty">● 有未同步修改</span>
      <div class="actions">
        <el-button size="small" @click="reloadFromSystem" :loading="loading">⟳ 重新加载</el-button>
        <el-button v-if="canEdit()" size="small" type="primary" @click="syncToSystem" :loading="syncing">同步到族谱</el-button>
      </div>
    </div>
    <div v-if="error" class="error-bar">⚠️ {{ error }}</div>
    <div class="frame-wrap">
      <iframe v-if="ready" :key="frameKey" src="/zupu-test/index.html" class="zupu-frame" title="zaxchou/zupu 传代树" />
      <div v-else class="loading">正在加载族谱数据…</div>
    </div>

    <el-dialog v-model="syncDialogVisible" title="同步到族谱" width="480px" :close-on-click-modal="false">
      <div class="sync-confirm">
        <p v-if="syncDeleted.length" class="del-warn">
          本次修改删除包括 {{ deletedNamesShown }} 等{{ syncDeleted.length }} 人。
        </p>
        <p v-else class="del-none">本次修改没有删除成员。</p>
        <p v-if="syncShiftWarn" class="shift-warn">⚠️ {{ syncShiftWarn }}</p>
      </div>
      <template #footer>
        <el-button @click="cancelSync">取消</el-button>
        <el-button @click="discardSync" :loading="loading">不同步</el-button>
        <el-button type="danger" @click="confirmSync" :loading="syncing">同步</el-button>
      </template>
    </el-dialog>

    <el-dialog v-model="branchPromptVisible" title="房支后代未归入" width="480px" :close-on-click-modal="false" :show-close="false">
      <div class="bp-body">
        <p>房支「{{ pendingBranchName }}」下有 <b>{{ unassignedDesc.length }}</b> 名后代尚未归入房支。</p>
        <p class="bp-sub">是否在传代树中显示这些后代？</p>
      </div>
      <template #footer>
        <el-button @click="branchPromptChoose('no')">否</el-button>
        <el-button @click="branchPromptChoose('show')">是，不加入房支</el-button>
        <el-button v-if="canEdit()" type="primary" @click="branchPromptChoose('join')">是，加入房支</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup>
import { ref, computed, onMounted, onBeforeUnmount } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import api from '../api'
import { canEdit } from '../utils/auth'
import { findUnassignedDescendants } from '../utils/branchTree'
import { safeGeneration } from '../utils/memberGeneration'
import { lineageParentId } from '../utils/lineage'

const STORAGE_KEY = 'zupu_data_v4'

const frameKey = ref(0)
const ready = ref(false)
const loading = ref(false)
const syncing = ref(false)
const dirty = ref(false)
const error = ref('')
const viewMode = ref('内纪')
const branchFilter = ref('all') // 'all' = 全部，'unassigned' = 未分房，数字 = 房支 id
const branches = ref([])
const extraShowIds = ref([]) // 选择「不加入但显示」时额外显示的未分房后代 id
const branchPromptVisible = ref(false)
const unassignedDesc = ref([])
const pendingBranchId = ref(null)
const pendingBranchName = ref('')
const syncDialogVisible = ref(false)
const syncDeleted = ref([])
const syncShiftWarn = ref('')

let familySurname = ''
let familyName = ''
let cachedMembers = []
let cachedGw = []
let loadedAt = 0 // iframe 刚加载时 zaxchou 首次渲染会自动写一次 localStorage，静默期避免误标 dirty

// 提取年份：支持 "1980"、"1980-05-20"、"1980年" 等，只取前 4 位数字
function yearOf(s) {
  if (!s) return ''
  const m = String(s).match(/\d{1,4}/)
  return m ? m[0] : ''
}

// 排行解析：'行一' / '长子' / '1' / '三' → 序号，无排行返回 null
// （与主界面 TextTreeView / GenerationTreeView 同一套规则，保证传代树与其它页面看到同一长幼次序）
function rankNum(r) {
  if (r == null) return null
  const s = String(r).trim()
  if (!s) return null
  const m = s.match(/\d+/)
  if (m) return parseInt(m[0], 10)
  const cn = { 一: 1, 二: 2, 三: 3, 四: 4, 五: 5, 六: 6, 七: 7, 八: 8, 九: 9, 十: 10 }
  for (const ch of s.replace(/^(行|第|排行|排)/, '')) {
    if (cn[ch]) return cn[ch]
    if (ch === '长' || ch === '長' || ch === '元') return 1
    if (ch === '次') return 2
    if (ch === '末' || ch === '幼') return 99
  }
  if (s.includes('长') || s.includes('長')) return 1
  if (s.includes('次')) return 2
  return null
}

// 出生排序键：'1980' / '1980-05-20' → 19800520（无数值返回 null）
function birthKey(m) {
  const s = String(m.birth_gregorian || m.birth_lunar || '').trim()
  const mm = s.match(/^(\d{4})(?:-(\d{1,2}))?(?:-(\d{1,2}))?/)
  if (!mm) return null
  return parseInt(mm[1], 10) * 10000 + parseInt(mm[2] || '0', 10) * 100 + parseInt(mm[3] || '0', 10)
}

// 兄弟次序：排行 → 出生 → id（与主界面一致）
function byRankThenId(a, b) {
  const ra = rankNum(a.rank), rb = rankNum(b.rank)
  if (ra != null && rb != null && ra !== rb) return ra - rb
  if (ra != null && rb == null) return -1
  if (ra == null && rb != null) return 1
  const ba = birthKey(a), bb = birthKey(b)
  if (ba != null && bb != null && ba !== bb) return ba - bb
  if (ba != null && bb == null) return -1
  if (ba == null && bb != null) return 1
  return a.id - b.id
}

// 后端配偶名分 → 传代树 spRoles 称谓（配/继配/侧室；空 = 按次序默认）
function spouseRoleOfType(t) {
  const v = String(t || '').trim()
  if (v === '继配' || v === '繼配') return '继配'
  if (v === '侧室' || v === '側室' || v === '妾') return '侧室'
  if (v === '正配' || v === '原配') return '配'
  return ''
}

// 成员 → zaxchou 节点（id 用 "m"+id 保留映射）
function memberToNode(m) {
  const sps = (m.spouses || []).filter(s => s && String(s.name || '').trim())
  const node = {
    id: 'm' + m.id,
    name: m.name || ((m.surname || '') + (m.given_name || '')),
    spouses: sps.map(s => s.name),
    birth: yearOf(m.birth_gregorian),
    death: yearOf(m.death_gregorian),
    // 传代树的 note 是 members.biography 旧字段的编辑入口：接口的 biography 已是生平条目聚合文本，
    // 原值在 biography_raw → 这里继续读写原值，避免把聚合文本写回旧字段。
    note: m.biography_raw ?? m.biography ?? '',
    zi: m.zi || '',
    hao: m.hao || '',
    expanded: true,
    children: []
  }
  // 把库里的名分带进树（传代树编辑弹窗里能直接回显，同步时也不会丢掉名分）
  const roles = {}
  sps.forEach((s, i) => { const r = spouseRoleOfType(s.type); if (r) roles[i] = r })
  if (Object.keys(roles).length) node.spRoles = roles
  // 后端 gender：1=男 2=女（其它=未填）。传代树内部只用 'f' 标女性，缺省=男
  if (Number(m.gender) === 2) node.gender = 'f'
  // 「止」（无嗣）对应后端 no_heir=1
  if (Number(m.no_heir) === 1) node.zhi = true
  return node
}

// 按房支筛选成员：'all' 全部；'unassigned' 未分房；数字=该房支（含额外显示的后代）
function filterByBranch(members, branchId, extraIds) {
  if (branchId === 'all') return members
  if (branchId === 'unassigned') return members.filter(m => (m.branch_id || 0) === 0)
  const extra = new Set(extraIds || [])
  return members.filter(m => (m.branch_id || 0) === branchId || extra.has(m.id))
}

// 按挂树上辈构建嵌套树（有生父取生父，无生父取生母；根 = 上辈为空或指向不存在成员）；mode 决定只看内纪还是外纪；branchId 决定只看某房支
// 同辈次序按「排行 → 出生 → id」排（与主界面一致），这样拖动改的长幼刷新后还在
function buildTree(members, mode, branchId, extraIds) {
  let filtered = filterByBranch(members, branchId, extraIds)
  filtered = filtered.filter(m => mode === '外纪' ? m.record_type === '外纪' : m.record_type !== '外纪')
  const byId = new Map(filtered.map(m => [m.id, m]))
  const roots = filtered.filter(m => !lineageParentId(m) || !byId.has(lineageParentId(m)))
  const byGenId = (a, b) => (a.generation || 0) - (b.generation || 0) || byRankThenId(a, b)
  function build(m) {
    const node = memberToNode(m)
    node.children = filtered.filter(c => lineageParentId(c) === m.id).sort(byRankThenId).map(build)
    return node
  }
  return roots.sort(byGenId).map(build)
}

// 构建 zaxchou 完整树（含 root / 谱序 / 字辈）
function buildZupuTree(members, gw, name, mode, branchId, extraIds) {
  let zibei = []
  if (gw && gw.length) {
    try { zibei = JSON.parse(gw[0].words_array || '[]') } catch (e) { /* ignore */ }
  }
  return {
    id: 'root',
    name,
    spouses: [],
    expanded: true,
    clan: { ming: name, tang: '', chain: '', yuanzu: '', shizu: '', qianzu: '', origin: '' },
    zibei,
    children: buildTree(members, mode, branchId, extraIds)
  }
}

async function loadZupuFromSystem() {
  loading.value = true
  error.value = ''
  try {
    const [mRes, gwRes, famRes, surnameRes, brRes] = await Promise.all([
      api.get('/members/with-spouses'),
      api.get('/generation-words'),
      api.get('/settings/family-name'),
      api.get('/settings/family-surname'),
      api.get('/branches')
    ])
    cachedMembers = mRes.data || []
    cachedGw = gwRes.data || []
    familyName = famRes.data.family_name || '族谱'
    familySurname = surnameRes.data.family_surname || ''
    branches.value = brRes.data || []
    rebuildTree()
  } catch (e) {
    error.value = '加载族谱数据失败：' + (e.response?.data?.error || e.message)
    ElMessage.error(error.value)
  } finally {
    loading.value = false
  }
}

function rebuildTree() {
  const tree = buildZupuTree(cachedMembers, cachedGw, familyName, viewMode.value, branchFilter.value, extraShowIds.value)
  localStorage.setItem(STORAGE_KEY, JSON.stringify(tree))
  dirty.value = false
  loadedAt = Date.now()
  frameKey.value++
  ready.value = true
}

function reloadFromSystem() { loadZupuFromSystem() }

// 切换内纪/外纪视图
function onViewModeChange(newMode) {
  if (!dirty.value) {
    rebuildTree()
    return
  }
  ElMessageBox.confirm('有未同步的修改，切换视图将丢弃这些修改，是否继续？', '提示', {
    type: 'warning', confirmButtonText: '继续切换', cancelButtonText: '取消'
  }).then(() => {
    rebuildTree()
  }).catch(() => {
    viewMode.value = newMode === '外纪' ? '内纪' : '外纪'
  })
}

// 切换房支视图
let branchBefore = 'all'
function onBranchChange() {
  if (!dirty.value) {
    branchBefore = branchFilter.value
    proceedBranchFilter()
    return
  }
  ElMessageBox.confirm('有未同步的修改，切换房支将丢弃这些修改，是否继续？', '提示', {
    type: 'warning', confirmButtonText: '继续切换', cancelButtonText: '取消'
  }).then(() => {
    branchBefore = branchFilter.value
    proceedBranchFilter()
  }).catch(() => {
    branchFilter.value = branchBefore
  })
}

function proceedBranchFilter() {
  const v = branchFilter.value
  if (v === 'all' || v === 'unassigned') {
    extraShowIds.value = []
    rebuildTree()
    return
  }
  const desc = findUnassignedDescendants(cachedMembers, v)
  if (!desc.length) {
    extraShowIds.value = []
    rebuildTree()
    return
  }
  unassignedDesc.value = desc
  pendingBranchId.value = v
  pendingBranchName.value = (branches.value.find(b => b.id === v) || {}).name || '该房支'
  branchPromptVisible.value = true
}

function branchPromptChoose(action) {
  branchPromptVisible.value = false
  if (action === 'join') {
    joinUnassigned()
  } else if (action === 'show') {
    extraShowIds.value = unassignedDesc.value.map(m => m.id)
    rebuildTree()
  } else {
    extraShowIds.value = []
    rebuildTree()
  }
}

async function joinUnassigned() {
  const bid = pendingBranchId.value
  const ids = unassignedDesc.value.map(m => m.id)
  try {
    await api.post('/branches/set-members', { branch_id: bid, member_ids: ids, replace: false })
    ElMessage.success(`已将 ${ids.length} 名后代归入房支`)
    const { data } = await api.get('/members/with-spouses')
    cachedMembers = data || []
  } catch (e) {
    ElMessage.error('归入房支失败：' + (e.response?.data?.error || e.message))
  }
  extraShowIds.value = []
  rebuildTree()
}

// iframe 内 zaxchou 保存数据 → localStorage 变化 → 父页面收到 storage 事件
function onStorage(e) {
  if (e.key !== STORAGE_KEY) return
  if (Date.now() - loadedAt < 1500) return // 首次渲染静默期
  dirty.value = true
}

// 按家族姓氏拆分姓名
function splitName(name) {
  name = (name || '').trim()
  if (!name) return { surname: '', given_name: '' }
  if (familySurname && name.startsWith(familySurname)) {
    return { surname: familySurname, given_name: name.slice(familySurname.length) }
  }
  return { surname: name[0] || '', given_name: name.slice(1) }
}

// 更新一个已存在的成员。ctx = { gen: 目标世代, rank: 目标排行（null=不改） }
async function updateMember(memberId, node, fatherId, current, ctx) {
  const { surname, given_name } = splitName(node.name)
  // 后端 gender：1=男 2=女；节点只标 'f'=女。库里是 0（历史脏数据=未填）时保持不写死，别把人改成男
  const gender = node.gender === 'f' ? 2 : (Number(current.gender) === 0 ? 0 : 1)
  const zi = node.zi || ''
  const hao = node.hao || ''
  const biography = node.note || ''
  const birth = node.birth || ''
  const death = node.death || ''
  const newParentId = fatherId || 0
  const parentIsFemale = !!(ctx && ctx.parentIsFemale)
  const newFatherId = parentIsFemale ? 0 : newParentId
  const newMotherId = parentIsFemale ? newParentId : (current.mother_id || 0)
  // 世代防御（2026-12-24）：内纪必须 ≥1、外纪允许 0（外纪 1 世 = 0），绝不写 0/NaN/负数；
  // 原来 `(Number(current.generation) || 1)` 会把外纪 0 世当成 1，也会让 ctx.gen 的异常值直接入库。
  const minGen = genFloor()
  const curGen = Number(current.generation)
  const wantGen = Number(ctx && ctx.gen)
  const newGen = (Number.isFinite(wantGen) && wantGen >= minGen)
    ? Math.trunc(wantGen)
    : safeGeneration(Number.isFinite(curGen) ? curGen : minGen, viewMode.value === '外纪' ? '外纪' : '内纪', minGen)
  const newRank = ctx && ctx.rank != null ? ctx.rank : (current.rank || '')
  // 「添加父母」时把母亲（父亲的第一位配偶）回填为生母
  const newMotherSpouse = ctx && ctx.motherSpouseId ? ctx.motherSpouseId : (current.mother_spouse_id || 0)

  const curName = (current.surname || '') + (current.given_name || '')
  const curGender = current.gender == null ? 1 : Number(current.gender)
  const changed =
    (surname + given_name) !== curName ||
    gender !== curGender ||
    newFatherId !== (current.father_id || 0) ||
    newMotherId !== (current.mother_id || 0) ||
    newGen !== curGen ||
    newRank !== (current.rank || '') ||
    newMotherSpouse !== (current.mother_spouse_id || 0) ||
    birth !== yearOf(current.birth_gregorian) ||
    death !== yearOf(current.death_gregorian) ||
    zi !== (current.zi || '') ||
    hao !== (current.hao || '') ||
    biography !== (current.biography_raw ?? current.biography ?? '')

  if (!changed) return false

  // 基于现有完整数据做部分更新，避免把未同步字段清空
  const payload = {
    ...current, surname, given_name, gender, father_id: newFatherId, mother_id: newMotherId,
    generation: newGen, rank: newRank, mother_spouse_id: newMotherSpouse, zi, hao, biography
  }
  if (birth !== yearOf(current.birth_gregorian)) payload.birth_gregorian = birth
  if (death !== yearOf(current.death_gregorian)) payload.death_gregorian = death

  await api.put(`/members/${memberId}`, payload)
  return true
}

// 新建成员。ctx = { gen: 世代, rank: 排行 }；fatherGen = 父亲库内世代（ctx.gen 异常时兜底）
async function createMember(node, fatherId, ctx, fatherGen) {
  const { surname, given_name } = splitName(node.name)
  const minGen = genFloor()
  const wantGen = Number(ctx && ctx.gen)
  const fg = Number(fatherGen)
  const fallback = Number.isFinite(fg) ? Math.trunc(fg) + 1 : minGen
  const gen = (Number.isFinite(wantGen) && wantGen >= minGen)
    ? Math.trunc(wantGen)
    : safeGeneration(fallback, viewMode.value === '外纪' ? '外纪' : '内纪', minGen)
  const parentIsFemale = !!(ctx && ctx.parentIsFemale)
  const payload = {
    surname,
    given_name,
    gender: node.gender === 'f' ? 2 : 1,
    father_id: parentIsFemale ? 0 : (fatherId || 0),
    mother_id: parentIsFemale ? (fatherId || 0) : 0,
    generation: gen,
    rank: (ctx && ctx.rank) || '',
    record_type: viewMode.value === '外纪' ? '外纪' : '内纪',
    zi: node.zi || '',
    hao: node.hao || '',
    birth_gregorian: node.birth || '',
    death_gregorian: node.death || '',
    biography: node.note || ''
  }
  if (typeof branchFilter.value === 'number') payload.branch_id = branchFilter.value
  const { data } = await api.post('/members', payload)
  return data.id || null
}

// 传代树里的配偶称谓（配/继配/娶/聘/侧室）→ 后端 spouses.type（正配/继配/侧室）。
// ⚠️ 没显式选称谓时不能一律当「正配」（会把库里原有继配/侧室全刷成正配）：
//    有旧类型 fallback 就沿用旧类型；新增配偶按次序默认（第 1 位正配，其余继配）。
function spouseTypeOf(node, i, fallback = '') {
  const role = node.spRoles && node.spRoles[i]
  if (role === '继配') return '继配'
  if (role === '侧室' || role === '娶' || role === '聘') return '侧室'
  if (role === '配' || role === '原配') return '正配'
  if (fallback) return fallback
  return i === 0 ? '正配' : '继配'
}

// 配偶同步：新增 + 改名/改称谓 + 删除（以前只加不删，删除/改名同步不回去）
// 返回 { added, updated, removed, list }（list = 同步后的配偶数组，供「添加父母」回填生母用）
async function syncSpouses(memberId, node, current) {
  const want = (node.spouses || []).map(s => (s || '').trim()).filter(Boolean)
  const cur = (current?.spouses || []).slice()  // 后端按 type 次序、id 排好
  const stat = { added: 0, updated: 0, removed: 0, list: [] }
  for (let i = 0; i < want.length; i++) {
    const name = want[i]
    const ex = cur[i]
    const type = spouseTypeOf(node, i, ex && ex.type ? ex.type : '')
    if (!ex) {
      const { surname, given_name } = splitName(name)
      const { data } = await api.post('/spouses', { member_id: memberId, surname, given_name, type })
      stat.added++
      stat.list.push({ id: (data && data.id) || 0, name, type })
      continue
    }
    const exName = (ex.name || ((ex.surname || '') + (ex.given_name || ''))).trim()
    if (exName !== name || (ex.type || '正配') !== type) {
      const { surname, given_name } = splitName(name)
      await api.put(`/spouses/${ex.id}`, { ...ex, surname, given_name, type })
      stat.updated++
    }
    stat.list.push({ id: ex.id, name, type })
  }
  // 树里已经删掉的多余配偶 → 后端也删掉
  for (let i = want.length; i < cur.length; i++) {
    await api.delete(`/spouses/${cur[i].id}`)
    stat.removed++
  }
  return stat
}

// ── 同步前的规划：每个节点的目标世代 + 需要改写的排行 ──
// 世代：
//   1) 已有成员沿用库里的世代；
//   2) 新节点 = 父节点世代 + 1；
//   3) 挂在根上的新节点（「添加父母」建出来的祖先）= 子代世代 − 1；
//   4) 若由此顶到 0 世或负数（给第 1 世加父母）→ 这一整支世代一起后移，保证最上的还是第 1 世。
// 排行：树的兄弟次序与库里（排行→出生→id）不一致时，按树的次序写 rank=1..n（否则拖动换长幼刷新即丢）。
// 世代下限：内纪 ≥1；外纪从 0 起编（外纪 1 世 = 0）。传代树同步/新增都按这个下限兜底。
function genFloor() { return viewMode.value === '外纪' ? 0 : 1 }

function planTree(tree, existing, minGen = 1) {
  const out = new Map()
  const memberOf = n => {
    const mm = /^m(\d+)$/.exec(n.id || '')
    return mm ? existing.get(parseInt(mm[1], 10)) || null : null
  }
  const gen = new Map()
  const dbGen = new Map()  // 现有成员的库内世代

  ;(function seed(n) {
    for (const c of (n.children || [])) {
      const m = memberOf(c)
      if (m) dbGen.set(c.id, Math.max(minGen, Number(m.generation) || minGen))
      seed(c)
    }
  })(tree)

  // 自顶向下算世代：
  //  - 没换父亲的现有成员：沿用库内世代，但继承祖先的位移（过继/加父母导致的整支后移）；
  //  - 换了父亲的现有成员：按新父 +1 重算，delta 传给后代；
  //  - 新节点：父 +1；挂在根上的新祖先按子树已知最早世代 −1 推（没线索就 1）。
  // parentMemberId=null 表示父是合成 root（或父节点未知，不做换父判断）；-1 表示父是新节点（必然换父）。
  function walk(node, parentGen, parentMemberId, parentDelta) {
    for (const c of (node.children || [])) {
      const cm = memberOf(c)
      let g
      let delta = 0
      if (cm) {
        const d = dbGen.has(c.id) ? dbGen.get(c.id) : minGen
        const moved = parentMemberId != null && lineageParentId(cm) !== parentMemberId
        if (parentMemberId != null && (moved || parentDelta !== 0)) {
          g = moved ? (parentGen == null ? d : parentGen + 1) : d + parentDelta
          delta = g - d
        } else {
          g = d
        }
      } else {
        if (parentGen != null) {
          g = parentGen + 1
        } else {
          // 根层新节点（新祖先）：按子树里已知的最早世代 − 1 推算
          const known = []
          ;(function collect(x) {
            for (const k of (x.children || [])) {
              const km = memberOf(k)
              if (km) known.push(dbGen.has(k.id) ? dbGen.get(k.id) : minGen)
              collect(k)
            }
          })(c)
          g = known.length ? Math.min(...known) - 1 : minGen
        }
      }
      gen.set(c.id, g)
      walk(c, g, cm ? cm.id : -1, delta)
    }
  }
  walk(tree, null, null, 0)

  // 3) 顶到下限以下（内纪 0 世/负数、外纪负数）→ 该支整体后移，最上的仍是最小合法世代
  const shifted = []
  for (const c of (tree.children || [])) {
    const g = gen.get(c.id)
    if (g != null && g < minGen) {
      const shift = minGen - g
      ;(function bump(n) {
        for (const k of (n.children || [])) {
          gen.set(k.id, (gen.get(k.id) == null ? minGen : gen.get(k.id)) + shift)
          bump(k)
        }
      })(c)
      gen.set(c.id, minGen)
      shifted.push({ node: c, shift })
    }
  }

  // 4) 兄弟次序 → rank
  function planRanks(node) {
    const kids = node.children || []
    if (kids.length >= 2) {
      const items = kids.map(c => ({ c, m: memberOf(c) }))
      const curOrder = items.filter(x => x.m).map(x => x.m.id)
      const sorted = items.filter(x => x.m).map(x => x.m).sort(byRankThenId).map(m => m.id)
      const newIdx = items.map((x, i) => (x.m ? -1 : i)).filter(i => i >= 0)
      // 现有成员次序一致、且新成员都在队尾（新 id 递增，天然排最后）→ 不用动排行
      const tailOk = newIdx.every(i => i >= kids.length - newIdx.length)
      const orderOk = curOrder.join(',') === sorted.join(',') && tailOk
      if (!orderOk) {
        kids.forEach((c, i) => {
          const cur = out.get(c.id) || {}
          const m = memberOf(c)
          if (m && rankNum(m.rank) === i + 1) return  // 已是这个名次，不重复写
          out.set(c.id, { ...cur, rank: String(i + 1) })
        })
      }
    }
    kids.forEach(planRanks)
  }
  planRanks(tree)

  for (const [id, g] of gen) {
    out.set(id, { ...(out.get(id) || {}), gen: g })
  }
  return { plan: out, shifted }
}

// 被删成员姓名（弹窗展示，最多前 5 个）
const deletedNamesShown = computed(() => {
  const names = syncDeleted.value
    .map(m => (m.name || ((m.surname || '') + (m.given_name || '')).trim()))
    .filter(Boolean)
  return names.slice(0, 5).join('，')
})

// 检测被删成员：当前视图模式下，缓存成员中不在 iframe 树里的
function detectDeleted() {
  const raw = localStorage.getItem(STORAGE_KEY)
  if (!raw) return []
  let tree
  try { tree = JSON.parse(raw) } catch (e) { return [] }
  const treeIds = new Set()
  ;(function walk(node) {
    (node.children || []).forEach(c => {
      const mm = /^m(\d+)$/.exec(c.id || '')
      if (mm) treeIds.add(parseInt(mm[1], 10))
      walk(c)
    })
  })(tree)
  const mode = viewMode.value
  const bid = branchFilter.value
  const extra = new Set(extraShowIds.value || [])
  return cachedMembers.filter(m => {
    const inMode = mode === '外纪' ? m.record_type === '外纪' : m.record_type !== '外纪'
    const inBranch = bid === 'all'
      ? true
      : bid === 'unassigned'
        ? (m.branch_id || 0) === 0
        : ((m.branch_id || 0) === bid || extra.has(m.id))
    return inMode && inBranch && !treeIds.has(m.id)
  })
}

async function syncToSystem() {
  const raw = localStorage.getItem(STORAGE_KEY)
  if (!raw) { ElMessage.warning('没有可同步的数据'); return }
  const del = detectDeleted()
  if (!dirty.value && del.length === 0) { ElMessage.info('没有需要同步的修改'); return }
  syncDeleted.value = del
  // 提示「添加父母」导致整支世代后移（给第 1 世成员加父母时）
  syncShiftWarn.value = ''
  try {
    const existing = new Map((cachedMembers || []).map(m => [m.id, m]))
    const { shifted } = planTree(JSON.parse(raw), existing, genFloor())
    if (shifted.length) {
      const names = shifted.map(s => ((s.node.children || [])[0] || {}).name).filter(Boolean).slice(0, 3)
      syncShiftWarn.value = `向第 1 世${names.length ? '「' + names.join('、') + '」' : ''}上方新增了父母：保存后该支系整体后移一世（第 1 世 → 第 2 世）。`
    }
  } catch (e) { /* ignore */ }
  syncDialogVisible.value = true
}

function confirmSync() {
  syncDialogVisible.value = false
  doSync()
}

function discardSync() {
  syncDialogVisible.value = false
  loadZupuFromSystem()
}

function cancelSync() {
  syncDialogVisible.value = false
}

async function doSync() {
  const raw = localStorage.getItem(STORAGE_KEY)
  if (!raw) return
  syncing.value = true
  try {
    const tree = JSON.parse(raw)
    const { data: members } = await api.get('/members/with-spouses')
    const existing = new Map((members || []).map(m => [m.id, m]))

    let created = 0, updated = 0, spouseAdded = 0, spouseUpdated = 0, spouseRemoved = 0, deleted = 0

    // 删除被删成员（含其全部后代，detectDeleted 已展开）
    for (const m of syncDeleted.value) {
      await api.delete(`/members/${m.id}`)
      existing.delete(m.id)
      deleted++
    }

    // 一次算好世代/排行规划（新增的祖先节点也要拿到正确世代）
    const { plan, shifted } = planTree(tree, existing, genFloor())
    const newMemberIds = new Set()      // 本次新建的成员（「添加父母」建出来的父亲）
    const spouseListOf = new Map()      // memberId → 同步后的配偶列表

    async function walk(node, fatherId) {
      const parentIsFemale = node && node.gender === 'f'
      for (const child of (node.children || [])) {
        let memberId = null
        const mm = /^m(\d+)$/.exec(child.id || '')
        if (mm) memberId = parseInt(mm[1], 10)
        const ctx = { ...(plan.get(child.id) || {}), parentIsFemale }

        let curId = memberId
        if (memberId && existing.has(memberId)) {
          // 「＋父母」新建的父亲：把母亲（父亲的第一位配偶）回填为该成员的生母，父母 id 都落全
          if (!parentIsFemale && newMemberIds.has(fatherId) && !Number(existing.get(memberId).mother_spouse_id)) {
            const fatherSpouses = spouseListOf.get(fatherId) || []
            if (fatherSpouses.length) ctx.motherSpouseId = fatherSpouses[0].id
          }
          if (await updateMember(memberId, child, fatherId, existing.get(memberId), ctx)) updated++
        } else {
          curId = await createMember(child, fatherId, ctx, (existing.get(fatherId) || {}).generation)
          if (curId) {
            child.id = 'm' + curId
            newMemberIds.add(curId)
            // 新建成员也补进 existing：后续排行/世代/配偶判断才不会漏
            existing.set(curId, {
              id: curId, name: child.name || '', surname: '', given_name: '',
              gender: child.gender === 'f' ? 2 : 1,
              generation: (Number.isFinite(Number(ctx.gen)) && Number(ctx.gen) >= genFloor())
                ? Math.trunc(Number(ctx.gen))
                : genFloor(),
              rank: ctx.rank || '',
              father_id: parentIsFemale ? 0 : (fatherId || 0),
              mother_id: parentIsFemale ? (fatherId || 0) : 0,
              no_heir: 0,
              zi: child.zi || '', hao: child.hao || '', biography: child.note || '',
              birth_gregorian: child.birth || '', death_gregorian: child.death || '',
              spouses: []
            })
            created++
          }
        }
        if (curId) {
          const sp = await syncSpouses(curId, child, existing.get(curId))
          spouseAdded += sp.added; spouseUpdated += sp.updated; spouseRemoved += sp.removed
          spouseListOf.set(curId, sp.list)
          // 「止」（无嗣）走单独接口（PUT /members 不会写 no_heir）
          const wantNoHeir = child.zhi ? 1 : 0
          const curNoHeir = Number(existing.get(curId)?.no_heir) === 1 ? 1 : 0
          if (curNoHeir !== wantNoHeir) {
            await api.put(`/members/${curId}/flags`, { no_heir: wantNoHeir })
          }
        }
        await walk(child, curId)
      }
    }

    await walk(tree, 0)

    // 回写 id 映射，避免下次重复创建
    localStorage.setItem(STORAGE_KEY, JSON.stringify(tree))
    dirty.value = false
    syncDeleted.value = []
    // 刷新成员缓存（含新增/不含已删），避免下次同步误判删除
    try {
      const { data: freshMembers } = await api.get('/members/with-spouses')
      cachedMembers = freshMembers || []
    } catch (e) { /* ignore */ }
    const extra = []
    if (spouseUpdated) extra.push(`改配偶 ${spouseUpdated}`)
    if (spouseRemoved) extra.push(`删配偶 ${spouseRemoved}`)
    if (shifted.length) extra.push(`支系世代后移 ${shifted.length} 支`)
    ElMessage.success(`同步完成：新增 ${created} 人，更新 ${updated} 人，删除 ${deleted} 人，新增配偶 ${spouseAdded} 人${extra.length ? '，' + extra.join('，') : ''}`)
  } catch (e) {
    ElMessage.error('同步失败：' + (e.response?.data?.error || e.message))
  } finally {
    syncing.value = false
  }
}

onMounted(() => {
  loadZupuFromSystem()
  window.addEventListener('storage', onStorage)
})
onBeforeUnmount(() => {
  window.removeEventListener('storage', onStorage)
})
</script>

<style scoped>
.test-zupu-page {
  margin: -20px;
  height: calc(100vh - 52px);
  display: flex;
  flex-direction: column;
  background: #f5f0e6;
}
.toolbar {
  flex-shrink: 0;
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 8px 16px;
  background: #fff;
  border-bottom: 1px solid #e6ddd0;
}
.hint { font-size: 13px; color: #6b5d4a; }
.dirty { font-size: 12px; color: #c0392b; }
.actions { margin-left: auto; display: flex; gap: 8px; }
.error-bar { flex-shrink: 0; padding: 6px 16px; background: #fdf0ef; color: #c0392b; font-size: 12px; }
.frame-wrap { flex: 1; overflow: hidden; position: relative; }
.zupu-frame { width: 100%; height: 100%; border: none; display: block; }
.loading { display: flex; align-items: center; justify-content: center; height: 100%; color: #9a8b74; font-size: 14px; }
.sync-confirm { font-size: 14px; line-height: 1.7; }
.sync-confirm .del-warn { color: #c0392b; margin: 0; }
.sync-confirm .del-none { color: #666; margin: 0; }
.sync-confirm .shift-warn { color: #b06d00; margin: 8px 0 0; font-size: 13px; }
.bp-body { font-size: 14px; line-height: 1.7; }
.bp-body .bp-sub { color: #666; margin: 4px 0 0; }
</style>
