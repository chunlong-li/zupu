<template>
  <el-dialog v-model="visible" :title="spouseForm.id ? '编辑配偶' : '添加配偶'" width="500px">
    <el-form :model="spouseForm" label-width="80px">
      <el-row :gutter="12">
        <el-col :span="12"><el-form-item label="姓"><el-input v-model="spouseForm.surname" placeholder="配偶姓氏" /></el-form-item></el-col>
        <el-col :span="12"><el-form-item label="名"><el-input v-model="spouseForm.given_name" placeholder="配偶名" /></el-form-item></el-col>
      </el-row>
      <el-form-item v-if="!showSonInLawOption" label="类型"><el-select v-model="spouseForm.type"><el-option :label="zhengpeiOptionLabel" value="正配" /><el-option label="继配" value="继配" /><el-option label="侧室" value="侧室" /></el-select></el-form-item>
      <el-form-item label="婚次">
        <div style="display:flex;gap:8px;align-items:center;flex-wrap:wrap">
          <el-input v-model="spouseForm.sort_order" :placeholder="spouseForm.id ? '留空 = 保持原婚次' : (showSonInLawOption ? '留空 = 自动排最后' : '留空 = 自动排本类最后')" style="width:150px" inputmode="numeric" />
          <span v-if="showSonInLawOption" style="color:#909399;font-size:12px">第 N 任（婚次 1~N 按先后排：第 1 任、第 2 任…，可填第 {{ spouseOrderRangeForForm.min }}~{{ spouseOrderRangeForForm.max }} 任，≤{{ spouseOrderMax }}）；{{ spouseForm.id ? '留空 = 保持原婚次' : '留空 = 自动排最后' }}；与已有婚次冲突时自动顺延</span>
          <span v-else style="color:#909399;font-size:12px">第 N 任（{{ spouseForm.type || '该名分' }}可填第 {{ spouseOrderRangeForForm.min }}~{{ spouseOrderRangeForForm.max }} 任，≤{{ spouseOrderMax }}）；名分优先：正配永远在最前，继配/侧室不能越过正配，要排第一请先把名分改为正配；{{ spouseForm.id ? '留空 = 保持原婚次' : '留空 = 自动排本类最后' }}；与已有婚次冲突时同类其余自动顺延</span>
        </div>
      </el-form-item>
      <el-form-item label="婚姻状态">
        <div style="display:flex;gap:8px;align-items:center;flex-wrap:wrap">
          <el-select v-model="spouseForm.marital_status" style="width:170px"
                     :placeholder="spouseForm.death_date ? '丧偶（自动）' : '在婚（默认）'">
            <el-option v-for="o in MARITAL_OPTIONS" :key="'ms-' + o.value" :label="o.label" :value="o.value" />
            <el-option v-if="spouseForm.marital_status !== ''" label="未填（按卒年自动）" value="" />
          </el-select>
          <span style="color:#909399;font-size:12px">留空 = 在婚；卒年有值时自动推断丧偶，手动设了以手动为准</span>
        </div>
      </el-form-item>
      <el-form-item v-if="showSonInLawOption" label="入赘/女婿">
        <div style="display:flex;gap:8px;align-items:center;flex-wrap:wrap">
          <el-radio-group v-model="spouseForm.son_in_law_type">
            <el-radio-button value="">未标</el-radio-button>
            <el-radio-button v-for="o in SON_IN_LAW_OPTIONS" :key="'sil-' + o.value" :value="o.value">{{ o.label }}</el-radio-button>
          </el-radio-group>
          <span style="color:#909399;font-size:12px">这是「女儿」的配偶：<b>入赘</b>=招婿进门（承本房/岳父一门），<b>女婿</b>=非入赘（普通嫁女）；<b>未标</b>=按「女婿」显示（老数据同此）</span>
        </div>
      </el-form-item>
      <el-form-item label="家世"><el-input v-model="spouseForm.family" /></el-form-item>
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
          <el-select v-model="spouseForm.birth_calendar" style="width:88px"><el-option label="公历" value="solar" /><el-option label="农历" value="lunar" /></el-select>
          <el-input v-model="spouseForm.birth_date" placeholder="如 1951" title="出生：只填年份 1951，或填 1951-03-15；农历用左侧下拉；完全不知留空" style="width:150px" @blur="spouseConvertDate" />
          <el-select v-model="spouseForm.birth_hour" clearable placeholder="时辰（不详）" style="width:120px">
            <el-option v-for="h in HOURS" :key="'sbh'+h" :label="h + '时'" :value="h" />
          </el-select>
          <span style="color:#909399;font-size:12px">只知年份可只填 1951；农历请先选左侧「农历」</span>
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
                  <div style="margin-top:4px">填「失考」后：列表显示「失考」，资料页显示「卒年失考」；谱书不写「卒失考」，生卒开关开时只标「卒」。</div>
                  <div style="margin-top:4px;color:#909399">日期只填数字，不要写「约」「？」；年份用四位；农历请先在左侧选「农历」。</div>
                </div>
              </template>
              <span class="form-q" tabindex="0" role="button" aria-label="卒年填写说明">?</span>
            </el-tooltip>
          </span>
        </template>

        <div style="display:flex;gap:8px;align-items:center;flex-wrap:wrap">
          <el-select v-model="spouseForm.death_calendar" style="width:88px"><el-option label="公历" value="solar" /><el-option label="农历" value="lunar" /></el-select>
          <el-input v-model="spouseForm.death_date" placeholder="如 1985" title="卒年：填 1985 或 1985-07-02；在世留空；已故但卒年不详可填「失考」" style="width:150px" @blur="spouseDeathConvertDate" />
          <el-select v-model="spouseForm.death_hour" clearable placeholder="时辰（不详）" style="width:120px">
            <el-option v-for="h in HOURS" :key="'sdh'+h" :label="h + '时'" :value="h" />
          </el-select>
        </div>
      </el-form-item>
      <el-row :gutter="12">
        <el-col :span="12"><el-form-item label="职业"><el-input v-model="spouseForm.occupation" placeholder="如：教师 / 医生" /></el-form-item></el-col>
        <el-col :span="12"><el-form-item label="学历"><el-input v-model="spouseForm.education" placeholder="如：本科 / 举人" /></el-form-item></el-col>
      </el-row>
      <el-row :gutter="12">
        <el-col :span="12"><el-form-item label="手机"><el-input v-model="spouseForm.phone" placeholder="手机号码" /></el-form-item></el-col>
      </el-row>
      <el-row :gutter="12" v-if="canViewDNA()">
        <el-col :span="24"><el-form-item label="单倍体"><el-input v-model="spouseForm.dna_haploid" placeholder="单倍体DNA编码" /></el-form-item></el-col>
      </el-row>
      <el-row :gutter="12" v-if="canViewDNA()">
        <el-col :span="24"><el-form-item label="二倍体"><el-input v-model="spouseForm.dna_diploid" placeholder="二倍体DNA编码" /></el-form-item></el-col>
      </el-row>
      <el-row :gutter="12" v-if="canViewDNA()">
        <el-col :span="24"><el-form-item label="线粒体"><el-input v-model="spouseForm.dna_mito" placeholder="线粒体DNA编码" /></el-form-item></el-col>
      </el-row>
      <el-form-item label="葬地">
        <div style="display:flex;gap:8px;align-items:center;flex-wrap:wrap;width:100%">
          <el-input v-model="spouseForm.burial_place" style="flex:1;min-width:160px" />
          <el-button size="small" @click="openBurialMap">📍 地图打点</el-button>
          <el-button v-if="burialHasCoord" size="small" text type="warning" @click="clearBurialCoord">清除坐标</el-button>
          <span v-if="burialHasCoord" style="font-size:12px;color:#8c5a3c;font-family:ui-monospace,Menlo,Consolas,monospace">{{ fmtCoord(spouseForm.burial_lng, spouseForm.burial_lat) }}</span>
        </div>
      </el-form-item>
      <el-form-item label="备注"><el-input v-model="spouseForm.remark" placeholder="例如：婚配经过、续弦年份等备注" /></el-form-item>
    </el-form>
    <template #footer>
      <el-button @click="visible = false">取消</el-button>
      <el-button type="primary" :loading="spouseSaving" @click="saveSpouse">保存</el-button>
    </template>
  </el-dialog>

  <!-- 葬地地图打点：只取当前配偶表单的 burial_place / burial_lng / burial_lat（不回落成员墓址） -->
  <MapPicker
    v-model:visible="burialMapVisible"
    :lng="spouseForm.burial_lng || 0"
    :lat="spouseForm.burial_lat || 0"
    :place="spouseForm.burial_place || ''"
    title="📍 葬地地图打点"
    @confirm="onBurialPicked"
  />
