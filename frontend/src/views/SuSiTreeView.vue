<template>
  <div class="susi-tree">
    <div class="toolbar">
      <el-tag v-if="hasAncestors" size="small" effect="plain" type="info">含直系祖先链（单线到始祖）</el-tag>
      <span class="serif title">蘇式垂絲圖</span>
      <MemberSearchLocate :members="visibleMembers" :all-members="members" :branches="branches" width="200px" @select="locateMember" />
      <el-button @click="zoomIn">放大</el-button>
      <el-button @click="zoomOut">缩小</el-button>
      <el-button @click="resetView">重置</el-button>
      <el-select v-model="recordFilter" size="small" style="width:120px" @change="onLayoutChange">
        <el-option label="内纪外纪" value="all" />
        <el-option label="仅内纪" value="内纪" />
        <el-option label="仅外纪" value="外纪" />
      </el-select>
      <el-select v-model="branchFilter" size="small" style="width:110px" @change="onLayoutChange">
        <el-option label="全部" value="all" />
        <el-option label="未分房" value="unassigned" />
        <el-option v-for="b in branches" :key="b.id" :label="b.name" :value="b.id" />
      </el-select>
      <el-checkbox v-model="includeDaughters" @change="onLayoutChange">显示女儿</el-checkbox>
      <FontPicker />
      <el-dropdown size="small" trigger="click" @command="doExport">
        <el-button size="small" :loading="exporting">导出<el-icon class="el-icon--right"><arrow-down /></el-icon></el-button>
        <template #dropdown>
          <el-dropdown-menu>
            <el-dropdown-item command="png300">🖼️ PNG（高清 · 300DPI）</el-dropdown-item>
            <el-dropdown-item command="svg">📐 SVG（矢量图）</el-dropdown-item>
            <el-dropdown-item command="svgFont">📐 SVG（内嵌字体）</el-dropdown-item>
            <el-dropdown-item command="pdf">🖨️ PDF（打印用）</el-dropdown-item>
            <el-dropdown-item command="canvasPdf">♾️ 无限画布 PDF（整图一页）</el-dropdown-item>
            <el-dropdown-item command="pagedPrint" divided>🖨️ 分页打印（A3/A4 分页 · 卷轴 · 索引页）</el-dropdown-item>
          </el-dropdown-menu>
        </template>
      </el-dropdown>
      <TreeColorLegend />
      <span class="hint">長子居右主幹 · 父子豎線、兄弟橫線 · 滾輪/雙指縮放 · 拖拽平移 · 點擊看詳情</span>
      <span v-if="hasAdoptMark" class="adopt-legend" title="出繼/入繼、嗣孫文字與圓點顏色相同 = 同一次過繼；兼祧在生父與每位嗣父下各掛一份，多條關係各用不同顏色">同色 = 同一次過繼</span>
    </div>
    <LineageFilterBar :members="members" :ruzhui-hang-on="ruzhuiHangOn" @change="onLineageFilter" />

    <div class="canvas-wrap" ref="wrap" @wheel.prevent="onWheel" @pointerdown.prevent="onPointerDown" @click="onCanvasClick">
      <svg :width="svgW" :height="svgH" ref="svg" class="susi-svg" :class="{ 'tf-on': treeFontActive }" :style="treeFontStyle">
        <defs>
          <linearGradient id="bioGold" x1="0" y1="0" x2="0" y2="1">
            <stop offset="0%" stop-color="#fdf3c8" />
            <stop offset="30%" stop-color="#e8c65c" />
            <stop offset="65%" stop-color="#d0a52c" />
            <stop offset="100%" stop-color="#a8801a" />
          </linearGradient>
          <linearGradient id="bioPaper" x1="0" y1="0" x2="1" y2="1">
            <stop offset="0%" stop-color="#ffffff" />
            <stop offset="55%" stop-color="#fdf1d2" />
            <stop offset="100%" stop-color="#eddfb6" />
          </linearGradient>
        </defs>
        <g :transform="`translate(${pan.x},${pan.y}) scale(${zoom})`">
          <!-- 連線（先畫線，後畫節點） -->
          <g v-for="(c, i) in visibleConnections" :key="'c' + i">
            <path :d="c.d" stroke="#8c5a3c" stroke-width="1.4" fill="none" />
          </g>
          <!-- 外纪/内纪分界线 -->
          <line v-if="waijiBoundaryY" :x1="SIDE_MARGIN" :x2="contentW - SIDE_MARGIN" :y1="waijiBoundaryY" :y2="waijiBoundaryY" stroke="#8c5a3c" stroke-width="1.2" stroke-dasharray="8,4" opacity="0.5" />
          <!-- 節點 -->
          <g v-for="n in visibleNodes" :key="n._uid || n.id" class="s-node-group"
             :class="{ 'is-dead': n.dead, 'is-daughter': Number(n.gender) === 2 }"
             :data-mid="n.id" :data-copy="(n._adoptOut || n._adoptCopy) ? 1 : 0"
             :data-parent-mid="n._parentMid || 0" :data-gender="n.gender" :data-dead="n.dead ? 1 : 0">
            <g class="s-node" :class="{ 'is-daughter': n.isDaughter }" @click.stop="onNodeClick(n)">
              <rect v-if="lineageWufuIds.has(n.id) || lineageJiuzuIds.has(n.id) || lineageHighlightIds.has(n.id)" :x="n.x - 4" :y="n.y - 4" :width="NODE_W + 8" :height="NODE_H + 8" rx="6" :fill="lineageJiuzuIds.has(n.id) ? '#7fc8a9' : (lineageWufuIds.has(n.id) ? '#f7c873' : 'none')" :fill-opacity="lineageWufuIds.has(n.id) || lineageJiuzuIds.has(n.id) ? 0.55 : 0" :stroke="lineageHighlightIds.has(n.id) ? '#d9534f' : 'none'" stroke-width="2.5" pointer-events="none" />
              <!-- 方位快捷添加：选中态高亮框（同人多份副本都框出） -->
              <rect v-if="isQuickSelected(n)" class="quick-selected-ring"
                :x="n.x - 4" :y="n.y - 4" :width="NODE_W + 8" :height="NODE_H + 8" rx="6"
                fill="none" stroke="#409eff" stroke-width="2.5" vector-effect="non-scaling-stroke" />
              <!-- 主成員框：底色按性別 + 生死（utils/treePalette） -->
              <rect class="s-node-box" :x="n.x" :y="n.y" :width="NODE_W" :height="NODE_H" rx="4"
                :fill="n.nodeFill"
                :stroke="n.highlight ? '#d9534f' : n.nodeStroke"
                :stroke-width="n.highlight ? 2 : 1.2"
                :stroke-dasharray="n.isDaughter ? '4,3' : undefined" />
              <text :x="n.x + NODE_W / 2" :y="n.y + 26" text-anchor="middle"
                font-family="Kaiti, STKaiti, KaiTi, serif" fill="#3a2a18" :font-size="n.nameSize" font-weight="600"
                :textLength="n.nameLen || undefined" :lengthAdjust="n.nameLen ? 'spacingAndGlyphs' : undefined">
                {{ n.displayName }}
              </text>
              <text :x="n.x + NODE_W / 2" :y="n.y + 44" text-anchor="middle"
                font-family="Songti SC, SimSun, serif" :fill="n.isDaughter ? '#c08a8a' : '#7a6858'" font-size="11">
                {{ n.subLabel }}
              </text>
              <!-- 已逝：主框左下角「卒」标（与性别底色正交；不参与分页避让） -->
              <g v-if="n.dead" class="node-dead-badge" pointer-events="none"
                 :transform="`translate(${n.deadBadge.x}, ${n.deadBadge.y})`">
                <rect x="0" y="0" :width="DEAD_MARK.size" :height="DEAD_MARK.size" rx="3" :fill="DEAD_MARK.fill" />
                <text :x="DEAD_MARK.size / 2" :y="DEAD_MARK.size / 2 + 4" text-anchor="middle"
                  :font-size="DEAD_MARK.fontSize" font-weight="bold" font-family="Songti SC, SimSun, serif"
                  :fill="DEAD_MARK.ink">{{ DEAD_MARK.text }}</text>
              </g>
              <!-- 有传记：金色卷轴标记（旋转90°，上半露于方框上沿；点击弹出传记） -->
              <template v-if="n.has_bio">
              <g :transform="`translate(${n.x + NODE_W - 10} ${n.y}) rotate(90)`" class="bio-mark" @click.stop="openBio(n)">
              <g opacity="0.20" fill="#5a4632">
              <rect x="-6.3" y="-8.3" width="14" height="3.6" rx="1.8" />
              <rect x="-7.3" y="-4.8" width="16" height="11" rx="1.5" />
              <rect x="-6.3" y="6.2" width="14" height="3.6" rx="1.8" />
              </g>
              <rect x="-7" y="-9" width="14" height="3.6" rx="1.8" fill="url(#bioGold)" stroke="#a8801a" stroke-width="0.5" />
              <rect x="-5.8" y="-8.5" width="11.6" height="1.1" rx="0.55" fill="#fffdf2" opacity="0.85" />
              <rect x="-8" y="-5.5" width="16" height="11" rx="1.5" fill="url(#bioPaper)" stroke="#b8901f" stroke-width="0.9" />
              <path d="M-5.2 -1.6 h10.4 M-5.2 1.9 h10.4" stroke="#cdb079" stroke-width="0.7" fill="none" />
              <rect x="-7" y="5.5" width="14" height="3.6" rx="1.8" fill="url(#bioGold)" stroke="#a8801a" stroke-width="0.5" />
              <rect x="-5.8" y="6" width="11.6" height="1.1" rx="0.55" fill="#fffdf2" opacity="0.6" />
              </g>
              </template>

              <!-- 配偶框（在本人左侧，从本人往左依次：正配、继配…；夫右妻左） -->
              <template v-for="(sp, si) in n.spouseNodes" :key="'sp' + sp.id">
                <rect :x="n.x - (si + 1) * NODE_W" :y="n.y" :width="NODE_W" :height="NODE_H" rx="4"
                  :fill="SPOUSE_NODE_COLORS.fill" :stroke="SPOUSE_NODE_COLORS.stroke" stroke-width="1.2" />
                <text :x="n.x - (si + 0.5) * NODE_W" :y="n.y + 26" text-anchor="middle"
                  font-family="Songti SC, SimSun, serif" fill="#8c5a3c" :font-size="sp.nameSize"
                  :textLength="sp.nameLen || undefined" :lengthAdjust="sp.nameLen ? 'spacingAndGlyphs' : undefined">
                  {{ sp.name }}
                </text>
                <text :x="n.x - (si + 0.5) * NODE_W" :y="n.y + 44" text-anchor="middle"
                  font-family="Songti SC, SimSun, serif" :fill="SPOUSE_NODE_COLORS.initial" :font-size="sp.typeSize"
                  :textLength="sp.typeLen || undefined" :lengthAdjust="sp.typeLen ? 'spacingAndGlyphs' : undefined">
                  {{ sp.typeText || sp.type }}
                </text>
                <!-- 有传记：金色卷轴标记（旋转90°，上半露于方框上沿；点击弹出传记） -->
                <template v-if="sp.has_bio">
                <g :transform="`translate(${n.x - si * NODE_W - 10} ${n.y}) rotate(90)`" class="bio-mark" @click.stop="openBioSpouse(sp)">
                <g opacity="0.20" fill="#5a4632">
                <rect x="-6.3" y="-8.3" width="14" height="3.6" rx="1.8" />
                <rect x="-7.3" y="-4.8" width="16" height="11" rx="1.5" />
                <rect x="-6.3" y="6.2" width="14" height="3.6" rx="1.8" />
                </g>
                <rect x="-7" y="-9" width="14" height="3.6" rx="1.8" fill="url(#bioGold)" stroke="#a8801a" stroke-width="0.5" />
                <rect x="-5.8" y="-8.5" width="11.6" height="1.1" rx="0.55" fill="#fffdf2" opacity="0.85" />
                <rect x="-8" y="-5.5" width="16" height="11" rx="1.5" fill="url(#bioPaper)" stroke="#b8901f" stroke-width="0.9" />
                <path d="M-5.2 -1.6 h10.4 M-5.2 1.9 h10.4" stroke="#cdb079" stroke-width="0.7" fill="none" />
                <rect x="-7" y="5.5" width="14" height="3.6" rx="1.8" fill="url(#bioGold)" stroke="#a8801a" stroke-width="0.5" />
                <rect x="-5.8" y="6" width="11.6" height="1.1" rx="0.55" fill="#fffdf2" opacity="0.6" />
                </g>
                </template>
              </template>
            </g>
          </g>
          <!-- 失考 / 無嗣 標注：節點框右側豎排文字（框底色仍按性別/生死） -->
          <g v-for="n in visibleAnnots" :key="'mk' + (n._uid || n.id)" class="annot-group"
             :data-mid="n.id" :data-copy="(n._adoptOut || n._adoptCopy) ? 1 : 0">
            <text v-for="(col, ci) in n._mkCols" :key="ci">
              <tspan v-for="(ch, li) in col" :key="li"
                :x="n.x + NODE_W + 10 + ci * 15" :y="n.y + 12 + li * 12"
                text-anchor="middle" font-size="11" :fill="n._mkColor || '#8c5a3c'">{{ ch }}</tspan>
            </text>
            <circle v-for="(d, di) in n._mkDots" :key="'md' + di"
                    :cx="n.x + NODE_W + 10 + (di - (n._mkDots.length - 1) / 2) * 8"
                    :cy="n.y + 12 + (n._mkCols && n._mkCols[0] ? n._mkCols[0].length : 0) * 12 + 3" r="2.6"
                    :fill="d.color" class="adopt-dot" :data-rel="d.key || null"><title>{{ d.title }}</title></circle>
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
        :open-profile="showMember"
        :refresh="refreshTree" />
    </div>

    <el-dialog v-model="dialogVisible" :title="current.name" width="480px">
      <div v-if="current.id" class="member-card">
        <div class="row"><span class="label">世代</span><span>第 {{ current.generation }} 世</span></div>
        <div class="row" v-if="current.rank"><span class="label">排行</span><span>{{ current.rank }}</span></div>
        <div class="row" v-if="current.zi || current.hao"><span class="label">字/号</span><span>{{ current.zi || '—' }} / {{ current.hao || '—' }}</span></div>
        <div class="row" v-if="current.spouses && current.spouses.length">
          <span class="label">配偶</span>
          <span><span v-for="(s, i) in current.spouses" :key="s.id">{{ s.name || (s.surname + '氏') }}（{{ spouseDisplayType(s, current.gender, '配') }}{{ spouseMaritalMark(s) ? '·' + spouseStatusLabel(s) : '' }}）<span v-if="i < current.spouses.length - 1">、</span></span></span>
        </div>
        <div class="row" v-if="current.biography"><span class="label">生平</span><span class="bio-text">{{ current.biography }}</span></div>
      </div>
      <template #footer>
        <el-button @click="dialogVisible = false">关闭</el-button>
        <el-button type="primary" @click="$router.push(`/member/${current.id}`)">查看详情</el-button>
      </template>
    </el-dialog>

    <!-- 传记弹窗（点击金色卷轴标记） -->
    <BiographyPopup ref="bioPopup" />

    <!-- 打印 / 导出：A3/A4 分页（瓦片）· 卷轴 · 索引页 -->
    <PrintExportDialog
      v-model="printDlgVisible"
      :svg-el="svg"
      :content-w="contentW"
      :content-h="contentH"
      :rows="printRows"
      :bounds="null"
      title="蘇式垂絲圖"
      :volume="printVolume"
      :theme="{ bg: '#ffffff', ink: '#3a2a18' }"
    />
  </div>
