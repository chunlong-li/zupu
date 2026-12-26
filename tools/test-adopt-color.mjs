// 过继「同色配对」颜色算法回归（node tools/test-adopt-color.mjs）
import { ADOPT_COLORS, adoptMarksOf, adoptRowColor, adoptRowKey, adoptDisplayRow } from '../frontend/src/utils/adoptInfo.js'

let fail = 0
const ok = (cond, msg) => { console.log((cond ? '✅ ' : '❌ ') + msg); if (!cond) fail++ }

// 同一条关系：同一 member 上多次计算同色
const m1 = { id: 9, adoptions: [{ id: 1, member_id: 9, father_id: 3, kind: '嗣父', father_name: '乙', rel_key: '9|3|嗣父|' }] }
const m2 = { id: 10, adoptions: [{ id: 2, member_id: 10, father_id: 5, kind: '嗣父', father_name: '丁', rel_key: '10|5|嗣父|' }] }
const c1 = adoptRowColor(m1, m1.adoptions[0], m1.adoptions)
const c1b = adoptRowColor({ ...m1 }, { ...m1.adoptions[0] }, m1.adoptions)
ok(c1 === c1b && c1 === ADOPT_COLORS[1 % ADOPT_COLORS.length], `同一关系两边同色（id=1 → ${c1}）`)
const c2 = adoptRowColor(m2, m2.adoptions[0], m2.adoptions)
ok(c1 !== c2, `不同关系不同色（${c1} ≠ ${c2}）`)

// 兼祧：同一人多条关系（id 相差调色板长度也会被错开）
const mj = {
  id: 11,
  adoptions: [
    { id: 10, member_id: 11, father_id: 7, kind: '嗣父', father_name: '房二', rel_key: '11|7|嗣父|' },
    { id: 20, member_id: 11, father_id: 8, kind: '嗣父', father_name: '房三', rel_key: '11|8|嗣父|' }
  ]
}
const cj1 = adoptRowColor(mj, mj.adoptions[0], mj.adoptions)
const cj2 = adoptRowColor(mj, mj.adoptions[1], mj.adoptions)
ok(cj1 !== cj2, `兼祧同一人多条关系不同色（${cj1} ≠ ${cj2}）`)
const mj2 = { ...mj, adoptions: mj.adoptions.slice().reverse() }
ok(adoptRowColor(mj2, mj2.adoptions[1], mj2.adoptions) === cj1, '关系列表换序后同一关系仍同色')

// 没有 id（老接口/旧客户端）时用稳定键哈希兜底，且跨页面稳定
const k1 = { id: 0, father_id: 3, kind: '嗣父', father_name: '乙' }
const k2 = { id: 0, father_id: 3, kind: '嗣父', father_name: '乙' }
ok(adoptRowColor({ id: 9, adoptions: [k1] }, k1, [k1]) === adoptRowColor({ id: 9, adoptions: [k2] }, k2, [k2]), '缺 id 时按稳定键得到同色')
ok(adoptRowKey({ id: 9 }, k1) === '9|3|嗣父|', '稳定键 = member_id|father_id|kind|father_text')

// 主关系口径：本谱嗣父 > 养父 > 嗣祖
const mk = (adoptions) => ({ id: 1, adoptions })
ok(adoptDisplayRow(mk([{ father_id: 0, kind: '嗣父', father_text: '谱外' }, { father_id: 2, kind: '养父', father_name: '养' }, { father_id: 3, kind: '嗣父', father_name: '嗣' }]))?.father_id === 3, '主关系优先第一个本谱嗣父')
ok(adoptDisplayRow(mk([{ father_id: 2, kind: '养父', father_name: '养' }, { father_id: 3, kind: '嗣祖', father_name: '祖' }]))?.father_id === 2, '无嗣父时取养父')
ok(adoptDisplayRow(mk([{ father_id: 3, kind: '嗣祖', father_name: '祖' }]))?.father_id === 3, '只有嗣祖时取嗣祖')
ok(adoptDisplayRow(mk([{ father_id: 0, kind: '嗣父', father_text: '谱外' }])) === null, '谱外嗣父不挂树，不算主关系')

// adoptMarksOf：主色 + 每条关系圆点（含主关系），兼祧两条不同色
const marks = adoptMarksOf({
  id: 11,
  adoptions: [
    { id: 3, member_id: 11, father_id: 7, kind: '嗣父', father_name: '房二' },
    { id: 4, member_id: 11, father_id: 8, kind: '嗣父', father_name: '房三' }
  ]
})
ok(marks.dots.length === 2 && marks.dots[0].color !== marks.dots[1].color, 'adoptMarksOf 给每条关系一个不同色圆点')
ok(marks.color === marks.dots[0].color, '主标注色 = 主关系圆点色')

