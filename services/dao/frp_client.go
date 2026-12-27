package dao

import (
	"fmt"
	"slices"

	"github.com/VaalaCat/frp-panel/models"
	"github.com/VaalaCat/frp-panel/pb"
	"github.com/VaalaCat/frp-panel/services/app"
	"github.com/VaalaCat/frp-panel/services/frpconfig"
	"gorm.io/gorm"
)

type FRPClientQuery interface {
	CountFRPServicesByClient(models.UserInfo, []string) (map[string]int64, error)
	FRPClientConfigQuery
	GetFRPService(models.UserInfo, string) (*models.FRPClientProxy, *models.FRPClient, error)
	PreviewFRPClientConfigConversion(userInfo models.UserInfo, clientID string, expectedVersion int64, targetMode models.FRPConfigMode) (preview *ClientConversionPreview, err error)
	ListFRPClientVersions(*models.Agent) ([]*models.FRPClient, error)
	GetFRPClientForAgent(*models.Agent, string) (*models.FRPClient, error)
	GetFRPClientTargetSnapshot(*models.Agent, string) (*models.FRPClient, []*models.FRPClientProxy, []*models.FRPClientVisitor, error)
	GetFRPClient(models.UserInfo, string) (*models.FRPClient, error)
	ListFRPClients(user models.UserInfo, page, size int, keyword string, agentIDs, frpServerIDs []string, sort *pb.ListSort) ([]*models.FRPClient, int64, error)
	GetConsoleTunnel(models.UserInfo, string) (*ConsoleTunnelRecord, error)
	ListConsoleTunnels(models.UserInfo, ConsoleTunnelFilter) ([]*ConsoleTunnelRecord, int64, error)
	ListAllConsoleTunnels(models.UserInfo, ConsoleTunnelFilter) ([]*ConsoleTunnelRecord, error)
}

type FRPClientMutation interface {
	FRPClientConfigMutation
	CreateFRPService(models.UserInfo, FRPServicePlacement, frpconfig.ProxySource, string) (*FRPServiceMutationResult, error)
	CreateFRPServiceWithTx(tx *gorm.DB, user models.UserInfo, placement FRPServicePlacement, source frpconfig.ProxySource, publicURL string) (*FRPServiceMutationResult, error)
	FindIdempotentFRPServiceWithTx(tx *gorm.DB, user models.UserInfo, placement FRPServicePlacement, source frpconfig.ProxySource) (*models.FRPClientProxy, error)
	UpdateFRPService(models.UserInfo, string, string, int64, *FRPServicePlacement, *frpconfig.ProxySource, *bool, *string) (*FRPServiceMutationResult, error)
	DeleteFRPService(models.UserInfo, string, string, int64) (*FRPServiceMutationResult, error)
	DeleteFRPServiceWithTx(tx *gorm.DB, user models.UserInfo, parentID, id string, version int64) (*FRPServiceMutationResult, error)
	UpdateConsoleTunnelTarget(models.UserInfo, string, int64, string, int) (*FRPServiceMutationResult, error)
	SetConsoleTunnelStopped(models.UserInfo, string, int64, bool) (*FRPServiceMutationResult, error)
	ConvertFRPClientConfigMode(userInfo models.UserInfo, clientID string, expectedVersion int64, targetMode models.FRPConfigMode) (client *models.FRPClient, err error)
	CreateFRPClient(models.UserInfo, *models.FRPClient) error
	UpdateFRPClient(models.UserInfo, int64, *models.FRPClient) error
	DeleteFRPClient(models.UserInfo, string, int64) error
}

type frpClientQueryImpl struct{ *queryImpl }
type frpClientMutationImpl struct{ *mutationImpl }

func newFRPClientQuery(base *queryImpl) FRPClientQuery          { return &frpClientQueryImpl{base} }
func newFRPClientMutation(base *mutationImpl) FRPClientMutation { return &frpClientMutationImpl{base} }

var ErrFRPClientVersionConflict error = &app.RespError{Code: pb.RespCode_RESP_CODE_CONFLICT, Message: "frp client version conflict"}

func (q *frpClientQueryImpl) GetFRPClient(user models.UserInfo, id string) (*models.FRPClient, error) {
	if user == nil || !user.Valid() || id == "" {
		return nil, fmt.Errorf("invalid frp client query")
	}
	client := &models.FRPClient{}
	if err := applyOwnerScope(q.db().WithContext(requestDBContext(q.ctx)), user).
		Where("frp_client_id = ?", id).First(client).Error; err != nil {
		return nil, err
	}
	return client, nil
}

