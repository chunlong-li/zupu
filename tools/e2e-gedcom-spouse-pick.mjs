#!/usr/bin/env node
// 应用商店用户评价（v1.4.7，2026-12-30）两处修复的真浏览器验收：
//   ① 从别的族谱备份导入 GEDCOM → 只有男性、配偶不显示：
//      标准 GEDCOM（FAM 里 HUSB/WIFE 都是 @I..@ 引用、多配偶）经备份页「导入 GEDCOM」进来后，
//      成员（含女性）都在、spouses 表有记录且 linked_member_id 指向成员、名分默认正配、
//      世系图/成员详情里配偶都显示；重复导入不重复建配偶；
//   ② 「从已有成员选配偶」：成员详情「添加配偶」弹窗可选「从已有成员选」，选中 B 保存后
//      A 名下 spouses 记录 linked_member_id=B、B 不另建重复 spouse 记录、两边成员页/配偶页互链；
//      女儿选已有男性成员可设 入赘/招赘/普通出嫁，成员标 clan_type=入赘 后入赘挂岳父仍正常；
//      旧「新录入配偶资料」路径不变；配偶详情页「编辑 → 关联成员」也能关联已有成员。
//
// 用法：BASE=http://127.0.0.1:19094 PASS=xxxx USER_NAME=e2e node tools/e2e-gedcom-spouse-pick.mjs
// 说明：只连测试/沙箱库；测试成员姓名统一含「快测导」「快测配」，开始/结束自动清理。
import { chromium } from '/vol1/@appshare/dsh/tools/node_modules/playwright/index.mjs'
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'

const CHROME = process.env.CHROME || '/vol1/@appshare/dsh/dsh_home/.cache/ms-playwright/chromium_headless_shell-1255/chrome-headless-shell-linux64/chrome-headless-shell'
const BASE = process.env.BASE || 'http://127.0.0.1:19094'
const USER = process.env.USER_NAME || 'e2e'
const PASS = process.env.PASS || ''
const SHOTS = process.env.SHOT_DIR || '/vol1/1000/开发/zupu/docs/screenshots'
if (!PASS) { console.error('缺少 PASS 环境变量'); process.exit(1) }
fs.mkdirSync(SHOTS, { recursive: true })

const fail = []
const ok = (cond, msg) => { console.log((cond ? '✅ ' : '❌ ') + msg); if (!cond) fail.push(msg) }
const cleanText = s => String(s || '').replace(/\s+/g, '')

const login = await (await fetch(BASE + '/api/auth/login', {
  method: 'POST', headers: { 'Content-Type': 'application/json' },
  body: JSON.stringify({ username: USER, password: PASS })
})).json()
if (!login.token) { console.error('登录失败', JSON.stringify(login).slice(0, 300)); process.exit(1) }
const H = { Authorization: 'Bearer ' + login.token, 'Content-Type': 'application/json' }
async function api(method, p, body) {
  const r = await fetch(BASE + '/api' + p, { method, headers: H, body: body !== undefined ? JSON.stringify(body) : undefined })
  const d = await r.json().catch(() => ({}))
  if (!r.ok) throw new Error(`${method} ${p} -> ${r.status} ${JSON.stringify(d).slice(0, 240)}`)
  return d
}
const addMember = async (fields) => {
  const payload = { surname: '李', record_type: '内纪', clan_type: '本生', gender: 1, generation: 1, ...fields }
  payload.name = (payload.surname || '') + (payload.given_name || '')
  return api('POST', '/members', payload)
}
async function cleanup() {
  const list = await api('GET', '/members/with-spouses')
  const ids = (list || []).filter(m => /快测导|快测配/.test(String(m.name || ''))).map(m => m.id).sort((a, b) => b - a)
  for (const id of ids) { try { await api('DELETE', '/members/' + id) } catch (e) {} }
  // 兜底：删掉挂在测试成员名下的配偶记录（成员删除一般已一并删）
  const sps = await api('GET', '/spouses')
  for (const s of sps || []) {
    if (/快测导|快测配/.test(String(s.name || ''))) { try { await api('DELETE', '/spouses/' + s.id) } catch (e) {} }
  }
  return ids.length
}

