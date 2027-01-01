#!/usr/bin/env node
// 垂珠体行传：女儿配偶关系字 = 適（普通出嫁/未标）；入赘/招赘/嫖赘/由聘子 各写其字（按属主「赘婿称呼表」扩展）。
// 男成员出赘（clan_type=出赘）：行传正文写「出赘（妻儿子女不再入本姓谱）」，不挂岳父。
// 五世图/五世一图/牒记式/成员详情/配偶卡/各世系图仍显示 女婿 / 入赘 标签（只改行传）。
//
// 用法：BASE=http://127.0.0.1:18811 USER_NAME=admin PASS=admin123 node tools/e2e-chuizhu-son-in-law.mjs
// 说明：只连沙箱/测试库；测试成员 given_name 含「适测」，开始时自动清理。
// 覆盖：
//   1) 造数据：女儿甲+普通出嫁、女儿乙+入赘、女儿丙+未标、女儿丁+两位配偶（再嫁/再招赘）、女儿戊+招赘、女儿己+嫖赘、女儿庚+由聘子、男成员出赘、儿子+正配/继配；
//   2) 接口：行传 spouses[].rel = 適/入赘/招赘/嫖赘/由聘子（男性 配/繼配）；chart_rel 同步新类型；
//   3) 行传 DOM：普通出嫁/未标 → 適，入赘 → 入赘，招赘/嫖赘/由聘子 → 各自字，男性 → 配/繼配；不写 正配/继配/侧室；
//      多配偶按婚次 入赘→再適（2026-12-31 谱例：再嫁书「再適」）；
//   4) 其它视图：五世一图(chart)、世系图(wushi-sheet)、牒记式、成员详情、配偶资料页、宝塔式；出赘不误挂岳父；
//   5) 截图 docs/screenshots/chuizhu-son-in-law-01-xingzhuan.png。
import { chromium } from '/vol1/@appshare/dsh/tools/node_modules/playwright/index.mjs'
import fs from 'node:fs'

const CHROME = process.env.CHROME || '/vol1/@appshare/dsh/dsh_home/.cache/ms-playwright/chromium_headless_shell-1255/chrome-headless-shell-linux64/chrome-headless-shell'
const BASE = process.env.BASE || 'http://127.0.0.1:18811'
const USER = process.env.USER_NAME || 'admin'
const PASS = process.env.PASS || ''
const SHOTS = process.env.SHOT_DIR || '/vol1/1000/开发/zupu/docs/screenshots'
if (!PASS) { console.error('缺少 PASS 环境变量'); process.exit(1) }
fs.mkdirSync(SHOTS, { recursive: true })
const sleep = (ms) => new Promise((r) => setTimeout(r, ms))
const clean = (s) => String(s == null ? '' : s).replace(/\s+/g, '').trim()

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
  const ids = (list || []).filter((m) => String(m.given_name || '').includes('适测')).map((m) => m.id).sort((a, b) => b - a)
  for (const id of ids) { try { await api('DELETE', '/members/' + id) } catch (e) {} }
  return ids.length
}
const addMember = async (fields) => {
  const payload = { surname: '李', record_type: '内纪', clan_type: '本生', gender: 1, generation: 1, ...fields }
  payload.name = (payload.surname || '') + (payload.given_name || '')
  return api('POST', '/members', payload)
}
const addSpouse = (memberId, fields) => api('POST', '/spouses', { member_id: memberId, type: '正配', ...fields })

console.log('清理旧测试成员', await cleanup(), '个')

