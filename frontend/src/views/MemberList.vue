<template>
  <div>
    <div class="toolbar">
      <el-input v-model="kw" placeholder="搜索姓名/字辈/籍贯" clearable class="search-input" />
      <el-select :model-value="branchCtx.current" clearable placeholder="按房支筛选" class="branch-filter" @change="onBranchChange">
        <el-option :value="0" label="宗谱（全部）" />
        <el-option v-for="b in flatBranchOptions" :key="b.id" :label="b.label" :value="b.id" />
      </el-select>
      <el-checkbox v-model="branchCtx.includeChildren">含下级</el-checkbox>
      <el-select v-model="genFilter" clearable placeholder="只看第几世" class="gen-filter">
        <el-option v-for="g in generationOptions" :key="g" :value="g" :label="`第${g}世`" />
      </el-select>
      <el-select v-model="wordFilter" clearable placeholder="只看字辈" class="word-filter">
        <el-option v-for="w in wordOptions" :key="w" :value="w" :label="`${w}字辈`" />
      </el-select>
      <el-button :type="onlyDeceased ? 'primary' : ''" @click="onlyDeceased = !onlyDeceased">只看已故</el-button>
      <el-button type="primary" @click="load">查询</el-button>
      <el-button v-if="canRollback()" @click="openExport">导出</el-button>
      <el-button v-if="canRollback()" @click="importVisible = true">导入</el-button>
      <el-button v-if="canEdit()" @click="openAdd">新增成员</el-button>
      <el-button v-if="canViewDNA()" @click="openExternalDNAMatch">DNA 认亲比对</el-button>
      <el-button @click="load" :icon="'Refresh'">刷新</el-button>
    </div>
    <div v-if="canEdit()" class="toolbar batch-deceased">
      <el-input-number v-model="beforeGen" :min="2" :max="99" size="small" style="width:110px" />
      <span>世之前全部已故（不含该世）</span>
      <el-button size="small" type="warning" plain :loading="batchBusy" @click="markBeforeGeneration">执行</el-button>
    </div>

    <div class="table-responsive">
    <!-- 虚拟滚动表格：只渲染「屏幕内 + 预加载」，其余行不挂在 DOM 上 -->
    <div class="table-wrap" ref="tableWrapRef" :style="{ height: tableH + 'px' }">
      <el-auto-resizer>
        <template #default="{ width }">
          <el-table-v2
            :columns="memberColumns"
            :data="shownMembers"
            :width="width"
            :height="tableH"
            :row-height="52"
            :header-height="46"
            :row-class-name="rowClassName"
            fixed />
        </template>
      </el-auto-resizer>
    </div>
    </div>


    <!-- 编辑/新增成员：与资料页共用同一个弹窗组件（MemberEditDialog），字段与校验只有一份 -->
    <MemberEditDialog
      v-model="editVisible"
      :member="editingMember"
      :members="members"
      :branches="branches"
      :family-surname="familySurname"
      :allow-foreign-surname="allowForeignSurname"
      :compound-surnames="compoundSurnames"
      @saved="onMemberSaved" />

    <!-- 生僻字查字面板 -->
    <HanziPicker v-model="hanziVisible" @pick="onHanziPick" />

    <!-- 新增成员后自动建号：初始密码弹窗 -->
    <AccountPwDialog v-model:visible="acctPw.visible" :name="acctPw.name" :password="acctPw.password" />

    <!-- DNA 认亲比对：手动输入外部编码，与族内已录入 DNA 的成员比对 -->
    <el-dialog v-model="extDnaVisible" title="DNA 认亲比对" width="720px">
      <el-form label-width="110px">
        <el-form-item label="父系（Y-DNA）">
          <el-input v-model="extDnaForm.haploid" placeholder="如 O-M175（父系单倍群编码）" clearable />
        </el-form-item>
        <el-form-item label="母系（线粒体）">
          <el-input v-model="extDnaForm.mito" placeholder="如 M7（母系线粒体编码）" clearable />
        </el-form-item>
        <el-form-item label="二倍体（STR）">
          <el-input v-model="extDnaForm.diploid" type="textarea" :rows="3" placeholder="粘贴 STR 位点串：位点名/数1/数2，用 - 分隔（如 D8S1179/12/14-D21S11/29/31）" />
        </el-form-item>
      </el-form>
      <div style="color:#909399;font-size:12px;margin-bottom:12px">用于外地人 / 被拐卖者回来认亲：手动输入检测报告编码，直接与族内已录入 DNA 的成员比对（不依赖任何成员的已填字段）。</div>

      <div v-if="extDnaLoading" style="text-align:center;padding:24px">比对中…</div>
      <div v-else-if="extDnaSearched">
        <div v-if="extDnaMatches.length" style="margin-bottom:8px;color:#666">共匹配 {{ extDnaTotal }} 项，按亲缘可能性排序：</div>
        <el-table :data="extDnaMatches" v-if="extDnaMatches.length" border>
          <el-table-column prop="name" label="成员" min-width="90" />
          <el-table-column prop="relation" label="关系" width="110" />
          <el-table-column prop="match_type" label="匹配方式" width="100">
            <template #default="s">{{ s.row.match_type === 'exact' ? '完全一致' : (s.row.match_type === 'lineage' ? '同支系' : '前缀同支') }}</template>
          </el-table-column>
          <el-table-column prop="code" label="DNA 编码" min-width="140" />
          <el-table-column prop="generation" label="世代" width="80">
            <template #default="s">{{ genLabel2(s.row) }}</template>
          </el-table-column>
          <el-table-column prop="score" label="评分" width="60" />
          <el-table-column label="操作" width="80" fixed="right">
            <template #default="s"><el-button size="small" text type="primary" @click="goMember(s.row.member_id)">详情</el-button></template>
          </el-table-column>
        </el-table>
        <div v-else style="color:#999;text-align:center;padding:16px">未找到 DNA 匹配的族人</div>
      </div>
      <template #footer>
        <el-button @click="extDnaVisible = false">关闭</el-button>
        <el-button type="primary" :loading="extDnaLoading" @click="runExternalDNAMatch">开始比对</el-button>
      </template>
    </el-dialog>

    <!-- 导出成员档案（Excel / CSV） -->
    <el-dialog v-model="exportVisible" title="导出成员档案" width="580px">
      <el-form label-width="92px">
        <el-form-item label="导出范围">
          <el-radio-group v-model="exportForm.scope" class="export-scope">
            <el-radio value="branch">当前房支：{{ currentBranchLabel }}</el-radio>
            <el-radio value="filter">当前筛选（房支 + 关键词「{{ kw || '无' }}」{{ genFilter ? ` + 第${genFilter}世` : '' }}{{ wordFilter ? ` + ${wordFilter}字辈` : '' }}{{ (genFilter || wordFilter) ? '，导出不含世/辈筛选' : '' }}）</el-radio>
            <el-radio value="filter">当前筛选（房支 + 关键词「{{ kw || '无' }}」{{ onlyDeceased ? '，导出不含「只看已故」筛选' : '' }}）</el-radio>
            <el-radio value="all">全部成员（不受房支限制）</el-radio>
          </el-radio-group>
        </el-form-item>
        <el-form-item label="文件格式">
          <el-radio-group v-model="exportForm.format">
            <el-radio value="xlsx">Excel（.xlsx）</el-radio>
            <el-radio value="csv">CSV（.csv，UTF-8 带 BOM）</el-radio>
          </el-radio-group>
        </el-form-item>
      </el-form>
      <el-alert type="info" :closable="false" show-icon>
        <template #title>导出说明</template>
        <ul class="export-tips">
          <li>列名为中文、带表头，包含成员全部档案字段（按当前账号权限隐藏无权字段）。</li>
          <li>公历日期统一为 <b>YYYY-MM-DD</b>（只知年份时写 YYYY）；农历日期在「出生/去世日期(农历)」列单独标注。</li>
          <li>本次预计导出 <b>{{ exportCount }}</b> 人；导出的文件可直接修改后再用「导入」回填。</li>
        </ul>
      </el-alert>
      <template #footer>
        <el-button @click="downloadTemplate">下载导入模板</el-button>
        <el-button @click="exportVisible = false">取消</el-button>
        <el-button type="primary" :loading="exporting" @click="doExport">导出</el-button>
      </template>
    </el-dialog>

    <!-- 导入成员档案（预览校验 → 事务写入） -->
    <MemberImportWizard v-model="importVisible" @imported="onImported" />
  </div>
