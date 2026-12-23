<template>
    <el-dialog :model-value="modelValue" @update:model-value="v => emit('update:modelValue', v)" :title="editForm.id ? '编辑成员' : '新增成员'" width="750px">
      <el-form :model="editForm" label-width="90px">
        <el-row :gutter="12">
          <el-col :span="8"><el-form-item label="姓"><el-input v-model="editForm.surname" :disabled="!allowForeignSurname" :placeholder="allowForeignSurname ? '可填外姓，留空=本族姓' : ''" /></el-form-item></el-col>
          <el-col :span="8"><el-form-item label="名"><div class="hz-inline"><el-input v-model="editForm.given_name" placeholder="输入名" /><el-button size="small" text type="primary" @click="openHanzi('given_name')">生僻字</el-button></div></el-form-item></el-col>
          <el-col :span="8"><el-form-item label="世代">
            <template v-if="editForm.record_type === '外纪'">
              <el-input :model-value="waijiGenLabel" disabled />
            </template>
            <el-input-number v-else v-model="editForm.generation" :min="1" />
          </el-form-item></el-col>
        </el-row>
        <el-row :gutter="12">
          <el-col :span="8"><el-form-item label="性别"><el-select v-model="editForm.gender"><el-option label="男" :value="1" /><el-option label="女" :value="2" /></el-select></el-form-item></el-col>
          <el-col :span="8"><el-form-item label="字"><div class="hz-inline"><el-input v-model="editForm.zi" /><el-button size="small" text type="primary" @click="openHanzi('zi')">生僻字</el-button></div></el-form-item></el-col>
          <el-col :span="8"><el-form-item label="号"><div class="hz-inline"><el-input v-model="editForm.hao" /><el-button size="small" text type="primary" @click="openHanzi('hao')">生僻字</el-button></div></el-form-item></el-col>
        </el-row>
        <el-row :gutter="12">
          <el-col :span="8"><el-form-item label="排行"><el-input v-model="editForm.rank" placeholder="行三" /></el-form-item></el-col>
          <el-col :span="8"><el-form-item label="字辈"><div class="hz-inline"><el-input v-model="editForm.generation_word" /><el-button size="small" text type="primary" @click="openHanzi('generation_word')">生僻字</el-button></div></el-form-item></el-col>
          <el-col :span="8"><el-form-item label="房支"><el-select v-model="editForm.branch_id" clearable filterable placeholder="选择房支" style="width:100%"><el-option v-for="b in branches" :key="b.id" :label="b.name" :value="b.id" /></el-select></el-form-item></el-col>
        </el-row>
        <el-row :gutter="12">
          <el-col :span="8"><el-form-item label="宗法"><el-select v-model="editForm.clan_type" @change="onClanTypeChange"><el-option v-for="t in clanTypes" :key="t" :label="t" :value="t" /></el-select></el-form-item></el-col>
          <el-col :span="8"><el-form-item label="类型"><el-select v-model="editForm.record_type" @change="onRecordTypeChange"><el-option label="内纪" value="内纪" /><el-option label="外纪" value="外纪" /></el-select></el-form-item></el-col>
        </el-row>
        <el-form-item>
          <template #label>
            <span class="form-label-tip">出生
              <el-tooltip placement="top" effect="light" :trigger="['hover','click']" :show-after="150">
                <template #content>
                  <div style="max-width:340px;line-height:1.75">
                    <div><b>出生</b></div>
                    <div>· 只知年份：填 <b>1951</b></div>
                    <div>· 知道月日：填 <b>1951-03-15</b></div>
                    <div>· 农历生日：左侧选「农历」再填，保存时自动换算公历</div>
                    <div>· 完全不知：<b>留空</b>（显示「生年未詳」）</div>
                    <div style="margin-top:4px;color:#909399">日期只填数字，不要写「约」「？」；年份用四位。</div>
                  </div>
                </template>
                <span class="form-q" tabindex="0" role="button" aria-label="出生填写说明">?</span>
              </el-tooltip>
            </span>
          </template>

          <div style="display:flex;gap:8px;align-items:center;flex-wrap:wrap">
            <el-select v-model="editForm.birth_calendar" style="width:92px"><el-option label="公历" value="solar" /><el-option label="农历" value="lunar" /></el-select>
            <el-input v-model="editForm.birth_date" placeholder="如 1951" title="出生：只填年份 1951，或填 1951-03-15；农历用左侧下拉；完全不知留空" style="width:190px" @blur="convertDate" />
            <el-select v-model="editForm.birth_hour" clearable placeholder="时辰（不详）" style="width:130px">
              <el-option v-for="h in HOURS" :key="'bh'+h" :label="h + '时'" :value="h" />
            </el-select>
            <span style="color:#909399;font-size:12px">选农历按农历显示，选公历按公历显示</span>
          </div>
        </el-form-item>
        <el-form-item>
          <template #label>
            <span class="form-label-tip">卒年
              <el-tooltip placement="top" effect="light" :trigger="['hover','click']" :show-after="150">
                <template #content>
                  <div style="max-width:360px;line-height:1.75">
                    <div><b>卒年</b></div>
                    <div>· 只知年份：填 <b>1985</b></div>
                    <div>· 知道月日：填 <b>1985-07-02</b></div>
                    <div>· 尚在人世：<b>留空</b>（列表显示「在世」）</div>
                    <div>· 已故但卒年不详/失考：填 <b>失考</b>（也可填「已故」「已逝」「殁」等）</div>
                    <div style="margin-top:4px">填「失考」后：列表显示「失考」，资料页显示「卒年失考」，谱书显示「卒失考」。</div>
                    <div style="margin-top:4px;color:#909399">日期只填数字，不要写「约」「？」；年份用四位；农历请先在左侧选「农历」。</div>
                  </div>
                </template>
                <span class="form-q" tabindex="0" role="button" aria-label="卒年填写说明">?</span>
              </el-tooltip>
            </span>
          </template>

          <div style="display:flex;gap:8px;align-items:center;flex-wrap:wrap">
            <el-select v-model="editForm.death_calendar" style="width:92px"><el-option label="公历" value="solar" /><el-option label="农历" value="lunar" /></el-select>
            <el-input v-model="editForm.death_date" placeholder="如 1985" title="卒年：填 1985 或 1985-07-02；在世留空；已故但卒年不详可填「失考」" style="width:190px" @blur="deathConvertDate" />
            <el-select v-model="editForm.death_hour" clearable placeholder="时辰（不详）" style="width:130px">
              <el-option v-for="h in HOURS" :key="'dh'+h" :label="h + '时'" :value="h" />
            </el-select>
            <span style="color:#909399;font-size:12px">留空=在世；填「已逝」=卒年不详</span>
          </div>
        </el-form-item>
        <el-form-item label="父母">
          <div style="width:100%;display:flex;gap:8px;align-items:flex-start">
            <el-tooltip :visible="adoptTipVisible" placement="top" effect="light" trigger="manual">
              <template #content><div style="max-width:330px;line-height:1.75" v-html="adoptTipHtml"></div></template>
              <span ref="adoptQRef" class="adopt-q" @click.stop="toggleAdoptTip">?</span>
            </el-tooltip>
            <div style="flex:1">
              <!-- 生父 / 生母 -->
              <div style="display:flex;gap:8px;margin-bottom:8px;align-items:center;flex-wrap:wrap">
                <el-select :model-value="'生父'" disabled style="width:90px"><el-option label="生父" value="生父" /></el-select>
                <el-select v-model="editForm.father_id" filterable clearable placeholder="生父（本族）" style="width:160px" @change="onFatherChange">
                  <el-option v-for="m in fatherCandidates" :key="'f'+m.id" :label="`${m.name || (m.surname||'')+(m.given_name||'')}（${genLabel(m)}）`" :value="m.id" />
                </el-select>
                <el-select v-if="editForm.record_type !== '外纪'" v-model="editForm.mother_spouse_id" filterable clearable placeholder="生母" style="width:160px" @focus="loadEditMotherCandidates">
                  <el-option v-for="m in editMotherCandidates" :key="'sp'+m.id" :label="`${m.name}（${m.type}）`" :value="m.id" />
                </el-select>
                <el-input v-if="!editForm.father_id" v-model="editForm.birth_father_text" placeholder="生父在谱外：姓名" style="width:180px" />
              </div>
              <!-- 嗣父 / 养父（各带母） -->
              <div v-for="(a, i) in editForm.adoptions" :key="'ad'+i" style="display:flex;gap:8px;margin-bottom:8px;align-items:center;flex-wrap:wrap">
                <el-select v-model="a.kind" style="width:90px" @change="syncClanTypeByAdoption">
                  <el-option label="嗣父" value="嗣父" />
                  <el-option label="养父" value="养父" />
                </el-select>
                <el-select v-model="a.father_id" filterable clearable placeholder="父（本族）" style="width:160px" @change="onAdoptFatherChange(a)">
                  <el-option v-for="m in fatherCandidates" :key="'af'+m.id" :label="`${m.name || (m.surname||'')+(m.given_name||'')}（${genLabel(m)}）`" :value="m.id" />
                </el-select>
                <el-select v-model="a.mother_id" filterable clearable placeholder="母（本族）" style="width:160px">
                  <el-option v-for="m in (fatherSpouseCache[a.father_id] || [])" :key="'am'+m.id" :label="`${m.name}（${m.type}）`" :value="m.id" />
                </el-select>
                <el-button text type="danger" @click="removeAdoption(i)">删除</el-button>
              </div>
              <div>
                <el-button size="small" @click="addAdoption">+ 添加父母</el-button>
              </div>
            </div>
          </div>
        </el-form-item>
        <!-- 兼祧父亲的子女归属：生父线 / 嗣父线（世系图按归属分两条线） -->
        <el-form-item v-if="fatherIsJiantiao" label="归属">
          <el-radio-group v-model="editForm.lineage_side">
            <el-radio-button value="生父">生父线</el-radio-button>
            <el-radio-button value="嗣父">嗣父线</el-radio-button>
          </el-radio-group>
          <span style="margin-left:10px;color:#909399;font-size:12px">{{ fatherJiantiaoName }} 兼祧：子女归生父房 / 嗣父房，世系图分两条线</span>
        </el-form-item>
        <el-row :gutter="12" v-if="editForm.record_type === '外纪'">
          <el-col :span="12">
            <el-form-item label="儿子"><el-select v-model="editForm.son_id" filterable clearable placeholder="选择儿子（关键）" style="width:100%" @change="onSonChange"><el-option v-for="m in sonCandidates" :key="m.id" :label="`${m.name || (m.surname||'')+(m.given_name||'')}（${genLabel(m)}）`" :value="m.id" /></el-select>
              <div v-if="editForm.son_id" style="margin-top:4px;color:#909399;font-size:12px">{{ sonPositionText }}</div></el-form-item>
          </el-col>
        </el-row>
        <el-row :gutter="12">
          <el-col :span="12"><el-form-item label="籍贯"><el-input v-model="editForm.native_place" /></el-form-item></el-col>
          <el-col :span="12"><el-form-item label="现居地"><el-input v-model="editForm.current_place" placeholder="如：浙江省杭州市西湖区" /></el-form-item></el-col>
          <el-col :span="12"><el-form-item label="手机"><el-input v-model="editForm.phone" placeholder="手机号码" /></el-form-item></el-col>
        </el-row>
        <el-row :gutter="12" v-if="canViewDNA()">
          <el-col :span="24"><el-form-item label="单倍体"><el-input v-model="editForm.dna_haploid" placeholder="单倍体DNA编码" /></el-form-item></el-col>
        </el-row>
        <el-row :gutter="12" v-if="canViewDNA()">
          <el-col :span="24"><el-form-item label="二倍体（STR）"><el-input v-model="editForm.dna_diploid" type="textarea" :rows="3" placeholder="粘贴 STR 位点串：位点名/数1/数2，用 - 分隔（如 D8S1179/12/14-D21S11/29/31-…）" /></el-form-item></el-col>
        </el-row>
        <el-row :gutter="12" v-if="canViewDNA()">
          <el-col :span="24"><el-form-item label="线粒体"><el-input v-model="editForm.dna_mito" placeholder="线粒体DNA编码" /></el-form-item></el-col>
        </el-row>
        <el-row :gutter="12">
          <el-col :span="12"><el-form-item label="职业"><el-input v-model="editForm.occupation" placeholder="如：教师 / 医生" /></el-form-item></el-col>
          <el-col :span="12"><el-form-item label="学历"><el-input v-model="editForm.education" placeholder="如：本科 / 举人" /></el-form-item></el-col>
        </el-row>
        <el-row :gutter="12">
          <el-col :span="12"><el-form-item label="功名/官职"><el-input v-model="editForm.title" /></el-form-item></el-col>
        </el-row>
        <el-row :gutter="12">
          <el-col :span="12"><el-form-item label="出嫁信息"><el-input v-model="editForm.married_out" placeholder="适 XXX" /></el-form-item></el-col>
        </el-row>
        <el-form-item label="葬地"><el-input v-model="editForm.burial_place" /></el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="emit('update:modelValue', false)">取消</el-button>
        <el-button type="primary" @click="saveMember">保存</el-button>
      </template>
    </el-dialog>

    <!-- 生僻字查字面板 -->
    <HanziPicker v-model="hanziVisible" @pick="onHanziPick" />


