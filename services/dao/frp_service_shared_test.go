package dao

import (
	"context"
	"testing"

	"github.com/VaalaCat/frp-panel/defs"
	"github.com/VaalaCat/frp-panel/models"
	"github.com/VaalaCat/frp-panel/pb"
	"github.com/VaalaCat/frp-panel/services/app"
	"github.com/VaalaCat/frp-panel/services/frpconfig"
	v1 "github.com/fatedier/frp/pkg/config/v1"
	"github.com/stretchr/testify/require"
	"gorm.io/datatypes"
)

func setupSharedGateway(t *testing.T) (*app.Context, models.UserInfo, models.UserInfo) {
	t.Helper()
	ctx, admin := newFRPClientConfigTestContext(t)
	require.NoError(t, ctx.GetApp().GetDBManager().GetDefaultDB().AutoMigrate(&models.User{}))
	adminEntity := admin.(*models.UserEntity)
	adminEntity.Role = defs.UserRole_Admin
	adminEntity.UserName = "admin"
	adminEntity.Email = "admin@example.com"
	adminEntity.Status = 1
	adminEntity.Token = "admin-secret"
	require.NoError(t, ctx.GetApp().GetDBManager().GetDefaultDB().Create(&models.User{UserEntity: adminEntity}).Error)
	member := &models.UserEntity{UserID: 2, TenantID: 1, UserName: "bob", Email: "bob@example.com", Role: defs.UserRole_Normal, Status: 1}
	require.NoError(t, ctx.GetApp().GetDBManager().GetDefaultDB().Create(&models.User{UserEntity: member}).Error)
	// 管理员创建并绑定 Agent 的共享网关。
	require.NoError(t, NewMutation(ctx).CreateFRPServer(admin, &models.FRPServer{
		FRPServerID: "shared-gw", Name: "edge", ConnectURLs: []string{"tcp://edge.test:7000"},
		AgentID: ptrTestString("a1"), PlatformAuth: true, ConfigMode: models.FRPConfigModeStructured,
		ConfigFormat: pb.FRPConfigFormat_FRP_CONFIG_FORMAT_JSON, DesiredState: pb.FRPDesiredState_FRP_DESIRED_STATE_RUNNING,
		ServerConfig: datatypes.NewJSONType(v1.ServerConfig{BindPort: 7000}),
		Sharing:      datatypes.NewJSONType(models.FRPServerSharing{Enabled: true, PortRangeStart: 30000, PortRangeEnd: 30010}),
	}))
	memberCtx := app.NewContext(context.WithValue(ctx.GetCtx(), defs.UserInfoKey, member), ctx.GetApp())
	require.NoError(t, NewMutation(memberCtx).CreateAgent(member, &models.Agent{AgentID: "a-bob", Name: "bob-pc", Secret: "bob-secret"}))
	return memberCtx, member, admin
}

func ptrTestString(s string) *string { return &s }

func TestSharedServiceClientPoolingAndLockdown(t *testing.T) {
	memberCtx, member, _ := setupSharedGateway(t)
	placement := FRPServicePlacement{AgentID: "a-bob", FRPServerID: "shared-gw"}

	first, err := NewMutation(memberCtx).CreateFRPService(member, placement, serviceTestSource("web-one", "tcp", 30001), "")
	require.NoError(t, err)
	require.NotEmpty(t, first.Client.CommonConfig.Data().Metadatas[defs.FRPAuthTokenKey])
	require.NotEqual(t, "admin-secret", first.Client.CommonConfig.Data().Metadatas[defs.FRPAuthTokenKey])
	require.Equal(t, frpconfig.SharedConnectorUser(first.Client.FRPClientID), first.Client.CommonConfig.Data().User)

	// 第二条隧道复用同一池化连接器与同一 Token。
	second, err := NewMutation(memberCtx).CreateFRPService(member, placement, serviceTestSource("web-two", "tcp", 30002), "")
	require.NoError(t, err)
	require.Equal(t, first.Client.FRPClientID, second.Client.FRPClientID)
	require.Equal(t, first.Client.CommonConfig.Data().Metadatas[defs.FRPAuthTokenKey], second.Client.CommonConfig.Data().Metadatas[defs.FRPAuthTokenKey])

	// 非本人所有的共享网关连接器禁止通过运维接口修改公共配置或直接增删代理。
	_, err = NewMutation(memberCtx).UpdateFRPClientCommonConfig(member, first.Client.FRPClientID, 2, v1.ClientCommonConfig{})
	require.Error(t, err)
	_, err = NewMutation(memberCtx).CreateFRPClientProxy(member, first.Client.FRPClientID, 2, &models.FRPClientProxy{
		Name: "sneaky", ProxyType: "tcp", ConfigFormat: pb.FRPConfigFormat_FRP_CONFIG_FORMAT_JSON,
		RawConfig: []byte(`{"name":"sneaky","type":"tcp","localIP":"127.0.0.1","localPort":22,"remotePort":30003}`),
	})
	require.Error(t, err)
}

func TestSharedPortCrossUserConflictAndAllocation(t *testing.T) {
	memberCtx, member, admin := setupSharedGateway(t)
	adminCtx := app.NewContext(context.WithValue(memberCtx.GetCtx(), defs.UserInfoKey, admin), memberCtx.GetApp())
	placement := FRPServicePlacement{AgentID: "a-bob", FRPServerID: "shared-gw"}

	// 普通用户先占用 30001；范围外端口被拒绝。
	_, err := NewMutation(memberCtx).CreateFRPService(member, placement, serviceTestSource("bob-tcp", "tcp", 30001), "")
	require.NoError(t, err)
	_, err = NewMutation(memberCtx).CreateFRPService(member, placement, serviceTestSource("bob-out", "tcp", 29999), "")
	require.ErrorContains(t, err, "shared port range")

	// 网关属主本人（管理员）也不能在同一共享网关上抢占 30001。
	adminAgent := placement.AgentID
	_ = adminAgent
	_, err = NewMutation(adminCtx).CreateFRPService(admin, FRPServicePlacement{AgentID: "a1", FRPServerID: "shared-gw"}, serviceTestSource("admin-tcp", "tcp", 30001), "")
	require.ErrorContains(t, err, "already used")

	// 自动分配跳过 30001 与 FRPS 的 7000，返回范围内首个空闲端口。
	server, err := NewQuery(memberCtx).GetFRPServer(admin, "shared-gw")
	require.NoError(t, err)
	tx := memberCtx.GetApp().GetDBManager().GetDefaultDB()
	port, err := AllocateSharedServicePort(tx, server)
	require.NoError(t, err)
	require.Equal(t, 30000, port)

	// 授权快照包含普通用户的连接器与代理白名单，不包含网关属主本人的服务。
	grants, err := BuildFRPServerConnectorGrants(tx, 1, "shared-gw", 1)
	require.NoError(t, err)
	require.Len(t, grants, 1)
	require.Equal(t, frpconfig.SharedConnectorUser(grants[0].FrpClientId), grants[0].User)
	require.Len(t, grants[0].Proxies, 1)
	require.Equal(t, "bob-tcp", grants[0].Proxies[0].ProxyName)
	require.EqualValues(t, 30001, grants[0].Proxies[0].RemotePort)
}
