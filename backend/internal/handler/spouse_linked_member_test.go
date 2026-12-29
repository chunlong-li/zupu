package handler

import (
	"encoding/json"
	dbpkg "familytree/internal/db"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

// 上门女婿/族内女儿一人两记录：某甲妻(成员399)/某乙夫(成员400) 互为对方
// 配偶记录（361/362，只有姓名、字段空）。配偶详情应认定关联成员、补齐空
// 字段、带回子女；认定只读时归一，不回写改库。
func TestSpouseDetailLinkedMember(t *testing.T) {
	_, database := newGenerationTestEnv(t)
	mustExec(t, database, `INSERT INTO members
		(id, generation, surname, given_name, name, gender, father_id, mother_id, mother_spouse_id,
		 zi, native_place, current_place, burial_place, occupation, education, portrait, phone,
		 birth_calendar, birth_gregorian, death_calendar, death_gregorian, record_type, clan_type) VALUES
		(399, 20, '某', '甲妻', '某甲妻', 2, 0, 0, 0,
		 '甲字', '籍贯甲', '现居甲', '', '教师', '本科', '/upload/jiaqi.jpg', '13800000001',
		 'solar', '1972-03-04', 'lunar', '', '内纪', '本生'),
		(400, 20, '某', '乙夫', '某乙夫', 1, 0, 0, 0,
		 '乙字', '籍贯乙', '现居乙', '葬地乙', '工程师', '大专', '/upload/yifu.jpg', '13900000002',
		 'solar', '1970-01-02', 'solar', '2020-05-06', '内纪', '入赘'),
		(401, 21, '某', '子', '某子', 1, 400, 399, 0,
		 '', '', '', '', '', '', '', '', 'solar', '', 'lunar', '', '内纪', '本生'),
		(402, 21, '某', '女', '某女', 2, 400, 0, 362,
		 '', '', '', '', '', '', '', '', 'solar', '', 'lunar', '', '内纪', '本生')`)
	// 361 只有姓名 + 预置职业（验证只补空、不覆盖配偶记录已有值）；362 只有姓名
	mustExec(t, database, `INSERT INTO spouses (id, member_id, surname, given_name, name, type, occupation) VALUES
		(361, 399, '某', '乙夫', '某乙夫', '正配', '配偶记录职业'),
		(362, 400, '某', '甲妻', '某甲妻', '正配', '')`)

	sh := &SpouseHandler{DB: database}
	get := func(id int64) spouseDetailResponse {
		t.Helper()
		w := callHandlerWithParams(sh.Get,
			httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/spouses/%d", id), nil),
			gin.Params{{Key: "id", Value: fmt.Sprint(id)}})
		if w.Code != http.StatusOK {
			t.Fatalf("GET /spouses/%d = %d %s", id, w.Code, w.Body.String())
		}
		var resp spouseDetailResponse
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatalf("解析配偶详情失败: %v body=%s", err, w.Body.String())
		}
		return resp
	}
	childIDs := func(resp spouseDetailResponse) map[int64]bool {
		out := map[int64]bool{}
		for _, ch := range resp.Children {
			out[ch.ID] = true
		}
		return out
	}
	filledHas := func(resp spouseDetailResponse, field string) bool {
		for _, f := range resp.FilledFields {
			if f == field {
				return true
			}
		}
		return false
	}

	// 某乙夫配偶页（361，所属甲妻）：关联成员 400，空字段补齐，职业不覆盖
	r361 := get(361)
	if r361.LinkedMemberID != 400 || r361.LinkedMemberName != "某乙夫" || r361.Gender != 1 {
		t.Fatalf("361 应关联成员400某乙夫(男): linked=%d name=%q gender=%d",
			r361.LinkedMemberID, r361.LinkedMemberName, r361.Gender)
	}
	if r361.BirthGregorian != "1970-01-02" || r361.DeathGregorian != "2020-05-06" ||
		r361.Zi != "乙字" || r361.NativePlace != "籍贯乙" || r361.BurialPlace != "葬地乙" ||
		r361.Phone != "13900000002" || r361.Portrait != "/upload/yifu.jpg" {
		t.Fatalf("361 空字段未补齐: %+v", r361.Spouse)
	}
	if r361.Occupation != "配偶记录职业" || filledHas(r361, "occupation") {
		t.Fatalf("361 已有职业不应被成员记录覆盖: occupation=%q filled=%v", r361.Occupation, r361.FilledFields)
	}
	for _, f := range []string{"birth_gregorian", "death_gregorian", "zi", "native_place", "phone", "portrait"} {
		if !filledHas(r361, f) {
			t.Errorf("361 filled_fields 应含 %s: %v", f, r361.FilledFields)
		}
	}
	if ids := childIDs(r361); !ids[401] || !ids[402] || len(ids) != 2 {
		t.Fatalf("361 子女应为张子+张女: %v", r361.Children)
	}

	// 某甲妻配偶页（362，所属乙夫）：关联成员 399，子女齐全
	r362 := get(362)
	if r362.LinkedMemberID != 399 || r362.LinkedMemberName != "某甲妻" || r362.Gender != 2 {
		t.Fatalf("362 应关联成员399某甲妻(女): linked=%d name=%q gender=%d",
			r362.LinkedMemberID, r362.LinkedMemberName, r362.Gender)
	}
	if r362.BirthGregorian != "1972-03-04" || r362.Occupation != "教师" || r362.Education != "本科" ||
		r362.Phone != "13800000001" || r362.CurrentPlace != "现居甲" {
		t.Fatalf("362 空字段未补齐: %+v", r362.Spouse)
	}
	if ids := childIDs(r362); !ids[401] || !ids[402] || len(ids) != 2 {
		t.Fatalf("362 子女应为张子+张女: %v", r362.Children)
	}

	// 认定只填响应，不回写落库（老数据不擅自改）
	for id, want := range map[int64]int64{361: 0, 362: 0} {
		var got int64
		if err := database.QueryRow(`SELECT COALESCE(linked_member_id,0) FROM spouses WHERE id=?`, id).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Errorf("spouse %d linked_member_id 应保持 %d（不回写），实际 %d", id, want, got)
		}
	}
}

