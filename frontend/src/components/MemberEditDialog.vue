<template>
    <el-dialog :model-value="modelValue" @update:model-value="v => emit('update:modelValue', v)" @closed="onDialogClosed" :title="editForm.id ? '编辑成员' : (newTitle || '新增成员')" width="750px">
      <el-alert v-if="hint && !editForm.id" type="info" :closable="false" show-icon :title="hint" style="margin-bottom:12px" />
      <el-form :model="editForm" label-width="90px">
        <el-row :gutter="12">
          <el-col :span="8"><el-form-item label="姓"><el-input v-model="editForm.surname" :disabled="!allowForeignSurname" :placeholder="allowForeignSurname ? '可填外姓，留空=本族姓' : ''" /></el-form-item></el-col>
          <el-col :span="8"><el-form-item label="名"><div class="hz-inline"><el-input v-model="editForm.given_name" placeholder="输入名" /><el-button size="small" text type="primary" @click="openHanzi('given_name')">生僻字</el-button></div></el-form-item></el-col>
          <el-col :span="8"><el-form-item label="字"><div class="hz-inline"><el-input v-model="editForm.zi" /><el-button size="small" text type="primary" @click="openHanzi('zi')">生僻字</el-button></div></el-form-item></el-col>
        </el-row>
        <el-row :gutter="12">
          <el-col :span="8"><el-form-item label="号"><div class="hz-inline"><el-input v-model="editForm.hao" /><el-button size="small" text type="primary" @click="openHanzi('hao')">生僻字</el-button></div></el-form-item></el-col>
          <el-col :span="8"><el-form-item label="排行"><el-input v-model="editForm.rank" placeholder="行三" /></el-form-item></el-col>
          <el-col :span="8"><el-form-item label="世代">
            <template v-if="editForm.record_type === '外纪'">
              <el-input :model-value="waijiGenLabel" disabled />
            </template>
            <el-input-number v-else v-model="editForm.generation" :min="1" />
          </el-form-item></el-col>
        </el-row>
        <el-row :gutter="12">
          <el-col :span="8"><el-form-item label="性别"><el-select v-model="editForm.gender"><el-option label="男" :value="1" /><el-option label="女" :value="2" /></el-select></el-form-item></el-col>
          <el-col :span="8"><el-form-item label="字辈"><div class="hz-inline"><el-input v-model="editForm.generation_word" /><el-button size="small" text type="primary" @click="openHanzi('generation_word')">生僻字</el-button></div></el-form-item></el-col>
          <el-col :span="8"><el-form-item label="房支"><el-select v-model="editForm.branch_id" clearable filterable placeholder="选择房支" style="width:100%"><el-option v-for="b in branches" :key="b.id" :label="b.name" :value="b.id" /></el-select></el-form-item></el-col>
        </el-row>
        <el-row :gutter="12">
          <el-col :span="8"><el-form-item label="宗法">
            <div style="display:flex;align-items:center;gap:6px;width:100%">
              <el-select v-model="editForm.clan_type" @change="onClanTypeChange" style="flex:1"><el-option v-for="t in clanTypes" :key="t" :label="t" :value="t" /></el-select>
              <el-tag v-if="isRuzhui(editForm)" type="warning" effect="dark" size="small">{{ ruzhuiKindLabel(editForm) === '入赘' ? '入赘/赘婿' : ruzhuiKindLabel(editForm) }}</el-tag>
              <el-tag v-else-if="isChuzhui(editForm)" type="warning" effect="dark" size="small">出赘</el-tag>
            </div>
          </el-form-item></el-col>
          <el-col :span="8"><el-form-item label="类型"><el-select v-model="editForm.record_type" @change="onRecordTypeChange"><el-option label="内纪" value="内纪" /><el-option label="外纪" value="外纪" /></el-select></el-form-item></el-col>
        </el-row>
        <el-alert v-if="isRuzhui(editForm)" type="warning" :closable="false" show-icon :title="ruzhuiEditHint" style="margin-bottom:12px" />
        <el-alert v-if="isChuzhui(editForm)" type="warning" :closable="false" show-icon :title="chuzhuiEditHint" style="margin-bottom:12px" />
        <!-- 自动识别：疑似入赘（赘婿）未标入赘 → 黄色提示 + 一键标记；不点也可忽略 -->
        <el-alert v-if="ruzhuiSuspectHint" type="warning" :closable="false" show-icon style="margin-bottom:12px">
          <template #title>{{ ruzhuiSuspectHint }}</template>
          <div style="display:flex;align-items:center;gap:8px;flex-wrap:wrap;margin-top:6px">
            <el-button size="small" type="warning" plain @click="markAsRuzhui">标记为入赘</el-button>
            <el-button size="small" text @click="ignoreRuzhuiSuspect">忽略</el-button>
            <span style="color:#909399;font-size:12px">标记后点「保存」生效；忽略则不改宗法</span>
          </div>
        </el-alert>
        <el-form-item>
          <template #label>
            <span class="form-label-tip">出生
              <el-tooltip placement="top" effect="light" :trigger="['hover','click']" :show-after="150">
                <template #content>
                  <div style="max-width:340px;line-height:1.75">
                    <div><b>出生</b></div>
                    <div>· 只知年份：填 <b>1951</b></div>
                    <div>· 知道月日：填 <b>1951-03-15</b></div>
                    <div>· 农历生日：左侧选「农历」再填，保存时自动换算公历</div>
                    <div>· 完全不知：<b>留空</b>（显示「生年未詳」）</div>
                    <div style="margin-top:4px;color:#909399">日期只填数字，不要写「约」「？」；年份用四位。</div>
                  </div>
                </template>
                <span class="form-q" tabindex="0" role="button" aria-label="出生填写说明">?</span>
              </el-tooltip>
            </span>
          </template>

          <div style="display:flex;gap:8px;align-items:center;flex-wrap:wrap">
            <el-select v-model="editForm.birth_calendar" style="width:92px"><el-option label="公历" value="solar" /><el-option label="农历" value="lunar" /></el-select>
            <el-input v-model="editForm.birth_date" placeholder="如 1951" title="出生：只填年份 1951，或填 1951-03-15；农历用左侧下拉；完全不知留空" style="width:190px" @blur="convertDate" />
            <el-select v-model="editForm.birth_hour" clearable placeholder="时辰（不详）" style="width:130px">
              <el-option v-for="h in HOURS" :key="'bh'+h" :label="h + '时'" :value="h" />
            </el-select>
            <span style="color:#909399;font-size:12px">选农历按农历显示，选公历按公历显示</span>
          </div>
        </el-form-item>
        <el-form-item>
          <template #label>
            <span class="form-label-tip">卒年
              <el-tooltip placement="top" effect="light" :trigger="['hover','click']" :show-after="150">
                <template #content>
                  <div style="max-width:360px;line-height:1.75">
                    <div><b>卒年</b></div>
                    <div>· 只知年份：填 <b>1985</b></div>
                    <div>· 知道月日：填 <b>1985-07-02</b></div>
                    <div>· 尚在人世：<b>留空</b>（列表显示「在世」）</div>
                    <div>· 已故但卒年不详/失考：填 <b>失考</b>（也可填「已故」「已逝」「殁」等）</div>
                    <div style="margin-top:4px">填「失考」后：列表显示「失考」，资料页显示「卒年失考」，谱书显示「卒失考」。</div>
                    <div style="margin-top:4px;color:#909399">日期只填数字，不要写「约」「？」；年份用四位；农历请先在左侧选「农历」。</div>
                  </div>
                </template>
                <span class="form-q" tabindex="0" role="button" aria-label="卒年填写说明">?</span>
              </el-tooltip>
            </span>
          </template>

          <div style="display:flex;gap:8px;align-items:center;flex-wrap:wrap">
            <el-select v-model="editForm.death_calendar" style="width:92px"><el-option label="公历" value="solar" /><el-option label="农历" value="lunar" /></el-select>
            <el-input v-model="editForm.death_date" placeholder="如 1985" title="卒年：填 1985 或 1985-07-02；在世留空；已故但卒年不详可填「失考」" style="width:190px" @blur="deathConvertDate" />
            <el-select v-model="editForm.death_hour" clearable placeholder="时辰（不详）" style="width:130px">
              <el-option v-for="h in HOURS" :key="'dh'+h" :label="h + '时'" :value="h" />
            </el-select>
            <span style="color:#909399;font-size:12px">留空=在世；填「已逝」=卒年不详</span>
          </div>
        </el-form-item>
        <el-form-item label="父母">
          <div style="width:100%;display:flex;gap:8px;align-items:flex-start">
            <el-tooltip :visible="adoptTipVisible" placement="top" effect="light" trigger="manual">
              <template #content><div style="max-width:330px;line-height:1.75" v-html="adoptTipHtml"></div></template>
              <span ref="adoptQRef" class="adopt-q" @click.stop="toggleAdoptTip">?</span>
            </el-tooltip>
            <div style="flex:1">
              <!-- 生父 / 生母 -->
              <div style="display:flex;gap:8px;margin-bottom:8px;align-items:center;flex-wrap:wrap">
                <el-select :model-value="'生父'" disabled style="width:90px"><el-option label="生父" value="生父" /></el-select>
                <el-select v-model="editForm.father_id" filterable clearable placeholder="生父（本族）" style="width:160px" @change="onFatherChange">
                  <el-option v-for="m in fatherCandidates" :key="'f'+m.id" :label="memberLabel(m)" :value="m.id" />
                  <!-- 下拉防御：当前 father_id 不在候选（性别/世代过滤）时也显示姓名，不显示原始 id -->
                  <el-option v-if="fatherExtraOption" :key="'fe'+fatherExtraOption.id" :label="fatherExtraOption.label" :value="fatherExtraOption.id" />
                </el-select>
                <!-- 生母（本族成员，mother_id）：女性成员生女儿 / 无生父时用 -->
                <el-select v-if="editForm.record_type !== '外纪' && (editForm.mother_id || !editForm.father_id)" v-model="editForm.mother_id" filterable clearable placeholder="生母（本族）" style="width:160px" @change="onMotherChange">
                  <el-option v-for="m in motherCandidates" :key="'m'+m.id" :label="memberLabel(m)" :value="m.id" />
                  <el-option v-if="motherExtraOption" :key="'me'+motherExtraOption.id" :label="motherExtraOption.label" :value="motherExtraOption.id" />
                </el-select>
                <!-- 生母（父亲的配偶，mother_spouse_id）：有生父时保持原口径 -->
                <el-select v-if="editForm.record_type !== '外纪' && editForm.father_id && !editForm.mother_id" v-model="editForm.mother_spouse_id" filterable clearable placeholder="生母" style="width:160px" @focus="loadEditMotherCandidates">
                  <el-option v-for="m in editMotherCandidates" :key="'sp'+m.id" :label="spouseCandidateLabel(m, editForm.father_id)" :value="m.id" />
                  <el-option v-if="motherSpouseExtraOption" :key="'spe'+motherSpouseExtraOption.id" :label="motherSpouseExtraOption.label" :value="motherSpouseExtraOption.id" />
                </el-select>
                <el-input v-if="!editForm.father_id" v-model="editForm.birth_father_text" placeholder="生父在谱外：姓名" style="width:180px" />
              </div>
              <div v-if="parentFixHint" style="margin-bottom:8px">
                <el-alert type="warning" :closable="false" show-icon :title="parentFixHint" />
              </div>
              <div v-if="femaleFatherHint" style="margin-bottom:8px">
                <el-alert type="warning" :closable="false" show-icon :title="femaleFatherHint" />
                <el-button size="small" type="warning" plain style="margin-top:6px" @click="moveFemaleFatherToMother">挪到生母</el-button>
              </div>
              <!-- 嗣父 / 养父 / 嗣祖（各带母） -->
              <div v-for="(a, i) in editForm.adoptions" :key="'ad'+i" style="display:flex;gap:8px;margin-bottom:8px;align-items:center;flex-wrap:wrap">
                <el-select v-model="a.kind" style="width:90px" @change="onAdoptKindChange(a)">
                  <el-option label="嗣父" value="嗣父" />
                  <el-option label="养父" value="养父" />
                  <el-option label="嗣祖" value="嗣祖" />
                </el-select>
                <el-select v-model="a.father_id" filterable clearable :placeholder="a.kind === '嗣祖' ? '祖父（本族）' : '父（本族）'" style="width:160px" @change="onAdoptFatherChange(a)">
                  <el-option v-for="m in adoptCandidates(a)" :key="'af'+m.id" :label="memberLabel(m)" :value="m.id" />
                  <el-option v-if="adoptFatherExtra(a)" :key="'afe'+adoptFatherExtra(a).id" :label="adoptFatherExtra(a).label" :value="adoptFatherExtra(a).id" />
                </el-select>
                <el-select v-model="a.mother_spouse_id" filterable clearable :placeholder="a.kind === '嗣祖' ? '祖母（祖父配偶）' : '母（父的配偶）'" style="width:160px">
                  <el-option v-for="m in (fatherSpouseCache[a.father_id] || [])" :key="'am'+m.id" :label="spouseCandidateLabel(m, a.father_id)" :value="m.id" />
                  <el-option v-if="adoptMotherExtra(a)" :key="'ame'+adoptMotherExtra(a).id" :label="adoptMotherExtra(a).label" :value="adoptMotherExtra(a).id" />
                </el-select>
                <el-button text type="danger" @click="removeAdoption(i)">删除</el-button>
              </div>
              <div>
                <el-button size="small" @click="addAdoption">+ 添加父母</el-button>
              </div>
              <div v-if="generationMissing" style="color:#e6a23c;font-size:12px;margin-top:2px">
                未填世代：生父 / 嗣父 / 嗣祖候选暂列全部男性成员；填写世代后嗣父只列上一世代（第 N-1 世），嗣祖只列上两代及以上（≤ 第 N-2 世）。生父候选已列出全部男性（上一世代排在前面），选完自动推算世代，冲突时保存前会弹确认整支顺移
              </div>
            </div>
          </div>
        </el-form-item>
        <!-- 新增成员：同时添加子女（保存当前成员时一起建；子女世代 = 当前成员 + 1） -->
        <el-form-item v-if="!editForm.id" label="添加子女">
          <div style="width:100%">
            <div style="color:#909399;font-size:12px;margin-bottom:6px;line-height:1.7">
              保存当前成员时一起添加下面的子女：<b>生父/生母 = 当前成员</b>，<b>世代 = 当前世代 + 1</b>（第 {{ newChildGenText }} 世），姓随当前成员。
            </div>
            <div v-for="(c, i) in (editForm.newChildren || [])" :key="'nc' + i" style="display:flex;gap:8px;margin-bottom:6px;align-items:center;flex-wrap:wrap">
              <el-input v-model="c.given_name" placeholder="子女名" style="width:130px" />
              <el-select v-model="c.gender" style="width:82px"><el-option label="男" :value="1" /><el-option label="女" :value="2" /></el-select>
              <el-input v-model="c.rank" placeholder="排行（可空）" style="width:110px" />
              <el-input v-model="c.birth" placeholder="出生年（可空）" style="width:110px" />
              <span style="color:#909399;font-size:12px">姓 {{ editForm.surname || '—' }} · 第 {{ newChildGenText }} 世</span>
              <el-button text type="danger" size="small" @click="editForm.newChildren.splice(i, 1)">删除</el-button>
            </div>
            <el-button size="small" @click="addNewChild">+ 添加子女</el-button>
          </div>
        </el-form-item>
        <!-- 兼祧父亲的子女归属：按房列出（本房 + 每位嗣父房），保存写 lineage_adoption_id -->
        <el-form-item v-if="fatherIsJiantiao" label="归属">
          <el-radio-group v-model="editForm.lineage_adoption_id">
            <el-radio-button v-for="r in roomOptions" :key="'room' + r.value" :value="r.value">{{ r.label }}</el-radio-button>
          </el-radio-group>
          <span style="margin-left:10px;color:#909399;font-size:12px">{{ fatherJiantiaoName }} 兼祧：子女归哪一房，世系图就挂到那一位父亲下</span>
        </el-form-item>
        <el-row :gutter="12" v-if="editForm.record_type === '外纪'">
          <el-col :span="12">
            <el-form-item label="儿子"><el-select v-model="editForm.son_id" filterable clearable placeholder="选择儿子（关键）" style="width:100%" @change="onSonChange"><el-option v-for="m in sonCandidates" :key="m.id" :label="memberLabel(m)" :value="m.id" /></el-select>
              <div v-if="editForm.son_id" style="margin-top:4px;color:#909399;font-size:12px">{{ sonPositionText }}</div></el-form-item>
          </el-col>
        </el-row>
        <el-row :gutter="12">
          <el-col :span="12"><el-form-item label="籍贯"><el-input v-model="editForm.native_place" /></el-form-item></el-col>
          <el-col :span="12"><el-form-item label="现居地"><el-input v-model="editForm.current_place" placeholder="如：浙江省杭州市西湖区" /></el-form-item></el-col>
          <el-col :span="12"><el-form-item label="手机"><el-input v-model="editForm.phone" placeholder="手机号码" /></el-form-item></el-col>
        </el-row>
        <el-row :gutter="12" v-if="canViewDNA()">
          <el-col :span="24"><el-form-item label="单倍体"><el-input v-model="editForm.dna_haploid" placeholder="单倍体DNA编码" /></el-form-item></el-col>
        </el-row>
        <el-row :gutter="12" v-if="canViewDNA()">
          <el-col :span="24"><el-form-item label="二倍体（STR）"><el-input v-model="editForm.dna_diploid" type="textarea" :rows="3" placeholder="粘贴 STR 位点串：位点名/数1/数2，用 - 分隔（如 D8S1179/12/14-D21S11/29/31-…）" /></el-form-item></el-col>
        </el-row>
        <el-row :gutter="12" v-if="canViewDNA()">
          <el-col :span="24"><el-form-item label="线粒体"><el-input v-model="editForm.dna_mito" placeholder="线粒体DNA编码" /></el-form-item></el-col>
        </el-row>
        <el-row :gutter="12">
          <el-col :span="12"><el-form-item label="职业"><el-input v-model="editForm.occupation" placeholder="如：教师 / 医生" /></el-form-item></el-col>
          <el-col :span="12"><el-form-item label="学历"><el-input v-model="editForm.education" placeholder="如：本科 / 举人" /></el-form-item></el-col>
        </el-row>
        <el-row :gutter="12">
          <el-col :span="12"><el-form-item label="功名/官职"><el-input v-model="editForm.title" /></el-form-item></el-col>
        </el-row>
        <el-row :gutter="12">
          <el-col :span="12"><el-form-item label="出嫁信息"><el-input v-model="editForm.married_out" placeholder="适 XXX" /></el-form-item></el-col>
        </el-row>
        <el-form-item label="葬地">
          <div style="display:flex;gap:8px;align-items:center;flex-wrap:wrap;width:100%">
            <el-input v-model="editForm.burial_place" style="flex:1;min-width:180px" />
            <el-button size="small" @click="openBurialMap">📍 地图打点</el-button>
            <el-button v-if="burialHasCoord" size="small" text type="warning" @click="clearBurialCoord">清除坐标</el-button>
            <span v-if="burialHasCoord" style="font-size:12px;color:#8c5a3c;font-family:ui-monospace,Menlo,Consolas,monospace">{{ fmtCoord(editForm.burial_lng, editForm.burial_lat) }}</span>
          </div>
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="emit('update:modelValue', false)">取消</el-button>
        <el-button type="primary" @click="saveMember">保存</el-button>
      </template>
    </el-dialog>

    <!-- 生僻字查字面板 -->
    <HanziPicker v-model="hanziVisible" @pick="onHanziPick" />

    <!-- 葬地地图打点（选点只写当前表单 editForm 的 burial_lng/burial_lat，不借用其他记录） -->
    <MapPicker
      v-model:visible="burialMapVisible"
      :lng="editForm.burial_lng || 0"
      :lat="editForm.burial_lat || 0"
      :place="editForm.burial_place || ''"
      title="📍 葬地地图打点"
      @confirm="onBurialPicked"
    />

