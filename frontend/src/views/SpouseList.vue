<template>
  <div class="spouse-list">
    <h2 class="serif page-title">配偶资料</h2>

    <div class="toolbar">
      <el-button :type="onlyDeceased ? 'primary' : ''" @click="onlyDeceased = !onlyDeceased">只看已故</el-button>
      <span class="count">{{ shownSpouses.length }} / {{ spouses.length }} 人</span>
    </div>

    <div class="table-responsive">
    <el-table :data="shownSpouses" border stripe v-loading="loading">
      <el-table-column prop="id" label="ID" width="60" />
      <el-table-column label="姓名" width="120">
        <template #default="s">
          <router-link :to="`/spouse/${s.row.id}`" class="member-link">{{ s.row.name || (s.row.surname || '') + (s.row.given_name || '') }}</router-link>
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
      <el-table-column label="所属成员" width="140">
        <template #default="s">
          <router-link :to="`/member/${s.row.member_id}`" class="member-link">{{ getMemberName(s.row.member_id) }}</router-link>
        </template>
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
      <el-table-column v-if="canEdit()" label="操作" width="100" fixed="right">
        <template #default="s">
          <el-button size="small" type="warning" plain @click="toggleDeceased(s.row)">{{ isDeceased(s.row) ? '撤销已故' : '设已故' }}</el-button>
        </template>
      </el-table-column>
    </el-table>
    </div>
  </div>
</template>

<script setup>
import { ref, computed, onMounted } from 'vue'
import api from '../api'
import { ElMessage, ElMessageBox } from 'element-plus'
import { canEdit } from '../utils/auth'
import { formatLifeDates } from '../utils/dateFormat'
import { spouseStatusLabel } from '../utils/spouseStatus'
import { spouseDisplayType } from '../utils/sonInLaw'
import { isDeceased, isMarkerOnlyDeceased } from '../utils/deceased'

const loading = ref(false)
const spouses = ref([])
// 「只看已故」快捷筛选：一键只看已故，再按取消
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
        // is_self_record 是 with-spouses 反向补齐的派生记录（与原配偶行同 id），
        // 不是独立配偶资料，列表里只列真实记录，避免重复行
        allSpouses.push(...m.spouses.filter(s => !s.is_self_record))
      }
    }
    spouses.value = allSpouses
  } finally {
    loading.value = false
  }
}

function getMemberName(id) {
  const m = allMembers.value.find(x => x.id === id)
  return m ? (m.name || (m.surname || '') + (m.given_name || '')) : `ID:${id}`
}
function getMemberGender(id) {
  const m = allMembers.value.find(x => x.id === id)
  return m ? Number(m.gender) || 0 : 0
}
// 类型列：女儿（女性成员）的配偶显示 入赘/招赘/嫖赘/由聘子/女婿（未标=女婿），男性配偶仍显示 正配/继配/侧室
function spouseTypeTextOf(row) {
  return spouseDisplayType(row, getMemberGender(row && row.member_id), '配')
}
function spouseTypeTone(row) {
  const g = getMemberGender(row && row.member_id)
  if (Number(g) === 2) return ['入赘', '招赘', '嫖赘', '由聘子'].includes(spouseTypeTextOf(row)) ? 'warning' : 'info'
  return row.type === '正配' ? 'danger' : row.type === '继配' ? 'warning' : 'info'
}

async function toggleDeceased(row) {
  if (isDeceased(row)) {
    if (!isMarkerOnlyDeceased(row)) { ElMessage.warning('有具体去世日期/标记，不能直接撤销，请在编辑里修改'); return }
    try {
      await ElMessageBox.confirm(`确定撤销「${row.name || ''}」的已故标记，恢复在世？`, '撤销已故', { type: 'warning' })
    } catch { return }
    try {
      const { data } = await api.post(`/spouses/${row.id}/unmark-deceased`)
      ElMessage.success(data.updated ? '已撤销已故，恢复在世' : '未改动')
      load()
    } catch (e) { ElMessage.error('操作失败：' + (e?.response?.data?.error || e.message)) }
    return
  }
  try {
    await ElMessageBox.confirm(`确定把「${row.name || ''}」设为已故（卒年不详）？已有具体卒年的不会被覆盖。`, '设为已故', { type: 'warning' })
  } catch { return }
  try {
    const { data } = await api.post(`/spouses/${row.id}/mark-deceased`)
    ElMessage.success(data.updated ? '已设为已故' : '已是已故，未改动')
    load()
  } catch (e) { ElMessage.error('操作失败：' + (e?.response?.data?.error || e.message)) }
}

onMounted(load)
</script>

<style scoped>
.page-title { font-size: 20px; margin-bottom: 16px; }
.toolbar { display: flex; align-items: center; gap: 10px; margin-bottom: 12px; }
.toolbar .count { color: #7a6a52; font-size: 13px; }
.era { color: #8c5a3c; font-size: 12px; margin-left: 4px; }
.member-link { color: #3a3226; text-decoration: none; }
.member-link:hover { color: #8c5a3c; text-decoration: underline; }
.table-responsive { overflow-x: auto; -webkit-overflow-scrolling: touch; }
</style>