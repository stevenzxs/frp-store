package admin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/VaalaCat/frp-panel/conf"
	"github.com/VaalaCat/frp-panel/defs"
	"github.com/VaalaCat/frp-panel/internal/testutil/frptest"
	"github.com/VaalaCat/frp-panel/middleware"
	"github.com/VaalaCat/frp-panel/models"
	"github.com/VaalaCat/frp-panel/pb"
	"github.com/VaalaCat/frp-panel/services/app"
	"github.com/VaalaCat/frp-panel/utils"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

type installTestEnv struct {
	router   *gin.Engine
	instance app.Application
	db       *gorm.DB
	cfg      conf.Config
	tokens   map[int]string
}

func newInstallTestEnv(t *testing.T, mutate func(cfg *conf.Config)) *installTestEnv {
	t.Helper()
	stream := &frptest.NotificationStream{}
	ctx, _ := frptest.NewContext(t, stream)
	instance := ctx.GetApp()
	db := instance.GetDBManager().GetDefaultDB()
	require.NoError(t, db.AutoMigrate(
		&models.User{}, &models.SystemSetting{},
		&models.Role{}, &models.Menu{}, &models.RoleMenuPermission{},
		&models.RoleButtonPermission{}, &models.UserPasswordHistory{},
	))
	require.NoError(t, models.SeedAdminData(db))

	cfg := conf.Config{}
	cfg.App.GlobalSecret = "install-test-secret"
	cfg.App.CookieAge = 3600
	cfg.App.CookieName = "frpp-install-test-cookie"
	cfg.App.CookiePath = "/"
	cfg.App.ReleaseRepo = "stevenzxs/frp-store"
	cfg.App.DockerImage = "ghcr.io/stevenzxs/frp-store"
	cfg.App.ReleaseProbe = true
	cfg.Agent.InstallBinarySource = "auto"
	cfg.Master.APIScheme = "http"
	cfg.Node.InstallConcurrency = 2
	cfg.Node.InstallWaitOnlineSeconds = 1
	if mutate != nil {
		mutate(&cfg)
	}
	instance.SetConfig(cfg)

	hashed, err := utils.HashPassword("AdminPass123!")
	require.NoError(t, err)
	users := []models.UserEntity{
		{UserID: 1, TenantID: 1, UserName: "admin", Email: "admin@example.com", Password: hashed, Status: models.STATUS_NORMAL, Role: defs.UserRole_Admin, RoleKey: defs.RoleSuperAdmin},
		{UserID: 2, TenantID: 1, UserName: "admin2", Email: "admin2@example.com", Password: hashed, Status: models.STATUS_NORMAL, Role: defs.UserRole_Admin, RoleKey: defs.RoleSuperAdmin},
		{UserID: 3, TenantID: 1, UserName: "bob", Email: "bob@example.com", Password: hashed, Status: models.STATUS_NORMAL, Role: defs.UserRole_Normal, RoleKey: defs.RoleUser},
	}
	for i := range users {
		require.NoError(t, db.Create(&models.User{UserEntity: &users[i]}).Error)
	}
	tokens := map[int]string{}
	for _, uid := range []int{1, 2, 3} {
		tokens[uid] = conf.GetJWTWithAllPermission(cfg, uid)
	}

	router := gin.New()
	api := router.Group("/api")
	v2 := api.Group("/v2", middleware.JWTAuth(instance), middleware.AuthCtx(instance), middleware.RBAC(instance))
	adminRouter := v2.Group("/admin", middleware.AdminPermission(instance))
	adminRouter.POST("/nodes/install", app.WrapperAdmin(instance, InstallAdminNode))
	adminRouter.POST("/nodes/install/status", app.WrapperAdmin(instance, GetAdminNodeInstallStatus))
	adminRouter.POST("/nodes/list", app.WrapperAdmin(instance, ListAdminNodes))

	return &installTestEnv{router: router, instance: instance, db: db, cfg: cfg, tokens: tokens}
}

func (e *installTestEnv) post(t *testing.T, token, path, body string, headers map[string]string, host string) (int, map[string]any, string) {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set(defs.AuthorizationKey, "Bearer "+token)
	}
	if host != "" {
		req.Host = host
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	e.router.ServeHTTP(rec, req)
	var result map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &result), rec.Body.String())
	return rec.Code, result, rec.Body.String()
}

func installStatus(t *testing.T, body map[string]any) (int, string) {
	t.Helper()
	status, ok := body["status"].(map[string]any)
	require.True(t, ok, "missing status in %v", body)
	return int(status["code"].(float64)), fmt.Sprint(status["message"])
}

func requireInstallSuccess(t *testing.T, httpCode int, body map[string]any) {
	t.Helper()
	require.Equal(t, http.StatusOK, httpCode, fmt.Sprint(body))
	code, msg := installStatus(t, body)
	require.Equal(t, int(pb.RespCode_RESP_CODE_SUCCESS), code, msg)
}

func requireInstallStatus(t *testing.T, httpCode int, body map[string]any, wantHTTP int, wantCode pb.RespCode) {
	t.Helper()
	require.Equal(t, wantHTTP, httpCode, fmt.Sprint(body))
	code, _ := installStatus(t, body)
	require.Equal(t, int(wantCode), code, fmt.Sprint(body))
}

func findInstallStep(t *testing.T, body map[string]any, key string) map[string]any {
	t.Helper()
	steps, ok := body["steps"].([]any)
	require.True(t, ok, "missing steps in %v", body)
	for _, raw := range steps {
		step := raw.(map[string]any)
		if step["key"] == key {
			return step
		}
	}
	t.Fatalf("step %q not found in %v", key, body["steps"])
	return nil
}

type installFakeCall struct {
	Command string
	Stdin   []byte
}

type installFakeRunner struct {
	mu     sync.Mutex
	calls  []installFakeCall
	handle func(installFakeCall) (string, error)
}

func (r *installFakeRunner) Run(_ context.Context, command string, stdin io.Reader) (string, error) {
	var data []byte
	if stdin != nil {
		var err error
		data, err = io.ReadAll(stdin)
		if err != nil {
			return "", err
		}
	}
	call := installFakeCall{Command: command, Stdin: data}
	r.mu.Lock()
	r.calls = append(r.calls, call)
	r.mu.Unlock()
	if r.handle == nil {
		return "", fmt.Errorf("unexpected remote command: %s", command)
	}
	return r.handle(call)
}

func (r *installFakeRunner) Close() error { return nil }

