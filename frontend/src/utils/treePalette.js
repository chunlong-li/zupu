/**
 * 世系图节点配色（公共常量）—— 宝塔式（`views/TreeView.vue`）、纯文字连线（`views/TextTreeView.vue`）、
 * 苏式垂吊图（`views/SuTreeView.vue`）、苏式垂丝图（`views/SuSiTreeView.vue`）共用。
 * （世代分层图自带「女」标记，不使用本配色。）
 *
 * 设计原则：**底色按性别区分（已逝取同色系压暗版），已逝再用「卒」角标叠加**，两个维度正交，
 * 所以 男·活 / 男·逝 / 女·活 / 女·逝 四种组合都能一眼区分（已逝女生仍保留女儿色）。
 * 例外：**纯文字连线（/texttree）默认不给姓名加底色/描边，只改文字颜色**（`nameColors`）：
 *   儿子沿用 `NAME_INK`（在世深 / 已逝灰），女儿取当前女儿主色推导的深色文字色
 *   （`deriveTextColor`：亮度 −52、饱和度 ×0.8；已逝 `deriveDeadTextColor`：亮度 −62、饱和度 ×0.3），
 *   换 `tree_female_color` 后文字色与已逝色一起跟着变；图例用 `TreeColorLegend variant="text"`。
 *   该页工具栏「⚙ 设置」弹窗另有五个本页开关（localStorage 记忆、只影响该页，见 `utils/textTreeSettings`）：
 *   显示「卒」角标（默认开）、已逝加框（默认关）、已逝加框底色（默认开）、世代标签（默认开）、字辈标签（默认开）。
 *   打开「已逝加框」后已逝姓名加回框（性别描边，`nodeColors` 的描边随当前配色），在世不加；
 *   框内淡底（`nodeColors` 的已逝淡底）由「已逝加框底色」控制：关=纯框线，开=淡底+描边。
 *
 * 颜色可选（2026-12-28）：
 *   - 儿子/女儿各有一组**主色**预设（`TREE_COLOR_PRESETS`），设置存在 `settings` 表
 *     （键：`tree_male_color` / `tree_female_color`，见「系统设置 → 家族设置 → 世系图颜色」）。
 *   - **已逝色 = 当前主色自动压暗**（`deriveDeadColor`：HSL 亮度 −7、饱和度 ×0.75），
 *     **描边/首字 = 当前主色自动深一档**（`deriveStrokeColor`：HSL 亮度 −27、饱和度 ×0.65），
 *     不写死「主色 + 已逝色」两套值；换主色后已逝色/描边自动跟着变，图例读同一份响应式色值。
 *   - 只有改前默认的两套主色（男 宣纸 #e8d5b8 / 女 粉 #f6dce2）在 `LEGACY_DEFAULT_SHADES` 里保留
 *     改前手调的已逝/描边值，保证老库默认外观逐值不变（详见该常量注释）。
 *   - 预设之外可在设置页点「自定义…」用取色板任选颜色（仍是 #rrggbb）；值/推导路径与预设完全一致。
 *     纯文字连线的女儿文字色另做白底对比度钳制（`TEXT_MIN_CONTRAST`，详见 `deriveTextColor` 注释），
 *     自定义色过浅/过深时仍保证可读且「已逝比在世更暗」；默认两色与全部预设推导结果逐值不变。
 *   - 配偶框不按性别染色（保持浅米色 `spouse`），由其名分/状态括注（如「（卒）」）表达关系与生死；
 *     女儿配偶框的「入赘/女婿」标记照旧挂在配偶类型行，不与节点配色冲突。
 *
 * 色值集中在 `SEX_NODE_COLORS`（reactive），其它视图直接 import 即同一口径。
 */
import { reactive } from 'vue'

/** 默认主色（改前色值）：男 宣纸 / 女 粉 */
export const TREE_COLOR_DEFAULTS = {
  male: '#e8d5b8',
  female: '#f6dce2'
}

/**
 * 可选主色预设（下拉/色块；`fill` 为在世底色）。
 * 同一色系给儿子/女儿略作深浅区分（避免两边都选同一色系时看不出性别）。
 * 已逝色与描边不在这里写死，全部由 `colorTone()` 推导。
 */
