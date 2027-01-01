#!/usr/bin/env node
// 方位快捷添加到其它 4 个世系图视图的真浏览器回归（纯文字 / 苏式垂吊 / 苏式垂丝 / 世代分层）
// 用法：BASE=http://127.0.0.1:19082 PASS=xxxx USER_NAME=e2e node tools/e2e-tree-quick-add-views.mjs
// 可选：ONLY=text|su|susi|gen 只跑一个视图；SHOT_DIR 覆盖截图目录
// 依赖：playwright（/vol1/@appshare/dsh/tools/node_modules/playwright）+ Chromium（CHROME 可覆盖）
// 说明：只连测试/沙箱库；测试成员姓名统一含「快测」，每个视图开始/结束自动清理。
import { chromium } from '/vol1/@appshare/dsh/tools/node_modules/playwright/index.mjs'
import fs from 'node:fs'

const CHROME = process.env.CHROME || '/vol1/@appshare/dsh/dsh_home/.cache/ms-playwright/chromium_headless_shell-1255/chrome-headless-shell-linux64/chrome-headless-shell'
const BASE = process.env.BASE || 'http://127.0.0.1:19082'
const USER = process.env.USER_NAME || 'e2e'
const PASS = process.env.PASS || ''
const SHOTS = process.env.SHOT_DIR || '/vol1/1000/开发/zupu/docs/screenshots'
const ONLY = process.env.ONLY || ''
if (!PASS) { console.error('缺少 PASS 环境变量（当前测试库管理员密码）'); process.exit(1) }
fs.mkdirSync(SHOTS, { recursive: true })

const fail = []
const ok = (cond, msg) => { console.log((cond ? '✅ ' : '❌ ') + msg); if (!cond) fail.push(msg) }
const sleep = ms => new Promise(r => setTimeout(r, ms))
const clean = s => String(s || '').replace(/\s+/g, '')

async function login() {
  for (let i = 0; i < 5; i++) {
    const r = await fetch(BASE + '/api/auth/login', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ username: USER, password: PASS }) })
    const d = await r.json().catch(() => ({}))
    if (r.ok && d.token) return d
    console.log('登录失败重试', i + 1, r.status, JSON.stringify(d).slice(0, 120))
    await sleep(1500)
  }
  throw new Error('登录失败')
}
const loginData = await login()
const H = { Authorization: 'Bearer ' + loginData.token, 'Content-Type': 'application/json' }
async function api(method, path, body) {
  const r = await fetch(BASE + '/api' + path, { method, headers: H, body: body !== undefined ? JSON.stringify(body) : undefined })
  const d = await r.json().catch(() => ({}))
  if (!r.ok) throw new Error(`${method} ${path} -> ${r.status} ${JSON.stringify(d).slice(0, 200)}`)
  return d
}
const allMembers = async () => api('GET', '/members/with-spouses')
async function cleanupTestMembers() {
  const list = await allMembers()
  const ids = list.filter(m => String(m.name || '').includes('快测')).map(m => m.id).sort((a, b) => b - a)
  for (const id of ids) {
    try { await api('DELETE', '/members/' + id) } catch (e) { /* ignore */ }
  }
  return ids.length
}
async function waitFor(fn, timeout = 12000, interval = 250) {
  const start = Date.now()
  while (Date.now() - start < timeout) {
    try { const v = await fn(); if (v) return v } catch (e) { /* retry */ }
    await sleep(interval)
  }
  return null
}
async function addMember(fields) {
  const payload = { surname: '李', record_type: '内纪', clan_type: '本生', gender: 1, generation: 1, ...fields }
  payload.name = (payload.surname || '') + (payload.given_name || '')
  return api('POST', '/members', payload)
}
async function setupFamily(prefix) {
  const P = await addMember({ given_name: `快测${prefix}父`, generation: 1, gender: 1 })
  const S1 = await addMember({ given_name: `快测${prefix}行一`, generation: 2, gender: 1, father_id: P.id, rank: '行一' })
  const S2 = await addMember({ given_name: `快测${prefix}行二`, generation: 2, gender: 1, father_id: P.id, rank: '行二' })
  const S3 = await addMember({ given_name: `快测${prefix}行三`, generation: 2, gender: 1, father_id: P.id, rank: '行三' })
  const SP = await api('POST', '/spouses', { member_id: S2.id, surname: '李', given_name: `快测${prefix}正室`, type: '正配', sort_order: 1, marital_status: '在婚' })
  const C1 = await addMember({ given_name: `快测${prefix}长孙`, generation: 3, gender: 1, father_id: S2.id, mother_spouse_id: SP.id, rank: '行一' })
  const T = await addMember({ given_name: `快测${prefix}幼`, generation: 1, gender: 1 })
  const TC = await addMember({ given_name: `快测${prefix}幼孙`, generation: 2, gender: 1, father_id: T.id })
  const F = await addMember({ given_name: `快测${prefix}女`, generation: 1, gender: 2 })
  const FS = await api('POST', '/spouses', { member_id: F.id, surname: '王', given_name: `快测${prefix}婿`, type: '正配', sort_order: 1, marital_status: '在婚' })
  return { P, S1, S2, S3, SP, C1, T, TC, F, FS }
}

