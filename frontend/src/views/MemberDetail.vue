<template>
  <div class="member-detail">
    <el-button @click="$router.back()" style="margin-bottom: 16px">← 返回</el-button>

    <!-- 首次提示（只显示一次）：先辈全部已故按钮在页面最底部右下角 -->
    <el-alert v-if="showAncestorsTip" type="info" show-icon closable class="ancestors-tip" @close="dismissAncestorsTip">
      <template #title>
        「此人先辈全部已故」按钮在页面最底部右下角
        <el-button size="small" text type="primary" @click="locateAncestorsBtn">定位按钮</el-button>
      </template>
    </el-alert>

    <el-row :gutter="16">
      <!-- 左侧主体 -->
      <el-col :xs="24" :md="16">
        <el-card class="section">
          <template #header>
            <div class="card-header">
              <div class="header-left">
                <el-avatar v-if="member.portrait" :src="thumbUrl(member.portrait, 120)" :size="48" shape="square" class="avatar" />
                <span class="serif">{{ member.name || (member.surname || '') + (member.given_name || '') }}</span>
                <el-button v-if="canEdit()" size="small" text type="primary" @click="openRename">改名</el-button>
                <el-tag v-if="isRuzhui(member)" type="warning" effect="dark" size="small" class="ruzhui-tag">{{ ruzhuiKindLabel(member) === '入赘' ? '入赘/赘婿' : ruzhuiKindLabel(member) }}</el-tag>
                <el-tag v-else-if="isChuzhui(member)" type="warning" effect="dark" size="small" class="ruzhui-tag" title="出赘（本姓男子出赘外族）：妻儿子女不再入本姓谱">出赘</el-tag>
                <el-tag v-else-if="ruzhuiSuspectWifeMember" type="warning" effect="plain" size="small" class="ruzhui-tag" title="疑似入赘（赘婿）：无生父、子女母亲为本谱女性，宗法未标「入赘」；点「编辑」可一键标记">疑似入赘</el-tag>
                <span class="tag" v-else-if="member.clan_type !== '本生'">{{ member.clan_type }}</span>
              </div>
              <el-tooltip v-if="canEdit()" placement="top" content="迁居外地失联：不列入「生日/祭日」，世系图按老谱标注「殁葬失考，子嗣失考」">
                <span class="flag-group">
                  <span class="flag-label">迁居外地失联</span>
                  <el-switch class="flag-switch" :model-value="!!member.lost_contact" @change="toggleLostContact" />
                </span>
              </el-tooltip>
              <el-button v-if="canEdit()" type="primary" size="small" @click="openEdit">编辑</el-button>
              <el-button v-if="canEdit()" type="warning" plain size="small" @click="toggleDeceased">{{ isDeceased(member) ? '撤销已故' : '设已故' }}</el-button>
              <el-button size="small" text @click="openVersions">修改历史</el-button>
              <el-button v-if="canViewDNA()" size="small" text type="primary" @click="openDNAMatch">DNA 比对</el-button>
            </div>
          </template>

          <div class="info-grid">
            <!-- 名（页首姓名）→ 字 → 号 → 排行 → 世次/字辈：与谱书行传「名—字—號—行」同一阅读顺序 -->
            <div class="info-item"><span class="label">字</span><span>{{ member.zi || '—' }}</span></div>
            <div class="info-item"><span class="label">号</span><span>{{ member.hao || '—' }}</span></div>
            <div class="info-item"><span class="label">排行</span><span>{{ member.rank || '—' }}</span></div>
            <div class="info-item"><span class="label">世代</span><span>{{ genLabel(member) }}</span></div>
            <div class="info-item"><span class="label">字辈</span><span>{{ member.generation_word || '—' }}</span></div>
            <div class="info-item" v-if="member.former_name"><span class="label">曾用名</span><span class="former-name">{{ member.former_name }}</span></div>
            <div class="info-item"><span class="label">手机</span><span>{{ member.phone || '—' }}</span></div>
            <div class="info-item" v-if="member.dna_haploid"><span class="label">单倍体</span><span>{{ member.dna_haploid }}</span></div>
            <div class="info-item" v-if="member.dna_diploid"><span class="label">二倍体</span><span>{{ member.dna_diploid }}</span></div>
            <div class="info-item" v-if="member.dna_mito"><span class="label">线粒体</span><span>{{ member.dna_mito }}</span></div>
            <div class="info-item"><span class="label">房支</span><span>{{ branchName(member.branch_id) || member.branch || '—' }}</span></div>
            <div class="info-item"><span class="label">性别</span><span>{{ genderText(member.gender) }}</span></div>
            <div class="info-item" v-if="member.zodiac"><span class="label">生肖</span><span>{{ member.zodiac }}</span></div>
            <div class="info-item"><span class="label">宗法类型</span><span>{{ member.clan_type }}</span></div>
            <div class="info-item" v-if="isRuzhui(member)"><span class="label">{{ ruzhuiKindLabel(member) }}</span><span>{{ ruzhuiKindLabel(member) === '入赘' ? '赘婿（改女方姓，谱挂男线）' : (ruzhuKindLabel(member) === '招赘' ? '招赘（不改姓，谱挂女子线）' : '赘婿') }}</span></div>
            <div class="info-item" v-if="isChuzhui(member)"><span class="label">出赘</span><span>本姓男子出赘外族；妻儿子女不再入本姓谱</span></div>
            <div class="info-item" v-for="sp in partnerItems" :key="'partner'+sp.key"><span class="label">{{ spouseCardTitle }}</span><span class="clickable" @click="sp.memberId ? goMember(sp.memberId) : goSpouse(sp.spouseId)">{{ sp.name }}<em v-if="sp.generation" class="derived-tag">第{{ sp.generation }}世</em></span></div>
            <div class="info-item" v-if="!isRuzhui(member) && ruzhuiSuspectWifeMember"><span class="label">疑似入赘</span><span>无生父，子女母亲为「{{ ruzhuiSuspectWifeName }}」（本谱女性）；未标入赘时谱书可能视为该支始祖</span></div>
            <div class="info-item"><span class="label">族谱分类</span><span>{{ member.record_type || '内纪' }}</span></div>
            <div class="info-item" v-for="a in (member.adoptions || [])" :key="'ad'+a.id">
              <span class="label">{{ a.kind }}</span>
              <span v-if="a.father_id" class="clickable" @click="goMember(a.father_id)">{{ a.father_name || getMemberName(a.father_id) }}</span>
              <span v-else>{{ a.father_text || '—' }}</span>
              <template v-if="a.mother_spouse_id || a.mother_id">
                <span class="label" style="margin-left:8px">{{ a.kind === '养父' ? '养母' : (a.kind === '嗣祖' ? '嗣祖母' : '嗣母') }}</span>
                <span v-if="a.mother_id" class="clickable" @click="goMember(a.mother_id)">{{ a.mother_name || getMemberName(a.mother_id) }}</span>
                <span v-else-if="a.mother_spouse_id" class="clickable" @click="goSpouse(a.mother_spouse_id)">{{ a.mother_name || '—' }}</span>
                <span v-else>{{ a.mother_name || '—' }}</span>
              </template>
            </div>
            <!-- 嗣祖：本人是孙辈过继给祖辈承嗣 → 与行传/谱书同口径「出继X为嗣孙」 -->
            <div class="info-item" v-if="zuAdoptText"><span class="label">承嗣</span><span>{{ zuAdoptText }}</span></div>
            <div class="info-item" v-if="member.birth_father_text"><span class="label">生父（谱外）</span><span>{{ member.birth_father_text }}</span></div>
            <div class="info-item"><span class="label">生父</span><span v-if="member.father_id" class="clickable" @click="goMember(member.father_id)">{{ getMemberName(member.father_id) }}</span><span v-else-if="adoptFatherLabel">未记（{{ adoptFatherLabel }}）</span><span v-else>—</span></div>
            <div class="info-item"><span class="label">生母</span><span v-if="member.mother_id || member.mother_spouse_id || fatherSpouses.length === 1" class="clickable" @click="goMother()">{{ getMotherName() }}<em v-if="!member.mother_id && !member.mother_spouse_id" class="derived-tag">唯一配偶推定</em></span><span v-else>—</span></div>
            <div class="info-item"><span class="label">籍贯</span><span>{{ member.native_place || '—' }}</span></div>
            <div class="info-item"><span class="label">现居地</span><span>{{ member.current_place || '—' }}</span></div>
            <div class="info-item"><span class="label">功名/官职</span><span>{{ member.title || '—' }}</span></div>
            <div class="info-item"><span class="label">职业</span><span>{{ member.occupation || '—' }}</span></div>
            <div class="info-item"><span class="label">学历</span><span>{{ member.education || '—' }}</span></div>
            <div class="info-item"><span class="label">生卒</span><span>{{ lifeDatesText }}</span></div>
            <div class="info-item" v-if="member.lifespan"><span class="label">享年</span><span>{{ member.lifespan }} 岁</span></div>
            <div class="info-item" v-if="calcAges()"><span class="label">年龄</span><span>{{ calcAges() }}</span></div>
            <div class="info-item">
              <span class="label">葬地</span>
              <span>{{ member.burial_place || '—' }}
                <a v-if="memberMapUrl" :href="memberMapUrl" target="_blank" rel="noopener" title="在地图上查看葬地" aria-label="在地图上查看葬地" style="margin-left:4px;text-decoration:none">📍</a>
                <span v-else-if="member.burial_place" style="margin-left:6px;font-size:12px;color:#9a8a74">尚未打点</span>
              </span>
            </div>
            <div class="info-item" v-if="member.married_out"><span class="label">出嫁</span><span>{{ member.married_out }}</span></div>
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

          <!-- 资料来源（成员页内区块，可多条、按类型区分）：有来源才整块显示；空时只给可编辑者留一个添加入口。
               权限沿用成员编辑权限（member_edit → 前端 canEdit()，后端同名权限点）。 -->
          <div class="sources" v-if="sources.length">
            <div class="bio-head">
              <h4>资料来源</h4>
              <div class="bio-head-actions" v-if="canEdit()">
                <el-button size="small" type="primary" text @click="openSourceDialog()">+ 添加</el-button>
              </div>
            </div>
            <div class="source-entry" v-for="s in sources" :key="s.id">
              <div class="source-head">
                <el-tag size="small" effect="plain" class="source-kind">{{ s.kind || '其他' }}</el-tag>
                <span v-if="canEdit()" class="bio-entry-actions">
                  <el-button size="small" text type="danger" @click="deleteSource(s.id)">删除</el-button>
                </span>
              </div>
              <p class="source-text">{{ s.text }}</p>
            </div>
          </div>
          <div class="sources-add" v-else-if="canEdit()">
            <el-button size="small" text type="primary" @click="openSourceDialog()">+ 添加资料来源</el-button>
          </div>
        </el-card>

        <!-- 配偶列表 -->
        <el-card class="section">
          <template #header>
            <div class="card-header">
              <span>{{ spouseCardTitle }}（{{ spouses.length }}）</span>
              <el-button v-if="canEdit()" type="primary" size="small" @click="openSpouseDialog()">添加配偶</el-button>
            </div>
          </template>
          <div v-if="spouses.length">
            <div class="spouse-item" v-for="(s, si) in sortedSpouses" :key="s.id">
              <div class="spouse-main">
                <span class="spouse-role">{{ spouseCardTitle }}</span>
                <span class="spouse-name clickable" @click="s.partner_member_id ? goMember(s.partner_member_id) : router.push(`/spouse/${s.id}`)">{{ s.partner_name || s.name || (s.surname || '') + (s.given_name || '') }}</span>
                <el-tag size="small" type="info" effect="plain" class="spouse-order-tag">第{{ spouseOrderNo(s, si) }}任</el-tag>
                <el-tag size="small" class="spouse-type-tag" :type="spouseTypeTone(s)">{{ spouseDisplayType(s, member.gender, '配') }}</el-tag>
                <el-tag v-if="spouseStatusAuto(s)" size="small" type="info" effect="plain">丧偶（自动）</el-tag>
                <el-tag v-else-if="spouseStatusLabel(s) !== '在婚'" size="small" type="warning" effect="plain">{{ spouseStatusLabel(s) }}</el-tag>
                <el-tag v-if="s.type === '继配' && hasOriginalSpouse" size="small" type="danger" effect="plain">原配在前</el-tag>
              </div>
              <div class="spouse-extra" v-if="s.remark">{{ s.remark }}</div>
              <div class="spouse-extra" v-if="s.family">家世：{{ s.family }}</div>
              <div class="spouse-extra" v-if="s.occupation">职业：{{ s.occupation }}</div>
              <div class="spouse-extra" v-if="s.education">学历：{{ s.education }}</div>
              <div class="spouse-extra">生卒：{{ formatLifeDates(s) }}<span v-if="spouseChildCount(s)"> · 子女 {{ spouseChildCount(s) }}</span></div>
              <div class="spouse-actions" v-if="canEdit()">
                <el-tooltip v-if="sortedSpouses.length > 1" :disabled="!spouseMoveTip(s, si, -1)" :content="spouseMoveTip(s, si, -1)" placement="top">
                  <span><el-button size="small" text :disabled="!canMoveSpouse(s, si, -1) || spouseOrderBusy" @click="moveSpouse(s, -1)">↑ 上移</el-button></span>
                </el-tooltip>
                <el-tooltip v-if="sortedSpouses.length > 1" :disabled="!spouseMoveTip(s, si, 1)" :content="spouseMoveTip(s, si, 1)" placement="top">
                  <span><el-button size="small" text :disabled="!canMoveSpouse(s, si, 1) || spouseOrderBusy" @click="moveSpouse(s, 1)">↓ 下移</el-button></span>
                </el-tooltip>
                <el-button size="small" text @click="openSpouseDialog(s)">编辑</el-button>
                <el-button size="small" text type="danger" @click="deleteSpouse(s.id)">删除</el-button>
              </div>
            </div>
          </div>
          <el-empty v-else description="暂无配偶记录" :image-size="40" />
        </el-card>

        <!-- 亲属关系 -->
        <el-card class="section">
          <template #header><span>亲属关系</span></template>
          <div v-if="Object.keys(relations).length">
            <div v-for="group in relationGroups" :key="group" class="relation-group">
              <span class="relation-label">{{ group }}：</span>
              <span v-for="r in relations[group]" :key="r.member_id || ('sp'+r.spouse_id)" class="relation-tag clickable" @click="r.spouse_id ? goSpouse(r.spouse_id) : r.member_id ? goMember(r.member_id) : null">
                {{ r.name }}<small v-if="r.relation !== group">({{ r.relation }})</small><small v-if="group === '子女' && relationBirthText(r)" class="relation-birth">{{ relationBirthText(r) }}</small>
              </span>
            </div>
          </div>
          <el-empty v-else description="暂无亲属关系" :image-size="40" />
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

      <!-- 右侧：子女 -->
      <el-col :xs="24" :md="8">
        <el-card class="section">
          <template #header>
            <div class="card-header">
              <span>子女（{{ children.length }}）</span>
              <el-tooltip v-if="canEdit()" placement="top" content="无嗣：标记后不能再添加子女，世系图标注「无嗣」">
                <span class="flag-group">
                  <span class="flag-label">无嗣</span>
                  <el-switch class="flag-switch" :model-value="!!member.no_heir" @change="toggleNoHeir" />
                </span>
              </el-tooltip>
              <el-button v-if="canEdit()" type="primary" size="small" :disabled="!!member.no_heir" @click="openAddChild">添加子女</el-button>
            </div>
          </template>
          <div class="child-item" v-for="(ch, ci) in children" :key="ch.id"
               :class="{ 'child-dragging': dragChildIdx === ci }"
               @dragover.prevent="onChildDragOver(ci)" @drop.prevent="onChildDrop">
            <span v-if="canEdit() && ch.child_adopt_kind !== '入赘'" class="child-handle" draggable="true"
                  title="拖动调整长幼顺序" @dragstart="onChildDragStart(ci, $event)" @dragend="onChildDragEnd">⠿</span>
            <span v-if="childSeniority(ch)" class="child-rank">{{ childSeniority(ch) }}</span>
            <router-link :to="`/member/${ch.id}`" class="child-link">{{ ch.name || (ch.surname || '') + (ch.given_name || '') }}</router-link>
            <span class="child-sub">{{ ch.generation_word ? `字辈${ch.generation_word}` : '' }} {{ ch.gender === 1 ? '儿子' : ch.gender === 2 ? '女儿' : genderText(ch.gender) }}</span>
            <span class="child-sub" v-if="childMother(ch)">{{ childMother(ch).label }} <span class="clickable" @click="childMother(ch).memberId ? goMember(childMother(ch).memberId) : goSpouse(childMother(ch).spouseId)">{{ childMother(ch).name }}</span></span>
            <!-- 养/义/嗣子女：类型标签之外生父母名字也显示 -->
            <span class="child-sub" v-for="bp in childBirthParentsFor(ch)" :key="bp.label">{{ bp.label }} <span v-if="bp.memberId || bp.spouseId" class="clickable" @click="bp.memberId ? goMember(bp.memberId) : goSpouse(bp.spouseId)">{{ bp.name }}</span><span v-else>{{ bp.name }}</span></span>
            <el-tag v-if="ch.child_adopt_kind" size="small" :type="ch.child_adopt_kind === '出继' ? 'info' : 'warning'" style="margin-left:6px">{{ childAdoptLabel(ch) }}</el-tag>
            <span v-if="canEdit() && ch.child_adopt_kind !== '入赘'" class="child-move">
              <el-button size="small" text :disabled="ci === 0" title="上移" @click="moveChild(ci, -1)">↑</el-button>
              <el-button size="small" text :disabled="ci >= lastMovableChildIdx" title="下移" @click="moveChild(ci, 1)">↓</el-button>
            </span>
            <el-tag v-if="childSideLabel(ch)" size="small" :type="ch.lineage_side === '嗣父' ? 'warning' : 'info'" style="margin-left:6px">{{ childSideLabel(ch) }}</el-tag>
          </div>
          <!-- 承嗣祖辈名下：嗣孙Y（多位用「、」） -->
          <div class="child-item" v-if="adoptedGrandsons.length">
            <span class="child-sub" style="margin-right:6px">嗣孙</span>
            <template v-for="(g, gi) in adoptedGrandsons" :key="'zs' + g.id">
              <span v-if="gi">、</span>
              <router-link :to="`/member/${g.id}`" class="child-link">{{ g.name || (g.surname || '') + (g.given_name || '') }}</router-link>
            </template>
          </div>
          <el-empty v-if="!children.length && !adoptedGrandsons.length" description="暂无子女记录" :image-size="40" />
        </el-card>
      </el-col>
    </el-row>

    <div v-if="canEdit()" ref="ancestorsBtnRef" class="ancestors-deceased" :class="{ 'ancestors-highlight': ancestorsHighlight }">
      <el-button size="small" text type="warning" :loading="ancestorsBusy" @click="markAncestorsDeceased">此人先辈全部已故</el-button>
    </div>

    <!-- 编辑成员弹窗 -->
    <!-- 编辑/新增成员：与成员管理列表共用同一个弹窗组件（MemberEditDialog） -->
    <MemberEditDialog
      v-model="editVisible"
      :member="editingNew ? editForm : member"
      :members="allMembers"
      :branches="branches"
      :family-surname="familySurname"
      :allow-foreign-surname="allowForeignSurname"
      :compound-surnames="compoundSurnames"
      @saved="load" />

    <!-- 生僻字查字面板 -->
    <HanziPicker v-model="hanziVisible" @pick="onHanziPick" />

    <!-- 配偶编辑弹窗（与宝塔式方位快捷添加共用同一个组件） -->
    <SpouseEditDialog ref="spouseDlg" :member-id="memberId" :member-gender="Number(member.gender) || 0" :spouses="spouses" :members="allMembers" @saved="onSpouseSaved" />

    <!-- 改名弹窗 -->
    <el-dialog v-model="renameVisible" title="成员改名" width="480px">
      <el-alert type="warning" :closable="false" show-icon class="rename-alert">
        <template #title>改名后，该成员同名登录账号也会同步改名，请谨慎操作。</template>
      </el-alert>
      <el-form :model="renameForm" label-width="80px" class="rename-form">
        <el-form-item label="姓">
          <el-input v-if="allowForeignSurname" v-model="renameForm.surname" placeholder="可填外姓（留空=沿用原姓）" />
          <el-input v-else :model-value="member.surname || '—'" disabled />
        </el-form-item>
        <el-form-item label="新名">
          <el-input v-model="renameForm.given_name" :placeholder="allowForeignSurname ? '请输入新名' : '请输入新名（姓氏不可改）'" />
        </el-form-item>
      </el-form>
      <div class="rename-tip">{{ allowForeignSurname ? '已开启「外姓入谱」，姓氏可改。' : '姓氏不可修改，仅可修改名字部分。' }}</div>
      <div class="rename-tip">当前姓名：{{ member.name }}<template v-if="member.former_name">（曾用名：{{ member.former_name }}）</template></div>
      <template #footer>
        <el-button @click="renameVisible = false">取消</el-button>
        <el-button type="primary" @click="confirmRename">确认改名</el-button>
      </template>
    </el-dialog>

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
            <span class="form-hint">依据该成员的档案字段（世代/生卒/籍贯/职业/学历/亲属…）生成草稿，日期由后端保护不会改动</span>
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
          <div v-else class="ai-polish-tip">「病句排查 + 美化」把已写好的标题和内容交给 AI 润色；「按档案生成」则依据成员档案从零生成小传草稿。结果都输出在下方，可选择是否采用。</div>
        </div>
      </el-form>
      <template #footer>
        <el-button @click="bioVisible = false">取消</el-button>
        <el-button type="primary" :loading="bioSaving" @click="saveBioEntry">保存</el-button>
      </template>
    </el-dialog>

    <!-- 资料来源弹窗（新增一条：类型下拉 + 多行文本） -->
    <el-dialog v-model="sourceVisible" title="添加资料来源" width="560px">
      <el-form :model="sourceForm" label-width="70px">
        <el-form-item label="类型">
          <el-select v-model="sourceForm.kind" filterable allow-create default-first-option placeholder="选择或输入类型" style="width: 100%">
            <el-option v-for="k in SOURCE_KINDS" :key="k" :label="k" :value="k" />
          </el-select>
        </el-form-item>
        <el-form-item label="内容">
          <el-input type="textarea" v-model="sourceForm.text" :rows="4" maxlength="500" show-word-limit
                    placeholder="如：光緒壬辰劉氏族譜·卷三·第12頁" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="sourceVisible = false">取消</el-button>
        <el-button type="primary" :loading="sourceSaving" @click="saveSource">保存</el-button>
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

    <!-- 新增成员后自动建号：初始密码弹窗 -->
    <AccountPwDialog v-model:visible="acctPw.visible" :name="acctPw.name" :password="acctPw.password" />
    <!-- DNA 比对结果 -->
    <el-dialog v-model="dnaMatchVisible" title="DNA 比对" width="720px">
      <div v-if="dnaMatchLoading" style="text-align:center;padding:24px">比对中…</div>
      <div v-else>
        <div v-if="dnaMatchNote" style="color:#999;margin-bottom:12px">{{ dnaMatchNote }}</div>
        <div v-if="dnaMatchTarget" style="margin-bottom:12px;font-weight:600">
          比对对象：{{ dnaMatchTarget.name }}
          <span v-if="dnaMatchTarget.dna_haploid">｜单倍体 {{ dnaMatchTarget.dna_haploid }}</span>
          <span v-if="dnaMatchTarget.dna_mito">｜线粒体 {{ dnaMatchTarget.dna_mito }}</span>
          <span v-if="dnaMatchTarget.dna_diploid">｜二倍体 {{ dnaMatchTarget.dna_diploid }}</span>
        </div>
        <el-table :data="dnaMatches" v-if="dnaMatches.length" border>
          <el-table-column prop="name" label="成员" min-width="80" />
          <el-table-column prop="relation" label="关系" width="110" />
          <el-table-column prop="match_type" label="匹配方式" width="100">
            <template #default="scope">{{ scope.row.match_type === 'exact' ? '完全一致' : (scope.row.match_type === 'lineage' ? '同支系' : '前缀同支') }}</template>
          </el-table-column>
          <el-table-column prop="code" label="DNA 编码" min-width="130" />
          <el-table-column prop="generation" label="世代" width="70" />
          <el-table-column prop="score" label="评分" width="60" />
          <el-table-column label="亲子比对" width="90" fixed="right">
            <template #default="scope">
              <el-button size="small" text type="primary" @click="dnaMatchToParent(scope.row)">亲子比对</el-button>
            </template>
          </el-table-column>
        </el-table>
        <div v-else style="color:#999;text-align:center;padding:16px">未找到 DNA 匹配的族人</div>
      </div>
    </el-dialog>

    <!-- 亲子比对 -->
    <el-dialog v-model="strCompareVisible" title="亲子比对（STR）" width="720px">
      <div style="margin-bottom:12px">
        <div style="font-weight:600">子 / 待鉴定人：{{ member.name }}</div>
        <div style="margin:12px 0 8px;color:#666">疑似父 / 母：</div>
        <el-select v-model="strCompareParentId" filterable placeholder="选择疑似父/母" style="width:100%">
          <el-option v-for="m in allMembers.filter(x => x.id !== Number(memberId))" :key="m.id" :label="memberLabel(m)" :value="m.id" />
        </el-select>
      </div>
      <div v-if="strCompareLoading" style="text-align:center;padding:16px">比对中…</div>
      <div v-else-if="strCompareResult" style="margin-top:12px">
        <el-alert :type="strCompareResult.conclusion.includes('排除') ? 'error' : (strCompareResult.conclusion.includes('数据不足') ? 'warning' : 'success')" :title="strCompareResult.conclusion" :closable="false" style="margin-bottom:12px" />
        <div style="margin-bottom:8px">比对位点 {{ strCompareResult.loci_compared }} 个：符合 {{ strCompareResult.loci_matched }}，不符 {{ strCompareResult.loci_mismatched }}</div>
        <div v-if="strCompareResult.mismatch_loci.length" style="color:#f56c6c;margin-bottom:8px">不符位点：{{ strCompareResult.mismatch_loci.join('、') }}</div>
        <el-table :data="strCompareResult.detail" border size="small" max-height="300">
          <el-table-column prop="locus" label="位点" width="100" />
          <el-table-column label="疑似父/母" width="110"><template #default="s">{{ s.row.parent.join(' / ') }}</template></el-table-column>
          <el-table-column label="子" width="110"><template #default="s">{{ s.row.child.join(' / ') }}</template></el-table-column>
          <el-table-column label="符合" width="70"><template #default="s">{{ s.row.match ? '✓' : '✗' }}</template></el-table-column>
        </el-table>
      </div>
      <template #footer>
        <el-button @click="strCompareVisible=false">关闭</el-button>
        <el-button type="primary" :disabled="!strCompareParentId" :loading="strCompareLoading" @click="runSTRCompare">开始比对</el-button>
      </template>
    </el-dialog>

  </div>
