package handler

import (
	"database/sql"
	"strings"
)

// 女儿配偶的婚配类型（spouses.son_in_law_type）口径 —— 按属主提供的「赘婿称呼表」扩展：
//
//	""      = 未标（老数据一律为空 → 显示时按「普通出嫁」兜底，不显示正配/继配）
//	"女婿"  = 普通出嫁（行传关系字写「適」；保留老值「女婿」作兼容存值）
//	"入赘"  = 入赘：外姓男子进来、改女方姓（行传关系字「入赘」）
//	"招赘"  = 招赘：外姓男子进来、不改姓（行传关系字「招赘」）
//	"嫖赘"  = 嫖赘（图上用字；夫死妻再招夫上门，别写作续赘/嬎赘）
//	"由聘子" = 由聘子：已嫁女丧夫/离异，携前婚子女再嫁，子女改姓男方姓
//
// 只对「本人是女性成员（女儿）」的配偶有意义：男性成员（儿子）的配偶是正常娶妻，
// 写入时一律归一为 ""（由 spouseSonInLawType 按所属成员性别兜底）。
//
// 注意：这与「成员 + members.clan_type=入赘/招赘/出赘」那套并存、互不覆盖 ——
// 那套是「把女婿/出赘男当成员建，并在宗法里标记」；这套是「女儿配偶走 spouses 流程，另标一下」。
// 两者都只影响显示（标签/谱书用字），不改挂树规则、不改库里的父母字段。
const (
	SonInLawNvxu     = "女婿"  // 普通出嫁（老值兼容；行传写「適」）
	SonInLawRuzhui   = "入赘"  // 改女方姓
	SonInLawZhaozhui = "招赘"  // 不改姓
	SonInLawPiaozhui = "嫖赘"  // 图上用字（夫死妻再招夫）
	SonInLawYoupinzi = "由聘子" // 携前婚子女再嫁，子女改姓男方姓
)

// normalizeSonInLawType 归一标记：认 女婿/入赘/招赘/嫖赘/由聘子（含繁体、别名）；
// 其余（含老数据空、未知值、男成员方向的「出赘」）→ ""。
func normalizeSonInLawType(v string) string {
	s := strings.TrimSpace(v)
	if s == "" {
		return ""
	}
	switch s {
	case "普通出嫁", "出嫁", "适", "適", "嫁", "女婿", "女壻", "非入赘", "非入贅", "歸婿", "归婿":
		return SonInLawNvxu
	case "招赘", "招贅", "招婿", "招壻":
		return SonInLawZhaozhui
	case "嫖赘", "嫖贅", "续赘", "續贅", "嬎赘", "嬎贅":
		return SonInLawPiaozhui
	case "由聘子", "由聘":
		return SonInLawYoupinzi
	}
	// 兼容「入赘某氏」「赘婿」「招赘（不改姓）」等写法（必须先判更具体的类型）
	if strings.Contains(s, "由聘") {
		return SonInLawYoupinzi
	}
	if strings.ContainsAny(s, "嫖嬎") || strings.Contains(s, "续赘") || strings.Contains(s, "續贅") {
		return SonInLawPiaozhui
	}
	if strings.Contains(s, "招赘") || strings.Contains(s, "招贅") {
		return SonInLawZhaozhui
	}
	if strings.Contains(s, "出赘") || strings.Contains(s, "出贅") {
		// 出赘是男性成员的宗法类型（members.clan_type），不是女儿配偶类型
		return ""
	}
	if strings.ContainsAny(s, "赘贅贄") {
		return SonInLawRuzhui
	}
	if strings.ContainsAny(s, "婿壻") {
		return SonInLawNvxu
	}
	return ""
}

// sonInLawBioRelLabel 行传（垂珠体）女儿配偶的关系字：
// 普通出嫁/未标 → 適；入赘/招赘/嫖赘/由聘子 → 各自类型字。
func sonInLawBioRelLabel(v string) string {
	switch normalizeSonInLawType(v) {
	case SonInLawRuzhui:
		return SonInLawRuzhui
	case SonInLawZhaozhui:
		return SonInLawZhaozhui
	case SonInLawPiaozhui:
		return SonInLawPiaozhui
	case SonInLawYoupinzi:
		return SonInLawYoupinzi
	}
	return "適"
}

