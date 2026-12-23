package handler

import (
	"database/sql"
	"strings"
)

// 传记正文的唯一权威存储是「生平条目」表（member_bio_entries / spouse_bio_entries）。
// members.biography / spouses.biography 是 v1.2 之前的遗留单列：界面上不可编辑，
// 早期版本把它当作正文来源（谱树卡片、GEDCOM 导出都读它），v1.5 起迁移逻辑只在
// 「该人还没有任何条目」时才会把遗留列搬进条目——于是「先有条目、后又改条目」的数据
// 两边会分叉：详情页（读条目）删掉一条，谱树卡片（读遗留列）仍然照旧显示。
//
// 这里在出口处统一用条目拼接结果覆盖遗留列，遗留列降级为兼容字段。
// 该函数只在查询结果出库前使用，不写库。

// loadMemberBioTexts 批量取成员的条目正文：member_id → 按 sort_order,id 拼接的文本
func loadMemberBioTexts(db *sql.DB, ids []int64) map[int64]string {
	return loadBioTexts(db, "member_bio_entries", "member_id", ids)
}

// loadSpouseBioTexts 批量取配偶的条目正文：spouse_id → 拼接文本
func loadSpouseBioTexts(db *sql.DB, ids []int64) map[int64]string {
	return loadBioTexts(db, "spouse_bio_entries", "spouse_id", ids)
}

// loadBioTexts 通用实现；table/ownerCol 为本包内的字面量，不接受外部输入。
func loadBioTexts(db *sql.DB, table, ownerCol string, ids []int64) map[int64]string {
	out := map[int64]string{}
	if len(ids) == 0 {
		return out
	}
	ph := make([]string, len(ids))
	args := make([]interface{}, len(ids))
	for i, id := range ids {
		ph[i] = "?"
		args[i] = id
	}
	// 只取需要的行，排序交给 SQL，保证多条目顺序与详情页一致
	q := `SELECT ` + ownerCol + `, COALESCE(content,'') FROM ` + table +
		` WHERE ` + ownerCol + ` IN (` + strings.Join(ph, ",") + `) ORDER BY ` + ownerCol + `, sort_order, id`
	rows, err := db.Query(q, args...)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var owner int64
		var content string
		if err := rows.Scan(&owner, &content); err != nil {
			continue
		}
		content = strings.TrimSpace(content)
		if content == "" {
			continue
		}
		if prev, ok := out[owner]; ok && prev != "" {
			out[owner] = prev + "\n" + content
		} else {
			out[owner] = content
		}
	}
	return out
}

// overlayMemberBio 用条目正文覆盖成员的遗留传记列（无条目的成员保持原值）
func overlayMemberBio(db *sql.DB, members []Member) {
	if len(members) == 0 {
		return
	}
	ids := make([]int64, 0, len(members))
	for i := range members {
		ids = append(ids, members[i].ID)
	}
	texts := loadMemberBioTexts(db, ids)
	for i := range members {
		if t, ok := texts[members[i].ID]; ok && t != "" {
			members[i].Biography = t
		}
	}
}

// overlayMemberBioOne 单人版：取该成员条目正文回填
func overlayMemberBioOne(db *sql.DB, m *Member) {
	if m == nil || m.ID == 0 {
		return
	}
	if t, ok := loadMemberBioTexts(db, []int64{m.ID})[m.ID]; ok && t != "" {
		m.Biography = t
	}
}

// overlayBioForList 批量覆盖「成员 + 其配偶」的遗留传记列（树图接口用，一次查询搞定）
func overlayBioForList(db *sql.DB, list []MemberWithSpouseList) {
	if len(list) == 0 {
		return
	}
	mids := make([]int64, 0, len(list))
	sids := make([]int64, 0, len(list))
	for i := range list {
		mids = append(mids, list[i].ID)
		for j := range list[i].Spouses {
			sids = append(sids, list[i].Spouses[j].ID)
		}
	}
	mTexts := loadMemberBioTexts(db, mids)
	sTexts := loadSpouseBioTexts(db, sids)
	for i := range list {
		if t, ok := mTexts[list[i].ID]; ok && t != "" {
			list[i].Biography = t
		}
		for j := range list[i].Spouses {
			if t, ok := sTexts[list[i].Spouses[j].ID]; ok && t != "" {
				list[i].Spouses[j].Biography = t
			}
		}
	}
}

// overlaySpouseBio 用条目正文覆盖配偶的遗留传记列
func overlaySpouseBio(db *sql.DB, spouses []Spouse) {
	if len(spouses) == 0 {
		return
	}
	ids := make([]int64, 0, len(spouses))
	for i := range spouses {
		ids = append(ids, spouses[i].ID)
	}
	texts := loadSpouseBioTexts(db, ids)
	for i := range spouses {
		if t, ok := texts[spouses[i].ID]; ok && t != "" {
			spouses[i].Biography = t
		}
	}
}
