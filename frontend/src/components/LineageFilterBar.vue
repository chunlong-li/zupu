<template>
  <div class="lineage-filter">
    <div class="lf-block" :class="{ active: appliedGen }">
      <div class="lf-title">① 世代范围<span v-if="visibleCount !== null" class="lf-count">当前显示 {{ visibleCount }} 人</span></div>
      <div class="lf-row">
        <el-select v-model="genFrom" size="small" clearable placeholder="起世（不限）" class="lf-grow">
          <el-option v-for="o in genOptions" :key="o.value" :label="o.label" :value="o.value" />
        </el-select>
        <span class="lf-sep">—</span>
        <el-select v-model="genTo" size="small" clearable placeholder="止世（不限）" class="lf-grow">
          <el-option v-for="o in genOptions" :key="o.value" :label="o.label" :value="o.value" />
        </el-select>
      </div>
      <div class="lf-row lf-actions-row">
        <el-button size="small" type="danger" plain @click="clearAll">清除全部筛选</el-button>
        <span class="lf-actions">
          <el-button size="small" :type="genDirty ? 'primary' : 'default'" @click="confirmGen">确认</el-button>
          <el-button size="small" plain @click="clearGen">清除</el-button>
        </span>
      </div>
    </div>
    <div class="lf-block" :class="{ active: appliedNeighborhood }">
      <div class="lf-title">② 选人 · 前后辈 · 上行线<span class="lf-hint">上行线自动变红</span></div>
      <div class="lf-row">
        <el-select v-model="focusId" size="small" filterable clearable placeholder="输入姓名搜索选人" class="lf-grow">
          <el-option v-for="o in options" :key="o.id" :label="o.label" :value="o.id" />
        </el-select>
      </div>
      <div class="lf-row lf-actions-row">
        <span class="lf-gens">
          <span class="lf-sep">上</span>
          <el-input-number v-model="up" size="small" :min="0" :max="50" controls-position="right" class="lf-num" />
          <span class="lf-sep">辈&nbsp;&nbsp;下</span>
          <el-input-number v-model="down" size="small" :min="0" :max="50" controls-position="right" class="lf-num" />
          <span class="lf-sep">辈</span>
        </span>
        <span class="lf-actions">
          <el-button size="small" :type="neighborhoodDirty ? 'primary' : 'default'" :disabled="!focusId" @click="confirmNeighborhood">确认</el-button>
          <el-button size="small" plain @click="clearNeighborhood">清除</el-button>
        </span>
      </div>
      <div v-if="appliedNeighborhood" class="lf-applied">已生效：只显示前后辈 {{ neighborhoodCount }} 人</div>
    </div>
    <div class="lf-block" :class="{ active: appliedRelation }">
      <div class="lf-title">③ 两人关系（称谓）</div>
      <div class="lf-row">
        <el-select v-model="personA" size="small" filterable clearable placeholder="甲：输入姓名" class="lf-grow">
          <el-option v-for="o in options" :key="o.id" :label="o.label" :value="o.id" />
        </el-select>
        <el-select v-model="personB" size="small" filterable clearable placeholder="乙：输入姓名" class="lf-grow">
          <el-option v-for="o in options" :key="o.id" :label="o.label" :value="o.id" />
        </el-select>
      </div>
      <div class="lf-row lf-actions-row">
        <span v-if="appliedRelation" class="lf-applied">已生效：只显示关系路径 {{ relationPathCount }} 人</span>
        <span class="lf-actions">
          <el-button size="small" :type="relationDirty ? 'primary' : 'default'" :disabled="!personA || !personB" @click="confirmRelation">确认</el-button>
          <el-button size="small" plain @click="clearRelation">清除</el-button>
        </span>
      </div>
      <div v-if="relation" class="lf-relation">{{ relation }}</div>
    </div>
    <div class="lf-block" :class="{ active: kinMode }">
      <div class="lf-title">④ 五服 / 九族</div>
      <div class="lf-row">
        <el-select v-model="kinFocusId" size="small" filterable clearable placeholder="输入姓名搜索选人" class="lf-grow">
          <el-option v-for="o in options" :key="o.id" :label="o.label" :value="o.id" />
        </el-select>
      </div>
      <div class="lf-row lf-actions-row">
        <span class="lf-actions lf-actions-left">
          <el-button size="small" :type="kinMode === 'wufu' ? 'primary' : 'default'" :disabled="!kinFocusId" @click="toggleKin('wufu')">五服{{ kinMode === 'wufu' ? ' ✓' : '' }}</el-button>
          <el-button size="small" :type="kinMode === 'jiuzu' ? 'success' : 'default'" :disabled="!kinFocusId" @click="toggleKin('jiuzu')">九族{{ kinMode === 'jiuzu' ? ' ✓' : '' }}</el-button>
        </span>
        <span v-if="!kinFocusId" class="lf-sep">先选人，再点五服/九族</span>
      </div>
      <div v-if="kinFocusId && kinMode" :class="kinMode === 'jiuzu' ? 'lf-jiuzu' : 'lf-wufu'">{{ kinMode === 'jiuzu' ? '九族' : '五服' }}内共 {{ kinCount }} 人（只显示范围内+本人，已加背景色；再按一次取消）</div>
    </div>
  </div>
