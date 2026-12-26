package handler

import (
	"database/sql"
	"fmt"
	"net/http"
	"sort"
	"strings"

	"github.com/gin-gonic/gin"
)

// ===== 世代自动顺移（2026-12-25）=====
//
// 用户场景（创修族谱）：A 目前是第 1 世，新增 B（当作父亲），再把 A 的生父设成 B ——
// 应该自动变成「B 第 1 世、A 第 2 世」，A 的子孙也跟着各 +1。
//
// 规则（前后端同口径，后端为兜底，前端绕不过去）：
//  1. 前向推算（前端表单）：选生父/生母/嗣父 → 子世代 = 父世代 + 1；嗣祖 → 祖父世代 + 2。
//  2. 冲突顺移（保存时）：
//     - 被编辑成员的（新）生父/生母世代 >= 本人世代（或父/母世代缺失而本人有世代）时，
//       以该父/母为根：根世代 = 其整支子树里最上层的世代（父无世代时取子世代 - 1），
//       再按相对层数重算整支子树：父 = X，子 = X+1，孙 = X+2 …
//     - 本人世代发生变化（含选择生父后自动改世代）且本人有后代时，后代按相对层数跟随。
//     - 内纪下限 1，外纪下限 0；不改 record_type；子树之外的成员一律不动。
//     - 只在「本次保存确实改了世代/父母关系」时触发：只改名字等其它字段不碰老数据。
//  3. 保存前前端 POST /api/members/generation-preview 取「谁从几世变几世」并弹确认；
//     用户取消则不发保存请求。后端在 Create/Update 里仍会重算并落库（草稿审核同样生效）。

// GenerationChange 一位成员的世代调整（顺移前后对照）
type GenerationChange struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	From       int    `json:"from"`
	To         int    `json:"to"`
	Changed    bool   `json:"changed"`
	Root       bool   `json:"root"`  // 本次重排的根（父/母/本人）
	Depth      int    `json:"depth"` // 相对重排根的层数（根 = 0）
	Relation   string `json:"relation"`
	RecordType string `json:"record_type,omitempty"`
	IsNew      bool   `json:"is_new,omitempty"`
}

// GenerationPlan 一次保存的世代顺移计划（预览接口原样返回，保存时同口径落库）
type GenerationPlan struct {
	Conflict       bool               `json:"conflict"` // 是否发生顺移（有成员世代被改）
	Changes        []GenerationChange `json:"changes"`
	SelfGeneration int                `json:"self_generation"` // 保存后本成员应写入的世代（可能被顺移调整）
	Reason         string             `json:"reason,omitempty"`
}

type genGraphNode struct {
	ID         int64
	Name       string
	Gen        int
	RecordType string
	FatherID   int64
	MotherID   int64
	IsNew      bool
}

func generationFloor(recordType string) int {
	if isWaijiRecord(recordType) {
		return 0
	}
	return 1
}

// lineageParentOfNode 世系挂树上辈：有生父取生父，无生父取生母（与前端 utils/lineage.js 同口径）
func lineageParentOfNode(n *genGraphNode) int64 {
	if n == nil {
		return 0
	}
	if n.FatherID > 0 {
		return n.FatherID
	}
	if n.MotherID > 0 {
		return n.MotherID
	}
	return 0
}

// loadGenerationGraph 读全体成员的世代/父母/类型（顺移只读这几列）
func loadGenerationGraph(db *sql.DB) (map[int64]*genGraphNode, error) {
	rows, err := db.Query(`SELECT id, COALESCE(name,''), COALESCE(generation,0), COALESCE(record_type,''),
		COALESCE(father_id,0), COALESCE(mother_id,0) FROM members`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]*genGraphNode{}
	for rows.Next() {
		n := &genGraphNode{}
		if err := rows.Scan(&n.ID, &n.Name, &n.Gen, &n.RecordType, &n.FatherID, &n.MotherID); err != nil {
			return nil, err
		}
		out[n.ID] = n
	}
	return out, rows.Err()
}

