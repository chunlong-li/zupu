// 世系图可视化筛选（纯函数，无 Vue 依赖，可 node 单测）
//
// 四项能力共用同一口径「上行父节点」：
//   有养父/嗣父/继父等承嗣关系时父 = 承嗣父（嗣父优先于养父，与后端 fillAdoptFather 一致），
//   上行链/两人关系路径经承嗣父往上走、同样变色；入赘挂岳父时父 = 岳父；
//   其余父 = 生父，无生父取生母（与 lineageParentId 同口径）。旁支不变色。

import { lineageParentId } from './lineage.js'
import { decorateRuzhuiHang, isRuzhui, ruzhuiWifeId, ruzhuiSuspectWife } from './ruzhui.js'

export function memberName(m) {
  if (!m) return ''
  return m.name || ((m.surname || '') + (m.given_name || ''))
}

// 建父映射：id -> 父 id（0 = 无父/根）。ruzhuiHangOn 控制入赘是否挂岳父。
export function buildParentMap(members, { ruzhuiHangOn = true } = {}) {
  const list = Array.isArray(members) ? members : []
  const ids = new Set(list.map(m => Number(m && m.id)))
  // 入赘挂岳父复用作者 decorateRuzhuiHang：取其 _ruzhui_father_id 作为上行父
  const ruzhuiHang = new Map()
  if (ruzhuiHangOn) {
    for (const m of decorateRuzhuiHang(list, list)) {
      if (m && m._ruzhui_attach && Number(m._ruzhui_father_id) > 0) {
        ruzhuiHang.set(Number(m.id), { fatherInLawId: Number(m._ruzhui_father_id) })
      }
    }
  }
  const parent = new Map()
  for (const m of list) {
    if (!m) continue
    const id = Number(m.id)
    let p = Number(m.adopt_father_id) || 0
    if (!p && Array.isArray(m.adoptions)) {
      // 接口没带 adopt_father_id 时从 adoptions 推：嗣父优先，其次养父（继父等同口径）
      for (const kind of ['嗣父', '养父']) {
        const hit = m.adoptions.find(a => a && String(a.kind || '嗣父').trim() === kind && Number(a.father_id) > 0)
        if (hit) { p = Number(hit.father_id); break }
      }
      // 继父/义父等其他承嗣写法同样随承嗣父一系，不漏；嗣祖是祖辈不当承嗣父
      if (!p) {
        const hit = m.adoptions.find(a => a && String(a.kind || '').trim() !== '嗣祖' && Number(a.father_id) > 0)
        if (hit) p = Number(hit.father_id)
      }
    }
    if (!p) {
      const rz = ruzhuiHang.get(id)
      if (rz && rz.fatherInLawId) p = Number(rz.fatherInLawId)
    }
    if (!p) p = lineageParentId(m)
    if (p === id || !ids.has(p)) p = 0
    parent.set(id, p)
  }
  return parent
}

export function buildChildrenMap(parentMap) {
  const children = new Map()
  for (const [id, p] of parentMap) {
    if (!p) continue
    if (!children.has(p)) children.set(p, [])
    children.get(p).push(id)
  }
  return children
}

// 世代区间过滤：返回区间内成员 id 集合；from/to 皆空返回 null（不过滤）；
// 无世代（generation 非正数）的成员不落在任何区间内
export function generationRangeIds(members, from, to) {
  const f = Number(from) || 0
  const t = Number(to) || 0
  if (!f && !t) return null
  const lo = f && t ? Math.min(f, t) : (f || -Infinity)
  const hi = f && t ? Math.max(f, t) : (t || Infinity)
  const out = new Set()
  for (const m of members || []) {
    const g = Number(m && m.generation)
    if (m && g > 0 && g >= lo && g <= hi) out.add(Number(m.id))
  }
  return out
}

// 世代下拉选项：数据里实际出现的世代去重升序，label「第X世」；
// 无世代/世代非正数的成员不产生选项。返回 [{ value, label }]
export function generationOptions(members) {
  const gens = new Set()
  for (const m of members || []) {
    const g = Number(m && m.generation)
    if (Number.isFinite(g) && g > 0) gens.add(g)
  }
  return [...gens].sort((a, b) => a - b).map(g => ({ value: g, label: `第${g}世` }))
}

// 归一世代区间（确认时用）：空/非正数视为不限（null）；起>止时交换纠正。
// 返回 { from, to }，任一可为 null（该端不限），两者皆 null = 不过滤
export function normalizeGenerationRange(from, to) {
  let f = Number(from) > 0 ? Number(from) : null
  let t = Number(to) > 0 ? Number(to) : null
  if (f !== null && t !== null && f > t) [f, t] = [t, f]
  return { from: f, to: t }
}

