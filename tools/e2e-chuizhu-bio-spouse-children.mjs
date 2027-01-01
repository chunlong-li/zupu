#!/usr/bin/env node
// 垂珠体「行传」：正配/继配/侧室的子女按生母分组（2026-12-31 属主定）。
//
// 覆盖：
//   1) 造数据（已存在则复用）：父「测父」+ 正配（2 子）+ 继配（1 子）+ 侧室（1 女），
//      子女带 mother_spouse_id；父「无母父」+ 正配/继配 + 2 个无母信息儿子；
//      「测父」名下再挂 养子/嗣子/嗣孙/兼祧（显示不丢）；
//      「行传」末列新增「名下承嗣」列（兼祧子/嗣子/养子/嗣孙），只列有的、在生子列之后；
//      兼祧 2 房两边嗣父各列一次；本人出继仍在正文，末列不重复；无关系成员列数不变；
//   2) 行传：每位配偶资料后只跟她的子女（配→2子、繼配→1子、側室→1女），顺序正配→继配→侧室；
//   3) 无母信息：mother_default 开 → 归正配；关 → 留父亲直连（全部配偶之后，与改前同位置）；
//      用「谱书设置」弹窗实时切换（不刷新页面）验证行传立刻重排；
//   4) 五世图（同一份 chuizhu 接口）仍列 嗣子/嗣孙/生子 列；行传里 出继/入继/收养 文案不丢；
//   5) 单配偶老库行传仍是旧格式「生子N　诸子名」（不列女、列在配偶之后）；
//   6) 网页与打印/PDF 一致（PDF 文本含分组文案、页数与渲染页数）；
//   7) 截图存 docs/screenshots/。
//
// 用法（先用测试库副本起一套实例，别指生产库）：
//   BASE=http://127.0.0.1:18802 USER_NAME=bioadmin PASS=xxxx node tools/e2e-chuizhu-bio-spouse-children.mjs
// 依赖：playwright、Chromium（CHROME 可覆盖）、ghostscript（gs）。
import { chromium } from '/vol1/@appshare/dsh/tools/node_modules/playwright/index.mjs'
import fs from 'node:fs'
import path from 'node:path'
import { execFileSync } from 'node:child_process'

const CHROME = process.env.CHROME || '/vol1/@appshare/dsh/dsh_home/.cache/ms-playwright/chromium_headless_shell-1255/chrome-headless-shell-linux64/chrome-headless-shell'
const BASE = process.env.BASE || 'http://127.0.0.1:18802'
const USER = process.env.USER_NAME || 'bioadmin'
const PASS = process.env.PASS || ''
const SHOTS = process.env.SHOT_DIR || '/vol1/1000/开发/zupu/docs/screenshots'
const OUT = process.env.OUT_DIR || '/vol1/@appshare/dsh/buildtmp/chuizhu-bio'
if (!PASS) { console.error('缺少 PASS 环境变量'); process.exit(1) }
fs.mkdirSync(SHOTS, { recursive: true })
fs.mkdirSync(OUT, { recursive: true })

