package console

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"time"

	"github.com/VaalaCat/frp-panel/common"
	"github.com/VaalaCat/frp-panel/models"
	"github.com/VaalaCat/frp-panel/pb"
	"github.com/VaalaCat/frp-panel/services/app"
	"github.com/VaalaCat/frp-panel/services/dao"
	"github.com/VaalaCat/frp-panel/services/domainverifier"
	"gorm.io/gorm"
)

func newDomainToken() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

func projectConsoleDomain(ctx *app.Context, domain *models.UserDomain) *pb.ConsoleDomainItem {
	item := &pb.ConsoleDomainItem{
		Id:               domain.DomainID,
		Hostname:         domain.Hostname,
		VerifyStatus:     domain.VerifyStatus,
		DnsStatus:        domain.LastCheckStatus,
		TxtToken:         domain.TxtToken,
		ExpiresAt:        domain.TxtExpiresAt.UnixMilli(),
		LastErrorReason:  domain.LastError,
	}
	if domain.BoundProxyID != nil {
		item.BoundTunnelId = *domain.BoundProxyID
		var proxy models.FRPClientProxy
		if err := ctx.GetApp().GetDBManager().GetDefaultDB().Select("name").Where("frp_client_proxy_id = ?", *domain.BoundProxyID).First(&proxy).Error; err == nil {
			item.BoundTunnelName = proxy.Name
		}
	}
	if domain.LastCheckedAt != nil {
		item.LastCheckedAt = domain.LastCheckedAt.UnixMilli()
	}
	return item
}

func ListConsoleDomains(ctx *app.Context, _ *pb.ListConsoleDomainsRequest) (*pb.ListConsoleDomainsResponse, error) {
	domains, err := dao.NewQuery(ctx).ListConsoleDomains(common.GetUserInfo(ctx))
	if err != nil {
		return nil, err
	}
	items := make([]*pb.ConsoleDomainItem, 0, len(domains))
	for _, domain := range domains {
		items = append(items, projectConsoleDomain(ctx, domain))
	}
	return &pb.ListConsoleDomainsResponse{
		Status: &pb.Status{Code: pb.RespCode_RESP_CODE_SUCCESS, Message: "ok"}, Domains: items,
	}, nil
}

func CreateConsoleDomain(ctx *app.Context, req *pb.CreateConsoleDomainRequest) (*pb.CreateConsoleDomainResponse, error) {
	token, err := newDomainToken()
	if err != nil {
		return nil, err
	}
	domain, err := dao.NewMutation(ctx).UpsertConsoleDomain(common.GetUserInfo(ctx), req.GetHostname(), token, time.Now())
	if err != nil {
		return nil, err
	}
	return &pb.CreateConsoleDomainResponse{
		Status: &pb.Status{Code: pb.RespCode_RESP_CODE_SUCCESS, Message: "ok"}, Domain: projectConsoleDomain(ctx, domain),
	}, nil
}

func VerifyConsoleDomain(ctx *app.Context, req *pb.VerifyConsoleDomainRequest) (*pb.VerifyConsoleDomainResponse, error) {
	user := common.GetUserInfo(ctx)
	domain, err := dao.NewQuery(ctx).GetConsoleDomain(user, req.GetId())
	if err != nil {
		return nil, err
	}
	if domain.VerifyStatus == models.DomainVerifyVerified {
		return &pb.VerifyConsoleDomainResponse{Status: &pb.Status{Code: pb.RespCode_RESP_CODE_SUCCESS, Message: "ok"}, Domain: projectConsoleDomain(ctx, domain)}, nil
	}
	now := time.Now()
	verifyErr := domainverifier.VerifyTXT(ctx.GetCtx(), domainverifier.DefaultResolver, domain.Hostname, domain.TxtToken, now, domain.TxtExpiresAt)
	if verifyErr != nil {
		reason := verifyErr.Error()
		status := models.DomainVerifyFailed
		if reason == "expired" {
			status = models.DomainVerifyPending
		}
		if err := dao.NewMutation(ctx).UpdateConsoleDomainVerify(nil, user, domain.DomainID, status, reason, now); err != nil {
			return nil, err
		}
		return nil, errors.New("domain verification failed: " + reason)
	}
	if err := dao.NewMutation(ctx).UpdateConsoleDomainVerify(nil, user, domain.DomainID, models.DomainVerifyVerified, "", now); err != nil {
		return nil, err
	}
	updated, err := dao.NewQuery(ctx).GetConsoleDomain(user, req.GetId())
	if err != nil {
		return nil, err
	}
	return &pb.VerifyConsoleDomainResponse{
		Status: &pb.Status{Code: pb.RespCode_RESP_CODE_SUCCESS, Message: "ok"}, Domain: projectConsoleDomain(ctx, updated),
	}, nil
}