<AccountPwDialog v-model:visible="acctPw.visible" :name="acctPw.name" :password="acctPw.password" />
</template>

<script setup>
import { ref, reactive, computed, watch, onMounted, onBeforeUnmount } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import api from '../api'
import { normalizeDeathFields, isDeathMark , lunarTextToInput } from '../utils/dateFormat'
import { canViewDNA } from '../utils/auth'
import { detectCompoundSplit, confirmCompoundSurname } from '../utils/compoundSurname'
import { isJiantiao, adoptRoomOptions, legacyRoomIdOf, LINE_FOSTER } from '../utils/adoptInfo'
import { isRuzhui, isChuzhui, ruzhuiKindLabel, ruzhuiWife, ruzhuiSuspectWife } from '../utils/ruzhui'
import { normalizeMemberGeneration } from '../utils/memberGeneration'
import { lineageParentId } from '../utils/lineage'
import { previewGenerationShift, confirmGenerationShift } from '../utils/generationShift'
import { createMemberLabeler, spouseOptionLabel, memberDisplayName } from '../utils/memberLabel'
import { hasCoord, fmtCoord } from '../utils/geo'
import HanziPicker from './HanziPicker.vue'
import MapPicker from './MapPicker.vue'

// 十二时辰（存单字，显示补「时」）
const HOURS = ['子', '丑', '寅', '卯', '辰', '巳', '午', '未', '申', '酉', '戌', '亥']
// 打开弹窗时的日期快照：只用于「没改过就别重算」，防止把公历显示值当农历再换算一遍
const initBirthDate = ref('')
const initDeathDate = ref('')
import AccountPwDialog from './AccountPwDialog.vue'

