#!/usr/bin/env node
// 垂珠体「✏️ 谱书设置 → 目錄顯示・排序」浏览器 E2E：
// 入口合并（工具栏「目錄排序」开关已移进谱书设置弹窗）/ 章节列表带拖动把手+勾选 / HTML5 拖动排序（视觉反馈）/
// 拖动「行傳」到「世系圖」前 → 书序+目录+页码重排并刷新保持 / 同一弹窗 取消勾选+拖动 一起保存 /
// 取消不保存 / 全不选提示且不可保存 / 触屏（hasTouch）用 ↑↓ 兜底排序 / 未知 key 容错 /
// 导出 PDF 按新顺序与隐藏 / 老库未设置恢复基线。
// 用法（先用测试库副本起一套实例，别指生产库）：
//   BASE=http://127.0.0.1:18765 USER_NAME=admin PASS=xxxx node tools/e2e-suzhu-sort-units.mjs
// 依赖：playwright、Chromium（CHROME 可覆盖）、gs（ghostscript）
import { chromium } from '/vol1/@appshare/dsh/tools/node_modules/playwright/index.mjs'
import fs from 'node:fs'
import path from 'node:path'
import { execFileSync } from 'node:child_process'

const CHROME = process.env.CHROME || '/vol1/@appshare/dsh/dsh_home/.cache/ms-playwright/chromium_headless_shell-1255/chrome-headless-shell-linux64/chrome-headless-shell'
const BASE = process.env.BASE || 'http://127.0.0.1:18765'
const USER = process.env.USER_NAME || 'admin'
const PASS = process.env.PASS || ''
const SHOTS = process.env.SHOT_DIR || '/vol1/1000/开发/zupu/docs/screenshots'
const OUT = process.env.OUT_DIR || '/vol1/@appshare/dsh/buildtmp/suzhu-sort'
if (!PASS) { console.error('缺少 PASS 环境变量'); process.exit(1) }
fs.mkdirSync(SHOTS, { recursive: true })
fs.mkdirSync(OUT, { recursive: true })

const fail = []
const ok = (cond, msg) => { console.log((cond ? '✅ ' : '❌ ') + msg); if (!cond) fail.push(msg) }
const sleep = (ms) => new Promise((r) => setTimeout(r, ms))
const pdfPages = (file) => {
  const out = execFileSync('gs', ['-q', '-dNODISPLAY', '-dNOSAFER', '-c', `(${file}) (r) file runpdfbegin pdfpagecount = quit`], { encoding: 'utf8' })
  return parseInt(out.trim(), 10)
}
const pdfTextPage = (file, page) => {
  const out = execFileSync('gs', ['-q', '-dNOPAUSE', '-dBATCH', '-dFirstPage=' + page, '-dLastPage=' + page, '-sDEVICE=txtwrite', '-sOutputFile=-', file], { encoding: 'buffer', maxBuffer: 64 * 1024 * 1024 }).toString('utf8')
  return out
}
const pdfTextAll = (file) => execFileSync('gs', ['-q', '-dNOPAUSE', '-dBATCH', '-sDEVICE=txtwrite', '-sOutputFile=-', file], { encoding: 'buffer', maxBuffer: 256 * 1024 * 1024 }).toString('utf8')
const norm = (s) => String(s || '').replace(/\s+/g, '')

const login = await (await fetch(BASE + '/api/auth/login', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ username: USER, password: PASS }) })).json()
if (!login.token) { console.error('登录失败', login); process.exit(1) }
const H = { Authorization: 'Bearer ' + login.token, 'Content-Type': 'application/json' }
async function api(method, p, body) {
  const r = await fetch(BASE + '/api' + p, { method, headers: H, body: body !== undefined ? JSON.stringify(body) : undefined })
  const d = await r.json().catch(() => ({}))
  if (!r.ok) throw new Error(`${method} ${p} → ${r.status()} ${JSON.stringify(d).slice(0, 200)}`)
  return d
}
const origHidden = (await api('GET', '/settings/suzhu-hidden-units')).units || []
const origOrder = (await api('GET', '/settings/book-order')).order || ''
// 老库口径：未设置顺序/隐藏
await api('PUT', '/settings/book-order', { order: '' })
await api('PUT', '/settings/suzhu-hidden-units', { units: [] })

