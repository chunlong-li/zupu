package handler

import "strings"

// 入赘 / 赘婿（复用 members.clan_type='入赘'，不新增数据库列）
//
// 妻是谁：没有 wife_id / married_in 字段；用既有关系推断：
//   - 入赘者子女（father_id=他）的 mother_id 指向的本谱女性成员；
//   - 多个子女的生母不一致时，取子女最多的那位，并列取 id 小者。
// 入赘者不参与「始祖 / 房祖」的主根选择（见 member_chuizhu.go ListChuiZhu）。

func isRuzhuiClanType(ct string) bool {
	ct = strings.TrimSpace(ct)
	if ct == "" {
		return false
	}
	// 出赘 = 本姓男子出赘外族（members.clan_type 的另一个方向），不是入赘/赘婿
	if isChuzhuiClanType(ct) {
		return false
	}
	switch ct {
	case "入赘", "入贅", "招赘", "招贅", "赘婿", "贅婿", "赘壻", "贅壻":
		return true
	}
	return strings.ContainsAny(ct, "赘贅贄")
}

// isChuzhuiClanType 出赘（本姓男子赘入他族；妻儿子女不再入本姓谱）。
// 复用 members.clan_type，不新增数据库列；与入赘/招赘互斥。
func isChuzhuiClanType(ct string) bool {
	ct = strings.TrimSpace(ct)
	if ct == "" {
		return false
	}
	switch ct {
	case "出赘", "出贅", "出赘外姓", "出贅外姓":
		return true
	}
	return strings.HasPrefix(ct, "出赘") || strings.HasPrefix(ct, "出贅")
}

// ruzhuiKindLabel 入赘/招赘/嫖赘的宗法标签（按 clan_type 区分；出赘不走这里）。
func ruzhuiKindLabel(ct string) string {
	if strings.ContainsAny(ct, "嫖嬎") || strings.Contains(ct, "续赘") || strings.Contains(ct, "續贅") {
		return SonInLawPiaozhui
	}
	if strings.Contains(ct, "招赘") || strings.Contains(ct, "招贅") {
		return SonInLawZhaozhui
	}
	return SonInLawRuzhui
}

// chuzhuiDetailText 出赘的谱书正文说明（行传用）
func chuzhuiDetailText() string {
	return "出赘（妻儿子女不再入本姓谱）"
}

func chuiZhuDisplayName(n *chuiZhuNode) string {
	if n == nil {
		return ""
	}
	if nm := strings.TrimSpace(n.name); nm != "" {
		return nm
	}
	return strings.TrimSpace(n.surname + n.givenName)
}

// inferRuzhuiWives 推断每个入赘者的妻（本谱女性成员 id）
func inferRuzhuiWives(byID map[int64]*chuiZhuNode) map[int64]int64 {
	counts := map[int64]map[int64]int{}
	for _, c := range byID {
		if c == nil || c.fatherID <= 0 || c.motherID <= 0 || c.fatherID == c.motherID {
			continue
		}
		f := byID[c.fatherID]
		w := byID[c.motherID]
		if f == nil || w == nil || f.gender == 2 || w.gender != 2 {
			continue
		}
		if !isRuzhuiClanType(f.clanType) {
			continue
		}
		if counts[f.id] == nil {
			counts[f.id] = map[int64]int{}
		}
		counts[f.id][w.id]++
	}
	out := map[int64]int64{}
	for fid, m := range counts {
		bestID, bestN := int64(0), -1
		for wid, n := range m {
			if n > bestN || (n == bestN && (bestID == 0 || wid < bestID)) {
				bestID, bestN = wid, n
			}
		}
		if bestID > 0 {
			out[fid] = bestID
		}
	}
	return out
}

func ruzhuiWifeSurname(wife *chuiZhuNode) string {
	if wife == nil {
		return ""
	}
	if sur := strings.TrimSpace(wife.surname); sur != "" {
		return sur
	}
	if nm := strings.TrimSpace(wife.name); nm != "" {
		return string([]rune(nm)[0])
	}
	return ""
}

