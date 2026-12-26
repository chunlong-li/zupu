// 兼祧「子女按房挂载」回归（node tools/test-adopt-room.mjs）
// 与 5 个世系视图/传代树同一套挂载算法（adoptHangSlots + adoptHangTarget）：
//   · 兼祧 3 房：本房/生父房 → 生父支副本，F1 房 → 主嗣父那份，F2 房 → F2 副本；
//   · 每个孩子只挂一房、只出现一次；
//   · 老数据（只有 lineage_side=嗣父）→ 主嗣父房（兼容）；
//   · 兼承本房、单嗣父/普通出继、非兼祧与改前一致；
//   · 录入选房（adoptRoomOptions）与老数据映射（legacyRoomIdOf / childRoomLabel）。
import { adoptHangSlots, adoptHangTarget, adoptRoomOptions, legacyRoomIdOf, childRoomLabel } from '../frontend/src/utils/adoptInfo.js'
import { lineSplitActive, groupChildrenByMother } from '../frontend/src/utils/spouseGroups.js'

let fail = 0
const ok = (cond, msg) => { console.log((cond ? '✅ ' : '❌ ') + msg); if (!cond) fail++ }

// 与视图同构的两遍挂载（含 rooms：房号 member_adoptions.id → 该房副本）
function hang(members) {
  const byId = new Map(members.map(m => [m.id, { ...m, children: [] }]))
  const roots = []
  const posOf = new Map()
  const holders = []
  const pending = []
  byId.forEach(node => {
    node._roomResolved = Number(node.lineage_adoption_id) > 0
    const hangInfo = adoptHangSlots(node, id => byId.has(id))
    const plan = hangInfo.plan
    const pos = { self: node, bio: null, rooms: new Map() }
    posOf.set(node.id, pos)
    holders.push(node)
    hangInfo.slots.forEach(s => {
      if (s.slot === 'self') {
        if (s.roomId > 0) pos.rooms.set(s.roomId, node)
        pending.push({ node, fatherId: s.fatherId, rel: s.rel, roomId: Number(node.lineage_adoption_id) || 0 })
      } else if (s.slot === 'bio') {
        const cp = { ...node, children: [], _adoptOut: true, _uid: node.id + '-out' }
        pos.bio = cp; holders.push(cp)
        pending.push({ node: cp, fatherId: s.fatherId, rel: s.rel, roomId: Number(node.lineage_adoption_id) || 0 })
      } else {
        const cp = { ...node, children: [], _adoptCopy: true, _uid: node.id + '-adopt-' + s.fatherId }
        if (s.roomId > 0) pos.rooms.set(s.roomId, cp)
        holders.push(cp)
        pending.push({ node: cp, fatherId: s.fatherId, rel: s.rel, roomId: Number(node.lineage_adoption_id) || 0 })
      }
    })
  })
  pending.forEach(({ node, fatherId, rel, roomId }) => {
    const t = adoptHangTarget(fatherId, rel, posOf, byId, roomId)
    if (t && t !== node) t.children.push(node); else roots.push(node)
  })
  return { byId, roots, holders, posOf }
}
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
const kidsOf = (h, uid) => (find(h, uid)?.children || []).map(c => c._uid || String(c.id)).sort()
const parentOf = (h, uid) => {
  for (const n of h.holders) if ((n.children || []).some(c => (c._uid || String(c.id)) === uid)) return n._uid || String(n.id)
  return null
}
const mkMember = (id, name, extra = {}) => ({ id, name, generation: 1, father_id: 0, ...extra })

