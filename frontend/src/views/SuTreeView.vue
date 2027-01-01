<template>
  <div class="su-tree">
    <div class="toolbar">
      <el-tag v-if="hasAncestors" size="small" effect="plain" type="info">含直系祖先链（单线到始祖）</el-tag>
      <span class="serif title">蘇式垂吊圖</span>
      <MemberSearchLocate :members="visibleMembers" :all-members="members" :branches="branches" width="200px" @select="locateMember" />
      <el-button @click="zoomIn">放大</el-button>
      <el-button @click="zoomOut">缩小</el-button>
      <el-button @click="resetView">重置</el-button>
      <el-select v-model="branchFilter" size="small" style="width:120px" @change="onBranchChange">
        <el-option label="全部" value="all" />
        <el-option label="未分房" value="unassigned" />
        <el-option v-for="b in branches" :key="b.id" :label="b.name" :value="b.id" />
      </el-select>
      <el-select v-model="exportMode" size="small" style="width:120px">
        <el-option label="导出全部" value="all" />
        <el-option label="仅内纪" value="neiji" />
        <el-option label="仅外纪" value="waiji" />
      </el-select>
      <FontPicker />
      <el-dropdown size="small" trigger="click" @command="doExport">
        <el-button size="small" :loading="suExporting">导出<el-icon class="el-icon--right"><arrow-down /></el-icon></el-button>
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
      <span class="hint">垂珠吊线 · 父子竖线、兄弟横线 · 滚轮/双指缩放 · 拖拽平移 · 点击看详情</span>
      <span v-if="hasAdoptMark" class="adopt-legend" title="出继/入继、嗣孙文字与圆点颜色相同 = 同一次过继；兼祧在生父与每位嗣父下各挂一份，多条关系各用不同颜色">同色 = 同一次过继</span>
    </div>
    <LineageFilterBar :members="members" :ruzhui-hang-on="ruzhuiHangOn" @change="onLineageFilter" />

    <div class="canvas-wrap" ref="wrap" @wheel.prevent="onWheel" @pointerdown.prevent="onPointerDown" @click="onCanvasClick">
      <!-- 视口变换走外层 HTML stage 的 CSS transform（拖动/缩放不触发整棵 SVG 重排） -->
      <div class="su-stage" ref="stageEl" :class="{ 'is-staging': stageMode }" :style="{ width: (stageMode ? contentW : svgW) + 'px', height: (stageMode ? contentH : svgH) + 'px' }">
      <svg :width="svgW" :height="svgH" ref="svg" class="su-svg" :viewBox="stageMode ? `0 0 ${contentW} ${contentH}` : null" :class="{ 'tf-on': treeFontActive }" :style="treeFontStyle">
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
        <g ref="viewportG">
          <!-- 连线（先画线，后画节点，保证线在框下面） -->
          <path v-for="(c, i) in visibleConnections" :key="'c' + i" :d="c.d" stroke="#8c5a3c" stroke-width="1.5" fill="none" />
          <!-- 外纪/内纪分界线 -->
          <line v-if="waijiBoundaryY" :x1="SIDE_MARGIN" :x2="contentW - SIDE_MARGIN" :y1="waijiBoundaryY" :y2="waijiBoundaryY" stroke="#8c5a3c" stroke-width="1.2" stroke-dasharray="8,4" opacity="0.5" />
          <!-- 节点 -->
          <g v-for="n in visibleNodes" :key="n._uid || n.id" class="s-node-group"
             :class="{ 'is-dead': n.dead, 'is-daughter': Number(n.gender) === 2 }"
             :data-mid="n.id" :data-copy="(n._adoptOut || n._adoptCopy) ? 1 : 0"
             :data-parent-mid="n._parentMid || 0" :data-gender="n.gender" :data-dead="n.dead ? 1 : 0">
            <g class="s-node" @click.stop="onNodeClick(n)">
              <rect v-if="lineageWufuIds.has(n.id) || lineageJiuzuIds.has(n.id) || lineageHighlightIds.has(n.id)" :x="n.x - 4" :y="n.y - 4" :width="NODE_W + 8" :height="NODE_H + 8" rx="6" :fill="lineageJiuzuIds.has(n.id) ? '#7fc8a9' : (lineageWufuIds.has(n.id) ? '#f7c873' : 'none')" :fill-opacity="lineageWufuIds.has(n.id) || lineageJiuzuIds.has(n.id) ? 0.55 : 0" :stroke="lineageHighlightIds.has(n.id) ? '#d9534f' : 'none'" stroke-width="2.5" pointer-events="none" />
              <!-- 方位快捷添加：选中态高亮框（同人多份副本都框出） -->
              <rect v-if="isQuickSelected(n)" class="quick-selected-ring"
                :x="n.x - 4" :y="n.y - 4" :width="NODE_W + 8" :height="NODE_H + 8" rx="6"
                fill="none" stroke="#409eff" stroke-width="2.5" vector-effect="non-scaling-stroke" />
              <!-- 主成员框：底色按性别 + 生死（utils/treePalette） -->
              <rect class="s-node-box" :x="n.x" :y="n.y" :width="NODE_W" :height="NODE_H" rx="4"
                :fill="n.nodeFill"
                :stroke="n.highlight ? '#d9534f' : n.nodeStroke" :stroke-width="n.highlight ? 2 : 1.2" />
              <text :x="n.x + NODE_W / 2" :y="n.y + 26" text-anchor="middle"
                font-family="Kaiti, STKaiti, KaiTi, serif" fill="#3a2a18" font-size="15" font-weight="600">
                {{ n.displayName }}
              </text>
              <text :x="n.x + NODE_W / 2" :y="n.y + 44" text-anchor="middle"
                font-family="Songti SC, SimSun, serif" fill="#7a6858" font-size="11">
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

              <!-- 配偶框（夫右妻左，横向并排） -->
              <template v-for="(sp, si) in n.spouseNodes" :key="'sp' + sp.id">
                <rect :x="n.x + NODE_W + si * NODE_W" :y="n.y" :width="NODE_W" :height="NODE_H" rx="4"
                  :fill="SPOUSE_NODE_COLORS.fill" :stroke="SPOUSE_NODE_COLORS.stroke" stroke-width="1.2" />
                <text :x="n.x + NODE_W + si * NODE_W + NODE_W / 2" :y="n.y + 26" text-anchor="middle"
                  font-family="Songti SC, SimSun, serif" fill="#8c5a3c" :font-size="sp.nameSize"
                  :textLength="sp.nameLen || undefined" :lengthAdjust="sp.nameLen ? 'spacingAndGlyphs' : undefined">
                  {{ sp.name }}
                </text>
                <text :x="n.x + NODE_W + si * NODE_W + NODE_W / 2" :y="n.y + 44" text-anchor="middle"
                  font-family="Songti SC, SimSun, serif" :fill="SPOUSE_NODE_COLORS.initial" :font-size="sp.typeSize"
                  :textLength="sp.typeLen || undefined" :lengthAdjust="sp.typeLen ? 'spacingAndGlyphs' : undefined">
                  {{ sp.typeText || sp.type }}
                </text>
                <!-- 有传记：金色卷轴标记（旋转90°，上半露于方框上沿；点击弹出传记） -->
                <template v-if="sp.has_bio">
                <g :transform="`translate(${n.x + NODE_W * (2 + si) - 10} ${n.y}) rotate(90)`" class="bio-mark" @click.stop="openBioSpouse(sp)">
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
          <!-- 出继 / 入继 / 收养 / 失考 / 无嗣：竖排在框的左侧，按短语分列 -->
          <g v-for="n in visibleAnnots" :key="'mk' + (n._uid || n.id)" class="annot-group"
             :data-mid="n.id" :data-copy="(n._adoptOut || n._adoptCopy) ? 1 : 0">
            <text v-for="(col, ci) in n.mkCols" :key="ci">
              <tspan v-for="(ch, li) in col" :key="li"
                :x="n.x - 10 - ci * 13" :y="n.y + 12 + li * 12"
                text-anchor="middle" font-size="11" :fill="n.mkColor || '#8c5a3c'">{{ ch }}</tspan>
            </text>
            <circle v-for="(d, di) in n.mkDots" :key="'md' + di"
                    :cx="n.x - 10 + (di - (n.mkDots.length - 1) / 2) * 8"
                    :cy="n.y + 12 + (n.mkCols && n.mkCols[0] ? n.mkCols[0].length : 0) * 12 + 3" r="2.6"
                    :fill="d.color" class="adopt-dot" :data-rel="d.key || null"><title>{{ d.title }}</title></circle>
          </g>
        </g>
      </svg>
      </div>
      <!-- 方位快捷添加：公共叠加层 + 人物卡片 + 编辑/配偶弹窗（固定像素，随缩放/平移跟随节点） -->
      <QuickAddAround
        ref="quickRef"
        :members="members"
        :enabled="quickAddEnabled"
        :settings="quickSettings"
        :anchor-getter="getQuickAnchor"
        :open-profile="showMember"
        :refresh="refreshTree" />
    </div>

    <el-dialog v-model="dialogVisible" :title="current.name" width="480px">
      <div v-if="current.id" class="member-card">
        <div class="dialog-header" v-if="current.portrait">
          <el-image :src="current.portrait" style="width:80px;height:80px;border-radius:8px" fit="cover" />
        </div>
        <div class="row"><span class="label">世代</span><span>第 {{ current.generation }} 世</span></div>
        <div class="row"><span class="label">字辈</span><span>{{ current.generation_word || '—' }}</span></div>
        <div class="row"><span class="label">字/号</span><span>{{ current.zi || '—' }} / {{ current.hao || '—' }}</span></div>
        <div class="row"><span class="label">宗法</span><span>{{ current.clan_type || '本生' }}</span></div>
        <div class="row" v-if="current.spouses && current.spouses.length">
          <span class="label">配偶</span>
          <span><span v-for="(s, i) in current.spouses" :key="s.id">{{ s.name }}（{{ spouseDisplayType(s, current.gender, '配') }}{{ spouseMaritalMark(s) ? '·' + spouseStatusLabel(s) : '' }}）<span v-if="i < current.spouses.length - 1">、</span></span></span>
        </div>
        <div class="row"><span class="label">生卒</span><span>{{ formatLifeDates(current) }}</span></div>
        <div class="row" v-if="calcAge(current)"><span class="label">年龄</span><span>{{ calcAge(current) }}</span></div>
        <div class="row" v-if="current.biography"><span class="label">生平</span><span class="bio-text">{{ current.biography }}</span></div>
      </div>
      <template #footer>
        <el-button @click="dialogVisible = false">关闭</el-button>
        <el-button type="primary" @click="$router.push(`/member/${current.id}`)">查看详情</el-button>
      </template>
    </el-dialog>

    <el-dialog v-model="branchPromptVisible" title="房支后代未归入" width="480px" :close-on-click-modal="false" :show-close="false">
      <div class="bp-body">
        <p>房支「{{ pendingBranchName }}」下有 <b>{{ unassignedDesc.length }}</b> 名后代尚未归入房支。</p>
        <p class="bp-sub">是否在图中显示这些后代？</p>
      </div>
      <template #footer>
        <el-button @click="branchPromptChoose('no')">否</el-button>
        <el-button @click="branchPromptChoose('show')">是，不加入房支</el-button>
        <el-button v-if="canEdit()" type="primary" @click="branchPromptChoose('join')">是，加入房支</el-button>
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
      :bounds="printBounds"
      title="蘇式垂吊圖"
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
import BiographyPopup from '../components/BiographyPopup.vue'
import { canEdit } from '../utils/auth'
import { findUnassignedDescendants } from '../utils/branchTree'
import { pathBounds, boundsHitRect } from '../utils/svgBounds'
import { exportHighResPng, exportVectorSvg, exportPrintPDF, exportInfiniteCanvasPdf, infiniteCanvasPdfMessage } from '../utils/treeExport'
import PrintExportDialog from '../components/PrintExportDialog.vue'
import { rowsFromNodes } from '../utils/printPaging'
import { branchCtx } from '../utils/branchContext'
import FontPicker from '../components/FontPicker.vue'
import { treeFontActive, treeFontStyle } from '../utils/treeFonts'
import { ArrowDown } from '@element-plus/icons-vue'
import { formatLifeDates } from '../utils/dateFormat'
import { memberKnown, lostContactText, NO_HEIR_TRAD } from '../utils/memberFlags'
import { adoptInMark, hasZu, zuMark, adoptMarksOf, adoptHangSlots, adoptHangTarget } from '../utils/adoptInfo'
import { isRuzhui, isChuzhui, ruzhuiMark, chuzhuiMark, decorateRuzhuiHang } from '../utils/ruzhui'
import { withDirectAncestors, hasDirectAncestors } from '../utils/directAncestors'
import { groupChildrenByMother, motherGroupIndex, splitMotherGroups, planExtraLayers, extraMotherLinePlan, staggerSplitChildBars, isFosterLineGroup, linePortX, lineSplitActive, sortSpousesByOrder } from '../utils/spouseGroups'
import { spouseMaritalMark, spouseStatusLabel } from '../utils/spouseStatus'
import { spouseDisplayType, spouseTypeText } from '../utils/sonInLaw'
import { lineageParentId } from '../utils/lineage'
import { compareSiblings } from '../utils/rank'
import QuickAddAround from '../components/QuickAddAround.vue'
import TreeColorLegend from '../components/TreeColorLegend.vue'
import { useQuickAddSetting } from '../utils/quickAdd'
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
const branchFilter = ref('all') // 'all' = 全部，'unassigned' = 未分房，数字 = 房支 id
const extraShowIds = ref([]) // 选择「不加入但显示」时额外显示的未分房后代 id
const hasAdoptMark = computed(() => (members.value || []).some(m => Array.isArray(m.adoptions) && m.adoptions.length > 0))