// 成员编辑弹窗（全站唯一）：成员管理列表 与 成员资料页 都用这一个，
// 避免两处字段/校验不一致。2026-11-07 属主要求合并。
const props = defineProps({
  modelValue: { type: Boolean, default: false },
  member: { type: Object, default: null },     // 传 null = 新增
  members: { type: Array, default: () => [] }, // 父母/子女下拉的候选
  branches: { type: Array, default: () => [] },
  familySurname: { type: String, default: '' },
  // 外姓入谱（外姓同宗）开关：开时姓氏栏可自由填写/修改；关时固定本族姓（改前行为）
  allowForeignSurname: { type: Boolean, default: false },
  // 复姓表（后端 /settings/family-surname 下发）：姓 1 字 + 名 2 字以上时检测「疑似复姓」
  compoundSurnames: { type: Array, default: () => [] },
  // 新增时的弹窗标题（宝塔式方位快捷添加用：「新增父亲/新增兄妹/新增儿子…」；编辑时仍为「编辑成员」）
  newTitle: { type: String, default: '新增成员' },
  // 新增时的顶部说明条（快捷添加的上下文与预填说明；编辑时不显示）
  hint: { type: String, default: '' },
  // 保存后是否弹「新增成员初始密码」：宝塔式方位快捷添加是连续操作（可能紧接着世代顺移确认/刷新图），
  // 传 false 时不在弹窗上再叠一层初始密码框；常规新增/编辑入口保持 true（改前行为）。
  showAccountPw: { type: Boolean, default: true }
})
const emit = defineEmits(['update:modelValue', 'saved', 'closed'])
const acctPw = ref({ visible: false, name: '', password: '' })
watch(() => props.modelValue, (v) => { if (v) openEdit() })
// 关闭原因：保存成功关闭（true）还是取消/点叉/ESC（false）。给父组件区分「保存后待办」与「取消清场」
let closedBySave = false
function onDialogClosed() {
  const saved = closedBySave
  closedBySave = false
  emit('closed', { saved })
}

const editForm = reactive({})

// 葬地地图打点：只作用于当前编辑表单（成员编辑），墓址为空先拦住、不拿别的记录顶替
const burialMapVisible = ref(false)
const burialHasCoord = computed(() => hasCoord(editForm.burial_lng, editForm.burial_lat))
function openBurialMap() {
  if (!String(editForm.burial_place || '').trim()) {
    ElMessage.warning('请先填写葬地')
    return
  }
  burialMapVisible.value = true
}
function onBurialPicked(p) {
  editForm.burial_lng = Number(p.lng) || 0
  editForm.burial_lat = Number(p.lat) || 0
  ElMessage.success(`已选点：${fmtCoord(editForm.burial_lng, editForm.burial_lat)}`)
}
function clearBurialCoord() {
  editForm.burial_lng = 0
  editForm.burial_lat = 0
  ElMessage.success('已清除葬地坐标（保存后生效）')
}

