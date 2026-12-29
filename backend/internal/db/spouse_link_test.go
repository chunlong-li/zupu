package db

import (
	"database/sql"
	"testing"

	"familytree/internal/config"

	_ "github.com/mattn/go-sqlite3"
)

// 配偶↔成员关联读取归一：互为对方配偶记录 / 子女父母互证才认定，
// 同名无互证、多候选都不误合并；脏关联读时忽略；不写库。
func TestResolveSpouseLinkedMembers(t *testing.T) {
	database, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	for _, q := range []string{
		`CREATE TABLE members (id INTEGER PRIMARY KEY, name TEXT, surname TEXT, given_name TEXT,
			father_id INTEGER DEFAULT 0, mother_id INTEGER DEFAULT 0)`,
		`CREATE TABLE spouses (id INTEGER PRIMARY KEY, member_id INTEGER, name TEXT,
			surname TEXT, given_name TEXT, linked_member_id INTEGER DEFAULT 0)`,
		// 甲妻(399) / 乙夫(400) 互为成员，互为对方配偶记录（361/362），子女 401
		`INSERT INTO members (id, name, surname, given_name, father_id, mother_id) VALUES
			(399,'某甲妻','某','甲妻',0,0),(400,'某乙夫','某','乙夫',0,0),
			(401,'某子','某','子',400,399),
			(510,'李夫','李','夫',0,0),(610,'某同名','某','同名',0,0),
			(520,'李双夫','李','双夫',0,0),(620,'王双','王','双',0,0),(621,'王双','王','双',0,0),
			(530,'赵夫','赵','夫',0,0),(630,'钱妻','钱','妻',0,0),
			(631,'赵子','赵','子',530,630),
			(540,'孙夫','孙','夫',0,0)`,
		`INSERT INTO spouses (id, member_id, name, surname, given_name, linked_member_id) VALUES
			(361,399,'某乙夫','某','乙夫',0),
			(362,400,'某甲妻','某','甲妻',0),
			(511,510,'某同名','某','同名',0),
			(521,520,'王双','王','双',0),
			(522,620,'李双夫','李','双夫',0),
			(523,621,'李双夫','李','双夫',0),
			(531,530,'钱妻','钱','妻',0),
			(541,540,'王小花','王','小花',9999)`,
	} {
		if _, err := database.Exec(q); err != nil {
			t.Fatalf("建表/种子失败: %v\n%s", err, q)
		}
	}

	// 361↔400、362↔399（互指+子女互证）、531↔630（仅子女互证）、
	// 522/523→520 共 5 条；511 无互证、521 不唯一、541 脏关联均不认定。
	resolved := ResolveSpouseLinkedMembers(database)
	if len(resolved) != 5 {
		t.Fatalf("认定条数 = %d，期望 5: %v", len(resolved), resolved)
	}
	want := map[int64]int64{
		361: 400, 362: 399,
		511: 0, 521: 0,
		522: 520, 523: 520,
		531: 630, 541: 0,
	}
	for id, w := range want {
		if got := resolved[id]; got != w {
			t.Errorf("spouse %d 读时关联 = %d，期望 %d", id, got, w)
		}
	}
	// 不写库：linked_member_id 原值不变（361 仍 0、541 脏值仍在）
	var raw int64
	database.QueryRow(`SELECT linked_member_id FROM spouses WHERE id=361`).Scan(&raw)
	if raw != 0 {
		t.Fatalf("读取归一不应写库，361 linked_member_id=%d want 0", raw)
	}
	database.QueryRow(`SELECT linked_member_id FROM spouses WHERE id=541`).Scan(&raw)
	if raw != 9999 {
		t.Fatalf("读取归一不应改脏数据，541 linked_member_id=%d want 9999", raw)
	}
}

// 启动不回填：存量库重新 Init 后 linked_member_id 保持原值，
// 读时归一仍能认定。
func TestStartupDoesNotBackfillSpouseLink(t *testing.T) {
	cfg := &config.Config{DataDir: t.TempDir(), AdminUser: "admin", AdminPass: "pass"}
	database, err := Init(cfg)
	if err != nil {
		t.Fatalf("首次 Init 失败: %v", err)
	}
	for _, q := range []string{
		`INSERT INTO members (id, generation, surname, given_name, name, gender) VALUES
			(399,20,'某','甲妻','某甲妻',2),(400,20,'某','乙夫','某乙夫',1),
			(510,20,'李','夫','李夫',1),(610,20,'某','同名','某同名',2)`,
		`INSERT INTO spouses (id, member_id, surname, given_name, name, type) VALUES
			(361,399,'某','乙夫','某乙夫','正配'),
			(362,400,'某','甲妻','某甲妻','正配'),
			(511,510,'某','同名','某同名','正配')`,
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
		for _, id := range []int{361, 362, 511} {
			var got int64
			if err := database.QueryRow(`SELECT COALESCE(linked_member_id,0) FROM spouses WHERE id=?`, id).Scan(&got); err != nil {
				t.Fatal(err)
			}
			if got != 0 {
				t.Errorf("重启%d spouse %d linked_member_id = %d，期望不回填保持 0", round+1, id, got)
			}
		}
		resolved := ResolveSpouseLinkedMembers(database)
		if resolved[361] != 400 || resolved[362] != 399 || resolved[511] != 0 {
			t.Errorf("重启%d 读时归一 = %v，期望 361→400 362→399 511→0", round+1, resolved)
		}
		database.Close()
	}
}
