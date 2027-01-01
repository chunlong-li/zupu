<template>
  <div class="tree-view">
    <div class="toolbar">
      <el-tag v-if="hasAncestors" size="small" effect="plain" type="info">含直系祖先链（单线到始祖）</el-tag>
      <MemberSearchLocate :members="visibleMembers" :all-members="members" :branches="branches" width="220px" @select="locateMember" />
      <el-button @click="zoomIn">放大</el-button>
      <el-button @click="zoomOut">缩小</el-button>
      <el-button @click="resetZoom">重置</el-button>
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
        <el-button size="small" :loading="exporting">导出<el-icon class="el-icon--right"><arrow-down /></el-icon></el-button>
        <template #dropdown>
          <el-dropdown-menu>
            <el-dropdown-item command="png300">🖼️ PNG（高清 · 300DPI）</el-dropdown-item>
            <el-dropdown-item command="svg">📐 SVG（矢量图）</el-dropdown-item>
            <el-dropdown-item command="svgPortrait">📐 SVG（内嵌头像）</el-dropdown-item>
            <el-dropdown-item command="svgFont">📐 SVG（内嵌字体）</el-dropdown-item>
            <el-dropdown-item command="svgPortraitFont">📐 SVG（内嵌头像 + 字体）</el-dropdown-item>
            <el-dropdown-item command="pdf">🖨️ PDF（打印用）</el-dropdown-item>
            <el-dropdown-item command="canvasPdf">♾️ 无限画布 PDF（整图一页）</el-dropdown-item>
            <el-dropdown-item command="pagedPrint" divided>🖨️ 分页打印（A3/A4 分页 · 卷轴 · 索引页）</el-dropdown-item>
          </el-dropdown-menu>
        </template>
      </el-dropdown>
      <el-button v-if="portraitLoad === 'thumb'" type="warning" @click="portraitLoad = 'full'">📷 加载原图</el-button>
      <el-button v-if="portraitLoad === 'off'" type="warning" @click="portraitLoad = 'thumb'">📷 加载缩略图</el-button>
      <el-tooltip :disabled="canManageQuickSetting" content="此开关在「系统设置 → 家族信息 → 方位快捷添加」（需理事长/超级管理员）" placement="top">
        <span class="quick-toggle">
          <el-switch v-model="quickAddEnabled" size="small" :loading="quickAddSaving" :disabled="!canManageQuickSetting" @change="onQuickAddToggle" />
          <span class="quick-toggle-label">方位快捷添加</span>
        </span>
      </el-tooltip>
      <TreeColorLegend />
      <span v-if="portraitLoad === 'off'" class="hint-noportrait">头像未加载</span>
      <span v-else class="hint">{{ quickMode ? '拖拽平移 · 滚轮缩放 · 点击头像选中，再点头像 / 查看资料打开资料卡' : '拖拽平移 · 滚轮缩放 · 点击头像查看详情' }}</span>
      <!-- 方位快捷添加：选中节点高亮圈由各视图在 SVG 里画（见 node 内） -->
      <span v-if="hasAdoptMark" class="adopt-legend" title="出继/入继、嗣孙文字与圆点颜色相同 = 同一次过继；兼祧在生父与每位嗣父下各挂一份，多条关系各用不同颜色">同色 = 同一次过继</span>
    </div>
    <LineageFilterBar :members="members" :ruzhui-hang-on="ruzhuiHangOn" @change="onLineageFilter" />

    <div class="canvas-wrap" ref="wrap" @wheel.prevent="onWheel" @pointerdown.prevent="onPointerDown" @click="onCanvasClick">
      <!-- 视口变换走外层 HTML stage 的 CSS transform（GPU 合成，拖动/缩放不再触发整棵 SVG 重排）。 -->
      <div class="tree-stage" ref="stageEl" :class="{ 'is-staging': stageMode }" :style="{ width: (stageMode ? contentW : svgW) + 'px', height: (stageMode ? contentH : svgH) + 'px' }">
      <svg :width="svgW" :height="svgH" ref="svg" class="tree-svg" :viewBox="stageMode ? `0 0 ${contentW} ${contentH}` : null" :class="{ 'tf-on': treeFontActive }" :style="treeFontStyle">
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
          <clipPath v-for="n in visiblePortraitNodes" :key="'clip'+(n._uid||n.id)" :id="'clip'+(n._uid||n.id)">
            <rect :x="n.x - 30" :y="n.y" :width="60" :height="60" rx="8" />
          </clipPath>
          <clipPath v-for="sn in visiblePortraitSpouseNodes" :key="'spclip'+sn.id" :id="'spclip'+sn.id">
            <rect :x="sn.x" :y="sn.y" :width="60" :height="60" rx="8" />
          </clipPath>
        </defs>
        <g ref="viewportG">
          <!-- 连线 -->
          <path v-for="(edge, i) in visibleEdges" :key="'e'+i" :d="edge.d" stroke="#8c5a3c" :stroke-width="edge.sep ? 1 : 1.5" :stroke-dasharray="edge.dashed ? '8,4' : 'none'" fill="none" :opacity="edge.sep ? 0.5 : 1" />
          <!-- 节点 -->
          <g v-for="n in visibleNodes" :key="n._uid || n.id" class="node-group"
             :class="{ 'is-dead': n.dead, 'is-daughter': Number(n.gender) === 2 }"
             :data-mid="n.id" :data-copy="(n._adoptOut || n._adoptCopy) ? 1 : 0"
             :data-parent-mid="n._parentMid || 0" :data-gender="n.gender" :data-dead="n.dead ? 1 : 0">
            <!-- 成员头像 -->
            <g class="node" @click.stop="onNodeClick(n)">
              <rect v-if="lineageWufuIds.has(n.id) || lineageJiuzuIds.has(n.id) || lineageHighlightIds.has(n.id)" :x="n.x - 37" :y="n.y - 7" :width="74" :height="74" rx="10" :fill="lineageJiuzuIds.has(n.id) ? '#7fc8a9' : (lineageWufuIds.has(n.id) ? '#f7c873' : 'none')" :fill-opacity="lineageWufuIds.has(n.id) || lineageJiuzuIds.has(n.id) ? 0.55 : 0" :stroke="lineageHighlightIds.has(n.id) ? '#d9534f' : 'none'" stroke-width="3" pointer-events="none" />
              <image v-if="n.portrait && portraitLoad !== 'off'" :href="portraitSrc(n.portrait)" :x="n.x - 30" :y="n.y" :width="60" :height="60" :clip-path="`url(#clip${n._uid||n.id})`" />
              <rect v-else :x="n.x - 30" :y="n.y" width="60" height="60" rx="8"
                :fill="n.nodeFill"
                :stroke="n.highlight ? '#d9534f' : n.nodeStroke" stroke-width="1.5" />
              <text v-if="!n.portrait" :x="n.x" :y="n.y + 37" text-anchor="middle" font-size="22" :fill="n.initialInk">{{ n.displayName?.charAt(0) }}</text>
              <!-- 已逝：头像左下角「卒」标（与性别底色正交；有头像时同样可见） -->
              <g v-if="n.dead" class="node-dead-badge" pointer-events="none"
                 :transform="`translate(${n.x - 30 + 1}, ${n.y + 60 - 1 - DEAD_MARK.size})`">
                <rect x="0" y="0" :width="DEAD_MARK.size" :height="DEAD_MARK.size" rx="3" :fill="DEAD_MARK.fill" />
                <text :x="DEAD_MARK.size / 2" :y="DEAD_MARK.size / 2 + 4" text-anchor="middle"
                  :font-size="DEAD_MARK.fontSize" font-weight="bold" font-family="Songti SC, SimSun, serif"
                  :fill="DEAD_MARK.ink">{{ DEAD_MARK.text }}</text>
              </g>
              <!-- 姓名竖排（头像左侧） -->
              <text v-for="(ch, ci) in n.nameChars" :key="'nc'+ci"
                :x="n.x - 42" :y="n.textStartY + ci * LINE_H" text-anchor="middle"
                class="node-name" :fill="n.dead ? NAME_INK.dead : NAME_INK.alive">{{ ch }}</text>
              <!-- 字辈竖排（名字下方） -->
              <text v-for="(ch, ci) in n.subChars" :key="'sc'+ci"
                :x="n.x - 42" :y="n.textStartY + n.nameChars.length * LINE_H + ci * SUB_LINE_H" text-anchor="middle"
                class="node-sub" fill="#8c5a3c">{{ ch }}</text>
              <!-- 方位快捷添加：选中态高亮圈（同人多份副本都圈出，方便定位） -->
              <rect v-if="isQuickSelected(n)" class="quick-selected-ring"
                :x="n.x - 33" :y="n.y - 3" width="66" height="66" rx="10"
                fill="none" stroke="#409eff" stroke-width="2.5" vector-effect="non-scaling-stroke" />
              <!-- 有传记：金色卷轴标记（旋转90°，上半露于方框上沿；点击弹出传记） -->
              <template v-if="n.has_bio">
              <g :transform="`translate(${n.x + 20} ${n.y}) rotate(90)`" class="bio-mark" @click.stop="openBio(n)">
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
            </g>
            <!-- 配偶头像 -->
            <g v-for="sn in n.spouseNodes" :key="sn.id" class="node" @click.stop="showSpouseDetail(sn)">
              <image v-if="sn.portrait && portraitLoad !== 'off'" :href="portraitSrc(sn.portrait)" :x="sn.x" :y="sn.y" :width="60" :height="60" :clip-path="`url(#spclip${sn.id})`" />
              <rect v-else :x="sn.x" :y="sn.y" :width="60" :height="60" rx="8"
                :fill="SPOUSE_NODE_COLORS.fill" :stroke="SPOUSE_NODE_COLORS.stroke" stroke-width="1.5" />
              <text v-if="!sn.portrait" :x="sn.x + 30" :y="sn.y + 37" text-anchor="middle" font-size="22" :fill="SPOUSE_NODE_COLORS.initial">{{ sn.name?.charAt(0) }}</text>
              <!-- 姓名竖排（头像右侧） -->
              <text v-for="(ch, ci) in sn.nameChars" :key="'spnc'+ci"
                :x="sn.x + 72" :y="sn.textStartY + ci * LINE_H" text-anchor="middle"
                class="node-name" :fill="SPOUSE_NODE_COLORS.ink">{{ ch }}</text>
              <!-- 类型竖排（名字下方）：女儿配偶写 入赘/女婿（未标=女婿），男性配偶写 正配/继配/侧室 -->
              <text v-for="(ch, ci) in sn.typeChars" :key="'sptc'+ci"                :x="sn.x + 72" :y="sn.textStartY + sn.nameChars.length * LINE_H + ci * SUB_LINE_H" text-anchor="middle"
                class="node-sub" :fill="SPOUSE_NODE_COLORS.initial">{{ ch }}</text>
              <!-- 有传记：金色卷轴标记（旋转90°，上半露于方框上沿；点击弹出传记） -->
              <template v-if="sn.has_bio">
              <g :transform="`translate(${sn.x + 50} ${sn.y}) rotate(90)`" class="bio-mark" @click.stop="openBioSpouse(sn)">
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
            </g>
          </g>
          <!-- 无嗣 / 迁居失联 / 出继·入继 标注（过继按关系配对同色） -->
          <g v-for="mk in visibleMarkers" :key="mk.id">
            <template v-if="mk.type === 'adoptdot'">
              <circle :cx="mk.x" :cy="mk.y" :r="mk.r" :fill="mk.color" class="adopt-dot"
                :data-mid="mk.mid" :data-copy="mk.copy" :data-rel="mk.relKey || null"><title>{{ mk.title }}</title></circle>
            </template>
            <template v-else>
              <text v-for="(ln, li) in mk.lines" :key="li" :x="mk.x" :y="mk.y + li * mk.lineH"
                text-anchor="middle" :font-size="mk.fs" class="node-mark" :fill="mk.color || '#8c5a3c'"
                :data-mid="mk.mid" :data-copy="mk.copy" :data-type="mk.type" :data-rel="mk.relKey || null">{{ ln }}</text>
            </template>
          </g>
        </g>
      </svg>
      </div>

      <!-- 方位快捷添加：公共叠加层 + 人物卡片 + 编辑/配偶弹窗 -->
      <QuickAddAround
        ref="quickRef"
        :members="members"
        :enabled="quickAddEnabled"
        :settings="quickSettings"
        :anchor-getter="getQuickAnchor"
        :open-profile="showMember"
        :refresh="refreshTree" />
    </div>

    <el-dialog v-model="dialogVisible" :title="current.name || (current.surname || '') + (current.given_name || '')" width="520px">
      <div v-if="current.id" class="member-card">
        <div class="dialog-header" v-if="current.portrait">
          <el-image :src="current.portrait" style="width:80px;height:80px;border-radius:8px" fit="cover" />
        </div>
        <div class="row"><span class="label">世代</span><span>{{ genLabel(current) }}</span></div>
        <div class="row"><span class="label">字辈</span><span>{{ current.generation_word || '—' }}</span></div>
        <div class="row"><span class="label">字/号</span><span>{{ current.zi || '—' }} / {{ current.hao || '—' }}</span></div>
        <div class="row"><span class="label">宗法</span><span>{{ current.clan_type }}</span></div>
        <div class="row"><span class="label">生卒</span><span>{{ formatLifeDates(current) }}</span></div>
        <div class="row" v-if="calcAge(current)"><span class="label">年龄</span><span>{{ calcAge(current) }}</span></div>
        <div class="row" v-if="current.spouses && current.spouses.length"><span class="label">配偶</span><span><span v-for="(s,i) in current.spouses" :key="s.id"><router-link :to="`/spouse/${s.id}`" class="sp-link">{{ s.name }}</router-link>（{{ spouseDisplayType(s, current.gender, '配') }}{{ spouseMaritalMark(s) ? '·' + spouseStatusLabel(s) : '' }}）<span v-if="i < current.spouses.length - 1">、</span></span></span></div>
        <div class="row" v-if="current.biography"><span class="label">生平</span><span class="bio-text">{{ current.biography }}</span></div>
      </div>
      <template #footer>
        <el-button @click="dialogVisible = false">关闭</el-button>
        <el-button type="primary" @click="goDetail(current)">查看详情</el-button>
        <el-button v-if="canEdit()" type="primary" @click="editMember(current)">编辑</el-button>
      </template>
    </el-dialog>

    <!-- 配偶弹窗 -->
    <el-dialog v-model="spouseDialogVisible" :title="currentSpouse.name" width="420px">
      <div v-if="currentSpouse.spouseId" class="member-card">
        <div class="dialog-header" v-if="currentSpouse.portrait">
          <el-image :src="currentSpouse.portrait" style="width:80px;height:80px;border-radius:8px" fit="cover" />
        </div>
        <div class="row"><span class="label">姓名</span><span>{{ currentSpouse.name }}</span></div>
        <div class="row"><span class="label">类型</span><span>{{ currentSpouse.type }}</span></div>
        <div class="row" v-if="currentSpouse.occupation"><span class="label">职业</span><span>{{ currentSpouse.occupation }}</span></div>
        <div class="row" v-if="currentSpouse.education"><span class="label">学历</span><span>{{ currentSpouse.education }}</span></div>
        <div class="row" v-if="calcAge(currentSpouse)"><span class="label">年龄</span><span>{{ calcAge(currentSpouse) }}</span></div>
      </div>
      <template #footer>
        <el-button @click="spouseDialogVisible = false">关闭</el-button>
        <el-button type="primary" @click="goSpouseDetail(currentSpouse)">查看详情</el-button>
      </template>
    </el-dialog>

    <!-- 编辑成员：与成员列表/资料页共用同一个弹窗（宗法/父母/兼祧归属规则只有一份） -->
    <MemberEditDialog
      v-model="editVisible"
      :member="editMemberRow"
      :members="members"
      :branches="branches"
      :family-surname="familySurname"
      :allow-foreign-surname="allowForeignSurname"
      :compound-surnames="compoundSurnames"
      @saved="onMemberSaved"
      @closed="onEditDialogClosed" />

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

    <!-- 新增成员后自动建号：初始密码弹窗 -->
    <AccountPwDialog v-model:visible="acctPw.visible" :name="acctPw.name" :password="acctPw.password" />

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
      title="宝塔式世系图"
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
import { groupChildrenByMother, motherGroupIndex, splitMotherGroups, extraMotherLinePlan, isFosterLineGroup, linePortX, sortSpousesByOrder, crossedTextBottom } from '../utils/spouseGroups'
import LineageFilterBar from '../components/LineageFilterBar.vue'
import { spouseMaritalMark, spouseStatusLabel, spouseOrderNo } from '../utils/spouseStatus'
import { spouseDisplayType, spouseTypeText } from '../utils/sonInLaw'
import { lineageParentId } from '../utils/lineage'
import { compareSiblings } from '../utils/rank'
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
import { formatLifeDates, normalizeDeathFields, isDeathMark , lunarTextToInput } from '../utils/dateFormat'
import { memberKnown, lostContactText, NO_HEIR } from '../utils/memberFlags'
import { adoptInMark, hasZu, zuMark, adoptMarksOf, adoptHangSlots, adoptHangTarget } from '../utils/adoptInfo'
import { isRuzhui, isChuzhui, ruzhuiMark, chuzhuiMark, decorateRuzhuiHang } from '../utils/ruzhui'
import { withDirectAncestors, hasDirectAncestors } from '../utils/directAncestors'
import AccountPwDialog from '../components/AccountPwDialog.vue'
import MemberEditDialog from '../components/MemberEditDialog.vue'
import QuickAddAround from '../components/QuickAddAround.vue'
import TreeColorLegend from '../components/TreeColorLegend.vue'
import { useQuickAddSetting } from '../utils/quickAdd'
import { detectCompoundSplit, confirmCompoundSurname } from '../utils/compoundSurname'
import { normalizeMemberGeneration } from '../utils/memberGeneration'
import { SPOUSE_NODE_COLORS, NAME_INK, DEAD_MARK, nodeColors, isDeceased } from '../utils/treePalette'
import { loadTreeColorSettings } from '../utils/treeColorSettings'

