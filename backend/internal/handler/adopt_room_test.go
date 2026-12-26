package handler

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

// 兼祧子女「按房」归属（members.lineage_adoption_id）回归：
//   - 新增字段返回：/members、/members/with-spouses、/members/:id、/:id/detail、/members/chuizhu；
//   - CSV 导出/导入带上「归属房ID」；老 CSV 没有该列不清空。
func TestLineageAdoptionIDEndpoints(t *testing.T) {
	_, database := newIOTestEnv(t)
	seedJiantiao(t, database) // 李承祧(4) 嗣父：李瑞兴(2)、李瑞祥(3)；李归生(5)、李归嗣(6)

	var room1, room2 int64
	if err := database.QueryRow(`SELECT id FROM member_adoptions WHERE member_id=4 ORDER BY sort_order, id LIMIT 1`).Scan(&room1); err != nil {
		t.Fatalf("读取第一条嗣父关系失败: %v", err)
	}
	if err := database.QueryRow(`SELECT id FROM member_adoptions WHERE member_id=4 ORDER BY sort_order, id LIMIT 1 OFFSET 1`).Scan(&room2); err != nil {
		t.Fatalf("读取第二条嗣父关系失败: %v", err)
	}
	mustExec(t, database, `UPDATE members SET lineage_side='嗣父', lineage_adoption_id=? WHERE id=6`, room2)

	h := &MemberHandler{DB: database}
	// /members
	w := callHandler(h.List, httptest.NewRequest(http.MethodGet, "/api/members", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("List: %d %s", w.Code, w.Body.String())
	}
	var list []Member
	if err := json.Unmarshal(w.Body.Bytes(), &list); err != nil {
		t.Fatalf("List 解码: %v", err)
	}
	if got := findMember(list, 6); got == nil || got.LineageAdoptionID != room2 {
		t.Fatalf("/members 李归嗣 lineage_adoption_id=%v want %d", got, room2)
	}
	// /members/with-spouses
	w = callHandler(h.ListWithSpouses, httptest.NewRequest(http.MethodGet, "/api/members/with-spouses", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("ListWithSpouses: %d %s", w.Code, w.Body.String())
	}
	var ws []MemberWithSpouseList
	if err := json.Unmarshal(w.Body.Bytes(), &ws); err != nil {
		t.Fatalf("ListWithSpouses 解码: %v", err)
	}
	foundWS := false
	for _, x := range ws {
		if x.ID == 6 {
			foundWS = true
			if x.LineageAdoptionID != room2 {
				t.Fatalf("/members/with-spouses 李归嗣 lineage_adoption_id=%d want %d", x.LineageAdoptionID, room2)
			}
		}
	}
	if !foundWS {
		t.Fatalf("/members/with-spouses 缺少李归嗣")
	}
	// /members/:id
	w = callHandlerWithParams(h.Get, httptest.NewRequest(http.MethodGet, "/api/members/6", nil), gin.Params{{Key: "id", Value: "6"}})
	if w.Code != http.StatusOK {
		t.Fatalf("Get: %d %s", w.Code, w.Body.String())
	}
	var one Member
	if err := json.Unmarshal(w.Body.Bytes(), &one); err != nil {
		t.Fatalf("Get 解码: %v", err)
	}
	if one.LineageAdoptionID != room2 {
		t.Fatalf("/members/:id 李归嗣 lineage_adoption_id=%d want %d", one.LineageAdoptionID, room2)
	}
	// /members/:id/detail
	w = callHandlerWithParams(h.GetWithSpouses, httptest.NewRequest(http.MethodGet, "/api/members/6/detail", nil), gin.Params{{Key: "id", Value: "6"}})
	if w.Code != http.StatusOK {
		t.Fatalf("GetWithSpouses: %d %s", w.Code, w.Body.String())
	}
	var detail MemberWithSpouses
	if err := json.Unmarshal(w.Body.Bytes(), &detail); err != nil {
		t.Fatalf("detail 解码: %v", err)
	}
	if detail.LineageAdoptionID != room2 {
		t.Fatalf("/members/:id/detail 李归嗣 lineage_adoption_id=%d want %d", detail.LineageAdoptionID, room2)
	}
	// /members/:id/children（父 4 名下子女应带归属）
	w = callHandlerWithParams(h.Children, httptest.NewRequest(http.MethodGet, "/api/members/4/children", nil), gin.Params{{Key: "id", Value: "4"}})
	if w.Code != http.StatusOK {
		t.Fatalf("Children: %d %s", w.Code, w.Body.String())
	}
	var kids []Member
	if err := json.Unmarshal(w.Body.Bytes(), &kids); err != nil {
		t.Fatalf("Children 解码: %v", err)
	}
	if got := findMember(kids, 6); got == nil || got.LineageAdoptionID != room2 {
		t.Fatalf("/members/:id/children 李归嗣 lineage_adoption_id=%v want %d", got, room2)
	}
	// /members/chuizhu
	w = callHandler(h.ListChuiZhu, httptest.NewRequest(http.MethodGet, "/api/members/chuizhu", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("ListChuiZhu: %d %s", w.Code, w.Body.String())
	}
	var cz ChuiZhuResponse
	if err := json.Unmarshal(w.Body.Bytes(), &cz); err != nil {
		t.Fatalf("chuizhu 解码: %v", err)
	}
	hit := false
	for _, pg := range cz.Pages {
		for _, g := range pg.Generations {
			for _, m := range g.Members {
				if m.ID == 6 {
					hit = true
					if m.LineageAdoptionID != room2 || m.LineageSide != "嗣父" {
						t.Fatalf("chuizhu 李归嗣 lineage_side=%q lineage_adoption_id=%d want 嗣父/%d", m.LineageSide, m.LineageAdoptionID, room2)
					}
				}
			}
		}
	}
	if !hit {
		t.Fatalf("chuizhu 未找到成员 6")
	}
}

// PUT /members/:id 仍能写入/保留 lineage_adoption_id（编辑已有子女换房）
func TestLineageAdoptionIDUpdate(t *testing.T) {
	_, database := newIOTestEnv(t)
	seedJiantiao(t, database)
	var room2 int64
	if err := database.QueryRow(`SELECT id FROM member_adoptions WHERE member_id=4 ORDER BY sort_order, id LIMIT 1 OFFSET 1`).Scan(&room2); err != nil {
		t.Fatalf("读取第二条嗣父关系失败: %v", err)
	}
	h := &MemberHandler{DB: database}
	w := callHandlerWithParams(h.Get, httptest.NewRequest(http.MethodGet, "/api/members/6", nil), gin.Params{{Key: "id", Value: "6"}})
	if w.Code != http.StatusOK {
		t.Fatalf("Get: %d %s", w.Code, w.Body.String())
	}
	var m Member
	if err := json.Unmarshal(w.Body.Bytes(), &m); err != nil {
		t.Fatalf("Get 解码: %v", err)
	}
	m.LineageAdoptionID = room2
	m.LineageSide = "嗣父"
	body, _ := json.Marshal(m)
	w = callHandlerWithParams(h.Update, httptest.NewRequest(http.MethodPut, "/api/members/6", bytes.NewReader(body)), gin.Params{{Key: "id", Value: "6"}})
	if w.Code != http.StatusOK {
		t.Fatalf("Update: %d %s", w.Code, w.Body.String())
	}
	var got int64
	var side string
	if err := database.QueryRow(`SELECT COALESCE(lineage_adoption_id,0), COALESCE(lineage_side,'') FROM members WHERE id=6`).Scan(&got, &side); err != nil {
		t.Fatal(err)
	}
	if got != room2 || side != "嗣父" {
		t.Fatalf("PUT 后 lineage_adoption_id=%d lineage_side=%q，want %d / 嗣父", got, side, room2)
	}
}

func TestLineageAdoptionIDCSVRoundTrip(t *testing.T) {
	src, srcDB := newIOTestEnv(t)
	seedJiantiao(t, srcDB)
	var room2 int64
	if err := srcDB.QueryRow(`SELECT id FROM member_adoptions WHERE member_id=4 ORDER BY sort_order, id LIMIT 1 OFFSET 1`).Scan(&room2); err != nil {
		t.Fatalf("读取第二条嗣父关系失败: %v", err)
	}
	mustExec(t, srcDB, `UPDATE members SET lineage_side='嗣父', lineage_adoption_id=? WHERE id=6`, room2)

	rows := exportCSV(t, src)
	if rows[0][len(rows[0])-1] != "归属" {
		t.Fatalf("「归属」应仍是最后一列，实际 %v", rows[0])
	}
	col := headerIndex(t, rows, "归属房ID")
	if got := rowByName(t, rows, "李归嗣")[col]; got != itoa(room2) {
		t.Fatalf("导出 归属房ID=%q want %d", got, room2)
	}
	if got := rowByName(t, rows, "李归生")[col]; got != "" {
		t.Fatalf("本房（0）导出应留空，实际 %q", got)
	}
	if got := rowByName(t, rows, "李承祧")[col]; got != "" {
		t.Fatalf("无归属导出应留空，实际 %q", got)
	}

	// 同库：清掉后导入应恢复（先清 lineage_adoption_id）
	mustExec(t, srcDB, `UPDATE members SET lineage_adoption_id=0`)
	w := importCSV(t, src, encodeCSV(rows), map[string]string{"mode": "abort"})
	if w.Code != http.StatusOK {
		t.Fatalf("导入失败: %d %s", w.Code, w.Body.String())
	}
	var got int64
	if err := srcDB.QueryRow(`SELECT COALESCE(lineage_adoption_id,0) FROM members WHERE id=6`).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if got != room2 {
		t.Fatalf("导入后 李归嗣 lineage_adoption_id=%d want %d", got, room2)
	}

	// 老 CSV（去掉归属房ID列）更新别的字段 → 原归属房保留
	oldRows := dropColumn(t, exportCSV(t, src), "归属房ID")
	setCell(t, oldRows, "李归生", "字", "旧模板字")
	w = importCSV(t, src, encodeCSV(oldRows), map[string]string{"mode": "abort"})
	if w.Code != http.StatusOK {
		t.Fatalf("旧 CSV 导入失败: %d %s", w.Code, w.Body.String())
	}
	if err := srcDB.QueryRow(`SELECT COALESCE(lineage_adoption_id,0) FROM members WHERE id=6`).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if got != room2 {
		t.Fatalf("老 CSV 不应清空已有归属房，实际 %d want %d", got, room2)
	}

	// 非法值只警告忽略，不影响整行
	bad := exportCSV(t, src)
	clearColumns(t, bad, "ID", "生父ID", "生母ID")
	setCell(t, bad, "李归嗣", "归属房ID", "abc")
	dst, dstDB := newIOTestEnv(t)
	pv := previewCSV(t, dst, encodeCSV(bad))
	if !pv.OK || pv.Stats.Invalid != 0 {
		t.Fatalf("非法归属房ID 不应导致整行失败: ok=%v invalid=%d", pv.OK, pv.Stats.Invalid)
	}
	warn := false
	for _, r := range pv.Rows {
		if r.Name != "李归嗣" {
			continue
		}
		for _, x := range r.Warnings {
			if strings.Contains(x, "归属房ID") {
				warn = true
			}
		}
	}
	if !warn {
		t.Fatalf("非法归属房ID 应记入导入警告")
	}
	w = importCSV(t, dst, encodeCSV(bad), map[string]string{"mode": "abort"})
	if w.Code != http.StatusOK {
		t.Fatalf("含非法归属房ID 的 CSV 导入失败: %d %s", w.Code, w.Body.String())
	}
	if err := dstDB.QueryRow(`SELECT COALESCE(lineage_adoption_id,0) FROM members WHERE name='李归嗣'`).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if got != 0 {
		t.Fatalf("非法值不应进库，实际 %d", got)
	}
}

func itoa(n int64) string {
	return strconv.FormatInt(n, 10)
}
