package handler

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/gin-gonic/gin"
)

// 世代自动顺移回归测试（2026-12-25）：
// 用户场景：A=第1世 → 新增 B（当父亲）→ 把 A 的生父设为 B
// → 确认清单「B 第1世（不变）、A 第1世→第2世（子孙也 +1）」→ 确认后落库 B=1、A=2。

func newGenerationShiftRouter(h *MemberHandler) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("role", RoleSuperAdmin)
		c.Set("user_id", 1)
		c.Set("username", "tester")
		c.Next()
	})
	r.POST("/api/members/generation-preview", h.PreviewGenerationPlan)
	r.POST("/api/members", h.Create)
	r.PUT("/api/members/:id", h.Update)
	return r
}

func decodeGenerationPlan(t *testing.T, w *httptest.ResponseRecorder) GenerationPlan {
	t.Helper()
	var plan GenerationPlan
	if err := json.Unmarshal(w.Body.Bytes(), &plan); err != nil {
		t.Fatalf("顺移计划解析失败: %v（%s）", err, w.Body.String())
	}
	return plan
}

func planEntry(plan GenerationPlan, id int64) *GenerationChange {
	for i := range plan.Changes {
		if plan.Changes[i].ID == id {
			return &plan.Changes[i]
		}
	}
	return nil
}

// seedShiftUsers A(1世) → A2(2世) → A3(3世)；B(1世) 独立
func seedShiftUsers(t *testing.T, database *sql.DB) {
	t.Helper()
	mustExec(t, database, `INSERT INTO members (id, generation, surname, given_name, name, gender, father_id, record_type, clan_type) VALUES
		(1, 1, '李', '甲', '李甲', 1, 0, '内纪', '本生'),
		(2, 2, '李', '甲儿', '李甲儿', 1, 1, '内纪', '本生'),
		(3, 3, '李', '甲孙', '李甲孙', 1, 2, '内纪', '本生'),
		(4, 1, '李', '乙', '李乙', 1, 0, '内纪', '本生')`)
}

func putShiftMember(t *testing.T, r *gin.Engine, id int64, gen int, fatherID int64, given string) *httptest.ResponseRecorder {
	body := `{"id":` + strconv.FormatInt(id, 10) + `,"surname":"李","given_name":"` + given + `","name":"李` + given + `",
		"gender":1,"record_type":"内纪","clan_type":"本生","generation":` + strconv.Itoa(gen) + `,"father_id":` + strconv.FormatInt(fatherID, 10) + `}`
	return doMemberJSON(t, r, http.MethodPut, "/api/members/"+strconv.FormatInt(id, 10), body)
}

func previewShift(t *testing.T, r *gin.Engine, id int64, gen int, fatherID int64, given string) GenerationPlan {
	t.Helper()
	body := `{"id":` + strconv.FormatInt(id, 10) + `,"surname":"李","given_name":"` + given + `","name":"李` + given + `",
		"gender":1,"record_type":"内纪","clan_type":"本生","generation":` + strconv.Itoa(gen) + `,"father_id":` + strconv.FormatInt(fatherID, 10) + `}`
	w := doMemberJSON(t, r, http.MethodPost, "/api/members/generation-preview", body)
	if w.Code != http.StatusOK {
		t.Fatalf("预览失败: %d %s", w.Code, w.Body.String())
	}
	return decodeGenerationPlan(t, w)
}

