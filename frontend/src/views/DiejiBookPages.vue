<template>
  <div class="bp-wrap" :class="{ 'bp-embed': embedded }" ref="rootRef">
    <div class="bp-float" v-if="!embedded">
      <el-button class="bp-fab" circle title="回到顶部" @click="scrollTop">↑</el-button>
      <el-button class="bp-fab" circle title="返回" @click="goBack">←</el-button>
    </div>
    <div class="bp-bar" v-if="!embedded">
      <span class="bp-title">世系圖 · 書頁版（A3 橫版）</span>
      <span class="bp-hint">共 {{ pages.length }} 页 · 谱名「{{ tanghao }}」· 版心居中 / 书耳在右 / 一档一段、行内自右向左</span>
      <el-button size="small" @click="printAll">打印 / 另存 PDF</el-button>
    </div>
    <div v-if="loading" class="bp-hint" style="padding:12px">正在排版…</div>
    <div v-if="loadErr" class="bp-err">{{ loadErr }}</div>
    <div v-if="errMsg" class="bp-err">{{ errMsg }}</div>
    <div v-if="missingNote" class="bp-err">{{ missingNote }}</div>
    <div v-else-if="!pages.length" class="bp-hint" style="padding:20px">暂无成员数据</div>
    <div v-for="(p, pi) in pages" :key="'p' + pi" class="bp-page"
         :data-page-no="props.pageNoBase + pi" :data-vkey="pi"
         :class="{ 'page-flash': props.highlightPage != null && +props.highlightPage === props.pageNoBase + pi }">
      <BookPageChrome :title="tanghao" :meta="p.meta" :page-no="props.pageNoBase + pi" :ear-text="p.ear">
        <svg v-if="pageOn(pi)" :viewBox="`0 0 ${PAGE_W} ${PAGE_H}`" class="bp-svg" preserveAspectRatio="none">
          <defs>
            <clipPath :id="'bpclip' + pi">
              <rect x="0" y="0" :width="PAGE_W" :height="PAGE_H" />
            </clipPath>
          </defs>
          <g :clip-path="`url(#bpclip${pi})`">
            <!-- 半幅 = 一个「提段」：一档、一套世代标签、若干房（第 1 房在最右） -->
            <g v-for="(seg, si) in p.segs" :key="'s' + si" :data-seg="pi + '-' + si"
               :transform="`translate(${seg.x + (segDx[pi + '-' + si] || 0)} ${seg.y}) scale(${seg.s})`">
              <!-- 跨段引线：从上一段那个祖先绕到边上下来（不参与居中测量，否则长引线会把墨迹中心带偏） -->
              <path v-for="(lk, li) in seg.links" :key="'lk' + li" :d="linkPath(seg, pi, si, lk)"
                    fill="none" stroke="#6b6152" stroke-width="1.1" />
              <g data-seg-body>
              <!-- 续页标记：本段是上一段的接续（祖先已在上方画过时改为直接引线，不再重复祖先名） -->
              <text v-if="seg.contText" :x="2" :y="14" font-size="12" fill="#8a7f6d" class="nm">{{ seg.contText }}</text>
              <!-- 世代标签列：每半幅只画一次（竖排），本半幅所有房共用同一套行基线 -->
              <g v-for="(r, ri) in seg.rows" :key="'r' + ri">
                <text v-for="(ch, ci) in r.chars" :key="'c' + ci" :x="LABEL_COL / 2" :y="r.y0 + ci * 14"
                      text-anchor="middle" font-size="12" fill="#5a4f3f" class="nm">{{ ch }}</text>
              </g>
              <!-- 各房（坐标已折算到段内绝对坐标） -->
              <g v-for="(b, bi) in seg.blocks" :key="'b' + bi">
                <path v-for="(d, li) in b.lines" :key="'l' + li" :d="d" fill="none" stroke="#6b6152" stroke-width="1.1" />
                <g v-for="(n, ni) in b.nodes" :key="'n' + ni" :data-mid="n.id">
                  <text v-for="(ch, ci) in n.rankChars" :key="'rk' + ci" :x="n.x - 16" :y="n.top + 12 + ci * 15"
                        text-anchor="middle" font-size="14" fill="#3a332a" class="nm">{{ ch }}</text>
                  <g v-for="(col, ci) in n.markCols" :key="'mk' + ci">
                    <text v-for="(ch, mi) in col" :key="mi" :x="n.x - 32 - ci * 14" :y="n.top + 12 + mi * 14"
                          text-anchor="middle" font-size="13" fill="#6b5a44" class="nm">{{ ch }}</text>
                  </g>
                  <text v-for="(ch, ci) in n.chars" :key="'nm' + ci" :x="n.x" :y="n.top + 12 + ci * NAME_LH"
                        text-anchor="middle" font-size="17" fill="#2f2a22" class="nm">{{ ch }}</text>
                  <g v-for="(sp, si2) in n.spouses" :key="'sp' + si2">
                    <g v-for="(col, ci) in sp.cols" :key="'sc' + ci">
                      <text v-for="(ch, mi) in col" :key="'ch' + mi" :x="n.x + sp.dx + ci * 16" :y="n.top + 12 + mi * 17"
                            text-anchor="middle" font-size="15" fill="#6b5a44" class="nm">{{ ch }}</text>
                    </g>
                    <text v-for="(ch, ci) in sp.typeChars" :key="'st' + ci" :x="n.x + sp.dx + (sp.cols.length - 1) * 16 + 13" :y="n.top + 6 + ci * 11"
                          text-anchor="middle" font-size="11" fill="#b9b0a0">{{ ch }}</text>
                  </g>
                </g>
              </g>
              </g>
            </g>
          </g>
        </svg>
      </BookPageChrome>
    </div>
  </div>
</template>

<script setup>
import { ref, shallowRef, computed, onMounted, onUpdated, onBeforeUnmount, watch, nextTick } from 'vue'
import api from '../api'
import { memberKnown, lostContactText } from '../utils/memberFlags'
import { adoptInMark, hasZu, zuMark } from '../utils/adoptInfo'
import { isRuzhui, isChuzhui, ruzhuiMark, chuzhuiMark, decorateRuzhuiHang } from '../utils/ruzhui'
import { spouseMaritalMark } from '../utils/spouseStatus'
import { spouseTypeText } from '../utils/sonInLaw'
import { lineageParentId } from '../utils/lineage'
import { dedupeMembersById, safeParentOf, safeSubtreeIds, bookLayoutErrorText, unplacedBookNote } from '../utils/bookLayoutSafe'
import { splitRoomPieces } from '../utils/bookRoomSplit'
import { compareSiblings } from '../utils/rank'
import { groupChildrenByMother, motherGroupIndex as motherGroupIndexOf, splitMotherGroups, planExtraLayers, extraMotherLinePlan, staggerSplitChildBars, isFosterLineGroup, linePortX, crossedTextBottom } from '../utils/spouseGroups'
import BookPageChrome from './BookPageChrome.vue'
import { isPageOn, mergeNearPending, forcePageOn } from '../utils/pageWindow'

