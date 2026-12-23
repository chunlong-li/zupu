package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestAggregateBioEntries(t *testing.T) {
	entries := []BioEntry{
		{Title: "出生", Content: "生于某年"},
		{Title: "功绩", Content: "做了某事"},
		{Title: "", Content: "只有内容"},
		{Title: "只有标题"},
		{Title: "  ", Content: "   "},
	}
	got := AggregateBioEntries(entries)
	want := "出生：生于某年\n功绩：做了某事\n只有内容\n只有标题"
	if got != want {
		t.Fatalf("AggregateBioEntries = %q, want %q", got, want)
	}
	if AggregateBioEntries(nil) != "" {
		t.Fatalf("空条目应返回空串")
	}
}

func TestApplyMemberBioTextsFallback(t *testing.T) {
	members := []Member{
		{ID: 1, Biography: "旧文本"},
		{ID: 2, Biography: "老成员原值"},
	}
	applyMemberBioTexts(members, map[int64]string{1: "出生：某年"})
	if members[0].Biography != "出生：某年" || members[0].BiographyRaw != "旧文本" {
		t.Fatalf("有聚合条目时：got biography=%q raw=%q", members[0].Biography, members[0].BiographyRaw)
	}
	if members[1].Biography != "老成员原值" || members[1].BiographyRaw != "老成员原值" {
		t.Fatalf("无条目应回退原值：got biography=%q raw=%q", members[1].Biography, members[1].BiographyRaw)
	}
}

func callHandlerWithParams(h gin.HandlerFunc, req *http.Request, params gin.Params) *httptest.ResponseRecorder {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = req
	c.Params = params
	c.Set("role", "超级管理员")
	c.Set("username", "tester")
	c.Set("user_id", 1)
	h(c)
	return w
}

