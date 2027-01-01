// 传代树（TestZupuView + public/zupu-test iframe）专属纯工具：建树、同步规划、同步防护。
//
// 为什么单独抽出来：传代树是「可编辑 + 同步写回」的树，和只读世系图不同——
// 显示层挂靠（入赘挂岳父、父不在当前筛选内时当根）一旦被同步当成真实父子关系，
// 就会把岳父写成生父、把世代/排行按挂靠位置重写。这里把建树与规划做成纯函数，
// 防护口径集中在一处并可单测（frontend/tests/testZupuTree.test.mjs）。
//
// 防护标记（随节点 JSON 进 iframe，同步时认）：
//   ruzhuiHang=true + ruzhuiFatherId='m<岳父id>'：入赘挂岳父（显示挂靠）。
//     本人仍在岳父名下时，同步保留库里原 father_id/mother_id/generation/rank，
//     绝不把岳父写成生父；其子嗣按本人正常同步，新加子女世代按显示世代+1。
//   hangGuard='parent-not-in-view'|'cycle'：真实上辈不在当前视图（房支/纪别筛选）
//     或数据成环被断边，本人只能当根显示。同步保留原父母/世代/排行，
//     不能因为「挂在合成根下」就把 father_id 清零。用户在 iframe 里把本人拖到
//     新父名下时，iframe 会清掉 hangGuard，之后按真实换父同步。
import { lineageParentId } from './lineage.js'
import { rankNum, compareSiblings } from './rank.js'
import {
  adoptMarksOf, adoptRowsAll, adoptRowColor, adoptRowLabel, adoptDisplayRow,
  isJiantiao, adoptHangSlots, adoptHangTarget
} from './adoptInfo.js'
import { daughterSpouseLabel } from './sonInLaw.js'
import { decorateRuzhuiHang } from './ruzhui.js'

// 节点 id：本人 = m<成员id>；兼祧副本 = m<成员id>#out（生父支）/ m<成员id>#f<房号>（其余承嗣父那一房）
export const COPY_NODE_RE = /^m(\d+)#/
export const MEMBER_NODE_RE = /^m(\d+)/
export function isCopyNodeId(id) { return COPY_NODE_RE.test(String(id || '')) }
export function memberIdOfNodeId(id) {
  const mm = MEMBER_NODE_RE.exec(String(id || ''))
  return mm ? parseInt(mm[1], 10) : 0
}

// 提取年份：支持 "1980"、"1980-05-20"、"1980年" 等，只取前 4 位数字
export function yearOf(s) {
  if (!s) return ''
  const m = String(s).match(/\d{1,4}/)
  return m ? m[0] : ''
}

// 后端配偶名分 → 传代树 spRoles 称谓（配/继配/侧室；空 = 按次序默认）
export function spouseRoleOfType(t) {
  const v = String(t || '').trim()
  if (v === '继配' || v === '繼配') return '继配'
  if (v === '侧室' || v === '側室' || v === '妾') return '侧室'
  if (v === '正配' || v === '原配') return '配'
  return ''
}

export function kindOfAdopt(a) { return String((a && a.kind) || '').trim() || '嗣父' }

// 传代树只编辑「本谱嗣父/嗣祖」（member_adoptions.father_id>0）；养父与谱外关系保存时原样保留
export function isTreeManagedAdopt(a) {
  const fid = Number(a && a.father_id) || 0
  const kind = kindOfAdopt(a)
  return fid > 0 && (kind === '嗣父' || kind === '嗣祖')
}

// 后端 adoptions → 传代树节点 adoptRel（{id, to:'m<承嗣人id>', kind, name}）
export function adoptRelFromRows(rows) {
  return (Array.isArray(rows) ? rows : []).filter(isTreeManagedAdopt).map(a => ({
    id: Number(a.id) || 0,
    to: 'm' + Number(a.father_id),
    kind: kindOfAdopt(a),
    name: a.father_name || ''
  }))
}

