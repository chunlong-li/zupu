<template>
  <!-- 世代分层图：一行一辈（最上为第一世），左侧世代竖排标签；
       节点＝圆圈（圈内写身份/排行：男＝排行、族内女＝女、配偶＝配），姓名竖排在圈正下方，配偶并排于本人右侧；
       父子连线为直角折线；滚轮缩放、拖拽平移、点击进成员详情 -->
  <div class="gentree">
    <div v-if="layoutError" style="background:#fff1f0;border:1px solid #ffa39e;color:#a8071a;padding:6px 10px;margin-bottom:6px;font-size:12px;white-space:pre-wrap;max-height:120px;overflow:auto">
      分层图渲染出错：{{ layoutError }}
    </div>
    <div class="toolbar">
      <el-tag v-if="hasAncestors" size="small" effect="plain" type="info">含直系祖先链（单线到始祖）</el-tag>
      <span class="serif title">世代分层图</span>

      <span class="hint-inline">房支</span>
      <el-select :model-value="branchCtx.current" size="small" style="width: 190px"
                 filterable @change="onBranchChange">
        <el-option label="宗谱（全部）" :value="0" />
        <el-option v-for="o in flatOptions" :key="o.id" :label="o.label" :value="o.id" />
      </el-select>
      <el-checkbox :model-value="branchCtx.includeChildren" size="small"
                   @change="onIncludeChildrenChange">含下级</el-checkbox>

      <MemberSearchLocate :members="members" :branches="branchCtx.branches" width="170px" size="small" button-type="" @select="locateMember" />

      <el-button size="small" @click="zoomOut">－</el-button>
      <el-button size="small" @click="resetView">重置</el-button>
      <el-button size="small" @click="zoomIn">＋</el-button>
      <FontPicker />
      <el-dropdown size="small" trigger="click" @command="doExport">
        <el-button size="small" :loading="exporting">导出<el-icon class="el-icon--right"><arrow-down /></el-icon></el-button>
        <template #dropdown>
          <el-dropdown-menu>
            <el-dropdown-item command="png300">🖼️ PNG 高清（300DPI）</el-dropdown-item>
            <el-dropdown-item command="svg">📐 SVG 矢量图</el-dropdown-item>
            <el-dropdown-item command="svgFont">📐 SVG（内嵌字体）</el-dropdown-item>
            <el-dropdown-item command="pdf">🖨️ PDF（打印用）</el-dropdown-item>
            <el-dropdown-item command="canvasPdf">♾️ 无限画布 PDF（整图一页）</el-dropdown-item>
            <el-dropdown-item command="pagedPrint" divided>🖨️ 分页打印（A3/A4 分页 · 卷轴 · 索引页）</el-dropdown-item>
          </el-dropdown-menu>
        </template>
      </el-dropdown>
      <el-button size="small" :loading="loading" @click="load">刷新</el-button>

      <span class="hint">一行一辈 · 圈内：男排行 / 女「女」/ 配偶「配」 · 标记：失 > 夭 > 入 > 养 > 出 > 赘 > 祧 > 迁 > 止 · 兼祧：入兼 / 收兼 · 女与配偶实心 · 名竖排 · 滚轮缩放 · 拖拽平移 · 点击看详情</span>
      <span v-if="hasAdoptMark" class="adopt-legend" title="出继/入继、嗣孙文字与圆点颜色相同 = 同一次过继；兼祧在生父与每位嗣父下各挂一份，多条关系各用不同颜色">同色 = 同一次过继</span>
    </div>
    <LineageFilterBar :members="members" :ruzhui-hang-on="ruzhuiHangOn" @change="onLineageFilter" />

    <div class="canvas-wrap" ref="wrap" v-loading="loading"
         @wheel.prevent="onWheel" @pointerdown.prevent="onPointerDown" @click="onCanvasClick">
      <svg :width="svgW" :height="svgH" ref="svg" class="gen-svg" :class="{ 'tf-on': treeFontActive }" :style="treeFontStyle">
        <g :transform="`translate(${pan.x},${pan.y}) scale(${zoom})`">
          <!-- 世代横向分隔线 + 世代标签（先画底层，再画线，最后画节点） -->
          <g>
            <template v-for="r in rows" :key="'row' + (r.key || r.gen)">
              <line :x1="0" :x2="contentW" :y1="r.y - ROW_TOP" :y2="r.y - ROW_TOP"
                    stroke="#e3d6c2" stroke-width="1" />
              <g class="gen-tag">
                <rect :x="GEN_TAG_X" :y="r.y - ROW_TOP + 16" :width="GEN_TAG_W" :height="tagH(r)"
                      rx="2" fill="#8c2b1e" stroke="#5f1a11" stroke-width="1" />
                <text v-for="(ch, ci) in r.tagChars" :key="ci"
                      :x="GEN_TAG_X + GEN_TAG_W / 2" :y="r.y - ROW_TOP + 16 + 24 + ci * 20"
                      text-anchor="middle" font-family="Kaiti, STKaiti, KaiTi, Songti SC, SimSun, serif"
                      font-size="17" fill="#fdf6e6">{{ ch }}</text>
              </g>
              <!-- 第二支及以后：每支开头也重复画一组世代标签，滚到右边也能看出第几世 -->
              <g v-for="(bx, bi) in bandStarts.slice(1)" :key="'tag' + (r.key || r.gen) + '_' + bi" class="gen-tag">
                <rect :x="bx - 44" :y="r.y - ROW_TOP + 16" :width="GEN_TAG_W" :height="tagH(r)"
                      rx="2" fill="#8c2b1e" stroke="#5f1a11" stroke-width="1" />
                <text v-for="(ch, ci) in r.tagChars" :key="ci"
                      :x="bx - 44 + GEN_TAG_W / 2" :y="r.y - ROW_TOP + 16 + 24 + ci * 20"
                      text-anchor="middle" font-family="Kaiti, STKaiti, KaiTi, Songti SC, SimSun, serif"
                      font-size="17" fill="#fdf6e6">{{ ch }}</text>
              </g>
            </template>
            <!-- 外纪 / 内纪分界线（中间留出垂直空间，两组不再挤在同一世代行） -->
            <line v-if="waijiBoundaryY > 0" :x1="0" :x2="contentW" :y1="waijiBoundaryY" :y2="waijiBoundaryY"
                  stroke="#8c5a3c" stroke-width="1.2" stroke-dasharray="8,4" opacity="0.55" />
          </g>

          <!-- 连线（先画线，后画节点，保证线在圈下面） -->
          <g v-for="(c, i) in visibleConnections" :key="'c' + i">
            <path :d="c.d" :stroke="c.marry ? '#b08a68' : '#8c5a3c'" :stroke-width="c.marry ? 1 : 1.4"
                  :stroke-dasharray="c.marry ? '3,3' : undefined" fill="none" />
          </g>

          <!-- 节点 -->
          <g v-for="n in visibleNodes" :key="'n' + n.id">
            <!-- 主成员：圈 + 排行 + 竖排姓名 -->
            <g class="p-node" :data-mid="n.id" :data-real-mid="n.mid" :data-copy="n.copy ? 1 : 0" :data-parent-mid="n.parentMid || 0" @click.stop="onQuickNodeClick(n)">
              <circle v-if="lineageWufuIds.has(n.mid) || lineageJiuzuIds.has(n.mid) || lineageHighlightIds.has(n.mid)" :cx="n.cx" :cy="n.y" :r="R + 5" :fill="lineageJiuzuIds.has(n.mid) ? '#7fc8a9' : (lineageWufuIds.has(n.mid) ? '#f7c873' : 'none')" :fill-opacity="lineageWufuIds.has(n.mid) || lineageJiuzuIds.has(n.mid) ? 0.55 : 0" :stroke="lineageHighlightIds.has(n.mid) ? '#d9534f' : 'none'" stroke-width="2.5" pointer-events="none" />
              <!-- 方位快捷添加：选中态高亮圈（同人多份副本都圈出） -->
              <circle v-if="isQuickSelected(n)" class="quick-selected-ring"
                :cx="n.cx" :cy="n.y" :r="R + 4" fill="none" stroke="#409eff" stroke-width="2.5" vector-effect="non-scaling-stroke" />
              <circle :cx="n.cx" :cy="n.y" :r="R"
                      :fill="n.female ? '#8c2b1e' : '#fffdf6'"
                      :stroke="n.female ? '#5f1a11' : '#8c5a3c'"
                      :stroke-width="n.female ? 1.2 : 1.4" />
              <!-- 圈内中央：族内女性写「女」；族内男性留空（排行不入圈） -->
              <text v-if="n.center" :x="n.cx" :y="n.y" text-anchor="middle"
                    dominant-baseline="middle"
                    font-family="Kaiti, STKaiti, KaiTi, Songti SC, SimSun, serif"
                    font-size="13"
                    :fill="n.female ? '#fdf6e6' : '#8c2b1e'">{{ n.center }}</text>
              <!-- 标注：止/失/出/入/赘。中央空闲（男性）→ 居中大字；中央被「女」占用 → 圈内上缘小字；
                   每个节点只显示一个（优先级 失>入>出>赘>止）；配偶不显示标注 -->
              <text v-if="n.mark" class="p-mark" :x="n.cx" :y="n.center ? n.y - R + 11 : n.y" text-anchor="middle"
                    :dominant-baseline="n.center ? 'text-after-edge' : 'middle'"
                    font-family="Kaiti, STKaiti, KaiTi, Songti SC, SimSun, serif"
                    :font-size="n.mark.length > 1 ? 10 : (n.center ? 7.5 : 13)"
                    :fill="n.female ? '#fdf6e6' : (n.markColor || '#8c2b1e')">{{ n.mark }}</text>
              <!-- 过继配对同色圆点：每条关系一个，颜色与出继/入继/嗣孙文字相同 -->
              <circle v-for="(d, di) in n.markDots" :key="'md' + di"
                      :cx="n.cx + (di - (n.markDots.length - 1) / 2) * 8" :cy="n.y - R - 6" r="2.6"
                      :fill="d.color" class="adopt-dot" :data-rel="d.key || null"><title>{{ d.title }}</title></circle>
              <text v-for="(ch, ci) in n.chars" :key="'nc' + ci"
                    :x="n.cx" :y="n.y + R + 16 + ci * NAME_LH" text-anchor="middle"
                    font-family="Kaiti, STKaiti, KaiTi, Songti SC, SimSun, serif"
                    font-size="15" fill="#3a2a18">{{ ch }}</text>
            </g>

            <!-- 配偶：并排于本人右侧，同样 圈 + 竖排姓名 -->
            <g v-for="(s, si) in n.spouses" :key="'s' + s.key" class="p-node" :data-sid="n.id + '-' + si"
               @click.stop="goSpouse(s.sid)">
              <circle :cx="s.cx" :cy="n.y" :r="R" fill="#8c2b1e" stroke="#5f1a11" stroke-width="1.2" />
              <!-- 配偶：圈内中央写字（实心圆反白）：男性配偶写「配」；女儿配偶写「赘 / 婿」 -->
              <text :x="s.cx" :y="n.y" text-anchor="middle" dominant-baseline="middle"
                    font-family="Kaiti, STKaiti, KaiTi, Songti SC, SimSun, serif"
                    font-size="13" fill="#fdf6e6">{{ s.center }}</text>
              <text v-if="s.mark" :x="s.cx" :y="n.y + 11" text-anchor="middle" dominant-baseline="middle"
                    font-family="Kaiti, STKaiti, KaiTi, Songti SC, SimSun, serif"
                    font-size="8" fill="#fdf6e6">{{ s.mark }}</text>
              <text v-for="(ch, ci) in s.chars" :key="'sc' + ci"
                    :x="s.cx" :y="n.y + R + 16 + ci * NAME_LH" text-anchor="middle"
                    font-family="Kaiti, STKaiti, KaiTi, Songti SC, SimSun, serif"
                    font-size="15" fill="#5a3a2a">{{ ch }}</text>
              <!-- 女儿配偶：入赘 / 女婿 竖排小标签（未标=女婿；贴配偶姓名右侧，2 字共 20px < 姓名行高，不压字） -->
              <text v-for="(ch, ci) in s.sonLawChars" :key="'sl' + ci"
                    :x="s.cx + 12" :y="n.y + R + 16 + ci * 10" text-anchor="middle"
                    class="sp-inlaw-tag" :data-inlaw="s.sonInLaw"
                    font-family="Kaiti, STKaiti, KaiTi, Songti SC, SimSun, serif"
                    font-size="8" fill="#9a5b2c">{{ ch }}</text>
            </g>
          </g>
        </g>
      </svg>
      <!-- 方位快捷添加：公共叠加层 + 人物卡片 + 编辑/配偶弹窗（固定像素，随缩放/平移跟随节点） -->
      <QuickAddAround
        ref="quickRef"
        :members="members"
        :enabled="quickAddEnabled"
        :settings="quickSettings"
        :anchor="quickAnchor"
        :open-profile="openQuickProfile"
        :refresh="refreshTree" />
    </div>

    <el-dialog v-model="tipVisible" :title="tip.name" width="420px">
      <div class="tip-card">
        <div class="row"><span class="label">世代</span><span>第 {{ tip.generation }} 世</span></div>
        <div class="row" v-if="tip.rank"><span class="label">排行</span><span>{{ tip.rank }}</span></div>
        <div class="row"><span class="label">性别</span><span>{{ genderText(tip.gender) }}</span></div>
        <div class="row" v-if="tip.clan_type"><span class="label">宗法类型</span><span>{{ tip.clan_type }}</span></div>
        <div class="row" v-if="tip.mark"><span class="label">标注</span><span>{{ MARK_TEXT[tip.mark] }}</span></div>
        <div class="row" v-if="tip.spouseCount"><span class="label">配偶</span><span>{{ tip.spouseCount }} 位</span></div>
      </div>
      <template #footer>
        <el-button @click="tipVisible = false">关闭</el-button>
        <el-button type="primary" @click="goMember(tip.id)">查看详情</el-button>
      </template>
    </el-dialog>

    <!-- 打印 / 导出：A3/A4 分页（瓦片）· 卷轴 · 索引页 -->
    <PrintExportDialog
      v-model="printDlgVisible"
      :svg-el="svg"
      :content-w="contentW"
      :content-h="contentH"
      :rows="printRows"
      :bounds="null"
      title="世代分层图"
      :volume="printVolume"
      :theme="{ bg: '#ffffff', ink: '#3a2a18' }"
    />
  </div>
