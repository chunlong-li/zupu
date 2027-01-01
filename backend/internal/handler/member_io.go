package handler

// 成员档案 Excel / CSV 导入导出
//
// 路由（见 internal/router/router.go）：
//   GET  /api/members/export                 导出（xlsx / csv，支持当前房支/筛选范围）
//   GET  /api/members/import/template        下载导入模板（xlsx / csv）
//   POST /api/members/import/preview         上传后预览校验（不写库）
//   POST /api/members/import                 只导入校验通过的行（事务）
//   POST /api/members/import/failures        下载失败清单 CSV
//
// 设计要点：
//  1. 列名全部中文，导出/模板/导入共用同一套列定义（ioCols），可「导出 → 改 → 导入」往返。
//  2. 日期统一写成 YYYY-MM-DD（只知年份时写 YYYY），农历列名带「农历」标记且原样保留。
//  3. 更新语义：**导入单元格为空 = 保持库中原值**（不提供清空），只有填了值才覆盖；
//     预览会列出「将更新」的具体字段。
//  4. 匹配顺序：ID 精确 → 姓名+生父姓名（无生父列时要求姓名唯一）；同文件内可引用
//     尚未入库的父母（按姓名+父名解析），按世代从高到低插入后再回填父子关系。
//  5. 事务策略：默认 mode=abort —— 全部通过校验的行在一个事务里写入，任何数据库错误整体
//     回滚；mode=skip —— 同事务内逐行跳过出错行，最后提交成功行（若一行都没成功则回滚）。
//     校验不通过的行永远不参与写入，逐行给出原因，可下载失败清单 CSV。

import (
	"bytes"
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/transform"
)

const (
	importMaxBytes = 32 << 20 // 单个导入文件上限 32MB
	importMaxRows  = 20000    // 单次导入行数上限（防误传超大文件）
)

// MemberIOHandler 成员档案导入导出处理器
type MemberIOHandler struct {
	DB      *sql.DB
	EncKey  string
	DataDir string
}

// ioColumn 导入/导出一列
type ioColumn struct {
	Key      string   // 导入字段键；空 = 只读列（导入时忽略）
	Label    string   // 中文列名（导出/模板表头）
	Aliases  []string // 导入时可识别的别名
	Priv     string   // 需要的隐私权限项（空 = 不限）
	ReadOnly bool
}

// ioCols 全部列（导出顺序 / 模板顺序 / 导入识别）
var ioCols = []ioColumn{
	{Key: "id", Label: "ID", Aliases: []string{"成员ID", "编号", "id", "ID号"}},
	{Key: "name", Label: "姓名", Aliases: []string{"全名", "成员姓名"}},
	{Key: "surname", Label: "姓", Aliases: []string{"姓氏"}},
	{Key: "given_name", Label: "名", Aliases: []string{"名讳"}},
	{Key: "generation", Label: "世代", Aliases: []string{"第几世", "世次"}},
	{Key: "gender", Label: "性别", Aliases: []string{"性別", "男女", "性别(男/女)", "性别（男/女）", "性別(男/女)", "性別（男/女）"}},
	{Key: "branch", Label: "房支", Aliases: []string{"房份", "支系", "房支名称"}},
	{Key: "zi", Label: "字"},
	{Key: "hao", Label: "号"},
	{Key: "generation_word", Label: "字辈", Aliases: []string{"辈分"}},
	{Key: "rank", Label: "排行", Aliases: []string{"行第"}},
	{Key: "clan_type", Label: "宗法", Aliases: []string{"入嗣方式"}},
	{Key: "record_type", Label: "类型", Aliases: []string{"纪别"}},
	{Key: "father_id", Label: "生父ID", Aliases: []string{"父ID", "父亲ID"}},
	{Key: "birth_father_text", Label: "生父(谱外)", Aliases: []string{"谱外生父", "入继生父"}},
	{Key: "foster_names", Label: "嗣父", Aliases: []string{"嗣父姓名"}},
	{Key: "raise_names", Label: "养父", Aliases: []string{"养父姓名"}},
	{Key: "father_name", Label: "生父姓名", Aliases: []string{"父姓名", "父亲姓名", "父名"}},
	{Key: "father_father_name", Label: "生父之父姓名", Aliases: []string{"祖父姓名", "父之父", "祖父"}},
	{Key: "mother_id", Label: "生母ID", Aliases: []string{"母ID", "母亲ID"}},
	{Key: "mother_name", Label: "生母姓名", Aliases: []string{"母姓名", "母亲姓名", "母名"}},
	{Key: "mother_father_name", Label: "生母之父姓名", Aliases: []string{"外祖父姓名", "母之父"}},
	{Key: "birth_calendar", Label: "出生历法", Aliases: []string{"历法"}},
	{Key: "birth_gregorian", Label: "出生日期(公历)", Aliases: []string{"出生日期", "出生公历", "生年"}},
	{Key: "birth_lunar", Label: "出生日期(农历)", Aliases: []string{"出生农历", "农历生日"}},
	{Key: "birth_ganzhi", Label: "出生干支", Aliases: []string{"生干支"}, ReadOnly: true},
	{Key: "birth_era", Label: "出生年号", Aliases: []string{"生年号"}},
	{Key: "death_gregorian", Label: "去世日期(公历)", Aliases: []string{"去世日期", "死亡日期", "卒年", "逝世日期"}},
	{Key: "death_lunar", Label: "去世日期(农历)", Aliases: []string{"去世农历", "卒农历"}},
	{Key: "death_ganzhi", Label: "去世干支", Aliases: []string{"卒干支"}, ReadOnly: true},
	{Key: "death_era", Label: "去世年号", Aliases: []string{"卒年号"}},
	{Key: "lifespan", Label: "享年", Aliases: []string{"年龄"}, ReadOnly: true},
	{Key: "native_place", Label: "籍贯", Aliases: []string{}},
	{Key: "current_place", Label: "现居地", Aliases: []string{"居住地", "现住址"}},
	{Key: "title", Label: "头衔", Aliases: []string{"称号"}},
	{Key: "occupation", Label: "职业", Aliases: []string{}},
	{Key: "education", Label: "学历", Aliases: []string{}},
	{Key: "biography", Label: "生平", Aliases: []string{"传记", "简历"}},
	{Key: "burial_place", Label: "葬地", Aliases: []string{"墓地", "墓葬"}},
	{Key: "former_name", Label: "曾用名", Aliases: []string{"原名"}},
	{Key: "married_out", Label: "出嫁", Aliases: []string{"适"}},
	{Key: "phone", Label: "电话", Aliases: []string{"手机号", "联系电话"}, Priv: "phone"},
	{Key: "no_heir", Label: "无嗣", Aliases: []string{}},
	{Key: "lost_contact", Label: "失联", Aliases: []string{"存殁未详"}},
	{Key: "spouse_name", Label: "配偶", Aliases: []string{"配偶姓名", "配偶名", "配偶(姓名)", "配偶（姓名）", "妻子", "丈夫", "配氏"}},
	{Key: "spouse_type", Label: "配偶类型", Aliases: []string{"配偶关系", "配偶名分", "名分"}},
	// 女儿配偶的婚配类型（入赘/招赘/嫖赘/由聘子/女婿=普通出嫁），落 spouses.son_in_law_type；
	// 留空=沿用老口径（未标按普通出嫁显示），不强制写库。
	{Key: "spouse_son_in_law_type", Label: "配偶婚配", Aliases: []string{"婚配类型", "入赘类型", "赘婿类型", "spouse_son_in_law_type"}},
	{Key: "children_count", Label: "子女数", ReadOnly: true},
	{Key: "portrait", Label: "头像", ReadOnly: true},
	{Key: "dna_haploid", Label: "DNA单倍体", Aliases: []string{"单倍体", "Y-DNA"}, Priv: "dna", ReadOnly: true},
	{Key: "dna_diploid", Label: "DNA二倍体", Aliases: []string{"二倍体", "STR"}, Priv: "dna", ReadOnly: true},
	{Key: "dna_mito", Label: "DNA线粒体", Aliases: []string{"线粒体", "mtDNA"}, Priv: "dna", ReadOnly: true},
	{Key: "created_at", Label: "创建时间", ReadOnly: true},
	{Key: "updated_at", Label: "更新时间", ReadOnly: true},
	// 嗣祖（孙辈过继给祖辈承嗣）：放在「归属」之前（测试/约定要求「归属」保持最后一列）
	{Key: "zu_names", Label: "嗣祖", Aliases: []string{"嗣祖姓名"}},
	// 归属房（兼祧子女归哪一房：按名字填该子女生父那条过继关系的嗣父/养父/嗣祖姓名，或「本房」；
	// 也兼容旧版的数字 member_adoptions.id）——沿用原「归属房ID」的列位，保持「归属」仍是最后一列
	{Key: "lineage_adoption_id", Label: "归属房", Aliases: []string{"归属房ID", "lineage_adoption_id", "归属房", "归房", "归属房id"}},
	// 字辈派语（表级信息，可选列）：同文件带上派语，导入时写 generation_words；放在「归属」之前
	{Key: "generation_poem", Label: "字辈派语", Aliases: []string{"派语", "字辈派语表", "generation_poem", "字辈诗"}},
	// 葬地坐标（与葬地同一实体的 burial_lng/burial_lat；0=未打点）。放在「归属」之前，保持「归属」仍是最后一列
	{Key: "burial_lng", Label: "葬地经度", Aliases: []string{"burial_lng", "经度", "lng"}},
	{Key: "burial_lat", Label: "葬地纬度", Aliases: []string{"burial_lat", "纬度", "lat"}},
	// 归属（兼祧子女归哪一房）：放末尾，兼容旧模板/旧 CSV 的列顺序
	{Key: "lineage_side", Label: "归属", Aliases: []string{"lineage_side", "生父线", "嗣父线"}},
}

func ioColumnByLabel(label string) (ioColumn, bool) {
	for _, c := range ioCols {
		if c.Label == label {
			return c, true
		}
	}
	return ioColumn{}, false
}

// ioColumnAllowed 该列在当前角色下是否可见
func ioColumnAllowed(c ioColumn, role string) bool {
	if c.Priv == "" {
		return true
	}
	return PrivAllowed(c.Priv, role)
}

// ---------------------------------------------------------------------------
// 字辈派语（表级信息，随成员 CSV 一起导入）
// ---------------------------------------------------------------------------

// generationPoemSpec 「字辈派语」列解析结果。
// 一列值写法：`派语`（默认总谱、起始第 1 世），或 `支系|起始世代|派语`（前后两段可省）。
type generationPoemSpec struct {
	Branch          string   `json:"branch"`
	StartGeneration int      `json:"start_generation"`
	Poem            string   `json:"poem"`
	Chars           []string `json:"chars"`
	Action          string   `json:"action,omitempty"` // add / update / same（预览用）
}

// splitPoemChars 把派语拆成单字（忽略标点与空白，与前端口径一致）
func splitPoemChars(poem string) []string {
	out := []string{}
	for _, r := range poem {
		if unicode.IsSpace(r) {
			continue
		}
		switch r {
		case '，', '。', '、', '；', ';', ',', '.', '·', '！', '!', '？', '?', '：', ':', '|', '｜':
			continue
		}
		out = append(out, string(r))
	}
	return out
}

// parseGenerationPoemValue 解析「字辈派语」单元格
func parseGenerationPoemValue(raw string) (generationPoemSpec, bool) {
	spec := generationPoemSpec{StartGeneration: 1}
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return spec, false
	}
	poemText := raw
	if strings.ContainsAny(raw, "|｜") {
		parts := strings.FieldsFunc(raw, func(r rune) bool { return r == '|' || r == '｜' })
		if len(parts) > 0 {
			poemText = parts[len(parts)-1]
			for _, p := range parts[:len(parts)-1] {
				p = strings.TrimSpace(p)
				if p == "" {
					continue
				}
				// 起始世代：1 / 第1世 / 第1代
				num := strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(p, "第"), "起始"), "世")
				num = strings.TrimSuffix(num, "代")
				if n, err := strconv.Atoi(strings.TrimSpace(num)); err == nil && n >= 1 {
					spec.StartGeneration = n
					continue
				}
				if spec.Branch == "" {
					spec.Branch = p
				}
			}
		}
	}
	poemText = strings.TrimSpace(poemText)
	spec.Chars = splitPoemChars(poemText)
	if len(spec.Chars) == 0 {
		return spec, false
	}
	spec.Poem = poemText
	return spec, true
}

// formatGenerationPoemValue 导出「字辈派语」列：总谱且起始第 1 世时只写诗文
func formatGenerationPoemValue(branch string, start int, poem string) string {
	poem = strings.TrimSpace(poem)
	if poem == "" {
		return ""
	}
	branch = strings.TrimSpace(branch)
	if branch == "" && start == 1 {
		return poem
	}
	parts := []string{}
	if branch != "" {
		parts = append(parts, branch)
	}
	if start != 1 {
		parts = append(parts, strconv.Itoa(start))
	}
	parts = append(parts, poem)
	return strings.Join(parts, "|")
}

// collectGenerationPoems 从整表收集「字辈派语」列（表级列，去重；同一支系+起始世代以最后一次出现为准）
func collectGenerationPoems(rows []*importRow, db *sql.DB) []generationPoemSpec {
	out := []generationPoemSpec{}
	for _, r := range rows {
		v := strings.TrimSpace(r.Raw["generation_poem"])
		if v == "" {
			continue
		}
		spec, ok := parseGenerationPoemValue(v)
		if !ok {
			continue
		}
		replaced := false
		for i := range out {
			if out[i].Branch == spec.Branch && out[i].StartGeneration == spec.StartGeneration {
				out[i] = spec
				replaced = true
				break
			}
		}
		if !replaced {
			out = append(out, spec)
		}
	}
	for i := range out {
		out[i].Action = generationPoemAction(db, out[i])
	}
	return out
}

// generationPoemAction 预览用：这条派语将新增 / 更新 / 已一致
func generationPoemAction(db *sql.DB, spec generationPoemSpec) string {
	var poem, words string
	err := db.QueryRow(`SELECT COALESCE(poem,''), COALESCE(words_array,'') FROM generation_words
		WHERE COALESCE(branch,'')=? AND COALESCE(start_generation,1)=? ORDER BY id LIMIT 1`,
		spec.Branch, spec.StartGeneration).Scan(&poem, &words)
	if err != nil {
		return "add"
	}
	existing := parseWordsArray(words)
	if len(existing) == 0 {
		existing = splitPoemChars(poem)
	}
	if strings.Join(existing, "") == strings.Join(spec.Chars, "") {
		return "same"
	}
	return "update"
}

// applyGenerationPoemsTx 把派语写进 generation_words（幂等：同支系+起始世代已有则更新，没有则新增）
func applyGenerationPoemsTx(tx *sql.Tx, specs []generationPoemSpec, res *importApplyResult) error {
	for _, spec := range specs {
		wordsJSON, _ := json.Marshal(spec.Chars)
		var id int64
		var poem, words string
		err := tx.QueryRow(`SELECT id, COALESCE(poem,''), COALESCE(words_array,'') FROM generation_words
			WHERE COALESCE(branch,'')=? AND COALESCE(start_generation,1)=? ORDER BY id LIMIT 1`,
			spec.Branch, spec.StartGeneration).Scan(&id, &poem, &words)
		if err == sql.ErrNoRows {
			if _, err := tx.Exec(`INSERT INTO generation_words (branch, poem, words_array, start_generation) VALUES (?,?,?,?)`,
				spec.Branch, spec.Poem, string(wordsJSON), spec.StartGeneration); err != nil {
				return err
			}
			res.GenerationPoemAdded++
			continue
		}
		if err != nil {
			return err
		}
		existing := parseWordsArray(words)
		if len(existing) == 0 {
			existing = splitPoemChars(poem)
		}
		if strings.Join(existing, "") == strings.Join(spec.Chars, "") && strings.TrimSpace(poem) == strings.TrimSpace(spec.Poem) {
			continue
		}
		if _, err := tx.Exec(`UPDATE generation_words SET poem=?, words_array=? WHERE id=?`,
			spec.Poem, string(wordsJSON), id); err != nil {
			return err
		}
		res.GenerationPoemUpdated++
	}
	return nil
}

// generationPoemSummary 预览/结果摘要文案
func (a *importAnalysis) generationPoemSummary() string {
	if len(a.GenerationPoems) == 0 {
		return ""
	}
	parts := []string{}
	for _, p := range a.GenerationPoems {
		branch := strings.TrimSpace(p.Branch)
		if branch == "" {
			branch = "总谱"
		}
		action := "将新增"
		switch p.Action {
		case "update":
			action = "将更新"
		case "same":
			action = "已一致"
		}
		parts = append(parts, fmt.Sprintf("%s 起始第 %d 世 %d 字「%s」→ %s", branch, p.StartGeneration, len(p.Chars), p.Poem, action))
	}
	return "字辈派语：" + strings.Join(parts, "；")
}

// associationSummary 同批解析摘要（生母→父亲配偶 / 归属房按名字）
func (a *importAnalysis) associationSummary() string {
	parts := []string{}
	if a.MotherSpouseRows > 0 {
		parts = append(parts, fmt.Sprintf("生母指向生父配偶 %d 行", a.MotherSpouseRows))
	}
	if a.LineageRoomRows > 0 {
		parts = append(parts, fmt.Sprintf("归属房按名字/按房 %d 行", a.LineageRoomRows))
	}
	if len(parts) == 0 {
		return ""
	}
	return "同批解析：" + strings.Join(parts, "；") + "。"
}

// generationPoemLabelFor 选成员适用的派语：支系精确匹配优先，其次总谱；都无则空
func generationPoemLabelFor(rows []genWordRow, branchNames ...string) string {
	try := func(branch string) (string, bool) {
		for _, g := range rows {
			gb := strings.TrimSpace(g.Branch)
			if branch == "" {
				if gb != "" {
					continue
				}
			} else if gb != branch {
				continue
			}
			if strings.TrimSpace(g.Poem) == "" && len(parseWordsArray(g.WordsArray)) == 0 {
				continue
			}
			poem := g.Poem
			if strings.TrimSpace(poem) == "" {
				poem = strings.Join(parseWordsArray(g.WordsArray), "")
			}
			return formatGenerationPoemValue(gb, g.StartGeneration, poem), true
		}
		return "", false
	}
	for _, b := range branchNames {
		if b = strings.TrimSpace(b); b == "" {
			continue
		}
		if v, ok := try(b); ok {
			return v
		}
	}
	if v, ok := try(""); ok {
		return v
	}
	return ""
}

// ---------------------------------------------------------------------------
// 兼祧「归属房」按名字导出/解析
// ---------------------------------------------------------------------------

// adoptionRoomBaseName 一条过继关系里「那一房」的名字：本谱父姓名，否则谱外文本
func adoptionRoomBaseName(fatherName, fatherText string) string {
	if strings.TrimSpace(fatherName) != "" {
		return strings.TrimSpace(fatherName)
	}
	return strings.TrimSpace(fatherText)
}

// loadAdoptionRoomLabels member_adoptions.id → 「归属房」名字
// （该成员父亲的过继关系：被嗣/养/嗣祖者姓名；同父下重名时按顺序加 #2/#3 区分）
func loadAdoptionRoomLabels(db *sql.DB) map[int64]string {
	out := map[int64]string{}
	rows, err := db.Query(`SELECT a.id, a.member_id, COALESCE(f.name,''), COALESCE(a.father_text,''), COALESCE(a.kind,'嗣父')
		FROM member_adoptions a LEFT JOIN members f ON f.id = a.father_id
		ORDER BY a.member_id, a.sort_order, a.id`)
	if err != nil {
		return out
	}
	defer rows.Close()
	type roomRow struct {
		id, mid int64
		base    string
	}
	type memberGroup struct {
		mid  int64
		rows []roomRow
	}
	groups := []memberGroup{}
	for rows.Next() {
		var id, mid int64
		var fatherName, fatherText, kind string
		if err := rows.Scan(&id, &mid, &fatherName, &fatherText, &kind); err != nil {
			continue
		}
		base := adoptionRoomBaseName(fatherName, fatherText)
		if base == "" {
			base = strings.TrimSpace(kind)
		}
		if len(groups) == 0 || groups[len(groups)-1].mid != mid {
			groups = append(groups, memberGroup{mid: mid})
		}
		groups[len(groups)-1].rows = append(groups[len(groups)-1].rows, roomRow{id: id, mid: mid, base: base})
	}
	for _, g := range groups {
		total := map[string]int{}
		for _, r := range g.rows {
			total[r.base]++
		}
		seen := map[string]int{}
		for _, r := range g.rows {
			if total[r.base] > 1 {
				seen[r.base]++
				out[r.id] = fmt.Sprintf("%s#%d", r.base, seen[r.base])
			} else {
				out[r.id] = r.base
			}
		}
	}
	return out
}

