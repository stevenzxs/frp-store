package domainverifier

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type fakeResolver struct {
	txts    []string
	txtErr  error
	cname   string
	ips     []net.IPAddr
	lookup  func(name string) error
}

func (f *fakeResolver) LookupTXT(_ context.Context, _ string) ([]string, error) { return f.txts, f.txtErr }
func (f *fakeResolver) LookupCNAME(_ context.Context, host string) (string, error) {
	if f.lookup != nil {
		if err := f.lookup(host); err != nil {
			return "", err
		}
	}
	return f.cname, nil
}
func (f *fakeResolver) LookupIPAddr(_ context.Context, host string) ([]net.IPAddr, error) {
	if f.lookup != nil {
		if err := f.lookup(host); err != nil {
			return nil, err
		}
	}
	return f.ips, nil
}

func TestVerifyTXT(t *testing.T) {
	now := time.Now()
	future := now.Add(time.Hour)
	past := now.Add(-time.Minute)

	err := VerifyTXT(context.Background(), &fakeResolver{txts: []string{"other", "frp-verify=abc123"}}, "app.example.com", "abc123", now, future)
	require.NoError(t, err)

	err = VerifyTXT(context.Background(), &fakeResolver{txts: []string{"frp-verify=wrong"}}, "app.example.com", "abc123", now, future)
	require.EqualError(t, err, "mismatch")

	err = VerifyTXT(context.Background(), &fakeResolver{txtErr: &net.DNSError{IsNotFound: true}}, "app.example.com", "abc123", now, future)
	require.EqualError(t, err, "not_found")

	err = VerifyTXT(context.Background(), &fakeResolver{txtErr: context.DeadlineExceeded}, "app.example.com", "abc123", now, future)
	require.EqualError(t, err, "timeout")

	err = VerifyTXT(context.Background(), &fakeResolver{txts: []string{"frp-verify=abc123"}}, "app.example.com", "abc123", now, past)
	require.EqualError(t, err, "expired")
}

func TestCheckDNS(t *testing.T) {
	ctx := context.Background()
	targets := []string{"edge.example.com"}

	// CNAME 指向共享网关接入主机。
	matched, reason := CheckDNS(ctx, &fakeResolver{cname: "edge.example.com."}, "app.example.com", targets)
	require.True(t, matched)
	require.Empty(t, reason)

	// A 记录解析到目标主机 IP。
	// CNAME 未命中时回退 A 记录匹配目标主机 IP。
	resolverWithTarget := &fakeResolver{
		cname: "",
		ips:   []net.IPAddr{{IP: net.ParseIP("203.0.113.10")}},
	}
	matched, reason = CheckDNS(ctx, resolverWithTarget, "app.example.com", targets)
	require.True(t, matched)
	require.Empty(t, reason)

	// 指向无关地址时返回未配置。
	mismatched := &fakeResolver{cname: "other.example.com."}
	matched, reason = CheckDNS(ctx, mismatched, "app.example.com", targets)
	require.False(t, matched)
	require.Equal(t, "unconfigured", reason)
}
