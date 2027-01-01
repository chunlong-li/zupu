<template>
  <div class="test-zupu-page">
    <div class="toolbar">
      <span class="hint">🧪 传代树 · {{ canEdit() ? '数据联动自族谱系统，改动后点「同步到族谱」写回' : '数据联动自族谱系统（只读）' }}</span>
      <span class="adopt-legend" title="标「赘」者为入赘女婿挂岳父显示（承岳父一门）；同步时保留其原父母，不会把岳父写成生父">赘 = 入赘挂岳父</span>
      <span v-if="hasAdopt" class="adopt-legend" title="出继/入继文字与圆点颜色相同 = 同一次过继；兼祧多条关系各用不同颜色">同色 = 同一次过继</span>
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
import {
  MEMBER_NODE_RE, isCopyNodeId, memberIdOfNodeId, yearOf, kindOfAdopt,
  isTreeManagedAdopt, adoptRelFromRows, buildZupuTree, planTree,
  syncGuardKind, normalizeTreeForDirty
} from '../utils/testZupuTree'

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
let ruzhuiHangOn = true // 系统设置「入赘挂岳父」（默认开，与世系图同一开关）
let baselineNorm = ''   // 加载时树的归一化基线：iframe 回写与基线一致 = 没真编辑（展开/折叠不算）
let displayedIds = new Set() // 本次实际显示的成员 id：删除检测只认显示过的，筛选外的人不会被误判删除
const hasAdopt = ref(false)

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
    ruzhuiHangOn = !surnameRes.data || surnameRes.data.ruzhui_hang_father_in_law !== false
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
  hasAdopt.value = (cachedMembers || []).some(m => Array.isArray(m.adoptions) && m.adoptions.length > 0)
  const tree = buildZupuTree(cachedMembers, cachedGw, familyName, viewMode.value, branchFilter.value, extraShowIds.value, { ruzhuiHangOn })
  localStorage.setItem(STORAGE_KEY, JSON.stringify(tree))
  baselineNorm = normalizeTreeForDirty(tree)
  displayedIds = new Set()
  ;(function collect(n) {
    for (const c of (n.children || [])) {
      const mid = memberIdOfNodeId(c.id)
      if (mid) displayedIds.add(mid)
      collect(c)
    }
  })(tree)
  dirty.value = false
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
  if (e.key !== STORAGE_KEY || !e.newValue) return
  // 与加载基线归一化比较：首次渲染回写、展开/折叠、显示设置重渲染都不算编辑；
  // 1800 人首次渲染再慢也不会误报，真编辑在加载后立刻发生也能识别。
  try {
    dirty.value = normalizeTreeForDirty(JSON.parse(e.newValue)) !== baselineNorm
  } catch (err) {
    dirty.value = true
  }
}

// 世代下限：内纪 ≥1；外纪从 0 起编（外纪 1 世 = 0）
function genFloor() { return viewMode.value === '外纪' ? 0 : 1 }

// 按家族姓氏拆分姓名
function splitName(name) {
  name = (name || '').trim()
  if (!name) return { surname: '', given_name: '' }
  if (familySurname && name.startsWith(familySurname)) {
    return { surname: familySurname, given_name: name.slice(familySurname.length) }
  }
  return { surname: name[0] || '', given_name: name.slice(1) }
}