</template>

<script setup>
import { ref, reactive, computed, onMounted, onBeforeUnmount, nextTick, watch } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import api from '../api'
import MemberSearchLocate from '../components/MemberSearchLocate.vue'
import LineageFilterBar from '../components/LineageFilterBar.vue'
import { groupChildrenByMother, motherGroupIndex, splitMotherGroups, planExtraLayers, extraMotherLinePlan, staggerSplitChildBars, isFosterLineGroup, linePortX, crossedTextBottom, baseBarMinYForExtras } from '../utils/spouseGroups'
import { spouseMaritalMark } from '../utils/spouseStatus'
import { daughterSpouseLabel } from '../utils/sonInLaw'
import { lineageParentId } from '../utils/lineage'
import { rankNum, birthKey, compareSiblings } from '../utils/rank'
import { adoptInMark, hasZu, zuMark, adoptMarksOf, adoptHangSlots, adoptHangTarget } from '../utils/adoptInfo'
import { isRuzhui, isChuzhui, decorateRuzhuiHang } from '../utils/ruzhui'
import { genderText } from '../utils/gender'
import { exportHighResPng, exportVectorSvg, exportPrintPDF, exportInfiniteCanvasPdf, infiniteCanvasPdfMessage } from '../utils/treeExport'
import PrintExportDialog from '../components/PrintExportDialog.vue'
import { viewRectFromPanZoom, filterVisible, filterVisibleEdges } from '../utils/treeViewport'
import { pathBounds } from '../utils/svgBounds'
import FontPicker from '../components/FontPicker.vue'
import { treeFontActive, treeFontStyle } from '../utils/treeFonts'
import { ArrowDown } from '@element-plus/icons-vue'
import QuickAddAround from '../components/QuickAddAround.vue'
import { useQuickAddSetting } from '../utils/quickAdd'
import { canEdit } from '../utils/auth'
import {
  branchCtx, loadBranches, setCurrent, setIncludeChildren, buildFlatOptions
} from '../utils/branchContext'

const router = useRouter()

// ===== 版面常量（px，与既有世系视图同风格） =====
const R = 16              // 节点圆圈半径（放大以容纳圈内「排行 + 上缘标注」，不改变列距规则）
const NAME_LH = 17        // 竖排姓名行高
const COL_GAP = 26        // 相邻家庭（本人+配偶）之间的最小列间距
const SP_GAP = 10         // 本人与配偶圈、配偶圈之间的间距（加大以免父侧竖线擦到配偶姓名）
const GEN_TAG_X = 12      // 世代标签 x（内容坐标，随图一起平移缩放）
const GEN_TAG_W = 30      // 世代标签宽
const HALF_CHAR = 8       // 竖排姓名单字墨迹半宽（15px 字 ≈ 7.7px，取 8 留余量）
const ROW_TOP = 22        // 行顶部留白（放圈内上缘标注）
const ROW_BOTTOM = 20     // 姓名下方留白
const ABOVE_GAP = 16      // 「横杠 → 子圈顶」间距（属主指定 16px）
const NAME_DROP = 6       // 「该行姓名块下沿 → 横杠」的固定长度（一丁点）
const WAIGI_GAP = 80      // 外纪/内纪分界间距（外纪在上、内纪在下，单独留垂直空间）

const CN_DIGIT = '〇一二三四五六七八九'
const MARK_TEXT = {
  失: '失（迁居失联）', 夭: '夭（幼年早逝，殁时未满 14 岁）', 入: '入（嗣子）', 养: '养（养子）', 出: '出（出继，有嗣父）',
  收: '收（收养，外姓进来）', 外: '外（出继外姓）',
  '入兼': '入兼（入继·兼祧，一子继两房）', '收兼': '收兼（收养·兼祧，一子继两房）',
  赘: '赘（入赘/招赘/嫖赘）', '出赘': '出赘（本姓男子出赘外族，妻儿子女不再入本姓谱）', 祧: '祧（兼祧）', 迁: '迁（迁居外地）', 止: '止（无嗣无子女）',
  '嗣孙': '嗣孙（孙辈出继祖辈承嗣）'
}

const members = ref([])
const hasAncestors = computed(() => (members.value || []).some(m => m.direct_ancestor)) // 房支筛选带直系祖先链时界面注明

// 世系筛选四块 + 入赘/过继显示开关（后台设置，默认开）
const ruzhuiHangOn = ref(true)
const adoptionDualHangOn = ref(true)
const lineageVisibleIds = ref(null) // null=不过滤
const lineageHighlightIds = ref(new Set())
const lineageWufuIds = ref(new Set())
const lineageJiuzuIds = ref(new Set())
function onLineageFilter(st) {
  lineageVisibleIds.value = st.visibleIds
  lineageHighlightIds.value = st.highlightIds || new Set()
  lineageWufuIds.value = st.wufuIds || new Set()
  lineageJiuzuIds.value = st.jiuzuIds || new Set()
}
function applyLineageFilter(list) {
  const ids = lineageVisibleIds.value
  return ids ? (list || []).filter(m => ids.has(Number(m.id))) : (list || [])
}
const inferMother = ref(false)   // 無母歸正配（全域設定 mother_default，預設關）
const loading = ref(false)
const exporting = ref(false)

// ===== 分页打印（A3/A4 · 卷轴）=====
// 世代分层图每一行就是一个世代，直接把 rows 的 rowTop/rowH 交给通用分页模块。
const printDlgVisible = ref(false)
const exportAll = ref(false) // 导出/分页打印期间临时全量渲染（关闭视口裁剪）
const printFullMode = ref(false) // 分页打印对话框打开期间保持全量（克隆 SVG/收集包围盒需全部节点）
watch(printDlgVisible, (open) => {
  if (!open && printFullMode.value) { printFullMode.value = false; exportAll.value = false }
})
const printRows = computed(() => (rows.value || []).map(r => ({
  y0: r.rowTop,
  y1: r.rowTop + r.rowH,
  label: (r.tagChars || []).join('')
})))
const printVolume = computed(() => {
  const id = branchCtx.current
  if (!id) return '宗谱（全部）'
  const b = branchCtx.branches.find(x => x.id === id)
  return (b ? b.name : `房支 #${id}`) + (branchCtx.includeChildren ? '（含下级）' : '')
})
const migrations = ref([])      // 迁徙记录（用于「迁」标记：member_ids 含该成员即标）
const wrap = ref(null)
const svg = ref(null)
const zoom = ref(1)
const pan = reactive({ x: 24, y: 24 })
const svgW = ref(1200)
const svgH = ref(800)
const layoutError = ref('')
const contentW = ref(1000)
const contentH = ref(800)
const waijiBoundaryY = ref(0)   // 外纪/内纪分界线 y（只有两纪并存时 >0）
const tipVisible = ref(false)
const onlyRootIdx = ref(0)   // 0=第一大支（临时：单支调试用）
const tip = reactive({})
const marks = ref({ 失: 0, 入: 0, 出: 0, 赘: 0, 止: 0, bothChuRu: 0 })

const flatOptions = computed(() => buildFlatOptions())

// ===== 排行/出生解析统一走 utils/rank.js（与后端 rankNumber 同口径） =====
// 排行的展示：'行一' → '一'；'长子' → '长'；过长的取末字
function rankLabel(r) {
  const s = String(r == null ? '' : r).trim()
  if (!s) return ''
  let t = s.replace(/^(行|第|排行|排)/, '')
  if (!t) t = s
  return t.length > 3 ? t.slice(0, 3) : t
}

// 兄弟排序：先按母亲分组（同父不同母的子女必须连续，连线才能分开且不交叉），
// 组内：统一口径 compareSiblings（排行 → 出生 → id）。规则见 utils/spouseGroups.js。
function sortSiblings(arr, father) {
  arr.sort((a, b) => {
    if (father) {
      const ga = motherGroupIndex(a, father, { spouses: father.spouses || [], infer: inferMother.value })
      const gb = motherGroupIndex(b, father, { spouses: father.spouses || [], infer: inferMother.value })
      if (ga !== gb) return ga - gb
    }
    return compareSiblings(a, b)
  })
}

function cnNum(n) {
  const v = Math.abs(Math.trunc(Number(n) || 0))
  if (v <= 10) return ['〇', '一', '二', '三', '四', '五', '六', '七', '八', '九', '十'][v]
  if (v < 20) return '十' + CN_DIGIT[v - 10]
  if (v < 100) return CN_DIGIT[Math.floor(v / 10)] + '十' + (v % 10 ? CN_DIGIT[v % 10] : '')
  return String(v)
}

function nameOf(m) {
  return m.name || ((m.surname || '') + (m.given_name || '')) || '（无名）'
}
function spouseNameOf(s) {
  // 有 given_name 用全名；只有姓氏显示「X氏」
  const full = s.name || ((s.surname || '') + (s.given_name || ''))
  if (s.given_name) return full
  if (s.surname) return s.surname + '氏'
  return full || '（配）'
}
function isFemaleGender(g) { return Number(g) === 2 }  // 1=男 2=女，其它按未填（不再把 0/未知当女）

// 世代标签（竖排「一世」）高度：随行高自适应，不越出行范围
function tagH(r) {
  // 标签高度随字数（「外纪1世」4 字比「〇世」2 字高）；上限仍受行高约束，避免压到下一行
  const n = (r.tagChars || []).length || 2
  const want = 24 + n * 20 + 8
  return Math.max(62, Math.min(Math.max((r.rowH || 160) - 24, 62), Math.max(100, want)))
}

// 把 [x1,x2] 上被若干区间遮住的部分切开，返回未被遮挡的多段（用于横杠绕开姓名块）
function segmentsX(x1, x2, blocks) {
  const bs = (blocks || []).filter(b => b.x2 > x1 && b.x1 < x2).sort((a, b) => a.x1 - b.x1)
  const out = []
  let cur = x1
  bs.forEach(b => {
    if (b.x1 > cur) out.push([cur, Math.min(b.x1, x2)])
    cur = Math.max(cur, b.x2)
  })
  if (cur < x2) out.push([cur, x2])
  return out
}

// ===== 新增标记的数据解析（迁 / 夭）=====
// 「迁」：迁居一般整支一起搬 → **只标该支最顶端的成员**（属主最终口径）。
// 口径：对每条迁徙记录的 member_ids 名单，取名单内「没有任何祖先也在名单内」者（＝该支顶端）；
//   · 名单内**有**祖先 → 只标最上面那个（子孙不标）；
//   · 名单内**没有**列祖先（只列了子孙）→ 名单里**各分支的顶点都标**（即上述判定自然落到的结果）；
//   · 同代多个兄弟一起迁 → 都标（各自是所在小支的顶端）；名单只有一个成员 → 就标他。
function parseMigratedIds(list, byId) {
  const out = new Set()
  ;(list || []).forEach((mg) => {
    const ids = String(mg && mg.member_ids || '').split(/[,\s，、]+/)
      .map((x) => parseInt(x, 10)).filter((n) => Number.isFinite(n) && n > 0)
    const inList = new Set(ids)
    ids.forEach((id) => {
      let cur = byId && byId.get(id)
      let hasAncestorInList = false
      let guard = 0
      while (cur && guard++ < 200) {
        const pid = lineageParentId(cur) // 无生父时按生母回溯
        if (!pid) break
        if (inList.has(pid)) { hasAncestorInList = true; break }
        cur = byId.get(pid)
      }
      if (!hasAncestorInList) out.add(id)
    })
  })
  return out
}