// 五服/九族互斥切换：再按当前模式取消（''），按另一个直接切换过去
export function toggleKinMode(current, mode) {
  return current === mode ? '' : mode
}

// 五服/九族可见集：范围内亲属 + 本人；没选人返回 null（不过滤）
export function kinVisibleIds(kinSet, focusId) {
  const id = Number(focusId) || 0
  if (!id) return null
  return new Set([...(kinSet || []), id])
}

// 上行链：[本人, 父, 祖父, …, 始祖]（防环）
export function ancestorChain(parentMap, id) {
  const chain = []
  const seen = new Set()
  let cur = Number(id) || 0
  while (cur && !seen.has(cur)) {
    seen.add(cur)
    chain.push(cur)
    cur = parentMap.get(cur) || 0
  }
  return chain
}

// 选中人物前后辈范围：向上 up 辈祖先 + 向下 down 辈后代（含本人）
export function neighborhoodIds(parentMap, childrenMap, id, up, down, members = null) {
  const out = new Set()
  const start = Number(id) || 0
  if (!start) return out
  out.add(start)
  const upN = Math.max(0, Number(up) || 0)
  const chain = ancestorChain(parentMap, start)
  for (let i = 1; i <= upN && i < chain.length; i++) out.add(chain[i])
  const downN = Math.max(0, Number(down) || 0)
  let frontier = [start]
  for (let d = 0; d < downN; d++) {
    const next = []
    for (const cur of frontier) {
      for (const c of childrenMap.get(cur) || []) {
        if (!out.has(c)) { out.add(c); next.push(c) }
      }
    }
    frontier = next
    if (!frontier.length) break
  }
  // 赘婿随老婆：选赘婿带妻子，选妻子带赘婿（前后辈范围含配偶一侧）
  if (members) {
    const wifeMap = ruzhuiWifeMap(members)
    if (wifeMap.get(start)) out.add(wifeMap.get(start))
    for (const [husband, wife] of wifeMap) if (wife === start) out.add(husband)
  }
  return out
}

// 两人最近共祖：返回 { ancestorId, distA, distB, pathA, pathB } 或 null（无共祖）
// pathA/pathB 为各自到共祖的上行链（含本人与共祖）
export function nearestCommonAncestor(parentMap, a, b) {
  const chainA = ancestorChain(parentMap, a)
  const chainB = ancestorChain(parentMap, b)
  if (!chainA.length || !chainB.length) return null
  const posB = new Map(chainB.map((id, i) => [id, i]))
  for (let i = 0; i < chainA.length; i++) {
    const j = posB.get(chainA[i])
    if (j !== undefined) {
      return {
        ancestorId: chainA[i],
        distA: i,
        distB: j,
        pathA: chainA.slice(0, i + 1),
        pathB: chainB.slice(0, j + 1)
      }
    }
  }
  return null
}

// 排行字符串 → 序数（长子=1、次子=2、行三=3、幼=99；取不到返回 0）
export function rankNumber(rank) {
  const s = String(rank || '').trim()
  if (!s) return 0
  const digit = s.match(/\d+/)
  if (digit) return Number(digit[0]) || 0
  if (/长|長/.test(s)) return 1
  if (/次/.test(s)) return 2
  if (/幼|末/.test(s)) return 99
  const cn = { 一: 1, 二: 2, 三: 3, 四: 4, 五: 5, 六: 6, 七: 7, 八: 8, 九: 9, 十: 10 }
  const m = s.match(/[一二三四五六七八九十]+/)
  if (!m) return 0
  const t = m[0]
  if (t === '十') return 10
  if (t.startsWith('十')) return 10 + (cn[t[1]] || 0)
  if (t.endsWith('十')) return (cn[t[0]] || 0) * 10
  if (t.includes('十')) return (cn[t[0]] || 0) * 10 + (cn[t[2]] || 0)
  return cn[t] || 0
}

function isFemale(m) { return Number(m && m.gender) === 2 }