// 更新一个已存在的成员。ctx = { gen: 目标世代, rank: 目标排行（null=不改）, roomId: 归属房（null=不改） }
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
  // 显示挂靠防护（入赘挂岳父/上辈不在当前视图）：树上位置不是真实父子关系，
  // 父母原样保留——岳父绝不能被写成生父，当根显示也不能把 father_id 清零。
  const preserve = ctx && ctx.preserveParents
  const newFatherId = preserve ? (Number(preserve.father_id) || 0) : (parentIsFemale ? 0 : newParentId)
  const newMotherId = preserve ? (Number(preserve.mother_id) || 0) : (parentIsFemale ? newParentId : (current.mother_id || 0))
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
  // 兼祧按房归属：从副本（那一房）下面同步时，给子嗣写 lineage_adoption_id（0=本房，>0=那一房关系 id）
  const wantRoom = (ctx && ctx.roomId !== undefined && ctx.roomId !== null) ? (Number(ctx.roomId) || 0) : null
  const curRoom = Number(current.lineage_adoption_id) || 0
  const roomChanged = wantRoom !== null && wantRoom !== curRoom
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
    biography !== (current.biography_raw ?? current.biography ?? '') ||
    roomChanged

  if (!changed) return false

  // 基于现有完整数据做部分更新，避免把未同步字段清空
  const payload = {
    ...current, surname, given_name, gender, father_id: newFatherId, mother_id: newMotherId,
    generation: newGen, rank: newRank, mother_spouse_id: newMotherSpouse, zi, hao, biography
  }
  if (birth !== yearOf(current.birth_gregorian)) payload.birth_gregorian = birth
  if (death !== yearOf(current.death_gregorian)) payload.death_gregorian = death
  if (roomChanged) {
    payload.lineage_adoption_id = wantRoom
    payload.lineage_side = wantRoom > 0 ? '嗣父' : '生父'
  }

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
  if (ctx && ctx.roomId !== undefined && ctx.roomId !== null) {
    const rid = Number(ctx.roomId) || 0
    payload.lineage_adoption_id = rid
    payload.lineage_side = rid > 0 ? '嗣父' : '生父'
  }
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
  // 女儿（女性成员）的配偶：界面只显示 普通出嫁/入赘/招赘/嫖赘/由聘子，库里 type 固定为正配（后端同样兜底）
  if (['入赘', '招赘', '嫖赘', '由聘子', '女婿', '普通出嫁'].includes(role)) return '正配'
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

// ── 传代树 → 后端 member_adoptions 映射 ──
// 树里的 node.adoptRel = 本谱嗣父/嗣祖关系（可多条=兼祧）；
// 养父、谱外嗣父/嗣祖（father_text）不归传代树管，原样保留。
// 已有行按 id（其次 father_id+kind）复用 member_adoptions.id，保证同色号不换。
function adoptKeysOf(rows) {
  return (Array.isArray(rows) ? rows : []).filter(isTreeManagedAdopt)
    .map(a => `${Number(a.father_id) || 0}|${kindOfAdopt(a)}`).sort()
}

