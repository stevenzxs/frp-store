package admin

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	frpserver "github.com/VaalaCat/frp-panel/biz/master/frp/server"
	"github.com/VaalaCat/frp-panel/models"
	"github.com/VaalaCat/frp-panel/pb"
	"github.com/VaalaCat/frp-panel/services/app"
	"github.com/VaalaCat/frp-panel/services/dao"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const nodeOfflineAfter = 90 * time.Second

func nodeRuntimeStatus(ctx *app.Context, agent *models.Agent) string {
	if agent == nil {
		return "offline"
	}
	if agent.Maintenance {
		return "maintenance"
	}
	if connections := ctx.GetApp().GetControlConnections(); connections != nil {
		if conn := connections.AgentConnection(agent.AgentID); conn != nil && conn.GetOnline() {
			return "online"
		}
	}
	if !agent.LastSeenAt.IsZero() && time.Since(agent.LastSeenAt) <= nodeOfflineAfter {
		return "online"
	}
	return "offline"
}

func nodeLoadPercent(ctx *app.Context, agentID string) int32 {
	metrics := ctx.GetApp().GetAgentMetricsCache()
	if metrics == nil {
		return -1
	}
	sample := metrics.Latest(agentID)
	if sample == nil || sample.GetMetrics() == nil || sample.GetMetrics().CpuPercent == nil {
		return -1
	}
	value := math.Round(sample.GetMetrics().GetCpuPercent())
	if value < 0 {
		value = 0
	}
	if value > 100 {
		value = 100
	}
	return int32(value)
}

func nodeProgramVersion(ctx *app.Context, agentID string) string {
	if connections := ctx.GetApp().GetControlConnections(); connections != nil {
		if conn := connections.AgentConnection(agentID); conn != nil {
			return conn.GetProgramVersion()
		}
	}
	return ""
}

func nodeLastSeenMs(ctx *app.Context, agent *models.Agent) int64 {
	if agent == nil {
		return 0
	}
	if !agent.LastSeenAt.IsZero() {
		return agent.LastSeenAt.UnixMilli()
	}
	if connections := ctx.GetApp().GetControlConnections(); connections != nil {
		if conn := connections.AgentConnection(agent.AgentID); conn != nil && conn.GetLastSeenAtMs() > 0 {
			return conn.GetLastSeenAtMs()
		}
	}
	return 0
}

func nodeTunnelCounts(db *gorm.DB, agentIDs []string) map[string]int64 {
	counts := map[string]int64{}
	if len(agentIDs) == 0 {
		return counts
	}
	var rows []struct {
		ID    string
		Count int64
	}
	if err := db.Model(&models.FRPClientProxy{}).
		Select("frp_clients.agent_id AS id, COUNT(*) AS count").
		Joins("JOIN frp_clients ON frp_clients.frp_client_id = frp_client_proxies.frp_client_id").
		Where("frp_clients.agent_id IN ?", agentIDs).
		Group("frp_clients.agent_id").Scan(&rows).Error; err == nil {
		for _, row := range rows {
			counts[row.ID] = row.Count
		}
	}
	return counts
}

func adminGatewayOptionsFromPB(opts *pb.AdminNodeGatewayOptions) dao.AdminNodeGatewayOptions {
	if opts == nil {
		return dao.AdminNodeGatewayOptions{}
	}
	out := dao.AdminNodeGatewayOptions{
		Name:             opts.GetName(),
		ConnectURLs:      append([]string(nil), opts.GetConnectUrls()...),
		BindAddr:         opts.GetBindAddr(),
		BindPort:         int(opts.GetBindPort()),
		SharingProtocols: append([]string(nil), opts.GetSharingProtocols()...),
		SharingPortStart: int(opts.GetSharingPortStart()),
		SharingPortEnd:   int(opts.GetSharingPortEnd()),
		AccessHosts:      append([]string(nil), opts.GetAccessHosts()...),
	}
	if opts.SharingEnabled != nil {
		value := opts.GetSharingEnabled()
		out.SharingEnabled = &value
	}
	if opts.GatewayName != nil {
		out.GatewayName = opts.GetGatewayName()
	}
	return out
}