const visibleMembers = computed(() => {
  const v = branchFilter.value
  if (v === 'all') return members.value
  if (v === 'unassigned') return members.value.filter(m => (m.branch_id || 0) === 0)
  const extra = new Set(extraShowIds.value || [])
  return members.value.filter(m => (m.branch_id || 0) === v || extra.has(m.id))
})
const branchPromptVisible = ref(false)
const unassignedDesc = ref([])
const pendingBranchId = ref(null)
const pendingBranchName = ref('')
const wrap = ref(null)
const svg = ref(null)
const viewportG = ref(null)
const stageEl = ref(null)
const zoom = ref(1)
const pan = reactive({ x: 40, y: 40 })
// 实时视口：拖动/缩放每帧只更新 SVG <g> transform（+ 快捷添加叠加层坐标），
// pan/zoom 是「已提交」视口，供视野裁剪按阈值节流提交（与宝塔式同一套）。
const live = { x: 40, y: 40, z: 1 }
const stageMode = ref(false)   // 手势期间用 stage CSS transform（快）；静止/打印导出用旧式 <g transform>（精确）
const viewLive = reactive({ x: 40, y: 40, z: 1 })
const exportAll = ref(false) // 导出/分页打印期间临时全量渲染

const svgW = ref(1400)
const svgH = ref(900)
const contentW = ref(1000)
const contentH = ref(800)
const dialogVisible = ref(false)
const current = reactive({})
const waijiBoundaryY = ref(0)

// 布局常量
// 卡片文字自适应（与垂丝图同口径）：名字/状态过长先缩字号，仍超宽用 textLength 压进框内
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
const NODE_W = 90      // 单个节点框宽
const NODE_H = 58      // 单个节点框高
const V_GAP = 90       // 世代间垂直间距（含节点高）
const LEAF_SPACING = 200  // 每个叶子槽位横向宽度（容纳夫+妻+间隙）
const TOP_MARGIN = 50
const SIDE_MARGIN = 60
const WAIGI_GAP = 80   // 外纪/内纪分界间距

/**
 * 核心：构建垂吊树并做 tidy 布局
 * 返回：
 *  - layoutNodes: 带 x/y 坐标的节点
 *  - connections: 垂珠连线路径
 */