// ruzhuiRelLabel 关系格短标签：入赘（招赘/嫖赘）/入赘某氏
func ruzhuiRelLabel(kind string, wife *chuiZhuNode) string {
	if kind == "" {
		kind = SonInLawRuzhui
	}
	sur := ruzhuiWifeSurname(wife)
	if sur == "" {
		return kind
	}
	return kind + sur + "氏"
}

// ruzhuiDetailText 谱书正文说明：入赘某氏（妻某某）；无妻信息时只写「入赘」
func ruzhuiDetailText(n *chuiZhuNode, wife *chuiZhuNode) string {
	if n == nil || !isRuzhuiClanType(n.clanType) {
		return ""
	}
	if wife == nil {
		return ruzhuiKindLabel(n.clanType)
	}
	sur := ruzhuiWifeSurname(wife)
	nm := strings.TrimSpace(wife.name)
	if sur == "" && nm == "" {
		return ruzhuiKindLabel(n.clanType)
	}
	t := ruzhuiKindLabel(n.clanType)
	if sur != "" {
		t += sur + "氏"
	}
	if nm != "" {
		t += "（妻" + nm + "）"
	}
	return t
}

// ===== 自动识别「疑似入赘（赘婿）未标入赘」 =====
//
// 判定口径（与前端 frontend/src/utils/ruzhui.js 的 ruzhuiSuspectWife 保持一致）：
//  1. 男（Gender == 1）；
//  2. 无本谱生父（FatherID == 0；生父在谱外只写在 birth_father_text，不改变本判定）；
//  3. 未被本谱他人收为嗣子 / 养子 / 嗣孙（HasAdoptFather == false，避免误伤正常过继）；
//  4. 有子女，且子女的 MotherID 指向本谱女性成员（妻子是本族女儿）；
//  5. 当前 clan_type 不是入赘（否则无需提示）。
//
// 只用于「提示 / 体检」，不自动改任何数据。

type ruzhuiSuspectPerson struct {
	ID             int64
	Gender         int
	FatherID       int64
	ClanType       string
	HasAdoptFather bool
}

type ruzhuiSuspectChild struct {
	FatherID int64
	MotherID int64
}

// ruzhuiSuspectWifeID 命中「疑似入赘」时返回推断出的妻（本谱女性）id 及其子女数；未命中返回 (0, 0)。
func ruzhuiSuspectWifeID(m ruzhuiSuspectPerson, byID map[int64]ruzhuiSuspectPerson, children []ruzhuiSuspectChild) (int64, int) {
	if m.ID <= 0 || m.Gender != 1 || m.FatherID != 0 || m.HasAdoptFather || isRuzhuiClanType(m.ClanType) || isChuzhuiClanType(m.ClanType) {
		return 0, 0
	}
	counts := map[int64]int{}
	for _, c := range children {
		if c.FatherID != m.ID || c.MotherID <= 0 || c.MotherID == m.ID {
			continue
		}
		w, ok := byID[c.MotherID]
		if !ok || w.Gender != 2 {
			continue
		}
		counts[c.MotherID]++
	}
	bestID, bestN := int64(0), -1
	for wid, n := range counts {
		if n > bestN || (n == bestN && (bestID == 0 || wid < bestID)) {
			bestID, bestN = wid, n
		}
	}
	if bestID <= 0 {
		return 0, 0
	}
	return bestID, bestN
}

// chuiZhuSubtreeSize 以 n 为根的子树人数（用于多根时挑主根：后代最多者为主支）
func chuiZhuSubtreeSize(n *chuiZhuNode) int {
	if n == nil {
		return 0
	}
	seen := map[*chuiZhuNode]bool{}
	var walk func(x *chuiZhuNode) int
	walk = func(x *chuiZhuNode) int {
		if x == nil || seen[x] {
			return 0
		}
		seen[x] = true
		total := 0
		for _, c := range x.children {
			total += 1 + walk(c)
		}
		return total
	}
	return walk(n)
}
