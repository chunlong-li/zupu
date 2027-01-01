package handler

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestMarkDeceasedAndPublicStats(t *testing.T) {
	h, database := newGenerationTestEnv(t)
	database.Exec(`ALTER TABLE member_adoptions ADD COLUMN mother_spouse_id INTEGER DEFAULT 0`)
	database.Exec(`ALTER TABLE spouses ADD COLUMN linked_member_id INTEGER DEFAULT 0`)
	// 虚构数据：18世敬字辈在世两人（最高辈），17世一人只有 death_lunar（应判已故），
	// 19世一人具体卒年，20世子辈（生父18世、生母配偶记录、嗣父19世+嗣母配偶记录）
	mustExec(t, database, `INSERT INTO members (id, generation, generation_word, surname, given_name, name, gender, father_id, mother_spouse_id, record_type, clan_type, death_lunar, death_gregorian) VALUES
		(1, 17, '心', '某', '祖甲', '某祖甲', 1, 0, 0, '内纪', '本生', '农历卒', ''),
		(2, 18, '敬', '某', '父甲', '某父甲', 1, 1, 0, '内纪', '本生', '', ''),
		(3, 18, '敬', '某', '叔甲', '某叔甲', 1, 1, 0, '内纪', '本生', '', ''),
		(4, 19, '纯', '某', '嗣父甲', '某嗣父甲', 1, 2, 0, '内纪', '本生', '', '2001'),
		(5, 20, '良', '某', '子甲', '某子甲', 1, 2, 11, '内纪', '嗣子', '', '')`)
	mustExec(t, database, `INSERT INTO spouses (id, member_id, surname, name, type) VALUES
		(11, 2, '王', '王氏', '正配'),
		(12, 4, '李', '李氏', '正配')`)
	mustExec(t, database, `INSERT INTO member_adoptions (member_id, father_id, mother_spouse_id, kind) VALUES (5, 4, 12, '嗣父')`)

	// 公开 stats（无需登录）不得返回在世最高辈分姓名/字辈：
	// 看板登录后用成员列表本地计算（frontend/tests/oldestLiving.test.mjs）。
	// 在世口径仍须统一：17世只有农历卒年不算在世 → alive 只含 18 世两人与 20 世子辈
	// 与其在世配偶（11、12）共 6 人。
	w := callHandler(h.Stats, httptest.NewRequest(http.MethodGet, "/api/members/stats", nil))
	var stats map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &stats); err != nil {
		t.Fatalf("stats 解析失败: %v %s", err, w.Body.String())
	}
	for _, k := range []string{"oldest_living_generation", "oldest_living_words", "oldest_living_members"} {
		if _, ok := stats[k]; ok {
			t.Fatalf("公开 stats 不应含 %s: %s", k, w.Body.String())
		}
	}
	if stats["alive"].(float64) != 5 {
		t.Fatalf("alive=%v want 5（17世农历卒不算在世）", stats["alive"])
	}

	era := func(table string, id int64) string {
		var e string
		database.QueryRow(`SELECT COALESCE(death_era,'') FROM `+table+` WHERE id=?`, id).Scan(&e)
		return e
	}

	// 先辈 dry-run：不落库；计数含生父2、生母配偶11、嗣父4(已故跳过)、嗣母配偶12、祖父1(已故跳过)
	body := bytes.NewBufferString(`{"dry_run":true}`)
	w = callHandlerWithParams(h.MarkAncestorsDeceased, httptest.NewRequest(http.MethodPost, "/x", body), gin.Params{{Key: "id", Value: "5"}})
	var res markResult
	json.Unmarshal(w.Body.Bytes(), &res)
	if res.MembersUpdated != 1 || res.SpousesUpdated != 2 || res.Skipped != 2 {
		t.Fatalf("ancestors dry-run=%+v want members1 spouses2 skipped2", res)
	}
	if era("members", 2) != "" || era("spouses", 11) != "" {
		t.Fatalf("dry-run 不应落库")
	}
	// 先辈实执行
	body = bytes.NewBufferString(`{"dry_run":false}`)
	w = callHandlerWithParams(h.MarkAncestorsDeceased, httptest.NewRequest(http.MethodPost, "/x", body), gin.Params{{Key: "id", Value: "5"}})
	json.Unmarshal(w.Body.Bytes(), &res)
	if era("members", 2) != "已故" || era("spouses", 11) != "已故" || era("spouses", 12) != "已故" {
		t.Fatalf("先辈未设已故: 父=%q 母=%q 嗣母=%q", era("members", 2), era("spouses", 11), era("spouses", 12))
	}
	// 具体卒年保留不覆盖
	var greg string
	database.QueryRow(`SELECT death_gregorian FROM members WHERE id=4`).Scan(&greg)
	if greg != "2001" || era("members", 4) != "" {
		t.Fatalf("具体卒年被覆盖: greg=%q era=%q", greg, era("members", 4))
	}
	// 本人不受先辈操作影响
	if era("members", 5) != "" {
		t.Fatalf("本人不应被先辈操作设置")
	}

	// 世代批量：19世之前（<19）只剩叔甲(18)可设，19世嗣父不含
	body = bytes.NewBufferString(`{"generation":19,"dry_run":true}`)
	w = callHandler(h.MarkDeceasedBeforeGeneration, httptest.NewRequest(http.MethodPost, "/x", body))
	var batch map[string]interface{}
	json.Unmarshal(w.Body.Bytes(), &batch)
	if batch["members_updated"].(float64) != 1 {
		t.Fatalf("batch dry=%v want members_updated=1（仅叔甲）", batch)
	}
	body = bytes.NewBufferString(`{"generation":19,"dry_run":false}`)
	callHandler(h.MarkDeceasedBeforeGeneration, httptest.NewRequest(http.MethodPost, "/x", body))
	if era("members", 3) != "已故" {
		t.Fatalf("叔甲未设已故")
	}
	// 单人设置 + 重复设置跳过
	w = callHandlerWithParams(h.MarkMemberDeceased, httptest.NewRequest(http.MethodPost, "/x", nil), gin.Params{{Key: "id", Value: "5"}})
	json.Unmarshal(w.Body.Bytes(), &res)
	if res.Updated != 1 || era("members", 5) != "已故" {
		t.Fatalf("单人设置失败 res=%+v era=%q", res, era("members", 5))
	}
	w = callHandlerWithParams(h.MarkMemberDeceased, httptest.NewRequest(http.MethodPost, "/x", nil), gin.Params{{Key: "id", Value: "5"}})
	json.Unmarshal(w.Body.Bytes(), &res)
	if res.Updated != 0 || res.Skipped != 1 {
		t.Fatalf("重复设置应跳过 res=%+v", res)
	}
}

