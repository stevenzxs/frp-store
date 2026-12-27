package console_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/VaalaCat/frp-panel/biz/master"
	"github.com/VaalaCat/frp-panel/conf"
	"github.com/VaalaCat/frp-panel/defs"
	"github.com/VaalaCat/frp-panel/internal/testutil/frptest"
	"github.com/VaalaCat/frp-panel/models"
	"github.com/VaalaCat/frp-panel/pb"
	"github.com/VaalaCat/frp-panel/services/app"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

type consoleQuotaEnv struct {
	router   *gin.Engine
	instance app.Application
	db       *gorm.DB
	stream   *frptest.NotificationStream
	alice    string
	bob      string
}

func setupConsoleQuotaEnv(t *testing.T) *consoleQuotaEnv {
	t.Helper()
	stream := &frptest.NotificationStream{Sent: make(chan *pb.MasterMessage, 32)}
	ctx, _ := frptest.NewContext(t, stream)
	instance := ctx.GetApp()
	db := instance.GetDBManager().GetDefaultDB()
	require.NoError(t, db.AutoMigrate(&models.User{}, &models.SystemSetting{}, &models.UserDomain{}))
	cfg := conf.Config{}
	cfg.App.GlobalSecret = "console-quota-secret"
	cfg.App.CookieAge = 3600
	cfg.App.QuotaEmailNotify = false
	instance.SetConfig(cfg)
	for id, name := range map[int]string{1: "alice", 2: "bob"} {
		role := defs.UserRole_Normal
		if id == 1 {
			role = defs.UserRole_Admin
		}
		require.NoError(t, db.Create(&models.User{UserEntity: &models.UserEntity{
			UserID: id, TenantID: 1, UserName: name, Email: name + "@example.com",
			Role: role, Status: 1, Token: name + "-token",
		}}).Error)
	}
	router := gin.New()
	master.ConfigureRouter(instance, router)
	return &consoleQuotaEnv{
		router: router, instance: instance, db: db, stream: stream,
		alice: conf.GetJWTWithAllPermission(cfg, 1), bob: conf.GetJWTWithAllPermission(cfg, 2),
	}
}

func (e *consoleQuotaEnv) createAliceTunnel(t *testing.T, gatewayID string, req *pb.CreateConsoleTunnelRequest) *pb.ConsoleTunnelItem {
	t.Helper()
	if req.Name == "" {
		req.Name = "quota-tunnel"
	}
	if req.Protocol == "" {
		req.Protocol = "tcp"
	}
	if req.DeviceId == "" {
		req.DeviceId = "a1"
	}
	if req.NodeId == "" {
		req.NodeId = gatewayID
	}
	if req.LocalAddress == "" {
		req.LocalAddress = "127.0.0.1"
	}
	if req.LocalPort == 0 {
		req.LocalPort = 8080
	}
	resp := &pb.CreateConsoleTunnelResponse{}
	require.Equal(t, 200, consolePost(t, e.router, e.alice, "/tunnels/create", req, resp), "create tunnel")
	item := resp.GetTunnel()
	require.NotEmpty(t, item.GetId())
	var proxy models.FRPClientProxy
	require.NoError(t, e.db.First(&proxy, "frp_client_proxy_id = ?", item.GetId()).Error)
	frptest.RequireClientNotification(t, e.stream, "a1", proxy.FRPClientID, item.GetVersion())
	return item
}

