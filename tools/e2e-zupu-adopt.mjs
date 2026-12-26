#!/usr/bin/env node
// 传代树「嗣入/嗣出（过继）」写回数据库 —— 真浏览器 + 接口回归（测试库专用）
// 用法：
//   BASE=http://127.0.0.1:19063 USER_NAME=e2eadmin PASS=xxxx node tools/e2e-zupu-adopt.mjs
// 覆盖：
//   ① 传代树给 A 设「嗣出」给 B → 同步 → member_adoptions 有行；成员详情/宝塔式 5 视图同色/谱书「出继B为嗣」
//   ② 再设兼祧（第二条嗣父）→ 两条都在；兼祧文案；5 视图两条关系不同色
//   ③ 取消过继 → 关系删除、显示恢复；旧数据（不设过继）同步仍只改备注
//   ④ 刷新传代树 → 关系/颜色/承嗣父卡片「嗣子/嗣孙」徽标仍在；嗣祖（选祖辈）kind=嗣祖 文案「出继G为嗣孙」
//   ⑤ /api/members/chuizhu 的 total_pages（谱书/PDF 页数口径）全程不变
const PW = process.env.PW || '/vol1/@appshare/dsh/tools/node_modules/playwright/index.mjs'
const CHROME = process.env.CHROME || '/vol1/@appshare/dsh/dsh_home/.cache/ms-playwright/chromium_headless_shell-1255/chrome-headless-shell-linux64/chrome-headless-shell'
const { chromium } = await import(PW)

const BASE = process.env.BASE || 'http://127.0.0.1:19063'
const USER = process.env.USER_NAME || 'e2eadmin'
const PASS = process.env.PASS || ''
if (!PASS) { console.error('缺少 PASS'); process.exit(1) }
const NEWPASS = process.env.NEWPASS || 'E2eAdopt@2026'

const fail = []
const ok = (cond, msg) => { console.log((cond ? '✅ ' : '❌ ') + msg); if (!cond) fail.push(msg) }
const waitUntil = async (fn, ms = 10000, step = 200) => {
  const t0 = Date.now()
  let last
  while (Date.now() - t0 < ms) {
    try { last = await fn(); if (last) return true } catch (e) { last = e }
    await new Promise(r => setTimeout(r, step))
  }
  return false
}

const b = await chromium.launch({ executablePath: CHROME })
const ctx = await b.newContext({ viewport: { width: 1700, height: 1200 } })
const page = await ctx.newPage()
page.on('pageerror', e => console.log('  [pageerror]', String(e).slice(0, 240)))

let login = await (await page.request.post(BASE + '/api/auth/login', { data: { username: USER, password: PASS } })).json()
if (!login.token) { console.error('登录失败', JSON.stringify(login).slice(0, 300)); process.exit(1) }
if (login.user && login.user.need_change_pw) {
  const r = await page.request.post(BASE + '/api/auth/change-password', {
    headers: { Authorization: 'Bearer ' + login.token, 'Content-Type': 'application/json' },
    data: { old_password: PASS, new_password: NEWPASS }
  })
  if (!r.ok()) { console.error('改密失败', r.status(), await r.text()); process.exit(1) }
  login = await (await page.request.post(BASE + '/api/auth/login', { data: { username: USER, password: NEWPASS } })).json()
  if (!login.token) { console.error('改密后登录失败', JSON.stringify(login).slice(0, 300)); process.exit(1) }
}
const token = login.token
const api = async (method, path, body) => {
  const r = await page.request.fetch(BASE + '/api' + path, {
    method,
    headers: { Authorization: 'Bearer ' + token, 'Content-Type': 'application/json' },
    data: body ? JSON.stringify(body) : undefined
  })
  const d = await r.json().catch(() => ({}))
  if (!r.ok()) throw new Error(method + ' ' + path + ' -> ' + r.status() + ' ' + JSON.stringify(d).slice(0, 200))
  return d
}
await ctx.addInitScript(([t, u]) => {
  localStorage.setItem('token', t)
  localStorage.setItem('user', JSON.stringify(u))
  if (u && u.id) localStorage.setItem('zupu_sponsor_shown:u' + u.id, '1')
}, [login.token, login.user])

// 关掉可能自动弹出的「赞助作者」弹窗（它会拦点击）
async function closePopups() {
  for (let i = 0; i < 4; i++) {
    const overlay = page.locator('.el-overlay:visible')
    if (await overlay.count() === 0) return
    await page.keyboard.press('Escape')
    await page.waitForTimeout(150)
    const btn = page.locator('.el-overlay:visible .el-dialog__headerbtn')
    if (await btn.count()) { await btn.first().click({ force: true }).catch(() => {}); await page.waitForTimeout(150) }
  }
}