const b = await chromium.launch({ executablePath: CHROME })
async function newPage(opts = {}) {
  const ctx = await b.newContext({ viewport: { width: 1600, height: 1150 }, ...opts })
  await ctx.addInitScript(([t, u]) => {
    localStorage.setItem('token', t)
    localStorage.setItem('user', JSON.stringify(u))
    if (u && u.id) localStorage.setItem('zupu_sponsor_shown:u' + u.id, '1')
  }, [login.token, login.user])
  const pg = await ctx.newPage()
  pg._errors = []
  pg.on('pageerror', (e) => pg._errors.push(e.message))
  pg.on('console', (m) => { if (m.type() === 'error' && !/favicon|Failed to load resource/.test(m.text())) pg._errors.push(m.text()) })
  return pg
}
let page = await newPage()
const state = (pg) => pg.evaluate(() => ({
  sheets: document.querySelectorAll('.sheet[data-page]').length,
  pageNos: [...document.querySelectorAll('.sheet[data-page]')].map((e) => +e.dataset.page),
  toc: [...document.querySelectorAll('.toc-row')].map((e) => e.textContent.replace(/\s+/g, ' ').trim()),
  wushiPages: document.querySelectorAll('.wushi-sheet .bp-page').length,
  wushiPageNos: [...document.querySelectorAll('.wushi-sheet .bp-page')].map((e) => +e.dataset.pageNo),
  metas: [...document.querySelectorAll('.sheet[data-page] .spine-meta')].map((e) => (e.textContent || '').trim()),
  emptyPages: [...document.querySelectorAll('.sheet[data-page]')].filter((e) => !e.querySelector('.page')).length,
  spineMismatch: [...document.querySelectorAll('.sheet[data-page]')].filter((e) => {
    const sp = e.querySelector('.spine-page')
    return !sp || String(sp.textContent).trim() !== String(e.dataset.page)
  }).length,
}))
async function waitStable(pg, { needWushi = null, minSheets = 1, timeout = 120000 } = {}) {
  const t0 = Date.now()
  let prev = ''
  let since = 0
  let last = null
  while (Date.now() - t0 < timeout) {
    last = await state(pg)
    const wushiOk = needWushi === null ? true : (needWushi ? last.wushiPages > 0 : last.wushiPages === 0)
    const key = JSON.stringify([last.sheets, last.pageNos, last.toc, last.wushiPages, last.wushiPageNos])
    if (last.sheets >= minSheets && wushiOk && key === prev) {
      if (!since) since = Date.now()
      if (Date.now() - since > 2000) return last
    } else since = 0
    prev = key
    await sleep(350)
  }
  throw new Error('页面排版未稳定：' + JSON.stringify({ sheets: last && last.sheets, wushi: last && last.wushiPages }))
}
async function loadPage(pg, { needWushi = null } = {}) {
  await pg.goto(BASE + '/suzhu?debugAllSheets=1', { waitUntil: 'domcontentloaded' })
  return waitStable(pg, { needWushi })
}
const unitsDialog = (pg) => pg.locator('.el-dialog:visible').filter({ has: pg.locator('.cz-unit-list') })
const customDialog = (pg) => pg.locator('.el-dialog:visible').filter({ has: pg.locator('.cz-units-btn') })
async function openCustom(pg) {
  await pg.locator('.toolbar button', { hasText: '谱书设置' }).click()
  await customDialog(pg).waitFor({ state: 'visible' })
  await sleep(350)
}
async function openUnits(pg) {
  await customDialog(pg).locator('.cz-units-btn').click()
  await unitsDialog(pg).waitFor({ state: 'visible' })
  await sleep(350)
}
async function confirmUnits(pg) {
  await unitsDialog(pg).getByRole('button', { name: '確定' }).click()
  await unitsDialog(pg).waitFor({ state: 'hidden' })
  await sleep(300)
}
async function closeCustom(pg) {
  await customDialog(pg).getByRole('button', { name: '完成' }).click()
  await customDialog(pg).waitFor({ state: 'hidden' })
  await sleep(250)
}
async function rowNames(pg) { return unitsDialog(pg).locator('.cz-unit-name').allTextContents() }
async function rowOf(pg, name) { return unitsDialog(pg).locator('.cz-unit-row', { hasText: name }) }
const shot = async (pg, name) => { await pg.screenshot({ path: path.join(SHOTS, name) }) }
const tocPageOf = (toc, name) => {
  const row = toc.find((r) => r.startsWith(name))
  const m = row && row.match(/第 (\d+) 页/)
  return m ? +m[1] : null
}
const snapshotKey = (s) => JSON.stringify({ sheets: s.sheets, pageNos: s.pageNos, toc: s.toc, wushiPages: s.wushiPages, wushiPageNos: s.wushiPageNos })
// 正文页 + 五世一圖（整章可插在中间）的页码合起来必须是连续的 1..总页数
const pagesContinuous = (s) => {
  const all = (s.pageNos || []).concat(s.wushiPageNos || []).slice().sort((a, b) => a - b)
  return all.length === s.sheets + s.wushiPages && all.every((n, i) => n === i + 1)
}

