// 过继/收养统一口径（树图 / 世系图 / 书页多视图共用）
//
// 兼祧 = 同一人有多位「嗣父」（kind 不是「养父」；本谱看 father_name，谱外看 father_text）。
// 与后端 member_chuizhu.go 的 fosterNames 口径一致：只看父子关系的显示姓名字段。
// 树图/世系图的左侧标注在「入继 / 收养」后加一个字「兼」（不超一列宽）；
// 行传/谱书正文由后端输出「（兼祧）」，此处不重复拼正文。

export function isFosterRow(a) {
  if (!a) return false
  if (String(a.kind || '').trim() === '养父') return false
  const name = String(a.father_name || '').trim() || String(a.father_text || '').trim()
  return !!name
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

// 行传/牒记正文用（仅在前端自拼时用）
export function jianTiaoSuffix(m) {
  return isJiantiao(m) ? '（兼祧）' : ''
}