// ── 场景 1：兼祧 3 房（FB/F1/F2），孩子 C0=本房、C1=F1 房、C2=F2 房 ───────────
{
  const C = mkMember(4, 'C', { father_id: 1, generation: 2, adopt_father_id: 2, adoptions: [
    { id: 11, member_id: 4, father_id: 2, kind: '嗣父', father_name: 'F1', rel_key: '4|2|嗣父|' },
    { id: 12, member_id: 4, father_id: 3, kind: '嗣父', father_name: 'F2', rel_key: '4|3|嗣父|' }
  ] })
  const members = [
    mkMember(1, 'FB'), mkMember(2, 'F1'), mkMember(3, 'F2'), C,
    mkMember(5, 'C0', { father_id: 4, generation: 3, lineage_side: '生父', lineage_adoption_id: 0 }),
    mkMember(6, 'C1', { father_id: 4, generation: 3, lineage_side: '嗣父', lineage_adoption_id: 11 }),
    mkMember(7, 'C2', { father_id: 4, generation: 3, lineage_side: '嗣父', lineage_adoption_id: 12 })
  ]
  const h = hang(members)
  const all = paths(h)
  ok(all.length === 9, '场景1：节点总数 9（3 父 + C 三份 + 3 孩子，无重复）')
  ok(parentOf(h, '4') === '2' && parentOf(h, '4-out') === '1' && parentOf(h, '4-adopt-3') === '3',
    '场景1：C 三份分别在 F1/FB/F2 下')
  ok(kidsOf(h, '4-out').join() === '5', '场景1：生父 FB 那份挂 C0（本房/生父房）')
  ok(kidsOf(h, '4').join() === '6', '场景1：主嗣父 F1 那份挂 C1（F1 房）')
  ok(kidsOf(h, '4-adopt-3').join() === '7', '场景1：F2 那份挂 C2（F2 房）')
  for (const [uid, name] of [['5', 'C0'], ['6', 'C1'], ['7', 'C2']]) {
    ok(all.filter(x => (x.node._uid || String(x.node.id)) === uid).length === 1, `场景1：${name} 只出现一次`)
  }
  const trail = (uid) => all.find(x => (x.node._uid || String(x.node.id)) === uid).trail.join('>')
  ok(trail('5') === '1>4-out>5' && trail('6') === '2>4>6' && trail('7') === '3>4-adopt-3>7',
    `场景1：路径正确（${trail('5')} / ${trail('6')} / ${trail('7')}）`)
}

// ── 场景 2：老数据（2 房，只填 lineage_side=嗣父）→ 主嗣父房（兼容）────────────
{
  const C = mkMember(4, 'C', { father_id: 1, generation: 2, adopt_father_id: 2, adoptions: [
    { id: 11, member_id: 4, father_id: 2, kind: '嗣父', father_name: 'F1', rel_key: '4|2|嗣父|' },
    { id: 12, member_id: 4, father_id: 3, kind: '嗣父', father_name: 'F2', rel_key: '4|3|嗣父|' }
  ] })
  const members = [
    mkMember(1, 'FB'), mkMember(2, 'F1'), mkMember(3, 'F2'), C,
    mkMember(5, 'E0', { father_id: 4, generation: 3 }),                          // 老数据空 → 本房
    mkMember(6, 'E1', { father_id: 4, generation: 3, lineage_side: '嗣父' }),     // 老数据嗣父 → 主嗣父 F1
    mkMember(7, 'E2', { father_id: 4, generation: 3, lineage_side: '生父' })      // 老数据生父 → 生父支
  ]
  const h = hang(members)
  const all = paths(h)
  ok(kidsOf(h, '4-out').join() === '5,7', '场景2：老数据空/生父 → 生父支那份（FB）')
  ok(kidsOf(h, '4').join() === '6', '场景2：老数据 lineage_side=嗣父 → 主嗣父 F1 那份')
  ok(kidsOf(h, '4-adopt-3').length === 0, '场景2：老数据 F2 那份不带子嗣（不重复）')
  ok(all.filter(x => (x.node._uid || String(x.node.id)) === '6').length === 1, '场景2：E1 只出现一次')
  ok(legacyRoomIdOf(C, { lineage_side: '嗣父' }) === 11, '场景2：老数据嗣父兼容映射到主嗣父房 id=11')
  ok(legacyRoomIdOf(C, { lineage_side: '生父' }) === 0, '场景2：老数据生父映射到本房 0')
}

