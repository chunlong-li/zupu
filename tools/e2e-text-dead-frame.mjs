#!/usr/bin/env node
// 纯文字连线（/texttree）「已逝加框」开关真浏览器 e2e：
//   · 默认关 = 改前外观（无框，可对 OLD_BASE 老前端逐项比对布局/导出）
//   · 打开 = 仅已逝姓名加旧色块框（性别描边，随世系图配色），在世不加；不挡排行/卒标/过继标记/配偶
//   · 新开关「已逝加框底色」（默认开）：开=淡底+描边（改前外观），关=只有描边、不填底色（fill=none）；加框关则都不画
//   · localStorage 记忆；只影响纯文字页；PNG/SVG/打印 PDF/无限画布 PDF 同样跟随（带/不带底色）
// 用法：BASE=http://127.0.0.1:19605 USER_NAME=admin PASS=e2epass123 node tools/e2e-text-dead-frame.mjs
//      （可选 OLD_BASE=http://127.0.0.1:19606 PASS_OLD=... 做改前基线对比；两库需同源空库/副本）
import { chromium } from '/vol1/@appshare/dsh/tools/node_modules/playwright/index.mjs'
import fs from 'node:fs'
import path from 'node:path'
import { execFileSync } from 'node:child_process'

const CHROME = process.env.CHROME || '/vol1/@appshare/dsh/dsh_home/.cache/ms-playwright/chromium_headless_shell-1255/chrome-headless-shell-linux64/chrome-headless-shell'
const BASE = process.env.BASE || 'http://127.0.0.1:19605'
const OLD = process.env.OLD_BASE || ''
const USER = process.env.USER_NAME || 'admin'
const PASS = process.env.PASS || ''
const PASS_OLD = process.env.PASS_OLD || PASS
const SHOTS = process.env.SHOT_DIR || '/vol1/1000/开发/zupu/docs/screenshots'
const OUT = process.env.OUT_DIR || '/vol1/@appshare/dsh/buildtmp/textframe/exports'
if (!PASS) { console.error('缺少 PASS 环境变量'); process.exit(1) }
fs.mkdirSync(SHOTS, { recursive: true })
fs.mkdirSync(OUT, { recursive: true })

const fail = []
const ok = (cond, msg) => { console.log((cond ? '✅ ' : '❌ ') + msg); if (!cond) fail.push(msg) }
const sleep = ms => new Promise(r => setTimeout(r, ms))
const rgb = (hex) => `rgb(${parseInt(hex.slice(1, 3), 16)}, ${parseInt(hex.slice(3, 5), 16)}, ${parseInt(hex.slice(5, 7), 16)})`

