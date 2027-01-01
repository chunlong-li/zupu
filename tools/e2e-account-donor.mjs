#!/usr/bin/env node
// 收支簿「捐款人」单框两用（匹配族内成员 / 直接输入名称）真浏览器 E2E：
//   一个框（无单选切换）/ 输入「李」出带标签候选 / 输入「李四」出两个同名候选（长房·李大之子 / 二房·李二之子）/
//   输入「张三（外姓）」无候选（提示无数据）且失焦不清空 → 保存为 donor 文本（member_id=0）/
//   点选候选 → 保存 member_id + 姓名快照 / 编辑回显（成员带标签、非成员文本）/
//   成员↔文本来回切换 / 清空 / 同名非成员不强行并入成员 / 待审列表 / 功德碑统计与 SVG 导出。
// 用法（先用测试库副本起一套实例，别指生产库）：
//   BASE=http://127.0.0.1:18796 USER_NAME=admin PASS=xxxx node tools/e2e-account-donor.mjs
// 依赖：playwright、Chromium（CHROME 可覆盖）。
// 注意：脚本会在库里新建一本捐款账簿/一座功德碑，并写入几笔测试账目（仅用于测试库副本）。
import { chromium } from '/vol1/@appshare/dsh/tools/node_modules/playwright/index.mjs'
import fs from 'node:fs'
import path from 'node:path'

const CHROME = process.env.CHROME || '/vol1/@appshare/dsh/dsh_home/.cache/ms-playwright/chromium_headless_shell-1255/chrome-headless-shell-linux64/chrome-headless-shell'
const BASE = process.env.BASE || 'http://127.0.0.1:18791'
const USER = process.env.USER_NAME || 'admin'
const PASS = process.env.PASS || ''
const SHOTS = process.env.SHOT_DIR || '/vol1/1000/开发/zupu/docs/screenshots'
const OUT = process.env.OUT_DIR || '/vol1/@appshare/dsh/buildtmp/account-donor/e2e'
if (!PASS) { console.error('缺少 PASS 环境变量'); process.exit(1) }
fs.mkdirSync(SHOTS, { recursive: true })
fs.mkdirSync(OUT, { recursive: true })

const fail = []
const ok = (cond, msg) => { console.log((cond ? '✅ ' : '❌ ') + msg); if (!cond) fail.push(msg) }
const sleep = (ms) => new Promise(r => setTimeout(r, ms))

const login = await (await fetch(BASE + '/api/auth/login', {
  method: 'POST', headers: { 'Content-Type': 'application/json' },
  body: JSON.stringify({ username: USER, password: PASS })
})).json()
if (!login.token) { console.error('登录失败', login); process.exit(1) }
const H = { Authorization: 'Bearer ' + login.token, 'Content-Type': 'application/json' }
async function api(method, p, body, token) {
  const r = await fetch(BASE + '/api' + p, {
    method,
    headers: token ? { Authorization: 'Bearer ' + token, 'Content-Type': 'application/json' } : H,
    body: body !== undefined ? JSON.stringify(body) : undefined
  })
  const d = await r.json().catch(() => ({}))
  if (!r.ok) throw new Error(`${method} ${p} → ${r.status()} ${JSON.stringify(d).slice(0, 200)}`)
  return d
}

// ---- 准备：开启收支公示、确保同名成员「李四」×2（长房·李大之子 / 二房·李二之子）存在 ----
await api('PUT', '/accounts/settings', { enabled: true })
let allMembers = await api('GET', '/members')
allMembers = Array.isArray(allMembers) ? allMembers : (allMembers.members || allMembers.list || [])
const branches = (await api('GET', '/branches').catch(() => []) || [])
const branchList = Array.isArray(branches) ? branches : (branches.branches || [])
const branchIdOf = (name) => {
  const b = branchList.find(x => x.name === name)
  return b ? b.id : 0
}
const findMember = (name, branch) => allMembers.find(m => m.name === name && String(m.branch || '') === branch)
async function ensureMember(name, given, branch, fatherId, gen) {
  const found = findMember(name, branch)
  if (found) return found
  const m = await api('POST', '/members', {
    surname: '李', given_name: given, name, gender: 1, generation: gen,
    father_id: fatherId || 0, branch_id: branchIdOf(branch), record_type: '内纪', clan_type: '本生'
  })
  return m
}
const dad1 = await ensureMember('李大', '大', '长房', 0, 20)
const dad2 = await ensureMember('李二', '二', '二房', 0, 20)
const lisi1 = await ensureMember('李四', '四', '长房', dad1.id, 21)
const lisi2 = await ensureMember('李四', '四', '二房', dad2.id, 21)
ok(lisi1.id > 0 && lisi2.id > 0 && lisi1.id !== lisi2.id, `准备同名同辈成员：李四（长房·李大之子）#${lisi1.id} / 李四（二房·李二之子）#${lisi2.id}`)

