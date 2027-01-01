#!/usr/bin/env node
// 宝塔式节点性别/已逝配色：真浏览器 e2e（4 组合节点颜色 + 图例 + 快捷添加/拖动/缩放 + PNG/SVG/分页PDF/无限画布PDF）
// 用法：BASE=http://127.0.0.1:19098 USER_NAME=e2etest PASS=xxxx node tools/e2e-tree-palette.mjs
// 依赖：playwright（/vol1/@appshare/dsh/tools/node_modules/playwright）、Chromium、python3+PIL、gs
// 说明：只连测试库；测试成员姓名统一含「快测配色」，开始/结束自动清理。
import { chromium } from '/vol1/@appshare/dsh/tools/node_modules/playwright/index.mjs'
import fs from 'node:fs'
import path from 'node:path'
import { execFileSync } from 'node:child_process'

const CHROME = process.env.CHROME || '/vol1/@appshare/dsh/dsh_home/.cache/ms-playwright/chromium_headless_shell-1255/chrome-headless-shell-linux64/chrome-headless-shell'
const BASE = process.env.BASE || 'http://127.0.0.1:19098'
const USER = process.env.USER_NAME || 'e2etest'
const PASS = process.env.PASS || ''
const SHOTS = process.env.SHOT_DIR || '/vol1/1000/开发/zupu/docs/screenshots'
const OUT = process.env.OUT_DIR || '/vol1/@appshare/dsh/buildtmp/treecolor/exports'
if (!PASS) { console.error('缺少 PASS 环境变量'); process.exit(1) }
fs.mkdirSync(SHOTS, { recursive: true })
fs.mkdirSync(OUT, { recursive: true })

const fail = []
const ok = (cond, msg) => { console.log((cond ? '✅ ' : '❌ ') + msg); if (!cond) fail.push(msg) }
const sleep = ms => new Promise(r => setTimeout(r, ms))
const clean = s => String(s || '').replace(/\s+/g, ' ').trim()

// 期望色（与 frontend/src/utils/treePalette.js 一致）
const C = {
  sonAlive: '#e8d5b8', sonDead: '#d9cbb6',
  daughterAlive: '#f6dce2', daughterDead: '#e2cbd2',
  sonStroke: '#8c5a3c', daughterStroke: '#c18490',
  spouseFill: '#f5efe0', spouseStroke: '#c4a080',
  badgeFill: '#6f6251', nameAlive: '#3a3226', nameDead: '#7a6a52'
}
const rgb = (hex) => `rgb(${parseInt(hex.slice(1, 3), 16)}, ${parseInt(hex.slice(3, 5), 16)}, ${parseInt(hex.slice(5, 7), 16)})`

const login = await (await fetch(BASE + '/api/auth/login', {
  method: 'POST', headers: { 'Content-Type': 'application/json' },
  body: JSON.stringify({ username: USER, password: PASS })
})).json()
if (!login.token) { console.error('登录失败', JSON.stringify(login).slice(0, 300)); process.exit(1) }
const H = { Authorization: 'Bearer ' + login.token, 'Content-Type': 'application/json' }
async function api(method, p, body) {
  const r = await fetch(BASE + '/api' + p, { method, headers: H, body: body !== undefined ? JSON.stringify(body) : undefined })
  const d = await r.json().catch(() => ({}))
  if (!r.ok) throw new Error(`${method} ${p} -> ${r.status()} ${JSON.stringify(d).slice(0, 240)}`)
  return d
}
async function cleanup() {
  const list = await api('GET', '/members/with-spouses')
  const ids = (list || []).filter(m => String(m.name || '').includes('快测配色')).map(m => m.id).sort((a, b) => b - a)
  for (const id of ids) { try { await api('DELETE', '/members/' + id) } catch (e) { /* ignore */ } }
  return ids.length
}
const addMember = async (fields) => {
  const payload = { surname: '李', record_type: '内纪', clan_type: '本生', gender: 1, generation: 1, ...fields }
  payload.name = (payload.surname || '') + (payload.given_name || '')
  return api('POST', '/members', payload)
}

