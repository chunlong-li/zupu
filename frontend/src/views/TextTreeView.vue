<template>
  <div class="text-tree-page">
    <div class="toolbar">
      <span class="title">纯文字世系图</span>
      <el-checkbox v-model="showGenLabel" label="世代/字辈" size="small" />
      <el-button size="small" @click="zoomIn">放大</el-button>
      <el-button size="small" @click="zoomOut">缩小</el-button>
      <el-button size="small" @click="zoomReset">复位</el-button>
      <el-dropdown size="small" trigger="click" @command="doExport">
        <el-button size="small">导出<el-icon class="el-icon--right"><arrow-down /></el-icon></el-button>
        <template #dropdown>
          <el-dropdown-menu>
            <el-dropdown-item command="png">🖼️ PNG（高清 2×）</el-dropdown-item>
            <el-dropdown-item command="svg">📐 SVG（矢量图）</el-dropdown-item>
            <el-dropdown-item command="pdf" divided>🖨️ PDF（打印用）</el-dropdown-item>
            <el-dropdown-item command="long">📜 长页（整幅 SVG，不分页）</el-dropdown-item>
          </el-dropdown-menu>
        </template>
      </el-dropdown>
      <span class="hint">纯文字 + 直角连线 · 姓名竖排 · 排行/标注在名字左侧</span>
    </div>
    <div ref="wrapRef" class="canvas-wrap"
         @wheel.prevent="onWheel"
         @mousedown="onDown" @mousemove="onMove" @mouseup="onUp" @mouseleave="onUp"
         @dblclick="zoomReset"
         @touchstart.passive="onTouchStart" @touchmove="onTouchMove" @touchend="onTouchEnd">
      <div class="stage" :style="stageStyle">
      <svg :width="width * zoom" :height="height * zoom" :viewBox="`0 0 ${width} ${height}`">
        <g v-for="(n, i) in visibleNodes" :key="n.id">
          <!-- 排行：竖排（行/一 各占一行），中文数字 -->
          <text v-for="(ch, ri) in n.rankChars" :key="'r' + ri" :x="n.x - 16" :y="n.top + 14 + ri * 15"
                text-anchor="middle" font-size="12" fill="#8a7f6d">{{ ch }}</text>
          <!-- 出继 / 入继 / 收养 / 失考 / 无嗣：竖排，按短语分列（两种失考各占一列） -->
          <g v-for="(col, ci) in n.markCols" :key="'mc' + ci">
            <text v-for="(ch, mi) in col" :key="mi" :x="n.x - 32 - ci * 14" :y="n.top + 14 + mi * 14"
                  text-anchor="middle" font-size="11" fill="#a08060">{{ ch }}</text>
          </g>
          <!-- 姓名：竖排一字一行 -->
          <text v-for="(ch, ci) in n.chars" :key="ci" :x="n.x" :y="n.top + 14 + ci * 18"
                text-anchor="middle" font-size="15" class="nm" :fill="n.outCopy ? '#8a7f6d' : '#2f2a22'">{{ ch }}</text>
          <!-- 女儿：在排行列下方加「女」 -->
          <text v-if="n.isFemale" :x="n.x - 16" :y="n.top + 14 + n.rankChars.length * 15"
                text-anchor="middle" font-size="12" fill="#8a7f6d">女</text>
          <!-- 配偶：与本人并排（右侧），正配/继配标签在配偶名字的右边 -->
          <g v-for="(sp, si) in n.spouses" :key="'sp' + si">
            <text v-for="(ch, ci) in sp.chars" :key="ci" :x="n.x + 46 + si * 44" :y="n.top + 14 + ci * 16"
                  text-anchor="middle" font-size="13" class="nm" fill="#7a6a52">{{ ch }}</text>
            <text v-for="(ch, ci) in sp.typeChars" :key="'t' + ci" :x="n.x + 60 + si * 44" :y="n.top + 20 + ci * 11"
                  text-anchor="middle" font-size="9" fill="#b9b0a0">{{ ch }}</text>
          </g>
        </g>
        <!-- 连线 -->
        <g>
          <path v-for="(d, i) in visibleLines" :key="'l' + i" :d="d" fill="none" stroke="#6b6152" stroke-width="1.1" />
        </g>
        <!-- 右侧世代标签（可开关） -->
        <g v-if="showGenLabel">
          <text v-for="(g, i) in layout.gens" :key="'g' + i" :x="width - 40" :y="g.y" font-size="11"
                fill="#8a7f6d" text-anchor="start">{{ g.label }}</text>
          <text v-for="(w, i) in layout.words" :key="'w' + i" :x="width - 12" :y="w.y" font-size="11"
                fill="#b9b0a0" text-anchor="start">{{ w.word }}</text>
        </g>
      </svg>
      </div>
    </div>
  </div>
