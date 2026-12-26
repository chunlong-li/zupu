// 无限画布 PDF：把整张世系图 SVG（含背景/连线/节点/头像）转成 1 页超大可缩放 PDF。
//
// 为什么不用现有「PDF（打印用）」那套：打印管线只能走浏览器打印对话框，无法直接下载文件；
// 这里在前端直接生成 PDF 字节（不引入第三方库）：
//   · 形状/连线/渐变 → PDF 矢量路径/着色（可无限放大）
//   · 文字 → PDF 文字对象：上传的 TTF 字体做子集后内嵌（与现有 SVG「内嵌字体」同源），
//     系统字体用 PDF 预定义的中日韩 CID 字体（STSong-Light / STKaiti-Regular / ...）引用；
//     拉丁字符用 PDF 标准 Type1 字体（Times / Helvetica）——不依赖查看器对 CJK 字体的拉丁字形支持
//   · 头像 → 作为 PDF Image XObject 内嵌（栅格图本来就是位图）：不透明走 JPEG，
//     带透明度的走 RGB + SMask（无损保留透明区域）
//   · 页面尺寸 = 内容 bbox（px @96dpi × 0.75 = pt）；PDF 规范单边上限 14400pt，超出时整页等比缩放
//   · 单页、不分页；水印（若启用）与现有导出同口径
import { treeFont, treeFontIsCustom, isNonTtfFont } from './treeFonts'
import { getWatermarkLevel } from './watermark'
import { subsetTtf } from './fontSubset'

const PX_TO_PT = 0.75            // 1 CSS px @96dpi = 0.75pt
const PDF_MAX_PAGE_PT = 14400    // PDF 规范单边最大 14400pt（约 5080mm）
const BBOX_PAD = 8               // 内容 bbox 外留一点边（避免描边/抗锯齿贴边）
const SKIP_TAGS = new Set([
  'defs', 'clippath', 'lineargradient', 'radialgradient', 'pattern', 'filter', 'mask',
  'symbol', 'marker', 'style', 'title', 'desc', 'metadata', 'script'
])

function authHeaders() {
  try {
    const t = localStorage.getItem('token')
    return t ? { Authorization: 'Bearer ' + t } : {}
  } catch (e) { return {} }
}

// ===== 数值 / 矩阵 / 颜色 =====
function nfmt(n, d = 3) {
  if (!Number.isFinite(n)) return '0'
  if (Math.abs(n) < 0.0005) return '0'
  let s = Number(n).toFixed(d)
  s = s.replace(/\.?0+$/, '')
  if (s === '-0') s = '0'
  return s || '0'
}
function clamp(v, a, b) { return Math.min(b, Math.max(a, v)) }
function clamp01(v) { return clamp(Number.isFinite(v) ? v : 0, 0, 1) }

function matIdentity() { return { a: 1, b: 0, c: 0, d: 1, e: 0, f: 0 } }
// 行向量矩阵乘法：m1 * m2（点按 p * m1 * m2 变换，即先 m1 后 m2）
function matMul(m1, m2) {
  return {
    a: m1.a * m2.a + m1.b * m2.c,
    b: m1.a * m2.b + m1.b * m2.d,
    c: m1.c * m2.a + m1.d * m2.c,
    d: m1.c * m2.b + m1.d * m2.d,
    e: m1.e * m2.a + m1.f * m2.c + m2.e,
    f: m1.e * m2.b + m1.f * m2.d + m2.f
  }
}
function matInvert(m) {
  const det = m.a * m.d - m.b * m.c
  if (!det) return null
  return {
    a: m.d / det, b: -m.b / det, c: -m.c / det, d: m.a / det,
    e: (m.c * m.f - m.d * m.e) / det, f: (m.b * m.e - m.a * m.f) / det
  }
}
function isIdentity(m) {
  return Math.abs(m.a - 1) < 1e-9 && Math.abs(m.b) < 1e-9 && Math.abs(m.c) < 1e-9 &&
    Math.abs(m.d - 1) < 1e-9 && Math.abs(m.e) < 1e-9 && Math.abs(m.f) < 1e-9
}
function parseTransform(str) {
  let out = matIdentity()
  if (!str) return out
  const re = /(matrix|translate|scale|rotate|skewX|skewY)\s*\(([^)]*)\)/g
  let m
  while ((m = re.exec(String(str)))) {
    const fn = m[1]
    const nums = (m[2].match(/[-+]?(?:\d*\.\d+|\d+\.?)(?:[eE][-+]?\d+)?/g) || []).map(Number)
    let t = matIdentity()
    if (fn === 'matrix' && nums.length >= 6) {
      t = { a: nums[0], b: nums[1], c: nums[2], d: nums[3], e: nums[4], f: nums[5] }
    } else if (fn === 'translate' && nums.length >= 1) {
      t = { a: 1, b: 0, c: 0, d: 1, e: nums[0] || 0, f: nums[1] || 0 }
    } else if (fn === 'scale' && nums.length >= 1) {
      const sx = nums[0]; const sy = nums.length > 1 ? nums[1] : sx
      t = { a: sx, b: 0, c: 0, d: sy, e: 0, f: 0 }
    } else if (fn === 'rotate' && nums.length >= 1) {
      const rad = nums[0] * Math.PI / 180
      const ca = Math.cos(rad), sa = Math.sin(rad)
      const rot = { a: ca, b: sa, c: -sa, d: ca, e: 0, f: 0 }
      if (nums.length >= 3) {
        const cx = nums[1], cy = nums[2]
        // SVG: translate(cx,cy) rotate(a) translate(-cx,-cy)（列表顺序外→内）
        t = matMul(matMul({ a: 1, b: 0, c: 0, d: 1, e: -cx, f: -cy }, rot), { a: 1, b: 0, c: 0, d: 1, e: cx, f: cy })
      } else t = rot
    } else if (fn === 'skewX' && nums.length >= 1) {
      t = { a: 1, b: 0, c: Math.tan(nums[0] * Math.PI / 180), d: 1, e: 0, f: 0 }
    } else if (fn === 'skewY' && nums.length >= 1) {
      t = { a: 1, b: Math.tan(nums[0] * Math.PI / 180), c: 0, d: 1, e: 0, f: 0 }
    }
    // transform list 按外→内书写：行向量矩阵要反序乘
    out = matMul(t, out)
  }
  return out
}
function matCm(m) {
  return `${nfmt(m.a, 5)} ${nfmt(m.b, 5)} ${nfmt(m.c, 5)} ${nfmt(m.d, 5)} ${nfmt(m.e, 3)} ${nfmt(m.f, 3)} cm`
}

let _colorCtx = null
function colorCanvasCtx() {
  if (_colorCtx) return _colorCtx
  try {
    const c = document.createElement('canvas')
    c.width = 1; c.height = 1
    _colorCtx = c.getContext('2d')
  } catch (e) { _colorCtx = null }
  return _colorCtx
}
// 解析 CSS 颜色 → { r,g,b,a }（0..1）；none/透明返回 null
function parseColor(input) {
  if (input == null) return null
  let s = String(input).trim()
  if (!s || s === 'none' || s === 'transparent') return null
  let norm = s
  const ctx = colorCanvasCtx()
  if (ctx) {
    try {
      ctx.fillStyle = '#000000'
      ctx.fillStyle = s
      const v = ctx.fillStyle
      if (typeof v === 'string') norm = v
    } catch (e) { /* keep original */ }
  }
  let m = /^#([0-9a-f]{3,8})$/i.exec(norm)
  if (m) {
    const h = m[1]
    if (h.length === 3 || h.length === 4) {
      const r = parseInt(h[0] + h[0], 16) / 255
      const g = parseInt(h[1] + h[1], 16) / 255
      const b = parseInt(h[2] + h[2], 16) / 255
      const a = h.length === 4 ? parseInt(h[3] + h[3], 16) / 255 : 1
      return { r, g, b, a }
    }
    if (h.length === 6 || h.length === 8) {
      const r = parseInt(h.slice(0, 2), 16) / 255
      const g = parseInt(h.slice(2, 4), 16) / 255
      const b = parseInt(h.slice(4, 6), 16) / 255
      const a = h.length === 8 ? parseInt(h.slice(6, 8), 16) / 255 : 1
      return { r, g, b, a }
    }
  }
  m = /^rgba?\(([^)]+)\)$/i.exec(norm)
  if (m) {
    const parts = m[1].split(/[\s,\/]+/).filter(Boolean)
    const val = (p) => p.endsWith('%') ? parseFloat(p) / 100 : parseFloat(p)
    const r = clamp01(val(parts[0] || '0'))
    const g = clamp01(val(parts[1] || '0'))
    const b = clamp01(val(parts[2] || '0'))
    const a = parts.length > 3 ? clamp01(val(parts[3])) : 1
    return { r, g, b, a }
  }
  // CSS Color 4: color(srgb r g b / a)
  m = /^color\(\s*srgb\s+([^)]+)\)$/i.exec(norm)
  if (m) {
    const parts = m[1].split(/[\s\/]+/).filter(Boolean)
    const r = clamp01(parseFloat(parts[0] || '0'))
    const g = clamp01(parseFloat(parts[1] || '0'))
    const b = clamp01(parseFloat(parts[2] || '0'))
    const a = parts.length > 3 ? clamp01(parseFloat(parts[3])) : 1
    return { r, g, b, a }
  }
  const named = {
    black: [0, 0, 0, 1], white: [1, 1, 1, 1], red: [1, 0, 0, 1], green: [0, 0.5, 0, 1],
    blue: [0, 0, 1, 1], gray: [0.5, 0.5, 0.5, 1], grey: [0.5, 0.5, 0.5, 1], yellow: [1, 1, 0, 1]
  }
  if (named[norm.toLowerCase()]) {
    const a = named[norm.toLowerCase()]
    return { r: a[0], g: a[1], b: a[2], a: a[3] }
  }
  return null
}
function rgbOps(c, stroke) {
  return `${nfmt(c.r, 4)} ${nfmt(c.g, 4)} ${nfmt(c.b, 4)} ${stroke ? 'RG' : 'rg'}`
}
function parseOpacity(v, dflt = 1) {
  const n = parseFloat(v)
  return Number.isFinite(n) ? n : dflt
}
function parsePx(v) {
  const n = parseFloat(v)
  return Number.isFinite(n) ? n : 0
}

