<template>
  <el-dialog
    :model-value="modelValue"
    title="导入成员档案（Excel / CSV）"
    width="920px"
    top="4vh"
    :close-on-click-modal="false"
    @update:model-value="onVisible"
    @closed="reset"
  >
    <el-steps :active="step" simple class="io-steps">
      <el-step title="选择文件" />
      <el-step title="预览校验" />
      <el-step title="导入结果" />
    </el-steps>

    <!-- 第 1 步：选择文件 -->
    <div v-if="step === 0" class="io-body">
      <el-upload
        drag
        :auto-upload="false"
        :limit="1"
        :file-list="fileList"
        accept=".xlsx,.csv,.txt"
        :on-change="onFileChange"
        :on-exceed="onExceed"
        :on-remove="onFileRemove"
      >
        <div class="upload-inner">
          <div class="upload-icon">📄</div>
          <div>把 Excel / CSV 文件拖到这里，或<em>点击选择文件</em></div>
          <div class="upload-tip">支持 .xlsx / .csv；CSV 支持 UTF-8 与 GBK（Windows Excel 另存）编码</div>
        </div>
      </el-upload>

      <el-alert type="info" :closable="false" show-icon class="io-alert">
        <template #title>导入规则（重要）</template>
        <ul class="rule-list">
          <li>必填列：<b>姓名</b>（也可用「姓」+「名」两列）；其余列留空即不填。</li>
          <li>日期统一写 <b>YYYY-MM-DD</b>（只知年份可写 YYYY）；农历日期写在「出生/去世日期(农历)」列，原样保留。</li>
          <li>父母/配偶匹配：优先用 <b>ID</b>；用姓名时按「<b>姓名 + 生父之父姓名</b>」区分同名；父母可先在本文件里新增，系统会按世代自动先插入父辈。</li>
          <li><b>生母</b>：可填本谱女性成员；也可直接填<b>生父的配偶姓名</b>（同文件里该父亲的「配偶」列有这个名字即可，同批还没入库也能关联，导入后自动指向该配偶）。</li>
          <li>更新语义：按 ID 或「姓名 + 生父姓名」匹配到已有成员 → 更新；<b>空单元格保持库中原值</b>，只有填了值才覆盖。</li>
          <li>配偶：多个配偶用「、」分隔；<b>配偶类型留空 → 全部按「正配」导入</b>；类型也可用「、」逐个对应（如「正配、继配」），只填一个类型 → 全部套用；类型项数与配偶数对不上会警告并回退默认「正配」（不阻断导入）。导入不会因为有多个正配而触发「配偶关系异常」。</li>
          <li>女儿的配偶还可用「配偶婚配」列标 <b>普通出嫁 / 入赘 / 招赘 / 嫖赘 / 由聘子</b>（同一行多配偶用「、」逐个对应，留空=普通出嫁）；若「配偶类型」列直接写这些婚配字样，也会识别并归到婚配类型、名分仍按「正配」。</li>
          <li><b>字辈派语</b>：可选列「字辈派语」，整列填同一段派语（如「德泽绵长光耀宗邦诗书继世忠孝传家」）即可，导入时一并写入「字辈管理」（默认总谱、起始第 1 世）；要指定支系/起始世代写「支系|起始世代|派语」（前后可省）。</li>
          <li><b>归属房</b>（兼祧按房）：填该子女生父那条过继关系的<b>嗣父/养父/嗣祖姓名</b>（同父重名写「姓名#2」）或「本房」；旧版数字 ID 仍兼容。</li>
          <li>只导入通过校验的行；失败行逐行给出原因，可下载失败清单 CSV 修改后再导。</li>
        </ul>
      </el-alert>

      <div class="tpl-row">
        <span class="tpl-label">没有模板？</span>
        <el-button size="small" @click="downloadTemplate('xlsx')">下载 Excel 模板</el-button>
        <el-button size="small" @click="downloadTemplate('csv')">下载 CSV 模板</el-button>
      </div>
    </div>

    <!-- 第 2 步：预览校验 -->
    <div v-else-if="step === 1" class="io-body">
      <div v-if="preview" class="stats-row">
        <div class="stat-card create">
          <div class="stat-num">{{ preview.stats.create }}</div>
          <div class="stat-label">将新增</div>
        </div>
        <div class="stat-card update">
          <div class="stat-num">{{ preview.stats.update }}</div>
          <div class="stat-label">将更新</div>
        </div>
        <div class="stat-card skip">
          <div class="stat-num">{{ preview.stats.skip }}</div>
          <div class="stat-label">无变化</div>
        </div>
        <div class="stat-card spouse">
          <div class="stat-num">{{ preview.stats.spouse_add }}</div>
          <div class="stat-label">新增配偶</div>
        </div>
        <div class="stat-card fail">
          <div class="stat-num">{{ preview.stats.invalid }}</div>
          <div class="stat-label">校验失败</div>
        </div>
        <div class="stat-card total">
          <div class="stat-num">{{ preview.stats.total }}</div>
          <div class="stat-label">数据总行数</div>
        </div>
      </div>

      <el-alert
        v-for="(w, i) in (preview && preview.warnings) || []"
        :key="i"
        :title="w"
        type="warning"
        :closable="false"
        show-icon
        class="io-alert"
      />

      <el-alert
        v-if="preview && preview.spouse_summary"
        :title="preview.spouse_summary"
        type="info"
        :closable="false"
        show-icon
        class="io-alert spouse-summary-alert"
      />

      <el-alert
        v-if="preview && preview.association_summary"
        :title="preview.association_summary"
        type="info"
        :closable="false"
        show-icon
        class="io-alert association-summary-alert"
      />

      <el-alert
        v-if="preview && preview.generation_poem_summary"
        :title="preview.generation_poem_summary"
        type="info"
        :closable="false"
        show-icon
        class="io-alert generation-poem-summary-alert"
      />

      <div class="preview-toolbar">
        <el-radio-group v-model="rowFilter" size="small">
          <el-radio-button value="all">全部</el-radio-button>
          <el-radio-button value="error">失败 {{ preview ? preview.stats.invalid : 0 }}</el-radio-button>
          <el-radio-button value="update">将更新 {{ preview ? preview.stats.update : 0 }}</el-radio-button>
        </el-radio-group>
        <div class="spacer" />
        <el-button v-if="preview && preview.stats.invalid > 0" size="small" type="warning" plain :loading="downloading" @click="downloadFailures">
          下载失败清单 CSV
        </el-button>
      </div>

      <el-table :data="shownRows" border size="small" max-height="340" class="io-table">
        <el-table-column prop="row_no" label="行号" width="60" />
        <el-table-column label="动作" width="82">
          <template #default="{ row }">
            <el-tag v-if="row.action === 'create'" type="success" size="small">新增</el-tag>
            <el-tag v-else-if="row.action === 'update'" type="primary" size="small">更新</el-tag>
            <el-tag v-else-if="row.action === 'skip'" type="info" size="small">无变化</el-tag>
            <el-tag v-else type="danger" size="small">失败</el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="name" label="姓名" width="110" show-overflow-tooltip>
          <template #default="{ row }">{{ row.name || '—' }}</template>
        </el-table-column>
        <el-table-column label="姓 / 名" width="100" show-overflow-tooltip>
          <template #default="{ row }">{{ (row.surname || '') + ' / ' + (row.given_name || '') }}</template>
        </el-table-column>
        <el-table-column prop="generation" label="世代" width="70">
          <template #default="{ row }">{{ row.generation ? `第${row.generation}世` : '—' }}</template>
        </el-table-column>
        <el-table-column prop="branch" label="房支" width="90">
          <template #default="{ row }">{{ row.branch || '—' }}</template>
        </el-table-column>
        <el-table-column label="归属 / 归属房" width="120" show-overflow-tooltip>
          <template #default="{ row }">
            {{ row.lineage_side || '—' }}{{ row.lineage_room ? (row.lineage_side ? ' · ' : '') + row.lineage_room : '' }}
          </template>
        </el-table-column>
        <el-table-column prop="father" label="生父" width="130" show-overflow-tooltip>
          <template #default="{ row }">{{ row.father || '—' }}</template>
        </el-table-column>
        <el-table-column prop="spouse_summary" label="配偶类型解析" min-width="190" show-overflow-tooltip>
          <template #default="{ row }">
            <span v-if="row.spouse_summary" class="spouse-text">{{ row.spouse_summary }}</span>
            <span v-else class="muted">—</span>
          </template>
        </el-table-column>
        <el-table-column label="原因 / 将更新字段" min-width="260">
          <template #default="{ row }">
            <div v-if="row.reasons && row.reasons.length" class="reason-text">{{ row.reasons.join('；') }}</div>
            <div v-else-if="row.changes && row.changes.length" class="change-text">将更新：{{ row.changes.join('、') }}</div>
            <div v-else-if="row.warnings && row.warnings.length" class="warn-text">{{ row.warnings.join('；') }}</div>
            <span v-else class="muted">—</span>
          </template>
        </el-table-column>
      </el-table>

      <el-collapse class="io-collapse">
        <el-collapse-item title="查看列名映射（后端识别结果）" name="cols">
          <el-table :data="preview ? preview.columns : []" border size="small" max-height="220">
            <el-table-column prop="index" label="列序" width="60" />
            <el-table-column prop="header" label="表头" min-width="140" />
            <el-table-column label="识别结果" min-width="200">
              <template #default="{ row }">
                <span v-if="row.status === 'ok'" class="ok-text">→ {{ row.label }}</span>
                <span v-else-if="row.status === 'readonly'" class="muted">只读列「{{ row.label }}」，导入时忽略</span>
                <span v-else-if="row.status === 'duplicate'" class="reason-text">列名重复，已忽略后出现的列</span>
                <span v-else class="warn-text">未识别列，导入时忽略</span>
              </template>
            </el-table-column>
          </el-table>
        </el-collapse-item>
      </el-collapse>

      <div v-if="preview && preview.compound_candidates && preview.compound_candidates.length" class="mode-row compound-row">
        <span class="mode-label">复姓：</span>
        <span>
          {{ preview.compound_candidates.length }} 行疑似复姓（{{ compoundNames }}），当前
          <b>{{ compoundChoice === 'apply' ? '按复姓处理' : '按单姓处理' }}</b>
        </span>
        <el-button size="small" text type="primary" :disabled="busy" @click="askCompound(true)">重新选择</el-button>
      </div>

      <div class="mode-row">
        <span class="mode-label">写入策略：</span>
        <el-radio-group v-model="mode">
          <el-radio value="abort">整体成功才提交（遇数据库错误 → 全部回滚）</el-radio>
          <el-radio value="skip">跳过出错行，其余照常提交</el-radio>
        </el-radio-group>
      </div>
      <div class="mode-hint">
        校验失败的行两种策略都不会导入；两者都在 <b>一个事务</b> 里写入，避免出现只导入一半的谱。
      </div>
    </div>

    <!-- 第 3 步：结果 -->
    <div v-else class="io-body">
      <div v-if="result" class="stats-row">
        <div class="stat-card create">
          <div class="stat-num">{{ result.created }}</div>
          <div class="stat-label">已新增</div>
        </div>
        <div class="stat-card update">
          <div class="stat-num">{{ result.updated }}</div>
          <div class="stat-label">已更新</div>
        </div>
        <div class="stat-card spouse">
          <div class="stat-num">{{ result.spouse_add }}</div>
          <div class="stat-label">新增配偶</div>
        </div>
        <div class="stat-card skip">
          <div class="stat-num">{{ result.skipped }}</div>
          <div class="stat-label">无变化跳过</div>
        </div>
        <div class="stat-card fail">
          <div class="stat-num">{{ (result.failures || []).length }}</div>
          <div class="stat-label">失败 / 未导入</div>
        </div>
      </div>

      <el-alert
        :title="`导入完成：新增 ${result.created} 人，更新 ${result.updated} 人，跳过 ${result.skipped} 人。`"
        type="success"
        :closable="false"
        show-icon
      />

      <el-alert
        v-if="result.result_summary"
        :title="result.result_summary"
        type="success"
        :closable="false"
        show-icon
        class="io-alert result-summary-alert"
      />

      <el-alert
        v-if="result.spouse_summary"
        :title="result.spouse_summary"
        type="info"
        :closable="false"
        show-icon
        class="io-alert spouse-summary-alert"
      />
      <el-alert
        v-for="(w, i) in (result.warnings) || []"
        :key="'rw' + i"
        :title="w"
        type="warning"
        :closable="false"
        show-icon
        class="io-alert"
      />

      <div v-if="result.spouse_rows && result.spouse_rows.length" class="spouse-detail">
        <div class="spouse-detail-title">配偶类型解析明细（{{ result.spouse_rows.length }} 行）</div>
        <el-table :data="result.spouse_rows" border size="small" max-height="180" class="spouse-detail-table">
          <el-table-column prop="row_no" label="行号" width="60" />
          <el-table-column prop="name" label="姓名" width="130" show-overflow-tooltip>
            <template #default="{ row }">{{ row.name || '—' }}</template>
          </el-table-column>
          <el-table-column prop="summary" label="解析结果" min-width="320" show-overflow-tooltip />
        </el-table>
      </div>

      <div v-if="result.failures && result.failures.length" class="result-fail">
        <div class="result-fail-head">
          <b>未导入的行（{{ result.failures.length }}）</b>
          <el-button size="small" type="warning" plain :loading="downloading" @click="downloadFailures">下载失败清单 CSV</el-button>
        </div>
        <el-table :data="result.failures" border size="small" max-height="260">
          <el-table-column prop="row_no" label="行号" width="60" />
          <el-table-column prop="name" label="姓名" width="120">
            <template #default="{ row }">{{ row.name || '—' }}</template>
          </el-table-column>
          <el-table-column label="原因" min-width="360">
            <template #default="{ row }">{{ (row.reasons || []).join('；') }}</template>
          </el-table-column>
        </el-table>
      </div>
      <div v-else class="all-ok">✅ 所有行都已成功处理，没有失败行。</div>
    </div>

    <template #footer>
      <el-button @click="onVisible(false)">取消</el-button>
      <el-button v-if="step === 1" @click="step = 0">上一步</el-button>
      <el-button v-if="step === 0" type="primary" :disabled="!file" :loading="busy" @click="doPreview()">
        下一步：预览校验
      </el-button>
      <el-button v-else-if="step === 1" type="primary" :loading="busy" @click="doImport">
        开始导入{{ preview ? `（${preview.stats.valid} 行）` : '' }}
      </el-button>
      <el-button v-else type="primary" @click="finish">完成</el-button>
    </template>
  </el-dialog>
  <!-- 已故 / 已逝 要覆盖原具体卒年：逐条确认，默认全选；取消 = 一条都不覆盖 -->
  <el-dialog v-model="deathDialog" title="确认改为「已故」" width="640px" :close-on-click-modal="false"
             append-to-body :show-close="false">
    <p class="death-tip">
      下列成员原记录已经有具体卒年，本次导入填的是「已故 / 已逝」这类写法。
      勾选的会改成「已故」（原卒年会被清空，谱书显示「卒年未詳」）；不勾选的保持原卒年不变。
    </p>
    <el-table :data="deathConflicts" size="small" border max-height="320" style="width: 100%">
      <el-table-column width="46" align="center">
        <template #header>
          <el-checkbox v-model="deathAllChecked" :indeterminate="deathChecked.length > 0 && deathChecked.length < deathConflicts.length" />
        </template>
        <template #default="{ row }">
          <el-checkbox-group v-model="deathChecked">
            <el-checkbox :value="row.row_no" />
          </el-checkbox-group>
        </template>
      </el-table-column>
      <el-table-column prop="name" label="姓名" width="120" />
      <el-table-column label="原卒年" min-width="140">
        <template #default="{ row }">{{ row.old || '—' }}</template>
      </el-table-column>
      <el-table-column label="改为" width="90">
        <template #default="{ row }">{{ row.new || '已故' }}</template>
      </el-table-column>
    </el-table>
    <div class="death-count">已勾选 {{ deathChecked.length }} / {{ deathConflicts.length }} 条</div>
    <template #footer>
      <el-button @click="cancelDeathDialog">取消（都不覆盖）</el-button>
      <el-button type="primary" @click="confirmDeathDialog">确认</el-button>
    </template>
  </el-dialog>

