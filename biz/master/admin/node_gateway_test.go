package admin_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/VaalaCat/frp-panel/defs"
	"github.com/VaalaCat/frp-panel/models"
	"github.com/VaalaCat/frp-panel/pb"
	v1 "github.com/fatedier/frp/pkg/config/v1"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"
	"gorm.io/datatypes"
)

func requireGatewayDefaults(t *testing.T, gateway map[string]any) {
	t.Helper()
	require.NotNil(t, gateway)
	require.NotEmpty(t, gateway["frpServerId"])
	require.Equal(t, []any{"tcp://127.0.0.1:7000"}, gateway["connectUrls"])
	require.Equal(t, "0.0.0.0", gateway["bindAddr"])
	require.EqualValues(t, 7000, numVal(t, gateway["bindPort"]))
	require.Equal(t, true, gateway["platformAuth"])
	require.Equal(t, true, gateway["sharingEnabled"])
	require.Equal(t, []any{"tcp", "udp"}, gateway["sharingProtocols"])
	require.EqualValues(t, 30000, numVal(t, gateway["sharingPortStart"]))
	require.EqualValues(t, 30999, numVal(t, gateway["sharingPortEnd"]))
	require.Equal(t, "structured", gateway["configMode"])
	require.Equal(t, "RUNNING", gateway["desiredState"])
}

func modelsServerConfig(bindAddr string, bindPort int) v1.ServerConfig {
	return v1.ServerConfig{BindAddr: bindAddr, BindPort: bindPort}
}

func TestAdminNodeCreateAutoDefaultGateway(t *testing.T) {
	env := newAdminTestEnv(t)
	adminToken := env.token(1)

	// 1. 手动新建节点自动创建默认网关并返回 gateway 摘要。
	httpCode, body := env.postJSON(t, adminToken, "/api/v2/admin/nodes/create",
		`{"name":"上海节点","code":"sh-gw","region":"华东","status":"online","remark":"默认网关"}`)
	requireJSONSuccess(t, httpCode, body)
	node := body["node"].(map[string]any)
	nodeID := node["id"].(string)
	gateway := node["gateway"].(map[string]any)
	requireGatewayDefaults(t, gateway)
	gatewayID := gateway["frpServerId"].(string)
	require.Equal(t, "上海节点-gateway", gateway["name"])

	var servers []models.FRPServer
	require.NoError(t, env.db.Where("agent_id = ?", nodeID).Find(&servers).Error)
	require.Len(t, servers, 1)
	server := servers[0]
	require.Equal(t, gatewayID, server.FRPServerID)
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
	require.Equal(t, 0, sharing.BandwidthMbps)
	require.Empty(t, sharing.Note)

	// 2. /frp/server/list 与 /admin/nodes/list、check、update、export 均返回网关信息。
	httpCode, listBody := env.postJSON(t, adminToken, "/api/v2/frp/server/list", `{"page":1,"pageSize":50}`)
	require.Equal(t, http.StatusOK, httpCode, fmt.Sprint(listBody))
	envelope := listBody["body"].(map[string]any)
	serversList := envelope["servers"].([]any)
	require.Len(t, serversList, 1)
	require.Equal(t, gatewayID, serversList[0].(map[string]any)["frp_server_id"])

	httpCode, body = env.postJSON(t, adminToken, "/api/v2/admin/nodes/list", `{"keyword":"sh-gw"}`)
	requireJSONSuccess(t, httpCode, body)
	require.EqualValues(t, 1, numVal(t, body["total"]))
	listed := body["nodes"].([]any)[0].(map[string]any)
	requireGatewayDefaults(t, listed["gateway"].(map[string]any))
	require.Equal(t, gatewayID, listed["gateway"].(map[string]any)["frpServerId"])

	httpCode, body = env.postJSON(t, adminToken, "/api/v2/admin/nodes/check", fmt.Sprintf(`{"id":"%s"}`, nodeID))
	requireJSONSuccess(t, httpCode, body)
	require.Equal(t, gatewayID, body["node"].(map[string]any)["gateway"].(map[string]any)["frpServerId"])

	httpCode, body = env.postJSON(t, adminToken, "/api/v2/admin/nodes/update",
		fmt.Sprintf(`{"id":"%s","name":"上海节点2","region":"华东","status":"online","remark":"更新"}`, nodeID))
	requireJSONSuccess(t, httpCode, body)
	require.Equal(t, gatewayID, body["node"].(map[string]any)["gateway"].(map[string]any)["frpServerId"])

	httpCode, body = env.postJSON(t, adminToken, "/api/v2/admin/nodes/export", `{"keyword":"sh-gw"}`)
	requireJSONSuccess(t, httpCode, body)
	content := body["content"].(string)
	require.Contains(t, content, "节点名称,标识,区域,状态,负载,隧道数,版本,更新时间")
	require.Contains(t, content, "上海节点-gateway")
	require.Contains(t, content, gatewayID)

	// 3. 公开节点接口返回共享网关 frp_server_id 且 shared=true。
	publicReq := httptest.NewRequest(http.MethodGet, "/api/v2/platform/public-nodes", nil)
	publicReq.Header.Set(defs.AuthorizationKey, "Bearer "+env.token(3))
	publicRec := httptest.NewRecorder()
	env.router.ServeHTTP(publicRec, publicReq)
	require.Equal(t, http.StatusOK, publicRec.Code, publicRec.Body.String())
	var publicEnvelope struct {
		Code int `json:"code"`
		Body struct {
			Nodes []struct {
				ID        string   `json:"id"`
				Name      string   `json:"name"`
				Shared    bool     `json:"shared"`
				Protocols []string `json:"protocols"`
				PortRange string   `json:"port_range"`
			} `json:"nodes"`
		} `json:"body"`
	}
	require.NoError(t, json.Unmarshal(publicRec.Body.Bytes(), &publicEnvelope))
	require.Equal(t, 200, publicEnvelope.Code, publicRec.Body.String())
	require.Len(t, publicEnvelope.Body.Nodes, 1)
	require.Equal(t, gatewayID, publicEnvelope.Body.Nodes[0].ID)
	require.True(t, publicEnvelope.Body.Nodes[0].Shared)
	require.Equal(t, []string{"tcp", "udp"}, publicEnvelope.Body.Nodes[0].Protocols)
	require.Equal(t, "30000-30999", publicEnvelope.Body.Nodes[0].PortRange)
}

