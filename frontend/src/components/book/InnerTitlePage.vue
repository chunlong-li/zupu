<template>
  <!-- 內封（書名頁）：封面之後、譜序之前的一頁
       实物依据：參考圖集 实体族谱/题名-01（一頁只有书名大字＋雙邊框）、牌记-02（内封右/左下小字「敦本堂藏板」）
       版式口径：
         · orientation="vertical"（默认，分卷谱/叠记两本谱书沿用）：**原版式一字未改** ——
           竖排書名居中、左下「歲次／修次」两竖列、右下「X堂藏板」竖排；
         · orientation="horizontal"（苏氏垂珠体，2026-12-02 属主要求）：**整页所有文字一律横排** ——
           書名居中偏上 → 书名下一道短雙線 → 页面下方左右分列：
           左下「歲次XX　修次」、右下「X堂藏板」；
           書名用**固定字号**（unit×6，与字数无关、不再量测缩放），允许回車換行 + 超宽自动折行；
           歲次/修次/藏板三组仍按各自可用宽度缩字号（过长不出框）；
         · 雙線邊框由宿主頁的版框提供（三本谱书各自已有：.board+.bin / .cover+.cover-inner 皆为雙線）；
         · 右下角「X堂藏板」——堂号取自设置 tanghao，**没有堂号则整行不显示**；
         · 左下角小字「歲次XX　修次」（可选）。 -->
  <div class="itp" :class="isHorizontal ? 'itp-h' : 'itp-v'"
       :style="{ '--itp-u': unit + 'px' }" ref="rootEl">
    <!-- ===== 竖排（默认，原逻辑原样保留）：書名居中 + 左下兩竖列 + 右下藏板竖排 ===== -->
    <template v-if="!isHorizontal">
      <div class="itp-title"
           :style="{ fontSize: titleFs + 'px', letterSpacing: titleLs + 'px' }">{{ title }}</div>
      <div class="itp-date" v-if="yearLabel || xiuci">
        <div class="itp-y" v-if="yearLabel">{{ yearLabel }}</div>
        <div class="itp-x" v-if="xiuci">{{ xiuci }}</div>
      </div>
      <div class="itp-cang" v-if="cang">{{ cang }}</div>
    </template>

    <!-- ===== 横排（苏氏垂珠体内封）：所有文字都横排，重新分块排布 ===== -->
    <template v-else>
      <!-- 書名块：水平居中、垂直偏上（top:40% 指整块中心）；固定字号 + 允许换行（回車原样断行 / 超宽自动折行） -->
      <div class="itp-head-h">
        <div class="itp-title itp-title-h" :style="hStyle">{{ title }}</div>
      </div>
      <!-- 页脚块：左右分列、同基线；任一行为空则不占位 -->
      <div class="itp-bottom-h" v-if="yearLabel || xiuci || cang">
        <div class="itp-date-h" v-if="yearLabel || xiuci" :style="dateStyle">
          <span class="itp-y-h" v-if="yearLabel">{{ yearLabel }}</span>
          <span class="itp-x-h" v-if="xiuci">{{ xiuci }}</span>
        </div>
        <div class="itp-cang-h" v-if="cang" :style="cangStyle">{{ cang }}</div>
      </div>
      <!-- 横排量测探针：与真实元素同字体/同字距/同间距的 100px 副本，绝对定位 + visibility:hidden，
           只为量出「这段字在 100px 时有多宽」，不参与排版、打印不可见。
           ⚠️ 書名已改固定字号（与字数无关）→ 不再需要探针；只剩 date / cang 两组小字。 -->
      <div class="itp-probe itp-probe-date" aria-hidden="true" data-probe="date" ref="probeDateEl">
        <span v-if="yearLabel">{{ yearLabel }}</span><span v-if="xiuci">{{ xiuci }}</span>
      </div>
      <div class="itp-probe itp-probe-cang" aria-hidden="true" data-probe="cang" ref="probeCangEl">{{ cang }}</div>
    </template>
  </div>
</template>

<script setup>
import { computed, nextTick, onMounted, ref, watch } from 'vue'

const props = defineProps({
  title: { type: String, default: '族譜' },        // 书名（与封面同题）
  tanghao: { type: String, default: '' },          // 堂号；空 → 不显示「藏板」行
  yearLabel: { type: String, default: '' },        // 紀年，如「歲次丙午」；空则不显示
  xiuci: { type: String, default: '' },            // 修次，如「重修」；與紀年各占一竖列
  unit: { type: Number, default: 16 },             // 基准字号（px）：A3 横版 16、A3 竖版 ≈8.8
  pageH: { type: Number, default: 1123 },          // 宿主页内框高（px），用于竖排书名自适应
  orientation: { type: String, default: 'vertical' }, // 'vertical' 竖排 / 'horizontal' 横排
  pageW: { type: Number, default: 1551 },          // 宿主页内框宽（px），用于横排各行自适应
})

