package handler

import (
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"

	dbpkg "familytree/internal/db"

	"github.com/gin-gonic/gin"
)

const (
	chuiZhuStep = 4 // 边界世代间隔（1→5→9→13→17…，每隔 4 世「一提」）
	chuiZhuGens = 5 // 每页 5 世（五世一图，横版，世代自上而下）
)

// ChuiZhuSpouse 行传中配偶一列（配 / 繼配 / 側室；女儿配偶 適 / 入赘）
type ChuiZhuSpouse struct {
	ID            int64  `json:"id"`
	Name          string `json:"name"`           // 传统写法：王氏（默认关时用）
	PersonalName  string `json:"personal_name"`  // 本人姓名：王秀兰（谱书「配偶名稱」开关打开时用；数据里只写「王氏」也能拼出全名）
	Rel           string `json:"rel"`            // 行传关系字：配 / 繼配 / 側室；女儿配偶 適（入赘保留「入赘」）
	ChartRel      string `json:"chart_rel"`      // 五世一图（世系图）关系字：女儿配偶 女婿 / 入赘（老口径，行传改 適 后仍保持）
	Type          string `json:"type"`           // 原值：正配/继配/侧室（供前端按母亲分组时认「正配」；显示仍用 rel）
	MaritalStatus string `json:"marital_status"` // 婚姻状态（原值：""/在婚/丧偶/离婚/改嫁/未详）
	MaritalMark   string `json:"marital_mark"`   // 显示括注：卒 / 离 / 改适 / 未详 / 空
	SortOrder     int    `json:"sort_order"`     // 婚次（第 N 任）
	BirthDeath    string `json:"birth_death"`    // 生X卒Y
	Bio           string `json:"bio"`            // 生平条目正文
	// 女儿配偶的「入赘 / 女婿」标记：""=未标 / 入赘 / 女婿（谱书行传在关系字后括注：配 某（入赘）、赘婿某）
	SonInLawType string `json:"son_in_law_type"`
}

// ChuiZhuMember 垂珠体单个成员
type ChuiZhuMember struct {
	ID              int64           `json:"id"`
	Name            string          `json:"name"`
	Gender          int             `json:"gender"` // 1=男 / 2=女（行传按生母分组只对男性成员做；女性成员沿用旧口径）
	Rel             string          `json:"rel"`    // 關係格：長子/次子/三子…（父僅一子作「子」）
	Rank            string          `json:"rank"`
	Zihao           string          `json:"zihao"`
	BirthDeath      string          `json:"birth_death"`
	BirthDeathShort string          `json:"birth_death_short"` // 圖上生卒簡式（只到年）
	Spouse          string          `json:"spouse"`
	Burial          string          `json:"burial"`
	Children        string          `json:"children"`     // 生子N
	Sons            []ChuiZhuSon    `json:"sons"`         // 诸子（名 + id，供图上列名/跳转）
	Daughters       []ChuiZhuSon    `json:"daughters"`    // 女儿（行传按生母分组时「生女N」用；五世图仍只列子）
	Bio             string          `json:"bio"`          // 生平展示文本（行传用；与 /members 的 biography 同口径）
	Biography       string          `json:"biography"`    // 生平展示文本（与 /members 的 biography 同字段名，供各视图统一读取）
	Spouses         []ChuiZhuSpouse `json:"spouses"`      // 行传中配偶各占一列
	Span            int             `json:"span"`         // 横向宽度权重（页内叶子数）
	NoHeir          int             `json:"no_heir"`      // 无嗣
	LostContact     int             `json:"lost_contact"` // 迁居外地失联
	BirthKnown      bool            `json:"birth_known"`
	DeathKnown      bool            `json:"death_known"`
	BurialKnown     bool            `json:"burial_known"`
	// Deceased 已故：death_gregorian / death_lunar / death_ganzhi / death_era 任一有值，
	// 含「已故 / 已逝 / 失考」等标记（与前端 utils/deceased.js、后端 aliveCondSQL 同口径）。
	// 谱书行传据此只给已故者加「公諱 / 諱」——在世者绝不可加。
	Deceased bool `json:"deceased"`
	// NeverMarried 未嫁而卒：女性 + 已故 + 无配偶记录 + 无子女（含亲生/挂名/过继）→ 行传正文注「未字」。
	// 拿不准（在世、有配偶、有子女）一律 false，不猜。
	NeverMarried      bool                `json:"never_married"`
	BirthStr          string              `json:"birth_str"`                  // 已格式化生（如「生雍正十年…」），未詳為空
	DeathStr          string              `json:"death_str"`                  // 已格式化殊（如「殊民國十年」），未詳為空
	Adopt             string              `json:"adopt"`                      // 出繼/入繼/養子/嗣孫 說明（嗣父、養父、嗣祖）
	AdoptSons         string              `json:"adopt_sons"`                 // 本人是嗣父/養父/嗣祖：嗣子某某、養子某某、嗣孫某某
	AdoptChildren     string              `json:"adopt_children"`             // 承嗣子计数：嗣子N／养子N
	AdoptSonList      []ChuiZhuSon        `json:"adopt_son_list"`             // 承嗣子列表（名 + id + 关系 id/稳定键）
	AdoptSunChildren  string              `json:"adopt_sun_children"`         // 承嗣孙计数：嗣孙N（嗣祖关系，不重挂树）
	AdoptSunList      []ChuiZhuSon        `json:"adopt_sun_list"`             // 承嗣孙列表（名 + id + 关系 id/稳定键）
	AdoptNote         string              `json:"adopt_note"`                 // 行传末列文案：名下承嗣（兼祧子/嗣子/养子/嗣孙）；空=不出这一列
	AdoptNoteList     []ChuiZhuAdoptEntry `json:"adopt_note_list"`            // 行传末列结构化明细（与 AdoptNote 同口径）
	AdoptRelID        int64               `json:"adopt_rel_id,omitempty"`     // 本人这段出继/入继/嗣孙对应的 member_adoptions.id
	AdoptRelKey       string              `json:"adopt_rel_key,omitempty"`    // 本人这段过继关系的稳定键
	UID               string              `json:"uid"`                        // 渲染用唯一键（出繼副本與本人同 id）
	OutCopy           bool                `json:"out_copy"`                   // 生父欄的「出繼」副本：只寫一句出繼說明
	LineageSide       string              `json:"lineage_side"`               // 兼容字段：兼祧子女归属（生父/嗣父）
	LineageAdoptionID int64               `json:"lineage_adoption_id"`        // 兼祧子女按房归属（0=本房，>0=member_adoptions.id）
	DirectAncestor    bool                `json:"direct_ancestor,omitempty"`  // 房支外补的直系祖先（include_ancestors=1 时）
	ChildSortOrder    *int                `json:"child_sort_order,omitempty"` // 只读：生父名下手动长幼序（详情页拖动保存）
	hangParentID      int64               `json:"-"`                          // 实际挂靠父（建树后赋值；仅排序用，不返回前端）
}

// ChuiZhuSon 垂珠体图上「生子N」下要列的某个儿子
type ChuiZhuSon struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	RelID  int64  `json:"rel_id,omitempty"`  // 过继关系 id（仅承嗣子/嗣孙条目带；生子不填）
	RelKey string `json:"rel_key,omitempty"` // 过继关系稳定键
	// 生母归属：该子女母亲的配偶条目 id（父亲 spouses.id）；0=未记。
	// 只对「诸子/女儿」填；承嗣子/嗣孙列表不填。行传据此把子女分到各位配偶名下。
	MotherSpouseID int64 `json:"mother_spouse_id,omitempty"`
}

// ChuiZhuAdoptEntry 行传末列「名下承嗣」一条：兼祧子 / 嗣子 / 养子 / 嗣孙。
// 口径（与本人出继正文 adopt 分开，不重复）：
//   - 只挂在承嗣方（父/祖辈）本人那一格；
//   - 兼祧子 = 被过继者有多位嗣父（每位嗣父名下都列一条「兼祧子 X」）；
//   - 嗣子 = 单嗣父；养子 = 养父（含老写法义父）；嗣孙 = 嗣祖。
type ChuiZhuAdoptEntry struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	Kind   string `json:"kind"`             // 兼祧子 / 嗣子 / 养子 / 嗣孙
	RelID  int64  `json:"rel_id,omitempty"` // member_adoptions.id
	RelKey string `json:"rel_key,omitempty"`
}

// ChuiZhuGeneration 一个世代（横排）
type ChuiZhuGeneration struct {
	Gen     int             `json:"gen"`
	Members []ChuiZhuMember `json:"members"`
}

// ChuiZhuPage 一页（五世一图：一位「提」头 + 其后代四世）
type ChuiZhuPage struct {
	PageIndex   int                 `json:"page_index"`
	HeadID      int64               `json:"head_id"`
	HeadName    string              `json:"head_name"`
	StartGen    int                 `json:"start_gen"`   // 头所在世（最上排）
	EndGen      int                 `json:"end_gen"`     // 最下排世（头世+4）
	Generations []ChuiZhuGeneration `json:"generations"` // 5 个横排，第一排仅头一人
}

// ChuiZhuResponse 垂珠体全部页面（连续滚动，一次返回）
type ChuiZhuResponse struct {
	TotalPages int             `json:"total_pages"`
	Ancestors  []ChuiZhuMember `json:"ancestors"` // 外纪（暂不渲染）
	Pages      []ChuiZhuPage   `json:"pages"`
}

