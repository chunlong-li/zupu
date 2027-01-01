// 入赘 / 赘婿标记（复用 members.clan_type='入赘'，不新增数据库列）
//
// 1) 标记：clan_type 为「入赘 / 入贅 / 招赘 / 赘婿…」即视为入赘（与后端 isRuzhuiClanType 同口径）。
// 2) 妻是谁：members 表没有 wife_id / married_in 之类字段；用既有关系推断：
//    ① 他的子女（father_id = 他）的 mother_id 指向的本谱女性成员；
//       多个子女的生母不一致时取子女最多的那位，并列取 id 小者。
//    ② 找不到时退回他本人的配偶记录（spouses，第一任）仅用于显示。
//    不新增字段、不改库；妻只影响显示（「入赘某氏（妻某某）」）和主根判断。
// 3) 入赘不参与「始祖 / 主根」选择（见 utils/mainRoot.js）。

const RUZHU_CLAN_TYPES = new Set([
  '入赘', '入贅', '招赘', '招贅', '赘婿', '贅婿', '赘壻', '贅壻'
])

// 出赘（本姓男子赘入他族；妻儿子女不再入本姓谱）：复用 clan_type='出赘'，不入赘/赘婿。
const CHUZHUI_CLAN_TYPES = new Set(['出赘', '出贅', '出赘外姓', '出贅外姓'])
export function isChuzhui(m) {
  if (!m) return false
  const ct = String(m.clan_type || '').trim()
  if (!ct) return false
  return CHUZHUI_CLAN_TYPES.has(ct) || /^出赘|^出贅/.test(ct)
}

export function isRuzhui(m) {
  if (!m) return false
  const ct = String(m.clan_type || '').trim()
  if (!ct) return false
  if (isChuzhui(m)) return false // 出赘是相反方向，绝不按入赘/赘婿处理
  if (RUZHU_CLAN_TYPES.has(ct)) return true
  // 兼容旧数据写法（如「招贅」「入贅某氏」）：含赘/贅/贄 字即算
  return /[赘贅贄]/.test(ct)
}

// 入赘/招赘/嫖赘的宗法标签（按 clan_type 区分；与后端 ruzhuiKindLabel 同口径）
export function ruzhuiKindLabel(m, opts = {}) {
  const ct = String((m && m.clan_type) || '').trim()
  const base = /[嫖嬎]/.test(ct) || /续赘|續贅/.test(ct)
    ? (opts.trad ? '嫖贅' : '嫖赘')
    : (/招赘|招贅/.test(ct) ? (opts.trad ? '招贅' : '招赘') : (opts.trad ? '入贅' : '入赘'))
  return base
}

export function chuzhuiMark(m, opts = {}) {
  if (!isChuzhui(m)) return ''
  return opts.trad ? '出贅' : '出赘'
}

// 谱书正文说明（出赘）：妻儿子女不再入本姓谱
export function chuzhuiText(m) {
  return isChuzhui(m) ? '出赘（妻儿子女不再入本姓谱）' : ''
}

// 推断的妻（本谱女性成员）id；推断不出返回 0
export function ruzhuiWifeId(m, members) {
  if (!isRuzhui(m)) return 0
  return childrenMotherId(m, members)
}

// 由「他的子女的 mother_id」找本谱女性（多个生母取子女最多者，并列取 id 小者）
function childrenMotherId(m, members) {
  if (!m) return 0
  const list = Array.isArray(members) ? members : []
  const byId = new Map()
  for (const x of list) byId.set(Number(x && x.id), x)
  const counts = new Map()
  for (const c of list) {
    if (!c || Number(c.father_id) !== Number(m.id)) continue
    const mid = Number(c.mother_id) || 0
    if (!mid || mid === Number(m.id)) continue
    const wife = byId.get(mid)
    if (!wife || Number(wife.gender) !== 2) continue
    counts.set(mid, (counts.get(mid) || 0) + 1)
  }
  if (!counts.size) return 0
  return [...counts.entries()].sort((a, b) => b[1] - a[1] || a[0] - b[0])[0][0]
}

