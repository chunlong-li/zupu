package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"familytree/internal/gedcom"
)

// 从别的族谱软件导出的标准 GEDCOM（FAM 里 HUSB/WIFE 都是 @I..@ 引用）：
// 修复前：6 个成员都进来了（含 3 位女性），但 spouses 表一条都没有 → 只有男性、配偶不显示；
// 世代也没 +1（全部第一世）、卒年被写成了生日。修复后：配偶（含多配偶）都挂上、
// linked_member_id 指向成员、名分默认正配、女性不丢、世代按父母/配偶推算。
const otherSystemGedcom = `0 HEAD
1 SOUR 某家谱软件
1 GEDC
2 VERS 5.5.1
1 CHAR UTF-8
0 @I1@ INDI
1 NAME 大山 /李/
2 GIVN 大山
2 SURN 李
1 SEX M
1 BIRT
2 DATE 1900
1 DEAT
2 DATE 1970
1 OCCU 教师
1 EDUC 私塾
1 RESI
2 PLAC 山东
1 BURI
2 PLAC 村东祖茔
1 FAMS @F1@
1 FAMS @F2@
0 @I2@ INDI
1 NAME 秀英 /王/
2 GIVN 秀英
2 SURN 王
1 SEX F
1 FAMS @F1@
0 @I3@ INDI
1 NAME 二 /李/
1 SEX M
1 FAMC @F1@
1 FAMS @F3@
0 @I4@ INDI
1 NAME 氏 /陈/
1 SEX F
1 FAMS @F3@
0 @I5@ INDI
1 NAME 三 /李/
1 SEX M
1 FAMC @F3@
0 @I6@ INDI
1 NAME 兰 /赵/
1 SEX F
1 FAMS @F2@
0 @F1@ FAM
1 HUSB @I1@
1 WIFE @I2@
1 CHIL @I3@
0 @F2@ FAM
1 HUSB @I1@
1 WIFE @I6@
0 @F3@ FAM
1 HUSB @I3@
1 WIFE @I4@
1 CHIL @I5@
0 TRLR
`

type gedcomTestMember struct {
	id       int64
	name     string
	gender   int
	gen      int
	fatherID int64
	motherID int64
	birth    string
	death    string
	occup    string
	educ     string
	place    string
	burial   string
}

func importGedcomText(t *testing.T, h *GedcomHandler, text string) map[string]interface{} {
	t.Helper()
	w := callHandlerWithParams(h.Import,
		httptest.NewRequest(http.MethodPost, "/api/gedcom/import", strings.NewReader(text)),
		nil)
	if w.Code != http.StatusOK {
		t.Fatalf("GEDCOM 导入失败: %d %s", w.Code, w.Body.String())
	}
	var res map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil {
		t.Fatalf("解析导入响应失败: %v body=%s", err, w.Body.String())
	}
	return res
}