// 传代树里的「嗣」标记与过继配对颜色（与主站同一套 adoptInfo 算法，iframe 只渲染）
export function adoptHeirOf(m) {
  const rows = adoptRowsAll(m)
  if (!rows.length) return { heir: '', color: '', dots: [] }
  const marks = adoptMarksOf(m)
  const primary = adoptDisplayRow(m)
  const treeParent = lineageParentId(m)
  const fosterRows = rows.filter(a => kindOfAdopt(a) === '嗣父')
  const hasYang = rows.some(a => kindOfAdopt(a) === '养父')
  const zuRows = rows.filter(a => kindOfAdopt(a) === '嗣祖')
  let heir = ''
  if (fosterRows.length >= 2) heir = 'jian'
  else if (fosterRows.length === 1 || hasYang) {
    heir = (primary && Number(primary.father_id) === Number(treeParent)) ? 'in' : 'out'
  } else if (zuRows.length) heir = 'zu'
  return { heir, color: marks.color, dots: marks.dots }
}

// 承嗣父一侧：名下有哪些嗣子/养子/嗣孙，各带自己那条关系的颜色
export function buildAdoptSonsMap(members) {
  const ids = new Set(members.map(m => m.id))
  const map = new Map()
  for (const m of members) {
    const rows = adoptRowsAll(m)
    if (!rows.length) continue
    const jt = isJiantiao(m)
    const nm = m.name || ((m.surname || '') + (m.given_name || ''))
    for (const a of rows) {
      const fid = Number(a.father_id) || 0
      if (!fid || !ids.has(fid)) continue
      const kind = kindOfAdopt(a)
      const label = kind === '养父' ? '养子' : (kind === '嗣祖' ? '嗣孙' : '嗣子')
      const text = label + nm + (jt && kind === '嗣父' ? '（兼祧）' : '')
      if (!map.has(fid)) map.set(fid, [])
      map.get(fid).push({ label: text, color: adoptRowColor(m, a, rows), title: adoptRowLabel(a) })
    }
  }
  return map
}

// 成员 → zaxchou 节点（id 用 "m"+id 保留映射）
export function memberToNode(m, adoptSonsByFather) {
  const sps = (m.spouses || []).filter(s => s && String(s.name || '').trim())
  const ah = adoptHeirOf(m)
  const node = {
    id: 'm' + m.id,
    name: m.name || ((m.surname || '') + (m.given_name || '')),
    rank: m.rank || '',
    spouses: sps.map(s => s.name),
    birth: yearOf(m.birth_gregorian),
    death: yearOf(m.death_gregorian),
    note: m.biography_raw ?? m.biography ?? '',
    zi: m.zi || '',
    gw: String(m.generation_word || '').trim(),
    hao: m.hao || '',
    expanded: true,
    lineage_adoption_id: Number(m.lineage_adoption_id) || 0,
    children: []
  }
  // 族谱记录的世代：传代树显示的世系起点（权威）。仅显示用，同步不会用它覆盖库里的 generation。
  // 空值不能当 0（Number(null)===0），外纪的 0 世是合法值必须保留。
  const rawGen = m.generation
  const dbGen = (rawGen === null || rawGen === undefined || rawGen === '') ? NaN : Number(rawGen)
  if (Number.isFinite(dbGen) && dbGen >= 0) node.gen = Math.trunc(dbGen)
  const femaleOwner = Number(m.gender) === 2
  const roles = {}
  sps.forEach((s, i) => {
    const r = femaleOwner ? daughterSpouseLabel(s) : spouseRoleOfType(s.type)
    if (r) roles[i] = r
  })
  if (Object.keys(roles).length) node.spRoles = roles
  if (Number(m.gender) === 2) node.gender = 'f'
  if (Number(m.no_heir) === 1) node.zhi = true
  if (ah.heir) { node.heir = ah.heir; node.heirColor = ah.color }
  if (ah.dots.length) node.heirDots = ah.dots
  node.adoptRel = adoptRelFromRows(m.adoptions)
  if (adoptRowsAll(m).some(a => kindOfAdopt(a) === '养父')) node.hasYang = true
  const sons = adoptSonsByFather && adoptSonsByFather.get(m.id)
  if (sons && sons.length) node.adoptSons = sons
  return node
}

// 按房支筛选成员：'all' 全部；'unassigned' 未分房；数字=该房支（含额外显示的后代）
export function filterByBranch(members, branchId, extraIds) {
  if (branchId === 'all') return members
  if (branchId === 'unassigned') return members.filter(m => (m.branch_id || 0) === 0)
  const extra = new Set(extraIds || [])
  return members.filter(m => (m.branch_id || 0) === branchId || extra.has(m.id))
}

