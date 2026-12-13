package dao

import (
	"testing"
	"time"

	"github.com/VaalaCat/frp-panel/defs"
	"github.com/VaalaCat/frp-panel/models"
	"github.com/VaalaCat/frp-panel/pb"
	"github.com/VaalaCat/frp-panel/services/frpconfig"
	"github.com/glebarez/sqlite"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func overviewTrafficTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	pool, err := db.DB()
	require.NoError(t, err)
	pool.SetMaxOpenConns(1)
	t.Cleanup(func() { require.NoError(t, pool.Close()) })
	require.NoError(t, db.AutoMigrate(&models.FRPTraffic{}))
	return db
}

func TestOverviewTrafficProcessTotals(t *testing.T) {
	// 1. 写入重复上报、独立进程、异账户数据和实测零。
	ctx, user := newDaoTestCtx(t)
	db := overviewTrafficTestDB(t)
	ctx.GetApp().GetDBManager().SetDB(defs.DBTypeSQLite3, defs.DBRoleLogDB, db)
	for _, row := range []models.FRPTraffic{
		{FRPServerID: "a", ProcessID: "same", ProxyName: "web", ProxyType: "tcp", Day: "2026-11-01", TenantID: 1, OwnerUserID: 1, TrafficIn: 100, TrafficOut: 42},
		{FRPServerID: "b", ProcessID: "same", ProxyName: "web", ProxyType: "tcp", Day: "2026-11-01", TenantID: 1, OwnerUserID: 1, TrafficIn: 105, TrafficOut: 40},
		{FRPServerID: "c", ProcessID: "other", ProxyName: "web", ProxyType: "tcp", Day: "2026-11-01", TenantID: 1, OwnerUserID: 1, TrafficIn: 20, TrafficOut: 8},
		{FRPServerID: "d", ProcessID: "same", ProxyName: "web", ProxyType: "tcp", Day: "2026-11-01", TenantID: 1, OwnerUserID: 2, TrafficIn: 999},
		{FRPServerID: "e", ProcessID: "same", ProxyName: "web", ProxyType: "tcp", Day: "2026-11-01", TenantID: 2, OwnerUserID: 1, TrafficIn: 999},
		{FRPServerID: "a", ProcessID: "same", ProxyName: "zero", ProxyType: "udp", Day: "2026-11-02", TenantID: 1, OwnerUserID: 1},
	} {
		require.NoError(t, db.Create(&row).Error)
	}

	// 2. 校验独立方向去重、空日与日期边界。
	query := NewQuery(ctx)
	for range 2 {
		result, err := query.GetOverviewTraffic(user, "2026-11-01", "2026-11-30")
		require.NoError(t, err)
		require.Len(t, result.Buckets, 2)
		require.EqualValues(t, 125, result.Buckets[0].TrafficIn)
		require.EqualValues(t, 50, result.Buckets[0].TrafficOut)
		require.Equal(t, "2026-11-02", result.Buckets[1].Day)
		require.Zero(t, result.Buckets[1].TrafficIn)
		require.Len(t, result.TopServices, 1)
		require.EqualValues(t, 175, result.TopServices[0].TrafficIn+result.TopServices[0].TrafficOut)
	}
	for _, dates := range [][2]string{
		{"2026-10-31", "2026-11-30"}, {"2026-11-30", "2026-11-01"},
		{"2026-11-31", "2026-11-30"}, {"", "2026-11-30"},
	} {
		_, err := query.GetOverviewTraffic(user, dates[0], dates[1])
		require.Error(t, err)
	}
}

