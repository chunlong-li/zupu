package handler

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"familytree/internal/config"
	"familytree/internal/db"

	"github.com/gin-gonic/gin"
)

// 「家族设置 → 固定初始密码」回归测试：
// 开：自动建号 / 新建用户 / 重置密码 的初始密码 = 固定值；关：保持原行为（姓名派生 12 位 / 随机 12 位）。

func newPwTestEnv(t *testing.T) (*AuthHandler, *SettingsHandler) {
	t.Helper()
	cfg := &config.Config{DataDir: t.TempDir(), AdminUser: "admin", AdminPass: "pass"}
	database, err := db.Init(cfg)
	if err != nil {
		t.Fatalf("初始化测试库失败: %v", err)
	}
	t.Cleanup(func() { _ = database.Close() })
	EnsureUserTable(database) // users 表的 token / need_change_pw 列由启动时补齐，测试里也要补
	// 建一个成员，供「自动建号」用
	if _, err := database.Exec(`INSERT INTO members (generation, surname, given_name, name, gender) VALUES (1,'李','一','李一',1)`); err != nil {
		t.Fatalf("插入成员失败: %v", err)
	}
	return &AuthHandler{DB: database}, &SettingsHandler{DB: database}
}

// setFixedPw 通过设置接口写开关 + 固定密码，返回响应状态码
func setFixedPw(t *testing.T, h *SettingsHandler, body map[string]interface{}) int {
	t.Helper()
	gin.SetMode(gin.TestMode)
	b, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPut, "/api/settings/family-surname", bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = req
	h.UpdateFamilySurname(c)
	return w.Code
}

func TestFixedInitialPasswordValidation(t *testing.T) {
	_, sh := newPwTestEnv(t)

	// 太短（<6 位）应被拒
	if code := setFixedPw(t, sh, map[string]interface{}{"fixed_initial_password": "12345"}); code != http.StatusBadRequest {
		t.Fatalf("5 位固定密码应被拒（400），实际 %d", code)
	}
	// 开关打开但没有固定密码 → 拒
	if code := setFixedPw(t, sh, map[string]interface{}{"use_fixed_initial_password": true}); code != http.StatusBadRequest {
		t.Fatalf("无固定密码时打开开关应被拒（400），实际 %d", code)
	}
	// 6 位 + 打开开关 → 通过
	if code := setFixedPw(t, sh, map[string]interface{}{
		"fixed_initial_password":     "abc123",
		"use_fixed_initial_password": true,
	}); code != http.StatusOK {
		t.Fatalf("合法固定密码应保存成功，实际 %d", code)
	}
	if !UseFixedInitialPassword(sh.DB) {
		t.Fatal("开关应为打开")
	}
	if got := FixedInitialPassword(sh.DB); got != "abc123" {
		t.Fatalf("生效的固定密码应为 abc123，实际 %q", got)
	}
	// 关掉开关 → 固定密码不再生效（但设置值仍保留）
	if code := setFixedPw(t, sh, map[string]interface{}{"use_fixed_initial_password": false}); code != http.StatusOK {
		t.Fatalf("关闭开关应成功，实际 %d", code)
	}
	if got := FixedInitialPassword(sh.DB); got != "" {
		t.Fatalf("开关关闭后不应生效，实际 %q", got)
	}
}

