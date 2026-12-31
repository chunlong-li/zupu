<template>
  <div class="settings-page">
    <el-card class="section">
      <template #header><span>家族信息</span></template>
      <el-form label-width="100px" class="settings-form">
        <el-form-item label="家族姓氏">
          <el-input v-model="form.surname" placeholder="例如：李" @input="onSurnameChange" />
        </el-form-item>
        <el-form-item label="家族名称">
          <el-input v-model="form.family_name" placeholder="自动生成" />
        </el-form-item>
        <el-form-item label="外姓入谱">
          <el-switch v-model="form.allow_foreign_surname" active-text="允許外姓入譜（外姓同宗）" />
          <span class="form-hint">
            默认关。关：成员姓氏固定为本族姓（新成员不填姓自动填本族姓，姓氏栏不可改）。
            开：成员可用非本族姓氏，新增/编辑/改名都能改姓；新建时不填姓仍自动填本族姓。
            切换回关不会改动已有外姓成员的数据。
          </span>
        </el-form-item>
        <el-form-item label="方位快捷添加">
          <el-switch v-model="form.tree_quick_add" />
          <span class="form-hint">
            默认关。开：宝塔式世系图（/tree）点选人物后四周出现「上·父亲 / 左·兄妹 / 右·配偶 / 下·儿子·女儿」快捷入口，
            保存后自动重算世代并按需顺移、刷新当前图；再次点击头像或「查看资料」仍打开原资料卡。
            关：点击人物仍直接打开资料卡（与改前完全一致）。本开关不影响其它世系图，也不改任何已有成员数据。
          </span>
        </el-form-item>
        <el-form-item label="初始密码">
          <div class="initpw-box">
            <el-switch v-model="form.use_fixed_initial_password" active-text="使用固定初始密码（关 = 随机 / 姓名派生）" />
            <template v-if="form.use_fixed_initial_password">
              <div class="initpw-row">
                <el-input
                  v-model="form.fixed_initial_password"
                  type="password"
                  show-password
                  autocomplete="new-password"
                  maxlength="72"
                  style="width: 260px"
                  :placeholder="form.fixed_initial_password_set ? '留空 = 沿用已设置的固定密码' : '固定初始密码，至少 6 位'"
                />
                <el-button v-if="form.fixed_initial_password_set" size="small" text type="danger" @click="clearFixedPassword">清除已存固定密码</el-button>
              </div>
              <span class="form-hint">
                {{ form.fixed_initial_password_set ? '已设置过固定密码（不回显，安全优先）；要改就直接输新的，至少 6 位。' : '还没有设置固定密码：保存前必须填一个至少 6 位的密码。' }}
              </span>
            </template>
            <span class="form-hint">
              默认关。开：新建用户、成员首次登录自动建号、重置密码、命令行 --add-admin / --reset-admin-password
              的初始密码都用这个固定值；关：保持原行为（自动建号按姓名派生 12 位数字，重置类场合随机 12 位）。
              无论哪种，首次登录仍强制修改密码。
            </span>
          </div>
        </el-form-item>
        <el-form-item label="堂口">
          <el-input v-model="form.tanghao" placeholder="如：陇西堂（选填）" clearable />
          <span class="form-hint">宗族堂号/堂口，可不填；祠堂牌匾中间优先显示堂号，未填则显示姓氏</span>
        </el-form-item>
        <el-form-item label="牌匾样式">
          <el-select v-model="form.totem_style" style="width: 200px">
            <el-option label="木质金匾" value="wood" />
            <el-option label="红底金字" value="red" />
            <el-option label="蓝底金字" value="blue" />
            <el-option label="石刻灰底" value="stone" />
          </el-select>
          <span class="form-hint">祠堂图腾牌匾的底色样式</span>
        </el-form-item>
        <el-form-item label="图腾字号">
          <el-slider v-model="form.totem_font_size" :min="80" :max="300" :step="10" show-input style="width: 320px" />
          <span class="form-hint">祠堂牌匾居中大字（姓氏/堂号）的字号，默认 200</span>
        </el-form-item>
        <el-form-item label="图腾底图">
          <el-upload :show-file-list="false" :before-upload="beforeTotemUpload" accept="image/*">
            <el-button size="small">上传底图</el-button>
          </el-upload>
          <img v-if="form.totem_image" :src="form.totem_image" class="totem-preview" />
          <el-button v-if="form.totem_image" size="small" text type="danger" @click="form.totem_image = ''">清除</el-button>
          <span class="form-hint">作为牌匾底纹（文字叠加其上），透明底 PNG 最佳</span>
        </el-form-item>
        <el-form-item label="郡望">
          <el-input v-model="form.junwang" placeholder="如：陇西郡（选填）" clearable />
        </el-form-item>
        <el-form-item label="衍派">
          <el-input v-model="form.branch_designation" placeholder="如：陇西衍派（选填，闽台常用）" clearable />
          <span class="form-hint">闽台地区常见宗族标识，灯号/衍派，如"陇西衍派"，可不填</span>
        </el-form-item>
        <el-form-item label="祖籍">
          <el-input v-model="form.zuji" placeholder="如：陇西成纪（选填）" clearable />
        </el-form-item>
        <el-form-item label="修次">
          <el-select v-model="form.xiuci" style="width: 140px" filterable allow-create default-first-option>
            <el-option v-for="o in XIUCI_OPTS" :key="o" :label="o" :value="o" />
          </el-select>
          <span class="form-hint">封面「歲次…X」与牌记版次都用它（可直接输入自定义，如「創修」）；默认「重修」</span>
        </el-form-item>
        <el-form-item label="题名含修次">
          <el-switch v-model="form.title_with_xiuci" />
          <span class="form-hint">开启后谱名如「李氏創修族譜」（默认关，避免改变现有外观）</span>
        </el-form-item>
        <el-form-item label="牒记式姐妹">
          <el-switch v-model="form.dieji_show_sisters" />
          <span class="form-hint">竖排牒记式中，本支（内纪）人物条目是否列出同父亲的姐/妹。默认开；遵循传统谱法（本支只记男丁世系）可关闭。</span>
        </el-form-item>
        <el-form-item label="垂珠体女儿">
          <el-switch v-model="form.chuizhu_show_daughters" />
          <span class="form-hint">苏氏垂珠体中是否显示女儿。默认开；关闭后女儿整支不显示（只走男丁世系）。女儿照常列出其子女（含招赘续房一支）。</span>
        </el-form-item>
        <el-form-item label="无母归正配">
          <el-switch v-model="form.mother_default" />
          <span class="form-hint">子女没填「生母」时，世系图/谱书是否自动归组：父亲只有一位配偶→自动归她；有多位配偶→默认归正配。默认关（不猜母亲，保持旧外观）；打开后老数据也能按原配/继配分开连线。只影响连线分组，不改数据。</span>
        </el-form-item>
        <el-form-item label="入赘挂岳父">
          <el-switch v-model="form.ruzhui_hang_father_in_law" />
          <span class="form-hint">世系图/谱书中赘婿是否挂到岳父名下。默认开；关闭后赘婿独立成根。只影响显示，不改数据。</span>
        </el-form-item>
        <el-form-item label="过继双挂">
          <el-switch v-model="form.adoption_dual_hang" />
          <span class="form-hint">过继者是否在生父与嗣父两边都显示（兼祧每位嗣父下各一份）。默认开；关闭后只挂主承嗣父一份。只影响显示，不改数据。</span>
        </el-form-item>
        <el-form-item label="日期显示">
          <el-select v-model="form.date_display_mode" style="width: 220px">
            <el-option label="按各自选择（默认）" value="auto" />
            <el-option label="全部显示阳历（公历）" value="solar" />
            <el-option label="全部显示农历" value="lunar" />
          </el-select>
          <span class="form-hint">「按各自选择」按每位成员记录里的历法显示（公历记录显示阳历，农历或未标历法按旧谱农历）；也可强制全站统一按阳历（公元）或农历显示。只影响成员列表、详情、谱书、世系图与 GEDCOM 导出的显示口径（Excel/CSV 导出的显式公历/年号列保持不变），<b>不会改动数据库里的任何日期值</b>；保存后刷新页面生效。</span>
        </el-form-item>
        <el-form-item label="世系图颜色">
          <div class="tree-colors">
            <div v-for="row in TREE_COLOR_ROWS" :key="row.key" class="tc-row">
              <span class="tc-name">{{ row.label }}</span>
              <span class="tc-chips">
                <button v-for="p in TREE_COLOR_PRESETS[row.key]" :key="p.key" type="button"
                        class="tc-chip" :class="{ 'is-active': form[row.field] === p.fill }"
                        :style="{ background: p.fill, borderColor: colorTone(p.fill, TREE_COLOR_DEFAULTS[row.key]).stroke }"
                        :title="`${row.label}：${p.label} ${p.fill}（已逝 = 自动压暗，描边 = 深一档）`"
                        :data-key="p.key" :data-color="p.fill"
                        @click="form[row.field] = p.fill">
                  <span class="tc-chip-text" :style="{ color: colorTone(p.fill, TREE_COLOR_DEFAULTS[row.key]).stroke }">{{ p.label }}</span>
                </button>
                <!-- 自定义取色：按钮 → 打开 Element Plus 取色板（色相/饱和度/HEX 输入/预设色）；值仍是 #rrggbb -->
                <span class="tc-custom-wrap">
                  <button type="button" class="tc-custom-btn" :class="{ 'is-active': isCustomTreeColor(row) }"
                          :data-key="row.key" :data-color="form[row.field]" :data-custom="isCustomTreeColor(row) ? '1' : '0'"
                          :title="isCustomTreeColor(row) ? `${row.label}：自定义 ${form[row.field]}（点击修改）` : `${row.label}：自定义取色（打开取色板）`"
                          @click="openTreeColorPicker(row)">
                    <span class="tc-custom-swatch" :class="{ 'is-custom': isCustomTreeColor(row) }"
                          :style="isCustomTreeColor(row) ? { background: form[row.field], borderColor: treeRowTone(row).stroke } : {}"></span>
                    <span class="tc-custom-text">{{ isCustomTreeColor(row) ? form[row.field].toUpperCase() : '自定义…' }}</span>
                  </button>
                  <!-- 取色板本体：触发器缩成 1px 只为定位（点上面的按钮调 show()）；面板 teleport 到 body -->
                  <el-color-picker
                    :ref="el => setTreeColorPickerRef(row.key, el)"
                    class="tc-custom-picker"
                    :model-value="form[row.field]"
                    :predefine="TREE_COLOR_PRESETS[row.key].map(p => p.fill)"
                    :teleported="true"
                    :clearable="false"
                    :tabindex="-1"
                    :aria-hidden="true"
                    @active-change="val => onTreeColorActiveChange(row, val)"
                    @change="val => onTreeColorPick(row, val)"
                  />
                </span>
              </span>
            </div>
            <div class="tc-preview">
              <span class="tc-pv-label">预览</span>
              <span class="tc-pv" :style="{ background: maleTone.fill, borderColor: maleTone.stroke, color: maleTone.stroke }">子·在世</span>
              <span class="tc-pv" :style="{ background: maleTone.deadFill, borderColor: maleTone.stroke, color: maleTone.stroke }">子·已逝</span>
              <span class="tc-pv" :style="{ background: femaleTone.fill, borderColor: femaleTone.stroke, color: femaleTone.stroke }">女·在世</span>
              <span class="tc-pv" :style="{ background: femaleTone.deadFill, borderColor: femaleTone.stroke, color: femaleTone.stroke }">女·已逝</span>
            </div>
            <span class="form-hint">
              宝塔式 / 纯文字连线 / 苏式垂吊图 / 苏式垂丝图共用（世代分层图自带「女」标记，不套配色）。
              已逝 = 当前主色自动压暗（HSL 降亮度、降饱和），描边 = 当前主色深一档，都会随你换的主色自动变；「卒」角标与配偶框不变。
              预设之外可点「自定义…」用取色板任选颜色（可输入 HEX）；纯文字连线的女儿文字色由主色推导，过浅/过深会自动钳制到白底可读且已逝更暗。
              默认「宣纸 / 粉」与改前完全一致。改完点「保存家族设置」生效，刷新后保持。
            </span>
          </div>
        </el-form-item>
      </el-form>
    </el-card>

    <el-card class="section">
      <template #header><span>始祖设置</span></template>
      <el-alert type="info" :closable="false" class="ancestor-tip">
        始祖指宗族共同的开基祖先（一世祖）；始迁祖指迁入现居地的祖先（移民始祖），两者可为同一人，也可不同。信息将显示在谱书卷首。
      </el-alert>
      <el-form label-width="100px" class="settings-form">
        <el-form-item label="始祖名讳">
          <el-input v-model="form.shizu_name" placeholder="如：李XX（选填）" clearable />
        </el-form-item>
        <el-form-item label="始祖简介">
          <el-input v-model="form.shizu_bio" type="textarea" :rows="3" placeholder="始祖生平事迹简述（选填）" />
        </el-form-item>
        <el-form-item label="始迁祖名讳">
          <el-input v-model="form.shiqianzu_name" placeholder="如：李YY（选填，与始祖相同可留空）" clearable />
        </el-form-item>
        <el-form-item label="始迁地">
          <el-input v-model="form.shiqianzu_place" placeholder="如：由山西洪洞迁居山东济南（选填）" clearable />
        </el-form-item>
      </el-form>
    </el-card>

    <div class="actions">
      <el-button type="primary" @click="saveSettings">保存家族设置</el-button>
    </div>

    <!-- 微信数据采集：生成采集链接，微信发给族人自助填报；提交进审核队列 -->
    <el-card class="section" v-if="isChief">
      <template #header><span>微信数据采集（族人自助填报）</span></template>
      <el-alert type="info" :closable="false" show-icon class="collect-tip">
        <template #title>生成采集链接，通过微信发给族人填写；提交后进入「审核中心」，由理事长/超级管理员审核通过才写入族谱，不直接进正式数据。</template>
        <div class="collect-tip-body">
          · 一个链接可多人复用（适合发到各房微信群），也可按支系/人分别生成多个；提交内容不采集 DNA 等敏感项。<br />
          · 公开页面无需登录，不暴露任何成员列表/管理接口；按 IP 每分钟限流、同链接有效期、
            「同姓名+同生父」防重复提交。<br />
          · <b>部署提醒</b>：微信里打开采集链接需要<b>公网可访问的域名/HTTPS</b>（或内网穿透/反向代理到本系统）；
            仅局域网 IP 在手机微信里打不开。
        </div>
      </el-alert>

      <!-- 外网访问地址（settings.public_base_url）：采集链接前缀；留空=跟随当前访问地址 -->
      <el-alert type="warning" :closable="false" show-icon class="collect-base-tip">
        <template #title>采集链接要用外网地址（下面这项）</template>
        <div class="collect-tip-body">
          · <b>这是外网地址</b>：微信里要能打开采集链接，必须是<b>公网域名 / HTTPS</b>；仅局域网 IP 在别人手机微信里打不开。<br />
          · 填写了就用它拼链接：<code>{{ effectiveCollectBase }}/collect/&lt;token&gt;</code>；留空则跟随当前浏览器访问地址
            （<code>{{ currentOrigin }}</code>）。<br />
          · 可带端口，如 <code>https://zupu.example.com:8443</code>；也可带路径前缀，如 <code>https://example.com/zupu</code>。<br />
          · 如果你本来就是从外网域名访问后台，留空即可（链接会自动跟随当前访问地址，本身就是外网域名）；
            从内网 IP 访问后台才需要在这里填外网地址。
        </div>
      </el-alert>
      <el-form label-width="130px" class="settings-form collect-base-form">
        <el-form-item label="外网访问地址">
          <div class="collect-base-row">
            <el-input v-model="publicBaseUrl" placeholder="如 https://zupu.example.com:8443（可带端口/路径前缀；留空=跟随当前访问地址）"
              maxlength="200" clearable style="max-width: 420px" @keyup.enter="savePublicBaseUrl" />
            <el-button type="primary" :loading="publicBaseUrlSaving" @click="savePublicBaseUrl">保存外网地址</el-button>
            <el-button :loading="publicBaseUrlDetecting" @click="detectPublicBaseUrl">尝试自动获取</el-button>
          </div>
          <span class="form-hint" v-if="detectInfo">
            {{ detectInfo.detected_base_url
              ? `已从请求头 ${detectInfo.from} 识别到公网域名：${detectInfo.detected_base_url}（${detectInfo.reason}）`
              : detectInfo.reason }}
          </span>
          <span class="form-hint" v-else>
            「尝试自动获取」只能看服务端收到的请求地址（Host / 反代 X-Forwarded-Host）；本机看不到把它映射成的公网域名/端口，
            如果是局域网地址就<b>不会</b>自动填成外网地址，需要你自己填。
          </span>
        </el-form-item>
        <el-form-item label="当前生效链接前缀">
          <el-input :model-value="effectiveCollectBase" readonly style="max-width: 420px" class="collect-effective-input">
            <template #append><el-button @click="copyEffectiveCollectBase">复制</el-button></template>
          </el-input>
          <span class="form-hint">{{ savedPublicBaseUrl ? '来自上面的「外网访问地址」设置' : '未设置外网地址 → 跟随当前浏览器访问地址' }}（保存后下面已生成的链接会自动换成新前缀）</span>
        </el-form-item>
      </el-form>

      <el-form label-width="110px" class="settings-form">
        <el-form-item label="链接备注">
          <el-input v-model="collectForm.note" placeholder="如：长房微信群 / 2026 年续修采集（选填）" maxlength="200" clearable style="max-width: 420px" />
        </el-form-item>
        <el-form-item label="有效期">
          <el-select v-model="collectForm.expires_days" style="width: 160px">
            <el-option :value="7" label="7 天" />
            <el-option :value="30" label="30 天" />
            <el-option :value="90" label="90 天" />
            <el-option :value="0" label="长期有效" />
          </el-select>
          <span class="form-hint">到期后链接自动失效；长期链接可随时手动停用。</span>
        </el-form-item>
        <el-form-item label="补充已有成员">
          <el-switch v-model="collectForm.allow_append" />
          <span class="form-hint">开启后采集页可选「补充已有成员」（填姓名+世代匹配），提交同样进审核；关闭则只能新增。</span>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :loading="collectCreating" @click="createCollectToken">生成采集链接</el-button>
          <el-button @click="loadCollectTokens">刷新列表</el-button>
        </el-form-item>
      </el-form>
      <el-table :data="collectTokens" border size="small" class="table-responsive collect-table" empty-text="还没有采集链接">
        <el-table-column label="备注" min-width="140">
          <template #default="s">{{ s.row.note || '—' }}</template>
        </el-table-column>
        <el-table-column label="采集链接" min-width="300">
          <template #default="s">
            <el-input :model-value="collectLink(s.row)" readonly size="small">
              <template #append><el-button size="small" @click="copyCollectLink(s.row)">复制</el-button></template>
            </el-input>
          </template>
        </el-table-column>
        <el-table-column label="有效期至" width="160">
          <template #default="s">{{ s.row.expires_at ? formatCollectExpiry(s.row.expires_at) : '长期' }}</template>
        </el-table-column>
        <el-table-column label="补充" width="80" align="center">
          <template #default="s">{{ s.row.allow_append ? '允许' : '仅新增' }}</template>
        </el-table-column>
        <el-table-column label="已提交" width="80" align="center">
          <template #default="s">{{ s.row.use_count || 0 }}</template>
        </el-table-column>
        <el-table-column label="状态" width="80" align="center">
          <template #default="s"><el-tag size="small" :type="collectTokenStatus(s.row).type">{{ collectTokenStatus(s.row).text }}</el-tag></template>
        </el-table-column>
        <el-table-column label="操作" width="130" fixed="right">
          <template #default="s">
            <el-button size="small" link type="primary" @click="toggleCollectToken(s.row)">{{ s.row.disabled ? '启用' : '停用' }}</el-button>
            <el-button size="small" link type="danger" @click="deleteCollectToken(s.row)">删除</el-button>
          </template>
        </el-table-column>
      </el-table>
    </el-card>

    <!-- 用户权限 / 隐私与权限：按钮 → 弹窗 -->
    <div class="entry-buttons">
      <el-button type="primary" plain @click="openUsersDialog">👥 用户权限（家族职务分配）</el-button>
      <el-button v-if="isChief" type="primary" plain @click="openPrivacyDialog">🔒 隐私与权限</el-button>
    </div>

    <el-dialog v-model="usersDialog" title="👥 用户权限（家族职务分配）" width="min(960px, 94vw)" top="6vh" append-to-body class="users-dlg">
      <el-alert type="info" :closable="false" class="role-legend">
        <div class="legend-grid">
          <div class="legend-item"><span class="role-tag role-visitor">游客</span>未登录，仅可查看数据看板</div>
          <div class="legend-item"><span class="role-tag role-member">{{ displayRole('族员') }}</span>可查看所有数据</div>
          <div class="legend-item"><span class="role-tag role-elder">{{ displayRole('理事') }}</span>可添加、修改成员数据</div>
          <div class="legend-item"><span class="role-tag role-elder-branch">{{ displayRole('房支理事') }}</span>理事分配支系后自动升级，仅管理所属支系</div>
          <div class="legend-item"><span class="role-tag role-finance">{{ displayRole('财务管理') }}</span>收支公示职位：审核账目、管理账本</div>
          <div class="legend-item"><span class="role-tag role-chief">{{ displayRole('理事长') }}</span>可任命/罢免理事，并拥有以上权限</div>
          <div class="legend-item"><span class="role-tag role-super">{{ displayRole('超级管理员') }}</span>拥有所有权限，可任命/罢免理事长、理事</div>
        </div>
      </el-alert>

      <div class="toolbar">
        <el-button type="primary" @click="openCreate">➕ 新增用户</el-button>
        <el-button @click="openRoleAliases">✏️ 职位名称</el-button>
      </div>

      <el-table :data="users" border class="table-responsive">
        <el-table-column prop="id" label="ID" width="60" />
        <el-table-column prop="username" label="用户名" width="140" />
        <el-table-column label="角色" width="140">
          <template #default="s">
            <el-tag :type="roleTagType(s.row.role)" effect="dark">{{ displayRole(s.row.role) }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="branch" label="支系" />
        <el-table-column label="操作" width="400">
          <template #default="s">
            <el-button size="small" type="primary" @click="openSetRole(s.row)">任命/罢免</el-button>
            <el-button size="small" @click="openSetBranch(s.row)">设支系</el-button>
            <el-button size="small" type="warning" @click="openResetPw(s.row)">重置密码</el-button>
            <el-dropdown trigger="click" style="margin-left:4px">
              <el-button size="small" type="danger"><el-icon><ArrowDown /></el-icon></el-button>
              <template #dropdown>
                <el-dropdown-item>
                  <el-button size="small" type="danger" text @click="delUser(s.row)">删除</el-button>
                </el-dropdown-item>
              </template>
            </el-dropdown>
          </template>
        </el-table-column>
      </el-table>
    </el-dialog>

    <!-- 隐私与权限（项目 × 职位 矩阵）：弹窗 -->
    <el-dialog v-model="privacyDialog" title="🔒 隐私与权限" width="min(1120px, 96vw)" top="6vh" append-to-body class="privacy-dlg">
      <!-- 总开关：取消隐私 · 全公开（默认关闭 = 保持隐私保护） -->
      <div class="public-all-box" :class="{ 'is-on': privacy.switches.public_all }">
        <div class="pa-head">
          <el-switch v-model="privacy.switches.public_all" size="large" />
          <span class="pa-title">取消隐私 · 全公开</span>
          <el-tag :type="privacy.switches.public_all ? 'danger' : 'info'" effect="dark" size="small">
            {{ privacy.switches.public_all ? '已全公开' : '默认关闭 · 隐私保护中' }}
          </el-tag>
        </div>
        <div v-if="privacy.switches.public_all" class="pa-warn">
          ⚠️ 打开后，所有成员（含在世者）的个人信息——生卒日期 · 籍贯/现居地 · 手机号 · DNA · 职业学历 · 生平 · 葬地 · 配偶信息等——
          将对<b>所有登录用户</b>完全公开，不再脱敏，也不再受「五服」与职位门限限制。
          下方的「信息可见性」矩阵与五服 / 已故开关<b>暂时不生效</b>（已置灰）；「操作权限」仍按矩阵执行。
        </div>
        <div v-else class="pa-hint">
          默认关闭 = 保持现有隐私保护（按下表矩阵 + 五服 + 已故开关脱敏）。
          打开 = 取消隐私、全部公开；只对<b>已登录用户</b>生效，未登录游客仍按「游客」列受限。
          本开关保存在服务端设置，换设备/浏览器一致。
        </div>
      </div>

      <el-alert type="info" :closable="false" class="role-legend">
        按「项目 × 职位」打钩：勾选=该职位可见/可用。手机号·DNA·配偶手机号可选「完整/打码/隐藏」（打码如 138****1234）。
        世系框架与超级管理员为锁定项（不可取消，避免把自己锁死）。
      </el-alert>

      <div class="privacy-switches">
        <div class="ps-item">
          <el-switch v-model="privacy.switches.five_fu" :disabled="privacy.switches.public_all" />
          <span class="ps-label">启用「五服」近亲分级</span>
          <span class="ps-hint">族员 / 房支理事（非本房支）按亲属距离细分：五服内可见生卒等信息，五服外只看世系框架。关闭 = 该列整体放开。</span>
          <span v-if="privacy.switches.public_all" class="ps-off">（全公开时不生效）</span>
        </div>
        <div class="ps-item">
          <el-switch v-model="privacy.switches.dead_public" :disabled="privacy.switches.public_all" />
          <span class="ps-label">逝世者信息一律公开</span>
          <span class="ps-hint">在世者按上表脱敏；已故者其生卒 / 生平 / 葬地等对五服内成员完全可见（DNA 除外）。</span>
          <span v-if="privacy.switches.public_all" class="ps-off">（全公开时不生效）</span>
        </div>
      </div>

      <el-alert v-if="privacy.switches.public_all" type="warning" :closable="false" class="matrix-off-tip">
        全公开已打开：「信息可见性」矩阵不生效（已置灰）；「操作权限」仍按矩阵生效。关闭总开关后矩阵立即恢复作用。
      </el-alert>

      <el-table :data="privacy.items" border size="small" class="privacy-table" :row-class-name="privacyRowClass">
        <el-table-column prop="label" label="项目" :width="isMobile ? 120 : 240" fixed />
        <el-table-column v-for="col in privacy.columns" :key="col" :label="privacy.role_names[col] || col" align="center" min-width="84">
          <template #default="s">
            <el-select v-if="s.row.level" :model-value="s.row.values[col]" size="small"
              :disabled="matrixDisabled(s.row, col)" style="width:76px"
              @change="v => (s.row.values[col] = v)">
              <el-option label="隐藏" :value="0" />
              <el-option label="打码" :value="1" />
              <el-option label="完整" :value="2" />
            </el-select>
            <el-checkbox v-else :model-value="s.row.values[col] > 0"
              :disabled="matrixDisabled(s.row, col)"
              @change="v => (s.row.values[col] = (v ? 2 : 0))" />
          </template>
        </el-table-column>
      </el-table>

      <div class="actions">
        <el-button type="primary" @click="savePrivacy">保存隐私与权限</el-button>
        <el-button @click="resetPrivacyDefaults">恢复默认设置</el-button>
      </div>
    </el-dialog>

    <!-- 设置支系对话框 -->
    <el-dialog v-model="branchVisible" title="设置支系" width="400px">
      <el-alert type="info" :closable="false" class="branch-tip">可为该用户分配一个房支（如长房、二房），选填。</el-alert>
      <el-form label-width="80px">
        <el-form-item label="理事">
          <el-input :value="branchUser?.username" readonly />
        </el-form-item>
        <el-form-item label="支系">
          <el-select v-model="branchForm.branch" clearable filterable placeholder="选择房支" style="width:100%">
            <el-option v-for="b in branches" :key="b.id" :label="b.name" :value="b.name" />
          </el-select>
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="branchVisible = false">取消</el-button>
        <el-button type="primary" @click="doSetBranch">确定</el-button>
      </template>
    </el-dialog>

    <!-- 新增用户 -->
    <el-dialog v-model="createVisible" title="新增用户" width="400px">
      <el-form :model="createForm" label-width="80px">
        <el-form-item label="用户名">
          <el-input v-model="createForm.username" placeholder="登录用户名" />
        </el-form-item>
        <el-form-item label="密码">
          <el-input v-model="createForm.password" type="password" show-password placeholder="留空 = 按姓名自动生成" />
          <div class="pw-tip">留空则按「用户名（姓名）」自动生成 12 位数字临时密码，创建后弹窗显示给你；成员首次登录须自行修改。</div>
        </el-form-item>
        <el-form-item label="角色">
          <el-select v-model="createForm.role" style="width:100%">
            <el-option label="族员" value="族员" />
            <el-option label="理事" value="理事" />
            <el-option label="财务管理" value="财务管理" />
            <el-option label="理事长" value="理事长" />
            <el-option label="超级管理员" value="超级管理员" />
          </el-select>
        </el-form-item>
        <el-form-item label="支系" v-if="createForm.role === '理事' || createForm.role === '房支理事'">
          <el-select v-model="createForm.branch" clearable filterable placeholder="选择房支（可空）" style="width:100%">
            <el-option v-for="b in branches" :key="b.id" :label="b.name" :value="b.name" />
          </el-select>
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="createVisible = false">取消</el-button>
        <el-button type="primary" @click="doCreate">确定</el-button>
      </template>
    </el-dialog>

    <!-- 新密码展示（新增/重置后弹出，可复制）-->
    <el-dialog v-model="pwVisible" title="密码" width="420px">
      <div class="pw-for">用户「{{ pwFor }}」的密码</div>
      <div class="pw-show">{{ pwText }}</div>
      <div class="pw-tip">请转告本人妥善保存；成员首次登录后会被要求修改密码。</div>
      <template #footer>
        <el-button @click="copyPw">复制</el-button>
        <el-button type="primary" @click="pwVisible = false">我已记下</el-button>
      </template>
    </el-dialog>

    <!-- 职位名称映射 -->
    <el-dialog v-model="roleAliasesVisible" title="职位名称映射" width="450px">
      <el-alert type="info" :closable="false" style="margin-bottom:16px">
        将系统默认职位名映射为家族使用的称呼。
        映射后所有界面中的职位名称会相应改变，但权限层级不变。
      </el-alert>
      <el-form label-width="100px">
        <el-form-item :label="'族员 →'">
          <el-input v-model="roleAliasForm['族员']" placeholder="族员" />
        </el-form-item>
        <el-form-item :label="'理事 →'">
          <el-input v-model="roleAliasForm['理事']" placeholder="理事" />
        </el-form-item>
        <el-form-item :label="'房支理事 →'">
          <el-input v-model="roleAliasForm['房支理事']" placeholder="房支理事" />
        </el-form-item>
        <el-form-item :label="'财务管理 →'">
          <el-input v-model="roleAliasForm['财务管理']" placeholder="财务管理" />
        </el-form-item>
        <el-form-item :label="'理事长 →'">
          <el-input v-model="roleAliasForm['理事长']" placeholder="理事长" />
        </el-form-item>
        <el-form-item label="超级管理员 →">
          <el-input v-model="roleAliasForm['超级管理员']" placeholder="超级管理员" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="roleAliasesVisible = false">取消</el-button>
        <el-button type="primary" @click="saveRoleAliasesConfig">保存</el-button>
      </template>
    </el-dialog>


  </div>

  <AvatarCropper v-model:visible="totemCropVisible" :src="totemCropSrc" title="裁剪图腾" confirm-text="设为底图" @crop="onTotemCrop" />
</template>

<script setup>
import { reactive, ref, computed, onMounted, onBeforeUnmount } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { ArrowDown } from '@element-plus/icons-vue'
import api from '../api'
import { displayRole, saveRoleAliases } from '../utils/auth'
import AvatarCropper from '../components/AvatarCropper.vue'
import { TREE_COLOR_PRESETS, TREE_COLOR_DEFAULTS, colorTone, normalizeHexColor } from '../utils/treePalette'
import { applyTreeColorSettings } from '../utils/treeColorSettings'
import { collectLinkFor } from '../utils/collectLink'

// ===== 家族信息 + 始祖设置 =====
const form = reactive({
  surname: '', family_name: '', tanghao: '', junwang: '', branch_designation: '', zuji: '',
  shizu_name: '', shizu_bio: '', shiqianzu_name: '', shiqianzu_place: '',
  totem_image: '', totem_style: 'wood', totem_font_size: 200,
  dieji_show_sisters: true,
  chuizhu_show_daughters: true,
  mother_default: false,         // 无母归正配（默认关，保持旧外观）
  ruzhui_hang_father_in_law: true, // 入赘挂岳父（默认开）
  adoption_dual_hang: true,        // 过继双挂（默认开）
  date_display_mode: 'auto',     // 日期显示口径：auto=按各自记录历法 / solar=全部阳历 / lunar=全部农历（只改显示不改库）
  xiuci: '重修',                 // 修次：創修/初修/二修/三修/四修/五修/重修/續修（或自定义）
  title_with_xiuci: false,       // 题名含修次（默认不勾）→「李氏創修族譜」
  allow_foreign_surname: false,  // 外姓入谱（外姓同宗）：默认关；开=成员可用非本族姓氏且可改
  tree_quick_add: false,         // 宝塔式方位快捷添加（默认关）；开=点选人物后四周出现 上父/左兄妹/右配偶/下子女
  tree_male_color: TREE_COLOR_DEFAULTS.male,     // 世系图儿子主色（宝塔/纯文字/垂吊/垂丝共用；已逝/描边自动推导）
  tree_female_color: TREE_COLOR_DEFAULTS.female, // 世系图女儿主色
  use_fixed_initial_password: false,  // 固定初始密码开关（默认关）；开=建号/重置用固定密码
  fixed_initial_password: '',         // 固定初始密码（password 输入；接口不回显，留空=沿用已存的）
  fixed_initial_password_set: false   // 接口只回「是否已设置」，不回明文
})
const XIUCI_OPTS = ['創修', '初修', '二修', '三修', '四修', '五修', '重修', '續修']

// ===== 世系图节点颜色（儿子/女儿各选主色；已逝色与描边自动由主色推导） =====
const TREE_COLOR_ROWS = [
  { key: 'male', label: '儿子颜色', field: 'tree_male_color' },
  { key: 'female', label: '女儿颜色', field: 'tree_female_color' }
]
// 预览色块：随选中的主色实时变（已逝 = 该主色的暗色，描边 = 深一档）
const maleTone = computed(() => colorTone(form.tree_male_color, TREE_COLOR_DEFAULTS.male))
const femaleTone = computed(() => colorTone(form.tree_female_color, TREE_COLOR_DEFAULTS.female))
function treeRowTone(row) { return row.key === 'male' ? maleTone.value : femaleTone.value }

// ===== 自定义取色（Element Plus el-color-picker 取色板：色相/饱和度/HEX 输入/预设色） =====
// 取色板组件挂在行内但触发器缩成 1px 只为定位；点「自定义…」按钮调它的 show() 弹出面板（teleport 到 body）。
const treeColorPickerRefs = {}
function setTreeColorPickerRef(key, el) { if (el) treeColorPickerRefs[key] = el }
// 当前值不在该性别预设里 = 自定义色 → 自定义按钮高亮并回显当前 HEX；正好等于预设时由预设色块高亮
function isCustomTreeColor(row) {
  const cur = normalizeHexColor(form[row.field]) || TREE_COLOR_DEFAULTS[row.key]
  return !TREE_COLOR_PRESETS[row.key].some(p => p.fill === cur)
}
function openTreeColorPicker(row) {
  const picker = treeColorPickerRefs[row.key]
  if (picker && typeof picker.show === 'function') picker.show()
}
// 拖动取色/点预设色时立即预览（预览色块与自定义色块都读 form）；点「确定」后也是同一个值
function onTreeColorActiveChange(row, val) {
  const hex = normalizeHexColor(val)
  if (hex) form[row.field] = hex
}
// 确认取色：只接受 #rrggbb；乱填（非法）不覆盖当前色，提示后保留原值
function onTreeColorPick(row, val) {
  const hex = normalizeHexColor(val)
  if (!hex) { ElMessage.warning('颜色格式无效，请用 #rrggbb（已保留当前颜色）'); return }
  form[row.field] = hex
}

// ===== 用户权限（家族职务分配） =====
const users = ref([])
const createVisible = ref(false)
const createForm = ref({ username: '', password: '', role: '族员', branch: '' })
const pwVisible = ref(false)
const pwText = ref('')
const pwFor = ref('')

const me = ref(null)

// ===== 手机端断点（用于表格列宽等自适应） =====
const isMobile = ref(typeof window !== 'undefined' && window.innerWidth <= 767)
function onWindowResize() { isMobile.value = window.innerWidth <= 767 }
if (typeof window !== 'undefined') window.addEventListener('resize', onWindowResize)
onBeforeUnmount(() => { if (typeof window !== 'undefined') window.removeEventListener('resize', onWindowResize) })

// ===== 用户权限 / 隐私与权限 弹窗 =====
const usersDialog = ref(false)
const privacyDialog = ref(false)
function openUsersDialog() { usersDialog.value = true; loadUsers() }
function openPrivacyDialog() { privacyDialog.value = true; loadPrivacy() }

// ===== 隐私与权限矩阵 =====
// public_all = 总开关「取消隐私 · 全公开」，默认关闭（服务端默认值同为 false）
const privacy = reactive({
  columns: [], role_names: {}, items: [],
  switches: { five_fu: true, dead_public: true, public_all: false },
  defaults: null // 服务端下发的系统默认值（恢复默认用）
})
function lockedCell(key, col) { return key === 'base' || col === '超级管理员' }
// 全公开时「信息可见性」矩阵整体置灰（操作权限组仍可编辑）
function matrixDisabled(row, col) {
  return lockedCell(row.key, col) || (privacy.switches.public_all && row.group === 'info')
}
function privacyRowClass({ row }) {
  return privacy.switches.public_all && row.group === 'info' ? 'row-matrix-off' : ''
}
async function loadPrivacy() {
  try {
    const { data } = await api.get('/settings/privacy-matrix')
    privacy.columns = data.columns || []
    privacy.role_names = data.role_names || {}
    privacy.items = data.items || []
    if (data.switches) Object.assign(privacy.switches, data.switches)
    privacy.defaults = data.defaults || null
  } catch (e) { /* 无权限时忽略 */ }
}
async function savePrivacy() {
  try {
    const items = {}
    for (const it of privacy.items) items[it.key] = it.values
    await api.put('/settings/privacy-matrix', { items, switches: privacy.switches })
    ElMessage.success('隐私与权限已保存')
    loadPrivacy()
  } catch (e) {
    ElMessage.error(e.response?.data?.error || '保存失败')
  }
}
// 恢复默认设置：两段式 —— 只把弹窗表单恢复为系统默认值并提示，需再点「保存」才落库
async function resetPrivacyDefaults() {
  try {
    await ElMessageBox.confirm(
      '将把弹窗内全部隐私设置恢复为系统默认值：包括「取消隐私 · 全公开」总开关（恢复为关闭）、' +
      '「五服」/「逝世者公开」开关，以及「项目 × 职位」矩阵的每一个勾选项。\n\n' +
      '恢复后不会立即生效，需要再点「保存隐私与权限」才会写入服务端；在此之前可以点「取消」或自行改回。',
      '恢复默认设置',
      { type: 'warning', confirmButtonText: '恢复默认', cancelButtonText: '取消', dangerouslyUseHTMLString: false }
    )
  } catch (e) { return }
  const d = privacy.defaults
  if (!d) {
    ElMessage.error('未取到系统默认值，请关闭弹窗后重试')
    return
  }
  // 开关（总开关必须回到关闭）
  privacy.switches.five_fu = !!d.switches.five_fu
  privacy.switches.dead_public = !!d.switches.dead_public
  privacy.switches.public_all = !!d.switches.public_all
  // 矩阵每一项逐格回填默认值（默认值表来自服务端 defaultPrivacyConfig）
  for (const it of privacy.items) {
    const dv = d.items && d.items[it.key]
    if (!dv) continue
    for (const col of privacy.columns) {
      if (dv[col] === undefined) continue
      it.values[col] = dv[col]
    }
  }
  ElMessage.warning('已恢复默认值，点「保存隐私与权限」后生效')
}

const branches = ref([]) // 房支列表
const branchVisible = ref(false) // 设置支系弹窗
const branchUser = ref(null)
const branchForm = ref({ branch: '' })

const myRole = computed(() => me.value?.role || '')
const isChief = computed(() => myRole.value === '理事长' || myRole.value === '超级管理员')

// ===== 微信数据采集链接 =====
const collectTokens = ref([])
const collectCreating = ref(false)
const collectForm = reactive({ note: '', expires_days: 30, allow_append: false })
const currentOrigin = location.origin
// 外网访问地址（settings.public_base_url）：空 = 跟随当前访问地址；非空 = 采集链接前缀（可带端口/路径前缀）
const publicBaseUrl = ref('')          // 输入框里的值（保存时会去尾斜杠/小写化）
const savedPublicBaseUrl = ref('')     // 服务端当前生效的值
const publicBaseUrlSaving = ref(false)
const publicBaseUrlDetecting = ref(false)
const detectInfo = ref(null)           // 「尝试自动获取」的结果（含来源与说明）
const effectiveCollectBase = computed(() => savedPublicBaseUrl.value || currentOrigin)
// 采集链接：优先用后端返回的 url（已按外网地址拼好）；否则用已知外网地址；都没有才回退当前访问地址
function collectLink(t) {
  return collectLinkFor(t.token, {
    url: t && t.url,
    publicBaseUrl: savedPublicBaseUrl.value,
    origin: currentOrigin
  })
}
async function loadPublicBaseUrl() {
  try {
    const { data } = await api.get('/settings/public-base-url')
    savedPublicBaseUrl.value = data.public_base_url || ''
    publicBaseUrl.value = savedPublicBaseUrl.value
  } catch (e) { /* 忽略：取不到时按「跟随当前访问地址」显示 */ }
}
async function savePublicBaseUrl() {
  if (publicBaseUrlSaving.value) return
  publicBaseUrlSaving.value = true
  try {
    const { data } = await api.put('/settings/public-base-url', { public_base_url: publicBaseUrl.value || '' })
    savedPublicBaseUrl.value = data.public_base_url || ''
    publicBaseUrl.value = savedPublicBaseUrl.value  // 用服务端规范化后的值（去尾斜杠 / 小写）
    detectInfo.value = null
    ElMessage.success(savedPublicBaseUrl.value
      ? '外网访问地址已保存，采集链接已改用此前缀'
      : '已清空，采集链接将跟随当前访问地址')
    await loadCollectTokens()  // 链接前缀变了，重新取一遍（后端会带新前缀的 url）
  } catch (e) {
    ElMessage.error('保存失败：' + (e?.response?.data?.error || e?.message || e))
  } finally {
    publicBaseUrlSaving.value = false
  }
}
async function detectPublicBaseUrl() {
  if (publicBaseUrlDetecting.value) return
  publicBaseUrlDetecting.value = true
  try {
    const { data } = await api.get('/settings/public-base-url/detect')
    detectInfo.value = data
    if (data.detected_base_url) {
      // 只识别到公网域名时才回填（内网 IP 服务端不会给候选值）
      publicBaseUrl.value = data.detected_base_url
      ElMessage.success(`已从请求头 ${data.from} 识别到公网地址，请确认后点「保存外网地址」`)
    } else {
      ElMessage.warning(data.reason || '无法自动获取，请手动填写外网地址')
    }
  } catch (e) {
    ElMessage.error('自动获取失败：' + (e?.response?.data?.error || e?.message || e))
  } finally {
    publicBaseUrlDetecting.value = false
  }
}
async function copyEffectiveCollectBase() {
  await copyText(effectiveCollectBase.value, '链接前缀已复制')
}
// 复制到剪贴板（navigator.clipboard 不可用时回退 textarea + execCommand）
async function copyText(text, okMsg) {
  try {
    if (navigator.clipboard && navigator.clipboard.writeText) {
      await navigator.clipboard.writeText(text)
      ElMessage.success(okMsg)
      return
    }
  } catch (e) { /* 继续走兜底 */ }
  try {
    const ta = document.createElement('textarea')
    ta.value = text
    ta.style.position = 'fixed'
    ta.style.opacity = '0'
    document.body.appendChild(ta)
    ta.select()
    document.execCommand('copy')
    document.body.removeChild(ta)
    ElMessage.success(okMsg)
  } catch (e) {
    ElMessage.warning('复制失败，请手动选中复制')
  }
}
function formatCollectExpiry(s) {
  const d = new Date(s)
  if (Number.isNaN(d.getTime())) return s
  const p = (n) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}`
}
function collectTokenStatus(t) {
  if (t.disabled) return { text: '已停用', type: 'info' }
  if (t.expires_at && new Date(t.expires_at).getTime() < Date.now()) return { text: '已过期', type: 'warning' }
  return { text: '有效', type: 'success' }
}
async function loadCollectTokens() {
  try {
    const { data } = await api.get('/collect-tokens')
    collectTokens.value = Array.isArray(data) ? data : []
  } catch (e) { collectTokens.value = [] }
}
async function createCollectToken() {
  if (collectCreating.value) return
  collectCreating.value = true
  try {
    await api.post('/collect-tokens', {
      note: collectForm.note,
      expires_days: Number(collectForm.expires_days) || 0,
      allow_append: !!collectForm.allow_append
    })
    collectForm.note = ''
    ElMessage.success('采集链接已生成，可复制发给族人')
    await loadCollectTokens()
  } catch (e) {
    ElMessage.error('生成失败：' + (e?.response?.data?.error || e?.message || e))
  } finally {
    collectCreating.value = false
  }
}
async function copyCollectLink(t) {
  await copyText(collectLink(t), '采集链接已复制')
}
async function toggleCollectToken(t) {
  try {
    await api.put(`/collect-tokens/${t.id}`, { disabled: !t.disabled })
    ElMessage.success(t.disabled ? '已启用' : '已停用')
    await loadCollectTokens()
  } catch (e) {
    ElMessage.error('操作失败：' + (e?.response?.data?.error || e?.message || e))
  }
}
async function deleteCollectToken(t) {
  try {
    await ElMessageBox.confirm('删除后该链接立即失效，已提交的审核记录会保留。', '删除采集链接', { type: 'warning' })
  } catch (e) { return }
  try {
    await api.delete(`/collect-tokens/${t.id}`)
    ElMessage.success('已删除')
    await loadCollectTokens()
  } catch (e) {
    ElMessage.error('删除失败：' + (e?.response?.data?.error || e?.message || e))
  }
}
const isSuperAdmin = computed(() => myRole.value === '超级管理员')

function roleTagType(role) {
  const map = { '游客': 'info', '族员': 'info', '理事': 'warning', '房支理事': 'warning', '财务管理': 'success', '理事长': '', '超级管理员': 'danger' }
  return map[role] || 'info'
}

function canModify(tUser) {
  // 超级管理员可以改任何人；理事长不能改理事长和超级管理员
  if (isSuperAdmin.value) return true
  if (isChief.value && tUser.role !== '理事长' && tUser.role !== '超级管理员') return true
  return false
}

async function saveRoleAliasesConfig() {
  try {
    const { data } = await api.put('/settings/role-aliases', { aliases: roleAliasForm.value })
    roleAliases.value = data.aliases || {}
    saveRoleAliases(data.aliases)
    ElMessage.success('职位别名已保存')
    roleAliasesVisible.value = false
    loadUsers()
  } catch (e) {
    ElMessage.error(e.response?.data?.error || '保存失败')
  }
}

function openRoleAliases() {
  roleAliasForm.value = { ...roleAliases.value }
  roleAliasesVisible.value = true
}

async function loadRoleAliasesConfig() {
  try {
    const { data } = await api.get('/settings/role-aliases')
    roleAliases.value = data.aliases || {}
  } catch (e) { /* ignore */ }
}

async function loadUsers() {
  try {
    const { data } = await api.get('/users')
    users.value = data
  } catch (e) { /* ignore */ }
}

async function loadBranches() {
  try {
    const { data } = await api.get('/branches')
    branches.value = data
  } catch (e) { /* ignore */ }
}

function openCreate() {
  createForm.value = { username: '', password: '', role: '族员', branch: '' }
  createVisible.value = true
}

async function doCreate() {
  if (!createForm.value.username) {
    ElMessage.warning('请填写用户名')
    return
  }
  try {
    const { data } = await api.post('/users', {
      username: createForm.value.username,
      password: createForm.value.password || '',
      role: createForm.value.role,
      branch: createForm.value.branch || ''
    })
    ElMessage.success('已创建')
    createVisible.value = false
    loadUsers()
    if (data && data.password) showPw(createForm.value.username, data.password)
  } catch (e) {
    ElMessage.error(e.response?.data?.error || '创建失败')
  }
}

function showPw(name, pw) {
  pwFor.value = name
  pwText.value = pw
  pwVisible.value = true
}

async function copyPw() {
  try {
    await navigator.clipboard.writeText(pwText.value)
    ElMessage.success('已复制')
  } catch (e) {
    ElMessage.warning('复制失败，请手动记录')
  }
}

function openSetRole(user) {
  const roles = ['族员', '财务管理', '理事', '房支理事', '理事长', '超级管理员']
  const currentIdx = roles.indexOf(user.role)
  if (currentIdx < 0) { ElMessage.warning('无法识别当前角色'); return }
  const available = roles.slice(currentIdx)
  // 超级管理员可以任命任何人；理事长不能任命理事长和超级管理员
  const filtered = isSuperAdmin.value ? roles : (isChief.value ? roles.filter(r => r !== '理事长' && r !== '超级管理员') : [])
  if (filtered.length === 0) { ElMessage.warning('无权限'); return }
  ElMessageBox.prompt(`请选择「${user.username}」的新职务`, '任命/罢免', {
    inputType: 'select',
    inputOptions: filtered,
    inputValue: user.role,
    confirmButtonText: '任命',
    cancelButtonText: '取消'
  }).then(async ({ value }) => {
    await api.put(`/users/${user.id}/role`, { role: value })
    ElMessage.success('已更新')
    loadUsers()
  }).catch(() => {})
}

function openSetBranch(user) {
  branchUser.value = user
  branchForm.value.branch = user.branch || ''
  branchVisible.value = true
}

async function doSetBranch() {
  try {
    await api.put(`/users/${branchUser.value.id}/branch`, { branch: branchForm.value.branch || '' })
    ElMessage.success('已设置')
    branchVisible.value = false
    loadUsers()
  } catch (e) {
    ElMessage.error(e.response?.data?.error || '设置失败')
  }
}

function openResetPw(user) {
  ElMessageBox.confirm(`确定重置「${user.username}」的密码？将随机生成一个 12 位数字临时密码，其首次登录需修改。`, '重置密码', {
    type: 'warning', confirmButtonText: '重置', cancelButtonText: '取消'
  }).then(async () => {
    try {
      // 二次验证：必须输入操作者自己的密码（防止 token 被盗后被批量改密）
      const { value: myPw } = await ElMessageBox.prompt(
        `重置「${user.username}」的密码前，请先输入你自己的登录密码以确认身份：`,
        '身份确认',
        { inputType: 'password', confirmButtonText: '确认重置', cancelButtonText: '取消' }
      )
      if (!myPw) { ElMessage.warning('未输入密码，已取消'); return }
      const { data } = await api.post(`/users/${user.id}/reset-password`, { my_password: myPw })
      ElMessage.success('已重置')
      if (data && data.password) showPw(user.username, data.password)
    } catch (e) {
      ElMessage.error(e.response?.data?.error || '重置失败')
    }
  }).catch(() => {})
}

async function delUser(user) {
  try {
    await ElMessageBox.confirm(`确定删除用户「${user.username}」？`, '删除', { type: 'warning' })
    await api.delete(`/users/${user.id}`)
    ElMessage.success('已删除')
    loadUsers()
  } catch (e) { /* ignore */ }
}

onMounted(async () => {
  me.value = JSON.parse(localStorage.getItem('user') || 'null')
  loadUsers()
  loadBranches()
  loadPrivacy()
  if (isChief.value) {
    loadCollectTokens()
    loadPublicBaseUrl()
  }
  try {
    const { data } = await api.get('/settings/family-surname')
    form.surname = data.family_surname || ''
    form.family_name = data.family_name || ''
    form.tanghao = data.tanghao || ''
    form.junwang = data.junwang || ''
    form.branch_designation = data.branch_designation || ''
    form.zuji = data.zuji || ''
    form.shizu_name = data.shizu_name || ''
    form.shizu_bio = data.shizu_bio || ''
    form.shiqianzu_name = data.shiqianzu_name || ''
    form.shiqianzu_place = data.shiqianzu_place || ''
    form.totem_image = data.totem_image || ''
    form.totem_style = data.totem_style || 'wood'
    form.totem_font_size = Number(data.totem_font_size) || 200
    form.dieji_show_sisters = data.dieji_show_sisters !== false
    form.xiuci = data.xiuci || '重修'
    form.title_with_xiuci = !!data.title_with_xiuci
    form.chuizhu_show_daughters = data.chuizhu_show_daughters !== false
    form.mother_default = !!data.mother_default
    form.ruzhui_hang_father_in_law = data.ruzhui_hang_father_in_law !== false
    form.adoption_dual_hang = data.adoption_dual_hang !== false
    form.date_display_mode = data.date_display_mode || (data.date_display_lunar ? 'lunar' : 'auto')
    form.allow_foreign_surname = !!data.allow_foreign_surname
    form.tree_quick_add = !!data.tree_quick_add
    form.tree_male_color = normalizeHexColor(data.tree_male_color) || TREE_COLOR_DEFAULTS.male
    form.tree_female_color = normalizeHexColor(data.tree_female_color) || TREE_COLOR_DEFAULTS.female
    form.use_fixed_initial_password = !!data.use_fixed_initial_password
    form.fixed_initial_password_set = !!data.fixed_initial_password_set
    form.fixed_initial_password = ''   // 接口不回显明文：只显示「是否已设置」
  } catch (e) { /* ignore */ }
})

function onSurnameChange() {
  if (form.surname && !form.family_name.startsWith(form.surname)) {
    form.family_name = form.surname + '氏家族'
  }
}

// 图腾底图裁剪（复用头像裁剪组件）：选图 → 裁剪成正方形 → 上传拿路径
const totemCropVisible = ref(false)
const totemCropSrc = ref('')

function beforeTotemUpload(file) {
  const reader = new FileReader()
  reader.onload = () => {
    totemCropSrc.value = reader.result
    totemCropVisible.value = true
  }
  reader.readAsDataURL(file)
  return false // 阻止 el-upload 默认上传，走裁剪流程
}

async function onTotemCrop(blob) {
  const fd = new FormData()
  fd.append('file', blob, 'totem.png')
  try {
    const { data } = await api.post('/upload', fd)
    form.totem_image = data.path || ''
    totemCropVisible.value = false
    ElMessage.success('底图已设置，记得点「保存家族设置」')
  } catch (e) {
    ElMessage.error('上传失败：' + (e?.response?.data?.error || e?.message || e))
  }
}

// 清除已保存的固定初始密码（同时把开关关掉，避免出现「开着但没密码」）
async function clearFixedPassword() {
  try {
    const { data } = await api.put('/settings/family-surname', {
      fixed_initial_password: '',
      use_fixed_initial_password: false
    })
    form.fixed_initial_password = ''
    form.fixed_initial_password_set = !!data?.fixed_initial_password_set
    form.use_fixed_initial_password = !!data?.use_fixed_initial_password
    ElMessage.success('已清除固定初始密码，初始密码回到随机/姓名派生')
  } catch (e) {
    ElMessage.error('清除失败：' + (e?.response?.data?.error || e?.message || e))
  }
}

async function saveSettings() {
  // 固定初始密码校验：新填的密码至少 6 位；开关打开且此前没设过 → 必须填
  const fpw = (form.fixed_initial_password || '').trim()
  if (fpw && Array.from(fpw).length < 6) { ElMessage.warning('固定初始密码至少 6 位'); return }
  if (form.use_fixed_initial_password && !fpw && !form.fixed_initial_password_set) {
    ElMessage.warning('开启「固定初始密码」前请先设置至少 6 位的密码'); return
  }
  const payload = {
    surname: form.surname, family_name: form.family_name,
    tanghao: form.tanghao, junwang: form.junwang, branch_designation: form.branch_designation, zuji: form.zuji,
    shizu_name: form.shizu_name, shizu_bio: form.shizu_bio,
    shiqianzu_name: form.shiqianzu_name, shiqianzu_place: form.shiqianzu_place,
    totem_image: form.totem_image, totem_style: form.totem_style, totem_font_size: Number(form.totem_font_size),
    dieji_show_sisters: form.dieji_show_sisters,
    chuizhu_show_daughters: form.chuizhu_show_daughters,
    mother_default: form.mother_default,
    ruzhui_hang_father_in_law: form.ruzhui_hang_father_in_law,
    adoption_dual_hang: form.adoption_dual_hang,
    date_display_mode: form.date_display_mode,
    allow_foreign_surname: form.allow_foreign_surname,
    tree_quick_add: form.tree_quick_add,
    use_fixed_initial_password: form.use_fixed_initial_password,
    // 颜色再兜底一次：非法值回落默认主色（仍是 #rrggbb，后端同样会校验）
    tree_male_color: normalizeHexColor(form.tree_male_color) || TREE_COLOR_DEFAULTS.male,
    tree_female_color: normalizeHexColor(form.tree_female_color) || TREE_COLOR_DEFAULTS.female,
    xiuci: form.xiuci,
    title_with_xiuci: form.title_with_xiuci
  }
  // 只在填了新密码时提交（留空=沿用已存的固定密码，不清空）
  if (fpw) payload.fixed_initial_password = fpw
  const { data: saved } = await api.put('/settings/family-surname', payload)
  // 配色改动立刻应用到全站响应式色值（随后整页刷新，确保各视图/图例都拿到）
  applyTreeColorSettings(saved || payload)
  ElMessage.success('已保存')
  location.reload()
}

// ===== 职务显示名 =====
const roleAliases = ref({})
const roleAliasesVisible = ref(false)
const roleAliasForm = ref({})

</script>

<style scoped>
.settings-page { max-width: 1000px; }
.settings-form { max-width: 520px; }
.form-hint { margin-left: 10px; color: #999; font-size: 12px; }
.tree-colors { display: flex; flex-direction: column; gap: 6px; width: 100%; }
.tc-row { display: flex; align-items: center; gap: 8px; }
.tc-name { width: 70px; font-size: 13px; color: #606266; flex-shrink: 0; }
.tc-chips { display: inline-flex; gap: 6px; flex-wrap: wrap; }
.tc-chip { width: 46px; height: 28px; border: 1.5px solid transparent; border-radius: 6px; cursor: pointer; padding: 0; display: inline-flex; align-items: center; justify-content: center; font-size: 12px; }
.tc-chip:hover { filter: brightness(0.97); }
.tc-chip.is-active { box-shadow: 0 0 0 2px #409eff; }
.tc-chip-text { font-weight: 600; }
.tc-custom-wrap { position: relative; display: inline-flex; }
.tc-custom-btn { height: 28px; display: inline-flex; align-items: center; gap: 4px; padding: 0 5px; border: 1.5px dashed #c0c4cc; border-radius: 6px; background: #fff; color: #606266; font-size: 12px; cursor: pointer; white-space: nowrap; }
.tc-custom-btn:hover { border-color: #409eff; color: #409eff; }
.tc-custom-btn.is-active { border-style: solid; border-color: #909399; color: #303133; box-shadow: 0 0 0 2px #409eff; }
.tc-custom-swatch { width: 12px; height: 12px; border-radius: 50%; border: 1px solid rgba(0, 0, 0, .18); background: conic-gradient(#f56c6c, #e6a23c, #67c23a, #409eff, #9b59b6, #f56c6c); flex-shrink: 0; box-sizing: border-box; }
.tc-custom-swatch.is-custom { border-radius: 3px; border-width: 1.5px; }
.tc-custom-text { font-family: ui-monospace, Menlo, Consolas, monospace; letter-spacing: 0; }
/* 取色板触发器：缩成 1px 仍保留布局位置，面板按它定位；真正交互用上面的「自定义…」按钮。
   el-color-picker 的根元素不带父级 scoped 属性 → 必须用 :deep() 才能命中（含其内部 trigger）。 */
.tc-custom-wrap :deep(.tc-custom-picker) { position: absolute; left: 0; top: 0; width: 1px !important; height: 1px !important; min-width: 0; padding: 0; opacity: 0; overflow: hidden; pointer-events: none; }
.tc-custom-wrap :deep(.el-color-picker__trigger) { width: 1px !important; height: 1px !important; padding: 0; border: 0; }
.tc-preview { display: flex; align-items: center; gap: 6px; flex-wrap: wrap; margin-top: 2px; }
.tc-pv-label { font-size: 12px; color: #909399; }
.tc-pv { display: inline-block; padding: 2px 8px; border-radius: 4px; border: 1px solid; font-size: 12px; }
.tree-colors .form-hint { margin-left: 0; line-height: 1.6; }
.initpw-box { display: flex; flex-direction: column; gap: 6px; width: 100%; }
.initpw-box .form-hint { margin-left: 0; line-height: 1.6; }
.initpw-row { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
.surname-locked { color: #909399; font-size: 14px; user-select: none; }
.totem-preview { width: 96px; height: 96px; object-fit: contain; border: 1px solid #dcdfe6; border-radius: 4px; margin: 0 8px; vertical-align: middle; }.section { margin-bottom: 16px; }
.ancestor-tip { margin-bottom: 12px; }
.actions { margin-top: 4px; margin-bottom: 16px; }
.role-legend { margin-bottom: 16px; }
.legend-grid { display: flex; flex-wrap: wrap; gap: 8px 20px; }
.legend-item { display: flex; align-items: center; gap: 6px; font-size: 13px; color: #666; }
.role-tag { display: inline-block; padding: 2px 8px; border-radius: 4px; font-size: 12px; color: #fff; }
.role-visitor { background: #909399; }
.role-member { background: #a8a8a8; }
.role-elder { background: #e6a23c; }
.role-elder-branch { background: #d48806; }
.role-finance { background: #13a8a8; }
.role-chief { background: #409eff; }
.role-super { background: #f56c6c; }
.toolbar { margin-bottom: 12px; }
.branch-tip { color: #666; font-size: 13px; }
.table-responsive { width: 100%; }
.license-alert { margin-bottom: 12px; }
.license-section { display: flex; flex-direction: column; gap: 12px; }
.license-field { display: flex; align-items: center; gap: 8px; }
.license-label { min-width: 100px; font-size: 13px; color: #666; }
@media (max-width: 767px) { .settings-page { max-width: 100%; } .settings-form { max-width: 100%; } }
.pw-tip { font-size: 12px; color: #909399; line-height: 1.5; margin-top: 4px; }
.privacy-switches { display: flex; flex-direction: column; gap: 10px; margin-bottom: 14px; }
.ps-item { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; font-size: 13px; color: #606266; }
.ps-label { font-weight: 600; }
.ps-hint { color: #909399; font-size: 12px; }
.entry-buttons { display: flex; flex-wrap: wrap; gap: 12px; margin: 4px 0 16px; }
.privacy-table { margin-bottom: 8px; }
.privacy-table :deep(.el-table__cell) { padding: 4px 0; }
.pw-for { font-size: 13px; color: #606266; margin-bottom: 8px; }
.pw-show { font-size: 26px; letter-spacing: 4px; font-weight: 700; text-align: center; padding: 12px; background: #f5f7fa; border-radius: 6px; font-family: ui-monospace, Menlo, Consolas, monospace; user-select: all; }
</style>

<style>
/* 用户权限 / 隐私与权限 弹窗：手机端适配（弹窗以 append-to-body 挂到 body，需非 scoped） */
.users-dlg, .privacy-dlg { max-width: 96vw; }
.users-dlg .el-dialog__body, .privacy-dlg .el-dialog__body { max-height: 76vh; overflow: auto; }

/* 隐私弹窗：全公开总开关（醒目卡片 + 打开后警示） */
.public-all-box { border: 1px solid #e4e7ed; border-radius: 8px; padding: 12px 14px; margin-bottom: 14px; background: #f8f9fb; }
.public-all-box.is-on { border-color: #f56c6c; background: #fef0f0; }
.pa-head { display: flex; align-items: center; gap: 10px; flex-wrap: wrap; }
.pa-title { font-size: 16px; font-weight: 700; color: #303133; }
.pa-warn { margin-top: 10px; font-size: 13px; line-height: 1.7; color: #c45656; background: #fff; border-left: 3px solid #f56c6c; padding: 8px 10px; border-radius: 4px; }
.pa-hint { margin-top: 8px; font-size: 12px; line-height: 1.6; color: #909399; }
.ps-off { color: #f56c6c; font-size: 12px; }
.matrix-off-tip { margin-bottom: 8px; }
.privacy-dlg .privacy-table .row-matrix-off { opacity: .45; }

@media (max-width: 767px) {
  .users-dlg, .privacy-dlg { width: 96vw !important; }
  .users-dlg .el-dialog__body, .privacy-dlg .el-dialog__body { max-height: 80vh; }
  .privacy-dlg .el-table { font-size: 12px; }
  .privacy-dlg .el-table .cell { padding: 0 3px; }
}

.collect-tip { margin-bottom: 14px; }
.collect-tip-body { font-size: 12px; line-height: 1.8; color: #5c554a; }
.collect-base-tip { margin-bottom: 12px; }
/* 双类名提高优先级：压过下面 .settings-form 的 520px 上限（输入框 + 两个按钮要能排一行） */
.settings-form.collect-base-form { max-width: 820px; margin-bottom: 6px; }
/* 提示文字单独占一行、与输入框左对齐（避免 Element Plus 表单项内被挤成窄列） */
.collect-base-form .form-hint { flex: 0 0 100%; margin-left: 0; line-height: 1.6; }
.collect-base-row { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; flex: 0 0 100%; }
.collect-table { margin-top: 4px; }
</style>