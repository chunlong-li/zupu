package handler

import (
	"database/sql"
	"net/http"
	"sort"
	"strconv"

	"github.com/gin-gonic/gin"
)

// 子女长幼排序（详情页右侧子女栏）：
//   - 手动顺序优先：member_child_order 按父/母上下文分别存
//     （同一子女在生父页、嗣父页顺序可不同），拖动保存后按此排；
//   - 无手动记录者接在手动组之后按自动规则：先按出生日期
//     （公历优先、农历年份兜底）男女混排定长幼骨架，无出生日期者
//     按 id 接后；再在同性别所占位置内按 rank（长/次/行三…）校正
//     ——rank 是同性别内排行，只校正同性次序，不把儿子全排女儿前；
//   - 入赘女婿不计长幼，恒排子女之后（标签保留），不参与手动排序。
//
// 树图/谱书共用：成员列表 / with-spouses 带 child_sort_order
// （生父名下手动序，无生父时取生母名下），前端 compareSiblings
// 同父（或同为无生父的同母）时优先用它；chuizhu 按挂靠父取序
// 并在后端排序时优先手动序。嗣父页手动序只在详情页与垂珠挂靠处生效。

func ensureChildOrderTable(db *sql.DB) {
	db.Exec(`CREATE TABLE IF NOT EXISTS member_child_order (
		parent_id INTEGER NOT NULL,
		child_id INTEGER NOT NULL,
		sort_order INTEGER NOT NULL DEFAULT 0,
		PRIMARY KEY (parent_id, child_id)
	)`)
	db.Exec(`CREATE INDEX IF NOT EXISTS idx_member_child_order_parent ON member_child_order (parent_id, sort_order)`)
}

func childBirthKey(m Member) int64 {
	if k := birthSortKey(m.BirthGregorian); k > 0 {
		return k
	}
	return birthSortKey(m.BirthLunar)
}

// sortChildrenAuto 自动长幼：出生日期混排骨架 + 同性别内 rank 校正。
func sortChildrenAuto(list []Member) {
	sort.SliceStable(list, func(i, j int) bool {
		bi, bj := childBirthKey(list[i]), childBirthKey(list[j])
		if (bi > 0) != (bj > 0) {
			return bi > 0 // 有出生日期者在前
		}
		if bi != bj {
			return bi < bj
		}
		return list[i].ID < list[j].ID
	})
	// 同性别位置内按 rank 校正（rank 未记保持骨架次序，接在有 rank 者后）
	for _, gender := range []int{1, 2, 0} {
		idx := []int{}
		for i, m := range list {
			if m.Gender == gender || (gender == 0 && m.Gender != 1 && m.Gender != 2) {
				idx = append(idx, i)
			}
		}
		sub := make([]Member, len(idx))
		for i, pos := range idx {
			sub[i] = list[pos]
		}
		sort.SliceStable(sub, func(i, j int) bool {
			ri, rj := rankNumber(sub[i].Rank), rankNumber(sub[j].Rank)
			if (ri > 0) != (rj > 0) {
				return ri > 0
			}
			if ri != rj {
				return ri < rj
			}
			bi, bj := childBirthKey(sub[i]), childBirthKey(sub[j])
			if (bi > 0) != (bj > 0) {
				return bi > 0
			}
			if bi != bj {
				return bi < bj
			}
			return sub[i].ID < sub[j].ID
		})
		for i, pos := range idx {
			list[pos] = sub[i]
		}
	}
}