const cleaned = await cleanup()
console.log('清理旧测试数据', cleaned, '个成员')

// ============ ① 从别的族谱备份导入 GEDCOM（标准 GEDCOM：FAM 用 @I..@ 引用双方） ============
// 修复前：6 人都在（含 3 位女性）但 spouses 一条都没有 → 世系图只有男性、配偶不显示。
const GEDCOM = `0 HEAD
1 SOUR 某家谱软件
1 GEDC
2 VERS 5.5.1
1 CHAR UTF-8
0 @I1@ INDI
1 NAME 快测导大 /李/
2 GIVN 快测导大
2 SURN 李
1 SEX M
1 BIRT
2 DATE 1900
1 DEAT
2 DATE 1970
1 FAMS @F1@
1 FAMS @F2@
0 @I2@ INDI
1 NAME 快测导妻 /王/
1 SEX F
1 FAMS @F1@
0 @I3@ INDI
1 NAME 快测导子 /李/
1 SEX M
1 FAMC @F1@
1 FAMS @F3@
0 @I4@ INDI
1 NAME 快测导媳 /陈/
1 SEX F
1 FAMS @F3@
0 @I5@ INDI
1 NAME 快测导孙 /李/
1 SEX M
1 FAMC @F3@
0 @I6@ INDI
1 NAME 快测导继 /赵/
1 SEX F
1 FAMS @F2@
0 @F1@ FAM
1 HUSB @I1@
1 WIFE @I2@
1 CHIL @I3@
0 @F2@ FAM
1 HUSB @I1@
1 WIFE @I6@
0 @F3@ FAM
1 HUSB @I3@
1 WIFE @I4@
1 CHIL @I5@
0 TRLR
`

const b = await chromium.launch({ executablePath: CHROME })
const ctx = await b.newContext({ viewport: { width: 1600, height: 1100 } })
await ctx.addInitScript(([t, u]) => {
  localStorage.setItem('token', t)
  localStorage.setItem('user', JSON.stringify(u))
  if (u && u.id) localStorage.setItem('zupu_sponsor_shown:u' + u.id, '1')
}, [login.token, login.user])
const page = await ctx.newPage()
const pageErrors = []
page.on('pageerror', e => pageErrors.push(String(e).slice(0, 300)))
async function closeSponsor() {
  for (let i = 0; i < 3; i++) {
    const dlg = page.locator('.el-dialog:visible')
    if (!(await dlg.count())) return
    const txt = await dlg.first().innerText().catch(() => '')
    if (!txt.includes('赞助作者') && !txt.includes('初始密码')) return
    if (txt.includes('初始密码')) {
      // GEDCOM 导入后的初始密码弹窗：点关闭
      await page.keyboard.press('Escape').catch(() => {})
      await page.waitForTimeout(200)
      const btn = page.locator('.el-dialog:visible .el-dialog__headerbtn')
      if (await btn.count()) await btn.first().click({ force: true }).catch(() => {})
      await page.waitForTimeout(200)
      continue
    }
    await page.keyboard.press('Escape').catch(() => {})
    await page.waitForTimeout(150)
  }
}

// —— 经备份页 UI 导入 GEDCOM ——
const gedFile = path.join(os.tmpdir(), 'e2e-other-gedcom.ged')
fs.writeFileSync(gedFile, GEDCOM, 'utf8')
await page.goto(BASE + '/backup', { waitUntil: 'networkidle' })
await page.waitForTimeout(800)
await closeSponsor()
await page.locator('input[type=file][accept=".ged,.txt"]').setInputFiles(gedFile)
const confirmBox = page.locator('.el-message-box:visible')
await confirmBox.waitFor({ timeout: 10000 })
await confirmBox.getByRole('button', { name: '确定导入' }).click()
await page.waitForFunction(() => Array.from(document.querySelectorAll('.el-message')).some(e => /导入成功|导入完成/.test(e.textContent || '')), null, { timeout: 20000 })
const importToast = (await page.locator('.el-message').allInnerTexts()).join(' | ')
ok(/新增 6 人/.test(importToast), `GEDCOM 导入提示：${importToast}`)
ok(/回填配偶 3 条/.test(importToast), `导入提示含回填配偶条数：${importToast}`)
await closeSponsor()