// generationChildrenIndex 建「上辈 → 子女」索引（只认世系挂树上辈）
func generationChildrenIndex(nodes map[int64]*genGraphNode) map[int64][]int64 {
	kids := map[int64][]int64{}
	for id, n := range nodes {
		p := lineageParentOfNode(n)
		if p > 0 {
			if _, ok := nodes[p]; ok {
				kids[p] = append(kids[p], id)
			}
		}
	}
	for p := range kids {
		list := kids[p]
		sort.Slice(list, func(i, j int) bool { return list[i] < list[j] })
	}
	return kids
}

// generationSubtree 以 root 为根收集整支子树与相对层数。
// linkChild > 0 时把该成员临时当作 root 的子女（本次新设定的父子关系可能还不是世系上辈，
// 例如把生母设成本人族成员的父亲 —— 仍要把该子女及其后代算进来）。
func generationSubtree(nodes map[int64]*genGraphNode, kids map[int64][]int64, root, linkChild int64) ([]int64, map[int64]int) {
	depth := map[int64]int{}
	if nodes[root] == nil {
		return nil, depth
	}
	depth[root] = 0
	order := []int64{root}
	queue := []int64{root}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		next := append([]int64{}, kids[cur]...)
		if cur == root && linkChild > 0 && linkChild != root && nodes[linkChild] != nil {
			found := false
			for _, k := range next {
				if k == linkChild {
					found = true
					break
				}
			}
			if !found {
				next = append(next, linkChild)
			}
		}
		sort.Slice(next, func(i, j int) bool { return next[i] < next[j] })
		for _, k := range next {
			if _, seen := depth[k]; seen {
				continue
			}
			depth[k] = depth[cur] + 1
			order = append(order, k)
			queue = append(queue, k)
		}
	}
	return order, depth
}

// generationRebase 以 rootID 为根重排整支：根世代 = 子树里最上层（现有合法世代的最小值；
// 根没有世代时按子世代 - 1），再按相对层数重算。返回整支的层数表。
func generationRebase(nodes map[int64]*genGraphNode, kids map[int64][]int64, rootID, linkChild int64) ([]int64, map[int64]int) {
	order, depth := generationSubtree(nodes, kids, rootID, linkChild)
	root := nodes[rootID]
	if root == nil {
		return order, depth
	}
	anchor := 0
	if generationValid(root.RecordType, root.Gen) {
		anchor = root.Gen
		for _, id := range order {
			n := nodes[id]
			if generationValid(n.RecordType, n.Gen) && n.Gen < anchor {
				anchor = n.Gen
			}
		}
	} else if linkChild > 0 && nodes[linkChild] != nil {
		// 父无世代 → 按子的世代 - 1（下面再按各成员的下限兜底）
		anchor = nodes[linkChild].Gen - 1
	} else {
		anchor = generationFloor(root.RecordType)
	}
	x := anchor
	if f := generationFloor(root.RecordType); x < f {
		x = f
	}
	// 任何成员都不能被算到自己的下限以下（内纪 ≥1、外纪 ≥0）
	for _, id := range order {
		n := nodes[id]
		if need := generationFloor(n.RecordType) - depth[id]; need > x {
			x = need
		}
	}
	for _, id := range order {
		nodes[id].Gen = x + depth[id]
	}
	return order, depth
}

func generationRelationName(depth int) string {
	switch depth {
	case 1:
		return "子"
	case 2:
		return "孙"
	case 3:
		return "曾孙"
	case 4:
		return "玄孙"
	default:
		return "后代"
	}
}

