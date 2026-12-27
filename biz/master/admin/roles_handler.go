package admin

import (
	"errors"
	"regexp"
	"strings"

	"github.com/VaalaCat/frp-panel/defs"
	"github.com/VaalaCat/frp-panel/models"
	"github.com/VaalaCat/frp-panel/pb"
	"github.com/VaalaCat/frp-panel/services/app"
	"github.com/VaalaCat/frp-panel/services/dao"
	"gorm.io/gorm"
)

var roleKeyPattern = regexp.MustCompile(`^[a-z][a-z0-9_]{1,31}$`)

func loadRoleByID(ctx *app.Context, id int64) (*models.Role, error) {
	if id <= 0 {
		return nil, invalidErr("role_id is required")
	}
	var role models.Role
	if err := dbOf(ctx).First(&role, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, notFoundErr("role not found")
		}
		return nil, err
	}
	return &role, nil
}

func adminRoleItem(ctx *app.Context, role *models.Role) (*pb.AdminRoleItem, error) {
	if role == nil {
		return &pb.AdminRoleItem{}, nil
	}
	memberCount, err := dao.NewQuery(ctx).RoleMemberCount(ctx.GetCtx(), role.Key)
	if err != nil {
		return nil, err
	}
	menuCount, buttonCount, err := dao.NewQuery(ctx).RolePermissionCounts(ctx.GetCtx(), role.Key)
	if err != nil {
		return nil, err
	}
	return &pb.AdminRoleItem{
		Id:                    role.ID,
		Name:                  role.Name,
		Key:                   role.Key,
		Description:           role.Description,
		MemberCount:           memberCount,
		Status:                role.Status,
		CreatedAt:             ms(role.CreatedAt),
		MenuPermissionCount:   menuCount,
		ButtonPermissionCount: buttonCount,
	}, nil
}

func validRoleStatus(status string) bool {
	return status == defs.RoleStatusActive || status == defs.RoleStatusDisabled
}

