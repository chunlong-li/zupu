package handler

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"familytree/internal/config"
	dbpkg "familytree/internal/db"

	"github.com/gin-gonic/gin"
)

// ===== 女儿配偶「入赘 / 女婿」标记（spouses.son_in_law_type）=====

// 只有女性成员（女儿）的配偶保留标记；男性（儿子）的配偶恒为空；未知值归一为空。
func TestNormalizeSonInLawType(t *testing.T) {
	cases := map[string]string{
		"": "", " ": "", "入赘": "入赘", "入贅": "入赘", "招赘": "招赘", "招贅": "招赘", "赘婿": "入赘",
		"嫖赘": "嫖赘", "嫖贅": "嫖赘", "续赘": "嫖赘", "續贅": "嫖赘", "嬎赘": "嫖赘",
		"由聘子": "由聘子", "由聘": "由聘子",
		"普通出嫁": "女婿", "適": "女婿", "适": "女婿",
		"女婿": "女婿", "女壻": "女婿", "非入赘": "女婿", "随便": "", "赘": "入赘",
		"出赘": "", "入赘某氏": "入赘", "招赘（不改姓）": "招赘",
	}
	for in, want := range cases {
		if got := normalizeSonInLawType(in); got != want {
			t.Errorf("normalizeSonInLawType(%q) = %q, want %q", in, got, want)
		}
	}
}

// 老库（没有 son_in_law_type 列）启动时自动补列，老数据默认空（不显示任何标签）；
// 再跑一次仍幂等（ALTER 忽略已存在）。
func TestMigrateSpouseSonInLawColumn(t *testing.T) {
	cfg := &config.Config{DataDir: t.TempDir(), AdminUser: "admin", AdminPass: "pass"}
	p := dbpkg.Path(cfg)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	raw, err := sql.Open("sqlite3", p)
	if err != nil {
		t.Fatal(err)
	}
	// 模拟老库：spouses 表已存在且没有 son_in_law_type 列，里面有一条老数据
	if _, err := raw.Exec(`CREATE TABLE spouses (id INTEGER PRIMARY KEY AUTOINCREMENT, member_id INT NOT NULL, name VARCHAR(64) NOT NULL, type VARCHAR(16) DEFAULT '正配')`); err != nil {
		t.Fatal(err)
	}
	if _, err := raw.Exec(`INSERT INTO spouses (id, member_id, name, type) VALUES (1, 1, '王氏', '正配')`); err != nil {
		t.Fatal(err)
	}
	_ = raw.Close()

	database, err := dbpkg.Init(cfg)
	if err != nil {
		t.Fatalf("db.Init: %v", err)
	}
	defer database.Close()
	var got string
	if err := database.QueryRow(`SELECT COALESCE(son_in_law_type,'') FROM spouses WHERE id = 1`).Scan(&got); err != nil {
		t.Fatalf("老库补列失败：%v", err)
	}
	if got != "" {
		t.Fatalf("老数据 son_in_law_type = %q, want 空（不显示标签）", got)
	}
}

