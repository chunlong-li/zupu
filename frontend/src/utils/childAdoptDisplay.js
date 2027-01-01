// 详情页子女栏 / 亲属「子女」模块显示通则（问题4+5）：
//   - 岳父子女块的上门女婿标「女婿（入赘）」，不是嗣子；格式对齐
//     长幼标签（child-rank，同位置），不计长幼、排尾（后端排序）；
//   - 养/义/嗣（及继/出继）子女都进子女栏与亲属子女模块并标注
//     类型，生父母名字一并显示（如张姑嗣女小女：嗣女 + 生父/生母名）。
// 后端 child_adopt_kind 是与列表主人的关系（嗣父/嗣母/养父/义父/
// 继父/出继/入赘），这里只做显示文案，不改数据口径。

export function isRuzhuiChild(ch) {
  return !!ch && ch.child_adopt_kind === '入赘'
}

/** 子女类型标签：女婿（入赘）/嗣子/嗣女/义子/义女/继子/继女/出继，亲生为空 */
export function childAdoptLabel(ch) {
  const kind = String((ch && ch.child_adopt_kind) || '').trim()
  if (!kind) return ''
  if (kind === '入赘') return '女婿（入赘）'
  if (kind === '出赘') return '出赘'
  if (kind === '出继') return '出继'
  const suffix = Number(ch && ch.gender) === 2 ? '女' : '子'
  if (kind.startsWith('养') || kind.startsWith('义')) return '义' + suffix
  if (kind.startsWith('继')) return '继' + suffix
  return '嗣' + suffix // 嗣父/嗣母及其它过继写法
}

// 子女长幼：同性别内按当前列表顺序计数，入赘女婿不计长幼。
const CN_NUM = ['长', '次', '三', '四', '五', '六', '七', '八', '九', '十', '十一', '十二', '十三', '十四', '十五', '十六', '十七', '十八', '十九', '二十']
export function childSeniorityMap(children) {
  const count = { 1: 0, 2: 0, 0: 0 }
  const map = {}
  for (const ch of children || []) {
    if (isRuzhuiChild(ch)) continue
    const g = ch.gender === 1 ? 1 : ch.gender === 2 ? 2 : 0
    count[g]++
    const n = CN_NUM[count[g] - 1] || String(count[g])
    map[ch.id] = g === 1 ? `${n}子` : g === 2 ? `${n}女` : `行${n}`
  }
  return map
}

/**
 * 子女栏要补显示的生父母（仅养/义/嗣/继/出继子女；亲生与入赘女婿不补）。
 * selfId=页面主人（本人即生父/生母不重复），shownMother=已显示的母亲
 * （生母/嗣母/养母）同人不再重复，nameOf(id) 查成员名。
 * 返回 [{label:'生父'|'生母', name, memberId, spouseId}]
 */
export function childBirthParents(ch, { selfId = 0, selfName = '', nameOf = () => '', shownMother = null } = {}) {
  const kind = String((ch && ch.child_adopt_kind) || '').trim()
  if (!kind || kind === '入赘') return []
  const out = []
  const self = Number(selfId) || 0
  const fatherId = Number(ch.father_id) || 0
  if (fatherId && fatherId !== self) {
    const name = nameOf(fatherId)
    if (name) out.push({ label: '生父', name, memberId: fatherId, spouseId: 0 })
  } else if (!fatherId && String(ch.birth_father_text || '').trim()) {
    out.push({ label: '生父', name: String(ch.birth_father_text).trim(), memberId: 0, spouseId: 0 })
  }
  const motherId = Number(ch.mother_id) || 0
  const motherSpouseId = Number(ch.mother_spouse_id) || 0
  const shownSameMother = shownMother && (
    (motherId && Number(shownMother.memberId) === motherId) ||
    (motherSpouseId && Number(shownMother.spouseId) === motherSpouseId))
  if (!shownSameMother) {
    if (motherId && motherId !== self) {
      const name = nameOf(motherId)
      if (name) out.push({ label: '生母', name, memberId: motherId, spouseId: 0 })
    } else if (!motherId && motherSpouseId && String(ch.mother_spouse_name || '').trim()) {
      const name = String(ch.mother_spouse_name).trim()
      // 生母配偶记录关联本人时名字即本人，不重复显示
      if (!selfName || name !== selfName) {
        out.push({ label: '生母', name, memberId: 0, spouseId: motherSpouseId })
      }
    }
  }
  return out
}

/**
 * 亲属「子女」条目的生父母（后端 birth_father / birth_mother 字段），
 * 本人即生父/生母时过滤掉那一位。
 */
export function relationBirthParents(r, selfId = 0) {
  if (!r) return []
  const self = Number(selfId) || 0
  const out = []
  if (r.birth_father_name && Number(r.birth_father_id || 0) !== self) {
    out.push({ label: '生父', name: r.birth_father_name, memberId: Number(r.birth_father_id) || 0, spouseId: 0 })
  }
  if (r.birth_mother_name && Number(r.birth_mother_id || 0) !== self) {
    out.push({
      label: '生母', name: r.birth_mother_name,
      memberId: Number(r.birth_mother_id) || 0,
      spouseId: Number(r.birth_mother_spouse_id) || 0
    })
  }
  return out
}
