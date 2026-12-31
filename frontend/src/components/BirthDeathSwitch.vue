<template>
  <span class="bd-switch no-print" :title="on
    ? '生卒显示中：有具体生/卒日期（含时辰）的人图上写日期，已逝者带「卒」标/压暗色；只有已故标记、无具体日期的人不写裸「卒/失考」'
    : '生卒已隐藏：生年卒年、已逝「卒」标与压暗色都不显示'">
    <span class="bd-label">生卒</span>
    <el-switch v-model="on" size="small" @change="onChange" />
    <span class="bd-status" :class="{ off: !on }">{{ birthDeathStatusText(on) }}<template v-if="datedCount != null"> · 有日期 {{ datedCount }} 人</template></span>
  </span>
</template>
<script setup>
import { computed, onMounted } from 'vue'
import { ElMessage } from 'element-plus'
import { birthDeathStatusText, loadShowBirthDeath, saveShowBirthDeath, showBirthDeathState } from '../utils/birthDeathSetting'
// datedCount 可选：宿主传有具体生卒日期的人数，开关旁明说打开能多出多少日期；
// 不传也显示「显示中/已隐藏」——多数人无具体日期时图上本就无变化，不能靠图判断生效。
defineProps({ datedCount: { type: Number, default: null } })
const emit = defineEmits(['change'])
// 直接绑共享状态：垂珠页等别处改了生卒开关，本组件与宿主视图同步跟随，
// 不再各存一份、切视图读到旧值（问题3）。
const on = computed({
  get: () => showBirthDeathState.value,
  set: (v) => { showBirthDeathState.value = !!v }
})
onMounted(async () => { emit('change', await loadShowBirthDeath()) })
async function onChange(v) {
  emit('change', v)
  try { await saveShowBirthDeath(v); ElMessage.success(v ? '生卒已显示（含已逝标记；无具体日期者不写裸「卒」）' : '生卒已隐藏（生年卒年与已逝标记都不显示）') }
  catch (e) {
    // 服务器保存失败仍本地生效（birthDeathSetting 已持久化），不回滚
    ElMessage.warning((v ? '生卒已显示' : '生卒已隐藏') + '（本地生效，服务器保存失败）')
  }
}
</script>
<style scoped>
.bd-switch { display: inline-flex; align-items: center; gap: 5px; }
.bd-label { font-size: 12px; color: #8c5a3c; white-space: nowrap; }
.bd-status { font-size: 12px; color: #8c5a3c; white-space: nowrap; }
.bd-status.off { color: #b0a696; }
</style>
