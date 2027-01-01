package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestIsRuzhuiClanType(t *testing.T) {
	yes := []string{"入赘", "入贅", "招赘", "贅婿", "赘婿", "入赘某氏", " 入赘 "}
	no := []string{"", "本生", "嗣子", "兼祧", "养子", "出继外姓"}
	for _, s := range yes {
		if !isRuzhuiClanType(s) {
			t.Errorf("isRuzhuiClanType(%q) = false, want true", s)
		}
	}
	for _, s := range no {
		if isRuzhuiClanType(s) {
			t.Errorf("isRuzhuiClanType(%q) = true, want false", s)
		}
	}
}

// 入赘者（无父）在垂珠体里不作始祖/房祖；多根时只给主根标始祖，其余开基祖；妻由子女的生母推断。
func TestChuiZhuRuzhuiNotRoot(t *testing.T) {
	h, database := newGenerationTestEnv(t)
	mustExec(t, database, `INSERT INTO members (id, generation, surname, given_name, name, gender, father_id, mother_id, record_type, clan_type) VALUES
		(1, 1, '李', '甲', '李甲', 1, 0, 0, '内纪', '本生'),
		(2, 2, '李', '甲子', '李甲子', 1, 1, 0, '内纪', '本生'),
		(3, 2, '李', '秀', '李秀', 2, 1, 0, '内纪', '本生'),
		(4, 1, '王', '赘', '王赘', 1, 0, 0, '内纪', '入赘'),
		(5, 3, '王', '儿', '王儿', 1, 4, 3, '内纪', '本生'),
		(6, 1, '李', '乙', '李乙', 1, 0, 0, '内纪', '本生')`)
	w := callHandler(h.ListChuiZhu, httptest.NewRequest(http.MethodGet, "/api/members/chuizhu", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("ListChuiZhu 状态码 = %d body=%s", w.Code, w.Body.String())
	}
	var resp ChuiZhuResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("ListChuiZhu 解码失败: %v", err)
	}
	found := map[int64]ChuiZhuMember{}
	for _, pg := range resp.Pages {
		for _, gen := range pg.Generations {
			for _, m := range gen.Members {
				found[m.ID] = m
			}
		}
	}
	m1, ok := found[1]
	if !ok || m1.Rel != "始祖" {
		t.Fatalf("主根 1 应标「始祖」，实际 rel=%q（found=%v）", m1.Rel, keysOfChuiZhu(found))
	}
	if m6, ok := found[6]; ok && m6.Rel != "开基祖" {
		t.Fatalf("另一个同纪根 6 应标「开基祖」，实际 rel=%q", m6.Rel)
	}
	m4, ok := found[4]
	if !ok {
		t.Fatalf("入赘者 4 应仍在谱中（found=%v）", keysOfChuiZhu(found))
	}
	if strings.Contains(m4.Rel, "始祖") || strings.Contains(m4.Rel, "房祖") {
		t.Fatalf("入赘者不得标始祖/房祖，实际 rel=%q", m4.Rel)
	}
	if m4.Rel != "入赘李氏" {
		t.Fatalf("入赘者关系格应按子女 mother_id 推断妻姓 →「入赘李氏」，实际 rel=%q", m4.Rel)
	}
	if !strings.Contains(m4.Adopt, "入赘") || !strings.Contains(m4.Adopt, "李秀") {
		t.Fatalf("入赘者正文应含「入赘…妻李秀」，实际 adopt=%q", m4.Adopt)
	}
}

