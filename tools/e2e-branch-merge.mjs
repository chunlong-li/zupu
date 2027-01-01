#!/usr/bin/env node
// 同名房支合并（PR #15 摘取 + collect 两处房支字段补丁）真浏览器 + 接口验收：
//   1) 建两个同名房支（不同上级，模拟旧迁移多建）→ 页面「合并同名」→ 选目标 →
//      dry-run 预览 → 确认 → 合并成功、成员归到目标房支、源房支删除（无同名残留）；
//   2) 合并后 collect_submissions.branch_key（id:源 → id:目标）与
//      collect_relatives.owner_branch（源名 → 目标名）一并更新；
//   3) 子房支与目标下已有房支同名 → 预览标冲突、确认按钮禁用、接口执行 409 且不写库。
//
// 用法（先用测试库副本起一套实例，别指生产库）：
//   BASE=http://127.0.0.1:19931 USER_NAME=admin PASS=xxxx \
//   DB_FILE=/path/to/data/familytree.db node tools/e2e-branch-merge.mjs
import { chromium } from '/vol1/@appshare/dsh/tools/node_modules/playwright/index.mjs'
import { execFileSync } from 'node:child_process'

const CHROME = process.env.CHROME || '/vol1/@appshare/dsh/dsh_home/.cache/ms-playwright/chromium_headless_shell-1255/chrome-headless-shell-linux64/chrome-headless-shell'
const BASE = process.env.BASE || 'http://127.0.0.1:19931'
const USER = process.env.USER_NAME || 'admin'
const PASS = process.env.PASS || ''
const DB = process.env.DB_FILE || ''
if (!PASS) { console.error('缺少 PASS'); process.exit(1) }
if (!DB) { console.error('缺少 DB_FILE（用于核对 collect_submissions.branch_key / collect_relatives.owner_branch）'); process.exit(1) }

const fail = []
const ok = (cond, msg) => { console.log((cond ? '✅ ' : '❌ ') + msg); if (!cond) fail.push(msg) }
const stamp = Date.now().toString(36).slice(-6)

const login = await (await fetch(BASE + '/api/auth/login', {
  method: 'POST', headers: { 'Content-Type': 'application/json' },
  body: JSON.stringify({ username: USER, password: PASS })
})).json()
if (!login.token) { console.error('登录失败', JSON.stringify(login).slice(0, 200)); process.exit(1) }
const H = { Authorization: 'Bearer ' + login.token, 'Content-Type': 'application/json' }
async function api(method, p, body, expectStatus) {
  const r = await fetch(BASE + '/api' + p, { method, headers: H, body: body !== undefined ? JSON.stringify(body) : undefined })
  const d = await r.json().catch(() => ({}))
  if (expectStatus && r.status === expectStatus) return { status: r.status, data: d }
  if (!r.ok) throw new Error(`${method} ${p} → ${r.status()} ${JSON.stringify(d).slice(0, 200)}`)
  return d
}
const sql = (q, ...args) => {
  const py = `import sqlite3,sys,json
c=sqlite3.connect('file:'+sys.argv[1]+'?mode=ro',uri=True,timeout=10)
rows=c.execute(sys.argv[2],json.loads(sys.argv[3])).fetchall()
print(json.dumps(rows,ensure_ascii=False))`
  return JSON.parse(execFileSync('python3', ['-c', py, DB, q, JSON.stringify(args)], { encoding: 'utf8' }).trim() || '[]')
}

