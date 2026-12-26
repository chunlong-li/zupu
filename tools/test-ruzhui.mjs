// 入赘/赘婿 + 主根选择回归测试（node tools/test-ruzhui.mjs）
//   ① 入赘标记复用 clan_type（不新增字段），兼容 入赘/入贅/招赘/赘婿；
//   ② 妻由「他的子女的 mother_id」推断（多个生母取子女最多者）；
//   ③ 主根：每个纪别只一个主根（世代最上 → 支系最大 → id 最小），入赘不算根；
//      老数据单根仍返回该根（不改老显示）。
import { isRuzhui, ruzhuiWifeId, ruzhuiShortLabel, ruzhuiText, isRuzhuiSuspect, ruzhuiSuspectWife, ruzhuiSuspectIds } from '../frontend/src/utils/ruzhui.js'
import { pickMainRootIds } from '../frontend/src/utils/mainRoot.js'

let failed = 0
const ok = (cond, msg) => { if (cond) console.log('✅ ' + msg); else { console.error('❌ ' + msg); failed++ } }

for (const ct of ['入赘', '入贅', '招赘', '赘婿', '赘婿']) ok(isRuzhui({ clan_type: ct }), `clan_type=${ct} 视为入赘`)
for (const ct of ['本生', '嗣子', '兼祧', '养子', '出继外姓', '']) ok(!isRuzhui({ clan_type: ct }), `clan_type=${ct} 不算入赘`)

// 妻推断：子女 father_id=入赘者，mother_id=本谱女性
{
  const list = [
    { id: 1, name: '王赘', gender: 1, clan_type: '入赘' },
    { id: 2, name: '李女', gender: 2, surname: '李', clan_type: '本生' },
    { id: 3, name: '王儿', gender: 1, father_id: 1, mother_id: 2 },
    { id: 4, name: '王二', gender: 1, father_id: 1, mother_id: 2 }
  ]
  ok(ruzhuiWifeId(list[0], list) === 2, '妻据子女 mother_id 推断 = 李女')
  ok(ruzhuiShortLabel(list[0], list) === '入赘李氏', '关系格短标签 = 入赘李氏')
  ok(/入赘李氏（妻李女）/.test(ruzhuiText(list[0], list)), '资料格 = 入赘李氏（妻李女）')
}

// 自动识别「疑似入赘（赘婿）未标入赘」：
//   男 + 无本谱生父 + 有子女且子女母亲为本谱女性 + clan_type 未标入赘 + 未被过继。
{
  const base = () => [
    { id: 10, name: '王赘', gender: 1, father_id: 0, clan_type: '本生', birth_father_text: '城外王氏' },
    { id: 11, name: '李秀', gender: 2, surname: '李', clan_type: '本生' },
    { id: 12, name: '王甲', gender: 1, father_id: 10, mother_id: 11 },
    { id: 13, name: '王乙', gender: 1, father_id: 10, mother_id: 11 }
  ]
  let list = base()
  ok(isRuzhuiSuspect(list[0], list), '男+无生父+子女母亲为本谱女性+本生 → 疑似入赘')
  ok(ruzhuiSuspectWife(list[0], list)?.id === 11, '疑似入赘命中的妻 = 李秀（据子女生母）')
  ok(ruzhuiSuspectIds(list).has(10), '批量识别（列表标签）包含该成员')

  list = base(); list[0].father_id = 99
  ok(!isRuzhuiSuspect(list[0], list), '有本谱生父 → 不提示')

  list = base(); list[0].gender = 2
  ok(!isRuzhuiSuspect(list[0], list), '女性成员 → 不提示')

  list = base(); list[0].clan_type = '入赘'
  ok(!isRuzhuiSuspect(list[0], list), '已标入赘 → 不提示')

  list = base().filter(x => x.father_id !== 10)
  ok(!isRuzhuiSuspect(list[0], list), '没有子女 → 不提示')

  list = base().map(x => (x.id === 12 || x.id === 13) ? { ...x, mother_id: 0 } : x)
  ok(!isRuzhuiSuspect(list[0], list), '子女无生母（mother_id=0）→ 不提示')

  list = base().concat([{ id: 14, name: '男丁', gender: 1, clan_type: '本生' }])
    .map(x => (x.id === 12 || x.id === 13) ? { ...x, mother_id: 14 } : x)
  ok(!isRuzhuiSuspect(list[0], list), '子女母亲指向男性成员（非本谱女性）→ 不提示')

  list = base(); list[0].adoptions = [{ father_id: 99, kind: '嗣父' }]
  ok(!isRuzhuiSuspect(list[0], list), '已被过继（有嗣父）→ 不提示')

  list = base()
  ok(list[0].birth_father_text && isRuzhuiSuspect(list[0], list), '生父在谱外（birth_father_text 有值）仍提示')
}

// 主根：2 个无父内纪成员（非入赘）→ 只挑一个主根（支系大的）
{
  const list = [
    { id: 1, generation: 1, record_type: '内纪', clan_type: '本生' },
    { id: 2, generation: 1, record_type: '内纪', clan_type: '本生' },
    { id: 3, generation: 2, record_type: '内纪', clan_type: '本生', father_id: 1 }
  ]
  const mains = pickMainRootIds(list)
  ok(mains.size === 1 && mains.has(1), '多根（非入赘）：只取支系大的 1 为主根')
}

// 入赘不算根；只剩入赘根时没有主根
{
  const list = [
    { id: 1, generation: 1, record_type: '内纪', clan_type: '入赘' },
    { id: 2, generation: 2, record_type: '内纪', clan_type: '本生', father_id: 1 }
  ]
  const mains = pickMainRootIds(list)
  ok(mains.size === 0, '只有入赘根 → 没有「始祖」主根')
}

// 老数据单根：仍返回该根（改前显示不变）
{
  const list = [
    { id: 1, generation: 1, record_type: '内纪', clan_type: '本生' },
    { id: 2, generation: 2, record_type: '内纪', clan_type: '本生', father_id: 1 }
  ]
  const mains = pickMainRootIds(list)
  ok(mains.size === 1 && mains.has(1), '单根老数据：主根仍是 1（始祖不变）')
}

// 跨纪：内纪第一人父亲在外纪 → 仍是内纪主根（老口径「始祖」不变）
{
  const list = [
    { id: 1, generation: 0, record_type: '外纪', clan_type: '本生' },
    { id: 2, generation: 1, record_type: '内纪', clan_type: '本生', father_id: 1 }
  ]
  const mains = pickMainRootIds(list)
  ok(mains.has(1) && mains.has(2), '外纪/内纪各有一个主根（跨纪开基不变）')
}

if (failed) { console.error(`\n❌ ${failed} 项失败`); process.exit(1) }
console.log('\n=== 全部通过 ===')
