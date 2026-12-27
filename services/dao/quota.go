package dao

import (
	"errors"
	"fmt"
	"math"
	"sort"
	"time"
	"unicode/utf8"

	"github.com/VaalaCat/frp-panel/defs"
	"github.com/VaalaCat/frp-panel/models"
	"github.com/VaalaCat/frp-panel/pb"
	"github.com/VaalaCat/frp-panel/services/trafficquota"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// QuotaTransition 描述一次配额状态转换，供调用方发送通知、邮件和审计日志。
type QuotaTransition struct {
	Kind                string
	Reason              string
	ProxyID             string
	ClientID            string
	AgentID             string
	TunnelName          string
	TenantID            int
	OwnerUserID         int
	BaseQuotaBytes      int64
	UsedOutBytes        int64
	PackageBalanceBytes int64
	RemainingBytes      int64
	CycleStartedAt      time.Time
	CycleEndsAt         time.Time
	QuotaBlocked        bool
	ManuallyStopped     bool
	DeltaBytes          int64
	PackageBytes        int64
	Source              string
	OperatorUserID      int
}

// QuotaMutationResult 汇总配额变更后的代理、父连接器、需通知 Agent 的版本变更及状态转换。
type QuotaMutationResult struct {
	Proxy       *models.FRPClientProxy
	Client      *models.FRPClient
	Changes     []FRPServiceChange
	Transitions []QuotaTransition
}

type FRPQuotaMutation interface {
	ApplyTunnelTrafficQuota(server *models.FRPServer, req *pb.ReportFRPTrafficRequest, now time.Time, cycleDays int) (*QuotaMutationResult, error)
	ApplyQuotaTick(now time.Time, cycleDays int) (*QuotaMutationResult, error)
	GrantTunnelTrafficPackage(tenantID int, proxyID string, bytes int64, source string, operatorUserID int, note string, now time.Time, cycleDays int) (*QuotaMutationResult, error)
	UpdateTunnelLimits(tenantID int, proxyID string, expectedVersion int64, bandwidthLimitMbps *int, quotaBytes *int64, now time.Time, cycleDays int) (*QuotaMutationResult, error)
}

type frpQuotaMutation struct{ *mutationImpl }

var _ FRPQuotaMutation = (*frpQuotaMutation)(nil)

func validateQuotaTrafficReport(req *pb.ReportFRPTrafficRequest) error {
	if req == nil {
		return fmt.Errorf("invalid traffic report")
	}
	if _, err := uuid.Parse(req.GetProcessId()); err != nil || req.GetSequence() == 0 {
		return fmt.Errorf("invalid traffic process id")
	}
	if len(req.GetSamples()) > 1000 {
		return fmt.Errorf("traffic report exceeds 1000 samples")
	}
	now := time.Now().UTC()
	for _, sample := range req.GetSamples() {
		if sample == nil {
			return fmt.Errorf("invalid traffic sample")
		}
		day, err := time.Parse(time.DateOnly, sample.GetDay())
		if err != nil || day.Before(now.AddDate(0, 0, -8)) || day.After(now.AddDate(0, 0, 1)) || sample.GetTrafficIn() < 0 || sample.GetTrafficOut() < 0 || sample.GetProxyName() == "" || utf8.RuneCountInString(sample.GetProxyName()) > 255 {
			return fmt.Errorf("invalid traffic sample")
		}
		switch sample.GetProxyType() {
		case "tcp", "udp", "tcpmux", "http", "https", "stcp", "xtcp", "sudp":
		default:
			return fmt.Errorf("invalid traffic proxy type")
		}
	}
	return nil
}

func effectiveFRPProxyName(user, name string) string {
	if user != "" {
		return user + "." + name
	}
	return name
}

func loadLockedProxyTx(tx *gorm.DB, tenantID int, proxyID string) (*models.FRPClientProxy, error) {
	proxy := &models.FRPClientProxy{}
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("tenant_id = ? AND frp_client_proxy_id = ?", tenantID, proxyID).First(proxy).Error; err != nil {
		return nil, err
	}
	return proxy, nil
}

func loadLockedClientTx(tx *gorm.DB, tenantID int, clientID string) (*models.FRPClient, error) {
	client := &models.FRPClient{}
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("tenant_id = ? AND frp_client_id = ?", tenantID, clientID).First(client).Error; err != nil {
		return nil, err
	}
	return client, nil
}

func bumpFRPClientVersionTx(tx *gorm.DB, client *models.FRPClient) error {
	if client == nil {
		return fmt.Errorf("frp client is required")
	}
	result := tx.Model(&models.FRPClient{}).
		Where("tenant_id = ? AND frp_client_id = ? AND version = ?", client.TenantID, client.FRPClientID, client.Version).
		Update("version", gorm.Expr("version + 1"))
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return ErrFRPClientVersionConflict
	}
	client.Version++
	return nil
}

