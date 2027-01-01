#!/usr/bin/env node
// 「关于我们」页面 TAG 切换 e2e（2027-01-01，测试版 1.4.8.0101.x）：
//   三个 TAG：关于我们 / 感谢名单 / 赞助名单 可切换；
//   感谢名单 / 赞助名单：优先显示更新网关下发的名单（GET /api/about/sponsors），
//     网关不可达 / 离线时回退到 AboutView 内置静态名单（4 位赞助人 + 3 位贡献者）；
//   期望值由测试先请求本机 /api/about/sponsors 得到（source=gateway 用网关数据，否则用内置静态数据），
//     因此后台改名单后不需要改测试；
//   ⚠️ 2027-01-01 起前端「一天一次」：本脚本每次都是全新浏览器上下文（localStorage 空）→ 打开时请求 1 次；
//     同一天再打开不再请求，由 tools/e2e-about-sponsors-daily.mjs 覆盖；
//   移动端不横向溢出。
// 用法（隔离测试库/测试实例，别指生产库）：
//   BASE=http://127.0.0.1:18832 USER_NAME=e2etest PASS=xxxx node tools/e2e-about-tabs.mjs
import { chromium } from '/vol1/@appshare/dsh/tools/node_modules/playwright/index.mjs'
import fs from 'node:fs'
import path from 'node:path'

const CHROME = process.env.CHROME || '/vol1/@appshare/dsh/dsh_home/.cache/ms-playwright/chromium_headless_shell-1255/chrome-headless-shell-linux64/chrome-headless-shell'
const BASE = process.env.BASE || 'http://127.0.0.1:18832'
const USER = process.env.USER_NAME || 'e2etest'
const PASS = process.env.PASS || ''
const SHOTS = process.env.SHOT_DIR || '/vol1/1000/开发/zupu/docs/screenshots'
if (!PASS) { console.error('缺少 PASS 环境变量'); process.exit(1) }
fs.mkdirSync(SHOTS, { recursive: true })

const fail = []
const ok = (cond, msg) => { console.log((cond ? '✅ ' : '❌ ') + msg); if (!cond) fail.push(msg) }
const sleep = (ms) => new Promise((r) => setTimeout(r, ms))

// 内置静态兜底（与 frontend/src/views/AboutView.vue 保持一致）
const STATIC_THANKS = [
  { name: 'MuLiao-CPU', github: 'https://github.com/MuLiao-CPU', tag: 'PR #5、#7 ~ #16', works: 'PR #5、#7' },
  { name: 'keke2046', github: 'https://github.com/keke2046', tag: 'PR #1、#6', works: 'PR #1' },
  { name: '729ys89brd-dotcom', github: 'https://github.com/729ys89brd-dotcom', tag: 'Issue #2、#3', works: '方位直接添加亲属' },
]
const STATIC_SPONSORS = [
  { name: '*穹', meta: '¥5.00 · 2026-12-31' },
  { name: '星光', meta: '¥6.66 · 2026-11-01' },
  { name: '朱怀毅', meta: '¥88.88 · 2026-12-22' },
  { name: '木易海龍', meta: '¥2.00 · 2026-12-20' },
]

// 先问本机后端：名单来自网关还是 fallback？据此推导页面应显示的期望值
const about = await (await fetch(BASE + '/api/about/sponsors')).json().catch(() => ({}))
const fromGateway = about && about.source === 'gateway'
const expectedThanks = fromGateway && about.has_thanks
  ? (about.thanks || []).map(t => ({
    name: t.name,
    github: /^https?:\/\//i.test(t.github || '') ? t.github : '',
    tag: t.tag || '',
    works: (t.works || []).join('\n'),
  }))
  : STATIC_THANKS
const expectedSponsors = fromGateway && about.has_sponsors
  ? (about.sponsors || []).map(s => ({
    name: s.name,
    meta: [s.amount, s.date, s.note].map(v => String(v || '').trim()).filter(Boolean).join(' · '),
  }))
  : STATIC_SPONSORS
console.log(`ℹ️  名单来源：${fromGateway ? '更新网关（gateway）' : '内置静态兜底（none/fallback）'}；赞助人 ${expectedSponsors.length} 位，感谢名单 ${expectedThanks.length} 位`)

const login = await (await fetch(BASE + '/api/auth/login', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ username: USER, password: PASS }) })).json()
if (!login.token) { console.error('登录失败', login); process.exit(1) }

const b = await chromium.launch({ executablePath: CHROME })
const ctx = await b.newContext({ viewport: { width: 1440, height: 1000 } })
await ctx.addInitScript(([t, u]) => {
  localStorage.setItem('token', t)
  localStorage.setItem('user', JSON.stringify(u))
  if (u && u.id) localStorage.setItem('zupu_sponsor_shown:u' + u.id, '1')
}, [login.token, login.user])
const page = await ctx.newPage()
page._errors = []
page.on('pageerror', (e) => page._errors.push(e.message))
page.on('console', (m) => { if (m.type() === 'error' && !/favicon|Failed to load resource/.test(m.text())) page._errors.push(m.text()) })

