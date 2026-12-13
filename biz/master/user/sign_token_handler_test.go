package user

import (
	"context"
	"testing"

	"github.com/VaalaCat/frp-panel/defs"
	"github.com/VaalaCat/frp-panel/models"
	"github.com/VaalaCat/frp-panel/pb"
	"github.com/VaalaCat/frp-panel/services/app"
	"github.com/stretchr/testify/require"
)

func TestSignTokenRejectsWildcardForNormalUser(t *testing.T) {
	instance := app.NewApp()
	normal := &models.UserEntity{UserID: 2, Role: defs.UserRole_Normal, Status: 1}
	ctx := app.NewContext(context.WithValue(context.Background(), defs.UserInfoKey, normal), instance)
	strPtr := func(s string) *string { return &s }

	_, err := SignTokenHandler(ctx, &pb.SignTokenRequest{
		Permissions: []*pb.APIPermission{{Method: strPtr("*"), Path: strPtr("*")}},
	})
	require.Error(t, err)

	_, err = SignTokenHandler(ctx, &pb.SignTokenRequest{
		Permissions: []*pb.APIPermission{{Method: strPtr("POST"), Path: strPtr("/api/v2/frp/server/.*")}},
	})
	require.Error(t, err)

	resp, err := SignTokenHandler(ctx, &pb.SignTokenRequest{
		Permissions: []*pb.APIPermission{{Method: strPtr("POST"), Path: strPtr("/api/v2/agent/list")}},
	})
	require.NoError(t, err)
	require.NotEmpty(t, resp.GetToken())
}
