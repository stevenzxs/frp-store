package models

import (
	"strings"
	"testing"
	"time"

	"github.com/VaalaCat/frp-panel/pb"
	v1 "github.com/fatedier/frp/pkg/config/v1"
	"github.com/samber/lo"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"
	"gorm.io/datatypes"
)

func TestFRPServerProtoRoundTrip(t *testing.T) {
	for _, agent := range []*string{nil, lo.ToPtr("agent")} {
		info := &pb.FRPServerInfo{FrpServerId: "instance", Name: "name", TenantId: 0, OwnerUserId: 1, AgentId: agent, RawConfig: []byte("# comment\r\n\x00"), ConfigFormat: pb.FRPConfigFormat_FRP_CONFIG_FORMAT_TOML, DesiredState: pb.FRPDesiredState_FRP_DESIRED_STATE_STOPPED, Version: 3, ConfigMode: pb.FRPConfigMode_FRP_CONFIG_MODE_RAW}
		timestamp := time.Now()
		record := (&FRPServer{CreatedAt: timestamp}).FromPB(info)
		out := record.ToPB()
		require.True(t, proto.Equal(info, out))
		require.Equal(t, timestamp, record.CreatedAt)

		info.RawConfig[0] = 'x'
		require.NotEqual(t, info.RawConfig, record.RawConfig)
		out.RawConfig[0] = 'y'
		require.NotEqual(t, out.RawConfig, record.RawConfig)
		if agent != nil {
			*info.AgentId = "changed"
			require.Equal(t, "agent", *record.AgentID)
			*out.AgentId = "out"
			require.Equal(t, "agent", *record.AgentID)
		}
	}
	require.NotPanics(t, func() { (&FRPServer{}).FromPB(nil) })
}

func TestFRPStructuredServerProtoRoundTrip(t *testing.T) {
	info := &pb.FRPServerInfo{
		FrpServerId: "instance", Name: "name", ConfigMode: pb.FRPConfigMode_FRP_CONFIG_MODE_STRUCTURED,
		ServerConfigJson: []byte(`{"bindPort":7000}`), ConfigFormat: pb.FRPConfigFormat_FRP_CONFIG_FORMAT_JSON,
		DesiredState: pb.FRPDesiredState_FRP_DESIRED_STATE_STOPPED,
	}
	record := (&FRPServer{}).FromPB(info)
	require.Equal(t, 7000, record.ServerConfig.Data().BindPort)
	restored := (&FRPServer{}).FromPB(record.ToPB())
	require.Equal(t, record.ServerConfig.Data(), restored.ServerConfig.Data())
}

func TestFRPServerValidateSharing(t *testing.T) {
	base := func() *FRPServer {
		return &FRPServer{
			FRPServerID: "gw-1", Name: "edge", AgentID: lo.ToPtr("agent-1"), PlatformAuth: true,
			ConfigMode: FRPConfigModeStructured, ConfigFormat: pb.FRPConfigFormat_FRP_CONFIG_FORMAT_JSON,
			Sharing: datatypes.NewJSONType(FRPServerSharing{Enabled: true, PortRangeStart: 30000, PortRangeEnd: 30010}),
		}
	}
	valid := base()
	require.NoError(t, valid.ValidateSharing())
	require.Equal(t, []string{"tcp", "udp"}, valid.Sharing.Data().Protocols)

	for _, tc := range []struct {
		name   string
		mutate func(*FRPServer)
	}{
		{"no agent", func(s *FRPServer) { s.AgentID = nil }},
		{"platform auth off", func(s *FRPServer) { s.PlatformAuth = false }},
		{"templated raw", func(s *FRPServer) {
			s.ConfigMode = FRPConfigModeRaw
			s.RawConfig = []byte("bindPort = {{ .Envs.PORT }}")
		}},
		{"zero range", func(s *FRPServer) { s.Sharing = datatypes.NewJSONType(FRPServerSharing{Enabled: true}) }},
		{"reversed range", func(s *FRPServer) {
			s.Sharing = datatypes.NewJSONType(FRPServerSharing{Enabled: true, PortRangeStart: 30010, PortRangeEnd: 30000})
		}},
		{"unsupported protocol", func(s *FRPServer) {
			s.Sharing = datatypes.NewJSONType(FRPServerSharing{Enabled: true, PortRangeStart: 30000, PortRangeEnd: 30010, Protocols: []string{"ssh"}})
		}},
		{"http without vhost port", func(s *FRPServer) {
			s.Sharing = datatypes.NewJSONType(FRPServerSharing{Enabled: true, PortRangeStart: 30000, PortRangeEnd: 30010, Protocols: []string{"tcp", "http"}})
		}},
		{"https without vhost port", func(s *FRPServer) {
			s.ServerConfig = datatypes.NewJSONType(v1.ServerConfig{VhostHTTPPort: 80})
			s.Sharing = datatypes.NewJSONType(FRPServerSharing{Enabled: true, PortRangeStart: 30000, PortRangeEnd: 30010, Protocols: []string{"https"}})
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := base()
			tc.mutate(srv)
			require.Error(t, srv.ValidateSharing())
		})
	}

	web := base()
	web.ServerConfig = datatypes.NewJSONType(v1.ServerConfig{VhostHTTPPort: 80, VhostHTTPSPort: 8443})
	web.Sharing = datatypes.NewJSONType(FRPServerSharing{Enabled: true, PortRangeStart: 30000, PortRangeEnd: 30010, Protocols: []string{"tcp", "http", "https"}})
	require.NoError(t, web.ValidateSharing())
	require.Equal(t, []string{"tcp", "http", "https"}, web.Sharing.Data().Protocols)
}

