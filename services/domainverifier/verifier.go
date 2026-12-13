package domainverifier

import (
	"context"
	"errors"
	"net"
	"strings"
	"time"
)

const lookupTimeout = 5 * time.Second

// Resolver 抽象 DNS 查询，便于测试注入可控结果。
type Resolver interface {
	LookupTXT(ctx context.Context, name string) ([]string, error)
	LookupCNAME(ctx context.Context, host string) (string, error)
	LookupIPAddr(ctx context.Context, host string) ([]net.IPAddr, error)
}

// DefaultResolver 供控制台域名 Handler 调用，测试中可替换为受控解析器。
var DefaultResolver Resolver = NetResolver{}

// NetResolver 使用系统默认解析器。
type NetResolver struct{}

func (NetResolver) LookupTXT(ctx context.Context, name string) ([]string, error) {
	return net.DefaultResolver.LookupTXT(ctx, name)
}
func (NetResolver) LookupCNAME(ctx context.Context, host string) (string, error) {
	return net.DefaultResolver.LookupCNAME(ctx, host)
}
func (NetResolver) LookupIPAddr(ctx context.Context, host string) ([]net.IPAddr, error) {
	return net.DefaultResolver.LookupIPAddr(ctx, host)
}

// VerifyTXT 校验 _frp-verify.<hostname> 的 TXT 记录，错误文案直接对应前端原因码。
func VerifyTXT(ctx context.Context, resolver Resolver, hostname, token string, now, expiresAt time.Time) error {
	if now.After(expiresAt) {
		return errors.New("expired")
	}
	ctx, cancel := context.WithTimeout(ctx, lookupTimeout)
	defer cancel()
	records, err := resolver.LookupTXT(ctx, "_frp-verify."+hostname)
	if err != nil {
		var dnsErr *net.DNSError
		if errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &dnsErr) && dnsErr.IsTimeout) {
			return errors.New("timeout")
		}
		if errors.As(err, &dnsErr) && dnsErr.IsNotFound {
			return errors.New("not_found")
		}
		return errors.New("dns_error")
	}
	expected := "frp-verify=" + token
	for _, record := range records {
		if strings.TrimSpace(record) == expected || strings.TrimSpace(record) == token {
			return nil
		}
	}
	if len(records) == 0 {
		return errors.New("not_found")
	}
	return errors.New("mismatch")
}

// CheckDNS 检查域名 CNAME 或 A/AAAA 解析是否指向任一目标接入主机。
func CheckDNS(ctx context.Context, resolver Resolver, hostname string, targetHosts []string) (bool, string) {
	ctx, cancel := context.WithTimeout(ctx, lookupTimeout)
	defer cancel()
	normalizedTargets := make(map[string]bool)
	targetIPs := make(map[string]bool)
	for _, host := range targetHosts {
		host = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(host)), ".")
		if host == "" {
			continue
		}
		normalizedTargets[host] = true
		if ip := net.ParseIP(host); ip != nil {
			targetIPs[ip.String()] = true
			continue
		}
		if addrs, err := resolver.LookupIPAddr(ctx, host); err == nil {
			for _, addr := range addrs {
				targetIPs[addr.IP.String()] = true
			}
		}
	}
	if len(normalizedTargets) == 0 {
		return false, "unconfigured"
	}
	cname, err := resolver.LookupCNAME(ctx, hostname)
	if err != nil {
		var dnsErr *net.DNSError
		if errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &dnsErr) && dnsErr.IsTimeout) {
			return false, "timeout"
		}
	}
	cname = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(cname)), ".")
	if normalizedTargets[cname] {
		return true, ""
	}
	addrs, err := resolver.LookupIPAddr(ctx, hostname)
	if err != nil {
		var dnsErr *net.DNSError
		if errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &dnsErr) && dnsErr.IsTimeout) {
			return false, "timeout"
		}
		if cname != "" {
			// CNAME 已解析但目标主机暂无 A 记录时，视为未指向共享节点。
			return false, "unconfigured"
		}
		return false, "unconfigured"
	}
	for _, addr := range addrs {
		if targetIPs[addr.IP.String()] {
			return true, ""
		}
	}
	return false, "unconfigured"
}