const stamp = Date.now()
const book = await api('POST', '/accounts/books', {
  title: '捐款人单框测试账簿', year: 2026, project: 'E2E', book_type: 'donation',
  description: 'e2e ' + stamp, status: 'open', is_public: true, initial_balance: 0
})
const stele = await api('POST', '/merit/steles', {
  name: '捐款人单框测试碑', book_id: book.id, title: '测试芳名录', threshold: 0,
  per_column: 12, numeral: 'arabic', style: 'plain', border: 'none', show_amount: true, footer: 'E2E'
})
ok(book.id > 0 && stele.id > 0, `准备账本 #${book.id} 与功德碑 #${stele.id}`)

const b = await chromium.launch({ executablePath: CHROME })
const ctx = await b.newContext({ viewport: { width: 1600, height: 1150 }, acceptDownloads: true })
await ctx.addInitScript(([t, u]) => {
  localStorage.setItem('token', t)
  localStorage.setItem('user', JSON.stringify(u))
  if (u && u.id) localStorage.setItem('zupu_sponsor_shown:u' + u.id, '1')
}, [login.token, login.user])
const page = await ctx.newPage()
const errors = []
page.on('pageerror', e => errors.push(e.message))
page.on('console', m => { if (m.type() === 'error' && !/favicon|Failed to load resource/.test(m.text())) errors.push(m.text()) })

const wait = async (fn, timeout = 15000) => {
  const t0 = Date.now()
  while (Date.now() - t0 < timeout) {
    if (await fn()) return true
    await sleep(120)
  }
  return false
}
const dialogOf = (title) => page.locator('.el-dialog').filter({ hasText: title }).last()
const formItem = (dlg, label) => dlg.locator('.el-form-item').filter({
  has: page.locator('.el-form-item__label', { hasText: label })
}).first()
const rowOf = (text) => page.locator('.el-table tbody tr').filter({ hasText: text }).first()
async function openCreate() {
  await page.getByRole('button', { name: /记一笔/ }).click()
  const dlg = dialogOf('记一笔')
  await dlg.waitFor({ state: 'visible' })
  return dlg
}
async function openEdit(summary) {
  const row = rowOf(summary)
  await row.waitFor({ state: 'visible' })
  await row.getByRole('button', { name: '编辑' }).click()
  const dlg = dialogOf('编辑账目')
  await dlg.waitFor({ state: 'visible' })
  return dlg
}
async function saveDialog(dlg, summary) {
  await dlg.getByRole('button', { name: '保存' }).click()
  await dlg.waitFor({ state: 'hidden' })
  const seen = await wait(async () => (await rowOf(summary).count()) > 0 && (await rowOf(summary).innerText()).includes(summary))
  ok(seen, `保存后列表出现摘要「${summary}」`)
}
const donorItem = (dlg) => formItem(dlg, '捐款人')
const donorInput = (dlg) => donorItem(dlg).locator('input.el-input__inner')
const donorHint = async (dlg) => (await donorItem(dlg).locator('.donor-hint').innerText()).replace(/\s+/g, ' ').trim()
const visibleOptions = () => page.locator('.el-autocomplete-suggestion li:visible').allInnerTexts()
async function typeDonor(dlg, text) {
  const inp = donorInput(dlg)
  await inp.click()
  await inp.fill('')
  await inp.fill(text)
  await inp.focus()
}
async function blurDonor(dlg) {
  await dlg.locator('.el-dialog__title').click()
  await sleep(250)
}
async function waitOptions(pred, timeout = 10000) {
  let opts = []
  const okw = await wait(async () => {
    opts = await visibleOptions()
    return pred(opts)
  }, timeout)
  return { ok: okw, opts }
}
async function clickOption(branch) {
  const opt = page.locator('.el-autocomplete-suggestion li:visible').filter({ hasText: '李四' }).filter({ hasText: branch }).first()
  await opt.waitFor({ state: 'visible', timeout: 10000 })
  await opt.click()
  await sleep(250)
}
async function listRows() {
  return page.locator('.el-table tbody tr').allInnerTexts()
}

