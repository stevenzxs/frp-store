package defs

import (
	"fmt"
	"strconv"
	"strings"
)

// 流量配额与流量包统一使用二进制单位（1GB = 1073741824 字节）。
const (
	ByteMB int64 = 1 << 20
	ByteGB int64 = 1 << 30
	ByteTB int64 = 1 << 40

	MinTrafficQuotaBytes    int64 = ByteMB
	MaxTrafficQuotaBytes    int64 = 10 * ByteTB
	MinTrafficPackageBytes  int64 = ByteMB
	MaxTrafficPackageBytes  int64 = 10 * ByteTB
	MaxBandwidthLimitMbps   int32 = 1000
	DefaultQuotaCycleDays         = 30
	DefaultQuotaCheckSecond       = 10
)

// 流量包来源。
const (
	TrafficPackageSourceAdmin           = "admin"
	TrafficPackageSourceConsolePurchase = "console_purchase"
)

type TrafficBandwidthOption struct {
	Mbps  int32
	Label string
}

type TrafficQuotaOption struct {
	Bytes int64
	GB    int32
	Label string
}

type TrafficPackageOption struct {
	ID    string
	Bytes int64
	GB    int32
	Label string
}

var tunnelBandwidthMbpsOptions = []int32{0, 1, 2, 5, 10, 20}
var tunnelQuotaGBOptions = []int32{0, 1, 2, 5, 10, 20, 50}
var tunnelPackageGBOptions = []int32{1, 5, 10, 50}

// TrafficBandwidthOptions 返回控制台创建隧道可选的带宽档位。
func TrafficBandwidthOptions() []TrafficBandwidthOption {
	options := make([]TrafficBandwidthOption, 0, len(tunnelBandwidthMbpsOptions))
	for _, mbps := range tunnelBandwidthMbpsOptions {
		label := "不限"
		if mbps > 0 {
			label = fmt.Sprintf("%d Mbps", mbps)
		}
		options = append(options, TrafficBandwidthOption{Mbps: mbps, Label: label})
	}
	return options
}

// TrafficQuotaOptions 返回每 30 天基础出站流量档位。
func TrafficQuotaOptions() []TrafficQuotaOption {
	options := make([]TrafficQuotaOption, 0, len(tunnelQuotaGBOptions))
	for _, gb := range tunnelQuotaGBOptions {
		label := "不限流量"
		if gb > 0 {
			label = fmt.Sprintf("%d GB / 30 天", gb)
		}
		options = append(options, TrafficQuotaOption{Bytes: int64(gb) * ByteGB, GB: gb, Label: label})
	}
	return options
}

// TrafficPackageOptions 返回可购买的流量包档位。
func TrafficPackageOptions() []TrafficPackageOption {
	options := make([]TrafficPackageOption, 0, len(tunnelPackageGBOptions))
	for _, gb := range tunnelPackageGBOptions {
		bytes := int64(gb) * ByteGB
		options = append(options, TrafficPackageOption{
			ID: fmt.Sprintf("%dgb", gb), Bytes: bytes, GB: gb,
			Label: fmt.Sprintf("流量包 %d GB", gb),
		})
	}
	return options
}

// ValidateBandwidthLimitMbps 校验带宽上限（0 表示不限）。
func ValidateBandwidthLimitMbps(mbps int32) error {
	if mbps < 0 || mbps > MaxBandwidthLimitMbps {
		return fmt.Errorf("bandwidth_limit_mbps must be between 0 and %d", MaxBandwidthLimitMbps)
	}
	return nil
}

// ValidateTrafficQuotaBytes 校验每周期基础额度（0 或不小于 1MB 且不超过 10TB）。
func ValidateTrafficQuotaBytes(bytes int64) error {
	if bytes == 0 {
		return nil
	}
	if bytes < MinTrafficQuotaBytes || bytes > MaxTrafficQuotaBytes {
		return fmt.Errorf("quota_bytes must be 0 or between %d and %d bytes", MinTrafficQuotaBytes, MaxTrafficQuotaBytes)
	}
	return nil
}

// ValidateTrafficPackageBytes 校验流量包字节数范围。
func ValidateTrafficPackageBytes(bytes int64) error {
	if bytes < MinTrafficPackageBytes || bytes > MaxTrafficPackageBytes {
		return fmt.Errorf("package_bytes must be between %d and %d bytes", MinTrafficPackageBytes, MaxTrafficPackageBytes)
	}
	return nil
}

// ResolveTrafficPackageBytes 解析流量包请求：显式字节数优先，其次按预设档位 ID。
func ResolveTrafficPackageBytes(packageID string, packageBytes int64) (int64, error) {
	if packageBytes > 0 {
		if err := ValidateTrafficPackageBytes(packageBytes); err != nil {
			return 0, err
		}
		return packageBytes, nil
	}
	id := strings.ToLower(strings.TrimSpace(packageID))
	if id == "" {
		return 0, fmt.Errorf("package_bytes or package_id is required")
	}
	for _, option := range TrafficPackageOptions() {
		if id == option.ID {
			return option.Bytes, nil
		}
	}
	if strings.HasSuffix(id, "gb") {
		if gb, err := strconv.ParseInt(strings.TrimSuffix(id, "gb"), 10, 64); err == nil && gb > 0 {
			bytes := gb * ByteGB
			if err := ValidateTrafficPackageBytes(bytes); err == nil {
				return bytes, nil
			}
		}
	}
	return 0, fmt.Errorf("unknown traffic package %q", packageID)
}