// 后端按所属成员性别兜底：女儿（gender=2）的配偶可存 入赘/女婿；儿子（gender=1）的配偶恒为空。
// 同时验证 Create / Update / Get / ListByMember 的字段往返（JSON son_in_law_type）。
func TestSpouseSonInLawTypeOnlyForDaughter(t *testing.T) {
	cfg := &config.Config{DataDir: t.TempDir(), AdminUser: "admin", AdminPass: "pass"}
	database, err := dbpkg.Init(cfg)
	if err != nil {
		t.Fatalf("初始化测试库失败: %v", err)
	}
	defer database.Close()
	mustExec(t, database, `INSERT INTO members (id, generation, surname, given_name, name, gender, record_type) VALUES
		(1, 2, '李', '秀', '李秀', 2, '内纪'),
		(2, 2, '李', '强', '李强', 1, '内纪')`)

	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("role", RoleSuperAdmin)
		c.Set("user_id", 1)
		c.Set("username", "tester")
		c.Next()
	})
	sh := &SpouseHandler{DB: database}
	r.POST("/api/spouses", sh.Create)
	r.PUT("/api/spouses/:id", sh.Update)
	r.GET("/api/spouses/:id", sh.Get)

	post := func(body string) int64 {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/spouses", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("POST %s → %d %s", body, w.Code, w.Body.String())
		}
		var s Spouse
		if err := json.Unmarshal(w.Body.Bytes(), &s); err != nil {
			t.Fatalf("POST 响应解析失败: %v", err)
		}
		return s.ID
	}

	// ① 女儿（成员 1，女）的配偶标「入赘」→ 落库、接口返回
	daughterSpouseID := post(`{"member_id":1,"surname":"王","given_name":"赘","type":"正配","son_in_law_type":"入赘"}`)
	var got string
	if err := database.QueryRow(`SELECT COALESCE(son_in_law_type,'') FROM spouses WHERE id = ?`, daughterSpouseID).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if got != "入赘" {
		t.Fatalf("女儿配偶 son_in_law_type = %q, want 入赘", got)
	}
	// ② 儿子（成员 2，男）的配偶即使传了也归一为空（男性正常娶妻，无「入赘/女婿」概念）
	sonSpouseID := post(`{"member_id":2,"surname":"赵","given_name":"氏","type":"正配","son_in_law_type":"入赘"}`)
	if err := database.QueryRow(`SELECT COALESCE(son_in_law_type,'') FROM spouses WHERE id = ?`, sonSpouseID).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if got != "" {
		t.Fatalf("儿子配偶 son_in_law_type = %q, want 空（按性别兜底清掉）", got)
	}
	// ③ 编辑：入赘 → 女婿 → 未标（未知值归一为空）
	put := func(body string) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPut, "/api/spouses/"+strconvItoa(daughterSpouseID), strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("PUT %s → %d %s", body, w.Code, w.Body.String())
		}
	}
	put(`{"member_id":1,"surname":"王","given_name":"赘","type":"正配","son_in_law_type":"女婿"}`)
	if err := database.QueryRow(`SELECT COALESCE(son_in_law_type,'') FROM spouses WHERE id = ?`, daughterSpouseID).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if got != "女婿" {
		t.Fatalf("编辑后 son_in_law_type = %q, want 女婿", got)
	}
	put(`{"member_id":1,"surname":"王","given_name":"赘","type":"正配","son_in_law_type":""}`)
	if err := database.QueryRow(`SELECT COALESCE(son_in_law_type,'') FROM spouses WHERE id = ?`, daughterSpouseID).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if got != "" {
		t.Fatalf("清空后 son_in_law_type = %q, want 空", got)
	}
	// ④ GET 单条带出该字段
	put(`{"member_id":1,"surname":"王","given_name":"赘","type":"正配","son_in_law_type":"入赘"}`)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/spouses/"+strconvItoa(daughterSpouseID), nil))
	if w.Code != http.StatusOK {
		t.Fatalf("GET → %d %s", w.Code, w.Body.String())
	}
	var one Spouse
	if err := json.Unmarshal(w.Body.Bytes(), &one); err != nil {
		t.Fatal(err)
	}
	if one.SonInLawType != "入赘" {
		t.Fatalf("GET /api/spouses/:id son_in_law_type = %q, want 入赘", one.SonInLawType)
	}
}

// 成员详情（/members/:id）与树图/谱书共用接口（/members/with-spouses）要带出 son_in_law_type；
// 行传（/members/chuizhu）的配偶列同样带出（供行传/牒记式在关系字后括注）。
func TestSonInLawTypeInMemberEndpoints(t *testing.T) {
	cfg := &config.Config{DataDir: t.TempDir(), AdminUser: "admin", AdminPass: "pass"}
	database, err := dbpkg.Init(cfg)
	if err != nil {
		t.Fatalf("初始化测试库失败: %v", err)
	}
	defer database.Close()
	mustExec(t, database, `INSERT INTO members (id, generation, surname, given_name, name, gender, father_id, record_type, clan_type) VALUES
		(1, 1, '李', '甲', '李甲', 1, 0, '内纪', '本生'),
		(2, 2, '李', '秀', '李秀', 2, 1, '内纪', '本生'),
		(3, 2, '李', '强', '李强', 1, 1, '内纪', '本生')`)
	mustExec(t, database, `INSERT INTO spouses (id, member_id, surname, given_name, name, type, sort_order, son_in_law_type) VALUES
		(100, 2, '王', '赘', '王赘', '正配', 1, '入赘')`)

	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("role", RoleSuperAdmin)
		c.Set("user_id", 1)
		c.Set("username", "tester")
		c.Next()
	})
	mh := &MemberHandler{DB: database}
	r.GET("/api/members/with-spouses", mh.ListWithSpouses)
	r.GET("/api/members/chuizhu", mh.ListChuiZhu)

	// ① /members/with-spouses（树图/谱书/支谱共用）
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/members/with-spouses", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("with-spouses → %d %s", w.Code, w.Body.String())
	}
	var list []MemberWithSpouseList
	if err := json.Unmarshal(w.Body.Bytes(), &list); err != nil {
		t.Fatalf("with-spouses 解析失败: %v", err)
	}
	found := ""
	for _, m := range list {
		if m.ID != 2 {
			continue
		}
		for _, sp := range m.Spouses {
			if sp.ID == 100 {
				found = sp.SonInLawType
			}
		}
	}
	if found != "入赘" {
		t.Fatalf("with-spouses 配偶 son_in_law_type = %q, want 入赘", found)
	}

	// ② /members/chuizhu（行传/牒记式）
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/members/chuizhu", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("chuizhu → %d %s", w.Code, w.Body.String())
	}
	var resp ChuiZhuResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("chuizhu 解析失败: %v", err)
	}
	found = ""
	for _, pg := range resp.Pages {
		for _, gen := range pg.Generations {
			for _, m := range gen.Members {
				if m.ID != 2 {
					continue
				}
				for _, sp := range m.Spouses {
					if sp.ID == 100 {
						found = sp.SonInLawType
					}
				}
			}
		}
	}
	if found != "入赘" {
		t.Fatalf("chuizhu 配偶 son_in_law_type = %q, want 入赘", found)
	}
}