// 撤销已故：标记型可撤销恢复在世（一人两记录同步），具体卒年/失考标记不直接清
func TestUnmarkDeceased(t *testing.T) {
	h, database := newGenerationTestEnv(t)
	database.Exec(`ALTER TABLE member_adoptions ADD COLUMN mother_spouse_id INTEGER DEFAULT 0`)
	database.Exec(`ALTER TABLE spouses ADD COLUMN linked_member_id INTEGER DEFAULT 0`)
	mustExec(t, database, `INSERT INTO members (id, generation, surname, given_name, name, gender, record_type, clan_type, death_era, death_gregorian) VALUES
		(1, 20, '某', '甲', '某甲', 1, '内纪', '本生', '已故', ''),
		(2, 20, '某', '乙', '某乙', 2, '内纪', '本生', '', '2020'),
		(3, 20, '某', '丙', '某丙', 1, '内纪', '本生', '失考', '')`)
	// 某甲同时是某乙的配偶记录（linked），两记录都是标记型已故
	mustExec(t, database, `INSERT INTO spouses (id, member_id, surname, name, type, linked_member_id, death_era) VALUES
		(11, 2, '某', '某甲', '正配', 1, '已故'),
		(12, 1, '王', '王氏', '正配', 0, '已故')`)
	era := func(table string, id int64) string {
		var e string
		database.QueryRow(`SELECT COALESCE(death_era,'') FROM `+table+` WHERE id=?`, id).Scan(&e)
		return e
	}
	// 撤销成员某甲：成员+linked配偶记录同步清，王氏配偶记录不受影响
	w := callHandlerWithParams(h.UnmarkMemberDeceased, httptest.NewRequest(http.MethodPost, "/x", nil), gin.Params{{Key: "id", Value: "1"}})
	var res markResult
	json.Unmarshal(w.Body.Bytes(), &res)
	if res.Updated != 2 || era("members", 1) != "" || era("spouses", 11) != "" || era("spouses", 12) != "已故" {
		t.Fatalf("撤销同步失败 res=%+v m1=%q s11=%q s12=%q", res, era("members", 1), era("spouses", 11), era("spouses", 12))
	}
	// 具体卒年不直接清
	w = callHandlerWithParams(h.UnmarkMemberDeceased, httptest.NewRequest(http.MethodPost, "/x", nil), gin.Params{{Key: "id", Value: "2"}})
	json.Unmarshal(w.Body.Bytes(), &res)
	if res.Updated != 0 || res.Skipped < 1 {
		t.Fatalf("具体卒年不应撤销 res=%+v", res)
	}
	var greg string
	database.QueryRow(`SELECT COALESCE(death_gregorian,'') FROM members WHERE id=2`).Scan(&greg)
	if greg != "2020" {
		t.Fatalf("具体卒年被清 greg=%q", greg)
	}
	// 失考标记不直接清
	w = callHandlerWithParams(h.UnmarkMemberDeceased, httptest.NewRequest(http.MethodPost, "/x", nil), gin.Params{{Key: "id", Value: "3"}})
	json.Unmarshal(w.Body.Bytes(), &res)
	if res.Updated != 0 || era("members", 3) != "失考" {
		t.Fatalf("失考不应撤销 res=%+v era=%q", res, era("members", 3))
	}
	// 配偶端点撤销王氏
	sh := &SpouseHandler{DB: database}
	w = callHandlerWithParams(sh.UnmarkSpouseDeceased, httptest.NewRequest(http.MethodPost, "/x", nil), gin.Params{{Key: "id", Value: "12"}})
	json.Unmarshal(w.Body.Bytes(), &res)
	if res.Updated != 1 || era("spouses", 12) != "" {
		t.Fatalf("配偶撤销失败 res=%+v era=%q", res, era("spouses", 12))
	}
}