const emit = defineEmits(['pages'])
const props = defineProps({
  tanghao: { type: String, default: '族譜' },
  membersIn: { type: Array, default: null },
  embedded: { type: Boolean, default: false },   // 并入宿主正文：不渲染工具条、不注入 @page
  compact: { type: Boolean, default: true },     // 保留给宿主（本版式已是固定「一档一段」）
  pageNoBase: { type: Number, default: 1 },      // 页码顺接宿主正文
  spouseShowName: { type: Boolean, default: false },  // 谱书「配偶名稱」开关：true = 配偶列写本人姓名
  inferMother: { type: Boolean, default: null },  // 无母归正配（null = 读全局设置 mother_default；默认关，不改老外观）
  highlightPage: { type: [Number, String], default: null }   // 目录点击后要高亮的页码
})
const rootRef = ref(null)
// ===== 性能: 书页窗口化 =====
// 每页是逐字 SVG(人名/排行/生卒/配偶每字一个 <text>), 1800 人整本约数万 SVG 节点;
// 旧版全量挂 DOM, content-visibility 只省离屏绘制。现页框(BookPageChrome, 固定
// 1587x1123)常驻占位, SVG 只在接近视口时渲染(近 1500px 挂、远 4500px 卸);
// 打印(按钮/Ctrl+P/宿主整本打印)先展开全量, 印后恢复。嵌入宿主(SuZhuTi)同理。
const renderAllPages = ref(false)
const nearPages = ref(new Set())
function pageOn(pi) { return isPageOn(renderAllPages.value, nearPages.value, pi) }
let nearIO = null, farIO = null, pendingNear = null, nearRaf = 0
function flushNearPages() {
  nearRaf = 0
  const { next, changed } = mergeNearPending(nearPages.value, pendingNear)
  pendingNear = null
  if (changed) nearPages.value = next
}
function queueNearPage(pi, on) {
  if (renderAllPages.value) return
  if (!pendingNear) pendingNear = new Map()
  pendingNear.set(pi, on)
  if (!nearRaf) nearRaf = requestAnimationFrame(flushNearPages)
}
function observePageEls() {
  if (!nearIO || !rootRef.value) return
  rootRef.value.querySelectorAll('[data-vkey]').forEach((el) => {
    if (el._vobs) return
    el._vobs = 1
    nearIO.observe(el)
    farIO.observe(el)
  })
}
function setupPageWindow() {
  if (typeof IntersectionObserver === 'undefined') { renderAllPages.value = true; return }
  nearIO = new IntersectionObserver((es) => es.forEach((e) => { if (e.isIntersecting) queueNearPage(Number(e.target.dataset.vkey), true) }),
    { rootMargin: '1500px 0px' })
  farIO = new IntersectionObserver((es) => es.forEach((e) => { if (!e.isIntersecting) queueNearPage(Number(e.target.dataset.vkey), false) }),
    { rootMargin: '4500px 0px' })
  observePageEls()
}
function refreshPageWindow() {
  if (!nearIO || !rootRef.value) return
  nearIO.disconnect(); farIO.disconnect()
  rootRef.value.querySelectorAll('[data-vkey]').forEach((el) => { delete el._vobs })
  observePageEls()
}
function onBeforePrintPages() { renderAllPages.value = true }
function onAfterPrintPages() { renderAllPages.value = false; refreshPageWindow() }
let printMq = null
function onPrintMq(e) { if (!e.matches) onAfterPrintPages() }
onUpdated(observePageEls)
// 目录高亮目标页: 窗口外也要渲染出来(宿主已负责滚动定位)
watch(() => props.highlightPage, (hp) => {
  if (hp == null) return
  const pi = Number(hp) - props.pageNoBase
  if (pi >= 0) nearPages.value = forcePageOn(nearPages.value, pendingNear, pi)
}, { immediate: true })
onBeforeUnmount(() => {
  if (nearIO) nearIO.disconnect()
  if (farIO) farIO.disconnect()
  if (nearRaf) cancelAnimationFrame(nearRaf)
  window.removeEventListener('beforeprint', onBeforePrintPages)
  window.removeEventListener('afterprint', onAfterPrintPages)
  if (printMq) { try { printMq.removeEventListener('change', onPrintMq) } catch (e) { /* ignore */ } }
})
const members = shallowRef([]) // 1800 人规模：深响应式代理整表开销大，排版只读
const errMsg = ref('')
const loadErr = ref('')
const loading = ref(false)
const inferMotherLocal = ref(false)
const ruzhuiHangOn = ref(true) // 入赘挂岳父开关（后台设置，默认开）
const inferMother = computed(() => (props.inferMother === null ? inferMotherLocal.value : !!props.inferMother))

/* ===== 纸张几何：1 SVG 单位 = 1 纸面 px =====
   .page 1587×1123 −页边 9×2 −外框(1+5)×2 −书芯边框 3×2 −书耳 44 = 1507 × 1087 */
const PAGE_W = 1507
const PAGE_H = 1087
const SPINE_W = 84                     // 版心宽度：左右半幅之间的禁区，名字不得进入（连线可穿）
const BOX_W = (PAGE_W - SPINE_W) / 2   // 半幅 711.5
const BOX_L = 0
const BOX_R = BOX_W + SPINE_W          // 795.5
const GUTTER = 10                      // 半幅内边距

/* ===== 块内排版参数（单档：不折带） ===== */
// 字号与「纯文字连线」书页版一致（17px 姓名）—— 2026-11-24 属主：28px 太大，按纯文字版观感来。
// 引擎本身就是 17px 设计，所以 K=1，不再整块放大。
const FS_SCALE = 1
const NAME_LH = 18        // 姓名竖排每字行高
const ROW_H = 96          // 一世行高
const LP = 50             // 名字左侧留给「行一」「出继/无嗣」竖排标注
const SPW = 24            // 名字中心 → 配偶中心
const COL_GAP = 9         // 相邻叶子横向间隔
const TOP_PAD = 26        // 块内顶部留白
const LABEL_COL = 30      // 半幅内左侧「世代标签」列宽（竖排 12px 字 + 边距）
const GAP_ROOM = 34       // 段内相邻「房」的间距（22 → 34：属主要松一点）
const CONT_PAD = 24       // 「接前页」标记占用的高度
const SEG_GAP = 34        // 同一半幅内上下两个提段的间距（26 → 34）

const K = FS_SCALE
const HALF_USABLE_W = BOX_W - GUTTER * 2                 // 691.5（页 px）
const HALF_USABLE_H = PAGE_H - GUTTER * 2                // 1067
const BLOCK_AREA = HALF_USABLE_W / K - LABEL_COL         // 段内可放房的宽度（引擎单位）
const BLOCK_FILL = 0.76   // 每提只用这么宽就换下一提（1/4 的余量 = 更疏，属主定）
const MAX_ROOMS = 5       // 每提最多排几个「房」（属主：有配偶的 5 竖、没配偶的 7 竖，统一成 5 竖）

const nm = m => m.name || ((m.surname || '') + (m.given_name || '')) || '（无名）'
// 配偶列文案：默认（关）= 与改动前逐字一致（name → 姓+名 → 氏）。
// 开 = 配偶本人姓名；老谱数据只写「王氏」（name 以「氏」结尾、given_name 是闺名）时拼成「王秀兰」。
function spouseBookName(sp) {
  if (!props.spouseShowName) return sp.name || ((sp.surname || '') + (sp.given_name || '')) || '氏'
  const raw = String(sp.name || '').trim()
  const full = String((sp.surname || '') + (sp.given_name || '')).trim()
  if (/氏$/.test(raw) && full && full !== raw) return full
  return raw || full || '氏'
}
const cnNum = (n) => {
  const CN = ['', '一', '二', '三', '四', '五', '六', '七', '八', '九', '十']
  if (n <= 10) return CN[n] || String(n)
  const t = Math.floor(n / 10), r = n % 10
  return (t === 1 ? '十' : CN[t] + '十') + (r ? CN[r] : '')
}
// 世次：generation=0 是「外紀」先人（不入世次），其余按第 N 世
const genLabel = g => (g <= 0 ? '外紀' : '第' + cnNum(g) + '世')
function rankChars(m) {
  const s = String(m.rank || '').trim()
  if (!s) return []
  const d = s.match(/\d+/)
  if (d) return Array.from('行' + cnNum(parseInt(d[0], 10)))
  return Array.from(s.replace(/^(行|第|排行|排)/, '行'))
}
// 标注：迁居失联 / 出继·入继·收养 / 无嗣（与「纯文字连线」大方块图同一套文案）
function markCols(m, hasKids) {
  let mark = ''
  if (m.lost_contact) mark = lostContactText(memberKnown(m), !hasKids, false)
  else if (m.adopt_father_id) mark = adoptInMark(m, lineageParentId(m) > 0)
  else if (hasZu(m)) mark = zuMark(m)
  else if (isRuzhui(m)) mark = ruzhuiMark(m)
  else if (isChuzhui(m)) mark = chuzhuiMark(m)
  else if (m.no_heir && !hasKids) mark = '无嗣'
  const cols = []
  String(mark).split('，').filter(Boolean).forEach((ph) => {
    const cs = Array.from(ph)
    for (let i = 0; i < cs.length; i += 6) cols.push(cs.slice(i, i + 6))
  })
  return cols
}

// 五世一提：每提 5 世，相邻两提首尾重叠 1 世（第 1 提 外紀~四世，第 2 提 四~八世 …）
const STEP = 4
const SPAN = 5