func TestConsoleTunnelPlansAndCreateWithQuotaAndBandwidth(t *testing.T) {
	env := setupConsoleQuotaEnv(t)
	gatewayID := createSharedGateway(t, env.router, env.alice)
	frptest.RequireServerNotification(t, env.stream, "a1", gatewayID, 1)

	// 档位选项接口返回默认带宽/流量/流量包档位与范围。
	req := httptest.NewRequest(http.MethodGet, "/api/v2/platform/tunnel_plans", strings.NewReader("{}"))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(defs.AuthorizationKey, env.bob)
	rec := httptest.NewRecorder()
	env.router.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	var envelope struct {
		Code int `json:"code"`
		Body struct {
			BandwidthOptions []struct {
				Mbps  int32  `json:"mbps"`
				Label string `json:"label"`
			} `json:"bandwidth_options"`
			QuotaOptions []struct {
				Bytes int64  `json:"bytes"`
				GB    int32  `json:"gb"`
				Label string `json:"label"`
			} `json:"quota_options"`
			PackageOptions []struct {
				ID    string `json:"id"`
				Bytes int64  `json:"bytes"`
				GB    int32  `json:"gb"`
				Label string `json:"label"`
			} `json:"package_options"`
			QuotaCycleDays   int32 `json:"quota_cycle_days"`
			MinPackageBytes  int64 `json:"min_package_bytes"`
			MaxPackageBytes  int64 `json:"max_package_bytes"`
			MaxBandwidthMbps int32 `json:"max_bandwidth_mbps"`
		} `json:"body"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &envelope), rec.Body.String())
	var bandwidths []int32
	for _, option := range envelope.Body.BandwidthOptions {
		bandwidths = append(bandwidths, option.Mbps)
	}
	require.Equal(t, []int32{0, 1, 2, 5, 10, 20}, bandwidths)
	require.Len(t, envelope.Body.QuotaOptions, 7)
	require.EqualValues(t, 0, envelope.Body.QuotaOptions[0].Bytes)
	require.EqualValues(t, defs.ByteGB, envelope.Body.QuotaOptions[1].Bytes)
	require.EqualValues(t, 50*defs.ByteGB, envelope.Body.QuotaOptions[6].Bytes)
	var packageGB []int32
	for _, option := range envelope.Body.PackageOptions {
		packageGB = append(packageGB, option.GB)
	}
	require.Equal(t, []int32{1, 5, 10, 50}, packageGB)
	require.Equal(t, "1gb", envelope.Body.PackageOptions[0].ID)
	require.EqualValues(t, defs.ByteGB, envelope.Body.PackageOptions[0].Bytes)
	require.EqualValues(t, 30, envelope.Body.QuotaCycleDays)
	require.EqualValues(t, defs.MinTrafficPackageBytes, envelope.Body.MinPackageBytes)
	require.EqualValues(t, defs.MaxTrafficPackageBytes, envelope.Body.MaxPackageBytes)
	require.EqualValues(t, 1000, envelope.Body.MaxBandwidthMbps)

	// 非法带宽/配额参数被拒绝。
	require.NotEqual(t, 200, consolePost(t, env.router, env.alice, "/tunnels/create", &pb.CreateConsoleTunnelRequest{
		Name: "bad-bw", Protocol: "tcp", DeviceId: "a1", NodeId: gatewayID, LocalPort: 8080, BandwidthLimitMbps: 1001,
	}, nil))
	require.NotEqual(t, 200, consolePost(t, env.router, env.alice, "/tunnels/create", &pb.CreateConsoleTunnelRequest{
		Name: "bad-quota", Protocol: "tcp", DeviceId: "a1", NodeId: gatewayID, LocalPort: 8080, QuotaBytes: 1024,
	}, nil))
	require.NotEqual(t, 200, consolePost(t, env.router, env.alice, "/tunnels/create", &pb.CreateConsoleTunnelRequest{
		Name: "bad-quota-max", Protocol: "tcp", DeviceId: "a1", NodeId: gatewayID, LocalPort: 8080, QuotaBytes: 10*defs.ByteTB + 1,
	}, nil))

	// 创建带套餐的隧道：返回带宽、配额、周期与剩余字段。
	created := env.createAliceTunnel(t, gatewayID, &pb.CreateConsoleTunnelRequest{
		Name: "plan-tunnel", BandwidthLimitMbps: 5, QuotaBytes: 2 * defs.ByteGB,
	})
	require.EqualValues(t, 5, created.GetBandwidthLimitMbps())
	require.EqualValues(t, 2*defs.ByteGB, created.GetQuotaBytes())
	require.Greater(t, created.GetQuotaCycleStartedAt(), int64(0))
	require.EqualValues(t, int64(30*24*time.Hour/time.Millisecond), created.GetQuotaCycleEndsAt()-created.GetQuotaCycleStartedAt())
	require.Zero(t, created.GetQuotaCycleUsedOutBytes())
	require.Zero(t, created.GetPackageBalanceBytes())
	require.EqualValues(t, 2*defs.ByteGB, created.GetQuotaRemainingBytes())
	require.False(t, created.GetQuotaUnlimited())
	require.False(t, created.GetQuotaBlocked())
	require.False(t, created.GetStopped())
	require.EqualValues(t, 0, created.GetQuotaBlockedAt())

	// 列表返回相同配额与带宽字段。
	list := &pb.ListConsoleTunnelsResponse{}
	require.Equal(t, 200, consolePost(t, env.router, env.alice, "/tunnels/list", &pb.ListConsoleTunnelsRequest{}, list))
	require.Len(t, list.GetTunnels(), 1)
	item := list.GetTunnels()[0]
	require.EqualValues(t, 5, item.GetBandwidthLimitMbps())
	require.EqualValues(t, 2*defs.ByteGB, item.GetQuotaBytes())
	require.EqualValues(t, 2*defs.ByteGB, item.GetQuotaRemainingBytes())
	require.Equal(t, created.GetQuotaCycleStartedAt(), item.GetQuotaCycleStartedAt())
	require.Equal(t, created.GetQuotaCycleEndsAt(), item.GetQuotaCycleEndsAt())

	// 不选套餐的隧道默认不限速不限流量。
	unlimited := env.createAliceTunnel(t, gatewayID, &pb.CreateConsoleTunnelRequest{Name: "unlimited-tunnel"})
	require.Zero(t, unlimited.GetBandwidthLimitMbps())
	require.Zero(t, unlimited.GetQuotaBytes())
	require.True(t, unlimited.GetQuotaUnlimited())
	require.Zero(t, unlimited.GetQuotaRemainingBytes())
	require.Zero(t, unlimited.GetQuotaCycleStartedAt())
	require.Zero(t, unlimited.GetQuotaCycleEndsAt())
}

func TestConsolePurchaseTrafficPackageOwnershipValidationAndRecovery(t *testing.T) {
	env := setupConsoleQuotaEnv(t)
	gatewayID := createSharedGateway(t, env.router, env.alice)
	frptest.RequireServerNotification(t, env.stream, "a1", gatewayID, 1)
	created := env.createAliceTunnel(t, gatewayID, &pb.CreateConsoleTunnelRequest{
		Name: "purchase-tunnel", QuotaBytes: defs.ByteMB, BandwidthLimitMbps: 1,
	})
	tunnelID := created.GetId()

	// 模拟周期配额用尽被自动阻断。
	blockedAt := time.Now().UTC()
	require.NoError(t, env.db.Model(&models.FRPClientProxy{}).Where("frp_client_proxy_id = ?", tunnelID).Updates(map[string]any{
		"quota_cycle_used_out_bytes": defs.ByteMB,
		"package_balance_bytes":      0,
		"quota_blocked":              true,
		"quota_blocked_at":           blockedAt,
	}).Error)
	proxyBefore := models.FRPClientProxy{}
	require.NoError(t, env.db.First(&proxyBefore, "frp_client_proxy_id = ?", tunnelID).Error)
	clientBefore := models.FRPClient{}
	require.NoError(t, env.db.First(&clientBefore, "frp_client_id = ?", proxyBefore.FRPClientID).Error)

	// 他人隧道购买被拒绝；参数错误被拒绝。
	require.NotEqual(t, 200, consolePost(t, env.router, env.bob, "/tunnels/traffic-packages/purchase", &pb.PurchaseConsoleTrafficPackageRequest{
		TunnelId: tunnelID, PackageId: "1gb",
	}, nil))
	require.NotEqual(t, 200, consolePost(t, env.router, env.alice, "/tunnels/traffic-packages/purchase", &pb.PurchaseConsoleTrafficPackageRequest{
		TunnelId: tunnelID, PackageBytes: 100,
	}, nil))
	require.NotEqual(t, 200, consolePost(t, env.router, env.alice, "/tunnels/traffic-packages/purchase", &pb.PurchaseConsoleTrafficPackageRequest{
		TunnelId: tunnelID, PackageId: "99tb",
	}, nil))
	require.NotEqual(t, 200, consolePost(t, env.router, env.alice, "/tunnels/traffic-packages/purchase", &pb.PurchaseConsoleTrafficPackageRequest{
		PackageId: "1gb",
	}, nil))

	// 购买预设档位 1GB：立即到账、解除阻断、通知 Agent 并提示支付未接入。
	purchased := &pb.PurchaseConsoleTrafficPackageResponse{}
	require.Equal(t, 200, consolePost(t, env.router, env.alice, "/tunnels/traffic-packages/purchase", &pb.PurchaseConsoleTrafficPackageRequest{
		TunnelId: tunnelID, PackageId: "1GB",
	}, purchased))
	require.Contains(t, purchased.GetMessage(), "支付尚未接入")
	require.Contains(t, purchased.GetMessage(), "已自动恢复")
	tunnel := purchased.GetTunnel()
	require.EqualValues(t, defs.ByteGB, tunnel.GetPackageBalanceBytes())
	require.False(t, tunnel.GetQuotaBlocked())
	require.False(t, tunnel.GetStopped())
	require.EqualValues(t, 0, tunnel.GetQuotaBlockedAt())
	require.EqualValues(t, defs.ByteGB, tunnel.GetQuotaRemainingBytes())
	require.EqualValues(t, defs.ByteMB, tunnel.GetQuotaCycleUsedOutBytes())
	require.NotEqual(t, "stopped", tunnel.GetStatusKind())
	frptest.RequireClientNotification(t, env.stream, "a1", clientBefore.FRPClientID, clientBefore.Version+1)

	var packages []models.TunnelTrafficPackage
	require.NoError(t, env.db.Find(&packages).Error)
	require.Len(t, packages, 1)
	require.Equal(t, tunnelID, packages[0].ProxyID)
	require.EqualValues(t, defs.ByteGB, packages[0].Bytes)
	require.Equal(t, defs.TrafficPackageSourceConsolePurchase, packages[0].Source)
	require.Equal(t, 1, packages[0].OperatorUserID)
	require.Equal(t, 1, packages[0].TenantID)
	require.Equal(t, 1, packages[0].OwnerUserID)

	// 支持按字节数购买任意正数：2MB 再次到账且不重复发送恢复通知。
	second := &pb.PurchaseConsoleTrafficPackageResponse{}
	require.Equal(t, 200, consolePost(t, env.router, env.alice, "/tunnels/traffic-packages/purchase", &pb.PurchaseConsoleTrafficPackageRequest{
		TunnelId: tunnelID, PackageBytes: 2 * defs.ByteMB,
	}, second))
	require.NotContains(t, second.GetMessage(), "已自动恢复")
	require.EqualValues(t, defs.ByteGB+2*defs.ByteMB, second.GetTunnel().GetPackageBalanceBytes())
	frptest.RequireNoNotification(t, env.stream)
	clientAfter := models.FRPClient{}
	require.NoError(t, env.db.First(&clientAfter, "frp_client_id = ?", proxyBefore.FRPClientID).Error)
	require.Equal(t, clientBefore.Version+1, clientAfter.Version)
}

func TestConsoleManualStopSeparatedFromQuotaBlocked(t *testing.T) {
	env := setupConsoleQuotaEnv(t)
	gatewayID := createSharedGateway(t, env.router, env.alice)
	frptest.RequireServerNotification(t, env.stream, "a1", gatewayID, 1)
	created := env.createAliceTunnel(t, gatewayID, &pb.CreateConsoleTunnelRequest{
		Name: "stop-separation", QuotaBytes: defs.ByteMB,
	})
	tunnelID := created.GetId()

	// 配额阻断但未手动停用：状态等同停止、quota_blocked=true、stopped=false。
	require.NoError(t, env.db.Model(&models.FRPClientProxy{}).Where("frp_client_proxy_id = ?", tunnelID).Updates(map[string]any{
		"quota_cycle_used_out_bytes": defs.ByteMB,
		"quota_blocked":              true,
		"quota_blocked_at":           time.Now().UTC(),
	}).Error)
	got := &pb.GetConsoleTunnelResponse{}
	require.Equal(t, 200, consolePost(t, env.router, env.alice, "/tunnels/get", &pb.GetConsoleTunnelRequest{Id: tunnelID}, got))
	require.Equal(t, "stopped", got.GetTunnel().GetStatusKind())
	require.True(t, got.GetTunnel().GetQuotaBlocked())
	require.False(t, got.GetTunnel().GetStopped())
	require.Greater(t, got.GetTunnel().GetQuotaBlockedAt(), int64(0))

	// 配额阻断状态下更新本地目标仍可用，且不丢失配额状态。
	updated := &pb.UpdateConsoleTunnelResponse{}
	require.Equal(t, 200, consolePost(t, env.router, env.alice, "/tunnels/update", &pb.UpdateConsoleTunnelRequest{
		Id: tunnelID, ExpectedVersion: got.GetTunnel().GetVersion(), LocalAddress: "127.0.0.2", LocalPort: 9090,
	}, updated))
	require.Equal(t, "127.0.0.2", updated.GetTunnel().GetLocalAddress())
	require.True(t, updated.GetTunnel().GetQuotaBlocked())
	require.EqualValues(t, defs.ByteMB, updated.GetTunnel().GetQuotaBytes())
	frptest.RequireClientNotification(t, env.stream, "a1", mustProxyClientID(t, env.db, tunnelID), updated.GetTunnel().GetVersion())

	// 手动启动只清 stopped，不清 quota_blocked，因此仍保持停止状态。
	started := &pb.SetConsoleTunnelStoppedResponse{}
	require.Equal(t, 200, consolePost(t, env.router, env.alice, "/tunnels/start", &pb.SetConsoleTunnelStoppedRequest{
		Id: tunnelID, ExpectedVersion: updated.GetTunnel().GetVersion(), Stopped: false,
	}, started))
	require.Equal(t, "stopped", started.GetTunnel().GetStatusKind())
	require.True(t, started.GetTunnel().GetQuotaBlocked())
	require.False(t, started.GetTunnel().GetStopped())
	frptest.RequireClientNotification(t, env.stream, "a1", mustProxyClientID(t, env.db, tunnelID), started.GetTunnel().GetVersion())

	// 手动停用后再购买流量包：清除 quota_blocked 但保持 stopped，不通知 Agent。
	stopped := &pb.SetConsoleTunnelStoppedResponse{}
	require.Equal(t, 200, consolePost(t, env.router, env.alice, "/tunnels/stop", &pb.SetConsoleTunnelStoppedRequest{
		Id: tunnelID, ExpectedVersion: started.GetTunnel().GetVersion(), Stopped: true,
	}, stopped))
	require.Equal(t, "stopped", stopped.GetTunnel().GetStatusKind())
	require.True(t, stopped.GetTunnel().GetStopped())
	require.True(t, stopped.GetTunnel().GetQuotaBlocked())
	frptest.RequireClientNotification(t, env.stream, "a1", mustProxyClientID(t, env.db, tunnelID), stopped.GetTunnel().GetVersion())

	purchased := &pb.PurchaseConsoleTrafficPackageResponse{}
	require.Equal(t, 200, consolePost(t, env.router, env.alice, "/tunnels/traffic-packages/purchase", &pb.PurchaseConsoleTrafficPackageRequest{
		TunnelId: tunnelID, PackageId: "1gb",
	}, purchased))
	require.NotContains(t, purchased.GetMessage(), "已自动恢复")
	require.Equal(t, "stopped", purchased.GetTunnel().GetStatusKind())
	require.False(t, purchased.GetTunnel().GetQuotaBlocked())
	require.True(t, purchased.GetTunnel().GetStopped())
	require.EqualValues(t, defs.ByteGB, purchased.GetTunnel().GetPackageBalanceBytes())
	frptest.RequireNoNotification(t, env.stream)

	// 手动恢复后真正恢复运行（等待设备上线状态）。
	resumed := &pb.SetConsoleTunnelStoppedResponse{}
	require.Equal(t, 200, consolePost(t, env.router, env.alice, "/tunnels/start", &pb.SetConsoleTunnelStoppedRequest{
		Id: tunnelID, ExpectedVersion: purchased.GetTunnel().GetVersion(), Stopped: false,
	}, resumed))
	require.False(t, resumed.GetTunnel().GetStopped())
	require.False(t, resumed.GetTunnel().GetQuotaBlocked())
	require.NotEqual(t, "stopped", resumed.GetTunnel().GetStatusKind())
	frptest.RequireClientNotification(t, env.stream, "a1", mustProxyClientID(t, env.db, tunnelID), resumed.GetTunnel().GetVersion())
}

func mustProxyClientID(t *testing.T, db *gorm.DB, proxyID string) string {
	t.Helper()
	proxy := models.FRPClientProxy{}
	require.NoError(t, db.First(&proxy, "frp_client_proxy_id = ?", proxyID).Error)
	return proxy.FRPClientID
}
