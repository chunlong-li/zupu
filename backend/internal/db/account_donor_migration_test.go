package db

import (
	"testing"

	"familytree/internal/config"
)

// 回归：账目「捐款人姓名」列（account_entries.donor）只写在建表语句里时，
// 存量库（CREATE TABLE IF NOT EXISTS 为空操作）永远缺列 → 接口 SELECT/INSERT 全报错。
// 启动迁移必须 ALTER 补列且幂等；老库只有 member_id 的账目要按成员姓名回填快照，
// 已保存的自定义文本不得被改写。
func TestAccountEntryDonorColumnMigration(t *testing.T) {
	cfg := &config.Config{DataDir: t.TempDir(), AdminUser: "admin", AdminPass: "pass"}
	database, err := Init(cfg)
	if err != nil {
		t.Fatalf("首次 Init 失败: %v", err)
	}
	// 模拟老库：去掉 donor 列，只留成员 + 账本 + 账目（一条挂成员、一条自定义）
	for _, q := range []string{
		`ALTER TABLE account_entries DROP COLUMN donor`,
		`INSERT INTO members (id, generation, surname, given_name, name, gender) VALUES (7, 3, '李', '四', '李四', 1)`,
		`INSERT INTO account_books (id, title, status, is_public, book_type) VALUES (1, '捐款账簿', 'open', 1, 'donation')`,
		`INSERT INTO account_entries (id, book_id, kind, amount, summary, member_id, status) VALUES (101, 1, 'in', 100, '成员捐款', 7, 'approved')`,
		`INSERT INTO account_entries (id, book_id, kind, amount, summary, member_id, status) VALUES (102, 1, 'in', 50, '自定义捐款', 0, 'approved')`,
	} {
		if _, err := database.Exec(q); err != nil {
			t.Fatalf("模拟老库失败: %v\n%s", err, q)
		}
	}
	database.Close()

	// 第 1 次重启：补列 + 按成员姓名回填快照
	database, err = Init(cfg)
	if err != nil {
		t.Fatalf("重启 Init 失败: %v", err)
	}
	var linkedDonor, customDonor string
	if err := database.QueryRow(`SELECT COALESCE(donor,'') FROM account_entries WHERE id=101`).Scan(&linkedDonor); err != nil {
		t.Fatalf("donor 列未补齐: %v", err)
	}
	if linkedDonor != "李四" {
		t.Fatalf("成员账目 donor=%q，期望按成员姓名回填「李四」", linkedDonor)
	}
	if err := database.QueryRow(`SELECT COALESCE(donor,'') FROM account_entries WHERE id=102`).Scan(&customDonor); err != nil {
		t.Fatalf("donor 列未补齐: %v", err)
	}
	if customDonor != "" {
		t.Fatalf("未关联成员的账目 donor=%q，期望保持空（不擅自回填）", customDonor)
	}
	// 给自定义账目写入文本
	if _, err := database.Exec(`UPDATE account_entries SET donor='张三（外姓）' WHERE id=102`); err != nil {
		t.Fatalf("写入自定义 donor 失败: %v", err)
	}
	database.Close()

	// 第 2 次重启（幂等）：自定义文本不被覆盖，成员快照保持
	database, err = Init(cfg)
	if err != nil {
		t.Fatalf("二次重启 Init 失败: %v", err)
	}
	defer database.Close()
	if err := database.QueryRow(`SELECT COALESCE(donor,'') FROM account_entries WHERE id=102`).Scan(&customDonor); err != nil {
		t.Fatalf("自定义 donor 读取失败: %v", err)
	}
	if customDonor != "张三（外姓）" {
		t.Fatalf("重启后自定义 donor=%q，期望保持「张三（外姓）」", customDonor)
	}
	if err := database.QueryRow(`SELECT COALESCE(donor,'') FROM account_entries WHERE id=101`).Scan(&linkedDonor); err != nil {
		t.Fatalf("成员快照读取失败: %v", err)
	}
	if linkedDonor != "李四" {
		t.Fatalf("重启后成员快照 donor=%q，期望保持「李四」", linkedDonor)
	}
}