const router = useRouter()
const acctPw = ref({ visible: false, name: '', password: '' })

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
const branches = ref([])
const editMemberRow = ref(null)   // 公共编辑弹窗（MemberEditDialog）用的成员对象
const branchFilter = ref('all') // 'all' = 全部，'unassigned' = 未分房，数字 = 房支 id
const extraShowIds = ref([]) // 选择「不加入但显示」时额外显示的未分房后代 id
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
const familySurname = ref('')
const inferMother = ref(false)   // 無母歸正配（全域設定 mother_default，預設關）
// 外姓入谱开关（默认关）：开时世系图里的编辑弹窗也允许改姓
const allowForeignSurname = ref(false)
// 复姓表（后端下发）与「本次编辑是否已问过」的记忆
const compoundSurnames = ref([])
const originalFullName = ref('')
const compoundAsked = ref('')
const portraitLoad = ref('thumb') // 'off' | 'thumb' | 'full'
// 用构建版本号打破浏览器不可变缓存（头像更换后缩略图刷新）
const buildId = __BUILD_ID__ || 'dev'
function portraitSrc(url) {
  if (!url) return ''
  if (portraitLoad.value === 'full') return url
  return `/api/thumbnail?path=${encodeURIComponent(url)}&size=120&v=${buildId}`
}
const wrap = ref(null)
const svg = ref(null)
const viewportG = ref(null)
const stageEl = ref(null)
const zoom = ref(1)
const pan = reactive({ x: 40, y: 40 })
// 实时视口：拖动/缩放每帧只更新 SVG <g> 的 transform 属性（+ 快捷添加叠加层坐标），
// 不触发整棵节点树重渲染；pan/zoom 作为「已提交」视口供视野裁剪使用，按阈值节流提交。
const live = { x: 40, y: 40, z: 1 }
const stageMode = ref(false)   // 手势期间用 stage CSS transform（快）；静止/打印导出用旧式 <g transform>（精确）
const viewLive = reactive({ x: 40, y: 40, z: 1 })
const svgW = ref(1200)
const svgH = ref(800)
const contentW = ref(1000)
const contentH = ref(800)
const exportMode = ref('all') // 'all' | 'neiji' | 'waiji'
const exportAll = ref(false)   // 导出期间临时全量渲染（关闭视野内渲染，1000+ 人大树也要导全）
const waijiBoundaryY = ref(0) // 外纪/内纪分界线Y坐标
const dialogVisible = ref(false)
const editVisible = ref(false)
const spouseDialogVisible = ref(false)
const current = reactive({})
const currentSpouse = ref({})
const editForm = reactive({})
const clanTypes = ['本生', '嗣子', '兼祧', '入赘', '招赘', '出赘', '养子', '出继外姓']
// 十二时辰与日期快照（防止未修改的日期被二次换算）
const HOURS = ['子', '丑', '寅', '卯', '辰', '巳', '午', '未', '申', '酉', '戌', '亥']
const initBirthDate = ref('')
const initDeathDate = ref('')

const fatherCandidates = computed(() => {
  if (editForm.record_type === '外纪') {
    return members.value.filter(m => m.gender === 1)
  }
  return members.value.filter(m => m.gender === 1 && m.generation === editForm.generation - 1)
})
const motherCandidates = computed(() => {
  if (editForm.record_type === '外纪') {
    return members.value.filter(m => m.gender === 2)
  }
  return members.value.filter(m => m.gender === 2 && m.generation === editForm.generation - 1)
})

function genLabel(m) {
  if (m.record_type === '外纪') {
    const waiji = members.value.filter(x => x.record_type === '外纪')
    if (waiji.length > 0) {
      const minGen = Math.min(...waiji.map(x => x.generation))
      return `外纪${m.generation - minGen + 1}世`
    }
    return `外纪${m.generation + 1}世`
  }
  return `第${m.generation}世`
}

const waijiGenLabel = computed(() => {
  if (!editForm.generation) return '—'
  const waiji = members.value.filter(x => x.record_type === '外纪')
  if (waiji.length === 0) return `外纪${editForm.generation + 1}世`
  const base = Math.min(...waiji.map(x => x.generation))
  return `外纪${editForm.generation - base + 1}世`
})

const sonCandidates = computed(() => {
  return members.value.filter(m => m.id !== editForm.id)
})

const sonPositionText = computed(() => {
  if (!editForm.son_id) return ''
  const son = members.value.find(m => m.id === editForm.son_id)
  if (!son) return ''
  return `保存后 ${son.name || (son.surname||'')+(son.given_name||'')} 的生父将自动设为当前成员`
})

function onFatherChange(fid) {
  if (!fid) {
    if (editForm.record_type === '外纪') {
      editForm.generation = 0
    }
    return
  }
  const father = members.value.find(m => m.id === fid)
  if (father) {
    // 世代防御：父世代缺失/NaN 时绝不产出 NaN（NaN→JSON null→后端 0，会把成员写成 0 世）
    const fg = Number(father.generation)
    if (Number.isFinite(fg) && (editForm.record_type === '外纪' || fg > 0)) {
      editForm.generation = Math.max(editForm.record_type === '外纪' ? 0 : 1, Math.trunc(fg) + 1)
    }
  }
}

function onSonChange(sid) {
  if (!sid) {
    if (editForm.record_type === '外纪') {
      editForm.generation = 0
    }
    return
  }
  const son = members.value.find(m => m.id === sid)
  if (son) {
    const sg = Number(son.generation)
    if (Number.isFinite(sg)) {
      if (editForm.record_type === '外纪') editForm.generation = Math.max(0, Math.trunc(sg) - 1)
      else if (Math.trunc(sg) - 1 >= 1) editForm.generation = Math.trunc(sg) - 1
      else editForm.generation = 1
    }
  }
}

function onRecordTypeChange(val) {
  if (val === '外纪') {
    editForm.father_id = 0
    editForm.son_id = 0
    editForm.generation = 0
  } else {
    editForm.father_id = 0
    editForm.son_id = 0
    editForm.generation = null
  }
}

