<template>
  <div class="test-zupu-page">
    <div class="toolbar">
      <span class="hint">🧪 传代树 · {{ canEdit() ? '数据联动自族谱系统，改动后点「同步到族谱」写回' : '数据联动自族谱系统（只读）' }}</span>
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
import { lineageParentId } from '../utils/lineage'
import { rankNum, compareSiblings } from '../utils/rank'
import { adoptMarksOf, adoptRowsAll, adoptRowColor, adoptRowLabel, adoptDisplayRow, isJiantiao, adoptHangSlots, adoptHangTarget } from '../utils/adoptInfo'

const STORAGE_KEY = 'zupu_data_v4'

// 节点 id：本人 = m<成员id>；兼祧副本 = m<成员id>#out（生父支）/ m<成员id>#f<房号>（其余承嗣父那一房）
// 副本 id 里带 '#' → iframe / 同步里可用 isCopyNodeId 认出来（副本不新建/不改本人，只挂它下面的子嗣）
const COPY_NODE_RE = /^m(\d+)#/
const MEMBER_NODE_RE = /^m(\d+)/
function isCopyNodeId(id) { return COPY_NODE_RE.test(String(id || '')) }
function memberIdOfNodeId(id) {
  const mm = MEMBER_NODE_RE.exec(String(id || ''))
  return mm ? parseInt(mm[1], 10) : 0
}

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
const hasAdopt = ref(false)

// 提取年份：支持 "1980"、"1980-05-20"、"1980年" 等，只取前 4 位数字
function yearOf(s) {
  if (!s) return ''
  const m = String(s).match(/\d{1,4}/)
  return m ? m[0] : ''
}

// 排行/出生解析统一走 utils/rank.js（与后端 rankNumber 及各世系视图同一口径：排行 → 出生 → id）
const byRankThenId = compareSiblings

// 后端配偶名分 → 传代树 spRoles 称谓（配/继配/侧室；空 = 按次序默认）
function spouseRoleOfType(t) {
  const v = String(t || '').trim()
  if (v === '继配' || v === '繼配') return '继配'
  if (v === '侧室' || v === '側室' || v === '妾') return '侧室'
  if (v === '正配' || v === '原配') return '配'
  return ''
}

// 传代树里的「嗣」标记与过继配对颜色：
// 关系 id / 稳定键由 /members/with-spouses 的 adoptions 带出（与主站同一套 adoptInfo 算法），
// 颜色随节点数据一起写进 iframe；iframe 不直接读接口，只渲染这些字段。
function adoptHeirOf(m) {
  const rows = adoptRowsAll(m)
  if (!rows.length) return { heir: '', color: '', dots: [] }
  const marks = adoptMarksOf(m)
  const primary = adoptDisplayRow(m)
  const treeParent = lineageParentId(m)
  const kindOf = a => String((a && a.kind) || '').trim() || '嗣父'
  const fosterRows = rows.filter(a => kindOf(a) === '嗣父')
  const hasYang = rows.some(a => kindOf(a) === '养父')
  const zuRows = rows.filter(a => kindOf(a) === '嗣祖')
  let heir = ''
  if (fosterRows.length >= 2) heir = 'jian'
  else if (fosterRows.length === 1 || hasYang) {
    // 树里挂在承嗣父下 = 入继此支；仍挂在生父下 = 出继他支
    heir = (primary && Number(primary.father_id) === Number(treeParent)) ? 'in' : 'out'
  } else if (zuRows.length) heir = 'zu'   // 只有嗣祖 → 嗣孙（传代树 v1.4.5.1225.x 起可直接编辑）
  return { heir, color: marks.color, dots: marks.dots }
}

// 过继关系口径（与 utils/adoptInfo 一致：空 kind 按「嗣父」）
function kindOfAdopt(a) { return String((a && a.kind) || '').trim() || '嗣父' }

// 传代树只编辑「本谱嗣父/嗣祖」（member_adoptions.father_id>0）；养父与谱外关系保存时原样保留
function isTreeManagedAdopt(a) {
  const fid = Number(a && a.father_id) || 0
  const kind = kindOfAdopt(a)
  return fid > 0 && (kind === '嗣父' || kind === '嗣祖')
}

// 后端 adoptions → 传代树节点 adoptRel（{id, to:'m<承嗣人id>', kind, name}）
function adoptRelFromRows(rows) {
  return (Array.isArray(rows) ? rows : []).filter(isTreeManagedAdopt).map(a => ({
    id: Number(a.id) || 0,
    to: 'm' + Number(a.father_id),
    kind: kindOfAdopt(a),
    name: a.father_name || ''
  }))
}