func (r *installFakeRunner) Calls() []installFakeCall {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]installFakeCall, len(r.calls))
	copy(out, r.calls)
	return out
}

func extractScriptEnv(script, key string) string {
	prefix := key + "="
	for _, line := range strings.Split(script, "\n") {
		if strings.HasPrefix(line, prefix) {
			return strings.TrimSuffix(strings.TrimPrefix(line, prefix), "\r")
		}
	}
	return ""
}

func payloadForInstall(body map[string]any) string {
	encoded, _ := json.Marshal(body)
	return string(encoded)
}

func waitInstallTerminal(t *testing.T, env *installTestEnv, token, taskID string, timeout time.Duration) (map[string]any, string) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		httpCode, body, raw := env.post(t, token, "/api/v2/admin/nodes/install/status", fmt.Sprintf(`{"taskId":%q}`, taskID), nil, "")
		requireInstallSuccess(t, httpCode, body)
		state := body["state"].(string)
		if state == installStateSuccess || state == installStateFailed {
			return body, raw
		}
		if time.Now().After(deadline) {
			t.Fatalf("task %s did not finish, last state=%s body=%v", taskID, state, body)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func installBodyWithPassword(password string) map[string]any {
	return map[string]any{
		"name":         "上海节点",
		"code":         "sh-01",
		"region":       "华东",
		"remark":       "auto install",
		"sshHost":      "203.0.113.10",
		"sshPort":      2222,
		"sshUser":      "deploy",
		"sshPassword":  password,
		"apiUrl":       "https://frp.example.com",
		"releaseTag":   "v0.2.0",
		"binarySource": "github",
	}
}

func TestInstallAdminNodeValidationAndPermissions(t *testing.T) {
	env := newInstallTestEnv(t, nil)
	adminToken := env.tokens[1]

	// 权限：普通用户不能安装也不能查询安装状态。
	valid := installBodyWithPassword("S3cretPass!")
	httpCode, body, _ := env.post(t, env.tokens[3], "/api/v2/admin/nodes/install", payloadForInstall(valid), nil, "")
	requireInstallStatus(t, httpCode, body, http.StatusForbidden, pb.RespCode_RESP_CODE_FORBIDDEN)
	httpCode, body, _ = env.post(t, env.tokens[3], "/api/v2/admin/nodes/install/status", `{"taskId":"missing"}`, nil, "")
	requireInstallStatus(t, httpCode, body, http.StatusForbidden, pb.RespCode_RESP_CODE_FORBIDDEN)

	// 参数校验覆盖各必填字段与格式错误；失败请求不创建 Agent。
	badCases := []struct {
		name   string
		mutate func(map[string]any)
	}{
		{"missing name", func(m map[string]any) { m["name"] = "  " }},
		{"long name", func(m map[string]any) { m["name"] = strings.Repeat("节", 256) }},
		{"missing host", func(m map[string]any) { m["sshHost"] = " " }},
		{"host control char", func(m map[string]any) { m["sshHost"] = "host\nname" }},
		{"host space", func(m map[string]any) { m["sshHost"] = "bad host" }},
		{"host invalid chars", func(m map[string]any) { m["sshHost"] = "host;rm" }},
		{"port too large", func(m map[string]any) { m["sshPort"] = 70000 }},
		{"port negative", func(m map[string]any) { m["sshPort"] = -1 }},
		{"missing user", func(m map[string]any) { m["sshUser"] = "" }},
		{"user whitespace", func(m map[string]any) { m["sshUser"] = "bad user" }},
		{"missing password", func(m map[string]any) { m["sshPassword"] = "" }},
		{"password newline", func(m map[string]any) { m["sshPassword"] = "line1\nline2" }},
		{"api url scheme", func(m map[string]any) { m["apiUrl"] = "ftp://frp.example.com" }},
		{"api url userinfo", func(m map[string]any) { m["apiUrl"] = "http://user@frp.example.com" }},
		{"api url query", func(m map[string]any) { m["apiUrl"] = "http://frp.example.com?x=1" }},
		{"api url port", func(m map[string]any) { m["apiUrl"] = "http://frp.example.com:70000" }},
		{"bad release tag", func(m map[string]any) { m["releaseTag"] = "bad/tag" }},
		{"bad binary source", func(m map[string]any) { m["binarySource"] = "s3" }},
	}
	for _, tc := range badCases {
		t.Run(tc.name, func(t *testing.T) {
			payload := installBodyWithPassword("S3cretPass!")
			tc.mutate(payload)
			httpCode, body, _ := env.post(t, adminToken, "/api/v2/admin/nodes/install", payloadForInstall(payload), nil, "")
			requireInstallStatus(t, httpCode, body, http.StatusBadRequest, pb.RespCode_RESP_CODE_INVALID)
		})
	}
	var agentCount int64
	require.NoError(t, env.db.Model(&models.Agent{}).Count(&agentCount).Error)
	require.EqualValues(t, 1, agentCount, "只有 frptest 初始化的 a1 节点")

	// 未知或缺失 task_id 的状态查询。
	httpCode, body, _ = env.post(t, adminToken, "/api/v2/admin/nodes/install/status", `{}`, nil, "")
	requireInstallStatus(t, httpCode, body, http.StatusBadRequest, pb.RespCode_RESP_CODE_INVALID)
	httpCode, body, _ = env.post(t, adminToken, "/api/v2/admin/nodes/install/status", `{"taskId":"missing-task"}`, nil, "")
	requireInstallStatus(t, httpCode, body, http.StatusNotFound, pb.RespCode_RESP_CODE_NOT_FOUND)
}

func TestInstallAdminNodeSuccessFlow(t *testing.T) {
	env := newInstallTestEnv(t, func(cfg *conf.Config) {
		cfg.Node.InstallWaitOnlineSeconds = 2
	})
	originalPoll := adminInstallOnlinePollInterval
	adminInstallOnlinePollInterval = 10 * time.Millisecond
	t.Cleanup(func() { adminInstallOnlinePollInterval = originalPoll })

	password := "S3cretPass!"
	runner := &installFakeRunner{}
	agentIDFromInstall := ""
	runner.handle = func(call installFakeCall) (string, error) {
		stdin := string(call.Stdin)
		switch {
		case call.Command == "sh -s" && strings.Contains(stdin, "uname -s"):
			return "FRPP_OS:Linux\nFRPP_ARCH:x86_64\n", nil
		case call.Command == "sh -s" && strings.Contains(stdin, "curl -fsSL"):
			return "FRPP_DOWNLOAD_OK\n", nil
		case strings.Contains(stdin, "frp-panel install agent --env-file"):
			agentIDFromInstall = extractScriptEnv(stdin, "AGENT_ID")
			return "FRPP_INSTALL_OK\n", nil
		case strings.Contains(stdin, "frp-panel start agent"):
			if agentIDFromInstall == "" {
				return "", errors.New("missing agent id in install script")
			}
			env.instance.GetControlConnections().Publish(defs.NewConnector(agentIDFromInstall, "install-session", nil))
			return "FRPP_START_OK\n", nil
		case call.Command == cleanupTempBinaryCommand:
			return "", nil
		default:
			return "", fmt.Errorf("unexpected remote command: %s", call.Command)
		}
	}
	originalConnector := adminInstallSSHConnector
	t.Cleanup(func() { adminInstallSSHConnector = originalConnector })
	var targetMu sync.Mutex
	var gotTarget sshTarget
	adminInstallSSHConnector = func(_ context.Context, target sshTarget, _ time.Duration) (remoteCommandRunner, error) {
		targetMu.Lock()
		gotTarget = target
		targetMu.Unlock()
		return runner, nil
	}

	httpCode, body, raw := env.post(t, env.tokens[1], "/api/v2/admin/nodes/install", payloadForInstall(installBodyWithPassword(password)), nil, "")
	requireInstallSuccess(t, httpCode, body)
	require.Equal(t, installStatePending, body["state"])
	taskID := body["taskId"].(string)
	require.NotEmpty(t, taskID)
	initialNode := body["node"].(map[string]any)
	agentID := initialNode["id"].(string)
	require.NotEmpty(t, agentID)
	require.Equal(t, "上海节点", initialNode["name"])
	require.Equal(t, "sh-01", initialNode["code"])
	require.Equal(t, "offline", initialNode["status"])
	initialGateway := initialNode["gateway"].(map[string]any)
	require.Equal(t, "上海节点-gateway", initialGateway["name"])
	require.Equal(t, []any{"tcp://127.0.0.1:7000"}, initialGateway["connectUrls"])
	require.Equal(t, true, initialGateway["sharingEnabled"])
	gatewayID := initialGateway["frpServerId"].(string)
	require.NotEmpty(t, gatewayID)
	var createdServers []models.FRPServer
	require.NoError(t, env.db.Where("agent_id = ?", agentID).Find(&createdServers).Error)
	require.Len(t, createdServers, 1)
	require.Equal(t, gatewayID, createdServers[0].FRPServerID)
	require.NotContains(t, raw, password)

	targetMu.Lock()
	require.Equal(t, "203.0.113.10", gotTarget.Host)
	require.Equal(t, 2222, gotTarget.Port)
	require.Equal(t, "deploy", gotTarget.User)
	require.Equal(t, password, gotTarget.Password)
	targetMu.Unlock()

	// 其他管理员看不到该任务。
	httpCode, body, _ = env.post(t, env.tokens[2], "/api/v2/admin/nodes/install/status", fmt.Sprintf(`{"taskId":%q}`, taskID), nil, "")
	requireInstallStatus(t, httpCode, body, http.StatusNotFound, pb.RespCode_RESP_CODE_NOT_FOUND)

	finalBody, finalRaw := waitInstallTerminal(t, env, env.tokens[1], taskID, 5*time.Second)
	require.Equal(t, installStateSuccess, finalBody["state"], fmt.Sprint(finalBody))
	message := finalBody["message"].(string)
	require.Contains(t, message, "安装完成")
	require.Contains(t, message, "https://frp.example.com")
	steps := finalBody["steps"].([]any)
	require.Len(t, steps, 6)
	expectedKeys := []string{"connect", "probe", "download", "install", "start", "wait_online"}
	for i, rawStep := range steps {
		step := rawStep.(map[string]any)
		require.Equal(t, expectedKeys[i], step["key"])
		require.Equal(t, installStepSuccess, step["status"], fmt.Sprint(step))
	}
	require.Contains(t, findInstallStep(t, finalBody, "connect")["detail"], "deploy@203.0.113.10:2222")
	require.Contains(t, findInstallStep(t, finalBody, "probe")["detail"], "Linux")
	require.Contains(t, findInstallStep(t, finalBody, "probe")["detail"], "amd64")
	downloadDetail := findInstallStep(t, finalBody, "download")["detail"].(string)
	require.Contains(t, downloadDetail, "GitHub")
	require.Contains(t, downloadDetail, "v0.2.0")
	require.Contains(t, downloadDetail, "frp-panel-linux-amd64")
	installDetail := findInstallStep(t, finalBody, "install")["detail"].(string)
	require.Contains(t, installDetail, "AGENT_API_URL=https://frp.example.com")
	require.Contains(t, findInstallStep(t, finalBody, "wait_online")["detail"], "节点已上线")
	finalNode := finalBody["node"].(map[string]any)
	require.Equal(t, agentID, finalNode["id"])
	require.Equal(t, "online", finalNode["status"])
	require.Equal(t, gatewayID, finalNode["gateway"].(map[string]any)["frpServerId"])

	var stored models.Agent
	require.NoError(t, env.db.Where("agent_id = ?", agentID).First(&stored).Error)
	require.EqualValues(t, 1, stored.OwnerUserID)
	require.Len(t, stored.Secret, 64)
	require.Equal(t, "sh-01", stored.NodeCode)
	require.Equal(t, "华东", stored.Region)
	require.Equal(t, "auto install", stored.Remark)
	require.Equal(t, pb.AgentDesiredState_AGENT_DESIRED_STATE_RUNNING, stored.DesiredState)
	require.NotContains(t, finalRaw, password)
	require.NotContains(t, finalRaw, stored.Secret)

	// 检查脚本参数、二进制来源 URL、sudo 密码行与安全边界。
	calls := runner.Calls()
	require.GreaterOrEqual(t, len(calls), 4)
	var probeSeen, downloadSeen, installSeen, startSeen bool
	for _, call := range calls {
		require.NotContains(t, call.Command, password)
		require.NotContains(t, call.Command, stored.Secret)
		stdin := string(call.Stdin)
		switch {
		case call.Command == "sh -s" && strings.Contains(stdin, "uname -s"):
			probeSeen = true
		case call.Command == "sh -s" && strings.Contains(stdin, "curl -fsSL"):
			downloadSeen = true
			require.Contains(t, stdin, "https://github.com/stevenzxs/frp-store/releases/download/v0.2.0/frp-panel-linux-amd64")
			require.Contains(t, stdin, "--connect-timeout 10")
			require.Contains(t, stdin, "--max-time 180")
			require.Contains(t, stdin, "wget")
			require.NotContains(t, stdin, stored.Secret)
		case strings.Contains(stdin, "frp-panel install agent --env-file"):
			installSeen = true
			require.Equal(t, "sudo -S -p '' sh -s", call.Command)
			require.True(t, strings.HasPrefix(stdin, password+"\n"))
			script := strings.TrimPrefix(stdin, password+"\n")
			require.Contains(t, script, "chmod 755")
			require.Contains(t, script, "mv -f \"$TMP_BIN\" \"$TARGET_BIN\"")
			require.Contains(t, script, "/etc/frpp-v02/agent.env")
			require.Contains(t, script, "chmod 600 \"$ENV_FILE\"")
			require.Contains(t, script, "AGENT_ID="+agentID)
			require.Contains(t, script, "AGENT_SECRET="+stored.Secret)
			require.Contains(t, script, "AGENT_API_URL=https://frp.example.com")
			require.Contains(t, script, "/usr/local/bin/frp-panel install agent --env-file /etc/frpp-v02/agent.env")
			require.NotContains(t, script, "--api ")
		case strings.Contains(stdin, "frp-panel start agent"):
			startSeen = true
			require.Equal(t, "sudo -S -p '' sh -s", call.Command)
			require.True(t, strings.HasPrefix(stdin, password+"\n"))
			script := strings.TrimPrefix(stdin, password+"\n")
			require.Contains(t, script, "/usr/local/bin/frp-panel start agent")
			require.Contains(t, script, "systemctl is-active frpp-agent-v02")
		}
	}
	require.True(t, probeSeen && downloadSeen && installSeen && startSeen)

	// 任务内存结构不含密码与 Agent Secret。
	snapshot, ok := nodeInstallTasks.get(taskID)
	require.True(t, ok)
	snapshotJSON, err := json.Marshal(snapshot)
	require.NoError(t, err)
	require.NotContains(t, string(snapshotJSON), password)
	require.NotContains(t, string(snapshotJSON), stored.Secret)
	require.Contains(t, string(snapshotJSON), gatewayID)
}

func TestInstallAdminNodeRollbackBeforeInstall(t *testing.T) {
	cases := []struct {
		name          string
		connectErr    error
		probeOutput   string
		downloadOut   string
		downloadErr   error
		failedStep    string
		wantDetail    string
		expectCleanup bool
	}{
		{
			name:       "connect auth failure",
			connectErr: errors.New("SSH 认证失败（用户名或密码错误，或服务器不允许密码登录）"),
			failedStep: "connect",
			wantDetail: "SSH 认证失败",
		},
		{
			name:        "probe unsupported os",
			probeOutput: "FRPP_OS:Darwin\nFRPP_ARCH:x86_64\n",
			failedStep:  "probe",
			wantDetail:  "仅支持 Linux 节点",
		},
		{
			name:        "probe unsupported arch",
			probeOutput: "FRPP_OS:Linux\nFRPP_ARCH:sparc64\n",
			failedStep:  "probe",
			wantDetail:  "不支持的节点架构",
		},
		{
			name:          "download failure",
			probeOutput:   "FRPP_OS:Linux\nFRPP_ARCH:x86_64\n",
			downloadOut:   "FRPP_ERROR:使用 curl 下载 Agent 二进制失败\n",
			downloadErr:   errors.New("Process exited with status 1"),
			failedStep:    "download",
			wantDetail:    "使用 curl 下载 Agent 二进制失败",
			expectCleanup: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			env := newInstallTestEnv(t, nil)
			password := "RollbackPass!"
			originalConnector := adminInstallSSHConnector
			t.Cleanup(func() { adminInstallSSHConnector = originalConnector })
			runner := &installFakeRunner{}
			adminInstallSSHConnector = func(_ context.Context, target sshTarget, _ time.Duration) (remoteCommandRunner, error) {
				if target.Host != "203.0.113.10" || target.Password != password {
					return nil, errors.New("unexpected ssh target")
				}
				if tc.connectErr != nil {
					return nil, tc.connectErr
				}
				return runner, nil
			}
			runner.handle = func(call installFakeCall) (string, error) {
				stdin := string(call.Stdin)
				switch {
				case call.Command == "sh -s" && strings.Contains(stdin, "uname -s"):
					if tc.probeOutput != "" {
						return tc.probeOutput, nil
					}
					return "FRPP_OS:Linux\nFRPP_ARCH:x86_64\n", nil
				case call.Command == "sh -s" && strings.Contains(stdin, "curl -fsSL"):
					if tc.downloadErr != nil {
						return tc.downloadOut, tc.downloadErr
					}
					return "FRPP_DOWNLOAD_OK\n", nil
				case call.Command == cleanupTempBinaryCommand:
					return "", nil
				default:
					return "", fmt.Errorf("unexpected remote command: %s", call.Command)
				}
			}
			payload := installBodyWithPassword(password)
			payload["binarySource"] = "github"
			httpCode, body, raw := env.post(t, env.tokens[1], "/api/v2/admin/nodes/install", payloadForInstall(payload), nil, "")
			requireInstallSuccess(t, httpCode, body)
			taskID := body["taskId"].(string)
			agentID := body["node"].(map[string]any)["id"].(string)
			require.NotContains(t, raw, password)

			finalBody, finalRaw := waitInstallTerminal(t, env, env.tokens[1], taskID, 5*time.Second)
			require.Equal(t, installStateFailed, finalBody["state"], fmt.Sprint(finalBody))
			failedStep := findInstallStep(t, finalBody, tc.failedStep)
			require.Equal(t, installStepFailed, failedStep["status"])
			require.Contains(t, failedStep["detail"], tc.wantDetail)
			// 失败步骤之后的步骤保持 pending。
			stepIndex := -1
			expectedKeys := []string{"connect", "probe", "download", "install", "start", "wait_online"}
			for i, key := range expectedKeys {
				if key == tc.failedStep {
					stepIndex = i
				}
				if i > stepIndex && stepIndex >= 0 {
					step := findInstallStep(t, finalBody, key)
					require.Equal(t, installStepPending, step["status"], "step %s should stay pending: %v", key, finalBody)
				}
			}
			message := finalBody["message"].(string)
			require.Contains(t, message, "已回滚删除新创建的 Agent 节点记录及默认网关")
			require.Nil(t, finalBody["node"], "回滚后节点记录应已删除")
			var count int64
			require.NoError(t, env.db.Model(&models.Agent{}).Where("agent_id = ?", agentID).Count(&count).Error)
			require.Zero(t, count)
			var gatewayCount int64
			require.NoError(t, env.db.Model(&models.FRPServer{}).Where("agent_id = ?", agentID).Count(&gatewayCount).Error)
			require.Zero(t, gatewayCount, "早期失败回滚应同时删除默认网关")
			require.NotContains(t, finalRaw, password)
			if tc.expectCleanup {
				cleanupSeen := false
				for _, call := range runner.Calls() {
					if call.Command == cleanupTempBinaryCommand {
						cleanupSeen = true
					}
					require.NotContains(t, call.Command, password)
				}
				require.True(t, cleanupSeen, "失败后应清理 /tmp/frp-panel.new")
			}
		})
	}
}

