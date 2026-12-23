import { createApp } from 'vue'
import ElementPlus from 'element-plus'
import zhCn from 'element-plus/es/locale/lang/zh-cn'
import 'element-plus/dist/index.css'
import App from './App.vue'
import router from './router'
import api from './api'
import { loadDateDisplaySetting } from './utils/dateDisplay'
import './style.css'

const app = createApp(App)
// 组件内置文案（分页「Total/Go to」、表格「暂无数据」、日期面板等）一律用中文
app.use(ElementPlus, { locale: zhCn })
app.use(router)

// 本机（127.0.0.1）免登录：无 token 时先向后端确认身份 —— 后端对 loopback 请求会返回「族员」访客身份，
// 拿到即按正常登录后的方式写入本地（角色=族员，看不到也无权用管理/AI 功能）；非本机请求会 401，保持未登录走正常登录流程。
async function bootLocalGuest() {
  if (localStorage.getItem('token')) return                 // 已有 token（正常登录）→ 不动
  if (localStorage.getItem('local_guest') === '1') return    // 已是本机访客 → 不重复请求
  try {
    const { data } = await api.get('/auth/check')
    if (data && data.user) {
      localStorage.setItem('user', JSON.stringify(data.user))
      if (data.role_aliases) localStorage.setItem('role_aliases', JSON.stringify(data.role_aliases))
      if (data.local_guest) localStorage.setItem('local_guest', '1')
    }
  } catch (e) { /* 非本机：忽略，路由守卫会引导到登录页 */ }
}

// 「农历显示」开关是全局显示口径：首屏渲染前先读一次，避免列表/详情先按默认口径闪一下
bootLocalGuest().then(loadDateDisplaySetting).finally(() => app.mount('#app'))