</template>

<script setup>
import { ref, reactive, computed, onMounted, onBeforeUnmount, nextTick } from 'vue'
import api from '../api'
import { memberKnown, lostContactText } from '../utils/memberFlags'
import { adoptInMark, hasZu, zuMark } from '../utils/adoptInfo'
import { spouseMaritalMark } from '../utils/spouseStatus'
import { lineageParentId } from '../utils/lineage'
import { groupChildrenByMother, motherGroupIndex, splitMotherGroups, planExtraLayers, extraMotherLinePlan, staggerSplitChildBars, isFosterLineGroup, linePortX, crossedTextBottom, baseBarMinYForExtras } from '../utils/spouseGroups'
import { ArrowDown } from '@element-plus/icons-vue'

const members = ref([])
const zoom = ref(1)
const showGenLabel = ref(true)
const inferMother = ref(false)   // 無母歸正配（全域設定 mother_default，預設關）

const NAME_LH = 18      // 竖排每字行高
const TOP = 28          // 顶部留白
const ROW_H = 104       // 世代行高
const COL_W = 150       // 每个叶子槽位宽度（含配偶位）
const SIDE = 60         // 左右留白

function fullName(m) {
  return m.name || ((m.surname || '') + (m.given_name || '')) || '（无名）'
}
function rankNum(r) {
  if (r == null) return null
  const s = String(r).trim()
  if (!s) return null
  const m = s.match(/\d+/)
  if (m) return parseInt(m[0], 10)
  const cn = { 一: 1, 二: 2, 三: 3, 四: 4, 五: 5, 六: 6, 七: 7, 八: 8, 九: 9, 十: 10 }
  for (const ch of s.replace(/^(行|第|排行|排)/, '')) if (cn[ch]) return cn[ch]
  return null
}
// 行一 / 行二 …
const CN = ['', '一', '二', '三', '四', '五', '六', '七', '八', '九', '十']
// 1..99 → 中文数字（十一、二十、二十三…）
function cnNum(n) {
  if (n <= 10) return CN[n] || String(n)
  const t = Math.floor(n / 10), r = n % 10
  return (t === 1 ? '十' : CN[t] + '十') + (r ? CN[r] : '')
}
function rankLabel(r) {
  const n = rankNum(r)
  if (!n) return ''
  return '行' + cnNum(n)
}