func adminNodeGatewayFromServer(server *models.FRPServer) *pb.AdminNodeGateway {
	if server == nil || server.FRPServerID == "" {
		return nil
	}
	config := server.ServerConfig.Data()
	sharing := server.Sharing.Data()
	configMode := string(server.ConfigMode)
	desiredState := "STOPPED"
	switch server.DesiredState {
	case pb.FRPDesiredState_FRP_DESIRED_STATE_RUNNING:
		desiredState = "RUNNING"
	case pb.FRPDesiredState_FRP_DESIRED_STATE_STOPPED:
		desiredState = "STOPPED"
	}
	return &pb.AdminNodeGateway{
		FrpServerId:      server.FRPServerID,
		Name:             server.Name,
		ConnectUrls:      append([]string(nil), server.ConnectURLs...),
		BindAddr:         config.BindAddr,
		BindPort:         int32(config.BindPort),
		PlatformAuth:     server.PlatformAuth,
		SharingEnabled:   sharing.Enabled,
		SharingProtocols: append([]string(nil), sharing.Protocols...),
		SharingPortStart: int32(sharing.PortRangeStart),
		SharingPortEnd:   int32(sharing.PortRangeEnd),
		ConfigMode:       configMode,
		DesiredState:     desiredState,
		AccessHosts:      append([]string(nil), server.AccessHosts...),
		Version:          server.Version,
	}
}

// nodeGateways 批量加载节点网关，同节点多网关按共享优先、frp_server_id 升序挑选。
func nodeGateways(db *gorm.DB, agentIDs []string) (map[string]*models.FRPServer, error) {
	chosen := map[string]*models.FRPServer{}
	if len(agentIDs) == 0 {
		return chosen, nil
	}
	var servers []models.FRPServer
	if err := db.Where("agent_id IN ?", agentIDs).Order("frp_server_id ASC").Find(&servers).Error; err != nil {
		return nil, err
	}
	grouped := map[string][]models.FRPServer{}
	for _, server := range servers {
		if server.AgentID == nil || *server.AgentID == "" {
			continue
		}
		grouped[*server.AgentID] = append(grouped[*server.AgentID], server)
	}
	for agentID, records := range grouped {
		chosen[agentID] = dao.SelectNodeGatewayFromRecords(records)
	}
	return chosen, nil
}

func loadNodeGateway(db *gorm.DB, agentID string) (*models.FRPServer, error) {
	servers, err := nodeGateways(db, []string{agentID})
	if err != nil {
		return nil, err
	}
	return servers[agentID], nil
}

func notifyNodeGatewayIfOnline(ctx *app.Context, agent *models.Agent, gateway *models.FRPServer) {
	if agent == nil || gateway == nil || gateway.AgentID == nil {
		return
	}
	if nodeRuntimeStatus(ctx, agent) == "online" {
		frpserver.NotifyFRPServerChanged(ctx, *gateway.AgentID, gateway.FRPServerID, gateway.Version)
	}
}

func adminNodeItemFromAgent(ctx *app.Context, agent *models.Agent, tunnelCount int64, gateway *models.FRPServer) *pb.AdminNodeItem {
	if agent == nil {
		return &pb.AdminNodeItem{}
	}
	lastSeen := nodeLastSeenMs(ctx, agent)
	updated := ms(agent.UpdatedAt)
	if updated == 0 {
		updated = ms(agent.CreatedAt)
	}
	return &pb.AdminNodeItem{
		Id:          agent.AgentID,
		Name:        agent.Name,
		Code:        nodeCodeOf(agent),
		Region:      agent.Region,
		Status:      nodeRuntimeStatus(ctx, agent),
		LoadPercent: nodeLoadPercent(ctx, agent.AgentID),
		TunnelCount: tunnelCount,
		Version:     nodeProgramVersion(ctx, agent.AgentID),
		UpdatedAt:   updated,
		LastSeenAt:  lastSeen,
		Remark:      agent.Remark,
		Gateway:     adminNodeGatewayFromServer(gateway),
	}
}