func TestFRPServerValidateSharingRawVhostPorts(t *testing.T) {
	base := func(raw []byte, format pb.FRPConfigFormat) *FRPServer {
		return &FRPServer{
			FRPServerID: "gw-raw", Name: "raw-edge", AgentID: lo.ToPtr("agent-1"), PlatformAuth: true,
			ConfigMode: FRPConfigModeRaw, RawConfig: raw, ConfigFormat: format,
			Sharing: datatypes.NewJSONType(FRPServerSharing{
				Enabled: true, Protocols: []string{"http", "https"}, PortRangeStart: 30000, PortRangeEnd: 30010,
			}),
		}
	}
	for _, tc := range []struct {
		name   string
		raw    string
		format pb.FRPConfigFormat
	}{
		{"json", `{"bindPort":7000,"vhostHTTPPort":8080,"vhostHTTPSPort":8443}`, pb.FRPConfigFormat_FRP_CONFIG_FORMAT_JSON},
		{"toml", "bindPort = 7000\nvhostHTTPPort = 8080\nvhostHTTPSPort = 8443\n", pb.FRPConfigFormat_FRP_CONFIG_FORMAT_TOML},
		{"yaml", "bindPort: 7000\nvhostHTTPPort: 8080\nvhostHTTPSPort: 8443\n", pb.FRPConfigFormat_FRP_CONFIG_FORMAT_YAML},
	} {
		t.Run(tc.name, func(t *testing.T) {
			require.NoError(t, base([]byte(tc.raw), tc.format).ValidateSharing())
		})
	}

	missingHTTPS := base([]byte(`{"bindPort":7000,"vhostHTTPPort":8080}`), pb.FRPConfigFormat_FRP_CONFIG_FORMAT_JSON)
	missingHTTPS.Sharing = datatypes.NewJSONType(FRPServerSharing{Enabled: true, Protocols: []string{"https"}, PortRangeStart: 30000, PortRangeEnd: 30010})
	require.ErrorContains(t, missingHTTPS.ValidateSharing(), "vhostHTTPSPort")

	missingHTTP := base([]byte("bindPort = 7000\n"), pb.FRPConfigFormat_FRP_CONFIG_FORMAT_TOML)
	missingHTTP.Sharing = datatypes.NewJSONType(FRPServerSharing{Enabled: true, Protocols: []string{"http"}, PortRangeStart: 30000, PortRangeEnd: 30010})
	require.ErrorContains(t, missingHTTP.ValidateSharing(), "vhostHTTPPort")

	invalidRaw := base([]byte(`{"vhostHTTPSPort":`), pb.FRPConfigFormat_FRP_CONFIG_FORMAT_JSON)
	require.Error(t, invalidRaw.ValidateSharing())
}

