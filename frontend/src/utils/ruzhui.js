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

export function isRuzhui(m) {
  if (!m) return false
  const ct = String(m.clan_type || '').trim()
  if (!ct) return false
  if (RUZHU_CLAN_TYPES.has(ct)) return true
  // 兼容旧数据写法（如「招贅」「入贅某氏」）：含赘/贅/贄 字即算
  return /[赘贅贄]/.test(ct)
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
  if (!m || isRuzhui(m)) return null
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
    if (!m || isRuzhui(m)) continue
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
  const trad = !!opts.trad
  const base = trad ? '入贅' : '入赘'
  const sur = ruzhuiWifeSurname(m, members)
  return sur ? base + sur + '氏' : base
}

// 资料格说明：入赘某氏（妻某某）；无妻信息时只写「入赘」
export function ruzhuiText(m, members, opts = {}) {
  if (!isRuzhui(m)) return ''
  const trad = !!opts.trad
  const base = trad ? '入贅' : '入赘'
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
  return opts.trad ? '入贅' : '入赘'
}
