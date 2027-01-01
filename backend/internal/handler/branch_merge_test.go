package handler

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

// PR #8 后续：同名房支合并 dry-run 预览确认 + 目标可选择。
// 旧迁移多建同名房支、成员归到新房支时，把源房支并入选定的同名目标：
// dry_run 只预览不写库；执行事务内改指成员/子房支/素材/采集后删源房支。

func mergeBranchCall(t *testing.T, database *sql.DB, srcID, targetID int64, dryRun bool) (int, map[string]interface{}) {
	t.Helper()
	h := &BranchHandler{DB: database}
	body := fmt.Sprintf(`{"target_id":%d,"dry_run":%v}`, targetID, dryRun)
	req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/branches/%d/merge", srcID), strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := callHandlerWithParams(h.Merge, req, gin.Params{{Key: "id", Value: fmt.Sprint(srcID)}})
	var out map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatalf("合并响应解析失败 %d: %v %s", w.Code, err, w.Body.String())
	}
	return w.Code, out
}

func branchField(t *testing.T, database *sql.DB, q string, args ...interface{}) interface{} {
	t.Helper()
	var v interface{}
	if err := database.QueryRow(q, args...).Scan(&v); err != nil {
		t.Fatalf("查询失败 %s: %v", q, err)
	}
	return v
}

