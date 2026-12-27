package admin

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/VaalaCat/frp-panel/biz/master/console"
	"github.com/VaalaCat/frp-panel/models"
	"github.com/VaalaCat/frp-panel/pb"
	"github.com/VaalaCat/frp-panel/services/app"
	"github.com/VaalaCat/frp-panel/services/dao"
	"gorm.io/gorm"
)

func adminDNSStatus(lastCheckStatus string) string {
	switch strings.ToLower(strings.TrimSpace(lastCheckStatus)) {
	case "matched":
		return "pointed"
	case "unconfigured":
		return "pending_cname"
	default:
		return "unchecked"
	}
}

func adminVerifyStatus(status string) string {
	switch status {
	case models.DomainVerifyVerified:
		return "verified"
	case models.DomainVerifyFailed:
		return "failed"
	case models.DomainVerifyPending:
		return "pending"
	default:
		if status == "" {
			return "pending"
		}
		return status
	}
}

func adminDomainItem(domain *models.UserDomain, users map[int]*models.UserEntity, proxyNames map[string]string) *pb.AdminDomainItem {
	if domain == nil {
		return &pb.AdminDomainItem{}
	}
	userName := ""
	if user := users[domain.OwnerUserID]; user != nil {
		userName = user.UserName
	}
	boundTunnelID, boundTunnelName := "", ""
	if domain.BoundProxyID != nil && *domain.BoundProxyID != "" {
		boundTunnelID = *domain.BoundProxyID
		boundTunnelName = proxyNames[boundTunnelID]
	}
	boundAt := int64(0)
	if domain.VerifiedAt != nil {
		boundAt = domain.VerifiedAt.UnixMilli()
	}
	return &pb.AdminDomainItem{
		Id:              domain.DomainID,
		Hostname:        domain.Hostname,
		UserId:          int64(domain.OwnerUserID),
		UserName:        userName,
		VerifyStatus:    adminVerifyStatus(domain.VerifyStatus),
		DnsStatus:       adminDNSStatus(domain.LastCheckStatus),
		BoundTunnelId:   boundTunnelID,
		BoundTunnelName: boundTunnelName,
		CreatedAt:       ms(domain.CreatedAt),
		BoundAt:         boundAt,
		LastCheckedAt:   msPtr(domain.LastCheckedAt),
		LastErrorReason: domain.LastError,
		TxtToken:        domain.TxtToken,
	}
}

func loadAllAdminDomains(ctx *app.Context) ([]*pb.AdminDomainItem, []models.UserDomain, error) {
	db := dbOf(ctx)
	var domains []models.UserDomain
	if err := db.Order("hostname ASC, domain_id ASC").Find(&domains).Error; err != nil {
		return nil, nil, err
	}
	users := userNameMap(db)
	proxyIDs := make([]string, 0)
	for i := range domains {
		if domains[i].BoundProxyID != nil && *domains[i].BoundProxyID != "" {
			proxyIDs = append(proxyIDs, *domains[i].BoundProxyID)
		}
	}
	proxyNames := map[string]string{}
	if len(proxyIDs) > 0 {
		var proxies []models.FRPClientProxy
		if err := db.Select("frp_client_proxy_id", "name").Where("frp_client_proxy_id IN ?", proxyIDs).Find(&proxies).Error; err == nil {
			for _, proxy := range proxies {
				proxyNames[proxy.FRPClientProxyID] = proxy.Name
			}
		}
	}
	items := make([]*pb.AdminDomainItem, 0, len(domains))
	for i := range domains {
		items = append(items, adminDomainItem(&domains[i], users, proxyNames))
	}
	return items, domains, nil
}

// ListAdminDomains 分页查询所有用户的域名。
func ListAdminDomains(ctx *app.Context, req *pb.ListAdminDomainsRequest) (*pb.ListAdminDomainsResponse, error) {
	items, domains, err := loadAllAdminDomains(ctx)
	if err != nil {
		return nil, err
	}
	users := userNameMap(dbOf(ctx))
	keyword := strings.ToLower(strings.TrimSpace(req.GetKeyword()))
	verifyStatus := strings.TrimSpace(req.GetVerifyStatus())
	dnsStatus := strings.TrimSpace(req.GetDnsStatus())
	filtered := make([]*pb.AdminDomainItem, 0, len(items))
	for i, item := range items {
		if verifyStatus != "" && verifyStatus != "all" && item.VerifyStatus != verifyStatus {
			continue
		}
		if dnsStatus != "" && dnsStatus != "all" && item.DnsStatus != dnsStatus {
			continue
		}
		if keyword != "" {
			email := ""
			if user := users[domains[i].OwnerUserID]; user != nil {
				email = user.Email
			}
			haystack := strings.ToLower(item.Hostname + " " + item.UserName + " " + email)
			if !strings.Contains(haystack, keyword) {
				continue
			}
		}
		filtered = append(filtered, item)
	}
	total := int64(len(filtered))
	page, size := normalizePage(req.GetPage(), req.GetPageSize())
	start := (page - 1) * size
	if start > len(filtered) {
		start = len(filtered)
	}
	end := start + size
	if end > len(filtered) {
		end = len(filtered)
	}
	return &pb.ListAdminDomainsResponse{Status: okStatus(), Domains: filtered[start:end], Total: total}, nil
}

