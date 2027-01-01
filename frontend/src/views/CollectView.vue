<template>
  <div class="collect-page">
    <div class="collect-card">
      <div class="collect-head">
        <div class="collect-seal">谱</div>
        <h1>{{ info.family_name || '族谱信息采集' }}</h1>
        <p class="collect-sub">族人信息采集 · 提交后由理事会审核入谱</p>
      </div>

      <div v-if="loading" class="collect-loading">
        <el-skeleton :rows="6" animated />
      </div>

      <el-result v-else-if="!info.valid" icon="warning" title="采集链接不可用" :sub-title="info.reason || '采集链接无效'">
        <template #extra>
          <div class="hint">请联系理事会（理事长）重新生成采集链接。</div>
        </template>
      </el-result>

      <template v-else>
        <el-alert v-if="info.note" :title="`采集说明：${info.note}`" type="info" :closable="false" show-icon class="mb" />
        <el-alert v-if="info.allow_append" type="info" :closable="false" show-icon class="mb"
          title="这个链接可以新增一位族人，也可以为已有成员补充资料（提交后同样需要审核）" />

        <div v-if="submittedId" class="submitted-box">
          <el-result icon="success" title="已提交，等待理事会审核" :sub-title="submitMessage" />
          <el-alert v-if="info.allow_append" type="success" :closable="false" show-icon class="mb"
            title="同一链接可继续采集其他族人：点「再填一位」即可。" />
          <div class="status-actions">
            <el-button type="primary" plain @click="checkStatus">查询审核进度</el-button>
            <el-button @click="resetForNext">再填一位</el-button>
            <span v-if="statusText" class="status-text">{{ statusText }}</span>
          </div>
        </div>

        <el-form v-else label-position="top" class="collect-form" @submit.prevent>
          <el-form-item v-if="info.allow_append" label="填报类型">
            <el-radio-group v-model="form.mode">
              <el-radio-button value="create">新增族人</el-radio-button>
              <el-radio-button value="append">补充已有成员</el-radio-button>
            </el-radio-group>
          </el-form-item>

          <template v-if="form.mode === 'append'">
            <div class="grid-2">
              <el-form-item label="要补充的成员姓名" required>
                <el-input v-model.trim="form.target_member_name" placeholder="请填写本谱里的姓名（如：李某某）" maxlength="60" />
              </el-form-item>
              <el-form-item label="世代（同名时必填）">
                <el-input-number v-model="form.target_generation" :min="1" :max="200" style="width:100%" placeholder="第几世" />
              </el-form-item>
            </div>
            <el-form-item label="房支（同名时可辅助定位，可选）">
              <el-select v-model="form.branch_choice" filterable style="width:100%">
                <el-option label="不限房支（按姓名/世代匹配）" :value="0" />
                <el-option v-for="b in info.branches" :key="'ab' + b.id" :label="branchOptionLabel(b)" :value="b.id" />
                <el-option label="其它（手填房支名）" :value="-1" />
              </el-select>
              <el-input v-if="Number(form.branch_choice) === -1" v-model.trim="form.branch_manual"
                placeholder="请填写房支名称（如：长房）" maxlength="60" class="branch-input" />
            </el-form-item>
            <div class="hint">只填想补充的内容；未填的字段不会改动原记录。同名成员有多位时请填写世代，或选择房支缩小范围（不同房支不会被当成同一人）。</div>
          </template>

          <template v-else>
            <div class="grid-2">
              <el-form-item label="姓">
                <el-input v-model.trim="form.surname" :placeholder="info.family_surname || '如：李'" maxlength="20" />
              </el-form-item>
              <el-form-item label="名" required>
                <el-input v-model.trim="form.given_name" placeholder="请输入名" maxlength="40" />
              </el-form-item>
              <el-form-item label="性别" required>
                <el-radio-group v-model="form.gender">
                  <el-radio-button :value="1">男</el-radio-button>
                  <el-radio-button :value="2">女</el-radio-button>
                </el-radio-group>
              </el-form-item>
              <el-form-item label="世代" required>
                <el-input-number v-model="form.generation" :min="1" :max="200" style="width:100%" placeholder="第几世" />
              </el-form-item>
            </div>
            <div class="grid-2">
              <el-form-item label="生父姓名（可选）">
                <el-input v-model.trim="form.father_name" placeholder="填姓名即可，审核时自动匹配本谱成员" maxlength="60" />
              </el-form-item>
              <el-form-item label="生母姓名（可选）">
                <el-input v-model.trim="form.mother_name" placeholder="填姓名即可" maxlength="60" />
              </el-form-item>
            </div>
            <el-form-item label="房支">
              <el-select v-model="form.branch_choice" filterable style="width:100%">
                <el-option label="未分房（暂不填写）" :value="0" />
                <el-option v-for="b in info.branches" :key="'br' + b.id" :label="branchOptionLabel(b)" :value="b.id" />
                <el-option label="其它（手填房支名）" :value="-1" />
              </el-select>
              <el-input v-if="Number(form.branch_choice) === -1" v-model.trim="form.branch_manual"
                placeholder="请填写房支名称（如：长房）" maxlength="60" class="branch-input" />
            </el-form-item>
            <div class="hint">同一姓名可能有多位族人：请选择所属房支，系统按「姓名 + 房支」区分，不同房支的同名不会被误认为同一人；亲属自述默认归属此房支。</div>
          </template>

          <div class="grid-2">
            <el-form-item label="出生年（可填「失考」）">
              <el-input v-model.trim="form.birth" placeholder="如 1951 或 1951-03-15；不知道可留空或填 失考" />
            </el-form-item>
            <el-form-item label="卒年（在世留空，可填「失考」）">
              <el-input v-model.trim="form.death" placeholder="如 1985 或 1985-07-02；在世留空；失考填 失考" />
            </el-form-item>
            <el-form-item label="籍贯">
              <el-input v-model.trim="form.native_place" placeholder="如：浙江省杭州市" maxlength="120" />
            </el-form-item>
            <el-form-item label="现居地">
              <el-input v-model.trim="form.current_place" placeholder="如：浙江省杭州市西湖区" maxlength="120" />
            </el-form-item>
          </div>

          <el-form-item label="联系电话（可选，不公开）">
            <el-input v-model.trim="form.phone" placeholder="仅用于修谱联络" maxlength="40" />
          </el-form-item>

          <el-form-item label="生平 / 备注">
            <el-input v-model="form.biography" type="textarea" :rows="4" maxlength="2000" show-word-limit
              placeholder="生平事迹、迁徙、职业等（选填）" />
          </el-form-item>

          <div class="sub-section">
            <div class="sub-head">
              <span>配偶（可多位）</span>
              <el-button size="small" @click="addSpouse">+ 添加配偶</el-button>
            </div>
            <div v-for="(s, i) in form.spouses" :key="'sp' + i" class="sub-row">
              <div class="grid-2">
                <el-form-item label="姓"><el-input v-model.trim="s.surname" placeholder="姓" maxlength="20" /></el-form-item>
                <el-form-item label="名"><el-input v-model.trim="s.given_name" placeholder="名" maxlength="40" /></el-form-item>
                <el-form-item label="类型">
                  <el-select v-model="s.type" style="width:100%">
                    <el-option label="正配" value="正配" />
                    <el-option label="继配" value="继配" />
                    <el-option label="侧室" value="侧室" />
                  </el-select>
                </el-form-item>
                <el-form-item v-if="Number(form.gender) === 2" label="婚配类型">
                  <el-select v-model="s.son_in_law_type" style="width:100%">
                    <el-option label="未标（按普通出嫁）" value="" />
                    <el-option v-for="o in SON_IN_LAW_OPTIONS" :key="'csil' + o.value" :label="o.label" :value="o.value" />
                  </el-select>
                </el-form-item>
                <el-form-item label="出生年"><el-input v-model.trim="s.birth" placeholder="如 1955 / 失考" /></el-form-item>
                <el-form-item label="卒年"><el-input v-model.trim="s.death" placeholder="在世留空 / 失考" /></el-form-item>
                <el-form-item label="备注"><el-input v-model.trim="s.remark" placeholder="选填" maxlength="200" /></el-form-item>
              </div>
              <div class="row-actions">
                <el-button size="small" text type="danger" @click="form.spouses.splice(i, 1)">删除这位配偶</el-button>
              </div>
            </div>
            <div v-if="!form.spouses.length" class="empty-tip">暂未填写配偶，可点右上角「+ 添加配偶」。</div>
          </div>

          <div class="sub-section">
            <div class="sub-head">
              <span>子女（可多位）</span>
              <el-button size="small" @click="addChild">+ 添加子女</el-button>
            </div>
            <div v-for="(c, i) in form.children" :key="'ch' + i" class="sub-row">
              <div class="grid-2">
                <el-form-item label="姓"><el-input v-model.trim="c.surname" placeholder="留空随本人姓" maxlength="20" /></el-form-item>
                <el-form-item label="名"><el-input v-model.trim="c.given_name" placeholder="名" maxlength="40" /></el-form-item>
                <el-form-item label="性别">
                  <el-radio-group v-model="c.gender">
                    <el-radio-button :value="1">男</el-radio-button>
                    <el-radio-button :value="2">女</el-radio-button>
                  </el-radio-group>
                </el-form-item>
                <el-form-item label="排行"><el-input v-model.trim="c.rank" placeholder="如 行三 / 长女（选填）" maxlength="30" /></el-form-item>
                <el-form-item label="出生年"><el-input v-model.trim="c.birth" placeholder="如 1980（选填）" /></el-form-item>
                <el-form-item label="卒年"><el-input v-model.trim="c.death" placeholder="在世留空（选填）" /></el-form-item>
              </div>
              <div class="row-actions">
                <el-button size="small" text type="danger" @click="form.children.splice(i, 1)">删除这位子女</el-button>
              </div>
            </div>
            <div v-if="!form.children.length" class="empty-tip">暂未填写子女，可点右上角「+ 添加子女」。</div>
          </div>

          <div class="sub-section">
            <div class="sub-head">
              <span>亲属自述（可选，可多位）</span>
              <span class="sub-tip">填得越多，后台交叉比对越准；只产出待确认建议，不会自动改谱</span>
            </div>
            <div class="grid-2">
              <el-form-item label="祖父姓名">
                <el-input v-model.trim="form.grandfather" placeholder="祖父姓名（选填）" maxlength="60" />
              </el-form-item>
              <el-form-item label="祖母姓名">
                <el-input v-model.trim="form.grandmother" placeholder="祖母姓名（选填）" maxlength="60" />
              </el-form-item>
            </div>

            <div class="rel-group">
              <div class="rel-group-head">
                <span>伯父 / 叔父 / 姑母</span>
                <el-button size="small" @click="addRelative('uncles', '伯父')">+ 添加</el-button>
              </div>
              <div v-for="(r, i) in form.uncles" :key="'un' + i" class="sub-row">
                <div class="grid-2">
                  <el-form-item label="关系">
                    <el-select v-model="r.relation" style="width:100%">
                      <el-option label="伯父" value="伯父" />
                      <el-option label="叔父" value="叔父" />
                      <el-option label="姑母" value="姑母" />
                    </el-select>
                  </el-form-item>
                  <el-form-item label="姓名">
                    <el-input v-model.trim="r.name" placeholder="对方姓名" maxlength="60" />
                  </el-form-item>
                  <el-form-item label="对方父亲名（可选）">
                    <el-input v-model.trim="r.father_name" placeholder="选填" maxlength="60" />
                  </el-form-item>
                  <el-form-item label="排行 / 备注（可选）">
                    <el-input v-model.trim="r.note" placeholder="如 行二 / 备注" maxlength="200" />
                  </el-form-item>
                </div>
                <div class="row-actions">
                  <el-button size="small" text type="danger" @click="form.uncles.splice(i, 1)">删除</el-button>
                </div>
              </div>
              <div v-if="!form.uncles.length" class="empty-tip">未填写，可点右上角「+ 添加」。</div>
            </div>

            <div class="rel-group">
              <div class="rel-group-head">
                <span>舅 / 姨（可选）</span>
                <el-button size="small" @click="addRelative('maternal', '舅')">+ 添加</el-button>
              </div>
              <div v-for="(r, i) in form.maternal" :key="'ma' + i" class="sub-row">
                <div class="grid-2">
                  <el-form-item label="关系">
                    <el-select v-model="r.relation" style="width:100%">
                      <el-option label="舅" value="舅" />
                      <el-option label="姨" value="姨" />
                    </el-select>
                  </el-form-item>
                  <el-form-item label="姓名">
                    <el-input v-model.trim="r.name" placeholder="对方姓名" maxlength="60" />
                  </el-form-item>
                  <el-form-item label="对方父亲名（可选）">
                    <el-input v-model.trim="r.father_name" placeholder="选填" maxlength="60" />
                  </el-form-item>
                  <el-form-item label="备注（可选）">
                    <el-input v-model.trim="r.note" placeholder="选填" maxlength="200" />
                  </el-form-item>
                </div>
                <div class="row-actions">
                  <el-button size="small" text type="danger" @click="form.maternal.splice(i, 1)">删除</el-button>
                </div>
              </div>
              <div v-if="!form.maternal.length" class="empty-tip">未填写，可点右上角「+ 添加」。</div>
            </div>

            <div class="rel-group">
              <div class="rel-group-head">
                <span>兄弟姐妹（可多位）</span>
                <el-button size="small" @click="addRelative('siblings', '兄弟')">+ 添加</el-button>
              </div>
              <div v-for="(r, i) in form.siblings" :key="'si' + i" class="sub-row">
                <div class="grid-2">
                  <el-form-item label="关系">
                    <el-select v-model="r.relation" style="width:100%">
                      <el-option label="兄弟" value="兄弟" />
                      <el-option label="姐妹" value="姐妹" />
                    </el-select>
                  </el-form-item>
                  <el-form-item label="姓名">
                    <el-input v-model.trim="r.name" placeholder="对方姓名" maxlength="60" />
                  </el-form-item>
                  <el-form-item label="排行">
                    <el-input v-model.trim="r.rank" placeholder="如 行三 / 长女（选填）" maxlength="30" />
                  </el-form-item>
                  <el-form-item label="对方父亲名（可选，留空默认同父）">
                    <el-input v-model.trim="r.father_name" placeholder="选填" maxlength="60" />
                  </el-form-item>
                  <el-form-item label="备注（可选）">
                    <el-input v-model.trim="r.note" placeholder="选填" maxlength="200" />
                  </el-form-item>
                </div>
                <div class="row-actions">
                  <el-button size="small" text type="danger" @click="form.siblings.splice(i, 1)">删除</el-button>
                </div>
              </div>
              <div v-if="!form.siblings.length" class="empty-tip">未填写，可点右上角「+ 添加」。</div>
            </div>
            <div class="hint">系统会把您填的「谁是谁的长辈/兄弟」与其他人填的互相比对，提示可能的亲属关系或冲突；确认权在理事会。</div>
          </div>

          <div v-if="form.mode === 'append'" class="hint">
            补充模式不会修改姓名、性别、世代；仅补充上面填写的字段，并新增填写的配偶 / 子女。
          </div>

          <el-button type="primary" size="large" :loading="submitting" class="submit-btn" @click="submit">提交审核</el-button>
          <div class="privacy">
            隐私说明：您填写的信息仅用于族谱修撰，提交后进入审核队列，须经理事会审核通过才会写入族谱；
            联系电话仅用于修谱联络，不会公开展示；本页不采集 DNA、身份证号等敏感信息。
          </div>
        </el-form>
      </template>
    </div>
  </div>