</template>

<script setup>
import { ref, reactive, computed, onMounted, nextTick, watch } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import api from '../api'
import MemberSearchLocate from '../components/MemberSearchLocate.vue'
import LineageFilterBar from '../components/LineageFilterBar.vue'
import BiographyPopup from '../components/BiographyPopup.vue'
import { exportHighResPng, exportVectorSvg, exportPrintPDF, exportInfiniteCanvasPdf, infiniteCanvasPdfMessage } from '../utils/treeExport'
import PrintExportDialog from '../components/PrintExportDialog.vue'
import { rowsFromNodes } from '../utils/printPaging'
import { viewRectFromPanZoom, filterVisible, filterVisibleEdges } from '../utils/treeViewport'
import { pathBounds } from '../utils/svgBounds'
import { branchCtx } from '../utils/branchContext'
import FontPicker from '../components/FontPicker.vue'
import { treeFontActive, treeFontStyle } from '../utils/treeFonts'
import { ArrowDown } from '@element-plus/icons-vue'
import { memberKnown, lostContactText, NO_HEIR_TRAD } from '../utils/memberFlags'
import { adoptInMark, hasZu, zuMark, adoptMarksOf, adoptHangSlots, adoptHangTarget } from '../utils/adoptInfo'
import { isRuzhui, isChuzhui, ruzhuiMark, chuzhuiMark, decorateRuzhuiHang } from '../utils/ruzhui'
import { withDirectAncestors, hasDirectAncestors } from '../utils/directAncestors'
import { groupChildrenByMother, motherGroupIndex, lineGroupRank, splitMotherGroups, planExtraLayers, extraMotherLinePlan, staggerSplitChildBars, isFosterLineGroup, linePortX, lineSplitActive, sortSpousesByOrder } from '../utils/spouseGroups'
import { spouseMaritalMark, spouseStatusLabel } from '../utils/spouseStatus'
import { sonInLawLabel, spouseDisplayType, spouseTypeText } from '../utils/sonInLaw'
import { lineageParentId } from '../utils/lineage'
import { compareSiblings } from '../utils/rank'
import QuickAddAround from '../components/QuickAddAround.vue'
import TreeColorLegend from '../components/TreeColorLegend.vue'
import { useQuickAddSetting } from '../utils/quickAdd'
import { canEdit } from '../utils/auth'
import { SPOUSE_NODE_COLORS, DEAD_MARK, nodeColors, isDeceased, deadBadgePos } from '../utils/treePalette'
import { loadTreeColorSettings } from '../utils/treeColorSettings'