const chars = computed(() => Array.from(String(props.title || '')))
const cang = computed(() => (props.tanghao ? String(props.tanghao).trim() + '藏板' : ''))
const isHorizontal = computed(() => props.orientation === 'horizontal')

// ===== 竖排（原逻辑，未改）：可用高 = 0.68 × 页内高；单字推进（字号+字距）× 字数 ≤ 可用高 =====
const titleFs = computed(() => {
  const n = Math.max(1, chars.value.length)
  const avail = Math.max(120, props.pageH * 0.68)
  const cap = props.unit * 9.2                      // 设计字号（4 字时 = 封面同款）
  return Math.max(20, Math.round(Math.min(cap, (avail / n) * 0.82)))
})
const titleLs = computed(() => {
  const n = Math.max(1, chars.value.length)
  const avail = Math.max(120, props.pageH * 0.68)
  return Math.max(2, Math.round(Math.min(props.unit * 2.4, avail / n - titleFs.value)))
})

// ===== 横排：書名固定字号（与字数无关）+ 允许换行；页脚两组仍按可用宽度等比缩字号 =====
const H_LETTER_SPACING = 0.14   // 書名字距 0.14em
const H_MAX_WIDTH_RATIO = 0.82  // 書名最大占版心宽 82%：超宽自动折行，左右各留 9%（不贴版框）
const H_LINE_HEIGHT = 1.25      // 書名行距 1.25
const H_TITLE_EM = 7.875        // 書名固定字号 = unit × 7.875（unit=16 → 126px @1551 版心；96 → 126，即补回上次缩小量的一半）
const H_DATE_CAP_EM = 1.7       // 「歲次／修次」设计字号 = unit × 1.7（unit=16 → 27px）
const H_DATE_LS = 0.20          // 「歲次／修次」字距 0.20em
const H_DATE_GAP = 0.80         // 「歲次丙午」与「重修」之间 0.80em
const H_CANG_CAP_EM = 2.1       // 「X堂藏板」设计字号 = unit × 2.1（unit=16 → 34px）
const H_CANG_LS = 0.24          // 「X堂藏板」字距 0.24em
const H_BOTTOM_RATIO = 0.40     // 页脚左右各占版心宽 40%（两侧各 8% 边距 + 中间至少 4% 空隙）
const PROBE_FS = 100            // 探针基准字号

const rootEl = ref(null)
const probeDateEl = ref(null)
const probeCangEl = ref(null)
const measuredDateFs = ref(0)   // 页脚两组实测字号（0 = 还没量到 → 用兜底估算）
const measuredCangFs = ref(0)

// 页脚兜底：把「字距 + 两段之间的 gap」都折成等效字数，再按可用宽估算
const fallbackDateFs = computed(() => {
  const nY = Array.from(String(props.yearLabel || '')).length
  const nX = Array.from(String(props.xiuci || '')).length
  if (!nY && !nX) return 1
  const n = nY + nX + (nY && nX ? H_DATE_GAP : 0)
  const avail = Math.max(60, props.pageW * H_BOTTOM_RATIO)
  const cap = Math.max(1, props.unit * H_DATE_CAP_EM)
  return Math.max(1, Math.floor(Math.min(cap, avail / n / (1 + H_DATE_LS))))
})
const fallbackCangFs = computed(() => {
  const n = Math.max(1, Array.from(String(cang.value || '')).length)
  const avail = Math.max(60, props.pageW * H_BOTTOM_RATIO)
  const cap = Math.max(1, props.unit * H_CANG_CAP_EM)
  return Math.max(1, Math.floor(Math.min(cap, avail / n / (1 + H_CANG_LS))))
})

// 固定字号：只跟版心基准 unit 有关，**与标题字数无关**（4 字 / 20 字 / 多行同一个字号）
const hFs = computed(() => Math.round(props.unit * H_TITLE_EM))
const hLs = computed(() => Math.round(hFs.value * H_LETTER_SPACING))
// letter-spacing 会在**每行末字之后**也补一份字距（肉眼看不见），若不管，每行会偏左半字距。
// 补一个等量的 padding-left（配合 box-sizing:border-box）：每行字形块左右留白相等 → 行中心 = 版心中心。
const hStyle = computed(() => ({
  fontSize: hFs.value + 'px',
  letterSpacing: hLs.value + 'px',
  lineHeight: String(H_LINE_HEIGHT),
  paddingLeft: hLs.value + 'px',
  maxWidth: H_MAX_WIDTH_RATIO * 100 + '%',
}))

