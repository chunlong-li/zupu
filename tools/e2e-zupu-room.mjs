#!/usr/bin/env node
// 兼祧「子女按房挂载」真浏览器回归（测试库专用）
// 用法：BASE=http://127.0.0.1:19065 USER_NAME=e2eadmin PASS=xxxx node tools/e2e-zupu-room.mjs
// 覆盖：
//   ① 兼祧 3 房（FB/F1/F2）：C0=本房、C1=F1 房、C2/C2b=F2 房（原配/继配）
//      → 5 个世系视图里 FB 下 C 带 C0、F1 下 C 带 C1、F2 下 C 带 C2/C2b；每个孩子只出现一次；
//   ② 老数据（只填 lineage_side=生父/嗣父，无 lineage_adoption_id）→ 生父支/主嗣父房兼容；
//   ③ 单嗣父/普通出继/非兼祧 → 与改前一致；
//   ④ 录入 UI：成员详情「添加子女」弹窗按房列出（本房 + 嗣父房），选 F2 房保存 → lineage_adoption_id 落库；
//   ⑤ 传代树：每一房父亲下挂本房子嗣（副本节点），每个孩子只在对应房出现一次；
//   ⑥ /api/members/chuizhu 页数（PDF 页数口径）清理后回到基线。
const PW = process.env.PW || '/vol1/@appshare/dsh/tools/node_modules/playwright/index.mjs'
const CHROME = process.env.CHROME || '/vol1/@appshare/dsh/dsh_home/.cache/ms-playwright/chromium_headless_shell-1255/chrome-headless-shell-linux64/chrome-headless-shell'
const { chromium } = await import(PW)

const BASE = process.env.BASE || 'http://127.0.0.1:19065'
const USER = process.env.USER_NAME || 'e2eadmin'
const PASS = process.env.PASS || ''
if (!PASS) { console.error('缺少 PASS'); process.exit(1) }
const NEWPASS = process.env.NEWPASS || 'E2eAdopt@2026'

const fail = []
const ok = (cond, msg) => { console.log((cond ? '✅ ' : '❌ ') + msg); if (!cond) fail.push(msg) }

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
const nearestIdx = (points, target) => {
  if (!points.length || !target || target.x == null) return -1
  let best = -1, bd = Infinity
  points.forEach((p, i) => {
    if (p.x == null || p.y == null) return
    const d = Math.hypot(p.x - target.x, (p.y - target.y) * 0.3)
    if (d < bd) { bd = d; best = i }
  })
  return best
}

const pageCount = async () => (await api('GET', '/members/chuizhu')).total_pages
const baselinePages = await pageCount()
ok(baselinePages >= 0, '基线：谱书 total_pages=' + baselinePages)

// ── 造数据 ────────────────────────────────────────────────────────────────
const stamp = String(Date.now()).slice(-4)
const mk = (given, fatherId, gen, extra = {}) => api('POST', '/members', {
  surname: '李', given_name: given, gender: 1, father_id: fatherId || 0, generation: gen,
  rank: '', record_type: '内纪', ...extra
})
async function setAdoptions(memberId, list) {
  const cur = await api('GET', '/members/' + memberId)
  cur.adoptions = list.map((x, i) => ({ id: 0, member_id: memberId, father_id: x.fatherId, father_text: '', kind: '嗣父', note: '', sort_order: i, mother_id: 0 }))
  const saved = await api('PUT', '/members/' + memberId, cur)
  return saved.adoptions || (await api('GET', '/members/' + memberId)).adoptions || []
}

