package middleware

import (
	"slices"
	"strings"

	"github.com/VaalaCat/frp-panel/common"
	"github.com/VaalaCat/frp-panel/defs"
	"github.com/VaalaCat/frp-panel/models"
	"github.com/VaalaCat/frp-panel/pb"
	"github.com/VaalaCat/frp-panel/services/app"
	"github.com/VaalaCat/frp-panel/services/dao"
	"github.com/gin-gonic/gin"
)

var adminOptionsAllowedCodes = []string{
	"admin:overview",
	"admin:node:view",
	"admin:node:list",
	"admin:tunnel:view",
	"admin:tunnel:list",
	"admin:domain:view",
	"admin:domain:list",
	"system:user:view",
	"system:user:list",
	"system:role:view",
	"system:role:list",
}

var adminSettingAccessCodes = []string{
	"system:setting:view",
	"system:setting:update-general",
	"system:setting:update-email",
}

// elevateAdminScope 对已获授权但角色 key 为普通角色的用户，在本次请求内按管理员数据范围处理。
func elevateAdminScope(c *gin.Context, userInfo models.UserInfo) {
	entity, ok := userInfo.(*models.UserEntity)
	if !ok || entity == nil || entity.IsAdmin() {
		return
	}
	copied := *entity
	copied.Role = defs.UserRole_Admin
	c.Set(defs.UserInfoKey, &copied)
}

// AdminPermission 校验管理员类身份及路由对应的菜单/按钮权限，实时读取角色权限。
func AdminPermission(appInstance app.Application) func(*gin.Context) {
	return func(c *gin.Context) {
		userInfo := common.GetUserInfo(c)
		if userInfo == nil {
			common.ErrStatusResp(c, "invalid authorization", pb.RespCode_RESP_CODE_UNAUTHORIZED)
			c.Abort()
			return
		}
		roleKey := userInfo.GetRoleKey()
		isAdminClass := userInfo.IsAdmin() && roleKey != defs.RoleUser && roleKey != defs.RoleGuest

		path := c.Request.URL.Path
		if !defs.IsAdminEndpoint(path) {
			c.Next()
			return
		}
		rule := defs.AdminPermissionRule(path)
		if roleKey == defs.RoleSuperAdmin {
			c.Next()
			return
		}
		if rule == defs.AdminRuleDeny {
			common.ErrStatusResp(c, "permission denied", pb.RespCode_RESP_CODE_FORBIDDEN)
			c.Abort()
			return
		}
		if rule == defs.AdminRuleAdmin || strings.HasPrefix(path, "/api/v2/admin/permissions/") {
			if !isAdminClass {
				common.ErrStatusResp(c, "permission denied", pb.RespCode_RESP_CODE_FORBIDDEN)
				c.Abort()
				return
			}
			c.Next()
			return
		}

		appCtx := app.NewContext(c, appInstance)
		menuCodes, buttonCodes, _, err := dao.NewQuery(appCtx).GetRolePermissions(c, 0, roleKey, userInfo.GetRole())
		if err != nil {
			common.ErrStatusResp(c, err.Error(), pb.RespCode_RESP_CODE_UNSPECIFIED)
			c.Abort()
			return
		}
		hasCode := func(code string) bool {
			return slices.Contains(menuCodes, code) || slices.Contains(buttonCodes, code)
		}
		hasAnyCode := func(codes []string) bool {
			for _, code := range codes {
				if hasCode(code) {
					return true
				}
			}
			return false
		}
		if rule == defs.AdminRuleSettingsUpdate {
			if !hasAnyCode(adminSettingAccessCodes) {
				common.ErrStatusResp(c, "permission denied", pb.RespCode_RESP_CODE_FORBIDDEN)
				c.Abort()
				return
			}
			if !isAdminClass {
				elevateAdminScope(c, userInfo)
			}
			c.Next()
			return
		}
		if rule == defs.AdminRuleOptions {
			if hasAnyCode(adminOptionsAllowedCodes) {
				if !isAdminClass {
					elevateAdminScope(c, userInfo)
				}
				c.Next()
				return
			}
			common.ErrStatusResp(c, "permission denied", pb.RespCode_RESP_CODE_FORBIDDEN)
			c.Abort()
			return
		}
		if !hasCode(rule) {
			common.ErrStatusResp(c, "permission denied", pb.RespCode_RESP_CODE_FORBIDDEN)
			c.Abort()
			return
		}
		if !isAdminClass {
			elevateAdminScope(c, userInfo)
		}
		c.Next()
	}
}
