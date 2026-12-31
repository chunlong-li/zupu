// 全站「日期显示口径」三态（settings.date_display_mode，默认 auto）。
//
// 语义：
//   auto（默认）：按各人记录自己的历法显示（birth_calendar/death_calendar='solar' → 公历，空 → 旧谱农历口径）；
//   solar：所有成员/配偶的生卒日期一律按公历/公元显示；
//   lunar：所有成员/配偶的生卒日期一律按农历口径显示。
// 只影响显示口径，不修改数据库里的任何日期值。设置项保存后页面会刷新，本模块重新读取。
import { computed, ref } from 'vue'
import api from '../api/index.js' // 带扩展名：node 单测可直接加载

export const DATE_DISPLAY_MODES = ['auto', 'solar', 'lunar']
export const dateDisplayMode = ref('auto')
// 兼容旧引用：是否「全部按农历」
export const dateDisplayLunar = computed(() => dateDisplayMode.value === 'lunar')

export function normalizeDateDisplayMode(v) {
  return DATE_DISPLAY_MODES.includes(v) ? v : 'auto'
}

export function setDateDisplayMode(v) {
  dateDisplayMode.value = normalizeDateDisplayMode(v)
}

export async function loadDateDisplaySetting() {
  try {
    const { data } = await api.get('/settings/family-surname')
    // 兼容旧后端：没有 date_display_mode 时按旧布尔键换算
    if (data && data.date_display_mode) {
      setDateDisplayMode(data.date_display_mode)
    } else {
      setDateDisplayMode(data && data.date_display_lunar ? 'lunar' : 'auto')
    }
  } catch (e) {
    setDateDisplayMode('auto')
  }
  return dateDisplayMode.value
}