const hasAncestors = computed(() => hasDirectAncestors(withDirectAncestors(members.value, visibleMembers.value, { ruzhuiHangOn: ruzhuiHangOn.value, dualHang: adoptionDualHangOn.value }))) // 本地房支筛选补的直系祖先链时界面注明
const tree = computed(() => {
  // 入赘挂岳父（显示层）：给推断到岳父的入赘者副本写 _ruzhui_father_id 与显示世代
  const withAnc = withDirectAncestors(members.value, visibleMembers.value, { ruzhuiHangOn: ruzhuiHangOn.value, dualHang: adoptionDualHangOn.value })
  const list = applyLineageFilter(ruzhuiHangOn.value ? decorateRuzhuiHang(withAnc, members.value, { mergeWife: true }) : withAnc)
  if (!list.length) return { layoutNodes: [], connections: [] }

  // 1. 建索引
  const byId = new Map()
  list.forEach(m => byId.set(m.id, { ...m, children: [] }))

  // 2. 挂父子关系；找不到父的作为根（含断代/始祖）
  const roots = []
  // 出继/入继/收养/兼祧：每个成员在树上有 1~N 份同人节点（本人 + 出继副本 + 兼祧其余嗣父副本）；
  // 子嗣按 lineage_side 挂到父亲对应的那一份（生父线 → 生父支那份；嗣父线 → 本人那份 = 主嗣父位），
  // 每个子嗣只挂一份（见 utils/adoptInfo 的 adoptHangSlots / adoptHangTarget）。
  const posOf = new Map()   // 成员 id → { self, bio }（bio = 独立的生父支副本，没有 = null）
  const holders = []        // 本人 + 各副本（都可能有子嗣：兄弟排序、连线都要遍历）
  const pending = []        // { node, fatherId, rel }，第二遍按位挂
  byId.forEach(node => {
    if (node.clan_type === '出继外姓') node._outMark = '出继外姓'
    const bioId = lineageParentId(node) // 无生父时取生母（女性成员生女儿）
    const hang = adoptHangSlots(node, id => byId.has(id))
    // 配对颜色：同一条过继关系两侧（出继/入继）同色
    const adoptMarks = adoptMarksOf(node)
    const inMark = () => adoptInMark(node, bioId > 0)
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
        else if (!hang.plan.primary && hasZu(node)) Object.assign(node, inFields(null), { _inMark: zuMark(node), _inColor: adoptMarks.color })
        node._outMark = node._outMark || ''
        if (s.roomId > 0) pos.rooms.set(s.roomId, node)
        pending.push({ node, fatherId: s.fatherId, rel: s.rel, roomId: Number(node.lineage_adoption_id) || 0 })
      } else if (s.slot === 'bio') {
        const cp = {
          ...node, children: [], _outMark: '出继', _inMark: '',
          _outColor: hang.plan.primary.color, _adoptOut: true,
          _adoptDots: adoptMarks.dots, _uid: node.id + '-out'
        }
        pos.bio = cp
        holders.push(cp)
        pending.push({ node: cp, fatherId: s.fatherId, rel: s.rel, roomId: Number(node.lineage_adoption_id) || 0 })
      } else {
        // 兼祧其余每位本谱承嗣父：同人副本（自己的关系颜色，key 用 _uid 区分）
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
  // 第二遍：挂到「父亲对应的那一份」（指定了房号 → 该房副本；否则按老规则）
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

  // 3. 兄弟按长幼排序：先按母亲分组（不同母亲连续，连线才能分开且不交叉），
  //    组内按统一口径 utils/rank.js（排行 → 出生 → id）。规则见 utils/spouseGroups.js。
  function sortSiblings(arr, father) {
    const mg = (m) => father
      ? motherGroupIndex(m, father, { spouses: spouseList(father), allSpouses: father.spouses || [], infer: inferMother.value })
      : 0
    arr.sort((a, b) => mg(a) - mg(b) || compareSiblings(a, b))
  }
  holders.forEach(node => sortSiblings(node.children, node))

  // 兜底：数据成环 / 父位异常导致没挂上的那一份也别丢人 → 当根
  {
    const reach = new Set()
    const walk = (n) => { if (reach.has(n)) return; reach.add(n); (n.children || []).forEach(walk) }
    roots.forEach(walk)
    holders.forEach(n => { if (!reach.has(n)) { roots.push(n); walk(n) } })
  }

  // 多根时按世代再按 id 排序
  roots.sort((a, b) => a.generation - b.generation || a.id - b.id)

  // 全部节点（含生父下的「出继」副本），参与布局与绘制
  const allNodes = []
  const collectAll = (n) => { allNodes.push(n); (n.children || []).forEach(collectAll) }
  roots.forEach(collectAll)

  // 4. tidy 布局：父节点 = 首末子节点中心的中点（而非叶子区间中心）
  //    每个节点记录 center（横向中心，单位=叶子槽位）、min/max（子树槽位范围）
  let leafCounter = 0

  function layout(node) {
    const kids = node.children
    if (!kids.length) {
      node.center = leafCounter
      node.min = leafCounter
      node.max = leafCounter
      leafCounter++
    } else {
      kids.forEach(layout)
      // 父对中子：取最左子与最右子的中心中点
      node.center = (kids[0].center + kids[kids.length - 1].center) / 2
      node.min = Math.min(...kids.map(k => k.min))
      node.max = Math.max(...kids.map(k => k.max))
    }
  }

  function shiftSubtree(node, shift) {
    node.center += shift
    node.min += shift
    node.max += shift
    node.children.forEach(c => shiftSubtree(c, shift))
  }

  // 每个根之间横向错开：为多根分别预留叶子区间
  let base = 0
  roots.forEach(r => {
    layout(r)
    // 将该根子树整体平移到 base 之后
    const w = r.max - r.min
    const shift = base - r.min
    shiftSubtree(r, shift)
    base += (w + 1) + 1 // 多一个槽位作为根之间的间隔
  })

  // 4.5 同世代横向解重叠：从左到右扫描，若单元重叠则整体右移该子树。
  // 解重叠（平移子树、不动祖先）与父居中重算（父移到子女中点、可能撞同世代旁支）相互影响，
  // 故交替迭代到收敛。
  const minGenForGap = Math.min(...list.map(m => m.generation))
  const maxGenForGap = Math.max(...list.map(m => m.generation))
  const unitWOf = n => NODE_W * (1 + spouseList(n).length)
  const MIN_GAP = 14
  const genListS = (g) => allNodes.filter(n => n.generation === g).sort((a, b) => a.center - b.center)
  const resolveOverlapS = () => {
    let moved = false
    for (let g = minGenForGap; g <= maxGenForGap; g++) {
      let rightEdge = -Infinity
      genListS(g).forEach(n => {
        const uw = unitWOf(n)
        const left = n.center * LEAF_SPACING - uw / 2
        const right = n.center * LEAF_SPACING + uw / 2
        if (left < rightEdge + MIN_GAP) {
          const d = (rightEdge + MIN_GAP - left) / LEAF_SPACING
          const moveSub = (nd, delta) => {
            nd.center += delta
            nd.children.forEach(c => moveSub(c, delta))
          }
          moveSub(n, d)
          moved = true
          rightEdge = right + (d * LEAF_SPACING)
        } else {
          rightEdge = Math.max(rightEdge, right)
        }
      })
    }
    return moved
  }
  // 4.6 父居中：父 center = 首末子女 center 中点（自底向上）
  const recenterParentsS = () => {
    let changed = false
    for (let g = maxGenForGap; g >= minGenForGap; g--) {
      genListS(g).forEach(n => {
        if (!n.children.length) return
        const cs = n.children.map(c => c.center)
        const nc = (Math.min(...cs) + Math.max(...cs)) / 2
        if (Math.abs(nc - n.center) > 1e-6) { n.center = nc; changed = true }
      })
    }
    return changed
  }
  for (let iter = 0; iter < 20; iter++) {
    const a = resolveOverlapS()
    const b = recenterParentsS()
    if (!a && !b) break
  }

  // 7. 计算 x/y
  const minGen = Math.min(...list.map(m => m.generation))
  const layoutNodes = []
  allNodes.forEach(node => {
    const center = node.center
    const x = center * LEAF_SPACING + SIDE_MARGIN
    const y = TOP_MARGIN + (node.generation - minGen) * V_GAP
    // 家庭单元宽度（含配偶）用于居中
    const spCount = spouseList(node).length
    const unitW = NODE_W * (1 + spCount)
    const nodeX = x - unitW / 2
    const dead = isDeceased(node)
    const colors = nodeColors(node.gender, dead)
    layoutNodes.push({
      ...node,
      _src: node,   // 布局节点 ← 原树节点（兼祧多副本同 id，连线按对象身份对应）
      x: nodeX,
      y,
      unitW,
      dead,
      nodeFill: colors.fill,
      nodeStroke: colors.stroke,
      subAnnot: false, // 失考/無嗣标注：框下方连線（框底色仍按性别/生死）
      displayName: node.name || (node.surname || '') + (node.given_name || ''),
      subLabel: node.zi ? `字 ${node.zi}` : (node.generation_word ? `字辈 ${node.generation_word}` : `第${node.generation}世`),
      spouseNodes: spouseList(node).map((s, si) => {
        const spName = s.name || (s.surname ? s.surname + '氏' : s.type)
        // 名分 + 括注：女儿配偶写 入赘/女婿（未标=女婿）+（卒）；男性配偶写 正配/继配/侧室
        const typeText = spouseTypeText(s, '配', node.gender)
        const nameFit = fitCardText(spName, 15)
        const typeFit = fitCardText(typeText, 11)
        return {
          id: s.id,
          name: spName,
          type: spouseDisplayType(s, node.gender, '配'),
          typeText,
          maritalLabel: spouseStatusLabel(s),
          nameSize: nameFit.fontSize,
          nameLen: nameFit.textLength || null,
          typeSize: typeFit.fontSize,
          typeLen: typeFit.textLength || null,
          has_bio: !!s.has_bio
        }
      })
    })
  })

  // 7.1 失考 / 无嗣标注（框下方连線），需为标注预留纵向空间
  layoutNodes.forEach(n => {
    const noKids = !(n.children && n.children.length)
    let txt = ''
    let color = ''
    let dots = []
    if (n.lost_contact) txt = lostContactText(memberKnown(n), !noKids, false)
    else if (n._adoptOut) { txt = n._outMark; color = n._outColor || ''; dots = n._adoptDots || [] }
    else if (n._outMark) txt = n._outMark
    else if (n._inMark) { txt = n._inMark; color = n._inColor || ''; dots = n._adoptDots || [] }
    else if (isRuzhui(n)) txt = ruzhuiMark(n)
    else if (isChuzhui(n)) txt = chuzhuiMark(n)
    else if (n.no_heir && noKids) txt = NO_HEIR_TRAD
    if (!txt) return
    n.subAnnot = true
    // 每个短语一列，列内竖排；短语超过 6 字再折列
    const cols = []
    String(txt).split('，').forEach(ph => {
      const chars = Array.from(ph)
      for (let i = 0; i < chars.length; i += 6) cols.push(chars.slice(i, i + 6))
    })
    n.mkCols = cols
    n.mkColor = color
    // 圆点坐标在模板里按最终 n.x/n.y 现算（后面还有整体水平居中，提前存 x 会错位）
    n.mkDots = dots || []
  })
  // 7.5 整体居中：先确定画布宽，再让树在画布中水平居中
  if (layoutNodes.length) {
    const minX = Math.min(...layoutNodes.map(n => n.x))
    const maxX = Math.max(...layoutNodes.map(n => n.x + n.unitW))
    const treeW = maxX - minX
    // 画布宽：至少容纳树 + 两侧留白，且不小于容器宽/最小值
    const wrapW = wrap.value ? wrap.value.clientWidth : 0
    const canvasW = Math.max(treeW + SIDE_MARGIN * 2, wrapW, 1000)
    contentW.value = canvasW
    // 树水平居中：左侧留白 = (canvasW - treeW) / 2
    const offset = (canvasW - treeW) / 2 - minX
    layoutNodes.forEach(n => { n.x += offset })
  }

  // 7.6 外纪/内纪分界：外纪在上，内纪在下，中间虚线分隔
  const hasWaiji = layoutNodes.some(n => n.record_type === '外纪')
  const hasNeiji = layoutNodes.some(n => n.record_type === '内纪')
  if (hasWaiji && hasNeiji) {
    // 外纪世代编号
    const waijiNodes = layoutNodes.filter(n => n.record_type === '外纪')
    const waijiMinGen = Math.min(...waijiNodes.map(n => n.generation))
    waijiNodes.forEach(n => {
      const wjNum = n.generation - waijiMinGen + 1
      n.subLabel = `外纪${wjNum}世`
    })

    const waijiBottom = Math.max(...waijiNodes.map(n => n.y + NODE_H))
    const neijiTop = Math.min(...layoutNodes.filter(n => n.record_type !== '外纪').map(n => n.y))
    // 外纪延伸到内纪世代区域时，动态增加间距
    const overlap = waijiBottom - neijiTop
    const totalGap = Math.max(WAIGI_GAP, overlap * 2 + WAIGI_GAP)
    const boundaryY = waijiBottom + totalGap / 2
    waijiBoundaryY.value = boundaryY

    layoutNodes.forEach(n => {
      if (n.record_type !== '外纪') {
        n.y += totalGap
      }
    })
  } else {
    waijiBoundaryY.value = 0
  }

  // 7.7 已逝「卒」标位置：所有坐标调整（居中/外纪位移）之后按最终 x/y 计算
  layoutNodes.forEach(n => { n.deadBadge = deadBadgePos(n.x, n.y, NODE_W, NODE_H) })

  // 6. 垂珠连线：父底 → 竖线 → 横线（串兄弟）→ 各子竖线
  //    按母亲分组：正配组（与无母直连组合并）走老画法（父单元中心 → 一条横线）；
  //    继配/侧室组在更高一层（y 更小）各画一条独立横线，竖线从该配偶名下引下来（2026-12-21 属主定）。
  const connections = []
  const byIdList = {}
  const bySrc = new Map()   // 原树节点 → 布局节点（同 id 多副本时按对象身份精确对应）
  layoutNodes.forEach(n => {
    (byIdList[n.id] = byIdList[n.id] || []).push(n)
    if (n._src) bySrc.set(n._src, n)
  })
  const pick = (parent, id) => {
    const cands = byIdList[id]
    if (!cands || !cands.length) return null
    // 按对象身份优先：兼祧多副本（本人/出继副本/各家入继副本）同 id，靠坐标最近会挑错连线
    if (parent) {
      const self = cands.find(c => c._src === parent)
      if (self) return self
    }
    if (cands.length === 1) return cands[0]
    // parent 是 byId 树节点（还没坐标）：兼祧分线启用时用 children 数组引用区分「本人」与「出继副本」
    // （老数据没有归属 → 保持改前外观，不启用这一步）
    if (parent && !Number.isFinite(parent.x) && lineSplitActive(parent.children || [], parent)) {
      const self = cands.find(c => c.children === parent.children)
      if (self) return self
    }
    let best = cands[0], bd = Infinity
    for (const c of cands) {
      const d = Math.abs((c.x + c.unitW / 2) - (parent.x + parent.unitW / 2)) + Math.abs(c.y - parent.y)
      if (d < bd) { bd = d; best = c }
    }
    return best
  }
  holders.forEach(node => {   // 本人 + 各副本都可能带子嗣（兼祧按线分挂）
    const kids = node.children
    if (!kids.length) return
    const f = bySrc.get(node) || pick(node, node.id)
    if (!f) return

    const fx = f.x + f.unitW / 2          // 父单元中心（旧画法的竖线起点）
    const fyBottom = f.y + NODE_H          // 父框底

    const allKids = kids.map(k => ({ k, kn: bySrc.get(k) || pick(f, k.id) || layoutNodes.find(n => n.id === k.id) })).filter(x => x.kn)
    if (!allKids.length) return
    const kidNodes = allKids.map(x => x.kn)

    const spList = spouseList(node)
    const rawGroups = groupChildrenByMother(kids, node, {
      spouses: spList, allSpouses: node.spouses || [], infer: inferMother.value
    })
    const groups = rawGroups.map(g => ({
      si: g.si,
      line: g.line,
      sp: g.spouse,
      kids: g.children.map(c => ({ k: c, kn: bySrc.get(c) || pick(f, c.id) || layoutNodes.find(n => n.id === c.id) })).filter(x => x.kn)
    })).filter(g => g.kids.length)

    // 现状（无母亲信息）：完全沿用旧画法（含独子直连）
    if (groups.length === 1 && groups[0].si < 0) {
      if (kids.length === 1) {
        connections.push({ d: `M${fx} ${fyBottom} L${fx} ${kidNodes[0].y}` })
      } else {
        const minChildY = Math.min(...kidNodes.map(kn => kn.y))
        const midY = (fyBottom + minChildY) / 2
        const childXs = kidNodes.map(kn => kn.x + kn.unitW / 2)
        const minX = Math.min(...childXs), maxX = Math.max(...childXs)
        connections.push({ d: `M${fx} ${fyBottom} L${fx} ${midY}` })
        connections.push({ d: `M${minX} ${midY} L${maxX} ${midY}` })
        kidNodes.forEach(kn => {
          const cx = kn.x + kn.unitW / 2
          connections.push({ d: `M${cx} ${midY} L${cx} ${kn.y}` })
        })
      }
      return
    }

    // 正配组（与无母直连组合并）走老画法；继配/侧室组在更高一层另画独立横线
    const baseMidY = (fyBottom + Math.min(...allKids.map(x => x.kn.y))) / 2
    const drawOldBar = (list, midY = baseMidY) => {
      if (!list.length) return
      const xs = list.map(x => x.kn.x + x.kn.unitW / 2)
      if (list.length === 1 && Math.abs(xs[0] - fx) < 0.5) {
        connections.push({ d: `M${fx} ${fyBottom} L${fx} ${list[0].kn.y}` })
        return
      }
      const minX = Math.min(...xs), maxX = Math.max(...xs)
      connections.push({ d: `M${fx} ${fyBottom} L${fx} ${midY}` })
      connections.push({ d: `M${Math.min(minX, fx)} ${midY} L${Math.max(maxX, fx)} ${midY}` })
      list.forEach(({ kn }) => {
        const cx = kn.x + kn.unitW / 2
        connections.push({ d: `M${cx} ${midY} L${cx} ${kn.y}` })
      })
    }
    const { base, extras } = splitMotherGroups(groups)
    const baseKids = base.flatMap(g => g.kids)
    const baseX = baseKids.length ? fx : null
    const extraInfos = extras.map(g => {
      const cardX = f.x + NODE_W + g.si * NODE_W
      let px = cardX + NODE_W / 2
      // 嗣父线（无配偶端口时）从父亲右侧另起竖线；生父线走原来的父单元中心
      if (isFosterLineGroup(g) && g.si < 0) px = linePortX(g.kids.map(c => c.kn.x + c.kn.unitW / 2), fx)
      // 配偶卡片中心恰好落在正配父竖线上（3 配偶时单元中心 = 中间那张卡片中心）→ 在卡片内偏右，
      // 避免两条竖线共线重叠
      if (baseX != null && Math.abs(px - baseX) < 2) px = cardX + NODE_W * 0.75
      return {
        g,
        port: { x: px, y: fyBottom },
        kids: g.kids,
        xs: g.kids.map(c => c.kn.x + c.kn.unitW / 2)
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
            const cx = kn.x + kn.unitW / 2
            connections.push({ d: `M${cx} ${p.y} L${cx} ${kn.y}` })
          })
        } else {
          connections.push({ d: `M${p.dropX} ${p.y} L${p.dropX} ${p.childBarY}` })
          connections.push({ d: `M${p.barX1} ${p.childBarY} L${p.barX2} ${p.childBarY}` })
          info.kids.forEach(({ kn }) => {
            const cx = kn.x + kn.unitW / 2
            connections.push({ d: `M${cx} ${p.childBarY} L${cx} ${kn.y}` })
          })
        }
      })
    }
  })

  // 8. 计算 SVG 画布高度（宽度已在居中时计算）
  const maxY = Math.max(...layoutNodes.map(n => n.y + NODE_H), 0) + 80
  contentH.value = Math.max(maxY, 700)
  return { layoutNodes, connections }
})