const VIEWS = [
  {
    key: 'text', path: '/texttree', label: '纯文字连线', prefix: '文', searchable: false,
    childOldLeft: true,
    node: id => `.t-node[data-mid="${id}"]`,
    group: id => `.t-node[data-mid="${id}"]`,
    inside: (id, text) => `.t-node[data-mid="${id}"]`,
  },
  {
    key: 'su', path: '/sutree', label: '苏式垂吊图', prefix: '吊', searchable: true,
    childOldLeft: true,
    node: id => `.s-node-group[data-mid="${id}"] .s-node`,
    group: id => `.s-node-group[data-mid="${id}"]`,
    inside: (id, text) => `.s-node-group[data-mid="${id}"]`,
  },
  {
    key: 'susi', path: '/susi', label: '苏式垂丝图', prefix: '丝', searchable: true,
    childOldLeft: false, // 长子居右
    node: id => `.s-node-group[data-mid="${id}"] .s-node`,
    group: id => `.s-node-group[data-mid="${id}"]`,
    inside: (id, text) => `.s-node-group[data-mid="${id}"]`,
  },
  {
    key: 'gen', path: '/gentree', label: '世代分层图', prefix: '层', searchable: true,
    childOldLeft: true,
    node: id => `.p-node[data-real-mid="${id}"]`,
    group: id => `.p-node[data-real-mid="${id}"]`,
    inside: (id, text) => `.p-node[data-real-mid="${id}"]`,
  },
]

const b = await chromium.launch({ executablePath: CHROME })
function makePageErrors(page) {
  const errs = []
  page.on('pageerror', e => errs.push(String(e).slice(0, 300)))
  page.on('console', m => { if (m.type() === 'error' && !/favicon|Failed to load resource/.test(m.text())) errs.push('[console] ' + m.text().slice(0, 200)) })
  return errs
}
async function newPage(extra = {}) {
  const ctx = await b.newContext({ viewport: { width: 1700, height: 1200 }, ...extra })
  await ctx.addInitScript(([t, u]) => {
    localStorage.setItem('token', t); localStorage.setItem('user', JSON.stringify(u))
    if (u && u.id) localStorage.setItem('zupu_sponsor_shown:u' + u.id, '1')
  }, [loginData.token, loginData.user])
  const page = await ctx.newPage()
  const errs = makePageErrors(page)
  return { ctx, page, errs }
}
const dialogs = page => page.locator('.el-dialog:visible')
async function closeDialogs(page) {
  for (let i = 0; i < 5; i++) {
    if (!(await dialogs(page).count()) && !(await page.locator('.el-message-box:visible').count())) return
    await page.keyboard.press('Escape')
    await sleep(250)
  }
}
async function shot(page, name) { await page.screenshot({ path: `${SHOTS}/${name}` }) }