</template>

<script setup>
import { reactive, ref, computed, onMounted } from 'vue'
import { useRoute } from 'vue-router'
import { ElMessage } from 'element-plus'
import api from '../api'
import { SON_IN_LAW_OPTIONS } from '../utils/sonInLaw'

const route = useRoute()
const token = computed(() => String(route.params.token || route.query.t || '').trim())

const loading = ref(true)
const submitting = ref(false)
const submittedId = ref(0)
const submitMessage = ref('已提交，待理事会审核通过后写入族谱')
const statusText = ref('')
const info = reactive({
  valid: false,
  reason: '',
  family_name: '',
  family_surname: '',
  note: '',
  allow_append: false,
  branches: []
})

const form = reactive({
  mode: 'create',
  surname: '',
  given_name: '',
  gender: 1,
  generation: null,
  father_name: '',
  mother_name: '',
  birth: '',
  death: '',
  native_place: '',
  current_place: '',
  biography: '',
  phone: '',
  spouses: [],
  children: [],
  grandfather: '',
  grandmother: '',
  uncles: [],
  maternal: [],
  siblings: [],
  branch_choice: 0,
  branch_manual: '',
  target_member_name: '',
  target_generation: null
})

// 房支下拉显示：按 path 拼出层级名（长房 / 长长房），副名（名讳）放括号里
function branchOptionLabel(b) {
  const list = Array.isArray(info.branches) ? info.branches : []
  const byId = new Map(list.map((x) => [Number(x && x.id), x]))
  const pathIds = String((b && b.path) || '').split('.').map((x) => Number(x)).filter((x) => x > 0)
  const ids = pathIds.length ? pathIds : [Number(b && b.id)]
  const parts = ids.map((id) => String((byId.get(id) || {}).name || '').trim()).filter(Boolean)
  let label = parts.length ? parts.join(' / ') : String((b && b.name) || `房支#${b && b.id}`)
  const sub = String((b && b.subtitle) || '').trim()
  if (sub) label += `（${sub}）`
  return label
}