// ===== 自动识别「疑似入赘（赘婿）未标入赘」 =====
//
// 判定口径（与后端 backend/internal/handler/ruzhui.go 的 ruzhuiSuspectWifeID 保持一致）：
//  1. 男（gender=1）；
//  2. 无本谱生父（father_id=0；生父在谱外只写在 birth_father_text，不改变本判定）；
//  3. 未被本谱他人收为嗣子 / 养子 / 嗣孙（没有带 father_id 的过继记录，foster_father_id 也为 0）；
//  4. 有子女，且子女的 mother_id 指向本谱女性成员（妻子是本族女儿）；
//  5. 当前 clan_type 不是入赘（否则无需提示）。
//
// 只用于提示 / 体检候选，不改任何数据。

function hasAdoptFather(m) {
  if (!m) return false
  if (Number(m.foster_father_id) > 0) return true
  const ads = Array.isArray(m.adoptions) ? m.adoptions : []
  return ads.some(a => a && Number(a.father_id || 0) > 0)
}

// 命中「疑似入赘」时返回推断出的妻（本谱女性成员对象）；未命中返回 null
export function ruzhuiSuspectWife(m, members) {
  if (!m || isRuzhui(m) || isChuzhui(m)) return null
  if (Number(m.gender) !== 1) return null
  if (Number(m.father_id) || 0) return null
  if (hasAdoptFather(m)) return null
  const wid = childrenMotherId(m, members)
  if (!wid) return null
  return (members || []).find(x => Number(x && x.id) === wid) || null
}

export function isRuzhuiSuspect(m, members) {
  return !!ruzhuiSuspectWife(m, members)
}

// 批量：返回疑似未标入赘的成员 id 集合（列表/标签用，一次扫描建索引）
export function ruzhuiSuspectIds(members) {
  const list = Array.isArray(members) ? members : []
  const byId = new Map()
  for (const x of list) byId.set(Number(x && x.id), x)
  // fatherId -> Map(motherId -> 子女数)，只统计 mother_id 指向本谱女性的子女
  const childMothers = new Map()
  for (const c of list) {
    const fid = Number(c && c.father_id) || 0
    const mid = Number(c && c.mother_id) || 0
    if (!fid || !mid || fid === mid) continue
    const w = byId.get(mid)
    if (!w || Number(w.gender) !== 2) continue
    if (!childMothers.has(fid)) childMothers.set(fid, new Map())
    const m = childMothers.get(fid)
    m.set(mid, (m.get(mid) || 0) + 1)
  }
  const ids = new Set()
  for (const m of list) {
    if (!m || isRuzhui(m) || isChuzhui(m)) continue
    if (Number(m.gender) !== 1) continue
    if (Number(m.father_id) || 0) continue
    if (hasAdoptFather(m)) continue
    const counts = childMothers.get(Number(m.id))
    if (counts && counts.size) ids.add(Number(m.id))
  }
  return ids
}

// 推断的妻（成员对象）；找不到返回 null
export function ruzhuiWife(m, members) {
  const id = ruzhuiWifeId(m, members)
  if (!id) return null
  return (members || []).find(x => Number(x && x.id) === id) || null
}

// 显示用妻信息：{ name, surname, fromMember }；并入赘本人的配偶记录（第一任）作兜底
function wifeInfo(m, members) {
  const w = ruzhuiWife(m, members)
  if (w) {
    const name = String(w.name || ((w.surname || '') + (w.given_name || '')) || '').trim()
    const surname = String(w.surname || '').trim() || name.slice(0, 1)
    return { name, surname, fromMember: true, id: Number(w.id) }
  }
  const sps = Array.isArray(m && m.spouses) ? m.spouses : []
  const sp = sps.find(s => s && (s.type === '正配')) || sps[0]
  if (sp) {
    const name = String(sp.name || ((sp.surname || '') + (sp.given_name || '')) || '').trim()
    const surname = String(sp.surname || '').trim() || name.slice(0, 1)
    if (name || surname) return { name, surname, fromMember: false, id: 0 }
  }
  return null
}