// 接口断言
let all = await api('GET', '/members/with-spouses')
const byName = Object.fromEntries((all || []).filter(m => /快测导/.test(m.name || '')).map(m => [m.name, m]))
ok(Object.keys(byName).length === 6, `导入 6 个成员（含 3 位女性），实际 ${Object.keys(byName).length}`)
ok(byName['王快测导妻'] && byName['王快测导妻'].gender === 2 && byName['陈快测导媳'] && byName['陈快测导媳'].gender === 2 && byName['赵快测导继'] && byName['赵快测导继'].gender === 2,
  '女性成员（王/陈/赵）都导进来了（gender=2）')
ok(byName['李快测导大'].generation === 1 && byName['李快测导子'].generation === 2 && byName['李快测导孙'].generation === 3,
  `世代按父母递推：1/2/3 世（实际 ${byName['李快测导大'].generation}/${byName['李快测导子'].generation}/${byName['李快测导孙'].generation}）`)
ok(byName['陈快测导媳'].generation === 2 && byName['王快测导妻'].generation === 1,
  `没有父母的配偶与配偶同世（陈=${byName['陈快测导媳'].generation} 应为 2，王=${byName['王快测导妻'].generation} 应为 1）`)
const spBig = byName['李快测导大'].spouses || []
ok(spBig.length === 2, `李快测导大（世系图成员）名下 2 位配偶（王 + 赵），实际 ${spBig.length}`)
ok(spBig.every(s => String(s.type || '') !== ''), `导入配偶名分不空（都是 ${spBig.map(s => s.type).join('/')}）——空名分会在世系图里被过滤掉`)
ok(spBig.some(s => s.name === '王快测导妻' && s.linked_member_id === byName['王快测导妻'].id) &&
  spBig.some(s => s.name === '赵快测导继' && s.linked_member_id === byName['赵快测导继'].id),
  '两位配偶都关联到对应成员（linked_member_id）')
const spSon = byName['李快测导子'].spouses || []
ok(spSon.length === 1 && spSon[0].name === '陈快测导媳' && spSon[0].linked_member_id === byName['陈快测导媳'].id, '李快测导子的配偶陈快测导媳已挂上并关联成员')
const allSp = await api('GET', '/spouses')
const spouseRows = (allSp || []).filter(s => (s.member_id === byName['李快测导大'].id || s.member_id === byName['李快测导子'].id))
ok(spouseRows.length === 3 && spouseRows.every(s => Number(s.sort_order) > 0), `spouses 表 3 条、婚次已编号（${spouseRows.map(s => s.sort_order).join(',')}）`)

// 世系图：李快测导大 节点下有 2 个配偶框（改前 0 个 → 只有男性、配偶不显示）
await page.goto(BASE + '/tree', { waitUntil: 'networkidle' })
await page.waitForTimeout(1200)
await closeSponsor()
await page.waitForSelector(`.node-group[data-mid="${byName['李快测导大'].id}"]`, { timeout: 15000 })
const treeNodes = await page.evaluate((id) => {
  const g = document.querySelector(`.node-group[data-mid="${id}"]`)
  if (!g) return null
  return [...g.querySelectorAll(':scope > g.node')].map(n => (n.textContent || '').replace(/\s+/g, ''))
}, byName['李快测导大'].id)
ok(Array.isArray(treeNodes) && treeNodes.length === 3, `宝塔式世系图：李快测导大 节点 = 本人 + 2 配偶框（实际 ${treeNodes && treeNodes.length} 个）`)
ok(treeNodes && treeNodes.some(t => t.includes('王快测导妻')) && treeNodes.some(t => t.includes('赵快测导继')), `世系图配偶框显示姓名：${(treeNodes || []).join(' / ')}`)
await page.screenshot({ path: path.join(SHOTS, 'gedcom-import-spouses-tree.png') })

// 成员详情：配偶栏两行
await page.goto(BASE + '/member/' + byName['李快测导大'].id, { waitUntil: 'networkidle' })
await page.waitForTimeout(1000)
await closeSponsor()
const detailSpouses = await page.locator('.spouse-item .spouse-name').allInnerTexts()
ok(detailSpouses.length === 2 && detailSpouses.includes('王快测导妻') && detailSpouses.includes('赵快测导继'),
  `成员详情配偶栏显示两位配偶（实际 ${detailSpouses.join('、') || '无'}）`)

