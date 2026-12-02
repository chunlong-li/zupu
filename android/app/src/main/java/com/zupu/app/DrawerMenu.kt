package com.zupu.app

import android.util.Log
import org.json.JSONArray
import org.json.JSONObject
import java.util.concurrent.TimeUnit

/**
 * 抽屉的一个数据项（点进去打开某个 Web 路由，或走原生 tag）。
 *
 * @param route Web 路由，如 "/members"；单条菜单必须要有
 * @param perm  any / login / chief / accounts / knowledge（缺省 any）
 * @param badge 服务器目前只给 "accounts"；App 端暂不渲染角标，先存着
 * @param tag   原生动作（如 appsettings）；为空时点击按 [route] 打开 WebView
 */
data class DrawerItem(
    val title: String,
    val route: String? = null,
    val key: String = "",
    val perm: String = "any",
    val badge: String = "",
    val tag: String? = null
) {
    companion object {
        /** 「App 设置」固定项：走现在的 AppSettingsActivity */
        const val TAG_APP_SETTINGS = "appsettings"
    }
}

/**
 * 抽屉的一组菜单。两种形态（与服务器菜单文件一致）：
 *  - 分组：[items] 非空，点标题展开 / 收起；
 *  - 单条：[items] 为空、[route]（或 [tag]）非空，点标题直接打开。
 */
data class DrawerGroup(
    val title: String,
    val items: List<DrawerItem> = emptyList(),
    val route: String? = null,
    val key: String = "",
    val perm: String = "any",
    val badge: String = "",
    val tag: String? = null
)

/**
 * 服务器菜单文件：GET {serverBase}/api/menu
 *
 * 响应：{"menu": {"version":1,"sections":[...]} | null, "from":"file"|"default", "path":"...", "error":"..."}
 * 文件不存在 / JSON 写错时 menu 为 null → 调用方继续用 res/menu/drawer_menu.xml，绝不能空菜单。
 *
 * 与 Web 端 frontend/src/App.vue 的 menuSections 保持同一套解析与过滤规则。
 */
object MenuConfig {

    private const val TAG = "ZupuMenu"

    /**
     * 菜单请求单独设超时：拿不到就当没有（回落静态菜单），
     * 不能拖住首屏，也不能弹提示。
     */
    private val client: okhttp3.OkHttpClient by lazy {
        Net.client.newBuilder()
            .connectTimeout(2, TimeUnit.SECONDS)
            .readTimeout(3, TimeUnit.SECONDS)
            .callTimeout(4, TimeUnit.SECONDS)
            .build()
    }

    /** 「⚙️ App 设置」固定项：永远在抽屉最下面，不受服务器菜单文件影响 */
    fun appSettingsEntry(): DrawerGroup = DrawerGroup(
        title = "⚙️ App 设置",
        key = "__app_settings__",
        perm = "any",
        tag = DrawerItem.TAG_APP_SETTINGS
    )

    /**
     * 拉服务器菜单并解析成抽屉数据模型。
     * 网络异常 / 超时 / 非 2xx / JSON 错 / sections 为空 → 返回 null（调用方保留静态菜单）。
     */
    fun fetch(baseUrl: String, token: String): List<DrawerGroup>? {
        val base = Net.normalize(baseUrl)
        if (base.isEmpty()) return null
        return try {
            val req = okhttp3.Request.Builder()
                .url("$base/api/menu")
                // 接口是公开的，带上 token 只是为了以后能按身份返回（现在服务端不看）
                .apply { if (token.isNotBlank()) header("Authorization", "Bearer $token") }
                .get()
                .build()
            client.newCall(req).execute().use { resp ->
                if (!resp.isSuccessful) {
                    Log.w(TAG, "GET /api/menu 失败：HTTP ${resp.code}，回落静态菜单")
                    return null
                }
                val text = resp.body?.string()
                if (text.isNullOrBlank()) {
                    Log.w(TAG, "GET /api/menu 返回空内容，回落静态菜单")
                    return null
                }
                parse(text)
            }
        } catch (e: Exception) {
            // 超时 / 连不上 / 旧服务器没有这个接口：静默回落
            Log.w(TAG, "GET /api/menu 异常，回落静态菜单：" + (e.message ?: e.javaClass.simpleName))
            null
        }
    }