// ============ 1) 一个框：输入非成员姓名，无候选（无数据）、失焦不清空、保存为 donor 文本 ============
await page.goto(BASE + '/accounts/' + book.id, { waitUntil: 'networkidle' })
await page.waitForSelector('.el-table')
{
  const dlg = await openCreate()
  ok(await dlg.locator('.el-radio-button').count() === 0, '捐款人只有一个输入框（已无「族内成员 / 自定义输入」单选切换）')
  ok(await donorItem(dlg).locator('input').count() === 1, '捐款人字段只有一个输入框')
  ok(await donorItem(dlg).locator('.donor-help').count() === 1, '捐款人字段带「?」说明')
  await donorItem(dlg).locator('.donor-help').hover()
  await sleep(400)
  const tips = (await page.locator('.el-popper:visible').allInnerTexts()).join(' ')
  ok(tips.includes('同名同姓') && tips.includes('括号备注') && tips.includes('摘要'), '「?」说明写明：同名同姓自行加括号备注或写在摘要里')
  await formItem(dlg, '金额').locator('input').fill('123')
  await formItem(dlg, '摘要').locator('textarea').fill('外姓捐款测试')
  await typeDonor(dlg, '张三（外姓）')
  await wait(async () => (await visibleOptions()).length === 0, 5000)
  await sleep(700)
  ok((await visibleOptions()).length === 0, '输入「张三（外姓）」无成员候选')
  ok((await donorHint(dlg)).includes('无数据'), `没有匹配时提示「无数据」（${await donorHint(dlg)}）`)
  await blurDonor(dlg)
  ok((await donorInput(dlg).inputValue()) === '张三（外姓）', '失去焦点后输入框不清空，文字仍在')
  await page.screenshot({ path: path.join(SHOTS, 'account-donor-01-custom-entry.png'), fullPage: true })
  await saveDialog(dlg, '外姓捐款测试')
  const rows = await listRows()
  const row = rows.find(t => t.includes('外姓捐款测试')) || ''
  ok(row.includes('张三（外姓）') && row.includes('自定义'), '非成员捐款人列表显示文本「张三（外姓）」+ 自定义标记')
}

// ============ 2) 输入「李」出带标签候选；输入「李四」出同名候选（父名/房支区分），点选保存 member_id ============
{
  const dlg = await openCreate()
  await formItem(dlg, '金额').locator('input').fill('456')
  await formItem(dlg, '摘要').locator('textarea').fill('成员捐款测试')
  await typeDonor(dlg, '李')
  const r1 = await waitOptions(opts => opts.length > 0)
  ok(r1.ok && r1.opts.some(t => /（[^）]*(房|之子|之女|世)/.test(t)), `输入「李」出现带标签成员候选（${r1.opts.length} 条，如：${r1.opts.slice(0, 2).join(' | ')}）`)
  await typeDonor(dlg, '李四')
  const r2 = await waitOptions(opts => opts.filter(t => t.includes('李四')).length >= 2)
  const long = r2.opts.find(t => t.includes('长房'))
  const er = r2.opts.find(t => t.includes('二房'))
  ok(r2.ok && !!long && !!er, `同名候选按房支区分：长房/二房都在（${r2.opts.join(' | ')}）`)
  ok(!!long && long.includes('李大之子') && !!er && er.includes('李二之子'), '同名候选带父名（李大之子 / 李二之子）')
  await page.screenshot({ path: path.join(SHOTS, 'account-donor-02-member-dropdown.png'), fullPage: true })
  await clickOption('长房')
  ok((await donorInput(dlg).inputValue()).includes('长房') && (await donorInput(dlg).inputValue()).includes('李大之子'), '点选候选项：输入框显示带标签姓名')
  ok((await donorHint(dlg)).includes('已关联族内成员'), '点选后提示「已关联族内成员」')
  ok(await dlg.locator('.el-form-item').filter({ has: page.locator('.el-form-item__label', { hasText: '公示姓名' }) }).count() === 1, '选成员后出现「公示姓名」实名/匿名开关')
  await saveDialog(dlg, '成员捐款测试')
  const rows = await listRows()
  const row = rows.find(t => t.includes('成员捐款测试')) || ''
  ok(row.includes('李四') && !row.includes('自定义'), '成员捐款人列表显示成员名「李四」且无自定义标记')
}