</template>

<script setup>
// 配偶编辑弹窗（全站唯一）：成员资料页与宝塔式「右·加配偶」快捷入口共用。
// 字段/校验/婚次规则（正配锁定第一位、继配/侧室不能越过正配、冲突自动顺延）与后端同口径。
import { ref, reactive, computed } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import api from '../api'
import { isDeathMark, lunarTextToInput } from '../utils/dateFormat'
import { canViewDNA } from '../utils/auth'
import { aiValidateSave, confirmSaveProblems, buildSpouseText, localSpouseProblems, mergeProblems } from '../utils/aiCheck'
import { MARITAL_OPTIONS, parseSpouseSortOrder, spouseOrderRange } from '../utils/spouseStatus'
import { SON_IN_LAW_OPTIONS, normalizeSonInLawType } from '../utils/sonInLaw'
import { hasCoord, fmtCoord } from '../utils/geo'
import MapPicker from './MapPicker.vue'

const HOURS = ['子', '丑', '寅', '卯', '辰', '巳', '午', '未', '申', '酉', '戌', '亥']

const props = defineProps({
  memberId: { type: [Number, String], required: true },
  // 被加配偶的成员性别（1=男 2=女）：只有女性成员（女儿）的配偶才显示「入赘 / 女婿」选项
  memberGender: { type: Number, default: 0 },
  spouses: { type: Array, default: () => [] } // 该成员现有配偶（正配/继配/婚次校验用）
})
// 只有「女儿」（gender=2）的配偶才有入赘/女婿概念；儿子（男）的配偶不显示该选项。
// 女儿配偶：隐藏「类型（正配/继配/侧室）」下拉，只显示「入赘/女婿」，保存时 type 固定为正配。
const showSonInLawOption = computed(() => Number(props.memberGender) === 2)
const emit = defineEmits(['saved'])

