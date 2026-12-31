// 可视化视图搜索候选（宝塔/垂吊/垂丝/世代分层共用，纯函数可单测）
//
// 背景：同名成员多，旧搜索「输入姓名点定位取第一个匹配」必错位。
// 改为候选下拉消歧：每条候选带直系关系标签，点选才定位。
//   姓名 · 父亲名（无父依次生母/嗣父/养父/嗣祖/岳父，无则始祖/未记）· 第N世字辈 · 房支
//
// 口径：
//   · 候选池 = 调用方传的 members（各视图的 visibleMembers / members，已含房支等筛选，
//     保证点选的人一定在当前图上有节点）；
//   · 直系关系/房支名的查找表 = allMembers（全量，未传则用候选池）+ branches，
//     这样父亲被房支筛掉时标签仍能写出父亲名；
//   · 匹配字段与旧搜索一致：姓名 / 字 / 号；排序 姓名全等 > 姓名前缀 > 姓名包含 >
//     字号全等 > 字号包含，同档按世代、姓名、id 稳定排（同名消歧时顺序可预期）。

export function memberDisplayName(m) {
  if (!m) return ''
  return String(m.name || ((m.surname || '') + (m.given_name || '')) || '').trim()
}

function buildIndex(list) {
  const byId = new Map()
  for (const m of list || []) {
    if (m && Number(m.id) > 0 && !byId.has(Number(m.id))) byId.set(Number(m.id), m)
  }
  return byId
}

function nameIn(byId, id) {
  const m = byId.get(Number(id) || 0)
  return m ? memberDisplayName(m) : ''
}

// 入赘者岳父：显示层装饰过的副本带 _ruzhui_father_id 直接用；
// 原始成员没有该字段，则按 utils/ruzhui 同口径推断：子女的生母（本谱女性，
// 子女最多者）为妻，妻的父亲即岳父。只在无父/无母/无嗣父时才走到这里。
function ruzhuiFatherInLawName(m, byId, all) {
  const decorated = nameIn(byId, m._ruzhui_father_id)
  if (decorated) return decorated
  if (!/[赘贅贄]/.test(String(m.clan_type || ''))) return ''
  const counts = new Map()
  for (const c of all || []) {
    if (!c || Number(c.father_id) !== Number(m.id)) continue
    const mid = Number(c.mother_id) || 0
    const wife = byId.get(mid)
    if (!wife || Number(wife.gender) !== 2) continue
    counts.set(mid, (counts.get(mid) || 0) + 1)
  }
  if (!counts.size) return ''
  const wifeId = [...counts.entries()].sort((a, b) => b[1] - a[1] || a[0] - b[0])[0][0]
  const wife = byId.get(wifeId)
  return wife ? nameIn(byId, wife.father_id) : ''
}

// 直系关系标签：父亲 X / 生母 X / 嗣父 X（兼祧多位并列）/ 养父 X / 嗣祖 X /
// 岳父 X / 始祖 / 未记父母。byId/all 为查找表（全量成员）。
export function directRelationLabel(m, byId, all) {
  if (!m) return '未记父母'
  const idx = byId instanceof Map ? byId : buildIndex(all)
  // 1) 生父（谱内成员优先；谱外生父只记了名字也算父亲名，比退到生母更能消歧）
  const father = nameIn(idx, m.father_id)
  if (father) return '父亲 ' + father
  const birthFatherText = String(m.birth_father_text || '').trim()
  if (birthFatherText) return '生父 ' + birthFatherText + '（谱外）'
  // 2) 无父：生母（谱内成员，或配偶表里的生母名）
  const mother = nameIn(idx, m.mother_id) || String(m.mother_spouse_name || '').trim()
  if (mother) return '生母 ' + mother
  // 3) 过继关系：嗣父（兼祧多位全列）> 养父 > 嗣祖；名字取 father_name/father_text 或按 id 查
  const ads = Array.isArray(m.adoptions) ? m.adoptions : []
  for (const kind of ['嗣父', '养父', '嗣祖']) {
    const names = []
    for (const a of ads) {
      if (!a || String(a.kind || '嗣父').trim() !== kind) continue
      const nm = String(a.father_name || '').trim() ||
        String(a.father_text || '').trim() || nameIn(idx, a.father_id)
      if (nm && !names.includes(nm)) names.push(nm)
    }
    if (names.length) return kind + ' ' + names.join('、')
  }
  // 老字段兜底：foster_father_id（无 adoptions 明细时）
  const foster = nameIn(idx, m.foster_father_id)
  if (foster) return '嗣父 ' + foster
  // 4) 入赘挂岳父
  const fatherInLaw = ruzhuiFatherInLawName(m, idx, all)
  if (fatherInLaw) return '岳父 ' + fatherInLaw
  // 5) 无任何直系：第一世视为始祖，其余未记
  const gen = Number(m.generation)
  if (Number.isFinite(gen) && gen <= 1 && String(m.record_type || '').trim() !== '外纪') return '始祖'
  return '未记父母'
}

