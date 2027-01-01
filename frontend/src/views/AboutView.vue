<template>
  <div class="about-page">
    <el-card class="section" shadow="never">
      <el-tabs v-model="activeTab" class="about-tabs">
        <el-tab-pane label="关于我们" name="about">
          <div class="about-content">
            <p>本系统为族谱数字化工具，由业余爱好者利用工作之余独立开发维护。作者并非专职程序员，日常另有正职工作，精力所限，功能迭代与问题响应或有延迟，还望海涵。</p>
            <p>本系统采用纯本地部署，数据全部保存在您自己的服务器上，不做任何云端储存，家族信息由您自主掌控、绝不外传。如需多人协作访问，请自行配置端口映射或内网穿透，将服务开放给有需要的族亲。</p>
            <p>若您在使用中遇到问题或有改进建议，欢迎扫描下方二维码添加作者微信沟通。每一份反馈，都是系统持续完善的动力。</p>
            <p>愿这套小小的工具，能帮您把家族的记忆一代代传承下去。</p>
            <div class="qr-box">
              <img :src="qrImg" alt="作者微信二维码" class="qr-img" />
              <div class="qr-tip">扫码添加作者微信</div>
            </div>
          </div>
        </el-tab-pane>

        <el-tab-pane label="感谢名单" name="thanks">
          <div class="thanks-content">
            <p class="tab-intro">感谢以下通过 GitHub 提交代码或建议的朋友，你们的每一份贡献都让这套小工具变得更好：</p>
            <ul class="contrib-list">
              <li v-for="c in thanks" :key="c.name" class="contrib-item">
                <div class="contrib-head">
                  <a v-if="c.github" class="contrib-name" :href="c.github" target="_blank" rel="noopener noreferrer">{{ c.name }}</a>
                  <span v-else class="contrib-name">{{ c.name }}</span>
                  <span v-if="c.tag" class="contrib-tag">{{ c.tag }}</span>
                </div>
                <ul v-if="c.works && c.works.length" class="contrib-works">
                  <li v-for="(w, i) in c.works" :key="i">{{ w }}</li>
                </ul>
              </li>
            </ul>
            <p class="tab-foot">名单按 GitHub 仓库实际 PR / Issue 整理；如有疏漏，欢迎联系作者补充。</p>
          </div>
        </el-tab-pane>

        <el-tab-pane label="赞助名单" name="sponsors">
          <div class="sponsor-content">
            <p class="tab-intro">感谢每一位支持本项目的人。</p>
            <ul v-if="sponsors.length" class="sponsor-list">
              <li v-for="(s, i) in sponsors" :key="i" class="sponsor-item">
                <span class="sponsor-name">{{ s.name }}</span>
                <span v-if="sponsorMeta(s)" class="sponsor-note">{{ sponsorMeta(s) }}</span>
              </li>
            </ul>
            <div v-else class="sponsor-empty">暂无赞助名单，待补充</div>
          </div>
        </el-tab-pane>
      </el-tabs>
    </el-card>
  </div>
</template>

<script setup>
import { ref, onMounted } from 'vue'
import api from '../api'
import qrImg from '../assets/wechat-qr.png'
import { localDayString, readSponsorsDay, saveSponsorsDay, readLastSponsorsPayload } from '../utils/sponsorsDailyCache'

const activeTab = ref('about')

// ===== 感谢名单（以 GitHub 仓库 chunlong-li/zupu 的实际 PR / Issue 为准，勿编造未贡献过的人）=====
// 以下为离线兜底名单；在线名单在更新网关管理后台维护（/admin → 赞助名单）。
// 追加新贡献者：照下面 { name, github, tag, works[] } 复制一条即可；
// works 写「PR/Issue 编号 + 实际内容摘要」，链接用 https://github.com/<用户名>。
const THANKS = [
  {
    name: 'MuLiao-CPU',
    github: 'https://github.com/MuLiao-CPU',
    tag: 'PR #5、#7 ~ #16',
    works: [
      'PR #5、#7：多配偶 / 入赘 / 过继 / 配偶关联修复；世系图筛选（五服 / 九族 / 称谓）与关系页完善',
      'PR #8：配偶关联与关系页（一人两 ID 读时归一、夫妻双向互链、房支迁移修复）',
      'PR #9 ~ #16：谱书显示修复（垂珠防环 / 配偶名稱 / 谱例用字）、世系筛选、看板已故设置与成员筛选、子女长幼排序、视图性能与搜索、传代树修复、同名房支合并等',
    ],
  },
  {
    name: 'keke2046',
    github: 'https://github.com/keke2046',
    tag: 'PR #1、#6',
    works: [
      'PR #1：生卒时辰 / 农历公历显示口径 / 配偶生平条目化 / 行传寿数与配偶葬地',
      'PR #6：墓地地图与葬地地名前端补丁参考实现',
    ],
  },
  {
    name: '729ys89brd-dotcom',
    github: 'https://github.com/729ys89brd-dotcom',
    tag: 'Issue #2、#3',
    works: [
      '功能建议：世系图选中人物后按方位直接添加亲属（父 / 兄妹 / 配偶 / 子女）',
    ],
  },
]

