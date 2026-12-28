package defs

import "strings"

// 管理后台角色标识、状态与权限目录常量。
const (
	RoleSuperAdmin  = "super_admin"
	RoleOpsAdmin    = "ops_admin"
	RoleDomainAdmin = "domain_admin"
	RoleAuditor     = "auditor"
	RoleUser        = "user"
	RoleGuest       = "guest"

	RoleStatusActive   = "active"
	RoleStatusDisabled = "disabled"

	MenuStatusEnabled  = "enabled"
	MenuStatusDisabled = "disabled"

	MenuTypeDirectory = "directory"
	MenuTypeMenu      = "menu"
	MenuTypeButton    = "button"

	// 特殊路由权限标记，由权限中间件或 handler 自行判断。
	AdminRuleAdmin          = "admin"
	AdminRuleOptions        = "options"
	AdminRuleSettingsUpdate = "settings-update"
	AdminRuleDeny           = "deny"
)

type AdminMenuPermission struct {
	Code       string
	Name       string
	Type       string
	ParentCode string
	Path       string
	Icon       string
	Sort       int32
}

type AdminMenuGroup struct {
	Group string
	Name  string
	Icon  string
	Order int32
	Items []AdminMenuPermission
}

type AdminButtonPermission struct {
	Code            string
	Name            string
	Sort            int32
	DefaultSelected bool
}

type AdminButtonModule struct {
	Key   string
	Name  string
	Icon  string
	Sort  int32
	Items []AdminButtonPermission
}