// spouseDisplayType 配偶的显示名分（成员详情/配偶卡/五世图/牒记式等视图；
// 垂珠体行传改用 spouseBioRelLabelForOwner：女儿女婿写「適」）：
//   - 女性成员（女儿，ownerGender=2）的配偶 → 入赘/招赘/嫖赘/由聘子/女婿（未标 → 女婿），
//     一律不显示「正配 / 继配 / 侧室」；
//   - 男性成员（儿子）/未知 → 原 type（调用方自行兜底空值）。
//
// 老库里的女儿配偶 type 可能是 正配/继配，不批量改库，显示时统一按本函数覆盖。
func spouseDisplayType(typ, sonInLawType string, ownerGender int) string {
	if ownerGender == 2 {
		if t := normalizeSonInLawType(sonInLawType); t != "" {
			return t
		}
		return SonInLawNvxu
	}
	return typ
}

// spouseTypeForOwner 女儿（女性成员）的配偶名分固定为「正配」；
// 其它（男性/未知性别）保持原值（前端对儿子仍按 正配/继配/侧室 录入）。
func spouseTypeForOwner(db *sql.DB, memberID int64, typ string) string {
	if g, ok := spouseOwnerGender(db, memberID); ok && g == 2 {
		return "正配"
	}
	return typ
}

// spouseOwnerGenderTx 事务内读配偶所属成员性别（避免事务持有写锁时另开连接读库）。
func spouseOwnerGenderTx(tx *sql.Tx, memberID int64) (int, bool) {
	if tx == nil || memberID <= 0 {
		return 0, false
	}
	var g int
	if err := tx.QueryRow(`SELECT gender FROM members WHERE id = ?`, memberID).Scan(&g); err != nil {
		return 0, false
	}
	return g, true
}

// normalizeDaughterSpouseTypesTx 在保存女儿（女性成员）的某位配偶时，
// 把她名下所有配偶的 type 一并在同一事务里归一为「正配」：
//   - 不做启动迁移/全库批量改库（未编辑过的老数据原样保留，显示层仍按 spouseDisplayType 覆盖）；
//   - 只针对本次保存所属成员，保证 名分固定 + 婚次 1..N 排序不因老数据 继配 而错位。
func normalizeDaughterSpouseTypesTx(tx *sql.Tx, memberID int64) error {
	if tx == nil || memberID <= 0 {
		return nil
	}
	if g, ok := spouseOwnerGenderTx(tx, memberID); !ok || g != 2 {
		return nil
	}
	_, err := tx.Exec(`UPDATE spouses SET type='正配' WHERE member_id=? AND COALESCE(type,'')<>'正配'`, memberID)
	return err
}

// spouseSonInLawType 按「所属成员性别」归一女儿配偶标记：
//   - 所属成员不是女性（儿子/未知性别）→ 恒为 ""（不显示、不落库）；
//   - 所属成员是女性（女儿）→ 只保留 入赘 / 女婿 / ""。
//
// 查不到成员（极老数据 / 单测里的最小表）时按「不标」处理，不报错、不阻断保存。
func spouseSonInLawType(db *sql.DB, memberID int64, v string) string {
	t := normalizeSonInLawType(v)
	if t == "" || db == nil || memberID <= 0 {
		return ""
	}
	if g, ok := spouseOwnerGender(db, memberID); ok && g != 2 {
		return ""
	}
	return t
}

// spouseOwnerGender 读配偶所属成员的性别（1=男 2=女）；读不到/无 members 表时 ok=false。
func spouseOwnerGender(db *sql.DB, memberID int64) (int, bool) {
	if db == nil || memberID <= 0 {
		return 0, false
	}
	var g int
	if err := db.QueryRow(`SELECT gender FROM members WHERE id = ?`, memberID).Scan(&g); err != nil {
		return 0, false
	}
	return g, true
}