// 兼祧 3 房
const FB = await mk('测房父' + stamp, 0, 1)
const F1 = await mk('测房一' + stamp, 0, 1)
const F2 = await mk('测房二' + stamp, 0, 1)
const C = await mk('测房兼' + stamp, FB.id, 2)
const cAds = await setAdoptions(C.id, [{ fatherId: F1.id }, { fatherId: F2.id }])
const R1 = (cAds.find(a => Number(a.father_id) === F1.id) || {}).id
const R2 = (cAds.find(a => Number(a.father_id) === F2.id) || {}).id
const SP1 = await api('POST', '/spouses', { member_id: C.id, surname: '测', given_name: '房配甲' + stamp, type: '正配' })
const SP2 = await api('POST', '/spouses', { member_id: C.id, surname: '测', given_name: '房配乙' + stamp, type: '继配' })
const C0 = await mk('测本子' + stamp, C.id, 3, { lineage_side: '生父', lineage_adoption_id: 0, mother_spouse_id: SP1.id })
const C1 = await mk('测一子' + stamp, C.id, 3, { lineage_side: '嗣父', lineage_adoption_id: R1, mother_spouse_id: SP1.id })
const C2 = await mk('测二子' + stamp, C.id, 3, { lineage_side: '嗣父', lineage_adoption_id: R2, mother_spouse_id: SP1.id })
const C2b = await mk('测二子次' + stamp, C.id, 3, { lineage_side: '嗣父', lineage_adoption_id: R2, mother_spouse_id: SP2.id })

// 老数据 2 房（只有 lineage_side）
const LFB = await mk('测旧父' + stamp, 0, 1)
const LF1 = await mk('测旧一' + stamp, 0, 1)
const LF2 = await mk('测旧二' + stamp, 0, 1)
const LC = await mk('测旧兼' + stamp, LFB.id, 2)
const lcAds = await setAdoptions(LC.id, [{ fatherId: LF1.id }, { fatherId: LF2.id }])
const LR1 = (lcAds.find(a => Number(a.father_id) === LF1.id) || {}).id
const LR2 = (lcAds.find(a => Number(a.father_id) === LF2.id) || {}).id
const LB = await mk('测旧本' + stamp, LC.id, 3, { lineage_side: '生父' })
const LE = await mk('测旧嗣' + stamp, LC.id, 3, { lineage_side: '嗣父' })

// 单嗣父 / 非兼祧
const GS = await mk('测祖' + stamp, 0, 1)
const FS = await mk('测父二' + stamp, 0, 1)
const S = await mk('测单' + stamp, GS.id, 2)
await setAdoptions(S.id, [{ fatherId: FS.id }])
const S1 = await mk('测单子' + stamp, S.id, 3)
const NP = await mk('测常父' + stamp, 0, 1)
const NC = await mk('测常子' + stamp, NP.id, 2)

const ids = { FB: FB.id, F1: F1.id, F2: F2.id, C: C.id, C0: C0.id, C1: C1.id, C2: C2.id, C2b: C2b.id,
  LFB: LFB.id, LF1: LF1.id, LF2: LF2.id, LC: LC.id, LB: LB.id, LE: LE.id,
  GS: GS.id, FS: FS.id, S: S.id, S1: S1.id, NP: NP.id, NC: NC.id }
const names = { C: C.name, C0: C0.name, C1: C1.name, C2: C2.name, C2b: C2b.name, LC: LC.name, LE: LE.name, LB: LB.name, S: S.name, S1: S1.name }
console.log('造数据：' + JSON.stringify(ids) + ' rooms=' + R1 + ',' + R2)
ok(R1 > 0 && R2 > 0 && R1 !== R2, '接口：兼祧 C 两条嗣父关系都有 id（' + R1 + ',' + R2 + '）')

// ── 接口：lineage_adoption_id 落库/返回 ─────────────────────────────────────
{
  const c2 = await api('GET', '/members/' + C2.id)
  const c0 = await api('GET', '/members/' + C0.id)
  ok(c2.lineage_adoption_id === R2 && c2.lineage_side === '嗣父', '接口：C2 lineage_adoption_id=F2 房 id（' + c2.lineage_adoption_id + '）')
  ok(c0.lineage_adoption_id === 0 && c0.lineage_side === '生父', '接口：C0 本房 lineage_adoption_id=0')
  const le = await api('GET', '/members/' + LE.id)
  ok(le.lineage_adoption_id === 0 && le.lineage_side === '嗣父', '接口：老数据 LE 只有 lineage_side=嗣父（无房号）')
  const ws = await api('GET', '/members/with-spouses')
  const hit = ws.find(m => m.id === C2.id)
  ok(hit && hit.lineage_adoption_id === R2, '接口：/members/with-spouses 带 lineage_adoption_id')
}

