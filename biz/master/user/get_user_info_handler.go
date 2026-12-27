package user

import (
	"fmt"

	"github.com/VaalaCat/frp-panel/common"
	"github.com/VaalaCat/frp-panel/pb"
	"github.com/VaalaCat/frp-panel/services/app"
	"github.com/VaalaCat/frp-panel/services/dao"
	"github.com/samber/lo"
)

func GetUserInfoHandler(c *app.Context, _ *pb.GetUserInfoRequest) (*pb.GetUserInfoResponse, error) {
	userInfo := common.GetUserInfo(c)
	if userInfo == nil {
		return nil, &app.RespError{Code: pb.RespCode_RESP_CODE_UNAUTHORIZED, Message: "invalid authorization"}
	}
	roleKey := userInfo.GetRoleKey()
	menuCodes, buttonCodes, role, err := dao.NewQuery(c).GetRolePermissions(c.GetCtx(), 0, roleKey, userInfo.GetRole())
	if err != nil {
		return nil, err
	}
	roleName := role.Name
	if roleName == "" {
		roleName = roleKey
	}
	version := int64(c.GetApp().GetRuntimeConfig().PermissionVersion)
	if version < 1 {
		version = 1
	}
	return &pb.GetUserInfoResponse{
		Status: &pb.Status{Code: pb.RespCode_RESP_CODE_SUCCESS, Message: "ok"},
		UserInfo: &pb.User{
			UserID:   lo.ToPtr(int64(userInfo.GetUserID())),
			TenantID: lo.ToPtr(int64(userInfo.GetTenantID())),
			UserName: lo.ToPtr(userInfo.GetUserName()),
			Email:    lo.ToPtr(userInfo.GetEmail()),
			Status:   lo.ToPtr(fmt.Sprint(userInfo.GetStatus())),
			Role:     lo.ToPtr(userInfo.GetRole()),
			Token:    lo.ToPtr(userInfo.GetToken()),
		},
		RoleKey:           &roleKey,
		RoleName:          &roleName,
		MenuPermissions:   menuCodes,
		ButtonPermissions: buttonCodes,
		PermissionVersion: &version,
	}, nil
}
