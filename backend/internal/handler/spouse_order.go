package handler

import (
	"database/sql"
	"fmt"
)

// 配偶婚次（spouses.sort_order，1 起）写入口径：
//
//   - 名分优先：排序键 = (名分类别, 婚次, id)，类别 正配 < 继配 < 侧室 < 其它。
//     所以 正配 永远排在最前（第 1 任），继配/侧室只能排在正配之后；
//     婚次 sort_order 只在同一名分类别里争顺序（正配之间、继配之间、侧室之间）。
//   - sort_order 只能是正整数；请求里 0/未传 = 未指定（新增：排到本类最后；编辑：保持原值），
//     负数、超出该名分可占区间由 validateSpouseSortOrder 拒绝（前端有同样的提示）。
//   - 指定的婚次按「第 N 任（目标名次）」理解：保存后把该成员所有配偶按当前显示顺序
//     （spouseOrderColumns）取出，把本次保存的配偶放到第 N 位，但会夹在该名分的区块内
//     （正配区块 / 继配区块 / 侧室区块），其余顺延，再统一重排为 1..N。
//     所以同一成员下 sort_order 不会重复/留空洞，重复保存同一名次结果不变（幂等）；
//     冲突（例如把第 3 任的继配改成第 2 任）时同类的其余配偶自动顺延。
//   - 第 1 任只能由正配担任：继配/侧室指定婚次 1 会被拒绝（400 + 中文提示），
//     要排第一必须先把名分改为「正配」。多名正配允许（续弦/离婚再娶场景），
//     多个正配之间按 sort_order 排，不会自动改动其它配偶的名分。
//   - 老数据兼容：编辑时若名分与婚次都没变（例如老库里唯一配偶是继配、原本就是第 1 任），
//     不做名次拦截，改其它字段不会被卡；启动迁移会把名分与婚次规范成上述顺序。

