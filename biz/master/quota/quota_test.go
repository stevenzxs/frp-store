package quota

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/VaalaCat/frp-panel/conf"
	"github.com/VaalaCat/frp-panel/defs"
	"github.com/VaalaCat/frp-panel/internal/testutil/frptest"
	"github.com/VaalaCat/frp-panel/models"
	"github.com/VaalaCat/frp-panel/pb"
	"github.com/VaalaCat/frp-panel/services/app"
	"github.com/VaalaCat/frp-panel/services/dao"
	"github.com/VaalaCat/frp-panel/services/trafficquota"
	v1 "github.com/fatedier/frp/pkg/config/v1"
	"github.com/stretchr/testify/require"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

type capturedMail struct {
	to      string
	subject string
	body    string
}

func setupQuotaMailEnv(t *testing.T) (*app.Context, *frptest.NotificationStream, *gorm.DB) {
	t.Helper()
	stream := &frptest.NotificationStream{Sent: make(chan *pb.MasterMessage, 32)}
	ctx, _ := frptest.NewContext(t, stream)
	instance := ctx.GetApp()
	db := instance.GetDBManager().GetDefaultDB()
	require.NoError(t, db.AutoMigrate(&models.User{}))
	cfg := conf.Config{}
	cfg.App.GlobalSecret = "quota-test-secret"
	cfg.App.QuotaEmailNotify = true
	cfg.App.TrafficCycleDays = 30
	cfg.Master.APIScheme = "https"
	cfg.Master.APIHost = "panel.example.com"
	cfg.Master.APIPort = 9881
	instance.SetConfig(cfg)
	instance.SetRuntimeConfig(models.RuntimeConfig{Smtp: &models.SmtpConfig{
		Host: "smtp.example.com", Port: 465, FromAddress: "bot@example.com", UseTLS: true,
	}})
	require.NoError(t, db.Create(&models.User{UserEntity: &models.UserEntity{
		UserID: 1, TenantID: 1, UserName: "alice", Email: "alice@example.com", Status: 1,
	}}).Error)
	originalSender, originalDispatch := EmailSender, EmailDispatch
	EmailDispatch = func(send func()) { send() }
	t.Cleanup(func() {
		EmailSender = originalSender
		EmailDispatch = originalDispatch
	})
	return ctx, stream, db
}

func createMailTestTunnel(t *testing.T, db *gorm.DB, proxyID, name string, quota, used int64, blocked bool, start time.Time) (*models.FRPClient, *models.FRPClientProxy) {
	t.Helper()
	agentID := "a1"
	client := &models.FRPClient{
		FRPClientID: "client-" + proxyID, Name: "client-" + proxyID, TenantID: 1, OwnerUserID: 1,
		AgentID: &agentID, ConfigMode: models.FRPConfigModeStructured,
		CommonConfig: datatypes.NewJSONType(v1.ClientCommonConfig{User: "alice", ServerAddr: "127.0.0.1", ServerPort: 7000}),
		ConfigFormat: pb.FRPConfigFormat_FRP_CONFIG_FORMAT_JSON,
		DesiredState: pb.FRPDesiredState_FRP_DESIRED_STATE_RUNNING, Version: 1,
	}
	require.NoError(t, db.Create(client).Error)
	proxy := &models.FRPClientProxy{
		FRPClientProxyID: proxyID, TenantID: 1, FRPClientID: client.FRPClientID, Name: name, ProxyType: "tcp",
		RawConfig:    []byte(`{"proxies":[{"name":"` + name + `","type":"tcp","localIP":"127.0.0.1","localPort":8080,"remotePort":18080}]}`),
		ConfigFormat: pb.FRPConfigFormat_FRP_CONFIG_FORMAT_JSON, ConsoleManaged: true,
		BaseQuotaBytes: quota, QuotaCycleUsedOutBytes: used, QuotaBlocked: blocked,
		QuotaCycleStartedAt: &start,
	}
	if blocked {
		blockedAt := time.Now().UTC()
		proxy.QuotaBlockedAt = &blockedAt
	}
	require.NoError(t, db.Create(proxy).Error)
	return client, proxy
}