func collectAdminNodes(ctx *app.Context, keyword, region string) ([]*pb.AdminNodeItem, error) {
	db := dbOf(ctx)
	query := db.Model(&models.Agent{})
	if kw := strings.TrimSpace(keyword); kw != "" {
		like := "%" + kw + "%"
		query = query.Where("name LIKE ? OR agent_id LIKE ? OR node_code LIKE ?", like, like, like)
	}
	if reg := strings.TrimSpace(region); reg != "" && reg != "all" {
		query = query.Where("region = ?", reg)
	}
	var agents []models.Agent
	if err := query.Order("name ASC, agent_id ASC").Find(&agents).Error; err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(agents))
	for i := range agents {
		ids = append(ids, agents[i].AgentID)
	}
	counts := nodeTunnelCounts(db, ids)
	gateways, err := nodeGateways(db, ids)
	if err != nil {
		return nil, err
	}
	items := make([]*pb.AdminNodeItem, 0, len(agents))
	for i := range agents {
		items = append(items, adminNodeItemFromAgent(ctx, &agents[i], counts[agents[i].AgentID], gateways[agents[i].AgentID]))
	}
	return items, nil
}

func filterNodeItems(items []*pb.AdminNodeItem, status string) []*pb.AdminNodeItem {
	status = strings.TrimSpace(status)
	if status == "" || status == "all" {
		return items
	}
	out := make([]*pb.AdminNodeItem, 0, len(items))
	for _, item := range items {
		if item.Status == status {
			out = append(out, item)
		}
	}
	return out
}

// ListAdminNodes 返回节点列表，状态支持 online/maintenance/offline 过滤。
func ListAdminNodes(ctx *app.Context, req *pb.ListAdminNodesRequest) (*pb.ListAdminNodesResponse, error) {
	status := strings.TrimSpace(req.GetStatus())
	if status != "" && status != "all" && status != "online" && status != "maintenance" && status != "offline" {
		return nil, invalidErr("invalid node status filter")
	}
	items, err := collectAdminNodes(ctx, req.GetKeyword(), req.GetRegion())
	if err != nil {
		return nil, err
	}
	items = filterNodeItems(items, status)
	total := int64(len(items))
	page, size := normalizePage(req.GetPage(), req.GetPageSize())
	start := (page - 1) * size
	if start > len(items) {
		start = len(items)
	}
	end := start + size
	if end > len(items) {
		end = len(items)
	}
	return &pb.ListAdminNodesResponse{Status: okStatus(), Nodes: items[start:end], Total: total}, nil
}

func nodeStatusToMaintenance(status string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "", "online", "offline":
		return false, nil
	case "maintenance":
		return true, nil
	default:
		return false, invalidErr("invalid node status")
	}
}

// CreateAdminNode 创建 Agent 节点并保存管理后台元数据。
func CreateAdminNode(ctx *app.Context, req *pb.CreateAdminNodeRequest) (*pb.CreateAdminNodeResponse, error) {
	user := currentUser(ctx)
	if user == nil || !user.Valid() {
		return nil, forbiddenErr("invalid admin user")
	}
	maintenance, err := nodeStatusToMaintenance(req.GetStatus())
	if err != nil {
		return nil, err
	}
	agent, err := newAdminAgentIdentity(req.GetName(), req.GetCode(), req.GetRegion(), req.GetRemark())
	if err != nil {
		return nil, err
	}
	agent.Maintenance = maintenance
	gateway, err := dao.NewMutation(ctx).CreateAdminNodeWithDefaultGateway(user, agent, adminGatewayOptionsFromPB(req.GetGateway()))
	if err != nil {
		return nil, err
	}
	notifyNodeGatewayIfOnline(ctx, agent, gateway)
	item := adminNodeItemFromAgent(ctx, agent, 0, gateway)
	return &pb.CreateAdminNodeResponse{Status: okStatus(), Node: item}, nil
}