// spouseSortOrderLimit 婚次可填上限：新增 = 现有配偶数 + 1；编辑 = 现有配偶数
// （老数据里若已有比数量更大的序号，至少允许保持原值，避免编辑其他字段被拦）。
func spouseSortOrderLimit(db *sql.DB, memberID, spouseID int64) int {
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM spouses WHERE member_id = ?`, memberID).Scan(&n); err != nil {
		return 0
	}
	if spouseID == 0 {
		return n + 1
	}
	if n < 1 {
		n = 1
	}
	var cur int
	if err := db.QueryRow(`SELECT COALESCE(sort_order,0) FROM spouses WHERE id = ?`, spouseID).Scan(&cur); err == nil && cur > n {
		n = cur
	}
	return n
}

// spouseOrderRange 某配偶按名分在当前成员配偶里可占的婚次区间 [lo, hi]（1 起）：
//
//	lo = 1 + 排除自己后、名分优先级高于自己的配偶数
//	hi = 1 + 排除自己后、名分优先级不高于自己的配偶数
//
// spouseID = 0 表示新增（自己还不在库里）。即：正配占最前面的区块、继配接着、侧室接着。
func spouseOrderRange(db *sql.DB, memberID, spouseID int64, typ string) (lo, hi int, err error) {
	rows, err := db.Query(`SELECT id, COALESCE(type,'') FROM spouses WHERE member_id = ?`, memberID)
	if err != nil {
		return 0, 0, err
	}
	defer rows.Close()
	r := spouseTypeRank(typ)
	lt, le := 0, 0
	for rows.Next() {
		var id int64
		var t string
		if err := rows.Scan(&id, &t); err != nil {
			return 0, 0, err
		}
		if spouseID > 0 && id == spouseID {
			continue
		}
		tr := spouseTypeRank(t)
		if tr < r {
			lt++
		}
		if tr <= r {
			le++
		}
	}
	if err := rows.Err(); err != nil {
		return 0, 0, err
	}
	return lt + 1, le + 1, nil
}

// validateSpouseSortOrder 校验婚次：0 = 未指定（合法），负数/超上限/超出名分区块报错。
// typ 是本次保存后的名分（改名分时以新名分为准）。
func validateSpouseSortOrder(db *sql.DB, memberID, spouseID int64, typ string, order int) error {
	if order == 0 {
		return nil
	}
	if order < 0 {
		return fmt.Errorf("婚次必须是正整数（1~N）")
	}
	// 名分与婚次都没变：保持原值（兼容老库里唯一配偶原本就是第 1 任的继配/侧室）。
	if spouseID > 0 {
		var curType string
		var curOrder int
		if err := db.QueryRow(`SELECT COALESCE(type,''), COALESCE(sort_order,0) FROM spouses WHERE id = ?`, spouseID).
			Scan(&curType, &curOrder); err == nil && curType == typ && curOrder == order {
			return nil
		}
	}
	if order == 1 {
		if spouseTypeRank(typ) != 1 {
			label := typ
			if label == "" {
				label = "非正配"
			}
			return fmt.Errorf("第 1 任只能由正配担任，%s不能排到第 1 任；要排到第一，请先把名分改为正配", label)
		}
	}
	if lim := spouseSortOrderLimit(db, memberID, spouseID); lim > 0 && order > lim {
		return fmt.Errorf("婚次必须在 1~%d 之间的正整数", lim)
	}
	lo, hi, err := spouseOrderRange(db, memberID, spouseID, typ)
	if err != nil {
		return err
	}
	if order < lo || order > hi {
		if spouseTypeRank(typ) != 1 && order < lo {
			return fmt.Errorf("%s不能排在正配之前；该名分只能填第 %d~%d 任，要排到更前请先把名分改为正配", typ, lo, hi)
		}
		return fmt.Errorf("%s只能排在第 %d~%d 任（名分顺序：正配→继配→侧室；正配永远在最前）", typ, lo, hi)
	}
	return nil
}

// reorderSpousesTx 重排某成员所有配偶的婚次为 1..N，名分优先：
//
//	spouseID > 0 且 position != 0：先把该配偶从列表中取出，position > 0 插到第 position 位
//	  （超出该名分可占区块就夹到区块边界），position < 0 放到本名分类别末尾；
//	spouseID = 0 或 position = 0：不调整顺序，只按当前排序键重编号（用于删除后收口 / 导入后收口）。
//
// 最终所有配偶 sort_order = 1..N，无重复、无空洞；正配永远在继配/侧室之前。
// 重复执行结果一致（幂等）。
func reorderSpousesTx(tx *sql.Tx, memberID, spouseID int64, position int) error {
	rows, err := tx.Query(`SELECT id, COALESCE(type,'') FROM spouses WHERE member_id = ? ORDER BY `+spouseOrderColumns, memberID)
	if err != nil {
		return err
	}
	type spRow struct {
		id  int64
		typ string
	}
	list := make([]spRow, 0, 4)
	for rows.Next() {
		var r spRow
		if err := rows.Scan(&r.id, &r.typ); err != nil {
			rows.Close()
			return err
		}
		list = append(list, r)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()

	ids := make([]int64, 0, len(list))
	if spouseID > 0 && position != 0 {
		var moved *spRow
		rest := make([]spRow, 0, len(list))
		for i := range list {
			if list[i].id == spouseID && moved == nil {
				r := list[i]
				moved = &r
				continue
			}
			rest = append(rest, list[i])
		}
		if moved == nil {
			return fmt.Errorf("未找到该配偶（id=%d）", spouseID)
		}
		r := spouseTypeRank(moved.typ)
		lo, hi := 0, 0 // 可插入的下标区间 [lo, hi]
		for _, x := range rest {
			xr := spouseTypeRank(x.typ)
			if xr < r {
				lo++
			}
			if xr <= r {
				hi++
			}
		}
		idx := hi // position <= 0：放到本名分类别末尾
		if position > 0 {
			idx = position - 1
			if idx < lo {
				idx = lo
			}
			if idx > hi {
				idx = hi
			}
		}
		for i, x := range rest {
			if i == idx {
				ids = append(ids, moved.id)
			}
			ids = append(ids, x.id)
		}
		if idx >= len(rest) {
			ids = append(ids, moved.id)
		}
	} else {
		for _, x := range list {
			ids = append(ids, x.id)
		}
	}
	for i, id := range ids {
		if _, err := tx.Exec(`UPDATE spouses SET sort_order=? WHERE id=?`, i+1, id); err != nil {
			return err
		}
	}
	return nil
}