</template>

<script setup>
import { ref, reactive, onMounted, onBeforeUnmount, computed, watch, nextTick, h, resolveComponent } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import api from '../api'
import { aiValidateSave, confirmSaveProblems, buildMemberText, localMemberProblems, mergeProblems } from '../utils/aiCheck'
import { canEdit, canViewDNA, canRollback } from '../utils/auth'
import { saveBlob, filenameFromDisposition } from '../utils/download'
import MemberImportWizard from '../components/MemberImportWizard.vue'
import { normalizeDeathFields, isDeathMark, formatBirth, formatDeath, preferSolarCalendar } from '../utils/dateFormat'
import { dateDisplayMode } from '../utils/dateDisplay'
import HanziPicker from '../components/HanziPicker.vue'
import AccountPwDialog from '../components/AccountPwDialog.vue'
import { genderText } from '../utils/gender'
import MemberEditDialog from '../components/MemberEditDialog.vue'
import { createMemberLabeler } from '../utils/memberLabel'
import { branchCtx, branchParams, setCurrent, loadBranches, buildFlatOptions } from '../utils/branchContext'
import { normalizeMemberGeneration } from '../utils/memberGeneration'
import { isRuzhui, ruzhuiSuspectIds } from '../utils/ruzhui'
import { isDeceased, isMarkerOnlyDeceased } from '../utils/deceased'

const router = useRouter()
const members = ref([])
const memberLabeler = computed(() => createMemberLabeler(members.value))
// 列表 cellRenderer 在 JS 里调用：不能直接用 computed 引用当函数，取 .value 后调用
const memberLabel = (m) => memberLabeler.value(m)
const familySurname = ref('')
// 外姓入谱开关（默认关）：开=成员姓氏可自由填写/修改
const allowForeignSurname = ref(false)
// 复姓表（后端下发，供新增/编辑弹窗本地检测）
const compoundSurnames = ref([])
const branches = ref([])
const flatBranchOptions = computed(() => buildFlatOptions())
// 「只看第几世 / 字辈」筛选：选项取自现有成员去重，与关键词、房支叠加；清空=全部
const genFilter = ref(null)
const wordFilter = ref('')
const generationOptions = computed(() =>
  [...new Set(members.value.map(m => Number(m.generation)).filter(g => g > 0))].sort((a, b) => a - b))