// 同名无互证不误合并、多候选不认定、普通谱外配偶子女照常、
// 子女互证与互指互证各自单独成立。
func TestSpouseDetailLinkGuards(t *testing.T) {
	_, database := newGenerationTestEnv(t)
	mustExec(t, database, `INSERT INTO members
		(id, generation, surname, given_name, name, gender, father_id, mother_id, mother_spouse_id, birth_gregorian) VALUES
		(500, 20, '张', '外夫', '张外夫', 1, 0, 0, 0, ''),
		(502, 21, '张', '外子', '张外子', 1, 500, 0, 501, ''),
		(503, 21, '张', '他子', '张他子', 1, 500, 0, 999, ''),
		(510, 20, '李', '夫', '李夫', 1, 0, 0, 0, ''),
		(610, 20, '张', '同名', '张同名', 2, 0, 0, 0, '1980-01-01'),
		(520, 20, '李', '双夫', '李双夫', 1, 0, 0, 0, ''),
		(620, 20, '王', '双', '王双', 2, 0, 0, 0, '1981-01-01'),
		(621, 20, '王', '双', '王双', 2, 0, 0, 0, '1982-01-01'),
		(530, 20, '赵', '夫', '赵夫', 1, 0, 0, 0, ''),
		(630, 20, '钱', '妻', '钱妻', 2, 0, 0, 0, '1983-01-01'),
		(631, 21, '赵', '子', '赵子', 1, 530, 630, 0, ''),
		(540, 20, '孙', '夫', '孙夫', 1, 0, 0, 0, ''),
		(640, 20, '周', '妻', '周妻', 2, 0, 0, 0, '1984-01-01')`)
	mustExec(t, database, `INSERT INTO spouses (id, member_id, surname, given_name, name, type, birth_gregorian) VALUES
		(501, 500, '王', '小花', '王小花', '正配', '1979-06-06'),
		(511, 510, '张', '同名', '张同名', '正配', ''),
		(521, 520, '王', '双', '王双', '正配', ''),
		(522, 620, '李', '双夫', '李双夫', '正配', ''),
		(523, 621, '李', '双夫', '李双夫', '正配', ''),
		(531, 530, '钱', '妻', '钱妻', '正配', ''),
		(541, 540, '周', '妻', '周妻', '正配', ''),
		(542, 640, '孙', '夫', '孙夫', '正配', '')`)

	sh := &SpouseHandler{DB: database}
	get := func(id int64) spouseDetailResponse {
		t.Helper()
		w := callHandlerWithParams(sh.Get,
			httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/spouses/%d", id), nil),
			gin.Params{{Key: "id", Value: fmt.Sprint(id)}})
		if w.Code != http.StatusOK {
			t.Fatalf("GET /spouses/%d = %d %s", id, w.Code, w.Body.String())
		}
		var resp spouseDetailResponse
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatalf("解析配偶详情失败: %v", err)
		}
		return resp
	}

	// 普通谱外配偶：不关联，子女按 mother_spouse_id 照常（不带他子）
	r := get(501)
	if r.LinkedMemberID != 0 || r.BirthGregorian != "1979-06-06" {
		t.Fatalf("普通配偶不应关联/改字段: linked=%d birth=%q", r.LinkedMemberID, r.BirthGregorian)
	}
	if len(r.Children) != 1 || r.Children[0].ID != 502 {
		t.Fatalf("普通配偶子女应只有张外子: %v", r.Children)
	}
	// 同名成员存在但无互证：不误合并、不补字段
	r = get(511)
	if r.LinkedMemberID != 0 || r.BirthGregorian != "" || len(r.Children) != 0 {
		t.Fatalf("同名无互证不应关联: linked=%d birth=%q children=%v", r.LinkedMemberID, r.BirthGregorian, r.Children)
	}
	// 两个同名候选都互证：不唯一，不认定
	if r = get(521); r.LinkedMemberID != 0 {
		t.Fatalf("多候选互证不应认定: linked=%d", r.LinkedMemberID)
	}
	// 仅子女父母互证（候选名下无配偶记录）
	if r = get(531); r.LinkedMemberID != 630 || r.BirthGregorian != "1983-01-01" {
		t.Fatalf("子女互证应关联630: linked=%d birth=%q", r.LinkedMemberID, r.BirthGregorian)
	}
	// 仅互指互证（无子女）：两侧都认定
	if r = get(541); r.LinkedMemberID != 640 || len(r.Children) != 0 {
		t.Fatalf("互指互证应关联640: linked=%d children=%v", r.LinkedMemberID, r.Children)
	}
	if r = get(542); r.LinkedMemberID != 540 {
		t.Fatalf("互指互证对侧应关联540: linked=%d", r.LinkedMemberID)
	}
	// 未认定的不回写
	for _, id := range []int64{501, 511, 521} {
		var got int64
		if err := database.QueryRow(`SELECT COALESCE(linked_member_id,0) FROM spouses WHERE id=?`, id).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != 0 {
			t.Errorf("spouse %d 不应回写关联，实际 %d", id, got)
		}
	}
}

