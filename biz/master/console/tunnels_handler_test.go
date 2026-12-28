package console_test

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/VaalaCat/frp-panel/defs"
	"github.com/VaalaCat/frp-panel/pb"
	"github.com/VaalaCat/frp-panel/services/domainverifier"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"
)

func TestConsoleTunnelLifecycle(t *testing.T) {
	router, alice, bob := setupConsoleRouter(t)
	// 管理员 Alice 准备共享网关；普通用户 Bob 登记自己的设备并创建 TCP 隧道。
	gatewayID := createSharedGateway(t, router, alice)
	memberToken := bob
	created := &pb.CreateConsoleDeviceResponse{}
	require.Equal(t, 200, consolePost(t, router, memberToken, "/devices/create", &pb.CreateConsoleDeviceRequest{Name: "bob-laptop"}, created))
	deviceID := created.GetDevice().GetAgentId()

	tunnel := &pb.CreateConsoleTunnelResponse{}
	require.Equal(t, 200, consolePost(t, router, memberToken, "/tunnels/create", &pb.CreateConsoleTunnelRequest{
		Name: "nas-web", Protocol: "tcp", DeviceId: deviceID, NodeId: gatewayID,
		LocalAddress: "127.0.0.1", LocalPort: 8080, IdempotencyKey: "req-1",
	}, tunnel))
	id := tunnel.GetTunnel().GetId()
	require.NotEmpty(t, id)
	require.EqualValues(t, 30000, tunnel.GetTunnel().GetRemotePort())
	require.Equal(t, "bob-laptop", tunnel.GetTunnel().GetDeviceName())
	require.Equal(t, "edge", tunnel.GetTunnel().GetNodeName())
	require.Equal(t, "waitingDevice", tunnel.GetTunnel().GetStatusKind())

	// 相同幂等键重复提交返回同一隧道，不产生重复记录；同键不同参数则报错。
	retry := &pb.CreateConsoleTunnelResponse{}
	require.Equal(t, 200, consolePost(t, router, memberToken, "/tunnels/create", &pb.CreateConsoleTunnelRequest{
		Name: "nas-web", Protocol: "tcp", DeviceId: deviceID, NodeId: gatewayID,
		LocalAddress: "127.0.0.1", LocalPort: 8080, IdempotencyKey: "req-1",
	}, retry))
	require.Equal(t, id, retry.GetTunnel().GetId())
	require.NotEqual(t, 200, consolePost(t, router, memberToken, "/tunnels/create", &pb.CreateConsoleTunnelRequest{
		Name: "nas-web", Protocol: "tcp", DeviceId: deviceID, NodeId: gatewayID,
		LocalAddress: "127.0.0.1", LocalPort: 9999, IdempotencyKey: "req-1",
	}, nil))

	// 普通用户之间互相隔离：Bob 无法读取管理员创建的隧道。
	adminTunnel := &pb.CreateConsoleTunnelResponse{}
	require.Equal(t, 200, consolePost(t, router, alice, "/tunnels/create", &pb.CreateConsoleTunnelRequest{
		Name: "admin-web", Protocol: "tcp", DeviceId: "a1", NodeId: gatewayID,
		LocalAddress: "127.0.0.1", LocalPort: 8081,
	}, adminTunnel))
	require.NotEqual(t, 200, consolePost(t, router, bob, "/tunnels/get", &pb.GetConsoleTunnelRequest{Id: adminTunnel.GetTunnel().GetId()}, nil))

	// 版本冲突时更新被拒绝；正常更新本地目标。
	version := tunnel.GetTunnel().GetVersion()
	require.NotEqual(t, 200, consolePost(t, router, memberToken, "/tunnels/update", &pb.UpdateConsoleTunnelRequest{
		Id: id, ExpectedVersion: version + 9, LocalAddress: "127.0.0.2", LocalPort: 9090,
	}, nil))
	updated := &pb.UpdateConsoleTunnelResponse{}
	require.Equal(t, 200, consolePost(t, router, memberToken, "/tunnels/update", &pb.UpdateConsoleTunnelRequest{
		Id: id, ExpectedVersion: version, LocalAddress: "127.0.0.2", LocalPort: 9090,
	}, updated))
	require.Equal(t, "127.0.0.2", updated.GetTunnel().GetLocalAddress())
	require.EqualValues(t, 9090, updated.GetTunnel().GetLocalPort())

	// 管理员关闭共享后：仍可修改运行中存量隧道的本地目标；不能重新启用，但可停用与删除。
	closeSharing(t, router, alice)
	afterClose := &pb.UpdateConsoleTunnelResponse{}
	require.Equal(t, 200, consolePost(t, router, memberToken, "/tunnels/update", &pb.UpdateConsoleTunnelRequest{
		Id: id, ExpectedVersion: updated.GetTunnel().GetVersion(), LocalAddress: "127.0.0.3", LocalPort: 8088,
	}, afterClose))
	require.Equal(t, "127.0.0.3", afterClose.GetTunnel().GetLocalAddress())

	// 按运行状态筛选只返回匹配隧道。
	runningList := &pb.ListConsoleTunnelsResponse{}
	require.Equal(t, 200, consolePost(t, router, memberToken, "/tunnels/list", &pb.ListConsoleTunnelsRequest{Status: "waitingDevice"}, runningList))
	require.EqualValues(t, 1, runningList.GetTotal())
	emptyList := &pb.ListConsoleTunnelsResponse{}
	require.Equal(t, 200, consolePost(t, router, memberToken, "/tunnels/list", &pb.ListConsoleTunnelsRequest{Status: "failed"}, emptyList))
	require.EqualValues(t, 0, emptyList.GetTotal())

	stopped := &pb.SetConsoleTunnelStoppedResponse{}
	require.Equal(t, 200, consolePost(t, router, memberToken, "/tunnels/stop", &pb.SetConsoleTunnelStoppedRequest{
		Id: id, ExpectedVersion: afterClose.GetTunnel().GetVersion(), Stopped: true,
	}, stopped))
	require.Equal(t, "stopped", stopped.GetTunnel().GetStatusKind())
	require.NotEqual(t, 200, consolePost(t, router, memberToken, "/tunnels/start", &pb.SetConsoleTunnelStoppedRequest{
		Id: id, ExpectedVersion: stopped.GetTunnel().GetVersion(), Stopped: false,
	}, nil))
	require.Equal(t, 200, consolePost(t, router, memberToken, "/tunnels/delete", &pb.DeleteConsoleTunnelRequest{
		Id: id, ExpectedVersion: stopped.GetTunnel().GetVersion(),
	}, nil))
}