func TestQuotaEmailsOnlyOnStateTransitionAndNotDuplicated(t *testing.T) {
	ctx, stream, db := setupQuotaMailEnv(t)
	now := time.Now().UTC()
	client, proxy := createMailTestTunnel(t, db, "proxy-mail", "billing-web", defs.ByteMB, defs.ByteMB, false, now)
	var sent []capturedMail
	EmailSender = func(_ context.Context, _ models.SmtpConfig, to, subject, body string) error {
		sent = append(sent, capturedMail{to: to, subject: subject, body: body})
		return nil
	}

	// 第一次 tick 触发配额用尽：发送一次邮件并通知 Agent。
	require.NoError(t, RunQuotaMaintenance(ctx, now))
	require.Len(t, sent, 1)
	require.Equal(t, "alice@example.com", sent[0].to)
	require.Contains(t, sent[0].subject, "billing-web")
	require.Contains(t, sent[0].subject, "流量已用尽")
	require.Contains(t, sent[0].body, "billing-web")
	require.Contains(t, sent[0].body, "流量已用尽")
	require.Contains(t, sent[0].body, "每周期基础额度")
	require.Contains(t, sent[0].body, "1 MB")
	require.Contains(t, sent[0].body, "流量包余额")
	require.Contains(t, sent[0].body, "本周期结束")
	require.Contains(t, sent[0].body, "https://panel.example.com:9881")
	require.Contains(t, sent[0].body, "购买流量包")
	frptest.RequireClientNotification(t, stream, "a1", client.FRPClientID, 2)

	// 相同状态重复检查不得重发邮件或通知。
	require.NoError(t, RunQuotaMaintenance(ctx, now.Add(time.Second)))
	require.Len(t, sent, 1)
	frptest.RequireNoNotification(t, stream)

	// 发放流量包解除阻断：发送恢复邮件并通知 Agent，版本递增。
	result, err := GrantTrafficPackage(ctx, 1, proxy.FRPClientProxyID, defs.ByteMB, defs.TrafficPackageSourceAdmin, 1, "gift")
	require.NoError(t, err)
	require.Len(t, result.Transitions, 1)
	require.Equal(t, trafficquota.TransitionRecoveredPackage, result.Transitions[0].Kind)
	require.Len(t, sent, 2)
	require.Contains(t, sent[1].subject, "billing-web")
	require.Contains(t, sent[1].subject, "流量包到账已恢复")
	require.Contains(t, sent[1].body, "流量包到账已恢复")
	require.Contains(t, sent[1].body, "billing-web")
	require.Contains(t, sent[1].body, "1 MB")
	frptest.RequireClientNotification(t, stream, "a1", client.FRPClientID, 3)

	// 未阻断状态下继续发放流量包不发送恢复邮件，也不递增版本。
	_, err = GrantTrafficPackage(ctx, 1, proxy.FRPClientProxyID, defs.ByteMB, defs.TrafficPackageSourceAdmin, 1, "")
	require.NoError(t, err)
	require.Len(t, sent, 2)
	frptest.RequireNoNotification(t, stream)
	require.NoError(t, RunQuotaMaintenance(ctx, now.Add(2*time.Second)))
	require.Len(t, sent, 2)

	// 模拟再次用尽并在周期到点后恢复：发送新周期恢复邮件。
	pastStart := now.Add(-31 * 24 * time.Hour)
	require.NoError(t, db.Model(&models.FRPClientProxy{}).Where("frp_client_proxy_id = ?", proxy.FRPClientProxyID).Updates(map[string]any{
		"quota_cycle_started_at":     pastStart,
		"quota_cycle_used_out_bytes": defs.ByteMB,
		"package_balance_bytes":      0,
		"quota_blocked":              true,
		"quota_blocked_at":           now,
	}).Error)
	require.NoError(t, RunQuotaMaintenance(ctx, now))
	require.Len(t, sent, 3)
	require.Contains(t, sent[2].subject, "新周期已开始已恢复")
	require.Contains(t, sent[2].body, "新周期已开始")
	require.Contains(t, sent[2].body, "billing-web")
	frptest.RequireClientNotification(t, stream, "a1", client.FRPClientID, 4)
	reloaded := &models.FRPClientProxy{}
	require.NoError(t, db.First(reloaded, "frp_client_proxy_id = ?", proxy.FRPClientProxyID).Error)
	require.False(t, reloaded.QuotaBlocked)
	require.Zero(t, reloaded.QuotaCycleUsedOutBytes)
	require.WithinDuration(t, now.Add(-24*time.Hour), *reloaded.QuotaCycleStartedAt, time.Second)
}