// 本次提交的房支：选中房支 → id+名称；手填 → 仅名称；未分房 → 空
function currentBranch() {
  const choice = Number(form.branch_choice)
  if (choice > 0) {
    const b = (info.branches || []).find((x) => Number(x.id) === choice)
    if (b) return { id: choice, name: String(b.name || '').trim() }
    return { id: 0, name: '' }
  }
  if (choice === -1) return { id: 0, name: String(form.branch_manual || '').trim() }
  return { id: 0, name: '' }
}

function addSpouse() {
  form.spouses.push({ surname: '', given_name: '', type: '正配', son_in_law_type: '', birth: '', death: '', remark: '' })
}
function addChild() {
  form.children.push({ surname: '', given_name: '', gender: 1, rank: '', birth: '', death: '' })
}
function addRelative(kind, relation) {
  form[kind].push({ relation, name: '', father_name: '', rank: '', note: '' })
}
function hasRelatives() {
  if (String(form.grandfather || '').trim() || String(form.grandmother || '').trim()) return true
  return ['uncles', 'maternal', 'siblings'].some((k) => hasAnyRow(form[k], ['name']))
}
function collectRelatives() {
  const out = []
  const br = currentBranch()
  const push = (relation, name, father, rank, note) => {
    const nm = String(name || '').trim()
    if (!nm) return
    out.push({
      relation,
      name: nm,
      father_name: String(father || '').trim(),
      rank: String(rank || '').trim(),
      note: String(note || '').trim(),
      branch_id: br.id,
      branch: br.name
    })
  }
  push('祖父', form.grandfather)
  push('祖母', form.grandmother)
  for (const r of form.uncles) push(r.relation, r.name, r.father_name, '', r.note)
  for (const r of form.maternal) push(r.relation, r.name, r.father_name, '', r.note)
  for (const r of form.siblings) push(r.relation, r.name, r.father_name, r.rank, r.note)
  return out
}