func TestConsoleHTTPSTunnelIdempotentRetryWithBoundDomain(t *testing.T) {
	router, alice, bob := setupConsoleRouter(t)
	stub := &stubDomainResolver{}
	original := domainverifier.DefaultResolver
	domainverifier.DefaultResolver = stub
	t.Cleanup(func() { domainverifier.DefaultResolver = original })
	gatewayID := createWebSharedGateway(t, router, alice)
	device := &pb.CreateConsoleDeviceResponse{}
	require.Equal(t, 200, consolePost(t, router, bob, "/devices/create", &pb.CreateConsoleDeviceRequest{Name: "bob-idem"}, device))
	deviceID := device.GetDevice().GetAgentId()
	domainID := registerVerifiedConsoleDomain(t, router, bob, "retry.example.com", stub)
	otherDomainID := registerVerifiedConsoleDomain(t, router, bob, "other.example.com", stub)

	req := &pb.CreateConsoleTunnelRequest{
		Name: "secure-retry", Protocol: "https", DeviceId: deviceID, NodeId: gatewayID,
		LocalAddress: "127.0.0.1", LocalPort: 8443, DomainId: domainID, IdempotencyKey: "https-key-1",
	}
	created := &pb.CreateConsoleTunnelResponse{}
	require.Equal(t, 200, consolePost(t, router, bob, "/tunnels/create", req, created))
	require.Equal(t, "https://retry.example.com:8443", created.GetTunnel().GetPublicUrl())

	// 网络重试携带相同幂等键与相同参数时，即使域名已绑定也应返回原隧道。
	retried := &pb.CreateConsoleTunnelResponse{}
	require.Equal(t, 200, consolePost(t, router, bob, "/tunnels/create", req, retried))
	require.Equal(t, created.GetTunnel().GetId(), retried.GetTunnel().GetId())

	// 同一幂等键但参数不同，或域名已绑定到其他隧道时仍应拒绝。
	changed := proto.Clone(req).(*pb.CreateConsoleTunnelRequest)
	changed.LocalPort = 9443
	require.NotEqual(t, 200, consolePost(t, router, bob, "/tunnels/create", changed, nil))
	otherDomain := proto.Clone(req).(*pb.CreateConsoleTunnelRequest)
	otherDomain.DomainId = otherDomainID
	require.NotEqual(t, 200, consolePost(t, router, bob, "/tunnels/create", otherDomain, nil))

	tunnels := &pb.ListConsoleTunnelsResponse{}
	require.Equal(t, 200, consolePost(t, router, bob, "/tunnels/list", &pb.ListConsoleTunnelsRequest{}, tunnels))
	require.Len(t, tunnels.GetTunnels(), 1)
	domains := &pb.ListConsoleDomainsResponse{}
	require.Equal(t, 200, consolePost(t, router, bob, "/domains/list", &pb.ListConsoleDomainsRequest{}, domains))
	require.Len(t, domains.GetDomains(), 2)
	for _, item := range domains.GetDomains() {
		if item.GetHostname() == "other.example.com" {
			require.Empty(t, item.GetBoundTunnelId())
		} else {
			require.Equal(t, created.GetTunnel().GetId(), item.GetBoundTunnelId())
		}
	}
}

