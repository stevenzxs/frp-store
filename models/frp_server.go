package models

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/VaalaCat/frp-panel/pb"
	frpnative "github.com/fatedier/frp/pkg/config"
	v1 "github.com/fatedier/frp/pkg/config/v1"
	"github.com/samber/lo"
	"gorm.io/datatypes"
)

// FRPServer 描述一个 FRPS 实例，其 Agent 负责控制连接。
type FRPServer struct {
	ConnectURLs  datatypes.JSONSlice[string] `gorm:"type:text"`
	AccessHosts  datatypes.JSONSlice[string] `gorm:"type:text"`
	PlatformAuth bool                        `gorm:"not null;default:false"`
	FRPServerID  string                      `gorm:"column:frp_server_id;type:varchar(36);primaryKey"`
	Name         string                      `gorm:"type:varchar(255);not null"`
	TenantID     int                         `gorm:"not null;index:idx_frp_server_owner"`
	OwnerUserID  int                         `gorm:"not null;index:idx_frp_server_owner"`
	AgentID      *string                     `gorm:"type:varchar(36);index"`
	Agent        *Agent                      `gorm:"belongsTo:Agent;foreignKey:AgentID;references:AgentID;constraint:OnUpdate:CASCADE,OnDelete:RESTRICT"`
	RawConfig    []byte
	ConfigMode   FRPConfigMode                        `gorm:"type:varchar(16);not null"`
	ServerConfig datatypes.JSONType[v1.ServerConfig]  `gorm:"type:text"`
	ConfigFormat pb.FRPConfigFormat                   `gorm:"not null"`
	DesiredState pb.FRPDesiredState                   `gorm:"not null"`
	Version      int64                                `gorm:"not null"`
	Sharing      datatypes.JSONType[FRPServerSharing] `gorm:"type:text"`
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// FRPServerSharing 描述网关向普通用户开放共享的范围与展示信息。
type FRPServerSharing struct {
	Enabled        bool     `json:"enabled"`
	Protocols      []string `json:"protocols"`
	PortRangeStart int      `json:"port_range_start"`
	PortRangeEnd   int      `json:"port_range_end"`
	BandwidthMbps  int      `json:"bandwidth_mbps"`
	Note           string   `json:"note"`
}

// ValidateSharing 校验公开共享开关的前置条件并归一化协议列表。
func (s *FRPServer) ValidateSharing() error {
	if s == nil || !s.Sharing.Data().Enabled {
		return nil
	}
	sharing := s.Sharing.Data()
	if s.AgentID == nil || *s.AgentID == "" || !s.PlatformAuth {
		return fmt.Errorf("shared frp server requires a bound node and platform auth")
	}
	if s.ConfigMode == FRPConfigModeRaw && strings.Contains(string(s.RawConfig), "{{") {
		return fmt.Errorf("templated raw frp server cannot enable public sharing")
	}
	if sharing.PortRangeStart < 1 || sharing.PortRangeEnd > 65535 || sharing.PortRangeStart > sharing.PortRangeEnd {
		return fmt.Errorf("invalid shared port range")
	}
	if len(sharing.Protocols) == 0 {
		sharing.Protocols = []string{"tcp", "udp"}
	}
	var httpPort, httpsPort int
	if slices.Contains(sharing.Protocols, "http") || slices.Contains(sharing.Protocols, "https") {
		var err error
		httpPort, httpsPort, err = s.ResolvedVhostPorts()
		if err != nil {
			return fmt.Errorf("invalid frp server config: %w", err)
		}
	}
	for _, protocol := range sharing.Protocols {
		switch protocol {
		case "tcp", "udp":
		case "http":
			if httpPort <= 0 {
				return fmt.Errorf("shared http protocol requires a positive vhostHTTPPort")
			}
		case "https":
			if httpsPort <= 0 {
				return fmt.Errorf("shared https protocol requires a positive vhostHTTPSPort")
			}
		default:
			return fmt.Errorf("unsupported shared protocol: %s", protocol)
		}
	}
	if sharing.BandwidthMbps < 0 {
		return fmt.Errorf("invalid shared bandwidth limit")
	}
	s.Sharing = datatypes.NewJSONType(sharing)
	return nil
}

// ResolvedVhostPorts 返回生效配置中的 HTTP/HTTPS vhost 端口；含模板占位符的原文配置无法静态解析。
func (s *FRPServer) ResolvedVhostPorts() (httpPort, httpsPort int, err error) {
	if s == nil {
		return 0, 0, fmt.Errorf("frp server is required")
	}
	if s.ConfigMode != FRPConfigModeRaw {
		config := s.ServerConfig.Data()
		return config.VhostHTTPPort, config.VhostHTTPSPort, nil
	}
	if strings.Contains(string(s.RawConfig), "{{") {
		return 0, 0, nil
	}
	var config v1.ServerConfig
	if err := frpnative.LoadConfigure(s.RawConfig, &config, true); err != nil {
		return 0, 0, err
	}
	return config.VhostHTTPPort, config.VhostHTTPSPort, nil
}

func (*FRPServer) TableName() string { return "frp_servers" }

// Validate 检查可编辑的元数据；即使 FRP 当前不能运行，原文配置也会被保留。
func (s *FRPServer) Validate() error {
	if s != nil {
		if s.PlatformAuth && (s.AgentID == nil || *s.AgentID == "") {
			return fmt.Errorf("platform auth requires a node-run frp server")
		}
		for i, address := range s.ConnectURLs {
			if address == "" {
				return fmt.Errorf("connection address cannot be empty")
			}
			if slices.Contains(s.ConnectURLs[:i], address) {
				return fmt.Errorf("duplicate frp server connection address")
			}
			if _, err := s.ConnectionURL(address); err != nil {
				return err
			}
		}
		for i, host := range s.AccessHosts {
			if slices.Contains(s.AccessHosts[:i], host) {
				return fmt.Errorf("duplicate frp server access host")
			}
			if err := ValidateAccessHost(host); err != nil {
				return err
			}
		}
	}
	if s == nil || s.FRPServerID == "" || strings.TrimSpace(s.Name) == "" || utf8.RuneCountInString(s.Name) > 255 {
		return fmt.Errorf("invalid frp server identity or name")
	}
	if s.ConfigFormat != pb.FRPConfigFormat_FRP_CONFIG_FORMAT_JSON && s.ConfigFormat != pb.FRPConfigFormat_FRP_CONFIG_FORMAT_TOML && s.ConfigFormat != pb.FRPConfigFormat_FRP_CONFIG_FORMAT_YAML {
		return fmt.Errorf("invalid frp config format")
	}
	if s.ConfigMode != FRPConfigModeRaw && s.ConfigMode != FRPConfigModeStructured {
		return fmt.Errorf("invalid frp config mode")
	}
	if s.ConfigMode == FRPConfigModeStructured && (s.ConfigFormat != pb.FRPConfigFormat_FRP_CONFIG_FORMAT_JSON || len(s.RawConfig) != 0) {
		return fmt.Errorf("structured frp server config must use json without raw config")
	}
	if s.DesiredState != pb.FRPDesiredState_FRP_DESIRED_STATE_RUNNING && s.DesiredState != pb.FRPDesiredState_FRP_DESIRED_STATE_STOPPED {
		return fmt.Errorf("invalid frp desired state")
	}
	return s.ValidateSharing()
}

func (s *FRPServer) FromPB(info *pb.FRPServerInfo) *FRPServer {
	s.FRPServerID = info.GetFrpServerId()
	s.ConnectURLs = slices.Clone(info.GetConnectUrls())
	s.AccessHosts = slices.Clone(info.GetAccessHosts())
	s.PlatformAuth = info.GetPlatformAuth()
	s.Name = info.GetName()
	s.TenantID = int(info.GetTenantId())
	s.OwnerUserID = int(info.GetOwnerUserId())
	s.AgentID = nil
	if info != nil && info.AgentId != nil {
		s.AgentID = lo.ToPtr(info.GetAgentId())
	}
	s.RawConfig = bytes.Clone(info.GetRawConfig())
	s.ConfigMode = frpConfigModeFromPB(info.GetConfigMode())
	s.ServerConfig = datatypes.NewJSONType(v1.ServerConfig{})
	if s.ConfigMode == FRPConfigModeStructured {
		var config v1.ServerConfig
		if json.Unmarshal(info.GetServerConfigJson(), &config) == nil {
			s.ServerConfig = datatypes.NewJSONType(config)
		}
	}
	s.ConfigFormat = info.GetConfigFormat()
	s.DesiredState = info.GetDesiredState()
	s.Version = info.GetVersion()
	s.Sharing = datatypes.NewJSONType(FRPServerSharing{})
	if info.GetSharing() != nil {
		sharing := info.GetSharing()
		s.Sharing = datatypes.NewJSONType(FRPServerSharing{
			Enabled:        sharing.GetEnabled(),
			Protocols:      slices.Clone(sharing.GetProtocols()),
			PortRangeStart: int(sharing.GetPortRangeStart()),
			PortRangeEnd:   int(sharing.GetPortRangeEnd()),
			BandwidthMbps:  int(sharing.GetBandwidthMbps()),
			Note:           sharing.GetNote(),
		})
	}
	return s
}

func (s *FRPServer) ToPB() *pb.FRPServerInfo {
	info := &pb.FRPServerInfo{
		FrpServerId:  s.FRPServerID,
		ConnectUrls:  slices.Clone(s.ConnectURLs),
		AccessHosts:  slices.Clone(s.AccessHosts),
		PlatformAuth: s.PlatformAuth,
		Name:         s.Name,
		TenantId:     int64(s.TenantID),
		OwnerUserId:  int64(s.OwnerUserID),
		RawConfig:    bytes.Clone(s.RawConfig),
		ConfigMode:   s.ConfigMode.toPB(),
		ConfigFormat: s.ConfigFormat,
		DesiredState: s.DesiredState,
		Version:      s.Version,
	}
	if s.ConfigMode == FRPConfigModeStructured {
		info.ServerConfigJson, _ = json.Marshal(s.ServerConfig.Data())
	}
	if s.AgentID != nil {
		info.AgentId = lo.ToPtr(*s.AgentID)
	}
	if sharing := s.Sharing.Data(); sharing.Enabled || len(sharing.Protocols) > 0 {
		info.Sharing = &pb.FRPServerSharing{
			Enabled:        sharing.Enabled,
			Protocols:      slices.Clone(sharing.Protocols),
			PortRangeStart: int32(sharing.PortRangeStart),
			PortRangeEnd:   int32(sharing.PortRangeEnd),
			BandwidthMbps:  int32(sharing.BandwidthMbps),
			Note:           sharing.Note,
		}
	}
	return info
}

// ConnectionURL 是提供给 FRPC 的公布地址，不能从 bindAddr 推测 NAT/公网入口。
func (s *FRPServer) ConnectionURL(connectURL string) (*url.URL, error) {
	if connectURL == "" && len(s.ConnectURLs) > 0 {
		connectURL = s.ConnectURLs[0]
	}
	if connectURL == "" || !slices.Contains(s.ConnectURLs, connectURL) {
		return nil, fmt.Errorf("select a current frp server connection address")
	}
	u, err := url.Parse(connectURL)
	if err != nil {
		return nil, fmt.Errorf("invalid frp server connect_url")
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil || port < 1 || port > 65535 || u.Hostname() == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.ForceQuery {
		return nil, fmt.Errorf("connect_url requires a host and port without credentials, path, query or fragment")
	}
	switch u.Scheme {
	case "tcp", "kcp", "quic", "websocket", "wss":
	default:
		return nil, fmt.Errorf("unsupported frp connect_url protocol")
	}
	return u, nil
}

// 访问主机仅登记域名或 IP，不包含端口、路径或监听通配地址。
func ValidateAccessHost(host string) error {
	if ip, err := netip.ParseAddr(host); err == nil {
		if !ip.IsUnspecified() {
			return nil
		}
		return fmt.Errorf("access host cannot be a wildcard listener")
	}
	u, err := url.Parse("tcp://" + net.JoinHostPort(host, "1"))
	if err != nil || host == "" || strings.TrimSpace(host) != host || strings.ContainsAny(host, ":/*?#@[]\\") || u.Hostname() != host || u.Path != "" {
		return fmt.Errorf("access host must be a domain or IP without port or path")
	}
	if len(host) > 253 {
		return fmt.Errorf("access host is too long")
	}
	for _, label := range strings.Split(host, ".") {
		if len(label) == 0 || len(label) > 63 {
			return fmt.Errorf("access host has an invalid label")
		}
		for i := 0; i < len(label); i++ {
			c := label[i]
			if (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') && (c < '0' || c > '9') && c != '-' {
				return fmt.Errorf("access host has an invalid label")
			}
		}
		if label[0] == '-' || label[len(label)-1] == '-' {
			return fmt.Errorf("access host has an invalid label")
		}
	}
	return nil
}
