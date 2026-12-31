// 房支/子分支世系图带直系祖先链（属主定论 2026-12-29）：
// 选某个子分支时，所选分支根人物上方补直系祖先链到始祖，单线每代一人、
// 标注「直系祖先」，不带祖先的其他子孙，像老谱简单图一样明白出处。
//
// 后端接口（/members/chuizhu、/members/with-spouses 传 include_ancestors=1）
// 已按同一口径补链并标 direct_ancestor；本工具给「全量取数后本地按房支过滤」
// 的视图（苏式垂吊/垂丝/宝塔本地房支下拉、房支谱）本地补链，口径与后端
// branch_ancestors.go 一致：祖先链沿实际挂靠父上行——
// 主嗣父/养父（过继双挂关时有生父沿生父）> 入赘挂岳父 > 生父/生母 > 嗣祖。

import { lineageParentId } from './lineage.js'
import { adoptHangPlan } from './adoptInfo.js'
import { decorateRuzhuiHang } from './ruzhui.js'

// 实际挂靠父 id（0 = 无，链到此为止）
export function hangParentId(m, all, hang, opts = {}) {
  if (!m) return 0
  const dualHang = opts.dualHang !== false
  const plan = adoptHangPlan(m, () => true)
  const bioId = lineageParentId(m)
  if (plan.primary) {
    if (!dualHang && bioId) return bioId
    return plan.primary.fatherId
  }
  const rz = hang && hang.get(Number(m.id))
  if (rz) return rz.fatherInLawId
  if (bioId) return bioId
  // 无生父/生母：嗣祖承嗣的祖辈即出处
  const ads = Array.isArray(m.adoptions) ? m.adoptions : []
  for (const a of ads) {
    if (a && String(a.kind || '嗣父') === '嗣祖' && Number(a.father_id) > 0) return Number(a.father_id)
  }
  return 0
}

// selected（房支内成员）+ 直系祖先（从 all 全量里沿挂靠父上行补，标 direct_ancestor）。
// 已在 selected 里的祖先不重复；重新进入 selected 时停下（其上行由它自己覆盖）；防环。
export function withDirectAncestors(all, selected, opts = {}) {
  const list = Array.isArray(all) ? all : []
  const sel = Array.isArray(selected) ? selected : []
  if (!list.length || !sel.length) return sel
  const byId = new Map(list.map(m => [Number(m.id), m]))
  const selIds = new Set(sel.map(m => Number(m.id)))
  // 入赘挂岳父复用作者 decorateRuzhuiHang
  const hang = new Map()
  if (opts.ruzhuiHangOn !== false) {
    for (const m of decorateRuzhuiHang(list, list)) {
      if (m && m._ruzhui_attach && Number(m._ruzhui_father_id) > 0) {
        hang.set(Number(m.id), { fatherInLawId: Number(m._ruzhui_father_id) })
      }
    }
  }
  const ancestors = []
  const ancIds = new Set()
  for (const m of sel) {
    const seen = new Set([Number(m.id)])
    let cur = m
    while (cur) {
      const pid = hangParentId(cur, list, hang, opts)
      if (!pid || seen.has(pid)) break
      seen.add(pid)
      if (selIds.has(pid)) break
      const parent = byId.get(pid)
      if (!parent) break
      if (!ancIds.has(pid)) {
        ancIds.add(pid)
        ancestors.push({ ...parent, direct_ancestor: true })
      }
      cur = parent
    }
  }
  return ancestors.length ? [...sel, ...ancestors] : sel
}

export function hasDirectAncestors(list) {
  return (list || []).some(m => m && m.direct_ancestor)
}