// 是否配偶：spouses 记录里认 linked_member_id/partner_member_id，或共同子女的父/母
function areSpouses(byId, members, a, b) {
  for (const [x, y] of [[a, b], [b, a]]) {
    const sps = byId.get(x) && byId.get(x).spouses
    // 同谱夫妻：配偶记录 id 与成员 id 是两套编号，只认 linked_member_id（后端
    // with-spouses 读时归一）/partner_member_id；spouse_id 是配偶记录编号，
    // 与成员 id 撞号时会把无关成员误认成夫妻，故不作兜底。
    if (Array.isArray(sps) && sps.some(s => s && [s.linked_member_id, s.partner_member_id].some(v => Number(v) === y))) return true
  }
  return (members || []).some(m => m &&
    ((Number(m.father_id) === a && Number(m.mother_id) === b) ||
     (Number(m.father_id) === b && Number(m.mother_id) === a)))
}

// 赘婿随老婆：赘婿 id -> 妻 id（已标入赘或疑似入赘，妻为本谱女性成员）。
// 与树挂载开关无关：开关关时女婿独立成根，亲属称谓仍经妻子算（岳父不是父亲）。
export function ruzhuiWifeMap(members) {
  const list = members || []
  const out = new Map()
  for (const m of list) {
    if (!m || Number(m.gender) !== 1) continue
    let wid = 0
    if (isRuzhui(m)) wid = ruzhuiWifeId(m, list)
    else {
      const w = ruzhuiSuspectWife(m, list)
      if (w) wid = Number(w.id)
    }
    if (wid && wid !== Number(m.id)) out.set(Number(m.id), wid)
  }
  return out
}

// 妻之亲属称谓 -> 赘婿对他的称谓（t 为他对妻子的称谓）
function inLawTitle(t) {
  if (!t) return ''
  const direct = {
    父亲: '岳父', 母亲: '岳母', 儿子: '继子', 女儿: '继女',
    兄: '内兄', 弟: '内弟', 姐: '大姨', 妹: '小姨',
    兄弟: '内兄弟', 姐妹: '大小姨',
    伯父: '伯岳父', 叔父: '叔岳父', 叔伯: '叔伯岳父', 姑母: '妻姑母',
    侄子: '内侄', 侄女: '内侄女'
  }
  if (direct[t]) return direct[t]
  let m = t.match(/^外(曾)?祖(父|母)$/)
  if (m) return `外${m[1] || ''}岳祖${m[2]}`
  m = t.match(/^(曾|高|天|烈|太|远|鼻)?祖(父|母)$/)
  if (m) return `${m[1] || ''}岳祖${m[2]}`
  m = t.match(/^(堂|从堂|族)(兄|弟|兄弟)$/)
  if (m) return `内${t}`
  m = t.match(/^(堂|从堂|族)(姐|妹|姐妹)$/)
  if (m) return m[1] + (m[2] === '姐' ? '大姨' : m[2] === '妹' ? '小姨' : '大小姨')
  m = t.match(/^(堂|从堂|族)(伯|叔|叔伯)$/)
  if (m) return `${t}岳父`
  m = t.match(/^(堂|从堂|族)姑母$/)
  if (m) return `妻${t}`
  m = t.match(/^(伯|叔|叔伯)(曾|高)?祖父$/)
  if (m) return `${m[1]}岳${m[2] || ''}祖父`
  m = t.match(/^姑(曾|高)?祖母$/)
  if (m) return `妻姑${m[1] || ''}祖母`
  m = t.match(/^(堂|从堂|族)?(侄孙女?|曾侄孙女?|玄侄孙女?|侄女?)$/)
  if (m) return `内${t}`
  if (/^(孙|曾孙|玄孙|来孙)/.test(t)) return `妻之${t}`
  return `妻之${t}`
}

// 妻之亲属对赘婿的称谓（t 为该亲属对妻子的称谓）
function sonInLawTitle(t) {
  if (!t) return ''
  const direct = {
    父亲: '女婿', 母亲: '女婿',
    祖父: '孙女婿', 祖母: '孙女婿',
    曾祖父: '曾孙女婿', 曾祖母: '曾孙女婿',
    高祖父: '玄孙女婿', 高祖母: '玄孙女婿',
    兄: '妹夫', 姐: '妹夫', 弟: '姐夫', 妹: '姐夫',
    兄弟: '姐夫/妹夫', 姐妹: '姐夫/妹夫',
    伯父: '侄女婿', 叔父: '侄女婿', 叔伯: '侄女婿', 姑母: '侄女婿',
    侄子: '姑父', 侄女: '姑父', 儿子: '继父', 女儿: '继父'
  }
  if (direct[t]) return direct[t]
  let m = t.match(/^(堂|从堂|族)(兄|姐)$/)
  if (m) return `${m[1]}妹夫`
  m = t.match(/^(堂|从堂|族)(弟|妹)$/)
  if (m) return `${m[1]}姐夫`
  m = t.match(/^(堂|从堂|族)(伯|叔|叔伯|姑母)$/)
  if (m) return `${m[1]}侄女婿`
  m = t.match(/^(伯|叔|叔伯)(曾|高)?祖父$/) || t.match(/^姑(曾|高)?祖母$/)
  if (m) return m[2] ? '曾侄孙女婿' : '侄孙女婿'
  m = t.match(/^(堂|从堂|族)(侄女?|侄孙女?)$/)
  if (m) return `${m[1]}姑父`
  if (/^(天|烈|太|远|鼻)祖/.test(t)) return '远孙女婿'
  return '姻亲'
}