async function loginTo(base, pass) {
  let d = await (await fetch(base + '/api/auth/login', {
    method: 'POST', headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ username: USER, password: pass })
  })).json()
  if (!d.token) throw new Error('登录失败 ' + base + ' ' + JSON.stringify(d).slice(0, 200))
  if (d.user && d.user.need_change_pw) {
    const np = pass + 'x'
    const r = await fetch(base + '/api/auth/change-password', {
      method: 'POST', headers: { Authorization: 'Bearer ' + d.token, 'Content-Type': 'application/json' },
      body: JSON.stringify({ old_password: pass, new_password: np })
    })
    if (!r.ok) throw new Error('改密失败 ' + base + ' ' + (await r.text()).slice(0, 200))
    d = await (await fetch(base + '/api/auth/login', {
      method: 'POST', headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ username: USER, password: np })
    })).json()
    if (!d.token) throw new Error('改密后登录失败 ' + base)
  }
  return d
}
function apiOf(base, loginData) {
  const H = { Authorization: 'Bearer ' + loginData.token, 'Content-Type': 'application/json' }
  return async (method, p, body) => {
    const r = await fetch(base + '/api' + p, { method, headers: H, body: body !== undefined ? JSON.stringify(body) : undefined })
    const d = await r.json().catch(() => ({}))
    if (!r.ok) throw new Error(`${method} ${p} -> ${r.status()} ${JSON.stringify(d).slice(0, 240)}`)
    return d
  }
}
async function cleanup(api) {
  const list = await api('GET', '/members/with-spouses')
  const ids = (list || []).filter(m => String(m.name || '').includes('快测加框')).map(m => m.id).sort((a, b) => b - a)
  for (const id of ids) { try { await api('DELETE', '/members/' + id) } catch (e) { /* ignore */ } }
  return ids.length
}
const addMember = (api) => async (fields) => {
  const payload = { surname: '李', record_type: '内纪', clan_type: '本生', gender: 1, generation: 1, ...fields }
  payload.name = (payload.surname || '') + (payload.given_name || '')
  return api('POST', '/members', payload)
}
async function seed(api) {
  const add = addMember(api)
  const G = await add({ given_name: '快测加框父', generation: 1, gender: 1 })
  const S1 = await add({ given_name: '快测加框子', generation: 2, gender: 1, father_id: G.id, rank: '行一' })
  const D1 = await add({ given_name: '快测加框女', generation: 2, gender: 2, father_id: G.id, rank: '行二' })
  const S2 = await add({ given_name: '快测加框亡子', generation: 2, gender: 1, father_id: G.id, rank: '行三', death_gregorian: '1950-01-01' })
  const D2 = await add({ given_name: '快测加框亡女', generation: 2, gender: 2, father_id: G.id, rank: '行四', death_gregorian: '已逝' })
  // 过继：生父 G、嗣父 B → 本人挂 B（入继标+圆点）、生父支副本挂 G（出继标+圆点）；已逝 → 两份都该有框
  const B = await add({ given_name: '快测加框嗣父', generation: 1, gender: 1 })
  const X = await add({
    given_name: '快测加框继子', generation: 2, gender: 1, father_id: G.id, rank: '行五',
    death_gregorian: '1960-02-02', adoptions: [{ father_id: B.id, kind: '嗣父' }]
  })
  const SP_D = await api('POST', '/spouses', { member_id: D1.id, surname: '王', given_name: '快测加框婿', type: '正配', sort_order: 1, marital_status: '在婚', son_in_law_type: '入赘' })
  const SP_S = await api('POST', '/spouses', { member_id: S2.id, surname: '赵', given_name: '快测加框媳', type: '正配', sort_order: 1, marital_status: '丧偶' })
  return { G: G.id, S1: S1.id, D1: D1.id, S2: S2.id, D2: D2.id, B: B.id, X: X.id, SP_D: SP_D.id, SP_S: SP_S.id }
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

const login = await loginTo(BASE, PASS)
const api = apiOf(BASE, login)
await api('PUT', '/settings/family-surname', { tree_male_color: '', tree_female_color: '', tree_quick_add: false })
console.log('清理旧测试成员（新）', await cleanup(api))
const f = await seed(api)
console.log('测试成员', JSON.stringify(f))
// 校验过继关系确实入库
const xrow = await api('GET', '/members/' + f.X)
ok((xrow.adoptions || []).length === 1 && xrow.adoptions[0].father_id === f.B && xrow.adoptions[0].kind === '嗣父', '过继关系已落库（本人挂嗣父、生父支另出副本）')

let loginOld = null, apiOld = null, fOld = null
if (OLD) {
  loginOld = await loginTo(OLD, PASS_OLD)
  apiOld = apiOf(OLD, loginOld)
  await apiOld('PUT', '/settings/family-surname', { tree_male_color: '', tree_female_color: '', tree_quick_add: false })
  console.log('清理旧测试成员（老）', await cleanup(apiOld))
  fOld = await seed(apiOld)
  ok(Object.keys(fOld).join(',') === Object.keys(f).join(',') && fOld.G > 0 && f.G > 0, '老/新两库测试成员结构一致（id 可不同，比对已按内容归一）')
}

const b = await chromium.launch({ executablePath: CHROME })
async function makePage(base, d) {
  const ctx = await b.newContext({ viewport: { width: 1600, height: 1100 }, acceptDownloads: true })
  await ctx.addInitScript(([t, u]) => {
    localStorage.setItem('token', t)
    localStorage.setItem('user', JSON.stringify(u))
    if (u && u.id) localStorage.setItem('zupu_sponsor_shown:u' + u.id, '1')
  }, [d.token, d.user])
  const page = await ctx.newPage()
  const errs = []
  page.on('pageerror', e => errs.push(String(e).slice(0, 300)))
  page.on('console', m => { if (m.type() === 'error' && !/favicon|Failed to load resource/.test(m.text())) errs.push('[console] ' + m.text().slice(0, 200)) })
  return { ctx, page, errs, base }
}
const p = await makePage(BASE, login)
const page = p.page
const pOld = OLD ? await makePage(OLD, loginOld) : null
const shot = (name) => page.screenshot({ path: `${SHOTS}/${name}` })
async function openText() {
  await page.goto(BASE + '/texttree', { waitUntil: 'networkidle' })
  await page.waitForTimeout(1800)
  for (let i = 0; i < 4; i++) {
    if (!(await page.locator('.el-dialog:visible').count()) && !(await page.locator('.el-message-box:visible').count())) break
    await page.keyboard.press('Escape'); await sleep(250)
  }
}
async function openTextAt(pg, base) {
  await pg.goto(base + '/texttree', { waitUntil: 'networkidle' })
  await pg.waitForTimeout(1800)
  for (let i = 0; i < 4; i++) {
    if (!(await pg.locator('.el-dialog:visible').count()) && !(await pg.locator('.el-message-box:visible').count())) break
    await pg.keyboard.press('Escape'); await sleep(250)
  }
}

// 「已逝加框」已收进工具栏「⚙ 设置」弹窗（el-dialog，弹窗项 data-setting="deadFrame"）
async function openSettings(pg = page) {
  const dlg = pg.locator('.texttree-settings-dialog')
  if (!(await dlg.isVisible().catch(() => false))) {
    await pg.locator('.tt-settings-btn').click()
    await dlg.waitFor({ state: 'visible', timeout: 5000 })
    await pg.waitForTimeout(250)
  }
}
async function closeSettings(pg = page) {
  const dlg = pg.locator('.texttree-settings-dialog')
  if (await dlg.isVisible().catch(() => false)) {
    // 弹窗底部「关闭」按钮
    await pg.locator('.texttree-settings-dialog .tt-settings-close').click()
    await dlg.waitFor({ state: 'hidden', timeout: 3000 }).catch(() => {})
    await pg.waitForTimeout(120)
  }
}
async function readDeadFrameSwitch(pg = page) {
  await openSettings(pg)
  // 只读该项自己的开关（项内嵌套着子项「已逝加框底色」的开关）
  const checked = await pg.locator('.tt-set-item[data-setting="deadFrame"] > .tt-set-head .el-switch').evaluate(el => el.classList.contains('is-checked')).catch(() => null)
  await closeSettings(pg)
  return checked
}
async function toggleDeadFrame(pg = page) {
  await openSettings(pg)
  await pg.locator('.tt-set-item[data-setting="deadFrame"] > .tt-set-head .el-switch').click()
  await pg.waitForTimeout(400)
  await closeSettings(pg)
}
async function readDeadFrameFillSwitch(pg = page) {
  await openSettings(pg)
  const checked = await pg.locator('.tt-set-item[data-setting="deadFrameFill"] .el-switch').evaluate(el => el.classList.contains('is-checked')).catch(() => null)
  await closeSettings(pg)
  return checked
}
async function toggleDeadFrameFill(pg = page) {
  await openSettings(pg)
  await pg.locator('.tt-set-item[data-setting="deadFrameFill"] .el-switch').click()
  await pg.waitForTimeout(400)
  await closeSettings(pg)
}

// ===== 0) 开关位置/默认值 =====
await openText()
const sw = await page.evaluate(() => {
  const cbs = [...document.querySelectorAll('.toolbar .el-checkbox')].map(c => (c.innerText || '').trim())
  const btn = document.querySelector('.toolbar .tt-settings-btn')
  const wrap = document.querySelector('.canvas-wrap')?.getBoundingClientRect()
  const bar = document.querySelector('.toolbar')?.getBoundingClientRect()
  return {
    cbs,
    btnText: (btn?.innerText || '').trim(),
    btnHasIcon: !!btn?.querySelector('.el-icon svg'),
    toolbarAboveCanvas: !!(bar && wrap && bar.bottom <= wrap.top + 1),
    ls: localStorage.getItem('texttree_dead_frame'),
    boxes: document.querySelectorAll('rect.t-node-box').length
  }
})
ok(sw.cbs.length === 0, `工具栏原 checkbox 已移除（${sw.cbs.join(' / ') || '无'}）`)
ok(sw.btnText === '设置' && sw.btnHasIcon, '工具栏有图标 + 文案「设置」的开关入口')
const deadFrameChecked = await readDeadFrameSwitch()
ok(deadFrameChecked === false, '默认关（设置面板里「已逝加框」未开）')
const panel5 = await (async () => {
  await openSettings()
  const items = await page.evaluate(() => [...document.querySelectorAll('.texttree-settings-dialog .tt-set-item')].map(el => ({
    key: el.dataset.setting, label: (el.querySelector('.tt-set-label')?.textContent || '').trim(),
    checked: !!el.querySelector('.el-switch')?.classList.contains('is-checked'),
    desc: (el.querySelector('.tt-set-desc')?.textContent || '').trim()
  })))
  await closeSettings()
  return items
})()
ok(panel5.length === 5 && panel5.map(x => x.key).join(',') === 'deadBadge,deadFrame,deadFrameFill,showGeneration,showWord', `设置弹窗共 5 项（${panel5.map(x => x.label).join(' / ')}）`)
ok(panel5.find(x => x.key === 'deadFrameFill')?.label === '已逝加框底色' && panel5.find(x => x.key === 'deadFrameFill')?.checked === true, '「已逝加框底色」默认开')
ok(/关闭为纯框线/.test(panel5.find(x => x.key === 'deadFrameFill')?.desc || '') && /打开带底色/.test(panel5.find(x => x.key === 'deadFrameFill')?.desc || ''), '「已逝加框底色」说明：关闭为纯框线，打开带底色')
ok((await readDeadFrameFillSwitch()) === true, '设置面板回显：已逝加框底色=开')
ok(sw.ls === null || sw.ls === '0', `默认未写开启标记（localStorage=${sw.ls}）`)
ok(sw.boxes === 0, `默认关：姓名无框（rect.t-node-box=${sw.boxes}）`)
ok(sw.toolbarAboveCanvas, '设置按钮在工具栏内，不覆盖画布')

// ===== 1) 默认关：节点快照（与老前端比） =====
async function snapAll(pg) {
  return await pg.evaluate(() => {
    const norm = s => String(s || '').replace(/\s+/g, ' ').trim()
    const svg = document.querySelector('.canvas-wrap svg')
    const nodes = [...document.querySelectorAll('.t-node')].map(g => ({
      mid: g.getAttribute('data-mid'), nid: g.getAttribute('data-nid'), copy: g.getAttribute('data-copy'),
      parent: g.getAttribute('data-parent-id'), gender: g.getAttribute('data-gender'), dead: g.getAttribute('data-dead'),
      texts: [...g.querySelectorAll('text')].map(t => ({
        cls: t.getAttribute('class') || '', x: t.getAttribute('x'), y: t.getAttribute('y'),
        size: t.getAttribute('font-size'), fill: t.getAttribute('fill'), text: norm(t.textContent)
      })),
      hit: (() => { const r = g.querySelector('rect.t-node-hit'); return r ? [r.getAttribute('x'), r.getAttribute('y'), r.getAttribute('width'), r.getAttribute('height')] : null })(),
      boxes: g.querySelectorAll('rect.t-node-box').length,
      badge: g.querySelectorAll('.node-dead-badge').length,
      dots: [...g.querySelectorAll('.adopt-dot')].map(c => ({ cx: c.getAttribute('cx'), cy: c.getAttribute('cy'), fill: c.getAttribute('fill'), rel: c.getAttribute('data-rel') }))
    })).sort((a, b2) => String(a.nid).padStart(9, '0').localeCompare(String(b2.nid).padStart(9, '0')) || String(a.copy).localeCompare(String(b2.copy)))
    return {
      nodes,
      paths: [...svg.querySelectorAll('path')].map(x => x.getAttribute('d')),
      svg: [svg.getAttribute('width'), svg.getAttribute('height'), svg.getAttribute('viewBox')],
      text: norm(document.querySelector('.canvas-wrap')?.textContent || '')
    }
  })
}
const snapOffNew = await snapAll(page)
ok(snapOffNew.nodes.length > 0 && snapOffNew.nodes.every(n => n.boxes === 0), `默认关：所有节点无色块框（${snapOffNew.nodes.length} 节点）`)
ok(snapOffNew.nodes.filter(n => n.dead === '1').every(n => n.badge === 1), '默认关：已逝节点仍只有「卒」角标')
ok(snapOffNew.nodes.filter(n => n.dead === '0').every(n => n.badge === 0), '默认关：在世节点无卒标')
await shot('text-dead-frame-01-off.png')

// ===== 2) 打开开关 =====
await toggleDeadFrame()
await page.waitForTimeout(600)
const on = await page.evaluate(() => {
  const gs = [...document.querySelectorAll('.t-node')]
  const info = gs.map(g => {
    const r = (el) => { const b = el.getBoundingClientRect(); return { l: b.left, t: b.top, r: b.right, b: b.bottom, w: b.width, h: b.height } }
    const frame = g.querySelector('rect.t-node-box')
    const names = [...g.querySelectorAll(':scope > text.nm')].map(r)
    const lefts = [...g.querySelectorAll(':scope > text[font-size="12"]')].map(r)
    const marks = [...g.querySelectorAll('.mark-col text')].map(r)
    const dots = [...g.querySelectorAll('.adopt-dot')].map(r)
    const badge = g.querySelector('.node-dead-badge')
    const nameU = names.length ? { l: Math.min(...names.map(x => x.l)), t: Math.min(...names.map(x => x.t)), r: Math.max(...names.map(x => x.r)), b: Math.max(...names.map(x => x.b)) } : null
    const sp = [...g.querySelectorAll(':scope > g text')].map(r)
    const box = frame ? r(frame) : null
    const cs = frame ? getComputedStyle(frame) : null
    const rankEl = [...g.querySelectorAll(':scope > text[font-size="12"]')][0] || null
    return {
      mid: g.getAttribute('data-mid'), nid: g.getAttribute('data-nid'), copy: g.getAttribute('data-copy'), dead: g.getAttribute('data-dead'), gender: g.getAttribute('data-gender'),
      box, nameU, lefts, marks, dots, sp, badge: badge ? r(badge) : null,
      fill: cs?.fill, stroke: cs?.stroke, boxCount: g.querySelectorAll('rect.t-node-box').length,
      nameColor: names.length ? getComputedStyle(g.querySelector(':scope > text.nm')).fill : null,
      text: (g.textContent || '').replace(/\s+/g, ''),
      boxBeforeRank: !!(frame && rankEl && (frame.compareDocumentPosition(rankEl) & Node.DOCUMENT_POSITION_FOLLOWING))
    }
  })
  return { info, ls: localStorage.getItem('texttree_dead_frame') }
})
ok(on.ls === '1', '打开开关 → localStorage 记住「1」')
ok((await readDeadFrameSwitch()) === true, '打开开关 → 设置面板回显已逝加框开')
const deads = on.info.filter(n => n.dead === '1')
const alives = on.info.filter(n => n.dead === '0')
ok(deads.length > 0 && deads.every(n => n.boxCount === 1), `已逝节点全部加框（${deads.filter(n => n.boxCount === 1).length}/${deads.length}）`)
ok(alives.length > 0 && alives.every(n => n.boxCount === 0), `在世节点不加框（${alives.filter(n => n.boxCount === 0).length}/${alives.length}）`)
const noOverlap = (a, b2) => a && b2 && !(a.r <= b2.l + 0.5 || b2.r <= a.l + 0.5 || a.b <= b2.t + 0.5 || b2.b <= a.t + 0.5)
const cover = deads.every(n => n.box && n.nameU && n.box.l <= n.nameU.l + 0.5 && n.box.r >= n.nameU.r - 0.5 && n.box.t <= n.nameU.t + 0.5 && n.box.b >= n.nameU.b - 0.5)
ok(cover, '框覆盖竖排姓名整列（每字都在框内）')
const blocked = deads.flatMap(n => [
  ...n.lefts.filter(x => x.w > 0 && noOverlap(n.box, x)).map(() => ({ n: n.nid, of: '排行/女' })),
  ...n.marks.filter(x => x.w > 0 && noOverlap(n.box, x)).map(() => ({ n: n.nid, of: '过继标记' })),
  ...n.dots.filter(x => x.w > 0 && noOverlap(n.box, x)).map(() => ({ n: n.nid, of: '过继圆点' })),
  ...(n.badge && n.badge.w > 0 && noOverlap(n.box, n.badge) ? [{ n: n.nid, of: '卒标' }] : []),
  ...n.sp.filter(x => x.w > 0 && noOverlap(n.box, x)).map(() => ({ n: n.nid, of: '配偶文字' }))
])
ok(blocked.length === 0, `框不压排行/女/过继标记/圆点/卒标/配偶（越界 ${blocked.length} 处）` + (blocked.length ? '：' + JSON.stringify(blocked.slice(0, 3)) : ''))
ok(deads.every(n => n.boxBeforeRank), '框在 DOM 中位于排行/姓名等文字之前（文字绘于框之上）')
// 颜色：已逝淡底 + 性别描边
const infoOf = (id) => on.info.filter(n => Number(n.mid) === Number(id))
const s2 = infoOf(f.S2)[0], d2 = infoOf(f.D2)[0], s1 = infoOf(f.S1)[0], d1 = infoOf(f.D1)[0]
ok(s2 && s2.fill === rgb('#d9cbb6') && s2.stroke === rgb('#8c5a3c'), `已逝儿子框：淡底 ${s2?.fill} / 描边 ${s2?.stroke}`)
ok(d2 && d2.fill === rgb('#e2cbd2') && d2.stroke === rgb('#c18490'), `已逝女儿框：淡底 ${d2?.fill} / 描边 ${d2?.stroke}`)
ok(s1 && s1.nameColor === rgb('#3a3226') && d1 && d1.nameColor === rgb('#94354b'), `在世姓名文字色不变（子 ${s1?.nameColor} / 女 ${d1?.nameColor}）`)
ok(s2 && s2.nameColor === rgb('#7a6a52') && d2 && d2.nameColor === rgb('#783242'), `已逝姓名文字色不变（子 ${s2?.nameColor} / 女 ${d2?.nameColor}）`)
// 过继副本：两份都已逝、都加框；圆点/标记仍在
const xs = infoOf(f.X)
ok(xs.length === 2 && xs.every(n => n.dead === '1' && n.boxCount === 1), `过继已逝者两份副本都加框（${xs.length} 份）`)
ok(xs.every(n => n.marks.length > 0 && n.dots.length > 0 && n.text.includes('继')), '副本仍保留入继/出继标记与同色圆点')
const dotsOn = xs.map(n => n.dots.map(d => d.fill))
// 配偶标签
const s2node = infoOf(f.S2)[0], d1node = infoOf(f.D1)[0]
ok(s2node && s2node.text.includes('正配') && s2node.text.includes('快测加框媳'), '已逝儿子的配偶标签仍显示（正配 + 姓名）')
ok(d1node && d1node.text.includes('入赘'), '女儿配偶「入赘」标签仍在')
await shot('text-dead-frame-02-on.png')
// 放大近景
for (let i = 0; i < 5; i++) { await page.locator('.toolbar button:has-text("放大")').click(); await sleep(100) }
await page.waitForTimeout(400)
await shot('text-dead-frame-03-on-zoom.png')
// 拖动/缩放不破坏
const afterZoom = await page.evaluate(() => ({ w: document.querySelector('.canvas-wrap svg')?.getAttribute('width'), boxes: document.querySelectorAll('rect.t-node-box').length, dead: document.querySelectorAll('.t-node[data-dead="1"]').length }))
ok(Number(afterZoom.w) > Number(snapOffNew.svg[0]) && afterZoom.boxes === afterZoom.dead && afterZoom.boxes > 0, `放大后框仍在且比例不变（svg 宽 ${snapOffNew.svg[0]} → ${afterZoom.w}）`)
const panOf = () => page.evaluate(() => { const w = document.querySelector('.canvas-wrap'); return { x: w.scrollLeft, y: w.scrollTop, tr: document.querySelector('.stage')?.style.transform || '' } })
const beforeDrag = await panOf()
await page.mouse.move(600, 650); await page.mouse.down(); await page.mouse.move(800, 750, { steps: 6 }); await page.mouse.up(); await page.waitForTimeout(300)
const afterDrag = await panOf()
ok(afterDrag.x !== beforeDrag.x || afterDrag.y !== beforeDrag.y || afterDrag.tr !== beforeDrag.tr, `拖动平移正常（scroll ${beforeDrag.x},${beforeDrag.y}/${beforeDrag.tr} → ${afterDrag.x},${afterDrag.y}/${afterDrag.tr}）`)
await page.locator('.toolbar button:has-text("复位")').click(); await sleep(500)

// ===== 3) 刷新与持久化 =====
await page.reload({ waitUntil: 'networkidle' }); await page.waitForTimeout(1800)
const reloaded = await page.evaluate(() => ({
  ls: localStorage.getItem('texttree_dead_frame'),
  boxes: document.querySelectorAll('rect.t-node-box').length,
  dead: document.querySelectorAll('.t-node[data-dead="1"]').length
}))
ok((await readDeadFrameSwitch()) === true && reloaded.ls === '1', '刷新后开关保持（localStorage=1，面板回显开）')
ok(reloaded.boxes === reloaded.dead && reloaded.boxes > 0, `刷新后已逝带框仍生效（${reloaded.boxes}/${reloaded.dead}）`)
// 只影响本页：宝塔式没有该开关、也无 t-node-box
await page.goto(BASE + '/tree', { waitUntil: 'networkidle' }); await page.waitForTimeout(1800)
const otherView = await page.evaluate(() => ({
  hasSwitch: [...document.querySelectorAll('.toolbar .el-checkbox')].some(c => (c.innerText || '').includes('已逝加框')) || !!document.querySelector('.toolbar .tt-settings-btn'),
  boxes: document.querySelectorAll('rect.t-node-box').length,
  ls: localStorage.getItem('texttree_dead_frame')
}))
ok(!otherView.hasSwitch && otherView.boxes === 0, '其它视图（宝塔式）无此开关、不受影响')
await page.goto(BASE + '/texttree', { waitUntil: 'networkidle' }); await page.waitForTimeout(1800)

// ===== 4) 颜色跟当前配色设置走（已逝淡底/性别描边随主色推导） =====
await api('PUT', '/settings/family-surname', { tree_male_color: '', tree_female_color: '#dde7fa' })
await page.reload({ waitUntil: 'networkidle' }); await page.waitForTimeout(1800)
const blue = await page.evaluate((ids) => {
  const one = (id) => {
    const g = document.querySelector(`.t-node[data-mid="${id}"]`)
    const f = g?.querySelector('rect.t-node-box')
    return f ? { fill: getComputedStyle(f).fill, stroke: getComputedStyle(f).stroke } : null
  }
  return { d2: one(ids.D2), s2: one(ids.S2), d1: one(ids.D1) }
}, f)
ok(blue.d2 && blue.d2.fill === rgb('#c5d3ee') && blue.d2.stroke === rgb('#7c99d1'), `女儿换蓝：已逝女儿框跟着变（淡底 ${blue.d2?.fill} / 描边 ${blue.d2?.stroke}）`)
ok(blue.s2 && blue.s2.fill === rgb('#d9cbb6') && blue.s2.stroke === rgb('#8c5a3c'), '只换女儿色：已逝儿子框不变')
ok(blue.d1 === null, '在世女儿仍不加框')
await shot('text-dead-frame-04-color-follow.png')
await api('PUT', '/settings/family-surname', { tree_male_color: '', tree_female_color: '' })
await page.reload({ waitUntil: 'networkidle' }); await page.waitForTimeout(1800)

const OPEN = async (text) => {
  await page.locator('.toolbar .el-dropdown > button, .toolbar .el-dropdown button').first().click()
  await sleep(250)
  return page.locator('.el-dropdown-menu__item').filter({ hasText: text }).first()
}
async function downloadBy(text, file) {
  const item = await OPEN(text)
  const [dl] = await Promise.all([page.waitForEvent('download', { timeout: 30000 }), item.click()])
  await dl.saveAs(file)
  return file
}
const DEAD_FILL_RGB = { sonDead: [217, 203, 182], daughterDead: [226, 203, 210] }
const ALIVE_FILL_RGB = { sonAlive: [232, 213, 184], daughterAlive: [246, 220, 226] }
// ===== 4.5) 已逝加框底色开关：关=纯框线（只有描边、无 fill），开=淡底+描边；三态刷新保持 =====
ok((await readDeadFrameFillSwitch()) === true, '刷新后「已逝加框底色」默认开（旧用户未设置过保持带底色）')
await toggleDeadFrameFill()
const fillOff = await page.evaluate(() => {
  const gs = [...document.querySelectorAll('.t-node')]
  return {
    ls: localStorage.getItem('texttree_dead_frame_fill'),
    lsFrame: localStorage.getItem('texttree_dead_frame'),
    boxes: document.querySelectorAll('rect.t-node-box').length,
    dead: document.querySelectorAll('.t-node[data-dead="1"]').length,
    info: gs.filter(g => g.getAttribute('data-dead') === '1').map(g => {
      const f = g.querySelector('rect.t-node-box')
      const cs = f ? getComputedStyle(f) : null
      return { mid: g.getAttribute('data-mid'), fill: cs?.fill, stroke: cs?.stroke, attrFill: f?.getAttribute('fill'), attrStroke: f?.getAttribute('stroke'), counts: g.querySelectorAll('rect.t-node-box').length }
    }),
    aliveBoxes: gs.filter(g => g.getAttribute('data-dead') === '0').reduce((n, g) => n + g.querySelectorAll('rect.t-node-box').length, 0)
  }
})
ok(fillOff.ls === '0' && fillOff.lsFrame === '1', '关底色 → localStorage「1/0/…」：加框=1、底色=0')
ok(fillOff.boxes === fillOff.dead && fillOff.boxes > 0 && fillOff.info.every(x => x.counts === 1 && x.attrFill === 'none'), `关底色：框仍在但 fill=none（${fillOff.boxes}/${fillOff.dead}）`)
ok(fillOff.info.every(x => x.fill === 'none'), `关底色：计算样式 fill=none（${[...new Set(fillOff.info.map(x => x.fill))].join(' / ')}）`)
ok(fillOff.info.every(x => x.stroke !== 'none' && x.attrStroke && x.attrStroke !== 'none'), `关底色：描边仍在（${[...new Set(fillOff.info.map(x => x.stroke))].join(' / ')}）`)
ok(fillOff.info.find(x => Number(x.mid) === f.S2)?.stroke === rgb('#8c5a3c') && fillOff.info.find(x => Number(x.mid) === f.D2)?.stroke === rgb('#c18490'), '关底色：仍按性别描边（男 #8c5a3c / 女 #c18490）')
ok(fillOff.aliveBoxes === 0, '关底色：在世仍无框')
const nameColorsOff = await page.evaluate(() => [...document.querySelectorAll('.t-node')].filter(g => g.getAttribute('data-dead') === '1').map(g => getComputedStyle(g.querySelector(':scope > text.nm')).fill))
ok(nameColorsOff.includes(rgb('#7a6a52')) && nameColorsOff.includes(rgb('#783242')), `关底色：已逝姓名文字色不变（${[...new Set(nameColorsOff)].join(' / ')}）`)
await shot('text-dead-frame-05-fill-off.png')
await openSettings()
await page.locator('.tt-set-item[data-setting="deadFrameFill"]').screenshot({ path: `${SHOTS}/text-dead-frame-06-settings-fill-off.png` }).catch(() => {})
await closeSettings()
await page.reload({ waitUntil: 'networkidle' }); await page.waitForTimeout(1800)
const fillOffReload = await page.evaluate(() => ({
  ls: localStorage.getItem('texttree_dead_frame_fill'),
  boxes: document.querySelectorAll('rect.t-node-box').length,
  dead: document.querySelectorAll('.t-node[data-dead="1"]').length,
  fills: [...new Set([...document.querySelectorAll('rect.t-node-box')].map(r => getComputedStyle(r).fill))],
  strokes: [...new Set([...document.querySelectorAll('rect.t-node-box')].map(r => getComputedStyle(r).stroke))]
}))
ok(fillOffReload.ls === '0' && fillOffReload.boxes === fillOffReload.dead && fillOffReload.fills.every(x => x === 'none'), `刷新后关底色保持（框 ${fillOffReload.boxes}/${fillOffReload.dead}，fill=none）`)
ok(fillOffReload.strokes.length > 0 && !fillOffReload.strokes.includes('none'), '刷新后关底色：描边仍在')
ok((await readDeadFrameFillSwitch()) === false && (await readDeadFrameSwitch()) === true, '刷新后设置面板回显：加框开 / 底色关')
// 关底色时导出：SVG 框 fill=none + 描边；PNG 无已逝底色；打印/无限画布 PDF 跟随
const svgFillOff = await downloadBy('SVG', path.join(OUT, 'dead-frame-fill-off.svg'))
const svgFillOffText = fs.readFileSync(svgFillOff, 'utf8')
const boxTags = (svgFillOffText.match(/<rect[^>]*class="t-node-box"[^>]*>/g) || [])
ok(boxTags.length === fillOffReload.dead && boxTags.length > 0, `关底色 SVG：t-node-box=${boxTags.length} 个`)
ok(boxTags.every(t => /fill="none"/.test(t)) && boxTags.every(t => /stroke="(?:#8c5a3c|#c18490)"/.test(t)), '关底色 SVG：每个框 fill="none" 且保留性别描边')
ok(!boxTags.some(t => /fill="#(?:d9cbb6|e2cbd2)"/.test(t)), '关底色 SVG：框内无已逝淡底 fill')
const pngFillOff = await downloadBy('PNG', path.join(OUT, 'dead-frame-fill-off.png'))
const pngFillOffStats = pxStats(pngFillOff, { ...DEAD_FILL_RGB, ...ALIVE_FILL_RGB })
ok(Object.values(pngFillOffStats).every(n => n === 0), `关底色 PNG：无任何姓名底色（${JSON.stringify(pngFillOffStats)}）`)
let printFillOffPages = -1
{
  const item = await OPEN('PDF（打印用）')
  const popupPromise = page.waitForEvent('popup', { timeout: 15000 })
  await item.click()
  const popup = await popupPromise
  await popup.waitForLoadState('domcontentloaded'); await popup.waitForTimeout(400)
  const pi = await popup.evaluate(() => ({
    boxes: document.querySelectorAll('rect.t-node-box').length,
    fills: [...new Set([...document.querySelectorAll('rect.t-node-box')].map(r => r.getAttribute('fill')))],
    strokes: [...new Set([...document.querySelectorAll('rect.t-node-box')].map(r => r.getAttribute('stroke')))],
    badges: document.querySelectorAll('.node-dead-badge').length
  }))
  ok(pi.boxes > 0 && pi.fills.length === 1 && pi.fills[0] === 'none' && pi.strokes.length > 0 && pi.badges > 0, `关底色打印 PDF：框 ${pi.boxes} 个全 fill=none，描边仍在（${pi.strokes.join(' / ')}）`)
  const fpdf = path.join(OUT, 'dead-frame-fill-off-print.pdf')
  await popup.pdf({ path: fpdf, printBackground: true })
  printFillOffPages = pdfPages(fpdf)
  ok(printFillOffPages > 0, `关底色打印 PDF 可渲染（${printFillOffPages} 页）`)
  await popup.close(); await sleep(300)
}
{
  const cp = await downloadBy('无限画布 PDF', path.join(OUT, 'dead-frame-fill-off-canvas.pdf'))
  const cpng = path.join(OUT, 'dead-frame-fill-off-canvas.png')
  execFileSync('gs', ['-q', '-dNOPAUSE', '-dBATCH', '-sDEVICE=png16m', '-r200', `-sOutputFile=${cpng}`, cp])
  const cs = pxStats(cpng, DEAD_FILL_RGB, 3)
  ok(pdfPages(cp) === 1 && fs.statSync(cp).size > 1000 && cs.sonDead === 0 && cs.daughterDead === 0, `关底色无限画布 PDF：无已逝底色像素（${JSON.stringify(cs)}）`)
}
// 再打开底色 → 回到淡底+描边（改前外观），并刷新保持
await toggleDeadFrameFill()
const fillBack = await page.evaluate(() => ({
  ls: localStorage.getItem('texttree_dead_frame_fill'),
  boxes: document.querySelectorAll('rect.t-node-box').length,
  dead: document.querySelectorAll('.t-node[data-dead="1"]').length,
  fills: [...new Set([...document.querySelectorAll('rect.t-node-box')].map(r => getComputedStyle(r).fill))],
  strokes: [...new Set([...document.querySelectorAll('rect.t-node-box')].map(r => getComputedStyle(r).stroke))]
}))
ok(fillBack.ls === '1' && fillBack.boxes === fillBack.dead && fillBack.boxes > 0, '再开底色：localStorage=1，框仍在')
ok(fillBack.fills.includes(rgb('#d9cbb6')) && fillBack.fills.includes(rgb('#e2cbd2')) && fillBack.strokes.includes(rgb('#8c5a3c')) && fillBack.strokes.includes(rgb('#c18490')), `再开底色：淡底+描边恢复（fill ${fillBack.fills.join(' / ')}）`)
await shot('text-dead-frame-07-fill-on.png')
await page.reload({ waitUntil: 'networkidle' }); await page.waitForTimeout(1800)
const fillBackReload = await page.evaluate(() => ({
  ls: localStorage.getItem('texttree_dead_frame_fill'),
  fills: [...new Set([...document.querySelectorAll('rect.t-node-box')].map(r => getComputedStyle(r).fill))]
}))
ok(fillBackReload.ls === '1' && fillBackReload.fills.includes(rgb('#d9cbb6')) && fillBackReload.fills.includes(rgb('#e2cbd2')), '刷新后开底色保持（淡底回来）')

// ===== 5) 导出：PNG / SVG / 打印 PDF / 无限画布 PDF 都带框 =====
const pngOn = await downloadBy('PNG', path.join(OUT, 'dead-frame-on.png'))
const pngOnStats = pxStats(pngOn, { ...DEAD_FILL_RGB, ...ALIVE_FILL_RGB })
ok(pngOnStats.sonDead > 20 && pngOnStats.daughterDead > 20, `PNG：已逝框底色像素在（${JSON.stringify(pngOnStats)}）`)
ok(pngOnStats.sonAlive === 0 && pngOnStats.daughterAlive === 0, `PNG：在世姓名仍无底色（${pngOnStats.sonAlive}/${pngOnStats.daughterAlive}）`)
const svgOn = await downloadBy('SVG', path.join(OUT, 'dead-frame-on.svg'))
const svgText = fs.readFileSync(svgOn, 'utf8')
const svgBoxes = (svgText.match(/class="t-node-box"/g) || []).length
ok(svgBoxes >= 3 && svgText.includes('fill="#d9cbb6"') && svgText.includes('fill="#e2cbd2"'), `SVG：t-node-box=${svgBoxes} 含已逝淡底`)
ok(svgText.includes('stroke="#8c5a3c"') && svgText.includes('stroke="#c18490"'), 'SVG：框描边（性别描边）保留')
ok(!svgText.includes('fill="#e8d5b8"') && !svgText.includes('fill="#f6dce2"'), 'SVG：在世底色未出现')
ok((svgText.match(/class="node-dead-badge"/g) || []).length === svgText.match(/data-dead="1"/g)?.length, 'SVG：卒标数量 = 已逝节点数')
// 打印 PDF
let printPages = -1
{
  const item = await OPEN('PDF（打印用）')
  const popupPromise = page.waitForEvent('popup', { timeout: 15000 })
  await item.click()
  const popup = await popupPromise
  await popup.waitForLoadState('domcontentloaded'); await popup.waitForTimeout(400)
  const pi = await popup.evaluate(() => ({
    boxes: document.querySelectorAll('rect.t-node-box').length,
    fills: [...new Set([...document.querySelectorAll('rect.t-node-box')].map(r => r.getAttribute('fill')))],
    badges: document.querySelectorAll('.node-dead-badge').length
  }))
  ok(pi.boxes > 0 && pi.fills.includes('#d9cbb6') && pi.fills.includes('#e2cbd2') && pi.badges > 0, `打印 PDF：内容带框（${pi.boxes} 框 / ${pi.badges} 卒标）`)
  const fpdf = path.join(OUT, 'dead-frame-print.pdf')
  await popup.pdf({ path: fpdf, printBackground: true })
  printPages = pdfPages(fpdf)
  ok(printPages > 0, `打印 PDF 可渲染（${printPages} 页）`)
  await popup.close(); await sleep(300)
}
// 无限画布 PDF
let canvasPages = -1
{
  const cp = await downloadBy('无限画布 PDF', path.join(OUT, 'dead-frame-canvas.pdf'))
  canvasPages = pdfPages(cp)
  ok(fs.statSync(cp).size > 1000 && canvasPages === 1, `无限画布 PDF 导出成功（${canvasPages} 页 · ${fs.statSync(cp).size} B）`)
  const cpng = path.join(OUT, 'dead-frame-canvas.png')
  execFileSync('gs', ['-q', '-dNOPAUSE', '-dBATCH', '-sDEVICE=png16m', '-r200', `-sOutputFile=${cpng}`, cp])
  const cs = pxStats(cpng, DEAD_FILL_RGB, 3)
  ok(cs.sonDead > 20 && cs.daughterDead > 20, `无限画布 PDF 渲染后已逝框底色像素在（${JSON.stringify(cs)}）`)
}

// ===== 6) 关掉 → 导出也不带框（改前基线）；老前端对比 =====
await toggleDeadFrame()
await page.waitForTimeout(500)
const offAgain = await page.evaluate(() => ({ boxes: document.querySelectorAll('rect.t-node-box').length, ls: localStorage.getItem('texttree_dead_frame') }))
ok(offAgain.boxes === 0 && offAgain.ls === '0', '再关掉：框全部消失，localStorage=0')
const svgOff = await downloadBy('SVG', path.join(OUT, 'dead-frame-off.svg'))
const svgOffText = fs.readFileSync(svgOff, 'utf8')
ok(!svgOffText.includes('t-node-box'), '关掉后 SVG 导出无框')
const pngOff = await downloadBy('PNG', path.join(OUT, 'dead-frame-off.png'))
const pngOffStats = pxStats(pngOff, { ...DEAD_FILL_RGB, ...ALIVE_FILL_RGB })
ok(Object.values(pngOffStats).every(n => n === 0), `关掉后 PNG 无任何姓名底色（${JSON.stringify(pngOffStats)}）`)
// 打印/无限画布页数（关，与老前端比）
let printPagesOff = -1, canvasPagesOff = -1
{
  const item = await OPEN('PDF（打印用）')
  const popup = await (async () => { const pp = page.waitForEvent('popup', { timeout: 15000 }); await item.click(); return pp })()
  await popup.waitForLoadState('domcontentloaded'); await popup.waitForTimeout(400)
  const fp = path.join(OUT, 'dead-frame-off-print.pdf')
  await popup.pdf({ path: fp, printBackground: true })
  printPagesOff = pdfPages(fp)
  await popup.close(); await sleep(300)
  const cp = await downloadBy('无限画布 PDF', path.join(OUT, 'dead-frame-off-canvas.pdf'))
  canvasPagesOff = pdfPages(cp)
}
ok(printPagesOff > 0 && canvasPagesOff > 0, `默认关导出页数：打印 ${printPagesOff} 页 / 无限画布 ${canvasPagesOff} 页`)

let baseline = null
if (pOld) {
  const o = pOld.page
  await openTextAt(o, OLD)
  const offOld = await o.evaluate(() => {
    const norm = s => String(s || '').replace(/\s+/g, ' ').trim()
    const nodes = [...document.querySelectorAll('.t-node')].map(g => ({
      mid: g.getAttribute('data-mid'), nid: g.getAttribute('data-nid'), copy: g.getAttribute('data-copy'), parent: g.getAttribute('data-parent-id'),
      texts: [...g.querySelectorAll('text')].map(t => ({ x: t.getAttribute('x'), y: t.getAttribute('y'), size: t.getAttribute('font-size'), fill: t.getAttribute('fill'), text: norm(t.textContent) })),
      badge: g.querySelectorAll('.node-dead-badge').length,
      dots: [...g.querySelectorAll('.adopt-dot')].map(c => ({ cx: c.getAttribute('cx'), cy: c.getAttribute('cy'), fill: c.getAttribute('fill') }))
    })).sort((a, b2) => String(a.nid).padStart(9, '0').localeCompare(String(b2.nid).padStart(9, '0')) || String(a.copy).localeCompare(String(b2.copy)))
    return { nodes, paths: [...document.querySelectorAll('.canvas-wrap svg path')].map(x => x.getAttribute('d')), svg: [document.querySelector('.canvas-wrap svg')?.getAttribute('width'), document.querySelector('.canvas-wrap svg')?.getAttribute('height'), document.querySelector('.canvas-wrap svg')?.getAttribute('viewBox')] }
  })
  // 过继关系色号按 member_adoptions.id 取模；两库反复造/删后 id 序列可能不同 → 基线只比几何/文字，不比过继标记与圆点的具体色号
  const stripText = (t) => ({ x: t.x, y: t.y, size: t.size, fill: t.size === '11' ? '*' : t.fill, text: t.text })
  const strip = (s) => JSON.stringify({ nodes: s.nodes.map(n => ({ copy: n.copy, texts: (n.texts || []).map(stripText), badge: n.badge, dots: (n.dots || []).map(d => ({ cx: d.cx, cy: d.cy })) })), paths: s.paths, svg: s.svg })
  ok(strip(offOld) === strip(snapOffNew), `默认关：与改前老前端逐项一致（${offOld.nodes.length} 节点 / ${offOld.paths.length} 连线）`)
  if (strip(offOld) !== strip(snapOffNew)) {
    fs.writeFileSync(path.join(OUT, 'baseline-off-old.json'), JSON.stringify(strip(offOld), null, 1))
    fs.writeFileSync(path.join(OUT, 'baseline-off-new.json'), JSON.stringify(strip(snapOffNew), null, 1))
  }
  // 老前端导出页数
  async function exportPages(pg, tag) {
    const openItem = async (text) => {
      await pg.locator('.toolbar .el-dropdown > button, .toolbar .el-dropdown button').first().click()
      await sleep(250)
      return pg.locator('.el-dropdown-menu__item').filter({ hasText: text }).first()
    }
    const itC = await openItem('无限画布 PDF')
    const [dl] = await Promise.all([pg.waitForEvent('download', { timeout: 30000 }), itC.click()])
    const f1 = path.join(OUT, `baseline-${tag}-canvas.pdf`); await dl.saveAs(f1)
    await sleep(300)
    const it = await openItem('PDF（打印用）')
    const pp = pg.waitForEvent('popup', { timeout: 15000 }); await it.click()
    const pop = await pp; await pop.waitForLoadState('domcontentloaded'); await pop.waitForTimeout(400)
    const f2 = path.join(OUT, `baseline-${tag}-print.pdf`); await pop.pdf({ path: f2, printBackground: true })
    const r = { canvas: pdfPages(f1), print: pdfPages(f2) }
    await pop.close(); await sleep(250)
    return r
  }
  const oldPages = await exportPages(o, 'old')
  baseline = { oldPages, newPagesOff: { canvas: canvasPagesOff, print: printPagesOff }, newPagesOn: { canvas: canvasPages, print: printPages } }
  ok(oldPages.canvas === canvasPagesOff && oldPages.print === printPagesOff, `关闭状态导出页数与老前端一致（无限画布 ${oldPages.canvas}→${canvasPagesOff} / 打印 ${oldPages.print}→${printPagesOff}）`)
}

// ===== 7) 方位快捷添加 / 虚拟滚动 不破坏 =====
await api('PUT', '/settings/family-surname', { tree_quick_add: true })
await page.reload({ waitUntil: 'networkidle' }); await page.waitForTimeout(1800)
await toggleDeadFrame(); await page.waitForTimeout(400)
const gDead = page.locator(`.t-node[data-mid="${f.S2}"]`).first()
await gDead.click(); await page.waitForTimeout(500)
const quick = await page.evaluate(() => ({ rings: document.querySelectorAll('.quick-selected-ring').length, boxes: document.querySelectorAll('rect.t-node-box').length }))
ok(quick.rings > 0 && quick.boxes > 0, `方位快捷添加：选中高亮框仍出（ring=${quick.rings}），已逝框不受影响`)
ok((await page.locator('.el-dialog:visible').count()) === 0, '方位快捷添加未弹意外对话框')
await api('PUT', '/settings/family-surname', { tree_quick_add: false })
// 虚拟滚动：加 16 个子女把画布拉宽
for (let i = 0; i < 16; i++) {
  await addMember(api)({ given_name: `快测加框众${i + 1}`, generation: 2, gender: 1, father_id: f.G, rank: `行${i + 6}` })
}
await page.reload({ waitUntil: 'networkidle' }); await page.waitForTimeout(1800)
const virtual = await page.evaluate(() => ({ rendered: document.querySelectorAll('.t-node').length, ids: [...document.querySelectorAll('.t-node')].map(g => g.getAttribute('data-nid')) }))
ok(virtual.rendered > 0 && virtual.rendered < 38, `虚拟滚动：初始只渲染可视区节点（${virtual.rendered} 个）`)
await page.evaluate(() => { const w = document.querySelector('.canvas-wrap'); w.scrollLeft = w.scrollWidth; w.dispatchEvent(new Event('scroll')) })
await page.waitForTimeout(600)
const scrolled = await page.evaluate(() => ({ rendered: document.querySelectorAll('.t-node').length, ids: [...document.querySelectorAll('.t-node')].map(g => g.getAttribute('data-nid')), boxes: document.querySelectorAll('rect.t-node-box').length, dead: document.querySelectorAll('.t-node[data-dead="1"]').length }))
ok(scrolled.ids.some(id => !virtual.ids.includes(id)), `滚动后渲染新节点（${virtual.rendered} → ${scrolled.rendered}）`)
ok(scrolled.boxes === scrolled.dead, `滚动后仍每个已逝节点一个框（${scrolled.boxes}/${scrolled.dead}）`)

ok(p.errs.length === 0 && (!pOld || pOld.errs.length === 0), '页面无 JS 报错' + (p.errs.length || pOld?.errs?.length ? '：' + [...p.errs, ...(pOld?.errs || [])].slice(0, 3).join(' | ') : ''))

await b.close()
await cleanup(api)
await api('PUT', '/settings/family-surname', { tree_male_color: '', tree_female_color: '', tree_quick_add: false })
if (apiOld) { await cleanup(apiOld); await apiOld('PUT', '/settings/family-surname', { tree_male_color: '', tree_female_color: '', tree_quick_add: false }) }
fs.writeFileSync(path.join(OUT, 'dead-frame.json'), JSON.stringify({
  ok: fail.length === 0, fail, seed: f,
  pages: { printPagesOn: printPages, canvasPagesOn: canvasPages, printPagesOff, canvasPagesOff, baseline },
  nodeCount: snapOffNew.nodes.length, deadBoxCount: deads.length, aliveCount: alives.length
}, null, 2))
console.log(fail.length ? `\n=== 有失败项：${fail.length} ===\n` + fail.join('\n') : '\n=== 全部通过 ===')
process.exit(fail.length ? 1 : 0)