const router = useRouter()

const members = ref([])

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
const branches = ref([])
const branchFilter = ref('all') // 'all' | 'unassigned' | 数字
const recordFilter = ref('all') // 'all' | '内纪' | '外纪'
const includeDaughters = ref(false)
const wrap = ref(null)
const svg = ref(null)
const zoom = ref(1)
const pan = reactive({ x: 40, y: 40 })
const svgW = ref(1400)
const svgH = ref(900)
const contentW = ref(1000)
const contentH = ref(800)
const dialogVisible = ref(false)
const current = reactive({})
const exporting = ref(false)

// ===== 分页打印（A3/A4 · 卷轴）=====
const printDlgVisible = ref(false)
const exportAll = ref(false) // 导出/分页打印期间临时全量渲染（关闭视口裁剪）
const printFullMode = ref(false) // 分页打印对话框打开期间保持全量（克隆 SVG/收集包围盒需全部节点）
watch(printDlgVisible, (open) => {
  if (!open && printFullMode.value) { printFullMode.value = false; exportAll.value = false }
})
const printRows = computed(() => {
  const items = layoutNodes.value || []
  const wj = items.filter(n => n.record_type === '外纪')
  const wjMin = wj.length ? Math.min(...wj.map(n => n.generation)) : 0
  return rowsFromNodes(items, {
    y: n => n.y,
    h: () => NODE_H,
    label: n => n.record_type === '外纪'
      ? `外纪${n.generation - wjMin + 1}世`
      : `第${n.generation}世${n.generation_word ? '（' + n.generation_word + '）' : ''}`
  })
})
const printVolume = computed(() => {
  const v = branchFilter.value
  if (v === 'unassigned') return '未分房'
  if (v !== 'all') {
    const b = branches.value.find(x => x.id === v)
    return b ? b.name : ''
  }
  if (branchCtx.current) {
    const b = branchCtx.branches.find(x => x.id === branchCtx.current) || branches.value.find(x => x.id === branchCtx.current)
    if (b) return b.name + (branchCtx.includeChildren ? '（含下级）' : '')
  }
  return '宗谱（全部）'
})
const waijiBoundaryY = ref(0)

// 佈局常量
const NODE_W = 92      // 節點框寬
const NODE_H = 58      // 節點框高
const V_GAP = 90       // 世代間垂直間距
const LEAF_SPACING = 200  // 每個葉子槽位橫向寬度
const TOP_MARGIN = 50
const SIDE_MARGIN = 60
const SIB_GAP = 0.7    // 兄弟子樹之間的槽位間隙（改前模型；今僅用於算「改前畫布寬」）
const WAIGI_GAP = 180  // 外纪/内纪分界間距（拉遠）

// ── 成員單元橫向間距（2026-12-22 屬主定：垂絲圖成員之間的左右間距減半；多配偶按「1 位配偶」口徑） ──
// 成員單元 = [左側配偶卡 ×N][本人框]；相鄰單元的淨空
//   = 左邊單元最右內容（本人框右沿 + 右側豎排標注）→ 右邊單元最左內容（最左配偶卡或本人框左沿）
// 改前：相鄰兄弟中心距 1.7 槽 = 340px（ownLeft/ownRight 各 0.5 槽 + SIB_GAP 0.7 槽），
//       上述淨空 = 248 - 92×配偶數（0 位 248、1 位 156、2 位 64、≥2 位 64 起飽和）
// 改後：0 位配偶淨空 78px（中心距 170，= 改前一半）；配偶 ≥1 位時淨空固定 32px（原「1 位配偶」口徑）。
//       配偶框往左疊、不會佔右側間距，所以多配偶不再遞減（改前 2 位僅 4px 偏擠）。
const UNIT_GAP_BASE = 78   // 0 位配偶時相鄰單元的淨空（改前 248）
const UNIT_GAP_SPOUSE = 32 // 配偶 ≥1 位時的固定淨空（= 改前 156 的一半，原 1 位配偶口徑）
const ROOT_GAP = 254       // 多根（互不相連的分枝）之間的橫向淨空（改前 508 → 減半）
const ANNOT_PAD = 10       // 右側豎排標注距本人框右沿（與標注繪製一致）
const ANNOT_COL_GAP = 15   // 右側豎排標注每列間距（與標注繪製一致）
const ANNOT_TAIL = 8       // 標注文字自身半寬 + 安全距（與標注繪製一致）

function spouseCountOf(node) { return node && node._spList ? node._spList.length : 0 }
// 成員單元的目標淨空（px）：0 位配偶 78；配偶 ≥1 位固定 32（不隨配偶數遞減）
function unitGapPx(spCount) { return spCount >= 1 ? UNIT_GAP_SPOUSE : UNIT_GAP_BASE }
// 框右側豎排標注（失考/無嗣/出繼…）佔的橫向寬度（px）
function annotWidthPx(node) {
  const cols = node && node._mkCols ? node._mkCols.length : 0
  return cols ? ANNOT_PAD + (cols - 1) * ANNOT_COL_GAP + ANNOT_TAIL : 0
}

// 卡片文字自适应：名字过长时先缩字号，仍超宽再用 textLength 压进框内（不改内容，只防压字/溢框）
function fitCardText(text, base = 15, maxW = NODE_W - 8) {
  const s = String(text == null ? '' : text)
  let em = 0
  for (const ch of s) {
    em += /[\u1100-\u115F\u2E80-\uA4CF\uAC00-\uD7A3\uF900-\uFAFF\uFE30-\uFE4F\uFF00-\uFF60\uFFE0-\uFFE6]/.test(ch) ? 1 : 0.58
  }
  if (!em) return { fontSize: base, textLength: 0 }
  const w = em * base
  if (w <= maxW) return { fontSize: base, textLength: 0 }
  const minFs = base * 0.72
  const fs = Math.max(minFs, base * maxW / w)
  return { fontSize: Math.round(fs * 10) / 10, textLength: em * fs > maxW + 0.01 ? maxW : 0 }
}

function sortSiblings(arr, father) {
  const mg = (m) => father
    ? motherGroupIndex(m, father, { spouses: father._spList || spouseList(father), allSpouses: father.spouses || [], infer: inferMother.value, ignoreLine: true })
    : 0
  const lg = (m) => father ? lineGroupRank(m, father) : 0
  arr.sort((a, b) => {
    // 兼祧两房：生父线（含未填归属的老数据）是主干，kids[0] 居右正在父节点下；嗣父线依次往左。
    const la = lg(a), lb = lg(b)
    if (la !== lb) return la - lb
    // 先按母亲分组（同父不同母的子女必须连续，连线才能分开且不交叉）。
    // 垂丝图「长子居右」：kids[0] 排最右；配偶框在父亲左侧（正配近、继配远），
    // 所以母亲组按正序排：正配组在右（靠近父/长子），继配组依次往左，与左侧端口顺序一致。
    const ga = mg(a), gb = mg(b)
    if (ga !== gb) return ga - gb
    // 统一口径 utils/rank.js：排行 → 出生日期（年龄）→ id
    return compareSiblings(a, b)
  })
}

// 女儿名下是否有配偶标了「入赘 / 女婿」（有则垂丝图也画她的配偶框；未标不画 = 改前口径）
function hasSonInLawTag(m) {
  return (m && Array.isArray(m.spouses)) ? m.spouses.some(s => !!sonInLawLabel(s)) : false
}

// 配偶列表：正配/继配，按「正配 → 继配 → …」排序（主图往左依次排开，不限 2 位）
function spouseList(m) {
  // 按婚次（第 1 任、第 2 任…）排序，每任单独一条卡；主图仍只画 正配/继配（老口径不变）
  const list = (m.spouses || []).filter(s => s.type === '正配' || s.type === '繼配' || s.type === '继配')
  return sortSpousesByOrder(list)
}

const hasAdoptMark = computed(() => (members.value || []).some(m => Array.isArray(m.adoptions) && m.adoptions.length > 0))