function buildAdoptions(node, current) {
  const rels = Array.isArray(node && node.adoptRel) ? node.adoptRel : null
  if (!rels) return null   // 老数据没有 adoptRel：不动 adoptions
  const cur = Array.isArray(current && current.adoptions) ? current.adoptions : []
  const managedCur = cur.filter(isTreeManagedAdopt)
  const used = new Set()
  const desired = []
  for (const r of rels) {
    const mm = /^m(\d+)$/.exec((r && r.to) || '')
    if (!mm) continue
    const fid = parseInt(mm[1], 10)
    if (!fid) continue
    const kind = r.kind === '嗣祖' ? '嗣祖' : '嗣父'
    let idx = -1
    if (Number(r.id) > 0) idx = managedCur.findIndex((a, i) => !used.has(i) && Number(a.id) === Number(r.id))
    if (idx < 0) idx = managedCur.findIndex((a, i) => !used.has(i) && Number(a.father_id) === fid && kindOfAdopt(a) === kind)
    if (idx >= 0) {
      used.add(idx)
      const src = managedCur[idx]
      const sameTarget = Number(src.father_id) === fid
      desired.push({
        ...src,
        id: Number(src.id) || 0,
        member_id: Number(src.member_id) || 0,
        father_id: fid,
        father_name: sameTarget ? (src.father_name || '') : '',
        father_text: src.father_text || '',
        mother_id: sameTarget ? (Number(src.mother_id) || 0) : 0,
        mother_spouse_id: sameTarget ? (Number(src.mother_spouse_id) || 0) : 0,
        mother_name: sameTarget ? (src.mother_name || '') : '',
        kind,
        // 换承嗣人时，旧关系的嗣母/备注属于旧对象，清掉避免串到新关系
        note: sameTarget ? (src.note || '') : ''
      })
    } else {
      desired.push({
        id: 0, member_id: Number(current && current.id) || 0, father_id: fid,
        father_name: '', father_text: '', mother_id: 0, mother_spouse_id: 0, mother_name: '', kind, note: ''
      })
    }
  }
  // 同一承嗣人同一关系只存一条（兼祧应为不同的人）
  const seenKey = new Set(), seenID = new Set(), dedup = []
  for (const r of desired) {
    const key = `${Number(r.father_id)}|${kindOfAdopt(r)}`
    if (seenKey.has(key)) continue
    if (r.id && seenID.has(r.id)) r.id = 0
    seenKey.add(key)
    if (r.id) seenID.add(r.id)
    dedup.push(r)
  }
  // 保持现有行次序（主关系/颜色稳定），新增关系追加在末尾
  const byKey = new Map(dedup.map(r => [`${Number(r.father_id)}|${kindOfAdopt(r)}`, r]))
  const out = []
  const emitted = new Set()
  for (const a of cur) {
    if (!isTreeManagedAdopt(a)) { out.push(a); continue }
    const key = `${Number(a.father_id)}|${kindOfAdopt(a)}`
    const r = byKey.get(key)
    if (!r || emitted.has(key)) continue
    out.push(r)
    emitted.add(key)
  }
  for (const r of dedup) {
    const key = `${Number(r.father_id)}|${kindOfAdopt(r)}`
    if (!emitted.has(key)) { out.push(r); emitted.add(key) }
  }
  return out
}

function adoptionsChanged(node, current) {
  const rels = Array.isArray(node && node.adoptRel) ? node.adoptRel : null
  if (!rels) return false
  const desired = buildAdoptions(node, current) || []
  return adoptKeysOf(desired).join(',') !== adoptKeysOf(current && current.adoptions).join(',')
}

// 新建成员后 id 从临时 id 变成 m<库id>：同步改写全树 adoptRel.to 的引用
function remapAdoptRefs(node, fromId, toId) {
  for (const c of (node.children || [])) {
    if (Array.isArray(c.adoptRel)) {
      c.adoptRel.forEach(r => { if (r && r.to === fromId) r.to = toId })
    }
    remapAdoptRefs(c, fromId, toId)
  }
}

// 被删成员姓名（弹窗展示，最多前 5 个）
const deletedNamesShown = computed(() => {
  const names = syncDeleted.value
    .map(m => (m.name || ((m.surname || '') + (m.given_name || '')).trim()))
    .filter(Boolean)
  return names.slice(0, 5).join('，')
})

