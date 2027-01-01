package handler

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
)

// Merge 同名房支合并（PR #8 后续）：旧迁移曾多建同名房支、成员归到新房支，
// 需要把源房支并入用户选定的同名目标房支。
//
// POST /api/branches/:id/merge {target_id, dry_run}
//   - dry_run=true：只预览计数与冲突，不写库（前端据此弹窗确认，目标可改选）；
//   - dry_run=false：执行前重跑同一套校验，事务内改指成员 / 子房支（含后代
//     path、level）/ 素材 / 采集引用后删源房支。成员资料不动，只改归属。
//   - 只允许同名（去首尾空格后相等）；目标不能是源房支的下级；
//   - 子房支改挂后若与目标下已有子房支同名（ux_branches_parent_name），
//     预览列为 conflicts 并禁止执行——先改名或先合并那对子房支，再回来合并，
//     不静默改名、不硬合并子房支。
//   - 源房支的名讳/备注不保留（目标的保留），预览里带出供确认时知晓。
func (h *BranchHandler) Merge(c *gin.Context) {
	id, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	var body struct {
		TargetID int64 `json:"target_id"`
		DryRun   bool  `json:"dry_run"`
	}
	if err := c.ShouldBindJSON(&body); err != nil || id <= 0 || body.TargetID <= 0 || id == body.TargetID {
		c.JSON(http.StatusBadRequest, gin.H{"error": "target_id 无效"})
		return
	}

	type branchRow struct {
		name, subtitle, remark, path string
		parentID                     int64
		level                        int
	}
	load := func(bid int64) (branchRow, bool) {
		var b branchRow
		err := h.DB.QueryRow(`SELECT name, COALESCE(subtitle,''), COALESCE(remark,''),
			COALESCE(path,''), COALESCE(parent_id,0), COALESCE(level,1)
			FROM branches WHERE id=?`, bid).
			Scan(&b.name, &b.subtitle, &b.remark, &b.path, &b.parentID, &b.level)
		if err != nil {
			return b, false
		}
		if b.path == "" { // 老数据 path 未回填时按迁移口径 path=id
			b.path = strconv.FormatInt(bid, 10)
		}
		return b, true
	}
	src, ok := load(id)
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "源房支不存在"})
		return
	}
	tgt, ok := load(body.TargetID)
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "目标房支不存在"})
		return
	}
	if strings.TrimSpace(src.name) != strings.TrimSpace(tgt.name) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "只允许合并同名房支"})
		return
	}
	// 目标不能是源的下级：沿目标 parent 链上溯（不只靠 path 前缀，
	// path 异常/未回填时也不漏判；链长设上限防脏数据环）。
	for pid, hops := tgt.parentID, 0; pid > 0 && hops < 100; hops++ {
		if pid == id {
			c.JSON(http.StatusBadRequest, gin.H{"error": "目标不能是源房支的下级"})
			return
		}
		var next int64
		if err := h.DB.QueryRow(`SELECT COALESCE(parent_id,0) FROM branches WHERE id=?`, pid).Scan(&next); err != nil {
			break
		}
		pid = next
	}
	if strings.HasPrefix(tgt.path, src.path+".") {
		c.JSON(http.StatusBadRequest, gin.H{"error": "目标不能是源房支的下级"})
		return
	}

	count := func(q string, args ...interface{}) int {
		var n int
		_ = h.DB.QueryRow(q, args...).Scan(&n)
		return n
	}
	hasBranchIDCol := func(table string) bool {
		rows, err := h.DB.Query(`PRAGMA table_info(` + table + `)`)
		if err != nil {
			return false
		}
		defer rows.Close()
		for rows.Next() {
			var cid, notNull, pk int
			var name, ctype string
			var dflt interface{}
			if rows.Scan(&cid, &name, &ctype, &notNull, &dflt, &pk) == nil && name == "branch_id" {
				return true
			}
		}
		return false
	}
	// 引用 branch_id 的表（成员单独处理 branch 文本；采集表另有 branch 文本列）。
	// 事务开启前先探好列是否存在，事务内不再另开连接读库。
	refTables := []string{}
	for _, t := range []string{"media_assets", "collect_submissions", "collect_relatives"} {
		if hasBranchIDCol(t) {
			refTables = append(refTables, t)
		}
	}
	// 采集表的房支消歧键/房支文本：branch_key 用「id:<房支id>」，owner_branch 存房支名。
	// 合并后必须一并改指目标房支，否则审核去重/交叉比对仍按源房支判定。
	oldBranchKey := collectBranchKey(id, src.name)
	newBranchKey := collectBranchKey(body.TargetID, tgt.name)

	// 子房支改挂冲突：目标下已有同名子房支
	conflicts := []string{}
	if rows, err := h.DB.Query(`SELECT c.name FROM branches c
		WHERE COALESCE(c.parent_id,0)=?
		  AND EXISTS (SELECT 1 FROM branches t
			WHERE COALESCE(t.parent_id,0)=? AND TRIM(t.name)=TRIM(c.name))
		ORDER BY c.id`, id, body.TargetID); err == nil {
		for rows.Next() {
			var n string
			if rows.Scan(&n) == nil {
				conflicts = append(conflicts, n)
			}
		}
		rows.Close()
	}

	res := gin.H{
		"dry_run":             body.DryRun,
		"source_id":           id,
		"target_id":           body.TargetID,
		"source_name":         src.name,
		"target_name":         tgt.name,
		"source_subtitle":     src.subtitle,
		"target_subtitle":     tgt.subtitle,
		"source_remark":       src.remark,
		"members":             count(`SELECT COUNT(*) FROM members WHERE branch_id=?`, id),
		"children":            count(`SELECT COUNT(*) FROM branches WHERE COALESCE(parent_id,0)=?`, id),
		"descendant_branches": count(`SELECT COUNT(*) FROM branches WHERE path LIKE ?`, src.path+".%"),
		"conflicts":           conflicts,
		"can_merge":           len(conflicts) == 0,
	}
	for _, t := range []string{"media_assets", "collect_submissions", "collect_relatives"} {
		res[t] = 0
	}
	for _, t := range refTables {
		switch t {
		case "collect_submissions":
			// 与事务内更新范围一致：branch_id 指向源，或 branch_key 仍为源房支 id
			res[t] = count(`SELECT COUNT(*) FROM collect_submissions WHERE branch_id=? OR branch_key=?`, id, oldBranchKey)
		case "collect_relatives":
			// owner_branch 按房支名匹配源房支（即使亲属自身所属房支不是源）
			res[t] = count(`SELECT COUNT(*) FROM collect_relatives WHERE branch_id=? OR TRIM(owner_branch)=TRIM(?)`, id, src.name)
		default:
			res[t] = count(`SELECT COUNT(*) FROM `+t+` WHERE branch_id=?`, id)
		}
	}

	if body.DryRun {
		c.JSON(http.StatusOK, res)
		return
	}
	if len(conflicts) > 0 {
		res["error"] = "子房支与目标下已有房支同名（" + strings.Join(conflicts, "、") + "），请先改名或先合并子房支"
		c.JSON(http.StatusConflict, res)
		return
	}

	tx, err := h.DB.Begin()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	defer tx.Rollback()
	fail := func(err error) {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
	}

	// 子房支改挂目标并重算 path/level（后代一并顺移）
	rows, err := tx.Query(`SELECT id, COALESCE(path,''), COALESCE(level,1)
		FROM branches WHERE COALESCE(parent_id,0)=? ORDER BY id`, id)
	if err != nil {
		fail(err)
		return
	}
	type child struct {
		id    int64
		path  string
		level int
	}
	var kids []child
	for rows.Next() {
		var k child
		if rows.Scan(&k.id, &k.path, &k.level) == nil {
			if k.path == "" {
				k.path = strconv.FormatInt(k.id, 10)
			}
			kids = append(kids, k)
		}
	}
	rows.Close()
	for _, k := range kids {
		newPath := tgt.path + "." + strconv.FormatInt(k.id, 10)
		delta := (tgt.level + 1) - k.level
		if _, err := tx.Exec(`UPDATE branches SET parent_id=?, path=?, level=? WHERE id=?`,
			body.TargetID, newPath, tgt.level+1, k.id); err != nil {
			fail(err)
			return
		}
		if _, err := tx.Exec(`UPDATE branches SET path=?||SUBSTR(path,?), level=level+?
			WHERE path LIKE ?`, newPath, len(k.path)+1, delta, k.path+".%"); err != nil {
			fail(err)
			return
		}
	}
	if _, err := tx.Exec(`UPDATE members SET branch_id=?, branch=? WHERE branch_id=?`,
		body.TargetID, tgt.name, id); err != nil {
		fail(err)
		return
	}
	for _, t := range refTables {
		var e error
		switch t {
		case "collect_submissions":
			// branch_id/branch/branch_key 三处同口径改指目标；branch_key 仍为源房支
			// id 的旧记录（即使 branch_id 缺失）也一并归到目标。
			_, e = tx.Exec(`UPDATE collect_submissions SET branch_id=?, branch=?, branch_key=?
				WHERE branch_id=? OR branch_key=?`,
				body.TargetID, tgt.name, newBranchKey, id, oldBranchKey)
		case "collect_relatives":
			// 提交人房支名（owner_branch）也要改指目标：按源房支名匹配，或该行亲属所属
			// 房支就是源且 owner_branch 与 branch 同文本（提交时继承的常见情形，房支改名后
			// 两列可能都还是旧名）。不能只按 branch_id 改 owner_branch，否则会误改
			// 「亲属属源房支、提交人属别的房支」的记录。先改 owner_branch 再改 branch。
			if _, e = tx.Exec(`UPDATE collect_relatives SET owner_branch=?
				WHERE TRIM(owner_branch)=TRIM(?) OR (branch_id=? AND TRIM(owner_branch)=TRIM(branch))`,
				tgt.name, src.name, id); e == nil {
				_, e = tx.Exec(`UPDATE collect_relatives SET branch_id=?, branch=? WHERE branch_id=?`,
					body.TargetID, tgt.name, id)
			}
		default:
			// media_assets 只有 branch_id
			_, e = tx.Exec(`UPDATE `+t+` SET branch_id=? WHERE branch_id=?`, body.TargetID, id)
		}
		if e != nil {
			fail(e)
			return
		}
	}
	if _, err := tx.Exec(`DELETE FROM branches WHERE id=?`, id); err != nil {
		fail(err)
		return
	}
	if err := tx.Commit(); err != nil {
		fail(err)
		return
	}
	res["ok"] = true
	c.JSON(http.StatusOK, res)
}
