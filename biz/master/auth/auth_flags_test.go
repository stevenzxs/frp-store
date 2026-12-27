package auth

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/VaalaCat/frp-panel/conf"
	"github.com/VaalaCat/frp-panel/defs"
	"github.com/VaalaCat/frp-panel/models"
	"github.com/VaalaCat/frp-panel/pb"
	"github.com/VaalaCat/frp-panel/services/app"
	"github.com/VaalaCat/frp-panel/utils"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"
	"gorm.io/gorm"
)

type authTestEnv struct {
	db       *gorm.DB
	instance app.Application
	router   *gin.Engine
	cfg      conf.Config
}

func newAuthTestEnv(t *testing.T, mutate func(*conf.Config), runtime models.RuntimeConfig) *authTestEnv {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = sqlDB.Close() })
	require.NoError(t, db.AutoMigrate(&models.User{}, &models.EmailVerificationCode{}))
	manager := models.NewDBManager(defs.DBTypeSQLite3)
	manager.SetDB(defs.DBTypeSQLite3, defs.DBRoleDefault, db)
	instance := app.NewApp()
	instance.SetDBManager(manager)
	cfg := conf.Config{}
	cfg.App.GlobalSecret = "auth-test-secret"
	cfg.App.CookieAge = 3600
	cfg.App.CookieName = "frpp-test-cookie"
	cfg.App.CookiePath = "/"
	cfg.App.EnableRegister = true
	if mutate != nil {
		mutate(&cfg)
	}
	instance.SetConfig(cfg)
	instance.SetRuntimeConfig(runtime)
	router := gin.New()
	router.POST("/login", app.Wrapper(instance, LoginHandler))
	router.POST("/register", app.Wrapper(instance, RegisterHandler))
	router.POST("/send-email-code", app.Wrapper(instance, SendEmailCodeHandler))
	router.GET("/register-status", app.Wrapper(instance, GetRegisterStatusHandler))
	router.POST("/forgot-password", app.Wrapper(instance, ForgotPasswordHandler))
	return &authTestEnv{db: db, instance: instance, router: router, cfg: cfg}
}

func (e *authTestEnv) createUser(t *testing.T, user *models.UserEntity, password string) {
	t.Helper()
	hashed, err := utils.HashPassword(password)
	require.NoError(t, err)
	if user.Password == "" {
		user.Password = hashed
	}
	if user.Status == 0 {
		user.Status = models.STATUS_NORMAL
	}
	if user.Token == "" {
		user.Token = user.UserName + "-token"
	}
	require.NoError(t, e.db.Create(&models.User{UserEntity: user}).Error)
}

func protoStr(s string) *string { return &s }

func (e *authTestEnv) loginProto(t *testing.T, req *pb.LoginRequest, rec *httptest.ResponseRecorder) *pb.LoginResponse {
	t.Helper()
	body, err := proto.Marshal(req)
	require.NoError(t, err)
	httpReq := httptest.NewRequest(http.MethodPost, "/login", bytes.NewReader(body))
	httpReq.Header.Set("Content-Type", "application/x-protobuf")
	e.router.ServeHTTP(rec, httpReq)
	resp := &pb.LoginResponse{}
	require.NoError(t, proto.Unmarshal(rec.Body.Bytes(), resp), rec.Body.String())
	return resp
}

func (e *authTestEnv) postJSON(path, body string) (int, map[string]any) {
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	e.router.ServeHTTP(rec, req)
	var result map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &result)
	return rec.Code, result
}