export const TREE_COLOR_PRESETS = {
  male: [
    { key: 'classic', label: '宣纸', fill: '#e8d5b8' },
    { key: 'cyan', label: '青', fill: '#d4e7e4' },
    { key: 'blue', label: '蓝', fill: '#d4e0f2' },
    { key: 'purple', label: '紫', fill: '#e0d8ef' },
    { key: 'green', label: '绿', fill: '#d8e7d0' }
  ],
  female: [
    { key: 'pink', label: '粉', fill: '#f6dce2' },
    { key: 'cyan', label: '青', fill: '#dcede9' },
    { key: 'blue', label: '蓝', fill: '#dde7fa' },
    { key: 'purple', label: '紫', fill: '#e9e0f5' },
    { key: 'green', label: '绿', fill: '#e0eed8' }
  ]
}

/**
 * 改前默认主色的「已逝 / 描边」手调值（仅这两个主色向后兼容用）。
 * 要求「老库默认与改前逐项一致」，而改前这两套明暗关系并不是同一条公式算出来的，
 * 所以只有默认主色沿用原值；**其它任何主色一律走 deriveDeadColor / deriveStrokeColor 推导**，
 * 用户换色后已逝/描边自动跟着主色变（不存在写死的两套可选配色）。
 */
const LEGACY_DEFAULT_SHADES = {
  '#e8d5b8': { deadFill: '#d9cbb6', stroke: '#8c5a3c' },
  '#f6dce2': { deadFill: '#e2cbd2', stroke: '#c18490' }
}

/** 规范化 #rrggbb（小写）；非法返回空串（旧库/无效值由调用方回落默认主色） */
export function normalizeHexColor(v) {
  const s = String(v == null ? '' : v).trim().toLowerCase()
  return /^#[0-9a-f]{6}$/.test(s) ? s : ''
}

function hexToRgb(hex) {
  const h = normalizeHexColor(hex)
  if (!h) return null
  return [parseInt(h.slice(1, 3), 16), parseInt(h.slice(3, 5), 16), parseInt(h.slice(5, 7), 16)]
}

/** rgb(0..255) → [h(0..360), s(0..100), l(0..100)] */
function rgbToHsl(r, g, b) {
  const rr = r / 255, gg = g / 255, bb = b / 255
  const mx = Math.max(rr, gg, bb), mn = Math.min(rr, gg, bb)
  let h = 0, s = 0
  const l = (mx + mn) / 2
  if (mx !== mn) {
    const d = mx - mn
    s = l > 0.5 ? d / (2 - mx - mn) : d / (mx + mn)
    if (mx === rr) h = (gg - bb) / d + (gg < bb ? 6 : 0)
    else if (mx === gg) h = (bb - rr) / d + 2
    else h = (rr - gg) / d + 4
    h *= 60
  }
  return [h, s * 100, l * 100]
}

function hslToHex(h, s, l) {
  const ss = Math.max(0, Math.min(100, s)) / 100
  const ll = Math.max(0, Math.min(100, l)) / 100
  const hh = ((h % 360) + 360) % 360
  const c = (1 - Math.abs(2 * ll - 1)) * ss
  const x = c * (1 - Math.abs((hh / 60) % 2 - 1))
  const m = ll - c / 2
  let r = 0, g = 0, b = 0
  if (hh < 60) [r, g, b] = [c, x, 0]
  else if (hh < 120) [r, g, b] = [x, c, 0]
  else if (hh < 180) [r, g, b] = [0, c, x]
  else if (hh < 240) [r, g, b] = [0, x, c]
  else if (hh < 300) [r, g, b] = [x, 0, c]
  else [r, g, b] = [c, 0, x]
  return '#' + [r, g, b].map(v => Math.round((v + m) * 255).toString(16).padStart(2, '0')).join('')
}

/**
 * 同色系「暗一档」：在 HSL 里色相不变，亮度按绝对量 `lightness` 下调（负数），
 * 饱和度乘 `saturation`（<1 压低），再转回 #rrggbb。所有可选色都用它推导，不写死成品色值。
 * 例：女·蓝 #dde7fa（H219 S74 L92）→ 已逝 #c5d3ee（L−7、S×0.75）；描边 #7c99d1（L−27、S×0.65）。
 */
export function darkenTone(hex, { lightness = -7, saturation = 0.75 } = {}) {
  const rgb = hexToRgb(hex)
  if (!rgb) return normalizeHexColor(hex)
  const [h, s, l] = rgbToHsl(rgb[0], rgb[1], rgb[2])
  return hslToHex(h, s * saturation, l + lightness)
}

/** 已逝底色 = 主色压暗（亮度 −7、饱和度 ×0.75） */
export function deriveDeadColor(hex) {
  return darkenTone(hex, { lightness: -7, saturation: 0.75 })
}

