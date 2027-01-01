#!/usr/bin/env node
// 垂珠体「谱书设置 → 目錄顯示（章節多選）」浏览器 E2E。
// 覆盖：默认全选 / 回显 / 全不选提示 / 隐藏行傳（页数/目录/世系图位置重排、无空页）/ 刷新保持 /
//       取消不保存 / 勾回来恢复 / 隐藏中间章节（页码顺移）/ 隐藏世系图 / 未知 key 容忍 /
//       book_order 互不影响 / 导出 PDF 同样跳过隐藏章节（页数对比）。
// 用法（先用测试库副本起一套实例，别指生产库）：
//   BASE=http://127.0.0.1:18765 USER_NAME=e2e PASS=xxxx node tools/e2e-suzhu-hidden-units.mjs
// 依赖：playwright、Chromium（CHROME 可覆盖）、gs（ghostscript）
import { chromium } from '/vol1/@appshare/dsh/tools/node_modules/playwright/index.mjs'
import fs from 'node:fs'
import path from 'node:path'
import { execFileSync } from 'node:child_process'

const CHROME = process.env.CHROME || '/vol1/@appshare/dsh/dsh_home/.cache/ms-playwright/chromium_headless_shell-1255/chrome-headless-shell-linux64/chrome-headless-shell'
const BASE = process.env.BASE || 'http://127.0.0.1:18765'
const USER = process.env.USER_NAME || 'e2e'
const PASS = process.env.PASS || ''
const SHOTS = process.env.SHOT_DIR || '/vol1/1000/开发/zupu/docs/screenshots'
const OUT = process.env.OUT_DIR || '/vol1/@appshare/dsh/buildtmp/suzhu-hidden-units'
if (!PASS) { console.error('缺少 PASS 环境变量'); process.exit(1) }
fs.mkdirSync(SHOTS, { recursive: true })
fs.mkdirSync(OUT, { recursive: true })

const fail = []
const ok = (cond, msg) => { console.log((cond ? '✅ ' : '❌ ') + msg); if (!cond) fail.push(msg) }
const sleep = ms => new Promise(r => setTimeout(r, ms))
const pdfPages = (file) => {
  const out = execFileSync('gs', ['-q', '-dNODISPLAY', '-dNOSAFER', '-c', `(${file}) (r) file runpdfbegin pdfpagecount = quit`], { encoding: 'utf8' })
  return parseInt(out.trim(), 10)
}
const pdfText = (file) => execFileSync('gs', ['-q', '-dNOPAUSE', '-dBATCH', '-sDEVICE=txtwrite', '-sOutputFile=-', file], { encoding: 'buffer', maxBuffer: 256 * 1024 * 1024 }).toString('utf8')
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
await api('PUT', '/settings/suzhu-hidden-units', { units: [] })

const b = await chromium.launch({ executablePath: CHROME })
const ctx = await b.newContext({ viewport: { width: 1600, height: 1150 } })
await ctx.addInitScript(([t, u]) => {
  localStorage.setItem('token', t)
  localStorage.setItem('user', JSON.stringify(u))
  if (u && u.id) localStorage.setItem('zupu_sponsor_shown:u' + u.id, '1')
}, [login.token, login.user])
const page = await ctx.newPage()
const pageErrors = []
page.on('pageerror', e => pageErrors.push(e.message))
page.on('console', m => { if (m.type() === 'error' && !/favicon|Failed to load resource/.test(m.text())) pageErrors.push(m.text()) })