</template>

<script setup>
import { ref, computed, watch } from 'vue'
import {
  buildParentMap, buildChildrenMap, generationRangeIds, generationOptions, normalizeGenerationRange,
  ancestorChain, neighborhoodIds, relationPathIds, relationText, intersectIdSets, memberOptionLabels,
  wufuSet, jiuzuSet, toggleKinMode, kinVisibleIds
} from '../utils/lineageFilter'

const props = defineProps({
  members: { type: Array, default: () => [] },
  ruzhuiHangOn: { type: Boolean, default: true }
})
const emit = defineEmits(['change'])

// 各块 draft（当前选择）与 applied（已生效快照）分离：点「确认」才把 draft 快照为 applied，
// 之后改选择不影响已生效范围；「清除」只清本块 draft+applied。各块互不串扰，
// visibleIds 仍是各已生效块的交集。五服/九族无确认步，按钮互斥切换即生效/取消。

// ① 世代范围：下拉选实际世代，确认才生效
const genFrom = ref(null)
const genTo = ref(null)
const appliedGen = ref(null) // { from, to }（任一可为 null=该端不限）| null=本块不过滤
const genOptions = computed(() => generationOptions(props.members))
const genDirty = computed(() => {
  const draft = normalizeGenerationRange(genFrom.value, genTo.value)
  if (!appliedGen.value) return draft.from !== null || draft.to !== null
  return draft.from !== appliedGen.value.from || draft.to !== appliedGen.value.to
})
function confirmGen() {
  const range = normalizeGenerationRange(genFrom.value, genTo.value) // 起>止自动交换纠正
  genFrom.value = range.from
  genTo.value = range.to
  appliedGen.value = (range.from === null && range.to === null) ? null : range
}
function clearGen() {
  genFrom.value = null
  genTo.value = null
  appliedGen.value = null
}

// ② 选人 · 前后辈：上行线高亮随当前 focusId 即时变红；确认才只显示前后辈（快照）
const focusId = ref(null)
const up = ref(3)
const down = ref(3)
const appliedNeighborhood = ref(null) // { focusId, up, down } | null
const neighborhoodDirty = computed(() => {
  if (!focusId.value) return false
  const a = appliedNeighborhood.value
  return !a || a.focusId !== focusId.value || a.up !== up.value || a.down !== down.value
})
function confirmNeighborhood() {
  if (!focusId.value) return
  appliedNeighborhood.value = { focusId: focusId.value, up: up.value, down: down.value }
}
function clearNeighborhood() {
  focusId.value = null
  appliedNeighborhood.value = null
}

// ③ 两人关系：称谓/关系文字即时显示；确认才只显示关系路径（快照甲乙）
const personA = ref(null)
const personB = ref(null)
const appliedRelation = ref(null) // { a, b } | null
const relationDirty = computed(() => {
  if (!personA.value || !personB.value) return false
  const a = appliedRelation.value
  return !a || a.a !== personA.value || a.b !== personB.value
})
function confirmRelation() {
  if (!personA.value || !personB.value) return
  appliedRelation.value = { a: personA.value, b: personB.value }
}
function clearRelation() {
  personA.value = null
  personB.value = null
  appliedRelation.value = null
}

// ④ 五服 / 九族：本块自带选人，不再依赖 ②；两按钮互斥切换，按哪个只显示哪个
const kinFocusId = ref(null)
const kinMode = ref('') // '' | 'wufu' 五服 | 'jiuzu' 九族
function toggleKin(mode) { kinMode.value = toggleKinMode(kinMode.value, mode) }
// 清掉选人即取消五服/九族筛选（按钮随即禁用，避免已生效范围无从取消）
watch(kinFocusId, (id) => { if (!id) kinMode.value = '' })

// 同名提示以关系名称为主（父：某某 · 子：某某），世代只作无关系时的回退
const options = computed(() => memberOptionLabels(props.members))

const parentMap = computed(() => buildParentMap(props.members, { ruzhuiHangOn: props.ruzhuiHangOn }))
const childrenMap = computed(() => buildChildrenMap(parentMap.value))

const relation = computed(() => {
  if (!personA.value || !personB.value) return ''
  return relationText(props.members, parentMap.value, personA.value, personB.value)
})