// ===== WinAnsi（Type1 标准字体）字符映射 =====
const WIN_ANSI_EXTRA = {
  0x20AC: 0x80, 0x201A: 0x82, 0x0192: 0x83, 0x201E: 0x84, 0x2026: 0x85, 0x2020: 0x86,
  0x2021: 0x87, 0x02C6: 0x88, 0x2030: 0x89, 0x0160: 0x8A, 0x2039: 0x8B, 0x0152: 0x8C,
  0x017D: 0x8E, 0x2018: 0x91, 0x2019: 0x92, 0x201C: 0x93, 0x201D: 0x94, 0x2022: 0x95,
  0x2013: 0x96, 0x2014: 0x97, 0x02DC: 0x98, 0x2122: 0x99, 0x0161: 0x9A, 0x203A: 0x9B,
  0x0153: 0x9C, 0x017E: 0x9E, 0x0178: 0x9F
}
function winAnsiCode(cp) {
  if (cp >= 0x20 && cp <= 0x7E) return cp
  if (cp >= 0xA0 && cp <= 0xFF) return cp
  if (WIN_ANSI_EXTRA[cp] != null) return WIN_ANSI_EXTRA[cp]
  return null
}
function utf16Hex(cp) {
  if (cp <= 0xFFFF) return cp.toString(16).padStart(4, '0').toUpperCase()
  const v = cp - 0x10000
  return (0xD800 + (v >> 10)).toString(16).padStart(4, '0').toUpperCase() +
    (0xDC00 + (v & 0x3FF)).toString(16).padStart(4, '0').toUpperCase()
}
function utf16HexString(str) {
  let out = ''
  for (const ch of String(str || '')) out += utf16Hex(ch.codePointAt(0))
  return out
}

// ===== PDF 对象容器 =====
class TinyPdf {
  constructor() {
    this.objects = []   // { dict } 或 { dict, data }
  }
  reserve() { this.objects.push(null); return this.objects.length }
  put(id, obj) { this.objects[id - 1] = obj; return id }
  add(obj) { this.objects.push(obj); return this.objects.length }
  addDict(dict) { return this.add({ dict }) }
  async addStream(dict, data, opts = {}) {
    let d = data instanceof Uint8Array ? data : new Uint8Array(data)
    let extra = ''
    if (opts.compress !== false && typeof CompressionStream !== 'undefined') {
      try {
        const cs = new CompressionStream('deflate')
        const writer = cs.writable.getWriter()
        writer.write(d); writer.close()
        const ab = await new Response(cs.readable).arrayBuffer()
        const comp = new Uint8Array(ab)
        if (comp.length < d.length) { d = comp; extra = ' /Filter /FlateDecode' }
      } catch (e) { /* 回退不压缩 */ }
    }
    return this.add({ dict: `${dict || ''}${extra}`, data: d })
  }
  async build({ rootId, title }) {
    let infoId = null
    if (title != null) {
      infoId = this.add({
        dict: `<< /Title <FEFF${utf16HexString(title)}> /Producer (Zupu Infinite Canvas PDF) /Creator (Zupu) >>`
      })
    }
    for (let i = 0; i < this.objects.length; i++) {
      if (!this.objects[i]) throw new Error('PDF 内部对象缺失 #' + (i + 1))
    }
    const chunks = []
    let pos = 0
    const push = (x) => {
      const b = typeof x === 'string' ? asciiBytes(x) : x
      chunks.push(b); pos += b.length
    }
    push('%PDF-1.7\n%\xE2\xE3\xCF\xD3\n')
    const offsets = []
    for (let i = 0; i < this.objects.length; i++) {
      const o = this.objects[i]
      const id = i + 1
      offsets.push(pos)
      if (o.data) {
        push(`${id} 0 obj\n<< ${o.dict} /Length ${o.data.length} >>\nstream\n`)
        push(o.data)
        push('\nendstream\nendobj\n')
      } else {
        push(`${id} 0 obj\n${o.dict}\nendobj\n`)
      }
    }
    const xref = pos
    push(`xref\n0 ${this.objects.length + 1}\n`)
    push('0000000000 65535 f \n')
    for (const off of offsets) push(String(off).padStart(10, '0') + ' 00000 n \n')
    push(`trailer\n<< /Size ${this.objects.length + 1} /Root ${rootId} 0 R${infoId ? ` /Info ${infoId} 0 R` : ''} >>\nstartxref\n${xref}\n%%EOF\n`)
    let total = 0
    for (const c of chunks) total += c.length
    const out = new Uint8Array(total)
    let p = 0
    for (const c of chunks) { out.set(c, p); p += c.length }
    return out
  }
}
function asciiBytes(str) {
  const s = String(str)
  const out = new Uint8Array(s.length)
  for (let i = 0; i < s.length; i++) out[i] = s.charCodeAt(i) & 0xFF
  return out
}

// ===== PDF 路径构造 =====
function rectPath(x, y, w, h, rx = 0, ry = 0) {
  if (!(w > 0) || !(h > 0)) return ''
  if (!(rx > 0) && !(ry > 0)) return `${nfmt(x)} ${nfmt(y)} ${nfmt(w)} ${nfmt(h)} re`
  rx = Math.min(Math.abs(rx) || 0, w / 2)
  ry = Math.min(Math.abs(ry) || 0, h / 2)
  if (!(rx > 0)) rx = ry
  if (!(ry > 0)) ry = rx
  rx = Math.min(rx, w / 2); ry = Math.min(ry, h / 2)
  const k = 0.5522847498307936
  const kx = rx * k, ky = ry * k
  const x1 = x + rx, x2 = x + w - rx
  const y1 = y + ry, y2 = y + h - ry
  return [
    `${nfmt(x1)} ${nfmt(y)} m`,
    `${nfmt(x2)} ${nfmt(y)} l`,
    `${nfmt(x2 + kx)} ${nfmt(y)} ${nfmt(x + w)} ${nfmt(y1 - ky)} ${nfmt(x + w)} ${nfmt(y1)} c`,
    `${nfmt(x + w)} ${nfmt(y2)} l`,
    `${nfmt(x + w)} ${nfmt(y2 + ky)} ${nfmt(x2 + kx)} ${nfmt(y + h)} ${nfmt(x2)} ${nfmt(y + h)} c`,
    `${nfmt(x1)} ${nfmt(y + h)} l`,
    `${nfmt(x1 - kx)} ${nfmt(y + h)} ${nfmt(x)} ${nfmt(y2 + ky)} ${nfmt(x)} ${nfmt(y2)} c`,
    `${nfmt(x)} ${nfmt(y1)} l`,
    `${nfmt(x)} ${nfmt(y1 - ky)} ${nfmt(x1 - kx)} ${nfmt(y)} ${nfmt(x1)} ${nfmt(y)} c`,
    'h'
  ].join(' ')
}
function ellipsePath(cx, cy, rx, ry) {
  if (!(rx > 0) || !(ry > 0)) return ''
  const k = 0.5522847498307936
  const kx = rx * k, ky = ry * k
  return [
    `${nfmt(cx + rx)} ${nfmt(cy)} m`,
    `${nfmt(cx + rx)} ${nfmt(cy + ky)} ${nfmt(cx + kx)} ${nfmt(cy + ry)} ${nfmt(cx)} ${nfmt(cy + ry)} c`,
    `${nfmt(cx - kx)} ${nfmt(cy + ry)} ${nfmt(cx - rx)} ${nfmt(cy + ky)} ${nfmt(cx - rx)} ${nfmt(cy)} c`,
    `${nfmt(cx - rx)} ${nfmt(cy - ky)} ${nfmt(cx - kx)} ${nfmt(cy - ry)} ${nfmt(cx)} ${nfmt(cy - ry)} c`,
    `${nfmt(cx + kx)} ${nfmt(cy - ry)} ${nfmt(cx + rx)} ${nfmt(cy - ky)} ${nfmt(cx + rx)} ${nfmt(cy)} c`,
    'h'
  ].join(' ')
}
// SVG 圆弧 → 若干三次贝塞尔（与 SVG 规范一致）
function arcToCubics(x1, y1, rx, ry, phiDeg, largeArc, sweep, x2, y2) {
  rx = Math.abs(rx); ry = Math.abs(ry)
  if (!rx || !ry) return [[x1, y1, x2, y2, x2, y2]]
  const phi = phiDeg * Math.PI / 180
  const cosPhi = Math.cos(phi), sinPhi = Math.sin(phi)
  const dx = (x1 - x2) / 2, dy = (y1 - y2) / 2
  const x1p = cosPhi * dx + sinPhi * dy
  const y1p = -sinPhi * dx + cosPhi * dy
  const lambda = (x1p * x1p) / (rx * rx) + (y1p * y1p) / (ry * ry)
  if (lambda > 1) { const s = Math.sqrt(lambda); rx *= s; ry *= s }
  const sign = (!!largeArc) !== (!!sweep) ? 1 : -1
  const denom = rx * rx * y1p * y1p + ry * ry * x1p * x1p
  const num = Math.max(0, rx * rx * ry * ry - denom)
  const coef = denom ? sign * Math.sqrt(num / denom) : 0
  const cxp = coef * (rx * y1p / ry)
  const cyp = coef * (-ry * x1p / rx)
  const cx = cosPhi * cxp - sinPhi * cyp + (x1 + x2) / 2
  const cy = sinPhi * cxp + cosPhi * cyp + (y1 + y2) / 2
  const ang = (ux, uy, vx, vy) => {
    const dot = ux * vx + uy * vy
    const len = Math.hypot(ux, uy) * Math.hypot(vx, vy)
    let a = Math.acos(clamp(dot / (len || 1), -1, 1))
    if (ux * vy - uy * vx < 0) a = -a
    return a
  }
  const ux = (x1p - cxp) / rx, uy = (y1p - cyp) / ry
  const vx = (-x1p - cxp) / rx, vy = (-y1p - cyp) / ry
  const theta1 = ang(1, 0, ux, uy)
  let dtheta = ang(ux, uy, vx, vy)
  if (!sweep && dtheta > 0) dtheta -= Math.PI * 2
  else if (sweep && dtheta < 0) dtheta += Math.PI * 2
  const segs = Math.max(1, Math.ceil(Math.abs(dtheta) / (Math.PI / 2)))
  const out = []
  let t = theta1
  for (let i = 0; i < segs; i++) {
    const dt = dtheta / segs
    const t2 = t + dt
    const alpha = (4 / 3) * Math.tan(dt / 4)
    const p = (tt) => ({
      x: cx + rx * Math.cos(tt) * cosPhi - ry * Math.sin(tt) * sinPhi,
      y: cy + rx * Math.cos(tt) * sinPhi + ry * Math.sin(tt) * cosPhi
    })
    const d = (tt) => ({
      x: -rx * Math.sin(tt) * cosPhi - ry * Math.cos(tt) * sinPhi,
      y: -rx * Math.sin(tt) * sinPhi + ry * Math.cos(tt) * cosPhi
    })
    const p1 = p(t), p2 = p(t2), d1 = d(t), d2 = d(t2)
    out.push([
      p1.x + alpha * d1.x, p1.y + alpha * d1.y,
      p2.x - alpha * d2.x, p2.y - alpha * d2.y,
      p2.x, p2.y
    ])
    t = t2
  }
  return out
}
// SVG path d → PDF 路径操作
function pathDToPdf(d) {
  const tokens = String(d || '').match(/[MmZzLlHhVvCcSsQqTtAa]|[-+]?(?:\d*\.\d+|\d+\.?)(?:[eE][-+]?\d+)?/g) || []
  let i = 0
  let cmd = ''
  let cx = 0, cy = 0, sx = 0, sy = 0
  let lastCubic = null, lastQuad = null
  let prevCmd = ''
  const out = []
  const isCmdTok = (t) => /^[A-Za-z]$/.test(t)
  const num = () => parseFloat(tokens[i++])
  const hasNum = () => i < tokens.length && !isCmdTok(tokens[i])
  const emitM = (x, y) => { out.push(`${nfmt(x)} ${nfmt(y)} m`); cx = x; cy = y; sx = x; sy = y }
  const emitL = (x, y) => { out.push(`${nfmt(x)} ${nfmt(y)} l`); cx = x; cy = y }
  const emitC = (x1, y1, x2, y2, x, y) => { out.push(`${nfmt(x1)} ${nfmt(y1)} ${nfmt(x2)} ${nfmt(y2)} ${nfmt(x)} ${nfmt(y)} c`); cx = x; cy = y }
  while (i < tokens.length) {
    if (isCmdTok(tokens[i])) { cmd = tokens[i++]; prevCmd = cmd === 'M' || cmd === 'm' ? cmd : cmd }
    else if (!cmd) break
    const C = cmd
    const c = C.toUpperCase()
    const rel = C !== c
    if (c === 'Z') {
      out.push('h'); cx = sx; cy = sy; lastCubic = null; lastQuad = null; prevCmd = 'Z'
      cmd = ''
      if (i < tokens.length && !isCmdTok(tokens[i])) break
      continue
    }
    if (!hasNum()) { if (cmd) { cmd = ''; continue } else break }
    if (c === 'M') {
      let x = num(), y = num(); if (rel) { x += cx; y += cy }
      emitM(x, y); lastCubic = null; lastQuad = null
      cmd = rel ? 'l' : 'L'; prevCmd = 'M'
    } else if (c === 'L') {
      let x = num(), y = num(); if (rel) { x += cx; y += cy }
      emitL(x, y); lastCubic = null; lastQuad = null; prevCmd = 'L'
    } else if (c === 'H') {
      let x = num(); if (rel) x += cx
      emitL(x, cy); lastCubic = null; lastQuad = null; prevCmd = 'H'
    } else if (c === 'V') {
      let y = num(); if (rel) y += cy
      emitL(cx, y); lastCubic = null; lastQuad = null; prevCmd = 'V'
    } else if (c === 'C') {
      let x1 = num(), y1 = num(), x2 = num(), y2 = num(), x = num(), y = num()
      if (rel) { x1 += cx; y1 += cy; x2 += cx; y2 += cy; x += cx; y += cy }
      emitC(x1, y1, x2, y2, x, y)
      lastCubic = [x2, y2]; lastQuad = null; prevCmd = 'C'
    } else if (c === 'S') {
      let x2 = num(), y2 = num(), x = num(), y = num()
      if (rel) { x2 += cx; y2 += cy; x += cx; y += cy }
      const prev = prevCmd.toUpperCase()
      const x1 = (prev === 'C' || prev === 'S') && lastCubic ? 2 * cx - lastCubic[0] : cx
      const y1 = (prev === 'C' || prev === 'S') && lastCubic ? 2 * cy - lastCubic[1] : cy
      emitC(x1, y1, x2, y2, x, y)
      lastCubic = [x2, y2]; lastQuad = null; prevCmd = 'S'
    } else if (c === 'Q') {
      let x1 = num(), y1 = num(), x = num(), y = num()
      if (rel) { x1 += cx; y1 += cy; x += cx; y += cy }
      const x0 = cx, y0 = cy
      emitC(x0 + 2 / 3 * (x1 - x0), y0 + 2 / 3 * (y1 - y0), x + 2 / 3 * (x1 - x), y + 2 / 3 * (y1 - y), x, y)
      lastQuad = [x1, y1]; lastCubic = null; prevCmd = 'Q'
    } else if (c === 'T') {
      let x = num(), y = num(); if (rel) { x += cx; y += cy }
      const prev = prevCmd.toUpperCase()
      const x1 = (prev === 'Q' || prev === 'T') && lastQuad ? 2 * cx - lastQuad[0] : cx
      const y1 = (prev === 'Q' || prev === 'T') && lastQuad ? 2 * cy - lastQuad[1] : cy
      const x0 = cx, y0 = cy
      emitC(x0 + 2 / 3 * (x1 - x0), y0 + 2 / 3 * (y1 - y0), x + 2 / 3 * (x1 - x), y + 2 / 3 * (y1 - y), x, y)
      lastQuad = [x1, y1]; lastCubic = null; prevCmd = 'T'
    } else if (c === 'A') {
      const rx = num(), ry = num(), rot = num(), large = num(), sweep = num()
      let x = num(), y = num(); if (rel) { x += cx; y += cy }
      const x0 = cx, y0 = cy
      const cubics = arcToCubics(x0, y0, rx, ry, rot, large, sweep, x, y)
      for (const cc of cubics) emitC(cc[0], cc[1], cc[2], cc[3], cc[4], cc[5])
      lastCubic = null; lastQuad = null; prevCmd = 'A'
    } else {
      break
    }
  }
  return out.join(' ')
}