const fail = []
const ok = (cond, msg) => { console.log((cond ? '✅ ' : '❌ ') + msg); if (!cond) fail.push(msg) }
const sleep = (ms) => new Promise((r) => setTimeout(r, ms))
const norm = (s) => String(s == null ? '' : s).replace(/\s+/g, '')
const pdfPages = (file) => {
  const out = execFileSync('gs', ['-q', '-dNODISPLAY', '-dNOSAFER', '-c', `(${file}) (r) file runpdfbegin pdfpagecount = quit`], { encoding: 'utf8' })
  return parseInt(out.trim(), 10)
}
const decodeXml = (s) => s.replace(/&#x([0-9a-fA-F]+);/g, (_, h) => String.fromCodePoint(parseInt(h, 16)))
  .replace(/&amp;/g, '&').replace(/&lt;/g, '<').replace(/&gt;/g, '>').replace(/&quot;/g, '"').replace(/&apos;/g, "'")
const pdfPageRawText = (file, p) => execFileSync('gs', ['-q', '-dNOPAUSE', '-dBATCH', `-dFirstPage=${p}`, `-dLastPage=${p}`, '-sDEVICE=txtwrite', '-sOutputFile=-', file], { encoding: 'utf8', maxBuffer: 256 * 1024 * 1024 })
// 竖排行传在普通 txtwrite 里被拆成单字横排；这里按字符 bbox 的 x 归一列、列内按 y 排序，
// 还原出「一列一列」的竖排文字（PDF 内容级核对用）。
function pdfPageColumns(file, p) {
  const xml = execFileSync('gs', ['-q', '-dNOPAUSE', '-dBATCH', `-dFirstPage=${p}`, `-dLastPage=${p}`, '-sDEVICE=txtwrite', '-dTextFormat=1', '-sOutputFile=-', file], { encoding: 'utf8', maxBuffer: 256 * 1024 * 1024 })
  const cols = new Map()
  const re = /<char bbox="([^"]+)"[^>]*c="([^"]*)"/g
  let m
  while ((m = re.exec(xml))) {
    const [x1, y1, x2] = m[1].trim().split(/\s+/).map(Number)
    const k = Math.round((x1 + x2) / 2)
    if (!cols.has(k)) cols.set(k, [])
    cols.get(k).push({ y: y1, c: decodeXml(m[2]) })
  }
  return [...cols.entries()].sort((a, b) => b[0] - a[0]).map(([x, arr]) => ({
    x, text: arr.sort((a, b) => a.y - b.y).map((it) => it.c).join(''),
  }))
}

const login = await (await fetch(BASE + '/api/auth/login', {
  method: 'POST', headers: { 'Content-Type': 'application/json' },
  body: JSON.stringify({ username: USER, password: PASS })
})).json()
if (!login.token) { console.error('登录失败', login); process.exit(1) }
const H = { Authorization: 'Bearer ' + login.token, 'Content-Type': 'application/json' }
async function api(method, p, body) {
  const r = await fetch(BASE + '/api' + p, { method, headers: H, body: body !== undefined ? JSON.stringify(body) : undefined })
  const d = await r.json().catch(() => ({}))
  if (!r.ok) throw new Error(`${method} ${p} → ${r.status()} ${JSON.stringify(d).slice(0, 200)}`)
  return d
}

// ---------- 0) 原始设置（结束后恢复） ----------
const fs0 = await api('GET', '/settings/family-surname')
const SURNAME = String(fs0.family_surname || '').trim() || '李'
const orig = { mother_default: !!fs0.mother_default, spouse_show_name: !!fs0.spouse_show_name }
console.log('原始设置：mother_default=' + orig.mother_default + ' spouse_show_name=' + orig.spouse_show_name + ' 姓=' + SURNAME)

// ---------- 1) 造数据（按姓名幂等：不存在才建） ----------
let all = await api('GET', '/members')
const refresh = async () => { all = await api('GET', '/members') }
const allOfGiven = (g) => all.filter((m) => m && m.given_name === g)
async function ensureRoot(given) {
  let m = all.find((x) => x && x.given_name === given && (x.father_id || 0) === 0)
  if (m) return m
  m = await api('POST', '/members', { generation: 1, surname: SURNAME, given_name: given, gender: 1, record_type: '内纪', clan_type: '本生', father_id: 0 })
  await refresh()
  return m
}
async function ensureSpouse(memberId, { surname, given, type, sort }) {
  const d = await api('GET', `/members/${memberId}/detail`)
  const sp = (d.spouses || []).find((s) => s && (s.given_name === given || s.name === surname + given))
  if (sp) return sp
  return api('POST', '/spouses', { member_id: memberId, surname, given_name: given, type, sort_order: sort })
}
async function ensureChild({ given, gender = 1, fatherId = 0, motherSpouseId = 0, generation = 2, birthFatherText = '' }) {
  let m = all.find((x) => x && x.given_name === given && (x.father_id || 0) === fatherId && Number(x.generation) === generation)
  if (m) return m
  m = await api('POST', '/members', {
    generation, surname: SURNAME, given_name: given, gender, record_type: '内纪', clan_type: '本生',
    father_id: fatherId, mother_spouse_id: motherSpouseId, birth_father_text: birthFatherText,
  })
  await refresh()
  return m
}
async function ensureAdoptions(memberId, list) {
  let m = await api('GET', `/members/${memberId}`)
  const sig = (a) => `${a.father_id}|${a.kind}`
  const have = new Set((m.adoptions || []).map(sig))
  if (!list.every((a) => have.has(sig(a)))) {
    m.adoptions = list.map((a) => ({ ...a }))
    m = await api('PUT', `/members/${memberId}`, m)
  }
  return m
}

const fTest = await ensureRoot('测父')
const fNoMother = await ensureRoot('无母父')
const fFosterBirth = await ensureRoot('养父生父')
const spWang = await ensureSpouse(fTest.id, { surname: '王', given: '正', type: '正配', sort: 1 })
const spLi = await ensureSpouse(fTest.id, { surname: '李', given: '继', type: '继配', sort: 2 })
const spZhang = await ensureSpouse(fTest.id, { surname: '张', given: '侧', type: '侧室', sort: 3 })
const spChen = await ensureSpouse(fNoMother.id, { surname: '陈', given: '正母', type: '正配', sort: 1 })
const spLin = await ensureSpouse(fNoMother.id, { surname: '林', given: '继母', type: '继配', sort: 2 })
const kZheng1 = await ensureChild({ given: '正长', fatherId: fTest.id, motherSpouseId: spWang.id, generation: 2 })
const kZheng2 = await ensureChild({ given: '正次', fatherId: fTest.id, motherSpouseId: spWang.id, generation: 2 })
const kJi = await ensureChild({ given: '继子', fatherId: fTest.id, motherSpouseId: spLi.id, generation: 2 })
const kCe = await ensureChild({ given: '侧女', gender: 2, fatherId: fTest.id, motherSpouseId: spZhang.id, generation: 2 })
const kNoM1 = await ensureChild({ given: '无母甲', fatherId: fNoMother.id, generation: 2 })
const kNoM2 = await ensureChild({ given: '无母乙', fatherId: fNoMother.id, generation: 2 })
const kFoster = await ensureChild({ given: '养子甲', fatherId: fFosterBirth.id, generation: 2 })
const kAdoptSon = await ensureChild({ given: '嗣子乙', fatherId: 0, generation: 2, birthFatherText: '谱外某氏' })
const kAdoptSun = await ensureChild({ given: '嗣孙丙', fatherId: 0, generation: 3, birthFatherText: '谱外某氏' })
const kJianTiao = await ensureChild({ given: '兼祧丁', fatherId: 0, generation: 2, birthFatherText: '谱外某氏' })
await ensureAdoptions(kFoster.id, [{ father_id: fTest.id, kind: '养父' }])
await ensureAdoptions(kAdoptSon.id, [{ father_id: fTest.id, kind: '嗣父' }])
await ensureAdoptions(kAdoptSun.id, [{ father_id: fTest.id, kind: '嗣祖' }])
await ensureAdoptions(kJianTiao.id, [{ father_id: fTest.id, kind: '嗣父' }, { father_id: fNoMother.id, kind: '嗣父' }])
console.log(`数据：测父=${fTest.id} 无母父=${fNoMother.id} 养父生父=${fFosterBirth.id}；`)

// ---------- 2) 接口断言：母亲归属字段 ----------
const chuizhu = await api('GET', '/members/chuizhu')
const flat = []
for (const pg of chuizhu.pages || []) for (const g of pg.generations || []) for (const m of g.members || []) flat.push(m)
const apiOf = (id) => flat.find((m) => m.id === id)
const mTest = apiOf(fTest.id)
ok(!!mTest, '接口返回测试父「测父」')
if (mTest) {
  ok(JSON.stringify(mTest.spouses.map((s) => s.type)) === JSON.stringify(['正配', '继配', '侧室']), '配偶按 正配→继配→侧室 下发（带 type）')
  const sonMother = Object.fromEntries(mTest.sons.map((s) => [s.id, s.mother_spouse_id || 0]))
  ok(sonMother[kZheng1.id] === spWang.id && sonMother[kZheng2.id] === spWang.id, '正配所生 2 子的 mother_spouse_id 指向正配')
  ok(sonMother[kJi.id] === spLi.id, '继配所生 1 子的 mother_spouse_id 指向继配')
  ok(mTest.daughters.length === 1 && mTest.daughters[0].id === kCe.id && mTest.daughters[0].mother_spouse_id === spZhang.id, '侧室所生 1 女进 daughters 且指向侧室')
  ok(mTest.adopt_son_list.some((s) => s.id === kFoster.id) && mTest.adopt_son_list.some((s) => s.id === kAdoptSon.id) && mTest.adopt_son_list.some((s) => s.id === kJianTiao.id), '养子/嗣子/兼祧仍在 adopt_son_list（未被分组吞掉）')
  ok((mTest.adopt_sun_list || []).some((s) => s.id === kAdoptSun.id), '嗣孙仍在 adopt_sun_list')
  ok(!mTest.sons.some((s) => s.id === kAdoptSon.id || s.id === kAdoptSun.id || s.id === kJianTiao.id), '嗣子/嗣孙/兼祧不混进 sons（行传生几子只算亲生）')
  ok(mTest.adopt_note === '兼祧子　兼祧丁　嗣子　嗣子乙　养子　养子甲　嗣孙　嗣孙丙', '接口行传末列 adopt_note：兼祧子→嗣子→养子→嗣孙（测父）')
  ok(Array.isArray(mTest.adopt_note_list) && mTest.adopt_note_list.map((e) => e.kind + ':' + e.name).join(',') === '兼祧子:兼祧丁,嗣子:嗣子乙,养子:养子甲,嗣孙:嗣孙丙', 'adopt_note_list 结构化四类正确')
}
const mNoMother = apiOf(fNoMother.id)
ok(mNoMother && mNoMother.sons.length === 2 && mNoMother.sons.every((s) => !s.mother_spouse_id), '无母信息 2 子 mother_spouse_id 为空（由前端按 mother_default 决定）')
ok(mNoMother && mNoMother.adopt_note === '兼祧子　兼祧丁', '兼祧 2 房：另一位嗣父「无母父」名下也列兼祧子 兼祧丁')
const mJianTiao = apiOf(kJianTiao.id)
ok(mJianTiao && !mJianTiao.adopt_note && String(mJianTiao.adopt || '').includes('（兼祧）'), '兼祧子本人在正文写出继（（兼祧）），末列不重复本人归属')
const mNoAdopt = apiOf(kNoM1.id)
ok(mNoAdopt && mNoAdopt.adopt_note === '', '没有过继类关系的成员 adopt_note 为空（行传不出这一列）')

// ---------- 3) 浏览器：先开 mother_default、关配偶显示姓名 ----------
await api('PUT', '/settings/family-surname', { mother_default: true, spouse_show_name: false })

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
  wushiPages: document.querySelectorAll('.wushi-sheet .bp-page').length,
  wushiNos: [...document.querySelectorAll('.wushi-sheet .bp-page')].map((e) => +e.dataset.pageNo),
  toc: [...document.querySelectorAll('.toc-row')].map((e) => e.textContent.replace(/\s+/g, ' ').trim()),
  meta: [...document.querySelectorAll('.sheet[data-page] .spine-meta')].map((e) => (e.textContent || '').trim()),
}))
async function waitStable({ timeout = 120000 } = {}) {
  const t0 = Date.now()
  let prev = '', since = 0, last = null
  while (Date.now() - t0 < timeout) {
    last = await state()
    const key = JSON.stringify([last.sheets, last.pageNos, last.wushiPages, last.wushiNos, last.toc])
    if (last.sheets > 0 && key === prev) {
      if (!since) since = Date.now()
      if (Date.now() - since > 1800) return last
    } else since = 0
    prev = key
    await sleep(300)
  }
  throw new Error('页面排版未稳定：' + JSON.stringify({ sheets: last && last.sheets, wushi: last && last.wushiPages }))
}
const loadPage = async () => {
  await page.goto(BASE + '/suzhu?debugAllSheets=1', { waitUntil: 'domcontentloaded' })
  return waitStable()
}
const bioCols = () => page.evaluate(() => [...document.querySelectorAll('.bio-sheet')].flatMap((sh) => [
  ...sh.querySelectorAll('.bio-half.right .p-col:not(.blank)'),
  ...sh.querySelectorAll('.bio-half.left .p-col:not(.blank)'),
]).map((e) => ({
  gen: (e.querySelector('.p-gen') || {}).textContent?.trim() || '',
  rel: (e.querySelector('.p-rel') || {}).textContent?.trim() || '',
  name: (e.querySelector('.p-name') || {}).textContent?.trim() || '',
  text: (e.querySelector('.p-text') || {}).textContent?.trim() || '',
})))
// 已故者姓名格现在带「公諱/諱」前缀（2026-12-31 谱例用字）→ 查找时按去掉前缀的本名比
const stripHui = (s) => String(s == null ? '' : s).replace(/^(?:公諱|諱)/, '')
function blockOf(cols, name) {
  const i = cols.findIndex((c) => stripHui(c.name) === name && c.gen)
  if (i < 0) return null
  let j = i + 1
  while (j < cols.length && !cols[j].gen) j++
  return cols.slice(i, j)
}
const seqOf = (block) => block.slice(1).map((c) => c.name ? 'S:' + c.name : 'C:' + c.text)
const sameSeq = (a, b) => JSON.stringify(a) === JSON.stringify(b)
const sheetOfBioName = async (name) => {
  const handle = await page.evaluateHandle((nm) => {
    const bs = [...document.querySelectorAll('.bio-sheet')].find((sh) => [...sh.querySelectorAll('.p-name')].some((e) => e.textContent.trim().replace(/^(?:公諱|諱)/, '') === nm))
    return bs ? bs.closest('.sheet') : null
  }, name)
  return handle.asElement()
}
const shotSheet = async (name, file) => {
  const el = await sheetOfBioName(name)
  if (!el) { ok(false, `截图找不到「${name}」的行传页`); return }
  await el.scrollIntoViewIfNeeded()
  await sleep(300)
  await el.screenshot({ path: path.join(SHOTS, file) })
}