console.log('清理旧测试成员', await cleanup(), '个')
// ===== 造数据：父 + 儿子(活) + 女儿(活) + 儿子(已逝) + 女儿(已逝=death_era 标记) =====
const G = await addMember({ given_name: '快测配色父', generation: 1, gender: 1 })
const S1 = await addMember({ given_name: '快测配色子', generation: 2, gender: 1, father_id: G.id, rank: '行一' })
const D1 = await addMember({ given_name: '快测配色女', generation: 2, gender: 2, father_id: G.id, rank: '行二' })
const S2 = await addMember({ given_name: '快测配色亡子', generation: 2, gender: 1, father_id: G.id, rank: '行三', death_gregorian: '1950-01-01' })
const D2 = await addMember({ given_name: '快测配色亡女', generation: 2, gender: 2, father_id: G.id, rank: '行四', death_gregorian: '已逝' })
const SP_D = await api('POST', '/spouses', { member_id: D1.id, surname: '王', given_name: '快测配色婿', type: '正配', sort_order: 1, marital_status: '在婚', son_in_law_type: '入赘' })
const SP_S = await api('POST', '/spouses', { member_id: S2.id, surname: '赵', given_name: '快测配色媳', type: '正配', sort_order: 1, marital_status: '丧偶' })
const d2row = await api('GET', '/members/' + D2.id)
ok(d2row.death_gregorian === '' && d2row.death_era === '已逝', `「已逝」标记存入 death_era（gregorian="${d2row.death_gregorian}" era="${d2row.death_era}"）`)
console.log('测试数据：', JSON.stringify({ G: G.id, S1: S1.id, D1: D1.id, S2: S2.id, D2: D2.id, SP_D: SP_D.id, SP_S: SP_S.id }))

const b = await chromium.launch({ executablePath: CHROME })
const ctx = await b.newContext({ viewport: { width: 1600, height: 1100 }, acceptDownloads: true })
await ctx.addInitScript(([t, u]) => {
  localStorage.setItem('token', t)
  localStorage.setItem('user', JSON.stringify(u))
  if (u && u.id) localStorage.setItem('zupu_sponsor_shown:u' + u.id, '1')
}, [login.token, login.user])
const page = await ctx.newPage()
const pageErrors = []
page.on('pageerror', e => pageErrors.push(String(e).slice(0, 300)))
page.on('console', m => { if (m.type() === 'error' && !/favicon|Failed to load resource/.test(m.text())) pageErrors.push('[console] ' + m.text().slice(0, 200)) })

const dialogs = () => page.locator('.el-dialog:visible')
async function closeDialogs() {
  for (let i = 0; i < 4; i++) {
    if (!(await dialogs().count()) && !(await page.locator('.el-message-box:visible').count())) return
    await page.keyboard.press('Escape'); await sleep(250)
  }
}
const nodeOf = id => page.locator(`.node-group[data-mid="${id}"] > g.node`).first()
async function shot(name) { await page.screenshot({ path: `${SHOTS}/${name}` }) }
async function blankClick() {
  const pt = await page.evaluate(() => {
    const wrap = document.querySelector('.canvas-wrap'); const r = wrap.getBoundingClientRect()
    for (let y = r.top + 30; y < r.bottom - 30; y += 25) {
      for (let x = r.left + 30; x < r.right - 30; x += 25) {
        const el = document.elementFromPoint(x, y)
        if (!el || el.closest('.quick-layer') || el.closest('.node') || el.closest('.bio-mark') || !el.closest('svg')) continue
        return { x, y }
      }
    }
    return null
  })
  if (!pt) throw new Error('找不到空白点')
  await page.mouse.click(pt.x, pt.y); await sleep(400)
}