// API 核对两条数据
let entries = await api('GET', '/accounts/books/' + book.id + '/entries')
const eCustom = entries.find(e => e.summary === '外姓捐款测试')
const eMember = entries.find(e => e.summary === '成员捐款测试')
ok(!!eCustom && eCustom.member_id === 0 && eCustom.donor === '张三（外姓）', '接口：非成员捐款人 member_id=0、donor=张三（外姓）')
ok(!!eMember && eMember.member_id === lisi1.id && eMember.donor === '李四' && eMember.member_name === '李四', `接口：成员捐款人 member_id=${eMember && eMember.member_id}、donor 姓名快照=李四`)

// ============ 3) 编辑回显：非成员 ============
{
  const dlg = await openEdit('外姓捐款测试')
  ok(await dlg.locator('.el-radio-button').count() === 0, '编辑弹窗：仍然只有一个框（无单选切换）')
  ok((await donorInput(dlg).inputValue()) === '张三（外姓）', '编辑非成员记录：输入框回显「张三（外姓）」')
  ok((await donorHint(dlg)).length > 0, '编辑非成员记录：下方有提示')
  await page.screenshot({ path: path.join(SHOTS, 'account-donor-03-edit-custom.png'), fullPage: true })
  await dlg.getByRole('button', { name: '取消' }).click()
  await dlg.waitFor({ state: 'hidden' })
}

// ============ 4) 编辑回显：成员（带标签）+ 非成员→成员 ============
{
  const dlg = await openEdit('成员捐款测试')
  await wait(async () => (await donorInput(dlg).inputValue()).includes('李大之子'), 5000)
  const txt = await donorInput(dlg).inputValue()
  ok(txt.includes('李四') && txt.includes('长房') && txt.includes('李大之子'), `编辑成员记录：输入框回显带标签「${txt}」`)
  ok((await donorHint(dlg)).includes('已关联族内成员'), '编辑成员记录：提示仍为「已关联族内成员」')
  await page.screenshot({ path: path.join(SHOTS, 'account-donor-04-edit-member.png'), fullPage: true })
  await dlg.getByRole('button', { name: '取消' }).click()
  await dlg.waitFor({ state: 'hidden' })
}
{
  // 非成员 → 成员（选二房李四）
  const dlg = await openEdit('外姓捐款测试')
  await typeDonor(dlg, '李四')
  await waitOptions(opts => opts.filter(t => t.includes('李四')).length >= 2)
  await clickOption('二房')
  await saveDialog(dlg, '外姓捐款测试')
  entries = await api('GET', '/accounts/books/' + book.id + '/entries')
  const e = entries.find(x => x.summary === '外姓捐款测试')
  ok(!!e && e.member_id === lisi2.id && e.donor === '李四', `非成员→成员 点选保存成功（member_id=${e && e.member_id}, donor=${e && e.donor}）`)
  const rows = await listRows()
  const row = rows.find(t => t.includes('外姓捐款测试')) || ''
  ok(row.includes('李四') && !row.includes('张三（外姓）') && !row.includes('自定义'), '切换成员后列表显示成员名（不再显示原文本）')
}