</template>

<script setup>
import { ref, reactive, onMounted, onBeforeUnmount, computed } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import api from '../api'
import { canEdit, canUseAI, canRollback, canViewDNA } from '../utils/auth'
import { formatLifeDates, normalizeDeathFields, isDeathMark } from '../utils/dateFormat'
import { SOURCE_KINDS } from '../utils/memberSources'
import AvatarCropper from '../components/AvatarCropper.vue'
import HanziPicker from '../components/HanziPicker.vue'
import AccountPwDialog from '../components/AccountPwDialog.vue'
import { genderText } from '../utils/gender'
import MemberEditDialog from '../components/MemberEditDialog.vue'
import SpouseEditDialog from '../components/SpouseEditDialog.vue'
import { isJiantiao, zuNames, childRoomLabel } from '../utils/adoptInfo'
import { isRuzhui, isChuzhui, ruzhuiKindLabel, ruzhuiWife, ruzhuiSuspectWife } from '../utils/ruzhui'
import { normalizeMemberGeneration } from '../utils/memberGeneration'
import { isDeceased, isMarkerOnlyDeceased } from '../utils/deceased'
import { sortSpousesByOrder, spouseStatusLabel, spouseStatusAuto, spouseOrderNo, spouseTypeRank, spouseOrderRange } from '../utils/spouseStatus'
import { spouseDisplayType } from '../utils/sonInLaw'
import { createMemberLabeler } from '../utils/memberLabel'
import { burialMapUrl } from '../utils/geo'
import { childAdoptLabel, childBirthParents, relationBirthParents, childSeniorityMap } from '../utils/childAdoptDisplay'

