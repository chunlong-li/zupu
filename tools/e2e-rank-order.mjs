#!/usr/bin/env node
// 传代树长幼次序 → 族谱库 → 各世系视图 的浏览器回归（测试库专用！会新建/删除 4 个测试成员）
// 用法：
//   BASE=http://127.0.0.1:18765 USER_NAME=e2eadmin PASS=xxxx node tools/e2e-rank-order.mjs
// 依赖：playwright（默认 /vol1/@appshare/dsh/tools/node_modules/playwright）+ Chromium（CHROME 可覆盖）
//
// 覆盖（任务：修「传代树保存的长幼顺序把宝塔式等视图弄反了」）：
//   ① 造数据：父 + 3 子，排行用中文「行一/行二/行三」，id 顺序故意 ≠ 排行（行三先建、行一后建）；
//      出生年也故意 ≠ 排行（行一 1930、行二 1920、行三 1925）。
//   ② 记下 7 个视图各自「从左到右」的儿子顺序（宝塔/纯文字/垂吊/垂丝/世代分层/垂珠体书页/传代树）。
//   ③ 在传代树里打开档案改备注→保存（旧版会按出生年自动重排并同步覆盖 rank）→ 同步：
//      排行仍 行一/行二/行三，各视图次序不变。
//   ④ 传代树里真实鼠标拖动把「行三」拖到最左 → 同步 → 库内 rank 变 1/2/3，
//      7 个视图都认「同一个长子」：左为长的视图长子在最左，垂丝（长子居右）长子在最右。
//   ⑤ 输出改前/改后表格。脚本结束会删掉测试成员。
import { chromium } from '/vol1/@appshare/dsh/tools/node_modules/playwright/index.mjs'

const CHROME = process.env.CHROME || '/vol1/@appshare/dsh/dsh_home/.cache/ms-playwright/chromium_headless_shell-1255/chrome-headless-shell-linux64/chrome-headless-shell'
const BASE = process.env.BASE || 'http://127.0.0.1:19060'
const USER = process.env.USER_NAME || 'admin'
const PASS = process.env.PASS || '123456'

const names = { 父: '测父', 壹: '测壹', 贰: '测贰', 叁: '测叁' }
const targets = [names.壹, names.贰, names.叁]
const LEFT_LONG = ['宝塔式', '纯文字', '苏式垂吊', '世代分层', '垂珠体书页', '传代树']
const RIGHT_LONG = ['垂丝']

const fail = []
const ok = (cond, msg) => { console.log((cond ? '✅ ' : '❌ ') + msg); if (!cond) fail.push(msg) }

const b = await chromium.launch({ executablePath: CHROME })
const ctx = await b.newContext({ viewport: { width: 1700, height: 1200 } })
const page = await ctx.newPage()
const pageErrors = []
page.on('pageerror', e => pageErrors.push(String(e).slice(0, 200)))
page.on('console', m => { if (m.type() === 'error' && !/favicon/.test(m.text()) && !/Failed to load resource/.test(m.text())) pageErrors.push('[console] ' + m.text().slice(0, 200)) })

const login = await (await page.request.post(BASE + '/api/auth/login', { data: { username: USER, password: PASS } })).json()
if (!login.token) { console.error('登录失败', JSON.stringify(login).slice(0, 200)); process.exit(1) }
const H = { Authorization: 'Bearer ' + login.token, 'Content-Type': 'application/json' }
const api = async (method, path, body) => {
  const r = await page.request.fetch(BASE + '/api' + path, { method, headers: H, data: body ? JSON.stringify(body) : undefined })
  const d = await r.json().catch(() => ({}))
  if (!r.ok()) throw new Error(method + ' ' + path + ' -> ' + r.status() + ' ' + JSON.stringify(d).slice(0, 200))
  return d
}
// 先注入 localStorage（避免打开 /login 时匿名请求 401 的噪音）
await ctx.addInitScript(([t, u]) => {
  localStorage.setItem('token', t)
  localStorage.setItem('user', JSON.stringify(u))
  if (u && u.id) localStorage.setItem('zupu_sponsor_shown:u' + u.id, '1')
}, [login.token, login.user])