// ===== 交互：滚轮缩放、双指捏合、拖拽平移、双击复位 =====
const wrapRef = ref(null)
// 内容（SVG）比视口小时浏览器无法把 scrollLeft/Top 变负，画布会贴住左边/上边，缩放到某个体积后
// 鼠标下的点就保不住。这里用虚拟滚动位置 ex/ey（= scrollLeft - shiftX）统一表示视野偏移：
// 能滚的部分放进 scrollLeft/Top，滚不动的差额用 .stage 的 translate 补，内容溢出后再折回 scroll。
// SVG 本身不加 transform，导出（clone SVG）不受影响。
const shiftX = ref(0)
const shiftY = ref(0)
const stageStyle = computed(() => {
  const style = {
    width: `${width.value * zoom.value}px`,
    height: `${height.value * zoom.value}px`
  }
  if (shiftX.value || shiftY.value) style.transform = `translate(${shiftX.value}px, ${shiftY.value}px)`
  return style
})
// ===== 视野内渲染 =====
// 500 人时整张 SVG 有 6 千多节点，一次挂载明显卡；只渲染「可视区 + 四周各留 400px」的节点和连线，
// 滚动/缩放时 rAF 节流重算。SVG 的 width/height 仍是完整尺寸，滚动条长度不变。
const view = reactive({ x: 0, y: 0, w: 1200, h: 800 })
let viewRaf = 0
function syncView() {
  const el = wrapRef.value
  if (!el) return
  view.x = el.scrollLeft - shiftX.value; view.y = el.scrollTop - shiftY.value
  view.w = el.clientWidth; view.h = el.clientHeight
}
function onCanvasScroll() {
  if (viewRaf) return
  viewRaf = requestAnimationFrame(() => { viewRaf = 0; syncView() })
}
function contentSize() {
  return { w: width.value * zoom.value, h: height.value * zoom.value }
}
function maxScroll() {
  const wrap = wrapRef.value
  if (!wrap) return { x: 0, y: 0 }
  const { w, h } = contentSize()
  return { x: Math.max(0, w - wrap.clientWidth), y: Math.max(0, h - wrap.clientHeight) }
}
// 设置虚拟滚动位置：滚动能吸收的写 scrollLeft/Top，剩下（含负数）用 translateX/Y 补差。
function setEffectiveScroll(ex, ey) {
  const wrap = wrapRef.value
  if (!wrap) return
  const max = maxScroll()
  const sx = Math.min(Math.max(ex, 0), max.x)
  const sy = Math.min(Math.max(ey, 0), max.y)
  if (Math.abs(wrap.scrollLeft - sx) > 0.01) wrap.scrollLeft = sx
  if (Math.abs(wrap.scrollTop - sy) > 0.01) wrap.scrollTop = sy
  // 浏览器可能把 scrollLeft/Top 取整（或夹到真实可滚范围），把差额留在 translate 里，保证 ex/ey 精确
  const ax = wrap.scrollLeft, ay = wrap.scrollTop
  const nx = ax - ex, ny = ay - ey
  shiftX.value = Math.abs(nx) < 0.01 ? 0 : nx
  shiftY.value = Math.abs(ny) < 0.01 ? 0 : ny
  syncView()
}
function setZoomOf(nz, clientX, clientY) {
  const wrap = wrapRef.value
  const z = Math.min(3, Math.max(0.3, +nz.toFixed(2)))
  if (!wrap) { zoom.value = z; return }
  if (z === zoom.value) return
  const rect = wrap.getBoundingClientRect()
  // 内容视口左上角（去掉边框），鼠标在视口内的坐标
  const left = rect.left + wrap.clientLeft
  const top = rect.top + wrap.clientTop
  const cx = (clientX == null ? left + wrap.clientWidth / 2 : clientX) - left
  const cy = (clientY == null ? top + wrap.clientHeight / 2 : clientY) - top
  const ratio = z / zoom.value
  const ex = wrap.scrollLeft - shiftX.value
  const ey = wrap.scrollTop - shiftY.value
  const nex = (ex + cx) * ratio - cx
  const ney = (ey + cy) * ratio - cy
  zoom.value = z
  nextTick(() => { setEffectiveScroll(nex, ney) })
}
function onWheel(e) {
  const step = e.deltaY > 0 ? -0.08 : 0.08
  setZoomOf(zoom.value + step, e.clientX, e.clientY)
}
// 缩放按钮：不传坐标 → setZoomOf 以视口中心为焦点
function zoomIn() { setZoomOf(zoom.value + 0.1) }
function zoomOut() { setZoomOf(zoom.value - 0.1) }
function zoomReset() { setZoomOf(1) }
let pinch = null
function onTouchStart(e) {
  if (e.touches.length === 2) {
    const [a, b] = e.touches
    pinch = {
      dist: Math.hypot(a.clientX - b.clientX, a.clientY - b.clientY),
      zoom: zoom.value,
      cx: (a.clientX + b.clientX) / 2,
      cy: (a.clientY + b.clientY) / 2
    }
  }
}
function onTouchMove(e) {
  if (e.touches.length === 2 && pinch) {
    e.preventDefault()
    const [a, b] = e.touches
    const dist = Math.hypot(a.clientX - b.clientX, a.clientY - b.clientY)
    if (pinch.dist > 0) setZoomOf(pinch.zoom * (dist / pinch.dist), pinch.cx, pinch.cy)
  }
}
function onTouchEnd() { pinch = null }
let drag = null
function onDown(e) {
  if (e.button !== 0) return
  const wrap = wrapRef.value
  if (!wrap) return
  const max = maxScroll()
  const ex = wrap.scrollLeft - shiftX.value
  const ey = wrap.scrollTop - shiftY.value
  drag = {
    x: e.clientX, y: e.clientY, ex, ey,
    // 拖动平移仍按既有边界：内容大于视口时可在 [0, max] 内拖，内容小于视口时拖不动；
    // 若缩放补差已把视野放到边界外，则允许从当前位置连续拖回，不跳一下。
    minX: Math.min(0, ex), maxX: Math.max(max.x, ex),
    minY: Math.min(0, ey), maxY: Math.max(max.y, ey)
  }
}
function onMove(e) {
  if (!drag) return
  const wrap = wrapRef.value
  if (!wrap) return
  const ex = Math.min(Math.max(drag.ex - (e.clientX - drag.x), drag.minX), drag.maxX)
  const ey = Math.min(Math.max(drag.ey - (e.clientY - drag.y), drag.minY), drag.maxY)
  setEffectiveScroll(ex, ey)
}
function onUp() { drag = null }


