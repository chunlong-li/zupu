// 传代树世代推算回归测试（node tools/test-zupu-generation.mjs）
// 直接从 frontend/public/zupu-test/index.html 抠出 computeGenerations / genTitle 两段在 Node 里跑，
// 验证：世系（父→子）/族谱记录世代为权威；字辈只在没有父系世代时作回退；字辈与世系冲突只提示不改世代。
import fs from 'node:fs'

const html = fs.readFileSync(new URL('../frontend/public/zupu-test/index.html', import.meta.url), 'utf8')
const i0 = html.indexOf('function computeGenerations(){')
const i1 = html.indexOf('/* 序列化前清理', i0)
if (i0 < 0 || i1 < 0) { console.error('❌ 无法从 index.html 提取世代推算代码'); process.exit(1) }
const src = html.slice(i0, i1)

function run(tree, famSur = '') {
  // PR #14 起字辈派语支持「起始世代」：抽取的 computeGenerations/genTitle 会调 zbStart()/ziAtGen()
  const zbStart = () => {
    const v = Math.trunc(Number(tree && tree.zibeiStart))
    return (Number.isFinite(v) && v >= 1) ? v : 1
  }
  const ziAtGen = (gen, list) => {
    const zb = Array.isArray(list) ? list : (Array.isArray(tree.zibei) ? tree.zibei : [])
    return zb[gen - zbStart()] || ''
  }
  const fn = new Function(
    'treeData', 'FAM_SUR', 'genLabel', 'genOffset', 'findParent', 'dispName', 'zbStart', 'ziAtGen',
    src + '\nreturn { computeGenerations, genTitle };'
  )
  return fn(tree, famSur, g => g + '代', () => 0, () => null, s => s, zbStart, ziAtGen)
}

let failed = 0
function assert(cond, msg) {
  if (cond) console.log('✅ ' + msg)
  else { console.error('❌ ' + msg); failed++ }
}
function node(id, name, extra = {}) {
  return { id, name, spouses: [], expanded: true, children: [], ...extra }
}

const ZB = ['高', '瞻', '祁', '见', '祐']

// ── 场景 1：名字含字辈字「见」，但按父系是第 2 代 → 世代按世系 2，冲突只标记
{
  const tree = { id: 'root', name: '李氏', zibei: ZB, children: [
    node('a', '李大山', { gen: 1, children: [
      node('b', '李见山', { gen: 2, gw: '见', children: [
        node('c', '李瞻山', { children: [node('d', '李祁远')] }),
      ] }),
    ] }),
  ] }
  const before = JSON.stringify(tree)
  const { computeGenerations, genTitle } = run(tree, '李')
  const G = computeGenerations()
  assert(G.get('a').gen === 1 && G.get('a').src === 'base', '根节点按族谱记录世代 = 1（base）')
  assert(G.get('b').gen === 2 && G.get('b').src === 'parent', '名字含「见」但按父系 = 2（不被字辈改成 4）(got ' + G.get('b').gen + ')')
  assert(G.get('b').conflict === 4 && G.get('b').conflictZi === '见', '冲突记录：字辈「见」= 4，仅提示')
  assert(/字辈与世系不一致/.test(genTitle(G.get('b'), node('b', '李见山'))), 'tooltip 明确提示「字辈与世系不一致」，并按世系显示')
  assert(G.get('c').gen === 3 && G.get('d').gen === 4, '后代按父+1 逐代推算：3 / 4')
  assert(JSON.stringify(tree) === before, '世代推算不改写树数据（不写 generation / 不写库）')
}

// ── 场景 2：没有父系世代信息（根上且无库内世代）→ 仍可用字辈回退
{
  const tree = { id: 'root', name: '李氏', zibei: ZB, children: [
    node('x', '李见山'),                    // 无父、无 gen → 字辈回退第 4 代
    node('y', '李清清'),                    // 字辈表外字「清」→ 不匹配
  ] }
  const { computeGenerations } = run(tree, '李')
  const G = computeGenerations()
  assert(G.get('x').gen === 4 && G.get('x').src === 'match' && G.get('x').zi === '见', '回退规则保留：无父系信息时按名字字辈「见」= 4')
  assert(G.get('y').gen === 1 && !G.get('y').conflict, '字辈表外字不误匹配（按层级兜底 = 1）')
}

// ── 场景 3：只认「名」的首字；姓和名字第二字里的字辈字不误匹配
{
  const tree = { id: 'root', name: '高氏族', zibei: ZB, children: [
    node('g1', '高甲'),                     // 姓「高」恰是字辈第 1 字
    node('g2', '高瞻'),                     // 名首「瞻」= 字辈第 2 字
    node('g3', '李山见'),                   // 名字第二字「见」不算字辈位
  ] }
  const { computeGenerations } = run(tree, '高')
  const G = computeGenerations()
  assert(!G.get('g1').conflict && G.get('g1').gen === 1, '姓「高」不被当成字辈字（高甲 = 第 1 代兜底）')
  assert(G.get('g2').gen === 2 && G.get('g2').src === 'match', '名首「瞻」= 字辈第 2 字（无父系时回退）')
  assert(G.get('g3').gen === 1, '名字第二字「见」不匹配（李山见 = 1 代兜底）')
}

// ── 场景 4：库内世代与父系不一致时，显示按世系并记录库内冲突（不改库）
{
  const tree = { id: 'root', name: '李氏', zibei: ZB, children: [
    node('a', '李大山', { gen: 1, children: [
      node('b', '李见山', { gen: 7 }),      // 库里写 7，但父系=2
    ] }),
  ] }
  const { computeGenerations } = run(tree, '李')
  const G = computeGenerations()
  assert(G.get('b').gen === 2 && G.get('b').dbConflict === 7, '显示按世系 = 2，同时记录库内世代 7 仅作提示')
  assert(tree.children[0].children[0].gen === 7, '库内/节点上的 gen 字段原样保留（推算不写回）')
}

// ── 场景 5：无父系的字辈回退不能反推祖先/别支（按支分别兜底）
{
  const tree = { id: 'root', name: '李氏', zibei: ZB, children: [
    node('a', '李大山', { gen: 1, children: [node('b', '李见山', { gen: 2 })] }),
    node('p', '李远', { children: [node('q', '李见远', { gw: '见' })] }),   // 本支无世系锚点，子名字辈字段填「见」
    node('r', '李见山'),                                       // 另一支无父系信息 → 字辈回退
  ] }
  const { computeGenerations } = run(tree, '李')
  const G = computeGenerations()
  assert(G.get('a').gen === 1 && G.get('b').gen === 2, '有族谱世代支：父 1 子 2')
  assert(G.get('p').gen === 1 && G.get('q').gen === 2, '无锚点支按层级兜底：父 1 子 2，不用子名字反推父')
  assert(G.get('q').conflict === 4, '子名「见」与世系 2 冲突仅提示')
  assert(G.get('r').gen === 4 && G.get('r').src === 'match', '独立无父系支仍可字辈回退（=4）')
}

console.log(failed ? '\n=== 有 ' + failed + ' 项失败 ===' : '\n=== 全部通过 ===')
process.exit(failed ? 1 : 0)
