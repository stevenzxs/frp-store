package frps

import (
	"context"
	"crypto/sha256"
	"net"
	"testing"
	"time"

	"github.com/VaalaCat/frp-panel/pb"
	v1 "github.com/fatedier/frp/pkg/config/v1"
	"github.com/fatedier/frp/pkg/msg"
	plugin "github.com/fatedier/frp/pkg/plugin/server"
	"github.com/stretchr/testify/require"
)

func TestFRPServerLocalAuthenticationAndLifecycle(t *testing.T) {
	digest := sha256.Sum256([]byte("alice-token"))
	snapshot := &pb.FRPServerAuth{User: "alice", TokenSha256: digest[:]}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	port := listener.Addr().(*net.TCPAddr).Port
	require.NoError(t, listener.Close())
	service, err := NewFRPServerService(&v1.ServerConfig{BindAddr: "127.0.0.1", BindPort: port}, snapshot)
	require.NoError(t, err)
	defer service.Stop()
	local := service.(*frpServerService).auth
	client := plugin.NewHTTPPluginOptions(local.plugin())
	login := func(name, token string) *plugin.Response {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		result, _, err := client.Handle(ctx, plugin.OpLogin, plugin.LoginContent{Login: msg.Login{User: name, Metas: map[string]string{"token": token}}})
		require.NoError(t, err)
		return result
	}
	require.True(t, login("alice", "alice-token").Unchange)
	require.True(t, login("alice", "wrong").Reject)
	require.True(t, login("bob", "alice-token").Reject)
	snapshot.TokenSha256[0] ^= 1
	require.True(t, login("alice", "alice-token").Unchange, "caller cannot mutate the active snapshot")
	digest = sha256.Sum256([]byte("rotated"))
	require.NoError(t, service.UpdatePlatformAuth(&pb.FRPServerAuth{User: "alice", TokenSha256: digest[:]}))
	require.True(t, login("alice", "alice-token").Reject)
	require.True(t, login("alice", "rotated").Unchange)
	require.NoError(t, service.UpdatePlatformAuth(&pb.FRPServerAuth{}))
	require.True(t, login("alice", "rotated").Reject, "revocation is a deny-all snapshot")
	service.Stop()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	_, _, err = client.Handle(ctx, plugin.OpLogin, plugin.LoginContent{})
	require.Error(t, err, "stopping FRPS also closes its local authentication endpoint")
}

func TestFRPServerLocalAuthNewProxyWhitelist(t *testing.T) {
	digest := sha256.Sum256([]byte("alice-token"))
	grantDigest := sha256.Sum256([]byte("conn-token"))
	snapshot := &pb.FRPServerAuth{
		User: "alice", TokenSha256: digest[:],
		ConnectorGrants: []*pb.FRPServerConnectorGrant{{
			FrpClientId: "client-1", User: "c_abc", TokenSha256: grantDigest[:],
			Proxies: []*pb.FRPServerProxyGrant{
				{ProxyName: "web", ProxyType: "tcp", RemotePort: 30001},
				{ProxyName: "web-tls", ProxyType: "https", CustomDomains: []string{"app.example.com", "api.example.com"}},
			},
		}},
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	port := listener.Addr().(*net.TCPAddr).Port
	require.NoError(t, listener.Close())
	service, err := NewFRPServerService(&v1.ServerConfig{BindAddr: "127.0.0.1", BindPort: port}, snapshot)
	require.NoError(t, err)
	defer service.Stop()
	local := service.(*frpServerService).auth
	client := plugin.NewHTTPPluginOptions(local.plugin())
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	newProxy := func(user, name, proto string, port int, domains ...string) *plugin.Response {
		t.Helper()
		res, _, err := client.Handle(ctx, plugin.OpNewProxy, plugin.NewProxyContent{
			User:     plugin.UserInfo{User: user},
			NewProxy: msg.NewProxy{ProxyName: name, ProxyType: proto, RemotePort: port, CustomDomains: domains},
		})
		require.NoError(t, err)
		return res
	}

	login, _, err := client.Handle(ctx, plugin.OpLogin, plugin.LoginContent{Login: msg.Login{User: "c_abc", Metas: map[string]string{"token": "conn-token"}}})
	require.NoError(t, err)
	require.True(t, login.Unchange)

	require.True(t, newProxy("c_abc", "c_abc.web", "tcp", 30001).Unchange)
	require.True(t, newProxy("c_abc", "c_abc.web", "tcp", 30002).Reject, "ungranted port must be rejected")
	require.True(t, newProxy("c_abc", "c_abc.ssh", "tcp", 30001).Reject, "forged proxy name must be rejected")
	require.True(t, newProxy("c_abc", "c_abc.web", "udp", 30001).Reject, "protocol mismatch must be rejected")
	require.True(t, newProxy("alice", "alice.anything", "tcp", 39999).Unchange, "gateway owner is not restricted by member grants")

	require.True(t, newProxy("c_abc", "c_abc.web-tls", "https", 0, "app.example.com", "api.example.com").Unchange, "granted domains must be allowed")
	require.True(t, newProxy("c_abc", "c_abc.web-tls", "https", 0, " API.Example.COM ", "APP.example.com").Unchange, "domain match must ignore case, whitespace and order")
	require.True(t, newProxy("c_abc", "c_abc.web-tls", "https", 0, "app.example.com", "APP.example.com", "api.example.com").Unchange, "duplicate domains in a set must be allowed")
	require.True(t, newProxy("c_abc", "c_abc.web-tls", "https", 0, "evil.example.com").Reject, "ungranted domain must be rejected")
	require.True(t, newProxy("c_abc", "c_abc.web-tls", "https", 0, "app.example.com", "api.example.com", "evil.example.com").Reject, "extra appended domain must be rejected")
	require.True(t, newProxy("c_abc", "c_abc.web-tls", "https", 0, "app.example.com").Reject, "missing granted domain must be rejected")
	require.True(t, newProxy("c_abc", "c_abc.web-tls", "https", 0).Reject, "omitted domains must be rejected")

	// 快照撤销后，原授权代理注册被拒绝。
	require.NoError(t, service.UpdatePlatformAuth(&pb.FRPServerAuth{User: "alice", TokenSha256: digest[:]}))
	require.True(t, newProxy("c_abc", "c_abc.web", "tcp", 30001).Reject)
}
