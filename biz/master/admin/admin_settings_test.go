package admin_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	adminHandler "github.com/VaalaCat/frp-panel/biz/master/admin"
	"github.com/VaalaCat/frp-panel/conf"
	"github.com/VaalaCat/frp-panel/defs"
	"github.com/VaalaCat/frp-panel/models"
	"github.com/VaalaCat/frp-panel/pb"
	"github.com/VaalaCat/frp-panel/utils"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"
)

func TestAdminSettingsPermissionsAndRotation(t *testing.T) {
	env := newAdminTestEnv(t)
	adminToken := env.token(1)

	// 默认设置值。
	httpCode, body := env.postJSON(t, adminToken, "/api/v2/admin/settings/get", "{}")
	requireJSONSuccess(t, httpCode, body)
	general := body["general"].(map[string]any)
	require.Equal(t, "light", general["defaultTheme"])
	require.Equal(t, true, general["showFooter"])
	require.Equal(t, false, general["watermark"])
	email := body["email"].(map[string]any)
	require.Equal(t, "", email["smtpHost"])
	require.EqualValues(t, 465, numVal(t, email["smtpPort"]))
	require.Equal(t, "", email["authCode"])
	require.Equal(t, false, email["authCodeConfigured"])
	require.Equal(t, "ssl_tls", email["encryption"])
	require.Equal(t, true, email["registerEmailCodeEnabled"])
	security := body["security"].(map[string]any)
	require.Equal(t, false, security["twoFactorEnabled"])
	require.EqualValues(t, 0, numVal(t, security["lastKeyRotatedAt"]))
	require.EqualValues(t, 90, numVal(t, security["keyRotationDays"]))
	require.EqualValues(t, 5, numVal(t, security["loginFailureLimit"]))
	require.EqualValues(t, 15, numVal(t, security["loginLockMinutes"]))

	// 启用 2FA 前必须配置 SMTP。
	httpCode, body = env.postJSON(t, adminToken, "/api/v2/admin/settings/update",
		`{"security":{"twoFactorEnabled":true,"keyRotationDays":90,"loginFailureLimit":5,"loginLockMinutes":15}}`)
	requireJSONStatus(t, httpCode, body, http.StatusBadRequest, pb.RespCode_RESP_CODE_INVALID)

	// 更新通用设置并通过平台信息接口公开。
	httpCode, body = env.postJSON(t, adminToken, "/api/v2/admin/settings/update",
		`{"general":{"defaultTheme":"dark","showFooter":false,"watermark":true}}`)
	requireJSONSuccess(t, httpCode, body)
	require.Equal(t, "dark", body["general"].(map[string]any)["defaultTheme"])
	require.Equal(t, false, body["general"].(map[string]any)["showFooter"])
	require.Equal(t, true, body["general"].(map[string]any)["watermark"])
	baseInfoReq := httptest.NewRequest(http.MethodGet, "/api/v2/platform/baseinfo", nil)
	baseInfoReq.Header.Set("Content-Type", "application/x-protobuf")
	baseInfoReq.Header.Set(defs.AuthorizationKey, "Bearer "+env.token(3))
	baseInfoRec := httptest.NewRecorder()
	env.router.ServeHTTP(baseInfoRec, baseInfoReq)
	require.Equal(t, http.StatusOK, baseInfoRec.Code)
	baseInfo := &pb.GetPlatformInfoResponse{}
	require.NoError(t, proto.Unmarshal(baseInfoRec.Body.Bytes(), baseInfo))
	require.Equal(t, "dark", baseInfo.GetDefaultTheme())
	require.False(t, baseInfo.GetShowFooter())
	require.True(t, baseInfo.GetPageWatermark())

	// 更新邮箱设置：授权码不回显，留空保持原授权码。
	httpCode, body = env.postJSON(t, adminToken, "/api/v2/admin/settings/update",
		`{"email":{"smtpHost":"smtp.example.com","smtpPort":587,"fromEmail":"bot@example.com","authCode":"secret-auth-code","encryption":"starttls","registerEmailCodeEnabled":false}}`)
	requireJSONSuccess(t, httpCode, body)
	email = body["email"].(map[string]any)
	require.Equal(t, "smtp.example.com", email["smtpHost"])
	require.EqualValues(t, 587, numVal(t, email["smtpPort"]))
	require.Equal(t, "", email["authCode"])
	require.Equal(t, true, email["authCodeConfigured"])
	require.Equal(t, "starttls", email["encryption"])
	require.Equal(t, false, email["registerEmailCodeEnabled"])
	require.Equal(t, "secret-auth-code", env.instance.GetRuntimeConfig().Smtp.Password)

	httpCode, body = env.postJSON(t, adminToken, "/api/v2/admin/settings/update",
		`{"email":{"smtpHost":"smtp.example.com","smtpPort":465,"fromEmail":"bot@example.com","authCode":"","encryption":"starttls","registerEmailCodeEnabled":false}}`)
	requireJSONSuccess(t, httpCode, body)
	require.Equal(t, true, body["email"].(map[string]any)["authCodeConfigured"])
	require.Equal(t, "secret-auth-code", env.instance.GetRuntimeConfig().Smtp.Password)
	require.Equal(t, "dark", body["general"].(map[string]any)["defaultTheme"])

	// 注册邮箱验证码开关影响 register-status。
	statusReq := httptest.NewRequest(http.MethodGet, "/api/v2/auth/register-status", strings.NewReader("{}"))
	statusReq.Header.Set("Content-Type", "application/json")
	statusRec := httptest.NewRecorder()
	env.router.ServeHTTP(statusRec, statusReq)
	require.Equal(t, http.StatusOK, statusRec.Code)
	var statusEnvelope struct {
		Code int            `json:"code"`
		Body map[string]any `json:"body"`
	}
	require.NoError(t, json.Unmarshal(statusRec.Body.Bytes(), &statusEnvelope))
	require.EqualValues(t, 200, statusEnvelope.Code)
	require.Equal(t, true, statusEnvelope.Body["initialized"])
	require.Equal(t, false, statusEnvelope.Body["first_run"])
	require.Equal(t, "register_user", statusEnvelope.Body["mode"])
	require.Equal(t, false, statusEnvelope.Body["code_required"])
	require.Equal(t, true, statusEnvelope.Body["register_enabled"])

	// 字段校验。
	for _, payload := range []string{
		`{"general":{"defaultTheme":"neon","showFooter":true,"watermark":false}}`,
		`{"email":{"smtpHost":"smtp.example.com","smtpPort":70000,"fromEmail":"bot@example.com","encryption":"ssl_tls"}}`,
		`{"email":{"smtpHost":"smtp.example.com","smtpPort":465,"fromEmail":"","encryption":"ssl_tls"}}`,
		`{"email":{"smtpHost":"smtp.example.com","smtpPort":465,"fromEmail":"bot@example.com","encryption":"bad"}}`,
		`{"security":{"twoFactorEnabled":false,"keyRotationDays":90,"loginFailureLimit":999,"loginLockMinutes":15}}`,
		`{"security":{"twoFactorEnabled":false,"keyRotationDays":90,"loginFailureLimit":5,"loginLockMinutes":2000}}`,
		`{"security":{"twoFactorEnabled":false,"keyRotationDays":-1,"loginFailureLimit":5,"loginLockMinutes":15}}`,
	} {
		httpCode, body = env.postJSON(t, adminToken, "/api/v2/admin/settings/update", payload)
		requireJSONStatus(t, httpCode, body, http.StatusBadRequest, pb.RespCode_RESP_CODE_INVALID)
	}

	// 配置 SMTP 后可启用 2FA，再关闭。
	httpCode, body = env.postJSON(t, adminToken, "/api/v2/admin/settings/update",
		`{"security":{"twoFactorEnabled":true,"keyRotationDays":90,"loginFailureLimit":5,"loginLockMinutes":15}}`)
	requireJSONSuccess(t, httpCode, body)
	require.Equal(t, true, body["security"].(map[string]any)["twoFactorEnabled"])
	httpCode, body = env.postJSON(t, adminToken, "/api/v2/admin/settings/update",
		`{"security":{"twoFactorEnabled":false,"keyRotationDays":90,"loginFailureLimit":5,"loginLockMinutes":15}}`)
	requireJSONSuccess(t, httpCode, body)
	require.Equal(t, false, body["security"].(map[string]any)["twoFactorEnabled"])

	// 测试邮件使用可替换发送函数。
	originalSender := adminHandler.TestEmailSender
	t.Cleanup(func() { adminHandler.TestEmailSender = originalSender })
	calls := 0
	var sentTo string
	var sentCfg models.SmtpConfig
	adminHandler.TestEmailSender = func(_ context.Context, cfg models.SmtpConfig, to string) error {
		calls++
		sentCfg = cfg
		sentTo = to
		return nil
	}
	httpCode, body = env.postJSON(t, adminToken, "/api/v2/admin/settings/test-email", `{"to":""}`)
	requireJSONSuccess(t, httpCode, body)
	require.Contains(t, body["message"].(string), "sent")
	require.Equal(t, 1, calls)
	require.Equal(t, "admin@example.com", sentTo)
	require.Equal(t, "smtp.example.com", sentCfg.Host)
	require.Equal(t, "secret-auth-code", sentCfg.Password)
	httpCode, body = env.postJSON(t, adminToken, "/api/v2/admin/settings/test-email", `{"to":"not-an-email"}`)
	requireJSONStatus(t, httpCode, body, http.StatusBadRequest, pb.RespCode_RESP_CODE_INVALID)

	// 按变更段校验按钮权限：仅有 update-general 的角色不能修改邮箱配置。
	custom := `{"name":"设置编辑","key":"setting_editor","description":"仅通用设置","status":"active"}`
	httpCode, body = env.postJSON(t, adminToken, "/api/v2/admin/roles/create", custom)
	requireJSONSuccess(t, httpCode, body)
	editorRoleID := body["role"].(map[string]any)["id"].(string)
	httpCode, body = env.postJSON(t, adminToken, "/api/v2/admin/roles/button-permissions/save",
		fmt.Sprintf(`{"roleId":"%s","codes":["system:setting:view","system:setting:update-general"]}`, editorRoleID))
	requireJSONSuccess(t, httpCode, body)
	httpCode, body = env.postJSON(t, adminToken, "/api/v2/admin/users/create",
		`{"username":"editor","email":"editor@example.com","role":"setting_editor","password":"EditorPass1!"}`)
	requireJSONSuccess(t, httpCode, body)
	editorID := int(numVal(t, body["user"].(map[string]any)["id"]))
	editorToken := conf.GetJWTWithAllPermission(env.cfg, editorID)
	// 通用设置变更允许。
	httpCode, body = env.postJSON(t, editorToken, "/api/v2/admin/settings/update",
		`{"general":{"defaultTheme":"system","showFooter":true,"watermark":false}}`)
	requireJSONSuccess(t, httpCode, body)
	// 邮箱变更被拒绝。
	httpCode, body = env.postJSON(t, editorToken, "/api/v2/admin/settings/update",
		`{"email":{"smtpHost":"smtp.new.com","smtpPort":465,"fromEmail":"new@example.com","authCode":"new-secret","encryption":"ssl_tls","registerEmailCodeEnabled":true}}`)
	requireJSONStatus(t, httpCode, body, http.StatusForbidden, pb.RespCode_RESP_CODE_FORBIDDEN)
	// 授予 update-email 后立即生效。
	httpCode, body = env.postJSON(t, adminToken, "/api/v2/admin/roles/button-permissions/save",
		fmt.Sprintf(`{"roleId":"%s","codes":["system:setting:view","system:setting:update-general","system:setting:update-email"]}`, editorRoleID))
	requireJSONSuccess(t, httpCode, body)
	httpCode, body = env.postJSON(t, editorToken, "/api/v2/admin/settings/update",
		`{"email":{"smtpHost":"smtp.new.com","smtpPort":465,"fromEmail":"new@example.com","authCode":"new-secret","encryption":"ssl_tls","registerEmailCodeEnabled":true}}`)
	requireJSONSuccess(t, httpCode, body)
	require.Equal(t, "smtp.new.com", body["email"].(map[string]any)["smtpHost"])
	require.Equal(t, "new-secret", env.instance.GetRuntimeConfig().Smtp.Password)

	// 清空 SMTP 后测试邮件返回明确错误。
	httpCode, body = env.postJSON(t, adminToken, "/api/v2/admin/settings/update",
		`{"email":{"smtpHost":"","smtpPort":465,"fromEmail":"","authCode":"","encryption":"ssl_tls","registerEmailCodeEnabled":true}}`)
	requireJSONSuccess(t, httpCode, body)
	require.Nil(t, env.instance.GetRuntimeConfig().Smtp)
	httpCode, body = env.postJSON(t, adminToken, "/api/v2/admin/settings/test-email", `{"to":"admin@example.com"}`)
	requireJSONStatus(t, httpCode, body, http.StatusBadRequest, pb.RespCode_RESP_CODE_INVALID)

	// 双协议：protobuf 读取设置。
	protoSettings := &pb.AdminSettingsResponse{}
	require.Equal(t, http.StatusOK, env.postProto(t, adminToken, "/api/v2/admin/settings/get", &pb.GetAdminSettingsRequest{}, protoSettings))
	require.Equal(t, pb.RespCode_RESP_CODE_SUCCESS, protoSettings.GetStatus().GetCode())
	require.Equal(t, "system", protoSettings.GetGeneral().GetDefaultTheme())

	// 双协议：自助改密 JSON 与 protobuf，且顶层 status 可被前端解析。
	httpCode, body = env.postJSON(t, env.token(3), "/api/v2/user/change-password", `{"currentPassword":"AdminPass123!","newPassword":"NewBobPass123!"}`)
	requireJSONSuccess(t, httpCode, body)
	var bob models.User
	require.NoError(t, env.db.Where("user_id = ?", 3).First(&bob).Error)
	require.True(t, utils.CheckPasswordHash("NewBobPass123!", bob.Password))
	changeResp := &pb.ChangePasswordResponse{}
	require.Equal(t, http.StatusOK, env.postProto(t, env.token(3), "/api/v2/user/change-password", &pb.ChangePasswordRequest{
		CurrentPassword: protoStr("NewBobPass123!"), NewPassword: protoStr("NewBobPass456!"),
	}, changeResp))
	require.Equal(t, pb.RespCode_RESP_CODE_SUCCESS, changeResp.GetStatus().GetCode())
	require.NoError(t, env.db.Where("user_id = ?", 3).First(&bob).Error)
	require.True(t, utils.CheckPasswordHash("NewBobPass456!", bob.Password))
	// 未认证 JSON 请求返回 401 + status.code=6。
	unauthReq := httptest.NewRequest(http.MethodPost, "/api/v2/user/change-password", strings.NewReader(`{}`))
	unauthReq.Header.Set("Content-Type", "application/json")
	unauthRec := httptest.NewRecorder()
	env.router.ServeHTTP(unauthRec, unauthReq)
	require.Equal(t, http.StatusUnauthorized, unauthRec.Code)
	var unauthBody map[string]any
	require.NoError(t, json.Unmarshal(unauthRec.Body.Bytes(), &unauthBody))
	code, _ := jsonStatus(t, unauthBody)
	require.Equal(t, int(pb.RespCode_RESP_CODE_UNAUTHORIZED), code)

	// 轮换密钥：新密钥仅返回一次，旧 token 立即失效，新登录 token 可用。
	httpCode, body = env.postJSON(t, adminToken, "/api/v2/admin/settings/rotate-key", "{}")
	requireJSONSuccess(t, httpCode, body)
	newKey := body["newKey"].(string)
	rotatedAt := numVal(t, body["rotatedAt"])
	require.Len(t, newKey, 64)
	require.Greater(t, rotatedAt, int64(0))
	runtimeCfg := env.instance.GetRuntimeConfig()
	require.NotEmpty(t, runtimeCfg.JWTSigningKey)
	require.NotEqual(t, newKey, runtimeCfg.JWTSigningKey, "only the key hash is persisted")
	require.GreaterOrEqual(t, runtimeCfg.JWTKeyVersion, int32(2))
	oldTokenReq := httptest.NewRequest(http.MethodPost, "/api/v2/admin/settings/get", strings.NewReader("{}"))
	oldTokenReq.Header.Set("Content-Type", "application/json")
	oldTokenReq.Header.Set(defs.AuthorizationKey, "Bearer "+adminToken)
	oldTokenRec := httptest.NewRecorder()
	env.router.ServeHTTP(oldTokenRec, oldTokenReq)
	require.Equal(t, http.StatusUnauthorized, oldTokenRec.Code, oldTokenRec.Body.String())
	loginResp := &pb.LoginResponse{}
	require.Equal(t, http.StatusOK, env.postProto(t, "", "/api/v2/auth/login", &pb.LoginRequest{
		Username: protoStr("admin"), Password: protoStr(testUserPassword),
	}, loginResp))
	require.Equal(t, pb.RespCode_RESP_CODE_SUCCESS, loginResp.GetStatus().GetCode())
	newToken := loginResp.GetToken()
	require.NotEmpty(t, newToken)
	httpCode, body = env.postJSON(t, newToken, "/api/v2/admin/settings/get", "{}")
	requireJSONSuccess(t, httpCode, body)
	require.EqualValues(t, rotatedAt, numVal(t, body["security"].(map[string]any)["lastKeyRotatedAt"]))
	require.NotContains(t, fmt.Sprint(body), newKey)
}
