package frpconfig

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/VaalaCat/frp-panel/models"
	"github.com/VaalaCat/frp-panel/pb"
	ftypes "github.com/fatedier/frp/pkg/config/types"
	v1 "github.com/fatedier/frp/pkg/config/v1"
	"github.com/stretchr/testify/require"
	"gorm.io/datatypes"
)

func TestBandwidthQuantityForMbpsConversion(t *testing.T) {
	cases := map[int]int64{
		1:    125000,  // 1 Mbps = 1,000,000 bit/s = 125,000 B/s
		2:    250000,  // 2 Mbps
		5:    625000,  // 5 Mbps
		10:   1250000, // 10 Mbps
		20:   2500000, // 20 Mbps
		1000: 125000000,
	}
	for mbps, wantBytes := range cases {
		quantity, err := BandwidthQuantityForMbps(mbps)
		require.NoError(t, err, "mbps %d", mbps)
		require.NotEmpty(t, quantity.String(), "mbps %d", mbps)
		require.EqualValues(t, wantBytes, quantity.Bytes(), "mbps %d string %q", mbps, quantity.String())
		reparsed, err := ftypes.NewBandwidthQuantity(quantity.String())
		require.NoError(t, err, "mbps %d", mbps)
		require.EqualValues(t, wantBytes, reparsed.Bytes(), "mbps %d", mbps)
	}
	zero, err := BandwidthQuantityForMbps(0)
	require.NoError(t, err)
	require.Zero(t, zero.Bytes())
	require.Empty(t, zero.String())
	_, err = BandwidthQuantityForMbps(-1)
	require.Error(t, err)
	_, err = BandwidthQuantityForMbps(1001)
	require.Error(t, err)
}

func TestApplyBandwidthLimitToProxySourcePreservesOtherFields(t *testing.T) {
	raw := []byte(`{"proxies":[{"name":"web","type":"tcp","localIP":"127.0.0.1","localPort":8080,"remotePort":18080,"annotations":{"keep":"true"},"transport":{"useEncryption":true,"useCompression":true,"bandwidthLimitMode":"server","proxyProtocolVersion":"v2"}}]}`)
	source := ProxySource{Raw: raw, Format: pb.FRPConfigFormat_FRP_CONFIG_FORMAT_JSON}
	adjusted, err := ApplyBandwidthLimitToProxySource(source, 2)
	require.NoError(t, err)
	require.NotEqual(t, raw, adjusted.Raw)

	var doc struct {
		Proxies []map[string]any `json:"proxies"`
	}
	require.NoError(t, json.Unmarshal(adjusted.Raw, &doc))
	require.Len(t, doc.Proxies, 1)
	proxy := doc.Proxies[0]
	require.Equal(t, "web", proxy["name"])
	require.Equal(t, float64(8080), proxy["localPort"])
	annotations, ok := proxy["annotations"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, "true", annotations["keep"])
	transport, ok := proxy["transport"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, true, transport["useEncryption"])
	require.Equal(t, true, transport["useCompression"])
	require.Equal(t, "server", transport["bandwidthLimitMode"])
	require.Equal(t, "v2", transport["proxyProtocolVersion"])
	require.Equal(t, "244.140625KB", transport["bandwidthLimit"])

	loaded := parseSingleProxyConfigurer(t, adjusted.Raw)
	require.EqualValues(t, 250000, loaded.GetBaseConfig().Transport.BandwidthLimit.Bytes())
	require.Equal(t, "server", loaded.GetBaseConfig().Transport.BandwidthLimitMode)

	// 0 表示不限速：移除 bandwidthLimit 但保留其它 transport 字段。
	cleared, err := ApplyBandwidthLimitToProxySource(adjusted, 0)
	require.NoError(t, err)
	var clearedDoc struct {
		Proxies []map[string]any `json:"proxies"`
	}
	require.NoError(t, json.Unmarshal(cleared.Raw, &clearedDoc))
	clearedTransport, ok := clearedDoc.Proxies[0]["transport"].(map[string]any)
	require.True(t, ok)
	_, exists := clearedTransport["bandwidthLimit"]
	require.False(t, exists)
	require.Equal(t, true, clearedTransport["useEncryption"])
	require.Equal(t, "server", clearedTransport["bandwidthLimitMode"])
	require.Equal(t, "true", clearedDoc.Proxies[0]["annotations"].(map[string]any)["keep"])
}