func TestInstallAdminNodeKeepsAgentAfterInstallAndStartFailure(t *testing.T) {
	cases := []struct {
		name        string
		failOn      string
		wantDetail  string
		wantMessage string
	}{
		{
			name:        "sudo failure during install",
			failOn:      "install",
			wantDetail:  "sudo 提权失败",
			wantMessage: "已保留 Agent 记录",
		},
		{
			name:        "start failure",
			failOn:      "start",
			wantDetail:  "启动服务失败",
			wantMessage: "systemd 服务 frpp-agent-v02 日志",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			env := newInstallTestEnv(t, nil)
			password := "KeepAgentPass!"
			originalConnector := adminInstallSSHConnector
			t.Cleanup(func() { adminInstallSSHConnector = originalConnector })
			runner := &installFakeRunner{}
			adminInstallSSHConnector = func(context.Context, sshTarget, time.Duration) (remoteCommandRunner, error) {
				return runner, nil
			}
			runner.handle = func(call installFakeCall) (string, error) {
				stdin := string(call.Stdin)
				switch {
				case call.Command == "sh -s" && strings.Contains(stdin, "uname -s"):
					return "FRPP_OS:Linux\nFRPP_ARCH:x86_64\n", nil
				case call.Command == "sh -s" && strings.Contains(stdin, "curl -fsSL"):
					return "FRPP_DOWNLOAD_OK\n", nil
				case strings.Contains(stdin, "frp-panel install agent --env-file"):
					if tc.failOn == "install" {
						return "sudo: 1 incorrect password attempt\n", errors.New("Process exited with status 1")
					}
					return "FRPP_INSTALL_OK\n", nil
				case strings.Contains(stdin, "frp-panel start agent"):
					if tc.failOn == "start" {
						return "Failed to start frpp-agent-v02.service\n", errors.New("Process exited with status 1")
					}
					return "FRPP_START_OK\n", nil
				case call.Command == cleanupTempBinaryCommand:
					return "", nil
				default:
					return "", fmt.Errorf("unexpected remote command: %s", call.Command)
				}
			}
			payload := installBodyWithPassword(password)
			payload["binarySource"] = "github"
			httpCode, body, raw := env.post(t, env.tokens[1], "/api/v2/admin/nodes/install", payloadForInstall(payload), nil, "")
			requireInstallSuccess(t, httpCode, body)
			taskID := body["taskId"].(string)
			agentID := body["node"].(map[string]any)["id"].(string)
			require.NotContains(t, raw, password)

			finalBody, finalRaw := waitInstallTerminal(t, env, env.tokens[1], taskID, 5*time.Second)
			require.Equal(t, installStateFailed, finalBody["state"], fmt.Sprint(finalBody))
			failedStep := findInstallStep(t, finalBody, tc.failOn)
			require.Equal(t, installStepFailed, failedStep["status"])
			require.Contains(t, failedStep["detail"], tc.wantDetail)
			if tc.failOn == "install" {
				require.Equal(t, installStepPending, findInstallStep(t, finalBody, "start")["status"])
				require.Equal(t, installStepPending, findInstallStep(t, finalBody, "wait_online")["status"])
			} else {
				require.Equal(t, installStepSuccess, findInstallStep(t, finalBody, "install")["status"])
				require.Equal(t, installStepPending, findInstallStep(t, finalBody, "wait_online")["status"])
			}
			message := finalBody["message"].(string)
			require.Contains(t, message, tc.wantMessage)
			require.Contains(t, message, "默认网关已保留")
			var stored models.Agent
			require.NoError(t, env.db.Where("agent_id = ?", agentID).First(&stored).Error, "安装/启动阶段失败应保留 Agent 记录")
			var gatewayCount int64
			require.NoError(t, env.db.Model(&models.FRPServer{}).Where("agent_id = ?", agentID).Count(&gatewayCount).Error)
			require.EqualValues(t, 1, gatewayCount, "安装/启动阶段失败应保留默认网关")
			require.NotNil(t, finalBody["node"], "节点记录保留后 status 应返回节点最新状态")
			require.Equal(t, "offline", finalBody["node"].(map[string]any)["status"])
			require.NotNil(t, finalBody["node"].(map[string]any)["gateway"])
			require.NotContains(t, finalRaw, password)
			require.NotContains(t, finalRaw, stored.Secret)
			if tc.failOn == "install" {
				cleanupSeen := false
				for _, call := range runner.Calls() {
					if call.Command == cleanupTempBinaryCommand {
						cleanupSeen = true
					}
				}
				require.True(t, cleanupSeen)
			}
		})
	}
}