const layoutNodes = computed(() => tree.value.layoutNodes)
const annotNodes = computed(() => layoutNodes.value.filter(n => n.subAnnot))
const connections = computed(() => tree.value.connections)

// ===== 视野内渲染（与宝塔式同一套 viewRect 思路）=====
// 1000+ 人时垂吊图一次挂 1.4 万 DOM，拖动/缩放明显卡；这里只渲染「当前视野 + 四周留 400px」的
// 节点（含配偶框）/连线/标注。导出与分页打印期间 exportAll=true 临时全量。
const VIEW_MARGIN = 400
const viewRect = computed(() => {
  const z = zoom.value || 1
  const w = svgW.value || 1400
  const h = svgH.value || 900
  return {
    x0: (0 - pan.x) / z - VIEW_MARGIN, y0: (0 - pan.y) / z - VIEW_MARGIN,
    x1: (w - pan.x) / z + VIEW_MARGIN, y1: (h - pan.y) / z + VIEW_MARGIN
  }
})
const visibleNodes = computed(() => {
  if (exportAll.value) return layoutNodes.value
  const r = viewRect.value
  return layoutNodes.value.filter((n) => {
    const uw = n.unitW || NODE_W
    return n.x + uw + 50 > r.x0 && n.x - 50 < r.x1 && n.y + NODE_H + 50 > r.y0 && n.y - 50 < r.y1
  })
})
// 连线包围盒只算一次（布局变化时），pan/zoom 不再逐条正则解析
const connectionBoxes = computed(() => connections.value.map((c) => pathBounds(c.d)))
const visibleConnections = computed(() => {
  if (exportAll.value) return connections.value
  const r = viewRect.value
  const list = connections.value
  const boxes = connectionBoxes.value
  const out = []
  for (let i = 0; i < list.length; i++) {
    if (boundsHitRect(boxes[i], r)) out.push(list[i])
  }
  return out
})
const visibleAnnots = computed(() => {
  if (exportAll.value) return annotNodes.value
  const r = viewRect.value
  return annotNodes.value.filter((n) => {
    const cols = (n.mkCols && n.mkCols.length) || 1
    const left = n.x - 10 - (cols - 1) * 13 - 16
    const bottom = n.y + 12 + ((n.mkCols && n.mkCols[0] ? n.mkCols[0].length : 0) + 1) * 12 + 8
    return n.x + 16 > r.x0 && left < r.x1 && bottom > r.y0 && n.y - 20 < r.y1
  })
})