// planGenerationShift 计算本次保存的世代顺移计划（只读，不写库）。
// editingID > 0：编辑已有成员；editingID == 0：新增成员（m 为待新增数据）。
func planGenerationShift(db *sql.DB, editingID int64, m *Member) (*GenerationPlan, error) {
	plan := &GenerationPlan{Changes: []GenerationChange{}}
	if m == nil {
		return plan, nil
	}
	nodes, err := loadGenerationGraph(db)
	if err != nil {
		return nil, err
	}

	isNew := editingID == 0
	selfID := editingID
	oldGen := 0
	oldFather, oldMother := int64(0), int64(0)
	if !isNew {
		old := nodes[editingID]
		if old == nil {
			plan.SelfGeneration = m.Generation
			return plan, nil
		}
		oldGen, oldFather, oldMother = old.Gen, old.FatherID, old.MotherID
	}
	plan.SelfGeneration = m.Generation
	// 触发条件：只有「世代或父母关系」变了才动整支；只改名字/生年等其它字段不碰老数据
	if !isNew && m.Generation == oldGen && m.FatherID == oldFather && m.MotherID == oldMother {
		return plan, nil
	}
	if isNew && m.FatherID <= 0 && m.MotherID <= 0 {
		return plan, nil // 新增的独立成员（无父母关系）不触发顺移
	}

	// 原始世代快照（顺移前），用于「谁从几世变几世」
	orig := make(map[int64]int, len(nodes)+1)
	for id, n := range nodes {
		orig[id] = n.Gen
	}
	if isNew {
		orig[selfID] = m.Generation
	}

	// 覆盖本次提交的数据（只在内存里）
	self := &genGraphNode{
		ID: selfID, Name: strings.TrimSpace(m.Name), Gen: m.Generation, RecordType: m.RecordType,
		FatherID: m.FatherID, MotherID: m.MotherID, IsNew: isNew,
	}
	if isNew {
		nodes[selfID] = self
	} else {
		self = nodes[editingID]
		self.Gen = m.Generation
		self.FatherID = m.FatherID
		self.MotherID = m.MotherID
		if strings.TrimSpace(m.RecordType) != "" {
			self.RecordType = m.RecordType
		}
		if nm := strings.TrimSpace(m.Name); nm != "" {
			self.Name = nm
		}
	}

	kids := generationChildrenIndex(nodes)
	roots := map[int64]bool{}
	reasons := []string{}

	parents := make([]struct {
		id  int64
		rel string
	}, 0, 2)
	if self.FatherID > 0 && self.FatherID != selfID {
		parents = append(parents, struct {
			id  int64
			rel string
		}{self.FatherID, "父"})
	}
	if self.MotherID > 0 && self.MotherID != selfID && self.MotherID != self.FatherID {
		parents = append(parents, struct {
			id  int64
			rel string
		}{self.MotherID, "母"})
	}

	// 父/母世代冲突：父/母 >= 本人（或父/母世代缺失而本人有）→ 以父/母为根整支重排。
	// 两边都可能冲突（父、母各有各的支），最多迭代几轮直到都自洽。
	for pass := 0; pass < 4; pass++ {
		did := false
		for _, p := range parents {
			pn := nodes[p.id]
			if pn == nil {
				continue
			}
			conflict := false
			if generationValid(self.RecordType, self.Gen) {
				if !generationValid(pn.RecordType, pn.Gen) || pn.Gen >= self.Gen {
					conflict = true
				}
			}
			if !conflict {
				continue
			}
			generationRebase(nodes, kids, p.id, selfID)
			roots[p.id] = true
			reasons = append(reasons, fmt.Sprintf("%s「%s」世代冲突，按父系重排", p.rel, pn.Name))
			did = true
		}
		if !did {
			break
		}
	}

	// 本人世代变化（选生父后自动改世代 / 手动改世代 / 父系冲突顺延）→ 后代按相对层数跟随
	selfGenChanged := isNew || self.Gen != oldGen
	if selfGenChanged {
		_, depth := generationSubtree(nodes, kids, selfID, 0)
		for id, d := range depth {
			if id == selfID {
				continue
			}
			n := nodes[id]
			want := self.Gen + d
			if f := generationFloor(n.RecordType); want < f {
				want = f
			}
			if n.Gen != want {
				n.Gen = want
			}
		}
	}

	plan.SelfGeneration = self.Gen

	// 组装「顺移前后」清单
	entries := map[int64]*GenerationChange{}
	addEntry := func(id int64) *GenerationChange {
		if e, ok := entries[id]; ok {
			return e
		}
		n := nodes[id]
		if n == nil {
			return nil
		}
		from := orig[id]
		e := &GenerationChange{
			ID: id, Name: n.Name, From: from, To: n.Gen, Changed: from != n.Gen,
			Root: roots[id], RecordType: n.RecordType, IsNew: n.IsNew,
		}
		entries[id] = e
		return e
	}
	anyChanged := false
	for id := range orig {
		n := nodes[id]
		if n == nil || n.Gen == orig[id] {
			continue
		}
		if e := addEntry(id); e != nil && e.Changed {
			anyChanged = true
		}
	}
	if !anyChanged {
		// 触发了检查但实际没有成员世代需要改 → 不弹确认、不动库
		return plan, nil
	}
	// 根（父/母/本人）即使世代没变也列进清单，让确认框能显示「B 第 1 世（不变）」
	for id := range roots {
		addEntry(id)
	}
	// 父/母锚点（世代没变也显示给用户看）
	for _, p := range parents {
		if pn := nodes[p.id]; pn != nil {
			addEntry(p.id)
		}
	}

	// 关系标注（相对被编辑成员）
	_, selfDepth := generationSubtree(nodes, kids, selfID, 0)
	for id, e := range entries {
		switch {
		case id == selfID:
			if isNew {
				e.Relation = "新增"
			} else {
				e.Relation = "本人"
			}
		case self.FatherID > 0 && id == self.FatherID:
			e.Relation = "父"
		case self.MotherID > 0 && id == self.MotherID:
			e.Relation = "母"
		case roots[id]:
			e.Relation = "重排根"
		default:
			if d, ok := selfDepth[id]; ok {
				e.Relation = generationRelationName(d)
			} else {
				e.Relation = "同支"
			}
		}
		if d, ok := selfDepth[id]; ok {
			e.Depth = d
		}
	}

	list := make([]GenerationChange, 0, len(entries))
	for _, e := range entries {
		list = append(list, *e)
	}
	priority := func(e GenerationChange) int {
		switch e.Relation {
		case "父", "母":
			return 0
		case "本人", "新增":
			return 1
		case "重排根":
			return 2
		default:
			return 3
		}
	}
	sort.Slice(list, func(i, j int) bool {
		pi, pj := priority(list[i]), priority(list[j])
		if pi != pj {
			return pi < pj
		}
		if list[i].Depth != list[j].Depth {
			return list[i].Depth < list[j].Depth
		}
		if list[i].To != list[j].To {
			return list[i].To < list[j].To
		}
		return list[i].ID < list[j].ID
	})
	plan.Changes = list
	plan.Conflict = true
	plan.Reason = strings.Join(reasons, "；")
	return plan, nil
}

