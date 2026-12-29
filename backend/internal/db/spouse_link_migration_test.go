package db

import (
	"testing"

	"familytree/internal/config"
)

// 回归：spouses.linked_member_id 只写在建表语句里时，作者版存量库
// （CREATE TABLE IF NOT EXISTS 为空操作）永远缺列，各配偶查询因缺列
// 报错被吞、配偶整批不显示。启动迁移必须 ALTER 补列且幂等。
func TestSpouseLinkedMemberColumnMigration(t *testing.T) {
	cfg := &config.Config{DataDir: t.TempDir(), AdminUser: "admin", AdminPass: "pass"}
	database, err := Init(cfg)
	if err != nil {
		t.Fatalf("首次 Init 失败: %v", err)
	}
	// 模拟作者版老库：去掉该列与索引，只留一条配偶记录
	for _, q := range []string{
		`DROP INDEX IF EXISTS idx_spouses_linked`,
		`ALTER TABLE spouses DROP COLUMN linked_member_id`,
		`INSERT INTO members (id, generation, surname, given_name, name, gender) VALUES (1, 1, '某', '甲', '某甲', 1)`,
		`INSERT INTO spouses (id, member_id, surname, name, type) VALUES (11, 1, '王', '王氏', '正配')`,
	} {
		if _, err := database.Exec(q); err != nil {
			t.Fatalf("模拟老库失败: %v\n%s", err, q)
		}
	}
	database.Close()

	for round := 0; round < 2; round++ {
		database, err = Init(cfg)
		if err != nil {
			t.Fatalf("第 %d 次重启 Init 失败: %v", round+1, err)
		}
		var linked int64
		if err := database.QueryRow(`SELECT COALESCE(linked_member_id,0) FROM spouses WHERE id=11`).Scan(&linked); err != nil {
			t.Fatalf("重启%d linked_member_id 列未补齐: %v", round+1, err)
		}
		if linked != 0 {
			t.Fatalf("重启%d 老配偶 linked_member_id=%d，期望 0（不回填改老数据）", round+1, linked)
		}
		database.Close()
	}
}