const visible = ref(false)
const spouseForm = reactive({})
const spouseSaving = ref(false)
const spouseInitBirthDate = ref('')
const spouseInitDeathDate = ref('')

// 葬地地图打点：只作用于当前配偶表单；墓址为空先拦住，不拿成员或别的配偶的记录顶替
const burialMapVisible = ref(false)
const burialHasCoord = computed(() => hasCoord(spouseForm.burial_lng, spouseForm.burial_lat))
function openBurialMap() {
  if (!String(spouseForm.burial_place || '').trim()) {
    ElMessage.warning('请先填写葬地')
    return
  }
  burialMapVisible.value = true
}
function onBurialPicked(p) {
  spouseForm.burial_lng = Number(p.lng) || 0
  spouseForm.burial_lat = Number(p.lat) || 0
  ElMessage.success(`已选点：${fmtCoord(spouseForm.burial_lng, spouseForm.burial_lat)}`)
}
function clearBurialCoord() {
  spouseForm.burial_lng = 0
  spouseForm.burial_lat = 0
  ElMessage.success('已清除葬地坐标（保存后生效）')
}

// 「另一位」正配：新增时=已有任何正配；编辑时=除本人外还有正配（只提示，不改任何已有数据）
const hasOtherOriginalSpouse = computed(() => props.spouses.some(s => s.type === '正配' && Number(s.id) !== Number(spouseForm.id || 0)))
const zhengpeiOptionLabel = computed(() => (hasOtherOriginalSpouse.value ? '正配（已有正配，通常应选继配）' : '正配'))
// 女儿（女性成员）的配偶不显示名分：校验/排序都按「全部正配、婚次 1..N」处理
const orderSpouses = computed(() => showSonInLawOption.value
  ? (props.spouses || []).map(s => ({ ...s, type: '正配' }))
  : (props.spouses || []))