func TestApplyBandwidthLimitDefaultsToClientMode(t *testing.T) {
	raw := []byte(`{"proxies":[{"name":"web","type":"tcp","localPort":8080,"remotePort":18080}]}`)
	adjusted, err := ApplyBandwidthLimitToProxySource(ProxySource{Raw: raw, Format: pb.FRPConfigFormat_FRP_CONFIG_FORMAT_JSON}, 5)
	require.NoError(t, err)
	loaded := parseSingleProxyConfigurer(t, adjusted.Raw)
	require.EqualValues(t, 625000, loaded.GetBaseConfig().Transport.BandwidthLimit.Bytes())
	require.Equal(t, "client", loaded.GetBaseConfig().Transport.BandwidthLimitMode)
}

func TestApplyBandwidthLimitZeroIsByteExactWhenUnset(t *testing.T) {
	jsonRaw := []byte(`{"proxies":[{"name":"web","type":"tcp","localPort":8080,"remotePort":18080}]}`)
	adjusted, err := ApplyBandwidthLimitToProxySource(ProxySource{Raw: jsonRaw, Format: pb.FRPConfigFormat_FRP_CONFIG_FORMAT_JSON}, 0)
	require.NoError(t, err)
	require.Equal(t, jsonRaw, adjusted.Raw)
	require.False(t, bytes.Contains(adjusted.Raw, []byte("bandwidthLimit")))

	tomlRaw := []byte("# untouched\n[[proxies]]\nname='web'\ntype='tcp'\nlocalIP='{{ .Envs.TARGET }}'\nlocalPort={{ .Envs.PORT }}\nremotePort=6000\n")
	tomlAdjusted, err := ApplyBandwidthLimitToProxySource(ProxySource{Raw: tomlRaw, Format: pb.FRPConfigFormat_FRP_CONFIG_FORMAT_TOML}, 0)
	require.NoError(t, err)
	require.Equal(t, tomlRaw, tomlAdjusted.Raw)
}

func TestApplyBandwidthLimitToProxyConfigurer(t *testing.T) {
	configurer := &v1.TCPProxyConfig{
		ProxyBaseConfig: v1.ProxyBaseConfig{
			Name: "web", Type: string(v1.ProxyTypeTCP),
			Transport:    v1.ProxyTransport{UseEncryption: true, UseCompression: true, BandwidthLimitMode: "server"},
			ProxyBackend: v1.ProxyBackend{LocalIP: "127.0.0.1", LocalPort: 8080},
		},
		RemotePort: 18080,
	}
	require.NoError(t, ApplyBandwidthLimitToProxyConfigurer(configurer, 5))
	require.EqualValues(t, 625000, configurer.Transport.BandwidthLimit.Bytes())
	require.Equal(t, "server", configurer.Transport.BandwidthLimitMode)
	require.True(t, configurer.Transport.UseEncryption)
	require.True(t, configurer.Transport.UseCompression)
	require.NoError(t, ApplyBandwidthLimitToProxyConfigurer(configurer, 0))
	require.Zero(t, configurer.Transport.BandwidthLimit.Bytes())
	require.Equal(t, "server", configurer.Transport.BandwidthLimitMode)
	require.Error(t, ApplyBandwidthLimitToProxyConfigurer(nil, 1))
}

func TestApplyBandwidthLimitToTypedProxyJSON(t *testing.T) {
	raw := []byte(`{"name":"web","type":"tcp","localPort":8080,"remotePort":18080,"transport":{"bandwidthLimit":"","bandwidthLimitMode":"client","useCompression":true}}`)
	// 空值的 bandwidthLimit 不触发改写，保持字节稳定。
	unchanged, err := ApplyBandwidthLimitToTypedProxyJSON(raw, 0)
	require.NoError(t, err)
	require.Equal(t, raw, unchanged)

	adjusted, err := ApplyBandwidthLimitToTypedProxyJSON(raw, 10)
	require.NoError(t, err)
	var doc map[string]any
	require.NoError(t, json.Unmarshal(adjusted, &doc))
	transport := doc["transport"].(map[string]any)
	require.Equal(t, "1220.703125KB", transport["bandwidthLimit"])
	require.Equal(t, true, transport["useCompression"])
	require.Equal(t, "client", transport["bandwidthLimitMode"])

	cleared, err := ApplyBandwidthLimitToTypedProxyJSON(adjusted, 0)
	require.NoError(t, err)
	var clearedDoc map[string]any
	require.NoError(t, json.Unmarshal(cleared, &clearedDoc))
	_, exists := clearedDoc["transport"].(map[string]any)["bandwidthLimit"]
	require.False(t, exists)
	require.Equal(t, true, clearedDoc["transport"].(map[string]any)["useCompression"])
}