func TestGedcomImportOtherSystemSpouses(t *testing.T) {
	_, database := newIOTestEnv(t)
	h := &GedcomHandler{DB: database}
	res := importGedcomText(t, h, otherSystemGedcom)
	if got, _ := res["spouse_added"].(float64); int(got) != 3 {
		t.Fatalf("应新增 3 条配偶（李大山 2 位 + 李二 1 位），实际 %v", res["spouse_added"])
	}

	rows, err := database.Query(`SELECT id, name, gender, generation, father_id, mother_id,
		COALESCE(birth_gregorian,''), COALESCE(death_gregorian,''), COALESCE(occupation,''),
		COALESCE(education,''), COALESCE(native_place,''), COALESCE(burial_place,''),
		COALESCE(title,'')
		FROM members ORDER BY id`)
	if err != nil {
		t.Fatalf("查询成员失败: %v", err)
	}
	defer rows.Close()
	byName := map[string]gedcomTestMember{}
	for rows.Next() {
		var m gedcomTestMember
		var title string
		if err := rows.Scan(&m.id, &m.name, &m.gender, &m.gen, &m.fatherID, &m.motherID,
			&m.birth, &m.death, &m.occup, &m.educ, &m.place, &m.burial, &title); err != nil {
			t.Fatalf("扫描成员失败: %v", err)
		}
		byName[m.name] = m
	}
	wantNames := []string{"李大山", "王秀英", "李二", "陈氏", "李三", "赵兰"}
	if len(byName) != len(wantNames) {
		t.Fatalf("应导入 %d 个成员（含 3 位女性），实际 %d: %v", len(wantNames), len(byName), byName)
	}
	for _, n := range wantNames {
		if _, ok := byName[n]; !ok {
			t.Fatalf("缺少成员 %s", n)
		}
	}
	// 女性成员不丢（SEX F → gender=2）
	if byName["王秀英"].gender != 2 || byName["陈氏"].gender != 2 || byName["赵兰"].gender != 2 {
		t.Fatalf("女性成员性别不对: %+v", byName)
	}
	// 世代：子女 = 父母 + 1；没有父母的配偶与配偶同世（原来是 1/1/1/1/1/1）
	if byName["李大山"].gen != 1 || byName["王秀英"].gen != 1 || byName["李二"].gen != 2 ||
		byName["陈氏"].gen != 2 || byName["李三"].gen != 3 || byName["赵兰"].gen != 1 {
		t.Fatalf("世代推算不对: %+v", byName)
	}
	if byName["李二"].fatherID != byName["李大山"].id || byName["李二"].motherID != byName["王秀英"].id {
		t.Fatalf("李二的父母应为李大山/王秀英，实际 %d/%d", byName["李二"].fatherID, byName["李二"].motherID)
	}
	if byName["李三"].fatherID != byName["李二"].id || byName["李三"].motherID != byName["陈氏"].id {
		t.Fatalf("李三的父母应为李二/陈氏，实际 %d/%d", byName["李三"].fatherID, byName["李三"].motherID)
	}

	type spRow struct {
		owner    int64
		name     string
		typ      string
		linked   int64
		sortOrd  int
		ownerGen int
	}
	srows, err := database.Query(`SELECT member_id, name, COALESCE(type,''), COALESCE(linked_member_id,0), COALESCE(sort_order,0)
		FROM spouses ORDER BY member_id, sort_order, id`)
	if err != nil {
		t.Fatalf("查询配偶失败: %v", err)
	}
	defer srows.Close()
	var spouses []spRow
	for srows.Next() {
		var r spRow
		if err := srows.Scan(&r.owner, &r.name, &r.typ, &r.linked, &r.sortOrd); err != nil {
			t.Fatalf("扫描配偶失败: %v", err)
		}
		spouses = append(spouses, r)
	}
	if len(spouses) != 3 {
		t.Fatalf("应有 3 条配偶记录，实际 %d: %+v", len(spouses), spouses)
	}
	lookup := func(owner string, idx int) spRow {
		t.Helper()
		ownerID := byName[owner].id
		var list []spRow
		for _, sp := range spouses {
			if sp.owner == ownerID {
				list = append(list, sp)
			}
		}
		if idx >= len(list) {
			t.Fatalf("%s 的配偶不足（要第 %d 条，实际 %d 条）: %+v", owner, idx+1, len(list), spouses)
		}
		return list[idx]
	}
	sp1 := lookup("李大山", 0)
	if sp1.name != "王秀英" || sp1.typ != "正配" || sp1.linked != byName["王秀英"].id {
		t.Fatalf("李大山第 1 位配偶应为王秀英/正配/关联成员 %d，实际 %+v", byName["王秀英"].id, sp1)
	}
	sp2 := lookup("李大山", 1)
	if sp2.name != "赵兰" || sp2.typ != "正配" || sp2.linked != byName["赵兰"].id {
		t.Fatalf("李大山第 2 位配偶应为赵兰/正配/关联成员 %d，实际 %+v", byName["赵兰"].id, sp2)
	}
	sp3 := lookup("李二", 0)
	if sp3.name != "陈氏" || sp3.typ != "正配" || sp3.linked != byName["陈氏"].id {
		t.Fatalf("李二的配偶应为陈氏/正配/关联成员 %d，实际 %+v", byName["陈氏"].id, sp3)
	}
	// 婚次按显示顺序编号 1..N
	if sp1.sortOrd != 1 || sp2.sortOrd != 2 || sp3.sortOrd != 1 {
		t.Fatalf("婚次编号应为 1/2/1，实际 %d/%d/%d", sp1.sortOrd, sp2.sortOrd, sp3.sortOrd)
	}
	// 配偶名分不能为空：世系图/谱书按 正配/继配/侧室 过滤，空名分会让配偶整条不显示
	for _, sp := range spouses {
		if sp.typ == "" {
			t.Fatalf("配偶名分为空（会在世系图/谱书里被过滤掉）: %+v", sp)
		}
	}

	// BIRT/DEAT 的日期各归各的（原来 1 DEAT/2 DATE 会被写成生日、卒年丢失）
	sr := byName["李大山"]
	if sr.birth != "1900" || sr.death != "1970" {
		t.Fatalf("生卒日期应分别为 1900/1970，实际 %q/%q", sr.birth, sr.death)
	}
	if sr.occup != "教师" || sr.educ != "私塾" {
		t.Fatalf("职业/学历应为 教师/私塾，实际 %q/%q", sr.occup, sr.educ)
	}
	if sr.place != "山东" || sr.burial != "村东祖茔" {
		t.Fatalf("籍贯/葬地应为 山东/村东祖茔，实际 %q/%q", sr.place, sr.burial)
	}
}