// sortChildren 就地排序：手动组（按保存序）→ 自动组 → 入赘女婿。
func sortChildList(db *sql.DB, parentID int64, children []Member) {
	if len(children) < 2 {
		return
	}
	ensureChildOrderTable(db)
	manual := map[int64]int{}
	if rows, err := db.Query(`SELECT child_id, sort_order FROM member_child_order WHERE parent_id = ?`, parentID); err == nil {
		for rows.Next() {
			var cid int64
			var ord int
			if rows.Scan(&cid, &ord) == nil {
				manual[cid] = ord
			}
		}
		rows.Close()
	}
	var manualGroup, autoGroup, ruzhui []Member
	for _, ch := range children {
		switch {
		case ch.ChildAdoptKind == "入赘":
			ruzhui = append(ruzhui, ch)
		default:
			if _, ok := manual[ch.ID]; ok {
				manualGroup = append(manualGroup, ch)
			} else {
				autoGroup = append(autoGroup, ch)
			}
		}
	}
	sort.SliceStable(manualGroup, func(i, j int) bool {
		if manual[manualGroup[i].ID] != manual[manualGroup[j].ID] {
			return manual[manualGroup[i].ID] < manual[manualGroup[j].ID]
		}
		return manualGroup[i].ID < manualGroup[j].ID
	})
	sortChildrenAuto(autoGroup)
	sort.SliceStable(ruzhui, func(i, j int) bool { return ruzhui[i].ID < ruzhui[j].ID })
	out := append(manualGroup, autoGroup...)
	out = append(out, ruzhui...)
	copy(children, out)
}

// childOrderMap 全量手动序：(parent_id, child_id) -> sort_order。
func childOrderMap(db *sql.DB) map[[2]int64]int {
	ensureChildOrderTable(db)
	orders := map[[2]int64]int{}
	rows, err := db.Query(`SELECT parent_id, child_id, sort_order FROM member_child_order`)
	if err != nil {
		return orders
	}
	defer rows.Close()
	for rows.Next() {
		var pid, cid int64
		var ord int
		if rows.Scan(&pid, &cid, &ord) == nil {
			orders[[2]int64{pid, cid}] = ord
		}
	}
	return orders
}

// attachChildSortOrders 成员列表批量附加手动序（树图/谱书共用）：
// 生父名下优先；无生父（女儿系/生母单独挂树，含 father_id 误写女性
// 后续会被规范化为生母的情形由调用方在规范化前附加）时取生母名下。
func attachChildSortOrders(db *sql.DB, members []Member) {
	if len(members) == 0 {
		return
	}
	orders := childOrderMap(db)
	if len(orders) == 0 {
		return
	}
	for i := range members {
		parentID := members[i].FatherID
		if parentID == 0 {
			parentID = members[i].MotherID
		}
		if parentID == 0 {
			continue
		}
		if ord, ok := orders[[2]int64{parentID, members[i].ID}]; ok {
			v := ord
			members[i].ChildSortOrder = &v
		}
	}
}

// SaveChildrenOrder PUT /api/members/:id/children/order {child_ids:[...]}
// 保存该成员子女栏手动顺序（拖动后调用）。校验：child_ids 无重复且
// 均为当前子女栏成员（入赘女婿不计序、不可入列）；事务整体替换。
func (h *MemberHandler) SaveChildrenOrder(c *gin.Context) {
	id, perr := strconv.ParseInt(c.Param("id"), 10, 64)
	if perr != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "id 无效"})
		return
	}
	if !checkMemberBranchAccess(c, h.DB, id) {
		c.JSON(http.StatusForbidden, gin.H{"error": "无权修改其他房支成员"})
		return
	}
	var body struct {
		ChildIDs []int64 `json:"child_ids"`
	}
	if err := c.ShouldBindJSON(&body); err != nil || len(body.ChildIDs) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "child_ids 不能为空"})
		return
	}
	children, err := childrenOf(h.DB, id)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	allowed := map[int64]bool{}
	for _, ch := range children {
		if ch.ChildAdoptKind != "入赘" {
			allowed[ch.ID] = true
		}
	}
	seen := map[int64]bool{}
	for _, cid := range body.ChildIDs {
		if seen[cid] {
			c.JSON(http.StatusBadRequest, gin.H{"error": "child_ids 有重复"})
			return
		}
		seen[cid] = true
		if !allowed[cid] {
			c.JSON(http.StatusBadRequest, gin.H{"error": "child_ids 含非本成员子女栏成员"})
			return
		}
	}
	ensureChildOrderTable(h.DB)
	tx, err := h.DB.Begin()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM member_child_order WHERE parent_id = ?`, id); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	for i, cid := range body.ChildIDs {
		if _, err := tx.Exec(`INSERT INTO member_child_order (parent_id, child_id, sort_order) VALUES (?, ?, ?)`, id, cid, i); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
	}
	if err := tx.Commit(); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "count": len(body.ChildIDs)})
}