// 谱书配偶文案：男性配偶仍是 配/繼配/側室（老数据与改前逐字一致）；
// 五世一图（世系图）配偶文案：女儿（女性成员）的配偶仍写 入赘/女婿（未标=女婿），
// 不再出现正配/继配/侧室；男性配偶仍 配/繼配/側室。
func TestFormatSpouseOldWithSonInLaw(t *testing.T) {
	base := chuiZhuSpouse{surname: "王", name: "王氏", typ: "正配"}
	// 男性成员（儿子）的配偶：保持旧口径
	if got := formatSpouseOld([]chuiZhuSpouse{base}, 1); got != "配王氏" {
		t.Fatalf("老数据（未标）男性配偶文案变了：%q, want 配王氏", got)
	}
	rz := base
	rz.sonInLawType = "入赘"
	if got := formatSpouseOld([]chuiZhuSpouse{rz}, 1); got != "配王氏（入赘）" {
		t.Fatalf("男性配偶带旧标记文案 = %q, want 配王氏（入赘）", got)
	}
	nv := base
	nv.sonInLawType = "女婿"
	nv.death = "1990"
	// （卒）括注不显示口径：丧偶不补「卒」，只留女婿标记
	if got := formatSpouseOld([]chuiZhuSpouse{nv}, 1); got != "配王氏（女婿）" {
		t.Fatalf("男性配偶女婿+卒文案 = %q, want 配王氏（女婿）", got)
	}
	dead := base
	dead.death = "1990"
	// （卒）括注不显示口径：只有卒年也不补「卒」括注
	if got := formatSpouseOld([]chuiZhuSpouse{dead}, 1); got != "配王氏" {
		t.Fatalf("老数据（只有卒）男性配偶文案 = %q, want 配王氏", got)
	}
	// 女儿（女性成员）的配偶：入赘/招赘/嫖赘/由聘子/普通出嫁（未标=女婿）
	if got := formatSpouseOld([]chuiZhuSpouse{base}, 2); got != "女婿王氏" {
		t.Fatalf("女儿配偶未标文案 = %q, want 女婿王氏", got)
	}
	if got := formatSpouseOld([]chuiZhuSpouse{rz}, 2); got != "入赘王氏" {
		t.Fatalf("女儿配偶入赘文案 = %q, want 入赘王氏", got)
	}
	for _, k := range []string{"招赘", "嫖赘", "由聘子"} {
		sp := base
		sp.sonInLawType = k
		if got := formatSpouseOld([]chuiZhuSpouse{sp}, 2); got != k+"王氏" {
			t.Fatalf("女儿配偶 %s 文案 = %q, want %s王氏", k, got, k)
		}
	}
	// （卒）括注不显示口径：女儿配偶同样不补「卒」
	if got := formatSpouseOld([]chuiZhuSpouse{nv}, 2); got != "女婿王氏" {
		t.Fatalf("女儿配偶女婿+卒文案 = %q, want 女婿王氏", got)
	}
	if got := formatSpouseOld([]chuiZhuSpouse{dead}, 2); got != "女婿王氏" {
		t.Fatalf("女儿配偶只有卒文案 = %q, want 女婿王氏", got)
	}
}