</template>

<script setup>
import { ref, computed } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import api from '../api'
import { saveBlob, filenameFromDisposition } from '../utils/download'

const props = defineProps({ modelValue: { type: Boolean, default: false } })
const emit = defineEmits(['update:modelValue', 'imported'])

const step = ref(0)
const file = ref(null)
const fileList = ref([])
const preview = ref(null)
const result = ref(null)
const busy = ref(false)
const downloading = ref(false)
const rowFilter = ref('all')
const mode = ref('abort')
// 复姓：''=尚未选择；apply=全部按复姓；ignore=全部按单姓。
// 同一批文件只问一次，选择后带 compound 参数重新预览（预览表里的「姓/名」随之更新），导入时沿用。
const compoundChoice = ref('')
const compoundNames = computed(() => {
  const cands = (preview.value && preview.value.compound_candidates) || []
  const seen = []
  cands.forEach(c => { if (c.compound && !seen.includes(c.compound)) seen.push(c.compound) })
  return seen.length > 6 ? seen.slice(0, 6).join('、') + '…' : seen.join('、')
})

const shownRows = computed(() => {
  const rows = (preview.value && preview.value.rows) || []
  if (rowFilter.value === 'error') return rows.filter(r => r.action === 'error')
  if (rowFilter.value === 'update') return rows.filter(r => r.action === 'update')
  return rows
})