// newAdminAgentIdentity 生成新的 Agent 身份与节点展示元数据（UUID AgentID + 64 位 hex Secret）。
func newAdminAgentIdentity(name, code, region, remark string) (*models.Agent, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > 255 {
		return nil, invalidErr("invalid node name")
	}
	code = strings.TrimSpace(code)
	if len(code) > 64 {
		return nil, invalidErr("node code is too long")
	}
	secret, err := randomHex(32)
	if err != nil {
		return nil, err
	}
	agentID := uuid.NewString()
	if code == "" {
		code = "node-" + agentID[:8]
	}
	return &models.Agent{
		AgentID:  agentID,
		Name:     name,
		Secret:   secret,
		NodeCode: code,
		Region:   strings.TrimSpace(region),
		Remark:   strings.TrimSpace(remark),
	}, nil
}

func loadAgentByID(db *gorm.DB, id string) (*models.Agent, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, invalidErr("node id is required")
	}
	var agent models.Agent
	if err := db.Where("agent_id = ?", id).First(&agent).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, notFoundErr("node not found")
		}
		return nil, err
	}
	return &agent, nil
}

// UpdateAdminNode 修改节点名称、区域、状态与备注。
func UpdateAdminNode(ctx *app.Context, req *pb.UpdateAdminNodeRequest) (*pb.UpdateAdminNodeResponse, error) {
	db := dbOf(ctx)
	agent, err := loadAgentByID(db, req.GetId())
	if err != nil {
		return nil, err
	}
	if req.GetExpectedVersion() > 0 && req.GetExpectedVersion() != agent.Version {
		return nil, versionConflictErr("node version conflict")
	}
	updates := map[string]any{
		"region": strings.TrimSpace(req.GetRegion()),
		"remark": strings.TrimSpace(req.GetRemark()),
	}
	if name := strings.TrimSpace(req.GetName()); name != "" {
		if utf8.RuneCountInString(name) > 255 {
			return nil, invalidErr("invalid node name")
		}
		updates["name"] = name
	}
	if status := strings.TrimSpace(req.GetStatus()); status != "" {
		maintenance, err := nodeStatusToMaintenance(status)
		if err != nil {
			return nil, err
		}
		updates["maintenance"] = maintenance
	}
	if err := db.Model(&models.Agent{}).Where("agent_id = ?", agent.AgentID).Updates(updates).Error; err != nil {
		return nil, err
	}
	updated, err := loadAgentByID(db, agent.AgentID)
	if err != nil {
		return nil, err
	}
	gateway, err := loadNodeGateway(db, updated.AgentID)
	if err != nil {
		return nil, err
	}
	counts := nodeTunnelCounts(db, []string{updated.AgentID})
	return &pb.UpdateAdminNodeResponse{
		Status: okStatus(),
		Node:   adminNodeItemFromAgent(ctx, updated, counts[updated.AgentID], gateway),
	}, nil
}

// CheckAdminNode 重新计算节点状态与负载。
func CheckAdminNode(ctx *app.Context, req *pb.CheckAdminNodeRequest) (*pb.CheckAdminNodeResponse, error) {
	db := dbOf(ctx)
	agent, err := loadAgentByID(db, req.GetId())
	if err != nil {
		return nil, err
	}
	gateway, err := loadNodeGateway(db, agent.AgentID)
	if err != nil {
		return nil, err
	}
	counts := nodeTunnelCounts(db, []string{agent.AgentID})
	return &pb.CheckAdminNodeResponse{
		Status: okStatus(),
		Node:   adminNodeItemFromAgent(ctx, agent, counts[agent.AgentID], gateway),
	}, nil
}

