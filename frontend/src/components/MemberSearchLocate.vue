<template>
  <!-- 可视化视图搜索定位（共享）：输入即出候选下拉，每条带直系关系消歧
       （姓名 · 父亲/生母/嗣父/岳父 · 第N世字辈 · 房支），点选才定位；
       回车/定位按钮：唯一候选直接定位，多候选不乱选、提示从候选里选。
       用法：<MemberSearchLocate :members="visibleMembers" :all-members="members"
               :branches="branches" @select="locateMember" /> -->
  <span class="member-search-locate" @keyup.enter="onEnter">
    <el-autocomplete
      ref="acRef"
      v-model="keyword"
      :fetch-suggestions="fetchSuggestions"
      :trigger-on-focus="false"
      :highlight-first-item="false"
      :debounce="0"
      :placeholder="placeholder"
      :size="size || undefined"
      :style="{ width }"
      value-key="value"
      clearable
      popper-class="member-search-popper"
      @select="onSelect"
    >
      <template #default="{ item }">
        <span class="ms-name">{{ item.name }}<span v-if="item.member.zi" class="ms-zi">（字{{ item.member.zi }}）</span></span>
        <span class="ms-meta"> · {{ item.relation }} · {{ item.generation }} · {{ item.branch }}</span>
      </template>
    </el-autocomplete>
    <el-button :type="buttonType || undefined" :size="size || undefined" @click="doLocate">定位</el-button>
  </span>
</template>

<script setup>
import { ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import { searchMemberCandidates } from '../utils/memberSearch'

const props = defineProps({
  // 候选池：各视图当前可见成员（visibleMembers / members），保证点选的人图上有节点
  members: { type: Array, default: () => [] },
  // 直系关系查找全量（父亲被房支筛掉时标签仍写得出父亲名）；不传则用候选池
  allMembers: { type: Array, default: null },
  branches: { type: Array, default: () => [] },
  placeholder: { type: String, default: '搜索姓名/字号' },
  width: { type: String, default: '200px' },
  size: { type: String, default: '' },
  buttonType: { type: String, default: 'primary' }
})
const emit = defineEmits(['select'])

const keyword = ref('')
const acRef = ref(null)
// 已点选定位过的人：输入框还停在他的姓名时再按回车/定位，仍定位他本人，
// 不会因为同名多候选又弹「请选择」（改了输入内容即失效）
const selected = ref(null) // { id, name }
let selectedAt = 0

watch(keyword, v => {
  if (selected.value && String(v || '').trim() !== selected.value.name) selected.value = null
})

function candidates(kw, limit) {
  return searchMemberCandidates(props.members, kw, {
    allMembers: props.allMembers || props.members,
    branches: props.branches,
    limit
  })
}

function fetchSuggestions(query, cb) {
  cb(candidates(query, 50))
}

function locate(candidate) {
  selected.value = { id: candidate.id, name: candidate.name }
  selectedAt = Date.now()
  keyword.value = candidate.name
  emit('select', candidate.member)
}

function onSelect(item) {
  if (item && item.member) locate(item)
}

function onEnter(e) {
  // 输入法选词的回车不算定位；方向键选中候选后回车已由 el-autocomplete 触发 select，
  // 紧随其后的 keyup.enter 不要再走一遍多候选提示
  if (e && (e.isComposing || e.keyCode === 229)) return
  if (Date.now() - selectedAt < 400) return
  doLocate()
}

function doLocate() {
  const kw = keyword.value.trim()
  if (!kw) return
  // 还停在刚点选的人名上：定位他本人（同名也不乱跳到别人）
  if (selected.value && kw === selected.value.name) {
    const hit = (props.members || []).find(m => Number(m.id) === selected.value.id)
    if (hit) { emit('select', hit); return }
  }
  const all = candidates(kw, Infinity)
  if (!all.length) { ElMessage.warning('未找到匹配成员'); return }
  if (all.length === 1) { locate(all[0]); return }
  // 多候选：不取第一个乱选，提示并展开下拉让用户点选
  ElMessage.warning(`找到 ${all.length} 位匹配成员，请从下拉候选中选择（看父亲/世代/房支区分）`)
  if (acRef.value) {
    // 点「定位」按钮会让输入框先失焦并关闭下拉（el-autocomplete 的 blur 延时关闭），
    // 延后一拍再聚焦/拉候选，否则提示完下拉是关着的、用户看不到候选。
    setTimeout(() => {
      if (!acRef.value) return
      acRef.value.focus()
      // focus 时 trigger-on-focus=false 不自动出候选，手动拉一次展开下拉
      if (typeof acRef.value.getData === 'function') acRef.value.getData(kw)
    }, 20)
  }
}
</script>

<style scoped>
.member-search-locate {
  display: inline-flex;
  align-items: center;
  gap: 8px;
}
</style>

<style>
/* 候选下拉 teleported 到 body，须用全局样式 + popper-class 限定；
   标签较长（姓名·父亲·世代·房支），放宽并允许换行，别截断消歧信息 */
.member-search-popper {
  min-width: 340px;
  max-width: 92vw;
}
.member-search-popper .el-autocomplete-suggestion__list li {
  height: auto;
  line-height: 1.5;
  padding: 6px 12px;
  white-space: normal;
  word-break: break-all;
}
.member-search-popper .ms-name {
  font-weight: 600;
}
.member-search-popper .ms-zi {
  font-weight: 400;
}
.member-search-popper .ms-meta {
  color: var(--el-text-color-secondary, #909399);
  font-size: 12px;
}
</style>