const dateFs = computed(() => (measuredDateFs.value > 0 ? measuredDateFs.value : fallbackDateFs.value))
const dateLs = computed(() => Math.max(1, Math.round(dateFs.value * H_DATE_LS)))
const dateGap = computed(() => Math.round(dateFs.value * H_DATE_GAP))
// 字号/字距给在容器上，两个 span 继承 → 量到的组合宽与实际排版同口径
const dateStyle = computed(() => ({
  fontSize: dateFs.value + 'px',
  letterSpacing: dateLs.value + 'px',
  gap: dateGap.value + 'px',
}))
const cangFs = computed(() => (measuredCangFs.value > 0 ? measuredCangFs.value : fallbackCangFs.value))
const cangLs = computed(() => Math.max(1, Math.round(cangFs.value * H_CANG_LS)))
const cangStyle = computed(() => ({
  fontSize: cangFs.value + 'px',
  letterSpacing: cangLs.value + 'px',
}))

// 量探针宽度 → 反推字号：探针 100px 时宽 probeW，版心可容 avail，则字号 = 100 × avail / probeW。
// 探针与版心同处一个 CSS zoom 上下文，两处 rect 同时被缩放 → 比例与 zoom 无关，
// 所以屏幕预览缩到 50% 也不会把打印字号算小。
function fitFs(probe, hostW, ratio, capEm) {
  if (!probe) return 0
  const probeW = probe.getBoundingClientRect().width
  if (!(probeW > 0) || !isFinite(probeW)) return 0
  const avail = hostW * ratio
  const cap = Math.max(1, props.unit * capEm)
  return Math.max(1, Math.floor(Math.min(cap, PROBE_FS * avail / probeW)))
}

function measure() {
  if (!isHorizontal.value) return
  const host = rootEl.value
  if (!host) return
  const hostW = host.getBoundingClientRect().width
  if (!(hostW > 0) || !isFinite(hostW)) return
  const d = fitFs(probeDateEl.value, hostW, H_BOTTOM_RATIO, H_DATE_CAP_EM)
  if (d > 0) measuredDateFs.value = d
  const c = fitFs(probeCangEl.value, hostW, H_BOTTOM_RATIO, H_CANG_CAP_EM)
  if (c > 0) measuredCangFs.value = c
}

async function remeasure() {
  // 先回兜底值（偏小、必然放得下），避免改字瞬间撑出版心
  measuredDateFs.value = 0
  measuredCangFs.value = 0
  await nextTick()
  measure()
}

onMounted(async () => {
  await nextTick()
  measure()
  // 系统字体（宋体/楷体）首帧可能还没 ready → 字体就绪后再量一次，避免按回退字体算错字号
  try { if (document.fonts && document.fonts.ready) document.fonts.ready.then(measure) } catch (e) { /* 老内核无 FontFaceSet */ }
})
// 页脚两段文案改了才要重新量（書名固定字号、换行由 CSS 处理，不需要量）；
// 「✏️ 自定義」弹窗里的標題/堂號/修次是实时绑定的。
watch([() => props.tanghao, () => props.yearLabel, () => props.xiuci,
  () => props.orientation, () => props.pageW, () => props.unit], remeasure)
</script>

<style scoped>
.itp {
  position: relative; width: 100%; height: 100%; box-sizing: border-box;
  font-size: var(--itp-u, 16px);
  display: flex; align-items: center; justify-content: center;
  font-family: "Songti SC", "SimSun", "STSong", "宋体", serif;
  color: #1a1a1a; overflow: hidden;
}
/* ===== 竖排（默认，未改）===== */
.itp-title {
  writing-mode: vertical-rl; text-orientation: upright;
  font-family: "KaiTi", "STKaiti", "Kaiti SC", "楷体", serif;
  font-weight: 700; line-height: 1; color: #111;
  padding: 0 0.18em; white-space: nowrap;
}
/* 左下小字：紀年一竖列 + 修次一竖列（由右而左），不再用全角空格免得自动换列 */
.itp-date {
  position: absolute; left: 8%; bottom: 10%;
  display: flex; flex-direction: row-reverse; align-items: flex-start; gap: 0.7em;
}
.itp-y, .itp-x {
  writing-mode: vertical-rl; text-orientation: upright;
  font-size: 1.35em; letter-spacing: 0.34em; color: #3a2a18; line-height: 1.2; white-space: nowrap;
}
/* 右下小字：X堂藏板（堂号为空则此行不渲染） */
.itp-cang {
  position: absolute; right: 8%; bottom: 10%;
  writing-mode: vertical-rl; text-orientation: upright;
  font-size: 1.75em; letter-spacing: 0.30em; color: #3a2a18; line-height: 1.2;
}

