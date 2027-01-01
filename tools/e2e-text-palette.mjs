#!/usr/bin/env node
// 纯文字连线（/texttree）性别/已逝「文字颜色」配色 + 图例 + 导出 + 虚拟滚动真浏览器 e2e（不加姓名底色）
// 用法：BASE=http://127.0.0.1:19501 USER_NAME=e2etest PASS=xxxx node tools/e2e-text-palette.mjs
// 依赖：playwright（/vol1/@appshare/dsh/tools/node_modules/playwright）、Chromium、python3+PIL、gs
// 说明：只连测试库；测试成员姓名统一含「快测配色」，开始/结束自动清理。
import { chromium } from '/vol1/@appshare/dsh/tools/node_modules/playwright/index.mjs'
import fs from 'node:fs'
import path from 'node:path'
import { execFileSync } from 'node:child_process'

const CHROME = process.env.CHROME || '/vol1/@appshare/dsh/dsh_home/.cache/ms-playwright/chromium_headless_shell-1255/chrome-headless-shell-linux64/chrome-headless-shell'
const BASE = process.env.BASE || 'http://127.0.0.1:19501'
const USER = process.env.USER_NAME || 'e2etest'
const PASS = process.env.PASS || ''
const SHOTS = process.env.SHOT_DIR || '/vol1/1000/开发/zupu/docs/screenshots'
const OUT = process.env.OUT_DIR || '/vol1/@appshare/dsh/buildtmp/zupu-color/exports-text'
if (!PASS) { console.error('缺少 PASS 环境变量'); process.exit(1) }
fs.mkdirSync(SHOTS, { recursive: true })
fs.mkdirSync(OUT, { recursive: true })

const fail = []
const ok = (cond, msg) => { console.log((cond ? '✅ ' : '❌ ') + msg); if (!cond) fail.push(msg) }
const sleep = ms => new Promise(r => setTimeout(r, ms))
const clean = s => String(s || '').replace(/\s+/g, ' ').trim()

// 期望色（与 frontend/src/utils/treePalette.js 一致）
// 纯文字连线不加底色，只改文字色：儿子沿用 NAME_INK；女儿 = 当前女儿主色推导的深色文字色（已逝更暗）
const C = {
  sonTextAlive: '#3a3226', sonTextDead: '#7a6a52',
  daughterTextAlive: '#94354b', daughterTextDead: '#783242',
  badgeFill: '#6f6251',
  // 改前色块方案的底色（现在 PNG/导出里不应再出现）
  oldFills: ['#e8d5b8', '#d9cbb6', '#f6dce2', '#e2cbd2']
}
const rgb = (hex) => `rgb(${parseInt(hex.slice(1, 3), 16)}, ${parseInt(hex.slice(3, 5), 16)}, ${parseInt(hex.slice(5, 7), 16)})`

let login = await (await fetch(BASE + '/api/auth/login', {
  method: 'POST', headers: { 'Content-Type': 'application/json' },
  body: JSON.stringify({ username: USER, password: PASS })
})).json()
if (!login.token) { console.error('登录失败', JSON.stringify(login).slice(0, 300)); process.exit(1) }
if (login.user && login.user.need_change_pw) {
  const NEWPASS = PASS + 'x'
  const r = await fetch(BASE + '/api/auth/change-password', {
    method: 'POST', headers: { Authorization: 'Bearer ' + login.token, 'Content-Type': 'application/json' },
    body: JSON.stringify({ old_password: PASS, new_password: NEWPASS })
  })
  if (!r.ok) { console.error('改密失败', r.status, await r.text()); process.exit(1) }
  login = await (await fetch(BASE + '/api/auth/login', {
    method: 'POST', headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ username: USER, password: NEWPASS })
  })).json()
}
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
// 保证从默认配色开始（别把上一次遗留的改色当默认）
await api('PUT', '/settings/family-surname', { tree_male_color: '', tree_female_color: '' })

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
async function shot(name) { await page.screenshot({ path: `${SHOTS}/${name}` }) }
async function openText() {
  await page.goto(BASE + '/texttree', { waitUntil: 'networkidle' })
  await page.waitForTimeout(1800)
  await closeDialogs()
}

