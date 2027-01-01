#!/usr/bin/env node
// 垂珠体谱书「谱例用字」e2e（2026-12-31，测试版 1.4.8.1231.15）：
//   ① 已故者姓名格「公諱某某」（男）/「諱某某」（女）；在世者只书名，绝不加；
//   ② 名—字—號—行：行传正文「字X　號Y　行Z」；排行阿拉伯/中文/长子 归一成「行 + 中文数」；
//   ③ 继配第 2/3 位 → 再繼配/三繼配（名分 type 仍 继配）；五世一图配偶文案同步；
//   ④ 女儿 適/再適/三適；未嫁而卒（女+已故+无配偶+无子女）行传注「未字」；
//   ⑤ 谱书设置「已故書公諱」开关：默认开、关掉恢复旧样、刷新保持；在世者始终不加；
//   ⑥ 凡例（有可编辑文本时）自动附「用字說明」；成员详情/编辑弹窗字段顺序 名—字—号—行。
// 用法（隔离测试库/测试实例，别指生产库）：
//   BASE=http://127.0.0.1:18831 USER_NAME=admin PASS=xxxx node tools/e2e-chuizhu-shuli-yongzi.mjs
// 依赖：playwright、Chromium（CHROME 可覆盖）。
import { chromium } from '/vol1/@appshare/dsh/tools/node_modules/playwright/index.mjs'
import fs from 'node:fs'
import path from 'node:path'

const CHROME = process.env.CHROME || '/vol1/@appshare/dsh/dsh_home/.cache/ms-playwright/chromium_headless_shell-1255/chrome-headless-shell-linux64/chrome-headless-shell'
const BASE = process.env.BASE || 'http://127.0.0.1:18831'
const USER = process.env.USER_NAME || 'admin'
const PASS = process.env.PASS || ''
const SHOTS = process.env.SHOT_DIR || '/vol1/1000/开发/zupu/docs/screenshots'
if (!PASS) { console.error('缺少 PASS 环境变量'); process.exit(1) }
fs.mkdirSync(SHOTS, { recursive: true })

const fail = []
const ok = (cond, msg) => { console.log((cond ? '✅ ' : '❌ ') + msg); if (!cond) fail.push(msg) }
const sleep = (ms) => new Promise((r) => setTimeout(r, ms))
const norm = (s) => String(s == null ? '' : s).replace(/\s+/g, '')

const login = await (await fetch(BASE + '/api/auth/login', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ username: USER, password: PASS }) })).json()
if (!login.token) { console.error('登录失败', login); process.exit(1) }
const H = { Authorization: 'Bearer ' + login.token, 'Content-Type': 'application/json' }
async function api(method, p, body) {
  const r = await fetch(BASE + '/api' + p, { method, headers: H, body: body !== undefined ? JSON.stringify(body) : undefined })
  const d = await r.json().catch(() => ({}))
  if (!r.ok) throw new Error(`${method} ${p} → ${r.status()} ${JSON.stringify(d).slice(0, 200)}`)
  return d
}
const addMember = async (fields) => {
  const payload = { surname: '李', record_type: '内纪', clan_type: '本生', gender: 1, generation: 1, ...fields }
  payload.name = (payload.surname || '') + (payload.given_name || '')
  return api('POST', '/members', payload)
}
const addSpouse = (memberId, fields) => api('POST', '/spouses', { member_id: memberId, type: '正配', ...fields })

async function cleanup() {
  const list = await api('GET', '/members/with-spouses')
  const ids = (list || []).filter((m) => String(m.given_name || '').startsWith('谱例')).map((m) => m.id).sort((a, b) => b - a)
  for (const id of ids) { try { await api('DELETE', '/members/' + id) } catch (e) {} }
  return ids.length
}

const fs0 = await api('GET', '/settings/family-surname')
const orig = { book_huigong: fs0.book_huigong !== false }
let createdFanli = null

console.log('清理旧测试成员', await cleanup(), '个')

// ---------- 0) 凡例：没有就临时造一条（有就沿用，测完不删原有用例） ----------
let articles = await api('GET', '/articles')
if (!Array.isArray(articles)) articles = []
if (!articles.some((a) => a.category === '凡例')) {
  createdFanli = await api('POST', '/articles', { category: '凡例', title: '凡例', author: '', year: '', content: '本谱凡例。' })
}

