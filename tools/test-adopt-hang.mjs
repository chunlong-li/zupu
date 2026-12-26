// 兼祧「子嗣按房线分挂」回归（node tools/test-adopt-hang.mjs）
// 用与 5 个世系视图完全相同的两遍挂载算法（adoptHangSlots + adoptHangTarget）跑纯数据断言：
//   · 生父线（含没填归属的老数据）→ 生父支那份（生父下的「出继」副本）
//   · 嗣父线 → 本人那份（主嗣父位 = adopt_father_id / 首位本谱嗣父）
//   · 其余兼祧嗣父那份不带子嗣；每个子嗣只出现一次（不重复挂）
import { adoptHangSlots, adoptHangTarget } from '../frontend/src/utils/adoptInfo.js'

let fail = 0
const ok = (cond, msg) => { console.log((cond ? '✅ ' : '❌ ') + msg); if (!cond) fail++ }

// 与视图同构的两遍挂载（成员对象数组 → 节点树）
function hang(members) {
  const byId = new Map(members.map(m => [m.id, { ...m, children: [] }]))
  const roots = []
  const posOf = new Map()
  const holders = []
  const pending = []
  byId.forEach(node => {
    const hangInfo = adoptHangSlots(node, id => byId.has(id))
    const pos = { self: node, bio: null }
    posOf.set(node.id, pos)
    holders.push(node)
    hangInfo.slots.forEach(s => {
      if (s.slot === 'self') pending.push({ node, fatherId: s.fatherId, rel: s.rel })
      else if (s.slot === 'bio') {
        const cp = { ...node, children: [], _adoptOut: true, _uid: node.id + '-out' }
        pos.bio = cp; holders.push(cp)
        pending.push({ node: cp, fatherId: s.fatherId, rel: s.rel })
      } else {
        const cp = { ...node, children: [], _adoptCopy: true, _uid: node.id + '-adopt-' + s.fatherId }
        holders.push(cp)
        pending.push({ node: cp, fatherId: s.fatherId, rel: s.rel })
      }
    })
  })
  pending.forEach(({ node, fatherId, rel }) => {
    const t = adoptHangTarget(fatherId, rel, posOf, byId)
    if (t && t !== node) t.children.push(node); else roots.push(node)
  })
  return { byId, roots, holders, posOf }
}
// 节点的「挂载路径」（从根往下 id 链，副本用 _uid 区分）
function paths(h) {
  const out = []
  const walk = (n, trail) => {
    const tag = n._uid || String(n.id)
    const here = trail.concat(tag)
    out.push({ node: n, trail: here })
    ;(n.children || []).forEach(c => walk(c, here))
  }
  h.roots.forEach(r => walk(r, []))
  return out
}
const find = (h, uid) => h.holders.find(n => (n._uid || String(n.id)) === uid)
const kidsOf = (h, uid) => (find(h, uid)?.children || []).map(c => c._uid || String(c.id))
const parentOf = (h, uid) => {
  for (const n of h.holders) if ((n.children || []).some(c => (c._uid || String(c.id)) === uid)) return n._uid || String(n.id)
  return null
}
const mkMember = (id, name, extra = {}) => ({ id, name, generation: 1, father_id: 0, ...extra })

// ── 场景 1：兼祧 C（嗣父 F1/F2，生父 FB），子女 C1=生父线、C2=嗣父线 ──────────
{
  const members = [
    mkMember(1, 'FB'), mkMember(2, 'F1'), mkMember(3, 'F2'),
    mkMember(4, 'C', { father_id: 1, generation: 2, adopt_father_id: 2, adoptions: [
      { id: 11, member_id: 4, father_id: 2, kind: '嗣父', father_name: 'F1', rel_key: '4|2|嗣父|' },
      { id: 12, member_id: 4, father_id: 3, kind: '嗣父', father_name: 'F2', rel_key: '4|3|嗣父|' }
    ] }),
    mkMember(5, 'C1', { father_id: 4, generation: 3, lineage_side: '生父' }),
    mkMember(6, 'C2', { father_id: 4, generation: 3, lineage_side: '嗣父' })
  ]
  const h = hang(members)
  const all = paths(h)
  ok(all.length === 8, '场景1：节点总数 8（FB/F1/F2 + C 三份 + C1 + C2，无重复节点）')
  ok(parentOf(h, '4') === '2', '场景1：C 本人挂在主嗣父 F1 下')
  ok(parentOf(h, '4-out') === '1', '场景1：C 生父支副本挂在 FB 下')
  ok(!!find(h, '4-adopt-3') && parentOf(h, '4-adopt-3') === '3', '场景1：F2 下挂 C 的兼祧副本')
  ok(kidsOf(h, '4-out').join() === '5', '场景1：FB 那份（C 出继副本）挂 C1（生父线）')
  ok(kidsOf(h, '4').join() === '6', '场景1：F1 那份（本人）挂 C2（嗣父线）')
  ok(kidsOf(h, '4-adopt-3').length === 0, '场景1：F2 那份不带子嗣')
  ok(all.filter(x => (x.node._uid || String(x.node.id)) === '5').length === 1, '场景1：C1 只出现一次（不重复挂）')
  ok(all.filter(x => (x.node._uid || String(x.node.id)) === '6').length === 1, '场景1：C2 只出现一次（不重复挂）')
  const t5 = all.find(x => (x.node._uid || String(x.node.id)) === '5').trail.join('>')
  const t6 = all.find(x => (x.node._uid || String(x.node.id)) === '6').trail.join('>')
  ok(t5 === '1>4-out>5' && t6 === '2>4>6', '场景1：路径 C1 = FB>C-out>C1，C2 = F1>C>C2（' + t5 + ' / ' + t6 + '）')
}

