#!/usr/bin/env node
// 女儿配偶「入赘 / 女婿」+ 隐藏「正配/继配/侧室」名分：真浏览器 + 接口 e2e。
// 用法：BASE=http://127.0.0.1:19095 PASS=xxxx USER_NAME=e2e node tools/e2e-son-in-law.mjs
// 说明：只连沙箱/测试库；测试成员名含「快测赘」，开始自动清理。
// 覆盖：女儿弹窗无「类型」下拉、只有 未标/普通出嫁/入赘/招赘/嫖赘/由聘子；保存后 type 固定为正配；
//       儿子弹窗保持 正配/继配/侧室；成员详情/配偶资料/列表/5 个世系图/行传/五世图/牒记式
//       女儿配偶显示 普通出嫁/入赘/招赘/嫖赘/由聘子（未标=普通出嫁），男性配偶仍显示 正配/继配；
//       行传（苏氏垂珠体）女儿配偶关系字改为 適（入赘保留「入赘」），
//       五世图/五世一图/牒记式/成员详情等其它视图保留 女婿（普通出嫁）/入赘 等标签；
//       多配偶（再招赘）婚次 1、2 自动排；子女归属与库字段不变。
import { chromium } from '/vol1/@appshare/dsh/tools/node_modules/playwright/index.mjs'
import fs from 'node:fs'

const CHROME = process.env.CHROME || '/vol1/@appshare/dsh/dsh_home/.cache/ms-playwright/chromium_headless_shell-1255/chrome-headless-shell-linux64/chrome-headless-shell'
const BASE = process.env.BASE || 'http://127.0.0.1:19095'
const USER = process.env.USER_NAME || 'e2e'
const PASS = process.env.PASS || 'E2eIssue4@2026'
const SHOTS = process.env.SHOT_DIR || '/vol1/1000/开发/zupu/docs/screenshots'
fs.mkdirSync(SHOTS, { recursive: true })
const sleep = ms => new Promise(r => setTimeout(r, ms))
const clean = s => String(s || '').replace(/\s+/g, ' ').trim()

const fail = []
const ok = (cond, msg) => { console.log((cond ? '✅ ' : '❌ ') + msg); if (!cond) fail.push(msg) }

const login = await (await fetch(BASE + '/api/auth/login', {
  method: 'POST', headers: { 'Content-Type': 'application/json' },
  body: JSON.stringify({ username: USER, password: PASS })
})).json()
if (!login.token) { console.error('登录失败', JSON.stringify(login).slice(0, 300)); process.exit(1) }
const H = { Authorization: 'Bearer ' + login.token, 'Content-Type': 'application/json' }
async function api(method, p, body) {
  const r = await fetch(BASE + '/api' + p, { method, headers: H, body: body !== undefined ? JSON.stringify(body) : undefined })
  const d = await r.json().catch(() => ({}))
  if (!r.ok) throw new Error(`${method} ${p} -> ${r.status} ${JSON.stringify(d).slice(0, 240)}`)
  return d
}
async function cleanup() {
  const list = await api('GET', '/members/with-spouses')
  const ids = (list || []).filter(m => String(m.name || '').includes('快测赘')).map(m => m.id).sort((a, b) => b - a)
  for (const id of ids) { try { await api('DELETE', '/members/' + id) } catch (e) {} }
  return ids.length
}
const addMember = async (fields) => {
  const payload = { surname: '李', record_type: '内纪', clan_type: '本生', gender: 1, generation: 1, ...fields }
  payload.name = (payload.surname || '') + (payload.given_name || '')
  return api('POST', '/members', payload)
}

console.log('清理旧测试成员', await cleanup(), '个')

// 造数据：G（祖）→ D1（女儿·入赘）/ D2（女儿·女婿）/ D3（女儿·未标）/ S（儿子）；C1 = D1 的子女（母亲线，父亲谱外文本）
const G = await addMember({ surname: '李', given_name: '快测赘祖', generation: 1, gender: 1 })
const D1 = await addMember({ surname: '李', given_name: '快测赘女', generation: 2, gender: 2, father_id: G.id, rank: '行一' })
const D2 = await addMember({ surname: '李', given_name: '快测赘婿女', generation: 2, gender: 2, father_id: G.id, rank: '行二' })
const D3 = await addMember({ surname: '李', given_name: '快测赘未女', generation: 2, gender: 2, father_id: G.id, rank: '行三' })
const S = await addMember({ surname: '李', given_name: '快测赘子', generation: 2, gender: 1, father_id: G.id, rank: '行四' })
const C1 = await addMember({ surname: '王', given_name: '快测赘孙', generation: 3, gender: 1, mother_id: D1.id, birth_father_text: '王如意', rank: '行一' })
console.log('测试数据：', JSON.stringify({ G: G.id, D1: D1.id, D2: D2.id, D3: D3.id, S: S.id, C1: C1.id }))