async function gotoView(page, view) {
  await page.goto(BASE + view.path, { waitUntil: 'networkidle' })
  await page.waitForTimeout(2200)
  // 垂丝图默认不画女儿（女儿不上主干）：本测试要验证加女儿/女性加女儿，先勾上「显示女儿」
  if (view.key === 'susi') {
    const cb = page.locator('.toolbar .el-checkbox:has-text("显示女儿")').first()
    if (await cb.count() && !(await cb.locator('input').isChecked())) {
      await cb.click()
      await page.waitForTimeout(900)
    }
  }
}
async function searchLocate(page, name) {
  await page.fill('.toolbar input[placeholder="搜索姓名/字号"]', name)
  await page.click('.toolbar button:has-text("定位")')
  await sleep(500)
  // 搜索候选带直系关系后：多候选（如「快测吊幼」也命中「快测吊幼孙」）不再自动取第一个，
  // 点下拉里姓名完全一致的那条。
  const items = page.locator('.member-search-popper:visible li')
  const n = await items.count()
  for (let i = 0; i < n; i++) {
    const nm = clean(await items.nth(i).locator('.ms-name').innerText().catch(() => ''))
    if (nm === name || nm.startsWith(name + '（')) {
      await items.nth(i).click().catch(() => {})
      break
    }
  }
  await sleep(800)
}
// 纯文字图无搜索框且虚拟滚动：缩到 0.3 后在横向滚动范围内扫描，直到目标节点被渲染
async function textLocate(page, id, zoomOut = true) {
  if (zoomOut) {
    for (let i = 0; i < 8; i++) { await page.locator('.toolbar button:has-text("缩小")').click(); await sleep(80) }
  }
  await page.evaluate(() => {
    const w = document.querySelector('.canvas-wrap'); if (!w) return
    w.scrollTop = 0
    let sl = 0
    w.scrollLeft = 0
    w.dispatchEvent(new Event('scroll'))
  })
  await sleep(300)
  const centerNode = async () => {
    await page.evaluate((mid) => {
      const el = document.querySelector(`.t-node[data-mid="${mid}"]`)
      const wrap = document.querySelector('.canvas-wrap')
      if (!el || !wrap) return
      const r = el.getBoundingClientRect(); const w = wrap.getBoundingClientRect()
      wrap.scrollLeft += (r.left + r.width / 2) - (w.left + w.width / 2)
      wrap.scrollTop += (r.top + r.height / 2) - (w.top + w.height / 2)
      wrap.dispatchEvent(new Event('scroll'))
    }, id)
    await sleep(250)
  }
  const found = await waitFor(async () => (await page.locator(`.t-node[data-mid="${id}"]`).count()) > 0, 2500, 150)
  if (found) { await centerNode(); return true }
  const wrap = page.locator('.canvas-wrap')
  for (let step = 1; step <= 30; step++) {
    const done = await wrap.evaluate((el, s) => {
      const max = el.scrollWidth - el.clientWidth
      const x = Math.min(max, el.clientWidth * 0.6 * s)
      if (x === el.scrollLeft) return true
      el.scrollLeft = x
      el.dispatchEvent(new Event('scroll'))
      return false
    }, step)
    await sleep(180)
    if (await page.locator(`.t-node[data-mid="${id}"]`).count()) { await centerNode(); return true }
    if (done) break
  }
  const okFound = (await page.locator(`.t-node[data-mid="${id}"]`).count()) > 0
  if (okFound) await centerNode()
  return okFound
}
async function locateNode(page, view, id, m) {
  if (view.searchable) await searchLocate(page, m.name)
  else await textLocate(page, id)
}
async function clickNode(page, view, id, m, force = false) {
  await closeDialogs(page)
  await locateNode(page, view, id, m)
  const node = page.locator(view.node(id)).first()
  await node.click({ force })
  await sleep(500)
}
async function ensureSelected(page, view, id, m) {
  await closeDialogs(page)
  // 已经在选中态且卡片是这个人的话，直接复用（避免再次点击同人打开资料卡）
  if (await page.locator('.quick-layer').count()) {
    const card = clean(await page.locator('.quick-card').innerText().catch(() => ''))
    if (card.includes(clean(m.name))) return true
  }
  await locateNode(page, view, id, m)
  const node = page.locator(view.node(id)).first()
  await node.click({ force: true })
  await sleep(500)
  if (await dialogs(page).count()) { // 命中了「再次点击同人打开资料」的旧选中态
    await closeDialogs(page)
  }
  if (!(await page.locator('.quick-layer').count())) {
    await locateNode(page, view, id, m)
    await page.locator(view.node(id)).first().click({ force: true })
    await sleep(500)
  }
  const card = clean(await page.locator('.quick-card').innerText().catch(() => ''))
  return (await page.locator('.quick-layer').count()) === 1 && card.includes(clean(m.name))
}
function field(page, label) {
  return page.locator('.el-dialog:visible').last().locator(`.el-form-item:has(.el-form-item__label:text-is("${label}"))`)
}
async function fillField(page, label, value) {
  await field(page, label).locator('input').first().fill(value)
}
async function saveDialog(page) {
  await page.locator('.el-dialog:visible').last().locator('.el-dialog__footer .el-button--primary').click()
}
async function blankPoint(page) {
  const pt = await page.evaluate(() => {
    const wrap = document.querySelector('.canvas-wrap'); const r = wrap.getBoundingClientRect()
    for (let y = r.top + 24; y < r.bottom - 24; y += 22) {
      for (let x = r.left + 24; x < r.right - 24; x += 22) {
        const el = document.elementFromPoint(x, y)
        if (!el) continue
        if (el.closest('.quick-layer') || el.closest('.quick-card') || el.closest('.quick-btn')) continue
        if (el.closest('[data-mid]') || el.closest('.s-node') || el.closest('.p-node') || el.closest('.t-node') || el.closest('.bio-mark')) continue
        if (!el.closest('svg')) continue
        return { x, y }
      }
    }
    return null
  })
  if (!pt) throw new Error('找不到画布空白点')
  return pt
}
async function contentXY(page, view, id) {
  return page.evaluate(({ sel, key }) => {
    const el = document.querySelector(sel)
    if (!el) return null
    if (key === 'text') {
      const r = el.querySelector('.t-node-hit')
      return r ? { x: +r.getAttribute('x'), y: +r.getAttribute('y') } : null
    }
    if (key === 'gen') {
      const c = el.querySelector('circle:not(.quick-selected-ring)')
      return c ? { x: +c.getAttribute('cx'), y: +c.getAttribute('cy') } : null
    }
    const r = el.querySelector('.s-node rect:not(.quick-selected-ring)') || el.querySelector('rect:not(.quick-selected-ring)')
    return r ? { x: +r.getAttribute('x'), y: +r.getAttribute('y') } : null
  }, { sel: view.group(id), key: view.key })
}
async function nodeBox(page, view, id) {
  const loc = page.locator(view.group(id)).first()
  if (!(await loc.count())) return null
  return loc.boundingBox()
}
async function resetView(page, view) {
  const label = view.key === 'text' ? '复位' : '重置'
  await page.locator(`.toolbar button:has-text("${label}")`).first().click()
  await sleep(700)
}
async function ensureRendered(page, view, id, m) {
  if (view.key !== 'text') return true
  await textLocate(page, id)
  return (await page.locator(view.node(id)).count()) > 0
}

