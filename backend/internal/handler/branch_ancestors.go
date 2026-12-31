package handler

import (
	"database/sql"
	"strings"

	"github.com/gin-gonic/gin"
)

// 房支/子分支世系图带直系祖先链（属主定论 2026-12-29）：
// 选某个子分支生成世系图时，所选分支根人物上方补直系祖先链到始祖，
// 单线每代一人、标注「直系祖先」，不带祖先的其他子孙，像老谱简单图一样明白出处。
//
// 口径：
//   - 祖先链沿「实际挂靠父」上行：主嗣父/养父（过继双挂关时有生父则沿生父）
//     > 入赘挂岳父 > 生父/生母 > 嗣祖（无生父时）。
//   - 只补房支范围外的人；范围内的祖先本来就在图里。防环（父位成环时截断）。
//   - 接口默认不带（成员列表/配偶列表等管理视图不受影响），世系视图显式传
//     include_ancestors=1 默认带上；返回行带 direct_ancestor=true 供界面标注。

// includeAncestorsParam 是否要求带直系祖先链
func includeAncestorsParam(c *gin.Context) bool {
	v := strings.TrimSpace(c.Query("include_ancestors"))
	return v == "1" || v == "true"
}

type ancestorPerson struct {
	id, fatherID, motherID int64
	gender                 int64
	clanType               string
	fosterFatherID         int64
	birthFatherText        string
}

type ancestorAdoption struct {
	fatherID int64
	kind     string
}

// ancestorHangParent 实际挂靠父（与各世系视图建树口径一致，见文件头）。
// persons 为全量成员；adoptions 按 member_id 分组（已按 sort_order 排序）；
// spouseLinked 为 member_id → 其配偶记录 linked_member_id 列表。
func ancestorHangParent(p *ancestorPerson, persons map[int64]*ancestorPerson,
	adoptions map[int64][]ancestorAdoption, spouseLinked map[int64][]int64,
	dualHang, ruzhuiHangOn bool, childMothers map[int64]map[int64]int) int64 {
	if p == nil {
		return 0
	}
	bioID := p.fatherID
	if bioID == 0 {
		bioID = p.motherID
	}
	// 主承嗣父：首个本谱嗣父（非生父本人），没有则养父（与 adoptHangPlan/fillAdoptFather 同口径）
	var primary, zuID int64
	hasAdoptFather := p.fosterFatherID > 0
	for _, a := range adoptions[p.id] {
		if a.fatherID <= 0 {
			continue
		}
		switch a.kind {
		case "嗣父", "养父":
			hasAdoptFather = true
		case "嗣祖":
			if zuID == 0 {
				zuID = a.fatherID
			}
		}
	}
	for _, kind := range []string{"嗣父", "养父"} {
		for _, a := range adoptions[p.id] {
			if a.kind == kind && a.fatherID > 0 && a.fatherID != bioID {
				primary = a.fatherID
				break
			}
		}
		if primary > 0 {
			break
		}
	}
	if primary > 0 {
		if !dualHang && bioID > 0 {
			return bioID // 过继显示关：本人只挂生父，祖先链也沿生父
		}
		return primary
	}
	// 入赘挂岳父：男 + 无生父 + 非过继 + 妻为本谱女（子女之母优先，
	// 已标入赘时配偶记录互链兜底）+ 岳父在本谱。与 ruzhuiHangParents 同口径。
	if ruzhuiHangOn && p.gender == 1 && p.fatherID == 0 && !hasAdoptFather {
		wifeID := int64(0)
		bestN := -1
		for wid, n := range childMothers[p.id] {
			if n > bestN || (n == bestN && (wifeID == 0 || wid < wifeID)) {
				wifeID, bestN = wid, n
			}
		}
		if wifeID == 0 && isRuzhuiClanType(p.clanType) {
			// 他名下配偶记录 linked 指向妻，或妻名下记录 linked 指向他
			for _, sid := range spouseLinked[p.id] {
				if w := persons[sid]; w != nil && w.gender == 2 {
					wifeID = sid
					break
				}
			}
			if wifeID == 0 {
				for mid, sids := range spouseLinked {
					w := persons[mid]
					if w == nil || w.gender != 2 {
						continue
					}
					for _, sid := range sids {
						if sid == p.id {
							wifeID = mid
							break
						}
					}
					if wifeID > 0 {
						break
					}
				}
			}
		}
		if wife := persons[wifeID]; wife != nil && wife.fatherID > 0 && wife.fatherID != p.id {
			return wife.fatherID
		}
	}
	if bioID > 0 {
		return bioID
	}
	// 无生父/生母：嗣祖承嗣的祖辈即出处（垂珠体同口径挂嗣祖）
	return zuID
}