func reloadAdminDomain(ctx *app.Context, adminUser models.UserInfo, id string) (*pb.AdminDomainItem, error) {
	domain, err := dao.NewQuery(ctx).GetConsoleDomain(adminUser, id)
	if err != nil {
		return nil, err
	}
	db := dbOf(ctx)
	users := userNameMap(db)
	proxyNames := map[string]string{}
	if domain.BoundProxyID != nil && *domain.BoundProxyID != "" {
		var proxy models.FRPClientProxy
		if err := db.Select("name").Where("frp_client_proxy_id = ?", *domain.BoundProxyID).First(&proxy).Error; err == nil {
			proxyNames[proxy.FRPClientProxyID] = proxy.Name
		}
	}
	return adminDomainItem(domain, users, proxyNames), nil
}

// CreateAdminDomain 为指定用户新增域名（缺省为当前管理员）。
func CreateAdminDomain(ctx *app.Context, req *pb.CreateAdminDomainRequest) (*pb.CreateAdminDomainResponse, error) {
	target, err := loadTargetUser(ctx, req.GetUserId())
	if err != nil {
		return nil, err
	}
	token, err := randomHex(16)
	if err != nil {
		return nil, err
	}
	domain, err := dao.NewMutation(ctx).UpsertConsoleDomain(target, req.GetHostname(), token, time.Now())
	if err != nil {
		if strings.Contains(err.Error(), "already claimed") {
			return nil, conflictErr(err.Error())
		}
		return nil, err
	}
	users := map[int]*models.UserEntity{target.UserID: target}
	return &pb.CreateAdminDomainResponse{
		Status: okStatus(),
		Domain: adminDomainItem(domain, users, map[string]string{}),
	}, nil
}

// VerifyAdminDomain 校验任意用户域名的所有权 TXT 记录。
func VerifyAdminDomain(ctx *app.Context, req *pb.VerifyAdminDomainRequest) (*pb.VerifyAdminDomainResponse, error) {
	adminUser := currentUser(ctx)
	if adminUser == nil {
		return nil, forbiddenErr("permission denied")
	}
	if _, err := dao.NewQuery(ctx).GetConsoleDomain(adminUser, req.GetId()); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, notFoundErr("domain not found")
		}
		return nil, err
	}
	if _, err := console.VerifyConsoleDomain(ctx, &pb.VerifyConsoleDomainRequest{Id: req.GetId()}); err != nil {
		return nil, err
	}
	item, err := reloadAdminDomain(ctx, adminUser, req.GetId())
	if err != nil {
		return nil, err
	}
	return &pb.VerifyAdminDomainResponse{Status: okStatus(), Domain: item}, nil
}

// CheckAdminDomainDNS 重新检查域名 DNS 指向。
func CheckAdminDomainDNS(ctx *app.Context, req *pb.CheckAdminDomainDNSRequest) (*pb.CheckAdminDomainDNSResponse, error) {
	adminUser := currentUser(ctx)
	if adminUser == nil {
		return nil, forbiddenErr("permission denied")
	}
	if _, err := dao.NewQuery(ctx).GetConsoleDomain(adminUser, req.GetId()); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, notFoundErr("domain not found")
		}
		return nil, err
	}
	if _, err := console.CheckConsoleDomainDNS(ctx, &pb.CheckConsoleDomainDNSRequest{Id: req.GetId()}); err != nil {
		return nil, err
	}
	item, err := reloadAdminDomain(ctx, adminUser, req.GetId())
	if err != nil {
		return nil, err
	}
	return &pb.CheckAdminDomainDNSResponse{Status: okStatus(), Domain: item}, nil
}

// DeleteAdminDomain 删除任意用户的未绑定域名。
func DeleteAdminDomain(ctx *app.Context, req *pb.DeleteAdminDomainRequest) (*pb.DeleteAdminDomainResponse, error) {
	adminUser := currentUser(ctx)
	if adminUser == nil {
		return nil, forbiddenErr("permission denied")
	}
	if _, err := console.DeleteConsoleDomain(ctx, &pb.DeleteConsoleDomainRequest{Id: req.GetId()}); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, notFoundErr("domain not found")
		}
		return nil, err
	}
	return &pb.DeleteAdminDomainResponse{Status: okStatus()}, nil
}

// ExportAdminDomains 按筛选条件导出域名 CSV。
func ExportAdminDomains(ctx *app.Context, req *pb.ListAdminDomainsRequest) (*pb.ExportAdminDataResponse, error) {
	items, domains, err := loadAllAdminDomains(ctx)
	if err != nil {
		return nil, err
	}
	users := userNameMap(dbOf(ctx))
	keyword := strings.ToLower(strings.TrimSpace(req.GetKeyword()))
	rows := [][]string{{"域名", "所属用户", "验证状态", "DNS状态", "绑定隧道", "添加时间", "最后检查时间"}}
	for i, item := range items {
		if status := strings.TrimSpace(req.GetVerifyStatus()); status != "" && status != "all" && item.VerifyStatus != status {
			continue
		}
		if status := strings.TrimSpace(req.GetDnsStatus()); status != "" && status != "all" && item.DnsStatus != status {
			continue
		}
		if keyword != "" {
			email := ""
			if user := users[domains[i].OwnerUserID]; user != nil {
				email = user.Email
			}
			if !strings.Contains(strings.ToLower(item.Hostname+" "+item.UserName+" "+email), keyword) {
				continue
			}
		}
		rows = append(rows, []string{
			item.Hostname,
			item.UserName,
			item.VerifyStatus,
			item.DnsStatus,
			item.BoundTunnelName,
			formatTimeMs(item.CreatedAt),
			formatTimeMs(item.LastCheckedAt),
		})
	}
	content, err := csvString(rows)
	if err != nil {
		return nil, fmt.Errorf("encode csv: %w", err)
	}
	return &pb.ExportAdminDataResponse{Status: okStatus(), Filename: filenameWithTime("domains"), Content: content}, nil
}