// EnsureAdminNodeGateway 为已有节点幂等补建默认网关；已有任意网关时直接返回已有网关。
func EnsureAdminNodeGateway(ctx *app.Context, req *pb.EnsureAdminNodeGatewayRequest) (*pb.EnsureAdminNodeGatewayResponse, error) {
	user := currentUser(ctx)
	if user == nil || !user.Valid() {
		return nil, forbiddenErr("invalid admin user")
	}
	agentID := strings.TrimSpace(req.GetId())
	if agentID == "" {
		return nil, invalidErr("node id is required")
	}
	db := dbOf(ctx)
	agent, err := loadAgentByID(db, agentID)
	if err != nil {
		return nil, err
	}
	gateway, created, err := dao.NewMutation(ctx).EnsureDefaultGatewayForAgent(user, agent.AgentID, adminGatewayOptionsFromPB(req.GetGateway()))
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, notFoundErr("node not found")
		}
		return nil, err
	}
	if created {
		notifyNodeGatewayIfOnline(ctx, agent, gateway)
	}
	counts := nodeTunnelCounts(db, []string{agent.AgentID})
	item := adminNodeItemFromAgent(ctx, agent, counts[agent.AgentID], gateway)
	return &pb.EnsureAdminNodeGatewayResponse{
		Status:  okStatus(),
		Node:    item,
		Gateway: adminNodeGatewayFromServer(gateway),
		Created: created,
	}, nil
}

// DeleteAdminNode 删除无资源绑定的节点。
func DeleteAdminNode(ctx *app.Context, req *pb.DeleteAdminNodeRequest) (*pb.DeleteAdminNodeResponse, error) {
	user := currentUser(ctx)
	if user == nil || !user.Valid() {
		return nil, forbiddenErr("invalid admin user")
	}
	db := dbOf(ctx)
	agent, err := loadAgentByID(db, req.GetId())
	if err != nil {
		return nil, err
	}
	var deletedGateways []models.FRPServer
	if err := db.Transaction(func(tx *gorm.DB) error {
		var current models.Agent
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("agent_id = ?", agent.AgentID).First(&current).Error; err != nil {
			return err
		}
		if current.Version != agent.Version {
			return versionConflictErr("node version conflict")
		}
		for _, binding := range []any{&models.FRPClient{}, &models.WireGuard{}, &models.Endpoint{}} {
			if !tx.Migrator().HasTable(binding) {
				continue
			}
			var count int64
			if err := tx.Unscoped().Model(binding).Where("agent_id = ?", agent.AgentID).Count(&count).Error; err != nil {
				return err
			}
			if count != 0 {
				return &app.RespError{Code: pb.RespCode_RESP_CODE_HAS_DEPENDENTS, Message: "agent still has resource bindings"}
			}
		}
		var gateways []models.FRPServer
		if err := tx.Where("agent_id = ?", agent.AgentID).Order("frp_server_id ASC").Find(&gateways).Error; err != nil {
			return err
		}
		deletedGateways = gateways
		if len(gateways) > 0 {
			gatewayIDs := make([]string, 0, len(gateways))
			for i := range gateways {
				gatewayIDs = append(gatewayIDs, gateways[i].FRPServerID)
			}
			if tx.Migrator().HasTable(&models.FRPClient{}) {
				var gatewayBindings int64
				if err := tx.Model(&models.FRPClient{}).Where("frp_server_id IN ?", gatewayIDs).Count(&gatewayBindings).Error; err != nil {
					return err
				}
				if gatewayBindings != 0 {
					return &app.RespError{Code: pb.RespCode_RESP_CODE_HAS_DEPENDENTS, Message: "node gateway still has tunnel bindings; delete tunnels or gateways first"}
				}
			}
		}
		if tx.Migrator().HasTable("worker_agents") {
			var count int64
			if err := tx.Table("worker_agents").Where("agent_agent_id = ?", agent.AgentID).Count(&count).Error; err != nil {
				return err
			}
			if count != 0 {
				return &app.RespError{Code: pb.RespCode_RESP_CODE_HAS_DEPENDENTS, Message: "agent still has resource bindings"}
			}
		}
		if len(gateways) > 0 {
			// FRPServer.Agent 外键 OnDelete:RESTRICT，必须先删网关再删 Agent。
			if err := tx.Where("agent_id = ?", agent.AgentID).Delete(&models.FRPServer{}).Error; err != nil {
				return err
			}
		}
		deleted := tx.Where("agent_id = ? AND version = ?", agent.AgentID, agent.Version).Delete(&models.Agent{})
		if deleted.Error != nil {
			return deleted.Error
		}
		if deleted.RowsAffected == 0 {
			return versionConflictErr("node version conflict")
		}
		return nil
	}); err != nil {
		return nil, err
	}
	if cache := ctx.GetApp().GetFRPServerRuntimeCache(); cache != nil {
		for i := range deletedGateways {
			cache.Delete(agent.AgentID, deletedGateways[i].FRPServerID)
		}
	}
	if connections := ctx.GetApp().GetControlConnections(); connections != nil {
		if connector := connections.Get(agent.AgentID); connector != nil {
			connector.Terminate(nil)
			connections.RemoveIfCurrent(connector.AgentID, connector)
		}
	}
	if cache := ctx.GetApp().GetAgentMetricsCache(); cache != nil {
		cache.Delete(agent.AgentID)
	}
	return &pb.DeleteAdminNodeResponse{Status: okStatus()}, nil
}

