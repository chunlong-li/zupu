#!/usr/bin/env node
// 五世一提（内嵌垂珠体）版式验收脚本 —— 量「居中偏差 / 世代标签唯一 / 字号统一 / 压字 / 人数」并出 1:1 整页图
//
// 用法（需要先在本地起一套测试环境，见 docs/交接-五世一提内嵌垂珠体.md 第五节）：
//   BASE=http://127.0.0.1:5180 USER=e2etest PASS=xxxx OUT=/tmp/wushi-audit node tools/audit-wushi-layout.mjs
//
// 依赖：playwright（本机在 /tmp/pw/node_modules/playwright，可用 PW 环境变量覆盖）
import fs from 'node:fs'

const PW = process.env.PW || '/tmp/pw/node_modules/playwright/index.mjs'
const { chromium } = await import(PW)
const BASE = process.env.BASE || 'http://127.0.0.1:5180'
const USER = process.env.USER_NAME || process.env.USER || 'e2etest'
const PASS = process.env.PASS || ''
const OUT = process.env.OUT || '/tmp/wushi-audit'
fs.mkdirSync(OUT, { recursive: true })

const b = await chromium.launch()
const ctx = await b.newContext({ viewport: { width: 1800, height: 1400 }, deviceScaleFactor: 1 })
const page = await ctx.newPage()
page.on('pageerror', e => console.log('[pageerror]', String(e).slice(0, 300)))

const j = await (await page.request.post(BASE + '/api/auth/login', { data: { username: USER, password: PASS } })).json()
if (!j.token) { console.error('登录失败：', JSON.stringify(j).slice(0, 200)); process.exit(1) }
await page.goto(BASE + '/', { waitUntil: 'domcontentloaded' })
await page.evaluate(([t, u]) => { localStorage.setItem('token', t); localStorage.setItem('user', JSON.stringify(u)) },
  [j.token, j.user || { id: 1, username: USER, role: '超级管理员' }])
await page.goto(BASE + '/suzhu?debugAllSheets=1', { waitUntil: 'networkidle' })
await page.waitForTimeout(2500)

// 打开工具栏「五世一提（緊湊）」开关
// 开关默认开时不要点（点了会关掉）；只有确实关着才打开
const clickInfo = await page.evaluate(() => {
  const spans = [...document.querySelectorAll('.toolbar span.hint')]
  const s = spans.find(x => /^(五世一提|世系圖)/.test(x.textContent.trim()))
  if (!s || !s.nextElementSibling) return 'no-switch'
  const sw = s.nextElementSibling
  if (sw.classList.contains('is-checked')) return 'already-on'
  sw.click()
  return 'clicked'
})
console.log('switch =>', clickInfo)
await page.waitForFunction(() => document.querySelectorAll('.wushi-sheet .bp-page').length > 0, { timeout: 40000 })
  .catch(() => console.log('!! 等不到五世一提書頁'))
await page.waitForTimeout(4000)

// 1:1 截图（先取消外层 zoom）
await page.evaluate(() => { const w = document.querySelector('.wushi-sheet'); if (w) w.style.zoom = '1'; window.scrollTo(0, 0) })
await page.waitForTimeout(600)
const pageCount = await page.evaluate(() => document.querySelectorAll('.wushi-sheet .bp-page').length)
for (let i = 0; i < pageCount; i++) {
  await page.locator('.wushi-sheet .bp-page').nth(i).screenshot({ path: `${OUT}/p${String(i + 1).padStart(2, '0')}.png` })
}