await openText()

// ===== 1) 图例在工具栏、不占画布（文字颜色图例） =====
const legend = await page.evaluate(() => {
  const el = document.querySelector('.tree-legend')
  if (!el) return null
  const texts = [...el.querySelectorAll('.lg-text')].map(t => ({ color: getComputedStyle(t).color, text: t.textContent }))
  const sw = [...el.querySelectorAll('.lg-swatch')].map(s => ({
    bg: getComputedStyle(s).backgroundColor, border: getComputedStyle(s).borderColor, text: s.textContent
  }))
  const lr = el.getBoundingClientRect(); const cr = document.querySelector('.canvas-wrap').getBoundingClientRect()
  return {
    text: el.innerText.replace(/\s+/g, ' ').trim(), title: el.getAttribute('title') || '',
    texts, sw, aboveCanvas: lr.bottom <= cr.top + 1
  }
})
ok(!!legend, '纯文字连线：工具栏有节点配色图例')
ok(legend && legend.text.includes('男') && legend.text.includes('女') && legend.text.includes('已逝'), `图例文案：${legend?.text}`)
ok(legend && legend.texts.length === 2 && legend.texts[0]?.text === '男' && legend.texts[0]?.color === rgb(C.sonTextAlive), `图例「男」用男姓名文字色 ${legend?.texts?.[0]?.color}`)
ok(legend && legend.texts[1]?.text === '女' && legend.texts[1]?.color === rgb(C.daughterTextAlive), `图例「女」用女儿姓名文字色 ${legend?.texts?.[1]?.color}`)
ok(legend && legend.sw.length === 1 && legend.sw[0]?.bg === rgb(C.badgeFill) && legend.sw[0]?.text === '卒', '图例「已逝」仍用「卒」角标（唯一保留的小色块）')
ok(legend && /文字颜色/.test(legend.title), '图例提示写明是「文字颜色」配色')
ok(legend && legend.aboveCanvas, '图例在工具栏内，不覆盖画布')

// ===== 2) 四个节点 + 父节点：无底色/描边，只有文字色 + 卒标 =====
const canvasBg = await page.evaluate(() => {
  const wrap = document.querySelector('.canvas-wrap')
  return { wrapBg: getComputedStyle(wrap).backgroundColor, boxCount: document.querySelectorAll('rect.t-node-box').length }
})
ok(canvasBg.wrapBg === 'rgb(255, 255, 255)', `画布背景保持白底（${canvasBg.wrapBg}）`)
ok(canvasBg.boxCount === 0, `姓名牌色块已去掉（rect.t-node-box=${canvasBg.boxCount}）`)