const wordOptions = computed(() => {
  const minGen = new Map()
  for (const m of members.value) {
    const w = String(m.generation_word || '').trim()
    if (!w) continue
    const g = Number(m.generation) || 9999
    if (!minGen.has(w) || g < minGen.get(w)) minGen.set(w, g)
  }
  return [...minGen.keys()].sort((a, b) => minGen.get(a) - minGen.get(b) || a.localeCompare(b, 'zh'))
})
// 「只看已故」快捷筛选：一键只看已故，再按取消；与关键词叠加
const onlyDeceased = ref(false)
// 关键词过滤（姓名/字/号/字辈/籍贯/现居地/曾用名）；「当前筛选」导出用的就是这份结果
// （导出接口只认关键词，世/辈筛选不进导出，见 exportCount 说明）
const shownMembers = computed(() => {
  const q = (kw.value || '').trim()
  return members.value.filter(m => {
    if (genFilter.value && Number(m.generation) !== genFilter.value) return false
    if (wordFilter.value && String(m.generation_word || '').trim() !== wordFilter.value) return false
    if (!q) return true
    return [
      m.name, m.zi, m.hao, m.generation_word, m.native_place, m.current_place, m.former_name
    ].some(v => String(v || '').includes(q))
  })
})
// 疑似入赘（赘婿）未标入赘：男 + 无生父 + 子女母亲为本谱女性 + clan_type 未标入赘（见 utils/ruzhui.js）
const ruzhuiSuspectSet = computed(() => ruzhuiSuspectIds(members.value))
// ===== 虚拟表格的列定义 =====
// 只渲染可视区 + 上下预加载的行（TableV2 内部按需挂载/卸载），500 人也不会一次渲染整张表。
function rowClassName({ rowIndex }) { return rowIndex % 2 ? 'm-row m-row--stripe' : 'm-row' }
// 卒年显示：有具体日期显示日期；年号是去世标记（已故/已逝/失考/不详…）原样显示；
// 两者都没有才是「在世」——否则填了「失考」的人会被当成活人显示。
function deathLabel(r) {
  const mode = dateDisplayMode.value
  // 去世标记优先：库里可能同时留着旧日期（历史数据），有标记就按标记算
  if (mode === 'auto') {
    const era = String(r.death_era || '').trim()
    if (isDeathMark(era)) return era
    // auto 且该侧记录为公历：保持原来的公历日期列（与个人记录历法一致）
    if (preferSolarCalendar(r.death_calendar)) return r.death_gregorian || '在世'
    const t = formatDeath(r)
    return t ? t.replace(/^卒於/, '') : '在世'
  }
  const t = formatDeath(r)
  return t ? t.replace(/^卒於/, '') : '在世'
}

// 生年列：auto 按该人记录历法（公历记录保持原来的公历年；农历/空按农历）；
// solar/lunar 分别全站统一公历/农历口径（与详情/谱书一致）。
function birthLabel(r) {
  if (dateDisplayMode.value === 'auto' && preferSolarCalendar(r.birth_calendar)) return r.birth_gregorian
  const t = formatBirth(r)
  return t === '生年未詳' ? '' : t.replace(/^生於/, '')
}

function dateColTitle(base) {
  const mode = dateDisplayMode.value
  if (mode === 'lunar') return base + '(农历)'
  if (mode === 'solar') return base + '(公历)'
  return base
}

function cellSpan(text, cls) { return h('span', { class: cls || 'c-ellipsis' }, text == null || text === '' ? '—' : String(text)) }
const memberColumns = computed(() => {
  const cols = [
    { key: 'portrait', title: '头像', width: 64, align: 'center', cellRenderer: ({ rowData }) => h('div', { class: 'c-avatar' },
      rowData.portrait
        ? h(resolveComponent('el-avatar'), { src: rowData.portrait, size: 36, shape: 'square' })
        : h(resolveComponent('el-avatar'), { size: 36, shape: 'square', style: 'background:#d9cbb6;color:#8c5a3c;font-size:14px' },
            () => String(rowData.name || rowData.surname || '').charAt(0))) },
    { key: 'name', title: '姓名', width: 110, cellRenderer: ({ rowData }) => h('span', { class: 'c-name-wrap' }, [
      h('span', { class: 'c-name', title: memberLabel(rowData), onClick: () => goMember(rowData.id) },
        rowData.name || ((rowData.surname || '') + (rowData.given_name || ''))),
      ...(isRuzhui(rowData)
        ? [h('span', { class: 'c-ruzhui', title: '入赘/赘婿（宗法=入赘）' }, '赘婿')]
        : (ruzhuiSuspectSet.value.has(Number(rowData.id))
          ? [h('span', { class: 'c-ruzhui c-ruzhui-suspect', title: '疑似入赘（赘婿）：无生父、子女母亲为本谱女性，宗法未标「入赘」；点编辑可一键标记' }, '疑赘婿')]
          : []))
    ]) },
    { key: 'generation', title: '世代', width: 92, cellRenderer: ({ rowData }) => cellSpan(genLabel2(rowData)) },
    { key: 'generation_word', title: '字辈', width: 76, cellRenderer: ({ rowData }) => cellSpan(rowData.generation_word) },
    { key: 'zi', title: '字', width: 84, cellRenderer: ({ rowData }) => cellSpan(rowData.zi) },
    { key: 'hao', title: '号', width: 84, cellRenderer: ({ rowData }) => cellSpan(rowData.hao) },
    { key: 'branch', title: '房支', width: 108, cellRenderer: ({ rowData }) => cellSpan(branchName(rowData.branch_id) || rowData.branch) },
    { key: 'gender', title: '性别', width: 64, align: 'center', cellRenderer: ({ rowData }) => cellSpan(genderText(rowData.gender)) },
    { key: 'clan_type', title: '宗法', width: 76, cellRenderer: ({ rowData }) => cellSpan(rowData.clan_type) },
    { key: 'record_type', title: '类型', width: 76, cellRenderer: ({ rowData }) => cellSpan(rowData.record_type) },
    { key: 'parents', title: '父母', width: 150, cellRenderer: ({ rowData }) => {
        const parts = []
        if (rowData.father_id) parts.push(h('span', { class: 'parent-link', onClick: () => goMember(rowData.father_id) }, '父:' + getMemberName(rowData.father_id)))
        if (rowData.father_id && rowData.mother_id) parts.push(h('span', null, ' / '))
        if (rowData.mother_id) parts.push(h('span', { class: 'parent-link', onClick: () => goMember(rowData.mother_id) }, '母:' + getMemberName(rowData.mother_id)))
        return parts.length ? h('span', { class: 'c-parents' }, parts) : cellSpan('—')
      } },
    { key: 'birth_gregorian', title: dateColTitle('生年'), width: dateDisplayMode.value === 'auto' ? 116 : 150, cellRenderer: ({ rowData }) => cellSpan(birthLabel(rowData)) },
    { key: 'death_gregorian', title: dateColTitle('卒年'), width: dateDisplayMode.value === 'auto' ? 116 : 150, cellRenderer: ({ rowData }) => cellSpan(deathLabel(rowData)) },
    { key: 'native_place', title: '籍贯', width: 130, cellRenderer: ({ rowData }) => cellSpan(rowData.native_place) },
    { key: 'current_place', title: '现居地', width: 130, cellRenderer: ({ rowData }) => cellSpan(rowData.current_place) },
  ]
  if (canEdit()) {
    cols.push({ key: 'ops', title: '操作', width: 232, fixed: 'right', align: 'center', cellRenderer: ({ rowData }) => h('div', { class: 'c-ops' }, [
      h(resolveComponent('el-button'), { size: 'small', onClick: () => goMember(rowData.id) }, () => '详情'),
      h(resolveComponent('el-button'), { size: 'small', type: 'warning', plain: true, onClick: () => toggleDeceased(rowData) }, () => isDeceased(rowData) ? '撤销已故' : '设已故'),
      h(resolveComponent('el-button'), { size: 'small', type: 'primary', onClick: () => openEdit(rowData) }, () => '编辑'),
      h(resolveComponent('el-button'), { size: 'small', type: 'danger', onClick: () => del(rowData) }, () => '删除'),
    ]) })
  } else {
    cols.push({ key: 'ops', title: '操作', width: 90, fixed: 'right', align: 'center', cellRenderer: ({ rowData }) => h('div', { class: 'c-ops' },
      h(resolveComponent('el-button'), { size: 'small', onClick: () => goMember(rowData.id) }, () => '详情')) })
  }
  return cols
})