func TestConsolePublicNodeIDCreatesTunnelAndFilters(t *testing.T) {
	router, alice, bob := setupConsoleRouter(t)
	gatewayID := createSharedGateway(t, router, alice)

	device := &pb.CreateConsoleDeviceResponse{}
	require.Equal(t, 200, consolePost(t, router, bob, "/devices/create", &pb.CreateConsoleDeviceRequest{Name: "bob-public-nas"}, device))
	deviceID := device.GetDevice().GetAgentId()

	// 控制台节点列表来自 public-nodes；其返回的 id 必须可直接用于创建隧道。
	nodeReq := httptest.NewRequest(http.MethodGet, "/api/v2/platform/public-nodes", nil)
	nodeReq.Header.Set(defs.AuthorizationKey, bob)
	nodeRes := httptest.NewRecorder()
	router.ServeHTTP(nodeRes, nodeReq)
	require.Equal(t, http.StatusOK, nodeRes.Code)
	var envelope struct {
		Code int `json:"code"`
		Body struct {
			Nodes []struct {
				ID     string `json:"id"`
				Name   string `json:"name"`
				Shared bool   `json:"shared"`
			} `json:"nodes"`
		} `json:"body"`
	}
	require.NoError(t, json.Unmarshal(nodeRes.Body.Bytes(), &envelope))
	require.Equal(t, 200, envelope.Code, nodeRes.Body.String())
	require.Len(t, envelope.Body.Nodes, 1)
	require.Equal(t, gatewayID, envelope.Body.Nodes[0].ID)
	require.True(t, envelope.Body.Nodes[0].Shared)

	publicNodeID := envelope.Body.Nodes[0].ID
	created := &pb.CreateConsoleTunnelResponse{}
	require.Equal(t, 200, consolePost(t, router, bob, "/tunnels/create", &pb.CreateConsoleTunnelRequest{
		Name: "public-node-tunnel", Protocol: "tcp", DeviceId: deviceID, NodeId: publicNodeID,
		LocalAddress: "127.0.0.1", LocalPort: 8080,
	}, created))
	tunnel := created.GetTunnel()
	require.NotEmpty(t, tunnel.GetId())
	require.Equal(t, gatewayID, tunnel.GetNodeId())

	// 隧道列表按节点过滤使用同一个 id。
	list := &pb.ListConsoleTunnelsResponse{}
	require.Equal(t, 200, consolePost(t, router, bob, "/tunnels/list", &pb.ListConsoleTunnelsRequest{NodeId: publicNodeID}, list))
	require.EqualValues(t, 1, list.GetTotal())
	require.Equal(t, tunnel.GetId(), list.GetTunnels()[0].GetId())
}