// AdminMenuGroups 是 7 个菜单分组共 33 项菜单权限，与前端 permissions.ts 保持一致。
var AdminMenuGroups = []AdminMenuGroup{
	{
		Group: "console", Name: "用户控制台", Icon: "layout-dashboard", Order: 1,
		Items: []AdminMenuPermission{
			{Code: "console:dashboard", Name: "仪表盘", Type: "menu", Path: "/console/dashboard", Icon: "layout-dashboard", Sort: 1},
			{Code: "console:tunnel:create", Name: "创建隧道", Type: "menu", Path: "/console/tunnels/create", Icon: "circle-plus", Sort: 2},
			{Code: "console:tunnel:list", Name: "管理隧道", Type: "menu", Path: "/console/tunnels", Icon: "waypoints", Sort: 3},
			{Code: "console:domain:list", Name: "域名管理", Type: "menu", Path: "/console/domains", Icon: "globe", Sort: 4},
			{Code: "console:node:list", Name: "节点状态", Type: "menu", Path: "/console/nodes", Icon: "server", Sort: 5},
			{Code: "console:download:list", Name: "软件下载", Type: "menu", Path: "/console/downloads", Icon: "download", Sort: 6},
		},
	},
	{
		Group: "ops", Name: "运维管理", Icon: "layout-dashboard", Order: 2,
		Items: []AdminMenuPermission{
			{Code: "admin:overview", Name: "概览", Type: "menu", Path: "/admin/overview", Icon: "layout-dashboard", Sort: 1},
			{Code: "admin:node:list", Name: "节点管理", Type: "menu", Path: "/admin/nodes", Icon: "server", Sort: 2},
			{Code: "admin:tunnel:list", Name: "隧道管理", Type: "menu", Path: "/admin/tunnels", Icon: "waypoints", Sort: 3},
			{Code: "admin:domain:list", Name: "域名管理", Type: "menu", Path: "/admin/domains", Icon: "globe", Sort: 4},
			{Code: "ops:agent:list", Name: "节点列表", Type: "menu", Path: "/agents", Icon: "server", Sort: 5},
			{Code: "admin:download:list", Name: "软件下载", Type: "menu", Path: "/admin/downloads", Icon: "download", Sort: 6},
		},
	},
	{
		Group: "system", Name: "系统管理", Icon: "settings", Order: 3,
		Items: []AdminMenuPermission{
			{Code: "system:user:list", Name: "用户管理", Type: "menu", Path: "/admin/system/users", Icon: "users", Sort: 1},
			{Code: "system:role:list", Name: "权限管理", Type: "menu", Path: "/admin/system/roles", Icon: "shield-check", Sort: 2},
			{Code: "system:menu:list", Name: "菜单管理", Type: "menu", Path: "/admin/system/menus", Icon: "menu", Sort: 3},
			{Code: "system:setting:view", Name: "系统设置", Type: "menu", Path: "/admin/settings", Icon: "settings", Sort: 4},
		},
	},
	{
		Group: "devops", Name: "运维", Icon: "terminal", Order: 4,
		Items: []AdminMenuPermission{
			{Code: "ops:debug:view", Name: "调试工具", Type: "menu", Path: "/debug", Icon: "terminal", Sort: 1},
			{Code: "ops:audit:view", Name: "审计日志", Type: "menu", Path: "/admin/ops/audit", Icon: "scroll-text", Sort: 2},
		},
	},
	{
		Group: "network", Name: "网络管理", Icon: "network", Order: 5,
		Items: []AdminMenuPermission{
			{Code: "network:service:list", Name: "服务管理", Type: "menu", Path: "/services", Icon: "boxes", Sort: 1},
			{Code: "network:service:detail", Name: "服务详情", Type: "menu", Path: "/services/detail", Icon: "boxes", Sort: 2},
			{Code: "network:service:create", Name: "创建服务", Type: "menu", Path: "/services/create", Icon: "circle-plus", Sort: 3},
			{Code: "network:gateway:list", Name: "公网入口", Type: "menu", Path: "/frp/servers", Icon: "door-open", Sort: 4},
			{Code: "network:gateway:create", Name: "创建网关", Type: "menu", Path: "/frp/servers/create", Icon: "circle-plus", Sort: 5},
			{Code: "network:gateway:detail", Name: "网关详情", Type: "menu", Path: "/frp/servers/detail", Icon: "door-open", Sort: 6},
			{Code: "network:connector:list", Name: "连接器", Type: "menu", Path: "/frp/clients", Icon: "plug", Sort: 7},
			{Code: "network:connector:detail", Name: "连接器详情", Type: "menu", Path: "/frp/clients/detail", Icon: "plug", Sort: 8},
			{Code: "network:wireguard:list", Name: "组网管理", Type: "menu", Path: "/wireguard", Icon: "network", Sort: 9},
		},
	},
	{
		Group: "application", Name: "应用", Icon: "cpu", Order: 6,
		Items: []AdminMenuPermission{
			{Code: "app:worker:list", Name: "Worker 管理", Type: "menu", Path: "/workers", Icon: "cpu", Sort: 1},
			{Code: "app:worker:create", Name: "创建 Worker", Type: "menu", Path: "/workers/create", Icon: "circle-plus", Sort: 2},
			{Code: "app:worker:publish", Name: "发布 Worker 服务", Type: "menu", Path: "/workers/publish", Icon: "send", Sort: 3},
		},
	},
	{
		Group: "account", Name: "用户中心", Icon: "user", Order: 7,
		Items: []AdminMenuPermission{
			{Code: "settings:account:view", Name: "账号设置", Type: "menu", Path: "/settings/account", Icon: "user", Sort: 1},
			{Code: "settings:appearance:view", Name: "外观设置", Type: "menu", Path: "/settings/appearance", Icon: "palette", Sort: 2},
			{Code: "settings:connection:view", Name: "连接偏好", Type: "menu", Path: "/settings/connection", Icon: "plug-zap", Sort: 3},
		},
	},
}

