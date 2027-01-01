<template>
  <div class="spouse-detail">
    <el-button @click="$router.back()" style="margin-bottom: 16px">← 返回</el-button>

    <!-- 本人亦为族内成员（上门女婿/族内女儿一人两记录）：空字段已用成员记录补齐 -->
    <el-alert v-if="spouse.linked_member_id" type="success" :closable="false" show-icon class="linked-alert">
      <template #title>
        <span>此人亦为族内成员{{ spouse.linked_member_name ? `：${spouse.linked_member_name}` : '' }}，本页空缺信息已按成员记录补齐显示（已按当前查看者权限脱敏）。</span>
        <el-button type="primary" size="small" style="margin-left: 12px" @click="goLinkedMember">查看成员资料</el-button>
      </template>
    </el-alert>

    <el-row :gutter="16">
      <!-- 左侧主体 -->
      <el-col :xs="24" :md="16">
        <el-card class="section">
          <template #header>
            <div class="card-header">
              <div class="header-left">
                <el-avatar v-if="spouse.portrait" :src="thumbUrl(spouse.portrait, 120)" :size="48" shape="square" class="avatar" />
                <span class="serif">{{ spouse.name || (spouse.surname || '') + (spouse.given_name || '') }}</span>
                <el-tag size="small" class="spouse-type-tag" :type="spouseTypeTone">{{ spouseTypeLabel }}</el-tag>
                <el-tag v-if="spouse.sort_order" size="small" type="info" effect="plain">第{{ spouseOrderNo(spouse) }}任</el-tag>
                <el-tag v-if="spouseStatusAuto(spouse)" size="small" type="info" effect="plain">丧偶（自动）</el-tag>
                <el-tag v-else-if="spouseStatusLabel(spouse) !== '在婚'" size="small" type="warning" effect="plain">{{ spouseStatusLabel(spouse) }}</el-tag>
              </div>
              <el-button v-if="canEdit()" type="primary" size="small" @click="openEdit">编辑</el-button>
              <el-button v-if="canEdit()" type="warning" plain size="small" @click="toggleDeceased">{{ isDeceased(spouse) ? '撤销已故' : '设已故' }}</el-button>
              <el-button size="small" text @click="openVersions">修改历史</el-button>
            </div>
          </template>

          <div class="info-grid">
            <div class="info-item"><span class="label">{{ ownerLabel }}</span><span class="clickable" @click="goMember">{{ memberName }}<em v-if="spouse.owner_member && spouse.owner_member.generation">第{{ spouse.owner_member.generation }}世</em></span></div>
            <div class="info-item"><span class="label">类型</span><span>{{ spouseTypeLabel }}</span></div>
            <div class="info-item"><span class="label">婚次</span><span>{{ spouse.sort_order ? '第' + spouse.sort_order + '任' : '—' }}</span></div>
            <div class="info-item"><span class="label">婚姻状态</span><span>{{ spouseStatusLabel(spouse) }}</span></div>
            <div class="info-item" v-if="ownerIsFemale"><span class="label">婚配类型</span><span>{{ sonInLawDescription(spouse) }}</span></div>
            <div class="info-item"><span class="label">家世</span><span>{{ spouse.family || '—' }}</span></div>
            <div class="info-item"><span class="label">字</span><span>{{ spouse.zi || '—' }}</span></div>
            <div class="info-item"><span class="label">号</span><span>{{ spouse.hao || '—' }}</span></div>
            <div class="info-item"><span class="label">性别</span><span>{{ spouseGender }}</span></div>
            <div class="info-item" v-if="spouse.zodiac"><span class="label">生肖</span><span>{{ spouse.zodiac }}</span></div>
            <div class="info-item"><span class="label">生卒</span><span>{{ formatLifeDates(spouse) }}</span></div>
            <div class="info-item" v-if="calcAges()"><span class="label">年龄</span><span>{{ calcAges() }}</span></div>
            <div class="info-item" v-if="spouse.occupation"><span class="label">职业</span><span>{{ spouse.occupation }}</span></div>
            <div class="info-item" v-if="spouse.education"><span class="label">学历</span><span>{{ spouse.education }}</span></div>
            <div class="info-item"><span class="label">手机</span><span>{{ spouse.phone || '—' }}</span></div>
            <div class="info-item" v-if="spouse.dna_haploid"><span class="label">单倍体</span><span>{{ spouse.dna_haploid }}</span></div>
            <div class="info-item" v-if="spouse.dna_diploid"><span class="label">二倍体</span><span>{{ spouse.dna_diploid }}</span></div>
            <div class="info-item" v-if="spouse.dna_mito"><span class="label">线粒体</span><span>{{ spouse.dna_mito }}</span></div>
            <div class="info-item"><span class="label">籍贯</span><span>{{ spouse.native_place || '—' }}</span></div>
            <div class="info-item"><span class="label">现居地</span><span>{{ spouse.current_place || '—' }}</span></div>
            <div class="info-item">
              <span class="label">葬地</span>
              <span>{{ spouse.burial_place || '—' }}
                <a v-if="spouseMapUrl" :href="spouseMapUrl" target="_blank" rel="noopener" title="在地图上查看葬地" aria-label="在地图上查看葬地" style="margin-left:4px;text-decoration:none">📍</a>
                <span v-else-if="spouse.burial_place" style="margin-left:6px;font-size:12px;color:#9a8a74">尚未打点</span>
              </span>
            </div>
            <div class="info-item"><span class="label">备注</span><span>{{ spouse.remark || '—' }}</span></div>
          </div>

          <div class="bio">
            <div class="bio-head">
              <h4>生平</h4>
              <div class="bio-head-actions">
                <el-button size="small" type="primary" text @click="goBiography()">{{ bioCount ? `查看传记（${bioCount}）` : '为此人立传' }}</el-button>
                <el-button v-if="canEdit()" size="small" type="primary" text @click="openBioDialog()">+ 新增条目</el-button>
              </div>
            </div>
            <div class="bio-entry" v-for="e in bioEntries" :key="e.id">
              <div class="bio-entry-head">
                <span class="bio-title serif">{{ e.title }}</span>
                <span v-if="canEdit()" class="bio-entry-actions">
                  <el-button size="small" text type="primary" @click="openBioDialog(e)">编辑</el-button>
                  <el-button size="small" text type="danger" @click="deleteBioEntry(e.id)">删除</el-button>
                </span>
              </div>
              <p class="bio-content">{{ e.content }}</p>
            </div>
            <el-empty v-if="!bioEntries.length" description="暂无生平条目" :image-size="40" />
          </div>
        </el-card>

        <!-- 多媒体 -->
        <el-card class="section">
          <template #header>
            <div class="card-header">
              <span>多媒体资料（{{ attachments.length }}）</span>
              <el-upload
                v-if="canEdit()"
                :action="`/api/upload`"
                :data="uploadData"
                :headers="uploadHeaders"
                :show-file-list="false"
                :on-success="onUploadSuccess"
                accept="image/*,video/*,audio/*"
                style="display: inline-block"
              >
                <el-button type="primary" size="small">上传多媒体</el-button>
              </el-upload>
            </div>
          </template>
          <el-radio-group v-model="mediaCategory" size="small" style="margin-bottom: 12px;">
            <el-radio-button value="全部">全部</el-radio-button>
            <el-radio-button value="照片">照片</el-radio-button>
            <el-radio-button value="视频">视频</el-radio-button>
            <el-radio-button value="音频">音频</el-radio-button>
          </el-radio-group>
          <div class="media-grid" v-if="filteredAttachments.length">
            <div class="media-item" v-for="a in filteredAttachments" :key="a.id" @click="openMediaViewer(a)" style="cursor:pointer">
              <div class="media-thumb" v-if="isVideo(a)">
                <el-image :src="thumbUrl(a.path, 400)" fit="cover" class="media-img" />
                <div class="play-overlay"><span class="play-icon">▶</span></div>
              </div>
              <el-image v-else-if="isPhoto(a)" :src="thumbUrl(a.path, 400)" fit="cover" class="media-img" :preview-src-list="[a.path]" />
              <audio v-else-if="isAudio(a)" :src="a.path" controls class="media-audio"></audio>
              <el-image v-else :src="thumbUrl(a.path, 400)" fit="cover" class="media-img" />
              <div class="media-actions" v-if="canEdit()">
                <el-button v-if="isPhoto(a)" size="small" text @click="setAsPortrait(a.path)">设头像</el-button>
                <el-button size="small" text type="danger" @click="deleteAttachment(a.id)">删除</el-button>
              </div>
            </div>
          </div>
          <el-empty v-else description="暂无多媒体" :image-size="40" />
        </el-card>
      </el-col>

      <!-- 右侧：关联关系 + 子女 -->
      <el-col :xs="24" :md="8">
        <el-card class="section">
          <template #header><span>关联关系</span></template>
          <div class="rel-item" v-if="spouse.owner_member">
            <span class="rel-label">{{ spouse.owner_member.label }}</span>
            <router-link :to="`/member/${spouse.owner_member.id}`" class="child-link">{{ spouse.owner_member.name }}</router-link>
            <span class="child-sub" v-if="spouse.owner_member.generation">第{{ spouse.owner_member.generation }}世</span>
            <el-tag size="small" :type="spouse.type === '正配' ? 'danger' : spouse.type === '继配' ? 'warning' : 'info'">{{ spouse.type }}{{ spouse.sort_order ? ' · 第' + spouse.sort_order + '任' : '' }}</el-tag>
          </div>
          <div class="rel-item" v-for="par in (spouse.owner_parents || [])" :key="par.kind + par.id">
            <span class="rel-label">{{ par.label }}</span>
            <router-link :to="par.kind === 'spouse' ? `/spouse/${par.id}` : `/member/${par.id}`" class="child-link">{{ par.name }}</router-link>
            <span class="child-sub" v-if="par.generation">第{{ par.generation }}世</span>
          </div>
          <div class="rel-item" v-for="par in (spouse.linked_parents || [])" :key="'lp' + par.kind + par.id">
            <span class="rel-label">{{ par.label }}</span>
            <router-link :to="par.kind === 'spouse' ? `/spouse/${par.id}` : `/member/${par.id}`" class="child-link">{{ par.name }}</router-link>
            <span class="child-sub" v-if="par.generation">第{{ par.generation }}世</span>
            <el-tag v-if="par.note" size="small" type="info" effect="plain">{{ par.note }}</el-tag>
          </div>
          <div class="rel-item" v-for="sib in (spouse.linked_siblings || [])" :key="'ls' + sib.id">
            <span class="rel-label">{{ sib.label }}</span>
            <router-link :to="`/member/${sib.id}`" class="child-link">{{ sib.name }}</router-link>
            <span class="child-sub" v-if="sib.generation">第{{ sib.generation }}世</span>
          </div>
          <div class="rel-item" v-if="spouse.linked_member_id">
            <span class="rel-label">本人</span>
            <router-link :to="`/member/${spouse.linked_member_id}`" class="child-link">{{ spouse.linked_member_name || '族内成员' }}</router-link>
            <span class="child-sub">亦为族内成员</span>
          </div>
          <el-empty v-if="!spouse.owner_member && !(spouse.owner_parents || []).length" description="暂无关联关系" :image-size="40" />
        </el-card>
        <el-card class="section">
          <template #header><span>子女（{{ children.length }}）</span></template>
          <div class="child-item" v-for="ch in children" :key="ch.id">
            <span class="rel-label">{{ ch.gender === 1 ? '儿子' : ch.gender === 2 ? '女儿' : '子女' }}</span>
            <router-link :to="`/member/${ch.id}`" class="child-link">{{ ch.name || (ch.surname || '') + (ch.given_name || '') }}</router-link>
            <span class="child-sub">第{{ ch.generation }}世<el-tag v-if="ch.adopt_kind" size="small" type="warning" style="margin-left:6px">{{ childAdoptLabel({ child_adopt_kind: ch.adopt_kind, gender: ch.gender }) }}</el-tag><el-tag v-if="ch.attribution === 'inferred'" size="small" type="info" effect="plain" style="margin-left:6px">唯一配偶推定</el-tag></span>
            <span class="child-sub" v-if="ch.adopt_kind && ch.birth_father_name">生父 {{ ch.birth_father_name }}</span>
            <span class="child-sub" v-if="ch.adopt_kind && ch.birth_mother_name">生母 {{ ch.birth_mother_name }}</span>
            <span v-for="sp in (ch.spouses || [])" :key="sp.id" class="inlaw">{{ sp.label }} <router-link :to="`/spouse/${sp.id}`" class="child-link">{{ sp.name }}</router-link></span>
          </div>
          <el-empty v-if="!children.length" description="暂无子女" :image-size="40" />
          <p class="rel-note" v-if="children.length">归属口径：生母有记录的按记录归；{{ ownerLabel }}仅一位配偶时，未记生母的子女归该配偶名下。</p>
          <template v-if="childrenUnrecorded.length">
            <div class="unrecorded-head">{{ ownerLabel }}的子女 · 生母未记（{{ childrenUnrecorded.length }}）</div>
            <div class="child-item" v-for="ch in childrenUnrecorded" :key="'u' + ch.id">
              <span class="rel-label">{{ ch.gender === 1 ? '儿子' : ch.gender === 2 ? '女儿' : '子女' }}</span>
              <router-link :to="`/member/${ch.id}`" class="child-link">{{ ch.name || (ch.surname || '') + (ch.given_name || '') }}</router-link>
              <span class="child-sub">第{{ ch.generation }}世</span>
              <span v-for="sp in (ch.spouses || [])" :key="sp.id" class="inlaw">{{ sp.label }} <router-link :to="`/spouse/${sp.id}`" class="child-link">{{ sp.name }}</router-link></span>
            </div>
            <p class="rel-note">{{ ownerLabel }}有多位配偶，这些子女未记生母，未归到具体配偶名下，核定后在子女资料里补生母即可归位。</p>
          </template>
        </el-card>
      </el-col>
    </el-row>

    <!-- 编辑弹窗 -->
    <el-dialog v-model="editVisible" title="编辑配偶" width="500px">
      <el-alert v-if="spouse.linked_member_id" type="info" :closable="false" show-icon style="margin-bottom: 12px"
        title="此人亦为族内成员：详情页空缺信息由成员记录补齐显示，下方只编辑配偶记录本身；本人信息请到成员资料页修改。" />
      <el-form :model="editForm" label-width="80px">
        <!-- 从已有成员选：把本条配偶记录关联到一位本谱已有成员（不另建成员档案，姓名/生卒/葬地取成员记录） -->
        <el-form-item label="关联成员">
          <div class="link-pick">
            <el-select v-model="linkMemberId" filterable clearable :loading="linkLoading"
                       placeholder="可选：从已有成员里选一位关联（不另建成员档案）" style="width:100%"
                       @change="onLinkMemberChange">
              <el-option v-for="m in linkCandidates" :key="'link' + m.id" :label="memberLabel(m)" :value="m.id" />
            </el-select>
            <span v-if="linkPicked" class="link-hint">已选：{{ memberLabel(linkPicked) }}（保存后本条配偶记录关联该成员：姓名/生卒/职业/葬地取成员记录，两人互为配偶）</span>
            <span v-else-if="spouse.linked_member_id" class="link-hint">已关联本谱成员{{ spouse.linked_member_name ? '：' + spouse.linked_member_name : '' }}；不改选 = 保持原关联不变（选别的成员 = 改关联，保存后生效）。</span>
            <span v-else class="link-hint">不选 = 保持谱外配偶（按下面填写的资料）。选一位已有成员可免去重复录入，资料页/世系图/谱书同步显示夫妻关系。</span>
          </div>
        </el-form-item>
        <el-row :gutter="12">
          <el-col :span="12"><el-form-item label="姓"><div class="hz-inline"><el-input v-model="editForm.surname" placeholder="配偶姓氏" /><el-button size="small" text type="primary" @click="openHanzi('surname')">生僻字</el-button></div></el-form-item></el-col>
          <el-col :span="12"><el-form-item label="名"><div class="hz-inline"><el-input v-model="editForm.given_name" placeholder="配偶名" /><el-button size="small" text type="primary" @click="openHanzi('given_name')">生僻字</el-button></div></el-form-item></el-col>
        </el-row>
        <el-form-item v-if="!ownerIsFemale" label="类型"><el-select v-model="editForm.type"><el-option :label="zhengpeiOptionLabel" value="正配" /><el-option label="继配" value="继配" /><el-option label="侧室" value="侧室" /></el-select></el-form-item>
        <el-form-item label="婚次">
          <div style="display:flex;gap:8px;align-items:center;flex-wrap:wrap">
            <el-input v-model="editForm.sort_order" placeholder="留空 = 保持原婚次" style="width:150px" inputmode="numeric" />
            <span v-if="ownerIsFemale" style="color:#909399;font-size:12px">第 N 任（婚次 1~N 按先后排：第 1 任、第 2 任…，可填第 {{ editOrderRange.min }}~{{ editOrderRange.max }} 任，≤{{ spouseOrderMax }}）；留空 = 保持原婚次；与已有婚次冲突时自动顺延</span>
            <span v-else style="color:#909399;font-size:12px">第 N 任（{{ editForm.type || '该名分' }}可填第 {{ editOrderRange.min }}~{{ editOrderRange.max }} 任，≤{{ spouseOrderMax }}）；名分优先：正配永远在最前，继配/侧室不能越过正配，要排第一请先把名分改为正配；留空 = 保持原婚次；与已有婚次冲突时同类其余自动顺延</span>
          </div>
        </el-form-item>
        <el-form-item label="婚姻状态">
          <div style="display:flex;gap:8px;align-items:center;flex-wrap:wrap">
            <el-select v-model="editForm.marital_status" style="width:170px"
                       :placeholder="editForm.death_date ? '丧偶（自动）' : '在婚（默认）'">
              <el-option v-for="o in MARITAL_OPTIONS" :key="'ms-' + o.value" :label="o.label" :value="o.value" />
              <el-option v-if="editForm.marital_status !== ''" label="未填（按卒年自动）" value="" />
            </el-select>
            <span style="color:#909399;font-size:12px">留空 = 在婚；卒年有值时自动推断丧偶，手动设了以手动为准</span>
          </div>
        </el-form-item>
        <el-form-item v-if="ownerIsFemale" label="婚配类型">
          <div style="display:flex;gap:8px;align-items:center;flex-wrap:wrap">
            <el-radio-group v-model="editForm.son_in_law_type">
              <el-radio-button value="">未标</el-radio-button>
              <el-radio-button v-for="o in SON_IN_LAW_OPTIONS" :key="'sil-' + o.value" :value="o.value">{{ o.label }}</el-radio-button>
            </el-radio-group>
            <span style="color:#909399;font-size:12px">这是「女儿」的配偶：<b>普通出嫁</b>=行传写「適」；<b>入赘</b>=外姓男进来改女方姓，谱挂男线；<b>招赘</b>=外姓男进来不改姓，谱挂女方线；<b>嫖赘</b>=夫死妻再招夫（图上用字）；<b>由聘子</b>=携前婚子女再嫁、子女改男方姓；<b>未标</b>=按普通出嫁（老数据同此）</span>
          </div>
        </el-form-item>
        <el-form-item label="家世"><el-input v-model="editForm.family" /></el-form-item>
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
            <el-select v-model="editForm.birth_calendar" style="width:88px"><el-option label="公历" value="solar" /><el-option label="农历" value="lunar" /></el-select>
            <el-input v-model="editForm.birth_date" placeholder="如 1951" title="出生：只填年份 1951，或填 1951-03-15；农历用左侧下拉；完全不知留空" style="width:150px" @blur="spouseConvertDate" />
            <el-select v-model="editForm.birth_hour" clearable placeholder="时辰（不详）" style="width:120px">
              <el-option v-for="h in HOURS" :key="'pbh'+h" :label="h + '时'" :value="h" />
            </el-select>
            <span style="color:#909399;font-size:12px">只知年份可只填 1951；农历请先选左侧「农历」</span>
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
            <el-select v-model="editForm.death_calendar" style="width:88px"><el-option label="公历" value="solar" /><el-option label="农历" value="lunar" /></el-select>
            <el-input v-model="editForm.death_date" placeholder="如 1985" title="卒年：填 1985 或 1985-07-02；在世留空；已故但卒年不详可填「失考」" style="width:150px" @blur="spouseDeathConvertDate" />
            <el-select v-model="editForm.death_hour" clearable placeholder="时辰（不详）" style="width:120px">
              <el-option v-for="h in HOURS" :key="'pdh'+h" :label="h + '时'" :value="h" />
            </el-select>
          </div>
        </el-form-item>
        <el-row :gutter="12">
          <el-col :span="12"><el-form-item label="职业"><el-input v-model="editForm.occupation" placeholder="如：教师 / 医生" /></el-form-item></el-col>
          <el-col :span="12"><el-form-item label="学历"><el-input v-model="editForm.education" placeholder="如：本科 / 举人" /></el-form-item></el-col>
        </el-row>
        <el-row :gutter="12">
          <el-col :span="12"><el-form-item label="手机"><el-input v-model="editForm.phone" placeholder="手机号码" /></el-form-item></el-col>
        </el-row>
        <el-row :gutter="12" v-if="canViewDNA()">
          <el-col :span="24"><el-form-item label="单倍体"><el-input v-model="editForm.dna_haploid" placeholder="单倍体DNA编码" /></el-form-item></el-col>
        </el-row>
        <el-row :gutter="12" v-if="canViewDNA()">
          <el-col :span="24"><el-form-item label="二倍体"><el-input v-model="editForm.dna_diploid" placeholder="二倍体DNA编码" /></el-form-item></el-col>
        </el-row>
        <el-row :gutter="12" v-if="canViewDNA()">
          <el-col :span="24"><el-form-item label="线粒体"><el-input v-model="editForm.dna_mito" placeholder="线粒体DNA编码" /></el-form-item></el-col>
        </el-row>
        <el-row :gutter="12">
          <el-col :span="12"><el-form-item label="字"><el-input v-model="editForm.zi" /></el-form-item></el-col>
          <el-col :span="12"><el-form-item label="号"><el-input v-model="editForm.hao" /></el-form-item></el-col>
        </el-row>
        <el-form-item label="籍贯"><el-input v-model="editForm.native_place" /></el-form-item>
        <el-form-item label="现居地"><el-input v-model="editForm.current_place" /></el-form-item>
        <el-form-item label="葬地">
          <div style="display:flex;gap:8px;align-items:center;flex-wrap:wrap;width:100%">
            <el-input v-model="editForm.burial_place" style="flex:1;min-width:160px" />
            <el-button size="small" @click="openBurialMap">📍 地图打点</el-button>
            <el-button v-if="burialHasCoord" size="small" text type="warning" @click="clearBurialCoord">清除坐标</el-button>
            <span v-if="burialHasCoord" style="font-size:12px;color:#8c5a3c;font-family:ui-monospace,Menlo,Consolas,monospace">{{ fmtCoord(editForm.burial_lng, editForm.burial_lat) }}</span>
          </div>
        </el-form-item>
        <el-form-item label="备注"><el-input v-model="editForm.remark" placeholder="例如：婚配经过、续弦年份等备注" /></el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="editVisible = false">取消</el-button>
        <el-button type="primary" @click="saveSpouse">保存</el-button>
      </template>
    </el-dialog>

    <!-- 生僻字查字面板 -->
    <HanziPicker v-model="hanziVisible" @pick="onHanziPick" />

    <!-- 葬地地图打点：只取当前配偶表单字段（不回落所属成员墓址） -->
    <MapPicker
      v-model:visible="burialMapVisible"
      :lng="editForm.burial_lng || 0"
      :lat="editForm.burial_lat || 0"
      :place="editForm.burial_place || ''"
      title="📍 葬地地图打点"
      @confirm="onBurialPicked"
    />

    <!-- 生平条目弹窗 -->
    <el-dialog v-model="bioVisible" :title="bioForm.id ? '编辑条目' : '新增条目'" width="640px">
      <el-form :model="bioForm" label-width="60px">
        <el-form-item label="标题"><el-input v-model="bioForm.title" placeholder="如：生平 / 迁居 / 功绩 / 轶事" /></el-form-item>
        <el-form-item label="内容"><el-input type="textarea" v-model="bioForm.content" :rows="6" placeholder="输入该条目的内容" /></el-form-item>

        <!-- AI 优化（病句排查 + 美化）-->
        <div class="ai-polish-box" v-if="canUseAI()">
          <div class="ai-polish-row">
            <span class="ai-polish-label">✨ AI 优化</span>
            <el-button size="small" type="warning" plain :loading="aiPolishing" @click="aiPolish">病句排查 + 美化</el-button>
          </div>
          <div class="ai-polish-row">
            <span class="ai-polish-label">📝 AI 生成小传</span>
            <el-select v-model="aiGenStyle" size="small" style="width: 104px">
              <el-option label="传记体" value="传记体" />
              <el-option label="简洁" value="简洁" />
              <el-option label="文言" value="文言" />
            </el-select>
            <el-select v-model="aiGenLength" size="small" style="width: 84px">
              <el-option label="短" value="短" />
              <el-option label="中" value="中" />
              <el-option label="长" value="长" />
            </el-select>
            <el-button size="small" type="success" plain :loading="aiGenerating" @click="aiGenerateBio">按档案生成</el-button>
          </div>
          <div class="ai-level-row">
            <span class="ai-level-label">约束等级</span>
            <el-button v-for="v in levelOptions" :key="'l'+v" size="small" :type="aiConstraint === v ? 'success' : ''" :plain="aiConstraint !== v" @click="aiConstraint = v">{{ v }}%</el-button>
          </div>
          <div class="ai-level-row">
            <span class="ai-level-label">润色程度</span>
            <el-button v-for="v in levelOptions" :key="'d'+v" size="small" :type="aiDegree === v ? 'success' : ''" :plain="aiDegree !== v" @click="aiDegree = v">{{ v }}%</el-button>
          </div>
          <template v-if="aiPolishResult">
            <el-form-item label="标题"><el-input v-model="aiPolishResult.title" placeholder="AI 优化的标题" /></el-form-item>
            <div class="ai-polish-row">
              <span class="ai-polish-label">内容</span>
              <el-button size="small" type="primary" plain @click="useAiText(true)">使用这个（含标题）</el-button>
            </div>
            <el-input type="textarea" v-model="aiPolishResult.content" :rows="6" placeholder="AI 优化后的内容输出在此" />
            <div class="ai-use-row">
              <el-button size="small" @click="useAiText(false)">使用这个（仅内容，标题用我填的）</el-button>
            </div>
          </template>
          <div v-else class="ai-polish-tip">点「病句排查 + 美化」把标题和内容发给本地 AI 优化，结果输出在下方，可选择是否采用。</div>
        </div>
      </el-form>
      <template #footer>
        <el-button @click="bioVisible = false">取消</el-button>
        <el-button type="primary" :loading="bioSaving" @click="saveBioEntry">保存</el-button>
      </template>
    </el-dialog>

    <!-- 修改历史 / 版本回滚 -->
    <el-dialog v-model="versionsVisible" title="修改历史" width="640px">
      <el-table :data="versions" size="small" max-height="420">
        <el-table-column prop="version_no" label="版本" width="70" />
        <el-table-column prop="note" label="操作" width="90" />
        <el-table-column prop="changed_by_name" label="操作人" width="110">
          <template #default="{ row }">{{ row.changed_by_name || '—' }}</template>
        </el-table-column>
        <el-table-column prop="created_at" label="时间" width="170" />
        <el-table-column label="操作" width="150" align="right">
          <template #default="{ row }">
            <el-button size="small" text type="info" @click="viewVersionChanges(row)">查看修改</el-button>
            <el-button v-if="canRollback()" size="small" text type="primary" @click="rollbackVersion(row)">回滚</el-button>
          </template>
        </el-table-column>
      </el-table>
      <el-empty v-if="!versions.length" description="暂无修改记录" :image-size="40" />
      <template #footer>
        <el-button @click="versionsVisible = false">关闭</el-button>
      </template>
    </el-dialog>

    <!-- 版本修改详情 -->
    <el-dialog v-model="changesVisible" :title="`修改详情 · 版本 ${changesVersionNo}`" width="560px">
      <el-alert v-if="changesDeleted" type="danger" :closable="false" title="该版本操作为删除，记录已被删除" />
      <el-table v-else :data="changes" size="small" max-height="420" empty-text="无字段级差异">
        <el-table-column prop="field" label="字段" width="120" />
        <el-table-column label="原值" min-width="160">
          <template #default="{ row }"><span class="diff-old">{{ row.from }}</span></template>
        </el-table-column>
        <el-table-column label="新值" min-width="160">
          <template #default="{ row }"><span class="diff-new">{{ row.to }}</span></template>
        </el-table-column>
      </el-table>
      <template #footer>
        <el-button @click="changesVisible = false">关闭</el-button>
      </template>
    </el-dialog>

    <!-- 头像裁剪 -->
    <AvatarCropper v-model:visible="cropVisible" :src="cropSrc" @crop="onCropConfirm" />
    <!-- 媒体查看器 -->
    <el-dialog v-model="mediaViewer.show" :title="mediaViewer.title || '查看媒体'" width="800px" destroy-on-close>
      <div style="text-align:center">
        <video v-if="isVideo(mediaViewer)" :src="mediaViewer.path" controls style="max-width:100%;max-height:70vh"></video>
        <img v-else :src="mediaViewer.path" style="max-width:100%;max-height:70vh" />
      </div>
    </el-dialog>
  </div>