func TestAdminNodeGatewayOverridesAndValidation(t *testing.T) {
	t.Run("valid overrides apply", func(t *testing.T) {
		env := newAdminTestEnv(t)
		body := `{
			"name":"覆盖节点",
			"gateway":{
				"gatewayName":"自定义网关",
				"connectUrls":["tcp://10.1.2.3:7001","kcp://10.1.2.3:7002"],
				"bindAddr":"127.0.0.1",
				"bindPort":7001,
				"sharingEnabled":false,
				"sharingProtocols":["udp"],
				"sharingPortStart":31000,
				"sharingPortEnd":31999,
				"accessHosts":["edge.example.com"]
			}
		}`
		httpCode, resp := env.postJSON(t, env.token(1), "/api/v2/admin/nodes/create", body)
		requireJSONSuccess(t, httpCode, resp)
		node := resp["node"].(map[string]any)
		gateway := node["gateway"].(map[string]any)
		require.Equal(t, "自定义网关", gateway["name"])
		require.Equal(t, []any{"tcp://10.1.2.3:7001", "kcp://10.1.2.3:7002"}, gateway["connectUrls"])
		require.Equal(t, "127.0.0.1", gateway["bindAddr"])
		require.EqualValues(t, 7001, numVal(t, gateway["bindPort"]))
		require.Equal(t, false, gateway["sharingEnabled"])
		require.Equal(t, []any{"udp"}, gateway["sharingProtocols"])
		require.EqualValues(t, 31000, numVal(t, gateway["sharingPortStart"]))
		require.EqualValues(t, 31999, numVal(t, gateway["sharingPortEnd"]))
		require.Equal(t, []any{"edge.example.com"}, gateway["accessHosts"])

		var stored models.FRPServer
		require.NoError(t, env.db.Where("agent_id = ?", node["id"]).First(&stored).Error)
		require.Equal(t, "自定义网关", stored.Name)
		require.Equal(t, "127.0.0.1", stored.ServerConfig.Data().BindAddr)
		require.Equal(t, 7001, stored.ServerConfig.Data().BindPort)
		require.False(t, stored.Sharing.Data().Enabled)
		require.Equal(t, []string{"edge.example.com"}, []string(stored.AccessHosts))

		// name 字段同样可覆盖名称；gateway_name 为空时使用 name。
		httpCode, resp = env.postJSON(t, env.token(1), "/api/v2/admin/nodes/create",
			`{"name":"名称覆盖","gateway":{"name":"来自name字段"}}`)
		requireJSONSuccess(t, httpCode, resp)
		require.Equal(t, "来自name字段", resp["node"].(map[string]any)["gateway"].(map[string]any)["name"])

		// 禁用共享 + 合法枚举/端口范围可以创建；显式网关名按 255 rune 截断；合法超长主机名（总长 253）可通过。
		longHost := strings.Repeat("a", 63) + "." + strings.Repeat("b", 63) + "." + strings.Repeat("c", 63) + "." + strings.Repeat("d", 57) + ".com"
		require.Len(t, longHost, 253)
		longName := strings.Repeat("长", 300)
		override := fmt.Sprintf(`{"name":"长主机与截断","gateway":{"gatewayName":%q,"sharingEnabled":false,"sharingProtocols":["http","https"],"sharingPortStart":31000,"sharingPortEnd":31999,"accessHosts":[%q]}}`, longName, longHost)
		httpCode, resp = env.postJSON(t, env.token(1), "/api/v2/admin/nodes/create", override)
		requireJSONSuccess(t, httpCode, resp)
		overrideNode := resp["node"].(map[string]any)
		overrideGateway := overrideNode["gateway"].(map[string]any)
		require.Equal(t, strings.Repeat("长", 255), overrideGateway["name"])
		require.Equal(t, 255, utf8.RuneCountInString(overrideGateway["name"].(string)))
		require.Equal(t, false, overrideGateway["sharingEnabled"])
		require.Equal(t, []any{"http", "https"}, overrideGateway["sharingProtocols"])
		require.EqualValues(t, 31000, numVal(t, overrideGateway["sharingPortStart"]))
		require.EqualValues(t, 31999, numVal(t, overrideGateway["sharingPortEnd"]))
		require.Equal(t, []any{longHost}, overrideGateway["accessHosts"])
		var storedOverride models.FRPServer
		require.NoError(t, env.db.Where("agent_id = ?", overrideNode["id"]).First(&storedOverride).Error)
		require.Equal(t, strings.Repeat("长", 255), storedOverride.Name)
		require.Equal(t, []string{longHost}, []string(storedOverride.AccessHosts))
	})

	t.Run("invalid overrides return 400 without creating node or gateway", func(t *testing.T) {
		env := newAdminTestEnv(t)
		adminToken := env.token(1)
		cases := []struct {
			name    string
			gateway string
		}{
			{"missing port url", `{"connectUrls":["tcp://127.0.0.1"]}`},
			{"unsupported scheme", `{"connectUrls":["http://127.0.0.1:7000"]}`},
			{"url path", `{"connectUrls":["tcp://127.0.0.1:7000/path"]}`},
			{"empty url", `{"connectUrls":[""]}`},
			{"duplicate url", `{"connectUrls":["tcp://127.0.0.1:7000","tcp://127.0.0.1:7000"]}`},
			{"invalid bind addr", `{"bindAddr":"not-an-ip"}`},
			{"bind port too large", `{"bindPort":65536}`},
			{"bind port negative", `{"bindPort":-1}`},
			{"sharing start after end", `{"sharingPortStart":40000}`},
			{"sharing end out of range", `{"sharingPortEnd":70000}`},
			{"sharing protocol unsupported", `{"sharingProtocols":["icmp"]}`},
			{"sharing http without vhost port", `{"sharingProtocols":["http"]}`},
			{"disabled sharing protocol unsupported", `{"sharingEnabled":false,"sharingProtocols":["icmp"]}`},
			{"disabled sharing start after end", `{"sharingEnabled":false,"sharingPortStart":40000}`},
			{"disabled sharing end before start", `{"sharingEnabled":false,"sharingPortEnd":100}`},
			{"disabled sharing port out of range", `{"sharingEnabled":false,"sharingPortStart":70000}`},
			{"access host wildcard", `{"accessHosts":["0.0.0.0"]}`},
			{"access host too long", fmt.Sprintf(`{"accessHosts":[%q]}`, strings.Repeat("a", 300)+".example.com")},
			{"access host label too long", fmt.Sprintf(`{"accessHosts":[%q]}`, strings.Repeat("a", 64)+".example.com")},
			{"access host invalid char", `{"accessHosts":["bad_host.example.com"]}`},
			{"access host leading hyphen", `{"accessHosts":["-bad.example.com"]}`},
			{"access host trailing hyphen", `{"accessHosts":["bad-.example.com"]}`},
			{"access host empty label", `{"accessHosts":["bad..example.com"]}`},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				payload := fmt.Sprintf(`{"name":"非法节点","gateway":%s}`, tc.gateway)
				httpCode, resp := env.postJSON(t, adminToken, "/api/v2/admin/nodes/create", payload)
				requireJSONStatus(t, httpCode, resp, http.StatusBadRequest, pb.RespCode_RESP_CODE_INVALID)
			})
		}
		var agentCount, serverCount int64
		require.NoError(t, env.db.Model(&models.Agent{}).Count(&agentCount).Error)
		require.NoError(t, env.db.Model(&models.FRPServer{}).Count(&serverCount).Error)
		require.EqualValues(t, 1, agentCount, "只有 frptest 初始化的 a1 节点")
		require.Zero(t, serverCount)
	})

	t.Run("long node name truncates default gateway name", func(t *testing.T) {
		env := newAdminTestEnv(t)
		nodeName := strings.Repeat("节", 250)
		payload := fmt.Sprintf(`{"name":%q,"region":"华东"}`, nodeName)
		httpCode, resp := env.postJSON(t, env.token(1), "/api/v2/admin/nodes/create", payload)
		requireJSONSuccess(t, httpCode, resp)
		gateway := resp["node"].(map[string]any)["gateway"].(map[string]any)
		name := gateway["name"].(string)
		require.Equal(t, 255, utf8.RuneCountInString(name))
		expected := string([]rune(nodeName)[:247]) + "-gateway"
		require.Equal(t, expected, name)
		require.True(t, strings.HasSuffix(name, "-gateway"))
	})
}