type chuiZhuNode struct {
	id, generation, gender, fatherID, motherID          int64
	motherSpouseID                                      int64 // 归一到「父亲的配偶条目 id」（0=未记/无法归属），行传按配偶分组用
	givenName, name, surname, zi, hao, rank, recordType string
	famSurname                                          string // 本族姓（settings.family_surname）：只用于判断「是不是外姓」，不外显
	clanType                                            string
	birth, death, burial                                string
	birthLunar, birthGanzhi, birthEra                   string
	deathLunar, deathGanzhi, deathEra                   string
	birthHour, deathHour, birthCal, deathCal            string // 时辰与显示历（lunar/solar）
	noHeir, lostContact                                 int
	lifespan                                            int // 享年（虚岁）；行传生卒后补「寿XX岁」用
	bioRaw                                              string
	bio                                                 string
	rel                                                 string // 長子/次子/…
	spouses                                             []chuiZhuSpouse
	children                                            []*chuiZhuNode
	span                                                int
	adopt                                               string              // 出继/入继/养子/嗣孙 说明文字（谱书行传用）
	adoptSons                                           string              // 本人是嗣父/养父/嗣祖时：嗣子某某、养子某某、嗣孙某某
	adoptNote                                           string              // 行传末列：名下承嗣（兼祧子/嗣子/养子/嗣孙）文案；空=不出列
	adoptNoteList                                       []ChuiZhuAdoptEntry // 行传末列结构化明细
	adoptRelID                                          int64               // 本人这段过继关系 id（同色配对用）
	adoptRelKey                                         string              // 本人这段过继关系稳定键
	uid                                                 string              // 渲染用唯一键（出继副本与本人同 id）
	lineageSide                                         string              // 兼容字段：兼祧子女归属（生父/嗣父）
	lineageAdoptionID                                   int64               // 兼祧子女按房归属（0=本房，>0=member_adoptions.id）
	outCopy                                             bool                // 生父栏里的「出继」副本：只写一句出继说明
	adoptedIn                                           bool                // 本人是被这一家过继/收养进来的（算嗣子/养子，不算生子）
	adoptedAsZu                                         bool                // 生父在谱外时挂到承嗣祖辈名下的嗣孙（挂树用；不改世代）
	birthOut                                            bool                // 生父在谱外（father_id=0 且有 birthFatherText）；用于嗣祖「收养」口径
	birthFatherText                                     string              // 入继：生父在谱外的文本
	jianTiao                                            bool                // 兼祧：本人有多位嗣父
	jianTiaoSons                                        []ChuiZhuSon        // 兼祧承嗣子（显示用：挂到每位嗣父名下）
	adoptSunSons                                        []ChuiZhuSon        // 嗣孙：挂到承嗣祖辈名下显示（不重挂树、不改世代）
	ruzhui                                              bool                // 入赘/招赘（clan_type=入赘/招赘）：不作始祖/房祖、挂岳父
	chuzhui                                             bool                // 出赘（clan_type=出赘）：本姓男子出赘外族，不作始祖/房祖、不挂岳父
	wifeID                                              int64               // 入赘者的妻（据子女 mother_id 推断；0=未知）
	directAncestor                                      bool                // 房支外补的直系祖先（include_ancestors 时）
	childSortOrder                                      *int                // 生父名下手动长幼序（member_child_order）
	hangParentID                                        int64               // 实际挂靠父（建树后赋值；手动序只在同挂靠父内比较）
	hasChildrenByMother                                 bool                // 有子女以她为生母（mother_id；用于「未字」判定）
}

// parentID 挂树用的上辈：有生父取生父，无生父时取生母（女性成员「生女儿」、女儿系）
func (n *chuiZhuNode) parentID() int64 {
	if n == nil {
		return 0
	}
	if n.fatherID > 0 {
		return n.fatherID
	}
	return n.motherID
}

type chuiZhuSpouse struct {
	id                                int64
	surname, givenName, name, typ     string
	birth, death, burial              string
	birthLunar, birthGanzhi, birthEra string
	deathLunar, deathGanzhi, deathEra string
	birthHour, deathHour, birthCal    string
	deathCal                          string
	bio                               string
	maritalStatus                     string
	sortOrder                         int
	sonInLawType                      string // 女儿配偶：入赘 / 女婿 / ""（仅女性成员的配偶有意义）
}

