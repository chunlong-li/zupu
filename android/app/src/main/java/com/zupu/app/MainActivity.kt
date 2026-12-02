package com.zupu.app

import android.annotation.SuppressLint
import android.content.Intent
import android.content.pm.ActivityInfo
import android.graphics.Bitmap
import android.os.Bundle
import android.os.Handler
import android.os.Looper
import android.view.KeyEvent
import android.view.View
import android.util.Log
import android.webkit.WebChromeClient
import android.webkit.WebResourceRequest
import android.webkit.WebResourceResponse
import android.webkit.WebSettings
import android.webkit.WebView
import android.webkit.WebViewClient
import android.widget.Toast
import androidx.appcompat.app.AlertDialog
import androidx.appcompat.app.AppCompatActivity
import com.zupu.app.databinding.ActivityMainBinding

class MainActivity : AppCompatActivity() {

    private lateinit var b: ActivityMainBinding

    companion object {
        private const val TAG_KB = "ZupuKb"

        /**
         * 知识库页面探测（evaluateJavascript），返回 login / ok / wait：
         *   login → 知识库自己的登录页（.kb-login + 密码框，App.vue 里 !me 时渲染）
         *   ok    → 已登录（.kb-actions / .kb-avatar 都带 v-if="me"）
         * 知识库是 hash 路由，登录页 URL 里没有 /login，只能看 DOM。
         */
        private const val KB_PAGE_PROBE = """(function(){try{
  if(!document.body) return 'wait';
  if(document.querySelector('.kb-login')||document.querySelector('input[type=password]')) return 'login';
  if(document.querySelector('.kb-actions')||document.querySelector('.kb-avatar')) return 'ok';
  var t=(document.body.innerText||'');
  if(t.length>120) return 'ok';
  return 'wait';
}catch(e){return 'wait'}})()"""
    }

    /** 已生效的被控端同步配置（host|pin），用于判断设置是否变化 */
    private var appliedRemoteKey = ""

    /** 同步脚本（assets/zupu-sync.js）缓存，每个进程只读一次 */
    private var syncJs: String? = null
    private var injected = false
    private val ui = Handler(Looper.getMainLooper())

    private val tokenWatch = object : Runnable {
        override fun run() {
            if (!isFinishing && this@MainActivity::b.isInitialized) {
                b.webView.evaluateJavascript(
                    "(function(){try{return localStorage.getItem('token')||''}catch(e){return ''}})()"
                ) { v ->
                    val t = (v ?: "").trim('"')
                    // 被控模式：身份由电脑注入，手机自己不需要 token
                    if (!Prefs.remoteOn(this@MainActivity) &&
                        t.isBlank() && Prefs.token(this@MainActivity).isNotBlank()) backToLogin()
                }
                ui.postDelayed(this, 1500)
            }
        }
    }

    @SuppressLint("SetJavaScriptEnabled")
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        b = ActivityMainBinding.inflate(layoutInflater)
        setContentView(b.root)

        val base = Prefs.address(this)
        // 被控模式用电脑地址，不要求填过服务器地址
        if (base.isBlank() && !(Prefs.remoteOn(this) && Prefs.remoteHost(this).isNotBlank())) {
            backToLogin(); return
        }

        // ☰ 打开原生抽屉（不再借网页菜单）
        b.btnMenu.setOnClickListener { b.drawer.openDrawer(androidx.core.view.GravityCompat.START) }
        setupDrawer()
        b.tvAvatar.setOnClickListener { clickWeb(".user-avatar", "网页资料弹窗暂不可用") }
        b.tvBranch.setOnClickListener { pickBranch() }
        b.btnLogout.setOnClickListener { confirmLogout() }
        // 长按家族名 = 检查 App 更新（隐藏入口，不占界面）
        // 长按家族名 → 检查「测试版」通道
        b.tvTitle.setOnLongClickListener {
            AppUpdate.check(stableOnly = false) { info, err ->
                runOnUiThread {
                    if (info != null) AppUpdate.prompt(this, info)
                    else toast("检查更新失败：" + (err ?: "清单为空"))
                }
            }
            true
        }

