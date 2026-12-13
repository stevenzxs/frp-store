package console_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/VaalaCat/frp-panel/defs"
	"github.com/VaalaCat/frp-panel/pb"
	"github.com/VaalaCat/frp-panel/services/domainverifier"
	"github.com/stretchr/testify/require"
)

type stubDomainResolver struct {
	txt    []string
	cname  string
	lookup func(string) error
}

func (s *stubDomainResolver) LookupTXT(context.Context, string) ([]string, error) { return s.txt, nil }
func (s *stubDomainResolver) LookupCNAME(_ context.Context, host string) (string, error) {
	if s.lookup != nil {
		return "", s.lookup(host)
	}
	return s.cname, nil
}
func (s *stubDomainResolver) LookupIPAddr(_ context.Context, host string) ([]net.IPAddr, error) {
	if s.lookup != nil {
		return nil, s.lookup(host)
	}
	return nil, &net.DNSError{IsNotFound: true}
}

func TestConsoleDomainHandlers(t *testing.T) {
	router, alice, bob := setupConsoleRouter(t)
	stub := &stubDomainResolver{}
	original := domainverifier.DefaultResolver
	domainverifier.DefaultResolver = stub
	t.Cleanup(func() { domainverifier.DefaultResolver = original })

	created := &pb.CreateConsoleDomainResponse{}
	require.Equal(t, 200, consolePost(t, router, bob, "/domains/create", &pb.CreateConsoleDomainRequest{Hostname: "App.Example.com."}, created))
	domainID := created.GetDomain().GetId()
	token := created.GetDomain().GetTxtToken()
	require.Equal(t, "app.example.com", created.GetDomain().GetHostname())
	require.Equal(t, "pending", created.GetDomain().GetVerifyStatus())
	require.Len(t, token, 32)

	// Alice 无法查看或验证 Bob 的域名。
	require.NotEqual(t, 200, consolePost(t, router, alice, "/domains/verify", &pb.VerifyConsoleDomainRequest{Id: domainID}, nil))

	// TXT 记录匹配后验证通过。
	stub.txt = []string{"frp-verify=" + token}
	verified := &pb.VerifyConsoleDomainResponse{}
	require.Equal(t, 200, consolePost(t, router, bob, "/domains/verify", &pb.VerifyConsoleDomainRequest{Id: domainID}, verified))
	require.Equal(t, "verified", verified.GetDomain().GetVerifyStatus())

	// DNS 指向共享网关 AccessHost 时返回 matched。
	stub.cname = "edge.example.com."
	_ = createSharedGateway(t, router, alice)
	checked := &pb.CheckConsoleDomainDNSResponse{}
	require.Equal(t, 200, consolePost(t, router, bob, "/domains/check-dns", &pb.CheckConsoleDomainDNSRequest{Id: domainID}, checked))
	require.Equal(t, "matched", checked.GetDomain().GetDnsStatus())

	// Bob 可正常删除未绑定域名，列表清空。
	require.Equal(t, 200, consolePost(t, router, bob, "/domains/delete", &pb.DeleteConsoleDomainRequest{Id: domainID}, nil))
	list := &pb.ListConsoleDomainsResponse{}
	require.Equal(t, 200, consolePost(t, router, bob, "/domains/list", &pb.ListConsoleDomainsRequest{}, list))
	require.Empty(t, list.GetDomains())
}

func TestHTTPSConsoleTunnelBindsAndUnbindsDomain(t *testing.T) {
	router, alice, bob := setupConsoleRouter(t)
	stub := &stubDomainResolver{}
	original := domainverifier.DefaultResolver
	domainverifier.DefaultResolver = stub
	t.Cleanup(func() { domainverifier.DefaultResolver = original })

	// 创建带 8443 vhostHTTPSPort 与 https 共享的网关。
	req := httptest.NewRequest(http.MethodPost, "/api/v2/frp/server/create", bytes.NewBufferString(`{
		"name":"tls-edge","agent_id":"a1","platform_auth":true,"config_mode":2,"config_format":1,"desired_state":1,
		"connect_urls":["tcp://edge.example.com:7000"],"access_hosts":["edge.example.com"],
		"server_config_json":"eyJiaW5kUG9ydCI6NzAwMCwidmhvc3RIVFRQU1BvcnQiOjg0NDN9",
		"sharing":{"enabled":true,"protocols":["tcp","https"],"port_range_start":30000,"port_range_end":30010}
	}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(defs.AuthorizationKey, alice)
	res := httptest.NewRecorder()
	router.ServeHTTP(res, req)
	require.Contains(t, res.Body.String(), `"code":200`, res.Body.String())
	var gw struct {
		Body struct {
			Server struct {
				ID string `json:"frp_server_id"`
			} `json:"server"`
		} `json:"body"`
	}
	require.NoError(t, json.Unmarshal(res.Body.Bytes(), &gw))
	gatewayID := gw.Body.Server.ID

	device := &pb.CreateConsoleDeviceResponse{}
	require.Equal(t, 200, consolePost(t, router, bob, "/devices/create", &pb.CreateConsoleDeviceRequest{Name: "bob-pc"}, device))
	domain := &pb.CreateConsoleDomainResponse{}
	require.Equal(t, 200, consolePost(t, router, bob, "/domains/create", &pb.CreateConsoleDomainRequest{Hostname: "app.example.com"}, domain))
	stub.txt = []string{"frp-verify=" + domain.GetDomain().GetTxtToken()}
	require.Equal(t, 200, consolePost(t, router, bob, "/domains/verify", &pb.VerifyConsoleDomainRequest{Id: domain.GetDomain().GetId()}, nil))

	// 验证通过后可创建 HTTPS 隧道，非标准 vhost 端口拼入 public_url。
	tunnel := &pb.CreateConsoleTunnelResponse{}
	require.Equal(t, 200, consolePost(t, router, bob, "/tunnels/create", &pb.CreateConsoleTunnelRequest{
		Name: "secure-web", Protocol: "https", DeviceId: device.GetDevice().GetAgentId(), NodeId: gatewayID,
		LocalAddress: "127.0.0.1", LocalPort: 8443, DomainId: domain.GetDomain().GetId(),
	}, tunnel))
	require.Equal(t, "https://app.example.com:8443", tunnel.GetTunnel().GetPublicUrl())

	// 同一域名不能重复绑定第二条隧道。
	require.NotEqual(t, 200, consolePost(t, router, bob, "/tunnels/create", &pb.CreateConsoleTunnelRequest{
		Name: "secure-web-2", Protocol: "https", DeviceId: device.GetDevice().GetAgentId(), NodeId: gatewayID,
		LocalAddress: "127.0.0.1", LocalPort: 8444, DomainId: domain.GetDomain().GetId(),
	}, nil))

	// 绑定期间禁止删除域名；删除隧道后自动解绑，可正常删除域名。
	require.NotEqual(t, 200, consolePost(t, router, bob, "/domains/delete", &pb.DeleteConsoleDomainRequest{Id: domain.GetDomain().GetId()}, nil))
	require.Equal(t, 200, consolePost(t, router, bob, "/tunnels/delete", &pb.DeleteConsoleTunnelRequest{
		Id: tunnel.GetTunnel().GetId(), ExpectedVersion: tunnel.GetTunnel().GetVersion(),
	}, nil))
	require.Equal(t, 200, consolePost(t, router, bob, "/domains/delete", &pb.DeleteConsoleDomainRequest{Id: domain.GetDomain().GetId()}, nil))
}
