#!/usr/bin/env node
// 纯文字连线（/texttree）「⚙ 设置」弹窗真浏览器 e2e：
//   · 工具栏原 checkbox（世代/字辈、已逝加框）已移除，改成一个图标 + 文案「设置」按钮 → 打开 el-dialog 弹窗
//   · 弹窗标题「纯文字连线设置」，5 项：显示「卒」角标（默认开）/ 已逝加框（默认关）/ 已逝加框底色（默认开，**已逝加框的子项**）/ 世代（默认开）/ 字辈（默认开），每项带说明
//   · 子项层级：「已逝加框底色」缩进在「已逝加框」下面（左侧竖线 + 小字号）；加框关时子项禁用置灰但保留底色设置，开加框后恢复可点
//   · 关闭方式：右上角 X / 底部「关闭」/ 点遮罩 / Esc；关闭后无残留浮层；移动端宽度适配
//   · 每项立即生效、localStorage 持久化（刷新后保持）；键见 utils/textTreeSettings.js；「恢复默认」回默认五项
//   · 导出 PNG / SVG / 打印 PDF / 无限画布 PDF 跟随当前开关（内容级校验）
//   · PDF 页数记录默认基线：开关只影响可见元素、不改布局 → 页数应不变
// 用法：BASE=http://localhost:18832 USER_NAME=admin PASS=... node tools/e2e-text-settings.mjs
import { chromium } from '/vol1/@appshare/dsh/tools/node_modules/playwright/index.mjs'
import fs from 'node:fs'
import path from 'node:path'
import { execFileSync } from 'node:child_process'

const CHROME = process.env.CHROME || '/vol1/@appshare/dsh/dsh_home/.cache/ms-playwright/chromium_headless_shell-1255/chrome-headless-shell-linux64/chrome-headless-shell'
const BASE = process.env.BASE || 'http://localhost:18832'
const USER = process.env.USER_NAME || 'admin'
const PASS = process.env.PASS || ''
const SHOTS = process.env.SHOT_DIR || '/vol1/1000/开发/zupu/docs/screenshots'
const OUT = process.env.OUT_DIR || '/vol1/@appshare/dsh/buildtmp/tt-settings/exports'
if (!PASS) { console.error('缺少 PASS 环境变量'); process.exit(1) }
fs.mkdirSync(SHOTS, { recursive: true })
fs.mkdirSync(OUT, { recursive: true })

const fail = []
const ok = (cond, msg) => { console.log((cond ? '✅ ' : '❌ ') + msg); if (!cond) fail.push(msg) }
const sleep = ms => new Promise(r => setTimeout(r, ms))
const KEYS = {
  deadBadge: 'texttree_dead_badge',
  deadFrame: 'texttree_dead_frame',
  deadFrameFill: 'texttree_dead_frame_fill',
  showGeneration: 'texttree_show_generation',
  showWord: 'texttree_show_word'
}
const KEY_LIST = Object.values(KEYS)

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
  const ids = (list || []).filter(m => String(m.name || '').includes('快测设置')).map(m => m.id).sort((a, b) => b - a)
  for (const id of ids) { try { await api('DELETE', '/members/' + id) } catch (e) { /* ignore */ } }
  return ids.length
}
const addMember = (api) => async (fields) => {
  const payload = { surname: '李', record_type: '内纪', clan_type: '本生', gender: 1, generation: 21, ...fields }
  payload.name = (payload.surname || '') + (payload.given_name || '')
  return api('POST', '/members', payload)
}
async function seed(api) {
  const add = addMember(api)
  // 放在 21/22 世：与测试库既有 21 世成员同处两行，画布小、PDF 稳定；字辈用「甲/乙」（测试库既有张甲/张乙也含这两字，故文本校验按计数差值）
  const G = await add({ given_name: '快测设置父', generation: 21, gender: 1, generation_word: '甲' })
  const B = await add({ given_name: '快测设置嗣父', generation: 21, gender: 1, generation_word: '甲' })
  const D1 = await add({ given_name: '快测设置女', generation: 22, gender: 2, father_id: G.id, rank: '行一', generation_word: '乙' })
  const S2 = await add({ given_name: '快测设置亡子', generation: 22, gender: 1, father_id: G.id, rank: '行二', death_gregorian: '1950-01-01', generation_word: '乙' })
  const D2 = await add({ given_name: '快测设置亡女', generation: 22, gender: 2, father_id: G.id, rank: '行三', death_gregorian: '已逝', generation_word: '乙' })
  const X = await add({
    given_name: '快测设置继子', generation: 22, gender: 1, father_id: G.id, rank: '行四',
    death_gregorian: '1960-02-02', generation_word: '乙', adoptions: [{ father_id: B.id, kind: '嗣父' }]
  })
  const SP_D = await api('POST', '/spouses', { member_id: D1.id, surname: '王', given_name: '快测设置婿', type: '正配', sort_order: 1, marital_status: '在婚', son_in_law_type: '入赘' })
  const SP_S = await api('POST', '/spouses', { member_id: S2.id, surname: '赵', given_name: '快测设置媳', type: '正配', sort_order: 1, marital_status: '丧偶' })
  return { G: G.id, B: B.id, D1: D1.id, S2: S2.id, D2: D2.id, X: X.id, SP_D: SP_D.id, SP_S: SP_S.id }
}

const pdfPages = (file) => {
  try {
    const out = execFileSync('gs', ['-q', '-dNODISPLAY', '-dNOSAFER', '-c', `(${file}) (r) file runpdfbegin pdfpagecount = quit`], { encoding: 'utf8' })
    return parseInt(out.trim(), 10)
  } catch (e) { return -1 }
}
const pdfText = (file) => {
  const out = file + '.txt'
  execFileSync('gs', ['-q', '-dNOPAUSE', '-dBATCH', '-sDEVICE=txtwrite', `-sOutputFile=${out}`, file], { encoding: 'utf8' })
  return fs.readFileSync(out, 'utf8')
}
const normTxt = (s) => String(s || '').replace(/\s+/g, '')
const wordCount = (txt) => { let n = 0; for (const ch of normTxt(txt)) if (ch === '甲' || ch === '乙') n++; return n }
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
const pngDiff = (a, b, thr = 8) => JSON.parse(execFileSync('python3', ['-c', `
import sys, json
from PIL import Image, ImageChops
a=Image.open(sys.argv[1]).convert('RGB'); b=Image.open(sys.argv[2]).convert('RGB')
if a.size != b.size:
    print(json.dumps({'sameSize': False, 'a': a.size, 'b': b.size})); sys.exit()
d=ImageChops.difference(a,b)
r,g,bl=d.split()
mx=ImageChops.lighter(ImageChops.lighter(r,g),bl)
mask=mx.point(lambda v: 255 if v > int(sys.argv[3]) else 0)
print(json.dumps({'sameSize': True, 'count': mask.histogram()[255], 'bbox': mask.getbbox(), 'size': a.size}))
`, a, b, String(thr)], { encoding: 'utf8' }).trim())
const countClass = (svg, cls) => (svg.match(new RegExp(`class="${cls}"`, 'g')) || []).length
const groupTexts = (svg, cls) => {
  const m = svg.match(new RegExp(`<g[^>]*class="${cls}"[^>]*>([\\s\\S]*?)</g>`))
  if (!m) return []
  return [...m[1].matchAll(/<text[^>]*>([\s\S]*?)<\/text>/g)].map(x => x[1])
}