const pages = computed(() => {
  errMsg.value = ''
  try {
    // 入赘挂岳父（显示层）：给推断到岳父的入赘者副本写 _ruzhui_father_id 与显示世代；库中字段不变，受显示开关控制
    // 去重防重复行撑爆排版；父位成环时切断环边按独立根排，人不丢失、不溢出
    const list = dedupeMembersById(ruzhuiHangOn.value ? decorateRuzhuiHang(members.value || []) : (members.value || []))
    if (!list.length) return []
    const genOf = m => Number(m.generation) || 0
    const byId = new Map(list.map(m => [m.id, m]))
    const { parentOf, cutIds } = safeParentOf(list, (m) => lineageParentId(m))
    if (cutIds.length) console.warn('[书页排版] 父位成环，已切断环边按独立根排版', cutIds)
    const childrenOf = new Map()
    list.forEach((m) => {
      const f = lineageParentId(m)
      if (!byId.has(f)) return
      if (!childrenOf.has(f)) childrenOf.set(f, [])
      childrenOf.get(f).push(m)
    })
    // 子女顺序按「母亲组」排：无母亲信息（或未启用推断时）0 → 配偶1 → 配偶2 …
    // （连线要从各自配偶名下引出，组必须连续，否则不同组的横线必然交叉）
    // 组内按统一口径 utils/rank.js（排行 → 出生 → id）；规则与各世系视图共用 utils/spouseGroups.js。
    const motherGroupIndex = (m) => {
      const f = byId.get(lineageParentId(m))
      if (!f) return 0
      return motherGroupIndexOf(m, f, { infer: inferMother.value })
    }
    childrenOf.forEach(a => a.sort((x, y) =>
      motherGroupIndex(x) - motherGroupIndex(y) || compareSiblings(x, y)))
    const kidsOf = id => childrenOf.get(id) || []
    const subtree = (id) => safeSubtreeIds(kidsOf, id) // 任意深度的后代（visited 防环）
    // 配偶列：一人一列；名字超过 3 字就折成并排两列（竖排 4 字会溢出到下一世，压住儿子名字）
    const SP_COL_MAX = 3
    const SP_COL_STEP = 16          // 同一配偶的第二列再往右移多少（15px 字最小 15，取 16 留缝）
    function spousePlan(id) {
      const owner = byId.get(id)
      const sps = owner?.spouses || []
      const ownerGender = Number(owner && owner.gender) || 0
      const out = []
      let off = 0
      sps.forEach((sp) => {
        const chs = Array.from(spouseBookName(sp))
        const nCols = Math.max(1, Math.ceil(chs.length / SP_COL_MAX))
        const per = Math.ceil(chs.length / nCols)
        const cols = []
        for (let i = 0; i < nCols; i++) cols.push(chs.slice(i * per, (i + 1) * per))
        const dx = off + SPW
        const mark = spouseMaritalMark(sp)
        // 名分 + 括注：女儿配偶写 入赘/女婿（未标=女婿）+（卒）；男性配偶写 正配/继配/侧室
        out.push({ id: sp.id, type: sp.type || '', dx, cols, right: dx + (nCols - 1) * SP_COL_STEP + 13, typeChars: Array.from(spouseTypeText(sp, '配', ownerGender)) })
        off += SPW + (nCols - 1) * SP_COL_STEP
      })
      return out
    }
    const rpInk = id => { const p = spousePlan(id); return p.length ? p[p.length - 1].right + 4 : 10 }   // 名字右侧（配偶列）占宽
    const lfInk = id => {                                                              // 名字左侧（排行/标注列）占宽
      const rk2 = rankChars(byId.get(id) || {}).length ? 23 : 0
      const mk = markCols(byId.get(id) || {}, kidsOf(id).length > 0).length
      return mk ? Math.max(rk2, 38.5 + 14 * (mk - 1)) : rk2
    }

    /* ===== 1. 房：单档排版（不折带），坐标以本房最左墨迹为 0 ===== */
    function roomLayout(idsIn) {
      const ids = [...new Set(idsIn)]
      const set = new Set(ids)
      const kidsIn = id => kidsOf(id).filter(k => set.has(k.id)).map(k => k.id)
      const nx = new Map()
      let cursor = 0
      // 迭代后序排版（原递归 place：父位成环/深链会 Maximum call stack size exceeded 整支丢失）
      const place = (rootId) => {
        const stack = [{ id: rootId, stage: 0, startC: 0, ks: null }]
        const seen = new Set()
        while (stack.length) {
          const fr = stack[stack.length - 1]
          if (fr.stage === 0) {
            if (seen.has(fr.id)) { stack.pop(); continue }
            seen.add(fr.id)
            fr.startC = cursor
            fr.ks = kidsIn(fr.id).filter(k => !seen.has(k))
            if (!fr.ks.length) {
              nx.set(fr.id, cursor + LP); cursor += LP + rpInk(fr.id) + COL_GAP
              stack.pop(); continue
            }
            fr.stage = 1
            for (let i = fr.ks.length - 1; i >= 0; i--) stack.push({ id: fr.ks[i], stage: 0, startC: 0, ks: null })
          } else {
            const xs = fr.ks.map(k => nx.get(k)).filter(v => v != null)
            let cx = xs.length ? (Math.min(...xs) + Math.max(...xs)) / 2 : cursor + LP
            if (cx - LP < fr.startC) cx = fr.startC + LP // 父名不能压住左边已经排好的内容
            nx.set(fr.id, cx)
            cursor = Math.max(cursor, cx + rpInk(fr.id) + COL_GAP)
            stack.pop()
          }
        }
      }
      let rootsIn = ids.filter(id => !set.has(parentOf(byId.get(id))))
      if (!rootsIn.length && ids.length) rootsIn = [ids[0]] // 全员成环兜底（防环切边后正常不会走到）
      rootsIn.forEach((r, i) => { if (i) cursor += 20; place(r) })
      ids.forEach(id => { if (!nx.has(id)) { nx.set(id, cursor + LP); cursor += LP + rpInk(id) + COL_GAP } }) // 没排到的补列，人不丢失
      const xmin = Math.min(...ids.map(id => nx.get(id) - lfInk(id)))
      const xmax = Math.max(...ids.map(id => nx.get(id) + rpInk(id)))
      const gs = ids.map(id => genOf(byId.get(id)))
      const X = new Map()
      ids.forEach(id => X.set(id, nx.get(id) - xmin))
      return { ids, X, w: xmax - xmin + 4, minG: Math.min(...gs), maxG: Math.max(...gs) }
    }

    /* ===== 2. 单房装不进半个半幅时：按分支拆成几段；每段自带祖先链（chain），段内只画一次 ===== */
    function splitRoom(idsIn) {
      // 拆分逻辑在 utils/bookRoomSplit（可单测）：多根 rest 房按根分区、
      // 覆盖不到的人单独成段——旧实现只留首根一支，其余整支丢弃（11 人没排进书页根因）
      return splitRoomPieces(idsIn, {
        kidsIn: (id, set) => kidsOf(id).filter(k => set.has(k.id)).map(k => k.id),
        parentIdOf: (id) => parentOf(byId.get(id)),
        subtreeIds: (id) => subtree(id),
        layoutOf: (ids) => roomLayout(ids),
        maxWidth: BLOCK_AREA,
        gap: GAP_ROOM
      })
    }

    /* ===== 3. 装段：同一窗口内的段「自右向左」塞进一个半幅，塞满换下一半幅。
       段内按「祖先链」分组：同链的段共用一列祖先（链只画一次），不同链各画各的，
       这样既能塞满半径幅（不留空），又不会同一段里出现两个同名祖先。 ===== */
    const segments = []          // 全部「提段」，按阅读顺序
    const pushSegs = (roomPieces) => {
      let cur = null
      const flush = () => { if (cur && cur.groups.length) segments.push(cur); cur = null }
      roomPieces.forEach((p) => {
        const chain = p.chain || []
        const key = chain.join(',')
        // 两条换提规则：宽度最多用 76% 半幅；「房」数最多 MAX_ROOMS 个（统一成 5 竖）
        if (cur && (cur.pieces >= MAX_ROOMS || cur.usedW + GAP_ROOM + p.L.w > BLOCK_AREA * BLOCK_FILL)) flush()
        if (!cur) cur = { groups: [], usedW: 0 }
        const last = cur.groups[cur.groups.length - 1]
        if (last && last.key === key) last.pieces.push(p)
        else cur.groups.push({ chain, key, pieces: [p] })
        cur.usedW += (cur.usedW ? GAP_ROOM : 0) + (typeof slotOf === 'function' ? slotOf(p) : p.L.w)
        cur.pieces = (cur.pieces || 0) + 1
      })
      flush()
    }

    const gens = list.map(genOf)
    const gMin = Math.min(...gens)
    const gMax = Math.max(...gens)
    // ===== 第一趟：先把每个窗口的「房」都切出来（不改坐标，只收件） =====
    const winPieces = []
    const allPieces = []
    for (let g0 = gMin; g0 <= gMax; g0 += STEP) {
      const g1 = Math.min(g0 + SPAN - 1, gMax)
      const inWin = id => genOf(byId.get(id)) >= g0 && genOf(byId.get(id)) <= g1
      const used = new Set()
      const rooms = []
      list.filter(m => genOf(m) === g0).forEach((h) => {
        const ids = subtree(h.id).filter(inWin)
        if (!ids.length) return
        ids.forEach(id => used.add(id))
        rooms.push(ids)
      })
      // 父不在名单内 / 非这些房的后代：单独成块，别把人漏掉
      const rest = list.filter(m => inWin(m.id) && !used.has(m.id)).map(m => m.id)
      if (rest.length) rooms.push(rest)
      const roomPieces = []
      rooms.forEach((ids) => { splitRoom(ids).forEach(p => roomPieces.push(p)) })
      roomPieces.forEach(p => allPieces.push(p))
      winPieces.push(roomPieces)
    }
    // ===== 统一列宽：所有「一竖列」的房都用同一个宽度（取有配偶那种的宽度），
    //       这样有/无配偶的提总宽一致、不会一边密一边空（属主 2026-11-24）=====
    const leafCount = (p) => {
      const set = new Set(p.ids)
      return p.ids.filter(id => !kidsOf(id).some(k => set.has(k.id))).length
    }
    const singleW = allPieces.filter(p => leafCount(p) <= 1).map(p => p.L.w)
    const SLOT_W = Math.max(60, singleW.length ? Math.max(...singleW) : Math.max(...allPieces.map(p => Math.min(p.L.w, 80))))
    const slotOf = (p) => Math.max(1, Math.ceil((p.L.w + 2) / SLOT_W)) * SLOT_W
    // 每提排成同一总宽（5 列 + 4 个房距）；房少就把房距拉开填满，两边不留空
    const TIER_W = Math.min(BLOCK_AREA * BLOCK_FILL, MAX_ROOMS * SLOT_W + (MAX_ROOMS - 1) * GAP_ROOM)
    // ===== 第二趟：装提（按列宽算占位） =====
    winPieces.forEach((roomPieces) => pushSegs(roomPieces))

    /* ===== 4. 段几何：把「若干组（祖先链 + 各房）」排成一个提段（局部坐标，x=0 = 世代标签列左边）
       · 同一半幅上方已经画过该组的祖先时（续段落在下面），**不再重画祖先名**，
         改为从上方那个祖先的底部拉一条直角线下来接各房首（属主 2026-11-24 要求）；
       · 水平居中在布局层直接算（跨段引线才能跟它对齐），不再靠渲染后测量再平移。 ===== */
    const nameHalf = 8.5      // 17px 姓名半宽
    function buildSeg(plan, skipSet) {
      const groups = plan.groups
      const blocks = groups.flatMap(g => g.pieces)
      const cont = blocks.some(b => b.cont)
      // 每组的祖先链：最深的那个祖先若已在上方画过 → 整条链省掉，改成「从上面引线下来」。
      // 例外：如果这位祖先的子女按母亲分成了多组（原配/继配…），跨段引线会把不同母亲的
      // 子女又并成一条线（李渊这类被拆段的祖先就是如此），所以此时只重画「最后一位祖先」
      // （带配偶列）在续段上方，让母子线仍能从各自配偶名下引出。
      const ginfo = groups.map((g) => {
        const ch = g.chain || []
        // 只有整条链都已在上方画过才省；只画过末位祖先时省掉整链会让链上其他人没排进书页
        const skip = ch.length > 0 && ch.every(id => skipSet.has(id))
        let chain = skip ? [] : ch
        let skipFrom = skip ? ch[ch.length - 1] : 0
        if (skip) {
          const lastId = ch[ch.length - 1]
          const father = byId.get(lastId)
          if (father) {
            const gs = groupChildrenByMother(
              childrenOf.get(lastId) || [],
              father,
              { spouses: spousePlan(lastId), allSpouses: father.spouses || [], infer: inferMother.value }
            )
            if (gs.length > 1) { chain = [lastId]; skipFrom = 0 }
          }
        }
        return { g, chain, skipFrom }
      })
      const remainChain = [...new Set(ginfo.flatMap(x => x.chain))]
      let minG = Math.min(...blocks.map(b => b.L.minG))
      const maxG = Math.max(...blocks.map(b => b.L.maxG))
      if (remainChain.length) minG = Math.min(minG, ...remainChain.map(id => genOf(byId.get(id))))
      const yShift = (cont && remainChain.length) ? CONT_PAD : 0
      // 房宽总计（引擎单位）
      const slots = blocks.map(b => slotOf(b))
      const sumSlots = slots.reduce((a, b) => a + b, 0)
      // 房距：默认 GAP_ROOM；提里房少时拉开，让每提总宽都等于 TIER_W（属主：要同宽、不要两边空白）
      const gaps = Math.max(GAP_ROOM, blocks.length > 1 ? (TIER_W - sumSlots) / (blocks.length - 1) : GAP_ROOM)
      let totalW = 0
      slots.forEach((w, i) => { totalW += w + (i ? gaps : 0) })
      if (blocks.length === 1) totalW = Math.max(totalW, TIER_W)   // 只有一房也占满标准宽，标签才能对齐
      const x0 = LABEL_COL + 12
      // 只按「真实内容宽」判断要不要缩：列槽留白不算（否则宽房会被无谓缩小，标签跟着错 1px）
      const inkW = blocks.reduce((a, b) => a + b.L.w, 0) + gaps * Math.max(0, blocks.length - 1)
      let shrink = 1
      if (inkW > BLOCK_AREA) {
        shrink = BLOCK_AREA / inkW            // 兜底：正常数据不会走到（拆分已保证装得下）
        console.warn('[世系圖] 段超宽、等比缩小', (shrink * 100).toFixed(1) + '%', inkW.toFixed(0), '>', BLOCK_AREA.toFixed(0))
      }
      // 自右向左：第 1 房在最右
      let cursor = x0 + totalW
      const placed = blocks.map((b, i) => {
        const sw = slots[i]
        cursor -= sw
        const bx = cursor + (sw - b.L.w) / 2       // 内容在列槽里居中 → 竖列宽度一致
        cursor -= gaps
        return { b, bx }
      })
      let minX = 0, maxX = LABEL_COL          // 世代标签列本身占 [0, LABEL_COL]
      const rects = []
      // ===== 母子连线公共几何：单组沿用原画法；多组按母亲分组、独立横线分层，互不交叉 =====
      // 竖排文字墨迹下沿（最后一行基线 + 4）：只避让连线真正经过的文字列
      const inkBottom = (top, count, lh, start = 12) =>
        top + start + Math.max(0, count - 1) * lh + 4
      const spouseInkBottomAt = (top, sp) => {
        let b = top + 16
        sp.cols.forEach(col => { b = Math.max(b, inkBottom(top, col.length, 17)) })
        if (sp.typeChars.length) b = Math.max(b, inkBottom(top, sp.typeChars.length, 11, 6))
        return b
      }
      // 父节点（名/排行/标注）与配偶（姓名/名分＋婚姻括注）的竖排文字列（x=列中心，bottom=墨迹下沿）。
      // 多配偶分线只避让「横线/端口竖线真正经过」的文字列；1.4.4 起配偶名分带「（离/改适）」，
      // 旧口径把全部配偶文字下沿都算进来，导致额外横线「空间不足」整支回退父亲单线（宝塔式同因已修）。
      const parentTextCols = (pid, px, ptop, sps, withMarks = true) => {
        const m = byId.get(pid) || {}
        const cols = []
        const chars = Array.from(nm(m))
        cols.push({ x: px, bottom: ptop + 12 + Math.max(0, chars.length - 1) * NAME_LH + 4 })
        if (withMarks) {
          const rk = rankChars(m)
          if (rk.length) cols.push({ x: px - 16, bottom: ptop + 12 + Math.max(0, rk.length - 1) * 15 + 4 })
          markCols(m, kidsOf(pid).length > 0).forEach((col, ci) => {
            cols.push({ x: px - 32 - ci * 14, bottom: ptop + 12 + Math.max(0, col.length - 1) * 14 + 4 })
          })
        }
        sps.forEach((sp) => {
          sp.cols.forEach((col, ci) => {
            cols.push({ x: px + sp.dx + ci * 16, bottom: ptop + 12 + Math.max(0, col.length - 1) * 17 + 4 })
          })
          cols.push({
            x: px + sp.dx + (sp.cols.length - 1) * 16 + 13,
            bottom: ptop + 6 + Math.max(0, sp.typeChars.length - 1) * 11 + 4
          })
        })
        return cols
      }
      // 某父节点到其子女的分组/端口/跨度/避让高度（预排下移与实际画线共用，避免口径漂移）
      const kidLineMetaOf = (pid, px, ptop, kids, withMarks = true) => {
        const sps = spousePlan(pid)
        const fatherRaw = byId.get(pid) || {}
        const rawGroups = groupChildrenByMother(
          kids.map(k => byId.get(k.id)).filter(Boolean),
          fatherRaw,
          { spouses: sps, allSpouses: fatherRaw.spouses || sps, infer: inferMother.value }
        )
        const kidOfId = new Map(kids.map(k => [String(k.id), k]))
        const groups = rawGroups.map(g => ({
          si: g.si, line: g.line, spouse: g.spouse,
          kids: g.children.map(c => kidOfId.get(String(c.id))).filter(Boolean)
        })).filter(g => g.kids.length)
        if (!groups.length) return null
        if (groups.length === 1 && groups[0].si < 0) return { singleDirect: true }
        const { base, extras } = splitMotherGroups(groups)
        const baseKids = base.flatMap(g => g.kids)
        const baseX = baseKids.length ? px : null
        const extraInfos = extras.map(g => {
          const sp = sps[g.si]
          return {
            g,
            // 嗣父线（无配偶端口时）从父名靠子女那一侧另起竖线
            port: {
              x: sp ? px + sp.dx : (isFosterLineGroup(g) ? linePortX(g.kids.map(k => k.x), px) : px),
              y: sp ? spouseInkBottomAt(ptop, sp) + 2 : ptop + 12 + Array.from(nm(fatherRaw)).length * NAME_LH + 4
            },
            kids: g.kids,
            xs: g.kids.map(k => k.x)
          }
        })
        const cols = parentTextCols(pid, px, ptop, sps, withMarks)
        const extraSpans = extraInfos.map(info => {
          const xs = info.xs.length ? info.xs : [info.port.x]
          return { x1: Math.min(info.port.x, ...xs), x2: Math.max(info.port.x, ...xs) }
        })
        const extraPortSpans = extraInfos.map(info => ({ x1: info.port.x, x2: info.port.x }))
        const topY = extraInfos.length
          ? Math.max(...extraInfos.map(i => i.port.y), crossedTextBottom(cols, [...extraSpans, ...extraPortSpans])) + 2
          : -Infinity
        let baseSpan = null
        if (baseKids.length) {
          const xs = baseKids.map(k => k.x)
          baseSpan = { x1: Math.min(px, ...xs), x2: Math.max(px, ...xs) }
        }
        const baseInk = baseSpan ? crossedTextBottom(cols, [baseSpan]) : -Infinity
        return { singleDirect: false, baseKids, baseX, extraInfos, topY, baseInk }
      }
      // ===== 预排：多配偶分线所需的纵向空间 =====
      // · 额外层全部在基准横杠之上，每层至少留 4px（与 planExtraLayers 同口径）；
      // · split 模式的下层本组横杠要落在基准横杠下方，按组数留出 20+2k 的间距（竖线仍可见）；
      // · 只对「确有额外线」的父节点按需把其下各世代整行下移（同宝塔式按需下移子嗣的思路），
      //   无额外线的老数据坐标/连线不变。下移会让提段变高，分页机制照常顺延。
      const shiftAfter = new Map()      // 父世代 → 该世代之后额外下移的像素
      const lineTasks = []
      placed.forEach(({ b, bx }) => {
        const set = new Set(b.ids)
        b.ids.forEach((id) => {
          const ks = kidsOf(id).filter(k => set.has(k.id))
          if (!ks.length) return
          lineTasks.push({
            pid: id, px: bx + b.L.X.get(id), withMarks: true,
            kids: ks.map(k => ({ id: k.id, x: bx + b.L.X.get(k.id), gen: genOf(k) }))
          })
        })
      })
      {
        let bi = 0
        ginfo.forEach((info) => {
          const myBlocks = info.g.pieces
          const start = bi
          bi += myBlocks.length
          if (info.skipFrom || !info.chain.length) return
          const heads = []
          myBlocks.forEach((b, i) => {
            const bx = placed[start + i].bx
            const set = new Set(b.ids)
            b.ids.filter(id => !set.has(lineageParentId(byId.get(id)))).forEach((id) => {
              heads.push({ id, x: bx + b.L.X.get(id), gen: genOf(byId.get(id)) })
            })
          })
          if (!heads.length) return
          const cx = (Math.min(...heads.map(h => h.x)) + Math.max(...heads.map(h => h.x))) / 2
          lineTasks.push({ pid: info.chain[info.chain.length - 1], px: cx, withMarks: false, kids: heads })
        })
      }
      const tasksByGen = new Map()
      lineTasks.forEach((t) => {
        const pg = genOf(byId.get(t.pid))
        if (!tasksByGen.has(pg)) tasksByGen.set(pg, [])
        tasksByGen.get(pg).push(t)
      })
      let runShift = 0
      for (let g = minG; g <= maxG; g++) {
        let delta = 0
        ;(tasksByGen.get(g) || []).forEach((t) => {
          const ptop = yShift + (g - minG) * ROW_H + TOP_PAD + runShift
          const kidTops = t.kids.map(k => ({ ...k, top: yShift + (k.gen - minG) * ROW_H + TOP_PAD + runShift }))
          if (kidTops.some(k => k.gen <= g)) return
          const meta = kidLineMetaOf(t.pid, t.px, ptop, kidTops, t.withMarks)
          if (!meta || meta.singleDirect || !meta.extraInfos.length) return
          const n = meta.extraInfos.length
          const minKidTop = Math.min(...kidTops.map(k => k.top))
          const barY0 = minKidTop - 22
          let kSplit = 0
          meta.extraInfos.forEach((info) => {
            const pl = extraMotherLinePlan({
              portX: info.port.x, kidXs: info.xs, baseX: meta.baseX,
              yH: barY0 - 1, baseY: barY0, childBarY: barY0 + 4
            })
            if (pl && pl.ok && pl.mode === 'split') kSplit++
          })
          const below = kSplit > 1 ? 20 + 2 * kSplit : 22
          const baseBarNeed = Math.max(barY0, meta.topY + (n + 1) * 4,
            Number.isFinite(meta.baseInk) ? meta.baseInk + 2 : -Infinity)
          const need = baseBarNeed + below - minKidTop
          if (need > delta) delta = Math.ceil(need)
        })
        if (delta > 0) { shiftAfter.set(g, delta); runShift += delta }
      }
      const cumShiftMap = new Map()
      {
        let run = 0
        for (let g = minG; g <= maxG; g++) {
          cumShiftMap.set(g, run)
          if (shiftAfter.has(g)) run += shiftAfter.get(g)
        }
      }
      const cumShiftOf = (g) => (cumShiftMap.has(g) ? cumShiftMap.get(g) : 0)
      const rowTopAt = (g) => yShift + (g - minG) * ROW_H + TOP_PAD + cumShiftOf(g)
      // 给一个父节点（普通节点 / 祖先链末节点）到它的子女节点画连线（2026-12-21 属主定，2026-12-31 补空间/避让）：
      // · 正配组（与无母直连组合并）→ 沿用分组前老画法（父名 → 竖 → 横杠 → 各子）；
      // · 继配/侧室组 → 在正配线更高一层各画一条独立横线，竖线从该配偶名下引下来；
      // · 多配偶按配偶顺序逐层往上叠；仅当几何上绕不开才回退父亲单线。
      const buildKidLines = (parent, kidNodes, opts = {}) => {
        const lines = []
        const kids = (kidNodes || []).filter(Boolean)
        if (!kids.length) return { lines, bar: null }
        const xsAll = kids.map(k => k.x)
        const xMin = Math.min(...xsAll), xMax = Math.max(...xsAll)
        const minKidTop = Math.min(...kids.map(k => k.top))
        const barYDefault = minKidTop - 22
        const kidEnd = (k) => k.top - 14
        const pBottom = parent.top + 12 + parent.chars.length * NAME_LH + 4
        const drawFatherBar = (y = barYDefault) => {
          lines.push(`M${parent.x} ${pBottom} L${parent.x} ${y}`)
          lines.push(`M${xMin} ${y} L${xMax} ${y}`)
          kids.forEach(k => lines.push(`M${k.x} ${y} L${k.x} ${kidEnd(k)}`))
        }
        const drawOldBar = (list, y = barYDefault) => {
          if (!list.length) return
          const xs = list.map(k => k.x)
          lines.push(`M${parent.x} ${pBottom} L${parent.x} ${y}`)
          lines.push(`M${Math.min(...xs, parent.x)} ${y} L${Math.max(...xs, parent.x)} ${y}`)
          list.forEach(k => lines.push(`M${k.x} ${y} L${k.x} ${kidEnd(k)}`))
        }
        const meta = kidLineMetaOf(parent.id, parent.x, parent.top, kids, opts.withMarks !== false)
        if (!meta) return { lines, bar: null }
        if (meta.singleDirect) {
          drawFatherBar()
          return { lines, bar: { y: barYDefault, xL: xMin, xR: xMax } }
        }
        const { baseKids, extraInfos, baseX, topY, baseInk } = meta
        if (!extraInfos.length) {
          drawOldBar(baseKids)
          return { lines, bar: { y: barYDefault, xL: xMin, xR: xMax } }
        }
        const parentGen = genOf(byId.get(parent.id))
        const barY0 = Math.min(...kids.map(k =>
          k.top - (cumShiftOf(genOf(byId.get(k.id))) - cumShiftOf(parentGen)))) - 22
        const n = extraInfos.length
        const barY = Math.max(barY0, topY + (n + 1) * 4,
          Number.isFinite(baseInk) ? baseInk + 2 : -Infinity)
        const childBarY = Math.min(barY + 4, minKidTop - 16)
        const layerPlan = planExtraLayers(n, barY, topY)
        let plans = null
        if (layerPlan && childBarY > barY + 0.5) {
          plans = []
          let allOk = true
          extraInfos.forEach((info, i) => {
            const pl = extraMotherLinePlan({
              portX: info.port.x, kidXs: info.xs, baseX,
              yH: layerPlan.ys[i], baseY: barY, childBarY
            })
            if (!pl.ok) allOk = false
            plans.push(pl)
          })
          if (!allOk) plans = null
          if (plans && !staggerSplitChildBars(plans, {
            baseY: barY, minChildEnd: Math.min(...kids.map(k => kidEnd(k))),
            startOffset: 4, gap: 2, minMargin: 1
          })) plans = null
        }
        let linkBarY = barY
        if (!plans) {
          console.warn('[世系圖] 多配偶连线空间不足，回退父亲单线', parent.id, extraInfos.length)
          drawFatherBar()
          linkBarY = barYDefault
        } else {
          drawOldBar(baseKids, barY)
          extraInfos.forEach((info, i) => {
            const pl = plans[i]
            lines.push(`M${info.port.x} ${info.port.y} L${info.port.x} ${pl.y}`)
            lines.push(`M${pl.x1} ${pl.y} L${pl.x2} ${pl.y}`)
            if (pl.mode === 'bar') {
              info.kids.forEach(k => lines.push(`M${k.x} ${pl.y} L${k.x} ${kidEnd(k)}`))
            } else {
              lines.push(`M${pl.dropX} ${pl.y} L${pl.dropX} ${pl.childBarY}`)
              lines.push(`M${pl.barX1} ${pl.childBarY} L${pl.barX2} ${pl.childBarY}`)
              info.kids.forEach(k => lines.push(`M${k.x} ${pl.childBarY} L${k.x} ${kidEnd(k)}`))
            }
          })
        }
        return { lines, bar: { y: linkBarY, xL: xMin, xR: xMax } }
      }
      const segBlocks = placed.map(({ b, bx }) => {
        const ax = (id) => bx + b.L.X.get(id)
        const ay = (id) => rowTopAt(genOf(byId.get(id)))
        const set = new Set(b.ids)
        const kidsIn = id => kidsOf(id).filter(k => set.has(k.id)).map(k => k.id)
        const nodes = b.ids.map((id) => {
          const m = byId.get(id)
          const rankCharsOf = rankChars(m)
          const markColsOf = markCols(m, kidsOf(id).length > 0)
          const spousesOf = spousePlan(id)
          const x = ax(id)
          let lx = x - nameHalf, rx = x + nameHalf
          if (rankCharsOf.length) lx = Math.min(lx, x - 23)
          if (markColsOf.length) lx = Math.min(lx, x - 32 - 14 * (markColsOf.length - 1) - 6.5)
          if (spousesOf.length) rx = Math.max(rx, x + spousesOf[spousesOf.length - 1].right + 2)
          minX = Math.min(minX, lx); maxX = Math.max(maxX, rx)
          const spMax = spousesOf.length ? Math.max(...spousesOf.map(sp => Math.max(...sp.cols.map(c => c.length)))) : 0
          const nodeBottom = ay(id) + 12 + Math.max((Array.from(nm(m)).length) * NAME_LH, NAME_LH + spMax * 17) + 4
          rects.push({ l: lx, r: rx, t: ay(id) - 14, b: nodeBottom })
          return {
            id, x, top: ay(id), chars: Array.from(nm(m)),
            rankChars: rankCharsOf, markCols: markColsOf, spouses: spousesOf
          }
        })
        // 直角连线：父名下方 → 竖 → 横杠 → 各子名上方（本段一档，无需跨带绕线）
        // 原配/继配等不同配偶所生的子女：按母亲分组成各自独立的「母子横线」，从该配偶名下引出；
        // 没有母亲信息（未填 / 不是父亲的配偶 / 被隐私脱敏 / 未启用推断）的子女归「父亲直连」组。
        const lines = []
        const bars = {}
        const nodeById = new Map(nodes.map(n => [n.id, n]))
        b.ids.forEach((id) => {
          const ks = kidsIn(id)
          if (!ks.length) return
          const nd = nodeById.get(id)
          const res = buildKidLines(nd, ks.map(k => ({ id: k, x: ax(k), top: ay(k) })), { withMarks: true })
          res.lines.forEach(l => lines.push(l))
          if (res.bar) bars[id] = res.bar
        })
        return { x: bx, w: b.L.w, nodes, lines, bars }
      })
      /* 祖先链列：每组若仍需画祖先，就在该组各房首上方画一列并连线；
         若该组祖先已在上方画过（skipFrom），记下来供装页后拉「跨段引线」。 */
      const chainCols = []
      const skipHooks = []
      const chainBars = {}
      {
        let bi = 0
        ginfo.forEach((info) => {
          const myBlocks = info.g.pieces
          const myNodes = segBlocks.slice(bi, bi + myBlocks.length)
          bi += myBlocks.length
          const headNodes = []
          myNodes.forEach((sb, i) => {
            const b = myBlocks[i]
            const set = new Set(b.ids)
            b.ids.filter(id => !set.has(lineageParentId(byId.get(id)))).forEach((id) => {
              const n = sb.nodes.find(x => x.id === id)
              if (n) headNodes.push(n)
            })
          })
          if (info.skipFrom) { skipHooks.push({ fromId: info.skipFrom, heads: headNodes }); return }
          if (!info.chain.length) return
          // 房首找不到时祖先链也要画出来，否则链上的人没排进书页
          const cx = headNodes.length
            ? (Math.min(...headNodes.map(n => n.x)) + Math.max(...headNodes.map(n => n.x))) / 2
            : LABEL_COL + 70
          const cnodes = info.chain.map((id) => {
            const m = byId.get(id)
            const top = rowTopAt(genOf(m))
            const spousesOf = spousePlan(id)
            let lx = cx - nameHalf, rx = cx + nameHalf
            if (spousesOf.length) rx = Math.max(rx, cx + spousesOf[spousesOf.length - 1].right + 2)
            minX = Math.min(minX, lx); maxX = Math.max(maxX, rx)
            return { id, x: cx, top, chars: Array.from(nm(m)), rankChars: [], markCols: [], spouses: spousesOf }
          })
          const clines = []
          cnodes.forEach((n, k) => {
            const pBottom = n.top + 12 + n.chars.length * NAME_LH + 4
            if (k < cnodes.length - 1) {
              clines.push(`M${n.x} ${pBottom} L${n.x} ${cnodes[k + 1].top - 14}`)
            }
          })
          if (cnodes.length) {
            // 末位祖先 = 下面各房首的父亲：同样按母亲分组、从各自配偶名下引出。
            // 祖先链节点以前不画配偶（spouses: []），李渊这类被拆成祖先链的节点看起来就「没有配偶」；
            // 现在补上配偶列，并让母子线先从配偶名下引出再落到各房首。
            const last = cnodes[cnodes.length - 1]
            const res = buildKidLines(last, headNodes, { withMarks: false })
            res.lines.forEach(l => clines.push(l))
            if (res.bar) chainBars[last.id] = res.bar
          }
          chainCols.push({ x: 0, w: 0, nodes: cnodes, lines: clines })
        })
      }
      const contText = plan.label || ((cont && remainChain.length) ? ('接前页' + (() => {
        const p = blocks.find(b => b.parent)
        const pm = p ? byId.get(p.parent) : null
        return pm ? '　' + nm(pm) + '（' + genLabel(genOf(pm)) + '）' : ''
      })()) : '')
      if (contText) maxX = Math.max(maxX, 2 + contText.length * 12)   // 「接前页」小字也占宽
      // 世代标签行（本段唯一一套；首字基线对齐本行姓名的首字基线）
      const rows = []
      for (let g = minG; g <= maxG; g++) {
        const label = genLabel(g)
        const chars = Array.from(label)
        const y = rowTopAt(g)
        rows.push({ y, y0: y + 14, label, chars })
      }
      // 段高：与「纯文字连线」同一口径——按「到最后一世的行首 + 最后一世姓名高度」算，
      // 配偶列那点溢出留给段间距吃掉（26px 间距 > 溢出 15px）。
      const lastRowChars = Math.max(1, ...segBlocks.flatMap(b => b.nodes.filter(n => n.top >= rowTopAt(maxG) - 1).map(n => n.chars.length)))
      const h = rowTopAt(maxG) + 12 + lastRowChars * NAME_LH + 8
      const bars = {}
      segBlocks.forEach((b) => Object.assign(bars, b.bars || {}))
      Object.assign(bars, chainBars)
      // 祖先链节点也算矩形（引线不能压它们）
      chainCols.forEach((cc) => cc.nodes.forEach((n) => {
        let r = n.x + 9
        let b = n.top + 12 + n.chars.length * NAME_LH + 4
        ;(n.spouses || []).forEach((sp) => {
          r = Math.max(r, n.x + sp.right + 2)
          b = Math.max(b, spouseInkBottomAt(n.top, sp))
        })
        rects.push({ l: n.x - 9, r, t: n.top - 14, b })
      }))
      return {
        s: K * shrink, h, minG, maxG, rows, bars, rects, contText, chainCols, skipHooks, links: [],
        x0: minX, x1: maxX,
        blocks: chainCols.length ? [...chainCols, ...segBlocks] : segBlocks
      }
    }

    /* ===== 5. 装页：一个半幅内自上而下叠多个提段；右半 → 左半 → 下一页 ===== */
    const out = []
    let pageIdx = -1, half = 'R', yCur = 0
    let drawnPos = new Map()          // 本半幅内已画成员 → 页坐标（用于跨段引线）
    const segExtents = {}             // 段 key → 内容左右沿（页坐标，未含渲染偏移）
    let drawnBars = new Map()         // 本半幅内已画节点的兄弟横杠 → 页坐标
    const newPage = () => {
      pageIdx++
      out[pageIdx] = { segs: [], meta: '世系圖', ear: '世系圖' }
      half = 'R'; yCur = 0; drawnPos = new Map(); drawnBars = new Map()
    }
    const nextHalf = () => {
      if (half === 'R') { half = 'L'; yCur = 0; drawnPos = new Map(); drawnBars = new Map() } else newPage()
    }
    const placePlan = (plan) => {
      if (pageIdx < 0) newPage()
      const chainIds = [...new Set((plan.groups || []).flatMap(g => g.chain || []))]
      const mkSkip = () => new Set(chainIds.filter(id => drawnPos.has(id)))
      let seg = buildSeg(plan, mkSkip())
      if (yCur > 0 && yCur + seg.h > HALF_USABLE_H) { nextHalf(); seg = buildSeg(plan, mkSkip()) }
      // 世代标签列固定贴半幅左边（属主：标签要对齐）→ 不再按墨迹居中
      const halfX0 = half === 'R' ? BOX_R : BOX_L
      seg.x = halfX0 + GUTTER
      seg.y = GUTTER + yCur
      seg.half = half
      // 跨段引线：祖先已在上方 → 从它的兄弟横杠末端就近找竖直空档下来（不再复制祖先名）
      const segKey = pageIdx + '-' + out[pageIdx].segs.length
      const lowerRects = (seg.rects || []).map(r => ({
        l: seg.x + seg.s * r.l, r: seg.x + seg.s * r.r,
        t: seg.y + seg.s * r.t, b: seg.y + seg.s * r.b
      }))
      seg.skipHooks.forEach((hk) => {
        const from = drawnPos.get(hk.fromId)
        if (!from) return
        const bar0 = drawnBars.get(hk.fromId) || null
        const up = segExtents[from.key] || { L: seg.x, R: seg.x, rects: [] }
        const heads = hk.heads.map(h => ({ x: h.x, top: h.top }))
        seg.links.push({
          upperKey: from.key, fx0: from.x, fy0: from.y,
          upL: up.L, upR: up.R,
          bar: bar0,      // 上方那条兄弟横杠（页坐标）：有就从横杠末端接着走
          heads
        })
      })
      // 记录本段画过的成员位置（供后续段引线）
      segExtents[segKey] = {
        L: seg.x + seg.s * seg.x0, R: seg.x + seg.s * seg.x1, rects: lowerRects
      }
      Object.entries(seg.bars || {}).forEach(([id, bar]) => {
        drawnBars.set(+id, {
          y: seg.y + seg.s * bar.y, xL: seg.x + seg.s * bar.xL, xR: seg.x + seg.s * bar.xR, key: segKey
        })
      })
      seg.blocks.forEach((b) => b.nodes.forEach((n) => {
        drawnPos.set(n.id, {
          x: seg.x + seg.s * n.x,
          y: seg.y + seg.s * (n.top + 12 + n.chars.length * NAME_LH + 4),
          key: segKey
        })
      }))
      out[pageIdx].segs.push(seg)
      yCur += seg.h + SEG_GAP
    }
    segments.forEach(placePlan)

    /* ===== 6. 补排兜底：人不丢失 =====
       正常拆分已保证全员排入（多根分区）；这里再自检一遍，万一仍有人没排进
       （挂接异常/未来排版改动），按五世窗口分段补排到世系图末尾并横幅说明
       哪部分、什么原因，而不是只报「没排进书页」让人找不到。 */
    const placedIds = new Set()
    out.forEach(pg => pg.segs.forEach(seg => seg.blocks.forEach(b => b.nodes.forEach(n => placedIds.add(n.id)))))
    const unplaced = list.filter(m => !placedIds.has(m.id))
    if (unplaced.length) {
      console.warn('[世系圖] 未能按房支排入，已补排末尾', unplaced.map(m => m.id))
      const byWin = new Map()
      unplaced.forEach((m) => {
        const w = Math.floor((genOf(m) - gMin) / STEP)
        if (!byWin.has(w)) byWin.set(w, [])
        byWin.get(w).push(m.id)
      })
      ;[...byWin.keys()].sort((a, b) => a - b).forEach((w) => {
        const ids = byWin.get(w)
        for (let i = 0; i < ids.length; i += 24) {
          const chunk = ids.slice(i, i + 24)
          placePlan({
            label: '补排（未能按房支排入）',
            groups: [{ chain: [], key: 'rescue', pieces: [{ ids: chunk, L: roomLayout(chunk), cont: false, parent: 0, chain: [] }] }]
          })
        }
      })
      out.rescueNote = unplacedBookNote(unplaced, {
        byId, cutIds, nameOf: nm,
        parentIdOf: (m) => lineageParentId(m)
      }, true)
    }

    return out
  } catch (e) {
    errMsg.value = bookLayoutErrorText(e)
    return []
  }
})