func TestFRPServerValidation(t *testing.T) {
	for _, tc := range []struct {
		name   string
		id     string
		mode   FRPConfigMode
		format pb.FRPConfigFormat
		state  pb.FRPDesiredState
		valid  bool
	}{
		{"json running", "a", FRPConfigModeRaw, pb.FRPConfigFormat_FRP_CONFIG_FORMAT_JSON, pb.FRPDesiredState_FRP_DESIRED_STATE_RUNNING, true},
		{"yaml stopped", "a", FRPConfigModeRaw, pb.FRPConfigFormat_FRP_CONFIG_FORMAT_YAML, pb.FRPDesiredState_FRP_DESIRED_STATE_STOPPED, true},
		{"toml running", "a", FRPConfigModeRaw, pb.FRPConfigFormat_FRP_CONFIG_FORMAT_TOML, pb.FRPDesiredState_FRP_DESIRED_STATE_RUNNING, true},
		{"missing id", "", FRPConfigModeRaw, pb.FRPConfigFormat_FRP_CONFIG_FORMAT_JSON, pb.FRPDesiredState_FRP_DESIRED_STATE_RUNNING, false},
		{strings.Repeat("中", 256), "a", FRPConfigModeRaw, pb.FRPConfigFormat_FRP_CONFIG_FORMAT_TOML, pb.FRPDesiredState_FRP_DESIRED_STATE_RUNNING, false},
		{" ", "a", FRPConfigModeRaw, pb.FRPConfigFormat_FRP_CONFIG_FORMAT_JSON, pb.FRPDesiredState_FRP_DESIRED_STATE_RUNNING, false},
		{"unspecified mode", "a", "", pb.FRPConfigFormat_FRP_CONFIG_FORMAT_JSON, pb.FRPDesiredState_FRP_DESIRED_STATE_RUNNING, false},
		{"unspecified format", "a", FRPConfigModeRaw, pb.FRPConfigFormat_FRP_CONFIG_FORMAT_UNSPECIFIED, pb.FRPDesiredState_FRP_DESIRED_STATE_RUNNING, false},
		{"unknown format", "a", FRPConfigModeRaw, pb.FRPConfigFormat(99), pb.FRPDesiredState_FRP_DESIRED_STATE_RUNNING, false},
		{"unspecified state", "a", FRPConfigModeRaw, pb.FRPConfigFormat_FRP_CONFIG_FORMAT_JSON, pb.FRPDesiredState_FRP_DESIRED_STATE_UNSPECIFIED, false},
		{"unknown state", "a", FRPConfigModeRaw, pb.FRPConfigFormat_FRP_CONFIG_FORMAT_JSON, pb.FRPDesiredState(99), false},
		{"structured json", "a", FRPConfigModeStructured, pb.FRPConfigFormat_FRP_CONFIG_FORMAT_JSON, pb.FRPDesiredState_FRP_DESIRED_STATE_STOPPED, true},
		{"structured toml", "a", FRPConfigModeStructured, pb.FRPConfigFormat_FRP_CONFIG_FORMAT_TOML, pb.FRPDesiredState_FRP_DESIRED_STATE_STOPPED, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			record := &FRPServer{FRPServerID: tc.id, Name: tc.name, ConfigMode: tc.mode, ConfigFormat: tc.format, DesiredState: tc.state}
			if tc.valid {
				require.NoError(t, record.Validate())
			} else {
				require.Error(t, record.Validate())
			}
		})
	}
	validMaxName := &FRPServer{FRPServerID: "a", Name: strings.Repeat("中", 255), ConfigMode: FRPConfigModeRaw, ConfigFormat: pb.FRPConfigFormat_FRP_CONFIG_FORMAT_JSON, DesiredState: pb.FRPDesiredState_FRP_DESIRED_STATE_RUNNING}
	require.NoError(t, validMaxName.Validate())
	var missing *FRPServer
	require.Error(t, missing.Validate())
	require.Error(t, (&FRPServer{FRPServerID: "a", Name: "a", ConfigMode: FRPConfigModeStructured, RawConfig: []byte("{}"), ConfigFormat: pb.FRPConfigFormat_FRP_CONFIG_FORMAT_JSON, DesiredState: pb.FRPDesiredState_FRP_DESIRED_STATE_RUNNING}).Validate())
}

func TestRawPlatformAuthRequiresNode(t *testing.T) {
	server := &FRPServer{FRPServerID: "entry", Name: "香港入口", AgentID: lo.ToPtr("node"), ConfigMode: FRPConfigModeRaw, ConfigFormat: pb.FRPConfigFormat_FRP_CONFIG_FORMAT_TOML, DesiredState: pb.FRPDesiredState_FRP_DESIRED_STATE_RUNNING, PlatformAuth: true}
	require.NoError(t, server.Validate())
	server.AgentID = nil
	require.Error(t, server.Validate())
}

func TestValidateAccessHostLengthAndLabels(t *testing.T) {
	validLong := strings.Repeat("a", 63) + "." + strings.Repeat("b", 63) + "." + strings.Repeat("c", 63) + "." + strings.Repeat("d", 57) + ".com"
	require.Len(t, validLong, 253)
	for _, host := range []string{"edge.example.com", "a.example.com", "203.0.113.10", "::1", validLong} {
		require.NoError(t, ValidateAccessHost(host), host)
	}
	for _, host := range []string{
		strings.Repeat("a", 300) + ".example.com",
		strings.Repeat("a", 64) + ".example.com",
		"bad_host.example.com",
		"-bad.example.com",
		"bad-.example.com",
		"bad..example.com",
		"0.0.0.0",
		"example.com:80",
		"example.com/path",
	} {
		require.Error(t, ValidateAccessHost(host), host)
	}
}