const visibleMembers = computed(() => {
  let list = members.value
  const v = branchFilter.value
  if (v === 'unassigned') list = list.filter(m => (m.branch_id || 0) === 0)
  else if (v !== 'all') list = list.filter(m => (m.branch_id || 0) === v)
  // 内纪/外纪筛选
  if (recordFilter.value !== 'all') list = list.filter(m => m.record_type === recordFilter.value)
  // 女兒默認不上主幹
  if (!includeDaughters.value) list = list.filter(m => m.gender !== 2)
  return list
})

/**
 * 核心：蘇式垂絲圖佈局（長子居右主幹）
 * 1. 建樹（father_id → children），兄弟按排行/年龄排序
 * 2. 長子（排行第一）居右，其豎線正對父節點；次子/三子/四子…依次往左排開
 * 3. 外纪在上、内纪在下，中间虚线分隔并拉远
 * 4. 連線：父底豎線 → 兄弟橫線 → 各子豎線
 */
const hasAncestors = computed(() => hasDirectAncestors(withDirectAncestors(members.value, visibleMembers.value, { ruzhuiHangOn: ruzhuiHangOn.value, dualHang: adoptionDualHangOn.value }))) // 本地房支筛选补的直系祖先链时界面注明
const tree = computed(() => {
  // 入赘挂岳父（显示层）：给推断到岳父的入赘者副本写 _ruzhui_father_id 与显示世代
  const withAnc = withDirectAncestors(members.value, visibleMembers.value, { ruzhuiHangOn: ruzhuiHangOn.value, dualHang: adoptionDualHangOn.value })
  const list = applyLineageFilter(ruzhuiHangOn.value ? decorateRuzhuiHang(withAnc, members.value, { mergeWife: true }) : withAnc)
  if (!list.length) return { layoutNodes: [], connections: [] }

  // 1. 建索引
  const byId = new Map()
  list.forEach(m => byId.set(m.id, {
    ...m,
    children: [],
    isDaughter: m.gender === 2,
    // 传统口径：女儿不画配偶框（只显示到本人）。例外：女儿配偶标了「入赘 / 女婿」时，
    // 按配偶流程把她的配偶框画出来（否则该标记在垂丝图里无处可挂）；未标 → 与改前完全一致。
    _spList: m.gender === 2 ? (hasSonInLawTag(m) ? spouseList(m) : []) : spouseList(m),
    _leftExt: 0.5, _rightExt: 0.5, _offset: 0, _absCenter: 0, _absCenterLegacy: 0
  }))

  // 2. 掛父子關係；找不到父的作為根
  const roots = []
  // 出繼/入繼/收養/兼祧：每個成員在樹上有 1~N 份同人節點（本人 + 出繼副本 + 兼祧其餘嗣父副本）；
  // 子嗣按 lineage_side 掛到父親對應的那一份（生父線 → 生父支那份；嗣父線 → 本人那份 = 主嗣父位），
  // 每個子嗣只掛一份（見 utils/adoptInfo 的 adoptHangSlots / adoptHangTarget）。
  const posOf = new Map()   // 成員 id → { self, bio }（bio = 獨立的生父支副本，沒有 = null）
  const holders = []        // 本人 + 各副本（都可能有子嗣：兄弟排序、連線都要遍歷）
  const pending = []        // { node, fatherId, rel }，第二遍按位掛
  byId.forEach(node => {
    if (node.clan_type === '出继外姓') node._outMark = '出继外姓'
    const bioId = lineageParentId(node) // 无生父时取生母（女性成员生女儿）
    const hang = adoptHangSlots(node, id => byId.has(id))
    // 配對顏色：同一條過繼關係兩側（出繼/入繼）同色
    const adoptMarks = adoptMarksOf(node)
    const inMark = () => adoptInMark(node, bioId > 0, { trad: true })
    const inFields = (p) => ({
      _inMark: inMark(),
      _inColor: p ? p.color : '',
      _adoptDots: adoptMarks.dots
    })
    // 该子女已按房落位（新数据）→ 房内按正常主线画，不再用旧「生父线/嗣父线」两线分层
    node._roomResolved = Number(node.lineage_adoption_id) > 0
    const pos = { self: node, bio: null, rooms: new Map() }
    posOf.set(node.id, pos)
    holders.push(node)
    hang.slots.forEach(s => {
      if (!adoptionDualHangOn.value && s.slot !== 'self') return // 过继双挂关：只挂主承嗣父一份
      if (s.slot === 'self') {
        if (s.point) Object.assign(node, inFields(s.point))
        else if (!hang.plan.primary && hasZu(node)) Object.assign(node, inFields(null), { _inMark: zuMark(node, { trad: true }), _inColor: adoptMarks.color })
        node._outMark = node._outMark || ''
        if (s.roomId > 0) pos.rooms.set(s.roomId, node)
        pending.push({ node, fatherId: s.fatherId, rel: s.rel, roomId: Number(node.lineage_adoption_id) || 0 })
      } else if (s.slot === 'bio') {
        const cp = {
          ...node, children: [], _outMark: '出繼', _inMark: '',
          _outColor: hang.plan.primary.color, _adoptOut: true,
          _adoptDots: adoptMarks.dots, _uid: node.id + '-out'
        }
        pos.bio = cp
        holders.push(cp)
        pending.push({ node: cp, fatherId: s.fatherId, rel: s.rel, roomId: Number(node.lineage_adoption_id) || 0 })
      } else {
        // 兼祧其餘每位本譜承嗣父：同人副本（自己的關係顏色，key 用 _uid 區分）
        const cp = {
          ...node, children: [], _outMark: '',
          _inMark: inMark(), _inColor: s.point.color, _adoptDots: adoptMarks.dots,
          _adoptCopy: true, _adoptTarget: s.fatherId, _uid: node.id + '-adopt-' + s.fatherId
        }
        if (s.roomId > 0) pos.rooms.set(s.roomId, cp)
        holders.push(cp)
        pending.push({ node: cp, fatherId: s.fatherId, rel: s.rel, roomId: Number(node.lineage_adoption_id) || 0 })
      }
    })
  })
  // 第二遍：掛到「父親對應的那一份」（指定了房號 → 該房副本；否則按老規則）
  pending.forEach(({ node, fatherId, rel, roomId }) => {
    const t = adoptHangTarget(fatherId, rel, posOf, byId, roomId)
    if (t && t !== node) {
      t.children.push(node)
      node._parentMid = t.id
    } else {
      node._parentMid = 0
      roots.push(node)
    }
  })

  // 3. 兄弟按長幼排序
  holders.forEach(node => sortSiblings(node.children, node))

  // 兜底：數據成環 / 父位異常導致沒掛上的那一份也別丟人 → 當根
  {
    const reach = new Set()
    const walk = (n) => { if (reach.has(n)) return; reach.add(n); (n.children || []).forEach(walk) }
    roots.forEach(walk)
    holders.forEach(n => { if (!reach.has(n)) { roots.push(n); walk(n) } })
  }
  roots.sort((a, b) => a.generation - b.generation || a.id - b.id)

  // 全部節點（含生父下的「出繼」副本），參與佈局與繪製
  const allNodes = []
  const collectAll = (n) => { allNodes.push(n); (n.children || []).forEach(collectAll) }
  roots.forEach(collectAll)

  // 女兒（若顯示）傳統上作為末端節點；但若她名下有子女（女儿生女儿 / 招赘续房），
  // 子女已按母亲（mother_id）挂在她名下，这里不再清空 children，避免整支消失。

  // 失考 / 無嗣 / 出繼·入繼 等「框右側豎排標注」文本，先算好列（佈局時要把標注寬度計入右延伸）
  function annotTextOf(n) {
    const noKids = !(n.children && n.children.length)
    if (n.lost_contact) return lostContactText(memberKnown(n), !noKids, false)
    if (n._outMark) return n._outMark
    if (n._inMark) return n._inMark
    if (isRuzhui(n)) return ruzhuiMark(n, { trad: true })
    if (isChuzhui(n)) return chuzhuiMark(n, { trad: true })
    if (n.no_heir && noKids) return NO_HEIR_TRAD
    return ''
  }
  function annotColorOf(n) {
    if (n.lost_contact) return ''
    if (n._adoptOut) return n._outColor || ''
    if (n._outMark) return ''
    if (n._inMark) return n._inColor || ''
    return ''
  }
  function annotDotsOf(n) {
    if (n.lost_contact) return []
    if (n._adoptOut || n._inMark) return n._adoptDots || []
    return []
  }
  function annotColsOf(txt) {
    // 每個短語一列，列內豎排；短語超過 6 字再折列
    const cols = []
    String(txt || '').split('，').forEach(ph => {
      const chars = Array.from(ph)
      for (let i = 0; i < chars.length; i += 6) cols.push(chars.slice(i, i + 6))
    })
    return cols
  }
  allNodes.forEach(n => {
    const txt = annotTextOf(n)
    n._mkCols = txt ? annotColsOf(txt) : null
    n._mkColor = txt ? annotColorOf(n) : ''
    n._mkDots = txt ? annotDotsOf(n) : []
  })

  // 4. 長子居右主幹佈局：自底向上算每個節點的子樹左右延伸（相對自身中心，即長子位置）
  //    兩種間距模型（都以「槽位」為單位，1 槽 = LEAF_SPACING px）：
  //      legacy  = 改前模型（配偶框在右，靠 SIB_GAP 的餘量容納配偶佔位）→ 只用來算「改前畫布寬」，
  //                保證畫布寬/打印分頁張數與改前一致；
  //      current = 現在模型（配偶框在左，左右延伸按實際內容算 = 配偶卡 + 本人框 + 右側標注，
  //                相鄰單元之間只留 unitGapPx() 的淨空）→ 成員之間的左右間距約改前一半。
  const MODELS = {
    legacy: {
      ownLeft: (n) => 0.5 + Math.max(0, spouseCountOf(n) - 2) * NODE_W / LEAF_SPACING,
      ownRight: () => 0.5,
      gap: () => SIB_GAP,
      rootGap: 2
    },
    current: {
      ownLeft: (n) => (NODE_W * (spouseCountOf(n) + 0.5)) / LEAF_SPACING,
      ownRight: (n) => (NODE_W / 2 + annotWidthPx(n)) / LEAF_SPACING,
      // 淨空按「右邊那個接觸單元」的配偶數算：配偶卡掛在本人左側，會伸進這段淨空
      gap: (n) => unitGapPx(spouseCountOf(n)) / LEAF_SPACING,
      rootGap: ROOT_GAP / LEAF_SPACING
    }
  }
  function layoutAll(model, centerField) {
    function layoutNode(node) {
      const kids = node.children
      const ownLeft = model.ownLeft(node)
      const ownRight = model.ownRight(node)
      // 子樹最左內容所在的「成員單元」（決定與左鄰兄弟之間要留多少淨空）
      node._leftUnit = node
      if (!kids.length) {
        node._leftExt = ownLeft
        node._rightExt = ownRight
        return
      }
      kids.forEach(layoutNode)
      // 長子（kids[0]）居右主幹：offset = 0，其豎線正對父節點
      kids[0]._offset = 0
      let leftEdge = kids[0]._leftExt
      let leftUnit = kids[0]._leftUnit
      const rightEdge = kids[0]._rightExt
      // 次子/三子/四子… 按排行依次往左排開：與右側兄弟子樹（最左那個接觸單元）之間留淨空
      for (let i = 1; i < kids.length; i++) {
        const k = kids[i]
        k._offset = -(leftEdge + model.gap(leftUnit) + k._rightExt)
        leftEdge = -k._offset + k._leftExt
        leftUnit = k._leftUnit
      }
      node._leftExt = Math.max(leftEdge, ownLeft)
      node._leftUnit = ownLeft >= leftEdge ? node : leftUnit
      node._rightExt = Math.max(rightEdge, ownRight)
    }
    // 5. 自頂向下累加絕對中心（多根橫向錯開）
    function assignAbs(node, absCenter) {
      node[centerField] = absCenter
      node.children.forEach(k => assignAbs(k, absCenter + k._offset))
    }
    let cursor = 0
    roots.forEach(r => {
      layoutNode(r)
      assignAbs(r, cursor + r._leftExt)
      cursor += (r._leftExt + r._rightExt) + model.rootGap
    })
  }
  layoutAll(MODELS.legacy, '_absCenterLegacy')
  layoutAll(MODELS.current, '_absCenter')

  // 6. 計算 x/y
  const minGen = Math.min(...list.map(m => m.generation))
  const layoutNodes = []
  allNodes.forEach(node => {
    const xCenter = node._absCenter * LEAF_SPACING + SIDE_MARGIN
    const x = xCenter - NODE_W / 2
    const y = TOP_MARGIN + (node.generation - minGen) * V_GAP
    const displayName = node.name || ((node.surname || '') + (node.given_name || ''))
    const nameFit = fitCardText(displayName, 15)
    const dead = isDeceased(node)
    const colors = nodeColors(node.gender, dead)
    layoutNodes.push({
      ...node,
      _src: node,   // 佈局節點 ← 原樹節點（兼祧多副本同 id，連線按對象身份對應）
      x,
      y,
      dead,
      nodeFill: colors.fill,
      nodeStroke: colors.stroke,
      subAnnot: false, // 副標題為失考/無嗣標注（框右側豎排文字）
      displayName,
      nameSize: nameFit.fontSize,
      nameLen: nameFit.textLength || null,
      subLabel: node.isDaughter
        ? (node.married_out ? `適${node.married_out}` : '女')
        : `第${node.generation}世`,
      spouseNodes: (node._spList || []).map(s => {
        const spName = s.name || (s.surname ? s.surname + '氏' : s.type)
        const fit = fitCardText(spName, 14)
        // 名分 + 括注：女儿配偶写 入赘/女婿（未标=女婿）+（卒）；男性配偶写 正配/继配/侧室
        const typeText = spouseTypeText(s, '配', node.gender)
        const typeFit = fitCardText(typeText, 11)
        return {
          id: s.id,
          name: spName,
          type: spouseDisplayType(s, node.gender, '配'),
          typeText,
          maritalLabel: spouseStatusLabel(s),
          has_bio: !!s.has_bio,
          nameSize: fit.fontSize,
          nameLen: fit.textLength || null,
          typeSize: typeFit.fontSize,
          typeLen: typeFit.textLength || null
        }
      })
    })
  })

  // 7. 失考 / 无嗣标注（框右側豎排文字），需为标注预留纵向空间
  //    列已在佈局前算好（_mkCols，佈局時要把它計入右延伸），這裡只打標記
  layoutNodes.forEach(n => {
    if (!n._mkCols || !n._mkCols.length) return
    n.subAnnot = true
    // 圆点坐标在模板里按最终 n.x/n.y 现算（后面还有整体水平居中，提前存 x 会错位）
  })
  // 8. 外纪/内纪分离：外纪在上、内纪在下，重编号外纪，中间拉远
  const hasWaiji = layoutNodes.some(n => n.record_type === '外纪')
  const hasNeiji = layoutNodes.some(n => n.record_type === '内纪')
  if (hasWaiji && hasNeiji) {
    const waijiNodes = layoutNodes.filter(n => n.record_type === '外纪')
    const waijiMinGen = Math.min(...waijiNodes.map(n => n.generation))
    waijiNodes.forEach(n => {
      const wjNum = n.generation - waijiMinGen + 1  // 最早的先祖 = 外纪1世
      n.subLabel = `外纪${wjNum}世`
    })
    const waijiBottom = Math.max(...waijiNodes.map(n => n.y + NODE_H))
    const neijiTop = Math.min(...layoutNodes.filter(n => n.record_type !== '外纪').map(n => n.y))
    const overlap = waijiBottom - neijiTop
    const totalGap = Math.max(WAIGI_GAP, overlap * 2 + WAIGI_GAP)
    waijiBoundaryY.value = waijiBottom + totalGap / 2
    layoutNodes.forEach(n => {
      if (n.record_type !== '外纪') n.y += totalGap
    })
  } else {
    waijiBoundaryY.value = 0
  }

  // 8. 整體水平居中
  //    配偶框在本人左側：實際內容左界 = 本人框 x - 配偶數×NODE_W，右界 = 本人框右沿 + 右側標注列；
  //    畫布寬取「改後實際內容寬」與「改前（legacy 間距模型）畫布寬」的較大者：
  //    保證不溢出畫布，同時老數據的畫布寬/分頁張數與改前一致（內容變窄後在畫布內居中）。
  if (layoutNodes.length) {
    const newMinX = Math.min(...layoutNodes.map(n => n.x - (n.spouseNodes ? n.spouseNodes.length : 0) * NODE_W))
    const newMaxX = Math.max(...layoutNodes.map(n => n.x + NODE_W + annotWidthPx(n)))
    const contentTreeW = newMaxX - newMinX
    const wrapW = wrap.value ? wrap.value.clientWidth : 0
    // 某個間距模型下的畫布寬（像素）：實際內容寬 與 「配偶在右」寬 的較大者
    const canvasWidthOf = (centerField) => {
      let cMin = Infinity, cMax = -Infinity, legacyMin = Infinity, legacyMax = -Infinity
      allNodes.forEach(node => {
        if (!Number.isFinite(node[centerField])) return
        const x = node[centerField] * LEAF_SPACING + SIDE_MARGIN - NODE_W / 2
        const sp = spouseCountOf(node)
        cMin = Math.min(cMin, x - sp * NODE_W)
        cMax = Math.max(cMax, x + NODE_W + annotWidthPx(node))
        legacyMin = Math.min(legacyMin, x)
        legacyMax = Math.max(legacyMax, x + NODE_W * (1 + sp))
      })
      const treeW = Math.max(cMax - cMin, legacyMax - legacyMin)
      return Math.max(treeW + SIDE_MARGIN * 2, wrapW, 1000)
    }
    const canvasW = Math.max(canvasWidthOf('_absCenter'), canvasWidthOf('_absCenterLegacy'))
    contentW.value = canvasW
    const offset = (canvasW - contentTreeW) / 2 - newMinX
    layoutNodes.forEach(n => { n.x += offset })
  }

  // 8.5 已逝「卒」标位置：所有坐标调整（外纪位移/水平居中）之后按最终 x/y 计算
  layoutNodes.forEach(n => { n.deadBadge = deadBadgePos(n.x, n.y, NODE_W, NODE_H) })

  // 9. 垂絲連線
  //    按母亲分组：正配组（与无母直连组合并）走老画法；继配/侧室组在更高一层各画一条独立横线，
  //    竖线从该配偶名下引下来（2026-12-21 属主定）。
  const connections = []
  const byIdList = {}
  const bySrc = new Map()   // 原樹節點 → 佈局節點（同 id 多副本時按對象身份精確對應）
  layoutNodes.forEach(n => {
    (byIdList[n.id] = byIdList[n.id] || []).push(n)
    if (n._src) bySrc.set(n._src, n)
  })
  const pick = (parent, id) => {
    const cands = byIdList[id]
    if (!cands || !cands.length) return null
    // 按對象身份優先：兼祧多副本同 id，靠坐標最近會挑錯連線
    if (parent) {
      const self = cands.find(c => c._src === parent)
      if (self) return self
    }
    if (cands.length === 1) return cands[0]
    // parent 是 byId 樹節點（還沒坐標）：兼祧分線啟用時用 children 數組引用區分「本人」與「出繼副本」
    // （老數據沒有歸屬 → 保持改前外觀，不啟用這一步）
    if (parent && !Number.isFinite(parent.x) && lineSplitActive(parent.children || [], parent)) {
      const self = cands.find(c => c.children === parent.children)
      if (self) return self
    }
    let best = cands[0], bd = Infinity
    for (const c of cands) {
      const d = Math.abs(c.x - parent.x) + Math.abs(c.y - parent.y)
      if (d < bd) { bd = d; best = c }
    }
    return best
  }
  holders.forEach(node => {   // 本人 + 各副本都可能带子嗣（兼祧按线分挂）
    const kids = node.children
    if (!kids.length) return
    const f = bySrc.get(node) || pick(node, node.id)
    if (!f) return
    const fx = f.x + NODE_W / 2
    const fyBottom = f.y + NODE_H
    const allKids = kids.map(k => ({ k, kn: bySrc.get(k) || pick(f, k.id) || layoutNodes.find(n => n.id === k.id) })).filter(x => x.kn)
    if (!allKids.length) return
    const kidNodes = allKids.map(x => x.kn)

    const spList = node._spList || spouseList(node)
    const rawGroups = groupChildrenByMother(kids, node, {
      spouses: spList, allSpouses: node.spouses || [], infer: inferMother.value
    })
    const groups = rawGroups.map(g => ({
      si: g.si,
      line: g.line,
      sp: g.spouse,
      kids: g.children.map(c => ({ k: c, kn: bySrc.get(c) || pick(f, c.id) || layoutNodes.find(n => n.id === c.id) })).filter(x => x.kn)
    })).filter(g => g.kids.length)

    // 现状（无母亲信息）：完全沿用旧画法
    if (groups.length === 1 && groups[0].si < 0) {
      if (kids.length === 1) {
        connections.push({ d: `M${fx} ${fyBottom} L${fx} ${kidNodes[0].y}` })
      } else {
        const minChildY = Math.min(...kidNodes.map(kn => kn.y))
        const midY = (fyBottom + minChildY) / 2
        const childXs = kidNodes.map(kn => kn.x + NODE_W / 2)
        const minX = Math.min(...childXs), maxX = Math.max(...childXs)
        connections.push({ d: `M${fx} ${fyBottom} L${fx} ${midY}` })
        connections.push({ d: `M${minX} ${midY} L${maxX} ${midY}` })
        kidNodes.forEach(kn => {
          const cx = kn.x + NODE_W / 2
          connections.push({ d: `M${cx} ${midY} L${cx} ${kn.y}` })
        })
      }
      return
    }

    // 正配组（与无母直连组合并）走老画法；继配/侧室组在更高一层另画独立横线
    const baseMidY = (fyBottom + Math.min(...allKids.map(x => x.kn.y))) / 2
    const drawOldBar = (list, midY = baseMidY) => {
      if (!list.length) return
      const xs = list.map(x => x.kn.x + NODE_W / 2)
      if (list.length === 1 && Math.abs(xs[0] - fx) < 0.5) {
        connections.push({ d: `M${fx} ${fyBottom} L${fx} ${list[0].kn.y}` })
        return
      }
      const minX = Math.min(...xs), maxX = Math.max(...xs)
      connections.push({ d: `M${fx} ${fyBottom} L${fx} ${midY}` })
      connections.push({ d: `M${Math.min(minX, fx)} ${midY} L${Math.max(maxX, fx)} ${midY}` })
      list.forEach(({ kn }) => {
        const cx = kn.x + NODE_W / 2
        connections.push({ d: `M${cx} ${midY} L${cx} ${kn.y}` })
      })
    }
    const { base, extras } = splitMotherGroups(groups)
    const baseKids = base.flatMap(g => g.kids)
    const baseX = baseKids.length ? fx : null
    const extraInfos = extras.map(g => {
      // 继配/侧室端口：从左侧配偶卡片名下引出（卡片 x = f.x-(si+1)*NODE_W，中心 = f.x-(si+0.5)*NODE_W）；
      // 嗣父线（无配偶端口时）从父亲中心偏向子女一侧另起竖线；生父线走原来的父单元中心
      const px = (isFosterLineGroup(g) && g.si < 0) ? linePortX(g.kids.map(c => c.kn.x + NODE_W / 2), fx) : f.x - (g.si + 0.5) * NODE_W
      return {
        g,
        port: { x: px, y: fyBottom },
        kids: g.kids,
        xs: g.kids.map(c => c.kn.x + NODE_W / 2)
      }
    })
    const topY = Math.max(fyBottom, ...extraInfos.map(i => i.port.y)) + 2
    const childBarY = Math.min(baseMidY + 4, Math.min(...allKids.map(x => x.kn.y)) - 2)
    const layerPlan = extraInfos.length ? planExtraLayers(extraInfos.length, baseMidY, topY) : { ys: [] }
    let plans = null
    if (extraInfos.length) {
      if (layerPlan && childBarY > baseMidY + 0.5) {
        plans = []
        let allOk = true
        extraInfos.forEach((info, i) => {
          const p = extraMotherLinePlan({
            portX: info.port.x, kidXs: info.xs,
            baseX, yH: layerPlan.ys[i], baseY: baseMidY, childBarY
          })
          if (!p.ok) allOk = false
          plans.push(p)
        })
        if (!allOk) plans = null
        if (plans && !staggerSplitChildBars(plans, {
          baseY: baseMidY, minChildEnd: Math.min(...allKids.map(x => x.kn.y)),
          startOffset: 4, gap: 3, minMargin: 1.5
        })) plans = null
      }
      if (!plans) {
        console.warn('[世系圖] 多配偶连线空间不足，回退父亲单线', node.id, extraInfos.length)
        drawOldBar(allKids)
        return
      }
    }
    drawOldBar(baseKids)
    if (extraInfos.length) {
      extraInfos.forEach((info, i) => {
        const p = plans[i]
        connections.push({ d: `M${info.port.x} ${info.port.y} L${info.port.x} ${p.y}` })
        connections.push({ d: `M${p.x1} ${p.y} L${p.x2} ${p.y}` })
        if (p.mode === 'bar') {
          info.kids.forEach(({ kn }) => {
            const cx = kn.x + NODE_W / 2
            connections.push({ d: `M${cx} ${p.y} L${cx} ${kn.y}` })
          })
        } else {
          connections.push({ d: `M${p.dropX} ${p.y} L${p.dropX} ${p.childBarY}` })
          connections.push({ d: `M${p.barX1} ${p.childBarY} L${p.barX2} ${p.childBarY}` })
          info.kids.forEach(({ kn }) => {
            const cx = kn.x + NODE_W / 2
            connections.push({ d: `M${cx} ${p.childBarY} L${cx} ${kn.y}` })
          })
        }
      })
    }
  })

  const maxY = Math.max(...layoutNodes.map(n => n.y + NODE_H), 0) + 80
  contentH.value = Math.max(maxY, 700)

  // 實際內容包圍盒（不含畫布左右留白）：畫布寬為「改前寬度」保底，內容變窄後靠它做初次適配
  let box = null
  if (layoutNodes.length) {
    let bx1 = Infinity, bx2 = -Infinity, by1 = Infinity, by2 = -Infinity
    layoutNodes.forEach(n => {
      const sp = n.spouseNodes ? n.spouseNodes.length : 0
      const tail = (n._mkCols && n._mkCols.length) ? 12 + Math.max(...n._mkCols.map(c => c.length)) * 12 : 0
      bx1 = Math.min(bx1, n.x - sp * NODE_W)
      bx2 = Math.max(bx2, n.x + NODE_W + annotWidthPx(n))
      by1 = Math.min(by1, n.y)
      by2 = Math.max(by2, n.y + NODE_H, n.y + tail)
    })
    box = { x: bx1, y: by1, w: bx2 - bx1, h: by2 - by1 }
  }

  return { layoutNodes, connections, box }
})

