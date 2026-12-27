package admin_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"unicode"

	"github.com/VaalaCat/frp-panel/defs"
	"github.com/VaalaCat/frp-panel/models"
	"github.com/VaalaCat/frp-panel/pb"
	"github.com/VaalaCat/frp-panel/utils"
	"github.com/stretchr/testify/require"
)

func hasStrongClasses(password string) bool {
	var upper, lower, digit, symbol bool
	for _, r := range password {
		switch {
		case unicode.IsUpper(r):
			upper = true
		case unicode.IsLower(r):
			lower = true
		case unicode.IsDigit(r):
			digit = true
		default:
			symbol = true
		}
	}
	return upper && lower && digit && symbol
}

func TestAdminUsersManagement(t *testing.T) {
	env := newAdminTestEnv(t)

	// 列表与筛选。
	httpCode, body := env.postJSON(t, env.token(1), "/api/v2/admin/users/list", `{"page":1,"pageSize":20}`)
	requireJSONSuccess(t, httpCode, body)
	require.GreaterOrEqual(t, numVal(t, body["total"]), int64(4))
	require.Len(t, body["users"].([]any), 4)
	httpCode, body = env.postJSON(t, env.token(1), "/api/v2/admin/users/list", `{"keyword":"bob","role":"user","status":"active"}`)
	requireJSONSuccess(t, httpCode, body)
	require.EqualValues(t, 1, numVal(t, body["total"]))
	userItem := body["users"].([]any)[0].(map[string]any)
	require.Equal(t, "bob", userItem["username"])
	require.Equal(t, "普通用户", userItem["roleName"])
	require.Equal(t, "active", userItem["status"])
	httpCode, body = env.postJSON(t, env.token(1), "/api/v2/admin/users/list", `{"status":"bogus"}`)
	requireJSONStatus(t, httpCode, body, http.StatusBadRequest, pb.RespCode_RESP_CODE_INVALID)

	// 新增用户：未填密码生成 14 位强密码并仅返回一次。
	httpCode, body = env.postJSON(t, env.token(1), "/api/v2/admin/users/create", `{"username":"alice","email":"alice@example.com","role":"ops_admin","status":"active"}`)
	requireJSONSuccess(t, httpCode, body)
	tempPassword := body["temporaryPassword"].(string)
	require.Len(t, tempPassword, 14)
	require.True(t, hasStrongClasses(tempPassword), tempPassword)
	createdUser := body["user"].(map[string]any)
	aliceID := createdUser["id"].(string)
	require.Equal(t, "ops_admin", createdUser["role"])
	require.Equal(t, "运维管理员", createdUser["roleName"])
	require.Equal(t, "active", createdUser["status"])
	var alice models.User
	require.NoError(t, env.db.Where("user_name = ?", "alice").First(&alice).Error)
	require.Equal(t, defs.UserRole_Admin, alice.Role)
	require.Equal(t, defs.RoleOpsAdmin, alice.RoleKey)
	require.True(t, utils.CheckPasswordHash(tempPassword, alice.Password))

	// 重复用户名/邮箱 409，弱密码 400，未知角色失败。
	httpCode, body = env.postJSON(t, env.token(1), "/api/v2/admin/users/create", `{"username":"alice","email":"alice2@example.com","role":"user"}`)
	requireJSONStatus(t, httpCode, body, http.StatusConflict, pb.RespCode_RESP_CODE_ALREADY_EXISTS)
	httpCode, body = env.postJSON(t, env.token(1), "/api/v2/admin/users/create", `{"username":"weak","email":"weak@example.com","role":"user","password":"short"}`)
	requireJSONStatus(t, httpCode, body, http.StatusBadRequest, pb.RespCode_RESP_CODE_INVALID)
	httpCode, body = env.postJSON(t, env.token(1), "/api/v2/admin/users/create", `{"username":"ghost","email":"ghost@example.com","role":"no_such_role"}`)
	require.Equal(t, http.StatusNotFound, httpCode)
	_, _ = jsonStatus(t, body)

	// 编辑用户：用户名、邮箱、角色、状态；最后一位超级管理员不可降级或禁用。
	httpCode, body = env.postJSON(t, env.token(1), "/api/v2/admin/users/update", fmt.Sprintf(`{"id":"%s","username":"alice2","email":"alice2@example.com","role":"domain_admin","status":"pending"}`, aliceID))
	requireJSONSuccess(t, httpCode, body)
	updated := body["user"].(map[string]any)
	require.Equal(t, "alice2", updated["username"])
	require.Equal(t, "domain_admin", updated["role"])
	require.Equal(t, "pending", updated["status"])
	httpCode, body = env.postJSON(t, env.token(2), "/api/v2/admin/users/toggle-status", `{"id":"1","status":"disabled"}`)
	requireJSONStatus(t, httpCode, body, http.StatusBadRequest, pb.RespCode_RESP_CODE_INVALID)
	httpCode, body = env.postJSON(t, env.token(2), "/api/v2/admin/users/update", `{"id":"1","role":"user"}`)
	requireJSONStatus(t, httpCode, body, http.StatusBadRequest, pb.RespCode_RESP_CODE_INVALID)
	// 当前登录用户不可删除自己。
	httpCode, body = env.postJSON(t, env.token(1), "/api/v2/admin/users/delete", `{"id":"1"}`)
	requireJSONStatus(t, httpCode, body, http.StatusBadRequest, pb.RespCode_RESP_CODE_INVALID)

	// 重置密码：随机 14 位；自定义需强密码且不可复用最近 3 次。
	httpCode, body = env.postJSON(t, env.token(1), "/api/v2/admin/users/reset-password", fmt.Sprintf(`{"id":"%s","passwordMode":"random"}`, aliceID))
	requireJSONSuccess(t, httpCode, body)
	randomPassword := body["temporaryPassword"].(string)
	require.Len(t, randomPassword, 14)
	require.True(t, hasStrongClasses(randomPassword))
	httpCode, body = env.postJSON(t, env.token(1), "/api/v2/admin/users/reset-password", fmt.Sprintf(`{"id":"%s","passwordMode":"custom","password":"NewPass123!"}`, aliceID))
	requireJSONSuccess(t, httpCode, body)
	require.Empty(t, body["temporaryPassword"])
	var aliceAfter models.User
	require.NoError(t, env.db.Where("user_name = ?", "alice2").First(&aliceAfter).Error)
	require.True(t, utils.CheckPasswordHash("NewPass123!", aliceAfter.Password))
	httpCode, body = env.postJSON(t, env.token(1), "/api/v2/admin/users/reset-password", fmt.Sprintf(`{"id":"%s","passwordMode":"custom","password":"NewPass123!"}`, aliceID))
	requireJSONStatus(t, httpCode, body, http.StatusBadRequest, pb.RespCode_RESP_CODE_INVALID)
	httpCode, body = env.postJSON(t, env.token(1), "/api/v2/admin/users/reset-password", fmt.Sprintf(`{"id":"%s","passwordMode":"custom","password":"weak"}`, aliceID))
	requireJSONStatus(t, httpCode, body, http.StatusBadRequest, pb.RespCode_RESP_CODE_INVALID)
	httpCode, body = env.postJSON(t, env.token(1), "/api/v2/admin/users/reset-password", fmt.Sprintf(`{"id":"%s","passwordMode":"bogus"}`, aliceID))
	requireJSONStatus(t, httpCode, body, http.StatusBadRequest, pb.RespCode_RESP_CODE_INVALID)

	// 状态切换与登录联动：禁用后不能登录，启用后可登录并写入 LastLoginAt。
	httpCode, body = env.postJSON(t, env.token(1), "/api/v2/admin/users/toggle-status", fmt.Sprintf(`{"id":"%s","status":"disabled"}`, aliceID))
	requireJSONSuccess(t, httpCode, body)
	require.Equal(t, "disabled", body["user"].(map[string]any)["status"])
	loginResp := &pb.LoginResponse{}
	require.Equal(t, http.StatusOK, env.postProto(t, "", "/api/v2/auth/login", &pb.LoginRequest{
		Username: protoStr("alice2"), Password: protoStr("NewPass123!"),
	}, loginResp))
	require.NotEqual(t, pb.RespCode_RESP_CODE_SUCCESS, loginResp.GetStatus().GetCode())
	httpCode, body = env.postJSON(t, env.token(1), "/api/v2/admin/users/toggle-status", fmt.Sprintf(`{"id":"%s","status":"active"}`, aliceID))
	requireJSONSuccess(t, httpCode, body)
	loginResp = &pb.LoginResponse{}
	require.Equal(t, http.StatusOK, env.postProto(t, "", "/api/v2/auth/login", &pb.LoginRequest{
		Username: protoStr("alice2"), Password: protoStr("NewPass123!"),
	}, loginResp))
	require.Equal(t, pb.RespCode_RESP_CODE_SUCCESS, loginResp.GetStatus().GetCode())
	require.NotEmpty(t, loginResp.GetToken())
	var loggedIn models.User
	require.NoError(t, env.db.Where("user_name = ?", "alice2").First(&loggedIn).Error)
	require.NotNil(t, loggedIn.LastLoginAt)

	// 导出用户 CSV。
	httpCode, body = env.postJSON(t, env.token(1), "/api/v2/admin/users/export", `{"keyword":"alice"}`)
	requireJSONSuccess(t, httpCode, body)
	require.Contains(t, body["filename"].(string), "users")
	require.True(t, strings.HasSuffix(body["filename"].(string), ".csv"))
	content := body["content"].(string)
	require.Contains(t, content, "用户名,邮箱,角色,状态,注册时间,最后登录")
	require.Contains(t, content, "alice2")
	require.Contains(t, content, "alice2@example.com")

	// 删除用户（软删除）并确认列表不再返回。
	httpCode, body = env.postJSON(t, env.token(1), "/api/v2/admin/users/delete", fmt.Sprintf(`{"id":"%s"}`, aliceID))
	requireJSONSuccess(t, httpCode, body)
	httpCode, body = env.postJSON(t, env.token(1), "/api/v2/admin/users/list", `{"keyword":"alice2"}`)
	requireJSONSuccess(t, httpCode, body)
	require.EqualValues(t, 0, numVal(t, body["total"]))

	// 第二个超级管理员可以被其他超级管理员降级，但不会误伤最后一位。
	httpCode, body = env.postJSON(t, env.token(1), "/api/v2/admin/users/create", `{"username":"root2","email":"root2@example.com","role":"super_admin"}`)
	requireJSONSuccess(t, httpCode, body)
	root2ID := body["user"].(map[string]any)["id"].(string)
	httpCode, body = env.postJSON(t, env.token(1), "/api/v2/admin/users/delete", fmt.Sprintf(`{"id":"%s"}`, root2ID))
	requireJSONSuccess(t, httpCode, body)
}

func protoStr(s string) *string { return &s }