function onVisible(v) {
  emit('update:modelValue', v)
}

function reset() {
  step.value = 0
  file.value = null
  fileList.value = []
  preview.value = null
  result.value = null
  busy.value = false
  downloading.value = false
  rowFilter.value = 'all'
  deathDialog.value = false
  deathConflicts.value = []
  deathChecked.value = []
  mode.value = 'abort'
  compoundChoice.value = ''
}

function onFileChange(f, list) {
  // 只保留最后选择的文件
  if (list && list.length > 1) list.splice(0, list.length - 1)
  fileList.value = list || []
  file.value = f && f.raw ? f.raw : null
  preview.value = null
  result.value = null
  compoundChoice.value = '' // 换文件 = 重新开始一批，复姓选择不继承
}

function onFileRemove() {
  file.value = null
  fileList.value = []
  compoundChoice.value = ''
}

function onExceed(files) {
  // 超出限制时替换成新文件
  const f = files && files[0]
  if (!f) return
  fileList.value = [{ name: f.name, raw: f }]
  file.value = f
  preview.value = null
  result.value = null
  compoundChoice.value = ''
}

function formData() {
  const fd = new FormData()
  fd.append('file', file.value, file.value.name || 'import')
  if (compoundChoice.value) fd.append('compound', compoundChoice.value)
  return fd
}