// ===== 实时视口（拖动/缩放优化）=====
let viewFrame = 0
let wheelSettleTimer = 0
// 手势期间只改外层 stage 的 CSS transform（相对已烘焙的 <g transform>）；结束再 bakeView 写回
// <g> 让最终画面保持矢量清晰（见 TreeView 同源实现）。
function setGroupTransform() {
  const g = viewportG.value
  if (g) g.setAttribute('transform', `translate(${live.x},${live.y}) scale(${live.z})`)
}
function applyStageTransform() {
  const st = stageEl.value
  if (st) st.style.transform = `translate(${live.x}px, ${live.y}px) scale(${live.z})`
}
// 进入手势模式：SVG 变成「内容尺寸 + viewBox」，内容组去掉 transform，视口变换走外层 stage。
function enterStageMode() {
  if (stageMode.value) return
  stageMode.value = true
  const g = viewportG.value
  if (g) g.removeAttribute('transform')
  applyStageTransform()
}
// 离开手势模式（打印/导出/需要旧式 DOM 时）：恢复 viewport 尺寸、无 viewBox、<g transform>。
function toRestMode() {
  if (stageMode.value) {
    stageMode.value = false
    const st = stageEl.value
    if (st) st.style.transform = ''
  }
  setGroupTransform()
}
function bakeView() {
  // 手势结束：留在 stage 模式（避免每次松手都重排整棵 SVG）；离散操作按当前模式同步
  if (stageMode.value) applyStageTransform()
  else setGroupTransform()
}
function syncLiveMirror() {
  viewLive.x = live.x; viewLive.y = live.y; viewLive.z = live.z
}
function commitLiveView(force = false) {
  const w = svgW.value || 1400
  const h = svgH.value || 900
  const z = live.z || 1
  const r = viewRect.value
  const SAFE = 60
  const x0 = (0 - live.x) / z, y0 = (0 - live.y) / z
  const x1 = (w - live.x) / z, y1 = (h - live.y) / z
  const zoomDelta = Math.abs(z - zoom.value) / Math.max(z, zoom.value || 1, 0.0001)
  const need = force || zoomDelta > 0.15 ||
    x0 < r.x0 + SAFE || x1 > r.x1 - SAFE || y0 < r.y0 + SAFE || y1 > r.y1 - SAFE
  if (!need) return
  if (pan.x !== live.x) pan.x = live.x
  if (pan.y !== live.y) pan.y = live.y
  if (zoom.value !== live.z) zoom.value = live.z
}
function applyLiveView(forceCommit = false) {
  syncLiveMirror()
  applyStageTransform()
  if (!exportAll.value) commitLiveView(forceCommit)
}
function scheduleLiveView() {
  if (viewFrame) return
  viewFrame = requestAnimationFrame(() => { viewFrame = 0; applyLiveView() })
}
function flushLiveView(forceCommit = true, toRest = false) {
  if (viewFrame) { cancelAnimationFrame(viewFrame); viewFrame = 0 }
  if (wheelSettleTimer) { clearTimeout(wheelSettleTimer); wheelSettleTimer = 0 }
  syncLiveMirror()
  if (toRest) toRestMode()
  else bakeView()
  if (!exportAll.value) commitLiveView(forceCommit)
}
function setLiveView(x, y, z, { commit = true } = {}) {
  live.x = x; live.y = y; live.z = z
  if (viewFrame) { cancelAnimationFrame(viewFrame); viewFrame = 0 }
  if (wheelSettleTimer) { clearTimeout(wheelSettleTimer); wheelSettleTimer = 0 }
  syncLiveMirror()
  bakeView()
  if (commit && !exportAll.value) {
    pan.x = x; pan.y = y; zoom.value = z
  }
}
function scheduleWheelSettle() {
  if (wheelSettleTimer) clearTimeout(wheelSettleTimer)
  wheelSettleTimer = setTimeout(() => { wheelSettleTimer = 0; flushLiveView(true) }, 140)
}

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
// 节点坐标 = 单元左边缘；配偶框在右侧（unitW 已包含），标注在框左侧 → 左右按钮避开整块内容。
// 由 QuickAddAround 在自己的 computed 里读取实时视口（anchor-getter），拖动/缩放只重渲染叠加层。
function getQuickAnchor() {
  const q = quickRef.value
  if (!q || !q.active || !q.selectedId) return null
  const n = selectedLayoutNode.value
  if (!n) return null
  const z = viewLive.z || 1
  const px = viewLive.x
  const py = viewLive.y
  const leftExtent = n.subAnnot && n.mkCols && n.mkCols.length
    ? 10 + (n.mkCols.length - 1) * 13 + 8 : 0
  return {
    card: { x: px + n.x * z, y: py + n.y * z, w: NODE_W * z, h: NODE_H * z },
    unitLeft: px + (n.x - leftExtent) * z,
    unitRight: px + (n.x + (n.unitW || NODE_W)) * z,
    bounds: { w: svgW.value || 1400, h: svgH.value || 900 }
  }
}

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