// callDeceasedAs 以指定角色/房支调用已故端点（权限测试用）
func callDeceasedAs(role, branch string, h gin.HandlerFunc, req *http.Request, params gin.Params) *httptest.ResponseRecorder {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = req
	c.Params = params
	c.Set("role", role)
	c.Set("branch", branch)
	c.Set("username", "tester")
	c.Set("user_id", 1)
	h(c)
	return w
}

// 房支权限：批量只写本支、解析不到房支 fail-closed、先辈跨支不写计 excluded、
// 单人跨支 403、一人两记录对应记录跨支不连带、无房支理事不限制（与全站口径一致）。
func TestMarkDeceasedBranchPermissions(t *testing.T) {
	h, database := newGenerationTestEnv(t)
	mustExec(t, database, `INSERT INTO branches (id, name) VALUES (1, '甲支'), (2, '乙支')`)
	// 1 祖父甲支17世 / 2 父乙支18世（父=1）/ 5 子甲支20世（父=2，母配偶记录11挂2名下）
	// 3 乙支17世 / 4 甲支17世（批量对象）/ 6 甲支女20世 / 7 乙支夫20世，配偶记录12挂7名下 linked=6
	mustExec(t, database, `INSERT INTO members (id, generation, surname, given_name, name, gender, father_id, mother_spouse_id, branch_id, record_type, clan_type) VALUES
		(1, 17, '某', '祖甲', '某祖甲', 1, 0, 0, 1, '内纪', '本生'),
		(2, 18, '某', '父乙', '某父乙', 1, 1, 0, 2, '内纪', '本生'),
		(3, 17, '某', '叔乙', '某叔乙', 1, 0, 0, 2, '内纪', '本生'),
		(4, 17, '某', '叔甲', '某叔甲', 1, 0, 0, 1, '内纪', '本生'),
		(5, 20, '某', '子甲', '某子甲', 1, 2, 11, 1, '内纪', '本生'),
		(6, 20, '某', '女甲', '某女甲', 2, 0, 0, 1, '内纪', '本生'),
		(7, 20, '某', '夫乙', '某夫乙', 1, 0, 0, 2, '内纪', '本生')`)
	mustExec(t, database, `INSERT INTO spouses (id, member_id, surname, name, type, linked_member_id) VALUES
		(11, 2, '王', '王氏', '正配', 0),
		(12, 7, '某', '某女甲', '正配', 6),
		(13, 4, '李', '李氏', '正配', 0),
		(14, 3, '赵', '赵氏', '正配', 0)`)
	era := func(table string, id int64) string {
		var e string
		database.QueryRow(`SELECT COALESCE(death_era,'') FROM `+table+` WHERE id=?`, id).Scan(&e)
		return e
	}
	post := func(body string) *http.Request {
		return httptest.NewRequest(http.MethodPost, "/x", bytes.NewBufferString(body))
	}

	// 批量 fail-closed：房支理事无房支 / 房支名不存在 / 带不存在房支名的理事 → 403 且不落库
	for _, tc := range []struct{ role, branch string }{
		{RoleBranchElder, ""},
		{RoleBranchElder, "不存在支"},
		{RoleElder, "不存在支"},
	} {
		w := callDeceasedAs(tc.role, tc.branch, h.MarkDeceasedBeforeGeneration, post(`{"generation":18,"dry_run":false}`), nil)
		if w.Code != http.StatusForbidden {
			t.Fatalf("批量 fail-closed role=%s branch=%q code=%d want 403 body=%s", tc.role, tc.branch, w.Code, w.Body.String())
		}
	}
	if era("members", 4) != "" || era("members", 3) != "" {
		t.Fatalf("fail-closed 不应落库")
	}
	// 先辈/单人同样 fail-closed
	w := callDeceasedAs(RoleBranchElder, "不存在支", h.MarkAncestorsDeceased, post(`{"dry_run":false}`), gin.Params{{Key: "id", Value: "5"}})
	if w.Code != http.StatusForbidden {
		t.Fatalf("先辈 fail-closed code=%d want 403", w.Code)
	}
	w = callDeceasedAs(RoleBranchElder, "", h.MarkMemberDeceased, post(``), gin.Params{{Key: "id", Value: "4"}})
	if w.Code != http.StatusForbidden {
		t.Fatalf("单人 fail-closed code=%d want 403", w.Code)
	}

	// 批量：甲支理事只写甲支（成员4+配偶13，及甲支祖父1）；乙支成员3/配偶14 不动
	w = callDeceasedAs(RoleBranchElder, "甲支", h.MarkDeceasedBeforeGeneration, post(`{"generation":18,"dry_run":true}`), nil)
	var batch map[string]interface{}
	json.Unmarshal(w.Body.Bytes(), &batch)
	if batch["members_updated"].(float64) != 2 || batch["spouses_updated"].(float64) != 1 {
		t.Fatalf("批量 dry=%v want members2(1,4) spouses1(13)", batch)
	}
	w = callDeceasedAs(RoleBranchElder, "甲支", h.MarkDeceasedBeforeGeneration, post(`{"generation":18,"dry_run":false}`), nil)
	if era("members", 4) != "已故" || era("spouses", 13) != "已故" || era("members", 1) != "已故" {
		t.Fatalf("批量本支未设置: m4=%q s13=%q m1=%q", era("members", 4), era("spouses", 13), era("members", 1))
	}
	if era("members", 3) != "" || era("spouses", 14) != "" {
		t.Fatalf("批量跨支被写: m3=%q s14=%q", era("members", 3), era("spouses", 14))
	}

	// 先辈跨支：子5甲支，先辈父2乙支+母配偶11乙支 excluded，祖父1甲支（已故跳过）
	w = callDeceasedAs(RoleBranchElder, "甲支", h.MarkAncestorsDeceased, post(`{"dry_run":false}`), gin.Params{{Key: "id", Value: "5"}})
	var res markResult
	json.Unmarshal(w.Body.Bytes(), &res)
	if res.Excluded != 2 || res.MembersExcluded != 1 || res.SpousesExcluded != 1 || res.Updated != 0 || res.Skipped != 1 {
		t.Fatalf("先辈跨支 res=%+v want excluded2(成员1配偶1) updated0 skipped1(祖父)", res)
	}
	if era("members", 2) != "" || era("spouses", 11) != "" {
		t.Fatalf("先辈跨支被写: m2=%q s11=%q", era("members", 2), era("spouses", 11))
	}
	// 先辈根在其他房支 → 403
	w = callDeceasedAs(RoleBranchElder, "甲支", h.MarkAncestorsDeceased, post(`{"dry_run":false}`), gin.Params{{Key: "id", Value: "7"}})
	if w.Code != http.StatusForbidden {
		t.Fatalf("先辈根跨支 code=%d want 403", w.Code)
	}

	// 单人/配偶跨支 → 403
	w = callDeceasedAs(RoleBranchElder, "甲支", h.MarkMemberDeceased, post(``), gin.Params{{Key: "id", Value: "3"}})
	if w.Code != http.StatusForbidden || era("members", 3) != "" {
		t.Fatalf("单人跨支 code=%d era=%q want 403/空", w.Code, era("members", 3))
	}
	sh := &SpouseHandler{DB: database}
	w = callDeceasedAs(RoleBranchElder, "甲支", sh.MarkSpouseDeceased, post(``), gin.Params{{Key: "id", Value: "14"}})
	if w.Code != http.StatusForbidden || era("spouses", 14) != "" {
		t.Fatalf("配偶跨支 code=%d era=%q want 403/空", w.Code, era("spouses", 14))
	}

	// 一人两记录对应记录跨支：甲支理事标女甲6，挂乙支夫名下的配偶记录12 不连带，计 excluded
	w = callDeceasedAs(RoleBranchElder, "甲支", h.MarkMemberDeceased, post(``), gin.Params{{Key: "id", Value: "6"}})
	json.Unmarshal(w.Body.Bytes(), &res)
	if res.Updated != 1 || res.Excluded != 1 || res.SpousesExcluded != 1 || era("members", 6) != "已故" || era("spouses", 12) != "" {
		t.Fatalf("linked跨支 res=%+v m6=%q s12=%q", res, era("members", 6), era("spouses", 12))
	}
	// 撤销同样不连带跨支对应记录
	w = callDeceasedAs(RoleBranchElder, "甲支", h.UnmarkMemberDeceased, post(``), gin.Params{{Key: "id", Value: "6"}})
	json.Unmarshal(w.Body.Bytes(), &res)
	if res.Updated != 1 || res.Excluded != 1 || era("members", 6) != "" {
		t.Fatalf("撤销linked跨支 res=%+v m6=%q", res, era("members", 6))
	}

	// 无房支理事（RoleElder）不限制：批量可写乙支剩余（成员3+配偶14，父2为18世不含）
	w = callDeceasedAs(RoleElder, "", h.MarkDeceasedBeforeGeneration, post(`{"generation":18,"dry_run":false}`), nil)
	if w.Code != http.StatusOK || era("members", 3) != "已故" || era("spouses", 14) != "已故" {
		t.Fatalf("无房支理事批量 code=%d m3=%q s14=%q body=%s", w.Code, era("members", 3), era("spouses", 14), w.Body.String())
	}
}