// 「夭」：殁时未满 16 岁。按 birth_/death_ 的 gregorian → era → lunar 依次尝试解析年份；
// 解析不出年份就不标（宁缺勿错）。
const YAO_AGE = 14           // 早逝阈值（殁时未满 14 周岁；属主口径）
const CN_DIGITS = { 〇: 0, 零: 0, 一: 1, 二: 2, 三: 3, 四: 4, 五: 5, 六: 6, 七: 7, 八: 8, 九: 9 }
function cnToNum(str) {
  const t = String(str || '').replace(/[元正]/g, '一')
  if (!t) return null
  if (/^\d+$/.test(t)) return parseInt(t, 10)
  let total = 0, section = 0, num = 0, seen = false
  for (const ch of t) {
    if (ch in CN_DIGITS) { num = CN_DIGITS[ch]; seen = true }
    else if (ch === '十') { section += (num || 1) * 10; num = 0; seen = true }
    else if (ch === '百') { section += (num || 1) * 100; num = 0; seen = true }
    else if (ch === '千') { section += (num || 1) * 1000; num = 0; seen = true }
    else if (ch === '万') { total += (section + num) * 10000; section = 0; num = 0; seen = true }
  }
  return seen ? total + section + num : null
}
// 年號 → 公元元年（覆盖明清；表外的年號不解析）
const ERA_BASE = {
  洪武: 1368, 建文: 1399, 永樂: 1403, 永乐: 1403, 洪熙: 1425, 宣德: 1426, 正統: 1436, 正统: 1436,
  景泰: 1450, 天順: 1457, 天顺: 1457, 成化: 1465, 弘治: 1488, 正德: 1506, 嘉靖: 1522, 隆慶: 1567, 隆庆: 1567,
  萬曆: 1573, 万历: 1573, 泰昌: 1620, 天啟: 1621, 天启: 1621, 崇禎: 1628, 崇祯: 1628,
  順治: 1644, 顺治: 1644, 康熙: 1662, 雍正: 1723, 乾隆: 1736, 嘉慶: 1796, 嘉庆: 1796,
  道光: 1821, 咸豐: 1851, 咸丰: 1851, 同治: 1862, 光緒: 1875, 光绪: 1875, 宣統: 1909, 宣统: 1909
}
function yearFromText(s) {
  const t = String(s || '').trim()
  if (!t) return null
  // 公历：1700 / 1700-12-11 / 1700年…
  const m1 = t.match(/(\d{3,4})/)
  if (m1 && /^\d/.test(t)) return parseInt(m1[1], 10)
  // 年號 + 漢數字：康熙三十九 / 乾隆五十四
  const m2 = t.match(/^([\u4e00-\u9fa5]{2})(.*)$/)
  if (m2 && ERA_BASE[m2[1]]) {
    const n = cnToNum(m2[2])
    if (n) return ERA_BASE[m2[1]] + n - 1
  }
  // 純漢數字年份（如干支/民國前的農曆年記法）：一七三二年…
  const digits = [...t].filter((c) => c in CN_DIGITS).map((c) => CN_DIGITS[c])
  if (digits.length >= 3 && /^[〇零一二三四五六七八九]+/.test(t)) return parseInt(digits.join(''), 10)
  return null
}
function yearsOf(m, which) {
  return [which + '_gregorian', which + '_era', which + '_lunar']
    .map((k) => yearFromText(m[k])).find((y) => y && y > 800 && y < 2200) || null
}
// 精确到日：yyyy / yyyy-mm / yyyy-mm-dd（公历字段有就用精确算，缺失时退化为年份差近似）
function ymdFromText(s) {
  const t = String(s || '').trim()
  const m = t.match(/^(\d{3,4})(?:[-/.年](\d{1,2}))?(?:[-/.月](\d{1,2}))?/)
  if (!m) return null
  return { y: parseInt(m[1], 10), m: m[2] ? parseInt(m[2], 10) : null, d: m[3] ? parseInt(m[3], 10) : null }
}
function isEarlyDeath(m) {
  const bd = ymdFromText(m.birth_gregorian)
  const dd = ymdFromText(m.death_gregorian)
  // 精确分支：生、卒**都有完整公历 年-月-日** → 未满 14 周岁才算夭
  const exact = bd && dd && bd.m != null && bd.d != null && dd.m != null && dd.d != null
  if (exact) {
    let age = dd.y - bd.y
    if (dd.m < bd.m || (dd.m === bd.m && dd.d < bd.d)) age -= 1
    return age >= 0 && age < YAO_AGE
  }
  // 近似分支：缺月或缺日，或只有年號/農曆 → **边界一律算夭**（差满 14 年也算）
  const by = (bd && bd.y) || yearsOf(m, 'birth')
  const dy = (dd && dd.y) || yearsOf(m, 'death')
  if (!by || !dy) return false
  const age = dy - by
  return age >= 0 && age <= YAO_AGE
}

// ===== 布局：一行一辈（最上为第一世）；层内先按长幼排序，再由下往上把父居中于子嗣组 =====
const hasAdoptMark = computed(() => (members.value || []).some(m => Array.isArray(m.adoptions) && m.adoptions.length > 0))

