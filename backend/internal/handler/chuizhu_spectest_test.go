package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"familytree/internal/config"
	dbpkg "familytree/internal/db"

	"github.com/gin-gonic/gin"
)

// 谱书行传用字（2026-12-31）：再繼配/三繼配、女儿 再適、已故標記、未字判定。
func TestSpouseRelLabelOrdered(t *testing.T) {
	cases := []struct {
		typ  string
		nth  int
		want string
	}{
		{"正配", 1, "配"},
		{"原配", 1, "配"},
		{"继配", 1, "繼配"},
		{"继配", 2, "再繼配"},
		{"继配", 3, "三繼配"},
		{"继配", 4, "四繼配"},
		{"侧室", 1, "側室"},
		{"", 1, "配"},
	}
	for _, c := range cases {
		if got := spouseRelLabelOrdered(c.typ, c.nth); got != c.want {
			t.Errorf("spouseRelLabelOrdered(%q,%d)=%q, want %q", c.typ, c.nth, got, c.want)
		}
	}
	if got := spouseBioRelLabelAt("正配", "女婿", 2, 1, 1); got != "適" {
		t.Errorf("女儿初嫁 = %q, want 適", got)
	}
	if got := spouseBioRelLabelAt("正配", "", 2, 2, 2); got != "再適" {
		t.Errorf("女儿再嫁 = %q, want 再適", got)
	}
	if got := spouseBioRelLabelAt("正配", "女婿", 2, 3, 3); got != "三適" {
		t.Errorf("女儿三嫁 = %q, want 三適", got)
	}
	if got := spouseBioRelLabelAt("正配", "入赘", 2, 2, 2); got != "入赘" {
		t.Errorf("女儿再嫁入赘 = %q, want 入赘（不加再）", got)
	}
}

func TestChuiZhuShuLiYongZi(t *testing.T) {
	cfg := &config.Config{DataDir: t.TempDir(), AdminUser: "admin", AdminPass: "pass"}
	database, err := dbpkg.Init(cfg)
	if err != nil {
		t.Fatalf("初始化测试库失败: %v", err)
	}
	defer database.Close()
	mustExec(t, database, `INSERT INTO members (id, generation, surname, given_name, name, gender, father_id, record_type, clan_type, death_gregorian, death_era) VALUES
		(1, 1, '李', '故男', '李故男', 1, 0, '内纪', '本生', '1900', ''),
		(2, 1, '李', '在男', '李在男', 1, 0, '内纪', '本生', '', ''),
		(3, 1, '李', '故女', '李故女', 2, 0, '内纪', '本生', '', '已故'),
		(4, 1, '李', '在女', '李在女', 2, 0, '内纪', '本生', '', ''),
		(5, 1, '李', '再嫁女', '李再嫁女', 2, 0, '内纪', '本生', '1910', ''),
		(6, 1, '李', '多配男', '李多配男', 1, 0, '内纪', '本生', '1920', '')`)
	mustExec(t, database, `INSERT INTO spouses (id, member_id, surname, given_name, name, type, sort_order, son_in_law_type) VALUES
		(101, 5, '王', '婿', '王婿', '正配', 1, '女婿'),
		(102, 5, '赵', '婿', '赵婿', '正配', 2, '女婿'),
		(103, 5, '钱', '婿', '钱婿', '正配', 3, '女婿'),
		(201, 6, '王', '氏', '王氏', '正配', 1, ''),
		(202, 6, '李', '氏', '李氏', '继配', 2, ''),
		(203, 6, '張', '氏', '張氏', '继配', 3, ''),
		(204, 6, '劉', '氏', '劉氏', '继配', 4, ''),
		(205, 6, '趙', '氏', '趙氏', '侧室', 5, '')`)

	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("role", RoleSuperAdmin)
		c.Set("user_id", 1)
		c.Set("username", "tester")
		c.Next()
	})
	mh := &MemberHandler{DB: database}
	r.GET("/api/members/chuizhu", mh.ListChuiZhu)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/members/chuizhu", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("chuizhu → %d %s", w.Code, w.Body.String())
	}
	var resp ChuiZhuResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	members := map[int64]ChuiZhuMember{}
	for _, pg := range resp.Pages {
		for _, gen := range pg.Generations {
			for _, m := range gen.Members {
				members[m.ID] = m
			}
		}
	}
	if members[1].Deceased != true {
		t.Errorf("卒年有值应已故：%+v", members[1].Deceased)
	}
	if members[2].Deceased != false {
		t.Errorf("在世者不可标已故")
	}
	if members[3].Deceased != true {
		t.Errorf("death_era=已故 应已故")
	}
	if members[3].NeverMarried != true {
		t.Errorf("女+已故+无配偶+无子女 应标未字（never_married=true）")
	}
	if members[4].NeverMarried != false {
		t.Errorf("在世女不可标未字")
	}
	if members[5].NeverMarried != false {
		t.Errorf("有配偶的女不可标未字")
	}
	if members[5].Spouses[0].Rel != "適" || members[5].Spouses[1].Rel != "再適" || members[5].Spouses[2].Rel != "三適" {
		t.Errorf("女儿多婚关系字 = %s/%s/%s, want 適/再適/三適", members[5].Spouses[0].Rel, members[5].Spouses[1].Rel, members[5].Spouses[2].Rel)
	}
	if members[5].Spouses[1].ChartRel != "女婿" {
		t.Errorf("女儿卡片/图版仍用旧口径 女婿，got %s", members[5].Spouses[1].ChartRel)
	}
	got := []string{}
	for _, sp := range members[6].Spouses {
		got = append(got, sp.Rel+"|"+sp.ChartRel)
	}
	want := []string{"配|配", "繼配|繼配", "再繼配|再繼配", "三繼配|三繼配", "側室|側室"}
	if len(got) != len(want) {
		t.Fatalf("多配偶数量 %d, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("多配偶[%d] = %s, want %s", i, got[i], want[i])
		}
	}
	if members[6].Spouse != "配王氏繼配李氏再繼配張氏三繼配劉氏側室趙氏" {
		t.Errorf("五世一图配偶文案 = %q", members[6].Spouse)
	}
}

func TestBookHuigongSettingDefaultOn(t *testing.T) {
	cfg := &config.Config{DataDir: t.TempDir(), AdminUser: "admin", AdminPass: "pass"}
	database, err := dbpkg.Init(cfg)
	if err != nil {
		t.Fatalf("初始化测试库失败: %v", err)
	}
	defer database.Close()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	sh := &SettingsHandler{DB: database}
	r.GET("/api/settings/family-surname", sh.GetFamilySurname)
	r.PUT("/api/settings/family-surname", sh.UpdateFamilySurname)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/settings/family-surname", nil))
	var got map[string]interface{}
	_ = json.Unmarshal(w.Body.Bytes(), &got)
	if v, ok := got["book_huigong"].(bool); !ok || !v {
		t.Fatalf("默认 book_huigong = %v, want true", got["book_huigong"])
	}
	w = httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPut, "/api/settings/family-surname", strings.NewReader(`{"book_huigong":false}`))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("PUT → %d %s", w.Code, w.Body.String())
	}
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/settings/family-surname", nil))
	got = map[string]interface{}{}
	_ = json.Unmarshal(w.Body.Bytes(), &got)
	if v, _ := got["book_huigong"].(bool); v {
		t.Fatalf("关掉后 book_huigong 仍为 true")
	}
}