await loadPage()
let cols = await bioCols()
const bTestOn = blockOf(cols, '测父')
ok(!!bTestOn, '行传找到「测父」')
if (bTestOn) {
  ok(sameSeq(seqOf(bTestOn), [
    'S:王氏', 'C:生子二　正长　正次',
    'S:李氏', 'C:生子一　继子',
    'S:张氏', 'C:生女一　侧女',
    'C:兼祧子　兼祧丁　嗣子　嗣子乙　养子　养子甲　嗣孙　嗣孙丙',
  ]), '行传：测父 正配资料→2子、继配资料→1子、侧室资料→1女（顺序 正配→继配→侧室），末列名下承嗣')
  ok(bTestOn[bTestOn.length - 1].text === '兼祧子　兼祧丁　嗣子　嗣子乙　养子　养子甲　嗣孙　嗣孙丙', '测父行传最后一列是「兼祧子/嗣子/养子/嗣孙」名下承嗣列（在生子列之后）')
  ok(!bTestOn.some((c) => c.text === '生子三　正长　正次　继子'), '不再出现「所有子女堆在最后一位配偶之后」的旧列')
}
const bNoOn = blockOf(cols, '无母父')
ok(!!bNoOn, '行传找到「无母父」')
if (bNoOn) {
  ok(sameSeq(seqOf(bNoOn), ['S:陈氏', 'C:生子二　无母甲　无母乙', 'S:林氏', 'C:兼祧子　兼祧丁']), 'mother_default 开：无母信息 2 子归正配（正配资料后生子二，继配后无列）；末列兼祧子（兼祧 2 房的另一位嗣父）')
}
// 单配偶老库：旧格式（生子N 列在配偶之后、只列子）
const bSingle = blockOf(cols, '少渊')
if (bSingle) {
  ok(stripHui(bSingle[0].name) === '少渊' && bSingle[1].name === '林氏' && bSingle[2].text === '生子二　言渊　言泽', '单配偶老库沿用旧格式：少渊 → 配林氏 → 生子二　言渊　言泽')
  ok(bSingle.length === 3, '没有过继类关系的「少渊」行传列数与改前一致（不多出空的承嗣列）')
} else ok(false, '行传找不到单配偶样本「少渊」')
const bAdopt = cols.filter((c) => c.name === '嗣子乙')
ok(bAdopt.length > 0 && bAdopt.map((c) => c.text).join('').includes('为李测父嗣子'), '行传保留嗣子的入继文案（自谱外某氏收养，为李测父嗣子）')
const bJianTiao = cols.filter((c) => c.name === '兼祧丁')
ok(bJianTiao.length > 0 && bJianTiao.map((c) => c.text).join('').includes('为李测父、李无母父嗣子（兼祧）'), '行传保留兼祧文案（出继/入继说明）')
const bSun = cols.filter((c) => c.name === '嗣孙丙')
ok(bSun.length > 0 && bSun.map((c) => c.text).join('').includes('为李测父嗣孙'), '行传保留嗣孙文案')
ok(cols.some((c) => c.name === '养子甲'), '行传仍有养子甲的成员列（不与生几子列混在一起）')
// 行传末列（名下承嗣）：兼祧子/嗣子/养子/嗣孙 四类都在最后一列；兼祧 2 房两边都列；本人归属不重复
const bJtSelf = blockOf(cols, '兼祧丁')
ok(!!bJtSelf && !bJtSelf.some((c) => (c.text || '').includes('兼祧子')), '兼祧丁本人那一格不再重复列「兼祧子」（本人归属已在正文）')
ok(bTestOn && bTestOn[bTestOn.length - 1].text.includes('兼祧子　兼祧丁')
  && bTestOn[bTestOn.length - 1].text.includes('嗣子　嗣子乙')
  && bTestOn[bTestOn.length - 1].text.includes('养子　养子甲')
  && bTestOn[bTestOn.length - 1].text.includes('嗣孙　嗣孙丙'), '测父末列四类都在：兼祧子/嗣子/养子/嗣孙（名字正确）')