const layout = computed(() => {
  try {
    waijiBoundaryY.value = 0
    const bandXs = []   // 各始祖分带的起始 x（供模板重复画世代标签）
  // 入赘挂岳父（显示层）：给推断到岳父的入赘者副本写 _ruzhui_father_id 与显示世代
  const raw = applyLineageFilter(ruzhuiHangOn.value ? decorateRuzhuiHang(members.value || [], members.value || [], { mergeWife: true }) : (members.value || []))
  // 全部成员都渲染（多始祖由后面的分带逻辑处理）
  const base = raw

  const empty = { nodes: [], connections: [], rows: [], w: 1000, h: 400 }
  if (!base.length) return empty

  // 出继/入继/收养/兼祧：每个成员在列表里有 1~N 份同人节点
  //   本人那份挂在承嗣父（主嗣父）/ 生父下；生父下再挂一个「出继」副本（id 取负避免与本人冲突）；
  //   兼祧其余每位本谱承嗣父下各挂一份副本（id 取负且彼此唯一）。
  //   子嗣按 lineage_side 挂到父亲对应的那一份（生父线 → 生父支那份；嗣父线 → 本人那份 = 主嗣父位），
  //   每个子嗣只挂一份（见 utils/adoptInfo 的 adoptHangSlots / adoptHangTarget）。
  const ids = new Set(base.map(m => m.id))
  const list = []
  const posOf = new Map()   // 成员 id → { self: 节点id, bio: 独立生父支节点id 或 null }
  base.forEach(m => {
    const bioId = lineageParentId(m) // 无生父时取生母（女性成员生女儿）
    const hang = adoptHangSlots(m, id => ids.has(id))
    const plan = hang.plan
    // 配对颜色：同一条过继关系两侧（生父副本的「出」与承嗣父侧的「入/收」）同色
    const marks = adoptMarksOf(m)
    const pos = { self: m.id, bio: null, rooms: new Map() }
    posOf.set(m.id, pos)
    hang.slots.forEach(s => {
      if (!adoptionDualHangOn.value && s.slot !== 'self') return // 过继双挂关：只挂主承嗣父一份
      if (s.slot === 'self') {
        if (plan.primary) {
          list.push({ ...m, father_id: s.fatherId, _rel: s.rel, _inMark: adoptInMark(m, bioId > 0, { short: true }), _inColor: plan.primary.color, _adoptDots: marks.dots, _realId: m.id })
        } else if (plan.home) {
          // 嗣父=生父本人（兼承本房）：仍在生父下，本人节点标「入/收 兼」
          list.push({ ...m, _rel: s.rel, _inMark: adoptInMark(m, bioId > 0, { short: true }), _inColor: plan.home.color, _adoptDots: marks.dots })
        } else if (hasZu(m)) {
          list.push({ ...m, _rel: s.rel, _inMark: zuMark(m), _inColor: marks.color, _adoptDots: marks.dots, _adoptZu: true })
        } else {
          list.push({ ...m, _rel: s.rel })
        }
        if (s.roomId > 0) pos.rooms.set(s.roomId, m.id)
      } else if (s.slot === 'bio') {
        const cp = { ...m, id: -m.id, father_id: s.fatherId, _rel: s.rel, adopt_father_id: 0,
          _outMark: '出', _outColor: plan.primary.color, _adoptOut: true, _adoptDots: marks.dots, _uid: m.id + '-out', _realId: m.id }
        pos.bio = cp.id
        list.push(cp)
      } else {
        const cid = -(m.id * 100000 + 1000 + (s.idx || 0))
        list.push({ ...m, id: cid, father_id: s.fatherId, _rel: s.rel, adopt_father_id: s.fatherId,
          _inMark: adoptInMark(m, bioId > 0, { short: true }), _inColor: s.point.color, _adoptDots: marks.dots,
          _adoptCopy: true, _adoptTarget: s.fatherId, _uid: m.id + '-adopt-' + s.fatherId, _realId: m.id })
        if (s.roomId > 0) pos.rooms.set(s.roomId, cid)
      }
    })
  })
  // 已按房落位（新数据）→ 房内按正常主线画
  list.forEach(x => { x._roomResolved = Number(x.lineage_adoption_id) > 0 })

  const byId = new Map()
  list.forEach(m => byId.set(m.id, m))

  // 姓名竖排拆字（最多 7 字，超出截断）
  let maxNameLen = 1
  list.forEach(m => { maxNameLen = Math.max(maxNameLen, Math.min(7, Array.from(nameOf(m)).length)) })
  // 姓名块预留高度：按「该行实际最长姓名」算（行与行可不同高）；
  // 全树最长姓名仅用于探针/兼容统计。
  const globalMaxNameLen = Math.max(1, maxNameLen)
  function nameLenOf(layer) {
    return Math.max(1, ...layer.map(m => Array.from(nameOf(m)).length))
  }
  // 行高：按「全树最长姓名」预留统一的姓名块高度 —— 保证同层姓名块下沿一致，
  // 且该下沿 + K 仍在下一行圆圈顶之上（两段长度恒定）。
  // 行高：既要放下本行统一姓名块 + 横杠 + 上方段，也要保证「父姓名块下沿 + K」不会压到
  // 下一行的姓名（跨世代时同理），故取 reserveLen 与 (reserveLen - 3 字) 两档的较大值。
  function rowHOf(layer) {
    const rl = nameLenOf(layer)
    // 行高 = ROW_TOP + 2R + (姓名块上沿到首字基线的 16px − 与上方留白重复计入的 16px)
    //        + 该行最长姓名高度 + 下方段(NAME_DROP) + 上方段(ABOVE_GAP) + 少量余量
    // 行高 = ROW_TOP + 2R + 该行最长姓名块高 + NAME_DROP + ABOVE_GAP
    // 这样横杠恒在「姓名块下沿 + NAME_DROP」且距子圈顶 ABOVE_GAP，两段长度都不为负
    return ROW_TOP + 2 * R + rl * NAME_LH + NAME_DROP + ABOVE_GAP
  }

  // ① 父子的可见范围：父不在范围内（跨房支断链）→ 该成员作为根
  //    「父」= 父亲对应的那一份（兼祧按 lineage_side 分：生父线 → 父亲生父支那份、嗣父线 → 父亲本人那份）
  const kids = new Map()
  const parentIn = new Map()   // 节点 id → 挂到的父节点 id（0 = 根）
  list.forEach(m => {
    const pid = lineageParentId(m)
    const target = adoptHangTarget(pid, m._rel, posOf, byId, m.lineage_adoption_id)
    const has = target != null && byId.has(target) && target !== m.id
    parentIn.set(m.id, has ? target : 0)
    if (has) {
      if (!kids.has(target)) kids.set(target, [])
      kids.get(target).push(m)
    }
  })
  kids.forEach((arr, pid) => sortSiblings(arr, byId.get(pid)))
  // 页面/测试用：每个节点的挂树上辈（0=根）；兼祧副本按挂载位各自记录
  list.forEach(m => { m._parentMid = parentIn.get(m.id) || 0 })

  // ② 有无子女（用于「止」判定：no_heir 且无子女）
  const hasChild = new Set()
  list.forEach(m => { const p = parentIn.get(m.id); if (p) hasChild.add(p) })

  // ③ 标注判定（每个节点只出一个）：优先级 失 > 夭 > 入 > 养 > 出 > 赘 > 祧 > 迁 > 止
  //    失 = lost_contact（迁居外地失联 / 存殁未详，1）
  //    夭 = 殁时未满 16 岁（由 birth_/death_ 的 gregorian/era/lunar 尽可能解析；解析不出不标）
  //    入 = 宗法类型 嗣子；养 = 宗法类型 养子；出 = 有嗣父(foster_father_id)；赘 = 宗法类型 入赘
  //    祧 = 宗法类型 兼祧；迁 = 出现在 migrations.member_ids 里
  //    止 = no_heir 且无子女；出嫁不做标记、传记标记不做
  const migratedIds = parseMigratedIds(migrations.value, byId)
  const markOf = new Map()
  const markColorOf = new Map()
  const markDotsOf = new Map()
  const stat = { 失: 0, 夭: 0, 入: 0, 养: 0, 出: 0, 外: 0, '出赘': 0, 收: 0, '入兼': 0, '收兼': 0, 赘: 0, 祧: 0, 迁: 0, 止: 0, '嗣孙': 0, bothChuRu: 0, 夭未解析: 0 }
  list.forEach(m => {
    const ct = String(m.clan_type || '')
    const isLost = Number(m.lost_contact) === 1
    const isYao = isEarlyDeath(m)
    const isIn = ct === '嗣子'          // 入（嗣子）
    const isYang = ct === '养子'        // 养（养子）
    const isWai = ct === '出继外姓'
    const isChu = (m.foster_father_id || 0) > 0
    const isZhui = isRuzhui(m)
    const isChuzhuiM = isChuzhui(m)
    const isTiao = ct === '兼祧'
    const isQian = migratedIds.has(Number(m.id))   // 仅该支最顶端
    let mk = ''
    let mkColor = ''
    let mkDots = []
    if (m._outMark) {
      mk = m._outMark
      if (m._adoptOut) { mkColor = m._outColor || ''; mkDots = m._adoptDots || [] }
    } else if (m._inMark) {
      mk = m._inMark
      mkColor = m._inColor || ''
      mkDots = m._adoptDots || []
    } else if (hasZu(m)) {
      mk = zuMark(m)   // 嗣祖：孙辈出继祖辈（仍跟生父，不改树挂载）
      const am = adoptMarksOf(m)
      mkColor = am.color
      mkDots = am.dots
    }
    else if (isLost) mk = '失'
    else if (isYao) mk = '夭'
    else if (isIn) mk = '入'
    else if (isYang) mk = '养'
    else if (isWai) mk = '外'
    else if (isChu) mk = '出'
    else if (isChuzhuiM) mk = '出赘'
    else if (isZhui) mk = '赘'
    else if (isTiao) mk = '祧'
    else if (isQian) mk = '迁'
    else if (m.no_heir && !hasChild.has(m.id)) mk = '止'
    if ((isIn || isYang) && isChu) stat.bothChuRu++
    if (mk) { markOf.set(m.id, mk); markColorOf.set(m.id, mkColor); markDotsOf.set(m.id, mkDots); stat[mk]++ }
  })
  // 注：stat 在下面节点建完后回填 marks.value（此处 List 尚未生成节点，无需等待）

  // ④ 按世代分层（生成的世代号可能不连续，按序号逐行排）
  //    外纪/内纪并存时分开成两段：外纪在上、内纪在下，各自按世代号排。
  //    以前只按 generation 分行，外纪与内纪世代号相同（很常见：外纪从 0/1 重编号、内纪也从 0/1 起）
  //    就会落在同一行、同一 x 上完全重叠。只有一种纪别时保持原样，老数据外观不变。
  const hasWaijiRow = list.some(m => m.record_type === '外纪')
  const hasNeijiRow = list.some(m => m.record_type !== '外纪')
  const splitWaiji = hasWaijiRow && hasNeijiRow
  const rowKindOf = (m) => (splitWaiji ? (m.record_type === '外纪' ? '外纪' : '内纪') : '')
  const rowKeyOf = (m) => {
    const g = Number(m.generation) || 0
    return splitWaiji ? rowKindOf(m) + '|' + g : String(g)
  }
  const rowDefs = []
  if (splitWaiji) {
    for (const kind of ['外纪', '内纪']) {
      const gs = [...new Set(list.filter(m => rowKindOf(m) === kind).map(m => Number(m.generation) || 0))].sort((a, b) => a - b)
      gs.forEach(gen => rowDefs.push({ key: kind + '|' + gen, kind, gen }))
    }
  } else {
    const gs = [...new Set(list.map(m => Number(m.generation) || 0))].sort((a, b) => a - b)
    gs.forEach(gen => rowDefs.push({ key: String(gen), kind: '', gen }))
  }
  const rowIndex = new Map(rowDefs.map((r, i) => [r.key, i]))
  const layers = rowDefs.map(() => [])
  list.forEach(m => layers[rowIndex.get(rowKeyOf(m))].push(m))
  const waijiMinGen = hasWaijiRow
    ? Math.min(...list.filter(m => m.record_type === '外纪').map(m => Number(m.generation) || 0))
    : 0

  const tagWidth = GEN_TAG_X + GEN_TAG_W + 24   // 左侧世代标签占用宽度

  // ⑤ 逐层分配 x：先按兄弟次序排序，再由下往上把「父」摆到其子嗣组的正上方居中；
  //    无子嗣者按当前游标顺序摆放；无父（跨房支断链的根）排在该层最前。
  //    这样既保证同一父的子女聚在一起，又让长支居中、树形不向右漂移。
  const nodes = []
  const rows = []
  const placed = new Map()    // id → 节点
  const layerNodes = []       // 每层的节点数组（按最终 x 升序）
  let y = 0

  // 每层先排好序：**先按父亲分组**（同一父的子女必须连续、且按父亲的先后顺序排），
  // 组内再按排行 → id。以前整层直接按排行排，会把不同父亲的子女交错，
  // 导致连线互相穿插重叠。
  const sortedLayers = []
  // 全局先后序号：父可能不在「上一层」（跨代断链/数据不对齐），
  // 只用上一层的下标会让这类子女拿到 9999 → 被排到整族最后。
  const orderSeq = new Map()
  let seqCounter = 0
  layers.forEach((layer, gi) => {
    const prevIndex = new Map()
    orderSeq.forEach((v, k) => prevIndex.set(k, v))
    const withKey = layer.map(m => {
      const hasParent = !!parentIn.get(m.id)
      const pid = parentIn.get(m.id) || 0
      const father = hasParent ? byId.get(pid) : null
      return {
        m,
        pid,
        pIdx: hasParent ? (prevIndex.has(pid) ? prevIndex.get(pid) : 9999) : -1,
        // 母亲组：不同母亲的子女必须连续（组内才按排行/出生/id）
        mg: father ? motherGroupIndex(m, father, { spouses: father.spouses || [], infer: inferMother.value }) : 0,
        rank: rankNum(m.rank),
        birth: birthKey(m),   // 没有排行时按出生日期（与 sortSiblings 一致），最后才用 id
        // 出继副本（我为了双挂造的 -id 节点）必须排在亲兄弟最后，否则它 id 为负会插到最前面
        isCopy: (m._outMark || m._adoptCopy) ? 1 : 0
      }
    })
    withKey.sort((a, b) => {
      if (!a.pid && b.pid) return -1          // 无父（断链根）排该层最前
      if (!b.pid && a.pid) return 1
      if (a.pIdx !== b.pIdx) return a.pIdx - b.pIdx   // 父在上层的先后 → 子女分组连续
      if (a.pid !== b.pid) return a.pid - b.pid
      if (a.mg !== b.mg) return a.mg - b.mg           // 同父之下：先按母亲组（组必须连续）
      if (a.isCopy !== b.isCopy) return a.isCopy - b.isCopy   // 副本排在亲兄弟之后
      const ra = a.rank, rb = b.rank
      if (ra != null && rb != null && ra !== rb) return ra - rb
      if (ra != null && rb == null) return -1
      if (ra == null && rb != null) return 1
      // 没有排行：先比出生日期，再退到 id（录入顺序）
      const ba = a.birth, bb = b.birth
      if (ba != null && bb != null && ba !== bb) return ba - bb
      if (ba != null && bb == null) return -1
      if (ba == null && bb != null) return 1
      return a.m.id - b.m.id
    })
    const ordered = withKey.map(x => x.m)
    ordered.forEach(m => orderSeq.set(m.id, seqCounter++))
    sortedLayers.push(ordered)
  })

  // 逐层建节点（先只算自身宽度与行位置，x 待定）
  const rowHs = sortedLayers.map(layer => rowHOf(layer))    // 每行按各自最长姓名
  const rowNameLens = sortedLayers.map(layer => nameLenOf(layer))
  sortedLayers.forEach((sorted, gi) => {
    const rowH = rowHs[gi]
    const rowNameLen = rowNameLens[gi]
    // 外纪段落结束、内纪段落开始：插入固定间隔，外纪/内纪绝不共用同一行
    if (splitWaiji && gi > 0 && rowDefs[gi - 1].kind === '外纪' && rowDefs[gi].kind === '内纪') {
      waijiBoundaryY.value = y + WAIGI_GAP / 2
      y += WAIGI_GAP
    }
    const rowTop = y
    y += rowH
    const rowNodes = sorted.map((m, idx) => {
      const femaleOwner = Number(m.gender) === 2
      const sps = (m.spouses || []).map((s, i) => {
        // 女儿配偶：显示 入赘/女婿（未标=女婿），不显示正配/继配/侧室；男性配偶仍只写「配」
        const label = femaleOwner ? daughterSpouseLabel(s) : ''
        return {
          key: m.id + '_' + (s.id != null ? s.id : i),
          id: s.id,
          type: s.type,
          sid: s.id,                                // 配偶自身 id（点圈跳 /spouse/:id）
          rel: (i + 1) * (2 * R + SP_GAP),          // 相对本人圈心的偏移（layoutSubtree 里会按姓名宽度重算）
          relX: (i + 1) * (2 * R + SP_GAP),
          chars: Array.from(spouseNameOf(s)).slice(0, 7),
          mark: spouseMaritalMark(s),
          sonInLaw: label,
          sonLawChars: Array.from(label),
          center: femaleOwner ? (['入赘', '招赘', '嫖赘'].includes(label) ? '赘' : (label === '由聘子' ? '聘' : '婿')) : '配' // 圈内中央字（实心圆反白）
        }
      })
      const width = 2 * R + sps.length * (2 * R + SP_GAP)
      // 姓名块半宽：本人名与配偶名里最宽的那一列（竖排单字墨迹宽约 17.6px → 半宽 8.8）
      const halfW = Math.max(R, HALF_CHAR, ...sps.map(sp => Math.max(1, sp.chars.length) * HALF_CHAR))
      return {
        id: m.id,
        m,
        halfW,
        gen: Number(m.generation) || 0,
        col: idx,
        centerX: 0,
        rowTop,
        width,
        chars: Array.from(nameOf(m)).slice(0, 7),
        rowNameLen,                             // 该行统一姓名块长度（按行内最长姓名）
        female: isFemaleGender(m.gender),
        rank: rankLabel(m.rank),
        // 圈内中央字：族内女性＝「女」；族内男性＝留空（排行不再入圈）；配偶＝「配」（见 sps）
        center: isFemaleGender(m.gender) ? '女' : '',
        mark: markOf.get(m.id) || '',
        markColor: markColorOf.get(m.id) || '',
        markDots: markDotsOf.get(m.id) || [],
        mid: m._realId || m.id,
        copy: (m._adoptOut || m._adoptCopy) ? 1 : 0,
        parentMid: m._parentMid || 0,
        spouses: sps,
        y: rowTop + ROW_TOP + R
      }
    })
    rowNodes.forEach(nd => { placed.set(nd.id, nd); nodes.push(nd) })
    layerNodes.push(rowNodes)
    const rowDef = rowDefs[gi]
    const tagLabel = splitWaiji && rowDef.kind === '外纪'
      ? `外纪${rowDef.gen - waijiMinGen + 1}世`
      : cnNum(rowDef.gen) + '世'
    rows.push({
      key: rowDef.key,
      kind: rowDef.kind,
      gen: rowDef.gen,
      y: rowTop + ROW_TOP + R,
      rowTop,
      rowH,
      tagChars: Array.from(tagLabel)
    })
  })

  // ⑤′ x 分配：镜像「苏式垂丝图」的靠右主干排法 → 靠左主干
  //    · 长子（排行第一）作为主干：父圈心正对其**长子**（与垂丝图把长子竖线正对父节点同构）；
  //    · 次子/三子… 依次往**右**排开（垂丝图是往左），组间统一间距；
  //    · 自底向上算子树左右延伸，再自顶向下累加绝对位置 → 整树靠左、组内紧凑、组间不重叠。
  const AX_GAP = 7          // 相邻两列姓名块之间的最小可见间隙
  const relOf = new Map()   // id → { rel, leftExt, rightExt }
  // 节点姓名块整体：左半宽（最左列）与右半宽（最右列，含配偶）
  const leftH = n => n.halfW
  const rightH = n => {
    let h = n.halfW
    ;(n.spouses || []).forEach(sp => { h = Math.max(h, (sp.relX != null ? sp.relX : sp.rel) + Math.max(sp.chars.length, 1) * HALF_CHAR) })
    return h
  }
  // 取相邻列的姓名块半宽（用于补足「姓名块不重叠」所需的最小列距）
  function neighborHalf(list, i) {
    const hs = []
    if (i > 0) hs.push(list[i - 1].halfW)
    if (i + 1 < list.length) hs.push(list[i + 1].halfW)
    return hs.length ? Math.max(...hs) : 0
  }
  // ===== 布局（唯一决定 x 的地方）：子树占位 + 同层整树右推 =====
  {
    const GAP_SIB = 20      // 兄弟子树之间的横向间隙（用户要求 20）
    const GAP_ROOT = 120    // 始祖之间的分界
    const GAP_ROW = 28      // 同层相邻家庭之间的最小间隙
    const wOf = nd => {
      let w = nd.width || 2 * R
      ;(nd.spouses || []).forEach(s => { const need = (s.rel || 0) + 2 * R; if (need > w) w = need })
      return w
    }
    const kidNodesOf = nd => (kids.get(nd.id) || []).map(k => placed.get(k.id)).filter(Boolean)
    const shiftSub = (nd, dx) => {
      const stack = [nd]
      const seen = new Set()
      while (stack.length) {
        const cur = stack.pop()
        if (seen.has(cur.id)) continue
        seen.add(cur.id)
        cur.centerX += dx
        kidNodesOf(cur).forEach(k => stack.push(k))
      }
    }

    const doneSet = new Set()
    let cursorX = 0
    const tidy = (nd, x0) => {
      if (doneSet.has(nd.id)) return 0
      doneSet.add(nd.id)
      const ks = kidNodesOf(nd)
      // 没有子嗣的人也必须按「自己 + 配偶圈」的真实宽度占位：
      // 一旦缩进去，下一个兄弟就会以这个缩小的宽度为起点排过来，直接压在配偶圈上（叠加的根源）。
      if (!ks.length) { nd.centerX = x0 + R; return wOf(nd) }
      let cur = x0
      ks.forEach(k => { const w = tidy(k, cur); cur += w + GAP_SIB })
      // 父压在长子/长女正上方（族谱从左往右排）
      nd.centerX = ks[0].centerX
      // 父本人的配偶圈占在右侧，可能压住后面的子女 → 把那些子女的整棵子树右推
      let bound = nd.centerX + wOf(nd) - R + GAP_SIB
      for (let i = 1; i < ks.length; i++) {
        const k = ks[i]
        const left = k.centerX - R
        if (left < bound) shiftSub(k, bound - left)
        bound = Math.max(bound, k.centerX + wOf(k) - R + GAP_SIB)
      }
      // 子树的宽度 = 整棵子树（所有世代）的最大右沿。只算直接子女会漏掉深层宽支，
      // 导致后面的兄弟家族被摆进这一支的范围里（这正是重叠与错位的根因）。
      const rightMostOf = (node) => {
        let r = node.centerX + wOf(node) - R
        kidNodesOf(node).forEach(k => { r = Math.max(r, rightMostOf(k)) })
        return r
      }
      return rightMostOf(nd) - x0
    }

    // 根（没有父，或父不在本图里）先排；每个根的整棵子树占一段
    const rootNodes = nodes.filter(nd => {
      const f = parentIn.get(nd.id) || 0
      return !f || !placed.has(f) || f === nd.id
    }).sort((a, b) => (a.m.generation || 0) - (b.m.generation || 0) || a.id - b.id)
    rootNodes.forEach((nd, i) => {
      if (i > 0) cursorX += GAP_ROOT
      bandXs.push(cursorX)          // 每支的起始 x（第二支开始要重复画世代标签）
      cursorX += tidy(nd, cursorX) + GAP_SIB
    })
    nodes.forEach(nd => {
      if (!doneSet.has(nd.id)) cursorX += tidy(nd, cursorX) + GAP_SIB
    })

  }

  marks.value = stat


  // 转绝对坐标（整体右移，留出世代标签位置）
  let maxRight = 0
  const minCenter = Math.min(...nodes.map(nd => nd.centerX - R))
  const shift = tagWidth - minCenter
  nodes.forEach(nd => {
    nd.cx = nd.centerX + shift
    nd.spouses.forEach(s => { s.cx = nd.cx + s.rel })
    nd.right = nd.cx - R + nd.width
    maxRight = Math.max(maxRight, nd.right)
  })

  // 不再整体居中：图始终紧贴世代标签列（居中会把内容推离标签，越宽的图离得越远）
  const wrapW = wrap.value ? wrap.value.clientWidth : 0
  const needW = maxRight + 48
  const off = 0
  if (off > 0) {
    nodes.forEach(n => {
      n.cx += off
      n.left += off
      n.right += off
      n.spouses.forEach(s => { s.cx += off })
    })
    maxRight += off
  }
  contentW.value = Math.max(maxRight + 48, wrapW, 800)

  // 调试钩子：控制台执行 copy(window.__genLayout) 可导出每个成员的最终坐标，
  // 用于和离线算法逐个比对（确认「算错」还是「画错」）。确认后可删。
  try {
    window.__genLayout = nodes.map(nd => ({
      id: nd.id,
      name: (nd.chars || []).join(''),
      x: Math.round(nd.cx),
      y: Math.round(nd.y),
      father: (nd.m && lineageParentId(nd.m)) || 0, // 挂树用的上辈（无生父时是生母）
      parent: parentIn.get(nd.id) || 0,             // 实际挂到的父节点 id（兼祧按房门线分的副本 id 可能是负的）
      record_type: (nd.m && nd.m.record_type) || '',
      rowTop: Math.round(nd.rowTop),
      spouses: (nd.spouses || []).map(s => Math.round(s.cx))
    }))
  } catch (e) { /* 忽略 */ }

  // ⑥ 连接线（最朴素的直角折线，只有两处折角）
  //    路径 = M(父cx, 姓名块下沿+5) V(横杠Y) H(子cx) V(子圈顶)
  //    · 竖线就在圈心的 x 上，不做任何横向偏移/绕行；
  //    · 横杠是一条完整直线段，x 范围＝该父「最左子女圈心 → 最右子女圈心」；
  //    · 横杠放在子行圆圈顶之上的空白带（子行姓名都在各自圈下方，故不会压字）。
  const connections = []
  // 本人姓名「实际字形」下沿（按各自的姓名长度算，不用预留块下沿）——竖线从这里起，保证接上名字
  // 实测：首字基线 = 圈心 + 32（圆半径 R + 圆圈与姓名间距 16），每字基线间距 NAME_LH，
  //       楷体/宋体汉字墨迹下沿约在 基线 + 0.34×字号(15) ≈ 基线 + 5.1，这里按 +5 取并留视觉余量
  const glyphInkBottomOf = n => n.y + R + 16 + (n.chars.length - 1) * NAME_LH + 5
  // 该行统一的姓名块下沿（按该行最长姓名预留）——横杠按它定 y，保证同层两段一致
  const blockBottomOf = n => n.y + R + 16 + n.rowNameLen * NAME_LH
  // 配偶姓名实际字形下沿（配偶圈与本人同 y，姓名竖排在圈下方）
  const spouseGlyphInkBottomOf = (p, s) => p.y + R + 16 + (s.chars.length - 1) * NAME_LH + 5 + 0.5
  nodes.forEach(p => {
    p.spouses.forEach((s, i) => {
      const from = i === 0 ? p.cx + R : p.spouses[i - 1].cx + R
      connections.push({ kind: 'marry', y: p.y, segs: [[from, p.y, s.cx - R, p.y]] })
    })
    const rawKids = kids.get(p.id) || []
    const ks = rawKids.map(k => placed.get(k.id)).filter(Boolean)
    if (!ks.length) return
    const dropY = glyphInkBottomOf(p) + 0.5           // 父侧竖线起点：本人姓名实际字形（墨迹）下沿 +0.5px
    const topOfKids = Math.min(...ks.map(k => k.y - R))

    // ===== 现状（无母亲信息且未启用推断）：完全沿用原画法 =====
    const oldBarYOf = () => Math.min(
      Math.max(blockBottomOf(p) + NAME_DROP, dropY + 8),
      topOfKids - 6
    )
    const pushOldDirect = () => {
      const childTopY = ks[0].y - R                     // 子圈顶（同层子圈同一 y）
      const barY = oldBarYOf()
      const xs = ks.map(k => k.cx)
      const bx1 = Math.min(...xs), bx2 = Math.max(...xs)
      connections.push({ kind: 'drop', id: p.id, label: p.chars.join(''), chars: p.chars.length, rowNameLen: p.rowNameLen,
                         x: p.cx, y1: dropY, y2: barY, segs: [[p.cx, dropY, p.cx, barY]] })
      // 统一走「父姓名下沿 → 竖到 barY → 横到子 x → 竖到子圈顶」，**所有父子连线都画横段**：
      // 单子女时横段长度可能为 0（退化成一点），线自然连续；不允许出现「父侧竖线到 barY 停、
      // 子侧竖线从别处起」被省略成两段分离的情况（那正是此前的断线根因）。
      connections.push({ kind: 'bar', rowTop: ks[0].rowTop, y: barY, x1: bx1, x2: bx2, dropY, childTopY,
                         nameBottom: dropY - 6, rowNameLen: p.rowNameLen, parentLabel: p.chars.join(''),
                         segs: [[bx1, barY, bx2, barY]] })
      ks.forEach(k => connections.push({ kind: 'riser', x: k.cx, y1: barY, y2: k.y - R, segs: [[k.cx, barY, k.cx, k.y - R]] }))
    }
    // 正配组（与无母直连组合并）的老画法：横杠范围补上父 cx，保证父竖线与横杠接得上
    const pushOldBar = (list, barY = oldBarYOf()) => {
      if (!list.length) return
      const xs = list.map(k => k.cx)
      const bx1 = Math.min(...xs, p.cx), bx2 = Math.max(...xs, p.cx)
      connections.push({ kind: 'drop', id: p.id, label: p.chars.join(''), chars: p.chars.length, rowNameLen: p.rowNameLen,
                         x: p.cx, y1: dropY, y2: barY, segs: [[p.cx, dropY, p.cx, barY]] })
      connections.push({ kind: 'bar', rowTop: list[0].rowTop, y: barY, x1: bx1, x2: bx2, dropY, childTopY: list[0].y - R,
                         nameBottom: dropY - 6, rowNameLen: p.rowNameLen, parentLabel: p.chars.join(''),
                         segs: [[bx1, barY, bx2, barY]] })
      list.forEach(k => connections.push({ kind: 'riser', x: k.cx, y1: barY, y2: k.y - R, segs: [[k.cx, barY, k.cx, k.y - R]] }))
    }

    // 按母亲分组（正配/无母直连走老画法；继配/侧室在更高一层另画独立横线）
    const rawGroups = groupChildrenByMother(rawKids, p.m, {
      spouses: p.spouses, allSpouses: (p.m && p.m.spouses) || p.spouses || [], infer: inferMother.value
    })
    const groups = rawGroups.map(g => ({
      si: g.si,
      line: g.line,
      sp: g.spouse,
      layoutSp: g.si >= 0 ? p.spouses[g.si] : null,
      kids: g.children.map(c => {
        const kn = placed.get(c.id)
        return kn ? { raw: c, kn } : null
      }).filter(Boolean)
    })).filter(g => g.kids.length)
    if (groups.length === 1 && groups[0].si < 0) {
      pushOldDirect()
      return
    }
    let baseBarY = oldBarYOf()
    const { base, extras } = splitMotherGroups(groups)
    const baseKids = base.flatMap(g => g.kids).map(x => x.kn)
    const baseX = baseKids.length ? p.cx : null
    const extraInfos = extras.map(g => {
      const ls = g.layoutSp
      // 嗣父线（无配偶端口时）从父亲圈右侧另起竖线
      const port = ls ? { x: ls.cx, y: spouseGlyphInkBottomOf(p, ls) } : { x: isFosterLineGroup(g) ? linePortX(g.kids.map(x => x.kn.cx), p.cx) : p.cx, y: dropY }
      return { g, ls, port, kids: g.kids.map(x => x.kn), xs: g.kids.map(x => x.kn.cx) }
    })
    // 配偶竖排姓名列（这版把婚姻状态括注画在圈内，不影响列高；姓名长度却会影响额外横线可用高度）
    const spouseCols = p.spouses.map(sp => ({ x: sp.cx, bottom: spouseGlyphInkBottomOf(p, sp) }))
    const extraSpans = extraInfos.map(info => {
      const xs = info.xs.length ? info.xs : [info.port.x]
      return { x1: Math.min(info.port.x, ...xs), x2: Math.max(info.port.x, ...xs) }
    })
    const extraPortSpans = extraInfos.map(info => ({ x1: info.port.x, x2: info.port.x }))
    const topY = Math.max(dropY, ...extraInfos.map(i => i.port.y),
      crossedTextBottom(spouseCols, [...extraSpans, ...extraPortSpans])) + 2
    // 基准横杠经过的配偶姓名列若比默认横杠还低，把基准横杠往下让一点
    let baseTextBottom = -Infinity
    if (baseKids.length) {
      const xs = baseKids.map(k => k.cx)
      baseTextBottom = crossedTextBottom(spouseCols, [{ x1: Math.min(p.cx, ...xs), x2: Math.max(p.cx, ...xs) }])
    }
    const barDefault = oldBarYOf()
    let wantBaseBarY = barDefault
    // 只有出现额外层时才动基准横杠（纯正配/无母老数据保持原横杠高度，逐项回归）
    if (extraInfos.length) {
      if (Number.isFinite(baseTextBottom)) wantBaseBarY = Math.max(wantBaseBarY, baseTextBottom + 2)
      wantBaseBarY = Math.max(wantBaseBarY, baseBarMinYForExtras(topY, extraInfos.length, 4))
    }
    // 额外层若装不下，先只把基准横杠往下让（上限 topOfKids-6：横杠仍须在子圈上方）；
    // 仍装不下才回退父亲单线（无母亲信息老数据在更早的 groups.length===1 && si<0 分支已返回）
    baseBarY = Math.min(wantBaseBarY, topOfKids - 6)
    const childBarY = Math.min(baseBarY + 3, topOfKids - 2)
    const layerPlan = extraInfos.length ? planExtraLayers(extraInfos.length, baseBarY, topY) : { ys: [] }
    let plans = null
    if (extraInfos.length) {
      if (layerPlan && childBarY > baseBarY + 0.5) {
        plans = []
        let allOk = true
        extraInfos.forEach((info, i) => {
          const pl = extraMotherLinePlan({
            portX: info.port.x, kidXs: info.xs,
            baseX, yH: layerPlan.ys[i], baseY: baseBarY, childBarY
          })
          if (!pl.ok) allOk = false
          plans.push(pl)
        })
        if (!allOk) plans = null
        if (plans && !staggerSplitChildBars(plans, {
          baseY: baseBarY, minChildEnd: topOfKids,
          startOffset: 3, gap: 1.5, minMargin: 1.5
        })) plans = null
      }
      if (!plans) {
        console.warn('[世系圖] 多配偶连线空间不足，回退父亲单线', p.id, extraInfos.length)
        pushOldDirect()
        return
      }
    }
    pushOldBar(baseKids, baseBarY)
    if (extraInfos.length) {
      extraInfos.forEach((info, i) => {
        const pl = plans[i]
        connections.push({
          kind: 'sdrop', id: p.id, sid: info.ls && info.ls.sid,
          label: p.chars.join(''), chars: p.chars.length, rowNameLen: p.rowNameLen,
          x: info.port.x, y1: info.port.y, y2: pl.y, segs: [[info.port.x, info.port.y, info.port.x, pl.y]]
        })
        connections.push({ kind: 'h', segs: [[pl.x1, pl.y, pl.x2, pl.y]] })
        if (pl.mode === 'bar') {
          info.kids.forEach(k => connections.push({
            kind: 'riser', x: k.cx, y1: pl.y, y2: k.y - R, segs: [[k.cx, pl.y, k.cx, k.y - R]]
          }))
        } else {
          connections.push({ kind: 'h', segs: [[pl.dropX, pl.y, pl.dropX, pl.childBarY]] })
          connections.push({ kind: 'h', segs: [[pl.barX1, pl.childBarY, pl.barX2, pl.childBarY]] })
          info.kids.forEach(k => connections.push({
            kind: 'riser', x: k.cx, y1: pl.childBarY, y2: k.y - R, segs: [[k.cx, pl.childBarY, k.cx, k.y - R]]
          }))
        }
      })
    }
  })

  const lastRow = rows[rows.length - 1]
  const bottom = (lastRow ? lastRow.rowTop + lastRow.rowH : 0) + 24
  contentH.value = Math.max(bottom, 600)

  return { nodes, connections, rows, bands: bandXs, w: contentW.value, h: contentH.value }
  } catch (e) {
    layoutError.value = String((e && e.stack) || e)
    return { nodes: [], connections: [], rows: [], bands: [], w: 1000, h: 600 }
  }
})