const login = await loginTo(BASE, PASS)
const api = apiOf(BASE, login)
await api('PUT', '/settings/family-surname', { tree_male_color: '', tree_female_color: '', tree_quick_add: false })
console.log('清理旧测试成员', await cleanup(api))
const f = await seed(api)
console.log('测试成员', JSON.stringify(f))
const xrow = await api('GET', '/members/' + f.X)
ok((xrow.adoptions || []).length === 1 && xrow.adoptions[0].father_id === f.B, '过继关系已落库（设置面板改动不影响挂树数据）')

const b = await chromium.launch({ executablePath: CHROME })
const ctx = await b.newContext({ viewport: { width: 1600, height: 1100 }, acceptDownloads: true })
await ctx.addInitScript(([t, u]) => {
  localStorage.setItem('token', t)
  localStorage.setItem('user', JSON.stringify(u))
  if (u && u.id) localStorage.setItem('zupu_sponsor_shown:u' + u.id, '1')
}, [login.token, login.user])
const page = await ctx.newPage()
const errs = []
page.on('pageerror', e => errs.push(String(e).slice(0, 300)))
page.on('console', m => { if (m.type() === 'error' && !/favicon|Failed to load resource/.test(m.text())) errs.push('[console] ' + m.text().slice(0, 200)) })
const shot = (name) => page.screenshot({ path: `${SHOTS}/${name}` })
async function openText() {
  await page.goto(BASE + '/texttree', { waitUntil: 'networkidle' })
  await page.waitForTimeout(1500)
  for (let i = 0; i < 4; i++) {
    if (!(await page.locator('.el-dialog:visible').count()) && !(await page.locator('.el-message-box:visible').count())) break
    await page.keyboard.press('Escape'); await sleep(250)
  }
}
const DIALOG = '.texttree-settings-dialog'
const panelVisible = () => page.locator(`${DIALOG} .tt-settings`).isVisible().catch(() => false)
async function openPanel() {
  if (!(await panelVisible())) {
    await page.locator('.tt-settings-btn').click()
    await page.locator(DIALOG).waitFor({ state: 'visible', timeout: 5000 })
    await page.locator(`${DIALOG} .tt-settings`).waitFor({ state: 'visible', timeout: 5000 })
    await sleep(250)
  }
}
async function closePanel() {
  if (await panelVisible()) {
    // 弹窗底部「关闭」按钮（右上角 X / 遮罩 / Esc 另有断言）
    await page.locator(`${DIALOG} .tt-settings-close`).click()
    await page.locator(DIALOG).waitFor({ state: 'hidden', timeout: 3000 }).catch(() => {})
    await sleep(120)
  }
}
async function panelSwitches() {
  await openPanel()
  const st = await page.evaluate(() => Object.fromEntries(
    [...document.querySelectorAll('.tt-set-item')].map(el => [el.dataset.setting, !!el.querySelector('.el-switch')?.classList.contains('is-checked')])
  ))
  await closePanel()
  return st
}
async function childFillState() {
  await openPanel()
  const r = await page.evaluate(() => {
    const item = document.querySelector('.texttree-settings-dialog .tt-set-item[data-setting="deadFrameFill"]')
    const sw = item?.querySelector('.el-switch')
    return {
      visible: !!item && item.getBoundingClientRect().height > 0,
      checked: !!sw?.classList.contains('is-checked'),
      disabled: !!sw?.classList.contains('is-disabled'),
      itemDisabled: !!item?.classList.contains('is-disabled'),
      ls: localStorage.getItem('texttree_dead_frame_fill')
    }
  })
  await closePanel()
  return r
}
async function toggle(key) {
  await openPanel()
  // 只点该项自己的开关：deadFrame 项内还嵌套着子项 deadFrameFill 的开关
  await page.locator(`.tt-set-item[data-setting="${key}"] > .tt-set-head .el-switch`).click()
  await sleep(350)
  await closePanel()
}
async function setToggle(key, want) {
  const st = await panelSwitches()
  if (!!st[key] !== !!want) await toggle(key)
}
async function domState() {
  return await page.evaluate((keys) => {
    const svg = document.querySelector('.canvas-wrap svg')
    const ls = {}
    for (const [name, key] of Object.entries(keys)) ls[name] = localStorage.getItem(key)
    return {
      badges: document.querySelectorAll('.node-dead-badge').length,
      dead: document.querySelectorAll('.t-node[data-dead="1"]').length,
      boxes: document.querySelectorAll('rect.t-node-box').length,
      genLabels: [...document.querySelectorAll('.tt-gen-labels text')].map(t => t.textContent),
      wordLabels: [...document.querySelectorAll('.tt-word-labels text')].map(t => t.textContent),
      nodes: document.querySelectorAll('.t-node').length,
      svgW: svg ? Number(svg.getAttribute('width')) : 0,
      svgH: svg ? Number(svg.getAttribute('height')) : 0,
      ls
    }
  }, KEYS)
}
async function reloadText() {
  await page.reload({ waitUntil: 'networkidle' })
  await page.waitForTimeout(1400)
  for (let i = 0; i < 4; i++) {
    if (!(await page.locator('.el-dialog:visible').count())) break
    await page.keyboard.press('Escape'); await sleep(250)
  }
}
async function exportItem(text) {
  await page.locator('.toolbar .el-dropdown > button, .toolbar .el-dropdown button').first().click()
  await sleep(250)
  return page.locator('.el-dropdown-menu__item').filter({ hasText: text }).first()
}
async function downloadBy(text, file) {
  const item = await exportItem(text)
  const [dl] = await Promise.all([page.waitForEvent('download', { timeout: 30000 }), item.click()])
  await dl.saveAs(file)
  return file
}
async function printPdf(file) {
  const item = await exportItem('PDF（打印用）')
  const pp = page.waitForEvent('popup', { timeout: 15000 })
  await item.click()
  const popup = await pp
  await popup.waitForLoadState('domcontentloaded'); await popup.waitForTimeout(400)
  const info = await popup.evaluate(() => ({
    boxes: document.querySelectorAll('rect.t-node-box').length,
    badges: document.querySelectorAll('.node-dead-badge').length,
    gen: document.querySelectorAll('.tt-gen-labels').length,
    genTexts: [...document.querySelectorAll('.tt-gen-labels text')].map(t => t.textContent),
    word: document.querySelectorAll('.tt-word-labels').length,
    wordTexts: [...document.querySelectorAll('.tt-word-labels text')].map(t => t.textContent),
    boxFills: [...new Set([...document.querySelectorAll('rect.t-node-box')].map(r => r.getAttribute('fill')))]
  }))
  await popup.pdf({ path: file, printBackground: true })
  await popup.close(); await sleep(250)
  return info
}
const DEAD_FILL_RGB = { sonDead: [217, 203, 182], daughterDead: [226, 203, 210] }
const BADGE_RGB = { badge: [111, 98, 81] }
const deadFillsTotal = (s) => (s.sonDead || 0) + (s.daughterDead || 0)

