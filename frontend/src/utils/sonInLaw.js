/**
 * 女儿配偶的婚配类型（spouses.son_in_law_type；后端同口径 handler/son_in_law.go）
 * 按属主提供的「赘婿称呼表」扩展：
 *
 *   ''       = 未标（老数据一律为空 → 显示时按「普通出嫁」兜底，不显示正配/继配/侧室）
 *   '女婿'   = 普通出嫁（老值兼容；行传关系字写「適」）
 *   '入赘'   = 外姓男子进来、改女方姓（行传关系字「入赘」）
 *   '招赘'   = 外姓男子进来、不改姓（行传关系字「招赘」）
 *   '嫖赘'   = 夫死妻再招夫上门（保留图上用字；别名 续赘/嬎赘 归一到「嫖赘」）
 *   '由聘子' = 已嫁女丧夫/离异，携前婚子女再嫁，子女改姓男方姓（行传关系字「由聘子」）
 *
 * 只对「本人是女性成员（女儿）」的配偶有意义；男性（儿子）的配偶是正常娶妻，
 * 录入弹窗不显示该选项（仍显示 正配/继配/侧室），后端也会按所属成员性别兜底清空；
 * 女儿（gender=2）的配偶 type 固定为「正配」，界面不显示名分，只显示上述婚配标签。
 *
 * 与「成员 + members.clan_type=入赘/招赘/出赘」那套并存、互不覆盖：
 *   · 那套 = 把女婿/出赘男当成谱内成员建，并在宗法里标（见 utils/ruzhui.js）；
 *   · 这套 = 女儿加配偶仍走 spouses 流程，只给配偶标一下婚配类型。
 * 两者都只影响显示（标签/谱书用字），不参与挂树、不改库里的父母字段。
 */
import { spouseMaritalMark } from './spouseStatus.js'

export const SON_IN_LAW_RUZHUI = '入赘'
export const SON_IN_LAW_NVXU = '女婿' // 普通出嫁（老值兼容）
export const SON_IN_LAW_ZHAOZHUI = '招赘'
export const SON_IN_LAW_PIAOZHUI = '嫖赘'
export const SON_IN_LAW_YOUPINZI = '由聘子'

/** 录入弹窗的可选项（另有「未标」= 空串，不显示标签） */
export const SON_IN_LAW_OPTIONS = [
  { label: '普通出嫁', value: SON_IN_LAW_NVXU },
  { label: '入赘', value: SON_IN_LAW_RUZHUI },
  { label: '招赘', value: SON_IN_LAW_ZHAOZHUI },
  { label: '嫖赘', value: SON_IN_LAW_PIAOZHUI },
  { label: '由聘子', value: SON_IN_LAW_YOUPINZI }
]

/** 归一：认 女婿/入赘/招赘/嫖赘/由聘子（含繁体、别名）；其余（含空、未知值、出赘）→ '' */
export function normalizeSonInLawType(v) {
  const s = String(v == null ? '' : v).trim()
  if (!s) return ''
  if (s === '女婿' || s === '女壻' || s === '非入赘' || s === '非入贅' || s === '归婿' || s === '歸婿' ||
      s === '普通出嫁' || s === '出嫁' || s === '适' || s === '適' || s === '嫁') return SON_IN_LAW_NVXU
  if (s === '招赘' || s === '招贅' || s === '招婿' || s === '招壻') return SON_IN_LAW_ZHAOZHUI
  if (s === '嫖赘' || s === '嫖贅' || s === '续赘' || s === '續贅' || s === '嬎赘' || s === '嬎贅') return SON_IN_LAW_PIAOZHUI
  if (s === '由聘子' || s === '由聘') return SON_IN_LAW_YOUPINZI
  if (/由聘/.test(s)) return SON_IN_LAW_YOUPINZI
  if (/[嫖嬎]/.test(s) || /续赘|續贅/.test(s)) return SON_IN_LAW_PIAOZHUI
  if (/招赘|招贅/.test(s)) return SON_IN_LAW_ZHAOZHUI
  if (/出赘|出贅/.test(s)) return '' // 出赘是男成员 clan_type，不是女儿配偶类型
  if (/[赘贅贄]/.test(s)) return SON_IN_LAW_RUZHUI
  if (/[婿壻]/.test(s)) return SON_IN_LAW_NVXU
  return ''
}

