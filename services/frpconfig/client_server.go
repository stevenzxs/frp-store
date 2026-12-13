package frpconfig

import (
	"fmt"
	"maps"
	"net"
	"strconv"
	"strings"

	"github.com/VaalaCat/frp-panel/defs"
	"github.com/VaalaCat/frp-panel/models"
	frpnative "github.com/fatedier/frp/pkg/config"
	v1 "github.com/fatedier/frp/pkg/config/v1"
	"github.com/google/uuid"
)

// SharedConnectorUser 为共享网关上的普通用户连接器生成独立且稳定的 FRP 命名空间。
func SharedConnectorUser(clientID string) string {
	compact := strings.ReplaceAll(clientID, "-", "")
	if len(compact) > 12 {
		compact = compact[:12]
	}
	return "c_" + compact
}

// BindClientServer returns a connection snapshot; it neither queries nor writes records.
func BindClientServer(config v1.ClientCommonConfig, server *models.FRPServer, owner *models.UserEntity, clientID, connectURL string) (v1.ClientCommonConfig, error) {
	return BindClientServerWithToken(config, server, owner, clientID, connectURL, "")
}

// BindClientServerWithToken 在公开共享网关上为普通用户签发独立凭据，避免下发网关属主的明文 Token。
func BindClientServerWithToken(config v1.ClientCommonConfig, server *models.FRPServer, caller *models.UserEntity, clientID, connectURL, sharedToken string) (v1.ClientCommonConfig, error) {
	if server == nil || clientID == "" {
		return v1.ClientCommonConfig{}, fmt.Errorf("server and client identity are required")
	}
	endpoint, err := server.ConnectionURL(connectURL)
	if err != nil {
		return v1.ClientCommonConfig{}, err
	}
	serverConfig := server.ServerConfig.Data()
	if server.ConfigMode == models.FRPConfigModeRaw {
		if strings.Contains(string(server.RawConfig), "{{") {
			return v1.ClientCommonConfig{}, fmt.Errorf("cannot automatically fill from a templated server config")
		}
		if err := frpnative.LoadConfigure(server.RawConfig, &serverConfig, true); err != nil {
			return v1.ClientCommonConfig{}, fmt.Errorf("selected server has invalid raw config")
		}
	}
	config.Metadatas = maps.Clone(config.Metadatas)
	config.ServerAddr = endpoint.Hostname()
	config.ServerPort, _ = strconv.Atoi(endpoint.Port())
	config.Transport.Protocol = endpoint.Scheme
	method := serverConfig.Auth.Method
	if method == "" {
		method = v1.AuthMethodToken
	}
	switch method {
	case v1.AuthMethodToken:
		if serverConfig.Auth.TokenSource != nil {
			return v1.ClientCommonConfig{}, fmt.Errorf("cannot copy a server-side tokenSource; configure an explicit token")
		}
		config.Auth = v1.AuthClientConfig{Method: method, Token: serverConfig.Auth.Token, AdditionalScopes: append([]v1.AuthScope(nil), serverConfig.Auth.AdditionalScopes...)}
	case v1.AuthMethodOIDC:
		if config.Auth.Method != method || config.Auth.OIDC.ClientID == "" || config.Auth.OIDC.TokenEndpointURL == "" {
			return v1.ClientCommonConfig{}, fmt.Errorf("selected OIDC server requires explicit client OIDC credentials")
		}
		config.Auth.AdditionalScopes = append([]v1.AuthScope(nil), serverConfig.Auth.AdditionalScopes...)
	default:
		return v1.ClientCommonConfig{}, fmt.Errorf("unsupported selected server authentication method")
	}
	if server.PlatformAuth {
		if caller == nil || !caller.Valid() || caller.TenantID != server.TenantID || caller.UserName == "" {
			return v1.ClientCommonConfig{}, fmt.Errorf("invalid platform authentication identity")
		}
		if config.Metadatas == nil {
			config.Metadatas = map[string]string{}
		}
		if server.Sharing.Data().Enabled && caller.UserID != server.OwnerUserID {
			if sharedToken == "" {
				sharedToken = uuid.NewString()
			}
			config.User = SharedConnectorUser(clientID)
			config.Metadatas[defs.FRPAuthTokenKey] = sharedToken
		} else {
			if caller.UserID != server.OwnerUserID || caller.Token == "" {
				return v1.ClientCommonConfig{}, fmt.Errorf("invalid platform authentication identity")
			}
			config.User = caller.UserName
			config.Metadatas[defs.FRPAuthTokenKey] = caller.Token
		}
		config.Metadatas[defs.FRPClientIDKey] = clientID
	} else {
		// 平台凭据不能随改绑发给原生或第三方 FRPS。
		if config.Metadatas[defs.FRPClientIDKey] == clientID {
			config.User = ""
		}
		delete(config.Metadatas, defs.FRPAuthTokenKey)
		delete(config.Metadatas, defs.FRPClientIDKey)
	}
	if result := ValidateClient(ClientConfig{Common: config}); !result.Valid {
		return v1.ClientCommonConfig{}, fmt.Errorf("invalid selected server connection config: %v", result.Errors)
	}
	return config, nil
}

// ClientServerURL 从 FRPC 已保存的公共字段读取实际连接快照。
func ClientServerURL(config v1.ClientCommonConfig) string {
	protocol := config.Transport.Protocol
	if protocol == "" {
		protocol = "tcp"
	}
	return protocol + "://" + net.JoinHostPort(config.ServerAddr, strconv.Itoa(config.ServerPort))
}