async function nodeInfo(id) {
  return await page.evaluate((mid) => {
    const g = document.querySelector(`.t-node[data-mid="${mid}"]`)
    if (!g) return null
    const badge = g.querySelector('.node-dead-badge')
    const badgeRect = badge?.querySelector('rect')
    const badgeText = badge?.querySelector('text')
    const nms = [...g.querySelectorAll(':scope > text.nm')]
    const cs = nms[0] ? getComputedStyle(nms[0]) : null
    // 非「卒」角标的矩形（命中区透明、无选中框）：应全部透明，证明姓名没有底色/描边
    const bgRects = [...g.querySelectorAll('rect')].filter(r => !r.closest('.node-dead-badge'))
      .map(r => ({ cls: r.getAttribute('class') || '', fill: getComputedStyle(r).fill, stroke: getComputedStyle(r).stroke }))
    return {
      gender: g.getAttribute('data-gender'), dead: g.getAttribute('data-dead'),
      nameColor: cs?.fill, nameFillAttr: nms[0]?.getAttribute('fill'),
      nameText: nms.map(t => t.textContent).join(''),
      bg: getComputedStyle(g).backgroundColor,
      bgRects,
      badge: !!badge, badgeText: badgeText?.textContent,
      badgeFill: badgeRect ? getComputedStyle(badgeRect).fill : null,
      badgeTransform: badge?.getAttribute('transform'),
      text: (g.textContent || '').replace(/\s+/g, ''),
      boxCount: g.querySelectorAll('rect.t-node-box').length
    }
  }, id)
}
const infoSon = await nodeInfo(S1.id)
const infoDaughter = await nodeInfo(D1.id)
const infoSonDead = await nodeInfo(S2.id)
const infoDaughterDead = await nodeInfo(D2.id)
const infoFather = await nodeInfo(G.id)
ok(infoSon?.nameColor === rgb(C.sonTextAlive) && infoSon?.dead === '0' && !infoSon?.badge, `儿子·活：文字 ${infoSon?.nameColor} / 无卒标`)
ok(infoDaughter?.nameColor === rgb(C.daughterTextAlive) && infoDaughter?.dead === '0' && !infoDaughter?.badge, `女儿·活：文字 ${infoDaughter?.nameColor}（女儿色系深色）/ 无卒标`)
ok(infoSonDead?.nameColor === rgb(C.sonTextDead) && infoSonDead?.dead === '1' && infoSonDead?.badge && infoSonDead?.badgeText === '卒', `儿子·已逝：文字 ${infoSonDead?.nameColor} + 卒标(${infoSonDead?.badgeText})`)
ok(infoDaughterDead?.nameColor === rgb(C.daughterTextDead) && infoDaughterDead?.dead === '1' && infoDaughterDead?.badge && infoDaughterDead?.badgeText === '卒', `女儿·已逝：文字 ${infoDaughterDead?.nameColor}（比在世更暗）+ 卒标(${infoDaughterDead?.badgeText})`)
const textColors4 = [infoSon?.nameColor, infoDaughter?.nameColor, infoSonDead?.nameColor, infoDaughterDead?.nameColor]
ok(new Set(textColors4).size === 4, `四个节点文字颜色两两不同（${textColors4.join(' / ')}）`)
// 女儿在世/已逝同色系（同色相），已逝明显更暗
const lumOf = (c) => { const m = String(c).match(/\d+/g) || [0, 0, 0]; const [r, g, b] = m.map(Number).map(v => v / 255).map(v => v <= 0.03928 ? v / 12.92 : Math.pow((v + 0.055) / 1.055, 2.4)); return 0.2126 * r + 0.7152 * g + 0.0722 * b }
ok(lumOf(infoDaughterDead?.nameColor) < lumOf(infoDaughter?.nameColor), '女儿·已逝文字比在世更暗（lum ' + lumOf(infoDaughter?.nameColor).toFixed(3) + ' → ' + lumOf(infoDaughterDead?.nameColor).toFixed(3) + '）')
const noBg = [infoSon, infoDaughter, infoSonDead, infoDaughterDead, infoFather]
  .every(x => x && x.boxCount === 0 && x.bg === 'rgba(0, 0, 0, 0)' && x.bgRects.every(r => r.fill === 'rgba(0, 0, 0, 0)' && r.stroke === 'none'))
ok(noBg, '姓名无底色/描边：节点背景透明、除「卒」角标外所有矩形透明（背景=白）')
ok(infoSonDead?.badgeFill === rgb(C.badgeFill) && infoDaughterDead?.badgeFill === rgb(C.badgeFill), `卒标底色 ${infoSonDead?.badgeFill}`)
ok((await page.locator('.t-node .node-dead-badge').count()) === 2, '卒标数量 = 已逝节点数（2）')
ok(infoFather?.nameColor === rgb(C.sonTextAlive) && infoFather?.dead === '0', '父亲（男·活）文字色正确')