const b = await chromium.launch({ executablePath: CHROME })
const ctx = await b.newContext({ viewport: { width: 1600, height: 1100 } })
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
async function closeSponsor() {
  const dlg = dialogs()
  if (await dlg.count()) {
    const txt = await dlg.first().innerText().catch(() => '')
    if (txt.includes('赞助作者')) { await page.keyboard.press('Escape').catch(() => {}); await sleep(200) }
  }
}
const field = (label) => page.locator('.el-dialog:visible').last().locator(`.el-form-item:has(.el-form-item__label:text-is("${label}"))`)
async function fillField(label, value) { await field(label).locator('input').first().fill(value) }
async function saveDialog() { await dialogs().last().locator('.el-dialog__footer .el-button--primary').click() }
async function shot(name) { await page.screenshot({ path: `${SHOTS}/${name}` }) }
async function waitFor(fn, { timeout = 8000, step = 200 } = {}) {
  const t0 = Date.now()
  for (;;) {
    const v = await fn()
    if (v) return v
    if (Date.now() - t0 > timeout) return null
    await sleep(step)
  }
}
async function gotoDetail(id) {
  await page.goto(`${BASE}/member/${id}`, { waitUntil: 'domcontentloaded' })
  await page.waitForSelector('.member-detail', { timeout: 15000 })
  await closeSponsor()
  await sleep(500)
}
const spouseItems = () => page.locator('.spouse-item')
const spouseTypes = async () => (await page.locator('.spouse-item .spouse-type-tag').allInnerTexts()).map(clean)
const spouseOrders = async () => (await page.locator('.spouse-item .spouse-order-tag').allInnerTexts()).map(clean)
const dialogText = async () => clean(await dialogs().last().innerText().catch(() => ''))

async function openAddSpouseDialog(memberId) {
  await gotoDetail(memberId)
  await page.locator('.section button:has-text("添加配偶")').first().click()
  await page.waitForSelector('.el-dialog:visible', { timeout: 8000 })
  await sleep(300)
}
const formItem = (label) => page.locator('.el-dialog:visible').last().locator(`.el-form-item:has(.el-form-item__label:text-is("${label}"))`)
const sonInLawItem = () => formItem('婚配类型')
const typeItem = () => formItem('类型')
const radioButtons = async () => (await page.locator('.el-dialog:visible .el-radio-button').allInnerTexts()).map(clean)
const hasRankWords = (txt) => /正配|继配|侧室/.test(txt)

async function pickTypeSelect(optionText) {
  await typeItem().locator('.el-select').click()
  await sleep(200)
  await page.locator('.el-select-dropdown:visible .el-select-dropdown__item')
    .filter({ hasText: new RegExp('^' + optionText + '$') }).first().click()
  await sleep(250)
}

// ===== 1) 女儿 D1：弹窗只有 婚配类型、没有「类型」；保存 type=正配 =====
await openAddSpouseDialog(D1.id)
ok(clean(await dialogs().first().locator('.el-dialog__title').innerText()) === '添加配偶', 'D1：打开「添加配偶」弹窗')
ok(await sonInLawItem().count() === 1, 'D1（女儿）：弹窗里出现「婚配类型」选项')
ok(await typeItem().count() === 0, 'D1（女儿）：弹窗里没有「类型（正配/继配/侧室）」下拉')
{
  const txt = await dialogText()
  ok(!hasRankWords(txt), `D1（女儿）：弹窗可见文字不含 正配/继配/侧室（实际 ${txt.slice(0, 120)}…）`)
}
const radios = await radioButtons()
ok(JSON.stringify(radios) === JSON.stringify(['未标', '普通出嫁', '入赘', '招赘', '嫖赘', '由聘子']), `D1：可选 未标 / 普通出嫁 / 入赘 / 招赘 / 嫖赘 / 由聘子（实际 ${JSON.stringify(radios)}）`)
await shot('soninlaw-01-daughter-spouse-dialog.png')
await fillField('姓', '王'); await fillField('名', '如意')
await page.locator('.el-dialog:visible .el-radio-button:has-text("入赘")').click()
await sleep(150)
const [respAdd1] = await Promise.all([
  page.waitForResponse(r => r.request().method() === 'POST' && new URL(r.url()).pathname === '/api/spouses', { timeout: 15000 }),
  saveDialog()
])
const sp1 = await respAdd1.json().catch(() => ({}))
const sp1Id = sp1.id
ok(respAdd1.status() === 200, `D1：保存成功（HTTP ${respAdd1.status()}）`)
ok(sp1 && sp1.type === '正配', `D1：POST /spouses 响应 type 固定为正配（实际 ${JSON.stringify(sp1 && sp1.type)}）`)
ok(sp1 && sp1.son_in_law_type === '入赘', `D1：POST 响应 son_in_law_type = 入赘（实际 ${JSON.stringify(sp1 && sp1.son_in_law_type)}）`)
const db1 = await api('GET', '/spouses/' + sp1Id)
ok(db1.type === '正配' && db1.son_in_law_type === '入赘', `D1：落库 type=正配 / son_in_law_type=入赘（实际 ${db1.type}/${db1.son_in_law_type}）`)
await waitFor(async () => (await spouseItems().count()) === 1 && (await dialogs().count()) === 0)
ok(JSON.stringify(await spouseTypes()) === JSON.stringify(['入赘']), `D1：成员详情配偶行显示「入赘」（实际 ${JSON.stringify(await spouseTypes())}）`)
await sleep(300)
await shot('soninlaw-02-daughter-detail.png')

