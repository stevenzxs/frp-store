package dao

import (
	"testing"
	"time"

	"github.com/VaalaCat/frp-panel/defs"
	"github.com/VaalaCat/frp-panel/models"
	"github.com/VaalaCat/frp-panel/pb"
	"github.com/VaalaCat/frp-panel/services/frpconfig"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestSaveFRPTrafficAttributesSharedConnectorUsage(t *testing.T) {
	// 1. 准备统计库与核心库，写入当前网关、其他网关及已删除的结构化连接器。
	ctx, _ := newDaoTestCtx(t)
	stats := overviewTrafficTestDB(t)
	manager := ctx.GetApp().GetDBManager()
	manager.SetDB(defs.DBTypeSQLite3, defs.DBRoleLogDB, stats)
	core := manager.GetDefaultDB()
	require.NoError(t, core.AutoMigrate(&models.FRPClient{}))

	server := &models.FRPServer{FRPServerID: "gw-1", TenantID: 1, OwnerUserID: 1}
	const clientID = "client-abcdef1234567890"
	const otherGatewayClientID = "client-fedcba9876543210"
	const deletedClientID = "deleted-abcdef1234567890"
	for _, row := range []struct {
		id, serverID string
		owner        int
	}{
		{clientID, "gw-1", 2},
		{otherGatewayClientID, "gw-2", 2},
		{deletedClientID, "gw-1", 2},
	} {
		require.NoError(t, core.Exec("INSERT INTO frp_clients (frp_client_id, name, tenant_id, owner_user_id, frp_server_id, config_mode, common_config, config_format, desired_state, version) VALUES (?, ?, 1, ?, ?, ?, '{}', 1, 1, 1)",
			row.id, row.id, row.owner, row.serverID, models.FRPConfigModeStructured).Error)
	}
	require.NoError(t, core.Where("frp_client_id = ?", deletedClientID).Delete(&models.FRPClient{}).Error)

	// 2. 上报共享连接器、管理员前缀、无前缀、其他网关同前缀及已删除连接器的代理流量。
	day := time.Now().UTC().Format(time.DateOnly)
	processID := uuid.NewString()
	sharedProxy := frpconfig.SharedConnectorUser(clientID) + ".web"
	otherGatewayProxy := frpconfig.SharedConnectorUser(otherGatewayClientID) + ".web"
	deletedProxy := frpconfig.SharedConnectorUser(deletedClientID) + ".web"
	report := func(sequence uint64, sharedIn, sharedOut int64) *pb.ReportFRPTrafficRequest {
		return &pb.ReportFRPTrafficRequest{
			ProcessId: processID,
			Sequence:  sequence,
			Samples: []*pb.FRPTrafficSample{
				{ProxyName: sharedProxy, ProxyType: "http", Day: day, TrafficIn: sharedIn, TrafficOut: sharedOut},
				{ProxyName: "admin.web", ProxyType: "tcp", Day: day, TrafficIn: 10, TrafficOut: 5},
				{ProxyName: "raw-proxy", ProxyType: "tcp", Day: day, TrafficIn: 20, TrafficOut: 6},
				{ProxyName: otherGatewayProxy, ProxyType: "https", Day: day, TrafficIn: 30, TrafficOut: 7},
				{ProxyName: deletedProxy, ProxyType: "tcp", Day: day, TrafficIn: 40, TrafficOut: 8},
			},
		}
	}
	require.NoError(t, NewMutation(ctx).SaveFRPTraffic(server, report(1, 100, 50)))

	// 3. 仅共享连接器样本归属普通用户 2，其余回退为网关属主 1。
	var rows []models.FRPTraffic
	require.NoError(t, stats.Find(&rows).Error)
	require.Len(t, rows, 5)
	type proxyKey struct{ name, protocol string }
	byProxy := make(map[proxyKey]models.FRPTraffic, len(rows))
	for _, row := range rows {
		byProxy[proxyKey{row.ProxyName, row.ProxyType}] = row
		require.Equal(t, 1, row.OwnerUserID, row.ProxyName)
	}
	require.Equal(t, 2, byProxy[proxyKey{sharedProxy, "http"}].UsageUserID)
	for _, key := range []proxyKey{{"admin.web", "tcp"}, {"raw-proxy", "tcp"}, {otherGatewayProxy, "https"}, {deletedProxy, "tcp"}} {
		require.Equal(t, 1, byProxy[key].UsageUserID, key.name)
	}

	// 4. 同进程更高序号重报同名样本，差值累计后归属保持不变。
	require.NoError(t, NewMutation(ctx).SaveFRPTraffic(server, report(2, 150, 80)))
	var updated models.FRPTraffic
	require.NoError(t, stats.Where("proxy_name = ? AND proxy_type = ?", sharedProxy, "http").Take(&updated).Error)
	require.Equal(t, 1, updated.OwnerUserID)
	require.Equal(t, 2, updated.UsageUserID)
	require.EqualValues(t, 150, updated.TrafficIn)
	require.EqualValues(t, 80, updated.TrafficOut)
}

func TestResolveTrafficUsageOwnersSkipsQueryWithoutCandidates(t *testing.T) {
	ctx, _ := newDaoTestCtx(t)
	// 核心库未迁移 frp_clients；无 c_ 点分前缀时不得发起查询。
	owners := resolveTrafficUsageOwners(
		ctx.GetApp().GetDBManager().GetDefaultDB(),
		&models.FRPServer{FRPServerID: "gw-1", TenantID: 1, OwnerUserID: 1},
		[]*pb.FRPTrafficSample{
			{ProxyName: "admin.web"},
			{ProxyName: "raw-proxy"},
			{ProxyName: "c_no_dot"},
		},
	)
	require.Empty(t, owners)
}