async function doPreview(silent = false) {
  if (!file.value) { ElMessage.warning('请先选择文件'); return }
  busy.value = true
  try {
    const { data } = await api.post('/members/import/preview', formData(), {
      headers: { 'Content-Type': 'multipart/form-data' },
      timeout: 120000
    })
    preview.value = data
    step.value = 1
    if (data.stats.valid === 0) ElMessage.warning('没有任何一行通过校验，请按原因修改后再导入')
    // 第一次预览且文件里有疑似复姓行 → 只弹一次（全部应用/全部忽略）
    if (!silent && !compoundChoice.value && (data.compound_candidates || []).length) {
      await askCompound(false)
    }
  } catch (e) {
    ElMessage.error(e?.response?.data?.error || e.message || '预览失败')
  } finally {
    busy.value = false
  }
}

// 复姓确认：同一批只问一次；选完带 compound 参数重新预览，让「姓/名」列显示最终拆分。
async function askCompound(force = false) {
  const cands = (preview.value && preview.value.compound_candidates) || []
  if (!cands.length) return
  if (!force && compoundChoice.value) return
  const names = []
  cands.forEach(c => { if (c.compound && !names.includes(c.compound)) names.push(c.compound) })
  const label = names.length > 6 ? names.slice(0, 6).join('、') + '…' : names.join('、')
  try {
    await ElMessageBox.confirm(
      `检测到「${label}」可能是复姓（共 ${cands.length} 行），是否按复姓处理？`,
      '复姓检测',
      {
        confirmButtonText: '全部应用（按复姓）',
        cancelButtonText: '全部忽略（按单姓）',
        type: 'info',
        showClose: false,
        closeOnClickModal: false
      }
    )
    compoundChoice.value = 'apply'
  } catch (e) {
    compoundChoice.value = 'ignore'
  }
  await doPreview(true)
}

