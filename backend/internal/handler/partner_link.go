package handler

import (
	"database/sql"

	dbpkg "familytree/internal/db"
)

// 夫妻互链查询时拉取（不改个人数据）：
// 一对夫妻在库里可能有两条配偶记录（导入时双方配偶列各建一条），
// 一方配偶列）。成员页配偶栏、子女栏、配偶页子女都按双向关联拉取，
// 关联成员按互证规则读时归一（不依赖回填）：
//   - spouse.member_id = 本人：对方是关联成员（或谱外配偶本人）
//   - 关联成员 = 本人：本人被记在对方配偶列，对方是 member_id
// 同一对方去重（优先 member_id=本人的记录，名分/婚次以它为准）。

// partnerMemberIDs 本人的配偶成员 id 集合（双向）
func partnerMemberIDs(db *sql.DB, id int64) map[int64]bool {
	out := map[int64]bool{}
	resolved := dbpkg.ResolveSpouseLinkedMembers(db)
	rows, err := db.Query(`SELECT id, member_id FROM spouses`)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var sid, owner int64
		if rows.Scan(&sid, &owner) != nil {
			continue
		}
		linked := resolved[sid]
		if owner == id && linked > 0 && linked != id {
			out[linked] = true
		}
		if linked == id && owner > 0 && owner != id {
			out[owner] = true
		}
	}
	return out
}

// spousePersonsOf 某成员的配偶「人」集合：键为成员 id（族内）或
// 负的配偶记录 id（谱外）。用于判断是否唯一配偶（推导嗣母/生母时
// 多配偶不硬分）。
func spousePersonsOf(db *sql.DB, memberID int64) map[int64]bool {
	out := map[int64]bool{}
	resolved := dbpkg.ResolveSpouseLinkedMembers(db)
	rows, err := db.Query(`SELECT id, member_id FROM spouses`)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var sid, owner int64
		if rows.Scan(&sid, &owner) != nil {
			continue
		}
		linked := resolved[sid]
		if owner == memberID {
			if linked > 0 {
				out[linked] = true
			} else {
				out[-sid] = true
			}
		} else if linked == memberID {
			out[owner] = true
		}
	}
	return out
}

// isSoleSpousePerson 本人是否为对方的唯一配偶（人）
func isSoleSpousePerson(db *sql.DB, selfID, partnerID int64) bool {
	persons := spousePersonsOf(db, partnerID)
	return len(persons) == 1 && persons[selfID]
}

// soleSpouseOf 某成员唯一配偶的显示信息（成员 id 或配偶记录 id + 姓名）；
// 非唯一/无配偶返回零值。双向记录去重后判定。
func soleSpouseOf(db *sql.DB, memberID int64) (personMemberID, spouseRecordID int64, name string) {
	persons := spousePersonsOf(db, memberID)
	if len(persons) != 1 {
		return 0, 0, ""
	}
	for key := range persons {
		if key > 0 {
			return key, 0, memberDisplayName(db, key)
		}
		sid := -key
		var n, sn, gn string
		if db.QueryRow(`SELECT COALESCE(name,''), COALESCE(surname,''), COALESCE(given_name,'')
			FROM spouses WHERE id = ?`, sid).Scan(&n, &sn, &gn) == nil {
			return 0, sid, personName(n, sn, gn)
		}
	}
	return 0, 0, ""
}
