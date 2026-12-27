package admin

import (
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/VaalaCat/frp-panel/biz/master/console"
	"github.com/VaalaCat/frp-panel/biz/master/frp/client/proxy"
	bizquota "github.com/VaalaCat/frp-panel/biz/master/quota"
	"github.com/VaalaCat/frp-panel/defs"
	"github.com/VaalaCat/frp-panel/models"
	"github.com/VaalaCat/frp-panel/pb"
	"github.com/VaalaCat/frp-panel/services/app"
	"github.com/VaalaCat/frp-panel/services/dao"
	"github.com/VaalaCat/frp-panel/services/trafficquota"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type adminTunnelView struct {
	Item     *pb.AdminTunnelItem
	UserName string
	Email    string
}

func adminTunnelStatus(kind string) string {
	switch kind {
	case "running":
		return "running"
	case "stopped":
		return "stopped"
	case "failed":
		return "apply_failed"
	case "nodeOffline":
		return "node_offline"
	case "waitingDevice":
		return "pending_connect"
	case "syncing":
		return "pending_update"
	default:
		return "pending_update"
	}
}

func adminTunnelStatusLabel(status string) string {
	switch status {
	case "running":
		return "运行中"
	case "pending_update":
		return "待更新"
	case "pending_connect":
		return "待接入"
	case "node_offline":
		return "节点离线"
	case "apply_failed":
		return "应用失败"
	case "stopped":
		return "已停用"
	default:
		return status
	}
}

func tunnelViewFromRecord(ctx *app.Context, record *dao.ConsoleTunnelRecord, users map[int]*models.UserEntity) (*adminTunnelView, error) {
	item, err := console.ProjectConsoleTunnel(ctx, record)
	if err != nil {
		return nil, err
	}
	userID := record.Client.OwnerUserID
	userName, email := "", ""
	if user := users[userID]; user != nil {
		userName = user.UserName
		email = user.Email
	}
	publicEntry := item.PublicUrl
	if publicEntry == "" && item.RemotePort > 0 {
		publicEntry = ":" + strconv.Itoa(int(item.RemotePort))
	}
	adminItem := &pb.AdminTunnelItem{
		Id:                     item.Id,
		Name:                   item.Name,
		Protocol:               item.Protocol,
		Status:                 adminTunnelStatus(item.StatusKind),
		UserId:                 int64(userID),
		UserName:               userName,
		NodeId:                 item.NodeId,
		NodeName:               item.NodeName,
		PublicEntry:            publicEntry,
		LocalAddress:           item.LocalAddress,
		LocalPort:              item.LocalPort,
		RemotePort:             item.RemotePort,
		PublicUrl:              item.PublicUrl,
		Version:                item.Version,
		CreatedAt:              item.CreatedAt,
		UpdatedAt:              item.UpdatedAt,
		BandwidthLimitMbps:     item.BandwidthLimitMbps,
		QuotaBytes:             item.QuotaBytes,
		QuotaCycleStartedAt:    item.QuotaCycleStartedAt,
		QuotaCycleEndsAt:       item.QuotaCycleEndsAt,
		QuotaCycleUsedOutBytes: item.QuotaCycleUsedOutBytes,
		PackageBalanceBytes:    item.PackageBalanceBytes,
		QuotaRemainingBytes:    item.QuotaRemainingBytes,
		QuotaBlocked:           item.QuotaBlocked,
		QuotaBlockedAt:         item.QuotaBlockedAt,
		QuotaUnlimited:         item.QuotaUnlimited,
		Stopped:                item.Stopped,
	}
	return &adminTunnelView{Item: adminItem, UserName: userName, Email: email}, nil
}

func loadAdminTunnelViews(ctx *app.Context, adminUser models.UserInfo) ([]*adminTunnelView, error) {
	records, err := dao.NewQuery(ctx).ListAllConsoleTunnels(adminUser, dao.ConsoleTunnelFilter{})
	if err != nil {
		return nil, err
	}
	users := userNameMap(dbOf(ctx))
	views := make([]*adminTunnelView, 0, len(records))
	for _, record := range records {
		view, err := tunnelViewFromRecord(ctx, record, users)
		if err != nil {
			return nil, err
		}
		views = append(views, view)
	}
	return views, nil
}

func filterTunnelViews(views []*adminTunnelView, keyword, protocol, status string) []*adminTunnelView {
	kw := strings.ToLower(strings.TrimSpace(keyword))
	protocol = strings.ToLower(strings.TrimSpace(protocol))
	status = strings.TrimSpace(status)
	out := make([]*adminTunnelView, 0, len(views))
	for _, view := range views {
		item := view.Item
		if protocol != "" && protocol != "all" && strings.ToLower(item.Protocol) != protocol {
			continue
		}
		if status != "" && status != "all" && item.Status != status {
			continue
		}
		if kw != "" {
			haystack := strings.ToLower(strings.Join([]string{
				item.Name, item.PublicEntry, item.PublicUrl, item.NodeName, view.UserName, view.Email,
			}, " "))
			if !strings.Contains(haystack, kw) {
				continue
			}
		}
		out = append(out, view)
	}
	return out
}

// ListAdminTunnels 分页返回所有用户的控制台隧道。
func ListAdminTunnels(ctx *app.Context, req *pb.ListAdminTunnelsRequest) (*pb.ListAdminTunnelsResponse, error) {
	adminUser := currentUser(ctx)
	if adminUser == nil {
		return nil, forbiddenErr("permission denied")
	}
	status := strings.TrimSpace(req.GetStatus())
	if status != "" && status != "all" {
		switch status {
		case "running", "pending_update", "pending_connect", "node_offline", "apply_failed", "stopped":
		default:
			return nil, invalidErr("invalid tunnel status filter")
		}
	}
	views, err := loadAdminTunnelViews(ctx, adminUser)
	if err != nil {
		return nil, err
	}
	views = filterTunnelViews(views, req.GetKeyword(), req.GetProtocol(), status)
	total := int64(len(views))
	page, size := normalizePage(req.GetPage(), req.GetPageSize())
	start := (page - 1) * size
	if start > len(views) {
		start = len(views)
	}
	end := start + size
	if end > len(views) {
		end = len(views)
	}
	items := make([]*pb.AdminTunnelItem, 0, end-start)
	for _, view := range views[start:end] {
		items = append(items, view.Item)
	}
	return &pb.ListAdminTunnelsResponse{Status: okStatus(), Tunnels: items, Total: total}, nil
}

func loadTargetUser(ctx *app.Context, userID int64) (*models.UserEntity, error) {
	if userID <= 0 {
		user := currentUser(ctx)
		if user == nil {
			return nil, forbiddenErr("invalid user")
		}
		if entity, ok := user.(*models.UserEntity); ok {
			return entity, nil
		}
		return nil, invalidErr("invalid target user")
	}
	var user models.User
	if err := dbOf(ctx).First(&user, userID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, notFoundErr("user not found")
		}
		return nil, err
	}
	return user.UserEntity, nil
}

