package console

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/VaalaCat/frp-panel/biz/master/frp/client/proxy"
	bizquota "github.com/VaalaCat/frp-panel/biz/master/quota"
	"github.com/VaalaCat/frp-panel/common"
	"github.com/VaalaCat/frp-panel/defs"
	"github.com/VaalaCat/frp-panel/models"
	"github.com/VaalaCat/frp-panel/pb"
	"github.com/VaalaCat/frp-panel/services/app"
	"github.com/VaalaCat/frp-panel/services/dao"
	"github.com/VaalaCat/frp-panel/services/frpconfig"
	"github.com/VaalaCat/frp-panel/services/trafficquota"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func parseConsoleTunnelConfig(proxyModel *models.FRPClientProxy) (localAddress string, localPort, remotePort int32) {
	var doc struct {
		Proxies []map[string]json.RawMessage `json:"proxies"`
	}
	if err := json.Unmarshal(proxyModel.RawConfig, &doc); err != nil || len(doc.Proxies) == 0 {
		return "", 0, 0
	}
	view := doc.Proxies[0]
	var local string
	_ = json.Unmarshal(view["localIP"], &local)
	if local == "" {
		_ = json.Unmarshal(view["local_ip"], &local)
	}
	return local, rawInt32(view, "localPort"), rawInt32(view, "remotePort")
}

func rawInt32(view map[string]json.RawMessage, key string) int32 {
	var value int32
	_ = json.Unmarshal(view[key], &value)
	return value
}

func projectTunnelByID(ctx *app.Context, id string) (*pb.ConsoleTunnelItem, error) {
	return projectTunnelByIDForUser(ctx, common.GetUserInfo(ctx), id)
}

func projectTunnelByIDForUser(ctx *app.Context, user models.UserInfo, id string) (*pb.ConsoleTunnelItem, error) {
	record, err := dao.NewQuery(ctx).GetConsoleTunnel(user, id)
	if err != nil {
		return nil, err
	}
	return (&tunnelProjector{}).project(ctx, record)
}

// ProjectConsoleTunnel 供管理后台复用控制台隧道投影逻辑。
func ProjectConsoleTunnel(ctx *app.Context, record *dao.ConsoleTunnelRecord) (*pb.ConsoleTunnelItem, error) {
	return (&tunnelProjector{}).project(ctx, record)
}

// ConsoleTunnelStatusKind 返回控制台隧道的状态分类与运行版本。
func ConsoleTunnelStatusKind(ctx *app.Context, record *dao.ConsoleTunnelRecord) (string, int64) {
	return (&tunnelProjector{}).statusKind(ctx, record)
}