// 行传配偶关系字：女儿配偶 → 「適」（入赘保留「入赘」），不写正配/继配；
// 五世一图/世系图（chart_rel）与其他视图仍保持 女婿/入赘；男性配偶两列都不变。
func TestChuiZhuDaughterSpouseBioRel(t *testing.T) {
	cfg := &config.Config{DataDir: t.TempDir(), AdminUser: "admin", AdminPass: "pass"}
	database, err := dbpkg.Init(cfg)
	if err != nil {
		t.Fatalf("初始化测试库失败: %v", err)
	}
	defer database.Close()
	mustExec(t, database, `INSERT INTO members (id, generation, surname, given_name, name, gender, father_id, record_type, clan_type) VALUES
		(1, 1, '李', '甲', '李甲', 1, 0, '内纪', '本生'),
		(2, 2, '李', '秀', '李秀', 2, 1, '内纪', '本生'),
		(3, 2, '李', '强', '李强', 1, 1, '内纪', '本生')`)
	mustExec(t, database, `INSERT INTO spouses (id, member_id, surname, given_name, name, type, sort_order, son_in_law_type) VALUES
		(100, 2, '王', '婿', '王婿', '正配', 1, '女婿'),
		(101, 2, '周', '赘', '周赘', '正配', 2, '入赘'),
		(104, 2, '吴', '招', '吴招', '正配', 3, '招赘'),
		(105, 2, '郑', '嫖', '郑嫖', '正配', 4, '嫖赘'),
		(106, 2, '冯', '聘', '冯聘', '正配', 5, '由聘子'),
		(102, 3, '钱', '氏', '钱氏', '正配', 1, ''),
		(103, 3, '孙', '氏', '孙氏', '继配', 2, '')`)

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
		t.Fatalf("chuizhu 解析失败: %v", err)
	}
	got := map[int64]ChuiZhuSpouse{}
	for _, pg := range resp.Pages {
		for _, gen := range pg.Generations {
			for _, m := range gen.Members {
				for _, sp := range m.Spouses {
					got[sp.ID] = sp
				}
			}
		}
	}
	want := []struct {
		id       int64
		rel      string
		chartRel string
		sonInLaw string
	}{
		{100, "適", "女婿", "女婿"},     // 普通出嫁：行传写 適，五世一图仍 女婿
		{101, "入赘", "入赘", "入赘"},    // 入赘：行传保留 入赘
		{104, "招赘", "招赘", "招赘"},    // 招赘（不改姓）
		{105, "嫖赘", "嫖赘", "嫖赘"},    // 嫖赘（图上用字）
		{106, "由聘子", "由聘子", "由聘子"}, // 由聘子
		{102, "配", "配", ""},        // 男性配偶不变
		{103, "繼配", "繼配", ""},      // 继配不变
	}
	for _, x := range want {
		sp, ok := got[x.id]
		if !ok {
			t.Errorf("缺少配偶 %d", x.id)
			continue
		}
		if sp.Rel != x.rel {
			t.Errorf("配偶 %d 行传 rel = %q, want %q", x.id, sp.Rel, x.rel)
		}
		if sp.ChartRel != x.chartRel {
			t.Errorf("配偶 %d chart_rel = %q, want %q", x.id, sp.ChartRel, x.chartRel)
		}
		if sp.SonInLawType != x.sonInLaw {
			t.Errorf("配偶 %d son_in_law_type = %q, want %q", x.id, sp.SonInLawType, x.sonInLaw)
		}
	}
}

// 显示名分：女性成员（女儿）的配偶 → 入赘/女婿（未标=女婿）；男性成员 → 原 type。
func TestSpouseDisplayType(t *testing.T) {
	cases := []struct {
		typ  string
		sil  string
		g    int
		want string
	}{
		{"正配", "", 2, "女婿"},
		{"继配", "", 2, "女婿"},
		{"侧室", "", 2, "女婿"},
		{"正配", "入赘", 2, "入赘"},
		{"正配", "招赘", 2, "招赘"},
		{"正配", "嫖赘", 2, "嫖赘"},
		{"正配", "由聘子", 2, "由聘子"},
		{"继配", "女婿", 2, "女婿"},
		{"正配", "入赘", 1, "正配"},
		{"继配", "", 1, "继配"},
		{"侧室", "", 0, "侧室"},
	}
	for _, c := range cases {
		if got := spouseDisplayType(c.typ, c.sil, c.g); got != c.want {
			t.Errorf("spouseDisplayType(%q,%q,%d) = %q, want %q", c.typ, c.sil, c.g, got, c.want)
		}
	}
}

