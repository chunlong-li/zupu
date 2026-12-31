// 生卒/配偶名稱开关单测（node --test frontend/tests/）
// 问题3 回归：生卒开关关后各视图都不显示——
//   · load 每次向服务器复核（旧实现模块缓存永不失效：垂珠页关了生卒，
//     切到牒记/树图仍读到缓存的「开」，生卒照常显示）；
//   · save 成功后才更新共享状态，失败不污染；
//   · 设置值布尔/字符串（true/false、"1"/"0"、"true"/"false"）都认。
import { test } from 'node:test'
import assert from 'node:assert/strict'
import {
  parseSwitchValue, loadShowBirthDeath, saveShowBirthDeath,
  syncShowBirthDeath, showBirthDeathState, birthDeathStatusText, countDatedMembers,
  _resetBirthDeathCache, _setBirthDeathApiForTest
} from '../src/utils/birthDeathSetting.js'
import { concreteLifeDates } from '../src/utils/dateFormat.js'
import { spouseDisplayName } from '../src/utils/spouseDisplay.js'
import { renumberSheetsForWushi } from '../src/utils/wushiRenumber.js'

test('parseSwitchValue：布尔/字符串/数字/缺失', () => {
  assert.equal(parseSwitchValue(true, false), true)
  assert.equal(parseSwitchValue(false, true), false)
  assert.equal(parseSwitchValue('1', false), true)
  assert.equal(parseSwitchValue('0', true), false)
  assert.equal(parseSwitchValue('true', false), true)
  assert.equal(parseSwitchValue('false', true), false)
  assert.equal(parseSwitchValue(1, false), true)
  assert.equal(parseSwitchValue(0, true), false)
  assert.equal(parseSwitchValue(undefined, true), true)   // 缺失用默认（生卒/世系圖默认开）
  assert.equal(parseSwitchValue(undefined, false), false) // 配偶名稱默认关
  assert.equal(parseSwitchValue(null, true), true)
  assert.equal(parseSwitchValue('', true), true)
})

test('load 每次复核服务器：垂珠关生卒后切视图读到关', async () => {
  _resetBirthDeathCache()
  let server = true
  _setBirthDeathApiForTest({
    get: async () => ({ data: { chuizhu_show_death_year: server } }),
    put: async (url, body) => { server = body.chuizhu_show_death_year; return { data: {} } }
  })
  assert.equal(await loadShowBirthDeath(), true)
  // 垂珠页自己的开关直接改了服务器（不经 BirthDeathSwitch 组件）
  server = false
  assert.equal(await loadShowBirthDeath(), false, '缓存不得盖住服务器新值')
  assert.equal(showBirthDeathState.value, false)
  // 服务器回字符串格式也认
  _setBirthDeathApiForTest({
    get: async () => ({ data: { chuizhu_show_death_year: '0' } }),
    put: async () => ({ data: {} })
  })
  assert.equal(await loadShowBirthDeath(), false)
})

test('save 即时生效；服务器失败本地生效不回滚', async () => {
  _resetBirthDeathCache()
  syncShowBirthDeath(true)
  let fail = false
  _setBirthDeathApiForTest({
    get: async () => ({ data: { chuizhu_show_death_year: true } }),
    put: async () => { if (fail) throw new Error('403'); return { data: {} } }
  })
  await saveShowBirthDeath(false)
  assert.equal(showBirthDeathState.value, false)
  fail = true
  await assert.rejects(() => saveShowBirthDeath(true))
  assert.equal(showBirthDeathState.value, true, '保存失败仍本地生效，不回滚成不管用')
})

test('load 失败不毒化缓存：下次仍复核', async () => {
  _resetBirthDeathCache()
  let fail = true
  _setBirthDeathApiForTest({
    get: async () => { if (fail) throw new Error('net'); return { data: { chuizhu_show_death_year: false } } },
    put: async () => ({ data: {} })
  })
  assert.equal(await loadShowBirthDeath(), true) // 失败回落默认开
  fail = false
  assert.equal(await loadShowBirthDeath(), false)
})

test('配偶名稱开关：关=王氏，开=本人姓名（三种数据形状）', () => {
  // 后端垂珠形状
  assert.equal(spouseDisplayName({ name: '王氏', personal_name: '王秀兰' }, false), '王氏')
  assert.equal(spouseDisplayName({ name: '王氏', personal_name: '王秀兰' }, true), '王秀兰')
  // 原始配偶记录
  assert.equal(spouseDisplayName({ surname: '王', given_name: '秀兰', name: '王秀兰' }, false), '王氏')
  assert.equal(spouseDisplayName({ surname: '王', given_name: '秀兰', name: '王秀兰' }, true), '王秀兰')
  // 只有全名（老导入）：关时也要推出姓，不能原样写全名
  assert.equal(spouseDisplayName({ name: '王秀兰' }, false), '王氏')
  assert.equal(spouseDisplayName({ name: '王秀兰' }, true), '王秀兰')
  assert.equal(spouseDisplayName({ name: '氏' }, false), '氏')
  assert.equal(spouseDisplayName(null, false), '')
  // given_name 为空、name 只记「王氏」：开本人姓名也保持王氏，不掉成单字「王」
  assert.equal(spouseDisplayName({ surname: '王', given_name: '', name: '王氏' }, true), '王氏')
  assert.equal(spouseDisplayName({ surname: '王', given_name: '', name: '王氏' }, false), '王氏')
  assert.equal(spouseDisplayName({ surname: '王', given_name: '氏', name: '王氏' }, true), '王氏')
  assert.equal(spouseDisplayName({ surname: '王', given_name: '秀兰', name: '王氏' }, true), '王秀兰')
})

