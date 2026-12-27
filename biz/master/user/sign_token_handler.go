package user

import (
	"fmt"
	"strings"
	"time"

	"github.com/VaalaCat/frp-panel/common"
	"github.com/VaalaCat/frp-panel/conf"
	"github.com/VaalaCat/frp-panel/defs"
	"github.com/VaalaCat/frp-panel/middleware"
	"github.com/VaalaCat/frp-panel/pb"
	"github.com/VaalaCat/frp-panel/services/app"
	"github.com/VaalaCat/frp-panel/utils"
	"github.com/VaalaCat/frp-panel/utils/logger"
	"github.com/samber/lo"
)

func SignTokenHandler(ctx *app.Context, req *pb.SignTokenRequest) (*pb.SignTokenResponse, error) {
	var (
		userInfo    = common.GetUserInfo(ctx)
		permissions = req.GetPermissions()
		expiresIn   = req.GetExpiresIn()
		cfg         = ctx.GetApp().GetConfig()
	)

	if !userInfo.IsAdmin() {
		for _, perm := range permissions {
			method, path := perm.GetMethod(), perm.GetPath()
			if method == "*" || path == "*" || middleware.IsRestrictedOpsPath(strings.TrimPrefix(path, "^")) {
				return nil, fmt.Errorf("normal users can only sign tokens for their own non-ops resources")
			}
		}
	}

	keyVersion := ctx.GetApp().GetRuntimeConfig().JWTKeyVersion
	if keyVersion < 1 {
		keyVersion = 1
	}
	secret := conf.ActiveJWTSecret(cfg, ctx.GetApp().GetRuntimeConfig().JWTSigningKey)
	token, err := utils.GetJwtTokenFromMap(secret,
		time.Now().Unix(),
		int64(expiresIn),
		map[string]interface{}{
			defs.UserIDKey:                   userInfo.GetUserID(),
			defs.TokenPayloadKey_Permissions: permissions,
			defs.TokenPayloadKey_KeyVersion:  keyVersion,
		})
	if err != nil {
		logger.Logger(ctx).WithError(err).Errorf("get jwt token failed, req: [%s]", req.String())
		return nil, err
	}

	logger.Logger(ctx).Infof("get jwt token success, req: [%s]", req.String())

	return &pb.SignTokenResponse{
		Token: lo.ToPtr(token),
		Status: &pb.Status{
			Code:    pb.RespCode_RESP_CODE_SUCCESS,
			Message: "ok",
		},
	}, nil
}