await page.goto(BASE + '/tree', { waitUntil: 'networkidle' })
await page.waitForTimeout(2400)
await closeDialogs()

// ===== 1) 图例在工具栏、不占画布 =====
const legend = await page.evaluate(() => {
  const el = document.querySelector('.tree-legend')
  if (!el) return null
  const sw = [...el.querySelectorAll('.lg-swatch')].map(s => ({ bg: getComputedStyle(s).backgroundColor, text: s.textContent }))
  const lr = el.getBoundingClientRect(); const cr = document.querySelector('.canvas-wrap').getBoundingClientRect()
  return { text: el.innerText.replace(/\s+/g, ' ').trim(), sw, aboveCanvas: lr.bottom <= cr.top + 1 }
})
ok(!!legend, '工具栏有节点配色图例')
ok(legend && legend.text.includes('男') && legend.text.includes('女') && legend.text.includes('已逝'), `图例文案：${legend?.text}`)
ok(legend && legend.sw[0]?.bg === rgb(C.sonAlive) && legend.sw[1]?.bg === rgb(C.daughterAlive) && legend.sw[2]?.bg === rgb(C.badgeFill), '图例色块与节点底色一致（男 / 女 / 卒）')
ok(legend && legend.sw[2]?.text === '卒', '图例「已逝」用「卒」色块')
ok(legend && legend.aboveCanvas, '图例在工具栏内，不覆盖画布')

