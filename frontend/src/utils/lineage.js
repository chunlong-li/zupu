// 世系挂载用的上辈：有生父取生父；没有生父（如女性成员「生女儿」直接加子女：
// mother_id=母亲成员 id、father_id=0）时取生母。
// 注意：只用于挂树/根判断/兄弟分组，不改写成员原有 father_id / mother_id 字段，
// 也不影响「出继/入继」对生父是否存在（谱内/谱外）的判断。
export function lineageParentId(m) {
  if (!m) return 0
  const f = Number(m.father_id) || 0
  if (f) return f
  return Number(m.mother_id) || 0
}

// 是否由生母单独挂树（无生父、有生母成员记录）
export function hasMotherAsLineageParent(m) {
  return !!m && !(Number(m.father_id) || 0) && (Number(m.mother_id) || 0) > 0
}