// lineageRoomTarget 一条候选「归属房」：名字 + （可能已知的）member_adoptions.id
type lineageRoomTarget struct {
	Label      string
	AdoptionID int64 // 0 = 同批尚未插入，落库后再按名字解析
	Kind       string
}

// lineageRoomOrdinals 给同一批目标里的重名加 #N 序号（与导出同口径）
func lineageRoomOrdinals(targets []lineageRoomTarget) []lineageRoomTarget {
	total := map[string]int{}
	for _, t := range targets {
		total[t.Label]++
	}
	seen := map[string]int{}
	out := make([]lineageRoomTarget, len(targets))
	for i, t := range targets {
		if total[t.Label] > 1 {
			seen[t.Label]++
			t.Label = fmt.Sprintf("%s#%d", t.Label, seen[t.Label])
		}
		out[i] = t
	}
	return out
}

// splitLineageRoomQuery 拆「姓名#N」里的序号（N 为同父下第几个重名）
func splitLineageRoomQuery(v string) (name string, ordinal int) {
	v = strings.TrimSpace(v)
	name = v
	if i := strings.LastIndexAny(v, "#＃"); i > 0 {
		if n, err := strconv.Atoi(strings.TrimSpace(v[i+len("#"):])); err == nil && n > 0 {
			return strings.TrimSpace(v[:i]), n
		}
	}
	return name, 0
}

// adoptionRoomTargetsTx 事务内读某成员（=子女的生父）的全部过继关系候选
func adoptionRoomTargetsTx(tx *sql.Tx, memberID int64) ([]lineageRoomTarget, error) {
	rows, err := tx.Query(`SELECT a.id, COALESCE(m.name,''), COALESCE(a.father_text,''), COALESCE(a.kind,'嗣父')
		FROM member_adoptions a LEFT JOIN members m ON m.id = a.father_id
		WHERE a.member_id=? ORDER BY a.sort_order, a.id`, memberID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	targets := []lineageRoomTarget{}
	for rows.Next() {
		var id int64
		var fatherName, fatherText, kind string
		if err := rows.Scan(&id, &fatherName, &fatherText, &kind); err != nil {
			continue
		}
		label := adoptionRoomBaseName(fatherName, fatherText)
		if label == "" {
			label = strings.TrimSpace(kind)
		}
		targets = append(targets, lineageRoomTarget{Label: label, AdoptionID: id, Kind: kind})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return lineageRoomOrdinals(targets), nil
}

// matchLineageRoom 在候选里按名字（+可选 #N）唯一匹配；ambiguous=同名多个又没写 #N
func matchLineageRoom(targets []lineageRoomTarget, raw string) (hit lineageRoomTarget, ok, ambiguous bool) {
	name, ordinal := splitLineageRoomQuery(raw)
	if name == "" {
		return hit, false, false
	}
	matches := []lineageRoomTarget{}
	for _, t := range targets {
		base, _ := splitLineageRoomQuery(t.Label)
		if base == name || t.Label == raw {
			matches = append(matches, t)
		}
	}
	if len(matches) == 0 {
		return hit, false, false
	}
	if ordinal > 0 {
		if ordinal <= len(matches) {
			return matches[ordinal-1], true, false
		}
		return hit, false, false
	}
	if len(matches) == 1 {
		return matches[0], true, false
	}
	return hit, false, true
}

// ---------------------------------------------------------------------------
// 导出
// ---------------------------------------------------------------------------

// exportMember 导出所需的成员全字段（含派生列）
type exportMember struct {
	Member
	CreatedAt        string
	UpdatedAt        string
	BranchName       string
	FatherName       string
	MotherName       string
	MotherSpouseName string
	FatherFatherName string
	MotherFatherName string
	SpouseName       string
	SpouseType       string
	SpouseSonInLaw   string
	ChildrenCount    int
	Adoptions        []Adoption
	// LineageRoomLabel 「归属房」按名字导出：lineage_adoption_id → 父亲那条过继关系的被嗣/养/嗣祖者姓名（同名加 #N）
	LineageRoomLabel string
	// GenerationPoemLabel 「字辈派语」按成员支系选出的派语（如「德泽…」或「支系|起始世代|派语」）
	GenerationPoemLabel string
}

// Export 导出成员档案（xlsx / csv）
// GET /api/members/export?format=xlsx&branch_id=&include_children=&kw=&scope=all
func (h *MemberIOHandler) Export(c *gin.Context) {
	format := strings.ToLower(strings.TrimSpace(c.DefaultQuery("format", "xlsx")))
	if format != "csv" {
		format = "xlsx"
	}
	role := c.GetString("role")

	list, err := h.queryExportRows(c)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	// 导出只带「人能改、改了导入能生效」的列：
	// 干支 / 享年 / 子女数 / 创建时间 / 更新时间 都是系统按日期或关系自动算出来的（只读），
	// 带出去只会在表里堆出「同一天好几种写法」，导入时也一律被忽略（2026-11-07 属主反馈）。
	// 日期只导出「公历 + 年号」两种写法（属主 2026-11-07 定）；
	// 享年特意保留（属主 2026-11-07：享年还是要的）。
	// 历法、农历、干支、享年这些都是按公历自动推算/派生的，导出里列着只会让人分不清该改哪个。
	skipOnExport := map[string]bool{
		"birth_ganzhi": true, "death_ganzhi": true,
		"birth_calendar": true, "birth_lunar": true, "death_lunar": true,
		"children_count": true,
		"created_at":     true, "updated_at": true,
	}
	cols := make([]ioColumn, 0, len(ioCols))
	for _, col := range ioCols {
		if !ioColumnAllowed(col, role) {
			continue
		}
		if skipOnExport[col.Key] {
			continue
		}
		cols = append(cols, col)
	}
	header := make([]string, len(cols))
	widths := make([]float64, len(cols))
	for i, col := range cols {
		header[i] = col.Label
		widths[i] = 12
		switch col.Label {
		case "ID":
			widths[i] = 8
		case "姓名", "姓", "名":
			widths[i] = 10
		case "世代", "性别", "字辈", "排行", "类型", "宗法", "无嗣", "失联", "享年", "子女数":
			widths[i] = 8
		case "生平":
			widths[i] = 42
		case "出生日期(公历)", "去世日期(公历)", "出生日期(农历)", "去世日期(农历)":
			widths[i] = 16
		case "籍贯", "现居地", "葬地", "曾用名", "出嫁", "房支":
			widths[i] = 16
		case "电话", "DNA单倍体", "DNA二倍体", "DNA线粒体":
			widths[i] = 18
		case "创建时间", "更新时间":
			widths[i] = 19
		}
	}

	// 家族姓氏（用于生成文件名）
	familySurname := ""
	_ = h.DB.QueryRow(`SELECT value FROM settings WHERE key='family_surname'`).Scan(&familySurname)
	// 文件名用「李氏族谱」，不是「李族谱」；姓氏本身已带「氏」（如「李氏」）时不重复加
	sur := strings.TrimSpace(familySurname)
	if sur != "" && !strings.HasSuffix(sur, "氏") {
		sur += "氏"
	}
	baseName := sur + "族谱-成员档案"
	if sur == "" {
		baseName = "成员档案"
	}
	stamp := time.Now().Format("20060102_1504")

	if format == "csv" {
		var buf bytes.Buffer
		buf.WriteString("\xEF\xBB\xBF") // UTF-8 BOM：Excel 直接双击打开不乱码
		w := csv.NewWriter(&buf)
		_ = w.Write(header)
		for _, m := range list {
			row := make([]string, len(cols))
			for i, col := range cols {
				row[i] = exportCell(m, col.Key)
			}
			_ = w.Write(row)
		}
		w.Flush()
		h.attachment(c, baseName+"-"+stamp+".csv", "text/csv; charset=utf-8", buf.Bytes())
		return
	}

	rows := make([][]string, 0, len(list))
	for _, m := range list {
		row := make([]string, len(cols))
		for i, col := range cols {
			row[i] = exportCell(m, col.Key)
		}
		rows = append(rows, row)
	}
	var buf bytes.Buffer
	if err := writeXLSX(&buf, []xlsxSheet{{
		Name:   "成员档案",
		Header: header,
		Rows:   rows,
		Widths: widths,
	}}); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "生成 Excel 失败：" + err.Error()})
		return
	}
	h.attachment(c, baseName+"-"+stamp+".xlsx",
		"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", buf.Bytes())
}

// attachment 以附件形式返回字节流（中文文件名用 RFC 5987 编码）
func (h *MemberIOHandler) attachment(c *gin.Context, filename, contentType string, body []byte) {
	ascii := "members-" + time.Now().Format("20060102_1504") + filepath.Ext(filename)
	c.Header("Content-Type", contentType)
	c.Header("Content-Disposition",
		fmt.Sprintf(`attachment; filename="%s"; filename*=UTF-8''%s`, ascii, url.PathEscape(filename)))
	c.Header("Content-Length", strconv.Itoa(len(body)))
	c.Header("Cache-Control", "no-store")
	_, _ = c.Writer.Write(body)
}

// queryExportRows 读取成员（支持房支范围 / 关键词 / 范围）
func (h *MemberIOHandler) queryExportRows(c *gin.Context) ([]exportMember, error) {
	q := `SELECT m.id, m.generation, COALESCE(m.branch,''), COALESCE(m.branch_id,0),
		COALESCE(m.surname,''), COALESCE(m.given_name,''), m.name, COALESCE(m.zi,''), COALESCE(m.hao,''),
		COALESCE(m.generation_word,''), COALESCE(m.rank,''), COALESCE(m.gender,1),
		COALESCE(m.father_id,0), COALESCE(m.mother_id,0), COALESCE(m.mother_spouse_id,0),
		COALESCE(m.clan_type,''), COALESCE(m.record_type,''), COALESCE(m.foster_father_id,0),
		COALESCE(m.birth_calendar,'solar'), COALESCE(m.birth_gregorian,''), COALESCE(m.birth_lunar,''),
		COALESCE(m.birth_ganzhi,''), COALESCE(m.birth_era,''),
		COALESCE(m.death_gregorian,''), COALESCE(m.death_lunar,''), COALESCE(m.death_ganzhi,''), COALESCE(m.death_era,''),
		COALESCE(m.lifespan,0), COALESCE(m.native_place,''), COALESCE(m.current_place,''), COALESCE(m.title,''),
		COALESCE(m.occupation,''), COALESCE(m.education,''), COALESCE(m.biography,''), COALESCE(m.burial_place,''),
		COALESCE(m.burial_lng,0), COALESCE(m.burial_lat,0),
		COALESCE(m.portrait,''), COALESCE(m.married_out,''), COALESCE(m.former_name,''), COALESCE(m.phone,''),
		COALESCE(m.no_heir,0), COALESCE(m.lost_contact,0),
		COALESCE(m.dna_haploid,''), COALESCE(m.dna_diploid,''), COALESCE(m.dna_mito,''),
		COALESCE(m.created_at,''), COALESCE(m.updated_at,''), COALESCE(m.lineage_side,''), COALESCE(m.lineage_adoption_id,0)
		FROM members m WHERE 1=1`
	args := []interface{}{}
	scope := strings.ToLower(strings.TrimSpace(c.Query("scope")))
	if scope != "all" {
		if cond, a := BranchScope(c, h.DB, "m.branch_id"); cond != "" {
			q += " AND " + cond
			args = append(args, a...)
		}
	}
	if kw := strings.TrimSpace(c.Query("kw")); kw != "" {
		like := "%" + kw + "%"
		q += ` AND (m.name LIKE ? OR m.zi LIKE ? OR m.hao LIKE ? OR m.generation_word LIKE ?
			OR m.native_place LIKE ? OR m.current_place LIKE ? OR m.former_name LIKE ?)`
		for i := 0; i < 7; i++ {
			args = append(args, like)
		}
	}
	if g := strings.TrimSpace(c.Query("generation")); g != "" {
		if n, err := strconv.Atoi(g); err == nil {
			q += " AND m.generation = ?"
			args = append(args, n)
		}
	}
	if g := strings.TrimSpace(c.Query("gender")); g != "" {
		if n, err := strconv.Atoi(g); err == nil && (n == 1 || n == 2) {
			q += " AND m.gender = ?"
			args = append(args, n)
		}
	}
	q += " ORDER BY m.generation, m.id"

	rows, err := h.DB.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []exportMember{}
	for rows.Next() {
		var m exportMember
		if err := rows.Scan(&m.ID, &m.Generation, &m.Branch, &m.BranchID, &m.Surname, &m.GivenName, &m.Name,
			&m.Zi, &m.Hao, &m.GenerationWord, &m.Rank, &m.Gender, &m.FatherID, &m.MotherID, &m.MotherSpouseID,
			&m.ClanType, &m.RecordType, &m.FosterFatherID, &m.BirthCalendar,
			&m.BirthGregorian, &m.BirthLunar, &m.BirthGanzhi, &m.BirthEra,
			&m.DeathGregorian, &m.DeathLunar, &m.DeathGanzhi, &m.DeathEra, &m.Lifespan,
			&m.NativePlace, &m.CurrentPlace, &m.Title, &m.Occupation, &m.Education, &m.Biography,
			&m.BurialPlace, &m.BurialLng, &m.BurialLat, &m.Portrait, &m.MarriedOut, &m.FormerName, &m.Phone,
			&m.NoHeir, &m.LostContact, &m.DNAHaploid, &m.DNADiploid, &m.DNAMito,
			&m.CreatedAt, &m.UpdatedAt, &m.LineageSide, &m.LineageAdoptionID); err != nil {
			return nil, err
		}
		// 解密敏感字段（手机号/DNA）
		_ = m.DecryptSensitive(h.EncKey)
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// 附加派生列：父母姓名、祖父母姓名、配偶、子女数
	branchNames := map[int64]string{}
	if brs, err := h.DB.Query(`SELECT id, name FROM branches`); err == nil {
		for brs.Next() {
			var id int64
			var name string
			if brs.Scan(&id, &name) == nil {
				branchNames[id] = name
			}
		}
		brs.Close()
	}
	lite := map[int64]*memberLite{}
	if all, err := loadMemberLite(h.DB); err == nil {
		lite = all
	}
	// 过继/收养关系（嗣父、养父、嗣祖）→ 导出的「嗣父」「养父」「嗣祖」三列
	if ars, err := h.DB.Query(`SELECT a.id, a.member_id, a.father_id, COALESCE(f.name,''), COALESCE(a.father_text,''),
		CASE WHEN mo.id IS NOT NULL THEN COALESCE(a.mother_id,0) ELSE 0 END,
		CASE WHEN ms.id IS NOT NULL THEN COALESCE(a.mother_spouse_id,0) WHEN msb.id IS NOT NULL AND mo.id IS NULL THEN COALESCE(a.mother_id,0) ELSE 0 END,
		COALESCE(NULLIF(ms.name,''), mo.name, msb.name, ''), COALESCE(a.kind,'嗣父')
		FROM member_adoptions a LEFT JOIN members f ON f.id = a.father_id
		LEFT JOIN members mo ON mo.id = a.mother_id AND mo.gender = 2
		LEFT JOIN spouses ms ON ms.id = a.mother_spouse_id AND ms.member_id = a.father_id
		LEFT JOIN spouses msb ON msb.id = a.mother_id AND msb.member_id = a.father_id
		ORDER BY a.member_id, a.sort_order, a.id`); err == nil {
		adoptByMember := map[int64][]Adoption{}
		for ars.Next() {
			var mid int64
			var a Adoption
			if ars.Scan(&a.ID, &mid, &a.FatherID, &a.FatherName, &a.FatherText, &a.MotherID, &a.MotherSpouseID, &a.MotherName, &a.Kind) == nil {
				markAdoptionReadFields(mid, &a)
				adoptByMember[mid] = append(adoptByMember[mid], a)
			}
		}
		ars.Close()
		for i := range out {
			out[i].Adoptions = adoptByMember[out[i].ID]
		}
	}
	// 归属房（按名字）：lineage_adoption_id 指向该成员父亲的一条 member_adoptions，
	// 导出成被嗣/养/嗣祖者姓名；同父重名时加 #N 区分。
	roomLabels := loadAdoptionRoomLabels(h.DB)
	// 字辈派语：按成员支系选一条派语（支系精确匹配优先，其次总谱）
	genWordRows := loadGenWordRows(h.DB)
	spouses := map[int64][]string{}
	spouseTypes := map[int64][]string{}
	spouseSonInLaw := map[int64][]string{}
	spouseByID := map[int64]string{}
	if srs, err := h.DB.Query(`SELECT id, member_id, COALESCE(name,''), COALESCE(type,''), COALESCE(son_in_law_type,'') FROM spouses` + spouseOrderClause); err == nil {
		for srs.Next() {
			var sid, mid int64
			var name, typ, sil string
			if srs.Scan(&sid, &mid, &name, &typ, &sil) == nil && name != "" {
				spouseByID[sid] = name
				spouses[mid] = append(spouses[mid], name)
				spouseTypes[mid] = append(spouseTypes[mid], typ)
				spouseSonInLaw[mid] = append(spouseSonInLaw[mid], sil)
			}
		}
		srs.Close()
	}
	children := map[int64]int{}
	if crs, err := h.DB.Query(`SELECT father_id, COUNT(*) FROM members WHERE father_id > 0 GROUP BY father_id`); err == nil {
		for crs.Next() {
			var fid int64
			var n int
			if crs.Scan(&fid, &n) == nil {
				children[fid] = n
			}
		}
		crs.Close()
	}
	for i := range out {
		m := &out[i]
		m.BranchName = branchNames[m.BranchID]
		m.FatherName = liteName(lite, m.FatherID)
		m.MotherName = liteName(lite, m.MotherID)
		m.MotherSpouseName = spouseByID[m.MotherSpouseID]
		if f := lite[m.FatherID]; f != nil {
			m.FatherFatherName = liteName(lite, f.FatherID)
		}
		if mo := lite[m.MotherID]; mo != nil {
			m.MotherFatherName = liteName(lite, mo.FatherID)
		}
		m.SpouseName = strings.Join(spouses[m.ID], "、")
		m.SpouseType = strings.Join(spouseTypes[m.ID], "、")
		m.SpouseSonInLaw = strings.Join(spouseSonInLaw[m.ID], "、")
		m.ChildrenCount = children[m.ID]
		if m.LineageAdoptionID > 0 {
			m.LineageRoomLabel = roomLabels[m.LineageAdoptionID]
		}
		m.GenerationPoemLabel = generationPoemLabelFor(genWordRows, m.BranchName, m.Branch)
	}
	return out, nil
}

// liteName 按 id 取成员姓名（不存在返回空）
func liteName(m map[int64]*memberLite, id int64) string {
	if id <= 0 {
		return ""
	}
	if v := m[id]; v != nil {
		return v.Name
	}
	return ""
}

// exportCell 取某一列的导出值
func exportCell(m exportMember, key string) string {
	switch key {
	case "id":
		return strconv.FormatInt(m.ID, 10)
	case "name":
		return m.Name
	case "surname":
		return m.Surname
	case "given_name":
		return m.GivenName
	case "generation":
		return strconv.Itoa(m.Generation)
	case "gender":
		if m.Gender == 2 {
			return "女"
		}
		return "男"
	case "branch":
		if m.BranchName != "" {
			return m.BranchName
		}
		return m.Branch
	case "zi":
		return m.Zi
	case "hao":
		return m.Hao
	case "generation_word":
		return m.GenerationWord
	case "rank":
		return m.Rank
	case "clan_type":
		return m.ClanType
	case "birth_father_text":
		return m.BirthFatherText
	case "foster_names", "raise_names", "zu_names":
		kind := "嗣父"
		if key == "raise_names" {
			kind = "养父"
		} else if key == "zu_names" {
			kind = "嗣祖"
		}
		names := []string{}
		for _, a := range m.Adoptions {
			if a.Kind != kind {
				continue
			}
			if a.FatherName != "" {
				names = append(names, a.FatherName)
			} else if a.FatherText != "" {
				names = append(names, a.FatherText)
			}
		}
		return strings.Join(names, "、")
	case "record_type":
		return m.RecordType
	case "father_id":
		if m.FatherID > 0 {
			return strconv.FormatInt(m.FatherID, 10)
		}
		return ""
	case "father_name":
		return m.FatherName
	case "father_father_name":
		return m.FatherFatherName
	case "mother_id":
		if m.MotherID > 0 {
			return strconv.FormatInt(m.MotherID, 10)
		}
		return ""
	case "mother_name":
		if m.MotherName != "" {
			return m.MotherName
		}
		return m.MotherSpouseName
	case "mother_father_name":
		return m.MotherFatherName
	case "birth_calendar":
		if m.BirthCalendar == "lunar" {
			return "农历"
		}
		return "公历"
	case "birth_gregorian":
		return m.BirthGregorian
	case "birth_lunar":
		return m.BirthLunar
	case "birth_ganzhi":
		return m.BirthGanzhi
	case "birth_era":
		return m.BirthEra
	case "death_gregorian":
		return m.DeathGregorian
	case "death_lunar":
		return m.DeathLunar
	case "death_ganzhi":
		return m.DeathGanzhi
	case "death_era":
		return m.DeathEra
	case "lifespan":
		if m.Lifespan > 0 {
			return strconv.Itoa(m.Lifespan)
		}
		return ""
	case "native_place":
		return m.NativePlace
	case "current_place":
		return m.CurrentPlace
	case "title":
		return m.Title
	case "occupation":
		return m.Occupation
	case "education":
		return m.Education
	case "biography":
		return m.Biography
	case "burial_place":
		return m.BurialPlace
	case "burial_lng":
		return formatImportCoord(m.BurialLng)
	case "burial_lat":
		return formatImportCoord(m.BurialLat)
	case "former_name":
		return m.FormerName
	case "married_out":
		return m.MarriedOut
	case "phone":
		return m.Phone
	case "no_heir":
		if m.NoHeir == 1 {
			return "是"
		}
		return "否"
	case "lost_contact":
		if m.LostContact == 1 {
			return "是"
		}
		return "否"
	case "spouse_name":
		return m.SpouseName
	case "spouse_type":
		return m.SpouseType
	case "spouse_son_in_law_type":
		return m.SpouseSonInLaw
	case "portrait":
		return m.Portrait
	case "created_at":
		return m.CreatedAt
	case "updated_at":
		return m.UpdatedAt
	case "lineage_side":
		return m.LineageSide
	case "lineage_adoption_id":
		if m.LineageAdoptionID > 0 {
			if m.LineageRoomLabel != "" {
				return m.LineageRoomLabel
			}
			// 指向的行已不存在（历史脏数据）：退回数字 id，至少往返不丢
			return strconv.FormatInt(m.LineageAdoptionID, 10)
		}
		// 0 = 本房：只给「归属=生父」的兼祧子女显式写「本房」，普通成员留空
		if strings.TrimSpace(m.LineageSide) == "生父" {
			return "本房"
		}
		return ""
	case "generation_poem":
		return m.GenerationPoemLabel
	case "dna_haploid":
		return m.DNAHaploid
	case "dna_diploid":
		return m.DNADiploid
	case "dna_mito":
		return m.DNAMito
	case "children_count":
		return strconv.Itoa(m.ChildrenCount)
	case "":
		return ""
	}
	return ""
}

// Template 下载导入模板
// GET /api/members/import/template?format=xlsx
func (h *MemberIOHandler) Template(c *gin.Context) {
	role := c.GetString("role")
	format := strings.ToLower(strings.TrimSpace(c.DefaultQuery("format", "xlsx")))
	if format != "csv" {
		format = "xlsx"
	}
	header := []string{}
	for _, col := range ioCols {
		if !ioColumnAllowed(col, role) {
			continue
		}
		header = append(header, col.Label)
	}
	notes := [][]string{
		{"列名", "填写说明"},
		{"ID", "可选。填写后按 ID 精确更新；不填则按「姓名 + 生父姓名」匹配，匹配不到就新增。"},
		{"姓名", "必填，写全名（如「李国栋」）。也可分别填「姓」「名」两列。"},
		{"性别", "填「男」或「女」，留空默认男。"},
		{"世代", "填数字（如 12）。留空时：有生父则 = 生父世代 + 1，否则 = 1。"},
		{"房支", "填房支名称（须已在「房支管理」中存在），留空则跟随生父房支。"},
		{"出生日期(公历)", "统一写 YYYY-MM-DD（如 1950-08-01）；只知年份可只写 1950。"},
		{"去世日期(公历)", "统一写 YYYY-MM-DD；留空 = 在世。"},
		{"出生/去世日期(农历)", "农历文本原样保留（如「一九五〇年七月初一」）。"},
		{"出生历法", "填「公历」或「农历」，留空默认公历。"},
		{"生父ID / 生父姓名", "二选一：ID 最准确；用姓名时按「姓名 + 生父之父姓名」区分同名。"},
		{"生母ID / 生母姓名", "可填女性成员；也可以填生父的配偶姓名（同文件里该父亲的「配偶」列有这个名字即可，同批还没入库也能关联，导入后自动指向该配偶）；填的是库里已有配偶同样自动关联为生母（配偶）。"},
		{"配偶 / 配偶类型", "配偶姓名多个用「、」分隔；类型可填 正配/继配/侧室。类型列留空 = 全部按正配导入；类型也可用「、」逐个对应（如 正配、继配）；只填一个类型 = 全部套用该类型；类型项数与配偶数对不上会警告并回退默认正配（不阻断导入）。导入不会因多个正配触发「配偶关系异常」。"},
		{"葬地经度 / 葬地纬度", "可选（葬地打点坐标）：经度 -180~180、纬度 -90~90，均不得为 0，须成对填写；留空 = 保持原值（导入是「留空不清空」口径）。"},
		{"无嗣 / 失联", "填「是」或「否」。"},
		{"归属", "兼祧子女归「生父（本房）」或「嗣父」；留空 = 不设置（更新时保留原值）。"},
		{"归属房", "兼祧子女按房归属：填该子女父亲那条过继关系的被嗣/养/嗣祖者姓名（如「李瑞祥」；同父重名写「李瑞祥#2」），或填「本房」；也兼容旧的数字 member_adoptions.id 写法。留空 = 不设置（更新时保留原值）；对不上会警告并忽略该列。"},
		{"字辈派语", "可选（表级信息，整列取同一值即可）：填派语如「德泽绵长光耀宗邦诗书继世忠孝传家」，导入时写入「字辈管理」（起始第 1 世、总谱）；要指定支系/起始世代写「支系|起始世代|派语」（前后可省，如「1|德泽…」）。同一起始世代以本次导入为准，重复导入不会产生重复派语。"},
		{"导入语义", "更新时：单元格留空 = 保持库中原值；只有填了值才会覆盖。"},
		{"只读列", "享年、干支、子女数、头像、创建/更新时间、DNA 等列只用于导出查看，导入时忽略。"},
	}
	if format == "csv" {
		var buf bytes.Buffer
		buf.WriteString("\xEF\xBB\xBF")
		w := csv.NewWriter(&buf)
		_ = w.Write(header)
		w.Flush()
		h.attachment(c, "成员导入模板.csv", "text/csv; charset=utf-8", buf.Bytes())
		return
	}
	var buf bytes.Buffer
	if err := writeXLSX(&buf, []xlsxSheet{
		{Name: "成员档案", Header: header, Rows: nil},
		{Name: "填写说明", Header: []string{"列名", "填写说明"}, Rows: notes[1:], Widths: []float64{22, 90}},
	}); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "生成模板失败：" + err.Error()})
		return
	}
	h.attachment(c, "成员导入模板.xlsx",
		"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", buf.Bytes())
}

