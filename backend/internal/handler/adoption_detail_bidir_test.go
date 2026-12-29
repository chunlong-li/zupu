package handler

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

// 过继详情双向显示（2026-12-27 补充）：开关开时继父页显示继子、继子页显示继父，母系一样；
// 生父/生母页仍显示出继子并标「出继」。开关关时只显示在生父/生母下（生亲未记除外）。
func TestAdoptionDetailBidirectional(t *testing.T) {
	h, database := newGenerationTestEnv(t)
	mustExec(t, database, `INSERT INTO members (id, generation, surname, given_name, name, gender, father_id, mother_id, record_type, clan_type) VALUES
		(1, 20, '张', '生父', '张生父', 1, 0, 0, '内纪', '本生'),
		(2, 20, '王', '生母', '王生母', 2, 0, 0, '内纪', '本生'),
		(3, 20, '张', '嗣父', '张嗣父', 1, 0, 0, '内纪', '本生'),
		(4, 20, '李', '嗣母', '李嗣母', 2, 0, 0, '内纪', '本生'),
		(5, 21, '张', '继子', '张继子', 1, 1, 2, '内纪', '嗣子'),
		(6, 21, '张', '义子', '张义子', 1, 0, 0, '内纪', '养子')`)
	saveAdoptions(database, 5, []Adoption{{FatherID: 3, MotherID: 4, Kind: "嗣父"}})
	saveAdoptions(database, 6, []Adoption{{FatherID: 3, Kind: "养父"}})

	childrenOf := func(id int64) map[int64]string {
		w := callHandlerWithParams(h.Children, httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/members/%d/children", id), nil), gin.Params{{Key: "id", Value: fmt.Sprint(id)}})
		var children []Member
		if err := json.Unmarshal(w.Body.Bytes(), &children); err != nil {
			t.Fatalf("children(%d) 解析失败: %v body=%s", id, err, w.Body.String())
		}
		out := map[int64]string{}
		for _, ch := range children {
			out[ch.ID] = ch.ChildAdoptKind
		}
		return out
	}

	// 开关开（默认）：四方都显示
	if got := childrenOf(3); got[5] != "嗣父" || got[6] != "养父" {
		t.Fatalf("嗣父页子女应含继子(嗣父)+义子(养父): %v", got)
	}
	if got := childrenOf(4); got[5] != "嗣母" {
		t.Fatalf("嗣母页子女应含继子(嗣母): %v", got)
	}
	if got := childrenOf(1); got[5] != "出继" {
		t.Fatalf("生父页应显示出继子并标出继: %v", got)
	}
	if got := childrenOf(2); got[5] != "出继" {
		t.Fatalf("生母页应显示出继子并标出继: %v", got)
	}
	// 继子页显示继父+嗣母（详情 adoptions 带姓名）
	ads := loadAdoptions(database, 5)
	if len(ads) != 1 || ads[0].FatherID != 3 || ads[0].FatherName != "张嗣父" || ads[0].MotherID != 4 || ads[0].MotherName != "李嗣母" {
		t.Fatalf("继子页应显示嗣父+嗣母: %+v", ads)
	}

	// 开关关：只显示在生父/生母下；生父未记的义子仍挂养父（与树图一致）
	mustExec(t, database, `INSERT OR REPLACE INTO settings (key, value) VALUES ('adoption_dual_hang', '0')`)
	if got := childrenOf(3); got[5] != "" || got[6] != "养父" {
		if _, ok := got[5]; ok {
			t.Fatalf("开关关嗣父页不应列继子: %v", got)
		}
		if got[6] != "养父" {
			t.Fatalf("开关关生父未记义子仍应挂养父: %v", got)
		}
	}
	if _, ok := childrenOf(4)[5]; ok {
		t.Fatalf("开关关嗣母页不应列继子")
	}
	if got := childrenOf(1); got[5] != "出继" {
		t.Fatalf("开关关生父页应显示继子: %v", got)
	}
	if got := childrenOf(2); got[5] != "出继" {
		t.Fatalf("开关关生母页应显示继子: %v", got)
	}
}
