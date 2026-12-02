package com.zupu.app

import android.content.Context
import android.graphics.Color
import android.util.Log
import android.view.MenuInflater
import android.view.View
import android.view.ViewGroup
import android.widget.BaseExpandableListAdapter
import android.widget.TextView

/**
 * 可折叠的抽屉菜单（分组标题 + 子项；没有子项的单条菜单点标题直接打开）。
 *
 * 两套入口：
 *  - 主路径：[DrawerAdapter] 直接吃数据模型（服务器菜单文件 / 内置静态菜单都会先转成 [DrawerGroup] 列表）；
 *  - 回落路径：[fromXml] 读原来的 res/menu/drawer_menu.xml，接口不可用 / 旧服务器时用。
 */
class DrawerAdapter(
    private val ctx: Context,
    private val groups: List<DrawerGroup>
) : BaseExpandableListAdapter() {

    override fun getGroupCount() = groups.size
    override fun getChildrenCount(groupPosition: Int) = groups[groupPosition].items.size
    override fun getGroup(groupPosition: Int): DrawerGroup = groups[groupPosition]
    override fun getChild(groupPosition: Int, childPosition: Int): DrawerItem =
        groups[groupPosition].items[childPosition]

    override fun getGroupId(groupPosition: Int) = groupPosition.toLong()
    override fun getChildId(groupPosition: Int, childPosition: Int) = childPosition.toLong()
    override fun hasStableIds() = false

    override fun getGroupView(groupPosition: Int, isExpanded: Boolean, convertView: View?, parent: ViewGroup?): View {
        val tv = (convertView as? TextView) ?: TextView(ctx).apply {
            setPadding(dp(16), dp(14), dp(16), dp(14))
            textSize = 15f
            setTextColor(Color.parseColor("#3A2C1E"))
            setBackgroundColor(Color.parseColor("#F7F3EC"))
        }
        val g = groups[groupPosition]
        tv.text = if (g.items.isEmpty()) g.title
        else (if (isExpanded) "▾  " else "▸  ") + g.title
        return tv
    }

    override fun getChildView(groupPosition: Int, childPosition: Int, isLastChild: Boolean, convertView: View?, parent: ViewGroup?): View {
        val tv = (convertView as? TextView) ?: TextView(ctx).apply {
            setPadding(dp(32), dp(12), dp(16), dp(12))
            textSize = 15f
            setTextColor(Color.parseColor("#1F2937"))
            setBackgroundColor(Color.WHITE)
        }
        tv.text = groups[groupPosition].items[childPosition].title
        return tv
    }

    override fun isChildSelectable(groupPosition: Int, childPosition: Int) = true

    private fun dp(v: Int): Int = (v * ctx.resources.displayMetrics.density).toInt()

    companion object {
        /**
         * XML 回落菜单里各菜单项对应的 Web 路由。
         * 就是原来 MainActivity 里那张 R.id.nav_xxx to "/route" 的映射表，
         * 现在只有「从 XML 建菜单」这一条路径用得到。
         */
        private val XML_ROUTES: Map<Int, String> = mapOf(
            R.id.nav_members to "/members",
            R.id.nav_branches to "/branches",
            R.id.nav_dashboard to "/dashboard",
            R.id.nav_birthday to "/birthday",
            R.id.nav_deathday to "/deathday",
            R.id.nav_traditions to "/traditions",
            R.id.nav_heatmap to "/heatmap",
            R.id.nav_migrations to "/migrations",
            R.id.nav_contacts to "/contacts",
            R.id.nav_tree to "/tree",
            R.id.nav_texttree to "/texttree",
            R.id.nav_sutree to "/sutree",
            R.id.nav_susi to "/susi",
            R.id.nav_suzhu to "/suzhu",
            R.id.nav_gentree to "/gentree",
            R.id.nav_dieji to "/demo-dieji",
            R.id.nav_dieji_land to "/demo-dieji-land",
            R.id.nav_cover to "/cover-design",
            R.id.nav_chuandai to "/test-zupu",
            R.id.nav_events to "/culture/events",
            R.id.nav_articles to "/culture/articles",
            R.id.nav_bios to "/culture/bios",
            R.id.nav_hall to "/hall",
            R.id.nav_shrines to "/shrines",
            R.id.nav_graves to "/graves",
            R.id.nav_generation to "/generation",
            R.id.nav_spouses to "/spouses-list",
            R.id.nav_knowledge to "/knowledge",
            R.id.nav_accounts to "/accounts",
            R.id.nav_merit to "/merit",
            R.id.nav_settings to "/settings",
            R.id.nav_datacheck to "/data-check",
            R.id.nav_backup to "/backup",
            R.id.nav_update to "/update",
            R.id.nav_guide to "/usage-guide"
        )

        /**
         * XML 里没有 perm 字段，这里补上与改造前静态菜单一致的可见性：
         * 管理员专属项标 chief，其余登录可见（「使用说明」普通成员也能看）。
         */
        private val XML_PERMS: Map<Int, String> = mapOf(
            R.id.nav_accounts to "chief",
            R.id.nav_merit to "chief",
            R.id.nav_settings to "chief",
            R.id.nav_datacheck to "chief",
            R.id.nav_backup to "chief",
            R.id.nav_update to "chief"
        )

        private const val XML_DEFAULT_PERM = "login"

        /**
         * 原来的 XML 菜单（res/menu/drawer_menu.xml）→ 数据模型。
         * 顶层 item 带 subMenu = 分组；不带 subMenu = 单条（点标题直接打开 route）。
         * XML 解析失败返回空列表（调用方至少还有「App 设置」），不崩。
         */
        fun fromXml(ctx: Context): List<DrawerGroup> = runCatching {
            // 借 PopupMenu 拿一个可 inflate 的 Menu 对象（不显示）
            val menu = androidx.appcompat.widget.PopupMenu(ctx, View(ctx)).menu
            MenuInflater(ctx).inflate(R.menu.drawer_menu, menu)
            val out = ArrayList<DrawerGroup>()
            for (i in 0 until menu.size()) {
                val item = menu.getItem(i) ?: continue
                val title = item.title?.toString()?.trim().orEmpty()
                if (title.isEmpty()) continue
                val key = item.itemId.toString()
                val perm = XML_PERMS[item.itemId] ?: XML_DEFAULT_PERM
                val sub = item.subMenu
                if (sub != null && sub.size() > 0) {
                    val kids = (0 until sub.size()).mapNotNull { j ->
                        val c = sub.getItem(j) ?: return@mapNotNull null
                        val ct = c.title?.toString()?.trim().orEmpty()
                        val route = XML_ROUTES[c.itemId] ?: return@mapNotNull null
                        if (ct.isEmpty()) return@mapNotNull null
                        DrawerItem(
                            title = ct,
                            route = route,
                            key = "xml:" + c.itemId,
                            perm = XML_PERMS[c.itemId] ?: XML_DEFAULT_PERM
                        )
                    }
                    if (kids.isNotEmpty()) out.add(DrawerGroup(title, kids, key = "xml:$key", perm = perm))
                } else {
                    val route = XML_ROUTES[item.itemId] ?: continue
                    out.add(DrawerGroup(title, emptyList(), route = route, key = "xml:$key", perm = perm))
                }
            }
            out
        }.onFailure {
            Log.w("ZupuMenu", "解析 res/menu/drawer_menu.xml 失败", it)
        }.getOrElse { emptyList() }
    }
}
