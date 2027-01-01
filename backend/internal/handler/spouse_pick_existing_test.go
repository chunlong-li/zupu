package handler

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

// 从已有成员选配偶（link_member_id）：
//   - 给 A 选已有成员 B 作配偶 → spouses 记录 member_id=A、linked_member_id=B、姓名取 B；
//     不给 B 另建一条重复 spouses 记录；
//   - A / B 两边成员详情的配偶栏都能看到对方（一人一页、夫妻双向互链不破）；
//   - 已有同名未关联的配偶记录（导入只建了姓名）→ 只补关联，不重复建；
//   - 前端单传 linked_member_id（不选人）仍不直接入库（防同名误合并的老规矩不变）。

func postSpouse(t *testing.T, h *SpouseHandler, body map[string]interface{}) *httptest.ResponseRecorder {
	t.Helper()
	b, _ := json.Marshal(body)
	return callHandlerWithParams(h.Create,
		httptest.NewRequest(http.MethodPost, "/api/spouses", bytes.NewReader(b)),
		nil)
}

func putSpouse(t *testing.T, h *SpouseHandler, id int64, body map[string]interface{}) *httptest.ResponseRecorder {
	t.Helper()
	b, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPut, fmt.Sprintf("/api/spouses/%d", id), bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	return callHandlerWithParams(h.Update, req, gin.Params{{Key: "id", Value: fmt.Sprint(id)}})
}

type pickSpouseRow struct {
	id, linked int64
	name, typ  string
	sil        string
}

func spouseRowsOf(t *testing.T, h *SpouseHandler, memberID int64) []pickSpouseRow {
	t.Helper()
	rows, err := h.DB.Query(`SELECT id, COALESCE(linked_member_id,0), COALESCE(name,''), COALESCE(type,''), COALESCE(son_in_law_type,'')
		FROM spouses WHERE member_id = ? ORDER BY COALESCE(sort_order,0), id`, memberID)
	if err != nil {
		t.Fatalf("查询配偶失败: %v", err)
	}
	defer rows.Close()
	var out []pickSpouseRow
	for rows.Next() {
		var r pickSpouseRow
		if err := rows.Scan(&r.id, &r.linked, &r.name, &r.typ, &r.sil); err != nil {
			t.Fatalf("扫描配偶失败: %v", err)
		}
		out = append(out, r)
	}
	return out
}

func memberDetailSpouses(t *testing.T, database *sql.DB, memberID int64) MemberWithSpouses {
	t.Helper()
	mh := &MemberHandler{DB: database}
	w := callHandlerWithParams(mh.GetWithSpouses,
		httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/members/%d/detail", memberID), nil),
		gin.Params{{Key: "id", Value: fmt.Sprint(memberID)}})
	if w.Code != http.StatusOK {
		t.Fatalf("成员详情失败: %d %s", w.Code, w.Body.String())
	}
	var resp MemberWithSpouses
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("解析成员详情失败: %v", err)
	}
	return resp
}