// ===== 表格高度自适应 =====
// 原来写死 calc(100vh - 250px)：页面顶部高度一变就不准，窗口矮时表底离屏幕底部差一大截。
// 改成实测「表格容器顶边 → 视口底部」的距离，窗口/侧栏尺寸变化时重算。
const tableWrapRef = ref(null)
const tableH = ref(600)
function fitTableHeight() {
  const el = tableWrapRef.value
  if (!el) return
  const top = el.getBoundingClientRect().top
  tableH.value = Math.max(320, Math.round(window.innerHeight - top - 16))
}
function onWinResize() { fitTableHeight() }
let fitObserver = null

function onBranchChange(v) { setCurrent(v == null ? 0 : v) }
const acctPw = ref({ visible: false, name: '', password: '' })
const branchFilter = ref(null)
const kw = ref('')
const editVisible = ref(false)
const editForm = reactive({})
const saving = ref(false)
const clanTypes = ['本生', '嗣子', '兼祧', '入赘', '养子', '出继外姓']

// 生僻字查字面板
const hanziVisible = ref(false)
const hanziTarget = ref('given_name')
function openHanzi(field) {
  hanziTarget.value = field
  hanziVisible.value = true
}
function onHanziPick(ch) {
  const k = hanziTarget.value
  if (!k) return
  editForm[k] = (editForm[k] || '') + ch
}

const fatherCandidates = computed(() => {
  if (editForm.record_type === '外纪') {
    return members.value.filter(m => m.gender === 1)
  }
  return members.value.filter(m => m.gender === 1 && m.generation === editForm.generation - 1)
})
const motherCandidates = computed(() => {
  if (editForm.record_type === '外纪') {
    return members.value.filter(m => m.gender === 2)
  }
  return members.value.filter(m => m.gender === 2 && m.generation === editForm.generation - 1)
})

function genLabel2(m) {
  if (m.record_type === '外纪') {
    const waiji = members.value.filter(x => x.record_type === '外纪')
    if (waiji.length > 0) {
      const minGen = Math.min(...waiji.map(x => x.generation))
      return `外纪${m.generation - minGen + 1}世`
    }
    return `外纪${m.generation + 1}世`
  }
  return `第${m.generation}世`
}

const waijiGenLabel = computed(() => {
  if (!editForm.generation) return '—'
  const waiji = members.value.filter(x => x.record_type === '外纪')
  if (waiji.length === 0) return `外纪${editForm.generation + 1}世`
  const base = Math.min(...waiji.map(x => x.generation))
  return `外纪${editForm.generation - base + 1}世`
})

const sonCandidates = computed(() => {
  // 外纪：儿子候选为所有成员（不限性别，因为女儿也可能是后代）
  return members.value.filter(m => m.id !== editForm.id)
})

const sonPositionText = computed(() => {
  if (!editForm.son_id) return ''
  const son = members.value.find(m => m.id === editForm.son_id)
  if (!son) return ''
  return `保存后 ${son.name || (son.surname||'')+(son.given_name||'')} 的生父将自动设为当前成员`
})

function onFatherChange(fid) {
  if (!fid) {
    if (editForm.record_type === '外纪') {
      editForm.generation = 0
    }
    return
  }
  const father = members.value.find(m => m.id === fid)
  // 选了生父：拉他的配偶作为生母候选，并默认选正配
  loadFatherSpouses(fid).then(list => {
    if (!editForm.mother_id) {
      const main = list.find(x => x.type === '正配') || list[0]
      if (main) editForm.mother_id = main.id
    }
  })
  if (father) {
    // 世代防御：父世代缺失/NaN 时绝不产出 NaN（NaN→JSON null→后端 0，会把成员写成 0 世）
    const fg = Number(father.generation)
    if (Number.isFinite(fg) && (editForm.record_type === '外纪' || fg > 0)) {
      editForm.generation = Math.max(editForm.record_type === '外纪' ? 0 : 1, Math.trunc(fg) + 1)
    }
  }
}