func TestIsChuzhuiClanType(t *testing.T) {
	for _, s := range []string{"出赘", "出贅", "出赘外姓", " 出赘 "} {
		if !isChuzhuiClanType(s) {
			t.Errorf("isChuzhuiClanType(%q) = false, want true", s)
		}
	}
	for _, s := range []string{"", "本生", "入赘", "招赘", "赘婿", "出继外姓"} {
		if isChuzhuiClanType(s) {
			t.Errorf("isChuzhuiClanType(%q) = true, want false", s)
		}
	}
	// 出赘绝不能被当成入赘/赘婿（否则会被挂到岳父名下）
	if isRuzhuiClanType("出赘") {
		t.Fatal("isRuzhuiClanType(出赘) = true，出赘不应按入赘处理")
	}
	if !isRuzhuiClanType("招赘") {
		t.Fatal("isRuzhuiClanType(招赘) 应保持 true（招赘也挂女方线）")
	}
}

// 招赘者与入赘者一样不作始祖、挂女方线，关系字按宗法类型写「招赘」；
// 出赘者不作始祖、不挂岳父，正文写「出赘（妻儿子女不再入本姓谱）」。
func TestChuiZhuRuzhuiKindAndChuzhui(t *testing.T) {
	h, database := newGenerationTestEnv(t)
	mustExec(t, database, `INSERT INTO members (id, generation, surname, given_name, name, gender, father_id, mother_id, record_type, clan_type) VALUES
		(1, 1, '李', '甲', '李甲', 1, 0, 0, '内纪', '本生'),
		(2, 2, '李', '秀', '李秀', 2, 1, 0, '内纪', '本生'),
		(3, 1, '周', '赘', '周赘', 1, 0, 0, '内纪', '招赘'),
		(4, 3, '周', '儿', '周儿', 1, 3, 2, '内纪', '本生'),
		(5, 1, '王', '出', '王出', 1, 0, 0, '内纪', '出赘'),
		(6, 2, '李', '秀二', '李秀二', 2, 1, 0, '内纪', '本生'),
		(7, 3, '王', '出儿', '王出儿', 1, 5, 6, '内纪', '本生')`)
	w := callHandler(h.ListChuiZhu, httptest.NewRequest(http.MethodGet, "/api/members/chuizhu", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("ListChuiZhu 状态码 = %d body=%s", w.Code, w.Body.String())
	}
	var resp ChuiZhuResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("ListChuiZhu 解码失败: %v", err)
	}
	found := map[int64]ChuiZhuMember{}
	for _, pg := range resp.Pages {
		for _, gen := range pg.Generations {
			for _, m := range gen.Members {
				found[m.ID] = m
			}
		}
	}
	m3, ok := found[3]
	if !ok {
		t.Fatalf("招赘者 3 应仍在谱中（found=%v）", keysOfChuiZhu(found))
	}
	if m3.Rel != "招赘李氏" {
		t.Fatalf("招赘者关系格应写「招赘李氏」，实际 %q", m3.Rel)
	}
	if !strings.Contains(m3.Adopt, "招赘") || !strings.Contains(m3.Adopt, "李秀") {
		t.Fatalf("招赘者正文应含「招赘…妻李秀」，实际 adopt=%q", m3.Adopt)
	}
	m5, ok := found[5]
	if !ok {
		t.Fatalf("出赘者 5 应仍在谱中（found=%v）", keysOfChuiZhu(found))
	}
	if m5.Rel != "出赘" {
		t.Fatalf("出赘者关系格应写「出赘」，实际 %q", m5.Rel)
	}
	if !strings.Contains(m5.Adopt, "出赘") || !strings.Contains(m5.Adopt, "妻儿子女不再入本姓谱") {
		t.Fatalf("出赘者正文应含「出赘（妻儿子女不再入本姓谱）」，实际 adopt=%q", m5.Adopt)
	}
	// 出赘者不得被入赘挂岳父逻辑收进去
	hang := ruzhuiHangFromDB(database)
	if _, ok := hang[5]; ok {
		t.Fatalf("出赘者 5 不应被挂到岳父名下：%+v", hang[5])
	}
	// 招赘者应仍可按子女母推断妻
	if _, ok := hang[3]; !ok {
		t.Fatalf("招赘者 3 应可挂女方线（岳父/妻推断），实际 %+v", hang)
	}
}