func TestConsoleHTTPSTunnelOnRawGateway(t *testing.T) {
	router, alice, bob := setupConsoleRouter(t)
	stub := &stubDomainResolver{}
	original := domainverifier.DefaultResolver
	domainverifier.DefaultResolver = stub
	t.Cleanup(func() { domainverifier.DefaultResolver = original })

	raw := base64.StdEncoding.EncodeToString([]byte(`{"bindPort":7000,"vhostHTTPSPort":8443}`))
	createReq := httptest.NewRequest(http.MethodPost, "/api/v2/frp/server/create", bytes.NewBufferString(`{
		"name":"raw-tls-edge","agent_id":"a1","platform_auth":true,"config_mode":1,"config_format":1,"desired_state":1,
		"connect_urls":["tcp://edge.example.com:7000"],"access_hosts":["edge.example.com"],
		"raw_config":"`+raw+`",
		"sharing":{"enabled":true,"protocols":["https"],"port_range_start":30000,"port_range_end":30010}
	}`))
	createReq.Header.Set("Content-Type", "application/json")
	createReq.Header.Set(defs.AuthorizationKey, alice)
	res := httptest.NewRecorder()
	router.ServeHTTP(res, createReq)
	require.Contains(t, res.Body.String(), `"code":200`, res.Body.String())
	var gw struct {
		Body struct {
			Server struct {
				ID string `json:"frp_server_id"`
			} `json:"server"`
		} `json:"body"`
	}
	require.NoError(t, json.Unmarshal(res.Body.Bytes(), &gw))

	device := &pb.CreateConsoleDeviceResponse{}
	require.Equal(t, 200, consolePost(t, router, bob, "/devices/create", &pb.CreateConsoleDeviceRequest{Name: "bob-raw"}, device))
	domainID := registerVerifiedConsoleDomain(t, router, bob, "raw.example.com", stub)
	tunnel := &pb.CreateConsoleTunnelResponse{}
	require.Equal(t, 200, consolePost(t, router, bob, "/tunnels/create", &pb.CreateConsoleTunnelRequest{
		Name: "raw-secure", Protocol: "https", DeviceId: device.GetDevice().GetAgentId(), NodeId: gw.Body.Server.ID,
		LocalAddress: "127.0.0.1", LocalPort: 9443, DomainId: domainID,
	}, tunnel))
	require.Equal(t, "https://raw.example.com:8443", tunnel.GetTunnel().GetPublicUrl())
}