// ============ 5) 成员 → 直接输入文本（点选后手动改字 = 不再关联成员） ============
{
  const dlg = await openEdit('外姓捐款测试')
  await wait(async () => (await donorInput(dlg).inputValue()).includes('李四'), 5000)
  await donorInput(dlg).fill('王五（宗亲会）')
  await blurDonor(dlg)
  ok((await donorInput(dlg).inputValue()) === '王五（宗亲会）', '成员记录手动改成文字后，失焦仍保留「王五（宗亲会）」')
  ok(await dlg.locator('.el-form-item').filter({ has: page.locator('.el-form-item__label', { hasText: '公示姓名' }) }).count() === 0, '改成文字（不再关联成员）后不显示实名/匿名开关')
  await saveDialog(dlg, '外姓捐款测试')
  entries = await api('GET', '/accounts/books/' + book.id + '/entries')
  const e = entries.find(x => x.summary === '外姓捐款测试')
  ok(!!e && e.member_id === 0 && e.donor === '王五（宗亲会）', '成员→文字 切换成功（member_id=0，donor=王五（宗亲会））')
  const rows = await listRows()
  const row = rows.find(t => t.includes('外姓捐款测试')) || ''
  ok(row.includes('王五（宗亲会）') && row.includes('自定义'), '切换文字后列表显示新文本 + 自定义标记')
  const dlg2 = await openEdit('外姓捐款测试')
  ok((await donorInput(dlg2).inputValue()) === '王五（宗亲会）', '再次编辑回显文字')
  await dlg2.getByRole('button', { name: '取消' }).click()
  await dlg2.waitFor({ state: 'hidden' })
}

// ============ 6) 清空 ============
{
  const dlg = await openEdit('外姓捐款测试')
  await donorInput(dlg).fill('')
  await saveDialog(dlg, '外姓捐款测试')
  entries = await api('GET', '/accounts/books/' + book.id + '/entries')
  const e = entries.find(x => x.summary === '外姓捐款测试')
  ok(!!e && e.member_id === 0 && e.donor === '', '清空捐款人：member_id=0、donor 为空')
  const rows = await listRows()
  const row = rows.find(t => t.includes('外姓捐款测试')) || ''
  ok(row.includes('—') && !row.includes('自定义'), '清空后列表显示「—」')
}

// ============ 7) 重新填回非成员文本（供功德碑/导出验证） ============
{
  const dlg = await openEdit('外姓捐款测试')
  await donorInput(dlg).fill('张三（外姓）')
  await blurDonor(dlg)
  await saveDialog(dlg, '外姓捐款测试')
  const rows = await listRows()
  const row = rows.find(t => t.includes('外姓捐款测试')) || ''
  ok(row.includes('张三（外姓）') && row.includes('自定义'), '重新填回非成员文本并显示')
}

// ============ 8) 同名同姓的非成员：输入文字直接保存为 donor（不强制并入成员） ============
{
  const dlg = await openCreate()
  await formItem(dlg, '金额').locator('input').fill('5')
  await formItem(dlg, '摘要').locator('textarea').fill('同名非成员测试')
  await typeDonor(dlg, '李四（外姓）')
  await sleep(900)
  ok((await donorHint(dlg)).includes('无数据'), '输入「李四（外姓）」匹配不到成员 → 提示无数据（不会自动并入同名成员）')
  await blurDonor(dlg)
  ok((await donorInput(dlg).inputValue()) === '李四（外姓）', '同名非成员文字失焦不清空')
  await saveDialog(dlg, '同名非成员测试')
  entries = await api('GET', '/accounts/books/' + book.id + '/entries')
  const e = entries.find(x => x.summary === '同名非成员测试')
  ok(!!e && e.member_id === 0 && e.donor === '李四（外姓）', '同名同姓按用户输入文本保存（member_id=0，不强制合并到成员）')
  // 清理这笔临时账（不影响功德碑合计）
  if (e) await api('DELETE', '/accounts/entries/' + e.id)
}

