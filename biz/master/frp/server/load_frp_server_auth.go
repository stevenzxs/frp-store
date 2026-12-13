package server

import (
	"crypto/sha256"
	"errors"

	"github.com/VaalaCat/frp-panel/models"
	"github.com/VaalaCat/frp-panel/pb"
	"github.com/VaalaCat/frp-panel/services/app"
	"github.com/VaalaCat/frp-panel/services/dao"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"gorm.io/gorm"
)

// loadFRPServerAuth 同步网关属主凭据摘要；开启公开共享时附带普通用户连接器的代理授权白名单。
func loadFRPServerAuth(ctx *app.Context, server *models.FRPServer) (*pb.FRPServerAuth, error) {
	if server == nil {
		return &pb.FRPServerAuth{}, nil
	}
	owner, err := dao.NewQuery(ctx).GetUserByUserID(server.OwnerUserID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return &pb.FRPServerAuth{}, nil
	}
	if err != nil {
		return nil, status.Error(codes.Internal, "cannot load frp authentication")
	}
	if !owner.Valid() || owner.TenantID != server.TenantID || owner.UserName == "" || owner.Token == "" {
		return &pb.FRPServerAuth{}, nil
	}
	digest := sha256.Sum256([]byte(owner.Token))
	auth := &pb.FRPServerAuth{User: owner.UserName, TokenSha256: digest[:]}
	if server.Sharing.Data().Enabled {
		grants, err := dao.BuildFRPServerConnectorGrants(ctx.GetApp().GetDBManager().GetDefaultDB(), server.TenantID, server.FRPServerID, server.OwnerUserID)
		if err != nil {
			return nil, status.Error(codes.Internal, "cannot load shared connector grants")
		}
		auth.ConnectorGrants = grants
	}
	return auth, nil
}