func TestAutoCreateAccountPassword(t *testing.T) {
	ah, sh := newPwTestEnv(t)

	// ① 开关关：自动建号 = 按姓名派生的 12 位数字（原行为）
	u, found, err := ah.resolveLoginUser("李一")
	if err != nil || !found {
		t.Fatalf("自动建号失败: found=%v err=%v", found, err)
	}
	want := deriveNamePassword("李一", ah.memberPwSalt())
	if ok, _ := verifyPassword(u.Password, want); !ok {
		t.Fatalf("开关关：密码应为姓名派生值 %s", want)
	}
	if len(want) != 12 {
		t.Fatalf("姓名派生密码应为 12 位，实际 %d 位", len(want))
	}

	// 清掉账号，打开固定密码开关后再自动建号
	if _, err := sh.DB.Exec(`DELETE FROM users WHERE username = '李一'`); err != nil {
		t.Fatalf("删除账号失败: %v", err)
	}
	if code := setFixedPw(t, sh, map[string]interface{}{
		"fixed_initial_password":     "Family@2026",
		"use_fixed_initial_password": true,
	}); code != http.StatusOK {
		t.Fatalf("设置固定密码失败: %d", code)
	}
	u2, found, err := ah.resolveLoginUser("李一")
	if err != nil || !found {
		t.Fatalf("自动建号失败: found=%v err=%v", found, err)
	}
	if ok, _ := verifyPassword(u2.Password, "Family@2026"); !ok {
		t.Fatal("开关开：自动建号密码应为固定值 Family@2026")
	}
	if u2.NeedChangePw != 1 {
		t.Fatalf("自动建号仍应 need_change_pw=1，实际 %d", u2.NeedChangePw)
	}
}

func TestCreateUserAutoPassword(t *testing.T) {
	ah, sh := newPwTestEnv(t)
	gin.SetMode(gin.TestMode)

	call := func(body map[string]interface{}) (int, string) {
		b, _ := json.Marshal(body)
		req := httptest.NewRequest(http.MethodPost, "/api/users", bytes.NewReader(b))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = req
		c.Set("role", RoleSuperAdmin)
		ah.CreateUser(c)
		var out struct {
			Password string `json:"password"`
		}
		_ = json.Unmarshal(w.Body.Bytes(), &out)
		return w.Code, out.Password
	}

	// ① 开关关：未填密码 → 按用户名派生 12 位
	code, pw := call(map[string]interface{}{"username": "李二", "role": RoleMember})
	if code != http.StatusOK {
		t.Fatalf("创建用户失败: %d", code)
	}
	want := deriveNamePassword("李二", ah.memberPwSalt())
	if pw != want || len(pw) != 12 {
		t.Fatalf("开关关：新建用户初始密码应为姓名派生 12 位 %s，实际 %q", want, pw)
	}

	// ② 开关开：未填密码 → 固定密码
	if code := setFixedPw(t, sh, map[string]interface{}{
		"fixed_initial_password":     "Fixed@1234",
		"use_fixed_initial_password": true,
	}); code != http.StatusOK {
		t.Fatalf("设置固定密码失败: %d", code)
	}
	code, pw = call(map[string]interface{}{"username": "李三", "role": RoleMember})
	if code != http.StatusOK {
		t.Fatalf("创建用户失败: %d", code)
	}
	if pw != "Fixed@1234" {
		t.Fatalf("开关开：新建用户初始密码应为固定值 Fixed@1234，实际 %q", pw)
	}

	// ③ 用户自己指定了密码：不受固定密码影响
	code, pw = call(map[string]interface{}{"username": "李四", "role": RoleMember, "password": "MyOwnPass"})
	if code != http.StatusOK || pw != "MyOwnPass" {
		t.Fatalf("显式密码不应被固定密码覆盖: code=%d pw=%q", code, pw)
	}
}

func TestGedcomAccountListUsesFixedPassword(t *testing.T) {
	_, sh := newPwTestEnv(t)
	// 只验证 InitialPassword 在 GEDCOM 列表里的取值口径：开了固定密码就返回固定值
	if code := setFixedPw(t, sh, map[string]interface{}{
		"fixed_initial_password":     "Ged@12345",
		"use_fixed_initial_password": true,
	}); code != http.StatusOK {
		t.Fatalf("设置固定密码失败: %d", code)
	}
	if got := InitialPassword(sh.DB, func() string { return "012345678901" }); got != "Ged@12345" {
		t.Fatalf("InitialPassword 应返回固定值，实际 %q", got)
	}
}
