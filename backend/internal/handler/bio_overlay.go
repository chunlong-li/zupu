package handler

import (
	"database/sql"
	"strings"
)

// 生平统一的成员侧实现见 bio_text.go（applyMemberBioTexts / memberBioText）：
// 权威存储是「生平条目」表，遗留单列 members.biography 只作回退，原值留在 BiographyRaw。
//
// 上游 v1.4.4 只统一了成员，没有处理配偶；配偶的「删了又回来」同样存在
// （详情页删掉条目、谱树/行傳仍读 spouses.biography），这里按同一口径补齐：
// 每条渲染为「标题：内容」，按 sort_order,id 拼接，没有条目时保留遗留列原值。

// loadSpouseBioTexts 批量取配偶的条目正文：spouse_id → 拼接文本
func loadSpouseBioTexts(db *sql.DB, ids []int64) map[int64]string {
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
	q := `SELECT spouse_id, COALESCE(title,''), COALESCE(content,'') FROM spouse_bio_entries
		WHERE spouse_id IN (` + strings.Join(ph, ",") + `) ORDER BY spouse_id, sort_order, id`
	rows, err := db.Query(q, args...)
	if err != nil {
		return out
	}
	defer rows.Close()

	grouped := map[int64][]string{}
	for rows.Next() {
		var sid int64
		var title, content string
		if err := rows.Scan(&sid, &title, &content); err != nil {
			continue
		}
		if s := BioEntryDisplay(title, content); s != "" {
			grouped[sid] = append(grouped[sid], s)
		}
	}
	for id, parts := range grouped {
		out[id] = strings.Join(parts, "\n")
	}
	return out
}

// overlaySpouseBio 用条目正文覆盖配偶的遗留传记列（无条目的配偶保持原值）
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

// overlayBioForList 批量覆盖谱树/带配偶列表接口里的「配偶」传记列。
// 成员侧由 ListWithSpouses 自身按 applyMemberBioTexts 口径处理（同时记 BiographyRaw）；
// 上游没有处理配偶，配偶的「删了又回来」在这里补齐：有条目用条目拼接，无条目保留原值。
func overlayBioForList(db *sql.DB, list []MemberWithSpouseList) {
	if len(list) == 0 {
		return
	}
	sids := make([]int64, 0, len(list))
	for i := range list {
		for j := range list[i].Spouses {
			sids = append(sids, list[i].Spouses[j].ID)
		}
	}
	sTexts := loadSpouseBioTexts(db, sids)
	for i := range list {
		for j := range list[i].Spouses {
			if t, ok := sTexts[list[i].Spouses[j].ID]; ok && t != "" {
				list[i].Spouses[j].Biography = t
			}
		}
	}
}