// ===== 导出 =====
function svgMarkup() {
  const svg = wrapRef.value && wrapRef.value.querySelector('svg')
  if (!svg) return ''
  const clone = svg.cloneNode(true)
  clone.setAttribute('xmlns', 'http://www.w3.org/2000/svg')
  // 导出用 100% 尺寸（不受当前缩放影响）
  clone.setAttribute('width', width.value)
  clone.setAttribute('height', height.value)
  clone.setAttribute('viewBox', `0 0 ${width.value} ${height.value}`)
  clone.style.background = '#fff'
  return new XMLSerializer().serializeToString(clone)
}
function downloadBlob(name, blob) {
  const a = document.createElement('a')
  a.href = URL.createObjectURL(blob)
  a.download = name
  a.click()
  setTimeout(() => URL.revokeObjectURL(a.href), 3000)
}
function doExport(cmd) {
  if (cmd === 'long') return exportSvg()   // 长页 = 完整不分页的整幅 SVG
  if (cmd === 'png') return exportPng()
  if (cmd === 'svg') return exportSvg()
  if (cmd === 'pdf') return exportPdf()
}
function exportPdf() {
  const str = svgMarkup()
  if (!str) return
  const w = window.open('', '_blank')
  if (!w) return
  // 注意：SFC 里不能出现字面量 script 标签，拆开拼接
  const sc = '<' + 'script>window.onload=function(){setTimeout(function(){window.print()},300)}</' + 'script>'
  w.document.write(`<html><head><title>世系图</title></head><body style="margin:0;background:#fff">${str}${sc}</body></html>`)
  w.document.close()
}
function exportSvg() {
  const str = svgMarkup()
  if (!str) return
  downloadBlob(`世系图-纯文字-${Date.now()}.svg`, new Blob([str], { type: 'image/svg+xml;charset=utf-8' }))
}
function exportPng() {
  const str = svgMarkup()
  if (!str) return
  const img = new Image()
  const url = URL.createObjectURL(new Blob([str], { type: 'image/svg+xml;charset=utf-8' }))
  img.onload = () => {
    const scale = 2   // 两倍图，打印清晰
    const canvas = document.createElement('canvas')
    canvas.width = width.value * scale
    canvas.height = height.value * scale
    const ctx = canvas.getContext('2d')
    ctx.fillStyle = '#fff'
    ctx.fillRect(0, 0, canvas.width, canvas.height)
    ctx.drawImage(img, 0, 0, canvas.width, canvas.height)
    canvas.toBlob(b => { if (b) downloadBlob(`世系图-纯文字-${Date.now()}.png`, b) }, 'image/png')
    URL.revokeObjectURL(url)
  }
  img.src = url
}