// ===== 0) 工具栏：原 checkbox 已移除，设置按钮明显可点 =====
await openText()
await page.evaluate((keys) => { for (const k of keys) localStorage.removeItem(k) }, KEY_LIST)
await reloadText()
const ui = await page.evaluate(() => {
  const bar = document.querySelector('.toolbar')
  const btn = bar?.querySelector('.tt-settings-btn')
  const wrap = document.querySelector('.canvas-wrap')?.getBoundingClientRect()
  const barRect = bar?.getBoundingClientRect()
  return {
    checkboxes: bar ? bar.querySelectorAll('.el-checkbox').length : -1,
    legacyText: !!bar && /世代\/字辈/.test(bar.innerText || ''),
    btnText: (btn?.innerText || '').trim(),
    btnHasIcon: !!btn?.querySelector('.el-icon svg'),
    btnPrimary: !!btn?.classList.contains('el-button--primary'),
    toolbarAboveCanvas: !!(barRect && wrap && barRect.bottom <= wrap.top + 1),
    buttons: [...(bar?.querySelectorAll('button') || [])].map(x => (x.innerText || '').trim())
  }
})
ok(ui.checkboxes === 0, `工具栏原 checkbox 已移除（剩 ${ui.checkboxes} 个）`)
ok(!ui.legacyText, '工具栏不再有「世代/字辈」旧文案')
ok(ui.btnText === '设置' && ui.btnHasIcon, `设置按钮明显可点：图标 + 文案「${ui.btnText}」`)
ok(ui.btnPrimary, '设置按钮使用主色描边（primary plain），可点性明显')
ok(ui.toolbarAboveCanvas, '设置按钮在工具栏内，不覆盖画布')
const s0 = await domState()
ok(s0.ls.deadBadge === null && s0.ls.deadFrame === null && s0.ls.deadFrameFill === null && s0.ls.showGeneration === null && s0.ls.showWord === null, '初始未写 localStorage（走默认值，含新键 texttree_dead_frame_fill）')
ok(s0.nodes > 0 && s0.dead > 0, `测试树已渲染（${s0.nodes} 节点 / ${s0.dead} 已逝）`)
ok(s0.badges === s0.dead && s0.badges > 0, `默认：已逝都带「卒」角标（${s0.badges}/${s0.dead}）`)
ok(s0.boxes === 0, '默认：已逝不加框')
ok(s0.genLabels.includes('21世') && s0.genLabels.includes('22世'), `默认：右侧世代标签在（${s0.genLabels.join(' / ')}）`)
ok(s0.wordLabels.includes('甲') && s0.wordLabels.includes('乙'), `默认：右侧字辈标签在（${s0.wordLabels.join(' / ')}）`)