// ===== 赞助名单（离线兜底）=====
// 以下仅为读不到更新网关时的兜底；日常在网关管理后台「赞助名单」里增删改即可。
// 格式：{ name: '张三', amount: '¥100', date: '2027-01-01', note: '留言' }
// 也可只写 { name: '张三', note: '¥100 · 2027-01-01' }；name 必填，其余可留空。
// 名单为空时页面显示「暂无赞助名单，待补充」。
const SPONSORS = [
  { name: '*穹', note: '¥5.00 · 2026-12-31' },
  { name: '星光', note: '¥6.66 · 2026-11-01' },
  { name: '朱怀毅', note: '¥88.88 · 2026-12-22' },
  { name: '木易海龍', note: '¥2.00 · 2026-12-20' }
]

// ===== 名单来源 =====
// 优先从本机后端 GET /api/about/sponsors 读取（后端再去更新网关取，免 CORS/证书问题），
// 名单由更新网关管理后台「赞助名单」维护；后端把最近一次成功名单存进数据库，按服务器本地
// 日期「一天只去网关拉一次」，同一个系统下多人/多浏览器共享这份缓存。
// 网关不可达 / 离线部署时：后端返回库里最近一次成功名单（stale=true）；库里也没有才 source=none，
// 页面回落 localStorage 里最近一次成功名单（sponsors_last_payload），再没有才用下面的内置静态名单。
// 前端仍保留「每个浏览器当天只请求一次」：见下方 loadAboutLists + utils/sponsorsDailyCache.js。
const sponsors = ref(SPONSORS)
const thanks = ref(THANKS)

function sponsorMeta(s) {
  return [s.amount, s.date, s.note].map(v => String(v || '').trim()).filter(Boolean).join(' · ')
}

function normalizeSponsors(list) {
  return (Array.isArray(list) ? list : [])
    .filter(s => s && String(s.name || '').trim())
    .map(s => ({
      name: String(s.name).trim(),
      amount: s.amount || '',
      date: s.date || '',
      note: s.note || '',
    }))
}

function normalizeThanks(list) {
  return (Array.isArray(list) ? list : [])
    .filter(c => c && String(c.name || '').trim())
    .map(c => ({
      name: String(c.name).trim(),
      github: /^https?:\/\//i.test(String(c.github || '')) ? c.github : '',
      tag: c.tag || '',
      works: Array.isArray(c.works) ? c.works.map(w => String(w || '').trim()).filter(Boolean) : [],
    }))
}

// 把接口响应整理成「可缓存 / 可渲染」的名单对象；不是网关数据（fallback / 异常）返回 null
function gatewayPayload(data) {
  if (!data || data.source !== 'gateway') return null
  if (!data.has_sponsors && !data.has_thanks) return null
  return {
    source: 'gateway',
    has_sponsors: !!data.has_sponsors,
    has_thanks: !!data.has_thanks,
    sponsors: normalizeSponsors(data.sponsors),
    thanks: normalizeThanks(data.thanks),
    updated_at: data.updated_at || '',
    // 后端会带最近一次成功拉取时间（跨天失败时是旧时间）；旧版后端没有该字段时用当前时间
    fetched_at: data.fetched_at || new Date().toISOString(),
  }
}

function applyAboutLists(payload) {
  if (!payload) return
  if (payload.has_sponsors) sponsors.value = normalizeSponsors(payload.sponsors)
  if (payload.has_thanks) thanks.value = normalizeThanks(payload.thanks)
}