</template>

<script setup>
import { ref, reactive, onMounted, computed } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'

// 十二时辰与日期快照（未改过的日期不二次换算）
const HOURS = ['子', '丑', '寅', '卯', '辰', '巳', '午', '未', '申', '酉', '戌', '亥']
import api from '../api'
import { canEdit, canUseAI, canRollback, canViewDNA } from '../utils/auth'
import { formatLifeDates, normalizeDeathFields, isDeathMark , lunarTextToInput } from '../utils/dateFormat'
import { genderText } from '../utils/gender'
import { MARITAL_OPTIONS, spouseStatusLabel, spouseStatusAuto, spouseOrderNo, parseSpouseSortOrder, spouseOrderRange } from '../utils/spouseStatus'
import { isDeceased, isMarkerOnlyDeceased } from '../utils/deceased'
import { SON_IN_LAW_OPTIONS, normalizeSonInLawType, spouseDisplayType, sonInLawDescription } from '../utils/sonInLaw'
import { hasCoord, fmtCoord, burialMapUrl } from '../utils/geo'
import { childAdoptLabel } from '../utils/childAdoptDisplay'
import { createMemberLabeler, memberDisplayName } from '../utils/memberLabel'
import AvatarCropper from '../components/AvatarCropper.vue'
import HanziPicker from '../components/HanziPicker.vue'
import MapPicker from '../components/MapPicker.vue'