// 旁系前缀：距共祖 1 代无前缀，2 堂，3 从堂，4 及更远族
function collateralPrefix(d) {
  if (d <= 1) return ''
  if (d === 2) return '堂'
  if (d === 3) return '从堂'
  return '族'
}

// 以 base 为基准，other 是 base 的什么称呼。算不出返回 ''
function titleOf(byId, members, parentMap, base, other) {
  const r = nearestCommonAncestor(parentMap, base, other)
  if (!r) return ''
  const a = r.distA // base 上行到共祖代数
  const b = r.distB // other 上行到共祖代数
  const female = isFemale(byId.get(other))
  // 直系长辈
  if (b === 0) {
    const male = ['父亲', '祖父', '曾祖父', '高祖父', '天祖父', '烈祖父', '太祖父', '远祖父', '鼻祖父']
    const fem = ['母亲', '祖母', '曾祖母', '高祖母', '天祖母', '烈祖母', '太祖母', '远祖母', '鼻祖母']
    return (female ? fem : male)[a - 1] || `远祖（上${a}代）`
  }
  // 直系晚辈
  if (a === 0) {
    const male = ['儿子', '孙子', '曾孙', '玄孙', '来孙', '晜孙', '仍孙', '云孙', '耳孙']
    const fem = ['女儿', '孙女', '曾孙女', '玄孙女', '来孙女', '晜孙女', '仍孙女', '云孙女', '耳孙女']
    return (female ? fem : male)[b - 1] || `远孙（下${b}代）`
  }
  // 长幼比较：共祖之下第一代（path 末位前一位）的排行，other 侧 vs base 侧
  const rankBaseSide = rankNumber(byId.get(r.pathA[a - 1]) && byId.get(r.pathA[a - 1]).rank)
  const rankOtherSide = rankNumber(byId.get(r.pathB[b - 1]) && byId.get(r.pathB[b - 1]).rank)
  const senior = rankBaseSide && rankOtherSide && rankOtherSide !== rankBaseSide
    ? (rankOtherSide < rankBaseSide ? 1 : -1) : 0 // 1=other 侧居长，-1=居幼，0=排行未记/不明
  const diff = a - b // >0 other 高辈，<0 other 低辈
  if (diff === 0) {
    const prefix = collateralPrefix(a)
    if (senior === 0) return prefix + (female ? '姐妹' : '兄弟')
    return prefix + (female ? (senior > 0 ? '姐' : '妹') : (senior > 0 ? '兄' : '弟'))
  }
  if (diff > 0) {
    const prefix = collateralPrefix(b)
    if (female) {
      const stem = ['姑母', '姑祖母', '姑曾祖母', '姑高祖母'][diff - 1]
      return stem ? prefix + stem : `${prefix}从祖母（高${diff}辈）`
    }
    // 伯/叔按长幼，排行不明用「叔伯」
    const boShu = senior === 0 ? '叔伯' : (senior > 0 ? '伯' : '叔')
    const stem = diff === 1
      ? (senior === 0 ? '叔伯' : boShu + (prefix ? '' : '父'))
      : (['祖父', '曾祖父', '高祖父'][diff - 2] ? boShu + ['祖父', '曾祖父', '高祖父'][diff - 2] : '')
    return stem ? prefix + stem : `${prefix}从祖父（高${diff}辈）`
  }
  const down = -diff
  const prefix = collateralPrefix(a)
  const stem = (female
    ? ['侄女', '侄孙女', '曾侄孙女', '玄侄孙女']
    : ['侄', '侄孙', '曾侄孙', '玄侄孙'])[down - 1]
  return stem ? prefix + stem + (!prefix && down === 1 && !female ? '子' : '') : `${prefix}族孙辈（低${down}辈）`
}