// 自检：把「本库里所有成员」与「已经排进书页的成员」比一遍。
// 补排兜底后正常无人丢失；横幅说明哪部分没能按房支排入、原因分类、已补排末尾。
const missingNote = computed(() => {
  if (pages.value && pages.value.rescueNote) return pages.value.rescueNote
  const list = dedupeMembersById(members.value || [])
  if (!list.length) return ''
  const placed = new Set()
  ;(pages.value || []).forEach((pg) => pg.segs.forEach((seg) => seg.blocks.forEach((b) => b.nodes.forEach((n) => placed.add(n.id)))))
  const miss = list.filter(m => !placed.has(m.id))
  if (!miss.length) return ''
  const byId = new Map(list.map(m => [m.id, m]))
  return unplacedBookNote(miss, { byId, nameOf: nm, parentIdOf: (m) => lineageParentId(m) }, false)
})

/* ===== 6. 居中：已改为「标签列贴左 + 每提同宽」，不再做渲染后测量平移
   （平移会让每提各自挪动，世代标签就对不齐了）。 ===== */
const segDx = ref({})

// 跨段引线路径：祖先下沿（含它那段的平移）→ 竖直下来 → 横杠 → 各房首
function linkPath(seg, pi, si, lk) {
  const dxThis = segDx.value[pi + '-' + si] || 0
  const dxUp = segDx.value[lk.upperKey] || 0
  const ox = seg.x + dxThis
  const sPage = seg.s || 1
  const toX = (px) => (px - ox) / sPage
  const toY = (py) => (py - seg.y) / sPage
  const heads = lk.heads
  const headsL = Math.min(...heads.map(h => h.x))
  const headsR = Math.max(...heads.map(h => h.x))
  const barY = Math.min(...heads.map(h => h.top)) - 22          // 本段房首横杠（局部）
  // 走线（属主 2026-11-24 定）：从「行二」这种最后一个已画子女的位置出发 →
  // 下移 12px（离开横杠，避免看成同一根）→ 走到**整幅图最右边之外** → 竖下来 → 进本段房首横杠
  const upR = lk.upR + dxUp
  const loR = seg.x + sPage * seg.x1 + dxThis
  const lanePage = Math.max(upR, loR) + 18.5 * sPage     // 图外再留半个字宽（属主 2026-11-24）
  const lane = toX(lanePage)
  const startX = toX((lk.bar ? lk.bar.xR : lk.fx0) + dxUp)
  const startY = toY(lk.bar ? lk.bar.y : lk.fy0)
  const parts = [
    `M${startX.toFixed(1)} ${startY.toFixed(1)} L${lane.toFixed(1)} ${startY.toFixed(1)} L${lane.toFixed(1)} ${barY.toFixed(1)}`
  ]
  const barL = Math.min(lane, headsL)
  const barR = Math.max(lane, headsR)
  parts.push(`M${barL.toFixed(1)} ${barY.toFixed(1)} L${barR.toFixed(1)} ${barY.toFixed(1)}`)
  heads.forEach(h => parts.push(`M${h.x.toFixed(1)} ${barY.toFixed(1)} L${h.x.toFixed(1)} ${(h.top - 14).toFixed(1)}`))
  return parts.join(' ')
}