// 打开「关于我们」时读名单（每个浏览器每天只请求一次，省请求；真正的「一天只打一次网关」
// 由后端按数据库里的日期保证，同一个系统的多人/多浏览器共享）：
//   · 当天已经拉过（localStorage.sponsors_fetched_day === 今天）→ 直接用当天缓存，**不再请求**；
//   · 当天第一次 → 先显示内置静态名单（ref 初值），再请求 GET /api/about/sponsors（不带 refresh=1）：
//       后端当天已拉过 → 直接返回库里的（含 stale=true 的旧名单）；
//       成功 → 存当天名单 + 渲染；没有可用名单（none / 离线 / 旧版后端）→ 也记一天，
//       优先显示 localStorage 里「最近一次成功」的名单，没有才保持内置静态名单。
// 感谢名单与赞助名单同接口同源，跟着这次「一天一次」一起更新（页面结构 / 兜底不变）。
async function loadAboutLists() {
  const today = localDayString()
  const { attempted, payload } = readSponsorsDay(localStorage, today)
  if (attempted) {
    applyAboutLists(payload) // 当天失败时 payload 为 null → 保持内置静态名单
    return
  }
  try {
    const { data } = await api.get('/about/sponsors', { timeout: 6000 })
    const fresh = gatewayPayload(data) // 不是 gateway 数据（none / fallback）→ null
    saveSponsorsDay(localStorage, fresh, today)
    // 后端返回网关名单（含 stale=true 的最近一次成功名单）就用它；否则回退到本机最近一次成功名单
    applyAboutLists(fresh || readLastSponsorsPayload(localStorage))
  } catch (e) {
    // 读取失败（离线 / 网关不可达 / 旧版后端无此接口）：当天不再重试；
    // 优先显示「最近一次成功」的名单，没有才退回内置静态名单
    saveSponsorsDay(localStorage, null, today)
    applyAboutLists(readLastSponsorsPayload(localStorage))
  }
}

onMounted(loadAboutLists)
</script>

<style scoped>
.about-page {
  max-width: 720px;
  margin: 0 auto;
  padding: 20px;
}
.about-content p {
  line-height: 1.9;
  color: #4a3f2f;
  font-size: 15px;
  margin: 0 0 14px;
  text-align: justify;
}
.qr-box {
  text-align: center;
  margin-top: 24px;
}
.qr-img {
  width: 200px;
  height: auto;
  border: 1px solid #eee;
  border-radius: 8px;
}
.qr-tip {
  margin-top: 10px;
  color: #8a7a5f;
  font-size: 13px;
}

/* ===== TAG 切换 ===== */
.about-tabs :deep(.el-tabs__header) {
  margin-bottom: 18px;
}
.about-tabs :deep(.el-tabs__item) {
  font-size: 15px;
}

/* ===== 感谢名单 ===== */
.tab-intro {
  line-height: 1.8;
  color: #4a3f2f;
  font-size: 14px;
  margin: 0 0 16px;
}
.contrib-list {
  list-style: none;
  margin: 0;
  padding: 0;
}
.contrib-item {
  padding: 12px 14px;
  margin-bottom: 12px;
  border: 1px solid #eee6d7;
  border-radius: 8px;
  background: #fdfaf4;
}
.contrib-head {
  display: flex;
  flex-wrap: wrap;
  align-items: baseline;
  gap: 6px 10px;
  margin-bottom: 6px;
}
.contrib-name {
  font-size: 15px;
  font-weight: 600;
  color: #8c5a3c;
  text-decoration: none;
  word-break: break-all;
}
.contrib-name:hover {
  text-decoration: underline;
}
.contrib-tag {
  font-size: 12px;
  color: #8a7a5f;
  background: #f2ead9;
  border-radius: 10px;
  padding: 1px 8px;
  white-space: nowrap;
}
.contrib-works {
  margin: 0;
  padding-left: 18px;
  color: #5a4f3f;
  font-size: 13px;
  line-height: 1.8;
}
.contrib-works li {
  word-break: break-word;
}
.tab-foot {
  margin-top: 14px;
  color: #8a7a5f;
  font-size: 12px;
  line-height: 1.7;
}

/* ===== 赞助名单 ===== */
.sponsor-list {
  list-style: none;
  margin: 0;
  padding: 0;
}
.sponsor-item {
  display: flex;
  flex-wrap: wrap;
  align-items: baseline;
  gap: 4px 12px;
  padding: 10px 14px;
  margin-bottom: 8px;
  border: 1px solid #eee6d7;
  border-radius: 8px;
  background: #fdfaf4;
  font-size: 14px;
  color: #4a3f2f;
  word-break: break-word;
}
.sponsor-name {
  font-weight: 600;
  color: #8c5a3c;
}
.sponsor-note {
  color: #8a7a5f;
  font-size: 13px;
}
.sponsor-empty {
  padding: 28px 16px;
  text-align: center;
  color: #a3927c;
  font-size: 14px;
  border: 1px dashed #e5dac6;
  border-radius: 8px;
  background: #fdfaf4;
}

/* 移动端：收窄边距、标签可横向滚动，长用户名/留言自动换行不溢出 */
@media (max-width: 560px) {
  .about-page {
    padding: 12px;
  }
  .about-content p {
    font-size: 14px;
  }
  .about-tabs :deep(.el-tabs__item) {
    font-size: 14px;
    padding-left: 10px;
    padding-right: 10px;
  }
  .contrib-item,
  .sponsor-item {
    padding: 10px;
  }
  .contrib-works {
    padding-left: 14px;
  }
  .qr-img {
    width: 170px;
  }
}
</style>