func resolveTunnelTargetUser(ctx *app.Context, adminUser models.UserInfo, id string) (*dao.ConsoleTunnelRecord, *models.UserEntity, error) {
	record, err := dao.NewQuery(ctx).GetConsoleTunnel(adminUser, id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil, notFoundErr("tunnel not found")
		}
		return nil, nil, err
	}
	var user models.User
	err = dbOf(ctx).Where("user_id = ? AND tenant_id = ?", record.Client.OwnerUserID, record.Client.TenantID).First(&user).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil, notFoundErr("tunnel owner not found")
		}
		return nil, nil, err
	}
	return record, user.UserEntity, nil
}

// CreateAdminTunnel 管理员为指定用户创建隧道（缺省为当前管理员）。
func CreateAdminTunnel(ctx *app.Context, req *pb.CreateAdminTunnelRequest) (*pb.CreateAdminTunnelResponse, error) {
	db := dbOf(ctx)
	target, err := loadTargetUser(ctx, req.GetUserId())
	if err != nil {
		return nil, err
	}
	if !target.Valid() {
		return nil, invalidErr("target user is disabled")
	}
	var agent models.Agent
	err = db.Where("tenant_id = ? AND owner_user_id = ?", target.GetTenantID(), target.GetUserID()).
		Order("created_at ASC, agent_id ASC").First(&agent).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		secret, secretErr := randomHex(32)
		if secretErr != nil {
			return nil, secretErr
		}
		agent = models.Agent{
			AgentID: uuid.NewString(),
			Name:    truncateRunes(target.GetUserName()+"-device", 255),
			Secret:  secret,
		}
		if createErr := dao.NewMutation(ctx).CreateAgent(target, &agent); createErr != nil {
			return nil, createErr
		}
	} else if err != nil {
		return nil, err
	}
	consoleReq := &pb.CreateConsoleTunnelRequest{
		Name:               req.GetName(),
		Protocol:           req.GetProtocol(),
		DeviceId:           agent.AgentID,
		NodeId:             req.GetNodeId(),
		LocalAddress:       req.GetLocalAddress(),
		LocalPort:          req.GetLocalPort(),
		RemotePort:         req.GetRemotePort(),
		IdempotencyKey:     req.GetIdempotencyKey(),
		DomainId:           req.GetDomainId(),
		BandwidthLimitMbps: req.GetBandwidthLimitMbps(),
		QuotaBytes:         req.GetQuotaBytes(),
	}
	created, err := console.CreateConsoleTunnelForUser(ctx, target, consoleReq)
	if err != nil {
		return nil, err
	}
	record, err := dao.NewQuery(ctx).GetConsoleTunnel(target, created.GetTunnel().GetId())
	if err != nil {
		return nil, err
	}
	users := map[int]*models.UserEntity{target.UserID: target}
	view, err := tunnelViewFromRecord(ctx, record, users)
	if err != nil {
		return nil, err
	}
	return &pb.CreateAdminTunnelResponse{Status: okStatus(), Tunnel: view.Item}, nil
}

