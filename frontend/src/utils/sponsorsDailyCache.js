// 「关于我们 → 赞助名单」每日拉取控制（唯一入口；AboutView 与单测共用）
//
// 口径（属主 2027-01-01）：族谱每过 24 点（本地时区的新一天）之后的**第一次**打开赞助列表，
// 才去更新网关读一次名单；当天其余时间用当天缓存，**不再请求**。
// 后端已按数据库里的日期「一天只打一次网关」（多人/多浏览器共享），这里按浏览器记录只是省请求。
//
// 落盘位置（localStorage，按浏览器/设备各自记录）：
//   sponsors_fetched_day     = 'YYYY-MM-DD'  —— 最近一次「已尝试拉取」的本地日期
//   sponsors_fetched_payload = JSON          —— 当天拿到的名单（含 day / fetched_at / sponsors / thanks / …）
//
// 判定：
//   · sponsors_fetched_day === 今天 → 当天已尝试过（成功或失败），**不再请求**：
//       有 payload 就渲染它；没有（当天失败 / 数据损坏）就保持内置静态名单。
//   · 否则 = 当天第一次 → 由调用方请求一次 `/api/about/sponsors`（不带 refresh=1）：
//       成功 saveSponsorsDay(storage, payload, today)；失败 saveSponsorsDay(storage, null, today)。
//     失败也记当天 → 网关挂掉/离线时不会每次打开都等 3 秒、也不会一天内反复打网关，第二天第一次再试。
//
// 时间基准是**浏览器本地时区**（new Date() 的年月日），不是 UTC：用户过了本地 24 点就算新的一天。
// localStorage 不可用（隐私模式/被禁用/配额满）时退回模块内存，至少同一页面会话内不重复请求。

export const SPONSOR_DAY_KEY = 'sponsors_fetched_day'
export const SPONSOR_PAYLOAD_KEY = 'sponsors_fetched_payload'
// 最近一次成功从网关拿到的名单（不随日期失效）：跨天离线/网关不可达时用它兜底显示，
// 而不是回落到打包时的内置静态名单（属主 2027-01-01 要求：连不上网络显示最后一次更新的名单）
export const SPONSOR_LAST_KEY = 'sponsors_last_payload'

const PROBE_KEY = '__zupu_sponsors_probe__'

// localStorage 写不进去时的内存兜底（只在当前页面生命周期内有效）
let memoryDay = ''
let memoryPayload = null
let memoryLastPayload = null

// localDayString 本地时区的「今天」→ 'YYYY-MM-DD'（本地 24 点翻篇，不是 UTC 24 点）
export function localDayString(now = new Date()) {
  const d = now instanceof Date ? now : new Date(now)
  if (Number.isNaN(d.getTime())) return ''
  const y = d.getFullYear()
  const m = String(d.getMonth() + 1).padStart(2, '0')
  const day = String(d.getDate()).padStart(2, '0')
  return `${y}-${m}-${day}`
}

function safeGet(storage, key) {
  try {
    return storage ? storage.getItem(key) : null
  } catch (e) {
    return null
  }
}

function safeSet(storage, key, value) {
  try {
    if (!storage) return false
    storage.setItem(key, value)
    return true
  } catch (e) {
    return false
  }
}

// storageUsable 探一下 localStorage 能不能读写（隐私模式 / 被禁用 / 配额满都会抛错）；结果按 storage 缓存
const usableCache = new WeakMap()
function storageUsable(storage) {
  if (!storage) return false
  if (usableCache.has(storage)) return usableCache.get(storage)
  let ok = false
  try {
    storage.setItem(PROBE_KEY, '1')
    storage.removeItem(PROBE_KEY)
    ok = true
  } catch (e) {
    ok = false
  }
  usableCache.set(storage, ok)
  return ok
}

// parsePayload 读当天名单（必须是「当天的」记录，跨天的旧 payload 直接丢）
function parsePayload(raw, today) {
  if (!raw) return null
  try {
    const p = JSON.parse(raw)
    if (!p || typeof p !== 'object') return null
    if (p.day !== today) return null
    return p
  } catch (e) {
    return null
  }
}

// readSponsorsDay 读「今天是否已经拉过」→ { attempted, payload }
//   attempted=false：今天还没拉过（含跨天后），调用方应去网关拉一次；
//   attempted=true ：今天已尝试过，**不要再请求**；payload 为 null 表示当天失败（用内置静态名单）。
export function readSponsorsDay(storage, today = localDayString()) {
  if (!today) return { attempted: false, payload: null }
  const usable = storageUsable(storage)
  const day = usable ? safeGet(storage, SPONSOR_DAY_KEY) : memoryDay
  if (day !== today) return { attempted: false, payload: null }
  if (!usable) {
    return { attempted: true, payload: memoryPayload && memoryPayload.day === today ? memoryPayload : null }
  }
  const todayPayload = parsePayload(safeGet(storage, SPONSOR_PAYLOAD_KEY), today)
  if (todayPayload) return { attempted: true, payload: todayPayload }
  // 当天拉取失败（payload=null）：回落到「最近一次成功」的名单，别再退回内置静态
  return { attempted: true, payload: readLastSponsorsPayload(storage) }
}

// readLastSponsorsPayload 读最近一次成功拿到的名单（不限当天；离线兜底用）
export function readLastSponsorsPayload(storage) {
  const usable = storageUsable(storage)
  const raw = usable ? safeGet(storage, SPONSOR_LAST_KEY) : null
  if (!raw) return usable ? null : memoryLastPayload
  try {
    const p = JSON.parse(raw)
    return p && typeof p === 'object' ? p : null
  } catch (e) {
    return null
  }
}

// saveSponsorsDay 记录「今天已尝试」；payload 传 null 表示当天尝试失败（当天不再重试）
export function saveSponsorsDay(storage, payload, today = localDayString()) {
  if (!today) return
  const record = payload && typeof payload === 'object' ? { ...payload, day: today } : null
  if (storageUsable(storage)) {
    // 先存结果、再记日期：中途崩了顶多当天再拉一次，不会出现「记了日期却没名单」
    if (record) {
      safeSet(storage, SPONSOR_PAYLOAD_KEY, JSON.stringify(record))
      safeSet(storage, SPONSOR_LAST_KEY, JSON.stringify(record))
    }
    safeSet(storage, SPONSOR_DAY_KEY, today)
    memoryDay = ''
    memoryPayload = null
    return
  }
  memoryDay = today
  memoryPayload = record
  if (record) memoryLastPayload = record
}

// clearSponsorsDay 清掉当天记录（排查 / 测试用；正常流程不会调）
export function clearSponsorsDay(storage) {
  try {
    if (storage) {
      storage.removeItem(SPONSOR_DAY_KEY)
      storage.removeItem(SPONSOR_PAYLOAD_KEY)
    }
  } catch (e) { /* ignore */ }
  memoryDay = ''
  memoryPayload = null
}
