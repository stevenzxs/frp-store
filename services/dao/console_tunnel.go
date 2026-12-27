package dao

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/VaalaCat/frp-panel/models"
	"github.com/VaalaCat/frp-panel/pb"
	"github.com/VaalaCat/frp-panel/services/frpconfig"
	"gorm.io/gorm"
)

// ConsoleTunnelRecord 聚合控制台隧道及其父连接器、所属设备与目标网关。
type ConsoleTunnelRecord struct {
	Proxy      *models.FRPClientProxy
	Client     *models.FRPClient
	AgentName  string
	ServerName string
}

// ConsoleTunnelFilter 描述控制台隧道列表的分页与筛选条件。
type ConsoleTunnelFilter struct {
	Page       int
	PageSize   int
	Keyword    string
	Protocol   string
	NodeID     string
	DeviceID   string
	StatusKind string
	SortField  string
	SortDesc   bool
}

func consoleTunnelQuery(db *gorm.DB, user models.UserInfo) *gorm.DB {
	return applyJoinedOwnerScope(db.Model(&models.FRPClientProxy{}), user, "frp_clients").
		Joins("JOIN frp_clients ON frp_clients.frp_client_id = frp_client_proxies.frp_client_id AND frp_clients.tenant_id = frp_client_proxies.tenant_id").
		Where("frp_client_proxies.console_managed = ? AND frp_clients.config_mode = ?", true, models.FRPConfigModeStructured)
}

