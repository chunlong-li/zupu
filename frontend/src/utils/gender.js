// 性别约定（全项目统一）：后端 members.gender —— 1 = 男，2 = 女。
// 其它值（0 = 旧「传代树」把女写成 0 的历史脏数据）一律按「未填」处理，
// 不要再写 `gender === 1 ? '男' : '女'`——那样 0 会被当成女，和后端统计（1/2 分开数）对不上。
export function genderText(g) {
  const n = Number(g)
  if (n === 1) return '男'
  if (n === 2) return '女'
  return '—'
}

export function isMale(g) { return Number(g) === 1 }
export function isFemale(g) { return Number(g) === 2 }