// AdminButtonModules 是 7 个功能模块共 36 项按钮权限，与前端 permissions.ts 保持一致。
var AdminButtonModules = []AdminButtonModule{
	{
		Key: "user", Name: "用户管理", Icon: "users", Sort: 1,
		Items: []AdminButtonPermission{
			{Code: "system:user:view", Name: "查看用户", Sort: 1, DefaultSelected: true},
			{Code: "system:user:create", Name: "新增用户", Sort: 2, DefaultSelected: true},
			{Code: "system:user:update", Name: "编辑用户", Sort: 3, DefaultSelected: true},
			{Code: "system:user:reset-password", Name: "修改密码", Sort: 4, DefaultSelected: true},
			{Code: "system:user:toggle-status", Name: "禁用/启用", Sort: 5, DefaultSelected: true},
			{Code: "system:user:export", Name: "导出用户", Sort: 6, DefaultSelected: true},
			{Code: "system:user:delete", Name: "删除用户", Sort: 7, DefaultSelected: false},
		},
	},
	{
		Key: "role", Name: "权限管理", Icon: "shield-check", Sort: 2,
		Items: []AdminButtonPermission{
			{Code: "system:role:view", Name: "查看角色", Sort: 1, DefaultSelected: true},
			{Code: "system:role:create", Name: "新增角色", Sort: 2, DefaultSelected: true},
			{Code: "system:role:update", Name: "编辑角色", Sort: 3, DefaultSelected: false},
			{Code: "system:role:assign-permission", Name: "配置权限", Sort: 4, DefaultSelected: true},
			{Code: "system:role:delete", Name: "删除角色", Sort: 5, DefaultSelected: false},
		},
	},
	{
		Key: "menu", Name: "菜单管理", Icon: "menu", Sort: 3,
		Items: []AdminButtonPermission{
			{Code: "system:menu:view", Name: "查看菜单", Sort: 1, DefaultSelected: true},
			{Code: "system:menu:create", Name: "新增菜单", Sort: 2, DefaultSelected: true},
			{Code: "system:menu:update", Name: "编辑菜单", Sort: 3, DefaultSelected: false},
			{Code: "system:menu:delete", Name: "删除菜单", Sort: 4, DefaultSelected: false},
		},
	},
	{
		Key: "node", Name: "节点管理", Icon: "server", Sort: 4,
		Items: []AdminButtonPermission{
			{Code: "admin:node:view", Name: "查看节点", Sort: 1, DefaultSelected: true},
			{Code: "admin:node:create", Name: "新增节点", Sort: 2, DefaultSelected: true},
			{Code: "admin:node:update", Name: "编辑节点", Sort: 3, DefaultSelected: true},
			{Code: "admin:node:toggle-status", Name: "禁用节点", Sort: 4, DefaultSelected: true},
			{Code: "admin:node:export", Name: "导出节点", Sort: 5, DefaultSelected: true},
			{Code: "admin:node:delete", Name: "删除节点", Sort: 6, DefaultSelected: false},
		},
	},
	{
		Key: "tunnel", Name: "隧道管理", Icon: "waypoints", Sort: 5,
		Items: []AdminButtonPermission{
			{Code: "admin:tunnel:view", Name: "查看隧道", Sort: 1, DefaultSelected: true},
			{Code: "admin:tunnel:copy-address", Name: "复制地址", Sort: 2, DefaultSelected: true},
			{Code: "admin:tunnel:toggle-status", Name: "禁用隧道", Sort: 3, DefaultSelected: true},
			{Code: "admin:tunnel:export", Name: "导出隧道", Sort: 4, DefaultSelected: true},
			{Code: "admin:tunnel:delete", Name: "删除隧道", Sort: 5, DefaultSelected: false},
		},
	},
	{
		Key: "domain", Name: "域名管理", Icon: "globe", Sort: 6,
		Items: []AdminButtonPermission{
			{Code: "admin:domain:view", Name: "查看域名", Sort: 1, DefaultSelected: true},
			{Code: "admin:domain:create", Name: "新增域名", Sort: 2, DefaultSelected: true},
			{Code: "admin:domain:recheck", Name: "重新检查", Sort: 3, DefaultSelected: true},
			{Code: "admin:domain:delete", Name: "删除域名", Sort: 4, DefaultSelected: false},
		},
	},
	{
		Key: "setting", Name: "系统设置", Icon: "settings", Sort: 7,
		Items: []AdminButtonPermission{
			{Code: "system:setting:view", Name: "查看设置", Sort: 1, DefaultSelected: true},
			{Code: "system:setting:update-general", Name: "保存通用设置", Sort: 2, DefaultSelected: true},
			{Code: "system:setting:update-email", Name: "更新邮箱", Sort: 3, DefaultSelected: true},
			{Code: "system:setting:test-email", Name: "测试邮件", Sort: 4, DefaultSelected: true},
			{Code: "system:setting:rotate-key", Name: "轮换密钥", Sort: 5, DefaultSelected: false},
		},
	},
}