const layoutNodes = computed(() => tree.value.layoutNodes)
const contentBox = computed(() => tree.value.box || null)
const annotNodes = computed(() => layoutNodes.value.filter(n => n.subAnnot))
const connections = computed(() => tree.value.connections)

// ===== 视野内渲染（虚拟化，与宝塔式/垂吊同一套 viewRect 口径）=====
// 1800 人时垂丝图整树挂 DOM 是几万 SVG 节点；只渲染视野+四周留白内的
// 节点（含左侧配偶框/右侧标注延伸）/连线/标注。导出与分页打印 exportAll 全量。
const viewRect = computed(() => viewRectFromPanZoom({
  panX: pan.x, panY: pan.y, zoom: zoom.value, viewW: svgW.value || 1400, viewH: svgH.value || 900
}))
const visibleNodes = computed(() => filterVisible(layoutNodes.value, viewRect.value, (n) => ({
  x0: n.x - (n.spouseNodes ? n.spouseNodes.length : 0) * NODE_W - 12,
  x1: n.x + NODE_W + (n._mkCols && n._mkCols.length ? n._mkCols.length * 15 + 20 : 12),
  y0: n.y - 12,
  y1: n.y + NODE_H + 12
}), exportAll.value))
const connectionBoxes = computed(() => connections.value.map((c) => pathBounds(c.d)))
const visibleConnections = computed(() =>
  filterVisibleEdges(connections.value, connectionBoxes.value, viewRect.value, exportAll.value))