// ============ 9) 待审列表（AccountsView）也显示自定义捐款人 ============
{
  // 需要一名在「理账名单」里的理事：用测试库账号 李少渊（房支理事），密码在部署时设为 admin123
  let submitterToken = ''
  try {
    const r = await (await fetch(BASE + '/api/auth/login', {
      method: 'POST', headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ username: '李少渊', password: 'admin123' })
    })).json()
    submitterToken = r.token || ''
  } catch (e) { submitterToken = '' }
  if (submitterToken) {
    const users = await api('GET', '/accounts/config')
    const subId = Number((users.submitter_users || []).find(u => u.username === '李少渊')?.id || 0)
    if (subId) {
      await api('PUT', '/accounts/submitters', { ids: [subId] })
      const res = await api('POST', '/accounts/books/' + book.id + '/entries', {
        kind: 'in', amount: 77, summary: '待审自定义捐款', member_id: 0, donor: '赵六（待审）', donor_public: true
      }, submitterToken)
      const pid = res.entry && res.entry.id
      ok(!!pid, `理账理事提交待审账目 #${pid}`)
      await page.goto(BASE + '/accounts', { waitUntil: 'networkidle' })
      const seen = await wait(async () => (await page.locator('.el-table tbody tr').filter({ hasText: '待审自定义捐款' }).count()) > 0)
      const txt = seen ? await page.locator('.el-table tbody tr').filter({ hasText: '待审自定义捐款' }).first().innerText() : ''
      ok(seen && txt.includes('赵六（待审）') && txt.includes('自定义'), '待审核列表显示自定义捐款人「赵六（待审）」')
      await page.screenshot({ path: path.join(SHOTS, 'account-donor-05-pending-list.png'), fullPage: true })
      if (pid) await api('POST', '/accounts/entries/' + pid + '/review', { action: 'reject', reason: 'e2e 清理' })
    } else {
      ok(false, '未找到测试理事账号（跳过待审列表校验）')
    }
  } else {
    console.log('ℹ️ 测试库无 李少渊/admin123 账号，跳过待审列表校验（不影响核心断言）')
  }
}

// ============ 10) 功德碑统计 + SVG 导出包含非成员捐款人 ============
await page.goto(BASE + '/merit', { waitUntil: 'networkidle' })
{
  const loaded = await wait(async () => (await page.locator('.stele .donor').count()) > 0)
  const names = loaded ? await page.locator('.stele .donor .dn').allInnerTexts() : []
  const txt = names.join('|')
  ok(loaded && txt.includes('张三（外姓）'), `功德碑实名榜包含非成员捐款人（${txt}）`)
  ok(txt.includes('李四'), '功德碑实名榜包含成员捐款人「李四」')
  const stat = await page.locator('.toolbar .stat').innerText()
  ok(stat.includes('共') && stat.includes('579'), `功德碑统计已合并非成员+成员（${stat.replace(/\s+/g, ' ')}）`)
  const anonTxt = await page.locator('.stele .anon-line').count()
  ok(anonTxt === 0, '无匿名账目时功德碑不显示匿名行')
  await page.screenshot({ path: path.join(SHOTS, 'account-donor-06-merit.png'), fullPage: true })
  // 导出 SVG（矢量图）并检查非成员捐款人文本
  await page.getByRole('button', { name: /导出/ }).click()
  const item = page.locator('.el-dropdown-menu__item').filter({ hasText: 'SVG（矢量图）' }).first()
  await item.waitFor({ state: 'visible' })
  const [dl] = await Promise.all([page.waitForEvent('download'), item.click()])
  const svgPath = path.join(OUT, 'merit.svg')
  await dl.saveAs(svgPath)
  const svg = fs.readFileSync(svgPath, 'utf8')
  ok(svg.includes('张三（外姓）'), 'SVG 导出包含非成员捐款人「张三（外姓）」')
  ok(svg.includes('李四'), 'SVG 导出包含成员捐款人「李四」')
}

ok(errors.length === 0, `页面无 JS 报错（${errors.slice(0, 3).join(' | ')}）`)

await b.close()
console.log('\n==== ' + (fail.length ? '失败 ' + fail.length + ' 项' : '全部通过') + ' ====')
if (fail.length) { console.log(fail.join('\n')); process.exit(1) }