// 生僻字查字面板
const hanziVisible = ref(false)
const hanziTarget = ref('given_name')
function openHanzi(field) {
  hanziTarget.value = field
  hanziVisible.value = true
}
function onHanziPick(ch) {
  const k = hanziTarget.value
  if (!k) return
  editForm[k] = (editForm[k] || '') + ch
}
const originalBranchId = ref(0)  // 打开编辑时的原房支，用于判断房支是否变更
// 复姓检测：记住「打开时的姓名」，只在姓名被改动/新增时提示；同一次弹窗里选「否」后不再重复问
const originalFullName = ref('')
const compoundAsked = ref('')
const clanTypes = ['本生', '嗣子', '兼祧', '入赘', '招赘', '出赘', '养子', '出继外姓']
// 入赘/赘婿（复用 clan_type='入赘'，不新增字段）：妻没有字段可存，
// 用「他的子女的 mother_id」推断（见 utils/ruzhui.js），在此显示可让录入者核对。
const ruzhuiEditWife = computed(() => {
  if (!isRuzhui(editForm)) return ''
  const w = ruzhuiWife(editForm, props.members || [])
  return w ? (w.name || ((w.surname || '') + (w.given_name || ''))) : ''
})
const ruzhuiEditHint = computed(() => {
  if (!isRuzhui(editForm)) return ''
  const kind = String(editForm.clan_type || '').includes('招赘') || String(editForm.clan_type || '').includes('招贅') ? '招赘' : '入赘'
  const wife = ruzhuiEditWife.value
  const wifeTip = wife
    ? `据子女的生母推断，妻为「${wife}」。`
    : '妻：据其子女的「生母」自动推断（给子女填好生母即可识别，无需另填字段）。'
  return `${kind}：复用「宗法=${kind}」作标记。${wifeTip} 世系图/谱书不把他当主根或始祖；挂岳父/女方线；牒记式关系格写「${kind}」。`
})
// 出赘（本姓男子出赘外族）：不挂岳父、不作主根/始祖，行传正文写「出赘（妻儿子女不再入本姓谱）」
const chuzhuiEditHint = computed(() => {
  if (!isChuzhui(editForm)) return ''
  return '出赘：本姓男子出赘外族，妻儿子女不再入本姓谱。世系图/谱书不把他当主根或始祖，也不挂岳父；行传正文写「出赘」。'
})
// 自动识别疑似入赘（2026-12-25）：男 + 无生父 + 子女的母亲为本谱女性 + 未标入赘。
// 命中时显示黄色提示，可一键「标记为入赘」（只改 clan_type，保存后生效），也可忽略不改。
const ruzhuiSuspectIgnored = ref(false)
const ruzhuiSuspect = computed(() => {
  if (ruzhuiSuspectIgnored.value) return null
  if (!editForm.id) return null // 新增成员尚无子女，不可能命中
  return ruzhuiSuspectWife(editForm, props.members || [])
})
const ruzhuiSuspectHint = computed(() => {
  const w = ruzhuiSuspect.value
  if (!w) return ''
  const nm = w.name || ((w.surname || '') + (w.given_name || '')) || '（无姓名）'
  return `该成员无生父、其子女的母亲为「${nm}」（本谱女性），可能是入赘（赘婿）；若不标入赘，谱书里可能被当成该支始祖。`
})
function markAsRuzhui() {
  editForm.clan_type = '入赘'
  ElMessage.success('已标记为「入赘/赘婿」，点「保存」后生效')
}
function ignoreRuzhuiSuspect() {
  ruzhuiSuspectIgnored.value = true
}
// 生父候选（2026-12-25 放宽）：全部男性（排除本人），**上一世代排在前面**。
// 以前只列「上一世代」——但用户要把同世的 B 设成 A 的父亲时（A=1 世、B=1 世）根本选不到 B，
// 「选父后自动推算世代 + 冲突时整支顺移」就走不通。现在可选任意男性，选完自动把本人世代
// 填成「父世代 + 1」，保存时再弹确认把本人/后代整支顺移。
// 注意 `props.members || [].filter(...)` 的写法是运算符优先级 bug（filter 永远不会执行，
// 返回的是全员）——必须用括号把 filter 挂在数组上。
function sortCandidatesByExpectedGen(list, expectedGen) {
  return [...list].sort((a, b) => {
    const ga = Number(a.generation) || 0
    const gb = Number(b.generation) || 0
    const wa = expectedGen ? (ga === expectedGen ? 0 : 1) : 0
    const wb = expectedGen ? (gb === expectedGen ? 0 : 1) : 0
    if (wa !== wb) return wa - wb
    if (ga !== gb) return ga - gb
    return (Number(a.id) || 0) - (Number(b.id) || 0)
  })
}
const fatherCandidates = computed(() => {
  const selfId = Number(editForm.id) || 0
  const list = (props.members || []).filter(m => m.gender === 1 && (!selfId || Number(m.id) !== selfId))
  if (editForm.record_type === '外纪') return sortCandidatesByExpectedGen(list, 0)
  const g = Number(editForm.generation) || 0
  return sortCandidatesByExpectedGen(list, g > 0 ? g - 1 : 0)
})

// 过继候选（按各自规则，保持原口径）：
//   嗣父/养父 = 上一世代男性；嗣祖 = 上两代及以上男性（世代 ≤ 本人-2）；
//   外纪只按性别筛；未填世代时暂列全部男性，填完自动收窄。
function adoptCandidates(a) {
  const selfId = Number(editForm.id) || 0
  const list = (props.members || []).filter(m => !selfId || Number(m.id) !== selfId)
  const kind = (a && a.kind) || '嗣父'
  if (kind === '嗣祖') {
    if (editForm.record_type === '外纪') return list.filter(m => m.gender === 1)
    const g = Number(editForm.generation) || 0
    return list.filter(m => m.gender === 1 && (!g || (Number(m.generation) || 0) <= g - 2))
  }
  if (editForm.record_type === '外纪') return list.filter(m => m.gender === 1)
  const g = Number(editForm.generation) || 0
  return list.filter(m => m.gender === 1 && (!g || (Number(m.generation) || 0) === g - 1))
}

// 未填世代（或世代为 NaN/0）时给个明确提示：候选暂列全部男性，填完世代后自动收窄
const generationMissing = computed(() => {
  if (editForm.record_type === '外纪') return false
  return !(Number(editForm.generation) > 0)
})

// 生母候选：同样放宽为全部女性（上一世代排前），选完自动按「母世代 + 1」推本人世代
const motherCandidates = computed(() => {
  const selfId = Number(editForm.id) || 0
  const list = (props.members || []).filter(m => m.gender === 2 && (!selfId || Number(m.id) !== selfId))
  if (editForm.record_type === '外纪') return sortCandidatesByExpectedGen(list, 0)
  const g = Number(editForm.generation) || 0
  return sortCandidatesByExpectedGen(list, g > 0 ? g - 1 : 0)
})

// ===== 父母字段显示防御（2026-12-24）=====
// 下拉的候选项会按性别/世代过滤；当前值不在候选里时，Element Plus Select 会直接显示原始 id。
// 这里为任何「不在候选里」的当前值补一条选项：查得到人显示姓名，查不到才显示「未知(id)」。
function memberOf(id) {
  const n = Number(id) || 0
  if (!n) return null
  return (props.members || []).find(m => Number(m.id) === n) || null
}
function memberNameOf(id) {
  const m = memberOf(id)
  return m ? (m.name || ((m.surname || '') + (m.given_name || ''))) : ''
}
function spouseOfId(id) {
  const n = Number(id) || 0
  if (!n) return null
  const inEdit = (editMotherCandidates.value || []).find(s => Number(s.id) === n)
  if (inEdit) return inEdit
  for (const list of Object.values(fatherSpouseCache.value || {})) {
    const s = (list || []).find(x => Number(x.id) === n)
    if (s) return s
  }
  return null
}
const fatherExtraOption = computed(() => {
  const id = Number(editForm.father_id) || 0
  if (!id || fatherCandidates.value.some(m => Number(m.id) === id)) return null
  const m = memberOf(id)
  if (!m) return { id, label: `未知(${id})` }
  // 指向女性成员时把性别也标出来（提示这是历史脏数据，不是生父）
  return { id, label: memberLabel.value(m) + (Number(m.gender) === 2 ? '·女' : '') }
})
const motherExtraOption = computed(() => {
  const id = Number(editForm.mother_id) || 0
  if (!id || motherCandidates.value.some(m => Number(m.id) === id)) return null
  const m = memberOf(id)
  return { id, label: m ? memberLabel.value(m) : `未知(${id})` }
})
const motherSpouseExtraOption = computed(() => {
  const id = Number(editForm.mother_spouse_id) || 0
  if (!id || (editMotherCandidates.value || []).some(s => Number(s.id) === id)) return null
  const s = spouseOfId(id)
  return { id, label: s ? spouseCandidateLabel(s, editForm.father_id) : `未知(${id})` }
})
function adoptFatherExtra(a) {
  const id = Number(a && a.father_id) || 0
  if (!id) return null
  if (adoptCandidates(a).some(m => Number(m.id) === id)) return null
  const m = memberOf(id)
  return { id, label: m ? memberLabel.value(m) : `未知(${id})` }
}
function adoptMotherExtra(a) {
  const id = Number(a && a.mother_spouse_id) || 0
  if (!id) return null
  const list = (a && fatherSpouseCache.value[a.father_id]) || []
  if (list.some(m => Number(m.id) === id)) return null
  const s = spouseOfId(id)
  if (s) return { id, label: spouseCandidateLabel(s, a && a.father_id) }
  return { id, label: `未知(${id})` }
}

