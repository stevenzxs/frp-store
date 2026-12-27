package dao

import (
	"fmt"
	"testing"
	"time"

	"github.com/VaalaCat/frp-panel/defs"
	"github.com/VaalaCat/frp-panel/models"
	"github.com/VaalaCat/frp-panel/pb"
	"github.com/VaalaCat/frp-panel/services/app"
	"github.com/VaalaCat/frp-panel/services/trafficquota"
	v1 "github.com/fatedier/frp/pkg/config/v1"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

func setupQuotaTestDB(t *testing.T) (*app.Context, models.UserInfo, *gorm.DB) {
	t.Helper()
	ctx, user := newDaoTestCtx(t)
	db := ctx.GetApp().GetDBManager().GetDefaultDB()
	require.NoError(t, db.AutoMigrate(
		&models.Agent{}, &models.FRPServer{}, &models.FRPClient{}, &models.FRPClientProxy{},
		&models.TunnelTrafficPackage{}, &models.TunnelTrafficMeter{},
	))
	require.NoError(t, db.Create(&models.Agent{AgentID: "a1", Name: "a1", TenantID: 1, OwnerUserID: 1, Secret: "secret"}).Error)
	return ctx, user, db
}

func createQuotaServer(t *testing.T, db *gorm.DB, id string, tenantID int) *models.FRPServer {
	t.Helper()
	server := &models.FRPServer{
		FRPServerID: id, Name: id, TenantID: tenantID, OwnerUserID: 1,
		ConfigMode: models.FRPConfigModeStructured, ConfigFormat: pb.FRPConfigFormat_FRP_CONFIG_FORMAT_JSON,
		DesiredState: pb.FRPDesiredState_FRP_DESIRED_STATE_RUNNING, Version: 1,
	}
	require.NoError(t, db.Create(server).Error)
	return server
}

func createQuotaClient(t *testing.T, db *gorm.DB, id, serverID string, tenantID, ownerID int, user string) *models.FRPClient {
	t.Helper()
	agentID := "a1"
	client := &models.FRPClient{
		FRPClientID: id, Name: id, TenantID: tenantID, OwnerUserID: ownerID,
		AgentID: &agentID, FRPServerID: &serverID,
		ConfigMode:   models.FRPConfigModeStructured,
		CommonConfig: datatypes.NewJSONType(v1.ClientCommonConfig{User: user, ServerAddr: "127.0.0.1", ServerPort: 7000}),
		ConfigFormat: pb.FRPConfigFormat_FRP_CONFIG_FORMAT_JSON,
		DesiredState: pb.FRPDesiredState_FRP_DESIRED_STATE_RUNNING,
		Version:      1,
	}
	require.NoError(t, db.Create(client).Error)
	return client
}

func createQuotaProxy(t *testing.T, db *gorm.DB, client *models.FRPClient, id, name string, quota, packageBalance, used int64, stopped, blocked bool, start *time.Time) *models.FRPClientProxy {
	t.Helper()
	raw := []byte(fmt.Sprintf(`{"proxies":[{"name":%q,"type":"tcp","localIP":"127.0.0.1","localPort":8080,"remotePort":18080}]}`, name))
	proxy := &models.FRPClientProxy{
		FRPClientProxyID: id, TenantID: client.TenantID, FRPClientID: client.FRPClientID,
		Name: name, ProxyType: "tcp", RawConfig: raw, ConfigFormat: pb.FRPConfigFormat_FRP_CONFIG_FORMAT_JSON,
		ConsoleManaged: true, BaseQuotaBytes: quota, PackageBalanceBytes: packageBalance,
		QuotaCycleUsedOutBytes: used, Stopped: stopped, QuotaBlocked: blocked, QuotaCycleStartedAt: start,
	}
	if blocked {
		blockedAt := time.Now().UTC()
		proxy.QuotaBlockedAt = &blockedAt
	}
	require.NoError(t, db.Create(proxy).Error)
	return proxy
}

func quotaTrafficReport(processID string, sequence uint64, samples ...*pb.FRPTrafficSample) *pb.ReportFRPTrafficRequest {
	return &pb.ReportFRPTrafficRequest{ProcessId: processID, Sequence: sequence, Samples: samples}
}

func TestApplyTunnelTrafficQuotaOnlyOutboundAndServerScoped(t *testing.T) {
	ctx, _, db := setupQuotaTestDB(t)
	server := createQuotaServer(t, db, "srv-1", 1)
	otherServer := createQuotaServer(t, db, "srv-2", 1)
	client := createQuotaClient(t, db, "client-a", server.FRPServerID, 1, 1, "alice")
	otherClient := createQuotaClient(t, db, "client-b", otherServer.FRPServerID, 1, 1, "bob")
	proxy := createQuotaProxy(t, db, client, "proxy-a", "web", 1000, 0, 0, false, false, nil)
	otherProxy := createQuotaProxy(t, db, otherClient, "proxy-b", "web", 1000, 0, 0, false, false, nil)
	today := time.Now().UTC().Format(time.DateOnly)
	processID := uuid.NewString()
	mutation := NewMutation(ctx)

	// 同一网关上报中包含其它网关的代理名：按 frp_server_id + 生效代理名精确匹配，只有本网关代理计数。
	first, err := mutation.ApplyTunnelTrafficQuota(server, quotaTrafficReport(processID, 1,
		&pb.FRPTrafficSample{ProxyName: "alice.web", ProxyType: "tcp", Day: today, TrafficIn: 999999, TrafficOut: 400},
		&pb.FRPTrafficSample{ProxyName: "bob.web", ProxyType: "tcp", Day: today, TrafficIn: 50, TrafficOut: 70},
	), time.Now().UTC(), 30)
	require.NoError(t, err)
	require.Empty(t, first.Transitions)
	require.Empty(t, first.Changes)

	reloaded := &models.FRPClientProxy{}
	require.NoError(t, db.First(reloaded, "frp_client_proxy_id = ?", proxy.FRPClientProxyID).Error)
	require.EqualValues(t, 400, reloaded.QuotaCycleUsedOutBytes, "only traffic_out is counted")
	require.False(t, reloaded.QuotaBlocked)
	otherReloaded := &models.FRPClientProxy{}
	require.NoError(t, db.First(otherReloaded, "frp_client_proxy_id = ?", otherProxy.FRPClientProxyID).Error)
	require.Zero(t, otherReloaded.QuotaCycleUsedOutBytes)

	// 重复序号不重复计量。
	_, err = mutation.ApplyTunnelTrafficQuota(server, quotaTrafficReport(processID, 1,
		&pb.FRPTrafficSample{ProxyName: "alice.web", ProxyType: "tcp", Day: today, TrafficOut: 400},
	), time.Now().UTC(), 30)
	require.NoError(t, err)
	require.NoError(t, db.First(reloaded, "frp_client_proxy_id = ?", proxy.FRPClientProxyID).Error)
	require.EqualValues(t, 400, reloaded.QuotaCycleUsedOutBytes)

	// 更高序号按增量累加，跨过额度后自动阻断并递增父连接器版本。
	blockedResult, err := mutation.ApplyTunnelTrafficQuota(server, quotaTrafficReport(processID, 2,
		&pb.FRPTrafficSample{ProxyName: "alice.web", ProxyType: "tcp", Day: today, TrafficOut: 1100},
	), time.Now().UTC(), 30)
	require.NoError(t, err)
	require.Len(t, blockedResult.Transitions, 1)
	transition := blockedResult.Transitions[0]
	require.Equal(t, trafficquota.TransitionBlocked, transition.Kind)
	require.Equal(t, "exhausted", transition.Reason)
	require.Equal(t, proxy.FRPClientProxyID, transition.ProxyID)
	require.Equal(t, "client-a", transition.ClientID)
	require.Equal(t, "a1", transition.AgentID)
	require.True(t, transition.QuotaBlocked)
	require.EqualValues(t, 1100, transition.UsedOutBytes)
	require.EqualValues(t, 0, transition.RemainingBytes)
	require.Len(t, blockedResult.Changes, 1)
	require.EqualValues(t, 2, blockedResult.Changes[0].Version)

	require.NoError(t, db.First(reloaded, "frp_client_proxy_id = ?", proxy.FRPClientProxyID).Error)
	require.True(t, reloaded.QuotaBlocked)
	require.NotNil(t, reloaded.QuotaBlockedAt)
	require.EqualValues(t, 1100, reloaded.QuotaCycleUsedOutBytes)
	parent := &models.FRPClient{}
	require.NoError(t, db.First(parent, "frp_client_id = ?", client.FRPClientID).Error)
	require.EqualValues(t, 2, parent.Version)

	// 已阻断后继续上报不再重复产生状态转换。
	again, err := mutation.ApplyTunnelTrafficQuota(server, quotaTrafficReport(processID, 3,
		&pb.FRPTrafficSample{ProxyName: "alice.web", ProxyType: "tcp", Day: today, TrafficOut: 1300},
	), time.Now().UTC(), 30)
	require.NoError(t, err)
	require.Empty(t, again.Transitions)
	require.Empty(t, again.Changes)
	require.NoError(t, db.First(reloaded, "frp_client_proxy_id = ?", proxy.FRPClientProxyID).Error)
	require.EqualValues(t, 1300, reloaded.QuotaCycleUsedOutBytes)
}

func TestApplyTunnelTrafficQuotaBaseFirstThenPackageAndProcessReset(t *testing.T) {
	ctx, _, db := setupQuotaTestDB(t)
	server := createQuotaServer(t, db, "srv-1", 1)
	client := createQuotaClient(t, db, "client-a", server.FRPServerID, 1, 1, "alice")
	proxy := createQuotaProxy(t, db, client, "proxy-a", "web", 1000, 500, 0, false, false, nil)
	today := time.Now().UTC().Format(time.DateOnly)
	processA := uuid.NewString()
	mutation := NewMutation(ctx)

	_, err := mutation.ApplyTunnelTrafficQuota(server, quotaTrafficReport(processA, 1,
		&pb.FRPTrafficSample{ProxyName: "alice.web", ProxyType: "tcp", Day: today, TrafficOut: 700},
	), time.Now().UTC(), 30)
	require.NoError(t, err)
	reload := func() *models.FRPClientProxy {
		got := &models.FRPClientProxy{}
		require.NoError(t, db.First(got, "frp_client_proxy_id = ?", proxy.FRPClientProxyID).Error)
		return got
	}
	require.EqualValues(t, 700, reload().QuotaCycleUsedOutBytes)
	require.EqualValues(t, 500, reload().PackageBalanceBytes)

	// 跨越基础额度：只从流量包扣减超出部分。
	_, err = mutation.ApplyTunnelTrafficQuota(server, quotaTrafficReport(processA, 2,
		&pb.FRPTrafficSample{ProxyName: "alice.web", ProxyType: "tcp", Day: today, TrafficOut: 1200},
	), time.Now().UTC(), 30)
	require.NoError(t, err)
	require.EqualValues(t, 1200, reload().QuotaCycleUsedOutBytes)
	require.EqualValues(t, 300, reload().PackageBalanceBytes)

	// 新 process_id 表示采集器归零：只把新进程的计数作为新流量，不产生负增量或历史巨大增量。
	processB := uuid.NewString()
	_, err = mutation.ApplyTunnelTrafficQuota(server, quotaTrafficReport(processB, 1,
		&pb.FRPTrafficSample{ProxyName: "alice.web", ProxyType: "tcp", Day: today, TrafficOut: 50},
	), time.Now().UTC(), 30)
	require.NoError(t, err)
	require.EqualValues(t, 1250, reload().QuotaCycleUsedOutBytes)
	require.EqualValues(t, 250, reload().PackageBalanceBytes)

	// 同一进程当日累计回落：重置基线并只累计新计数，不动旧用量。
	_, err = mutation.ApplyTunnelTrafficQuota(server, quotaTrafficReport(processB, 2,
		&pb.FRPTrafficSample{ProxyName: "alice.web", ProxyType: "tcp", Day: today, TrafficOut: 30},
	), time.Now().UTC(), 30)
	require.NoError(t, err)
	require.EqualValues(t, 1280, reload().QuotaCycleUsedOutBytes)
	require.EqualValues(t, 220, reload().PackageBalanceBytes)
}

func TestApplyTunnelTrafficQuotaHistoricalDayBaseline(t *testing.T) {
	ctx, _, db := setupQuotaTestDB(t)
	server := createQuotaServer(t, db, "srv-1", 1)
	client := createQuotaClient(t, db, "client-a", server.FRPServerID, 1, 1, "alice")
	proxy := createQuotaProxy(t, db, client, "proxy-a", "web", 1000, 0, 0, false, false, nil)
	now := time.Now().UTC()
	today := now.Format(time.DateOnly)
	yesterday := now.AddDate(0, 0, -1).Format(time.DateOnly)
	processID := uuid.NewString()

	// 首次上报包含 7 天历史窗口：仅最新日期计入，较早日期只建立基线。
	_, err := NewMutation(ctx).ApplyTunnelTrafficQuota(server, quotaTrafficReport(processID, 1,
		&pb.FRPTrafficSample{ProxyName: "alice.web", ProxyType: "tcp", Day: today, TrafficIn: 500, TrafficOut: 0},
		&pb.FRPTrafficSample{ProxyName: "alice.web", ProxyType: "tcp", Day: yesterday, TrafficOut: 5000},
	), now, 30)
	require.NoError(t, err)
	got := &models.FRPClientProxy{}
	require.NoError(t, db.First(got, "frp_client_proxy_id = ?", proxy.FRPClientProxyID).Error)
	require.Zero(t, got.QuotaCycleUsedOutBytes)

	_, err = NewMutation(ctx).ApplyTunnelTrafficQuota(server, quotaTrafficReport(processID, 2,
		&pb.FRPTrafficSample{ProxyName: "alice.web", ProxyType: "tcp", Day: today, TrafficOut: 100},
		&pb.FRPTrafficSample{ProxyName: "alice.web", ProxyType: "tcp", Day: yesterday, TrafficOut: 5000},
	), now, 30)
	require.NoError(t, err)
	require.NoError(t, db.First(got, "frp_client_proxy_id = ?", proxy.FRPClientProxyID).Error)
	require.EqualValues(t, 100, got.QuotaCycleUsedOutBytes)
}

func TestApplyTunnelTrafficQuotaUnlimitedAndCycleBoundary(t *testing.T) {
	ctx, _, db := setupQuotaTestDB(t)
	server := createQuotaServer(t, db, "srv-1", 1)
	client := createQuotaClient(t, db, "client-a", server.FRPServerID, 1, 1, "alice")
	unlimited := createQuotaProxy(t, db, client, "proxy-unlimited", "free", 0, 0, 0, false, false, nil)
	start := time.Now().UTC().Add(-31 * 24 * time.Hour)
	blocked := createQuotaProxy(t, db, client, "proxy-blocked", "paid", 1000, 0, 1000, false, true, &start)
	today := time.Now().UTC().Format(time.DateOnly)
	processID := uuid.NewString()
	result, err := NewMutation(ctx).ApplyTunnelTrafficQuota(server, quotaTrafficReport(processID, 1,
		&pb.FRPTrafficSample{ProxyName: "alice.free", ProxyType: "tcp", Day: today, TrafficOut: 1 << 40},
		&pb.FRPTrafficSample{ProxyName: "alice.paid", ProxyType: "tcp", Day: today, TrafficOut: 100},
	), time.Now().UTC(), 30)
	require.NoError(t, err)

	unlimitedGot := &models.FRPClientProxy{}
	require.NoError(t, db.First(unlimitedGot, "frp_client_proxy_id = ?", unlimited.FRPClientProxyID).Error)
	require.Zero(t, unlimitedGot.QuotaCycleUsedOutBytes)
	require.False(t, unlimitedGot.QuotaBlocked)

	paidGot := &models.FRPClientProxy{}
	require.NoError(t, db.First(paidGot, "frp_client_proxy_id = ?", blocked.FRPClientProxyID).Error)
	require.False(t, paidGot.QuotaBlocked)
	require.EqualValues(t, 100, paidGot.QuotaCycleUsedOutBytes)
	require.True(t, paidGot.QuotaCycleStartedAt.After(time.Now().UTC().Add(-2*24*time.Hour)))
	require.Len(t, result.Transitions, 1)
	require.Equal(t, trafficquota.TransitionRecoveredCycle, result.Transitions[0].Kind)
	require.Contains(t, result.Changes, FRPServiceChange{AgentID: "a1", ClientID: client.FRPClientID, Version: 2, Deleted: false})
}

func TestGrantTunnelTrafficPackageRecoversBlockedAndKeepsManualStopped(t *testing.T) {
	ctx, _, db := setupQuotaTestDB(t)
	client := createQuotaClient(t, db, "client-a", "missing-server", 1, 1, "alice")
	blocked := createQuotaProxy(t, db, client, "proxy-blocked", "web", 1000, 0, 1000, false, true, nil)
	mutation := NewMutation(ctx)
	now := time.Now().UTC()
	const oneMB = defs.ByteMB

	// 流量包参数范围校验。
	_, err := mutation.GrantTunnelTrafficPackage(1, blocked.FRPClientProxyID, 100, defs.TrafficPackageSourceAdmin, 7, "", now, 30)
	require.Error(t, err)
	_, err = mutation.GrantTunnelTrafficPackage(1, blocked.FRPClientProxyID, 10*defs.ByteTB+1, defs.TrafficPackageSourceAdmin, 7, "", now, 30)
	require.Error(t, err)

	result, err := mutation.GrantTunnelTrafficPackage(1, blocked.FRPClientProxyID, oneMB, defs.TrafficPackageSourceAdmin, 7, "compensation", now, 30)
	require.NoError(t, err)
	require.Len(t, result.Transitions, 1)
	transition := result.Transitions[0]
	require.Equal(t, trafficquota.TransitionRecoveredPackage, transition.Kind)
	require.Equal(t, "package", transition.Reason)
	require.EqualValues(t, oneMB, transition.PackageBytes)
	require.Equal(t, defs.TrafficPackageSourceAdmin, transition.Source)
	require.Equal(t, 7, transition.OperatorUserID)
	require.False(t, transition.QuotaBlocked)
	require.False(t, transition.ManuallyStopped)
	require.Len(t, result.Changes, 1)
	require.EqualValues(t, 2, result.Changes[0].Version)

	got := &models.FRPClientProxy{}
	require.NoError(t, db.First(got, "frp_client_proxy_id = ?", blocked.FRPClientProxyID).Error)
	require.False(t, got.QuotaBlocked)
	require.Nil(t, got.QuotaBlockedAt)
	require.EqualValues(t, oneMB, got.PackageBalanceBytes)
	require.False(t, got.Stopped)
	parent := &models.FRPClient{}
	require.NoError(t, db.First(parent, "frp_client_id = ?", client.FRPClientID).Error)
	require.EqualValues(t, 2, parent.Version)

	var packages []models.TunnelTrafficPackage
	require.NoError(t, db.Find(&packages).Error)
	require.Len(t, packages, 1)
	require.Equal(t, blocked.FRPClientProxyID, packages[0].ProxyID)
	require.EqualValues(t, oneMB, packages[0].Bytes)
	require.Equal(t, defs.TrafficPackageSourceAdmin, packages[0].Source)
	require.Equal(t, 7, packages[0].OperatorUserID)
	require.Equal(t, "compensation", packages[0].Note)
	require.Equal(t, 1, packages[0].TenantID)
	require.Equal(t, 1, packages[0].OwnerUserID)

	// 未阻断时再次发放：只增加余额并写流水，不递增版本、不产生状态转换。
	second, err := mutation.GrantTunnelTrafficPackage(1, blocked.FRPClientProxyID, oneMB, defs.TrafficPackageSourceConsolePurchase, 1, "buy", now, 30)
	require.NoError(t, err)
	require.Empty(t, second.Transitions)
	require.Empty(t, second.Changes)
	require.EqualValues(t, 2*oneMB, second.Proxy.PackageBalanceBytes)
	require.NoError(t, db.First(parent, "frp_client_id = ?", client.FRPClientID).Error)
	require.EqualValues(t, 2, parent.Version)

	// 手动停用与配额停用分离：解除 quota_blocked 但保留 stopped，且不通知 Agent。
	manualStopped := createQuotaProxy(t, db, client, "proxy-stopped", "stopped", 1000, 0, 1000, true, true, nil)
	result, err = mutation.GrantTunnelTrafficPackage(1, manualStopped.FRPClientProxyID, oneMB, defs.TrafficPackageSourceAdmin, 1, "", now, 30)
	require.NoError(t, err)
	require.Len(t, result.Transitions, 1)
	require.True(t, result.Transitions[0].ManuallyStopped)
	require.Empty(t, result.Changes)
	stoppedGot := &models.FRPClientProxy{}
	require.NoError(t, db.First(stoppedGot, "frp_client_proxy_id = ?", manualStopped.FRPClientProxyID).Error)
	require.False(t, stoppedGot.QuotaBlocked)
	require.True(t, stoppedGot.Stopped)
	require.EqualValues(t, oneMB, stoppedGot.PackageBalanceBytes)
}

func TestApplyQuotaTickAdvancesCyclesAndBlocksExhausted(t *testing.T) {
	ctx, _, db := setupQuotaTestDB(t)
	client := createQuotaClient(t, db, "client-a", "missing-server", 1, 1, "alice")
	now := time.Now().UTC()
	start31 := now.Add(-31 * 24 * time.Hour)
	start95 := now.Add(-95 * 24 * time.Hour)

	recoverable := createQuotaProxy(t, db, client, "proxy-recover", "recover", 1000, 500, 900, false, true, &start31)
	multi := createQuotaProxy(t, db, client, "proxy-multi", "multi", 1000, 200, 1000, false, true, &start95)
	exhausting := createQuotaProxy(t, db, client, "proxy-exhaust", "exhaust", 1000, 0, 1000, false, false, &now)
	manualStopped := createQuotaProxy(t, db, client, "proxy-manual", "manual", 1000, 0, 1000, true, true, &start31)
	healthy := createQuotaProxy(t, db, client, "proxy-healthy", "healthy", 1000, 0, 100, false, false, &now)

	result, err := NewMutation(ctx).ApplyQuotaTick(now, 30)
	require.NoError(t, err)
	byProxy := map[string]models.FRPClientProxy{}
	for _, id := range []string{recoverable.FRPClientProxyID, multi.FRPClientProxyID, exhausting.FRPClientProxyID, manualStopped.FRPClientProxyID, healthy.FRPClientProxyID} {
		got := &models.FRPClientProxy{}
		require.NoError(t, db.First(got, "frp_client_proxy_id = ?", id).Error)
		byProxy[id] = *got
	}
	require.False(t, byProxy[recoverable.FRPClientProxyID].QuotaBlocked)
	require.Zero(t, byProxy[recoverable.FRPClientProxyID].QuotaCycleUsedOutBytes)
	require.EqualValues(t, 500, byProxy[recoverable.FRPClientProxyID].PackageBalanceBytes)
	require.Nil(t, byProxy[recoverable.FRPClientProxyID].QuotaBlockedAt)
	require.WithinDuration(t, start31.Add(30*24*time.Hour), *byProxy[recoverable.FRPClientProxyID].QuotaCycleStartedAt, time.Second)

	require.False(t, byProxy[multi.FRPClientProxyID].QuotaBlocked)
	require.Zero(t, byProxy[multi.FRPClientProxyID].QuotaCycleUsedOutBytes)
	require.EqualValues(t, 200, byProxy[multi.FRPClientProxyID].PackageBalanceBytes)
	require.WithinDuration(t, start95.Add(90*24*time.Hour), *byProxy[multi.FRPClientProxyID].QuotaCycleStartedAt, time.Second)

	require.True(t, byProxy[exhausting.FRPClientProxyID].QuotaBlocked)
	require.NotNil(t, byProxy[exhausting.FRPClientProxyID].QuotaBlockedAt)

	// 手动停用的隧道周期重置时清除配额阻断但保持手动停用且不推进版本通知。
	require.False(t, byProxy[manualStopped.FRPClientProxyID].QuotaBlocked)
	require.True(t, byProxy[manualStopped.FRPClientProxyID].Stopped)
	require.EqualValues(t, 100, byProxy[healthy.FRPClientProxyID].QuotaCycleUsedOutBytes)
	require.False(t, byProxy[healthy.FRPClientProxyID].QuotaBlocked)

	transitions := map[string]daoQuotaTransitionKey{}
	for _, transition := range result.Transitions {
		transitions[transition.ProxyID] = daoQuotaTransitionKey{kind: transition.Kind, manuallyStopped: transition.ManuallyStopped}
	}
	require.Equal(t, daoQuotaTransitionKey{kind: trafficquota.TransitionRecoveredCycle}, transitions[recoverable.FRPClientProxyID])
	require.Equal(t, daoQuotaTransitionKey{kind: trafficquota.TransitionRecoveredCycle}, transitions[multi.FRPClientProxyID])
	require.Equal(t, daoQuotaTransitionKey{kind: trafficquota.TransitionBlocked}, transitions[exhausting.FRPClientProxyID])
	require.Equal(t, daoQuotaTransitionKey{kind: trafficquota.TransitionRecoveredCycle, manuallyStopped: true}, transitions[manualStopped.FRPClientProxyID])
	_, healthyTransitioned := transitions[healthy.FRPClientProxyID]
	require.False(t, healthyTransitioned)

	// 仅真正改变有效停止状态的连接器递增一次版本。
	require.Len(t, result.Changes, 1)
	require.EqualValues(t, 2, result.Changes[0].Version)
	parent := &models.FRPClient{}
	require.NoError(t, db.First(parent, "frp_client_id = ?", client.FRPClientID).Error)
	require.EqualValues(t, 2, parent.Version)

	// 再跑一次 tick：状态稳定后不重发转换、不再推进版本。
	second, err := NewMutation(ctx).ApplyQuotaTick(now.Add(time.Second), 30)
	require.NoError(t, err)
	require.Empty(t, second.Transitions)
	require.Empty(t, second.Changes)
	require.NoError(t, db.First(parent, "frp_client_id = ?", client.FRPClientID).Error)
	require.EqualValues(t, 2, parent.Version)
}

type daoQuotaTransitionKey struct {
	kind            string
	manuallyStopped bool
}

func TestUpdateTunnelLimitsCycleStartAndBlockState(t *testing.T) {
	ctx, _, db := setupQuotaTestDB(t)
	client := createQuotaClient(t, db, "client-a", "missing-server", 1, 1, "alice")
	unlimited := createQuotaProxy(t, db, client, "proxy-a", "web", 0, 0, 0, false, false, nil)
	now := time.Now().UTC()
	bandwidth := 5
	quota := defs.ByteMB
	result, err := NewMutation(ctx).UpdateTunnelLimits(1, unlimited.FRPClientProxyID, 1, &bandwidth, &quota, now, 30)
	require.NoError(t, err)
	require.Equal(t, 5, result.Proxy.BandwidthLimitMbps)
	require.EqualValues(t, defs.ByteMB, result.Proxy.BaseQuotaBytes)
	require.NotNil(t, result.Proxy.QuotaCycleStartedAt)
	require.WithinDuration(t, now, *result.Proxy.QuotaCycleStartedAt, time.Second)
	require.Zero(t, result.Proxy.QuotaCycleUsedOutBytes)
	require.Len(t, result.Changes, 1)
	require.EqualValues(t, 2, result.Changes[0].Version)
	require.Empty(t, result.Transitions)

	// 0→>0 时设置周期起点；再次改成任意正字节数保留起点，改为 0 表示不限并清空周期。
	otherQuota := int64(2 * defs.ByteMB)
	result, err = NewMutation(ctx).UpdateTunnelLimits(1, unlimited.FRPClientProxyID, 2, nil, &otherQuota, now.Add(time.Minute), 30)
	require.NoError(t, err)
	require.EqualValues(t, 2*defs.ByteMB, result.Proxy.BaseQuotaBytes)
	require.WithinDuration(t, now, *result.Proxy.QuotaCycleStartedAt, time.Second)
	zeroQuota := int64(0)
	result, err = NewMutation(ctx).UpdateTunnelLimits(1, unlimited.FRPClientProxyID, 3, nil, &zeroQuota, now.Add(2*time.Minute), 30)
	require.NoError(t, err)
	require.Zero(t, result.Proxy.BaseQuotaBytes)
	require.Nil(t, result.Proxy.QuotaCycleStartedAt)
	require.Zero(t, result.Proxy.QuotaCycleUsedOutBytes)
	require.Equal(t, 5, result.Proxy.BandwidthLimitMbps)

	// 版本冲突拒绝更新。
	_, err = NewMutation(ctx).UpdateTunnelLimits(1, unlimited.FRPClientProxyID, 1, &bandwidth, nil, now, 30)
	require.ErrorIs(t, err, ErrFRPClientVersionConflict)

	// 降低基础额度使已用量超过额度：立即阻断并产生状态转换。
	limited := createQuotaProxy(t, db, client, "proxy-limited", "limited", 2*defs.ByteMB, 0, defs.ByteMB, false, false, &now)
	parent := &models.FRPClient{}
	require.NoError(t, db.First(parent, "frp_client_id = ?", client.FRPClientID).Error)
	lower := int64(defs.ByteMB)
	result, err = NewMutation(ctx).UpdateTunnelLimits(1, limited.FRPClientProxyID, parent.Version, nil, &lower, now, 30)
	require.NoError(t, err)
	require.True(t, result.Proxy.QuotaBlocked)
	require.Len(t, result.Transitions, 1)
	require.Equal(t, trafficquota.TransitionBlocked, result.Transitions[0].Kind)
	require.Len(t, result.Changes, 1)

	// 提高基础额度解除阻断并产生恢复转换。
	raised := int64(2 * defs.ByteMB)
	result, err = NewMutation(ctx).UpdateTunnelLimits(1, limited.FRPClientProxyID, parent.Version+1, nil, &raised, now, 30)
	require.NoError(t, err)
	require.False(t, result.Proxy.QuotaBlocked)
	require.Len(t, result.Transitions, 1)
	require.Equal(t, trafficquota.TransitionRecoveredQuota, result.Transitions[0].Kind)
}
