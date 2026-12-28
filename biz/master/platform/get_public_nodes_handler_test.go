package platform_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/VaalaCat/frp-panel/biz/master"
	"github.com/VaalaCat/frp-panel/conf"
	"github.com/VaalaCat/frp-panel/defs"
	"github.com/VaalaCat/frp-panel/internal/testutil/frptest"
	"github.com/VaalaCat/frp-panel/models"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestPublicNodesHandler(t *testing.T) {
	ctx, _ := frptest.NewContext(t, &frptest.NotificationStream{})
	instance := ctx.GetApp()
	db := instance.GetDBManager().GetDefaultDB()
	require.NoError(t, db.AutoMigrate(&models.User{}, &models.FRPServer{}))
	config := conf.Config{}
	config.App.GlobalSecret = "public-nodes-secret"
	config.App.CookieAge = 3600
	instance.SetConfig(config)
	require.NoError(t, db.Create(&models.User{UserEntity: &models.UserEntity{
		UserID: 1, TenantID: 1, UserName: "alice", Role: defs.UserRole_Normal, Status: 1, Email: "alice@example.com",
	}}).Error)
	require.NoError(t, db.Create(&models.Agent{
		AgentID: "private-agent", Name: "home-nas", TenantID: 1, OwnerUserID: 1,
		Secret: "super-secret", LastRemoteIP: "10.0.0.1", LastSeenAt: time.Now(),
	}).Error)
	require.NoError(t, db.Create(&models.Agent{
		AgentID: "public-agent", Name: "edge-shanghai", TenantID: 1, OwnerUserID: 1,
		Secret: "server-secret", LastRemoteIP: "1.2.3.4", LastSeenAt: time.Now(),
	}).Error)
	server := models.FRPServer{
		FRPServerID: "srv-1", Name: "edge-gateway", TenantID: 1, OwnerUserID: 1,
		AgentID: ptrStr("public-agent"), ConfigMode: models.FRPConfigModeStructured,
	}
	require.NoError(t, db.Create(&server).Error)
	require.NoError(t, db.Model(&server).Update("access_hosts", `["tunnel.example.com"]`).Error)
	require.NoError(t, db.Model(&server).Update("sharing", `{"enabled":true,"protocols":["tcp","udp"],"port_range_start":30000,"port_range_end":30010,"bandwidth_mbps":100,"note":"电信 BGP"}`).Error)
	// 同一节点上未开启共享的网关不应覆盖已共享网关，即使其 frp_server_id 排序更靠前。
	unshared := models.FRPServer{
		FRPServerID: "srv-0", Name: "edge-unshared", TenantID: 1, OwnerUserID: 1,
		AgentID: ptrStr("public-agent"), ConfigMode: models.FRPConfigModeStructured,
	}
	require.NoError(t, db.Create(&unshared).Error)

	token := conf.GetJWTWithAllPermission(config, 1)
	router := gin.New()
	master.ConfigureRouter(instance, router)
	req := httptest.NewRequest(http.MethodGet, "/api/v2/platform/public-nodes", strings.NewReader("{}"))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(defs.AuthorizationKey, token)
	result := httptest.NewRecorder()
	router.ServeHTTP(result, req)

	require.Equal(t, http.StatusOK, result.Code)
	body := result.Body.String()
	require.NotContains(t, body, "private-agent")
	require.NotContains(t, body, "home-nas")
	require.NotContains(t, body, "super-secret")
	require.NotContains(t, body, "server-secret")
	require.NotContains(t, body, "last_remote_ip")
	require.NotContains(t, body, "owner_user_id")

	var envelope struct {
		Code int `json:"code"`
		Body struct {
			Nodes []struct {
				ID            string   `json:"id"`
				Name          string   `json:"name"`
				Online        bool     `json:"online"`
				PublicHosts   []string `json:"public_hosts"`
				Shared        bool     `json:"shared"`
				Protocols     []string `json:"protocols"`
				PortRange     string   `json:"port_range"`
				BandwidthMbps int32    `json:"bandwidth_mbps"`
				Note          string   `json:"note"`
			} `json:"nodes"`
		} `json:"body"`
	}
	require.NoError(t, json.Unmarshal([]byte(body), &envelope))
	require.Len(t, envelope.Body.Nodes, 1)
	require.Equal(t, "srv-1", envelope.Body.Nodes[0].ID)
	require.Equal(t, "edge-shanghai", envelope.Body.Nodes[0].Name)
	require.Equal(t, []string{"tunnel.example.com"}, envelope.Body.Nodes[0].PublicHosts)
	require.True(t, envelope.Body.Nodes[0].Shared)
	require.Equal(t, []string{"tcp", "udp"}, envelope.Body.Nodes[0].Protocols)
	require.Equal(t, "30000-30010", envelope.Body.Nodes[0].PortRange)
	require.EqualValues(t, 100, envelope.Body.Nodes[0].BandwidthMbps)
	require.Equal(t, "电信 BGP", envelope.Body.Nodes[0].Note)

	// 关闭共享后回退到该节点上的网关（仍标记为未共享），不再回退到 AgentID。
	require.NoError(t, db.Model(&server).Update("sharing", `{"enabled":false}`).Error)
	closedReq := httptest.NewRequest(http.MethodGet, "/api/v2/platform/public-nodes", strings.NewReader("{}"))
	closedReq.Header.Set("Content-Type", "application/json")
	closedReq.Header.Set(defs.AuthorizationKey, token)
	closedResult := httptest.NewRecorder()
	router.ServeHTTP(closedResult, closedReq)
	require.Equal(t, http.StatusOK, closedResult.Code)
	var closedEnvelope struct {
		Body struct {
			Nodes []struct {
				ID     string `json:"id"`
				Shared bool   `json:"shared"`
			} `json:"nodes"`
		} `json:"body"`
	}
	require.NoError(t, json.Unmarshal(closedResult.Body.Bytes(), &closedEnvelope))
	require.Len(t, closedEnvelope.Body.Nodes, 1)
	require.Equal(t, "srv-0", closedEnvelope.Body.Nodes[0].ID)
	require.False(t, closedEnvelope.Body.Nodes[0].Shared)
}

func ptrStr(s string) *string { return &s }
