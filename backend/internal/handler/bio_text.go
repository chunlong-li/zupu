package handler

import (
	"database/sql"
	"strings"
)

// BioEntryDisplay 把一条生平条目渲染成展示文本：
// 有标题有内容 →「标题：内容」；缺一项时只输出另一项；两者皆空 → 空串。
// 内容原样输出（只按 TrimSpace 判断是否为空），保证与详情页逐字一致。
func BioEntryDisplay(title, content string) string {
	hasTitle := strings.TrimSpace(title) != ""
	hasContent := strings.TrimSpace(content) != ""
	switch {
	case hasTitle && hasContent:
		return title + "：" + content
	case hasTitle:
		return title
	case hasContent:
		return content
	default:
		return ""
	}
}

// AggregateBioEntries 按顺序把多条生平条目拼成展示文本（每条「标题：内容」，多条用换行分隔）。
// 没有任何有效条目时返回空串 —— 调用方据此回退到 members.biography 等旧字段。
func AggregateBioEntries(entries []BioEntry) string {
	parts := make([]string, 0, len(entries))
	for _, e := range entries {
		if s := BioEntryDisplay(e.Title, e.Content); s != "" {
			parts = append(parts, s)
		}
	}
	return strings.Join(parts, "\n")
}

// memberBioTextMap 一次查询所有成员的生平条目并聚合（避免 N+1）。
// 返回 map[memberID]聚合文本；没有有效条目的成员不在 map 中（由调用方回退旧字段）。
func memberBioTextMap(db *sql.DB) map[int64]string {
	out := map[int64]string{}
	rows, err := db.Query(`SELECT member_id, COALESCE(title,''), COALESCE(content,'')
		FROM member_bio_entries ORDER BY member_id, sort_order, id`)
	if err != nil {
		return out
	}
	defer rows.Close()

	grouped := map[int64][]BioEntry{}
	for rows.Next() {
		var id int64
		var e BioEntry
		if err := rows.Scan(&id, &e.Title, &e.Content); err != nil {
			continue
		}
		grouped[id] = append(grouped[id], e)
	}
	for id, entries := range grouped {
		if text := AggregateBioEntries(entries); text != "" {
			out[id] = text
		}
	}
	return out
}

// memberBioText 单个成员的聚合生平文本（同样有序查询；不存在的成员返回空串）。
func memberBioText(db *sql.DB, memberID int64) string {
	rows, err := db.Query(`SELECT COALESCE(title,''), COALESCE(content,'')
		FROM member_bio_entries WHERE member_id = ? ORDER BY sort_order, id`, memberID)
	if err != nil {
		return ""
	}
	defer rows.Close()

	entries := []BioEntry{}
	for rows.Next() {
		e := BioEntry{MemberID: memberID}
		if err := rows.Scan(&e.Title, &e.Content); err != nil {
			continue
		}
		entries = append(entries, e)
	}
	return AggregateBioEntries(entries)
}

// applyMemberBioTexts 给批量成员套用聚合生平文本：
//   - 原值永远保存在 BiographyRaw（供编辑回写，避免把聚合文本写回 members.biography）；
//   - 有生平条目 → Biography = 聚合文本；没有条目 → Biography 保持原值（回退）。
func applyMemberBioTexts(members []Member, texts map[int64]string) {
	for i := range members {
		members[i].BiographyRaw = members[i].Biography
		if text, ok := texts[members[i].ID]; ok && text != "" {
			members[i].Biography = text
		}
	}
}
