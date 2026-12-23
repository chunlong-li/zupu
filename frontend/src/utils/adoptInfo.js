// 过继/收养统一口径（树图 / 世系图 / 书页多视图共用）
//
// kind 三类：嗣父（上一世代承嗣）/ 养父 / 嗣祖（孙辈过继给祖辈承嗣）。
// 兼祧 = 同一人有多位「嗣父」（仅 kind=嗣父；本谱看 father_name，谱外看 father_text）。
// 与后端 member_chuizhu.go 的 fosterNames / zuNames 口径一致：只看关系的显示姓名字段。
// 树图/世系图的左侧标注在「入继 / 收养」后加一个字「兼」（不超一列宽）；
// 行传/谱书正文由后端输出「（兼祧）」，此处不重复拼正文。
//
// 嗣祖（孙辈→祖辈，至少上两代）：不改本人世代、不改树挂载（仍跟生父），
// 只在图上标「嗣孙」，承嗣祖辈名下由后端补「嗣孙Y」。

function adoptKind(a) {
  const k = String((a && a.kind) || '').trim()
  return k || '嗣父'
}

export function isFosterRow(a) {
  if (!a) return false
  if (adoptKind(a) !== '嗣父') return false
  const name = String(a.father_name || '').trim() || String(a.father_text || '').trim()
  return !!name
}

// 嗣祖关系（本人是孙辈、被过继给祖辈承嗣）：谱内/谱外都要有名字才显示
export function zuRows(m) {
  const ads = Array.isArray(m && m.adoptions) ? m.adoptions : []
  return ads.filter(a => a && adoptKind(a) === '嗣祖' &&
    (String(a.father_name || '').trim() || String(a.father_text || '').trim()))
}

export function zuNames(m) {
  return zuRows(m)
    .map(a => String(a.father_name || '').trim() || String(a.father_text || '').trim())
    .filter(Boolean)
}

export function hasZu(m) {
  return zuRows(m).length > 0
}

export function fosterRows(m) {
  const ads = Array.isArray(m && m.adoptions) ? m.adoptions : []
  return ads.filter(isFosterRow)
}

export function isJiantiao(m) {
  return fosterRows(m).length >= 2
}

export function fosterNames(m) {
  return fosterRows(m)
    .map(a => String(a.father_name || '').trim() || String(a.father_text || '').trim())
    .filter(Boolean)
}

// 承嗣父侧标注：生父在谱内=入继、生父在谱外=收养；兼祧加「兼」。
// opts.trad 繁体；opts.short 世代分层图用单字「入/收」。
export function adoptInMark(m, bioInBook, opts = {}) {
  const short = !!opts.short
  const trad = !!opts.trad
  const base = short
    ? (bioInBook ? '入' : '收')
    : (bioInBook ? (trad ? '入繼' : '入继') : (trad ? '收養' : '收养'))
  return base + (isJiantiao(m) ? '兼' : '')
}

// 嗣孙标注（谱图/世系图/书页）：与「入继」同一条标注位，两字「嗣孙」不超宽，
// 一眼能看出是孙辈过继给祖辈承嗣（不是本人入继到嗣父）。
export function zuMark(m, opts = {}) {
  return opts.trad ? '嗣孫' : '嗣孙'
}

// 行传/牒记正文用（仅在前端自拼时用）
export function jianTiaoSuffix(m) {
  return isJiantiao(m) ? '（兼祧）' : ''
}
