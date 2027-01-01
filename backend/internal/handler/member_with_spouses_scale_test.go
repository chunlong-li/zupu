package handler

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// 回归（实测「各视图都没有内容、搜索不出结果」）：
// ListWithSpouses 不应引入逐成员/逐配偶的全表解析（PR 曾在 with-spouses
// 里逐成员 normalizeSpouseLinks）。世系筛选 areSpouses 需要 linked 时，
// 只允许 ResolveSpouseLinkedMembers 一次快照解析（两条查询 + 内存匹配），
// 不逐成员查库、不合成双向推导记录。1400 人 /
// 700 位有配偶成员时应在 2 秒内返回且数据完整（含房支范围 +
// include_ancestors）。
func TestListWithSpousesScaleNoTimeout(t *testing.T) {
	h, database := newGenerationTestEnv(t)
	mustExec(t, database, `INSERT INTO branches (id, name, parent_id, path, level) VALUES
		(1, '甲沟', 0, '1', 1), (2, '乙坡', 1, '1.2', 2)`)
	tx, err := database.Begin()
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 1400; i++ {
		father := 0
		if i > 1 {
			father = i / 3
			if father < 1 {
				father = 1
			}
		}
		branch := 1
		if i > 1300 {
			branch = 2
		}
		if _, err := tx.Exec(`INSERT INTO members (id, generation, surname, given_name, name, gender, father_id, branch_id, branch, record_type, clan_type) VALUES (?, 10, '某', ?, ?, 1, ?, ?, '甲沟', '内纪', '本生')`,
			i, fmt.Sprintf("某%d", i), fmt.Sprintf("某某%d", i), father, branch); err != nil {
			t.Fatal(err)
		}
		if i%2 == 0 {
			if _, err := tx.Exec(`INSERT INTO spouses (member_id, surname, name, type) VALUES (?, '王', '王氏', '正配')`, i); err != nil {
				t.Fatal(err)
			}
		}
	}
	// 一对同谱夫妻（双向各一条配偶记录）：with-spouses 只补 linked/partner
	// 读时归一，不合成双向推导记录（条数不增）
	if _, err := tx.Exec(`INSERT INTO members (id, generation, surname, given_name, name, gender, father_id, branch_id, branch, record_type, clan_type) VALUES
		(1999, 10, '某', '某1999', '某某1999', 1, 0, 1, '甲沟', '内纪', '本生'),
		(2000, 10, '某', '甲妻', '某甲妻', 2, 0, 1, '甲沟', '内纪', '本生')`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(`INSERT INTO spouses (id, member_id, surname, name, type) VALUES
		(9001, 1999, '某', '某甲妻', '正配'), (9002, 2000, '某', '某某1999', '正配')`); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}

	for _, url := range []string{
		"/api/members/with-spouses",
		"/api/members/with-spouses?branch_id=1&include_children=1&include_ancestors=1",
	} {
		start := time.Now()
		w := callHandler(h.ListWithSpouses, httptest.NewRequest(http.MethodGet, url, nil))
		dur := time.Since(start)
		if w.Code != http.StatusOK {
			t.Fatalf("%s -> %d %s", url, w.Code, w.Body.String())
		}
		var list []MemberWithSpouseList
		if err := json.Unmarshal(w.Body.Bytes(), &list); err != nil {
			t.Fatalf("%s 解析失败: %v", url, err)
		}
		if len(list) != 1402 {
			t.Fatalf("%s 返回 %d 人，期望 1402（数据不完整）", url, len(list))
		}
		spouseOwners := 0
		for _, m := range list {
			if len(m.Spouses) > 0 {
				spouseOwners++
			}
		}
		if spouseOwners < 700 {
			t.Fatalf("%s 有配偶成员 %d，期望 >=700（配偶整批丢失）", url, spouseOwners)
		}
		if dur > 2*time.Second {
			t.Fatalf("%s 耗时 %v，超过 2 秒（逐成员全量解析配偶关联的回归；前端超时 10 秒）", url, dur)
		}
		t.Logf("%s -> %d 人, 耗时 %v", url, len(list), dur)
	}

	// 搜索接口同等规模应即时有结果（视图空白时搜索定位无结果的另一面）
	w := callHandler(h.Search, httptest.NewRequest(http.MethodGet, "/api/members/search?q=某某100", nil))
	if w.Code != http.StatusOK || w.Body.Len() < 10 {
		t.Fatalf("search -> %d %s", w.Code, w.Body.String())
	}
}