// ListChuiZhu 组装苏氏垂珠体（横版，五世一提，世代自上而下，人从右往左）
// GET /api/members/chuizhu
// 结构：始祖页 = 世1~5；之后第5世每人单独一页（自己排第一、后代排 6/7/8/9 世）；
// 第9世每人再单独一页（9~13世），以此类推（边界世代 1,5,9,13,17…）
func (h *MemberHandler) ListChuiZhu(c *gin.Context) {
	// 家族设置：苏氏垂珠体是否显示女儿（默认开；女儿只显示到配偶，不列其子女）
	showDaughters := true
	{
		var v string
		if err := h.DB.QueryRow(`SELECT COALESCE((SELECT value FROM settings WHERE key = 'chuizhu_show_daughters'), '1')`).Scan(&v); err == nil {
			showDaughters = v != "0"
		}
	}
	// 家族设置：日期显示口径三态（auto 按各人记录 / solar 全公历 / lunar 全农历，只影响显示）
	dateDisplayMode := DateDisplayMode(h.DB)
	// 本族姓：行传/垂珠体传统上只写「名」（姓是共用的）。外姓成员若也只写名，
	// 谱书上就看不出他姓什么 → 这类成员改写全名（见 chuiZhuName）。
	famSurname := ""
	_ = h.DB.QueryRow(`SELECT COALESCE((SELECT value FROM settings WHERE key = 'family_surname'), '')`).Scan(&famSurname)
	famSurname = strings.TrimSpace(famSurname)

	bcond, bargs := BranchScope(c, h.DB, "branch_id")
	// 世系视图传 include_ancestors=1：房支范围外补直系祖先链（单线到始祖）
	scopeIDs, ancestorIDs := branchScopeWithAncestors(c, h.DB)
	if len(ancestorIDs) > 0 {
		ids := append([]int64{}, scopeIDs...)
		for id := range ancestorIDs {
			ids = append(ids, id)
		}
		bargs = make([]interface{}, len(ids))
		for i, id := range ids {
			bargs[i] = id
		}
		bcond = "id IN " + sqlInPlaceholders(len(ids))
	}
	mq := `SELECT id, generation, surname, given_name, name, zi, hao, rank, gender, father_id, COALESCE(mother_id,0), COALESCE(mother_spouse_id,0),
		COALESCE(record_type,''), COALESCE(clan_type,''), COALESCE(birth_gregorian,''), COALESCE(death_gregorian,''), COALESCE(burial_place,''),
		COALESCE(birth_lunar,''), COALESCE(birth_ganzhi,''), COALESCE(birth_era,''),
		COALESCE(death_lunar,''), COALESCE(death_ganzhi,''), COALESCE(death_era,''),
		COALESCE(birth_hour,''), COALESCE(death_hour,''), COALESCE(birth_calendar,'lunar'), COALESCE(death_calendar,'lunar'),
		COALESCE(no_heir,0), COALESCE(lost_contact,0), COALESCE(lifespan,0), COALESCE(biography,''),
		COALESCE(lineage_side,''), COALESCE(lineage_adoption_id,0)
		FROM members`
	if bcond != "" {
		mq += " WHERE " + bcond
	}
	mq += " ORDER BY generation, id"
	rows, err := h.DB.Query(mq, bargs...)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	defer rows.Close()

	var nodes []*chuiZhuNode
	byID := map[int64]*chuiZhuNode{}
	for rows.Next() {
		n := &chuiZhuNode{}
		if err := rows.Scan(&n.id, &n.generation, &n.surname, &n.givenName, &n.name, &n.zi, &n.hao, &n.rank, &n.gender, &n.fatherID, &n.motherID, &n.motherSpouseID, &n.recordType, &n.clanType, &n.birth, &n.death, &n.burial,
			&n.birthLunar, &n.birthGanzhi, &n.birthEra, &n.deathLunar, &n.deathGanzhi, &n.deathEra,
			&n.birthHour, &n.deathHour, &n.birthCal, &n.deathCal,
			&n.noHeir, &n.lostContact, &n.lifespan, &n.bioRaw, &n.lineageSide, &n.lineageAdoptionID); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		n.directAncestor = ancestorIDs[n.id]
		nodes = append(nodes, n)
		byID[n.id] = n
		n.famSurname = famSurname
	}
	// 「未字」判定用：谁作为生母有子女（mother_id；在过继改挂与树重挂之前按原始数据记）。
	for _, n := range nodes {
		if n.motherID > 0 {
			if m := byID[n.motherID]; m != nil {
				m.hasChildrenByMother = true
			}
		}
	}
	// 入赘/赘婿：标记 + 推断妻（用子女的 mother_id；在过继改挂之前算，取原始父母关系）
	ruzhuiWives := inferRuzhuiWives(byID)
	for id, n := range byID {
		n.ruzhui = isRuzhuiClanType(n.clanType)
		n.chuzhui = isChuzhuiClanType(n.clanType)
		if wid, ok := ruzhuiWives[id]; ok {
			n.wifeID = wid
		}
	}

	spq := `SELECT id, member_id, COALESCE(surname,''), COALESCE(given_name,''), COALESCE(name,''), COALESCE(type,''),
		COALESCE(birth_gregorian,''), COALESCE(death_gregorian,''),
		COALESCE(birth_lunar,''), COALESCE(birth_ganzhi,''), COALESCE(birth_era,''),
		COALESCE(death_lunar,''), COALESCE(death_ganzhi,''), COALESCE(death_era,''), COALESCE(burial_place,''),
		COALESCE(birth_hour,''), COALESCE(death_hour,''), COALESCE(birth_calendar,'lunar'), COALESCE(death_calendar,'lunar'),
		COALESCE(marital_status,''), COALESCE(sort_order,0), COALESCE(son_in_law_type,'')
		FROM spouses`
	if bcond != "" {
		spq += " WHERE member_id IN (SELECT id FROM members WHERE " + bcond + ")"
	}
	spq += spouseOrderClause
	spRows, err := h.DB.Query(spq, bargs...)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	defer spRows.Close()
	for spRows.Next() {
		var mid int64
		s := chuiZhuSpouse{}
		if err := spRows.Scan(&s.id, &mid, &s.surname, &s.givenName, &s.name, &s.typ, &s.birth, &s.death,
			&s.birthLunar, &s.birthGanzhi, &s.birthEra, &s.deathLunar, &s.deathGanzhi, &s.deathEra, &s.burial,
			&s.birthHour, &s.deathHour, &s.birthCal, &s.deathCal, &s.maritalStatus, &s.sortOrder, &s.sonInLawType); err != nil {
			continue
		}
		if n, ok := byID[mid]; ok {
			n.spouses = append(n.spouses, s)
		}
	}

	// 配偶生平条目（行传配偶列正文）
	spBio := map[int64][]string{}
	if spBioRows, sberr := h.DB.Query(`SELECT spouse_id, COALESCE(content,'') FROM spouse_bio_entries ORDER BY spouse_id, sort_order, id`); sberr == nil {
		defer spBioRows.Close()
		for spBioRows.Next() {
			var sid int64
			var content string
			if err := spBioRows.Scan(&sid, &content); err != nil {
				continue
			}
			content = strings.TrimSpace(content)
			if content == "" {
				continue
			}
			spBio[sid] = append(spBio[sid], content)
		}
	}
	for _, n := range nodes {
		for i := range n.spouses {
			if parts := spBio[n.spouses[i].id]; len(parts) > 0 {
				n.spouses[i].bio = strings.Join(parts, "\n")
			}
		}
	}

	// 生平统一：以 member_bio_entries 聚合文本（标题：内容）为准；无条目时回退 members.biography。
	// 一次批量查询，不做 N+1。
	bioTexts := memberBioTextMap(h.DB)
	for _, n := range nodes {
		n.bio = n.bioRaw
		if text, ok := bioTexts[n.id]; ok && text != "" {
			n.bio = text
		}
	}

	// 出继/入继/养子：把过继关系（可多个嗣父/养父）拼成谱书行传用的说明文字
	adoptMap := map[int64][]Adoption{}
	adoptChildNames := map[int64]string{}
	if arows, aerr := h.DB.Query(`SELECT a.id, a.member_id, a.father_id, COALESCE(m.name,''), a.father_text, COALESCE(a.kind,'嗣父'),
		COALESCE(c.surname,''), COALESCE(c.given_name,''), COALESCE(c.name,'')
		FROM member_adoptions a LEFT JOIN members m ON m.id = a.father_id LEFT JOIN members c ON c.id = a.member_id
		ORDER BY a.member_id, a.sort_order, a.id`); aerr == nil {
		for arows.Next() {
			var mid int64
			var a Adoption
			var cSurname, cGiven, cName string
			if arows.Scan(&a.ID, &mid, &a.FatherID, &a.FatherName, &a.FatherText, &a.Kind, &cSurname, &cGiven, &cName) == nil {
				markAdoptionReadFields(mid, &a)
				adoptMap[mid] = append(adoptMap[mid], a)
				if _, ok := adoptChildNames[mid]; !ok {
					// 行传显示名：本族只写名，外姓写全名（与 chuiZhuName 同口径）。
					// 分支范围外的被过继者也在这里拿到名字，避免名下承嗣漏人。
					if nm := chuiZhuMemberDisplayName(cSurname, cGiven, cName, famSurname); nm != "" {
						adoptChildNames[mid] = nm
					}
				}
			}
		}
		arows.Close()
	}
	if brows, berr2 := h.DB.Query(`SELECT id, COALESCE(birth_father_text,'') FROM members`); berr2 == nil {
		for brows.Next() {
			var mid int64
			var txt string
			if brows.Scan(&mid, &txt) == nil {
				if n, ok := byID[mid]; ok {
					n.birthFatherText = strings.TrimSpace(txt)
				}
			}
		}
		brows.Close()
	}
	// 反过来：某人作为嗣父/养父，名下有哪些嗣子/养子（写在「他本人」那一格里）。
	// 兼祧（同一人有 ≥2 位嗣父）：每位嗣父名下都注「嗣子某某（兼祧）」。
	adoptSonsOf := map[int64][]string{}
	adoptSunOf := map[int64][]ChuiZhuSon{}
	for memberID, ads := range adoptMap {
		jt := len(fosterNames(ads)) >= 2
		m := byID[memberID]
		nm := ""
		if m != nil {
			nm = m.name
		}
		if nm == "" {
			continue
		}
		for _, a := range ads {
			if a.FatherID <= 0 {
				continue
			}
			label := "嗣子"
			switch adoptionKind(a) {
			case "养父":
				label = "养子"
			case "嗣祖":
				label = "嗣孙"
			}
			txt := label + nm
			if jt && label == "嗣子" {
				txt += "（兼祧）"
			}
			adoptSonsOf[a.FatherID] = append(adoptSonsOf[a.FatherID], txt)
			if label == "嗣孙" {
				// 嗣祖：承嗣祖辈名下补列「嗣孙Y」（五世图承嗣孙列用；本人仍挂生父、不改世代）
				adoptSunOf[a.FatherID] = append(adoptSunOf[a.FatherID], ChuiZhuSon{ID: memberID, Name: chuiZhuName(m), RelID: a.ID, RelKey: a.RelKey})
			}
		}
	}
	for id, n := range byID {
		if v, ok := adoptSonsOf[id]; ok {
			n.adoptSons = strings.Join(v, "、")
		}
		if v, ok := adoptSunOf[id]; ok {
			n.adoptSunSons = v
		}
		ads := adoptMap[id]
		n.birthOut = n.fatherID == 0 && strings.TrimSpace(n.birthFatherText) != ""
		n.jianTiao = len(fosterNames(ads)) >= 2
		if pa := primaryAdoptionRow(ads); pa != nil {
			n.adoptRelID, n.adoptRelKey = pa.ID, pa.RelKey
		}
		// 入继：生父在谱外（father_id=0）且本谱有承嗣父/祖 → 谱书上挂到承嗣方名下承嗣
		// 优先嗣父（与旧行为一致）；没有嗣父时才挂嗣祖，避免生父谱外的嗣孙从世系里掉出去。
		// 生父在谱内（father_id>0）时一律仍挂生父，不因嗣祖改树挂载、不改世代。
		if n.fatherID == 0 && n.birthFatherText != "" {
			var fosterID, zuID int64
			for _, a := range ads {
				if a.FatherID <= 0 {
					continue
				}
				switch adoptionKind(a) {
				case "嗣父":
					if fosterID == 0 {
						fosterID = a.FatherID
					}
				case "嗣祖":
					if zuID == 0 {
						zuID = a.FatherID
					}
				}
			}
			if fosterID > 0 {
				n.fatherID = fosterID
				n.adoptedIn = true
			} else if zuID > 0 {
				n.fatherID = zuID
				n.adoptedIn = true
				n.adoptedAsZu = true
			}
		}
		n.adopt = adoptionText(n, ads)
		if n.adopt == "" && n.clanType == "出继外姓" {
			n.adopt = "出继外姓"
		}
		// 生父在谱外、生母在本谱（如本族女儿所生、女婿不在谱）：不是「收养」，正文注明谱外生父
		if n.adopt == "" && n.fatherID == 0 && n.motherID > 0 && strings.TrimSpace(n.birthFatherText) != "" {
			n.adopt = "父" + strings.TrimSpace(n.birthFatherText) + "（谱外）"
		}
		// 入赘/招赘：谱书正文注明「入赘某氏（妻某某）」
		if n.ruzhui {
			rt := ruzhuiDetailText(n, byID[n.wifeID])
			if n.adopt == "" {
				n.adopt = rt
			} else if rt != "" {
				n.adopt = n.adopt + "，" + rt
			}
		}
		// 出赘（本姓男子出赘外族）：谱书正文注明，妻儿子女不再入本姓谱
		if n.chuzhui {
			rt := chuzhuiDetailText()
			if n.adopt == "" {
				n.adopt = rt
			} else {
				n.adopt = n.adopt + "，" + rt
			}
		}
	}
	// 行传末列（名下承嗣）：按承嗣方聚合 兼祧子/嗣子/养子/嗣孙，只列有的。
	// 与上面「本人出继/入继/养子/嗣孙」正文（adopt）分开：本列只写本人「名下」的承嗣，
	// 不在本人出继那一格重复；出继者本人那一格仍只写正文 adopt 文案。
	{
		acc := map[int64]map[string][]ChuiZhuAdoptEntry{} // 承嗣方 id → 类别 → 条目
		seenEntry := map[string]bool{}
		for memberID, ads := range adoptMap {
			nm := adoptChildNames[memberID]
			if nm == "" {
				if m := byID[memberID]; m != nil {
					nm = chuiZhuName(m)
				}
			}
			if nm == "" {
				continue
			}
			jt := len(fosterNames(ads)) >= 2 // 兼祧 = 多位嗣父（与 n.jianTiao 同口径）
			for _, a := range ads {
				if a.FatherID <= 0 {
					continue // 谱外承嗣方不在谱内，无格可挂（本人出继正文仍写其名）
				}
				label := "嗣子"
				switch adoptionKind(a) {
				case "嗣父":
					if jt {
						label = "兼祧子"
					}
				case "养父", "义父":
					label = "养子"
				case "嗣祖":
					label = "嗣孙"
				}
				key := fmt.Sprintf("%d|%s|%d", a.FatherID, label, memberID)
				if seenEntry[key] {
					continue
				}
				seenEntry[key] = true
				if acc[a.FatherID] == nil {
					acc[a.FatherID] = map[string][]ChuiZhuAdoptEntry{}
				}
				acc[a.FatherID][label] = append(acc[a.FatherID][label], ChuiZhuAdoptEntry{
					ID: memberID, Name: nm, Kind: label, RelID: a.ID, RelKey: a.RelKey,
				})
			}
		}
		noteLabels := []string{"兼祧子", "嗣子", "养子", "嗣孙"} // 行传末列固定次序
		for fatherID, byLabel := range acc {
			n := byID[fatherID]
			if n == nil {
				continue
			}
			parts := []string{}
			list := []ChuiZhuAdoptEntry{}
			for _, label := range noteLabels {
				es := byLabel[label]
				if len(es) == 0 {
					continue
				}
				// 同类别内按长幼（手动长幼 → 排行 → 生年 → id，与 sortChildren / 五世图同口径）；
				// 分支范围外的成员退化为 id 序，保证结果稳定。
				ordIdx := map[int64]int{}
				if len(es) > 1 {
					ns := make([]*chuiZhuNode, 0, len(es))
					for _, e := range es {
						if m := byID[e.ID]; m != nil {
							ns = append(ns, m)
						}
					}
					sortChildren(ns)
					for i, m := range ns {
						ordIdx[m.id] = i
					}
				}
				sort.SliceStable(es, func(i, j int) bool {
					oi, iok := ordIdx[es[i].ID]
					oj, jok := ordIdx[es[j].ID]
					if iok && jok && oi != oj {
						return oi < oj
					}
					if iok != jok {
						return iok
					}
					if es[i].ID != es[j].ID {
						return es[i].ID < es[j].ID
					}
					return es[i].RelID < es[j].RelID
				})
				names := make([]string, 0, len(es))
				for _, e := range es {
					names = append(names, e.Name)
					list = append(list, e)
				}
				parts = append(parts, label+"　"+strings.Join(names, "、"))
			}
			n.adoptNote = strings.Join(parts, "　")
			n.adoptNoteList = list
		}
	}

	// 兼祧承嗣子登记到每位「嗣父」名下（五世图显示用；本人仍只挂第一位嗣父，不重复建树）
	for memberID, ads := range adoptMap {
		m := byID[memberID]
		if m == nil || !m.jianTiao || m.gender == 2 {
			continue
		}
		for _, a := range ads {
			// 兼祧承嗣子只对应「嗣父」关系；嗣祖/养父不在此列（嗣孙另有 adoptSunSons）
			if adoptionKind(a) != "嗣父" || a.FatherID <= 0 {
				continue
			}
			f := byID[a.FatherID]
			if f == nil {
				continue
			}
			dup := false
			for _, s := range f.jianTiaoSons {
				if s.ID == m.id {
					dup = true
					break
				}
			}
			if !dup {
				f.jianTiaoSons = append(f.jianTiaoSons, ChuiZhuSon{ID: m.id, Name: chuiZhuName(m), RelID: a.ID, RelKey: a.RelKey})
			}
		}
	}

	// 招赘续房：女儿若①自身 clan_type 标了「入赘/招赘/赘婿」，②或名下有子女（孩子的 father_id 指向她），
	// 说明这一支是招赘续香火——即使开关关闭也保留（按男丁世系显示，子女照常入图）
	childCount := map[int64]int{}
	for _, n := range nodes {
		if pid := n.parentID(); pid != 0 {
			childCount[pid]++
		}
	}
	keepFemale := map[int64]bool{}
	for _, n := range nodes {
		if n.gender != 2 {
			continue
		}
		if isRuzhuiClanType(n.clanType) || childCount[n.id] > 0 || chuiZhuHasIncomingSpouse(n) {
			keepFemale[n.id] = true
		}
	}
	includeNode := func(n *chuiZhuNode) bool {
		if n.gender != 2 {
			return true
		}
		return showDaughters || keepFemale[n.id]
	}

	// 建树（女儿：开关关且非招赘续房时整支不进树；招赘支正常入图）
	for _, n := range nodes {
		if !includeNode(n) {
			continue
		}
		if pid := n.parentID(); pid != 0 {
			if p, ok := byID[pid]; ok && includeNode(p) {
				p.children = append(p.children, n)
			}
		}
	}
	// 出继/入继/收养：本人挂承嗣父（子嗣随之），生父下再挂一个「出继」副本（叶子，uid 区分）
	{
		childParent := map[int64]*chuiZhuNode{}
		for _, p := range nodes {
			for _, c := range p.children {
				childParent[c.id] = p
			}
		}
		fosterOf := func(id int64) int64 {
			var fid int64
			for _, a := range adoptMap[id] {
				if a.Kind == "嗣父" && a.FatherID > 0 {
					return a.FatherID
				}
			}
			for _, a := range adoptMap[id] {
				if a.Kind == "养父" && a.FatherID > 0 {
					fid = a.FatherID
					break
				}
			}
			return fid
		}
		for id, n := range byID {
			fosterID := fosterOf(id)
			if fosterID == 0 || fosterID == n.parentID() {
				continue
			}
			foster, ok := byID[fosterID]
			if !ok {
				continue
			}
			bioParent := childParent[id]
			if bioParent == nil {
				continue
			}
			// 从生父下摘掉本人
			kept := bioParent.children[:0]
			for _, c := range bioParent.children {
				if c.id != id {
					kept = append(kept, c)
				}
			}
			bioParent.children = kept
			// 挂到承嗣父下（子嗣仍跟着本人）；fatherID 一并改，关系字（長子/次子）才按新父算
			foster.children = append(foster.children, n)
			n.fatherID = fosterID
			n.adoptedIn = true
			// 承嗣父那边只要正常的详细资料，不再重复写出继说明；
			// 但若同时有「嗣祖」关系，保留嗣孙说明（两个承嗣关系都要能看到）。
			n.adopt = zuAdoptionText(n, adoptMap[id])
			// 生父下放副本：叶子、标「出继」
			cp := *n
			cp.children = nil
			cp.uid = fmt.Sprintf("%d-out", id)
			// 兼祧：列出全部嗣父姓名（与 adoptionText 同口径），并在末尾注「（兼祧）」
			fosterList := fosterNames(adoptMap[id])
			if len(fosterList) == 0 {
				fosterList = []string{foster.name}
			}
			cp.adopt = "出继" + strings.Join(fosterList, "、") + "为嗣"
			if len(fosterList) >= 2 {
				cp.adopt += "（兼祧）"
			}
			if zus := zuNames(adoptMap[id]); len(zus) > 0 {
				cp.adopt += "，出继" + strings.Join(zus, "、") + "为嗣孙"
			}
			cp.adoptSons = ""
			cp.jianTiaoSons = nil
			cp.outCopy = true
			cp.adoptedIn = false // 对生父来说他是亲生的（只是出继出去了）
			bioParent.children = append(bioParent.children, &cp)
		}
	}
	// 手动长幼序：按实际挂靠父取（生父下出继副本取生父上下文、
	// 承嗣父下本人取承嗣父上下文，与详情页各页保存口径一致）。
	{
		orders := childOrderMap(h.DB)
		for _, p := range nodes {
			for _, c := range p.children {
				c.hangParentID = p.id
				if ord, ok := orders[[2]int64{p.id, c.id}]; ok {
					v := ord
					c.childSortOrder = &v
				}
			}
		}
	}
	for _, n := range nodes {
		sortChildren(n.children)
	}
	// 行传按配偶分组：把每个子女的母亲归一到「该父亲的配偶条目 id」
	// （mother_spouse_id / mother_id 是本谱成员且与某配偶互证 / 老数据把配偶 id 写进 mother_id）。
	// 只在内存里归一，不改库；无母的留 0，由前端按 mother_default（無母歸正配）决定是否归正配。
	resolveChuiZhuMotherSpouses(h.DB, nodes)

	// 關係格：長子/次子/三子…（父僅一子作「子」；女作「女」）
	for _, n := range nodes {
		pid := n.parentID()
		if pid == 0 {
			continue
		}
		p, ok := byID[pid]
		if !ok || p == nil {
			continue
		}
		if n.adoptedAsZu {
			// 生父谱外、挂到承嗣祖辈名下的嗣孙：关系格直接写「X嗣孙」，不按「X子」排
			n.rel = chuiZhuName(p) + "嗣孙"
			continue
		}
		sibs := []*chuiZhuNode{}
		for _, c := range p.children {
			if (c.gender == 2) == (n.gender == 2) {
				sibs = append(sibs, c)
			}
		}
		idx := 0
		for i, c := range sibs {
			if c.id == n.id {
				idx = i + 1
				break
			}
		}
		n.rel = relLabel(int(n.gender), idx, len(sibs))
		if n.rel != "" {
			n.rel = chuiZhuName(p) + n.rel
		}
	}

	// 外纪 + 内纪始祖 + 内纪最大世代
	// 过滤模式：以范围内最小内纪世代为「起世」，该世代无范围内父辈者即各页之「提」
	// 起世 = 范围内最小的内纪世代（不论是否按房支过滤）。
	// 以前只在「按房支过滤」时才这样算，导致直接从五世起修的谱（没有第一世）生成 0 页。
	baseGen := 1
	{
		minGen := 0
		for _, n := range nodes {
			if !includeNode(n) || n.recordType == "外纪" || int(n.generation) <= 0 {
				continue
			}
			g := int(n.generation)
			if minGen == 0 || g < minGen {
				minGen = g
			}
		}
		if minGen > 0 {
			baseGen = minGen
		}
	}

	var ancestors []*chuiZhuNode
	var innerRoots []*chuiZhuNode
	innerMaxGen := 0
	for _, n := range nodes {
		if !includeNode(n) {
			continue
		}
		if n.recordType == "外纪" || n.generation <= 0 {
			ancestors = append(ancestors, n)
		} else {
			if int(n.generation) == baseGen {
				innerRoots = append(innerRoots, n)
			}
			if int(n.generation) > innerMaxGen {
				innerMaxGen = int(n.generation)
			}
		}
	}
	sortChildren(innerRoots)
	// 始祖 / 房祖 只标真主根：
	//   · 入赘/招赘者不算根，关系格写「入赘某氏 / 招赘某氏」；
	//   · 出赘者也不算根，关系格写「出赘」；
	//   · 多个同纪开基根时，只给主根（后代最多，并列取 id 小者）标始祖/房祖，其余开基根标「开基祖」。
	{
		var mainRoot *chuiZhuNode
		bestDesc := -1
		for _, r := range innerRoots {
			if r.ruzhui {
				r.rel = ruzhuiRelLabel(ruzhuiKindLabel(r.clanType), byID[r.wifeID])
				continue
			}
			if r.chuzhui {
				r.rel = "出赘"
				continue
			}
			d := chuiZhuSubtreeSize(r)
			if mainRoot == nil || d > bestDesc || (d == bestDesc && r.id < mainRoot.id) {
				mainRoot = r
				bestDesc = d
			}
		}
		if mainRoot != nil {
			if baseGen > 1 {
				mainRoot.rel = "房祖"
			} else {
				mainRoot.rel = "始祖" // 行傳：世1 第一人關係格寫「始祖」
			}
		}
		for _, r := range innerRoots {
			if r == mainRoot || r.ruzhui || r.chuzhui {
				continue
			}
			if strings.TrimSpace(r.rel) == "" {
				r.rel = "开基祖"
			}
		}
	}

	// 房支外补的直系祖先：关系格标「直系祖先」（始祖/房祖本人保留原标注）
	for _, n := range nodes {
		if n.directAncestor && n.rel != "始祖" && n.rel != "房祖" {
			n.rel = "直系祖先"
		}
	}

	// 全树 DFS（长子优先），用于按世代取成员
	var order []*chuiZhuNode
	var dfs func(n *chuiZhuNode)
	dfs = func(n *chuiZhuNode) {
		order = append(order, n)
		for _, c := range n.children {
			dfs(c)
		}
	}
	for _, r := range innerRoots {
		dfs(r)
	}

	// 生成全部页面（广度优先：「起世」各「提」→ 起世+4各人 → +4各人 → …）
	// 人数少时自动加大「一提」的世数：同样的纸面上多放几世，避免一页只有几个人、大片空白
	// 固定五世一提（用户要求：不要按人数自动加世数）
	step := chuiZhuStep

	var pages []ChuiZhuPage
	pageIdx := 0
	for _, r := range innerRoots {
		pageIdx++
		page, _ := buildChuiZhuPage(r, baseGen, pageIdx, step, dateDisplayMode)
		pages = append(pages, page)
	}
	for gen := baseGen + step; gen <= innerMaxGen; gen += step {
		for _, n := range order {
			if int(n.generation) == gen && len(n.children) > 0 {
				pageIdx++
				page, _ := buildChuiZhuPage(n, gen, pageIdx, step, dateDisplayMode)
				pages = append(pages, page)
			}
		}
	}

	resp := ChuiZhuResponse{
		TotalPages: len(pages),
		Ancestors:  []ChuiZhuMember{},
		Pages:      pages,
	}
	for _, a := range ancestors {
		resp.Ancestors = append(resp.Ancestors, chuiZhuToMember(a, dateDisplayMode))
	}

	c.JSON(http.StatusOK, resp)
}