// AdminRoleSeeds 定义 6 个系统角色。
var AdminRoleSeeds = []struct {
	Key         string
	Name        string
	Description string
	Status      string
}{
	{RoleSuperAdmin, "超级管理员", "拥有全部菜单与按钮权限，可管理系统设置与密钥", RoleStatusActive},
	{RoleOpsAdmin, "运维管理员", "管理节点、隧道、域名与用户，不含系统设置与密钥轮换", RoleStatusActive},
	{RoleDomainAdmin, "域名管理员", "管理域名及查看节点和隧道", RoleStatusActive},
	{RoleAuditor, "审计员", "只读查看概览、节点、隧道、域名及调试工具", RoleStatusActive},
	{RoleUser, "普通用户", "使用用户控制台管理自己的隧道与域名", RoleStatusActive},
	{RoleGuest, "访客", "仅可查看节点状态", RoleStatusDisabled},
}

// AdminDirectorySeeds 定义 7 个菜单目录节点。
var AdminDirectorySeeds = []AdminMenuPermission{
	{Code: "group:console", Name: "用户控制台", Type: MenuTypeDirectory, Path: "/console", Icon: "layout-dashboard", Sort: 1},
	{Code: "group:ops", Name: "运维管理", Type: MenuTypeDirectory, Path: "/admin", Icon: "layout-dashboard", Sort: 2},
	{Code: "group:system", Name: "系统管理", Type: MenuTypeDirectory, Path: "/admin/system", Icon: "settings", Sort: 3},
	{Code: "group:devops", Name: "运维", Type: MenuTypeDirectory, Path: "/admin/ops", Icon: "terminal", Sort: 4},
	{Code: "group:network", Name: "网络管理", Type: MenuTypeDirectory, Path: "/network", Icon: "network", Sort: 5},
	{Code: "group:application", Name: "应用", Type: MenuTypeDirectory, Path: "/applications", Icon: "cpu", Sort: 6},
	{Code: "group:account", Name: "用户中心", Type: MenuTypeDirectory, Path: "/settings", Icon: "user", Sort: 7},
}

// AdminDirectoryCodeForGroup 返回菜单分组对应的目录节点 code。
func AdminDirectoryCodeForGroup(group string) string {
	switch group {
	case "console", "ops", "system", "devops", "network", "application", "account":
		return "group:" + group
	default:
		return ""
	}
}

// AdminButtonParentMenuCode 返回按钮权限节点所属菜单的 code。
func AdminButtonParentMenuCode(buttonCode string) string {
	switch {
	case strings.HasPrefix(buttonCode, "system:user:"):
		return "system:user:list"
	case strings.HasPrefix(buttonCode, "system:role:"):
		return "system:role:list"
	case strings.HasPrefix(buttonCode, "system:menu:"):
		return "system:menu:list"
	case strings.HasPrefix(buttonCode, "system:setting:"):
		return "system:setting:view"
	case strings.HasPrefix(buttonCode, "admin:node:"):
		return "admin:node:list"
	case strings.HasPrefix(buttonCode, "admin:tunnel:"):
		return "admin:tunnel:list"
	case strings.HasPrefix(buttonCode, "admin:domain:"):
		return "admin:domain:list"
	default:
		return ""
	}
}

// AllMenuPermissionCodes 返回 33 个菜单权限 code。
func AllMenuPermissionCodes() []string {
	out := make([]string, 0, 33)
	for _, g := range AdminMenuGroups {
		for _, item := range g.Items {
			out = append(out, item.Code)
		}
	}
	return out
}

// AllButtonPermissionCodes 返回 36 个按钮权限 code。
func AllButtonPermissionCodes() []string {
	out := make([]string, 0, 36)
	for _, m := range AdminButtonModules {
		for _, item := range m.Items {
			out = append(out, item.Code)
		}
	}
	return out
}