// ---------- 1) 造数据 ----------
const F = await addMember({ given_name: '谱例父', zi: '子明', hao: '明斋', rank: '3', death_gregorian: '1950' })
const L = await addMember({ given_name: '谱例生', zi: '子清', hao: '清斋', rank: '行二' })
const D = await addMember({ given_name: '谱例女', gender: 2, death_era: '已故' })
const M = await addMember({ given_name: '谱例嫁', gender: 2, death_gregorian: '1960' })
const spF = []
spF.push(await addSpouse(F.id, { surname: '王', given_name: '正', sort_order: 1 }))
spF.push(await addSpouse(F.id, { surname: '李', given_name: '继甲', type: '继配', sort_order: 2 }))
spF.push(await addSpouse(F.id, { surname: '张', given_name: '继乙', type: '继配', sort_order: 3 }))
spF.push(await addSpouse(F.id, { surname: '赵', given_name: '继丙', type: '继配', sort_order: 4 }))
spF.push(await addSpouse(F.id, { surname: '周', given_name: '侧', type: '侧室', sort_order: 5 }))
const spM = []
spM.push(await addSpouse(M.id, { surname: '钱', given_name: '初', sort_order: 1, son_in_law_type: '女婿' }))
spM.push(await addSpouse(M.id, { surname: '孙', given_name: '继', sort_order: 2, son_in_law_type: '女婿' }))
spM.push(await addSpouse(M.id, { surname: '吴', given_name: '三', sort_order: 3, son_in_law_type: '女婿' }))
console.log('造数据：', { F: F.id, L: L.id, D: D.id, M: M.id, spF: spF.map(s => s.id), spM: spM.map(s => s.id) })

// ---------- 2) 接口口径 ----------
const ch = await api('GET', '/members/chuizhu')
const allMembers = []
for (const pg of (ch.pages || [])) for (const gen of (pg.generations || [])) for (const m of (gen.members || [])) allMembers.push(m)
const byId = new Map(allMembers.map((m) => [m.id, m]))
const mF = byId.get(F.id), mL = byId.get(L.id), mD = byId.get(D.id), mM = byId.get(M.id)
ok(mF && mF.deceased === true, '接口：谱例父（death_gregorian 有值）deceased=true')
ok(mL && mL.deceased === false, '接口：谱例生（无卒年）deceased=false')
ok(mD && mD.deceased === true, '接口：谱例女（death_era=已故）deceased=true')
ok(mD && mD.never_married === true, '接口：谱例女（女+已故+无配偶+无子女）never_married=true')
ok(mM && mM.never_married === false && mM.deceased === true, '接口：有配偶的女儿不判未字、仍判已故')
ok(mF && mF.spouses.map((s) => s.rel).join('/') === '配/繼配/再繼配/三繼配/側室', '接口：继配第2/3位 → 再繼配/三繼配（实际 ' + (mF && mF.spouses.map((s) => s.rel).join('/')) + '）')
ok(mM && mM.spouses.map((s) => s.rel).join('/') === '適/再適/三適', '接口：女儿三嫁 → 適/再適/三適（实际 ' + (mM && mM.spouses.map((s) => s.rel).join('/')) + '）')
ok(mF && mF.spouses.every((s) => s.type === '正配' || s.type === '继配' || s.type === '侧室'), '接口：名分 type 仍是 正配/继配/侧室（只改显示词）')
ok(mF && mF.spouse.includes('再繼配') && mF.spouse.includes('三繼配'), '接口：五世一图配偶文案同步 再繼配/三繼配（' + (mF && mF.spouse) + '）')

// ---------- 3) 真浏览器 ----------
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