// 1b) 编辑弹窗：回显「入赘」；仍无「类型」；改成「普通出嫁」→ 保存 → 再改回「入赘」
await page.locator('.spouse-item button:has-text("编辑")').first().click()
await page.waitForSelector('.el-dialog:visible', { timeout: 8000 })
await sleep(300)
ok(await typeItem().count() === 0, 'D1：编辑弹窗也没有「类型」下拉')
ok(!hasRankWords(await dialogText()), 'D1：编辑弹窗可见文字不含 正配/继配/侧室')
ok(clean(await page.locator('.el-dialog:visible .el-radio-button.is-active').innerText()) === '入赘', 'D1：编辑弹窗回显已选的「入赘」')
await page.locator('.el-dialog:visible .el-radio-button:has-text("普通出嫁")').click()
await sleep(150)
const [respUpd1] = await Promise.all([
  page.waitForResponse(r => r.request().method() === 'PUT' && r.url().includes('/api/spouses/'), { timeout: 15000 }),
  saveDialog()
])
const upd1 = await respUpd1.json().catch(() => ({}))
ok(respUpd1.status() === 200 && upd1.type === '正配' && upd1.son_in_law_type === '女婿', `D1：改成女婿保存成功且 type 仍正配（${respUpd1.status()} / ${upd1.type} / ${upd1.son_in_law_type}）`)
await waitFor(async () => (await spouseTypes()).includes('女婿'))
ok(JSON.stringify(await spouseTypes()) === JSON.stringify(['女婿']), 'D1：改成普通出嫁后显示「女婿」')
ok((await api('GET', '/spouses/' + sp1Id)).type === '正配', 'D1：编辑后库里 type 仍正配')
await page.locator('.spouse-item button:has-text("编辑")').first().click()
await page.waitForSelector('.el-dialog:visible', { timeout: 8000 }); await sleep(300)
await page.locator('.el-dialog:visible .el-radio-button:has-text("入赘")').click()
await sleep(150)
await Promise.all([
  page.waitForResponse(r => r.request().method() === 'PUT' && r.url().includes('/api/spouses/'), { timeout: 15000 }),
  saveDialog()
])
await waitFor(async () => (await spouseTypes()).includes('入赘'))
ok((await api('GET', '/spouses/' + sp1Id)).son_in_law_type === '入赘', 'D1：改回「入赘」并落库（type=正配）')

// ===== 2) 女儿 D2：选「普通出嫁」 =====
await openAddSpouseDialog(D2.id)
await fillField('姓', '赵'); await fillField('名', '婿')
await page.locator('.el-dialog:visible .el-radio-button:has-text("普通出嫁")').click()
await sleep(150)
const [respAdd2] = await Promise.all([
  page.waitForResponse(r => r.request().method() === 'POST' && new URL(r.url()).pathname === '/api/spouses', { timeout: 15000 }),
  saveDialog()
])
const sp2 = await respAdd2.json().catch(() => ({}))
const sp2Id = sp2.id
ok(sp2.type === '正配' && sp2.son_in_law_type === '女婿', `D2：保存 type=正配 / son_in_law_type=女婿（${sp2.type}/${sp2.son_in_law_type}）`)
await waitFor(async () => (await spouseItems().count()) === 1 && (await dialogs().count()) === 0)
ok(JSON.stringify(await spouseTypes()) === JSON.stringify(['女婿']), `D2：成员详情显示「女婿」（实际 ${JSON.stringify(await spouseTypes())}）`)
await sleep(300)
await shot('soninlaw-03-xu-detail.png')

// ===== 3) 女儿 D3：不选（未标）→ 显示「女婿」，库中 son_in_law_type 为空、type=正配 =====
await openAddSpouseDialog(D3.id)
await fillField('姓', '孙'); await fillField('名', '未')
const [respAdd3] = await Promise.all([
  page.waitForResponse(r => r.request().method() === 'POST' && new URL(r.url()).pathname === '/api/spouses', { timeout: 15000 }),
  saveDialog()
])
const sp3 = await respAdd3.json().catch(() => ({}))
ok(sp3.type === '正配' && !sp3.son_in_law_type, `D3：未标保存 type=正配 / son_in_law_type 为空（${sp3.type}/${JSON.stringify(sp3.son_in_law_type)}）`)
await waitFor(async () => (await spouseItems().count()) === 1 && (await dialogs().count()) === 0)
ok(JSON.stringify(await spouseTypes()) === JSON.stringify(['女婿']), 'D3：未标 → 成员详情显示「女婿」（不再显示正配）')
await sleep(300)
await shot('soninlaw-04-unmarked-detail.png')