// ===== 2) 四个节点：计算色 + 样式 =====
async function nodeInfo(id) {
  return await page.evaluate((mid) => {
    const g = document.querySelector(`.node-group[data-mid="${mid}"]`)
    if (!g) return null
    const nodes = [...g.children].filter(x => x.classList && x.classList.contains('node'))
    const own = nodes[0]
    const rect = own?.querySelector('rect')
    const badge = own?.querySelector('.node-dead-badge')
    const badgeRect = badge?.querySelector('rect')
    const badgeText = badge?.querySelector('text')
    const nameText = own?.querySelector('text.node-name')
    const cs = rect ? getComputedStyle(rect) : null
    const spouses = nodes.slice(1).map(sg => {
      const r = sg.querySelector('rect')
      return {
        fillAttr: r?.getAttribute('fill'), strokeAttr: r?.getAttribute('stroke'),
        fill: r ? getComputedStyle(r).fill : null,
        stroke: r ? getComputedStyle(r).stroke : null,
        badge: !!sg.querySelector('.node-dead-badge'),
        text: (sg.textContent || '').replace(/\s+/g, '')
      }
    })
    return {
      gender: g.getAttribute('data-gender'), dead: g.getAttribute('data-dead'),
      fillAttr: rect?.getAttribute('fill'), strokeAttr: rect?.getAttribute('stroke'),
      fill: cs?.fill, stroke: cs?.stroke,
      nameFill: nameText ? getComputedStyle(nameText).fill : null,
      badge: !!badge, badgeText: badgeText?.textContent,
      badgeFill: badgeRect ? getComputedStyle(badgeRect).fill : null,
      badgeTransform: badge?.getAttribute('transform'),
      name: own?.textContent?.replace(/\s+/g, '').slice(0, 20),
      spouses
    }
  }, id)
}
const infoSon = await nodeInfo(S1.id)
const infoDaughter = await nodeInfo(D1.id)
const infoSonDead = await nodeInfo(S2.id)
const infoDaughterDead = await nodeInfo(D2.id)
ok(infoSon?.fill === rgb(C.sonAlive) && infoSon?.stroke === rgb(C.sonStroke) && infoSon?.dead === '0' && !infoSon?.badge, `儿子·活：底色 ${infoSon?.fill} / 描边 ${infoSon?.stroke} / 无卒标`)
ok(infoDaughter?.fill === rgb(C.daughterAlive) && infoDaughter?.stroke === rgb(C.daughterStroke) && infoDaughter?.dead === '0' && !infoDaughter?.badge, `女儿·活：底色 ${infoDaughter?.fill} / 描边 ${infoDaughter?.stroke} / 无卒标`)
ok(infoSonDead?.fill === rgb(C.sonDead) && infoSonDead?.dead === '1' && infoSonDead?.badge && infoSonDead?.badgeText === '卒', `儿子·已逝：底色 ${infoSonDead?.fill} + 卒标(${infoSonDead?.badgeText})`)
ok(infoDaughterDead?.fill === rgb(C.daughterDead) && infoDaughterDead?.stroke === rgb(C.daughterStroke) && infoDaughterDead?.dead === '1' && infoDaughterDead?.badge && infoDaughterDead?.badgeText === '卒', `女儿·已逝：底色 ${infoDaughterDead?.fill} + 仍女儿描边 + 卒标(${infoDaughterDead?.badgeText})`)
const fills4 = [infoSon?.fill, infoDaughter?.fill, infoSonDead?.fill, infoDaughterDead?.fill]
ok(new Set(fills4).size === 4, `四个节点计算底色两两不同（${fills4.join(' / ')}）`)
ok(infoSon?.nameFill === rgb(C.nameAlive) && infoDaughter?.nameFill === rgb(C.nameAlive) && infoSonDead?.nameFill === rgb(C.nameDead) && infoDaughterDead?.nameFill === rgb(C.nameDead), '姓名墨色：在世深 / 已逝淡')
ok(infoSonDead?.badgeFill === rgb(C.badgeFill) && infoDaughterDead?.badgeFill === rgb(C.badgeFill), `卒标底色 ${infoSonDead?.badgeFill}`)
ok(/translate\(/.test(infoSonDead?.badgeTransform || ''), `卒标位置（头像左下角）transform=${infoSonDead?.badgeTransform}`)

// 配偶框：不按性别染色；PR #9 口径：视图内丧偶不再出「（卒）」括注
const spD = infoDaughter?.spouses?.[0]
const spS = infoSonDead?.spouses?.[0]
ok(spD && spD.fill === rgb(C.spouseFill) && spD.stroke === rgb(C.spouseStroke) && !spD.badge && spD.text.includes('入赘'), `女儿配偶框保持浅米色 + 入赘（不随女儿粉）：${spD?.text}`)
ok(spS && spS.fill === rgb(C.spouseFill) && spS.stroke === rgb(C.spouseStroke) && !spS.badge && spS.text.includes('正配') && !spS.text.includes('卒'), `儿子配偶框保持浅米色；视图内丧偶不出（卒）括注：${spS?.text}`)

await shot('tree-palette-01-four-nodes.png')
// 放大一档截近景（验证四色在正常字号下也清晰）
for (let i = 0; i < 5; i++) { await page.locator('.toolbar button:has-text("放大")').click(); await sleep(160) }
await sleep(400)
await shot('tree-palette-01b-four-nodes-zoom.png')
await page.locator('.toolbar button:has-text("重置")').click(); await sleep(700)

// ===== 3) 方位快捷添加 + 拖动 + 滚轮以鼠标为中心缩放 =====
await page.locator('.quick-toggle .el-switch').click()
await sleep(900)
ok((await api('GET', '/settings/family-surname')).tree_quick_add === true, '工具栏打开「方位快捷添加」→ 设置键 tree_quick_add=1')
await closeDialogs()
const avatarOf = id => page.locator(`.node-group[data-mid="${id}"] > g.node > rect`).first()
const box0 = await avatarOf(S1.id).boundingBox()
const selX = box0.x + box0.width / 2, selY = box0.y + box0.height / 2
await page.mouse.click(selX, selY); await sleep(600)
ok(await page.locator('.quick-layer').count() === 1, '点选节点 → 出现方位快捷添加层')
ok(await page.locator('.quick-btn-up').count() === 1 && await page.locator('.quick-btn-down').count() === 1 && await page.locator('.quick-btn-left').count() === 1 && await page.locator('.quick-btn-right').count() === 1, '四个方位按钮齐全（上/下/左/右）')
await shot('tree-palette-02-quick-add.png')

// 拖动平移
const btnBox1 = await page.locator('.quick-btn-up').boundingBox()
await page.mouse.move(selX, selY); await page.mouse.down()
await page.mouse.move(selX + 110, selY + 55, { steps: 8 }); await page.mouse.up()
await sleep(500)
const box1 = await avatarOf(S1.id).boundingBox()
const btnBox2 = await page.locator('.quick-btn-up').boundingBox()
ok(Math.abs((box1.x - box0.x) - 110) < 4 && Math.abs((box1.y - box0.y) - 55) < 4, `拖动平移生效（节点位移 ${Math.round(box1.x - box0.x)},${Math.round(box1.y - box0.y)}）`)
ok(Math.abs((btnBox2.x - btnBox1.x) - (box1.x - box0.x)) < 2 && Math.abs((btnBox2.y - btnBox1.y) - (box1.y - box0.y)) < 2, '方位按钮随节点平移')
ok(await dialogs().count() === 0, '拖动不误弹资料卡')

// 滚轮以鼠标为中心缩放
const c1 = { x: box1.x + box1.width / 2, y: box1.y + box1.height / 2 }
const wBefore = box1.width
const btnWB = (await page.locator('.quick-btn-up').boundingBox()).width
await page.mouse.move(c1.x, c1.y)
await page.mouse.wheel(0, -500)
await sleep(500)
const box2 = await avatarOf(S1.id).boundingBox()
const c2 = { x: box2.x + box2.width / 2, y: box2.y + box2.height / 2 }
const btnWA = (await page.locator('.quick-btn-up').boundingBox()).width
ok(box2.width > wBefore * 1.05, `滚轮缩放生效（节点宽 ${Math.round(wBefore)} → ${Math.round(box2.width)}）`)
ok(Math.abs(c2.x - c1.x) < 3 && Math.abs(c2.y - c1.y) < 3, `以鼠标为中心缩放（节点中心偏移 ${(c2.x - c1.x).toFixed(1)},${(c2.y - c1.y).toFixed(1)} px）`)
ok(Math.abs(btnWA - btnWB) < 1 && Math.abs(btnWA - 62) < 1, '方位按钮保持屏幕像素尺寸（不随缩放变形）')
ok(await nodeInfo(S1.id).then(x => x?.fill) === rgb(C.sonAlive), '缩放后节点底色不变')
await page.locator('.toolbar button:has-text("重置")').click(); await sleep(700)
const boxR = await avatarOf(S1.id).boundingBox()
ok(Math.abs(boxR.width - box0.width) < 2 && Math.abs(boxR.x - box0.x) < 2, '「重置」恢复整树自适应')
await blankClick()
ok(await page.locator('.quick-layer').count() === 0 && await page.locator('.quick-selected-ring').count() === 0, '点空白取消选中')
await closeDialogs()

// ===== 4) 导出：PNG / SVG =====
async function openExport(text) {
  await page.locator('.toolbar .el-dropdown > button, .toolbar .el-dropdown button').first().click()
  await sleep(250)
  const item = page.locator('.el-dropdown-menu__item').filter({ hasText: text }).first()
  await item.waitFor({ state: 'visible', timeout: 5000 })
  await item.click()
}
async function downloadBy(text, timeout = 120000) {
  const [dl] = await Promise.all([page.waitForEvent('download', { timeout }), openExport(text)])
  return dl
}
await page.waitForTimeout(400)
const png = await downloadBy('PNG（高清')
const pngPath = path.join(OUT, 'tree-palette.png')
await png.saveAs(pngPath)
ok(fs.existsSync(pngPath) && fs.statSync(pngPath).size > 1000, `PNG 导出成功（${fs.statSync(pngPath).size} B）`)
ok(await page.evaluate(() => !document.querySelector('.el-message--error')), 'PNG 导出无错误提示')

// 用 PIL 统计导出 PNG 中是否保留了 4 种底色 + 卒标色
const pyOut = execFileSync('python3', ['-c', `
import sys, json
from PIL import Image
im = Image.open(sys.argv[1]).convert('RGB')
from collections import Counter
c = Counter(im.getdata())
want = {'sonAlive':(232,213,184),'sonDead':(217,203,182),'daughterAlive':(246,220,226),'daughterDead':(226,203,210),'badge':(111,98,81)}
print(json.dumps({'size': im.size, 'counts': {k: c.get(v,0) for k,v in want.items()}}))
`, pngPath], { encoding: 'utf8' })
const pngStats = JSON.parse(pyOut.trim())
console.log('PNG 像素统计：', JSON.stringify(pngStats))
ok(Object.values(pngStats.counts).every(n => n > 300), `PNG 保留四种节点底色 + 卒标色（像素数 ${JSON.stringify(pngStats.counts)}）`)

const svg = await downloadBy('SVG（矢量图）')
const svgPath = path.join(OUT, 'tree-palette.svg')
await svg.saveAs(svgPath)
const svgText = fs.readFileSync(svgPath, 'utf8')
ok(svgText.includes(`fill="${C.sonAlive}"`) && svgText.includes(`fill="${C.sonDead}"`) && svgText.includes(`fill="${C.daughterAlive}"`) && svgText.includes(`fill="${C.daughterDead}"`), 'SVG 导出保留四种节点底色')
ok((svgText.match(/class="node-dead-badge"/g) || []).length === 2 && svgText.includes('>卒<'), 'SVG 导出保留 2 个卒标（含「卒」字）')
ok(svgText.includes(`data-mid="${S1.id}"`) && svgText.includes(`data-mid="${D2.id}"`) && svgText.includes('>快<') && svgText.includes('>亡<'), 'SVG 节点内容完整（四节点 + 姓名竖排未丢）')

// ===== 5) 分页打印 PDF：页数 + 颜色 + 节点内容 =====
await openExport('分页打印')
await page.waitForSelector('.print-paging-dialog', { state: 'visible' })
await page.waitForFunction(() => window.__zupuPrintPlan && window.__zupuPrintPlan().plan, null, { timeout: 15000 })
await sleep(600)
const planInfo = await page.evaluate(() => {
  const r = window.__zupuPrintPlan()
  return {
    total: r.plan.totalPages, map: r.plan.mapPageCount, index: !!r.plan.indexPage,
    boxes: r.boxes.length, pages: r.plan.mapPages.map(p => ({ crop: p.crop, grid: p.grid }))
  }
})
ok(planInfo.map >= 1 && planInfo.total === planInfo.map + (planInfo.index ? 1 : 0), `分页方案：图页 ${planInfo.map} + 索引 ${planInfo.index ? 1 : 0} = ${planInfo.total} 张，避让包围盒 ${planInfo.boxes} 个`)
const popupPromise = page.waitForEvent('popup', { timeout: 15000 })
await page.locator('.print-paging-dialog button:has-text("打印 / 另存 PDF")').click()
const popup = await popupPromise
await popup.waitForLoadState('domcontentloaded')
await popup.waitForFunction(() => document.querySelectorAll('section.pg').length > 0, null, { timeout: 15000 })
const printInfo = await popup.evaluate(() => ({
  pages: document.querySelectorAll('section.pg').length,
  fills: [...new Set([...document.querySelectorAll('svg rect')].map(r => r.getAttribute('fill')).filter(Boolean))],
  badgeCount: document.querySelectorAll('.node-dead-badge').length,
  text: document.body.innerText
}))
ok(printInfo.pages === planInfo.total, `打印稿页数 = 方案页数（${printInfo.pages}）`)
ok([C.sonAlive, C.sonDead, C.daughterAlive, C.daughterDead].every(x => printInfo.fills.includes(x)), `打印稿 SVG 保留四种节点底色（${printInfo.fills.filter(x => x.startsWith('#')).join(' ')}）`)
ok(printInfo.badgeCount >= 2 && printInfo.text.includes('卒'), '打印稿保留卒标')
const pdfPath = path.join(OUT, 'tree-palette-paged.pdf')
await popup.pdf({ path: pdfPath, printBackground: true, preferCSSPageSize: true })
const pdfPages = (file) => {
  try {
    const out = execFileSync('gs', ['-q', '-dNODISPLAY', '-dNOSAFER', '-c', `(${file}) (r) file runpdfbegin pdfpagecount = quit`], { encoding: 'utf8' })
    return parseInt(out.trim(), 10)
  } catch (e) { return -1 }
}
const pagesPaged = pdfPages(pdfPath)
ok(pagesPaged === planInfo.total, `导出 PDF 实际页数 = 方案页数（${pagesPaged} / ${planInfo.total}）`)
await popup.close()
await page.keyboard.press('Escape'); await sleep(400)

// ===== 6) 无限画布 PDF（整图一页） =====
const canvasPdf = await downloadBy('无限画布 PDF')
const canvasPdfPath = path.join(OUT, 'tree-palette-canvas.pdf')
await canvasPdf.saveAs(canvasPdfPath)
const pagesCanvas = pdfPages(canvasPdfPath)
ok(fs.statSync(canvasPdfPath).size > 1000 && pagesCanvas === 1, `无限画布 PDF 导出成功（1 页 · ${fs.statSync(canvasPdfPath).size} B）`)
const canvasPng = path.join(OUT, 'tree-palette-canvas.png')
execFileSync('gs', ['-q', '-dNOPAUSE', '-dBATCH', '-sDEVICE=png16m', '-r100', `-sOutputFile=${canvasPng}`, canvasPdfPath])
const canvasPngStats = JSON.parse(execFileSync('python3', ['-c', `
import sys, json
from PIL import Image
from collections import Counter
im = Image.open(sys.argv[1]).convert('RGB')
c = Counter(im.get_flattened_data() if hasattr(im, 'get_flattened_data') else im.getdata())
want = {'sonAlive':(232,213,184),'sonDead':(217,203,182),'daughterAlive':(246,220,226),'daughterDead':(226,203,210),'badge':(111,98,81)}
print(json.dumps({k: c.get(v,0) for k,v in want.items()}))
`, canvasPng], { encoding: 'utf8' }).trim())
ok(Object.values(canvasPngStats).every(n => n > 100), `无限画布 PDF 保留四种底色 + 卒标色（渲染像素 ${JSON.stringify(canvasPngStats)}）`)

// 收尾：关快捷添加开关（保持默认关）
await page.keyboard.press('Escape'); await sleep(300)
await page.locator('.quick-toggle .el-switch').click().catch(() => {})
await sleep(800)
ok(pageErrors.length === 0, '浏览器无 JS 报错' + (pageErrors.length ? '：' + pageErrors.slice(0, 3).join(' | ') : ''))

await b.close()
await api('PUT', '/settings/family-surname', { tree_quick_add: false })
const removed = await cleanup()
console.log('清理测试成员', removed, '个')
fs.writeFileSync(path.join(OUT, 'e2e-tree-palette.json'), JSON.stringify({ infoSon, infoDaughter, infoSonDead, infoDaughterDead, legend, planInfo, printInfo, pagesPaged, pagesCanvas, pngStats }, null, 2))
console.log(fail.length ? `\n=== 有失败项：${fail.length} ===\n` + fail.join('\n') : '\n=== 全部通过 ===')
process.exit(fail.length ? 1 : 0)