// buildChuiZhuPage 以 head 为「提」头，组装一页（head + 其后代四世），返回页 + 末排成员（供递归）
func buildChuiZhuPage(head *chuiZhuNode, startGen, idx int, step int, dateDisplayMode string) (ChuiZhuPage, []*chuiZhuNode) {
	gens := make([][]*chuiZhuNode, step+1)
	gens[0] = []*chuiZhuNode{head}

	var walk func(n *chuiZhuNode)
	walk = func(n *chuiZhuNode) {
		for _, c := range n.children {
			ci := int(c.generation) - startGen
			if ci >= 1 && ci < step+1 {
				gens[ci] = append(gens[ci], c)
				if ci < step {
					walk(c)
				}
			}
		}
	}
	walk(head)

	// 页内叶子权重（父 span = 诸子 span 之和；页末排 span=1）
	leafGen := startGen + step
	var layout func(n *chuiZhuNode) int
	layout = func(n *chuiZhuNode) int {
		if len(n.children) == 0 || int(n.generation) >= leafGen {
			n.span = 1
			return 1
		}
		total := 0
		for _, c := range n.children {
			total += layout(c)
		}
		n.span = total
		return total
	}
	layout(head)

	page := ChuiZhuPage{
		PageIndex:   idx,
		HeadID:      head.id,
		HeadName:    chuiZhuName(head),
		StartGen:    startGen,
		EndGen:      startGen + step,
		Generations: []ChuiZhuGeneration{},
	}
	for gi := 0; gi < chuiZhuGens; gi++ {
		members := []ChuiZhuMember{}
		for _, n := range gens[gi] {
			members = append(members, chuiZhuToMember(n, dateDisplayMode))
		}
		page.Generations = append(page.Generations, ChuiZhuGeneration{Gen: startGen + gi, Members: members})
	}
	return page, gens[chuiZhuGens-1]
}