// ===== 4) 儿子 S：弹窗不变（仍有 类型：正配/继配/侧室；没有 婚配类型） =====
await openAddSpouseDialog(S.id)
ok(await sonInLawItem().count() === 0, 'S（儿子）：添加配偶弹窗里没有「婚配类型」选项')
ok(await typeItem().count() === 1, 'S（儿子）：添加配偶弹窗里仍有「类型」下拉')
{
  await typeItem().locator('.el-select').click(); await sleep(250)
  const opts = (await page.locator('.el-select-dropdown:visible .el-select-dropdown__item').allInnerTexts()).map(clean)
  ok(opts.includes('正配') && opts.includes('继配') && opts.includes('侧室'), `S（儿子）：类型选项 = 正配/继配/侧室（实际 ${JSON.stringify(opts)}）`)
  await dialogs().first().locator('.el-dialog__title').click(); await sleep(150)
}
await shot('soninlaw-05-son-spouse-dialog.png')
await fillField('姓', '钱'); await fillField('名', '氏')
const [respAdd4] = await Promise.all([
  page.waitForResponse(r => r.request().method() === 'POST' && new URL(r.url()).pathname === '/api/spouses', { timeout: 15000 }),
  saveDialog()
])
const sp4 = await respAdd4.json().catch(() => ({}))
ok(sp4.type === '正配' && !sp4.son_in_law_type, `S（儿子）：普通娶妻 type=正配 / son_in_law_type 为空（${sp4.type}/${JSON.stringify(sp4.son_in_law_type)}）`)
await waitFor(async () => (await spouseItems().count()) === 1)
ok(JSON.stringify(await spouseTypes()) === JSON.stringify(['正配']), `S（儿子）：配偶行仍显示「正配」（实际 ${JSON.stringify(await spouseTypes())}）`)
// 4b) 儿子第二位配偶选「继配」：仍按名分显示 第1任正配 / 第2任继配
await page.locator('.section button:has-text("添加配偶")').first().click()
await page.waitForSelector('.el-dialog:visible', { timeout: 8000 }); await sleep(300)
await fillField('姓', '孙'); await fillField('名', '氏')
await pickTypeSelect('继配')
const [respAdd4b] = await Promise.all([
  page.waitForResponse(r => r.request().method() === 'POST' && new URL(r.url()).pathname === '/api/spouses', { timeout: 15000 }),
  saveDialog()
])
const sp4b = await respAdd4b.json().catch(() => ({}))
ok(sp4b.type === '继配' && !sp4b.son_in_law_type, `S（儿子）：第二位配偶 type=继配（实际 ${sp4b.type}）`)
await waitFor(async () => (await spouseItems().count()) === 2)
ok(JSON.stringify(await spouseTypes()) === JSON.stringify(['正配', '继配']), `S（儿子）：配偶行仍显示 正配 / 继配（实际 ${JSON.stringify(await spouseTypes())}）`)
ok(JSON.stringify(await spouseOrders()) === JSON.stringify(['第1任', '第2任']), `S（儿子）：婚次仍 第1任/第2任（实际 ${JSON.stringify(await spouseOrders())}）`)
await sleep(300)
await shot('soninlaw-05b-son-two-spouses.png')

// ===== 5) 配偶资料页 =====
await page.goto(`${BASE}/spouse/${sp1Id}`, { waitUntil: 'domcontentloaded' })
await page.waitForSelector('.spouse-detail', { timeout: 15000 })
await closeSponsor(); await sleep(600)
ok(clean(await page.locator('.spouse-detail .spouse-type-tag').innerText()) === '入赘', '配偶资料页（女儿配偶·入赘）：类型标签显示「入赘」')
ok(!(await page.locator('.spouse-detail .son-in-law-tag').count()), '配偶资料页：不再额外挂入赘/女婿小标签')
ok(clean(await page.locator('.spouse-detail .info-grid').innerText()).includes('入赘'), '配偶资料页信息栏写明入赘')
await shot('soninlaw-06-spouse-detail-ruzhui.png')
await page.goto(`${BASE}/spouse/${sp2Id}`, { waitUntil: 'domcontentloaded' })
await page.waitForSelector('.spouse-detail', { timeout: 15000 })
await closeSponsor(); await sleep(600)
ok(clean(await page.locator('.spouse-detail .spouse-type-tag').innerText()) === '女婿', '配偶资料页（女儿配偶·女婿）：类型标签显示「女婿」')
await shot('soninlaw-07-spouse-detail-nvxu.png')
await page.locator('.spouse-detail button:has-text("编辑")').first().click()
await page.waitForSelector('.el-dialog:visible', { timeout: 8000 }); await sleep(300)
ok(await page.locator('.el-dialog:visible .el-form-item:has(.el-form-item__label:text-is("类型"))').count() === 0, '配偶资料页编辑弹窗（女儿配偶）：没有「类型」下拉')
ok(await page.locator('.el-dialog:visible .el-form-item:has(.el-form-item__label:text-is("婚配类型"))').count() === 1, '配偶资料页编辑弹窗（女儿配偶）：有「婚配类型」选项')
ok(clean(await page.locator('.el-dialog:visible .el-radio-button.is-active').innerText()) === '普通出嫁', '配偶资料页编辑弹窗：回显「普通出嫁」')
await closeDialogs()
// 儿子配偶资料页：类型仍显示正配，编辑弹窗有「类型」、没有「婚配类型」
await page.goto(`${BASE}/spouse/${sp4.id}`, { waitUntil: 'domcontentloaded' })
await page.waitForSelector('.spouse-detail', { timeout: 15000 })
await closeSponsor(); await sleep(500)
ok(clean(await page.locator('.spouse-detail .spouse-type-tag').innerText()) === '正配', '配偶资料页（儿子配偶）：类型标签仍显示「正配」')
await page.locator('.spouse-detail button:has-text("编辑")').first().click()
await page.waitForSelector('.el-dialog:visible', { timeout: 8000 }); await sleep(300)
ok(await page.locator('.el-dialog:visible .el-form-item:has(.el-form-item__label:text-is("婚配类型"))').count() === 0, '配偶资料页编辑弹窗（儿子配偶）：没有「婚配类型」选项')
ok(await page.locator('.el-dialog:visible .el-form-item:has(.el-form-item__label:text-is("类型"))').count() === 1, '配偶资料页编辑弹窗（儿子配偶）：仍有「类型」下拉')
await closeDialogs()
// 配偶资料列表页
await page.goto(`${BASE}/spouses-list`, { waitUntil: 'domcontentloaded' })
await page.waitForTimeout(1500); await closeSponsor()
const listTypes = (await page.locator('.spouse-list .spouse-type-tag').allInnerTexts()).map(clean)
ok(listTypes.includes('入赘') && listTypes.includes('女婿'), `配偶资料列表：带出 入赘 / 女婿（${JSON.stringify([...new Set(listTypes)])}）`)
ok(listTypes.includes('正配') && listTypes.includes('继配'), `配偶资料列表：男性配偶仍带 正配 / 继配（${JSON.stringify([...new Set(listTypes)])}）`)
ok((await page.locator('.spouse-list .son-in-law-tag').count()) === 0, '配偶资料列表：不再单独挂入赘/女婿标签')

