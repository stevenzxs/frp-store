package frps

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"strings"
	"sync/atomic"
	"time"

	"github.com/VaalaCat/frp-panel/defs"
	"github.com/VaalaCat/frp-panel/pb"
	v1 "github.com/fatedier/frp/pkg/config/v1"
	plugin "github.com/fatedier/frp/pkg/plugin/server"
	"google.golang.org/protobuf/proto"
)

// localAuth 随一个 FRPS Service 存活；认证只读取最后成功同步的快照。
type localAuth struct {
	snapshot atomic.Pointer[pb.FRPServerAuth]
	server   *http.Server
	done     chan struct{}
}

func newLocalAuth(snapshot *pb.FRPServerAuth) (*localAuth, error) {
	a := &localAuth{done: make(chan struct{})}
	if err := a.update(snapshot); err != nil {
		return nil, err
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	a.server = &http.Server{Addr: listener.Addr().String(), Handler: http.HandlerFunc(a.handle), ReadHeaderTimeout: 5 * time.Second}
	go func() {
		defer close(a.done)
		_ = a.server.Serve(listener)
	}()
	return a, nil
}

func (a *localAuth) update(snapshot *pb.FRPServerAuth) error {
	if snapshot == nil || (len(snapshot.TokenSha256) != 0 && (len(snapshot.TokenSha256) != sha256.Size || snapshot.User == "")) {
		return fmt.Errorf("invalid local frp authentication snapshot")
	}
	a.snapshot.Store(proto.Clone(snapshot).(*pb.FRPServerAuth))
	return nil
}

func (a *localAuth) plugin() v1.HTTPPluginOptions {
	return v1.HTTPPluginOptions{Name: defs.FRP_Plugin_Multiuser, Ops: []string{plugin.OpLogin, plugin.OpNewProxy}, Addr: a.server.Addr, Path: "/auth"}
}

func (a *localAuth) close() {
	_ = a.server.Close()
	<-a.done
}

func (a *localAuth) handle(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost || r.URL.Path != "/auth" {
		http.NotFound(w, r)
		return
	}
	var envelope struct {
		Op      string          `json:"op"`
		Content json.RawMessage `json:"content"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&envelope); err != nil {
		http.Error(w, "invalid plugin request", http.StatusBadRequest)
		return
	}
	snapshot := a.snapshot.Load()
	result := plugin.Response{Reject: true, RejectReason: "unauthorized frp operation"}
	switch envelope.Op {
	case plugin.OpLogin:
		var content plugin.LoginContent
		if err := json.Unmarshal(envelope.Content, &content); err != nil {
			http.Error(w, "invalid login content", http.StatusBadRequest)
			return
		}
		result = authorizeFRPLogin(snapshot, content)
	case plugin.OpNewProxy:
		var content plugin.NewProxyContent
		if err := json.Unmarshal(envelope.Content, &content); err != nil {
			http.Error(w, "invalid new proxy content", http.StatusBadRequest)
			return
		}
		result = authorizeFRPNewProxy(snapshot, content)
	default:
		http.Error(w, "unsupported plugin op", http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(result)
}

func authorizeFRPLogin(snapshot *pb.FRPServerAuth, content plugin.LoginContent) plugin.Response {
	token := content.Metas[defs.FRPAuthTokenKey]
	if token == "" {
		return plugin.Response{Reject: true, RejectReason: "invalid meta token"}
	}
	digest := sha256.Sum256([]byte(token))
	if content.User == snapshot.User && subtle.ConstantTimeCompare(digest[:], snapshot.TokenSha256) == 1 {
		return plugin.Response{Unchange: true}
	}
	for _, grant := range snapshot.ConnectorGrants {
		if content.User == grant.User && subtle.ConstantTimeCompare(digest[:], grant.TokenSha256) == 1 {
			return plugin.Response{Unchange: true}
		}
	}
	return plugin.Response{Reject: true, RejectReason: "invalid meta token"}
}

func authorizeFRPNewProxy(snapshot *pb.FRPServerAuth, content plugin.NewProxyContent) plugin.Response {
	if content.User.User == snapshot.User {
		return plugin.Response{Unchange: true}
	}
	for _, grant := range snapshot.ConnectorGrants {
		if content.User.User != grant.User {
			continue
		}
		name := strings.TrimPrefix(content.ProxyName, grant.User+".")
		for _, allowed := range grant.Proxies {
			if name == allowed.ProxyName && content.ProxyType == allowed.ProxyType && content.RemotePort == int(allowed.RemotePort) {
				if len(allowed.CustomDomains) > 0 && !sameFRPDomainSet(allowed.CustomDomains, content.CustomDomains) {
					return plugin.Response{Reject: true, RejectReason: "custom domains are not in the connector grant"}
				}
				return plugin.Response{Unchange: true}
			}
		}
		return plugin.Response{Reject: true, RejectReason: "proxy is not in the connector grant"}
	}
	return plugin.Response{Reject: true, RejectReason: "unknown connector identity"}
}

func sameFRPDomainSet(allowedDomains, requestedDomains []string) bool {
	allowedSet := normalizeFRPDomains(allowedDomains)
	requestedSet := normalizeFRPDomains(requestedDomains)
	if len(allowedSet) != len(requestedSet) {
		return false
	}
	for domain := range requestedSet {
		if _, ok := allowedSet[domain]; !ok {
			return false
		}
	}
	return true
}

func normalizeFRPDomains(domains []string) map[string]struct{} {
	set := make(map[string]struct{}, len(domains))
	for _, domain := range domains {
		if normalized := strings.ToLower(strings.TrimSpace(domain)); normalized != "" {
			set[normalized] = struct{}{}
		}
	}
	return set
}