// ── 造数据（父辈 F1/F2/F3、祖 G、被过继者 A）
const stamp = Date.now().toString().slice(-4)
const mk = async (given, fatherId, gen) => api('POST', '/members', {
  surname: '李', given_name: given, gender: 1, father_id: fatherId || 0, generation: gen,
  rank: '', record_type: '内纪'
})
const G = await mk('测祖' + stamp, 0, 1)
const F1 = await mk('测父一' + stamp, G.id, 2)
const F2 = await mk('测父二' + stamp, G.id, 2)
const F3 = await mk('测父三' + stamp, G.id, 2)
const A = await mk('测出' + stamp, F1.id, 3)
console.log('造数据：G=' + G.id + ' F1=' + F1.id + ' F2=' + F2.id + ' F3=' + F3.id + ' A=' + A.id)

const chuiZhu = async () => api('GET', '/members/chuizhu')
const findCZ = (resp, mid) => {
  let found = null
  const walk = x => {
    if (!x || typeof x !== 'object' || found) return
    if (x.id === mid && typeof x.adopt === 'string') { found = x; return }
    for (const k of Object.keys(x)) {
      const v = x[k]
      if (Array.isArray(v)) v.forEach(walk)
      else if (v && typeof v === 'object') walk(v)
    }
  }
  walk(resp)
  return found
}
const pageCount = async () => (await chuiZhu()).total_pages
const baselinePages = await pageCount()
ok(baselinePages >= 1, '基线：谱书 total_pages=' + baselinePages)

// 打开传代树
async function openChuandai() {
  await page.goto(BASE + '/test-zupu', { waitUntil: 'networkidle' })
  await page.waitForTimeout(1600)
  await closePopups()
  const fr = await (await page.waitForSelector('.zupu-frame')).contentFrame()
  await fr.waitForFunction(() => typeof treeData !== 'undefined' && document.querySelectorAll('.node').length > 0, null, { timeout: 20000 })
  await page.waitForTimeout(700)
  return fr
}
async function getFrame() {
  const fr = await (await page.waitForSelector('.zupu-frame')).contentFrame()
  await fr.waitForFunction(() => typeof treeData !== 'undefined' && document.querySelectorAll('.node').length > 0, null, { timeout: 20000 })
  await page.waitForTimeout(500)
  return fr
}
async function openDetails(fr, id) {
  const node = fr.locator('.node[data-id="m' + id + '"] .node-label')
  await node.click({ button: 'right' })
  await fr.locator('#__ctxMenu .mi', { hasText: '档案' }).click()
  await fr.waitForSelector('#__detailModal.open', { timeout: 5000 })
}
async function syncNow() {
  await page.locator('.dirty').waitFor({ state: 'visible', timeout: 8000 })
  await closePopups()
  await page.locator('button:has-text("同步到族谱")').click()
  await page.waitForSelector('.el-dialog__title:has-text("同步到族谱")', { timeout: 5000 })
  await page.locator('.el-dialog__footer button:has-text("同步")').last().click()
  const okMsg = await page.waitForSelector('.el-message--success', { timeout: 20000 }).catch(() => null)
  if (!okMsg) {
    const err = await page.locator('.el-message--error').first().textContent().catch(() => '')
    throw new Error('同步失败：' + (err || '未出现成功提示'))
  }
  await page.waitForTimeout(400)
}
async function getMember(id) { return api('GET', '/members/' + id) }
async function adoptRows(id) { return (await getMember(id)).adoptions || [] }
async function waitAdoptCount(id, n) {
  return waitUntil(async () => ((await adoptRows(id)).length === n), 10000)
}

