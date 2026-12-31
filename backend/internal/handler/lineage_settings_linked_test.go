package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

// 入赘挂岳父 / 过继双挂显示开关（世系筛选必要依赖）：默认开；
// PUT 可关/开；不传字段保持原值；GET /settings/family-surname 读回布尔。
func TestRuzhuiAdoptionHangSettings(t *testing.T) {
	_, database := newGenerationTestEnv(t)

	if !RuzhuiHangFatherInLaw(database) || !AdoptionDualHang(database) {
		t.Fatal("ruzhui_hang_father_in_law / adoption_dual_hang 默认应为开")
	}

	gin.SetMode(gin.TestMode)
	h := &SettingsHandler{DB: database}
	r := gin.New()
	r.GET("/api/settings/family-surname", h.GetFamilySurname)
	r.PUT("/api/settings/family-surname", h.UpdateFamilySurname)

	put := func(body string) {
		t.Helper()
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPut, "/api/settings/family-surname", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("PUT %s = %d %s", body, w.Code, w.Body.String())
		}
	}
	get := func() map[string]interface{} {
		t.Helper()
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/settings/family-surname", nil))
		if w.Code != http.StatusOK {
			t.Fatalf("GET 失败: %d %s", w.Code, w.Body.String())
		}
		var out map[string]interface{}
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Fatalf("解析 GET 响应失败: %v", err)
		}
		return out
	}

	if v, _ := get()["ruzhui_hang_father_in_law"].(bool); !v {
		t.Fatal("GET 默认应返回 ruzhui_hang_father_in_law=true")
	}
	if v, _ := get()["adoption_dual_hang"].(bool); !v {
		t.Fatal("GET 默认应返回 adoption_dual_hang=true")
	}

	put(`{"ruzhui_hang_father_in_law":false,"adoption_dual_hang":false}`)
	if RuzhuiHangFatherInLaw(database) || AdoptionDualHang(database) {
		t.Fatal("关闭后两开关应为 false")
	}
	if v, _ := get()["ruzhui_hang_father_in_law"].(bool); v {
		t.Fatal("GET 关闭后应返回 ruzhui_hang_father_in_law=false")
	}

	// 只改别的字段（不传两开关）→ 保持关闭，不误开
	put(`{"surname":"李"}`)
	if RuzhuiHangFatherInLaw(database) || AdoptionDualHang(database) {
		t.Fatal("未传两开关时应保持原值（关闭）")
	}

	// 只开一个，另一个保持关闭
	put(`{"ruzhui_hang_father_in_law":true}`)
	if !RuzhuiHangFatherInLaw(database) || AdoptionDualHang(database) {
		t.Fatal("只开入赘挂岳父时过继双挂应保持关闭")
	}
}

// with-spouses linked/partner 读时归一：同谱夫妻配偶记录未回填
// linked_member_id（互指互证）时响应补 linked+partner，前端 areSpouses
// 靠它认无子女同谱夫妻；不回写改库、不合成双向推导记录（条数不增）。
func TestListWithSpousesLinkedMember(t *testing.T) {
	h, database := newGenerationTestEnv(t)
	mustExec(t, database, `INSERT INTO members
		(id, generation, surname, given_name, name, gender, father_id, mother_id, record_type, clan_type) VALUES
		(399, 20, '某', '甲妻', '某甲妻', 2, 0, 0, '内纪', '本生'),
		(400, 20, '某', '乙夫', '某乙夫', 1, 0, 0, '内纪', '入赘'),
		(401, 20, '某', '丙', '某丙', 1, 0, 0, '内纪', '本生')`)
	// 361/362 互为对方配偶记录、linked_member_id 未回填；363 普通谱外配偶
	mustExec(t, database, `INSERT INTO spouses (id, member_id, surname, given_name, name, type) VALUES
		(361, 399, '某', '乙夫', '某乙夫', '正配'),
		(362, 400, '某', '甲妻', '某甲妻', '正配'),
		(363, 401, '王', '氏', '王氏', '正配')`)

	w := callHandler(h.ListWithSpouses, httptest.NewRequest(http.MethodGet, "/api/members/with-spouses", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("GET with-spouses = %d %s", w.Code, w.Body.String())
	}
	var list []MemberWithSpouseList
	if err := json.Unmarshal(w.Body.Bytes(), &list); err != nil {
		t.Fatalf("解析响应失败: %v", err)
	}
	byID := map[int64]MemberWithSpouseList{}
	for _, m := range list {
		byID[m.ID] = m
	}
	check := func(memberID int64, wantLinked int64) {
		t.Helper()
		m, ok := byID[memberID]
		if !ok || len(m.Spouses) != 1 {
			t.Fatalf("成员 %d 应恰有 1 条配偶记录（不合成推导记录）: %+v", memberID, m.Spouses)
		}
		sp := m.Spouses[0]
		if sp.LinkedMemberID != wantLinked || sp.PartnerMemberID != wantLinked {
			t.Fatalf("成员 %d 配偶 linked/partner 应为 %d，实际 %d/%d",
				memberID, wantLinked, sp.LinkedMemberID, sp.PartnerMemberID)
		}
	}
	check(399, 400)
	check(400, 399)
	check(401, 0)

	// 读时归一不回写改库
	for _, id := range []int64{361, 362} {
		var got int64
		if err := database.QueryRow(`SELECT COALESCE(linked_member_id,0) FROM spouses WHERE id=?`, id).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != 0 {
			t.Errorf("spouse %d linked_member_id 应保持 0（不回写），实际 %d", id, got)
		}
	}
}