const route = useRoute()
const router = useRouter()
const spouseId = parseInt(route.params.id)
const bioCount = ref(0)
function goBiography() {
  router.push({ path: '/culture', query: { tab: 'bios', spouse: String(spouseId), new: bioCount.value ? '0' : '1' } })
}
async function loadBioCount() {
  try {
    const { data } = await api.get('/biographies', { params: { spouse_id: spouseId } })
    bioCount.value = (data || []).length
  } catch (e) { bioCount.value = 0 }
}
const buildId = __BUILD_ID__ || 'dev'
function thumbUrl(path, size = 400) {
  if (!path) return ''
  return `/api/thumbnail?path=${encodeURIComponent(path)}&size=${size}&v=${buildId}`
}
const mediaViewer = reactive({ show: false, type: '', path: '', title: '' })
function openMediaViewer(a) {
  mediaViewer.show = true
  mediaViewer.type = a.category || '照片'
  mediaViewer.path = a.path
  mediaViewer.title = a.description || ''
}
const memberId = ref(0)
const spouse = reactive({})
const children = ref([])
const childrenUnrecorded = ref([])
const ownerLabel = computed(() => (spouse.owner_member && spouse.owner_member.label) || '配偶')
const attachments = ref([])
const uploadHeaders = computed(() => ({ Authorization: 'Bearer ' + (localStorage.getItem('token') || '') }))
const mediaCategory = ref('全部')
const cropVisible = ref(false)
const cropSrc = ref('')
const uploadData = computed(() => ({ member_id: memberId.value, spouse_id: spouseId }))
const filteredAttachments = computed(() => {
  if (mediaCategory.value === '全部') return attachments.value
  return attachments.value.filter(a => {
    let c = (a.category || '照片').replace('配偶', '')
    if (c === '头像') c = '照片'
    return c === mediaCategory.value
  })
})
const isVideo = (a) => a.category === '视频'
const isAudio = (a) => a.category === '音频'
const isPhoto = (a) => !isVideo(a) && !isAudio(a)
const memberName = ref('')
// 所属成员性别（1=男 2=女）：只有女性成员（女儿）的配偶才显示「婚配类型」选项
const ownerGender = ref(0)
const ownerIsFemale = computed(() => Number(ownerGender.value) === 2)
// 配偶显示名分：女儿配偶 → 入赘/招赘/嫖赘/由聘子/女婿（未标=女婿），不显示正配/继配/侧室；儿子配偶 → 原类型
const spouseTypeLabel = computed(() => spouseDisplayType(spouse, ownerGender.value, '配'))
const spouseTypeTone = computed(() => {
  if (ownerIsFemale.value) return ['入赘', '招赘', '嫖赘', '由聘子'].includes(spouseTypeLabel.value) ? 'warning' : 'info'
  return spouse.type === '正配' ? 'danger' : spouse.type === '继配' ? 'warning' : 'info'
})
const memberGender = ref(0)
// 配偶性别：关联成员时用成员记录性别；普通配偶按所属成员性别推断（原模板引用了未定义的 spouseGender，一直显示空白）
const spouseGender = computed(() => {
  if (spouse.gender) return genderText(spouse.gender)
  if (memberGender.value === 1) return '女'
  if (memberGender.value === 2) return '男'
  return '—'
})
const editVisible = ref(false)
const editForm = reactive({})
// 「关联已有成员」：编辑配偶记录时可把它关联到一位本谱成员（不另建成员档案）
const linkMembers = ref([])
const linkLoading = ref(false)
const linkMembersLoaded = ref(false)
const linkMemberId = ref(null)
const editInitLinkId = ref(0)
const memberLabel = computed(() => createMemberLabeler(linkMembers.value))
const linkCandidates = computed(() => linkMembers.value
  .filter(m => Number(m.id) && Number(m.id) !== Number(spouse.member_id))
  .slice()
  .sort((a, b) => (Number(a.generation) || 0) - (Number(b.generation) || 0) || (Number(a.id) || 0) - (Number(b.id) || 0)))