const buildId = __BUILD_ID__ || 'dev'
const acctPw = ref({ visible: false, name: '', password: '' })
function thumbUrl(path, size = 400) {
  if (!path) return ''
  // 视频暂时返回缩略图URL（后端会按需用ffmpeg生成）
  return `/api/thumbnail?path=${encodeURIComponent(path)}&size=${size}&v=${buildId}`
}

const route = useRoute()
const router = useRouter()
const bioCount = ref(0)
function goBiography() {
  router.push({ path: '/culture', query: { tab: 'bios', member: String(memberId), new: bioCount.value ? '0' : '1' } })
}
async function loadBioCount() {
  try {
    const { data } = await api.get('/biographies', { params: { member_id: memberId } })
    bioCount.value = (data || []).length
  } catch (e) { bioCount.value = 0 }
}
const memberId = route.params.id
const dnaMatchVisible = ref(false)
const dnaMatchLoading = ref(false)
const dnaMatchTarget = ref(null)
const dnaMatches = ref([])
const dnaMatchNote = ref('')

async function openDNAMatch() {
  dnaMatchVisible.value = true
  dnaMatchLoading.value = true
  dnaMatchTarget.value = null
  dnaMatches.value = []
  dnaMatchNote.value = ''
  try {
    const { data } = await api.get(`/members/${memberId}/dna-match`)
    dnaMatchTarget.value = data.target
    dnaMatches.value = data.matches || []
    dnaMatchNote.value = data.note || ''
  } catch (e) {
    ElMessage.error(e.response?.data?.error || 'DNA 比对失败')
  } finally {
    dnaMatchLoading.value = false
  }
}



// 亲子比对（STR，从「二倍体」字段解析）
const strCompareVisible = ref(false)
const strCompareParentId = ref(null)
const strCompareLoading = ref(false)
const strCompareResult = ref(null)

async function runSTRCompare() {
  strCompareLoading.value = true
  strCompareResult.value = null
  try {
    const { data } = await api.post('/members/dna-str-compare', {
      child_id: Number(memberId),
      parent_id: strCompareParentId.value,
    })
    strCompareResult.value = data
  } catch (e) {
    ElMessage.error(e.response?.data?.error || '比对失败')
  } finally {
    strCompareLoading.value = false
  }
}