// ===== 6) 5 个世系图：女儿配偶文字 = 入赘/女婿，男性配偶仍 正配/继配 =====
async function nav(path, wait = 1600) {
  await page.goto(BASE + path, { waitUntil: 'domcontentloaded' })
  await page.waitForTimeout(wait)
  await closeSponsor()
}
const groupText = (sel, id) => page.evaluate(([sel, id]) => {
  const el = document.querySelector(`${sel}[data-mid="${id}"]`)
  return el ? el.textContent.replace(/\s+/g, '') : null
}, [sel, id])
const checkDaughterGroup = async (label, sel, id, want) => {
  const txt = await groupText(sel, id)
  const good = txt != null && txt.includes(want) && !/正配|继配|侧室/.test(txt)
  ok(good, `${label}：女儿配偶文字含「${want}」且不含 正配/继配/侧室（${(txt || '').slice(0, 80)}）`)
}
const checkMaleGroup = async (label, sel, id) => {
  const txt = await groupText(sel, id)
  const good = txt != null && !txt.includes('入赘') && !txt.includes('女婿')
  ok(good, `${label}：儿子配偶不含 入赘/女婿（${(txt || '').slice(0, 80)}）`)
}
// 世代分层图的配偶是独立 .p-node[data-sid="<成员id>-<序号>"]（与本人 .p-node[data-mid] 平级）
const gentreeText = (id) => page.evaluate((id) => {
  const own = document.querySelector(`.p-node[data-mid="${id}"]`)
  const sps = [...document.querySelectorAll(`.p-node[data-sid^="${id}-"]`)]
  return ((own ? own.textContent : '') + sps.map(e => e.textContent).join('')).replace(/\s+/g, '')
}, id)

await nav('/tree', 2200)
await checkDaughterGroup('/tree 宝塔式', '.node-group', D1.id, '入赘')
await checkDaughterGroup('/tree 宝塔式', '.node-group', D2.id, '女婿')
await checkDaughterGroup('/tree 宝塔式', '.node-group', D3.id, '女婿')
await checkMaleGroup('/tree 宝塔式', '.node-group', S.id)
ok((await page.locator('.sp-inlaw-tag').count()) === 0, '/tree：不再有独立小标签（名分列直接写 入赘/女婿）')
await shot('soninlaw-08-tree.png')

await nav('/texttree', 1800)
const ttNode = (id) => page.evaluate((id) => {
  const el = document.querySelector(`.t-node[data-mid="${id}"]`)
  return el ? el.textContent.replace(/\s+/g, '') : null
}, id)
{
  const t1 = await ttNode(D1.id), t2 = await ttNode(D2.id), t3 = await ttNode(D3.id), ts = await ttNode(S.id)
  ok(t1 && t1.includes('入赘') && !/正配|继配|侧室/.test(t1), `/texttree 纯文字：女儿（入赘）名分列 = 入赘（${(t1 || '').slice(0, 60)}）`)
  ok(t2 && t2.includes('女婿') && !/正配|继配|侧室/.test(t2), `/texttree 纯文字：女儿（女婿）名分列 = 女婿（${(t2 || '').slice(0, 60)}）`)
  ok(t3 && t3.includes('女婿') && !/正配|继配|侧室/.test(t3), `/texttree 纯文字：女儿（未标）名分列 = 女婿（${(t3 || '').slice(0, 60)}）`)
  ok(ts && !ts.includes('入赘') && !ts.includes('女婿'), `/texttree 纯文字：儿子配偶不含 入赘/女婿（${(ts || '').slice(0, 60)}）`)
}
await shot('soninlaw-09-texttree.png')

await nav('/sutree', 2000)
await checkDaughterGroup('/sutree 苏式垂吊', '.s-node-group', D1.id, '入赘')
await checkDaughterGroup('/sutree 苏式垂吊', '.s-node-group', D2.id, '女婿')
await checkDaughterGroup('/sutree 苏式垂吊', '.s-node-group', D3.id, '女婿')
await checkMaleGroup('/sutree 苏式垂吊', '.s-node-group', S.id)
ok((await page.locator('.sp-inlaw-tag').count()) === 0, '/sutree：不再有独立小标签')
await shot('soninlaw-10-sutree.png')