// 重复导入：不重复建配偶
{
  await page.goto(BASE + '/backup', { waitUntil: 'networkidle' })
  await page.waitForTimeout(700); await closeSponsor()
  await page.locator('input[type=file][accept=".ged,.txt"]').setInputFiles(gedFile)
  const box2 = page.locator('.el-message-box:visible')
  await box2.waitFor({ timeout: 10000 })
  await box2.getByRole('button', { name: '确定导入' }).click()
  await page.waitForFunction(() => Array.from(document.querySelectorAll('.el-message')).some(e => /导入成功|导入完成/.test(e.textContent || '')), null, { timeout: 20000 })
  await closeSponsor()
  const allSp2 = await api('GET', '/spouses')
  const rows2 = (allSp2 || []).filter(s => s.member_id === byName['李快测导大'].id || s.member_id === byName['李快测导子'].id)
  ok(rows2.length === 3, `重复导入同一份 GEDCOM 不再新增配偶（仍 3 条，实际 ${rows2.length}）`)
}

// ============ ② 从已有成员选配偶（成员详情 → 添加配偶弹窗） ============
const A = await addMember({ surname: '李', given_name: '快测配甲', gender: 1, generation: 1 })
const B = await addMember({ surname: '王', given_name: '快测配乙', gender: 2, generation: 1 })

await page.goto(BASE + '/member/' + A.id, { waitUntil: 'networkidle' })
await page.waitForTimeout(800)
await closeSponsor()
await page.locator('.el-card button', { hasText: '添加配偶' }).first().click()
const dlg = page.locator('.el-dialog:visible').first()
await dlg.waitFor({ timeout: 8000 })
const sourceOptions = await dlg.locator('.spouse-source .el-radio').allInnerTexts()
ok(sourceOptions.includes('新录入配偶资料') && sourceOptions.includes('从已有成员选'), `添加配偶弹窗有「配偶来源」：${sourceOptions.join(' / ')}`)
await dlg.locator('.spouse-source .el-radio', { hasText: '从已有成员选' }).first().click()
await page.waitForTimeout(300)
const pickInput = dlg.locator('.pick-box input.el-select__input').first()
await pickInput.click()
await page.waitForTimeout(250)
await pickInput.fill('快测配乙')
await page.waitForTimeout(450)
const optionTexts = await page.locator('.el-select-dropdown__item:visible').allInnerTexts()
ok(optionTexts.some(t => t.includes('王快测配乙') && /第1世|快测配甲|之子|之女/.test(t)), `候选带重名标签（父名/世代/房支）：${optionTexts.slice(0, 3).join(' | ')}`)
await page.locator('.el-select-dropdown__item:visible', { hasText: '快测配乙' }).first().click()
await page.waitForTimeout(350)
const pickBoxText = await dlg.locator('.pick-box').innerText()
ok(pickBoxText.includes('已选：王快测配乙'), `选中后显示已选成员：${pickBoxText.split('\n').slice(0, 3).join(' / ')}`)
const pickLabels = await dlg.locator('.el-form-item__label').allInnerTexts()
ok(!pickLabels.includes('姓') && !pickLabels.includes('名') && !pickLabels.includes('出生') && !pickLabels.includes('卒年') && !pickLabels.includes('葬地'),
  `「从已有成员选」隐藏了姓/名/出生/卒年/葬地等个人资料字段（以成员档案为准）：${pickLabels.join(' / ')}`)
await page.screenshot({ path: path.join(SHOTS, 'spouse-pick-dialog.png') })
await dlg.getByRole('button', { name: '保存' }).click()
await page.waitForFunction(() => Array.from(document.querySelectorAll('.el-message')).some(e => /已保存/.test(e.textContent || '')), null, { timeout: 15000 })
await page.waitForTimeout(900)
await closeSponsor()