function onSonChange(sid) {
  if (!sid) {
    if (editForm.record_type === '外纪') {
      editForm.generation = 0
    }
    return
  }
  const son = members.value.find(m => m.id === sid)
  if (son) {
    const sg = Number(son.generation)
    if (Number.isFinite(sg)) {
      editForm.generation = editForm.record_type === '外纪'
        ? Math.max(0, Math.trunc(sg) - 1)
        : Math.max(1, Math.trunc(sg) - 1)
    }
  }
}

function onRecordTypeChange(val) {
  if (val === '外纪') {
    editForm.father_id = 0
    editForm.son_id = 0
    editForm.generation = 0
  } else {
    editForm.father_id = 0
    editForm.son_id = 0
    editForm.generation = null
  }
}

function getMemberName(id) {
  if (!id) return '—'
  const p = members.value.find(m => m.id === id)
  return p ? (p.name || p.surname + p.given_name) : `ID:${id}`
}

function goMember(id) {
  if (id) router.push(`/member/${id}`)
}

function branchName(id) {
  const b = branches.value.find(x => x.id === id)
  return b ? b.name : ''
}

async function load() {
  const { data } = await api.get('/members', { params: branchParams() })
  members.value = data
  try {
    const { data: fsData } = await api.get('/settings/family-surname')
    familySurname.value = fsData.family_surname || ''
    allowForeignSurname.value = !!fsData.allow_foreign_surname
    compoundSurnames.value = fsData.compound_surnames || []
  } catch (e) { /* ignore */ }
  try {
    const { data: bData } = await api.get('/branches')
    branches.value = bData || []
  } catch (e) { /* ignore */ }
}

function openAdd() {
  // 新增也走同一个公共弹窗：不传成员 = 新增
  editingMember.value = { surname: familySurname.value, gender: 1, record_type: '内纪', clan_type: '本生', birth_calendar: 'solar' }
  editVisible.value = true
}

function doOpenAdd() {
  Object.keys(editForm).forEach(k => delete editForm[k])
  editForm.surname = familySurname.value
  editForm.given_name = ''
  editForm.generation = null
  editForm.gender = 1
  editForm.record_type = '内纪'
  editForm.clan_type = '本生'
  editForm.father_id = null
  editForm.mother_id = null
  editForm.branch_id = 0
  editForm.birth_calendar = 'solar'
  editForm.birth_date = ''
  editForm.birth_gregorian = ''
  editForm.birth_lunar = ''
  editForm.birth_father_text = ''
  editForm.adoptions = []
  editVisible.value = true
}

// 过继/收养说明气泡：点「?」打开/关闭；点页面其它地方也会关闭
const adoptTipVisible = ref(false)
const adoptTipHtml = '<div>每行是「父母」一对：<b>生父/生母</b>、<b>嗣父/嗣母</b>、<b>养父/养母</b>。父与母都从本族成员里选。</div><div style="margin-top:6px"><b>外族人是生父</b>：生父不在本谱时，把姓名填在生父框右边的输入框里。</div><div style="margin-top:6px">兼祧＝加多条「嗣父」；生父在本谱＝出继（生父侧）/ 入继（嗣父侧）；生父在谱外＝收养。</div><div style="margin-top:6px;color:#999">点问号打开；再点问号或点页面其它地方关闭。</div>'
const adoptQRef = ref(null)
function toggleAdoptTip() {
  adoptTipVisible.value = !adoptTipVisible.value
}
function onDocClickForTip(e) {
  if (!adoptTipVisible.value) return
  const el = adoptQRef.value
  if (el && (el === e.target || el.contains(e.target))) return
  adoptTipVisible.value = false
}
onMounted(() => document.addEventListener('click', onDocClickForTip))
onBeforeUnmount(() => document.removeEventListener('click', onDocClickForTip))
onBeforeUnmount(() => {
  window.removeEventListener('resize', onWinResize)
  if (fitObserver) { fitObserver.disconnect(); fitObserver = null }
})

// 选父后拉他的配偶，作为「母」下拉的候选（并默认选正配）
const fatherSpouseCache = ref({})
async function loadFatherSpouses(fid) {
  if (!fid) return []
  if (!fatherSpouseCache.value[fid]) {
    try {
      const { data } = await api.get(`/members/${fid}/spouses`)
      fatherSpouseCache.value[fid] = data || []
    } catch (e) {
      fatherSpouseCache.value[fid] = []
    }
  }
  return fatherSpouseCache.value[fid]
}
async function onAdoptFatherChange(a) {
  a.mother_id = null
  const list = await loadFatherSpouses(a.father_id)
  const main = list.find(x => x.type === '正配') || list[0]
  if (main) a.mother_id = main.id
  syncClanTypeByAdoption()
}


// 嗣父/养父选了人 → 宗法自动跟着变：嗣父 ≥2 条＝兼祧；＝1 条＝嗣子；有养父＝养子
function syncClanTypeByAdoption() {
  const rows = editForm.adoptions || []
  const fosterCount = rows.filter(a => a.kind === '嗣父' && (a.father_id || String(a.father_text || '').trim())).length
  const hasRaise = rows.some(a => a.kind === '养父' && (a.father_id || String(a.father_text || '').trim()))
  if (fosterCount >= 2) editForm.clan_type = '兼祧'
  else if (fosterCount === 1) editForm.clan_type = '嗣子'
  else if (hasRaise) editForm.clan_type = '养子'
  // 行删光了：如果当前宗法是自动设上去的，回退成「本生」
  else if (['嗣子', '养子', '兼祧'].includes(editForm.clan_type)) editForm.clan_type = '本生'
}
function removeAdoption(i) {
  editForm.adoptions.splice(i, 1)
  syncClanTypeByAdoption()
}

function addAdoption() {
  if (!Array.isArray(editForm.adoptions)) editForm.adoptions = []
  editForm.adoptions.push({ father_id: null, mother_id: null, father_text: '', kind: '嗣父', note: '' })
}