// ---------------------------------------------------------------------------
// 导入：读文件 → 校验 → 预览 / 执行
// ---------------------------------------------------------------------------

type importColumnView struct {
	Index  int    `json:"index"`
	Header string `json:"header"`
	Field  string `json:"field"`
	Label  string `json:"label"`
	Status string `json:"status"` // ok / readonly / unknown / duplicate
}

type importRow struct {
	RowNo int
	Raw   map[string]string

	Action  string // create / update / skip / error
	Reasons []string
	Warns   []string

	DeathMark        bool   // 卒年填「已逝/殁/亡故…」：清空死亡日期
	DeathMarkText    string // 原始写法（已逝/殁/亡故…），原样存进年号列
	DeathOverwrite   bool   // 用户在确认框里勾了「覆盖原卒年」
	DeathConflictOld string // 原记录有具体卒年、新值只是「已故」→ 记下原值，等用户勾选
	BirthEraText     string // 出生日期列里填的是年号纪年（乾隆9年…）→ 同步进 birth_era
	DeathEraText     string // 同上，对应 death_era

	MemberID  int64
	Name      string
	Surname   string
	GivenName string

	// CompoundHit 姓名前两字命中复姓表（且文件没给「姓」列）→ 预览时汇总成一次提示；
	// CompoundApplied 用户选择「全部应用」后已按复姓拆开。
	CompoundHit     string
	CompoundApplied bool

	// OldName 更新前的姓名（仅更新行，用于同步同名登录账号）；
	// NameMismatch =「姓名」与「姓+名」不一致（Excel 只改了一格），由 prepareUpdate 按旧记录取舍。
	OldName      string
	NameMismatch bool
	Generation   int
	Gender       int
	BranchID     int64
	BranchName   string

	FatherID       int64
	MotherID       int64
	MotherSpouseID int64
	// MotherSpouseName 生母写的是生父的配偶姓名（同批/待落库后按「父亲 + 姓名」关联 spouses.id）
	MotherSpouseName string
	// LineageRoomName 归属房按名字指定（该子女生父那条过继关系的嗣父/养父/嗣祖姓名；落库后解析成 member_adoptions.id）
	LineageRoomName string
	// LineageRoomGiven 文件里给了「归属房」列（本房/数字/名字都算）
	LineageRoomGiven bool
	// LineageSideDerived 「归属」是根据归属房自动派生出来的（归属房解析失败时要一并撤掉）
	LineageSideDerived bool
	// PoemSpecs 本次文件带来的字辈派语（用于空库首次导入时的字辈检测）
	PoemSpecs     []generationPoemSpec
	FatherPending *importRow
	MotherPending *importRow

	SpouseNames         []string
	SpouseTypes         []string
	SpouseType          string
	SpouseSonInLawTypes []string // 与 SpouseNames 对齐（值=女婿/入赘/招赘/嫖赘/由聘子/空）
	SpouseAdd           int
	// 配偶类型解析结果（预览/结果摘要用）：Mode = default/mapped/single/mismatch/inline
	SpouseMode    string
	SpouseSummary string
	SpouseWarn    string
	Changes       []string

	Member *Member
}

func (r *importRow) fail(reason string) {
	r.Reasons = append(r.Reasons, reason)
	r.Action = "error"
}

type importSpouseRow struct {
	RowNo   int    `json:"row_no"`
	Name    string `json:"name"`
	Summary string `json:"summary"`
}

type importAnalysis struct {
	FileType  string
	Columns   []importColumnView
	Rows      []*importRow
	Total     int
	Valid     int
	Invalid   int
	Create    int
	Update    int
	Skip      int
	SpouseAdd int

	// 配偶类型解析摘要（表级）：SpouseSummary 给预览/结果展示，SpouseMismatchRows 给 warnings 提示
	SpouseSummary      string
	SpouseModeCounts   map[string]int
	SpouseMismatchRows []int
	SpouseRows         []importSpouseRow

	// 复姓：CompoundCandidates 供前端一次弹框；CompoundMode = apply/ignore/空（未选择）
	CompoundCandidates []compoundCandidate
	CompoundMode       string
	CompoundApplied    int

	// 字辈派语（表级列）：本次文件带来的派语，导入时写入 generation_words
	GenerationPoems []generationPoemSpec
	// 生母按同批生父配偶关联的行数 / 归属房按名字解析的行数（预览摘要用）
	MotherSpouseRows int
	LineageRoomRows  int
}

type importRowView struct {
	RowNo             int      `json:"row_no"`
	Action            string   `json:"action"`
	MemberID          int64    `json:"member_id"`
	Name              string   `json:"name"`
	Surname           string   `json:"surname"`
	GivenName         string   `json:"given_name"`
	Generation        int      `json:"generation"`
	Gender            string   `json:"gender"`
	Branch            string   `json:"branch"`
	LineageSide       string   `json:"lineage_side"`
	LineageAdoptionID int64    `json:"lineage_adoption_id"`
	LineageRoom       string   `json:"lineage_room,omitempty"`
	Father            string   `json:"father"`
	Mother            string   `json:"mother"`
	MotherSpouse      bool     `json:"mother_spouse,omitempty"`
	Reasons           []string `json:"reasons,omitempty"`
	Warnings          []string `json:"warnings,omitempty"`
	Changes           []string `json:"changes,omitempty"`
	SpouseAdd         int      `json:"spouse_add"`
	SpouseSummary     string   `json:"spouse_summary,omitempty"`
}

func (r *importRow) view() importRowView {
	gender := ""
	switch r.Gender {
	case 1:
		gender = "男"
	case 2:
		gender = "女"
	}
	father, mother := "", ""
	if r.FatherPending != nil {
		father = r.FatherPending.Name + "（本表新增）"
	} else if r.FatherID > 0 {
		father = "ID:" + strconv.FormatInt(r.FatherID, 10)
	}
	if r.MotherPending != nil {
		mother = r.MotherPending.Name + "（本表新增）"
	} else if r.MotherID > 0 {
		mother = "ID:" + strconv.FormatInt(r.MotherID, 10)
	} else if r.MotherSpouseName != "" {
		mother = r.MotherSpouseName + "（生父配偶·同批关联）"
	} else if r.MotherSpouseID > 0 {
		mother = "配偶ID:" + strconv.FormatInt(r.MotherSpouseID, 10)
	}
	room := r.LineageRoomName
	if room == "" {
		if v := strings.TrimSpace(r.Raw["lineage_adoption_id"]); v != "" && v != "0" {
			room = v
		}
	}
	return importRowView{
		RowNo: r.RowNo, Action: r.Action, MemberID: r.MemberID, Name: r.Name,
		Surname: r.Surname, GivenName: r.GivenName,
		Generation: r.Generation, Gender: gender, Branch: r.BranchName,
		LineageSide: r.Raw["lineage_side"],
		LineageAdoptionID: func() int64 {
			n, _ := strconv.ParseInt(strings.TrimSpace(r.Raw["lineage_adoption_id"]), 10, 64)
			return n
		}(),
		LineageRoom: room,
		Father:      father, Mother: mother,
		MotherSpouse: r.MotherSpouseName != "" || r.MotherSpouseID > 0,
		Reasons:      r.Reasons, Warnings: r.Warns, Changes: r.Changes, SpouseAdd: r.SpouseAdd,
		SpouseSummary: r.SpouseSummary,
	}
}

// Preview 上传预览校验
// POST /api/members/import/preview  (multipart: file)
func (h *MemberIOHandler) Preview(c *gin.Context) {
	table, fileType, err := h.readUploadedTable(c)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	a, err := h.analyzeTable(table, c)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	views := make([]importRowView, 0, len(a.Rows))
	for _, r := range a.Rows {
		views = append(views, r.view())
	}
	// 「原记录已有具体卒年，新值只是已故/失考」的冲突列表：前端弹确认框，逐条勾选要不要覆盖
	deathConflicts := []gin.H{}
	for _, r := range a.Rows {
		if r.DeathMark && r.DeathConflictOld != "" {
			deathConflicts = append(deathConflicts, gin.H{
				"row_no": r.RowNo, "member_id": r.MemberID, "name": r.Name, "old": r.DeathConflictOld,
				"new": firstNonEmptyStr(r.DeathMarkText, "已故"),
			})
		}
	}
	c.JSON(http.StatusOK, gin.H{
		"ok":              a.Invalid == 0,
		"file_type":       fileType,
		"columns":         a.Columns,
		"death_conflicts": deathConflicts,
		// 复姓：前端拿到 candidates 后只弹一次（全部应用/全部忽略），再带 compound 参数重新预览/导入
		"compound_mode":       a.CompoundMode,
		"compound_applied":    a.CompoundApplied,
		"compound_candidates": a.CompoundCandidates,
		"stats": gin.H{
			"total": a.Total, "valid": a.Valid, "invalid": a.Invalid,
			"create": a.Create, "update": a.Update, "skip": a.Skip, "spouse_add": a.SpouseAdd,
		},
		"rows":                    views,
		"warnings":                a.Warnings(),
		"spouse_summary":          a.SpouseSummary,
		"spouse_rows":             a.SpouseRows,
		"generation_poems":        a.GenerationPoems,
		"generation_poem_summary": a.generationPoemSummary(),
		"association_summary":     a.associationSummary(),
	})
}

// Import 执行导入（只写校验通过的行）
// POST /api/members/import  (multipart: file, mode=abort|skip)
func (h *MemberIOHandler) Import(c *gin.Context) {
	table, fileType, err := h.readUploadedTable(c)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	a, err := h.analyzeTable(table, c)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	mode := strings.ToLower(strings.TrimSpace(c.PostForm("mode")))
	if mode != "skip" {
		mode = "abort"
	}
	if a.Valid == 0 {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "没有任何一行通过校验，未写入数据库",
			"mode":  mode, "file_type": fileType,
			"stats": gin.H{"total": a.Total, "valid": 0, "invalid": a.Invalid,
				"create": 0, "update": 0, "skip": 0},
			"failures":       failureViews(a.Rows, nil),
			"spouse_summary": a.SpouseSummary,
			"spouse_rows":    a.SpouseRows,
			"warnings":       a.Warnings(),
			// 校验全失败时也把表级信息带上，方便前端展示/排错（不写库）
			"generation_poem_summary": a.generationPoemSummary(),
			"association_summary":     a.associationSummary(),
		})
		return
	}

	uid, uname := currentUser(c)
	res := &importApplyResult{}
	if err := h.applyImport(a, mode, uid, uname, res); err != nil {
		status := http.StatusInternalServerError
		c.JSON(status, gin.H{
			"error":       err.Error(),
			"mode":        mode,
			"file_type":   fileType,
			"rolled_back": mode == "abort",
			"created":     res.Created, "updated": res.Updated, "skipped": res.Skipped,
			"spouse_add":     res.SpouseAdd,
			"failures":       failureViews(a.Rows, res.ApplyFailures),
			"spouse_summary": a.SpouseSummary,
			"spouse_rows":    a.SpouseRows,
			"warnings":       a.Warnings(),
			"stats": gin.H{"total": a.Total, "valid": a.Valid, "invalid": a.Invalid,
				"create": a.Create, "update": a.Update, "skip": a.Skip},
			"result_summary": importResultSummary(res),
		})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"ok": true, "mode": mode, "file_type": fileType,
		"created": res.Created, "updated": res.Updated, "skipped": res.Skipped,
		"spouse_add": res.SpouseAdd, "invalid": a.Invalid,
		"compound_mode": a.CompoundMode, "compound_applied": a.CompoundApplied,
		"created_ids": res.CreatedIDs, "updated_ids": res.UpdatedIDs,
		"failures":       failureViews(a.Rows, res.ApplyFailures),
		"spouse_summary": a.SpouseSummary,
		"spouse_rows":    a.SpouseRows,
		"warnings":       a.Warnings(),
		"stats": gin.H{"total": a.Total, "valid": a.Valid, "invalid": a.Invalid,
			"create": a.Create, "update": a.Update, "skip": a.Skip},
		"generation_poems":        a.GenerationPoems,
		"generation_poem_summary": a.generationPoemSummary(),
		"association_summary":     a.associationSummary(),
		"result_summary":          importResultSummary(res),
		"generation_poem_added":   res.GenerationPoemAdded,
		"generation_poem_updated": res.GenerationPoemUpdated,
		"mother_spouse_linked":    res.MotherSpouseLinked,
		"lineage_rooms_resolved":  res.LineageRoomsResolved,
	})
}

// FailuresCSV 下载失败清单 CSV（重新解析上传文件，不写库）
// POST /api/members/import/failures  (multipart: file)
func (h *MemberIOHandler) FailuresCSV(c *gin.Context) {
	table, _, err := h.readUploadedTable(c)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	a, err := h.analyzeTable(table, c)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	var buf bytes.Buffer
	buf.WriteString("\xEF\xBB\xBF")
	w := csv.NewWriter(&buf)
	_ = w.Write([]string{"行号", "姓名", "失败原因", "原始数据（JSON）"})
	n := 0
	for _, r := range a.Rows {
		if r.Action != "error" {
			continue
		}
		n++
		raw, _ := json.Marshal(r.Raw)
		_ = w.Write([]string{strconv.Itoa(r.RowNo), r.Name, strings.Join(r.Reasons, "；"), string(raw)})
	}
	w.Flush()
	if n == 0 {
		_ = w.Write([]string{"", "", "（没有失败行）", ""})
		w.Flush()
	}
	filename := "导入失败清单_" + time.Now().Format("20060102_1504") + ".csv"
	h.attachment(c, filename, "text/csv; charset=utf-8", buf.Bytes())
}