const visibleAnnots = computed(() => filterVisible(annotNodes.value, viewRect.value, (n) => {
  const cols = (n._mkCols && n._mkCols.length) || 1
  const rows = (n._mkCols && n._mkCols[0] ? n._mkCols[0].length : 0) + 1
  return { x0: n.x + NODE_W, x1: n.x + NODE_W + 10 + cols * 15 + 10, y0: n.y - 4, y1: n.y + 12 + rows * 12 + 8 }
}, exportAll.value))

// ===== 方位快捷添加（公共组件 QuickAddAround + utils/quickAdd，与宝塔式同一套） =====
const quickSetting = useQuickAddSetting()
const { enabled: quickAddEnabled, settings: quickSettings } = quickSetting
const quickRef = ref(null)
const quickMode = computed(() => quickAddEnabled.value && canEdit())

const selectedLayoutNode = computed(() => {
  const q = quickRef.value
  if (!q || !q.active || !q.selectedId) return null
  const list = layoutNodes.value || []
  if (q.selectedKey) {
    const hit = list.find(n => String(n._uid || n.id) === String(q.selectedKey))
    if (hit) return hit
  }
  return list.find(n => Number(n.id) === Number(q.selectedId)) || null
})
// 垂丝图「长子居右」只是子嗣排序，按钮方位语义不变（上父/左兄妹/右配偶/下子女）；
// 本图配偶框在本人左侧（从本人往左排），所以单元左界要减去配偶卡宽度，右界加右侧标注宽。
const quickAnchor = computed(() => {
  const n = selectedLayoutNode.value
  if (!n) return null
  const z = zoom.value || 1
  const spCount = (n.spouseNodes || []).length
  const annotW = n._mkCols && n._mkCols.length ? n._mkCols.length * 15 + 14 : 0
  return {
    card: { x: pan.x + n.x * z, y: pan.y + n.y * z, w: NODE_W * z, h: NODE_H * z },
    unitLeft: pan.x + (n.x - spCount * NODE_W) * z,
    unitRight: pan.x + (n.x + NODE_W + annotW) * z,
    bounds: { w: svgW.value || 1400, h: svgH.value || 900 }
  }
})

