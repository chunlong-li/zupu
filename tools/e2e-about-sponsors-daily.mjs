#!/usr/bin/env node
// 「关于我们 → 赞助名单」一天一次拉取 e2e（2027-01-01，测试版 1.4.8.0101.5 起；1.4.8.0101.9 起后端存库）：
//   口径：每过本地 24 点（新的一天）之后的第一次打开才去网关读一次名单；当天其余时间用当天缓存，不再请求。
//   后端已把最近一次成功名单存进数据库、按服务器本地日期「一天只打一次网关」（多个浏览器共享），
//   前端这里只负责「每个浏览器当天只请求一次」（省请求），不再带 ?refresh=1。
//   验证（数的是浏览器对 /api/about/sponsors 的请求次数）：
//     1) 清 localStorage 后首次打开 → 1 次请求（不带 refresh=1），当天日期 + 名单写入 localStorage；
//     2) 同一天再打开（整页刷新 / SPA 内切换回来）→ 0 次请求，名单仍显示当天结果；
//     3) 跨天（改 localStorage 日期 / 假时钟过 00:00）→ 又是首次 → 再请求 1 次；
//     4) 网关不可达（后端 source=none/fallback）→ 回退内置静态名单、当天同样不再重复请求。
//   期望名单由测试先请求本机 /api/about/sponsors 得到（source=gateway 用网关数据，否则用内置静态数据）。
// 用法（隔离测试库/测试实例，别指生产库）：
//   BASE=http://localhost:18832 USER_NAME=e2etest PASS=xxxx node tools/e2e-about-sponsors-daily.mjs
import { chromium } from '/vol1/@appshare/dsh/tools/node_modules/playwright/index.mjs'
import fs from 'node:fs'
import path from 'node:path'

const CHROME = process.env.CHROME || '/vol1/@appshare/dsh/dsh_home/.cache/ms-playwright/chromium_headless_shell-1255/chrome-headless-shell-linux64/chrome-headless-shell'
const BASE = process.env.BASE || 'http://localhost:18832'
const USER = process.env.USER_NAME || 'e2etest'
const PASS = process.env.PASS || ''
const SHOTS = process.env.SHOT_DIR || '/vol1/1000/开发/zupu/docs/screenshots'
if (!PASS) { console.error('缺少 PASS 环境变量'); process.exit(1) }
fs.mkdirSync(SHOTS, { recursive: true })

const fail = []
const ok = (cond, msg) => { console.log((cond ? '✅ ' : '❌ ') + msg); if (!cond) fail.push(msg) }
const sleep = (ms) => new Promise((r) => setTimeout(r, ms))
const SP_API = '/api/about/sponsors'

// 内置静态兜底（与 frontend/src/views/AboutView.vue 保持一致）
const STATIC_SPONSORS = ['*穹', '星光', '朱怀毅', '木易海龍']
const STATIC_THANKS = ['MuLiao-CPU', 'keke2046', '729ys89brd-dotcom']

// 先问本机后端（后端自己按数据库日期一天只打一次网关）：名单来自网关还是 source=none/fallback？
const about = await (await fetch(BASE + SP_API)).json().catch(() => ({}))
const fromGateway = !!about && about.source === 'gateway'
const expectedSponsors = (fromGateway && about.has_sponsors)
  ? (about.sponsors || []).map((s) => String(s.name || '').trim()).filter(Boolean)
  : STATIC_SPONSORS
const expectedThanks = (fromGateway && about.has_thanks)
  ? (about.thanks || []).map((t) => String(t.name || '').trim()).filter(Boolean)
  : STATIC_THANKS
console.log(`ℹ️  后端名单来源：${fromGateway ? '更新网关（gateway）' : '内置静态兜底（none/fallback）'}；期望赞助人 ${expectedSponsors.length} 位 / 感谢 ${expectedThanks.length} 位`)

const login = await (await fetch(BASE + '/api/auth/login', {
  method: 'POST',
  headers: { 'Content-Type': 'application/json' },
  body: JSON.stringify({ username: USER, password: PASS }),
})).json()
if (!login.token) { console.error('登录失败', login); process.exit(1) }

const b = await chromium.launch({ executablePath: CHROME })