// 用户例子：A=1世（子孙 2、3 世）→ 把生父设为 B（1世）→ B=1、A=2、子孙 3、4
func TestGenerationShiftUserStory(t *testing.T) {
	h, database := newGenerationTestEnv(t)
	seedShiftUsers(t, database)
	r := newGenerationShiftRouter(h)

	// 前端选生父后自动填的世代是 2（B 1世 + 1）；预览应给出 A 1→2、A2 2→3、A3 3→4
	plan := previewShift(t, r, 1, 2, 4, "甲")
	if !plan.Conflict {
		t.Fatalf("应检测到顺移：%s", mustJSON(plan))
	}
	if plan.SelfGeneration != 2 {
		t.Fatalf("SelfGeneration = %d，want 2", plan.SelfGeneration)
	}
	if e := planEntry(plan, 4); e == nil || e.Changed || e.Relation != "父" || e.To != 1 {
		t.Fatalf("清单里应有「父 李乙 第1世（不变）」：%s", mustJSON(e))
	}
	if e := planEntry(plan, 1); e == nil || !e.Changed || e.From != 1 || e.To != 2 || e.Relation != "本人" {
		t.Fatalf("清单里应有「本人 李甲 1→2」：%s", mustJSON(e))
	}
	if e := planEntry(plan, 2); e == nil || !e.Changed || e.From != 2 || e.To != 3 {
		t.Fatalf("清单里应有「子 李甲儿 2→3」：%s", mustJSON(e))
	}
	if e := planEntry(plan, 3); e == nil || !e.Changed || e.From != 3 || e.To != 4 {
		t.Fatalf("清单里应有「孙 李甲孙 3→4」：%s", mustJSON(e))
	}
	// 预览不写库
	if got := memberGeneration(t, database, 1); got != 1 {
		t.Fatalf("预览把库里 A 世代改了：%d", got)
	}

	// 确认后保存：落库 B=1、A=2、A2=3、A3=4
	w := putShiftMember(t, r, 1, 2, 4, "甲")
	if w.Code != http.StatusOK {
		t.Fatalf("保存失败: %d %s", w.Code, w.Body.String())
	}
	want := map[int64]int{1: 2, 2: 3, 3: 4, 4: 1}
	for id, g := range want {
		if got := memberGeneration(t, database, id); got != g {
			t.Fatalf("成员 %d 世代 = %d，want %d", id, got, g)
		}
	}
	var resp Member
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if len(resp.GenerationChanges) == 0 {
		t.Fatalf("保存响应应带 generation_changes：%s", w.Body.String())
	}
}

// 父/母世代冲突（本人世代没改，只把生父改成同世的 B）→ 以 B 为根整支重排
func TestGenerationShiftParentConflict(t *testing.T) {
	h, database := newGenerationTestEnv(t)
	seedShiftUsers(t, database)
	r := newGenerationShiftRouter(h)

	plan := previewShift(t, r, 1, 1, 4, "甲")
	if !plan.Conflict {
		t.Fatalf("父世代 1 >= 子世代 1 应判定冲突：%s", mustJSON(plan))
	}
	if e := planEntry(plan, 4); e == nil || e.To != 1 || !e.Root {
		t.Fatalf("重排根 B 应保持 1 世且标 root：%s", mustJSON(e))
	}
	if e := planEntry(plan, 1); e == nil || e.To != 2 {
		t.Fatalf("A 应顺移到 2 世：%s", mustJSON(e))
	}
	w := putShiftMember(t, r, 1, 1, 4, "甲")
	if w.Code != http.StatusOK {
		t.Fatalf("保存失败: %d %s", w.Code, w.Body.String())
	}
	if got := memberGeneration(t, database, 1); got != 2 {
		t.Fatalf("A 世代 = %d，want 2", got)
	}
	if got := memberGeneration(t, database, 2); got != 3 {
		t.Fatalf("A2 世代 = %d，want 3", got)
	}
	if got := memberGeneration(t, database, 3); got != 4 {
		t.Fatalf("A3 世代 = %d，want 4", got)
	}
	if got := memberGeneration(t, database, 4); got != 1 {
		t.Fatalf("B 世代 = %d，want 1", got)
	}
}

// 父世代比子高（B=5 世、A=1 世）→ 父以子孙树最上层为锚（1 世），A 顺移 2 世
func TestGenerationShiftParentHigherGeneration(t *testing.T) {
	h, database := newGenerationTestEnv(t)
	mustExec(t, database, `INSERT INTO members (id, generation, surname, given_name, name, gender, father_id, record_type, clan_type) VALUES
		(1, 1, '李', '甲', '李甲', 1, 0, '内纪', '本生'),
		(2, 2, '李', '甲儿', '李甲儿', 1, 1, '内纪', '本生'),
		(4, 5, '李', '乙', '李乙', 1, 0, '内纪', '本生')`)
	r := newGenerationShiftRouter(h)

	plan := previewShift(t, r, 1, 1, 4, "甲")
	if !plan.Conflict {
		t.Fatalf("父 5 世 >= 子 1 世应判定冲突：%s", mustJSON(plan))
	}
	if e := planEntry(plan, 4); e == nil || e.From != 5 || e.To != 1 {
		t.Fatalf("B 应从 5 世顺到 1 世（子树最上层）：%s", mustJSON(e))
	}
	if e := planEntry(plan, 1); e == nil || e.To != 2 {
		t.Fatalf("A 应顺移到 2 世：%s", mustJSON(e))
	}
	w := putShiftMember(t, r, 1, 1, 4, "甲")
	if w.Code != http.StatusOK {
		t.Fatalf("保存失败: %d %s", w.Code, w.Body.String())
	}
	if got := memberGeneration(t, database, 4); got != 1 {
		t.Fatalf("B 世代 = %d，want 1", got)
	}
	if got := memberGeneration(t, database, 1); got != 2 {
		t.Fatalf("A 世代 = %d，want 2", got)
	}
	if got := memberGeneration(t, database, 2); got != 3 {
		t.Fatalf("A2 世代 = %d，want 3", got)
	}
}