        setupWebView(base)
        loadEntry(base)
        // 上次更新下载的安装包若已安装完成 → 顺手删掉，不留垃圾
        AppUpdate.cleanup(this)
    }


    /** 把同步脚本注入网页（仅在被控端同步开启时） */
    private fun injectSyncScript(view: WebView) {
        if (remoteKey().isEmpty()) return
        if (syncJs == null) {
            syncJs = runCatching {
                assets.open("zupu-sync.js").bufferedReader().use { it.readText() }
            }.getOrNull()
        }
        syncJs?.let { runCatching { view.evaluateJavascript(it, null) } }
    }

    /** 当前同步配置的标识；空串表示未开启 */
    private fun remoteKey(): String {
        val host = Prefs.remoteHost(this)
        if (!Prefs.remoteOn(this) || host.isBlank()) return ""
        return host + "|" + Prefs.remotePin(this)
    }

    /**
     * 加载入口页。
     * 开启「被控端同步」时，在地址后面带上 zupu-remote / pin 参数，
     * 网页里的桥接脚本会自动连上电脑，并把本机操作同步过去；同时转横屏。
     */
    /** "1.2.3.4" / "1.2.3.4:47810" / "http://1.2.3.4:47810/" → (host, port) */
    private fun parseHostPort(raw: String): Pair<String, Int> {
        var s = raw.trim()
        s = s.removePrefix("http://").removePrefix("https://").removePrefix("ws://").removePrefix("wss://")
        s = s.substringBefore('/')
        var host = s
        var port = 47810
        val idx = s.lastIndexOf(':')
        if (idx > 0) {
            host = s.substring(0, idx)
            port = s.substring(idx + 1).toIntOrNull() ?: 47810
        }
        return Pair(host.trim(), port)
    }

    private fun loadEntry(base: String) {
        val key = remoteKey()
        appliedRemoteKey = key
        if (key.isNotEmpty()) {
            val host = Prefs.remoteHost(this)
            val pin = Prefs.remotePin(this)
            requestedOrientation = ActivityInfo.SCREEN_ORIENTATION_SENSOR_LANDSCAPE
            // 电脑本身就是服务器：页面和数据都直接从电脑取，使用电脑的登录态，无需在手机上登录
            val ep = parseHostPort(host)
            val pcBase = "http://" + ep.first + ":" + ep.second + "/"
            val q = "?zupu-remote=" + android.net.Uri.encode(ep.first + ":" + ep.second) +
                    "&pin=" + android.net.Uri.encode(pin)
            b.webView.loadUrl(pcBase + q)
            toast("已连接电脑：手机上的操作会同步过去")
        } else {
            requestedOrientation = ActivityInfo.SCREEN_ORIENTATION_UNSPECIFIED
            b.webView.loadUrl(base)
        }
    }

    /** 是否管理角色（决定「系统设置」里的项是否可见） */
    private fun isAdminRole(): Boolean {
        val r = Prefs.roleName(this)
        return r.contains("超级管理员") || r.contains("理事长") || r.contains("管理员")
    }

    /** 当前是否已登录（被控模式没有 token，但身份由电脑带过来，算已登录） */
    private fun isLoggedIn(): Boolean = Prefs.token(this).isNotBlank() || Prefs.remoteOn(this)

    /** 拉菜单用的服务器地址：普通模式=填的服务器；被控模式=电脑地址 */
    private fun menuBase(): String {
        val addr = Prefs.address(this)
        if (addr.isNotBlank()) return addr
        if (!Prefs.remoteOn(this)) return ""
        val ep = parseHostPort(Prefs.remoteHost(this))
        return if (ep.first.isBlank()) "" else "http://${ep.first}:${ep.second}"
    }

    /**
     * 抽屉：
     * 1) 先用内置静态菜单（res/menu/drawer_menu.xml）立刻上图，不等待网络；
     * 2) 再后台请求 {serverBase}/api/menu，拿到 sections 就整体替换；
     * 3) 接口超时/失败 / menu==null → 保持静态菜单（旧服务器也能用），全程不弹窗、不卡首屏。
     */
    private fun setupDrawer() {
        // 分组标题的点击交给 ExpandableListView 自己展开/收起；只有「没有子项的单条」才在这里处理
        b.nav.setOnGroupClickListener { _, _, groupPos, _ ->
            val adapter = b.nav.expandableListAdapter as? DrawerAdapter
                ?: return@setOnGroupClickListener false
            if (adapter.getChildrenCount(groupPos) > 0) return@setOnGroupClickListener false
            b.drawer.closeDrawers()
            val g = adapter.getGroup(groupPos)
            when {
                g.tag == DrawerItem.TAG_APP_SETTINGS ->
                    startActivity(Intent(this, AppSettingsActivity::class.java))
                g.route != null -> navigate(g.route)
            }
            true
        }
        b.nav.setOnChildClickListener { _, _, g, c, _ ->
            val adapter = b.nav.expandableListAdapter as? DrawerAdapter
                ?: return@setOnChildClickListener false
            b.drawer.closeDrawers()
            val item = adapter.getChild(g, c)
            when (item.tag) {
                DrawerItem.TAG_APP_SETTINGS ->
                    startActivity(Intent(this, AppSettingsActivity::class.java))
                else -> item.route?.let { navigate(it) }
            }
            true
        }

        // 首屏先用静态回落菜单；请求在后台跑（最多 4 秒），失败就一直是它
        showDrawer(MenuConfig.visible(DrawerAdapter.fromXml(this), isLoggedIn(), isAdminRole()))
        loadServerMenu()
    }

    /** 把一套菜单挂到抽屉上，最后追加固定的「⚙️ App 设置」 */
    private fun showDrawer(groups: List<DrawerGroup>) {
        val adapter = DrawerAdapter(this, groups + MenuConfig.appSettingsEntry())
        b.nav.setAdapter(adapter)
        // 默认展开第一个分组（「常用」；服务器菜单的第一项可能是单条，那就没有可展开的子项）
        if (adapter.groupCount > 0 && adapter.getChildrenCount(0) > 0) b.nav.expandGroup(0)
    }

    /** 后台拉服务器菜单文件；拿不到（超时/旧服务器/menu==null）→ 保留静态菜单 */
    private fun loadServerMenu() {
        val base = menuBase()
        if (base.isEmpty()) return
        val token = Prefs.token(this)
        val loggedIn = isLoggedIn()
        val chief = isAdminRole()
        Thread {
            val sections = MenuConfig.fetch(base, token) ?: return@Thread
            val groups = MenuConfig.visible(sections, loggedIn, chief)
            runOnUiThread {
                if (isFinishing || isDestroyed) return@runOnUiThread
                // 文件里有的项全被权限过滤时按文件执行（抽屉里至少还有固定的「App 设置」）；
                // 只有接口失败 / menu==null 才回落静态菜单
                showDrawer(groups)
            }
        }.start()
    }

    /** 打开网页的某个路由：数据项自带 route，不再按 R.id 查表 */
    private fun navigate(route: String) {
        val r = route.trim()
        if (r.isEmpty()) return
        // 服务器菜单里若写了绝对地址，直接打开
        if (r.startsWith("http://") || r.startsWith("https://")) {
            b.webView.loadUrl(r)
            return
        }
        val path = if (r.startsWith("/")) r else "/$r"
        val base = Prefs.address(this).ifBlank { menuBase() }
        // 知识库：顶层打开 + 带「当前有效」的族谱 token 做 SSO（详见 openKnowledge）
        if (path.startsWith("/knowledge")) {
            openKnowledge(base)
            return
        }
        // 首选：网页若暴露了 router（后续版本），直接 push，不重载
        val jsRoute = path.replace("\\", "\\\\").replace("'", "\\'")
        val js = """
            (function(){try{
              if(window.__zupuRouter){window.__zupuRouter.push('ROUTE');return 'ok'}
              return 'no'
            }catch(e){return 'no'}})()
        """.trimIndent().replace("ROUTE", jsRoute)
        b.webView.evaluateJavascript(js) { res ->
            if (!(res ?: "").contains("ok")) {
                // 兜底：history 模式直接加载完整 URL
                b.webView.loadUrl(base + path)
            }
        }
    }

    // ===== 家族知识库（SSO）=====
    //
    // 链路：App → {base}/knowledge/?token=<族谱 users.token> → 族谱反代（kbproxy.go:151-173）校 users.token
    //      → 命中后注入短时 JWT（X-KB-Auth）并落 kb_token Cookie（Path=/knowledge）→ 知识库前端据此认人。
    //
    // 这一环反复出问题，根因有四个，本版一次兜住：
    // 1) token 有两份（Prefs.token / localStorage.token），谁新谁旧不固定；
    // 2) 族谱「一人一 token」：任何一次登录都 UPDATE users.token，PC 登录就把手机顶掉，旧 token 立刻作废；
    // 3) 知识库未认证**不一定回 401**：反代判定失败才是 401 JSON；而 mode=local（透明反代 / 知识库独立账号）时
    //    主文档是 200 + 它自己的登录页 —— 1.0.5.1127.2 只认 401，这种页面就被静默放过去了；
    // 4) 更隐蔽：mode=local 时把族谱 token 拼成 ?token= 传进去，知识库前端会把它当自己的 kb_token 存进
    //    localStorage（knowledge/frontend/src/api.js 的 initToken 里 ?token= 优先），
    //    于是用户手动登录好的知识库会话被覆盖成无效 token —— 下次打开又回登录页。
    //
    // 本版策略：
    // a) 打开前先用只读接口 GET /api/auth/check 逐个校验候选 token（服务端只做 SELECT，不会顶掉当前登录），
    //    只拿真正有效的那份拼 ?token=；全部无效 → 明确提示 + 回原生登录，绝不把知识库登录页甩给用户；
    // b) 再用 GET /api/kb/status 看实例模式：mode=local（独立账号）→ **不带 token** 打开 + 说明这是实例配置问题；
    // c) 打开后探测页面：出现知识库登录表单（.kb-login / input[type=password]）→ 按认证失败处理。

    /** 本次打开知识库的上下文：地址 / 已校验过的 token / 是否族谱 SSO / 知识库自报模式 */
    private data class KbPlan(
        val base: String,
        val token: String,
        val sso: Boolean,     // true=族谱反代注入身份；false=知识库独立账号
        val kbMode: String    // 知识库自报：integrated / standalone / 空
    )

    private var kbPlan: KbPlan? = null
    private var kbBusy = false            // 正在校验/探测，防连点
    private var kbReloads = 0             // 主文档 401 后最多再校验重开一次
    private var kbLoginHandled = false    // 同一页面只处理一次「知识库登录页」
    private var kbStandaloneNoticed = false
    private var kbWatchGen = 0            // 页面探测代数：换页即作废上一轮

    /** Activity 还活着吗：后台线程回来时先问一句，别对已结束的页面弹窗 */
    private fun alive(): Boolean = this::b.isInitialized && !isFinishing && !isDestroyed

    /** 打开知识库：先校验 token 与实例模式，再决定怎么加载（不再拿空/过期 token 硬开） */
    private fun openKnowledge(baseArg: String? = null) {
        if (kbBusy) return
        val base = (baseArg ?: Prefs.address(this).ifBlank { menuBase() }).trim().trimEnd('/')
        if (base.isBlank()) { toast("还没填服务器地址"); return }
        kbBusy = true
        readWebToken { web ->
            // 网页登录过 → localStorage 那份最新；原生登录过 → Prefs 那份最新。不猜，两份都校验。
            pickValidToken(base, listOf(web, Prefs.token(this))) { tok ->
                kbBusy = false
                if (!alive()) return@pickValidToken
                if (tok.isBlank()) {
                    Log.w(TAG_KB, "知识库：候选 token 全部失效，回原生登录")
                    toast("登录已失效（可能在其他设备登录过），请重新登录")
                    backToLogin()
                } else {
                    prepareKnowledge(base, tok)
                }
            }
        }
    }

    /** 后台按顺序校验候选 token，回调第一个有效的；都无效给空串（UNKNOWN 当作「校验不了，先按它试」） */
    private fun pickValidToken(base: String, candidates: List<String>, cb: (String) -> Unit) {
        Thread {
            var valid = ""
            var unknown = ""
            for (t in candidates.filter { it.isNotBlank() }.distinct()) {
                when (Net.verifyToken(base, t)) {
                    Net.TokenState.VALID -> { valid = t; break }
                    Net.TokenState.UNKNOWN -> if (unknown.isEmpty()) unknown = t
                    Net.TokenState.INVALID -> {}
                }
            }
            val picked = valid.ifEmpty { unknown }
            runOnUiThread { cb(picked) }
        }.start()
    }

    /** token 已校验通过：确认实例知识库模式，再决定怎么加载 */
    private fun prepareKnowledge(base: String, token: String) {
        // 网页那份可能才是最新的：写回 Prefs，别让「/api/branches」等原生请求继续拿旧 token
        if (token != Prefs.token(this)) Prefs.setToken(this, token)
        kbBusy = true
        Thread {
            val st = Net.kbStatus(base, token)
            runOnUiThread {
                kbBusy = false
                if (!alive()) return@runOnUiThread
                if (st != null && !st.enabled) {
                    toast("这台服务器没有启用「家族知识库」")
                    return@runOnUiThread
                }
                if (st != null && !st.online) {
                    toast("知识库服务器不在线，请稍后再试")
                    return@runOnUiThread
                }
                val sso = st?.sso ?: true   // 拿不到状态（老服务器 / 无 kb 权限）按 SSO 老行为处理
                kbReloads = 0
                kbPlan = KbPlan(base, token, sso, st?.kbMode.orEmpty())
                if (sso) loadKnowledge(base, token)
                else noticeKbStandalone(base, st?.kbMode.orEmpty())
            }
        }.start()
    }

    /**
     * 实例是「知识库独立账号」（族谱反代透明转发，不注入身份）：
     * 不能把族谱 token 塞给它（会覆盖知识库自己的 kb_token），只说明清楚再打开它自己的登录页。
     * 这是服务器配置问题，App 不硬绕。
     */
    private fun noticeKbStandalone(base: String, kbMode: String) {
        if (!alive()) return
        val openIt = {
            val p = kbPlan
            if (p != null) loadKnowledge(p.base, "")   // 不带 token：独立账号的知识库用自带账号
        }
        if (kbStandaloneNoticed) { openIt(); return }
        kbStandaloneNoticed = true
        AlertDialog.Builder(this)
            .setTitle("知识库是独立账号")
            .setMessage(
                "这台服务器的知识库没有启用族谱单点登录（/api/kb/status 返回 mode=local" +
                    (if (kbMode.isNotBlank()) "，知识库自报 mode=$kbMode" else "") +
                    "），族谱登录不会自动带到知识库，需要单独用知识库账号登录。\n\n" +
                    "若这是你自己的服务器：知识库容器设 KB_LOGIN_MODE=integrated；族谱容器设 " +
                    "FAMILY_TREE_KB_URL、FAMILY_TREE_KB_SSO_SECRET（与知识库 KB_SSO_SECRET 一致）、" +
                    "FAMILY_TREE_KB_LOGIN_MODE=zupu，让 GET /api/kb/status 返回 mode=zupu 即可免二次登录。"
            )
            .setPositiveButton("打开知识库登录页") { _, _ -> openIt() }
            .setNegativeButton("返回", null)
            .show()
    }

    /** 族谱 token 有效、知识库却仍要登录：说明服务器 SSO 没生效，给出明确原因，不硬绕 */
    private fun showKbSsoBroken(plan: KbPlan) {
        if (!alive()) return
        AlertDialog.Builder(this)
            .setTitle("知识库没认到族谱登录")
            .setMessage(
                "族谱登录是有效的，但知识库还是显示了它自己的登录页，说明这台服务器没有把族谱身份传给知识库" +
                    "（反代未注入，或两边 SSO 密钥不一致）。\n\n" +
                    "服务器：" + plan.base + "\n" +
                    "知识库模式：" + plan.kbMode.ifBlank { "未知" } + "\n\n" +
                    "请在服务器上确认 FAMILY_TREE_KB_LOGIN_MODE=zupu（或 auto）、" +
                    "FAMILY_TREE_KB_SSO_SECRET 与知识库 KB_SSO_SECRET 一致，" +
                    "并让 GET /api/kb/status 返回 mode=zupu。\n\n" +
                    "现在可以留在此页用知识库账号登录，或回族谱。"
            )
            .setPositiveButton("留在此页登录") { _, _ -> }
            .setNegativeButton("回族谱") { _, _ ->
                b.webView.loadUrl(Prefs.address(this).ifBlank { plan.base })
            }
            .show()
    }

    /** 读 WebView 里网页端自己用的 token（网页登录就写在这里；取不到给空串） */
    private fun readWebToken(cb: (String) -> Unit) {
        if (!this::b.isInitialized) { cb(""); return }
        runCatching {
            b.webView.evaluateJavascript(
                "(function(){try{return localStorage.getItem('token')||''}catch(e){return ''}})()"
            ) { raw -> cb((raw ?: "").trim().trim('"').trim()) }
        }.onFailure { cb("") }
    }

    /**
     * 顶层加载知识库。
     * 路径必须是 `{base}/knowledge/`（带末尾斜杠、不是 index.html）：
     * 知识库前端用 document.baseURI 算自己的接口前缀（`…/knowledge/api/kb`）；
     * 换成 /knowledge/index.html 会算成 `/knowledge/index.html/api/kb`，
     * 反代把 /knowledge 剥掉后变成 /index.html/api/kb → 拿回来的是 index.html 而不是 JSON，
     * 知识库照样落回未登录界面。
     *
     * token 为空 = 独立账号模式：此时**绝不能**把族谱 token 拼上去（知识库会把它当自己的 kb_token 存下来）。
     */
    private fun loadKnowledge(base: String, token: String) {
        kbLoginHandled = false
        val path = "$base/knowledge/"
        val url = if (token.isBlank()) path
        else path + "?token=" + java.net.URLEncoder.encode(token, "UTF-8")
        Log.i(TAG_KB, "打开知识库：" + path + if (token.isBlank()) "（不带 token）" else "（带族谱 token）")
        b.webView.loadUrl(url)
    }

    /** 清掉 /knowledge 下旧的 kb_token Cookie（只在 SSO 模式用；独立账号下那是用户自己的会话，别动） */
    private fun clearKbCookie(base: String) {
        runCatching {
            android.webkit.CookieManager.getInstance()
                .setCookie("$base/knowledge/", "kb_token=; Path=/knowledge; Max-Age=0")
        }
    }

    /**
     * 页面加载完后探测「知识库是不是在要登录」。
     * 只看 DOM：知识库是 hash 路由（`/knowledge/#/`），URL 里没有 /login，靠 URL 判断不出来。
     *   .kb-login / input[type=password] → 登录页
     *   .kb-actions / .kb-avatar（App.vue 里 v-if="me"）→ 已登录
     * 最多探 8 次（约 6 秒）：SPA 挂载 + /api/kb/me 往返需要一点时间。
     */
    private fun watchKnowledgePage() {
        val gen = ++kbWatchGen
        kbLoginHandled = false
        probeKnowledgePage(gen, 0)
    }

    private fun probeKnowledgePage(gen: Int, attempt: Int) {
        if (gen != kbWatchGen || attempt > 8) return
        ui.postDelayed({
            if (gen != kbWatchGen || isFinishing || !this::b.isInitialized) return@postDelayed
            runCatching {
                b.webView.evaluateJavascript(KB_PAGE_PROBE) { raw ->
                    if (gen != kbWatchGen) return@evaluateJavascript
                    when ((raw ?: "").trim('"')) {
                        "login" -> onKnowledgeLoginPage()
                        "ok" -> {}
                        else -> probeKnowledgePage(gen, attempt + 1)
                    }
                }
            }.onFailure { probeKnowledgePage(gen, attempt + 1) }
        }, if (attempt == 0) 400L else 800L)
    }

    /** 知识库页面出现了它自己的登录表单 */
    private fun onKnowledgeLoginPage() {
        if (kbLoginHandled) return
        kbLoginHandled = true
        val plan = kbPlan ?: return
        // 独立账号：这是它本该有的页面（打开前已经提示过），不拦
        if (!plan.sso) return
        // SSO 模式却要登录：先看 token 是不是刚被别处登录顶掉（校验只读，不会二次顶号）
        Thread {
            val ts = Net.verifyToken(plan.base, plan.token)
            runOnUiThread {
                if (!alive()) return@runOnUiThread
                if (ts == Net.TokenState.INVALID) {
                    Log.w(TAG_KB, "知识库登录页 + token 已失效 → 回原生登录")
                    toast("登录已失效（可能在其他设备登录过），请重新登录")
                    backToLogin()
                } else {
                    Log.w(TAG_KB, "知识库登录页 + token 仍有效 → 服务器 SSO 未生效（kbMode=${plan.kbMode}）")
                    showKbSsoBroken(plan)
                }
            }
        }.start()
    }

    /**
     * 知识库主文档 401 = 族谱反代判定 token 无效（被顶号 / 过期）。
     * 先清旧 Cookie，再重新校验候选 token：有新的有效 token 就换它重开一次，否则提示回登录。
     */
    private fun onKnowledge401() {
        val plan = kbPlan ?: return
        Log.w(TAG_KB, "知识库主文档 401（token 失效）")
        if (Prefs.remoteOn(this)) { reloadRemoteEntry(); return }
        // 独立账号模式的 401 来自知识库自己的接口 / 会话，不抢用户的操作
        if (!plan.sso) return
        clearKbCookie(plan.base)
        if (kbReloads >= 1) {
            toast("登录已失效，请重新登录")
            backToLogin()
            return
        }
        kbReloads++
        readWebToken { web ->
            pickValidToken(plan.base, listOf(web, Prefs.token(this))) { tok ->
                if (!alive()) return@pickValidToken
                if (tok.isBlank()) {
                    toast("登录已失效，请重新登录")
                    backToLogin()
                } else {
                    if (tok != Prefs.token(this)) Prefs.setToken(this, tok)
                    kbPlan = plan.copy(token = tok)
                    loadKnowledge(plan.base, tok)
                }
            }
        }
    }

    private fun clickWeb(selector: String, failMsg: String) {
        b.webView.evaluateJavascript(
            "(function(){var e=document.querySelector('$selector');if(e){e.click();return 'ok'}return 'no'})()"
        ) { r -> if ((r ?: "").contains("no")) toast(failMsg) }
    }

    private fun setupWebView(base: String) {
        val token = Prefs.token(this)
        val userJson = Prefs.userJson(this).ifBlank { "{}" }
        val userName = Prefs.tokenUser(this)

        // 知识库是 iframe + SSO Cookie 联动：不启用 Cookie 会一直「未登录」
        android.webkit.CookieManager.getInstance().apply {
            setAcceptCookie(true)
            setAcceptThirdPartyCookies(b.webView, true)
        }
        b.webView.settings.apply {
            javaScriptEnabled = true
            domStorageEnabled = true
            databaseEnabled = true
            loadWithOverviewMode = true
            useWideViewPort = true
            // 被控同步要连局域网 ws://，页面走 HTTPS 时会被拦成混合内容，这里放行
            mixedContentMode = WebSettings.MIXED_CONTENT_ALWAYS_ALLOW
        }
        b.webView.webChromeClient = object : WebChromeClient() {
            override fun onProgressChanged(view: WebView?, newProgress: Int) {
                b.webProgress.progress = newProgress
                b.webProgress.visibility = if (newProgress >= 100) View.GONE else View.VISIBLE
            }
        }
        b.webView.webViewClient = object : WebViewClient() {
            override fun onPageFinished(view: WebView?, url: String?) {
            view?.let { injectSyncScript(it) }
                super.onPageFinished(view, url)
                // 知识库页面：探一下是不是它自己的登录页（200 也可能是登录页，见 openKnowledge 注释）
                if (url != null && url.contains("/knowledge")) watchKnowledgePage()
                if (!injected && token.isNotBlank()) {
                    injected = true
                    // 每个账号只弹一次「赞助作者」：没看过→清标记让它弹；看过→种标记压掉
                    val uid = Prefs.uid(this@MainActivity)
                    val seen = uid > 0L && Prefs.sponsorSeen(this@MainActivity, uid)
                    val sponsorJs = if (seen) {
                        "localStorage.setItem('zupu_sponsor_shown','1');"
                    } else {
                        "localStorage.removeItem('zupu_sponsor_shown');"
                    }
                    if (uid > 0L) Prefs.setSponsorSeen(this@MainActivity, uid)
                    val js = """
                        (function(){try{
                          localStorage.setItem('token', ${jsStr(token)});
                          localStorage.setItem('user', ${jsStr(userJson)});
                          localStorage.setItem('username', ${jsStr(userName)});
                          ${sponsorJs}
                        }catch(e){}})();
                    """.trimIndent()
                    view?.evaluateJavascript(js, null)
                    view?.postDelayed({ view.reload() }, 200)
                    return
                }
                // 隐藏网页自带顶栏，并把家族名/头像带回原生顶栏
                view?.evaluateJavascript(
                    """
                    (function(){
                      try{
                        if(!document.getElementById('zupu-app-css')){
                          var st=document.createElement('style');
                          st.id='zupu-app-css';
                          st.textContent='.topbar{display:none!important}.body-area{padding-top:0!important}';
                          document.head.appendChild(st);
                        }
                        var logo=document.querySelector('.topbar .logo');
                        var av=document.querySelector('.user-avatar');
                        return JSON.stringify({
                          title: logo?logo.innerText.trim():'',
                          avatar: av?av.innerText.trim():''
                        });
                      }catch(e){return '{}'}
                    })();
                    """.trimIndent()
                ) { raw ->
                    runCatching {
                        val s = (raw ?: "").trim('"').replace("\\\"", "\"")
                        val o = org.json.JSONObject(s)
                        o.optString("title").takeIf { it.isNotBlank() }?.let { b.tvTitle.text = it }
                        o.optString("avatar").takeIf { it.isNotBlank() }?.let { b.tvAvatar.text = it.take(1) }
                    }
                }
                syncBranchLabel()
            }

            /**
             * 知识库主文档 401 = 反代判定 token 失效（它只认 users.token，见 kbproxy.go）。
             * 交给 onKnowledge401 重新校验候选 token 再重开一次，仍不行就回原生登录。
             * 只处理主文档，子资源（assets / api）的 401 交给页面自己。
             */
            override fun onReceivedHttpError(
                view: WebView?,
                request: WebResourceRequest?,
                errorResponse: WebResourceResponse?
            ) {
                super.onReceivedHttpError(view, request, errorResponse)
                if (request?.isForMainFrame != true) return
                if (errorResponse?.statusCode != 401) return
                val u = request.url?.toString() ?: return
                if (!u.contains("/knowledge")) return
                view?.postDelayed({ onKnowledge401() }, 200)
            }

            override fun shouldOverrideUrlLoading(view: WebView?, request: WebResourceRequest?): Boolean {
                val u = request?.url?.toString() ?: return false
                if (u.contains("/login")) {
                  if (Prefs.remoteOn(this@MainActivity)) {
                    // 被控模式：页面出现登录页说明身份没带上 → 重新从电脑入口加载一次
                    ui.post { reloadRemoteEntry() }
                    return true
                  }
                  backToLogin(); return true
                }
                return if (!u.startsWith(base)) {
                    runCatching { startActivity(Intent(Intent.ACTION_VIEW, request!!.url)) }
                    true
                } else false
            }

            override fun onPageStarted(view: WebView?, url: String?, favicon: Bitmap?) {
                super.onPageStarted(view, url, favicon)
                if (url != null && url.contains("/login")) {
                      if (Prefs.remoteOn(this@MainActivity)) { ui.post { reloadRemoteEntry() }; return }
                      backToLogin()
                  }
            }
        }
    }

    // ===== 房支 =====

    /** 被控模式：重新打开电脑入口页（6 秒内最多一次，避免死循环刷新） */
    private var lastRemoteReload = 0L
    private fun reloadRemoteEntry() {
        if (!Prefs.remoteOn(this)) { backToLogin(); return }
        val now = System.currentTimeMillis()
        if (now - lastRemoteReload < 6000) return
        lastRemoteReload = now
        if (this::b.isInitialized) loadEntry(Prefs.address(this))
    }

    private fun pickBranch() {
        Thread {
            val list = runCatching { fetchBranches() }.getOrDefault(emptyList())
            runOnUiThread {
                if (list.isEmpty()) { toast("没有房支数据"); return@runOnUiThread }
                val names = ArrayList<String>()
                val ids = ArrayList<Long>()
                names.add(getString(R.string.all_books)); ids.add(0L)
                for ((id, meta) in list) {
                    val (label, level) = meta
                    names.add("　".repeat((level - 1).coerceAtLeast(0)) + label)
                    ids.add(id)
                }
                b.webView.evaluateJavascript(
                    "(function(){try{var u=localStorage.getItem('branchCtx:u" + Prefs.uid(this) + "');" +
                    "if(u){var o=JSON.parse(u);if(Number(o.v)===2)return String(o.current||0)}" +
                    "var g=JSON.parse(localStorage.getItem('branchCtx')||'{}');return String(g.current||0)}catch(e){return '0'}})()"
                ) { cur ->
                    val current = (cur ?: "0").trim('"').toLongOrNull() ?: 0L
                    val checked = ids.indexOf(current).coerceAtLeast(0)
                    AlertDialog.Builder(this)
                        .setTitle("选择房支")
                        .setSingleChoiceItems(names.toTypedArray(), checked) { d, which ->
                            d.dismiss()
                            applyBranch(ids[which], names[which].trim())
                        }
                        .setNegativeButton("取消", null)
                        .show()
                }
            }
        }.start()
    }

    private fun applyBranch(id: Long, label: String) {
        val title = if (id == 0L) getString(R.string.all_books) else label
        // 首选：调用网页暴露的 __zupuSetBranch（不刷新页面，数据自己变）
        b.webView.evaluateJavascript(
            "(function(){try{if(typeof window.__zupuSetBranch==='function'){window.__zupuSetBranch(BRID);return 'ok'}return 'no'}catch(e){return 'no'}})()"
                .replace("BRID", id.toString())
        ) { r ->
            if ((r ?: "").contains("ok")) {
                b.tvBranch.text = title
                return@evaluateJavascript
            }
            // 兜底：老版本网页没有这个函数 → 写 localStorage 再刷新
            fallbackApplyBranch(id, title)
        }
    }

    private fun fallbackApplyBranch(id: Long, title: String) {
        b.tvBranch.text = title
        val uid = Prefs.uid(this)
        val js = """
            (function(){try{
              var uid=UIDV;
              if(!uid){try{uid=Number((JSON.parse(localStorage.getItem('user')||'{}')).id)||0}catch(e){}}
              var inc=true;
              try{var old=JSON.parse(localStorage.getItem('branchCtx')||'{}');if(typeof old.includeChildren==='boolean')inc=old.includeChildren;}catch(e){}
              var mirror={current:BRV, includeChildren:inc};
              if(uid>0) mirror.uid=uid;
              localStorage.setItem('branchCtx', JSON.stringify(mirror));
              if(uid>0){localStorage.setItem('branchCtx:u'+uid, JSON.stringify({v:2, current:BRV, includeChildren:inc, picked:true}));}
              return 'uid='+uid+' cur=BRV';
            }catch(e){return 'err:'+e}})();
        """.trimIndent().replace("UIDV", uid.toString()).replace("BRV", id.toString())
        b.webView.evaluateJavascript(js) { r ->
            val real = Regex("uid=(\\d+)").find(r ?: "")?.groupValues?.get(1)?.toLongOrNull() ?: 0L
            if (real > 0L && Prefs.uid(this) != real) Prefs.saveUid(this, real)
        }
        b.webView.postDelayed({ b.webView.reload() }, 200)
    }

    private fun syncBranchLabel() {
        val uid = Prefs.uid(this)
        b.webView.evaluateJavascript(
            "(function(){try{var u=localStorage.getItem('branchCtx:u" + uid + "');" +
            "if(u){var o=JSON.parse(u);if(Number(o.v)===2)return String(o.current||0)}" +
            "var g=JSON.parse(localStorage.getItem('branchCtx')||'{}');return String(g.current||0)}catch(e){return '0'}})()"
        ) { cur ->
            val id = (cur ?: "0").trim('"').toLongOrNull() ?: 0L
            if (id == 0L) { b.tvBranch.text = getString(R.string.all_books); return@evaluateJavascript }
            Thread {
                val list = runCatching { fetchBranches() }.getOrDefault(emptyList())
                runOnUiThread {
                    val hit = list.firstOrNull { it.first == id }
                    b.tvBranch.text = hit?.second?.first ?: getString(R.string.all_books)
                }
            }.start()
        }
    }

    private fun fetchBranches(): List<Pair<Long, Pair<String, Int>>> {
        val req = okhttp3.Request.Builder()
            .url("${Prefs.address(this)}/api/branches")
            .header("Authorization", "Bearer ${Prefs.token(this)}")
            .build()
        Net.client.newCall(req).execute().use { resp ->
            val text = resp.body?.string() ?: return emptyList()
            val arr = org.json.JSONArray(text)
            val out = ArrayList<Pair<Long, Pair<String, Int>>>()
            for (i in 0 until arr.length()) {
                val o = arr.getJSONObject(i)
                val name = o.optString("name")
                val sub = o.optString("subtitle")
                val label = if (sub.isBlank()) name else "$name（$sub）"
                out.add(o.optLong("id") to (label to o.optInt("level", 1)))
            }
            return out
        }
    }

    // ===== 退出 =====

    private fun confirmLogout() {
        AlertDialog.Builder(this)
            .setTitle(R.string.menu_logout)
            .setMessage(R.string.logout_confirm)
            .setNegativeButton(R.string.cancel, null)
            .setPositiveButton(R.string.menu_logout) { _, _ ->
                runCatching {
                    val req = okhttp3.Request.Builder()
                        .url("${Prefs.address(this)}/api/auth/logout")
                        .header("Authorization", "Bearer ${Prefs.token(this)}")
                        .post(okhttp3.RequestBody.create(null, ByteArray(0)))
                        .build()
                    Net.client.newCall(req).execute().close()
                }
                b.webView.evaluateJavascript(
                    "try{localStorage.removeItem('token');localStorage.removeItem('user')}catch(e){}", null
                )
                backToLogin()
            }
            .show()
    }

    override fun onResume() {
        super.onResume()
        ui.postDelayed(tokenWatch, 1500)
        if (this::b.isInitialized) {
            // 从设置页回来：同步开关变了就重新加载入口页
            if (remoteKey() != appliedRemoteKey) loadEntry(Prefs.address(this))
            b.webView.postDelayed({ syncBranchLabel() }, 800)
        }
    }

    override fun onPause() { super.onPause(); ui.removeCallbacks(tokenWatch) }

    private fun toast(msg: String) = Toast.makeText(this, msg, Toast.LENGTH_SHORT).show()

    private fun jsStr(s: String): String =
        "'" + s.replace("\\", "\\\\").replace("'", "\\'").replace("\n", " ") + "'"

    private fun backToLogin() {
        ui.removeCallbacks(tokenWatch)
        Prefs.clearToken(this)
        startActivity(Intent(this, LoginActivity::class.java))
        finish()
    }

    private var exitArmed = false

    override fun onKeyDown(keyCode: Int, event: KeyEvent?): Boolean {
        if (keyCode != KeyEvent.KEYCODE_BACK) return super.onKeyDown(keyCode, event)
        if (this::b.isInitialized && b.drawer.isDrawerOpen(androidx.core.view.GravityCompat.START)) {
            b.drawer.closeDrawers(); return true
        }
        when (Prefs.backMode(this)) {
            "exit" -> {
                if (!exitArmed) {
                    exitArmed = true
                    toast("再按一次返回键退出应用")
                    ui.postDelayed({ exitArmed = false }, 2000)
                    return true
                }
                finishAffinity()
                return true
            }
            else -> if (this::b.isInitialized && b.webView.canGoBack()) {
                b.webView.goBack(); return true
            }
        }
        return super.onKeyDown(keyCode, event)
    }
}