<AccountPwDialog v-model:visible="acctPw.visible" :name="acctPw.name" :password="acctPw.password" />
</template>

<script setup>
import { ref, reactive, computed, watch, onMounted, onBeforeUnmount } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import api from '../api'
import { normalizeDeathFields, isDeathMark , lunarTextToInput } from '../utils/dateFormat'
import { canViewDNA } from '../utils/auth'
import { detectCompoundSplit, confirmCompoundSurname } from '../utils/compoundSurname'
import { isJiantiao } from '../utils/adoptInfo'
import HanziPicker from './HanziPicker.vue'

// 十二时辰（存单字，显示补「时」）
const HOURS = ['子', '丑', '寅', '卯', '辰', '巳', '午', '未', '申', '酉', '戌', '亥']
// 打开弹窗时的日期快照：只用于「没改过就别重算」，防止把公历显示值当农历再换算一遍
const initBirthDate = ref('')
const initDeathDate = ref('')
import AccountPwDialog from './AccountPwDialog.vue'

// 成员编辑弹窗（全站唯一）：成员管理列表 与 成员资料页 都用这一个，
// 避免两处字段/校验不一致。2026-11-07 属主要求合并。
const props = defineProps({
  modelValue: { type: Boolean, default: false },
  member: { type: Object, default: null },     // 传 null = 新增
  members: { type: Array, default: () => [] }, // 父母/子女下拉的候选
  branches: { type: Array, default: () => [] },
  familySurname: { type: String, default: '' },
  // 外姓入谱（外姓同宗）开关：开时姓氏栏可自由填写/修改；关时固定本族姓（改前行为）
  allowForeignSurname: { type: Boolean, default: false },
  // 复姓表（后端 /settings/family-surname 下发）：姓 1 字 + 名 2 字以上时检测「疑似复姓」
  compoundSurnames: { type: Array, default: () => [] }
})
const emit = defineEmits(['update:modelValue', 'saved'])
const acctPw = ref({ visible: false, name: '', password: '' })
watch(() => props.modelValue, (v) => { if (v) openEdit() })