function isQuickSelected(n) {
  return !!quickRef.value && quickRef.value.isSelected(n.id)
}
function onCanvasClick() {
  if (quickRef.value) quickRef.value.onCanvasClick()
}
function onNodeClick(n) {
  if (!quickMode.value) { showMember(n); return }
  if (quickRef.value) quickRef.value.onNodeClick(Number(n.id) || 0, String(n._uid || n.id))
}
// 局部刷新：只重新拉成员/配偶数据，保留当前缩放与平移（不 fitToView 重置视图）
async function refreshTree() {
  const { data } = await api.get('/members/with-spouses', { params: { include_ancestors: 1 } })
  members.value = data || []
  await nextTick()
}

async function load() {
  const { data } = await api.get('/members/with-spouses', { params: { include_ancestors: 1 } })
  members.value = data || []
  try {
    const { data: brData } = await api.get('/branches')
    branches.value = brData || []
  } catch (e) { /* ignore */ }
  try {
    const st = await quickSetting.load()
    inferMother.value = !!(st && st.mother_default)
    ruzhuiHangOn.value = !st || st.ruzhui_hang_father_in_law !== false
    adoptionDualHangOn.value = !st || st.adoption_dual_hang !== false
  } catch (e) { /* ignore */ }
  await nextTick()
  fitToView()
}

function onLayoutChange() {
  if (quickRef.value) quickRef.value.clearSelection()
  clearLock()
  nextTick(fitToView)
}

function showMember(n) {
  Object.assign(current, n)
  dialogVisible.value = true
}

// 搜索定位：候选下拉点选（或唯一候选回车/定位）才进来，同名不再取第一个乱选
function locateMember(target) {
  if (document.activeElement && document.activeElement.blur) document.activeElement.blur()
  if (!target) return
  const node = (layoutNodes.value.find(n => n.id === target.id && !n._adoptOut && !n._adoptCopy) || layoutNodes.value.find(n => n.id === target.id))
  if (node) centerOnPoint(node.x + NODE_W / 2, node.y + NODE_H / 2)
  else ElMessage.warning('该成员在当前筛选下未显示，无法定位')
}

let lockPoint = null
function centerOnPoint(cx, cy, targetZoom = 2) {
  const vw = wrap.value?.clientWidth || svgW.value || 1
  const vh = wrap.value?.clientHeight || svgH.value || 1
  svgW.value = vw; svgH.value = vh
  zoom.value = targetZoom
  pan.x = vw / 2 - cx * targetZoom
  pan.y = vh / 2 - cy * targetZoom
  lockPoint = { cx, cy, zoom: targetZoom }
}
function clearLock() { lockPoint = null }

// 缩放按钮：以可视区中心为焦点（与滚轮的「以鼠标为中心」同口径）
function zoomAtViewCenter(factor) {
  clearLock()
  const vw = (wrap.value && wrap.value.clientWidth) || 1
  const vh = (wrap.value && wrap.value.clientHeight) || 1
  const cx = vw / 2, cy = vh / 2
  const nz = Math.min(Math.max(zoom.value * factor, 0.1), 3)
  const ratio = nz / zoom.value
  pan.x = cx - (cx - pan.x) * ratio
  pan.y = cy - (cy - pan.y) * ratio
  zoom.value = nz
}
function zoomIn() { zoomAtViewCenter(1.2) }
function zoomOut() { zoomAtViewCenter(1 / 1.2) }
function resetView() { clearLock(); fitToView() }

function fitToView() {
  if (!wrap.value) return
  const vw = wrap.value.clientWidth || 1
  const vh = wrap.value.clientHeight || 1
  svgW.value = vw
  svgH.value = vh
  const pad = 24
  // 初次適配按「實際內容包圍盒」而不是畫布：成員間距減半後畫布寬仍保持改前（打印分頁張數不變），
  // 若按畫布適配，內容變窄會讓樹看起來無故變小。
  const box = contentBox.value
  const bw = box && box.w > 0 ? box.w : (contentW.value || 1)
  const bh = box && box.h > 0 ? box.h : (contentH.value || 1)
  const bx = box ? box.x : 0
  const by = box ? box.y : 0
  const scale = Math.min((vw - pad * 2) / bw, (vh - pad * 2) / bh)
  zoom.value = Math.min(Math.max(scale, 0.1), 3)
  pan.x = vw / 2 - (bx + bw / 2) * zoom.value
  pan.y = vh / 2 - (by + bh / 2) * zoom.value
}

