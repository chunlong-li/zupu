package handler

import (
	"database/sql"
	"strings"

	"github.com/gin-gonic/gin"
)

// AppTokenDays 手机 App 的长效 token 有效期（天）。
const AppTokenDays = 365

// tokenUser 按 token 解析出的用户。
type tokenUser struct {
	ID           int
	Username     string
	Role         string
	Branch       string
	NeedChangePw int
}

// requestToken 取本次请求带的 token（Authorization: Bearer 或 ?token=）。
func requestToken(c *gin.Context) string {
	tok := c.GetHeader("Authorization")
	tok = strings.TrimPrefix(tok, "Bearer ")
	tok = strings.TrimSpace(tok)
	if tok == "" {
		tok = strings.TrimSpace(c.Query("token"))
	}
	return tok
}

// findUserByToken 两种 token 都认：
//  1. users.token —— 网页端老机制（一次登录一个，会被下一次网页登录覆盖）
//  2. user_tokens —— 手机 App 的长效 token（多台设备可共存，不再互相顶号）
func findUserByToken(db *sql.DB, token string) (tokenUser, bool) {
	var u tokenUser
	if token == "" {
		return u, false
	}
	err := db.QueryRow(
		`SELECT id, COALESCE(username,''), role, COALESCE(branch,''), COALESCE(need_change_pw,0)
		 FROM users WHERE token = ? AND token != ''`, token,
	).Scan(&u.ID, &u.Username, &u.Role, &u.Branch, &u.NeedChangePw)
	if err == nil {
		return u, true
	}
	err = db.QueryRow(
		`SELECT u.id, COALESCE(u.username,''), u.role, COALESCE(u.branch,''), COALESCE(u.need_change_pw,0)
		 FROM user_tokens t JOIN users u ON u.id = t.user_id
		 WHERE t.token = ? AND (t.expires_at IS NULL OR t.expires_at = '' OR t.expires_at > CURRENT_TIMESTAMP)`, token,
	).Scan(&u.ID, &u.Username, &u.Role, &u.Branch, &u.NeedChangePw)
	if err != nil {
		return u, false
	}
	db.Exec(`UPDATE user_tokens SET last_used_at = CURRENT_TIMESTAMP WHERE token = ?`, token)
	return u, true
}

// revokeAllTokens 该用户全部下线（改密码/重置密码/删账号时用）。
func revokeAllTokens(db *sql.DB, userID int) {
	db.Exec(`UPDATE users SET token = '' WHERE id = ?`, userID)
	db.Exec(`DELETE FROM user_tokens WHERE user_id = ?`, userID)
}

// revokeOtherTokens 保留当前这条 token，其它全部吊销（改密码后当前设备不掉线）。
func revokeOtherTokens(db *sql.DB, userID int, keep string) {
	if keep == "" {
		revokeAllTokens(db, userID)
		return
	}
	db.Exec(`UPDATE users SET token = '' WHERE id = ? AND token != ?`, userID, keep)
	db.Exec(`DELETE FROM user_tokens WHERE user_id = ? AND token != ?`, userID, keep)
}
