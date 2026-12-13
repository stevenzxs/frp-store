package dao

import (
	"testing"
	"time"

	"github.com/VaalaCat/frp-panel/models"
	v1 "github.com/fatedier/frp/pkg/config/v1"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestConsoleDomainUpsertAndExpiry(t *testing.T) {
	ctx, alice := newDaoTestCtx(t)
	require.NoError(t, ctx.GetApp().GetDBManager().GetDefaultDB().AutoMigrate(&models.UserDomain{}))
	bob := &models.UserEntity{UserID: 2, TenantID: 1, Status: 1}
	now := time.Now().Truncate(time.Second)

	created, err := NewMutation(ctx).UpsertConsoleDomain(alice, "App.Example.com.", "token-a", now)
	require.NoError(t, err)
	require.Equal(t, "app.example.com", created.Hostname)
	require.Equal(t, "pending", created.VerifyStatus)
	require.Equal(t, now.Add(24*time.Hour), created.TxtExpiresAt)

	// 24h 内其他用户不能抢占有效待验证记录。
	_, err = NewMutation(ctx).UpsertConsoleDomain(bob, "app.example.com", "token-b", now.Add(time.Hour))
	require.Error(t, err)

	// 同一用户重复登记复用原记录并刷新挑战。
	same, err := NewMutation(ctx).UpsertConsoleDomain(alice, "app.example.com", "token-a2", now.Add(time.Hour))
	require.NoError(t, err)
	require.Equal(t, created.DomainID, same.DomainID)

	// 过期未验证记录可被 Bob 接管。
	taken, err := NewMutation(ctx).UpsertConsoleDomain(bob, "app.example.com", "token-b", now.Add(25*time.Hour))
	require.NoError(t, err)
	require.Equal(t, created.DomainID, taken.DomainID)
	require.Equal(t, 2, taken.OwnerUserID)
	require.Equal(t, "token-b", taken.TxtToken)

	// 已验证记录不可被接管；绑定后禁止删除。
	verified := "verified"
	taken.VerifyStatus = verified
	require.NoError(t, ctx.GetApp().GetDBManager().GetDefaultDB().Model(taken).Updates(map[string]any{
		"verify_status": verified, "txt_expires_at": now.Add(365 * 24 * time.Hour),
	}).Error)
	_, err = NewMutation(ctx).UpsertConsoleDomain(alice, "app.example.com", "token-a3", now.Add(26*time.Hour))
	require.Error(t, err)

	proxyID := "proxy-1"
	require.NoError(t, ctx.GetApp().GetDBManager().GetDefaultDB().Model(taken).Update("bound_proxy_id", proxyID).Error)
	require.Error(t, NewMutation(ctx).DeleteConsoleDomain(bob, taken.DomainID))
	require.Error(t, NewMutation(ctx).DeleteConsoleDomain(alice, taken.DomainID))
}

func TestDeleteConsoleDomainDistinguishesBoundAndMissing(t *testing.T) {
	ctx, alice := newDaoTestCtx(t)
	db := ctx.GetApp().GetDBManager().GetDefaultDB()
	require.NoError(t, db.AutoMigrate(&models.UserDomain{}))
	bob := &models.UserEntity{UserID: 2, TenantID: 1, Status: 1}
	boundID, freeID := "proxy-bound", (*string)(nil)
	for _, record := range []*models.UserDomain{
		{DomainID: "dom-bound", TenantID: 1, OwnerUserID: 1, Hostname: "bound.example.com", BoundProxyID: &boundID},
		{DomainID: "dom-free", TenantID: 1, OwnerUserID: 1, Hostname: "free.example.com", BoundProxyID: freeID},
		{DomainID: "dom-bob", TenantID: 1, OwnerUserID: 2, Hostname: "bob.example.com"},
	} {
		require.NoError(t, db.Create(record).Error)
	}

	require.ErrorIs(t, NewMutation(ctx).DeleteConsoleDomain(alice, "missing"), gorm.ErrRecordNotFound)
	require.ErrorIs(t, NewMutation(ctx).DeleteConsoleDomain(bob, "dom-free"), gorm.ErrRecordNotFound)
	require.ErrorContains(t, NewMutation(ctx).DeleteConsoleDomain(alice, "dom-bound"), "domain is still bound")
	var stillBound models.UserDomain
	require.NoError(t, db.Where("domain_id = ?", "dom-bound").First(&stillBound).Error)
	require.NoError(t, NewMutation(ctx).DeleteConsoleDomain(alice, "dom-free"))
	require.ErrorIs(t, db.Where("domain_id = ?", "dom-free").First(&models.UserDomain{}).Error, gorm.ErrRecordNotFound)
}

func TestProxyDeletionPathsReleaseUserDomainBindings(t *testing.T) {
	ctx, owner := newFRPClientConfigTestContext(t)
	db := ctx.GetApp().GetDBManager().GetDefaultDB()

	bindDomain := func(id, hostname, proxyID string) {
		t.Helper()
		require.NoError(t, db.Create(&models.UserDomain{
			DomainID: id, TenantID: 1, OwnerUserID: 1, Hostname: hostname,
			VerifyStatus: models.DomainVerifyVerified, BoundProxyID: &proxyID,
		}).Error)
	}
	assertUnbound := func(id string) {
		t.Helper()
		var domain models.UserDomain
		require.NoError(t, db.Where("domain_id = ?", id).First(&domain).Error)
		require.Nil(t, domain.BoundProxyID, "domain %s must be unbound", id)
	}

	// 1. DeleteFRPClient deletes all connector proxies directly.
	require.NoError(t, NewMutation(ctx).CreateFRPClient(owner, rawFRPClient("conn-delete", convertibleClientJSON)))
	require.NoError(t, db.Create(&models.FRPClientProxy{FRPClientProxyID: "proxy-del", TenantID: 1, FRPClientID: "conn-delete", Name: "proxy", ProxyType: "tcp"}).Error)
	bindDomain("dom-del", "delete.example.com", "proxy-del")
	require.NoError(t, NewMutation(ctx).DeleteFRPClient(owner, "conn-delete", 1))
	assertUnbound("dom-del")

	// 2. ConvertFRPClientConfigMode recreates proxies with new IDs (raw -> structured).
	require.NoError(t, NewMutation(ctx).CreateFRPClient(owner, rawFRPClient("conn-convert", convertibleClientJSON)))
	require.NoError(t, db.Create(&models.FRPClientProxy{FRPClientProxyID: "proxy-conv", TenantID: 1, FRPClientID: "conn-convert", Name: "proxy", ProxyType: "tcp"}).Error)
	bindDomain("dom-conv", "convert.example.com", "proxy-conv")
	_, err := NewMutation(ctx).ConvertFRPClientConfigMode(owner, "conn-convert", 1, models.FRPConfigModeStructured)
	require.NoError(t, err)
	assertUnbound("dom-conv")

	// 3. DeleteFRPClientProxy removes a connector proxy directly.
	require.NoError(t, NewMutation(ctx).CreateFRPClient(owner, structuredFRPClient("conn-proxy", v1.ClientCommonConfig{})))
	proxy := structuredFRPProxy(t, "proxy-direct", "proxy")
	_, err = NewMutation(ctx).CreateFRPClientProxy(owner, "conn-proxy", 1, proxy)
	require.NoError(t, err)
	bindDomain("dom-proxy", "proxy.example.com", proxy.FRPClientProxyID)
	_, err = NewMutation(ctx).DeleteFRPClientProxy(owner, "conn-proxy", proxy.FRPClientProxyID, 2)
	require.NoError(t, err)
	assertUnbound("dom-proxy")
}
