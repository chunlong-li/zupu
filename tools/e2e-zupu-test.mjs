#!/usr/bin/env node
// 传代树（/test-zupu）浏览器 E2E —— 需要先起一套测试实例（数据用副本，别指生产库）
// 用法：
//   BASE=http://127.0.0.1:18765 USER_NAME=e2eadmin PASS=xxxx node tools/e2e-zupu-test.mjs
// 依赖：playwright（默认找 /vol1/@appshare/dsh/tools/node_modules/playwright，可用 PW 覆盖）
//      Chromium（可用 CHROME 环境变量指定可执行文件）
// 覆盖：①「＋父母」新建父母 → 同步 → 父亲 id/世代/母亲配偶/生母 id 正确
//       ② 同辈长幼（拖动换位）→ 同步 → 排行写回
//       ③ 刷新后结构仍在
const PW = process.env.PW || '/vol1/@appshare/dsh/tools/node_modules/playwright/index.mjs'
const { chromium } = await import(PW)

const BASE = process.env.BASE || 'http://127.0.0.1:18765'
const USER = process.env.USER_NAME || 'e2eadmin'
const PASS = process.env.PASS || 'E2eFix@2026'

const launchOpts = process.env.CHROME ? { executablePath: process.env.CHROME } : {}
const b = await chromium.launch(launchOpts)
const ctx = await b.newContext({ viewport: { width: 1700, height: 1200 } })
const page = await ctx.newPage()
page.on('pageerror', e => console.log('  [pageerror]', e.message))
page.on('console', m => { if (m.type() === 'error' && !/favicon/.test(m.text())) console.log('  [console.error]', m.text()) })

const login = await (await page.request.post(BASE + '/api/auth/login', { data: { username: USER, password: PASS } })).json()
if (!login.token) { console.error('登录失败', login); process.exit(1) }
const token = login.token
const api = async (method, path, body) => {
  const r = await page.request.fetch(BASE + '/api' + path, {
    method, headers: { Authorization: 'Bearer ' + token, 'Content-Type': 'application/json' },
    data: body ? JSON.stringify(body) : undefined
  })
  return { status: r.status(), data: await r.json().catch(() => ({})) }
}

await page.goto(BASE + '/', { waitUntil: 'domcontentloaded' })
await page.evaluate(([t, u]) => {
  localStorage.setItem('token', t); localStorage.setItem('user', JSON.stringify(u))
}, [login.token, login.user || { id: 1, username: USER, role: '超级管理员' }])

const stamp = Date.now().toString().slice(-4)
const mk = async (given) => (await api('POST', '/members', { surname: '李', given_name: given, gender: 1, father_id: 0, generation: 5, rank: '', record_type: '内纪' })).data
const jia = await mk('传测甲' + stamp)
const yi = await mk('传测乙' + stamp)
console.log('造数据：', jia.id, jia.name, '/', yi.id, yi.name)

const fail = []
const ok = (cond, msg) => { console.log((cond ? '✅ ' : '❌ ') + msg); if (!cond) fail.push(msg) }

// 关掉可能自动弹出的「赞助作者」弹窗（它会拦点击）
async function closePopups() {
  for (let i = 0; i < 3; i++) {
    const overlay = page.locator('.el-overlay:visible')
    if (await overlay.count() === 0) return
    await page.keyboard.press('Escape')
    await page.waitForTimeout(200)
    const btn = page.locator('.el-overlay:visible .el-dialog__headerbtn')
    if (await btn.count()) { await btn.first().click({ force: true }).catch(() => {}); await page.waitForTimeout(200) }
  }
}

// ── 打开传代树页面
await page.goto(BASE + '/test-zupu', { waitUntil: 'networkidle' })
await page.waitForTimeout(1800)
await closePopups()
const fr = await (await page.waitForSelector('.zupu-frame')).contentFrame()
await fr.waitForFunction(() => document.querySelectorAll('.node').length > 0, null, { timeout: 15000 })
await page.waitForTimeout(800)

const has = await fr.evaluate(([a, b2]) =>
  !!document.querySelector('.node[data-id="m' + a + '"]') && !!document.querySelector('.node[data-id="m' + b2 + '"]'), [jia.id, yi.id])
ok(has, '传代树里能看到新建的两张卡片（甲/乙）')

ok(await fr.evaluate((a) => {
  const w = document.querySelector('.node[data-id="m' + a + '"]')
  return !!(w && w.querySelector('.parents-add'))
}, jia.id), '没有生父的卡片上有「＋父母」按钮')

// ── ① 点「＋父母」：填父亲 → 填母亲
const fatherName = '传测父' + stamp
const motherName = '传测母' + stamp
await fr.evaluate((a) => { document.querySelector('.node[data-id="m' + a + '"] .parents-add').click() }, jia.id)
await page.waitForTimeout(300)
await fr.fill('#__uipInput', fatherName)
await fr.click('#__uipOk')
await page.waitForTimeout(300)
await fr.fill('#__uipInput', motherName)
await fr.click('#__uipOk')
await page.waitForTimeout(600)