func TestAdminNodeDeleteHandlesDefaultGateway(t *testing.T) {
	env := newAdminTestEnv(t)
	adminToken := env.token(1)

	// 1. 无隧道依赖：删除节点同时删除其默认网关。
	httpCode, body := env.postJSON(t, adminToken, "/api/v2/admin/nodes/create", `{"name":"可删节点","region":"华东"}`)
	requireJSONSuccess(t, httpCode, body)
	nodeID := body["node"].(map[string]any)["id"].(string)
	gatewayID := body["node"].(map[string]any)["gateway"].(map[string]any)["frpServerId"].(string)
	httpCode, body = env.postJSON(t, adminToken, "/api/v2/admin/nodes/delete", fmt.Sprintf(`{"id":"%s"}`, nodeID))
	requireJSONSuccess(t, httpCode, body)
	var agentCount, serverCount int64
	require.NoError(t, env.db.Model(&models.Agent{}).Where("agent_id = ?", nodeID).Count(&agentCount).Error)
	require.NoError(t, env.db.Model(&models.FRPServer{}).Where("frp_server_id = ?", gatewayID).Count(&serverCount).Error)
	require.Zero(t, agentCount)
	require.Zero(t, serverCount)

	// 2. 网关被 frp_clients.frp_server_id 引用：409，节点与网关都保留。
	httpCode, body = env.postJSON(t, adminToken, "/api/v2/admin/nodes/create", `{"name":"占用节点","region":"华东"}`)
	requireJSONSuccess(t, httpCode, body)
	nodeID = body["node"].(map[string]any)["id"].(string)
	gatewayID = body["node"].(map[string]any)["gateway"].(map[string]any)["frpServerId"].(string)
	require.NoError(t, env.db.Create(&models.FRPClient{
		FRPClientID: "tunnel-client", Name: "tunnel-client", TenantID: 1, OwnerUserID: 1,
		AgentID: proto.String("a1"), FRPServerID: proto.String(gatewayID), Version: 1,
	}).Error)
	httpCode, body = env.postJSON(t, adminToken, "/api/v2/admin/nodes/delete", fmt.Sprintf(`{"id":"%s"}`, nodeID))
	requireJSONStatus(t, httpCode, body, http.StatusConflict, pb.RespCode_RESP_CODE_HAS_DEPENDENTS)
	require.NoError(t, env.db.Model(&models.Agent{}).Where("agent_id = ?", nodeID).Count(&agentCount).Error)
	require.EqualValues(t, 1, agentCount)
	require.NoError(t, env.db.Model(&models.FRPServer{}).Where("frp_server_id = ?", gatewayID).Count(&serverCount).Error)
	require.EqualValues(t, 1, serverCount)
	require.NoError(t, env.db.Where("frp_client_id = ?", "tunnel-client").Delete(&models.FRPClient{}).Error)
	httpCode, body = env.postJSON(t, adminToken, "/api/v2/admin/nodes/delete", fmt.Sprintf(`{"id":"%s"}`, nodeID))
	requireJSONSuccess(t, httpCode, body)
}