// GetConsoleTunnel 读取属于当前用户的控制台隧道。
func (q *frpClientQueryImpl) GetConsoleTunnel(user models.UserInfo, id string) (*ConsoleTunnelRecord, error) {
	if user == nil || !user.Valid() || id == "" {
		return nil, fmt.Errorf("invalid console tunnel query")
	}
	var record ConsoleTunnelRecord
	err := q.db().WithContext(requestDBContext(q.ctx)).Transaction(func(tx *gorm.DB) error {
		if err := consoleTunnelQuery(tx, user).
			Select("frp_client_proxies.*").Where("frp_client_proxies.frp_client_proxy_id = ?", id).First(&record.Proxy).Error; err != nil {
			return err
		}
		if err := tx.Where("tenant_id = ? AND frp_client_id = ?", user.GetTenantID(), record.Proxy.FRPClientID).First(&record.Client).Error; err != nil {
			return err
		}
		var agent models.Agent
		if record.Client.AgentID != nil && tx.Select("name").Where("agent_id = ?", *record.Client.AgentID).First(&agent).Error == nil {
			record.AgentName = agent.Name
		}
		var server models.FRPServer
		if record.Client.FRPServerID != nil && tx.Select("name").Where("frp_server_id = ?", *record.Client.FRPServerID).First(&server).Error == nil {
			record.ServerName = server.Name
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &record, nil
}

// ListConsoleTunnels 按属主与筛选条件分页查询控制台隧道。
func (q *frpClientQueryImpl) ListConsoleTunnels(user models.UserInfo, filter ConsoleTunnelFilter) ([]*ConsoleTunnelRecord, int64, error) {
	if user == nil || !user.Valid() {
		return nil, 0, fmt.Errorf("invalid console tunnel list user")
	}
	if filter.Page < 1 {
		filter.Page = 1
	}
	if filter.PageSize < 1 || filter.PageSize > 100 {
		filter.PageSize = 20
	}
	var proxies []models.FRPClientProxy
	var total int64
	err := q.db().WithContext(requestDBContext(q.ctx)).Transaction(func(tx *gorm.DB) error {
		base := consoleTunnelQuery(tx, user)
		if filter.Keyword != "" {
			base = base.Where("frp_client_proxies.name LIKE ?", "%"+strings.TrimSpace(filter.Keyword)+"%")
		}
		if filter.Protocol != "" {
			base = base.Where("frp_client_proxies.proxy_type = ?", filter.Protocol)
		}
		if filter.NodeID != "" {
			base = base.Where("frp_clients.frp_server_id = ?", filter.NodeID)
		}
		if filter.DeviceID != "" {
			base = base.Where("frp_clients.agent_id = ?", filter.DeviceID)
		}
		if filter.StatusKind == "stopped" {
			base = base.Where("(frp_client_proxies.stopped = ? OR frp_client_proxies.quota_blocked = ?)", true, true)
		}
		if err := base.Count(&total).Error; err != nil {
			return err
		}
		order := "LOWER(frp_client_proxies.name) ASC"
		if filter.SortField == "created_at" {
			order = "frp_client_proxies.created_at DESC"
			if !filter.SortDesc {
				order = "frp_client_proxies.created_at ASC"
			}
		} else if filter.SortDesc {
			order = "LOWER(frp_client_proxies.name) DESC"
		}
		return base.Order(order).Offset((filter.Page - 1) * filter.PageSize).Limit(filter.PageSize).Find(&proxies).Error
	})
	if err != nil {
		return nil, 0, err
	}
	records := make([]*ConsoleTunnelRecord, 0, len(proxies))
	for _, proxy := range proxies {
		record, err := q.GetConsoleTunnel(user, proxy.FRPClientProxyID)
		if err != nil {
			return nil, 0, err
		}
		records = append(records, record)
	}
	return records, total, nil
}

// ListAllConsoleTunnels 返回符合筛选条件的全部控制台隧道，供管理后台自行分页与按用户筛选。
func (q *frpClientQueryImpl) ListAllConsoleTunnels(user models.UserInfo, filter ConsoleTunnelFilter) ([]*ConsoleTunnelRecord, error) {
	if user == nil || !user.Valid() {
		return nil, fmt.Errorf("invalid console tunnel list user")
	}
	var proxies []models.FRPClientProxy
	err := q.db().WithContext(requestDBContext(q.ctx)).Transaction(func(tx *gorm.DB) error {
		base := consoleTunnelQuery(tx, user)
		if filter.Protocol != "" {
			base = base.Where("frp_client_proxies.proxy_type = ?", filter.Protocol)
		}
		if filter.NodeID != "" {
			base = base.Where("frp_clients.frp_server_id = ?", filter.NodeID)
		}
		if filter.DeviceID != "" {
			base = base.Where("frp_clients.agent_id = ?", filter.DeviceID)
		}
		return base.Select("frp_client_proxies.*").Order("frp_client_proxies.updated_at DESC, frp_client_proxies.frp_client_proxy_id ASC").Find(&proxies).Error
	})
	if err != nil {
		return nil, err
	}
	records := make([]*ConsoleTunnelRecord, 0, len(proxies))
	for _, proxy := range proxies {
		record, err := q.GetConsoleTunnel(user, proxy.FRPClientProxyID)
		if err != nil {
			return nil, err
		}
		records = append(records, record)
	}
	return records, nil
}

// UpdateConsoleTunnelTarget 仅修改控制台隧道的本地目标地址与端口。
func (m *frpClientMutationImpl) UpdateConsoleTunnelTarget(user models.UserInfo, id string, expectedVersion int64, localIP string, localPort int) (*FRPServiceMutationResult, error) {
	if localIP == "" || localPort < 1 || localPort > 65535 {
		return nil, fmt.Errorf("invalid local target")
	}
	query := NewQuery(m.ctx)
	record, err := query.GetConsoleTunnel(user, id)
	if err != nil {
		return nil, err
	}
	if record.Client.Version != expectedVersion {
		return nil, ErrFRPClientVersionConflict
	}
	var doc struct {
		Proxies []map[string]any `json:"proxies"`
	}
	if err := json.Unmarshal(record.Proxy.RawConfig, &doc); err != nil || len(doc.Proxies) == 0 {
		return nil, fmt.Errorf("invalid stored tunnel config")
	}
	doc.Proxies[0]["localIP"] = localIP
	doc.Proxies[0]["localPort"] = localPort
	updated, err := json.Marshal(doc)
	if err != nil {
		return nil, err
	}
	source := frpconfig.ProxySource{Raw: updated, Format: pb.FRPConfigFormat_FRP_CONFIG_FORMAT_JSON}
	return m.UpdateFRPService(user, record.Proxy.FRPClientID, id, expectedVersion, nil, &source, nil, nil)
}

// SetConsoleTunnelStopped 切换隧道启停状态；关闭共享后禁止重新启用存量隧道。
func (m *frpClientMutationImpl) SetConsoleTunnelStopped(user models.UserInfo, id string, expectedVersion int64, stopped bool) (*FRPServiceMutationResult, error) {
	record, err := NewQuery(m.ctx).GetConsoleTunnel(user, id)
	if err != nil {
		return nil, err
	}
	if !stopped && record.Client.FRPServerID != nil {
		server, err := requireUsableServiceServer(m.ctx.GetApp().GetDBManager().GetDefaultDB(), user, *record.Client.FRPServerID)
		if err != nil {
			return nil, err
		}
		if server.Sharing.Data().Enabled == false && server.OwnerUserID != user.GetUserID() {
			return nil, errors.New("public sharing is disabled on this gateway")
		}
	}
	return m.UpdateFRPService(user, record.Proxy.FRPClientID, id, expectedVersion, nil, nil, &stopped, nil)
}