// ---------- 1) 造两个同名房支 + 成员 ----------
const name = `合房${stamp}`
const renamed = `合房改${stamp}` // 造「旧房支名」：提交后改名，验证 branch_key/owner_branch 也能跟着合并更新
const srcParent = await api('POST', '/branches', { name: `甲支${stamp}`, parent_id: 0, sort_order: 901 })
const tgtParent = await api('POST', '/branches', { name: `乙支${stamp}`, parent_id: 0, sort_order: 902 })
const source = await api('POST', '/branches', { name, subtitle: '源', parent_id: srcParent.id, sort_order: 1 })
const target = await api('POST', '/branches', { name, subtitle: '目标', parent_id: tgtParent.id, sort_order: 1 })
ok(source.id > 0 && target.id > 0 && source.id !== target.id, `建两个同名房支「${name}」：源 #${source.id} / 目标 #${target.id}`)
const mkMember = (given, branchId) => api('POST', '/members', {
  surname: '李', given_name: given, gender: 1, generation: 30, father_id: 0,
  branch_id: branchId, record_type: '内纪', clan_type: '本生'
})
const mSrc = await mkMember(`源甲${stamp}`, source.id)
const mTgt = await mkMember(`目标乙${stamp}`, target.id)
ok(mSrc.branch_id === source.id && mTgt.branch_id === target.id, '成员分别归入源/目标房支')

// 采集提交 + 亲属自述（用于验证 branch_key / owner_branch）
const tok = await api('POST', '/collect-tokens', { note: `房支合并 ${stamp}`, expires_days: 30, allow_append: false })
const subResp = await fetch(BASE + '/api/collect/' + tok.token + '/submit', {
  method: 'POST',
  headers: { 'Content-Type': 'application/json', 'X-Forwarded-For': '198.51.100.77' },
  body: JSON.stringify({
    surname: '李', given_name: `合采${stamp}`, gender: 1, generation: 30,
    father_name: `合父${stamp}`, branch_id: source.id, branch: source.name,
    relatives: [{ relation: '兄弟', name: `合采弟${stamp}` }]
  })
})
ok(subResp.ok, `采集提交成功（源房支 #${source.id}）`)
let subBefore = sql('SELECT branch_id, branch, branch_key FROM collect_submissions ORDER BY id DESC LIMIT 1')
let relBefore = sql('SELECT branch_id, branch, owner_branch FROM collect_relatives ORDER BY id DESC LIMIT 1')
ok(subBefore[0]?.[0] === source.id && subBefore[0]?.[2] === `id:${source.id}`,
  `合并前 collect_submissions：branch_id=${subBefore[0]?.[0]} branch_key=${subBefore[0]?.[2]}`)
ok(relBefore[0]?.[0] === source.id && relBefore[0]?.[2] === source.name,
  `合并前 collect_relatives：branch_id=${relBefore[0]?.[0]} owner_branch=${relBefore[0]?.[2]}`)
// 两个房支一起改名：采集表里的 branch / owner_branch 都还是旧名（房支改名不更新采集表），
// 合并时须把旧名也归一成目标房支的新名
await api('PUT', `/branches/${source.id}`, { name: renamed, subtitle: '源', parent_id: srcParent.id, sort_order: 1 })
await api('PUT', `/branches/${target.id}`, { name: renamed, subtitle: '目标', parent_id: tgtParent.id, sort_order: 1 })
const subStale = sql('SELECT branch_id, branch, branch_key FROM collect_submissions ORDER BY id DESC LIMIT 1')[0]
const relStale = sql('SELECT branch_id, branch, owner_branch FROM collect_relatives ORDER BY id DESC LIMIT 1')[0]
ok(subStale?.[0] === source.id && subStale?.[1] === name && subStale?.[2] === `id:${source.id}`,
  `改名后采集表仍是旧名（待合并更新）：branch=${subStale?.[1]} branch_key=${subStale?.[2]}`)
ok(relStale?.[0] === source.id && relStale?.[1] === name && relStale?.[2] === name,
  `改名后 collect_relatives 仍是旧名（待合并更新）：branch=${relStale?.[1]} owner_branch=${relStale?.[2]}`)

