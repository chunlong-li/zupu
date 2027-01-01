package handler

import (
	"database/sql"
	dbpkg "familytree/internal/db"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
)

// 已故判定统一口径：卒年四列（公历/农历/干支/年号含去世标记）任一非空即已故；
// 四列皆空才是在世。前端 utils/deceased.js 与看板 Stats 同口径。
const aliveCondSQL = "(TRIM(COALESCE(death_gregorian,'')) = '' AND TRIM(COALESCE(death_lunar,'')) = '' AND TRIM(COALESCE(death_ganzhi,'')) = '' AND TRIM(COALESCE(death_era,'')) = '')"
const deceasedCondSQL = "(TRIM(COALESCE(death_gregorian,'')) <> '' OR TRIM(COALESCE(death_lunar,'')) <> '' OR TRIM(COALESCE(death_ganzhi,'')) <> '' OR TRIM(COALESCE(death_era,'')) <> '')"

func deathFieldsEmpty(greg, lunar, ganzhi, era string) bool {
	return strings.TrimSpace(greg) == "" && strings.TrimSpace(lunar) == "" &&
		strings.TrimSpace(ganzhi) == "" && strings.TrimSpace(era) == ""
}

// tableHasColumn 前批字段（linked_member_id/mother_spouse_id）未合入时不依赖：
// 本批可独立合并，字段存在时才做一人两记录同步/嗣母上溯。
func tableHasColumn(db *sql.DB, table, column string) bool {
	rows, err := db.Query(`PRAGMA table_info(` + table + `)`)
	if err != nil {
		return false
	}
	defer rows.Close()
	for rows.Next() {
		var cid int
		var name, typ string
		var notnull, pk int
		var dflt sql.NullString
		if rows.Scan(&cid, &name, &typ, &notnull, &dflt, &pk) == nil && name == column {
			return true
		}
	}
	return false
}

type deceasedTarget struct {
	kind string // member | spouse
	id   int64
}

type markResult struct {
	Updated        int `json:"updated"`
	Skipped        int `json:"skipped"`
	MembersUpdated int `json:"members_updated"`
	SpousesUpdated int `json:"spouses_updated"`
	MembersSkipped int `json:"members_skipped"`
	SpousesSkipped int `json:"spouses_skipped"`
	// Excluded 房支理事无权处理的其他房支目标数（先辈在其他房支、一人两记录
	// 的对应记录挂在其他房支名下等）：不写入，单独计数让前端明示。
	Excluded        int  `json:"excluded"`
	MembersExcluded int  `json:"members_excluded"`
	SpousesExcluded int  `json:"spouses_excluded"`
	DryRun          bool `json:"dry_run"`
}

// deceasedBranchScope 已故设置/撤销的房支写范围。
//   - 理事长/超级管理员、无房支的理事（RoleElder 且 branch 为空）：不限制，bid=0。
//   - 房支理事（RoleBranchElder），或带房支名的理事：只能写本房支，bid>0。
//   - 上述受限角色但房支名为空/在 branches 表查不到（房支改名、被删、数据不一致）：
//     ok=false，调用方必须 403 —— fail-closed，不能像 elderBranchID 的 0
//     那样被当成「不限制」放行到全部房支（批量/先辈跨支写）。
func deceasedBranchScope(c *gin.Context, db *sql.DB) (bid int64, ok bool) {
	if !isElder(c) {
		return 0, true
	}
	if c.GetString("role") == RoleElder && strings.TrimSpace(c.GetString("branch")) == "" {
		return 0, true
	}
	bid = elderBranchID(c, db)
	return bid, bid > 0
}

// deceasedScopeOr403 取写范围；受限角色解析不到房支时直接 403 并返回 ok=false。
func deceasedScopeOr403(c *gin.Context, db *sql.DB) (bid int64, ok bool) {
	bid, ok = deceasedBranchScope(c, db)
	if !ok {
		c.JSON(http.StatusForbidden, gin.H{"error": "房支理事未绑定有效房支，无权设置已故（请联系理事长核对账号房支）"})
	}
	return bid, ok
}