type applyFailure struct {
	RowNo  int    `json:"row_no"`
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

type importApplyResult struct {
	Created       int
	Updated       int
	Skipped       int
	SpouseAdd     int
	CreatedIDs    []int64
	UpdatedIDs    []int64
	ApplyFailures []applyFailure
	// 字辈派语写入 / 生母（生父配偶）回填 / 归属房按名字解析 的落库计数
	GenerationPoemAdded   int
	GenerationPoemUpdated int
	MotherSpouseLinked    int
	LineageRoomsResolved  int
}

// importResultSummary 导入结果里「字辈派语 / 生母配偶回填 / 归属房解析」的落库摘要
func importResultSummary(res *importApplyResult) string {
	parts := []string{}
	if res.GenerationPoemAdded > 0 || res.GenerationPoemUpdated > 0 {
		parts = append(parts, fmt.Sprintf("字辈派语：新增 %d 组、更新 %d 组", res.GenerationPoemAdded, res.GenerationPoemUpdated))
	}
	if res.MotherSpouseLinked > 0 {
		parts = append(parts, fmt.Sprintf("生母→生父配偶关联 %d 行", res.MotherSpouseLinked))
	}
	if res.LineageRoomsResolved > 0 {
		parts = append(parts, fmt.Sprintf("归属房按名字解析 %d 行", res.LineageRoomsResolved))
	}
	return strings.Join(parts, "；")
}

func failureViews(rows []*importRow, applyFails []applyFailure) []importRowView {
	out := []importRowView{}
	for _, r := range rows {
		if r.Action == "error" {
			out = append(out, r.view())
		}
	}
	for _, f := range applyFails {
		out = append(out, importRowView{RowNo: f.RowNo, Name: f.Name, Action: "error", Reasons: []string{f.Reason}})
	}
	return out
}

// a.Warnings 表级提示
func (a *importAnalysis) Warnings() []string {
	w := []string{}
	unknown := 0
	for _, c := range a.Columns {
		if c.Status == "unknown" {
			unknown++
		}
	}
	if unknown > 0 {
		w = append(w, fmt.Sprintf("有 %d 个列名未识别，导入时会忽略（可对照模板检查表头）", unknown))
	}
	if a.Invalid > 0 {
		w = append(w, fmt.Sprintf("有 %d 行未通过校验，导入时会被跳过", a.Invalid))
	}
	if a.CompoundApplied > 0 {
		w = append(w, "复姓：已按「复姓处理」拆分 "+formatCompoundCandidates(a.CompoundCandidates))
	}
	if msg := a.spouseMismatchWarning(); msg != "" {
		w = append(w, msg)
	}
	return w
}

// readUploadedTable 读取上传文件并解析为二维表
func (h *MemberIOHandler) readUploadedTable(c *gin.Context) ([][]string, string, error) {
	fh, err := c.FormFile("file")
	if err != nil {
		return nil, "", fmt.Errorf("请选择要上传的 Excel/CSV 文件")
	}
	if fh.Size > importMaxBytes {
		return nil, "", fmt.Errorf("文件过大（%.1fMB），上限 %dMB", float64(fh.Size)/(1<<20), importMaxBytes>>20)
	}
	f, err := fh.Open()
	if err != nil {
		return nil, "", fmt.Errorf("无法读取上传文件：%w", err)
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, importMaxBytes+1))
	if err != nil {
		return nil, "", fmt.Errorf("读取上传文件失败：%w", err)
	}
	if len(data) > importMaxBytes {
		return nil, "", fmt.Errorf("文件过大，上限 %dMB", importMaxBytes>>20)
	}
	if len(data) == 0 {
		return nil, "", fmt.Errorf("文件内容为空")
	}

	// xlsx：zip 魔数 PK\x03\x04
	if len(data) > 4 && data[0] == 'P' && data[1] == 'K' {
		rows, err := readXLSX(data)
		if err != nil {
			return nil, "", fmt.Errorf("解析 Excel 失败：%w", err)
		}
		return rows, "xlsx", nil
	}
	// CSV / TXT：先按 UTF-8，失败则按 GB18030（Windows 中文 Excel 常见编码）
	body := data
	if !utf8.Valid(body) {
		if dec, _, err := transform.Bytes(simplifiedchinese.GB18030.NewDecoder(), body); err == nil {
			body = dec
		}
	}
	body = bytes.TrimPrefix(body, []byte{0xEF, 0xBB, 0xBF})
	text := string(body)
	comma := ','
	if !strings.Contains(text, ",") && strings.Contains(text, "\t") {
		comma = '\t'
	}
	r := csv.NewReader(strings.NewReader(text))
	r.Comma = comma
	r.FieldsPerRecord = -1
	r.LazyQuotes = true
	records, err := r.ReadAll()
	if err != nil {
		return nil, "", fmt.Errorf("解析 CSV 失败：%w", err)
	}
	return records, "csv", nil
}

// analyzeTable 校验整张表并给出每行动作（不写库）
func (h *MemberIOHandler) analyzeTable(table [][]string, c *gin.Context) (*importAnalysis, error) {
	if len(table) == 0 {
		return nil, fmt.Errorf("文件里没有内容")
	}
	// 「已故覆盖原卒年」的勾选结果（仅 Import 时带；Preview 不带 → 一律按未勾选处理，只报冲突）
	overwriteRows := parseRowNoSet(c.PostForm("death_overwrite"))
	// 表头 = 第一个非空行
	headerIdx := -1
	for i, row := range table {
		for _, v := range row {
			if strings.TrimSpace(v) != "" {
				headerIdx = i
				break
			}
		}
		if headerIdx >= 0 {
			break
		}
	}
	if headerIdx < 0 {
		return nil, fmt.Errorf("文件里没有表头")
	}
	header := table[headerIdx]
	columns, colOf, err := mapImportColumns(header)
	if err != nil {
		return nil, err
	}

	a := &importAnalysis{Columns: columns}
	a.FileType = ""
	// 逐行收集原始值
	for i := headerIdx + 1; i < len(table) && len(a.Rows) < importMaxRows; i++ {
		row := table[i]
		vals := map[string]string{}
		nonEmpty := false
		for ci, key := range colOf {
			if key == "" || ci >= len(row) {
				continue
			}
			v := strings.TrimSpace(row[ci])
			if v == "" {
				continue
			}
			// 同一字段只取第一列
			if _, exists := vals[key]; exists {
				continue
			}
			vals[key] = v
			nonEmpty = true
		}
		if !nonEmpty {
			continue
		}
		r := &importRow{RowNo: i + 1, Raw: vals}
		a.Rows = append(a.Rows, r)
	}
	if len(a.Rows) == 0 {
		return nil, fmt.Errorf("表头下面没有数据行")
	}
	a.Total = len(a.Rows)

	// 字辈派语（表级列，可选）：整列去重后解析，成员的 generation_word 为空时也会拿它来检测
	a.GenerationPoems = collectGenerationPoems(a.Rows, h.DB)
	if len(a.GenerationPoems) > 0 {
		for _, r := range a.Rows {
			r.PoemSpecs = a.GenerationPoems
		}
	}

	// 基础校验
	seenID := map[int64]int{}
	for _, r := range a.Rows {
		h.validateBasics(r, seenID)
	}

	// 复姓检测：只对「文件没给姓列、只给了姓名」的行做（导出文件带姓列，重新导入不会反复弹框）。
	// 外姓入谱关闭时不提示：本族成员姓氏锁本族姓，复姓=外姓，按原逻辑走。
	// compound=apply → 姓取前两字；compound=ignore → 按首字拆（与提示里的「否」一致）；
	// 未选择 → 不改变既有拆分逻辑（兼容只调 API 的老调用方）。
	compoundMode := normalizeCompoundMode(c.PostForm("compound"))
	if compoundMode != "" && !AllowForeignSurname(h.DB) {
		compoundMode = ""
	}
	a.CompoundMode = compoundMode
	if AllowForeignSurname(h.DB) {
		for _, r := range a.Rows {
			if r.Action == "error" {
				continue
			}
			if strings.TrimSpace(r.Raw["surname"]) != "" {
				continue // 文件已明确给姓，尊重填表人的选择
			}
			comp, rest, ok := SplitCompoundSurname(r.Name)
			if !ok {
				continue
			}
			r.CompoundHit = comp
			a.CompoundCandidates = append(a.CompoundCandidates, compoundCandidate{
				RowNo: r.RowNo, MemberID: r.MemberID, Name: r.Name, Compound: comp, Given: rest,
			})
			switch compoundMode {
			case compoundModeApply:
				r.Surname, r.GivenName = comp, rest
				r.CompoundApplied = true
				a.CompoundApplied++
			case compoundModeIgnore:
				rs := []rune(r.Name)
				r.Surname, r.GivenName = string(rs[0]), string(rs[1:])
			}
		}
	}

	// 数据库索引
	all, err := loadMemberLite(h.DB)
	if err != nil {
		return nil, err
	}
	byName := map[string][]*memberLite{}
	for _, m := range all {
		if m.Name != "" {
			byName[m.Name] = append(byName[m.Name], m)
		}
	}
	branches := map[string]int64{}
	if rows, err := h.DB.Query(`SELECT id, name FROM branches`); err == nil {
		for rows.Next() {
			var id int64
			var name string
			if rows.Scan(&id, &name) == nil {
				branches[strings.TrimSpace(name)] = id
			}
		}
		rows.Close()
	}

	// 生父/生母引用（先解析到 ID 或本表待插入行）
	pendingByName := map[string][]*importRow{}
	pendingChildren := map[*importRow][]*importRow{}
	for _, r := range a.Rows {
		if r.Name != "" {
			pendingByName[r.Name] = append(pendingByName[r.Name], r)
		}
	}
	for _, r := range a.Rows {
		if r.Action == "error" {
			continue
		}
		h.resolveParents(r, all, byName, pendingByName, a.Rows)
		if r.FatherPending != nil {
			pendingChildren[r.FatherPending] = append(pendingChildren[r.FatherPending], r)
		}
		if r.MotherPending != nil {
			pendingChildren[r.MotherPending] = append(pendingChildren[r.MotherPending], r)
		}
	}

	// 归属房（兼祧按房）：按名字解析到生父那条过继关系；同批新增的等落库后再解析
	for _, r := range a.Rows {
		if r.Action == "error" {
			continue
		}
		h.resolveLineageRoomAtAnalyze(r, all, a.Rows)
	}
	// 摘要计数：生母走「生父配偶」的行数、归属房给了值的行数
	for _, r := range a.Rows {
		if r.Action == "error" {
			continue
		}
		if r.MotherSpouseName != "" || r.MotherSpouseID > 0 {
			a.MotherSpouseRows++
		}
		if r.LineageRoomName != "" || (r.Raw["lineage_adoption_id"] != "" && r.Raw["lineage_adoption_id"] != "0") {
			a.LineageRoomRows++
		}
	}

	// 世代：填写优先；否则父世代+1（支持本表内父子）
	for _, r := range a.Rows {
		if r.Action == "error" {
			continue
		}
		if r.Generation <= 0 && r.Raw["generation"] == "" {
			r.Generation = h.resolveGeneration(r, all, map[*importRow]bool{})
			if r.Generation < 1 {
				r.Generation = 1
			}
		}
	}

	// 房支：名称/ID → branch_id；为空时跟随生父
	for _, r := range a.Rows {
		if r.Action == "error" {
			continue
		}
		if v := r.Raw["branch"]; v != "" {
			if id, err := strconv.ParseInt(v, 10, 64); err == nil && id > 0 {
				found := false
				for _, bid := range branches {
					if bid == id {
						found = true
						break
					}
				}
				if !found {
					r.fail("房支不存在：ID " + v)
					continue
				}
				r.BranchID = id
			} else if id, ok := branches[v]; ok {
				r.BranchID = id
			} else {
				r.fail("房支不存在：「" + v + "」（请先在「房支管理」中添加）")
				continue
			}
		}
		if r.BranchID > 0 {
			for name, id := range branches {
				if id == r.BranchID {
					r.BranchName = name
					break
				}
			}
		}
	}
	// 房支继承：父/母在本表新增时递归跟随（可能多代）
	var inheritBranch func(r *importRow, seen map[*importRow]bool) int64
	inheritBranch = func(r *importRow, seen map[*importRow]bool) int64 {
		if r.BranchID > 0 {
			return r.BranchID
		}
		if seen[r] {
			return 0
		}
		seen[r] = true
		if r.FatherPending != nil {
			return inheritBranch(r.FatherPending, seen)
		}
		if r.MotherPending != nil {
			return inheritBranch(r.MotherPending, seen)
		}
		if r.FatherID > 0 {
			if f := liteByID(all, r.FatherID); f != nil {
				return f.BranchID
			}
		}
		return 0
	}
	for _, r := range a.Rows {
		if r.Action == "error" || r.BranchID > 0 {
			continue
		}
		if bid := inheritBranch(r, map[*importRow]bool{}); bid > 0 {
			r.BranchID = bid
		}
		if r.BranchID > 0 {
			for name, id := range branches {
				if id == r.BranchID {
					r.BranchName = name
					break
				}
			}
		}
	}

	// 动作：更新（ID 或 姓名+生父姓名） / 新增
	for _, r := range a.Rows {
		if r.Action == "error" {
			continue
		}
		r.Action = h.decideAction(r, all, byName)
	}

	// 同文件重复（新增行：姓名+父）
	seenKey := map[string]*importRow{}
	for _, r := range a.Rows {
		if r.Action != "create" {
			continue
		}
		key := r.Name + "\x1f"
		if r.FatherPending != nil {
			key += "pending:" + strconv.Itoa(r.FatherPending.RowNo)
		} else {
			key += strconv.FormatInt(r.FatherID, 10)
		}
		if prev, ok := seenKey[key]; ok {
			r.fail(fmt.Sprintf("文件内重复：与第 %d 行同名同父，请合并后再导入", prev.RowNo))
			continue
		}
		seenKey[key] = r
	}

	// 组装 Member / 计算更新字段
	for _, r := range a.Rows {
		if r.Action == "error" || r.Action == "skip" {
			continue
		}
		if r.Action == "update" {
			r.DeathOverwrite = overwriteRows[r.RowNo]
			if err := h.prepareUpdate(r); err != nil {
				r.fail(err.Error())
			}
		} else {
			if err := h.prepareCreate(r); err != nil {
				r.fail(err.Error())
			}
		}
	}

	// 统计
	for _, r := range a.Rows {
		switch r.Action {
		case "create":
			a.Create++
		case "update":
			a.Update++
		case "skip":
			a.Skip++
		default:
			a.Invalid++
			r.Action = "error"
		}
		if r.Action != "error" {
			a.Valid++
			if len(r.SpouseNames) > 0 {
				a.SpouseAdd += len(r.SpouseNames)
			}
		}
	}
	a.summarizeSpouseParsing()
	return a, nil
}

// summarizeSpouseParsing 汇总整表的配偶类型解析方式，供预览/结果摘要与表级警告使用。
func (a *importAnalysis) summarizeSpouseParsing() {
	counts := map[string]int{}
	totalRows := 0
	var mismatchRows []int
	var spouseRows []importSpouseRow
	for _, r := range a.Rows {
		if r.Action == "error" || r.SpouseMode == "" {
			continue
		}
		totalRows++
		counts[r.SpouseMode]++
		if len(spouseRows) < 500 {
			spouseRows = append(spouseRows, importSpouseRow{RowNo: r.RowNo, Name: r.Name, Summary: r.SpouseSummary})
		}
		if r.SpouseMode == "mismatch" {
			mismatchRows = append(mismatchRows, r.RowNo)
		}
	}
	a.SpouseModeCounts = counts
	a.SpouseMismatchRows = mismatchRows
	a.SpouseRows = spouseRows
	if totalRows == 0 {
		a.SpouseSummary = ""
		return
	}
	parts := []string{}
	if counts["default"] > 0 {
		parts = append(parts, fmt.Sprintf("类型列留空、全部按正配 %d 行", counts["default"]))
	}
	if counts["mapped"] > 0 {
		parts = append(parts, fmt.Sprintf("类型与位次逐位对应 %d 行", counts["mapped"]))
	}
	if counts["single"] > 0 {
		parts = append(parts, fmt.Sprintf("只填一个类型、全部套用 %d 行", counts["single"]))
	}
	if counts["inline"] > 0 {
		parts = append(parts, fmt.Sprintf("姓名后括注类型 %d 行", counts["inline"]))
	}
	if counts["mismatch"] > 0 {
		parts = append(parts, fmt.Sprintf("类型数量不一致、已回退正配 %d 行", counts["mismatch"]))
	}
	a.SpouseSummary = fmt.Sprintf("配偶类型解析：共 %d 行含配偶 —— %s。", totalRows, strings.Join(parts, "；"))
}

// spouseMismatchWarning 表级警告（数量对不上时提示回退默认，不阻断导入）
func (a *importAnalysis) spouseMismatchWarning() string {
	if len(a.SpouseMismatchRows) == 0 {
		return ""
	}
	rows := a.SpouseMismatchRows
	shown := rows
	more := ""
	if len(shown) > 10 {
		shown = shown[:10]
		more = fmt.Sprintf(" 等 %d 行", len(rows))
	}
	nums := make([]string, 0, len(shown))
	for _, n := range shown {
		nums = append(nums, strconv.Itoa(n))
	}
	return fmt.Sprintf("有 %d 行配偶类型项数与配偶数不一致（第 %s 行%s），已回退默认「正配」导入（不影响/不阻断导入）",
		len(rows), strings.Join(nums, "、"), more)
}

// mapImportColumns 表头 → 字段映射
func mapImportColumns(header []string) ([]importColumnView, []string, error) {
	columns := make([]importColumnView, len(header))
	colOf := make([]string, len(header))
	seenKey := map[string]int{}
	seenHeader := map[string]int{}
	for i, raw := range header {
		name := strings.TrimSpace(raw)
		name = strings.TrimPrefix(name, "\uFEFF")
		cv := importColumnView{Index: i + 1, Header: name}
		if name == "" {
			cv.Status = "unknown"
			columns[i] = cv
			continue
		}
		if j, ok := seenHeader[name]; ok {
			cv.Status = "duplicate"
			columns[i] = cv
			_ = j
			continue
		}
		seenHeader[name] = i

		col, ok := ioColumnByLabel(name)
		if !ok {
			// 别名
			for _, cand := range ioCols {
				for _, a := range cand.Aliases {
					if a == name {
						col, ok = cand, true
						break
					}
				}
				if ok {
					break
				}
			}
		}
		if !ok {
			cv.Status = "unknown"
			columns[i] = cv
			continue
		}
		cv.Field = col.Key
		cv.Label = col.Label
		if col.Key == "" || col.ReadOnly {
			cv.Status = "readonly"
			columns[i] = cv
			continue
		}
		if prev, ok := seenKey[col.Key]; ok {
			cv.Status = "duplicate"
			columns[i] = cv
			_ = prev
			continue
		}
		seenKey[col.Key] = i
		cv.Status = "ok"
		colOf[i] = col.Key
		columns[i] = cv
	}
	// 姓名/姓/名至少要有一个
	if _, ok := seenKey["name"]; !ok {
		if _, ok2 := seenKey["given_name"]; !ok2 {
			return columns, colOf, fmt.Errorf("表头缺少必填列「姓名」（或「姓」+「名」）")
		}
	}
	return columns, colOf, nil
}

