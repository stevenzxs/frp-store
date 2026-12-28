package dao

import (
	"fmt"
	"time"

	"github.com/VaalaCat/frp-panel/models"
	"github.com/VaalaCat/frp-panel/pb"
	"gorm.io/gorm"
)

// PlatformQuery 读取账户资源计数和运行概览的配置投影。
type PlatformQuery interface {
	// GetPlatformResourceCounts 统计平台设置页使用的资源数量。
	GetPlatformResourceCounts(models.UserInfo) (*pb.GetPlatformInfoResponse, error)
	// GetOverviewResources 读取概览所需的资源配置及数量。
	GetOverviewResources(user models.UserInfo) (*OverviewResources, error)
	// ListPublicNodes 读取绑定了网关的中转节点投影。
	ListPublicNodes() ([]PublicNode, error)
}

// PublicNode 是面向所有登录用户开放的中转节点脱敏视图。
type PublicNode struct {
	// ServerID 是共享网关对应的 FRPServerID，用作控制台创建隧道等接口的 nodeId。
	ServerID      string
	AgentID       string
	Name          string
	LastSeenAt    time.Time
	PublicHosts   []string
	ServerCount   int
	Shared        bool
	Protocols     []string
	PortRange     string
	BandwidthMbps int32
	Note          string
}

// OverviewResources 包含响应配置投影及查询运行事实所需的部署键和接口标识。
type OverviewResources struct {
	*pb.GetPlatformOverviewResponse
	WorkerDeployments []OverviewWorkerTarget
	WireGuards        []models.WireGuard
}

type OverviewWorkerTarget struct {
	WorkerID string
	AgentID  string
	Version  int64
}

type platformQuery struct{ *queryImpl }

// GetPlatformResourceCounts 只统计当前用户拥有的 v2 资源；绑定数不表示运行成功。
// 节点数和节点列表共用 visibleAgentScope，隐藏的临时节点不计入。
func (q *platformQuery) GetPlatformResourceCounts(user models.UserInfo) (*pb.GetPlatformInfoResponse, error) {
	if user == nil || !user.Valid() {
		return nil, fmt.Errorf("invalid platform user")
	}
	counts := &pb.GetPlatformInfoResponse{}
	for _, item := range []struct {
		model        any
		scope        func(*gorm.DB) *gorm.DB
		total, bound *int64
	}{
		{&models.Agent{}, visibleAgentScope, &counts.TotalAgentCount, nil},
		{&models.FRPClient{}, nil, &counts.TotalFrpClientCount, &counts.BoundFrpClientCount},
		{&models.FRPServer{}, nil, &counts.TotalFrpServerCount, &counts.BoundFrpServerCount},
	} {
		query := applyOwnerScope(q.db().WithContext(requestDBContext(q.ctx)).Model(item.model), user)
		if item.scope != nil {
			query = query.Scopes(item.scope)
		}
		if err := query.Count(item.total).Error; err != nil {
			return nil, err
		}
		if item.bound != nil {
			if err := query.Where("agent_id IS NOT NULL").Count(item.bound).Error; err != nil {
				return nil, err
			}
		}
	}
	return counts, nil
}