// 断环：数据成环（父子互为祖先/过继环）时旧实现会把环上节点当根，
// 整棵树带环 → JSON.stringify 直接抛错、页面空白。这里 DFS 染色断掉回边，
// 被断边的节点打 hangGuard，同步时保留原父母，不丢人也不清父。
function pruneCycles(holders) {
  const state = new Map() // node -> 1 在栈上 / 2 已完成
  const visit = (n) => {
    state.set(n, 1)
    n.children = (n.children || []).filter(c => {
      if (state.get(c) === 1) {
        if (!isCopyNodeId(c.id)) c.hangGuard = 'cycle'
        return false
      }
      return true
    })
    for (const c of n.children) if (!state.has(c)) visit(c)
    state.set(n, 2)
  }
  for (const h of holders) if (!state.has(h)) visit(h)
}

// 按挂树上辈构建嵌套树。opts.ruzhuiHangOn=false 时不挂岳父（跟随系统设置，默认开）。
export function buildTree(members, mode, branchId, extraIds, opts = {}) {
  const all = Array.isArray(members) ? members : []
  const origById = new Map(all.map(m => [Number(m.id) || 0, m]))
  const modeFiltered = all.filter(m => mode === '外纪' ? m.record_type === '外纪' : m.record_type !== '外纪')
  // 入赘挂岳父（显示层）：先在同纪全量上推断（妻/岳父可能不在当前房支），
  // 再按房支筛；岳父在当前房支、女婿不在时把女婿及其后代一并带进来显示，
  // 否则房支视图里岳父名下看不到赘婿一支。注意不用 mergeWife：
  // 传代树可编辑，妻子节点必须保留，否则同步会误判妻子被删除。
  const decorated = opts.ruzhuiHangOn === false
    ? modeFiltered
    : decorateRuzhuiHang(modeFiltered, all)
  let filtered = filterByBranch(decorated, branchId, extraIds)
  if (typeof branchId === 'number') {
    const have = new Set(filtered.map(m => Number(m.id) || 0))
    const extra = []
    for (const m of decorated) {
      const fil = Number(m._ruzhui_father_id) || 0
      if (!fil || have.has(Number(m.id) || 0) || !have.has(fil)) continue
      extra.push(m)
      have.add(Number(m.id) || 0)
    }
    if (extra.length) {
      // 女婿的后代（按生父/生母链）一并显示，不然只挂个光杆女婿、子女全丢
      const kidsOf = new Map()
      for (const m of modeFiltered) {
        const p = lineageParentId(origById.get(Number(m.id) || 0) || m)
        if (!p) continue
        if (!kidsOf.has(p)) kidsOf.set(p, [])
        kidsOf.get(p).push(m)
      }
      const decById = new Map(decorated.map(m => [Number(m.id) || 0, m]))
      const queue = extra.map(m => Number(m.id) || 0)
      while (queue.length) {
        const pid = queue.shift()
        for (const k of kidsOf.get(pid) || []) {
          const kid = Number(k.id) || 0
          if (!kid || have.has(kid)) continue
          have.add(kid)
          extra.push(decById.get(kid) || k)
          queue.push(kid)
        }
      }
      filtered = filtered.concat(extra)
    }
  }

  const byId = new Map(filtered.map(m => [m.id, m]))
  const ids = new Set(filtered.map(m => m.id))
  const roots = []
  const adoptSonsByFather = buildAdoptSonsMap(filtered)
  const posOf = new Map()
  const nodeOfId = new Map()
  const holders = []
  const pending = []
  const byRankThenIdNode = (a, b) => {
    // 入赘挂岳父的女婿不计长幼、排在岳父子女队尾（与详情页子女栏口径一致）
    const ha = a.ruzhuiHang ? 1 : 0
    const hb = b.ruzhuiHang ? 1 : 0
    if (ha !== hb) return ha - hb
    return compareSiblings(nodeOfId.get(a.id), nodeOfId.get(b.id))
  }
  function makeNode(m, nodeId, extra) {
    const orig = origById.get(Number(m.id) || 0) || m
    // 挂岳父装饰会改配偶列表（补妻/同步妻名）与世代：世代保留显示值，
    // 配偶必须还原库里原样，否则同步会把显示层补的配偶写成新配偶记录。
    const src = m._ruzhui_attach ? { ...m, spouses: orig.spouses } : m
    const node = memberToNode(src, adoptSonsByFather)
    node.id = nodeId
    Object.assign(node, extra || {})
    node.children = []
    if (m._ruzhui_attach && !isCopyNodeId(nodeId)) {
      const fil = Number(m._ruzhui_father_id) || 0
      if (fil && ids.has(fil)) {
        node.ruzhuiHang = true
        node.ruzhuiFatherId = 'm' + fil
        if (m._ruzhui_wife_id) node.ruzhuiWifeId = 'm' + Number(m._ruzhui_wife_id)
        if (m._ruzhui_wife_name) node.ruzhuiWifeName = m._ruzhui_wife_name
      }
    }
    nodeOfId.set(nodeId, orig)
    holders.push(node)
    return node
  }
  filtered.forEach(m => {
    const hang = adoptHangSlots(m, id => ids.has(id))
    const plan = hang.plan
    const pos = { self: null, bio: null, rooms: new Map() }
    posOf.set(m.id, pos)
    hang.slots.forEach(s => {
      if (s.slot === 'self') {
        const roomForChildren = (plan.primary && isJiantiao(m)) ? (s.roomId || 0) : undefined
        const node = makeNode(m, 'm' + m.id, roomForChildren !== undefined ? { roomId: roomForChildren } : {})
        pos.self = node
        if (s.roomId > 0) pos.rooms.set(s.roomId, node)
        // 防护判定用原始上辈：父不在视图时 slot.fatherId 会被 adoptHangSlots 置 0，
        // 只看它会漏判「当根显示」而在同步时清掉 father_id。
        const guardParentId = s.fatherId || hang.bioId ||
          (plan.primary ? Number(plan.primary.fatherId) || 0 : 0)
        pending.push({ node, fatherId: s.fatherId, rel: s.rel, roomId: Number(m.lineage_adoption_id) || 0, guardParentId })
      } else if (s.slot === 'bio') {
        const node = makeNode(m, `m${m.id}#out`, { roomId: 0, copyOf: 'm' + m.id })
        pos.bio = node
        pending.push({ node, fatherId: s.fatherId, rel: s.rel, roomId: Number(m.lineage_adoption_id) || 0 })
      } else {
        const rid = Number(s.roomId) || 0
        const node = makeNode(m, `m${m.id}#f${rid || ('x' + (s.idx || 0))}`, { roomId: rid, copyOf: 'm' + m.id })
        if (rid > 0) pos.rooms.set(rid, node)
        pending.push({ node, fatherId: s.fatherId, rel: s.rel, roomId: Number(m.lineage_adoption_id) || 0 })
      }
    })
  })
  pending.forEach(({ node, fatherId, rel, roomId, guardParentId }) => {
    const t = adoptHangTarget(fatherId, rel, posOf, byId, roomId)
    if (t && t !== node) t.children.push(node)
    else {
      roots.push(node)
      // 真实上辈存在但不在当前视图（或挂载目标异常）：当根只是显示，
      // 同步必须保留原父母，不能清 father_id。入赘挂岳父已单独标记，不重复打。
      if (guardParentId && !node.ruzhuiHang && !isCopyNodeId(node.id)) {
        node.hangGuard = 'parent-not-in-view'
        node.guardParentId = 'm' + guardParentId
      }
    }
  })
  pruneCycles(holders)
  holders.forEach(n => n.children.sort(byRankThenIdNode))
  roots.sort((a, b) => (Number(nodeOfId.get(a.id)?.generation) || 0) - (Number(nodeOfId.get(b.id)?.generation) || 0) || byRankThenIdNode(a, b))
  // 兜底：断环/父位异常导致没挂上的那一份也别丢人 → 当根（带防护标记）
  {
    const reach = new Set()
    const walk = (n) => { if (reach.has(n)) return; reach.add(n); (n.children || []).forEach(walk) }
    roots.forEach(walk)
    holders.forEach(n => {
      if (!reach.has(n)) {
        if (!n.ruzhuiHang && !isCopyNodeId(n.id) && !n.hangGuard) n.hangGuard = 'parent-not-in-view'
        roots.push(n)
        walk(n)
      }
    })
  }
  return roots
}