await nav('/susi', 1800)
{
  const cb = page.locator('label.el-checkbox:has-text("显示女儿")').first()
  if (await cb.count()) { await cb.click(); await page.waitForTimeout(1200) }
}
await checkDaughterGroup('/susi 苏式垂丝', '.s-node-group', D1.id, '入赘')
await checkDaughterGroup('/susi 苏式垂丝', '.s-node-group', D2.id, '女婿')
// 未标女儿配偶沿用旧口径：垂丝图不画女儿配偶框（老库节点/页数不变），至少不能出现正配
{
  const t3 = await groupText('.s-node-group', D3.id)
  ok(t3 != null && !/正配|继配|侧室/.test(t3), `/susi 苏式垂丝：未标女儿节点不出现正配/继配（${(t3 || '').slice(0, 60)}）`)
}
await checkMaleGroup('/susi 苏式垂丝', '.s-node-group', S.id)
ok((await page.locator('.sp-inlaw-tag').count()) === 0, '/susi：不再有独立小标签')
await shot('soninlaw-11-susi.png')

await nav('/gentree', 2000)
for (const [d, want] of [[D1, '入赘'], [D2, '女婿'], [D3, '女婿']]) {
  const t = await gentreeText(d.id)
  ok(t.includes(want) && !/正配|继配|侧室/.test(t), `/gentree 世代分层：女儿配偶文字含「${want}」且不含 正配/继配/侧室（${t.slice(0, 80)}）`)
}
{
  const t = await gentreeText(S.id)
  ok(!t.includes('入赘') && !t.includes('女婿'), `/gentree 世代分层：儿子配偶不含 入赘/女婿（${t.slice(0, 80)}）`)
  ok(!/正配|继配|侧室/.test(t), `/gentree 世代分层：儿子配偶仍只写「配」、不出现名分（${t.slice(0, 60)}）`)
}
await shot('soninlaw-12-gentree.png')

// 传代树（/test-zupu，旧版 iframe）：女儿配偶称谓也只显示 入赘/普通出嫁（未标=普通出嫁），不显示正配/继配/原配
{
  await page.goto(BASE + '/test-zupu', { waitUntil: 'domcontentloaded' })
  await page.waitForTimeout(3000)
  await closeSponsor()
  const frame = page.frames().find(f => f.url().includes('zupu-test'))
  if (!frame) {
    ok(false, '/test-zupu 传代树：未找到内嵌 iframe')
  } else {
    const txt = (await frame.locator('body').innerText()).replace(/\s+/g, '')
    ok(txt.includes('入赘'), '/test-zupu 传代树：女儿配偶显示「入赘」')
    ok(txt.includes('女婿'), '/test-zupu 传代树：女儿配偶（未标）显示「女婿」')
    // 儿子（男性）配偶仍有 配/继配，属正常；这里只核对女儿配偶不出现名分字
    const txtNoSon = txt.replace(/李快测赘子[^+]*/, '')
    ok(!/正配|继配|原配/.test(txtNoSon), `/test-zupu 传代树：女儿配偶不出现 正配/继配/原配（${txtNoSon.slice(0, 80)}）`)
  }
  await shot('soninlaw-18-test-zupu.png')
}

// 宝塔式：点女儿的节点 → 资料卡配偶行带「·入赘」；配偶资料卡类型 = 入赘
{
  await nav('/tree', 2000)
  const nodeOf = (id) => page.locator(`.node-group[data-mid="${id}"] > g.node`).first()
  await page.fill('.toolbar input[placeholder="搜索姓名/字号"]', '李快测赘女')
  await page.click('.toolbar button:has-text("定位")')
  await page.waitForTimeout(900)
  await nodeOf(D1.id).click()
  await sleep(500)
  const txt = clean(await page.locator('.el-dialog:visible').first().innerText())
  ok(txt.includes('入赘') && !txt.includes('正配'), `宝塔式资料卡：配偶行带「入赘」（${txt.slice(0, 80)}…）`)
  await closeDialogs()
}