async function openBook() {
  await page.goto(BASE + '/suzhu?debugAllSheets=1', { waitUntil: 'domcontentloaded' })
  await page.waitForSelector('.sheet[data-page]', { timeout: 90000 })
  await page.waitForFunction((id) => !!document.querySelector(`.p-col[data-cid="m${id}"] .p-name`), F.id, { timeout: 90000 })
  await page.waitForTimeout(2500)
}
async function colInfo(cid) {
  return page.evaluate((cid) => {
    const cells = [...document.querySelectorAll(`.p-col[data-cid="${cid}"]`)]
    const el = document.querySelector(`.p-col[data-cid="${cid}"] .p-name`)
    return {
      name: cells[0] ? cells[0].querySelector('.p-name')?.innerText.trim() || '' : '',
      text: cells.map((c) => c.querySelector('.p-text')?.innerText || '').join(''),
      fs: el ? getComputedStyle(el).fontSize : '',
      clipped: el ? (el.scrollWidth > el.clientWidth + 1 || el.scrollHeight > el.clientHeight + 1) : false,
    }
  }, cid)
}
async function relAt(cid) {
  return page.evaluate((cid) => {
    const c = document.querySelector(`.p-col[data-cid="${cid}"]`)
    return c ? (c.querySelector('.p-rel')?.innerText || '').replace(/\s+/g, '') : '__missing__'
  }, cid)
}
async function relsAt(parentId, count) {
  const out = []
  for (let i = 0; i < count; i++) out.push(await relAt(`s${parentId}_${i}`))
  return out
}
async function openCustom() {
  await page.locator('.toolbar button', { hasText: '谱书设置' }).click()
  const dlg = page.locator('.el-dialog:visible').filter({ has: page.locator('.cz-units-btn') })
  await dlg.waitFor({ state: 'visible' })
  await sleep(250)
  return dlg
}