// 构建 zaxchou 完整树（含 root / 谱序 / 字辈）
export function buildZupuTree(members, gw, name, mode, branchId, extraIds, opts = {}) {
  let zibei = []
  let zibeiStart = 1
  if (gw && gw.length) {
    try { zibei = JSON.parse(gw[0].words_array || '[]') } catch (e) { /* ignore */ }
    // 字辈派语起始世代（如 13 世起欣字辈）：必须随树传给传代树，
    // 否则它按第 1 代对齐，13 世欣字辈会被误判字辈与世系不一致满屏 ⚠。
    const st = Math.trunc(Number(gw[0].start_generation))
    if (Number.isFinite(st) && st >= 1) zibeiStart = st
  }
  return {
    id: 'root',
    name,
    spouses: [],
    expanded: true,
    mode,
    clan: { ming: name, tang: '', chain: '', yuanzu: '', shizu: '', qianzu: '', origin: '' },
    zibei,
    zibeiStart,
    memberIndex: (members || []).map(m => ({
      id: 'm' + m.id,
      name: m.name || ((m.surname || '') + (m.given_name || '')),
      gen: Number.isFinite(Number(m.generation)) ? Math.trunc(Number(m.generation)) : null,
      f: Number(m.gender) === 2
    })),
    children: buildTree(members, mode, branchId, extraIds, opts)
  }
}

