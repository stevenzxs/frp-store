package trafficquota

import (
	"math"
	"time"

	"github.com/VaalaCat/frp-panel/models"
)

const (
	DefaultCycleDays = 30

	TransitionBlocked          = "blocked"
	TransitionRecoveredPackage = "recovered_package"
	TransitionRecoveredCycle   = "recovered_cycle"
	TransitionRecoveredQuota   = "recovered_quota"
)

// CycleDays 返回生效的周期天数，非法值回退为 30 天。
func CycleDays(days int) int {
	if days <= 0 {
		return DefaultCycleDays
	}
	return days
}

func cyclePeriod(days int) time.Duration {
	return time.Duration(CycleDays(days)) * 24 * time.Hour
}

// CycleEndsAt 返回当前 30 天周期的结束时间。
func CycleEndsAt(start time.Time, days int) time.Time {
	return start.Add(cyclePeriod(days))
}

// RemainingBytes 返回当前周期剩余可用出站流量：基础剩余 + 流量包余额；不限流量返回 0。
func RemainingBytes(proxy *models.FRPClientProxy) int64 {
	if proxy == nil || proxy.BaseQuotaBytes <= 0 {
		return 0
	}
	baseRemaining := proxy.BaseQuotaBytes - proxy.QuotaCycleUsedOutBytes
	if baseRemaining < 0 {
		baseRemaining = 0
	}
	packageBalance := proxy.PackageBalanceBytes
	if packageBalance < 0 {
		packageBalance = 0
	}
	if baseRemaining > math.MaxInt64-packageBalance {
		return math.MaxInt64
	}
	return baseRemaining + packageBalance
}

// IsExhausted 判断配额是否已用尽：仅当设置了基础配额且当期用量达到基础额度、流量包余额为 0。
func IsExhausted(proxy *models.FRPClientProxy) bool {
	if proxy == nil || proxy.BaseQuotaBytes <= 0 {
		return false
	}
	return proxy.QuotaCycleUsedOutBytes >= proxy.BaseQuotaBytes && proxy.PackageBalanceBytes <= 0
}

// EnsureCycleStart 为已设置配额但缺少周期起点的隧道补齐起点。
func EnsureCycleStart(proxy *models.FRPClientProxy, now time.Time) {
	if proxy == nil || proxy.QuotaCycleStartedAt != nil {
		return
	}
	start := proxy.CreatedAt
	if start.IsZero() {
		start = now
	}
	copied := start
	proxy.QuotaCycleStartedAt = &copied
}

// AdvanceCycle 按 30 天整数倍推进周期，清零当期用量并保留流量包余额。
// 返回是否推进以及跨越的周期数。
func AdvanceCycle(proxy *models.FRPClientProxy, now time.Time, days int) (bool, int) {
	if proxy == nil || proxy.BaseQuotaBytes <= 0 {
		return false, 0
	}
	EnsureCycleStart(proxy, now)
	period := cyclePeriod(days)
	start := *proxy.QuotaCycleStartedAt
	if now.Before(start.Add(period)) {
		return false, 0
	}
	cycles := int64(now.Sub(start) / period)
	if cycles < 1 {
		cycles = 1
	}
	next := start.Add(time.Duration(cycles) * period)
	proxy.QuotaCycleStartedAt = &next
	proxy.QuotaCycleUsedOutBytes = 0
	return true, int(cycles)
}

// ApplyOutboundDelta 将合法出站增量计入当前周期：先消耗当期基础额度，超出部分再扣减流量包余额。
// 流量包余额不足时只扣到 0，当期用量继续累计实际出站字节数以便展示。
func ApplyOutboundDelta(proxy *models.FRPClientProxy, delta int64) {
	if proxy == nil || delta <= 0 || proxy.BaseQuotaBytes <= 0 {
		return
	}
	if proxy.QuotaCycleUsedOutBytes < 0 {
		proxy.QuotaCycleUsedOutBytes = 0
	}
	if proxy.PackageBalanceBytes < 0 {
		proxy.PackageBalanceBytes = 0
	}
	oldUsed := proxy.QuotaCycleUsedOutBytes
	if delta > math.MaxInt64-oldUsed {
		delta = math.MaxInt64 - oldUsed
	}
	if oldUsed < proxy.BaseQuotaBytes {
		baseRemainingBefore := proxy.BaseQuotaBytes - oldUsed
		if overflow := delta - baseRemainingBefore; overflow > 0 {
			proxy.PackageBalanceBytes = deductPackage(proxy.PackageBalanceBytes, overflow)
		}
	} else {
		proxy.PackageBalanceBytes = deductPackage(proxy.PackageBalanceBytes, delta)
	}
	proxy.QuotaCycleUsedOutBytes = oldUsed + delta
}

func deductPackage(balance, amount int64) int64 {
	if balance <= 0 || amount <= 0 {
		if balance < 0 {
			return 0
		}
		return balance
	}
	if amount >= balance {
		return 0
	}
	return balance - amount
}