// 本系统自己的 GEDCOM 导出 → 导入（1 WIFE <姓名> + 2 NOTE 名分 + 子女母亲 WIFE @I..@）：
// 修复前配偶名分写成了空串（世系图/谱书按 正配/继配/侧室 过滤 → 配偶不显示）、婚次全 0、
// 入赘/族内女儿（linked_member_id）的关联也丢了。修复后完整还原。
func TestGedcomImportOwnFormatRoundTrip(t *testing.T) {
	_, src := newIOTestEnv(t)
	mustExec(t, src, `INSERT INTO members (id, generation, surname, given_name, name, gender, father_id, mother_id, clan_type) VALUES
		(1, 1, '李', '大山', '李大山', 1, 0, 0, '本生'),
		(2, 2, '李', '长女', '李长女', 2, 1, 0, '本生'),
		(3, 2, '张', '赘', '张赘', 1, 0, 0, '入赘'),
		(4, 3, '李', '二', '李二', 1, 3, 2, '本生')`)
	mustExec(t, src, `INSERT INTO spouses (member_id, surname, given_name, name, type, sort_order, son_in_law_type, linked_member_id) VALUES
		(1, '王', '秀英', '王秀英', '正配', 1, '', 0),
		(1, '赵', '兰', '赵兰', '继配', 2, '', 0),
		(2, '张', '赘', '张赘', '正配', 1, '入赘', 3)`)
	text, err := gedcom.Generate(src)
	if err != nil {
		t.Fatalf("生成 GEDCOM 失败: %v", err)
	}

	_, dst := newIOTestEnv(t)
	h := &GedcomHandler{DB: dst}
	res := importGedcomText(t, h, text)
	if got, _ := res["spouse_added"].(float64); int(got) != 3 {
		t.Fatalf("应还原 3 条配偶，实际 %v", res["spouse_added"])
	}

	rows, err := dst.Query(`SELECT id, name FROM members`)
	if err != nil {
		t.Fatalf("查询成员失败: %v", err)
	}
	defer rows.Close()
	byName := map[string]int64{}
	for rows.Next() {
		var id int64
		var name string
		if err := rows.Scan(&id, &name); err != nil {
			t.Fatalf("扫描成员失败: %v", err)
		}
		byName[name] = id
	}
	if len(byName) != 4 {
		t.Fatalf("应导入 4 个成员，实际 %v", byName)
	}

	srows, err := dst.Query(`SELECT member_id, name, COALESCE(type,''), COALESCE(linked_member_id,0), COALESCE(sort_order,0), COALESCE(son_in_law_type,'')
		FROM spouses ORDER BY member_id, sort_order, id`)
	if err != nil {
		t.Fatalf("查询配偶失败: %v", err)
	}
	defer srows.Close()
	type sp struct {
		owner, linked, sortOrd int64
		name, typ, sil         string
	}
	byOwner := map[int64][]sp{}
	for srows.Next() {
		var r sp
		if err := srows.Scan(&r.owner, &r.name, &r.typ, &r.linked, &r.sortOrd, &r.sil); err != nil {
			t.Fatalf("扫描配偶失败: %v", err)
		}
		byOwner[r.owner] = append(byOwner[r.owner], r)
	}
	// 李大山：王秀英（正配）+ 赵兰（继配），名分/婚次都保留
	list := byOwner[byName["李大山"]]
	if len(list) != 2 || list[0].name != "王秀英" || list[0].typ != "正配" || list[0].sortOrd != 1 ||
		list[1].name != "赵兰" || list[1].typ != "继配" || list[1].sortOrd != 2 {
		t.Fatalf("李大山配偶应还原为王秀英(正配1)/赵兰(继配2)，实际 %+v", list)
	}
	// 李长女（女性成员）：丈夫张赘（入赘），且张赘是族内成员 → linked_member_id 要还原
	dl := byOwner[byName["李长女"]]
	if len(dl) != 1 || dl[0].name != "张赘" || dl[0].linked != byName["张赘"] {
		t.Fatalf("李长女的配偶应为张赘并关联成员 %d，实际 %+v", byName["张赘"], dl)
	}
	if dl[0].typ != "正配" {
		t.Fatalf("女儿配偶名分应为正配，实际 %q", dl[0].typ)
	}
	if dl[0].sil != "入赘" {
		t.Fatalf("女儿配偶婚配类型应在导出/导入后保留 入赘，实际 %q（若导出未写、则为已知限制）", dl[0].sil)
	}
}