func TestQuotaEmailGracefullySkipsMissingConfig(t *testing.T) {
	ctx, _, db := setupQuotaMailEnv(t)
	var calls int
	var last capturedMail
	EmailSender = func(_ context.Context, cfg models.SmtpConfig, to, subject, body string) error {
		calls++
		last = capturedMail{to: to, subject: subject, body: body}
		return nil
	}
	now := time.Now().UTC()
	transition := dao.QuotaTransition{
		Kind: trafficquota.TransitionBlocked, Reason: "exhausted",
		ProxyID: "proxy-skip", TunnelName: "skip-tunnel",
		TenantID: 1, OwnerUserID: 1,
		BaseQuotaBytes: defs.ByteMB, UsedOutBytes: defs.ByteMB,
		CycleStartedAt: now, CycleEndsAt: now.Add(30 * 24 * time.Hour),
	}
	dispatch := func() {
		Dispatch(ctx, &dao.QuotaMutationResult{Transitions: []dao.QuotaTransition{transition}})
	}
	instance := ctx.GetApp()

	// 正常配置下发送成功。
	dispatch()
	require.Equal(t, 1, calls)
	require.Contains(t, last.body, "skip-tunnel")

	// 缺少 SMTP 配置：跳过且不 panic。
	instance.SetRuntimeConfig(models.RuntimeConfig{})
	dispatch()
	require.Equal(t, 1, calls)

	// 恢复 SMTP 但关闭邮件开关：跳过。
	instance.SetRuntimeConfig(models.RuntimeConfig{Smtp: &models.SmtpConfig{Host: "smtp.example.com", Port: 465, FromAddress: "bot@example.com", UseTLS: true}})
	cfg := instance.GetConfig()
	cfg.App.QuotaEmailNotify = false
	instance.SetConfig(cfg)
	dispatch()
	require.Equal(t, 1, calls)

	// 打开开关但用户没有邮箱：跳过。
	cfg.App.QuotaEmailNotify = true
	instance.SetConfig(cfg)
	require.NoError(t, db.Model(&models.User{}).Where("user_id = ?", 1).Update("email", "").Error)
	dispatch()
	require.Equal(t, 1, calls)

	// 用户不存在：跳过。
	transition.OwnerUserID = 999
	dispatch()
	require.Equal(t, 1, calls)

	// 手动停用的恢复邮件包含提醒且仍按状态转换发送。
	transition.OwnerUserID = 1
	require.NoError(t, db.Model(&models.User{}).Where("user_id = ?", 1).Update("email", "alice@example.com").Error)
	transition.Kind = trafficquota.TransitionRecoveredPackage
	transition.Reason = "package"
	transition.ManuallyStopped = true
	transition.PackageBalanceBytes = defs.ByteGB
	transition.RemainingBytes = defs.ByteGB
	dispatch()
	require.Equal(t, 2, calls)
	require.Contains(t, last.subject, "流量包到账已恢复")
	require.Contains(t, last.body, "手动停用")
}

func TestBuildQuotaEmailContent(t *testing.T) {
	start := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)
	transition := dao.QuotaTransition{
		Kind: trafficquota.TransitionRecoveredCycle, Reason: "cycle",
		TunnelName:     "file-server",
		BaseQuotaBytes: 2 * defs.ByteGB, UsedOutBytes: 512 * defs.ByteMB,
		PackageBalanceBytes: defs.ByteGB, RemainingBytes: 2*defs.ByteGB - 512*defs.ByteMB + defs.ByteGB,
		CycleStartedAt: start, CycleEndsAt: start.Add(30 * 24 * time.Hour),
	}
	subject, body := BuildQuotaEmail(transition, "https://panel.example.com:9881")
	require.Contains(t, subject, "file-server")
	require.Contains(t, subject, "新周期已开始")
	require.Contains(t, body, "file-server")
	require.Contains(t, body, "原因：新周期已开始已恢复")
	require.Contains(t, body, "2 GB")
	require.Contains(t, body, "512 MB")
	require.Contains(t, body, "1 GB")
	require.Contains(t, body, "2026-03-03 00:00:00 UTC")
	require.True(t, strings.Contains(body, "https://panel.example.com:9881"))

	require.Equal(t, "512 B", FormatBytes(512))
	require.Equal(t, "1 KB", FormatBytes(1024))
	require.Equal(t, "1 MB", FormatBytes(1024*1024))
	require.Equal(t, "1 GB", FormatBytes(1024*1024*1024))
	require.Equal(t, "1 TB", FormatBytes(1024*1024*1024*1024))
	require.Equal(t, "不限流量", formatQuotaBytes(0))
}

func TestUpdateTunnelLimitsDispatchesAgentNotification(t *testing.T) {
	ctx, stream, db := setupQuotaMailEnv(t)
	now := time.Now().UTC()
	client, proxy := createMailTestTunnel(t, db, "proxy-limits", "limits-web", 0, 0, false, now)
	bandwidth := 5
	quotaBytes := defs.ByteMB
	result, err := UpdateTunnelLimits(ctx, 1, proxy.FRPClientProxyID, 1, &bandwidth, &quotaBytes)
	require.NoError(t, err)
	require.Equal(t, 5, result.Proxy.BandwidthLimitMbps)
	require.EqualValues(t, defs.ByteMB, result.Proxy.BaseQuotaBytes)
	require.NotNil(t, result.Proxy.QuotaCycleStartedAt)
	require.Len(t, result.Changes, 1)
	frptest.RequireClientNotification(t, stream, "a1", client.FRPClientID, 2)
	reloaded := &models.FRPClientProxy{}
	require.NoError(t, db.First(reloaded, "frp_client_proxy_id = ?", proxy.FRPClientProxyID).Error)
	require.Equal(t, 5, reloaded.BandwidthLimitMbps)
	require.EqualValues(t, defs.ByteMB, reloaded.BaseQuotaBytes)
}
