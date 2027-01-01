package handler

import (
	"bufio"
	"database/sql"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	dbpkg "familytree/internal/db"
	"familytree/internal/gedcom"

	"github.com/gin-gonic/gin"
)

// GedcomHandler GEDCOM 导入导出
type GedcomHandler struct {
	DB *sql.DB
}

// gedcomParser 解析 GEDCOM 5.5.1 文本
type gedcomParser struct {
	lines    []string
	pos      int
	warnings []string
}

func newGedcomParser(text string) *gedcomParser {
	return &gedcomParser{lines: strings.Split(text, "\n"), pos: 0}
}

func (p *gedcomParser) warn(msg string) {
	p.warnings = append(p.warnings, msg)
}

// Import 导入 GEDCOM 文件
// POST /api/gedcom/import
func (h *GedcomHandler) Import(c *gin.Context) {
	content, err := c.GetRawData()
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "读取上传内容失败"})
		return
	}

	parser := newGedcomParser(string(content))
	people := parser.parse()

	salt := memberPwSalt(h.DB)
	type namePw struct {
		Name     string `json:"name"`
		Password string `json:"password"`
	}
	accounts := make([]namePw, 0, len(people))
	imported, skipped, restored, linked := 0, 0, 0, 0

	// @I..@ → 解析对象（用于世代推算）
	byXid := map[string]*gedcomPerson{}
	for i := range people {
		if people[i].xid != "" {
			byXid[people[i].xid] = &people[i]
		}
	}
	// 世代：优先 _GEN，否则按父母链递推（子女 = 父/母世代 + 1，无父母 = 第一世）；
	// 没有父母但有配偶（FAM 里 @I 引用的另一方）时与配偶同世——其它族谱软件导出的 GEDCOM
	// 没有 _GEN 自定义标签，配偶没有 FAMC，不按配偶推算会被勉强当成第一世。
	spouseRefs := map[string][]string{}
	for i := range people {
		person := &people[i]
		if person.xid == "" {
			continue
		}
		for _, sp := range person.spouses {
			if sp.LinkedXid == "" || sp.LinkedXid == person.xid {
				continue
			}
			spouseRefs[person.xid] = append(spouseRefs[person.xid], sp.LinkedXid)
			spouseRefs[sp.LinkedXid] = append(spouseRefs[sp.LinkedXid], person.xid)
		}
	}
	genMemo := map[string]int{}
	var calcGen func(xid string, stack map[string]bool) int
	calcGen = func(xid string, stack map[string]bool) int {
		if g, ok := genMemo[xid]; ok {
			return g
		}
		pp := byXid[xid]
		if pp == nil || stack[xid] {
			return 0
		}
		if pp.gen > 0 {
			genMemo[xid] = pp.gen
			return pp.gen
		}
		stack[xid] = true
		g := 0
		for _, px := range []string{pp.fatherX, pp.motherX} {
			if px == "" {
				continue
			}
			// 子女世代 = 父母世代 + 1（原来只取了父母的最大世代、没有 +1，导入后全是一世）
			if pg := calcGen(px, stack); pg > 0 && pg+1 > g {
				g = pg + 1
			}
		}
		if g == 0 {
			for _, sx := range spouseRefs[xid] {
				if sg := calcGen(sx, stack); sg > 0 {
					g = sg
					break
				}
			}
		}
		delete(stack, xid)
		if g == 0 {
			g = 1
		}
		genMemo[xid] = g
		return g
	}
	for i := range people {
		if people[i].xid != "" {
			calcGen(people[i].xid, map[string]bool{})
		}
	}

	// @I..@ → 本库成员 id
	idByXid := map[string]int64{}
	for i := range people {
		person := &people[i]
		m := personToMember(*person)
		if m.Name == "" {
			continue
		}
		if m.Generation <= 0 {
			if g := genMemo[person.xid]; g > 0 {
				m.Generation = g
			} else {
				m.Generation = 1
			}
		}

		// 同名去重：库里已有同名成员 → 复用其 id，不重复插入
		var existID int64
		if e := h.DB.QueryRow(`SELECT id FROM members WHERE name = ? LIMIT 1`, m.Name).Scan(&existID); e == nil && existID > 0 {
			skipped++
			if person.xid != "" {
				idByXid[person.xid] = existID
			}
		} else {
			res, err := h.DB.Exec(`INSERT INTO members (generation, branch, rank, surname, given_name, name, zi, hao, gender, father_id, mother_id,
				clan_type, birth_gregorian, birth_lunar, birth_ganzhi,
				death_gregorian, death_lunar, death_ganzhi,
				native_place, title, occupation, education, burial_place, biography)
				VALUES (?,?,?,?,?,?,?,?,?,0,0,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
				m.Generation, m.Branch, m.Rank, m.Surname, m.GivenName, m.Name, m.Zi, m.Hao, m.Gender,
				m.ClanType, m.BirthGregorian, m.BirthLunar, m.BirthGanzhi,
				m.DeathGregorian, m.DeathLunar, m.DeathGanzhi,
				m.NativePlace, m.Title, m.Occupation, m.Education, m.BurialPlace, m.Biography)
			if err != nil {
				parser.warn(fmt.Sprintf("导入 %s 失败: %s", m.Name, err.Error()))
				continue
			}
			id, _ := res.LastInsertId()
			if person.xid != "" {
				idByXid[person.xid] = id
			}
			imported++
		}
		// 账号处理：
		//   1) 备份文件里带账号（_ACCT/_PWHASH）→ 直接还原原密码哈希，不重新算；
		//   2) 本库已有该账号 → 保留原密码，不重新算、也不进入初始密码列表；
		//   3) 都没有 → 给出按姓名派生的初始密码（首次登录时才建号）。
		username := m.Name
		if person.acct != "" {
			username = person.acct
		}
		var exists int
		h.DB.QueryRow(`SELECT COUNT(1) FROM users WHERE username = ?`, username).Scan(&exists)
		if person.acct != "" && person.pwHash != "" {
			if exists == 0 {
				role := restorableRole(person.acRole)
				nc := person.pwChg
				if nc < 0 {
					nc = 0
				}
				if _, e := h.DB.Exec(`INSERT INTO users (username, password, role, branch, need_change_pw) VALUES (?,?,?,'',?)`,
					username, person.pwHash, role, nc); e == nil {
					restored++
				} else {
					parser.warn(fmt.Sprintf("恢复 %s 账号失败: %s", username, e.Error()))
				}
			}
		} else if exists == 0 {
			// 账号首次登录时才自动建号，初始密码与 resolveLoginUser 保持一致（固定密码开关开→固定值）
			accounts = append(accounts, namePw{Name: username, Password: InitialPassword(h.DB, func() string { return deriveNamePassword(m.Name, salt) })})
		}
	}

	// 回填父母关系（仅对当前无父母的新建记录，避免覆盖已有数据）
	for i := range people {
		person := &people[i]
		if person.xid == "" {
			continue
		}
		mid, ok := idByXid[person.xid]
		if !ok || mid == 0 {
			continue
		}
		var fid, moid int64
		if person.fatherX != "" {
			fid = idByXid[person.fatherX]
		}
		if person.motherX != "" {
			moid = idByXid[person.motherX]
		}
		if fid == 0 && moid == 0 {
			continue
		}
		if _, e := h.DB.Exec(`UPDATE members SET father_id=?, mother_id=? WHERE id=? AND father_id=0 AND mother_id=0`,
			fid, moid, mid); e == nil {
			linked++
		}
	}

	// 回填配偶（spouses 表）：FAM 里 @I 引用的配偶写成 linked_member_id 关联，姓名文本写成谱外配偶；
	// 以前这里要么只建了姓名、要么一条都没建（配偶不显示）——详见 importGedcomSpouses。
	spouseAdded, spouseLinked := h.importGedcomSpouses(people, idByXid)

	c.JSON(http.StatusOK, gin.H{
		"ok":            true,
		"imported":      imported,
		"skipped":       skipped,
		"restored":      restored,
		"linked":        linked,
		"spouse_added":  spouseAdded,
		"spouse_linked": spouseLinked,
		"warnings":      parser.warnings,
		"accounts":      accounts,
	})
}

// importGedcomSpouses 把 GEDCOM 家庭记录解析出的配偶写进 spouses 表（返回新增条数、补关联条数）。
//
// 口径：
//   - 所属成员的配偶记录由 FAM 里的 WIFE/HUSB 推出（parse 已按「有父母的一方是谱内成员」定归属）；
//   - @I 引用的配偶（同一份文件里的成员）→ linked_member_id = 该成员 id，姓名取成员姓名；
//     不给被选成员另建成员档案、也不重复建配偶记录（已有同名或已关联这位成员的记录只补关联）；
//   - 姓名文本（本系统导出格式的谱外配偶）→ 按姓名建 spouses 记录，名分随 2 NOTE，
//     空/未知一律按「正配」——名分为空时世系图/谱书按 正配/继配/侧室 过滤会把配偶整条丢掉；
//   - 婚次：接在该成员已有配偶之后，最后按名分优先统一编号 1..N（与手动录入/Excel 导入同口径）；
//   - 补关联是幂等的：重复导入同一份 GEDCOM 不会重复建记录。
func (h *GedcomHandler) importGedcomSpouses(people []gedcomPerson, idByXid map[string]int64) (added, linked int) {
	if len(people) == 0 {
		return 0, 0
	}
	tx, err := h.DB.Begin()
	if err != nil {
		return 0, 0
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()

	resolved := dbpkg.ResolveSpouseLinkedMembers(tx)
	namesByOwner := map[int64]map[string]int64{} // 所属成员 → 配偶姓名 → 配偶记录 id
	linkedByOwner := map[int64]map[int64]bool{}  // 所属成员 → 已关联的成员 id
	maxOrder := map[int64]int{}                  // 所属成员 → 已有最大婚次
	load := func(ownerID int64) {
		if _, ok := namesByOwner[ownerID]; ok {
			return
		}
		namesByOwner[ownerID] = map[string]int64{}
		linkedByOwner[ownerID] = map[int64]bool{}
		rows, qerr := tx.Query(`SELECT id, COALESCE(name,''), COALESCE(surname,''), COALESCE(given_name,''), COALESCE(sort_order,0)
			FROM spouses WHERE member_id = ? ORDER BY COALESCE(sort_order,0), id`, ownerID)
		if qerr != nil {
			return
		}
		defer rows.Close()
		for rows.Next() {
			var id int64
			var name, surname, given string
			var order int
			if rows.Scan(&id, &name, &surname, &given, &order) != nil {
				continue
			}
			if full := personName(name, surname, given); full != "" {
				if _, dup := namesByOwner[ownerID][full]; !dup {
					namesByOwner[ownerID][full] = id
				}
			}
			if l := resolved[id]; l > 0 {
				linkedByOwner[ownerID][l] = true
			}
			if order > maxOrder[ownerID] {
				maxOrder[ownerID] = order
			}
		}
	}
	// 只补关联（不新建）的记录：先收集、最后统一写，避免与本次新增的记录判重互相干扰
	type pendingLink struct{ id, memberID int64 }
	var pendingLinks []pendingLink
	touched := map[int64]bool{}
	for i := range people {
		person := &people[i]
		ownerID := idByXid[person.xid]
		if ownerID == 0 || len(person.spouses) == 0 {
			continue
		}
		load(ownerID)
		for _, sp := range person.spouses {
			name := strings.TrimSpace(sp.Name)
			linkID := idByXid[sp.LinkedXid]
			if linkID == ownerID {
				linkID = 0
			}
			if name == "" && linkID > 0 {
				// 名字缺失时按成员记录取名（parse 通常已填）
				_ = tx.QueryRow(`SELECT COALESCE(NULLIF(name,''), surname || given_name) FROM members WHERE id = ?`, linkID).Scan(&name)
				name = strings.TrimSpace(name)
			}
			if name == "" {
				continue
			}
			// 已有同名配偶记录：只补关联，不重复建
			if sid, ok := namesByOwner[ownerID][name]; ok {
				if linkID > 0 && !linkedByOwner[ownerID][linkID] {
					pendingLinks = append(pendingLinks, pendingLink{id: sid, memberID: linkID})
					linkedByOwner[ownerID][linkID] = true
				}
				continue
			}
			if linkID > 0 && linkedByOwner[ownerID][linkID] {
				continue // 已有一条关联到这位成员的配偶记录（姓名可能不同），不重复建
			}
			surname, given := splitLinkedSpouseName(name)
			if linkID > 0 {
				// 关联成员：姓/名取成员记录（复姓/名讳与成员档案一致），姓名为空才按首字拆
				var ms, mg string
				if tx.QueryRow(`SELECT COALESCE(surname,''), COALESCE(given_name,'') FROM members WHERE id = ?`, linkID).Scan(&ms, &mg) == nil && (ms != "" || mg != "") {
					surname, given = ms, mg
				}
			}
			// 女儿（女性成员）的配偶名分固定「正配」、婚配类型（入赘/招赘/…）跟着文件走；
			// 儿子（男性成员）的配偶：名分保留文件里的名分（空/未知 → 正配）、婚配类型恒为空
			typ := normalizeGedcomSpouseType(sp.Type)
			sonInLaw := ""
			if g, ok := spouseOwnerGenderTx(tx, ownerID); ok && g == 2 {
				typ = "正配"
				sonInLaw = normalizeSonInLawType(sp.SonInLaw)
			}
			maxOrder[ownerID]++
			occupation, education := sp.Occupation, sp.Education
			if linkID > 0 {
				// 关联成员时不在配偶记录里再存一份职业/学历（读时按成员记录补齐）
				occupation, education = "", ""
			}
			res, e := tx.Exec(`INSERT INTO spouses (member_id, surname, given_name, name, type, sort_order, linked_member_id, occupation, education, son_in_law_type)
				VALUES (?,?,?,?,?,?,?,?,?,?)`,
				ownerID, surname, given, name, typ, maxOrder[ownerID], linkID, occupation, education, sonInLaw)
			if e != nil {
				continue
			}
			if sid, _ := res.LastInsertId(); sid > 0 {
				namesByOwner[ownerID][name] = sid
				if linkID > 0 {
					linkedByOwner[ownerID][linkID] = true
				}
				added++
				touched[ownerID] = true
			}
		}
	}
	for _, pl := range pendingLinks {
		if _, e := tx.Exec(`UPDATE spouses SET linked_member_id = ? WHERE id = ? AND COALESCE(linked_member_id,0) = 0`, pl.memberID, pl.id); e == nil {
			linked++
		}
	}
	for ownerID := range touched {
		// 名分优先（正配在最前）+ 婚次统一编号 1..N：与手动录入/Excel 导入同口径
		if err := reorderSpousesTx(tx, ownerID, 0, 0); err != nil {
			continue
		}
	}
	if err := tx.Commit(); err != nil {
		return added, linked
	}
	committed = true
	return added, linked
}

// normalizeGedcomSpouseType GEDCOM 导入的配偶名分归一：正配/继配/侧室（原配→正配、繁体归简体）；
// 空/未知一律「正配」（配偶名分为空会被世系图/谱书过滤掉，导入必须给默认值）。
func normalizeGedcomSpouseType(v string) string {
	switch strings.TrimSpace(v) {
	case "继配", "繼配":
		return "继配"
	case "侧室", "側室":
		return "侧室"
	default:
		return "正配"
	}
}

// splitLinkedSpouseName 配偶姓名拆成姓/名（与 Excel 导入同口径：首字为姓，其余为名，单字则名为空）
func splitLinkedSpouseName(name string) (surname, given string) {
	rs := []rune(strings.TrimSpace(name))
	if len(rs) == 0 {
		return "", ""
	}
	if len(rs) == 1 {
		return string(rs[0]), ""
	}
	return string(rs[0]), string(rs[1:])
}

// restorableRole 导入时允许还原的角色（不还原超级管理员，避免通过导入文件提权；账号非成员绑定）
func restorableRole(role string) string {
	switch role {
	case RoleMember, RoleElder, RoleBranchElder, RoleFinance, RoleChief:
		return role
	default:
		return RoleMember
	}
}

// GenerateGedcom 生成 GEDCOM 5.5.1 文本（不含账号，兼容旧调用，委托到 gedcom 包）
func GenerateGedcom(db *sql.DB) (string, error) {
	return gedcom.Generate(db)
}

// GenerateGedcomWithAccounts 生成含成员账号（密码哈希）的 GEDCOM，用于带账号密码的备份
func GenerateGedcomWithAccounts(db *sql.DB) (string, error) {
	return gedcom.GenerateWithAccounts(db, true)
}

// Export 导出 GEDCOM 5.5.1（直接下载）
// GET /api/gedcom/export
func (h *GedcomHandler) Export(c *gin.Context) {
	// 仅理事长/超级管理员导出时附带账号密码哈希（能导也能导回；普通成员导出不含账号信息）
	role := c.GetString("role")
	withAccounts := role == RoleChief || role == RoleSuperAdmin
	text, err := gedcom.GenerateWithAccounts(h.DB, withAccounts)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.Header("Content-Type", "text/plain; charset=utf-8")
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=familytree_%s.ged", time.Now().Format("20060102")))
	c.String(http.StatusOK, text)
}

// gedcomPerson 解析后的个人记录
type gedcomPerson struct {
	xid     string // 记录标识 @I..@
	name    string
	zi      string
	hao     string
	sex     string
	birth   string
	death   string
	note    string
	occup   string
	educ    string
	title   string
	place   string   // RESI/PLAC（居住地/籍贯）
	burial  string   // BURI/PLAC（葬地）
	famc    string   // 父母家庭 @F..@
	fams    []string // 自己组建的家庭 @F..@
	fatherX string   // 解析出的父亲 @I..@
	motherX string   // 解析出的母亲 @I..@
	gen     int      // _GEN 自定义世代
	branch  string   // _BRAN
	rank    string   // _RANK
	surname string   // NAME/2 SURN
	given   string   // NAME/2 GIVN
	acct    string
	pwHash  string
	acRole  string
	pwChg   int
	spouses []memberSpouse
}

// gedcomFamSpouse 家庭记录里以「姓名文本」给出的配偶（本系统导出格式：1 WIFE 王氏 + 2 NOTE 正配）
type gedcomFamSpouse struct {
	Name       string
	Type       string
	SonInLaw   string
	Occupation string
	Education  string
}

// gedcomFamily GEDCOM 家庭记录（用于还原父母与配偶）
//
// FAM 记录同时表示「父母关系」和「婚姻关系」，两种来源都要还原成 spouse 记录：
//   - @I..@ 引用（标准 GEDCOM，其它软件导出的都是这种）：双方都是 INDI 成员，
//     不能只取第一个 WIFE 当母亲、其余丢掉，否则导进来只有成员没有配偶关系；
//   - 姓名文本（本系统导出格式的谱外配偶）：按姓名建配偶记录，2 NOTE/OCCU/EDUC 跟着该配偶。
type gedcomFamily struct {
	xid           string
	husb          string            // @I..@
	wife          string            // 第一个 WIFE @I..@（子女的母亲）
	wifeRefs      []string          // 所有 WIFE @I..@（婚姻关系）
	husbText      []string          // 以姓名文本给出的 HUSB（非标准写法，兼容）
	spouseTexts   []gedcomFamSpouse // 以姓名文本给出的 WIFE（本系统导出格式的谱外配偶）
	spouseTextIdx int               // 最近一条 spouseTexts 的下标（供 2 NOTE/OCCU/EDUC 归属），-1=无
	chil          []string          // @I..@
}

// 简易 GEDCOM 解析器：解析个人 + 家庭记录，回填父母与世代
func (p *gedcomParser) parse() []gedcomPerson {
	var people []gedcomPerson
	var current *gedcomPerson
	var curFam *gedcomFamily
	fams := map[string]*gedcomFamily{}
	// 家庭记录的原始先后顺序（map 遍历无序：配偶/婚次必须按文件里的 FAM 顺序来，结果才可复现）
	var famList []*gedcomFamily
	flushFam := func() {
		if curFam != nil && curFam.xid != "" {
			if _, dup := fams[curFam.xid]; !dup {
				famList = append(famList, curFam)
			}
			fams[curFam.xid] = curFam
		}
	}
	re := regexp.MustCompile(`^(\d+)\s+(@[^@]+@)?\s*(\w+)\s*(.*)$`)

	var lastName string
	var prevName string
	// 事件上下文（BIRT/DEAT/RESI/BURI）：GEDCOM 里 2 DATE / 2 PLAC 属于上一条 1 级事件。
	// 以前不区分上下文：所有 2 DATE 都当出生日期（1 DEAT/2 DATE 的卒年丢了、只剩生年），
	// PLAC 后写覆盖前写（1 BURI/2 PLAC 会把籍贯顶成葬地）。
	lastEvent := ""
	scanner := bufio.NewScanner(strings.NewReader(strings.Join(p.lines, "\n")))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		m := re.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		level, _ := strconv.Atoi(m[1])
		xref := strings.TrimSpace(m[2])
		tag := m[3]
		value := strings.TrimSpace(m[4])

		switch tag {
		case "INDI":
			if current != nil {
				people = append(people, *current)
			}
			flushFam()
			curFam = nil
			current = &gedcomPerson{pwChg: -1, xid: xref}
			lastEvent = ""
		case "FAM":
			if current != nil {
				people = append(people, *current)
				current = nil
			}
			flushFam()
			curFam = &gedcomFamily{xid: xref, spouseTextIdx: -1}
			lastEvent = ""
		case "NAME":
			if current != nil && level == 1 {
				prevName = current.name
				lastName = value
				current.name = value
			}
		case "GIVN":
			if current != nil {
				current.given = value
			}
		case "SURN":
			if current != nil {
				current.surname = value
			}
		case "SEX":
			if current != nil {
				current.sex = value
			}
		case "BIRT":
			if current != nil && level == 1 {
				lastEvent = "BIRT"
			}
		case "DEAT":
			if current != nil && level == 1 {
				lastEvent = "DEAT"
			}
		case "RESI":
			if current != nil && level == 1 {
				lastEvent = "RESI"
			}
		case "BURI":
			if current != nil && level == 1 {
				lastEvent = "BURI"
			}
		case "DATE":
			if level == 2 && current != nil {
				if lastEvent == "DEAT" {
					current.death = appendIfEmpty(current.death, value)
				} else {
					current.birth = appendIfEmpty(current.birth, value)
				}
			}
		case "TITL":
			if current != nil {
				current.title = value
			}
		case "OCCU":
			if current != nil {
				current.occup = value
			} else if curFam != nil && level == 2 && curFam.spouseTextIdx >= 0 {
				curFam.spouseTexts[curFam.spouseTextIdx].Occupation = value
			}
		case "EDUC":
			if current != nil {
				current.educ = value
			} else if curFam != nil && level == 2 && curFam.spouseTextIdx >= 0 {
				curFam.spouseTexts[curFam.spouseTextIdx].Education = value
			}
		case "NOTE":
			if current != nil {
				current.note = value
			} else if curFam != nil && level == 2 && curFam.spouseTextIdx >= 0 && value != "" {
				// 本系统导出的 1 WIFE <姓名> 后跟 2 NOTE <名分>（正配/继配/侧室）
				curFam.spouseTexts[curFam.spouseTextIdx].Type = value
			}
		case "_SIL":
			if curFam != nil && level == 2 && curFam.spouseTextIdx >= 0 && value != "" {
				curFam.spouseTexts[curFam.spouseTextIdx].SonInLaw = value
			}
		case "PLAC":
			if current != nil && level == 2 {
				if lastEvent == "BURI" {
					current.burial = value
				} else {
					// RESI/PLAC 是籍贯/居住地；BIRT/DEAT 的 PLAC 只作籍贯兜底（先到先得，不覆盖）
					current.place = appendIfEmpty(current.place, value)
				}
			}
		case "FAMC":
			if current != nil {
				current.famc = value
			}
		case "FAMS":
			if current != nil && value != "" {
				current.fams = append(current.fams, value)
			}
		case "_GEN":
			if current != nil {
				current.gen, _ = strconv.Atoi(value)
			}
		case "_BRAN":
			if current != nil {
				current.branch = value
			}
		case "_RANK":
			if current != nil {
				current.rank = value
			}
		case "_ACCT":
			if current != nil {
				current.acct = value
			}
		case "_PWHASH":
			if current != nil {
				current.pwHash = value
			}
		case "_ACROLE":
			if current != nil {
				current.acRole = value
			}
		case "_PWCHG":
			if current != nil {
				current.pwChg, _ = strconv.Atoi(value)
			}
		case "HUSB":
			if curFam != nil {
				if strings.HasPrefix(value, "@") {
					if curFam.husb == "" {
						curFam.husb = value
					}
				} else if value != "" {
					curFam.husbText = append(curFam.husbText, value)
					curFam.spouseTextIdx = -1
				}
			}
		case "WIFE":
			if curFam != nil {
				if strings.HasPrefix(value, "@") {
					// 标准 GEDCOM：WIFE 是成员引用（可能是配偶，也可能是子女的母亲），全部记下来
					curFam.wifeRefs = append(curFam.wifeRefs, value)
					if curFam.wife == "" {
						curFam.wife = value
					}
					curFam.spouseTextIdx = -1
				} else if value != "" {
					// 本系统导出格式：1 WIFE <姓名> 是谱外配偶（无成员档案），后面的 2 NOTE/OCCU/EDUC 属于它
					curFam.spouseTexts = append(curFam.spouseTexts, gedcomFamSpouse{Name: value})
					curFam.spouseTextIdx = len(curFam.spouseTexts) - 1
				}
			}
		case "CHIL":
			if curFam != nil && value != "" {
				curFam.chil = append(curFam.chil, value)
			}
		case "TYPE":
			// 本系统导出的 NAME 后跟 "2 TYPE zi/hao" 表示该 NAME 是字/号，需回滚姓名
			if level == 2 && current != nil && lastName != "" {
				if value == "zi" {
					current.zi = lastName
					current.name = prevName
				} else if value == "hao" {
					current.hao = lastName
					current.name = prevName
				}
				lastName = ""
			}
		}
	}
	if current != nil {
		people = append(people, *current)
	}
	flushFam()

	// 回填父母（FAMC → 家庭 → HUSB/WIFE）
	byX := map[string]*gedcomPerson{}
	for i := range people {
		if people[i].xid != "" {
			byX[people[i].xid] = &people[i]
		}
	}
	for i := range people {
		if people[i].famc == "" {
			continue
		}
		if fam := fams[people[i].famc]; fam != nil {
			if fam.husb != "" {
				people[i].fatherX = fam.husb
			}
			if fam.wife != "" {
				people[i].motherX = fam.wife
			}
		}
	}

	// 回填配偶（FAM 记录 → spouses）：
	//   1) 本系统导出的「WIFE 姓名文本」（谱外配偶）：按姓名建配偶记录（名分随 2 NOTE）；
	//   2) 标准 GEDCOM 的「WIFE/HUSB @I..@ 引用」（双方都是 INDI 成员）：也要建成配偶记录，
	//      并以 linked_member_id 关联到对方成员——以前只处理姓名文本，从别的族谱软件导入后
	//      spouses 表里一条都没有，世系图/谱书「只有男性，配偶不显示」；
	//   3) 归属：有父母（FAMC）的一方是谱内成员，配偶记在他/她名下（入赘方向也能对上）；
	//      双方都有/都没有父母时按传统记在丈夫名下；
	//   4) 同一个人的两种写法（姓名文本 + @I 引用，如本系统导出会同时写配偶名与子女的母亲引用）
	//      合并成一条，不重复建配偶。
	addSpouse := func(owner *gedcomPerson, sp memberSpouse) {
		if owner == nil || (sp.Name == "" && sp.LinkedXid == "") {
			return
		}
		for i := range owner.spouses {
			ex := &owner.spouses[i]
			if sp.LinkedXid != "" && ex.LinkedXid == sp.LinkedXid {
				return
			}
			if ex.Name != "" && ex.Name == sp.Name && (ex.LinkedXid == "" || sp.LinkedXid == "") {
				if ex.LinkedXid == "" && sp.LinkedXid != "" {
					ex.LinkedXid = sp.LinkedXid
				}
				return
			}
		}
		owner.spouses = append(owner.spouses, sp)
	}
	// 先挂姓名文本（本系统导出格式；顺序即婚次），再挂 @I 引用（同名时并入上面那一条）
	for _, fam := range famList {
		if fam.husb == "" {
			continue
		}
		hp := byX[fam.husb]
		if hp == nil {
			continue
		}
		for _, sp := range fam.spouseTexts {
			addSpouse(hp, memberSpouse{Name: sp.Name, Type: sp.Type, SonInLaw: sp.SonInLaw, Occupation: sp.Occupation, Education: sp.Education})
		}
	}
	for _, fam := range famList {
		if fam.husb == "" {
			continue
		}
		hp := byX[fam.husb]
		if hp == nil {
			continue
		}
		for _, wifeX := range fam.wifeRefs {
			wp := byX[wifeX]
			if wp == nil || wp.xid == hp.xid {
				continue
			}
			owner, other := hp, wp
			if wp.famc != "" && hp.famc == "" {
				owner, other = wp, hp // 女儿是谱内成员、丈夫是外姓（入赘）：配偶记在女儿名下
			}
			addSpouse(owner, memberSpouse{Name: gedcomFullName(*other), LinkedXid: other.xid, Type: "正配"})
		}
	}
	// 非标准写法：HUSB 只有姓名文本、WIFE 是 @I 引用 → 记在妻子名下
	for _, fam := range famList {
		if fam.husb != "" || len(fam.husbText) == 0 || len(fam.wifeRefs) == 0 {
			continue
		}
		wp := byX[fam.wifeRefs[0]]
		if wp == nil {
			continue
		}
		for _, hn := range fam.husbText {
			addSpouse(wp, memberSpouse{Name: hn})
		}
	}
	return people
}

// gedcomFullName 成员在 GEDCOM 里的全名（与 personToMember 同口径，供配偶记录取名）
func gedcomFullName(p gedcomPerson) string {
	if m := personToMember(p); m.Name != "" {
		return m.Name
	}
	return strings.TrimSpace(p.name)
}

func appendIfEmpty(existing, new string) string {
	if existing == "" {
		return new
	}
	return existing
}

// memberSpouse 简化配偶
type memberSpouse struct {
	Name       string
	Type       string
	Family     string
	LinkedXid  string // 标准 GEDCOM 家庭记录里以 @I..@ 给出的配偶（同一文件里的另一个成员）
	SonInLaw   string // 女儿配偶的婚配类型（2 _SIL 自定义标签：入赘/招赘/嫖赘/由聘子/女婿）
	Occupation string
	Education  string
}

// splitGedcomName 解析 GEDCOM 姓名：标准格式 "名 /姓/"，本系统导出为纯全名
func splitGedcomName(v string) (surname, given, full string) {
	v = strings.TrimSpace(v)
	if strings.Contains(v, "/") {
		i := strings.Index(v, "/")
		given = strings.TrimSpace(v[:i])
		rest := v[i+1:]
		if j := strings.Index(rest, "/"); j >= 0 {
			surname = strings.TrimSpace(rest[:j])
		} else {
			surname = strings.TrimSpace(rest)
		}
		return surname, given, strings.TrimSpace(surname + given)
	}
	return "", "", v
}

// gedcomGender 性别归一：标准 GEDCOM 用 M/F；其它族谱软件的导出也有写「女/FEMALE/女性」的
// （只认大写 F 会把女性成员当男性导入 → 「只有男性」）
func gedcomGender(sex string) int {
	switch strings.ToUpper(strings.TrimSpace(sex)) {
	case "F", "FEMALE", "女", "女性":
		return 2
	default:
		return 1
	}
}

// personToMember 将解析后的 GEDCOM 个人转为 Member
func personToMember(p gedcomPerson) Member {
	gender := gedcomGender(p.sex)
	surname, given, full := splitGedcomName(p.name)
	if p.surname != "" {
		surname = p.surname
	}
	if p.given != "" {
		given = p.given
	}
	return Member{
		Generation:     p.gen, // 0 表示待按父母链推算
		Surname:        surname,
		GivenName:      given,
		Name:           full,
		Zi:             p.zi,
		Hao:            p.hao,
		Gender:         gender,
		Branch:         p.branch,
		Rank:           p.rank,
		BirthGregorian: p.birth,
		DeathGregorian: p.death,
		Title:          firstNonEmptyStr(p.title, p.occup),
		Occupation:     p.occup,
		Education:      p.educ,
		Biography:      p.note,
		NativePlace:    p.place,
		BurialPlace:    p.burial,
		ClanType:       "本生",
	}
}
