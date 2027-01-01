package handler

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

// 配偶类型解析（Issue #4）：
//   - 类型列留空 → 全部按正配（不再默认第二任以后继配）；
//   - 类型列项数 == 配偶数 → 逐位对应；
//   - 类型列只填 1 个 → 全部套用；
//   - 数量对不上 → 警告 + 回退默认正配（不阻断）。
func TestParseSpouseRefsTypeResolution(t *testing.T) {
	cases := []struct {
		name       string
		namesRaw   string
		typesRaw   string
		wantNames  []string
		wantTypes  []string
		wantMode   string
		wantWarn   bool
		wantSumSub string
	}{
		{
			name: "类型留空全部正配", namesRaw: "陈氏、杨氏", typesRaw: "",
			wantNames: []string{"陈氏", "杨氏"}, wantTypes: []string{"正配", "正配"},
			wantMode: "default", wantSumSub: "类型列留空",
		},
		{
			name: "逐位对应", namesRaw: "陈氏、杨氏", typesRaw: "正配、继配",
			wantNames: []string{"陈氏", "杨氏"}, wantTypes: []string{"正配", "继配"},
			wantMode: "mapped", wantSumSub: "一一对应",
		},
		{
			name: "只填一个全部套用", namesRaw: "陈氏、杨氏、周氏", typesRaw: "侧室",
			wantNames: []string{"陈氏", "杨氏", "周氏"}, wantTypes: []string{"侧室", "侧室", "侧室"},
			wantMode: "single", wantSumSub: "全部套用",
		},
		{
			name: "数量不一致回退默认", namesRaw: "陈氏、杨氏", typesRaw: "正配、继配、侧室",
			wantNames: []string{"陈氏", "杨氏"}, wantTypes: []string{"正配", "正配"},
			wantMode: "mismatch", wantWarn: true, wantSumSub: "回退默认",
		},
		{
			name: "姓名后括注优先", namesRaw: "陈氏（正配）、杨氏（继配）", typesRaw: "",
			wantNames: []string{"陈氏", "杨氏"}, wantTypes: []string{"正配", "继配"},
			wantMode: "inline", wantSumSub: "括注",
		},
	}
	for _, tc := range cases {
		got := parseSpouseRefsEx(tc.namesRaw, tc.typesRaw)
		if len(got.Names) != len(tc.wantNames) {
			t.Fatalf("%s: names=%v，期望 %v", tc.name, got.Names, tc.wantNames)
		}
		for i := range tc.wantNames {
			if got.Names[i] != tc.wantNames[i] || got.Types[i] != tc.wantTypes[i] {
				t.Fatalf("%s: 第 %d 位 = %s/%s，期望 %s/%s", tc.name, i+1, got.Names[i], got.Types[i], tc.wantNames[i], tc.wantTypes[i])
			}
		}
		if got.Mode != tc.wantMode {
			t.Errorf("%s: Mode=%q，期望 %q", tc.name, got.Mode, tc.wantMode)
		}
		if tc.wantWarn && got.Warn == "" {
			t.Errorf("%s: 应给出数量不一致警告", tc.name)
		}
		if !tc.wantWarn && got.Warn != "" {
			t.Errorf("%s: 不应有警告，实际 %q", tc.name, got.Warn)
		}
		if got.Summary == "" || !strings.Contains(got.Summary, tc.wantSumSub) {
			t.Errorf("%s: Summary=%q，应包含 %q", tc.name, got.Summary, tc.wantSumSub)
		}
	}
}

