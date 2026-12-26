// 排行/长幼排序回归测试（node tools/test-rank-order.mjs）
// 覆盖：
//   ① 前端公共口径 utils/rank.js（所有世系视图共用）：行一/长子/十二/廿三/阿拉伯数字都能解析；
//   ② 传代树页面 index.html 的同辈自动重排：有排行时不被出生年重排覆盖、无排行时仍按出生年排；
//      拖动后 normalizeRanks 把新次序锁定为 1..n，保存档案不会再被按出生年翻回去。
import fs from 'node:fs'
import { rankNum, birthKey, cnNumeralValue, compareSiblings } from '../frontend/src/utils/rank.js'

let failed = 0
const ok = (cond, msg) => { if (cond) console.log('✅ ' + msg); else { console.error('❌ ' + msg); failed++ } }

// ── ① 公共口径
const rankCases = {
  '': null, '行一': 1, '行二': 2, '行十': 10, '行十一': 11, '行十五': 15, '行二十': 20, '行廿三': 23,
  '行12': 12, '12': 12, '长子': 1, '長子': 1, '次子': 2, '独子': null, 'unknown': null,
  '三': 3, '三子': 3, '十二': 12, '十五': 15, '二十': 20, '廿三': 23, '幼': 99, '末': 99, '0': null
}
for (const [input, want] of Object.entries(rankCases)) {
  const got = rankNum(input)
  ok(got === want, `rankNum(${JSON.stringify(input)}) = ${want}（实际 ${got}）`)
}
ok(cnNumeralValue('二十三') === 23 && cnNumeralValue('十一') === 11 && cnNumeralValue('卅') === 30, '中文数字：二十三/十一/卅')
ok(birthKey({ birth_gregorian: '1980-05-20' }) === 19800520, 'birthKey 公历 1980-05-20')
ok(birthKey({ birth_lunar: '一九八〇年四月初七' }) === null, 'birthKey 汉字农历不误解析（返回 null）')
ok(birthKey({ birth_gregorian: '民国20年' }) === 19310000, 'birthKey 民国纪年（1911+20）')

// 排行优先于出生、出生优先于 id
{
  const a = { id: 1, rank: '行二', birth_gregorian: '1920-01-01' }
  const b = { id: 2, rank: '行一', birth_gregorian: '1930-01-01' }
  ok(compareSiblings(b, a) < 0, '排行优先：行一（即使晚生）排在行二前')
  const c = { id: 3, rank: '', birth_gregorian: '1930-01-01' }
  const d = { id: 4, rank: '', birth_gregorian: '1920-01-01' }
  ok(compareSiblings(d, c) < 0, '无排行：出生早的在前')
  const e = { id: 5, rank: '', birth_gregorian: '' }
  const f = { id: 6, rank: '', birth_gregorian: '' }
  ok(compareSiblings(e, f) < 0, '无排行无出生：id 小的在前')
  ok(compareSiblings(b, c) < 0, '有排行的排在没有排行之前')
}

// ── ② 传代树页面（index.html）的同辈排序逻辑
const html = fs.readFileSync(new URL('../frontend/public/zupu-test/index.html', import.meta.url), 'utf8')
const p0 = html.indexOf('/* 中文数字 → 数值')
const p1 = html.indexOf('/* ---------- ② 数据层', p0)
if (p0 < 0 || p1 < 0) { console.error('❌ 无法从 index.html 提取排行/同辈排序代码'); process.exit(1) }
const py0 = html.indexOf('function parseYear(v){')
const py1 = html.indexOf('\n}', py0)
const src = html.slice(py0, py1 + 2) + '\n' + html.slice(p0, p1)
const make = () => new Function(src + '\nreturn { rankNumOf, cnNumeralValue, siblingHasRank, normalizeRanks, sortSiblings, sortSiblingsByBirth, parseYear }')()
const H = make()

ok(H.rankNumOf({ rank: '行一' }) === 1 && H.rankNumOf({ rank: '长子' }) === 1 && H.rankNumOf({ rank: '十二' }) === 12 && H.rankNumOf({ rank: '12' }) === 12,
  '传代树 rankNumOf：行一/长子/十二/12 与公共口径一致')
ok(H.rankNumOf({ rank: '' }) === null && H.rankNumOf({ rank: '无' }) === null, '传代树 rankNumOf：无排行返回 null')

// 有排行：保存档案（补填/已有出生年）不按出生年重排
{
  const p = { children: [
    { id: 'a', rank: '行一', birth: '1930' },
    { id: 'b', rank: '行二', birth: '1920' },
    { id: 'c', rank: '行三', birth: '1925' }
  ] }
  const changed = H.sortSiblings(p)
  ok(changed === false && p.children.map(x => x.id).join(',') === 'a,b,c', '有排行：保存档案不按出生年重排（行一仍在最左）')
  ok(H.siblingHasRank(p) === true, 'siblingHasRank：有排行')
}

// 无排行：仍按出生年自动排（保留原功能）
{
  const p = { children: [
    { id: 'a', rank: '', birth: '1930' },
    { id: 'b', rank: '', birth: '1920' },
    { id: 'c', rank: '', birth: '' }
  ] }
  const changed = H.sortSiblings(p)
  ok(changed === true && p.children.map(x => x.id).join(',') === 'b,a,c', '无排行：仍按出生年自动排（1920→1930→无生年）')
}

// 拖动换序：normalizeRanks 锁定新次序；随后保存档案不再翻回去
{
  const p = { children: [
    { id: 'a', rank: '', birth: '1930' },
    { id: 'b', rank: '', birth: '1920' },
    { id: 'c', rank: '', birth: '1925' }
  ] }
  // 模拟拖动：把 c 放到最左
  const me = p.children.splice(2, 1)[0]
  p.children.splice(0, 0, me)
  H.normalizeRanks(p)
  ok(p.children.map(x => x.rank).join(',') === '1,2,3', '拖动后同辈排行归一为 1..n')
  const changed = H.sortSiblings(p)
  ok(changed === false && p.children.map(x => x.id).join(',') === 'c,a,b', '拖动后保存档案不会被出生年重排翻回去')
}

// 显式「按出生年重排」：忽略已有排行强制按出生年排，并归一排行
{
  const p = { children: [
    { id: 'a', rank: '1', birth: '1930' },
    { id: 'b', rank: '2', birth: '1920' },
    { id: 'c', rank: '3', birth: '1925' }
  ] }
  const changed = H.sortSiblingsByBirth(p)
  ok(changed === true && p.children.map(x => x.id).join(',') === 'b,c,a', '显式按出生年重排：强制按出生年排序')
  ok(p.children.map(x => x.rank).join(',') === '1,2,3', '显式按出生年重排：排行归一为新次序')
}

console.log(failed ? '\n=== 有失败项：' + failed + ' ===' : '\n=== 全部通过 ===')
process.exit(failed ? 1 : 0)