const nodes = computed(() => layout.value.nodes)
const rows = computed(() => layout.value.rows)
const connectionsRaw = computed(() => layout.value.connections)

// 姓名/文字的真实字形盒（渲染后量得；首帧为空 → 精修在第二帧生效）
const textBoxes = ref([])
let measuring = false

// 第二段：输出连线（不做任何字形避让）
//   唯一处理：同层内不同组的横杠，若端点相接/重叠，则两组各自内缩到至少 GAP 间隙
//   （属主允许的唯一「收紧」，不是绕行/断线）
const BAR_GAP = 8
const bandStarts = computed(() => layout.value.bands || [])
const connections = computed(() => {
  const raw = connectionsRaw.value
  const out = []
  // 按「同一子行」分组，逐组收紧端点
  const bars = raw.filter(c => c.kind === 'bar')
  const fixed = bars.map(b => ({ ...b, x1: b.x1, x2: b.x2 }))
  for (let i = 0; i < fixed.length; i++) {
    for (let j = i + 1; j < fixed.length; j++) {
      const a = fixed[i], b = fixed[j]
      if (Math.abs(a.rowTop - b.rowTop) > 1) continue       // 不同行不比较
      if (a.x1 <= b.x1) {
        const gap = b.x1 - a.x2
        if (gap < BAR_GAP) {
          const need = (BAR_GAP - gap) / 2
          a.x2 = Math.max(a.x1 + 1, a.x2 - need)
          b.x1 = Math.min(b.x2 - 1, b.x1 + need)
        }
      } else {
        const gap = a.x1 - b.x2
        if (gap < BAR_GAP) {
          const need = (BAR_GAP - gap) / 2
          b.x2 = Math.max(b.x1 + 1, b.x2 - need)
          a.x1 = Math.min(a.x2 - 1, a.x1 + need)
        }
      }
    }
  }
  const barOf = b => fixed.find(f => f.rowTop === b.rowTop && Math.abs(f.y - b.y) < 1 &&
                                     Math.abs(f.x1 - b.x1) < 40 && Math.abs(f.x2 - b.x2) < 40)
  raw.forEach(c => {
    if (c.kind === 'bar') {
      const f = barOf(c)
      out.push({ bar: true, y: f ? f.y : c.y, x1: f ? f.x1 : c.x1, x2: f ? f.x2 : c.x2,
                 segs: [[f ? f.x1 : c.x1, f ? f.y : c.y, f ? f.x2 : c.x2, f ? f.y : c.y]],
                 d: `M${f ? f.x1 : c.x1} ${f ? f.y : c.y} L${f ? f.x2 : c.x2} ${f ? f.y : c.y}` })
      return
    }
    c.segs.forEach(g => out.push({ marry: c.kind === 'marry', segs: [g], d: `M${g[0]} ${g[1]} L${g[2]} ${g[3]}` }))
  })
  return out
})

