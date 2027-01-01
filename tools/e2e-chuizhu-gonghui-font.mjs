#!/usr/bin/env node
// 垂珠体谱书 · 行传姓名格字号 e2e（2027-01-01，测试版 1.4.8.0101.x）：
//   已故者姓名 =「公諱」+ 名（男）/「諱」+ 名（女）。
//   规则：≤4 字与 3 字同档（26px，不再缩小）；5 字起按字数逐档缩小，保证 90→116px 姓名格不裁字。
//   造：「公諱張三」(4 字)、「公諱張三四」(5 字)、「張三」(2 字)、「張三四」(3 字)。
// 用法（隔离测试库/测试实例，别指生产库）：
//   BASE=http://127.0.0.1:18832 USER_NAME=e2etest PASS=xxxx node tools/e2e-chuizhu-gonghui-font.mjs
import { chromium } from '/vol1/@appshare/dsh/tools/node_modules/playwright/index.mjs'
import fs from 'node:fs'
import path from 'node:path'
import { execFileSync } from 'node:child_process'

const CHROME = process.env.CHROME || '/vol1/@appshare/dsh/dsh_home/.cache/ms-playwright/chromium_headless_shell-1255/chrome-headless-shell-linux64/chrome-headless-shell'
const BASE = process.env.BASE || 'http://127.0.0.1:18832'
const USER = process.env.USER_NAME || 'e2etest'
const PASS = process.env.PASS || ''
const SHOTS = process.env.SHOT_DIR || '/vol1/1000/开发/zupu/docs/screenshots'
const PDF_OUT = process.env.PDF_OUT || '/tmp/zupu-e2e'
if (!PASS) { console.error('缺少 PASS 环境变量'); process.exit(1) }
fs.mkdirSync(SHOTS, { recursive: true })
fs.mkdirSync(PDF_OUT, { recursive: true })

const fail = []
const ok = (cond, msg) => { console.log((cond ? '✅ ' : '❌ ') + msg); if (!cond) fail.push(msg) }
const sleep = (ms) => new Promise((r) => setTimeout(r, ms))

const login = await (await fetch(BASE + '/api/auth/login', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ username: USER, password: PASS }) })).json()
if (!login.token) { console.error('登录失败', login); process.exit(1) }
const H = { Authorization: 'Bearer ' + login.token, 'Content-Type': 'application/json' }
async function api(method, p, body) {
  const r = await fetch(BASE + '/api' + p, { method, headers: H, body: body !== undefined ? JSON.stringify(body) : undefined })
  const d = await r.json().catch(() => ({}))
  if (!r.ok) throw new Error(`${method} ${p} → ${r.status()} ${JSON.stringify(d).slice(0, 200)}`)
  return d
}
const fs0 = await api('GET', '/settings/family-surname')
const orig = { book_huigong: fs0.book_huigong !== false }
const SURNAME = fs0.family_surname || '李'
const TEST_NAMES = ['張三', '張三四', '長名字五六七']
const addMember = async (fields) => {
  const payload = { surname: SURNAME, record_type: '内纪', clan_type: '本生', gender: 1, generation: 1, ...fields }
  payload.name = (payload.surname || '') + (payload.given_name || '')
  return api('POST', '/members', payload)
}
async function cleanup() {
  const list = await api('GET', '/members/with-spouses')
  const ids = (list || []).filter((m) => TEST_NAMES.includes(String(m.given_name || ''))).map((m) => m.id).sort((a, b) => b - a)
  for (const id of ids) { try { await api('DELETE', '/members/' + id) } catch (e) {} }
  return ids.length
}
console.log('清理旧测试成员', await cleanup(), '个')