export function ruzhuiWifeSurname(m, members) {
  const info = wifeInfo(m, members)
  return info ? info.surname : ''
}

export function ruzhuiWifeName(m, members) {
  const info = wifeInfo(m, members)
  return info ? info.name : ''
}

// 关系格短标签：入赘 / 入赘某氏（牒记式条首、垂珠体关系格）
export function ruzhuiShortLabel(m, members, opts = {}) {
  if (!isRuzhui(m)) return ''
  const base = ruzhuiKindLabel(m, opts)
  const sur = ruzhuiWifeSurname(m, members)
  return sur ? base + sur + '氏' : base
}

// 资料格说明：入赘某氏（妻某某）；无妻信息时只写「入赘」
export function ruzhuiText(m, members, opts = {}) {
  if (!isRuzhui(m)) return ''
  const base = ruzhuiKindLabel(m, opts)
  const info = wifeInfo(m, members)
  if (!info) return base
  const sur = info.surname
  let t = base
  if (sur) t += sur + '氏'
  if (info.name) t += '（妻' + info.name + '）'
  return t
}

// 图上标注（宝塔/纯文字/垂吊/垂丝/书页）：入赘 / 入贅
export function ruzhuiMark(m, opts = {}) {
  if (!isRuzhui(m)) return ''
  return ruzhuiKindLabel(m, opts)
}


// ===== 入赘挂岳父（显示层，不改库）2026-12-27 Issue #4 =====
//
// 入赘女婿（clan_type=入赘）的亲生父母通常不在本谱，原本只能当一个「断代根」/孤立点。
// 按族谱惯例：入赘应承岳父一门 —— 把本人挂到岳父（本谱成员）的孩子位置，作为「赘婿」一支，
// 他的子女仍按 father_id 顺着这条线往下排。
//
// 推断链（不新增数据库列、不改任何数据）：
//   入赘成员 → 他的子女（father_id=他）的 mother_id 指向的本谱女性（= 妻，见 ruzhuiWifeId）
//   → 妻的 father_id（= 岳父）。
// 条件：
//   · 他本人当前在本谱名单里没有可挂的上辈（生父/生母不在名单）且没有可见的嗣父/养父；
//   · 妻、岳父都在当前名单里，且三者同纪（外纪/内纪不混挂）；
//   · 岳父不是他自己的后代（防成环）。
// 推断不到 → 原样返回，保持「不标始祖」的现状。
//
// 世代：只在显示副本上给「入赘者本人 + 他的后代」一个有效世代（generation 字段的副本值），
// 不回写数据库：
//   · 入赘者本人显示为岳父世代+1（= 妻子那一代；妻子世代更高时取妻子世代）；
//   · 他的后代至少比这个基准再深 d 代（d = 距入赘者的代数），若原 generation 已经够深则保持原值；
//   · 对没有入赘挂岳父的数据，返回的成员对象/世代完全不变（老数据零影响）。
const _RUZHU_ORIG_PARENT = (m) => {
  if (!m) return 0
  const f = Number(m.father_id) || 0
  return f || Number(m.mother_id) || 0
}

function ruzhuiHasVisibleAdoptParent(m, byId) {
  const ff = Number(m.foster_father_id) || 0
  if (ff && byId.has(ff)) return true
  const af = Number(m.adopt_father_id) || 0
  if (af && byId.has(af)) return true
  const ads = Array.isArray(m.adoptions) ? m.adoptions : []
  return ads.some(a => a && Number(a.father_id) > 0 && byId.has(Number(a.father_id)))
}

function ruzhuiIsAncestor(ancestorId, nodeId, byId) {
  let cur = byId.get(Number(nodeId) || 0)
  const seen = new Set()
  for (let guard = 0; cur && guard < 1000; guard++) {
    const p = _RUZHU_ORIG_PARENT(cur)
    if (!p) return false
    if (p === ancestorId) return true
    if (seen.has(p)) return false
    seen.add(p)
    cur = byId.get(p)
  }
  return false
}

