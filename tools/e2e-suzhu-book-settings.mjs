#!/usr/bin/env node
// 垂珠体「谱书设置」整理（2026-12-31）浏览器 E2E：
//   ① 工具栏「世系圖」开关已去掉（目录里仍能勾选/隐藏世系圖、隐藏设置仍在服务器）；
//      弹窗由「✏️ 自定義」更名「谱书设置」，内放 配偶名稱 / 無母歸正配 / 目錄顯示・排序；
//      长说明改成 ? 图标（hover 才显示），不再平铺占地方；系统设置里的重复「无母归正配」也移除；
//   ② 改开关 + 勾选/拖动章节后点「確定」→ book_order + suzhu_hidden_units + 两个开关一起保存，
//      页码/目录/世系图位置重排、刷新保持；取消不改；只改开关后点「完成」也保存。
// 用法（先用测试库副本起一套实例，别指生产库）：
//   BASE=http://127.0.0.1:18796 USER_NAME=admin PASS=xxxx node tools/e2e-suzhu-book-settings.mjs
// 依赖：playwright、Chromium（CHROME 可覆盖）。
import { chromium } from '/vol1/@appshare/dsh/tools/node_modules/playwright/index.mjs'
import fs from 'node:fs'
import path from 'node:path'

const CHROME = process.env.CHROME || '/vol1/@appshare/dsh/dsh_home/.cache/ms-playwright/chromium_headless_shell-1255/chrome-headless-shell-linux64/chrome-headless-shell'
const BASE = process.env.BASE || 'http://127.0.0.1:18796'
const USER = process.env.USER_NAME || 'admin'
const PASS = process.env.PASS || ''
const SHOTS = process.env.SHOT_DIR || '/vol1/1000/开发/zupu/docs/screenshots'
if (!PASS) { console.error('缺少 PASS 环境变量'); process.exit(1) }
fs.mkdirSync(SHOTS, { recursive: true })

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
const getFS = async () => await api('GET', '/settings/family-surname')
const getOrder = async () => (await api('GET', '/settings/book-order')).order || ''
const getHidden = async () => (await api('GET', '/settings/suzhu-hidden-units')).units || []
const origHidden = await getHidden()
const origOrder = await getOrder()
const origFS = await getFS()
const origSpouse = !!origFS.spouse_show_name
const origMother = !!origFS.mother_default
// 老库基线：目录顺序/隐藏/两个开关先复位
await api('PUT', '/settings/book-order', { order: '' })
await api('PUT', '/settings/suzhu-hidden-units', { units: [] })
await api('PUT', '/settings/family-surname', { spouse_show_name: false, mother_default: false })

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
async function rowNames() { return unitsDialog().locator('.cz-unit-name').allTextContents() }
async function rowOf(name) { return unitsDialog().locator('.cz-unit-row', { hasText: name }) }
async function dragRow(fromName, toName) {
  const src = await rowOf(fromName)
  const dst = await rowOf(toName)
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
const shot = async (name) => { await page.screenshot({ path: path.join(SHOTS, name) }) }
const tocPageOf = (toc, name) => {
  const row = toc.find((r) => r.startsWith(name))
  const m = row && row.match(/第 (\d+) 页/)
  return m ? +m[1] : null
}
const pagesContinuous = (s) => {
  const all = (s.pageNos || []).concat(s.wushiPageNos || []).slice().sort((a, b) => a - b)
  return all.length === s.sheets + s.wushiPages && all.every((n, i) => n === i + 1)
}
const snapshotKey = (s) => JSON.stringify({ sheets: s.sheets, pageNos: s.pageNos, toc: s.toc, wushiPages: s.wushiPages, wushiPageNos: s.wushiPageNos })

try {
  // ===== 0) 基线 + 工具栏/弹窗结构 =====
  let base = await loadPage({ needWushi: true })
  const baseSnapshot = snapshotKey(base)
  ok(base.sheets > 0 && base.wushiPages > 0, `基线渲染成功：正文 ${base.sheets} 页 + 世系图 ${base.wushiPages} 页`)
  const toolbarText = await page.locator('.toolbar').innerText()
  ok(toolbarText.includes('谱书设置'), '工具栏有「谱书设置」入口')
  ok(!toolbarText.includes('自定義'), '工具栏旧「自定義」按钮已更名')
  ok(!toolbarText.includes('世系圖'), '工具栏「世系圖」开关已去掉')
  ok(!toolbarText.includes('配偶名稱') && !toolbarText.includes('無母歸正配'), '工具栏「配偶名稱 / 無母歸正配」开关已移走')
  ok(await page.locator('.toolbar .el-switch').count() === 1, '工具栏只剩「裝訂」一个开关')

  await openCustom()
  ok((await customDialog().locator('.el-dialog__title').innerText()).trim() === '谱书设置', '弹窗标题为「谱书设置」')
  ok(await customDialog().locator('.cz-switch-spouse').count() === 1, '弹窗里有「配偶名稱」开关')
  ok(await customDialog().locator('.cz-switch-mother').count() === 1, '弹窗里有「無母歸正配」开关')
  const dlgText = await customDialog().innerText()
  ok(!dlgText.includes('按住 ⋮⋮ 上下拖動'), '长说明已收进问号（不在弹窗平铺）')
  ok(!dlgText.includes('頁碼、目錄、世系圖位置都會按新的順序'), '长说明文本未平铺占版面')
  ok(await customDialog().locator('.cz-help-units').count() === 1, '「目錄顯示・排序」旁有 ? 图标')
  await customDialog().locator('.cz-help-units').hover()
  await sleep(500)
  const tipMain = (await page.locator('.el-popper:visible').allInnerTexts()).join(' ')
  ok(tipMain.includes('點「目錄顯示・排序…」可勾選要顯示的章節（預設全選）'), '? hover 显示完整说明（勾选章节/默认全选）')
  ok(tipMain.includes('⋮⋮') && tipMain.includes('頁碼、目錄、世系圖位置都會按新的順序與顯示重排'), '? hover 说明含拖动与重排提示')
  await shot('suzhu-book-settings-01-dialog.png')

  // ===== 1) 弹窗内打开目录显示・排序：说明也收进问号，9 章含世系圖 =====
  await openUnits()
  const unitsText = await unitsDialog().innerText()
  ok(!unitsText.includes('按住左側 ⋮⋮ 拖動'), '目录弹窗长说明也已收进问号')
  ok(await unitsDialog().locator('.cz-help-units-dialog').count() === 1, '目录弹窗里有 ? 图标')
  await unitsDialog().locator('.cz-help-units-dialog').hover()
  await sleep(500)
  const tipUnits = (await page.locator('.el-popper:visible').allInnerTexts()).join(' ')
  ok(tipUnits.includes('取消勾選的章節不排進譜書') && tipUnits.includes('至少保留一章'), '目录弹窗 ? hover 显示勾选/拖动/至少保留一章说明')
  const rowCount = await unitsDialog().locator('.cz-unit-row').count()
  ok(rowCount === 9, `目录显示・排序列出 9 个章节（实际 ${rowCount}）`)
  ok(await unitsDialog().locator('.cz-unit-row', { hasText: '世系圖' }).count() === 1, '「世系圖」仍在章节列表里（可在目录里勾选/隐藏）')
  await shot('suzhu-book-settings-02-units-help.png')

  // ===== 2) 改两个开关 + 拖动/取消勾选 → 点「確定」一起保存 =====
  await unitsDialog().getByRole('button', { name: '取消' }).click()
  await unitsDialog().waitFor({ state: 'hidden' })
  await customDialog().locator('.cz-switch-spouse').click()
  await customDialog().locator('.cz-switch-mother').click()
  await sleep(300)
  ok(await customDialog().locator('.cz-switch-spouse.is-checked').count() === 1, '配偶名稱开关拨到开')
  ok(await customDialog().locator('.cz-switch-mother.is-checked').count() === 1, '無母歸正配开关拨到开')
  ok(!!(await getFS()).spouse_show_name === false && !!(await getFS()).mother_default === false, '只改开关未点确定：服务器值还没变（确定时才一起存）')

  await openUnits()
  const namesBefore = await rowNames()
  ok(namesBefore[namesBefore.length - 1] === '世系圖', `测试前置：世系圖排在最后（${namesBefore.join(' → ')}）`)
  await dragRow('行傳', '世系圖')
  let names = await rowNames()
  ok(names.indexOf('行傳') === names.indexOf('世系圖') - 1, '拖动「行傳」到「世系圖」前生效')
  await (await rowOf('五服圖')).locator('.cz-unit-item').click()
  await sleep(150)
  ok(!(await (await rowOf('五服圖')).locator('input[type=checkbox]').isChecked()), '取消勾选「五服圖」')
  await confirmUnits()
  const after = await waitStable({ needWushi: true })
  const orderAfter = JSON.parse(await getOrder())
  ok(Array.isArray(orderAfter) && orderAfter.length === 9 && orderAfter.indexOf('bio') === orderAfter.indexOf('wushi') - 1,
    `确定后 book_order 写入新顺序（${(orderAfter || []).join(',')}）`)
  ok(JSON.stringify(await getHidden()) === JSON.stringify(['fivefu']), '确定后 suzhu_hidden_units 写入 ["fivefu"]')
  const fsAfter = await getFS()
  ok(!!fsAfter.spouse_show_name === true && !!fsAfter.mother_default === true, '确定时两个开关也一起保存（spouse_show_name / mother_default）')
  ok(names.indexOf('行傳') < names.indexOf('世系圖') && after.toc.findIndex((r) => r.startsWith('行傳')) < after.toc.findIndex((r) => r.startsWith('世系圖')), '目录顺序跟着变：行傳在世系圖前')
  ok(!after.toc.some((r) => r.startsWith('五服圖')) && after.metas.every((m) => m !== '五服圖'), '隐藏五服圖后书与目录都不再出现')
  // 2027-01-01 姓名格 90→116px 后，行传每格正文容量少 1 字 → 同一次保存里切换 spouse_show_name / mother_default
  // 可能让行传多/少 1 页；改用「五服圖=1 页 + 其后章节页码各前移 1」验证隐藏生效，不再依赖整本页数恒定。
  const fivefuPages = base.metas.filter((m) => m === '五服圖').length
  ok(fivefuPages === 1, `基线里五服圖占 1 页（实际 ${fivefuPages} 页）`)
  // 页序也同时重排（五服圖 从譜頭文化之后移到其前）→ 取「两种顺序下都在五服圖之后」的章节做锚点
  ok(tocPageOf(after.toc, '家族大事記') === tocPageOf(base.toc, '家族大事記') - 1, `隐藏五服圖后其后章节页码前移 1（家族大事記 ${tocPageOf(base.toc, '家族大事記')} → ${tocPageOf(after.toc, '家族大事記')}）`)
  ok(after.sheets < base.sheets, `隐藏五服圖后正文总页数减少（${base.sheets} → ${after.sheets}）`)
  ok(after.wushiPageNos[0] === tocPageOf(after.toc, '世系圖'), '世系圖起始页与目录一致（按新顺序/隐藏重排）')
  ok(pagesContinuous(after), '重排后正文+世系图页码合起来 1..N 连续无空号')
  ok(after.emptyPages === 0 && after.spineMismatch === 0, '重排后无空页、版心页码与页序一致')
  await shot('suzhu-book-settings-03-after-save.png')

  // 关闭弹窗（此时已无待存改动，不再发请求）并刷新验证保持
  await closeCustom()
  const firstSnap = snapshotKey(after)
  let reloaded = await loadPage({ needWushi: true })
  ok(snapshotKey(reloaded) === firstSnap, '刷新后顺序/隐藏/重排结果保持（逐项一致）')
  ok((await getOrder()) === JSON.stringify(orderAfter), '刷新后 book_order 仍为新顺序')
  ok(JSON.stringify(await getHidden()) === JSON.stringify(['fivefu']), '刷新后隐藏设置保持')
  // 回显：开关 + 章节勾选
  await openCustom()
  ok(await customDialog().locator('.cz-switch-spouse.is-checked').count() === 1, '刷新后弹窗回显：配偶名稱=开')
  ok(await customDialog().locator('.cz-switch-mother.is-checked').count() === 1, '刷新后弹窗回显：無母歸正配=开')
  await openUnits()
  ok(await (await rowOf('五服圖')).locator('input[type=checkbox]').isChecked() === false, '刷新后章节回显：五服圖未勾选')
  ok((await rowNames()).indexOf('行傳') === (await rowNames()).indexOf('世系圖') - 1, '刷新后章节回显：行傳仍在世系圖前')
  await shot('suzhu-book-settings-04-reload-echo.png')

  // ===== 3) 取消不改（拖动 + 取消勾选后点取消 → book_order/hidden/开关都不变） =====
  const orderBeforeCancel = await getOrder()
  const hiddenBeforeCancel = await getHidden()
  await dragRow('名人傳記', '世系圖')
  await (await rowOf('行傳')).locator('.cz-unit-item').click()
  await sleep(150)
  await unitsDialog().getByRole('button', { name: '取消' }).click()
  await unitsDialog().waitFor({ state: 'hidden' })
  await closeCustom()
  ok((await getOrder()) === orderBeforeCancel, '取消不改 book_order')
  ok(JSON.stringify(await getHidden()) === JSON.stringify(hiddenBeforeCancel), '取消不改 suzhu_hidden_units')
  ok(!!(await getFS()).spouse_show_name === true && !!(await getFS()).mother_default === true, '取消不改两个开关')
  const stillSnap = await waitStable({ needWushi: true })
  ok(snapshotKey(stillSnap) === firstSnap, '取消后整书排版与取消前逐项一致')

  // ===== 4) 只改开关，点「完成」也保存（弹窗关闭路径） =====
  await openCustom()
  await customDialog().locator('.cz-switch-spouse').click()
  await sleep(200)
  await closeCustom()
  await sleep(500)
  ok(!!(await getFS()).spouse_show_name === false, '弹窗内改开关后点「完成」也保存（spouse_show_name=false）')
  await waitStable({ needWushi: true })
  // 关回去（供后续系统设置保存验证）
  await openCustom()
  await customDialog().locator('.cz-switch-spouse').click()
  await sleep(200)
  await closeCustom()
  await sleep(500)
  ok(!!(await getFS()).spouse_show_name === true, '开关改回开并保存')

  // ===== 5) 系统设置里重复的「无母归正配」已移除；保存系统设置不会覆盖服务器上的 mother_default =====
  await page.goto(BASE + '/settings', { waitUntil: 'domcontentloaded' })
  await page.waitForSelector('.settings-form')
  await sleep(600)
  const settingsText = await page.locator('.settings-page').innerText()
  ok(!settingsText.includes('无母归正配'), '系统设置里已无「无母归正配」开关（避免重复两套）')
  await page.getByRole('button', { name: '保存家族设置' }).click()
  await page.waitForTimeout(1500)
  await page.waitForSelector('.settings-form', { timeout: 20000 }).catch(() => {})
  const fsAfterSettingsSave = await getFS()
  ok(!!fsAfterSettingsSave.mother_default === true, '保存系统设置不会把 mother_default 冲回默认（字段级部分更新）')
  ok(!!fsAfterSettingsSave.spouse_show_name === true, '保存系统设置不会把 spouse_show_name 冲掉')
  // 牒记式（/demo-dieji）工具栏里重复的「无母归正配」开关也一并移除（全局设置统一收进谱书设置）
  await page.goto(BASE + '/demo-dieji', { waitUntil: 'domcontentloaded' })
  await page.waitForTimeout(1500)
  const djText = await page.locator('body').innerText()
  ok(!djText.includes('无母归正配'), '牒记式工具栏里重复的「无母归正配」开关已移除')

  // ===== 6) 老库未设置口径：隐藏设置清空后，世系圖仍可只靠目录勾选隐藏（无工具栏开关） =====
  await api('PUT', '/settings/suzhu-hidden-units', { units: ['wushi'] })
  let noWushi = await loadPage({ needWushi: false })
  ok(noWushi.wushiPages === 0 && !noWushi.toc.some((r) => r.startsWith('世系圖')), '目录里取消勾选世系圖 → 不排进谱书/目录（无工具栏开关也生效）')
  // 此时 switches 仍为开（与 firstSnap 同）；五服圖 从隐藏变显示 → 正文比 firstSnap 多 1 页，世系圖隐藏不动正文
  ok(noWushi.sheets === after.sheets + 1, `隐藏世系圖不动正文页数（五服圖显示后正文 ${noWushi.sheets} 页 = ${after.sheets}+1，世系圖 ${noWushi.wushiPages} 页不计入正文）`)
  const baseAgain = await (async () => { await api('PUT', '/settings/suzhu-hidden-units', { units: ['fivefu'] }); return loadPage({ needWushi: true }) })()
  ok(snapshotKey(baseAgain) === firstSnap, '勾回世系圖 → 恢复保存后的排版')

  ok(page._errors.length === 0, '浏览器无 JS 报错' + (page._errors.length ? '：' + page._errors.slice(0, 3).join(' | ') : ''))
} finally {
  try { await api('PUT', '/settings/suzhu-hidden-units', { units: origHidden }) } catch (e) { console.log('恢复隐藏章节设置失败', e.message) }
  try { await api('PUT', '/settings/book-order', { order: origOrder }) } catch (e) { console.log('恢复书序设置失败', e.message) }
  try { await api('PUT', '/settings/family-surname', { spouse_show_name: origSpouse, mother_default: origMother }) } catch (e) { console.log('恢复开关设置失败', e.message) }
  await b.close()
}

if (fail.length) { console.error(`\n=== 有失败项：${fail.length} ===\n` + fail.join('\n')); process.exit(1) }
console.log('\n=== 全部通过 ===')