// resolveChuiZhuMotherSpouses 行传「按配偶分组」的母亲归属归一（只改内存，不改库）。
//
// 子女的母亲可能记在三个地方，统一归到「父亲的配偶条目 id（spouses.id）」：
//  1. members.mother_spouse_id 本来就是父亲的配偶条目 id → 命中即用；
//  2. members.mother_id 是本谱女性成员 id，且该成员与父亲某位配偶是同一个人
//     （spouses.linked_member_id 的读时互证归一）→ 用那位配偶；
//  3. 老数据把配偶条目 id 误写进 mother_id（该 id 不是成员记录）→ 用那位配偶。
//
// 未命中 / 未填 → 0（未记生母），由前端按 mother_default 规则决定归正配还是留作「父亲直连」。
// 显式 mother_spouse_id 指向的不是本人的配偶 → 不硬塞给别的配偶（与 utils/spouseGroups.js 的
// motherSpouseOf 同口径：找不到就不猜）。
func resolveChuiZhuMotherSpouses(q dbpkg.SpouseLinkQuerier, nodes []*chuiZhuNode) {
	linked := dbpkg.ResolveSpouseLinkedMembers(q) // spouse id → member id
	spouseOfMember := make(map[int64]int64, len(linked))
	for sid, mid := range linked {
		if mid > 0 {
			spouseOfMember[mid] = sid
		}
	}
	// 成员 id 全集（含分支范围外的成员）：区分「mother_id 是女性成员 id」还是
	// 「老数据把配偶条目 id 写进了 mother_id」，避免把范围外的成员 id 误当配偶 id。
	memberExists := make(map[int64]bool, len(nodes))
	if rows, err := q.Query(`SELECT id FROM members`); err == nil {
		for rows.Next() {
			var id int64
			if rows.Scan(&id) == nil {
				memberExists[id] = true
			}
		}
		rows.Close()
	}
	for _, n := range nodes {
		memberExists[n.id] = true
	}
	for _, n := range nodes {
		for _, c := range n.children {
			c.motherSpouseID = chuiZhuMotherSpouseID(c, n, spouseOfMember, memberExists)
		}
	}
}

func chuiZhuMotherSpouseID(c, father *chuiZhuNode, spouseOfMember map[int64]int64, memberExists map[int64]bool) int64 {
	if c == nil || father == nil || len(father.spouses) == 0 {
		return 0
	}
	hasSpouse := func(id int64) bool {
		for _, s := range father.spouses {
			if s.id == id {
				return true
			}
		}
		return false
	}
	if c.motherSpouseID > 0 && hasSpouse(c.motherSpouseID) {
		return c.motherSpouseID
	}
	if c.motherID > 0 {
		if sid, ok := spouseOfMember[c.motherID]; ok && hasSpouse(sid) {
			return sid
		}
		if !memberExists[c.motherID] && hasSpouse(c.motherID) {
			return c.motherID
		}
	}
	return 0
}

func chuiZhuToMember(n *chuiZhuNode, dateDisplayMode string) ChuiZhuMember {
	bioSons := []ChuiZhuSon{}
	bioDaughters := []ChuiZhuSon{}
	adoptSons := []ChuiZhuSon{}
	seenAdopt := map[int64]bool{}
	for _, c := range n.children {
		if c.gender == 2 { // 2=女，不计入子；行传按生母分组时另列「生女N」
			// 入继/收养/嗣孙不算「生女」（与儿子口径一致：只把亲生的列进 生子/生女）
			if c.adoptedIn || c.adoptedAsZu {
				continue
			}
			bioDaughters = append(bioDaughters, ChuiZhuSon{
				ID: c.id, Name: chuiZhuName(c), RelID: c.adoptRelID, RelKey: c.adoptRelKey,
				MotherSpouseID: c.motherSpouseID,
			})
			continue
		}
		item := ChuiZhuSon{ID: c.id, Name: chuiZhuName(c), RelID: c.adoptRelID, RelKey: c.adoptRelKey}
		if c.adoptedIn {
			if c.adoptedAsZu {
				// 嗣孙：由 n.adoptSunSons 统一列入「嗣孙N」列，不能算成嗣子
				continue
			}
			adoptSons = append(adoptSons, item)
			seenAdopt[c.id] = true
		} else {
			item.MotherSpouseID = c.motherSpouseID // 行传按生母分组用
			bioSons = append(bioSons, item)
		}
	}
	// 兼祧：本人只挂第一位嗣父建树，其余嗣父名下用 jianTiaoSons 补列「嗣子X」，避免重挂子树
	for _, s := range n.jianTiaoSons {
		if seenAdopt[s.ID] {
			continue
		}
		adoptSons = append(adoptSons, s)
		seenAdopt[s.ID] = true
	}
	adoptChildrenLabel := formatAdoptChildren(len(adoptSons))
	if len(n.jianTiaoSons) > 0 && adoptChildrenLabel != "" {
		adoptChildrenLabel += "（兼祧）"
	}
	adoptSunList := []ChuiZhuSon{}
	for _, s := range n.adoptSunSons {
		adoptSunList = append(adoptSunList, s)
	}
	adoptNoteList := []ChuiZhuAdoptEntry{}
	for _, e := range n.adoptNoteList {
		adoptNoteList = append(adoptNoteList, e)
	}
	adoptSunChildrenLabel := formatAdoptSunChildren(len(adoptSunList))
	sons := bioSons
	spouses := []ChuiZhuSpouse{}
	spouseTypeSeen := map[string]int{} // 同名分第几位（继配第 1/2/3…，供 繼配/再繼配/三繼配）
	for i, s := range n.spouses {
		effMarital, _ := effectiveSpouseMarital(s.maritalStatus, s.death, s.deathLunar, s.deathEra)
		// 名分位次：按后端已排好的名分+婚次序数第几位同类配偶（sort_order 用于排序，已生效）
		key := strings.TrimSpace(s.typ)
		spouseTypeSeen[key]++
		nthType := spouseTypeSeen[key]
		// 女儿再嫁：婚次（sort_order 有值且大于当前位置时用它，否则按当前位置）；第 2 任起 再適/三適…
		nthMarriage := i + 1
		if s.sortOrder > nthMarriage {
			nthMarriage = s.sortOrder
		}
		spouses = append(spouses, ChuiZhuSpouse{
			ID:            s.id,
			Name:          chuiZhuSpouseName(s),
			PersonalName:  chuiZhuSpousePersonalName(s),
			Rel:           spouseBioRelLabelAt(s.typ, s.sonInLawType, int(n.gender), nthMarriage, nthType),
			ChartRel:      spouseChartRelLabelAt(s.typ, s.sonInLawType, int(n.gender), nthType),
			Type:          s.typ,
			MaritalStatus: normalizeMaritalStatus(s.maritalStatus),
			MaritalMark:   spouseMaritalMark(effMarital),
			SortOrder:     s.sortOrder,
			BirthDeath: spouseBirthDeath(
				birthDeathWithAge(formatBirthDeathCN(s.birth, s.birthLunar, s.birthGanzhi, s.birthEra, s.birthHour, s.birthCal,
					s.death, s.deathLunar, s.deathGanzhi, s.deathEra, s.deathHour, s.deathCal, dateDisplayMode),
					lifespanFromYears(s.birth, s.death), s.bio),
				s.burial),
			Bio:          stripBurialClause(s.bio, s.burial),
			SonInLawType: s.sonInLawType,
		})
	}
	return ChuiZhuMember{
		ID:                n.id,
		Name:              chuiZhuName(n),
		Gender:            int(n.gender),
		Rel:               n.rel,
		Rank:              n.rank,
		Adopt:             n.adopt,
		AdoptSons:         n.adoptSons,
		AdoptRelID:        n.adoptRelID,
		AdoptRelKey:       n.adoptRelKey,
		LineageSide:       n.lineageSide,
		LineageAdoptionID: n.lineageAdoptionID,
		ChildSortOrder:    n.childSortOrder,
		UID:               n.uid,
		OutCopy:           n.outCopy,
		DirectAncestor:    n.directAncestor,
		Zihao:             formatZihao(n.zi, n.hao),
		BirthDeath: birthDeathWithAge(formatBirthDeathCN(n.birth, n.birthLunar, n.birthGanzhi, n.birthEra, n.birthHour, n.birthCal,
			n.death, n.deathLunar, n.deathGanzhi, n.deathEra, n.deathHour, n.deathCal, dateDisplayMode),
			memberLifespanYears(n.lifespan, n.birth, n.death), n.bio),
		BirthDeathShort:  formatBirthDeathShort(n.birth, n.birthEra, n.death, n.deathEra, n.birthCal, n.deathCal, dateDisplayMode),
		Spouse:           formatSpouseOld(n.spouses, int(n.gender)),
		Burial:           formatBurial(n.burial),
		Children:         formatChildren(len(bioSons)),
		AdoptChildren:    adoptChildrenLabel,
		AdoptSonList:     adoptSons,
		AdoptSunChildren: adoptSunChildrenLabel,
		AdoptSunList:     adoptSunList,
		AdoptNote:        n.adoptNote,
		AdoptNoteList:    adoptNoteList,
		Sons:             sons,
		Daughters:        bioDaughters,
		Bio:              n.bio,
		Biography:        n.bio,
		Spouses:          spouses,
		Span:             n.span,
		NoHeir:           n.noHeir,
		LostContact:      n.lostContact,
		BirthKnown:       n.birth != "",
		DeathKnown:       n.death != "",
		BurialKnown:      n.burial != "",
		Deceased:         chuiZhuDeceased(n),
		NeverMarried:     chuiZhuNeverMarried(n),
		BirthStr:         birthOnlyCN(n.birth, n.birthLunar, n.birthGanzhi, n.birthEra, n.birthHour, n.birthCal, dateDisplayMode),
		DeathStr:         deathOnlyCN(n.death, n.deathLunar, n.deathGanzhi, n.deathEra, n.deathHour, n.deathCal, dateDisplayMode),
	}
}

// 行傳配偶列名：王氏 / 某氏
func chuiZhuSpouseName(s chuiZhuSpouse) string {
	if s.surname != "" {
		return s.surname + "氏"
	}
	return s.name
}