// ---------- 1) 造数据 ----------
const G = await addMember({ given_name: '适测祖', generation: 1, gender: 1 })
const DA = await addMember({ given_name: '适测女甲', generation: 2, gender: 2, father_id: G.id, rank: '行一' })
const DB = await addMember({ given_name: '适测女乙', generation: 2, gender: 2, father_id: G.id, rank: '行二' })
const DC = await addMember({ given_name: '适测女丙', generation: 2, gender: 2, father_id: G.id, rank: '行三' })
const DD = await addMember({ given_name: '适测女丁', generation: 2, gender: 2, father_id: G.id, rank: '行四' })
const DE = await addMember({ given_name: '适测女戊', generation: 2, gender: 2, father_id: G.id, rank: '行五' })
const DF = await addMember({ given_name: '适测女己', generation: 2, gender: 2, father_id: G.id, rank: '行六' })
const DG = await addMember({ given_name: '适测女庚', generation: 2, gender: 2, father_id: G.id, rank: '行七' })
const S = await addMember({ given_name: '适测子', generation: 2, gender: 1, father_id: G.id, rank: '行八' })
// 出赘男：无本谱生父，但有一个子女（母亲为本谱女 DG）；若被误当入赘会挂到岳父 G 下
const CZ = await addMember({ surname: '王', given_name: '适测出赘', generation: 1, gender: 1, clan_type: '出赘' })
const CZC = await addMember({ surname: '王', given_name: '适测出赘子', generation: 3, gender: 1, father_id: CZ.id, mother_id: DG.id, rank: '行一' })
// 招赘（不改姓）：女儿戊的子女挂女方（女儿）线（mother_id=女儿、生父谱外文本）
const EC = await addMember({ surname: '李', given_name: '适测招子', generation: 3, gender: 1, mother_id: DE.id, birth_father_text: '冯适测招', rank: '行一' })

const spA = await addSpouse(DA.id, { surname: '王', given_name: '适测婿', sort_order: 1, son_in_law_type: '女婿' })
const spB = await addSpouse(DB.id, { surname: '周', given_name: '适测赘', sort_order: 1, son_in_law_type: '入赘' })
const spC = await addSpouse(DC.id, { surname: '孙', given_name: '适测未', sort_order: 1 })
const spD1 = await addSpouse(DD.id, { surname: '吴', given_name: '适测赘一', sort_order: 1, son_in_law_type: '入赘' })
const spD2 = await addSpouse(DD.id, { surname: '郑', given_name: '适测婿二', sort_order: 2, son_in_law_type: '女婿' })
const spE = await addSpouse(DE.id, { surname: '冯', given_name: '适测招', sort_order: 1, son_in_law_type: '招赘' })
const spF = await addSpouse(DF.id, { surname: '陈', given_name: '适测嫖', sort_order: 1, son_in_law_type: '嫖赘' })
const spG = await addSpouse(DG.id, { surname: '褚', given_name: '适测聘', sort_order: 1, son_in_law_type: '由聘子' })
const spS1 = await addSpouse(S.id, { surname: '钱', given_name: '适测正', type: '正配', sort_order: 1 })
const spS2 = await addSpouse(S.id, { surname: '赵', given_name: '适测继', type: '继配', sort_order: 2 })
console.log('数据：', JSON.stringify({ G: G.id, DA: DA.id, DB: DB.id, DC: DC.id, DD: DD.id, DE: DE.id, DF: DF.id, DG: DG.id, S: S.id, CZ: CZ.id, CZC: CZC.id, EC: EC.id }))

