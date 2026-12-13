package models

import (
	"fmt"
	"net/netip"
	"regexp"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/idna"
)

const (
	DomainVerifyPending  = "pending"
	DomainVerifyVerified = "verified"
	DomainVerifyFailed   = "failed"
)

// UserDomain 保存用户在控制台登记的自有域名及其验证、绑定状态。
type UserDomain struct {
	DomainID       string     `gorm:"type:varchar(36);primaryKey"`
	TenantID       int        `gorm:"not null;uniqueIndex:idx_user_domain_tenant_hostname;index:idx_user_domain_owner"`
	OwnerUserID    int        `gorm:"not null;index:idx_user_domain_owner"`
	Hostname       string     `gorm:"type:varchar(253);not null;uniqueIndex:idx_user_domain_tenant_hostname"`
	VerifyStatus   string     `gorm:"type:varchar(16);not null;default:'pending'"`
	TxtToken       string     `gorm:"type:varchar(64);not null"`
	TxtExpiresAt   time.Time  `gorm:"not null"`
	VerifiedAt     *time.Time
	BoundProxyID   *string    `gorm:"type:varchar(36);uniqueIndex:idx_user_domain_bound_proxy"`
	LastCheckStatus string    `gorm:"type:varchar(16);not null;default:'unchecked'"`
	LastCheckedAt  *time.Time
	LastError      string     `gorm:"type:varchar(255);not null;default:''"`
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

func (*UserDomain) TableName() string { return "user_domains" }

var hostnameLabelPattern = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?$`)

// NormalizeConsoleHostname 归一化用户输入的完整主机名为小写 IDNA ASCII 形式。
func NormalizeConsoleHostname(raw string) (string, error) {
	trimmed := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(raw)), ".")
	if trimmed == "" || len(trimmed) > 253 || strings.Contains(trimmed, "://") ||
		strings.ContainsAny(trimmed, " \t\r\n/:*") || strings.Contains(trimmed, ":") {
		return "", fmt.Errorf("invalid hostname")
	}
	ascii, err := idna.Lookup.ToASCII(trimmed)
	if err != nil {
		return "", fmt.Errorf("invalid hostname: %w", err)
	}
	ascii = strings.TrimSuffix(strings.ToLower(ascii), ".")
	if ascii == "" || len(ascii) > 253 {
		return "", fmt.Errorf("invalid hostname")
	}
	if _, err := netip.ParseAddr(ascii); err == nil {
		return "", fmt.Errorf("ip address is not allowed")
	}
	labels := strings.Split(ascii, ".")
	if len(labels) < 2 {
		return "", fmt.Errorf("hostname must contain a domain suffix")
	}
	if _, err := strconv.Atoi(labels[len(labels)-1]); err == nil {
		return "", fmt.Errorf("numeric top-level domain is not allowed")
	}
	for _, label := range labels {
		if len(label) == 0 || len(label) > 63 || !hostnameLabelPattern.MatchString(label) {
			return "", fmt.Errorf("invalid hostname label")
		}
	}
	return ascii, nil
}