func TestAdminNodeGatewayEnsureIdempotentAndPermissions(t *testing.T) {
	env := newAdminTestEnv(t)
	adminToken := env.token(1)

	// 1. 新建节点已有默认网关：ensure 不新增，返回同一个网关。
	httpCode, body := env.postJSON(t, adminToken, "/api/v2/admin/nodes/create", `{"name":"已有网关节点","region":"华东"}`)
	requireJSONSuccess(t, httpCode, body)
	nodeID := body["node"].(map[string]any)["id"].(string)
	gatewayID := body["node"].(map[string]any)["gateway"].(map[string]any)["frpServerId"].(string)
	httpCode, body = env.postJSON(t, adminToken, "/api/v2/admin/nodes/gateway/ensure", fmt.Sprintf(`{"id":"%s"}`, nodeID))
	requireJSONSuccess(t, httpCode, body)
	require.Equal(t, false, body["created"])
	require.Equal(t, gatewayID, body["gateway"].(map[string]any)["frpServerId"])
	require.Equal(t, gatewayID, body["node"].(map[string]any)["gateway"].(map[string]any)["frpServerId"])

	// 2. 已有节点无网关：补建 1 个默认网关；再次调用返回同一个且仍只有 1 个。
	legacyID := "legacy-node"
	require.NoError(t, env.db.Create(&models.Agent{
		AgentID: legacyID, Name: "老节点", TenantID: 1, OwnerUserID: 1, Secret: "legacy-secret",
		DesiredState: pb.AgentDesiredState_AGENT_DESIRED_STATE_RUNNING, Version: 1,
	}).Error)
	httpCode, body = env.postJSON(t, adminToken, "/api/v2/admin/nodes/gateway/ensure", fmt.Sprintf(`{"id":"%s"}`, legacyID))
	requireJSONSuccess(t, httpCode, body)
	require.Equal(t, true, body["created"])
	legacyGateway := body["gateway"].(map[string]any)
	requireGatewayDefaults(t, legacyGateway)
	require.Equal(t, "老节点-gateway", legacyGateway["name"])
	legacyGatewayID := legacyGateway["frpServerId"].(string)
	var count int64
	require.NoError(t, env.db.Model(&models.FRPServer{}).Where("agent_id = ?", legacyID).Count(&count).Error)
	require.EqualValues(t, 1, count)
	httpCode, body = env.postJSON(t, adminToken, "/api/v2/admin/nodes/gateway/ensure", fmt.Sprintf(`{"id":"%s"}`, legacyID))
	requireJSONSuccess(t, httpCode, body)
	require.Equal(t, false, body["created"])
	require.Equal(t, legacyGatewayID, body["gateway"].(map[string]any)["frpServerId"])
	require.NoError(t, env.db.Model(&models.FRPServer{}).Where("agent_id = ?", legacyID).Count(&count).Error)
	require.EqualValues(t, 1, count)

	// 3. 已有手动网关：ensure 不新增不改写，返回已有网关。
	manualID := "manual-node"
	require.NoError(t, env.db.Create(&models.Agent{
		AgentID: manualID, Name: "手动节点", TenantID: 1, OwnerUserID: 1, Secret: "manual-secret",
		DesiredState: pb.AgentDesiredState_AGENT_DESIRED_STATE_RUNNING, Version: 1,
	}).Error)
	agentKey := manualID
	require.NoError(t, env.db.Create(&models.FRPServer{
		FRPServerID: "manual-gw", Name: "手动网关", TenantID: 1, OwnerUserID: 1,
		AgentID: &agentKey, PlatformAuth: true, ConfigMode: models.FRPConfigModeStructured,
		ConfigFormat: pb.FRPConfigFormat_FRP_CONFIG_FORMAT_JSON,
		DesiredState: pb.FRPDesiredState_FRP_DESIRED_STATE_RUNNING, Version: 1,
		ConnectURLs:  datatypes.JSONSlice[string]{"tcp://manual.example.com:7000"},
		ServerConfig: datatypes.NewJSONType(modelsServerConfig("0.0.0.0", 7000)),
	}).Error)
	httpCode, body = env.postJSON(t, adminToken, "/api/v2/admin/nodes/gateway/ensure", fmt.Sprintf(`{"id":"%s"}`, manualID))
	requireJSONSuccess(t, httpCode, body)
	require.Equal(t, false, body["created"])
	require.Equal(t, "manual-gw", body["gateway"].(map[string]any)["frpServerId"])
	require.Equal(t, "手动网关", body["gateway"].(map[string]any)["name"])
	require.NoError(t, env.db.Model(&models.FRPServer{}).Where("agent_id = ?", manualID).Count(&count).Error)
	require.EqualValues(t, 1, count)

	// 4. 权限：ops_admin 有 update 可调用；auditor/普通用户 403。
	httpCode, body = env.postJSON(t, env.token(2), "/api/v2/admin/nodes/gateway/ensure", fmt.Sprintf(`{"id":"%s"}`, legacyID))
	requireJSONSuccess(t, httpCode, body)
	require.Equal(t, legacyGatewayID, body["gateway"].(map[string]any)["frpServerId"])
	for _, token := range []string{env.token(4), env.token(3)} {
		httpCode, body = env.postJSON(t, token, "/api/v2/admin/nodes/gateway/ensure", fmt.Sprintf(`{"id":"%s"}`, legacyID))
		requireJSONStatus(t, httpCode, body, http.StatusForbidden, pb.RespCode_RESP_CODE_FORBIDDEN)
	}
	httpCode, body = env.postJSON(t, adminToken, "/api/v2/admin/nodes/gateway/ensure", `{"id":"missing-node"}`)
	requireJSONStatus(t, httpCode, body, http.StatusNotFound, pb.RespCode_RESP_CODE_NOT_FOUND)
	require.NoError(t, env.db.Create(&models.Agent{
		AgentID: "invalid-opts-node", Name: "非法参数节点", TenantID: 1, OwnerUserID: 1, Secret: "secret",
		DesiredState: pb.AgentDesiredState_AGENT_DESIRED_STATE_RUNNING, Version: 1,
	}).Error)
	httpCode, body = env.postJSON(t, adminToken, "/api/v2/admin/nodes/gateway/ensure",
		`{"id":"invalid-opts-node","gateway":{"bindPort":70000}}`)
	requireJSONStatus(t, httpCode, body, http.StatusBadRequest, pb.RespCode_RESP_CODE_INVALID)
	require.NoError(t, env.db.Model(&models.FRPServer{}).Where("agent_id = ?", "invalid-opts-node").Count(&count).Error)
	require.Zero(t, count)
}