try {
  await page.goto(BASE + '/about', { waitUntil: 'domcontentloaded' })
  await page.waitForSelector('.about-tabs .el-tabs__item', { timeout: 30000 })
  await sleep(600)
  const labels = (await page.locator('.about-tabs .el-tabs__item').allInnerTexts()).map((s) => s.trim())
  ok(JSON.stringify(labels) === JSON.stringify(['关于我们', '感谢名单', '赞助名单']), `三个 TAG：关于我们 / 感谢名单 / 赞助名单（实际 ${labels.join(' / ')}）`)

  // 默认：关于我们（原内容与二维码保留）
  ok(await page.locator('.about-content .qr-img').count() === 1, '默认 TAB「关于我们」：原有说明与微信二维码仍在')
  const aboutText = await page.locator('.about-content').innerText()
  ok(/純本地部署|纯本地部署/.test(aboutText) && aboutText.includes('愿这套小小的工具'), '关于我们正文保留')
  await page.screenshot({ path: path.join(SHOTS, 'about-tabs-01-about.png') })

  // 感谢名单
  await page.getByRole('tab', { name: '感谢名单' }).click()
  await page.waitForSelector('.thanks-content', { timeout: 10000 })
  await sleep(400)
  const names = await page.locator('.thanks-content .contrib-name').allInnerTexts()
  ok(names.join(',') === expectedThanks.map(t => t.name).join(','), `感谢名单与期望一致（实际 ${names.join(', ')}）`)
  const links = await page.locator('.thanks-content .contrib-name').evaluateAll((els) => els.map((e) => ({ tag: e.tagName, text: e.textContent.trim(), href: e.getAttribute('href'), target: e.getAttribute('target') })))
  ok(links.every((l, i) => (expectedThanks[i].github
    ? l.tag === 'A' && l.href === expectedThanks[i].github && l.target === '_blank'
    : l.tag === 'SPAN' && !l.href)), '贡献者链接与名单一致（有 GitHub 链接才可点、新窗口打开）')
  const thanksAll = await page.locator('.thanks-content').innerText()
  const missingThanks = expectedThanks.filter((t) => {
    if (t.tag && !thanksAll.includes(t.tag)) return true
    const firstWork = (t.works || '').split('\n')[0].trim()
    return !!(firstWork && !thanksAll.includes(firstWork.slice(0, 18)))
  })
  ok(missingThanks.length === 0, '感谢名单标签与贡献摘要完整显示' + (missingThanks.length ? `（缺：${missingThanks.map(t => t.name).join('、')}）` : ''))
  if (expectedThanks.length === 0) ok(await page.locator('.thanks-content .contrib-item').count() === 0, '感谢名单为空时不显示条目')
  await page.screenshot({ path: path.join(SHOTS, 'about-tabs-02-thanks.png') })

  // 赞助名单
  await page.getByRole('tab', { name: '赞助名单' }).click()
  await page.waitForSelector('.sponsor-content', { timeout: 10000 })
  await sleep(400)
  const spNames = await page.locator('.sponsor-content .sponsor-name').allInnerTexts()
  ok(spNames.join(',') === expectedSponsors.map(s => s.name).join(','), `赞助名单与期望一致（实际 ${spNames.join(', ') || '空'}）`)
  const spItems = await page.locator('.sponsor-content .sponsor-item').allInnerTexts()
  ok(spItems.every((txt, i) => !expectedSponsors[i].meta || txt.includes(expectedSponsors[i].meta)), '赞助人金额 / 日期 / 备注显示正确')
  if (expectedSponsors.length === 0) {
    const spText = await page.locator('.sponsor-content').innerText()
    ok(spText.includes('暂无赞助名单，待补充'), '赞助名单为空时显示占位「暂无赞助名单，待补充」')
    ok(await page.locator('.sponsor-content .sponsor-empty').count() === 1, '赞助名单空位样式节点存在')
  } else {
    ok(await page.locator('.sponsor-content .sponsor-empty').count() === 0, '有赞助人时不显示空占位')
  }
  await page.screenshot({ path: path.join(SHOTS, 'about-tabs-03-sponsors.png') })

  // 移动端：三个 TAG 都能看、无横向溢出
  await page.setViewportSize({ width: 375, height: 780 })
  await sleep(400)
  for (const [tab, sel] of [['关于我们', '.about-content'], ['感谢名单', '.thanks-content'], ['赞助名单', '.sponsor-content']]) {
    await page.getByRole('tab', { name: tab }).click()
    await page.waitForSelector(sel, { timeout: 10000 })
    await sleep(300)
    const m = await page.evaluate((s) => ({
      scrollW: document.documentElement.scrollWidth,
      innerW: window.innerWidth,
      bodyW: document.body.scrollWidth,
      maxRight: Math.max(...[...document.querySelectorAll(s + ' *')].map((e) => e.getBoundingClientRect().right), 0),
    }), sel)
    ok(m.scrollW <= m.innerW + 1 && m.maxRight <= m.innerW + 1, `移动端 375px「${tab}」不横向溢出（scrollWidth=${m.scrollW} ≤ ${m.innerW}，最右=${Math.round(m.maxRight)}）`)
  }
  await page.getByRole('tab', { name: '感谢名单' }).click()
  await sleep(300)
  await page.screenshot({ path: path.join(SHOTS, 'about-tabs-04-mobile-thanks.png'), fullPage: true })
  await page.getByRole('tab', { name: '赞助名单' }).click()
  await sleep(300)
  await page.screenshot({ path: path.join(SHOTS, 'about-tabs-05-mobile-sponsors.png'), fullPage: true })

  ok(page._errors.length === 0, '浏览器无 JS 报错' + (page._errors.length ? '：' + page._errors.slice(0, 3).join(' | ') : ''))
} finally {
  await b.close()
}

if (fail.length) { console.error(`\n❌ ${fail.length} 项失败：\n` + fail.join('\n')); process.exit(1) }
console.log('\n✅ 全部通过')