const linkPicked = computed(() => linkMembers.value.find(m => Number(m.id) === Number(linkMemberId.value)) || null)
const linkChanged = computed(() => Number(linkMemberId.value || 0) !== Number(editInitLinkId.value || 0))
async function loadLinkMembers() {
  if (linkLoading.value || linkMembersLoaded.value) return
  linkLoading.value = true
  try {
    const { data } = await api.get('/members')
    linkMembers.value = Array.isArray(data) ? data : []
    linkMembersLoaded.value = true
  } catch (e) { /* 名单加载失败：选择框为空，不影响不改关联的编辑保存 */ } finally {
    linkLoading.value = false
  }
}
function onLinkMemberChange(v) {
  const m = linkMembers.value.find(x => Number(x.id) === Number(v))
  if (!m) return
  // 选了成员：姓/名按成员档案回填（保存时后端也以成员档案为准）
  editForm.surname = m.surname || ''
  editForm.given_name = m.given_name || ''
  ElMessage.success(`已选已有成员：${memberDisplayName(m)}（保存后关联）`)
}
// 详情页 📍：当前配偶自己的坐标才有链接（不回落成员）；编辑弹窗的选点只写 editForm
const spouseMapUrl = computed(() => burialMapUrl(spouse.burial_lng, spouse.burial_lat, spouse.burial_place))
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
// 该成员全部配偶（编辑弹窗里校验婚次：正配区块 / 继配区块 / 侧室区块；后端重排保证 1..N 无重复）
const spouseList = ref([])
// 女儿配偶不显示名分：校验按「全部正配、婚次 1..N」处理
const orderSpouses = computed(() => ownerIsFemale.value
  ? spouseList.value.map(s => ({ ...s, type: '正配' }))
  : spouseList.value)