// ===== 每个视图的完整流程 =====
async function runView(view) {
  console.log(`\n========== ${view.label}（${view.path}） ==========`)
  const cleaned = await cleanupTestMembers()
  console.log('清理旧测试成员', cleaned, '个')
  const fam = await setupFamily(view.prefix)
  console.log('测试家庭就绪', { S2: fam.S2.id, T: fam.T.id, F: fam.F.id })
  await api('PUT', '/settings/family-surname', { tree_quick_add: false })

  const { ctx, page, errs } = await newPage()
  try {
    // ---- 1) 开关关闭 = 改前行为 ----
    await gotoView(page, view)
    await clickNode(page, view, fam.S2.id, fam.S2, false)
    if (view.key === 'su' || view.key === 'susi') {
      const title = clean(await page.locator('.el-dialog:visible .el-dialog__title').first().innerText().catch(() => ''))
      ok(title === clean(fam.S2.name), `开关关闭：点节点仍直接打开资料卡（${title}）`)
    } else if (view.key === 'gen') {
      const url = await page.evaluate(() => location.pathname)
      ok(url === `/member/${fam.S2.id}`, `开关关闭：点节点仍直接进成员详情（${url}）`)
      await page.goto(BASE + view.path, { waitUntil: 'networkidle' }); await page.waitForTimeout(1800)
    } else {
      ok(!(await dialogs(page).count()) && !(await page.locator('.quick-layer').count()) && (await page.evaluate(() => location.pathname)) === view.path, '开关关闭：纯文字图点节点无动作（与改前一致）')
    }
    ok(!(await page.locator('.quick-layer').count()), '开关关闭：不出现方位按钮/人物卡片')
    await closeDialogs(page)

    // ---- 2) 开启开关 ----
    ok((await api('PUT', '/settings/family-surname', { tree_quick_add: true })) && (await api('GET', '/settings/family-surname')).tree_quick_add === true, '开关打开 → settings.tree_quick_add=true')
    await gotoView(page, view)

    // ---- 3) 选中态 ----
    ok(await ensureSelected(page, view, fam.S2.id, fam.S2), `选中态出现：${fam.S2.name}`)
    ok(await page.locator('.quick-btn-up').count() === 1 && await page.locator('.quick-btn-left').count() === 1 && await page.locator('.quick-btn-right').count() === 1 && await page.locator('.quick-btn-down').count() === 1, '四个方位按钮齐备（上/左/右/下）')
    ok(await page.locator('.quick-selected-ring').count() >= 1, '选中态高亮出现')
    const cardTxt = clean(await page.locator('.quick-card').innerText())
    ok(cardTxt.includes('点击头像查看资料') && cardTxt.includes('编辑资料') && cardTxt.includes(clean(fam.S2.name)), '人物卡片：提示「点击头像查看资料」+ 「编辑资料」+ 姓名')
    await shot(page, `quick-add-${view.key}-01-selected.png`)

    // ---- 4) 上·加父亲（含世代顺移确认） ----
    ok(await ensureSelected(page, view, fam.T.id, fam.T), `选中 T：${fam.T.name}`)
    await page.locator('.quick-btn-up').click(); await sleep(600)
    ok(clean(await dialogs(page).first().locator('.el-dialog__title').innerText()) === '新增父亲', '上·加父亲：打开成员弹窗（新增父亲）')
    await fillField(page, '名', `快测${view.prefix}始祖`)
    await saveDialog(page)
    const msgBox = page.locator('.el-message-box:visible')
    const gotBox = await waitFor(async () => (await msgBox.count()) > 0, 12000, 150)
    ok(!!gotBox && clean(await msgBox.innerText()).includes('世代自动顺移'), '加父亲冲突：弹出现有「世代自动顺移」确认')
    if (gotBox) await msgBox.locator('.el-button--primary').click()
    const father = await waitFor(async () => {
      const list = await allMembers()
      const f = list.find(m => m.name === `李快测${view.prefix}始祖`)
      const t = list.find(m => m.id === fam.T.id); const c = list.find(m => m.id === fam.TC.id)
      return f && t && t.father_id === f.id && t.generation === 2 && c.generation === 3 ? { f, list } : null
    }, 15000)
    ok(!!father, '加父亲落库：新父亲已建，T 生父=它、T 顺移第2世、TC 顺移第3世')
    if (father) {
      await closeDialogs(page)
      await ensureRendered(page, view, father.f.id, father.f)
      ok((await page.locator(view.node(father.f.id)).count()) > 0, '加父亲后图自动刷新：新父亲节点出现')
      await ensureRendered(page, view, father.f.id, father.f)
      const bf = await contentXY(page, view, father.f.id)
      await ensureRendered(page, view, fam.T.id, fam.T)
      const bt = await contentXY(page, view, fam.T.id)
      await ensureRendered(page, view, fam.TC.id, fam.TC)
      const bc = await contentXY(page, view, fam.TC.id)
      ok(bf && bt && bc && bf.y < bt.y && bt.y < bc.y, `加父亲后位置正确：父亲上于 T 上于 TC（y=${Math.round(bf?.y)} < ${Math.round(bt?.y)} < ${Math.round(bc?.y)}）`)
    }

    // ---- 5) 左·加兄妹（同父同母 + 排行插入） ----
    ok(await ensureSelected(page, view, fam.S2.id, fam.S2), `选中 S2：${fam.S2.name}`)
    await page.locator('.quick-btn-left').click(); await sleep(600)
    ok(clean(await dialogs(page).first().locator('.el-dialog__title').innerText()) === '新增兄妹', '左·加兄妹：打开成员弹窗（新增兄妹）')
    ok(clean(await dialogs(page).first().locator('.el-alert__title').first().innerText()).includes('同父同母'), '加兄妹弹窗提示：同父同母 + 排行插入')
    await fillField(page, '名', `快测${view.prefix}四子`)
    await saveDialog(page)
    const sib = await waitFor(async () => {
      const list = await allMembers()
      const s = list.find(m => m.name === `李快测${view.prefix}四子`)
      const s3 = list.find(m => m.id === fam.S3.id)
      if (s && s.rank === '行三' && s3 && s3.rank === '行四') return s
      return null
    }, 15000)
    ok(!!sib, '加兄妹：新成员已创建且排行写入（新=行三，原行三=行四）')
    if (sib) {
      const after = await allMembers()
      const ns = after.find(m => m.id === sib.id)
      ok(ns.father_id === fam.P.id && ns.generation === 2 && ns.record_type === '内纪' && ns.gender === 1, '加兄妹：沿用同一对父母、世代相同、内纪男')
      await closeDialogs(page)
      if (view.key !== 'text') await resetView(page, view)
      const ids = [fam.S1.id, fam.S2.id, sib.id, fam.S3.id]
      const xs = []
      for (const id of ids) {
        await ensureRendered(page, view, id, id === sib.id ? ns : after.find(m => m.id === id))
        const pt = await contentXY(page, view, id)
        xs.push(pt ? Math.round(pt.x) : null)
      }
      const asc = xs.every((v, i) => i === 0 || (v != null && xs[i - 1] != null && v > xs[i - 1]))
      const desc = xs.every((v, i) => i === 0 || (v != null && xs[i - 1] != null && v < xs[i - 1]))
      const good = view.childOldLeft ? asc : desc
      ok(good, `加兄妹：树中长幼顺序${view.childOldLeft ? '（长左幼右）' : '（长右幼左）'}正确（x=${xs.join(view.childOldLeft ? ' < ' : ' > ')}）`)
    }

    // ---- 6) 右·加配偶 ----
    ok(await ensureSelected(page, view, fam.S2.id, fam.S2), `选中 S2：${fam.S2.name}`)
    await page.locator('.quick-btn-right').click(); await sleep(600)
    ok(clean(await dialogs(page).first().locator('.el-dialog__title').innerText()) === '添加配偶', '右·加配偶：打开现有配偶弹窗')
    await fillField(page, '姓', '李')
    await fillField(page, '名', `快测${view.prefix}继室`)
    await fillField(page, '婚次', '2')
    await saveDialog(page)
    const spNew = await waitFor(async () => {
      const sps = await api('GET', `/members/${fam.S2.id}/spouses`)
      return sps.find(s => s.name === `李快测${view.prefix}继室`)
    }, 12000)
    ok(!!spNew && spNew.type === '继配' && Number(spNew.sort_order) === 2, '加配偶落库：继配/第 2 任')
    await sleep(800)
    let spouseTxt = ''
    if (view.key === 'gen') {
      spouseTxt = clean((await page.locator(`.p-node[data-sid^="${fam.S2.id}-"]`).allTextContents()).join(''))
    } else {
      spouseTxt = clean(await page.locator(view.inside(fam.S2.id)).first().evaluate(el => el.textContent || '').catch(() => ''))
    }
    ok(spouseTxt.includes(clean(`快测${view.prefix}继室`)), '保存后图自动刷新：新配偶出现在成员节点旁')

    // ---- 7) 下·加儿子 / 女儿 ----
    ok(await ensureSelected(page, view, fam.S2.id, fam.S2), `选中 S2：${fam.S2.name}`)
    await page.locator('.quick-btn-down').click(); await sleep(250)
    ok(await page.locator('.quick-btn-son').count() === 1 && await page.locator('.quick-btn-daughter').count() === 1, '下·子女：展开「儿子 / 女儿」两个入口')
    await page.locator('.quick-btn-son').click(); await sleep(600)
    ok(clean(await dialogs(page).first().locator('.el-dialog__title').innerText()) === '新增儿子', '下·儿子：打开成员弹窗（新增儿子）')
    ok(clean(await field(page, '性别').innerText()).includes('男'), '儿子：性别预填「男」')
    await fillField(page, '名', `快测${view.prefix}孙`)
    await saveDialog(page)
    const son = await waitFor(async () => {
      const list = await allMembers()
      const s = list.find(m => m.name === `李快测${view.prefix}孙`)
      return s && s.gender === 1 && s.father_id === fam.S2.id && s.mother_spouse_id === fam.SP.id && s.generation === 3 ? s : null
    }, 12000)
    ok(!!son, '儿子落库（男/生父=S2/生母=正配/第3世）')

    ok(await ensureSelected(page, view, fam.S2.id, fam.S2), `选中 S2：${fam.S2.name}`)
    await page.locator('.quick-btn-down').click(); await sleep(250)
    await page.locator('.quick-btn-daughter').click(); await sleep(600)
    ok(clean(await dialogs(page).first().locator('.el-dialog__title').innerText()) === '新增女儿', '下·女儿：打开成员弹窗（新增女儿）')
    ok(clean(await field(page, '性别').innerText()).includes('女'), '女儿：性别预填「女」')
    await fillField(page, '名', `快测${view.prefix}孙女`)
    await saveDialog(page)
    const dau = await waitFor(async () => {
      const list = await allMembers()
      const s = list.find(m => m.name === `李快测${view.prefix}孙女`)
      return s && s.gender === 2 && s.father_id === fam.S2.id && s.generation === 3 ? s : null
    }, 12000)
    ok(!!dau, '女儿落库（女/生父=S2/第3世）')
    if (son && dau) {
      ok((await page.locator(view.node(son.id)).count()) > 0 && (await page.locator(view.node(dau.id)).count()) > 0, '保存后图自动刷新：新儿子/女儿节点出现')
      if (view.key !== 'text') await resetView(page, view)
      const ids = [fam.C1.id, son.id, dau.id]
      const xs = []
      for (const id of ids) {
        await ensureRendered(page, view, id, id === son.id ? son : id === dau.id ? dau : fam.C1)
        const pt = await contentXY(page, view, id)
        xs.push(pt ? Math.round(pt.x) : null)
      }
      const asc = xs.every((v, i) => i === 0 || (v != null && xs[i - 1] != null && v > xs[i - 1]))
      const desc = xs.every((v, i) => i === 0 || (v != null && xs[i - 1] != null && v < xs[i - 1]))
      ok(view.childOldLeft ? asc : desc, `子女长幼序正确：长孙→孙→孙女（x=${xs.join(view.childOldLeft ? ' < ' : ' > ')}）`)
    }

    // ---- 8) 女性成员加女儿：生母=当前、谱外生父=女婿姓名 ----
    ok(await ensureSelected(page, view, fam.F.id, fam.F), `选中女性成员：${fam.F.name}`)
    await page.locator('.quick-btn-down').click(); await sleep(250)
    await page.locator('.quick-btn-daughter').click(); await sleep(600)
    await fillField(page, '名', `快测${view.prefix}外孙女`)
    await saveDialog(page)
    const fdau = await waitFor(async () => {
      const list = await allMembers()
      const s = list.find(m => m.name === `李快测${view.prefix}外孙女`)
      return s && s.mother_id === fam.F.id && s.father_id === 0 && s.gender === 2 && s.generation === 2 && s.birth_father_text === `王快测${view.prefix}婿` ? s : null
    }, 12000)
    ok(!!fdau, '女性加女儿落库：生母=当前、谱外生父=女婿姓名、女、第2世')

    // ---- 9) 拖动 / 缩放跟随 / 点空白取消 ----
    ok(await ensureSelected(page, view, fam.S2.id, fam.S2), `选中 S2：${fam.S2.name}`)
    if (view.key === 'text') {
      // 纯文字图内容小于视口时拖不动（虚拟滚动到边界），先复位到 1:1 再滚到目标
      await resetView(page, view)
      await textLocate(page, fam.S2.id, false)
    }
    const nb1 = await page.locator(view.node(fam.S2.id)).first().boundingBox()
    const ub1 = await page.locator('.quick-btn-up').boundingBox()
    const bp = await blankPoint(page)
    const sx = bp.x, sy = bp.y
    let dragDx = 110, dragDy = 50
    if (view.key === 'text') {
      const sl = await page.locator('.canvas-wrap').evaluate(el => ({ sl: el.scrollLeft, st: el.scrollTop, max: el.scrollWidth - el.clientWidth, maxH: el.scrollHeight - el.clientHeight }))
      dragDx = sl.sl > 10 ? 110 : (sl.sl < sl.max - 10 ? -110 : 0)
      dragDy = sl.st > 10 ? 60 : (sl.st < sl.maxH - 10 ? -60 : 0)
    }
    await page.mouse.move(sx, sy); await page.mouse.down()
    await page.mouse.move(sx + dragDx, sy + dragDy, { steps: 8 }); await page.mouse.up()
    await sleep(600)
    const nb2 = await page.locator(view.node(fam.S2.id)).first().boundingBox()
    const ub2 = await page.locator('.quick-btn-up').boundingBox()
    const moved = nb1 && nb2 && (Math.abs(nb2.x - nb1.x) > 30 || Math.abs(nb2.y - nb1.y) > 30)
    ok(!!moved, `拖动平移生效（节点位移 ${Math.round(nb2?.x - nb1?.x)},${Math.round(nb2?.y - nb1?.y)}）`)
    ok(!!nb1 && !!nb2 && !!ub1 && !!ub2 && Math.abs((ub2.x - ub1.x) - (nb2.x - nb1.x)) < 2 && Math.abs((ub2.y - ub1.y) - (nb2.y - nb1.y)) < 2, '拖动时方位按钮跟随节点')
    ok(!(await dialogs(page).count()) && await page.locator('.quick-layer').count() === 1, '拖动后不误弹资料卡、选中态仍在')
    const wBefore = (await page.locator(view.node(fam.S2.id)).first().boundingBox()).width
    const btnWBefore = (await page.locator('.quick-btn-up').boundingBox()).width
    const nbNow = await page.locator(view.node(fam.S2.id)).first().boundingBox()
    await page.mouse.move(nbNow.x + nbNow.width / 2, nbNow.y + nbNow.height / 2)
    await page.mouse.wheel(0, -700); await sleep(600)
    const wAfter = (await page.locator(view.node(fam.S2.id)).first().boundingBox()).width
    const btnWAfter = (await page.locator('.quick-btn-up').boundingBox()).width
    ok(wAfter > wBefore * 1.05, `滚轮缩放生效（节点宽 ${Math.round(wBefore)} → ${Math.round(wAfter)}）`)
    ok(Math.abs(btnWAfter - btnWBefore) < 1 && Math.abs(btnWAfter - 62) < 1, '方位按钮保持屏幕像素尺寸（不随缩放变形）')
    const bp2 = await blankPoint(page)
    await page.mouse.click(bp2.x, bp2.y); await sleep(500)
    ok(await page.locator('.quick-layer').count() === 0 && await page.locator('.quick-selected-ring').count() === 0, '点空白处取消选中（按钮/高亮消失）')

    ok(errs.length === 0, `浏览器无 JS 报错${errs.length ? '：' + errs.slice(0, 3).join(' | ') : ''}`)
  } finally {
    await ctx.close()
  }

  // ---- 10) 触屏 tap ----
  const touch = await newPage({ viewport: { width: 1200, height: 900 }, hasTouch: true, isMobile: true })
  try {
    const { page, errs } = touch
    await gotoView(page, view)
    await locateNode(page, view, fam.S2.id, fam.S2)
    await page.locator(view.node(fam.S2.id)).first().tap()
    await sleep(600)
    ok(await page.locator('.quick-layer').count() === 1, `触屏：轻点节点进入选中态（${view.label}）`)
    await page.locator('.quick-btn-down').tap(); await sleep(300)
    ok(await page.locator('.quick-btn-daughter').count() === 1, '触屏：轻点「＋子女」展开儿子/女儿')
    await page.locator('.quick-btn-daughter').tap(); await sleep(600)
    ok(await dialogs(page).count() === 1, '触屏：轻点「＋女儿」打开新增弹窗')
    await page.keyboard.press('Escape'); await sleep(400)
    await closeDialogs(page)
    ok(errs.length === 0, `触屏页无 JS 报错${errs.length ? '：' + errs.slice(0, 2).join(' | ') : ''}`)
  } finally {
    await touch.ctx.close()
  }

  await api('PUT', '/settings/family-surname', { tree_quick_add: false })
  const removed = await cleanupTestMembers()
  console.log('清理测试成员', removed, '个')
}

const todo = VIEWS.filter(v => !ONLY || v.key === ONLY)
for (const v of todo) {
  try { await runView(v) } catch (e) {
    console.log(`❌ ${v.label} 流程异常：${String(e && e.stack || e).slice(0, 600)}`)
    fail.push(`${v.label} 流程异常`)
    await api('PUT', '/settings/family-surname', { tree_quick_add: false }).catch(() => {})
    await cleanupTestMembers().catch(() => {})
  }
}
await b.close()
await api('PUT', '/settings/family-surname', { tree_quick_add: false }).catch(() => {})
console.log(fail.length ? `\n=== 有失败项：${fail.length} ===\n` + fail.join('\n') : '\n=== 全部通过 ===')
process.exit(fail.length ? 1 : 0)
