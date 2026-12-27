package admin_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/VaalaCat/frp-panel/biz/master"
	"github.com/VaalaCat/frp-panel/conf"
	"github.com/VaalaCat/frp-panel/defs"
	"github.com/VaalaCat/frp-panel/models"
	"github.com/VaalaCat/frp-panel/pb"
	"github.com/VaalaCat/frp-panel/services/app"
	"github.com/VaalaCat/frp-panel/services/domainverifier"
	masterSvc "github.com/VaalaCat/frp-panel/services/master"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"
	"gorm.io/gorm"
)

type testDomainResolver struct {
	txt   []string
	cname string
}

func (s *testDomainResolver) LookupTXT(context.Context, string) ([]string, error) { return s.txt, nil }
func (s *testDomainResolver) LookupCNAME(context.Context, string) (string, error) {
	return s.cname, nil
}
func (s *testDomainResolver) LookupIPAddr(context.Context, string) ([]net.IPAddr, error) {
	return nil, &net.DNSError{IsNotFound: true}
}

func createAdminSharedGateway(t *testing.T, env *adminTestEnv) string {
	t.Helper()
	payload := `{
		"name":"edge","agent_id":"a1","platform_auth":true,"config_mode":2,"config_format":1,"desired_state":1,
		"connect_urls":["tcp://edge.example.com:7000"],"access_hosts":["edge.example.com"],
		"server_config_json":"eyJiaW5kUG9ydCI6NzAwMCwidmhvc3RIVFRQUG9ydCI6ODAsInZob3N0SFRUUFNQb3J0Ijo4NDQzfQ==",
		"sharing":{"enabled":true,"protocols":["tcp","http","https"],"port_range_start":30000,"port_range_end":30010}
	}`
	req := httptest.NewRequest(http.MethodPost, "/api/v2/frp/server/create", strings.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(defs.AuthorizationKey, "Bearer "+env.token(1))
	rec := httptest.NewRecorder()
	env.router.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var envelope struct {
		Code int `json:"code"`
		Body struct {
			Server struct {
				ID string `json:"frp_server_id"`
			} `json:"server"`
		} `json:"body"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &envelope))
	require.EqualValues(t, 200, envelope.Code, rec.Body.String())
	require.NotEmpty(t, envelope.Body.Server.ID)
	return envelope.Body.Server.ID
}

func TestAdminNodesTunnelsDomainsAndOverview(t *testing.T) {
	env := newAdminTestEnv(t)
	adminToken := env.token(1)

	// 节点管理：创建、状态维护、列表筛选、负载指标、导出、删除保护。
	httpCode, body := env.postJSON(t, adminToken, "/api/v2/admin/nodes/create", `{"name":"上海电信","code":"cn-sh-01","region":"华东","status":"online","remark":"测试节点"}`)
	requireJSONSuccess(t, httpCode, body)
	node := body["node"].(map[string]any)
	nodeID := node["id"].(string)
	require.Equal(t, "cn-sh-01", node["code"])
	require.Equal(t, "offline", node["status"])
	require.EqualValues(t, -1, numVal(t, node["loadPercent"]))
	httpCode, body = env.postJSON(t, adminToken, "/api/v2/admin/nodes/update", fmt.Sprintf(`{"id":"%s","name":"上海电信2","region":"华东","status":"maintenance","remark":"维护"}`, nodeID))
	requireJSONSuccess(t, httpCode, body)
	require.Equal(t, "maintenance", body["node"].(map[string]any)["status"])
	httpCode, body = env.postJSON(t, adminToken, "/api/v2/admin/nodes/check", fmt.Sprintf(`{"id":"%s"}`, nodeID))
	requireJSONSuccess(t, httpCode, body)
	require.Equal(t, "maintenance", body["node"].(map[string]any)["status"])
	httpCode, body = env.postJSON(t, adminToken, "/api/v2/admin/nodes/list", `{"keyword":"cn-sh","region":"华东","status":"maintenance"}`)
	requireJSONSuccess(t, httpCode, body)
	require.EqualValues(t, 1, numVal(t, body["total"]))
	require.Equal(t, nodeID, body["nodes"].([]any)[0].(map[string]any)["id"])

	metricsCache := masterSvc.NewAgentMetricsCache(env.instance.GetControlConnections())
	env.instance.SetAgentMetricsCache(metricsCache)
	require.NoError(t, metricsCache.Save("a1", "session", 1, &pb.AgentMetrics{CpuPercent: proto.Float64(42)}))
	httpCode, body = env.postJSON(t, adminToken, "/api/v2/admin/nodes/list", `{"keyword":"agent"}`)
	requireJSONSuccess(t, httpCode, body)
	require.GreaterOrEqual(t, numVal(t, body["total"]), int64(1))
	agentNode := body["nodes"].([]any)[0].(map[string]any)
	require.Equal(t, "online", agentNode["status"])
	require.Equal(t, 42, int(numVal(t, agentNode["loadPercent"])))
	httpCode, body = env.postJSON(t, adminToken, "/api/v2/admin/nodes/export", `{"region":"华东"}`)
	requireJSONSuccess(t, httpCode, body)
	require.Contains(t, body["content"].(string), "节点名称,标识,区域,状态,负载,隧道数,版本,更新时间")
	require.Contains(t, body["content"].(string), "cn-sh-01")
	// 有依赖资源的节点不可删除。
	require.NoError(t, env.db.Create(&models.FRPClient{
		FRPClientID: "node-client", Name: "node-client", TenantID: 1, OwnerUserID: 1, AgentID: proto.String(nodeID), Version: 1,
	}).Error)
	httpCode, body = env.postJSON(t, adminToken, "/api/v2/admin/nodes/delete", fmt.Sprintf(`{"id":"%s"}`, nodeID))
	requireJSONStatus(t, httpCode, body, http.StatusConflict, pb.RespCode_RESP_CODE_HAS_DEPENDENTS)
	require.NoError(t, env.db.Where("frp_client_id = ?", "node-client").Delete(&models.FRPClient{}).Error)
	httpCode, body = env.postJSON(t, adminToken, "/api/v2/admin/nodes/delete", fmt.Sprintf(`{"id":"%s"}`, nodeID))
	requireJSONSuccess(t, httpCode, body)

	// 隧道管理：管理员为普通用户创建、筛选、更新、启停、导出、删除。
	gatewayID := createAdminSharedGateway(t, env)
	httpCode, body = env.postJSON(t, adminToken, "/api/v2/admin/tunnels/create",
		fmt.Sprintf(`{"name":"nas-web","protocol":"tcp","userId":"3","nodeId":"%s","localAddress":"127.0.0.1","localPort":8080,"idempotencyKey":"admin-tun-1"}`, gatewayID))
	requireJSONSuccess(t, httpCode, body)
	tunnel := body["tunnel"].(map[string]any)
	tunnelID := tunnel["id"].(string)
	require.Equal(t, "nas-web", tunnel["name"])
	require.EqualValues(t, 3, numVal(t, tunnel["userId"]))
	require.Equal(t, "bob", tunnel["userName"])
	require.Equal(t, "pending_connect", tunnel["status"])
	require.Contains(t, tunnel["publicEntry"].(string), ":30000")
	require.Equal(t, "127.0.0.1", tunnel["localAddress"])
	httpCode, body = env.postJSON(t, adminToken, "/api/v2/admin/tunnels/list", `{"keyword":"bob"}`)
	requireJSONSuccess(t, httpCode, body)
	require.EqualValues(t, 1, numVal(t, body["total"]))
	require.Equal(t, tunnelID, body["tunnels"].([]any)[0].(map[string]any)["id"])
	httpCode, body = env.postJSON(t, adminToken, "/api/v2/admin/tunnels/list", `{"protocol":"tcp","status":"pending_connect"}`)
	requireJSONSuccess(t, httpCode, body)
	require.EqualValues(t, 1, numVal(t, body["total"]))
	httpCode, body = env.postJSON(t, adminToken, "/api/v2/admin/tunnels/update",
		fmt.Sprintf(`{"id":"%s","expectedVersion":"0","localAddress":"127.0.0.2","localPort":9090}`, tunnelID))
	requireJSONSuccess(t, httpCode, body)
	require.Equal(t, "127.0.0.2", body["tunnel"].(map[string]any)["localAddress"])
	require.EqualValues(t, 9090, numVal(t, body["tunnel"].(map[string]any)["localPort"]))
	httpCode, body = env.postJSON(t, adminToken, "/api/v2/admin/tunnels/toggle", fmt.Sprintf(`{"id":"%s","expectedVersion":"0","stopped":true}`, tunnelID))
	requireJSONSuccess(t, httpCode, body)
	require.Equal(t, "stopped", body["tunnel"].(map[string]any)["status"])
	httpCode, body = env.postJSON(t, adminToken, "/api/v2/admin/tunnels/toggle", fmt.Sprintf(`{"id":"%s","stopped":false}`, tunnelID))
	requireJSONSuccess(t, httpCode, body)
	require.Equal(t, "pending_connect", body["tunnel"].(map[string]any)["status"])
	httpCode, body = env.postJSON(t, adminToken, "/api/v2/admin/tunnels/export", `{"keyword":"nas"}`)
	requireJSONSuccess(t, httpCode, body)
	require.Contains(t, body["content"].(string), "隧道名称,协议,状态,所属用户,中转节点,公网入口,内网目标,更新时间")
	require.Contains(t, body["content"].(string), "nas-web")
	require.Contains(t, body["content"].(string), "bob")

	// 域名管理：创建、验证、检查 DNS、筛选、导出。
	stub := &testDomainResolver{}
	originalResolver := domainverifier.DefaultResolver
	domainverifier.DefaultResolver = stub
	t.Cleanup(func() { domainverifier.DefaultResolver = originalResolver })
	httpCode, body = env.postJSON(t, adminToken, "/api/v2/admin/domains/create", `{"hostname":"Admin-App.Example.com.","userId":"3"}`)
	requireJSONSuccess(t, httpCode, body)
	domain := body["domain"].(map[string]any)
	domainID := domain["id"].(string)
	require.Equal(t, "admin-app.example.com", domain["hostname"])
	require.Equal(t, "bob", domain["userName"])
	require.Equal(t, "pending", domain["verifyStatus"])
	require.Equal(t, "unchecked", domain["dnsStatus"])
	token := domain["txtToken"].(string)
	require.Len(t, token, 32)
	stub.txt = []string{"frp-verify=" + token}
	httpCode, body = env.postJSON(t, adminToken, "/api/v2/admin/domains/verify", fmt.Sprintf(`{"id":"%s"}`, domainID))
	requireJSONSuccess(t, httpCode, body)
	require.Equal(t, "verified", body["domain"].(map[string]any)["verifyStatus"])
	require.Greater(t, numVal(t, body["domain"].(map[string]any)["boundAt"]), int64(0))
	stub.cname = "edge.example.com."
	httpCode, body = env.postJSON(t, adminToken, "/api/v2/admin/domains/check-dns", fmt.Sprintf(`{"id":"%s"}`, domainID))
	requireJSONSuccess(t, httpCode, body)
	require.Equal(t, "pointed", body["domain"].(map[string]any)["dnsStatus"])
	httpCode, body = env.postJSON(t, adminToken, "/api/v2/admin/domains/list", `{"keyword":"bob","verifyStatus":"verified","dnsStatus":"pointed"}`)
	requireJSONSuccess(t, httpCode, body)
	require.EqualValues(t, 1, numVal(t, body["total"]))
	require.Equal(t, domainID, body["domains"].([]any)[0].(map[string]any)["id"])
	httpCode, body = env.postJSON(t, adminToken, "/api/v2/admin/domains/export", `{"verifyStatus":"verified"}`)
	requireJSONSuccess(t, httpCode, body)
	require.Contains(t, body["content"].(string), "域名,所属用户,验证状态,DNS状态,绑定隧道,添加时间,最后检查时间")
	require.Contains(t, body["content"].(string), "admin-app.example.com")
	// 有绑定隧道时不能删除；新建未绑定域名可删除。
	httpCode, body = env.postJSON(t, adminToken, "/api/v2/admin/domains/create", `{"hostname":"temp.example.com","userId":"3"}`)
	requireJSONSuccess(t, httpCode, body)
	tempDomainID := body["domain"].(map[string]any)["id"].(string)
	httpCode, body = env.postJSON(t, adminToken, "/api/v2/admin/domains/delete", fmt.Sprintf(`{"id":"%s"}`, tempDomainID))
	requireJSONSuccess(t, httpCode, body)

	// 概览：统计、流量趋势、近期隧道、节点健康度。
	day := time.Now().UTC().Format(time.DateOnly)
	yesterday := time.Now().UTC().AddDate(0, 0, -1).Format(time.DateOnly)
	require.NoError(t, env.logDB.Create(&models.FRPTraffic{
		FRPServerID: "gw", ProcessID: "p1", ProxyName: "nas", ProxyType: "tcp", Day: day,
		TenantID: 1, OwnerUserID: 3, TrafficIn: 100, TrafficOut: 40,
	}).Error)
	require.NoError(t, env.logDB.Create(&models.FRPTraffic{
		FRPServerID: "gw", ProcessID: "p1", ProxyName: "nas", ProxyType: "tcp", Day: yesterday,
		TenantID: 1, OwnerUserID: 3, TrafficIn: 50, TrafficOut: 10,
	}).Error)
	httpCode, body = env.postJSON(t, adminToken, "/api/v2/admin/overview/get", `{"rangeDays":7}`)
	requireJSONSuccess(t, httpCode, body)
	require.Greater(t, numVal(t, body["capturedAtMs"]), int64(0))
	require.EqualValues(t, 3, numVal(t, body["usersAdmin"]))
	require.GreaterOrEqual(t, numVal(t, body["usersTotal"]), int64(4))
	require.GreaterOrEqual(t, numVal(t, body["usersNewThisMonth"]), int64(4))
	require.GreaterOrEqual(t, numVal(t, body["nodesTotal"]), int64(1))
	require.GreaterOrEqual(t, numVal(t, body["nodesOnline"]), int64(1))
	require.EqualValues(t, 1, numVal(t, body["tunnelsPending"]))
	require.EqualValues(t, 0, numVal(t, body["tunnelsRunning"]))
	require.EqualValues(t, 100, numVal(t, body["todayTrafficInBytes"]))
	require.EqualValues(t, 40, numVal(t, body["todayTrafficOutBytes"]))
	require.EqualValues(t, 140, numVal(t, body["todayTrafficTotalBytes"]))
	series := body["trafficSeries"].([]any)
	require.Len(t, series, 7)
	lastBucket := series[6].(map[string]any)
	require.Equal(t, day, lastBucket["day"])
	require.EqualValues(t, 100, numVal(t, lastBucket["trafficIn"]))
	require.EqualValues(t, 40, numVal(t, lastBucket["trafficOut"]))
	recent := body["recentTunnels"].([]any)
	require.NotEmpty(t, recent)
	require.Equal(t, tunnelID, recent[0].(map[string]any)["id"])
	health := body["nodeHealth"].([]any)
	require.NotEmpty(t, health)
	httpCode, body = env.postJSON(t, adminToken, "/api/v2/admin/overview/get", `{"rangeDays":30}`)
	requireJSONSuccess(t, httpCode, body)
	require.Len(t, body["trafficSeries"].([]any), 30)
	httpCode, body = env.postJSON(t, adminToken, "/api/v2/admin/overview/get", `{"rangeDays":999}`)
	requireJSONStatus(t, httpCode, body, http.StatusBadRequest, pb.RespCode_RESP_CODE_INVALID)

	// 删除隧道与域名，确认管理接口与底层数据一致。
	httpCode, body = env.postJSON(t, adminToken, "/api/v2/admin/tunnels/delete", fmt.Sprintf(`{"id":"%s"}`, tunnelID))
	requireJSONSuccess(t, httpCode, body)
	httpCode, body = env.postJSON(t, adminToken, "/api/v2/admin/tunnels/list", `{}`)
	requireJSONSuccess(t, httpCode, body)
	require.EqualValues(t, 0, numVal(t, body["total"]))
	httpCode, body = env.postJSON(t, adminToken, "/api/v2/admin/domains/delete", fmt.Sprintf(`{"id":"%s"}`, domainID))
	requireJSONSuccess(t, httpCode, body)
	// 普通用户旧控制台接口仍只返回本人数据。
	httpCode, body = env.postJSON(t, env.token(3), "/api/v2/console/domains/list", `{}`)
	require.Equal(t, http.StatusOK, httpCode, fmt.Sprint(body))
}

func TestAdminOverviewEmptyDatabase(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = sqlDB.Close() })
	require.NoError(t, db.AutoMigrate(
		&models.Agent{}, &models.FRPClient{}, &models.FRPClientProxy{}, &models.FRPServer{},
		&models.UserDomain{}, &models.User{}, &models.SystemSetting{}, &models.EmailVerificationCode{},
		&models.Role{}, &models.Menu{}, &models.RoleMenuPermission{}, &models.RoleButtonPermission{},
		&models.UserPasswordHistory{},
	))
	require.NoError(t, models.SeedAdminData(db))
	logDB, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	logSQL, err := logDB.DB()
	require.NoError(t, err)
	logSQL.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = logSQL.Close() })
	require.NoError(t, logDB.AutoMigrate(&models.FRPTraffic{}))
	manager := models.NewDBManager(defs.DBTypeSQLite3)
	manager.SetDB(defs.DBTypeSQLite3, defs.DBRoleDefault, db)
	manager.SetDB(defs.DBTypeSQLite3, defs.DBRoleLogDB, logDB)
	instance := app.NewApp()
	instance.SetDBManager(manager)
	cfg := conf.Config{}
	cfg.App.GlobalSecret = "empty-overview-secret"
	cfg.App.CookieAge = 3600
	cfg.App.CookieName = "frpp-test-cookie"
	instance.SetConfig(cfg)
	require.NoError(t, db.Create(&models.User{UserEntity: &models.UserEntity{
		UserID: 1, TenantID: 1, UserName: "admin", Email: "admin@example.com", Status: models.STATUS_NORMAL,
		Role: defs.UserRole_Admin, RoleKey: defs.RoleSuperAdmin,
	}}).Error)
	token := conf.GetJWTWithAllPermission(cfg, 1)
	router := gin.New()
	master.ConfigureRouter(instance, router)
	req := httptest.NewRequest(http.MethodPost, "/api/v2/admin/overview/get", strings.NewReader(`{"rangeDays":7}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(defs.AuthorizationKey, "Bearer "+token)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var body map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	requireJSONSuccess(t, rec.Code, body)
	require.EqualValues(t, 0, numVal(t, body["nodesTotal"]))
	require.EqualValues(t, 0, numVal(t, body["tunnelsRunning"]))
	require.EqualValues(t, 0, numVal(t, body["todayTrafficInBytes"]))
	require.EqualValues(t, 1, numVal(t, body["usersTotal"]))
	require.EqualValues(t, 1, numVal(t, body["usersAdmin"]))
	require.Len(t, body["trafficSeries"].([]any), 7)
	for _, raw := range body["trafficSeries"].([]any) {
		bucket := raw.(map[string]any)
		require.EqualValues(t, 0, numVal(t, bucket["trafficIn"]))
		require.EqualValues(t, 0, numVal(t, bucket["trafficOut"]))
	}
	require.Empty(t, body["recentTunnels"])
	require.Empty(t, body["nodeHealth"])

	// 普通用户访问概览被拒绝。
	require.NoError(t, db.Create(&models.User{UserEntity: &models.UserEntity{
		UserID: 2, TenantID: 1, UserName: "bob", Email: "bob2@example.com", Status: models.STATUS_NORMAL,
		Role: defs.UserRole_Normal, RoleKey: defs.RoleUser,
	}}).Error)
	normalToken := conf.GetJWTWithAllPermission(cfg, 2)
	req2 := httptest.NewRequest(http.MethodPost, "/api/v2/admin/overview/get", strings.NewReader(`{}`))
	req2.Header.Set("Content-Type", "application/json")
	req2.Header.Set(defs.AuthorizationKey, "Bearer "+normalToken)
	rec2 := httptest.NewRecorder()
	router.ServeHTTP(rec2, req2)
	require.Equal(t, http.StatusForbidden, rec2.Code, rec2.Body.String())
	// JSON 错误使用顶层 status.code=FORBIDDEN。
	var denyBody map[string]any
	require.NoError(t, json.Unmarshal(rec2.Body.Bytes(), &denyBody))
	code, msg := jsonStatus(t, denyBody)
	require.Equal(t, int(pb.RespCode_RESP_CODE_FORBIDDEN), code)
	require.Contains(t, msg, "permission denied")
	// protobuf 错误同样返回 403 + CommonResponse status。
	protoReq := httptest.NewRequest(http.MethodPost, "/api/v2/admin/overview/get", nil)
	protoReq.Header.Set("Content-Type", "application/x-protobuf")
	protoReq.Header.Set(defs.AuthorizationKey, "Bearer "+normalToken)
	protoRec := httptest.NewRecorder()
	router.ServeHTTP(protoRec, protoReq)
	require.Equal(t, http.StatusForbidden, protoRec.Code)
	failure := &pb.CommonResponse{}
	require.NoError(t, proto.Unmarshal(protoRec.Body.Bytes(), failure))
	require.Equal(t, pb.RespCode_RESP_CODE_FORBIDDEN, failure.GetStatus().GetCode())

}