// ---------- 2) 接口断言 ----------
const cz = await api('GET', '/members/chuizhu')
const flat = []
for (const pg of cz.pages || []) for (const g of pg.generations || []) for (const m of g.members || []) flat.push(m)
const mOf = (id) => flat.find((m) => m.id === id)
const sps = (id) => (mOf(id) ? mOf(id).spouses || [] : [])
ok(sps(DA.id).length === 1 && sps(DA.id)[0].rel === '適' && sps(DA.id)[0].chart_rel === '女婿', `接口：女儿甲（普通女婿）行传 rel=適 / chart_rel=女婿（实际 ${JSON.stringify(sps(DA.id).map((s) => [s.rel, s.chart_rel]))}）`)
ok(sps(DB.id).length === 1 && sps(DB.id)[0].rel === '入赘' && sps(DB.id)[0].chart_rel === '入赘', `接口：女儿乙（入赘）行传 rel=入赘 / chart_rel=入赘（实际 ${JSON.stringify(sps(DB.id).map((s) => [s.rel, s.chart_rel]))}）`)
ok(sps(DC.id).length === 1 && sps(DC.id)[0].rel === '適' && sps(DC.id)[0].chart_rel === '女婿', `接口：女儿丙（未标）行传 rel=適 / chart_rel=女婿（实际 ${JSON.stringify(sps(DC.id).map((s) => [s.rel, s.chart_rel]))}）`)
ok(sps(DD.id).map((s) => s.name).join('/') === '吴氏/郑氏', `接口：女儿丁多配偶顺序（吴氏→郑氏）（实际 ${sps(DD.id).map((s) => s.name).join('/')}）`)
ok(sps(DD.id).map((s) => s.rel).join('/') === '入赘/再適', `接口：女儿丁多配偶行传关系字 入赘/再適（实际 ${sps(DD.id).map((s) => s.rel).join('/')}）`)
ok(sps(DD.id).map((s) => s.chart_rel).join('/') === '入赘/女婿', `接口：女儿丁多配偶 chart_rel 仍 入赘/女婿（实际 ${sps(DD.id).map((s) => s.chart_rel).join('/')}）`)
ok(sps(DE.id).length === 1 && sps(DE.id)[0].rel === '招赘' && sps(DE.id)[0].chart_rel === '招赘', `接口：女儿戊（招赘）行传 rel=招赘 / chart_rel=招赘（实际 ${JSON.stringify(sps(DE.id).map((s) => [s.rel, s.chart_rel]))}）`)
ok(sps(DF.id).length === 1 && sps(DF.id)[0].rel === '嫖赘' && sps(DF.id)[0].chart_rel === '嫖赘', `接口：女儿己（嫖赘）行传 rel=嫖赘 / chart_rel=嫖赘（实际 ${JSON.stringify(sps(DF.id).map((s) => [s.rel, s.chart_rel]))}）`)
ok(sps(DG.id).length === 1 && sps(DG.id)[0].rel === '由聘子' && sps(DG.id)[0].chart_rel === '由聘子', `接口：女儿庚（由聘子）行传 rel=由聘子 / chart_rel=由聘子（实际 ${JSON.stringify(sps(DG.id).map((s) => [s.rel, s.chart_rel]))}）`)
ok([...sps(DE.id), ...sps(DF.id), ...sps(DG.id)].every((s) => !/正配|继配|侧室/.test(s.rel)), '接口：新增婚配类型行传关系字不出现 正配/继配/侧室')
// 出赘：行传关系格/正文看得出「出赘」，且不被当入赘挂岳父（不误挂）
{
  const czm = mOf(CZ.id)
  ok(!!czm, '接口：出赘男成员在行传中')
  ok(czm && czm.rel === '出赘', `接口：出赘者关系格 = 出赘（实际 ${JSON.stringify(czm && czm.rel)}）`)
  ok(czm && String(czm.adopt || '').includes('出赘') && String(czm.adopt || '').includes('妻儿子女不再入本姓谱'), `接口：出赘者正文含「出赘（妻儿子女不再入本姓谱）」（实际 ${JSON.stringify(czm && czm.adopt)}）`)
}
ok(sps(S.id).map((s) => s.rel).join('/') === '配/繼配', `接口：男性配偶行传关系字仍 配/繼配（实际 ${sps(S.id).map((s) => s.rel).join('/')}）`)
ok(sps(S.id).map((s) => s.chart_rel).join('/') === '配/繼配', `接口：男性配偶 chart_rel 仍 配/繼配（实际 ${sps(S.id).map((s) => s.chart_rel).join('/')}）`)
ok([...sps(DA.id), ...sps(DB.id), ...sps(DC.id), ...sps(DD.id)].every((s) => !/正配|继配|侧室/.test(s.rel)), '接口：女儿配偶行传关系字不出现 正配/继配/侧室')

// ---------- 3) 浏览器 ----------
const b = await chromium.launch({ executablePath: CHROME })
const ctx = await b.newContext({ viewport: { width: 1600, height: 1100 } })
await ctx.addInitScript(([t, u]) => {
  localStorage.setItem('token', t)
  localStorage.setItem('user', JSON.stringify(u))
  if (u && u.id) localStorage.setItem('zupu_sponsor_shown:u' + u.id, '1')
}, [login.token, login.user])
const page = await ctx.newPage()
const pageErrors = []
page.on('pageerror', (e) => pageErrors.push(String(e).slice(0, 300)))
page.on('console', (m) => { if (m.type() === 'error' && !/favicon|Failed to load resource/.test(m.text())) pageErrors.push('[console] ' + m.text().slice(0, 200)) })
const dialogs = () => page.locator('.el-dialog:visible')
async function closeSponsor() {
  const dlg = dialogs()
  if (await dlg.count()) {
    const txt = await dlg.first().innerText().catch(() => '')
    if (txt.includes('赞助作者')) { await page.keyboard.press('Escape').catch(() => {}); await sleep(200) }
  }
}
async function shot(name) { await page.screenshot({ path: `${SHOTS}/${name}` }) }