const editForm = reactive({})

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
const originalBranchId = ref(0)  // 打开编辑时的原房支，用于判断房支是否变更
// 复姓检测：记住「打开时的姓名」，只在姓名被改动/新增时提示；同一次弹窗里选「否」后不再重复问
const originalFullName = ref('')
const compoundAsked = ref('')
const clanTypes = ['本生', '嗣子', '兼祧', '入赘', '养子', '出继外姓']
// 生父候选：内纪=男性 且 上一世代；外纪=全部男性。
// 注意 `props.members || [].filter(...)` 的写法是运算符优先级 bug（filter 永远不会执行，
// 返回的是全员）——必须用括号把 filter 挂在数组上。
const fatherCandidates = computed(() => {
  const list = props.members || []
  if (editForm.record_type === '外纪') {
    return list.filter(m => m.gender === 1)
  }
  const g = Number(editForm.generation) || 0
  // 新增时还没填世代（null/0）：只按性别筛，别把生父候选筛空
  return list.filter(m => m.gender === 1 && (!g || (Number(m.generation) || 0) === g - 1))
})

const motherCandidates = computed(() => {
  const list = props.members || []
  if (editForm.record_type === '外纪') return list.filter(m => m.gender === 2)
  const g = Number(editForm.generation) || 0
  return list.filter(m => m.gender === 2 && (!g || (Number(m.generation) || 0) === g - 1))
})