// ---------- 2) 真浏览器：合并同名 → 选目标 → dry-run 预览 → 确认 ----------
const b = await chromium.launch({ executablePath: CHROME })
const ctx = await b.newContext({ viewport: { width: 1600, height: 1100 } })
await ctx.addInitScript(([t, u]) => {
  localStorage.setItem('token', t)
  localStorage.setItem('user', JSON.stringify({ ...u, need_change_pw: false }))
  if (u && u.id) localStorage.setItem('zupu_sponsor_shown:u' + u.id, '1')
}, [login.token, login.user])
const page = await ctx.newPage()
const errs = []
page.on('pageerror', e => errs.push(String(e).slice(0, 200)))
page.on('console', m => { if (m.type() === 'error' && !/favicon|Failed to load resource/.test(m.text())) errs.push(m.text().slice(0, 200)) })
const wait = async (fn, timeout = 15000) => {
  const t0 = Date.now()
  while (Date.now() - t0 < timeout) { if (await fn()) return true; await new Promise(r => setTimeout(r, 120)) }
  return false
}
const dialogOf = (title) => page.locator('.el-dialog').filter({ hasText: title }).last()

await page.goto(BASE + '/branches', { waitUntil: 'networkidle' })
await page.waitForSelector('.el-table')
const srcRow = page.locator('.el-table tbody tr').filter({ hasText: renamed }).filter({ hasText: '源' }).first()
ok(await srcRow.count() > 0, '房支表出现源房支行')
await srcRow.getByRole('button', { name: '合并同名' }).click()
const dlg = dialogOf('合并同名房支')
await dlg.waitFor({ state: 'visible' })
ok(await dlg.locator('.el-select').count() === 1, '弹窗提供目标房支下拉（可改选）')
// 目标下拉标签含上级路径/人数/ID，且可选
await dlg.locator('.el-select').click()
await wait(async () => (await page.locator('.el-select-dropdown:visible .el-select-dropdown__item').count()) > 0, 8000)
const opts = await page.locator('.el-select-dropdown:visible .el-select-dropdown__item').allInnerTexts()
ok(opts.length >= 1 && opts[0].includes(`#${target.id}`) && opts[0].includes(`乙支${stamp}`),
  `目标可选且标签可区分（${opts[0] || ''}）`)
await page.locator('.el-select-dropdown:visible .el-select-dropdown__item').filter({ hasText: `#${target.id}` }).click()
const previewReady = await wait(async () => {
  const t = await dlg.locator('.merge-preview').innerText().catch(() => '')
  return t.includes('迁移成员 1 人') && t.includes('采集提交 1 条') && t.includes('采集亲属 1 条')
})
ok(previewReady, `dry-run 预览到位（成员 1、采集提交 1、采集亲属 1）`)
ok(!(await dlg.getByRole('button', { name: '确认合并' }).isDisabled()), '预览无冲突时「确认合并」可点')
await dlg.getByRole('button', { name: '确认合并' }).click()
const merged = await wait(async () => (await dialogOf('合并同名房支').count()) === 0 || !(await dialogOf('合并同名房支').isVisible()))
ok(merged, '点击确认后合并完成并关闭弹窗')
await wait(async () => (await page.locator('.el-table tbody tr').filter({ hasText: renamed }).filter({ hasText: '源' }).count()) === 0)
ok(await page.locator('.el-table tbody tr').filter({ hasText: renamed }).filter({ hasText: '源' }).count() === 0, '合并后源房支行从列表消失')
ok(await page.locator('.el-table tbody tr').filter({ hasText: renamed }).filter({ hasText: '目标' }).count() > 0, '目标房支仍在')

// ---------- 3) 合并结果：成员/房支/采集字段 ----------
const branchesAfter = await api('GET', '/branches')
ok(!branchesAfter.some(x => x.id === source.id), `源房支 #${source.id} 已删除`)
ok(branchesAfter.filter(x => x.name.trim() === renamed).length === 1,
  `同名房支仅剩目标一个（${branchesAfter.filter(x => x.name.trim() === renamed).map(x => '#' + x.id).join(',')}）`)
const membersAfter = await api('GET', '/members')
const srcMember = membersAfter.find(m => m.id === mSrc.id)
ok(srcMember && srcMember.branch_id === target.id && srcMember.branch === renamed,
  `源成员归到目标房支（branch_id=${srcMember?.branch_id}, branch=${srcMember?.branch}）`)