/**
 * 为世系图/谱书返回带「入赘挂岳父」显示信息的成员副本数组；无入赘可挂时原样返回。
 * 副本上的字段：
 *   _ruzhui_father_id  挂到哪位岳父名下（lineageParentId 会优先用它）
 *   _ruzhui_wife_id    推断出的妻（本谱女性）
 *   _ruzhui_attach     true = 本份是挂岳父的赘婿节点
 *   generation         显示用世代（仅副本；库中 generation 不变）
 */
export function decorateRuzhuiHang(members, allMembers, opts = {}) {
  const arr = Array.isArray(members) ? members : []
  if (!arr.length) return arr
  // byId = 当前视图可见成员；allById = 全量成员（用于推断妻/岳父——例如垂丝图默认隐藏女儿时，
  // 妻子虽不在画面上，仍可用她推断岳父；但岳父必须可见才会挂过去）。
  const byId = new Map()
  for (const m of arr) if (m) byId.set(Number(m.id) || 0, m)
  const pool = Array.isArray(allMembers) && allMembers.length ? allMembers : arr
  const allById = new Map()
  for (const m of pool) if (m) allById.set(Number(m.id) || 0, m)
  const overrides = new Map()
  const attached = []
  for (const m of arr) {
    if (!m || !isRuzhui(m)) continue
    const id = Number(m.id) || 0
    if (!id) continue
    const f = Number(m.father_id) || 0
    const mo = Number(m.mother_id) || 0
    // 已有本谱可挂上辈（可见）→ 维持原挂法（不搬走）
    if ((f && byId.has(f)) || (mo && byId.has(mo))) continue
    if (ruzhuiHasVisibleAdoptParent(m, byId)) continue
    const wifeId = Number(ruzhuiWifeId(m, pool)) || 0
    const wife = allById.get(wifeId)
    if (!wife || Number(wife.gender) !== 2) continue
    const fatherId = Number(wife.father_id) || 0
    const father = byId.get(fatherId)
    if (!father || fatherId === id) continue
    const rt = m.record_type || '内纪'
    if ((wife.record_type || '内纪') !== rt || (father.record_type || '内纪') !== rt) continue
    if (ruzhuiIsAncestor(id, fatherId, allById)) continue
    const fatherGen = Number(father.generation) || 0
    const targetGen = Math.max(fatherGen + 1, Number(wife.generation) || 0)
    attached.push({ id, fatherId, wifeId, targetGen })
    // 妻子成员名是准名：配偶记录旧名显示层同步为成员名，不改库
    const wifeName = String(wife.name || ((wife.surname || '') + (wife.given_name || '')) || '').trim()
    let spouses = Array.isArray(m.spouses) ? m.spouses.map(sp => ({ ...sp })) : []
    const spIdx = spouses.findIndex(sp => sp && [sp.linked_member_id, sp.partner_member_id].some(v => Number(v) === wifeId))
    const syncSp = (sp) => ({ ...sp, name: wifeName || sp.name, surname: wife.surname || sp.surname || '', given_name: wife.given_name || sp.given_name || '', linked_member_id: wifeId, partner_member_id: wifeId, type: sp.type || '正配' })
    if (spIdx >= 0) spouses[spIdx] = syncSp(spouses[spIdx])
    else {
      const first = spouses.findIndex(sp => sp && (sp.type === '正配' || !sp.type))
      if (first >= 0) spouses[first] = syncSp(spouses[first])
      else if (wifeName) spouses = [{ name: wifeName, surname: wife.surname || '', given_name: wife.given_name || '', type: '正配', linked_member_id: wifeId, partner_member_id: wifeId }, ...spouses]
    }
    overrides.set(id, {
      _ruzhui_father_id: fatherId,
      _ruzhui_wife_id: wifeId,
      _ruzhui_wife_name: wifeName,
      _ruzhui_attach: true,
      _ruzhui_base_gen: targetGen,
      generation: targetGen,
      spouses
    })
  }
  if (!attached.length) return arr

  // 子女/后代下移：只影响显示副本；原 generation 已足够深则保持
  const children = new Map()
  for (const m of arr) {
    if (!m) continue
    const p = _RUZHU_ORIG_PARENT(m)
    if (!p || !byId.has(p)) continue
    if (!children.has(p)) children.set(p, [])
    children.get(p).push(m)
  }
  for (const at of attached) {
    const queue = [{ id: at.id, depth: 0 }]
    const seen = new Set([at.id])
    while (queue.length) {
      const { id, depth } = queue.shift()
      for (const child of children.get(id) || []) {
        const cid = Number(child.id) || 0
        if (!cid || seen.has(cid)) continue
        seen.add(cid)
        const d = depth + 1
        const orig = Number(child.generation) || 0
        const want = at.targetGen + d
        const gen = Math.max(orig, want)
        const o = overrides.get(cid) || {}
        // 子辈自己若也是「入赘挂岳父」的节点，保留它自己的基准世代
        if (!o._ruzhui_attach) {
          if (o.generation === undefined || gen > o.generation) o.generation = gen
        }
        if (Object.keys(o).length) overrides.set(cid, o)
        queue.push({ id: cid, depth: d })
      }
    }
  }
  const mapped = arr.map(m => {
    const o = overrides.get(Number(m && m.id) || 0)
    return o ? { ...m, ...o } : m
  })
  if (!opts.mergeWife) return mapped
  // 树图只出一组：妻子主节点并入女婿组（妻作配偶显示、子女随女婿线），
  // 否则妻子带女婿、女婿单列带正配重复两组。妻另有他夫子女时不合并，防丢支。
  const mergeWifeIds = new Set()
  for (const at of attached) {
    if (!byId.has(at.wifeId)) continue
    const wife = byId.get(at.wifeId)
    if (Array.isArray(wife.adoptions) && wife.adoptions.length) continue
    // 代表「妻」的配偶行 id：任一成员配偶记录里 linked/partner 指向妻的行
    // （含锚点女婿名下那行），以及妻自己名下的配偶行。子女只填
    // mother_spouse_id、mother_id=0 时靠它认母（树图数据带 spouses 才认得出；
    // 认不出时维持旧口径）。锚点夫妻的子女（father_id=女婿）引用这些行是
    // 正常归组，不阻合并；father_id=0 或他夫却引用，说明这孩子挂在妻这条
    // 线上，妻节点一移除就成孤儿/丢支，必须保留妻主节点。
    const wifeSpouseRowIds = new Set()
    for (const x of arr) {
      for (const sp of (x && Array.isArray(x.spouses) ? x.spouses : [])) {
        if (!sp || !Number(sp.id)) continue
        if (Number(sp.linked_member_id) === at.wifeId || Number(sp.partner_member_id) === at.wifeId) {
          wifeSpouseRowIds.add(Number(sp.id))
        }
      }
    }
    for (const sp of (Array.isArray(wife.spouses) ? wife.spouses : [])) {
      if (sp && Number(sp.id)) wifeSpouseRowIds.add(Number(sp.id))
    }
    const otherChild = arr.some(c => {
      if (!c || Number(c.father_id) === at.id) return false // 锚点子女随女婿组
      if (Number(c.mother_id) === at.wifeId) return true // father_id=0 也阻合并，防无父子女成孤儿
      if (Number(c.father_id) === at.wifeId) return true // 子女挂妻名下（旧口径女儿填 father_id），移除妻即丢父线
      const msid = Number(c.mother_spouse_id) || 0
      return !!msid && wifeSpouseRowIds.has(msid)
    })
    if (!otherChild) mergeWifeIds.add(at.wifeId)
  }
  return mapped.filter(m => !mergeWifeIds.has(Number(m && m.id) || 0))
}