/** 描边 / 首字墨色 = 主色深一档（亮度 −27、饱和度 ×0.65） */
export function deriveStrokeColor(hex) {
  return darkenTone(hex, { lightness: -27, saturation: 0.65 })
}

/**
 * 纯文字连线的文字色必须「白底可读」：正文对比度按 WCAG 至少 4.5:1。
 * 自定义主色可以是任意 #rrggbb：
 *   - 很浅（如 #ffffff）或高饱和（如 #ffff00）时，单纯「亮度 −52」推出来的颜色在白底上对比不足；
 *   - 很深（如 #000000）时，公式会把在世/已逝都推到纯黑，两种状态撞色。
 * 所以推导时先按原公式算，再做两步钳制（预设色系与默认两色都不受影响，逐值不变）：
 *   1) 亮度下限 minLightness（在世 10 / 已逝 4）→ 保证已逝始终比在世更暗、不会一起掉到 #000000；
 *   2) 对比度循环：保持色相/饱和度不变继续压暗，直到白底对比度 ≥4.5:1。
 * 各预设文字色白底对比度：粉 #94354b(7.3) / 蓝 #2a54a4(7.2) / 青 #47796d(5.0) / 紫 #603c90(8.3) / 绿 #567c41(4.8)，
 * 都 ≥4.5:1（正文可读），且与儿子深墨 `#3a3226` / 已逝灰 `#7a6a52` 一眼可分。
 */
export const TEXT_MIN_CONTRAST = 4.5

/** WCAG 相对亮度（0..1）：sRGB 通道线性化后加权 */
function relativeLuminance([r, g, b]) {
  const lin = v => {
    const c = v / 255
    return c <= 0.03928 ? c / 12.92 : Math.pow((c + 0.055) / 1.055, 2.4)
  }
  return 0.2126 * lin(r) + 0.7152 * lin(g) + 0.0722 * lin(b)
}

/** 颜色在白底（#fff）上的对比度（1..21）；纯白背景相对亮度记为 1 */
export function contrastOnWhite(hex) {
  const rgb = hexToRgb(hex)
  if (!rgb) return 0
  return (1 + 0.05) / (relativeLuminance(rgb) + 0.05)
}

/** 按「亮度偏移 + 饱和度缩放」推导文字色，并钳制到白底可读范围（见上方注释） */
function readableTextTone(hex, { lightness, saturation, minLightness }) {
  const rgb = hexToRgb(hex)
  if (!rgb) return normalizeHexColor(hex)
  const [h, s, l] = rgbToHsl(rgb[0], rgb[1], rgb[2])
  const sat = s * saturation
  let target = Math.max(minLightness, l + lightness)
  let out = hslToHex(h, sat, target)
  // 对比度不足 → 同色相/饱和度继续压暗；最多降到 L=0（纯黑，对比度 21:1，必然达标）
  while (contrastOnWhite(out) < TEXT_MIN_CONTRAST && target > 0) {
    target = Math.max(0, target - 1)
    out = hslToHex(h, sat, target)
  }
  return out
}

/** 纯文字连线「女儿文字色」= 当前女儿主色同色相压深（亮度 −52、饱和度 ×0.8），白底对比度 ≥4.5:1 */
export function deriveTextColor(hex) {
  return readableTextTone(hex, { lightness: -52, saturation: 0.8, minLightness: 10 })
}

/**
 * 纯文字连线「女儿·已逝文字色」= 同色相再压深一档（亮度 −58、饱和度 ×0.7），
 * 仍明显保留女儿色系（例：粉 → #783242、蓝 → #2a4985、青 → #3f635a），
 * 比在世文字更暗，配合「卒」角标区分生死；不再去饱和成灰褐（旧值粉 → #583e44，看着不像女儿色）。
 * 同样做白底对比度钳制（亮度下限 4，比在世的 10 更深 → 自定义色也不会与在世撞色）。
 */
export function deriveDeadTextColor(hex) {
  return readableTextTone(hex, { lightness: -58, saturation: 0.7, minLightness: 4 })
}