// 导入后再导入同一份文件：配偶不重复建（幂等）
func TestGedcomImportSpousesIdempotent(t *testing.T) {
	_, database := newIOTestEnv(t)
	h := &GedcomHandler{DB: database}
	importGedcomText(t, h, otherSystemGedcom)
	res2 := importGedcomText(t, h, otherSystemGedcom)
	if got, _ := res2["spouse_added"].(float64); got != 0 {
		t.Fatalf("重复导入不应再新增配偶，实际 %v", res2["spouse_added"])
	}
	var n int
	_ = database.QueryRow(`SELECT COUNT(*) FROM spouses`).Scan(&n)
	if n != 3 {
		t.Fatalf("重复导入后配偶仍应为 3 条，实际 %d", n)
	}
}

// Excel/CSV 导入：女性成员不丢、配偶（含多配偶/女儿配偶入赘）照样建——
// 「别的族谱备份」如果导出的是表格（性别列叫「性別」等别名、配偶列叫「妻子/丈夫」），
// 也能按女性/多配偶正确导入。
func TestImportCsvFemaleAndSpouses(t *testing.T) {
	h, database := newIOTestEnv(t)
	mustExec(t, database, `INSERT OR REPLACE INTO settings(key, value) VALUES('family_surname', '李')`)
	csvText := encodeCSV([][]string{
		{"姓名", "性別", "世代", "妻子"},
		{"李测男", "男", "1", "王测妻、陈测氏"},
		{"李测女", "女", "2", "张测婿"},
	})
	pv := previewCSV(t, h, csvText)
	if len(pv.Rows) != 2 || pv.Rows[0].Action != "create" || pv.Rows[1].Action != "create" {
		t.Fatalf("预览应两行都能新建，实际 %+v", pv.Rows)
	}
	w := importCSV(t, h, csvText, map[string]string{"mode": "abort"})
	if w.Code != http.StatusOK {
		t.Fatalf("导入失败: %d %s", w.Code, w.Body.String())
	}
	var femaleGender int
	if err := database.QueryRow(`SELECT gender FROM members WHERE name='李测女'`).Scan(&femaleGender); err != nil {
		t.Fatalf("读李测女失败: %v", err)
	}
	if femaleGender != 2 {
		t.Fatalf("「性別=女」应导入为女性（gender=2），实际 %d", femaleGender)
	}
	rows, err := database.Query(`SELECT m.name, s.name, COALESCE(s.type,''), COALESCE(s.son_in_law_type,'')
		FROM spouses s JOIN members m ON m.id=s.member_id ORDER BY m.name, s.sort_order, s.id`)
	if err != nil {
		t.Fatalf("查询配偶失败: %v", err)
	}
	defer rows.Close()
	got := map[string][]string{}
	for rows.Next() {
		var owner, name, typ, sil string
		if err := rows.Scan(&owner, &name, &typ, &sil); err != nil {
			t.Fatalf("扫描失败: %v", err)
		}
		got[owner] = append(got[owner], name+":"+typ+":"+sil)
	}
	if len(got["李测男"]) != 2 || got["李测男"][0] != "王测妻:正配:" || got["李测男"][1] != "陈测氏:正配:" {
		t.Fatalf("李测男应有两位正配配偶，实际 %v", got["李测男"])
	}
	if len(got["李测女"]) != 1 || got["李测女"][0] != "张测婿:正配:" {
		t.Fatalf("李测女（女儿）的配偶应导入为正配，实际 %v", got["李测女"])
	}
}