// 手动新增配偶：互证成立响应带关联成员（读时归一，不回填对侧旧记录）；
// 同名无互证不关联。
func TestSpouseCreateAutoLink(t *testing.T) {
	_, database := newGenerationTestEnv(t)
	mustExec(t, database, `INSERT INTO members (id, generation, surname, given_name, name, gender) VALUES
		(399, 20, '某', '甲妻', '某甲妻', 2),
		(400, 20, '某', '乙夫', '某乙夫', 1),
		(510, 20, '李', '夫', '李夫', 1),
		(610, 20, '张', '同名', '张同名', 2)`)
	// 对侧配偶记录先建（无关联）
	mustExec(t, database, `INSERT INTO spouses (id, member_id, surname, given_name, name, type) VALUES
		(362, 400, '某', '甲妻', '某甲妻', '正配')`)

	sh := &SpouseHandler{DB: database}
	created, err := sh.applyCreate(&Spouse{MemberID: 399, Surname: "某", GivenName: "乙夫", Type: "正配"}, 1, "tester")
	if err != nil {
		t.Fatalf("新增配偶失败: %v", err)
	}
	if created.LinkedMemberID != 400 {
		t.Fatalf("新增配偶应自动关联成员400，实际 %d", created.LinkedMemberID)
	}
	var side int64
	if err := database.QueryRow(`SELECT COALESCE(linked_member_id,0) FROM spouses WHERE id=362`).Scan(&side); err != nil {
		t.Fatal(err)
	}
	if side != 0 {
		t.Fatalf("对侧旧配偶记录不应被回填，实际 %d（读时归一认定）", side)
	}

	created, err = sh.applyCreate(&Spouse{MemberID: 510, Surname: "张", GivenName: "同名", Type: "正配"}, 1, "tester")
	if err != nil {
		t.Fatalf("新增同名配偶失败: %v", err)
	}
	if created.LinkedMemberID != 0 {
		t.Fatalf("同名无互证不应关联，实际 %d", created.LinkedMemberID)
	}
}

