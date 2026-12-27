package admin_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/VaalaCat/frp-panel/biz/master"
	"github.com/VaalaCat/frp-panel/conf"
	"github.com/VaalaCat/frp-panel/defs"
	"github.com/VaalaCat/frp-panel/internal/testutil/frptest"
	"github.com/VaalaCat/frp-panel/models"
	"github.com/VaalaCat/frp-panel/pb"
	"github.com/VaalaCat/frp-panel/services/app"
	"github.com/VaalaCat/frp-panel/utils"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"
	"gorm.io/gorm"
)

const testUserPassword = "AdminPass123!"

type adminTestEnv struct {
	router   *gin.Engine
	instance app.Application
	db       *gorm.DB
	logDB    *gorm.DB
	tokens   map[int]string
	cfg      conf.Config
}

func newAdminTestEnv(t *testing.T) *adminTestEnv {
	t.Helper()
	stream := &frptest.NotificationStream{}
	ctx, _ := frptest.NewContext(t, stream)
	instance := ctx.GetApp()
	db := instance.GetDBManager().GetDefaultDB()
	require.NoError(t, db.AutoMigrate(
		&models.User{}, &models.SystemSetting{}, &models.EmailVerificationCode{},
		&models.Role{}, &models.Menu{}, &models.RoleMenuPermission{},
		&models.RoleButtonPermission{}, &models.UserPasswordHistory{},
	))
	require.NoError(t, models.SeedAdminData(db))

	cfg := conf.Config{}
	cfg.App.GlobalSecret = "admin-test-secret"
	cfg.App.CookieAge = 3600
	cfg.App.CookieName = "frpp-test-cookie"
	cfg.App.CookiePath = "/"
	cfg.App.EnableRegister = true
	instance.SetConfig(cfg)

	hashed, err := utils.HashPassword(testUserPassword)
	require.NoError(t, err)
	users := []models.UserEntity{
		{UserID: 1, TenantID: 1, UserName: "admin", Email: "admin@example.com", Password: hashed, Status: models.STATUS_NORMAL, Role: defs.UserRole_Admin, RoleKey: defs.RoleSuperAdmin},
		{UserID: 2, TenantID: 1, UserName: "ops", Email: "ops@example.com", Password: hashed, Status: models.STATUS_NORMAL, Role: defs.UserRole_Admin, RoleKey: defs.RoleOpsAdmin},
		{UserID: 3, TenantID: 1, UserName: "bob", Email: "bob@example.com", Password: hashed, Status: models.STATUS_NORMAL, Role: defs.UserRole_Normal, RoleKey: defs.RoleUser},
		{UserID: 4, TenantID: 1, UserName: "auditor", Email: "auditor@example.com", Password: hashed, Status: models.STATUS_NORMAL, Role: defs.UserRole_Admin, RoleKey: defs.RoleAuditor},
	}
	for i := range users {
		require.NoError(t, db.Create(&models.User{UserEntity: &users[i]}).Error)
	}
	tokens := map[int]string{}
	for _, uid := range []int{1, 2, 3, 4} {
		tokens[uid] = conf.GetJWTWithAllPermission(cfg, uid)
	}

	router := gin.New()
	master.ConfigureRouter(instance, router)
	return &adminTestEnv{
		router: router, instance: instance, db: db,
		logDB: instance.GetDBManager().GetLogDB(), tokens: tokens, cfg: cfg,
	}
}

func (e *adminTestEnv) token(userID int) string {
	return e.tokens[userID]
}

func (e *adminTestEnv) postJSON(t *testing.T, token, path, body string) (int, map[string]any) {
	t.Helper()
	if body == "" {
		body = "{}"
	}
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set(defs.AuthorizationKey, "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	e.router.ServeHTTP(rec, req)
	var result map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &result), rec.Body.String())
	return rec.Code, result
}