func CheckConsoleDomainDNS(ctx *app.Context, req *pb.CheckConsoleDomainDNSRequest) (*pb.CheckConsoleDomainDNSResponse, error) {
	user := common.GetUserInfo(ctx)
	domain, err := dao.NewQuery(ctx).GetConsoleDomain(user, req.GetId())
	if err != nil {
		return nil, err
	}
	targets, err := resolveDomainTargets(ctx, domain, req.GetNodeId())
	if err != nil {
		return nil, err
	}
	matched, reason := domainverifier.CheckDNS(ctx.GetCtx(), domainverifier.DefaultResolver, domain.Hostname, targets)
	status := "matched"
	if !matched {
		status = "unconfigured"
	}
	now := time.Now()
	if err := ctx.GetApp().GetDBManager().GetDefaultDB().Transaction(func(tx *gorm.DB) error {
		return tx.Model(&models.UserDomain{}).Where("domain_id = ?", domain.DomainID).
			Updates(map[string]any{"last_check_status": status, "last_checked_at": now, "last_error": reason}).Error
	}); err != nil {
		return nil, err
	}
	updated, err := dao.NewQuery(ctx).GetConsoleDomain(user, req.GetId())
	if err != nil {
		return nil, err
	}
	return &pb.CheckConsoleDomainDNSResponse{
		Status: &pb.Status{Code: pb.RespCode_RESP_CODE_SUCCESS, Message: "ok"}, Domain: projectConsoleDomain(ctx, updated),
	}, nil
}

func resolveDomainTargets(ctx *app.Context, domain *models.UserDomain, nodeID string) ([]string, error) {
	db := ctx.GetApp().GetDBManager().GetDefaultDB()
	if domain.BoundProxyID != nil && *domain.BoundProxyID != "" {
		var hosts []string
		err := db.Model(&models.FRPServer{}).Select("frp_servers.access_hosts").
			Joins("JOIN frp_clients ON frp_clients.frp_server_id = frp_servers.frp_server_id").
			Joins("JOIN frp_client_proxies ON frp_client_proxies.frp_client_id = frp_clients.frp_client_id").
			Where("frp_client_proxies.frp_client_proxy_id = ?", *domain.BoundProxyID).Find(&hosts).Error
		return hosts, err
	}
	query := db.Model(&models.FRPServer{})
	if nodeID != "" {
		query = query.Where("frp_server_id = ?", nodeID)
	}
	var servers []models.FRPServer
	if err := query.Find(&servers).Error; err != nil {
		return nil, err
	}
	var hosts []string
	for _, server := range servers {
		sharing := server.Sharing.Data()
		if sharing.Enabled && server.AgentID != nil {
			hosts = append(hosts, server.AccessHosts...)
		}
	}
	return hosts, nil
}

func DeleteConsoleDomain(ctx *app.Context, req *pb.DeleteConsoleDomainRequest) (*pb.DeleteConsoleDomainResponse, error) {
	if err := dao.NewMutation(ctx).DeleteConsoleDomain(common.GetUserInfo(ctx), req.GetId()); err != nil {
		return nil, err
	}
	return &pb.DeleteConsoleDomainResponse{Status: &pb.Status{Code: pb.RespCode_RESP_CODE_SUCCESS, Message: "ok"}}, nil
}