// 已故 / 已逝 覆盖具体卒年：必须逐条确认。默认全选，取消 = 一条都不覆盖。
const deathDialog = ref(false)
const deathConflicts = ref([])
const deathChecked = ref([])
const deathAllChecked = computed({
  get: () => deathConflicts.value.length > 0 && deathChecked.value.length === deathConflicts.value.length,
  set: (v) => { deathChecked.value = v ? deathConflicts.value.map((c) => c.row_no) : [] }
})
function openDeathDialog() {
  deathConflicts.value = (preview.value && preview.value.death_conflicts) || []
  deathChecked.value = deathConflicts.value.map((c) => c.row_no)
  deathDialog.value = true
}

async function doImport() {
  if (!preview.value) return
  if (preview.value.stats.valid === 0) { ElMessage.warning('没有可导入的行'); return }
  // 有「已故覆盖原卒年」的行 → 先弹确认框，勾选后再真正导入
  const conflicts = (preview.value && preview.value.death_conflicts) || []
  if (conflicts.length && !deathDialog.value) { openDeathDialog(); return }
  await runImport(deathChecked.value)
}

// 确认框点「取消」→ 一条都不覆盖，照常导入其它改动
async function cancelDeathDialog() {
  deathDialog.value = false
  await runImport([])
}