func TestSpousePickExistingMemberLinksBothSides(t *testing.T) {
	_, database := newIOTestEnv(t)
	mustExec(t, database, `INSERT INTO members (id, generation, surname, given_name, name, gender, father_id, mother_id) VALUES
		(1, 1, '李', '大山', '李大山', 1, 0, 0),
		(2, 1, '王', '秀英', '王秀英', 2, 0, 0)`)
	h := &SpouseHandler{DB: database}

	w := postSpouse(t, h, map[string]interface{}{
		"member_id":      1,
		"link_member_id": 2,
		"type":           "正配",
	})
	if w.Code != http.StatusOK {
		t.Fatalf("选已有成员作配偶失败: %d %s", w.Code, w.Body.String())
	}
	var created Spouse
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil {
		t.Fatalf("解析响应失败: %v", err)
	}
	if created.LinkedMemberID != 2 {
		t.Fatalf("响应 linked_member_id 应为 2，实际 %d", created.LinkedMemberID)
	}
	if created.Name != "王秀英" || created.Surname != "王" || created.GivenName != "秀英" {
		t.Fatalf("配偶姓名应取所选成员档案（王/秀英/王秀英），实际 %q/%q/%q", created.Surname, created.GivenName, created.Name)
	}
	if created.Type != "正配" {
		t.Fatalf("配偶名分应为正配，实际 %q", created.Type)
	}

	// A 名下一条配偶记录，linked=2；不给 B 另建一条重复记录
	rows := spouseRowsOf(t, h, 1)
	if len(rows) != 1 || rows[0].linked != 2 || rows[0].name != "王秀英" {
		t.Fatalf("李大山名下应只有一条关联王秀英的配偶记录，实际 %+v", rows)
	}
	if rowsB := spouseRowsOf(t, h, 2); len(rowsB) != 0 {
		t.Fatalf("不应给被选成员王秀英另建重复 spouse 记录，实际 %+v", rowsB)
	}
	var total int
	_ = database.QueryRow(`SELECT COUNT(*) FROM spouses`).Scan(&total)
	if total != 1 {
		t.Fatalf("全库应只有 1 条配偶记录，实际 %d", total)
	}

	// 两边成员详情：夫妻双向互链（一人一页）
	da := memberDetailSpouses(t, database, 1)
	if len(da.Spouses) != 1 || da.Spouses[0].PartnerMemberID != 2 || da.Spouses[0].PartnerName != "王秀英" {
		t.Fatalf("李大山配偶栏应显示王秀英（关联成员 2），实际 %+v", da.Spouses)
	}
	dbb := memberDetailSpouses(t, database, 2)
	if len(dbb.Spouses) != 1 || dbb.Spouses[0].PartnerMemberID != 1 || dbb.Spouses[0].PartnerName != "李大山" {
		t.Fatalf("王秀英配偶栏应显示李大山（关联成员 1），实际 %+v", dbb.Spouses)
	}
}

// 名下已有同名、未关联的配偶记录（导入只建了姓名）→ 选已有成员时只补关联，不重复建
func TestSpousePickExistingReusesSameNameRecord(t *testing.T) {
	_, database := newIOTestEnv(t)
	mustExec(t, database, `INSERT INTO members (id, generation, surname, given_name, name, gender) VALUES
		(1, 1, '李', '大山', '李大山', 1),
		(2, 1, '王', '氏', '王氏', 2)`)
	mustExec(t, database, `INSERT INTO spouses (id, member_id, surname, given_name, name, type, sort_order) VALUES
		(10, 1, '王', '氏', '王氏', '', 1)`)
	h := &SpouseHandler{DB: database}

	w := postSpouse(t, h, map[string]interface{}{
		"member_id":      1,
		"link_member_id": 2,
		"type":           "正配",
	})
	if w.Code != http.StatusOK {
		t.Fatalf("选已有成员失败: %d %s", w.Code, w.Body.String())
	}
	var created Spouse
	_ = json.Unmarshal(w.Body.Bytes(), &created)
	if created.ID != 10 {
		t.Fatalf("应复用原同名配偶记录 10，实际 id=%d", created.ID)
	}
	rows := spouseRowsOf(t, h, 1)
	if len(rows) != 1 {
		t.Fatalf("不应新建第二条配偶记录，实际 %+v", rows)
	}
	if rows[0].linked != 2 || rows[0].typ != "正配" || rows[0].name != "王氏" {
		t.Fatalf("应补关联到成员 2 并归一名分为正配，实际 %+v", rows[0])
	}
}

