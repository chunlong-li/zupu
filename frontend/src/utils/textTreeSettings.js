/**
 * 纯文字连线（/texttree）的显示开关（工具栏「⚙ 设置」弹窗用）。
 *
 * 只存本机 localStorage（沿用旧「已逝加框」的口径），不进后台 settings、不影响其它世系图；
 * 导出的 PNG / SVG / 打印 PDF / 无限画布 PDF 都直接克隆当前 SVG，所以自动跟随开关。
 *
 * 五个开关与默认值：
 *   deadBadge      texttree_dead_badge       默认开  已逝姓名右上角「卒」角标
 *   deadFrame      texttree_dead_frame       默认关  已逝姓名加回框（性别描边；是否带淡底由 deadFrameFill 决定）
 *   deadFrameFill  texttree_dead_frame_fill  默认开  已逝加框的框内底色（关=纯框线，开=淡底+描边）；
 *                                             UI 上是「已逝加框」的子选项（缩进，加框关时禁用置灰但保留本键值）
 *   showGeneration texttree_show_generation  默认开  图右侧「N世」世代标签
 *   showWord       texttree_show_word        默认开  图右侧该世代字辈单字
 *
 * 存储口径：'1' = 开、'0' = 关；未写/非法值按各自默认值。
 * 旧键 texttree_dead_frame 沿用原值（'1' = 已逝加框开），不迁移、不改名。
 * 新键 texttree_dead_frame_fill 未写过时按默认开（= 之前「已逝加框」的淡底外观），老用户升级后不变。
 */
export const TEXT_TREE_TOGGLE_KEYS = Object.freeze({
  deadBadge: 'texttree_dead_badge',
  deadFrame: 'texttree_dead_frame',
  deadFrameFill: 'texttree_dead_frame_fill',
  showGeneration: 'texttree_show_generation',
  showWord: 'texttree_show_word'
})

export const TEXT_TREE_TOGGLE_DEFAULTS = Object.freeze({
  deadBadge: true,
  deadFrame: false,
  deadFrameFill: true,
  showGeneration: true,
  showWord: true
})

function resolveStorage(storage) {
  if (storage) return storage
  try { return (typeof localStorage !== 'undefined') ? localStorage : null } catch (e) { return null }
}

/** 读一个本页开关：'1' → true，'0' → false，未写/非法/读不到 → 默认值 */
export function readTextTreeToggle(key, defaultOn, storage) {
  try {
    const st = resolveStorage(storage)
    if (!st) return !!defaultOn
    const raw = st.getItem(key)
    if (raw === '1') return true
    if (raw === '0') return false
    return !!defaultOn
  } catch (e) { return !!defaultOn }
}

/** 写一个本页开关（'1' / '0'）；localStorage 被禁/配额满时静默忽略（不阻断界面） */
export function writeTextTreeToggle(key, on, storage) {
  try {
    const st = resolveStorage(storage)
    if (st) st.setItem(key, on ? '1' : '0')
  } catch (e) { /* ignore */ }
}
