package frpconfig

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/VaalaCat/frp-panel/defs"
	ftypes "github.com/fatedier/frp/pkg/config/types"
	v1 "github.com/fatedier/frp/pkg/config/v1"
)

const bitsPerMbps = 1_000_000

// BandwidthQuantityForMbps 将 Mbps 换算为 FRP 的带宽限制量（字节/秒）。
// 1 Mbps = 1,000,000 bit/s = 125,000 B/s。FRP BandwidthQuantity 只接受 KB/MB 后缀，
// 以 1024 字节为 1KB，因此以精确小数 KB 表示结果。
func BandwidthQuantityForMbps(mbps int) (ftypes.BandwidthQuantity, error) {
	if mbps < 0 || mbps > int(defs.MaxBandwidthLimitMbps) {
		return ftypes.BandwidthQuantity{}, fmt.Errorf("bandwidth_limit_mbps must be between 0 and %d", defs.MaxBandwidthLimitMbps)
	}
	if mbps == 0 {
		return ftypes.BandwidthQuantity{}, nil
	}
	bytesPerSecond := int64(mbps) * bitsPerMbps / 8
	kb := strconv.FormatFloat(float64(bytesPerSecond)/1024, 'f', -1, 64)
	quantity, err := ftypes.NewBandwidthQuantity(kb + "KB")
	if err != nil {
		return ftypes.BandwidthQuantity{}, fmt.Errorf("invalid bandwidth quantity: %w", err)
	}
	if quantity.Bytes() != bytesPerSecond {
		return ftypes.BandwidthQuantity{}, fmt.Errorf("bandwidth conversion mismatch: got %d want %d", quantity.Bytes(), bytesPerSecond)
	}
	return quantity, nil
}

// ApplyBandwidthLimitToProxyConfigurer 在强类型代理配置上设置/清除 transport.bandwidthLimit。
// 保留原有 bandwidthLimitMode（server 模式保持），未设置时默认 client 模式。
func ApplyBandwidthLimitToProxyConfigurer(proxy v1.ProxyConfigurer, mbps int) error {
	if proxy == nil || proxy.GetBaseConfig() == nil {
		return fmt.Errorf("proxy config is required")
	}
	base := proxy.GetBaseConfig()
	if mbps == 0 {
		base.Transport.BandwidthLimit = ftypes.BandwidthQuantity{}
		return nil
	}
	quantity, err := BandwidthQuantityForMbps(mbps)
	if err != nil {
		return err
	}
	base.Transport.BandwidthLimit = quantity
	if strings.TrimSpace(base.Transport.BandwidthLimitMode) == "" {
		base.Transport.BandwidthLimitMode = ftypes.BandwidthLimitModeClient
	}
	return nil
}

func applyBandwidthToProxyMap(proxy map[string]any, mbps int) (bool, error) {
	transport, _ := proxy["transport"].(map[string]any)
	if mbps == 0 {
		if transport == nil {
			return false, nil
		}
		current, exists := transport["bandwidthLimit"]
		if !exists {
			return false, nil
		}
		if text, ok := current.(string); ok && strings.TrimSpace(text) == "" {
			return false, nil
		}
		delete(transport, "bandwidthLimit")
		if len(transport) == 0 {
			delete(proxy, "transport")
		}
		return true, nil
	}
	quantity, err := BandwidthQuantityForMbps(mbps)
	if err != nil {
		return false, err
	}
	if transport == nil {
		transport = map[string]any{}
	} else {
		copied := make(map[string]any, len(transport)+2)
		for key, value := range transport {
			copied[key] = value
		}
		transport = copied
	}
	transport["bandwidthLimit"] = quantity.String()
	if mode, _ := transport["bandwidthLimitMode"].(string); strings.TrimSpace(mode) == "" {
		transport["bandwidthLimitMode"] = ftypes.BandwidthLimitModeClient
	}
	proxy["transport"] = transport
	return true, nil
}

// ApplyBandwidthLimitToProxySource 调整单个代理源配置中的 transport.bandwidthLimit，保留其它字段。
// mbps 为 0 且源配置未设置限制时返回原始字节不变。
func ApplyBandwidthLimitToProxySource(source ProxySource, mbps int) (ProxySource, error) {
	unchanged := ProxySource{Raw: bytes.Clone(source.Raw), Format: source.Format, WorkerTarget: source.WorkerTarget}
	if mbps < 0 || mbps > int(defs.MaxBandwidthLimitMbps) {
		return ProxySource{}, fmt.Errorf("bandwidth_limit_mbps must be between 0 and %d", defs.MaxBandwidthLimitMbps)
	}
	if mbps == 0 && !bytes.Contains(source.Raw, []byte("bandwidthLimit")) {
		return unchanged, nil
	}
	doc, proxy, err := decodeProxySource(source)
	if err != nil {
		if mbps == 0 {
			return unchanged, nil
		}
		return ProxySource{}, fmt.Errorf("cannot apply bandwidth limit: %w", err)
	}
	changed, err := applyBandwidthToProxyMap(proxy, mbps)
	if err != nil {
		return ProxySource{}, err
	}
	if !changed {
		return unchanged, nil
	}
	if err := proxyConversionTypes(doc, source.Format); err != nil {
		return ProxySource{}, err
	}
	raw, err := encodeProxyDocument(doc, source.Format)
	if err != nil {
		return ProxySource{}, err
	}
	result := ProxySource{Raw: raw, Format: source.Format}
	if err := validateProxyTemplates(result); err != nil {
		return ProxySource{}, fmt.Errorf("bandwidth limit changes template syntax: %w", err)
	}
	result.WorkerTarget = source.WorkerTarget
	return result, nil
}

// ApplyBandwidthLimitToTypedProxyJSON 调整类型化代理 JSON 中的 transport.bandwidthLimit。
func ApplyBandwidthLimitToTypedProxyJSON(raw []byte, mbps int) ([]byte, error) {
	unchanged := bytes.Clone(raw)
	if mbps < 0 || mbps > int(defs.MaxBandwidthLimitMbps) {
		return nil, fmt.Errorf("bandwidth_limit_mbps must be between 0 and %d", defs.MaxBandwidthLimitMbps)
	}
	if len(bytes.TrimSpace(raw)) == 0 || (mbps == 0 && !bytes.Contains(raw, []byte("bandwidthLimit"))) {
		return unchanged, nil
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var proxy map[string]any
	if err := decoder.Decode(&proxy); err != nil {
		if mbps == 0 {
			return unchanged, nil
		}
		return nil, fmt.Errorf("cannot apply bandwidth limit: %w", err)
	}
	changed, err := applyBandwidthToProxyMap(proxy, mbps)
	if err != nil {
		return nil, err
	}
	if !changed {
		return unchanged, nil
	}
	encoded, err := json.Marshal(proxy)
	if err != nil {
		return nil, err
	}
	return encoded, nil
}