async function confirmDeathDialog() {
  deathDialog.value = false
  await runImport(deathChecked.value)
}

async function runImport(overwriteRows) {
  busy.value = true
  try {
    const fd = formData()
    fd.append('mode', mode.value)
    if (overwriteRows && overwriteRows.length) fd.append('death_overwrite', overwriteRows.join(','))
    const { data } = await api.post('/members/import', fd, {
      headers: { 'Content-Type': 'multipart/form-data' },
      timeout: 300000
    })
    result.value = data
    step.value = 2
    ElMessage.success(`导入完成：新增 ${data.created}，更新 ${data.updated}`)
    emit('imported', data)
  } catch (e) {
    const d = e?.response?.data
    if (d && d.error) {
      // 事务整体回滚 / 校验失败：展示后端给的原因清单
      result.value = {
        created: d.created || 0,
        updated: d.updated || 0,
        skipped: d.skipped || 0,
        spouse_add: d.spouse_add || 0,
        spouse_summary: d.spouse_summary || '',
        spouse_rows: d.spouse_rows || [],
        warnings: d.warnings || [],
        failures: d.failures || [],
        result_summary: d.result_summary || '',
        association_summary: d.association_summary || '',
        generation_poem_summary: d.generation_poem_summary || ''
      }
      step.value = 2
      ElMessage.error(d.error + (d.rolled_back ? '（已整体回滚，库中数据未改变）' : ''))
    } else {
      ElMessage.error(e.message || '导入失败')
    }
  } finally {
    busy.value = false
  }
}