// DefaultButtonCodesForOpsAdmin 返回运维管理员默认选中的 27 项按钮权限。
func DefaultButtonCodesForOpsAdmin() []string {
	out := make([]string, 0, 36)
	for _, m := range AdminButtonModules {
		for _, item := range m.Items {
			if item.DefaultSelected {
				out = append(out, item.Code)
			}
		}
	}
	return out
}

var defaultRolePermissions = map[string][2][]string{
	RoleSuperAdmin:  {AllMenuPermissionCodes(), AllButtonPermissionCodes()},
	RoleOpsAdmin:    {{"console:dashboard", "console:tunnel:list", "console:domain:list", "admin:overview", "admin:node:list", "admin:tunnel:list", "admin:domain:list", "system:user:list", "system:role:list"}, DefaultButtonCodesForOpsAdmin()},
	RoleDomainAdmin: {{"console:dashboard", "console:domain:list", "admin:overview", "admin:domain:list"}, {"system:user:view", "admin:node:view", "admin:tunnel:view", "admin:domain:view", "admin:domain:create", "admin:domain:recheck", "admin:domain:delete"}},
	RoleAuditor:     {{"admin:overview", "admin:node:list", "admin:tunnel:list", "admin:domain:list", "ops:debug:view"}, {"system:user:view", "system:role:view", "system:menu:view", "admin:node:view", "admin:tunnel:view", "admin:domain:view", "system:setting:view"}},
	RoleUser:        {{"console:dashboard", "console:tunnel:create", "console:tunnel:list", "console:domain:list", "console:node:list", "console:download:list", "settings:account:view"}, {}},
	RoleGuest:       {{"console:node:list"}, {}},
}

// DefaultPermissionsForRole 返回角色默认菜单与按钮权限；未知角色回退旧字段映射。
func DefaultPermissionsForRole(roleKey, legacyRole string) (menus, buttons []string) {
	if found, ok := defaultRolePermissions[roleKey]; ok {
		return append([]string(nil), found[0]...), append([]string(nil), found[1]...)
	}
	if legacyRole == UserRole_Admin {
		return append([]string(nil), defaultRolePermissions[RoleSuperAdmin][0]...), append([]string(nil), defaultRolePermissions[RoleSuperAdmin][1]...)
	}
	return append([]string(nil), defaultRolePermissions[RoleUser][0]...), append([]string(nil), defaultRolePermissions[RoleUser][1]...)
}

// RoleKeyForUser 解析用户角色标识；空值按旧 Role 字段回退。
func RoleKeyForUser(roleKey, legacyRole string) string {
	if roleKey != "" {
		return roleKey
	}
	if legacyRole == UserRole_Admin {
		return RoleSuperAdmin
	}
	return RoleUser
}

// IsAdminRoleKey 判断是否为内置管理员类角色。
func IsAdminRoleKey(roleKey string) bool {
	switch roleKey {
	case RoleSuperAdmin, RoleOpsAdmin, RoleDomainAdmin, RoleAuditor:
		return true
	default:
		return false
	}
}

// IsSystemRoleKey 判断是否为系统内置角色。
func IsSystemRoleKey(roleKey string) bool {
	_, ok := defaultRolePermissions[roleKey]
	return ok
}

// RoleNameFor 返回系统内置角色中文名，未知角色返回 roleKey。
func RoleNameFor(roleKey string) string {
	for _, role := range AdminRoleSeeds {
		if role.Key == roleKey {
			return role.Name
		}
	}
	return roleKey
}