func TestInstallAdminNodeWaitOnlineTimeout(t *testing.T) {
	env := newInstallTestEnv(t, func(cfg *conf.Config) {
		cfg.Node.InstallWaitOnlineSeconds = 1
	})
	originalPoll := adminInstallOnlinePollInterval
	adminInstallOnlinePollInterval = 10 * time.Millisecond
	t.Cleanup(func() { adminInstallOnlinePollInterval = originalPoll })

	password := "TimeoutPass!"
	runner := &installFakeRunner{}
	runner.handle = func(call installFakeCall) (string, error) {
		stdin := string(call.Stdin)
		switch {
		case call.Command == "sh -s" && strings.Contains(stdin, "uname -s"):
			return "FRPP_OS:Linux\nFRPP_ARCH:x86_64\n", nil
		case call.Command == "sh -s" && strings.Contains(stdin, "curl -fsSL"):
			return "FRPP_DOWNLOAD_OK\n", nil
		case strings.Contains(stdin, "frp-panel install agent --env-file"):
			return "FRPP_INSTALL_OK\n", nil
		case strings.Contains(stdin, "frp-panel start agent"):
			return "FRPP_START_OK\n", nil
		case call.Command == cleanupTempBinaryCommand:
			return "", nil
		default:
			return "", fmt.Errorf("unexpected remote command: %s", call.Command)
		}
	}
	originalConnector := adminInstallSSHConnector
	t.Cleanup(func() { adminInstallSSHConnector = originalConnector })
	adminInstallSSHConnector = func(context.Context, sshTarget, time.Duration) (remoteCommandRunner, error) {
		return runner, nil
	}

	payload := installBodyWithPassword(password)
	payload["binarySource"] = "github"
	httpCode, body, _ := env.post(t, env.tokens[1], "/api/v2/admin/nodes/install", payloadForInstall(payload), nil, "")
	requireInstallSuccess(t, httpCode, body)
	taskID := body["taskId"].(string)
	agentID := body["node"].(map[string]any)["id"].(string)

	finalBody, finalRaw := waitInstallTerminal(t, env, env.tokens[1], taskID, 5*time.Second)
	require.Equal(t, installStateFailed, finalBody["state"], fmt.Sprint(finalBody))
	waitStep := findInstallStep(t, finalBody, "wait_online")
	require.Equal(t, installStepFailed, waitStep["status"])
	require.Contains(t, waitStep["detail"], "等待节点上线超时（1 秒）")
	message := finalBody["message"].(string)
	require.Contains(t, message, "等待上线超时")
	require.Contains(t, message, "Master 对外地址")
	require.Contains(t, message, "https://frp.example.com")
	require.Contains(t, message, "journalctl -u frpp-agent-v02")
	require.Contains(t, message, "默认网关已保留")
	// 安装/启动成功、只等待超时：保留 Agent 记录并显示离线。
	require.Equal(t, installStepSuccess, findInstallStep(t, finalBody, "install")["status"])
	require.Equal(t, installStepSuccess, findInstallStep(t, finalBody, "start")["status"])
	require.NotNil(t, finalBody["node"])
	require.Equal(t, agentID, finalBody["node"].(map[string]any)["id"])
	require.Equal(t, "offline", finalBody["node"].(map[string]any)["status"])
	require.NotNil(t, finalBody["node"].(map[string]any)["gateway"])
	var stored models.Agent
	require.NoError(t, env.db.Where("agent_id = ?", agentID).First(&stored).Error)
	var gatewayCount int64
	require.NoError(t, env.db.Model(&models.FRPServer{}).Where("agent_id = ?", agentID).Count(&gatewayCount).Error)
	require.EqualValues(t, 1, gatewayCount, "等待超时应保留默认网关")
	require.NotContains(t, finalRaw, password)
	require.NotContains(t, finalRaw, stored.Secret)
}