// 姓名竖排未被破坏（每字一行，仍可读/可测）
const geom = await page.evaluate((ids) => ids.map(id => {
  const g = document.querySelector(`.t-node[data-mid="${id}"]`)
  const nms = g ? [...g.querySelectorAll(':scope > text.nm')].map(t => ({ t: t.textContent, bb: (() => { try { const b = t.getBBox(); return { x: b.x, y: b.y, width: b.width, height: b.height } } catch (e) { return null } })() })) : []
  return { id, nms }
}), [S1.id, D1.id, S2.id, D2.id])
ok(geom.every(x => x.nms.length >= 2 && x.nms.every(n => n.bb && n.bb.width > 0 && n.bb.height > 0)), '姓名竖排完整（4 个节点每字一行、bbox 正常）')
ok(geom.every(x => x.nms.every(n => n.t))) // 姓名文字仍在

// 配偶不染色：文字仍在、类型标签照旧
const txtKeeper = await page.evaluate((ids) => ids.map(id => (document.querySelector(`.t-node[data-mid="${id}"]`)?.textContent || '').replace(/\s+/g, '')), [D1.id, S2.id])
ok(txtKeeper[0].includes('入赘') && !/正配|继配|侧室/.test(txtKeeper[0]), `女儿配偶仍显示「入赘」（不随女儿配色变化）：${txtKeeper[0].slice(0, 40)}`)
ok(txtKeeper[1].includes('正配') && !txtKeeper[1].includes('正配（卒）') && !txtKeeper[1].includes('（卒）'), `儿子已故配偶不再出「（卒）」括注（PR #9 口径）：${txtKeeper[1].slice(0, 40)}`)
await shot('text-color-01-four-nodes.png')

// 放大一档近景
for (let i = 0; i < 6; i++) { await page.locator('.toolbar button:has-text("放大")').click(); await sleep(120) }
await sleep(300)
await shot('text-color-02-four-nodes-zoom.png')
await page.locator('.toolbar button:has-text("复位")').click(); await sleep(500)

// ===== 3) 导出：PNG / SVG / 打印 PDF / 无限画布 PDF（文字颜色保留） =====
async function openExport(text) {
  await page.locator('.toolbar .el-dropdown > button, .toolbar .el-dropdown button').first().click()
  await sleep(250)
  const item = page.locator('.el-dropdown-menu__item').filter({ hasText: text }).first()
  return item
}
async function downloadBy(text) {
  const item = await openExport(text)
  const [dl] = await Promise.all([page.waitForEvent('download', { timeout: 20000 }), item.click()])
  return dl
}
const pdfPages = (file) => {
  try {
    const out = execFileSync('gs', ['-q', '-dNODISPLAY', '-dNOSAFER', '-c', `(${file}) (r) file runpdfbegin pdfpagecount = quit`], { encoding: 'utf8' })
    return parseInt(out.trim(), 10)
  } catch (e) { return -1 }
}
const pxStats = (imgPath, want, near = 0) => JSON.parse(execFileSync('python3', ['-c', `
import sys, json
from PIL import Image
from collections import Counter
im = Image.open(sys.argv[1]).convert('RGB')
c = Counter(im.get_flattened_data() if hasattr(im, 'get_flattened_data') else im.getdata())
want = json.loads(sys.argv[2])
near = int(sys.argv[3])
out = {}
for k, rgb_ in want.items():
    if near <= 0:
        out[k] = c.get(tuple(rgb_), 0)
    else:
        out[k] = sum(v for col, v in c.items() if max(abs(col[i]-rgb_[i]) for i in range(3)) <= near)
print(json.dumps(out))
`, imgPath, JSON.stringify(want), String(near)], { encoding: 'utf8' }).trim())
const TEXT_RGB = {
  sonTextAlive: [58, 50, 38], sonTextDead: [122, 106, 82],
  daughterTextAlive: [148, 53, 75], daughterTextDead: [120, 50, 66]
}
const OLD_FILL_RGB = {
  sonAlive: [232, 213, 184], sonDead: [217, 203, 182],
  daughterAlive: [246, 220, 226], daughterDead: [226, 203, 210]
}