// validateBasics 单行基础校验（姓名、ID、性别、日期、布尔）
func (h *MemberIOHandler) validateBasics(r *importRow, seenID map[int64]int) {
	if v := r.Raw["id"]; v != "" {
		id, err := strconv.ParseInt(v, 10, 64)
		if err != nil || id <= 0 {
			r.fail("ID 不是正整数：" + v)
		} else {
			if prev, ok := seenID[id]; ok {
				r.fail(fmt.Sprintf("文件内重复：ID %d 已在第 %d 行出现", id, prev))
			} else {
				seenID[id] = r.RowNo
			}
			r.MemberID = id
		}
	}

	name := strings.TrimSpace(r.Raw["name"])
	surname := strings.TrimSpace(r.Raw["surname"])
	given := strings.TrimSpace(r.Raw["given_name"])
	if name == "" {
		// 允许「姓 + 名」拼出姓名
		if given != "" {
			name = surname + given
		}
	}
	if name == "" {
		r.fail("姓名为空（必填）")
		return
	}
	if name == strings.TrimSpace(surname) && given == "" {
		r.fail("「姓名」只有姓，缺少「名」")
		return
	}
	if surname != "" && given != "" {
		if name != surname+given {
			if r.MemberID > 0 {
				// 更新行：导出后在 Excel 里常常只改「姓名」一格（姓/名两列还是旧值），
				// 不能因此整行判废；先记下来，prepareUpdate 会按「相对旧记录真正改了哪边」取舍。
				r.NameMismatch = true
				r.Warns = append(r.Warns, "「姓名」与「姓 + 名」不一致，导入时以实际改动的一边为准")
			} else {
				r.fail(fmt.Sprintf("「姓名」(%s) 与「姓」+「名」(%s+%s) 不一致", name, surname, given))
				return
			}
		}
	}
	r.Name = name
	r.Surname = surname
	r.GivenName = given

	if v := r.Raw["gender"]; v != "" {
		switch strings.ToLower(strings.TrimSpace(v)) {
		case "男", "1", "m", "male", "男性":
			r.Gender = 1
		case "女", "2", "f", "female", "女性":
			r.Gender = 2
		default:
			r.fail("性别只能是「男」或「女」：" + v)
		}
	}

	if v := r.Raw["generation"]; v != "" {
		n, err := strconv.Atoi(strings.TrimSpace(v))
		if err != nil || n < 0 || n > 999 {
			r.fail("世代必须是 0-999 的整数：" + v)
		} else {
			r.Generation = n
		}
	}

	// 日期校验/规范化。
	// 关键：任何一列解析不了都只跳过该列（保持原值），绝不把整行判废——
	// 否则「导出→改卒年→导入」时，只要该行出生日期是老格式（如「乾隆9年」），整行就被丢掉，改了也不生效。
	for _, key := range []string{"birth_gregorian", "death_gregorian"} {
		v := strings.TrimSpace(r.Raw[key])
		if v == "" {
			continue
		}
		eraKey := "birth_era"
		label := "出生日期(公历)"
		if key == "death_gregorian" {
			eraKey = "death_era"
			label = "去世日期(公历)"
		}
		// 年号列直接填「已故/已逝/殁…」也算去世标记（属主会把年号列改成已故），同样清掉具体日期，
		// 否则库里会出现「日期 + 已故」并存，列表显示日期、资料页显示卒年未詳，两处对不上。
		if key == "death_gregorian" && isImportDeathMark(strings.TrimSpace(r.Raw[eraKey])) {
			r.Raw[key] = ""
			r.DeathMarkText = strings.TrimSpace(r.Raw[eraKey])
			r.DeathMark = true
			continue
		}
		// 已逝/已故/殁/亡故…：归一成「已故」写进年号列，日期列清空（导出时不再带具体日期）
		if key == "death_gregorian" && isImportDeathMark(v) {
			r.DeathMarkText = v
			r.Raw[key] = ""
			r.DeathMark = true
			continue
		}
		// 年号纪年（乾隆9年 / 民国12年…）：原样保留在该列，不判非法、也不搬家。
		// 不搬家是为了「导出→导入」幂等：库里本来就是这么存的，搬去 era 列会让几百行凭空变成「更新」。
		if _, ok := parseImportEraDate(v); ok {
			r.Raw[key] = v
			if key == "birth_gregorian" {
				r.BirthEraText = v
			} else {
				r.DeathEraText = v
			}
			continue
		}
		norm, ok := normalizeImportDate(v)
		if !ok {
			r.Warns = append(r.Warns, fmt.Sprintf("%s无法识别（%s），该列保持原值，其它列照常导入", label, v))
			r.Raw[key] = ""
			continue
		}
		r.Raw[key] = norm
	}

	// 历法
	if v := r.Raw["birth_calendar"]; v != "" {
		switch strings.ToLower(strings.TrimSpace(v)) {
		case "公历", "阳历", "solar", "g":
			r.Raw["birth_calendar"] = "solar"
		case "农历", "阴历", "lunar", "l":
			r.Raw["birth_calendar"] = "lunar"
		default:
			r.fail("出生历法只能是「公历」或「农历」：" + v)
		}
	}
	// 布尔
	for _, key := range []string{"no_heir", "lost_contact"} {
		if v := r.Raw[key]; v != "" {
			b, ok := parseImportBool(v)
			if !ok {
				r.fail("「" + key + "」只能填 是/否：" + v)
				continue
			}
			if b {
				r.Raw[key] = "1"
			} else {
				r.Raw[key] = "0"
			}
		}
	}
	// 归属（兼祧子女归哪一房）：生父 / 嗣父（也容忍「生父线」「嗣父线」写法）；
	// 非法值只忽略该列并记警告，不把整行判废。
	if v := strings.TrimSpace(r.Raw["lineage_side"]); v != "" {
		switch v {
		case "生父", "生父线":
			r.Raw["lineage_side"] = "生父"
		case "嗣父", "嗣父线":
			r.Raw["lineage_side"] = "嗣父"
		default:
			r.Warns = append(r.Warns, fmt.Sprintf("归属「%s」无法识别（只能填「生父」或「嗣父」），该列已忽略", v))
			r.Raw["lineage_side"] = ""
		}
	}
	// 归属房（兼祧子女按房归属）：按名字（该子女生父那条过继关系的嗣父/养父/嗣祖姓名）、
	// 「本房」或旧的数字 member_adoptions.id；名字留到 resolveLineageRoomAtAnalyze 解析。
	if v := strings.TrimSpace(r.Raw["lineage_adoption_id"]); v != "" {
		r.LineageRoomGiven = true
		switch {
		case v == "本房" || v == "本房（生父）" || v == "生父房":
			r.Raw["lineage_adoption_id"] = "0"
		default:
			if n, err := strconv.ParseInt(v, 10, 64); err == nil {
				if n < 0 {
					r.Warns = append(r.Warns, fmt.Sprintf("归属房「%s」无效（数字 id 不能为负；也可填生父那条过继关系的姓名或「本房」），该列已忽略", v))
					r.Raw["lineage_adoption_id"] = ""
				} else {
					r.Raw["lineage_adoption_id"] = strconv.FormatInt(n, 10)
				}
			} else {
				r.LineageRoomName = v
				r.Raw["lineage_adoption_id"] = ""
			}
		}
	}
	// 葬地坐标：非法/越界/0 只忽略该列并记警告，不把整行判废（与其它列同口径）
	for _, spec := range []struct {
		key, label string
		limit      float64
	}{
		{"burial_lng", "葬地经度", 180},
		{"burial_lat", "葬地纬度", 90},
	} {
		v := strings.TrimSpace(r.Raw[spec.key])
		if v == "" {
			continue
		}
		if f, ok := parseImportCoord(v, spec.limit); ok {
			r.Raw[spec.key] = strconv.FormatFloat(f, 'f', -1, 64)
		} else {
			r.Warns = append(r.Warns, fmt.Sprintf("%s「%s」不合法（经度 ±180 / 纬度 ±90，不得为 0），该列已忽略", spec.label, v))
			r.Raw[spec.key] = ""
		}
	}
	// 只填了归属房（非本房）、没填「归属」：派生兼容字段（>0 或按名字 = 嗣父线）
	if strings.TrimSpace(r.Raw["lineage_side"]) == "" {
		if v := strings.TrimSpace(r.Raw["lineage_adoption_id"]); (v != "" && v != "0") || r.LineageRoomName != "" {
			r.Raw["lineage_side"] = "嗣父"
			r.LineageSideDerived = true
		}
	}
	if r.Action == "" {
		r.Action = "pending"
	}
}

// normalizeImportDate 接受 YYYY-MM-DD / YYYY/M/D / YYYY.M.D / YYYY年M月D日 / YYYY
// 去世标记的识别统一用 member_chuizhu.go 的 deathMarkTexts/isDeathMarkText
// （与前端 utils/dateFormat.js 的 DEATH_MARKS 保持一致：已故/已逝/失考/不详/未详…）。
// 导入时清除日期列、把原词存进 death_era，这样书页/列表不会被当成在世。

func firstNonEmptyStr(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// appendFormerName 把旧名追加进曾用名（「、」分隔、去重），与 MemberHandler.applyRename 的口径一致。
func appendFormerName(former, oldName string) string {
	oldName = strings.TrimSpace(oldName)
	if oldName == "" {
		return former
	}
	if strings.TrimSpace(former) == "" {
		return oldName
	}
	for _, p := range strings.Split(former, "、") {
		if strings.TrimSpace(p) == oldName {
			return former
		}
	}
	return former + "、" + oldName
}

// 解析「勾选了要覆盖的行号」列表（逗号/空格分隔），用于已故覆盖具体卒年的确认框
func parseRowNoSet(s string) map[int]bool {
	out := map[int]bool{}
	for _, part := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == '，' || r == ' ' || r == ';' || r == '；' }) {
		if n, err := strconv.Atoi(strings.TrimSpace(part)); err == nil && n > 0 {
			out[n] = true
		}
	}
	return out
}

func isImportDeathMark(s string) bool {
	return isDeathMarkText(s)
}

// 年号纪年：乾隆9年 / 康熙六十一年 / 民国12年 …… 原样作为纪年文本，进 birth_era / death_era
var importEraPrefixes = []string{"康熙", "雍正", "乾隆", "嘉庆", "道光", "咸丰", "同治", "光绪", "宣统", "民国", "共和", "洪宪", "天命", "崇德", "顺治"}

func parseImportEraDate(s string) (string, bool) {
	s = strings.TrimSpace(s)
	for _, e := range importEraPrefixes {
		if strings.HasPrefix(s, e) {
			return s, true
		}
	}
	return "", false
}

func normalizeImportDate(s string) (string, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", false
	}
	s = strings.NewReplacer("年", "-", "月", "-", "日", "").Replace(s)
	s = strings.ReplaceAll(s, "/", "-")
	s = strings.ReplaceAll(s, ".", "-")
	s = strings.Trim(s, "-")
	parts := strings.Split(s, "-")
	toInt := func(x string) (int, bool) {
		n, err := strconv.Atoi(x)
		return n, err == nil
	}
	switch len(parts) {
	case 1:
		y, ok := toInt(parts[0])
		if !ok || y < 1 || y > 9999 || len(parts[0]) != 4 {
			return "", false
		}
		return fmt.Sprintf("%04d", y), true
	case 3:
		y, ok1 := toInt(parts[0])
		m, ok2 := toInt(parts[1])
		d, ok3 := toInt(parts[2])
		if !ok1 || !ok2 || !ok3 || len(parts[0]) != 4 || y < 1 || y > 9999 || m < 1 || m > 12 || d < 1 || d > 31 {
			return "", false
		}
		t := time.Date(y, time.Month(m), d, 0, 0, 0, 0, time.UTC)
		if t.Year() != y || int(t.Month()) != m || t.Day() != d {
			return "", false
		}
		return t.Format("2006-01-02"), true
	}
	return "", false
}

// parseImportCoord 解析导入的葬地坐标：经度 ±180 / 纬度 ±90，不得为 0；保留 6 位小数。
func parseImportCoord(s string, limit float64) (float64, bool) {
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v == 0 || math.Abs(v) > limit {
		return 0, false
	}
	return math.Round(v*1e6) / 1e6, true
}

// formatImportCoord 导出用的坐标文本：6 位小数、去掉末尾 0；0=未打点 → 空。
func formatImportCoord(v float64) string {
	if v == 0 || math.IsNaN(v) || math.IsInf(v, 0) {
		return ""
	}
	return strconv.FormatFloat(math.Round(v*1e6)/1e6, 'f', -1, 64)
}

func parseImportBool(s string) (bool, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "是", "1", "true", "y", "yes", "有", "无嗣", "失联", "存殁未详":
		return true, true
	case "否", "0", "false", "n", "no", "无", "":
		return false, true
	}
	return false, false
}

// resolveParents 解析生父/生母引用（DB 或本表待插入行）
//
// 生母解析顺序（2026-12-29 起，支持一份 CSV 一次导入）：
//  1. 生母是本谱女性成员（库里或本表待插入）；
//  2. 生母是生父的配偶——库里已有的配偶，或本次文件里生父那一行的「配偶」列
//     （同批还没入库）→ 记为「待关联的配偶」，导入后按「父亲 + 姓名」回填 mother_spouse_id。
func (h *MemberIOHandler) resolveParents(r *importRow, all map[int64]*memberLite, byName map[string][]*memberLite, pendingByName map[string][]*importRow, pendingRows []*importRow) {
	// 生父
	if v := r.Raw["father_id"]; v != "" {
		id, err := strconv.ParseInt(v, 10, 64)
		if err != nil || id <= 0 {
			r.fail("生父ID 不是正整数：" + v)
		} else if liteByID(all, id) == nil {
			r.fail(fmt.Sprintf("生父ID 不存在：%d", id))
		} else {
			r.FatherID = id
		}
	} else if name := strings.TrimSpace(r.Raw["father_name"]); name != "" {
		grand := strings.TrimSpace(r.Raw["father_father_name"])
		if id := findMemberIDByName(all, byName, name, grand, r.MemberID); id > 0 {
			r.FatherID = id
		} else {
			if cands := findPendingRows(pendingByName[name], r, grand, all); len(cands) == 1 {
				r.FatherPending = cands[0]
			} else if len(cands) > 1 {
				r.fail("生父「" + name + "」在本表中有多人同名，请填写「生父之父姓名」区分")
			} else {
				r.fail("生父不存在：" + name + "（可填生父ID，或先导入父辈）")
			}
		}
	}

	// 生母
	if v := r.Raw["mother_id"]; v != "" {
		id, err := strconv.ParseInt(v, 10, 64)
		if err != nil || id <= 0 {
			r.fail("生母ID 不是正整数：" + v)
		} else if m := liteByID(all, id); m == nil {
			r.fail(fmt.Sprintf("生母ID 不存在：%d", id))
		} else if m.Gender == 1 {
			r.fail(fmt.Sprintf("生母ID %d 对应成员是男性，不能作为生母", id))
		} else {
			r.MotherID = id
		}
	} else if name := strings.TrimSpace(r.Raw["mother_name"]); name != "" {
		grand := strings.TrimSpace(r.Raw["mother_father_name"])
		if id := findMemberIDByName(all, byName, name, grand, r.MemberID); id > 0 {
			r.MotherID = id
		} else if r.FatherID > 0 && h.spouseIDOf(r.FatherID, name) > 0 {
			// 生母记在生父的配偶里（库里已有，未建成员档案）
			r.MotherSpouseID = h.spouseIDOf(r.FatherID, name)
		} else if cands := findPendingRows(pendingByName[name], r, grand, all); len(cands) == 1 {
			r.MotherPending = cands[0]
		} else if len(cands) > 1 {
			r.fail("生母「" + name + "」在本表中有多人同名，请填写「生母之父姓名」区分")
		} else if h.matchesBatchFatherSpouse(r, name, pendingRows) {
			// 同批：生母是生父（本表或本表更新的行）「配偶」列里的名字 → 导入后回填 mother_spouse_id
			r.MotherSpouseName = name
		} else {
			r.fail("生母不存在：" + name + "（可填生母ID、填生父的配偶姓名，或先导入母辈）")
		}
	}
}

// matchesBatchFatherSpouse 生母姓名是否能匹配到「同批生父那一行的配偶」
func (h *MemberIOHandler) matchesBatchFatherSpouse(r *importRow, motherName string, pendingRows []*importRow) bool {
	if r.FatherPending != nil {
		return importRowHasSpouseName(r.FatherPending, motherName)
	}
	if r.FatherID <= 0 {
		return false
	}
	// 生父已在库里：看看本次文件里有没有针对这个父亲的更新行，往他的配偶里加了这个人
	for _, row := range pendingRows {
		if row == r || row.Action == "error" {
			continue
		}
		if row.MemberID != r.FatherID {
			continue
		}
		if importRowHasSpouseName(row, motherName) {
			return true
		}
	}
	return false
}

// importRowHasSpouseName 这一行的「配偶」列里是否有该姓名
func importRowHasSpouseName(r *importRow, name string) bool {
	if r == nil || strings.TrimSpace(name) == "" {
		return false
	}
	for _, n := range parseSpouseRefsEx(r.Raw["spouse_name"], r.Raw["spouse_type"]).Names {
		if strings.TrimSpace(n) == strings.TrimSpace(name) {
			return true
		}
	}
	return false
}

// resolveLineageRoomAtAnalyze 把「归属房」按名字解析到该子女生父的过继关系：
//   - 目标关系在库里（含本次更新后仍复用的行）→ 直接变成数字 id 写回；
//   - 目标是同批新增（还没有 id）→ 保留名字，落库后再解析；
//   - 对不上 / 同名多个 → 只警告并忽略该列（与旧数字 id 非法值的口径一致，不整行判废）。
func (h *MemberIOHandler) resolveLineageRoomAtAnalyze(r *importRow, all map[int64]*memberLite, pendingRows []*importRow) {
	if r.LineageRoomName == "" {
		return
	}
	targets := h.lineageRoomTargetsAtAnalyze(r, all, pendingRows)
	hit, ok, ambiguous := matchLineageRoom(targets, r.LineageRoomName)
	switch {
	case ok && hit.AdoptionID > 0:
		r.Raw["lineage_adoption_id"] = strconv.FormatInt(hit.AdoptionID, 10)
		r.LineageRoomName = ""
	case ok:
		// 同批新增的过继关系：保留名字，applyImport 落库后再解析
	case ambiguous:
		r.Warns = append(r.Warns, fmt.Sprintf("归属房「%s」在生父的过继关系里有多个同名，请写成「%s#2」指定，该列已忽略", r.LineageRoomName, r.LineageRoomName))
		r.LineageRoomName = ""
		h.clearDerivedLineageSide(r)
	default:
		r.Warns = append(r.Warns, fmt.Sprintf("归属房「%s」未匹配到生父的过继关系（填该生父那条嗣父/养父/嗣祖关系的姓名，或「本房」），该列已忽略", r.LineageRoomName))
		r.LineageRoomName = ""
		h.clearDerivedLineageSide(r)
	}
}

// clearDerivedLineageSide 归属房解析失败时，撤掉由它派生出来的「归属=嗣父」
func (h *MemberIOHandler) clearDerivedLineageSide(r *importRow) {
	if r.LineageSideDerived {
		r.Raw["lineage_side"] = ""
		r.LineageSideDerived = false
	}
}

// lineageRoomTargetsAtAnalyze 收集该成员生父的过继关系候选（名字 + 可能已知的 id）
func (h *MemberIOHandler) lineageRoomTargetsAtAnalyze(r *importRow, all map[int64]*memberLite, pendingRows []*importRow) []lineageRoomTarget {
	var fatherRow *importRow
	fatherID := r.FatherID
	if r.FatherPending != nil {
		fatherRow = r.FatherPending
		fatherID = 0
	} else if fatherID > 0 {
		for _, row := range pendingRows {
			if row != r && row.MemberID == fatherID {
				fatherRow = row
				break
			}
		}
	}
	// 生父本行带了过继列 → 以文件里的写法为准（库里同签名的行会被 saveAdoptionsTx 复用 id）
	if fatherRow != nil && importAdoptionsFilled(fatherRow) {
		existing := map[string]int64{}
		if fatherID > 0 {
			for _, a := range loadAdoptions(h.DB, fatherID) {
				sig := adoptionSig(a.FatherID, a.FatherText, a.Kind)
				if _, ok := existing[sig]; !ok {
					existing[sig] = a.ID
				}
			}
		}
		targets := []lineageRoomTarget{}
		used := map[int64]bool{}
		for _, a := range resolveImportAdoptionsQ(h.DB, fatherRow) {
			label := liteName(all, a.FatherID)
			if label == "" {
				label = a.FatherText
			}
			id := int64(0)
			if fatherID > 0 {
				sig := adoptionSig(a.FatherID, a.FatherText, a.Kind)
				if eid := existing[sig]; eid > 0 && !used[eid] {
					id = eid
					used[eid] = true
				}
			}
			targets = append(targets, lineageRoomTarget{Label: label, AdoptionID: id, Kind: a.Kind})
		}
		return lineageRoomOrdinals(targets)
	}
	if fatherID <= 0 {
		return nil
	}
	targets := []lineageRoomTarget{}
	for _, a := range loadAdoptions(h.DB, fatherID) {
		label := a.FatherName
		if label == "" {
			label = a.FatherText
		}
		targets = append(targets, lineageRoomTarget{Label: label, AdoptionID: a.ID, Kind: a.Kind})
	}
	return lineageRoomOrdinals(targets)
}