function genLabel(m) {
  if (m.record_type === '外纪') {
    const waiji = (props.members || []).filter(x => x.record_type === '外纪')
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
  const waiji = (props.members || []).filter(x => x.record_type === '外纪')
  if (waiji.length === 0) return `外纪${editForm.generation + 1}世`
  const base = Math.min(...waiji.map(x => x.generation))
  return `外纪${editForm.generation - base + 1}世`
})

const sonCandidates = computed(() => {
  return (props.members || []).filter(m => m.id !== editForm.id)
})

const sonPositionText = computed(() => {
  if (!editForm.son_id) return ''
  const son = (props.members || []).find(m => m.id === editForm.son_id)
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
  const father = props.members || [].find(m => m.id === fid)
  // 选了生父：拉他的配偶作为生母候选，并默认选正配
  loadEditMotherCandidates().then(() => {
    if (!editForm.mother_spouse_id) {
      const main = editMotherCandidates.value.find(x => x.type === '正配') || editMotherCandidates.value[0]
      if (main) editForm.mother_spouse_id = main.id
    }
  })
  if (father) {
    editForm.generation = father.generation + 1
    // 自动继承父亲的房支：未手动选择房支时，跟随父亲
    if ((!editForm.branch_id || editForm.branch_id === 0) && father.branch_id) {
      editForm.branch_id = father.branch_id
    }
    // 兼祧父亲才有归属；非兼祧清掉旧归属（老数据回退单线）
    if (!isJiantiao(father)) editForm.lineage_side = ''
  }
  loadEditMotherCandidates()
}

function onSonChange(sid) {
  if (!sid) {
    if (editForm.record_type === '外纪') {
      editForm.generation = 0
    }
    return
  }
  const son = props.members || [].find(m => m.id === sid)
  if (son) {
    editForm.generation = son.generation - 1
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
const motherSpouseCandidates = ref([]) // 当前成员的配偶（生母候选人）
const fatherSpouses = ref([])           // 父亲的配偶（用于显示生母名称）
const editMotherCandidates = ref([])    // 编辑时生母下拉选项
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


// 这个成员的父亲是谁（当前编辑的是子女，父亲在候选成员里）→ 是否兼祧
const fatherIsJiantiao = computed(() => {
  const fid = Number(editForm.father_id) || 0
  if (!fid) return false
  const f = (props.members || []).find(m => Number(m.id) === fid)
  return isJiantiao(f)
})
const fatherJiantiaoName = computed(() => {
  const fid = Number(editForm.father_id) || 0
  const f = (props.members || []).find(m => Number(m.id) === fid) || {}
  return f.name || ((f.surname || '') + (f.given_name || '')) || '父亲'
})
// 一条嗣父行的「有效」判定：选了本谱成员或填了谱外姓名，保存后才会真正入 member_adoptions
function fosterRowFilled(a) { return !!(a && a.kind === '嗣父' && (a.father_id || String(a.father_text || '').trim())) }

// 嗣父/养父选了人 → 宗法自动跟着变：
//   嗣父 ≥2 条 → 兼祧；=1 条 → 嗣子；有养父 → 养子；都删光 → 原本生（仅当当前是自动设的嗣子/养子/兼祧）
function syncClanTypeByAdoption() {
  const rows = editForm.adoptions || []
  const fosterCount = rows.filter(fosterRowFilled).length
  const hasRaise = rows.some(a => a.kind === '养父' && (a.father_id || String(a.father_text || '').trim()))
  if (fosterCount >= 2) editForm.clan_type = '兼祧'
  else if (fosterCount === 1) editForm.clan_type = '嗣子'
  else if (hasRaise) editForm.clan_type = '养子'
  // 行删光了：如果当前宗法是自动设上去的，回退成「本生」
  else if (['嗣子', '养子', '兼祧'].includes(editForm.clan_type)) editForm.clan_type = '本生'
}

// 用户在下拉里主动选「兼祧」：不覆盖选择，只保证至少有 2 条「嗣父」行让用户填第二位
function onClanTypeChange(val) {
  if (val !== '兼祧') return
  if (!Array.isArray(editForm.adoptions)) editForm.adoptions = []
  let fosterRows = editForm.adoptions.filter(a => a.kind === '嗣父').length
  while (fosterRows < 2) {
    editForm.adoptions.push({ father_id: null, mother_id: null, father_text: '', kind: '嗣父', note: '' })
    fosterRows++
  }
}
function removeAdoption(i) {
  editForm.adoptions.splice(i, 1)
  syncClanTypeByAdoption()
}

function addAdoption() {
  if (!Array.isArray(editForm.adoptions)) editForm.adoptions = []
  editForm.adoptions.push({ father_id: null, mother_id: null, father_text: '', kind: '嗣父', note: '' })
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


function openEdit() {
  const copy = JSON.parse(JSON.stringify(props.member || {}))
  // 先清空：birth_date 是纯 UI 字段（接口不返回），不清会把上一个成员的出生日期带进来
  Object.keys(editForm).forEach(k => delete editForm[k])
  Object.assign(editForm, copy)
  originalBranchId.value = (props.member || {}).branch_id || 0
  originalFullName.value = `${(props.member || {}).surname || ''}${(props.member || {}).given_name || ''}`
  compoundAsked.value = ''
  if (!editForm.surname) editForm.surname = props.familySurname || ''
  // 初始化出生/卒年日期字段（只用本成员自己的日期；日历口径决定显示与解释口径）
  editForm.birth_calendar = editForm.birth_calendar || 'solar'
  editForm.death_calendar = editForm.death_calendar || 'solar'
  editForm.birth_hour = editForm.birth_hour || ''
  editForm.death_hour = editForm.death_hour || ''
  // 显示口径为农历且有农历文字时，输入框回显农历日期（与下拉框口径一致）；解析不了就沿用原值
  const lunarB = editForm.birth_calendar === 'lunar' ? lunarTextToInput(editForm.birth_lunar) : ''
  const lunarD = editForm.death_calendar === 'lunar' ? lunarTextToInput(editForm.death_lunar || editForm.death_era) : ''
  editForm.birth_date = lunarB || editForm.birth_gregorian || ''
  editForm.death_date = lunarD || editForm.death_gregorian || ''
  initBirthDate.value = editForm.birth_date
  initDeathDate.value = editForm.death_date
  {
    const w = String(editForm.death_era || '').trim()
    if (isDeathMark(w)) editForm.death_gregorian = w
  }
  // 过继/收养关系（嗣父/养父，可多条）
  editForm.adoptions = JSON.parse(JSON.stringify((props.member || {}).adoptions || []))
  // 兼祧子女归属（生父线 / 嗣父线）；老数据为空
  editForm.lineage_side = editForm.lineage_side || ''
  // 0 不是有效 id：转成 null，选择框才会显示灰色「父 / 母」占位
  editForm.father_id = editForm.father_id || null
  editForm.mother_id = editForm.mother_id || null
  editForm.mother_spouse_id = editForm.mother_spouse_id || null
  editForm.adoptions.forEach(a => { a.father_id = a.father_id || null; a.mother_id = a.mother_id || null })
  emit('update:modelValue', true)
  // 预加载编辑时的生母候选人
  loadEditMotherCandidates()
}

async function loadEditMotherCandidates() {
  if (!editForm.father_id) { editMotherCandidates.value = []; return }
  try {
    const { data } = await api.get(`/members/${editForm.father_id}/spouses`)
    editMotherCandidates.value = data || []
  } catch (e) { editMotherCandidates.value = [] }
}

// 统计某成员的后代数量（沿 father_id 遍历）
function countDescendants(memberId) {
  let count = 0
  const queue = [memberId]
  const visited = new Set()
  while (queue.length) {
    const pid = queue.shift()
    for (const m of props.members || []) {
      if (m.father_id === pid && !visited.has(m.id)) {
        visited.add(m.id)
        count++
        queue.push(m.id)
      }
    }
  }
  return count
}

async function saveMember() {
  await convertDate()       // 确保出生换算已执行
  await deathConvertDate()  // 卒年/卒期同样按所选历换算
  // 保存前按嗣父条数再同步一次宗法（≥2=兼祧 / =1=嗣子 / 养父=养子）
  syncClanTypeByAdoption()
  // 新增子女且父亲是兼祧：必须选归哪一房（生父线 / 嗣父线），否则分不了两条线
  if (!editForm.id && fatherIsJiantiao.value && !editForm.lineage_side) {
    ElMessage.warning('请选择子女归属：生父线 / 嗣父线')
    return
  }
  // 复姓检测：新增/编辑成员时，姓 1 字 + 名 2 字以上且「姓+名首字」在复姓表 → 弹一次提示。
  // 外姓入谱关闭时本族成员锁定本族姓，不弹（属主口径）；选「否/关闭」后同一次弹窗不再重复问。
  if (props.allowForeignSurname) {
    const full = `${editForm.surname || ''}${editForm.given_name || ''}`
    const compound = detectCompoundSplit(editForm.surname, editForm.given_name, props.compoundSurnames)
    if (compound && compound !== compoundAsked.value && full !== originalFullName.value) {
      const yes = await confirmCompoundSurname(compound)
      if (yes) {
        // 是：姓 = 两字复姓，名 = 去掉首字
        editForm.surname = compound
        editForm.given_name = Array.from(String(editForm.given_name).trim()).slice(1).join('')
      } else {
        // 否：保持首字拆（姓=欧、名=阳修），本次弹窗内不再重复问
        compoundAsked.value = compound
      }
    }
  }
  const payload = { ...editForm, lineage_side: editForm.lineage_side || '' }
  // 接口返回的 biography 是「生平条目聚合文本」（展示用）；members.biography 的库中原值在 biography_raw。
  // 编辑成员其他字段时把原值原样回写，避免把聚合文本覆盖进旧字段（旧字段保留作无条目时回退）。
  if (Object.prototype.hasOwnProperty.call(editForm, 'biography_raw')) {
    payload.biography = editForm.biography_raw || ''
  }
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
  // birth_gregorian/death_gregorian 已由换算函数设置，不再从 UI 日期覆盖；
  // birth_calendar/death_calendar 要入库：它决定详情页与行傳按农历还是公历显示。
  delete payload.birth_date
  delete payload.death_date
  // 编辑已有成员且房支变更：若有后代，确认是否一起归入新分支
  if (editForm.id && (payload.branch_id || 0) !== (originalBranchId.value || 0)) {
    const desc = countDescendants(editForm.id)
    if (desc > 0) {
      const bname = props.branches || [].find(b => b.id === payload.branch_id)?.name || '未分房'
      try {
        await ElMessageBox.confirm(
          `该成员有 ${desc} 个后代，将一起归入「${bname}」，是否继续？`,
          '房支变更',
          { type: 'warning', confirmButtonText: '继续', cancelButtonText: '取消' }
        )
      } catch { return }
    }
  }
  let r
  try {
    if (editForm.id) { r = await api.put(`/members/${editForm.id}`, payload) }
    else { r = await api.post('/members', payload) }
  } catch (e) {
    const msg = e?.response?.data?.error || e.message || '保存失败'
    ElMessage.error('保存失败：' + msg)
    return
  }
  if (r.data && r.data.draft) { emit('update:modelValue', false); ElMessage.success(r.data.message || '已提交审核'); return }
  emit('update:modelValue', false)
  if (r?.data?.account_password) {
    acctPw.value = { visible: true, name: r.data.name || editForm.name || '', password: r.data.account_password }
  } else {
    ElMessage.success('已保存')
  }
  emit('saved')
}

async function convertDate() {
  const d = (editForm.birth_date || '').trim()
  // 没改过日期就不重算：老数据按农历显示时，框里放的是公历换算值，
  // 一失焦就按农历再换一次会把日期算歪。
  if (d && d === initBirthDate.value) return
  if (!d) {
    // 用户清空了出生日期 → 清空所有出生相关字段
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

// 卒年/卒期换算：与出生同一套规则（公历/农历、只填年份、留空=在世、「已逝」标记）
async function deathConvertDate() {
  const d = (editForm.death_date || '').trim()
  if (d && d === initDeathDate.value) return
  if (!d) {
    editForm.death_gregorian = ''
    editForm.death_lunar = ''
    editForm.death_ganzhi = ''
    editForm.death_era = ''
    return
  }
  // 「已逝 / 已故 / 殁…」：只记标记，不换算
  if (isDeathMark(d)) {
    editForm.death_gregorian = d
    editForm.death_lunar = ''
    editForm.death_ganzhi = ''
    editForm.death_era = ''
    return
  }
  const mYear = d.match(/^(\d{4})$/)
  if (mYear) {
    editForm.death_gregorian = mYear[1]
    editForm.death_lunar = ''
    editForm.death_ganzhi = ''
    editForm.death_era = ''
    return
  }
  const m = d.match(/^(\d{4})-(\d{2})-(\d{2})$/); if (!m) { editForm.death_gregorian = d; return }
  if (editForm.death_calendar === 'lunar') {
    const { data } = await api.get(`/lunar/to-solar?y=${m[1]}&m=${m[2]}&d=${m[3]}`)
    editForm.death_gregorian = data.gregorian
    editForm.death_lunar = data.lunar
    editForm.death_ganzhi = data.ganzhi
    editForm.death_era = data.era + data.eraYear
    ElMessage.success(`公历：${data.gregorian}，${data.lunar}`)
  } else {
    const { data } = await api.get(`/lunar/convert?y=${m[1]}&m=${m[2]}&d=${m[3]}`)
    editForm.death_gregorian = d
    editForm.death_lunar = data.lunar
    editForm.death_ganzhi = data.ganzhi
    editForm.death_era = data.era + data.eraYear
    ElMessage.success(`农历：${data.lunar}`)
  }
}
</script>
