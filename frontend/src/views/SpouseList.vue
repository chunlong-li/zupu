<template>
  <div class="spouse-list">
    <h2 class="serif page-title">配偶资料</h2>

    <div class="toolbar">
      <el-button :type="onlyDeceased ? 'primary' : ''" @click="onlyDeceased = !onlyDeceased">已故（已逝）</el-button>
      <span class="count">{{ shownSpouses.length }} / {{ spouses.length }} 人</span>
    </div>

    <div class="table-responsive">
    <el-table :data="shownSpouses" border stripe v-loading="loading">
      <el-table-column prop="id" label="ID" width="60" />
      <el-table-column label="姓名" width="120">
        <template #default="s">
          <router-link :to="s.row.linked_member_id ? `/member/${s.row.linked_member_id}` : `/spouse/${s.row.id}`" class="member-link">{{ s.row.name || (s.row.surname || '') + (s.row.given_name || '') }}</router-link>
        </template>
      </el-table-column>
      <el-table-column label="类型" width="120">
        <template #default="s">
          <el-tag size="small" class="spouse-type-tag" :type="spouseTypeTone(s.row)">{{ spouseTypeTextOf(s.row) }}</el-tag>
        </template>
      </el-table-column>
      <el-table-column label="婚姻状态" width="110">
        <template #default="s">
          <el-tag v-if="spouseStatusLabel(s.row) !== '在婚'" size="small" type="warning" effect="plain">{{ spouseStatusLabel(s.row) }}</el-tag>
          <el-tag v-else-if="s.row.marital_status" size="small" type="success" effect="plain">在婚</el-tag>
          <span v-else style="color:#909399">在婚</span>
        </template>
      </el-table-column>
      <el-table-column label="丈夫/妻子" width="170">
        <template #default="s">
          <span class="owner-role">{{ ownerRole(s.row.member_id) }}</span>
          <router-link :to="`/member/${s.row.member_id}`" class="member-link">{{ getMemberName(s.row.member_id) }}</router-link>
        </template>
      </el-table-column>
      <el-table-column label="子女" width="70" align="center">
        <template #default="s">{{ s.row.children_count || 0 }}</template>
      </el-table-column>
      <el-table-column prop="family" label="家世" width="120" />
      <el-table-column label="生卒" min-width="180">
        <template #default="s">
          <span>{{ formatLifeDates(s.row) }}</span>
        </template>
      </el-table-column>
      <el-table-column prop="occupation" label="职业" width="110" show-overflow-tooltip>
        <template #default="s">{{ s.row.occupation || '—' }}</template>
      </el-table-column>
      <el-table-column prop="education" label="学历" width="110" show-overflow-tooltip>
        <template #default="s">{{ s.row.education || '—' }}</template>
      </el-table-column>
      <el-table-column prop="remark" label="备注" width="150" show-overflow-tooltip />
    </el-table>
    </div>
  </div>
</template>

<script setup>
import { ref, computed, onMounted } from 'vue'
import api from '../api'
import { formatLifeDates } from '../utils/dateFormat'
import { spouseStatusLabel } from '../utils/spouseStatus'
import { spouseDisplayType } from '../utils/sonInLaw'
import { isDeceased } from '../utils/deceased'

const loading = ref(false)
const spouses = ref([])
// 「已故（已逝）」快捷筛选：一键只看已故，再按取消
const onlyDeceased = ref(false)
const shownSpouses = computed(() =>
  onlyDeceased.value ? spouses.value.filter(s => isDeceased(s)) : spouses.value)
const allMembers = ref([])

async function load() {
  loading.value = true
  try {
    const { data } = await api.get('/members/with-spouses')
    allMembers.value = data || []
    const allSpouses = []
    for (const m of data) {
      if (m.spouses && m.spouses.length) {
        allSpouses.push(...m.spouses)
      }
    }
    spouses.value = allSpouses
  } finally {
    loading.value = false
  }
}

function ownerRole(id) {
  const m = allMembers.value.find(x => x.id === id)
  return m && m.gender === 1 ? '丈夫' : m && m.gender === 2 ? '妻子' : '配偶'
}
function getMemberName(id) {
  const m = allMembers.value.find(x => x.id === id)
  return m ? (m.name || (m.surname || '') + (m.given_name || '')) : `ID:${id}`
}
function getMemberGender(id) {
  const m = allMembers.value.find(x => x.id === id)
  return m ? Number(m.gender) || 0 : 0
}
// 类型列：女儿（女性成员）的配偶显示 入赘/女婿（未标=女婿），男性配偶仍显示 正配/继配/侧室
function spouseTypeTextOf(row) {
  return spouseDisplayType(row, getMemberGender(row && row.member_id), '配')
}
function spouseTypeTone(row) {
  const g = getMemberGender(row && row.member_id)
  if (Number(g) === 2) return spouseTypeTextOf(row) === '入赘' ? 'warning' : 'info'
  return row.type === '正配' ? 'danger' : row.type === '继配' ? 'warning' : 'info'
}

onMounted(load)
</script>

<style scoped>
.page-title { font-size: 20px; margin-bottom: 16px; }
.toolbar { display: flex; align-items: center; gap: 12px; margin-bottom: 12px; }
.count { color: #909399; font-size: 13px; }
.era { color: #8c5a3c; font-size: 12px; margin-left: 4px; }
.owner-role { color: #8c5a3c; margin-right: 6px; }
.member-link { color: #3a3226; text-decoration: none; }
.member-link:hover { color: #8c5a3c; text-decoration: underline; }
.table-responsive { overflow-x: auto; -webkit-overflow-scrolling: touch; }
</style>