func createSharedGateway(t *testing.T, router http.Handler, adminToken string) string {
	t.Helper()
	// 通过平台接口创建结构化共享网关（绑定到用户 1 的夹具节点 a1）。
	req := httptest.NewRequest(http.MethodPost, "/api/v2/frp/server/create", bytes.NewBufferString(`{
		"name":"edge","agent_id":"a1","platform_auth":true,"config_mode":2,"config_format":1,"desired_state":1,
		"connect_urls":["tcp://edge.example.com:7000"],"access_hosts":["edge.example.com"],"server_config_json":"eyJiaW5kUG9ydCI6NzAwMH0=",
		"sharing":{"enabled":true,"port_range_start":30000,"port_range_end":30010}
	}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(defs.AuthorizationKey, adminToken)
	res := httptest.NewRecorder()
	router.ServeHTTP(res, req)
	require.Contains(t, res.Body.String(), `"code":200`, res.Body.String())
	var body struct {
		Body struct {
			Server struct {
				ID string `json:"frp_server_id"`
			} `json:"server"`
		} `json:"body"`
	}
	require.NoError(t, json.Unmarshal(res.Body.Bytes(), &body))
	require.NotEmpty(t, body.Body.Server.ID)
	return body.Body.Server.ID
}

func closeSharing(t *testing.T, router http.Handler, adminToken string) {
	t.Helper()
	// 查询网关当前版本后关闭共享。
	req := httptest.NewRequest(http.MethodPost, "/api/v2/frp/server/list", bytes.NewBufferString(`{}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(defs.AuthorizationKey, adminToken)
	res := httptest.NewRecorder()
	router.ServeHTTP(res, req)
	var list struct {
		Body struct {
			Servers []struct {
				ID      string `json:"frp_server_id"`
				Version int64  `json:"version"`
			} `json:"servers"`
		} `json:"body"`
	}
	require.NoError(t, json.Unmarshal(res.Body.Bytes(), &list))
	require.NotEmpty(t, list.Body.Servers)
	srv := list.Body.Servers[0]
	payload := `{"frp_server_id":"` + srv.ID + `","expected_version":` + json.Number(fmt.Sprint(srv.Version)).String() + `,"sharing":{"enabled":false}}`
	upd := httptest.NewRequest(http.MethodPost, "/api/v2/frp/server/update", bytes.NewBufferString(payload))
	upd.Header.Set("Content-Type", "application/json")
	upd.Header.Set(defs.AuthorizationKey, adminToken)
	updRes := httptest.NewRecorder()
	router.ServeHTTP(updRes, upd)
	require.Contains(t, updRes.Body.String(), `"code":200`)
}

func createWebSharedGateway(t *testing.T, router http.Handler, adminToken string) string {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/v2/frp/server/create", bytes.NewBufferString(`{
		"name":"web-edge","agent_id":"a1","platform_auth":true,"config_mode":2,"config_format":1,"desired_state":1,
		"connect_urls":["tcp://edge.example.com:7000"],"access_hosts":["edge.example.com"],"server_config_json":"eyJiaW5kUG9ydCI6NzAwMCwidmhvc3RIVFRQUG9ydCI6ODAsInZob3N0SFRUUFNQb3J0Ijo4NDQzfQ==",
		"sharing":{"enabled":true,"protocols":["tcp","http","https"],"port_range_start":30000,"port_range_end":30010}
	}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(defs.AuthorizationKey, adminToken)
	res := httptest.NewRecorder()
	router.ServeHTTP(res, req)
	require.Contains(t, res.Body.String(), `"code":200`, res.Body.String())
	var body struct {
		Body struct {
			Server struct {
				ID string `json:"frp_server_id"`
			} `json:"server"`
		} `json:"body"`
	}
	require.NoError(t, json.Unmarshal(res.Body.Bytes(), &body))
	require.NotEmpty(t, body.Body.Server.ID)
	return body.Body.Server.ID
}

func registerVerifiedConsoleDomain(t *testing.T, router http.Handler, token, hostname string, stub *stubDomainResolver) string {
	t.Helper()
	created := &pb.CreateConsoleDomainResponse{}
	require.Equal(t, 200, consolePost(t, router, token, "/domains/create", &pb.CreateConsoleDomainRequest{Hostname: hostname}, created))
	stub.txt = []string{"frp-verify=" + created.GetDomain().GetTxtToken()}
	require.Equal(t, 200, consolePost(t, router, token, "/domains/verify", &pb.VerifyConsoleDomainRequest{Id: created.GetDomain().GetId()}, nil))
	return created.GetDomain().GetId()
}

func TestConsoleHTTPTunnelDomainValidationAndStandardURL(t *testing.T) {
	router, alice, bob := setupConsoleRouter(t)
	stub := &stubDomainResolver{}
	original := domainverifier.DefaultResolver
	domainverifier.DefaultResolver = stub
	t.Cleanup(func() { domainverifier.DefaultResolver = original })
	gatewayID := createWebSharedGateway(t, router, alice)

	device := &pb.CreateConsoleDeviceResponse{}
	require.Equal(t, 200, consolePost(t, router, bob, "/devices/create", &pb.CreateConsoleDeviceRequest{Name: "bob-web"}, device))
	deviceID := device.GetDevice().GetAgentId()
	pending := &pb.CreateConsoleDomainResponse{}
	require.Equal(t, 200, consolePost(t, router, bob, "/domains/create", &pb.CreateConsoleDomainRequest{Hostname: "app.example.com"}, pending))

	// HTTP/HTTPS 必须提供 domain_id；未验证域名与他人的域名均不可绑定。
	require.NotEqual(t, 200, consolePost(t, router, bob, "/tunnels/create", &pb.CreateConsoleTunnelRequest{
		Name: "missing-domain", Protocol: "http", DeviceId: deviceID, NodeId: gatewayID, LocalPort: 8080,
	}, nil))
	require.NotEqual(t, 200, consolePost(t, router, bob, "/tunnels/create", &pb.CreateConsoleTunnelRequest{
		Name: "pending-domain", Protocol: "http", DeviceId: deviceID, NodeId: gatewayID, LocalPort: 8080, DomainId: pending.GetDomain().GetId(),
	}, nil))
	aliceDomainID := registerVerifiedConsoleDomain(t, router, alice, "alice.example.com", stub)
	require.NotEqual(t, 200, consolePost(t, router, bob, "/tunnels/create", &pb.CreateConsoleTunnelRequest{
		Name: "foreign-domain", Protocol: "https", DeviceId: deviceID, NodeId: gatewayID, LocalPort: 8443, DomainId: aliceDomainID,
	}, nil))

	// 验证通过后创建 HTTP 隧道：标准 80 端口不出现在 public_url，且不分配 remotePort。
	stub.txt = []string{"frp-verify=" + pending.GetDomain().GetTxtToken()}
	require.Equal(t, 200, consolePost(t, router, bob, "/domains/verify", &pb.VerifyConsoleDomainRequest{Id: pending.GetDomain().GetId()}, nil))
	domainID := pending.GetDomain().GetId()

	tunnel := &pb.CreateConsoleTunnelResponse{}
	require.Equal(t, 200, consolePost(t, router, bob, "/tunnels/create", &pb.CreateConsoleTunnelRequest{
		Name: "plain-web", Protocol: "http", DeviceId: deviceID, NodeId: gatewayID, LocalPort: 8080, DomainId: domainID,
	}, tunnel))
	require.Equal(t, "http://app.example.com", tunnel.GetTunnel().GetPublicUrl())
	require.Zero(t, tunnel.GetTunnel().GetRemotePort())

	// 删除隧道后域名解绑，可被重新绑定。
	require.Equal(t, 200, consolePost(t, router, bob, "/tunnels/delete", &pb.DeleteConsoleTunnelRequest{
		Id: tunnel.GetTunnel().GetId(), ExpectedVersion: tunnel.GetTunnel().GetVersion(),
	}, nil))
	bobDomains := &pb.ListConsoleDomainsResponse{}
	require.Equal(t, 200, consolePost(t, router, bob, "/domains/list", &pb.ListConsoleDomainsRequest{}, bobDomains))
	require.Empty(t, bobDomains.GetDomains()[0].GetBoundTunnelId())
}

func TestConsoleHTTPSTunnelSurvivesSharingDisabled(t *testing.T) {
	router, alice, bob := setupConsoleRouter(t)
	stub := &stubDomainResolver{}
	original := domainverifier.DefaultResolver
	domainverifier.DefaultResolver = stub
	t.Cleanup(func() { domainverifier.DefaultResolver = original })
	gatewayID := createWebSharedGateway(t, router, alice)
	device := &pb.CreateConsoleDeviceResponse{}
	require.Equal(t, 200, consolePost(t, router, bob, "/devices/create", &pb.CreateConsoleDeviceRequest{Name: "bob-tls"}, device))
	domainID := registerVerifiedConsoleDomain(t, router, bob, "secure.example.com", stub)

	tunnel := &pb.CreateConsoleTunnelResponse{}
	require.Equal(t, 200, consolePost(t, router, bob, "/tunnels/create", &pb.CreateConsoleTunnelRequest{
		Name: "tls-web", Protocol: "https", DeviceId: device.GetDevice().GetAgentId(), NodeId: gatewayID,
		LocalAddress: "127.0.0.1", LocalPort: 9443, DomainId: domainID,
	}, tunnel))
	require.Equal(t, "https://secure.example.com:8443", tunnel.GetTunnel().GetPublicUrl())

	// 网关关闭共享后，存量 HTTPS 隧道仍可修改本地目标并删除，删除后清空域名绑定。
	closeSharing(t, router, alice)
	updated := &pb.UpdateConsoleTunnelResponse{}
	require.Equal(t, 200, consolePost(t, router, bob, "/tunnels/update", &pb.UpdateConsoleTunnelRequest{
		Id: tunnel.GetTunnel().GetId(), ExpectedVersion: tunnel.GetTunnel().GetVersion(), LocalAddress: "127.0.0.2", LocalPort: 9444,
	}, updated))
	require.Equal(t, "127.0.0.2", updated.GetTunnel().GetLocalAddress())
	require.EqualValues(t, 9444, updated.GetTunnel().GetLocalPort())
	require.Equal(t, 200, consolePost(t, router, bob, "/tunnels/delete", &pb.DeleteConsoleTunnelRequest{
		Id: updated.GetTunnel().GetId(), ExpectedVersion: updated.GetTunnel().GetVersion(),
	}, nil))
	domains := &pb.ListConsoleDomainsResponse{}
	require.Equal(t, 200, consolePost(t, router, bob, "/domains/list", &pb.ListConsoleDomainsRequest{}, domains))
	require.Empty(t, domains.GetDomains()[0].GetBoundTunnelId())
}

func TestConsoleHTTPSConcurrentDomainBind(t *testing.T) {
	router, alice, bob := setupConsoleRouter(t)
	stub := &stubDomainResolver{}
	original := domainverifier.DefaultResolver
	domainverifier.DefaultResolver = stub
	t.Cleanup(func() { domainverifier.DefaultResolver = original })
	gatewayID := createWebSharedGateway(t, router, alice)
	device := &pb.CreateConsoleDeviceResponse{}
	require.Equal(t, 200, consolePost(t, router, bob, "/devices/create", &pb.CreateConsoleDeviceRequest{Name: "bob-race"}, device))
	deviceID := device.GetDevice().GetAgentId()
	domainID := registerVerifiedConsoleDomain(t, router, bob, "race.example.com", stub)

	payloads := make([][]byte, 4)
	for i := range payloads {
		raw, err := proto.Marshal(&pb.CreateConsoleTunnelRequest{
			Name: fmt.Sprintf("race-%d", i), Protocol: "https", DeviceId: deviceID, NodeId: gatewayID,
			LocalPort: 9443, DomainId: domainID,
		})
		require.NoError(t, err)
		payloads[i] = raw
	}
	var wg sync.WaitGroup
	codes := make([]int, 4)
	bodies := make([][]byte, 4)
	for i := range codes {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()
			req := httptest.NewRequest(http.MethodPost, "/api/v2/console/tunnels/create", bytes.NewReader(payloads[index]))
			req.Header.Set("Content-Type", "application/x-protobuf")
			req.Header.Set(defs.AuthorizationKey, bob)
			res := httptest.NewRecorder()
			router.ServeHTTP(res, req)
			codes[index] = res.Code
			bodies[index] = res.Body.Bytes()
		}(i)
	}
	wg.Wait()
	succeeded := 0
	for i, code := range codes {
		if code == 200 {
			succeeded++
			resp := &pb.CreateConsoleTunnelResponse{}
			require.NoError(t, proto.Unmarshal(bodies[i], resp))
		}
	}
	require.Equal(t, 1, succeeded)
	domains := &pb.ListConsoleDomainsResponse{}
	require.Equal(t, 200, consolePost(t, router, bob, "/domains/list", &pb.ListConsoleDomainsRequest{}, domains))
	require.NotEmpty(t, domains.GetDomains()[0].GetBoundTunnelId())
	tunnels := &pb.ListConsoleTunnelsResponse{}
	require.Equal(t, 200, consolePost(t, router, bob, "/tunnels/list", &pb.ListConsoleTunnelsRequest{}, tunnels))
	require.Len(t, tunnels.GetTunnels(), 1)
	require.Equal(t, tunnels.GetTunnels()[0].GetId(), domains.GetDomains()[0].GetBoundTunnelId())
}