const pngDl = await downloadBy('PNG')
const pngPath = path.join(OUT, 'text-color.png')
await pngDl.saveAs(pngPath)
const pngStats = pxStats(pngPath, { ...TEXT_RGB, badge: [111, 98, 81] })
const pngOld = pxStats(pngPath, OLD_FILL_RGB, 0)
ok(Object.values(pngStats).every(n => n > 20), `PNG 导出保留四种文字色 + 卒标色（像素 ${JSON.stringify(pngStats)}）`)
ok(Object.values(pngOld).every(n => n === 0), `PNG 导出不再有姓名底色块（旧底色像素 ${JSON.stringify(pngOld)}）`)

const svgDl = await downloadBy('SVG')
const svgPath = path.join(OUT, 'text-color.svg')
await svgDl.saveAs(svgPath)
const svgText = fs.readFileSync(svgPath, 'utf8')
ok([C.sonTextAlive, C.sonTextDead, C.daughterTextAlive, C.daughterTextDead].every(x => svgText.includes(`fill="${x}"`)), 'SVG 导出保留四种姓名文字色')
ok(C.oldFills.every(x => !svgText.includes(`fill="${x}"`)) && !svgText.includes('t-node-box'), 'SVG 导出无姓名底色块/描边')
ok(!svgText.includes('stroke="#8c5a3c"') && !svgText.includes('stroke="#c18490"'), 'SVG 导出无姓名描边')
ok((svgText.match(/class="node-dead-badge"/g) || []).length === 2 && svgText.includes('>卒<'), 'SVG 导出保留 2 个卒标（含「卒」字）')
ok(svgText.includes(`data-mid="${D2.id}"`), 'SVG 节点内容完整')

// 打印 PDF（新窗口内联 SVG）：文字颜色保留 + 记录页数基线
let printInfo = null
{
  const item = await openExport('PDF（打印用）')
  const popupPromise = page.waitForEvent('popup', { timeout: 15000 })
  await item.click()
  const popup = await popupPromise
  await popup.waitForLoadState('domcontentloaded')
  await popup.waitForTimeout(400)
  printInfo = await popup.evaluate((C) => {
    const svg = document.querySelector('svg')
    const nmFills = [...new Set([...(svg ? svg.querySelectorAll('text.nm') : [])].map(t => t.getAttribute('fill')).filter(Boolean))]
    const texts = svg ? svg.textContent : ''
    return {
      hasSvg: !!svg, nmFills,
      boxCount: svg ? svg.querySelectorAll('rect.t-node-box').length : -1,
      badges: svg ? svg.querySelectorAll('.node-dead-badge').length : 0,
      hasZu: texts.includes('卒')
    }
  }, C)
  ok(printInfo.hasSvg && [C.sonTextAlive, C.sonTextDead, C.daughterTextAlive, C.daughterTextDead].every(x => printInfo.nmFills.includes(x)), `打印 PDF 内容保留四种姓名文字色（${printInfo.nmFills.join(' ')}）`)
  ok(printInfo.boxCount === 0, '打印 PDF 内容无姓名底色块')
  ok(printInfo.badges === 2 && printInfo.hasZu, '打印 PDF 内容保留 2 个卒标')
  const printPdfPath = path.join(OUT, 'text-color-print.pdf')
  await popup.pdf({ path: printPdfPath, printBackground: true })
  printInfo.pages = pdfPages(printPdfPath)
  ok(printInfo.pages > 0, `打印 PDF 可渲染（${printInfo.pages} 页）`)
  await popup.close()
  await sleep(300)
}