// ===== 7) 谱书：行传（苏氏垂珠体）+ 五世图 + 牒记式 =====
{
  await page.goto(BASE + '/suzhu?debugAllSheets=1', { waitUntil: 'domcontentloaded' })
  await page.waitForTimeout(4500)
  await closeSponsor()
  // PR #13 书页窗口化：触发 beforeprint 展开全量（打印口径）再核对
  await page.evaluate(() => window.dispatchEvent(new Event('beforeprint')))
  await page.waitForTimeout(900)
  const res = await page.evaluate(() => {
    const rels = [...document.querySelectorAll('.p-rel .rel2-f')].map(e => (e.textContent || '').replace(/\s+/g, ''))
    const charts = [...document.querySelectorAll('.wushi-sheet')].map(e => e.textContent.replace(/\s+/g, ''))
    // 五世一图（书内 kind=chart，同一份 chuizhu 接口）：配偶列文案仍应是 女婿/入赘
    const chartCells = [...document.querySelectorAll('.sheet .memb')].map(e => (e.textContent || '').replace(/\s+/g, '')).join('|')
    // 行传配偶格（data-spouse=1）：按名讳找到对应配偶的关系字
    const cols = [...document.querySelectorAll('.p-col[data-spouse="1"]')].map(c => ({
      name: (c.querySelector('.p-name')?.textContent || '').replace(/\s+/g, ''),
      rel: (c.querySelector('.p-rel')?.textContent || '').replace(/\s+/g, '')
    }))
    return { rels, chartText: charts.join('|'), chartCells, hasChart: charts.length > 0, cols }
  })
  const colOf = (name) => res.cols.find(c => c.name === name)
  ok(res.rels.includes('適'), `行传：女儿配偶关系格 = 適（实际含 ${res.rels.filter(x => x.includes('適')).slice(0, 3).join(' / ')}）`)
  ok(res.rels.includes('入赘'), `行传：女儿配偶（入赘）关系格保留 = 入赘（实际含 ${res.rels.filter(x => x.includes('入赘')).slice(0, 3).join(' / ')}）`)
  ok(!res.rels.includes('女婿'), `行传：不再出现「女婿」（五世图/其它视图保留；实际含 ${res.rels.filter(x => x.includes('女婿')).slice(0, 3).join(' / ')}）`)
  ok(!res.rels.some(x => x.includes('正配')), '行传：不再出现「正配」（男性配偶仍写「配 / 繼配」）')
  ok(colOf('王如意')?.rel === '入赘', `行传配偶格（王如意·入赘）= 入赘（实际 ${JSON.stringify(colOf('王如意')?.rel)}）`)
  ok(colOf('赵婿')?.rel === '適', `行传配偶格（赵婿·女婿）= 適（实际 ${JSON.stringify(colOf('赵婿')?.rel)}）`)
  ok(colOf('孙未')?.rel === '適', `行传配偶格（孙未·未标）= 適（实际 ${JSON.stringify(colOf('孙未')?.rel)}）`)
  ok(colOf('钱氏')?.rel === '配' && colOf('孙氏')?.rel === '繼配', `行传配偶格：男性配偶仍写 配 / 繼配（钱氏=${JSON.stringify(colOf('钱氏')?.rel)} 孙氏=${JSON.stringify(colOf('孙氏')?.rel)}）`)
  ok(res.cols.filter(c => c.rel === '適').length >= 2, `行传配偶格：普通女婿/未标都写 適（適 ${res.cols.filter(c => c.rel === '適').length} 格）`)
  ok(res.hasChart && res.chartText.includes('入赘'), '苏氏垂珠体：世系图（wushi-sheet）仍带出「入赘」')
  ok(res.chartText.includes('女婿'), '苏氏垂珠体：世系图（wushi-sheet）仍带出「女婿」')
  ok(res.chartCells.includes('入赘') && res.chartCells.includes('女婿'), `苏氏垂珠体：五世一图（书内 chart 页）仍带出 入赘/女婿（入赘=${res.chartCells.includes('入赘')} 女婿=${res.chartCells.includes('女婿')}）`)
  ok(!res.chartCells.includes('適'), '苏氏垂珠体：五世一图不带「適」（只有行传改）')
  try {
    const relEl = page.locator('.p-rel .rel2-f').filter({ hasText: '入赘' }).first()
    if (await relEl.count()) { await relEl.scrollIntoViewIfNeeded(); await page.waitForTimeout(500); await page.locator('.sheet:has(.p-rel)').first().screenshot({ path: `${SHOTS}/soninlaw-13-suzhu-xingzhuan.png` }).catch(() => {}) }
  } catch (e) { await shot('soninlaw-13-suzhu-xingzhuan.png').catch(() => {}) }
  try {
    const chartEl = page.locator('.wushi-sheet').first()
    if (await chartEl.count()) { await chartEl.scrollIntoViewIfNeeded(); await page.waitForTimeout(600); await shot('soninlaw-14-suzhu-wushi.png') }
  } catch (e) { await shot('soninlaw-14-suzhu-wushi.png').catch(() => {}) }
}

// 牒记式 demo 页（同一 DiejiBookPages 组件）：资料格带出 入赘/女婿，男性仍 正配/继配
for (const [path, shotName] of [['/demo-dieji', 'soninlaw-15-dieji.png'], ['/demo-dieji-land', 'soninlaw-16-dieji-land.png']]) {
  await page.goto(BASE + path, { waitUntil: 'domcontentloaded' })
  await page.waitForTimeout(2500)
  await closeSponsor()
  // PR #13 书页窗口化：触发 beforeprint 展开全量再读整本文字
  await page.evaluate(() => window.dispatchEvent(new Event('beforeprint')))
  await page.waitForTimeout(900)
  const text = await page.evaluate(() => (document.body.textContent || '').replace(/\s+/g, ''))
  ok(text.includes('配偶王如意（入赘）'), `${path}：女儿配偶（入赘）资料格 = 配偶王如意（入赘）`)
  ok(text.includes('配偶赵婿（女婿）'), `${path}：女儿配偶（女婿）资料格 = 配偶赵婿（女婿）`)
  ok(text.includes('配偶孙未（女婿）'), `${path}：女儿配偶（未标）资料格 = 配偶孙未（女婿）`)
  ok(text.includes('配偶钱氏') && text.includes('配偶孙氏') && !text.includes('配偶钱氏（'), `${path}：儿子配偶资料格保持原样（不挂入赘/女婿标签）`)
  await shot(shotName)
}