func TestInstallAdminNodeAutoFallbackAndAPIURLDerivation(t *testing.T) {
	t.Run("auto falls back to master push and derives URL from forwarded headers", func(t *testing.T) {
		env := newInstallTestEnv(t, func(cfg *conf.Config) {
			cfg.Node.InstallWaitOnlineSeconds = 2
		})
		originalPoll := adminInstallOnlinePollInterval
		adminInstallOnlinePollInterval = 10 * time.Millisecond
		t.Cleanup(func() { adminInstallOnlinePollInterval = originalPoll })
		originalConnector := adminInstallSSHConnector
		t.Cleanup(func() { adminInstallSSHConnector = originalConnector })
		originalOS, originalArch := adminInstallRuntimeOS, adminInstallRuntimeArch
		originalExec := adminInstallSelfExecutable
		t.Cleanup(func() {
			adminInstallRuntimeOS, adminInstallRuntimeArch = originalOS, originalArch
			adminInstallSelfExecutable = originalExec
		})
		adminInstallRuntimeOS = "linux"
		adminInstallRuntimeArch = "amd64"
		executable := filepath.Join(t.TempDir(), "frp-panel-linux-amd64")
		executableBytes := []byte("master-binary-payload")
		require.NoError(t, os.WriteFile(executable, executableBytes, 0o755))
		adminInstallSelfExecutable = func() (string, error) { return executable, nil }

		runner := &installFakeRunner{}
		agentIDFromInstall := ""
		var uploaded []byte
		runner.handle = func(call installFakeCall) (string, error) {
			stdin := string(call.Stdin)
			switch {
			case call.Command == "sh -s" && strings.Contains(stdin, "uname -s"):
				return "FRPP_OS:Linux\nFRPP_ARCH:x86_64\n", nil
			case call.Command == "sh -s" && strings.Contains(stdin, "curl -fsSL"):
				return "FRPP_ERROR:使用 curl 下载 Agent 二进制失败\n", errors.New("Process exited with status 1")
			case strings.HasPrefix(call.Command, "rm -f /tmp/frp-panel.new && cat >"):
				uploaded = append([]byte(nil), call.Stdin...)
				return "FRPP_UPLOAD_OK", nil
			case strings.Contains(stdin, "frp-panel install agent --env-file"):
				agentIDFromInstall = extractScriptEnv(stdin, "AGENT_ID")
				return "FRPP_INSTALL_OK\n", nil
			case strings.Contains(stdin, "frp-panel start agent"):
				if agentIDFromInstall == "" {
					return "", errors.New("missing agent id in install script")
				}
				if err := env.db.Model(&models.Agent{}).Where("agent_id = ?", agentIDFromInstall).UpdateColumn("last_seen_at", time.Now()).Error; err != nil {
					return "", err
				}
				return "FRPP_START_OK\n", nil
			case call.Command == cleanupTempBinaryCommand:
				return "", nil
			default:
				return "", fmt.Errorf("unexpected remote command: %s", call.Command)
			}
		}
		adminInstallSSHConnector = func(context.Context, sshTarget, time.Duration) (remoteCommandRunner, error) {
			return runner, nil
		}

		payload := installBodyWithPassword("FallbackPass!")
		payload["binarySource"] = "auto"
		delete(payload, "apiUrl")
		httpCode, body, _ := env.post(t, env.tokens[1], "/api/v2/admin/nodes/install", payloadForInstall(payload),
			map[string]string{"X-Forwarded-Proto": "https", "X-Forwarded-Host": "frp.example.com, proxy.internal"}, "")
		requireInstallSuccess(t, httpCode, body)
		taskID := body["taskId"].(string)
		finalBody, _ := waitInstallTerminal(t, env, env.tokens[1], taskID, 5*time.Second)
		require.Equal(t, installStateSuccess, finalBody["state"], fmt.Sprint(finalBody))
		downloadDetail := findInstallStep(t, finalBody, "download")["detail"].(string)
		require.Contains(t, downloadDetail, "Master 自身可执行文件推送")
		require.Contains(t, downloadDetail, "GitHub 下载失败后自动回退")
		installDetail := findInstallStep(t, finalBody, "install")["detail"].(string)
		require.Contains(t, installDetail, "AGENT_API_URL=https://frp.example.com")
		require.Equal(t, executableBytes, uploaded)
		// 上线通过 LastSeenAt ≤ 90s 判定。
		require.Contains(t, findInstallStep(t, finalBody, "wait_online")["detail"], "节点已上线")

		var installScript string
		for _, call := range runner.Calls() {
			if strings.Contains(string(call.Stdin), "frp-panel install agent --env-file") {
				installScript = string(call.Stdin)
			}
		}
		require.Contains(t, installScript, "AGENT_API_URL=https://frp.example.com")
		require.Contains(t, installScript, "AGENT_SECRET=")
	})

	t.Run("MASTER_PUBLIC_API_URL is used when request api_url is empty and api_url overrides config", func(t *testing.T) {
		env := newInstallTestEnv(t, func(cfg *conf.Config) {
			cfg.Master.PublicAPIURL = "http://public.example.com:9881"
			cfg.Node.InstallWaitOnlineSeconds = 2
		})
		originalPoll := adminInstallOnlinePollInterval
		adminInstallOnlinePollInterval = 10 * time.Millisecond
		t.Cleanup(func() { adminInstallOnlinePollInterval = originalPoll })
		originalConnector := adminInstallSSHConnector
		t.Cleanup(func() { adminInstallSSHConnector = originalConnector })
		runner := &installFakeRunner{}
		agentIDFromInstall := ""
		runner.handle = func(call installFakeCall) (string, error) {
			stdin := string(call.Stdin)
			switch {
			case call.Command == "sh -s" && strings.Contains(stdin, "uname -s"):
				return "FRPP_OS:Linux\nFRPP_ARCH:x86_64\n", nil
			case call.Command == "sh -s" && strings.Contains(stdin, "curl -fsSL"):
				return "FRPP_DOWNLOAD_OK\n", nil
			case strings.Contains(stdin, "frp-panel install agent --env-file"):
				agentIDFromInstall = extractScriptEnv(stdin, "AGENT_ID")
				return "FRPP_INSTALL_OK\n", nil
			case strings.Contains(stdin, "frp-panel start agent"):
				if agentIDFromInstall == "" {
					return "", errors.New("missing agent id in install script")
				}
				env.instance.GetControlConnections().Publish(defs.NewConnector(agentIDFromInstall, "install-session", nil))
				return "FRPP_START_OK\n", nil
			case call.Command == cleanupTempBinaryCommand:
				return "", nil
			default:
				return "", fmt.Errorf("unexpected remote command: %s", call.Command)
			}
		}
		adminInstallSSHConnector = func(context.Context, sshTarget, time.Duration) (remoteCommandRunner, error) {
			return runner, nil
		}

		payload := installBodyWithPassword("ConfigPass!")
		payload["binarySource"] = "github"
		delete(payload, "apiUrl")
		httpCode, body, _ := env.post(t, env.tokens[1], "/api/v2/admin/nodes/install", payloadForInstall(payload), nil, "edge.example.com:9881")
		requireInstallSuccess(t, httpCode, body)
		taskID := body["taskId"].(string)
		finalBody, _ := waitInstallTerminal(t, env, env.tokens[1], taskID, 5*time.Second)
		require.Equal(t, installStateSuccess, finalBody["state"], fmt.Sprint(finalBody))
		require.Contains(t, findInstallStep(t, finalBody, "install")["detail"], "AGENT_API_URL=http://public.example.com:9881")

		// 请求 api_url 优先级最高。
		payload = installBodyWithPassword("ConfigPass2!")
		payload["binarySource"] = "github"
		payload["apiUrl"] = "http://request.example.com:9881"
		httpCode, body, _ = env.post(t, env.tokens[1], "/api/v2/admin/nodes/install", payloadForInstall(payload), nil, "edge.example.com:9881")
		requireInstallSuccess(t, httpCode, body)
		taskID = body["taskId"].(string)
		finalBody, _ = waitInstallTerminal(t, env, env.tokens[1], taskID, 5*time.Second)
		require.Equal(t, installStateSuccess, finalBody["state"], fmt.Sprint(finalBody))
		require.Contains(t, findInstallStep(t, finalBody, "install")["detail"], "AGENT_API_URL=http://request.example.com:9881")
	})

	t.Run("loopback derived address records warning", func(t *testing.T) {
		env := newInstallTestEnv(t, func(cfg *conf.Config) {
			cfg.Node.InstallWaitOnlineSeconds = 2
		})
		originalPoll := adminInstallOnlinePollInterval
		adminInstallOnlinePollInterval = 10 * time.Millisecond
		t.Cleanup(func() { adminInstallOnlinePollInterval = originalPoll })
		originalConnector := adminInstallSSHConnector
		t.Cleanup(func() { adminInstallSSHConnector = originalConnector })
		runner := &installFakeRunner{}
		agentIDFromInstall := ""
		runner.handle = func(call installFakeCall) (string, error) {
			stdin := string(call.Stdin)
			switch {
			case call.Command == "sh -s" && strings.Contains(stdin, "uname -s"):
				return "FRPP_OS:Linux\nFRPP_ARCH:x86_64\n", nil
			case call.Command == "sh -s" && strings.Contains(stdin, "curl -fsSL"):
				return "FRPP_DOWNLOAD_OK\n", nil
			case strings.Contains(stdin, "frp-panel install agent --env-file"):
				agentIDFromInstall = extractScriptEnv(stdin, "AGENT_ID")
				return "FRPP_INSTALL_OK\n", nil
			case strings.Contains(stdin, "frp-panel start agent"):
				if agentIDFromInstall == "" {
					return "", errors.New("missing agent id in install script")
				}
				env.instance.GetControlConnections().Publish(defs.NewConnector(agentIDFromInstall, "install-session", nil))
				return "FRPP_START_OK\n", nil
			case call.Command == cleanupTempBinaryCommand:
				return "", nil
			default:
				return "", fmt.Errorf("unexpected remote command: %s", call.Command)
			}
		}
		adminInstallSSHConnector = func(context.Context, sshTarget, time.Duration) (remoteCommandRunner, error) {
			return runner, nil
		}
		payload := installBodyWithPassword("LoopbackPass!")
		payload["binarySource"] = "github"
		delete(payload, "apiUrl")
		httpCode, body, _ := env.post(t, env.tokens[1], "/api/v2/admin/nodes/install", payloadForInstall(payload), nil, "127.0.0.1:9881")
		requireInstallSuccess(t, httpCode, body)
		taskID := body["taskId"].(string)
		finalBody, _ := waitInstallTerminal(t, env, env.tokens[1], taskID, 5*time.Second)
		require.Equal(t, installStateSuccess, finalBody["state"], fmt.Sprint(finalBody))
		require.Contains(t, findInstallStep(t, finalBody, "install")["detail"], "AGENT_API_URL=http://127.0.0.1:9881")
		require.Contains(t, findInstallStep(t, finalBody, "install")["detail"], "本机回环地址")
	})
}

