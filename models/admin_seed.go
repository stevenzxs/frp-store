package models

import (
	"fmt"

	"github.com/VaalaCat/frp-panel/defs"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func seedAdminData(db *gorm.DB) error {
	roles := make([]Role, 0, len(defs.AdminRoleSeeds))
	for _, r := range defs.AdminRoleSeeds {
		roles = append(roles, Role{
			Name:        r.Name,
			Key:         r.Key,
			Description: r.Description,
			Status:      r.Status,
			IsSystem:    true,
		})
	}
	if err := db.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "key"}}, DoNothing: true}).Create(&roles).Error; err != nil {
		return fmt.Errorf("seed roles: %w", err)
	}

	menus := make([]Menu, 0, len(defs.AdminDirectorySeeds)+33+36)
	for _, d := range defs.AdminDirectorySeeds {
		menus = append(menus, Menu{Name: d.Name, Code: d.Code, Type: d.Type, ParentCode: d.ParentCode, Path: d.Path, Icon: d.Icon, Sort: d.Sort, Status: defs.MenuStatusEnabled})
	}
	for _, g := range defs.AdminMenuGroups {
		parent := defs.AdminDirectoryCodeForGroup(g.Group)
		for _, item := range g.Items {
			menus = append(menus, Menu{Name: item.Name, Code: item.Code, Type: defs.MenuTypeMenu, ParentCode: parent, Path: item.Path, Icon: item.Icon, Sort: item.Sort, Status: defs.MenuStatusEnabled})
		}
	}
	for _, m := range defs.AdminButtonModules {
		for _, item := range m.Items {
			parent := defs.AdminButtonParentMenuCode(item.Code)
			if parent == item.Code {
				// system:setting:view 同时是菜单与按钮权限 code，避免自引用父节点。
				parent = defs.AdminDirectoryCodeForGroup("system")
			}
			menus = append(menus, Menu{Name: item.Name, Code: item.Code, Type: defs.MenuTypeButton, ParentCode: parent, Path: "", Icon: m.Icon, Sort: item.Sort, Status: defs.MenuStatusEnabled})
		}
	}
	if err := db.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "type"}, {Name: "code"}}, DoNothing: true}).CreateInBatches(&menus, 100).Error; err != nil {
		return fmt.Errorf("seed menus: %w", err)
	}

	var seededRoles []Role
	if err := db.Where("is_system = ?", true).Find(&seededRoles).Error; err != nil {
		return fmt.Errorf("load system roles: %w", err)
	}
	for _, role := range seededRoles {
		// 已存在权限记录的角色的配置以库中为准，避免重复启动覆盖管理员保存的值。
		var menuCount, buttonCount int64
		if err := db.Model(&RoleMenuPermission{}).Where("role_key = ?", role.Key).Count(&menuCount).Error; err != nil {
			return fmt.Errorf("count role %s menu permissions: %w", role.Key, err)
		}
		if err := db.Model(&RoleButtonPermission{}).Where("role_key = ?", role.Key).Count(&buttonCount).Error; err != nil {
			return fmt.Errorf("count role %s button permissions: %w", role.Key, err)
		}
		menuCodes, buttonCodes := defs.DefaultPermissionsForRole(role.Key, "")
		if menuCount == 0 && len(menuCodes) > 0 {
			rows := make([]RoleMenuPermission, 0, len(menuCodes))
			for _, code := range menuCodes {
				rows = append(rows, RoleMenuPermission{RoleKey: role.Key, MenuCode: code})
			}
			if err := db.Clauses(clause.OnConflict{DoNothing: true}).CreateInBatches(&rows, 100).Error; err != nil {
				return fmt.Errorf("seed role %s menu permissions: %w", role.Key, err)
			}
		}
		if buttonCount == 0 && len(buttonCodes) > 0 {
			rows := make([]RoleButtonPermission, 0, len(buttonCodes))
			for _, code := range buttonCodes {
				rows = append(rows, RoleButtonPermission{RoleKey: role.Key, PermissionCode: code})
			}
			if err := db.Clauses(clause.OnConflict{DoNothing: true}).CreateInBatches(&rows, 100).Error; err != nil {
				return fmt.Errorf("seed role %s button permissions: %w", role.Key, err)
			}
		}
	}

	if db.Migrator().HasTable(&UserEntity{}) {
		if err := db.Model(&UserEntity{}).Where("role_key = ? AND role = ?", "", defs.UserRole_Admin).Update("role_key", defs.RoleSuperAdmin).Error; err != nil {
			return fmt.Errorf("backfill admin role_key: %w", err)
		}
		if err := db.Model(&UserEntity{}).Where("role_key = ? AND role = ?", "", defs.UserRole_Normal).Update("role_key", defs.RoleUser).Error; err != nil {
			return fmt.Errorf("backfill user role_key: %w", err)
		}
	}
	return nil
}

// SeedAdminData 供测试与首次初始化幂等地写入管理后台角色、菜单和默认权限。
func SeedAdminData(db *gorm.DB) error {
	return seedAdminData(db)
}

func menuParentCodeForGroup(group string) string {
	return defs.AdminDirectoryCodeForGroup(group)
}