// 接口断言：A 名下一条 linked=B；B 名下没有多出重复 spouse；两边详情互链
const detA = await api('GET', `/members/${A.id}/detail`)
ok(detA.spouses.length === 1 && detA.spouses[0].linked_member_id === B.id && detA.spouses[0].partner_member_id === B.id && detA.spouses[0].partner_name === '王快测配乙',
  `A 配偶栏：${detA.spouses.map(s => `${s.partner_name || s.name}(linked=${s.linked_member_id})`).join(', ')}`)
const detB = await api('GET', `/members/${B.id}/detail`)
ok(detB.spouses.length === 1 && detB.spouses[0].partner_member_id === A.id && detB.spouses[0].partner_name === '李快测配甲',
  `B（被选成员）成员页配偶栏显示 A（partner=${detB.spouses[0] && detB.spouses[0].partner_member_id}），一人一页不破`)
const allSp3 = await api('GET', '/spouses')
const rowsA = (allSp3 || []).filter(s => s.member_id === A.id)
const rowsB = (allSp3 || []).filter(s => s.member_id === B.id)
ok(rowsA.length === 1 && rowsA[0].linked_member_id === B.id && rowsA[0].name === '王快测配乙', `A 名下 spouses：name=${rowsA[0] && rowsA[0].name} linked=${rowsA[0] && rowsA[0].linked_member_id}`)
ok(rowsB.length === 0, `被选成员 B 没有多出一条重复 spouse 记录（实际 ${rowsB.length} 条）`)

// 页面：A 配偶栏；点配偶名 →（有 partner_member_id）直达 B 成员页（一人一页）
ok((await page.locator('.spouse-item .spouse-name').allInnerTexts()).includes('王快测配乙'), '保存后 A 成员页配偶栏显示王快测配乙')
await page.locator('.spouse-item .spouse-name', { hasText: '王快测配乙' }).first().click()
await page.waitForTimeout(900)
ok(page.url().endsWith('/member/' + B.id), `点 A 的配偶名直达 B 成员页（一人一页）：${page.url()}`)
const bSpouseNames = await page.locator('.spouse-item .spouse-name').allInnerTexts()
ok(bSpouseNames.includes('李快测配甲'), `B 成员页配偶栏显示 A（双向互链）：${bSpouseNames.join('、')}`)
await page.screenshot({ path: path.join(SHOTS, 'spouse-pick-member-linked.png') })

// 配偶页：同一人既有配偶记录又有成员记录 → linked alert + 查看成员资料
const spouseIdA = rowsA[0].id
await page.goto(BASE + '/spouse/' + spouseIdA, { waitUntil: 'networkidle' })
await page.waitForTimeout(900)
await closeSponsor()
const linkedAlert = await page.locator('.linked-alert').innerText().catch(() => '')
ok(linkedAlert.includes('亦为族内成员') && linkedAlert.includes('王快测配乙'), `配偶页显示「亦为族内成员：王快测配乙」：${linkedAlert.slice(0, 40)}`)
await page.locator('.linked-alert button', { hasText: '查看成员资料' }).click()
await page.waitForTimeout(700)
ok(page.url().endsWith('/member/' + B.id), `配偶页「查看成员资料」直达 B 成员页：${page.url()}`)

// 旧路径不破：新录入配偶资料（不选已有成员）
const C = await addMember({ surname: '李', given_name: '快测配丙', gender: 1, generation: 1 })
await page.goto(BASE + '/member/' + C.id, { waitUntil: 'networkidle' })
await page.waitForTimeout(800)
await closeSponsor()
await page.locator('.el-card button', { hasText: '添加配偶' }).first().click()
const dlg2 = page.locator('.el-dialog:visible').first()
await dlg2.waitFor({ timeout: 8000 })
await dlg2.locator('input[placeholder="配偶姓氏"]').fill('王')
await dlg2.locator('input[placeholder="配偶名"]').fill('快测配外')
await dlg2.getByRole('button', { name: '保存' }).click()
await page.waitForTimeout(2500)
// 保存前校验（AI）可能弹确认框：有就点「确定无误，不做修改」
const problemBox = page.locator('.el-message-box:visible')
if (await problemBox.count()) {
  const pb = await problemBox.first().innerText().catch(() => '')
  if (/确定无误/.test(pb)) await problemBox.getByRole('button', { name: '确定无误，不做修改' }).click()
  await page.waitForTimeout(1200)
}
await page.waitForFunction(() => Array.from(document.querySelectorAll('.el-message')).some(e => /已保存|已提交审核/.test(e.textContent || '')), null, { timeout: 15000 }).catch(() => {})
await closeSponsor()
const allSp4 = await api('GET', '/spouses')
const rowsC = (allSp4 || []).filter(s => s.member_id === C.id)
ok(rowsC.length === 1 && rowsC[0].name === '王快测配外' && rowsC[0].type === '正配' && Number(rowsC[0].linked_member_id || 0) === 0,
  `旧「新录入配偶资料」仍可用：${rowsC.map(s => `${s.name}/${s.type}/linked=${s.linked_member_id}`).join(', ')}`)