// 母亲 id（生母或嗣母/养母成员）：继子随父一系，嗣母称母亲
function motherIdOf(m) {
  if (!m) return 0
  if (Array.isArray(m.adoptions)) {
    const hit = m.adoptions.find(x => x && Number(x.mother_id) > 0)
    if (hit) return Number(hit.mother_id)
  }
  return Number(m.mother_id) || 0
}

// other 对妻子的称谓（母系直系补齐：岳母/外祖辈不在父系链上，单列）
function wifeSideTitle(byId, members, parentMap, wifeId, otherId) {
  const wife = byId.get(wifeId)
  const other = byId.get(otherId)
  if (!wife || !other) return ''
  if (Number(wife.father_id) === otherId) return '父亲'
  if (Number(wife.mother_id) === otherId) return '母亲'
  for (const pid of [Number(wife.father_id) || 0, Number(wife.mother_id) || 0]) {
    const p = pid && byId.get(pid)
    if (!p) continue
    const maternal = pid === Number(wife.mother_id)
    if (Number(p.father_id) === otherId) return maternal ? '外祖父' : '祖父'
    if (Number(p.mother_id) === otherId) return maternal ? '外祖母' : '祖母'
  }
  // 同母兄弟姐妹（父系链算不出时）
  const sameParent = (Number(wife.father_id) && Number(wife.father_id) === Number(other.father_id)) ||
    (Number(wife.mother_id) && Number(wife.mother_id) === Number(other.mother_id))
  if (sameParent) {
    const rw = rankNumber(wife.rank); const ro = rankNumber(other.rank)
    const elder = rw && ro && rw !== ro ? ro < rw : null
    if (elder === null) return isFemale(other) ? '姐妹' : '兄弟'
    return isFemale(other) ? (elder ? '姐' : '妹') : (elder ? '兄' : '弟')
  }
  return titleOf(byId, members, parentMap, wifeId, otherId)
}

// 两人称谓：{ bOfA: 乙是甲的…, aOfB: 甲是乙的… }；夫妻单列，算不出为空串
// 口径：继子/养子/嗣子随嗣父/养父/继父一系（父映射承嗣父优先，上下辈都有）；
//       赘婿随老婆——妻族称谓经妻子变换（岳父/岳母/内兄/大姨…，反向女婿/姐夫/妹夫…），
//       不把岳父算成父亲。赘婿本人后代仍按父系（儿子/孙子）。
export function kinshipTitle(members, parentMap, a, b) {
  const byId = new Map((members || []).map(m => [Number(m && m.id), m]))
  const A = Number(a); const B = Number(b)
  if (!A || !B || A === B) return { bOfA: '', aOfB: '' }
  if (areSpouses(byId, members, A, B)) {
    return {
      bOfA: isFemale(byId.get(B)) ? '妻子' : '丈夫',
      aOfB: isFemale(byId.get(A)) ? '妻子' : '丈夫'
    }
  }
  const wifeMap = ruzhuiWifeMap(members)
  const wifeA = wifeMap.get(A) || 0
  const wifeB = wifeMap.get(B) || 0
  // 两赘婿娶姐妹：连襟
  if (wifeA && wifeB && wifeA !== wifeB) {
    const wa = byId.get(wifeA); const wb = byId.get(wifeB)
    const sisters = wa && wb && ((Number(wa.father_id) && Number(wa.father_id) === Number(wb.father_id)) ||
      (Number(wa.mother_id) && Number(wa.mother_id) === Number(wb.mother_id)))
    if (sisters) return { bOfA: '连襟', aOfB: '连襟' }
  }
  const isDescendantOf = (id, anc) => ancestorChain(parentMap, id).includes(anc)
  if (wifeA && B !== wifeA && !isDescendantOf(B, A)) {
    const t = wifeSideTitle(byId, members, parentMap, wifeA, B)
    if (t) return { bOfA: inLawTitle(t), aOfB: sonInLawTitle(t) }
  }
  if (wifeB && A !== wifeB && !isDescendantOf(A, B)) {
    const t = wifeSideTitle(byId, members, parentMap, wifeB, A)
    if (t) return { bOfA: sonInLawTitle(t), aOfB: inLawTitle(t) }
  }
  // 女儿之子：外孙/外甥（赘婿之子对岳父是外孙，不按挂载链算孙子）
  const momB = motherIdOf(byId.get(B))
  const mom = momB && byId.get(momB)
  if (mom && A !== momB) {
    if (Number(mom.father_id) === A || Number(mom.mother_id) === A) {
      return {
        bOfA: isFemale(byId.get(B)) ? '外孙女' : '外孙',
        aOfB: isFemale(byId.get(A)) ? '外祖母' : '外祖父'
      }
    }
    const aNode = byId.get(A)
    const momSibling = aNode && ((Number(mom.father_id) && Number(mom.father_id) === Number(aNode.father_id)) ||
      (Number(mom.mother_id) && Number(mom.mother_id) === Number(aNode.mother_id)))
    if (momSibling) {
      return {
        bOfA: isFemale(byId.get(B)) ? '外甥女' : '外甥',
        aOfB: isFemale(aNode) ? '姨母' : '舅舅'
      }
    }
  }
  const momA = motherIdOf(byId.get(A))
  const momANode = momA && byId.get(momA)
  if (momANode && B !== momA && (Number(momANode.father_id) === B || Number(momANode.mother_id) === B)) {
    return {
      bOfA: isFemale(byId.get(B)) ? '外祖母' : '外祖父',
      aOfB: isFemale(byId.get(A)) ? '外孙女' : '外孙'
    }
  }
  // 母亲（生母/嗣母/养母）不在父系链上，单列；其余走父映射（承嗣父优先）
  let bOfA = motherIdOf(byId.get(A)) === B ? '母亲' : titleOf(byId, members, parentMap, A, B)
  let aOfB = motherIdOf(byId.get(B)) === A ? '母亲' : titleOf(byId, members, parentMap, B, A)
  if (!bOfA && motherIdOf(byId.get(B)) === A) bOfA = isFemale(byId.get(B)) ? '女儿' : '儿子'
  if (!aOfB && motherIdOf(byId.get(A)) === B) aOfB = isFemale(byId.get(A)) ? '女儿' : '儿子'
  return { bOfA, aOfB }
}