function hasAnyRow(rows, keys) {
  return (rows || []).some((r) => keys.some((k) => String((r && r[k]) || '').trim() !== ''))
}

async function loadInfo() {
  loading.value = true
  info.valid = false
  info.reason = ''
  try {
    if (!token.value) {
      info.reason = '采集链接无效'
      return
    }
    const { data } = await api.get(`/collect/${encodeURIComponent(token.value)}`)
    Object.assign(info, data || {})
    if (!Array.isArray(info.branches)) info.branches = []
    if (info.valid) {
      if (!form.surname) form.surname = info.family_surname || ''
      const saved = Number(localStorage.getItem('collect_sub_' + token.value) || 0)
      // 仅回显上次提交的编号，不自动跳成功页（同一 token 可多人用）
      if (saved > 0) submittedId.value = 0
    }
  } catch (e) {
    info.valid = false
    info.reason = '链接访问失败，请稍后再试'
  } finally {
    loading.value = false
  }
}

function validate() {
  const mode = info.allow_append ? form.mode : 'create'
  if (Number(form.branch_choice) === -1 && !String(form.branch_manual || '').trim()) {
    ElMessage.warning('请填写房支名称（或改选「未分房」）')
    return false
  }
  if (mode === 'append') {
    if (!String(form.target_member_name || '').trim()) {
      ElMessage.warning('请填写要补充的成员姓名')
      return false
    }
    const filled = form.birth || form.death || form.native_place || form.current_place || form.biography || form.phone ||
      hasAnyRow(form.spouses, ['surname', 'given_name', 'birth', 'death', 'remark']) ||
      hasAnyRow(form.children, ['surname', 'given_name', 'birth', 'death', 'rank']) ||
      hasRelatives()
    if (!filled) {
      ElMessage.warning('请至少填写一项要补充的内容')
      return false
    }
    return true
  }
  if (!String(form.given_name || '').trim()) {
    ElMessage.warning('请填写姓名')
    return false
  }
  if (form.gender !== 1 && form.gender !== 2) {
    ElMessage.warning('请选择性别')
    return false
  }
  if (!(Number(form.generation) >= 1)) {
    ElMessage.warning('请填写正确的世代（1 以上）')
    return false
  }
  return true
}