// 造：2 字（張三）、3 字（張三四）、4 字（公諱+張三）、5 字（公諱+張三四）、8 字（公諱+6 字名，检验继续缩小且不裁字）
const P2 = await addMember({ given_name: '張三' })                                  // 張三 = 2 字（在世）
const P3 = await addMember({ given_name: '張三四' })                                // 張三四 = 3 字（在世）
const D4 = await addMember({ given_name: '張三', death_gregorian: '1950' })         // 公諱張三 = 4 字（已故男）
const D5 = await addMember({ given_name: '張三四', death_gregorian: '1950' })       // 公諱張三四 = 5 字（已故男）
const D8 = await addMember({ given_name: '長名字五六七', death_gregorian: '1950' }) // 公諱+6 字名 = 8 字
console.log('造数据：', { P2: P2.id, P3: P3.id, D4: D4.id, D5: D5.id, D8: D8.id })

const b = await chromium.launch({ executablePath: CHROME })
const ctx = await b.newContext({ viewport: { width: 1600, height: 1150 } })
await ctx.addInitScript(([t, u]) => {
  localStorage.setItem('token', t)
  localStorage.setItem('user', JSON.stringify(u))
  if (u && u.id) localStorage.setItem('zupu_sponsor_shown:u' + u.id, '1')
}, [login.token, login.user])
const page = await ctx.newPage()
page._errors = []
page.on('pageerror', (e) => page._errors.push(e.message))
page.on('console', (m) => { if (m.type() === 'error' && !/favicon|Failed to load resource/.test(m.text())) page._errors.push(m.text()) })

const state = () => page.evaluate(() => ({
  sheets: document.querySelectorAll('.sheet[data-page]').length,
  bioSheets: document.querySelectorAll('.bio-sheet').length,
  pageNos: [...document.querySelectorAll('.sheet[data-page]')].map((e) => +e.dataset.page),
}))
async function waitStable({ timeout = 120000 } = {}) {
  const t0 = Date.now()
  let prev = '', since = 0, last = null
  while (Date.now() - t0 < timeout) {
    last = await state()
    const key = JSON.stringify(last)
    if (last.sheets > 0 && key === prev) {
      if (!since) since = Date.now()
      if (Date.now() - since > 1800) return last
    } else since = 0
    prev = key
    await sleep(300)
  }
  throw new Error('页面排版未稳定：' + JSON.stringify(last))
}
async function openBook() {
  await page.goto(BASE + '/suzhu?debugAllSheets=1', { waitUntil: 'domcontentloaded' })
  return waitStable()
}
async function colInfo(id) {
  return page.evaluate((cid) => {
    const el = document.querySelector(`.p-col[data-cid="${cid}"] .p-name`)
    if (!el) return null
    const pv = el.querySelector('.p-v')
    return {
      name: el.innerText.trim(),
      fs: getComputedStyle(el).fontSize,
      clipped: el.scrollWidth > el.clientWidth + 1 || el.scrollHeight > el.clientHeight + 1,
      cellH: el.clientHeight, cellW: el.clientWidth,
      inkH: pv ? pv.getBoundingClientRect().height : 0,
      inkW: pv ? pv.getBoundingClientRect().width : 0,
      cellScrollH: el.scrollHeight, cellScrollW: el.scrollWidth,
    }
  }, id)
}
const pdfPages = (file) => +execFileSync('gs', ['-q', '-dNODISPLAY', '-dNOSAFER', '-c', `(${file}) (r) file runpdfbegin pdfpagecount = quit`], { encoding: 'utf8' }).trim()