func TestOverviewTopServiceLinks(t *testing.T) {
	// 1. 写入含点号的名称、不同协议和当前配置候选。
	ctx, user := newDaoTestCtx(t)
	manager := ctx.GetApp().GetDBManager()
	stats := overviewTrafficTestDB(t)
	manager.SetDB(defs.DBTypeSQLite3, defs.DBRoleLogDB, stats)
	core := manager.GetDefaultDB()
	require.NoError(t, core.AutoMigrate(&models.FRPClient{}, &models.FRPClientProxy{}))
	for _, row := range []struct {
		name, protocol string
		bytes          int64
	}{
		{"team.a.my.app", "tcp", 10}, {"team.a.my.app", "http", 10},
		{"ambiguous", "tcp", 9}, {"gone", "tcp", 9}, {"raw", "tcp", 8},
		{"last", "tcp", 1}, {"zero", "tcp", 0},
	} {
		require.NoError(t, stats.Create(&models.FRPTraffic{
			FRPServerID: "server", ProcessID: "process", ProxyName: row.name, ProxyType: row.protocol,
			Day: "2026-11-01", TrafficIn: row.bytes, TenantID: 1, OwnerUserID: 1,
		}).Error)
	}
	for _, row := range []struct {
		id, name, protocol, config string
		mode                       models.FRPConfigMode
		owner                      int
	}{
		{"match", "my.app", "tcp", `{"user":"team.a"}`, models.FRPConfigModeStructured, 1},
		{"other", "my.app", "tcp", `{"user":"team.a"}`, models.FRPConfigModeStructured, 2},
		{"amb1", "ambiguous", "tcp", `{}`, models.FRPConfigModeStructured, 1},
		{"amb2", "ambiguous", "tcp", `{}`, models.FRPConfigModeStructured, 1},
		{"raw", "raw", "tcp", `{}`, models.FRPConfigModeRaw, 1},
	} {
		require.NoError(t, core.Exec("INSERT INTO frp_clients (frp_client_id, name, tenant_id, owner_user_id, config_mode, common_config, config_format, desired_state, version) VALUES (?, ?, 1, ?, ?, ?, 1, 1, 1)",
			row.id, row.id, row.owner, row.mode, row.config).Error)
		require.NoError(t, core.Create(&models.FRPClientProxy{
			FRPClientProxyID: row.id, FRPClientID: row.id, TenantID: 1, Name: row.name, ProxyType: row.protocol,
		}).Error)
	}

	// 2. 校验并列顺序、唯一链接及核心库匹配失败时的流量降级。
	query := NewQuery(ctx)
	result, err := query.GetOverviewTraffic(user, "2026-11-01", "2026-11-01")
	require.NoError(t, err)
	require.Len(t, result.TopServices, 5)
	require.Equal(t, "http", result.TopServices[0].ProxyType)
	require.Equal(t, "match", result.TopServices[1].GetFrpClientProxyId())
	require.Equal(t, "ambiguous", result.TopServices[2].ProxyName)
	require.Equal(t, "gone", result.TopServices[3].ProxyName)
	require.Equal(t, "raw", result.TopServices[4].ProxyName)
	for _, i := range []int{0, 2, 3, 4} {
		require.Nil(t, result.TopServices[i].FrpClientProxyId)
	}
	require.NoError(t, core.Migrator().DropTable(&models.FRPClientProxy{}))
	result, err = query.GetOverviewTraffic(user, "2026-11-01", "2026-11-01")
	require.NoError(t, err)
	require.Len(t, result.TopServices, 5)
	require.Nil(t, result.TopServices[1].FrpClientProxyId)
}