func TestAdminOptionsGatewaysAndDomainsMetadata(t *testing.T) {
	env := newAdminTestEnv(t)
	adminToken := env.token(1)

	// 新建带默认网关的节点（共享）。
	httpCode, body := env.postJSON(t, adminToken, "/api/v2/admin/nodes/create", `{"name":"选项节点","region":"华东"}`)
	requireJSONSuccess(t, httpCode, body)
	optionNodeID := body["node"].(map[string]any)["id"].(string)
	gatewayID := body["node"].(map[string]any)["gateway"].(map[string]any)["frpServerId"].(string)

	// 普通用户设备（无网关）仍可出现在 nodes 选项中。
	devicePayload := `{"name":"bob-laptop"}`
	deviceReq := httptest.NewRequest(http.MethodPost, "/api/v2/console/devices/create", strings.NewReader(devicePayload))
	deviceReq.Header.Set("Content-Type", "application/json")
	deviceReq.Header.Set(defs.AuthorizationKey, "Bearer "+env.token(3))
	deviceRec := httptest.NewRecorder()
	env.router.ServeHTTP(deviceRec, deviceReq)
	require.Equal(t, http.StatusOK, deviceRec.Code, deviceRec.Body.String())

	// 域名：一条待验证、一条已验证并绑定目标用户。
	httpCode, body = env.postJSON(t, adminToken, "/api/v2/admin/domains/create", `{"hostname":"pending.example.com","userId":"3"}`)
	requireJSONSuccess(t, httpCode, body)
	httpCode, body = env.postJSON(t, adminToken, "/api/v2/admin/domains/create", `{"hostname":"verified.example.com","userId":"3"}`)
	requireJSONSuccess(t, httpCode, body)
	verifiedID := body["domain"].(map[string]any)["id"].(string)
	require.NoError(t, env.db.Model(&models.UserDomain{}).Where("domain_id = ?", verifiedID).Update("verify_status", models.DomainVerifyVerified).Error)

	httpCode, body = env.postJSON(t, adminToken, "/api/v2/admin/options/get", `{}`)
	requireJSONSuccess(t, httpCode, body)
	gateways := body["gateways"].([]any)
	require.NotEmpty(t, gateways)
	var found map[string]any
	for _, raw := range gateways {
		item := raw.(map[string]any)
		if item["id"] == gatewayID {
			found = item
		}
	}
	require.NotNil(t, found)
	require.Equal(t, "选项节点-gateway", found["name"])
	require.Equal(t, "选项节点", found["nodeName"])
	require.Equal(t, true, found["shared"])
	require.Equal(t, []any{"tcp", "udp"}, found["protocols"])
	require.EqualValues(t, 30000, numVal(t, found["portRangeStart"]))
	require.EqualValues(t, 30999, numVal(t, found["portRangeEnd"]))
	require.Equal(t, []any{"tcp://127.0.0.1:7000"}, found["connectUrls"])
	require.Equal(t, "0.0.0.0", found["bindAddr"])
	require.EqualValues(t, 7000, numVal(t, found["bindPort"]))

	// 旧 nodes 字段保持 Agent 列表。
	nodeIDs := map[string]bool{}
	for _, raw := range body["nodes"].([]any) {
		nodeIDs[raw.(map[string]any)["id"].(string)] = true
	}
	require.True(t, nodeIDs["a1"])
	require.True(t, nodeIDs[optionNodeID])
	require.Len(t, nodeIDs, 3, "a1 + 选项节点 + bob-laptop 设备")

	// domains 补充 owner/verified/bound 字段，并支持按用户与已验证过滤。
	domainsByHost := map[string]map[string]any{}
	for _, raw := range body["domains"].([]any) {
		item := raw.(map[string]any)
		domainsByHost[item["hostname"].(string)] = item
	}
	require.Equal(t, "bob", domainsByHost["pending.example.com"]["userName"])
	require.EqualValues(t, 3, numVal(t, domainsByHost["pending.example.com"]["userId"]))
	require.Equal(t, "pending", domainsByHost["pending.example.com"]["verifyStatus"])
	require.Equal(t, false, domainsByHost["pending.example.com"]["verified"])
	require.Equal(t, false, domainsByHost["pending.example.com"]["bound"])
	require.Equal(t, "verified", domainsByHost["verified.example.com"]["verifyStatus"])
	require.Equal(t, true, domainsByHost["verified.example.com"]["verified"])

	httpCode, body = env.postJSON(t, adminToken, "/api/v2/admin/options/get", `{"userId":"3","onlyVerifiedDomains":true}`)
	requireJSONSuccess(t, httpCode, body)
	filtered := body["domains"].([]any)
	require.Len(t, filtered, 1)
	require.Equal(t, "verified.example.com", filtered[0].(map[string]any)["hostname"])
}

