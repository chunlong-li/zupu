package handler

import "testing"

// 过继双挂开关接垂珠：开=本人挂嗣父 + 生父下出继副本；关=只挂主承嗣父一份。
func TestHangChuiZhuAdoptedDualHang(t *testing.T) {
	build := func() (bio, foster, child *chuiZhuNode, nodes []*chuiZhuNode, byID map[int64]*chuiZhuNode, adoptMap map[int64][]Adoption) {
		bio = &chuiZhuNode{id: 1, name: "生父"}
		foster = &chuiZhuNode{id: 2, name: "嗣父"}
		child = &chuiZhuNode{id: 3, name: "子", fatherID: 1}
		bio.children = []*chuiZhuNode{child}
		nodes = []*chuiZhuNode{bio, foster, child}
		byID = map[int64]*chuiZhuNode{1: bio, 2: foster, 3: child}
		adoptMap = map[int64][]Adoption{3: {{FatherID: 2, FatherName: "嗣父", Kind: "嗣父"}}}
		return
	}

	bio, foster, child, nodes, byID, adoptMap := build()
	hangChuiZhuAdopted(nodes, byID, adoptMap, true)
	if len(foster.children) != 1 || foster.children[0] != child || child.fatherID != 2 {
		t.Fatalf("双挂开：本人应挂嗣父下，foster.children=%v fatherID=%d", foster.children, child.fatherID)
	}
	if len(bio.children) != 1 || !bio.children[0].outCopy || bio.children[0].id != 3 {
		t.Fatalf("双挂开：生父下应有出继副本，bio.children=%+v", bio.children)
	}

	bio, foster, child, nodes, byID, adoptMap = build()
	hangChuiZhuAdopted(nodes, byID, adoptMap, false)
	if len(foster.children) != 1 || foster.children[0] != child || child.fatherID != 2 {
		t.Fatalf("双挂关：本人仍应挂嗣父下，foster.children=%v fatherID=%d", foster.children, child.fatherID)
	}
	if len(bio.children) != 0 {
		t.Fatalf("双挂关：生父下不应有出继副本，bio.children=%+v", bio.children)
	}
}