// ============ ③ 女儿 + 选已有男性成员作配偶（入赘 / 招赘 / 普通出嫁）；入赘挂岳父仍正常 ============
const F = await addMember({ surname: '李', given_name: '快测配祖', gender: 1, generation: 5 })
const G = await addMember({ surname: '李', given_name: '快测配女', gender: 2, generation: 6, father_id: F.id })
const M = await addMember({ surname: '王', given_name: '快测配赘', gender: 1, generation: 1 })
await page.goto(BASE + '/member/' + G.id, { waitUntil: 'networkidle' })
await page.waitForTimeout(800)
await closeSponsor()
await page.locator('.el-card button', { hasText: '添加配偶' }).first().click()
const dlg3 = page.locator('.el-dialog:visible').first()
await dlg3.waitFor({ timeout: 8000 })
await dlg3.locator('.spouse-source .el-radio', { hasText: '从已有成员选' }).first().click()
await page.waitForTimeout(300)
const pick3 = dlg3.locator('.pick-box input.el-select__input').first()
await pick3.click(); await page.waitForTimeout(250)
await pick3.fill('快测配赘')
await page.waitForTimeout(450)
await page.locator('.el-select-dropdown__item:visible', { hasText: '快测配赘' }).first().click()
await page.waitForTimeout(350)
const silLabels = await dlg3.locator('.el-radio-group').last().locator('.el-radio-button').allInnerTexts()
ok(['普通出嫁', '入赘', '招赘', '嫖赘', '由聘子'].every(x => silLabels.includes(x)), `女儿选已有成员可设婚配类型：${silLabels.join(' / ')}`)
await dlg3.locator('.el-radio-button', { hasText: '入赘' }).first().click()
await page.waitForTimeout(200)
await page.screenshot({ path: path.join(SHOTS, 'spouse-pick-daughter-ruzhui.png') })
await dlg3.getByRole('button', { name: '保存' }).click()
await page.waitForFunction(() => Array.from(document.querySelectorAll('.el-message')).some(e => /已保存/.test(e.textContent || '')), null, { timeout: 15000 })
await page.waitForTimeout(900)
await closeSponsor()
const allSp5 = await api('GET', '/spouses')
const rowsG = (allSp5 || []).filter(s => s.member_id === G.id)
ok(rowsG.length === 1 && rowsG[0].name === '王快测配赘' && rowsG[0].linked_member_id === M.id && rowsG[0].type === '正配' && rowsG[0].son_in_law_type === '入赘',
  `女儿李快测配女选已有男性成员作配偶：name=${rowsG[0] && rowsG[0].name} linked=${rowsG[0] && rowsG[0].linked_member_id} type=${rowsG[0] && rowsG[0].type} 婚配=${rowsG[0] && rowsG[0].son_in_law_type}`)
const detG = await api('GET', `/members/${G.id}/detail`)
ok(detG.spouses.length === 1 && detG.spouses[0].son_in_law_type === '入赘', `女儿详情配偶栏带 入赘 标记（${detG.spouses[0] && detG.spouses[0].son_in_law_type}）`)
const gSpouseNames = await page.locator('.spouse-item .spouse-name').allInnerTexts()
ok(gSpouseNames.includes('王快测配赘'), `女儿成员页配偶栏显示 王快测配赘：${gSpouseNames.join('、')}`)