const bNoRel = blockOf(cols, '正长')
ok(!!bNoRel && !bNoRel.some((c) => c.text && /^(兼祧子|嗣子|养子|嗣孙)　/.test(c.text)), '没有过继类关系的「正长」不出承嗣列')
const bNoRel2 = blockOf(cols, '言渊')
ok(!!bNoRel2 && !bNoRel2.some((c) => c.text && /^(兼祧子|嗣子|养子|嗣孙)　/.test(c.text)), '没有过继类关系的「言渊」不出承嗣列')
await shotSheet('测父', 'chuizhu-bio-adopt-01-column.png')
await shotSheet('言渊', 'chuizhu-bio-adopt-02-unchanged.png')
await shotSheet('测父', 'chuizhu-bio-spouse-children-01-groups.png')
const chartInfo = await page.evaluate(() => {
  const mem = [...document.querySelectorAll('.sheet .memb')].find((e) => (e.querySelector('.m-name') || {}).textContent?.trim() === '测父')
  if (!mem) return null
  return [...mem.querySelectorAll('.m-detail > *')].map((x) => x.textContent.replace(/\s+/g, ' ').trim())
})
ok(!!chartInfo, '五世图找到「测父」')
if (chartInfo) {
  const t = chartInfo.join('|')
  ok(/嗣子3（兼祧）/.test(t) && t.includes('养子甲') && t.includes('嗣子乙') && t.includes('兼祧丁'), '五世图仍列 嗣子（含养子/兼祧）列与姓名')
  ok(/嗣孙1/.test(t) && t.includes('嗣孙丙'), '五世图仍列 嗣孙1 + 嗣孙丙')
  ok(/生子3/.test(t) && t.includes('正长') && t.includes('正次') && t.includes('继子'), '五世图仍列 生子3 + 诸子名（改动未影响）')
}
const bAdoptNoteCol = await page.evaluate(() => {
  const el = [...document.querySelectorAll('.bio-sheet .p-col:not(.blank)')].find((e) => (e.querySelector('.p-text') || {}).textContent?.includes('兼祧子　兼祧丁　嗣子　嗣子乙'))
  return el ? el.getBoundingClientRect().toJSON() : null
})
ok(!!bAdoptNoteCol && bAdoptNoteCol.width > 0, '行传末列已渲染（兼祧子/嗣子/养子/嗣孙 列）')
const chartSheet = await page.evaluateHandle(() => {
  const mem = [...document.querySelectorAll('.sheet .memb')].find((e) => (e.querySelector('.m-name') || {}).textContent?.trim() === '测父')
  return mem ? mem.closest('.sheet') : null
})
if (chartSheet.asElement()) {
  const el = chartSheet.asElement()
  await el.scrollIntoViewIfNeeded(); await sleep(300)
  await el.screenshot({ path: path.join(SHOTS, 'chuizhu-bio-spouse-children-04-adopt-chart.png') })
}