// 承嗣父一侧：名下有哪些嗣子/养子/嗣孙，各带自己那条关系的颜色（与孩子卡片上的「嗣」同色）
function buildAdoptSonsMap(members) {
  const ids = new Set(members.map(m => m.id))
  const map = new Map()
  for (const m of members) {
    const rows = adoptRowsAll(m)
    if (!rows.length) continue
    const jt = isJiantiao(m)
    const nm = m.name || ((m.surname || '') + (m.given_name || ''))
    for (const a of rows) {
      const fid = Number(a.father_id) || 0
      if (!fid || !ids.has(fid)) continue
      const kind = String(a.kind || '').trim() || '嗣父'
      const label = kind === '养父' ? '养子' : (kind === '嗣祖' ? '嗣孙' : '嗣子')
      const text = label + nm + (jt && kind === '嗣父' ? '（兼祧）' : '')
      if (!map.has(fid)) map.set(fid, [])
      map.get(fid).push({ label: text, color: adoptRowColor(m, a, rows), title: adoptRowLabel(a) })
    }
  }
  return map
}

// 成员 → zaxchou 节点（id 用 "m"+id 保留映射）
function memberToNode(m, adoptSonsByFather) {
  const sps = (m.spouses || []).filter(s => s && String(s.name || '').trim())
  const ah = adoptHeirOf(m)
  const node = {
    id: 'm' + m.id,
    name: m.name || ((m.surname || '') + (m.given_name || '')),
    // 库里的排行（1/2/3 或 行一/行二/长子…）。传代树据此判断同辈长幼：
    // 有排行时以排行为准，保存档案不再按出生年自动重排（否则同步会把 rank 覆盖成出生顺序）。
    rank: m.rank || '',
    spouses: sps.map(s => s.name),
    birth: yearOf(m.birth_gregorian),
    death: yearOf(m.death_gregorian),
    // 传代树的 note 是 members.biography 旧字段的编辑入口：接口的 biography 已是生平条目聚合文本，
    // 原值在 biography_raw → 这里继续读写原值，避免把聚合文本写回旧字段。
    note: m.biography_raw ?? m.biography ?? '',
    zi: m.zi || '',
    hao: m.hao || '',
    expanded: true,
    lineage_adoption_id: Number(m.lineage_adoption_id) || 0,
    children: []
  }
  // 族谱记录的世代：传代树显示的世系起点（权威）。仅显示用，同步时不会用它/字辈推算覆盖库里的 generation。
  // 空值不能当 0（Number(null)===0），外纪的 0 世是合法值必须保留。
  const rawGen = m.generation
  const dbGen = (rawGen === null || rawGen === undefined || rawGen === '') ? NaN : Number(rawGen)
  if (Number.isFinite(dbGen) && dbGen >= 0) node.gen = Math.trunc(dbGen)
  // 把库里的名分带进树（传代树编辑弹窗里能直接回显，同步时也不会丢掉名分）
  const roles = {}
  sps.forEach((s, i) => { const r = spouseRoleOfType(s.type); if (r) roles[i] = r })
  if (Object.keys(roles).length) node.spRoles = roles
  // 后端 gender：1=男 2=女（其它=未填）。传代树内部只用 'f' 标女性，缺省=男
  if (Number(m.gender) === 2) node.gender = 'f'
  // 「止」（无嗣）对应后端 no_heir=1
  if (Number(m.no_heir) === 1) node.zhi = true
  // 过继：嗣子/嗣出/兼祧/嗣孙 + 关系颜色（iframe 只认这些字段，不在 iframe 里另算颜色）
  if (ah.heir) { node.heir = ah.heir; node.heirColor = ah.color }
  if (ah.dots.length) node.heirDots = ah.dots
  // 可编辑的本谱承嗣关系（嗣父/嗣祖）；养父与谱外关系不在传代树里改，保存时原样保留
  node.adoptRel = adoptRelFromRows(m.adoptions)
  if (adoptRowsAll(m).some(a => kindOfAdopt(a) === '养父')) node.hasYang = true
  const sons = adoptSonsByFather && adoptSonsByFather.get(m.id)
  if (sons && sons.length) node.adoptSons = sons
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
  const ids = new Set(filtered.map(m => m.id))
  const roots = []
  const adoptSonsByFather = buildAdoptSonsMap(filtered)
  // 与 5 个世系视图同一套「挂载计划」：本人 + 生父支副本 + 每位承嗣父房副本；
  // 子嗣按 lineage_adoption_id 挂到父亲对应的那一房（老数据按 lineage_side 兼容）。
  const posOf = new Map()      // 成员 id → { self, bio, rooms: Map(房号→节点) }
  const nodeOfId = new Map()   // 节点 id → 原成员（排序用）
  const holders = []
  const pending = []
  const byRankThenIdNode = (a, b) => byRankThenId(nodeOfId.get(a.id), nodeOfId.get(b.id))
  function makeNode(m, nodeId, extra) {
    const node = memberToNode(m, adoptSonsByFather)
    node.id = nodeId
    Object.assign(node, extra || {})
    node.children = []
    nodeOfId.set(nodeId, m)
    holders.push(node)
    return node
  }
  filtered.forEach(m => {
    const hang = adoptHangSlots(m, id => ids.has(id))
    const plan = hang.plan
    const pos = { self: null, bio: null, rooms: new Map() }
    posOf.set(m.id, pos)
    hang.slots.forEach(s => {
      if (s.slot === 'self') {
        // 本房/主嗣父那份：兼祧且挂主嗣父时，这一份下面挂的就是主嗣父那一房的子嗣
        const roomForChildren = (plan.primary && isJiantiao(m)) ? (s.roomId || 0) : undefined
        const node = makeNode(m, 'm' + m.id, roomForChildren !== undefined ? { roomId: roomForChildren } : {})
        pos.self = node
        if (s.roomId > 0) pos.rooms.set(s.roomId, node)
        pending.push({ node, fatherId: s.fatherId, rel: s.rel, roomId: Number(m.lineage_adoption_id) || 0 })
      } else if (s.slot === 'bio') {
        // 生父支副本：这一份下面挂的是「本房/生父房」的子嗣（房号 0）
        const node = makeNode(m, `m${m.id}#out`, { roomId: 0, copyOf: 'm' + m.id })
        pos.bio = node
        pending.push({ node, fatherId: s.fatherId, rel: s.rel, roomId: Number(m.lineage_adoption_id) || 0 })
      } else {
        // 其余每位承嗣父房：这一份下面挂的是「那一房」的子嗣
        const rid = Number(s.roomId) || 0
        const node = makeNode(m, `m${m.id}#f${rid || ('x' + (s.idx || 0))}`, { roomId: rid, copyOf: 'm' + m.id })
        if (rid > 0) pos.rooms.set(rid, node)
        pending.push({ node, fatherId: s.fatherId, rel: s.rel, roomId: Number(m.lineage_adoption_id) || 0 })
      }
    })
  })
  pending.forEach(({ node, fatherId, rel, roomId }) => {
    const t = adoptHangTarget(fatherId, rel, posOf, byId, roomId)
    if (t && t !== node) t.children.push(node)
    else roots.push(node)
  })
  holders.forEach(n => n.children.sort(byRankThenIdNode))
  roots.sort((a, b) => (Number(nodeOfId.get(a.id)?.generation) || 0) - (Number(nodeOfId.get(b.id)?.generation) || 0) || byRankThenIdNode(a, b))
  // 兜底：数据成环 / 父位异常导致没挂上的那一份也别丢人 → 当根
  {
    const reach = new Set()
    const walk = (n) => { if (reach.has(n)) return; reach.add(n); (n.children || []).forEach(walk) }
    roots.forEach(walk)
    // 已知树遍历了哪些节点（根是节点对象本身）
    holders.forEach(n => { if (!reach.has(n)) { roots.push(n); walk(n) } })
  }
  return roots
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
    mode,   // 内纪/外纪：传代树选承嗣人时按世代收窄候选
    clan: { ming: name, tang: '', chain: '', yuanzu: '', shizu: '', qianzu: '', origin: '' },
    zibei,
    // 本谱成员索引：承嗣人下拉可跨房支选择（当前树只显示筛选后的成员）
    memberIndex: (members || []).map(m => ({
      id: 'm' + m.id,
      name: m.name || ((m.surname || '') + (m.given_name || '')),
      gen: Number.isFinite(Number(m.generation)) ? Math.trunc(Number(m.generation)) : null,
      f: Number(m.gender) === 2
    })),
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
  hasAdopt.value = (cachedMembers || []).some(m => Array.isArray(m.adoptions) && m.adoptions.length > 0)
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
        mother_name: sameTarget ? (src.mother_name || '') : '',
        kind,
        // 换承嗣人时，旧关系的嗣母/备注属于旧对象，清掉避免串到新关系
        note: sameTarget ? (src.note || '') : ''
      })
    } else {
      desired.push({
        id: 0, member_id: Number(current && current.id) || 0, father_id: fid,
        father_name: '', father_text: '', mother_id: 0, mother_name: '', kind, note: ''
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
    // 副本 id（m4#out / m4#f12）也指向同一成员：世代/排行规划按本人算，但 doSync 不会改副本本人
    const mm = MEMBER_NODE_RE.exec(n.id || '')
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
      const mm = MEMBER_NODE_RE.exec(c.id || '')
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
        if (desiredRoom !== null) ctx.roomId = desiredRoom

        if (exists) {
          // 「＋父母」新建的父亲：把母亲（父亲的第一位配偶）回填为该成员的生母，父母 id 都落全
          if (!parentIsFemale && newMemberIds.has(fatherId) && !Number(existing.get(memberId).mother_spouse_id)) {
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
                      mother_id: Number(a.mother_id) || 0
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
  gap: 12px;
  padding: 8px 16px;
  background: #fff;
  border-bottom: 1px solid #e6ddd0;
}
.hint { font-size: 13px; color: #6b5d4a; }
.adopt-legend { font-size: 12px; color: #8a7f6d; white-space: nowrap; }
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