// 视图同色检查（宝塔/纯文字/垂吊/垂丝/世代分层）
const viewSpecs = [
  { name: '宝塔式', route: '/tree', sel: (id) => `.adopt-dot[data-mid="${id}"]` },
  { name: '纯文字', route: '/texttree', sel: (id) => `g[data-mid="${id}"] .adopt-dot` },
  { name: '苏式垂吊', route: '/sutree', sel: (id) => `g[data-mid="${id}"] .adopt-dot` },
  { name: '苏式垂丝', route: '/susi', sel: (id) => `g[data-mid="${id}"] .adopt-dot` },
  { name: '世代分层', route: '/gentree', sel: (id) => `.p-node[data-mid="${id}"] .adopt-dot` },
]
// 纯文字图只渲染可视区（虚拟化）：先缩小再滚到最右，保证新造的测试成员进屏
async function prepareTextView() {
  for (let i = 0; i < 5; i++) await page.locator('button:has-text("缩小")').click().catch(() => {})
  await page.evaluate(() => {
    const w = document.querySelector('.canvas-wrap')
    if (!w) return
    w.scrollLeft = w.scrollWidth
    w.scrollTop = 0
    w.dispatchEvent(new Event('scroll'))
  })
  await page.waitForTimeout(500)
}
async function checkViews(id, expectedMin, expectedDistinct, expectLabel) {
  const out = []
  for (const v of viewSpecs) {
    await page.goto(BASE + v.route, { waitUntil: 'networkidle' })
    await closePopups()
    if (v.route === '/texttree') await prepareTextView()
    const sel = v.sel(id)
    const found = await page.waitForSelector(sel, { timeout: 20000 }).catch(() => null)
    if (!found) { ok(false, v.name + '：找不到 A 的同色圆点'); continue }
    const dots = await page.evaluate(s => [...document.querySelectorAll(s)].map(e => ({
      fill: e.getAttribute('fill'), rel: e.getAttribute('data-rel')
    })), sel)
    const colors = dots.map(d => d.fill).filter(Boolean)
    const distinct = new Set(colors).size
    const relOk = dots.every(d => !!d.rel)
    // 世代分层图沿用旧口径不排「出继副本」，只显示本人一行（每关系一个圆点）；
    // 其余 4 个视图出继副本 + 本人各一份 → 每关系 2 个圆点
    const minDots = v.route === '/gentree' ? expectedDistinct : expectedMin
    const good = dots.length >= minDots && distinct === expectedDistinct && relOk
    ok(good, v.name + '：过继圆点 ' + dots.length + ' 个 / ' + distinct + ' 色 / 关系键齐全=' + relOk)
    if (v.route === '/tree') {
      const marks = await page.evaluate(id => [...document.querySelectorAll('.node-mark[data-mid="' + id + '"]')].map(e => e.textContent.trim()), id)
      const joined = marks.join('')
      if (expectLabel) ok(joined.includes(expectLabel), '宝塔式：标注含「' + expectLabel + '」（竖排逐字：' + JSON.stringify(marks) + '）')
    }
    out.push(good)
  }
  return out
}
async function checkViewsNoDots(id) {
  for (const v of viewSpecs) {
    await page.goto(BASE + v.route, { waitUntil: 'networkidle' })
    await closePopups()
    if (v.route === '/texttree') await prepareTextView()
    const sel = v.sel(id)
    const n = await page.locator(sel).count()
    ok(n === 0, v.name + '：取消过继后无 A 的过继圆点（实际 ' + n + '）')
  }
}

// ── 老数据回归：只改备注（不设过继）→ 同步不产生过继关系
let fr = await openChuandai()
await openDetails(fr, A.id)
await fr.fill('#__dmNote', '旧数据回归备注')
await fr.click('#__dmSave')
await syncNow()
let a1 = await getMember(A.id)
ok((a1.adoptions || []).length === 0, '老数据：不设过继时同步不产生 member_adoptions')
ok(String(a1.biography_raw || a1.biography || '').includes('旧数据回归备注'), '老数据：备注正常写回')
ok((await pageCount()) === baselinePages, '老数据：谱书 total_pages 仍为 ' + baselinePages)