func nodeStatusLabel(status string) string {
	switch status {
	case "online":
		return "在线"
	case "maintenance":
		return "维护中"
	case "offline":
		return "离线"
	default:
		return status
	}
}

// ExportAdminNodes 按筛选条件导出节点 CSV。
func ExportAdminNodes(ctx *app.Context, req *pb.ListAdminNodesRequest) (*pb.ExportAdminDataResponse, error) {
	items, err := collectAdminNodes(ctx, req.GetKeyword(), req.GetRegion())
	if err != nil {
		return nil, err
	}
	items = filterNodeItems(items, req.GetStatus())
	rows := [][]string{{"节点名称", "标识", "区域", "状态", "负载", "隧道数", "版本", "更新时间", "网关名称", "网关ID", "默认地址", "监听地址", "监听端口", "共享状态", "共享协议", "共享端口范围"}}
	for _, item := range items {
		load := ""
		if item.LoadPercent >= 0 {
			load = fmt.Sprintf("%d%%", item.LoadPercent)
		}
		row := []string{
			item.Name,
			item.Code,
			item.Region,
			nodeStatusLabel(item.Status),
			load,
			fmt.Sprintf("%d", item.TunnelCount),
			item.Version,
			formatTimeMs(item.UpdatedAt),
		}
		gatewayName, gatewayID, connectURLs, bindAddr, bindPort, shared, protocols, portRange := "", "", "", "", "", "", "", ""
		if gateway := item.GetGateway(); gateway != nil {
			gatewayName = gateway.GetName()
			gatewayID = gateway.GetFrpServerId()
			connectURLs = strings.Join(gateway.GetConnectUrls(), " ")
			bindAddr = gateway.GetBindAddr()
			if gateway.GetBindPort() > 0 {
				bindPort = fmt.Sprintf("%d", gateway.GetBindPort())
			}
			if gateway.GetSharingEnabled() {
				shared = "已开启"
			} else {
				shared = "未开启"
			}
			protocols = strings.Join(gateway.GetSharingProtocols(), ",")
			if gateway.GetSharingPortStart() > 0 || gateway.GetSharingPortEnd() > 0 {
				portRange = fmt.Sprintf("%d-%d", gateway.GetSharingPortStart(), gateway.GetSharingPortEnd())
			}
		}
		row = append(row, gatewayName, gatewayID, connectURLs, bindAddr, bindPort, shared, protocols, portRange)
		rows = append(rows, row)
	}
	content, err := csvString(rows)
	if err != nil {
		return nil, fmt.Errorf("encode csv: %w", err)
	}
	return &pb.ExportAdminDataResponse{Status: okStatus(), Filename: filenameWithTime("nodes"), Content: content}, nil
}