// deceasedTargetBranchID 目标所属房支：成员取自身 branch_id，
// 配偶记录取所属成员的 branch_id。记录不存在时 ok=false。
func deceasedTargetBranchID(db *sql.DB, t deceasedTarget) (bid int64, ok bool) {
	var err error
	if t.kind == "spouse" {
		err = db.QueryRow(`SELECT COALESCE(m.branch_id,0) FROM spouses s JOIN members m ON m.id = s.member_id WHERE s.id = ?`, t.id).Scan(&bid)
	} else {
		err = db.QueryRow(`SELECT COALESCE(branch_id,0) FROM members WHERE id = ?`, t.id).Scan(&bid)
	}
	return bid, err == nil
}

// filterDeceasedTargetsByBranch bid>0 时只保留本房支目标，其他房支计入
// res.Excluded 不写入；记录不存在的目标静默丢弃（与原有跳过不计一致）。
// 必须在 expandLinkedCounterparts 之后调用：一人两记录的对应记录可能
// 挂在其他房支成员名下，展开后同样要拦。
func filterDeceasedTargetsByBranch(db *sql.DB, targets []deceasedTarget, bid int64, res *markResult) []deceasedTarget {
	if bid == 0 {
		return targets
	}
	kept := targets[:0]
	for _, t := range targets {
		tbid, exists := deceasedTargetBranchID(db, t)
		if !exists {
			continue
		}
		if tbid != bid {
			res.Excluded++
			if t.kind == "member" {
				res.MembersExcluded++
			} else {
				res.SpousesExcluded++
			}
			continue
		}
		kept = append(kept, t)
	}
	return kept
}

// expandLinkedCounterparts 一人两记录（族内成员同时有配偶记录）同步：
// 标成员时连带其 linked 配偶记录，标配偶时连带 linked 成员，避免一页已故一页在世。
func expandLinkedCounterparts(db *sql.DB, targets []deceasedTarget) []deceasedTarget {
	seen := map[deceasedTarget]bool{}
	out := []deceasedTarget{}
	add := func(t deceasedTarget) {
		if t.id > 0 && !seen[t] {
			seen[t] = true
			out = append(out, t)
		}
	}
	for _, t := range targets {
		add(t)
	}
	// 读时互证归一（与作者 1.4.8 一人两 ID 口径一致）：存量 linked_member_id
	// 为空但互证成立的配偶记录也同步，不只查存量列。列不存在时归一为空表，
	// 退化为不做同步（本批仍可独立合并）。
	resolved := dbpkg.ResolveSpouseLinkedMembers(db)
	for _, t := range targets {
		if t.kind == "member" {
			for sid, mid := range resolved {
				if mid == t.id {
					add(deceasedTarget{"spouse", sid})
				}
			}
		} else if mid := resolved[t.id]; mid > 0 {
			add(deceasedTarget{"member", mid})
		}
	}
	return out
}

// applyMarkDeceased 事务内把目标中仍在世（卒年四列皆空）者设 death_era='已故'；
// 已有具体卒年/标记的不动。dryRun 只计数不落库。逐条留修改前版本快照。
func applyMarkDeceased(db *sql.DB, targets []deceasedTarget, dryRun bool, bid int64, uid int, uname, note string) (markResult, error) {
	res := markResult{DryRun: dryRun}
	targets = filterDeceasedTargetsByBranch(db, expandLinkedCounterparts(db, targets), bid, &res)
	var tx *sql.Tx
	var err error
	if !dryRun {
		tx, err = db.Begin()
		if err != nil {
			return res, err
		}
		defer tx.Rollback()
	}
	for _, t := range targets {
		table := "members"
		if t.kind == "spouse" {
			table = "spouses"
		}
		var greg, lunar, ganzhi, era string
		q := `SELECT COALESCE(death_gregorian,''), COALESCE(death_lunar,''), COALESCE(death_ganzhi,''), COALESCE(death_era,'') FROM ` + table + ` WHERE id = ?`
		var row *sql.Row
		if tx != nil {
			row = tx.QueryRow(q, t.id)
		} else {
			row = db.QueryRow(q, t.id)
		}
		if err := row.Scan(&greg, &lunar, &ganzhi, &era); err != nil {
			continue // 记录不存在：跳过不计
		}
		if !deathFieldsEmpty(greg, lunar, ganzhi, era) {
			res.Skipped++
			if t.kind == "member" {
				res.MembersSkipped++
			} else {
				res.SpousesSkipped++
			}
			continue
		}
		if !dryRun {
			// 修改前快照（变更记录，与成员/配偶编辑同机制）
			if t.kind == "member" {
				if old, e := fetchMemberRow(db, t.id); e == nil {
					if err := recordVersionTx(tx, "member", t.id, old, uid, uname, note); err != nil {
						return res, err
					}
				}
			} else {
				if old, e := fetchSpouseRow(db, t.id); e == nil && old != nil {
					if err := recordVersionTx(tx, "spouse", t.id, old, uid, uname, note); err != nil {
						return res, err
					}
				}
			}
			if _, err := tx.Exec(`UPDATE `+table+` SET death_era = '已故' WHERE id = ?`, t.id); err != nil {
				return res, err
			}
		}
		res.Updated++
		if t.kind == "member" {
			res.MembersUpdated++
		} else {
			res.SpousesUpdated++
		}
	}
	if tx != nil {
		if err := tx.Commit(); err != nil {
			return res, err
		}
	}
	return res, nil
}