const subAfter = sql('SELECT branch_id, branch, branch_key FROM collect_submissions ORDER BY id DESC LIMIT 1')[0]
ok(subAfter?.[0] === target.id && subAfter?.[1] === renamed && subAfter?.[2] === `id:${target.id}`,
  `合并后 collect_submissions：branch_id=${subAfter?.[0]} branch=${subAfter?.[1]} branch_key=${subAfter?.[2]}`)
const relAfter = sql('SELECT branch_id, branch, owner_branch FROM collect_relatives ORDER BY id DESC LIMIT 1')[0]
ok(relAfter?.[0] === target.id && relAfter?.[1] === renamed && relAfter?.[2] === renamed,
  `合并后 collect_relatives：branch_id=${relAfter?.[0]} branch=${relAfter?.[1]} owner_branch=${relAfter?.[2]}`)

// ---------- 4) 冲突：子房支与目标下已有子房支同名 → 409 ----------
const cName = `冲房${stamp}`
const childName = `小房${stamp}`
const cParentA = await api('POST', '/branches', { name: `丙支${stamp}`, parent_id: 0, sort_order: 903 })
const cParentB = await api('POST', '/branches', { name: `丁支${stamp}`, parent_id: 0, sort_order: 904 })
const cSource = await api('POST', '/branches', { name: cName, subtitle: '源', parent_id: cParentA.id, sort_order: 1 })
const cTarget = await api('POST', '/branches', { name: cName, subtitle: '目标', parent_id: cParentB.id, sort_order: 1 })
await api('POST', '/branches', { name: childName, parent_id: cSource.id, sort_order: 1 })
await api('POST', '/branches', { name: childName, parent_id: cTarget.id, sort_order: 1 })
const conflict = await api('POST', `/branches/${cSource.id}/merge`, { target_id: cTarget.id, dry_run: false }, 409)
ok(conflict.status === 409 && String(conflict.data.error || '').includes(childName),
  `冲突执行返回 409 且提示子房支同名（${conflict.data.error || ''}）`)
const conflictPreview = await api('POST', `/branches/${cSource.id}/merge`, { target_id: cTarget.id, dry_run: true })
ok(conflictPreview.can_merge === false && (conflictPreview.conflicts || []).includes(childName),
  `冲突 dry-run 预览 can_merge=false、conflicts 含 ${childName}`)
const still = await api('GET', '/branches')
ok(still.some(x => x.id === cSource.id) && still.some(x => x.id === cTarget.id), '409 后源/目标房支都未被删除')
await page.reload({ waitUntil: 'networkidle' })
await page.waitForSelector('.el-table')
const cRow = page.locator('.el-table tbody tr').filter({ hasText: cName }).filter({ hasText: '源' }).first()
await cRow.getByRole('button', { name: '合并同名' }).click()
const cDlg = dialogOf('合并同名房支')
await cDlg.waitFor({ state: 'visible' })
await cDlg.locator('.el-select').click()
await page.locator('.el-select-dropdown:visible .el-select-dropdown__item').filter({ hasText: `#${cTarget.id}` }).click()
const conflictShown = await wait(async () => (await cDlg.innerText()).includes(`子房支与目标下已有房支同名（${childName}）`))
ok(conflictShown, '浏览器冲突预览显示同名子房支提示')
ok(await cDlg.getByRole('button', { name: '确认合并' }).isDisabled(), '冲突时「确认合并」按钮禁用')
await page.screenshot({ path: '/vol1/@appshare/dsh/buildtmp/branchmerge/branch-merge-conflict.png', fullPage: true }).catch(() => {})
await cDlg.getByRole('button', { name: '取消' }).click().catch(() => {})
ok(errs.length === 0, `页面无 JS 错误（${errs.slice(0, 2).join(' | ')}）`)

await b.close()
console.log(fail.length ? `\n${fail.length} 项失败` : '\n全部通过')
process.exit(fail.length ? 1 : 0)
