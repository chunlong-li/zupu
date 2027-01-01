#!/usr/bin/env node
// GitHub Issue #4 ② 入赘（赘婿）挂岳父：5 个世系图 + 牒记式/书页核对。
// 用法：BASE=http://127.0.0.1:19094 PASS=xxxx USER_NAME=e2e node tools/e2e-issue4-ruzhu.mjs
// 说明：只连测试/沙箱库；测试成员姓名含「快测赘」，开始/结束自动清理。
import { chromium } from '/vol1/@appshare/dsh/tools/node_modules/playwright/index.mjs'
import fs from 'node:fs'
import path from 'node:path'

const CHROME = process.env.CHROME || '/vol1/@appshare/dsh/dsh_home/.cache/ms-playwright/chromium_headless_shell-1255/chrome-headless-shell-linux64/chrome-headless-shell'
const BASE = process.env.BASE || 'http://127.0.0.1:19094'
const USER = process.env.USER_NAME || 'e2e'
const PASS = process.env.PASS || 'E2eIssue4@2026'
const SHOTS = process.env.SHOT_DIR || '/vol1/1000/开发/zupu/docs/screenshots'
fs.mkdirSync(SHOTS, { recursive: true })

const fail = []
const ok = (cond, msg) => { console.log((cond ? '✅ ' : '❌ ') + msg); if (!cond) fail.push(msg) }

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
async function cleanup() {
  const list = await api('GET', '/members/with-spouses')
  const ids = (list || []).filter(m => String(m.name || '').includes('快测赘')).map(m => m.id).sort((a, b) => b - a)
  for (const id of ids) { try { await api('DELETE', '/members/' + id) } catch (e) {} }
  return ids.length
}
const addMember = async (fields) => {
  const payload = { surname: '李', record_type: '内纪', clan_type: '本生', gender: 1, generation: 1, ...fields }
  payload.name = (payload.surname || '') + (payload.given_name || '')
  return api('POST', '/members', payload)
}

const cleaned = await cleanup()
console.log('清理旧测试成员', cleaned, '个')

// 造数据：G（岳父）→ F（妻）；M（入赘，无本谱生父，世代故意低）→ C（子女）→ C2（孙）
const G = await addMember({ surname: '李', given_name: '快测赘祖', generation: 5, gender: 1 })
const F = await addMember({ surname: '李', given_name: '快测赘女', generation: 6, gender: 2, father_id: G.id })
const M = await addMember({ surname: '王', given_name: '快测赘婿', generation: 1, gender: 1, clan_type: '入赘' })
const C = await addMember({ surname: '王', given_name: '快测赘子', generation: 2, gender: 1, father_id: M.id, mother_id: F.id, rank: '行一' })
const C2 = await addMember({ surname: '王', given_name: '快测赘孙', generation: 3, gender: 1, father_id: C.id, rank: '行一' })
// 招赘（不改姓）同样应挂女方线：M2 挂 G（岳父），子女 C3 顺 M2 线
const F2 = await addMember({ surname: '李', given_name: '快测赘女二', generation: 6, gender: 2, father_id: G.id })
const M2 = await addMember({ surname: '周', given_name: '快测赘招', generation: 1, gender: 1, clan_type: '招赘' })
const C3 = await addMember({ surname: '周', given_name: '快测赘招子', generation: 2, gender: 1, father_id: M2.id, mother_id: F2.id, rank: '行一' })
console.log('测试数据：', JSON.stringify({ G: G.id, F: F.id, M: M.id, C: C.id, C2: C2.id, F2: F2.id, M2: M2.id, C3: C3.id }))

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
  for (let i = 0; i < 2; i++) {
    const dlg = page.locator('.el-dialog:visible')
    if (!(await dlg.count())) return
    const txt = await dlg.first().innerText().catch(() => '')
    if (!txt.includes('赞助作者')) return
    await page.keyboard.press('Escape').catch(() => {})
    await page.waitForTimeout(150)
    const btn = page.locator('.el-dialog:visible .el-dialog__headerbtn')
    if (await btn.count()) await btn.first().click({ force: true }).catch(() => {})
    await page.waitForTimeout(150)
  }
}
const cleanText = s => String(s || '').replace(/\s+/g, '')
const box = async (sel) => {
  const loc = page.locator(sel).first()
  const bb = await loc.boundingBox().catch(() => null)
  return bb
}

