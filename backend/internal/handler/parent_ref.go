package handler

import "database/sql"

// 父/母字段规范化（2026-12-24）
//
// 字段语义：
//   - father_id        生父（本谱男性成员 id；0=未填 / 谱外）
//   - mother_id        生母（本谱女性成员 id；0=未填；女性成员「生女儿」时用这个字段）
//   - mother_spouse_id 父亲（或本族男性）的配偶条目 id（spouses.id；母亲不在本谱时用）
//
// 历史问题：成员资料页「添加子女」曾无条件把当前成员 id 写进 father_id。
// 女性成员（没有配偶）直接加子女时，她的 members.id 就落进了 father_id：
// 编辑弹窗的「生父」下拉按性别过滤后找不到她，Select 只能显示原始 id（如 144）。
//
// 口径：
//   读（只改响应，不改库）：father_id 指向女性成员，且 mother_id / mother_spouse_id 都为空
//     → 视为把母亲写进了生父：响应里 father_id=0、mother_id=该女性，并标 parent_ref_fixed；
//     若 mother_id / mother_spouse_id 已有值（“有配偶时”的既有数据），不自动迁移，只标
//     father_ref_is_female，由前端提示/下拉显示姓名，行为保持原样。
//   写（落库前）：Create/Update 遇到同样形态（女性在 father_id、无母记录）→ 规整为 mother_id，
//     兼容旧版前端 / 未升级的 App。
//   展示：世系图/谱书/行传按「有生父取生父，否则取生母」挂树（见各方 lineageParentId / parentID）。

// memberGenderMap 一次取全体成员性别（id → gender），用于批量规范化
func memberGenderMap(db *sql.DB) map[int64]int {
	genders := map[int64]int{}
	if db == nil {
		return genders
	}
	rows, err := db.Query(`SELECT id, gender FROM members`)
	if err != nil {
		return genders
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var g int
		if rows.Scan(&id, &g) == nil {
			genders[id] = g
		}
	}
	return genders
}

// memberGenderOf 取单个成员性别（0=找不到）
func memberGenderOf(db *sql.DB, id int64) int {
	if db == nil || id <= 0 {
		return 0
	}
	var g int
	if err := db.QueryRow(`SELECT gender FROM members WHERE id = ?`, id).Scan(&g); err != nil {
		return 0
	}
	return g
}

// applyParentRefFix 规范化单个响应用成员（只改响应字段，不改库）
func applyParentRefFix(m *Member, genders map[int64]int) {
	if m == nil || m.FatherID <= 0 {
		return
	}
	if genders[m.FatherID] != 2 {
		return
	}
	if m.MotherID == 0 && m.MotherSpouseID == 0 {
		m.MotherID = m.FatherID
		m.FatherID = 0
		m.ParentRefFixed = true
		return
	}
	// 已有生母/配偶母记录：不改字段（保持“有配偶时”的既有行为），仅标记供前端提示
	m.FatherRefIsFemale = true
}

// applyParentRefFixOne 单成员版本（详情/更新等）
func applyParentRefFixOne(db *sql.DB, m *Member) {
	if m == nil || m.FatherID <= 0 {
		return
	}
	applyParentRefFix(m, map[int64]int{m.FatherID: memberGenderOf(db, m.FatherID)})
}

// applyParentRefFixList 批量版本（列表/搜索）
func applyParentRefFixList(db *sql.DB, members []Member) {
	if len(members) == 0 {
		return
	}
	genders := memberGenderMap(db)
	for i := range members {
		applyParentRefFix(&members[i], genders)
	}
}

// normalizeParentRefOnWrite 落库前规整：把误写进 father_id 的女性移到 mother_id。
// 返回是否发生了改动。
func normalizeParentRefOnWrite(db *sql.DB, m *Member) bool {
	if m == nil || m.FatherID <= 0 || m.MotherID != 0 || m.MotherSpouseID != 0 {
		return false
	}
	if memberGenderOf(db, m.FatherID) != 2 {
		return false
	}
	m.MotherID = m.FatherID
	m.FatherID = 0
	return true
}