func (e *authTestEnv) registerStatus(t *testing.T) map[string]any {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/register-status", strings.NewReader("{}"))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	e.router.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	var envelope struct {
		Code int            `json:"code"`
		Body map[string]any `json:"body"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &envelope))
	require.EqualValues(t, 200, envelope.Code, rec.Body.String())
	return envelope.Body
}

func TestLoginRememberCookieLockoutAndDisabled(t *testing.T) {
	env := newAuthTestEnv(t, nil, models.RuntimeConfig{
		Security: &models.SecuritySettings{TwoFactorEnabled: false, KeyRotationDays: 90, LoginFailureLimit: 5, LoginLockMinutes: 15},
	})
	env.createUser(t, &models.UserEntity{UserID: 1, TenantID: 1, UserName: "alice", Email: "alice@example.com", Role: defs.UserRole_Admin, RoleKey: defs.RoleSuperAdmin}, "right-pass")
	env.createUser(t, &models.UserEntity{UserID: 2, TenantID: 1, UserName: "disabled", Email: "disabled@example.com", Role: defs.UserRole_Normal, Status: models.STATUS_BANED}, "right-pass")

	// remember=true 使用长期 Cookie。
	rec := httptest.NewRecorder()
	resp := env.loginProto(t, &pb.LoginRequest{Username: protoStr("alice"), Password: protoStr("right-pass"), Remember: proto.Bool(true)}, rec)
	require.Equal(t, pb.RespCode_RESP_CODE_SUCCESS, resp.GetStatus().GetCode())
	require.NotEmpty(t, resp.GetToken())
	cookie := rec.Header().Get("Set-Cookie")
	require.Contains(t, cookie, env.cfg.App.CookieName+"=")
	require.Contains(t, cookie, "Max-Age=3600")
	var stored models.User
	require.NoError(t, env.db.Where("user_id = ?", 1).First(&stored).Error)
	require.NotNil(t, stored.LastLoginAt)

	// remember=false 使用会话 Cookie（无长期 Max-Age），仍返回 token。
	rec = httptest.NewRecorder()
	resp = env.loginProto(t, &pb.LoginRequest{Username: protoStr("alice"), Password: protoStr("right-pass"), Remember: proto.Bool(false)}, rec)
	require.Equal(t, pb.RespCode_RESP_CODE_SUCCESS, resp.GetStatus().GetCode())
	require.NotEmpty(t, resp.GetToken())
	cookie = rec.Header().Get("Set-Cookie")
	require.Contains(t, cookie, env.cfg.App.CookieName+"=")
	require.NotContains(t, cookie, "Max-Age=3600")

	// 连续 5 次密码错误后锁定 15 分钟。
	for i := 0; i < 5; i++ {
		rec = httptest.NewRecorder()
		resp = env.loginProto(t, &pb.LoginRequest{Username: protoStr("alice"), Password: protoStr("wrong-pass")}, rec)
		require.Equal(t, pb.RespCode_RESP_CODE_INVALID, resp.GetStatus().GetCode())
		require.Equal(t, "invalid username or password", resp.GetStatus().GetMessage())
		require.Empty(t, resp.GetToken())
	}
	require.NoError(t, env.db.Where("user_id = ?", 1).First(&stored).Error)
	require.Equal(t, 5, stored.LoginFailedCount)
	require.NotNil(t, stored.LockedUntil)
	lockRemaining := time.Until(*stored.LockedUntil)
	require.Greater(t, lockRemaining, 14*time.Minute)
	require.LessOrEqual(t, lockRemaining, 15*time.Minute)

	rec = httptest.NewRecorder()
	resp = env.loginProto(t, &pb.LoginRequest{Username: protoStr("alice"), Password: protoStr("right-pass")}, rec)
	require.Equal(t, pb.RespCode_RESP_CODE_FORBIDDEN, resp.GetStatus().GetCode())
	require.Contains(t, resp.GetStatus().GetMessage(), "locked")
	require.Contains(t, resp.GetStatus().GetMessage(), "minutes")
	require.Empty(t, resp.GetToken())

	// 阈值与时长热生效（2 次错误锁定 5 分钟）。
	env.instance.SetRuntimeConfig(models.RuntimeConfig{
		Security: &models.SecuritySettings{TwoFactorEnabled: false, KeyRotationDays: 90, LoginFailureLimit: 2, LoginLockMinutes: 5},
	})
	require.NoError(t, env.db.Model(&models.User{}).Where("user_id = ?", 1).Updates(map[string]any{"locked_until": nil, "login_failed_count": 0}).Error)
	for i := 0; i < 2; i++ {
		rec = httptest.NewRecorder()
		env.loginProto(t, &pb.LoginRequest{Username: protoStr("alice"), Password: protoStr("wrong-pass")}, rec)
	}
	require.NoError(t, env.db.Where("user_id = ?", 1).First(&stored).Error)
	require.NotNil(t, stored.LockedUntil)
	require.LessOrEqual(t, time.Until(*stored.LockedUntil), 5*time.Minute)
	// 锁定过期后可再次登录并清零失败计数。
	require.NoError(t, env.db.Model(&models.User{}).Where("user_id = ?", 1).Update("locked_until", time.Now().Add(-time.Minute)).Error)
	rec = httptest.NewRecorder()
	resp = env.loginProto(t, &pb.LoginRequest{Username: protoStr("alice"), Password: protoStr("right-pass")}, rec)
	require.Equal(t, pb.RespCode_RESP_CODE_SUCCESS, resp.GetStatus().GetCode())
	require.NotEmpty(t, resp.GetToken())
	var afterLogin models.User
	require.NoError(t, env.db.Where("user_id = ?", 1).First(&afterLogin).Error)
	require.Equal(t, 0, afterLogin.LoginFailedCount)
	require.Nil(t, afterLogin.LockedUntil)

	// 禁用用户不能登录。
	rec = httptest.NewRecorder()
	resp = env.loginProto(t, &pb.LoginRequest{Username: protoStr("disabled"), Password: protoStr("right-pass")}, rec)
	require.NotEqual(t, pb.RespCode_RESP_CODE_SUCCESS, resp.GetStatus().GetCode())
	require.Empty(t, resp.GetToken())
}

func TestLoginTwoFactorFlow(t *testing.T) {
	original := sendVerificationCode
	t.Cleanup(func() { sendVerificationCode = original })
	var sentTo, sentCode string
	sendVerificationCode = func(_ context.Context, _ models.SmtpConfig, to, code string) error {
		sentTo, sentCode = to, code
		return nil
	}
	env := newAuthTestEnv(t, nil, models.RuntimeConfig{
		Smtp:     &models.SmtpConfig{Host: "smtp.example.com", Port: 465, FromAddress: "bot@example.com", UseTLS: true},
		Security: &models.SecuritySettings{TwoFactorEnabled: true, KeyRotationDays: 90, LoginFailureLimit: 5, LoginLockMinutes: 15},
	})
	env.createUser(t, &models.UserEntity{UserID: 1, TenantID: 1, UserName: "alice", Email: "alice@example.com", Role: defs.UserRole_Admin, RoleKey: defs.RoleSuperAdmin}, "right-pass")
	env.createUser(t, &models.UserEntity{UserID: 2, TenantID: 1, UserName: "bob", Email: "bob@example.com", Role: defs.UserRole_Normal, RoleKey: defs.RoleUser}, "right-pass")

	// 管理员登录触发 2FA，未发送验证码时返回 two_factor_required。
	rec := httptest.NewRecorder()
	resp := env.loginProto(t, &pb.LoginRequest{Username: protoStr("alice"), Password: protoStr("right-pass")}, rec)
	require.Equal(t, pb.RespCode_RESP_CODE_SUCCESS, resp.GetStatus().GetCode())
	require.True(t, resp.GetTwoFactorRequired())
	require.Empty(t, resp.GetToken())

	// 通过 purpose=login 发送邮箱验证码。
	httpCode, body := env.postJSON("/send-email-code", `{"email":"alice@example.com","purpose":"login"}`)
	require.Equal(t, http.StatusOK, httpCode)
	require.EqualValues(t, 200, body["code"])
	require.Equal(t, "alice@example.com", sentTo)
	require.Regexp(t, `^\d{6}$`, sentCode)

	// 错误验证码被拒绝，正确验证码登录成功。
	rec = httptest.NewRecorder()
	resp = env.loginProto(t, &pb.LoginRequest{Username: protoStr("alice"), Password: protoStr("right-pass"), EmailCode: protoStr("000000")}, rec)
	require.Equal(t, pb.RespCode_RESP_CODE_INVALID, resp.GetStatus().GetCode())
	require.Contains(t, resp.GetStatus().GetMessage(), "email")
	require.Empty(t, resp.GetToken())
	rec = httptest.NewRecorder()
	resp = env.loginProto(t, &pb.LoginRequest{Username: protoStr("alice"), Password: protoStr("right-pass"), EmailCode: protoStr(sentCode)}, rec)
	require.Equal(t, pb.RespCode_RESP_CODE_SUCCESS, resp.GetStatus().GetCode())
	require.NotEmpty(t, resp.GetToken())

	// 普通用户不受管理员 2FA 限制。
	rec = httptest.NewRecorder()
	resp = env.loginProto(t, &pb.LoginRequest{Username: protoStr("bob"), Password: protoStr("right-pass")}, rec)
	require.Equal(t, pb.RespCode_RESP_CODE_SUCCESS, resp.GetStatus().GetCode())
	require.NotEmpty(t, resp.GetToken())
}

func TestRegisterAndVerificationSwitches(t *testing.T) {
	// 开通首管理员验证码开关但未配置 SMTP 时给出清晰错误。
	env := newAuthTestEnv(t, func(cfg *conf.Config) {
		cfg.App.RequireEmailCodeForFirstAdmin = true
	}, models.RuntimeConfig{})
	_, body := env.postJSON("/register", `{"username":"root","password":"pass1234","email":"root@example.com"}`)
	require.NotEqualValues(t, 200, body["code"])
	require.Contains(t, body["msg"], "email service is not configured")

	// 首次注册状态默认无需验证码。
	defaultEnv := newAuthTestEnv(t, nil, models.RuntimeConfig{})
	statusBody := defaultEnv.registerStatus(t)
	require.Equal(t, false, statusBody["code_required"])
	require.Equal(t, false, statusBody["initialized"])
	require.Equal(t, true, statusBody["first_run"])
	require.Equal(t, true, statusBody["register_enabled"])
	require.Equal(t, "init_admin", statusBody["mode"])
	require.Equal(t, false, statusBody["first_admin_code_required"])
	require.Equal(t, false, statusBody["smtp_configured"])
	// 首次管理员默认无需验证码。
	_, body = defaultEnv.postJSON("/register", `{"username":"root","password":"pass1234","email":"root@example.com"}`)
	require.EqualValues(t, 200, body["code"], body)
	var root models.User
	require.NoError(t, defaultEnv.db.Where("user_name = ?", "root").First(&root).Error)
	require.Equal(t, defs.UserRole_Admin, root.Role)
	require.Equal(t, defs.RoleSuperAdmin, root.RoleKey)

	// 开启首管理员验证码开关并配置 SMTP 后需发送并校验验证码。
	original := sendVerificationCode
	t.Cleanup(func() { sendVerificationCode = original })
	var sentCode string
	sendVerificationCode = func(_ context.Context, _ models.SmtpConfig, _ string, code string) error {
		sentCode = code
		return nil
	}
	rt := models.RuntimeConfig{
		Smtp:     &models.SmtpConfig{Host: "smtp.example.com", Port: 465, FromAddress: "bot@example.com", UseTLS: true},
		Security: &models.SecuritySettings{TwoFactorEnabled: false, KeyRotationDays: 90, LoginFailureLimit: 5, LoginLockMinutes: 15},
	}
	env.instance.SetRuntimeConfig(rt)
	statusBody = env.registerStatus(t)
	require.Equal(t, true, statusBody["code_required"])
	require.Equal(t, true, statusBody["first_admin_code_required"])
	require.Equal(t, true, statusBody["smtp_configured"])
	_, body = env.postJSON("/register", `{"username":"root","password":"pass1234","email":"root@example.com"}`)
	require.NotEqualValues(t, 200, body["code"])
	require.Contains(t, body["msg"], "email_code")
	_, body = env.postJSON("/send-email-code", `{"email":"root@example.com","purpose":"register"}`)
	require.EqualValues(t, 200, body["code"], body)
	require.Regexp(t, `^\d{6}$`, sentCode)
	_, body = env.postJSON("/register", `{"username":"root","password":"pass1234","email":"root@example.com","email_code":"`+sentCode+`"}`)
	require.EqualValues(t, 200, body["code"], body)
	var firstAdmin models.User
	require.NoError(t, env.db.Where("user_name = ?", "root").First(&firstAdmin).Error)
	require.Equal(t, defs.UserRole_Admin, firstAdmin.Role)
	require.Equal(t, defs.RoleSuperAdmin, firstAdmin.RoleKey)

	// 普通注册：关闭注册邮箱验证码后无需验证码，且发送验证码接口返回明确错误。
	disabled := false
	rt.Smtp.RegisterEmailCodeEnabled = &disabled
	env.instance.SetRuntimeConfig(rt)
	statusBody = env.registerStatus(t)
	require.Equal(t, true, statusBody["initialized"])
	require.Equal(t, "register_user", statusBody["mode"])
	require.Equal(t, false, statusBody["code_required"])
	_, body = env.postJSON("/send-email-code", `{"email":"newuser@example.com"}`)
	require.NotEqualValues(t, 200, body["code"])
	require.Contains(t, body["msg"], "disabled")
	_, body = env.postJSON("/register", `{"username":"alice","password":"pass1234","email":"alice@example.com"}`)
	require.EqualValues(t, 200, body["code"], body)
	var alice models.User
	require.NoError(t, env.db.Where("user_name = ?", "alice").First(&alice).Error)
	require.Equal(t, defs.UserRole_Normal, alice.Role)
	require.Equal(t, defs.RoleUser, alice.RoleKey)

	// 验证码开关开启时普通注册必须校验验证码，确认密码需一致。
	enabled := true
	rt.Smtp.RegisterEmailCodeEnabled = &enabled
	env.instance.SetRuntimeConfig(rt)
	_, body = env.postJSON("/register", `{"username":"bob","password":"pass1234","email":"bob@example.com"}`)
	require.NotEqualValues(t, 200, body["code"])
	require.Contains(t, body["msg"], "email_code")
	_, body = env.postJSON("/register", `{"username":"bob","password":"pass1234","email":"bob@example.com","confirmPassword":"pass4321"}`)
	require.NotEqualValues(t, 200, body["code"])
	require.Contains(t, body["msg"], "do not match")
	_, body = env.postJSON("/register", `{"username":"bob","password":"short1","email":"bob@example.com"}`)
	require.NotEqualValues(t, 200, body["code"])
	require.Contains(t, body["msg"], "password")
	_, body = env.postJSON("/send-email-code", `{"email":"bob@example.com","purpose":"register"}`)
	require.EqualValues(t, 200, body["code"], body)
	_, body = env.postJSON("/register", `{"username":"bob","password":"pass1234","email":"bob@example.com","confirmPassword":"pass1234","email_code":"`+sentCode+`"}`)
	require.EqualValues(t, 200, body["code"], body)

	// 忘记密码占位接口校验邮箱格式并返回通用成功。
	_, body = env.postJSON("/forgot-password", `{"email":"bob@example.com"}`)
	require.EqualValues(t, 200, body["code"], body)
	_, body = env.postJSON("/forgot-password", `{"email":"not-an-email"}`)
	require.NotEqualValues(t, 200, body["code"])
	require.Contains(t, body["msg"], "invalid email")
}