async function submit() {
  if (submitting.value) return
  if (!validate()) return
  const mode = info.allow_append ? form.mode : 'create'
  const br = currentBranch()
  const payload = {
    branch_id: br.id,
    branch: br.name,
    birth: form.birth || '',
    death: form.death || '',
    native_place: form.native_place || '',
    current_place: form.current_place || '',
    biography: form.biography || '',
    phone: form.phone || '',
    spouses: form.spouses.filter(s => String(s.surname || '').trim() || String(s.given_name || '').trim()),
    children: form.children.filter(c => String(c.surname || '').trim() || String(c.given_name || '').trim()),
    relatives: collectRelatives()
  }
  if (mode === 'append') {
    payload.target_member_name = form.target_member_name
    payload.target_generation = Number(form.target_generation) || 0
  } else {
    Object.assign(payload, {
      surname: form.surname || '',
      given_name: form.given_name || '',
      gender: Number(form.gender) || 1,
      generation: Number(form.generation) || 0,
      father_name: form.father_name || '',
      mother_name: form.mother_name || ''
    })
  }
  submitting.value = true
  try {
    const { data } = await api.post(`/collect/${encodeURIComponent(token.value)}/submit`, payload)
    submittedId.value = Number(data.submission_id) || 0
    submitMessage.value = data.message || '已提交，待理事会审核通过后写入族谱'
    statusText.value = ''
    try { localStorage.setItem('collect_sub_' + token.value, String(submittedId.value)) } catch (e) { /* ignore */ }
    ElMessage.success('提交成功，等待审核')
    window.scrollTo({ top: 0, behavior: 'smooth' })
  } catch (e) {
    ElMessage.error(e?.response?.data?.error || '提交失败，请稍后再试')
  } finally {
    submitting.value = false
  }
}