// applyGenerationPlan 把顺移计划写库（跳过本成员本人：它的世代已随主 UPDATE/INSERT 写入）。
func applyGenerationPlan(db *sql.DB, plan *GenerationPlan, selfID int64) error {
	if plan == nil || len(plan.Changes) == 0 {
		return nil
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	for _, e := range plan.Changes {
		if e.ID <= 0 || e.ID == selfID || !e.Changed {
			continue
		}
		if _, err := tx.Exec(`UPDATE members SET generation = ? WHERE id = ?`, e.To, e.ID); err != nil {
			_ = tx.Rollback()
			return err
		}
	}
	return tx.Commit()
}

// PreviewGenerationPlan 预演保存时的世代顺移（只读，不写库）
// POST /api/members/generation-preview
func (h *MemberHandler) PreviewGenerationPlan(c *gin.Context) {
	var m Member
	if err := c.ShouldBindJSON(&m); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	id := m.ID
	if id > 0 {
		old, err := fetchMemberRow(h.DB, id)
		if err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "成员不存在"})
			return
		}
		// 与保存同口径先规整（世代非法保留原值、女性误写进 father_id 挪到生母）
		if err := checkUpdateGeneration(&m, old); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		normalizeParentRefOnWrite(h.DB, &m)
		if strings.TrimSpace(m.RecordType) == "" {
			m.RecordType = old.RecordType
		}
		if strings.TrimSpace(m.Name) == "" {
			m.Name = old.Name
		}
	} else if !generationValid(m.RecordType, m.Generation) {
		// 新增时世代非法：保存本身会被拒（400），预览不报顺移
		c.JSON(http.StatusOK, GenerationPlan{Changes: []GenerationChange{}, SelfGeneration: m.Generation})
		return
	}
	plan, err := planGenerationShift(h.DB, id, &m)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, plan)
}