func liteByID(all map[int64]*memberLite, id int64) *memberLite {
	if id <= 0 {
		return nil
	}
	return all[id]
}

// findMemberIDByName 按姓名（+父名）在库中查找唯一成员
func findMemberIDByName(all map[int64]*memberLite, byName map[string][]*memberLite, name, fatherName string, excludeID int64) int64 {
	cands := byName[name]
	if len(cands) == 0 {
		return 0
	}
	filtered := make([]*memberLite, 0, len(cands))
	for _, m := range cands {
		if m.ID == excludeID {
			continue
		}
		if fatherName != "" {
			fname := ""
			if f := all[m.FatherID]; f != nil {
				fname = f.Name
			}
			if fname != fatherName {
				continue
			}
		}
		filtered = append(filtered, m)
	}
	if len(filtered) == 1 {
		return filtered[0].ID
	}
	return 0
}

// findPendingRows 在本表待插入行里按姓名+父名找父母
func findPendingRows(cands []*importRow, self *importRow, fatherName string, all map[int64]*memberLite) []*importRow {
	out := []*importRow{}
	for _, c := range cands {
		if c == self || c.Name == "" {
			continue
		}
		if fatherName != "" {
			fname := ""
			if c.FatherPending != nil {
				fname = c.FatherPending.Name
			} else if f := all[c.FatherID]; f != nil {
				fname = f.Name
			}
			if fname != fatherName {
				continue
			}
		}
		out = append(out, c)
	}
	// 父名不唯一时若只传姓名，仍允许唯一命中
	return out
}

// spouseIDOf 查某成员配偶里是否有该姓名
func (h *MemberIOHandler) spouseIDOf(memberID int64, name string) int64 {
	var id int64
	_ = h.DB.QueryRow(`SELECT id FROM spouses WHERE member_id=? AND name=? LIMIT 1`, memberID, name).Scan(&id)
	return id
}

// resolveGeneration 递归计算世代（父/母在本表内也能算）
func (h *MemberIOHandler) resolveGeneration(r *importRow, all map[int64]*memberLite, visiting map[*importRow]bool) int {
	if r.Generation > 0 {
		return r.Generation
	}
	if visiting[r] {
		return 0
	}
	visiting[r] = true
	defer delete(visiting, r)
	base := 0
	if r.FatherPending != nil {
		base = h.resolveGeneration(r.FatherPending, all, visiting)
	} else if r.FatherID > 0 {
		if f := all[r.FatherID]; f != nil {
			base = f.Generation
		}
	}
	if base == 0 {
		if r.MotherPending != nil {
			base = h.resolveGeneration(r.MotherPending, all, visiting)
		} else if r.MotherID > 0 {
			if m := all[r.MotherID]; m != nil {
				base = m.Generation
			}
		}
	}
	if base > 0 {
		return base + 1
	}
	return 1
}

// decideAction 决定 create / update
func (h *MemberIOHandler) decideAction(r *importRow, all map[int64]*memberLite, byName map[string][]*memberLite) string {
	if r.MemberID > 0 {
		if liteByID(all, r.MemberID) == nil {
			r.fail(fmt.Sprintf("ID 不存在：%d", r.MemberID))
			return "error"
		}
		// ID 存在就以 ID 为准更新；姓名不同 = 改名（在 prepareUpdate 里提示），不影响本行导入
		return "update"
	}
	// 姓名匹配
	cands := byName[r.Name]
	if len(cands) == 0 {
		return "create"
	}
	filtered := make([]*memberLite, 0, len(cands))
	for _, m := range cands {
		if r.FatherPending != nil {
			// 生父是本表新增 → 库里不可能已有同父同名的人，视为新增
			continue
		}
		if strings.TrimSpace(r.Raw["father_name"]) != "" || r.FatherID > 0 {
			if m.FatherID != r.FatherID {
				continue
			}
		}
		filtered = append(filtered, m)
	}
	if r.FatherPending != nil {
		return "create"
	}
	switch len(filtered) {
	case 1:
		r.MemberID = filtered[0].ID
		return "update"
	case 0:
		return "create"
	default:
		ids := make([]string, 0, len(filtered))
		for _, m := range filtered {
			ids = append(ids, strconv.FormatInt(m.ID, 10))
		}
		r.fail("同名「" + r.Name + "」有 " + strconv.Itoa(len(filtered)) + " 人（ID: " + strings.Join(ids, ",") + "），请填写「生父姓名」或 ID 区分")
		return "error"
	}
}

// prepareCreate 组装新增成员

// parseImportAdoptions 解析导入列里的嗣父/养父/嗣祖：多人用「、，,;」分隔；
// 能在本谱查到同名成员（唯一）就记 father_id，否则原样存成谱外文本。
// 同名消歧：写「姓名（其父姓名）」按「姓名 + 生父姓名」匹配（与生父列同口径），
// 如「张心德（张辉明）」；括号内也可写其父 ID。匹配不到唯一成员仍存文本（只存姓名）。
// adoptionQuerier *sql.DB 与 *sql.Tx 都能查：导入落库时在事务内解析，
// 同批靠前已插入的嗣父/养父也能匹配到 father_id（prepare 阶段查库还看不到）。
type adoptionQuerier interface {
	QueryRow(query string, args ...interface{}) *sql.Row
}

func (h *MemberIOHandler) parseImportAdoptions(raw, kind string) []Adoption {
	return parseImportAdoptionsQ(h.DB, raw, kind)
}

// importAdoptionsFilled 导入行是否填了嗣父/养父/嗣祖任一列
func importAdoptionsFilled(r *importRow) bool {
	return strings.TrimSpace(r.Raw["foster_names"]) != "" ||
		strings.TrimSpace(r.Raw["raise_names"]) != "" ||
		strings.TrimSpace(r.Raw["zu_names"]) != ""
}

// resolveImportAdoptionsQ 解析一行导入的全部过继关系（嗣父+养父+嗣祖）
func resolveImportAdoptionsQ(q adoptionQuerier, r *importRow) []Adoption {
	out := []Adoption{}
	out = append(out, parseImportAdoptionsQ(q, r.Raw["foster_names"], "嗣父")...)
	out = append(out, parseImportAdoptionsQ(q, r.Raw["raise_names"], "养父")...)
	out = append(out, parseImportAdoptionsQ(q, r.Raw["zu_names"], "嗣祖")...)
	return out
}

func parseImportAdoptionsQ(q adoptionQuerier, raw, kind string) []Adoption {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	fields := strings.FieldsFunc(raw, func(r rune) bool {
		return r == '、' || r == '，' || r == ',' || r == ';' || r == '；' || r == '/'
	})
	out := []Adoption{}
	for _, field := range fields {
		field = strings.TrimSpace(field)
		if field == "" {
			continue
		}
		name, parent := splitSpouseTypeSuffix(field)
		var id int64
		var cnt int
		if parent != "" {
			q.QueryRow(`SELECT COUNT(*), COALESCE(MIN(m.id),0) FROM members m
				LEFT JOIN members f ON f.id = m.father_id
				WHERE m.name = ? AND (f.name = ? OR CAST(m.father_id AS TEXT) = ?)`,
				name, parent, parent).Scan(&cnt, &id)
		} else {
			q.QueryRow(`SELECT COUNT(*), COALESCE(MIN(id),0) FROM members WHERE name = ?`, name).Scan(&cnt, &id)
		}
		if cnt == 1 {
			out = append(out, Adoption{FatherID: id, Kind: kind})
		} else {
			out = append(out, Adoption{FatherText: name, Kind: kind})
		}
	}
	return out
}

func (h *MemberIOHandler) prepareCreate(r *importRow) error {
	// 父/母是本表待插入行且校验失败 → 本行也失败
	if r.FatherPending != nil && r.FatherPending.Action == "error" {
		return fmt.Errorf("生父「%s」所在第 %d 行校验失败", r.FatherPending.Name, r.FatherPending.RowNo)
	}
	if r.MotherPending != nil && r.MotherPending.Action == "error" {
		return fmt.Errorf("生母「%s」所在第 %d 行校验失败", r.MotherPending.Name, r.MotherPending.RowNo)
	}

	surname := r.Surname
	given := r.GivenName
	name := r.Name
	allowForeign := AllowForeignSurname(h.DB) // 外姓入谱开关：开=不把姓氏硬套成本族姓
	if surname == "" || given == "" {
		// 拆分：姓氏优先用设置里的家族姓氏
		fam := ""
		_ = h.DB.QueryRow(`SELECT value FROM settings WHERE key='family_surname'`).Scan(&fam)
		fam = strings.TrimSpace(fam)
		// 开了「外姓入谱」且整行只给了「姓名」时：姓名不以本族姓开头 → 用首字当姓，
		// 不能硬套本族姓（否则「陈某某」会被拼成「李陈某某」——外姓被吞进名里）。
		if surname == "" && given == "" && allowForeign && name != "" && !strings.HasPrefix(name, fam) {
			if rs := []rune(name); len(rs) > 1 {
				surname, given = string(rs[0]), string(rs[1:])
			}
		}
		// 「姓名」+「名」都填了、只有姓空着：姓名去掉名就是姓（外姓也认得出）
		if surname == "" && allowForeign && given != "" && name != "" && strings.HasSuffix(name, given) && len([]rune(name)) > len([]rune(given)) {
			surname = strings.TrimSuffix(name, given)
		}
		if surname == "" {
			surname = fam
		}
		if given == "" {
			if surname != "" && strings.HasPrefix(name, surname) {
				given = strings.TrimPrefix(name, surname)
			} else {
				given = name
				if surname == "" {
					surname = fam
				}
			}
		}
		if given == "" {
			return fmt.Errorf("无法从「姓名」拆出「名」，请分别填写「姓」「名」")
		}
	}
	r.Surname, r.GivenName, r.Name = surname, given, surname+given

	m := &Member{
		Generation:     r.Generation,
		BranchID:       r.BranchID,
		Branch:         r.BranchName,
		Surname:        surname,
		GivenName:      given,
		Name:           surname + given,
		Gender:         r.Gender,
		ClanType:       "本生",
		RecordType:     "内纪",
		BirthCalendar:  "solar",
		FatherID:       r.FatherID,
		MotherID:       r.MotherID,
		MotherSpouseID: r.MotherSpouseID,
	}
	if m.Gender == 0 {
		m.Gender = 1
	}
	// 文本字段
	setStr := func(key string, dst *string) {
		if v := r.Raw[key]; v != "" {
			*dst = v
		}
	}
	setStr("zi", &m.Zi)
	setStr("hao", &m.Hao)
	setStr("generation_word", &m.GenerationWord)
	setStr("rank", &m.Rank)
	setStr("clan_type", &m.ClanType)
	setStr("record_type", &m.RecordType)
	setStr("birth_father_text", &m.BirthFatherText)
	// 嗣父/养父/嗣祖：多人用「、」「，」「;」分隔；本谱能查到同名成员就存 id，否则留作文本
	m.Adoptions = resolveImportAdoptionsQ(h.DB, r)
	setStr("birth_calendar", &m.BirthCalendar)
	setStr("birth_gregorian", &m.BirthGregorian)
	setStr("birth_lunar", &m.BirthLunar)
	setStr("birth_era", &m.BirthEra)
	setStr("death_gregorian", &m.DeathGregorian)
	setStr("death_lunar", &m.DeathLunar)
	setStr("death_era", &m.DeathEra)
	setStr("native_place", &m.NativePlace)
	setStr("current_place", &m.CurrentPlace)
	setStr("title", &m.Title)
	setStr("occupation", &m.Occupation)
	setStr("education", &m.Education)
	setStr("biography", &m.Biography)
	setStr("burial_place", &m.BurialPlace)
	if v := r.Raw["burial_lng"]; v != "" {
		if x, ok := parseImportCoord(v, 180); ok {
			m.BurialLng = x
		}
	}
	if v := r.Raw["burial_lat"]; v != "" {
		if x, ok := parseImportCoord(v, 90); ok {
			m.BurialLat = x
		}
	}
	if (m.BurialLng == 0) != (m.BurialLat == 0) {
		m.BurialLng, m.BurialLat = 0, 0
		r.Warns = append(r.Warns, "葬地经度与纬度需成对填写，该行坐标已忽略")
	}
	setStr("married_out", &m.MarriedOut)
	setStr("former_name", &m.FormerName)
	setStr("phone", &m.Phone)
	setStr("lineage_side", &m.LineageSide)
	if v := strings.TrimSpace(r.Raw["lineage_adoption_id"]); v != "" {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil && n >= 0 {
			m.LineageAdoptionID = n
		}
	}
	if v := r.Raw["no_heir"]; v == "1" {
		m.NoHeir = 1
	}
	if v := r.Raw["lost_contact"]; v == "1" {
		m.LostContact = 1
	}
	if m.RecordType == "外纪" && m.Generation < 0 {
		m.Generation = 0
	}
	// 世代防御：内纪必须 ≥1（导入表里显式写 0 视为未填，按第 1 世并提示）；外纪允许 0 起编
	if m.RecordType != "外纪" && m.Generation < 1 {
		m.Generation = 1
		r.Warns = append(r.Warns, "内纪世代必须 ≥ 1，已按第 1 世导入")
	}
	// 房支：branch_id 有值时同步名称
	if m.BranchID > 0 && m.Branch == "" {
		_ = h.DB.QueryRow(`SELECT name FROM branches WHERE id=?`, m.BranchID).Scan(&m.Branch)
	}
	if m.GenerationWord == "" {
		// 空库首次导入时 generation_words 还没写，用本次文件带来的派语一起检测
		m.GenerationWord = (&MemberHandler{DB: h.DB}).detectGenerationWordWithPoems(m.GivenName, m.Branch, m.Generation, r.PoemSpecs)
	}
	// 卒年列填了去世标记（已故/失考…）：新建时也进 death_era，否则标记会丢、人被当成在世
	// （更新路径在 prepareUpdate 里做同样处理）。
	if r.DeathMark {
		m.DeathEra = firstNonEmptyStr(r.DeathMarkText, m.DeathEra, "已故")
		m.DeathGregorian = ""
		m.DeathLunar = ""
		m.DeathGanzhi = ""
	}
	m.fillLunarInfo()
	if v := strings.TrimSpace(r.Raw["birth_era"]); v != "" {
		m.BirthEra = v
	}
	if v := strings.TrimSpace(r.Raw["death_era"]); v != "" {
		m.DeathEra = v
	}

	// 配偶（类型留空全部正配；类型可逐个对应）
	sp := parseSpouseRefsEx(r.Raw["spouse_name"], r.Raw["spouse_type"])
	r.SpouseNames, r.SpouseTypes = sp.Names, sp.Types
	r.SpouseSonInLawTypes = parseSpouseInLawRefs(r.Raw["spouse_name"], r.Raw["spouse_son_in_law_type"])
	r.SpouseMode, r.SpouseSummary, r.SpouseWarn = sp.Mode, sp.Summary, sp.Warn
	if sp.Warn != "" {
		r.Warns = append(r.Warns, sp.Warn)
	}
	r.SpouseAdd = len(r.SpouseNames)
	r.Member = m
	return nil
}