// ── ① 嗣出给 F2
fr = await openChuandai()
await openDetails(fr, A.id)
await fr.selectOption('#__dmHeir', 'out')
await fr.waitForSelector('#__dmHeirRows select.__dmHeirTo')
await fr.selectOption('#__dmHeirRows select.__dmHeirTo', 'm' + F2.id)
const modeOut = await fr.inputValue('#__dmHeir')
ok(modeOut === 'out', '传代树：嗣出→选择 F2 后 过继=out')
const kindOut = await fr.locator('#__dmHeirRows .heir-kind').first().textContent()
ok(kindOut === '嗣父', '传代树：选上一代 F2 → 关系记为「嗣父」')
await fr.click('#__dmSave')
await syncNow()
ok(await waitAdoptCount(A.id, 1), '接口：A 出现 1 条过继关系')
let ads1 = await adoptRows(A.id)
ok(ads1[0].father_id === F2.id && ads1[0].kind === '嗣父', '接口：member_adoptions = {member_id:A, father_id:F2, kind:嗣父} (got ' + JSON.stringify({ f: ads1[0].father_id, k: ads1[0].kind }) + ')')
ok(Number(ads1[0].id) > 0 && !!ads1[0].rel_key, '接口：关系 id=' + ads1[0].id + '，rel_key=' + ads1[0].rel_key + '（同色配对稳定）')
const cz1 = findCZ(await chuiZhu(), A.id)
ok(!!cz1 && /出继/.test(cz1.adopt) && cz1.adopt.includes(F2.name), '谱书：adopt=「' + (cz1 && cz1.adopt) + '」含 出继F2为嗣')
ok((await pageCount()) === baselinePages, '谱书：total_pages 不变（' + baselinePages + '）')
// 成员详情
await page.goto(BASE + '/member/' + A.id, { waitUntil: 'networkidle' })
await closePopups()
const detailOk = await waitUntil(async () => {
  const txt = await page.evaluate(() => document.body.innerText)
  return txt.includes('嗣父') && txt.includes(F2.name)
}, 12000)
ok(detailOk, '成员详情：显示「嗣父 ' + F2.name + '」')
// 5 视图同色
await checkViews(A.id, 2, 1, '出继')
// 刷新传代树再读出来
await page.goto(BASE + '/test-zupu', { waitUntil: 'networkidle' }); await page.waitForTimeout(1500); await closePopups()
fr = await getFrame()
const node1b = await fr.evaluate(([aid, fid]) => {
  const n = findNode('m' + aid); const f = findNode('m' + fid)
  return n ? { heir: n.heir, color: n.heirColor, dots: (n.heirDots || []).length, rel: n.adoptRel || [], fSons: (f && f.adoptSons || []).map(x => x.label) } : null
}, [A.id, F2.id])
ok(node1b && node1b.heir === 'out' && !!node1b.color && node1b.dots === 1, '刷新传代树：A heir=out / 颜色=' + (node1b && node1b.color) + ' / 圆点=' + (node1b && node1b.dots))
ok(node1b && node1b.rel.length === 1 && node1b.rel[0].id === ads1[0].id, '刷新传代树：adoptRel 读回关系 id=' + (node1b && node1b.rel[0] && node1b.rel[0].id))
ok(node1b && node1b.fSons.some(s => s.includes('嗣子') && s.includes(A.name)), '刷新传代树：F2 卡片显示「' + (node1b && node1b.fSons.join('/')) + '」')

// ── ② 兼祧：再加 F3
await openDetails(fr, A.id)
await fr.selectOption('#__dmHeir', 'jian')
const rowCount = await fr.locator('#__dmHeirRows .heir-row').count()
ok(rowCount === 2, '传代树：兼祧 → 自动两行承嗣人（实际 ' + rowCount + '）')
await fr.locator('#__dmHeirRows select.__dmHeirTo').nth(1).selectOption('m' + F3.id)
await fr.click('#__dmSave')
await syncNow()
ok(await waitAdoptCount(A.id, 2), '接口：兼祧后 A 有 2 条过继关系')
let ads2 = await adoptRows(A.id)
ok(ads2.map(a => a.father_id).sort().join(',') === [F2.id, F3.id].sort().join(',') && ads2.every(a => a.kind === '嗣父'), '接口：兼祧两条嗣父都在 (' + JSON.stringify(ads2.map(a => a.father_id)) + ')')
ok(ads2[0].id !== ads2[1].id && ads2.some(a => a.id === ads1[0].id), '接口：兼祧两条不同 id，且原 F2 关系 id 保持不变（' + ads2.map(a => a.id).join(',') + '）')
const cz2 = findCZ(await chuiZhu(), A.id)
ok(!!cz2 && cz2.adopt.includes('兼祧') && cz2.adopt.includes(F2.name) && cz2.adopt.includes(F3.name), '谱书：adopt=「' + (cz2 && cz2.adopt) + '」含兼祧与两位嗣父')
await checkViews(A.id, 4, 2, '入继兼')
ok((await pageCount()) === baselinePages, '谱书：兼祧后 total_pages 仍为 ' + baselinePages)
await page.goto(BASE + '/test-zupu', { waitUntil: 'networkidle' }); await page.waitForTimeout(1500); await closePopups()
fr = await getFrame()
const node2 = await fr.evaluate(([aid, f2, f3]) => {
  const n = findNode('m' + aid), a = findNode('m' + f2), b = findNode('m' + f3)
  return n ? { heir: n.heir, dots: (n.heirDots || []).map(d => d.color), rel: n.adoptRel || [], aSons: (a && a.adoptSons || []).map(x => x.label), bSons: (b && b.adoptSons || []).map(x => x.label) } : null
}, [A.id, F2.id, F3.id])
ok(node2 && node2.heir === 'jian' && node2.dots.length === 2 && new Set(node2.dots).size === 2, '刷新传代树：A heir=jian / 两条关系不同色 (' + JSON.stringify(node2 && node2.dots) + ')')
ok(node2 && node2.rel.length === 2 && node2.rel.every(r => r.id > 0), '刷新传代树：两条 adoptRel 均带稳定 id')
ok(node2 && node2.aSons.concat(node2.bSons).every(s => s.includes('嗣子') && s.includes('兼祧')), '刷新传代树：两位嗣父卡片均标「嗣子A（兼祧）」')