async function printAll() {
  renderAllPages.value = true
  await nextTick()
  await new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r)))
  window.print()
}
function scrollTop() {
  window.scrollTo({ top: 0, behavior: 'smooth' })
  const el = document.scrollingElement || document.documentElement
  if (el) el.scrollTop = 0
}
function goBack() {
  if (window.history.length > 1) window.history.back()
}

onMounted(async () => {
  setupPageWindow()
  window.addEventListener('beforeprint', onBeforePrintPages)
  window.addEventListener('afterprint', onAfterPrintPages)
  try { printMq = window.matchMedia('print'); printMq.addEventListener('change', onPrintMq) } catch (e) { /* ignore */ }
  loading.value = true
  loadErr.value = ''
  // 全局开关「无母归正配」（默认关，宿主没传 prop 时才用）/「入赘挂岳父」（默认开）：自己取一次
  api.get('/settings/family-surname')
    .then(({ data }) => {
      if (props.inferMother === null) inferMotherLocal.value = !!(data && data.mother_default)
      ruzhuiHangOn.value = !data || data.ruzhui_hang_father_in_law !== false
    })
    .catch(() => {})
  try {
    if (Array.isArray(props.membersIn) && props.membersIn.length) {
      members.value = props.membersIn
    } else {
      const { data } = await api.get('/members/with-spouses')
      members.value = Array.isArray(data) ? data : []
      if (!members.value.length) loadErr.value = '暂无成员数据，请确认当前房支/分支'
    }
  } catch (e) {
    const st = (e && e.response && e.response.status) || '网络错误'
    loadErr.value = `取数失败：GET /api/members/with-spouses → ${st}`
    members.value = []
  } finally { loading.value = false }
})
// 页数回传宿主（目录条目 / 页码顺接要用）
watch(() => pages.value.length, (n) => emit('pages', n), { immediate: true })
</script>

