package platform_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/VaalaCat/frp-panel/biz/master"
	"github.com/VaalaCat/frp-panel/conf"
	"github.com/VaalaCat/frp-panel/defs"
	"github.com/VaalaCat/frp-panel/internal/testutil/frptest"
	"github.com/VaalaCat/frp-panel/models"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestTunnelPlansHandlerOptions(t *testing.T) {
	ctx, _ := frptest.NewContext(t, &frptest.NotificationStream{})
	instance := ctx.GetApp()
	db := instance.GetDBManager().GetDefaultDB()
	require.NoError(t, db.AutoMigrate(&models.User{}))
	config := conf.Config{}
	config.App.GlobalSecret = "plans-secret"
	config.App.CookieAge = 3600
	config.App.TrafficCycleDays = 0
	instance.SetConfig(config)
	require.NoError(t, db.Create(&models.User{UserEntity: &models.UserEntity{
		UserID: 1, TenantID: 1, UserName: "alice", Role: defs.UserRole_Normal, Status: 1, Email: "alice@example.com",
	}}).Error)
	token := conf.GetJWTWithAllPermission(config, 1)
	router := gin.New()
	master.ConfigureRouter(instance, router)

	req := httptest.NewRequest(http.MethodGet, "/api/v2/platform/tunnel_plans", strings.NewReader("{}"))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(defs.AuthorizationKey, token)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	var envelope struct {
		Code int `json:"code"`
		Body struct {
			BandwidthOptions []struct {
				Mbps  int32  `json:"mbps"`
				Label string `json:"label"`
			} `json:"bandwidth_options"`
			QuotaOptions []struct {
				Bytes int64  `json:"bytes"`
				GB    int32  `json:"gb"`
				Label string `json:"label"`
			} `json:"quota_options"`
			PackageOptions []struct {
				ID    string `json:"id"`
				Bytes int64  `json:"bytes"`
				GB    int32  `json:"gb"`
				Label string `json:"label"`
			} `json:"package_options"`
			QuotaCycleDays   int32  `json:"quota_cycle_days"`
			MinPackageBytes  int64  `json:"min_package_bytes"`
			MaxPackageBytes  int64  `json:"max_package_bytes"`
			MaxBandwidthMbps int32  `json:"max_bandwidth_mbps"`
			Note             string `json:"note"`
		} `json:"body"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &envelope), rec.Body.String())
	require.Equal(t, 200, envelope.Code)
	var bandwidths []int32
	for _, option := range envelope.Body.BandwidthOptions {
		bandwidths = append(bandwidths, option.Mbps)
	}
	require.Equal(t, []int32{0, 1, 2, 5, 10, 20}, bandwidths)
	require.Len(t, envelope.Body.QuotaOptions, 7)
	require.EqualValues(t, 0, envelope.Body.QuotaOptions[0].Bytes)
	require.Equal(t, "不限流量", envelope.Body.QuotaOptions[0].Label)
	require.EqualValues(t, defs.ByteGB, envelope.Body.QuotaOptions[1].Bytes)
	require.EqualValues(t, 50*defs.ByteGB, envelope.Body.QuotaOptions[6].Bytes)
	var packageGB []int32
	for _, option := range envelope.Body.PackageOptions {
		packageGB = append(packageGB, option.GB)
	}
	require.Equal(t, []int32{1, 5, 10, 50}, packageGB)
	require.Equal(t, "1gb", envelope.Body.PackageOptions[0].ID)
	require.EqualValues(t, defs.ByteGB, envelope.Body.PackageOptions[0].Bytes)
	require.EqualValues(t, 30, envelope.Body.QuotaCycleDays)
	require.EqualValues(t, defs.MinTrafficPackageBytes, envelope.Body.MinPackageBytes)
	require.EqualValues(t, defs.MaxTrafficPackageBytes, envelope.Body.MaxPackageBytes)
	require.EqualValues(t, defs.MaxBandwidthLimitMbps, envelope.Body.MaxBandwidthMbps)
	require.Contains(t, envelope.Body.Note, "支付尚未接入")
}
