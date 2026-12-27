package admin

import (
	"slices"
	"strings"

	"github.com/VaalaCat/frp-panel/defs"
	"github.com/VaalaCat/frp-panel/models"
	"github.com/VaalaCat/frp-panel/pb"
	"github.com/VaalaCat/frp-panel/services/app"
	"github.com/VaalaCat/frp-panel/services/dao"
)

// GetAdminPermissionCatalog 返回 33 项菜单权限分组与 36 项按钮权限模块。
func GetAdminPermissionCatalog(_ *app.Context, _ *pb.GetAdminPermissionCatalogRequest) (*pb.GetAdminPermissionCatalogResponse, error) {
	groups := make([]*pb.MenuPermissionGroup, 0, len(defs.AdminMenuGroups))
	for _, group := range defs.AdminMenuGroups {
		parentCode := defs.AdminDirectoryCodeForGroup(group.Group)
		items := make([]*pb.MenuPermissionItem, 0, len(group.Items))
		for _, item := range group.Items {
			items = append(items, &pb.MenuPermissionItem{
				Code:       item.Code,
				Name:       item.Name,
				Type:       item.Type,
				ParentCode: parentCode,
				Path:       item.Path,
				Icon:       item.Icon,
				Sort:       item.Sort,
			})
		}
		groups = append(groups, &pb.MenuPermissionGroup{
			Group:      group.Group,
			GroupIcon:  group.Icon,
			GroupOrder: group.Order,
			Items:      items,
		})
	}
	modules := make([]*pb.ButtonPermissionModule, 0, len(defs.AdminButtonModules))
	for _, module := range defs.AdminButtonModules {
		items := make([]*pb.ButtonPermissionItem, 0, len(module.Items))
		for _, item := range module.Items {
			items = append(items, &pb.ButtonPermissionItem{
				Code:            item.Code,
				Name:            item.Name,
				Sort:            item.Sort,
				DefaultSelected: item.DefaultSelected,
			})
		}
		modules = append(modules, &pb.ButtonPermissionModule{
			Key:   module.Key,
			Name:  module.Name,
			Icon:  module.Icon,
			Sort:  module.Sort,
			Items: items,
		})
	}
	return &pb.GetAdminPermissionCatalogResponse{
		Status:        okStatus(),
		MenuGroups:    groups,
		ButtonModules: modules,
		MenuTotal:     int64(len(defs.AllMenuPermissionCodes())),
		ButtonTotal:   int64(len(defs.AllButtonPermissionCodes())),
	}, nil
}

// GetAdminOptions 返回管理后台弹窗使用的用户、节点、域名、角色下拉选项。
func GetAdminOptions(ctx *app.Context, _ *pb.GetAdminOptionsRequest) (*pb.GetAdminOptionsResponse, error) {
	db := dbOf(ctx)
	resp := &pb.GetAdminOptionsResponse{Status: okStatus()}

	var users []*models.UserEntity
	if err := db.Find(&users).Error; err != nil {
		return nil, err
	}
	for _, user := range users {
		resp.Users = append(resp.Users, &pb.AdminOptionUser{
			Id: int64(user.UserID), Username: user.UserName, Email: user.Email,
		})
	}

	var agents []models.Agent
	if err := db.Order("name ASC, agent_id ASC").Find(&agents).Error; err != nil {
		return nil, err
	}
	for i := range agents {
		resp.Nodes = append(resp.Nodes, &pb.AdminOptionNode{
			Id: agents[i].AgentID, Name: agents[i].Name, Code: nodeCodeOf(&agents[i]),
		})
	}

	var domains []models.UserDomain
	if err := db.Order("hostname ASC").Find(&domains).Error; err != nil {
		return nil, err
	}
	for i := range domains {
		resp.Domains = append(resp.Domains, &pb.AdminOptionDomain{
			Id: domains[i].DomainID, Hostname: domains[i].Hostname,
		})
	}

	if db.Migrator().HasTable(&models.Role{}) {
		var roles []models.Role
		if err := db.Order("id ASC").Find(&roles).Error; err != nil {
			return nil, err
		}
		for i := range roles {
			resp.Roles = append(resp.Roles, &pb.AdminOptionRole{
				Id: roles[i].ID, Key: roles[i].Key, Name: roles[i].Name,
			})
		}
	}
	if len(resp.Roles) == 0 {
		for i, seed := range defs.AdminRoleSeeds {
			resp.Roles = append(resp.Roles, &pb.AdminOptionRole{
				Id: int64(i + 1), Key: seed.Key, Name: seed.Name,
			})
		}
	}
	return resp, nil
}

// hasAdminPermission 判断当前登录管理员是否拥有指定菜单或按钮权限。
func hasAdminPermission(ctx *app.Context, code string) (bool, error) {
	userInfo := currentUser(ctx)
	if userInfo == nil {
		return false, forbiddenErr("permission denied")
	}
	if userInfo.GetRoleKey() == defs.RoleSuperAdmin {
		return true, nil
	}
	menuCodes, buttonCodes, _, err := dao.NewQuery(ctx).GetRolePermissions(ctx.GetCtx(), 0, userInfo.GetRoleKey(), userInfo.GetRole())
	if err != nil {
		return false, err
	}
	return slices.Contains(menuCodes, code) || slices.Contains(buttonCodes, code), nil
}

func requireAdminPermission(ctx *app.Context, code string) error {
	ok, err := hasAdminPermission(ctx, code)
	if err != nil {
		return err
	}
	if !ok {
		return forbiddenErr("permission denied: " + code)
	}
	return nil
}

func nodeCodeOf(agent *models.Agent) string {
	if agent == nil {
		return ""
	}
	if strings.TrimSpace(agent.NodeCode) != "" {
		return agent.NodeCode
	}
	if len(agent.AgentID) > 8 {
		return agent.AgentID[:8]
	}
	return agent.AgentID
}