// 入赘挂岳父：所选成员标 clan_type=入赘（成员编辑那套，现有规则）+ 子女 → 世系图挂岳父
{
  const cur = await api('GET', '/members/' + M.id)
  cur.clan_type = '入赘'
  await api('PUT', '/members/' + M.id, cur)
}
const CH = await addMember({ surname: '王', given_name: '快测配赘子', gender: 1, generation: 7, father_id: M.id, mother_id: G.id })
await page.goto(BASE + '/tree', { waitUntil: 'networkidle' })
await page.waitForTimeout(1300)
await closeSponsor()
await page.waitForSelector(`.node-group[data-mid="${M.id}"]`, { timeout: 15000 })
const parentM = await page.locator(`.node-group[data-mid="${M.id}"]`).first().getAttribute('data-parent-mid').catch(() => null)
const parentCH = await page.locator(`.node-group[data-mid="${CH.id}"]`).first().getAttribute('data-parent-mid').catch(() => null)
ok(String(parentM) === String(F.id), `入赘挂岳父仍正常：王快测配赘挂在岳父 ${F.id} 下（data-parent-mid=${parentM}）`)
ok(String(parentCH) === String(M.id), `入赘者子女顺其线：王快测配赘子挂在父 ${M.id} 下（data-parent-mid=${parentCH}）`)
const markText = cleanText((await page.locator(`.node-mark[data-mid="${M.id}"][data-type="ruzhui"]`).allTextContents().catch(() => [])).join(''))
ok(markText.includes('入赘'), `世系图入赘标记：${markText || '（无）'}`)
await page.screenshot({ path: path.join(SHOTS, 'spouse-pick-ruzhui-hang.png') })

// ============ ④ 配偶详情页「编辑 → 关联成员」也能从已有成员选 ============
const D = await addMember({ surname: '李', given_name: '快测配丁', gender: 1, generation: 1 })
const E = await addMember({ surname: '王', given_name: '快测配戊', gender: 2, generation: 1 })
const spD = await api('POST', '/spouses', { member_id: D.id, surname: '某', given_name: '快测配外二', type: '正配' })
await page.goto(BASE + '/spouse/' + spD.id, { waitUntil: 'networkidle' })
await page.waitForTimeout(900)
await closeSponsor()
await page.locator('button', { hasText: '编辑' }).first().click()
const dlg4 = page.locator('.el-dialog:visible').first()
await dlg4.waitFor({ timeout: 8000 })
const linkPickInput = dlg4.locator('.link-pick input.el-select__input').first()
ok(await linkPickInput.count() === 1, '配偶详情编辑弹窗有「关联成员」选择框')
await linkPickInput.click(); await page.waitForTimeout(250)
await linkPickInput.fill('快测配戊')
await page.waitForTimeout(450)
await page.locator('.el-select-dropdown__item:visible', { hasText: '快测配戊' }).first().click()
await page.waitForTimeout(350)
await dlg4.getByRole('button', { name: '保存' }).click()
await page.waitForFunction(() => Array.from(document.querySelectorAll('.el-message')).some(e => /已保存/.test(e.textContent || '')), null, { timeout: 15000 })
await page.waitForTimeout(1200)
await closeSponsor()
const spD2 = await api('GET', '/spouses/' + spD.id)
ok(spD2.linked_member_id === E.id && spD2.name === '王快测配戊', `配偶详情关联已有成员后：name=${spD2.name} linked_member_id=${spD2.linked_member_id}（应为 ${E.id}）`)
const detD = await api('GET', `/members/${D.id}/detail`)
ok(detD.spouses.length === 1 && detD.spouses[0].partner_member_id === E.id, `所属成员 D 配偶栏指向 E（partner=${detD.spouses[0] && detD.spouses[0].partner_member_id}）`)
const alertD = await page.locator('.linked-alert').innerText().catch(() => '')
ok(alertD.includes('亦为族内成员') && alertD.includes('王快测配戊'), `配偶页刷新后显示已关联成员：${alertD.slice(0, 44)}`)

ok(pageErrors.length === 0, `浏览器无 JS 报错（${pageErrors.slice(0, 2).join(' | ') || '无'}）`)

const cleanedEnd = await cleanup()
console.log('清理测试成员', cleanedEnd, '个')
await b.close()
if (fail.length) { console.error(`\n❌ 失败 ${fail.length} 项`); process.exit(1) }
console.log('\n=== 全部通过 ===')