// 两人关系路径 id 集合（高亮/只显示路径用）：赘婿与妻族人路径经妻子，
// 其余为两人到共祖的上行链；无共祖返回 null
export function relationPathIds(members, parentMap, a, b) {
  const A = Number(a); const B = Number(b)
  if (!A || !B) return null
  const wifeMap = ruzhuiWifeMap(members)
  const viaWife = (sonInLaw, wife, other) => {
    if (other === wife) return new Set([sonInLaw, wife])
    const r = nearestCommonAncestor(parentMap, wife, other)
    if (!r) return null
    return new Set([sonInLaw, wife, ...r.pathA, ...r.pathB])
  }
  const wifeA = wifeMap.get(A) || 0
  const wifeB = wifeMap.get(B) || 0
  if (wifeA && B !== wifeA && !ancestorChain(parentMap, B).includes(A)) {
    const p = viaWife(A, wifeA, B)
    if (p) return p
  }
  if (wifeB && A !== wifeB && !ancestorChain(parentMap, A).includes(B)) {
    const p = viaWife(B, wifeB, A)
    if (p) return p
  }
  const r = nearestCommonAncestor(parentMap, A, B)
  return r ? new Set([...r.pathA, ...r.pathB]) : null
}

// 两人关系文字说明：共祖与代数距离 + 称谓（乙是甲的…/甲是乙的…）
export function relationText(members, parentMap, a, b) {
  const byId = new Map((members || []).map(m => [Number(m && m.id), m]))
  const nameOf = (id) => memberName(byId.get(Number(id))) || ('#' + id)
  const genOf = (id) => {
    const g = Number(byId.get(Number(id)) && byId.get(Number(id)).generation)
    return Number.isFinite(g) && g > 0 ? `第${g}世` : ''
  }
  if (!a || !b) return ''
  if (Number(a) === Number(b)) return `${nameOf(a)} 与本人为同一人`
  const kin = kinshipTitle(members, parentMap, a, b)
  const kinText = kin.bOfA && kin.aOfB
    ? `；称谓：${nameOf(b)} 是 ${nameOf(a)} 的${kin.bOfA}，${nameOf(a)} 是 ${nameOf(b)} 的${kin.aOfB}` : ''
  // 赘婿随老婆：与妻族人的关系经妻子相连，不按共祖/直系说
  const wifeMap = ruzhuiWifeMap(members)
  const wifeA = wifeMap.get(Number(a)) || 0
  const wifeB = wifeMap.get(Number(b)) || 0
  if (kinText && wifeA && Number(b) !== wifeA && !ancestorChain(parentMap, Number(b)).includes(Number(a))) {
    return `${nameOf(a)} 与 ${nameOf(b)} 经妻子 ${nameOf(wifeA)} 相连${kinText}`
  }
  if (kinText && wifeB && Number(a) !== wifeB && !ancestorChain(parentMap, Number(a)).includes(Number(b))) {
    return `${nameOf(b)} 与 ${nameOf(a)} 经妻子 ${nameOf(wifeB)} 相连${kinText}`
  }
  const r = nearestCommonAncestor(parentMap, a, b)
  if (!r) return kinText
    ? `${nameOf(a)} 与 ${nameOf(b)} 为夫妻${kinText}`
    : `${nameOf(a)} 与 ${nameOf(b)} 在本谱内无共同祖先（不同支/外姓入谱）`
  const anc = nameOf(r.ancestorId)
  const ancGen = genOf(r.ancestorId)
  if (r.distA === 0) return `${nameOf(a)} 是 ${nameOf(b)} 的直系祖先，相隔 ${r.distB} 代${kinText}`
  if (r.distB === 0) return `${nameOf(b)} 是 ${nameOf(a)} 的直系祖先，相隔 ${r.distA} 代${kinText}`
  const sameGen = r.distA === r.distB
  return `共祖：${anc}${ancGen ? '（' + ancGen + '）' : ''}；${nameOf(a)} 距共祖 ${r.distA} 代，${nameOf(b)} 距共祖 ${r.distB} 代` +
    (sameGen ? '，两人同辈' : `，两人相差 ${Math.abs(r.distA - r.distB)} 辈`) + kinText
}

