<template>
  <div class="quick-root" @click.stop @pointerdown.stop @wheel.stop @dblclick.stop>
    <!-- 方位快捷添加：屏幕坐标叠加层（不随 SVG 缩放变形；拖动/缩放时跟随选中节点） -->
    <div v-if="active && liveAnchor && btnPos" class="quick-layer">
      <button type="button" class="quick-btn quick-btn-up" :style="{ left: btnPos.up.x + 'px', top: btnPos.up.y + 'px' }"
        title="添加父亲（设为本人的生父）" aria-label="添加父亲"
        @pointerdown.stop @click.stop="startQuickAdd('father')">＋父亲</button>
      <button type="button" class="quick-btn quick-btn-left" :style="{ left: btnPos.left.x + 'px', top: btnPos.left.y + 'px' }"
        title="添加兄妹（同父同母，按排行插入）" aria-label="添加兄妹"
        @pointerdown.stop @click.stop="startQuickAdd('sibling')">＋兄妹</button>
      <button type="button" class="quick-btn quick-btn-right" :style="{ left: btnPos.right.x + 'px', top: btnPos.right.y + 'px' }"
        :title="Number(selectedRawMember && selectedRawMember.gender) === 2 ? '添加配偶（入赘/女婿、婚次、婚姻状态）' : '添加配偶（正配/继配、婚次、婚姻状态）'" aria-label="添加配偶"
        @pointerdown.stop @click.stop="startQuickAdd('spouse')">＋配偶</button>
      <button type="button" class="quick-btn quick-btn-down" :style="{ left: btnPos.down.x + 'px', top: btnPos.down.y + 'px' }"
        title="添加儿子 / 女儿" aria-label="添加子女" aria-haspopup="true" :aria-expanded="downOpen"
        @pointerdown.stop @click.stop="downOpen = !downOpen">＋子女</button>
      <template v-if="downOpen">
        <button type="button" class="quick-btn quick-btn-son" :style="{ left: btnPos.son.x + 'px', top: btnPos.son.y + 'px' }"
          title="添加儿子（性别预填男，排入子女长幼序）" aria-label="添加儿子"
          @pointerdown.stop @click.stop="startQuickAdd('son')">＋儿子</button>
        <button type="button" class="quick-btn quick-btn-daughter" :style="{ left: btnPos.daughter.x + 'px', top: btnPos.daughter.y + 'px' }"
          title="添加女儿（性别预填女，排入子女长幼序）" aria-label="添加女儿"
          @pointerdown.stop @click.stop="startQuickAdd('daughter')">＋女儿</button>
      </template>
      <!-- 人物卡片：提示 + 查看资料 / 编辑资料（固定在画布左下角，不挡人物与连线） -->
      <div class="quick-card" @pointerdown.stop @click.stop>
        <div class="qc-head">
          <span class="qc-name">{{ cardName }}</span>
          <span class="qc-gen">{{ cardGen }}</span>
        </div>
        <button type="button" class="qc-hint" @click="openSelectedProfile">点击头像查看资料</button>
        <div class="qc-foot">
          <button type="button" class="qc-btn qc-btn-plain" @click="openSelectedProfile">查看资料</button>
          <button type="button" class="qc-btn qc-btn-primary" @click="editSelected">编辑资料</button>
        </div>
      </div>
    </div>

    <!-- 编辑成员：与成员列表/资料页共用同一个弹窗（宗法/父母/兼祧归属规则只有一份） -->
    <MemberEditDialog
      v-model="editVisible"
      :member="editMemberRow"
      :members="members"
      :branches="branches"
      :family-surname="settings.family_surname || ''"
      :allow-foreign-surname="!!settings.allow_foreign_surname"
      :compound-surnames="settings.compound_surnames || []"
      :new-title="newTitle"
      :hint="hint"
      :show-account-pw="!pending"
      @saved="onMemberSaved"
      @closed="onEditDialogClosed" />

    <!-- 配偶弹窗：与成员资料页共用同一个组件（正配/继配/婚次/婚姻状态规则一致） -->
    <SpouseEditDialog ref="spouseDlg" :member-id="selectedId || 0" :member-gender="Number(selectedRawMember && selectedRawMember.gender) || 0" :spouses="selectedSpouses" :members="members" @saved="onQuickSpouseSaved" />
  </div>