// ── 同步防护判定 ──
// node 当前在树里的父成员 id = parentMemberId（合成根下为 0/null）。
// 返回 'ruzhui' | 'guard' | null：非 null 时同步保留库里原父母/世代/排行。
export function syncGuardKind(node, parentMemberId) {
  if (!node || isCopyNodeId(node.id)) return null
  if (node.ruzhuiHang && Number(parentMemberId) > 0 &&
      Number(parentMemberId) === memberIdOfNodeId(node.ruzhuiFatherId)) return 'ruzhui'
  if (node.hangGuard && !(Number(parentMemberId) > 0)) return 'guard'
  return null
}

// ── 同步前的规划：每个节点的目标世代 + 需要改写的排行 ──
// 世代：已有成员沿用库内世代；新节点=父+1；根上新祖先=子代-1；顶到下限整支后移。
// 防护节点（入赘挂岳父/上辈不在视图）：世代按库内值规划（不写显示世代），
// 但给子嗣传「显示世代」算新加子女的世代；已有子嗣 delta=0，不被挂靠位置顺移。
// 排行：合成根下的各根不是真同辈，不规划排行；防护节点不参与同辈排行重写，
// 也不占名次（岳父真子女的排行不受女婿插入影响）。
export function planTree(tree, existing, minGen = 1) {
  const out = new Map()
  const memberOf = n => {
    const mm = MEMBER_NODE_RE.exec(n.id || '')
    return mm ? existing.get(parseInt(mm[1], 10)) || null : null
  }
  const gen = new Map()
  const dbGen = new Map()

  ;(function seed(n) {
    for (const c of (n.children || [])) {
      const m = memberOf(c)
      if (m) dbGen.set(c.id, Math.max(minGen, Number(m.generation) || minGen))
      seed(c)
    }
  })(tree)

  // parentGen = 给子嗣算世代用的父世代（防护节点传显示世代）；parentDelta = 祖先位移
  function walk(node, parentGen, parentMemberId, parentDelta) {
    for (const c of (node.children || [])) {
      const cm = memberOf(c)
      const guard = cm ? syncGuardKind(c, parentMemberId) : null
      let g
      let delta = 0
      let genForKids
      if (cm && guard) {
        g = dbGen.has(c.id) ? dbGen.get(c.id) : minGen
        delta = 0
        const disp = Number(c.gen)
        genForKids = (Number.isFinite(disp) && disp >= minGen)
          ? Math.trunc(disp)
          : (parentGen != null ? parentGen + 1 : g)
      } else if (cm) {
        const d = dbGen.has(c.id) ? dbGen.get(c.id) : minGen
        const moved = parentMemberId != null && lineageParentId(cm) !== parentMemberId
        if (parentMemberId != null && (moved || parentDelta !== 0)) {
          g = moved ? (parentGen == null ? d : parentGen + 1) : d + parentDelta
          delta = g - d
        } else {
          g = d
        }
        genForKids = g
      } else {
        if (parentGen != null) {
          g = parentGen + 1
        } else {
          const known = []
          ;(function collect(x) {
            for (const k of (x.children || [])) {
              const km = memberOf(k)
              if (km) known.push(dbGen.has(k.id) ? dbGen.get(k.id) : minGen)
              collect(k)
            }
          })(c)
          g = known.length ? Math.min(...known) - 1 : minGen
        }
        genForKids = g
      }
      gen.set(c.id, g)
      walk(c, genForKids, cm ? cm.id : -1, delta)
    }
  }
  walk(tree, null, null, 0)

  const shifted = []
  for (const c of (tree.children || [])) {
    const g = gen.get(c.id)
    if (g != null && g < minGen) {
      const shift = minGen - g
      ;(function bump(n) {
        for (const k of (n.children || [])) {
          gen.set(k.id, (gen.get(k.id) == null ? minGen : gen.get(k.id)) + shift)
          bump(k)
        }
      })(c)
      gen.set(c.id, minGen)
      shifted.push({ node: c, shift })
    }
  }

  function planRanks(node, isSyntheticRoot) {
    const kids = node.children || []
    if (!isSyntheticRoot && kids.length >= 2) {
      const parentMemberId = memberIdOfNodeId(node.id) || null
      // 防护节点（女婿/当根显示者）不占名次、不写排行
      const rankKids = kids.filter(c => !syncGuardKind(c, parentMemberId))
      if (rankKids.length >= 2) {
        const items = rankKids.map(c => ({ c, m: memberOf(c) }))
        const curOrder = items.filter(x => x.m).map(x => x.m.id)
        const sorted = items.filter(x => x.m).map(x => x.m).sort(compareSiblings).map(m => m.id)
        const newIdx = items.map((x, i) => (x.m ? -1 : i)).filter(i => i >= 0)
        const tailOk = newIdx.every(i => i >= rankKids.length - newIdx.length)
        const orderOk = curOrder.join(',') === sorted.join(',') && tailOk
        if (!orderOk) {
          rankKids.forEach((c, i) => {
            const cur = out.get(c.id) || {}
            const m = memberOf(c)
            if (m && rankNum(m.rank) === i + 1) return
            out.set(c.id, { ...cur, rank: String(i + 1) })
          })
        }
      }
    }
    kids.forEach(c => planRanks(c, false))
  }
  planRanks(tree, true)

  for (const [id, g] of gen) {
    out.set(id, { ...(out.get(id) || {}), gen: g })
  }
  return { plan: out, shifted }
}