// ===== 8) 女儿多配偶（再招赘）：婚次 1、2 自动排、type 都固定正配、界面只显示 入赘/普通出嫁 =====
{
  const D4 = await addMember({ surname: '李', given_name: '快测赘多', generation: 2, gender: 2, father_id: G.id, rank: '行五' })
  await openAddSpouseDialog(D4.id)
  ok(await typeItem().count() === 0, 'D4（女儿多配偶）：弹窗没有「类型」下拉')
  await fillField('姓', '周'); await fillField('名', '赘一')
  await page.locator('.el-dialog:visible .el-radio-button:has-text("入赘")').click(); await sleep(150)
  const [r1] = await Promise.all([
    page.waitForResponse(r => r.request().method() === 'POST' && new URL(r.url()).pathname === '/api/spouses', { timeout: 15000 }),
    saveDialog()
  ])
  const a1 = await r1.json().catch(() => ({}))
  await waitFor(async () => (await spouseItems().count()) === 1 && (await dialogs().count()) === 0)
  await sleep(300)
  await page.locator('.section button:has-text("添加配偶")').first().click()
  await page.waitForSelector('.el-dialog:visible', { timeout: 8000 }); await sleep(300)
  await fillField('姓', '吴'); await fillField('名', '赘二')
  const [r2] = await Promise.all([
    page.waitForResponse(r => r.request().method() === 'POST' && new URL(r.url()).pathname === '/api/spouses', { timeout: 15000 }),
    saveDialog()
  ])
  const a2 = await r2.json().catch(() => ({}))
  await waitFor(async () => (await spouseItems().count()) === 2 && (await dialogs().count()) === 0)
  ok(a1.type === '正配' && a1.sort_order === 1 && a1.son_in_law_type === '入赘', `D4：第 1 位 = type 正配 / 第1任 / 入赘（${a1.type}/${a1.sort_order}/${a1.son_in_law_type}）`)
  ok(a2.type === '正配' && a2.sort_order === 2 && !a2.son_in_law_type, `D4：第 2 位（未标）= type 正配 / 第2任 / 未标（${a2.type}/${a2.sort_order}/${JSON.stringify(a2.son_in_law_type)}）`)
  ok(JSON.stringify(await spouseTypes()) === JSON.stringify(['入赘', '女婿']), `D4：两位配偶显示 入赘 / 女婿（实际 ${JSON.stringify(await spouseTypes())}）`)
  ok(JSON.stringify(await spouseOrders()) === JSON.stringify(['第1任', '第2任']), `D4：婚次显示 第1任/第2任（实际 ${JSON.stringify(await spouseOrders())}）`)
  // 行传（chuizhu 接口）：多配偶按婚次顺序，关系字 入赘 / 適（不写正配）
  {
    const cz = await api('GET', '/members/chuizhu')
    let d4m = null
    for (const pg of cz.pages || []) for (const g of pg.generations || []) for (const m of g.members || []) if (m.id === D4.id) d4m = m
    const sps = d4m ? d4m.spouses || [] : []
    ok(sps.map((s) => s.name).join('/') === '周氏/吴氏', `D4 行传配偶顺序 = 周氏→吴氏（实际 ${sps.map((s) => s.name).join('/')}）`)
    ok(sps.map((s) => s.rel).join('/') === '入赘/適', `D4 行传配偶关系字 = 入赘/適（实际 ${sps.map((s) => s.rel).join('/')}）`)
    ok(sps.every((s) => !/正配|继配|侧室/.test(s.rel)), 'D4 行传配偶不写 正配/继配/侧室')
    ok(sps.every((s) => s.chart_rel === '女婿' || s.chart_rel === '入赘'), `D4 五世一图关系字仍为 女婿/入赘（实际 ${sps.map((s) => s.chart_rel).join('/')}）`)
  }
  await sleep(300)
  await shot('soninlaw-17-daughter-two-spouses.png')
  await api('DELETE', '/members/' + D4.id)
}

// ===== 9) 入赘子女归属不变（仍挂母亲线，不改库） =====
{
  const c = await api('GET', '/members/' + C1.id)
  ok(Number(c.mother_id) === D1.id && Number(c.father_id) === 0 && c.birth_father_text === '王如意', `子女归属未变：mother_id=女儿、father_id=0、生父谱外文本（实际 ${c.mother_id}/${c.father_id}/${c.birth_father_text}）`)
  ok(Number(c.generation) === 3, `子女世代未被改写（实际 ${c.generation}）`)
  await page.goto(BASE + '/tree', { waitUntil: 'domcontentloaded' })
  await page.waitForTimeout(2200)
  const pm = await page.evaluate((cid) => {
    const el = document.querySelector(`.node-group[data-mid="${cid}"]`)
    return el ? el.getAttribute('data-parent-mid') : null
  }, C1.id)
  ok(Number(pm) === D1.id, `宝塔式：子女挂在女儿（母亲线）下（data-parent-mid=${pm}，期望 ${D1.id}）`)
}

await b.close()
if (pageErrors.length) { console.error('页面报错：', pageErrors.slice(0, 8)); fail.push('页面有 JS 报错') }
if (fail.length) { console.error(`\n❌ ${fail.length} 项失败：\n - ` + fail.join('\n - ')); process.exit(1) }
console.log('\n=== 全部通过 ===')