// ── 场景 2：单嗣父（普通出继）S，子嗣仍跟本人那份（与改前一致）──────────────
{
  const members = [
    mkMember(1, 'GS'), mkMember(2, 'FS'),
    mkMember(4, 'S', { father_id: 1, generation: 2, adopt_father_id: 2, adoptions: [
      { id: 11, member_id: 4, father_id: 2, kind: '嗣父', father_name: 'FS', rel_key: '4|2|嗣父|' }
    ] }),
    mkMember(5, 'S1', { father_id: 4, generation: 3 }),
    mkMember(6, 'S2', { father_id: 4, generation: 3, lineage_side: '嗣父' })
  ]
  const h = hang(members)
  ok(kidsOf(h, '4').sort().join() === '5,6', '场景2：单嗣父子嗣都挂本人那份（与改前一致）')
  ok(kidsOf(h, '4-out').length === 0, '场景2：单嗣父的生父出继副本不带子嗣（与改前一致）')
}

// ── 场景 3：老数据（兼祧但子女都没填 lineage_side）→ 全归生父支那份 ────────────
{
  const members = [
    mkMember(1, 'FB'), mkMember(2, 'F1'), mkMember(3, 'F2'),
    mkMember(4, 'C', { father_id: 1, generation: 2, adopt_father_id: 2, adoptions: [
      { id: 11, member_id: 4, father_id: 2, kind: '嗣父', father_name: 'F1', rel_key: '4|2|嗣父|' },
      { id: 12, member_id: 4, father_id: 3, kind: '嗣父', father_name: 'F2', rel_key: '4|3|嗣父|' }
    ] }),
    mkMember(5, 'C1', { father_id: 4, generation: 3 }),
    mkMember(6, 'C2', { father_id: 4, generation: 3 })
  ]
  const h = hang(members)
  ok(kidsOf(h, '4-out').sort().join() === '5,6', '场景3：老数据（无归属）全归生父支那份')
  ok(kidsOf(h, '4').length === 0 && kidsOf(h, '4-adopt-3').length === 0, '场景3：嗣父那两份不带子嗣（不重复）')
}

// ── 场景 4：兼承本房（嗣父=生父本人 HB + 叔房 H2）：两条线都挂本人那份 ─────────
{
  const members = [
    mkMember(1, 'HB'), mkMember(2, 'H2'),
    mkMember(4, 'H', { father_id: 1, generation: 2, adopt_father_id: 1, adoptions: [
      { id: 11, member_id: 4, father_id: 1, kind: '嗣父', father_name: 'HB', rel_key: '4|1|嗣父|' },
      { id: 12, member_id: 4, father_id: 2, kind: '嗣父', father_name: 'H2', rel_key: '4|2|嗣父|' }
    ] }),
    mkMember(5, 'H1', { father_id: 4, generation: 3, lineage_side: '生父' }),
    mkMember(6, 'H2k', { father_id: 4, generation: 3, lineage_side: '嗣父' })
  ]
  const h = hang(members)
  ok(parentOf(h, '4') === '1', '场景4：兼承本房 H 本人挂生父 HB（不搬走）')
  ok(parentOf(h, '4-adopt-2') === '2', '场景4：叔房 H2 挂同人副本')
  ok(kidsOf(h, '4').sort().join() === '5,6', '场景4：两条线子嗣都挂本人那份（HB 下，与改前一致）')
  ok(kidsOf(h, '4-adopt-2').length === 0, '场景4：叔房副本不带子嗣')
}