func TestImportMultipleSpousesDefaultZhengpei(t *testing.T) {
	h, database := newIOTestEnv(t)
	mustExec(t, database, `INSERT OR REPLACE INTO settings(key, value) VALUES('family_surname', '李')`)
	csvText := encodeCSV([][]string{
		{"姓名", "姓", "名", "性别", "世代", "配偶", "配偶类型"},
		{"李测多配", "李", "测多配", "男", "1", "陈氏、杨氏", ""},
	})
	pv := previewCSV(t, h, csvText)
	if len(pv.Rows) != 1 || pv.Rows[0].Action != "create" {
		t.Fatalf("预览应创建 1 行，实际 %+v", pv.Rows)
	}
	if !strings.Contains(pv.Rows[0].SpouseSummary, "类型列留空") || !strings.Contains(pv.Rows[0].SpouseSummary, "正配、正配") {
		t.Fatalf("行预览摘要应写明类型留空→全部正配，实际 %q", pv.Rows[0].SpouseSummary)
	}
	if !strings.Contains(pv.SpouseSummary, "类型列留空、全部按正配 1 行") {
		t.Fatalf("表级配偶摘要不对：%q", pv.SpouseSummary)
	}
	for _, w := range pv.Warnings {
		if strings.Contains(w, "配偶关系异常") {
			t.Fatalf("导入预览不应出现「配偶关系异常」告警：%v", pv.Warnings)
		}
	}
	w := importCSV(t, h, csvText, map[string]string{"mode": "abort"})
	if w.Code != http.StatusOK {
		t.Fatalf("导入失败: %d %s", w.Code, w.Body.String())
	}
	var res map[string]interface{}
	_ = json.Unmarshal(w.Body.Bytes(), &res)
	if s, _ := res["spouse_summary"].(string); !strings.Contains(s, "类型列留空、全部按正配") {
		t.Fatalf("结果摘要应含配偶类型解析：%q", s)
	}
	rows, err := database.Query(`SELECT s.name, COALESCE(s.type,'') FROM spouses s JOIN members m ON m.id=s.member_id WHERE m.name='李测多配' ORDER BY s.sort_order, s.id`)
	if err != nil {
		t.Fatalf("查询配偶失败: %v", err)
	}
	defer rows.Close()
	var got []string
	for rows.Next() {
		var name, typ string
		if err := rows.Scan(&name, &typ); err != nil {
			t.Fatalf("扫描失败: %v", err)
		}
		got = append(got, name+":"+typ)
	}
	if len(got) != 2 || got[0] != "陈氏:正配" || got[1] != "杨氏:正配" {
		t.Fatalf("两配偶应全部正配，实际 %v", got)
	}
	var jipei int
	_ = database.QueryRow(`SELECT COUNT(*) FROM spouses WHERE type='继配'`).Scan(&jipei)
	if jipei != 0 {
		t.Fatalf("类型留空不应产生继配，实际 %d 条", jipei)
	}
}

func TestImportSpouseTypesMappedMismatchAndSingle(t *testing.T) {
	t.Run("逐位对应", func(t *testing.T) {
		h, database := newIOTestEnv(t)
		mustExec(t, database, `INSERT OR REPLACE INTO settings(key, value) VALUES('family_surname', '李')`)
		csvText := encodeCSV([][]string{
			{"姓名", "姓", "名", "性别", "世代", "配偶", "配偶类型"},
			{"李测映射", "李", "测映射", "男", "1", "陈氏、杨氏", "正配、继配"},
		})
		pv := previewCSV(t, h, csvText)
		if !strings.Contains(pv.Rows[0].SpouseSummary, "一一对应") {
			t.Fatalf("逐位对应摘要不对：%q", pv.Rows[0].SpouseSummary)
		}
		w := importCSV(t, h, csvText, map[string]string{"mode": "abort"})
		if w.Code != http.StatusOK {
			t.Fatalf("导入失败: %d %s", w.Code, w.Body.String())
		}
		var chen, yang string
		_ = database.QueryRow(`SELECT COALESCE(s.type,'') FROM spouses s JOIN members m ON m.id=s.member_id WHERE m.name='李测映射' AND s.name='陈氏'`).Scan(&chen)
		_ = database.QueryRow(`SELECT COALESCE(s.type,'') FROM spouses s JOIN members m ON m.id=s.member_id WHERE m.name='李测映射' AND s.name='杨氏'`).Scan(&yang)
		if chen != "正配" || yang != "继配" {
			t.Fatalf("逐位对应结果应为 正配/继配，实际 %q/%q", chen, yang)
		}
	})
	t.Run("数量不匹配警告并回退", func(t *testing.T) {
		h, database := newIOTestEnv(t)
		mustExec(t, database, `INSERT OR REPLACE INTO settings(key, value) VALUES('family_surname', '李')`)
		csvText := encodeCSV([][]string{
			{"姓名", "姓", "名", "性别", "世代", "配偶", "配偶类型"},
			{"李测不匹配", "李", "测不匹配", "男", "1", "陈氏、杨氏", "正配、继配、侧室"},
		})
		pv := previewCSV(t, h, csvText)
		if !strings.Contains(pv.Rows[0].SpouseSummary, "回退默认") {
			t.Fatalf("数量不匹配行摘要不对：%q", pv.Rows[0].SpouseSummary)
		}
		foundWarn := false
		for _, w := range pv.Warnings {
			if strings.Contains(w, "不一致") && strings.Contains(w, "回退默认") {
				foundWarn = true
			}
		}
		if !foundWarn {
			t.Fatalf("预览应给出数量不一致警告，实际 %v", pv.Warnings)
		}
		if len(pv.Rows) != 1 || pv.Rows[0].Action != "create" {
			t.Fatalf("数量不匹配不应阻断导入（仍应能创建），实际 %+v", pv.Rows)
		}
		w := importCSV(t, h, csvText, map[string]string{"mode": "abort"})
		if w.Code != http.StatusOK {
			t.Fatalf("数量不匹配不应阻断导入: %d %s", w.Code, w.Body.String())
		}
		var zheng, other int
		_ = database.QueryRow(`SELECT COUNT(*) FROM spouses s JOIN members m ON m.id=s.member_id WHERE m.name='李测不匹配' AND s.type='正配'`).Scan(&zheng)
		_ = database.QueryRow(`SELECT COUNT(*) FROM spouses s JOIN members m ON m.id=s.member_id WHERE m.name='李测不匹配' AND s.type<>'正配'`).Scan(&other)
		if zheng != 2 || other != 0 {
			t.Fatalf("数量不匹配应回退全部正配，实际 正配=%d 其它=%d", zheng, other)
		}
	})
	t.Run("只填一个全部套用", func(t *testing.T) {
		h, database := newIOTestEnv(t)
		mustExec(t, database, `INSERT OR REPLACE INTO settings(key, value) VALUES('family_surname', '李')`)
		csvText := encodeCSV([][]string{
			{"姓名", "姓", "名", "性别", "世代", "配偶", "配偶类型"},
			{"李测单类型", "李", "测单类型", "男", "1", "陈氏、杨氏", "侧室"},
		})
		w := importCSV(t, h, csvText, map[string]string{"mode": "abort"})
		if w.Code != http.StatusOK {
			t.Fatalf("导入失败: %d %s", w.Code, w.Body.String())
		}
		var n int
		_ = database.QueryRow(`SELECT COUNT(*) FROM spouses s JOIN members m ON m.id=s.member_id WHERE m.name='李测单类型' AND s.type='侧室'`).Scan(&n)
		if n != 2 {
			t.Fatalf("只填一个类型应全部套用侧室，实际 %d", n)
		}
	})
}

