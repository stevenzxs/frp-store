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

var buttonCodePattern = regexp.MustCompile(`^[a-z][a-z0-9_-]*:[a-z0-9_-]+:[a-z0-9_-]+$`)

func validMenuType(typ string) bool {
	return typ == defs.MenuTypeDirectory || typ == defs.MenuTypeMenu || typ == defs.MenuTypeButton
}

func validMenuStatus(status string) bool {
	return status == defs.MenuStatusEnabled || status == defs.MenuStatusDisabled
}

func menuItemFromModel(menu *models.Menu) *pb.AdminMenuItem {
	if menu == nil {
		return &pb.AdminMenuItem{}
	}
	return &pb.AdminMenuItem{
		Id:         menu.ID,
		Name:       menu.Name,
		Code:       menu.Code,
		Type:       menu.Type,
		ParentCode: menu.ParentCode,
		Path:       menu.Path,
		Icon:       menu.Icon,
		Sort:       menu.Sort,
		Status:     menu.Status,
		CreatedAt:  ms(menu.CreatedAt),
	}
}

func loadMenuByID(ctx *app.Context, id int64) (*models.Menu, error) {
	if id <= 0 {
		return nil, invalidErr("menu id is required")
	}
	var menu models.Menu
	if err := dbOf(ctx).First(&menu, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, notFoundErr("menu not found")
		}
		return nil, err
	}
	return &menu, nil
}

func validateMenuCode(code, typ string) error {
	if code == "" {
		return invalidErr("menu code is required")
	}
	if len(code) > 128 || strings.ContainsAny(code, " \t\r\n") {
		return invalidErr("invalid menu code")
	}
	if typ == defs.MenuTypeButton && !buttonCodePattern.MatchString(code) {
		return invalidErr("button code must match module:resource:action")
	}
	return nil
}

// validateMenuParent 校验上级节点存在且不会形成循环。
func validateMenuParent(db *gorm.DB, parentCode, selfCode string) error {
	if parentCode == "" {
		return nil
	}
	if parentCode == selfCode {
		return invalidErr("menu cannot be its own parent")
	}
	seen := map[string]bool{}
	current := parentCode
	for current != "" {
		if current == selfCode {
			return invalidErr("menu parent creates a cycle")
		}
		if seen[current] {
			return invalidErr("menu parent creates a cycle")
		}
		seen[current] = true
		var parent models.Menu
		if err := db.Where("code = ?", current).First(&parent).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return invalidErr("parent menu not found: " + current)
			}
			return err
		}
		current = parent.ParentCode
	}
	return nil
}

func isSystemDirectoryCode(code string) bool {
	for _, item := range defs.AdminDirectorySeeds {
		if item.Code == code {
			return true
		}
	}
	return false
}

// menuCodeConflicts 校验 code 唯一；仅允许 system:setting:view 同时存在于菜单与按钮。
func menuCodeConflicts(db *gorm.DB, code, typ string, excludeID int64) (bool, error) {
	query := db.Model(&models.Menu{}).Where("code = ?", code)
	if code == "system:setting:view" {
		query = query.Where("type = ?", typ)
	}
	if excludeID > 0 {
		query = query.Where("id <> ?", excludeID)
	}
	var count int64
	if err := query.Count(&count).Error; err != nil {
		return false, err
	}
	return count > 0, nil
}

// ListAdminMenus 分页返回平铺的菜单节点列表。
func ListAdminMenus(ctx *app.Context, req *pb.ListAdminMenusRequest) (*pb.ListAdminMenusResponse, error) {
	page, size := normalizePage(req.GetPage(), req.GetPageSize())
	reqType := strings.TrimSpace(req.GetType())
	if reqType != "" && reqType != "all" && !validMenuType(reqType) {
		return nil, invalidErr("invalid menu type")
	}
	reqStatus := strings.TrimSpace(req.GetStatus())
	if reqStatus != "" && reqStatus != "all" && !validMenuStatus(reqStatus) {
		return nil, invalidErr("invalid menu status")
	}
	menus, total, err := dao.NewQuery(ctx).ListAdminMenus(ctx.GetCtx(), req.GetKeyword(), reqType, reqStatus, page, size)
	if err != nil {
		return nil, err
	}
	items := make([]*pb.AdminMenuItem, 0, len(menus))
	for i := range menus {
		items = append(items, menuItemFromModel(&menus[i]))
	}
	return &pb.ListAdminMenusResponse{Status: okStatus(), Menus: items, Total: total}, nil
}

// CreateAdminMenu 新增目录/菜单/按钮节点。
func CreateAdminMenu(ctx *app.Context, req *pb.CreateAdminMenuRequest) (*pb.CreateAdminMenuResponse, error) {
	name := strings.TrimSpace(req.GetName())
	code := strings.TrimSpace(req.GetCode())
	typ := strings.TrimSpace(req.GetType())
	parentCode := strings.TrimSpace(req.GetParentCode())
	status := strings.TrimSpace(req.GetStatus())
	if name == "" {
		return nil, invalidErr("menu name is required")
	}
	if !validMenuType(typ) {
		return nil, invalidErr("invalid menu type")
	}
	if err := validateMenuCode(code, typ); err != nil {
		return nil, err
	}
	if status == "" {
		status = defs.MenuStatusEnabled
	}
	if !validMenuStatus(status) {
		return nil, invalidErr("invalid menu status")
	}
	db := dbOf(ctx)
	conflict, err := menuCodeConflicts(db, code, typ, 0)
	if err != nil {
		return nil, err
	}
	if conflict {
		return nil, conflictErr("menu code already exists")
	}
	if err := validateMenuParent(db, parentCode, code); err != nil {
		return nil, err
	}
	menu := &models.Menu{
		Name:       name,
		Code:       code,
		Type:       typ,
		ParentCode: parentCode,
		Path:       strings.TrimSpace(req.GetPath()),
		Icon:       strings.TrimSpace(req.GetIcon()),
		Sort:       req.GetSort(),
		Status:     status,
	}
	if err := db.Create(menu).Error; err != nil {
		return nil, conflictErr("menu code already exists")
	}
	return &pb.CreateAdminMenuResponse{Status: okStatus(), Menu: menuItemFromModel(menu)}, nil
}