// ── ③ 取消过继
await openDetails(fr, A.id)
await fr.selectOption('#__dmHeir', '')
await fr.click('#__dmSave')
await syncNow()
ok(await waitAdoptCount(A.id, 0), '接口：取消过继后 A 的 adoptions 清空')
const cz3 = findCZ(await chuiZhu(), A.id)
ok(!cz3 || cz3.adopt === '', '谱书：取消后无出继文案（adopt=' + JSON.stringify(cz3 && cz3.adopt) + '）')
await checkViewsNoDots(A.id)
await page.goto(BASE + '/test-zupu', { waitUntil: 'networkidle' }); await page.waitForTimeout(1500); await closePopups()
fr = await getFrame()
const node3 = await fr.evaluate(([aid, f2]) => {
  const n = findNode('m' + aid), f = findNode('m' + f2)
  return n ? { heir: n.heir, dots: (n.heirDots || []).length, rel: n.adoptRel || [], fSons: (f && f.adoptSons || []).map(x => x.label) } : null
}, [A.id, F2.id])
ok(node3 && node3.heir === '' && node3.dots === 0 && node3.rel.length === 0, '刷新传代树：取消后 heir 空/无圆点/无关系')
ok(node3 && node3.fSons.length === 0, '刷新传代树：F2 卡片不再显示嗣子标记')

// ── ④ 嗣祖：选祖辈 G
await openDetails(fr, A.id)
await fr.selectOption('#__dmHeir', 'zu')
await fr.waitForSelector('#__dmHeirRows select.__dmHeirTo')
await fr.selectOption('#__dmHeirRows select.__dmHeirTo', 'm' + G.id)
const kindZu = await fr.locator('#__dmHeirRows .heir-kind').first().textContent()
ok(kindZu === '嗣祖', '传代树：选祖辈 G → 关系记为「嗣祖」')
await fr.click('#__dmSave')
await syncNow()
ok(await waitAdoptCount(A.id, 1), '接口：嗣祖关系已保存')
let adsZu = await adoptRows(A.id)
ok(adsZu[0].father_id === G.id && adsZu[0].kind === '嗣祖', '接口：member_adoptions = {member_id:A, father_id:G, kind:嗣祖}')
const cz4 = findCZ(await chuiZhu(), A.id)
ok(!!cz4 && cz4.adopt.includes('嗣孙') && cz4.adopt.includes(G.name), '谱书：adopt=「' + (cz4 && cz4.adopt) + '」为出继G为嗣孙')
ok((await pageCount()) === baselinePages, '谱书：嗣祖后 total_pages 仍为 ' + baselinePages)
await page.goto(BASE + '/test-zupu', { waitUntil: 'networkidle' }); await page.waitForTimeout(1500); await closePopups()
fr = await getFrame()
const node4 = await fr.evaluate(([aid, gid]) => {
  const n = findNode('m' + aid), g = findNode('m' + gid)
  return n ? { heir: n.heir, dots: (n.heirDots || []).length, rel: n.adoptRel || [], gSons: (g && g.adoptSons || []).map(x => x.label) } : null
}, [A.id, G.id])
ok(node4 && node4.heir === 'zu' && node4.dots === 1 && node4.rel.length === 1 && node4.rel[0].kind === '嗣祖', '刷新传代树：A heir=zu / 嗣祖关系读回')
ok(node4 && node4.gSons.some(s => s.includes('嗣孙') && s.includes(A.name)), '刷新传代树：G 卡片显示「' + (node4 && node4.gSons.join('/')) + '」')

// 清理测试成员（子先删）
for (const m of [A, F3, F2, F1, G]) { try { await api('DELETE', '/members/' + m.id) } catch (e) {} }
await b.close()
console.log(fail.length ? '\n=== 有失败项: ' + fail.length + ' ===' : '\n=== E2E 全部通过 ===')
process.exit(fail.length ? 1 : 0)