// ===== 从实时 DOM 读取样式 / 内容 bbox =====
function findContentRoot(svgEl) {
  for (const el of svgEl.children) {
    if (el.tagName && el.tagName.toLowerCase() === 'g') {
      const t = el.getAttribute('transform') || ''
      if (/translate\s*\(/.test(t) && /scale\s*\(/.test(t)) return el
      break
    }
  }
  return svgEl
}
function getStyle(el) {
  try { return getComputedStyle(el) } catch (e) { return null }
}
function tagOf(el) { return el && el.tagName ? el.tagName.toLowerCase() : '' }
function isDisplayed(el) {
  const cs = getStyle(el)
  if (!cs) return false
  if (cs.display === 'none') return false
  if (cs.visibility === 'hidden' || cs.visibility === 'collapse') return false
  return true
}
function computeContentBox(contentRoot, contentW, contentH, crop) {
  const ctm = contentRoot.getScreenCTM && contentRoot.getScreenCTM()
  const inv = ctm ? matInvert(ctm) : null
  let minX = Infinity, minY = Infinity, maxX = -Infinity, maxY = -Infinity
  const addRect = (r) => {
    if (!r || !(r.width > 0) && !(r.height > 0)) return
    const pts = [[r.left, r.top], [r.right, r.top], [r.right, r.bottom], [r.left, r.bottom]]
    for (const [px, py] of pts) {
      let x, y
      if (inv) { x = inv.a * px + inv.c * py + inv.e; y = inv.b * px + inv.d * py + inv.f }
      else { x = px; y = py }
      if (Number.isFinite(x) && Number.isFinite(y)) {
        if (x < minX) minX = x; if (x > maxX) maxX = x
        if (y < minY) minY = y; if (y > maxY) maxY = y
      }
    }
  }
  const visit = (el) => {
    const tag = tagOf(el)
    if (SKIP_TAGS.has(tag)) return
    const cs = getStyle(el)
    if (!cs) return
    if (cs.display === 'none') return
    if (parseOpacity(cs.opacity) <= 0) return
    if (tag === 'text') {
      if (!String(el.textContent || '').trim()) return
      if (cs.visibility === 'hidden' || cs.visibility === 'collapse') return
      try { addRect(el.getBoundingClientRect()) } catch (e) { /* ignore */ }
      return
    }
    if (tag === 'tspan') return
    if (tag === 'image' || tag === 'rect' || tag === 'circle' || tag === 'ellipse' || tag === 'line' || tag === 'polyline' || tag === 'polygon' || tag === 'path') {
      if (cs.visibility === 'hidden' || cs.visibility === 'collapse') return
      if (tag !== 'image' && cs.fill === 'none' && cs.stroke === 'none') return
      try { addRect(el.getBoundingClientRect()) } catch (e) { /* ignore */ }
      return
    }
    if (tag === 'text' || tag === 'tspan' || tag === 'foreignobject') return
    for (const child of el.children || []) visit(child)
  }
  for (const child of contentRoot.children || []) visit(child)
  let box
  if (Number.isFinite(minX) && Number.isFinite(minY) && maxX > minX && maxY > minY) {
    box = { x: minX - BBOX_PAD, y: minY - BBOX_PAD, w: (maxX - minX) + BBOX_PAD * 2, h: (maxY - minY) + BBOX_PAD * 2 }
  } else if (crop && crop.w > 0 && crop.h > 0) {
    box = { x: crop.x, y: crop.y, w: crop.w, h: crop.h }
  } else {
    box = { x: 0, y: 0, w: Math.max(contentW || 1, 1), h: Math.max(contentH || 1, 1) }
  }
  if (crop && crop.w > 0 && crop.h > 0) {
    const x0 = Math.max(box.x, crop.x), y0 = Math.max(box.y, crop.y)
    const x1 = Math.min(box.x + box.w, crop.x + crop.w), y1 = Math.min(box.y + box.h, crop.y + crop.h)
    box = (x1 > x0 && y1 > y0) ? { x: x0, y: y0, w: x1 - x0, h: y1 - y0 } : { x: crop.x, y: crop.y, w: crop.w, h: crop.h }
  }
  if (!(box.w > 0)) box.w = 1
  if (!(box.h > 0)) box.h = 1
  return box
}

// ===== 文字：字符拆解（与浏览器 SVG 的空白折叠规则一致） =====
const ASCII_WS = /[ \t\r\n\f]/
function collectTextChars(textEl) {
  const cs = getStyle(textEl)
  const preserve = /^(pre|pre-wrap|pre-line|break-spaces)$/.test(cs && cs.whiteSpace || '') || textEl.getAttribute('xml:space') === 'preserve'
  const segs = []
  const walk = (node) => {
    for (const child of node.childNodes || []) {
      if (child.nodeType === 3) segs.push({ text: child.nodeValue || '', el: node })
      else if (child.nodeType === 1) {
        const t = tagOf(child)
        if (t === 'tspan' || t === 'a') walk(child)
      }
    }
  }
  walk(textEl)
  const out = []
  let prevSpace = !preserve
  for (const seg of segs) {
    for (let ch of Array.from(seg.text)) {
      if (!preserve && ASCII_WS.test(ch)) {
        if (prevSpace) continue
        ch = ' '; prevSpace = true
      } else {
        prevSpace = false
      }
      out.push({ ch, el: seg.el })
    }
  }
  if (!preserve) {
    while (out.length && out[out.length - 1].ch === ' ') out.pop()
  }
  return out
}
function isBlankChar(ch) {
  return !ch || ch === ' ' || ch === '\u00A0' || ch === '\u200B' || ch === '\u200C' || ch === '\u200D' || ch === '\uFEFF' || ch === '\n' || ch === '\r' || ch === '\t'
}

// ===== 渐变色（线性） =====
function parseGradValue(v, dflt) {
  if (v == null) return dflt
  const s = String(v).trim()
  if (s.endsWith('%')) return parseFloat(s) / 100
  const n = parseFloat(s)
  return Number.isFinite(n) ? n : dflt
}
function gradientForUrl(urlStr) {
  if (!urlStr) return null
  const m = /url\(\s*["']?([^"')]+)["']?\s*\)/.exec(String(urlStr))
  if (!m) return null
  const raw = m[1]
  const hash = raw.lastIndexOf('#')
  const id = hash >= 0 ? raw.slice(hash + 1) : raw
  return id || null
}
function collectGradientStops(gradEl) {
  const stops = []
  for (const st of gradEl.children || []) {
    if (tagOf(st) !== 'stop') continue
    let off = parseGradValue(st.getAttribute('offset'), 0)
    if (!Number.isFinite(off)) off = 0
    const cs = getStyle(st)
    let colorStr = st.getAttribute('stop-color')
    if (!colorStr && cs) colorStr = cs.stopColor || cs.getPropertyValue('stop-color')
    if (!colorStr || colorStr === 'currentColor') colorStr = st.getAttribute('stop-color') || '#000000'
    const col = parseColor(colorStr) || { r: 0, g: 0, b: 0, a: 1 }
    const op = st.getAttribute('stop-opacity') != null ? parseFloat(st.getAttribute('stop-opacity')) : (cs ? parseOpacity(cs.stopOpacity, 1) : 1)
    stops.push({ offset: clamp01(off), color: col, opacity: clamp01(Number.isFinite(op) ? op : 1) })
  }
  if (!stops.length) return null
  stops.sort((a, b) => a.offset - b.offset)
  if (stops[0].offset > 0) stops.unshift({ ...stops[0], offset: 0 })
  if (stops[stops.length - 1].offset < 1) stops.push({ ...stops[stops.length - 1], offset: 1 })
  // 合并重复 offset（保留最后一个）
  const merged = []
  for (const s of stops) {
    if (merged.length && Math.abs(merged[merged.length - 1].offset - s.offset) < 1e-6) merged[merged.length - 1] = s
    else merged.push(s)
  }
  return merged
}
function buildShadingDict(gradEl, shapeBBox, localMat) {
  const tag = tagOf(gradEl)
  const linear = tag === 'lineargradient'
  const units = gradEl.getAttribute('gradientUnits') || 'objectBoundingBox'
  let x1 = parseGradValue(gradEl.getAttribute('x1'), 0)
  let y1 = parseGradValue(gradEl.getAttribute('y1'), 0)
  let x2 = parseGradValue(gradEl.getAttribute('x2'), 1)
  let y2 = parseGradValue(gradEl.getAttribute('y2'), 0)
  const gt = parseTransform(gradEl.getAttribute('gradientTransform') || '')
  if (units === 'objectBoundingBox') {
    const bx = shapeBBox.x, by = shapeBBox.y, bw = shapeBBox.width, bh = shapeBBox.height
    let p1 = { x: x1, y: y1 }, p2 = { x: x2, y: y2 }
    if (!isIdentity(gt)) {
      p1 = { x: gt.a * x1 + gt.c * y1 + gt.e, y: gt.b * x1 + gt.d * y1 + gt.f }
      p2 = { x: gt.a * x2 + gt.c * y2 + gt.e, y: gt.b * x2 + gt.d * y2 + gt.f }
    }
    x1 = bx + p1.x * bw; y1 = by + p1.y * bh
    x2 = bx + p2.x * bw; y2 = by + p2.y * bh
  } else if (!isIdentity(gt)) {
    const p1 = { x: gt.a * x1 + gt.c * y1 + gt.e, y: gt.b * x1 + gt.d * y1 + gt.f }
    const p2 = { x: gt.a * x2 + gt.c * y2 + gt.e, y: gt.b * x2 + gt.d * y2 + gt.f }
    x1 = p1.x; y1 = p1.y; x2 = p2.x; y2 = p2.y
  }
  if (localMat && !isIdentity(localMat)) {
    const p1 = { x: localMat.a * x1 + localMat.c * y1 + localMat.e, y: localMat.b * x1 + localMat.d * y1 + localMat.f }
    const p2 = { x: localMat.a * x2 + localMat.c * y2 + localMat.e, y: localMat.b * x2 + localMat.d * y2 + localMat.f }
    x1 = p1.x; y1 = p1.y; x2 = p2.x; y2 = p2.y
  }
  const stops = collectGradientStops(gradEl)
  if (!stops || stops.length === 0) return null
  if (stops.length === 1 || (!linear) || (Math.abs(x1 - x2) < 1e-9 && Math.abs(y1 - y2) < 1e-9)) {
    return { solid: stops[Math.floor(stops.length / 2)].color }
  }
  const segs = stops.length - 1
  const fns = []
  for (let i = 0; i < segs; i++) {
    const a = stops[i].color, b = stops[i + 1].color
    fns.push(`<< /FunctionType 2 /Domain [0 1] /C0 [${nfmt(a.r)} ${nfmt(a.g)} ${nfmt(a.b)}] /C1 [${nfmt(b.r)} ${nfmt(b.g)} ${nfmt(b.b)}] /N 1 >>`)
  }
  const bounds = stops.slice(1, -1).map(s => nfmt(s.offset, 5)).join(' ')
  const fn = segs === 1 ? fns[0] :
    `<< /FunctionType 3 /Domain [0 1] /Functions [${fns.join(' ')}] /Bounds [${bounds}] /Encode [${Array(segs).fill('0 1').join(' ')}] >>`
  return {
    dict: `<< /ShadingType 2 /ColorSpace /DeviceRGB /Coords [${nfmt(x1)} ${nfmt(y1)} ${nfmt(x2)} ${nfmt(y2)}] /Function ${fn} /Extend [true true] >>`
  }
}

// ===== 自定义字体（上传 TTF）子集 =====
async function prepareCustomFont(chars) {
  if (!treeFontIsCustom.value) return null
  const cur = treeFont.value || {}
  if (isNonTtfFont(cur)) return null
  try {
    let info = null
    try {
      const r = await fetch('/api/fonts', { credentials: 'include', headers: authHeaders() })
      if (r.ok) {
        const list = await r.json()
        if (Array.isArray(list)) info = list.find(f => f.family === cur.family) || list.find(f => f.name === cur.name) || null
      }
    } catch (e) { /* ignore */ }
    const url = (info && info.url) || cur.url
    if (!url) return null
    const resp = await fetch(encodeURI(url), { credentials: 'include', headers: authHeaders() })
    if (!resp.ok) return null
    const buf = await resp.arrayBuffer()
    const sub = subsetTtf(buf, chars)
    return {
      family: (info && info.family) || cur.family || '',
      label: (info && (info.label || info.name)) || cur.label || cur.name || '',
      sub
    }
  } catch (e) {
    if (e && (e.code === 'FONT_UNSUPPORTED' || e.code === 'FONT_NONE')) return null
    console.warn('无限画布 PDF：上传字体子集失败，将回退系统字体', e)
    return null
  }
}

// ===== 主入口 =====
export async function exportInfiniteCanvasPdf(srcSvg, contentW, contentH, filename, bg, crop, opts = {}) {
  if (!srcSvg) throw new Error('未找到世系图 SVG')
  const contentRoot = findContentRoot(srcSvg)
  const box = computeContentBox(contentRoot, contentW, contentH, crop)
  const origWpt = box.w * PX_TO_PT
  const origHpt = box.h * PX_TO_PT
  let pageScale = 1
  const maxOrig = Math.max(origWpt, origHpt)
  if (maxOrig > PDF_MAX_PAGE_PT) pageScale = PDF_MAX_PAGE_PT / maxOrig
  const pageW = Math.min(PDF_MAX_PAGE_PT, origWpt * pageScale)
  const pageH = Math.min(PDF_MAX_PAGE_PT, origHpt * pageScale)
  const sceneScale = PX_TO_PT * pageScale
  const wmLevel = getWatermarkLevel()
  const wmText = '试用版·来源系统'

  // —— 收集文字字符（供上传字体子集） ——
  const charSet = new Set()
  const addChars = (s) => { for (const ch of String(s || '')) charSet.add(ch) }
  for (const t of contentRoot.querySelectorAll('text, tspan')) addChars(t.textContent)
  addChars('0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz .,:;·—、。()（）')
  if (wmLevel > 0) addChars(wmText)
  const useCustomFont = treeFontIsCustom.value && (srcSvg.classList.contains('tf-on') || !!srcSvg.closest('.tf-on'))
  const customFont = useCustomFont ? await prepareCustomFont(charSet) : null

  // —— 预取头像（并行；失败的头像跳过，不阻塞导出） ——
  const imageHrefs = new Set()
  for (const img of contentRoot.querySelectorAll('image')) {
    if (!isDisplayed(img)) continue
    const href = img.getAttribute('href') || img.getAttribute('xlink:href') || ''
    if (href) imageHrefs.add(href)
  }
  const preparedImages = new Map()
  await Promise.all([...imageHrefs].map(async (href) => {
    try {
      const r = await prepareImage(href)
      if (r) preparedImages.set(href, r)
    } catch (e) {
      console.warn('无限画布 PDF：头像读取失败，已跳过', href, e)
    }
  }))

  const pdf = new TinyPdf()
  const catalogId = pdf.reserve()
  const pagesId = pdf.reserve()
  const pageId = pdf.reserve()

  const fonts = new Map()          // key -> { name, id }
  const fontEntries = []
  let fontSeq = 0
  const gsMap = new Map()
  const gsEntries = []
  let gsSeq = 0
  const shadeMap = new Map()
  const shadeEntries = []
  let shadeSeq = 0
  const imageRefs = new Map()      // href -> { name, id, width, height }
  const xobjEntries = []
  let imgSeq = 0
  const baselineCache = new Map()
  let customPdf = null
  let customPdfPromise = null
  const ops = []
  const bgCol = parseColor(bg) || { r: 1, g: 1, b: 1 }
  const pageOps = () => ops

  // 字体管理
  const splitFamily = (s) => String(s || '').split(',').map(x => x.trim().replace(/^["']|["']$/g, '')).filter(Boolean)
  const familyHasCustom = (familyStr) => {
    if (!customFont) return false
    const fam = customFont.family
    if (!fam) return false
    return splitFamily(familyStr).includes(fam)
  }
  const sansFamily = (familyStr) => {
    const f = String(familyStr || '').toLowerCase()
    if (f.includes('kaiti') || f.includes('kai') || f.includes('楷') || f.includes('song') || f.includes('simsun') || f.includes('fang') || f.includes('仿')) return false
    return f.includes('sans') || f.includes('simhei') || f.includes('heiti') || f.includes('黑') || f.includes('arial') || f.includes('helvetica')
  }
  const type1Base = (familyStr, weight, style) => {
    const sans = sansFamily(familyStr)
    const bold = weight >= 600
    const italic = /italic|oblique/i.test(style || '')
    if (sans) return bold && italic ? 'Helvetica-BoldOblique' : bold ? 'Helvetica-Bold' : italic ? 'Helvetica-Oblique' : 'Helvetica'
    return bold && italic ? 'Times-BoldItalic' : bold ? 'Times-Bold' : italic ? 'Times-Italic' : 'Times-Roman'
  }
  const cjkBase = (familyStr) => {
    const f = String(familyStr || '').toLowerCase()
    if (f.includes('kaiti') || f.includes('kai') || f.includes('楷')) return 'STKaiti-Regular'
    if (f.includes('fangsong') || f.includes('fang') || f.includes('仿')) return 'STFangsong-Light'
    if (f.includes('simhei') || f.includes('heiti') || f.includes('黑') || f.includes('sans')) return 'STHeiti-Light'
    if (f.includes('lisu') || f.includes('隶')) return 'STKaiti-Regular'
    return 'STSong-Light'
  }
  const ensureType1 = (base) => {
    const key = 't1:' + base
    if (fonts.has(key)) return fonts.get(key)
    const id = pdf.addDict(`<< /Type /Font /Subtype /Type1 /BaseFont /${base} /Encoding /WinAnsiEncoding >>`)
    const item = { name: 'F' + (++fontSeq), id }
    fonts.set(key, item); fontEntries.push([item.name, id])
    return item
  }
  const ensureCjk = (base) => {
    const key = 'cjk:' + base
    if (fonts.has(key)) return fonts.get(key)
    const descId = pdf.addDict(`<< /Type /FontDescriptor /FontName /${base} /Flags 6 /FontBBox [-25 -254 1000 880] /ItalicAngle 0 /Ascent 880 /Descent -120 /CapHeight 880 /StemV 93 >>`)
    const cidId = pdf.addDict(`<< /Type /Font /Subtype /CIDFontType0 /BaseFont /${base} /CIDSystemInfo << /Registry (Adobe) /Ordering (GB1) /Supplement 4 >> /FontDescriptor ${descId} 0 R /DW 1000 >>`)
    const id = pdf.addDict(`<< /Type /Font /Subtype /Type0 /BaseFont /${base} /Encoding /UniGB-UCS2-H /DescendantFonts [${cidId} 0 R] >>`)
    const item = { name: 'F' + (++fontSeq), id, base }
    fonts.set(key, item); fontEntries.push([item.name, id])
    return item
  }
  const ensureCustomPdf = async () => {
    if (customPdf) return customPdf
    if (!customFont) return null
    if (customPdfPromise) return customPdfPromise
    customPdfPromise = (async () => {
      const sub = customFont.sub
      const upm = sub.unitsPerEm || 1000
      const sc = 1000 / upm
      const bbox = sub.bbox || { xMin: -25, yMin: -254, xMax: 1000, yMax: 880 }
      const ascent = Math.round((sub.ascent || 880) * sc)
      const descent = Math.round((sub.descent || -120) * sc)
      const fileId = await pdf.addStream(`/Type /FontFile2 /Length1 ${sub.data.length}`, sub.data, { compress: true })
      const descId = pdf.addDict(`<< /Type /FontDescriptor /FontName /ZupuCustom /Flags 4 /FontBBox [${Math.round(bbox.xMin * sc)} ${Math.round(bbox.yMin * sc)} ${Math.round(bbox.xMax * sc)} ${Math.round(bbox.yMax * sc)}] /ItalicAngle 0 /Ascent ${ascent} /Descent ${descent} /CapHeight ${ascent} /StemV 80 /FontFile2 ${fileId} 0 R >>`)
      // /W：按 gid 排序，连续同宽合并
      const gidW = new Map()
      for (const [code, gid] of Object.entries(sub.charMap || {})) {
        const w = sub.widthByCode && sub.widthByCode[code] != null ? Math.round(sub.widthByCode[code] * sc) : 1000
        gidW.set(Number(gid), w)
      }
      const arr = [...gidW.entries()].sort((a, b) => a[0] - b[0])
      const wParts = []
      for (let i = 0; i < arr.length;) {
        const start = arr[i][0], w = arr[i][1]
        let j = i
        while (j + 1 < arr.length && arr[j + 1][0] === arr[j][0] + 1 && arr[j + 1][1] === w) j++
        const end = arr[j][0]
        if (j > i) wParts.push(`${start} ${end} ${w}`)
        else wParts.push(`${start} [${w}]`)
        i = j + 1
      }
      const cidId = pdf.addDict(`<< /Type /Font /Subtype /CIDFontType2 /BaseFont /ZupuCustom /CIDSystemInfo << /Registry (Adobe) /Ordering (Identity) /Supplement 0 >> /FontDescriptor ${descId} 0 R /CIDToGIDMap /Identity /DW 1000 /W [${wParts.join(' ')}] >>`)
      // ToUnicode（复制/搜索用；gid→Unicode）
      const byGid = new Map()
      for (const [code, gid] of Object.entries(sub.charMap || {})) {
        const g = Number(gid)
        if (!byGid.has(g)) byGid.set(g, Number(code))
      }
      const entries = [...byGid.entries()].sort((a, b) => a[0] - b[0])
      let cmap = '/CIDInit /ProcSet findresource begin\n12 dict begin\nbegincmap\n'
      cmap += '/CIDSystemInfo << /Registry (Adobe) /Ordering (UCS) /Supplement 0 >> def\n'
      cmap += '/CMapName /ZupuCustom-UTF16 def\n/CMapType 2 def\n'
      cmap += '1 begincodespacerange\n<0000> <FFFF>\nendcodespacerange\n'
      for (let i = 0; i < entries.length; i += 100) {
        const chunk = entries.slice(i, i + 100)
        cmap += `${chunk.length} beginbfchar\n`
        for (const [g, cp] of chunk) cmap += `<${g.toString(16).padStart(4, '0').toUpperCase()}> <${utf16Hex(cp)}>\n`
        cmap += 'endbfchar\n'
      }
      cmap += 'endcmap\nCMapName currentdict /CMap defineresource pop\nend\nend\n'
      const toUniId = await pdf.addStream('', asciiBytes(cmap), { compress: true })
      const id = pdf.addDict(`<< /Type /Font /Subtype /Type0 /BaseFont /ZupuCustom /Encoding /Identity-H /DescendantFonts [${cidId} 0 R] /ToUnicode ${toUniId} 0 R >>`)
      customPdf = { name: 'F' + (++fontSeq), id, base: 'ZupuCustom' }
      fontEntries.push([customPdf.name, customPdf.id])
      return customPdf
    })()
    return customPdfPromise
  }

  const getGs = (ca, CA) => {
    ca = clamp01(ca); CA = clamp01(CA)
    if (Math.abs(ca - 1) < 0.0005) ca = 1
    if (Math.abs(CA - 1) < 0.0005) CA = 1
    const key = ca + '|' + CA
    if (gsMap.has(key)) return gsMap.get(key)
    const name = 'GS' + (++gsSeq)
    gsMap.set(key, name)
    gsEntries.push([name, `<< /Type /ExtGState /ca ${nfmt(ca, 4)} /CA ${nfmt(CA, 4)} >>`])
    return name
  }
  const addShading = (sh) => {
    if (!sh || sh.solid) return null
    const key = sh.dict
    if (shadeMap.has(key)) return shadeMap.get(key)
    const name = 'Sh' + (++shadeSeq)
    shadeMap.set(key, name)
    shadeEntries.push([name, sh.dict])
    return name
  }
  const ensureImageRef = async (href, prepared) => {
    if (imageRefs.has(href)) return imageRefs.get(href)
    const name = 'Im' + (++imgSeq)
    let id
    if (prepared.kind === 'rgba') {
      // 带透明度的头像：RGB + SMask（无损，保留透明区域）
      const smaskId = await pdf.addStream(
        `/Type /XObject /Subtype /Image /Width ${prepared.width} /Height ${prepared.height} /ColorSpace /DeviceGray /BitsPerComponent 8`,
        prepared.alpha, { compress: true })
      id = await pdf.addStream(
        `/Type /XObject /Subtype /Image /Width ${prepared.width} /Height ${prepared.height} /ColorSpace /DeviceRGB /BitsPerComponent 8 /SMask ${smaskId} 0 R`,
        prepared.rgb, { compress: true })
    } else {
      id = pdf.add({ dict: `/Type /XObject /Subtype /Image /Width ${prepared.width} /Height ${prepared.height} /ColorSpace /DeviceRGB /BitsPerComponent 8 /Filter /DCTDecode`, data: prepared.bytes })
    }
    const item = { name, id, width: prepared.width, height: prepared.height }
    imageRefs.set(href, item); xobjEntries.push([name, id])
    return item
  }

  // 文字基线偏移（dominant-baseline 等）：浏览器 getStartPositionOfChar 不含这个偏移，
  // 用同字体的临时 text 实测「实际基线 bbox 顶 − alphabetic 基线 bbox 顶」→ 偏移量。
  const baselineShift = (owner, textEl, cs) => {
    const db = cs.dominantBaseline || 'auto'
    const ab = cs.alignmentBaseline || 'auto'
    const simple = (v) => !v || v === 'auto' || v === 'baseline' || v === 'alphabetic' || v === 'before-edge' || v === 'text-before-edge'
    if (simple(db) && simple(ab)) return 0
    const key = [cs.fontFamily, cs.fontSize, cs.fontWeight, cs.fontStyle, db, ab, cs.letterSpacing, cs.wordSpacing].join('|')
    if (baselineCache.has(key)) return baselineCache.get(key)
    let shift = 0
    try {
      const parent = (textEl && textEl.parentNode) || (owner && owner.parentNode)
      if (parent) {
        const probe = textEl.cloneNode(false)
        probe.removeAttribute('transform')
        probe.removeAttribute('dx'); probe.removeAttribute('dy')
        probe.removeAttribute('textLength'); probe.removeAttribute('lengthAdjust')
        probe.setAttribute('x', '0'); probe.setAttribute('y', '0')
        probe.textContent = '字'
        probe.style.fontFamily = cs.fontFamily
        probe.style.fontSize = cs.fontSize
        probe.style.fontWeight = cs.fontWeight
        probe.style.fontStyle = cs.fontStyle
        probe.style.letterSpacing = cs.letterSpacing
        probe.style.wordSpacing = cs.wordSpacing
        probe.style.whiteSpace = 'pre'
        probe.style.dominantBaseline = db
        probe.style.alignmentBaseline = ab
        parent.appendChild(probe)
        const y1 = probe.getBBox().y
        probe.style.dominantBaseline = 'alphabetic'
        probe.style.alignmentBaseline = 'alphabetic'
        const y0 = probe.getBBox().y
        parent.removeChild(probe)
        shift = y1 - y0
      }
    } catch (e) { shift = 0 }
    if (!Number.isFinite(shift)) shift = 0
    baselineCache.set(key, shift)
    return shift
  }

  const textOwnerCache = new Map()
  const ownerInfo = (owner) => {
    if (textOwnerCache.has(owner)) return textOwnerCache.get(owner)
    const cs = getStyle(owner) || {}
    let op = 1
    let el = owner
    while (el) {
      const t = tagOf(el)
      if (t === 'text') break
      op *= parseOpacity((getStyle(el) || {}).opacity, 1)
      el = el.parentElement
    }
    const info = { cs, opacity: op }
    textOwnerCache.set(owner, info)
    return info
  }

  const renderText = async (textEl, alphaBefore) => {
    const csText = getStyle(textEl)
    if (!csText) return
    const textAlpha = alphaBefore * parseOpacity(csText.opacity, 1)
    if (!(textAlpha > 0)) return
    const chars = collectTextChars(textEl)
    let n = 0
    try { n = textEl.getNumberOfChars() } catch (e) { n = chars.length }
    const count = Math.min(chars.length, n)
    if (count === 0) return
    const tr = textEl.getAttribute('transform')
    if (tr) { ops.push('q'); ops.push(matCm(parseTransform(tr))) }
    for (let i = 0; i < count; i++) {
      const chObj = chars[i]
      const ch = chObj.ch
      if (isBlankChar(ch)) continue
      const cp = ch.codePointAt(0)
      if (!Number.isFinite(cp)) continue
      const owner = chObj.el || textEl
      const { cs, opacity: ownerOp } = ownerInfo(owner)
      if (!isDisplayed(owner)) continue
      const fillStr = cs.fill
      if (!fillStr || fillStr === 'none') continue
      let fillCol = null
      if (gradientForUrl(fillStr)) {
        // 文字渐变极少见：取第一个 stop 的纯色，保证仍是矢量文字
        const gid = gradientForUrl(fillStr)
        const gEl = gid ? (srcSvg.ownerDocument.getElementById(gid) || document.getElementById(gid)) : null
        const stops = gEl ? collectGradientStops(gEl) : null
        fillCol = stops && stops[0] ? stops[0].color : { r: 0, g: 0, b: 0, a: 1 }
      } else {
        fillCol = parseColor(fillStr)
      }
      if (!fillCol) continue
      const fillOp = parseOpacity(cs.fillOpacity, 1)
      const fillAlpha = textAlpha * ownerOp * fillOp * (fillCol.a != null ? fillCol.a : 1)
      if (!(fillAlpha > 0)) continue
      const strokeStr = cs.stroke
      let strokeCol = null
      let strokeW = parsePx(cs.strokeWidth)
      if (strokeStr && strokeStr !== 'none' && strokeW > 0) {
        strokeCol = gradientForUrl(strokeStr) ? null : parseColor(strokeStr)
      }
      const strokeOp = parseOpacity(cs.strokeOpacity, 1)
      const strokeAlpha = strokeCol ? textAlpha * ownerOp * strokeOp * (strokeCol.a != null ? strokeCol.a : 1) : 0
      if (strokeCol && !(strokeAlpha > 0)) strokeCol = null
      if (strokeCol && strokeAlpha > 0.9999) {
        // 仍需设置 gs（可能 ca 与 CA 不同）
      }
      const gsName = getGs(fillAlpha, strokeCol ? strokeAlpha : fillAlpha)
      ops.push(`/${gsName} gs`)
      ops.push(rgbOps(fillCol, false))
      if (strokeCol) { ops.push(rgbOps(strokeCol, true)); ops.push(`${nfmt(strokeW)} w`) }

      const fontSize = parsePx(cs.fontSize) || 12
      const weight = (() => {
        const w = String(cs.fontWeight || '').toLowerCase()
        if (w === 'bold' || w === 'bolder') return 700
        if (w === 'normal' || w === 'lighter') return 400
        const v = parseInt(w, 10)
        return Number.isFinite(v) ? v : 400
      })()
      const style = cs.fontStyle || 'normal'
      const family = cs.fontFamily || ''
      let fRes = null
      let encoded = null
      if (customFont && familyHasCustom(family) && customFont.sub.charMap && customFont.sub.charMap[cp] != null) {
        fRes = await ensureCustomPdf()
        if (fRes) encoded = (customFont.sub.charMap[cp]).toString(16).padStart(4, '0').toUpperCase()
      }
      if (!fRes) {
        const wc = winAnsiCode(cp)
        if (wc != null) {
          fRes = ensureType1(type1Base(family, weight, style))
          encoded = wc.toString(16).padStart(2, '0').toUpperCase()
        } else {
          fRes = ensureCjk(cjkBase(family))
          encoded = utf16Hex(cp)
        }
      }
      let p
      try { p = textEl.getStartPositionOfChar(i) } catch (e) { continue }
      let rot = 0
      try { rot = textEl.getRotationOfChar(i) || 0 } catch (e) { rot = 0 }
      const shift = baselineShift(owner, textEl, cs)
      const rad = rot * Math.PI / 180
      const co = Math.cos(rad), si = Math.sin(rad)
      const px = p.x, py = p.y + shift
      ops.push('BT')
      ops.push(`/${fRes.name} ${nfmt(fontSize)} Tf`)
      ops.push(strokeCol ? '2 Tr' : '0 Tr')
      if (strokeCol) ops.push(`[] 0 d 0 J 0 j ${nfmt(strokeW)} w`)
      ops.push(`${nfmt(co, 5)} ${nfmt(si, 5)} ${nfmt(si, 5)} ${nfmt(-co, 5)} ${nfmt(px, 3)} ${nfmt(py, 3)} Tm`)
      ops.push(`<${encoded}> Tj`)
      ops.push('ET')
    }
    if (tr) ops.push('Q')
  }

  const renderShape = (el, cs, alphaBefore) => {
    const tag = tagOf(el)
    const alpha = alphaBefore * parseOpacity(cs.opacity, 1)
    if (!(alpha > 0)) return
    let path = ''
    if (tag === 'rect') {
      const x = parsePx(el.getAttribute('x')), y = parsePx(el.getAttribute('y'))
      const w = parsePx(el.getAttribute('width')), h = parsePx(el.getAttribute('height'))
      let rx = parsePx(el.getAttribute('rx')); let ry = parsePx(el.getAttribute('ry'))
      if (!(rx > 0)) rx = 0; if (!(ry > 0)) ry = 0
      if (rx > 0 && !(ry > 0)) ry = rx
      if (ry > 0 && !(rx > 0)) rx = ry
      path = rectPath(x, y, w, h, rx, ry)
    } else if (tag === 'circle') {
      path = ellipsePath(parsePx(el.getAttribute('cx')), parsePx(el.getAttribute('cy')), parsePx(el.getAttribute('r')), parsePx(el.getAttribute('r')))
    } else if (tag === 'ellipse') {
      path = ellipsePath(parsePx(el.getAttribute('cx')), parsePx(el.getAttribute('cy')), parsePx(el.getAttribute('rx')), parsePx(el.getAttribute('ry')))
    } else if (tag === 'line') {
      const x1 = parsePx(el.getAttribute('x1')), y1 = parsePx(el.getAttribute('y1'))
      const x2 = parsePx(el.getAttribute('x2')), y2 = parsePx(el.getAttribute('y2'))
      path = `${nfmt(x1)} ${nfmt(y1)} m ${nfmt(x2)} ${nfmt(y2)} l`
    } else if (tag === 'polyline' || tag === 'polygon') {
      const nums = (String(el.getAttribute('points') || '').match(/[-+]?(?:\d*\.\d+|\d+\.?)(?:[eE][-+]?\d+)?/g) || []).map(Number)
      if (nums.length >= 4) {
        const parts = []
        for (let i = 0; i + 1 < nums.length; i += 2) parts.push(`${nfmt(nums[i])} ${nfmt(nums[i + 1])} ${i === 0 ? 'm' : 'l'}`)
        if (tag === 'polygon') parts.push('h')
        path = parts.join(' ')
      }
    } else if (tag === 'path') {
      path = pathDToPdf(el.getAttribute('d'))
    }
    if (!path) return
    const fillNone = !cs.fill || cs.fill === 'none'
    const strokeNone = !cs.stroke || cs.stroke === 'none'
    const sw = parsePx(cs.strokeWidth)
    const hasStroke = !strokeNone && sw > 0
    const evenodd = /evenodd/i.test(cs.fillRule || '')
    let fillCol = null
    let fillGrad = null
    if (!fillNone) {
      const gid = gradientForUrl(cs.fill)
      if (gid) {
        const gEl = srcSvg.ownerDocument.getElementById(gid) || document.getElementById(gid)
        if (gEl && tagOf(gEl) === 'lineargradient') {
          let bb
          try { bb = el.getBBox() } catch (e) { bb = { x: 0, y: 0, width: 1, height: 1 } }
          // 渐变坐标定义在引用元素的用户空间；这里的路径已由外层 cm 变换，所以 localMat 恒等
          fillGrad = buildShadingDict(gEl, bb, matIdentity())
        } else if (gEl) {
          const stops = collectGradientStops(gEl)
          fillCol = stops && stops[Math.floor(stops.length / 2)] ? stops[Math.floor(stops.length / 2)].color : { r: 0, g: 0, b: 0, a: 1 }
        } else {
          fillCol = { r: 0, g: 0, b: 0, a: 1 }
        }
      } else {
        fillCol = parseColor(cs.fill)
      }
    }
    if (fillGrad && fillGrad.solid) { fillCol = fillGrad.solid; fillGrad = null }
    const hasFill = !fillNone && (!!fillGrad || !!fillCol)
    if (!hasFill && !hasStroke) return
    const fillOp = parseOpacity(cs.fillOpacity, 1)
    const strokeOp = parseOpacity(cs.strokeOpacity, 1)
    const fillAlpha = hasFill ? alpha * fillOp * ((!fillGrad && fillCol && fillCol.a != null) ? fillCol.a : 1) : 0
    let strokeCol = null
    let strokeAlpha = 0
    if (hasStroke) {
      strokeCol = gradientForUrl(cs.stroke) ? null : parseColor(cs.stroke)
      if (strokeCol) strokeAlpha = alpha * strokeOp * (strokeCol.a != null ? strokeCol.a : 1)
      if (!strokeCol || !(strokeAlpha > 0)) {
        // 渐变描边/透明描边：不支持颜色渐变描边，退回不描边
        strokeCol = null
      }
    }
    if (hasFill && !(fillAlpha > 0)) { /* 透明填充等同不填充 */ }
    const finalFill = hasFill && fillAlpha > 0
    const finalStroke = !!strokeCol && hasStroke
    if (!finalFill && !finalStroke) return
    const gsName = getGs(finalFill ? fillAlpha : 1, finalStroke ? strokeAlpha : 1)
    ops.push(`/${gsName} gs`)
    if (finalFill) ops.push(rgbOps(fillCol && !fillGrad ? fillCol : (fillGrad ? { r: 0, g: 0, b: 0 } : { r: 0, g: 0, b: 0 }), false))
    if (finalStroke) {
      ops.push(rgbOps(strokeCol, true))
      ops.push(`${nfmt(sw)} w`)
      const cap = { butt: 0, round: 1, square: 2 }[cs.strokeLinecap] ?? 0
      const join = { miter: 0, round: 1, bevel: 2 }[cs.strokeLinejoin] ?? 0
      ops.push(`${cap} J ${join} j ${nfmt(parseOpacity(cs.strokeMiterlimit, 4))} M`)
      let dash = []
      const da = cs.strokeDasharray
      if (da && da !== 'none' && da !== '') {
        dash = (String(da).match(/[-+]?(?:\d*\.\d+|\d+\.?)(?:[eE][-+]?\d+)?/g) || []).map(Number).filter(n => Number.isFinite(n) && n >= 0)
      }
      ops.push(`[${dash.map(n => nfmt(n)).join(' ')}] ${nfmt(parsePx(cs.strokeDashoffset))} d`)
    }
    if (fillGrad) {
      const shName = addShading(fillGrad)
      if (shName) {
        ops.push('q')
        ops.push(path)
        ops.push(evenodd ? 'W* n' : 'W n')
        ops.push(`/${shName} sh`)
        ops.push('Q')
        if (finalStroke) { ops.push(path); ops.push('S') }
      } else if (finalStroke) { ops.push(path); ops.push('S') }
    } else if (finalFill && finalStroke) {
      ops.push(path); ops.push(evenodd ? 'B*' : 'B')
    } else if (finalFill) {
      ops.push(path); ops.push(evenodd ? 'f*' : 'f')
    } else if (finalStroke) {
      ops.push(path); ops.push('S')
    }
  }

  const renderImage = async (el, cs, alphaBefore) => {
    const alpha = alphaBefore * parseOpacity(cs.opacity, 1)
    if (!(alpha > 0)) return
    const href = el.getAttribute('href') || el.getAttribute('xlink:href') || ''
    if (!href) return
    const prepared = preparedImages.get(href)
    if (!prepared) return
    const imgRef = await ensureImageRef(href, prepared)
    const x = parsePx(el.getAttribute('x') || 0)
    const y = parsePx(el.getAttribute('y') || 0)
    const w = parsePx(el.getAttribute('width')) || prepared.width
    const h = parsePx(el.getAttribute('height')) || prepared.height
    if (!(w > 0) || !(h > 0)) return
    const par = String(el.getAttribute('preserveAspectRatio') || 'xMidYMid meet').trim().split(/\s+/)
    let align = par[0] || 'xMidYMid'
    let meetOrSlice = par[1] || 'meet'
    if (align === 'defer') { align = par[1] || 'xMidYMid'; meetOrSlice = par[2] || 'meet' }
    let dx = x, dy = y, dw = w, dh = h
    let slice = false
    if (align !== 'none') {
      const sx = w / prepared.width, sy = h / prepared.height
      const s = meetOrSlice === 'slice' ? Math.max(sx, sy) : Math.min(sx, sy)
      dw = prepared.width * s; dh = prepared.height * s
      if (align.startsWith('xMid')) dx = x + (w - dw) / 2
      else if (align.startsWith('xMax')) dx = x + w - dw
      if (align.includes('YMid')) dy = y + (h - dh) / 2
      else if (align.includes('YMax')) dy = y + h - dh
      slice = meetOrSlice === 'slice'
    }
    ops.push('q')
    if (slice) ops.push(`${nfmt(x)} ${nfmt(y)} ${nfmt(w)} ${nfmt(h)} re W n`)
    ops.push(`/${getGs(alpha, alpha)} gs`)
    // SVG y 向下；图片 XObject 在单位正方形里 y 向上，所以在当前（y 向下）坐标系里
    // 用负高把它翻正（见文件顶部注释）。
    ops.push(`${nfmt(dw)} 0 0 ${nfmt(-dh)} ${nfmt(dx)} ${nfmt(dy + dh)} cm`)
    ops.push(`/${imgRef.name} Do`)
    ops.push('Q')
  }

  const getClipId = (cs) => {
    const cp = cs && cs.clipPath
    if (!cp || cp === 'none') return ''
    const m = /url\(\s*["']?([^"')]+)["']?\s*\)/.exec(cp)
    if (!m) return ''
    const raw = m[1]
    const hash = raw.lastIndexOf('#')
    return hash >= 0 ? raw.slice(hash + 1) : raw
  }
  const emitClip = (clipEl, cs) => {
    if (!clipEl) return false
    const rules = []
    let any = false
    for (const child of clipEl.children || []) {
      const t = tagOf(child)
      let p = ''
      if (t === 'rect') {
        const x = parsePx(child.getAttribute('x')), y = parsePx(child.getAttribute('y'))
        const w = parsePx(child.getAttribute('width')), h = parsePx(child.getAttribute('height'))
        let rx = parsePx(child.getAttribute('rx')), ry = parsePx(child.getAttribute('ry'))
        if (!(rx > 0)) rx = 0; if (!(ry > 0)) ry = 0
        p = rectPath(x, y, w, h, rx, ry)
      } else if (t === 'circle') {
        p = ellipsePath(parsePx(child.getAttribute('cx')), parsePx(child.getAttribute('cy')), parsePx(child.getAttribute('r')), parsePx(child.getAttribute('r')))
      } else if (t === 'ellipse') {
        p = ellipsePath(parsePx(child.getAttribute('cx')), parsePx(child.getAttribute('cy')), parsePx(child.getAttribute('rx')), parsePx(child.getAttribute('ry')))
      } else if (t === 'path') {
        p = pathDToPdf(child.getAttribute('d'))
      } else if (t === 'polygon' || t === 'polyline') {
        const nums = (String(child.getAttribute('points') || '').match(/[-+]?(?:\d*\.\d+|\d+\.?)(?:[eE][-+]?\d+)?/g) || []).map(Number)
        if (nums.length >= 4) {
          const parts = []
          for (let i = 0; i + 1 < nums.length; i += 2) parts.push(`${nfmt(nums[i])} ${nfmt(nums[i + 1])} ${i === 0 ? 'm' : 'l'}`)
          if (t === 'polygon') parts.push('h')
          p = parts.join(' ')
        }
      }
      if (p) { rules.push(p); any = true }
    }
    if (!any) return false
    ops.push(rules.join(' '))
    ops.push(/evenodd/i.test(cs && cs.clipRule || '') ? 'W* n' : 'W n')
    return true
  }

  // 递归渲染
  const renderNode = async (el, alphaBefore) => {
    const tag = tagOf(el)
    if (SKIP_TAGS.has(tag)) return
    const cs = getStyle(el)
    if (!cs) return
    if (cs.display === 'none') return
    if (parseOpacity(cs.opacity, 1) <= 0) return
    if (tag === 'text') {
      await renderText(el, alphaBefore)
      return
    }
    if (tag === 'tspan') return
    if (tag === 'image') {
      const tr = el.getAttribute('transform')
      const clipId = getClipId(cs)
      const needScope = !!tr || !!clipId
      if (needScope) {
        ops.push('q')
        if (tr) ops.push(matCm(parseTransform(tr)))
        if (clipId) {
          const clipEl = srcSvg.ownerDocument.getElementById(clipId) || document.getElementById(clipId)
          if (clipEl) emitClip(clipEl, cs)
        }
      }
      await renderImage(el, cs, alphaBefore)
      if (needScope) ops.push('Q')
      return
    }
    if (tag === 'rect' || tag === 'circle' || tag === 'ellipse' || tag === 'line' || tag === 'polyline' || tag === 'polygon' || tag === 'path') {
      const tr = el.getAttribute('transform')
      const clipId = getClipId(cs)
      const needScope = !!tr || !!clipId
      if (needScope) {
        ops.push('q')
        if (tr) ops.push(matCm(parseTransform(tr)))
        if (clipId) {
          const clipEl = srcSvg.ownerDocument.getElementById(clipId) || document.getElementById(clipId)
          if (clipEl) emitClip(clipEl, cs)
        }
      }
      renderShape(el, cs, alphaBefore)
      if (needScope) ops.push('Q')
      return
    }
    if (tag === 'use') {
      // 这些视图未使用 <use>；保留一个基本实现以防以后出现
      const href = el.getAttribute('href') || el.getAttribute('xlink:href') || ''
      const id = href.startsWith('#') ? href.slice(1) : ''
      const target = id ? document.getElementById(id) : null
      const x = parsePx(el.getAttribute('x')), y = parsePx(el.getAttribute('y'))
      const tr = el.getAttribute('transform')
      ops.push('q')
      if (tr) ops.push(matCm(parseTransform(tr)))
      if (x || y) ops.push(matCm({ a: 1, b: 0, c: 0, d: 1, e: x, f: y }))
      if (target) {
        // 复制一份渲染（不修改原 DOM）
        const clone = target.cloneNode(true)
        // 用临时容器插入到同一父节点，读取计算样式
        const temp = document.createElementNS('http://www.w3.org/2000/svg', 'g')
        temp.appendChild(clone)
        el.parentNode.appendChild(temp)
        try { await renderNode(clone, alphaBefore * parseOpacity(cs.opacity, 1)) } finally { el.parentNode.removeChild(temp) }
      }
      ops.push('Q')
      return
    }
    if (tag === 'svg' || tag === 'a' || tag === 'switch' || tag === 'g') {
      const tr = el.getAttribute('transform')
      const clipId = getClipId(cs)
      const needScope = !!tr || !!clipId || tag === 'a' || tag === 'switch'
      const alpha = alphaBefore * parseOpacity(cs.opacity, 1)
      if (needScope) {
        ops.push('q')
        if (tr) ops.push(matCm(parseTransform(tr)))
        if (clipId) {
          const clipEl = srcSvg.ownerDocument.getElementById(clipId) || document.getElementById(clipId)
          if (clipEl) emitClip(clipEl, cs)
        }
      }
      for (const child of el.children || []) await renderNode(child, alpha)
      if (needScope) ops.push('Q')
      return
    }
    // 其它未知元素：若含子元素继续遍历，否则跳过
    if (el.children && el.children.length) {
      const alpha = alphaBefore * parseOpacity(cs.opacity, 1)
      for (const child of el.children) await renderNode(child, alpha)
    }
  }

  // 水印（与 watermarkSvgFragment 同口径；正常正式版 level=0 不会出现）
  const renderWatermark = () => {
    if (!(wmLevel > 0)) return
    const cfg = { 1: { opacity: 0.45, gap: 400, font: 24 }, 2: { opacity: 0.75, gap: 240, font: 24 }, 3: { opacity: 1.0, gap: 150, font: 24 } }[wmLevel] || { opacity: 0.45, gap: 400, font: 24 }
    const family = 'sans-serif'
    // 水印文字按逐字定位；水印为试用期覆盖层，统一用标准 CJK 字体（正文的自定义字体不受影响）
    const charList = Array.from(wmText)
    const run = []
    for (const ch of charList) {
      const cp = ch.codePointAt(0)
      const f = ensureCjk(cjkBase(family))
      run.push({ f, enc: utf16Hex(cp) })
    }
    const total = charList.length * cfg.font
    const alpha = cfg.opacity
    const fill = parseColor('#333333')
    const gap = cfg.gap
    const x0 = Math.floor(box.x / gap) * gap - gap
    const y0 = Math.floor(box.y / gap) * gap - gap
    const x1 = box.x + box.w + gap
    const y1 = box.y + box.h + gap
    for (let y = y0; y <= y1; y += gap) {
      for (let x = x0; x <= x1; x += gap) {
        ops.push('q')
        // SVG rotate(-28) 绕原点
        const rad = -28 * Math.PI / 180
        const ca = Math.cos(rad), sa = Math.sin(rad)
        ops.push(matCm({ a: ca, b: sa, c: -sa, d: ca, e: x, f: y }))
        ops.push(`/${getGs(alpha, alpha)} gs`)
        ops.push(rgbOps(fill, false))
        let cursor = -total / 2
        for (let i = 0; i < charList.length; i++) {
          const { f, enc } = run[i]
          const px = cursor
          const py = cfg.font * 0.35
          ops.push('BT')
          ops.push(`/${f.name} ${nfmt(cfg.font)} Tf`)
          ops.push(`1 0 0 -1 ${nfmt(px)} ${nfmt(py)} Tm`)
          ops.push(`<${enc}> Tj`)
          ops.push('ET')
          cursor += cfg.font
        }
        ops.push('Q')
      }
    }
  }

  // 生成内容流
  ops.push(`${nfmt(bgCol.r)} ${nfmt(bgCol.g)} ${nfmt(bgCol.b)} rg 0 0 ${nfmt(pageW)} ${nfmt(pageH)} re f`)
  ops.push('q')
  ops.push(`${nfmt(sceneScale, 5)} 0 0 ${nfmt(-sceneScale, 5)} ${nfmt(-box.x * sceneScale, 3)} ${nfmt(pageH + box.y * sceneScale, 3)} cm`)
  for (const child of contentRoot.children || []) await renderNode(child, 1)
  renderWatermark()
  ops.push('Q')
  const contentId = await pdf.addStream('', asciiBytes(ops.join('\n')), { compress: true })

  // 资源
  const resParts = []
  if (fontEntries.length) resParts.push(`/Font << ${fontEntries.map(([n, id]) => `/${n} ${id} 0 R`).join(' ')} >>`)
  if (xobjEntries.length) resParts.push(`/XObject << ${xobjEntries.map(([n, id]) => `/${n} ${id} 0 R`).join(' ')} >>`)
  if (gsEntries.length) resParts.push(`/ExtGState << ${gsEntries.map(([n, d]) => `/${n} ${d}`).join(' ')} >>`)
  if (shadeEntries.length) resParts.push(`/Shading << ${shadeEntries.map(([n, d]) => `/${n} ${d}`).join(' ')} >>`)
  const resources = `<< ${resParts.join(' ')} >>`
  pdf.put(pageId, { dict: `<< /Type /Page /Parent ${pagesId} 0 R /MediaBox [0 0 ${nfmt(pageW)} ${nfmt(pageH)}] /Resources ${resources} /Contents ${contentId} 0 R >>` })
  pdf.put(pagesId, { dict: `<< /Type /Pages /Kids [${pageId} 0 R] /Count 1 >>` })
  pdf.put(catalogId, { dict: `<< /Type /Catalog /Pages ${pagesId} 0 R >>` })
  const bytes = await pdf.build({ rootId: catalogId, title: filename || '世系图' })
  if (!bytes || !bytes.length) throw new Error('生成 PDF 失败（空文件）')
  // 下载
  const blob = new Blob([bytes], { type: 'application/pdf' })
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = filename
  document.body.appendChild(a)
  a.click()
  a.remove()
  setTimeout(() => URL.revokeObjectURL(url), 30000)
  const scalePct = pageScale * 100
  const result = {
    pageW, pageH, origWpt, origHpt, contentW: box.w, contentH: box.h,
    pageScale, scalePct: Math.round(scalePct * 100) / 100, scaled: pageScale < 1 - 1e-9,
    embeddedFont: !!customPdf,
    fontLabel: customFont ? customFont.label : '',
    pageCount: 1, bytes: bytes.length
  }
  try { window.__zupuInfinitePdfInfo = result } catch (e) { /* ignore */ }
  return result
}

export function infiniteCanvasPdfMessage(r) {
  const pt = (v) => {
    const n = Math.round(v * 10) / 10
    return String(n)
  }
  const px = (v) => String(Math.round(v))
  let s = `已导出无限画布 PDF（1 页 · 页面 ${pt(r.pageW)}×${pt(r.pageH)}pt · 内容 ${px(r.contentW)}×${px(r.contentH)}px · 矢量`
  if (r.scaled) s += ` · 内容超 14400pt 上限，已按上限缩放 ${String(r.scalePct).replace(/\.0+$/, '')}%`
  if (r.embeddedFont) s += ` · 已内嵌字体${r.fontLabel ? '「' + r.fontLabel + '」' : ''}`
  s += '）'
  return s
}

// ===== 图片准备（转 JPEG，保留透明度为白底） =====
async function prepareImage(href) {
  const resp = await fetch(href, { credentials: 'include', headers: authHeaders() })
  if (!resp.ok) throw new Error('HTTP ' + resp.status)
  const blob = await resp.blob()
  const url = URL.createObjectURL(blob)
  try {
    const img = await new Promise((resolve, reject) => {
      const im = new Image()
      im.onload = () => resolve(im)
      im.onerror = () => reject(new Error('图片解码失败'))
      im.src = url
    })
    const w = img.naturalWidth || img.width
    const h = img.naturalHeight || img.height
    if (!(w > 0) || !(h > 0)) throw new Error('图片尺寸异常')
    const canvas = document.createElement('canvas')
    canvas.width = w; canvas.height = h
    const ctx = canvas.getContext('2d')
    if (!ctx) throw new Error('无法创建 canvas')
    // 不先铺白底：先看原图有没有透明像素；没有透明度才走 JPEG（体积小），
    // 有透明度则走 RGB + SMask（无损保留透明区域）。
    ctx.clearRect(0, 0, w, h)
    ctx.drawImage(img, 0, 0, w, h)
    let hasAlpha = false
    let pixels = null
    try {
      pixels = ctx.getImageData(0, 0, w, h).data
      for (let i = 3; i < pixels.length; i += 4) {
        if (pixels[i] < 250) { hasAlpha = true; break }
      }
    } catch (e) {
      // 跨域图片会污染 canvas，退化为直接转 JPEG（此时没有透明度信息）
      hasAlpha = false
    }
    if (hasAlpha && pixels) {
      const n = w * h
      const rgb = new Uint8Array(n * 3)
      const alpha = new Uint8Array(n)
      for (let i = 0, p = 0, q = 0; i < n; i++, p += 4, q += 3) {
        rgb[q] = pixels[p]; rgb[q + 1] = pixels[p + 1]; rgb[q + 2] = pixels[p + 2]
        alpha[i] = pixels[p + 3]
      }
      return { kind: 'rgba', rgb, alpha, width: w, height: h }
    }
    if (!pixels) {
      // canvas 被污染无法 getImageData：补白底后再转 JPEG
      ctx.globalCompositeOperation = 'destination-over'
      ctx.fillStyle = '#ffffff'
      ctx.fillRect(0, 0, w, h)
      ctx.globalCompositeOperation = 'source-over'
    }
    const outBlob = await new Promise((resolve, reject) => {
      canvas.toBlob(b => b ? resolve(b) : reject(new Error('图片转 JPEG 失败')), 'image/jpeg', 0.95)
    })
    const bytes = new Uint8Array(await outBlob.arrayBuffer())
    return { kind: 'jpeg', bytes, width: w, height: h }
  } finally {
    URL.revokeObjectURL(url)
  }
}