// 3a) 行传 + 五世一图 + 世系图
await page.goto(BASE + '/suzhu?debugAllSheets=1', { waitUntil: 'domcontentloaded' })
await page.waitForSelector('.bio-sheet .p-col', { timeout: 60000 })
await sleep(2500)
await closeSponsor()
// PR #13 书页窗口化：屏外页默认不挂 DOM；触发 beforeprint 展开全量（打印口径）再核对内容
await page.evaluate(() => window.dispatchEvent(new Event('beforeprint')))
await sleep(800)
const book = await page.evaluate(() => {
  const cols = [...document.querySelectorAll('.p-col[data-spouse="1"]')].map((c) => ({
    name: (c.querySelector('.p-name')?.textContent || '').replace(/\s+/g, ''),
    rel: (c.querySelector('.p-rel')?.textContent || '').replace(/\s+/g, '')
  }))
  const rels = [...document.querySelectorAll('.p-rel .rel2-f')].map((e) => (e.textContent || '').replace(/\s+/g, ''))
  const sheets = [...document.querySelectorAll('.sheet .memb')].map((e) => (e.querySelector('.m-name')?.textContent || '').trim() + '|' + (e.textContent || '').replace(/\s+/g, ''))
  const wushi = [...document.querySelectorAll('.wushi-sheet')].map((e) => e.textContent.replace(/\s+/g, '')).join('|')
  return { cols, rels, sheets, wushi }
})
const colOf = (name) => book.cols.find((c) => c.name === name)
ok(colOf('王适测婿')?.rel === '適', `行传：女儿甲普通女婿 → 適（实际 ${JSON.stringify(colOf('王适测婿')?.rel)}）`)
ok(colOf('周适测赘')?.rel === '入赘', `行传：女儿乙入赘 → 入赘（实际 ${JSON.stringify(colOf('周适测赘')?.rel)}）`)
ok(colOf('孙适测未')?.rel === '適', `行传：女儿丙未标 → 適（实际 ${JSON.stringify(colOf('孙适测未')?.rel)}）`)
ok(colOf('吴适测赘一')?.rel === '入赘' && colOf('郑适测婿二')?.rel === '再適', `行传：女儿丁多配偶关系字 入赘 / 再適（实际 ${JSON.stringify([colOf('吴适测赘一')?.rel, colOf('郑适测婿二')?.rel])}）`)
ok(colOf('冯适测招')?.rel === '招赘', `行传：女儿戊招赘 → 招赘（实际 ${JSON.stringify(colOf('冯适测招')?.rel)}）`)
ok(colOf('陈适测嫖')?.rel === '嫖赘', `行传：女儿己嫖赘 → 嫖赘（实际 ${JSON.stringify(colOf('陈适测嫖')?.rel)}）`)
ok(colOf('褚适测聘')?.rel === '由聘子', `行传：女儿庚由聘子 → 由聘子（实际 ${JSON.stringify(colOf('褚适测聘')?.rel)}）`)
ok(book.rels.includes('招赘') && book.rels.includes('嫖赘') && book.rels.includes('由聘子'), `行传：关系字含 招赘/嫖赘/由聘子（实际含 招赘=${book.rels.includes('招赘')} 嫖赘=${book.rels.includes('嫖赘')} 由聘子=${book.rels.includes('由聘子')}）`)
ok(colOf('钱适测正')?.rel === '配' && colOf('赵适测继')?.rel === '繼配', `行传：男性配偶仍 配 / 繼配（钱=${JSON.stringify(colOf('钱适测正')?.rel)} 赵=${JSON.stringify(colOf('赵适测继')?.rel)}）`)
ok(book.rels.includes('適') && book.rels.includes('入赘') && !book.rels.includes('女婿'), `行传：关系字含 適/入赘、不再含 女婿（实际含 適=${book.rels.includes('適')} 入赘=${book.rels.includes('入赘')} 女婿=${book.rels.includes('女婿')}）`)
ok(!book.rels.some((x) => /正配|继配|侧室/.test(x)), '行传：不出现 正配/继配/侧室')
ok(book.cols.filter((c) => c.rel === '適').length >= 2 && book.cols.filter((c) => c.rel === '入赘').length >= 2, `行传：適 ${book.cols.filter((c) => c.rel === '適').length} 格 / 入赘 ${book.cols.filter((c) => c.rel === '入赘').length} 格`)
{
  const rowA = book.sheets.find((s) => s.startsWith('适测女甲|'))
  const rowB = book.sheets.find((s) => s.startsWith('适测女乙|'))
  const rowC = book.sheets.find((s) => s.startsWith('适测女丙|'))
  ok(!!rowA && rowA.includes('女婿') && !rowA.includes('適'), `五世一图（书内 chart）：女儿甲仍显示 女婿（${(rowA || '').slice(0, 70)}）`)
  ok(!!rowB && rowB.includes('入赘'), `五世一图（书内 chart）：女儿乙仍显示 入赘（${(rowB || '').slice(0, 70)}）`)
  ok(!!rowC && rowC.includes('女婿'), `五世一图（书内 chart）：女儿丙仍显示 女婿（${(rowC || '').slice(0, 70)}）`)
  ok(book.wushi.includes('入赘') && book.wushi.includes('女婿') && !book.wushi.includes('適'), '世系图（wushi-sheet）：仍显示 入赘/女婿、无 適')
}
try {
  const sheetH = await page.evaluateHandle(() => {
    const col = [...document.querySelectorAll('.p-col[data-spouse="1"]')].find((c) => (c.querySelector('.p-rel')?.textContent || '').trim() === '適' && (c.querySelector('.p-name')?.textContent || '').includes('王适测婿'))
    return col ? col.closest('.sheet') : null
  })
  const sheetEl = sheetH.asElement()
  if (sheetEl) { await sheetEl.scrollIntoViewIfNeeded(); await sleep(400); await sheetEl.screenshot({ path: `${SHOTS}/chuizhu-son-in-law-01-xingzhuan.png` }) }
} catch (e) { /* 截图失败不影响断言 */ }