// 无限画布 PDF（整图一页）+ 渲染后查文字色
let canvasStats = null
let canvasPages = null
{
  const item = await openExport('无限画布 PDF')
  const [dl] = await Promise.all([page.waitForEvent('download', { timeout: 30000 }), item.click()])
  const canvasPdfPath = path.join(OUT, 'text-color-canvas.pdf')
  await dl.saveAs(canvasPdfPath)
  canvasPages = pdfPages(canvasPdfPath)
  ok(fs.statSync(canvasPdfPath).size > 1000 && canvasPages === 1, `无限画布 PDF 导出成功（${canvasPages} 页 · ${fs.statSync(canvasPdfPath).size} B）`)
  const canvasPng = path.join(OUT, 'text-color-canvas.png')
  execFileSync('gs', ['-q', '-dNOPAUSE', '-dBATCH', '-sDEVICE=png16m', '-r200', `-sOutputFile=${canvasPng}`, canvasPdfPath])
  canvasStats = pxStats(canvasPng, { ...TEXT_RGB, badge: [111, 98, 81] }, 3)
  const canvasOld = pxStats(canvasPng, OLD_FILL_RGB, 0)
  ok(Object.values(canvasStats).every(n => n > 20), `无限画布 PDF 保留四种文字色 + 卒标色（渲染像素 ${JSON.stringify(canvasStats)}）`)
  ok(Object.values(canvasOld).every(n => n === 0), `无限画布 PDF 不再有姓名底色块（旧底色像素 ${JSON.stringify(canvasOld)}）`)
}

// ===== 4) 懒渲染/虚拟滚动未破：加 16 个子女把画布拉宽 =====
const extras = []
for (let i = 0; i < 16; i++) {
  extras.push(await addMember({ given_name: `快测配色众${i + 1}`, generation: 2, gender: 1, father_id: G.id, rank: `行${i + 5}` }))
}
await openText()
const expectedVisible = await page.evaluate(() => document.querySelectorAll('.t-node').length)
ok(expectedVisible > 0 && expectedVisible < 21, `虚拟滚动：初始只渲染可视区节点（${expectedVisible} / 21）`)
// 滚到最右：应出现之前没渲染的节点 id
const beforeIds = await page.evaluate(() => [...document.querySelectorAll('.t-node')].map(g => g.getAttribute('data-mid')))
await page.evaluate(() => {
  const w = document.querySelector('.canvas-wrap')
  w.scrollLeft = w.scrollWidth
  w.dispatchEvent(new Event('scroll'))
})
await sleep(500)
const afterIds = await page.evaluate(() => [...document.querySelectorAll('.t-node')].map(g => g.getAttribute('data-mid')))
const newlyRendered = afterIds.filter(id => !beforeIds.includes(id))
ok(newlyRendered.length > 0, `横向滚动后虚拟渲染出新节点（新增 ${newlyRendered.length} 个）`)
// 滚回最左，节点仍在
await page.evaluate(() => { const w = document.querySelector('.canvas-wrap'); w.scrollLeft = 0; w.dispatchEvent(new Event('scroll')) })
await sleep(400)
ok((await page.locator('.t-node[data-mid]').count()) > 0, '滚回左侧仍能渲染节点')