// adminEndpointRules 描述管理后台路由需要的权限 code 或特殊规则。
var adminEndpointRules = map[string]string{
	"/api/v2/admin/permissions/catalog": AdminRuleAdmin,

	"/api/v2/admin/overview/get": "admin:overview",

	"/api/v2/admin/nodes/list":           "admin:node:view",
	"/api/v2/admin/nodes/create":         "admin:node:create",
	"/api/v2/admin/nodes/update":         "admin:node:update",
	"/api/v2/admin/nodes/check":          "admin:node:update",
	"/api/v2/admin/nodes/delete":         "admin:node:delete",
	"/api/v2/admin/nodes/export":         "admin:node:export",
	"/api/v2/admin/nodes/install":        "admin:node:create",
	"/api/v2/admin/nodes/install/status": "admin:node:view",
	"/api/v2/admin/nodes/gateway/ensure": "admin:node:update",

	"/api/v2/admin/downloads/get": "admin:download:list",

	"/api/v2/admin/tunnels/list":                   "admin:tunnel:view",
	"/api/v2/admin/tunnels/create":                 "admin:tunnel:view",
	"/api/v2/admin/tunnels/update":                 "admin:tunnel:toggle-status",
	"/api/v2/admin/tunnels/toggle":                 "admin:tunnel:toggle-status",
	"/api/v2/admin/tunnels/delete":                 "admin:tunnel:delete",
	"/api/v2/admin/tunnels/export":                 "admin:tunnel:export",
	"/api/v2/admin/tunnels/traffic-packages/grant": "admin:tunnel:toggle-status",

	"/api/v2/admin/domains/list":      "admin:domain:view",
	"/api/v2/admin/domains/create":    "admin:domain:create",
	"/api/v2/admin/domains/verify":    "admin:domain:recheck",
	"/api/v2/admin/domains/check-dns": "admin:domain:recheck",
	"/api/v2/admin/domains/delete":    "admin:domain:delete",
	"/api/v2/admin/domains/export":    "admin:domain:view",

	"/api/v2/admin/users/list":           "system:user:view",
	"/api/v2/admin/users/create":         "system:user:create",
	"/api/v2/admin/users/update":         "system:user:update",
	"/api/v2/admin/users/toggle-status":  "system:user:toggle-status",
	"/api/v2/admin/users/delete":         "system:user:delete",
	"/api/v2/admin/users/reset-password": "system:user:reset-password",
	"/api/v2/admin/users/export":         "system:user:export",

	"/api/v2/admin/roles/list":                     "system:role:view",
	"/api/v2/admin/roles/create":                   "system:role:create",
	"/api/v2/admin/roles/update":                   "system:role:update",
	"/api/v2/admin/roles/delete":                   "system:role:delete",
	"/api/v2/admin/roles/menu-permissions/get":     "system:role:view",
	"/api/v2/admin/roles/menu-permissions/save":    "system:role:assign-permission",
	"/api/v2/admin/roles/button-permissions/get":   "system:role:view",
	"/api/v2/admin/roles/button-permissions/save":  "system:role:assign-permission",
	"/api/v2/admin/roles/button-permissions/reset": "system:role:assign-permission",

	"/api/v2/admin/menus/list":   "system:menu:view",
	"/api/v2/admin/menus/create": "system:menu:create",
	"/api/v2/admin/menus/update": "system:menu:update",
	"/api/v2/admin/menus/delete": "system:menu:delete",

	"/api/v2/admin/settings/get":        "system:setting:view",
	"/api/v2/admin/settings/update":     AdminRuleSettingsUpdate,
	"/api/v2/admin/settings/test-email": "system:setting:test-email",
	"/api/v2/admin/settings/rotate-key": "system:setting:rotate-key",

	"/api/v2/admin/options/get": AdminRuleOptions,
}

// AdminPermissionRule 返回管理后台路径的权限规则：普通权限 code 或特殊标记。
func AdminPermissionRule(path string) string {
	if rule, ok := adminEndpointRules[path]; ok {
		return rule
	}
	if strings.HasPrefix(path, "/api/v2/admin/") {
		return AdminRuleDeny
	}
	return ""
}

// AdminPermissionForPath 返回路径需要的权限 code；特殊规则返回空字符串。
func AdminPermissionForPath(path string) string {
	rule := AdminPermissionRule(path)
	if rule == AdminRuleAdmin || rule == AdminRuleOptions || rule == AdminRuleSettingsUpdate || rule == AdminRuleDeny {
		return ""
	}
	return rule
}

// IsAdminEndpoint 判断路径是否属于管理后台接口。
func IsAdminEndpoint(path string) bool {
	_, ok := adminEndpointRules[path]
	return ok || strings.HasPrefix(path, "/api/v2/admin/")
}