// ── 场景 5：生父不在谱内（兼祧者作为根）→ 子嗣退回本人那份，不丢人 ────────────
{
  const members = [
    mkMember(2, 'F1'), mkMember(3, 'F2'),
    mkMember(4, 'C', { generation: 1, adopt_father_id: 2, adoptions: [
      { id: 11, member_id: 4, father_id: 2, kind: '嗣父', father_name: 'F1', rel_key: '4|2|嗣父|' },
      { id: 12, member_id: 4, father_id: 3, kind: '嗣父', father_name: 'F2', rel_key: '4|3|嗣父|' }
    ] }),
    mkMember(5, 'C1', { father_id: 4, generation: 2, lineage_side: '生父' }),
    mkMember(6, 'C2', { father_id: 4, generation: 2, lineage_side: '嗣父' })
  ]
  const h = hang(members)
  ok(kidsOf(h, '4').sort().join() === '5,6', '场景5：生父不在谱内 → 两条线都挂本人那份（不丢人）')
}

// ── 场景 6：兼祧的子女自己又出继（出继副本落父亲生父支那份）──────────────────
{
  const members = [
    mkMember(1, 'FB'), mkMember(2, 'F1'), mkMember(3, 'F2'), mkMember(7, 'FF'),
    mkMember(4, 'C', { father_id: 1, generation: 2, adopt_father_id: 2, adoptions: [
      { id: 11, member_id: 4, father_id: 2, kind: '嗣父', father_name: 'F1', rel_key: '4|2|嗣父|' },
      { id: 12, member_id: 4, father_id: 3, kind: '嗣父', father_name: 'F2', rel_key: '4|3|嗣父|' }
    ] }),
    mkMember(5, 'C1', { father_id: 4, generation: 3, lineage_side: '生父', adopt_father_id: 7, adoptions: [
      { id: 21, member_id: 5, father_id: 7, kind: '嗣父', father_name: 'FF', rel_key: '5|7|嗣父|' }
    ] })
  ]
  const h = hang(members)
  ok(parentOf(h, '5') === '7', '场景6：出继的 C1 本人挂承嗣父 FF')
  ok(parentOf(h, '5-out') === '4-out', '场景6：C1 出继副本挂父亲 C 的生父支那份（FB 支）')
  const all = paths(h)
  ok(all.filter(x => (x.node._uid || String(x.node.id)) === '5').length === 1, '场景6：C1 只出现一次')
}

// ── 场景 7：兼祧 + 原配/继配母亲分组（分组仍按母亲；这里只查挂载不丢人不重复）────
{
  const members = [
    mkMember(1, 'FB'), mkMember(2, 'F1'), mkMember(3, 'F2'),
    mkMember(4, 'C', { father_id: 1, generation: 2, adopt_father_id: 2, spouses: [
      { id: 101, name: '配甲', type: '正配' }, { id: 102, name: '配乙', type: '继配' }
    ], adoptions: [
      { id: 11, member_id: 4, father_id: 2, kind: '嗣父', father_name: 'F1', rel_key: '4|2|嗣父|' },
      { id: 12, member_id: 4, father_id: 3, kind: '嗣父', father_name: 'F2', rel_key: '4|3|嗣父|' }
    ] }),
    mkMember(5, 'C1', { father_id: 4, generation: 3, lineage_side: '生父', mother_spouse_id: 101 }),
    mkMember(6, 'C2', { father_id: 4, generation: 3, lineage_side: '生父', mother_spouse_id: 102 }),
    mkMember(7, 'C3', { father_id: 4, generation: 3, lineage_side: '嗣父', mother_spouse_id: 101 }),
    mkMember(8, 'C4', { father_id: 4, generation: 3, lineage_side: '嗣父', mother_spouse_id: 102 })
  ]
  const h = hang(members)
  ok(kidsOf(h, '4-out').sort().join() === '5,6', '场景7：生父线两子（不同母亲）都挂生父支那份')
  ok(kidsOf(h, '4').sort().join() === '7,8', '场景7：嗣父线两子（不同母亲）都挂本人那份')
  const all = paths(h)
  ok(all.filter(x => !x.node._uid && x.node.id === 4).length >= 1 && all.length === 10, '场景7：节点总数 10（不重复）')
}

console.log(fail ? `\n=== 有失败项: ${fail} ===` : '\n=== 全部通过 ===')
process.exit(fail ? 1 : 0)