// UpdateAdminMenu 修改菜单节点；修改 code 时级联子节点与权限关联。
func UpdateAdminMenu(ctx *app.Context, req *pb.UpdateAdminMenuRequest) (*pb.UpdateAdminMenuResponse, error) {
	menu, err := loadMenuByID(ctx, req.GetId())
	if err != nil {
		return nil, err
	}
	name := strings.TrimSpace(req.GetName())
	code := strings.TrimSpace(req.GetCode())
	typ := strings.TrimSpace(req.GetType())
	parentCode := strings.TrimSpace(req.GetParentCode())
	status := strings.TrimSpace(req.GetStatus())
	if name == "" {
		return nil, invalidErr("menu name is required")
	}
	if !validMenuType(typ) {
		return nil, invalidErr("invalid menu type")
	}
	if menu.Type == defs.MenuTypeDirectory && isSystemDirectoryCode(menu.Code) && typ != defs.MenuTypeDirectory {
		return nil, invalidErr("system directory type cannot be changed")
	}
	if err := validateMenuCode(code, typ); err != nil {
		return nil, err
	}
	if status == "" {
		status = menu.Status
	}
	if !validMenuStatus(status) {
		return nil, invalidErr("invalid menu status")
	}
	db := dbOf(ctx)
	if code != menu.Code {
		conflict, err := menuCodeConflicts(db, code, typ, menu.ID)
		if err != nil {
			return nil, err
		}
		if conflict {
			return nil, conflictErr("menu code already exists")
		}
	}
	if parentCode == menu.Code || parentCode == code {
		return nil, invalidErr("menu cannot be its own parent")
	}
	if parentCode != "" {
		if err := validateMenuParent(db, parentCode, menu.Code); err != nil {
			return nil, err
		}
		if code != menu.Code {
			if err := validateMenuParent(db, parentCode, code); err != nil {
				return nil, err
			}
		}
	}
	oldCode := menu.Code
	err = db.Transaction(func(tx *gorm.DB) error {
		updates := map[string]any{
			"name":        name,
			"code":        code,
			"type":        typ,
			"parent_code": parentCode,
			"path":        strings.TrimSpace(req.GetPath()),
			"icon":        strings.TrimSpace(req.GetIcon()),
			"sort":        req.GetSort(),
			"status":      status,
		}
		if err := tx.Model(&models.Menu{}).Where("id = ?", menu.ID).Updates(updates).Error; err != nil {
			return conflictErr("menu code already exists")
		}
		if oldCode != code {
			if err := tx.Model(&models.Menu{}).Where("parent_code = ?", oldCode).Update("parent_code", code).Error; err != nil {
				return err
			}
			if menu.Type != defs.MenuTypeButton && tx.Migrator().HasTable(&models.RoleMenuPermission{}) {
				if err := tx.Model(&models.RoleMenuPermission{}).Where("menu_code = ?", oldCode).Update("menu_code", code).Error; err != nil {
					return err
				}
			}
			if menu.Type == defs.MenuTypeButton && tx.Migrator().HasTable(&models.RoleButtonPermission{}) {
				if err := tx.Model(&models.RoleButtonPermission{}).Where("permission_code = ?", oldCode).Update("permission_code", code).Error; err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	updated, err := loadMenuByID(ctx, menu.ID)
	if err != nil {
		return nil, err
	}
	return &pb.UpdateAdminMenuResponse{Status: okStatus(), Menu: menuItemFromModel(updated)}, nil
}

// DeleteAdminMenu 删除无子节点的菜单节点并清理权限关联。
func DeleteAdminMenu(ctx *app.Context, req *pb.DeleteAdminMenuRequest) (*pb.DeleteAdminMenuResponse, error) {
	menu, err := loadMenuByID(ctx, req.GetId())
	if err != nil {
		return nil, err
	}
	db := dbOf(ctx)
	var children int64
	if err := db.Model(&models.Menu{}).Where("parent_code = ?", menu.Code).Count(&children).Error; err != nil {
		return nil, err
	}
	if children > 0 {
		return nil, invalidErr("menu has child nodes and cannot be deleted")
	}
	if err := db.Transaction(func(tx *gorm.DB) error {
		if menu.Type != defs.MenuTypeButton && tx.Migrator().HasTable(&models.RoleMenuPermission{}) {
			if err := tx.Where("menu_code = ?", menu.Code).Delete(&models.RoleMenuPermission{}).Error; err != nil {
				return err
			}
		}
		if menu.Type == defs.MenuTypeButton && tx.Migrator().HasTable(&models.RoleButtonPermission{}) {
			if err := tx.Where("permission_code = ?", menu.Code).Delete(&models.RoleButtonPermission{}).Error; err != nil {
				return err
			}
		}
		return tx.Delete(&models.Menu{}, menu.ID).Error
	}); err != nil {
		return nil, err
	}
	return &pb.DeleteAdminMenuResponse{Status: okStatus()}, nil
}