// 重复选同一位成员：幂等，不再新建
func TestSpousePickExistingIdempotent(t *testing.T) {
	_, database := newIOTestEnv(t)
	mustExec(t, database, `INSERT INTO members (id, generation, surname, given_name, name, gender) VALUES
		(1, 1, '李', '大山', '李大山', 1),
		(2, 1, '王', '秀英', '王秀英', 2)`)
	h := &SpouseHandler{DB: database}
	postSpouse(t, h, map[string]interface{}{"member_id": 1, "link_member_id": 2, "type": "正配"})
	w := postSpouse(t, h, map[string]interface{}{"member_id": 1, "link_member_id": 2, "type": "正配"})
	if w.Code != http.StatusOK {
		t.Fatalf("重复选已有成员失败: %d %s", w.Code, w.Body.String())
	}
	if rows := spouseRowsOf(t, h, 1); len(rows) != 1 {
		t.Fatalf("重复选同一位成员不应再建记录，实际 %+v", rows)
	}
}

// 编辑配偶时选已有成员（配偶详情页「编辑配偶」里关联已有成员）：写 linked_member_id + 姓名取成员
func TestSpouseUpdateLinksExistingMember(t *testing.T) {
	_, database := newIOTestEnv(t)
	mustExec(t, database, `INSERT INTO members (id, generation, surname, given_name, name, gender, father_id) VALUES
		(1, 1, '李', '大山', '李大山', 1, 0),
		(2, 2, '李', '长女', '李长女', 2, 1),
		(3, 2, '张', '赘', '张赘', 1, 0)`)
	mustExec(t, database, `INSERT INTO spouses (id, member_id, surname, given_name, name, type, sort_order) VALUES
		(20, 2, '张', '赘', '张赘', '正配', 1)`)
	h := &SpouseHandler{DB: database}

	// 女儿选中已有男性成员张赘：婚配类型=入赘；名分按女性成员规则固定正配
	w := putSpouse(t, h, 20, map[string]interface{}{
		"member_id":       2,
		"link_member_id":  3,
		"type":            "继配",
		"son_in_law_type": "入赘",
		"sort_order":      0,
	})
	if w.Code != http.StatusOK {
		t.Fatalf("编辑配偶关联已有成员失败: %d %s", w.Code, w.Body.String())
	}
	var updated Spouse
	if err := json.Unmarshal(w.Body.Bytes(), &updated); err != nil {
		t.Fatalf("解析响应失败: %v", err)
	}
	if updated.LinkedMemberID != 3 {
		t.Fatalf("linked_member_id 应为 3（张赘），实际 %d", updated.LinkedMemberID)
	}
	rows := spouseRowsOf(t, h, 2)
	if len(rows) != 1 || rows[0].linked != 3 || rows[0].typ != "正配" || rows[0].sil != "入赘" {
		t.Fatalf("李长女配偶应为 张赘/linked=3/正配/入赘，实际 %+v", rows)
	}
	// 张赘（被选成员）成员记录的宗法/父母不被本接口改动（入赘宗法走成员编辑那套）
	var clanType string
	_ = database.QueryRow(`SELECT COALESCE(clan_type,'') FROM members WHERE id=3`).Scan(&clanType)
	if clanType != "" && clanType != "本生" {
		t.Fatalf("选已有成员作配偶不应擅自改对方的宗法，实际 %q", clanType)
	}
}

// 老规矩：前端只传 linked_member_id（没走「从已有成员选」）不直接入库
func TestSpouseCreateIgnoresRawLinkedMemberID(t *testing.T) {
	_, database := newIOTestEnv(t)
	mustExec(t, database, `INSERT INTO members (id, generation, surname, given_name, name, gender) VALUES
		(1, 1, '李', '大山', '李大山', 1),
		(2, 1, '王', '秀英', '王秀英', 2)`)
	h := &SpouseHandler{DB: database}
	w := postSpouse(t, h, map[string]interface{}{
		"member_id":        1,
		"surname":          "王",
		"given_name":       "秀英",
		"type":             "正配",
		"linked_member_id": 2, // 没带 link_member_id
	})
	if w.Code != http.StatusOK {
		t.Fatalf("新增配偶失败: %d %s", w.Code, w.Body.String())
	}
	rows := spouseRowsOf(t, h, 1)
	if len(rows) != 1 || rows[0].linked != 0 {
		t.Fatalf("仅传 linked_member_id 不应直接入库（无互证时应为 0），实际 %+v", rows)
	}
}