// computeDirectAncestors 给定房支范围成员集合，算范围外直系祖先集合。
// 从每个范围内成员沿挂靠父上行：范围外的人收进祖先集并继续上行，
// 重新进入范围（房支归属交错）时停下——那位范围内成员自己的上行会覆盖其上。
func computeDirectAncestors(persons map[int64]*ancestorPerson,
	adoptions map[int64][]ancestorAdoption, spouseLinked map[int64][]int64,
	scope map[int64]bool, dualHang, ruzhuiHangOn bool) map[int64]bool {
	// 子女之母计数（入赘妻推断）：fatherID -> motherID -> 子女数（母须本谱女性）
	childMothers := map[int64]map[int64]int{}
	for _, c := range persons {
		if c.fatherID <= 0 || c.motherID <= 0 || c.fatherID == c.motherID {
			continue
		}
		if w := persons[c.motherID]; w == nil || w.gender != 2 {
			continue
		}
		if childMothers[c.fatherID] == nil {
			childMothers[c.fatherID] = map[int64]int{}
		}
		childMothers[c.fatherID][c.motherID]++
	}
	ancestors := map[int64]bool{}
	for id := range scope {
		seen := map[int64]bool{id: true}
		cur := persons[id]
		for cur != nil {
			pid := ancestorHangParent(cur, persons, adoptions, spouseLinked, dualHang, ruzhuiHangOn, childMothers)
			if pid <= 0 || seen[pid] {
				break // 到始祖 / 父位成环截断
			}
			seen[pid] = true
			if scope[pid] {
				break
			}
			ancestors[pid] = true
			cur = persons[pid]
		}
	}
	return ancestors
}

// directAncestorIDs 从库里算房支范围外的直系祖先 id 集合（全量关系只读，不改数据）。
func directAncestorIDs(db *sql.DB, scope map[int64]bool) map[int64]bool {
	if len(scope) == 0 {
		return nil
	}
	persons := map[int64]*ancestorPerson{}
	rows, err := db.Query(`SELECT id, COALESCE(father_id,0), COALESCE(mother_id,0), COALESCE(gender,0),
		COALESCE(clan_type,''), COALESCE(foster_father_id,0), COALESCE(birth_father_text,'') FROM members`)
	if err != nil {
		return nil
	}
	for rows.Next() {
		p := &ancestorPerson{}
		if rows.Scan(&p.id, &p.fatherID, &p.motherID, &p.gender, &p.clanType, &p.fosterFatherID, &p.birthFatherText) == nil {
			persons[p.id] = p
		}
	}
	rows.Close()
	adoptions := map[int64][]ancestorAdoption{}
	if arows, aerr := db.Query(`SELECT member_id, COALESCE(father_id,0), COALESCE(kind,'嗣父')
		FROM member_adoptions ORDER BY member_id, sort_order, id`); aerr == nil {
		for arows.Next() {
			var mid int64
			var a ancestorAdoption
			if arows.Scan(&mid, &a.fatherID, &a.kind) == nil {
				if strings.TrimSpace(a.kind) == "" {
					a.kind = "嗣父"
				}
				adoptions[mid] = append(adoptions[mid], a)
			}
		}
		arows.Close()
	}
	// 配偶关联（不写库）：spouses.linked_member_id 存在时读它（前批 PR 引入，
	// 未合入时列不存在则跳过，入赘妻仍可经子女之母推断）。
	spouseLinked := map[int64][]int64{}
	if srows, serr := db.Query(`SELECT member_id, COALESCE(linked_member_id,0) FROM spouses WHERE COALESCE(linked_member_id,0) > 0`); serr == nil {
		for srows.Next() {
			var mid, lid int64
			if srows.Scan(&mid, &lid) == nil && lid > 0 {
				spouseLinked[mid] = append(spouseLinked[mid], lid)
			}
		}
		srows.Close()
	}
	return computeDirectAncestors(persons, adoptions, spouseLinked, scope,
		AdoptionDualHang(db), RuzhuiHangFatherInLaw(db))
}

// branchScopeWithAncestors 解析房支范围并按需补直系祖先。
// 返回 (scopeIDs, ancestorIDs)：无房支过滤时 scopeIDs=nil（全量，祖先无从谈起）。
func branchScopeWithAncestors(c *gin.Context, db *sql.DB) (scopeIDs []int64, ancestorIDs map[int64]bool) {
	raw := BranchMemberIDs(c, db)
	if raw == nil {
		return nil, nil
	}
	scope := map[int64]bool{}
	for _, v := range raw {
		if id, ok := v.(int64); ok {
			scopeIDs = append(scopeIDs, id)
			scope[id] = true
		}
	}
	if includeAncestorsParam(c) {
		ancestorIDs = directAncestorIDs(db, scope)
	}
	return scopeIDs, ancestorIDs
}

// AdoptionDualHang / RuzhuiHangFatherInLaw 显示开关读取（默认开）。
// 本批独立合并时无设置界面、缺设置按默认开（与前端本地补链默认一致）；
// 若后续合入开关设置批，后端同键生效，前端本地补链需同步传 opts。
func AdoptionDualHang(db *sql.DB) bool {
	return getSetting(db, "adoption_dual_hang") != "false"
}

func RuzhuiHangFatherInLaw(db *sql.DB) bool {
	return getSetting(db, "ruzhui_hang_father_in_law") != "false"
}