// 五服内亲属集合（以本人为中心，不含本人）：
//   上至高祖（上 4 代）、下至玄孙（下 4 代），旁系至同高祖的族兄弟一辈。
//   判定：本人上行到共祖 a 代（a≤4），对方从共祖下行 b 代，a+b≤8 且世代差 |a-b|≤4。
//   父节点口径与上行链一致（过继经嗣父/养父、入赘经岳父），配偶不在五服血亲内。
export function wufuSet(parentMap, childrenMap, id, members = null) {
  const out = new Set()
  const start = Number(id) || 0
  if (!start) return out
  const chain = ancestorChain(parentMap, start) // [本人, 父, 祖, 曾祖, 高祖, …]
  for (let a = 0; a <= 4 && a < chain.length; a++) {
    const anc = chain[a]
    // 从共祖向下 BFS，b 为下行代数
    let frontier = [anc]
    const seen = new Set([anc])
    for (let b = 0; b <= 8 - a; b++) {
      if (Math.abs(a - b) <= 4) {
        for (const cur of frontier) if (cur !== start) out.add(cur)
      }
      if (b === 8 - a) break
      const next = []
      for (const cur of frontier) {
        for (const c of childrenMap.get(cur) || []) {
          if (!seen.has(c)) { seen.add(c); next.push(c) }
        }
      }
      frontier = next
      if (!frontier.length) break
    }
  }
  // 赘婿随老婆：赘婿五服/九族随妻子一系（并入妻子整套+妻子本人）；
  // 妻子及妻族人（妻子在范围内）把赘婿一并带入
  if (members) {
    const wifeMap = ruzhuiWifeMap(members)
    const wife = wifeMap.get(start) || 0
    if (wife) {
      for (const x of wufuSet(parentMap, childrenMap, wife, members)) out.add(x)
      out.add(wife)
    }
    for (const [husband, w] of wifeMap) {
      if (husband !== start && (w === start || out.has(w))) out.add(husband)
    }
  }
  out.delete(start)
  return out
}

// 九族内亲属集合（以本人为中心九代，不含本人）：
//   上至高祖、下至玄孙（世代 ±4），旁系为同出高祖的各支后代：
//   本人上行到共祖 a 代（a≤4），对方从共祖下行 b 代，世代差 |a-b|≤4（不限 a+b）。
//   比五服（a+b≤8）更宽，五服内必在九族内。父节点口径同五服。
export function jiuzuSet(parentMap, childrenMap, id, members = null) {
  const out = new Set()
  const start = Number(id) || 0
  if (!start) return out
  const chain = ancestorChain(parentMap, start)
  for (let a = 0; a <= 4 && a < chain.length; a++) {
    const anc = chain[a]
    let frontier = [anc]
    const seen = new Set([anc])
    for (let b = 0; b <= a + 4; b++) {
      if (Math.abs(a - b) <= 4) {
        for (const cur of frontier) if (cur !== start) out.add(cur)
      }
      if (b === a + 4) break
      const next = []
      for (const cur of frontier) {
        for (const c of childrenMap.get(cur) || []) {
          if (!seen.has(c)) { seen.add(c); next.push(c) }
        }
      }
      frontier = next
      if (!frontier.length) break
    }
  }
  // 赘婿随老婆：赘婿五服/九族随妻子一系（并入妻子整套+妻子本人）；
  // 妻子及妻族人（妻子在范围内）把赘婿一并带入
  if (members) {
    const wifeMap = ruzhuiWifeMap(members)
    const wife = wifeMap.get(start) || 0
    if (wife) {
      for (const x of jiuzuSet(parentMap, childrenMap, wife, members)) out.add(x)
      out.add(wife)
    }
    for (const [husband, w] of wifeMap) {
      if (husband !== start && (w === start || out.has(w))) out.add(husband)
    }
  }
  out.delete(start)
  return out
}