function onWheel(e) {
  clearLock()
  const rect = wrap.value.getBoundingClientRect()
  const sx = e.clientX - rect.left
  const sy = e.clientY - rect.top
  const newZoom = Math.min(Math.max(zoom.value * (e.deltaY > 0 ? 0.9 : 1.1), 0.1), 3)
  const ratio = newZoom / zoom.value
  pan.x = sx - (sx - pan.x) * ratio
  pan.y = sy - (sy - pan.y) * ratio
  zoom.value = newZoom
}

// 多點觸控：單指拖拽、雙指縮放
let activePointers = new Map()
let dragDist = 0
let startPanX = 0, startPanY = 0
let pinchDist = 0
let pinchStartZoom = 1
let multiTouch = false
let suppressClick = false
// 一次手势会同时触发「pointerup 派发的合成 click」和「浏览器原生 click」；
// 方位快捷添加要区分「第一次点选中 / 第二次点打开资料」，必须保证一次手势只处理一次点击。
let suppressNextNativeClick = false

function onPointerDown(e) {
  clearLock()
  suppressNextNativeClick = false
  activePointers.set(e.pointerId, { sx: e.clientX, sy: e.clientY, cx: e.clientX, cy: e.clientY })
  if (activePointers.size >= 2) multiTouch = true
  if (activePointers.size === 1) {
    suppressClick = false
    dragDist = 0
    startPanX = pan.x
    startPanY = pan.y
  }
  if (activePointers.size === 2) {
    const pts = [...activePointers.values()]
    pinchDist = Math.hypot(pts[1].sx - pts[0].sx, pts[1].sy - pts[0].sy)
    pinchStartZoom = zoom.value
  }
  e.target.setPointerCapture(e.pointerId)
}

function onPointerMove(e) {
  if (!activePointers.has(e.pointerId)) return
  const entry = activePointers.get(e.pointerId)
  entry.cx = e.clientX
  entry.cy = e.clientY
  const pts = [...activePointers.values()]
  if (activePointers.size >= 2) {
    const d = Math.hypot(pts[1].cx - pts[0].cx, pts[1].cy - pts[0].cy)
    const midX = (pts[0].cx + pts[1].cx) / 2
    const midY = (pts[0].cy + pts[1].cy) / 2
    const scale = pinchDist > 0 ? d / pinchDist : 1
    const newZoom = Math.min(Math.max(pinchStartZoom * scale, 0.1), 3)
    const ratio = newZoom / zoom.value
    pan.x = midX - (midX - pan.x) * ratio
    pan.y = midY - (midY - pan.y) * ratio
    zoom.value = newZoom
    dragDist = 999
  } else if (activePointers.size === 1) {
    const p = pts[0]
    const dx = p.cx - p.sx
    const dy = p.cy - p.sy
    dragDist = Math.sqrt(dx * dx + dy * dy)
    pan.x = startPanX + dx
    pan.y = startPanY + dy
  }
}

function onPointerUp(e) {
  const wasSize = activePointers.size
  const dragged = dragDist >= 3
  activePointers.delete(e.pointerId)
  if (dragged) suppressClick = true
  if (wasSize === 1 && dragDist < 3 && !multiTouch) {
    const el = document.elementFromPoint(e.clientX, e.clientY)
    if (el) {
      const ev = new MouseEvent('click', { bubbles: true, clientX: e.clientX, clientY: e.clientY })
      ev.__treeSyntheticClick = true
      suppressNextNativeClick = true
      setTimeout(() => { suppressNextNativeClick = false }, 200)
      el.dispatchEvent(ev)
    }
  }
  if (activePointers.size === 0) {
    dragDist = 0
    multiTouch = false
  } else if (activePointers.size === 1) {
    const p = [...activePointers.values()][0]
    dragDist = 0
    startPanX = pan.x
    startPanY = pan.y
    const key = [...activePointers.keys()][0]
    activePointers.set(key, { sx: p.cx, sy: p.cy, cx: p.cx, cy: p.cy })
  }
}

function onCaptureClick(e) {
  if (e && e.__treeSyntheticClick) return
  if (suppressClick) {
    e.stopPropagation()
    e.preventDefault()
    suppressClick = false
    return
  }
  if (suppressNextNativeClick) {
    suppressNextNativeClick = false
    e.stopPropagation()
    e.preventDefault()
  }
}

// 实际落盘的 DPI = 导出像素宽 ÷ 内容宽 × 96（大树会被 MAX_CANVAS_PX=14000 上限自动降倍率）
function pngActualDpi(r) {
  return Math.round(r.width / contentW.value * 96)
}

// 导出分档：PNG 高清、矢量 SVG（可选内嵌字体）、打印 PDF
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
      const r = await exportHighResPng(svg.value, contentW.value, contentH.value, '蘇式垂絲圖-300dpi.png', '#f8f4e8', null, undefined, { treeFont: true })
      const dpi = pngActualDpi(r)
      ElMessage.success(`已导出 PNG 高清 300DPI（${r.width}×${r.height}px，实际 ≈ ${dpi} DPI${dpi < 294 ? '，受 14000px 上限限制已自动降倍率' : ''}）`)
    } else if (cmd === 'svg' || cmd === 'svgFont') {
      const r = await exportVectorSvg(svg.value, contentW.value, contentH.value,
        `蘇式垂絲圖${cmd === 'svgFont' ? '-内嵌字体' : ''}.svg`, null, { withFont: cmd === 'svgFont', treeFont: true })
      const kb = Math.max(1, Math.round(r.size / 1024))
      if (cmd === 'svgFont') {
        const f = r.font || {}
        ElMessage.success(`已导出 SVG（内嵌字体 · 子集 ${f.chars || 0} 字 · ${kb}KB${f.missing ? ' · ' + f.missing + ' 字缺字形' : ''}）`)
      } else {
        ElMessage.success(`已导出 SVG（矢量图 · ${kb}KB）`)
      }
    } else if (cmd === 'pdf') {
      await exportPrintPDF(svg.value, contentW.value, contentH.value, '蘇式垂絲圖.pdf', '#f8f4e8', null, { treeFont: true })
      ElMessage.success('已打开打印视图（在打印对话框选择「另存为 PDF」）')
    } else if (cmd === 'canvasPdf') {
      const r = await exportInfiniteCanvasPdf(svg.value, contentW.value, contentH.value, '蘇式垂絲圖-无限画布.pdf', '#f8f4e8', null, { treeFont: true })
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

function updateSvgSize() {
  if (lockPoint) centerOnPoint(lockPoint.cx, lockPoint.cy, lockPoint.zoom)
  else fitToView()
}

onMounted(() => {
  // 节点配色（settings.tree_male_color / tree_female_color；响应式，拿到后自动重绘）
  loadTreeColorSettings()
  load()
  const el = wrap.value
  el.addEventListener('pointermove', onPointerMove)
  el.addEventListener('pointerup', onPointerUp)
  el.addEventListener('pointerleave', onPointerUp)
  el.addEventListener('click', onCaptureClick, true)
  window.addEventListener('resize', updateSvgSize)
  updateSvgSize()
})

// 传记弹窗：点击世系图上的金色卷轴标记
const bioPopup = ref(null)
function openBio(n) {
  if (bioPopup.value) bioPopup.value.open({ member_id: n.id, name: n.displayName || n.name || '' })
}
function openBioSpouse(s) {
  if (bioPopup.value) bioPopup.value.open({ spouse_id: s.id, name: s.name || '' })
}
</script>

<style scoped>
/* 树图字体选择：作用到本视图 SVG 里的文字（CSS 规则优先于 <text> 的 font-family 表现属性） */
svg.tf-on text, svg.tf-on tspan { font-family: var(--tree-font); }
.susi-tree { display: flex; flex-direction: column; height: 100%; }
.toolbar { display: flex; gap: 8px; align-items: center; margin-bottom: 12px; flex-wrap: wrap; }
.title { font-size: 18px; margin-right: 16px; font-family: "Songti SC", "SimSun", serif; color: #3a2a18; }
.hint { margin-left: auto; color: #8c5a3c; font-size: 12px; }
@media (max-width: 767px) { .hint { display: none; } }
.canvas-wrap { position: relative; flex: 1; overflow: hidden; border: 1px solid var(--border); border-radius: 4px; cursor: grab; touch-action: none; user-select: none; background: #f8f4e8; }
.susi-svg { display: block; }
.s-node { cursor: pointer; }
.s-node:hover rect { filter: brightness(0.97); }
.member-card .row { display: flex; margin-bottom: 8px; }
.member-card .label { width: 70px; color: #8c5a3c; flex-shrink: 0; }
.member-card .bio-text { white-space: pre-wrap; word-break: break-word; min-width: 0; }
.bio-mark { cursor: pointer; }
.bio-mark:hover rect { filter: brightness(1.08); }
.adopt-dot { stroke: #fffdf6; stroke-width: 0.8; }
.quick-selected-ring { pointer-events: none; }
.adopt-legend { font-size: 12px; color: #8a7f6d; white-space: nowrap; margin-left: 4px; }
</style>