try {
  await api('PUT', '/settings/family-surname', { book_huigong: true })
  await openBook()

  // ① 姓名格：已故 公諱/諱，在世只写名；字号不裁字
  const cF = await colInfo('m' + F.id)
  const cL = await colInfo('m' + L.id)
  const cD = await colInfo('m' + D.id)
  const cM = await colInfo('m' + M.id)
  ok(cF.name === '公諱谱例父', `行传姓名格：谱例父（已故男）= 公諱谱例父（实际「${cF.name}」）`)
  ok(cL.name === '谱例生' && !/公諱|諱/.test(cL.name), `行传姓名格：谱例生（在世男）= 谱例生，绝不加諱/公（实际「${cL.name}」）`)
  ok(cD.name === '諱谱例女', `行传姓名格：谱例女（已故女）= 諱谱例女（实际「${cD.name}」）`)
  ok(cM.name === '諱谱例嫁', `行传姓名格：谱例嫁（已故女）= 諱谱例嫁（实际「${cM.name}」）`)
  ok(!cF.clipped && cF.fs !== '26px', `姓名格 5 字（公諱+3 字名）已缩字号防裁字（fs=${cF.fs}, clipped=${cF.clipped}）`)
  ok(!cD.clipped && cD.fs === '26px', `姓名格 4 字（諱+3 字名）与 3 字同档 26px、不裁字（fs=${cD.fs}, clipped=${cD.clipped}）`)

  // ② 名—字—號—行：正文顺序 + 归一
  const tF = norm(cF.text)
  ok(tF.includes('字子明') && tF.includes('號明斋') && tF.includes('行三'), `行传正文：字子明 → 號明斋 → 行三（实际 ${tF.slice(0, 40)}）`)
  ok(tF.indexOf('字子明') < tF.indexOf('號明斋') && tF.indexOf('號明斋') < tF.indexOf('行三'), '行传正文顺序：名（姓名格）→ 字 → 號 → 行')
  ok(tF.includes('公諱') === false, '行传正文不重复写「公諱」（只在姓名格）')
  const tL = norm(cL.text)
  ok(tL.includes('字子清') && tL.includes('號清斋') && tL.includes('行二'), '在世者正文同样 字→號→行（行二原值已带行字不重复）')
  ok(norm(cD.text).includes('未字'), `未嫁而卒：谱例女行传正文含「未字」（${norm(cD.text).slice(0, 50)}）`)
  ok(!norm(cM.text).includes('未字'), '有配偶的女儿不注「未字」')

  // ③ 再繼配/三繼配、適/再適/三適（行传关系格）
  const rF = await relsAt(F.id, spF.length)
  const rM = await relsAt(M.id, spM.length)
  ok(rF.join('/') === '配/繼配/再繼配/三繼配/側室', `行传配偶关系字：配/繼配/再繼配/三繼配/側室（实际 ${rF.join('/')}）`)
  ok(rM.join('/') === '適/再適/三適', `行传女儿配偶关系字：適/再適/三適（实际 ${rM.join('/')}）`)
  ok(!rF.some((x) => /正配|继配|側室.*正配/.test(x)) && !rM.some((x) => /正配|继配|侧室/.test(x)), '行传不显示 正配/继配/侧室 名分字样')

  // ④ 凡例自动「用字說明」
  const phText = await page.evaluate(() => [...document.querySelectorAll('.sheet[data-page] .ph-col')].map((e) => e.textContent || '').join(''))
  const phN = norm(phText)
  ok(phN.includes('用字說明') && phN.includes('生曰名'), '谱书凡例含自动「用字說明」（生曰名、歿曰諱…）')
  ok(phN.includes('再繼配') && phN.includes('三繼配') && phN.includes('未字'), '用字說明列 再繼配/三繼配/未字')
  ok(phN.includes('本譜正配即元配') && phN.includes('不另立'), '用字说明注明本谱正配即元配、不另立元配/原配')

  // ⑤ 谱书设置开关
  const dlg = await openCustom()
  ok(await dlg.locator('.cz-switch-huigong').count() === 1, '谱书设置弹窗有「已故書公諱」开关')
  ok(await dlg.locator('.cz-switch-huigong.is-checked').count() === 1, '开关默认开（已故者写公諱）')
  await dlg.locator('.cz-switch-huigong').click()
  await sleep(200)
  await dlg.getByRole('button', { name: '完成' }).click()
  await dlg.waitFor({ state: 'hidden' })
  await sleep(400)
  ok((await api('GET', '/settings/family-surname')).book_huigong === false, '关掉开关后落库（book_huigong=false）')
  await openBook()
  const cFOff = await colInfo('m' + F.id)
  const cLOff = await colInfo('m' + L.id)
  ok(cFOff.name === '谱例父', `关掉开关：谱例父恢复旧样（实际「${cFOff.name}」）`)
  ok(cLOff.name === '谱例生', '关掉开关：在世者仍只写名')
  const dlg2 = await openCustom()
  ok(await dlg2.locator('.cz-switch-huigong.is-checked').count() === 0, '刷新后开关回显：关')
  await dlg2.locator('.cz-switch-huigong').click()
  await sleep(200)
  await dlg2.getByRole('button', { name: '完成' }).click()
  await dlg2.waitFor({ state: 'hidden' })
  await sleep(400)
  ok((await api('GET', '/settings/family-surname')).book_huigong === true, '再打开开关落库（book_huigong=true）')

  // ⑥ 成员详情 / 编辑弹窗字段顺序：名（姓名）→ 字 → 号 → 排行
  await page.goto(BASE + '/member/' + F.id, { waitUntil: 'domcontentloaded' })
  await page.waitForSelector('.info-grid', { timeout: 30000 })
  await sleep(600)
  const labels = await page.locator('.info-grid .info-item .label').allInnerTexts()
  const iZi = labels.indexOf('字'), iHao = labels.indexOf('号'), iRank = labels.indexOf('排行'), iGen = labels.indexOf('世代')
  ok(iZi >= 0 && iHao > iZi && iRank > iHao && iGen > iRank, `成员详情字段顺序：字 → 号 → 排行 → 世代（${labels.slice(0, 6).join(' / ')}）`)
  await page.locator('.card-header').getByRole('button', { name: '编辑', exact: true }).click()
  await page.waitForSelector('.el-dialog:visible .el-form', { timeout: 30000 })
  const formLabels = await page.locator('.el-dialog:visible .el-form-item__label').allInnerTexts()
  const clean = formLabels.map((s) => s.replace(/\s+/g, ''))
  const nIdx = clean.indexOf('名'), zIdx = clean.indexOf('字'), hIdx = clean.indexOf('号'), rIdx = clean.indexOf('排行')
  ok(nIdx >= 0 && zIdx > nIdx && hIdx > zIdx && rIdx > hIdx, `成员编辑弹窗字段顺序：名 → 字 → 号 → 排行（${clean.slice(0, 6).join(' / ')}）`)

  ok(page._errors.length === 0, '浏览器无 JS 报错' + (page._errors.length ? '：' + page._errors.slice(0, 3).join(' | ') : ''))
  await page.screenshot({ path: path.join(SHOTS, 'chuizhu-shuli-yongzi-01.png') })
} finally {
  try { await api('PUT', '/settings/family-surname', { book_huigong: orig.book_huigong }) } catch (e) { console.log('恢复开关失败', e.message) }
  if (createdFanli && createdFanli.id) { try { await api('DELETE', '/articles/' + createdFanli.id) } catch (e) {} }
  try { await cleanup() } catch (e) {}
  await b.close()
}

if (fail.length) { console.error(`\n❌ ${fail.length} 项失败：\n` + fail.join('\n')); process.exit(1) }
console.log('\n✅ 全部通过')