const spouseOrderMax = computed(() => {
  const list = props.spouses || []
  if (!spouseForm.id) return list.length + 1
  const cur = list.find(x => x.id === spouseForm.id)
  return Math.max(list.length, Number(cur && cur.sort_order) || 0, 1)
})
// 弹窗里当前名分可填的婚次区间（正配区块 / 继配区块 / 侧室区块；女儿配偶恒为正配 1..N）
const spouseOrderRangeForForm = computed(() => spouseOrderRange(orderSpouses.value, spouseForm.type, spouseForm.id))

function openSpouseDialog(s = null) {
  if (s) {
    const copy = JSON.parse(JSON.stringify(s))
    copy.birth_calendar = copy.birth_calendar || 'solar'
    copy.death_calendar = copy.death_calendar || 'solar'
    copy.birth_hour = copy.birth_hour || ''
    copy.death_hour = copy.death_hour || ''
    copy.marital_status = copy.marital_status || ''
    copy.son_in_law_type = normalizeSonInLawType(copy.son_in_law_type)
    // 女儿配偶：名分不显示、保存时固定为正配（老数据里的继配也归一）
    if (showSonInLawOption.value) copy.type = '正配'
    copy.sort_order = copy.sort_order > 0 ? String(copy.sort_order) : ''
    // 去世标记（已故/失考/不详…）回显到卒年框，保存时再转回 death_era，避免“留空=在世”误判
    if (isDeathMark(copy.death_era) && !copy.death_gregorian) copy.death_gregorian = String(copy.death_era).trim()
    const lunarB = copy.birth_calendar === 'lunar' ? lunarTextToInput(copy.birth_lunar) : ''
    const lunarD = copy.death_calendar === 'lunar' ? lunarTextToInput(copy.death_lunar || copy.death_era) : ''
    copy.birth_date = lunarB || copy.birth_date || copy.birth_gregorian || ''
    copy.death_date = lunarD || copy.death_date || copy.death_gregorian || ''
    spouseInitBirthDate.value = copy.birth_date
    spouseInitDeathDate.value = copy.death_date
    // 葬地坐标：只取当前配偶自己的字段；老数据没有时归零（0=未打点）
    copy.burial_place = copy.burial_place || ''
    copy.burial_lng = Number(copy.burial_lng) || 0
    copy.burial_lat = Number(copy.burial_lat) || 0
    Object.assign(spouseForm, copy)
  } else {
    // 默认名分按已有配偶推：没有配偶 → 正配；已有配偶（尤其已有正配）→ 继配。
    // 女儿（女性成员）的配偶不显示名分，type 固定为正配，婚次留空 = 自动排最后。
    const defaultType = showSonInLawOption.value ? '正配' : (props.spouses.length === 0 ? '正配' : '继配')
    Object.assign(spouseForm, {
      id: 0, member_id: parseInt(props.memberId),
      surname: '', given_name: '',
      name: '', type: defaultType, family: '', marital_status: '', sort_order: '',
      son_in_law_type: '',
      birth_calendar: 'solar', birth_date: '', birth_hour: '',
      death_calendar: 'solar', death_date: '', death_hour: '',
      birth_gregorian: '', death_gregorian: '',
      occupation: '', education: '', remark: '',
      burial_place: '', burial_lng: 0, burial_lat: 0,
      phone: '', dna_haploid: '', dna_diploid: '', dna_mito: ''
    })
  }
  spouseInitBirthDate.value = spouseForm.birth_date || ''
  spouseInitDeathDate.value = spouseForm.death_date || ''
  visible.value = true
}
defineExpose({ open: openSpouseDialog })

