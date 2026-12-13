package auth

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/VaalaCat/frp-panel/conf"
	"github.com/VaalaCat/frp-panel/defs"
	"github.com/VaalaCat/frp-panel/models"
	"github.com/VaalaCat/frp-panel/services/app"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupRegisterRouter(t *testing.T, enableRegister bool, smtp *models.SmtpConfig) (*gorm.DB, *gin.Engine) {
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
	cfg.App.EnableRegister = enableRegister
	instance.SetConfig(cfg)
	if smtp != nil {
		instance.SetRuntimeConfig(models.RuntimeConfig{Smtp: smtp})
	}
	router := gin.New()
	router.POST("/register", app.Wrapper(instance, RegisterHandler))
	router.POST("/send-email-code", app.Wrapper(instance, SendEmailCodeHandler))
	router.GET("/register-status", app.Wrapper(instance, GetRegisterStatusHandler))
	return db, router
}

func TestGetRegisterStatus(t *testing.T) {
	db, router := setupRegisterRouter(t, true, nil)
	getStatus := func() (int, string) {
		req := httptest.NewRequest(http.MethodGet, "/register-status", strings.NewReader("{}"))
		req.Header.Set("Content-Type", "application/json")
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, req)
		return recorder.Code, recorder.Body.String()
	}
	code, body := getStatus()
	require.Equal(t, 200, code)
	require.Contains(t, body, `"code_required":false`)

	require.NoError(t, db.Create(&models.User{UserEntity: &models.UserEntity{
		UserName: "root", Password: "hashed", Email: "root@example.com", Role: defs.UserRole_Admin, Status: 1,
	}}).Error)
	_, body = getStatus()
	require.Contains(t, body, `"code_required":true`)
}

func postJSON(router *gin.Engine, path, body string) (int, string) {
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, req)
	return recorder.Code, recorder.Body.String()
}

func TestRegisterFirstAdminWithoutSMTP(t *testing.T) {
	db, router := setupRegisterRouter(t, false, nil)
	code, body := postJSON(router, "/register", `{"username":"root","password":"pass1234","email":"root@example.com"}`)
	require.Equal(t, 200, code)
	require.NotContains(t, body, `"code":400`, body)
	var user models.User
	require.NoError(t, db.Where(&models.User{UserEntity: &models.UserEntity{UserName: "root"}}).First(&user).Error)
	require.Equal(t, defs.UserRole_Admin, user.Role)
}

func TestRegisterNormalUserRequiresEmailCode(t *testing.T) {
	db, router := setupRegisterRouter(t, true, &models.SmtpConfig{
		Host: "smtp.example.com", Port: 465, FromAddress: "bot@example.com", UseTLS: true,
	})
	require.NoError(t, db.Create(&models.User{UserEntity: &models.UserEntity{
		UserName: "root", Password: "hashed", Email: "root@example.com", Role: defs.UserRole_Admin, Status: 1,
	}}).Error)
	original := sendVerificationCode
	t.Cleanup(func() { sendVerificationCode = original })
	var sentEmail, sentCode string
	sendVerificationCode = func(_ context.Context, _ models.SmtpConfig, to, code string) error {
		sentEmail, sentCode = to, code
		return nil
	}

	// 未提交验证码时拒绝注册普通用户。
	_, body := postJSON(router, "/register", `{"username":"alice","password":"pass1234","email":"alice@example.com"}`)
	require.Contains(t, body, "email_code")

	// 发送验证码，6 位数字。
	code, body := postJSON(router, "/send-email-code", `{"email":"alice@example.com"}`)
	require.Equal(t, 200, code)
	require.NotContains(t, body, `"code":400`, body)
	require.Equal(t, "alice@example.com", sentEmail)
	require.Regexp(t, `^\d{6}$`, sentCode)

	// 冷却期内重复发送被拒绝。
	_, body = postJSON(router, "/send-email-code", `{"email":"alice@example.com"}`)
	require.ErrorContains(t, errFromBody(t, body), "frequently")

	// 错误验证码拒绝注册；正确验证码注册成功且角色为 normal。
	_, body = postJSON(router, "/register", `{"username":"alice","password":"pass1234","email":"alice@example.com","email_code":"000000"}`)
	require.Error(t, errFromBody(t, body))
	registerBody := `{"username":"alice","password":"pass1234","email":"alice@example.com","email_code":"` + sentCode + `"}`
	_, body = postJSON(router, "/register", registerBody)
	require.Nil(t, errFromBody(t, body), body)

	// 验证码一次性使用，重放失败。
	_, body = postJSON(router, "/register", `{"username":"alice2","password":"pass1234","email":"alice2@example.com","email_code":"`+sentCode+`"}`)
	require.Error(t, errFromBody(t, body))

	var user models.User
	require.NoError(t, db.Where(&models.User{UserEntity: &models.UserEntity{UserName: "alice"}}).First(&user).Error)
	require.Equal(t, defs.UserRole_Normal, user.Role)
	var total int64
	require.NoError(t, db.Model(&models.User{}).Count(&total).Error)
	require.Equal(t, int64(2), total)
}

func errFromBody(t *testing.T, body string) error {
	t.Helper()
	var envelope struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	require.NoError(t, json.Unmarshal([]byte(body), &envelope))
	if envelope.Code >= 400 {
		return &testError{msg: envelope.Msg}
	}
	return nil
}

type testError struct{ msg string }

func (e *testError) Error() string { return e.msg }