func TestBranchMergeDryRunPreviewAndSelectableTarget(t *testing.T) {
	_, database := newGenerationTestEnv(t)
	// 源：1 长房（顶级，旧迁移多建）；两个同名候选目标：2 长房（在 3 下）、
	// 8 长房（在 9 下）——目标必须可选择，不能默认取第一个。
	// 源子房支 4 长长房 -> 5 长次房、7 长房（同名下级，目标不能选它）。
	mustExec(t, database, `INSERT INTO branches (id, name, subtitle, remark, parent_id, path, level) VALUES
		(1, '长房', '廷玉公', '源备注', 0, '1', 1),
		(3, '宗谱房', '', '', 0, '3', 1),
		(2, '长房', '正房', '', 3, '3.2', 2),
		(9, '三房', '', '', 0, '9', 1),
		(8, '长房', '选定目标', '', 9, '9.8', 2),
		(4, '长长房', '', '', 1, '1.4', 2),
		(5, '长次房', '', '', 4, '1.4.5', 3),
		(7, '长房', '', '', 4, '1.4.7', 3),
		(6, '二长房', '', '', 2, '3.2.6', 3)`)
	mustExec(t, database, `INSERT INTO members (id, generation, surname, given_name, name, gender, branch_id, branch, record_type, clan_type) VALUES
		(101, 10, '某', '甲', '某甲', 1, 1, '长房', '内纪', '本生'),
		(102, 10, '某', '乙', '某乙', 1, 1, '长房', '内纪', '本生'),
		(103, 10, '某', '丙', '某丙', 1, 2, '长房', '内纪', '本生'),
		(104, 11, '某', '丁', '某丁', 1, 4, '长长房', '内纪', '本生')`)
	mustExec(t, database, `INSERT INTO media_assets (path, branch_id) VALUES ('/a.jpg', 1)`)
	mustExec(t, database, `INSERT INTO collect_submissions (token, branch_id, branch, branch_key) VALUES ('tok', 1, '长房', 'id:1')`)
	// 旧记录：branch_id 缺失但 branch_key 仍指向源房支 id，也应归到目标房支
	mustExec(t, database, `INSERT INTO collect_submissions (token, branch_id, branch, branch_key) VALUES ('tok2', 0, '长房', 'id:1')`)
	// 提交人房支名带首尾空格：合并后按目标房支名归一（owner_branch 需单独更新）
	mustExec(t, database, `INSERT INTO collect_relatives (branch_id, branch, owner_branch) VALUES (1, '长房', ' 长房 ')`)
	// 房支改过名：branch / owner_branch 还是旧文本，branch_id 仍指向源房支，也要归一
	mustExec(t, database, `INSERT INTO collect_relatives (branch_id, branch, owner_branch) VALUES (1, '旧长房', '旧长房')`)

	// 校验：不同名 / 目标是源下级 / 自合并 / 目标不存在
	if code, _ := mergeBranchCall(t, database, 1, 3, true); code != http.StatusBadRequest {
		t.Fatalf("不同名合并应 400，实际 %d", code)
	}
	if code, _ := mergeBranchCall(t, database, 1, 7, true); code != http.StatusBadRequest {
		t.Fatalf("目标为源下级应 400，实际 %d", code)
	}
	if code, _ := mergeBranchCall(t, database, 1, 1, true); code != http.StatusBadRequest {
		t.Fatalf("自合并应 400，实际 %d", code)
	}
	if code, _ := mergeBranchCall(t, database, 1, 999, true); code != http.StatusNotFound {
		t.Fatalf("目标不存在应 404，实际 %d", code)
	}

	// dry-run 预览两个候选目标：计数正确且不写库
	for _, target := range []int64{2, 8} {
		code, preview := mergeBranchCall(t, database, 1, target, true)
		if code != http.StatusOK {
			t.Fatalf("dry-run 目标 %d 应 200，实际 %d %v", target, code, preview)
		}
		if preview["dry_run"] != true || preview["can_merge"] != true ||
			preview["members"] != float64(2) || preview["children"] != float64(1) ||
			preview["descendant_branches"] != float64(3) ||
			preview["media_assets"] != float64(1) ||
			preview["collect_submissions"] != float64(2) ||
			preview["collect_relatives"] != float64(2) ||
			preview["source_subtitle"] != "廷玉公" || preview["source_remark"] != "源备注" {
			t.Fatalf("dry-run 预览不正确（目标 %d）: %v", target, preview)
		}
	}
	if n := branchField(t, database, `SELECT COUNT(*) FROM branches WHERE id=1`); n != int64(1) {
		t.Fatalf("dry-run 不应删源房支，count=%v", n)
	}
	if bid := branchField(t, database, `SELECT branch_id FROM members WHERE id=101`); bid != int64(1) {
		t.Fatalf("dry-run 不应改成员归属，branch_id=%v", bid)
	}

	// 执行合并到选定的 8（不是第一个候选 2）
	code, res := mergeBranchCall(t, database, 1, 8, false)
	if code != http.StatusOK || res["ok"] != true {
		t.Fatalf("执行合并应成功，实际 %d %v", code, res)
	}
	if n := branchField(t, database, `SELECT COUNT(*) FROM branches WHERE id=1`); n != int64(0) {
		t.Fatalf("源房支应已删除，count=%v", n)
	}
	for _, mid := range []int64{101, 102} {
		if bid := branchField(t, database, `SELECT branch_id FROM members WHERE id=?`, mid); bid != int64(8) {
			t.Fatalf("成员 %d 应归入选定目标 8，实际 %v", mid, bid)
		}
	}
	if bid := branchField(t, database, `SELECT branch_id FROM members WHERE id=103`); bid != int64(2) {
		t.Fatalf("未选目标 2 的成员不应被动，实际 %v", bid)
	}
	// 子房支改挂 + 后代 path/level 顺移
	if pid := branchField(t, database, `SELECT parent_id FROM branches WHERE id=4`); pid != int64(8) {
		t.Fatalf("子房支 4 应改挂 8，实际 parent=%v", pid)
	}
	if p := branchField(t, database, `SELECT path FROM branches WHERE id=4`); p != "9.8.4" {
		t.Fatalf("子房支 4 path 应 9.8.4，实际 %v", p)
	}
	if p := branchField(t, database, `SELECT path FROM branches WHERE id=5`); p != "9.8.4.5" {
		t.Fatalf("后代 5 path 应 9.8.4.5，实际 %v", p)
	}
	if lv := branchField(t, database, `SELECT level FROM branches WHERE id=5`); lv != int64(4) {
		t.Fatalf("后代 5 level 应 4，实际 %v", lv)
	}
	if p := branchField(t, database, `SELECT path FROM branches WHERE id=7`); p != "9.8.4.7" {
		t.Fatalf("后代 7 path 应 9.8.4.7，实际 %v", p)
	}
	// 素材/采集引用改指，采集 branch 文本同步
	if bid := branchField(t, database, `SELECT branch_id FROM media_assets`); bid != int64(8) {
		t.Fatalf("素材应改指 8，实际 %v", bid)
	}
	if n := branchField(t, database, `SELECT COUNT(*) FROM collect_submissions WHERE branch_id=8`); n != int64(2) {
		t.Fatalf("采集提交应全部改指 8，实际 %v", n)
	}
	if n := branchField(t, database, `SELECT COUNT(*) FROM collect_submissions WHERE branch_id=0`); n != int64(0) {
		t.Fatalf("不应残留 branch_id=0 的采集提交，实际 %v", n)
	}
	// ⚠️ 合并后 branch_key 必须从 id:源 改为 id:目标（否则审核去重仍按旧房支）
	if k := branchField(t, database, `SELECT DISTINCT branch_key FROM collect_submissions`); k != "id:8" {
		t.Fatalf("采集提交 branch_key 应更新为 id:8，实际 %v", k)
	}
	if b := branchField(t, database, `SELECT DISTINCT branch FROM collect_submissions`); b != "长房" {
		t.Fatalf("采集提交 branch 文本应为长房，实际 %v", b)
	}
	if n := branchField(t, database, `SELECT COUNT(*) FROM collect_relatives WHERE branch_id=8`); n != int64(2) {
		t.Fatalf("采集亲属应全部改指 8，实际 %v", n)
	}
	// ⚠️ 提交人房支名（owner_branch）也要按目标房支名归一，不能残留源房支写法
	if n := branchField(t, database, `SELECT COUNT(*) FROM collect_relatives WHERE owner_branch='长房'`); n != int64(2) {
		t.Fatalf("采集亲属 owner_branch 应全部更新为长房，实际 %v", n)
	}
}

