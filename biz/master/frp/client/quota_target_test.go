package client_test

import (
	"encoding/json"
	"testing"
	"time"

	frpclient "github.com/VaalaCat/frp-panel/biz/master/frp/client"
	"github.com/VaalaCat/frp-panel/internal/testutil/frptest"
	"github.com/VaalaCat/frp-panel/models"
	"github.com/VaalaCat/frp-panel/pb"
	"github.com/VaalaCat/frp-panel/services/dao"
	"github.com/VaalaCat/frp-panel/services/frpconfig"
	v1 "github.com/fatedier/frp/pkg/config/v1"
	"github.com/stretchr/testify/require"
	"gorm.io/datatypes"
)

func TestPullFRPClientTargetAppliesBandwidthAndQuotaBlocked(t *testing.T) {
	stream := &frptest.NotificationStream{Sent: make(chan *pb.MasterMessage, 4)}
	ctx, user := frptest.NewContext(t, stream)
	agentID := "a1"
	client := &models.FRPClient{
		FRPClientID: "quota-client", Name: "quota-client", AgentID: &agentID,
		ConfigMode: models.FRPConfigModeStructured,
		CommonConfig: datatypes.NewJSONType(v1.ClientCommonConfig{
			User: "alice", ServerAddr: "frps.test", ServerPort: 7000,
		}),
		ConfigFormat: pb.FRPConfigFormat_FRP_CONFIG_FORMAT_JSON,
		DesiredState: pb.FRPDesiredState_FRP_DESIRED_STATE_RUNNING,
	}
	require.NoError(t, dao.NewMutation(ctx).CreateFRPClient(user, client))
	raw := []byte(`{"proxies":[{"name":"web","type":"tcp","localIP":"127.0.0.1","localPort":8080,"remotePort":18080,"transport":{"useCompression":true}}]}`)
	proxy := &models.FRPClientProxy{
		FRPClientProxyID: "quota-proxy", Name: "web", ProxyType: "tcp",
		RawConfig: raw, ConfigFormat: pb.FRPConfigFormat_FRP_CONFIG_FORMAT_JSON,
		BandwidthLimitMbps: 2,
	}
	_, err := dao.NewMutation(ctx).CreateFRPClientProxy(user, client.FRPClientID, 1, proxy)
	require.NoError(t, err)
	pull := func() *pb.PullFRPClientConfigResponse {
		t.Helper()
		resp, err := frpclient.PullFRPClientConfig(ctx, &pb.PullFRPClientConfigRequest{
			Base: &pb.AgentBase{AgentId: "a1", Secret: "secret"}, FrpClientId: client.FRPClientID,
		})
		require.NoError(t, err)
		return resp
	}

	// 带宽限制写入下发目标，保留其它 transport 字段且原始存储配置不被改写。
	pulled := pull()
	require.Len(t, pulled.Client.ProxyConfigs, 1)
	require.False(t, pulled.Client.ProxyConfigs[0].Stopped)
	var doc struct {
		Proxies []map[string]any `json:"proxies"`
	}
	require.NoError(t, json.Unmarshal(pulled.Client.ProxyConfigs[0].RawConfig, &doc))
	transport := doc.Proxies[0]["transport"].(map[string]any)
	require.Equal(t, "244.140625KB", transport["bandwidthLimit"])
	require.Equal(t, "client", transport["bandwidthLimitMode"])
	require.Equal(t, true, transport["useCompression"])
	parsed, result := frpconfig.ParseClientRaw(pulled.Client.ProxyConfigs[0].RawConfig)
	require.True(t, result.Valid, result.Errors)
	require.Len(t, parsed.Proxies, 1)
	require.EqualValues(t, 250000, parsed.Proxies[0].GetBaseConfig().Transport.BandwidthLimit.Bytes())
	stored := &models.FRPClientProxy{}
	require.NoError(t, ctx.GetApp().GetDBManager().GetDefaultDB().First(stored, "frp_client_proxy_id = ?", proxy.FRPClientProxyID).Error)
	require.NotContains(t, string(stored.RawConfig), "bandwidthLimit")

	// 配额阻断时下发给 Agent 的停止状态为 stopped（effective = stopped || quota_blocked），且运行配置移除该代理。
	blockedAt := time.Now().UTC()
	require.NoError(t, ctx.GetApp().GetDBManager().GetDefaultDB().Model(&models.FRPClientProxy{}).Where("frp_client_proxy_id = ?", proxy.FRPClientProxyID).Updates(map[string]any{
		"quota_blocked":    true,
		"quota_blocked_at": blockedAt,
	}).Error)
	pulled = pull()
	require.Len(t, pulled.Client.ProxyConfigs, 1)
	require.True(t, pulled.Client.ProxyConfigs[0].Stopped)
	built, err := frpclient.BuildFRPClientConfig(ctx, &pb.BuildFRPClientConfigRequest{FrpClientId: client.FRPClientID})
	require.NoError(t, err)
	parsedBuilt, validation := frpconfig.ParseClientRaw(built.Config)
	require.True(t, validation.Valid, validation.Errors)
	require.Empty(t, parsedBuilt.Proxies)
}
