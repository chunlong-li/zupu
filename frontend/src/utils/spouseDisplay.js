// 谱书配偶名称统一口径：「配偶名稱」开关关 = 传统「王氏」，开 = 本人姓名「王秀兰」。
// 兼容三种数据形状：后端垂珠（name=王氏 + personal_name=王秀兰）、原始配偶记录
// （surname/given_name/name）、只有全名 name（surname 空，老导入/手填常见）——
// 最后一种旧代码关时也原样写全名，开关看起来无效，故关时须从全名推出姓。
function clean(v) { return String(v == null ? '' : v).trim() }

function surnameOf(sp, compoundSurnames) {
  const surname = clean(sp && sp.surname)
  if (surname) return surname
  const personal = clean(sp && sp.personal_name)
  const name = clean(sp && sp.name)
  const full = personal || name
  if (!full || full === '氏') return ''
  if (full.endsWith('氏')) return full.slice(0, -1)
  const given = clean(sp && sp.given_name)
  if (given && full.endsWith(given) && full.length > given.length) return full.slice(0, -given.length)
  const chars = Array.from(full)
  if (chars.length >= 3 && Array.isArray(compoundSurnames) && compoundSurnames.includes(chars.slice(0, 2).join(''))) {
    return chars.slice(0, 2).join('')
  }
  return chars[0] || ''
}

export function spousePersonalName(sp) {
  if (!sp) return ''
  const personal = clean(sp.personal_name)
  if (personal) return personal
  const name = clean(sp.name)
  const surname = clean(sp.surname)
  const given = clean(sp.given_name)
  const full = surname + given
  // given_name 为空（或只记「氏」）时本人名字未知：name=王氏 保持王氏，
  // 不能拿 surname 单字拼成「王」把氏丢掉。
  if (name.endsWith('氏') && given && given !== '氏' && full !== name) return full
  if (name) return name
  if (given && given !== '氏') return full
  return surname ? surname + '氏' : full
}

export function spouseDisplayName(sp, showPersonalName, compoundSurnames) {
  if (!sp) return ''
  if (showPersonalName) return spousePersonalName(sp) || '氏'
  const surname = surnameOf(sp, compoundSurnames)
  return surname ? surname + '氏' : '氏'
}