func TestBranchMergeChildNameConflictBlocksExecute(t *testing.T) {
	_, database := newGenerationTestEnv(t)
	// 源子房支「长长房」与目标下已有子房支同名：预览列冲突，执行 409 不写库
	mustExec(t, database, `INSERT INTO branches (id, name, subtitle, parent_id, path, level) VALUES
		(1, '长房', '', 0, '1', 1),
		(3, '宗谱房', '', 0, '3', 1),
		(2, '长房', '', 3, '3.2', 2),
		(4, '长长房', '', 1, '1.4', 2),
		(6, '长长房', '', 2, '3.2.6', 3)`)
	mustExec(t, database, `INSERT INTO members (id, generation, surname, given_name, name, gender, branch_id, branch, record_type, clan_type) VALUES
		(101, 10, '某', '甲', '某甲', 1, 1, '长房', '内纪', '本生')`)

	code, preview := mergeBranchCall(t, database, 1, 2, true)
	if code != http.StatusOK || preview["can_merge"] != false {
		t.Fatalf("冲突 dry-run 应 200 且 can_merge=false，实际 %d %v", code, preview)
	}
	conflicts, _ := preview["conflicts"].([]interface{})
	if len(conflicts) != 1 || conflicts[0] != "长长房" {
		t.Fatalf("conflicts 应为 [长长房]，实际 %v", preview["conflicts"])
	}

	code, res := mergeBranchCall(t, database, 1, 2, false)
	if code != http.StatusConflict {
		t.Fatalf("冲突执行应 409，实际 %d %v", code, res)
	}
	if n := branchField(t, database, `SELECT COUNT(*) FROM branches WHERE id=1`); n != int64(1) {
		t.Fatalf("冲突执行不应删源房支，count=%v", n)
	}
	if bid := branchField(t, database, `SELECT branch_id FROM members WHERE id=101`); bid != int64(1) {
		t.Fatalf("冲突执行不应改成员归属，branch_id=%v", bid)
	}
	if pid := branchField(t, database, `SELECT parent_id FROM branches WHERE id=4`); pid != int64(1) {
		t.Fatalf("冲突执行不应改挂子房支，parent=%v", pid)
	}
}