const parentNodeInfo = await fr.evaluate((a) => {
  const p = findParent('m' + a)
  return p && p.id !== 'root' ? { id: p.id, name: p.name, spouses: p.spouses, kids: (p.children || []).length } : null
}, jia.id)
ok(!!parentNodeInfo && parentNodeInfo.name === fatherName, '「＋父母」后甲上方出现新父亲卡片：' + JSON.stringify(parentNodeInfo))
ok(!!parentNodeInfo && (parentNodeInfo.spouses || []).indexOf(motherName) > -1, '母亲作为父亲配偶记录在树里')

// ── ② 调长幼：把乙挪到最前（与拖拽换位改的是同一份 children 数组）
const reorder = await fr.evaluate(([a, b2]) => {
  const kids = treeData.children
  const ib = kids.findIndex(c => c.id === 'm' + b2)
  if (ib < 0) return 'not-found'
  const me = kids.splice(ib, 1)[0]
  kids.splice(0, 0, me)
  pushHistory('e2e-reorder')
  render()
  return 'ok'
}, [jia.id, yi.id])
ok(reorder === 'ok', '在树里调整同辈长幼（乙移到甲之前）')

const dirty = await page.locator('.dirty').count()
ok(dirty > 0, '父页面出现「有未同步修改」（iframe localStorage → storage 事件联动）')

// ── 同步到族谱
await closePopups()
await page.click('button:has-text("同步到族谱")')
await page.waitForTimeout(500)
const dlg = page.locator('.el-dialog__title:has-text("同步到族谱")')
ok(await dlg.count() > 0, '同步确认弹窗弹出')
await page.locator('.el-dialog__footer button:has-text("同步")').last().click()
await page.waitForTimeout(4000)

const { data: after } = await api('GET', '/members')
const byId = Object.fromEntries(after.map(m => [m.id, m]))
const kid = byId[jia.id]
const parentMember = after.find(m => m.name === fatherName)
ok(!!parentMember, '接口里已新建父亲成员 ' + fatherName + '（id=' + (parentMember && parentMember.id) + '）')
ok(!!parentMember && parentMember.generation === 4, '新父亲世代 = 5-1 = 4（实际 ' + (parentMember && parentMember.generation) + '）')
ok(kid.father_id === (parentMember && parentMember.id), '甲的 father_id 指向新父亲（实际 ' + kid.father_id + '）')
ok(kid.generation === 5, '甲的世代保持 5（实际 ' + kid.generation + '）')
const sps = await api('GET', `/members/${parentMember.id}/spouses`)
ok((sps.data || []).some(s => s.name === motherName), '母亲的配偶记录已保存：' + JSON.stringify((sps.data || []).map(s => s.name)))
const motherSpouseId = (sps.data || []).find(s => s.name === motherName)?.id
ok(kid.mother_spouse_id === motherSpouseId, '甲的生母(mother_spouse_id)已回填为父亲的配偶 id（实际 ' + kid.mother_spouse_id + ' / 期望 ' + motherSpouseId + '）')
// PR #14 口径：合成根下各根不是真同辈，不规划/不写回排行（乙/甲都无生父）
ok((byId[yi.id].rank || '') === '', '合成根下根级拖动不改排行（PR14 口径，实际 ' + JSON.stringify(byId[yi.id].rank) + '）')
ok((kid.rank || '') === '', '甲已挂到父亲名下（不再是同辈），排行不动（实际 ' + JSON.stringify(kid.rank) + '）')
ok(byId[yi.id].generation === 5, '乙的世代不受影响（' + byId[yi.id].generation + '）')

// ── ③ 刷新后结构仍在
await page.reload({ waitUntil: 'networkidle' })
await page.waitForTimeout(1600)
const fr2 = await (await page.waitForSelector('.zupu-frame')).contentFrame()
await fr2.waitForFunction(() => document.querySelectorAll('.node').length > 0, null, { timeout: 15000 })
const reloadOk = await fr2.evaluate(([a, pname]) => {
  const n = findNode('m' + a)
  const p = findParent('m' + a)
  return !!n && !!p && p.name === pname
}, [jia.id, fatherName])
ok(reloadOk, '刷新页面后传代树仍是「父亲 → 甲」结构（改动没丢）')

await page.screenshot({ path: process.env.SHOT || '/tmp/zupu-e2e.png' })
await b.close()
console.log(fail.length ? '\n=== 有失败项: ' + fail.length + ' ===' : '\n=== E2E 全部通过 ===')
process.exit(fail.length ? 1 : 0)