</template>

<script setup>
import { computed, onMounted, ref } from 'vue'
import api from '../api'
import MemberEditDialog from './MemberEditDialog.vue'
import SpouseEditDialog from './SpouseEditDialog.vue'
import { useQuickAdd, quickButtonPositions } from '../utils/quickAdd'

const props = defineProps({
  // 当前 /members/with-spouses 原始成员（父视图负责刷新）
  members: { type: Array, default: () => [] },
  // 系统设置开关 settings.tree_quick_add（由 useQuickAddSetting 提供）
  enabled: { type: Boolean, default: false },
  // /settings/family-surname 内容（family_surname / allow_foreign_surname / compound_surnames / mother_default）
  settings: { type: Object, default: () => ({}) },
  // 选中节点在画布可视区内的屏幕几何：{ card:{x,y,w,h}, unitLeft, unitRight, sideY, bounds:{w,h} }
  anchor: { type: Object, default: null },
  // 可选：由父视图提供一个「实时读取」的 getter（在子组件 computed 里调用），
  // 这样拖动/缩放时只重渲染叠加层，不触发父视图整棵 SVG 重渲染（大库 pan/zoom 优化）。
  anchorGetter: { type: Function, default: null },
  // 各视图原有的「查看资料」入口（宝塔/垂吊/垂丝=资料卡；世代分层/纯文字=详情页）
  openProfile: { type: Function, default: null },
  // 保存后刷新当前视图成员（保留缩放/平移），返回 Promise
  refresh: { type: Function, default: null }
})

const branches = ref([])
const quick = useQuickAdd({
  members: () => props.members,
  settings: () => props.settings,
  enabled: () => props.enabled,
  openProfile: (raw) => { if (props.openProfile) props.openProfile(raw) },
  refresh: async () => { if (props.refresh) await props.refresh() }
})
const {
  active, selectedId, selectedKey, downOpen, pending, newTitle, hint,
  editVisible, editMemberRow, spouseDlg, selectedRawMember, selectedSpouses, cardName, cardGen,
  clearSelection, isSelected, onCanvasClick, onNodeClick, openSelectedProfile,
  editSelected, startQuickAdd, onMemberSaved, onEditDialogClosed, onQuickSpouseSaved
} = quick

const liveAnchor = computed(() => (props.anchorGetter ? props.anchorGetter() : props.anchor))
const btnPos = computed(() => quickButtonPositions(liveAnchor.value))

onMounted(async () => {
  try {
    const { data } = await api.get('/branches')
    branches.value = data || []
  } catch (e) { /* 房支列表加载失败不影响快捷添加 */ }
})

// 父视图只通过这些入口接入：选中/取消、读取当前选中用于画高亮圈与算叠加层坐标
defineExpose({ active, selectedId, selectedKey, isSelected, onNodeClick, clearSelection, onCanvasClick })
</script>

<style scoped>
.quick-root { position: absolute; inset: 0; pointer-events: none; }
.quick-layer { position: absolute; inset: 0; pointer-events: none; }
/* 弹窗与遮罩：不能继承容器的 pointer-events:none，否则点不动（遮罩默认在组件内渲染） */
.quick-root :deep(.el-overlay) { pointer-events: auto; }
.quick-btn { position: absolute; pointer-events: auto; width: 62px; height: 30px; padding: 0; border-radius: 15px; border: 1px solid #409eff; background: #fff; color: #2f6fd0; font-size: 12px; line-height: 28px; cursor: pointer; white-space: nowrap; box-shadow: 0 1px 4px rgba(0,0,0,.18); touch-action: manipulation; user-select: none; }
.quick-btn:hover, .quick-btn:active { background: #ecf5ff; }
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
</style>