async function saveSpouse() {
  if (spouseSaving.value) return
  // 婚次：正整数 1~N；留空 = 新增排本类最后 / 编辑保持原值；
  // 名分优先：第 1 任只能正配，继配/侧室不能越过正配，超出本名分区间的婚次会被拦
  const curSpouse = spouseForm.id ? props.spouses.find(x => x.id === spouseForm.id) : null
  const keepOrder = !!curSpouse && curSpouse.type === spouseForm.type &&
    String(curSpouse.sort_order || '') === String(spouseForm.sort_order || '').trim()
  const order = parseSpouseSortOrder(spouseForm.sort_order, spouseOrderMax.value, {
    list: orderSpouses.value, type: spouseForm.type, excludeId: spouseForm.id, keep: keepOrder,
    femaleOwner: showSonInLawOption.value
  })
  if (!order.ok) {
    ElMessage.warning(order.message)
    return
  }
  // 新增时硬选「正配」且已有正配（含历史误存的多位）→ 确认一次；取消不写库。
  // 女儿（女性成员）的配偶固定正配、没有名分，不问「应选继配」。
  if (!showSonInLawOption.value && !spouseForm.id && spouseForm.type === '正配' && hasOtherOriginalSpouse.value) {
    try {
      await ElMessageBox.confirm('已有正配，确定再加一位正配吗？通常应为继配', '确认名分', {
        confirmButtonText: '仍然保存', cancelButtonText: '返回修改', type: 'warning'
      })
    } catch (e) {
      return
    }
  }
  await spouseConvertDate()        // 出生换算
  await spouseDeathConvertDate()   // 卒年/卒期换算
  // 葬地清空/坐标不成对 → 坐标一并归零（保存后接口 burial_lng=burial_lat=0，不留「有坐标无葬地」）
  if (!String(spouseForm.burial_place || '').trim() || !hasCoord(spouseForm.burial_lng, spouseForm.burial_lat)) {
    spouseForm.burial_lng = 0
    spouseForm.burial_lat = 0
  }
  const payload = { ...spouseForm }
  payload.name = (payload.surname || '') + (payload.given_name || '')
  payload.sort_order = order.value
  // 入赘/女婿：只有女儿的配偶才有；儿子（男成员）的配偶恒为空（不落库、不显示标签）
  payload.son_in_law_type = showSonInLawOption.value ? normalizeSonInLawType(payload.son_in_law_type) : ''
  // 女儿配偶：名分固定为正配（后端同口径兜底），界面不显示正配/继配/侧室
  payload.type = showSonInLawOption.value ? '正配' : payload.type
  delete payload.birth_date
  delete payload.death_date

  // 新增配偶：保存前校验（编辑不校验）
  if (!spouseForm.id) {
    spouseSaving.value = true
    try {
      const local = localSpouseProblems(spouseForm)
      const ai = await aiValidateSave(buildSpouseText(spouseForm))
      const problems = mergeProblems(local, ai)
      if (problems.length) {
        const goAhead = await confirmSaveProblems(problems)
        if (!goAhead) return // 去修改
      }
    } finally {
      spouseSaving.value = false
    }
  }

  spouseSaving.value = true
  let created = null
  try {
    let r
    if (spouseForm.id) { r = await api.put(`/spouses/${spouseForm.id}`, payload) }
    else { r = await api.post('/spouses', payload) }
    if (r.data && r.data.draft) {
      visible.value = false
      ElMessage.success(r.data.message || '已提交审核')
      emit('saved', { ...(r.data || {}), _draft: true })
      return
    }
    created = r.data || {}
  } catch (e) {
    const msg = e?.response?.data?.error || e.message || '保存失败'
    ElMessage.error('保存失败：' + msg)
    return
  } finally {
    spouseSaving.value = false
  }
  visible.value = false
  ElMessage.success('已保存')
  emit('saved', created)
}