const spouseOrderMax = computed(() => Math.max(spouseList.value.length, Number(spouse.sort_order) || 0, 1))
const editOrderRange = computed(() => spouseOrderRange(orderSpouses.value, editForm.type, spouseId))
// 除本人外还有正配 → 在「正配」选项上提示（只提示，不改任何已有数据）
const zhengpeiOptionLabel = computed(() => {
  const other = spouseList.value.some(x => x && x.type === '正配' && Number(x.id) !== Number(spouseId))
  return other ? '正配（已有正配，通常应选继配）' : '正配'
})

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
const bioEntries = ref([])
const bioVisible = ref(false)
const bioSaving = ref(false)
const bioForm = reactive({ id: 0, title: '', content: '', sort_order: 0 })
const aiPolishing = ref(false)
const aiGenerating = ref(false)
const aiPolishResult = ref(null)
const aiGenStyle = ref('传记体')
const aiGenLength = ref('中')
const aiHasRun = ref(false)
const levelOptions = [0, 25, 50, 75, 100]
const aiConstraint = ref(50)
const aiDegree = ref(50)

// 修改历史 / 版本回滚
const versionsVisible = ref(false)
const versions = ref([])
const changesVisible = ref(false)
const changes = ref([])
const changesVersionNo = ref(0)
const changesDeleted = ref(false)