// ── 录入 UI：成员详情「添加子女」弹窗按房列出 ──────────────────────────────
let UI_CHILD = null
{
  await page.goto(BASE + '/member/' + C.id, { waitUntil: 'networkidle' })
  await closePopups()
  await page.waitForTimeout(600)
  await page.getByRole('button', { name: '添加子女' }).click()
  await page.waitForTimeout(500)
  const dlg = page.locator('.el-dialog:visible').last()
  const radioTexts = await dlg.locator('.el-radio-button').allTextContents()
  console.log('  弹窗归属选项：' + JSON.stringify(radioTexts.map(s => s.trim())))
  ok(radioTexts.some(t => t.includes('本房') && t.includes(FB.name)), '弹窗：有「本房（生父 ' + FB.name + '）」选项')
  ok(radioTexts.some(t => t.includes('嗣父') && t.includes(F1.name)), '弹窗：有嗣父 F1 房选项（含 ' + F1.name + '）')
  ok(radioTexts.some(t => t.includes('嗣父') && t.includes(F2.name)), '弹窗：有嗣父 F2 房选项（含 ' + F2.name + '）')
  ok(!radioTexts.some(t => t.trim() === '生父线' || t.trim() === '嗣父线'), '弹窗：不再只有「生父线/嗣父线」两个旧选项')
  // 选 F2 房、填名、保存
  const f2Btn = dlg.locator('.el-radio-button').filter({ hasText: F2.name }).first()
  await f2Btn.click()
  await dlg.locator('input[placeholder="输入名"]').fill('测房弹' + stamp)
  await dlg.getByRole('button', { name: '保存' }).click()
  await page.waitForTimeout(1200)
  const all = await api('GET', '/members')
  UI_CHILD = all.find(m => m.given_name === '测房弹' + stamp) || null
  ok(!!UI_CHILD, '弹窗：保存后新子女已入库')
  ok(UI_CHILD && UI_CHILD.father_id === C.id && UI_CHILD.lineage_adoption_id === R2 && UI_CHILD.lineage_side === '嗣父',
    '弹窗：选 F2 房保存 → 写 lineage_adoption_id=' + R2 + '（实际 ' + (UI_CHILD && UI_CHILD.lineage_adoption_id) + '）')
  if (UI_CHILD) { ids.UI = UI_CHILD.id; names.UI = UI_CHILD.name }
}