func parseIDParam(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	return id, err == nil && id > 0
}

// MarkMemberDeceased POST /api/members/:id/mark-deceased 直接设为已故（卒年不详）
func (h *MemberHandler) MarkMemberDeceased(c *gin.Context) {
	id, ok := parseIDParam(c)
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "id 无效"})
		return
	}
	bid, ok := deceasedScopeOr403(c, h.DB)
	if !ok {
		return
	}
	if bid > 0 {
		if tbid, exists := deceasedTargetBranchID(h.DB, deceasedTarget{"member", id}); !exists || tbid != bid {
			c.JSON(http.StatusForbidden, gin.H{"error": "无权修改其他房支成员"})
			return
		}
	}
	var exists int
	if h.DB.QueryRow(`SELECT COUNT(*) FROM members WHERE id = ?`, id).Scan(&exists) != nil || exists == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "成员不存在"})
		return
	}
	uid, uname := currentUser(c)
	res, err := applyMarkDeceased(h.DB, []deceasedTarget{{"member", id}}, false, bid, uid, uname, "设为已故")
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, res)
}

// collectDeceasedAncestors 递归收集全部先辈：生父/生母（成员或配偶记录）、
// 嗣父/养父/嗣祖、嗣母/养母（成员或配偶记录）；防环去重，不含本人。
func collectDeceasedAncestors(db *sql.DB, rootID int64) []deceasedTarget {
	seenMember := map[int64]bool{rootID: true}
	seenSpouse := map[int64]bool{}
	targets := []deceasedTarget{}
	queue := []int64{rootID}
	addMember := func(id int64) {
		if id > 0 && !seenMember[id] {
			seenMember[id] = true
			targets = append(targets, deceasedTarget{"member", id})
			queue = append(queue, id)
		}
	}
	resolved := dbpkg.ResolveSpouseLinkedMembers(db) // 同 expand：读时互证归一
	addSpouse := func(id int64) {
		if id > 0 && !seenSpouse[id] {
			seenSpouse[id] = true
			targets = append(targets, deceasedTarget{"spouse", id})
			// 配偶记录是族内成员时，其先辈一并向上
			addMember(resolved[id])
		}
	}
	for len(queue) > 0 {
		mid := queue[0]
		queue = queue[1:]
		var fatherID, motherID, motherSpouseID int64
		if db.QueryRow(`SELECT COALESCE(father_id,0), COALESCE(mother_id,0), COALESCE(mother_spouse_id,0) FROM members WHERE id = ?`, mid).
			Scan(&fatherID, &motherID, &motherSpouseID) != nil {
			continue
		}
		addMember(fatherID)
		addMember(motherID)
		addSpouse(motherSpouseID)
		adoptMother := "0"
		if tableHasColumn(db, "member_adoptions", "mother_spouse_id") {
			adoptMother = "COALESCE(mother_spouse_id,0)"
		}
		rows, err := db.Query(`SELECT COALESCE(father_id,0), COALESCE(mother_id,0), `+adoptMother+` FROM member_adoptions WHERE member_id = ?`, mid)
		if err == nil {
			for rows.Next() {
				var af, am, ams int64
				if rows.Scan(&af, &am, &ams) == nil {
					addMember(af)
					addMember(am)
					addSpouse(ams)
				}
			}
			rows.Close()
		}
	}
	return targets
}