// 连接器所在节点、所连网关的名称；连接器列表和服务列表（已经 JOIN 了 frp_clients）共用。
const (
	frpClientNodeNameSQL    = "(SELECT LOWER(agents.name) FROM agents WHERE agents.agent_id = frp_clients.agent_id AND agents.tenant_id = frp_clients.tenant_id)"
	frpClientGatewayNameSQL = "(SELECT LOWER(frp_servers.name) FROM frp_servers WHERE frp_servers.frp_server_id = frp_clients.frp_server_id AND frp_servers.tenant_id = frp_clients.tenant_id)"
)

var frpClientSortColumns = sortColumns{
	"name":    "LOWER(frp_clients.name)",
	"node":    frpClientNodeNameSQL,
	"gateway": frpClientGatewayNameSQL,
}

func (q *frpClientQueryImpl) ListFRPClients(user models.UserInfo, page, size int, keyword string, agentIDs, frpServerIDs []string, sort *pb.ListSort) ([]*models.FRPClient, int64, error) {
	if user == nil || !user.Valid() || page < 0 || size < 0 || size > 100 {
		return nil, 0, fmt.Errorf("invalid frp client list request")
	}
	if page == 0 {
		page = 1
	}
	if size == 0 {
		size = 20
	}
	db := applyOwnerScope(q.db().WithContext(requestDBContext(q.ctx)).Model(&models.FRPClient{}), user)
	if keyword != "" {
		db = db.Where("name LIKE ? ESCAPE '!'", literalLikePattern(keyword))
	}
	if len(agentIDs) > 0 {
		db = db.Where("agent_id IN ?", agentIDs)
	}
	if len(frpServerIDs) > 0 {
		db = db.Where("frp_server_id IN ?", frpServerIDs)
	}
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	db, err := applyListSort(db, sort, frpClientSortColumns, "LOWER(frp_clients.name)", "frp_clients.frp_client_id")
	if err != nil {
		return nil, 0, err
	}
	clients := []*models.FRPClient{}
	if err := db.Offset((page - 1) * size).Limit(size).Find(&clients).Error; err != nil {
		return nil, 0, err
	}
	return clients, total, nil
}

func (m *frpClientMutationImpl) CreateFRPClient(user models.UserInfo, client *models.FRPClient) error {
	if user == nil || !user.Valid() {
		return fmt.Errorf("invalid frp client owner")
	}
	if err := client.Validate(); err != nil {
		return err
	}
	if client.AgentID != nil && *client.AgentID == "" {
		return fmt.Errorf("invalid agent id")
	}
	record := *client
	record.TenantID = user.GetTenantID()
	record.OwnerUserID = user.GetUserID()
	record.Version = 1
	err := m.ctx.GetApp().GetDBManager().GetDefaultDB().WithContext(requestDBContext(m.ctx)).Transaction(func(tx *gorm.DB) error {
		if record.AgentID != nil {
			agent := &models.Agent{}
			if err := tx.Where("tenant_id = ? AND owner_user_id = ? AND agent_id = ?", user.GetTenantID(), user.GetUserID(), *record.AgentID).First(agent).Error; err != nil {
				return err
			}
		}
		if err := requireFRPClientServer(tx, user, &record); err != nil {
			return err
		}
		return tx.Omit("Agent", "FRPServer").Create(&record).Error
	})
	if err != nil {
		return err
	}
	*client = record
	return nil
}