const wufuIds = computed(() => (kinMode.value === 'wufu' && kinFocusId.value)
  ? wufuSet(parentMap.value, childrenMap.value, kinFocusId.value, props.members) : new Set())
const jiuzuIds = computed(() => (kinMode.value === 'jiuzu' && kinFocusId.value)
  ? jiuzuSet(parentMap.value, childrenMap.value, kinFocusId.value, props.members) : new Set())
const kinCount = computed(() => kinMode.value === 'jiuzu' ? jiuzuIds.value.size : wufuIds.value.size)

// 已生效块各自的可见集（null=本块不过滤）
const neighborhoodSet = computed(() => appliedNeighborhood.value
  ? neighborhoodIds(parentMap.value, childrenMap.value,
      appliedNeighborhood.value.focusId, appliedNeighborhood.value.up, appliedNeighborhood.value.down, props.members)
  : null)
const neighborhoodCount = computed(() => neighborhoodSet.value ? neighborhoodSet.value.size : 0)
const relationSet = computed(() => {
  if (!appliedRelation.value) return null
  const { a, b } = appliedRelation.value
  return relationPathIds(props.members, parentMap.value, a, b) || new Set([Number(a), Number(b)])
})
const relationPathCount = computed(() => relationSet.value ? relationSet.value.size : 0)

const state = computed(() => {
  const sets = []
  if (appliedGen.value) sets.push(generationRangeIds(props.members, appliedGen.value.from, appliedGen.value.to))
  if (neighborhoodSet.value) sets.push(neighborhoodSet.value)
  if (relationSet.value) sets.push(relationSet.value)
  if (kinMode.value && kinFocusId.value) {
    sets.push(kinVisibleIds(kinMode.value === 'jiuzu' ? jiuzuIds.value : wufuIds.value, kinFocusId.value))
  }
  const visibleIds = intersectIdSets(sets)
  const highlightIds = new Set()
  // 上行线随 ② 当前选人即时变红（与已生效前后辈快照无关）
  if (focusId.value) ancestorChain(parentMap.value, focusId.value).forEach(id => highlightIds.add(id))
  // 关系路径高亮随 ③ 当前甲乙即时变（与已生效路径快照无关）
  if (personA.value && personB.value) {
    const path = relationPathIds(props.members, parentMap.value, personA.value, personB.value)
    if (path) path.forEach(id => highlightIds.add(id))
  }
  return { visibleIds, highlightIds, wufuIds: wufuIds.value, jiuzuIds: jiuzuIds.value, relationText: relation.value }
})

const visibleCount = computed(() => state.value.visibleIds ? state.value.visibleIds.size : null)

watch(state, (s) => emit('change', s), { immediate: true })

function clearAll() {
  clearGen()
  clearNeighborhood()
  clearRelation()
  kinFocusId.value = null
  kinMode.value = ''
}
</script>

<style scoped>
.lineage-filter { display: grid; grid-template-columns: repeat(auto-fit, minmax(300px, 1fr)); gap: 10px; margin-bottom: 10px; font-size: 13px; }
.lf-block { display: flex; flex-direction: column; gap: 7px; border: 1.5px solid #e0d2ba; border-radius: 10px; background: #fffdf7; padding: 8px 12px 10px; }
.lf-block.active { border-color: #c0392b; background: #fdf3ec; box-shadow: 0 0 0 2px rgba(192,57,43,.15); }
.lf-title { display: flex; align-items: baseline; gap: 8px; font-weight: 700; color: #8c5a3c; font-size: 13px; line-height: 20px; }
.lf-block.active .lf-title { color: #c0392b; }
.lf-hint { color: #b09a80; font-size: 11px; font-weight: 400; }
.lf-row { display: flex; align-items: center; gap: 6px; flex-wrap: wrap; }
.lf-grow { flex: 1 1 0; min-width: 110px; }
.lf-actions-row { min-height: 24px; }
.lf-actions { display: inline-flex; gap: 6px; margin-left: auto; }
.lf-actions-left { margin-left: 0; }
.lf-actions .el-button, .lf-actions-row > .el-button { margin-left: 0; }
.lf-gens { display: inline-flex; align-items: center; gap: 5px; flex-wrap: nowrap; }
.lf-num { width: 78px; }
.lf-sep { color: #999; font-size: 12px; white-space: nowrap; }
.lf-relation { color: #8c2b1e; font-weight: 600; line-height: 1.5; }
.lf-count { color: #b35c00; font-weight: 600; font-size: 12px; }
.lf-applied { color: #c0392b; font-weight: 600; font-size: 12px; }
.lf-wufu { color: #b35c00; font-weight: 600; font-size: 12px; line-height: 1.5; }
.lf-jiuzu { color: #1e7d4f; font-weight: 600; font-size: 12px; line-height: 1.5; }
</style>