func saveQuotaProxyTx(tx *gorm.DB, proxy *models.FRPClientProxy) error {
	return tx.Model(&models.FRPClientProxy{}).
		Where("tenant_id = ? AND frp_client_proxy_id = ?", proxy.TenantID, proxy.FRPClientProxyID).
		Updates(map[string]any{
			"bandwidth_limit_mbps":       proxy.BandwidthLimitMbps,
			"base_quota_bytes":           proxy.BaseQuotaBytes,
			"quota_cycle_started_at":     proxy.QuotaCycleStartedAt,
			"quota_cycle_used_out_bytes": proxy.QuotaCycleUsedOutBytes,
			"package_balance_bytes":      proxy.PackageBalanceBytes,
			"quota_blocked":              proxy.QuotaBlocked,
			"quota_blocked_at":           proxy.QuotaBlockedAt,
		}).Error
}

func newQuotaTransition(kind, reason string, proxy *models.FRPClientProxy, client *models.FRPClient, cycleDays int) QuotaTransition {
	transition := QuotaTransition{
		Kind: kind, Reason: reason,
		ProxyID: proxy.FRPClientProxyID, TunnelName: proxy.Name,
		BaseQuotaBytes: proxy.BaseQuotaBytes, UsedOutBytes: proxy.QuotaCycleUsedOutBytes,
		PackageBalanceBytes: proxy.PackageBalanceBytes, RemainingBytes: trafficquota.RemainingBytes(proxy),
		QuotaBlocked: proxy.QuotaBlocked, ManuallyStopped: proxy.Stopped,
	}
	if client != nil {
		transition.ClientID = client.FRPClientID
		transition.TenantID = client.TenantID
		transition.OwnerUserID = client.OwnerUserID
		if client.AgentID != nil {
			transition.AgentID = *client.AgentID
		}
	} else {
		transition.TenantID = proxy.TenantID
	}
	if proxy.QuotaCycleStartedAt != nil {
		transition.CycleStartedAt = *proxy.QuotaCycleStartedAt
		transition.CycleEndsAt = trafficquota.CycleEndsAt(*proxy.QuotaCycleStartedAt, cycleDays)
	}
	return transition
}