// 女儿配偶保存时 type 固定为「正配」（Create/Update 都兜底），并保留 son_in_law_type；
// 男性配偶（儿子）的 type 仍按 正配/继配/侧室 正常保存。
func TestDaughterSpouseTypeFixedZhengpei(t *testing.T) {
	cfg := &config.Config{DataDir: t.TempDir(), AdminUser: "admin", AdminPass: "pass"}
	database, err := dbpkg.Init(cfg)
	if err != nil {
		t.Fatalf("初始化测试库失败: %v", err)
	}
	defer database.Close()
	mustExec(t, database, `INSERT INTO members (id, generation, surname, given_name, name, gender, record_type) VALUES
		(1, 2, '李', '秀', '李秀', 2, '内纪'),
		(2, 2, '李', '强', '李强', 1, '内纪')`)
	// 老数据：女儿名下已有一位「继配」配偶（sort_order=1），不批量改库
	mustExec(t, database, `INSERT INTO spouses (id, member_id, surname, given_name, name, type, sort_order) VALUES
		(100, 1, '王', '甲', '王甲', '继配', 1)`)

	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("role", RoleSuperAdmin)
		c.Set("user_id", 1)
		c.Set("username", "tester")
		c.Next()
	})
	sh := &SpouseHandler{DB: database}
	r.POST("/api/spouses", sh.Create)
	r.PUT("/api/spouses/:id", sh.Update)
	post := func(body string) (int64, string) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/spouses", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("POST %s → %d %s", body, w.Code, w.Body.String())
		}
		var s Spouse
		if err := json.Unmarshal(w.Body.Bytes(), &s); err != nil {
			t.Fatalf("解析 POST 响应失败: %v", err)
		}
		return s.ID, s.Type
	}

	// ① 女儿加第二位配偶（显式第 2 任，硬传 type=继配）→ 落库 type=正配、保留 son_in_law_type
	id2, typ := post(`{"member_id":1,"surname":"赵","given_name":"赘","type":"继配","son_in_law_type":"入赘","sort_order":2}`)
	if typ != "正配" {
		t.Fatalf("女儿新配偶响应 type = %q, want 正配", typ)
	}
	var gotType, gotSIL string
	var gotOrder int
	if err := database.QueryRow(`SELECT type, COALESCE(son_in_law_type,''), COALESCE(sort_order,0) FROM spouses WHERE id = ?`, id2).
		Scan(&gotType, &gotSIL, &gotOrder); err != nil {
		t.Fatal(err)
	}
	if gotType != "正配" || gotSIL != "入赘" || gotOrder != 2 {
		t.Fatalf("女儿新配偶 = type %q / son_in_law %q / sort %d，want 正配/入赘/2", gotType, gotSIL, gotOrder)
	}
	// 同名女儿名下遗留的旧「继配」在保存时一并归一为正配（仅该成员名下，非全库迁移）
	if err := database.QueryRow(`SELECT type FROM spouses WHERE id = 100`).Scan(&gotType); err != nil {
		t.Fatal(err)
	}
	if gotType != "正配" {
		t.Fatalf("女儿名下旧配偶 type = %q，保存后应归一为 正配", gotType)
	}
	// ② 女儿配偶编辑：硬传 type=侧室 → 仍落 正配
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPut, "/api/spouses/"+strconvItoa(id2),
		strings.NewReader(`{"member_id":1,"surname":"赵","given_name":"赘","type":"侧室","son_in_law_type":"女婿","sort_order":2}`))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("PUT 女儿配偶 → %d %s", w.Code, w.Body.String())
	}
	if err := database.QueryRow(`SELECT type, COALESCE(son_in_law_type,'') FROM spouses WHERE id = ?`, id2).Scan(&gotType, &gotSIL); err != nil {
		t.Fatal(err)
	}
	if gotType != "正配" || gotSIL != "女婿" {
		t.Fatalf("编辑后 = type %q / son_in_law %q，want 正配/女婿", gotType, gotSIL)
	}
	// ③ 儿子（男性成员）的配偶：type 仍按录入保存（继配不变）
	id3, typ := post(`{"member_id":2,"surname":"钱","given_name":"氏","type":"继配"}`)
	if typ != "继配" {
		t.Fatalf("儿子配偶响应 type = %q, want 继配（男性配偶不改）", typ)
	}
	if err := database.QueryRow(`SELECT type FROM spouses WHERE id = ?`, id3).Scan(&gotType); err != nil {
		t.Fatal(err)
	}
	if gotType != "继配" {
		t.Fatalf("儿子配偶库里 type = %q，want 继配", gotType)
	}
}

func strconvItoa(v int64) string { return strconv.FormatInt(v, 10) }