// 正常情况（父世代 < 子世代）→ 不改动、无顺移
func TestGenerationShiftNoConflict(t *testing.T) {
	h, database := newGenerationTestEnv(t)
	mustExec(t, database, `INSERT INTO members (id, generation, surname, given_name, name, gender, father_id, record_type, clan_type) VALUES
		(1, 4, '李', '甲', '李甲', 1, 0, '内纪', '本生'),
		(2, 5, '李', '甲儿', '李甲儿', 1, 1, '内纪', '本生'),
		(4, 3, '李', '乙', '李乙', 1, 0, '内纪', '本生')`)
	r := newGenerationShiftRouter(h)

	plan := previewShift(t, r, 1, 4, 4, "甲")
	if plan.Conflict || len(plan.Changes) != 0 {
		t.Fatalf("父 3 世 < 子 4 世不应有顺移：%s", mustJSON(plan))
	}
	w := putShiftMember(t, r, 1, 4, 4, "甲")
	if w.Code != http.StatusOK {
		t.Fatalf("保存失败: %d %s", w.Code, w.Body.String())
	}
	want := map[int64]int{1: 4, 2: 5, 4: 3}
	for id, g := range want {
		if got := memberGeneration(t, database, id); got != g {
			t.Fatalf("成员 %d 世代 = %d，want %d", id, got, g)
		}
	}
	var resp Member
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if len(resp.GenerationChanges) != 0 {
		t.Fatalf("不应返回顺移清单：%s", w.Body.String())
	}
}

// 只改名字等其它字段：老数据（即使世代不一致）也不动
func TestGenerationShiftOnlyWhenGenerationOrParentsChange(t *testing.T) {
	h, database := newGenerationTestEnv(t)
	mustExec(t, database, `INSERT INTO members (id, generation, surname, given_name, name, gender, father_id, record_type, clan_type) VALUES
		(1, 5, '李', '甲', '李甲', 1, 0, '内纪', '本生'),
		(2, 2, '李', '甲儿', '李甲儿', 1, 1, '内纪', '本生'),
		(4, 1, '李', '乙', '李乙', 1, 0, '内纪', '本生')`)
	r := newGenerationShiftRouter(h)

	// 世代 5、父 1 都不改，只改名字
	plan := previewShift(t, r, 1, 5, 1, "甲改")
	if plan.Conflict || len(plan.Changes) != 0 {
		t.Fatalf("只改名字不应触发顺移：%s", mustJSON(plan))
	}
	w := putShiftMember(t, r, 1, 5, 1, "甲改")
	if w.Code != http.StatusOK {
		t.Fatalf("保存失败: %d %s", w.Code, w.Body.String())
	}
	if got := memberGeneration(t, database, 1); got != 5 {
		t.Fatalf("A 世代被改：%d", got)
	}
	if got := memberGeneration(t, database, 2); got != 2 {
		t.Fatalf("老数据 A2 世代被连带改：%d", got)
	}
	if got := memberGeneration(t, database, 4); got != 1 {
		t.Fatalf("旁支 B 世代被改：%d", got)
	}
}

