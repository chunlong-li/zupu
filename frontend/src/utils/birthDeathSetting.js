// 全视图生卒显示开关：统一设置键沿用 chuizhu_show_death_year（默认开）。
// 关 = 所有视图生年、卒年都不显示（垂珠/牒记/书页/房支谱/各树图详情）。
//
// 共享响应式状态 showBirthDeathState 是各视图的同一口径：
//   · loadShowBirthDeath 每次都向服务器复核（不吃模块缓存）——垂珠页有自己的
//     生卒开关、直接改服务器，切到牒记/树图时若读缓存旧值，生卒会照常显示，
//     开关看起来失效（问题3）；
//   · saveShowBirthDeath 先即时更新共享状态（点了立刻变），保存失败本地持久生效不回滚；
//   · load 与 save 竞态：挂载时发起的复核若在用户切换之后才返回，不得把刚切换的
//     值冲回去（loadSeq 失效旧复核）——否则开关点了又自己跳回去，看起来不生效；
//   · 垂珠页 loadAll 读到服务器值后用 syncShowBirthDeath 同步进来，
//     它的开关也走 saveShowBirthDeath 保存，两边不再各写各的。
import { ref } from 'vue'
import api from '../api/index.js'

export const showBirthDeathState = ref(true)

let cached = null
let apiImpl = api
let loadSeq = 0 // 复核序号：save/sync 后旧的在途 load 结果一律作废
let overrideHealTried = null // 本地覆盖值本会话已尝试回写服务器的值（防每挂载一次 PUT 一次）
const LS_KEY = 'show_birth_death_override'
function localOverride() {
  try { const v = globalThis.localStorage?.getItem(LS_KEY); return v === '1' ? true : v === '0' ? false : null } catch { return null }
}
function setLocalOverride(v) {
  try { if (v === null) globalThis.localStorage?.removeItem(LS_KEY); else globalThis.localStorage?.setItem(LS_KEY, v ? '1' : '0') } catch {}
}

// 设置值解析：后端 GET 返回布尔，但旧库/旧客户端可能存字符串 '1'/'0'/'true'/'false'
// 或数字 1/0，一律按真实含义认；缺失/空串用默认值（生卒/垂珠板块默认开、配偶名稱默认关）。
export function parseSwitchValue(v, defaultOn) {
  if (v === true || v === 1 || v === '1' || v === 'true') return true
  if (v === false || v === 0 || v === '0' || v === 'false') return false
  return !!defaultOn
}

// 开关处即时反馈文案：绝大多数人只有已故标记、无具体生卒日期时，图上日期
// 本就无可显示（既定口径不写裸「卒/失考」），开关旁必须明说当前状态，
// 不能只靠图上有没有多出日期判断生效没有。
export function birthDeathStatusText(on) { return on ? '显示中' : '已隐藏' }

const DEATH_MARKS = ['已逝', '已故', '逝世', '已卒', '殁', '病故', '亡故', '去世', '失考', '不详', '不詳', '未详', '未詳']
const concreteField = (v) => { const t = String(v == null ? '' : v).trim(); return !!t && !DEATH_MARKS.includes(t) }
// 有具体生/卒日期（非标记）的人数：开关提示用，说明打开后图上能多出多少日期。
export function countDatedMembers(list) {
  return (list || []).filter(m => m && (
    concreteField(m.birth_gregorian) || concreteField(m.birth_lunar) || concreteField(m.birth_era) || concreteField(m.birth_ganzhi) ||
    concreteField(m.death_gregorian) || concreteField(m.death_lunar) || concreteField(m.death_era) || concreteField(m.death_ganzhi)
  )).length
}

export function syncShowBirthDeath(on) {
  loadSeq++ // 外部同步/保存后，在途的旧复核不得再覆盖
  cached = !!on
  showBirthDeathState.value = cached
  return cached
}

export async function loadShowBirthDeath() {
  const seq = ++loadSeq
  const ov = localOverride()
  if (ov !== null) {
    const v = syncShowBirthDeath(ov) // 服务器保存失败时的本地生效值，不被复核冲掉
    // 自愈：本地覆盖只因当初保存失败才存在；权限/网络恢复后回写一次服务器并清覆盖，
    // 否则这台浏览器永远不认服务器新值（别处改了开关，这里看起来不生效）。
    if (overrideHealTried !== ov) {
      overrideHealTried = ov
      try {
        await apiImpl.put('/settings/family-surname', { chuizhu_show_death_year: ov })
        if (localOverride() === ov) setLocalOverride(null)
      } catch { /* 仍失败：保留本地覆盖，本会话不再重复回写 */ }
    }
    return v
  }
  try {
    const { data } = await apiImpl.get('/settings/family-surname')
    if (seq !== loadSeq) return showBirthDeathState.value // 复核期间用户已切换：以切换为准
    return syncShowBirthDeath(parseSwitchValue(data && data.chuizhu_show_death_year, true))
  } catch {
    // 取不到时保持当前状态（没有则默认开），不把回落值写进缓存毒化后续复核；
    // 也不得回落成 true 把已关的开关冲开（挂载 emit 会把回落值赋回共享状态）。
    return seq !== loadSeq ? showBirthDeathState.value : (cached !== null ? cached : showBirthDeathState.value)
  }
}

export async function saveShowBirthDeath(on) {
  const v = syncShowBirthDeath(on) // 先即时生效，开关点了必须立刻变
  try {
    await apiImpl.put('/settings/family-surname', { chuizhu_show_death_year: v })
    setLocalOverride(null)
    overrideHealTried = null
  } catch (e) {
    setLocalOverride(v) // 无系统设置权限等保存失败：本地持久生效，不回滚成不管用
    throw e
  }
  return v
}

export function _resetBirthDeathCache() { cached = null; loadSeq++; overrideHealTried = null; showBirthDeathState.value = true; setLocalOverride(null) }
export function _setBirthDeathApiForTest(fake) { apiImpl = fake || api }