// 编辑统一走「成员资料页」那一个编辑弹窗（那里有生年/卒年、房支、DNA 等全部字段）。
// 列表里原来另有一个精简版弹窗，字段不全 → 两处不一致，属主 2026-11-07 要求合并。
// 传给公共弹窗的成员对象（null=新增）
const editingMember = ref(null)
function onMemberSaved() { load() }

function openEdit(row) {
  editingMember.value = JSON.parse(JSON.stringify(row || {}))
  editVisible.value = true
  return
}

function _legacyOpenEdit(row) {
  // 先清空再赋值：birth_date 是纯 UI 字段，接口不返回（后端 Member 结构里没有它），
  // 不清就会把"上一个成员的出生日期"带到这个成员身上（表现为后续成员都带着同一个生日）。
  Object.keys(editForm).forEach(k => delete editForm[k])
  Object.assign(editForm, JSON.parse(JSON.stringify(row)))
  if (!editForm.surname) editForm.surname = familySurname.value
  editForm.birth_calendar = editForm.birth_calendar || 'solar'
  editForm.birth_date = editForm.birth_gregorian || ''   // 只用成员自己的生年，不回退到残留值
  // 去世但卒年不详（已故/失考/不详…）：库里放在 death_era，卒年框是空的，
  // 用户看到的却是「留空=在世」。这里把标记词回显到卒年框，
  // 保存时 normalizeDeathFields 会再把它转回 death_era，不会丢。
  if (!editForm.death_gregorian && isDeathMark(String(editForm.death_era || ''))) {
    editForm.death_gregorian = String(editForm.death_era || '').trim()
  }
  editForm.adoptions = JSON.parse(JSON.stringify(row.adoptions || []))
  // 0 不是有效 id：转成 null，选择框才会显示灰色「父 / 母」占位
  editForm.father_id = editForm.father_id || null
  editForm.mother_id = editForm.mother_id || null
  editForm.mother_spouse_id = editForm.mother_spouse_id || null
  editForm.adoptions.forEach(a => { a.father_id = a.father_id || null; a.mother_id = a.mother_id || null })
  editVisible.value = true
}

function onCalendarChange() {
  // 切换历法时清空已转换的日期，等待用户重新输入并触发 convertDate
  editForm.birth_date = ''
  editForm.birth_gregorian = ''
  editForm.birth_lunar = ''
  editForm.birth_ganzhi = ''
  editForm.birth_era = ''
}

async function convertDate() {
  const d = (editForm.birth_date || '').trim()
  if (!d) {
    editForm.birth_gregorian = ''
    editForm.birth_lunar = ''
    editForm.birth_ganzhi = ''
    editForm.birth_era = ''
    return
  }
  // 只填年份（YYYY）→ 直接存年份，不转换月日
  const mYear = d.match(/^(\d{4})$/)
  if (mYear) {
    editForm.birth_gregorian = mYear[1]
    editForm.birth_lunar = ''
    editForm.birth_ganzhi = ''
    editForm.birth_era = ''
    return
  }
  const m = d.match(/^(\d{4})-(\d{2})-(\d{2})$/); if (!m) return
  if (editForm.birth_calendar === 'lunar') {
    // 农历 → 公历
    const { data } = await api.get(`/lunar/to-solar?y=${m[1]}&m=${m[2]}&d=${m[3]}`)
    editForm.birth_gregorian = data.gregorian
    editForm.birth_lunar = data.lunar
    editForm.birth_ganzhi = data.ganzhi
    editForm.birth_era = data.era + data.eraYear
    ElMessage.success(`公历：${data.gregorian}，${data.lunar}`)
  } else {
    // 公历 → 农历
    const { data } = await api.get(`/lunar/convert?y=${m[1]}&m=${m[2]}&d=${m[3]}`)
    editForm.birth_gregorian = d
    editForm.birth_lunar = data.lunar
    editForm.birth_ganzhi = data.ganzhi
    editForm.birth_era = data.era + data.eraYear
    ElMessage.success(`农历：${data.lunar}`)
  }
}

async function saveMember() {
  if (saving.value) return
  await convertDate()  // 确保转换已执行
  const payload = { ...editForm }
  // biography 是展示用的条目聚合文本；members.biography 原值在 biography_raw，编辑时原样回写
  if (Object.prototype.hasOwnProperty.call(editForm, 'biography_raw')) payload.biography = editForm.biography_raw || ''
  delete payload.biography_raw
  // 选择框空着是 null，提交前统一回 0
  ;['father_id', 'mother_id', 'mother_spouse_id', 'son_id'].forEach(k => { if (!payload[k]) payload[k] = 0 })
  if (Array.isArray(payload.adoptions)) {
    payload.adoptions = payload.adoptions.map(a => ({ ...a, father_id: a.father_id || 0, mother_id: a.mother_id || 0 }))
  }
  payload.name = (payload.surname || '') + (payload.given_name || '')
  // 房支规范化：未选择时清空 branch_id 与 branch 文本（避免旧文本被后端重新匹配）
  payload.branch_id = payload.branch_id || 0
  if (!payload.branch_id) payload.branch = ''
  // 卒年规范化：留空=在世；"已逝"等标记转存 death_era
  normalizeDeathFields(payload)
  // 世代防御（提交前）：内纪必须 ≥1 的整数；NaN/''/0 → 编辑保留原值 / 新增拦住并提示
  const genCheck = normalizeMemberGeneration(payload, { old: (members.value || []).find(x => Number(x.id) === Number(editForm.id)) || null })
  if (genCheck.blocked) { ElMessage.warning(genCheck.message); return }
  if (genCheck.message) ElMessage.warning(genCheck.message)
  delete payload.birth_date

  // 新增成员：保存前校验（编辑不校验）
  if (!editForm.id) {
    saving.value = true
    try {
      const local = localMemberProblems(editForm, members.value)
      const ai = await aiValidateSave(buildMemberText(editForm))
      const problems = mergeProblems(local, ai)
      if (problems.length) {
        const goAhead = await confirmSaveProblems(problems)
        if (!goAhead) return // 去修改：留在弹窗，不保存
      }
    } finally {
      saving.value = false
    }
  }

  saving.value = true
  let r
  try {
    if (editForm.id) {
      r = await api.put(`/members/${editForm.id}`, payload)
    } else {
      r = await api.post('/members', payload)
    }
    if (r.data && r.data.draft) { editVisible.value = false; ElMessage.success(r.data.message || '已提交审核'); return }
  } catch (e) {
    const msg = e?.response?.data?.error || e.message || '保存失败'
    ElMessage.error('保存失败：' + msg)
    return
  } finally {
    saving.value = false
  }
  editVisible.value = false
  if (r?.data?.account_password) {
    acctPw.value = { visible: true, name: r.data.name || editForm.name || '', password: r.data.account_password }
  } else {
    ElMessage.success('已保存')
  }
  load()
}