// 页面里算「本地时区今天」（与被测代码同口径：本地 24 点翻篇）
const pageToday = (page) => page.evaluate(() => {
  const d = new Date()
  const p = (n) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}`
})

const readDay = (page) => page.evaluate(() => localStorage.getItem('sponsors_fetched_day'))
const readPayload = (page) => page.evaluate(() => {
  try { return JSON.parse(localStorage.getItem('sponsors_fetched_payload') || 'null') } catch (e) { return null }
})
const sponsorNames = async (page) => (await page.locator('.sponsor-content .sponsor-name').allInnerTexts()).map((s) => s.trim())
const thanksNames = async (page) => (await page.locator('.thanks-content .contrib-name').allInnerTexts()).map((s) => s.trim())

async function waitFor(fn, timeout = 8000, step = 150) {
  const t0 = Date.now()
  for (;;) {
    if (await fn()) return true
    if (Date.now() - t0 > timeout) return false
    await sleep(step)
  }
}

// 侧栏菜单 SPA 跳转（不刷新页面，用来验证「同一天再进入关于我们」不重复请求）
async function spaGotoAbout(page) {
  await page.locator('.sidebar .el-menu-item', { hasText: '数据看板' }).first().click()
  await page.waitForSelector('.about-tabs', { state: 'detached', timeout: 10000 }).catch(() => {})
  await sleep(400)
  const aboutItem = page.locator('.sidebar .el-menu-item', { hasText: '关于我们' }).first()
  if (!(await aboutItem.isVisible())) {
    // 当前不在「系统设置」分组里 → 先展开分组（已在分组内时不要再点，会把它收起来）
    await page.locator('.sidebar .el-sub-menu__title', { hasText: '系统设置' }).first().click()
    await sleep(500)
  }
  await aboutItem.click()
  await page.waitForSelector('.about-tabs .el-tabs__item', { timeout: 10000 })
  await sleep(300)
}

function watchAboutRequests(page) {
  const reqs = []
  page.on('request', (req) => { if (req.url().includes(SP_API)) reqs.push(req.url()) })
  return reqs
}

try {
  // ================= 第 1 个浏览器上下文：清空 localStorage 从零开始 =================
  const ctx = await b.newContext({ viewport: { width: 1440, height: 1000 } })
  await ctx.addInitScript(([t, u]) => {
    localStorage.setItem('token', t)
    localStorage.setItem('user', JSON.stringify(u))
    // 关掉「赞助作者」自动弹窗，免得挡点击（与 e2e-about-tabs 一致）
    if (u && u.id) localStorage.setItem('zupu_sponsor_shown:u' + u.id, '1')
  }, [login.token, login.user])
  const page = await ctx.newPage()
  const errs = []
  page.on('pageerror', (e) => errs.push(e.message))
  page.on('console', (m) => { if (m.type() === 'error' && !/favicon|Failed to load resource/.test(m.text())) errs.push(m.text()) })
  const reqs = watchAboutRequests(page)

  // ---- 1) 当天第一次打开：请求 1 次（不带 refresh=1；后端按库里的日期只去网关一次） ----
  await page.goto(BASE + '/about', { waitUntil: 'domcontentloaded' })
  await page.waitForSelector('.about-tabs .el-tabs__item', { timeout: 30000 })
  const gotDay = await waitFor(async () => !!(await readDay(page)), 15000)
  ok(gotDay, '首次打开：当天拉取记录写进 localStorage')
  const today = await pageToday(page)
  ok(await readDay(page) === today, `sponsors_fetched_day = 今天（本地时区 ${today}）`)
  await waitFor(async () => (await sponsorNames(page)).join(',') === expectedSponsors.join(','))
  ok(reqs.length === 1, `首次打开只请求 ${SP_API} 1 次（实际 ${reqs.length} 次）`)
  ok(reqs[0] && !reqs[0].includes('refresh=1'), '首次打开不带 ?refresh=1（后端按库里日期一天只打一次网关）' + (reqs[0] ? `：${reqs[0]}` : ''))
  ok((await sponsorNames(page)).join(',') === expectedSponsors.join(','), `赞助名单显示与期望一致（${(await sponsorNames(page)).join('、') || '空'}）`)
  ok((await thanksNames(page)).join(',') === expectedThanks.join(','), `感谢名单显示与期望一致（${(await thanksNames(page)).join('、') || '空'}）`)
  const payload = await readPayload(page)
  if (fromGateway) {
    ok(!!payload && payload.day === today, 'sponsors_fetched_payload 存的是当天名单（day=今天）')
    ok(!!payload && payload.has_sponsors === true && payload.sponsors.length === expectedSponsors.length,
      `缓存名单条数与网关一致（${payload ? payload.sponsors.length : '-'} 位）`)
  } else {
    ok(!payload, '网关不可达：当天失败只记日期、不存名单（页面继续用内置静态名单）')
  }
  await page.screenshot({ path: path.join(SHOTS, 'about-daily-01-first-open.png') })

  // ---- 2) 同一天再打开（整页刷新）：0 次请求，仍显示当天结果 ----
  await page.reload({ waitUntil: 'domcontentloaded' })
  await page.waitForSelector('.about-tabs .el-tabs__item', { timeout: 30000 })
  await sleep(1200)
  ok(reqs.length === 1, `同一天刷新页面：不再请求网关（累计 ${reqs.length} 次，应仍为 1）`)
  ok((await sponsorNames(page)).join(',') === expectedSponsors.join(','), '同一天刷新：赞助名单仍显示当天缓存结果')
  ok((await thanksNames(page)).join(',') === expectedThanks.join(','), '同一天刷新：感谢名单仍显示当天缓存结果')

  // ---- 2b) 同一天在 SPA 里切换回关于我们（不刷新）：0 次请求 ----
  await spaGotoAbout(page)
  await sleep(600)
  ok(reqs.length === 1, `同一天 SPA 内再进关于我们：仍不请求（累计 ${reqs.length} 次）`)
  ok((await sponsorNames(page)).join(',') === expectedSponsors.join(','), '同一天 SPA 内再进：赞助名单仍为当天结果')

  // ---- 3) 跨天（把记录日期改成昨天）：再次成为当天第一次 → 前端再请求 1 次（后端当天已有数据库缓存，不会重复打网关） ----
  await page.evaluate(() => localStorage.setItem('sponsors_fetched_day', '2020-01-01'))
  await page.reload({ waitUntil: 'domcontentloaded' })
  await page.waitForSelector('.about-tabs .el-tabs__item', { timeout: 30000 })
  await waitFor(async () => (await reqs.length) === 2 && (await readDay(page)) === today, 15000)
  ok(reqs.length === 2, `跨天后首次打开：再次请求 ${SP_API}（累计 ${reqs.length} 次，应为 2）`)
  ok(reqs[1] && !reqs[1].includes('refresh=1'), '跨天后首次打开同样不带 ?refresh=1（是否打网关由后端按库里的日期决定）')
  ok(await readDay(page) === today, '跨天后首次打开：日期记录更新回今天')
  await waitFor(async () => (await sponsorNames(page)).join(',') === expectedSponsors.join(','))
  ok((await sponsorNames(page)).join(',') === expectedSponsors.join(','), '跨天后首次打开：名单与期望一致')
  // 当天第三次打开：又不再请求
  await page.reload({ waitUntil: 'domcontentloaded' })
  await page.waitForSelector('.about-tabs .el-tabs__item', { timeout: 30000 })
  await sleep(1000)
  ok(reqs.length === 2, `跨天后的当天再次打开：不请求（累计 ${reqs.length} 次）`)
  ok(errs.length === 0, '浏览器无 JS 报错' + (errs.length ? '：' + errs.slice(0, 3).join(' | ') : ''))
  await ctx.close()

  // ================= 第 2 个上下文：假时钟真跨 00:00 =================
  const ctx2 = await b.newContext({ viewport: { width: 1440, height: 1000 } })
  await ctx2.addInitScript(([t, u]) => {
    localStorage.setItem('token', t)
    localStorage.setItem('user', JSON.stringify(u))
    if (u && u.id) localStorage.setItem('zupu_sponsor_shown:u' + u.id, '1')
  }, [login.token, login.user])
  const page2 = await ctx2.newPage()
  const reqs2 = watchAboutRequests(page2)
  await page2.clock.install({ time: new Date(2027, 0, 1, 23, 59, 30) })
  await page2.goto(BASE + '/about', { waitUntil: 'domcontentloaded' })
  await page2.waitForSelector('.about-tabs .el-tabs__item', { timeout: 30000 })
  const gotDay2 = await waitFor(async () => (await readDay(page2)) === '2027-01-01', 15000)
  ok(gotDay2 && reqs2.length === 1, `假时钟 23:59:30 首次打开：请求 1 次、记录日期 2027-01-01（请求 ${reqs2.length} 次，日期 ${await readDay(page2)}）`)

  // 假时钟推过 00:00（新的一天）→ 再进关于我们 → 应当重新请求一次
  await page2.clock.setSystemTime(new Date(2027, 0, 2, 0, 0, 10))
  ok(await pageToday(page2) === '2027-01-02', `假时钟跨过 24 点：页面本地日期 = 2027-01-02（实际 ${await pageToday(page2)}）`)
  await spaGotoAbout(page2)
  await waitFor(async () => reqs2.length === 2 && (await readDay(page2)) === '2027-01-02', 15000)
  ok(reqs2.length === 2, `过了 24 点后第一次进关于我们：重新请求网关（累计 ${reqs2.length} 次，应为 2）`)
  ok(reqs2[1] && !reqs2[1].includes('refresh=1'), '跨 24 点后的首次请求同样不带 ?refresh=1')
  ok(await readDay(page2) === '2027-01-02', '跨 24 点后：日期记录变为 2027-01-02')
  // 新的一天再进一次：不请求
  await spaGotoAbout(page2)
  await sleep(600)
  ok(reqs2.length === 2, `跨 24 点后的当天再次进入：不请求（累计 ${reqs2.length} 次）`)
  ok((await sponsorNames(page2)).join(',') === expectedSponsors.join(','), '跨 24 点后的名单显示与期望一致')
  await ctx2.close()
} finally {
  await b.close()
}

if (fail.length) { console.error(`\n❌ ${fail.length} 项失败：\n` + fail.join('\n')); process.exit(1) }
console.log('\n✅ 全部通过')
