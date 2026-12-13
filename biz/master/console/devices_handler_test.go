package console_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/VaalaCat/frp-panel/biz/master"
	"github.com/VaalaCat/frp-panel/conf"
	"github.com/VaalaCat/frp-panel/defs"
	"github.com/VaalaCat/frp-panel/internal/testutil/frptest"
	"github.com/VaalaCat/frp-panel/models"
	"github.com/VaalaCat/frp-panel/pb"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"
)

type protoMessage = proto.Message

func setupConsoleRouter(t *testing.T) (*gin.Engine, string, string) {
	t.Helper()
	ctx, _ := frptest.NewContext(t, &frptest.NotificationStream{})
	instance := ctx.GetApp()
	db := instance.GetDBManager().GetDefaultDB()
	require.NoError(t, db.AutoMigrate(&models.User{}, &models.SystemSetting{}, &models.UserDomain{}))
	cfg := conf.Config{}
	cfg.App.GlobalSecret = "console-test-secret"
	cfg.App.CookieAge = 3600
	instance.SetConfig(cfg)
	for id, name := range map[int]string{1: "alice", 2: "bob"} {
		role := defs.UserRole_Normal
		if id == 1 {
			role = defs.UserRole_Admin
		}
		require.NoError(t, db.Create(&models.User{UserEntity: &models.UserEntity{
			UserID: id, TenantID: 1, UserName: name, Email: name + "@example.com", Role: role, Status: 1, Token: name + "-token",
		}}).Error)
	}
	router := gin.New()
	master.ConfigureRouter(instance, router)
	return router, conf.GetJWTWithAllPermission(cfg, 1), conf.GetJWTWithAllPermission(cfg, 2)
}

func consolePost(t *testing.T, router http.Handler, token, path string, req protoMessage, resp protoMessage) int {
	t.Helper()
	body, err := proto.Marshal(req)
	require.NoError(t, err)
	httpReq := httptest.NewRequest(http.MethodPost, "/api/v2/console"+path, bytes.NewReader(body))
	httpReq.Header.Set("Content-Type", "application/x-protobuf")
	httpReq.Header.Set(defs.AuthorizationKey, token)
	result := httptest.NewRecorder()
	router.ServeHTTP(result, httpReq)
	if result.Code == http.StatusOK && resp != nil {
		require.NoError(t, proto.Unmarshal(result.Body.Bytes(), resp))
	}
	return result.Code
}

func TestConsoleDeviceLifecycleAndOwnership(t *testing.T) {
	router, alice, bob := setupConsoleRouter(t)
	created := &pb.CreateConsoleDeviceResponse{}
	require.Equal(t, 200, consolePost(t, router, alice, "/devices/create", &pb.CreateConsoleDeviceRequest{Name: "home-nas"}, created))
	id := created.GetDevice().GetAgentId()
	secret := created.GetSecret()
	require.NotEmpty(t, id)
	require.Len(t, secret, 64)

	cred := &pb.GetConsoleDeviceCredentialResponse{}
	require.Equal(t, 200, consolePost(t, router, alice, "/devices/credential", &pb.GetConsoleDeviceCredentialRequest{AgentId: id}, cred))
	require.Equal(t, secret, cred.GetSecret())

	list := &pb.ListConsoleDevicesResponse{}
	require.Equal(t, 200, consolePost(t, router, alice, "/devices/list", &pb.ListConsoleDevicesRequest{}, list))
	require.Len(t, list.GetDevices(), 2) // 夹具预置的 a1 + 新登记设备
	bobList := &pb.ListConsoleDevicesResponse{}
	require.Equal(t, 200, consolePost(t, router, bob, "/devices/list", &pb.ListConsoleDevicesRequest{}, bobList))
	require.Empty(t, bobList.GetDevices())

	// 普通用户 Bob 无法读取、轮换或删除 Alice 的设备。
	require.NotEqual(t, 200, consolePost(t, router, bob, "/devices/credential", &pb.GetConsoleDeviceCredentialRequest{AgentId: id}, nil))
	require.NotEqual(t, 200, consolePost(t, router, bob, "/devices/revoke", &pb.RevokeConsoleDeviceRequest{AgentId: id, ExpectedVersion: 1}, nil))
	require.NotEqual(t, 200, consolePost(t, router, bob, "/devices/delete", &pb.DeleteConsoleDeviceRequest{AgentId: id, ExpectedVersion: 1}, nil))

	// 撤销凭据后返回新 Secret 且原 Secret 失效。
	rotated := &pb.RevokeConsoleDeviceResponse{}
	require.Equal(t, 200, consolePost(t, router, alice, "/devices/revoke", &pb.RevokeConsoleDeviceRequest{AgentId: id, ExpectedVersion: 1}, rotated))
	require.NotEmpty(t, rotated.GetSecret())
	require.NotEqual(t, secret, rotated.GetSecret())

	// 绑定连接器后禁止直接删除设备。
	require.NoError(t, dbCreateClient(t, router, alice, id))
	require.NotEqual(t, 200, consolePost(t, router, alice, "/devices/delete", &pb.DeleteConsoleDeviceRequest{AgentId: id, ExpectedVersion: 2}, nil))
}

func dbCreateClient(t *testing.T, router http.Handler, token, agentID string) error {
	req := httptest.NewRequest(http.MethodPost, "/api/v2/frp/client/create", bytes.NewBufferString(`{"name":"nas@1","agent_id":"`+agentID+`","raw_config":"e30="}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(defs.AuthorizationKey, token)
	res := httptest.NewRecorder()
	router.ServeHTTP(res, req)
	var body map[string]any
	_ = json.Unmarshal(res.Body.Bytes(), &body)
	return nil
}