func (e *adminTestEnv) postProto(t *testing.T, token, path string, req, resp proto.Message) int {
	t.Helper()
	body, err := proto.Marshal(req)
	require.NoError(t, err)
	httpReq := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(body))
	httpReq.Header.Set("Content-Type", "application/x-protobuf")
	if token != "" {
		httpReq.Header.Set(defs.AuthorizationKey, "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	e.router.ServeHTTP(rec, httpReq)
	if rec.Code == http.StatusOK && resp != nil {
		require.NoError(t, proto.Unmarshal(rec.Body.Bytes(), resp), rec.Body.String())
	}
	return rec.Code
}

func jsonStatus(t *testing.T, body map[string]any) (int, string) {
	t.Helper()
	status, ok := body["status"].(map[string]any)
	require.True(t, ok, "missing status in %v", body)
	code, ok := status["code"].(float64)
	require.True(t, ok, "status code not numeric in %v", status)
	msg, _ := status["message"].(string)
	return int(code), msg
}

func numVal(t *testing.T, v any) int64 {
	t.Helper()
	switch value := v.(type) {
	case float64:
		return int64(value)
	case string:
		n, err := strconv.ParseInt(value, 10, 64)
		require.NoError(t, err, "not a number: %q", value)
		return n
	case int64:
		return value
	case int:
		return int64(value)
	case nil:
		return 0
	default:
		t.Fatalf("unsupported numeric value %T: %v", v, v)
		return 0
	}
}

func requireJSONSuccess(t *testing.T, httpCode int, body map[string]any) {
	t.Helper()
	require.Equal(t, http.StatusOK, httpCode, fmt.Sprint(body))
	code, msg := jsonStatus(t, body)
	require.Equal(t, int(pb.RespCode_RESP_CODE_SUCCESS), code, msg)
}

func requireJSONStatus(t *testing.T, httpCode int, body map[string]any, wantHTTP int, wantCode pb.RespCode) {
	t.Helper()
	require.Equal(t, wantHTTP, httpCode, fmt.Sprint(body))
	code, _ := jsonStatus(t, body)
	require.Equal(t, int(wantCode), code, fmt.Sprint(body))
}

func (e *adminTestEnv) roleID(t *testing.T, key string) int64 {
	t.Helper()
	var role models.Role
	require.NoError(t, e.db.Where("`key` = ?", key).First(&role).Error)
	return role.ID
}

func TestAdminPermissionCatalogAndRoles(t *testing.T) {
	env := newAdminTestEnv(t)

	// 权限目录：7 组 33 菜单 + 7 模块 36 按钮，ops_admin 默认选中 27 项按钮。
	httpCode, body := env.postJSON(t, env.token(1), "/api/v2/admin/permissions/catalog", "{}")
	requireJSONSuccess(t, httpCode, body)
	require.EqualValues(t, 33, numVal(t, body["menuTotal"]))
	require.EqualValues(t, 36, numVal(t, body["buttonTotal"]))
	groups := body["menuGroups"].([]any)
	require.Len(t, groups, 7)
	require.Equal(t, "console", groups[0].(map[string]any)["group"])
	require.Len(t, groups[0].(map[string]any)["items"].([]any), 6)
	modules := body["buttonModules"].([]any)
	require.Len(t, modules, 7)
	defaultSelected := 0
	for _, rawModule := range modules {
		for _, rawItem := range rawModule.(map[string]any)["items"].([]any) {
			item := rawItem.(map[string]any)
			if selected, _ := item["defaultSelected"].(bool); selected {
				defaultSelected++
			}
		}
	}
	require.Equal(t, 27, defaultSelected)

	// 角色列表：6 个系统角色，默认权限计数正确。
	httpCode, body = env.postJSON(t, env.token(1), "/api/v2/admin/roles/list", `{"page":1,"pageSize":20}`)
	requireJSONSuccess(t, httpCode, body)
	require.GreaterOrEqual(t, numVal(t, body["total"]), int64(6))
	rolesByKey := map[string]map[string]any{}
	for _, raw := range body["roles"].([]any) {
		item := raw.(map[string]any)
		rolesByKey[item["key"].(string)] = item
	}
	superAdmin := rolesByKey["super_admin"]
	require.NotNil(t, superAdmin)
	require.EqualValues(t, 33, numVal(t, superAdmin["menuPermissionCount"]))
	require.EqualValues(t, 36, numVal(t, superAdmin["buttonPermissionCount"]))
	opsAdmin := rolesByKey["ops_admin"]
	require.EqualValues(t, 9, numVal(t, opsAdmin["menuPermissionCount"]))
	require.EqualValues(t, 27, numVal(t, opsAdmin["buttonPermissionCount"]))
	require.Equal(t, "运维管理员", opsAdmin["name"])
	require.Equal(t, "disabled", rolesByKey["guest"]["status"])

	// 菜单与按钮权限读取。
	opsID := env.roleID(t, defs.RoleOpsAdmin)
	httpCode, body = env.postJSON(t, env.token(1), "/api/v2/admin/roles/menu-permissions/get", fmt.Sprintf(`{"roleId":"%d"}`, opsID))
	requireJSONSuccess(t, httpCode, body)
	require.Len(t, body["codes"].([]any), 9)
	require.EqualValues(t, 9, numVal(t, body["menuSelectedCount"]))
	httpCode, body = env.postJSON(t, env.token(1), "/api/v2/admin/roles/button-permissions/get", fmt.Sprintf(`{"roleId":"%d"}`, opsID))
	requireJSONSuccess(t, httpCode, body)
	require.Len(t, body["codes"].([]any), 27)
	require.EqualValues(t, 27, numVal(t, body["buttonSelectedCount"]))
	require.EqualValues(t, 9, numVal(t, body["menuSelectedCount"]))

	// 恢复默认只返回默认集合，不落库。
	httpCode, body = env.postJSON(t, env.token(1), "/api/v2/admin/roles/button-permissions/save", fmt.Sprintf(`{"roleId":"%d","codes":["system:user:view"]}`, opsID))
	requireJSONSuccess(t, httpCode, body)
	require.Len(t, body["codes"].([]any), 1)
	httpCode, body = env.postJSON(t, env.token(1), "/api/v2/admin/roles/button-permissions/reset", fmt.Sprintf(`{"roleId":"%d"}`, opsID))
	requireJSONSuccess(t, httpCode, body)
	require.Len(t, body["codes"].([]any), 27)
	httpCode, body = env.postJSON(t, env.token(1), "/api/v2/admin/roles/button-permissions/get", fmt.Sprintf(`{"roleId":"%d"}`, opsID))
	requireJSONSuccess(t, httpCode, body)
	require.Len(t, body["codes"].([]any), 1)

	// 保存菜单权限后立即影响 /user/get 与下一次鉴权。
	httpCode, body = env.postJSON(t, env.token(1), "/api/v2/admin/roles/menu-permissions/save", fmt.Sprintf(`{"roleId":"%d","codes":["admin:overview","admin:node:list","system:menu:list"]}`, opsID))
	requireJSONSuccess(t, httpCode, body)
	require.Len(t, body["codes"].([]any), 3)
	userInfo := &pb.GetUserInfoResponse{}
	require.Equal(t, http.StatusOK, env.postProto(t, env.token(2), "/api/v2/user/get", &pb.GetUserInfoRequest{}, userInfo))
	require.Equal(t, "ops_admin", userInfo.GetRoleKey())
	require.Equal(t, "运维管理员", userInfo.GetRoleName())
	require.ElementsMatch(t, []string{"admin:overview", "admin:node:list", "system:menu:list"}, userInfo.GetMenuPermissions())
	require.NotEmpty(t, userInfo.GetButtonPermissions())
	require.GreaterOrEqual(t, userInfo.GetPermissionVersion(), int64(1))

	// 超级管理员始终返回全部 33 菜单 / 36 按钮。
	adminInfo := &pb.GetUserInfoResponse{}
	require.Equal(t, http.StatusOK, env.postProto(t, env.token(1), "/api/v2/user/get", &pb.GetUserInfoRequest{}, adminInfo))
	require.Len(t, adminInfo.GetMenuPermissions(), 33)
	require.Len(t, adminInfo.GetButtonPermissions(), 36)

	// 无效权限 code 被拒绝；super_admin 权限不可修改。
	httpCode, body = env.postJSON(t, env.token(1), "/api/v2/admin/roles/menu-permissions/save", fmt.Sprintf(`{"roleId":"%d","codes":["not:exist:code"]}`, opsID))
	requireJSONStatus(t, httpCode, body, http.StatusBadRequest, pb.RespCode_RESP_CODE_INVALID)
	httpCode, body = env.postJSON(t, env.token(1), "/api/v2/admin/roles/menu-permissions/save", fmt.Sprintf(`{"roleId":"%d","codes":[]}`, env.roleID(t, defs.RoleSuperAdmin)))
	requireJSONStatus(t, httpCode, body, http.StatusForbidden, pb.RespCode_RESP_CODE_FORBIDDEN)

	// 普通用户访问管理接口一律 403。
	httpCode, body = env.postJSON(t, env.token(3), "/api/v2/admin/overview/get", `{"rangeDays":7}`)
	requireJSONStatus(t, httpCode, body, http.StatusForbidden, pb.RespCode_RESP_CODE_FORBIDDEN)
	// ops_admin 无删除角色按钮权限。
	httpCode, body = env.postJSON(t, env.token(2), "/api/v2/admin/roles/delete", fmt.Sprintf(`{"id":"%d"}`, opsID))
	requireJSONStatus(t, httpCode, body, http.StatusForbidden, pb.RespCode_RESP_CODE_FORBIDDEN)

	// 角色 CRUD 与格式校验。
	httpCode, body = env.postJSON(t, env.token(1), "/api/v2/admin/roles/create", `{"name":"测试角色","key":"Bad-Key","description":"x"}`)
	requireJSONStatus(t, httpCode, body, http.StatusBadRequest, pb.RespCode_RESP_CODE_INVALID)
	httpCode, body = env.postJSON(t, env.token(1), "/api/v2/admin/roles/create", `{"name":"测试角色","key":"custom_role","description":"自定义角色","status":"active"}`)
	requireJSONSuccess(t, httpCode, body)
	customRole := body["role"].(map[string]any)
	customID := customRole["id"].(string)
	require.Equal(t, "custom_role", customRole["key"])
	httpCode, body = env.postJSON(t, env.token(1), "/api/v2/admin/roles/create", `{"name":"另一个","key":"custom_role"}`)
	requireJSONStatus(t, httpCode, body, http.StatusConflict, pb.RespCode_RESP_CODE_ALREADY_EXISTS)
	httpCode, body = env.postJSON(t, env.token(1), "/api/v2/admin/roles/update", fmt.Sprintf(`{"id":"%s","name":"测试角色2","description":"更新","status":"disabled"}`, customID))
	requireJSONSuccess(t, httpCode, body)
	require.Equal(t, "测试角色2", body["role"].(map[string]any)["name"])
	require.Equal(t, "disabled", body["role"].(map[string]any)["status"])
	// 系统角色不可删除，super_admin 不可停用。
	httpCode, body = env.postJSON(t, env.token(1), "/api/v2/admin/roles/delete", fmt.Sprintf(`{"id":"%d"}`, env.roleID(t, defs.RoleUser)))
	requireJSONStatus(t, httpCode, body, http.StatusForbidden, pb.RespCode_RESP_CODE_FORBIDDEN)
	httpCode, body = env.postJSON(t, env.token(1), "/api/v2/admin/roles/update", fmt.Sprintf(`{"id":"%d","name":"超级管理员","description":"x","status":"disabled"}`, env.roleID(t, defs.RoleSuperAdmin)))
	requireJSONStatus(t, httpCode, body, http.StatusBadRequest, pb.RespCode_RESP_CODE_INVALID)
	// 自定义角色保存权限后可删除（无成员时）。
	httpCode, body = env.postJSON(t, env.token(1), "/api/v2/admin/roles/button-permissions/save", fmt.Sprintf(`{"roleId":"%s","codes":["admin:node:view"]}`, customID))
	requireJSONSuccess(t, httpCode, body)
	httpCode, body = env.postJSON(t, env.token(1), "/api/v2/admin/roles/delete", fmt.Sprintf(`{"id":"%s"}`, customID))
	requireJSONSuccess(t, httpCode, body)

	// 普通角色被显式授予管理菜单权限后可按对应权限访问（默认未授权时 403）。
	userRoleID := env.roleID(t, defs.RoleUser)
	httpCode, body = env.postJSON(t, env.token(1), "/api/v2/admin/roles/menu-permissions/save",
		fmt.Sprintf(`{"roleId":"%d","codes":["console:dashboard","admin:overview"]}`, userRoleID))
	requireJSONSuccess(t, httpCode, body)
	httpCode, body = env.postJSON(t, env.token(3), "/api/v2/admin/overview/get", `{"rangeDays":7}`)
	requireJSONSuccess(t, httpCode, body)
}

func TestAdminMenuManagement(t *testing.T) {
	env := newAdminTestEnv(t)

	// 种子菜单共 7 目录 + 33 菜单 + 36 按钮 = 76。
	httpCode, body := env.postJSON(t, env.token(1), "/api/v2/admin/menus/list", `{"page":1,"pageSize":20}`)
	requireJSONSuccess(t, httpCode, body)
	require.EqualValues(t, 76, numVal(t, body["total"]))
	require.Len(t, body["menus"].([]any), 20)
	httpCode, body = env.postJSON(t, env.token(1), "/api/v2/admin/menus/list", `{"type":"button","page":1,"pageSize":100}`)
	requireJSONSuccess(t, httpCode, body)
	require.EqualValues(t, 36, numVal(t, body["total"]))
	// 按钮节点 parent_code 指向所属菜单，菜单节点指向目录。
	buttonParent := map[string]string{}
	for _, raw := range body["menus"].([]any) {
		item := raw.(map[string]any)
		buttonParent[item["code"].(string)] = item["parentCode"].(string)
	}
	require.Equal(t, "system:user:list", buttonParent["system:user:create"])
	require.Equal(t, "admin:tunnel:list", buttonParent["admin:tunnel:view"])
	httpCode, body = env.postJSON(t, env.token(1), "/api/v2/admin/menus/list", `{"type":"menu","keyword":"用户管理","page":1,"pageSize":100}`)
	requireJSONSuccess(t, httpCode, body)
	require.EqualValues(t, 1, numVal(t, body["total"]))
	require.Equal(t, "group:system", body["menus"].([]any)[0].(map[string]any)["parentCode"])

	// 新增校验：按钮 code 必须三段式，parent 必须存在，code 唯一。
	httpCode, body = env.postJSON(t, env.token(1), "/api/v2/admin/menus/create", `{"name":"审批","code":"bad","type":"button","parentCode":"system:user:list","sort":9,"status":"enabled"}`)
	requireJSONStatus(t, httpCode, body, http.StatusBadRequest, pb.RespCode_RESP_CODE_INVALID)
	httpCode, body = env.postJSON(t, env.token(1), "/api/v2/admin/menus/create", `{"name":"审批","code":"system:user:approve","type":"button","parentCode":"missing:parent:code","sort":9,"status":"enabled"}`)
	requireJSONStatus(t, httpCode, body, http.StatusBadRequest, pb.RespCode_RESP_CODE_INVALID)
	httpCode, body = env.postJSON(t, env.token(1), "/api/v2/admin/menus/create", `{"name":"审批","code":"system:user:approve","type":"button","parentCode":"system:user:list","sort":9,"status":"enabled"}`)
	requireJSONSuccess(t, httpCode, body)
	createdID := body["menu"].(map[string]any)["id"].(string)
	httpCode, body = env.postJSON(t, env.token(1), "/api/v2/admin/menus/create", `{"name":"重复","code":"system:user:approve","type":"button","sort":9}`)
	requireJSONStatus(t, httpCode, body, http.StatusConflict, pb.RespCode_RESP_CODE_ALREADY_EXISTS)

	// 目录 type 不可修改；有子节点不可删除。
	systemDirID := int64(0)
	var dir models.Menu
	require.NoError(t, env.db.Where("code = ?", "group:system").First(&dir).Error)
	systemDirID = dir.ID
	httpCode, body = env.postJSON(t, env.token(1), "/api/v2/admin/menus/update", fmt.Sprintf(`{"id":"%d","name":"系统管理","code":"group:system","type":"menu","sort":3,"status":"enabled"}`, systemDirID))
	requireJSONStatus(t, httpCode, body, http.StatusBadRequest, pb.RespCode_RESP_CODE_INVALID)
	httpCode, body = env.postJSON(t, env.token(1), "/api/v2/admin/menus/delete", fmt.Sprintf(`{"id":"%d"}`, systemDirID))
	requireJSONStatus(t, httpCode, body, http.StatusBadRequest, pb.RespCode_RESP_CODE_INVALID)

	// 修改菜单 code 级联更新子节点 parent_code 与角色权限关联。
	httpCode, body = env.postJSON(t, env.token(1), "/api/v2/admin/menus/create", `{"name":"演示菜单","code":"system:demo:list","type":"menu","parentCode":"group:system","path":"/admin/system/demo","sort":9,"status":"enabled"}`)
	requireJSONSuccess(t, httpCode, body)
	demoID := body["menu"].(map[string]any)["id"].(string)
	httpCode, body = env.postJSON(t, env.token(1), "/api/v2/admin/menus/create", `{"name":"演示按钮","code":"system:demo:create","type":"button","parentCode":"system:demo:list","sort":1,"status":"enabled"}`)
	requireJSONSuccess(t, httpCode, body)
	require.NoError(t, env.db.Create(&models.RoleMenuPermission{RoleKey: defs.RoleAuditor, MenuCode: "system:demo:list"}).Error)
	httpCode, body = env.postJSON(t, env.token(1), "/api/v2/admin/menus/update", fmt.Sprintf(`{"id":"%s","name":"演示菜单2","code":"system:demo2:list","type":"menu","parentCode":"group:system","path":"/admin/system/demo2","sort":9,"status":"enabled"}`, demoID))
	requireJSONSuccess(t, httpCode, body)
	var child models.Menu
	require.NoError(t, env.db.Where("code = ?", "system:demo:create").First(&child).Error)
	require.Equal(t, "system:demo2:list", child.ParentCode)
	var permCount int64
	require.NoError(t, env.db.Model(&models.RoleMenuPermission{}).Where("role_key = ? AND menu_code = ?", defs.RoleAuditor, "system:demo2:list").Count(&permCount).Error)
	require.EqualValues(t, 1, permCount)

	// 删除有子节点的菜单被拒绝；删除叶子后清理权限关联。
	httpCode, body = env.postJSON(t, env.token(1), "/api/v2/admin/menus/delete", fmt.Sprintf(`{"id":"%s"}`, demoID))
	requireJSONStatus(t, httpCode, body, http.StatusBadRequest, pb.RespCode_RESP_CODE_INVALID)
	require.NoError(t, env.db.Create(&models.RoleButtonPermission{RoleKey: defs.RoleOpsAdmin, PermissionCode: "system:demo:create"}).Error)
	httpCode, body = env.postJSON(t, env.token(1), "/api/v2/admin/menus/delete", fmt.Sprintf(`{"id":"%d"}`, child.ID))
	requireJSONSuccess(t, httpCode, body)
	require.NoError(t, env.db.Model(&models.RoleButtonPermission{}).Where("role_key = ? AND permission_code = ?", defs.RoleOpsAdmin, "system:demo:create").Count(&permCount).Error)
	require.EqualValues(t, 0, permCount)
	// 清理新增的按钮节点。
	createdNum, err := strconv.ParseInt(createdID, 10, 64)
	require.NoError(t, err)
	var created models.Menu
	require.NoError(t, env.db.First(&created, createdNum).Error)
	httpCode, body = env.postJSON(t, env.token(1), "/api/v2/admin/menus/delete", fmt.Sprintf(`{"id":"%s"}`, createdID))
	requireJSONSuccess(t, httpCode, body)
}