const views = [
  {
    key: 'tree', label: '宝塔式', path: '/tree',
    nodeSel: id => `.node-group[data-mid="${id}"]`, parentAttr: 'data-parent-mid',
    mark: async () => cleanText((await page.locator(`.node-mark[data-mid="${M.id}"][data-type="ruzhui"]`).allTextContents().catch(() => [])).join(''))
  },
  {
    key: 'texttree', label: '纯文字连线', path: '/texttree',
    nodeSel: id => `.t-node[data-mid="${id}"]`, parentAttr: 'data-parent-id',
    mark: async () => cleanText(await page.locator(`.t-node[data-mid="${M.id}"]`).first().textContent().catch(() => ''))
  },
  {
    key: 'sutree', label: '苏式垂吊图', path: '/sutree',
    nodeSel: id => `.s-node-group[data-mid="${id}"]`, parentAttr: 'data-parent-mid',
    mark: async () => cleanText(await page.locator(`.annot-group[data-mid="${M.id}"]`).first().textContent().catch(() => ''))
  },
  {
    key: 'susi', label: '苏式垂丝图', path: '/susi',
    nodeSel: id => `.s-node-group[data-mid="${id}"]`, parentAttr: 'data-parent-mid',
    mark: async () => cleanText(await page.locator(`.annot-group[data-mid="${M.id}"]`).first().textContent().catch(() => ''))
  },
  {
    key: 'gentree', label: '世代分层图', path: '/gentree',
    nodeSel: id => `.p-node[data-real-mid="${id}"]`, parentAttr: 'data-parent-mid',
    mark: async () => cleanText(await page.locator(`.p-node[data-real-mid="${M.id}"] .p-mark`).first().textContent().catch(() => ''))
  }
]

