#!/usr/bin/env node
// 兼祧「每位嗣父下都挂出人」真浏览器回归（测试库专用）
// 用法：
//   BASE=http://127.0.0.1:19063 USER_NAME=e2eadmin PASS=xxxx node tools/e2e-zupu-jiantiao.mjs
// 覆盖：
//   ① 兼祧 C（生父 FB、嗣父 F1/F2）：宝塔/纯文字/垂吊/垂丝/世代分层 5 个视图里
//      FB、F1、F2 三支各能看到 C（同一个人的 3 个节点），且有子嗣的那份接在 F1 下；
//      两份「入继兼」各用自己的关系同色，出继与 F1 同色 → 可看出是同一人/同一次过继；
//   ② 单嗣父 S（普通出继）：仍只有 2 份（生父出继副本 + 承嗣父本人），标注不带「兼」；
//   ③ 兼祧子嗣按房线分挂（2026-12-26）：嗣父线 D/D2 挂 C 本人那份（F1 支）、生父线 E/E2 挂生父支
//      那份（FB 支）、F2 那份不带子嗣；每个孩子只出现一次（不重复）；老数据（无归属）归生父支；
//      单嗣父 S 的子女仍跟本人那份（与改前一致）；兼祧 + 原配/继配母亲分组混排；
//   ④ 嗣祖 / 兼祧嗣孙：本人仍跟生父只标「嗣孙」，传代树里每位嗣祖卡片都列「嗣孙 Z」；
//   ⑤ 兼承本房（嗣父=生父本人，如库中 143 口径）：本人不搬走，生父支标「入继兼」，
//      另一房（叔房）挂一份叶副本；
//   ⑥ 传代树：F1/F2 卡片都列「嗣子 C（兼祧）」，C 本人节点仍只在生父 FB 下；
//   ⑦ /api/members/chuizhu 的 total_pages（谱书/PDF 页数口径）全程不变。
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
const waitUntil = async (fn, ms = 12000, step = 200) => {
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

const pageCount = async () => (await api('GET', '/members/chuizhu')).total_pages
const baselinePages = await pageCount()
ok(baselinePages >= 0, '基线：谱书 total_pages=' + baselinePages)

// ── 造数据（全部放在第 1~3 世，保证各视图首屏/可滚动区域可见）──────────────
const stamp = String(Date.now()).slice(-3)
const mk = (given, fatherId, gen, extra = {}) => api('POST', '/members', {
  surname: '李', given_name: given, gender: 1, father_id: fatherId || 0, generation: gen,
  rank: '', record_type: '内纪', ...extra
})
const FB = await mk('测父' + stamp, 0, 1)
const F1 = await mk('测一' + stamp, 0, 1)
const F2 = await mk('测二' + stamp, 0, 1)
const C = await mk('测兼' + stamp, FB.id, 2)
{
  const cur = await api('GET', '/members/' + C.id)
  cur.adoptions = [
    { id: 0, member_id: C.id, father_id: F1.id, father_text: '', kind: '嗣父', note: '', sort_order: 0, mother_id: 0 },
    { id: 0, member_id: C.id, father_id: F2.id, father_text: '', kind: '嗣父', note: '', sort_order: 1, mother_id: 0 }
  ]
  await api('PUT', '/members/' + C.id, cur)
}
// 兼祧者 C 的两位配偶（原配 / 继配）→ 后续「兼祧 + 母亲分组」混合场景
const SP1 = await api('POST', '/spouses', { member_id: C.id, surname: '测', given_name: '配甲' + stamp, type: '正配' })
const SP2 = await api('POST', '/spouses', { member_id: C.id, surname: '测', given_name: '配乙' + stamp, type: '继配' })
// C 的 4 个孩子：嗣父线 2（正配/继配各一）+ 生父线 2（正配/继配各一）
const D = await mk('测线' + stamp, C.id, 3, { lineage_side: '嗣父', mother_spouse_id: SP1.id })
const D2 = await mk('测线二' + stamp, C.id, 3, { lineage_side: '嗣父', mother_spouse_id: SP2.id })
const E = await mk('测生' + stamp, C.id, 3, { lineage_side: '生父', mother_spouse_id: SP1.id })
const E2 = await mk('测生二' + stamp, C.id, 3, { lineage_side: '生父', mother_spouse_id: SP2.id })

// 老数据（兼祧但子女都没填 lineage_side）：应全归生父支那份，不丢人、不重复
const FB0 = await mk('测旧父' + stamp, 0, 1)
const F10 = await mk('测旧一' + stamp, 0, 1)
const F20 = await mk('测旧二' + stamp, 0, 1)
const C0 = await mk('测旧兼' + stamp, FB0.id, 2)
{
  const cur = await api('GET', '/members/' + C0.id)
  cur.adoptions = [
    { id: 0, member_id: C0.id, father_id: F10.id, father_text: '', kind: '嗣父', note: '', sort_order: 0, mother_id: 0 },
    { id: 0, member_id: C0.id, father_id: F20.id, father_text: '', kind: '嗣父', note: '', sort_order: 1, mother_id: 0 }
  ]
  await api('PUT', '/members/' + C0.id, cur)
}
const E0 = await mk('测旧子' + stamp, C0.id, 3)

// 普通单嗣父（对照：与改前一致）
const GS = await mk('测祖' + stamp, 0, 1)
const FS = await mk('测父二' + stamp, 0, 1)
const S = await mk('测单' + stamp, GS.id, 2)
{
  const cur = await api('GET', '/members/' + S.id)
  cur.adoptions = [{ id: 0, member_id: S.id, father_id: FS.id, father_text: '', kind: '嗣父', note: '', sort_order: 0, mother_id: 0 }]
  await api('PUT', '/members/' + S.id, cur)
}
const S1 = await mk('测单子' + stamp, S.id, 3)

// 兼承本房（嗣父=生父本人 + 叔房）
const HB = await mk('测本父' + stamp, 0, 1)
const H2 = await mk('测本叔' + stamp, 0, 1)
const H = await mk('测本' + stamp, HB.id, 2)
{
  const cur = await api('GET', '/members/' + H.id)
  cur.adoptions = [
    { id: 0, member_id: H.id, father_id: HB.id, father_text: '', kind: '嗣父', note: '', sort_order: 0, mother_id: 0 },
    { id: 0, member_id: H.id, father_id: H2.id, father_text: '', kind: '嗣父', note: '', sort_order: 1, mother_id: 0 }
  ]
  await api('PUT', '/members/' + H.id, cur)
}

// 嗣祖（兼祧嗣孙：两位嗣祖）
const PZ = await mk('测孙父' + stamp, 0, 2)
const G1 = await mk('测太' + stamp, 0, 1)
const G2 = await mk('测太二' + stamp, 0, 1)
const Z = await mk('测孙' + stamp, PZ.id, 3)
{
  const cur = await api('GET', '/members/' + Z.id)
  cur.adoptions = [
    { id: 0, member_id: Z.id, father_id: G1.id, father_text: '', kind: '嗣祖', note: '', sort_order: 0, mother_id: 0 },
    { id: 0, member_id: Z.id, father_id: G2.id, father_text: '', kind: '嗣祖', note: '', sort_order: 1, mother_id: 0 }
  ]
  await api('PUT', '/members/' + Z.id, cur)
}

const ids = { FB: FB.id, F1: F1.id, F2: F2.id, C: C.id, D: D.id, D2: D2.id, E: E.id, E2: E2.id,
  FB0: FB0.id, F10: F10.id, F20: F20.id, C0: C0.id, E0: E0.id,
  GS: GS.id, FS: FS.id, S: S.id, S1: S1.id, HB: HB.id, H2: H2.id, H: H.id, PZ: PZ.id, G1: G1.id, G2: G2.id, Z: Z.id }
const names = { C: C.name, S: S.name, H: H.name, Z: Z.name }
let C_ROOM_F2 = 0
console.log('造数据：' + JSON.stringify(ids))
{
  const c2 = await api('GET', '/members/' + C.id)
  ok((c2.adoptions || []).length === 2 && c2.adopt_father_id === F1.id, '接口：C 有 2 条嗣父，adopt_father_id=F1（主关系不变）')
  C_ROOM_F2 = (c2.adoptions.find(a => Number(a.father_id) === F2.id) || {}).id
  const h2 = await api('GET', '/members/' + H.id)
  ok((h2.adoptions || []).length === 2 && h2.adopt_father_id === HB.id, '接口：H 兼承本房，adopt_father_id=生父 HB')
  const z2 = await api('GET', '/members/' + Z.id)
  ok((z2.adoptions || []).length === 2 && z2.adoptions.every(a => a.kind === '嗣祖'), '接口：Z 有 2 条嗣祖（兼祧嗣孙）')
}

// ── 兼祧子女 lineage_side 分线 + 母亲分组口径（各视图共用的 util）──────────
{
  await page.goto(BASE + '/tree', { waitUntil: 'networkidle' })
  const cApi = await api('GET', '/members/' + C.id)
  const dApi = await api('GET', '/members/' + D.id)
  const eApi = await api('GET', '/members/' + E.id)
  const d2Api = await api('GET', '/members/' + D2.id)
  const e2Api = await api('GET', '/members/' + E2.id)
  // 母亲分组要用「带配偶」的成员口径（各世系视图走 /members/with-spouses）
  const withSp = await api('GET', '/members/with-spouses')
  const byMid = new Map(withSp.map(m => [m.id, m]))
  const cFull = byMid.get(C.id)
  const li = await page.evaluate(async ({ father, kids }) => {
    try {
      const mod = await import('/src/utils/spouseGroups.js')
      const groups = mod.groupChildrenByMother(kids, father, { infer: false })
      return {
        active: mod.lineSplitActive(kids, father),
        lines: groups.map(g => g.line || ''),
        n: groups.length,
        sizes: groups.map(g => g.children.length),
        sis: groups.map(g => g.si)
      }
    } catch (e) {
      return { skipped: true }   // 构建版（非 vite dev）没有 /src 模块
    }
  }, { father: cFull, kids: [byMid.get(D.id), byMid.get(D2.id), byMid.get(E.id), byMid.get(E2.id)] })
  if (li.skipped) {
    console.log('  （构建版无法动态 import /src，跳过分线 util 检查；分线逻辑未改动）')
  } else {
    ok(li.active && li.lines.includes('生父') && li.lines.includes('嗣父'),
      '兼祧 + lineage_side 分线仍生效（' + JSON.stringify(li) + '）')
    ok(li.n === 4 && li.sizes.every(x => x === 1),
      '兼祧 + 原配/继配母亲分组：生父/嗣父两条线 × 两位配偶 = 4 组、每组 1 子（' + JSON.stringify(li) + '）')
  }
  ok(cApi.adoptions && cApi.adoptions.length === 2 && dApi.lineage_side === '嗣父' && eApi.lineage_side === '生父'
    && d2Api.lineage_side === '嗣父' && e2Api.lineage_side === '生父',
    '接口：子女 lineage_side 已落库（嗣父/生父两线）')
}

// ── 各视图 DOM 读取 ────────────────────────────────────────────────────────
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
    // 纯文字图只渲染可视区：缩到 0.4 倍并滚到最右（新造的第 1 世根在末尾），保证测试成员都进屏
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
async function collectView(v) {
  return page.evaluate(({ mode, ids }) => {
    const out = {}
    const bboxC = (el) => {
      try { const bb = el.getBBox(); return { x: bb.x + bb.width / 2, y: bb.y, w: bb.width, h: bb.height } } catch (e) { return null }
    }
    const nodeInfo = (id) => {
      const isGen = mode === 'gen'
      const sel = isGen ? `.p-node[data-real-mid="${id}"]`
        : mode === 'tree' ? `.node-group[data-mid="${id}"]`
          : mode === 'text' ? `g[data-mid="${id}"]`
            : `.s-node-group[data-mid="${id}"]`
      const els = [...document.querySelectorAll(sel)]
      return els.map(el => {
        let pt = null
        if (mode === 'gen') {
          const c = el.querySelector('circle')
          pt = c ? { x: +c.getAttribute('cx'), y: +c.getAttribute('cy') } : null
        } else if (mode === 'text') {
          const t = el.querySelector('text.nm')
          pt = t ? { x: +t.getAttribute('x'), y: +t.getAttribute('y') } : null
        } else if (mode === 'tree') {
          const g = el.querySelector('.node')
          const r = g && g.querySelector('rect, image')
          const bb = r ? bboxC(r) : null
          pt = bb ? { x: bb.x, y: bb.y } : null
        } else {
          const g = el.querySelector('.s-node')
          const r = g && g.querySelector('rect')
          const bb = r ? bboxC(r) : null
          pt = bb ? { x: bb.x, y: bb.y } : null
        }
        return {
          copy: el.getAttribute('data-copy') === '1',
          x: pt ? pt.x : null,
          y: pt ? pt.y : null,
          text: (el.textContent || '').replace(/\s+/g, '')
        }
      })
    }
    const marksAndDots = (id) => {
      if (mode === 'tree') {
        // 文字逐字一个 <text>：按 copy|type|rel|fill 合并成一条标注
        const texts = [...document.querySelectorAll(`.node-mark[data-mid="${id}"]`)]
        const mp = new Map()
        texts.sort((a, b) => (a.compareDocumentPosition(b) & Node.DOCUMENT_POSITION_FOLLOWING) ? -1 : 1)
        for (const t of texts) {
          const k = [t.getAttribute('data-copy'), t.getAttribute('data-type'), t.getAttribute('data-rel') || '', t.getAttribute('fill') || ''].join('|')
          if (!mp.has(k)) mp.set(k, { copy: t.getAttribute('data-copy') === '1', type: t.getAttribute('data-type') || '', rel: t.getAttribute('data-rel') || '', color: t.getAttribute('fill') || '', text: '' })
          mp.get(k).text += t.textContent
        }
        const dots = [...document.querySelectorAll(`.adopt-dot[data-mid="${id}"]`)].map(c => ({
          copy: c.getAttribute('data-copy') === '1', rel: c.getAttribute('data-rel') || '', color: c.getAttribute('fill') || ''
        }))
        return { marks: [...mp.values()], dots }
      }
      if (mode === 'text') {
        const marks = [], dots = []
        for (const g of document.querySelectorAll(`g[data-mid="${id}"]`)) {
          const copy = g.getAttribute('data-copy') === '1'
          const ts = [...g.querySelectorAll('.mark-col text')]
          if (ts.length) marks.push({ copy, type: '', rel: '', color: ts[0].getAttribute('fill') || '', text: ts.map(t => t.textContent).join('') })
          for (const c of g.querySelectorAll('.adopt-dot')) dots.push({ copy, rel: c.getAttribute('data-rel') || '', color: c.getAttribute('fill') || '' })
        }
        return { marks, dots }
      }
      if (mode === 'su' || mode === 'susi') {
        const marks = [], dots = []
        for (const g of document.querySelectorAll(`.annot-group[data-mid="${id}"]`)) {
          const copy = g.getAttribute('data-copy') === '1'
          const span = g.querySelector('text tspan')
          const txt = [...g.querySelectorAll('text tspan')].map(t => t.textContent).join('')
          if (txt) marks.push({ copy, type: '', rel: '', color: span ? (span.getAttribute('fill') || '') : '', text: txt })
          for (const c of g.querySelectorAll('.adopt-dot')) dots.push({ copy, rel: c.getAttribute('data-rel') || '', color: c.getAttribute('fill') || '' })
        }
        return { marks, dots }
      }
      // gen
      const marks = [], dots = []
      for (const g of document.querySelectorAll(`.p-node[data-real-mid="${id}"]`)) {
        const copy = g.getAttribute('data-copy') === '1'
        const m = g.querySelector('.p-mark')
        if (m) marks.push({ copy, type: '', rel: '', color: m.getAttribute('fill') || '', text: m.textContent.trim() })
        for (const c of g.querySelectorAll('.adopt-dot')) dots.push({ copy, rel: c.getAttribute('data-rel') || '', color: c.getAttribute('fill') || '' })
      }
      return { marks, dots }
    }
    for (const [k, id] of Object.entries(ids)) {
      const nodes = nodeInfo(id)
      const md = marksAndDots(id)
      out[k] = { nodes, marks: md.marks, dots: md.dots }
    }
    return out
  }, { mode: v.key, ids })
}

function nearestIdx(points, target) {
  if (!points.length || !target || target.x == null) return -1
  let best = -1, bd = Infinity
  points.forEach((p, i) => {
    if (p.x == null || p.y == null) return
    const d = Math.hypot(p.x - target.x, (p.y - target.y) * 0.3)
    if (d < bd) { bd = d; best = i }
  })
  return best
}
const relField = (m, row, C) => {
  const key = `${C}|${row}|嗣父|`
  return key
}

// ── 逐视图断言 ─────────────────────────────────────────────────────────────
for (const v of VIEWS) {
  await openView(v)
  const data = await collectView(v)
  console.log('\n== ' + v.name + ' ==')
  const cNode = data.C
  const nC = cNode.nodes.length
  ok(nC === 3, v.name + '：C 共 3 份节点（生父 + 两位嗣父）')
  ok(cNode.nodes.every(n => (n.text || '').includes(names.C)), v.name + '：3 份节点都是同一人（姓名=' + names.C + '）')
  // 每份最近的父节点：F1 应为「带子嗣本人」（copy=false），FB/F2 为叶副本（copy=true）
  const near = {}
  for (const fk of ['FB', 'F1', 'F2']) near[fk] = nearestIdx(cNode.nodes, data[fk].nodes[0])
  ok(near.F1 >= 0 && near.FB >= 0 && near.F2 >= 0, v.name + '：FB/F1/F2 三支都能定位到 C 的节点')
  ok(new Set([near.FB, near.F1, near.F2]).size === 3, v.name + '：三份 C 分别挂在三位父亲下（不是同一份）')
  ok(!cNode.nodes[near.F1].copy && cNode.nodes[near.FB].copy && cNode.nodes[near.F2].copy,
    v.name + '：本人（带子嗣）仍挂首位嗣父 F1；生父支与 F2 支为叶副本')
  // ── 子嗣按房线分挂（2026-12-26 属主定）：生父线 → 生父支那份（FB 支）；嗣父线 → 本人那份（F1 支）；
  //    F2 那份不带子嗣；每个孩子只出现一次（不重复挂，人数/页数不变）。
  for (const ck of ['D', 'D2', 'E', 'E2']) {
    ok(data[ck].nodes.length === 1, v.name + '：' + ck + ' 只出现一次（不重复挂）')
  }
  const sideOf = (k) => nearestIdx(cNode.nodes, data[k].nodes[0])
  ok(['D', 'D2'].every(k => sideOf(k) === near.F1),
    v.name + '：嗣父线子女 D/D2 挂 F1 那份（本人，' + ['D', 'D2'].map(sideOf).join(',') + ' vs F1=' + near.F1 + '）')
  ok(['E', 'E2'].every(k => sideOf(k) === near.FB),
    v.name + '：生父线子女 E/E2 挂 FB 那份（出继副本，' + ['E', 'E2'].map(sideOf).join(',') + ' vs FB=' + near.FB + '）')
  ok(!['D', 'D2', 'E', 'E2'].some(k => sideOf(k) === near.F2), v.name + '：F2 那份不带子嗣')
  ok(['D', 'D2', 'E', 'E2'].every(k => data[k].nodes[0].y > cNode.nodes[near.F1].y + 0.5),
    v.name + '：4 个孩子都在 C 的下一行（是子嗣不是同辈副本）')
  // 老数据（兼祧，子女没填 lineage_side）：全归生父支那份（FB0 支），不丢人、不重复
  ok(data.C0.nodes.length === 3, v.name + '：老数据兼祧 C0 仍有 3 份（生父 + 两位嗣父）')
  ok(data.E0.nodes.length === 1, v.name + '：老数据子女 E0 只出现一次')
  const nearC0 = {}
  for (const fk of ['FB0', 'F10', 'F20']) nearC0[fk] = nearestIdx(data.C0.nodes, data[fk].nodes[0])
  ok(new Set([nearC0.FB0, nearC0.F10, nearC0.F20]).size === 3, v.name + '：C0 三份分别挂三位父亲下')
  ok(nearestIdx(data.C0.nodes, data.E0.nodes[0]) === nearC0.FB0,
    v.name + '：老数据子女 E0 归生父支那份（FB0 支，' + nearestIdx(data.C0.nodes, data.E0.nodes[0]) + ' vs ' + nearC0.FB0 + '）')
  // 单嗣父 S 的子嗣仍跟本人那份（与改前一致，不跑到生父出继副本下）
  const nearS = { FS: nearestIdx(data.S.nodes, data.FS.nodes[0]), GS: nearestIdx(data.S.nodes, data.GS.nodes[0]) }
  ok(data.S1.nodes.length === 1, v.name + '：单嗣父子女 S1 只出现一次')
  ok(nearestIdx(data.S.nodes, data.S1.nodes[0]) === nearS.FS,
    v.name + '：单嗣父的子女 S1 仍挂本人那份（FS 支，与改前一致）')
  // 标注：出继 + 两份入继兼；颜色按关系（F1/F2 不同色）。
  // 世代分层图沿用单字口径（出 / 入兼），其余视图是 出继 / 入继兼（垂丝繁体）。
  const OUT_TXT = v.key === 'gen' ? '出' : (v.key === 'susi' ? '出繼' : '出继')
  const INJT_TXT = v.key === 'gen' ? '入兼' : (v.key === 'susi' ? '入繼兼' : '入继兼')
  const IN_TXT = v.key === 'gen' ? '入' : (v.key === 'susi' ? '入繼' : '入继')
  const markTexts = cNode.marks.map(m => m.text)
  ok(markTexts.filter(t => t === OUT_TXT).length === 1, v.name + '：生父支标「' + OUT_TXT + '」1 份（' + JSON.stringify(markTexts) + '）')
  ok(markTexts.filter(t => t === INJT_TXT).length === 2, v.name + '：F1/F2 两份都标「' + INJT_TXT + '」')
  const inMarks = cNode.marks.filter(m => m.text === INJT_TXT)
  ok(inMarks.length === 2 && inMarks[0].color !== inMarks[1].color, v.name + '：两份入继各用自己关系的颜色（' + inMarks.map(m => m.color).join(' / ') + '）')
  const dotsC = cNode.dots
  ok(dotsC.length === 6, v.name + '：C 共 6 个同色圆点（3 份 × 2 条关系），实际 ' + dotsC.length)
  const dotColors = new Set(dotsC.map(d => d.color))
  ok(dotColors.size === 2, v.name + '：2 条关系各一色（' + [...dotColors].join(',') + '）')
  const relF1 = relField(0, F1.id, C.id), relF2 = relField(0, F2.id, C.id)
  const rels = new Set(dotsC.map(d => d.rel))
  ok(rels.has(relF1) && rels.has(relF2), v.name + '：圆点关系键齐全（F1/F2）')
  const colorByRel = {}
  dotsC.forEach(d => { colorByRel[d.rel] = d.color })
  // 出继与 F1 同色（同一条过继关系的两面）；F2 用另一色
  const outMark = cNode.marks.find(m => m.text === OUT_TXT)
  ok(outMark && outMark.color === colorByRel[relF1], v.name + '：生父支「' + OUT_TXT + '」与 F1 支同色（同一次过继配对）')
  ok(inMarks.some(m => m.color === colorByRel[relF1]) && inMarks.some(m => m.color === colorByRel[relF2]),
    v.name + '：F1/F2 两份「' + INJT_TXT + '」分别与各自关系圆点同色')
  // 与兼容性相关的标记：主节点仍无「兼」错误（单嗣父对照另查）
  // 单嗣父 S：2 份，只有生父支出继副本 + 承嗣父本人
  ok(data.S.nodes.length === 2, v.name + '：单嗣父 S 仍只有 2 份（行为与改前一致）')
  const nearSF = nearestIdx(data.S.nodes, data.FS.nodes[0])
  const nearSG = nearestIdx(data.S.nodes, data.GS.nodes[0])
  ok(nearSF >= 0 && nearSG >= 0 && nearSF !== nearSG, v.name + '：S 的本人挂 FS、出继副本挂 GS')
  ok(!data.S.nodes[nearSF].copy && data.S.nodes[nearSG].copy, v.name + '：S 本人挂承嗣父 FS，GS 支为出继副本')
  const sMarks = data.S.marks.map(m => m.text)
  ok(sMarks.filter(t => t === OUT_TXT).length === 1 && sMarks.filter(t => t === IN_TXT).length === 1,
    v.name + '：S 标注为 ' + OUT_TXT + ' + ' + IN_TXT + '（不带「兼」，与改前一致）：' + JSON.stringify(sMarks))
  ok(data.S.dots.length === 2, v.name + '：S 2 个圆点（2 份 × 1 条关系）')
  // 兼承本房 H：2 份（生父本人支 + 叔房副本），两份都入继兼
  ok(data.H.nodes.length === 2, v.name + '：兼承本房 H 有 2 份（生父支 + 叔房副本）')
  const nearHHB = nearestIdx(data.H.nodes, data.HB.nodes[0])
  const nearHH2 = nearestIdx(data.H.nodes, data.H2.nodes[0])
  ok(nearHHB >= 0 && nearHH2 >= 0 && nearHHB !== nearHH2, v.name + '：H 分别挂在 HB 与 H2 下')
  ok(!data.H.nodes[nearHHB].copy && data.H.nodes[nearHH2].copy, v.name + '：H 本人仍挂生父 HB（不搬走），H2 支为副本')
  const hMarks = data.H.marks.map(m => m.text)
  ok(hMarks.length === 2 && hMarks.every(t => t === INJT_TXT), v.name + '：H 两份都标「' + INJT_TXT + '」（' + JSON.stringify(hMarks) + '）')
  ok(data.H.marks[0].color !== data.H.marks[1].color, v.name + '：H 的父房/叔房两条关系不同色')
  ok(data.H.dots.length === 4, v.name + '：H 4 个圆点（2 份 × 2 条关系）')
  // 兼祧嗣孙 Z：本人仍只 1 份跟生父，标嗣孙，2 条嗣祖关系 2 个圆点
  ok(data.Z.nodes.length === 1, v.name + '：嗣孙 Z 仍只 1 份（跟生父 PZ，不改挂载）')
  const zMark = data.Z.marks.map(m => m.text).join('')
  ok(zMark.includes('嗣孙') || zMark.includes('嗣孫'), v.name + '：Z 标「嗣孙」（' + zMark + '）')
  ok(data.Z.dots.length === 2, v.name + '：兼祧嗣孙 Z 有 2 个圆点（2 条嗣祖关系各一）')
}

// ── 传代树（iframe）：承嗣父卡片都列嗣子 / 嗣孙；本人节点仍只一份在生父下 ──
async function openChuandai() {
  await page.goto(BASE + '/test-zupu', { waitUntil: 'networkidle' })
  await page.waitForTimeout(1600)
  await closePopups()
  const fr = await (await page.waitForSelector('.zupu-frame')).contentFrame()
  await fr.waitForFunction(() => typeof treeData !== 'undefined' && document.querySelectorAll('.node').length > 0, null, { timeout: 20000 })
  await page.waitForTimeout(600)
  return fr
}
{
  const fr = await openChuandai()
  const r = await fr.evaluate(([ids, names, C_ROOM_F2]) => {
    const roomF2 = C_ROOM_F2
    const get = (id) => { try { return findNode('m' + id) } catch (e) { return null } }
    const sons = (id) => { const n = get(id); return n ? (n.adoptSons || []).map(x => x.label) : null }
    const node = (id) => { const n = get(id); return n ? { heir: n.heir || '', dots: (n.heirDots || []).length, rel: (n.adoptRel || []).map(x => x.kind + ':' + x.to) } : null }
    return {
      c: node(ids.C), s: node(ids.S), h: node(ids.H), z: node(ids.Z),
      f1: sons(ids.F1), f2: sons(ids.F2), fb: sons(ids.FB),
      fs: sons(ids.FS), gs: sons(ids.GS),
      hb: sons(ids.HB), h2: sons(ids.H2),
      g1: sons(ids.G1), g2: sons(ids.G2), pz: sons(ids.PZ),
      cNodesInDom: document.querySelectorAll('.node[data-id="m' + ids.C + '"]').length,
      cCopyDom: ['m' + ids.C + '#out', 'm' + ids.C + '#f' + roomF2].map(id => document.querySelectorAll('.node[data-id="' + id + '"]').length),
      cCopyInTree: ['m' + ids.C + '#out', 'm' + ids.C + '#f' + roomF2].map(id => !!findNode(id)),
      parentOfNode: (id) => { let hit = null; (function w(n, p){ if (hit || !n) return; if (n.id === id) { hit = p ? p.id : null; return } (n.children||[]).forEach(c => w(c, n)) })(treeData, null); return hit },
      dParent: (function(){ let p=null; (function w(n, pp){ if (!n) return; if (n.id === 'm' + ids.D) { p = pp ? pp.id : null; return } (n.children||[]).forEach(c => w(c, n)) })(treeData, null); return p })(),
      eParent: (function(){ let p=null; (function w(n, pp){ if (!n) return; if (n.id === 'm' + ids.E) { p = pp ? pp.id : null; return } (n.children||[]).forEach(c => w(c, n)) })(treeData, null); return p })(),
      f2CopyKids: (function(){ const n = findNode('m' + ids.C + '#f' + roomF2); return n ? (n.children||[]).length : -1 })(),
      fbNodeKids: (() => {
        try {
          const fb = document.querySelector('.node[data-id="m' + ids.FB + '"]')
          return fb ? fb.closest('.children')?.querySelectorAll('.node').length || 0 : 0
        } catch (e) { return -1 }
      })(),
      names
    }
  }, [ids, names, C_ROOM_F2])
  ok(r.c && r.c.heir === 'jian' && r.c.dots === 2 && r.c.rel.length === 2, '传代树：C heir=jian / 2 色圆点 / 2 条 adoptRel（' + JSON.stringify(r.c) + '）')
  ok(r.f1 && r.f1.some(t => t.includes('嗣子') && t.includes(names.C) && t.includes('兼祧')), '传代树：F1 卡片列「' + (r.f1 || []).join('/') + '」')
  ok(r.f2 && r.f2.some(t => t.includes('嗣子') && t.includes(names.C) && t.includes('兼祧')), '传代树：F2 卡片列「' + (r.f2 || []).join('/') + '」')
  ok(r.fb && !r.fb.some(t => t.includes(names.C)), '传代树：生父 FB 卡片不列「嗣子 C」（C 本人节点就在 FB 下）')
  ok(r.cNodesInDom === 1 && r.cCopyDom.every(n => n === 1) && r.cCopyInTree.every(Boolean),
    '传代树：C 三份副本都在（本人 mC + 生父支 mC#out + F2 房 mC#f' + C_ROOM_F2 + '）')
  ok(r.dParent === 'm' + ids.C, '传代树：嗣父线子女 D 挂在主嗣父那份（mC，' + r.dParent + '）')
  ok(r.eParent === 'm' + ids.C + '#out', '传代树：生父线子女 E 挂在生父支副本（mC#out，' + r.eParent + '）')
  ok(r.f2CopyKids === 0, '传代树：F2 那份老数据不带子嗣（不重复）')
  ok(r.s && r.s.heir === 'out' && r.fs && r.fs.some(t => t.includes('嗣子') && t.includes(names.S)), '传代树：单嗣父 S heir=out / FS 卡片列嗣子 S')
  ok(r.h && r.h.heir === 'jian' && r.hb && r.hb.some(t => t.includes(names.H)) && r.h2 && r.h2.some(t => t.includes(names.H)),
    '传代树：兼承本房 H - HB/H2 卡片都列嗣子 H（' + JSON.stringify({ hb: r.hb, h2: r.h2 }) + '）')
  ok(r.z && r.z.heir === 'zu' && r.z.rel.every(x => x.startsWith('嗣祖:')), '传代树：兼祧嗣孙 Z heir=zu / 2 条嗣祖关系')
  ok(r.g1 && r.g1.some(t => t.includes('嗣孙') && t.includes(names.Z)), '传代树：嗣祖 G1 卡片列「' + (r.g1 || []).join('/') + '」')
  ok(r.g2 && r.g2.some(t => t.includes('嗣孙') && t.includes(names.Z)), '传代树：嗣祖 G2 卡片列「' + (r.g2 || []).join('/') + '」')
  ok(r.pz && !r.pz.some(t => t.includes(names.Z)), '传代树：生父 PZ 卡片不把 Z 当嗣孙列（本人仍在 PZ 下）')
}

// ── 清理测试成员（子先删）──────────────────────────────────────────────────
for (const sp of [SP2, SP1]) { try { await api('DELETE', '/spouses/' + sp.id) } catch (e) { /* ignore */ } }
for (const m of [E2, E, D2, D, S1, E0, C0, F20, F10, FB0, Z, G2, G1, PZ, H, H2, HB, S, FS, GS, C, FB, F1, F2]) {
  try { await api('DELETE', '/members/' + m.id) } catch (e) { /* ignore */ }
}
// ── 谱书/PDF 页数：老数据（清理回原库）应与测试前一致 ─────────────────────
ok((await pageCount()) === baselinePages, '谱书：清理测试成员后 total_pages 回到基线 ' + baselinePages)
await b.close()
console.log(fail.length ? '\n=== 有失败项: ' + fail.length + ' ===' : '\n=== E2E 全部通过 ===')
process.exit(fail.length ? 1 : 0)