// ---------- 4) 用「谱书设置」弹窗实时关 mother_default → 行传立即重排 ----------
const customDialog = () => page.locator('.el-dialog:visible').filter({ has: page.locator('.cz-units-btn') })
await page.locator('.toolbar button', { hasText: '谱书设置' }).click()
await customDialog().waitFor({ state: 'visible' })
await sleep(300)
const motherSwitch = customDialog().locator('.cz-switch-mother')
ok(await motherSwitch.count() === 1, '谱书设置弹窗有「無母歸正配」开关')
await page.screenshot({ path: path.join(SHOTS, 'chuizhu-bio-spouse-children-07-settings-switch.png') })
await customDialog().locator('.cz-switch-mother').click()
await sleep(200)
await customDialog().getByRole('button', { name: '完成' }).click()
await customDialog().waitFor({ state: 'hidden' })
await waitStable()
cols = await bioCols()
const bNoOff = blockOf(cols, '无母父')
ok(!!bNoOff, '（关闭 mother_default 后）行传找到「无母父」')
if (bNoOff) {
  ok(sameSeq(seqOf(bNoOff), ['S:陈氏', 'S:林氏', 'C:生子二　无母甲　无母乙', 'C:兼祧子　兼祧丁']), 'mother_default 关：无母信息 2 子留父亲直连（全部配偶之后，与改前同位置）；末列兼祧子')
}
const bTestOff = blockOf(cols, '测父')
if (bTestOff) {
  ok(sameSeq(seqOf(bTestOff), [
    'S:王氏', 'C:生子二　正长　正次',
    'S:李氏', 'C:生子一　继子',
    'S:张氏', 'C:生女一　侧女',
    'C:兼祧子　兼祧丁　嗣子　嗣子乙　养子　养子甲　嗣孙　嗣孙丙',
  ]), '关 mother_default 后，有母亲信息的子女分组不变（末列名下承嗣仍在最后）')
}
await shotSheet('无母父', 'chuizhu-bio-spouse-children-02-mother-default-off.png')

