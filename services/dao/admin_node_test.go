package dao

import (
	"errors"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/VaalaCat/frp-panel/models"
	"github.com/VaalaCat/frp-panel/pb"
	"github.com/VaalaCat/frp-panel/services/app"
	v1 "github.com/fatedier/frp/pkg/config/v1"
	"github.com/samber/lo"
	"github.com/stretchr/testify/require"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

func newAdminNodeDAOTestContext(t *testing.T) (*app.Context, models.UserInfo) {
	t.Helper()
	ctx, owner := newDaoTestCtx(t)
	db := ctx.GetApp().GetDBManager().GetDefaultDB()
	require.NoError(t, db.AutoMigrate(&models.Agent{}, &models.FRPServer{}, &models.FRPClient{}))
	return ctx, owner
}

func requireInvalidGatewayError(t *testing.T, err error) {
	t.Helper()
	require.Error(t, err)
	var respErr *app.RespError
	require.True(t, errors.As(err, &respErr))
	require.Equal(t, pb.RespCode_RESP_CODE_INVALID, respErr.Code)
}

func serverConfigForTest(bindAddr string, bindPort int) v1.ServerConfig {
	return v1.ServerConfig{BindAddr: bindAddr, BindPort: bindPort}
}

func TestAdminNodeGatewayDefaultsAndOverrides(t *testing.T) {
	ctx, owner := newAdminNodeDAOTestContext(t)
	agent := &models.Agent{AgentID: "node-1", Name: "上海节点", Secret: "node-secret"}
	server, err := NewMutation(ctx).CreateAdminNodeWithDefaultGateway(owner, agent, AdminNodeGatewayOptions{})
	require.NoError(t, err)
	require.NotNil(t, server)
	require.Equal(t, pb.AgentDesiredState_AGENT_DESIRED_STATE_RUNNING, agent.DesiredState)
	require.EqualValues(t, 1, agent.Version)
	require.Equal(t, 1, agent.TenantID)
	require.Equal(t, 1, agent.OwnerUserID)
	require.Equal(t, "node-1", *server.AgentID)
	require.Equal(t, "上海节点-gateway", server.Name)
	require.Equal(t, 1, server.TenantID)
	require.Equal(t, 1, server.OwnerUserID)
	require.EqualValues(t, 1, server.Version)
	require.True(t, server.PlatformAuth)
	require.Equal(t, models.FRPConfigModeStructured, server.ConfigMode)
	require.Equal(t, pb.FRPConfigFormat_FRP_CONFIG_FORMAT_JSON, server.ConfigFormat)
	require.Empty(t, server.RawConfig)
	require.Equal(t, pb.FRPDesiredState_FRP_DESIRED_STATE_RUNNING, server.DesiredState)
	require.Equal(t, []string{"tcp://127.0.0.1:7000"}, []string(server.ConnectURLs))
	require.Empty(t, []string(server.AccessHosts))
	config := server.ServerConfig.Data()
	require.Equal(t, "0.0.0.0", config.BindAddr)
	require.Equal(t, 7000, config.BindPort)
	require.Equal(t, "0.0.0.0", config.ProxyBindAddr)
	sharing := server.Sharing.Data()
	require.True(t, sharing.Enabled)
	require.Equal(t, []string{"tcp", "udp"}, sharing.Protocols)
	require.Equal(t, 30000, sharing.PortRangeStart)
	require.Equal(t, 30999, sharing.PortRangeEnd)

	// 校验通过、默认值已落库，且 Agent 可查询到网关。
	var storedAgent models.Agent
	require.NoError(t, ctx.GetApp().GetDBManager().GetDefaultDB().First(&storedAgent, "agent_id = ?", "node-1").Error)
	var storedServer models.FRPServer
	require.NoError(t, ctx.GetApp().GetDBManager().GetDefaultDB().First(&storedServer, "frp_server_id = ?", server.FRPServerID).Error)
	require.NotNil(t, storedServer.AgentID)
	require.Equal(t, "node-1", *storedServer.AgentID)

	// 覆盖值生效。
	disabled := false
	override := &models.Agent{AgentID: "node-2", Name: "覆盖节点", Secret: "node-secret-2"}
	server, err = NewMutation(ctx).CreateAdminNodeWithDefaultGateway(owner, override, AdminNodeGatewayOptions{
		GatewayName:      "自定义网关",
		ConnectURLs:      []string{"tcp://10.0.0.8:7001"},
		BindAddr:         "127.0.0.1",
		BindPort:         7001,
		SharingEnabled:   &disabled,
		SharingProtocols: []string{"UDP"},
		SharingPortStart: 31000,
		SharingPortEnd:   31999,
		AccessHosts:      []string{"edge.example.com"},
	})
	require.NoError(t, err)
	require.Equal(t, "自定义网关", server.Name)
	require.Equal(t, []string{"tcp://10.0.0.8:7001"}, []string(server.ConnectURLs))
	require.Equal(t, "127.0.0.1", server.ServerConfig.Data().BindAddr)
	require.Equal(t, 7001, server.ServerConfig.Data().BindPort)
	require.False(t, server.Sharing.Data().Enabled)
	require.Equal(t, []string{"udp"}, server.Sharing.Data().Protocols)
	require.Equal(t, 31000, server.Sharing.Data().PortRangeStart)
	require.Equal(t, 31999, server.Sharing.Data().PortRangeEnd)
	require.Equal(t, []string{"edge.example.com"}, []string(server.AccessHosts))
}

func TestAdminNodeGatewayValidation(t *testing.T) {
	agent := &models.Agent{AgentID: "node", Name: "节点", TenantID: 1, OwnerUserID: 1}
	disabled := false
	cases := []struct {
		name string
		opts AdminNodeGatewayOptions
	}{
		{"missing url port", AdminNodeGatewayOptions{ConnectURLs: []string{"tcp://127.0.0.1"}}},
		{"unsupported scheme", AdminNodeGatewayOptions{ConnectURLs: []string{"http://127.0.0.1:7000"}}},
		{"url path", AdminNodeGatewayOptions{ConnectURLs: []string{"tcp://127.0.0.1:7000/path"}}},
		{"empty url", AdminNodeGatewayOptions{ConnectURLs: []string{" "}}},
		{"invalid bind addr", AdminNodeGatewayOptions{BindAddr: "bad host"}},
		{"bind port too large", AdminNodeGatewayOptions{BindPort: 65536}},
		{"bind port negative", AdminNodeGatewayOptions{BindPort: -1}},
		{"port start out of range", AdminNodeGatewayOptions{SharingPortStart: 70000}},
		{"port start after end", AdminNodeGatewayOptions{SharingPortStart: 40000}},
		{"port end out of range", AdminNodeGatewayOptions{SharingPortEnd: 70000}},
		{"unsupported protocol", AdminNodeGatewayOptions{SharingProtocols: []string{"icmp"}}},
		{"http without vhost", AdminNodeGatewayOptions{SharingProtocols: []string{"http"}}},
		{"disabled unsupported protocol", AdminNodeGatewayOptions{SharingEnabled: &disabled, SharingProtocols: []string{"icmp"}}},
		{"disabled port start after end", AdminNodeGatewayOptions{SharingEnabled: &disabled, SharingPortStart: 40000}},
		{"disabled port end before start", AdminNodeGatewayOptions{SharingEnabled: &disabled, SharingPortEnd: 100}},
		{"disabled port start out of range", AdminNodeGatewayOptions{SharingEnabled: &disabled, SharingPortStart: 70000}},
		{"disabled port end out of range", AdminNodeGatewayOptions{SharingEnabled: &disabled, SharingPortEnd: 70000}},
		{"disabled negative port", AdminNodeGatewayOptions{SharingEnabled: &disabled, SharingPortStart: -1}},
		{"wildcard access host", AdminNodeGatewayOptions{AccessHosts: []string{"0.0.0.0"}}},
		{"access host too long", AdminNodeGatewayOptions{AccessHosts: []string{strings.Repeat("a", 300) + ".example.com"}}},
		{"access host label too long", AdminNodeGatewayOptions{AccessHosts: []string{strings.Repeat("a", 64) + ".example.com"}}},
		{"access host invalid char", AdminNodeGatewayOptions{AccessHosts: []string{"bad_host.example.com"}}},
		{"access host leading hyphen", AdminNodeGatewayOptions{AccessHosts: []string{"-bad.example.com"}}},
		{"access host trailing hyphen", AdminNodeGatewayOptions{AccessHosts: []string{"bad-.example.com"}}},
		{"access host empty label", AdminNodeGatewayOptions{AccessHosts: []string{"bad..example.com"}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := BuildDefaultAdminGateway(agent, tc.opts)
			requireInvalidGatewayError(t, err)
		})
	}
}

func TestAdminNodeGatewayNameAndAccessHostRules(t *testing.T) {
	ctx, owner := newAdminNodeDAOTestContext(t)

	// D7：默认名称始终保留 -gateway 后缀，节点名截断至 247 rune。
	longNodeName := strings.Repeat("节", 250)
	require.Equal(t, 255, utf8.RuneCountInString(DefaultAdminGatewayName(longNodeName)))
	require.Equal(t, strings.Repeat("节", 247)+"-gateway", DefaultAdminGatewayName(longNodeName))
	require.Equal(t, strings.Repeat("节", 247)+"-gateway", DefaultAdminGatewayName("  "+longNodeName+"  "))

	// D7：显式自定义名称按 255 rune 截断整名。
	customName := strings.Repeat("长", 300)
	agent := &models.Agent{AgentID: "custom-name", Name: "节点", TenantID: 1, OwnerUserID: 1}
	server, err := BuildDefaultAdminGateway(agent, AdminNodeGatewayOptions{GatewayName: customName})
	require.NoError(t, err)
	require.Equal(t, strings.Repeat("长", 255), server.Name)
	require.Equal(t, 255, utf8.RuneCountInString(server.Name))

	// D3：禁用共享时合法枚举/端口范围可创建，非法值被拒绝。
	disabled := false
	agent2 := &models.Agent{AgentID: "disabled-valid", Name: "禁用共享", TenantID: 1, OwnerUserID: 1}
	server, err = BuildDefaultAdminGateway(agent2, AdminNodeGatewayOptions{
		SharingEnabled:   &disabled,
		SharingProtocols: []string{"http", "https"},
		SharingPortStart: 31000,
		SharingPortEnd:   31999,
		AccessHosts:      []string{strings.Repeat("a", 63) + "." + strings.Repeat("b", 63) + "." + strings.Repeat("c", 63) + "." + strings.Repeat("d", 57) + ".com"},
	})
	require.NoError(t, err)
	require.False(t, server.Sharing.Data().Enabled)
	require.Equal(t, []string{"http", "https"}, server.Sharing.Data().Protocols)
	require.Equal(t, 31000, server.Sharing.Data().PortRangeStart)
	require.Equal(t, 31999, server.Sharing.Data().PortRangeEnd)
	require.Len(t, server.AccessHosts, 1)
	require.Len(t, server.AccessHosts[0], 253)

	// 通过事务接口创建时，非法 sharing/accessHosts 不落库。
	badAgent := &models.Agent{AgentID: "bad-sharing", Name: "非法共享", Secret: "secret"}
	_, err = NewMutation(ctx).CreateAdminNodeWithDefaultGateway(owner, badAgent, AdminNodeGatewayOptions{
		SharingEnabled:   &disabled,
		SharingProtocols: []string{"icmp"},
	})
	requireInvalidGatewayError(t, err)
	badAgent2 := &models.Agent{AgentID: "bad-host", Name: "非法主机", Secret: "secret"}
	_, err = NewMutation(ctx).CreateAdminNodeWithDefaultGateway(owner, badAgent2, AdminNodeGatewayOptions{
		AccessHosts: []string{strings.Repeat("a", 300) + ".example.com"},
	})
	requireInvalidGatewayError(t, err)
	var count int64
	require.NoError(t, ctx.GetApp().GetDBManager().GetDefaultDB().Model(&models.Agent{}).
		Where("agent_id IN ?", []string{"bad-sharing", "bad-host"}).Count(&count).Error)
	require.Zero(t, count)
	require.NoError(t, ctx.GetApp().GetDBManager().GetDefaultDB().Model(&models.FRPServer{}).
		Where("agent_id IN ?", []string{"bad-sharing", "bad-host"}).Count(&count).Error)
	require.Zero(t, count)
}

func TestAdminNodeGatewayTransactionRollback(t *testing.T) {
	ctx, owner := newAdminNodeDAOTestContext(t)
	db := ctx.GetApp().GetDBManager().GetDefaultDB()

	// 1. 默认网关校验失败时不创建 Agent。
	badAgent := &models.Agent{AgentID: "bad-agent", Name: "非法节点", Secret: "secret"}
	_, err := NewMutation(ctx).CreateAdminNodeWithDefaultGateway(owner, badAgent, AdminNodeGatewayOptions{BindPort: 70000})
	requireInvalidGatewayError(t, err)
	var count int64
	require.NoError(t, db.Model(&models.Agent{}).Where("agent_id = ?", "bad-agent").Count(&count).Error)
	require.Zero(t, count)

	// 2. 网关写库失败时事务整体回滚，不残留 Agent。
	require.NoError(t, db.Exec("CREATE TRIGGER reject_frp_server_insert BEFORE INSERT ON frp_servers BEGIN SELECT RAISE(ABORT, 'insert failed'); END").Error)
	agent := &models.Agent{AgentID: "rollback-agent", Name: "回滚节点", Secret: "secret"}
	_, err = NewMutation(ctx).CreateAdminNodeWithDefaultGateway(owner, agent, AdminNodeGatewayOptions{})
	require.Error(t, err)
	require.NoError(t, db.Exec("DROP TRIGGER reject_frp_server_insert").Error)
	require.NoError(t, db.Model(&models.Agent{}).Where("agent_id = ?", "rollback-agent").Count(&count).Error)
	require.Zero(t, count, "网关写入失败后 Agent 不应落库")
	require.NoError(t, db.Model(&models.FRPServer{}).Count(&count).Error)
	require.Zero(t, count)
}

func TestEnsureDefaultGatewayForAgentIdempotent(t *testing.T) {
	ctx, owner := newAdminNodeDAOTestContext(t)
	db := ctx.GetApp().GetDBManager().GetDefaultDB()
	require.NoError(t, NewMutation(ctx).CreateAgent(owner, &models.Agent{AgentID: "legacy", Name: "历史节点", Secret: "secret"}))

	first, created, err := NewMutation(ctx).EnsureDefaultGatewayForAgent(owner, "legacy", AdminNodeGatewayOptions{})
	require.NoError(t, err)
	require.True(t, created)
	require.Equal(t, "历史节点-gateway", first.Name)
	require.Equal(t, "legacy", *first.AgentID)
	require.Equal(t, 1, first.TenantID)
	require.Equal(t, 1, first.OwnerUserID)
	require.EqualValues(t, 1, first.Version)

	second, created, err := NewMutation(ctx).EnsureDefaultGatewayForAgent(owner, "legacy", AdminNodeGatewayOptions{GatewayName: "不应生效"})
	require.NoError(t, err)
	require.False(t, created)
	require.Equal(t, first.FRPServerID, second.FRPServerID)
	require.Equal(t, "历史节点-gateway", second.Name)
	var count int64
	require.NoError(t, db.Model(&models.FRPServer{}).Where("agent_id = ?", "legacy").Count(&count).Error)
	require.EqualValues(t, 1, count)

	// 已有手动网关（包括未共享）不新增、不改写。
	manualAgent := &models.Agent{AgentID: "manual", Name: "手动节点", Secret: "secret"}
	require.NoError(t, NewMutation(ctx).CreateAgent(owner, manualAgent))
	manual := &models.FRPServer{
		FRPServerID: "manual-gw", Name: "手动网关", TenantID: 1, OwnerUserID: 1,
		AgentID: lo.ToPtr("manual"), PlatformAuth: true, ConfigMode: models.FRPConfigModeStructured,
		ConfigFormat: pb.FRPConfigFormat_FRP_CONFIG_FORMAT_JSON,
		DesiredState: pb.FRPDesiredState_FRP_DESIRED_STATE_RUNNING, Version: 1,
		ConnectURLs:  []string{"tcp://manual.example.com:7000"},
		ServerConfig: datatypes.NewJSONType(serverConfigForTest("0.0.0.0", 7000)),
	}
	require.NoError(t, db.Create(manual).Error)
	got, created, err := NewMutation(ctx).EnsureDefaultGatewayForAgent(owner, "manual", AdminNodeGatewayOptions{})
	require.NoError(t, err)
	require.False(t, created)
	require.Equal(t, "manual-gw", got.FRPServerID)
	require.Equal(t, "手动网关", got.Name)
	require.NoError(t, db.Model(&models.FRPServer{}).Where("agent_id = ?", "manual").Count(&count).Error)
	require.EqualValues(t, 1, count)

	// 多网关时优先返回已开启共享的网关。
	require.NoError(t, NewMutation(ctx).CreateAgent(owner, &models.Agent{AgentID: "multi", Name: "多网关", Secret: "secret"}))
	unshared := &models.FRPServer{
		FRPServerID: "a-unshared", Name: "未共享", TenantID: 1, OwnerUserID: 1,
		AgentID: lo.ToPtr("multi"), PlatformAuth: true, ConfigMode: models.FRPConfigModeStructured,
		ConfigFormat: pb.FRPConfigFormat_FRP_CONFIG_FORMAT_JSON,
		DesiredState: pb.FRPDesiredState_FRP_DESIRED_STATE_RUNNING, Version: 1,
		ConnectURLs:  []string{"tcp://a.example.com:7000"},
		ServerConfig: datatypes.NewJSONType(serverConfigForTest("0.0.0.0", 7000)),
	}
	shared := &models.FRPServer{
		FRPServerID: "z-shared", Name: "已共享", TenantID: 1, OwnerUserID: 1,
		AgentID: lo.ToPtr("multi"), PlatformAuth: true, ConfigMode: models.FRPConfigModeStructured,
		ConfigFormat: pb.FRPConfigFormat_FRP_CONFIG_FORMAT_JSON,
		DesiredState: pb.FRPDesiredState_FRP_DESIRED_STATE_RUNNING, Version: 1,
		ConnectURLs:  []string{"tcp://z.example.com:7000"},
		ServerConfig: datatypes.NewJSONType(serverConfigForTest("0.0.0.0", 7000)),
		Sharing:      datatypes.NewJSONType(models.FRPServerSharing{Enabled: true, Protocols: []string{"tcp"}, PortRangeStart: 30000, PortRangeEnd: 30010}),
	}
	require.NoError(t, db.Create(unshared).Error)
	require.NoError(t, db.Create(shared).Error)
	got, created, err = NewMutation(ctx).EnsureDefaultGatewayForAgent(owner, "multi", AdminNodeGatewayOptions{})
	require.NoError(t, err)
	require.False(t, created)
	require.Equal(t, "z-shared", got.FRPServerID)

	// 不存在节点与非法覆盖值报错。
	_, _, err = NewMutation(ctx).EnsureDefaultGatewayForAgent(owner, "missing", AdminNodeGatewayOptions{})
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)
	// 已有网关时 ensure 不校验覆盖参数、直接返回已有网关。
	_, _, err = NewMutation(ctx).EnsureDefaultGatewayForAgent(owner, "legacy", AdminNodeGatewayOptions{BindPort: 70000})
	require.NoError(t, err)
	// 无网关节点传入非法覆盖值时返回参数错误且不创建网关。
	require.NoError(t, NewMutation(ctx).CreateAgent(owner, &models.Agent{AgentID: "bad-opts", Name: "非法参数", Secret: "secret"}))
	_, _, err = NewMutation(ctx).EnsureDefaultGatewayForAgent(owner, "bad-opts", AdminNodeGatewayOptions{BindPort: 70000})
	requireInvalidGatewayError(t, err)
	require.NoError(t, db.Model(&models.FRPServer{}).Where("agent_id = ?", "bad-opts").Count(&count).Error)
	require.Zero(t, count)
}