try {
  for (const v of views) {
    console.log(`\n--- ${v.label} ${v.path} ---`)
    await page.goto(BASE + v.path, { waitUntil: 'networkidle' })
    await page.waitForTimeout(1500)
    await closeSponsor()
    try { await page.waitForSelector(v.nodeSel(M.id), { timeout: 15000 }) } catch (e) { /* 让断言给出明确失败 */ }
    await page.waitForTimeout(400)
    const mCount = await page.locator(v.nodeSel(M.id)).count()
    ok(mCount === 1, `${v.label}：入赘者只出现 1 个节点（实际 ${mCount}）`)
    const parentM = await page.locator(v.nodeSel(M.id)).first().getAttribute(v.parentAttr).catch(() => null)
    ok(String(parentM) === String(G.id), `${v.label}：入赘者挂在岳父 G(${G.id}) 下（${v.parentAttr}=${parentM}）`)
    const parentC = await page.locator(v.nodeSel(C.id)).first().getAttribute(v.parentAttr).catch(() => null)
    ok(String(parentC) === String(M.id), `${v.label}：子女挂在入赘者下（${v.parentAttr}=${parentC}）`)
    const parentC2 = await page.locator(v.nodeSel(C2.id)).first().getAttribute(v.parentAttr).catch(() => null)
    ok(String(parentC2) === String(C.id), `${v.label}：孙辈顺着这条线往下（${v.parentAttr}=${parentC2}）`)
    const mark = await v.mark()
    const markOk = v.key === 'gentree' ? mark.includes('赘') : (mark.includes('入赘') || mark.includes('入贅'))
    ok(markOk, `${v.label}：入赘标注存在（「${mark}」）`)
    // 招赘（不改姓）：同样挂女方线（岳父 G），关系标注写「招赘」
    const m2Count = await page.locator(v.nodeSel(M2.id)).count()
    ok(m2Count === 1, `${v.label}：招赘者只出现 1 个节点（实际 ${m2Count}）`)
    const parentM2 = await page.locator(v.nodeSel(M2.id)).first().getAttribute(v.parentAttr).catch(() => null)
    ok(String(parentM2) === String(G.id), `${v.label}：招赘者挂在岳父 G(${G.id}) 下（${v.parentAttr}=${parentM2}）`)
    const parentC3 = await page.locator(v.nodeSel(C3.id)).first().getAttribute(v.parentAttr).catch(() => null)
    ok(String(parentC3) === String(M2.id), `${v.label}：招赘子女挂在招赘者下（${v.parentAttr}=${parentC3}）`)
    {
      const sel = v.key === 'tree' ? `.node-mark[data-mid="${M2.id}"][data-type="ruzhui"]`
        : v.key === 'texttree' ? `.t-node[data-mid="${M2.id}"]`
          : v.key === 'gentree' ? `.p-node[data-real-mid="${M2.id}"] .p-mark`
            : `.annot-group[data-mid="${M2.id}"]`
      const m2mark = v.key === 'tree'
        ? cleanText((await page.locator(sel).allTextContents().catch(() => [])).join(''))
        : cleanText(await page.locator(sel).first().textContent().catch(() => ''))
      const ok2 = v.key === 'gentree' ? m2mark.includes('赘') : (m2mark.includes('招赘') || m2mark.includes('招贅'))
      ok(ok2, `${v.label}：招赘标注存在（「${m2mark.slice(0, 60)}」）`)
    }
    // 世代显示：入赘者与妻子同世（岳父+1），子女/孙辈顺排在下（只看 y 坐标）
    const bbG = await box(v.nodeSel(G.id))
    const bbM = await box(v.nodeSel(M.id))
    const bbC = await box(v.nodeSel(C.id))
    const bbC2 = await box(v.nodeSel(C2.id))
    ok(!!bbM && !!bbG && bbM.y > bbG.y, `${v.label}：入赘者显示在岳父下方（G.y=${bbG && bbG.y}，M.y=${bbM && bbM.y}）`)
    ok(!!bbC && !!bbM && bbC.y > bbM.y, `${v.label}：子女显示在入赘者下方（M.y=${bbM && bbM.y}，C.y=${bbC && bbC.y}）`)
    ok(!!bbC2 && !!bbC && bbC2.y > bbC.y, `${v.label}：孙辈继续在下（C.y=${bbC && bbC.y}，C2.y=${bbC2 && bbC2.y}）`)
    await page.screenshot({ path: path.join(SHOTS, `issue4-ruzhui-${v.key}.png`), fullPage: false })
  }

  // 牒记式（DiejiDemoView）：入赘者不再是始祖/开基祖；关系格仍是入赘；挂在岳父那一代
  console.log('\n--- 牒记式 /demo-dieji ---')
  await page.goto(BASE + '/demo-dieji', { waitUntil: 'networkidle' })
  await page.waitForTimeout(2500)
  await closeSponsor()
  // PR #13 书页窗口化：触发 beforeprint 展开全量（打印口径）再找条目
  await page.evaluate(() => window.dispatchEvent(new Event('beforeprint')))
  await page.waitForTimeout(900)
  const mCol = page.locator(`.person-col[data-person-key^="${M.id}|"]`).first()
  const gCol = page.locator(`.person-col[data-person-key^="${G.id}|"]`).first()
  ok(await mCol.count() > 0, '牒记式：入赘者有条目')
  if (await mCol.count()) {
    const rel = cleanText(await mCol.locator('.cell-rel').textContent().catch(() => ''))
    const detail = cleanText(await mCol.locator('.cell-detail').textContent().catch(() => ''))
    ok(rel.includes('入赘') && !rel.includes('始祖') && !rel.includes('开基祖'), `牒记式：入赘者关系格标「入赘」且不作始祖（实际「${rel}」）`)
    ok(detail.includes('入赘') && detail.includes('快测赘女'), `牒记式：资料格写明入赘某氏（妻某某）（实际「${detail.slice(0, 80)}」）`)
  }
  if (await gCol.count()) {
    const grel = cleanText(await gCol.locator('.cell-rel').textContent().catch(() => ''))
    ok(grel.includes('始祖'), `牒记式：岳父仍是主根「始祖」（实际「${grel}」）`)
  }
  // 世系图书页（嵌在牒记式里的 DiejiBookPages，需打开「五世一提」弹窗）：入赘者节点存在且带入赘标注
  await page.locator('button').filter({ hasText: '五世一提' }).first().click()
  await page.waitForSelector('.el-dialog:visible .bp-wrap', { timeout: 15000 })
  await page.waitForTimeout(800)
  const bpNode = page.locator(`.el-dialog:visible .bp-wrap [data-mid="${M.id}"]`).first()
  ok(await bpNode.count() > 0, '世系图书页（DiejiBookPages）：入赘者节点存在')
  if (await bpNode.count()) {
    const t = cleanText(await bpNode.textContent().catch(() => ''))
    ok(t.includes('入赘'), `世系图书页：入赘标注存在（实际「${t.slice(0, 60)}」）`)
  }
  await page.screenshot({ path: path.join(SHOTS, 'issue4-ruzhui-bookpage.png'), fullPage: false })
  await page.keyboard.press('Escape').catch(() => {})
  await page.waitForTimeout(300)
  await page.screenshot({ path: path.join(SHOTS, 'issue4-ruzhui-dieji.png'), fullPage: false })

  // 垂珠体（后端 ListChuiZhu）：至少保持「入赘者不作始祖/开基祖 + 有入赘标记」
  console.log('\n--- 垂珠体 /suzhu ---')
  await page.goto(BASE + '/suzhu', { waitUntil: 'networkidle' })
  await page.waitForTimeout(3500)
  await closeSponsor()
  const szText = cleanText(await page.locator('body').innerText().catch(() => ''))
  ok(szText.includes('入赘'), '垂珠体：入赘标记存在')
  // 与后端接口核对关系字：入赘者 rel 不出现始祖/开基祖（后端已有 ruzhui 规则）
  const chui = await api('GET', '/members/chuizhu')
  let mRel = '', foundM = false
  for (const pg of (chui.pages || [])) for (const gen of (pg.generations || [])) for (const m of (gen.members || [])) {
    if (Number(m.id) === Number(M.id)) { foundM = true; mRel = String(m.rel || '') }
  }
  ok(foundM, '垂珠体接口仍包含入赘者')
  ok(foundM && !mRel.includes('始祖') && !mRel.includes('开基祖'), `垂珠体：入赘者不作始祖/开基祖（rel=「${mRel}」）`)
  await page.screenshot({ path: path.join(SHOTS, 'issue4-ruzhui-suzhu.png'), fullPage: false })

  // 库内数据不变：不能让显示层把 generation 写回库
  const dbM = await api('GET', '/members/' + M.id)
  const dbC = await api('GET', '/members/' + C.id)
  const dbC2 = await api('GET', '/members/' + C2.id)
  ok(Number(dbM.generation) === 1, `库中入赘者 generation 未被显示层改动（=${dbM.generation}）`)
  ok(Number(dbC.generation) === 2 && Number(dbC2.generation) === 3, `库中子女/孙辈 generation 未被显示层改动（=${dbC.generation}/${dbC2.generation}）`)
  ok(pageErrors.length === 0, '无 JS 页面错误' + (pageErrors.length ? '：' + pageErrors.slice(0, 3).join(' | ') : ''))
} finally {
  try { await cleanup() } catch (e) {}
  await b.close()
}

if (fail.length) { console.error(`\n❌ ${fail.length} 项失败：\n - ` + fail.join('\n - ')); process.exit(1) }
console.log('\n=== 全部通过 ===')