// 交集多个 id 集合（null 视为不过滤）；全 null 返回 null
export function intersectIdSets(sets) {
  let out = null
  for (const s of sets || []) {
    if (!s) continue
    if (!out) { out = new Set(s); continue }
    for (const id of [...out]) if (!s.has(id)) out.delete(id)
  }
  return out
}

// 选人下拉标签：同名多为同辈，世代区分效果差，改显示最近的关系名称——
// 优先级 父（生父/嗣父/养父）→子→兄弟姐妹→配偶→祖父→孙，取前两个拼
// 「姓名（父：某某 · 子：某某）」；缺父缺子时用兄弟/配偶补上，不空提示；
// 全无关系才回退世代。返回 [{id,label}]，筛选选人与两人关系共用。
export function memberOptionLabels(members) {
  const list = (members || []).filter(Boolean)
  const byId = new Map(list.map(m => [Number(m.id), m]))
  const firstChild = new Map() // 父id -> 首个子女成员
  const noteChild = (pid, child) => {
    pid = Number(pid) || 0
    if (pid && byId.has(pid) && !firstChild.has(pid)) firstChild.set(pid, child)
  }
  for (const m of list) { noteChild(m.father_id, m); noteChild(m.mother_id, m) }
  for (const m of list) {
    if (Array.isArray(m.adoptions)) for (const a of m.adoptions) noteChild(a && a.father_id, m)
    noteChild(m.adopt_father_id, m)
  }
  const fatherOf = (m) => {
    const f = byId.get(Number(m.father_id))
    if (f) return { title: '父', member: f }
    let kind = '', fid = Number(m.adopt_father_id) || 0
    if (Array.isArray(m.adoptions)) {
      const hit = m.adoptions.find(a => a && Number(a.father_id) > 0 && byId.has(Number(a.father_id)))
      if (hit) { kind = String(hit.kind || '嗣父').trim(); fid = Number(hit.father_id) }
    }
    const af = byId.get(fid)
    return af ? { title: kind || m.adopt_kind || '嗣父', member: af } : null
  }
  const siblingOf = (m) => {
    const pid = Number(m.father_id) || Number(m.mother_id) || 0
    if (!pid) return null
    const sib = list.find(x => Number(x.id) !== Number(m.id) &&
      (Number(x.father_id) === pid || Number(x.mother_id) === pid))
    if (!sib) return null
    const rm = rankNumber(m.rank), rs = rankNumber(sib.rank)
    const elder = rm && rs && rm !== rs ? rs < rm
      : list.indexOf(sib) < list.indexOf(m)
    const female = Number(sib.gender) === 2
    const title = female ? (elder ? '姐' : '妹') : (elder ? '兄' : '弟')
    return { title, member: sib }
  }
  return list.map(m => {
    const rels = []
    const father = fatherOf(m)
    if (father) rels.push(father)
    const child = firstChild.get(Number(m.id))
    if (child) rels.push({ title: '子', member: child })
    const sib = siblingOf(m)
    if (sib) rels.push(sib)
    const spouse = Array.isArray(m.spouses) && m.spouses.find(x => x && (x.name || x.surname))
    if (spouse) rels.push({ title: '配', name: spouse.name || ((spouse.surname || '') + (spouse.given_name || '')) })
    if (father && father.member) {
      const gf = byId.get(Number(father.member.father_id))
      if (gf) rels.push({ title: '祖父', member: gf })
    }
    if (child) {
      const gc = firstChild.get(Number(child.id))
      if (gc) rels.push({ title: '孙', member: gc })
    }
    const parts = rels.slice(0, 2).map(r => `${r.title}：${r.name || memberName(r.member)}`)
    const hint = parts.length ? parts.join(' · ') : `第${m.generation}世`
    return { id: Number(m.id), label: `${memberName(m)}（${hint}）` }
  })
}
