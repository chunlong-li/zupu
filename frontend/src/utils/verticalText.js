// 竖排文字里的数字/西文串处理（纵中横 + 切列不切断西文串）
//
// 中文竖排（writing-mode: vertical-rl）里，西文/数字若用 text-orientation: mixed 会整体旋转 90°，
// 日期 2026-08-02 看起来就是「倒的」。这里按「纵中横」（text-combine-upright: all）把数字段
// 分成 1~4 字一组横向嵌在竖列里，连字符等分隔符留在竖排流中：
//   2026-08-02 → [2026] - [08] - [02]
// 浏览器会把一组继续横排压进 1em，超过 4 个字符会被挤得看不清，所以纯数字串按 4 位分段；
// 含字母且超过 4 位的西文词保持原样（由 text-orientation: mixed 旋转 90°），不硬塞。
//
// 这套工具同时给「切列/分页」用：按字数切列时若切点落在 2026-08-02 这类西文串中间，
// 就把整串挪到下一列，避免日期被切成「202」+「6-08-02」。

export const TCY_MAX_CHARS = 4

const ALNUM_CHAR = /[0-9A-Za-z]/
// 与 SuZhuTiView 的 BIO_ASCII_RUN 同口径：西文/数字串（日期、URL 片段等）不切断
const ASCII_RUN_CHAR = /[0-9A-Za-z\-.:/]/

function isAlnum(ch) { return ALNUM_CHAR.test(ch) }
function isAsciiRunChar(ch) { return ASCII_RUN_CHAR.test(ch) }

/**
 * 把竖排文本切成「普通文本 / 纵中横组」片段数组，供 TcyText.vue 渲染。
 * @param {string} text
 * @returns {{text:string, tcy:boolean}[]}
 */
export function tcySegments(text) {
  const s = text == null ? '' : String(text)
  const out = []
  let plainStart = 0
  let i = 0
  while (i < s.length) {
    if (!isAlnum(s[i])) { i++; continue }
    let j = i + 1
    while (j < s.length && isAlnum(s[j])) j++
    const run = s.slice(i, j)
    const allDigits = /^[0-9]+$/.test(run)
    if (run.length <= TCY_MAX_CHARS || allDigits) {
      if (i > plainStart) out.push({ text: s.slice(plainStart, i), tcy: false })
      if (run.length <= TCY_MAX_CHARS) {
        out.push({ text: run, tcy: true })
      } else {
        // 超过 4 位的纯数字：每 4 位一组，避免浏览器把 6+ 位挤成一团
        for (let k = 0; k < run.length; k += TCY_MAX_CHARS) {
          out.push({ text: run.slice(k, k + TCY_MAX_CHARS), tcy: true })
        }
      }
      plainStart = j
    }
    i = j
  }
  if (plainStart < s.length) out.push({ text: s.slice(plainStart), tcy: false })
  return out
}

/**
 * 在字符数组里找一个安全切点：尽量不把西文/数字串切断。
 * 若整串比 cap 还长，只能硬切（返回 start + cap），避免每次只切 1 字。
 */
export function safeCutEnd(chars, start, cap) {
  const len = chars.length
  let end = Math.min(start + cap, len)
  if (end >= len) return end
  if (end <= start) return end
  if (isAsciiRunChar(chars[end - 1]) && isAsciiRunChar(chars[end])) {
    let runStart = end - 1
    while (runStart > start && isAsciiRunChar(chars[runStart - 1])) runStart--
    if (runStart > start) return runStart
    // 整串从 start 开始且比 cap 长：硬切
    return end
  }
  return end
}

/** 按 cap 个字符切列（不切断西文/数字串），返回字符串数组 */
export function sliceVerticalText(text, cap) {
  const chars = Array.from(String(text == null ? '' : text))
  const n = Math.max(1, Math.floor(cap) || 1)
  const out = []
  let i = 0
  while (i < chars.length) {
    const end = safeCutEnd(chars, i, n)
    out.push(chars.slice(i, end).join(''))
    i = end
  }
  return out.length ? out : ['']
}

/** 从 text 头部切出最多 cap 字的一列，返回 [本列文本, 余下文本] */
export function cutVerticalText(text, cap) {
  const chars = Array.from(String(text == null ? '' : text))
  if (!chars.length) return ['', '']
  const n = Math.max(1, Math.floor(cap) || 1)
  const end = safeCutEnd(chars, 0, n)
  return [chars.slice(0, end).join(''), chars.slice(end).join('')]
}