async function toggleDeceased() {
  if (isDeceased(spouse)) {
    if (!isMarkerOnlyDeceased(spouse)) { ElMessage.warning('有具体去世日期/标记，不能直接撤销，请在编辑里修改'); return }
    try {
      await ElMessageBox.confirm(`确定撤销「${spouse.name || ''}」的已故标记，恢复在世？`, '撤销已故', { type: 'warning' })
    } catch { return }
    try {
      const { data } = await api.post(`/spouses/${spouseId}/unmark-deceased`)
      ElMessage.success(data.updated ? '已撤销已故，恢复在世' : '未改动')
      load()
    } catch (e) { ElMessage.error('操作失败：' + (e?.response?.data?.error || e.message)) }
    return
  }
  try {
    await ElMessageBox.confirm(`确定把「${spouse.name || ''}」设为已故（卒年不详）？已有具体卒年的不会被覆盖。`, '设为已故', { type: 'warning' })
  } catch { return }
  try {
    const { data } = await api.post(`/spouses/${spouseId}/mark-deceased`)
    ElMessage.success(data.updated ? '已设为已故' : '已是已故，未改动')
    load()
  } catch (e) { ElMessage.error('操作失败：' + (e?.response?.data?.error || e.message)) }
}

async function load() {
  loadBioCount()
  // 本页所有字段只取当前配偶自身（/spouses/:id）；先清空上一实体残留，避免路由复用/二次加载时串数据
  for (const k of Object.keys(spouse)) delete spouse[k]
  try {
    // 尝试新接口，失败则回退到全量列表
    let data = null
    try {
      const resp = await api.get(`/spouses/${spouseId}`)
      data = resp.data
    } catch (e) {
      const resp = await api.get('/spouses')
      data = resp.data.find(x => x.id === spouseId)
    }
    if (!data) return
    Object.assign(spouse, data)
    memberId.value = data.member_id
    // 加载所属成员
    try {
      // 只取「所属成员」的展示用姓名与性别；配偶页的葬地 / 籍贯 / 坐标等一律来自当前配偶自身，
      // 绝不从所属成员字段回落（文档里的「配偶页显示错人墓址」根因）。
      const { data: m } = await api.get(`/members/${data.member_id}`)
      memberName.value = m.name || (m.surname || '') + (m.given_name || '')
      ownerGender.value = Number(m.gender) || 0
      memberGender.value = Number(m.gender) || 0
    } catch (e) { memberName.value = `ID:${data.member_id}` }
    // 加载该成员的全部配偶（编辑婚次时按名分区块校验：正配→继配→侧室）
    try {
      const { data: sps } = await api.get(`/members/${data.member_id}/spouses`)
      spouseList.value = Array.isArray(sps) ? sps : []
    } catch (e) { spouseList.value = [] }
    // 加载子女：后端详情已带 children（含生父/生母指向成员记录的子女），优先用它；
    // 接口没带 children（旧后端/全量列表回退）时才按 mother_spouse_id 过滤所属成员子女
    if (Array.isArray(data.children)) {
      children.value = data.children
      childrenUnrecorded.value = Array.isArray(data.children_mother_unrecorded) ? data.children_mother_unrecorded : []
    } else {
      try {
        const { data: ch } = await api.get(`/members/${data.member_id}/children`)
        children.value = ch.filter(c => c.mother_spouse_id === spouseId)
      } catch (e) { /* ignore */ }
    }
    // 加载附件（新接口）
    try {
      const { data: att } = await api.get(`/spouses/${spouseId}/attachments`)
      attachments.value = att
    } catch (e) { /* ignore */ }
    // 加载生平条目
    try {
      const { data: bd } = await api.get(`/spouses/${spouseId}/bio-entries`)
      bioEntries.value = bd || []
    } catch (e) { /* ignore */ }
  } catch (e) { /* ignore */ }
}

function goMember() { if (memberId.value) router.push(`/member/${memberId.value}`) }
function goLinkedMember() { if (spouse.linked_member_id) router.push(`/member/${spouse.linked_member_id}`) }

// 打开修改历史
async function openVersions() {
  versions.value = []
  try {
    const { data } = await api.get(`/spouses/${spouseId}/versions`)
    versions.value = data || []
  } catch (e) {
    ElMessage.error('加载修改历史失败')
  }
  versionsVisible.value = true
}

// 查看某版本的字段级修改
async function viewVersionChanges(row) {
  changesVersionNo.value = row.version_no
  changes.value = []
  changesDeleted.value = false
  changesVisible.value = true
  try {
    const { data } = await api.get(`/entity-versions/${row.id}/changes`)
    changes.value = data.changes || []
    changesDeleted.value = !!data.deleted
  } catch (e) {
    ElMessage.error('加载修改详情失败')
  }
}

// 回滚到某版本
async function rollbackVersion(row) {
  try {
    await ElMessageBox.confirm(`确定回滚到版本 ${row.version_no}（${row.note}）吗？回滚前当前状态会另存一份，不会丢数据。`, '确认回滚', {
      confirmButtonText: '回滚', cancelButtonText: '取消', type: 'warning'
    })
  } catch (e) { return }
  try {
    await api.post(`/entity-versions/${row.id}/rollback`, { note: `回滚到版本 ${row.version_no}` })
    ElMessage.success('已回滚')
    versionsVisible.value = false
    load()
  } catch (e) {
    const msg = e?.response?.data?.error || e.message || '回滚失败'
    ElMessage.error('回滚失败：' + msg)
  }
}