const AVATAR = 60     // 头像宽高
const GAP_S = 0        // 头像间距（成员与配偶之间，0=紧贴）
const GAP_F = 40       // 家庭单元间距
const NODE_H = 100     // 单个节点总高（头像+文字）
const GEN_GAP = 50     // 世代间垂直间距
const WAIGI_GAP = 80   // 外纪/内纪分界间距
const LEAF_SPACING = 170  // 叶子槽位横向宽度
const SIDE_MARGIN = 60
const TOP_MARGIN = 40
const NAME_W = 24     // 头像侧边竖排文字列宽（一列一字）
const LINE_H = 16     // 竖排名字每字行高
const SUB_LINE_H = 13 // 竖排字辈/类型每字行高

// 配偶列表：按婚次（第 1 任、第 2 任…）排列；没有婚次的老数据仍按 正配→继配→侧室 兜底
function spouseList(m) {
  return sortSpousesByOrder((m.spouses || [])
    .filter(s => s.type === '正配' || s.type === '继配' || s.type === '侧室'))
}

// 字符串拆成字符数组（处理代理对，保证竖排每字一列）
function toChars(s) {
  return Array.from(String(s || ''))
}

// 家庭单元宽度（成员名在左 + 成员头像 + 各配偶头像及其右侧名字）
function unitWOf(m) {
  const spCount = spouseList(m).length
  return NAME_W + AVATAR + spCount * (AVATAR + NAME_W) + (spCount ? (spCount - 1) * GAP_S : 0)
}

// 兄弟长幼排序：先按母亲分组（同父不同母的子女必须连续，连线才能分开且不交叉），
// 组内按统一口径 utils/rank.js（排行 → 出生 → id）。
function sortSiblings(arr, father) {
  const mg = (m) => {
    if (!father) return 0
    return motherGroupIndex(m, father, { spouses: spouseList(father), allSpouses: father.spouses || [], infer: inferMother.value })
  }
  arr.sort((a, b) => mg(a) - mg(b) || compareSiblings(a, b))
}

// 宝塔式：正配/直连基准横杠 → 继配/侧室（兼祧嗣父线）横杠的间距。
// 每条额外线按「该组自己的子女数」递增：base 16 + 4 * min(孩子数, 6)，即 1/3/6 个孩子 = 20/28/40px。
// 空间不够时只下移该节点的子嗣子树（父节点不动）；没有额外线的节点坐标保持不变。
const SPOUSE_EXTRA_GAP = 16          // 额外横线间距基础值（px）
const SPOUSE_EXTRA_GAP_PER_CHILD = 4 // 该组每多 1 个孩子再加大（px）
const SPOUSE_EXTRA_GAP_CHILD_CAP = 6 // 孩子数封顶，避免多子分支把树拉得过高
const SPOUSE_TOP_HEADROOM = 16       // 最上层额外横线到配偶竖排文字的安全余量
const CHILD_LINE_END = 4             // 子女竖线收在头像上沿上方 4px
const CHILD_RISER_MIN = 16           // 横杠 → 子女竖线末端至少留出的可见竖线长度（否则看起来像没竖线）

// 某一组（继配/侧室/兼祧嗣父线）的横线间距：基础值 + 按该组孩子数递增（封顶）
function spouseExtraGapFor(kidCount) {
  const n = Math.max(0, Number(kidCount) || 0)
  return SPOUSE_EXTRA_GAP + SPOUSE_EXTRA_GAP_PER_CHILD * Math.min(n, SPOUSE_EXTRA_GAP_CHILD_CAP)
}

// 按各组自己的间距从基准横杠往上铺额外层（不再把多余空间平均摊到每一层，
// 这样「孩子多的组间距更大」不会被基准横杠默认位置掩盖）。
function planExtraLayersByGaps(gaps, baseY, topY) {
  if (!gaps.length) return { ys: [] }
  let y = baseY
  const ys = []
  for (const g of gaps) { y -= g; ys.push(y) }
  // 最上层横线不得越过文字避让边界；正常由 wantBaseBarY 保证，万一基准线被子女约束压低则回退
  if (ys[ys.length - 1] < topY - 1e-6) return null
  return { ys }
}

// 取某节点的同父不同母分组 + 额外线端口（纵向留白与最终画线共用，避免两处口径漂移）
function spouseLineDataOf(n, kidNodeOf) {
  const allKids = (n.children || []).map(k => ({ k, kn: kidNodeOf(n, k) })).filter(x => x.kn)
  const out = { allKids, groups: [], baseKids: [], extraInfos: [], baseBarYDefault: n.y + NODE_H + GEN_GAP / 2 }
  if (!allKids.length) return out
  const spList = spouseList(n)
  const rawGroups = groupChildrenByMother(n.children, n, {
    spouses: spList, allSpouses: n.spouses || [], infer: inferMother.value
  })
  const groups = rawGroups.map(g => ({
    si: g.si,
    line: g.line,
    spouse: g.spouse,
    kids: g.children.map(c => ({ k: c, kn: kidNodeOf(n, c) })).filter(x => x.kn)
  })).filter(g => g.kids.length)
  const { base, extras } = splitMotherGroups(groups)
  const fx = n.x
  const fyBottom = n.y + AVATAR
  out.groups = groups
  out.baseKids = base.flatMap(g => g.kids)
  out.extraInfos = extras.map(g => {
    const sn = n.spouseNodes[g.si]
    return {
      g,
      // 嗣父线（无配偶端口时）从父亲右侧另起一条竖线，与生父线分开
      port: sn ? { x: sn.x + AVATAR / 2, y: sn.y + AVATAR } : { x: isFosterLineGroup(g) ? linePortX(g.kids.map(k => k.kn.x), fx) : fx, y: fyBottom },
      kids: g.kids,
      xs: g.kids.map(c => c.kn.x)
    }
  })
  return out
}

// 额外线需要的纵向空间：上界 topY、基准横杠 wantBaseBarY、子嗣约束 maxBaseBarY。
// 额外层按各组孩子数算间距；无额外线的节点仍沿用原有口径（坐标/连线逐项不变）。
function spouseLineBaseMetrics(n, lineData) {
  const { allKids, baseKids, extraInfos, baseBarYDefault } = lineData
  const fx = n.x
  const fyBottom = n.y + AVATAR
  // 配偶竖排文字列（x=列中心）：姓名向下 n 行、类型/婚姻状态括注再向下 t 行。
  // 旧口径（bottomLoose）多算一行，是 1.4.3 起沿用的保守值；实际墨迹见 bottomInk
  //（最后一行基线 + 4）——只用来判断某条横线是否真的压到文字，以及旧口径不够用时的兜底重算。
  const spouseTextCols = (n.spouseNodes || []).map(sn => ({
    x: sn.x + 72,
    bottomLoose: sn.textStartY + sn.nameChars.length * LINE_H + sn.typeChars.length * SUB_LINE_H + 4,
    bottomInk: sn.textStartY + sn.nameChars.length * LINE_H + Math.max(0, sn.typeChars.length - 1) * SUB_LINE_H + 4
  }))
  const extraSpans = extraInfos.map(info => {
    const xs = info.xs.length ? info.xs : [info.port.x]
    return { x1: Math.min(info.port.x, ...xs), x2: Math.max(info.port.x, ...xs) }
  })
  // 端口竖线本身也占一列（x=端口）：只避让额外横线/端口真正经过的文字列
  const extraPortSpans = extraInfos.map(info => ({ x1: info.port.x, x2: info.port.x }))
  const extraTopY = (key) => Math.max(fyBottom,
    ...extraInfos.map(i => i.port.y),
    crossedTextBottom(spouseTextCols.map(c => ({ x: c.x, bottom: c[key] })), [...extraSpans, ...extraPortSpans])) + 2
  let topY = extraTopY('bottomLoose')

  // 基准横杠会经过的文字列（老画法：父中心 ↔ 本组子女）；单子直连没有横杠
  let baseSpan = null
  if (baseKids.length) {
    const xs = baseKids.map(x => x.kn.x)
    if (!(baseKids.length === 1 && Math.abs(xs[0] - fx) < 0.5)) {
      baseSpan = { x1: Math.min(fx, ...xs), x2: Math.max(fx, ...xs) }
    }
  }
  const baseTextBottom = baseSpan
    ? crossedTextBottom(spouseTextCols.map(c => ({ x: c.x, bottom: c.bottomInk })), [baseSpan])
    : -Infinity
  const maxBaseBarY = Math.min(...allKids.map(x => x.kn.y - 4)) - 2
  // 每条额外线到下方那条线的间距（各自按本组子女数递增）；最上层再留一份固定余量
  const extraGaps = extraInfos.map(info => spouseExtraGapFor(info.kids.length))
  const extraRoom = extraGaps.reduce((a, b) => a + b, 0) + (extraInfos.length ? SPOUSE_TOP_HEADROOM : 0)
  const needBaseBarY = (ty) => {
    let y = baseBarYDefault
    if (Number.isFinite(baseTextBottom)) y = Math.max(y, baseTextBottom + 2)
    if (extraInfos.length) y = Math.max(y, ty + extraRoom)
    return y
  }
  let wantBaseBarY = needBaseBarY(topY)
  // 旧口径装不下（典型：配偶竖排多了「（卒/改适）」状态括注）→ 用实际墨迹再算一次；
  // 只把基准横杠往下让一点，不急着回退成父亲单线（无母亲信息老数据在更早的分支已返回）
  if (wantBaseBarY > baseBarYDefault) {
    const inkTopY = extraTopY('bottomInk')
    const inkBaseBarY = needBaseBarY(inkTopY)
    if (inkBaseBarY < wantBaseBarY) { topY = inkTopY; wantBaseBarY = inkBaseBarY }
  }
  return { topY, wantBaseBarY, maxBaseBarY, fx, fyBottom, extraGaps }
}

const hasAncestors = computed(() => hasDirectAncestors(withDirectAncestors(members.value, visibleMembers.value, { ruzhuiHangOn: ruzhuiHangOn.value, dualHang: adoptionDualHangOn.value }))) // 本地房支筛选补的直系祖先链时界面注明
const hasAdoptMark = computed(() => visibleMembers.value.some(m => Array.isArray(m.adoptions) && m.adoptions.length > 0))