// ===== 视野内渲染（虚拟化，与宝塔式/垂吊同一套 viewRect 口径）=====
// 1800 人时世代分层整树挂 DOM 是几万 SVG 节点；只渲染视野+四周留白内的
// 节点（含右侧配偶圈/竖排姓名延伸）/连线。世代行线与标签每世一份、量小不裁。
// 导出与分页打印 exportAll 全量。measureTextBoxes 只量可见节点——textBoxes
// 目前无消费方（仅写入），裁剪不影响布局/连线精修。
const viewRect = computed(() => viewRectFromPanZoom({
  panX: pan.x, panY: pan.y, zoom: zoom.value, viewW: svgW.value || 1200, viewH: svgH.value || 800
}))
const visibleNodes = computed(() => filterVisible(nodes.value, viewRect.value, (n) => {
  let x1 = n.cx + Math.max(R, n.halfW || 0) + 6
  for (const sp of (n.spouses || [])) x1 = Math.max(x1, sp.cx + R + 16)
  const nameLen = n.rowNameLen || (n.chars ? n.chars.length : 1) || 1
  return { x0: n.cx - R - 10, x1, y0: n.y - R - 12, y1: n.y + R + 16 + nameLen * NAME_LH }
}, exportAll.value))
const connectionBoxes = computed(() => connections.value.map((c) => pathBounds(c.d)))
const visibleConnections = computed(() =>
  filterVisibleEdges(connections.value, connectionBoxes.value, viewRect.value, exportAll.value))

// ===== 方位快捷添加（公共组件 QuickAddAround + utils/quickAdd，与宝塔式同一套） =====
const quickSetting = useQuickAddSetting()
const { enabled: quickAddEnabled, settings: quickSettings } = quickSetting
const quickRef = ref(null)
const quickMode = computed(() => quickAddEnabled.value && canEdit())

const selectedLayoutNode = computed(() => {
  const q = quickRef.value
  if (!q || !q.active || !q.selectedId) return null
  const list = nodes.value || []
  if (q.selectedKey) {
    const hit = list.find(n => String(n.id) === String(q.selectedKey))
    if (hit) return hit
  }
  return list.find(n => Number(n.mid || n.id) === Number(q.selectedId)) || null
})
// 世代分层图按行排（一行一辈）：节点是圆圈 + 圈下竖排姓名、配偶圈在右侧。
// 上/下按钮跟着「圈 + 姓名块」上下沿，左/右按钮跟着「圆圈所在家庭单元」左右沿，
// 坐标按 pan/zoom 换算；按钮固定屏幕像素（叠加层在 canvas-wrap 内，不随 SVG 变形）。
const quickAnchor = computed(() => {
  const n = selectedLayoutNode.value
  if (!n) return null
  const z = zoom.value || 1
  const sx = pan.x + n.cx * z
  const sy = pan.y + n.y * z
  const Rz = R * z
  const nameLen = n.rowNameLen || (n.chars ? n.chars.length : 1) || 1
  const halfW = Math.max(R, n.halfW || 8)
  const dotTop = (n.markDots && n.markDots.length) ? 8 * z : 0
  const cardTop = sy - Rz - dotTop
  const cardBottom = sy + Rz + 16 * z + nameLen * NAME_LH * z
  const cardLeft = pan.x + (n.cx - halfW) * z
  const cardRight = pan.x + (n.cx + halfW) * z
  return {
    card: { x: cardLeft, y: cardTop, w: cardRight - cardLeft, h: cardBottom - cardTop },
    unitLeft: pan.x + (n.cx - R) * z,
    unitRight: pan.x + (n.cx - R + (n.width || 2 * R)) * z,
    sideY: sy,
    bounds: { w: svgW.value || 1400, h: svgH.value || 900 }
  }
})

function isQuickSelected(n) {
  return !!quickRef.value && quickRef.value.isSelected(n.mid || n.id)
}
function onCanvasClick() {
  if (moved) return
  if (quickRef.value) quickRef.value.onCanvasClick()
}
// 开关关闭时仍直接进成员详情（改前行为）；开启后首次点击选中，再点同人 / 卡片「查看资料」进详情
function onQuickNodeClick(n) {
  if (moved) return
  if (!quickMode.value) { goMember(n.mid || n.id); return }
  if (quickRef.value) quickRef.value.onNodeClick(Number(n.mid || n.id) || 0, String(n.id))
}
function openQuickProfile(raw) {
  if (raw && raw.id) router.push(`/member/${raw.id}`)
}
// 局部刷新：只重新拉成员/配偶数据，保留当前缩放与平移（不 fitToView 重置视图）
async function refreshTree() {
  const { data } = await api.get('/members/with-spouses', { params: { include_ancestors: 1 } })
  members.value = data || []
  await nextTick()
  await measureTextBoxes()
}

// 渲染后量一次字形盒（量完触发精修；有防重入保护）
async function measureTextBoxes() {
  if (measuring || !svg.value) return
  measuring = true
  await nextTick()
  const list = []
  svg.value.querySelectorAll('.p-node').forEach(el => {
    el.querySelectorAll('text').forEach(t => {
      const bb = t.getBBox()
      list.push({ x1: bb.x, y1: bb.y, x2: bb.x + bb.width, y2: bb.y + bb.height })
    })
  })
  textBoxes.value = list
  measuring = false
}

// ===== 数据加载 =====
// 首屏用时（数据返回 → 布局渲染完成），自测探针用
let loadMs = 0

async function load() {
  const t0 = performance.now()
  loading.value = true
  try {
    // 房支参数由 api 拦截器按 branchCtx 自动附加（/members 前缀的 GET 接口）
    const [mr, mg] = await Promise.all([
      api.get('/members/with-spouses', { params: { include_ancestors: 1 } }),
      api.get('/migrations').catch(() => ({ data: [] })),      // 迁徙记录（失败不影响主图）
    ])
    members.value = mr.data || []
    migrations.value = Array.isArray(mg.data) ? mg.data : []
    const sr = await quickSetting.load().catch(() => null)
    inferMother.value = !!(sr && sr.mother_default)
    ruzhuiHangOn.value = !sr || sr.ruzhui_hang_father_in_law !== false
    adoptionDualHangOn.value = !sr || sr.adoption_dual_hang !== false
  } catch (e) {
    ElMessage.error('加载成员失败：' + (e?.message || e))
  } finally {
    loading.value = false
  }
  if (!branchCtx.loaded) await loadBranches()
  await nextTick()
  fitToView()
  await measureTextBoxes()
  await nextTick()
  loadMs = Math.round(performance.now() - t0)
}

function onBranchChange(v) {
  setCurrent(v)
  load()
}
function onIncludeChildrenChange(v) {
  setIncludeChildren(v)
  load()
}

// ===== 视图交互：缩放 / 平移 / 定位 / 导出 =====

// 导出当前布局坐标（JSON）：用于和离线算法逐个比对，排查「算错 / 画错」
function exportLayout() {
  try {
    const data = window.__genLayout || []
    const blob = new Blob([JSON.stringify(data, null, 1)], { type: 'application/json' })
    const a = document.createElement('a')
    a.href = URL.createObjectURL(blob)
    a.download = `gen-layout-${Date.now()}.json`
    a.click()
    setTimeout(() => URL.revokeObjectURL(a.href), 3000)
  } catch (e) {
    console.error('导出坐标失败', e)
  }
}

function fitToView() {
  if (!wrap.value) return
  const vw = wrap.value.clientWidth || 1
  const vh = wrap.value.clientHeight || 1
  svgW.value = vw
  svgH.value = vh
  const cw = contentW.value || 1
  const ch = contentH.value || 1
  const pad = 20
  // 树很宽时若按宽度适配会缩到看不清：改为放大到高度适配（多出的宽度用拖拽查看）
  const fitW = (vw - pad * 2) / cw
  const fitH = (vh - pad * 2) / ch
  const s = (fitW < 0.55 && fitH > fitW) ? Math.min(fitH, 1.1) : Math.min(fitW, fitH, 1.6)
  zoom.value = Math.min(Math.max(s, 0.12), 3)
  pan.x = (vw - cw * zoom.value) / 2
  pan.y = pad
}

// 缩放按钮：以可视区中心为焦点（与滚轮的「以鼠标为中心」同口径）
function zoomAtViewCenter(factor) {
  const vw = (wrap.value && wrap.value.clientWidth) || 1
  const vh = (wrap.value && wrap.value.clientHeight) || 1
  const cx = vw / 2, cy = vh / 2
  const nz = Math.min(Math.max(zoom.value * factor, 0.12), 3)
  const ratio = nz / zoom.value
  pan.x = cx - (cx - pan.x) * ratio
  pan.y = cy - (cy - pan.y) * ratio
  zoom.value = nz
}
function zoomIn() { zoomAtViewCenter(1.2) }
function zoomOut() { zoomAtViewCenter(1 / 1.2) }
function resetView() { fitToView() }

function onWheel(e) {
  const rect = wrap.value.getBoundingClientRect()
  const sx = e.clientX - rect.left
  const sy = e.clientY - rect.top
  const nz = Math.min(Math.max(zoom.value * (e.deltaY > 0 ? 0.9 : 1.1), 0.12), 3)
  const ratio = nz / zoom.value
  pan.x = sx - (sx - pan.x) * ratio
  pan.y = sy - (sy - pan.y) * ratio
  zoom.value = nz
}

// 拖拽平移（同时支持双指缩放）
const pointers = new Map()
let dragDist = 0
let startX = 0, startY = 0
let pinchDist = 0, pinchZoom = 1
let moved = false