func (m *frpClientMutationImpl) UpdateFRPClient(user models.UserInfo, expectedVersion int64, client *models.FRPClient) error {
	if user == nil || !user.Valid() || expectedVersion < 1 {
		return fmt.Errorf("invalid frp client update")
	}
	if err := client.Validate(); err != nil {
		return err
	}
	if client.AgentID != nil && *client.AgentID == "" {
		return fmt.Errorf("invalid agent id")
	}
	db := m.ctx.GetApp().GetDBManager().GetDefaultDB().WithContext(requestDBContext(m.ctx))
	err := db.Transaction(func(tx *gorm.DB) error {
		if err := ensureConsoleManagedConnector(tx, user, client.FRPClientID); err != nil {
			return err
		}
		if client.AgentID != nil {
			agent := &models.Agent{}
			if err := tx.Where("tenant_id = ? AND owner_user_id = ? AND agent_id = ?", user.GetTenantID(), user.GetUserID(), *client.AgentID).First(agent).Error; err != nil {
				return err
			}
		}
		if err := requireFRPClientServer(tx, user, client); err != nil {
			return err
		}
		result := tx.Model(&models.FRPClient{}).
			Where("tenant_id = ? AND owner_user_id = ? AND frp_client_id = ? AND version = ?", user.GetTenantID(), user.GetUserID(), client.FRPClientID, expectedVersion).
			Updates(map[string]any{
				"agent_id":      client.AgentID,
				"name":          client.Name,
				"frp_server_id": client.FRPServerID,
				"common_config": client.CommonConfig,
				"raw_config":    client.RawConfig,
				"config_format": client.ConfigFormat,
				"desired_state": client.DesiredState,
				"version":       expectedVersion + 1,
			})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			var count int64
			if err := tx.Model(&models.FRPClient{}).Where("tenant_id = ? AND owner_user_id = ? AND frp_client_id = ?", user.GetTenantID(), user.GetUserID(), client.FRPClientID).Count(&count).Error; err != nil {
				return err
			}
			if count == 0 {
				return gorm.ErrRecordNotFound
			}
			return ErrFRPClientVersionConflict
		}
		ingresses := tx.Model(&models.FRPClientProxy{}).Where("tenant_id = ? AND frp_client_id = ? AND worker_id IS NOT NULL", user.GetTenantID(), client.FRPClientID)
		if client.AgentID != nil {
			assignedWorkers := tx.Model(&models.Worker{}).Select("workers.id").
				Joins("JOIN worker_agents ON worker_agents.worker_id = workers.id").
				Where("workers.user_id = ? AND workers.tenant_id = ? AND worker_agents.agent_agent_id = ?", user.GetUserID(), user.GetTenantID(), *client.AgentID)
			ingresses = ingresses.Where("worker_id NOT IN (?)", assignedWorkers)
		}
		var removedNames []string
		if err := ingresses.Session(&gorm.Session{}).Pluck("name", &removedNames).Error; err != nil {
			return err
		}
		for _, name := range removedNames {
			if slices.Contains(client.CommonConfig.Data().Start, name) {
				return fmt.Errorf("frp client start references removed worker ingress")
			}
		}
		removed := ingresses.Delete(&models.FRPClientProxy{})
		if removed.Error != nil {
			return removed.Error
		}
		if removed.RowsAffected > 0 {
			_, err := validateFRPClientAggregate(tx, user, client.FRPClientID)
			return err
		}
		return nil
	})
	if err != nil {
		return err
	}
	client.Version = expectedVersion + 1
	return nil
}

func (m *frpClientMutationImpl) DeleteFRPClient(user models.UserInfo, id string, expectedVersion int64) error {
	if user == nil || !user.Valid() || id == "" || expectedVersion < 1 {
		return fmt.Errorf("invalid frp client deletion")
	}
	db := m.ctx.GetApp().GetDBManager().GetDefaultDB().WithContext(requestDBContext(m.ctx))
	return db.Transaction(func(tx *gorm.DB) error {
		result := applyOwnerScope(tx, user).Where("frp_client_id = ? AND version = ?", id, expectedVersion).
			Delete(&models.FRPClient{})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			var count int64
			if err := applyOwnerScope(tx.Model(&models.FRPClient{}), user).Where("frp_client_id = ?", id).Count(&count).Error; err != nil {
				return err
			}
			if count == 0 {
				return gorm.ErrRecordNotFound
			}
			return ErrFRPClientVersionConflict
		}
		var proxyIDs []string
		if err := tx.Model(&models.FRPClientProxy{}).Where("tenant_id = ? AND frp_client_id = ?", user.GetTenantID(), id).
			Pluck("frp_client_proxy_id", &proxyIDs).Error; err != nil {
			return err
		}
		if err := clearUserDomainsForProxies(tx, user.GetTenantID(), proxyIDs); err != nil {
			return err
		}
		if err := tx.Where("tenant_id = ? AND frp_client_id = ?", user.GetTenantID(), id).Delete(&models.FRPClientProxy{}).Error; err != nil {
			return err
		}
		return tx.Where("tenant_id = ? AND frp_client_id = ?", user.GetTenantID(), id).Delete(&models.FRPClientVisitor{}).Error
	})
}

func requireFRPClientServer(tx *gorm.DB, user models.UserInfo, client *models.FRPClient) error {
	if client.FRPServerID == nil {
		return nil
	}
	return applyOwnerScope(tx, user).Select("frp_server_id").Where("frp_server_id = ?", *client.FRPServerID).First(&models.FRPServer{}).Error
}