const nodes = computed(() => {
  // 入赘挂岳父（显示层，不改库）：给推断到岳父的入赘者副本写 _ruzhui_father_id 与显示世代
  const withAnc = withDirectAncestors(members.value, visibleMembers.value, { ruzhuiHangOn: ruzhuiHangOn.value, dualHang: adoptionDualHangOn.value })
  const list = applyLineageFilter(ruzhuiHangOn.value ? decorateRuzhuiHang(withAnc, members.value, { mergeWife: true }) : withAnc)
  if (!list.length) return []

  // 1. 建索引 + 挂父子
  const byId = new Map()
  list.forEach(m => byId.set(m.id, { ...m, children: [] }))
  const roots = []
  // 出继/入继/兼祧：每个成员在树上有 1~N 份同人节点
  //   本人那份挂在承嗣父（主嗣父）/ 生父下；生父下另挂「出继」副本；兼祧其余每位本谱嗣父下各挂一份副本。
  // 子嗣按 lineage_side 挂到父亲对应的那一份（生父线 → 生父支那份；嗣父线 → 本人那份 = 主嗣父位），
  // 每个子嗣只挂一份（见 utils/adoptInfo 的 adoptHangSlots / adoptHangTarget）。
  const posOf = new Map()   // 成员 id → { self, bio }（bio = 独立的生父支副本，没有 = null）
  const holders = []        // 本人 + 各副本（都可能有子嗣：兄弟排序、连线都要遍历）
  const pending = []        // { node, fatherId, rel }，第二遍按位挂
  byId.forEach(node => {
    const bioId = lineageParentId(node) // 无生父时取生母（女性成员生女儿）
    const hang = adoptHangSlots(node, id => byId.has(id))
    // 配对颜色：同一条 member_adoptions 关系在生父侧「出继」与承嗣父侧「入继」同色
    const adoptMarks = adoptMarksOf(node)
    const inMark = () => adoptInMark(node, bioId > 0)
    const inFields = (p) => ({
      _inMark: inMark(),
      _inColor: p ? p.color : '',
      _adoptPrimaryKey: p ? p.key : adoptMarks.primaryKey,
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
        // 同一件事两面看：同族之间叫「入继」（承嗣父侧）/「出继」（生父侧）；
        // 生父在谱外（外姓、外族）进来的，是「收养」，不叫入继
        if (s.point) Object.assign(node, inFields(s.point))
        else if (!hang.plan.primary && hasZu(node)) Object.assign(node, inFields(null), { _inMark: zuMark(node), _inColor: adoptMarks.color })
        node._outMark = node._outMark || ''
        if (s.roomId > 0) pos.rooms.set(s.roomId, node)
        pending.push({ node, fatherId: s.fatherId, rel: s.rel, roomId: Number(node.lineage_adoption_id) || 0 })
      } else if (s.slot === 'bio') {
        // 生父支那份（同名同人副本 + 「出继」标记）；挂本线子嗣，不整支复制
        const cp = {
          ...node, children: [], _outMark: '出继', _inMark: '',
          _outColor: hang.plan.primary.color, _adoptOut: true,
          _adoptPrimaryKey: hang.plan.primary.key, _adoptDots: adoptMarks.dots,
          _uid: node.id + '-out'
        }
        pos.bio = cp
        holders.push(cp)
        pending.push({ node: cp, fatherId: s.fatherId, rel: s.rel, roomId: Number(node.lineage_adoption_id) || 0 })
      } else {
        // 兼祧其余每位本谱承嗣父：同人副本（用自己的关系颜色）
        const cp = {
          ...node, children: [], _outMark: '',
          _inMark: inMark(), _inColor: s.point.color, _adoptPrimaryKey: s.point.key, _adoptDots: adoptMarks.dots,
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
  // 兜底成根的那一份没有父节点：父位记 0（页面/测试用 data-parent-mid 方便核对）
  roots.forEach(r => { r._parentMid = r._parentMid || 0 })
  holders.forEach(node => sortSiblings(node.children, node))
  roots.sort((a, b) => a.generation - b.generation || a.id - b.id)
  // 兜底：数据成环 / 父位异常导致没挂上的那一份也别丢人 → 当根
  {
    const reach = new Set()
    const walk = (n) => { if (reach.has(n)) return; reach.add(n); (n.children || []).forEach(walk) }
    roots.forEach(walk)
    holders.forEach(n => { if (!reach.has(n)) { roots.push(n); walk(n) } })
  }

  // 全部节点（含生父下的「出继」副本 —— 它不在 byId 里，必须一起参与布局和绘制）
  const allNodes = []
  const collect = (n) => { allNodes.push(n); (n.children || []).forEach(collect) }
  roots.forEach(collect)

  // 2. tidy 布局：父 = 首末子中心的中点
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
  let base = 0
  roots.forEach(r => {
    layout(r)
    const w = r.max - r.min
    const shift = base - r.min
    shiftSubtree(r, shift)
    base += (w + 1) + 1
  })

  // 3. 同世代横向解重叠（迭代到收敛）。
  // 解重叠会平移子树（不动祖先），父居中重算（3.5）又会移动父节点到子女中点、可能撞同世代旁支；
  // 两者相互影响，故反复交替直到某轮无重叠。
  const minGen = Math.min(...list.map(m => m.generation))
  const maxGen = Math.max(...list.map(m => m.generation))
  const MIN_GAP = 30
  const genList = (g) => allNodes.filter(n => n.generation === g).sort((a, b) => a.center - b.center)
  const resolveOverlap = () => {
    let moved = false
    for (let g = minGen; g <= maxGen; g++) {
      let rightEdge = -Infinity
      genList(g).forEach(n => {
        const uw = unitWOf(n)
        const left = n.center * LEAF_SPACING - NAME_W - AVATAR / 2
        const right = left + uw
        if (left < rightEdge + MIN_GAP) {
          const d = (rightEdge + MIN_GAP - left) / LEAF_SPACING
          const moveSub = (nd, delta) => {
            nd.center += delta
            nd.children.forEach(c => moveSub(c, delta))
          }
          moveSub(n, d)
          moved = true
          // 平移后真实右边界 = right + d*LEAF_SPACING。旧写法在重叠量 > 节点宽时会把右边界多算，
          // 连续多个重叠节点时指数放大（1000+ 宽树坐标可达 1e35，整棵树看不见）。
          // 仅在旧算法明显失真（每个节点多算 > 1000px）时改用真实右边界，正常小重叠保持既有布局不变。
          const step = d * LEAF_SPACING
          const oldRightEdge = rightEdge + MIN_GAP + step
          const trueRightEdge = right + step
          rightEdge = (oldRightEdge - trueRightEdge > 1000) ? trueRightEdge : oldRightEdge
        } else {
          rightEdge = Math.max(rightEdge, right)
        }
      })
    }
    return moved
  }
  // 3.5 父居中：父 center = 首末子女 center 中点（自底向上）
  const recenterParents = () => {
    let changed = false
    for (let g = maxGen; g >= minGen; g--) {
      genList(g).forEach(n => {
        if (!n.children.length) return
        const cs = n.children.map(c => c.center)
        const nc = (Math.min(...cs) + Math.max(...cs)) / 2
        if (Math.abs(nc - n.center) > 1e-6) { n.center = nc; changed = true }
      })
    }
    return changed
  }
  for (let iter = 0; iter < 20; iter++) {
    const a = resolveOverlap()   // 先拉开同世代重叠
    const b = recenterParents()  // 再让父居中于子女
    if (!a && !b) break          // 收敛
  }

  // 4. 计算坐标（n.x = 成员头像中心；spouseNodes[].x = 配偶头像左上角）
  const result = []
  allNodes.forEach(m => {
    const displayName = m.name || (m.surname || '') + (m.given_name || '')
    const spList = spouseList(m)
    const unitW = unitWOf(m)
    // 成员头像中心（单元左边界 = 名字区 + 头像中心 - 头像/2）
    const cx = m.center * LEAF_SPACING + SIDE_MARGIN
    const y = TOP_MARGIN + (m.generation - minGen) * (NODE_H + GEN_GAP)

    // 配偶头像：紧贴成员头像右侧，每个配偶头像后跟其名字区，依次右移
    const spNodes = spList.map((s, si) => {
      const spName = s.name || (s.surname || '') + (s.given_name || '')
      const nameChars = toChars(spName)
      // 名分 + 括注：女儿配偶写 入赘/女婿（未标=女婿）+（卒）；男性配偶写 正配/继配/侧室
      const typeText = spouseTypeText(s, '配', m.gender)
      const typeChars = toChars(typeText)
      // 竖排文字块：首字 baseline 补偿 12px，使姓氏文字顶部与头像顶部对齐
      const startY = y + 12
      return {
        id: `sp_${m.id}_${s.id}`,
        spouseId: s.id,
        name: spName,
        type: spouseDisplayType(s, m.gender, '配'),
        typeText,
        maritalStatus: s.marital_status || '',
        maritalLabel: spouseStatusLabel(s),
        spouseOrder: spouseOrderNo(s, si),
        portrait: s.portrait || '',
        birth_gregorian: s.birth_gregorian || '',
        death_gregorian: s.death_gregorian || '',
        occupation: s.occupation || '',
        education: s.education || '',
        has_bio: !!s.has_bio,
        x: cx + AVATAR / 2 + si * (AVATAR + NAME_W + GAP_S),
        y: y,
        nameChars,
        typeChars,
        textStartY: startY
      }
    })

    const nameChars = toChars(displayName)
    const genLabel = m.record_type === '外纪' ? '' : (m.generation_word || `第${m.generation}世`)
    const subChars = toChars(genLabel)
    // 竖排文字块：首字 baseline 补偿 12px，使姓氏文字顶部与头像顶部对齐
    const startY = y + 12

    // 坐标也写回原始节点：children 里存的就是这些原始对象，
    // 连线要用它们自己的 x/y（出继副本与本人同 id，不能按 id 反查）
    m.x = cx
    m.y = y
    m.textStartY = startY
    m.unitW = unitW

    const dead = isDeceased(m)
    const colors = nodeColors(m.gender, dead)
    result.push({
      ...m, x: cx, y, unitW,
      _parentMid: m._parentMid || 0,
      _src: m,      // 布局节点 ← 原树节点（兼祧多副本同 id，连线按对象身份找对应节点）
      dead,
      nodeFill: colors.fill,
      nodeStroke: colors.stroke,
      initialInk: colors.initial,
      sub: m.record_type === '外纪' ? '' : (m.generation_word || `第${m.generation}世`),
      highlight: false,
      displayName,
      nameChars,
      subChars,
      textStartY: startY,
      spouseNodes: spNodes
    })
  })

  // 4.5 外纪世代编号：外纪一世、外纪二世...
  const waijiNodes = result.filter(n => n.record_type === '外纪')
  if (waijiNodes.length > 0) {
    const waijiMinGen = Math.min(...waijiNodes.map(n => n.generation))
    waijiNodes.forEach(n => {
      const wjNum = n.generation - waijiMinGen + 1
      n.sub = `外纪${wjNum}世`
      n.subChars = toChars(`外纪${wjNum}世`)
    })
  }

  // 4.6 外纪/内纪分界：在内纪节点前插入间距
  const hasWaiji = result.some(n => n.record_type === '外纪')
  const hasNeiji = result.some(n => n.record_type === '内纪')
  let boundaryY = 0
  if (hasWaiji && hasNeiji) {
    const waijiBottom = Math.max(...result.filter(n => n.record_type === '外纪').map(n => n.y + NODE_H))
    const neijiTop = Math.min(...result.filter(n => n.record_type !== '外纪').map(n => n.y))
    // 外纪延伸到内纪世代区域时，动态增加间距（避免虚线贴到内纪头像）
    const overlap = waijiBottom - neijiTop  // >0 表示外纪伸入内纪领空
    const totalGap = Math.max(WAIGI_GAP, overlap * 2 + WAIGI_GAP)
    boundaryY = waijiBottom + totalGap / 2
    waijiBoundaryY.value = boundaryY
    result.forEach(n => {
      if (n.record_type !== '外纪') {
        n.y += totalGap
        n.textStartY += totalGap
        n.spouseNodes.forEach(sn => {
          sn.y += totalGap
          sn.textStartY += totalGap
        })
      }
    })
  } else {
    waijiBoundaryY.value = 0
  }

  // 4.7 需要额外配偶横线（继配/侧室/兼祧嗣父线）的节点：只把它的子嗣子树向下挪，父节点不动。
  // 目标：各额外横线按本组子女数递增（spouseExtraGapFor）排开；split 模式在基准线下方另画的本组
  // 横杠也按同样层距排开，并且横杠 → 子节点顶之间要留出可见竖线（CHILD_RISER_MIN）。
  // 无额外线的节点不会进入这里。
  // 注意：多个祖先都有需求时位移累加，整支一起下移，代数之间的相对几何保持不变。
  {
    const bySrcForShift = new Map()
    const listByIdForShift = {}
    result.forEach(n => {
      if (n._src) bySrcForShift.set(n._src, n)
      ;(listByIdForShift[n.id] = listByIdForShift[n.id] || []).push(n)
    })
    const nearestForShift = (parent, id) => {
      const cands = listByIdForShift[id]
      if (!cands || !cands.length) return null
      if (cands.length === 1) return cands[0]
      let best = cands[0]
      let bd = Infinity
      for (const c of cands) {
        const d = Math.abs(c.x - parent.x) + Math.abs(c.y - parent.y)
        if (d < bd) { bd = d; best = c }
      }
      return best
    }
    // 与 edges 的 kidNodeOf 同口径：优先按对象身份，找不到再按 id 取最近副本
    const kidOfResult = (parent, k) => bySrcForShift.get(k) || nearestForShift(parent, k && k.id)
    const extraDrop = new Map()
    for (const n of result) {
      if (!n.children || !n.children.length) continue
      const ld = spouseLineDataOf(n, kidOfResult)
      if (!ld.allKids.length) continue
      // 与 edges 里单组直连的老画法保持一致：这类节点不会画额外层
      if (ld.groups.length === 1 && ld.groups[0].si < 0) continue
      if (!ld.extraInfos.length) continue
      const metrics = spouseLineBaseMetrics(n, ld)
      // 额外横线会压到正配父竖线时走 split 模式（在基准线下方另画本组横杠），需要更多下方空间。
      // split 横杠按各自的组距依次往下错开；最后一根横杠到子女竖线末端至少 CHILD_RISER_MIN。
      let splitRoom = 0
      if (ld.baseKids.length) {
        for (const info of ld.extraInfos) {
          const xs = info.xs.length ? info.xs : [info.port.x]
          const lo = Math.min(info.port.x, ...xs)
          const hi = Math.max(info.port.x, ...xs)
          if (n.x >= lo - 0.5 && n.x <= hi + 0.5) splitRoom += spouseExtraGapFor(info.kids.length)
        }
      }
      const roomBelowBase = splitRoom + CHILD_LINE_END + CHILD_RISER_MIN
      const minChildY = Math.min(...ld.allKids.map(x => x.kn.y))
      const needChildY = metrics.wantBaseBarY + roomBelowBase
      const drop = Math.max(0, Math.ceil(needChildY - minChildY))
      if (drop > 0) extraDrop.set(n, drop)
    }
    if (extraDrop.size) {
      const walk = (treeNode, inherited) => {
        const rn = bySrcForShift.get(treeNode)
        if (!rn) return
        if (inherited) {
          rn.y += inherited
          rn.textStartY += inherited
          rn.spouseNodes.forEach(sn => { sn.y += inherited; sn.textStartY += inherited })
          if (rn._src) { rn._src.y = rn.y; rn._src.textStartY = rn.textStartY }
        }
        const next = inherited + (extraDrop.get(rn) || 0)
        ;(treeNode.children || []).forEach(c => walk(c, next))
      }
      roots.forEach(r => walk(r, 0))
    }
    // 额外线下移后，外纪若越过原来的虚线分界：只移动分界线本身（不动其它分支节点），
    // 保证没有额外线的分支坐标与改前一致。
    if (hasWaiji && hasNeiji && waijiBoundaryY.value > 0) {
      const wb = Math.max(...result.filter(n => n.record_type === '外纪').map(n => n.y + NODE_H))
      const nt = Math.min(...result.filter(n => n.record_type !== '外纪').map(n => n.y))
      if (wb + 20 > waijiBoundaryY.value) {
        waijiBoundaryY.value = (wb + 20 <= nt - 20) ? wb + 20 : (wb + nt) / 2
      }
    }
  }

  // 5. 整体水平居中（以单元左边界到右边界为准）
  const minX = Math.min(...result.map(n => n.x - NAME_W - AVATAR / 2))
  const maxX = Math.max(...result.map(n => n.x - NAME_W - AVATAR / 2 + n.unitW))
  const treeW = maxX - minX
  const wrapW = wrap.value ? wrap.value.clientWidth : 0
  const canvasW = Math.max(treeW + SIDE_MARGIN * 2, wrapW, 1000)
  const offset = (canvasW - treeW) / 2 - minX
  result.forEach(n => { n.x += offset; n.spouseNodes.forEach(sn => sn.x += offset) })

  // 6. 画布高度
  const maxY = Math.max(...result.map(n => n.y + NODE_H), 0) + 60
  const canvasH = Math.max(maxY, 400)

  // 内容尺寸（供自适应缩放/导出使用）；SVG 视口尺寸在 fitToView 里按可视区设置
  contentW.value = canvasW
  contentH.value = canvasH

  return result
})

// 无嗣 / 迁居失联 标注（画在成员头像正下方）
const markers = computed(() => {
  const res = []
  // 标注在「姓名竖排」左侧，一字一行；按「短语」分列（如「生殁葬失考」「子嗣失考」各占一列），
  // 单个短语超过 6 字再自行折列，避免一长条拖到屏幕外。
  const MK_FS = 11
  const MK_LH = 12
  const COL_W = 14
  const PER_COL = 6
  const toCol = (txt) => Array.from(String(txt || ''))
  const pushPhrases = (n, type, phrases, opts = {}) => {
    let col = 0
    phrases.forEach(ph => {
      const chars = toCol(ph)
      for (let i = 0; i < chars.length; i += PER_COL) {
        res.push({
          type,
          id: type + '_' + (n._uid || n.id) + '_' + col,
          mid: n.id,
          copy: (n._adoptOut || n._adoptCopy) ? 1 : 0,
          relKey: opts.relKey || '',
          x: n.x - 58 - col * COL_W,
          y: n.textStartY || (n.y + 12),
          lines: chars.slice(i, i + PER_COL),
          fs: MK_FS,
          lineH: MK_LH,
          color: opts.color || ''
        })
        col++
      }
    })
  }
  // 同色圆点：每个过继关系一个，放在标注文字下方，颜色与该关系两侧的文字相同
  const pushAdoptDots = (n, text, dots) => {
    if (!dots || !dots.length) return
    const x0 = n.x - 58
    const y0 = (n.textStartY || (n.y + 12)) + Math.min(toCol(text).length, PER_COL) * MK_LH + 2
    dots.forEach((d, i) => {
      res.push({
        type: 'adoptdot',
        id: 'adoptdot_' + (n._uid || n.id) + '_' + i,
        mid: n.id,
        copy: (n._adoptOut || n._adoptCopy) ? 1 : 0,
        relKey: d.key,
        x: x0 + (i - (dots.length - 1) / 2) * 8,
        y: y0,
        r: 2.6,
        color: d.color,
        title: d.title
      })
    })
  }
  nodes.value.forEach(n => {
    const noKids = !n.children || !n.children.length
    // 优先级：失考 > 出继/入继 > 无嗣（有失考就不再叠加其它标记）
    if (n.lost_contact) {
      pushPhrases(n, 'lost', lostContactText(memberKnown(n), !noKids, false).split('，'))
    } else if (n._outMark) {
      pushPhrases(n, 'out', [n._outMark], { color: n._adoptOut ? n._outColor : '', relKey: n._adoptOut ? n._adoptPrimaryKey : '' })
      if (n._adoptOut) pushAdoptDots(n, n._outMark, n._adoptDots)
    } else if (n._inMark) {
      pushPhrases(n, 'in', [n._inMark], { color: n._inColor, relKey: n._adoptPrimaryKey })
      pushAdoptDots(n, n._inMark, n._adoptDots)
    } else if (isRuzhui(n)) {
      pushPhrases(n, 'ruzhui', [ruzhuiMark(n)])
    } else if (isChuzhui(n)) {
      pushPhrases(n, 'chuzhui', [chuzhuiMark(n)])
    } else if (n.no_heir && noKids) {
      pushPhrases(n, 'noheir', [NO_HEIR])
    }
  })
  return res
})



// 所有配偶节点扁平列表（用于 defs clipPath）
const allSpouseNodes = computed(() => {
  const arr = []
  nodes.value.forEach(n => { n.spouseNodes.forEach(sn => arr.push(sn)) })
  return arr
})

// 连线：正交垂线（父底→竖线→横线串兄弟→各子竖线），避免交叉
const edges = computed(() => {
  const map = {}
  const listById = {}
  const bySrc = new Map()   // 原树节点 → 布局节点（同 id 多副本时按对象身份精确对应）
  nodes.value.forEach(n => {
    map[n.id] = n
    ;(listById[n.id] = listById[n.id] || []).push(n)
    if (n._src) bySrc.set(n._src, n)
  })
  // 同一个 id 可能有多个节点（出继副本 + 本人 + 兼祧各家副本）→ 优先按对象身份，
  // 找不到再退回「离父节点最近的那个」连线
  const nearest = (parent, id) => {
    const cands = listById[id]
    if (!cands || !cands.length) return map[id] || null
    if (cands.length === 1) return cands[0]
    let best = cands[0]
    let bd = Infinity
    for (const c of cands) {
      const d = Math.abs(c.x - parent.x) + Math.abs(c.y - parent.y)
      if (d < bd) { bd = d; best = c }
    }
    return best
  }
  const kidNodeOf = (parent, k) => bySrc.get(k) || nearest(parent, k.id)
  const result = []
  nodes.value.forEach(n => {
    if (!n.children || !n.children.length) return
    // 父头像中心（n.x 即中心）
    const fx = n.x
    const fyBottom = n.y + AVATAR
    // 按母亲分组（原配/继配子女分开连线）；正配/无母直连走老画法，继配/侧室在更高一层另画独立横线。
    // 分组/端口与 nodes 里的 4.4 留白共用 spouseLineDataOf，避免两处口径漂移。
    const ld = spouseLineDataOf(n, kidNodeOf)
    const { allKids, groups, baseKids, extraInfos } = ld
    if (!allKids.length) return

    // 现状（无母亲信息）：父头像底 → 竖 → 横杠 → 各子头像顶（与分组前逐像素一致）
    if (groups.length === 1 && groups[0].si < 0) {
      if (allKids.length === 1) {
        const kn = allKids[0].kn
        result.push({ d: `M${fx} ${fyBottom} L${fx} ${kn.y - 4}` })
      } else {
        const midY = n.y + NODE_H + GEN_GAP / 2
        const xs = allKids.map(x => x.kn.x)
        const minX = Math.min(...xs), maxX = Math.max(...xs)
        result.push({ d: `M${fx} ${fyBottom} L${fx} ${midY}` })
        result.push({ d: `M${minX} ${midY} L${maxX} ${midY}` })
        allKids.forEach(({ kn }) => result.push({ d: `M${kn.x} ${midY} L${kn.x} ${kn.y - 4}` }))
      }
      return
    }

    // 老画法的横杠高度（多配偶时若纵向不够，会在下面按实际墨迹/额外层需要下移；无母亲信息的老数据不会走到这里）
    const baseBarYDefault = ld.baseBarYDefault
    let baseBarY = baseBarYDefault
    const drawOldBar = (kids, barY = baseBarY) => {
      if (!kids.length) return
      if (kids.length === 1 && Math.abs(kids[0].kn.x - fx) < 0.5) {
        const kn = kids[0].kn
        result.push({ d: `M${fx} ${fyBottom} L${fx} ${kn.y - 4}` })
        return
      }
      const xs = kids.map(x => x.kn.x)
      const minX = Math.min(...xs), maxX = Math.max(...xs)
      result.push({ d: `M${fx} ${fyBottom} L${fx} ${barY}` })
      result.push({ d: `M${Math.min(minX, fx)} ${barY} L${Math.max(maxX, fx)} ${barY}` })
      kids.forEach(({ kn }) => result.push({ d: `M${kn.x} ${barY} L${kn.x} ${kn.y - 4}` }))
    }

    // 正配组（与无母直连组合并）走老画法；继配/侧室组在更高一层另画独立横线
    const metrics = spouseLineBaseMetrics(n, ld)
    const topY = metrics.topY
    const wantBaseBarY = metrics.wantBaseBarY
    baseBarY = Math.min(wantBaseBarY, metrics.maxBaseBarY)
    const minChildEnd = Math.min(...allKids.map(x => x.kn.y - CHILD_LINE_END))
    // 额外层间距：按各组「自己的孩子数」递增；nodes 里 4.7 已给需要的节点向下腾出空间。
    const extraGaps = extraInfos.length ? metrics.extraGaps : []
    const layerPlan = extraInfos.length
      ? planExtraLayersByGaps(extraGaps, baseBarY, topY)
      : { ys: [] }
    const buildExtraPlans = (baseY, ys) => {
      const ps = []
      for (let i = 0; i < extraInfos.length; i++) {
        const info = extraInfos[i]
        const p = extraMotherLinePlan({
          portX: info.port.x, kidXs: info.xs,
          baseX: baseKids.length ? fx : null,
          yH: ys[i], baseY,
          // split 模式的下层横杠先占位，下面按各组孩子数错开并校验竖线长度
          childBarY: baseY + 1
        })
        if (!p.ok) return null
        ps.push(p)
      }
      // split 模式：基准线下方本组横杠按各组自己的间距依次错开
      let cursor = baseY
      for (let i = 0; i < ps.length; i++) {
        if (ps[i].mode !== 'split') continue
        cursor += extraGaps[i]
        ps[i].childBarY = cursor
      }
      // 最后一根本组横杠到子女竖线末端必须留出可见竖线（修复 1230.10 的 2px 假竖线）
      if (cursor > baseY + 1e-9 && cursor + CHILD_RISER_MIN > minChildEnd + 1e-6) return null
      return ps
    }
    let plans = null
    if (extraInfos.length) {
      if (layerPlan) plans = buildExtraPlans(baseBarY, layerPlan.ys)
      if (!plans) {
        console.warn('[世系圖] 配偶连线空间不足，回退父亲单线', n.id, extraInfos.length)
        drawOldBar(allKids)
        return
      }
    }
    drawOldBar(baseKids)
    if (extraInfos.length) {
      extraInfos.forEach((info, i) => {
        const p = plans[i]
        const port = info.port
        result.push({ d: `M${port.x} ${port.y} L${port.x} ${p.y}` })
        result.push({ d: `M${p.x1} ${p.y} L${p.x2} ${p.y}` })
        if (p.mode === 'bar') {
          info.kids.forEach(({ kn }) => result.push({ d: `M${kn.x} ${p.y} L${kn.x} ${kn.y - 4}` }))
        } else {
          result.push({ d: `M${p.dropX} ${p.y} L${p.dropX} ${p.childBarY}` })
          result.push({ d: `M${p.barX1} ${p.childBarY} L${p.barX2} ${p.childBarY}` })
          info.kids.forEach(({ kn }) => result.push({ d: `M${kn.x} ${p.childBarY} L${kn.x} ${kn.y - 4}` }))
        }
      })
    }
  })
  // 外纪/内积分界线（虚线）
  if (waijiBoundaryY.value > 0) {
    const sepX1 = Math.min(...nodes.value.map(n => n.x - NAME_W - AVATAR / 2))
    const sepX2 = Math.max(...nodes.value.map(n => n.x - NAME_W - AVATAR / 2 + n.unitW))
    result.push({ d: `M${sepX1} ${waijiBoundaryY.value} L${sepX2} ${waijiBoundaryY.value}`, dashed: true, sep: true })
  }
  return result
})

// ===== 视野内渲染 =====
// 500 人时整棵树 1 万多个 DOM 节点，一次挂载明显卡；只渲染「当前视野 + 四周各留 400px」的节点与连线。
// pan/zoom 都是响应式的，拖动/缩放时自动重算；SVG 尺寸不变，缩放/拖动行为不变。
const VIEW_MARGIN = 400
const viewRect = computed(() => {
  const z = zoom.value || 1
  const w = svgW.value || 1200
  const h = svgH.value || 800
  return {
    x0: (0 - pan.x) / z - VIEW_MARGIN, y0: (0 - pan.y) / z - VIEW_MARGIN,
    x1: (w - pan.x) / z + VIEW_MARGIN, y1: (h - pan.y) / z + VIEW_MARGIN,
  }
})
const visibleNodes = computed(() => {
  if (exportAll.value) return nodes.value
  const r = viewRect.value
  return nodes.value.filter((n) => {
    const uw = n.unitW || 200
    return n.x + uw + 60 > r.x0 && n.x - 120 < r.x1 && n.y + NODE_H + 40 > r.y0 && n.y - 40 < r.y1
  })
})
const visibleSpouseNodes = computed(() => {
  const seen = new Set()
  const out = []
  visibleNodes.value.forEach((n) => {
    (n.spouseNodes || []).forEach((sn) => {
      if (seen.has(sn.id)) return
      seen.add(sn.id)
      out.push(sn)
    })
  })
  return out
})
// 连线包围盒只算一次（布局变化时才重算），pan/zoom 不再逐条正则解析
const edgeBoxes = computed(() => edges.value.map((e) => pathBounds(e.d)))
const visibleEdges = computed(() => {
  if (exportAll.value) return edges.value
  const r = viewRect.value
  const list = edges.value
  const boxes = edgeBoxes.value
  const out = []
  for (let i = 0; i < list.length; i++) {
    if (boundsHitRect(boxes[i], r)) out.push(list[i])
  }
  return out
})
// 无嗣/迁居失联/过继标注同样只渲染视野内的（之前 1000+ 人标注全量挂在 DOM）
const visibleMarkers = computed(() => {
  if (exportAll.value) return markers.value
  const r = viewRect.value
  return markers.value.filter((mk) => {
    const h = mk.type === 'adoptdot' ? 8 : (mk.lines ? mk.lines.length * mk.lineH + 4 : 12)
    return mk.x + 24 > r.x0 && mk.x - 24 < r.x1 && mk.y + h > r.y0 && mk.y - 24 < r.y1
  })
})
// 头像 clipPath 只给真的有头像且渲染中的节点（无头像节点不需要裁切路径）
const visiblePortraitNodes = computed(() => {
  if (portraitLoad.value === 'off') return []
  const list = exportAll.value ? nodes.value : visibleNodes.value
  return list.filter((n) => n.portrait)
})
const visiblePortraitSpouseNodes = computed(() => {
  if (portraitLoad.value === 'off') return []
  const list = exportAll.value ? allSpouseNodes.value : visibleSpouseNodes.value
  return list.filter((sn) => sn.portrait)
})

// ===== 实时视口（拖动/缩放优化）=====
// 每帧只写 <g> transform 属性 + 叠加层坐标；可见节点裁剪用「已提交」视口，
// 仅当视野快超出已渲染边距（VIEW_MARGIN）或缩放变化超过 15% 时提交一次并重算裁剪。
let viewFrame = 0
let wheelSettleTimer = 0
// 手势期间：只改外层 stage 的 CSS transform（相对已烘焙的 <g transform>），
// 组合后仍等于 live 视口；SVG 内部不重排。手势结束再 bakeView 把最终视口写回 <g>（矢量清晰）。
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
  const w = svgW.value || 1200
  const h = svgH.value || 800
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
    // 按钮缩放 / 搜索定位 / 适配 / 重置：立即按新视口裁剪
    pan.x = x; pan.y = y; zoom.value = z
  }
}
function scheduleWheelSettle() {
  if (wheelSettleTimer) clearTimeout(wheelSettleTimer)
  wheelSettleTimer = setTimeout(() => { wheelSettleTimer = 0; flushLiveView(true) }, 140)
}

// ===== 方位快捷添加（GitHub Issue #3）=====
// 系统设置开关 settings.tree_quick_add（默认关）：关着时点节点仍直接打开资料卡（改前行为）；
// 开着时点节点先选中（高亮 + 四方位按钮），再次点头像/「查看资料」/「编辑资料」才打开现有弹窗。
// 整套交互已抽到公共组件 QuickAddAround.vue + utils/quickAdd.js，宝塔式/纯文字/垂吊/垂丝/世代分层共用。
const quickSetting = useQuickAddSetting()
const { enabled: quickAddEnabled, saving: quickAddSaving, canManage: canManageQuickSetting, settings: quickSettings } = quickSetting
const quickRef = ref(null)
const quickMode = computed(() => quickAddEnabled.value && canEdit())

const selectedLayoutNode = computed(() => {
  const q = quickRef.value
  if (!q || !q.active || !q.selectedId) return null
  const list = nodes.value || []
  if (q.selectedKey) {
    const hit = list.find(n => String(n._uid || n.id) === String(q.selectedKey))
    if (hit) return hit
  }
  return list.find(n => Number(n.id) === Number(q.selectedId)) || null
})
// 方位按钮用「屏幕坐标叠加层」定位：随实时视口（viewLive）跟随节点，按钮文字不随缩放变小。
// 由 QuickAddAround 在它自己的 computed 里调用（anchor-getter），拖动/缩放时只重渲染叠加层，
// 不会带动整棵 SVG 节点树重渲染。
function getQuickAnchor() {
  const q = quickRef.value
  if (!q || !q.active || !q.selectedId) return null
  const n = selectedLayoutNode.value
  if (!n) return null
  const z = viewLive.z || 1
  const px = viewLive.x
  const py = viewLive.y
  const unitLeft = px + (n.x - NAME_W - AVATAR / 2) * z
  const unitRight = px + (n.x - NAME_W - AVATAR / 2 + (n.unitW || 0)) * z
  const aw = AVATAR * z
  return {
    card: { x: px + (n.x - AVATAR / 2) * z, y: py + n.y * z, w: aw, h: aw },
    unitLeft,
    unitRight,
    bounds: { w: svgW.value || 1200, h: svgH.value || 800 }
  }
}

function isQuickSelected(n) {
  return !!quickRef.value && quickRef.value.isSelected(n.id)
}
function clearQuickSelection() {
  if (quickRef.value) quickRef.value.clearSelection()
}
function onCanvasClick() {
  if (quickRef.value) quickRef.value.onCanvasClick()
}
function onNodeClick(n) {
  if (!quickMode.value) { showMember(n); return }
  if (quickRef.value) quickRef.value.onNodeClick(Number(n.id) || 0, String(n._uid || n.id))
}

// 工具栏开关（与系统设置页共用 tree_quick_add）：只允许理事长/超管切
async function onQuickAddToggle(val) {
  if (!canManageQuickSetting.value) return
  try {
    await quickSetting.save(val)
    if (!val) clearQuickSelection()
    ElMessage.success(val ? '已开启方位快捷添加：点击人物后四周出现添加按钮' : '已关闭方位快捷添加：点击人物直接打开资料卡')
  } catch (e) {
    quickAddEnabled.value = !val
    ElMessage.error('保存开关失败：' + (e?.response?.data?.error || e.message || '未知错误'))
  }
}

// 局部刷新：只重新拉成员/配偶数据，保留当前缩放与平移（不再 fitToView 重置视图）
async function refreshTree() {
  const { data } = await api.get('/members/with-spouses', { params: { include_ancestors: 1 } })
  members.value = data || []
  await nextTick()
}

// 普通编辑弹窗保存/关闭（快捷添加的保存后续处理在公共组件里）
async function onMemberSaved() {
  if (quickMode.value) await refreshTree()
  else await load()
}
function onEditDialogClosed(info) {
  if (info && info.saved) return
  if (editMemberRow.value && !editMemberRow.value.id) editMemberRow.value = null
}

async function load() {
  const { data } = await api.get('/members/with-spouses', { params: { include_ancestors: 1 } })
  members.value = data
  try {
    const fsData = await quickSetting.load()
    familySurname.value = fsData.family_surname || ''
    inferMother.value = !!fsData.mother_default
    ruzhuiHangOn.value = !fsData || fsData.ruzhui_hang_father_in_law !== false
    adoptionDualHangOn.value = !fsData || fsData.adoption_dual_hang !== false
    allowForeignSurname.value = !!fsData.allow_foreign_surname
    compoundSurnames.value = fsData.compound_surnames || []
  } catch (e) { /* ignore */ }
  try {
    const { data: brData } = await api.get('/branches')
    branches.value = brData || []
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

function showMember(n) { Object.assign(current, n); dialogVisible.value = true }
function goDetail(m) { dialogVisible.value = false; router.push(`/member/${m.id}`) }
function showSpouseDetail(sn) {
  currentSpouse.value = sn
  spouseDialogVisible.value = true
}

// 计算年龄（周岁/虚岁），接受成员或配偶对象；无出生日期返回空
function calcAge(o) {
  const b = (o?.birth_gregorian || '').trim()
  if (!b) return ''
  let by, bm = 1, bd = 1
  const mFull = b.match(/^(\d{4})-(\d{1,2})-(\d{1,2})/)
  const mYear = b.match(/^(\d{4})$/)
  if (mFull) { by = parseInt(mFull[1]); bm = parseInt(mFull[2]); bd = parseInt(mFull[3]) }
  else if (mYear) { by = parseInt(mYear[1]) }
  else return ''
  let cy, cm, cd
  const d = (o?.death_gregorian || '').trim()
  const dmFull = d.match(/^(\d{4})-(\d{1,2})-(\d{1,2})/)
  const dmYear = d.match(/^(\d{4})$/)
  if (dmFull) {
    cy = parseInt(dmFull[1]); cm = parseInt(dmFull[2]); cd = parseInt(dmFull[3])
  } else if (dmYear) {
    cy = parseInt(dmYear[1]); cm = 12; cd = 31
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
function goSpouseDetail(sn) { spouseDialogVisible.value = false; router.push(`/spouse/${sn.spouseId}`) }
function editMember(m) {
  // 用接口原始成员对象（含 adoptions），不走带布局字段的树节点副本
  const id = Number(m && m.id) || 0
  const raw = id ? (members.value || []).find(x => Number(x.id) === id) : null
  editMemberRow.value = raw || m || null
  originalFullName.value = `${(raw || m || {}).surname || ''}${(raw || m || {}).given_name || ''}`
  compoundAsked.value = ''
  dialogVisible.value = false
  editVisible.value = true
}

async function saveMember() {
  await convertDate()       // 出生换算
  await deathConvertDate()  // 卒年换算
  // 复姓检测（与成员管理里的编辑弹窗同一口径）：姓 1 字 + 名 2 字以上时弹一次；
  // 外姓入谱关闭 → 本族成员锁定本族姓，不弹。选「否」后同一次编辑不再重复问。
  if (allowForeignSurname.value) {
    const full = `${editForm.surname || ''}${editForm.given_name || ''}`
    const compound = detectCompoundSplit(editForm.surname, editForm.given_name, compoundSurnames.value)
    if (compound && compound !== compoundAsked.value && full !== originalFullName.value) {
      if (await confirmCompoundSurname(compound)) {
        editForm.surname = compound
        editForm.given_name = Array.from(String(editForm.given_name).trim()).slice(1).join('')
      } else {
        compoundAsked.value = compound
      }
    }
  }
  const payload = { ...editForm }
  // biography 是展示用的条目聚合文本；members.biography 原值在 biography_raw，编辑时原样回写
  if (Object.prototype.hasOwnProperty.call(editForm, 'biography_raw')) payload.biography = editForm.biography_raw || ''
  delete payload.biography_raw
  payload.name = (payload.surname || '') + (payload.given_name || '')
  // 卒年规范化：留空=在世；"已逝"等标记转存 death_era
  normalizeDeathFields(payload)
  // 世代防御（提交前）：内纪必须 ≥1 的整数；NaN/''/0 → 编辑保留原值 / 新增拦住并提示
  const genCheck = normalizeMemberGeneration(payload, { old: (members.value || []).find(x => Number(x.id) === Number(editForm.id)) || null })
  if (genCheck.blocked) { ElMessage.warning(genCheck.message); return }
  if (genCheck.message) ElMessage.warning(genCheck.message)
  // 日期由换算函数写入；日历口径要入库，决定详情页/行傳按农历还是公历显示
  delete payload.birth_date
  delete payload.death_date
  let r
  if (editForm.id) { r = await api.put(`/members/${editForm.id}`, payload) }
  else { r = await api.post('/members', payload) }
  if (r.data && r.data.draft) { editVisible.value = false; ElMessage.success(r.data.message || '已提交审核'); return }
  editVisible.value = false
  if (r?.data?.account_password) {
    acctPw.value = { visible: true, name: r.data.name || editForm.name || '', password: r.data.account_password }
  } else {
    ElMessage.success('已保存')
  }
  load()
}

async function convertDate() {
  const d = (editForm.birth_date || '').trim()
  if (d && d === initBirthDate.value) return
  if (!d) {
    editForm.birth_gregorian = ''
    editForm.birth_lunar = ''
    editForm.birth_ganzhi = ''
    editForm.birth_era = ''
    return
  }
  // 只填年份（YYYY）→ 直接存年份，不转换月日
  const mYear = d.match(/^(\d{4})$/)
  if (mYear) {
    editForm.birth_gregorian = mYear[1]
    editForm.birth_lunar = ''
    editForm.birth_ganzhi = ''
    editForm.birth_era = ''
    return
  }
  const m = d.match(/^(\d{4})-(\d{2})-(\d{2})$/); if (!m) return
  if (editForm.birth_calendar === 'lunar') {
    const { data } = await api.get(`/lunar/to-solar?y=${m[1]}&m=${m[2]}&d=${m[3]}`)
    editForm.birth_gregorian = data.gregorian
    editForm.birth_lunar = data.lunar; editForm.birth_ganzhi = data.ganzhi; editForm.birth_era = data.era + data.eraYear
    ElMessage.success(`公历：${data.gregorian}`)
  } else {
    const { data } = await api.get(`/lunar/convert?y=${m[1]}&m=${m[2]}&d=${m[3]}`)
    editForm.birth_gregorian = d
    editForm.birth_lunar = data.lunar; editForm.birth_ganzhi = data.ganzhi; editForm.birth_era = data.era + data.eraYear
    ElMessage.success(`农历：${data.lunar}`)
  }
}

// 搜索定位：候选下拉点选（或唯一候选回车/定位）才进来，同名不再取第一个乱选
function locateMember(target) {
  // 手机端：先让搜索框失焦收起键盘，避免键盘弹出压缩可视区导致定位偏、键盘收起后 resize 重置
  if (document.activeElement && document.activeElement.blur) document.activeElement.blur()
  if (!target) return
  const node = (nodes.value.find(n => n.id === target.id && !n._adoptOut && !n._adoptCopy) || nodes.value.find(n => n.id === target.id))
  if (node) {
    // 定位：放大并把对应人物居中（不再直接打开资料卡）。
    // 用统一的居中函数，避免 pan.y 漏乘 zoom 导致第一次点击错位、要点两下。
    centerOnPoint(node.x, node.y + AVATAR / 2)
  } else ElMessage.warning('该成员在当前筛选下未显示，无法定位')
}

// 把内容坐标点 (cx,cy) 居中到可视区并放大；zoom 与 pan 同步计算，保证一次到位
// 同时记录锁定点：之后窗口 resize（手机键盘收起/转屏）会对同一目标重新居中，
// 而不是被 fitToView 重置回整树（修复手机不關键盘点定位后弹回）。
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
function resetZoom() { clearLock(); fitToView() }

// 将整棵世系图缩放并居中到可视区域内（解决画布边界截断问题）
function fitToView() {
  if (!wrap.value) return
  const vw = wrap.value.clientWidth || 1
  const vh = wrap.value.clientHeight || 1
  // SVG 视口 = 可视区尺寸，避免内容被 SVG 自身边界裁切（原 bug：svgH/svgW 被设成内容尺寸）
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
  enterStageMode() // 手动缩放，解除定位锁定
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

// 多点触控状态
let activePointers = new Map()    // pointerId -> { sx, sy, cx, cy } (start + current)
let dragDist = 0
let startPanX = 0, startPanY = 0
let pinchMidSX = 0, pinchMidSY = 0   // 双指中点初始屏幕坐标
let pinchDist = 0
let pinchStartZoom = 1
let multiTouch = false   // 本次手势是否出现过双指（用于禁止双指缩放后的误点击）
let suppressClick = false   // 本次手势是否发生过拖动（用于禁止拖动后的误点击）
// 每次点击都有「pointerup 派发的合成 click」+「浏览器原生 click」两条（前者保触屏/指针捕获，
// 后者桌面鼠标本来就有）。方位快捷添加要靠“第一次点选中、第二次点打开资料卡”区分两次手势，
// 同一次手势里重复触发两条 click 会立刻把资料卡打开 → 这里吞掉合成 click 之后紧跟着的原生 click。
let suppressNextNativeClick = false

function setPanning(on) {
  const el = wrap.value
  if (el) el.classList.toggle('is-panning', on)
}
function onPointerDown(e) {
  clearLock() // 用户开始拖拽/双指操作，视为手动浏览，解除定位锁定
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
    pinchMidSX = (pts[0].sx + pts[1].sx) / 2
    pinchMidSY = (pts[0].sy + pts[1].sy) / 2
    pinchStartZoom = live.z
  }
  e.target.setPointerCapture(e.pointerId)
}
function onPointerMove(e) {
  if (!activePointers.has(e.pointerId)) return
  // 更新当前坐标
  const entry = activePointers.get(e.pointerId)
  entry.cx = e.clientX; entry.cy = e.clientY

  const pts = [...activePointers.values()]
  if (activePointers.size >= 2) {
    const d = Math.hypot(pts[1].cx - pts[0].cx, pts[1].cy - pts[0].cy)
    const midX = (pts[0].cx + pts[1].cx) / 2
    const midY = (pts[0].cy + pts[1].cy) / 2
    const scale = pinchDist > 0 ? d / pinchDist : 1
    const newZoom = Math.min(Math.max(pinchStartZoom * scale, 0.1), 3)
    // 以双指中点为焦点缩放：保持中点对应的 SVG 位置不变
    const ratio = newZoom / live.z
    live.x = midX - (midX - live.x) * ratio
    live.y = midY - (midY - live.y) * ratio
    live.z = newZoom
    scheduleLiveView()
    pinchMidSX = midX
    pinchMidSY = midY
    dragDist = 999
  } else if (activePointers.size === 1) {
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
    flushLiveView(true) // 手势结束：把最后一帧落定并按最终视口裁剪
  } else if (activePointers.size === 1) {
    // 双指→单指：新起点
    const p = [...activePointers.values()][0]
    dragDist = 0
    startPanX = live.x
    startPanY = live.y
    // 更新剩余指针的起始坐标
    const key = [...activePointers.keys()][0]
    activePointers.set(key, { sx: p.cx, sy: p.cy, cx: p.cx, cy: p.cy })
  }
}

// 计算导出裁剪区（内纪/外纪只做纵向裁剪，横向取整幅）；返回 {x,y,w,h} 或 null
function exportCrop() {
  const mode = exportMode.value
  if (mode !== 'neiji' && mode !== 'waiji') return null
  const filtered = nodes.value.filter(n => mode === 'neiji' ? n.record_type !== '外纪' : n.record_type === '外纪')
  if (filtered.length === 0) { ElMessage.warning('没有可导出的内容'); return 'empty' }
  const minY = Math.min(...filtered.map(n => n.y))
  const maxY = Math.max(...filtered.map(n => n.y + NODE_H))
  return { x: 0, y: minY - 20, w: contentW.value, h: maxY - minY + 40 }
}
const exportNames = { all: '世系图', neiji: '世系图-内纪', waiji: '世系图-外纪' }

// ===== 分页打印（A3/A4 · 卷轴）=====
// 只把「世代行」和「房支/卷册」交给通用分页模块；分页算法在 utils/printPaging.js，
// 屏幕预览（整张显示 / 缩放拖动）完全不受影响。
const printDlgVisible = ref(false)
const printFullMode = ref(false) // 分页打印对话框打开期间保持全量渲染（收集节点包围盒/克隆 SVG 需要全部节点）
watch(printDlgVisible, (open) => {
  if (!open && printFullMode.value) {
    printFullMode.value = false
    exportAll.value = false
  }
})
const printRows = computed(() => {
  const items = nodes.value || []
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
// 内纪/外纪裁剪（与导出下拉的「仅内纪/仅外纪」一致），纯计算、不弹提示
const printBounds = computed(() => {
  const mode = exportMode.value
  if (mode !== 'neiji' && mode !== 'waiji') return null
  const filtered = nodes.value.filter(n => mode === 'neiji' ? n.record_type !== '外纪' : n.record_type === '外纪')
  if (!filtered.length) return null
  const minY = Math.min(...filtered.map(n => n.y))
  const maxY = Math.max(...filtered.map(n => n.y + NODE_H))
  return { x: 0, y: minY - 20, w: contentW.value, h: maxY - minY + 40 }
})
const exporting = ref(false)

// 实际落盘的 DPI = 导出像素宽 ÷ 裁剪后内容宽 × 96（大树会被 MAX_CANVAS_PX=14000 上限自动降倍率）
function pngActualDpi(r, crop) {
  const cw = (crop && crop.w) ? crop.w : contentW.value
  return Math.round(r.width / cw * 96)
}

// 导出「内嵌头像」前：把头切到原图并等图片就绪（导出后由 doExport 恢复原状态）
async function loadFullPortraits() {
  if (portraitLoad.value !== 'full') { portraitLoad.value = 'full'; await nextTick() }
  const urls = [...new Set((nodes.value || []).filter(n => n.portrait).map(n => n.portrait))]
  const load = Promise.all(urls.map(u => new Promise(res => {
    const im = new Image()
    im.onload = im.onerror = () => res()
    im.src = u
  })))
  await Promise.race([load, new Promise(res => setTimeout(res, 20000))])
  await nextTick()
  await new Promise(res => requestAnimationFrame(() => requestAnimationFrame(res)))
}

// 导出分档：PNG 高清、矢量 SVG（可按需内嵌头像/字体）、打印 PDF
async function doExport(cmd) {
  if (exporting.value) return
  if (cmd === 'pagedPrint') {
    if (printDlgVisible.value) return
    // 分页打印：对话框打开时 collectTreeBoxes / 克隆 SVG 都读当前 DOM，必须先切到全量渲染并等两帧
    flushLiveView(true, true)
    printFullMode.value = true
    exportAll.value = true
    await nextTick()
    await new Promise(r => requestAnimationFrame(() => requestAnimationFrame(r)))
    printDlgVisible.value = true
    return
  }
  const crop = exportCrop()
  if (crop === 'empty') return
  exporting.value = true
  const mode = exportMode.value
  const name = exportNames[mode] || '世系图'
  const wantPortrait = cmd === 'svgPortrait' || cmd === 'svgPortraitFont'
  const wantFont = cmd === 'svgFont' || cmd === 'svgPortraitFont'
  const prevPortrait = portraitLoad.value
  const prevExportAll = exportAll.value
  flushLiveView(true, true) // 切回旧式 <g transform> DOM（导出/克隆按 <g transform> 与 viewport 尺寸读取）
  exportAll.value = true
  await nextTick()
  await new Promise(r => requestAnimationFrame(() => requestAnimationFrame(r)))
  try {
    if (cmd === 'png300') {
      const r = await exportHighResPng(svg.value, contentW.value, contentH.value, `${name}-300dpi.png`, '#f7f3ec', crop, undefined, { treeFont: true })
      const dpi = pngActualDpi(r, crop)
      ElMessage.success(`已导出 PNG 高清 300DPI（${r.width}×${r.height}px，实际 ≈ ${dpi} DPI${dpi < 294 ? '，受 14000px 上限限制已自动降倍率' : ''}）`)
    } else if (cmd === 'svg' || wantPortrait || wantFont) {
      if (wantPortrait) await loadFullPortraits()
      const suffix = cmd === 'svg' ? '' : (wantPortrait && wantFont ? '-内嵌头像字体' : (wantPortrait ? '-内嵌头像' : '-内嵌字体'))
      const r = await exportVectorSvg(svg.value, contentW.value, contentH.value, `${name}${suffix}.svg`, crop,
        { withPortrait: wantPortrait, withFont: wantFont, treeFont: true })
      const kb = Math.max(1, Math.round(r.size / 1024))
      if (wantFont) {
        const f = r.font || {}
        ElMessage.success(`已导出 SVG（${wantPortrait ? '内嵌头像 + ' : ''}内嵌字体 · 子集 ${f.chars || 0} 字 · ${kb}KB${f.missing ? ' · ' + f.missing + ' 字缺字形' : ''}）`)
      } else if (wantPortrait) {
        ElMessage.success(`已导出 SVG（内嵌头像 · ${kb}KB）`)
      } else {
        ElMessage.success(`已导出 SVG（矢量图 · ${kb}KB）`)
      }
    } else if (cmd === 'pdf') {
      await exportPrintPDF(svg.value, contentW.value, contentH.value, `${name}.pdf`, '#f7f3ec', crop, { treeFont: true })
      ElMessage.success('已打开打印视图（在打印对话框选择「另存为 PDF」）')
    } else if (cmd === 'canvasPdf') {
      const r = await exportInfiniteCanvasPdf(svg.value, contentW.value, contentH.value, `${name}-无限画布.pdf`, '#f7f3ec', crop, { treeFont: true })
      ElMessage.success(infiniteCanvasPdfMessage(r))
    }
  } catch (e) {
    if (e && (e.code === 'FONT_NONE' || e.code === 'FONT_UNSUPPORTED' || e.code === 'PORTRAIT_NONE')) ElMessage.warning(e.message)
    else ElMessage.error('导出失败：' + (e?.message || e))
  } finally {
    if (portraitLoad.value !== prevPortrait) portraitLoad.value = prevPortrait
    exportAll.value = prevExportAll
    await nextTick()
    exporting.value = false
  }
}

function updateSvgSize() {
  // 若处于搜索定位锁定状态（常见于手机键盘收起触发 resize），
  // 按新可视区尺寸对同一目标重新居中，保持定位结果；否则才自适应整树。
  if (lockPoint) {
    centerOnPoint(lockPoint.cx, lockPoint.cy, lockPoint.zoom)
  } else {
    fitToView()
  }
}

// 捕获阶段拦截 click：拖动后吞掉原生 click，避免误弹资料卡；
// 合成 click（pointerup 里派发）之后紧跟的原生 click 也吞掉，保证一次手势只处理一次点击。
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
  // pointerdown 只由模板上的 @pointerdown.prevent 触发（之前又挂了一层原生监听，等于重复执行）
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

// 卒年/卒期换算：与出生同规则；「已逝/已故」等只当标记
async function deathConvertDate() {
  const d = (editForm.death_date || '').trim()
  if (d && d === initDeathDate.value) return
  if (!d) {
    editForm.death_gregorian = ''
    editForm.death_lunar = ''
    editForm.death_ganzhi = ''
    editForm.death_era = ''
    return
  }
  if (isDeathMark(d)) {
    editForm.death_gregorian = d
    editForm.death_lunar = ''
    editForm.death_ganzhi = ''
    editForm.death_era = ''
    return
  }
  const mYear = d.match(/^(\d{4})$/)
  if (mYear) {
    editForm.death_gregorian = mYear[1]
    editForm.death_lunar = ''
    editForm.death_ganzhi = ''
    editForm.death_era = ''
    return
  }
  const m = d.match(/^(\d{4})-(\d{2})-(\d{2})$/); if (!m) { editForm.death_gregorian = d; return }
  if (editForm.death_calendar === 'lunar') {
    const { data } = await api.get(`/lunar/to-solar?y=${m[1]}&m=${m[2]}&d=${m[3]}`)
    editForm.death_gregorian = data.gregorian
    editForm.death_lunar = data.lunar; editForm.death_ganzhi = data.ganzhi; editForm.death_era = data.era + data.eraYear
  } else {
    const { data } = await api.get(`/lunar/convert?y=${m[1]}&m=${m[2]}&d=${m[3]}`)
    editForm.death_gregorian = d
    editForm.death_lunar = data.lunar; editForm.death_ganzhi = data.ganzhi; editForm.death_era = data.era + data.eraYear
  }
}
</script>

<style scoped>
/* 树图字体选择：作用到本视图 SVG 里的文字（CSS 规则优先于 <text> 的 font-family 表现属性） */
svg.tf-on text, svg.tf-on tspan { font-family: var(--tree-font); }
.tree-view { display: flex; flex-direction: column; height: 100%; }
.toolbar { display: flex; gap: 8px; align-items: center; margin-bottom: 12px; flex-wrap: wrap; }
.hint { margin-left: auto; color: #8c5a3c; font-size: 12px; }
.hint-noportrait { margin-left: auto; color: #e6a23c; font-size: 12px; font-weight: bold; }
@media (max-width: 767px) { .hint, .hint-noportrait { display: none; } }
.canvas-wrap { position: relative; flex: 1; overflow: hidden; border: 1px solid var(--border); border-radius: 8px; background: #fff; cursor: grab; touch-action: none; user-select: none; }
.tree-stage { position: absolute; left: 0; top: 0; transform-origin: 0 0; }
.tree-stage.is-staging { will-change: transform; }
.tree-stage > svg { width: 100%; height: 100%; display: block; }
.tree-svg { display: block; }
.canvas-wrap.is-panning { cursor: grabbing; }
/* 拖动中节点/传记标记不参与命中测试：避免每帧对上千 SVG 节点做 :hover 命中与滤镜重绘 */
.canvas-wrap.is-panning .node, .canvas-wrap.is-panning .bio-mark { pointer-events: none; }
.quick-toggle { display: inline-flex; align-items: center; gap: 4px; }
.quick-toggle-label { font-size: 12px; color: #8c5a3c; white-space: nowrap; }
.quick-layer { position: absolute; inset: 0; pointer-events: none; z-index: 5; }
.quick-btn { position: absolute; pointer-events: auto; width: 62px; height: 30px; padding: 0; border-radius: 15px; border: 1px solid #409eff; background: #fff; color: #2f6fd0; font-size: 12px; line-height: 28px; cursor: pointer; white-space: nowrap; box-shadow: 0 1px 4px rgba(0,0,0,.18); touch-action: manipulation; user-select: none; }
.quick-btn:hover, .quick-btn:active { background: #ecf5ff; }
.quick-selected-ring { pointer-events: none; }
.quick-card { position: absolute; left: 12px; bottom: 12px; width: 196px; pointer-events: auto; background: #fffdf6; border: 1px solid #d9c6a7; border-radius: 10px; box-shadow: 0 4px 16px rgba(0,0,0,.18); padding: 10px 12px; font-size: 12px; color: #3a3226; }
.qc-head { display: flex; justify-content: space-between; align-items: baseline; gap: 6px; margin-bottom: 4px; }
.qc-name { font-weight: bold; font-size: 14px; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.qc-gen { color: #8c5a3c; font-size: 12px; flex-shrink: 0; }
.qc-hint { display: block; width: 100%; text-align: left; background: none; border: none; padding: 0; margin: 0 0 8px; color: #409eff; cursor: pointer; font-size: 12px; }
.qc-hint:hover { text-decoration: underline; }
.qc-foot { display: flex; gap: 6px; justify-content: flex-end; }
.qc-btn { border: 1px solid #dcdfe6; background: #fff; color: #3a3226; border-radius: 6px; padding: 4px 9px; font-size: 12px; cursor: pointer; touch-action: manipulation; }
.qc-btn:hover { border-color: #409eff; color: #2f6fd0; }
.qc-btn-primary { background: #409eff; border-color: #409eff; color: #fff; }
.qc-btn-primary:hover { background: #66b1ff; color: #fff; }
@media (max-width: 767px) { .quick-card { width: 170px; left: 8px; bottom: 8px; } }
.node { cursor: pointer; }
.node-mark { font-size: 11px; font-family: "Songti SC", "SimSun", serif; }
.adopt-dot { stroke: #fffdf6; stroke-width: 0.8; }
.adopt-legend { font-size: 12px; color: #8a7f6d; white-space: nowrap; margin-left: 4px; }
.tree-legend { display: inline-flex; align-items: center; gap: 10px; font-size: 12px; color: #8a7f6d; white-space: nowrap; }
.lg-item { display: inline-flex; align-items: center; gap: 4px; }
.lg-swatch { display: inline-block; box-sizing: border-box; width: 14px; height: 14px; border-radius: 3px; border: 1px solid transparent; font-style: normal; font-size: 10px; line-height: 12px; text-align: center; }
.lg-swatch-dead { font-size: 9px; }
.node-name { font-size: 13px; font-weight: bold; font-family: "Songti SC", "SimSun", serif; }
.node-sub { font-size: 10px; }
.member-card .row { display: flex; margin-bottom: 8px; }
.member-card .label { width: 70px; color: #8c5a3c; flex-shrink: 0; }
.member-card .bio-text { white-space: pre-wrap; word-break: break-word; min-width: 0; }
.member-card em { color: #8c5a3c; font-style: normal; margin-left: 6px; }
.dialog-header { text-align: center; margin-bottom: 12px; }
.sp-link { color: #3a3226; text-decoration: none; }
.sp-link:hover { color: #8c5a3c; text-decoration: underline; }
.bp-body { font-size: 14px; line-height: 1.7; }
.bp-body .bp-sub { color: #666; margin: 4px 0 0; }
.bio-mark { cursor: pointer; }
.bio-mark:hover rect { filter: brightness(1.08); }
</style>