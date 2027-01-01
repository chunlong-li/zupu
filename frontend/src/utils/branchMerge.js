// 同名房支合并（PR #8 后续）前端纯逻辑：候选目标筛选与路径标签。
// 后端 POST /branches/:id/merge {target_id, dry_run} 只允许同名、
// 目标不能是源房支的下级；前端先按同一口径筛候选，避免选到必被拒的目标。

function isDescendantOf(branch, ancestor) {
  if (!branch || !ancestor) return false
  const bp = String(branch.path || branch.id || '')
  const ap = String(ancestor.path || ancestor.id || '')
  if (bp && ap && bp.startsWith(ap + '.')) return true
  // path 异常时沿 parent 链兜底由调用方传入的 branches 判定（见 sameNameTargets）
  return false
}

// 同名候选目标：同名（去首尾空格）、不是自己、不是源房支的下级。
// 多个候选时由用户在弹窗里选择，不默认取第一个直接合并。
export function sameNameTargets(branches, row) {
  const list = branches || []
  if (!row) return []
  const byId = new Map(list.map(b => [b.id, b]))
  const isDesc = (b) => {
    if (isDescendantOf(b, row)) return true
    let pid = b.parent_id || 0
    for (let hops = 0; pid && hops < 100; hops++) {
      if (pid === row.id) return true
      const parent = byId.get(pid)
      if (!parent) break
      pid = parent.parent_id || 0
    }
    return false
  }
  return list.filter(b =>
    b.id !== row.id &&
    String(b.name || '').trim() === String(row.name || '').trim() &&
    !isDesc(b)
  )
}

// 房支全路径标签：宗谱房 / 长房 · 正房（同名候选靠上级链 + 名讳区分）
export function branchPathLabel(branches, branch) {
  if (!branch) return ''
  const byId = new Map((branches || []).map(b => [b.id, b]))
  const parts = []
  let cur = branch
  for (let hops = 0; cur && hops < 100; hops++) {
    parts.unshift(cur.name + (cur.subtitle ? ' · ' + cur.subtitle : ''))
    cur = cur.parent_id ? byId.get(cur.parent_id) : null
  }
  return parts.join(' / ')
}

// 候选目标下拉标签：全路径 + 直属成员数 + id（同名同路径时也能分清）
export function mergeTargetLabel(branches, branch) {
  if (!branch) return ''
  return `${branchPathLabel(branches, branch)}（直属 ${branch.count || 0} 人，#${branch.id}）`
}