function onPointerDown(e) {
  pointers.set(e.pointerId, { sx: e.clientX, sy: e.clientY, cx: e.clientX, cy: e.clientY })
  if (pointers.size === 1) {
    dragDist = 0; moved = false
    startX = pan.x; startY = pan.y
  }
  if (pointers.size === 2) {
    const p = [...pointers.values()]
    pinchDist = Math.hypot(p[1].sx - p[0].sx, p[1].sy - p[0].sy)
    pinchZoom = zoom.value
  }
  try { e.target.setPointerCapture(e.pointerId) } catch (err) { /* ignore */ }
}

function onPointerMove(e) {
  if (!pointers.has(e.pointerId)) return
  const entry = pointers.get(e.pointerId)
  entry.cx = e.clientX; entry.cy = e.clientY
  const p = [...pointers.values()]
  if (pointers.size >= 2) {
    const d = Math.hypot(p[1].cx - p[0].cx, p[1].cy - p[0].cy)
    const midX = (p[0].cx + p[1].cx) / 2
    const midY = (p[0].cy + p[1].cy) / 2
    const nz = Math.min(Math.max(pinchZoom * (pinchDist > 0 ? d / pinchDist : 1), 0.12), 3)
    const ratio = nz / zoom.value
    pan.x = midX - (midX - pan.x) * ratio
    pan.y = midY - (midY - pan.y) * ratio
    zoom.value = nz
    moved = true
  } else if (pointers.size === 1) {
    const dx = p[0].cx - p[0].sx
    const dy = p[0].cy - p[0].sy
    dragDist = Math.hypot(dx, dy)
    if (dragDist > 4) moved = true
    pan.x = startX + dx
    pan.y = startY + dy
  }
}

function onPointerUp(e) {
  pointers.delete(e.pointerId)
  if (pointers.size < 2) pinchDist = 0
}
function onPointerCancel(e) { pointers.delete(e.pointerId) }

// 搜索定位：候选下拉点选（或唯一候选回车/定位）才进来，同名不再取第一个乱选
function locateMember(hit) {
  if (document.activeElement && document.activeElement.blur) document.activeElement.blur()
  if (!hit) return
  const n = nodes.value.find(x => x.id === hit.id)
  if (!n) { ElMessage.warning('该成员在当前筛选下未显示，无法定位'); return }
  const vw = wrap.value.clientWidth || 1
  const vh = wrap.value.clientHeight || 1
  zoom.value = Math.min(Math.max(zoom.value, 1.2), 2)
  pan.x = vw / 2 - n.cx * zoom.value
  pan.y = vh / 2 - n.y * zoom.value
}

function goMember(id) {
  if (moved) return          // 拖拽结束的误触不跳转
  router.push(`/member/${id}`)
}
// 点配偶圈 → 配偶详情页（/spouse/:id；配偶 id 由节点数据带出）
function goSpouse(sid) {
  if (moved) return
  if (sid) router.push(`/spouse/${sid}`)
}

// 导出分档：PNG 高清/超清、矢量 SVG、打印 PDF（复用 utils/treeExport，行为与其它视图一致）
async function doExport(cmd) {
  if (exporting.value) return
  if (cmd === 'pagedPrint') {
    if (printDlgVisible.value) return
    // 分页打印读当前 DOM 克隆 SVG：先切全量渲染并等两帧，再开对话框
    printFullMode.value = true
    exportAll.value = true
    await nextTick()
    await new Promise(r => requestAnimationFrame(() => requestAnimationFrame(r)))
    printDlgVisible.value = true
    return
  }
  exporting.value = true
  const prevExportAll = exportAll.value
  exportAll.value = true
  await nextTick()
  await new Promise(r => requestAnimationFrame(() => requestAnimationFrame(r)))
  try {
    if (cmd === 'png300') {
      const r = await exportHighResPng(svg.value, contentW.value, contentH.value,
        '世代分层图-300dpi.png', '#fdfaf2', null, undefined, { treeFont: true })
      // 实际 DPI：导出按 300DPI 光栅化，但超大树会触 MAX_CANVAS_PX=14000 上限自动降倍率
      const realDpi = Math.round(r.width / Math.max(1, contentW.value) * 96)
      const capped = realDpi < 295
      ElMessage.success(
        `已导出 PNG ${r.width}×${r.height}px · 实际约 ${realDpi} DPI` +
        (capped ? '（受 14000px 上限限制已自动降倍率）' : ''))
    } else if (cmd === 'svg') {
      await exportVectorSvg(svg.value, contentW.value, contentH.value, '世代分层图-矢量.svg', null, { treeFont: true })
      ElMessage.success('已导出矢量 SVG（线条/文字无限清晰，可印刷放大）')
    } else if (cmd === 'svgFont') {
      // 「内嵌字体」档：仅当当前选中的是上传字体才子集内嵌；系统/内置字体由 treeExport 抛 FONT_NONE
      const r = await exportVectorSvg(svg.value, contentW.value, contentH.value, '世代分层图-内嵌字体.svg', null,
        { withFont: true, treeFont: true })
      const f = r.font || {}
      const kb = Math.max(1, Math.round(r.size / 1024))
      ElMessage.success(`已导出 SVG（内嵌字体 · 子集 ${f.chars || 0} 字 · ${kb}KB${f.missing ? ' · ' + f.missing + ' 字缺字形' : ''}）`)
    } else if (cmd === 'pdf') {
      await exportPrintPDF(svg.value, contentW.value, contentH.value, '世代分层图-打印.pdf', '#fdfaf2', null, { treeFont: true })
      ElMessage.success('已打开打印视图（在打印对话框选择「另存为 PDF」）')
    } else if (cmd === 'canvasPdf') {
      const r = await exportInfiniteCanvasPdf(svg.value, contentW.value, contentH.value, '世代分层图-无限画布.pdf', '#fdfaf2', null, { treeFont: true })
      ElMessage.success(infiniteCanvasPdfMessage(r))
    }
  } catch (e) {
    if (e && (e.code === 'FONT_NONE' || e.code === 'FONT_UNSUPPORTED')) ElMessage.warning(e.message)
    else ElMessage.error('导出失败：' + (e?.message || e))
  } finally {
    exportAll.value = prevExportAll
    await nextTick()
    exporting.value = false
  }
}

function onResize() {
  if (!wrap.value) return
  svgW.value = wrap.value.clientWidth
  svgH.value = wrap.value.clientHeight
  measureTextBoxes()   // 版面变化后重新量字形盒，连线精修随之更新
}