func (h *tunnelProjector) project(ctx *app.Context, record *dao.ConsoleTunnelRecord) (*pb.ConsoleTunnelItem, error) {
	localIP, localPort, remotePort := parseConsoleTunnelConfig(record.Proxy)
	publicURL := record.Proxy.PublicURL
	if publicURL == "" && record.Client.FRPServerID != nil {
		server := &models.FRPServer{}
		if err := ctx.GetApp().GetDBManager().GetDefaultDB().Select("access_hosts", "connect_urls").Where("frp_server_id = ?", *record.Client.FRPServerID).First(server).Error; err == nil {
			if len(server.AccessHosts) > 0 {
				publicURL = fmt.Sprintf("%s://%s:%d", record.Proxy.ProxyType, server.AccessHosts[0], remotePort)
			}
		}
	}
	item := &pb.ConsoleTunnelItem{
		Id:                     record.Proxy.FRPClientProxyID,
		Name:                   record.Proxy.Name,
		Protocol:               record.Proxy.ProxyType,
		NodeId:                 stringValue(record.Client.FRPServerID),
		NodeName:               record.ServerName,
		DeviceId:               stringValue(record.Client.AgentID),
		DeviceName:             record.AgentName,
		PublicUrl:              publicURL,
		LocalAddress:           localIP,
		LocalPort:              localPort,
		RemotePort:             remotePort,
		Version:                record.Client.Version,
		CreatedAt:              record.Proxy.CreatedAt.UnixMilli(),
		UpdatedAt:              record.Proxy.UpdatedAt.UnixMilli(),
		BandwidthLimitMbps:     int32(record.Proxy.BandwidthLimitMbps),
		QuotaBytes:             record.Proxy.BaseQuotaBytes,
		QuotaCycleUsedOutBytes: record.Proxy.QuotaCycleUsedOutBytes,
		PackageBalanceBytes:    record.Proxy.PackageBalanceBytes,
		QuotaRemainingBytes:    trafficquota.RemainingBytes(record.Proxy),
		QuotaBlocked:           record.Proxy.QuotaBlocked,
		QuotaUnlimited:         record.Proxy.BaseQuotaBytes <= 0,
		Stopped:                record.Proxy.Stopped,
	}
	cycleDays := bizquota.CycleDays(ctx)
	if record.Proxy.QuotaCycleStartedAt != nil {
		item.QuotaCycleStartedAt = record.Proxy.QuotaCycleStartedAt.UnixMilli()
		item.QuotaCycleEndsAt = trafficquota.CycleEndsAt(*record.Proxy.QuotaCycleStartedAt, cycleDays).UnixMilli()
	}
	if record.Proxy.QuotaBlockedAt != nil {
		item.QuotaBlockedAt = record.Proxy.QuotaBlockedAt.UnixMilli()
	}
	item.StatusKind, item.RunningVersion = h.statusKind(ctx, record)
	return item, nil
}

type tunnelProjector struct{}