func TestClientConfigAndSourcesApplyBandwidthLimit(t *testing.T) {
	client := &models.FRPClient{CommonConfig: datatypes.NewJSONType(v1.ClientCommonConfig{User: "alice"})}
	raw := []byte(`{"proxies":[{"name":"web","type":"tcp","localPort":8080,"remotePort":18080,"transport":{"useCompression":true}}]}`)
	rawProxy := &models.FRPClientProxy{
		FRPClientProxyID: "p1", Name: "web", ProxyType: "tcp",
		RawConfig: raw, ConfigFormat: pb.FRPConfigFormat_FRP_CONFIG_FORMAT_JSON,
		BandwidthLimitMbps: 2,
	}
	typedConfig, err := models.NewFRPClientProxyConfig(&v1.TCPProxyConfig{
		ProxyBaseConfig: v1.ProxyBaseConfig{
			Name: "typed", Type: string(v1.ProxyTypeTCP),
			Transport:    v1.ProxyTransport{BandwidthLimitMode: "client", UseEncryption: true},
			ProxyBackend: v1.ProxyBackend{LocalIP: "127.0.0.1", LocalPort: 8081},
		},
		RemotePort: 18081,
	})
	require.NoError(t, err)
	typedProxy := &models.FRPClientProxy{
		FRPClientProxyID: "p2", Name: "typed", ProxyType: "tcp",
		TypedConfig: datatypes.NewJSONType(typedConfig), BandwidthLimitMbps: 5,
	}

	config, err := ClientConfigFromModels(client, []*models.FRPClientProxy{rawProxy, typedProxy}, nil)
	require.NoError(t, err)
	require.Len(t, config.Proxies, 2)
	byName := map[string]v1.ProxyConfigurer{}
	for _, proxy := range config.Proxies {
		byName[proxy.GetBaseConfig().Name] = proxy
	}
	require.EqualValues(t, 250000, byName["web"].GetBaseConfig().Transport.BandwidthLimit.Bytes())
	require.Equal(t, "client", byName["web"].GetBaseConfig().Transport.BandwidthLimitMode)
	require.True(t, byName["web"].GetBaseConfig().Transport.UseCompression)
	require.EqualValues(t, 625000, byName["typed"].GetBaseConfig().Transport.BandwidthLimit.Bytes())
	require.True(t, byName["typed"].GetBaseConfig().Transport.UseEncryption)
	// 不修改模型原始配置。
	require.NotContains(t, string(rawProxy.RawConfig), "bandwidthLimit")
	require.Zero(t, typedProxy.TypedConfig.Data().Configurer().GetBaseConfig().Transport.BandwidthLimit.Bytes())

	_, sources, err := ClientSourcesFromModels(client, []*models.FRPClientProxy{rawProxy, typedProxy}, nil, true)
	require.NoError(t, err)
	require.Len(t, sources, 2)
	rawLoaded := parseSingleProxyConfigurer(t, sources[0].Raw)
	require.EqualValues(t, 250000, rawLoaded.GetBaseConfig().Transport.BandwidthLimit.Bytes())
	var typedDoc struct {
		Proxies []map[string]any `json:"proxies"`
	}
	require.NoError(t, json.Unmarshal(sources[1].Raw, &typedDoc))
	typedTransport := typedDoc.Proxies[0]["transport"].(map[string]any)
	require.Equal(t, "610.3515625KB", typedTransport["bandwidthLimit"])
	require.Equal(t, true, typedTransport["useEncryption"])
}

func parseSingleProxyConfigurer(t *testing.T, raw []byte) v1.ProxyConfigurer {
	t.Helper()
	config, result := ParseClientRaw(raw)
	require.True(t, result.Valid, result.Errors)
	require.Len(t, config.Proxies, 1)
	return config.Proxies[0]
}