async function del(row) {
  await ElMessageBox.confirm(`确定删除「${row.name}」？`, '提示', { type: 'warning' })
  let r
  try {
    r = await api.delete(`/members/${row.id}`)
  } catch (e) {
    const msg = e?.response?.data?.error || e.message || '删除失败'
    ElMessage.error('删除失败：' + msg)
    return
  }
  if (r.data && r.data.draft) { ElMessage.success(r.data.message || '已提交审核'); return }
  ElMessage.success('已删除')
  load()
}

// 设已故 / 撤销已故（点错恢复在世）：只撤销标记型，有具体去世日期的去编辑里改
async function toggleDeceased(row) {
  if (isDeceased(row)) {
    if (!isMarkerOnlyDeceased(row)) { ElMessage.warning('有具体去世日期/标记，不能直接撤销，请在编辑里修改'); return }
    try {
      await ElMessageBox.confirm(`确定撤销「${row.name}」的已故标记，恢复在世？`, '撤销已故', { type: 'warning' })
    } catch { return }
    try {
      const { data } = await api.post(`/members/${row.id}/unmark-deceased`)
      ElMessage.success(data.updated ? '已撤销已故，恢复在世' : '未改动')
      load()
    } catch (e) { ElMessage.error('操作失败：' + (e?.response?.data?.error || e.message)) }
    return
  }
  try {
    await ElMessageBox.confirm(`确定把「${row.name}」设为已故（卒年不详）？已有具体卒年的不会被覆盖。`, '设为已故', { type: 'warning' })
  } catch { return }
  try {
    const { data } = await api.post(`/members/${row.id}/mark-deceased`)
    ElMessage.success(data.updated ? '已设为已故' : '已是已故，未改动')
    load()
  } catch (e) { ElMessage.error('操作失败：' + (e?.response?.data?.error || e.message)) }
}
// 批量：N 世之前（世代数 < N，不含 N 世）全部已故，先 dry-run 计数确认
const beforeGen = ref(18)
const batchBusy = ref(false)
async function markBeforeGeneration() {
  const n = Number(beforeGen.value)
  if (!Number.isInteger(n) || n < 2) { ElMessage.warning('请输入 ≥2 的世代数'); return }
  batchBusy.value = true
  try {
    const { data: dry } = await api.post('/members/mark-deceased-before-generation', { generation: n, dry_run: true })
    await ElMessageBox.confirm(
      `将把第 ${n} 世之前（世代数 < ${n}，不含第 ${n} 世）设为已故（卒年不详，房支理事仅处理本房支）：成员 ${dry.members_updated} 人、配偶 ${dry.spouses_updated} 人将被设置；已故跳过成员 ${dry.members_skipped} 人、配偶 ${dry.spouses_skipped} 人（已有卒年不覆盖）${dry.excluded ? `；其他房支对应记录 ${dry.excluded} 人不会设置` : ''}。确定执行？`,
      '批量设为已故', { type: 'warning', confirmButtonText: '确定执行' })
    const { data } = await api.post('/members/mark-deceased-before-generation', { generation: n, dry_run: false })
    ElMessage.success(`已设置：成员 ${data.members_updated} 人、配偶 ${data.spouses_updated} 人；跳过 ${data.skipped} 人${data.excluded ? `；其他房支未处理 ${data.excluded} 人` : ''}`)
    load()
  } catch (e) {
    if (e !== 'cancel' && e !== 'close') ElMessage.error('操作失败：' + (e?.response?.data?.error || e.message))
  } finally { batchBusy.value = false }
}

// DNA 认亲比对（手动输入外部编码，全库匹配）
const extDnaVisible = ref(false)
const extDnaLoading = ref(false)
const extDnaSearched = ref(false)
const extDnaForm = reactive({ haploid: '', mito: '', diploid: '' })
const extDnaMatches = ref([])
const extDnaTotal = ref(0)

function openExternalDNAMatch() {
  extDnaForm.haploid = ''
  extDnaForm.mito = ''
  extDnaForm.diploid = ''
  extDnaMatches.value = []
  extDnaTotal.value = 0
  extDnaSearched.value = false
  extDnaVisible.value = true
}

async function runExternalDNAMatch() {
  const h = (extDnaForm.haploid || '').trim()
  const m = (extDnaForm.mito || '').trim()
  const d = (extDnaForm.diploid || '').trim()
  if (!h && !m && !d) { ElMessage.warning('请至少输入一项 DNA 编码'); return }
  extDnaLoading.value = true
  try {
    const { data } = await api.post('/members/dna-match-external', { haploid: h, mito: m, diploid: d })
    extDnaMatches.value = data.matches || []
    extDnaTotal.value = data.total || 0
    extDnaSearched.value = true
  } catch (e) {
    ElMessage.error(e.response?.data?.error || '比对失败')
  } finally {
    extDnaLoading.value = false
  }
}