try {
  await api('PUT', '/settings/family-surname', { book_huigong: true })
  let st = await openBook()
  const cols = {}
  for (const [k, id] of Object.entries({ P2: P2.id, P3: P3.id, D4: D4.id, D5: D5.id, D8: D8.id })) cols[k] = await colInfo('m' + id)
  for (const [k, v] of Object.entries(cols)) console.log('  ' + k, JSON.stringify(v))
  ok(cols.P2 && cols.P2.name === '張三', `在世者只写名（实际「${cols.P2 && cols.P2.name}」）`)
  ok(cols.P3 && cols.P3.name === '張三四', `在世 3 字本名（实际「${cols.P3 && cols.P3.name}」）`)
  ok(cols.D4 && cols.D4.name === '公諱張三', `已故男姓名 = 公諱+名（实际「${cols.D4 && cols.D4.name}」）`)
  ok(cols.D4 && cols.D4.fs === cols.P2.fs, `4 字「公諱張三」与 3 字/2 字同档字号（4 字 ${cols.D4 && cols.D4.fs} / 2 字 ${cols.P2 && cols.P2.fs}）`)
  ok(cols.P3 && cols.P3.fs === cols.P2.fs, `3 字与 2 字同档（3 字 ${cols.P3 && cols.P3.fs} / 2 字 ${cols.P2 && cols.P2.fs}）`)
  ok(cols.D5 && parseFloat(cols.D5.fs) < parseFloat(cols.P2.fs), `5 字「公諱張三四」再缩小（5 字 ${cols.D5 && cols.D5.fs} < 3 字 ${cols.P2 && cols.P2.fs}）`)
  ok(cols.D8 && parseFloat(cols.D8.fs) < parseFloat(cols.D5.fs), `更多字继续缩小（8 字 ${cols.D8 && cols.D8.fs} < 5 字 ${cols.D5 && cols.D5.fs}）`)
  ok(Object.values(cols).every((c) => c && !c.clipped), '各档姓名格均不裁字（scrollWidth/Height 不超 client）')
  ok(cols.D4 && cols.D4.inkH <= cols.D4.cellH + 1 && cols.D4.inkW <= cols.D4.cellW + 1, `4 字姓名墨迹在格内（墨迹 ${cols.D4 && cols.D4.inkH}x${cols.D4 && cols.D4.inkW} ≤ 格 ${cols.D4 && cols.D4.cellH}x${cols.D4 && cols.D4.cellW}）`)

  // 截图：含「公諱字號三」的行传页
  const sheet = await page.evaluateHandle((cid) => {
    const el = document.querySelector(`.p-col[data-cid="${cid}"]`)
    return el ? el.closest('.sheet') : null
  }, 'm' + D4.id)
  const sheetEl = sheet.asElement()
  if (sheetEl) {
    await sheetEl.scrollIntoViewIfNeeded()
    await sleep(300)
    await sheetEl.screenshot({ path: path.join(SHOTS, 'chuizhu-gonghui-font-01.png') })
  } else ok(false, '截图找不到含公諱字號三的行传页')

  // 打印 / PDF 页数（与改前同库对照）
  await page.emulateMedia({ media: 'print' })
  await sleep(1200)
  const pdfPath = path.join(PDF_OUT, 'gonghui-font.pdf')
  const pdfBuf = await page.pdf({ format: 'A3', landscape: true, printBackground: true })
  fs.writeFileSync(pdfPath, pdfBuf)
  const pages = pdfPages(pdfPath)
  const bioPages = await page.evaluate(() => [...document.querySelectorAll('.sheet[data-page]')].filter((e) => e.querySelector('.bio-sheet')).length)
  console.log(`  版式：正文 sheets=${st.sheets}，行传页=${bioPages}，PDF=${pages} 页`)
  ok(pages >= st.sheets, `PDF 页数 ${pages} ≥ 正文 ${st.sheets} 页`)
  fs.writeFileSync(path.join(PDF_OUT, 'gonghui-font.json'), JSON.stringify({ pdfPages: pages, sheets: st.sheets, bioPages, cols }, null, 2))

  ok(page._errors.length === 0, '浏览器无 JS 报错' + (page._errors.length ? '：' + page._errors.slice(0, 3).join(' | ') : ''))
} finally {
  try { await api('PUT', '/settings/family-surname', { book_huigong: orig.book_huigong }) } catch (e) { console.log('恢复开关失败', e.message) }
  try { await cleanup() } catch (e) {}
  await b.close()
}

if (fail.length) { console.error(`\n❌ ${fail.length} 项失败：\n` + fail.join('\n')); process.exit(1) }
console.log('\n✅ 全部通过')