/** 各婚配类型的详细说明（成员详情 / 配偶资料页显示用） */
export function sonInLawDescription(v) {
  const raw = v && typeof v === 'object' ? v.son_in_law_type : v
  switch (normalizeSonInLawType(raw)) {
    case SON_IN_LAW_RUZHUI: return '入赘（外姓男子进来，改女方姓）'
    case SON_IN_LAW_ZHAOZHUI: return '招赘（外姓男子进来，不改姓）'
    case SON_IN_LAW_PIAOZHUI: return '嫖赘（夫死妻再招夫上门）'
    case SON_IN_LAW_YOUPINZI: return '由聘子（携前婚子女再嫁，子女改姓男方姓）'
    default: return '女婿（普通出嫁，行传写「適」）'
  }
}

/**
 * 配偶对象的标记文案：'入赘' / '女婿' / ''。
 * 也接受直接传字符串（老调用/单测方便）；空或未知 → ''（不显示）。
 */
export function sonInLawLabel(s) {
  const raw = s && typeof s === 'object' ? s.son_in_law_type : s
  return normalizeSonInLawType(raw)
}

/** 括号后缀：'（入赘）' / '（女婿）' / '' */
export function sonInLawSuffix(s) {
  const t = sonInLawLabel(s)
  return t ? '（' + t + '）' : ''
}

/** 婚姻状态括注：'（卒）' / '（离）' / … / ''（只看婚姻状态，不含入赘/女婿） */
export function spouseMaritalSuffix(s, mark) {
  const m = mark !== undefined ? String(mark == null ? '' : mark) : spouseMaritalMark(s)
  return m ? '（' + m + '）' : ''
}

/**
 * 括注合并：女儿配偶标记在前、婚姻状态括注在后 →「（入赘·卒）」。
 * 未标时只返回婚姻状态括注；都没有 → ''。
 * @param {object} s   配偶对象
 * @param {string} [mark] 婚姻状态括注；不传则按 spouseMaritalMark(s) 计算
 */
export function spouseTagSuffix(s, mark) {
  const tags = []
  const t = sonInLawLabel(s)
  if (t) tags.push(t)
  const m = mark !== undefined ? String(mark == null ? '' : mark) : spouseMaritalMark(s)
  if (m) tags.push(m)
  return tags.length ? '（' + tags.join('·') + '）' : ''
}

/**
 * 女儿（女性成员）配偶的显示名分：
 *   有 son_in_law_type 就用它（入赘 / 女婿）；未标（老数据空串）→ 默认「女婿」。
 * 女儿配偶一律不显示「正配 / 继配 / 侧室」。
 */
export const DAUGHTER_SPOUSE_DEFAULT = SON_IN_LAW_NVXU // 未标 → 女婿
export function daughterSpouseLabel(s) {
  return sonInLawLabel(s) || DAUGHTER_SPOUSE_DEFAULT
}

/**
 * 配偶显示名分（按所属成员性别）：
 *   - 女性成员（女儿，ownerGender=2）→ 入赘 / 女婿（未标=女婿），隐藏正配/继配/侧室；
 *   - 男性成员（儿子）/未知 → 原 s.type（空则 fallbackType）。
 */
export function spouseDisplayType(s, ownerGender, fallbackType = '') {
  if (Number(ownerGender) === 2) return daughterSpouseLabel(s)
  return (s && s.type ? s.type : fallbackType)
}

/**
 * 配偶「名分 + 括注」文案（按所属成员性别）：
 *   - 女儿配偶：入赘/女婿 + 婚姻状态括注（入赘（卒） / 女婿），不再出现正配/继配/侧室；
 *   - 男性配偶：原类型 + 括注（正配（入赘·卒） / 继配（卒）），与改前一致。
 */
export function spouseTypeText(s, fallbackType = '配', ownerGender = 0) {
  if (Number(ownerGender) === 2) {
    return daughterSpouseLabel(s) + spouseMaritalSuffix(s)
  }
  return (s && s.type ? s.type : fallbackType) + spouseTagSuffix(s)
}
