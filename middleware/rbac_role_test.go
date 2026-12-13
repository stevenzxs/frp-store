package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/VaalaCat/frp-panel/defs"
	"github.com/VaalaCat/frp-panel/models"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func runRBAC(role, path string) *gin.Context {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, path, nil)
	c.Set(defs.UserInfoKey, &models.UserEntity{UserID: 2, Role: role, Status: 1})
	c.Set(defs.TokenPayloadKey_Permissions, []defs.APIPermission{{Method: "*", Path: "*"}})
	RBAC(nil)(c)
	return c
}

func TestRBACRestrictsOpsPathsForNormalUsers(t *testing.T) {
	for _, path := range []string{"/api/v2/frp/server/create", "/api/v2/frp/server/list", "/api/v2/worker/list", "/api/v2/wg/network/create"} {
		c := runRBAC(defs.UserRole_Normal, path)
		require.True(t, c.IsAborted(), "normal user should be blocked from %s", path)
	}

	for _, path := range []string{"/api/v2/agent/list", "/api/v2/frp/client/list", "/api/v2/platform/overview"} {
		c := runRBAC(defs.UserRole_Normal, path)
		require.False(t, c.IsAborted(), "normal user should still access %s", path)
	}

	c := runRBAC(defs.UserRole_Admin, "/api/v2/frp/server/create")
	require.False(t, c.IsAborted())
}
