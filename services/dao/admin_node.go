package dao

import (
	"fmt"
	"net/netip"
	"strings"
	"unicode/utf8"

	"github.com/VaalaCat/frp-panel/models"
	"github.com/VaalaCat/frp-panel/pb"
	"github.com/VaalaCat/frp-panel/services/app"
	"github.com/VaalaCat/frp-panel/services/frpconfig"
	"github.com/VaalaCat/frp-panel/utils"
	v1 "github.com/fatedier/frp/pkg/config/v1"
	"github.com/google/uuid"
	"gorm.io/datatypes"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// 管理后台新建节点时自动创建的默认网关参数。
const (
	DefaultAdminGatewayConnectURL   = "tcp://127.0.0.1:7000"
	DefaultAdminGatewayBindAddr     = "0.0.0.0"
	DefaultAdminGatewayBindPort     = 7000
	DefaultAdminGatewaySharingStart = 30000
	DefaultAdminGatewaySharingEnd   = 30999
	DefaultAdminGatewayNameSuffix   = "-gateway"
	defaultAdminGatewayNameMaxRunes = 255
)

// DefaultAdminGatewaySharingProtocols 是默认共享协议（默认配置 vhost 端口为 0，仅 tcp/udp）。
var DefaultAdminGatewaySharingProtocols = []string{"tcp", "udp"}

// AdminNodeGatewayOptions 是新建/安装/补建节点时覆盖默认网关的可选值；空值或 0 回退默认值。
type AdminNodeGatewayOptions struct {
	Name             string
	GatewayName      string
	ConnectURLs      []string
	BindAddr         string
	BindPort         int
	SharingEnabled   *bool
	SharingProtocols []string
	SharingPortStart int
	SharingPortEnd   int
	AccessHosts      []string
}

// AdminNodeMutation 提供节点与默认网关的原子创建及幂等补建。
type AdminNodeMutation interface {
	CreateAdminNodeWithDefaultGateway(user models.UserInfo, agent *models.Agent, opts AdminNodeGatewayOptions) (*models.FRPServer, error)
	EnsureDefaultGatewayForAgent(user models.UserInfo, agentID string, opts AdminNodeGatewayOptions) (*models.FRPServer, bool, error)
}

type adminNodeMutation struct{ *mutationImpl }

func newAdminNodeMutation(base *mutationImpl) AdminNodeMutation {
	return &adminNodeMutation{base}
}

func invalidGatewayErr(message string) error {
	return &app.RespError{Code: pb.RespCode_RESP_CODE_INVALID, Message: "invalid default gateway: " + message}
}

func truncateGatewayRunes(s string, max int) string {
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	return string([]rune(s)[:max])
}

// DefaultAdminGatewayName 返回默认网关名称 `<节点名>-gateway`，节点名超过 247 rune 时截断节点名并始终保留 `-gateway` 后缀（总长 ≤255）。
func DefaultAdminGatewayName(nodeName string) string {
	base := strings.TrimSpace(nodeName)
	if base == "" {
		base = "node"
	}
	suffixRunes := utf8.RuneCountInString(DefaultAdminGatewayNameSuffix)
	return truncateGatewayRunes(base, defaultAdminGatewayNameMaxRunes-suffixRunes) + DefaultAdminGatewayNameSuffix
}

func gatewayNameFromOptions(opts AdminNodeGatewayOptions, nodeName string) (string, error) {
	name := strings.TrimSpace(opts.GatewayName)
	if name == "" {
		name = strings.TrimSpace(opts.Name)
	}
	if name == "" {
		name = DefaultAdminGatewayName(nodeName)
	}
	if name == "" {
		return "", fmt.Errorf("gateway name is required")
	}
	// 显式覆盖名称按 255 rune 截断整名；默认名称已在构造时保留 `-gateway` 后缀。
	return truncateGatewayRunes(name, defaultAdminGatewayNameMaxRunes), nil
}

// BuildDefaultAdminGateway 按默认值或覆盖值构造并校验默认网关（尚未写库）。
// 网关归属与 Agent 保持一致，保证 Agent 拉取配置时能通过 tenant/owner 过滤。
func BuildDefaultAdminGateway(agent *models.Agent, opts AdminNodeGatewayOptions) (*models.FRPServer, error) {
	if agent == nil || agent.AgentID == "" {
		return nil, fmt.Errorf("invalid gateway node")
	}
	if agent.TenantID < 0 || agent.OwnerUserID < 0 {
		return nil, fmt.Errorf("invalid gateway owner")
	}
	name, err := gatewayNameFromOptions(opts, agent.Name)
	if err != nil {
		return nil, invalidGatewayErr(err.Error())
	}
	connectURLs := make([]string, 0, len(opts.ConnectURLs))
	if len(opts.ConnectURLs) == 0 {
		connectURLs = []string{DefaultAdminGatewayConnectURL}
	} else {
		for _, address := range opts.ConnectURLs {
			connectURLs = append(connectURLs, strings.TrimSpace(address))
		}
	}
	bindAddr := strings.TrimSpace(opts.BindAddr)
	if bindAddr == "" {
		bindAddr = DefaultAdminGatewayBindAddr
	}
	if _, err := netip.ParseAddr(bindAddr); err != nil {
		return nil, invalidGatewayErr("bindAddr must be an IP address")
	}
	bindPort := opts.BindPort
	if bindPort == 0 {
		bindPort = DefaultAdminGatewayBindPort
	}
	if bindPort < 1 || bindPort > 65535 {
		return nil, invalidGatewayErr("bindPort must be between 1 and 65535")
	}
	enabled := true
	if opts.SharingEnabled != nil {
		enabled = *opts.SharingEnabled
	}
	protocols := make([]string, 0, len(opts.SharingProtocols))
	if len(opts.SharingProtocols) == 0 {
		protocols = append(protocols, DefaultAdminGatewaySharingProtocols...)
	} else {
		for _, protocol := range opts.SharingProtocols {
			protocols = append(protocols, strings.ToLower(strings.TrimSpace(protocol)))
		}
	}
	// 即使关闭共享，显式传入的协议枚举与端口范围也必须合法，避免非法值落库。
	for _, protocol := range protocols {
		switch protocol {
		case "tcp", "udp", "http", "https":
		default:
			return nil, invalidGatewayErr(fmt.Sprintf("unsupported sharing protocol: %s", protocol))
		}
	}
	portStart := opts.SharingPortStart
	if portStart == 0 {
		portStart = DefaultAdminGatewaySharingStart
	}
	portEnd := opts.SharingPortEnd
	if portEnd == 0 {
		portEnd = DefaultAdminGatewaySharingEnd
	}
	if portStart < 1 || portStart > 65535 || portEnd < 1 || portEnd > 65535 || portStart > portEnd {
		return nil, invalidGatewayErr("invalid sharing port range")
	}
	accessHosts := make([]string, 0, len(opts.AccessHosts))
	for _, host := range opts.AccessHosts {
		accessHosts = append(accessHosts, strings.TrimSpace(host))
	}

	config := v1.ServerConfig{BindAddr: bindAddr, BindPort: bindPort}
	result := frpconfig.ValidateServer(config)
	if !result.Valid {
		return nil, invalidGatewayErr(fmt.Sprintf("invalid server config: %v", result.Errors))
	}
	completed, err := utils.CloneServerConfig(&config)
	if err != nil {
		return nil, invalidGatewayErr(fmt.Sprintf("invalid server config: %v", err))
	}
	agentID := agent.AgentID
	server := &models.FRPServer{
		FRPServerID:  uuid.NewString(),
		Name:         name,
		TenantID:     agent.TenantID,
		OwnerUserID:  agent.OwnerUserID,
		AgentID:      &agentID,
		ConnectURLs:  connectURLs,
		AccessHosts:  accessHosts,
		PlatformAuth: true,
		ConfigMode:   models.FRPConfigModeStructured,
		ConfigFormat: pb.FRPConfigFormat_FRP_CONFIG_FORMAT_JSON,
		RawConfig:    nil,
		ServerConfig: datatypes.NewJSONType(*completed),
		DesiredState: pb.FRPDesiredState_FRP_DESIRED_STATE_RUNNING,
		Version:      1,
		Sharing: datatypes.NewJSONType(models.FRPServerSharing{
			Enabled:        enabled,
			Protocols:      protocols,
			PortRangeStart: portStart,
			PortRangeEnd:   portEnd,
			BandwidthMbps:  0,
			Note:           "",
		}),
	}
	if err := server.Validate(); err != nil {
		return nil, invalidGatewayErr(err.Error())
	}
	return server, nil
}

func createGatewayForAgentTx(tx *gorm.DB, server *models.FRPServer) error {
	if server == nil || server.AgentID == nil || *server.AgentID == "" {
		return fmt.Errorf("gateway requires a bound node")
	}
	agent := &models.Agent{}
	if err := tx.Where("tenant_id = ? AND owner_user_id = ? AND agent_id = ?",
		server.TenantID, server.OwnerUserID, *server.AgentID).First(agent).Error; err != nil {
		return err
	}
	server.Version = 1
	return tx.Omit("Agent").Create(server).Error
}

// CreateAdminNodeWithDefaultGateway 在同一事务内创建 Agent 与其默认网关，任一步失败整体回滚。
func (m *adminNodeMutation) CreateAdminNodeWithDefaultGateway(user models.UserInfo, agent *models.Agent, opts AdminNodeGatewayOptions) (*models.FRPServer, error) {
	if user == nil || !user.Valid() || agent == nil || agent.AgentID == "" {
		return nil, fmt.Errorf("invalid admin node creation")
	}
	agent.DesiredState = pb.AgentDesiredState_AGENT_DESIRED_STATE_RUNNING
	agent.Version = 1
	agent.TenantID = user.GetTenantID()
	agent.OwnerUserID = user.GetUserID()
	server, err := BuildDefaultAdminGateway(agent, opts)
	if err != nil {
		return nil, err
	}
	db := m.ctx.GetApp().GetDBManager().GetDefaultDB().WithContext(requestDBContext(m.ctx))
	if err := db.Transaction(func(tx *gorm.DB) error {
		// 与 CreateAgent 一致：不写 last_seen_at，避免 MySQL 严格模式拒绝零值时间。
		if err := tx.Omit("LastSeenAt").Create(agent).Error; err != nil {
			return err
		}
		return createGatewayForAgentTx(tx, server)
	}); err != nil {
		return nil, err
	}
	return server, nil
}

// SelectNodeGatewayFromRecords 按“共享优先、frp_server_id 升序”挑选节点网关。
func SelectNodeGatewayFromRecords(servers []models.FRPServer) *models.FRPServer {
	var chosen *models.FRPServer
	for i := range servers {
		server := &servers[i]
		if chosen == nil || (!chosen.Sharing.Data().Enabled && server.Sharing.Data().Enabled) {
			chosen = server
		}
	}
	return chosen
}

// EnsureDefaultGatewayForAgent 为已有节点幂等补建默认网关；已有任意网关时直接返回已有网关。
func (m *adminNodeMutation) EnsureDefaultGatewayForAgent(user models.UserInfo, agentID string, opts AdminNodeGatewayOptions) (*models.FRPServer, bool, error) {
	agentID = strings.TrimSpace(agentID)
	if user == nil || !user.Valid() || agentID == "" {
		return nil, false, fmt.Errorf("invalid admin node gateway request")
	}
	db := m.ctx.GetApp().GetDBManager().GetDefaultDB().WithContext(requestDBContext(m.ctx))
	var result *models.FRPServer
	created := false
	if err := db.Transaction(func(tx *gorm.DB) error {
		agent := &models.Agent{}
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("agent_id = ?", agentID).First(agent).Error; err != nil {
			return err
		}
		var servers []models.FRPServer
		if err := tx.Where("agent_id = ?", agentID).Order("frp_server_id ASC").Find(&servers).Error; err != nil {
			return err
		}
		if existing := SelectNodeGatewayFromRecords(servers); existing != nil {
			result = existing
			return nil
		}
		server, err := BuildDefaultAdminGateway(agent, opts)
		if err != nil {
			return err
		}
		if err := createGatewayForAgentTx(tx, server); err != nil {
			return err
		}
		result = server
		created = true
		return nil
	}); err != nil {
		return nil, false, err
	}
	return result, created, nil
}