func TestOverviewTrafficSharedGatewayAttribution(t *testing.T) {
	// 1. 准备统计库与核心库，登记普通用户 2 的共享连接器和网关属主 1 的自有连接器。
	ctx, admin := newDaoTestCtx(t)
	manager := ctx.GetApp().GetDBManager()
	stats := overviewTrafficTestDB(t)
	manager.SetDB(defs.DBTypeSQLite3, defs.DBRoleLogDB, stats)
	core := manager.GetDefaultDB()
	require.NoError(t, core.AutoMigrate(&models.FRPClient{}, &models.FRPClientProxy{}))

	const clientID = "abcdef1234567890"
	sharedUser := frpconfig.SharedConnectorUser(clientID)
	sharedProxy := sharedUser + ".web"
	server := &models.FRPServer{FRPServerID: "gw-1", TenantID: 1, OwnerUserID: 1}
	require.NoError(t, core.Exec("INSERT INTO frp_clients (frp_client_id, name, tenant_id, owner_user_id, frp_server_id, config_mode, common_config, config_format, desired_state, version) VALUES (?, ?, 1, 2, ?, ?, ?, 1, 1, 1)",
		clientID, clientID, server.FRPServerID, models.FRPConfigModeStructured, `{"user":"`+sharedUser+`"}`).Error)
	require.NoError(t, core.Create(&models.FRPClientProxy{
		FRPClientProxyID: "proxy-shared-web", FRPClientID: clientID, TenantID: 1, Name: "web", ProxyType: "tcp",
	}).Error)
	require.NoError(t, core.Exec("INSERT INTO frp_clients (frp_client_id, name, tenant_id, owner_user_id, config_mode, common_config, config_format, desired_state, version) VALUES (?, ?, 1, 1, ?, '{}', 1, 1, 1)",
		"client-admin", "client-admin", models.FRPConfigModeStructured).Error)
	require.NoError(t, core.Create(&models.FRPClientProxy{
		FRPClientProxyID: "proxy-admin-web", FRPClientID: "client-admin", TenantID: 1, Name: "web", ProxyType: "tcp",
	}).Error)

	// 2. 通过 SaveFRPTraffic 写入两个独立进程的共享流量与管理员自身流量，并补一行旧格式记录。
	day := time.Now().UTC().Format(time.DateOnly)
	report := func(proxyName string, trafficIn, trafficOut int64) *pb.ReportFRPTrafficRequest {
		return &pb.ReportFRPTrafficRequest{
			ProcessId: uuid.NewString(),
			Sequence:  1,
			Samples:   []*pb.FRPTrafficSample{{ProxyName: proxyName, ProxyType: "tcp", Day: day, TrafficIn: trafficIn, TrafficOut: trafficOut}},
		}
	}
	require.NoError(t, NewMutation(ctx).SaveFRPTraffic(server, report(sharedProxy, 200, 70)))
	require.NoError(t, NewMutation(ctx).SaveFRPTraffic(server, report(sharedProxy, 100, 30)))
	require.NoError(t, NewMutation(ctx).SaveFRPTraffic(server, report("web", 50, 20)))
	require.NoError(t, stats.Create(&models.FRPTraffic{
		FRPServerID: "gw-1", ProcessID: uuid.NewString(), ProxyName: "legacy", ProxyType: "tcp", Day: day,
		TenantID: 1, OwnerUserID: 1, UsageUserID: 0, TrafficIn: 40,
	}).Error)

	query := NewQuery(ctx)

	// 3. 网关属主汇总包含共享与旧格式流量且不重复计数，榜单不跨属主链接普通用户服务。
	adminResult, err := query.GetOverviewTraffic(admin, day, day)
	require.NoError(t, err)
	require.Len(t, adminResult.Buckets, 1)
	require.EqualValues(t, 390, adminResult.Buckets[0].TrafficIn)
	require.EqualValues(t, 120, adminResult.Buckets[0].TrafficOut)
	require.Len(t, adminResult.TopServices, 3)
	adminServices := make(map[string]*pb.OverviewTopService, len(adminResult.TopServices))
	for _, service := range adminResult.TopServices {
		adminServices[service.ProxyName] = service
	}
	require.EqualValues(t, 300, adminServices[sharedProxy].TrafficIn)
	require.Nil(t, adminServices[sharedProxy].FrpClientProxyId)
	require.Equal(t, "proxy-admin-web", adminServices["web"].GetFrpClientProxyId())
	require.Nil(t, adminServices["legacy"].FrpClientProxyId)

	// 3b. 平台管理员保留全局读权限，即使名下无网关也能看到全租户汇总。
	platformAdmin := &models.UserEntity{UserID: 99, TenantID: 1, Role: defs.UserRole_Admin}
	platformResult, err := query.GetOverviewTraffic(platformAdmin, day, day)
	require.NoError(t, err)
	require.Len(t, platformResult.Buckets, 1)
	require.EqualValues(t, 390, platformResult.Buckets[0].TrafficIn)
	require.EqualValues(t, 120, platformResult.Buckets[0].TrafficOut)

	// 4. 普通用户仅看到自己共享连接器的流量，且能关联到本人服务；旧格式记录不可见。
	member := &models.UserEntity{UserID: 2, TenantID: 1, Role: defs.UserRole_Normal}
	memberResult, err := query.GetOverviewTraffic(member, day, day)
	require.NoError(t, err)
	require.Len(t, memberResult.Buckets, 1)
	require.EqualValues(t, 300, memberResult.Buckets[0].TrafficIn)
	require.EqualValues(t, 100, memberResult.Buckets[0].TrafficOut)
	require.Len(t, memberResult.TopServices, 1)
	require.Equal(t, sharedProxy, memberResult.TopServices[0].ProxyName)
	require.Equal(t, "proxy-shared-web", memberResult.TopServices[0].GetFrpClientProxyId())
}