onMounted(async () => {
  await nextTick()
  window.addEventListener('pointermove', onPointerMove)
  window.addEventListener('pointerup', onPointerUp)
  window.addEventListener('pointercancel', onPointerCancel)
  window.addEventListener('resize', onResize)
  // 自测探针：节点矩形 / 配偶圈矩形 / 每层 y 与 x 区间（含 pan、zoom 变换后的屏幕坐标）
  window.__gentreeProbe = () => {
    const g = svg.value && svg.value.querySelector('g')
    const m = g ? (g.getAttribute('transform') || '') : ''
    const mm = m.match(/translate\(([-\d.]+),\s*([-\d.]+)\)\s*scale\(([-\d.]+)\)/)
    const tx = mm ? +mm[1] : 0, ty = mm ? +mm[2] : 0, sc = mm ? +mm[3] : 1
    const rect = (x, y, w, h) => ({ x: +(tx + x * sc).toFixed(2), y: +(ty + y * sc).toFixed(2), w: +(w * sc).toFixed(2), h: +(h * sc).toFixed(2) })
    const box = []
    const spBox = []
    const nodeEls = svg.value ? [...svg.value.querySelectorAll('.p-node')] : []
    nodes.value.forEach(n => {
      box.push(Object.assign({ id: n.id, gen: n.gen, label: n.chars.join(''), mark: n.mark, cx: n.cx, cy: n.y },
        rect(n.cx - R, n.y - R, 2 * R, 2 * R)))
      n.spouses.forEach(s => spBox.push(Object.assign({ id: n.id + 's', label: s.chars.join(''), cx: s.cx, cy: n.y },
        rect(s.cx - R, n.y - R, 2 * R, 2 * R))))
    })
    // 连线 vs 姓名字形 相交检测：每条正交线段与所有文字的 getBBox 做矩形相交
    const textBoxes = []
    nodeEls.forEach(el => {
      el.querySelectorAll('text').forEach(t => {
        const bb = t.getBBox()
        textBoxes.push({ id: el.getAttribute('data-mid') || el.getAttribute('data-sid'), txt: t.textContent,
                         x1: bb.x, y1: bb.y, x2: bb.x + bb.width, y2: bb.y + bb.height })
      })
    })
    // 「父侧竖线起点」是否接上本人姓名：用真实字形盒量姓名下沿，与线的起点比
    const dropStartBad = []
    const dropStartInfo = []
    connectionsRaw.value.forEach(c => {
      if (c.kind !== 'drop') return
      const el = nodeEls.find(e => +e.getAttribute('data-mid') === c.id)
      let glyphBottom = null
      if (el) {
        const ts = [...el.querySelectorAll('text')]
        ts.forEach(t => {
          const bb = t.getBBox()
          if (glyphBottom === null || bb.y + bb.height > glyphBottom) glyphBottom = bb.y + bb.height
        })
      }
      const gap = glyphBottom === null ? null : +(c.y1 - glyphBottom).toFixed(2)
      const rec = { id: c.id, label: c.label, chars: c.chars, rowNameLen: c.rowNameLen,
                    glyphBottom, lineStart: +c.y1.toFixed(1), barY: +c.y2.toFixed(1), gap }
      dropStartInfo.push(rec)
      if (gap === null || gap > 3 || gap < -1) dropStartBad.push(rec)
    })

    // 同层各「父+子女」横杠区间两两检查（要求 ≥8px 间隙，不同 y 也算分开）
    const barSegs = []
    connections.value.forEach(c => {
      if (!c.bar) return
      ;(c.segs || []).forEach(g => barSegs.push({ x1: Math.min(g[0], g[2]), x2: Math.max(g[0], g[2]), y: g[1] }))
    })
    const barBad = []
    let minGap = Infinity
    for (let i = 0; i < barSegs.length; i++) for (let j = i + 1; j < barSegs.length; j++) {
      const a = barSegs[i], b = barSegs[j]
      if (Math.abs(a.y - b.y) > 60) continue                 // 不同子行不比较
      const gap = Math.max(a.x1, b.x1) - Math.min(a.x2, b.x2)
      if (gap < minGap) minGap = gap
      if (gap < 8 - 0.01) barBad.push({ a: [a.x1, a.x2, a.y].map(v => +v.toFixed(1)), b: [b.x1, b.x2, b.y].map(v => +v.toFixed(1)), gap: +gap.toFixed(2) })
    }

    const segLen = []
    connectionsRaw.value.forEach(c => {
      if (c.kind !== 'bar') return
      segLen.push({
        aboveGap: +(c.childTopY - c.y).toFixed(1),               // 横杠 → 子圈顶
        nameDrop: +(c.y - c.nameBottom).toFixed(1),              // 姓名块下沿 → 横杠
        nameBottom: +c.nameBottom.toFixed(1),
        blockBottom: +(c.nameBottom + 16).toFixed(1),   // 预留下沿（含姓名上方 16px 间距）
        barY: +c.y.toFixed(1), rowTop: +c.rowTop.toFixed(1),
        rowNameLen: c.rowNameLen, parentLabel: c.parentLabel
      })
    })

    // 连线连续性（逐条父子连线）：
    //   ① 折点处相邻两段首尾相接（端点距离 = 0）—— 按 path 检查
    //   ② 终点 ↔ 子圈顶 ≤1px；③ 起点 ↔ 父姓名字形下沿 ≤3px
    //   ④ 断头/悬空端点 = 0（每个端点都必须落在「折点 / 子圈顶 / 父字形下沿 / 圈缘」上）
    const glyphInkBottom = n => n.y + R + 16 + (n.chars.length - 1) * NAME_LH + 5 + 0.5
    let jointBad = 0
    const segsAll = []
    connections.value.forEach(c => {
      const ss = (c.segs || []).map(g => [g[0], g[1], g[2], g[3]])
      for (let i = 1; i < ss.length; i++) {
        const a = ss[i - 1], b = ss[i]
        if (Math.hypot(a[2] - b[0], a[3] - b[1]) > 0.01) jointBad++
      }
      ss.forEach(g => segsAll.push(g))
    })
    // ④ 端点归类
    const endKey = (x, y) => `${x.toFixed(1)},${y.toFixed(1)}`
    const touchTargets = new Set()
    nodes.value.forEach(n => {
      touchTargets.add(endKey(n.cx, n.y - R))                                  // 子圈顶
      touchTargets.add(endKey(n.cx, n.y + R))                                  // 圈底
      touchTargets.add(endKey(n.cx - R, n.y)); touchTargets.add(endKey(n.cx + R, n.y))
      touchTargets.add(endKey(n.cx, glyphInkBottom(n)))                        // 父字形下沿（线起点）
      n.spouses.forEach(sp => {
        touchTargets.add(endKey(sp.cx, n.y - R)); touchTargets.add(endKey(sp.cx, n.y + R))
        touchTargets.add(endKey(sp.cx - R, n.y)); touchTargets.add(endKey(sp.cx + R, n.y))
        // 配偶名下的母子线起点（无母归正配 / 显式生母分组时从配偶姓名字形下沿起）
        touchTargets.add(endKey(sp.cx, n.y + R + 16 + (sp.chars.length - 1) * NAME_LH + 5 + 0.5))
      })
    })
    const deg = new Map()
    const bump = (x, y) => { const k = endKey(x, y); deg.set(k, (deg.get(k) || 0) + 1) }
    segsAll.forEach(g => { bump(g[0], g[1]); bump(g[2], g[3]) })
    // 端点是否落在另一条线段上（T 形接头：如子侧竖线起点落在横杠上）
    const onOtherSeg = (x, y, self) => segsAll.some(g => {
      if (g === self) return false
      const [x1, y1, x2, y2] = g
      if (Math.abs(x1 - x2) < 0.01) {                       // 竖段（端点含在内）
        return Math.abs(x - x1) < 0.6 && y >= Math.min(y1, y2) - 0.6 && y <= Math.max(y1, y2) + 0.6
      }
      if (Math.abs(y1 - y2) < 0.01) {                       // 横段（端点含在内）
        return Math.abs(y - y1) < 0.6 && x >= Math.min(x1, x2) - 0.6 && x <= Math.max(x1, x2) + 0.6
      }
      return false
    })
    let freeEnd = 0
    const freeList = []
    segsAll.forEach(g => {
      ;[[g[0], g[1]], [g[2], g[3]]].forEach(([x, y]) => {
        const k = endKey(x, y)
        const isJoint = (deg.get(k) || 0) >= 2        // 与其他段共端点
        const isTarget = touchTargets.has(k)          // 贴圈缘/圈顶底/父字形下沿
        const isT = onOtherSeg(x, y, g)               // 落在另一条线段上（T 型接头）
        if (!isJoint && !isTarget && !isT) { freeEnd++; if (freeList.length < 6) freeList.push({ x: +x.toFixed(1), y: +y.toFixed(1) }) }
      })
    })
    // ② 每条 riser 的终点必须贴某个子圈顶；③ 每条 drop 的起点贴父字形下沿
    let endFar = 0, startFar = 0
    const badPairs = []
    connections.value.forEach(c => {
      if (c.kind === 'riser') {
        const dy = Math.abs(c.y2 - (c.y2))   // 占位，实际按子圈顶比对
        const childOf = nodes.value.find(n => Math.abs(n.cx - c.x) < 0.6 && Math.abs((n.y - R) - c.y2) < 1.5)
        if (!childOf) { endFar++; if (badPairs.length < 5) badPairs.push({ kind: 'riser', x: c.x, yEnd: c.y2 }) }
      }
      if (c.kind === 'drop') {
        const owner = nodes.value.find(n => n.id === c.id)
        if (owner && Math.abs(c.y1 - glyphInkBottom(owner)) > 3) { startFar++; if (badPairs.length < 8) badPairs.push({ kind: 'drop', who: owner.chars.join('') }) }
      }
    })

    // 姓名文本框 × 姓名文本框 相交检测（含配偶姓名）——每个节点的姓名块 = 本人名+配偶名的 union
    const nameBoxes = []
    nodeEls.forEach(el => {
      const ts = []
      el.querySelectorAll('text').forEach(t => {
        if (['失', '入', '出', '赘', '止', '女', '配'].includes(t.textContent) && t.textContent.length === 1) return
        const bb = t.getBBox()
        ts.push({ x1: bb.x, y1: bb.y, x2: bb.x + bb.width, y2: bb.y + bb.height })
      })
      if (!ts.length) return
      const u = {
        id: el.getAttribute('data-mid') || el.getAttribute('data-sid'),
        x1: Math.min(...ts.map(t => t.x1)), y1: Math.min(...ts.map(t => t.y1)),
        x2: Math.max(...ts.map(t => t.x2)), y2: Math.max(...ts.map(t => t.y2))
      }
      if (u.x2 - u.x1 < 2) return          // 「女」「配」等单字已排除，这里只对比真正的姓名块
      nameBoxes.push(u)
    })
    const nameBad = []
    for (let i = 0; i < nameBoxes.length; i++) for (let j = i + 1; j < nameBoxes.length; j++) {
      const a = nameBoxes[i], b = nameBoxes[j]
      const xo = Math.min(a.x2, b.x2) - Math.max(a.x1, b.x1)
      const yo = Math.min(a.y2, b.y2) - Math.max(a.y1, b.y1)
      if (xo > 0.5 && yo > 0.5) nameBad.push({ a: a.id, b: b.id, ox: +xo.toFixed(1), oy: +yo.toFixed(1) })
    }

    const segAll = []
    connections.value.forEach(c => (c.segs || []).forEach(g => segAll.push(g)))
    const cross = []
    segAll.forEach(g => {
      const [x1, y1, x2, y2] = g
      textBoxes.forEach(t => {
        const xo = Math.min(x1, x2) < t.x2 - 0.5 && Math.max(x1, x2) > t.x1 + 0.5
        const yo = Math.min(y1, y2) < t.y2 - 0.5 && Math.max(y1, y2) > t.y1 + 0.5
        if (xo && yo) cross.push({ seg: [x1, y1, x2, y2].map(v => +v.toFixed(1)), text: t.txt, owner: t.id })
      })
    })

    // 圈内文字是否溢出：对每个圈内的 text 取 getBBox → 外接圆半径 <= 圆内可用半径(R-边框)
    const avail = R - 0.5
    const textFit = []
    nodeEls.forEach(el => {
      const ci = el.querySelector('circle')
      const cx = +ci.getAttribute('cx'), cy = +ci.getAttribute('cy'), r = +ci.getAttribute('r')
      el.querySelectorAll('text').forEach(t => {
        const bb = t.getBBox()
        const cxc = bb.x + bb.width / 2, cyc = bb.y + bb.height / 2
        const maxD = Math.max(
          Math.hypot(bb.x - cx, bb.y - cy), Math.hypot(bb.x + bb.width - cx, bb.y - cy),
          Math.hypot(bb.x - cx, bb.y + bb.height - cy), Math.hypot(bb.x + bb.width - cx, bb.y + bb.height - cy),
          Math.hypot(cxc - cx, cyc - cy)
        )
        // 仅校验圈内文字（排行/女/标注）：竖直姓名在圈下方，不参与
        const inCircle = Math.abs(cyc - cy) <= r + 2
        if (inCircle) {
          // getBBox 的高度含 1.2 倍行高留白，非真实墨迹；这里再按「墨迹行高 ≈ 字号」
          // 与单字宽 ≈ 字号 ×0.95 估一个保守的墨迹框，两者都要在圆内
          const fs = +(t.getAttribute('font-size') || 0)
          const inkW = fs * 0.98 * t.textContent.length
          const inkH = fs * 1.05
          const inkD = Math.hypot(inkW / 2, inkH / 2 + (cyc - cy < 0 ? 0 : 0)) + Math.abs((bb.y + bb.height / 2) - cy) * 0.0
          textFit.push({
            id: el.getAttribute('data-mid') || el.getAttribute('data-sid'),
            txt: t.textContent, fs, maxD: +maxD.toFixed(2), r,
            bb: [+bb.x.toFixed(2), +bb.y.toFixed(2), +bb.width.toFixed(2), +bb.height.toFixed(2)],
            cxy: [cx, cy],
            boxOk: maxD <= r - 0.5,
            inkD: +inkD.toFixed(2),
            inkOk: inkD <= r - 0.5,
            ok: inkD <= r - 0.5
          })
        }
      })
    })
    // 整树靠左：每层最左节点的圈左缘 x（应都等于左边距）、每层 x 跨度
    const leftInfo = rows.value.map(r => {
      const inRow = nodes.value.filter(n => n.rowTop === r.rowTop)
      if (!inRow.length) return { gen: r.gen, count: 0 }
      const lefts = inRow.map(n => tx + (n.cx - R) * sc)
      const rights = inRow.map(n => tx + (n.right) * sc)
      return { gen: r.gen, count: inRow.length,
               minLeft: +Math.min(...lefts).toFixed(2), maxRight: +Math.max(...rights).toFixed(2) }
    })
    // 父 x 是否等于其最左子女 x
    const alignInfo = []
    let alignBad = 0
    const alignParent = new Map((window.__genLayout || []).map(x => [x.id, x.parent || 0]))
    nodes.value.forEach(p => {
      const ks = nodes.value.filter(n => alignParent.get(n.id) === p.id)
      if (!ks.length) return
      const minKid = Math.min(...ks.map(k => k.cx - R))
      const rec = { parent: p.chars.join(''), parentX: +p.cx.toFixed(2), leftKidX: +(minKid + R).toFixed(2),
                    diff: +(p.cx - minKid - R).toFixed(2) }
      alignInfo.push(rec)
      // 容忍「为避开姓名重叠被整体右推」的少数列（阈值 = 一列最小间距 2R+AX_GAP）
      if (Math.abs(rec.diff) > 2 * R + 8) alignBad++
    })

    const rowsOut = rows.value.map(r => {
      const inRow = nodes.value.filter(n => n.rowTop === r.rowTop)
      const xs = inRow.map(n => n.cx)
      return {
        gen: r.gen,
        y: +(ty + r.y * sc).toFixed(2),
        count: inRow.length,
        minX: xs.length ? +(tx + (Math.min(...xs) - R) * sc).toFixed(2) : null,
        maxX: xs.length ? +(tx + (Math.max(...xs) + R) * sc).toFixed(2) : null
      }
    })
    return {
      scale: sc, tx, ty, loadMs,
      memberCount: members.value.length,
      nodeCount: nodes.value.length,
      spouseCount: spBox.length,
      spouseTotal: members.value.reduce((a, m) => a + ((m.spouses || []).length), 0),
      rowCount: rowsOut.length,
      emptyRows: rowsOut.filter(r => r.count === 0).length,
      contentW: contentW.value, contentH: contentH.value,
      marks: marks.value,
      rowDebug: rows.value.slice(0, 6).map(r => ({ gen: r.gen, rowTop: r.rowTop, rowH: r.rowH, tag: r.tagChars.join('') })),
      multiSpouse: nodes.value.filter(n => n.spouses.length > 1).length,
      circleR: R,
      markChars: [...new Set([...nodeEls].map(el => {
        const ts = [...el.querySelectorAll('text')]
        const t = ts.find(x => ['失', '入', '出', '赘', '止'].includes(x.textContent) && x.textContent.length === 1)
        return t ? t.textContent : ''
      }).filter(Boolean))],
      segCount: segAll.length,
      continuity: { jointBad, endFar, startFar, freeEnd, freeList, badPairs, segCount: segsAll.length },
      nameBoxCount: nameBoxes.length,
      nameOverlapCount: nameBad.length,
      nameOverlap: nameBad.slice(0, 8),
      barCount: barSegs.length,
      barGapBad: barBad,
      barGapBadCount: barBad.length,
      barGapMin: minGap === Infinity ? null : +minGap.toFixed(2),
      dropStartBadCount: dropStartBad.length,
      dropStartBad,
      dropStartInfo,
      segLen,
      leftInfo,
      alignBadCount: alignBad,
      alignSample: alignInfo.slice(0, 12),
      lineTextCross: cross,
      lineTextCrossCount: cross.length,
      textFitCount: textFit.length,
      textFitBad: textFit.filter(t => !t.ok),
      textFit,
      boxes: box, spouseBoxes: spBox, rows: rowsOut
    }
  }
  // 自测/联调用：切换房支与「含下级」（等价于工具栏下拉）
  window.__gentreeSetBranch = (id, includeChildren) => {
    if (includeChildren !== undefined) setIncludeChildren(!!includeChildren)
    onBranchChange(id)
  }
  await load()
})

onBeforeUnmount(() => {
  window.removeEventListener('pointermove', onPointerMove)
  window.removeEventListener('pointerup', onPointerUp)
  window.removeEventListener('pointercancel', onPointerCancel)
  window.removeEventListener('resize', onResize)
  delete window.__gentreeProbe
  delete window.__gentreeSetBranch
})
</script>

<style scoped>
/* 树图字体选择：作用到本视图 SVG 里的文字（CSS 规则优先于 <text> 的 font-family 表现属性） */
svg.tf-on text, svg.tf-on tspan { font-family: var(--tree-font); }
.gentree { display: flex; flex-direction: column; height: 100%; }
.toolbar { display: flex; gap: 8px; align-items: center; margin-bottom: 12px; flex-wrap: wrap; }
.title { font-size: 18px; margin-right: 8px; font-family: "Songti SC", "SimSun", serif; color: #3a2a18; }
.hint-inline { color: #8c5a3c; font-size: 12px; }
.hint { margin-left: auto; color: #8c5a3c; font-size: 12px; }
@media (max-width: 767px) { .hint { display: none; } }
.canvas-wrap { position: relative; flex: 1; overflow: hidden; border: 1px solid var(--border); border-radius: 4px;
  cursor: grab; touch-action: none; user-select: none; background: #fdfaf2; }
.gen-svg { display: block; }
.quick-selected-ring { pointer-events: none; }
.p-node { cursor: pointer; }
.p-node:hover circle { filter: brightness(0.94); }
.p-mark { cursor: pointer; }
.tip-card .row { display: flex; margin-bottom: 8px; }
.tip-card .label { width: 84px; color: #8c5a3c; flex-shrink: 0; }
.adopt-dot { stroke: #fffdf6; stroke-width: 0.8; }
.adopt-legend { font-size: 12px; color: #8a7f6d; white-space: nowrap; margin-left: 4px; }
</style>