const layout = computed(() => {
  const list = members.value || []
  const empty = { nodes: [], lines: [], gens: [], words: [], width: 800, height: 400 }
  if (!list.length) return empty

  // 出继/入继：本人挂承嗣父，生父下加一个只写说明的副本
  const ids = new Set(list.map(m => m.id))
  const items = []
  list.forEach(m => {
    const bioId = lineageParentId(m) // 无生父时取生母（女性成员生女儿）
    const adoptId = m.adopt_father_id || 0
    if (adoptId > 0 && adoptId !== bioId && ids.has(adoptId)) {
      items.push({ ...m, father_id: adoptId, _bioFather: bioId })
      if (bioId > 0 && ids.has(bioId)) {
        items.push({ ...m, id: -m.id, father_id: bioId, adopt_father_id: 0,
          _outCopy: true, _uid: m.id + '-out' })
      }
    } else {
      items.push(m)
    }
  })

  const byId = new Map()
  items.forEach(m => byId.set(m.id, { ...m, children: [] }))
  const roots = []
  byId.forEach(n => {
    const pid = lineageParentId(n)
    if (pid && byId.has(pid)) byId.get(pid).children.push(n)
    else roots.push(n)
  })
  // 兄弟：先按母亲分组（不同母亲的子女必须连续，连线才能分开且不交叉），
  // 组内按排行 → id（同父的子女天然在一组）。规则见 utils/spouseGroups.js。
  const sortKids = (arr, father) => arr.sort((a, b) => {
    if (father) {
      const ga = motherGroupIndex(a, father, { spouses: father.spouses || [], infer: inferMother.value })
      const gb = motherGroupIndex(b, father, { spouses: father.spouses || [], infer: inferMother.value })
      if (ga !== gb) return ga - gb
    }
    const ra = rankNum(a.rank), rb = rankNum(b.rank)
    if (ra != null && rb != null && ra !== rb) return ra - rb
    if (ra != null && rb == null) return -1
    if (ra == null && rb != null) return 1
    return a.id - b.id
  })
  byId.forEach(n => sortKids(n.children, n))
  roots.sort((a, b) => (a.generation || 0) - (b.generation || 0) || a.id - b.id)

  // tidy 布局：叶子占槽位，父居中
  let leaf = 0
  const walk = n => {
    if (!n.children.length) { n.slot = leaf++ }
    else { n.children.forEach(walk); n.slot = (n.children[0].slot + n.children[n.children.length - 1].slot) / 2 }
  }
  roots.forEach(walk)

  const minGen = Math.min(...items.map(m => m.generation || 0))
  const nodes = []
  const lines = []
  const pos = new Map()
  byId.forEach(n => {
    const chars = Array.from(fullName(n))
    const x = SIDE + n.slot * COL_W
    const top = TOP + ((n.generation || 0) - minGen) * ROW_H
    // 标记优先级：失考 > 出继/入继/收养 > 无嗣（同一节点只出一个）
    const noKids = !(n.children && n.children.length)
    let mark = ''
    if (n.lost_contact) {
      // 保留「，」：下面按短语分列，两种失考各占一列（去掉逗号会被按 6 字硬切）
      mark = lostContactText(memberKnown(n), !noKids, false)
    } else if (n._outCopy) {
      mark = '出继'
    } else if (n.adopt_father_id) {
      mark = adoptInMark(n, (n._bioFather || 0) > 0)
    } else if (hasZu(n)) {
      // 嗣祖：仍跟生父挂树，只标「嗣孙」（隔代，不改世代）
      mark = zuMark(n)
    } else if (n.no_heir && noKids) {
      mark = '无嗣'
    }
    const node = {
      id: n.id, x, top, chars,
      rankChars: Array.from(rankLabel(n.rank || '')),
      isFemale: Number(n.gender) === 2,
      spouses: (n.spouses || []).map(sp => ({
        id: sp.id,
        chars: Array.from(sp.name || ((sp.surname || '') + (sp.given_name || '')) || '氏'),
        typeChars: Array.from((sp.type || '配') + (spouseMaritalMark(sp) ? '（' + spouseMaritalMark(sp) + '）' : ''))
      })),
      markCols: (() => {
        // 每个短语一列；单列超过 6 字再折列（失考两句各占一列）
        const cols = []
        String(mark).split('，').forEach(ph => {
          const cs = Array.from(ph)
          for (let i = 0; i < cs.length; i += 6) cols.push(cs.slice(i, i + 6))
        })
        return cols
      })(),
      outCopy: !!n._outCopy
    }
    nodes.push(node)
    pos.set(n.id, node)
  })
  // 连线：父姓名下沿 → 竖 → 横 → 各子姓名上沿
  // 按母亲分组：正配组（与无母直连组合并）走老画法；继配/侧室组在更高一层各画一条独立横线，
  // 竖线从该配偶名下引下来（2026-12-21 属主定）。
  byId.forEach(n => {
    const p = pos.get(n.id)
    if (!p || !n.children.length) return
    const pBottom = p.top + p.chars.length * NAME_LH + 6
    const kidNodes = n.children.map(c => pos.get(c.id)).filter(Boolean)
    if (!kidNodes.length) return
    let barY = Math.min(...kidNodes.map(k => k.top)) - 20
    const drawDirect = () => {
      lines.push(`M${p.x} ${pBottom} L${p.x} ${barY}`)
      const xs = kidNodes.map(k => k.x)
      lines.push(`M${Math.min(...xs)} ${barY} L${Math.max(...xs)} ${barY}`)
      kidNodes.forEach(k => lines.push(`M${k.x} ${barY} L${k.x} ${k.top - 6}`))
    }
    const spList = n.spouses || []
    const rawGroups = groupChildrenByMother(n.children, n, {
      spouses: spList, allSpouses: spList, infer: inferMother.value
    })
    const groups = rawGroups.map(g => ({
      si: g.si,
      line: g.line,
      sp: g.spouse,
      kids: g.children.map(c => pos.get(c.id)).filter(Boolean)
    })).filter(g => g.kids.length)
    if (groups.length === 1 && groups[0].si < 0) {
      drawDirect()
      return
    }
    const portOf = (g) => {
      if (g.si < 0 || !g.sp) return { x: p.x, y: pBottom }
      const sp = (p.spouses || [])[g.si]
      return { x: p.x + 46 + g.si * 44, y: p.top + 14 + Math.max(1, sp && sp.chars ? sp.chars.length : 1) * 16 }
    }
    if (groups.length === 1) {
      const g = groups[0]
      const port = portOf(g)
      const xs = g.kids.map(k => k.x)
      const minX = Math.min(...xs), maxX = Math.max(...xs)
      lines.push(`M${port.x} ${port.y} L${port.x} ${barY}`)
      lines.push(`M${Math.min(port.x, minX)} ${barY} L${Math.max(port.x, maxX)} ${barY}`)
      g.kids.forEach(k => lines.push(`M${k.x} ${barY} L${k.x} ${k.top - 6}`))
      return
    }
    // 正配组（与无母直连组合并）走老画法；继配/侧室组在更高一层另画独立横线
    const drawOldBar = (list, y = barY) => {
      if (!list.length) return
      const xs = list.map(k => k.x)
      lines.push(`M${p.x} ${pBottom} L${p.x} ${y}`)
      lines.push(`M${Math.min(...xs, p.x)} ${y} L${Math.max(...xs, p.x)} ${y}`)
      list.forEach(k => lines.push(`M${k.x} ${y} L${k.x} ${k.top - 6}`))
    }
    const { base, extras } = splitMotherGroups(groups)
    const baseKids = base.flatMap(g => g.kids)
    const baseX = baseKids.length ? p.x : null
    const extraInfos = extras.map(g => {
      const sp = (p.spouses || [])[g.si]
      const nameBottom = p.top + 14 + Math.max(1, sp && sp.chars ? sp.chars.length : 1) * 16
      const typeBottom = p.top + 20 + Math.max(1, sp && sp.typeChars ? sp.typeChars.length : 1) * 11
      return {
        g,
        // 嗣父线（无配偶端口时）从父名右侧另起一条竖线
        port: { x: (isFosterLineGroup(g) && g.si < 0) ? linePortX(g.kids.map(k => k.x), p.x) : p.x + 46 + g.si * 44, y: Math.max(nameBottom, typeBottom) + 2 },
        kids: g.kids,
        xs: g.kids.map(k => k.x)
      }
    })
    // 竖排文字列：配偶姓名列与类型列（x=列中心）。类型尾巴带婚姻状态括注时会变长，
    // 只避让额外横线真正经过的文字列（1.4.4 的「（卒/改适）」把高度吃掉后曾导致整条分线回退单线）。
    const spouseCols = []
    ;(p.spouses || []).forEach((sp, si) => {
      const nameBottom = p.top + 14 + Math.max(1, sp && sp.chars ? sp.chars.length : 1) * 16
      const typeBottom = p.top + 20 + Math.max(1, sp && sp.typeChars ? sp.typeChars.length : 1) * 11
      spouseCols.push({ x: p.x + 46 + si * 44, bottom: nameBottom })
      spouseCols.push({ x: p.x + 60 + si * 44, bottom: typeBottom })
    })
    const extraSpans = extraInfos.map(info => {
      const xs = info.xs.length ? info.xs : [info.port.x]
      return { x1: Math.min(info.port.x, ...xs), x2: Math.max(info.port.x, ...xs) }
    })
    const topY = Math.max(...extraInfos.map(i => i.port.y), crossedTextBottom(spouseCols, extraSpans)) + 2
    const barYDefault = barY
    const minKidTop = Math.min(...kidNodes.map(k => k.top))
    const maxBarY = minKidTop - 8
    let wantBarY = barYDefault
    // 基准横杠会经过的文字列（实际墨迹下沿）——若会压字，把横杠往下让一点
    let baseSpan = null
    if (baseKids.length) {
      const xs = baseKids.map(k => k.x)
      baseSpan = { x1: Math.min(p.x, ...xs), x2: Math.max(p.x, ...xs) }
    }
    if (baseSpan) {
      const inkCols = []
      ;(p.spouses || []).forEach((sp, si) => {
        const nameBottom = p.top + 14 + Math.max(0, (sp && sp.chars ? sp.chars.length : 1) - 1) * 16 + 4
        const typeBottom = p.top + 20 + Math.max(0, (sp && sp.typeChars ? sp.typeChars.length : 1) - 1) * 11 + 4
        inkCols.push({ x: p.x + 46 + si * 44, bottom: nameBottom })
        inkCols.push({ x: p.x + 60 + si * 44, bottom: typeBottom })
      })
      const baseInk = crossedTextBottom(inkCols, [baseSpan])
      if (Number.isFinite(baseInk)) wantBarY = Math.max(wantBarY, baseInk + 2)
    }
    if (extraInfos.length) {
      wantBarY = Math.max(wantBarY, baseBarMinYForExtras(topY, extraInfos.length, 4))
    }
    barY = Math.min(wantBarY, maxBarY)
    const childBarY = Math.min(barY + 4, minKidTop - 8)
    const layerPlan = extraInfos.length ? planExtraLayers(extraInfos.length, barY, topY) : { ys: [] }
    let plans = null
    if (extraInfos.length) {
      if (layerPlan && childBarY > barY + 0.5) {
        plans = []
        let allOk = true
        extraInfos.forEach((info, i) => {
          const pl = extraMotherLinePlan({
            portX: info.port.x, kidXs: info.xs,
            baseX, yH: layerPlan.ys[i], baseY: barY, childBarY
          })
          if (!pl.ok) allOk = false
          plans.push(pl)
        })
        if (!allOk) plans = null
        if (plans && !staggerSplitChildBars(plans, {
          baseY: barY, minChildEnd: Math.min(...kidNodes.map(k => k.top - 6)),
          startOffset: 4, gap: 3, minMargin: 1.5
        })) plans = null
      }
      if (!plans) {
        console.warn('[世系圖] 多配偶连线空间不足，回退父亲单线', n.id, extraInfos.length)
        drawDirect()
        return
      }
    }
    drawOldBar(baseKids)
    if (extraInfos.length) {
      extraInfos.forEach((info, i) => {
        const pl = plans[i]
        lines.push(`M${info.port.x} ${info.port.y} L${info.port.x} ${pl.y}`)
        lines.push(`M${pl.x1} ${pl.y} L${pl.x2} ${pl.y}`)
        if (pl.mode === 'bar') {
          info.kids.forEach(k => lines.push(`M${k.x} ${pl.y} L${k.x} ${k.top - 6}`))
        } else {
          lines.push(`M${pl.dropX} ${pl.y} L${pl.dropX} ${pl.childBarY}`)
          lines.push(`M${pl.barX1} ${pl.childBarY} L${pl.barX2} ${pl.childBarY}`)
          info.kids.forEach(k => lines.push(`M${k.x} ${pl.childBarY} L${k.x} ${k.top - 6}`))
        }
      })
    }
  })

  // 右侧世代/字辈标签
  const gens = []
  const words = []
  const genSet = [...new Set(items.map(m => m.generation || 0))].sort((a, b) => a - b)
  genSet.forEach(g => {
    const y = TOP + (g - minGen) * ROW_H + 14
    gens.push({ y, label: `${g}世` })
    const w = items.find(m => (m.generation || 0) === g && m.generation_word)
    words.push({ y, word: w ? w.generation_word : '' })
  })

  const maxSlot = Math.max(...nodes.map(n => (n.x - SIDE) / COL_W))
  const width = SIDE * 2 + maxSlot * COL_W + 80
  const maxTop = Math.max(...nodes.map(n => n.top + n.chars.length * NAME_LH))
  const height = maxTop + 60
  return { nodes, lines, gens, words, width, height }
})

