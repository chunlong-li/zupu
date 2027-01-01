package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

// 行传按配偶分组的母亲归属（2026-12-31）：
//   - sons / daughters 的每个条目带 mother_spouse_id（归一后的父亲配偶条目 id）；
//   - 显式 mother_spouse_id 命中 → 保留；
//   - mother_id 指向与某配偶互证关联的女性成员 → 归该配偶；
//   - 老数据把配偶条目 id 写进 mother_id（该 id 不是成员）→ 归该配偶；
//   - 无母信息 → 0（由前端按 mother_default 决定归正配或留父亲直连）；
//   - 亲生女儿进 daughters（行传「生女N」用）；入继/收养的不算「生女」；
//   - 嗣子仍进 adopt_son_list，不被母亲分组吞掉、也不混进 sons。
func TestChuiZhuChildMotherAttribution(t *testing.T) {
	_, database := newIOTestEnv(t)
	h := &MemberHandler{DB: database}
	mustExec(t, database, `INSERT OR REPLACE INTO settings(key, value) VALUES('family_surname', '李')`)
	mustExec(t, database, `INSERT INTO members (id, generation, surname, given_name, name, gender, father_id, mother_id, mother_spouse_id, record_type, birth_father_text) VALUES
		(1, 1, '李', '甲', '李甲', 1, 0, 0, 0, '内纪', ''),
		(11, 2, '李', '一一', '李一一', 1, 1, 0, 0, '内纪', ''),
		(12, 2, '李', '一二', '李一二', 1, 1, 0, 0, '内纪', ''),
		(13, 2, '李', '一三', '李一三', 1, 1, 0, 0, '内纪', ''),
		(14, 2, '李', '一四', '李一四', 1, 1, 0, 0, '内纪', ''),
		(15, 2, '李', '女一', '李女一', 2, 1, 0, 0, '内纪', ''),
		(16, 2, '李', '一六', '李一六', 1, 1, 0, 0, '内纪', ''),
		(17, 2, '李', '一七', '李一七', 1, 1, 0, 0, '内纪', ''),
		(20, 2, '李', '秀', '李秀', 2, 0, 0, 0, '内纪', ''),
		(18, 2, '李', '养女', '李养女', 2, 0, 0, 0, '内纪', '谱外某氏'),
		(19, 2, '李', '嗣子', '李嗣子', 1, 0, 0, 0, '内纪', '谱外某氏')`)
	// 配偶：1=正配、4=侧室（关联成员 20，供 mother_id 归一）、50=侧室（供老数据 mother_id=配偶 id）
	mustExec(t, database, `INSERT INTO spouses (id, member_id, surname, given_name, name, type, sort_order, linked_member_id) VALUES
		(1, 1, '王', '', '王氏', '正配', 1, 0),
		(4, 1, '赵', '', '赵氏', '侧室', 3, 20),
		(50, 1, '周', '', '周氏', '侧室', 4, 0)`)
	// 母亲归属：11/12/13→1（显式）、14/15→4（显式）、16 mother_id=20→配偶 4、17 mother_id=50→配偶 50
	mustExec(t, database, `UPDATE members SET mother_spouse_id=1 WHERE id IN (11,12,13)`)
	mustExec(t, database, `UPDATE members SET mother_spouse_id=4 WHERE id IN (14,15)`)
	mustExec(t, database, `UPDATE members SET mother_id=20 WHERE id=16`)
	mustExec(t, database, `UPDATE members SET mother_id=50 WHERE id=17`)
	// 18 养女、19 嗣子（生父都在谱外）→ 入继到 1 名下
	mustExec(t, database, `INSERT INTO member_adoptions (member_id, father_id, kind, sort_order) VALUES (18, 1, '嗣父', 0), (19, 1, '嗣父', 0)`)

	w := callHandler(h.ListChuiZhu, httptest.NewRequest(http.MethodGet, "/api/members/chuizhu", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("ListChuiZhu 状态码 = %d body=%s", w.Code, w.Body.String())
	}
	var resp ChuiZhuResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("解码失败: %v", err)
	}
	var got *ChuiZhuMember
	for pi := range resp.Pages {
		for gi := range resp.Pages[pi].Generations {
			for mi := range resp.Pages[pi].Generations[gi].Members {
				m := &resp.Pages[pi].Generations[gi].Members[mi]
				if m.ID == 1 {
					got = m
				}
			}
		}
	}
	if got == nil {
		t.Fatal("行传响应里找不到成员 1")
	}
	if got.Gender != 1 {
		t.Errorf("成员1 gender = %d，want 1", got.Gender)
	}

	wantSonMother := map[int64]int64{11: 1, 12: 1, 13: 1, 14: 4, 16: 4, 17: 50}
	if len(got.Sons) != len(wantSonMother) {
		t.Fatalf("sons 数量 = %d，want %d（%+v）", len(got.Sons), len(wantSonMother), got.Sons)
	}
	for _, s := range got.Sons {
		want, ok := wantSonMother[s.ID]
		if !ok {
			t.Errorf("sons 出现意外成员 %d（%s）", s.ID, s.Name)
			continue
		}
		if s.MotherSpouseID != want {
			t.Errorf("子 %d(%s) mother_spouse_id = %d，want %d", s.ID, s.Name, s.MotherSpouseID, want)
		}
	}
	// 亲生女儿只有 15（母亲=侧室 4）；入继养女 18 不算生女
	if len(got.Daughters) != 1 {
		t.Fatalf("daughters = %+v，want 只有亲生女 15", got.Daughters)
	}
	if got.Daughters[0].ID != 15 || got.Daughters[0].MotherSpouseID != 4 {
		t.Errorf("女儿归属 = %+v，want id=15 mother_spouse_id=4", got.Daughters[0])
	}
	// 配偶 Type 下发（前端按母亲分组认「正配」），按名分排序：正配→侧室…
	if len(got.Spouses) != 3 || got.Spouses[0].Type != "正配" {
		t.Errorf("spouses = %+v，want 3 位且正配排首位并带 type", got.Spouses)
	}
	// 嗣子 19 仍在 AdoptSonList；养女 18 不进嗣子列表（旧口径），但两者都不混进 sons / daughters
	if len(got.AdoptSonList) != 1 || got.AdoptSonList[0].ID != 19 {
		t.Errorf("AdoptSonList = %+v，want 只有嗣子 19", got.AdoptSonList)
	}
	if got.AdoptChildren != "嗣子1" {
		t.Errorf("AdoptChildren = %q，want 嗣子1", got.AdoptChildren)
	}
}
