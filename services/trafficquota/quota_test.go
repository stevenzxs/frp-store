package trafficquota

import (
	"testing"
	"time"

	"github.com/VaalaCat/frp-panel/models"
	"github.com/stretchr/testify/require"
)

func TestApplyOutboundDeltaBaseFirstThenPackage(t *testing.T) {
	proxy := &models.FRPClientProxy{BaseQuotaBytes: 1000, PackageBalanceBytes: 500}

	ApplyOutboundDelta(proxy, 600)
	require.EqualValues(t, 600, proxy.QuotaCycleUsedOutBytes)
	require.EqualValues(t, 500, proxy.PackageBalanceBytes)
	require.EqualValues(t, 900, RemainingBytes(proxy))
	require.False(t, IsExhausted(proxy))

	// 跨越基础额度的部分按超出的字节数从流量包余额扣减。
	ApplyOutboundDelta(proxy, 600)
	require.EqualValues(t, 1200, proxy.QuotaCycleUsedOutBytes)
	require.EqualValues(t, 300, proxy.PackageBalanceBytes)
	require.EqualValues(t, 300, RemainingBytes(proxy))
	require.False(t, IsExhausted(proxy))

	// 基础额度已用完，后续增量全部从流量包扣减，最低到 0。
	ApplyOutboundDelta(proxy, 300)
	require.EqualValues(t, 1500, proxy.QuotaCycleUsedOutBytes)
	require.EqualValues(t, 0, proxy.PackageBalanceBytes)
	require.EqualValues(t, 0, RemainingBytes(proxy))
	require.True(t, IsExhausted(proxy))

	// 超额增量不会把流量包扣成负数，用量继续累计实际出站字节。
	ApplyOutboundDelta(proxy, 50)
	require.EqualValues(t, 1550, proxy.QuotaCycleUsedOutBytes)
	require.EqualValues(t, 0, proxy.PackageBalanceBytes)
	require.True(t, IsExhausted(proxy))
}

func TestApplyOutboundDeltaZeroAndNegative(t *testing.T) {
	proxy := &models.FRPClientProxy{BaseQuotaBytes: 100, PackageBalanceBytes: 10}
	ApplyOutboundDelta(proxy, 0)
	ApplyOutboundDelta(proxy, -50)
	require.EqualValues(t, 0, proxy.QuotaCycleUsedOutBytes)
	require.EqualValues(t, 10, proxy.PackageBalanceBytes)
}

func TestExactExhaustionBoundary(t *testing.T) {
	proxy := &models.FRPClientProxy{BaseQuotaBytes: 1000}
	ApplyOutboundDelta(proxy, 999)
	require.False(t, IsExhausted(proxy))
	require.EqualValues(t, 1, RemainingBytes(proxy))
	ApplyOutboundDelta(proxy, 1)
	require.True(t, IsExhausted(proxy))
	require.EqualValues(t, 0, RemainingBytes(proxy))
}

func TestUnlimitedQuotaNeverBlocksOrConsumesPackage(t *testing.T) {
	proxy := &models.FRPClientProxy{BaseQuotaBytes: 0, PackageBalanceBytes: 1234}
	ApplyOutboundDelta(proxy, 1<<40)
	require.Zero(t, proxy.QuotaCycleUsedOutBytes)
	require.EqualValues(t, 1234, proxy.PackageBalanceBytes)
	require.False(t, IsExhausted(proxy))
	require.Zero(t, RemainingBytes(proxy))
}

func TestCycleAdvanceSingleAndMultiple(t *testing.T) {
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	proxy := &models.FRPClientProxy{BaseQuotaBytes: 1000, QuotaCycleStartedAt: &start, QuotaCycleUsedOutBytes: 800, PackageBalanceBytes: 500}

	// 周期结束前 1 秒不推进。
	advanced, cycles := AdvanceCycle(proxy, start.Add(30*24*time.Hour-time.Second), 30)
	require.False(t, advanced)
	require.Zero(t, cycles)
	require.EqualValues(t, 800, proxy.QuotaCycleUsedOutBytes)

	// 到期推进一个周期：清零当期用量、保留流量包。
	advanced, cycles = AdvanceCycle(proxy, start.Add(30*24*time.Hour+time.Minute), 30)
	require.True(t, advanced)
	require.Equal(t, 1, cycles)
	require.EqualValues(t, 0, proxy.QuotaCycleUsedOutBytes)
	require.EqualValues(t, 500, proxy.PackageBalanceBytes)
	require.Equal(t, start.Add(30*24*time.Hour), *proxy.QuotaCycleStartedAt)
	require.Equal(t, start.Add(60*24*time.Hour), CycleEndsAt(*proxy.QuotaCycleStartedAt, 30))
}

func TestCycleAdvanceMultiplePeriodsKeepsAlignment(t *testing.T) {
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	proxy := &models.FRPClientProxy{BaseQuotaBytes: 1000, QuotaCycleStartedAt: &start, QuotaCycleUsedOutBytes: 1000, PackageBalanceBytes: 777}
	now := start.Add(95 * 24 * time.Hour)
	advanced, cycles := AdvanceCycle(proxy, now, 30)
	require.True(t, advanced)
	require.Equal(t, 3, cycles)
	require.Equal(t, start.Add(90*24*time.Hour), *proxy.QuotaCycleStartedAt)
	require.True(t, proxy.QuotaCycleStartedAt.Add(30*24*time.Hour).After(now))
	require.Zero(t, proxy.QuotaCycleUsedOutBytes)
	require.EqualValues(t, 777, proxy.PackageBalanceBytes)
}

func TestEnsureCycleStartFallsBackToCreationOrNow(t *testing.T) {
	created := time.Date(2025, 12, 1, 8, 0, 0, 0, time.UTC)
	proxy := &models.FRPClientProxy{BaseQuotaBytes: 10, CreatedAt: created}
	now := created.Add(48 * time.Hour)
	EnsureCycleStart(proxy, now)
	require.NotNil(t, proxy.QuotaCycleStartedAt)
	require.Equal(t, created, *proxy.QuotaCycleStartedAt)

	empty := &models.FRPClientProxy{BaseQuotaBytes: 10}
	EnsureCycleStart(empty, now)
	require.NotNil(t, empty.QuotaCycleStartedAt)
	require.Equal(t, now, *empty.QuotaCycleStartedAt)
}