// ===== 5) 方位快捷添加 + 选中态仍可用（纯文字） =====
await api('PUT', '/settings/family-surname', { tree_quick_add: true })
await openText()
// 用 D2（第 4 个孩子，x 居中，左右快捷按钮不会盖住节点中心；S1 太靠左会被左边按钮 clamp 住）
const nodeBox = page.locator(`.t-node[data-mid="${D2.id}"] rect.t-node-hit`).first()
for (let step = 0; step < 12 && !(await page.locator(`.t-node[data-mid="${D2.id}"]`).count()); step++) {
  await page.evaluate(() => { const w = document.querySelector('.canvas-wrap'); w.scrollLeft = Math.min(w.scrollWidth, w.scrollLeft + w.clientWidth * 0.6); w.dispatchEvent(new Event('scroll')) })
  await sleep(250)
}
ok(await page.locator(`.t-node[data-mid="${D2.id}"]`).count() > 0, '找到测试节点 D2（滚动/虚拟渲染后）')
const bb = await nodeBox.boundingBox()
await page.mouse.click(bb.x + bb.width / 2, bb.y + bb.height / 2)
await sleep(600)
ok((await page.locator('.quick-layer').count()) === 1, '点选节点 → 出现方位快捷添加层')
ok((await page.locator('.quick-btn-up').count()) === 1 && (await page.locator('.quick-btn-down').count()) === 1 && (await page.locator('.quick-btn-left').count()) === 1 && (await page.locator('.quick-btn-right').count()) === 1, '四个方位按钮齐全')
ok((await page.locator('.quick-selected-ring').count()) >= 1, '选中态高亮框出现')
await shot('text-color-03-quick-add.png')
// 拖动画布（内容比视口宽，可拖）：从节点中心按住拖 110px（拖动不误弹资料卡）
const nb1 = await nodeBox.boundingBox()
const sl0 = await page.locator('.canvas-wrap').evaluate(el => el.scrollLeft)
const dragDx = sl0 > 10 ? 110 : -110
const cx1 = nb1.x + nb1.width / 2, cy1 = nb1.y + nb1.height / 2
await page.mouse.move(cx1, cy1)
await page.mouse.down()
await page.mouse.move(cx1 + dragDx, cy1 + 40, { steps: 8 })
await page.mouse.up()
await sleep(500)
const nb2 = await nodeBox.boundingBox()
ok(!!nb1 && !!nb2 && Math.abs(nb2.x - nb1.x) > 30, `拖动平移生效（节点位移 ${Math.round(nb2?.x - nb1?.x)} px）`)
ok((await page.locator('.quick-layer').count()) === 1, '拖动后不误弹资料卡、选中态仍在')
// 滚轮以鼠标为中心缩放
const zbox = await nodeBox.boundingBox()
await page.mouse.move(zbox.x + zbox.width / 2, zbox.y + zbox.height / 2)
await page.mouse.wheel(0, -600)
await sleep(600)
const zbox2 = await nodeBox.boundingBox()
ok(zbox2.width > zbox.width * 1.05, `滚轮缩放生效（节点宽 ${Math.round(zbox.width)} → ${Math.round(zbox2.width)}）`)
// 点空白取消选中
const blank = await page.evaluate(() => {
  const wrap = document.querySelector('.canvas-wrap'); const r = wrap.getBoundingClientRect()
  for (let y = r.top + 30; y < r.bottom - 30; y += 25) {
    for (let x = r.left + 30; x < r.right - 30; x += 25) {
      const el = document.elementFromPoint(x, y)
      if (!el || el.closest('.quick-layer') || el.closest('.t-node') || !el.closest('svg')) continue
      return { x, y }
    }
  }
  return null
})
if (blank) { await page.mouse.click(blank.x, blank.y); await sleep(400) }
ok((await page.locator('.quick-layer').count()) === 0 && (await page.locator('.quick-selected-ring').count()) === 0, '点空白取消选中')
await page.locator('.toolbar button:has-text("复位")').click().catch(() => {})
await sleep(300)

ok(pageErrors.length === 0, '浏览器无 JS 报错' + (pageErrors.length ? '：' + pageErrors.slice(0, 3).join(' | ') : ''))

// 收尾
await b.close()
await api('PUT', '/settings/family-surname', { tree_quick_add: false, tree_male_color: '', tree_female_color: '' })
console.log('清理测试成员', await cleanup(), '个')
fs.writeFileSync(path.join(OUT, 'e2e-text-palette.json'), JSON.stringify({ infoSon, infoDaughter, infoSonDead, infoDaughterDead, legend, pngStats, printInfo, canvasStats, canvasPages }, null, 2))
console.log(fail.length ? `\n=== 有失败项：${fail.length} ===\n` + fail.join('\n') : '\n=== 全部通过 ===')
process.exit(fail.length ? 1 : 0)