func TestMemberEndpointsAggregateBiography(t *testing.T) {
	_, database := newIOTestEnv(t)
	h := &MemberHandler{DB: database}

	mustExec(t, database, `INSERT INTO members (id, generation, surname, given_name, name, gender, father_id, biography, birth_gregorian, death_gregorian) VALUES
		(1, 1, '李', '甲', '李甲', 1, 0, '旧生平文本', '1700-01-01', '1760-01-01'),
		(2, 2, '李', '乙', '李乙', 1, 1, '老成员生平', '1730-01-01', '')`)
	mustExec(t, database, `INSERT INTO member_bio_entries (member_id, title, content, sort_order) VALUES
		(1, '出生', '生于某年', 0),
		(1, '功绩', '做了某事', 1)`)

	wantBio := "出生：生于某年\n功绩：做了某事"

	// GET /api/members
	w := callHandler(h.List, httptest.NewRequest(http.MethodGet, "/api/members", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("List 状态码 = %d body=%s", w.Code, w.Body.String())
	}
	var list []Member
	if err := json.Unmarshal(w.Body.Bytes(), &list); err != nil {
		t.Fatalf("List 解码失败: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("List 返回 %d 人，want 2", len(list))
	}
	if list[0].Biography != wantBio || list[0].BiographyRaw != "旧生平文本" {
		t.Fatalf("List 成员1 biography=%q raw=%q", list[0].Biography, list[0].BiographyRaw)
	}
	if list[1].Biography != "老成员生平" || list[1].BiographyRaw != "老成员生平" {
		t.Fatalf("List 成员2 回退失败 biography=%q raw=%q", list[1].Biography, list[1].BiographyRaw)
	}

	// GET /api/members/search
	w = callHandler(h.Search, httptest.NewRequest(http.MethodGet, "/api/members/search?q=%E6%9D%8E%E7%94%B2", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("Search 状态码 = %d body=%s", w.Code, w.Body.String())
	}
	var searched []Member
	if err := json.Unmarshal(w.Body.Bytes(), &searched); err != nil {
		t.Fatalf("Search 解码失败: %v", err)
	}
	if len(searched) != 1 || searched[0].Biography != wantBio || searched[0].BiographyRaw != "旧生平文本" {
		t.Fatalf("Search 成员1 biography=%q raw=%q", searched[0].Biography, searched[0].BiographyRaw)
	}

	// GET /api/members/with-spouses
	w = callHandler(h.ListWithSpouses, httptest.NewRequest(http.MethodGet, "/api/members/with-spouses", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("ListWithSpouses 状态码 = %d body=%s", w.Code, w.Body.String())
	}
	var withSpouses []MemberWithSpouseList
	if err := json.Unmarshal(w.Body.Bytes(), &withSpouses); err != nil {
		t.Fatalf("ListWithSpouses 解码失败: %v", err)
	}
	if withSpouses[0].Biography != wantBio || withSpouses[0].BiographyRaw != "旧生平文本" {
		t.Fatalf("ListWithSpouses 成员1 biography=%q raw=%q", withSpouses[0].Biography, withSpouses[0].BiographyRaw)
	}

	// GET /api/members/:id
	w = callHandlerWithParams(h.Get, httptest.NewRequest(http.MethodGet, "/api/members/1", nil), gin.Params{{Key: "id", Value: "1"}})
	if w.Code != http.StatusOK {
		t.Fatalf("Get 状态码 = %d body=%s", w.Code, w.Body.String())
	}
	var got Member
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatalf("Get 解码失败: %v", err)
	}
	if got.Biography != wantBio || got.BiographyRaw != "旧生平文本" {
		t.Fatalf("Get 成员1 biography=%q raw=%q", got.Biography, got.BiographyRaw)
	}

	// GET /api/members/:id/detail
	w = callHandlerWithParams(h.GetWithSpouses, httptest.NewRequest(http.MethodGet, "/api/members/1/detail", nil), gin.Params{{Key: "id", Value: "1"}})
	if w.Code != http.StatusOK {
		t.Fatalf("GetWithSpouses 状态码 = %d body=%s", w.Code, w.Body.String())
	}
	var detail MemberWithSpouses
	if err := json.Unmarshal(w.Body.Bytes(), &detail); err != nil {
		t.Fatalf("GetWithSpouses 解码失败: %v", err)
	}
	if detail.Biography != wantBio || detail.BiographyRaw != "旧生平文本" {
		t.Fatalf("GetWithSpouses 成员1 biography=%q raw=%q", detail.Biography, detail.BiographyRaw)
	}

	// GET /api/members/chuizhu：bio 与 biography 同口径
	w = callHandler(h.ListChuiZhu, httptest.NewRequest(http.MethodGet, "/api/members/chuizhu", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("ListChuiZhu 状态码 = %d body=%s", w.Code, w.Body.String())
	}
	var chui ChuiZhuResponse
	if err := json.Unmarshal(w.Body.Bytes(), &chui); err != nil {
		t.Fatalf("ListChuiZhu 解码失败: %v", err)
	}
	found := map[int64]ChuiZhuMember{}
	for _, pg := range chui.Pages {
		for _, g := range pg.Generations {
			for _, m := range g.Members {
				found[m.ID] = m
			}
		}
	}
	if m1, ok := found[1]; !ok || m1.Biography != wantBio || m1.Bio != wantBio {
		t.Fatalf("chuizhu 成员1 bio=%q biography=%q", m1.Bio, m1.Biography)
	}
	if m2, ok := found[2]; !ok || m2.Biography != "老成员生平" || m2.Bio != "老成员生平" {
		t.Fatalf("chuizhu 成员2 回退失败 bio=%q biography=%q", m2.Bio, m2.Biography)
	}

	// 编辑其他字段时前端若把聚合文本原样回传，后端应保留 members.biography 原值
	apiPayload := Member{
		ID:             1,
		Generation:     1,
		Surname:        "李",
		GivenName:      "甲",
		Name:           "李甲",
		Gender:         1,
		Biography:      wantBio,
		BiographyRaw:   "旧生平文本",
		BirthGregorian: "1700-01-01",
		DeathGregorian: "1760-01-01",
	}
	if err := h.applyUpdate(1, &apiPayload, 0, "tester"); err != nil {
		t.Fatalf("applyUpdate 失败: %v", err)
	}
	var raw string
	if err := database.QueryRow(`SELECT COALESCE(biography,'') FROM members WHERE id=1`).Scan(&raw); err != nil {
		t.Fatalf("查询 raw biography 失败: %v", err)
	}
	if raw != "旧生平文本" {
		t.Fatalf("applyUpdate 把聚合文本写进了 members.biography：got %q", raw)
	}

	// 隐私脱敏：无权限时 biography 与 biography_raw 都要清空
	m := &Member{Biography: wantBio, BiographyRaw: "旧生平文本"}
	applyMemberLevel(m, "bio", 0)
	if m.Biography != "" || m.BiographyRaw != "" {
		t.Fatalf("脱敏应同时清空 biography/biography_raw：got %q / %q", m.Biography, m.BiographyRaw)
	}
}