const audit = await page.evaluate(() => {
  const PAGE_W = 1507, PAGE_H = 1087, SPINE_W = 84, BOX_W = (PAGE_W - SPINE_W) / 2
  const HALF = { R: BOX_W + SPINE_W, L: 0 }
  const ids = new Set()
  const pages = []
  document.querySelectorAll('.wushi-sheet .bp-page').forEach((pgEl, pi) => {
    const svg = pgEl.querySelector('svg')
    const svgR = svg.getBoundingClientRect()
    const sx = PAGE_W / svgR.width, sy = PAGE_H / svgR.height
    const toPage = (r) => ({ x: (r.left - svgR.left) * sx, y: (r.top - svgR.top) * sy, w: r.width * sx, h: r.height * sy })
    const txt = (sel) => { const e = pgEl.querySelector(sel); return e ? e.textContent.trim() : '' }
    const rec = { page: pi + 1, ear: txt('.ear-branch'), spinePage: txt('.spine-page'), segs: [] }
    pgEl.querySelectorAll('[data-seg]').forEach((sg) => {
      const m = (sg.getAttribute('transform') || '').match(/translate\(([-\d.]+)[ ,]+([-\d.]+)\)\s*scale\(([-\d.]+)\)/)
      const s = m ? +m[3] : 1
      let x0 = Infinity, y0 = Infinity, x1 = -Infinity, y1 = -Infinity
      const acc = (r) => { const p = toPage(r); x0 = Math.min(x0, p.x); y0 = Math.min(y0, p.y); x1 = Math.max(x1, p.x + p.w); y1 = Math.max(y1, p.y + p.h) }
      // 只量内容（[data-seg-body]）：跨段引线是长折线，算进去会把墨迹中心带偏
      const body = sg.querySelector('[data-seg-body]') || sg
      body.querySelectorAll('text, path').forEach(e => acc(e.getBoundingClientRect()))
      // 世代标签：font-size=16 的竖排字，按 x 聚成一组
      const labelChars = [...sg.querySelectorAll('text')].filter(t => t.getAttribute('font-size') === '12')
        .map(t => { const p = toPage(t.getBoundingClientRect()); return { ch: t.textContent, x: Math.round(p.x), y: p.y } })
      const byCol = {}
      labelChars.forEach(c => { (byCol[c.x] = byCol[c.x] || []).push(c) })
      const labels = Object.values(byCol).map(arr => arr.sort((a, b) => a.y - b.y).map(c => c.ch).join(''))
      // 压字（同段内两两文字盒相交 >25% 记一次）
      const boxes = [...body.querySelectorAll('text')].map(t => toPage(t.getBoundingClientRect()))
      let overlaps = 0
      for (let i = 0; i < boxes.length; i++) {
        for (let k = i + 1; k < boxes.length; k++) {
          const a = boxes[i], c = boxes[k]
          const w = Math.min(a.x + a.w, c.x + c.w) - Math.max(a.x, c.x)
          const h = Math.min(a.y + a.h, c.y + c.h) - Math.max(a.y, c.y)
          const inter = (w > 0 && h > 0) ? w * h : 0
          if (inter > 4 && inter > 0.25 * Math.min(a.w * a.h, c.w * c.h)) overlaps++
        }
      }
      let blocks = 0
      ;[...sg.children].forEach(ch => { if (ch.querySelector && ch.querySelector('[data-mid]')) blocks++ })
      const names = [...sg.querySelectorAll('g[data-mid]')].map(g => {
        const ns = [...g.querySelectorAll('text')].filter(t => t.getAttribute('font-size') === '17')
        ids.add(g.getAttribute('data-mid'))
        return ns.length ? Math.round(toPage(ns[0].getBoundingClientRect()).y) : null
      }).filter(v => v !== null)
      const cx = (x0 + x1) / 2
      const half = cx < PAGE_W / 2 ? 'L' : 'R'
      const labelTxt = [...body.querySelectorAll('text')].filter(t => t.getAttribute('font-size') === '12' && t.getAttribute('text-anchor') === 'middle')
      const labelX = labelTxt.length ? Math.min(...labelTxt.map(t => toPage(t.getBoundingClientRect()).x)) : null
      rec.segs.push({
        s: +s.toFixed(4), half, blocks, labelX: labelX == null ? null : Math.round(labelX),
        ink: { x: +x0.toFixed(1), y: +y0.toFixed(1), w: +(x1 - x0).toFixed(1), h: +(y1 - y0).toFixed(1) },
        dev: +Math.abs(cx - (HALF[half] + BOX_W / 2)).toFixed(1),
        overlaps, labels,
        labelDup: labels.filter((l, i) => labels.indexOf(l) !== i),
        nameRows: [...new Set(names)].length, names: names.length
      })
    })
    pages.push(rec)
  })
  return { pages, memberCount: ids.size }
})

fs.writeFileSync(OUT + '/audit.json', JSON.stringify(audit, null, 1))
let worstDev = 0, dup = 0, ovl = 0, segs = 0
const sSet = new Set()
console.log(`\n页数 ${audit.pages.length}  排进人数 ${audit.memberCount}`)
for (const p of audit.pages) {
  console.log(`\n=== 第${p.page}页 书耳=${p.ear} 页码=${p.spinePage} 段数=${p.segs.length} ===`)
  for (const [i, sg] of p.segs.entries()) {
    segs++; worstDev = Math.max(worstDev, sg.dev); sSet.add(sg.s); ovl += sg.overlaps
    if (sg.labelDup.length) dup++
    console.log(`  段${i + 1} ${sg.half}半 s=${sg.s} 块=${sg.blocks} 人=${sg.names} ` +
      `ink=(${sg.ink.x},${sg.ink.y} ${sg.ink.w}x${sg.ink.h}) 居中偏差=${sg.dev}px 压字=${sg.overlaps} ` +
      `世代行=${sg.nameRows} 标签列X=${sg.labelX} 提宽=${sg.ink.w} 标签=[${sg.labels.join('|')}]${sg.labelDup.length ? ' ⚠重复:' + sg.labelDup.join(',') : ''}`)
  }
}
const byHalfLabel = { L: new Set(), R: new Set() }
audit.pages.forEach(p => p.segs.forEach(sg => { if (sg.labelX != null) byHalfLabel[sg.half].add(sg.labelX) }))
const spread = (st) => { const a = [...st]; return a.length ? Math.max(...a) - Math.min(...a) : 0 }
console.log(`\n汇总：段数 ${segs} 标签列X 左半${JSON.stringify([...byHalfLabel.L])} 右半${JSON.stringify([...byHalfLabel.R])} ` +
  `对齐全距=${Math.max(spread(byHalfLabel.L), spread(byHalfLabel.R))}px 重复标签段 ${dup} 个 文字互压 ${ovl} 字号集合 ${[...sSet].join(',')}`)
await b.close()