try {
  // ===== 0) 老库未设置：基线（与改前口径一致）=====
  let base = await loadPage(page, { needWushi: true })
  const baseSnapshot = snapshotKey(base)
  ok(base.sheets > 0 && base.wushiPages > 0, `基线渲染成功：正文 ${base.sheets} 页 + 世系图 ${base.wushiPages} 页`)
  ok(base.emptyPages === 0 && base.spineMismatch === 0, '基线段落页码连续、无空页')
  ok(!(await page.locator('.toolbar').innerText()).includes('目錄排序'), '工具栏已无「目錄排序」开关（入口已合并）')

  await openCustom(page)
  ok(await customDialog(page).locator('.cz-units-btn').isVisible(), '谱书设置弹窗里有「目錄顯示・排序…」按钮')
  ok((await customDialog(page).innerText()).includes('目錄顯示・排序'), '谱书设置弹窗分组标题含「目錄顯示・排序」')
  await shot(page, 'suzhu-sort-units-01-custom-dialog.png')
  await openUnits(page)
  const rows = unitsDialog(page).locator('.cz-unit-row')
  ok(await rows.count() === 9, `目录显示・排序弹窗列出 9 个章节（实际 ${await rows.count()}）`)
  ok(await unitsDialog(page).locator('.cz-unit-handle').count() === 9, '每行都有拖动把手（9 个）')
  ok(await unitsDialog(page).locator('.cz-unit-row[draggable="true"]').count() === 9, '每行均可拖动（draggable=true）')
  ok(await unitsDialog(page).locator('.cz-unit-item').count() === 9, '每行都有 checkbox（9 个）')
  ok(await unitsDialog(page).locator('.el-checkbox.is-checked').count() === 9, '默认全部勾选')
  ok(await unitsDialog(page).locator('.cz-unit-move-btn').count() === 18, '每行都有上移/下移按钮（触屏兜底）')
  const firstRow = unitsDialog(page).locator('.cz-unit-row').first()
  ok(await firstRow.locator('.cz-unit-move-btn').first().isDisabled(), '第一行「上移」禁用')
  ok(await unitsDialog(page).locator('.cz-unit-row').last().locator('.cz-unit-move-btn').last().isDisabled(), '末行「下移」禁用')
  await shot(page, 'suzhu-sort-units-02-dialog-list.png')

  // 全不选提示 + 确定禁用
  await unitsDialog(page).getByRole('button', { name: '全不選' }).click()
  await sleep(200)
  ok(await unitsDialog(page).locator('.cz-warn').isVisible(), '全部取消勾选时出现「至少保留一章」提示')
  ok(await unitsDialog(page).getByRole('button', { name: '確定' }).isDisabled(), '全部取消勾选时「確定」被禁用')
  await unitsDialog(page).getByRole('button', { name: '全選' }).click()
  await sleep(150)
  ok(await unitsDialog(page).locator('.el-checkbox.is-checked').count() === 9, '「全選」恢复全部勾选')

  // 取消不保存：先拖动 + 取消勾选，再点取消
  const namesBeforeCancel = await rowNames(page)
  {
    const src = await rowOf(page, '行傳')
    const dst = await rowOf(page, namesBeforeCancel[0])
    const sb = await src.boundingBox()
    const db = await dst.boundingBox()
    await page.mouse.move(sb.x + sb.width / 2, sb.y + sb.height / 2)
    await page.mouse.down()
    await page.mouse.move(sb.x + sb.width / 2 + 5, sb.y + sb.height / 2 + 5, { steps: 3 })
    await page.mouse.move(db.x + db.width / 2, db.y + db.height * 0.2, { steps: 8 })
    await sleep(200)
    await page.mouse.up()
    await sleep(250)
  }
  await (await rowOf(page, '五服圖')).locator('.cz-unit-item').click()
  await sleep(150)
  const namesAfterCancelDraft = await rowNames(page)
  ok(namesAfterCancelDraft[0] === '行傳', '弹窗内拖动改顺序生效（行傳到最前）')
  ok(!(await (await rowOf(page, '五服圖')).locator('input[type=checkbox]').isChecked()), '弹窗内取消勾选生效（五服圖）')
  await unitsDialog(page).getByRole('button', { name: '取消' }).click()
  await unitsDialog(page).waitFor({ state: 'hidden' })
  await closeCustom(page)
  ok((await api('GET', '/settings/book-order')).order === '', '取消不改 book_order')
  ok(JSON.stringify((await api('GET', '/settings/suzhu-hidden-units')).units) === '[]', '取消不改 suzhu_hidden_units')

  // ===== 1) 拖动把「行傳」移到「世系圖」前：书序/目录/页码重排，刷新保持 =====
  const seedOrder = ['biography', 'wushi', 'fivefu', 'preface', 'events', 'shrine', 'grave', 'chart', 'bio']
  await api('PUT', '/settings/book-order', { order: JSON.stringify(seedOrder) })
  let seed = await loadPage(page, { needWushi: true })
  ok(seed.toc.findIndex((r) => r.startsWith('世系圖')) < seed.toc.findIndex((r) => r.startsWith('行傳')), '测试前置：世系圖排在行傳前')
  const seedWushiPage = tocPageOf(seed.toc, '世系圖')
  await openCustom(page)
  await openUnits(page)
  let names = await rowNames(page)
  ok(names[0] === '名人傳記' && names[1] === '世系圖' && names[names.length - 1] === '行傳', '回显顺序按 book_order：世系圖第 2、行傳最后')
  {
    const src = await rowOf(page, '行傳')
    const dst = await rowOf(page, '世系圖')
    const sb = await src.boundingBox()
    const db = await dst.boundingBox()
    await page.mouse.move(sb.x + sb.width / 2, sb.y + sb.height / 2)
    await page.mouse.down()
    await page.mouse.move(sb.x + sb.width / 2 + 5, sb.y + sb.height / 2 + 5, { steps: 3 })
    await page.mouse.move(db.x + db.width / 2, db.y + db.height * 0.2, { steps: 8 })
    await sleep(200)
    ok((await src.getAttribute('class') || '').includes('is-dragging'), '拖动中：被拖行半透明（is-dragging）')
    ok((await dst.getAttribute('class') || '').includes('drop-before'), '拖动中：目标行显示插入位置（drop-before）')
    await shot(page, 'suzhu-sort-units-03-dragging.png')
    await page.mouse.up()
    await sleep(250)
    ok(!((await src.getAttribute('class') || '').includes('is-dragging')), '松手后行落位并清除拖动样式')
  }
  names = await rowNames(page)
  ok(names[0] === '名人傳記' && names[1] === '行傳' && names[2] === '世系圖', '拖动后弹窗顺序：行傳紧随名人傳記、排在世系圖前')
  await confirmUnits(page)
  await closeCustom(page)
  const afterReorder = await waitStable(page, { needWushi: true })
  const expectedOrder = JSON.stringify(['biography', 'bio', 'wushi', 'fivefu', 'preface', 'events', 'shrine', 'grave', 'chart'])
  ok((await api('GET', '/settings/book-order')).order === expectedOrder, '确定后 book_order 写入新顺序')
  ok((await api('GET', '/settings/suzhu-hidden-units')).units.length === 0, '未取消勾选 → 隐藏设置为空')
  const bioBeforeWushi = afterReorder.toc.findIndex((r) => r.startsWith('行傳')) < afterReorder.toc.findIndex((r) => r.startsWith('世系圖'))
  ok(bioBeforeWushi, '目录顺序跟着变：行傳在世系圖前')
  ok(afterReorder.sheets === seed.sheets, `书序变化不改总页数（${seed.sheets} 页）`)
  ok(afterReorder.wushiPages === seed.wushiPages && afterReorder.wushiPageNos[0] === tocPageOf(afterReorder.toc, '世系圖'), '五世一圖整章随新位置重排')
  ok(afterReorder.wushiPageNos[0] > seedWushiPage, `五世一圖起始页 ${seedWushiPage} → ${afterReorder.wushiPageNos[0]}（按新顺序重排）`)
  ok(pagesContinuous(afterReorder), '重排后正文+五世一圖页码合起来 1..N 连续无空号')
  ok(afterReorder.emptyPages === 0 && afterReorder.spineMismatch === 0, '重排后无空页、版心页码与页序一致')
  await page.evaluate(() => document.querySelector('.toc-sheet')?.scrollIntoView())
  await sleep(300)
  await shot(page, 'suzhu-sort-units-04-after-reorder.png')
  const reorderSnap = snapshotKey(afterReorder)
  let reloaded = await loadPage(page, { needWushi: true })
  ok(snapshotKey(reloaded) === reorderSnap, '刷新后书序/目录/页码保持（与确定后逐项一致）')
  ok((await api('GET', '/settings/book-order')).order === expectedOrder, '刷新后 book_order 仍为新顺序')

  // 导出 PDF 按新顺序
  const orderPdf = path.join(OUT, 'suzhu-order.pdf')
  await page.pdf({ path: orderPdf, printBackground: true, preferCSSPageSize: true })
  const orderPdfPages = pdfPages(orderPdf)
  const expectedOrderPdf = 3 + afterReorder.sheets + afterReorder.wushiPages + 1
  ok(orderPdfPages === expectedOrderPdf, `新顺序 PDF 页数 = ${orderPdfPages}（3 + ${afterReorder.sheets} + ${afterReorder.wushiPages} + 1）`)
  const orderTocText = norm(pdfTextPage(orderPdf, 3))
  ok(orderTocText.includes('行傳') && orderTocText.includes('世系圖') && orderTocText.indexOf('行傳') < orderTocText.indexOf('世系圖'), 'PDF 目录页按新顺序：行傳在世系圖前')

  // ===== 2) 同一弹窗：取消勾选「行傳」+ 拖动排序 一起保存 =====
  await openCustom(page)
  await openUnits(page)
  names = await rowNames(page)
  await (await rowOf(page, '行傳')).locator('.cz-unit-item').click()
  await sleep(150)
  ok(!(await (await rowOf(page, '行傳')).locator('input[type=checkbox]').isChecked()), '弹窗内取消勾选行傳')
  {
    const src = await rowOf(page, '五服圖')
    const dst = await rowOf(page, '世系圖')
    const sb = await src.boundingBox()
    const db = await dst.boundingBox()
    await page.mouse.move(sb.x + sb.width / 2, sb.y + sb.height / 2)
    await page.mouse.down()
    await page.mouse.move(sb.x + sb.width / 2 + 5, sb.y + sb.height / 2 + 5, { steps: 3 })
    await page.mouse.move(db.x + db.width / 2, db.y + db.height * 0.2, { steps: 8 })
    await sleep(200)
    await page.mouse.up()
    await sleep(250)
  }
  names = await rowNames(page)
  ok(names.indexOf('五服圖') < names.indexOf('世系圖'), '弹窗内拖动：五服圖移到世系圖前')
  await shot(page, 'suzhu-sort-units-05-sort-and-hide.png')
  await confirmUnits(page)
  await closeCustom(page)
  const afterBoth = await waitStable(page, { needWushi: true })
  const bioPages = parseInt((afterReorder.toc.find((r) => r.startsWith('行傳')).match(/共 (\d+) 页/) || [])[1], 10)
  ok(bioPages > 0, `行傳页数 = ${bioPages}`)
  ok(JSON.stringify((await api('GET', '/settings/suzhu-hidden-units')).units) === JSON.stringify(['bio']), '隐藏与顺序一起保存：hidden=["bio"]')
  ok((await api('GET', '/settings/book-order')).order === JSON.stringify(['biography', 'bio', 'fivefu', 'wushi', 'preface', 'events', 'shrine', 'grave', 'chart']), '同一次保存 book_order 也写入新顺序')
  ok(afterBoth.sheets === afterReorder.sheets - bioPages, `隐藏行傳后正文页数 ${afterReorder.sheets} → ${afterBoth.sheets}（少 ${bioPages}）`)
  ok(!afterBoth.toc.some((r) => r.startsWith('行傳')) && afterBoth.metas.every((m) => m !== '行傳'), '隐藏后书与目录都不再出现行傳')
  ok(afterBoth.toc.findIndex((r) => r.startsWith('五服圖')) < afterBoth.toc.findIndex((r) => r.startsWith('世系圖')), '隐藏+排序同时生效：目录顺序也按新顺序')
  ok(afterBoth.wushiPageNos[0] === tocPageOf(afterBoth.toc, '世系圖'), '隐藏+排序后五世一圖起始页与目录一致')
  ok(pagesContinuous(afterBoth), '隐藏+排序后正文+五世一圖页码合起来 1..N 连续无空号')
  ok(afterBoth.emptyPages === 0 && afterBoth.spineMismatch === 0, '隐藏+排序后无空页、版心页码一致')
  const bothSnap = snapshotKey(afterBoth)
  reloaded = await loadPage(page, { needWushi: true })
  ok(snapshotKey(reloaded) === bothSnap, '刷新后隐藏+新顺序保持（逐项一致）')

  // 导出 PDF 按新顺序 + 隐藏
  const bothPdf = path.join(OUT, 'suzhu-sort-hidden.pdf')
  await page.pdf({ path: bothPdf, printBackground: true, preferCSSPageSize: true })
  const bothPdfPages = pdfPages(bothPdf)
  ok(bothPdfPages === orderPdfPages - bioPages, `隐藏行傳后 PDF 页数 ${orderPdfPages} → ${bothPdfPages}（少 ${bioPages}）`)
  const bothTocText = norm(pdfTextPage(bothPdf, 3))
  ok(!bothTocText.includes('行傳'), '隐藏后 PDF 目录页不再出现行傳')
  ok(bothTocText.includes('五服圖') && bothTocText.indexOf('五服圖') < bothTocText.indexOf('世系圖'), 'PDF 目录页顺序按新顺序（五服圖在世系圖前）')
  ok(!norm(pdfTextAll(bothPdf)).includes('行傳'), '整份 PDF 不再出现行傳')
  await page.evaluate(() => { window.__printCalls = 0; window.print = () => { window.__printCalls++ } })
  await page.locator('.toolbar button', { hasText: '打印 / 導出 PDF' }).click()
  await page.waitForFunction(() => window.__printCalls > 0, null, { timeout: 120000 })
  ok(true, '点击「打印 / 導出 PDF」仍能触发 window.print()')
  ok(await page.locator('.sheet[data-page] .spine-meta', { hasText: '行傳' }).count() === 0, '导出路径下同样没有行傳页')
  const pdfTocPng = path.join(SHOTS, 'suzhu-sort-units-06-pdf-toc.png')
  execFileSync('gs', ['-q', '-dNOPAUSE', '-dBATCH', '-sDEVICE=png16m', '-r80', '-dFirstPage=3', '-dLastPage=3', '-sOutputFile=' + pdfTocPng, bothPdf])
  ok(fs.existsSync(pdfTocPng), 'PDF 目录页截图已生成')

  // ===== 3) 触屏（hasTouch）用 ↑↓ 按钮兜底排序 =====
  await api('PUT', '/settings/book-order', { order: '' })
  await api('PUT', '/settings/suzhu-hidden-units', { units: [] })
  const touchPage = await newPage({ viewport: { width: 820, height: 1180 }, hasTouch: true, isMobile: false })
  let touchBase = await loadPage(touchPage, { needWushi: true })
  ok(touchBase.sheets > 0, '触屏上下文正常渲染谱书')
  await openCustom(touchPage)
  await openUnits(touchPage)
  const touchBefore = await rowNames(touchPage)
  const downBtn = unitsDialog(touchPage).locator('.cz-unit-row').first().locator('.cz-unit-move-btn').last()
  const bb = await downBtn.boundingBox()
  await touchPage.touchscreen.tap(bb.x + bb.width / 2, bb.y + bb.height / 2)
  await sleep(250)
  const touchAfter = await rowNames(touchPage)
  ok(touchAfter[0] === touchBefore[1] && touchAfter[1] === touchBefore[0], `触屏点击「下移」能排序（${touchBefore[0]} → 第 2 位）`)
  await shot(touchPage, 'suzhu-sort-units-07-touch-move.png')
  await unitsDialog(touchPage).getByRole('button', { name: '確定' }).tap()
  await unitsDialog(touchPage).waitFor({ state: 'hidden' })
  await sleep(300)
  await closeCustom(touchPage)
  const touchRendered = await waitStable(touchPage, { needWushi: true })
  ok(touchRendered.toc[0].startsWith('譜序') && touchRendered.toc.findIndex((r) => r.startsWith('名人傳記')) > 0, '触屏排序保存后谱书目录顺序同步变化（譜序在前、名人傳記不在首位）')
  ok(pagesContinuous(touchRendered) && touchRendered.emptyPages === 0, '触屏排序后页码连续、无空页')
  const touchOrder = JSON.parse((await api('GET', '/settings/book-order')).order)
  ok(Array.isArray(touchOrder) && touchOrder.length === 9 && touchOrder[1] === 'biography', '触屏排序写入 book_order（名人傳記下移到第 2 位）')
  const touchErrors = touchPage._errors.slice()
  await touchPage.context().close()

  // ===== 4) 未知/已删除 key 容错（老库 + 脏设置）=====
  await api('PUT', '/settings/book-order', { order: '' })
  await api('PUT', '/settings/suzhu-hidden-units', { units: [] })
  // 先恢复老库基线，再塞入未知 key
  await api('PUT', '/settings/book-order', { order: JSON.stringify(['ghost-order']) })
  await api('PUT', '/settings/suzhu-hidden-units', { units: ['ghost-hidden'] })
  let unknownState = await loadPage(page, { needWushi: true })
  ok(snapshotKey(unknownState) === baseSnapshot, '未知 key 被忽略：整书与老库基线逐项一致')
  await openCustom(page)
  await openUnits(page)
  ok(await unitsDialog(page).locator('.cz-unit-row').count() === 9, '未知 key 不出现在弹窗，已知章节仍列 9 项')
  ok(await unitsDialog(page).locator('.el-checkbox.is-checked').count() === 9, '隐藏设置里的未知 key 不影响默认全选回显')
  await confirmUnits(page)
  await closeCustom(page)
  const afterUnknown = (await api('GET', '/settings/suzhu-hidden-units')).units
  ok(afterUnknown.includes('ghost-hidden'), '保存时保留隐藏的未知 key（ghost-hidden）')
  const afterUnknownState = await waitStable(page, { needWushi: true })
  ok(snapshotKey(afterUnknownState) === baseSnapshot, '保存未知隐藏 key 后渲染仍与老库基线逐项一致')

  ok(page._errors.length === 0, '浏览器无 JS 报错' + (page._errors.length ? '：' + page._errors.slice(0, 3).join(' | ') : ''))
  ok(touchErrors.length === 0, '触屏上下文无 JS 报错' + (touchErrors.length ? '：' + touchErrors.slice(0, 3).join(' | ') : ''))
} finally {
  try { await api('PUT', '/settings/suzhu-hidden-units', { units: origHidden }) } catch (e) { console.log('恢复隐藏章节设置失败', e.message) }
  try { await api('PUT', '/settings/book-order', { order: origOrder }) } catch (e) { console.log('恢复书序设置失败', e.message) }
  await b.close()
}

if (fail.length) { console.error(`\n=== 有失败项：${fail.length} ===\n` + fail.join('\n')); process.exit(1) }
console.log('\n=== 全部通过 ===')