// prepareUpdate 合并更新字段（空单元格不覆盖）
func (h *MemberIOHandler) prepareUpdate(r *importRow) error {
	old, err := fetchImportMemberRow(h.DB, r.MemberID)
	if err != nil {
		return fmt.Errorf("读取 ID %d 失败：%v", r.MemberID, err)
	}
	if old == nil {
		return fmt.Errorf("ID %d 不存在", r.MemberID)
	}
	old.DecryptSensitive(h.EncKey)
	// 文件里提供了姓名/姓/名就以文件为准（支持改名）；只有一列都没填时才沿用旧值。
	// ⚠️ 这里是「导入更新不落姓名」的修复点之一：算出的新姓/名必须写回 old（r.Member），
	// 不能只在 r 上算一遍、最后还是把合并后的旧对象写库（见下面 changes 处的赋值）。
	rawName := strings.TrimSpace(r.Raw["name"])
	rawSur := strings.TrimSpace(r.Raw["surname"])
	rawGiven := strings.TrimSpace(r.Raw["given_name"])
	// 导出→只改一格：文件里「姓名」和「姓+名」不一致时，按「相对旧记录真正改了哪边」取舍。
	if r.NameMismatch {
		nameChanged := rawName != "" && rawName != old.Name
		partsChanged := rawSur+rawGiven != old.Name
		switch {
		case nameChanged && !partsChanged:
			// 只改了「姓名」→ 按姓名重新拆（丢掉旧的姓/名）
			rawSur, rawGiven = "", ""
			r.Surname, r.GivenName = "", ""
		case partsChanged && !nameChanged:
			// 只改了「姓」或「名」→ 以「姓+名」为准（姓名列是旧值，忽略）
			rawName = rawSur + rawGiven
			r.Name = rawName
			r.Surname, r.GivenName = rawSur, rawGiven
		default:
			// 两边都改且仍不一致 → 以「姓名」为准（与改名前姓名的直觉一致），并提示
			rawSur, rawGiven = "", ""
			r.Surname, r.GivenName = "", ""
			if nameChanged && partsChanged {
				r.Warns = append(r.Warns, "「姓名」与「姓 + 名」都改了且不一致，按「姓名」处理")
			}
		}
	}
	if rawName != "" || rawSur != "" || rawGiven != "" {
		fam := ""
		_ = h.DB.QueryRow(`SELECT value FROM settings WHERE key='family_surname'`).Scan(&fam)
		fam = strings.TrimSpace(fam)
		allowForeign := AllowForeignSurname(h.DB)
		oldSur := strings.TrimSpace(old.Surname)
		switch {
		case r.CompoundApplied && rawSur == "":
			// 复姓「全部应用」：以 analyzeTable 的复姓拆分为准（文件里可能还带着按单姓拆的旧「名」列）
		case rawSur != "" && rawGiven != "":
			// 姓、名都给了：直接采用（validateBasics 已保证与姓名一致）
			r.Surname, r.GivenName = rawSur, rawGiven
		case rawSur != "":
			// 只给了姓：名从「姓名」里去掉姓
			r.Surname = rawSur
			if rawName != "" && strings.HasPrefix(rawName, rawSur) && len([]rune(rawName)) > len([]rune(rawSur)) {
				r.GivenName = strings.TrimPrefix(rawName, rawSur)
			} else {
				r.GivenName = rawName
			}
		case rawGiven != "":
			// 只给了名：姓名去掉名就是姓（外姓也认得出）；否则沿用原姓/本族姓
			if rawName != "" && strings.HasSuffix(rawName, rawGiven) && len([]rune(rawName)) > len([]rune(rawGiven)) {
				r.Surname = strings.TrimSuffix(rawName, rawGiven)
			}
			if r.Surname == "" {
				if allowForeign {
					r.Surname = oldSur
				} else {
					r.Surname = fam
				}
			}
			r.GivenName = rawGiven
		default:
			// 只给了「姓名」：先看复姓是否已由 analyzeTable 拆好，再按原姓/本族姓/首字拆
			rs := []rune(rawName)
			switch {
			case r.Surname != "":
				// 复姓「全部应用」或「全部忽略」：analyzeTable 已把 r.Surname/r.GivenName 拆好
			case fam != "" && strings.HasPrefix(rawName, fam) && len(rs) > len([]rune(fam)):
				r.Surname, r.GivenName = fam, string(rs[len([]rune(fam)):])
			case oldSur != "" && strings.HasPrefix(rawName, oldSur) && len(rs) > len([]rune(oldSur)):
				r.Surname, r.GivenName = oldSur, string(rs[len([]rune(oldSur)):])
			case allowForeign:
				// 外姓入谱开：姓名首字当姓（不能硬套本族姓，否则「陈某某」被吞成「李陈某某」）
				r.Surname, r.GivenName = string(rs[0]), string(rs[1:])
			default:
				// 外姓入谱关：沿用改前逻辑（本族姓 + 整串姓名）
				r.Surname, r.GivenName = fam, rawName
			}
		}
		if r.Surname == "" {
			r.Surname = fam
		}
		r.Name = r.Surname + r.GivenName
		if r.Name != old.Name {
			r.Warns = append(r.Warns, fmt.Sprintf("改名：「%s」→「%s」", old.Name, r.Name))
		}
	} else {
		r.Name, r.Surname, r.GivenName = old.Name, old.Surname, old.GivenName
	}
	r.BranchID = old.BranchID
	r.BranchName = old.Branch
	if r.Gender == 0 {
		r.Gender = old.Gender
	}

	origFatherID, origMotherID, origMotherSpouseID := old.FatherID, old.MotherID, old.MotherSpouseID
	fatherGiven := r.Raw["father_id"] != "" || r.Raw["father_name"] != "" || r.FatherPending != nil
	motherGiven := r.Raw["mother_id"] != "" || r.Raw["mother_name"] != "" || r.MotherPending != nil || r.MotherSpouseName != ""
	// 生母是生父的配偶（同批待关联）：落库后按「父亲 + 姓名」回填，先记下原配偶姓名用来判断是否算改动
	oldMotherSpouseName := ""
	if r.MotherSpouseName != "" && old.MotherSpouseID > 0 {
		_ = h.DB.QueryRow(`SELECT COALESCE(name,'') FROM spouses WHERE id=?`, old.MotherSpouseID).Scan(&oldMotherSpouseName)
	}
	// 父母：只有明确给出引用时才改
	if fatherGiven {
		if r.FatherPending != nil {
			// 本表新增的父亲：插入后回填，先置 0
			old.FatherID = 0
		} else {
			old.FatherID = r.FatherID
		}
	}
	if motherGiven {
		if r.MotherPending != nil {
			old.MotherID = 0
			old.MotherSpouseID = r.MotherSpouseID
		} else if r.MotherID > 0 {
			old.MotherID = r.MotherID
			old.MotherSpouseID = 0
		} else if r.MotherSpouseID > 0 {
			old.MotherSpouseID = r.MotherSpouseID
		}
		// else if r.MotherSpouseName != ""：等 applyImport 落库后按名字回填
	}

	changes := []string{}
	// 姓名写回：updateMemberTx 写库的是 r.Member（合并后的 old 对象），
	// 这里必须把文件中算出的新姓/名落到 old 上；否则前面算得再对，UPDATE 写的还是旧值。
	if r.Name != old.Name {
		// 曾用名与「改名」一致：旧名追加进曾用名；文件里显式给了曾用名则以文件为准（下面的 setStr 覆盖）
		if strings.TrimSpace(r.Raw["former_name"]) == "" {
			old.FormerName = appendFormerName(old.FormerName, old.Name)
		}
		changes = append(changes, "姓名")
		r.OldName = old.Name
		old.Surname, old.GivenName, old.Name = r.Surname, r.GivenName, r.Name
	}
	setStr := func(key, label string, dst *string) {
		v := r.Raw[key]
		if v == "" {
			return
		}
		if *dst != v {
			changes = append(changes, label)
			*dst = v
		}
	}
	setInt := func(key, label string, dst *int) {
		v := r.Raw[key]
		if v == "" {
			return
		}
		n, err := strconv.Atoi(v)
		if err != nil {
			return
		}
		if *dst != n {
			changes = append(changes, label)
			*dst = n
		}
	}
	if r.Raw["generation"] != "" && old.Generation != r.Generation {
		// 世代防御：内纪不允许被导入成 0/负数（保留原值并提示）；外纪允许 0 起编
		newType := old.RecordType
		if v := strings.TrimSpace(r.Raw["record_type"]); v != "" {
			newType = v
		}
		if newType != "外纪" && r.Generation < 1 {
			r.Warns = append(r.Warns, "内纪世代必须 ≥ 1，忽略导入的世代 "+strconv.Itoa(r.Generation)+"（保留原值）")
		} else {
			changes = append(changes, "世代")
			old.Generation = r.Generation
		}
	}
	if r.Gender != old.Gender && r.Raw["gender"] != "" {
		changes = append(changes, "性别")
		old.Gender = r.Gender
	}
	if id := r.BranchID; id > 0 && id != old.BranchID {
		changes = append(changes, "房支")
		old.BranchID = id
		old.Branch = r.BranchName
	}
	setStr("zi", "字", &old.Zi)
	setStr("hao", "号", &old.Hao)
	setStr("generation_word", "字辈", &old.GenerationWord)
	setStr("rank", "排行", &old.Rank)
	setStr("clan_type", "宗法", &old.ClanType)
	setStr("record_type", "类型", &old.RecordType)
	setStr("birth_gregorian", "出生日期", &old.BirthGregorian)
	setStr("birth_lunar", "出生农历", &old.BirthLunar)
	setStr("birth_era", "出生年号", &old.BirthEra)
	setStr("death_gregorian", "去世日期", &old.DeathGregorian)
	setStr("death_lunar", "去世农历", &old.DeathLunar)
	setStr("death_era", "去世年号", &old.DeathEra)
	setStr("native_place", "籍贯", &old.NativePlace)
	setStr("current_place", "现居地", &old.CurrentPlace)
	setStr("title", "头衔", &old.Title)
	setStr("occupation", "职业", &old.Occupation)
	setStr("education", "学历", &old.Education)
	setStr("biography", "生平", &old.Biography)
	setStr("burial_place", "葬地", &old.BurialPlace)
	// 葬地坐标（经度/纬度成对；只给一个能配对旧值也允许，配不齐则整对忽略并提示）
	if v := strings.TrimSpace(r.Raw["burial_lng"]); v != "" || strings.TrimSpace(r.Raw["burial_lat"]) != "" {
		nlng, nlat := old.BurialLng, old.BurialLat
		if v := strings.TrimSpace(r.Raw["burial_lng"]); v != "" {
			if x, ok := parseImportCoord(v, 180); ok {
				nlng = x
			}
		}
		if v := strings.TrimSpace(r.Raw["burial_lat"]); v != "" {
			if x, ok := parseImportCoord(v, 90); ok {
				nlat = x
			}
		}
		if (nlng == 0) != (nlat == 0) {
			r.Warns = append(r.Warns, "葬地经度与纬度需成对填写，该行坐标已忽略")
		} else if nlng != old.BurialLng || nlat != old.BurialLat {
			changes = append(changes, "葬地坐标")
			old.BurialLng, old.BurialLat = nlng, nlat
		}
	}
	setStr("married_out", "出嫁", &old.MarriedOut)
	setStr("former_name", "曾用名", &old.FormerName)
	setStr("phone", "电话", &old.Phone)
	setStr("lineage_side", "归属", &old.LineageSide)
	if v := strings.TrimSpace(r.Raw["lineage_adoption_id"]); v != "" {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil && n >= 0 && n != old.LineageAdoptionID {
			changes = append(changes, "归属房")
			old.LineageAdoptionID = n
		}
	}
	// 归属房按名字（生父的过继关系是同批新增、还没有 id）：先按名字判断是否改动，落库后回填 id
	if r.LineageRoomName != "" {
		curLabel := ""
		if old.LineageAdoptionID > 0 {
			curLabel = loadAdoptionRoomLabels(h.DB)[old.LineageAdoptionID]
		}
		if curLabel != r.LineageRoomName {
			changes = append(changes, "归属房")
		}
	}
	setInt("no_heir", "无嗣", &old.NoHeir)
	setInt("lost_contact", "失联", &old.LostContact)

	// 出生历法：库里空值等价于「公历」，避免导出→导入产生无意义的变更
	if v := r.Raw["birth_calendar"]; v != "" {
		oldCal := old.BirthCalendar
		if oldCal == "" {
			oldCal = "solar"
		}
		if oldCal != v {
			changes = append(changes, "出生历法")
		}
		old.BirthCalendar = v
	}
	if fatherGiven && (origFatherID != old.FatherID) {
		changes = append(changes, "生父")
	}
	if motherGiven && (origMotherID != old.MotherID || origMotherSpouseID != old.MotherSpouseID) {
		changes = append(changes, "生母")
	}
	// 生母写的是生父配偶姓名（同批待关联）：原库没有生母 / 原配偶同名才算改动
	if r.MotherSpouseName != "" && (old.MotherID > 0 || old.MotherSpouseID == 0 || oldMotherSpouseName != r.MotherSpouseName) {
		changes = append(changes, "生母")
	}

	// 日期列里填的是年号纪年（乾隆五十年…）：年号列也跟着改成它，否则会显示按旧日期反推出来的年号。
	if r.BirthEraText != "" && old.BirthEra != r.BirthEraText {
		old.BirthEra = r.BirthEraText
		old.BirthLunar = ""
		old.BirthGanzhi = ""
		changes = append(changes, "出生年号")
	}
	if r.DeathEraText != "" && old.DeathEra != r.DeathEraText {
		old.DeathEra = r.DeathEraText
		old.DeathLunar = ""
		old.DeathGanzhi = ""
		changes = append(changes, "去世年号")
	}

	// 卒年填的是「已故/已逝/失考/不详…」：清掉死亡日期与反推字段，年号记原词。
	// 必须放在 fillLunarInfo 之前，否则年号会被按旧日期反推覆盖（实测「已故」被改回「乾隆五十九」）。
	if r.DeathMark {
		markText := firstNonEmptyStr(r.DeathMarkText, "已故")
		// 原记录已有具体卒年（日期或农历）→ 这是「用已故/失考覆盖具体日期」，必须由用户在确认框里逐条勾选
		hasOldDate := strings.TrimSpace(old.DeathGregorian) != "" || strings.TrimSpace(old.DeathLunar) != ""
		switch {
		case hasOldDate && !r.DeathOverwrite:
			// 没勾选：死亡字段一律不动，只把冲突记下来给前端弹框
			r.DeathConflictOld = firstNonEmptyStr(old.DeathGregorian, old.DeathLunar, old.DeathEra)
			r.Raw["death_era"] = ""
		case strings.TrimSpace(old.DeathGregorian) == "" && strings.TrimSpace(old.DeathLunar) == "" && old.DeathEra == markText:
			// 已经是同一个标记，无需再改
		default:
			old.DeathGregorian = ""
			old.DeathLunar = ""
			old.DeathGanzhi = ""
			old.DeathEra = markText
			changes = append(changes, markText)
		}
	}

	old.Name = old.Surname + old.GivenName
	if old.GenerationWord == "" {
		old.GenerationWord = (&MemberHandler{DB: h.DB}).detectGenerationWordWithPoems(old.GivenName, old.Branch, old.Generation, r.PoemSpecs)
	}
	old.fillLunarInfo()
	// 年号以文件为准：fillLunarInfo 会按日期把年号反推覆盖，
	// 导致「只改年号」的导入看起来成功了、实际被改回去（属主 2026-11-07 反馈）。
	if v := strings.TrimSpace(r.Raw["birth_era"]); v != "" {
		old.BirthEra = v
	}
	if v := strings.TrimSpace(r.Raw["death_era"]); v != "" {
		old.DeathEra = v
	}

	// 过继关系：填了嗣父/养父/嗣祖任一列才整体替换（applyImport 落库）；
	// 与库中一致时不算改动，避免导出文件反复导入永远显示要更新。
	if importAdoptionsFilled(r) {
		want := map[string]int{}
		for _, a := range resolveImportAdoptionsQ(h.DB, r) {
			want[adoptionSig(a.FatherID, a.FatherText, a.Kind)]++
		}
		for _, a := range loadAdoptions(h.DB, r.MemberID) {
			sig := adoptionSig(a.FatherID, a.FatherText, a.Kind)
			if want[sig] > 0 {
				want[sig]--
			} else {
				want[sig] = -1
			}
		}
		for _, n := range want {
			if n != 0 {
				changes = append(changes, "过继关系")
				break
			}
		}
	}

	// 配偶：只新增缺失的（类型留空全部正配；类型可逐个对应）
	if v := r.Raw["spouse_name"]; v != "" {
		sp := parseSpouseRefsEx(v, r.Raw["spouse_type"])
		r.SpouseSonInLawTypes = parseSpouseInLawRefs(v, r.Raw["spouse_son_in_law_type"])
		r.SpouseMode, r.SpouseSummary, r.SpouseWarn = sp.Mode, sp.Summary, sp.Warn
		if sp.Warn != "" {
			r.Warns = append(r.Warns, sp.Warn)
		}
		for i, p := range sp.Names {
			if h.spouseIDOf(r.MemberID, p) == 0 {
				r.SpouseNames = append(r.SpouseNames, p)
				t := "正配"
				if i < len(sp.Types) && sp.Types[i] != "" {
					t = sp.Types[i]
				}
				r.SpouseTypes = append(r.SpouseTypes, t)
				changes = append(changes, "配偶+"+p)
			}
		}
	}

	// 农历/干支是按公历反推出来的派生字段（表里也只读），
	// 它们随日期换算略有出入时不该把这一行判成「有更新」，否则同一份文件反复导入永远显示要更新。
	derived := map[string]bool{"出生农历": true, "去世农历": true, "出生干支": true, "去世干支": true}
	// 年号也是按日期反推的，只有用户在本表里明确填了年号列/年号纪年，才算他的改动
	if r.BirthEraText == "" && strings.TrimSpace(r.Raw["birth_era"]) == "" {
		derived["出生年号"] = true
	}
	if r.DeathEraText == "" && strings.TrimSpace(r.Raw["death_era"]) == "" {
		derived["去世年号"] = true
	}
	seen := map[string]bool{}
	kept := changes[:0]
	for _, c := range changes {
		if derived[c] || seen[c] {
			continue
		}
		seen[c] = true
		kept = append(kept, c)
	}
	changes = kept

	r.SpouseAdd = len(r.SpouseNames)
	if len(changes) == 0 && len(r.SpouseNames) == 0 {
		r.Action = "skip"
		r.Warns = append(r.Warns, "与库中数据一致，无需更新")
	}
	r.Changes = changes
	r.Member = old
	return nil
}

