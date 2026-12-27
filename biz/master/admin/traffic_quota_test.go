package admin_test

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/VaalaCat/frp-panel/defs"
	"github.com/VaalaCat/frp-panel/models"
	"github.com/VaalaCat/frp-panel/pb"
	"github.com/stretchr/testify/require"
)

func TestAdminTunnelQuotaUpdateGrantAndPermissions(t *testing.T) {
	env := newAdminTestEnv(t)
	adminToken := env.token(1)
	gatewayID := createAdminSharedGateway(t, env)

	// 管理端创建带带宽与配额的隧道。
	httpCode, body := env.postJSON(t, adminToken, "/api/v2/admin/tunnels/create",
		fmt.Sprintf(`{"name":"quota-admin","protocol":"tcp","userId":"3","nodeId":"%s","localAddress":"127.0.0.1","localPort":8080,"bandwidthLimitMbps":5,"quotaBytes":%d}`, gatewayID, defs.ByteGB))
	requireJSONSuccess(t, httpCode, body)
	tunnel := body["tunnel"].(map[string]any)
	tunnelID := tunnel["id"].(string)
	require.EqualValues(t, 5, numVal(t, tunnel["bandwidthLimitMbps"]))
	require.EqualValues(t, defs.ByteGB, numVal(t, tunnel["quotaBytes"]))
	require.False(t, tunnel["quotaUnlimited"].(bool))
	require.False(t, tunnel["quotaBlocked"].(bool))
	require.EqualValues(t, defs.ByteGB, numVal(t, tunnel["quotaRemainingBytes"]))
	require.Greater(t, numVal(t, tunnel["quotaCycleStartedAt"]), int64(0))
	require.EqualValues(t, int64(30*24*time.Hour/time.Millisecond), numVal(t, tunnel["quotaCycleEndsAt"])-numVal(t, tunnel["quotaCycleStartedAt"]))
	version := numVal(t, tunnel["version"])

	// 扩展既有更新接口仅更新带宽与配额（无需提供本地地址端口）。
	httpCode, body = env.postJSON(t, adminToken, "/api/v2/admin/tunnels/update",
		fmt.Sprintf(`{"id":"%s","bandwidthLimitMbps":10,"quotaBytes":%d}`, tunnelID, 2*defs.ByteGB))
	requireJSONSuccess(t, httpCode, body)
	tunnel = body["tunnel"].(map[string]any)
	require.EqualValues(t, 10, numVal(t, tunnel["bandwidthLimitMbps"]))
	require.EqualValues(t, 2*defs.ByteGB, numVal(t, tunnel["quotaBytes"]))
	require.EqualValues(t, 2*defs.ByteGB, numVal(t, tunnel["quotaRemainingBytes"]))
	require.Equal(t, version+1, numVal(t, tunnel["version"]))
	version = numVal(t, tunnel["version"])

	// 非法参数被拒绝。
	httpCode, body = env.postJSON(t, adminToken, "/api/v2/admin/tunnels/update",
		fmt.Sprintf(`{"id":"%s","bandwidthLimitMbps":1001}`, tunnelID))
	requireJSONStatus(t, httpCode, body, http.StatusBadRequest, pb.RespCode_RESP_CODE_INVALID)
	httpCode, body = env.postJSON(t, adminToken, "/api/v2/admin/tunnels/update",
		fmt.Sprintf(`{"id":"%s","quotaBytes":123}`, tunnelID))
	requireJSONStatus(t, httpCode, body, http.StatusBadRequest, pb.RespCode_RESP_CODE_INVALID)
	httpCode, body = env.postJSON(t, adminToken, "/api/v2/admin/tunnels/update",
		fmt.Sprintf(`{"id":"%s"}`, tunnelID))
	requireJSONStatus(t, httpCode, body, http.StatusBadRequest, pb.RespCode_RESP_CODE_INVALID)

	// 既有本地目标更新行为保持不变。
	httpCode, body = env.postJSON(t, adminToken, "/api/v2/admin/tunnels/update",
		fmt.Sprintf(`{"id":"%s","expectedVersion":"0","localAddress":"127.0.0.2","localPort":9090}`, tunnelID))
	requireJSONSuccess(t, httpCode, body)
	tunnel = body["tunnel"].(map[string]any)
	require.Equal(t, "127.0.0.2", tunnel["localAddress"])
	require.EqualValues(t, 9090, numVal(t, tunnel["localPort"]))
	require.EqualValues(t, 10, numVal(t, tunnel["bandwidthLimitMbps"]))
	require.EqualValues(t, 2*defs.ByteGB, numVal(t, tunnel["quotaBytes"]))

	// 模拟配额用尽被阻断：列表返回新字段且状态为 stopped。
	blockedAt := time.Now().UTC()
	require.NoError(t, env.db.Model(&models.FRPClientProxy{}).Where("frp_client_proxy_id = ?", tunnelID).Updates(map[string]any{
		"quota_cycle_used_out_bytes": 2 * defs.ByteGB,
		"package_balance_bytes":      0,
		"quota_blocked":              true,
		"quota_blocked_at":           blockedAt,
	}).Error)
	httpCode, body = env.postJSON(t, adminToken, "/api/v2/admin/tunnels/list", `{"keyword":"quota-admin"}`)
	requireJSONSuccess(t, httpCode, body)
	require.EqualValues(t, 1, numVal(t, body["total"]))
	listed := body["tunnels"].([]any)[0].(map[string]any)
	require.Equal(t, "stopped", listed["status"])
	require.True(t, listed["quotaBlocked"].(bool))
	require.False(t, listed["stopped"].(bool))
	require.EqualValues(t, 2*defs.ByteGB, numVal(t, listed["quotaCycleUsedOutBytes"]))
	require.Greater(t, numVal(t, listed["quotaBlockedAt"]), int64(0))
	require.EqualValues(t, 0, numVal(t, listed["quotaRemainingBytes"]))

	// 权限：审计员只有查看权限，发放流量包返回 403。
	httpCode, body = env.postJSON(t, env.token(4), "/api/v2/admin/tunnels/traffic-packages/grant",
		fmt.Sprintf(`{"id":"%s","packageId":"1gb"}`, tunnelID))
	requireJSONStatus(t, httpCode, body, http.StatusForbidden, pb.RespCode_RESP_CODE_FORBIDDEN)

	// 管理员发放流量包：参数校验、立即到账、解除阻断并记录流水。
	httpCode, body = env.postJSON(t, adminToken, "/api/v2/admin/tunnels/traffic-packages/grant",
		fmt.Sprintf(`{"id":"%s","packageBytes":100}`, tunnelID))
	requireJSONStatus(t, httpCode, body, http.StatusBadRequest, pb.RespCode_RESP_CODE_INVALID)
	httpCode, body = env.postJSON(t, adminToken, "/api/v2/admin/tunnels/traffic-packages/grant",
		fmt.Sprintf(`{"id":"%s","packageId":"unknown"}`, tunnelID))
	requireJSONStatus(t, httpCode, body, http.StatusBadRequest, pb.RespCode_RESP_CODE_INVALID)

	httpCode, body = env.postJSON(t, adminToken, "/api/v2/admin/tunnels/traffic-packages/grant",
		fmt.Sprintf(`{"tunnelId":"%s","packageId":"1gb","note":"故障补偿"}`, tunnelID))
	requireJSONSuccess(t, httpCode, body)
	granted := body["tunnel"].(map[string]any)
	require.EqualValues(t, defs.ByteGB, numVal(t, granted["packageBalanceBytes"]))
	require.False(t, granted["quotaBlocked"].(bool))
	require.Equal(t, "pending_connect", granted["status"])
	require.Contains(t, body["message"].(string), "流量包已发放")
	require.Contains(t, body["message"].(string), "已自动恢复")
	require.EqualValues(t, defs.ByteGB, numVal(t, granted["quotaRemainingBytes"]))
	require.Greater(t, numVal(t, granted["version"]), version)

	var packages []models.TunnelTrafficPackage
	require.NoError(t, env.db.Find(&packages).Error)
	require.Len(t, packages, 1)
	require.Equal(t, tunnelID, packages[0].ProxyID)
	require.EqualValues(t, defs.ByteGB, packages[0].Bytes)
	require.Equal(t, defs.TrafficPackageSourceAdmin, packages[0].Source)
	require.Equal(t, 1, packages[0].OperatorUserID)
	require.Equal(t, "故障补偿", packages[0].Note)
	require.Equal(t, 1, packages[0].TenantID)
	require.Equal(t, 3, packages[0].OwnerUserID)

	// 支持任意正字节数发放（2MB），不再产生恢复通知/状态转换。
	httpCode, body = env.postJSON(t, adminToken, "/api/v2/admin/tunnels/traffic-packages/grant",
		fmt.Sprintf(`{"frpClientProxyId":"%s","packageBytes":%d}`, tunnelID, 2*defs.ByteMB))
	requireJSONSuccess(t, httpCode, body)
	granted = body["tunnel"].(map[string]any)
	require.EqualValues(t, defs.ByteGB+2*defs.ByteMB, numVal(t, granted["packageBalanceBytes"]))
	require.NotContains(t, body["message"].(string), "已自动恢复")

	// 手动停用与配额停用分离：管理端启动不清 quota_blocked。
	httpCode, body = env.postJSON(t, adminToken, "/api/v2/admin/tunnels/toggle",
		fmt.Sprintf(`{"id":"%s","stopped":true}`, tunnelID))
	requireJSONSuccess(t, httpCode, body)
	require.Equal(t, "stopped", body["tunnel"].(map[string]any)["status"])
	require.True(t, body["tunnel"].(map[string]any)["stopped"].(bool))
	require.NoError(t, env.db.Model(&models.FRPClientProxy{}).Where("frp_client_proxy_id = ?", tunnelID).Updates(map[string]any{
		"quota_cycle_used_out_bytes": 2 * defs.ByteGB,
		"package_balance_bytes":      0,
		"quota_blocked":              true,
		"quota_blocked_at":           blockedAt,
	}).Error)
	httpCode, body = env.postJSON(t, adminToken, "/api/v2/admin/tunnels/toggle",
		fmt.Sprintf(`{"id":"%s","stopped":false}`, tunnelID))
	requireJSONSuccess(t, httpCode, body)
	require.Equal(t, "stopped", body["tunnel"].(map[string]any)["status"])
	require.False(t, body["tunnel"].(map[string]any)["stopped"].(bool))
	require.True(t, body["tunnel"].(map[string]any)["quotaBlocked"].(bool))
}