// MarkAncestorsDeceased POST /api/members/:id/mark-ancestors-deceased 此人先辈全部已故。
// 房支理事：本人须在本房支，先辈中其他房支者不写入、计入 excluded 明示（dry-run 同口径）。
func (h *MemberHandler) MarkAncestorsDeceased(c *gin.Context) {
	id, ok := parseIDParam(c)
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "id 无效"})
		return
	}
	bid, ok := deceasedScopeOr403(c, h.DB)
	if !ok {
		return
	}
	if bid > 0 {
		if tbid, exists := deceasedTargetBranchID(h.DB, deceasedTarget{"member", id}); !exists || tbid != bid {
			c.JSON(http.StatusForbidden, gin.H{"error": "无权修改其他房支成员"})
			return
		}
	}
	var exists int
	if h.DB.QueryRow(`SELECT COUNT(*) FROM members WHERE id = ?`, id).Scan(&exists) != nil || exists == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "成员不存在"})
		return
	}
	var body struct {
		DryRun bool `json:"dry_run"`
	}
	_ = c.ShouldBindJSON(&body)
	uid, uname := currentUser(c)
	res, err := applyMarkDeceased(h.DB, collectDeceasedAncestors(h.DB, id), body.DryRun, bid, uid, uname, "先辈全部设为已故")
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, res)
}

// MarkDeceasedBeforeGeneration POST /api/members/mark-deceased-before-generation
// {generation: N, dry_run: bool} 世代数 < N（不含 N 世）的成员及其配偶记录全部设已故。
func (h *MemberHandler) MarkDeceasedBeforeGeneration(c *gin.Context) {
	var body struct {
		Generation int  `json:"generation"`
		DryRun     bool `json:"dry_run"`
	}
	if err := c.ShouldBindJSON(&body); err != nil || body.Generation < 2 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "generation 须为 ≥2 的整数（N 世之前，不含 N 世）"})
		return
	}
	// 房支理事仅本房支；解析不到房支直接 403（fail-closed），
	// 不能把 elderBranchID 的 0 当「不限制」批量写全部房支。
	bid, ok := deceasedScopeOr403(c, h.DB)
	if !ok {
		return
	}
	targets := []deceasedTarget{}
	q := `SELECT id FROM members WHERE generation >= 1 AND generation < ?`
	args := []interface{}{body.Generation}
	if bid > 0 {
		q += ` AND branch_id = ?`
		args = append(args, bid)
	}
	rows, err := h.DB.Query(q, args...)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	for rows.Next() {
		var id int64
		if rows.Scan(&id) == nil {
			targets = append(targets, deceasedTarget{"member", id})
		}
	}
	rows.Close()
	sq := `SELECT s.id FROM spouses s JOIN members m ON m.id = s.member_id WHERE m.generation >= 1 AND m.generation < ?`
	if bid > 0 {
		sq += ` AND m.branch_id = ?`
	}
	srows, err := h.DB.Query(sq, args...)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	for srows.Next() {
		var id int64
		if srows.Scan(&id) == nil {
			targets = append(targets, deceasedTarget{"spouse", id})
		}
	}
	srows.Close()
	uid, uname := currentUser(c)
	res, err := applyMarkDeceased(h.DB, targets, body.DryRun, bid, uid, uname, "世代批量设为已故")
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"generation": body.Generation, "dry_run": res.DryRun,
		"updated": res.Updated, "skipped": res.Skipped,
		"members_updated": res.MembersUpdated, "spouses_updated": res.SpousesUpdated,
		"members_skipped": res.MembersSkipped, "spouses_skipped": res.SpousesSkipped,
		"excluded": res.Excluded, "members_excluded": res.MembersExcluded, "spouses_excluded": res.SpousesExcluded,
	})
}

// MarkSpouseDeceased POST /api/spouses/:id/mark-deceased
func (h *SpouseHandler) MarkSpouseDeceased(c *gin.Context) {
	id, ok := parseIDParam(c)
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "id 无效"})
		return
	}
	mid := spouseMemberID(h.DB, id)
	if mid == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "配偶不存在"})
		return
	}
	bid, ok := deceasedScopeOr403(c, h.DB)
	if !ok {
		return
	}
	if bid > 0 {
		if tbid, exists := deceasedTargetBranchID(h.DB, deceasedTarget{"spouse", id}); !exists || tbid != bid {
			c.JSON(http.StatusForbidden, gin.H{"error": "无权修改其他房支成员的配偶"})
			return
		}
	}
	uid, uname := currentUser(c)
	res, err := applyMarkDeceased(h.DB, []deceasedTarget{{"spouse", id}}, false, bid, uid, uname, "设为已故")
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, res)
}