// ===== 导出成员档案 =====
const exportVisible = ref(false)
const exporting = ref(false)
const exportForm = reactive({ scope: 'branch', format: 'xlsx' })
const importVisible = ref(false)
const currentBranchLabel = computed(() => {
  if (!branchCtx.current) return '宗谱（全部）'
  const hit = flatBranchOptions.value.find(o => o.id === branchCtx.current)
  return hit ? hit.label : '当前房支'
})
const exportCount = computed(() => {
  if (exportForm.scope === 'all') return members.value.length
  if (exportForm.scope === 'filter') {
    if (!genFilter.value && !wordFilter.value) return shownMembers.value.length
    // 导出接口只认房支+关键词，世/辈筛选不进导出：计数按导出实际口径算
    const q = (kw.value || '').trim()
    if (!q) return members.value.length
    return members.value.filter(m => [
      m.name, m.zi, m.hao, m.generation_word, m.native_place, m.current_place, m.former_name
    ].some(v => String(v || '').includes(q))).length
  }
  return members.value.length
})

function openExport() {
  exportForm.scope = 'branch'
  exportForm.format = 'xlsx'
  exportVisible.value = true
}

async function doExport() {
  exporting.value = true
  try {
    const params = { format: exportForm.format, scope: exportForm.scope === 'all' ? 'all' : 'branch' }
    if (exportForm.scope === 'filter') params.kw = (kw.value || '').trim()
    const { data, headers } = await api.get('/members/export', {
      params,
      responseType: 'blob',
      timeout: 180000
    })
    const fallback = `成员档案-${new Date().toISOString().slice(0, 10)}.${exportForm.format}`
    saveBlob(data, filenameFromDisposition(headers['content-disposition'], fallback))
    ElMessage.success(`已导出 ${exportForm.format.toUpperCase()} 文件`)
    exportVisible.value = false
  } catch (e) {
    ElMessage.error('导出失败：' + (e?.response?.data?.error || e.message || '未知错误'))
  } finally {
    exporting.value = false
  }
}

async function downloadTemplate() {
  try {
    const { data, headers } = await api.get('/members/import/template', {
      params: { format: exportForm.format },
      responseType: 'blob',
      timeout: 60000
    })
    const fallback = exportForm.format === 'csv' ? '成员导入模板.csv' : '成员导入模板.xlsx'
    saveBlob(data, filenameFromDisposition(headers['content-disposition'], fallback))
  } catch (e) {
    ElMessage.error('下载模板失败：' + (e.message || ''))
  }
}

function onImported() {
  load()
}

onMounted(() => {
  loadBranches(); load()
  nextTick(fitTableHeight)
  window.addEventListener('resize', onWinResize)
  if (typeof ResizeObserver !== 'undefined' && tableWrapRef.value) {
    fitObserver = new ResizeObserver(() => fitTableHeight())
    fitObserver.observe(document.body)
  }
})
</script>

<style scoped>
.toolbar { display: flex; gap: 8px; margin-bottom: 12px; flex-wrap: wrap; align-items: center; }
.batch-deceased { color: #7a6a52; font-size: 13px; }
.parent-link { color: #3a3226; cursor: pointer; text-decoration: underline; text-decoration-style: dotted; font-size: 12px; }
.parent-link:hover { color: #8c5a3c; }
.table-responsive { overflow-x: auto; -webkit-overflow-scrolling: touch; }
.search-input { max-width: 240px; width: 100%; }
.branch-filter { width: 160px; }
.gen-filter { width: 130px; }
.word-filter { width: 130px; }
.hz-inline { display: flex; align-items: center; gap: 4px; width: 100%; }
.export-scope { display: flex; flex-direction: column; align-items: flex-start; gap: 6px; }
.export-tips { margin: 4px 0 0; padding-left: 18px; line-height: 1.8; font-size: 13px; }
</style>

<style scoped>
.adopt-label { display: inline-flex; align-items: center; gap: 4px; }
.adopt-q {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 18px;
  height: 18px;
  border-radius: 50%;
  border: 1px solid #c3bba9;
  color: #8a7f6d;
  font-size: 12px;
  line-height: 1;
  cursor: pointer;
  user-select: none;
}
.adopt-q:hover { background: #f0ebe0; color: #6b6152; }
</style>

<style scoped>
/* 虚拟表格：撑满可用高度，表头固定，单元格不换行 */
.table-wrap { min-height: 320px; width: 100%; }
.table-wrap :deep(.el-table-v2) { border: 1px solid var(--el-border-color-lighter); border-radius: 4px; }
.table-wrap :deep(.el-table-v2__row) { border-bottom: 1px solid var(--el-border-color-lighter); }
.table-wrap :deep(.m-row--stripe) { background: var(--el-fill-color-lighter); }
.table-wrap :deep(.el-table-v2__header-row) { background: var(--el-fill-color-light); font-weight: 600; }
.table-wrap :deep(.c-ellipsis) { display: block; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.table-wrap :deep(.c-name) { cursor: pointer; color: var(--el-color-primary); }
.table-wrap :deep(.c-name:hover) { text-decoration: underline; }
.table-wrap :deep(.c-ruzhui) { display: inline-block; margin-left: 4px; padding: 0 4px; border-radius: 3px; font-size: 11px; line-height: 16px; color: #fff; background: #b88230; vertical-align: middle; }
.table-wrap :deep(.c-ruzhui-suspect) { color: #b88230; background: #fdf6ec; border: 1px solid #f3d19e; }
.table-wrap :deep(.c-parents) { display: block; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.table-wrap :deep(.c-ops) { display: flex; gap: 4px; justify-content: center; }
.table-wrap :deep(.c-avatar) { display: flex; justify-content: center; }
</style>