// ===== 1) 弹窗 5 项 + 默认值 + 说明 + 关闭方式 =====
await openPanel()
const panel = await page.evaluate(() => {
  const dlg = document.querySelector('.texttree-settings-dialog')
  const box = dlg?.getBoundingClientRect()
  const roleEl = dlg?.closest('[role="dialog"]')
  return {
    items: [...document.querySelectorAll('.texttree-settings-dialog .tt-set-item')].map(el => ({
      key: el.dataset.setting,
      label: (el.querySelector('.tt-set-label')?.textContent || '').trim(),
      desc: (el.querySelector('.tt-set-desc')?.textContent || '').trim(),
      checked: !!el.querySelector('.el-switch')?.classList.contains('is-checked')
    })),
    title: (document.querySelector('.texttree-settings-dialog .el-dialog__title')?.textContent || '').trim(),
    foot: (document.querySelector('.texttree-settings-dialog .tt-settings-foot')?.textContent || '').trim(),
    isDialog: !!roleEl && roleEl.getAttribute('aria-modal') === 'true',
    ariaLabel: roleEl?.getAttribute('aria-label') || '',
    visible: !!dlg && !!box && box.width > 0 && box.height > 0 && getComputedStyle(dlg).display !== 'none',
    headerClose: !!document.querySelector('.texttree-settings-dialog .el-dialog__headerbtn'),
    footerButtons: [...document.querySelectorAll('.texttree-settings-dialog .el-dialog__footer button')].map(b => (b.textContent || '').trim()),
    hasPopover: !!document.querySelector('.texttree-settings-popper') || !!document.querySelector('.el-popover')
  }
})
ok(panel.items.length === 5, `设置弹窗有 5 项（${panel.items.map(x => x.label).join(' / ')}）`)
ok(panel.items.map(x => x.key).join(',') === 'deadBadge,deadFrame,deadFrameFill,showGeneration,showWord', '弹窗项顺序：卒标 / 已逝加框 / 已逝加框底色 / 世代 / 字辈')
ok(panel.items.every(x => x.desc.length >= 8), '每项都有说明文字')
ok(panel.items.find(x => x.key === 'deadBadge')?.label.includes('卒') && panel.items.find(x => x.key === 'deadBadge')?.checked === true, '显示「卒」角标：默认开')
ok(panel.items.find(x => x.key === 'deadFrame')?.checked === false, '已逝加框：默认关')
ok(panel.items.find(x => x.key === 'deadFrameFill')?.label === '已逝加框底色' && panel.items.find(x => x.key === 'deadFrameFill')?.checked === true, '已逝加框底色：默认开（= 改前带底色外观）')
ok(/纯框线/.test(panel.items.find(x => x.key === 'deadFrameFill')?.desc || '') && /底色/.test(panel.items.find(x => x.key === 'deadFrameFill')?.desc || ''), '已逝加框底色有「关闭为纯框线，打开带底色」说明')
ok(panel.items.find(x => x.key === 'showGeneration')?.checked === true, '世代：默认开')
ok(panel.items.find(x => x.key === 'showWord')?.checked === true, '字辈：默认开')
ok(panel.isDialog && panel.visible, '设置以 el-dialog 弹窗打开（role=dialog + aria-modal 且可见）')
ok(panel.ariaLabel === '纯文字连线设置', `弹窗无障碍名称与标题一致（${panel.ariaLabel}）`)
ok(panel.title === '纯文字连线设置', `弹窗标题「纯文字连线设置」（实际：${panel.title}）`)
ok(panel.headerClose, '弹窗右上角有关闭 X')
ok(panel.footerButtons.includes('关闭') && panel.footerButtons.includes('恢复默认'), `弹窗底部按钮齐全（${panel.footerButtons.join(' / ')}）`)
ok(!panel.hasPopover, '设置不再是 popover 浮层（无 .el-popover/.texttree-settings-popper）')
ok(/导出/.test(panel.foot), '弹窗内导出说明齐全')
// 1b) 父子层级：已逝加框底色是已逝加框的子选项（缩进在它下面；加框关时禁用置灰）
const hierarchy = await page.evaluate(() => {
  const dlg = document.querySelector('.texttree-settings-dialog')
  const parent = dlg?.querySelector('.tt-set-item[data-setting="deadFrame"]')
  const child = dlg?.querySelector('.tt-set-item[data-setting="deadFrameFill"]')
  if (!parent || !child) return null
  const pr = parent.getBoundingClientRect(), cr = child.getBoundingClientRect()
  const pl = parent.querySelector('.tt-set-label'), cl = child.querySelector('.tt-set-label')
  const cs = getComputedStyle(child)
  const sw = child.querySelector('.el-switch'), psw = parent.querySelector('.el-switch')
  return {
    nested: parent.contains(child),
    parentOf: child.dataset.parent || '',
    directChild: child.parentElement === parent,
    indent: cr.left - pr.left,
    parentLabelLeft: pl ? pl.getBoundingClientRect().left : 0,
    childLabelLeft: cl ? cl.getBoundingClientRect().left : 0,
    parentLabelFont: pl ? parseFloat(getComputedStyle(pl).fontSize) : 0,
    childLabelFont: cl ? parseFloat(getComputedStyle(cl).fontSize) : 0,
    borderLeft: parseFloat(cs.borderLeftWidth),
    childSwitchDisabled: !!sw?.classList.contains('is-disabled'),
    parentSwitchDisabled: !!psw?.classList.contains('is-disabled'),
    childItemDisabled: child.classList.contains('is-disabled'),
    childChecked: !!sw?.classList.contains('is-checked')
  }
})
ok(hierarchy && hierarchy.nested && hierarchy.directChild && hierarchy.parentOf === 'deadFrame', '「已逝加框底色」DOM 上嵌套在「已逝加框」项内（子选项）')
ok(hierarchy && hierarchy.indent >= 8 && hierarchy.childLabelLeft > hierarchy.parentLabelLeft + 6, `子选项左缩进（项 ${Math.round(hierarchy?.indent || 0)}px / 文字 ${Math.round((hierarchy?.childLabelLeft || 0) - (hierarchy?.parentLabelLeft || 0))}px）`)
ok(hierarchy && hierarchy.childLabelFont < hierarchy.parentLabelFont, `子选项字号更小（${hierarchy?.childLabelFont}px < ${hierarchy?.parentLabelFont}px）`)
ok(hierarchy && hierarchy.borderLeft >= 2, `子选项左侧有竖线（border-left ${hierarchy?.borderLeft}px）`)
ok(hierarchy && hierarchy.childSwitchDisabled && hierarchy.childItemDisabled && !hierarchy.parentSwitchDisabled, '已逝加框默认关：子项禁用置灰（父项自身仍可点）')
ok(hierarchy && hierarchy.childChecked === true, '已逝加框关时子项仍显示底色设置=开（保留用户设置）')
await shot('texttree-settings-01-default.png')
// 关闭方式：Esc / 右上角 X / 点遮罩 / 底部「关闭」，关闭后都不能残留浮层
await page.keyboard.press('Escape')
await page.locator(DIALOG).waitFor({ state: 'hidden', timeout: 3000 }).catch(() => {})
await sleep(150)
ok(!(await page.locator(DIALOG).isVisible().catch(() => false)) && (await page.locator('.el-overlay:visible').count()) === 0, 'Esc 可关闭弹窗，且无残留浮层')
await openPanel()
await page.locator(`${DIALOG} .el-dialog__headerbtn`).click()
await page.locator(DIALOG).waitFor({ state: 'hidden', timeout: 3000 }).catch(() => {})
await sleep(150)
ok(!(await page.locator(DIALOG).isVisible().catch(() => false)) && (await page.locator('.el-overlay:visible').count()) === 0, '右上角 X 可关闭弹窗，且无残留浮层')
await openPanel()
await page.mouse.click(4, 4)
await page.locator(DIALOG).waitFor({ state: 'hidden', timeout: 3000 }).catch(() => {})
await sleep(150)
ok(!(await page.locator(DIALOG).isVisible().catch(() => false)) && (await page.locator('.el-overlay:visible').count()) === 0, '点遮罩可关闭弹窗，且无残留浮层')
await openPanel()
await closePanel()
ok(!(await page.locator(DIALOG).isVisible().catch(() => false)) && (await page.locator('.el-overlay:visible').count()) === 0, '底部「关闭」可关闭弹窗，且无残留浮层')