/* ===== 横排（苏氏垂珠体内封）：整页文字全部横排 =====
   版式 = 现代书籍扉页：書名居中偏上 + 書名下短雙線 + 页脚左右落款/藏板。
   三块都是绝对定位（坐标按版心百分比），互不挤压；字号由内联 style 给（实测版心宽算出）。 */
.itp-h { display: block; }
/* 書名块：left/right:0 让块占满版心宽；top:40% + translateY(-50%) = 整块中心在版心 40% 高处
   （書名本体的中心再略高一点，视觉上就是「居中偏上」）。 */
.itp-head-h {
  position: absolute; left: 0; right: 0; top: 40%;
  transform: translateY(-50%);
  display: flex; flex-direction: column; align-items: center;
}
/* 横排書名：固定字号（由 hStyle 内联给，与字数无关）+ 允许换行 + 居中 + 行距 1.25
   white-space:pre-wrap → 用户输入的 \n 原样断行；max-width 82% + overflow-wrap → 超宽自动折行。
   box-sizing:border-box → maxWidth 含 padding-left（抵消每行末字后的字距，保证每行都真居中）。 */
.itp-title-h {
  writing-mode: horizontal-tb; text-orientation: mixed;
  font-family: "Songti SC", "STSong", "SimSun", "宋体", "KaiTi", "STKaiti", "楷体", serif;
  font-weight: 700; color: #111;
  padding: 0; margin-left: 0; text-align: center;
  white-space: pre-wrap; overflow-wrap: break-word;
  box-sizing: border-box;
  flex: 0 0 auto;              /* 不许被 flex 压缩（压缩只会让字形溢出框） */
}
/* 書名下的短雙線：宽 22% 版心、间距随版心宽（不随書名字号，长短标题观感一致） */
.itp-rule-h {
  width: 22%; height: 0; margin-top: 2.2%;
  border-top: 3px double #6b5a44; opacity: 0.55;
}
/* 页脚：左右分列、同一基线；左右各 8% 边距（与竖排版落款位置同口径） */
.itp-bottom-h {
  position: absolute; left: 8%; right: 8%; bottom: 10%;
  display: flex; align-items: baseline; justify-content: space-between;
}
/* 岁次 + 修次：一行横排、两者之间留 0.8em（字号/字距/间距由 dateStyle 内联给） */
.itp-date-h {
  display: flex; flex-direction: row; align-items: baseline;
  writing-mode: horizontal-tb; text-orientation: mixed;
  color: #3a2a18; line-height: 1.2; white-space: nowrap;
}
.itp-y-h, .itp-x-h {
  writing-mode: horizontal-tb; text-orientation: mixed;
  font-size: inherit; letter-spacing: inherit; line-height: inherit;
  white-space: nowrap;
}
/* X堂藏板：横排、贴右（字号/字距由 cangStyle 内联给） */
.itp-cang-h {
  writing-mode: horizontal-tb; text-orientation: mixed;
  color: #3a2a18; line-height: 1.2; white-space: nowrap; text-align: right;
}
/* 量测探针：与真实元素同字体/字距/间距的 100px 副本（visibility:hidden，不参与排版/打印） */
.itp-probe {
  position: absolute; left: 0; top: 0; visibility: hidden; pointer-events: none;
  font-size: 100px; line-height: 1; white-space: nowrap; margin: 0; border: 0;
  font-family: "Songti SC", "STSong", "SimSun", "宋体", "KaiTi", "STKaiti", "楷体", serif;
}
/* 岁次/修次探针：0.20em 字距 + 0.80em 段间距（与 dateStyle 的取整值同比例） */
.itp-probe-date { display: flex; gap: 0.80em; letter-spacing: 0.20em; font-weight: 400; }
/* 藏板探针：0.24em 字距 */
.itp-probe-cang { letter-spacing: 0.24em; font-weight: 400; }
</style>