// 计算年龄（周岁/虚岁），返回显示文本；无出生日期返回空
function calcAges() {
  const b = (spouse.birth_gregorian || '').trim()
  if (!b) return ''
  let by, bm = 1, bd = 1
  const mFull = b.match(/^(\d{4})-(\d{1,2})-(\d{1,2})/)
  const mYear = b.match(/^(\d{4})$/)
  if (mFull) { by = parseInt(mFull[1]); bm = parseInt(mFull[2]); bd = parseInt(mFull[3]) }
  else if (mYear) { by = parseInt(mYear[1]) }
  else return ''
  let cy, cm, cd
  const d = (spouse.death_gregorian || '').trim()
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

const initBirthDate = ref('')
const initDeathDate = ref('')

function openEdit() {
  // 先清空：新字段（字/号/籍贯等）没有值时不会残留上一个配偶的内容
  Object.keys(editForm).forEach(k => delete editForm[k])
  // 「关联已有成员」回显当前关联（不改选就保持）；候选名单懒加载一次
  linkMemberId.value = Number(spouse.linked_member_id) > 0 ? Number(spouse.linked_member_id) : null
  editInitLinkId.value = Number(spouse.linked_member_id) || 0
  loadLinkMembers()
  const copy = JSON.parse(JSON.stringify(spouse))
  // 详情页用成员记录补齐的字段在配偶记录里本是空的：编辑时还原为空，
  // 避免保存时把补齐值写回配偶记录、与成员记录形成双份数据
  ;(copy.filled_fields || [])
    .filter(k => !['surname', 'given_name', 'birth_calendar', 'death_calendar'].includes(k))
    .forEach(k => { copy[k] = '' })
  delete copy.children
  delete copy.children_mother_unrecorded
  delete copy.owner_member
  delete copy.owner_parents
  delete copy.linked_parents
  delete copy.linked_siblings
  delete copy.children_count
  delete copy.linked_member_name
  delete copy.filled_fields
  delete copy.gender
  copy.birth_calendar = copy.birth_calendar || 'solar'
  copy.death_calendar = copy.death_calendar || 'solar'
  copy.birth_hour = copy.birth_hour || ''
  copy.death_hour = copy.death_hour || ''
  copy.marital_status = copy.marital_status || ''
  copy.son_in_law_type = normalizeSonInLawType(copy.son_in_law_type)
  // 女儿配偶：不显示名分、保存时固定为正配（老数据里的继配也归一）
  if (ownerIsFemale.value) copy.type = '正配'
  copy.sort_order = copy.sort_order > 0 ? String(copy.sort_order) : ''
  // 去世标记（已故/失考/不详…）回显到卒年框，保存时再转回 death_era，避免“留空=在世”误判
  if (isDeathMark(copy.death_era) && !copy.death_gregorian) copy.death_gregorian = String(copy.death_era).trim()
  const lunarB = copy.birth_calendar === 'lunar' ? lunarTextToInput(copy.birth_lunar) : ''
  const lunarD = copy.death_calendar === 'lunar' ? lunarTextToInput(copy.death_lunar || copy.death_era) : ''
  copy.birth_date = lunarB || copy.birth_date || copy.birth_gregorian || ''
  copy.death_date = lunarD || copy.death_date || copy.death_gregorian || ''
  // 葬地坐标：只取当前配偶自己的字段；老数据没有时归零（0=未打点）
  copy.burial_place = copy.burial_place || ''
  copy.burial_lng = Number(copy.burial_lng) || 0
  copy.burial_lat = Number(copy.burial_lat) || 0
  Object.assign(editForm, copy)
  initBirthDate.value = editForm.birth_date
  initDeathDate.value = editForm.death_date
  editVisible.value = true
}

async function saveSpouse() {
  // 婚次：正整数 1~N；留空 = 保持原婚次（后端按目标名次重排，冲突时同类其余顺延）；
  // 名分优先：第 1 任只能正配，继配/侧室不能越过正配（要排第一请先把名分改为正配）
  const keepOrder = Number(spouse.sort_order) === Number(editForm.sort_order) && spouse.type === editForm.type
  const order = parseSpouseSortOrder(editForm.sort_order, spouseOrderMax.value, {
    list: orderSpouses.value, type: editForm.type, excludeId: spouseId, keep: keepOrder,
    femaleOwner: ownerIsFemale.value
  })
  if (!order.ok) {
    ElMessage.warning(order.message)
    return
  }
  await spouseConvertDate()        // 出生换算
  await spouseDeathConvertDate()   // 卒年换算
  // 葬地清空/坐标不成对 → 坐标一并归零（保存后接口 burial_lng=burial_lat=0，不留「有坐标无葬地」）
  if (!String(editForm.burial_place || '').trim() || !hasCoord(editForm.burial_lng, editForm.burial_lat)) {
    editForm.burial_lng = 0
    editForm.burial_lat = 0
  }
  const payload = { ...editForm }
  delete payload.children
  delete payload.children_mother_unrecorded
  delete payload.owner_member
  delete payload.owner_parents
  delete payload.linked_parents
  delete payload.linked_siblings
  delete payload.children_count
  delete payload.linked_member_id
  delete payload.linked_member_name
  delete payload.filled_fields
  delete payload.gender
  if (linkChanged.value && linkPicked.value) {
    // 从已有成员选：带 link_member_id（服务端写成 spouses.linked_member_id）；
    // 姓名/姓/名取成员档案（前端也回填，便于核对）
    payload.link_member_id = Number(linkPicked.value.id)
    payload.surname = linkPicked.value.surname || ''
    payload.given_name = linkPicked.value.given_name || ''
    payload.name = memberDisplayName(linkPicked.value)
  } else {
    payload.name = (payload.surname || '') + (payload.given_name || '')
  }
  payload.sort_order = order.value
  // 婚配类型：只有女儿的配偶才有；儿子（男成员）的配偶恒为空（不落库、不显示标签）
  payload.son_in_law_type = ownerIsFemale.value ? normalizeSonInLawType(payload.son_in_law_type) : ''
  // 女儿配偶：名分固定为正配（后端同口径兜底），界面不显示正配/继配/侧室
  payload.type = ownerIsFemale.value ? '正配' : payload.type
  // 卒年规范化：留空=在世；"已逝"等标记转存 death_era
  normalizeDeathFields(payload)
  // 日期由换算函数写入；日历口径入库，决定详情页/行傳显示农历还是公历
  delete payload.birth_date
  delete payload.death_date
  let r
  try {
    r = await api.put(`/spouses/${spouseId}`, payload)
  } catch (e) {
    const msg = e?.response?.data?.error || e.message || '保存失败'
    ElMessage.error('保存失败：' + msg)
    return
  }
  if (r.data && r.data.draft) { editVisible.value = false; ElMessage.success(r.data.message || '已提交审核'); return }
  editVisible.value = false; ElMessage.success('已保存'); load()
}

async function spouseConvertDate() {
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

function onUploadSuccess(resp) { if (resp.id) { ElMessage.success('上传成功'); load() } }
function setAsPortrait(path) {
  cropSrc.value = path
  cropVisible.value = true
}
async function onCropConfirm(blob) {
  const fd = new FormData()
  fd.append('file', blob, 'avatar.png')
  fd.append('member_id', String(memberId.value || 0))
  fd.append('spouse_id', String(spouseId))
  fd.append('category', '配偶头像')
  try {
    await api.post('/upload', fd)
    ElMessage.success('已设为头像')
    cropVisible.value = false
    load()
  } catch (e) {
    const msg = e?.response?.data?.error || e.message || '设置头像失败'
    ElMessage.error('设置头像失败：' + msg)
  }
}

async function deleteAttachment(id) {
  await ElMessageBox.confirm('确定删除该附件？', '确认', { type: 'warning' })
  await api.delete(`/attachments/${id}`)
  ElMessage.success('已删除'); load()
}

// —— 生平条目 ——
function openBioDialog(e = null) {
  aiPolishResult.value = null
  aiHasRun.value = false
  if (e) {
    Object.assign(bioForm, { id: e.id, title: e.title, content: e.content, sort_order: e.sort_order || 0 })
  } else {
    Object.assign(bioForm, { id: 0, title: '', content: '', sort_order: bioEntries.value.length })
  }
  bioVisible.value = true
}

async function aiPolish() {
  if (!bioForm.content || !bioForm.content.trim()) { ElMessage.warning('请先填写内容'); return }
  aiPolishing.value = true
  aiPolishResult.value = null
  try {
    const { data } = await api.post('/ai/polish-bio', {
      title: bioForm.title || '',
      content: bioForm.content.trim(),
      level: aiConstraint.value,
      degree: aiDegree.value
    }, { timeout: 190000 })
    aiPolishResult.value = { title: data.title || bioForm.title || '', content: data.content || bioForm.content }
    aiHasRun.value = true
    if (data.protected) {
      ElMessage.warning('已拦截 AI 对日期/数字的改动，保留原文')
    }
  } catch (e) {
    aiHasRun.value = true
    ElMessage.error(e?.response?.data?.error || 'AI 优化失败，请确认修谱助手已启用并安装模型')
  } finally {
    aiPolishing.value = false
  }
}

// AI 依据配偶档案生成小传草稿（保存仍走原有 bio-entries 审核流程）
async function aiGenerateBio() {
  if (bioForm.content && bioForm.content.trim()) {
    try {
      await ElMessageBox.confirm('将根据该配偶档案生成小传草稿，并覆盖下方「内容」里已写的文字。继续？', '生成小传', { type: 'warning' })
    } catch (e) { return }
  }
  aiGenerating.value = true
  aiPolishResult.value = null
  try {
    const { data } = await api.post('/ai/generate-bio', {
      spouse_id: spouseId,
      style: aiGenStyle.value,
      length: aiGenLength.value,
      level: aiConstraint.value,
      degree: aiDegree.value
    }, { timeout: 190000 })
    aiPolishResult.value = { title: data.title || '生平', content: data.content || '' }
    aiHasRun.value = true
    if (data.protected) ElMessage.warning('AI 对日期/数字的改动已被拦截，保留原文纪年')
    else ElMessage.success('已生成小传草稿，确认后点「使用这个」填入')
  } catch (e) {
    aiHasRun.value = true
    ElMessage.error(e?.response?.data?.error || 'AI 生成失败，请确认修谱助手已启用并配置好模型')
  } finally {
    aiGenerating.value = false
  }
}

function useAiText(withTitle) {
  if (!aiPolishResult.value) return
  if (withTitle && aiPolishResult.value.title) bioForm.title = aiPolishResult.value.title
  bioForm.content = aiPolishResult.value.content || ''
  ElMessage.success(withTitle ? '已采用 AI 标题与内容' : '已采用 AI 内容（标题保留手动填写）')
}

async function saveBioEntry() {
  if (!bioForm.title || !bioForm.title.trim()) { ElMessage.warning('请输入标题'); return }
  if (bioSaving.value) return
  bioSaving.value = true
  try {
    let r
    if (bioForm.id) {
      r = await api.put(`/spouse-bio-entries/${bioForm.id}`, bioForm)
    } else {
      r = await api.post(`/spouses/${spouseId}/bio-entries`, bioForm)
    }
    if (r.data && r.data.draft) { ElMessage.success(r.data.message || '已提交审核'); bioVisible.value = false; return }
    ElMessage.success('已保存')
    bioVisible.value = false
    const { data } = await api.get(`/spouses/${spouseId}/bio-entries`)
    bioEntries.value = data || []
  } catch (e) {
    ElMessage.error(e?.response?.data?.error || '保存失败')
  } finally {
    bioSaving.value = false
  }
}

async function deleteBioEntry(id) {
  try {
    await ElMessageBox.confirm('确定删除该条目？', '确认', { type: 'warning' })
  } catch { return }
  let r
  try {
    r = await api.delete(`/spouse-bio-entries/${id}`)
  } catch (e) {
    const msg = e?.response?.data?.error || e.message || '删除失败'
    ElMessage.error('删除失败：' + msg)
    return
  }
  if (r.data && r.data.draft) { ElMessage.success(r.data.message || '已提交审核'); return }
  ElMessage.success('已删除')
  const { data } = await api.get(`/spouses/${spouseId}/bio-entries`)
  bioEntries.value = data || []
}

onMounted(load)

// 卒年换算：公历/农历、只填年份、留空=在世、「已逝」标记
async function spouseDeathConvertDate() {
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
.section { margin-bottom: 16px; }
.linked-alert { margin-bottom: 16px; }
.card-header { display: flex; align-items: center; justify-content: space-between; }
.header-left { display: flex; align-items: center; gap: 12px; }
.serif { font-size: 20px; font-family: "Songti SC", "SimSun", serif; }
.avatar { border: 2px solid #d9cbb6; }
.info-grid { display: grid; grid-template-columns: 1fr 1fr; gap: 8px; }
@media (max-width: 767px) { .info-grid { grid-template-columns: 1fr; } }
.info-item { display: flex; padding: 4px 0; }
.info-item .label { width: 80px; color: #8c5a3c; flex-shrink: 0; }
.info-item em { color: #8c5a3c; font-style: normal; margin-left: 6px; font-size: 12px; }
.clickable { color: #3a3226; cursor: pointer; text-decoration: underline; text-decoration-style: dotted; }
.clickable:hover { color: #8c5a3c; }
.child-item { padding: 6px 0; border-bottom: 1px solid #f0ebe0; display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
.inlaw { font-size: 12px; color: #8c5a3c; }
.child-link { color: #3a3226; text-decoration: none; font-weight: 500; }
.child-link:hover { color: #8c5a3c; }
.child-sub { font-size: 12px; color: #8c5a3c; }
.rel-item { padding: 6px 0; border-bottom: 1px solid #f0ebe0; display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
.rel-label { width: 56px; color: #8c5a3c; flex-shrink: 0; }
.rel-note { font-size: 12px; color: #909399; line-height: 1.6; margin-top: 8px; }
.unrecorded-head { margin-top: 14px; padding-top: 10px; border-top: 1px dashed #d9cbb6; font-weight: 600; color: #8c5a3c; }
.media-grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(140px, 1fr)); gap: 12px; }
.media-item { border: 1px solid #e0d8c8; border-radius: 8px; overflow: hidden; }
.media-img { width: 100%; height: 140px; }
.media-audio { width: 100%; margin: 8px 0; }
.media-actions { display: flex; justify-content: space-around; padding: 4px; background: #f7f3ec; }
.media-thumb { position: relative; display: inline-block; width: 100%; }
.play-overlay { position: absolute; top: 0; left: 0; right: 0; bottom: 0; background: rgba(0,0,0,0.3); display: flex; align-items: center; justify-content: center; border-radius: 8px; }
.play-icon { color: #fff; font-size: 36px; text-shadow: 0 2px 4px rgba(0,0,0,0.5); }
.media-audio { width: 100%; margin: 8px 0; }
.media-actions { display: flex; justify-content: space-around; padding: 4px; background: #f7f3ec; }
.bio { margin-top: 16px; padding-top: 16px; border-top: 1px solid #d9cbb6; }
.bio-head { display: flex; align-items: center; justify-content: space-between; margin-bottom: 8px; }
.bio-head-actions { display: flex; align-items: center; gap: 8px; }
.bio h4 { margin-bottom: 8px; color: #8c5a3c; }
.bio-entry { padding: 10px 0; border-bottom: 1px solid #f0ebe0; }
.bio-entry-head { display: flex; align-items: center; justify-content: space-between; }
.bio-title { font-weight: bold; font-size: 15px; color: #3a3226; }
.bio-entry-actions { display: inline-flex; gap: 4px; }
.bio-content { margin-top: 4px; line-height: 1.8; white-space: pre-wrap; }
.ai-polish-box {
  margin-top: 8px; padding: 12px;
  border: 1px dashed #e6a23c; border-radius: 8px; background: #fdf6ec;
}
.ai-polish-row { display: flex; align-items: center; justify-content: space-between; gap: 8px; margin-bottom: 8px; }
.ai-polish-label { font-weight: 600; color: #8c5a3c; }
.ai-level-row { display: flex; align-items: center; gap: 6px; margin: 6px 0; flex-wrap: wrap; }
.ai-level-label { font-size: 12px; color: #8c5a3c; font-weight: 500; min-width: 56px; }
.ai-use-row { display: flex; justify-content: flex-end; margin-top: 8px; }
.ai-polish-tip { font-size: 12px; color: #8c5a3c; }
.hz-inline { display: flex; align-items: center; gap: 4px; width: 100%; }
/* 编辑弹窗「关联成员」：从已有成员里选一位建立关联 */
.link-pick { display: flex; flex-direction: column; gap: 4px; width: 100%; }
.link-hint { color: #909399; font-size: 12px; line-height: 1.6; }
</style>