package db

import (
	"testing"

	"familytree/internal/config"
)

// 房支层级迁移回归：成员 branch 文本为短名时，启动迁移不得按短名新建
// 一层同名房支并搬走二层成员。只补 branch_id=0 且唯一匹配者；任意层级
// 已有同名不建副本；有效 branch_id 绝不覆盖。
func TestBranchMigrationKeepsHierarchy(t *testing.T) {
	cfg := &config.Config{DataDir: t.TempDir(), AdminUser: "admin", AdminPass: "pass"}
	database, err := Init(cfg)
	if err != nil {
		t.Fatalf("首次 Init 失败: %v", err)
	}
	for _, q := range []string{
		// 甲房（一层）下有乙房（二层）；丁房（一层）下也有乙房（二层，同短名不同上级）
		`INSERT INTO branches (id, name, parent_id, path, level, sort_order) VALUES
			(1, '甲房', 0, '1', 1, 0),
			(2, '乙房', 1, '1/2', 2, 0),
			(3, '丁房', 0, '3', 1, 0),
			(4, '乙房', 3, '3/4', 2, 0)`,
		`INSERT INTO members (id, generation, surname, given_name, name, gender, branch, branch_id) VALUES
			(101, 20, '某', '甲', '某甲', 1, '乙房', 2),
			(102, 20, '某', '乙', '某乙', 1, '乙房', 0),
			(103, 20, '某', '丙', '某丙', 1, '丙房', 0),
			(104, 20, '某', '丁', '某丁', 1, '甲房', 0),
			(105, 20, '某', '戊', '某戊', 1, '甲房', 2)`,
	} {
		if _, err := database.Exec(q); err != nil {
			t.Fatalf("种子失败: %v", err)
		}
	}
	database.Close()

	for round := 0; round < 2; round++ {
		database, err = Init(cfg)
		if err != nil {
			t.Fatalf("第 %d 次重启 Init 失败: %v", round+1, err)
		}
		// 不得新建一层「乙房」副本：乙房仍只有二层两条
		var yiCount, yiTop int
		database.QueryRow(`SELECT COUNT(*) FROM branches WHERE name='乙房'`).Scan(&yiCount)
		database.QueryRow(`SELECT COUNT(*) FROM branches WHERE name='乙房' AND COALESCE(parent_id,0)=0`).Scan(&yiTop)
		if yiCount != 2 || yiTop != 0 {
			t.Errorf("重启%d 乙房条数=%d 一层副本=%d，期望 2/0", round+1, yiCount, yiTop)
		}
		branchOf := func(id int64) (int64, string) {
			var bid int64
			var text string
			if err := database.QueryRow(`SELECT COALESCE(branch_id,0), COALESCE(branch,'') FROM members WHERE id=?`, id).Scan(&bid, &text); err != nil {
				t.Fatal(err)
			}
			return bid, text
		}
		if bid, _ := branchOf(101); bid != 2 {
			t.Errorf("重启%d 二层成员被搬走: branch_id=%d want 2", round+1, bid)
		}
		if bid, _ := branchOf(102); bid != 0 {
			t.Errorf("重启%d 同短名多匹配不应硬分: branch_id=%d want 0", round+1, bid)
		}
		if bid, _ := branchOf(104); bid != 1 {
			t.Errorf("重启%d 唯一匹配应补齐: branch_id=%d want 1", round+1, bid)
		}
		if bid, text := branchOf(105); bid != 2 || text != "甲房" {
			t.Errorf("重启%d 有效 branch_id 不应覆盖: branch_id=%d branch=%q want 2/甲房", round+1, bid, text)
		}
		// 全新短名丙房：建一层并补齐成员
		var bingID int64
		if err := database.QueryRow(`SELECT id FROM branches WHERE name='丙房' AND COALESCE(parent_id,0)=0`).Scan(&bingID); err != nil {
			t.Fatalf("重启%d 丙房未建: %v", round+1, err)
		}
		if bid, _ := branchOf(103); bid != bingID {
			t.Errorf("重启%d 丙房成员 branch_id=%d want %d", round+1, bid, bingID)
		}
		database.Close()
	}
}
