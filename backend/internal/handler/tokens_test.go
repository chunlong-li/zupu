package handler

import (
	"database/sql"
	"testing"

	_ "github.com/mattn/go-sqlite3"
)

func tokenTestDB(t *testing.T) *sql.DB {
	t.Helper()
	database, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })
	_, err = database.Exec(`
CREATE TABLE users (id INTEGER PRIMARY KEY, username TEXT, password TEXT, role TEXT, branch TEXT DEFAULT '',
  token VARCHAR(128) DEFAULT '', need_change_pw INTEGER DEFAULT 0);
CREATE TABLE user_tokens (token VARCHAR(128) PRIMARY KEY, user_id INT NOT NULL,
  client VARCHAR(32) DEFAULT '', created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
  expires_at DATETIME, last_used_at DATETIME);
INSERT INTO users (id, username, password, role, token) VALUES (1, '龙哥', 'x', '超级管理员', 'webtoken');
INSERT INTO user_tokens (token, user_id, client, created_at, expires_at)
  VALUES ('apptoken', 1, 'app', CURRENT_TIMESTAMP, datetime('now', '+365 day'));
INSERT INTO user_tokens (token, user_id, client, created_at, expires_at)
  VALUES ('expiredtoken', 1, 'app', CURRENT_TIMESTAMP, datetime('now', '-1 day'));
`)
	if err != nil {
		t.Fatal(err)
	}
	return database
}

func TestFindUserByTokenWebAndApp(t *testing.T) {
	database := tokenTestDB(t)

	u, ok := findUserByToken(database, "webtoken")
	if !ok || u.ID != 1 || u.Username != "龙哥" {
		t.Fatalf("网页 token 应能解析, got %+v ok=%v", u, ok)
	}
	u, ok = findUserByToken(database, "apptoken")
	if !ok || u.ID != 1 || u.Username != "龙哥" || u.Role != "超级管理员" {
		t.Fatalf("App 长效 token 应能解析, got %+v ok=%v", u, ok)
	}
	if _, ok = findUserByToken(database, "expiredtoken"); ok {
		t.Fatal("过期的 App token 不应通过")
	}
	if _, ok = findUserByToken(database, "nope"); ok {
		t.Fatal("不存在的 token 不应通过")
	}
	if _, ok = findUserByToken(database, ""); ok {
		t.Fatal("空 token 不应通过")
	}
}

func TestWebLoginDoesNotKickAppToken(t *testing.T) {
	database := tokenTestDB(t)
	// 模拟网页端重新登录：users.token 被换成新值
	if _, err := database.Exec(`UPDATE users SET token = 'webtoken2' WHERE id = 1`); err != nil {
		t.Fatal(err)
	}
	if _, ok := findUserByToken(database, "webtoken"); ok {
		t.Fatal("旧网页 token 应被覆盖（老行为不变）")
	}
	if _, ok := findUserByToken(database, "webtoken2"); !ok {
		t.Fatal("新网页 token 应可用")
	}
	if _, ok := findUserByToken(database, "apptoken"); !ok {
		t.Fatal("网页登录不应把 App 长效 token 顶掉")
	}
}

func TestRevokeTokens(t *testing.T) {
	database := tokenTestDB(t)
	revokeOtherTokens(database, 1, "apptoken")
	if _, ok := findUserByToken(database, "apptoken"); !ok {
		t.Fatal("当前 token 应保留")
	}
	if _, ok := findUserByToken(database, "webtoken"); ok {
		t.Fatal("其它 token 应被吊销")
	}
	revokeAllTokens(database, 1)
	if _, ok := findUserByToken(database, "apptoken"); ok {
		t.Fatal("全部吊销后 apptoken 不应通过")
	}
}