/** 主色 → 一套节点色 { fill, deadFill, stroke, initial, text, deadText }（默认两色沿用改前手调已逝/描边） */
export function colorTone(fill, fallback = TREE_COLOR_DEFAULTS.male) {
  const f = normalizeHexColor(fill) || fallback
  const legacy = LEGACY_DEFAULT_SHADES[f]
  const stroke = (legacy && legacy.stroke) || deriveStrokeColor(f)
  return {
    fill: f,
    deadFill: (legacy && legacy.deadFill) || deriveDeadColor(f),
    stroke,
    initial: stroke,
    // 纯文字连线的文字色（其它视图不用）；已逝/描边沿用老库兼容值，文字色一律由主色推导
    text: deriveTextColor(f),
    deadText: deriveDeadTextColor(f)
  }
}

/** 性别 → 节点底色/描边/首字水印色（gender: 1=男 2=女，其它按男色兜底，保持改前观感） */
export const SEX_NODE_COLORS = reactive({
  male: colorTone(TREE_COLOR_DEFAULTS.male, TREE_COLOR_DEFAULTS.male),
  female: colorTone(TREE_COLOR_DEFAULTS.female, TREE_COLOR_DEFAULTS.female)
})

/**
 * 应用主色设置（{ male, female } 为 #rrggbb；空/非法回落默认）。
 * 就地改 `SEX_NODE_COLORS`（reactive）→ 引用它的布局 computed / 图例自动重绘。
 */
export function applyTreeColors(colors = {}) {
  const male = normalizeHexColor(colors.male) || TREE_COLOR_DEFAULTS.male
  const female = normalizeHexColor(colors.female) || TREE_COLOR_DEFAULTS.female
  Object.assign(SEX_NODE_COLORS.male, colorTone(male, TREE_COLOR_DEFAULTS.male))
  Object.assign(SEX_NODE_COLORS.female, colorTone(female, TREE_COLOR_DEFAULTS.female))
  return { male, female }
}

/** 配偶框（不随性别/生死变色；已故配偶靠配偶类型行的「（卒）」状态括注表达） */
export const SPOUSE_NODE_COLORS = {
  fill: '#f5efe0',
  stroke: '#c4a080',
  ink: '#a08060',
  initial: '#c4a080'
}

/** 人名竖排墨色：在世深、已逝淡（沿用改前色值） */
export const NAME_INK = {
  alive: '#3a3226',
  dead: '#7a6a52'
}

/**
 * 已逝角标：压在头像左下角的小方块 + 「卒」字（SVG 内容坐标，随缩放）。
 * 尺寸取 17×17：比名字（13px）略大一点，缩到 50% 也还能看见；放在头像内部不占布局空间。
 */
export const DEAD_MARK = {
  text: '卒',
  fill: '#6f6251',
  ink: '#fffdf6',
  size: 17,
  fontSize: 11
}

/** 已逝角标在节点框内的内容坐标：框左下角（x/y = 框左上角，w/h = 框宽高） */
export function deadBadgePos(x, y, w, h) {
  return { x: x + 1, y: y + h - 1 - DEAD_MARK.size }
}

/** 性别取色：女儿（gender=2）用女色，其余（含 0/空/异常值）沿用男色，避免老数据变色 */
export function sexColors(gender) {
  return Number(gender) === 2 ? SEX_NODE_COLORS.female : SEX_NODE_COLORS.male
}

/** 节点配色：底色按性别 + 生死（已逝取同色系压暗色），描边/首字沿用性别色 */
export function nodeColors(gender, dead) {
  const c = sexColors(gender)
  return {
    fill: dead ? c.deadFill : c.fill,
    stroke: c.stroke,
    initial: c.initial
  }
}

/**
 * 纯文字连线姓名文字色（不加底色）：
 *   女儿 = 当前女儿主色推导的深色文字色（已逝再暗一档/去饱和）；
 *   儿子 = 沿用 NAME_INK（在世 #3a3226 / 已逝 #7a6a52），不随主色设置变化。
 * gender=2（含字符串 '2'）判女，其余同 nodeColors 兜底男色口径。
 */
export function nameColors(gender, dead) {
  if (Number(gender) === 2) {
    const c = SEX_NODE_COLORS.female
    return dead ? c.deadText : c.text
  }
  return dead ? NAME_INK.dead : NAME_INK.alive
}

/**
 * 是否已逝：与配偶「卒」口径一致（dateFormat.normalizeDeathFields 会把「已逝/已故」等
 * 标记从 death_gregorian 挪到 death_era，所以不能只看 death_gregorian）。
 */
export function isDeceased(m) {
  if (!m) return false
  return ['death_gregorian', 'death_lunar', 'death_era', 'death_ganzhi']
    .some(k => String(m[k] == null ? '' : m[k]).trim() !== '')
}