func TestInstallAdminNodeRootUserSkipsSudoAndMasterRejectsPlatformMismatch(t *testing.T) {
	t.Run("root user runs scripts without sudo", func(t *testing.T) {
		env := newInstallTestEnv(t, func(cfg *conf.Config) {
			cfg.Node.InstallWaitOnlineSeconds = 2
		})
		originalPoll := adminInstallOnlinePollInterval
		adminInstallOnlinePollInterval = 10 * time.Millisecond
		t.Cleanup(func() { adminInstallOnlinePollInterval = originalPoll })
		originalConnector := adminInstallSSHConnector
		t.Cleanup(func() { adminInstallSSHConnector = originalConnector })
		runner := &installFakeRunner{}
		agentIDFromInstall := ""
		runner.handle = func(call installFakeCall) (string, error) {
			stdin := string(call.Stdin)
			switch {
			case call.Command == "sh -s" && strings.Contains(stdin, "uname -s"):
				return "FRPP_OS:Linux\nFRPP_ARCH:x86_64\n", nil
			case call.Command == "sh -s" && strings.Contains(stdin, "curl -fsSL"):
				return "FRPP_DOWNLOAD_OK\n", nil
			case strings.Contains(stdin, "frp-panel install agent --env-file"):
				agentIDFromInstall = extractScriptEnv(stdin, "AGENT_ID")
				if call.Command != "sh -s" {
					return "", fmt.Errorf("root user should not require sudo: %s", call.Command)
				}
				return "FRPP_INSTALL_OK\n", nil
			case strings.Contains(stdin, "frp-panel start agent"):
				if call.Command != "sh -s" {
					return "", fmt.Errorf("root user should not require sudo: %s", call.Command)
				}
				if agentIDFromInstall == "" {
					return "", errors.New("missing agent id in install script")
				}
				env.instance.GetControlConnections().Publish(defs.NewConnector(agentIDFromInstall, "install-session", nil))
				return "FRPP_START_OK\n", nil
			case call.Command == cleanupTempBinaryCommand:
				return "", nil
			default:
				return "", fmt.Errorf("unexpected remote command: %s", call.Command)
			}
		}
		adminInstallSSHConnector = func(context.Context, sshTarget, time.Duration) (remoteCommandRunner, error) {
			return runner, nil
		}
		payload := installBodyWithPassword("RootPass!")
		payload["sshUser"] = "root"
		payload["binarySource"] = "github"
		httpCode, body, _ := env.post(t, env.tokens[1], "/api/v2/admin/nodes/install", payloadForInstall(payload), nil, "")
		requireInstallSuccess(t, httpCode, body)
		taskID := body["taskId"].(string)
		finalBody, _ := waitInstallTerminal(t, env, env.tokens[1], taskID, 5*time.Second)
		require.Equal(t, installStateSuccess, finalBody["state"], fmt.Sprint(finalBody))
		for _, call := range runner.Calls() {
			if strings.Contains(string(call.Stdin), "frp-panel install agent --env-file") ||
				strings.Contains(string(call.Stdin), "frp-panel start agent") {
				require.Equal(t, "sh -s", call.Command)
				require.NotContains(t, string(call.Stdin), "RootPass!")
			}
		}
	})

	t.Run("master source rejects platform or arch mismatch", func(t *testing.T) {
		env := newInstallTestEnv(t, nil)
		originalPoll := adminInstallOnlinePollInterval
		adminInstallOnlinePollInterval = 10 * time.Millisecond
		t.Cleanup(func() { adminInstallOnlinePollInterval = originalPoll })
		originalConnector := adminInstallSSHConnector
		t.Cleanup(func() { adminInstallSSHConnector = originalConnector })
		originalOS, originalArch := adminInstallRuntimeOS, adminInstallRuntimeArch
		t.Cleanup(func() { adminInstallRuntimeOS, adminInstallRuntimeArch = originalOS, originalArch })
		adminInstallRuntimeOS, adminInstallRuntimeArch = "windows", "amd64"
		runner := &installFakeRunner{}
		runner.handle = func(call installFakeCall) (string, error) {
			stdin := string(call.Stdin)
			if call.Command == "sh -s" && strings.Contains(stdin, "uname -s") {
				return "FRPP_OS:Linux\nFRPP_ARCH:x86_64\n", nil
			}
			return "", fmt.Errorf("unexpected remote command: %s", call.Command)
		}
		adminInstallSSHConnector = func(context.Context, sshTarget, time.Duration) (remoteCommandRunner, error) {
			return runner, nil
		}
		payload := installBodyWithPassword("MasterFailPass!")
		payload["binarySource"] = "master"
		httpCode, body, _ := env.post(t, env.tokens[1], "/api/v2/admin/nodes/install", payloadForInstall(payload), nil, "")
		requireInstallSuccess(t, httpCode, body)
		taskID := body["taskId"].(string)
		agentID := body["node"].(map[string]any)["id"].(string)
		finalBody, _ := waitInstallTerminal(t, env, env.tokens[1], taskID, 5*time.Second)
		require.Equal(t, installStateFailed, finalBody["state"], fmt.Sprint(finalBody))
		downloadStep := findInstallStep(t, finalBody, "download")
		require.Equal(t, installStepFailed, downloadStep["status"])
		require.Contains(t, downloadStep["detail"], "Master 仅支持在 Linux 上向节点推送自身二进制")
		var count int64
		require.NoError(t, env.db.Model(&models.Agent{}).Where("agent_id = ?", agentID).Count(&count).Error)
		require.Zero(t, count, "取二进制失败应回滚删除 Agent")
	})
}