const width = computed(() => layout.value.width)
const height = computed(() => layout.value.height)

// ===== 视野过滤 =====
const MARGIN = 400
const viewRect = computed(() => {
  const z = zoom.value || 1
  return {
    x0: view.x / z - MARGIN, y0: view.y / z - MARGIN,
    x1: (view.x + view.w) / z + MARGIN, y1: (view.y + view.h) / z + MARGIN,
  }
})
const visibleNodes = computed(() => {
  const r = viewRect.value
  return layout.value.nodes.filter((n) => {
    const w = 70 + (n.spouses ? n.spouses.length * 44 : 0)
    const h = (n.chars ? n.chars.length : 1) * NAME_LH + 40
    return n.x + w > r.x0 && n.x - w < r.x1 && n.top + h > r.y0 && n.top - 20 < r.y1
  })
})
const visibleLines = computed(() => {
  const r = viewRect.value
  return layout.value.lines.filter((d) => {
    const nums = String(d).match(/-?\d+(?:\.\d+)?/g)
    if (!nums || nums.length < 4) return true
    let minX = Infinity, maxX = -Infinity, minY = Infinity, maxY = -Infinity
    for (let i = 0; i + 1 < nums.length; i += 2) {
      const x = +nums[i], y = +nums[i + 1]
      if (x < minX) minX = x
      if (x > maxX) maxX = x
      if (y < minY) minY = y
      if (y > maxY) maxY = y
    }
    return maxX > r.x0 && minX < r.x1 && maxY > r.y0 && minY < r.y1
  })
})

