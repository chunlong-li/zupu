package handler

import (
	"fmt"
	"strings"
)

// 复姓表（两字复姓，去重）。
//
// 口径（属主 2026-12-03 定）：
//   - 只收**两字复姓**；四字姓名前两字不在表内 → 按单姓处理，不提示（如「李陈某某」）；
//   - 表只用于「疑似复姓」提示，最终由用户选择：是=姓取前两字，否=姓取首字；
//   - 以简体常见写法为准，异体/繁体不重复收录（如「欧阳」不再收「歐陽」）。
//
// 取舍说明：网络流传的「百家姓」断句里混进了「晋楚、闫法、汝鄢、涂钦、仉督、岳帅、缑亢、
// 况后、有琴、商牟、佘佴、伯赏」等，这些是把单姓hard断成两字，并不是复姓，故不收录。
var compoundSurnameList = []string{
	"欧阳", "上官", "司马", "诸葛", "东方", "皇甫", "尉迟", "公孙",
	"慕容", "长孙", "宇文", "司徒", "司空", "夏侯", "令狐", "端木",
	"独孤", "南宫", "西门", "东郭", "百里", "呼延", "梁丘", "左丘",
	"东门", "第五", "万俟", "闻人", "赫连", "澹台", "公冶", "宗政",
	"濮阳", "淳于", "单于", "太叔", "申屠", "公羊", "轩辕", "钟离",
	"闾丘", "亓官", "司寇", "子车", "颛孙", "巫马", "公西", "漆雕",
	"乐正", "壤驷", "公良", "拓跋", "夹谷", "宰父", "谷梁", "太史",
	"仲孙", "鲜于", "南荣", "东野", "北宫", "王孙", "叔孙", "仲长",
	"中行", "南门", "申徒", "公伯", "公输", "公乘", "公皙", "公牛",
	"公山", "公孟", "公叔", "公仪", "公玉", "公仲", "公正", "公朱",
	"子阳", "子思", "子桑", "子孟", "子言", "子服", "子家", "子玉",
	"子叔", "子石", "子士", "子驷", "子庭", "子西", "子夏", "子襄",
	"子行", "子仪", "子有", "子羽", "子渊", "子舆", "子展", "子张",
	"子哲", "子之", "子仲", "子重", "子产", "子期", "子木", "子旗",
	"吾丘", "吾土", "虞丘", "於陵", "榆罔", "鱼孙", "鱼门", "右师",
	"右行", "右宰", "左师", "左人", "左尹", "左史", "东宫", "东关",
	"东乡", "东楼", "东莱", "东里", "东阳", "东周", "北门", "北郭",
	"北殷", "北乡", "北唐", "西郭", "西乞", "西乡", "西河", "西陵",
	"南郭", "南史", "南公", "南野", "中垒", "中山", "中叔", "中孙",
	"中英", "中黄", "中野", "王子", "王官", "王史", "王人", "王叔",
	"叔仲", "叔夜", "叔向", "叔梁", "仲叔", "仲梁", "仲容", "申公",
	"申叔", "申鲜", "司城", "司农", "司功", "司士", "司成", "太傅",
	"太师", "太祝", "太伯", "太公", "少师", "少正", "少叔", "少室",
	"邯郸", "夏后", "夏父", "夏丁", "屈突", "屈侯", "乞伏", "叱干",
	"叱利", "贺兰", "贺拔", "贺若", "贺楼", "呼衍", "若干", "若敖",
	"屠岸", "屠羊", "屠门", "微生", "微子", "尾生", "尾勺", "新垣",
	"新城", "信都", "信成", "延陵", "阳门", "阳城", "阳成", "阳里",
	"羊舌", "羊角", "尹文", "尹公", "雍门", "雍丘", "云阳", "臧孙",
	"臧文", "章仇", "章佳", "终葵", "终利", "周阳", "周生", "周史",
	"主父", "诸梁", "祝其", "祝史", "祝丘", "宗伯", "宗正", "尊卢",
	"段干", "归海", "墨哈", "谯笪", "年爱", "阳佟", "言福", "侍其",
	"曼丘", "毋丘", "毌丘", "条狼", "纥干", "厍狄", "库狄", "莫那",
}

// compoundSurnameSet 判定用索引（数量很小，线性查表也够快；这里建 map 便于复用）
var compoundSurnameSet = func() map[string]struct{} {
	m := make(map[string]struct{}, len(compoundSurnameList))
	for _, s := range compoundSurnameList {
		m[s] = struct{}{}
	}
	return m
}()

// CompoundSurnames 返回复姓表副本（供前端提示与自检使用）
func CompoundSurnames() []string {
	out := make([]string, len(compoundSurnameList))
	copy(out, compoundSurnameList)
	return out
}

// IsCompoundSurname 判断两字姓是否在复姓表内
func IsCompoundSurname(surname string) bool {
	_, ok := compoundSurnameSet[strings.TrimSpace(surname)]
	return ok
}

// SplitCompoundSurname 若姓名前两字是复姓、且后面还有名，返回（复姓, 名, true）。
// 至少 3 个字才算：两字姓名（如「欧阳」）不当成人名做复姓提示。
func SplitCompoundSurname(name string) (surname, given string, ok bool) {
	rs := []rune(strings.TrimSpace(name))
	if len(rs) < 3 {
		return "", "", false
	}
	two := string(rs[:2])
	if _, hit := compoundSurnameSet[two]; !hit {
		return "", "", false
	}
	rest := strings.TrimSpace(string(rs[2:]))
	if rest == "" {
		return "", "", false
	}
	return two, rest, true
}

// 复姓处理方式：预览/导入请求里的 compound 参数
const (
	compoundModeApply  = "apply"  // 全部按复姓
	compoundModeIgnore = "ignore" // 全部按单姓（首字拆分）
)

// normalizeCompoundMode 规整 compound 参数，非法值一律视为「未选择」
func normalizeCompoundMode(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case compoundModeApply, "yes", "1", "true", "是":
		return compoundModeApply
	case compoundModeIgnore, "no", "0", "false", "否":
		return compoundModeIgnore
	}
	return ""
}

// compoundCandidate 导入预览里「疑似复姓」的行，供前端一次提示（全部应用/全部忽略）
type compoundCandidate struct {
	RowNo    int    `json:"row_no"`
	MemberID int64  `json:"member_id"`
	Name     string `json:"name"`
	Compound string `json:"compound"`
	Given    string `json:"given"`
}

// formatCompoundCandidates 给表级提示用（如「欧阳、司马」）
func formatCompoundCandidates(cands []compoundCandidate) string {
	seen := map[string]bool{}
	names := make([]string, 0, 4)
	for _, c := range cands {
		if seen[c.Compound] {
			continue
		}
		seen[c.Compound] = true
		names = append(names, c.Compound)
	}
	if len(names) > 6 {
		names = append(names[:6], "…")
	}
	if len(names) == 0 {
		return ""
	}
	return fmt.Sprintf("%d 行（%s）", len(cands), strings.Join(names, "、"))
}