// ApplyTunnelTrafficQuota 根据 Agent 流量上报计算每个结构化隧道的出站增量并更新周期用量、流量包余额与阻断状态。
// 仅计入出站流量；按 frp_server_id + 生效代理名（user.name）精准匹配归属；进程/日期基线保存在核心库。
func (m *frpQuotaMutation) ApplyTunnelTrafficQuota(server *models.FRPServer, req *pb.ReportFRPTrafficRequest, now time.Time, cycleDays int) (*QuotaMutationResult, error) {
	result := &QuotaMutationResult{}
	if server == nil {
		return nil, fmt.Errorf("frp server is required")
	}
	if err := validateQuotaTrafficReport(req); err != nil {
		return nil, err
	}
	if len(req.GetSamples()) == 0 {
		return result, nil
	}
	cycleDays = trafficquota.CycleDays(cycleDays)
	tx := m.ctx.GetApp().GetDBManager().GetDefaultDB().WithContext(requestDBContext(m.ctx))
	err := tx.Transaction(func(tx *gorm.DB) error {
		// 1. 仅匹配当前网关上的结构化连接器代理，按 user.name 得到 FRP 实际代理名。
		clients := []*models.FRPClient{}
		if err := tx.Where("tenant_id = ? AND frp_server_id = ? AND config_mode = ?", server.TenantID, server.FRPServerID, models.FRPConfigModeStructured).
			Order("frp_client_id ASC").Find(&clients).Error; err != nil {
			return err
		}
		if len(clients) == 0 {
			return nil
		}
		clientByID := make(map[string]*models.FRPClient, len(clients))
		clientIDs := make([]string, 0, len(clients))
		for _, client := range clients {
			clientByID[client.FRPClientID] = client
			clientIDs = append(clientIDs, client.FRPClientID)
		}
		proxies := []*models.FRPClientProxy{}
		if err := tx.Where("tenant_id = ? AND frp_client_id IN ?", server.TenantID, clientIDs).
			Order("frp_client_id ASC, frp_client_proxy_id ASC").Find(&proxies).Error; err != nil {
			return err
		}
		type proxyKey struct{ name, proxyType string }
		matchedByKey := make(map[proxyKey]string, len(proxies))
		for _, proxy := range proxies {
			client := clientByID[proxy.FRPClientID]
			if client == nil {
				continue
			}
			name := effectiveFRPProxyName(client.CommonConfig.Data().User, proxy.Name)
			key := proxyKey{name: name, proxyType: proxy.ProxyType}
			if _, exists := matchedByKey[key]; !exists {
				matchedByKey[key] = proxy.FRPClientProxyID
			}
		}
		matchedIDs := make(map[string]bool)
		for _, sample := range req.GetSamples() {
			if id, ok := matchedByKey[proxyKey{name: sample.GetProxyName(), proxyType: sample.GetProxyType()}]; ok {
				matchedIDs[id] = true
			}
		}
		if len(matchedIDs) == 0 {
			return nil
		}
		lockedIDs := make([]string, 0, len(matchedIDs))
		for id := range matchedIDs {
			lockedIDs = append(lockedIDs, id)
		}
		sort.Strings(lockedIDs)
		lockedProxies := []*models.FRPClientProxy{}
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("tenant_id = ? AND frp_client_proxy_id IN ?", server.TenantID, lockedIDs).
			Order("frp_client_proxy_id ASC").Find(&lockedProxies).Error; err != nil {
			return err
		}
		proxyByID := make(map[string]*models.FRPClientProxy, len(lockedProxies))
		for _, proxy := range lockedProxies {
			proxyByID[proxy.FRPClientProxyID] = proxy
		}

		// 2. 按进程/代理/协议/日维护基线并计算合法出站增量；仅本批最新日期在首次见到时计入。
		maxDay := ""
		for _, sample := range req.GetSamples() {
			if sample.GetDay() > maxDay {
				maxDay = sample.GetDay()
			}
		}
		deltas := make(map[string]int64)
		for _, sample := range req.GetSamples() {
			proxyID, ok := matchedByKey[proxyKey{name: sample.GetProxyName(), proxyType: sample.GetProxyType()}]
			if !ok {
				continue
			}
			if _, ok := proxyByID[proxyID]; !ok {
				continue
			}
			meter := &models.TunnelTrafficMeter{}
			meterErr := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
				Where("frp_server_id = ? AND process_id = ? AND proxy_id = ? AND proxy_type = ? AND day = ?",
					server.FRPServerID, req.GetProcessId(), proxyID, sample.GetProxyType(), sample.GetDay()).
				Take(meter).Error
			exists := meterErr == nil
			if meterErr != nil && !errors.Is(meterErr, gorm.ErrRecordNotFound) {
				return meterErr
			}
			if exists && req.GetSequence() <= meter.Sequence {
				continue
			}
			var delta int64
			if !exists {
				meter = &models.TunnelTrafficMeter{
					FRPServerID: server.FRPServerID, ProcessID: req.GetProcessId(),
					ProxyID: proxyID, ProxyType: sample.GetProxyType(), Day: sample.GetDay(),
				}
				// 最新日期首次上报视为该进程从 0 开始的新计数；更早日期只建立历史基线以免重复计入。
				if sample.GetDay() == maxDay {
					delta = sample.GetTrafficOut()
				}
			} else if sample.GetTrafficOut() >= meter.LastTrafficOut {
				delta = sample.GetTrafficOut() - meter.LastTrafficOut
			} else {
				// 同一进程当日计数回落视为采集器归零，新计数整体作为新流量，不产生负增量。
				delta = sample.GetTrafficOut()
			}
			meter.LastTrafficOut = sample.GetTrafficOut()
			meter.Sequence = req.GetSequence()
			meter.UpdatedAt = now
			if exists {
				if err := tx.Model(&models.TunnelTrafficMeter{}).
					Where("frp_server_id = ? AND process_id = ? AND proxy_id = ? AND proxy_type = ? AND day = ?",
						meter.FRPServerID, meter.ProcessID, meter.ProxyID, meter.ProxyType, meter.Day).
					Updates(map[string]any{"last_traffic_out": meter.LastTrafficOut, "sequence": meter.Sequence, "updated_at": now}).Error; err != nil {
					return err
				}
			} else if err := tx.Create(meter).Error; err != nil {
				return err
			}
			if delta > 0 {
				deltas[proxyID] += delta
			}
		}

		// 3. 将出站增量应用到对应隧道的配额账本，并生成状态转换。
		needBump := map[string]bool{}
		for _, proxyID := range lockedIDs {
			delta := deltas[proxyID]
			if delta <= 0 {
				continue
			}
			proxy := proxyByID[proxyID]
			if proxy == nil || proxy.BaseQuotaBytes <= 0 {
				continue
			}
			beforeEffective := proxy.EffectiveStopped()
			wasBlocked := proxy.QuotaBlocked
			cycleAdvanced, _ := trafficquota.AdvanceCycle(proxy, now, cycleDays)
			trafficquota.ApplyOutboundDelta(proxy, delta)
			exhausted := trafficquota.IsExhausted(proxy)
			kind, reason := "", ""
			if wasBlocked {
				if !exhausted {
					proxy.QuotaBlocked = false
					proxy.QuotaBlockedAt = nil
					if cycleAdvanced {
						kind, reason = trafficquota.TransitionRecoveredCycle, "cycle"
					} else {
						kind, reason = trafficquota.TransitionRecoveredQuota, "quota_adjusted"
					}
				}
			} else if exhausted {
				blockedAt := now
				proxy.QuotaBlocked = true
				proxy.QuotaBlockedAt = &blockedAt
				kind, reason = trafficquota.TransitionBlocked, "exhausted"
			}
			if err := saveQuotaProxyTx(tx, proxy); err != nil {
				return err
			}
			if proxy.EffectiveStopped() != beforeEffective {
				needBump[proxy.FRPClientID] = true
			}
			if kind != "" {
				client := clientByID[proxy.FRPClientID]
				transition := newQuotaTransition(kind, reason, proxy, client, cycleDays)
				transition.DeltaBytes = delta
				result.Transitions = append(result.Transitions, transition)
			}
			result.Proxy = proxy
		}

		// 4. 聚合父连接器版本递增，每个受影响连接器只推进一次。
		bumpIDs := make([]string, 0, len(needBump))
		for id := range needBump {
			bumpIDs = append(bumpIDs, id)
		}
		sort.Strings(bumpIDs)
		for _, clientID := range bumpIDs {
			client, err := loadLockedClientTx(tx, server.TenantID, clientID)
			if err != nil {
				return err
			}
			if err := bumpFRPClientVersionTx(tx, client); err != nil {
				return err
			}
			result.Client = client
			result.Changes = append(result.Changes, serviceChange(client, false))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// ApplyQuotaTick 扫描所有启用基础配额的隧道：先推进到期周期并恢复因周期阻断的隧道，再阻断已用尽的隧道。
func (m *frpQuotaMutation) ApplyQuotaTick(now time.Time, cycleDays int) (*QuotaMutationResult, error) {
	result := &QuotaMutationResult{}
	cycleDays = trafficquota.CycleDays(cycleDays)
	tx := m.ctx.GetApp().GetDBManager().GetDefaultDB().WithContext(requestDBContext(m.ctx))
	err := tx.Transaction(func(tx *gorm.DB) error {
		proxies := []*models.FRPClientProxy{}
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("base_quota_bytes > 0").
			Order("frp_client_proxy_id ASC").Find(&proxies).Error; err != nil {
			return err
		}
		if len(proxies) == 0 {
			return nil
		}
		clientIDs := make([]string, 0, len(proxies))
		seenClients := map[string]bool{}
		var tenantIDs []int
		seenTenants := map[int]bool{}
		for _, proxy := range proxies {
			if !seenClients[proxy.FRPClientID] {
				seenClients[proxy.FRPClientID] = true
				clientIDs = append(clientIDs, proxy.FRPClientID)
			}
			if !seenTenants[proxy.TenantID] {
				seenTenants[proxy.TenantID] = true
				tenantIDs = append(tenantIDs, proxy.TenantID)
			}
		}
		clients := []*models.FRPClient{}
		if err := tx.Where("frp_client_id IN ? AND tenant_id IN ?", clientIDs, tenantIDs).Find(&clients).Error; err != nil {
			return err
		}
		clientByKey := make(map[string]*models.FRPClient, len(clients))
		for _, client := range clients {
			clientByKey[fmt.Sprintf("%d/%s", client.TenantID, client.FRPClientID)] = client
		}
		needBump := map[string]*models.FRPClient{}
		for _, proxy := range proxies {
			client := clientByKey[fmt.Sprintf("%d/%s", proxy.TenantID, proxy.FRPClientID)]
			if client == nil {
				continue
			}
			beforeEffective := proxy.EffectiveStopped()
			wasBlocked := proxy.QuotaBlocked
			startWasNil := proxy.QuotaCycleStartedAt == nil
			advanced, _ := trafficquota.AdvanceCycle(proxy, now, cycleDays)
			kind, reason := "", ""
			exhausted := trafficquota.IsExhausted(proxy)
			if wasBlocked && !exhausted {
				proxy.QuotaBlocked = false
				proxy.QuotaBlockedAt = nil
				if advanced {
					kind, reason = trafficquota.TransitionRecoveredCycle, "cycle"
				} else {
					kind, reason = trafficquota.TransitionRecoveredQuota, "quota_adjusted"
				}
			}
			if !proxy.QuotaBlocked && exhausted {
				blockedAt := now
				proxy.QuotaBlocked = true
				proxy.QuotaBlockedAt = &blockedAt
				kind, reason = trafficquota.TransitionBlocked, "exhausted"
			}
			changed := advanced || startWasNil || kind != ""
			if !changed {
				continue
			}
			if err := saveQuotaProxyTx(tx, proxy); err != nil {
				return err
			}
			if proxy.EffectiveStopped() != beforeEffective {
				needBump[fmt.Sprintf("%d/%s", proxy.TenantID, proxy.FRPClientID)] = client
			}
			if kind != "" {
				result.Transitions = append(result.Transitions, newQuotaTransition(kind, reason, proxy, client, cycleDays))
			}
			result.Proxy = proxy
		}
		bumpKeys := make([]string, 0, len(needBump))
		for key := range needBump {
			bumpKeys = append(bumpKeys, key)
		}
		sort.Strings(bumpKeys)
		for _, key := range bumpKeys {
			client := needBump[key]
			locked, err := loadLockedClientTx(tx, client.TenantID, client.FRPClientID)
			if err != nil {
				return err
			}
			if err := bumpFRPClientVersionTx(tx, locked); err != nil {
				return err
			}
			result.Client = locked
			result.Changes = append(result.Changes, serviceChange(locked, false))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// GrantTunnelTrafficPackage 为隧道发放永久有效的流量包，写入流水并在阻断状态下自动恢复。
func (m *frpQuotaMutation) GrantTunnelTrafficPackage(tenantID int, proxyID string, bytes int64, source string, operatorUserID int, note string, now time.Time, cycleDays int) (*QuotaMutationResult, error) {
	if err := defs.ValidateTrafficPackageBytes(bytes); err != nil {
		return nil, err
	}
	if source != defs.TrafficPackageSourceAdmin && source != defs.TrafficPackageSourceConsolePurchase {
		return nil, fmt.Errorf("invalid traffic package source")
	}
	cycleDays = trafficquota.CycleDays(cycleDays)
	result := &QuotaMutationResult{}
	tx := m.ctx.GetApp().GetDBManager().GetDefaultDB().WithContext(requestDBContext(m.ctx))
	err := tx.Transaction(func(tx *gorm.DB) error {
		proxy, err := loadLockedProxyTx(tx, tenantID, proxyID)
		if err != nil {
			return err
		}
		client, err := loadLockedClientTx(tx, tenantID, proxy.FRPClientID)
		if err != nil {
			return err
		}
		if proxy.PackageBalanceBytes < 0 {
			proxy.PackageBalanceBytes = 0
		}
		if proxy.PackageBalanceBytes > math.MaxInt64-bytes {
			return fmt.Errorf("traffic package balance overflow")
		}
		beforeEffective := proxy.EffectiveStopped()
		proxy.PackageBalanceBytes += bytes
		kind, reason := "", ""
		if proxy.QuotaBlocked && !trafficquota.IsExhausted(proxy) {
			proxy.QuotaBlocked = false
			proxy.QuotaBlockedAt = nil
			kind, reason = trafficquota.TransitionRecoveredPackage, "package"
		}
		record := &models.TunnelTrafficPackage{
			ProxyID: proxy.FRPClientProxyID, FRPClientID: proxy.FRPClientID,
			TenantID: tenantID, OwnerUserID: client.OwnerUserID,
			Bytes: bytes, Source: source, OperatorUserID: operatorUserID, Note: note, CreatedAt: now,
		}
		if err := tx.Create(record).Error; err != nil {
			return err
		}
		if err := saveQuotaProxyTx(tx, proxy); err != nil {
			return err
		}
		if proxy.EffectiveStopped() != beforeEffective {
			if err := bumpFRPClientVersionTx(tx, client); err != nil {
				return err
			}
			result.Changes = append(result.Changes, serviceChange(client, false))
		}
		if kind != "" {
			transition := newQuotaTransition(kind, reason, proxy, client, cycleDays)
			transition.PackageBytes = bytes
			transition.Source = source
			transition.OperatorUserID = operatorUserID
			result.Transitions = append(result.Transitions, transition)
		}
		result.Proxy, result.Client = proxy, client
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// UpdateTunnelLimits 更新隧道的带宽限制与每周期基础配额；基础配额 0→>0 时设置周期起点并清零当期用量。
func (m *frpQuotaMutation) UpdateTunnelLimits(tenantID int, proxyID string, expectedVersion int64, bandwidthLimitMbps *int, quotaBytes *int64, now time.Time, cycleDays int) (*QuotaMutationResult, error) {
	if bandwidthLimitMbps == nil && quotaBytes == nil {
		return nil, fmt.Errorf("bandwidth_limit_mbps or quota_bytes is required")
	}
	if bandwidthLimitMbps != nil {
		if err := defs.ValidateBandwidthLimitMbps(int32(*bandwidthLimitMbps)); err != nil {
			return nil, err
		}
	}
	if quotaBytes != nil {
		if err := defs.ValidateTrafficQuotaBytes(*quotaBytes); err != nil {
			return nil, err
		}
	}
	cycleDays = trafficquota.CycleDays(cycleDays)
	result := &QuotaMutationResult{}
	tx := m.ctx.GetApp().GetDBManager().GetDefaultDB().WithContext(requestDBContext(m.ctx))
	err := tx.Transaction(func(tx *gorm.DB) error {
		proxy, err := loadLockedProxyTx(tx, tenantID, proxyID)
		if err != nil {
			return err
		}
		client, err := loadLockedClientTx(tx, tenantID, proxy.FRPClientID)
		if err != nil {
			return err
		}
		if expectedVersion > 0 && client.Version != expectedVersion {
			return ErrFRPClientVersionConflict
		}
		changed := false
		kind, reason := "", ""
		if bandwidthLimitMbps != nil && proxy.BandwidthLimitMbps != *bandwidthLimitMbps {
			proxy.BandwidthLimitMbps = *bandwidthLimitMbps
			changed = true
		}
		if quotaBytes != nil && proxy.BaseQuotaBytes != *quotaBytes {
			oldBase := proxy.BaseQuotaBytes
			newBase := *quotaBytes
			changed = true
			if oldBase == 0 && newBase > 0 {
				startedAt := now
				proxy.BaseQuotaBytes = newBase
				proxy.QuotaCycleStartedAt = &startedAt
				proxy.QuotaCycleUsedOutBytes = 0
			} else if newBase == 0 {
				proxy.BaseQuotaBytes = 0
				proxy.QuotaCycleStartedAt = nil
				proxy.QuotaCycleUsedOutBytes = 0
			} else {
				proxy.BaseQuotaBytes = newBase
			}
			exhausted := trafficquota.IsExhausted(proxy)
			if proxy.QuotaBlocked && !exhausted {
				proxy.QuotaBlocked = false
				proxy.QuotaBlockedAt = nil
				kind, reason = trafficquota.TransitionRecoveredQuota, "quota_adjusted"
			} else if !proxy.QuotaBlocked && exhausted {
				blockedAt := now
				proxy.QuotaBlocked = true
				proxy.QuotaBlockedAt = &blockedAt
				kind, reason = trafficquota.TransitionBlocked, "exhausted"
			}
		}
		if !changed {
			result.Proxy, result.Client = proxy, client
			return nil
		}
		if err := saveQuotaProxyTx(tx, proxy); err != nil {
			return err
		}
		if err := bumpFRPClientVersionTx(tx, client); err != nil {
			return err
		}
		result.Changes = append(result.Changes, serviceChange(client, false))
		if kind != "" {
			result.Transitions = append(result.Transitions, newQuotaTransition(kind, reason, proxy, client, cycleDays))
		}
		result.Proxy, result.Client = proxy, client
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}