// 行傳配偶本人的名字：王秀兰 / 公孙大娘。
// 老譜數據常把配偶只寫成「王氏」（surname=王、name=王氏，given_name 空）→ 保持「王氏」；
// 有 given_name 時拼成「王秀兰」；name 本身已是全名（如「公孙大娘」）→ 原樣返回。
func chuiZhuSpousePersonalName(s chuiZhuSpouse) string {
	name := strings.TrimSpace(s.name)
	surname := strings.TrimSpace(s.surname)
	given := strings.TrimSpace(s.givenName)
	full := surname + given
	// given_name 为空（或只记「氏」）时本人名字未知：name=王氏 保持王氏，
	// 不能拿 surname 单字拼成「王」把氏丢掉。
	if strings.HasSuffix(name, "氏") && given != "" && given != "氏" && full != name {
		return full
	}
	if name != "" {
		return name
	}
	if given != "" && given != "氏" {
		return full
	}
	if surname != "" {
		return surname + "氏"
	}
	return full
}

// chuiZhuHasIncomingSpouse 女儿名下是否有「入赘/招赘」配偶（外姓男进来）：
// 这类女儿即使谱书设置关闭「显示女儿」，也保留她这一支（挂女方/女儿线）。
func chuiZhuHasIncomingSpouse(n *chuiZhuNode) bool {
	if n == nil {
		return false
	}
	for _, s := range n.spouses {
		switch normalizeSonInLawType(s.sonInLawType) {
		case SonInLawRuzhui, SonInLawZhaozhui:
			return true
		}
	}
	return false
}

// 行傳配偶列關係字：配 / 繼配 / 側室
func spouseRelLabel(t string) string {
	switch t {
	case "继配", "繼配":
		return "繼配"
	case "侧室", "側室":
		return "側室"
	}
	return "配"
}

// spouseRelLabelOrdered 谱书行传/五世一图（男性配偶）用字，按同类配偶位次：
//   - 正配（含老值原配）→ 配（本谱不写元配/原配，属主 2026-12 定）；
//   - 继配第 1 位 → 繼配，第 2 位 → 再繼配，第 3 位起 → 三繼配/四繼配…；
//   - 侧室 → 側室（不入配列）。
//
// 名分 type 本身不改，只改显示词。nth 按后端已排好的（名分 + sort_order + id）顺序、
// 统计同名分已出现的位次得到（老库 sort_order=0 时也能按显示顺序稳定编号）。
func spouseRelLabelOrdered(t string, nth int) string {
	switch t {
	case "继配", "繼配":
		if nth <= 1 {
			return "繼配"
		}
		if nth == 2 {
			return "再繼配"
		}
		return cnRank(nth) + "繼配"
	case "侧室", "側室":
		return "側室"
	}
	return "配"
}

// spouseBioRelLabelAt 行传配偶关系字（带位次）：
//   - 女儿（女性成员）的配偶：普通出嫁/未标 → 適；第 2 任 → 再適；第 3 任起 → 三適/四適…；
//     入赘/招赘/嫖赘/由聘子 仍各写其字（不加「再」）。再嫁按婚次/位置判定，只看已有配偶记录。
//   - 男性配偶 → spouseRelLabelOrdered（配 / 繼配 / 再繼配 / 三繼配 / 側室）。
func spouseBioRelLabelAt(typ, sonInLawType string, ownerGender, nthMarriage, nthType int) string {
	if ownerGender == 2 {
		switch normalizeSonInLawType(sonInLawType) {
		case SonInLawRuzhui:
			return SonInLawRuzhui
		case SonInLawZhaozhui:
			return SonInLawZhaozhui
		case SonInLawPiaozhui:
			return SonInLawPiaozhui
		case SonInLawYoupinzi:
			return SonInLawYoupinzi
		}
		if nthMarriage <= 1 {
			return "適"
		}
		if nthMarriage == 2 {
			return "再適"
		}
		return cnRank(nthMarriage) + "適"
	}
	return spouseRelLabelOrdered(typ, nthType)
}

// spouseChartRelLabelAt 五世一图/世系图（chart_rel）配偶关系字：
//   - 女儿配偶仍用旧口径 女婿/入赘/招赘/嫖赘/由聘子（不改「適/再適」，图版口径保持）；
//   - 男性配偶跟着谱书用字：配 / 繼配 / 再繼配 / 三繼配 / 側室。
func spouseChartRelLabelAt(typ, sonInLawType string, ownerGender, nthType int) string {
	if ownerGender == 2 {
		return spouseDisplayType(typ, sonInLawType, ownerGender)
	}
	return spouseRelLabelOrdered(typ, nthType)
}

// 世系圖／五世一圖配偶列關係字（老口徑，供 chart_rel 與 formatSpouseOld 用）：
//   - 女兒（女性成員）的配偶 → 「入赘」/「女婿」（未標 → 女婿），不寫 正配/繼配/側室；
//   - 男性配偶 → 沿用 配 / 繼配 / 側室。
//
// 行傳（垂珠體行傳）改用 spouseBioRelLabelForOwner：女婿寫「適」，
// 其它視圖（成員詳情／配偶卡／五世圖／牒記式）仍沿用本函數的 女婿/入赘 標籤。
func spouseRelLabelForOwner(typ, sonInLawType string, ownerGender int) string {
	if ownerGender == 2 {
		return spouseDisplayType(typ, sonInLawType, ownerGender)
	}
	return spouseRelLabel(typ)
}

// 行傳配偶列關係字（按所屬成員性別）：
//   - 女兒（女性成員）的配偶 → 普通出嫁/未標「適」；入贅/招赘/嫖赘/由聘子 各寫其字，
//     不寫 正配/繼配/側室；
//   - 男性配偶 → 沿用 配 / 繼配 / 側室。
func spouseBioRelLabelForOwner(typ, sonInLawType string, ownerGender int) string {
	if ownerGender == 2 {
		return sonInLawBioRelLabel(sonInLawType)
	}
	return spouseRelLabel(typ)
}

// 關係字：長子/次子/三子…
func relLabel(gender, idx, total int) string {
	if idx <= 0 {
		return ""
	}
	suffix := "子"
	if gender == 2 {
		suffix = "女"
	}
	if total <= 1 {
		return "之" + suffix
	}
	return cnRank(idx) + suffix
}

func cnRank(n int) string {
	if n == 1 {
		return "長"
	}
	if n == 2 {
		return "次"
	}
	d := []string{"", "一", "二", "三", "四", "五", "六", "七", "八", "九"}
	if n < 10 {
		return d[n]
	}
	if n < 20 {
		return "十" + d[n-10]
	}
	return d[n/10] + "十" + d[n%10]
}

func chuiZhuName(n *chuiZhuNode) string {
	return chuiZhuMemberDisplayName(n.surname, n.givenName, n.name, n.famSurname)
}

// chuiZhuMemberDisplayName 行传/垂珠体的成员显示名：本族只写名（姓是共用的），外姓写全名。
func chuiZhuMemberDisplayName(surname, givenName, name, famSurname string) string {
	// 外姓成员（姓与 settings.family_surname 不同）：行传/垂珠体写全名，
	// 否则谱书上只剩「名」，看不出他是外姓入谱的。本族姓仍按传统只写名。
	if surname != "" && famSurname != "" && surname != famSurname {
		if name != "" {
			return name
		}
		if givenName != "" {
			return surname + givenName
		}
	}
	if givenName != "" {
		return givenName
	}
	return name
}

func formatZihao(zi, hao string) string {
	parts := []string{}
	if zi != "" {
		parts = append(parts, "字"+zi)
	}
	if hao != "" {
		parts = append(parts, "號"+hao)
	}
	return strings.Join(parts, "")
}

// chuiZhuDeceased 已故判定：卒年四列任一有值（含「已故/已逝/失考」等标记），
// 与前端 isDeceased / 后端 deceasedCondSQL 同口径。谱书「公諱/諱」只认它。
func chuiZhuDeceased(n *chuiZhuNode) bool {
	if n == nil {
		return false
	}
	return strings.TrimSpace(n.death) != "" || strings.TrimSpace(n.deathLunar) != "" ||
		strings.TrimSpace(n.deathGanzhi) != "" || strings.TrimSpace(n.deathEra) != ""
}

// chuiZhuNeverMarried 未嫁而卒：女 + 已故 + 无配偶记录 + 无子女（挂在名下或作为生母）。
// 在世/有配偶/有子女/性别未知 → false（拿不准不猜，不外显「未字」）。
func chuiZhuNeverMarried(n *chuiZhuNode) bool {
	if n == nil || n.gender != 2 || len(n.spouses) > 0 || len(n.children) > 0 || n.hasChildrenByMother {
		return false
	}
	return chuiZhuDeceased(n)
}

// 去世标记：与前端 utils/dateFormat.js 的 DEATH_MARKS 保持一致。
// 在谱书里，「已故/失考/不详…」都表示「已知去世但卒年失考」，不能当成年号渲染。
var deathMarkTexts = []string{"已逝", "已故", "逝世", "已卒", "殁", "病故", "亡故", "去世", "失考", "不详", "不詳", "未详", "未詳"}

func isDeathMarkText(s string) bool {
	s = strings.TrimSpace(s)
	for _, m := range deathMarkTexts {
		if s == m {
			return true
		}
	}
	return false
}

// deathUnknown 卒年只写了去世标记（death_gregorian 或 death_era 任一命中）
func deathUnknown(greg, era string) bool {
	return isDeathMarkText(greg) || isDeathMarkText(era)
}

func yearOf(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	// 「去世 / 已逝 / 殁 / 卒」等文字标记不是年份：当作未知，避免出现「卒去世」
	if isDeathMarkText(s) {
		return ""
	}
	switch s {
	case "卒":
		return ""
	}
	if i := strings.Index(s, "-"); i > 0 {
		return s[:i]
	}
	// 没有数字的纯文字（如「不详」）也当未知
	hasDigit := false
	for _, r := range s {
		if r >= '0' && r <= '9' {
			hasDigit = true
			break
		}
	}
	if !hasDigit {
		return ""
	}
	return s
}

// 生卒（農曆、中文數字）：生雍正十年壬子十月廿四日。卒嘉慶十八年癸酉七月十三日
// 生（已格式化）：如「生雍正十年壬子十月廿四日」「生一九五〇年」；未詳返回 ""
func birthOnlyCN(gBirth, lBirth, zBirth, eBirth, hour, cal string, dateDisplayMode string) string {
	if preferSolarDisplay(cal, dateDisplayMode) {
		if s := solarPartCN(gBirth); s != "" {
			return "生" + s + hourCN(hour)
		}
	}
	if s := lunarPart(eBirth, lBirth, zBirth); s != "" {
		return "生" + s + hourCN(hour)
	}
	if y := yearOf(gBirth); y != "" {
		return "生" + cnDigits(y) + hourCN(hour)
	}
	return ""
}

// 殊（已格式化）：如「殊民國十年」；未詳/去世标记返回 ""
func deathOnlyCN(gDeath, lDeath, zDeath, eDeath, hour, cal string, dateDisplayMode string) string {
	if deathUnknown(gDeath, eDeath) {
		return ""
	}
	if preferSolarDisplay(cal, dateDisplayMode) {
		if s := solarPartCN(gDeath); s != "" {
			return "殊" + s + hourCN(hour)
		}
	}
	if s := lunarPart(eDeath, lDeath, zDeath); s != "" {
		return "殊" + s + hourCN(hour)
	}
	if y := yearOf(gDeath); y != "" {
		return "殊" + cnDigits(y) + hourCN(hour)
	}
	return ""
}