// 清掉上次残留的 4 个测试成员（先子后父）
async function cleanup(namesToDelete) {
  const all = await api('GET', '/members')
  const ids = all.filter(m => namesToDelete.includes(m.name)).map(m => m.id)
  const rows = all.filter(m => ids.includes(m.id)).sort((a, x) => (x.father_id ? 1 : 0) - (a.father_id ? 1 : 0))
  for (const m of rows) { try { await api('DELETE', '/members/' + m.id) } catch (e) { /* 可能已删/有子 */ } }
}

// 等传代树 iframe 加载到系统数据（不是内置示例数据），父节点有 3 个孩子
async function waitChuandai(fatherId) {
  for (let i = 0; i < 60; i++) {
    const f = page.frames().find(x => x.url().includes('zupu-test'))
    if (f) {
      try {
        const ready = await f.evaluate((fid) => typeof treeData !== 'undefined' && !!(function w(n) {
          if (n.id === 'm' + fid) return (n.children || []).length === 3
          return (n.children || []).some(w)
        })(treeData), fatherId)
        if (ready) return f
      } catch (e) { /* frame 正在刷新 */ }
    }
    await page.waitForTimeout(200)
  }
  throw new Error('传代树 iframe 没等到系统数据')
}

// 七视图「从左到右」儿子顺序
async function viewOrders(childIds, fatherId) {
  const out = {}
  const byIdName = new Map(childIds.map(([id, name]) => [String(id), name]))
  const sortByX = arr => arr.sort((a, x) => a.x - x.x).map(a => a.name)

  // 宝塔式：头像是 SVG，姓名竖排在 .node-name
  await page.goto(BASE + '/tree', { waitUntil: 'networkidle' }); await page.waitForTimeout(1800)
  out['宝塔式'] = sortByX(await page.evaluate((targets) => {
    const res = []
    document.querySelectorAll('.node-group').forEach(g => {
      const t = [...g.querySelectorAll('.node-name')].map(x => x.textContent).join('')
      const n = targets.find(x => t.endsWith(x))
      if (n) res.push({ name: n, x: g.getBBox().x })
    })
    return res
  }, targets))

  // 纯文字连线：视野虚拟渲染；按当前缩放逐屏滚动扫一遍（大库也能找齐）。用 getBBox 用户坐标排序，不受滚动影响
  await page.goto(BASE + '/texttree', { waitUntil: 'networkidle' }); await page.waitForTimeout(1800)
  out['纯文字'] = sortByX(await page.evaluate(async (targets) => {
    const found = new Map()
    const wrap = document.querySelector('.canvas-wrap')
    const charOf = n => n[n.length - 1]   // 测壹/测贰/测叁 的末字（壹/贰/叁）唯一
    const scan = () => {
      document.querySelectorAll('text.nm').forEach(t => {
        const n = targets.find(x => charOf(x) === t.textContent)
        if (n && !found.has(n)) found.set(n, { name: n, x: t.getBBox().x })
      })
    }
    const maxX = wrap ? Math.max(0, wrap.scrollWidth - wrap.clientWidth) : 0
    const maxY = wrap ? Math.max(0, wrap.scrollHeight - wrap.clientHeight) : 0
    if (wrap) {
      const xs = []; for (let x = 0; x < maxX; x += Math.max(100, wrap.clientWidth)) xs.push(x); xs.push(maxX)
      const ys = []; for (let y = 0; y < maxY; y += Math.max(100, wrap.clientHeight)) ys.push(y); ys.push(maxY)
      for (const y of [...new Set(ys)]) {
        for (const x of [...new Set(xs)]) {
          wrap.scrollLeft = x; wrap.scrollTop = y
          await new Promise(r => setTimeout(r, 80))
          scan()
        }
      }
      wrap.scrollLeft = 0; wrap.scrollTop = 0
    } else scan()
    // 最后再扫一次（滚回原点后虚拟渲染可能补上）
    await new Promise(r => setTimeout(r, 200)); scan()
    return [...found.values()]
  }, targets))

  // 苏式垂吊 / 垂丝：.s-node-group
  for (const [view, route] of [['苏式垂吊', '/sutree'], ['垂丝', '/susi']]) {
    await page.goto(BASE + route, { waitUntil: 'networkidle' }); await page.waitForTimeout(1800)
    out[view] = sortByX(await page.evaluate((targets) => {
      const res = []
      document.querySelectorAll('.s-node-group').forEach(g => {
        const t = g.textContent.replace(/\s+/g, '')
        const n = targets.find(x => t.includes(x))
        if (n) res.push({ name: n, x: g.getBBox().x })
      })
      return res
    }, targets))
  }

  // 世代分层图：.p-node
  await page.goto(BASE + '/gentree', { waitUntil: 'networkidle' }); await page.waitForTimeout(1800)
  out['世代分层'] = sortByX(await page.evaluate((targets) => {
    const res = []
    document.querySelectorAll('.p-node').forEach(g => {
      const t = g.textContent.replace(/\s+/g, '')
      const n = targets.find(x => t.includes(x))
      if (n) res.push({ name: n, x: g.getBoundingClientRect().x })
    })
    return res
  }, targets))

  // 垂珠体书页：/suzhu 里嵌的 DiejiBookPages（.bp-wrap [data-mid]），先滚到底触发懒渲染
  await page.goto(BASE + '/suzhu?debugAllSheets=1', { waitUntil: 'networkidle' }); await page.waitForTimeout(4500)
  // PR #13 书页窗口化：触发 beforeprint 展开全量（打印口径），屏外页也能读到（原先靠滚动到底）
  await page.evaluate(() => window.dispatchEvent(new Event('beforeprint'))); await page.waitForTimeout(1200)
  out['垂珠体书页'] = sortByX(await page.evaluate((ids) => {
    const res = []
    document.querySelectorAll('.bp-wrap [data-mid]').forEach(g => {
      const name = ids[String(g.getAttribute('data-mid'))]
      if (name) res.push({ name, x: g.getBoundingClientRect().x })
    })
    return res
  }, Object.fromEntries(childIds)))

  // 传代树（iframe）
  await page.goto(BASE + '/test-zupu', { waitUntil: 'networkidle' }); await page.waitForTimeout(1000)
  const fr = await waitChuandai(fatherId)
  await page.waitForTimeout(500)
  out['传代树'] = sortByX(await fr.evaluate((targets) => {
    const res = []
    document.querySelectorAll('.node').forEach(w => {
      const label = w.querySelector('.node-label')
      const t = label ? label.textContent.replace(/\s+/g, '') : ''
      const n = targets.find(x => t.includes(x))
      if (n) res.push({ name: n, x: w.getBoundingClientRect().x })
    })
    return res
  }, targets))
  return out
}