    /** 解析接口返回的 JSON 文本；结构不对或 sections 为空时返回 null */
    fun parse(text: String): List<DrawerGroup>? {
        val root = try {
            JSONObject(text)
        } catch (e: Exception) {
            Log.w(TAG, "菜单 JSON 解析失败：" + (e.message ?: ""))
            return null
        }
        // 契约里 menu 是 {"version":1,"sections":[...]}；兼容直接给数组的情况
        val sections = when (val menu = root.opt("menu")) {
            is JSONObject -> menu.optJSONArray("sections")
            is JSONArray -> menu
            else -> null
        } ?: return null
        if (sections.length() == 0) return null

        val groups = ArrayList<DrawerGroup>()
        for (i in 0 until sections.length()) {
            val sec = sections.optJSONObject(i) ?: continue
            val title = str(sec, "title")
            if (title.isEmpty()) continue
            val key = str(sec, "key")
            val perm = permOf(sec)
            val badge = str(sec, "badge")
            val kidsArr = sec.optJSONArray("items")
            if (kidsArr != null && kidsArr.length() > 0) {
                val kids = ArrayList<DrawerItem>()
                for (j in 0 until kidsArr.length()) {
                    val it = kidsArr.optJSONObject(j) ?: continue
                    val t = str(it, "title")
                    // 契约：缺 route 的子项忽略（点了也没地方去）
                    val route = routeOf(it) ?: continue
                    if (t.isEmpty()) continue
                    kids.add(
                        DrawerItem(
                            title = t,
                            route = route,
                            key = str(it, "key"),
                            perm = permOf(it),
                            badge = str(it, "badge")
                        )
                    )
                }
                // 契约：子项全被过滤光的分组不显示（这里先滤掉「无效」子项，权限过滤在后面统一做）
                if (kids.isNotEmpty()) {
                    groups.add(DrawerGroup(title, kids, key = key, perm = perm, badge = badge))
                }
            } else {
                // 既没有子项、也没有 route → 点了没反应，忽略
                val route = routeOf(sec) ?: continue
                groups.add(DrawerGroup(title, emptyList(), route = route, key = key, perm = perm, badge = badge))
            }
        }
        return groups.ifEmpty { null }
    }

    /**
     * 按 perm 过滤（语义与 Web 端一致）：
     *  - any（及未知值）：恒显示；
     *  - login：已登录；
     *  - chief：族长 / 管理员（Prefs.roleName 判断，与旧静态菜单一致）；
     *  - accounts：App 里没有独立的「收支权限」接口 → 沿用现在的族长/管理员判断（旧静态菜单就是管理员才显示「收支公示」）；
     *  - knowledge：App 里没有「知识库在线」开关 → 按已登录处理。
     * 分组被过滤空 → 整组不显示。
     */
    fun visible(groups: List<DrawerGroup>, loggedIn: Boolean, chief: Boolean): List<DrawerGroup> {
        fun ok(perm: String): Boolean {
            val p = if (perm.isBlank()) "any" else perm
            // any 与未知 perm：按契约取宽松处理，避免服务器加了新值导致整块菜单消失
            if (p != "login" && p != "chief" && p != "accounts" && p != "knowledge") return true
            if (!loggedIn) return false
            return when (p) {
                "chief", "accounts" -> chief
                else -> true
            }
        }

        return groups.mapNotNull { g ->
            if (!ok(g.perm)) return@mapNotNull null
            if (g.items.isEmpty()) {
                return@mapNotNull if (g.route != null || g.tag != null) g else null
            }
            val kids = g.items.filter { ok(it.perm) }
            if (kids.isEmpty()) null else g.copy(items = kids)
        }
    }

    /** org.json 的 optString 会把 JSON null 当成 "null"，这里统一成空串 */
    private fun str(o: JSONObject, name: String): String {
        val v = o.opt(name)
        return if (v == null || v == JSONObject.NULL) "" else v.toString().trim()
    }

    private fun permOf(o: JSONObject): String {
        val p = str(o, "perm").lowercase()
        return p.ifEmpty { "any" }
    }

    /** Web 路由统一成 "/xxx"；已经是绝对 URL 的原样返回 */
    private fun routeOf(o: JSONObject): String? {
        val r = str(o, "route")
        if (r.isEmpty()) return null
        if (r.startsWith("http://") || r.startsWith("https://")) return r
        return if (r.startsWith("/")) r else "/$r"
    }
}