func reloadAdminTunnel(ctx *app.Context, adminUser models.UserInfo, id string) (*pb.AdminTunnelItem, error) {
	record, err := dao.NewQuery(ctx).GetConsoleTunnel(adminUser, id)
	if err != nil {
		return nil, err
	}
	view, err := tunnelViewFromRecord(ctx, record, userNameMap(dbOf(ctx)))
	if err != nil {
		return nil, err
	}
	return view.Item, nil
}

// UpdateAdminTunnel 修改隧道本地目标地址与端口。
func UpdateAdminTunnel(ctx *app.Context, req *pb.UpdateAdminTunnelRequest) (*pb.UpdateAdminTunnelResponse, error) {
	adminUser := currentUser(ctx)
	if adminUser == nil {
		return nil, forbiddenErr("permission denied")
	}
	record, target, err := resolveTunnelTargetUser(ctx, adminUser, req.GetId())
	if err != nil {
		return nil, err
	}
	hasLocal := strings.TrimSpace(req.GetLocalAddress()) != "" || req.GetLocalPort() != 0
	hasLimits := req.BandwidthLimitMbps != nil || req.QuotaBytes != nil
	if !hasLocal && !hasLimits {
		return nil, invalidErr("no tunnel fields to update")
	}
	if hasLocal && (strings.TrimSpace(req.GetLocalAddress()) == "" || req.GetLocalPort() < 1 || req.GetLocalPort() > 65535) {
		return nil, invalidErr("invalid local target")
	}
	var bandwidthLimit *int
	var quotaBytes *int64
	if req.BandwidthLimitMbps != nil {
		if err := defs.ValidateBandwidthLimitMbps(req.GetBandwidthLimitMbps()); err != nil {
			return nil, invalidErr(err.Error())
		}
		value := int(req.GetBandwidthLimitMbps())
		bandwidthLimit = &value
	}
	if req.QuotaBytes != nil {
		if err := defs.ValidateTrafficQuotaBytes(req.GetQuotaBytes()); err != nil {
			return nil, invalidErr(err.Error())
		}
		value := req.GetQuotaBytes()
		quotaBytes = &value
	}
	version := req.GetExpectedVersion()
	if version == 0 {
		version = record.Client.Version
	}
	currentVersion := version
	if hasLocal {
		result, err := dao.NewMutation(ctx).UpdateConsoleTunnelTarget(target, req.GetId(), currentVersion, req.GetLocalAddress(), int(req.GetLocalPort()))
		if err != nil {
			return nil, err
		}
		proxy.NotifyFRPServiceChanges(ctx, result.Changes)
		currentVersion = result.Client.Version
	}
	if hasLimits {
		if _, err := bizquota.UpdateTunnelLimits(ctx, record.Client.TenantID, req.GetId(), currentVersion, bandwidthLimit, quotaBytes); err != nil {
			return nil, err
		}
	}
	item, err := reloadAdminTunnel(ctx, adminUser, req.GetId())
	if err != nil {
		return nil, err
	}
	return &pb.UpdateAdminTunnelResponse{Status: okStatus(), Tunnel: item}, nil
}