// 子树之外的成员不被连带改；record_type 不改
func TestGenerationShiftDoesNotTouchUnrelated(t *testing.T) {
	h, database := newGenerationTestEnv(t)
	seedShiftUsers(t, database)
	mustExec(t, database, `INSERT INTO members (id, generation, surname, given_name, name, gender, father_id, record_type, clan_type) VALUES
		(10, 1, '李', '旁一', '李旁一', 1, 0, '内纪', '本生'),
		(11, 2, '李', '旁二', '李旁二', 1, 10, '内纪', '本生'),
		(12, 0, '王', '外祖', '王外祖', 1, 0, '外纪', '本生'),
		(13, 2, '王', '外甥', '王外甥', 1, 12, '外纪', '本生')`)
	r := newGenerationShiftRouter(h)

	w := putShiftMember(t, r, 1, 1, 4, "甲")
	if w.Code != http.StatusOK {
		t.Fatalf("保存失败: %d %s", w.Code, w.Body.String())
	}
	for id, g := range map[int64]int{10: 1, 11: 2, 12: 0, 13: 2} {
		if got := memberGeneration(t, database, id); got != g {
			t.Fatalf("无关系成员 %d 世代被连带改：%d，want %d", id, got, g)
		}
	}
	var rt string
	if err := database.QueryRow(`SELECT record_type FROM members WHERE id = 12`).Scan(&rt); err != nil {
		t.Fatal(err)
	}
	if rt != "外纪" {
		t.Fatalf("record_type 被改：%s", rt)
	}
}

// 父没有世代（内纪 0，历史脏数据）→ 按子世代 - 1，最低 1 世
func TestGenerationShiftParentWithoutGeneration(t *testing.T) {
	h, database := newGenerationTestEnv(t)
	mustExec(t, database, `INSERT INTO members (id, generation, surname, given_name, name, gender, father_id, record_type, clan_type) VALUES
		(1, 1, '李', '甲', '李甲', 1, 0, '内纪', '本生'),
		(4, 0, '李', '乙', '李乙', 1, 0, '内纪', '本生')`)
	r := newGenerationShiftRouter(h)

	plan := previewShift(t, r, 1, 1, 4, "甲")
	if !plan.Conflict {
		t.Fatalf("父无世代应判定冲突：%s", mustJSON(plan))
	}
	if e := planEntry(plan, 4); e == nil || e.To != 1 {
		t.Fatalf("无世代父应补成 1 世：%s", mustJSON(e))
	}
	w := putShiftMember(t, r, 1, 1, 4, "甲")
	if w.Code != http.StatusOK {
		t.Fatalf("保存失败: %d %s", w.Code, w.Body.String())
	}
	if got := memberGeneration(t, database, 4); got != 1 {
		t.Fatalf("B 世代 = %d，want 1", got)
	}
	if got := memberGeneration(t, database, 1); got != 2 {
		t.Fatalf("A 世代 = %d，want 2", got)
	}
}

// 新增成员时把生父世代填得比父低 → 后端也整支重排（前端绕不过去）
func TestCreateChildGenerationShift(t *testing.T) {
	h, database := newGenerationTestEnv(t)
	mustExec(t, database, `INSERT INTO members (id, generation, surname, given_name, name, gender, father_id, record_type, clan_type) VALUES
		(1, 5, '李', '乙', '李乙', 1, 0, '内纪', '本生'),
		(2, 6, '李', '乙儿', '李乙儿', 1, 1, '内纪', '本生')`)
	r := newGenerationShiftRouter(h)

	body := `{"surname":"李","given_name":"丙","gender":1,"record_type":"内纪","clan_type":"本生","generation":1,"father_id":1}`
	w := doMemberJSON(t, r, http.MethodPost, "/api/members", body)
	if w.Code != http.StatusOK {
		t.Fatalf("新增失败: %d %s", w.Code, w.Body.String())
	}
	var created Member
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	// 新成员应以 2 世落库，父 1 世（子树最上层 1 世）、父的另一个儿子 6 世 → 2 世
	if got := memberGeneration(t, database, created.ID); got != 2 {
		t.Fatalf("新成员世代 = %d，want 2", got)
	}
	if got := memberGeneration(t, database, 1); got != 1 {
		t.Fatalf("父 B 世代 = %d，want 1", got)
	}
	if got := memberGeneration(t, database, 2); got != 2 {
		t.Fatalf("父的另一个儿子世代 = %d，want 2", got)
	}
	if len(created.GenerationChanges) == 0 {
		t.Fatalf("新增响应应带 generation_changes：%s", w.Body.String())
	}
}

func mustJSON(v interface{}) string {
	b, _ := json.Marshal(v)
	return string(b)
}