// applyUnmarkDeceased 撤销已故：只清标记型（death_era='已故' 且公历/农历/干支皆空），
// 恢复在世；有具体去世日期或失考等其他标记的不动（计 skipped，前端提示去编辑里改）。
// 一人两记录同步，事务，逐条留修改前版本快照。
func applyUnmarkDeceased(db *sql.DB, targets []deceasedTarget, bid int64, uid int, uname string) (markResult, error) {
	res := markResult{}
	targets = filterDeceasedTargetsByBranch(db, expandLinkedCounterparts(db, targets), bid, &res)
	tx, err := db.Begin()
	if err != nil {
		return res, err
	}
	defer tx.Rollback()
	for _, t := range targets {
		table := "members"
		if t.kind == "spouse" {
			table = "spouses"
		}
		var greg, lunar, ganzhi, era string
		q := `SELECT COALESCE(death_gregorian,''), COALESCE(death_lunar,''), COALESCE(death_ganzhi,''), COALESCE(death_era,'') FROM ` + table + ` WHERE id = ?`
		if err := tx.QueryRow(q, t.id).Scan(&greg, &lunar, &ganzhi, &era); err != nil {
			continue
		}
		markerOnly := strings.TrimSpace(era) == "已故" &&
			strings.TrimSpace(greg) == "" && strings.TrimSpace(lunar) == "" && strings.TrimSpace(ganzhi) == ""
		if !markerOnly {
			res.Skipped++
			if t.kind == "member" {
				res.MembersSkipped++
			} else {
				res.SpousesSkipped++
			}
			continue
		}
		if t.kind == "member" {
			if old, e := fetchMemberRow(db, t.id); e == nil {
				if err := recordVersionTx(tx, "member", t.id, old, uid, uname, "撤销已故"); err != nil {
					return res, err
				}
			}
		} else {
			if old, e := fetchSpouseRow(db, t.id); e == nil && old != nil {
				if err := recordVersionTx(tx, "spouse", t.id, old, uid, uname, "撤销已故"); err != nil {
					return res, err
				}
			}
		}
		if _, err := tx.Exec(`UPDATE `+table+` SET death_era = '' WHERE id = ?`, t.id); err != nil {
			return res, err
		}
		res.Updated++
		if t.kind == "member" {
			res.MembersUpdated++
		} else {
			res.SpousesUpdated++
		}
	}
	if err := tx.Commit(); err != nil {
		return res, err
	}
	return res, nil
}

// UnmarkMemberDeceased POST /api/members/:id/unmark-deceased 撤销已故（点错恢复在世）
func (h *MemberHandler) UnmarkMemberDeceased(c *gin.Context) {
	id, ok := parseIDParam(c)
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "id 无效"})
		return
	}
	bid, ok := deceasedScopeOr403(c, h.DB)
	if !ok {
		return
	}
	if bid > 0 {
		if tbid, exists := deceasedTargetBranchID(h.DB, deceasedTarget{"member", id}); !exists || tbid != bid {
			c.JSON(http.StatusForbidden, gin.H{"error": "无权修改其他房支成员"})
			return
		}
	}
	var exists int
	if h.DB.QueryRow(`SELECT COUNT(*) FROM members WHERE id = ?`, id).Scan(&exists) != nil || exists == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "成员不存在"})
		return
	}
	uid, uname := currentUser(c)
	res, err := applyUnmarkDeceased(h.DB, []deceasedTarget{{"member", id}}, bid, uid, uname)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, res)
}

// UnmarkSpouseDeceased POST /api/spouses/:id/unmark-deceased
func (h *SpouseHandler) UnmarkSpouseDeceased(c *gin.Context) {
	id, ok := parseIDParam(c)
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "id 无效"})
		return
	}
	mid := spouseMemberID(h.DB, id)
	if mid == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "配偶不存在"})
		return
	}
	bid, ok := deceasedScopeOr403(c, h.DB)
	if !ok {
		return
	}
	if bid > 0 {
		if tbid, exists := deceasedTargetBranchID(h.DB, deceasedTarget{"spouse", id}); !exists || tbid != bid {
			c.JSON(http.StatusForbidden, gin.H{"error": "无权修改其他房支成员的配偶"})
			return
		}
	}
	uid, uname := currentUser(c)
	res, err := applyUnmarkDeceased(h.DB, []deceasedTarget{{"spouse", id}}, bid, uid, uname)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, res)
}