// applyImport 在事务中写入；mode=abort 出错整体回滚，mode=skip 逐行跳过
func (h *MemberIOHandler) applyImport(a *importAnalysis, mode string, uid int, uname string, res *importApplyResult) error {
	tx, err := h.DB.Begin()
	if err != nil {
		return fmt.Errorf("开启事务失败：%w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()

	// 字辈派语（表级列）：先写 generation_words，本事务里后续的字辈检测也能用到
	if len(a.GenerationPoems) > 0 {
		if err := applyGenerationPoemsTx(tx, a.GenerationPoems, res); err != nil {
			return fmt.Errorf("写入字辈派语失败：%w", err)
		}
	}

	// 按世代升序写入，保证本表内父辈先入库
	ordered := make([]*importRow, 0, len(a.Rows))
	for _, r := range a.Rows {
		if r.Action == "create" || r.Action == "update" || r.Action == "skip" {
			ordered = append(ordered, r)
		}
	}
	for i := 1; i < len(ordered); i++ {
		for j := i; j > 0 && ordered[j].Generation < ordered[j-1].Generation; j-- {
			ordered[j], ordered[j-1] = ordered[j-1], ordered[j]
		}
	}

	// 本表新增行 → 新 ID
	newID := map[*importRow]int64{}
	applied := map[*importRow]bool{} // 本轮成功写入的行（过继落库只处理这些）

	handleErr := func(r *importRow, err error) error {
		if mode == "skip" {
			res.ApplyFailures = append(res.ApplyFailures, applyFailure{RowNo: r.RowNo, Name: r.Name, Reason: err.Error()})
			return nil
		}
		return fmt.Errorf("第 %d 行「%s」写入失败：%v", r.RowNo, r.Name, err)
	}

	for _, r := range ordered {
		switch r.Action {
		case "skip":
			res.Skipped++
			continue
		case "create":
			id, err := h.insertMemberTx(tx, r, uid, uname)
			if err != nil {
				if e := handleErr(r, err); e != nil {
					return e
				}
				continue
			}
			newID[r] = id
			applied[r] = true
			r.MemberID = id
			res.Created++
			res.CreatedIDs = append(res.CreatedIDs, id)
			n, err := h.insertSpousesTx(tx, id, r)
			if err != nil {
				if e := handleErr(r, err); e != nil {
					return e
				}
			}
			res.SpouseAdd += n
		case "update":
			if err := h.updateMemberTx(tx, r, uid, uname); err != nil {
				if e := handleErr(r, err); e != nil {
					return e
				}
				continue
			}
			applied[r] = true
			res.Updated++
			res.UpdatedIDs = append(res.UpdatedIDs, r.MemberID)
			n, err := h.insertSpousesTx(tx, r.MemberID, r)
			if err != nil {
				if e := handleErr(r, err); e != nil {
					return e
				}
			}
			res.SpouseAdd += n
		}
	}

	// 回填「本表新增的父母」引用
	for _, r := range a.Rows {
		if r.Action == "error" {
			continue
		}
		if r.FatherPending == nil && r.MotherPending == nil {
			continue
		}
		mid := r.MemberID
		if mid == 0 {
			mid = newID[r]
		}
		if mid == 0 {
			continue
		}
		fid, moid := r.FatherID, r.MotherID
		if r.FatherPending != nil {
			fid = newID[r.FatherPending]
			if fid == 0 {
				if e := handleErr(r, fmt.Errorf("生父「%s」未能插入成功", r.FatherPending.Name)); e != nil {
					return e
				}
				continue
			}
		}
		if r.MotherPending != nil {
			moid = newID[r.MotherPending]
			if moid == 0 {
				if e := handleErr(r, fmt.Errorf("生母「%s」未能插入成功", r.MotherPending.Name)); e != nil {
					return e
				}
				continue
			}
		}
		if _, err := tx.Exec(`UPDATE members SET father_id=?, mother_id=?, mother_spouse_id=? WHERE id=?`,
			fid, moid, r.MotherSpouseID, mid); err != nil {
			if e := handleErr(r, fmt.Errorf("回填父母关系失败：%v", err)); e != nil {
				return e
			}
		}
	}

	// 过继关系落库：事务内重新解析（同批新增的嗣父/养父此时已插入、父母已回填，
	// 同名消歧也能对上）；新建行照单保存，更新行仅在填了嗣父/养父/嗣祖列时整体替换，
	// 没填则保留成员管理里手动维护的关系。
	for _, r := range a.Rows {
		if !applied[r] || !importAdoptionsFilled(r) {
			continue
		}
		mid := r.MemberID
		if mid == 0 {
			mid = newID[r]
		}
		if mid == 0 {
			continue
		}
		saveAdoptionsTx(tx, mid, resolveImportAdoptionsQ(tx, r))
	}

	// 回填「同批生母（生父的配偶）」：生父及其配偶已在本事务里落库，
	// 按「生父 + 配偶姓名」找到 spouses.id，写进成员的 mother_spouse_id。
	for _, r := range a.Rows {
		if r.Action == "error" || r.MotherSpouseName == "" || r.MotherID > 0 || r.MotherPending != nil {
			continue
		}
		if r.Action == "create" && newID[r] == 0 {
			continue
		}
		if r.Action == "update" && !applied[r] {
			continue
		}
		mid := r.MemberID
		if r.Action == "create" {
			mid = newID[r]
		}
		if mid == 0 {
			continue
		}
		fid := r.FatherID
		if r.FatherPending != nil {
			fid = newID[r.FatherPending]
		}
		if fid == 0 && r.Member != nil {
			fid = r.Member.FatherID
		}
		if fid == 0 {
			if e := handleErr(r, fmt.Errorf("生母「%s」无法关联：生父未落库", r.MotherSpouseName)); e != nil {
				return e
			}
			continue
		}
		var sid int64
		err := tx.QueryRow(`SELECT id FROM spouses WHERE member_id=? AND name=? ORDER BY sort_order, id LIMIT 1`,
			fid, r.MotherSpouseName).Scan(&sid)
		if err == sql.ErrNoRows {
			if e := handleErr(r, fmt.Errorf("生母「%s」未找到生父的配偶记录", r.MotherSpouseName)); e != nil {
				return e
			}
			continue
		}
		if err != nil {
			if e := handleErr(r, fmt.Errorf("回填生母（生父配偶）失败：%v", err)); e != nil {
				return e
			}
			continue
		}
		if _, err := tx.Exec(`UPDATE members SET mother_spouse_id=? WHERE id=?`, sid, mid); err != nil {
			if e := handleErr(r, fmt.Errorf("回填生母（生父配偶）失败：%v", err)); e != nil {
				return e
			}
			continue
		}
		r.MotherSpouseID = sid
		res.MotherSpouseLinked++
	}

	// 归属房按名字：生父的过继关系已落库，事务内查 member_adoptions 按名字（+ #N）解析成 id。
	for _, r := range a.Rows {
		if r.Action == "error" || r.LineageRoomName == "" {
			continue
		}
		if r.Action == "create" && newID[r] == 0 {
			continue
		}
		if r.Action == "update" && !applied[r] {
			continue
		}
		mid := r.MemberID
		if r.Action == "create" {
			mid = newID[r]
		}
		if mid == 0 {
			continue
		}
		fid := r.FatherID
		if r.FatherPending != nil {
			fid = newID[r.FatherPending]
		}
		if fid == 0 && r.Member != nil {
			fid = r.Member.FatherID
		}
		if fid == 0 {
			if e := handleErr(r, fmt.Errorf("归属房「%s」无法解析：生父未落库", r.LineageRoomName)); e != nil {
				return e
			}
			continue
		}
		targets, err := adoptionRoomTargetsTx(tx, fid)
		if err != nil {
			if e := handleErr(r, fmt.Errorf("查生父的过继关系失败：%v", err)); e != nil {
				return e
			}
			continue
		}
		hit, ok, ambiguous := matchLineageRoom(targets, r.LineageRoomName)
		if !ok {
			reason := fmt.Sprintf("归属房「%s」未匹配到生父的过继关系", r.LineageRoomName)
			if ambiguous {
				reason += "（同名多个，请写「姓名#序号」）"
			}
			if e := handleErr(r, fmt.Errorf("%s", reason)); e != nil {
				return e
			}
			continue
		}
		if _, err := tx.Exec(`UPDATE members SET lineage_adoption_id=? WHERE id=?`, hit.AdoptionID, mid); err != nil {
			if e := handleErr(r, fmt.Errorf("回填归属房失败：%v", err)); e != nil {
				return e
			}
			continue
		}
		if r.Member != nil {
			r.Member.LineageAdoptionID = hit.AdoptionID
		}
		r.LineageRoomName = ""
		res.LineageRoomsResolved++
	}

	if res.Created == 0 && res.Updated == 0 && res.GenerationPoemAdded == 0 && res.GenerationPoemUpdated == 0 &&
		res.MotherSpouseLinked == 0 && res.LineageRoomsResolved == 0 {
		_ = tx.Rollback()
		committed = true
		if len(res.ApplyFailures) > 0 {
			return fmt.Errorf("全部行都写入失败，已整体回滚：%s", res.ApplyFailures[0].Reason)
		}
		return fmt.Errorf("没有任何行需要写入")
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("提交事务失败：%w", err)
	}
	committed = true
	return nil
}

func (h *MemberIOHandler) insertMemberTx(tx *sql.Tx, r *importRow, uid int, uname string) (int64, error) {
	m := r.Member
	m.Name = m.Surname + m.GivenName
	if err := m.EncryptSensitive(h.EncKey); err != nil {
		return 0, err
	}
	res, err := tx.Exec(`INSERT INTO members (generation, branch, branch_id, surname, given_name, name, zi, hao, generation_word,
		rank, gender, father_id, mother_id, mother_spouse_id, clan_type, record_type, foster_father_id,
		birth_calendar, birth_gregorian, birth_lunar, birth_ganzhi, birth_era, death_gregorian, death_lunar, death_ganzhi, death_era,
		lifespan, native_place, current_place, title, occupation, education, biography, burial_place, burial_lng, burial_lat, portrait, married_out, former_name, phone,
		no_heir, lost_contact, dna_haploid, dna_diploid, dna_mito, lineage_side, lineage_adoption_id)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		m.Generation, m.Branch, m.BranchID, m.Surname, m.GivenName, m.Name, m.Zi, m.Hao, m.GenerationWord,
		m.Rank, m.Gender, m.FatherID, m.MotherID, m.MotherSpouseID, m.ClanType, m.RecordType, m.FosterFatherID,
		m.BirthCalendar, m.BirthGregorian, m.BirthLunar, m.BirthGanzhi, m.BirthEra,
		m.DeathGregorian, m.DeathLunar, m.DeathGanzhi, m.DeathEra, m.Lifespan,
		m.NativePlace, m.CurrentPlace, m.Title, m.Occupation, m.Education, m.Biography,
		m.BurialPlace, m.BurialLng, m.BurialLat, m.Portrait, m.MarriedOut, m.FormerName, m.Phone, m.NoHeir, m.LostContact,
		m.DNAHaploid, m.DNADiploid, m.DNAMito, m.LineageSide, m.LineageAdoptionID)
	if err != nil {
		return 0, err
	}
	id, _ := res.LastInsertId()
	m.ID = id
	// 版本快照（插入后的明文快照）
	snap := *m
	plain := snap
	if err := plain.DecryptSensitive(h.EncKey); err == nil {
		snap = plain
	}
	if err := recordVersionTx(tx, "member", id, snap, uid, uname, "导入新增"); err != nil {
		return 0, err
	}
	return id, nil
}

func (h *MemberIOHandler) updateMemberTx(tx *sql.Tx, r *importRow, uid int, uname string) error {
	m := r.Member
	if err := m.EncryptSensitive(h.EncKey); err != nil {
		return err
	}
	_, err := tx.Exec(`UPDATE members SET generation=?, branch=?, branch_id=?, surname=?, given_name=?, name=?, zi=?, hao=?, generation_word=?,
		rank=?, gender=?, father_id=?, mother_id=?, mother_spouse_id=?, clan_type=?, record_type=?, foster_father_id=?,
		birth_calendar=?, birth_gregorian=?, birth_lunar=?, birth_ganzhi=?, birth_era=?, death_gregorian=?, death_lunar=?, death_ganzhi=?, death_era=?,
		lifespan=?, native_place=?, current_place=?, title=?, occupation=?, education=?, biography=?, burial_place=?, burial_lng=?, burial_lat=?, portrait=?, married_out=?, former_name=?, phone=?,
		no_heir=?, lost_contact=?, dna_haploid=?, dna_diploid=?, dna_mito=?, lineage_side=?, lineage_adoption_id=?, updated_at=CURRENT_TIMESTAMP
		WHERE id=?`,
		m.Generation, m.Branch, m.BranchID, m.Surname, m.GivenName, m.Name, m.Zi, m.Hao, m.GenerationWord,
		m.Rank, m.Gender, m.FatherID, m.MotherID, m.MotherSpouseID, m.ClanType, m.RecordType, m.FosterFatherID,
		m.BirthCalendar, m.BirthGregorian, m.BirthLunar, m.BirthGanzhi, m.BirthEra,
		m.DeathGregorian, m.DeathLunar, m.DeathGanzhi, m.DeathEra, m.Lifespan,
		m.NativePlace, m.CurrentPlace, m.Title, m.Occupation, m.Education, m.Biography,
		m.BurialPlace, m.BurialLng, m.BurialLat, m.Portrait, m.MarriedOut, m.FormerName, m.Phone, m.NoHeir, m.LostContact,
		m.DNAHaploid, m.DNADiploid, m.DNAMito, m.LineageSide, m.LineageAdoptionID, m.ID)
	if err != nil {
		return err
	}
	// 姓名变了 → 同步同名登录账号（与「改名」applyRename 一致；账号名冲突不阻断导入）
	if r.OldName != "" && r.OldName != m.Name {
		_, _ = tx.Exec(`UPDATE users SET username=? WHERE username=?`, m.Name, r.OldName)
	}
	snap := *m
	if err := snap.DecryptSensitive(h.EncKey); err != nil {
		snap = *m
	}
	return recordVersionTx(tx, "member", m.ID, snap, uid, uname, "导入修改")
}

func (h *MemberIOHandler) insertSpousesTx(tx *sql.Tx, memberID int64, r *importRow) (int, error) {
	n := 0
	// 所属成员性别：只有女性成员（女儿）的配偶才保留 son_in_law_type
	var ownerGender int
	_ = tx.QueryRow(`SELECT COALESCE(gender,0) FROM members WHERE id=?`, memberID).Scan(&ownerGender)
	// 婚次：导入的配偶按 CSV 里的先后顺序接在已有婚次之后（第 N 任）
	var maxOrder int
	_ = tx.QueryRow(`SELECT COALESCE(MAX(sort_order),0) FROM spouses WHERE member_id=?`, memberID).Scan(&maxOrder)
	for i, name := range r.SpouseNames {
		var exists int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM spouses WHERE member_id=? AND name=?`, memberID, name).Scan(&exists); err != nil {
			return n, err
		}
		if exists > 0 {
			continue
		}
		surname, given := "", name
		if rs := []rune(name); len(rs) > 1 {
			surname = string(rs[0])
			given = string(rs[1:])
		}
		typ := ""
		if i < len(r.SpouseTypes) {
			typ = r.SpouseTypes[i]
		}
		if typ == "" {
			typ = r.SpouseType
		}
		if typ == "" {
			typ = "正配"
		}
		sil := ""
		if i < len(r.SpouseSonInLawTypes) {
			sil = normalizeSonInLawType(r.SpouseSonInLawTypes[i])
		}
		if ownerGender == 2 {
			// 配偶类型列直接写 入赘/招赘/嫖赘/由聘子/女婿（普通出嫁）时，归到 son_in_law_type，
			// 名分仍固定「正配」（与成员页配偶弹窗口径一致）
			if sil == "" && typ != "正配" && typ != "继配" && typ != "侧室" {
				if v := normalizeSonInLawType(typ); v != "" {
					sil = v
					typ = "正配"
				}
			}
		} else {
			sil = ""
		}
		maxOrder++
		if _, err := tx.Exec(`INSERT INTO spouses (member_id, surname, given_name, name, type, sort_order, son_in_law_type) VALUES (?,?,?,?,?,?,?)`,
			memberID, surname, given, name, typ, maxOrder, sil); err != nil {
			return n, err
		}
		n++
	}
	// 名分优先：导入后按 (名分, 婚次, id) 把该成员配偶统一编号 1..N，
	// 保证「正配排最前」且婚次与显示顺序一致（例如 CSV 里继配写在正配前面）。
	if n > 0 {
		if err := reorderSpousesTx(tx, memberID, 0, 0); err != nil {
			return n, err
		}
	}
	return n, nil
}

// splitImportList 按中英文逗号/顿号/分号/竖线拆分单元格
func splitImportList(s string) []string {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	out := []string{}
	for _, part := range strings.FieldsFunc(s, func(ru rune) bool {
		return ru == '、' || ru == '，' || ru == ',' || ru == ';' || ru == '；' || ru == '|'
	}) {
		p := strings.TrimSpace(part)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

// splitSpouseTypeSuffix 拆出「王氏（正配）」这种带类型的写法
func splitSpouseTypeSuffix(p string) (name, typ string) {
	p = strings.TrimSpace(p)
	for _, pair := range [][2]string{{"（", "）"}, {"(", ")"}} {
		open, closeCh := pair[0], pair[1]
		if strings.HasSuffix(p, closeCh) {
			if i := strings.LastIndex(p, open); i > 0 {
				return strings.TrimSpace(p[:i]), strings.TrimSpace(p[i+len(open) : len(p)-len(closeCh)])
			}
		}
	}
	return p, ""
}

// spouseParseResult 配偶两列解析结果（名称、最终类型、解析方式与给前端看的摘要）
type spouseParseResult struct {
	Names   []string
	Types   []string
	Mode    string // default=类型留空全部正配 / mapped=逐位对应 / single=只填一个套用全部 / mismatch=数量不一致回退默认 / inline=姓名后括注 / ''
	Summary string // 预览/结果摘要：配偶类型怎么解析的
	Warn    string // 数量对不上时的警告（不阻断导入）
}

// parseSpouseInLawRefs 解析「配偶婚配」列（与配偶姓名同序）：每项归一为
// 女婿/入赘/招赘/嫖赘/由聘子，空或未知 → ""（不改库，按普通出嫁显示）。
// 项数与配偶数一致 → 逐个对应；只写一项 → 全部套用；否则全部留空。
func parseSpouseInLawRefs(namesRaw, valuesRaw string) []string {
	names := splitImportList(namesRaw)
	if len(names) == 0 {
		return nil
	}
	vals := splitImportList(valuesRaw)
	out := make([]string, len(names))
	for i := range names {
		raw := ""
		if len(vals) == len(names) {
			raw = vals[i]
		} else if len(vals) == 1 {
			raw = vals[0]
		}
		out[i] = normalizeSonInLawType(raw)
	}
	return out
}

// parseSpouseRefs 兼容旧调用：只要姓名与最终类型。
func parseSpouseRefs(namesRaw, typesRaw string) (names, types []string) {
	r := parseSpouseRefsEx(namesRaw, typesRaw)
	return r.Names, r.Types
}

// parseSpouseRefsEx 解析配偶姓名 + 配偶类型两列（2026-12-27 Issue #4）：
//   - 多个配偶用 、，,;；| 分隔；姓名后带（正配）类型优先；
//   - 配偶类型列留空 → **全部按「正配」**（不再默认第二任以后为继配）；
//   - 类型列项数 == 配偶数 → 逐个对应（如「正配、继配」）；
//   - 类型列只填 1 个 → 全部用该类型；
//   - 数量对不上 → 给出警告并回退默认「正配」（不阻断导入）。
func parseSpouseRefsEx(namesRaw, typesRaw string) spouseParseResult {
	parts := splitImportList(namesRaw)
	if len(parts) == 0 {
		return spouseParseResult{}
	}
	typeList := splitImportList(typesRaw)
	mismatch := false
	switch {
	case len(typeList) == 0:
		// 类型列留空：全部默认正配（是否带姓名后括注在下面统计）
	case len(typeList) == len(parts):
		// 逐位对应
	case len(typeList) == 1 && len(parts) > 1:
		// 只写一个：全部套用
	default:
		mismatch = true
	}
	res := spouseParseResult{}
	inlineCount := 0
	seen := map[string]bool{}
	for i, part := range parts {
		name, inlineType := splitSpouseTypeSuffix(part)
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		typ := inlineType
		if typ != "" {
			inlineCount++
		}
		if typ == "" {
			switch {
			case mismatch:
				// 数量对不上：回退默认
				typ = "正配"
			case len(typeList) == 0:
				typ = "正配"
			case len(typeList) == len(parts) && i < len(typeList):
				typ = typeList[i]
			case len(typeList) == 1:
				typ = typeList[0]
			default:
				typ = "正配"
			}
		}
		if typ == "" {
			typ = "正配"
		}
		res.Names = append(res.Names, name)
		res.Types = append(res.Types, typ)
	}
	if len(res.Names) == 0 {
		return res
	}
	joined := strings.Join(res.Types, "、")
	switch {
	case mismatch:
		res.Mode = "mismatch"
		res.Summary = fmt.Sprintf("配偶 %d 位：类型列 %d 项与配偶数不一致 → 已回退默认「正配」（%s）", len(res.Names), len(typeList), joined)
		res.Warn = fmt.Sprintf("配偶类型填了 %d 项，与配偶 %d 位数量不一致，已回退为默认「正配」导入（不阻断）", len(typeList), len(res.Names))
	case len(typeList) == 0 && inlineCount == 0:
		res.Mode = "default"
		res.Summary = fmt.Sprintf("配偶 %d 位：类型列留空 → 全部按默认「正配」（%s）", len(res.Names), joined)
	case len(typeList) == 0:
		res.Mode = "inline"
		res.Summary = fmt.Sprintf("配偶 %d 位：姓名后括注类型优先，其余按默认「正配」（%s）", len(res.Names), joined)
	case len(typeList) == 1 && len(parts) > 1:
		res.Mode = "single"
		res.Summary = fmt.Sprintf("配偶 %d 位：类型只填 1 个「%s」→ 全部套用该类型（%s）", len(res.Names), typeList[0], joined)
	default:
		res.Mode = "mapped"
		extra := ""
		if inlineCount > 0 {
			extra = "，姓名后括注优先"
		}
		res.Summary = fmt.Sprintf("配偶 %d 位：类型与位次一一对应%s（%s）", len(res.Names), extra, joined)
	}
	return res
}

func recordVersionTx(tx *sql.Tx, entityType string, entityID int64, snapshot interface{}, changedBy int, changedByName, note string) error {
	b, err := json.Marshal(snapshot)
	if err != nil {
		return err
	}
	if note == "" {
		note = "修改"
	}
	var n int
	if err := tx.QueryRow(`SELECT COALESCE(MAX(version_no),0) FROM entity_versions WHERE entity_type=? AND entity_id=?`,
		entityType, entityID).Scan(&n); err != nil {
		return err
	}
	_, err = tx.Exec(`INSERT INTO entity_versions
		(entity_type, entity_id, version_no, snapshot, changed_by, changed_by_name, note)
		VALUES (?,?,?,?,?,?,?)`,
		entityType, entityID, n+1, string(b), changedBy, changedByName, note)
	return err
}

// memberLite 检查/导入共用的成员轻量索引
type memberLite struct {
	ID         int64
	Name       string
	Generation int
	Gender     int
	FatherID   int64
	MotherID   int64
	BranchID   int64
	RecordType string
	Birth      string
	Death      string
}

func loadMemberLite(db *sql.DB) (map[int64]*memberLite, error) {
	rows, err := db.Query(`SELECT id, COALESCE(name,''), COALESCE(generation,1), COALESCE(gender,1),
		COALESCE(father_id,0), COALESCE(mother_id,0), COALESCE(branch_id,0), COALESCE(record_type,''),
		COALESCE(birth_gregorian,''), COALESCE(death_gregorian,'')
		FROM members ORDER BY generation, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]*memberLite{}
	for rows.Next() {
		m := &memberLite{}
		if err := rows.Scan(&m.ID, &m.Name, &m.Generation, &m.Gender, &m.FatherID, &m.MotherID,
			&m.BranchID, &m.RecordType, &m.Birth, &m.Death); err != nil {
			return nil, err
		}
		out[m.ID] = m
	}
	return out, rows.Err()
}

// fetchImportMemberRow 读取成员整行（含敏感字段/标记，导入更新合并用）
func fetchImportMemberRow(db *sql.DB, id int64) (*Member, error) {
	var m Member
	err := db.QueryRow(`SELECT id, COALESCE(generation,1), COALESCE(branch,''), COALESCE(branch_id,0),
		COALESCE(surname,''), COALESCE(given_name,''), COALESCE(name,''), COALESCE(zi,''), COALESCE(hao,''),
		COALESCE(generation_word,''), COALESCE(rank,''), COALESCE(gender,1),
		COALESCE(father_id,0), COALESCE(mother_id,0), COALESCE(mother_spouse_id,0),
		COALESCE(clan_type,''), COALESCE(record_type,''), COALESCE(foster_father_id,0),
		COALESCE(birth_calendar,'solar'), COALESCE(birth_gregorian,''), COALESCE(birth_lunar,''),
		COALESCE(birth_ganzhi,''), COALESCE(birth_era,''),
		COALESCE(death_gregorian,''), COALESCE(death_lunar,''), COALESCE(death_ganzhi,''), COALESCE(death_era,''),
		COALESCE(lifespan,0), COALESCE(native_place,''), COALESCE(current_place,''), COALESCE(title,''),
		COALESCE(occupation,''), COALESCE(education,''), COALESCE(biography,''), COALESCE(burial_place,''),
		COALESCE(burial_lng,0), COALESCE(burial_lat,0),
		COALESCE(portrait,''), COALESCE(married_out,''), COALESCE(former_name,''), COALESCE(phone,''),
		COALESCE(no_heir,0), COALESCE(lost_contact,0),
		COALESCE(dna_haploid,''), COALESCE(dna_diploid,''), COALESCE(dna_mito,''),
		COALESCE(lineage_side,''), COALESCE(lineage_adoption_id,0)
		FROM members WHERE id = ?`, id).Scan(&m.ID, &m.Generation, &m.Branch, &m.BranchID,
		&m.Surname, &m.GivenName, &m.Name, &m.Zi, &m.Hao, &m.GenerationWord, &m.Rank, &m.Gender,
		&m.FatherID, &m.MotherID, &m.MotherSpouseID, &m.ClanType, &m.RecordType, &m.FosterFatherID,
		&m.BirthCalendar, &m.BirthGregorian, &m.BirthLunar, &m.BirthGanzhi, &m.BirthEra,
		&m.DeathGregorian, &m.DeathLunar, &m.DeathGanzhi, &m.DeathEra, &m.Lifespan,
		&m.NativePlace, &m.CurrentPlace, &m.Title, &m.Occupation, &m.Education, &m.Biography,
		&m.BurialPlace, &m.BurialLng, &m.BurialLat, &m.Portrait, &m.MarriedOut, &m.FormerName, &m.Phone,
		&m.NoHeir, &m.LostContact, &m.DNAHaploid, &m.DNADiploid, &m.DNAMito, &m.LineageSide, &m.LineageAdoptionID)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &m, nil
}