func stringValue(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func (h *tunnelProjector) statusKind(ctx *app.Context, record *dao.ConsoleTunnelRecord) (string, int64) {
	if record.Proxy.EffectiveStopped() || record.Client.DesiredState == pb.FRPDesiredState_FRP_DESIRED_STATE_STOPPED {
		return "stopped", 0
	}
	if record.Client.AgentID == nil || record.Client.FRPServerID == nil {
		return "failed", 0
	}
	connections := ctx.GetApp().GetControlConnections()
	var gatewayAgent models.Agent
	if err := ctx.GetApp().GetDBManager().GetDefaultDB().Select("agents.agent_id", "agents.last_seen_at").
		Joins("JOIN frp_servers ON frp_servers.agent_id = agents.agent_id").
		Where("frp_servers.frp_server_id = ?", *record.Client.FRPServerID).First(&gatewayAgent).Error; err == nil {
		gatewayOnline := (connections != nil && connections.AgentConnection(gatewayAgent.AgentID).GetOnline()) ||
			(!gatewayAgent.LastSeenAt.IsZero() && time.Since(gatewayAgent.LastSeenAt) <= 2*time.Minute)
		if !gatewayOnline {
			return "nodeOffline", 0
		}
	}
	if connections == nil || !connections.AgentConnection(*record.Client.AgentID).GetOnline() {
		var device models.Agent
		if err := ctx.GetApp().GetDBManager().GetDefaultDB().Select("last_seen_at").Where("agent_id = ?", *record.Client.AgentID).First(&device).Error; err != nil || device.LastSeenAt.IsZero() || time.Since(device.LastSeenAt) > 2*time.Minute {
			return "waitingDevice", 0
		}
	}
	if cache := ctx.GetApp().GetFRPClientRuntimeCache(); cache != nil {
		if runtimeRecord := cache.Get(*record.Client.AgentID, record.Client.FRPClientID); runtimeRecord != nil {
			runtime := runtimeRecord.Runtime
			applied := runtime.AppliedVersion
			if runtime.ApplyError != "" || runtime.RunError != "" || runtime.RestoreError != "" {
				return "failed", applied
			}
			for _, proxyStatus := range runtime.Proxies {
				if proxyStatus.GetErr() != "" {
					return "failed", applied
				}
			}
			if applied == record.Client.Version {
				return "running", applied
			}
			return "syncing", applied
		}
	}
	return "syncing", 0
}

func ListConsoleTunnels(ctx *app.Context, req *pb.ListConsoleTunnelsRequest) (*pb.ListConsoleTunnelsResponse, error) {
	sortField, sortDesc := "", false
	if sort := req.GetSort(); sort != nil {
		sortField = sort.GetField()
		sortDesc = sort.GetDesc()
	}
	records, total, err := dao.NewQuery(ctx).ListConsoleTunnels(common.GetUserInfo(ctx), dao.ConsoleTunnelFilter{
		Page: int(req.GetPage()), PageSize: int(req.GetPageSize()), Keyword: req.GetKeyword(),
		Protocol: req.GetProtocol(), NodeID: req.GetNodeId(), DeviceID: req.GetDeviceId(),
		StatusKind: req.GetStatus(), SortField: sortField, SortDesc: sortDesc,
	})
	if err != nil {
		return nil, err
	}
	projector := &tunnelProjector{}
	// 运行状态保存在内存运行报告中而非 SQL 列，按运行状态筛选时先投影过滤再分页。
	if req.GetStatus() != "" && req.GetStatus() != "stopped" {
		all, _, err := dao.NewQuery(ctx).ListConsoleTunnels(common.GetUserInfo(ctx), dao.ConsoleTunnelFilter{
			Page: 1, PageSize: 1000, Keyword: req.GetKeyword(), Protocol: req.GetProtocol(),
			NodeID: req.GetNodeId(), DeviceID: req.GetDeviceId(), SortField: sortField, SortDesc: sortDesc,
		})
		if err != nil {
			return nil, err
		}
		matched := make([]*pb.ConsoleTunnelItem, 0, len(all))
		for _, record := range all {
			item, err := projector.project(ctx, record)
			if err != nil {
				return nil, err
			}
			if item.StatusKind == req.GetStatus() {
				matched = append(matched, item)
			}
		}
		page, size := int(req.GetPage()), int(req.GetPageSize())
		if page < 1 {
			page = 1
		}
		if size < 1 || size > 100 {
			size = 20
		}
		start := min((page-1)*size, len(matched))
		end := min(start+size, len(matched))
		return &pb.ListConsoleTunnelsResponse{
			Status:  &pb.Status{Code: pb.RespCode_RESP_CODE_SUCCESS, Message: "ok"},
			Tunnels: matched[start:end], Total: int64(len(matched)),
		}, nil
	}
	items := make([]*pb.ConsoleTunnelItem, 0, len(records))
	for _, record := range records {
		item, err := projector.project(ctx, record)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return &pb.ListConsoleTunnelsResponse{
		Status: &pb.Status{Code: pb.RespCode_RESP_CODE_SUCCESS, Message: "ok"}, Tunnels: items, Total: total,
	}, nil
}

func GetConsoleTunnel(ctx *app.Context, req *pb.GetConsoleTunnelRequest) (*pb.GetConsoleTunnelResponse, error) {
	record, err := dao.NewQuery(ctx).GetConsoleTunnel(common.GetUserInfo(ctx), req.GetId())
	if err != nil {
		return nil, err
	}
	item, err := (&tunnelProjector{}).project(ctx, record)
	if err != nil {
		return nil, err
	}
	return &pb.GetConsoleTunnelResponse{Status: &pb.Status{Code: pb.RespCode_RESP_CODE_SUCCESS, Message: "ok"}, Tunnel: item}, nil
}

func CreateConsoleTunnel(ctx *app.Context, req *pb.CreateConsoleTunnelRequest) (*pb.CreateConsoleTunnelResponse, error) {
	return CreateConsoleTunnelForUser(ctx, common.GetUserInfo(ctx), req)
}

// CreateConsoleTunnelForUser 以指定用户身份创建控制台隧道，供管理员代用户新增隧道复用。
func CreateConsoleTunnelForUser(ctx *app.Context, user models.UserInfo, req *pb.CreateConsoleTunnelRequest) (*pb.CreateConsoleTunnelResponse, error) {
	name := strings.TrimSpace(req.GetName())
	if user == nil || !user.Valid() || name == "" || utf8.RuneCountInString(name) > 64 {
		return nil, fmt.Errorf("invalid tunnel name")
	}
	protocol := req.GetProtocol()
	isWeb := protocol == "http" || protocol == "https"
	if protocol != "tcp" && protocol != "udp" && !isWeb {
		return nil, fmt.Errorf("only tcp, udp, http and https tunnels are supported")
	}
	if req.GetLocalPort() < 1 || req.GetLocalPort() > 65535 {
		return nil, fmt.Errorf("invalid local port")
	}
	if err := defs.ValidateBandwidthLimitMbps(req.GetBandwidthLimitMbps()); err != nil {
		return nil, err
	}
	if err := defs.ValidateTrafficQuotaBytes(req.GetQuotaBytes()); err != nil {
		return nil, err
	}
	localIP := strings.TrimSpace(req.GetLocalAddress())
	if localIP == "" {
		localIP = "127.0.0.1"
	}
	server, err := requireSharedServerForUser(ctx, user, req.GetNodeId())
	if err != nil {
		return nil, err
	}
	if !serverSharingSupports(server, protocol) {
		return nil, fmt.Errorf("gateway does not support protocol %s", protocol)
	}
	proxyView := map[string]any{
		"name": name, "type": protocol, "localIP": localIP, "localPort": req.GetLocalPort(),
	}
	autoAllocatePort := false
	publicURL := ""
	vhostPort, standardPort := 0, 0
	if isWeb {
		if req.GetDomainId() == "" {
			return nil, fmt.Errorf("domain_id is required for http and https tunnels")
		}
		httpPort, httpsPort, err := server.ResolvedVhostPorts()
		if err != nil {
			return nil, fmt.Errorf("invalid gateway config: %w", err)
		}
		vhostPort, standardPort = httpPort, 80
		if protocol == "https" {
			vhostPort, standardPort = httpsPort, 443
		}
		if vhostPort <= 0 {
			return nil, fmt.Errorf("gateway has not configured a valid %s vhost port", protocol)
		}
	} else {
		remotePort := int(req.GetRemotePort())
		if remotePort != 0 && (remotePort < server.Sharing.Data().PortRangeStart || remotePort > server.Sharing.Data().PortRangeEnd) {
			return nil, fmt.Errorf("remote port is outside the shared port range")
		}
		proxyView["remotePort"] = remotePort
		autoAllocatePort = remotePort == 0
		if remotePort > 0 && len(server.AccessHosts) > 0 {
			publicURL = fmt.Sprintf("%s://%s:%d", protocol, server.AccessHosts[0], remotePort)
		}
	}

	placement := dao.FRPServicePlacement{
		AgentID: req.GetDeviceId(), FRPServerID: req.GetNodeId(), ConsoleManaged: true,
		IdempotencyKey: req.GetIdempotencyKey(), AutoAllocatePort: autoAllocatePort,
		BandwidthLimitMbps: int(req.GetBandwidthLimitMbps()), QuotaBytes: req.GetQuotaBytes(),
	}
	var result *dao.FRPServiceMutationResult
	db := ctx.GetApp().GetDBManager().GetDefaultDB().WithContext(ctx.GetCtx())
	err = db.Transaction(func(tx *gorm.DB) error {
		if isWeb {
			// 对域名行加 FOR UPDATE 锁，串行化并发绑定并拒绝未验证、他人或已绑定域名。
			var domain models.UserDomain
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
				Where("tenant_id = ? AND owner_user_id = ? AND domain_id = ?", user.GetTenantID(), user.GetUserID(), req.GetDomainId()).
				First(&domain).Error; err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					return fmt.Errorf("domain is not available for the current user")
				}
				return err
			}
			if domain.VerifyStatus != models.DomainVerifyVerified {
				return fmt.Errorf("domain is not verified")
			}
			proxyView["customDomains"] = []string{domain.Hostname}
			publicURL = fmt.Sprintf("%s://%s", protocol, domain.Hostname)
			if vhostPort != standardPort {
				publicURL = fmt.Sprintf("%s:%d", publicURL, vhostPort)
			}
			if domain.BoundProxyID != nil && *domain.BoundProxyID != "" {
				// 相同幂等键的网络重试在首次成功后会看到域名已绑定，需按原参数返回已创建的隧道。
				if req.GetIdempotencyKey() != "" {
					raw, err := json.Marshal(map[string]any{"proxies": []map[string]any{proxyView}})
					if err != nil {
						return err
					}
					existing, err := dao.NewMutation(ctx).FindIdempotentFRPServiceWithTx(tx, user, placement, frpconfig.ProxySource{Raw: raw, Format: pb.FRPConfigFormat_FRP_CONFIG_FORMAT_JSON})
					if err != nil {
						return err
					}
					if existing != nil && existing.FRPClientProxyID == *domain.BoundProxyID {
						result = &dao.FRPServiceMutationResult{Proxy: existing}
						return nil
					}
				}
				return fmt.Errorf("domain is already bound to a tunnel")
			}
		}
		raw, err := json.Marshal(map[string]any{"proxies": []map[string]any{proxyView}})
		if err != nil {
			return err
		}
		result, err = dao.NewMutation(ctx).CreateFRPServiceWithTx(tx, user, placement, frpconfig.ProxySource{Raw: raw, Format: pb.FRPConfigFormat_FRP_CONFIG_FORMAT_JSON}, publicURL)
		if err != nil {
			return err
		}
		if isWeb {
			return tx.Model(&models.UserDomain{}).
				Where("tenant_id = ? AND owner_user_id = ? AND domain_id = ?", user.GetTenantID(), user.GetUserID(), req.GetDomainId()).
				Update("bound_proxy_id", result.Proxy.FRPClientProxyID).Error
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if len(result.Changes) > 0 {
		proxy.NotifyFRPServiceChanges(ctx, result.Changes)
	}
	item, err := projectTunnelByIDForUser(ctx, user, result.Proxy.FRPClientProxyID)
	if err != nil {
		return nil, err
	}
	return &pb.CreateConsoleTunnelResponse{Status: &pb.Status{Code: pb.RespCode_RESP_CODE_SUCCESS, Message: "ok"}, Tunnel: item}, nil
}

func UpdateConsoleTunnel(ctx *app.Context, req *pb.UpdateConsoleTunnelRequest) (*pb.UpdateConsoleTunnelResponse, error) {
	result, err := dao.NewMutation(ctx).UpdateConsoleTunnelTarget(common.GetUserInfo(ctx), req.GetId(), req.GetExpectedVersion(), req.GetLocalAddress(), int(req.GetLocalPort()))
	if err != nil {
		return nil, err
	}
	proxy.NotifyFRPServiceChanges(ctx, result.Changes)
	item, err := projectTunnelByID(ctx, req.GetId())
	if err != nil {
		return nil, err
	}
	return &pb.UpdateConsoleTunnelResponse{Status: &pb.Status{Code: pb.RespCode_RESP_CODE_SUCCESS, Message: "ok"}, Tunnel: item}, nil
}

func SetConsoleTunnelStopped(ctx *app.Context, req *pb.SetConsoleTunnelStoppedRequest) (*pb.SetConsoleTunnelStoppedResponse, error) {
	result, err := dao.NewMutation(ctx).SetConsoleTunnelStopped(common.GetUserInfo(ctx), req.GetId(), req.GetExpectedVersion(), req.GetStopped())
	if err != nil {
		return nil, err
	}
	proxy.NotifyFRPServiceChanges(ctx, result.Changes)
	item, err := projectTunnelByID(ctx, req.GetId())
	if err != nil {
		return nil, err
	}
	return &pb.SetConsoleTunnelStoppedResponse{Status: &pb.Status{Code: pb.RespCode_RESP_CODE_SUCCESS, Message: "ok"}, Tunnel: item}, nil
}

func DeleteConsoleTunnel(ctx *app.Context, req *pb.DeleteConsoleTunnelRequest) (*pb.DeleteConsoleTunnelResponse, error) {
	user := common.GetUserInfo(ctx)
	record, err := dao.NewQuery(ctx).GetConsoleTunnel(user, req.GetId())
	if err != nil {
		return nil, err
	}
	result, err := dao.NewMutation(ctx).DeleteFRPService(user, record.Proxy.FRPClientID, req.GetId(), req.GetExpectedVersion())
	if err != nil {
		return nil, err
	}
	proxy.NotifyFRPServiceChanges(ctx, result.Changes)
	return &pb.DeleteConsoleTunnelResponse{Status: &pb.Status{Code: pb.RespCode_RESP_CODE_SUCCESS, Message: "ok"}}, nil
}

// PurchaseConsoleTrafficPackage 为当前用户自己的隧道购买流量包。当前未接入支付，调用即直接到账。
func PurchaseConsoleTrafficPackage(ctx *app.Context, req *pb.PurchaseConsoleTrafficPackageRequest) (*pb.PurchaseConsoleTrafficPackageResponse, error) {
	user := common.GetUserInfo(ctx)
	if user == nil || !user.Valid() {
		return nil, fmt.Errorf("invalid user")
	}
	tunnelID := strings.TrimSpace(req.GetTunnelId())
	if tunnelID == "" {
		tunnelID = strings.TrimSpace(req.GetFrpClientProxyId())
	}
	if tunnelID == "" {
		return nil, fmt.Errorf("tunnel_id is required")
	}
	record, err := dao.NewQuery(ctx).GetConsoleTunnel(user, tunnelID)
	if err != nil {
		return nil, err
	}
	if record.Client.OwnerUserID != user.GetUserID() || record.Client.TenantID != user.GetTenantID() {
		return nil, gorm.ErrRecordNotFound
	}
	packageBytes, err := defs.ResolveTrafficPackageBytes(req.GetPackageId(), req.GetPackageBytes())
	if err != nil {
		return nil, err
	}
	result, err := bizquota.GrantTrafficPackage(ctx, record.Client.TenantID, tunnelID, packageBytes, defs.TrafficPackageSourceConsolePurchase, user.GetUserID(), "")
	if err != nil {
		return nil, err
	}
	item, err := projectTunnelByIDForUser(ctx, user, tunnelID)
	if err != nil {
		return nil, err
	}
	message := "支付尚未接入，流量包已直接到账"
	if hasEffectiveRecovery(result, trafficquota.TransitionRecoveredPackage) {
		message += "，隧道已自动恢复"
	}
	return &pb.PurchaseConsoleTrafficPackageResponse{
		Status: &pb.Status{Code: pb.RespCode_RESP_CODE_SUCCESS, Message: "ok"},
		Tunnel: item, Message: message,
	}, nil
}

func hasEffectiveRecovery(result *dao.QuotaMutationResult, kind string) bool {
	if result == nil {
		return false
	}
	for _, transition := range result.Transitions {
		if transition.Kind == kind && !transition.ManuallyStopped {
			return true
		}
	}
	return false
}

func requireSharedServer(ctx *app.Context, serverID string) (*models.FRPServer, error) {
	return requireSharedServerForUser(ctx, common.GetUserInfo(ctx), serverID)
}

func requireSharedServerForUser(ctx *app.Context, user models.UserInfo, serverID string) (*models.FRPServer, error) {
	var server models.FRPServer
	err := ctx.GetApp().GetDBManager().GetDefaultDB().Where("tenant_id = ? AND frp_server_id = ?", user.GetTenantID(), serverID).First(&server).Error
	if errors.Is(err, gorm.ErrRecordNotFound) || !server.Sharing.Data().Enabled {
		return nil, fmt.Errorf("shared gateway is not available")
	}
	return &server, err
}

func serverSharingSupports(server *models.FRPServer, protocol string) bool {
	for _, item := range server.Sharing.Data().Protocols {
		if item == protocol {
			return true
		}
	}
	return false
}