// 历史数据提示：原 father_id 指向女性 → 已按生母显示（保存后写回 mother_id）
const parentFixHint = computed(() => {
  if (!editForm._parentRefFixed && !editForm.parent_ref_fixed) return ''
  const nm = editForm._parentRefFixedName || (editForm.mother_id ? memberNameOf(editForm.mother_id) : '')
  return `历史数据：原「生父」指向女性成员${nm ? '「' + nm + '」' : ''}，已按「生母」显示；保存后会自动写回生母字段（不丢数据）。`
})
// father_id 仍指向女性、但已有生母/配偶母记录：只提示并可一键挪到生母
const femaleFatherHint = computed(() => {
  if (!editForm._fatherRefIsFemale) return ''
  const nm = editForm._fatherRefIsFemaleName || (editForm.father_id ? memberNameOf(editForm.father_id) : '')
  return `当前「生父」指向女性成员${nm ? '「' + nm + '」' : ''}；已有生母/配偶母记录，未自动改写。可点下方按钮挪到「生母」。`
})
function moveFemaleFatherToMother() {
  const id = Number(editForm.father_id) || 0
  if (!id) return
  editForm.mother_id = id
  editForm.father_id = null
  editForm._parentRefFixed = true
  editForm._parentRefFixedName = memberNameOf(id)
  editForm._fatherRefIsFemale = false
  ElMessage.success('已改到「生母」位置，保存后生效')
}

function genLabel(m) {
  if (m.record_type === '外纪') {
    const waiji = (props.members || []).filter(x => x.record_type === '外纪')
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
  const waiji = (props.members || []).filter(x => x.record_type === '外纪')
  if (waiji.length === 0) return `外纪${editForm.generation + 1}世`
  const base = Math.min(...waiji.map(x => x.generation))
  return `外纪${editForm.generation - base + 1}世`
})

// 下拉候选统一标签：姓名（父名之子/女）；无父名 姓名（第N世）；同名同父再带 #id
// 只影响展示，:value 仍是成员 id。
const memberLabel = computed(() => createMemberLabeler(props.members || []))
function spouseCandidateLabel(s, ownerId) {
  const owner = memberOf(ownerId)
  return spouseOptionLabel(s, owner ? memberDisplayName(owner) : '')
}

const sonCandidates = computed(() => {
  return (props.members || []).filter(m => m.id !== editForm.id)
})