// ── 兼祧挂载计划 adoptHangPlan：本人仍挂原处，其余每位本谱嗣父各一份叶副本 ──
const { adoptHangPlan } = await import('../frontend/src/utils/adoptInfo.js')
const hp = (m, has) => adoptHangPlan(m, has)

// 单嗣父（普通出继）：不变 —— 本人挂嗣父、生父侧出继副本，无额外副本
{
  const m = { id: 21, father_id: 1, adopt_father_id: 2, adoptions: [
    { id: 1, member_id: 21, father_id: 2, kind: '嗣父', father_name: 'F1' }
  ] }
  const p = hp(m)
  ok(p.bioId === 1 && p.primary && p.primary.fatherId === 2 && p.extras.length === 0 && !p.home, '单嗣父：本人挂 F1、无额外副本、无 home')
}
// 兼祧（生父 FB、嗣父 F1/F2）：本人挂 F1，F2 得到一个叶副本；每条关系颜色不同
{
  const m = { id: 22, father_id: 1, adopt_father_id: 2, adoptions: [
    { id: 11, member_id: 22, father_id: 2, kind: '嗣父', father_name: 'F1' },
    { id: 12, member_id: 22, father_id: 3, kind: '嗣父', father_name: 'F2' }
  ] }
  const p = hp(m)
  ok(p.primary && p.primary.fatherId === 2, '兼祧：本人仍挂第一位嗣父 F1（行为与改前一致）')
  ok(p.extras.length === 1 && p.extras[0].fatherId === 3, '兼祧：第二位嗣父 F2 得到一份叶副本')
  ok(p.primary.color !== p.extras[0].color, '兼祧：F1/F2 两份用各自关系颜色（可区分、各与同关系同色）')
  const dots = adoptMarksOf(m).dots
  ok(p.primary.color === dots[0].color && p.extras[0].color === dots[1].color, '兼祧：副本颜色与同色圆点一致')
  ok(p.primary.key === '22|2|嗣父|' && p.extras[0].key === '22|3|嗣父|', '兼祧：每个挂载点带自己的关系键')
  const vis = hp(m, id => id === 1 || id === 2)   // F2 不在当前筛选范围
  ok(vis.extras.length === 0 && vis.primary && vis.primary.fatherId === 2, '兼祧：不在当前视图的嗣父不挂副本（避免挂到不可见成员下）')
}
// 兼祧（嗣父=生父本人：一子兼承父房与叔房）：本人仍挂生父，home 标「入继兼」，其余叔房一份叶副本
{
  const m = { id: 23, father_id: 2, adopt_father_id: 2, adoptions: [
    { id: 21, member_id: 23, father_id: 2, kind: '嗣父', father_name: '父房' },
    { id: 22, member_id: 23, father_id: 3, kind: '嗣父', father_name: '叔房' }
  ] }
  const p = hp(m)
  ok(p.primary === null && p.home && p.home.fatherId === 2, '兼承本房：不把本人搬走，home = 生父那条关系')
  ok(p.extras.length === 1 && p.extras[0].fatherId === 3, '兼承本房：叔房得到一份叶副本')
  ok(p.home.color !== p.extras[0].color, '兼承本房：父房/叔房颜色不同')
}
// 无嗣父、只有养父（老数据）：仍按养父双挂，与改前一致
{
  const m = { id: 24, father_id: 1, adopt_father_id: 4, adoptions: [
    { id: 31, member_id: 24, father_id: 4, kind: '养父', father_name: '养' }
  ] }
  const p = hp(m)
  ok(p.primary && p.primary.fatherId === 4 && p.extras.length === 0, '单养父：与改前一致（本人挂养父）')
}
// 老接口缺 adopt_father_id：退回「首个本谱嗣父 > 养父」
{
  const m = { id: 25, father_id: 1, adoptions: [
    { id: 41, member_id: 25, father_id: 5, kind: '养父', father_name: '养' },
    { id: 42, member_id: 25, father_id: 6, kind: '嗣父', father_name: '嗣' }
  ] }
  const p = hp(m)
  ok(p.primary && p.primary.fatherId === 6 && p.extras.length === 1 && p.extras[0].fatherId === 5, '缺 adopt_father_id 时：主关系=首个本谱嗣父，其余养父也挂副本')
}
// 嗣祖不改挂载（仍跟生父、只标嗣孙）→ 不产生挂载点
{
  const m = { id: 26, father_id: 1, adoptions: [
    { id: 51, member_id: 26, father_id: 7, kind: '嗣祖', father_name: '祖' }
  ] }
  const p = hp(m)
  ok(p.primary === null && p.home === null && p.extras.length === 0, '只有嗣祖：不改树挂载（仍跟生父、标嗣孙）')
}

console.log(fail ? `\n❌ 失败 ${fail} 项` : '\n=== 全部通过 ===')
process.exit(fail ? 1 : 0)