// 3b) 成员详情 + 配偶资料页仍 女婿/入赘
await page.goto(`${BASE}/member/${DA.id}`, { waitUntil: 'domcontentloaded' })
await page.waitForSelector('.member-detail', { timeout: 15000 }); await closeSponsor(); await sleep(500)
ok(clean(await page.locator('.spouse-item .spouse-type-tag').first().innerText()) === '女婿', `成员详情（女儿甲配偶）：仍显示 女婿`)
await page.goto(`${BASE}/member/${DB.id}`, { waitUntil: 'domcontentloaded' })
await page.waitForSelector('.member-detail', { timeout: 15000 }); await closeSponsor(); await sleep(500)
ok(clean(await page.locator('.spouse-item .spouse-type-tag').first().innerText()) === '入赘', `成员详情（女儿乙配偶）：仍显示 入赘`)
await page.goto(`${BASE}/spouse/${spA.id}`, { waitUntil: 'domcontentloaded' })
await page.waitForSelector('.spouse-detail', { timeout: 15000 }); await closeSponsor(); await sleep(500)
ok(clean(await page.locator('.spouse-detail .spouse-type-tag').innerText()) === '女婿', '配偶资料页（普通女婿）：仍显示 女婿')
await page.goto(`${BASE}/spouse/${spB.id}`, { waitUntil: 'domcontentloaded' })
await page.waitForSelector('.spouse-detail', { timeout: 15000 }); await closeSponsor(); await sleep(500)
ok(clean(await page.locator('.spouse-detail .spouse-type-tag').innerText()) === '入赘', '配偶资料页（入赘）：仍显示 入赘')
// 新类型：成员详情/配偶资料页标签
for (const [id, want] of [[DE.id, '招赘'], [DF.id, '嫖赘'], [DG.id, '由聘子']]) {
  await page.goto(`${BASE}/member/${id}`, { waitUntil: 'domcontentloaded' })
  await page.waitForSelector('.member-detail', { timeout: 15000 }); await closeSponsor(); await sleep(400)
  const tag = clean(await page.locator('.spouse-item .spouse-type-tag').first().innerText())
  ok(tag === want, `成员详情（女儿 ${want}）：配偶标签 = ${want}（实际 ${tag}）`)
}
// 出赘男成员详情：标签 + 说明
await page.goto(`${BASE}/member/${CZ.id}`, { waitUntil: 'domcontentloaded' })
await page.waitForSelector('.member-detail', { timeout: 15000 }); await closeSponsor(); await sleep(400)
{
  const txt = clean(await page.locator('.member-detail').innerText())
  ok(txt.includes('出赘') && txt.includes('妻儿子女不再入本姓谱'), `出赘成员详情：显示「出赘」及「妻儿子女不再入本姓谱」（${txt.slice(0, 120)}）`)
}