// ── dirty 判定归一化 ──
// iframe 每次 render 都把整树写回 localStorage（含展开/折叠、migrate 补的默认值），
// 旧实现靠「加载后 1.5 秒静默期」猜是不是真编辑：1800 人首次渲染超过 1.5 秒就误报
// 未同步，折叠一支也误报。改成与加载基线做归一化比较：忽略 expanded 与默认值字段，
// 其余任何差异才是真编辑。
const DEFAULT_DROP = {
  expanded: undefined, gender: '', heir: '', heirColor: '', zhi: false,
  zi: '', hao: '', rank: '', birth: '', death: '', note: '', gw: ''
}
function normalizeValue(v) {
  if (Array.isArray(v)) return v.map(normalizeValue)
  if (!v || typeof v !== 'object') return v
  const out = {}
  for (const k of Object.keys(v).sort()) {
    if (k[0] === '_') continue
    const val = v[k]
    if (k in DEFAULT_DROP && val === DEFAULT_DROP[k]) continue
    if (k === 'expanded') continue
    if ((k === 'spouses' || k === 'children' || k === 'adoptRel' ||
         k === 'heirDots' || k === 'adoptSons') && Array.isArray(val) && !val.length) continue
    if (k === 'spRoles' && val && typeof val === 'object' && !Object.keys(val).length) continue
    if (val === undefined) continue
    out[k] = normalizeValue(val)
  }
  return out
}
export function normalizeTreeForDirty(tree) {
  return JSON.stringify(normalizeValue(tree))
}