async function downloadFailures() {
  if (!file.value) return
  downloading.value = true
  try {
    const { data, headers } = await api.post('/members/import/failures', formData(), {
      headers: { 'Content-Type': 'multipart/form-data' },
      responseType: 'blob',
      timeout: 120000
    })
    const name = filenameFromDisposition(headers['content-disposition'], '导入失败清单.csv')
    saveBlob(data, name)
  } catch (e) {
    ElMessage.error('下载失败清单失败：' + (e.message || ''))
  } finally {
    downloading.value = false
  }
}

async function downloadTemplate(format) {
  try {
    const { data, headers } = await api.get('/members/import/template', {
      params: { format },
      responseType: 'blob',
      timeout: 60000
    })
    const name = filenameFromDisposition(headers['content-disposition'], format === 'csv' ? '成员导入模板.csv' : '成员导入模板.xlsx')
    saveBlob(data, name)
  } catch (e) {
    ElMessage.error('下载模板失败：' + (e.message || ''))
  }
}

function finish() {
  emit('imported', result.value)
  onVisible(false)
}
</script>

<style scoped>
.io-steps { margin-bottom: 16px; }
.io-body { min-height: 220px; }
.upload-inner { padding: 12px 0; }
.upload-icon { font-size: 34px; line-height: 1.2; }
.upload-inner em { color: #8c5a3c; font-style: normal; font-weight: 600; }
.upload-tip { color: #909399; font-size: 12px; margin-top: 6px; }
.io-alert { margin: 12px 0; }
.rule-list { margin: 4px 0 0; padding-left: 18px; line-height: 1.8; font-size: 13px; }
.tpl-row { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; margin-top: 8px; }
.tpl-label { color: #606266; font-size: 13px; }
.stats-row { display: grid; grid-template-columns: repeat(6, minmax(0, 1fr)); gap: 8px; margin-bottom: 10px; }
.stat-card { border-radius: 8px; padding: 10px 8px; text-align: center; background: #f7f4ee; border: 1px solid #e8dfd2; }
.stat-num { font-size: 22px; font-weight: 700; color: #3a3226; line-height: 1.2; }
.stat-label { font-size: 12px; color: #7a6c5b; margin-top: 2px; }
.stat-card.create .stat-num { color: #2e7d32; }
.stat-card.update .stat-num { color: #1565c0; }
.stat-card.skip .stat-num { color: #757575; }
.stat-card.spouse .stat-num { color: #8c5a3c; }
.stat-card.fail .stat-num { color: #c62828; }
.preview-toolbar { display: flex; align-items: center; margin: 8px 0; }
.spacer { flex: 1; }
.io-table { width: 100%; }
.reason-text { color: #c62828; font-size: 12px; }
.change-text { color: #1565c0; font-size: 12px; }
.warn-text { color: #b26a00; font-size: 12px; }
.spouse-text { color: #7a5a2e; font-size: 12px; }
.spouse-summary-alert { white-space: pre-wrap; }
.spouse-detail { margin-top: 10px; }
.spouse-detail-title { font-size: 13px; color: #606266; margin-bottom: 4px; }
.ok-text { color: #2e7d32; font-size: 12px; }
.muted { color: #999; font-size: 12px; }
.io-collapse { margin-top: 8px; }
.mode-row { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; margin-top: 10px; }
.mode-label { font-size: 13px; color: #606266; }
.mode-hint { font-size: 12px; color: #909399; margin-top: 4px; }
.result-fail { margin-top: 12px; }
.result-fail-head { display: flex; align-items: center; justify-content: space-between; margin-bottom: 8px; }
.all-ok { margin-top: 16px; color: #2e7d32; font-size: 14px; }
.death-tip { margin: 0 0 12px; color: #555; font-size: 13px; line-height: 1.6; }
.death-count { margin-top: 10px; color: #8c5a3c; font-size: 13px; }
@media (max-width: 767px) {
  .stats-row { grid-template-columns: repeat(3, minmax(0, 1fr)); }
}
</style>