// 从 DNA 比对结果点「亲子比对」：当前成员为子，匹配成员为疑似父/母
function dnaMatchToParent(row) {
  strCompareParentId.value = row.member_id
  strCompareVisible.value = true
  runSTRCompare()
}

const member = reactive({})
// 详情页 📍：只有成员自己有坐标才出链接（图标简洁，不堆坐标/地名描述）
const memberMapUrl = computed(() => burialMapUrl(member.burial_lng, member.burial_lat, member.burial_place))
const spouses = ref([])
const children = ref([])
// 子女长幼：同性别内按当前列表顺序计数（入赘女婿不计长幼、排最后），
// 拖动后标签即时重算。顺序后端已排（手动优先、自动长幼），此处只标称谓。
const childSeniorityById = computed(() => childSeniorityMap(children.value))
function childSeniority(ch) { return childSeniorityById.value[ch.id] || '' }
const lastMovableChildIdx = computed(() => {
  let last = -1
  children.value.forEach((ch, i) => { if (ch.child_adopt_kind !== '入赘') last = i })
  return last
})
// 拖动/上下移调整长幼：乐观更新，保存失败回滚
const dragChildIdx = ref(-1)
let dragSnapshot = null
function onChildDragStart(ci, ev) {
  dragChildIdx.value = ci
  dragSnapshot = children.value.slice()
  if (ev && ev.dataTransfer) ev.dataTransfer.effectAllowed = 'move'
}
function onChildDragOver(ci) {
  const from = dragChildIdx.value
  if (from < 0 || from === ci || ci > lastMovableChildIdx.value) return
  const list = children.value.slice()
  const [moved] = list.splice(from, 1)
  list.splice(ci, 0, moved)
  children.value = list
  dragChildIdx.value = ci
}
function onChildDragEnd() {
  if (dragChildIdx.value < 0) return
  dragChildIdx.value = -1
  const snap = dragSnapshot
  dragSnapshot = null
  if (snap && snap.map(c => c.id).join() !== children.value.map(c => c.id).join()) saveChildrenOrder(snap)
}
function onChildDrop() { /* 顺序已在 dragover 实时调整，dragend 统一保存 */ }
function moveChild(ci, dir) {
  const to = ci + dir
  if (to < 0 || to > lastMovableChildIdx.value) return
  const snap = children.value.slice()
  const list = children.value.slice()
  const [moved] = list.splice(ci, 1)
  list.splice(to, 0, moved)
  children.value = list
  saveChildrenOrder(snap)
}
async function saveChildrenOrder(snapshot) {
  const ids = children.value.filter(c => c.child_adopt_kind !== '入赘').map(c => c.id)
  try {
    await api.put(`/members/${memberId}/children/order`, { child_ids: ids })
    ElMessage.success('长幼顺序已保存')
  } catch (e) {
    children.value = snapshot
    ElMessage.error('顺序保存失败，已恢复：' + (e?.response?.data?.error || e.message))
  }
}
const allMembers = ref([])
const memberLabel = computed(() => createMemberLabeler(allMembers.value))
const branches = ref([])
// 配偶栏双向拉取：后端 spouses 已含双向记录并去重（partner_* 为对方）；
// 无配偶记录时入赘者按子女之母推断妻子，名字与链接照常显示，不空着。
const partnerItems = computed(() => {
  const items = (spouses.value || []).map(sp => ({
    key: sp.id,
    name: sp.partner_name || sp.name || ((sp.surname || '') + (sp.given_name || '')),
    memberId: sp.partner_member_id || 0,
    spouseId: sp.id,
    generation: sp.partner_generation || 0
  })).filter(x => x.name)
  if (!items.length && isRuzhui(member)) {
    const w = ruzhuiWife(member, allMembers.value)
    if (w) items.push({ key: 'inferred', name: w.name || ((w.surname || '') + (w.given_name || '')), memberId: w.id, spouseId: 0, generation: w.generation || 0 })
  }
  return items
})
// 疑似入赘（赘婿）未标入赘：男 + 无生父 + 子女母亲为本谱女性 + clan_type 未标入赘
const ruzhuiSuspectWifeMember = computed(() => ruzhuiSuspectWife(member, allMembers.value))
const ruzhuiSuspectWifeName = computed(() => {
  const w = ruzhuiSuspectWifeMember.value
  if (!w) return ''
  return w.name || ((w.surname || '') + (w.given_name || '')) || '（无姓名）'
})
const relations = ref({})
const RELATION_GROUP_ORDER = ['父母', '祖父母', '外祖父母', '曾祖父母', '外曾祖父母', '高祖父', '妻子', '丈夫', '配偶', '岳父母', '公婆', '妻族', '子女', '儿媳女婿', '孙子女', '外孙子女', '曾孙', '外曾孙', '曾外孙', '玄孙', '外玄孙', '玄外孙', '兄弟', '姐妹', '叔伯', '姑姑', '舅舅', '姨', '伯母婶婶', '姑父', '舅母', '姨父', '嫂子弟媳', '姐夫妹夫', '堂伯叔', '堂姑', '表伯叔', '表姑', '堂兄弟姐妹', '姑表兄弟姐妹', '舅表兄弟姐妹', '姨表兄弟姐妹', '侄子', '侄女', '外甥', '外甥女', '堂侄', '表侄', '侄孙']
const relationGroups = computed(() =>
  Object.keys(relations.value).sort((a, b) => {
    const ia = RELATION_GROUP_ORDER.indexOf(a), ib = RELATION_GROUP_ORDER.indexOf(b)
    return (ia < 0 ? 999 : ia) - (ib < 0 ? 999 : ib) || a.localeCompare(b, 'zh')
  }))
// 配偶称呼按本人性别：男成员的配偶称妻子，女成员的配偶称丈夫（入赘口径随妻）
const spouseCardTitle = computed(() => member.gender === 1 ? '妻子' : member.gender === 2 ? '丈夫' : '配偶')
// 生父未记时，父亲栏明确标嗣父/养父（如「养父：某甲」），不空着
const adoptFatherLabel = computed(() => {
  const a = (member.adoptions || []).find(x => x.kind === '嗣父' || x.kind === '养父')
  if (!a) return ''
  const name = a.father_name || (a.father_id ? getMemberName(a.father_id) : a.father_text)
  return name ? `${a.kind}：${name}` : ''
})
// 嗣祖：本人「出继X为嗣孙」的详情文案（与后端 adoptionText 同口径）
const zuAdoptText = computed(() => {
  const names = zuNames(member)
  if (!names.length) return ''
  const who = names.join('、')
  const bio = String(member.birth_father_text || '').trim()
  if ((Number(member.father_id) || 0) > 0) return '出继' + who + '为嗣孙'
  if (bio) return '自' + bio + '收养，为' + who + '嗣孙'
  return '出继' + who + '为嗣孙'
})
// 承嗣祖辈名下：谁过继给我当嗣孙（adoptions.kind=嗣祖 && father_id=本人）
const adoptedGrandsons = computed(() => {
  const id = Number(member.id) || 0
  if (!id) return []
  return (allMembers.value || []).filter(m => (m.adoptions || []).some(a => String(a.kind || '').trim() === '嗣祖' && Number(a.father_id) === id))
})
const attachments = ref([])
const uploadHeaders = computed(() => ({ Authorization: 'Bearer ' + (localStorage.getItem('token') || '') }))
const mediaViewer = reactive({ show: false, type: '', path: '', title: '' })
function openMediaViewer(a) {
  mediaViewer.show = true
  mediaViewer.type = a.category || '照片'
  mediaViewer.path = a.path
  mediaViewer.title = a.description || ''
}
const mediaCategory = ref('全部')
const cropVisible = ref(false)
const cropSrc = ref('')
const uploadData = computed(() => ({ member_id: memberId }))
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
const familySurname = ref('')
// 外姓入谱开关（默认关）：开=成员姓氏可自由填写/修改（含「改名」弹窗里改姓）
const allowForeignSurname = ref(false)
// 复姓表（后端下发，供新增/编辑弹窗本地检测）
const compoundSurnames = ref([])
// 资料页生卒一行：已故但无具体卒年时，明确写「已故（卒年未詳）」，
// 不能只显示「卒年未詳」——列表里写着「已故」，这里却看不出来，属主会以为没生效。
const lifeDatesText = computed(() => {
  const m = member || {}
  const txt = formatLifeDates(m)
  if (isDeathMark(m.death_era) && !String(m.death_gregorian || '').trim()) {
    return txt.replace('卒年未詳', `${String(m.death_era).trim()}（卒年未詳）`)
  }
  return txt
})

const editVisible = ref(false)
const editingNew = ref(false)   // true=新增/添加子女，弹窗用 editForm；false=编辑当前成员
const editForm = reactive({})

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
const renameVisible = ref(false)
const renameForm = reactive({ surname: '', given_name: '' })
const bioEntries = ref([])
const bioVisible = ref(false)
const bioSaving = ref(false)
const bioForm = reactive({ id: 0, title: '', content: '', sort_order: 0 })
// 资料来源（成员页区块：可多条、按类型区分；权限沿用 member_edit）
const sources = ref([])
const sourceVisible = ref(false)
const sourceSaving = ref(false)
const sourceForm = reactive({ kind: '族谱旧谱', text: '' })
const aiPolishing = ref(false)
const aiGenerating = ref(false)
const aiPolishResult = ref(null)
const aiHasRun = ref(false)
const aiGenStyle = ref('传记体')  // 生成小传的文体
const aiGenLength = ref('中')     // 生成小传的篇幅
const levelOptions = [0, 25, 50, 75, 100]
const aiConstraint = ref(50) // 约束等级（越低越严）
const aiDegree = ref(50) // 润色程度（越高改动越大）
const clanTypes = ['本生', '嗣子', '兼祧', '入赘', '招赘', '出赘', '养子', '出继外姓']

// 修改历史 / 版本回滚
const versionsVisible = ref(false)
const versions = ref([])
const changesVisible = ref(false)
const changes = ref([])
const changesVersionNo = ref(0)
const changesDeleted = ref(false)

const fatherCandidates = computed(() => {
  if (editForm.record_type === '外纪') {
    return allMembers.value.filter(m => m.gender === 1)
  }
  return allMembers.value.filter(m => m.gender === 1 && m.generation === editForm.generation - 1)
})

const motherCandidates = computed(() => {
  if (editForm.record_type === '外纪') return allMembers.value.filter(m => m.gender === 2)
  return allMembers.value.filter(m => m.gender === 2 && m.generation === editForm.generation - 1)
})

