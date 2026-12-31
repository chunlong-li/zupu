package handler

import "testing"

// 父位成环（过继/入赘改挂误挂）时垂珠排版不无限递归、同一人一页只排一次。
func TestBuildChuiZhuPageParentCycle(t *testing.T) {
	head := &chuiZhuNode{id: 1, generation: 8, name: "甲"}
	a := &chuiZhuNode{id: 2, generation: 9, name: "乙"}
	b := &chuiZhuNode{id: 3, generation: 10, name: "丙"}
	head.children = []*chuiZhuNode{a}
	a.children = []*chuiZhuNode{b}
	b.children = []*chuiZhuNode{head, a} // 环：丙的子女又指回甲/乙
	page, _ := buildChuiZhuPage(head, 8, 1, chuiZhuStep, "")
	seen := map[int64]int{}
	for _, g := range page.Generations {
		for _, m := range g.Members {
			seen[m.ID]++
		}
	}
	for _, id := range []int64{1, 2, 3} {
		if seen[id] != 1 {
			t.Fatalf("成员 %d 应排入恰好一次，got %d（page=%+v）", id, seen[id], seen)
		}
	}
}