test('世系圖页数变化原地重排页码（不清空 sheets、不卸载子组件）', () => {
  const sheets = [
    { kind: 'preface', pageNo: 1 },
    { kind: 'chart', pageNo: 2 },
    { kind: 'bio', pageNo: 3, right: [{ id: 11 }], left: [{ id: 12 }] },
    { kind: 'bio', pageNo: 4, right: [{ id: 13 }], left: [] }
  ]
  // 世系圖插在第 2 页之前（wushiPos=1）、占 5 页 → 其后页码 +5
  let bioMap = renumberSheetsForWushi(sheets, 1, 5)
  assert.deepEqual(sheets.map(s => s.pageNo), [1, 7, 8, 9])
  assert.deepEqual(bioMap, { 11: 8, 12: 8, 13: 9 })
  // 关世系圖（占 0 页）→ 页码恢复连续
  bioMap = renumberSheetsForWushi(sheets, 1, 0)
  assert.deepEqual(sheets.map(s => s.pageNo), [1, 2, 3, 4])
  assert.deepEqual(bioMap, { 11: 3, 12: 3, 13: 4 })
  // 世系圖在最后（wushiPos = sheets.length）→ 前面页码不变
  renumberSheetsForWushi(sheets, sheets.length, 5)
  assert.deepEqual(sheets.map(s => s.pageNo), [1, 2, 3, 4])
})

// localStorage 桩（node 无此全局）：本地覆盖/自愈路径用
function stubLocalStorage() {
  const map = new Map()
  globalThis.localStorage = {
    getItem: (k) => (map.has(k) ? map.get(k) : null),
    setItem: (k, v) => map.set(k, String(v)),
    removeItem: (k) => map.delete(k)
  }
  return map
}

test('竞态：挂载复核在途时用户切换，旧复核不得冲回', async () => {
  stubLocalStorage(); _resetBirthDeathCache(); syncShowBirthDeath(true)
  let resolveGet
  _setBirthDeathApiForTest({
    get: () => new Promise((r) => { resolveGet = r }),
    put: async () => ({ data: {} })
  })
  const pending = loadShowBirthDeath() // 挂载复核（服务器当时还是开）
  await saveShowBirthDeath(false)      // 用户立刻关掉
  assert.equal(showBirthDeathState.value, false)
  resolveGet({ data: { chuizhu_show_death_year: true } }) // 旧复核后到
  assert.equal(await pending, false, '旧复核结果作废，以用户切换为准')
  assert.equal(showBirthDeathState.value, false, '开关不得自己跳回去')
})

test('load 失败不冲开已关的开关', async () => {
  stubLocalStorage(); _resetBirthDeathCache(); syncShowBirthDeath(false)
  _setBirthDeathApiForTest({
    get: async () => { throw new Error('net') },
    put: async () => ({ data: {} })
  })
  assert.equal(await loadShowBirthDeath(), false)
  assert.equal(showBirthDeathState.value, false)
})

test('保存失败本地持久；下次 load 自愈回写服务器并清覆盖', async () => {
  const ls = stubLocalStorage(); _resetBirthDeathCache(); syncShowBirthDeath(true)
  let fail = true; const puts = []
  _setBirthDeathApiForTest({
    get: async () => ({ data: { chuizhu_show_death_year: true } }),
    put: async (url, body) => { puts.push(body.chuizhu_show_death_year); if (fail) throw new Error('403'); return { data: {} } }
  })
  await assert.rejects(() => saveShowBirthDeath(false))
  assert.equal(showBirthDeathState.value, false, '保存失败仍本地生效')
  assert.equal(ls.get('show_birth_death_override'), '0')
  // 权限恢复后 load：回写一次并清覆盖，之后认服务器
  fail = false
  assert.equal(await loadShowBirthDeath(), false)
  assert.deepEqual(puts, [false, false])
  assert.equal(ls.has('show_birth_death_override'), false, '自愈后清本地覆盖')
})

test('本地覆盖回写仍失败：保留覆盖且本会话只试一次', async () => {
  const ls = stubLocalStorage(); _resetBirthDeathCache()
  ls.set('show_birth_death_override', '0')
  let puts = 0
  _setBirthDeathApiForTest({
    get: async () => ({ data: { chuizhu_show_death_year: true } }),
    put: async () => { puts++; throw new Error('403') }
  })
  assert.equal(await loadShowBirthDeath(), false)
  assert.equal(await loadShowBirthDeath(), false)
  assert.equal(puts, 1, '不得每挂载一次就 PUT 一次')
  assert.equal(ls.get('show_birth_death_override'), '0')
  delete globalThis.localStorage
})

test('开关即时反馈文案与有日期人数（标记型已故不算有日期）', () => {
  assert.equal(birthDeathStatusText(true), '显示中')
  assert.equal(birthDeathStatusText(false), '已隐藏')
  assert.equal(countDatedMembers([
    { death_era: '已故' },                                  // 只有标记：打开也不写裸卒
    { birth_gregorian: '1950-01-02', birth_hour: '午' },
    { death_ganzhi: '甲子' },
    { birth_era: '不详', death_era: '失考' },
    {}
  ]), 2)
  assert.equal(countDatedMembers(null), 0)
})

test('concreteLifeDates：含时辰、干支兜底、标记型不写裸卒', () => {
  assert.equal(concreteLifeDates({ birth_gregorian: '1950-01-02', birth_calendar: 'solar', birth_hour: '午', death_era: '已故' }),
    '生於公元1950年1月2日午时')
  assert.equal(concreteLifeDates({ birth_ganzhi: '甲子', death_ganzhi: '乙丑年' }), '生於甲子年 — 卒於乙丑年')
  assert.equal(concreteLifeDates({ death_era: '失考' }), '', '无具体日期不写裸卒/卒失考')
  assert.equal(concreteLifeDates({}), '')
})