async function spouseConvertDate() {
  const d = (spouseForm.birth_date || '').trim()
  if (d && d === spouseInitBirthDate.value) return
  if (!d) { spouseForm.birth_gregorian = ''; spouseForm.birth_lunar = ''; spouseForm.birth_ganzhi = ''; spouseForm.birth_era = ''; return }
  // 只填年份（YYYY）→ 直接存年份，不转换月日
  const mYear = d.match(/^(\d{4})$/)
  if (mYear) {
    spouseForm.birth_gregorian = mYear[1]
    spouseForm.birth_lunar = ''
    spouseForm.birth_ganzhi = ''
    spouseForm.birth_era = ''
    return
  }
  const m = d.match(/^(\d{4})-(\d{2})-(\d{2})$/); if (!m) return
  if (spouseForm.birth_calendar === 'lunar') {
    const { data } = await api.get(`/lunar/to-solar?y=${m[1]}&m=${m[2]}&d=${m[3]}`)
    spouseForm.birth_gregorian = data.gregorian
    spouseForm.birth_lunar = data.lunar; spouseForm.birth_ganzhi = data.ganzhi; spouseForm.birth_era = data.era + data.eraYear
    ElMessage.success(`公历：${data.gregorian}`)
  } else {
    const { data } = await api.get(`/lunar/convert?y=${m[1]}&m=${m[2]}&d=${m[3]}`)
    spouseForm.birth_gregorian = d
    spouseForm.birth_lunar = data.lunar; spouseForm.birth_ganzhi = data.ganzhi; spouseForm.birth_era = data.era + data.eraYear
    ElMessage.success(`农历：${data.lunar}`)
  }
}

async function spouseDeathConvertDate() {
  const d = (spouseForm.death_date || '').trim()
  if (d && d === spouseInitDeathDate.value) return
  if (!d) {
    spouseForm.death_gregorian = ''
    spouseForm.death_lunar = ''
    spouseForm.death_ganzhi = ''
    spouseForm.death_era = ''
    return
  }
  if (isDeathMark(d)) {
    spouseForm.death_gregorian = d
    spouseForm.death_lunar = ''
    spouseForm.death_ganzhi = ''
    spouseForm.death_era = ''
    return
  }
  const mYear = d.match(/^(\d{4})$/)
  if (mYear) {
    spouseForm.death_gregorian = mYear[1]
    spouseForm.death_lunar = ''
    spouseForm.death_ganzhi = ''
    spouseForm.death_era = ''
    return
  }
  const m = d.match(/^(\d{4})-(\d{2})-(\d{2})$/); if (!m) { spouseForm.death_gregorian = d; return }
  if (spouseForm.death_calendar === 'lunar') {
    const { data } = await api.get(`/lunar/to-solar?y=${m[1]}&m=${m[2]}&d=${m[3]}`)
    spouseForm.death_gregorian = data.gregorian
    spouseForm.death_lunar = data.lunar; spouseForm.death_ganzhi = data.ganzhi; spouseForm.death_era = data.era + data.eraYear
    ElMessage.success(`公历：${data.gregorian}`)
  } else {
    const { data } = await api.get(`/lunar/convert?y=${m[1]}&m=${m[2]}&d=${m[3]}`)
    spouseForm.death_gregorian = d
    spouseForm.death_lunar = data.lunar; spouseForm.death_ganzhi = data.ganzhi; spouseForm.death_era = data.era + data.eraYear
    ElMessage.success(`农历：${data.lunar}`)
  }
}
</script>