// 再打开（弹窗实时切回）
await page.locator('.toolbar button', { hasText: '谱书设置' }).click()
await customDialog().waitFor({ state: 'visible' })
await sleep(300)
await customDialog().locator('.cz-switch-mother').click()
await sleep(200)
await customDialog().getByRole('button', { name: '完成' }).click()
await customDialog().waitFor({ state: 'hidden' })
await waitStable()
cols = await bioCols()
const bNoOn2 = blockOf(cols, '无母父')
if (bNoOn2) ok(sameSeq(seqOf(bNoOn2), ['S:陈氏', 'C:生子二　无母甲　无母乙', 'S:林氏', 'C:兼祧子　兼祧丁']), '打开 mother_default 后行传立即重排回「归正配」（无需刷新）')

// ---------- 5) 配偶名称开关：分组保持不变、只换名字 ----------
await api('PUT', '/settings/family-surname', { spouse_show_name: true })
await loadPage()
cols = await bioCols()
const bTestName = blockOf(cols, '测父')
if (bTestName) {
  ok(sameSeq(seqOf(bTestName), [
    'S:王正', 'C:生子二　正长　正次',
    'S:李继', 'C:生子一　继子',
    'S:张侧', 'C:生女一　侧女',
    'C:兼祧子　兼祧丁　嗣子　嗣子乙　养子　养子甲　嗣孙　嗣孙丙',
  ]), 'spouse_show_name 开：配偶显示本人姓名，子女分组不变（末列名下承嗣仍在最后）')
}
await shotSheet('测父', 'chuizhu-bio-spouse-children-05-spouse-show-name.png')