func TestAdminTunnelCreationUsesDefaultGateway(t *testing.T) {
	env := newAdminTestEnv(t)
	adminToken := env.token(1)

	// 新建节点自动带共享网关。
	httpCode, body := env.postJSON(t, adminToken, "/api/v2/admin/nodes/create", `{"name":"隧道节点","region":"华东"}`)
	requireJSONSuccess(t, httpCode, body)
	nodeID := body["node"].(map[string]any)["id"].(string)
	gatewayID := body["node"].(map[string]any)["gateway"].(map[string]any)["frpServerId"].(string)

	// 管理端选项返回网关 ID，可直接作为 nodeId 创建隧道。
	httpCode, optionsBody := env.postJSON(t, adminToken, "/api/v2/admin/options/get", `{}`)
	requireJSONSuccess(t, httpCode, optionsBody)
	var optionGatewayID string
	for _, raw := range optionsBody["gateways"].([]any) {
		item := raw.(map[string]any)
		if item["nodeId"] == nodeID {
			optionGatewayID = item["id"].(string)
		}
	}
	require.Equal(t, gatewayID, optionGatewayID)

	httpCode, body = env.postJSON(t, adminToken, "/api/v2/admin/tunnels/create",
		fmt.Sprintf(`{"name":"nas-web","protocol":"tcp","userId":"3","nodeId":"%s","localAddress":"127.0.0.1","localPort":8080,"idempotencyKey":"admin-default-gw-1"}`, optionGatewayID))
	requireJSONSuccess(t, httpCode, body)
	tunnel := body["tunnel"].(map[string]any)
	require.Equal(t, gatewayID, tunnel["nodeId"])
	require.Equal(t, "node_offline", tunnel["status"])
	require.Equal(t, "隧道节点-gateway", tunnel["nodeName"])

	// 普通用户控制台通过 public-nodes 的 id 也能创建隧道，NodeId=网关ID。
	publicReq := httptest.NewRequest(http.MethodGet, "/api/v2/platform/public-nodes", nil)
	publicReq.Header.Set(defs.AuthorizationKey, "Bearer "+env.token(3))
	publicRec := httptest.NewRecorder()
	env.router.ServeHTTP(publicRec, publicReq)
	require.Equal(t, http.StatusOK, publicRec.Code, publicRec.Body.String())
	var publicEnvelope struct {
		Body struct {
			Nodes []struct {
				ID     string `json:"id"`
				Shared bool   `json:"shared"`
			} `json:"nodes"`
		} `json:"body"`
	}
	require.NoError(t, json.Unmarshal(publicRec.Body.Bytes(), &publicEnvelope))
	require.Len(t, publicEnvelope.Body.Nodes, 1)
	publicNodeID := publicEnvelope.Body.Nodes[0].ID
	require.Equal(t, gatewayID, publicNodeID)
	require.True(t, publicEnvelope.Body.Nodes[0].Shared)

	deviceResp := &pb.CreateConsoleDeviceResponse{}
	require.Equal(t, http.StatusOK, env.postProto(t, env.token(3), "/api/v2/console/devices/create",
		&pb.CreateConsoleDeviceRequest{Name: "bob-console-device"}, deviceResp))
	deviceID := deviceResp.GetDevice().GetAgentId()
	require.NotEmpty(t, deviceID)
	consoleResp := &pb.CreateConsoleTunnelResponse{}
	require.Equal(t, http.StatusOK, env.postProto(t, env.token(3), "/api/v2/console/tunnels/create",
		&pb.CreateConsoleTunnelRequest{
			Name: "console-tunnel", Protocol: "tcp", DeviceId: deviceID, NodeId: publicNodeID,
			LocalAddress: "127.0.0.1", LocalPort: 8081,
		}, consoleResp))
	require.Equal(t, gatewayID, consoleResp.GetTunnel().GetNodeId())
	require.Equal(t, "nodeOffline", consoleResp.GetTunnel().GetStatusKind())

	// 默认关闭共享的网关不可用于创建隧道。
	httpCode, body = env.postJSON(t, adminToken, "/api/v2/admin/nodes/create",
		`{"name":"非共享节点","region":"华东","gateway":{"sharingEnabled":false}}`)
	requireJSONSuccess(t, httpCode, body)
	unsharedGatewayID := body["node"].(map[string]any)["gateway"].(map[string]any)["frpServerId"].(string)
	httpCode, body = env.postJSON(t, adminToken, "/api/v2/admin/tunnels/create",
		fmt.Sprintf(`{"name":"blocked-tunnel","protocol":"tcp","userId":"3","nodeId":"%s","localAddress":"127.0.0.1","localPort":8082}`, unsharedGatewayID))
	requireJSONStatus(t, httpCode, body, http.StatusBadRequest, pb.RespCode_RESP_CODE_INVALID)
	_, msg := jsonStatus(t, body)
	require.Contains(t, msg, "shared gateway is not available")
}