// ===== 2) 默认导出基线（卒标/世代/字辈开，已逝加框关） =====
const svgDef = await downloadBy('SVG', path.join(OUT, 'settings-default.svg'))
const svgDefText = fs.readFileSync(svgDef, 'utf8')
ok(countClass(svgDefText, 'node-dead-badge') === s0.dead && s0.dead > 0, `默认 SVG：卒标 ${countClass(svgDefText, 'node-dead-badge')} 个 = 已逝节点数`)
ok(countClass(svgDefText, 't-node-box') === 0, '默认 SVG：无已逝框')
ok(countClass(svgDefText, 'tt-gen-labels') === 1 && groupTexts(svgDefText, 'tt-gen-labels').includes('21世') && groupTexts(svgDefText, 'tt-gen-labels').includes('22世'), '默认 SVG：世代标签在')
ok(countClass(svgDefText, 'tt-word-labels') === 1 && groupTexts(svgDefText, 'tt-word-labels').includes('甲') && groupTexts(svgDefText, 'tt-word-labels').includes('乙'), '默认 SVG：字辈标签在')
const pngDef = await downloadBy('PNG', path.join(OUT, 'settings-default.png'))
const pngDefStats = pxStats(pngDef, { ...BADGE_RGB, ...DEAD_FILL_RGB })
ok((pngDefStats.badge || 0) > 20, `默认 PNG：卒标像素在（${pngDefStats.badge}）`)
ok(deadFillsTotal(pngDefStats) === 0, `默认 PNG：已逝框底色像素为 0（${deadFillsTotal(pngDefStats)}）`)
const printDef = await printPdf(path.join(OUT, 'settings-default-print.pdf'))
const printDefPages = pdfPages(path.join(OUT, 'settings-default-print.pdf'))
ok(printDef.badges === s0.dead && printDef.boxes === 0 && printDef.gen === 1 && printDef.word === 1, `默认打印 PDF：卒标 ${printDef.badges} / 框 ${printDef.boxes} / 世代组 ${printDef.gen} / 字辈组 ${printDef.word}`)
ok(printDef.genTexts.includes('21世') && printDef.genTexts.includes('22世') && printDef.wordTexts.includes('甲') && printDef.wordTexts.includes('乙'), '默认打印 PDF 内容：世代 21世/22世、字辈 甲/乙 在')
ok(printDefPages > 0, `默认打印 PDF 可渲染（${printDefPages} 页）`)
const printDefTxt = normTxt(pdfText(path.join(OUT, 'settings-default-print.pdf')))
ok(printDefTxt.includes('卒') && printDefTxt.includes('21世') && printDefTxt.includes('22世') && printDefTxt.includes('甲') && printDefTxt.includes('乙'), '默认打印 PDF 文本：含「卒」/「21世」「22世」/「甲」「乙」')
const printDefPng = path.join(OUT, 'settings-default-print.png')
execFileSync('gs', ['-q', '-dNOPAUSE', '-dBATCH', '-dFirstPage=1', '-dLastPage=1', '-sDEVICE=png16m', '-r150', `-sOutputFile=${printDefPng}`, path.join(OUT, 'settings-default-print.pdf')])
const printDefStats = pxStats(printDefPng, { ...BADGE_RGB, ...DEAD_FILL_RGB }, 3)
ok((printDefStats.badge || 0) > 20 && deadFillsTotal(printDefStats) === 0, `默认打印 PDF 渲染：卒标在（${printDefStats.badge}）/ 已逝框为 0`)
const canvasDef = await downloadBy('无限画布 PDF', path.join(OUT, 'settings-default-canvas.pdf'))
const canvasDefPages = pdfPages(canvasDef)
const canvasDefTxt = normTxt(pdfText(canvasDef))
ok(canvasDefPages === 1, `默认无限画布 PDF 1 页（${canvasDefPages}）`)
ok(canvasDefTxt.includes('卒') && canvasDefTxt.includes('21世') && canvasDefTxt.includes('22世') && canvasDefTxt.includes('甲') && canvasDefTxt.includes('乙'), '默认无限画布 PDF 文本：含「卒」/世代/字辈')
const canvasDefPng = path.join(OUT, 'settings-default-canvas.png')
execFileSync('gs', ['-q', '-dNOPAUSE', '-dBATCH', '-sDEVICE=png16m', '-r200', `-sOutputFile=${canvasDefPng}`, canvasDef])
const canvasDefStats = pxStats(canvasDefPng, { ...BADGE_RGB, ...DEAD_FILL_RGB }, 3)
ok((canvasDefStats.badge || 0) > 20 && deadFillsTotal(canvasDefStats) === 0, `默认无限画布 PDF 渲染：卒标在（${canvasDefStats.badge}）/ 框为 0`)

// ===== 3) 逐项开关：立即生效 + 刷新持久化 =====
// 3.1 卒角标
await toggle('deadBadge')
let st = await domState()
ok(st.badges === 0 && st.dead > 0 && st.ls.deadBadge === '0', `关「卒」角标：角标消失（${st.badges}），localStorage=0`)
ok(st.genLabels.length === 2 && st.wordLabels.length === 2 && st.boxes === 0, '关卒标不影响世代/字辈/已逝加框')
await shot('texttree-settings-02-badge-off.png')
await reloadText()
st = await domState()
ok(st.badges === 0 && st.ls.deadBadge === '0', '刷新后关卒标保持（角标仍无，localStorage=0）')
let sw = await panelSwitches()
ok(sw.deadBadge === false, '刷新后设置面板回显：卒标关')
await toggle('deadBadge')
st = await domState()
ok(st.badges === st.dead && st.badges > 0 && st.ls.deadBadge === '1', `再开卒标：角标回来（${st.badges}/${st.dead}），localStorage=1`)
await reloadText()
st = await domState()
ok(st.badges === st.dead && st.badges > 0 && st.ls.deadBadge === '1', '刷新后开卒标保持')

// 3.2 已逝加框
await toggle('deadFrame')
st = await domState()
ok(st.boxes === st.dead && st.boxes > 0 && st.ls.deadFrame === '1', `开已逝加框：已逝都加框（${st.boxes}/${st.dead}），localStorage=1`)
ok(st.badges === st.dead, '开已逝加框不影响卒标')
await shot('texttree-settings-03-frame-on.png')
let cf = await childFillState()
ok(cf.visible && !cf.disabled && !cf.itemDisabled && cf.checked && (cf.ls === null || cf.ls === '1'), '开已逝加框：底色子项可点（值保持开；未写过键=默认开）')
await openPanel()
await shot('texttree-settings-08-child-enabled.png')
await closePanel()
await reloadText()
st = await domState()
ok(st.boxes === st.dead && st.ls.deadFrame === '1', '刷新后已逝加框保持')
sw = await panelSwitches()
ok(sw.deadFrame === true, '刷新后设置面板回显：已逝加框开')
await toggle('deadFrame')
st = await domState()
ok(st.boxes === 0 && st.ls.deadFrame === '0', '关已逝加框：框消失，localStorage=0')
cf = await childFillState()
ok(cf.visible && cf.disabled && cf.itemDisabled && cf.checked && (cf.ls === null || cf.ls === '1'), '关已逝加框：底色子项立即禁用置灰并保留值=开')
await reloadText()
st = await domState()
ok(st.boxes === 0 && st.ls.deadFrame === '0', '刷新后关已逝加框保持')