// ---------- 6) 打印/PDF 一致性 ----------
const st = await state()
await page.emulateMedia({ media: 'print' })
await sleep(1200)
const pdfPath = path.join(OUT, 'chuizhu-bio-scenario.pdf')
const pdfBuf = await page.pdf({ format: 'A3', landscape: true, printBackground: true })
fs.writeFileSync(pdfPath, pdfBuf)
const pages = pdfPages(pdfPath)
// PDF 内容级核对：按 bbox 坐标还原竖排列，确认「配偶资料→其子女」顺序与网页一致
const pdfHit = (() => {
  const want = ['配王正', '生子二　正长　正次', '繼配李继', '生子一　继子', '側室张侧', '生女一　侧女']
  for (let p = 1; p <= pages; p++) {
    if (!pdfPageRawText(pdfPath, p).includes('测')) continue
    const cs = pdfPageColumns(pdfPath, p)
    const texts = cs.map((c) => c.text)
    if (want.every((t) => texts.some((x) => x.includes(t)))) return { page: p, texts }
  }
  return null
})()
ok(!!pdfHit, 'PDF 里按坐标还原出测父行传的六列（配王正→生子二→繼配李继→生子一→側室张侧→生女一）')
const pdfAdoptCol = pdfHit ? pdfHit.texts.find((t) => t.includes('兼祧子') && t.includes('兼祧丁') && t.includes('嗣孙丙')) : null
ok(!!pdfAdoptCol, 'PDF 里也有行传末列（兼祧子　兼祧丁　嗣子　嗣子乙　养子　养子甲　嗣孙　嗣孙丙）')
if (pdfHit && pdfAdoptCol) {
  const iKid = pdfHit.texts.findIndex((t) => t.includes('生女一　侧女'))
  const iAdopt = pdfHit.texts.indexOf(pdfAdoptCol)
  ok(iAdopt > iKid, 'PDF 中行传末列在生子列之后（最后一列）')
}
if (pdfHit) {
  const idx = (needle) => pdfHit.texts.findIndex((t) => t.includes(needle))
  const order = ['配王正', '生子二　正长　正次', '繼配李继', '生子一　继子', '側室张侧', '生女一　侧女'].map(idx)
  ok(order.every((v, i) => v >= 0 && (i === 0 || v > order[i - 1])), 'PDF 中六列左右顺序与网页一致（正配→正配所生→继配→继配所生→侧室→侧室所生）')
  console.log('   测父行传所在 PDF 页：' + pdfHit.page + '；正文页码：' + st.pageNos.length + ' 页')
  execFileSync('gs', ['-q', '-dNOPAUSE', '-dBATCH', `-dFirstPage=${pdfHit.page}`, `-dLastPage=${pdfHit.page}`, '-sDEVICE=png16m', '-r90', `-sOutputFile=${path.join(SHOTS, 'chuizhu-bio-spouse-children-06-pdf-page.png')}`, pdfPath])
}
ok(pages >= st.sheets, `PDF 页数 ${pages} ≥ 正文 ${st.sheets} 页（含世系圖 ${st.wushiPages} 页/封面/目录/牌记）`)
ok(st.pageNos.length === st.sheets && st.pageNos.every((n, i) => n === i + 1), '正文页码 1..N 连续')
ok(st.toc.some((r) => r.startsWith('行傳')), '目录仍含「行傳」')
await page.emulateMedia({ media: 'screen' })

ok(page._errors.length === 0, '浏览器无 JS 报错' + (page._errors.length ? '：' + page._errors.slice(0, 3).join(' | ') : ''))

// 还原原始设置
await api('PUT', '/settings/family-surname', { mother_default: orig.mother_default, spouse_show_name: orig.spouse_show_name })
await b.close()

console.log('\n' + (fail.length ? `❌ ${fail.length} 项失败：\n` + fail.join('\n') : '✅ 全部通过'))
fs.writeFileSync(path.join(OUT, 'chuizhu-bio-e2e.json'), JSON.stringify({ fail, sheets: st.sheets, wushiPages: st.wushiPages, pdfPages: pages }, null, 2))
process.exit(fail.length ? 1 : 0)
