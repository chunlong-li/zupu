// 复姓检测（前端）：清单由后端 /api/settings/family-surname 的 compound_surnames 下发，
// 与导入预览共用同一份，避免前后端两份表漂移。
import { ElMessageBox } from 'element-plus'

const chars = (s) => Array.from(String(s || '').trim())

// detectCompoundSplit：当前拆分「姓 1 字 + 名 2 字以上」时，
// 若「姓 + 名的首字」在复姓表内，返回这个两字复姓；否则返回 ''。
// 例：姓=欧，名=阳修 → '欧阳'；姓=李，名=某某 → ''（李陈某某这类四字非复姓不提示）。
export function detectCompoundSplit(surname, given, list) {
  const s = chars(surname)
  const g = chars(given)
  if (s.length !== 1 || g.length < 2) return ''
  const two = s[0] + g[0]
  return Array.isArray(list) && list.includes(two) ? two : ''
}

// confirmCompoundSurname：弹一次「是否按复姓处理」。
// 是 → 返回 true（调用方把姓改成两字复姓、名去掉首字）；否 → false（保持首字拆）。
export async function confirmCompoundSurname(compound) {
  try {
    await ElMessageBox.confirm(
      `检测到「${compound}」可能是复姓，是否按复姓处理？`,
      '复姓检测',
      {
        confirmButtonText: '是，按复姓',
        cancelButtonText: '否，按单姓',
        type: 'info',
        distinguishCancelAndClose: true,
        closeOnClickModal: false
      }
    )
    return true
  } catch (e) {
    return false
  }
}

// 姓名前两字是否复姓（只读判定，供展示/导入兜底）
export function isCompoundPrefix(name, list) {
  const rs = chars(name)
  if (rs.length < 3) return ''
  const two = rs[0] + rs[1]
  return Array.isArray(list) && list.includes(two) ? two : ''
}