// ── 5 个世系视图 ───────────────────────────────────────────────────────────
const VIEWS = [
  { key: 'tree', name: '宝塔式', route: '/tree' },
  { key: 'text', name: '纯文字', route: '/texttree' },
  { key: 'su', name: '苏式垂吊', route: '/sutree' },
  { key: 'susi', name: '苏式垂丝', route: '/susi' },
  { key: 'gen', name: '世代分层', route: '/gentree' }
]
async function openView(v) {
  await page.goto(BASE + v.route, { waitUntil: 'networkidle' })
  await closePopups()
  await page.waitForTimeout(900)
  if (v.key === 'text') {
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
}
async function collectView(v, idSet) {
  return page.evaluate(({ mode, ids }) => {
    const out = {}
    const bboxC = (el) => { try { const bb = el.getBBox(); return { x: bb.x + bb.width / 2, y: bb.y, w: bb.width, h: bb.height } } catch (e) { return null } }
    const nodeInfo = (id) => {
      const isGen = mode === 'gen'
      const sel = isGen ? `.p-node[data-real-mid="${id}"]`
        : mode === 'tree' ? `.node-group[data-mid="${id}"]`
          : mode === 'text' ? `g[data-mid="${id}"]`
            : `.s-node-group[data-mid="${id}"]`
      return [...document.querySelectorAll(sel)].map(el => {
        let pt = null
        if (mode === 'gen') {
          const c = el.querySelector('circle'); pt = c ? { x: +c.getAttribute('cx'), y: +c.getAttribute('cy') } : null
        } else if (mode === 'text') {
          const t = el.querySelector('text.nm'); pt = t ? { x: +t.getAttribute('x'), y: +t.getAttribute('y') } : null
        } else if (mode === 'tree') {
          const g = el.querySelector('.node'); const r = g && g.querySelector('rect, image'); const bb = r ? bboxC(r) : null
          pt = bb ? { x: bb.x, y: bb.y } : null
        } else {
          const g = el.querySelector('.s-node'); const r = g && g.querySelector('rect'); const bb = r ? bboxC(r) : null
          pt = bb ? { x: bb.x, y: bb.y } : null
        }
        return { copy: el.getAttribute('data-copy') === '1', x: pt ? pt.x : null, y: pt ? pt.y : null, nid: el.getAttribute('data-nid'), parentId: el.getAttribute('data-parent-id') }
      })
    }
    for (const [k, id] of Object.entries(ids)) out[k] = nodeInfo(id)
    return out
  }, { mode: v.key, ids: Object.fromEntries(Object.entries(idSet).map(([k, id]) => [k, id])) })
}

for (const v of VIEWS) {
  await openView(v)
  const data = await collectView(v, ids)
  console.log('\n== ' + v.name + ' ==')
  const cNodes = data.C
  ok(cNodes.length === 3, v.name + '：兼祧 C 共 3 份节点（生父 + 两位嗣父）')
  const near = {}
  for (const fk of ['FB', 'F1', 'F2']) near[fk] = nearestIdx(cNodes, data[fk][0])
  ok(new Set([near.FB, near.F1, near.F2]).size === 3, v.name + '：C 三份分别挂在 FB/F1/F2 下')
  ok(!cNodes[near.F1].copy && cNodes[near.FB].copy && cNodes[near.F2].copy, v.name + '：F1 是本人那份，FB/F2 是副本')
  // 每个孩子只出现一次，且挂在自己那一房的父亲那份下面
  const wantParent = { C0: near.FB, C1: near.F1, C2: near.F2, C2b: near.F2, UI: near.F2 }
  const parentSideOf = (k) => nearestIdx(cNodes, data[k][0])
  for (const k of Object.keys(wantParent)) {
    ok(data[k].length === 1, v.name + '：' + k + ' 只出现一次（不重复挂）')
    if (v.key !== 'text') {
      ok(parentSideOf(k) === wantParent[k],
        v.name + '：' + k + ' 挂在' + (wantParent[k] === near.FB ? ' FB（本房/生父房）' : wantParent[k] === near.F1 ? ' F1（主嗣父房）' : ' F2 房') + '那份下（' + parentSideOf(k) + ' vs ' + wantParent[k] + '）')
    }
  }
  ok(['C0','C1','C2','C2b','UI'].every(k => data[k][0].y > cNodes[near.F1].y + 0.5), v.name + '：5 个孩子都在 C 的下一行')
  if (v.key === 'text') {
    // 纯文字图节点带 data-parent-id（渲染时的真实父节点，不靠坐标猜）
    const cpId = { C: ids.C, bio: -ids.C, extra: -(ids.C * 100000 + 1000) }
    const wantP = { C0: cpId.bio, C1: cpId.C, C2: cpId.extra, C2b: cpId.extra, UI: cpId.extra }
    for (const k of Object.keys(wantP)) {
      ok(Number(data[k][0].parentId) === Number(wantP[k]), v.name + '：' + k + ' 的真实父节点 = ' + wantP[k] + '（实际 ' + data[k][0].parentId + '）')
    }
    ok(data.LE[0] && Number(data.LE[0].parentId) === Number(ids.LC), v.name + '：老数据 LE 真实父节点 = 主嗣父那份 LC')
    ok(data.LB[0] && Number(data.LB[0].parentId) === Number(-ids.LC), v.name + '：老数据 LB 真实父节点 = 生父支副本 -LC')
    ok(data.S1[0] && Number(data.S1[0].parentId) === Number(ids.S), v.name + '：单嗣父 S1 真实父节点 = S 本人那份')
    ok(data.NC[0] && Number(data.NC[0].parentId) === Number(ids.NP), v.name + '：非兼祧 NC 真实父节点 = NP')
  }
  // 老数据兼容：LE=嗣父 → 主嗣父 F1 那份；LB=生父 → 生父支
  const lC = data.LC
  const lNear = { LFB: nearestIdx(lC, data.LFB[0]), LF1: nearestIdx(lC, data.LF1[0]), LF2: nearestIdx(lC, data.LF2[0]) }
  ok(lC.length === 3 && new Set(Object.values(lNear)).size === 3, v.name + '：老数据兼祧 LC 三份分别挂 LF1/LFB/LF2')
  ok(data.LE.length === 1 && nearestIdx(lC, data.LE[0]) === lNear.LF1, v.name + '：老数据 LE（lineage_side=嗣父）→ 主嗣父 LF1 那份')
  ok(data.LB.length === 1 && nearestIdx(lC, data.LB[0]) === lNear.LFB, v.name + '：老数据 LB（lineage_side=生父）→ 生父支 LFB 那份')
  ok(![data.LE, data.LB].some(x => nearestIdx(lC, x[0]) === lNear.LF2), v.name + '：老数据 LF2 那份不带子嗣（不重复）')
  // 单嗣父 → 与改前一致（子嗣挂本人那份，FS 支）
  const sNear = { FS: nearestIdx(data.S, data.FS[0]), GS: nearestIdx(data.S, data.GS[0]) }
  ok(data.S.length === 2 && data.S1.length === 1 && nearestIdx(data.S, data.S1[0]) === sNear.FS,
    v.name + '：单嗣父 S 的子女 S1 仍挂本人那份（FS 支，与改前一致）')
  // 非兼祧普通家庭：孩子只 1 份
  ok(data.NC.length === 1 && nearestIdx(data.NP, data.NC[0]) === 0, v.name + '：非兼祧 NP 下 NC 只出现一次')
}

// ── 传代树：每一房父亲下都挂本房子嗣 ──────────────────────────────────────
async function openChuandai() {
  await page.goto(BASE + '/test-zupu', { waitUntil: 'networkidle' })
  await page.waitForTimeout(1600)
  await closePopups()
  const fr = await (await page.waitForSelector('.zupu-frame')).contentFrame()
  await fr.waitForFunction(() => typeof treeData !== 'undefined' && document.querySelectorAll('.node').length > 0, null, { timeout: 20000 })
  await page.waitForTimeout(700)
  return fr
}
{
  const fr = await openChuandai()
  const r = await fr.evaluate(({ ids, R2, LR2 }) => {
    const findNode = (id) => {
      let hit = null
      ;(function w(n){ if (hit || !n) return; if (n.id === id) { hit = n; return } (n.children||[]).forEach(w) })(treeData)
      return hit
    }
    const parentIdOf = (id) => {
      let hit = null
      ;(function w(n, p){ if (hit || !n) return; if (n.id === id) { hit = p ? p.id : null; return } (n.children||[]).forEach(c => w(c, n)) })(treeData, null)
      return hit
    }
    const domCount = (id) => document.querySelectorAll('.node[data-id="' + id + '"]').length
    const kidDomIds = (parentId) => {
      const p = findNode(parentId)
      return p ? (p.children || []).map(c => c.id) : []
    }
    const childId = (id) => ids[id]
    return {
      cNodes: ['m' + ids.C, 'm' + ids.C + '#out', 'm' + ids.C + '#f' + R2].map(id => ({ id, inTree: !!findNode(id), dom: domCount(id) })),
      c0Parent: parentIdOf('m' + ids.C0),
      c1Parent: parentIdOf('m' + ids.C1),
      c2Parent: parentIdOf('m' + ids.C2),
      c2bParent: parentIdOf('m' + ids.C2b),
      uiParent: parentIdOf('m' + ids.UI),
      leParent: parentIdOf('m' + ids.LE),
      lbParent: parentIdOf('m' + ids.LB),
      lcNodes: ['m' + ids.LC, 'm' + ids.LC + '#out', 'm' + ids.LC + '#f' + LR2].map(id => ({ id, inTree: !!findNode(id) })),
      sNodes: ['m' + ids.S, 'm' + ids.S + '#out'].filter(id => !!findNode(id)),
      s1Parent: parentIdOf('m' + ids.S1),
      nsParent: parentIdOf('m' + ids.NC),
      f1sons: (findNode('m' + ids.F1)?.adoptSons || []).map(x => x.label),
      f2sons: (findNode('m' + ids.F2)?.adoptSons || []).map(x => x.label),
      cChildIds: Object.keys(ids).length
    }
  }, { ids, R2, LR2 })
  ok(r.cNodes.every(x => x.inTree && x.dom === 1), '传代树：C 三份副本都在 DOM（mC / mC#out / mC#fF2）')
  ok(r.c0Parent === 'm' + ids.C + '#out', '传代树：C0（本房）挂在 FB 下 C 的生父支副本（' + r.c0Parent + '）')
  ok(r.c1Parent === 'm' + ids.C, '传代树：C1（F1 房）挂在主嗣父那份 C（' + r.c1Parent + '）')
  ok(r.c2Parent === 'm' + ids.C + '#f' + R2 && r.c2bParent === 'm' + ids.C + '#f' + R2, '传代树：C2/C2b（F2 房）挂在 F2 副本下')
  ok(r.uiParent === 'm' + ids.C + '#f' + R2, '传代树：弹窗新加的 F2 房子嗣也挂 F2 副本下')
  ok(r.lcNodes.every(x => x.inTree), '传代树：老数据兼祧 LC 三份副本都在')
  ok(r.leParent === 'm' + ids.LC, '传代树：老数据 LE（side=嗣父）→ 主嗣父那份（mLC）')
  ok(r.lbParent === 'm' + ids.LC + '#out', '传代树：老数据 LB（side=生父）→ 生父支副本')
  ok(r.sNodes.length === 2 && r.s1Parent === 'm' + ids.S, '传代树：单嗣父 S 两份，子女 S1 仍挂本人那份（与改前一致）')
  ok(r.nsParent === 'm' + ids.NP, '传代树：非兼祧 NP 下 NC 正常 1 份')
  ok(r.f1sons.some(t => t.includes(names.C)) && r.f2sons.some(t => t.includes(names.C)), '传代树：F1/F2 卡片仍列嗣子 C（兼祧）')
}

// ── 清理测试成员（子先删；先删 UI 新加的）──────────────────────────────────
for (const sp of [SP2, SP1]) { try { await api('DELETE', '/spouses/' + sp.id) } catch (e) { /* ignore */ } }
for (const m of [UI_CHILD, C2b, C2, C1, C0, C, FB, F1, F2, LB, LE, LC, LFB, LF1, LF2, NC, NP, S1, S, FS, GS]) {
  if (!m || !m.id) continue
  try { await api('DELETE', '/members/' + m.id) } catch (e) { /* ignore */ }
}
ok((await pageCount()) === baselinePages, '谱书：清理测试成员后 total_pages 回到基线 ' + baselinePages)
await b.close()
console.log(fail.length ? '\n=== 有失败项: ' + fail.length + ' ===' : '\n=== E2E 全部通过 ===')
process.exit(fail.length ? 1 : 0)