function spouseList(m) {
  // 配偶按婚次（第 1 任、第 2 任…）排序，每任单独一张卡、不合并；
  // 主图保留 正配/继配（侧室仍在详情弹窗展示，与改前口径一致）。
  const sps = (m.spouses || []).filter(s => s.type === '正配' || s.type === '继配' || s.type === '繼配')
  return sortSpousesByOrder(sps)
}

async function load() {
  const { data } = await api.get('/members/with-spouses', { params: { include_ancestors: 1 } })
  members.value = data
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

function onBranchChange() {
  const v = branchFilter.value
  if (v === 'all' || v === 'unassigned') {
    extraShowIds.value = []
    applyBranchView()
    return
  }
  const desc = findUnassignedDescendants(members.value, v)
  if (!desc.length) {
    extraShowIds.value = []
    applyBranchView()
    return
  }
  unassignedDesc.value = desc
  pendingBranchId.value = v
  pendingBranchName.value = (branches.value.find(b => b.id === v) || {}).name || '该房支'
  branchPromptVisible.value = true
}

function branchPromptChoose(action) {
  branchPromptVisible.value = false
  if (action === 'join') {
    joinUnassigned()
  } else if (action === 'show') {
    extraShowIds.value = unassignedDesc.value.map(m => m.id)
    applyBranchView()
  } else {
    extraShowIds.value = []
    applyBranchView()
  }
}

function applyBranchView() {
  clearLock()
  nextTick(fitToView)
}

async function joinUnassigned() {
  const bid = pendingBranchId.value
  const ids = unassignedDesc.value.map(m => m.id)
  try {
    await api.post('/branches/set-members', { branch_id: bid, member_ids: ids, replace: false })
    ElMessage.success(`已将 ${ids.length} 名后代归入房支`)
    const { data } = await api.get('/members/with-spouses', { params: { include_ancestors: 1 } })
    members.value = data || []
  } catch (e) {
    ElMessage.error('归入房支失败：' + (e.response?.data?.error || e.message))
  }
  extraShowIds.value = []
  applyBranchView()
}

function showMember(n) {
  Object.assign(current, n)
  dialogVisible.value = true
}

// 计算年龄（周岁/虚岁）；无出生日期返回空
function calcAge(o) {
  const b = (o?.birth_gregorian || '').trim()
  if (!b) return ''
  const m = b.match(/^(\d{4})-(\d{1,2})-(\d{1,2})/)
  if (!m) return ''
  const by = parseInt(m[1]), bm = parseInt(m[2]), bd = parseInt(m[3])
  let cy, cm, cd
  const d = (o?.death_gregorian || '').trim()
  const dm = d.match(/^(\d{4})-(\d{1,2})-(\d{1,2})/)
  if (dm) {
    cy = parseInt(dm[1]); cm = parseInt(dm[2]); cd = parseInt(dm[3])
  } else {
    const now = new Date()
    cy = now.getFullYear(); cm = now.getMonth() + 1; cd = now.getDate()
  }
  let zhousui = cy - by
  if (cm < bm || (cm === bm && cd < bd)) zhousui--
  const xusui = cy - by + 1
  if (zhousui < 0) return ''
  return `周岁 ${zhousui} · 虚岁 ${xusui}`
}

// 搜索定位：候选下拉点选（或唯一候选回车/定位）才进来，同名不再取第一个乱选
function locateMember(target) {
  // 手机端：先失焦收起键盘，避免键盘压缩可视区 + 收起时 resize 把定位重置
  if (document.activeElement && document.activeElement.blur) document.activeElement.blur()
  if (!target) return
  const node = (layoutNodes.value.find(n => n.id === target.id && !n._adoptOut && !n._adoptCopy) || layoutNodes.value.find(n => n.id === target.id))
  if (node) {
    // 定位：放大并把对应人物居中（不再直接打开资料卡）。
    // 苏氏 node.x 是单元左边缘，中心要加 unitW/2；zoom 与 pan 同步计算，避免要点两下。
    centerOnPoint(node.x + (node.unitW || NODE_W) / 2, node.y + NODE_H / 2)
  } else ElMessage.warning('该成员在当前筛选下未显示，无法定位')
}

// 把内容坐标点 (cx,cy) 居中到可视区并放大；zoom 与 pan 同步，保证一次到位
// 把内容坐标点 (cx,cy) 居中到可视区并放大；zoom 与 pan 同步，保证一次到位。
// 记录锁定点：之后 resize（手机键盘收起/转屏）对同一目标重新居中，不被 fitToView 重置。
let lockPoint = null
function centerOnPoint(cx, cy, targetZoom = 2) {
  const vw = wrap.value?.clientWidth || svgW.value || 1
  const vh = wrap.value?.clientHeight || svgH.value || 1
  svgW.value = vw; svgH.value = vh
  setLiveView(vw / 2 - cx * targetZoom, vh / 2 - cy * targetZoom, targetZoom)
  lockPoint = { cx, cy, zoom: targetZoom }
}
function clearLock() { lockPoint = null }

// 缩放按钮：以可视区中心为焦点（与滚轮的「以鼠标为中心」同口径）
function zoomAtViewCenter(factor) {
  clearLock()
  const vw = (wrap.value && wrap.value.clientWidth) || 1
  const vh = (wrap.value && wrap.value.clientHeight) || 1
  const cx = vw / 2, cy = vh / 2
  const nz = Math.min(Math.max(live.z * factor, 0.1), 3)
  const ratio = nz / live.z
  setLiveView(cx - (cx - live.x) * ratio, cy - (cy - live.y) * ratio, nz)
}
function zoomIn() { zoomAtViewCenter(1.2) }
function zoomOut() { zoomAtViewCenter(1 / 1.2) }
function resetView() { clearLock(); fitToView() }

// 将整棵垂吊图缩放并居中到可视区内（解决画布边界截断问题）
function fitToView() {
  if (!wrap.value) return
  const vw = wrap.value.clientWidth || 1
  const vh = wrap.value.clientHeight || 1
  // SVG 视口 = 可视区尺寸，避免内容被 SVG 自身边界裁切（与 TreeView 同源 bug）
  svgW.value = vw
  svgH.value = vh
  const pad = 24
  const cw = contentW.value || 1
  const ch = contentH.value || 1
  const scale = Math.min((vw - pad * 2) / cw, (vh - pad * 2) / ch)
  const nz = Math.min(Math.max(scale, 0.1), 3)
  setLiveView((vw - cw * nz) / 2, (vh - ch * nz) / 2, nz)
}
function onWheel(e) {
  clearLock()
  enterStageMode()
  // 以鼠标悬停位置为焦点缩放：保持鼠标下的内容点不动
  const rect = wrap.value.getBoundingClientRect()
  const sx = e.clientX - rect.left
  const sy = e.clientY - rect.top
  // 放大步长用 1.1001：与 1.1 等价（<0.01% 差异），但避开舞台 CSS scale 浮点误差导致
  // 「滚轮后节点宽度 = 原宽 × 1.1」严格比较恰好差 1e-7 的边界抖动。
  const newZoom = Math.min(Math.max(live.z * (e.deltaY > 0 ? 0.9 : 1.1001), 0.1), 3)
  const ratio = newZoom / live.z
  live.x = sx - (sx - live.x) * ratio
  live.y = sy - (sy - live.y) * ratio
  live.z = newZoom
  scheduleLiveView()
  scheduleWheelSettle()
}

// 多点触控：单指拖拽平移，双指缩放（pinch）
let activePointers = new Map()   // pointerId -> { sx, sy, cx, cy }
let dragDist = 0
let startPanX = 0, startPanY = 0
let pinchDist = 0
let pinchStartZoom = 1
let multiTouch = false   // 本次手势是否出现过双指（禁止双指缩放后的误点击）
let suppressClick = false   // 本次手势是否发生过拖动（禁止拖动后的误点击）
// 一次手势会同时触发「pointerup 派发的合成 click」和「浏览器原生 click」；
// 方位快捷添加要区分「第一次点选中 / 第二次点打开资料」，必须保证一次手势只处理一次点击。
let suppressNextNativeClick = false

function setPanning(on) {
  const el = wrap.value
  if (el) el.classList.toggle('is-panning', on)
}
function onPointerDown(e) {
  clearLock()
  suppressNextNativeClick = false
  activePointers.set(e.pointerId, { sx: e.clientX, sy: e.clientY, cx: e.clientX, cy: e.clientY })
  if (activePointers.size >= 2) multiTouch = true
  if (activePointers.size === 1) {
    suppressClick = false
    dragDist = 0
    startPanX = live.x
    startPanY = live.y
  }
  if (activePointers.size === 2) {
    enterStageMode()
    setPanning(true) // 双指缩放：拖动期间节点不参与命中测试（关闭 :hover 滤镜/命中）
    const pts = [...activePointers.values()]
    pinchDist = Math.hypot(pts[1].sx - pts[0].sx, pts[1].sy - pts[0].sy)
    pinchStartZoom = live.z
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
    // 双指缩放：以双指中点为中心
    const d = Math.hypot(pts[1].cx - pts[0].cx, pts[1].cy - pts[0].cy)
    const midX = (pts[0].cx + pts[1].cx) / 2
    const midY = (pts[0].cy + pts[1].cy) / 2
    const scale = pinchDist > 0 ? d / pinchDist : 1
    const newZoom = Math.min(Math.max(pinchStartZoom * scale, 0.1), 3)
    const ratio = newZoom / live.z
    live.x = midX - (midX - live.x) * ratio
    live.y = midY - (midY - live.y) * ratio
    live.z = newZoom
    scheduleLiveView()
    dragDist = 999
  } else if (activePointers.size === 1) {
    // 单指拖拽平移
    const p = pts[0]
    const dx = p.cx - p.sx
    const dy = p.cy - p.sy
    dragDist = Math.sqrt(dx * dx + dy * dy)
    if (dragDist >= 3) {
      enterStageMode()
      setPanning(true) // 真的拖起来后才关闭节点命中（单击选中/打开资料卡不受影响）
    }
    live.x = startPanX + dx
    live.y = startPanY + dy
    scheduleLiveView()
  }
}

function onPointerUp(e) {
  const wasSize = activePointers.size
  const dragged = dragDist >= 3   // 拖动后抑制紧随的原生 click
  activePointers.delete(e.pointerId)
  if (dragged) suppressClick = true
  if (wasSize === 1 && dragDist < 3 && !multiTouch) {
    // 轻微移动视为点击：派发 click 事件（支持节点点击看详情）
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
    setPanning(false)
    flushLiveView(true) // 手势结束：落定最后一帧并按最终视口裁剪
  } else if (activePointers.size === 1) {
    // 双指→单指：重置拖拽起点
    const p = [...activePointers.values()][0]
    dragDist = 0
    startPanX = live.x
    startPanY = live.y
    const key = [...activePointers.keys()][0]
    activePointers.set(key, { sx: p.cx, sy: p.cy, cx: p.cx, cy: p.cy })
  }
}

const suExporting = ref(false)

// ===== 分页打印（A3/A4 · 卷轴）：只提供世代行与房支/卷册，切页算法在 utils/printPaging.js =====
const printDlgVisible = ref(false)
const printFullMode = ref(false) // 分页打印对话框打开期间保持全量渲染
watch(printDlgVisible, (open) => {
  if (!open && printFullMode.value) {
    printFullMode.value = false
    exportAll.value = false
  }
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
const printBounds = computed(() => {
  const mode = exportMode.value
  if (mode !== 'neiji' && mode !== 'waiji') return null
  const filtered = layoutNodes.value.filter(n => mode === 'neiji' ? n.record_type !== '外纪' : n.record_type === '外纪')
  if (!filtered.length) return null
  const minY = Math.min(...filtered.map(n => n.y))
  const maxY = Math.max(...filtered.map(n => n.y + NODE_H))
  return { x: 0, y: minY - 20, w: contentW.value, h: maxY - minY + 40 }
})
const exportMode = ref('all') // 'all' | 'neiji' | 'waiji'

// 苏氏内外纪分离导出裁剪区（内纪/外纪只做纵向裁剪）
function suExportCrop() {
  const mode = exportMode.value
  if (mode !== 'neiji' && mode !== 'waiji') return null
  const filtered = layoutNodes.value.filter(n => mode === 'neiji' ? n.record_type !== '外纪' : n.record_type === '外纪')
  if (filtered.length === 0) { ElMessage.warning('没有可导出的内容'); return 'empty' }
  const minY = Math.min(...filtered.map(n => n.y))
  const maxY = Math.max(...filtered.map(n => n.y + NODE_H))
  return { x: 0, y: minY - 20, w: contentW.value, h: maxY - minY + 40 }
}
const suNameSuffix = () => ({
  all: '蘇式垂吊圖', neiji: '蘇式垂吊圖-內紀', waiji: '蘇式垂吊圖-外紀'
}[exportMode.value] || '蘇式垂吊圖')

// 实际落盘的 DPI = 导出像素宽 ÷ 裁剪后内容宽 × 96（大树会被 MAX_CANVAS_PX=14000 上限自动降倍率）
function pngActualDpi(r, crop) {
  const cw = (crop && crop.w) ? crop.w : contentW.value
  return Math.round(r.width / cw * 96)
}

// 导出分档：PNG 高清、矢量 SVG（可选内嵌字体）、打印 PDF
async function doExport(cmd) {
  if (suExporting.value) return
  if (cmd === 'pagedPrint') {
    if (printDlgVisible.value) return
    // 分页打印：对话框打开时 collectTreeBoxes / 克隆 SVG 读当前 DOM，先全量渲染并等两帧
    flushLiveView(true, true)
    printFullMode.value = true
    exportAll.value = true
    await nextTick()
    await new Promise(r => requestAnimationFrame(() => requestAnimationFrame(r)))
    printDlgVisible.value = true
    return
  }
  const crop = suExportCrop()
  if (crop === 'empty') return
  suExporting.value = true
  const name = suNameSuffix()
  const prevExportAll = exportAll.value
  flushLiveView(true, true) // 切回旧式 <g transform> DOM（导出/克隆按 <g transform> 与 viewport 尺寸读取）
  exportAll.value = true
  await nextTick()
  await new Promise(r => requestAnimationFrame(() => requestAnimationFrame(r)))
  try {
    if (cmd === 'png300') {
      const r = await exportHighResPng(svg.value, contentW.value, contentH.value, `${name}-300dpi.png`, '#f8f4e8', crop, undefined, { treeFont: true })
      const dpi = pngActualDpi(r, crop)
      ElMessage.success(`已导出 PNG 高清 300DPI（${r.width}×${r.height}px，实际 ≈ ${dpi} DPI${dpi < 294 ? '，受 14000px 上限限制已自动降倍率' : ''}）`)
    } else if (cmd === 'svg' || cmd === 'svgFont') {
      const r = await exportVectorSvg(svg.value, contentW.value, contentH.value,
        `${name}${cmd === 'svgFont' ? '-内嵌字体' : ''}.svg`, crop, { withFont: cmd === 'svgFont', treeFont: true })
      const kb = Math.max(1, Math.round(r.size / 1024))
      if (cmd === 'svgFont') {
        const f = r.font || {}
        ElMessage.success(`已导出 SVG（内嵌字体 · 子集 ${f.chars || 0} 字 · ${kb}KB${f.missing ? ' · ' + f.missing + ' 字缺字形' : ''}）`)
      } else {
        ElMessage.success(`已导出 SVG（矢量图 · ${kb}KB）`)
      }
    } else if (cmd === 'pdf') {
      await exportPrintPDF(svg.value, contentW.value, contentH.value, `${name}.pdf`, '#f8f4e8', crop, { treeFont: true })
      ElMessage.success('已打开打印视图（在打印对话框选择「另存为 PDF」）')
    } else if (cmd === 'canvasPdf') {
      const r = await exportInfiniteCanvasPdf(svg.value, contentW.value, contentH.value, `${name}-无限画布.pdf`, '#f8f4e8', crop, { treeFont: true })
      ElMessage.success(infiniteCanvasPdfMessage(r))
    }
  } catch (e) {
    if (e && (e.code === 'FONT_NONE' || e.code === 'FONT_UNSUPPORTED')) ElMessage.warning(e.message)
    else ElMessage.error('导出失败：' + (e?.message || e))
  } finally {
    exportAll.value = prevExportAll
    await nextTick()
    suExporting.value = false
  }
}

function updateSvgSize() {
  // 定位锁定中（手机键盘收起/转屏触发 resize）：按新视口对同一目标重新居中；否则自适应整树
  if (lockPoint) {
    centerOnPoint(lockPoint.cx, lockPoint.cy, lockPoint.zoom)
  } else {
    fitToView()
  }
}

// 捕获阶段拦截 click：拖动后吞掉原生 click，避免误弹资料卡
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

onMounted(() => {
  // 节点配色（settings.tree_male_color / tree_female_color；响应式，拿到后自动重绘）
  loadTreeColorSettings()
  load()
  const el = wrap.value
  el.addEventListener('pointermove', onPointerMove)
  el.addEventListener('pointerup', onPointerUp)
  el.addEventListener('pointercancel', onPointerUp)
  el.addEventListener('pointerleave', onPointerUp)
  el.addEventListener('click', onCaptureClick, true)
  window.addEventListener('resize', updateSvgSize)
  updateSvgSize()
})

onBeforeUnmount(() => {
  if (viewFrame) { cancelAnimationFrame(viewFrame); viewFrame = 0 }
  if (wheelSettleTimer) { clearTimeout(wheelSettleTimer); wheelSettleTimer = 0 }
  const el = wrap.value
  if (el) {
    el.classList.remove('is-panning')
    el.removeEventListener('pointermove', onPointerMove)
    el.removeEventListener('pointerup', onPointerUp)
    el.removeEventListener('pointercancel', onPointerUp)
    el.removeEventListener('pointerleave', onPointerUp)
    el.removeEventListener('click', onCaptureClick, true)
  }
  window.removeEventListener('resize', updateSvgSize)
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
.su-tree { display: flex; flex-direction: column; height: 100%; }
.toolbar { display: flex; gap: 8px; align-items: center; margin-bottom: 12px; flex-wrap: wrap; }
.title { font-size: 18px; margin-right: 16px; font-family: "Songti SC", "SimSun", serif; color: #3a2a18; }
.hint { margin-left: auto; color: #8c5a3c; font-size: 12px; }
@media (max-width: 767px) { .hint { display: none; } }
.canvas-wrap { position: relative; flex: 1; overflow: hidden; border: 1px solid var(--border); border-radius: 4px; cursor: grab; touch-action: none; user-select: none; background: #f8f4e8; }
.canvas-wrap.is-panning { cursor: grabbing; }
/* 拖动中节点/传记标记不参与命中测试：避免每帧对上千 SVG 节点做 :hover 命中与滤镜重绘 */
.canvas-wrap.is-panning .s-node, .canvas-wrap.is-panning .bio-mark { pointer-events: none; }
.su-stage { position: absolute; left: 0; top: 0; transform-origin: 0 0; }
.su-stage.is-staging { will-change: transform; }
.su-stage > svg { width: 100%; height: 100%; display: block; }
.su-svg { display: block; }
.s-node { cursor: pointer; }
.s-node:hover rect { filter: brightness(0.97); }
.member-card .row { display: flex; margin-bottom: 8px; }
.member-card .label { width: 70px; color: #8c5a3c; flex-shrink: 0; }
.member-card .bio-text { white-space: pre-wrap; word-break: break-word; min-width: 0; }
.dialog-header { text-align: center; margin-bottom: 12px; }
.bp-body { font-size: 14px; line-height: 1.7; }
.bp-body .bp-sub { color: #666; margin: 4px 0 0; }
.bio-mark { cursor: pointer; }
.bio-mark:hover rect { filter: brightness(1.08); }
.adopt-dot { stroke: #fffdf6; stroke-width: 0.8; }
.quick-selected-ring { pointer-events: none; }
.adopt-legend { font-size: 12px; color: #8a7f6d; white-space: nowrap; margin-left: 4px; }
</style>