const state = () => page.evaluate(() => ({
  sheets: document.querySelectorAll('.sheet[data-page]').length,
  pageNos: [...document.querySelectorAll('.sheet[data-page]')].map(e => +e.dataset.page),
  toc: [...document.querySelectorAll('.toc-row')].map(e => e.textContent.replace(/\s+/g, ' ').trim()),
  wushiPages: document.querySelectorAll('.wushi-sheet .bp-page').length,
  wushiPageNos: [...document.querySelectorAll('.wushi-sheet .bp-page')].map(e => +e.dataset.pageNo),
  metas: [...document.querySelectorAll('.sheet[data-page] .spine-meta')].map(e => (e.textContent || '').trim()),
  emptyPages: [...document.querySelectorAll('.sheet[data-page]')].filter(e => !e.querySelector('.page')).length,
  spineMismatch: [...document.querySelectorAll('.sheet[data-page]')].filter(e => {
    const sp = e.querySelector('.spine-page')
    return !sp || String(sp.textContent).trim() !== String(e.dataset.page)
  }).length,
}))
async function waitStable({ needWushi = null, minSheets = 1, timeout = 120000 } = {}) {
  const t0 = Date.now()
  let prev = ''
  let since = 0
  let last = null
  while (Date.now() - t0 < timeout) {
    last = await state()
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
async function loadPage({ needWushi = null } = {}) {
  await page.goto(BASE + '/suzhu?debugAllSheets=1', { waitUntil: 'domcontentloaded' })
  return waitStable({ needWushi })
}
const unitsDialog = () => page.locator('.el-dialog:visible').filter({ has: page.locator('.cz-unit-list') })
const customDialog = () => page.locator('.el-dialog:visible').filter({ has: page.locator('.cz-units-btn') })
async function openCustom() {
  await page.locator('.toolbar button', { hasText: '谱书设置' }).click()
  await customDialog().waitFor({ state: 'visible' })
  await sleep(350)
}
async function openUnits() {
  await customDialog().locator('.cz-units-btn').click()
  await unitsDialog().waitFor({ state: 'visible' })
  await sleep(350)
}
async function confirmUnits() {
  await unitsDialog().getByRole('button', { name: '確定' }).click()
  await unitsDialog().waitFor({ state: 'hidden' })
  await sleep(300)
}
async function closeCustom() {
  await customDialog().getByRole('button', { name: '完成' }).click()
  await customDialog().waitFor({ state: 'hidden' })
  await sleep(250)
}
const shot = async (name) => { await page.screenshot({ path: path.join(SHOTS, name) }) }
const tocPageOf = (toc, name) => {
  const row = toc.find(r => r.startsWith(name))
  const m = row && row.match(/第 (\d+) 页/)
  return m ? +m[1] : null
}

try {
  // ===== 0) 基线（未设置 / 老库口径）：默认全显示 =====
  let base = await loadPage({ needWushi: true })
  ok(base.sheets > 0 && base.wushiPages > 0, `基线渲染成功：正文 ${base.sheets} 页 + 世系图 ${base.wushiPages} 页`)
  ok(base.toc.some(r => r.startsWith('行傳')), '基线目录包含「行傳」')
  ok(base.toc.some(r => r.startsWith('世系圖')), '基线目录包含「世系圖」')
  const bioPages = parseInt((base.toc.find(r => r.startsWith('行傳')).match(/共 (\d+) 页/) || [])[1], 10)
  ok(bioPages > 0, `行傳页数 = ${bioPages}`)
  const baseWushiStart = tocPageOf(base.toc, '世系圖')
  ok(baseWushiStart === base.sheets + 1, `世系圖起始页 = ${baseWushiStart}（= 正文 ${base.sheets} + 1）`)
  ok(base.emptyPages === 0 && base.spineMismatch === 0, '基线段落页码连续、无空页')
  const baseSnapshot = JSON.stringify(base)

  await openCustom()
  await shot('suzhu-hidden-units-01-custom-dialog.png')
  ok(await customDialog().locator('.cz-units-btn').isVisible(), '谱书设置弹窗里有「目錄顯示…」按钮')

  // ===== 1) 多选弹窗：默认全选 =====
  await openUnits()
  const items = unitsDialog().locator('.cz-unit-item')
  const itemCount = await items.count()
  ok(itemCount === 9, `目录显示弹窗列出 9 个章节（实际 ${itemCount}）`)
  ok(await unitsDialog().locator('.el-checkbox.is-checked').count() === itemCount, '默认全部勾选')
  ok((await unitsDialog().innerText()).includes('行傳'), '章节列表含「行傳」')
  await shot('suzhu-hidden-units-02-dialog-default-all.png')

  // 全不选 → 提示 + 确定禁用
  await unitsDialog().getByRole('button', { name: '全不選' }).click()
  await sleep(200)
  ok(await unitsDialog().locator('.cz-warn').isVisible(), '全部取消勾选时出现「至少保留一章」提示')
  ok(await unitsDialog().getByRole('button', { name: '確定' }).isDisabled(), '全部取消勾选时「確定」被禁用')
  await shot('suzhu-hidden-units-03-all-none-warning.png')
  await unitsDialog().getByRole('button', { name: '全選' }).click()
  await sleep(150)
  ok(await unitsDialog().locator('.el-checkbox.is-checked').count() === itemCount, '「全選」恢复全部勾选')

  // ===== 2) 取消勾选「行傳」→ 确定：谱书跳过、页码重排、设置落库 =====
  await unitsDialog().locator('.cz-unit-item', { hasText: '行傳' }).click()
  await confirmUnits()
  await closeCustom()
  let after = await waitStable({ needWushi: true })
  ok(after.sheets === base.sheets - bioPages, `隐藏行傳后正文页数 ${base.sheets} → ${after.sheets}（少 ${bioPages}）`)
  ok(after.metas.every(m => m !== '行傳'), '书里不再出现行傳页')
  ok(!after.toc.some(r => r.startsWith('行傳')), '目录不再列行傳')
  ok(tocPageOf(after.toc, '世系圖') === after.sheets + 1, `世系圖起始页重排为 ${tocPageOf(after.toc, '世系圖')}（= ${after.sheets} + 1）`)
  ok(after.pageNos.length === after.sheets && after.pageNos.every((n, i) => n === i + 1), '正文页码 1..N 连续无空号')
  ok(after.emptyPages === 0 && after.spineMismatch === 0, '隐藏后无空页、版心页码与页序一致')
  ok(after.wushiPageNos[0] === after.sheets + 1, `世系圖页从第 ${after.wushiPageNos[0]} 页开始（紧跟正文）`)
  ok(tocPageOf(after.toc, '五世一圖') === tocPageOf(base.toc, '五世一圖'), '行傳在五世一圖之后 → 五世一圖页码不变')
  ok(tocPageOf(after.toc, '世系圖') === baseWushiStart - bioPages, '世系圖页码前移行傳的页数')
  ok(JSON.stringify((await api('GET', '/settings/suzhu-hidden-units')).units) === JSON.stringify(['bio']), '设置已存为 ["bio"]')
  await page.evaluate(() => document.querySelector('.toc-sheet')?.scrollIntoView())
  await sleep(300)
  await shot('suzhu-hidden-units-04-after-hide-bio.png')

  // ===== 3) 重新打开回显 / 刷新后仍生效 =====
  await openCustom()
  await openUnits()
  const bioItem = unitsDialog().locator('.cz-unit-item', { hasText: '行傳' })
  ok(!(await bioItem.locator('input[type=checkbox]').isChecked()), '重新打开弹窗：行傳回显为未勾选')
  ok(await unitsDialog().locator('.el-checkbox.is-checked').count() === itemCount - 1, '其余章节仍为已勾选')
  await shot('suzhu-hidden-units-05-reopen-echo.png')
  // 取消按钮不保存
  await unitsDialog().getByRole('button', { name: '取消' }).click()
  await unitsDialog().waitFor({ state: 'hidden' })
  await closeCustom()
  const stillHidden = (await api('GET', '/settings/suzhu-hidden-units')).units
  ok(JSON.stringify(stillHidden) === JSON.stringify(['bio']), '取消按钮不改设置')
  await page.reload({ waitUntil: 'domcontentloaded' })
  let reloaded = await waitStable({ needWushi: true })
  ok(reloaded.sheets === after.sheets && JSON.stringify(reloaded.toc) === JSON.stringify(after.toc), '刷新后仍保持隐藏行傳（页数/目录一致）')

  // ===== 4) 勾回来 → 恢复原样 =====
  await openCustom()
  await openUnits()
  await unitsDialog().locator('.cz-unit-item', { hasText: '行傳' }).click()
  await confirmUnits()
  await closeCustom()
  let restored = await waitStable({ needWushi: true })
  ok(JSON.stringify(restored) === baseSnapshot, '勾回行傳后整书恢复与基线逐项一致（页数/目录/页码）')

  // ===== 5) 隐藏中间章节（五服图）：后面章节页码整体顺移 1 =====
  await openCustom()
  await openUnits()
  await unitsDialog().locator('.cz-unit-item', { hasText: '五服圖' }).click()
  await confirmUnits()
  await closeCustom()
  let noFive = await waitStable({ needWushi: true })
  ok(noFive.sheets === base.sheets - 1, `隐藏五服圖后正文页数 ${base.sheets} → ${noFive.sheets}`)
  ok(!noFive.toc.some(r => r.startsWith('五服圖')), '目录不再列五服圖')
  const fivePage = tocPageOf(base.toc, '五服圖')
  const expectedNoFiveToc = base.toc.filter(r => !r.startsWith('五服圖')).map(r => {
    const p = +((r.match(/第 (\d+) 页/) || [])[1] || 0)
    return r.replace(/第 \d+ 页$/, '第 ' + (p > fivePage ? p - 1 : p) + ' 页')
  })
  ok(JSON.stringify(noFive.toc) === JSON.stringify(expectedNoFiveToc), '五服圖之后的目录页码逐项前移 1 页')
  ok(noFive.pageNos.every((n, i) => n === i + 1) && noFive.emptyPages === 0 && noFive.spineMismatch === 0, '隐藏中间章节后页码连续、无空页')
  ok(noFive.wushiPageNos[0] === noFive.sheets + 1, '世系圖起始页跟着前移')
  await shot('suzhu-hidden-units-06-hide-middle-chapter.png')
  await openCustom()
  await openUnits()
  await unitsDialog().locator('.cz-unit-item', { hasText: '五服圖' }).click()
  await confirmUnits()
  await closeCustom()
  let back = await waitStable({ needWushi: true })
  ok(JSON.stringify(back) === baseSnapshot, '取消勾选五服圖后再勾回 → 恢复基线')

  // ===== 6) 隐藏世系图（wushi）：整章不显示、目录移除、正文页码不变 =====
  await openCustom()
  await openUnits()
  await unitsDialog().locator('.cz-unit-item', { hasText: '世系圖' }).click()
  await confirmUnits()
  await closeCustom()
  let noWushi = await waitStable({ needWushi: false })
  ok(noWushi.wushiPages === 0, '隐藏世系圖后书里不再排版世系圖')
  ok(!noWushi.toc.some(r => r.startsWith('世系圖')), '目录不再列世系圖')
  ok(noWushi.sheets === base.sheets && JSON.stringify(noWushi.pageNos) === JSON.stringify(base.pageNos), '世系圖在书末：隐藏后正文页数/页码不变')
  ok(JSON.stringify((await api('GET', '/settings/suzhu-hidden-units')).units) === JSON.stringify(['wushi']), '设置已存为 ["wushi"]')
  await shot('suzhu-hidden-units-07-hide-wushi.png')
  await openCustom()
  await openUnits()
  await unitsDialog().locator('.cz-unit-item', { hasText: '世系圖' }).click()
  await confirmUnits()
  await closeCustom()
  let backWushi = await waitStable({ needWushi: true })
  ok(JSON.stringify(backWushi) === baseSnapshot, '勾回世系圖 → 恢复基线')

  // ===== 7) PDF：隐藏行傳也跳过（页数对比） =====
  const baselinePdf = path.join(OUT, 'suzhu-baseline.pdf')
  await page.pdf({ path: baselinePdf, printBackground: true, preferCSSPageSize: true })
  const basePdfPages = pdfPages(baselinePdf)
  const expectedBasePdf = 3 + base.sheets + base.wushiPages + 1   // 封面+内封+目录 + sheets + 世系图 + 牌记
  ok(basePdfPages === expectedBasePdf, `基线 PDF 页数 = ${basePdfPages}（3 + ${base.sheets} + ${base.wushiPages} + 1）`)
  const basePdfText = norm(pdfText(baselinePdf))
  ok(basePdfText.includes('行傳'), '基线 PDF 里能看到行傳')

  await openCustom()
  await openUnits()
  await unitsDialog().locator('.cz-unit-item', { hasText: '行傳' }).click()
  await confirmUnits()
  await closeCustom()
  await waitStable({ needWushi: true })
  const hiddenPdf = path.join(OUT, 'suzhu-hidden-bio.pdf')
  await page.pdf({ path: hiddenPdf, printBackground: true, preferCSSPageSize: true })
  const hiddenPdfPages = pdfPages(hiddenPdf)
  ok(hiddenPdfPages === basePdfPages - bioPages, `隐藏行傳后 PDF 页数 ${basePdfPages} → ${hiddenPdfPages}（少 ${bioPages}）`)
  ok(!norm(pdfText(hiddenPdf)).includes('行傳'), '隐藏后 PDF 里不再出现行傳')
  // 真实「打印 / 导出 PDF」按钮路径仍然走通（拦截 window.print）
  await page.evaluate(() => { window.__printCalls = 0; window.print = () => { window.__printCalls++ } })
  await page.locator('.toolbar button', { hasText: '打印 / 導出 PDF' }).click()
  await page.waitForFunction(() => window.__printCalls > 0, null, { timeout: 120000 })
  ok(true, '点击「打印 / 導出 PDF」仍能触发 window.print()（隐藏章节已不在 DOM）')
  ok(await page.locator('.sheet[data-page] .spine-meta', { hasText: '行傳' }).count() === 0, '导出路径下同样没有行傳页')
  // 证据图：PDF 目录页 3（基线 vs 隐藏行傳）
  const tocBefore = path.join(SHOTS, 'suzhu-hidden-units-08-pdf-toc-before.png')
  const tocAfter = path.join(SHOTS, 'suzhu-hidden-units-09-pdf-toc-after-hide-bio.png')
  execFileSync('gs', ['-q', '-dNOPAUSE', '-dBATCH', '-sDEVICE=png16m', '-r80', '-dFirstPage=3', '-dLastPage=3', '-sOutputFile=' + tocBefore, baselinePdf])
  execFileSync('gs', ['-q', '-dNOPAUSE', '-dBATCH', '-sDEVICE=png16m', '-r80', '-dFirstPage=3', '-dLastPage=3', '-sOutputFile=' + tocAfter, hiddenPdf])
  ok(fs.existsSync(tocBefore) && fs.existsSync(tocAfter), 'PDF 目录页证据图已生成')

  // 恢复全部显示
  await openCustom()
  await openUnits()
  await unitsDialog().locator('.cz-unit-item', { hasText: '行傳' }).click()
  await confirmUnits()
  await closeCustom()
  await waitStable({ needWushi: true })

  // ===== 8) 未知 key 容忍 + 与 book_order 互不影响 =====
  await api('PUT', '/settings/suzhu-hidden-units', { units: ['unknown-x'] })
  let unknownState = await loadPage({ needWushi: true })
  ok(JSON.stringify(unknownState) === baseSnapshot, '未知 key 被忽略：整书与基线逐项一致')
  await openCustom()
  await openUnits()
  ok(await unitsDialog().locator('.el-checkbox.is-checked').count() === itemCount, '未知 key 不影响默认全选回显')
  await unitsDialog().locator('.cz-unit-item', { hasText: '五服圖' }).click()
  await confirmUnits()
  await closeCustom()
  const afterUnknownSave = (await api('GET', '/settings/suzhu-hidden-units')).units
  ok(JSON.stringify(afterUnknownSave) === JSON.stringify(['fivefu', 'unknown-x']), '保存时保留未知 key（unknown-x）')
  await waitStable({ needWushi: true })
  ok((await api('GET', '/settings/book-order')).order === origOrder, '隐藏章节不改 book_order')
  // 用 API 改书序 + 隐藏章节，验证两者并存互不影响
  const customOrder = JSON.stringify(['bio', 'biography', 'fivefu', 'preface', 'events', 'shrine', 'grave', 'chart', 'wushi'])
  await api('PUT', '/settings/book-order', { order: customOrder })
  await api('PUT', '/settings/suzhu-hidden-units', { units: ['fivefu'] })
  let customState = await loadPage({ needWushi: true })
  ok(customState.toc[0].startsWith('行傳'), '自定义 book_order 生效（行傳排到最前）')
  ok(!customState.toc.some(r => r.startsWith('五服圖')), '隐藏章节与自定义书序同时生效')
  ok((await api('GET', '/settings/book-order')).order === customOrder, '隐藏章节不改自定义 book_order')
  ok(customState.pageNos.every((n, i) => n === i + 1) && customState.emptyPages === 0, '自定义书序 + 隐藏章节后页码仍连续无空页')

  ok(pageErrors.length === 0, '浏览器无 JS 报错' + (pageErrors.length ? '：' + pageErrors.slice(0, 3).join(' | ') : ''))
} finally {
  try { await api('PUT', '/settings/suzhu-hidden-units', { units: origHidden }) } catch (e) { console.log('恢复隐藏章节设置失败', e.message) }
  try { await api('PUT', '/settings/book-order', { order: origOrder }) } catch (e) { console.log('恢复书序设置失败', e.message) }
  await b.close()
}

if (fail.length) { console.error(`\n=== 有失败项：${fail.length} ===\n` + fail.join('\n')); process.exit(1) }
console.log('\n=== 全部通过 ===')