// GetOverviewResources 批量读取运行概览所需的配置投影和资源总数。
func (q *platformQuery) GetOverviewResources(user models.UserInfo) (*OverviewResources, error) {
	// 1. 读取当前账户的可见节点、连接器和网关。
	if user == nil || !user.Valid() {
		return nil, fmt.Errorf("invalid platform user")
	}
	db := q.db().WithContext(requestDBContext(q.ctx))
	owned := applyOwnerScope(db, user).Session(&gorm.Session{})
	var agents []models.Agent
	if err := owned.Model(&models.Agent{}).Scopes(visibleAgentScope).
		Select("agent_id", "name", "desired_state", "last_seen_at", "last_remote_ip").Find(&agents).Error; err != nil {
		return nil, err
	}
	var clients []models.FRPClient
	if err := owned.Model(&models.FRPClient{}).Select("frp_client_id", "agent_id", "version", "frp_server_id").Find(&clients).Error; err != nil {
		return nil, err
	}
	var servers []models.FRPServer
	if err := owned.Model(&models.FRPServer{}).Select("frp_server_id", "agent_id", "version").Find(&servers).Error; err != nil {
		return nil, err
	}
	result := &OverviewResources{GetPlatformOverviewResponse: &pb.GetPlatformOverviewResponse{}}
	for _, agent := range agents {
		result.Agents = append(result.Agents, agent.ToPB())
	}
	for _, client := range clients {
		result.Clients = append(result.Clients, &pb.OverviewClient{FrpClientId: client.FRPClientID, AgentId: client.AgentID, Version: client.Version, FrpServerId: client.FRPServerID})
	}
	for _, server := range servers {
		result.Servers = append(result.Servers, &pb.OverviewServer{FrpServerId: server.FRPServerID, AgentId: server.AgentID, Version: server.Version})
	}

	// 2. 按各自列表的范围读取服务与网络总数，以及 Worker 部署和接口标识。
	services := applyJoinedOwnerScope(db.Model(&models.FRPClientProxy{}), user, "frp_clients").
		Joins("JOIN frp_clients ON frp_clients.frp_client_id = frp_client_proxies.frp_client_id AND frp_clients.tenant_id = frp_client_proxies.tenant_id").
		Scopes(structuredFRPServices)
	if err := services.Count(&result.ServiceCount).Error; err != nil {
		return nil, err
	}
	ownedByUser := applyUserIDOwnerScope(db, user).Session(&gorm.Session{})
	var workerTargets []OverviewWorkerTarget
	if err := ownedByUser.Model(&models.Worker{}).Where("workers.version >= 1").
		Select("workers.id AS worker_id, workers.version, worker_agents.agent_agent_id AS agent_id").
		Joins("LEFT JOIN worker_agents ON worker_agents.worker_id = workers.id").
		Find(&workerTargets).Error; err != nil {
		return nil, err
	}
	// 3. 未部署的 Worker 仍计入配置总数。
	workerIDs := make(map[string]struct{}, len(workerTargets))
	for _, target := range workerTargets {
		workerIDs[target.WorkerID] = struct{}{}
		if target.AgentID != "" {
			result.WorkerDeployments = append(result.WorkerDeployments, target)
		}
	}
	result.WorkerCount = int64(len(workerIDs))
	if err := ownedByUser.Model(&models.Network{}).Count(&result.NetworkCount).Error; err != nil {
		return nil, err
	}
	if err := applyWireGuardReadFilters(db.Model(&models.WireGuard{}), user, nil, "").
		Select("id", "agent_id", "member_kind", "network_id").Find(&result.WireGuards).Error; err != nil {
		return nil, err
	}
	result.InterfaceCount = int64(len(result.WireGuards))
	return result, nil
}

// ListPublicNodes 只返回绑定了 FRPServer 的非临时节点，不暴露用户私有设备。
func (q *platformQuery) ListPublicNodes() ([]PublicNode, error) {
	db := q.db().WithContext(requestDBContext(q.ctx))
	gatewayAgents := db.Model(&models.FRPServer{}).
		Where("agent_id IS NOT NULL AND agent_id <> ''").
		Select("agent_id")
	var agents []models.Agent
	if err := visibleAgentScope(db.Model(&models.Agent{})).
		Where("agent_id IN (?)", gatewayAgents).
		Order("name ASC").Find(&agents).Error; err != nil {
		return nil, err
	}
	if len(agents) == 0 {
		return []PublicNode{}, nil
	}
	ids := make([]string, 0, len(agents))
	for _, agent := range agents {
		ids = append(ids, agent.AgentID)
	}
	var servers []models.FRPServer
	if err := db.Select("frp_server_id", "agent_id", "access_hosts", "sharing").
		Where("agent_id IN ?", ids).Order("frp_server_id ASC").Find(&servers).Error; err != nil {
		return nil, err
	}
	counts := make(map[string]int)
	chosenByAgent := make(map[string]models.FRPServer)
	for _, server := range servers {
		if server.AgentID == nil {
			continue
		}
		agentID := *server.AgentID
		counts[agentID]++
		// 同一节点上优先选已开启共享的网关；多个共享网关时按 frp_server_id 升序取第一个，保证确定性。
		current, exists := chosenByAgent[agentID]
		if !exists || (!current.Sharing.Data().Enabled && server.Sharing.Data().Enabled) {
			chosenByAgent[agentID] = server
		}
	}
	result := make([]PublicNode, 0, len(agents))
	for _, agent := range agents {
		chosen, ok := chosenByAgent[agent.AgentID]
		if !ok {
			continue
		}
		node := PublicNode{
			ServerID:    chosen.FRPServerID,
			AgentID:     agent.AgentID,
			Name:        agent.Name,
			LastSeenAt:  agent.LastSeenAt,
			PublicHosts: chosen.AccessHosts,
			ServerCount: counts[agent.AgentID],
		}
		if sharing := chosen.Sharing.Data(); sharing.Enabled {
			node.Shared = true
			node.Protocols = sharing.Protocols
			node.PortRange = fmt.Sprintf("%d-%d", sharing.PortRangeStart, sharing.PortRangeEnd)
			node.BandwidthMbps = int32(sharing.BandwidthMbps)
			node.Note = sharing.Note
		}
		result = append(result, node)
	}
	return result, nil
}

// applyUserIDOwnerScope 适配 Worker/Network 表的 user_id 字段命名。
func applyUserIDOwnerScope(db *gorm.DB, user models.UserInfo) *gorm.DB {
	if user != nil && user.IsAdmin() {
		return db
	}
	return db.Where("tenant_id = ? AND user_id = ?", user.GetTenantID(), user.GetUserID())
}