// 女儿配偶婚配类型（入赘/招赘/嫖赘/由聘子/普通出嫁）在 CSV 导入导出的兼容：
//   - 女性成员的「配偶类型」列直接写婚配字样 → 归 son_in_law_type，名分仍正配；
//   - 新列「配偶婚配」显式写 → 落 son_in_law_type；
//   - 男性成员的配偶即使写婚配字样也不落 son_in_law_type（按性别兜底清空）。
func TestImportSpouseSonInLawTypeColumn(t *testing.T) {
	h, database := newIOTestEnv(t)
	mustExec(t, database, `INSERT OR REPLACE INTO settings(key, value) VALUES('family_surname', '李')`)
	csvText := encodeCSV([][]string{
		{"姓名", "姓", "名", "性别", "世代", "配偶", "配偶类型", "配偶婚配"},
		{"李测女一", "李", "测女一", "女", "1", "王氏", "入赘", ""},
		{"李测女二", "李", "测女二", "女", "1", "周氏", "", "招赘"},
		{"李测女三", "李", "测女三", "女", "1", "吴氏、郑氏", "", "嫖赘、由聘子"},
		{"李测女四", "李", "测女四", "女", "1", "冯氏", "", "普通出嫁"},
		{"李测男一", "李", "测男一", "男", "1", "钱氏", "入赘", "入赘"},
	})
	if pv := previewCSV(t, h, csvText); len(pv.Rows) != 5 {
		t.Fatalf("预览应识别 5 行，实际 %d", len(pv.Rows))
	}
	w := importCSV(t, h, csvText, map[string]string{"mode": "abort"})
	if w.Code != http.StatusOK {
		t.Fatalf("导入失败: %d %s", w.Code, w.Body.String())
	}
	type want struct{ name, typ, sil string }
	wants := []want{
		{"李测女一", "正配", "入赘"},
		{"李测女二", "正配", "招赘"},
		{"李测女三", "正配", "嫖赘"},
		{"李测女三", "正配", "由聘子"},
		{"李测女四", "正配", "女婿"},
		{"李测男一", "入赘", ""}, // 男性成员不落 son_in_law_type；type 沿用原值（不破坏旧口径）
	}
	for _, x := range wants {
		var typ, sil string
		err := database.QueryRow(`SELECT COALESCE(s.type,''), COALESCE(s.son_in_law_type,'') FROM spouses s JOIN members m ON m.id=s.member_id WHERE m.name=? AND s.name IN (?, ?, ?) AND COALESCE(s.son_in_law_type,'')=? LIMIT 1`,
			x.name, "王氏", "周氏", "吴氏", x.sil).Scan(&typ, &sil)
		if err != nil {
			// 多配偶行需要按名字+婚配定位
			err = database.QueryRow(`SELECT COALESCE(s.type,''), COALESCE(s.son_in_law_type,'') FROM spouses s JOIN members m ON m.id=s.member_id WHERE m.name=? AND COALESCE(s.son_in_law_type,'')=? LIMIT 1`, x.name, x.sil).Scan(&typ, &sil)
		}
		if err != nil {
			t.Errorf("%s 未找到婚配=%q 的配偶：%v", x.name, x.sil, err)
			continue
		}
		if typ != x.typ || sil != x.sil {
			t.Errorf("%s 配偶 = type %q / son_in_law %q，期望 %q/%q", x.name, typ, sil, x.typ, x.sil)
		}
	}
}
