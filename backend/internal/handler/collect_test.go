package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

func collectJSON(t *testing.T, r http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	w := httptest.NewRecorder()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = "203.0.113.9:4567"
	r.ServeHTTP(w, req)
	return w
}

func TestCollectFlow(t *testing.T) {
	_, database := newGenerationTestEnv(t)
	mustExec(t, database, `INSERT OR REPLACE INTO settings (key, value) VALUES ('family_surname','李'), ('family_name','李氏族谱')`)
	mustExec(t, database, `INSERT INTO members (id, generation, surname, given_name, name, gender, record_type, clan_type, branch_id, branch) VALUES
		(1, 20, '李', '大', '李大', 1, '内纪', '本生', 0, ''),
		(2, 20, '王', '秀英', '王秀英', 2, '内纪', '本生', 0, '')`)
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("role", RoleSuperAdmin)
		c.Set("user_id", 1)
		c.Set("username", "tester")
		c.Next()
	})
	h := &CollectHandler{DB: database}
	d := &DraftHandler{DB: database}
	r.GET("/api/collect-tokens", h.ListTokens)
	r.POST("/api/collect-tokens", h.CreateToken)
	r.PUT("/api/collect-tokens/:id", h.UpdateToken)
	r.DELETE("/api/collect-tokens/:id", h.DeleteToken)
	r.GET("/api/collect/:token", h.PublicInfo)
	r.POST("/api/collect/:token/submit", h.Submit)
	r.GET("/api/collect/:token/status", h.SubmitStatus)
	r.POST("/api/drafts/:id/review", d.ReviewDraft)
	r.GET("/api/drafts", d.ListDrafts)

	// 1. 生成 token（允许补充）
	w := collectJSON(t, r, http.MethodPost, "/api/collect-tokens", `{"note":"长房微信群","expires_days":30,"allow_append":true}`)
	if w.Code != http.StatusOK {
		t.Fatalf("生成 token 失败 %d: %s", w.Code, w.Body.String())
	}
	var tok CollectToken
	if err := json.Unmarshal(w.Body.Bytes(), &tok); err != nil || tok.Token == "" || !tok.AllowAppend || tok.ExpiresAt == "" {
		t.Fatalf("token 返回不对: %s (%v)", w.Body.String(), err)
	}
	// 公开校验
	w = collectJSON(t, r, http.MethodGet, "/api/collect/"+tok.Token, "")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"valid":true`) || strings.Contains(w.Body.String(), "王大") {
		t.Fatalf("公开校验不对: %s", w.Body.String())
	}
	// 2. 提交新增
	payload := `{
		"surname":"李","given_name":"小明","gender":1,"generation":21,
		"father_name":"李大","mother_name":"王秀英",
		"birth":"1951","death":"失考","native_place":"浙江杭州","current_place":"浙江杭州西湖","biography":"采集生平","phone":"13800000001",
		"spouses":[{"surname":"张","given_name":"秀兰","type":"正配","birth":"1953"}],
		"children":[{"surname":"李","given_name":"小刚","gender":1,"birth":"1975","rank":"长子"}]
	}`
	w = collectJSON(t, r, http.MethodPost, "/api/collect/"+tok.Token+"/submit", payload)
	if w.Code != http.StatusOK {
		t.Fatalf("提交失败 %d: %s", w.Code, w.Body.String())
	}
	var sub struct {
		SubmissionID int64 `json:"submission_id"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &sub)
	if sub.SubmissionID <= 0 {
		t.Fatalf("没有 submission_id: %s", w.Body.String())
	}
	// 审核前不写正式成员
	var cnt int
	database.QueryRow(`SELECT COUNT(*) FROM members WHERE name='李小明'`).Scan(&cnt)
	if cnt != 0 {
		t.Fatalf("提交后不应直接进正式数据")
	}
	// 重复提交应被拦
	w = collectJSON(t, r, http.MethodPost, "/api/collect/"+tok.Token+"/submit", payload)
	if w.Code != http.StatusConflict {
		t.Fatalf("重复提交应 409，实际 %d: %s", w.Code, w.Body.String())
	}
	// 进度查询 pending
	w = collectJSON(t, r, http.MethodGet, "/api/collect/"+tok.Token+"/status?id="+itoa(sub.SubmissionID), "")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"pending"`) {
		t.Fatalf("进度查询不对: %s", w.Body.String())
	}
	// 3. 审核通过
	var draftID int64
	database.QueryRow(`SELECT id FROM edit_drafts WHERE entity_type='member' AND status='pending' ORDER BY id DESC LIMIT 1`).Scan(&draftID)
	w = collectJSON(t, r, http.MethodPost, "/api/drafts/"+itoa(draftID)+"/review", `{"action":"approve"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("审核通过失败 %d: %s", w.Code, w.Body.String())
	}
	// 校验成员字段
	var cid, fid, mid, mspID int64
	var gen int
	var birth, deathEra, phone, bio, np, cp string
	err := database.QueryRow(`SELECT id, generation, father_id, mother_id, mother_spouse_id, birth_gregorian, death_era, phone, biography, native_place, current_place FROM members WHERE name='李小明'`).
		Scan(&cid, &gen, &fid, &mid, &mspID, &birth, &deathEra, &phone, &bio, &np, &cp)
	if err != nil {
		t.Fatalf("审核后未找到李小明: %v", err)
	}
	if gen != 21 || fid != 1 || mid != 2 || birth != "1951" || deathEra != "失考" || phone != "13800000001" ||
		bio != "采集生平" || np != "浙江杭州" || cp != "浙江杭州西湖" {
		t.Fatalf("成员字段不对: gen=%d fid=%d mid=%d msp=%d birth=%q deathEra=%q phone=%q bio=%q np=%q cp=%q",
			gen, fid, mid, mspID, birth, deathEra, phone, bio, np, cp)
	}
	// 配偶
	var spName, spType, spBirth string
	if err := database.QueryRow(`SELECT name, type, birth_gregorian FROM spouses WHERE member_id=?`, cid).Scan(&spName, &spType, &spBirth); err != nil {
		t.Fatalf("配偶未创建: %v", err)
	}
	if spName != "张秀兰" || spType != "正配" || spBirth != "1953" {
		t.Fatalf("配偶字段不对: %s/%s/%s", spName, spType, spBirth)
	}
	// 子女
	var kidFid, kidGen int64
	var kidMsp int64
	var kidBirth string
	if err := database.QueryRow(`SELECT father_id, generation, mother_spouse_id, birth_gregorian FROM members WHERE name='李小刚'`).Scan(&kidFid, &kidGen, &kidMsp, &kidBirth); err != nil {
		t.Fatalf("子女未创建: %v", err)
	}
	if kidFid != cid || kidGen != 22 || kidMsp == 0 || kidBirth != "1975" {
		t.Fatalf("子女字段不对: fid=%d gen=%d msp=%d birth=%s", kidFid, kidGen, kidMsp, kidBirth)
	}
	// 提交状态变 approved
	w = collectJSON(t, r, http.MethodGet, "/api/collect/"+tok.Token+"/status?id="+itoa(sub.SubmissionID), "")
	if !strings.Contains(w.Body.String(), `"approved"`) {
		t.Fatalf("状态应 approved: %s", w.Body.String())
	}

	// 4. 补充已有成员（李小明）：更新手机/生平 + 加配偶
	//    先给他加一条过继关系，补充审核后不能被清掉（applyUpdate 会用草稿里的 adoptions 回写）
	mustExec(t, database, `INSERT INTO member_adoptions (member_id, father_id, kind) VALUES (`+itoa(cid)+`, `+itoa(fid)+`, '嗣父')`)
	w = collectJSON(t, r, http.MethodPost, "/api/collect/"+tok.Token+"/submit", `{
		"target_member_name":"李小明","target_generation":21,
		"phone":"13900000002","biography":"补充说明",
		"spouses":[{"surname":"赵","given_name":"二娘","type":"继配"}]
	}`)
	if w.Code != http.StatusOK {
		t.Fatalf("补充提交失败 %d: %s", w.Code, w.Body.String())
	}
	var draft2 int64
	database.QueryRow(`SELECT id FROM edit_drafts WHERE entity_type='member' AND action='update' AND status='pending' ORDER BY id DESC LIMIT 1`).Scan(&draft2)
	if draft2 == 0 {
		t.Fatalf("补充未生成 update 草稿")
	}
	// 审核前不更新
	var phoneBefore string
	database.QueryRow(`SELECT phone FROM members WHERE id=?`, cid).Scan(&phoneBefore)
	if phoneBefore != "13800000001" {
		t.Fatalf("补充审核前不应改正式数据")
	}
	w = collectJSON(t, r, http.MethodPost, "/api/drafts/"+itoa(draft2)+"/review", `{"action":"approve"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("补充审核通过失败 %d: %s", w.Code, w.Body.String())
	}
	var phoneAfter, bioAfter string
	database.QueryRow(`SELECT phone, biography FROM members WHERE id=?`, cid).Scan(&phoneAfter, &bioAfter)
	if phoneAfter != "13900000002" || !strings.Contains(bioAfter, "补充说明") || !strings.Contains(bioAfter, "采集生平") {
		t.Fatalf("补充未生效或覆盖了原生平: phone=%s bio=%q", phoneAfter, bioAfter)
	}
	var spCount int
	database.QueryRow(`SELECT COUNT(*) FROM spouses WHERE member_id=?`, cid).Scan(&spCount)
	if spCount != 2 {
		t.Fatalf("补充配偶未创建，spouses=%d", spCount)
	}
	var adCount int
	database.QueryRow(`SELECT COUNT(*) FROM member_adoptions WHERE member_id=?`, cid).Scan(&adCount)
	if adCount != 1 {
		t.Fatalf("补充审核不应清掉原有继关系，adoptions=%d", adCount)
	}
}

func TestCollectTokenExpiryAndLimit(t *testing.T) {
	_, database := newGenerationTestEnv(t)
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("role", RoleSuperAdmin)
		c.Set("user_id", 1)
		c.Set("username", "tester")
		c.Next()
	})
	h := &CollectHandler{DB: database}
	r.POST("/api/collect-tokens", h.CreateToken)
	r.GET("/api/collect/:token", h.PublicInfo)
	r.POST("/api/collect/:token/submit", h.Submit)
	w := collectJSON(t, r, http.MethodPost, "/api/collect-tokens", `{"note":"x","expires_days":7}`)
	var tok CollectToken
	_ = json.Unmarshal(w.Body.Bytes(), &tok)
	// 直接改库过期
	past := time.Now().Add(-time.Hour).Format(time.RFC3339)
	mustExec(t, database, `UPDATE collect_tokens SET expires_at = '`+past+`' WHERE id = `+itoa(tok.ID))
	w = collectJSON(t, r, http.MethodGet, "/api/collect/"+tok.Token, "")
	if !strings.Contains(w.Body.String(), `"valid":false`) || !strings.Contains(w.Body.String(), "过期") {
		t.Fatalf("过期 token 应提示: %s", w.Body.String())
	}
	w = collectJSON(t, r, http.MethodPost, "/api/collect/"+tok.Token+"/submit", `{"given_name":"甲","gender":1,"generation":2}`)
	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "过期") {
		t.Fatalf("过期 token 提交应报错: %d %s", w.Code, w.Body.String())
	}
	// 限流函数本身
	key := "test-" + time.Now().Format("150405.000000000")
	if ok, _ := collectRateAllow(key, 2, time.Minute); !ok {
		t.Fatalf("第 1 次应放行")
	}
	if ok, _ := collectRateAllow(key, 2, time.Minute); !ok {
		t.Fatalf("第 2 次应放行")
	}
	if ok, wait := collectRateAllow(key, 2, time.Minute); ok || wait <= 0 {
		t.Fatalf("第 3 次应限流并返回等待秒数")
	}
}

// 采集表单的配偶婚配类型（女儿配偶 son_in_law_type）：提交→审核→落库保留；
// 男性成员提交的配偶按后端性别兜底清空（不落库）。
func TestCollectSpouseSonInLawType(t *testing.T) {
	_, database := newGenerationTestEnv(t)
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("role", RoleSuperAdmin)
		c.Set("user_id", 1)
		c.Set("username", "tester")
		c.Next()
	})
	h := &CollectHandler{DB: database}
	d := &DraftHandler{DB: database}
	r.POST("/api/collect-tokens", h.CreateToken)
	r.POST("/api/collect/:token/submit", h.Submit)
	r.POST("/api/drafts/:id/review", d.ReviewDraft)

	w := collectJSON(t, r, http.MethodPost, "/api/collect-tokens", `{"note":"婚配","expires_days":30}`)
	if w.Code != http.StatusOK {
		t.Fatalf("生成 token 失败 %d: %s", w.Code, w.Body.String())
	}
	var tok CollectToken
	_ = json.Unmarshal(w.Body.Bytes(), &tok)

	payload := `{
		"surname":"李","given_name":"采女","gender":2,"generation":21,
		"spouses":[
			{"surname":"王","given_name":"招","type":"正配","son_in_law_type":"招赘"},
			{"surname":"周","given_name":"赘","type":"正配","son_in_law_type":"入赘"}
		]
	}`
	w = collectJSON(t, r, http.MethodPost, "/api/collect/"+tok.Token+"/submit", payload)
	if w.Code != http.StatusOK {
		t.Fatalf("提交失败 %d: %s", w.Code, w.Body.String())
	}
	var draftID int64
	database.QueryRow(`SELECT id FROM edit_drafts WHERE entity_type='member' AND status='pending' ORDER BY id DESC LIMIT 1`).Scan(&draftID)
	if draftID == 0 {
		t.Fatal("未生成草稿")
	}
	w = collectJSON(t, r, http.MethodPost, "/api/drafts/"+itoa(draftID)+"/review", `{"action":"approve"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("审核失败 %d: %s", w.Code, w.Body.String())
	}
	rows, err := database.Query(`SELECT COALESCE(s.name,''), COALESCE(s.type,''), COALESCE(s.son_in_law_type,'') FROM spouses s JOIN members m ON m.id=s.member_id WHERE m.name='李采女' ORDER BY s.sort_order, s.id`)
	if err != nil {
		t.Fatalf("查询配偶失败：%v", err)
	}
	defer rows.Close()
	got := []string{}
	for rows.Next() {
		var name, typ, sil string
		if err := rows.Scan(&name, &typ, &sil); err != nil {
			t.Fatalf("扫描失败：%v", err)
		}
		got = append(got, name+":"+typ+":"+sil)
	}
	if len(got) != 2 || got[0] != "王招:正配:招赘" || got[1] != "周赘:正配:入赘" {
		t.Fatalf("女儿配偶婚配类型落库不对：%v", got)
	}
}