const leftLongOrder = [names.壹, names.贰, names.叁]
const rightLongOrder = [names.叁, names.贰, names.壹]
const expectByView = arr => {
  const right = new Set(RIGHT_LONG)
  return Object.fromEntries(Object.keys(arr).map(v => [v, right.has(v) ? [...arr[v]].reverse() : [...arr[v]]]))
}
const same = (a, b) => JSON.stringify(a) === JSON.stringify(b)

let createdIds = []
try {
  await cleanup([names.父, names.壹, names.贰, names.叁])
  // 测试库里已有成员时，把测试父亲挂到一个已有根下（避免「新根支」在垂珠体书页里碰到既有的拆房限制；
  // 可用 PARENT_ID 指定父节点；空库则测试父亲自己当根）
  let parent = null
  if (process.env.PARENT_ID) {
    const all = await api('GET', '/members')
    parent = all.find(m => m.id === Number(process.env.PARENT_ID)) || null
  } else {
    const all = await api('GET', '/members')
    parent = all.filter(m => !m.father_id && m.generation >= 1).sort((a, b) => a.generation - b.generation || a.id - b.id)[0] || null
  }
  const fatherGen = parent ? parent.generation + 1 : 1
  // 造数据：id 顺序故意 叁(行三)→壹(行一)→贰(行二)；出生年也故意乱序
  const father = await api('POST', '/members', { surname: '测', given_name: '父', name: names.父, gender: 1, father_id: parent ? parent.id : 0, generation: fatherGen, rank: '', record_type: '内纪', birth_gregorian: '1900-01-01' })
  const c3 = await api('POST', '/members', { surname: '测', given_name: '叁', name: names.叁, gender: 1, father_id: father.id, generation: fatherGen + 1, rank: '行三', record_type: '内纪', birth_gregorian: '1925-01-01' })
  const c1 = await api('POST', '/members', { surname: '测', given_name: '壹', name: names.壹, gender: 1, father_id: father.id, generation: fatherGen + 1, rank: '行一', record_type: '内纪', birth_gregorian: '1930-01-01' })
  const c2 = await api('POST', '/members', { surname: '测', given_name: '贰', name: names.贰, gender: 1, father_id: father.id, generation: fatherGen + 1, rank: '行二', record_type: '内纪', birth_gregorian: '1920-01-01' })
  const childIds = [[c1.id, names.壹], [c2.id, names.贰], [c3.id, names.叁]].sort((a, b) => a[0] - b[0])
  createdIds = [c1.id, c2.id, c3.id, father.id]
  console.log('造数据：', JSON.stringify({ parent: parent ? parent.id : 0, father: father.id, c1: c1.id, c2: c2.id, c3: c3.id }))

  // 改前：各视图（中文排行必须生效；行一/二/三 在 id 乱序时也应排 壹/贰/叁）
  const before = await viewOrders(childIds, father.id)
  console.log('\n改前（排行 行一/行二/行三，id 顺序 = 叁/壹/贰）：')
  for (const v of Object.keys(before)) console.log('  ' + v + '：' + before[v].join(' | '))
  const exp0 = expectByView(Object.fromEntries(Object.keys(before).map(v => [v, leftLongOrder])))
  for (const v of Object.keys(before)) ok(same(before[v], exp0[v]), v + ' 改前顺序按排行（' + exp0[v].join('>') + '，实际 ' + before[v].join('>') + '）')

  // 传代树：打开档案改备注保存 → 旧版会按出生年自动重排；新版必须保持 壹/贰/叁，且排行不被改
  await page.waitForTimeout(800)
  const fr = await waitChuandai(father.id)
  const orderOf = (frame) => frame.evaluate((fid) => {
    const p = (function w(n) { if (n.id === 'm' + fid) return n; return (n.children || []).map(w).find(Boolean) })(treeData)
    return p.children.map(c => c.name + ':' + (c.rank || ''))
  }, father.id)
  const beforeSave = await orderOf(fr)
  await fr.locator('.node[data-id="m' + c1.id + '"] .node-label .meta').dblclick()
  await page.waitForTimeout(350)
  await fr.fill('#__dmNote', '排行回归：保存档案不应改长幼')
  await fr.click('#__dmSave')
  await page.waitForTimeout(700)
  const afterSave = await orderOf(fr)
  ok(same(afterSave, beforeSave), '传代树保存档案后同辈次序不变（' + afterSave.join(' / ') + '）')
  ok(/^测壹:行一$/.test(afterSave[0]) && /^测贰:行二$/.test(afterSave[1]) && /^测叁:行三$/.test(afterSave[2]), '保存档案后排行仍是 行一/行二/行三（不被出生年重排覆盖）')
  await page.waitForTimeout(500)
  if (await page.locator('.dirty').count()) {
    await page.click('button:has-text("同步到族谱")'); await page.waitForTimeout(400)
    await page.locator('.el-dialog__footer button:has-text("同步")').last().click(); await page.waitForTimeout(3000)
  }
  let members = await api('GET', '/members')
  const ranksAfterSave = Object.fromEntries(members.filter(m => [c1.id, c2.id, c3.id].includes(m.id)).map(m => [m.name, m.rank]))
  ok(ranksAfterSave[names.壹] === '行一' && ranksAfterSave[names.贰] === '行二' && ranksAfterSave[names.叁] === '行三', '保存档案并同步后库内排行不变（' + JSON.stringify(ranksAfterSave) + '）')
  const afterSaveViews = await viewOrders(childIds, father.id)
  for (const v of Object.keys(afterSaveViews)) ok(same(afterSaveViews[v], before[v]), v + ' 保存档案后顺序不变（' + afterSaveViews[v].join('>') + '）')

  // 真实鼠标拖动：把 叁（行三）拖到 壹（行一）左边
  await page.goto(BASE + '/test-zupu', { waitUntil: 'networkidle' }); await page.waitForTimeout(1000)
  const fr2 = await waitChuandai(father.id)
  // PR #14 起初始视图聚焦始祖/顶部（不再默认整树适配）：拖拽前把测试父子滚进 iframe 视口
  await fr2.evaluate((ids) => {
    const vp = document.getElementById('viewport')
    const els = ids.map(id => document.querySelector('.node[data-id="m' + id + '"]')).filter(Boolean)
    if (!vp || !els.length) return
    const vr = vp.getBoundingClientRect()
    let l = Infinity, t = Infinity, r = -Infinity, b = -Infinity
    for (const el of els) {
      const x = el.getBoundingClientRect()
      l = Math.min(l, x.left); t = Math.min(t, x.top); r = Math.max(r, x.right); b = Math.max(b, x.bottom)
    }
    vp.scrollLeft += (l + r) / 2 - (vr.left + vr.width / 2)
    vp.scrollTop += (t + b) / 2 - (vr.top + vr.height / 2)
  }, [c1.id, c3.id])
  await page.waitForTimeout(600)
  const box3 = await fr2.locator('.node[data-id="m' + c3.id + '"] .node-label').boundingBox()
  const box1 = await fr2.locator('.node[data-id="m' + c1.id + '"] .node-label').boundingBox()
  await page.mouse.move(box3.x + box3.width / 2, box3.y + box3.height / 2)
  await page.mouse.down()
  await page.mouse.move(box3.x + box3.width / 2 - 15, box3.y + box3.height / 2, { steps: 2 })
  await page.waitForTimeout(60)
  await page.mouse.move(box1.x - 20, box1.y + box1.height / 2, { steps: 8 })
  await page.waitForTimeout(80)
  await page.mouse.up()
  await page.waitForTimeout(600)
  const afterDragTree = await orderOf(fr2)
  ok(/^测叁:1$/.test(afterDragTree[0]) && /^测壹:2$/.test(afterDragTree[1]) && /^测贰:3$/.test(afterDragTree[2]), '拖动后面次序 = 叁/壹/贰，排行归一 1/2/3（' + afterDragTree.join(' / ') + '）')
  if (await page.locator('.dirty').count()) {
    await page.click('button:has-text("同步到族谱")'); await page.waitForTimeout(400)
    await page.locator('.el-dialog__footer button:has-text("同步")').last().click(); await page.waitForTimeout(3000)
  }
  members = await api('GET', '/members')
  const ranksAfterDrag = Object.fromEntries(members.filter(m => [c1.id, c2.id, c3.id].includes(m.id)).map(m => [m.name, m.rank]))
  ok(ranksAfterDrag[names.叁] === '1' && ranksAfterDrag[names.壹] === '2' && ranksAfterDrag[names.贰] === '3', '拖动同步后库内排行 = 叁1/壹2/贰3（' + JSON.stringify(ranksAfterDrag) + '）')

  const after = await viewOrders(childIds, father.id)
  const expectAfter = expectByView(Object.fromEntries(Object.keys(after).map(v => [v, [names.叁, names.壹, names.贰]])))
  console.log('\n改后（传代树拖动 叁 到最左并同步）：')
  for (const v of Object.keys(after)) console.log('  ' + v + '：' + after[v].join(' | '))
  for (const v of Object.keys(after)) {
    ok(same(after[v], expectAfter[v]), v + ' 改后顺序（' + expectAfter[v].join('>') + '，实际 ' + after[v].join('>') + '）')
    // 同一个长子：左为长的视图 测叁 在最左；垂丝（长子居右）测叁 在最右
    const zhangIdx = after[v].indexOf(names.叁)
    const isRight = RIGHT_LONG.includes(v)
    ok(isRight ? zhangIdx === after[v].length - 1 : zhangIdx === 0, v + ' 认定同一个长子「测叁」（' + (isRight ? '最右' : '最左') + '）')
  }
  ok(pageErrors.length === 0, '页面无 JS 异常（' + pageErrors.slice(0, 3).join(' | ') + '）')
} finally {
  try { await cleanup([names.壹, names.贰, names.叁, names.父]) } catch (e) { console.log('清理失败：' + e.message) }
  await b.close()
}
console.log(fail.length ? '\n=== 有失败项：' + fail.length + ' ===' : '\n=== 全部通过 ===')
process.exit(fail.length ? 1 : 0)