// ── 场景 3：兼承本房（嗣父=生父本人 row11 + 叔房 row12）────────────────────────
{
  const H = mkMember(4, 'H', { father_id: 1, generation: 2, adopt_father_id: 1, adoptions: [
    { id: 11, member_id: 4, father_id: 1, kind: '嗣父', father_name: 'HB', rel_key: '4|1|嗣父|' },
    { id: 12, member_id: 4, father_id: 2, kind: '嗣父', father_name: 'H2', rel_key: '4|2|嗣父|' }
  ] })
  const members = [
    mkMember(1, 'HB'), mkMember(2, 'H2'), H,
    mkMember(5, 'H0', { father_id: 4, generation: 3, lineage_side: '生父' }),                    // 本房
    mkMember(6, 'H1', { father_id: 4, generation: 3, lineage_side: '嗣父', lineage_adoption_id: 11 }), // 兼承本房那一房
    mkMember(7, 'H2k', { father_id: 4, generation: 3, lineage_side: '嗣父', lineage_adoption_id: 12 }) // 叔房
  ]
  const h = hang(members)
  ok(kidsOf(h, '4').join() === '5,6', '场景3：本房/生父房 + 兼承本房 都挂本人那份（HB 下）')
  ok(kidsOf(h, '4-adopt-2').join() === '7', '场景3：叔房副本挂叔房子嗣')
  ok(adoptRoomOptions(H, id => members.find(m => m.id === id)).map(o => o.value).join() === '0,11,12',
    '场景3：选项 = 本房 + 2 位嗣父房（0,11,12）')
}

// ── 场景 4：单嗣父 / 非兼祧 → 与改前一致（都挂本人那份）───────────────────────
{
  const S = mkMember(4, 'S', { father_id: 1, generation: 2, adopt_father_id: 2, adoptions: [
    { id: 11, member_id: 4, father_id: 2, kind: '嗣父', father_name: 'FS', rel_key: '4|2|嗣父|' }
  ] })
  const members = [
    mkMember(1, 'GS'), mkMember(2, 'FS'), S,
    mkMember(5, 'S0', { father_id: 4, generation: 3 }),
    mkMember(6, 'S1', { father_id: 4, generation: 3, lineage_side: '嗣父', lineage_adoption_id: 11 })
  ]
  const h = hang(members)
  ok(kidsOf(h, '4').join() === '5,6', '场景4：单嗣父子嗣都挂本人那份（与改前一致）')
  ok(kidsOf(h, '4-out').length === 0, '场景4：单嗣父生父副本不带子嗣（与改前一致）')
  const opts = adoptRoomOptions(S, id => members.find(m => m.id === id))
  ok(opts.length === 1 && opts[0].value === 0, '场景4：单嗣父不显示按房选项（只留本房）')
}

// ── 场景 5：录入选房标签 / 老数据映射显示 ─────────────────────────────────────
{
  const C = mkMember(4, 'C', { father_id: 1, generation: 2, adopt_father_id: 2, adoptions: [
    { id: 11, member_id: 4, father_id: 2, kind: '嗣父', father_name: '李瑞兴', rel_key: '4|2|嗣父|' },
    { id: 12, member_id: 4, father_id: 3, kind: '嗣父', father_name: '李瑞祥', rel_key: '4|3|嗣父|' }
  ] })
  const FB = mkMember(1, '李瑞风')
  const members = [FB, mkMember(2, '李瑞兴'), mkMember(3, '李瑞祥'), C]
  const getM = id => members.find(m => m.id === id)
  const opts = adoptRoomOptions(C, getM)
  ok(opts.length === 3, '场景5：兼祧 2 嗣父 → 3 个选项（本房 + 两位嗣父房）')
  ok(opts[0].value === 0 && opts[0].label === '本房（生父 李瑞风）', '场景5：本房标签：' + opts[0].label)
  ok(opts[1].value === 11 && opts[1].label.includes('李瑞兴') && opts[1].label.includes('主嗣父'), '场景5：主嗣父房标签：' + opts[1].label)
  ok(opts[2].value === 12 && opts[2].label.includes('李瑞祥'), '场景5：F2 房标签：' + opts[2].label)
  ok(childRoomLabel(C, { lineage_side: '嗣父', lineage_adoption_id: 12 }, getM).includes('李瑞祥'), '场景5：已按房落位显示房名')
  ok(childRoomLabel(C, { lineage_side: '嗣父' }, getM).includes('李瑞兴'), '场景5：老数据嗣父按主嗣父房显示')
  ok(childRoomLabel(C, {}, getM) === '', '场景5：老数据未填归属不显示（不改老库外观）')
  ok(groupChildrenByMother([
    { id: 5, lineage_side: '嗣父', lineage_adoption_id: 11, _roomResolved: true, mother_spouse_id: 0 },
    { id: 6, lineage_side: '生父', lineage_adoption_id: 0, _roomResolved: false, mother_spouse_id: 0 }
  ], C, { infer: false }).length === 1, '场景5：已按房落位的子女在房内不再被旧两线拆开')
  ok(lineSplitActive([
    { id: 5, lineage_side: '嗣父', _roomResolved: false }
  ], C) === true, '场景5：老数据未落房仍按旧两线分（兼容）')
}