// 检测被删成员：只认本次实际显示过、且现在不在 iframe 树里的人。
// 旧口径按房支/纪别范围推算，显示层带进来的女婿一支、或没显示的人都可能误判。
function detectDeleted() {
  const raw = localStorage.getItem(STORAGE_KEY)
  if (!raw) return []
  let tree
  try { tree = JSON.parse(raw) } catch (e) { return [] }
  const treeIds = new Set()
  ;(function walk(node) {
    (node.children || []).forEach(c => {
      const mm = MEMBER_NODE_RE.exec(c.id || '')
      if (mm) treeIds.add(parseInt(mm[1], 10))
      walk(c)
    })
  })(tree)
  if (displayedIds.size) {
    return cachedMembers.filter(m => displayedIds.has(m.id) && !treeIds.has(m.id))
  }
  const mode = viewMode.value
  return cachedMembers.filter(m =>
    (mode === '外纪' ? m.record_type === '外纪' : m.record_type !== '外纪') && !treeIds.has(m.id))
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
    let adoptUpdated = 0, adoptAdded = 0, adoptRemoved = 0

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
      const parentIsCopy = isCopyNodeId(node && node.id)
      const hasParentRoom = !!(node && Object.prototype.hasOwnProperty.call(node, 'roomId') && node.roomId !== undefined && node.roomId !== null)
      const parentRoom = hasParentRoom ? (Number(node.roomId) || 0) : null
      for (const child of (node.children || [])) {
        const memberId = memberIdOfNodeId(child.id) || null
        if (isCopyNodeId(child.id)) {
          // 兼祧/出继副本：同一成员只在本人节点同步一次；副本不新建/不改本人，只把它下面的子嗣按本房继续同步
          await walk(child, memberId || 0)
          continue
        }
        const ctx = { ...(plan.get(child.id) || {}), parentIsFemale }
        let curId = memberId
        const exists = !!(memberId && existing.has(memberId))
        // 显示挂靠防护：入赘挂岳父 / 上辈不在当前视图当根 —— 同步保留原父母/世代/排行，
        // 只同步本人档案字段（改名/配偶/生卒等）与他下面的子嗣。
        const guardKind = exists ? syncGuardKind(child, fatherId || 0) : null
        if (guardKind) {
          const cur0 = existing.get(memberId) || {}
          ctx.preserveParents = { father_id: cur0.father_id || 0, mother_id: cur0.mother_id || 0 }
          ctx.gen = cur0.generation
          delete ctx.rank
          delete ctx.roomId
        }
        // 归属房：副本下 → 按那一房；本人那份（兼祧主嗣父）下 → 只给新建子女或老数据 side=嗣父 的子女补写
        let desiredRoom = null
        if (parentRoom !== null) {
          if (parentIsCopy) {
            desiredRoom = parentRoom
          } else if (exists) {
            const cur = existing.get(memberId) || {}
            const curRoom = Number(cur.lineage_adoption_id) || 0
            if (curRoom === 0 && String(cur.lineage_side || '').trim() === '嗣父' && parentRoom > 0) desiredRoom = parentRoom
          } else {
            desiredRoom = parentRoom
          }
        }
        if (desiredRoom !== null && !guardKind) ctx.roomId = desiredRoom

        if (exists) {
          // 「＋父母」新建的父亲：把母亲（父亲的第一位配偶）回填为该成员的生母，父母 id 都落全
          if (!guardKind && !parentIsFemale && newMemberIds.has(fatherId) && !Number(existing.get(memberId).mother_spouse_id)) {
            const fatherSpouses = spouseListOf.get(fatherId) || []
            if (fatherSpouses.length) ctx.motherSpouseId = fatherSpouses[0].id
          }
          if (await updateMember(memberId, child, fatherId, existing.get(memberId), ctx)) updated++
        } else {
          curId = await createMember(child, fatherId, ctx, (existing.get(fatherId) || {}).generation)
          if (curId) {
            // 新建成员的临时节点 id → m<库id>：其它节点 adoptRel 里指向它的引用一并改写
            if (child.id && child.id !== 'm' + curId) remapAdoptRefs(tree, child.id, 'm' + curId)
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
              lineage_adoption_id: Number(ctx.roomId) || 0,
              lineage_side: (Number(ctx.roomId) || 0) > 0 ? '嗣父' : '生父',
              zi: child.zi || '', hao: child.hao || '', biography: child.note || '',
              birth_gregorian: child.birth || '', death_gregorian: child.death || '',
              spouses: []
            })
            created++
          }
        }
        if (curId) {
          // 排行回写：planTree 给出了新排行（拖动换序/新建）→ 同步写进树节点，
          // 避免同步后再保存档案时又按出生年把同辈重排回去。
          if (ctx.rank != null) child.rank = String(ctx.rank)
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

    // 先回写 id 映射（新建成员已拿到库 id），后续过继关系写入失败也不会丢 id
    localStorage.setItem(STORAGE_KEY, JSON.stringify(tree))

    // 过继关系（member_adoptions）回写：在全部成员建好/改好之后统一写，
    // 这样「给谁」一定是稳定库 id；只写有变化的人（adoptions 数组随 PUT 提交）。
    let freshMembers = null
    try {
      const { data } = await api.get('/members/with-spouses')
      freshMembers = data || []
    } catch (e) { freshMembers = null }
    if (freshMembers) {
      const freshById = new Map(freshMembers.map(m => [m.id, m]))
      const syncAdoptions = async (node) => {
        for (const child of (node.children || [])) {
          if (isCopyNodeId(child.id)) { await syncAdoptions(child); continue }   // 副本：只递归它下面的子嗣，不重复写本人
          const mm = MEMBER_NODE_RE.exec(child.id || '')
          if (mm) {
            const id = parseInt(mm[1], 10)
            const cur = freshById.get(id)
            if (cur) {
              if (adoptionsChanged(child, cur)) {
                const desired = buildAdoptions(child, cur)
                if (desired) {
                  const before = new Set(adoptKeysOf(cur.adoptions || []))
                  const after = new Set(adoptKeysOf(desired))
                  for (const k of after) if (!before.has(k)) adoptAdded++
                  for (const k of before) if (!after.has(k)) adoptRemoved++
                  const payload = {
                    ...cur,
                    biography: cur.biography_raw ?? cur.biography ?? '',
                    adoptions: desired.map(a => ({
                      ...a,
                      father_id: Number(a.father_id) || 0,
                      mother_id: Number(a.mother_id) || 0,
                      mother_spouse_id: Number(a.mother_spouse_id) || 0
                    }))
                  }
                  const { data: saved } = await api.put(`/members/${id}`, payload)
                  const savedAds = Array.isArray(saved && saved.adoptions) ? saved.adoptions : desired
                  cur.adoptions = savedAds
                  adoptUpdated++
                }
              }
              // 回写关系 id（新建行拿到 id 后，下次同步按 id 复用、不重复插入）
              child.adoptRel = adoptRelFromRows(cur.adoptions)
            }
          }
          await syncAdoptions(child)
        }
      }
      await syncAdoptions(tree)
      cachedMembers = freshMembers
    }
    // 回写 adoptRel 的新 id / 清理无效引用
    localStorage.setItem(STORAGE_KEY, JSON.stringify(tree))
    baselineNorm = normalizeTreeForDirty(tree)
    dirty.value = false
    syncDeleted.value = []
    const extra = []
    if (spouseUpdated) extra.push(`改配偶 ${spouseUpdated}`)
    if (spouseRemoved) extra.push(`删配偶 ${spouseRemoved}`)
    if (adoptUpdated) extra.push(`过继 +${adoptAdded}/-${adoptRemoved}`)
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
  flex-wrap: wrap;
  gap: 8px 12px;
  padding: 8px 16px;
  background: #fff;
  border-bottom: 1px solid #e6ddd0;
}
.hint { font-size: 13px; color: #6b5d4a; min-width: 0; }
.adopt-legend { font-size: 12px; color: #8a7f6d; white-space: nowrap; }
.dirty { font-size: 12px; color: #c0392b; white-space: nowrap; }
.actions { margin-left: auto; display: flex; gap: 8px; }
.error-bar { flex-shrink: 0; padding: 6px 16px; background: #fdf0ef; color: #c0392b; font-size: 12px; }
.frame-wrap { flex: 1; min-height: 0; overflow: hidden; position: relative; }
.zupu-frame { width: 100%; height: 100%; border: none; display: block; }
.loading { display: flex; align-items: center; justify-content: center; height: 100%; color: #9a8b74; font-size: 14px; }
.sync-confirm { font-size: 14px; line-height: 1.7; }
.sync-confirm .del-warn { color: #c0392b; margin: 0; }
.sync-confirm .del-none { color: #666; margin: 0; }
.sync-confirm .shift-warn { color: #b06d00; margin: 8px 0 0; font-size: 13px; }
.bp-body { font-size: 14px; line-height: 1.7; }
.bp-body .bp-sub { color: #666; margin: 4px 0 0; }
</style>