func formatBirthDeathCN(gBirth, lBirth, zBirth, eBirth, bHour, bCal, gDeath, lDeath, zDeath, eDeath, dHour, dCal string, dateDisplayMode string) string {
	parts := []string{}
	if s := lifePartCN(gBirth, lBirth, zBirth, eBirth, bHour, bCal, dateDisplayMode); s != "" {
		parts = append(parts, "生"+s)
	}
	if deathUnknown(gDeath, eDeath) {
		// 已故但卒年不详（含「失考」）：谱书按老谱口径写「卒失考」
		parts = append(parts, "卒失考")
	} else if s := lifePartCN(gDeath, lDeath, zDeath, eDeath, dHour, dCal, dateDisplayMode); s != "" {
		parts = append(parts, "卒"+s)
	}
	return strings.Join(parts, "。")
}

// preferSolarDisplay 该侧日期是否按公历行文：
//
//	solar → 一律按公历/公元；lunar → 一律按农历行文；
//	auto（默认）→ 仅该人这侧记录为 solar 时按公历，空/其它仍按旧谱农历口径。
func preferSolarDisplay(cal, dateDisplayMode string) bool {
	switch dbpkg.NormalizeDateDisplayMode(dateDisplayMode) {
	case dbpkg.DateDisplaySolar:
		return true
	case dbpkg.DateDisplayLunar:
		return false
	}
	return strings.TrimSpace(cal) == "solar"
}

// lifePartCN 单侧（生/卒）正文：按该人的「显示历」取农历行文或公历，末尾接时辰。
// 显示口径为 solar/该侧记录为 solar 且存有公历日期 → 「公元1981年11月14日午时」；否则沿用年号＋干支＋农历月日（旧谱口径）。
func lifePartCN(g, lunar, ganzhi, era, hour, cal string, dateDisplayMode string) string {
	if preferSolarDisplay(cal, dateDisplayMode) {
		if s := solarPartCN(g); s != "" {
			return s + hourCN(hour)
		}
	}
	if s := lunarPart(era, lunar, ganzhi); s != "" {
		return s + hourCN(hour)
	}
	if y := yearOf(g); y != "" {
		return cnDigits(y) + hourCN(hour)
	}
	return ""
}

// solarPartCN 公历串转谱面文字：1981-11-14 → 公元1981年11月14日；仅年份 → 公元1981年。
// 非日期（如「已逝」等殁年标记）一律返回空，交给农历/年份兜底，不硬贴「公元」。
func solarPartCN(g string) string {
	g = strings.TrimSpace(g)
	if g == "" {
		return ""
	}
	isDigits := func(s string) bool {
		if s == "" {
			return false
		}
		for _, r := range s {
			if r < '0' || r > '9' {
				return false
			}
		}
		return true
	}
	if len(g) == 4 && isDigits(g) {
		return "公元" + g + "年"
	}
	segs := strings.Split(strings.ReplaceAll(g, "/", "-"), "-")
	if len(segs) >= 3 && len(segs[0]) == 4 && isDigits(segs[0]) && isDigits(segs[1]) && isDigits(segs[2]) {
		mm, _ := strconv.Atoi(segs[1])
		dd, _ := strconv.Atoi(segs[2])
		if mm >= 1 && mm <= 12 && dd >= 1 && dd <= 31 {
			return fmt.Sprintf("公元%s年%d月%d日", segs[0], mm, dd)
		}
	}
	return ""
}

// hourCN 时辰后缀：午 → 午时（已带「时」不重复加）
func hourCN(hour string) string {
	h := strings.TrimSpace(hour)
	if h == "" {
		return ""
	}
	if strings.HasSuffix(h, "时") || strings.HasSuffix(h, "時") {
		return h
	}
	return h + "时"
}

// 農曆日期串：年號 + 年 + 干支年 + 月日（如 雍正十年壬子十月廿四日）
func lunarPart(era, lunar, ganzhi string) string {
	era = strings.TrimSpace(era)
	lunar = strings.TrimSpace(lunar)
	ganzhi = strings.TrimSpace(ganzhi)
	if isDeathMarkText(era) {
		era = ""
	}
	if era == "" && ganzhi == "" {
		if lunar == "" {
			return ""
		}
		return cnDigits(lunar) + "日"
	}
	out := era
	if out != "" {
		out += "年"
	}
	if ganzhi != "" {
		if i := strings.Index(ganzhi, "年"); i > 0 {
			ganzhi = ganzhi[:i]
		}
		out += ganzhi
	}
	if lunar != "" {
		if i := strings.Index(lunar, "年"); i >= 0 {
			lunar = lunar[i+len("年"):]
		}
		out += lunar + "日"
	}
	return out
}

