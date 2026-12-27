package dao

import (
	"context"
	"strings"

	"github.com/VaalaCat/frp-panel/defs"
	"github.com/VaalaCat/frp-panel/models"
	"github.com/VaalaCat/frp-panel/services/app"
	"gorm.io/gorm"
)

type AdminQuery interface {
	// GetRolePermissions 按角色读取菜单与按钮权限；角色或权限表缺失时回退默认种子。
	GetRolePermissions(ctx context.Context, roleID int64, roleKey, legacyRole string) (menuCodes, buttonCodes []string, role models.Role, err error)
	ListAdminRoles(ctx context.Context, keyword, status string, page, pageSize int) ([]models.Role, int64, error)
	ListAdminMenus(ctx context.Context, keyword, typ, status string, page, pageSize int) ([]models.Menu, int64, error)
	RoleMemberCount(ctx context.Context, roleKey string) (int64, error)
	RolePermissionCounts(ctx context.Context, roleKey string) (menuCount, buttonCount int64, err error)
}

type AdminMutation interface {
	SaveRoleMenuPermissions(ctx context.Context, roleKey string, codes []string) error
	SaveRoleButtonPermissions(ctx context.Context, roleKey string, codes []string) error
}

type adminQuery struct{ *queryImpl }
type adminMutation struct{ *mutationImpl }

func newAdminQuery(base *queryImpl) AdminQuery          { return &adminQuery{base} }
func newAdminMutation(base *mutationImpl) AdminMutation { return &adminMutation{base} }

func fallbackRole(roleKey, legacyRole string) ([]string, []string, models.Role) {
	effective := defs.RoleKeyForUser(roleKey, legacyRole)
	name := defs.RoleNameFor(effective)
	menus, buttons := defs.DefaultPermissionsForRole(roleKey, legacyRole)
	return menus, buttons, models.Role{Key: effective, Name: name}
}

// GetRolePermissions 实时读取角色权限，保存后下一次请求立即生效。
func (q *adminQuery) GetRolePermissions(ctx context.Context, roleID int64, roleKey, legacyRole string) (menuCodes, buttonCodes []string, role models.Role, err error) {
	db := q.db().WithContext(ctx)
	effectiveKey := defs.RoleKeyForUser(roleKey, legacyRole)
	if !db.Migrator().HasTable(&models.Role{}) {
		menuCodes, buttonCodes, role = fallbackRole(roleKey, legacyRole)
		if role.Key == defs.RoleSuperAdmin || role.Key == "" {
			role.Key = effectiveKey
			role.Name = defs.RoleNameFor(effectiveKey)
		}
		return menuCodes, buttonCodes, role, nil
	}

	found := false
	if roleID > 0 {
		if e := db.First(&role, roleID).Error; e == nil {
			found = true
		} else if e != gorm.ErrRecordNotFound {
			return nil, nil, role, e
		}
	}
	if !found && effectiveKey != "" {
		if e := db.Where("`key` = ?", effectiveKey).First(&role).Error; e == nil {
			found = true
		} else if e != gorm.ErrRecordNotFound {
			return nil, nil, role, e
		}
	}
	if !found {
		menuCodes, buttonCodes, role = fallbackRole(roleKey, legacyRole)
		if !defs.IsSystemRoleKey(role.Key) && roleKey != "" && legacyRole == "" {
			// 未知自定义角色没有权限记录时默认无任何权限。
			return []string{}, []string{}, role, nil
		}
		return menuCodes, buttonCodes, role, nil
	}
	if role.Key == defs.RoleSuperAdmin {
		return defs.AllMenuPermissionCodes(), defs.AllButtonPermissionCodes(), role, nil
	}
	if !db.Migrator().HasTable(&models.RoleMenuPermission{}) || !db.Migrator().HasTable(&models.RoleButtonPermission{}) {
		menuCodes, buttonCodes = defs.DefaultPermissionsForRole(role.Key, legacyRole)
		return menuCodes, buttonCodes, role, nil
	}
	if err = db.Model(&models.RoleMenuPermission{}).Where("role_key = ?", role.Key).Pluck("menu_code", &menuCodes).Error; err != nil {
		return nil, nil, role, err
	}
	if err = db.Model(&models.RoleButtonPermission{}).Where("role_key = ?", role.Key).Pluck("permission_code", &buttonCodes).Error; err != nil {
		return nil, nil, role, err
	}
	if len(menuCodes) == 0 && len(buttonCodes) == 0 && defs.IsSystemRoleKey(role.Key) {
		menuCodes, buttonCodes = defs.DefaultPermissionsForRole(role.Key, legacyRole)
	}
	if menuCodes == nil {
		menuCodes = []string{}
	}
	if buttonCodes == nil {
		buttonCodes = []string{}
	}
	return menuCodes, buttonCodes, role, nil
}

