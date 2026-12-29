package handler

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

// 谱外配偶页关联关系：只有姓名的王氏（单配偶）应看到丈夫、公婆、子女；
// 双配偶家庭未记生母子女不硬分、单列生母未记；回填后子女归位。
func TestSpouseDetailRelations(t *testing.T) {
	_, database := newGenerationTestEnv(t)
	// 10 张祖（父）/ 11 祖母成员；100 张甲（单配偶王氏 1001，子女未记生母）
	// 200 张乙（双配偶李氏 2001 正配/赵氏 2002 继配，一子归赵氏、一子未记）
	mustExec(t, database, `INSERT INTO members
		(id, generation, surname, given_name, name, gender, father_id, mother_id, mother_spouse_id, record_type, clan_type) VALUES
		(10, 19, '张', '祖', '张祖', 1, 0, 0, 0, '内纪', '本生'),
		(11, 19, '刘', '祖母', '刘祖母', 2, 0, 0, 0, '内纪', '本生'),
		(100, 20, '张', '甲', '张甲', 1, 10, 11, 0, '内纪', '本生'),
		(101, 21, '张', '子一', '张子一', 1, 100, 0, 0, '内纪', '本生'),
		(102, 21, '张', '子二', '张子二', 2, 100, 0, 0, '内纪', '本生'),
		(200, 20, '张', '乙', '张乙', 1, 10, 0, 0, '内纪', '本生'),
		(201, 21, '张', '子五', '张子五', 1, 200, 0, 0, '内纪', '本生'),
		(202, 21, '张', '子六', '张子六', 1, 200, 0, 2002, '内纪', '本生'),
		(500, 20, '张', '女甲', '张女甲', 2, 10, 11, 0, '内纪', '本生'),
		(501, 21, '张', '外孙', '张外孙', 1, 0, 500, 0, '内纪', '本生')`)
	mustExec(t, database, `INSERT INTO spouses (id, member_id, surname, given_name, name, type, sort_order) VALUES
		(1001, 100, '王', '氏', '王氏', '正配', 1),
		(2001, 200, '李', '氏', '李氏', '正配', 1),
		(2002, 200, '赵', '氏', '赵氏', '继配', 2),
		(5001, 500, '陈', '婿', '陈婿', '正配', 1),
		(1011, 101, '孙', '媳', '孙媳', '正配', 1),
		(1021, 102, '周', '婿', '周婿', '正配', 1)`)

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
	childMap := func(list []spouseChild) map[int64]string {
		out := map[int64]string{}
		for _, ch := range list {
			out[ch.ID] = ch.Attribution
		}
		return out
	}

	// 回填前：王氏页靠唯一配偶推定看到两子女（标注 inferred），丈夫/公婆齐全
	r := get(1001)
	if r.OwnerMember == nil || r.OwnerMember.ID != 100 || r.OwnerMember.Label != "丈夫" || r.OwnerMember.Name != "张甲" {
		t.Fatalf("王氏页丈夫关系不对: %+v", r.OwnerMember)
	}
	if len(r.OwnerParents) != 2 || r.OwnerParents[0].Label != "公公" || r.OwnerParents[0].Name != "张祖" ||
		r.OwnerParents[1].Label != "婆婆" || r.OwnerParents[1].Name != "刘祖母" ||
		r.OwnerParents[0].Kind != "member" || r.OwnerParents[1].Kind != "member" {
		t.Fatalf("王氏页公婆关系不对: %+v", r.OwnerParents)
	}
	if got := childMap(r.Children); got[101] != "inferred" || got[102] != "inferred" || len(got) != 2 {
		t.Fatalf("王氏页子女应为两子女推定归属: %+v", r.Children)
	}
	if len(r.ChildrenMotherUnrecorded) != 0 {
		t.Fatalf("单配偶不应有生母未记单列: %+v", r.ChildrenMotherUnrecorded)
	}

	// 双配偶：李氏页无明确子女，未记生母的 201 单列、不硬分；赵氏页有 202
	rLi := get(2001)
	if len(rLi.Children) != 0 {
		t.Fatalf("李氏页不应硬分子女: %+v", rLi.Children)
	}
	if got := childMap(rLi.ChildrenMotherUnrecorded); got[201] != "unrecorded" || len(got) != 1 {
		t.Fatalf("李氏页生母未记应单列 201: %+v", rLi.ChildrenMotherUnrecorded)
	}
	rZhao := get(2002)
	if got := childMap(rZhao.Children); got[202] != "explicit" || len(got) != 1 {
		t.Fatalf("赵氏页子女应为 202 明确归属: %+v", rZhao.Children)
	}
	if got := childMap(rZhao.ChildrenMotherUnrecorded); got[201] != "unrecorded" || len(got) != 1 {
		t.Fatalf("赵氏页生母未记应单列 201: %+v", rZhao.ChildrenMotherUnrecorded)
	}

	// 查询时推导不写库：多次拉取后子女 mother_spouse_id 仍为 0，
	// 王氏页子女仍以 inferred 标注展示，存量数据零修改即生效
	r = get(1001)
	if got := childMap(r.Children); got[101] != "inferred" || got[102] != "inferred" || len(got) != 2 {
		t.Fatalf("王氏页子女应为推定归属: %+v", r.Children)
	}
	for _, cid := range []int64{101, 102} {
		var ms int64
		if err := database.QueryRow(`SELECT COALESCE(mother_spouse_id,0) FROM members WHERE id=?`, cid).Scan(&ms); err != nil {
			t.Fatal(err)
		}
		if ms != 0 {
			t.Fatalf("推导不应写库: member %d mother_spouse_id=%d", cid, ms)
		}
	}
	// 儿媳/女婿互链：儿子101之妻孙媳称儿媳，女儿102之夫周婿称女婿
	inlaw := map[int64]spouseRelationPerson{}
	for _, ch := range r.Children {
		if len(ch.Spouses) == 1 {
			inlaw[ch.ID] = ch.Spouses[0]
		}
	}
	if inlaw[101].Label != "儿媳" || inlaw[101].ID != 1011 || inlaw[101].Name != "孙媳" ||
		inlaw[102].Label != "女婿" || inlaw[102].ID != 1021 || inlaw[102].Name != "周婿" {
		t.Fatalf("儿媳/女婿关系不对: %+v", inlaw)
	}
	// 入赘口径随妻：陈婿页所属成员称妻子、其父母称岳父/岳母，
	// 子501生母为妻子成员、生父未记，按唯一配偶推定归陈婿名下
	rChen := get(5001)
	if rChen.OwnerMember == nil || rChen.OwnerMember.Label != "妻子" || rChen.OwnerMember.Name != "张女甲" {
		t.Fatalf("陈婿页妻子关系不对: %+v", rChen.OwnerMember)
	}
	if len(rChen.OwnerParents) != 2 || rChen.OwnerParents[0].Label != "岳父" ||
		rChen.OwnerParents[1].Label != "岳母" {
		t.Fatalf("陈婿页岳父母关系不对: %+v", rChen.OwnerParents)
	}
	if got := childMap(rChen.Children); got[501] != "inferred" || len(got) != 1 {
		t.Fatalf("陈婿页子女应为外孙推定归属: %+v", rChen.Children)
	}
	var ms201 int64
	if err := database.QueryRow(`SELECT COALESCE(mother_spouse_id,0) FROM members WHERE id=201`).Scan(&ms201); err != nil {
		t.Fatal(err)
	}
	if ms201 != 0 {
		t.Fatalf("双配偶未记生母子女不应被硬分: mother_spouse_id=%d", ms201)
	}

	// 配偶列表子女数：王氏 2、李氏 0、赵氏 1
	w := callHandlerWithParams(sh.GetAll,
		httptest.NewRequest(http.MethodGet, "/api/spouses", nil), gin.Params{})
	if w.Code != http.StatusOK {
		t.Fatalf("GET /spouses = %d %s", w.Code, w.Body.String())
	}
	var list []Spouse
	if err := json.Unmarshal(w.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	counts := map[int64]int{}
	for _, sp := range list {
		counts[sp.ID] = sp.ChildrenCount
	}
	if counts[1001] != 2 || counts[2001] != 0 || counts[2002] != 1 || counts[5001] != 1 {
		t.Fatalf("配偶列表子女数不对: %v", counts)
	}
}