<style scoped>
.bp-wrap { padding: 10px; }
.bp-float { position: fixed; right: 24px; bottom: 28px; z-index: 3000; display: flex; flex-direction: column;
            align-items: center; gap: 12px; }   /* 两个按钮同一列、居中对齐 */
/* 悬浮按钮：两个一样大、同一右沿；直径 52px、箭头 22px */
.bp-fab { width: 52px !important; height: 52px !important; min-width: 52px !important; padding: 0 !important;
          font-size: 22px !important; line-height: 1 !important; display: flex; align-items: center; justify-content: center;
          box-shadow: 0 4px 14px rgba(0, 0, 0, .18); }
.bp-fab + .bp-fab { margin-left: 0 !important; }
.bp-bar { display: flex; align-items: center; gap: 12px; margin-bottom: 10px; }
.bp-title { font-weight: 600; }
.bp-hint { color: #999; font-size: 12px; }
.bp-err { background: #fff1f0; border: 1px solid #ffa39e; color: #a8071a; padding: 6px 10px; font-size: 12px; white-space: pre-wrap; margin-bottom: 10px; }
.bp-page { background: #fff; margin-bottom: 16px; }
/* 1800 人规模：SVG 窗口化渲染（见 setupPageWindow），页框常驻占位保页高；
   content-visibility 再兜已挂载页的离屏绘制；打印展开全量后恢复 visible */
@media screen {
  .bp-page { content-visibility: auto; contain-intrinsic-height: auto 1123px; }
}
/* SVG 与 .page-body 同尺寸（1507×1087）：1 单位 = 1px，不 letterbox、不裁底 */
.bp-svg { width: 100%; height: 100%; display: block; }
.nm { font-family: "Songti SC", "SimSun", "STSong", "宋体", serif; }
@media print {
  @page { size: A3 landscape; margin: 0; }
  .bp-bar, .bp-float { display: none !important; }
  .bp-wrap { padding: 0; }
  .bp-page { margin: 0; page-break-after: always; break-after: page; }
}
</style>