// 阿拉伯數字 → 中文數字（後備年份用）
func cnDigits(s string) string {
	d := []string{"〇", "一", "二", "三", "四", "五", "六", "七", "八", "九"}
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteString(d[r-'0'])
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// 圖上用的生卒簡式：只到年（年號+年），無年號則用中文公歷年
func formatBirthDeathShort(gBirth, eBirth, gDeath, eDeath, bCal, dCal string, dateDisplayMode string) string {
	parts := []string{}
	if s := shortYear(eBirth, gBirth, bCal, dateDisplayMode); s != "" {
		parts = append(parts, "生"+s)
	}
	if deathUnknown(gDeath, eDeath) {
		parts = append(parts, "卒失考")
	} else if s := shortYear(eDeath, gDeath, dCal, dateDisplayMode); s != "" {
		parts = append(parts, "卒"+s)
	}
	return strings.Join(parts, "。")
}

// solarYearCN 只取公历年（YY...）：1981-11-14 / 1981 → 公元1981年；非年份返回空。
func solarYearCN(g string) string {
	g = strings.TrimSpace(g)
	if len(g) < 4 {
		return ""
	}
	y := g[:4]
	for _, r := range y {
		if r < '0' || r > '9' {
			return ""
		}
	}
	if len(g) > 4 && g[4] != '-' && g[4] != '/' {
		return ""
	}
	return "公元" + y + "年"
}

func shortYear(era, greg, cal string, dateDisplayMode string) string {
	if isDeathMarkText(era) {
		return ""
	}
	if preferSolarDisplay(cal, dateDisplayMode) {
		if s := solarYearCN(greg); s != "" {
			return s
		}
	}
	if e := strings.TrimSpace(era); e != "" {
		return e + "年"
	}
	if y := yearOf(greg); y != "" {
		return cnDigits(y)
	}
	return ""
}

func formatBirthDeath(birth, death string) string {
	parts := []string{}
	if y := yearOf(birth); y != "" {
		parts = append(parts, "生"+y)
	}
	if isDeathMarkText(death) {
		parts = append(parts, "卒失考")
	} else if y := yearOf(death); y != "" {
		parts = append(parts, "卒"+y)
	}
	return strings.Join(parts, "")
}

func formatSpouseOld(spouses []chuiZhuSpouse, ownerGender int) string {
	parts := []string{}
	typeSeen := map[string]int{}
	for _, s := range spouses {
		label := ""
		if ownerGender == 2 {
			label = spouseRelLabelForOwner(s.typ, s.sonInLawType, ownerGender)
		} else {
			key := strings.TrimSpace(s.typ)
			typeSeen[key]++
			label = spouseRelLabelOrdered(s.typ, typeSeen[key])
		}
		if disp := chuiZhuSpouseName(s); disp != "" {
			eff, _ := effectiveSpouseMarital(s.maritalStatus, s.death, s.deathLunar, s.deathEra)
			// 五世一图（世系图）配偶文案：女儿配偶 入赘/女婿 已在关系字里（不重复括注），这里只补婚姻状态括注；
			// 男性配偶：保留旧口径（老数据无标记时与改前逐字一致）
			tags := []string{}
			if ownerGender != 2 {
				if t := normalizeSonInLawType(s.sonInLawType); t != "" {
					tags = append(tags, t)
				}
			}
			if mark := spouseMaritalMark(eff); mark != "" {
				tags = append(tags, mark)
			}
			if len(tags) > 0 {
				disp += "（" + strings.Join(tags, "·") + "）"
			}
			parts = append(parts, label+disp)
		}
	}
	return strings.Join(parts, "")
}

func formatSpouse(spouses []Spouse) string {
	parts := []string{}
	for _, s := range spouses {
		label := "配"
		if s.Type == "继配" || s.Type == "繼配" {
			label = "繼配"
		} else if s.Type == "侧室" || s.Type == "側室" {
			label = "側室"
		}
		eff, _ := effectiveSpouseMarital(s.MaritalStatus, s.DeathGregorian, s.DeathLunar, s.DeathEra)
		mark := spouseMaritalMark(eff)
		if mark != "" {
			mark = "（" + mark + "）"
		}
		if s.Surname != "" {
			parts = append(parts, label+s.Surname+"氏"+mark)
		} else if s.Name != "" {
			parts = append(parts, label+s.Name+mark)
		}
	}
	return strings.Join(parts, "")
}

func formatBurial(burial string) string {
	if burial == "" {
		return ""
	}
	return "葬" + burial
}

// spouseBirthDeath 配偶格正文：生卒（含寿数）在前，葬地紧随其后——与男性行传顺序一致。
// 没有任何生卒文字时只写葬地。
func spouseBirthDeath(birthDeath, burial string) string {
	b := strings.TrimSpace(burial)
	if b == "" {
		return birthDeath
	}
	if birthDeath == "" {
		return "葬" + b
	}
	return birthDeath + "。" + "葬" + b
}

// stripBurialClause 把生平正文里与「葬地」字段重复的那一段「葬×××」删掉（忽略空格比对），
// 使葬地只出现在行传固定的葬地位，不再在生平里重复一遍。
func stripBurialClause(bio, burial string) string {
	if bio == "" || strings.TrimSpace(burial) == "" {
		return bio
	}
	rs := []rune(bio)
	var nb strings.Builder
	npos := make([]int, 0, len(rs))
	for i, r := range rs {
		if r == ' ' || r == '\u3000' {
			continue
		}
		nb.WriteRune(r)
		npos = append(npos, i)
	}
	norm := nb.String()
	key := "葬" + strings.Join(strings.Fields(strings.TrimSpace(burial)), "")
	nr, kr := []rune(norm), []rune(key)
	at := -1
	for i := 0; i+len(kr) <= len(nr); i++ {
		if string(nr[i:i+len(kr)]) == key {
			at = i
			break
		}
	}
	if at < 0 {
		return bio
	}
	startRune := npos[at]
	endRune := npos[at+len(kr)-1]
	out := strings.TrimSpace(strings.TrimRight(strings.TrimSpace(string(rs[:startRune])), "。；;，,") +
		strings.TrimSpace(string(rs[endRune+1:])))
	return out
}

func formatAdoptChildren(n int) string {
	if n <= 0 {
		return ""
	}
	return "嗣子" + strconv.Itoa(n)
}

// formatAdoptSunChildren 承嗣孙计数：嗣孙N
func formatAdoptSunChildren(n int) string {
	if n <= 0 {
		return ""
	}
	return "嗣孙" + strconv.Itoa(n)
}

func formatChildren(sons int) string {
	if sons <= 0 {
		return ""
	}
	return "生子" + strconv.Itoa(sons)
}

// rankNumFor 排行 → 序数。谱书里常见的写法都必须能排：
//
//	「1 / 3 / 行3 / 行十二 / 三 / 长子 / 次子 / 十五 / 幼」
//
// 以前这里只认「行N」+ 一张中文固定表，**纯阿拉伯数字（1、2、3）直接返回 0**，
// 于是被当成"没填排行"，排序退回出生日期 → id，表现为"排行写数字无效"。
// 现直接复用传记排序用的 rankNumber（阿拉伯数字 → 长/次 → 中文数字）。
func rankNumFor(rank string) int {
	if n := rankNumber(rank); n > 0 {
		return n
	}
	if strings.ContainsAny(rank, "幼末") {
		return 99 // 幼子/末子排最后（与前端口径一致）
	}
	return 0
}

func sortChildren(nodes []*chuiZhuNode) {
	sort.SliceStable(nodes, func(i, j int) bool {
		// 手动长幼序优先（同挂靠父内）：有手动序者在前，按保存序排；
		// 无手动序者接后走原排行/出生/id 口径（作者口径不变）。
		if nodes[i].hangParentID != 0 && nodes[i].hangParentID == nodes[j].hangParentID {
			oi, oj := nodes[i].childSortOrder, nodes[j].childSortOrder
			if oi != nil && oj != nil && *oi != *oj {
				return *oi < *oj
			}
			if oi != nil && oj == nil {
				return true
			}
			if oi == nil && oj != nil {
				return false
			}
		}
		ri, rj := rankNumFor(nodes[i].rank), rankNumFor(nodes[j].rank)
		if ri != rj {
			if ri == 0 {
				return false
			}
			if rj == 0 {
				return true
			}
			return ri < rj
		}
		if nodes[i].birth != nodes[j].birth {
			return nodes[i].birth < nodes[j].birth
		}
		return nodes[i].id < nodes[j].id
	})
}

// adoptionName 取一条过继/收养关系里的父名：本谱成员用联表姓名，谱外用文本。
func adoptionName(a Adoption) string {
	name := strings.TrimSpace(a.FatherName)
	if name == "" {
		name = strings.TrimSpace(a.FatherText)
	}
	return name
}

// adoptionKind 过继类型归一：空值按历史默认「嗣父」处理。
// 目前只有：嗣父（上一世代承嗣）、养父、嗣祖（孙辈过继给祖辈承嗣）。
func adoptionKind(a Adoption) string {
	k := strings.TrimSpace(a.Kind)
	if k == "" {
		return "嗣父"
	}
	return k
}

// fosterNames 返回全部「嗣父」姓名（仅 Kind=嗣父；谱内用父名、谱外用文本）。
// 兼祧＝嗣父 ≥ 2 位：口径与 adoptionText / adoptSonsOf 一致。
// 嗣祖/养父都不是嗣父，不能计入兼祧。
// primaryAdoptionRow 与前端 adoptDisplayRow 同口径：
// 先取第一个本谱嗣父（father_id>0），再取第一个本谱养父，最后退到第一个有名字的嗣祖。
// 供 /members/chuizhu 返回「本人这段出继/入继/嗣孙」的关系 id/稳定键（垂珠体显示不改）。
func primaryAdoptionRow(ads []Adoption) *Adoption {
	for i := range ads {
		if ads[i].FatherID > 0 && adoptionKind(ads[i]) == "嗣父" {
			return &ads[i]
		}
	}
	for i := range ads {
		if ads[i].FatherID > 0 && adoptionKind(ads[i]) == "养父" {
			return &ads[i]
		}
	}
	for i := range ads {
		if adoptionKind(ads[i]) == "嗣祖" && (strings.TrimSpace(ads[i].FatherName) != "" || strings.TrimSpace(ads[i].FatherText) != "") {
			return &ads[i]
		}
	}
	return nil
}

func fosterNames(ads []Adoption) []string {
	var out []string
	for _, a := range ads {
		if adoptionKind(a) != "嗣父" {
			continue
		}
		if name := adoptionName(a); name != "" {
			out = append(out, name)
		}
	}
	return out
}

// zuNames 返回全部「嗣祖」姓名（谱内用名、谱外用文本）。
func zuNames(ads []Adoption) []string {
	var out []string
	for _, a := range ads {
		if adoptionKind(a) != "嗣祖" {
			continue
		}
		if name := adoptionName(a); name != "" {
			out = append(out, name)
		}
	}
	return out
}

// zuAdoptionText 只拼「嗣祖（孙辈过继给祖辈）」这一段的说明文字：
//
//	出继某为嗣孙 / 自某处收养，为某嗣孙（多个祖辈用「、」）
//
// birthOut 在挂树前算好并保存在节点上，避免挂到承嗣方后被 adoptedIn 影响口径。
func zuAdoptionText(n *chuiZhuNode, ads []Adoption) string {
	zus := zuNames(ads)
	if len(zus) == 0 {
		return ""
	}
	who := strings.Join(zus, "、")
	// birthOut 在挂树前算好并保存；直接单测（未走 ListChuiZhu）时按 father_id=0 兜底判断
	birthOut := n.birthOut || (n.fatherID == 0 && strings.TrimSpace(n.birthFatherText) != "")
	if birthOut {
		return "自" + n.birthFatherText + "收养，为" + who + "嗣孙"
	}
	return "出继" + who + "为嗣孙"
}

// adoptionText 把过继/收养关系拼成谱书行传里的文言说明：
//
//	出继某为嗣 / 自某处入继某为嗣 / 某养子（兼祧的多个嗣父用「、」连接）
//
// 兼祧（嗣父 ≥ 2 位）时在句末加「（兼祧）」；单嗣父（普通出继/入继）逐字不变。
func adoptionText(n *chuiZhuNode, ads []Adoption) string {
	fosters := fosterNames(ads)
	zus := zuNames(ads)
	var raises []string
	for _, a := range ads {
		if adoptionKind(a) == "养父" {
			if name := adoptionName(a); name != "" {
				raises = append(raises, name)
			}
		}
	}
	var parts []string
	if len(fosters) > 0 {
		who := strings.Join(fosters, "、")
		suffix := ""
		if len(fosters) >= 2 {
			suffix = "（兼祧）"
		}
		if n.adoptedIn {
			// 生父在谱外（外姓/外族）→ 收养；同族之间才是入继
			parts = append(parts, "自"+n.birthFatherText+"收养，为"+who+"嗣子"+suffix)
		} else {
			parts = append(parts, "出继"+who+"为嗣"+suffix)
		}
	}
	if len(zus) > 0 {
		// 嗣祖：本人是孙辈，过继给祖辈承嗣；生父在谱外沿用「收养」口径，但写「为X嗣孙」。
		// 兼祧嗣孙（多个祖辈）用「、」连接；不加（兼祧）后缀，保持「出继X、Y为嗣孙」。
		parts = append(parts, zuAdoptionText(n, ads))
	}
	for _, r := range raises {
		parts = append(parts, r+"养子")
	}
	return strings.Join(parts, "，")
}

// ===== 行傳：已故者生卒後補「寿XX岁」 =====

// birthDeathWithAge 行傳生卒（已格式化）後補「寿XX岁」：
// 只对「已故」（生卒串里有卒）且寿数可推得的人补；小传本身已经写了寿数
// （寿六十三岁 / 卒年五十九岁 / 享年九十八岁）就不重复，避免同一格出现两个寿数。
func birthDeathWithAge(birthDeath string, lifespan int, bio string) string {
	if birthDeath == "" || lifespan <= 0 || !strings.Contains(birthDeath, "卒") {
		return birthDeath
	}
	if hasLifespanInText(bio) {
		return birthDeath
	}
	return birthDeath + "。寿" + cnLifespan(lifespan) + "岁"
}

// memberLifespanYears 享年：优先用库里的 lifespan（保存时按虚岁算好），
// 没有就按生卒年推（虚岁＝卒年−生年+1）。
func memberLifespanYears(lifespan int, birth, death string) int {
	if lifespan > 0 {
		return lifespan
	}
	return lifespanFromYears(birth, death)
}

// lifespanFromYears 由公历年推虚岁；生年或卒年缺一个就返回 0（不猜）。
func lifespanFromYears(birth, death string) int {
	by, ok1 := extractYear(birth)
	dy, ok2 := extractYear(death)
	if !ok1 || !ok2 || dy < by {
		return 0
	}
	return dy - by + 1
}

// hasLifespanInText 小传里是否已经写了寿数：找「岁/歲」，往前跳过空格收数字，
// 数字前是 寿/壽/享/年/有/余 就算写过。
func hasLifespanInText(s string) bool {
	if s == "" {
		return false
	}
	rs := []rune(s)
	for i, r := range rs {
		if r != '岁' && r != '歲' {
			continue
		}
		j := i - 1
		nums := 0
		for j >= 0 {
			c := rs[j]
			if c == ' ' || c == '\u3000' {
				j--
				continue
			}
			if isCNNumeral(c) {
				nums++
				j--
				continue
			}
			break
		}
		if nums == 0 || j < 0 {
			continue
		}
		switch rs[j] {
		case '寿', '壽', '享', '年', '有', '余', '餘':
			return true
		}
	}
	return false
}

func isCNNumeral(r rune) bool {
	switch r {
	case '〇', '零', '一', '二', '三', '四', '五', '六', '七', '八', '九', '十', '百', '廿', '卅':
		return true
	}
	return r >= '0' && r <= '9'
}

// cnLifespan 寿数转中文：九十八 / 一百零二 / 七十七
func cnLifespan(n int) string {
	d := []string{"〇", "一", "二", "三", "四", "五", "六", "七", "八", "九"}
	switch {
	case n <= 0:
		return ""
	case n < 10:
		return d[n]
	case n < 20:
		if n == 10 {
			return "十"
		}
		return "十" + d[n-10]
	case n < 100:
		s := d[n/10] + "十"
		if n%10 != 0 {
			s += d[n%10]
		}
		return s
	}
	h := n / 100
	if h > 9 {
		return strconv.Itoa(n)
	}
	s := d[h] + "百"
	rem := n % 100
	if rem == 0 {
		return s
	}
	if rem < 10 {
		return s + "零" + d[rem]
	}
	if rem < 20 {
		// 一百一十 / 一百一十五（口语省作「一百一」，谱书不省）
		return s + "一" + cnLifespan(rem)
	}
	return s + cnLifespan(rem)
}