// 3c) 牒记式（/demo-dieji 与 /demo-dieji-land）仍 女婿/入赘
for (const path of ['/demo-dieji', '/demo-dieji-land']) {
  await page.goto(BASE + path, { waitUntil: 'domcontentloaded' })
  await sleep(2500); await closeSponsor()
  // PR #13 书页窗口化：先触发 beforeprint 展开全量再读整本文字
  await page.evaluate(() => window.dispatchEvent(new Event('beforeprint')))
  await sleep(800)
  const text = await page.evaluate(() => (document.body.textContent || '').replace(/\s+/g, ''))
  ok(text.includes('配偶王适测婿（女婿）'), `${path}：普通女婿资料格 = 配偶王适测婿（女婿）`)
  ok(text.includes('配偶周适测赘（入赘）'), `${path}：入赘资料格 = 配偶周适测赘（入赘）`)
  ok(text.includes('配偶孙适测未（女婿）'), `${path}：未标资料格 = 配偶孙适测未（女婿）`)
  ok(text.includes('配偶钱适测正') && !text.includes('配偶钱适测正（'), `${path}：男性配偶不挂入赘/女婿标签`)
}

// 3d) 宝塔式资料卡仍 女婿/入赘
await page.goto(BASE + '/tree', { waitUntil: 'domcontentloaded' })
await page.waitForTimeout(2200); await closeSponsor()
const treeText = await page.evaluate(([a, b]) => {
  const grp = (id) => {
    const el = document.querySelector(`.node-group[data-mid="${id}"]`)
    return el ? el.textContent.replace(/\s+/g, '') : ''
  }
  return { a: grp(a), b: grp(b) }
}, [DA.id, DB.id])
ok(treeText.a.includes('女婿') && !/正配|继配|侧室/.test(treeText.a), `/tree 宝塔式：女儿甲配偶仍 女婿（${(treeText.a || '').slice(0, 60)}）`)
ok(treeText.b.includes('入赘') && !/正配|继配|侧室/.test(treeText.b), `/tree 宝塔式：女儿乙配偶仍 入赘（${(treeText.b || '').slice(0, 60)}）`)

ok(pageErrors.length === 0, `浏览器无 JS 报错（${pageErrors.slice(0, 2).join(' | ')}）`)

// 3e) 出赘不误挂岳父：/tree 上出赘者不挂在 G（岳父）下
{
  await page.goto(BASE + '/tree', { waitUntil: 'domcontentloaded' })
  await page.waitForTimeout(2200); await closeSponsor()
  const parentMid = await page.evaluate((id) => {
    const el = document.querySelector(`.node-group[data-mid="${id}"]`)
    return el ? el.getAttribute('data-parent-mid') : null
  }, CZ.id)
  ok(String(parentMid || '') !== String(G.id), `/tree：出赘者不误挂到岳父 G(${G.id}) 下（data-parent-mid=${parentMid}）`)
  const parentEC = await page.evaluate((id) => {
    const el = document.querySelector(`.node-group[data-mid="${id}"]`)
    return el ? el.getAttribute('data-parent-mid') : null
  }, EC.id)
  ok(String(parentEC) === String(DE.id), `/tree：招赘（女儿戊）的子女挂女方（女儿 ${DE.id}）线（data-parent-mid=${parentEC}）`)
  const czText = await page.evaluate((id) => {
    const el = document.querySelector(`.node-group[data-mid="${id}"]`)
    return el ? el.textContent.replace(/\s+/g, '') : ''
  }, CZ.id)
  ok(czText.includes('出赘'), `/tree 宝塔式：出赘者带「出赘」标注（${czText.slice(0, 60)}）`)
}

// ---------- 4) 清理（保留截图） ----------
console.log('清理测试成员', await cleanup(), '个')
await b.close()
if (fail.length) { console.error(`\n❌ ${fail.length} 项失败：\n` + fail.join('\n')); process.exit(1) }
console.log('\n✅ 全部通过')