onMounted(async () => {
  try {
    const { data } = await api.get('/members/with-spouses')
    members.value = data || []
  } catch (e) {
    members.value = []
  }
  try {
    const { data: st } = await api.get('/settings/family-surname')
    inferMother.value = !!(st && st.mother_default)
  } catch (e) { /* ignore */ }
  await nextTick()
  syncView()
  const el = wrapRef.value
  if (el) el.addEventListener('scroll', onCanvasScroll, { passive: true })
  window.addEventListener('resize', syncView)
})
onBeforeUnmount(() => {
  const el = wrapRef.value
  if (el) el.removeEventListener('scroll', onCanvasScroll)
  window.removeEventListener('resize', syncView)
  if (viewRaf) cancelAnimationFrame(viewRaf)
})
</script>

<style scoped>
.text-tree-page { padding: 12px; }
.toolbar { display: flex; align-items: center; gap: 10px; margin-bottom: 8px; }
.toolbar .title { font-weight: 600; }
.toolbar .hint { color: #999; font-size: 12px; }
.canvas-wrap { height: calc(100vh - 150px); overflow: auto; border: 1px solid #eee; background: #fff; touch-action: none; cursor: grab; }
.stage { will-change: transform; }
.stage > svg { display: block; }
.nm { font-family: "Songti SC", "SimSun", serif; }
</style>