func (q *adminQuery) ListAdminRoles(ctx context.Context, keyword, status string, page, pageSize int) ([]models.Role, int64, error) {
	db := q.db().WithContext(ctx).Model(&models.Role{})
	if keyword != "" {
		like := "%" + strings.TrimSpace(keyword) + "%"
		db = db.Where("name LIKE ? OR `key` LIKE ? OR description LIKE ?", like, like, like)
	}
	if status != "" && status != "all" {
		db = db.Where("status = ?", status)
	}
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if pageSize > 0 {
		if page < 1 {
			page = 1
		}
		db = db.Limit(pageSize).Offset((page - 1) * pageSize)
	}
	rows := make([]models.Role, 0)
	if err := db.Order("id ASC").Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

func (q *adminQuery) ListAdminMenus(ctx context.Context, keyword, typ, status string, page, pageSize int) ([]models.Menu, int64, error) {
	db := q.db().WithContext(ctx).Model(&models.Menu{})
	if keyword != "" {
		like := "%" + strings.TrimSpace(keyword) + "%"
		db = db.Where("name LIKE ? OR code LIKE ? OR path LIKE ?", like, like, like)
	}
	if typ != "" && typ != "all" {
		db = db.Where("type = ?", typ)
	}
	if status != "" && status != "all" {
		db = db.Where("status = ?", status)
	}
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if pageSize > 0 {
		if page < 1 {
			page = 1
		}
		db = db.Limit(pageSize).Offset((page - 1) * pageSize)
	}
	rows := make([]models.Menu, 0)
	if err := db.Order("sort ASC, id ASC").Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

func (q *adminQuery) RoleMemberCount(ctx context.Context, roleKey string) (int64, error) {
	db := q.db().WithContext(ctx).Model(&models.UserEntity{})
	var count int64
	switch roleKey {
	case defs.RoleSuperAdmin:
		err := db.Where("role_key = ? OR (role_key = ? AND role = ?)", roleKey, "", defs.UserRole_Admin).Count(&count).Error
		return count, err
	case defs.RoleUser:
		err := db.Where("role_key = ? OR (role_key = ? AND role = ?)", roleKey, "", defs.UserRole_Normal).Count(&count).Error
		return count, err
	default:
		err := db.Where("role_key = ?", roleKey).Count(&count).Error
		return count, err
	}
}

func (q *adminQuery) RolePermissionCounts(ctx context.Context, roleKey string) (menuCount, buttonCount int64, err error) {
	db := q.db().WithContext(ctx)
	if !db.Migrator().HasTable(&models.RoleMenuPermission{}) || !db.Migrator().HasTable(&models.RoleButtonPermission{}) {
		menus, buttons := defs.DefaultPermissionsForRole(roleKey, "")
		return int64(len(menus)), int64(len(buttons)), nil
	}
	if err = db.Model(&models.RoleMenuPermission{}).Where("role_key = ?", roleKey).Count(&menuCount).Error; err != nil {
		return 0, 0, err
	}
	if err = db.Model(&models.RoleButtonPermission{}).Where("role_key = ?", roleKey).Count(&buttonCount).Error; err != nil {
		return 0, 0, err
	}
	if roleKey == defs.RoleSuperAdmin {
		return int64(len(defs.AllMenuPermissionCodes())), int64(len(defs.AllButtonPermissionCodes())), nil
	}
	if menuCount == 0 && buttonCount == 0 && defs.IsSystemRoleKey(roleKey) {
		menus, buttons := defs.DefaultPermissionsForRole(roleKey, "")
		return int64(len(menus)), int64(len(buttons)), nil
	}
	return menuCount, buttonCount, nil
}

func bumpPermissionVersion(ctx *app.Context) {
	runtimeCfg := ctx.GetApp().GetRuntimeConfig()
	runtimeCfg.PermissionVersion++
	if err := NewMutation(ctx).SaveRuntimeConfig(ctx, runtimeCfg); err == nil {
		ctx.GetApp().SetRuntimeConfig(runtimeCfg)
	}
}

func replaceRoleMenuPermissions(tx *gorm.DB, roleKey string, codes []string) error {
	if err := tx.Where("role_key = ?", roleKey).Delete(&models.RoleMenuPermission{}).Error; err != nil {
		return err
	}
	if len(codes) == 0 {
		return nil
	}
	rows := make([]models.RoleMenuPermission, 0, len(codes))
	for _, code := range codes {
		rows = append(rows, models.RoleMenuPermission{RoleKey: roleKey, MenuCode: code})
	}
	return tx.Create(&rows).Error
}

func replaceRoleButtonPermissions(tx *gorm.DB, roleKey string, codes []string) error {
	if err := tx.Where("role_key = ?", roleKey).Delete(&models.RoleButtonPermission{}).Error; err != nil {
		return err
	}
	if len(codes) == 0 {
		return nil
	}
	rows := make([]models.RoleButtonPermission, 0, len(codes))
	for _, code := range codes {
		rows = append(rows, models.RoleButtonPermission{RoleKey: roleKey, PermissionCode: code})
	}
	return tx.Create(&rows).Error
}

func (m *adminMutation) SaveRoleMenuPermissions(ctx context.Context, roleKey string, codes []string) error {
	db := m.ctx.GetApp().GetDBManager().GetDefaultDB().WithContext(ctx)
	if err := db.Transaction(func(tx *gorm.DB) error {
		return replaceRoleMenuPermissions(tx, roleKey, codes)
	}); err != nil {
		return err
	}
	bumpPermissionVersion(m.ctx)
	return nil
}

func (m *adminMutation) SaveRoleButtonPermissions(ctx context.Context, roleKey string, codes []string) error {
	db := m.ctx.GetApp().GetDBManager().GetDefaultDB().WithContext(ctx)
	if err := db.Transaction(func(tx *gorm.DB) error {
		return replaceRoleButtonPermissions(tx, roleKey, codes)
	}); err != nil {
		return err
	}
	bumpPermissionVersion(m.ctx)
	return nil
}