// 3.2b 已逝加框底色（默认开；关=纯框线，开=带底色）
await toggle('deadFrame')
await toggle('deadFrameFill')
st = await domState()
ok(st.boxes === st.dead && st.boxes > 0 && st.ls.deadFrameFill === '0', `关已逝加框底色：框仍在（${st.boxes}/${st.dead}），localStorage=0`)
const fillOff = await page.evaluate(() => [...document.querySelectorAll('rect.t-node-box')].map(r => ({ fill: getComputedStyle(r).fill, stroke: getComputedStyle(r).stroke })))
ok(fillOff.length > 0 && fillOff.every(f => f.fill === 'none' && f.stroke !== 'none'), `关底色：所有框 fill=none、描边仍在（${fillOff.length} 个）`)
await shot('texttree-settings-07-fill-off.png')
await reloadText()
st = await domState()
ok(st.boxes === st.dead && st.ls.deadFrameFill === '0' && st.ls.deadFrame === '1', '刷新后关底色保持（框仍在，localStorage=0）')
sw = await panelSwitches()
ok(sw.deadFrameFill === false && sw.deadFrame === true, '刷新后设置面板回显：已逝加框开 / 底色关')
await toggle('deadFrame')
cf = await childFillState()
ok(cf.disabled && cf.itemDisabled && cf.checked === false && cf.ls === '0', '加框关：底色子项禁用置灰且仍记住底色=关')
await toggle('deadFrame')
cf = await childFillState()
ok(!cf.disabled && cf.checked === false && cf.ls === '0', '再开加框：底色仍=关（纯框线），子项恢复可改')
await toggle('deadFrameFill')
st = await domState()
ok(st.ls.deadFrameFill === '1' && st.boxes === st.dead, '再开底色：localStorage=1')
const fillOn = await page.evaluate(() => [...document.querySelectorAll('rect.t-node-box')].map(r => getComputedStyle(r).fill))
ok(fillOn.length > 0 && fillOn.every(f => f !== 'none' && f !== 'rgba(0, 0, 0, 0)'), `再开底色：框有淡底（${[...new Set(fillOn)].join(' / ')}）`)
await toggle('deadFrame')
st = await domState()
ok(st.boxes === 0 && st.ls.deadFrame === '0', '底色开时关已逝加框：框仍全部消失')
await reloadText()
cf = await childFillState()
ok(cf.disabled && cf.itemDisabled && cf.checked && cf.ls === '1', '刷新后加框关：底色子项禁用置灰但仍保留=开')
await toggle('deadFrame')
cf = await childFillState()
ok(!cf.disabled && cf.checked && cf.ls === '1', '再打开加框：底色子项恢复可点且值仍=开（没丢）')
await toggle('deadFrame')

// 3.3 世代
await toggle('showGeneration')
st = await domState()
ok(st.genLabels.length === 0 && st.wordLabels.length === 2 && st.ls.showGeneration === '0', `关世代：世代标签消失（${st.genLabels.length}），字辈仍在（${st.wordLabels.length}）`)
await reloadText()
st = await domState()
ok(st.genLabels.length === 0 && st.ls.showGeneration === '0', '刷新后关世代保持')
sw = await panelSwitches()
ok(sw.showGeneration === false && sw.showWord === true, '刷新后设置面板回显：世代关 / 字辈开')
await toggle('showGeneration')
st = await domState()
ok(st.genLabels.length === 2 && st.ls.showGeneration === '1', '再开世代：标签回来')
await reloadText()
st = await domState()
ok(st.genLabels.length === 2 && st.ls.showGeneration === '1', '刷新后开世代保持')

// 3.4 字辈
await toggle('showWord')
st = await domState()
ok(st.wordLabels.length === 0 && st.genLabels.length === 2 && st.ls.showWord === '0', `关字辈：字辈标签消失（${st.wordLabels.length}），世代仍在（${st.genLabels.length}）`)
await reloadText()
st = await domState()
ok(st.wordLabels.length === 0 && st.ls.showWord === '0', '刷新后关字辈保持')
await toggle('showWord')
st = await domState()
ok(st.wordLabels.length === 2 && st.ls.showWord === '1', '再开字辈：标签回来')
await reloadText()
st = await domState()
ok(st.wordLabels.length === 2 && st.ls.showWord === '1', '刷新后开字辈保持')

// ===== 4) 混合状态导出跟随：卒标关 / 已逝加框开 / 世代关 / 字辈开 =====
await setToggle('deadBadge', false)
await setToggle('deadFrame', true)
await setToggle('showGeneration', false)
await setToggle('showWord', true)
st = await domState()
ok(st.badges === 0 && st.boxes === st.dead && st.genLabels.length === 0 && st.wordLabels.length === 2, `混合状态 DOM：卒标 0 / 框 ${st.boxes}/${st.dead} / 世代 0 / 字辈 2`)
ok(st.ls.deadBadge === '0' && st.ls.deadFrame === '1' && st.ls.showGeneration === '0' && st.ls.showWord === '1' && st.ls.deadFrameFill === '1', '混合状态 5 个 localStorage 键值正确（新键=1 带底色）')
await openPanel()
await shot('texttree-settings-04-mixed.png')
await closePanel()

const svgMix = await downloadBy('SVG', path.join(OUT, 'settings-mixed.svg'))
const svgMixText = fs.readFileSync(svgMix, 'utf8')
ok(countClass(svgMixText, 'node-dead-badge') === 0, '混合 SVG：无卒标')
ok(countClass(svgMixText, 't-node-box') === st.dead && st.dead > 0, `混合 SVG：已逝框 ${countClass(svgMixText, 't-node-box')} 个`)
ok(countClass(svgMixText, 'tt-gen-labels') === 0 && !svgMixText.includes('>21世<') && !svgMixText.includes('>22世<'), '混合 SVG：无世代标签')
ok(countClass(svgMixText, 'tt-word-labels') === 1 && groupTexts(svgMixText, 'tt-word-labels').includes('甲') && groupTexts(svgMixText, 'tt-word-labels').includes('乙'), '混合 SVG：字辈标签仍在')
const svgWidth = Number((svgMixText.match(/<svg[^>]*\swidth="(\d+(?:\.\d+)?)"/) || [])[1] || 0)
ok(svgWidth > 0, `混合 SVG 内容宽 ${svgWidth}`)

const pngMix = await downloadBy('PNG', path.join(OUT, 'settings-mixed.png'))
const pngMixStats = pxStats(pngMix, { ...BADGE_RGB, ...DEAD_FILL_RGB })
ok((pngMixStats.badge || 0) === 0, `混合 PNG：卒标像素 0（${pngMixStats.badge}）`)
ok(deadFillsTotal(pngMixStats) > 20, `混合 PNG：已逝框底色像素在（${deadFillsTotal(pngMixStats)}）`)