async function checkStatus() {
  if (!submittedId.value) return
  try {
    const { data } = await api.get(`/collect/${encodeURIComponent(token.value)}/status`, { params: { id: submittedId.value } })
    const map = { pending: '待审核', approved: '已审核通过，已写入族谱', rejected: '已驳回' }
    statusText.value = map[data.status] || data.status || ''
    if (data.status === 'rejected' && data.reason) statusText.value += `：${data.reason}`
  } catch (e) {
    ElMessage.error(e?.response?.data?.error || '查询失败')
  }
}

function resetForNext() {
  submittedId.value = 0
  statusText.value = ''
  const keepSurname = info.family_surname || form.surname
  Object.assign(form, {
    mode: 'create',
    surname: keepSurname,
    given_name: '',
    gender: 1,
    generation: null,
    father_name: '',
    mother_name: '',
    birth: '',
    death: '',
    native_place: '',
    current_place: '',
    biography: '',
    phone: '',
    spouses: [],
    children: [],
    grandfather: '',
    grandmother: '',
    uncles: [],
    maternal: [],
    siblings: [],
    target_member_name: '',
    target_generation: null
  })
}

onMounted(loadInfo)
</script>

<style scoped>
.collect-page {
  min-height: 100vh;
  box-sizing: border-box;
  padding: 26px 14px 48px;
  background: linear-gradient(180deg, #f4ede0 0%, #fbf8f1 100%);
  color: #3d3428;
}
.collect-card {
  max-width: 820px;
  margin: 0 auto;
  padding: 24px 24px 30px;
  background: #fffdf8;
  border: 1px solid #e8dcc4;
  border-radius: 16px;
  box-shadow: 0 10px 30px rgba(105, 84, 52, 0.10);
}
.collect-head { text-align: center; margin-bottom: 16px; }
.collect-seal {
  width: 46px; height: 46px; margin: 0 auto 10px; border-radius: 8px;
  background: #8c3030; color: #fff7e8; font: 600 26px/46px "Songti SC", "SimSun", serif;
  box-shadow: 0 2px 8px rgba(140, 48, 48, 0.25);
}
.collect-head h1 { margin: 0; font-size: 24px; font-weight: 600; color: #5a3522; letter-spacing: 1px; }
.collect-sub { margin: 6px 0 0; font-size: 13px; color: #92836d; }
.collect-loading { padding: 12px 4px; }
.mb { margin-bottom: 12px; }
.collect-form :deep(.el-form-item) { margin-bottom: 14px; }
.collect-form :deep(.el-form-item__label) { padding-bottom: 4px; color: #6f604c; font-size: 13px; }
.grid-2 { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 0 16px; }
.branch-input { margin-top: 8px; }
.sub-section {
  margin: 6px 0 16px;
  padding: 12px 14px;
  border: 1px solid #eee3cf;
  border-radius: 12px;
  background: #fffaf0;
}
.sub-head { display: flex; align-items: center; justify-content: space-between; gap: 8px; flex-wrap: wrap; margin-bottom: 6px; font-size: 14px; font-weight: 600; color: #6b4a2e; }
.sub-tip { font-size: 11px; font-weight: 400; color: #96866e; }
.rel-group { margin-top: 8px; padding-top: 8px; border-top: 1px dashed #eadfc9; }
.rel-group-head { display: flex; align-items: center; justify-content: space-between; font-size: 13px; color: #6b4a2e; margin-bottom: 4px; }
.sub-row { border-top: 1px dashed #eadfc9; margin-top: 6px; padding-top: 10px; }
.row-actions { text-align: right; }
.empty-tip { color: #a59a86; font-size: 12px; padding: 4px 0 2px; }
.hint { color: #8a7c68; font-size: 12px; line-height: 1.7; margin: 2px 0 12px; }
.submit-btn { width: 100%; margin-top: 4px; letter-spacing: 2px; }
.privacy {
  margin-top: 14px;
  padding: 10px 12px;
  border-radius: 8px;
  background: #f6f1e6;
  color: #7a6c58;
  font-size: 12px;
  line-height: 1.75;
}
.submitted-box { padding: 6px 0 2px; }
.status-actions { display: flex; align-items: center; flex-wrap: wrap; gap: 10px; justify-content: center; margin-top: 4px; }
.status-text { font-size: 13px; color: #6f604c; }
@media (max-width: 640px) {
  .collect-page { padding: 0; background: #fffdf8; }
  .collect-card { border: 0; border-radius: 0; box-shadow: none; padding: 18px 14px 30px; }
  .collect-head h1 { font-size: 21px; }
  .grid-2 { grid-template-columns: 1fr; gap: 0; }
  .sub-section { padding: 10px 10px; }
}
</style>