// 入参校验：不能选本人、选不存在的成员 → 400（不写库）
func TestSpousePickExistingValidation(t *testing.T) {
	_, database := newIOTestEnv(t)
	mustExec(t, database, `INSERT INTO members (id, generation, surname, given_name, name, gender) VALUES
		(1, 1, '李', '大山', '李大山', 1)`)
	h := &SpouseHandler{DB: database}
	for _, tc := range []struct {
		name string
		body map[string]interface{}
	}{
		{"选本人", map[string]interface{}{"member_id": 1, "link_member_id": 1, "type": "正配"}},
		{"选不存在的成员", map[string]interface{}{"member_id": 1, "link_member_id": 999, "type": "正配"}},
	} {
		w := postSpouse(t, h, tc.body)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("%s 应返回 400，实际 %d %s", tc.name, w.Code, w.Body.String())
		}
	}
	var n int
	_ = database.QueryRow(`SELECT COUNT(*) FROM spouses`).Scan(&n)
	if n != 0 {
		t.Fatalf("校验失败不应写库，实际配偶 %d 条", n)
	}
}

// 女儿选已有男性成员作配偶：可设 入赘/招赘/普通出嫁；入赘标记落 son_in_law_type、名分正配；
// 之后成员补上 clan_type=入赘 + 子女（父=男方、母=女儿）→ 入赘挂岳父的推断仍有数据可用。
func TestSpousePickExistingDaughterRuzhui(t *testing.T) {
	_, database := newIOTestEnv(t)
	mustExec(t, database, `INSERT INTO members (id, generation, surname, given_name, name, gender, father_id) VALUES
		(1, 1, '李', '父', '李父', 1, 0),
		(2, 2, '李', '女', '李女', 2, 1),
		(3, 2, '张', '赘', '张赘', 1, 0)`)
	h := &SpouseHandler{DB: database}
	for _, sil := range []string{"入赘", "招赘", "女婿"} {
		w := postSpouse(t, h, map[string]interface{}{
			"member_id":       2,
			"link_member_id":  3,
			"type":            "继配", // 女儿配偶名分固定正配
			"son_in_law_type": sil,
		})
		if w.Code != http.StatusOK {
			t.Fatalf("选已有成员（婚配=%s）失败: %d %s", sil, w.Code, w.Body.String())
		}
		var sp Spouse
		_ = json.Unmarshal(w.Body.Bytes(), &sp)
		want := normalizeSonInLawType(sil)
		if sp.SonInLawType != want || sp.Type != "正配" {
			t.Fatalf("婚配=%s 应存为 son_in_law_type=%q/type=正配，实际 %q/%q", sil, want, sp.SonInLawType, sp.Type)
		}
		if sp.LinkedMemberID != 3 {
			t.Fatalf("婚配=%s 应关联张赘（3），实际 %d", sil, sp.LinkedMemberID)
		}
		// 清掉，测下一种
		mustExec(t, database, `DELETE FROM spouses WHERE member_id = 2`)
	}
	// 入赘挂岳父：男方标 clan_type=入赘 + 子女（父张赘/母李女）后，妻子可由子女之母推断、岳父=李父
	mustExec(t, database, `UPDATE members SET clan_type='入赘' WHERE id=3`)
	mustExec(t, database, `INSERT INTO members (id, generation, surname, given_name, name, gender, father_id, mother_id) VALUES
		(4, 3, '张', '子', '张子', 1, 3, 2)`)
	var wifeFather int64
	if err := database.QueryRow(`SELECT COALESCE(father_id,0) FROM members WHERE id = (SELECT mother_id FROM members WHERE id=4)`).Scan(&wifeFather); err != nil {
		t.Fatalf("读岳父失败: %v", err)
	}
	if wifeFather != 1 {
		t.Fatalf("张赘入赘挂岳父应为李父(1)，实际 %d", wifeFather)
	}
}