const printMix = await printPdf(path.join(OUT, 'settings-mixed-print.pdf'))
const printMixPages = pdfPages(path.join(OUT, 'settings-mixed-print.pdf'))
ok(printMix.badges === 0 && printMix.boxes === st.dead && printMix.gen === 0 && printMix.genTexts.length === 0 && printMix.word === 1 && printMix.wordTexts.includes('甲') && printMix.wordTexts.includes('乙'), `混合打印 PDF DOM：卒标 ${printMix.badges} / 框 ${printMix.boxes} / 世代组 ${printMix.gen} / 字辈组 ${printMix.word}`)
const printMixTxt = normTxt(pdfText(path.join(OUT, 'settings-mixed-print.pdf')))
ok(!printMixTxt.includes('卒') && !printMixTxt.includes('21世') && !printMixTxt.includes('22世') && printMixTxt.includes('甲') && printMixTxt.includes('乙'), '混合打印 PDF 文本：无卒/世代，字辈仍在')
ok(printMixPages === printDefPages, `打印 PDF 页数不变（基线 ${printDefPages} → 混合 ${printMixPages}）`)
const printMixPng = path.join(OUT, 'settings-mixed-print.png')
execFileSync('gs', ['-q', '-dNOPAUSE', '-dBATCH', '-dFirstPage=1', '-dLastPage=1', '-sDEVICE=png16m', '-r150', `-sOutputFile=${printMixPng}`, path.join(OUT, 'settings-mixed-print.pdf')])
const printMixStats = pxStats(printMixPng, { ...BADGE_RGB, ...DEAD_FILL_RGB }, 3)
ok((printMixStats.badge || 0) === 0 && deadFillsTotal(printMixStats) > 20, `混合打印 PDF 渲染：卒标 0 / 框在（${deadFillsTotal(printMixStats)}）`)

const canvasMix = await downloadBy('无限画布 PDF', path.join(OUT, 'settings-mixed-canvas.pdf'))
const canvasMixPages = pdfPages(canvasMix)
const canvasMixTxt = normTxt(pdfText(canvasMix))
ok(canvasMixPages === 1 && canvasMixPages === canvasDefPages, `混合无限画布 PDF 仍 1 页（${canvasMixPages}）`)
ok(!canvasMixTxt.includes('卒') && !canvasMixTxt.includes('21世') && !canvasMixTxt.includes('22世') && canvasMixTxt.includes('甲') && canvasMixTxt.includes('乙'), '混合无限画布 PDF 文本：无卒/世代，字辈仍在')
const canvasMixPng = path.join(OUT, 'settings-mixed-canvas.png')
execFileSync('gs', ['-q', '-dNOPAUSE', '-dBATCH', '-sDEVICE=png16m', '-r200', `-sOutputFile=${canvasMixPng}`, canvasMix])
const canvasMixStats = pxStats(canvasMixPng, { ...BADGE_RGB, ...DEAD_FILL_RGB }, 3)
ok((canvasMixStats.badge || 0) === 0 && deadFillsTotal(canvasMixStats) > 20, `混合无限画布 PDF 渲染：卒标 0 / 框在（${deadFillsTotal(canvasMixStats)}）`)

// ===== 5) PNG 内容级：世代/字辈开关只影响右侧标签列（图像差分） =====
await toggle('showGeneration')
st = await domState()
ok(st.genLabels.length === 2 && st.ls.showGeneration === '1', '混合状态再开世代：标签回来')
const pngGenOn = await downloadBy('PNG', path.join(OUT, 'settings-mixed-genOn.png'))
const printGenOnPdf = path.join(OUT, 'settings-mixed-genOn-print.pdf')
const printGenOn = await printPdf(printGenOnPdf)
const printGenOnPng = path.join(OUT, 'settings-mixed-genOn-print.png')
execFileSync('gs', ['-q', '-dNOPAUSE', '-dBATCH', '-dFirstPage=1', '-dLastPage=1', '-sDEVICE=png16m', '-r150', `-sOutputFile=${printGenOnPng}`, printGenOnPdf])
const diffPGen = pngDiff(printMixPng, printGenOnPng, 8)
ok(printGenOn.gen === 1 && printGenOn.genTexts.includes('21世') && printGenOn.genTexts.includes('22世'), '打印 PDF（再开世代）：弹窗内容里世代标签回来')
const printGenOnTxt = normTxt(pdfText(printGenOnPdf))
ok(printGenOnTxt.includes('21世') && printGenOnTxt.includes('22世') && !printGenOnTxt.includes('卒'), '打印 PDF（再开世代）文本：世代回来，仍无卒')
ok(wordCount(printGenOnTxt) >= 2, `打印 PDF（再开世代）文本：字辈标签在（甲乙计数 ${wordCount(printGenOnTxt)}）`)
ok(diffPGen.sameSize && diffPGen.count > 5, `打印 PDF 世代开关渲染差异可见（${diffPGen.count} px）`)
const diffGen = pngDiff(pngMix, pngGenOn, 8)
const pngScale = diffGen.size ? diffGen.size[0] / svgWidth : 0
ok(diffGen.sameSize && diffGen.count > 50, `PNG 世代开关产生可见差异（${diffGen.count} px）`)
ok(diffGen.bbox && diffGen.bbox[0] >= Math.round((svgWidth - 42) * pngScale) - 2, `PNG 世代开关的差异只在右侧世代标签列（bbox ${JSON.stringify(diffGen.bbox)} / 阈值 x≥${Math.round((svgWidth - 42) * pngScale) - 2}）`)
await toggle('showWord')
st = await domState()
ok(st.wordLabels.length === 0 && st.genLabels.length === 2 && st.ls.showWord === '0', '再关字辈：字辈标签消失，世代仍在')
const pngWordOff = await downloadBy('PNG', path.join(OUT, 'settings-mixed-genOn-wordOff.png'))
const printWordOffPdf = path.join(OUT, 'settings-mixed-genOn-wordOff-print.pdf')
const printWordOff = await printPdf(printWordOffPdf)
const printWordOffPng = path.join(OUT, 'settings-mixed-genOn-wordOff-print.png')
execFileSync('gs', ['-q', '-dNOPAUSE', '-dBATCH', '-dFirstPage=1', '-dLastPage=1', '-sDEVICE=png16m', '-r150', `-sOutputFile=${printWordOffPng}`, printWordOffPdf])
const diffPWord = pngDiff(printGenOnPng, printWordOffPng, 8)
ok(printWordOff.word === 0 && printWordOff.wordTexts.length === 0 && printWordOff.gen === 1, '打印 PDF（再关字辈）：弹窗内容里字辈标签消失、世代仍在')
const printWordOffTxt = normTxt(pdfText(printWordOffPdf))
ok(printWordOffTxt.includes('21世') && printWordOffTxt.includes('22世') && wordCount(printGenOnTxt) === wordCount(printWordOffTxt) + 2, `打印 PDF（再关字辈）文本：字辈标签少 2 字（${wordCount(printGenOnTxt)} → ${wordCount(printWordOffTxt)}），世代仍在`)
const svgWordOff = await downloadBy('SVG', path.join(OUT, 'settings-mixed-genOn-wordOff.svg'))
const svgWordOffText = fs.readFileSync(svgWordOff, 'utf8')
ok(countClass(svgWordOffText, 'tt-word-labels') === 0 && countClass(svgWordOffText, 'tt-gen-labels') === 1, 'SVG（再关字辈）：字辈组消失、世代组仍在')
const canvasWordOff = await downloadBy('无限画布 PDF', path.join(OUT, 'settings-mixed-genOn-wordOff-canvas.pdf'))
const canvasWordOffTxt = normTxt(pdfText(canvasWordOff))
ok(pdfPages(canvasWordOff) === 1 && canvasWordOffTxt.includes('21世') && canvasWordOffTxt.includes('22世'), '无限画布 PDF（再关字辈）：世代仍在，1 页')
ok(wordCount(canvasMixTxt) === wordCount(canvasWordOffTxt) + 2, `无限画布 PDF 字辈开关文本少 2 字（${wordCount(canvasMixTxt)} → ${wordCount(canvasWordOffTxt)}）`)
ok(diffPWord.sameSize && diffPWord.count > 5, `打印 PDF 字辈开关渲染差异可见（${diffPWord.count} px）`)
const diffWord = pngDiff(pngGenOn, pngWordOff, 8)
ok(diffWord.sameSize && diffWord.count > 20, `PNG 字辈开关产生可见差异（${diffWord.count} px）`)
ok(diffWord.bbox && diffWord.bbox[0] >= Math.round((svgWidth - 16) * pngScale) - 2, `PNG 字辈开关的差异只在右侧字辈标签列（bbox ${JSON.stringify(diffWord.bbox)} / 阈值 x≥${Math.round((svgWidth - 16) * pngScale) - 2}）`)

