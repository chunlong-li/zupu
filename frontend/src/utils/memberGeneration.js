// 世代规整（提交前防御，与后端同口径）
//
// 背景（2026-12-23 李渊 id=1 被写成 0 世）：老前端 `props.members || [].find(...)` 的运算符优先级
// bug 让选生父时 generation 变成 NaN → JSON 序列化成 null → Go 反序列化进 int 就是 0。
// 一次误保存就把成员世代清零；所以前端在发请求前把世代规整成合法整数，后端也会兜底。
//
// 口径：内纪世代必须 ≥1 的整数；外纪从 0 起编（外纪 1 世 = 0），允许 0。
//
// 用法：
//   const { blocked, message } = normalizeMemberGeneration(payload, { old: 旧成员对象 })
//   blocked=true  → 不要发请求，把 message 提示给用户（必须显式填对世代）
//   message 非空  → 已自动兜底（不传字段让后端保留旧值 / 取整 / 按 1 兜底），提示用户
export function generationValid(recordType, gen) {
  const n = Number(gen)
  if (!Number.isFinite(n) || !Number.isInteger(n)) return false
  return String(recordType || '').trim() === '外纪' ? n >= 0 : n >= 1
}

export function normalizeMemberGeneration(payload, { old = null } = {}) {
  if (!payload || typeof payload !== 'object') return { blocked: false, message: '' }
  const oldId = Number(old && old.id) || 0
  const isCreate = !oldId
  const rt = String(payload.record_type || (old && old.record_type) || '').trim()
  const waiji = rt === '外纪'
  const floor = waiji ? 0 : 1
  const raw = payload.generation
  const n = Number(raw)

  // 1) 数字（含字符串数字）：合法整数直接用；小数取整后再判断
  if (Number.isFinite(n)) {
    const g = Math.trunc(n)
    if (generationValid(rt, g)) {
      payload.generation = g
      if (g !== n) return { blocked: false, message: `世代已取整为第 ${g} 世` }
      return { blocked: false, message: '' }
    }
  }

  // 2) 非法（NaN / '' / null / 0 / 负数 / 取整后仍不合法）
  const oldGen = Number(old && old.generation)
  const oldOk = Number.isFinite(oldGen) && Number.isInteger(oldGen) && oldGen >= floor
  if (!isCreate && oldOk) {
    // 不传这个字段：后端保留库中原值（双保险）
    delete payload.generation
    return {
      blocked: false,
      message: waiji ? '世代无效，已保留原值' : `世代不能为空或 0，已保留原值（第 ${oldGen} 世）`
    }
  }
  if (!waiji) {
    // 内纪：新增/编辑但旧值也不合法（例如老脏数据 / 从外纪改成内纪）→ 必须显式填对，别默认成 1 世
    return { blocked: true, message: '内纪成员的世代必须 ≥ 1，请先填写世代' }
  }
  // 仅剩：外纪且旧值也不合法 → 按 0（外纪 1 世）兜底
  payload.generation = floor
  return { blocked: false, message: '外纪世代无效，已按 0（外纪 1 世）处理' }
}

// 表单/树里推世代用：把「父世代 + 1」「子世代 - 1」算成合法值，绝不产出 NaN/0（内纪）
// recordType=外纪 时允许 0；否则最小为 1。
export function safeGeneration(value, recordType, fallback = 1) {
  const floor = String(recordType || '').trim() === '外纪' ? 0 : 1
  const n = Number(value)
  if (Number.isFinite(n)) return Math.max(floor, Math.trunc(n))
  const f = Number(fallback)
  if (Number.isFinite(f)) return Math.max(floor, Math.trunc(f))
  return floor
}