// ── 场景 6：F2 房孩子带母亲（原配/继配）仍按母亲分组 ─────────────────────────
{
  const C = mkMember(4, 'C', { father_id: 1, generation: 2, adopt_father_id: 2, adoptions: [
    { id: 11, member_id: 4, father_id: 2, kind: '嗣父', father_name: 'F1', rel_key: '4|2|嗣父|' },
    { id: 12, member_id: 4, father_id: 3, kind: '嗣父', father_name: 'F2', rel_key: '4|3|嗣父|' }
  ], spouses: [{ id: 101, type: '正配' }, { id: 102, type: '继配' }] })
  const members = [
    mkMember(1, 'FB'), mkMember(2, 'F1'), mkMember(3, 'F2'), C,
    mkMember(5, 'F2a', { father_id: 4, generation: 3, lineage_side: '嗣父', lineage_adoption_id: 12, mother_spouse_id: 101 }),
    mkMember(6, 'F2b', { father_id: 4, generation: 3, lineage_side: '嗣父', lineage_adoption_id: 12, mother_spouse_id: 102 })
  ]
  const h = hang(members)
  ok(kidsOf(h, '4-adopt-3').join() === '5,6', '场景6：F2 房两子（原配/继配）都挂 F2 那份')
  const f2 = find(h, '4-adopt-3')
  ok(groupChildrenByMother(f2.children, f2, { infer: false }).length === 2, '场景6：F2 房内原配/继配母亲分组仍生效（2 组）')
}

// ── 场景 7：显式房号指向「已删除/不存在的房」→ 回退老规则不丢人 ───────────────
{
  const C = mkMember(4, 'C', { father_id: 1, generation: 2, adopt_father_id: 2, adoptions: [
    { id: 11, member_id: 4, father_id: 2, kind: '嗣父', father_name: 'F1', rel_key: '4|2|嗣父|' },
    { id: 12, member_id: 4, father_id: 3, kind: '嗣父', father_name: 'F2', rel_key: '4|3|嗣父|' }
  ] })
  const members = [
    mkMember(1, 'FB'), mkMember(2, 'F1'), mkMember(3, 'F2'), C,
    mkMember(5, 'X', { father_id: 4, generation: 3, lineage_side: '嗣父', lineage_adoption_id: 999 })
  ]
  const h = hang(members)
  const all = paths(h)
  ok(all.filter(x => (x.node._uid || String(x.node.id)) === '5').length === 1, '场景7：无效房号回退后孩子仍只出现一次')
  ok(parentOf(h, '5') === '4', '场景7：无效房号回退到主嗣父那份（lineage_side=嗣父）')
}

if (fail) { console.log(`\n=== 有失败项: ${fail} ===`); process.exit(1) }
console.log('\n=== 全部通过 ===')