// GrantAdminTrafficPackage 管理员为指定隧道发放流量包，立即到账并支持阻断后自动恢复。
func GrantAdminTrafficPackage(ctx *app.Context, req *pb.GrantAdminTrafficPackageRequest) (*pb.GrantAdminTrafficPackageResponse, error) {
	adminUser := currentUser(ctx)
	if adminUser == nil {
		return nil, forbiddenErr("permission denied")
	}
	tunnelID := strings.TrimSpace(req.GetId())
	if tunnelID == "" {
		tunnelID = strings.TrimSpace(req.GetTunnelId())
	}
	if tunnelID == "" {
		tunnelID = strings.TrimSpace(req.GetFrpClientProxyId())
	}
	if tunnelID == "" {
		return nil, invalidErr("tunnel id is required")
	}
	record, _, err := resolveTunnelTargetUser(ctx, adminUser, tunnelID)
	if err != nil {
		return nil, err
	}
	packageBytes, err := defs.ResolveTrafficPackageBytes(req.GetPackageId(), req.GetPackageBytes())
	if err != nil {
		return nil, invalidErr(err.Error())
	}
	result, err := bizquota.GrantTrafficPackage(ctx, record.Client.TenantID, tunnelID, packageBytes, defs.TrafficPackageSourceAdmin, adminUser.GetUserID(), strings.TrimSpace(req.GetNote()))
	if err != nil {
		return nil, err
	}
	item, err := reloadAdminTunnel(ctx, adminUser, tunnelID)
	if err != nil {
		return nil, err
	}
	message := "流量包已发放并到账"
	if result != nil {
		for _, transition := range result.Transitions {
			if transition.Kind == trafficquota.TransitionRecoveredPackage && !transition.ManuallyStopped {
				message += "，隧道已自动恢复"
			}
		}
	}
	return &pb.GrantAdminTrafficPackageResponse{Status: okStatus(), Tunnel: item, Message: message}, nil
}

// ToggleAdminTunnel 启停隧道。
func ToggleAdminTunnel(ctx *app.Context, req *pb.ToggleAdminTunnelRequest) (*pb.ToggleAdminTunnelResponse, error) {
	adminUser := currentUser(ctx)
	if adminUser == nil {
		return nil, forbiddenErr("permission denied")
	}
	record, target, err := resolveTunnelTargetUser(ctx, adminUser, req.GetId())
	if err != nil {
		return nil, err
	}
	version := req.GetExpectedVersion()
	if version == 0 {
		version = record.Client.Version
	}
	result, err := dao.NewMutation(ctx).SetConsoleTunnelStopped(target, req.GetId(), version, req.GetStopped())
	if err != nil {
		return nil, err
	}
	proxy.NotifyFRPServiceChanges(ctx, result.Changes)
	item, err := reloadAdminTunnel(ctx, adminUser, req.GetId())
	if err != nil {
		return nil, err
	}
	return &pb.ToggleAdminTunnelResponse{Status: okStatus(), Tunnel: item}, nil
}

// DeleteAdminTunnel 删除任意用户的隧道。
func DeleteAdminTunnel(ctx *app.Context, req *pb.DeleteAdminTunnelRequest) (*pb.DeleteAdminTunnelResponse, error) {
	adminUser := currentUser(ctx)
	if adminUser == nil {
		return nil, forbiddenErr("permission denied")
	}
	record, target, err := resolveTunnelTargetUser(ctx, adminUser, req.GetId())
	if err != nil {
		return nil, err
	}
	version := req.GetExpectedVersion()
	if version == 0 {
		version = record.Client.Version
	}
	result, err := dao.NewMutation(ctx).DeleteFRPService(target, record.Client.FRPClientID, req.GetId(), version)
	if err != nil {
		return nil, err
	}
	proxy.NotifyFRPServiceChanges(ctx, result.Changes)
	return &pb.DeleteAdminTunnelResponse{Status: okStatus()}, nil
}

// ExportAdminTunnels 按筛选条件导出隧道 CSV。
func ExportAdminTunnels(ctx *app.Context, req *pb.ListAdminTunnelsRequest) (*pb.ExportAdminDataResponse, error) {
	adminUser := currentUser(ctx)
	if adminUser == nil {
		return nil, forbiddenErr("permission denied")
	}
	views, err := loadAdminTunnelViews(ctx, adminUser)
	if err != nil {
		return nil, err
	}
	views = filterTunnelViews(views, req.GetKeyword(), req.GetProtocol(), req.GetStatus())
	sort.SliceStable(views, func(i, j int) bool {
		return views[i].Item.UpdatedAt > views[j].Item.UpdatedAt
	})
	rows := [][]string{{"隧道名称", "协议", "状态", "所属用户", "中转节点", "公网入口", "内网目标", "更新时间"}}
	for _, view := range views {
		item := view.Item
		target := item.LocalAddress
		if item.LocalPort > 0 {
			target = target + ":" + strconv.Itoa(int(item.LocalPort))
		}
		rows = append(rows, []string{
			item.Name,
			strings.ToUpper(item.Protocol),
			adminTunnelStatusLabel(item.Status),
			view.UserName,
			item.NodeName,
			item.PublicEntry,
			target,
			formatTimeMs(item.UpdatedAt),
		})
	}
	content, err := csvString(rows)
	if err != nil {
		return nil, fmt.Errorf("encode csv: %w", err)
	}
	return &pb.ExportAdminDataResponse{Status: okStatus(), Filename: filenameWithTime("tunnels"), Content: content}, nil
}