export function generationLabel(m) {
  if (!m) return '世代未记'
  const gen = Number(m.generation)
  const word = String(m.generation_word || '').trim()
  const wordPart = word ? word + '字辈' : ''
  if (!Number.isFinite(gen)) return wordPart || '世代未记'
  if (String(m.record_type || '').trim() === '外纪') {
    // 外纪世代从 0 起编（外纪 1 世 = 0），与成员管理 genLabel 兜底口径一致
    return '外纪第' + (Math.trunc(gen) + 1) + '世' + wordPart
  }
  if (gen < 1) return wordPart || '世代未记'
  return '第' + Math.trunc(gen) + '世' + wordPart
}

export function branchLabel(m, branchById) {
  if (!m) return '未分房'
  const bid = Number(m.branch_id) || 0
  if (bid && branchById instanceof Map && branchById.has(bid)) return branchById.get(bid)
  const text = String(m.branch || '').trim()
  if (text) return text
  return bid ? '房支#' + bid : '未分房'
}

function matchScore(m, kw) {
  const name = memberDisplayName(m)
  if (name === kw) return 0
  if (name.startsWith(kw)) return 1
  if (name.includes(kw)) return 2
  const zi = String(m.zi || '').trim()
  const hao = String(m.hao || '').trim()
  if (zi === kw || hao === kw) return 3
  if (zi.includes(kw) || hao.includes(kw)) return 4
  return -1
}

// 候选生成：members=候选池，opts.allMembers=直系查找全量，opts.branches=房支表，
// opts.limit=最多返回条数（默认 50；定位按钮判「唯一/多候选」时传 Infinity 拿全量计数）。
// 返回 [{ id, member, value(姓名，填回输入框), name, relation, generation, branch, label, score }]
export function searchMemberCandidates(members, keyword, opts = {}) {
  const kw = String(keyword || '').trim()
  if (!kw) return []
  const pool = Array.isArray(members) ? members : []
  const all = Array.isArray(opts.allMembers) && opts.allMembers.length ? opts.allMembers : pool
  const byId = buildIndex(all)
  const branchById = new Map()
  for (const b of opts.branches || []) {
    if (b && Number(b.id) > 0) branchById.set(Number(b.id), String(b.name || '').trim())
  }
  const limit = opts.limit == null ? 50 : opts.limit
  const seen = new Set()
  const out = []
  for (const m of pool) {
    if (!m || Number(m.id) <= 0 || seen.has(Number(m.id))) continue
    const score = matchScore(m, kw)
    if (score < 0) continue
    seen.add(Number(m.id))
    const name = memberDisplayName(m)
    const zi = String(m.zi || '').trim()
    const relation = directRelationLabel(m, byId, all)
    const generation = generationLabel(m)
    const branch = branchLabel(m, branchById)
    out.push({
      id: Number(m.id),
      member: m,
      value: name,
      name,
      relation,
      generation,
      branch,
      // 字号也带上：按字/号搜到时能看出为什么命中，同名时多一重消歧
      label: [name + (zi ? '（字' + zi + '）' : ''), relation, generation, branch].join(' · '),
      score
    })
  }
  out.sort((a, b) =>
    a.score - b.score ||
    (Number(a.member.generation) || 9999) - (Number(b.member.generation) || 9999) ||
    a.name.localeCompare(b.name, 'zh') ||
    a.id - b.id)
  return limit === Infinity ? out : out.slice(0, Math.max(0, limit))
}