// ListAdminRoles 分页查询角色并返回成员数与权限计数。
func ListAdminRoles(ctx *app.Context, req *pb.ListAdminRolesRequest) (*pb.ListAdminRolesResponse, error) {
	page, size := normalizePage(req.GetPage(), req.GetPageSize())
	roles, total, err := dao.NewQuery(ctx).ListAdminRoles(ctx.GetCtx(), req.GetKeyword(), req.GetStatus(), page, size)
	if err != nil {
		return nil, err
	}
	items := make([]*pb.AdminRoleItem, 0, len(roles))
	for i := range roles {
		item, err := adminRoleItem(ctx, &roles[i])
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return &pb.ListAdminRolesResponse{Status: okStatus(), Roles: items, Total: total}, nil
}

// CreateAdminRole 创建自定义角色，key 需满足格式并保持唯一。
func CreateAdminRole(ctx *app.Context, req *pb.CreateAdminRoleRequest) (*pb.CreateAdminRoleResponse, error) {
	name := strings.TrimSpace(req.GetName())
	key := strings.TrimSpace(req.GetKey())
	status := strings.TrimSpace(req.GetStatus())
	if name == "" {
		return nil, invalidErr("role name is required")
	}
	if !roleKeyPattern.MatchString(key) {
		return nil, invalidErr("role key must match ^[a-z][a-z0-9_]{1,31}$")
	}
	if status == "" {
		status = defs.RoleStatusActive
	}
	if !validRoleStatus(status) {
		return nil, invalidErr("invalid role status")
	}
	db := dbOf(ctx)
	var existing int64
	if err := db.Model(&models.Role{}).Where("`key` = ?", key).Count(&existing).Error; err != nil {
		return nil, err
	}
	if existing > 0 {
		return nil, conflictErr("role key already exists")
	}
	if err := db.Model(&models.Role{}).Where("name = ?", name).Count(&existing).Error; err != nil {
		return nil, err
	}
	if existing > 0 {
		return nil, conflictErr("role name already exists")
	}
	role := &models.Role{
		Name:        name,
		Key:         key,
		Description: strings.TrimSpace(req.GetDescription()),
		Status:      status,
		IsSystem:    false,
	}
	if err := db.Create(role).Error; err != nil {
		return nil, conflictErr("role key or name already exists")
	}
	item, err := adminRoleItem(ctx, role)
	if err != nil {
		return nil, err
	}
	return &pb.CreateAdminRoleResponse{Status: okStatus(), Role: item}, nil
}

// UpdateAdminRole 修改角色名称、描述与状态，不允许修改 key 或停用超级管理员。
func UpdateAdminRole(ctx *app.Context, req *pb.UpdateAdminRoleRequest) (*pb.UpdateAdminRoleResponse, error) {
	role, err := loadRoleByID(ctx, req.GetId())
	if err != nil {
		return nil, err
	}
	db := dbOf(ctx)
	updates := map[string]any{}
	if name := strings.TrimSpace(req.GetName()); name != "" && name != role.Name {
		var existing int64
		if err := db.Model(&models.Role{}).Where("name = ? AND id <> ?", name, role.ID).Count(&existing).Error; err != nil {
			return nil, err
		}
		if existing > 0 {
			return nil, conflictErr("role name already exists")
		}
		role.Name = name
		updates["name"] = name
	}
	// 描述允许清空，直接采用请求中的值。
	description := strings.TrimSpace(req.GetDescription())
	if description != role.Description {
		role.Description = description
		updates["description"] = description
	}
	if status := strings.TrimSpace(req.GetStatus()); status != "" {
		if !validRoleStatus(status) {
			return nil, invalidErr("invalid role status")
		}
		if role.Key == defs.RoleSuperAdmin && status == defs.RoleStatusDisabled {
			return nil, invalidErr("super_admin role cannot be disabled")
		}
		if status != role.Status {
			role.Status = status
			updates["status"] = status
		}
	}
	if len(updates) > 0 {
		if err := db.Model(&models.Role{}).Where("id = ?", role.ID).Updates(updates).Error; err != nil {
			return nil, conflictErr("role name already exists")
		}
	}
	item, err := adminRoleItem(ctx, role)
	if err != nil {
		return nil, err
	}
	return &pb.UpdateAdminRoleResponse{Status: okStatus(), Role: item}, nil
}

// DeleteAdminRole 删除自定义且无成员的角色，并清理权限记录。
func DeleteAdminRole(ctx *app.Context, req *pb.DeleteAdminRoleRequest) (*pb.DeleteAdminRoleResponse, error) {
	role, err := loadRoleByID(ctx, req.GetId())
	if err != nil {
		return nil, err
	}
	if role.IsSystem {
		return nil, forbiddenErr("system role cannot be deleted")
	}
	memberCount, err := dao.NewQuery(ctx).RoleMemberCount(ctx.GetCtx(), role.Key)
	if err != nil {
		return nil, err
	}
	if memberCount > 0 {
		return nil, conflictErr("role still has members")
	}
	db := dbOf(ctx)
	if err := db.Transaction(func(tx *gorm.DB) error {
		if tx.Migrator().HasTable(&models.RoleMenuPermission{}) {
			if err := tx.Where("role_key = ?", role.Key).Delete(&models.RoleMenuPermission{}).Error; err != nil {
				return err
			}
		}
		if tx.Migrator().HasTable(&models.RoleButtonPermission{}) {
			if err := tx.Where("role_key = ?", role.Key).Delete(&models.RoleButtonPermission{}).Error; err != nil {
				return err
			}
		}
		return tx.Delete(&models.Role{}, role.ID).Error
	}); err != nil {
		return nil, err
	}
	return &pb.DeleteAdminRoleResponse{Status: okStatus()}, nil
}

func validatePermissionCodes(codes []string, allowed map[string]bool, kind string) ([]string, error) {
	seen := map[string]bool{}
	out := make([]string, 0, len(codes))
	for _, raw := range codes {
		code := strings.TrimSpace(raw)
		if code == "" {
			continue
		}
		if !allowed[code] {
			return nil, invalidErr("invalid " + kind + " permission code: " + code)
		}
		if seen[code] {
			continue
		}
		seen[code] = true
		out = append(out, code)
	}
	return out, nil
}

func menuCodeSet() map[string]bool {
	set := map[string]bool{}
	for _, code := range defs.AllMenuPermissionCodes() {
		set[code] = true
	}
	return set
}

func buttonCodeSet() map[string]bool {
	set := map[string]bool{}
	for _, code := range defs.AllButtonPermissionCodes() {
		set[code] = true
	}
	return set
}

// GetRoleMenuPermissions 读取角色菜单权限。
func GetRoleMenuPermissions(ctx *app.Context, req *pb.GetRoleMenuPermissionsRequest) (*pb.RolePermissionsResponse, error) {
	role, err := loadRoleByID(ctx, req.GetRoleId())
	if err != nil {
		return nil, err
	}
	menuCodes, _, _, err := dao.NewQuery(ctx).GetRolePermissions(ctx.GetCtx(), role.ID, role.Key, "")
	if err != nil {
		return nil, err
	}
	item, err := adminRoleItem(ctx, role)
	if err != nil {
		return nil, err
	}
	memberCount, err := dao.NewQuery(ctx).RoleMemberCount(ctx.GetCtx(), role.Key)
	if err != nil {
		return nil, err
	}
	return &pb.RolePermissionsResponse{
		Status:              okStatus(),
		Role:                item,
		Codes:               menuCodes,
		MenuSelectedCount:   int64(len(menuCodes)),
		MemberCount:         memberCount,
		ButtonSelectedCount: item.GetButtonPermissionCount(),
	}, nil
}

// SaveRoleMenuPermissions 保存角色菜单权限，立即生效。
func SaveRoleMenuPermissions(ctx *app.Context, req *pb.SaveRoleMenuPermissionsRequest) (*pb.RolePermissionsResponse, error) {
	role, err := loadRoleByID(ctx, req.GetRoleId())
	if err != nil {
		return nil, err
	}
	if role.Key == defs.RoleSuperAdmin {
		return nil, forbiddenErr("super_admin permissions cannot be modified")
	}
	codes, err := validatePermissionCodes(req.GetCodes(), menuCodeSet(), "menu")
	if err != nil {
		return nil, err
	}
	if err := dao.NewMutation(ctx).SaveRoleMenuPermissions(ctx.GetCtx(), role.Key, codes); err != nil {
		return nil, err
	}
	item, err := adminRoleItem(ctx, role)
	if err != nil {
		return nil, err
	}
	return &pb.RolePermissionsResponse{
		Status:            okStatus(),
		Role:              item,
		Codes:             codes,
		MenuSelectedCount: int64(len(codes)),
		MemberCount:       item.GetMemberCount(),
	}, nil
}

// GetRoleButtonPermissions 读取角色按钮权限及菜单已选数量、成员数。
func GetRoleButtonPermissions(ctx *app.Context, req *pb.GetRoleButtonPermissionsRequest) (*pb.RolePermissionsResponse, error) {
	role, err := loadRoleByID(ctx, req.GetRoleId())
	if err != nil {
		return nil, err
	}
	menuCodes, buttonCodes, _, err := dao.NewQuery(ctx).GetRolePermissions(ctx.GetCtx(), role.ID, role.Key, "")
	if err != nil {
		return nil, err
	}
	item, err := adminRoleItem(ctx, role)
	if err != nil {
		return nil, err
	}
	memberCount, err := dao.NewQuery(ctx).RoleMemberCount(ctx.GetCtx(), role.Key)
	if err != nil {
		return nil, err
	}
	return &pb.RolePermissionsResponse{
		Status:              okStatus(),
		Role:                item,
		Codes:               buttonCodes,
		MenuSelectedCount:   int64(len(menuCodes)),
		MemberCount:         memberCount,
		ButtonSelectedCount: int64(len(buttonCodes)),
	}, nil
}

// SaveRoleButtonPermissions 保存角色按钮权限，立即生效。
func SaveRoleButtonPermissions(ctx *app.Context, req *pb.SaveRoleButtonPermissionsRequest) (*pb.RolePermissionsResponse, error) {
	role, err := loadRoleByID(ctx, req.GetRoleId())
	if err != nil {
		return nil, err
	}
	if role.Key == defs.RoleSuperAdmin {
		return nil, forbiddenErr("super_admin permissions cannot be modified")
	}
	codes, err := validatePermissionCodes(req.GetCodes(), buttonCodeSet(), "button")
	if err != nil {
		return nil, err
	}
	if err := dao.NewMutation(ctx).SaveRoleButtonPermissions(ctx.GetCtx(), role.Key, codes); err != nil {
		return nil, err
	}
	menuCodes, _, _, err := dao.NewQuery(ctx).GetRolePermissions(ctx.GetCtx(), role.ID, role.Key, "")
	if err != nil {
		return nil, err
	}
	item, err := adminRoleItem(ctx, role)
	if err != nil {
		return nil, err
	}
	return &pb.RolePermissionsResponse{
		Status:              okStatus(),
		Role:                item,
		Codes:               codes,
		MenuSelectedCount:   int64(len(menuCodes)),
		MemberCount:         item.GetMemberCount(),
		ButtonSelectedCount: int64(len(codes)),
	}, nil
}

// ResetRoleButtonPermissions 返回角色默认按钮权限集合，不修改已保存权限。
func ResetRoleButtonPermissions(ctx *app.Context, req *pb.ResetRoleButtonPermissionsRequest) (*pb.RolePermissionsResponse, error) {
	role, err := loadRoleByID(ctx, req.GetRoleId())
	if err != nil {
		return nil, err
	}
	if role.Key == defs.RoleSuperAdmin {
		return nil, forbiddenErr("super_admin permissions cannot be modified")
	}
	defaultCodes := []string{}
	if defs.IsSystemRoleKey(role.Key) {
		_, defaults := defs.DefaultPermissionsForRole(role.Key, "")
		defaultCodes = defaults
	}
	menuCodes, _, _, err := dao.NewQuery(ctx).GetRolePermissions(ctx.GetCtx(), role.ID, role.Key, "")
	if err != nil {
		return nil, err
	}
	item, err := adminRoleItem(ctx, role)
	if err != nil {
		return nil, err
	}
	return &pb.RolePermissionsResponse{
		Status:              okStatus(),
		Role:                item,
		Codes:               defaultCodes,
		MenuSelectedCount:   int64(len(menuCodes)),
		MemberCount:         item.GetMemberCount(),
		ButtonSelectedCount: int64(len(defaultCodes)),
	}, nil
}