// 导入后读时关联：甲妻行先于乙夫行，导入不回填，读取归一后两侧都认定；同名无互证不认定。
func TestImportSpouseAutoLink(t *testing.T) {
	h, database := newIOTestEnv(t)
	csvText := encodeCSV([][]string{
		{"姓名", "姓", "名", "世代", "性别", "宗法", "生父姓名", "生母姓名", "配偶"},
		{"某甲妻", "某", "甲妻", "20", "女", "本生", "", "", "某乙夫"},
		{"某乙夫", "某", "乙夫", "20", "男", "入赘", "", "", "某甲妻"},
		{"张子", "张", "子", "21", "男", "本生", "某乙夫", "某甲妻", ""},
		{"张夫", "张", "夫", "20", "男", "本生", "", "", "张同名"},
		{"张同名", "张", "同名", "20", "女", "本生", "", "", ""},
	})
	w := importCSV(t, h, csvText, map[string]string{"mode": "abort"})
	if w.Code != http.StatusOK {
		t.Fatalf("导入失败: %d %s", w.Code, w.Body.String())
	}
	linkedOf := func(ownerName, spouseName string) int64 {
		t.Helper()
		var spouseID int64
		err := database.QueryRow(`SELECT s.id FROM spouses s
			JOIN members m ON m.id = s.member_id WHERE m.name=? AND s.name=?`,
			ownerName, spouseName).Scan(&spouseID)
		if err != nil {
			t.Fatalf("查配偶关联 %s/%s 失败: %v", ownerName, spouseName, err)
		}
		return dbpkg.ResolveSpouseLinkedMembers(database)[spouseID]
	}
	memberIDOf := func(name string) int64 {
		t.Helper()
		var id int64
		if err := database.QueryRow(`SELECT id FROM members WHERE name=?`, name).Scan(&id); err != nil {
			t.Fatalf("查成员 %s 失败: %v", name, err)
		}
		return id
	}
	if got, want := linkedOf("某甲妻", "某乙夫"), memberIDOf("某乙夫"); got != want {
		t.Errorf("甲妻名下配偶乙夫应关联成员%d，实际 %d", want, got)
	}
	if got, want := linkedOf("某乙夫", "某甲妻"), memberIDOf("某甲妻"); got != want {
		t.Errorf("乙夫名下配偶甲妻应关联成员%d，实际 %d", want, got)
	}
	if got := linkedOf("张夫", "张同名"); got != 0 {
		t.Errorf("同名无互证导入不应关联，实际 %d", got)
	}
}