// ===== 6) 恢复默认：五项回默认并持久化（当前混合状态：卒标关/框开/底色开/世代开/字辈关） =====
await openPanel()
await page.locator(`${DIALOG} .tt-settings-reset`).click()
await sleep(400)
st = await domState()
ok(st.badges === st.dead && st.badges > 0 && st.boxes === 0, `恢复默认：卒标回来（${st.badges}/${st.dead}）、已逝加框关闭`)
ok(st.genLabels.length === 2 && st.wordLabels.length === 2, '恢复默认：世代/字辈标签都在')
ok(st.ls.deadBadge === '1' && st.ls.deadFrame === '0' && st.ls.deadFrameFill === '1' && st.ls.showGeneration === '1' && st.ls.showWord === '1', '恢复默认：五个 localStorage 键写回默认值（1/0/1/1/1）')
const resetSw = await page.evaluate(() => Object.fromEntries(
  [...document.querySelectorAll('.texttree-settings-dialog .tt-set-item')].map(el => [el.dataset.setting, !!el.querySelector('.el-switch')?.classList.contains('is-checked')])
))
ok(resetSw.deadBadge === true && resetSw.deadFrame === false && resetSw.deadFrameFill === true && resetSw.showGeneration === true && resetSw.showWord === true, '恢复默认：弹窗 5 个开关回显默认')
const resetChild = await page.evaluate(() => {
  const item = document.querySelector('.texttree-settings-dialog .tt-set-item[data-setting="deadFrameFill"]')
  const sw = item?.querySelector('.el-switch')
  return { checked: !!sw?.classList.contains('is-checked'), disabled: !!sw?.classList.contains('is-disabled'), itemDisabled: !!item?.classList.contains('is-disabled') }
})
ok(resetChild.checked && resetChild.disabled && resetChild.itemDisabled, '恢复默认：加框关 → 底色子项禁用置灰，但值已回默认开')
await shot('texttree-settings-05-reset.png')
await closePanel()
await reloadText()
st = await domState()
ok(st.badges === st.dead && st.boxes === 0 && st.genLabels.length === 2 && st.wordLabels.length === 2, '恢复默认后刷新仍保持默认（导出跟随默认）')

// ===== 7) 移动端宽度：弹窗不超出屏幕、5 项与底部按钮都在 =====
await page.setViewportSize({ width: 390, height: 844 })
await sleep(400)
await openPanel()
const m = await page.evaluate(() => {
  const dlg = document.querySelector('.texttree-settings-dialog')
  const box = dlg?.getBoundingClientRect()
  const items = [...document.querySelectorAll('.texttree-settings-dialog .tt-set-item')]
  const btns = [...document.querySelectorAll('.texttree-settings-dialog .el-dialog__footer button')]
  return {
    vw: window.innerWidth,
    box: box ? { l: box.left, r: box.right, w: box.width, t: box.top, b: box.bottom } : null,
    itemVisible: items.map(el => { const r = el.getBoundingClientRect(); return r.width > 0 && r.height > 0 && r.left >= 0 && r.right <= window.innerWidth + 0.5 }),
    btnTexts: btns.map(b => (b.textContent || '').trim()),
    btnInView: btns.every(b => { const r = b.getBoundingClientRect(); return r.width > 0 && r.height > 0 && r.left >= 0 && r.right <= window.innerWidth + 0.5 })
  }
})
ok(m.box && m.box.w <= m.vw * 0.95 && m.box.l >= -0.5 && m.box.r <= m.vw + 0.5, `手机宽度 390：弹窗宽 ${Math.round(m.box?.w || 0)}px 不超出屏幕`)
ok(m.itemVisible.length === 5 && m.itemVisible.every(Boolean), '手机宽度：5 项开关都完整可见')
ok(m.btnTexts.includes('关闭') && m.btnInView, `手机宽度：底部按钮可见（${m.btnTexts.join(' / ')}）`)
await shot('texttree-settings-06-mobile.png')
await closePanel()
ok(!(await page.locator(DIALOG).isVisible().catch(() => false)) && (await page.locator('.el-overlay:visible').count()) === 0, '手机宽度：关闭后无残留浮层')
await page.setViewportSize({ width: 1600, height: 1100 })
await sleep(200)

ok(errs.length === 0, '页面无 JS 报错' + (errs.length ? '：' + errs.slice(0, 3).join(' | ') : ''))
await b.close()
await cleanup(api)
await api('PUT', '/settings/family-surname', { tree_male_color: '', tree_female_color: '', tree_quick_add: false })
fs.writeFileSync(path.join(OUT, 'text-settings.json'), JSON.stringify({
  ok: fail.length === 0, fail, seed: f,
  pages: { printDefault: printDefPages, printMixed: printMixPages, canvasDefault: canvasDefPages, canvasMixed: canvasMixPages },
  pngDiff: { gen: diffGen, word: diffWord, scale: pngScale, printGen: diffPGen, printWord: diffPWord },
  svgWidth
}, null, 2))
console.log(fail.length ? `\n=== 有失败项：${fail.length} ===\n` + fail.join('\n') : '\n=== 全部通过 ===')
process.exit(fail.length ? 1 : 0)
