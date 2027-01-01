package handler

import (
	"fmt"
	"strings"

	dbpkg "familytree/internal/db"
)

// 「从已有成员选配偶」（link_member_id）—— 用户先把所有人录进成员名单，再在
// 添加/编辑配偶弹窗里「从已有成员选」选中某位成员建立配偶关系，不再重复录一份
// 配偶档案（姓名、生卒、职业、葬地等直接取自成员档案，读时按 linked_member_id 补齐）。
//
// 与既有机制的关系：
//   - spouses.linked_member_id 仍是「一人两 ID」的关联字段（db/spouse_link.go 的读时
//     互证归一、夫妻双向互链都依赖它）；本功能只是**显式**写入这个字段（用户明确选人），
//     而 linked_member_id 由前端直接提交仍不接受（防同名误合并）。
//   - 已有的关系不重复建记录：已互为配偶（含读时互证认定）直接复用；名下已有同名、
//     未关联的配偶记录（如别的族谱备份导入/Excel 导入只建了姓名的）→ 只补关联 + 本次选择的名分。
//   - 女儿（女性成员）选男性成员作配偶：名分固定正配、婚配类型（入赘/招赘/…）按所选保存；
//     入赘/招赘的宗法标记（members.clan_type）与「挂岳父」仍由成员档案那套规则处理，不在这里改。

// linkMemberProblem 「从已有成员选配偶」入参校验：所选成员必须存在且不是本人。
// 返回空串表示通过。
func (h *SpouseHandler) linkMemberProblem(ownerID, linkID int64) string {
	if linkID <= 0 {
		return ""
	}
	if linkID == ownerID {
		return "不能把本人选为配偶"
	}
	var one int
	if err := h.DB.QueryRow(`SELECT 1 FROM members WHERE id = ?`, linkID).Scan(&one); err != nil {
		return "所选成员不存在（可能已被删除）"
	}
	return ""
}

// applyLinkMemberIdentity 把所选成员的姓/名/全名填进本次保存的配偶记录（姓名以成员档案为准）。
func (h *SpouseHandler) applyLinkMemberIdentity(s *Spouse) error {
	if s.LinkMemberID <= 0 {
		return nil
	}
	if s.LinkMemberID == s.MemberID {
		return fmt.Errorf("不能把本人选为配偶")
	}
	var name, surname, given string
	if err := h.DB.QueryRow(`SELECT COALESCE(name,''), COALESCE(surname,''), COALESCE(given_name,'') FROM members WHERE id = ?`,
		s.LinkMemberID).Scan(&name, &surname, &given); err != nil {
		return fmt.Errorf("所选成员不存在（可能已被删除）")
	}
	if surname != "" {
		s.Surname = surname
	}
	if given != "" {
		s.GivenName = given
	}
	if full := personName(name, surname, given); full != "" {
		s.Name = full
	} else {
		s.Name = s.Surname + s.GivenName
	}
	return nil
}

// reuseSpouseForLink 新增时「从已有成员选配偶」的复用判断（不新建记录时返回已有记录）：
//  1. 已互为配偶（本人名下的记录 / 对方名下的反向记录，含读时互证认定）→ 直接复用；
//  2. 本人名下已有同名、尚未关联的配偶记录（导入只建了姓名等）→ 补关联 + 本次选的名分/婚配/婚次；
//  3. 都没有 → 返回 nil，按普通新增建一条（带 linked_member_id）。
func (h *SpouseHandler) reuseSpouseForLink(s *Spouse, changedBy int, changedByName string) (*Spouse, error) {
	ownerID, linkID := s.MemberID, s.LinkMemberID
	if ownerID <= 0 || linkID <= 0 || ownerID == linkID {
		return nil, nil
	}
	resolved := dbpkg.ResolveSpouseLinkedMembers(h.DB)
	// 1) 已经互为配偶：原样返回（不重复建记录）
	if sid := h.findLinkedSpouseRecord(ownerID, linkID, resolved); sid > 0 {
		return fetchSpouseRow(h.DB, sid)
	}
	// 2) 名下已有同名但未关联的配偶记录 → 补关联
	sid := h.findUnlinkedSpouseByName(ownerID, s.Name, resolved)
	if sid == 0 {
		return nil, nil
	}
	old, _ := fetchSpouseRow(h.DB, sid)
	tx, err := h.DB.Begin()
	if err != nil {
		return nil, err
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()
	if old != nil {
		if err := recordVersionTx(tx, "spouse", sid, old, changedBy, changedByName, "关联已有成员"); err != nil {
			return nil, err
		}
	}
	if _, err := tx.Exec(`UPDATE spouses SET linked_member_id = ?, type = ?, son_in_law_type = ? WHERE id = ?`,
		linkID, s.Type, s.SonInLawType, sid); err != nil {
		return nil, err
	}
	if s.SortOrder > 0 {
		if err := reorderSpousesTx(tx, ownerID, sid, s.SortOrder); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	committed = true
	out, err := fetchSpouseRow(h.DB, sid)
	if err != nil {
		return nil, err
	}
	return out, nil
}

// findLinkedSpouseRecord 已互为配偶的配偶记录 id（任一方向、含读时互证认定）；0 = 没有。
// 优先返回本人名下、直接关联所选成员的记录；其次返回对方名下把本人记作配偶的反向记录。
func (h *SpouseHandler) findLinkedSpouseRecord(ownerID, linkID int64, resolved map[int64]int64) int64 {
	if ownerID <= 0 || linkID <= 0 {
		return 0
	}
	rows, err := h.DB.Query(`SELECT id, member_id FROM spouses WHERE member_id IN (?, ?)
		ORDER BY CASE WHEN member_id = ? THEN 0 ELSE 1 END, COALESCE(sort_order,0), id`, ownerID, linkID, ownerID)
	if err != nil {
		return 0
	}
	defer rows.Close()
	for rows.Next() {
		var id, owner int64
		if rows.Scan(&id, &owner) != nil {
			continue
		}
		eff := resolved[id]
		if owner == ownerID && eff == linkID {
			return id
		}
		if owner == linkID && eff == ownerID {
			return id
		}
	}
	return 0
}

// findUnlinkedSpouseByName 本人名下与 name 同名、且尚未关联任何成员的配偶记录 id；0 = 没有。
func (h *SpouseHandler) findUnlinkedSpouseByName(ownerID int64, name string, resolved map[int64]int64) int64 {
	target := strings.TrimSpace(name)
	if ownerID <= 0 || target == "" {
		return 0
	}
	rows, err := h.DB.Query(`SELECT id, COALESCE(name,''), COALESCE(surname,''), COALESCE(given_name,'')
		FROM spouses WHERE member_id = ? ORDER BY COALESCE(sort_order,0), id`, ownerID)
	if err != nil {
		return 0
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var n, sn, gn string
		if rows.Scan(&id, &n, &sn, &gn) != nil {
			continue
		}
		if _, ok := resolved[id]; ok {
			continue // 已关联（或读时互证认定关联了某位成员）的不动
		}
		if personName(n, sn, gn) == target {
			return id
		}
	}
	return 0
}