function genLabel(m) {
  if (m.record_type === '外纪') {
    const waiji = allMembers.value.filter(x => x.record_type === '外纪')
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
  const waiji = allMembers.value.filter(x => x.record_type === '外纪')
  if (waiji.length === 0) return `外纪${editForm.generation + 1}世`
  const base = Math.min(...waiji.map(x => x.generation))
  return `外纪${editForm.generation - base + 1}世`
})

const sonCandidates = computed(() => {
  return allMembers.value.filter(m => m.id !== editForm.id)
})

const sonPositionText = computed(() => {
  if (!editForm.son_id) return ''
  const son = allMembers.value.find(m => m.id === editForm.son_id)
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
  const father = allMembers.value.find(m => m.id === fid)
  // 选了生父：拉他的配偶作为生母候选，并默认选正配
  loadEditMotherCandidates().then(() => {
    if (!editForm.mother_spouse_id) {
      const main = editMotherCandidates.value.find(x => x.type === '正配') || editMotherCandidates.value[0]
      if (main) editForm.mother_spouse_id = main.id
    }
  })
  if (father) {
    // 世代防御：父世代缺失/NaN 时绝不产出 NaN（NaN→JSON null→后端 0，会把成员写成 0 世）
    const fg = Number(father.generation)
    if (Number.isFinite(fg) && (editForm.record_type === '外纪' || fg > 0)) {
      editForm.generation = Math.max(editForm.record_type === '外纪' ? 0 : 1, Math.trunc(fg) + 1)
    }
    // 自动继承父亲的房支：未手动选择房支时，跟随父亲
    if ((!editForm.branch_id || editForm.branch_id === 0) && father.branch_id) {
      editForm.branch_id = father.branch_id
    }
  }
  loadEditMotherCandidates()
}

function onSonChange(sid) {
  if (!sid) {
    if (editForm.record_type === '外纪') {
      editForm.generation = 0
    }
    return
  }
  const son = allMembers.value.find(m => m.id === sid)
  if (son) {
    const sg = Number(son.generation)
    if (Number.isFinite(sg)) {
      editForm.generation = editForm.record_type === '外纪'
        ? Math.max(0, Math.trunc(sg) - 1)
        : Math.max(1, Math.trunc(sg) - 1)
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
const motherSpouseCandidates = ref([]) // 当前成员的配偶（生母候选人）
const fatherSpouses = ref([])           // 父亲的配偶（用于显示生母名称）
const editMotherCandidates = ref([])    // 编辑时生母下拉选项

const isFemaleMember = computed(() => Number(member.gender) === 2)
// 类型标签配色：女儿配偶 → 入赘/招赘/嫖赘/由聘子（warning）/ 普通出嫁（info）；男性配偶 → 正配/继配/侧室
function spouseTypeTone(s) {
  if (isFemaleMember.value) return ['入赘', '招赘', '嫖赘', '由聘子'].includes(spouseDisplayType(s, 2)) ? 'warning' : 'info'
  return s.type === '正配' ? 'danger' : s.type === '继配' ? 'warning' : 'info'
}
// 继配排序：继配在原配之后
const hasOriginalSpouse = computed(() => spouses.value.some(s => s.type === '正配'))
// 女儿（女性成员）的配偶不显示名分：排序/移动按「全部正配、婚次 1..N」处理
const orderSpouses = computed(() => isFemaleMember.value
  ? spouses.value.map(s => ({ ...s, type: '正配' }))
  : spouses.value)
const sortedSpouses = computed(() => sortSpousesByOrder(orderSpouses.value))
// 婚次（可编辑入口）：上/下移调用现有 PUT /spouses/:id（带 sort_order），后端按名次重排
const spouseOrderBusy = ref(false)

// 上/下移是否允许：除首尾外，还要守住名分区块（正配永远在继配/侧室之前）
function canMoveSpouse(s, si, dir) {
  const list = sortedSpouses.value
  const target = si + dir
  if (target < 0 || target >= list.length) return false
  const range = spouseOrderRange(list, s.type, s.id)
  const targetPos = target + 1
  return targetPos >= range.min && targetPos <= range.max
}

// 按钮被名分规则挡住时的提示（禁用按钮上也用 tooltip 说明原因）
function spouseMoveTip(s, si, dir) {
  if (canMoveSpouse(s, si, dir)) return ''
  const list = sortedSpouses.value
  if (si < 0 || si >= list.length) return ''
  if (dir < 0 && si === 0) return ''
  if (dir > 0 && si === list.length - 1) return ''
  if (dir < 0 && si === 1 && spouseTypeRank(s.type) !== 1) return '要排到第一，请把名分改为正配'
  return '名分顺序固定（正配→继配→侧室），只能在同一名分类别内调整婚次；要越过名分请先修改「类型」'
}

async function moveSpouse(s, dir) {
  if (spouseOrderBusy.value) return
  const list = sortedSpouses.value
  const idx = list.findIndex(x => x.id === s.id)
  if (idx < 0) return
  if (!canMoveSpouse(s, idx, dir)) {
    const tip = spouseMoveTip(s, idx, dir)
    if (tip) ElMessage.warning(tip)
    return
  }
  const target = idx + dir
  spouseOrderBusy.value = true
  try {
    const r = await api.put(`/spouses/${s.id}`, { ...s, sort_order: target + 1 })
    if (r.data && r.data.draft) {
      ElMessage.success(r.data.message || '已提交审核')
    } else {
      ElMessage.success('婚次已调整')
    }
    await load()
  } catch (e) {
    ElMessage.error('调整婚次失败：' + (e?.response?.data?.error || e.message || '未知错误'))
  } finally {
    spouseOrderBusy.value = false
  }
}

// 无嗣：标记后禁用「添加子女」，世系图标注「无嗣」
async function toggleNoHeir(val) {
  const v = val ? 1 : 0
  try {
    await api.put(`/members/${memberId}/flags`, { no_heir: v })
    member.no_heir = v
    ElMessage.success(v ? '已标记为无嗣' : '已取消无嗣标记')
  } catch (e) {
    ElMessage.error('操作失败')
  }
}

// 迁居外地失联：不进生日/祭日，世系图标注「存殁未详，子女未详」
async function toggleLostContact(val) {
  const v = val ? 1 : 0
  try {
    await api.put(`/members/${memberId}/flags`, { lost_contact: v })
    member.lost_contact = v
    ElMessage.success(v ? '已标记为迁居外地失联' : '已取消失联标记')
  } catch (e) {
    ElMessage.error('操作失败')
  }
}

// 设已故 / 撤销已故（点错恢复在世）：只撤销标记型，有具体去世日期的去编辑里改
async function toggleDeceased() {
  if (isDeceased(member)) {
    if (!isMarkerOnlyDeceased(member)) { ElMessage.warning('有具体去世日期/标记，不能直接撤销，请在编辑里修改'); return }
    try {
      await ElMessageBox.confirm(`确定撤销「${member.name || ''}」的已故标记，恢复在世？`, '撤销已故', { type: 'warning' })
    } catch { return }
    try {
      const { data } = await api.post(`/members/${memberId}/unmark-deceased`)
      ElMessage.success(data.updated ? '已撤销已故，恢复在世' : '未改动')
      load()
    } catch (e) { ElMessage.error('操作失败：' + (e?.response?.data?.error || e.message)) }
    return
  }
  try {
    await ElMessageBox.confirm(`确定把「${member.name || ''}」设为已故（卒年不详）？已有具体卒年的不会被覆盖。`, '设为已故', { type: 'warning' })
  } catch { return }
  try {
    const { data } = await api.post(`/members/${memberId}/mark-deceased`)
    ElMessage.success(data.updated ? '已设为已故' : '已是已故，未改动')
    load()
  } catch (e) { ElMessage.error('操作失败：' + (e?.response?.data?.error || e.message)) }
}
// 此人先辈全部已故：先 dry-run 计数确认
const ancestorsBusy = ref(false)
// 首次打开详情页提示按钮位置，只显示一次（localStorage 标记；关闭或定位后写入）
const ANCESTORS_TIP_KEY = 'ancestorsDeceasedTipShown'
const showAncestorsTip = ref(canEdit() && !localStorage.getItem(ANCESTORS_TIP_KEY))
const ancestorsBtnRef = ref(null)
const ancestorsHighlight = ref(false)
function dismissAncestorsTip() {
  localStorage.setItem(ANCESTORS_TIP_KEY, '1')
  showAncestorsTip.value = false
}
function locateAncestorsBtn() {
  dismissAncestorsTip()
  ancestorsBtnRef.value?.scrollIntoView({ behavior: 'smooth', block: 'center' })
  ancestorsHighlight.value = true
  setTimeout(() => { ancestorsHighlight.value = false }, 2000)
}
async function markAncestorsDeceased() {
  ancestorsBusy.value = true
  try {
    const { data: dry } = await api.post(`/members/${memberId}/mark-ancestors-deceased`, { dry_run: true })
    await ElMessageBox.confirm(
      `将把「${member.name || ''}」的全部先辈（生父母、嗣/养父母，含配偶记录母亲，递归向上）设为已故（卒年不详）：成员 ${dry.members_updated} 人、配偶 ${dry.spouses_updated} 人将被设置；已故跳过 ${dry.skipped} 人（已有卒年不覆盖）${dry.excluded ? `；其他房支先辈 ${dry.excluded} 人无权处理、不会设置` : ''}。确定执行？`,
      '先辈全部已故', { type: 'warning', confirmButtonText: '确定执行' })
    const { data } = await api.post(`/members/${memberId}/mark-ancestors-deceased`, { dry_run: false })
    ElMessage.success(`已设置先辈：成员 ${data.members_updated} 人、配偶 ${data.spouses_updated} 人；跳过 ${data.skipped} 人${data.excluded ? `；其他房支未处理 ${data.excluded} 人` : ''}`)
    load()
  } catch (e) {
    if (e !== 'cancel' && e !== 'close') ElMessage.error('操作失败：' + (e?.response?.data?.error || e.message))
  } finally { ancestorsBusy.value = false }
}

async function load() {  try {
    const { data: fsData } = await api.get('/settings/family-surname')
    familySurname.value = fsData.family_surname || ''
    allowForeignSurname.value = !!fsData.allow_foreign_surname
    compoundSurnames.value = fsData.compound_surnames || []
  } catch (e) { /* ignore */ }
  loadBioCount()
  const { data } = await api.get(`/members/${memberId}/detail`)
  Object.assign(member, data)
  spouses.value = data.spouses || []
  const ch = await api.get(`/members/${memberId}/children`)
  children.value = ch.data
  const all = await api.get('/members')
  allMembers.value = all.data
  try {
    const { data: bData } = await api.get('/branches')
    branches.value = bData || []
  } catch (e) { /* ignore */ }
  const rel = await api.get(`/members/${memberId}/relations`)
  relations.value = rel.data
  const att = await api.get(`/members/${memberId}/attachments`)
  attachments.value = att.data
  // 加载生平条目
  try {
    const { data: bioData } = await api.get(`/members/${memberId}/bio-entries`)
    bioEntries.value = bioData || []
  } catch (e) { /* ignore */ }
  // 加载资料来源（成员页区块）
  loadSources()
  // 加载当前成员的配偶作生母候选人（用于编辑成员和添加子女时选择）
  try {
    const { data: spData } = await api.get(`/members/${memberId}/spouses-for-mother`)
    motherSpouseCandidates.value = spData
  } catch (e) { /* ignore */ }
  // 加载父亲的配偶（用于显示生母名称）
  try {
    if (member.father_id) {
      const { data: fsData } = await api.get(`/members/${member.father_id}/spouses`)
      fatherSpouses.value = fsData || []
    } else {
      fatherSpouses.value = []
    }
  } catch (e) { /* ignore */ }
}

function getMemberName(id) {
  if (!id) return '—'
  const p = allMembers.value.find(m => m.id === id)
  return p ? (p.name || (p.surname || '') + (p.given_name || '')) : `ID:${id}`
}

function branchName(id) {
  const b = branches.value.find(x => x.id === id)
  return b ? b.name : ''
}

// 生母查询时推导（不写库）：未记生母且生父只有一位配偶 → 该配偶即生母
function derivedMotherSpouse() {
  if (member.mother_id || member.mother_spouse_id) return null
  return fatherSpouses.value.length === 1 ? fatherSpouses.value[0] : null
}
function getMotherName() {
  const sid = member.mother_spouse_id || (derivedMotherSpouse() || {}).id
  if (sid) {
    const s = fatherSpouses.value.find(m => m.id === sid)
    if (s) return s.name || (s.surname || '') + (s.given_name || '')
  }
  return getMemberName(member.mother_id)
}
// 子女母亲互链：母亲为配偶记录跳配偶页、为成员跳成员页；本人即母亲时不重复显示
function childMother(ch) {
  // 后端查询时推导：称呼分清生母/嗣母/养母，母亲为成员直达成员页
  if (ch.child_mother_name) {
    if (ch.child_mother_member_id && ch.child_mother_member_id === Number(memberId)) return null
    return { label: ch.child_mother_label || '生母', memberId: ch.child_mother_member_id || 0, spouseId: ch.child_mother_spouse_id || 0, name: ch.child_mother_name }
  }
  if (ch.mother_spouse_id) {
    const sp = spouses.value.find(x => x.id === ch.mother_spouse_id)
    return { label: '生母', spouseId: ch.mother_spouse_id, name: sp ? (sp.partner_name || sp.name || (sp.surname || '') + (sp.given_name || '')) : '生母' }
  }
  if (ch.mother_id && ch.mother_id !== Number(memberId)) {
    return { label: '生母', memberId: ch.mother_id, name: getMemberName(ch.mother_id) }
  }
  return null
}
// 养/义/嗣子女补显示生父母名字（与类型标签一并；本人/已显示母亲不重复）
function childBirthParentsFor(ch) {
  return childBirthParents(ch, {
    selfId: Number(memberId),
    selfName: member.name || ((member.surname || '') + (member.given_name || '')),
    nameOf: (id) => {
      const p = (allMembers.value || []).find(m => Number(m.id) === Number(id))
      return p ? (p.name || ((p.surname || '') + (p.given_name || ''))) : ''
    },
    shownMother: childMother(ch)
  })
}
// 亲属「子女」模块：养/义/嗣子女条目后带生父母名字
function relationBirthText(r) {
  return relationBirthParents(r, Number(memberId)).map(x => `${x.label}${x.name}`).join('·')
}
// 该配偶子女数（查询时推导）：生母指向本配偶，或唯一配偶时未记生母的子女
function spouseChildCount(sp) {
  return children.value.filter(ch =>
    ch.mother_spouse_id === sp.id ||
    (sp.partner_member_id && ch.mother_id === sp.partner_member_id) ||
    (sp.partner_member_id && ch.child_mother_member_id === sp.partner_member_id) ||
    (!ch.mother_id && !ch.mother_spouse_id && member.gender === 1 && spouses.value.length === 1)).length
}
function goMember(id) { if (id) router.push(`/member/${id}`) }
function goSpouse(id) { if (id) router.push(`/spouse/${id}`) }
function goMother() {
  const sid = member.mother_spouse_id || (derivedMotherSpouse() || {}).id
  if (sid) {
    router.push(`/spouse/${sid}`)
  } else if (member.mother_id) {
    router.push(`/member/${member.mother_id}`)
  }
}

// 打开修改历史
async function openVersions() {
  versions.value = []
  try {
    const { data } = await api.get(`/members/${memberId}/versions`)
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
  const b = (member.birth_gregorian || '').trim()
  if (!b) return ''
  let by, bm = 1, bd = 1
  const mFull = b.match(/^(\d{4})-(\d{1,2})-(\d{1,2})/)
  const mYear = b.match(/^(\d{4})$/)
  if (mFull) { by = parseInt(mFull[1]); bm = parseInt(mFull[2]); bd = parseInt(mFull[3]) }
  else if (mYear) { by = parseInt(mYear[1]) }
  else return ''
  // 基准日期：已故用逝世日期，在世用今天
  let cy, cm, cd
  const d = (member.death_gregorian || '').trim()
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
  // 周岁：完整年数，未过生日减 1
  let zhousui = cy - by
  if (cm < bm || (cm === bm && cd < bd)) zhousui--
  // 虚岁：出生即 1 岁，每过一个春节（公历 1 月 1 日近似）加 1 岁
  const xusui = cy - by + 1
  if (zhousui < 0) return ''
  return `周岁 ${zhousui} · 虚岁 ${xusui}`
}


// 过继/收养：加一行；选了本谱成员就清掉谱外文本

// 选父后拉他的配偶，作为「母」下拉的候选（并默认选正配）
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
async function onAdoptFatherChange(a) {
  a.mother_id = null; a.mother_spouse_id = null
  const list = await loadFatherSpouses(a.father_id)
  const main = list.find(x => x.type === '正配') || list[0]
  if (main) a.mother_spouse_id = main.id
  syncClanTypeByAdoption()
}


// 嗣父/养父选了人 → 宗法自动跟着变：嗣父 ≥2 条＝兼祧；＝1 条＝嗣子；有养父＝养子
function syncClanTypeByAdoption() {
  const rows = editForm.adoptions || []
  const fosterCount = rows.filter(a => a.kind === '嗣父' && (a.father_id || String(a.father_text || '').trim())).length
  const hasRaise = rows.some(a => a.kind === '养父' && (a.father_id || String(a.father_text || '').trim()))
  if (fosterCount >= 2) editForm.clan_type = '兼祧'
  else if (fosterCount === 1) editForm.clan_type = '嗣子'
  else if (hasRaise) editForm.clan_type = '养子'
  // 行删光了：如果当前宗法是自动设上去的，回退成「本生」
  else if (['嗣子', '养子', '兼祧'].includes(editForm.clan_type)) editForm.clan_type = '本生'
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
const adoptTipHtml = '<div>每行是「父母」一对：<b>生父/生母</b>、<b>嗣父/嗣母</b>、<b>养父/养母</b>。父与母都从本族成员里选。</div><div style="margin-top:6px"><b>外族人是生父</b>：生父不在本谱时，把姓名填在生父框右边的输入框里。</div><div style="margin-top:6px">兼祧＝加多条「嗣父」；生父在本谱＝出继（生父侧）/ 入继（嗣父侧）；生父在谱外＝收养。</div><div style="margin-top:6px;color:#999">点问号打开；再点问号或点页面其它地方关闭。</div>'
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
  // 编辑「当前成员」：弹窗用 member 对象
  editingNew.value = false
  editVisible.value = true
}

async function loadEditMotherCandidates() {
  if (!editForm.father_id) { editMotherCandidates.value = []; return }
  try {
    const { data } = await api.get(`/members/${editForm.father_id}/spouses`)
    editMotherCandidates.value = data || []
  } catch (e) { editMotherCandidates.value = [] }
}

// 统计某成员的后代数量（沿 father_id 遍历）
function countDescendants(memberId) {
  let count = 0
  const queue = [memberId]
  const visited = new Set()
  while (queue.length) {
    const pid = queue.shift()
    for (const m of allMembers.value) {
      if (m.father_id === pid && !visited.has(m.id)) {
        visited.add(m.id)
        count++
        queue.push(m.id)
      }
    }
  }
  return count
}

async function saveMember() {
  await convertDate()  // 确保转换已执行
  const payload = { ...editForm }
  // biography 是展示用的条目聚合文本；members.biography 原值在 biography_raw，编辑时原样回写
  if (Object.prototype.hasOwnProperty.call(editForm, 'biography_raw')) payload.biography = editForm.biography_raw || ''
  delete payload.biography_raw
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
  // 世代防御（提交前）：内纪必须 ≥1 的整数；NaN/''/0 → 编辑保留原值 / 新增拦住并提示
  const genCheck = normalizeMemberGeneration(payload, { old: (allMembers.value || []).find(x => Number(x.id) === Number(editForm.id)) || null })
  if (genCheck.blocked) { ElMessage.warning(genCheck.message); return }
  if (genCheck.message) ElMessage.warning(genCheck.message)
  // birth_gregorian 已由 convertDate 设置，不再从 birth_date 覆盖
  delete payload.birth_date
  delete payload.birth_calendar
  // 编辑已有成员且房支变更：若有后代，确认是否一起归入新分支
  if (editForm.id && (payload.branch_id || 0) !== (originalBranchId.value || 0)) {
    const desc = countDescendants(editForm.id)
    if (desc > 0) {
      const bname = branches.value.find(b => b.id === payload.branch_id)?.name || '未分房'
      try {
        await ElMessageBox.confirm(
          `该成员有 ${desc} 个后代，将一起归入「${bname}」，是否继续？`,
          '房支变更',
          { type: 'warning', confirmButtonText: '继续', cancelButtonText: '取消' }
        )
      } catch { return }
    }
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

// 兼祧父亲的子女：显示归生父线 / 嗣父线（老数据空 = 不显示）
function childSideLabel(ch) {
  if (!isJiantiao(member)) return ''
  const label = childRoomLabel(member, ch, id => (allMembers.value || []).find(m => Number(m.id) === Number(id)))
  if (label) return label
  const v = String((ch && ch.lineage_side) || '')
  if (v === '生父') return '生父线'
  if (v === '嗣父') return '嗣父线'
  return ''
}

// 女成员的女婿在成员表里能按姓名找到（男成员）时，用它作子女的生父；
// 找不到（只是 spouse 记录）则 father_id=0 + birth_father_text=女婿姓名（现有字段，不新增列）。
function findHusbandMember(spouse) {
  if (!spouse) return null
  const name = String(spouse.name || ((spouse.surname || '') + (spouse.given_name || '')) || '').trim()
  if (!name) return null
  const myGen = Number(member.generation) || 0
  const list = (allMembers.value || []).filter(m =>
    Number(m.id) !== Number(memberId) &&
    Number(m.id) !== Number(member.father_id || 0) && // 不把父亲误当女婿
    Number(m.gender) === 1 &&
    String(m.name || ((m.surname || '') + (m.given_name || '')) || '').trim() === name
  )
  if (!list.length) return null
  // 同名时：优先带「入赘」标记 → 世代相同/相邻 → id 小者
  const score = (m) => {
    const g = Number(m.generation) || 0
    const genScore = (myGen > 0 && g === myGen) ? 0 : (myGen > 0 && Math.abs(g - myGen) === 1 ? 1 : 2)
    return (isRuzhui(m) ? 0 : 10) + genScore
  }
  return [...list].sort((a, b) => score(a) - score(b) || Number(a.id) - Number(b.id))[0]
}

function openAddChild() {
  editingNew.value = true
  // 使用与编辑/新增成员相同的弹窗
  const spouseList = (motherSpouseCandidates.value && motherSpouseCandidates.value.length)
    ? motherSpouseCandidates.value
    : (spouses.value || [])
  const autoSpouseId = motherSpouseCandidates.value.length > 0 ? motherSpouseCandidates.value[0].id : 0
  const isFemale = Number(member.gender) === 2
  const femaleNoSpouse = isFemale && spouseList.length === 0
  // 父母口径（2026-12-25 改）：
  //   · 男成员：生父=本人，生母=本人的第一任配偶（mother_spouse_id，旧口径不变）。
  //   · 女成员无配偶：生母=本人（旧口径不变）。
  //   · 女成员有配偶（原先把「女儿」写进 father_id + 女婿的配偶行写进 mother_spouse_id，语义反了）：
  //       生母 = 女儿本人（mother_id）；
  //       生父 = 女婿若在成员表（男成员，姓名匹配）→ father_id=女婿；
  //              若只是 spouse 记录 → father_id=0，birth_father_text=女婿姓名（与「生父（谱外）」同字段）。
  let childFatherId = null
  let childMotherId = null
  let childMotherSpouseId = null
  let childBirthFatherText = ''
  let husbandMember = null
  if (isFemale) {
    childMotherId = parseInt(memberId)
    if (!femaleNoSpouse) {
      const husband = spouseList.find(s => s && s.type === '正配') || spouseList[0]
      husbandMember = findHusbandMember(husband)
      if (husbandMember) {
        childFatherId = husbandMember.id
      } else if (husband) {
        childBirthFatherText = String(husband.name || ((husband.surname || '') + (husband.given_name || '')) || '').trim()
      }
    }
  } else {
    childFatherId = parseInt(memberId)
    childMotherSpouseId = autoSpouseId || null
  }
  const baseGen = Math.max(
    Number.isFinite(Number(member.generation)) ? Math.trunc(Number(member.generation)) : 0,
    husbandMember && Number.isFinite(Number(husbandMember.generation)) ? Math.trunc(Number(husbandMember.generation)) : 0
  )
  Object.assign(editForm, {
    id: 0,
    // 开关开时子女默认随父亲的姓（外姓父亲的孩子别一律填本族姓，会拼成「李陈某某」）；
    // 关时仍是本族姓（改前行为，不放松）
    surname: (allowForeignSurname.value ? (member.surname || familySurname.value) : familySurname.value),
    given_name: '',
    gender: 1,
    rank: '',
    birth_calendar: 'solar',
    birth_date: '',
    birth_gregorian: '',
    birth_lunar: '',
    birth_father_text: childBirthFatherText,
    adoptions: [],
    birth_ganzhi: '',
    birth_era: '',
    death_gregorian: '',
    father_id: childFatherId,
    mother_id: childMotherId,
    mother_spouse_id: childMotherSpouseId,
    adoptions: [],
    foster_father_id: 0,
    // 世代防御：member.generation 缺失/NaN 时按 1 兜底（NaN→JSON null→后端 0）；
    // 女婿在成员表时按「女儿 / 女婿世代较大者 + 1」，避免选中生父后立刻世代冲突顺移
    generation: Math.max(1, baseGen + 1),
    generation_word: '',
    clan_type: '本生',
    lineage_side: '',
    lineage_adoption_id: null,
    record_type: '内纪',
    branch_id: member.branch_id || 0,
    branch: member.branch || '',
    native_place: '',
    current_place: '',
    phone: '',
    occupation: '',
    education: '',
    title: '',
    married_out: '',
    burial_place: '',
    zi: '',
    hao: '',
    dna_haploid: '',
    dna_diploid: '',
    dna_mito: '',
    son_id: 0,
  })
  originalBranchId.value = 0
  editVisible.value = true
  loadEditMotherCandidates()
}

const spouseDlg = ref(null)
// 配偶弹窗统一在 SpouseEditDialog（成员资料页/宝塔式快捷添加共用同一套字段与婚次规则）
function openSpouseDialog(s = null) { spouseDlg.value?.open(s) }
function onSpouseSaved() { load() }

async function deleteSpouse(id) {
  await ElMessageBox.confirm('确定删除该配偶记录？', '确认', { type: 'warning' })
  let r
  try {
    r = await api.delete(`/spouses/${id}`)
  } catch (e) {
    const msg = e?.response?.data?.error || e.message || '删除失败'
    ElMessage.error('删除失败：' + msg)
    return
  }
  if (r.data && r.data.draft) { ElMessage.success(r.data.message || '已提交审核'); return }
  ElMessage.success('已删除'); load()
}

function openRename() {
  renameForm.surname = member.surname || familySurname.value || ''
  renameForm.given_name = member.given_name || ''
  renameVisible.value = true
}

async function confirmRename() {
  const given = (renameForm.given_name || '').trim()
  if (!given) { ElMessage.warning('名不能为空'); return }
  // 姓氏：开关开时用填的（留空 = 沿用原姓）；关时沿用原姓（后端也会忽略改姓）
  const surname = (allowForeignSurname.value ? (renameForm.surname || '').trim() : '') || member.surname || familySurname.value || ''
  const newName = surname + given
  try {
    await ElMessageBox.confirm(
      `确认将「${member.name}」改名为「${newName}」？\n同名登录账号将一并改名，旧名会记入曾用名。`,
      '改名确认',
      { type: 'warning', confirmButtonText: '确认改名', cancelButtonText: '取消' }
    )
  } catch (e) {
    return // 用户取消
  }
  let data
  try {
    const res = await api.put(`/members/${memberId}/rename`, { surname, given_name: given })
    data = res.data
  } catch (e) {
    const msg = e?.response?.data?.error || e.message || '改名失败'
    ElMessage.error('改名失败：' + msg)
    return
  }
  renameVisible.value = false
  if (data && data.draft) { ElMessage.success(data.message || '已提交审核'); return }
  if (data.user_renamed) {
    ElMessage.success('改名成功，同名账号已同步更新')
  } else {
    ElMessage.success('改名成功')
  }
  load()
}

async function onUploadSuccess(resp) { if (resp.id) { ElMessage.success('上传成功'); load() } }
function setAsPortrait(path) {
  cropSrc.value = path
  cropVisible.value = true
}
async function onCropConfirm(blob) {
  const fd = new FormData()
  fd.append('file', blob, 'avatar.png')
  fd.append('member_id', String(memberId))
  fd.append('category', '头像')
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
async function deleteAttachment(id) { await ElMessageBox.confirm('确定删除该附件？', '确认', { type: 'warning' }); await api.delete(`/attachments/${id}`); ElMessage.success('已删除'); load() }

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

// AI 优化：把标题+内容发本地模型，排查病句并美化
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
      ElMessage.warning('已拦截 AI 对日期/数字的改动，保留原文（小模型纪年换算不可靠，已自动保护）')
    }
  } catch (e) {
    aiHasRun.value = true
    ElMessage.error(e?.response?.data?.error || 'AI 优化失败，请确认修谱助手已启用并安装模型')
  } finally {
    aiPolishing.value = false
  }
}

// AI 生成小传：把成员档案（结构化字段）交给后端拼提示词生成草稿；结果只填进表单，保存仍走原有审核流程
async function aiGenerateBio() {
  if (bioForm.content && bioForm.content.trim()) {
    try {
      await ElMessageBox.confirm('将根据该成员档案生成小传草稿，并覆盖下方「内容」里已写的文字（可手动修改，或用历史版本恢复）。继续？', '生成小传', { type: 'warning' })
    } catch (e) { return }
  }
  aiGenerating.value = true
  aiPolishResult.value = null
  try {
    const { data } = await api.post('/ai/generate-bio', {
      member_id: Number(memberId),
      style: aiGenStyle.value,
      length: aiGenLength.value,
      level: aiConstraint.value,
      degree: aiDegree.value
    }, { timeout: 190000 })
    aiPolishResult.value = { title: data.title || '生平', content: data.content || '' }
    aiHasRun.value = true
    if (data.protected) {
      ElMessage.warning('AI 对日期/数字的改动已被拦截，保留原文纪年')
    } else {
      ElMessage.success('已生成小传草稿，确认后点「使用这个」填入')
    }
  } catch (e) {
    aiHasRun.value = true
    ElMessage.error(e?.response?.data?.error || 'AI 生成失败，请确认修谱助手已启用并配置好模型')
  } finally {
    aiGenerating.value = false
  }
}

// 采用 AI 结果：withTitle=true 时连标题一起采用；false 时只采用内容，标题保留用户手填的
function useAiText(withTitle) {
  if (!aiPolishResult.value) return
  if (withTitle) {
    if (aiPolishResult.value.title) bioForm.title = aiPolishResult.value.title
  }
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
      r = await api.put(`/bio-entries/${bioForm.id}`, bioForm)
    } else {
      r = await api.post(`/members/${memberId}/bio-entries`, bioForm)
    }
    if (r.data && r.data.draft) { ElMessage.success(r.data.message || '已提交审核'); bioVisible.value = false; return }
    ElMessage.success('已保存')
    bioVisible.value = false
    // 重新加载条目
    const { data } = await api.get(`/members/${memberId}/bio-entries`)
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
    r = await api.delete(`/bio-entries/${id}`)
  } catch (e) {
    const msg = e?.response?.data?.error || e.message || '删除失败'
    ElMessage.error('删除失败：' + msg)
    return
  }
  if (r.data && r.data.draft) { ElMessage.success(r.data.message || '已提交审核'); return }
  ElMessage.success('已删除')
  const { data } = await api.get(`/members/${memberId}/bio-entries`)
  bioEntries.value = data || []
}

// —— 资料来源（成员页区块）——
async function loadSources() {
  try {
    const { data } = await api.get(`/members/${memberId}/sources`)
    sources.value = Array.isArray(data) ? data : []
  } catch (e) {
    sources.value = []
  }
}
function openSourceDialog() {
  sourceForm.kind = '族谱旧谱'
  sourceForm.text = ''
  sourceVisible.value = true
}
async function saveSource() {
  const text = (sourceForm.text || '').trim()
  if (!text) { ElMessage.warning('请填写来源内容'); return }
  if (sourceSaving.value) return
  sourceSaving.value = true
  try {
    await api.post(`/members/${memberId}/sources`, { text, kind: (sourceForm.kind || '').trim() || '其他' })
    sourceVisible.value = false
    ElMessage.success('已添加')
    await loadSources()
  } catch (e) {
    ElMessage.error('添加失败：' + (e?.response?.data?.error || e.message || e))
  } finally {
    sourceSaving.value = false
  }
}
async function deleteSource(id) {
  try {
    await ElMessageBox.confirm('确定删除该条资料来源？', '确认', { type: 'warning' })
  } catch { return }
  try {
    await api.delete(`/sources/${id}`)
    ElMessage.success('已删除')
    await loadSources()
  } catch (e) {
    ElMessage.error('删除失败：' + (e?.response?.data?.error || e.message || e))
  }
}

onMounted(async () => {
  await load()
  // 从成员管理点「编辑」跳过来：直接把编辑弹窗打开（sessionStorage 传意图，路由守卫吃不掉）
  let want = ''
  try { want = sessionStorage.getItem('zupu_open_edit') || '' } catch (e) { /* ignore */ }
  if (want && String(memberId) === want) {
    try { sessionStorage.removeItem('zupu_open_edit') } catch (e) { /* ignore */ }
    openEdit()
  }
})
</script>

<style scoped>
.section { margin-bottom: 16px; }
.card-header { display: flex; align-items: center; justify-content: space-between; flex-wrap: wrap; gap: 8px; }
@media (max-width: 767px) {
  .card-header { flex-wrap: wrap; gap: 6px 8px; }
  .header-left { flex-wrap: wrap; gap: 8px; }
  .card-header .serif { font-size: 18px; white-space: nowrap; }   /* 名字不竖排 */
  .flag-label { font-size: 12px; }
}
.header-left { display: flex; align-items: center; gap: 12px; }
.card-header .serif { font-size: 20px; font-family: "Songti SC", "SimSun", serif; }
.flag-group { display: inline-flex; align-items: center; gap: 6px; margin-right: 8px; cursor: default; }
.flag-label { font-size: 13px; color: #8c5a3c; white-space: nowrap; }
.tag { background: #e6a23c; color: #fff; padding: 2px 8px; border-radius: 4px; font-size: 12px; }
.avatar { border: 2px solid #d9cbb6; }
.info-grid { display: grid; grid-template-columns: 1fr 1fr; gap: 8px; }
@media (max-width: 767px) { .info-grid { grid-template-columns: 1fr; } }
.info-item { display: flex; padding: 4px 0; }
.info-item .label { width: 80px; color: #8c5a3c; flex-shrink: 0; }
.info-item em { color: #8c5a3c; font-style: normal; margin-left: 6px; font-size: 12px; }
.clickable { color: #3a3226; cursor: pointer; text-decoration: underline; text-decoration-style: dotted; }
.clickable:hover { color: #8c5a3c; }
.bio { margin-top: 16px; padding-top: 16px; border-top: 1px solid #d9cbb6; }
.bio-head { display: flex; align-items: center; justify-content: space-between; margin-bottom: 8px; }
.bio-head-actions { display: flex; align-items: center; gap: 8px; }
.bio h4 { margin-bottom: 8px; color: #8c5a3c; }
.bio-entry { padding: 10px 0; border-bottom: 1px solid #f0ebe0; }
.bio-entry-head { display: flex; align-items: center; justify-content: space-between; }
.bio-title { font-weight: bold; font-size: 15px; color: #3a3226; }
.bio-entry-actions { display: inline-flex; gap: 4px; }
.bio-content { margin-top: 4px; line-height: 1.8; white-space: pre-wrap; }
/* 资料来源（成员页区块）：与「生平」同款分隔线；列表只在有来源时显示 */
.sources { margin-top: 16px; padding-top: 16px; border-top: 1px solid #d9cbb6; }
.sources h4 { margin-bottom: 8px; color: #8c5a3c; }
.sources-add { margin-top: 12px; }
.source-entry { padding: 8px 0; border-bottom: 1px solid #f0ebe0; }
.source-head { display: flex; align-items: center; justify-content: space-between; }
.source-kind { flex-shrink: 0; }
.source-text { margin-top: 4px; line-height: 1.8; white-space: pre-wrap; color: #3a3226; }
.ai-polish-box {
  margin-top: 8px;
  padding: 12px;
  border: 1px dashed #e6a23c;
  border-radius: 8px;
  background: #fdf6ec;
}
.ai-polish-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  margin-bottom: 8px;
}
.ai-polish-label { font-weight: 600; color: #8c5a3c; }
.ai-level-row { display: flex; align-items: center; gap: 6px; margin: 6px 0; flex-wrap: wrap; }
.ai-level-label { font-size: 12px; color: #8c5a3c; font-weight: 500; min-width: 56px; }
.ai-use-row { display: flex; justify-content: flex-end; margin-top: 8px; }
.ai-polish-tip { font-size: 12px; color: #8c5a3c; }
.relation-group { padding: 6px 0; border-bottom: 1px solid #f0ebe0; display: flex; align-items: center; flex-wrap: wrap; gap: 6px; }
.relation-label { color: #8c5a3c; font-weight: 500; white-space: nowrap; }
.relation-tag { background: #f7f0e8; padding: 2px 10px; border-radius: 12px; font-size: 13px; cursor: pointer; display: inline-flex; align-items: center; gap: 4px; }
.relation-tag small { color: #8c5a3c; font-size: 11px; }
.relation-tag small.relation-birth { margin-left: 2px; }
.relation-tag:hover { background: #e8d5b8; }
.media-grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(140px, 1fr)); gap: 12px; }
.media-item { border: 1px solid var(--border); border-radius: 8px; overflow: hidden; }
.media-img { width: 100%; height: 140px; }
.media-audio { width: 100%; margin: 8px 0; }
.media-actions { display: flex; justify-content: space-around; padding: 4px; background: #f7f3ec; }
.media-thumb { position: relative; display: inline-block; width: 100%; }
.play-overlay { position: absolute; top: 0; left: 0; right: 0; bottom: 0; background: rgba(0,0,0,0.3); display: flex; align-items: center; justify-content: center; border-radius: 8px; }
.play-icon { color: #fff; font-size: 36px; text-shadow: 0 2px 4px rgba(0,0,0,0.5); }
.spouse-item { padding: 10px 0; border-bottom: 1px solid #f0ebe0; }
.spouse-main { display: flex; align-items: center; gap: 8px; }
.spouse-name { font-weight: bold; font-size: 15px; }
.spouse-role { color: #8c5a3c; flex-shrink: 0; }
.derived-tag { color: #909399; font-style: normal; font-size: 12px; margin-left: 6px; }
.spouse-extra { font-size: 12px; color: #8c5a3c; margin-top: 4px; }
.spouse-actions { margin-top: 4px; text-align: right; }
.child-item { padding: 6px 0; border-bottom: 1px solid #f0ebe0; display: flex; align-items: center; gap: 6px; flex-wrap: wrap; }
.child-item.child-dragging { opacity: .55; background: #faf3e6; }
.child-handle { cursor: grab; color: #b8a888; user-select: none; padding: 0 2px; }
.child-handle:active { cursor: grabbing; }
.child-rank { color: #8c5a3c; font-size: 12px; border: 1px solid #e3d5bd; border-radius: 4px; padding: 0 4px; white-space: nowrap; }
.child-move { margin-left: auto; white-space: nowrap; }
.child-move .el-button { padding: 2px 4px; }
.child-link { color: #3a3226; text-decoration: none; font-weight: 500; }
.child-link:hover { color: #8c5a3c; }
.child-sub { font-size: 12px; color: #8c5a3c; }
.former-name { color: #8c5a3c; }
.rename-alert { margin-bottom: 14px; }
.rename-form { margin-top: 6px; }
.rename-tip { color: #8c5a3c; font-size: 13px; margin-top: 4px; }
.diff-old { color: #c45656; }
.diff-new { color: #67c23a; }
.hz-inline { display: flex; align-items: center; gap: 4px; width: 100%; }
.ancestors-deceased { text-align: right; margin-top: 4px; padding: 4px 8px; border-radius: 6px; transition: background .3s, box-shadow .3s; }
.ancestors-tip { margin-bottom: 16px; }
.ancestors-highlight { background: #fdf6ec; box-shadow: 0 0 0 2px #e6a23c; }
</style>

<style scoped>
.adopt-label { display: inline-flex; align-items: center; gap: 4px; }
.adopt-q {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 18px;
  height: 18px;
  border-radius: 50%;
  border: 1px solid #c3bba9;
  color: #8a7f6d;
  font-size: 12px;
  line-height: 1;
  cursor: pointer;
  user-select: none;
}
.adopt-q:hover { background: #f0ebe0; color: #6b6152; }
</style>