const sonPositionText = computed(() => {
  if (!editForm.son_id) return ''
  const son = (props.members || []).find(m => m.id === editForm.son_id)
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
  const father = (props.members || []).find(m => Number(m.id) === Number(fid))
  // 选了生父：拉他的配偶作为生母候选，并默认选正配
  loadEditMotherCandidates().then(() => {
    if (!editForm.mother_spouse_id) {
      const main = editMotherCandidates.value.find(x => x.type === '正配') || editMotherCandidates.value[0]
      if (main) editForm.mother_spouse_id = main.id
    }
  })
  if (father) {
    // 规则：子女世代 = 父.generation + 1（父世代缺失时保持用户已填的值，绝不置空/NaN）
    // 外纪父辈允许 0（外纪 1 世 = 0），所以外纪用 fg+1、内纪只在 fg≥1 时推。
    const fg = Number(father.generation)
    if (Number.isFinite(fg) && (editForm.record_type === '外纪' || fg > 0)) {
      editForm.generation = Math.max(editForm.record_type === '外纪' ? 0 : 1, Math.trunc(fg) + 1)
    }
    // 自动继承父亲的房支：未手动选择房支时，跟随父亲
    if ((!editForm.branch_id || editForm.branch_id === 0) && father.branch_id) {
      editForm.branch_id = father.branch_id
    }
    // 兼祧父亲才有归房；换父亲后原归属房作废，必须重新选房
    editForm.lineage_side = ''
    editForm.lineage_adoption_id = null
  }
  loadEditMotherCandidates()
}

// 选生母：与生父同规则（生母世代 + 1）；外纪不动
function onMotherChange(mid) {
  const m = (props.members || []).find(x => Number(x.id) === Number(mid))
  if (!m) return
  if (editForm.record_type === '外纪') return
  const mg = Number(m.generation)
  if (Number.isFinite(mg) && mg > 0) {
    editForm.generation = Math.max(1, Math.trunc(mg) + 1)
  }
}

function onSonChange(sid) {
  if (!sid) {
    if (editForm.record_type === '外纪') {
      editForm.generation = 0
    }
    return
  }
  const son = (props.members || []).find(m => Number(m.id) === Number(sid))
  if (son) {
    // 同理：儿子世代 - 1；世代缺失时不写入 NaN。
    // 内纪父亲最小第 1 世：儿子第 1 世时父亲算出来是 0，兜底为 1 并提示。
    const sg = Number(son.generation)
    if (Number.isFinite(sg)) {
      const g = Math.trunc(sg) - 1
      if (editForm.record_type === '外纪') {
        editForm.generation = Math.max(0, g)
      } else if (g >= 1) {
        editForm.generation = g
      } else {
        editForm.generation = 1
        ElMessage.warning('儿子已是第 1 世，内纪父亲的世代不能小于 1，请确认世代')
      }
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
    editForm.generation = editForm.id ? null : 1
  }
}
const motherSpouseCandidates = ref([]) // 当前成员的配偶（生母候选人）
const fatherSpouses = ref([])           // 父亲的配偶（用于显示生母名称）
const editMotherCandidates = ref([])    // 编辑时生母下拉选项
const fatherSpouseCache = ref({})
async function loadFatherSpouses(fid) {
  if (!fid) return []
  if (!fatherSpouseCache.value[fid]) {
    try {
      const { data } = await api.get(`/members/${fid}/spouses`)
      fatherSpouseCache.value[fid] = data || []
    } catch (e) {
      fatherSpouseCache.value[fid] = []
    }
  }
  return fatherSpouseCache.value[fid]
}
// 切换过继类型：清掉配偶与不再符合新候选口径的父/祖选择，再同步宗法
function onAdoptKindChange(a) {
  a.mother_id = null; a.mother_spouse_id = null
  const cand = adoptCandidates(a)
  if (a.father_id && !cand.some(m => Number(m.id) === Number(a.father_id))) a.father_id = null
  syncClanTypeByAdoption()
}
async function onAdoptFatherChange(a) {
  a.mother_id = null; a.mother_spouse_id = null
  // 世代自动推算：嗣父/养父 → 父世代 + 1；嗣祖 → 祖父世代 + 2（内纪下限 1、外纪下限 0）
  const adoptFather = (props.members || []).find(m => Number(m.id) === Number(a.father_id))
  if (adoptFather) {
    const delta = (a && a.kind === '嗣祖') ? 2 : 1
    const fg = Number(adoptFather.generation)
    const floor = editForm.record_type === '外纪' ? 0 : 1
    if (Number.isFinite(fg) && (editForm.record_type === '外纪' || fg > 0)) {
      editForm.generation = Math.max(floor, Math.trunc(fg) + delta)
    }
  }
  const list = await loadFatherSpouses(a.father_id)
  const main = list.find(x => x.type === '正配') || list[0]
  if (main) a.mother_spouse_id = main.id
  syncClanTypeByAdoption()
}


// 这个成员的父亲是谁（当前编辑的是子女，父亲在候选成员里）→ 是否兼祧
const fatherIsJiantiao = computed(() => {
  const fid = Number(editForm.father_id) || 0
  if (!fid) return false
  const f = (props.members || []).find(m => Number(m.id) === fid)
  return isJiantiao(f)
})
const fatherJiantiaoName = computed(() => {
  const fid = Number(editForm.father_id) || 0
  const f = (props.members || []).find(m => Number(m.id) === fid) || {}
  return f.name || ((f.surname || '') + (f.given_name || '')) || '父亲'
})
// 兼祧父亲的「按房」选项：本房（生父 AB）+ 每位本谱嗣父/养父那一房（value=0 或 member_adoptions.id）
const roomOptions = computed(() => {
  const fid = Number(editForm.father_id) || 0
  if (!fid) return []
  const getMember = (id) => (props.members || []).find(m => Number(m.id) === Number(id)) || null
  const father = getMember(fid)
  const opts = adoptRoomOptions(father, getMember)
  const cur = Number(editForm.lineage_adoption_id) || 0
  if (cur > 0 && !opts.some(o => Number(o.value) === cur)) {
    opts.push({ value: cur, kind: '嗣父', label: '原归属房（已不在该父亲名下）' })
  }
  return opts
})
// 一条嗣父行的「有效」判定：选了本谱成员或填了谱外姓名，保存后才会真正入 member_adoptions
function fosterRowFilled(a) { return !!(a && a.kind === '嗣父' && (a.father_id || String(a.father_text || '').trim())) }

// 嗣父/养父选了人 → 宗法自动跟着变：
//   嗣父 ≥2 条 → 兼祧；=1 条 → 嗣子；有养父 → 养子；都删光 → 原本生（仅当当前是自动设的嗣子/养子/兼祧）
function syncClanTypeByAdoption() {
  const rows = editForm.adoptions || []
  const fosterCount = rows.filter(fosterRowFilled).length
  const hasRaise = rows.some(a => a.kind === '养父' && (a.father_id || String(a.father_text || '').trim()))
  if (fosterCount >= 2) editForm.clan_type = '兼祧'
  else if (fosterCount === 1) editForm.clan_type = '嗣子'
  else if (hasRaise) editForm.clan_type = '养子'
  // 行删光了：如果当前宗法是自动设上去的，回退成「本生」
  else if (['嗣子', '养子', '兼祧'].includes(editForm.clan_type)) editForm.clan_type = '本生'
}

// 用户在下拉里主动选「兼祧」：不覆盖选择，只保证至少有 2 条「嗣父」行让用户填第二位
function onClanTypeChange(val) {
  if (val !== '兼祧') return
  if (!Array.isArray(editForm.adoptions)) editForm.adoptions = []
  let fosterRows = editForm.adoptions.filter(a => a.kind === '嗣父').length
  while (fosterRows < 2) {
    editForm.adoptions.push({ father_id: null, mother_id: null, mother_spouse_id: null, father_text: '', kind: '嗣父', note: '' })
    fosterRows++
  }
}
function removeAdoption(i) {
  editForm.adoptions.splice(i, 1)
  syncClanTypeByAdoption()
}

function addAdoption() {
  if (!Array.isArray(editForm.adoptions)) editForm.adoptions = []
  editForm.adoptions.push({ father_id: null, mother_id: null, mother_spouse_id: null, father_text: '', kind: '嗣父', note: '' })
}
// 过继/收养说明气泡：点「?」打开/关闭；点页面其它地方也会关闭
const adoptTipVisible = ref(false)
const adoptTipHtml = '<div>每行是「父母」一对：<b>生父/生母</b>、<b>嗣父/嗣母</b>、<b>养父/养母</b>、<b>嗣祖/嗣祖母</b>。父与母都从本族成员里选。</div><div style="margin-top:6px"><b>外族人是生父</b>：生父不在本谱时，把姓名填在生父框右边的输入框里。</div><div style="margin-top:6px">兼祧＝加多条「嗣父」；生父在本谱＝出继（生父侧）/ 入继（嗣父侧）；生父在谱外＝收养。</div><div style="margin-top:6px"><b>嗣祖</b>＝本人是孙辈、过继给祖辈承嗣（只能选上两代及以上的男性）；可多条（兼祧嗣孙）；行传写「出继X为嗣孙」。</div><div style="margin-top:6px;color:#999">点问号打开；再点问号或点页面其它地方关闭。</div>'
const adoptQRef = ref(null)
function toggleAdoptTip() {
  adoptTipVisible.value = !adoptTipVisible.value
}
function onDocClickForTip(e) {
  if (!adoptTipVisible.value) return
  const el = adoptQRef.value
  if (el && (el === e.target || el.contains(e.target))) return
  adoptTipVisible.value = false
}
onMounted(() => document.addEventListener('click', onDocClickForTip))
onBeforeUnmount(() => document.removeEventListener('click', onDocClickForTip))


function openEdit() {
  const copy = JSON.parse(JSON.stringify(props.member || {}))
  // 先清空：birth_date 是纯 UI 字段（接口不返回），不清会把上一个成员的出生日期带进来
  Object.keys(editForm).forEach(k => delete editForm[k])
  Object.assign(editForm, copy)
  // 葬地坐标：老数据/新成员没有时归零（0=未打点），只回显当前成员自己的坐标
  editForm.burial_place = editForm.burial_place || ''
  editForm.burial_lng = Number(editForm.burial_lng) || 0
  editForm.burial_lat = Number(editForm.burial_lat) || 0
  originalBranchId.value = (props.member || {}).branch_id || 0
  ruzhuiSuspectIgnored.value = false
  originalFullName.value = `${(props.member || {}).surname || ''}${(props.member || {}).given_name || ''}`
  compoundAsked.value = ''
  if (!editForm.surname) editForm.surname = props.familySurname || ''
  // 初始化出生/卒年日期字段（只用本成员自己的日期；日历口径决定显示与解释口径）
  editForm.birth_calendar = editForm.birth_calendar || 'solar'
  editForm.death_calendar = editForm.death_calendar || 'solar'
  editForm.birth_hour = editForm.birth_hour || ''
  editForm.death_hour = editForm.death_hour || ''
  // 显示口径为农历且有农历文字时，输入框回显农历日期（与下拉框口径一致）；解析不了就沿用原值
  const lunarB = editForm.birth_calendar === 'lunar' ? lunarTextToInput(editForm.birth_lunar) : ''
  const lunarD = editForm.death_calendar === 'lunar' ? lunarTextToInput(editForm.death_lunar || editForm.death_era) : ''
  editForm.birth_date = lunarB || editForm.birth_gregorian || ''
  editForm.death_date = lunarD || editForm.death_gregorian || ''
  initBirthDate.value = editForm.birth_date
  initDeathDate.value = editForm.death_date
  {
    const w = String(editForm.death_era || '').trim()
    if (isDeathMark(w)) editForm.death_gregorian = w
  }
  // 过继/收养关系（嗣父/养父/嗣祖，可多条）
  editForm.adoptions = JSON.parse(JSON.stringify((props.member || {}).adoptions || []))
  // 兼祧子女归属（兼容字段：生父线 / 嗣父线）；老数据为空
  editForm.lineage_side = editForm.lineage_side || ''
  // 按房归属：已有 lineage_adoption_id 用它；老数据只有 lineage_side=嗣父 → 兼容映射到主嗣父房
  if (editForm.id) {
    editForm.lineage_adoption_id = Number(editForm.lineage_adoption_id) || 0
    if (!editForm.lineage_adoption_id) {
      const fid = Number(editForm.father_id) || 0
      const f = fid ? (props.members || []).find(m => Number(m.id) === fid) : null
      if (f && isJiantiao(f)) editForm.lineage_adoption_id = legacyRoomIdOf(f, editForm)
    }
  } else {
    // 新增子女：先不选中（保存时若父亲兼祧则必选一房）
    editForm.lineage_adoption_id = null
  }
  // 新增成员默认第 1 世（内纪）/ 0 世（外纪 1 世），用户仍可自己改；避免世代空着保存被拦
  if (!editForm.id) {
    if (editForm.record_type === '外纪') {
      if (editForm.generation === undefined || editForm.generation === null || editForm.generation === '') editForm.generation = 0
    } else if (!(Number(editForm.generation) > 0)) {
      editForm.generation = 1
    }
  }
  // 新增成员「添加子女」行（保存时一起建；编辑成员时不用）
  if (!Array.isArray(editForm.newChildren)) editForm.newChildren = []
  // 0 不是有效 id：转成 null，选择框才会显示灰色「父 / 母」占位
  editForm.father_id = editForm.father_id || null
  editForm.mother_id = editForm.mother_id || null
  editForm.mother_spouse_id = editForm.mother_spouse_id || null
  editForm.adoptions.forEach(a => { a.father_id = a.father_id || null; a.mother_id = a.mother_id || null; a.mother_spouse_id = a.mother_spouse_id || null })
  // 嗣母候选=嗣父的配偶（spouses.id）：打开编辑时预取，已有嗣母也能显示姓名/名分而不是「未知(id)」
  editForm.adoptions.forEach(a => { if (a.father_id) loadFatherSpouses(a.father_id) })
  // 历史脏数据：father_id 指向女性成员（女性成员「添加子女」时误写进生父）。
  // 无生母/配偶母记录 → 自动显示在「生母」位置并提示（保存后写回 mother_id，不丢数据）；
  // 已有母记录（有配偶口径）→ 不改字段，只提示，可用「挪到生母」一键规范化。
  {
    const fid = Number(editForm.father_id) || 0
    const f = fid ? memberOf(fid) : null
    if (f && Number(f.gender) === 2) {
      if (!editForm.mother_id && !editForm.mother_spouse_id) {
        editForm.mother_id = fid
        editForm.father_id = null
        editForm._parentRefFixed = true
        editForm._parentRefFixedName = memberNameOf(fid)
      } else {
        editForm._fatherRefIsFemale = true
        editForm._fatherRefIsFemaleName = memberNameOf(fid)
      }
    }
    // 后端读接口已按生母纠正（parent_ref_fixed）：只补提示
    if (editForm.parent_ref_fixed) {
      editForm._parentRefFixed = true
      if (!editForm._parentRefFixedName && editForm.mother_id) editForm._parentRefFixedName = memberNameOf(editForm.mother_id)
    }
  }
  emit('update:modelValue', true)
  // 预加载编辑时的生母候选人
  loadEditMotherCandidates()
}

async function loadEditMotherCandidates() {
  if (!editForm.father_id) { editMotherCandidates.value = []; return }
  try {
    const { data } = await api.get(`/members/${editForm.father_id}/spouses`)
    editMotherCandidates.value = data || []
  } catch (e) { editMotherCandidates.value = [] }
}

// 统计某成员的后代数量（沿挂树上辈：父优先、无父取母）
function countDescendants(memberId) {
  let count = 0
  const queue = [memberId]
  const visited = new Set()
  while (queue.length) {
    const pid = queue.shift()
    for (const m of props.members || []) {
      if (lineageParentId(m) === pid && !visited.has(m.id)) {
        visited.add(m.id)
        count++
        queue.push(m.id)
      }
    }
  }
  return count
}

// ===== 新增成员：同时添加子女（2026-12-25）=====
// 子女世代 = 当前成员世代 + 1（内纪下限 1；新成员的外纪子女仍按内纪入库，与详情页「添加子女」同口径）
const newChildGenText = computed(() => {
  const g = Number(editForm.generation)
  if (!Number.isFinite(g)) return '—'
  return String(Math.max(1, Math.trunc(g) + 1))
})
function addNewChild() {
  if (!Array.isArray(editForm.newChildren)) editForm.newChildren = []
  editForm.newChildren.push({ given_name: '', gender: 1, rank: '', birth: '' })
}
// 取「填了内容」的子女行（空行忽略）；只填了排行/出生年没填姓名 → 由保存前校验拦住
function pendingNewChildren() {
  const rows = Array.isArray(editForm.newChildren) ? editForm.newChildren : []
  return rows.map((c, i) => {
    const given = String(c.given_name || '').trim()
    const rank = String(c.rank || '').trim()
    const birth = String(c.birth || '').trim()
    return { row: i + 1, given_name: given, gender: Number(c.gender) === 2 ? 2 : 1, rank, birth, touched: !!(given || rank || birth) }
  }).filter(c => c.touched)
}

function escHtml(s) {
  return String(s == null ? '' : s).replace(/[&<>"']/g, ch => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[ch]))
}

function showAccountPasswords(list) {
  const html = `<div style="line-height:2">${list.map(x => `<div><b>${escHtml(x.name)}</b>：<span style="font-family:monospace">${escHtml(x.password)}</span></div>`).join('')}</div>
    <div style="color:#909399;font-size:12px;margin-top:6px">首次登录请输入姓名与上列初始密码；登录后请尽快修改。</div>`
  ElMessageBox.alert(html, '新增成员初始密码', { dangerouslyUseHTMLString: true, confirmButtonText: '知道了' }).catch(() => {})
}

async function saveMember() {
  await convertDate()       // 确保出生换算已执行
  await deathConvertDate()  // 卒年/卒期同样按所选历换算
  // 保存前按嗣父条数再同步一次宗法（≥2=兼祧 / =1=嗣子 / 养父=养子）
  syncClanTypeByAdoption()
  // 父亲是兼祧：必须选归哪一房（本房 / 嗣父房…），否则分不出「每一房自己的子嗣」
  if (fatherIsJiantiao.value && (editForm.lineage_adoption_id === null || editForm.lineage_adoption_id === undefined || editForm.lineage_adoption_id === '')) {
    ElMessage.warning('请选择子女归属：本房 / 嗣父房')
    return
  }
  // 复姓检测：新增/编辑成员时，姓 1 字 + 名 2 字以上且「姓+名首字」在复姓表 → 弹一次提示。
  // 外姓入谱关闭时本族成员锁定本族姓，不弹（属主口径）；选「否/关闭」后同一次弹窗不再重复问。
  if (props.allowForeignSurname) {
    const full = `${editForm.surname || ''}${editForm.given_name || ''}`
    const compound = detectCompoundSplit(editForm.surname, editForm.given_name, props.compoundSurnames)
    if (compound && compound !== compoundAsked.value && full !== originalFullName.value) {
      const yes = await confirmCompoundSurname(compound)
      if (yes) {
        // 是：姓 = 两字复姓，名 = 去掉首字
        editForm.surname = compound
        editForm.given_name = Array.from(String(editForm.given_name).trim()).slice(1).join('')
      } else {
        // 否：保持首字拆（姓=欧、名=阳修），本次弹窗内不再重复问
        compoundAsked.value = compound
      }
    }
  }
  // 归属写入：兼祧父亲 → 写 lineage_adoption_id（0=本房，>0=该房关系 id），并派生兼容字段 lineage_side；
  // 非兼祧 → 保持旧兼容字段与已有归属房不动（单嗣父/普通出继与改前一致）
  const roomSel = editForm.lineage_adoption_id === null || editForm.lineage_adoption_id === undefined || editForm.lineage_adoption_id === ''
    ? null : Number(editForm.lineage_adoption_id)
  const roomID = fatherIsJiantiao.value
    ? (Number.isFinite(roomSel) && roomSel > 0 ? roomSel : 0)
    : (Number.isFinite(Number(editForm.lineage_adoption_id)) && Number(editForm.lineage_adoption_id) > 0 ? Number(editForm.lineage_adoption_id) : 0)
  const lineageSide = fatherIsJiantiao.value
    ? (roomID > 0 ? LINE_FOSTER : '生父')
    : (editForm.lineage_side || '')
  // 葬地清空/坐标不成对 → 坐标一并归零（保存后接口 burial_lng=burial_lat=0，不留「有坐标无葬地」）
  if (!String(editForm.burial_place || '').trim() || !hasCoord(editForm.burial_lng, editForm.burial_lat)) {
    editForm.burial_lng = 0
    editForm.burial_lat = 0
  }
  const payload = { ...editForm, lineage_side: lineageSide, lineage_adoption_id: roomID }
  // 接口返回的 biography 是「生平条目聚合文本」（展示用）；members.biography 的库中原值在 biography_raw。
  // 编辑成员其他字段时把原值原样回写，避免把聚合文本覆盖进旧字段（旧字段保留作无条目时回退）。
  if (Object.prototype.hasOwnProperty.call(editForm, 'biography_raw')) {
    payload.biography = editForm.biography_raw || ''
  }
  delete payload.biography_raw
  // 纯 UI / 只读提示字段，不提交给后端
  ;['parent_ref_fixed', 'father_ref_is_female', '_parentRefFixed', '_parentRefFixedName',
    '_fatherRefIsFemale', '_fatherRefIsFemaleName', 'newChildren'].forEach(k => { delete payload[k] })
  // 选择框空着是 null，提交前统一回 0
  ;['father_id', 'mother_id', 'mother_spouse_id', 'son_id'].forEach(k => { if (!payload[k]) payload[k] = 0 })
  if (Array.isArray(payload.adoptions)) {
    payload.adoptions = payload.adoptions.map(a => ({ ...a, father_id: a.father_id || 0, mother_id: a.mother_id || 0, mother_spouse_id: a.mother_spouse_id || 0 }))
  }
  payload.name = (payload.surname || '') + (payload.given_name || '')
  // 房支规范化：未选择时清空 branch_id 与 branch 文本（避免旧文本被后端重新匹配）
  payload.branch_id = payload.branch_id || 0
  if (!payload.branch_id) payload.branch = ''
  // 卒年规范化：留空=在世；"已逝"等标记转存 death_era
  normalizeDeathFields(payload)
  // 世代防御（提交前）：内纪必须 ≥1 的整数；NaN/''/0 → 编辑时保留原值（不传字段）、新增时拦住并提示
  const genCheck = normalizeMemberGeneration(payload, { old: props.member })
  if (genCheck.blocked) {
    ElMessage.warning(genCheck.message)
    return
  }
  if (genCheck.message) ElMessage.warning(genCheck.message)
  // birth_gregorian/death_gregorian 已由换算函数设置，不再从 UI 日期覆盖；
  // birth_calendar/death_calendar 要入库：它决定详情页与行傳按农历还是公历显示。
  delete payload.birth_date
  delete payload.death_date
  // 编辑已有成员且房支变更：若有后代，确认是否一起归入新分支
  if (editForm.id && (payload.branch_id || 0) !== (originalBranchId.value || 0)) {
    const desc = countDescendants(editForm.id)
    if (desc > 0) {
      const bname = (props.branches || []).find(b => b.id === payload.branch_id)?.name || '未分房'
      try {
        await ElMessageBox.confirm(
          `该成员有 ${desc} 个后代，将一起归入「${bname}」，是否继续？`,
          '房支变更',
          { type: 'warning', confirmButtonText: '继续', cancelButtonText: '取消' }
        )
      } catch { return }
    }
  }
  // 新增成员「添加子女」：保存前校验（只填排行/出生年没填姓名 → 拦住；内纪要先有世代）
  const childRows = !editForm.id ? pendingNewChildren() : []
  const childNoName = childRows.filter(c => !c.given_name)
  if (childNoName.length) {
    ElMessage.warning(`添加子女：第 ${childNoName.map(c => c.row).join('、')} 行缺少姓名`)
    return
  }
  if (childRows.length && editForm.record_type !== '外纪' && !(Number(editForm.generation) >= 1)) {
    ElMessage.warning('请先填写当前成员的世代，再添加子女（子女世代 = 当前 + 1）')
    return
  }
  // 世代顺移预览（2026-12-25）：保存前向后端要「谁从几世变几世」的清单；
  // 有顺移 → 弹窗确认（可取消，取消则不保存）。后端保存时仍按同口径重算（绕过前端也生效）。
  const genPlan = await previewGenerationShift(payload)
  if (genPlan && Array.isArray(genPlan.changes) && genPlan.changes.some(x => x.changed)) {
    const ok = await confirmGenerationShift(genPlan)
    if (!ok) return
  }
  let r
  try {
    if (editForm.id) { r = await api.put(`/members/${editForm.id}`, payload) }
    else { r = await api.post('/members', payload) }
  } catch (e) {
    const msg = e?.response?.data?.error || e.message || '保存失败'
    ElMessage.error('保存失败：' + msg)
    return
  }
  if (r.data && r.data.draft) {
    closedBySave = true
    emit('update:modelValue', false)
    ElMessage.success(r.data.message || '已提交审核')
    if (childRows.length) ElMessage.warning('子女需等审核通过后再添加到该成员（成员详情 → 添加子女）')
    // 告诉父组件「保存流程已结束（但只是草稿）」：宝塔式快捷添加据此不再做改父母/排行等后续写库
    emit('saved', { ...(r.data || {}), _draft: true })
    return
  }
  // 新增成员成功后，紧接着把「添加子女」里的子女一起建好（世代 = 当前成员 + 1）
  const createdParent = r.data || {}
  const passwords = []
  if (createdParent.account_password) passwords.push({ name: createdParent.name || payload.name || '', password: createdParent.account_password })
  const childErrors = []
  let childCount = 0
  if (!editForm.id && childRows.length) {
    const parentID = Number(createdParent.id) || 0
    const parentSurname = createdParent.surname || payload.surname || ''
    const parentGenRaw = Number(createdParent.generation)
    const parentGen = Number.isFinite(parentGenRaw) ? Math.trunc(parentGenRaw) : Math.trunc(Number(editForm.generation) || 0)
    const childGen = Math.max(1, parentGen + 1)
    const parentIsFemale = Number(createdParent.gender != null ? createdParent.gender : editForm.gender) === 2
    for (const c of childRows) {
      const childPayload = {
        surname: parentSurname,
        given_name: c.given_name,
        name: parentSurname + c.given_name,
        gender: c.gender,
        rank: c.rank,
        birth_calendar: 'solar',
        birth_gregorian: /^\d{4}$/.test(c.birth) ? c.birth : '',
        death_gregorian: '',
        father_id: parentIsFemale ? 0 : parentID,
        mother_id: parentIsFemale ? parentID : 0,
        mother_spouse_id: 0,
        generation: childGen,
        generation_word: '',
        clan_type: '本生',
        record_type: '内纪',
        lineage_side: '',
        lineage_adoption_id: 0,
        branch_id: createdParent.branch_id || payload.branch_id || 0,
        branch: createdParent.branch || payload.branch || '',
        zi: '', hao: '', adoptions: [],
        native_place: '', current_place: '', phone: '', occupation: '', education: '', title: '', burial_place: '', married_out: ''
      }
      try {
        const cr = await api.post('/members', childPayload)
        if (cr.data && cr.data.draft) { childErrors.push(`「${c.given_name}」已提交审核`); continue }
        childCount++
        if (cr.data && cr.data.account_password) passwords.push({ name: cr.data.name || childPayload.name, password: cr.data.account_password })
      } catch (e2) {
        childErrors.push(`「${c.given_name}」：${e2?.response?.data?.error || e2.message || '保存失败'}`)
      }
    }
  }
  closedBySave = true
  emit('update:modelValue', false)
  const shifted = Array.isArray(createdParent.generation_changes) ? createdParent.generation_changes.filter(x => x.changed).length : 0
  // 把新建/更新后的成员对象回传给父组件（宝塔式方位快捷添加需要新成员的 id/世代/排行做后续关联）
  if (childErrors.length) {
    ElMessage.error(`成员已保存，但部分子女未添加：${childErrors.join('；')}`)
  } else {
    ElMessage.success(`已保存${childCount ? `（含 ${childCount} 名子女）` : ''}${shifted ? `，世代顺移 ${shifted} 人` : ''}`)
  }
  if (props.showAccountPw) {
    if (passwords.length === 1) {
      acctPw.value = { visible: true, name: passwords[0].name, password: passwords[0].password }
    } else if (passwords.length > 1) {
      showAccountPasswords(passwords)
    }
  }
  emit('saved', createdParent)
}

async function convertDate() {
  const d = (editForm.birth_date || '').trim()
  // 没改过日期就不重算：老数据按农历显示时，框里放的是公历换算值，
  // 一失焦就按农历再换一次会把日期算歪。
  if (d && d === initBirthDate.value) return
  if (!d) {
    // 用户清空了出生日期 → 清空所有出生相关字段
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
    // 农历 → 公历
    const { data } = await api.get(`/lunar/to-solar?y=${m[1]}&m=${m[2]}&d=${m[3]}`)
    editForm.birth_gregorian = data.gregorian
    editForm.birth_lunar = data.lunar
    editForm.birth_ganzhi = data.ganzhi
    editForm.birth_era = data.era + data.eraYear
    ElMessage.success(`公历：${data.gregorian}，${data.lunar}`)
  } else {
    // 公历 → 农历
    const { data } = await api.get(`/lunar/convert?y=${m[1]}&m=${m[2]}&d=${m[3]}`)
    editForm.birth_gregorian = d
    editForm.birth_lunar = data.lunar
    editForm.birth_ganzhi = data.ganzhi
    editForm.birth_era = data.era + data.eraYear
    ElMessage.success(`农历：${data.lunar}`)
  }
}

// 卒年/卒期换算：与出生同一套规则（公历/农历、只填年份、留空=在世、「已逝」标记）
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
  // 「已逝 / 已故 / 殁…」：只记标记，不换算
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
    editForm.death_lunar = data.lunar
    editForm.death_ganzhi = data.ganzhi
    editForm.death_era = data.era + data.eraYear
    ElMessage.success(`公历：${data.gregorian}，${data.lunar}`)
  } else {
    const { data } = await api.get(`/lunar/convert?y=${m[1]}&m=${m[2]}&d=${m[3]}`)
    editForm.death_gregorian = d
    editForm.death_lunar = data.lunar
    editForm.death_ganzhi = data.ganzhi
    editForm.death_era = data.era + data.eraYear
    ElMessage.success(`农历：${data.lunar}`)
  }
}
</script>
