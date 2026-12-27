package admin_test

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"

	adminHandler "github.com/VaalaCat/frp-panel/biz/master/admin"
	"github.com/VaalaCat/frp-panel/conf"
	"github.com/VaalaCat/frp-panel/defs"
	"github.com/VaalaCat/frp-panel/models"
	"github.com/VaalaCat/frp-panel/pb"
	"github.com/stretchr/testify/require"
)

func setupAdminDownloadsEnv(t *testing.T, probe func(context.Context, string, string) string) *adminTestEnv {
	t.Helper()
	env := newAdminTestEnv(t)
	cfg := env.instance.GetConfig()
	cfg.App.ReleaseProbe = true
	cfg.App.ReleaseRepo = "stevenzxs/frp-store"
	cfg.App.DockerImage = "ghcr.io/stevenzxs/frp-store"
	cfg.App.GithubProxyUrl = "https://ghfast.top/"
	env.instance.SetConfig(cfg)
	originalProbe := adminHandler.AdminReleaseProbe
	t.Cleanup(func() { adminHandler.AdminReleaseProbe = originalProbe })
	if probe != nil {
		adminHandler.AdminReleaseProbe = probe
	}
	return env
}

func TestAdminDownloadsAPI(t *testing.T) {
	var probedRepo, probedTag string
	env := setupAdminDownloadsEnv(t, func(_ context.Context, repo, tag string) string {
		probedRepo, probedTag = repo, tag
		switch tag {
		case "latest":
			return "published"
		case "v0.2.0":
			return "unpublished"
		default:
			return "unexpected-status"
		}
	})
	adminToken := env.token(1)

	// 普通用户与未授权角色访问 403。
	httpCode, body := env.postJSON(t, env.token(3), "/api/v2/admin/downloads/get", "{}")
	requireJSONStatus(t, httpCode, body, http.StatusForbidden, pb.RespCode_RESP_CODE_FORBIDDEN)
	httpCode, body = env.postJSON(t, env.token(2), "/api/v2/admin/downloads/get", "{}")
	requireJSONStatus(t, httpCode, body, http.StatusForbidden, pb.RespCode_RESP_CODE_FORBIDDEN)

	// 默认 tag 来自当前 RuntimeConfig / 构建默认值 alpha，并生成 18 行完整资产。
	httpCode, body = env.postJSON(t, adminToken, "/api/v2/admin/downloads/get", "{}")
	requireJSONSuccess(t, httpCode, body)
	require.Equal(t, "stevenzxs/frp-store", body["repo"])
	require.Equal(t, "alpha", body["releaseTag"])
	require.Equal(t, "alpha", body["defaultReleaseTag"])
	require.Equal(t, "ghcr.io/stevenzxs/frp-store:alpha", body["dockerImage"])
	require.Equal(t, "https://ghfast.top/", body["githubProxyUrl"])
	require.Equal(t, "unknown", body["releaseStatus"])
	require.Equal(t, "stevenzxs/frp-store", probedRepo)
	require.Equal(t, "alpha", probedTag)
	require.Equal(t, conf.GetVersion().GitVersion, body["gitVersion"])
	require.Equal(t, conf.GetVersion().BuildDate, body["buildDate"])

	rows := body["rows"].([]any)
	require.Len(t, rows, 18)
	componentCounts := map[string]int{}
	osSet := map[string]bool{}
	archSet := map[string]bool{}
	for _, rawRow := range rows {
		row := rawRow.(map[string]any)
		componentCounts[row["component"].(string)]++
		osSet[row["os"].(string)] = true
		archSet[row["arch"].(string)] = true
		require.Equal(t, "alpha", row["version"])
		require.Equal(t, "unknown", row["availability"])
		require.Equal(t, "https://github.com/stevenzxs/frp-store/releases/download/alpha/"+row["fileName"].(string), row["downloadUrl"])
		require.Contains(t, row["fileName"].(string), "-"+row["os"].(string)+"-"+row["arch"].(string))
		require.NotContains(t, row["fileName"].(string), "macos")
		if row["os"] == "windows" {
			require.True(t, strings.HasSuffix(row["fileName"].(string), ".exe"))
		} else {
			require.False(t, strings.HasSuffix(row["fileName"].(string), ".exe"))
		}
		switch row["component"] {
		case "master":
			require.True(t, strings.HasPrefix(row["fileName"].(string), "frp-panel-"))
			require.Equal(t, "ghcr.io/stevenzxs/frp-store:alpha", row["dockerImage"])
			require.Contains(t, row["dockerCommand"], "docker run -d --name frp-store")
			require.Contains(t, row["dockerCommand"], "-p 9881:9881 -p 9882:9882")
			require.True(t, strings.HasSuffix(row["dockerCommand"].(string), "ghcr.io/stevenzxs/frp-store:alpha master"))
			require.Contains(t, row["note"], "master 与 agent 共用 frp-panel 全量二进制")
		case "agent":
			require.True(t, strings.HasPrefix(row["fileName"].(string), "frp-panel-"))
			require.Equal(t, "ghcr.io/stevenzxs/frp-store:alpha", row["dockerImage"])
			require.Contains(t, row["dockerCommand"], "docker run -d --name frp-store-agent")
			require.Contains(t, row["dockerCommand"], "--api-url http://<MASTER>:9881")
			require.Contains(t, row["note"], "master 与 agent 共用 frp-panel 全量二进制")
		case "client":
			require.True(t, strings.HasPrefix(row["fileName"].(string), "frp-panel-client-"))
			require.Empty(t, row["dockerImage"])
			require.Empty(t, row["dockerCommand"])
			require.Contains(t, row["note"], "仅 Agent 裁剪版 frp-panel-client")
		default:
			t.Fatalf("unexpected component %v", row["component"])
		}
	}
	require.Equal(t, map[string]int{"master": 6, "agent": 6, "client": 6}, componentCounts)
	require.Equal(t, map[string]bool{"linux": true, "windows": true, "darwin": true}, osSet)
	require.Equal(t, map[string]bool{"amd64": true, "arm64": true}, archSet)

	// tag=latest 使用 releases/latest/download 链接与 published/available 映射。
	httpCode, body = env.postJSON(t, adminToken, "/api/v2/admin/downloads/get", `{"releaseTag":"latest"}`)
	requireJSONSuccess(t, httpCode, body)
	require.Equal(t, "latest", body["releaseTag"])
	require.Equal(t, "alpha", body["defaultReleaseTag"])
	require.Equal(t, "published", body["releaseStatus"])
	require.Equal(t, "latest", probedTag)
	require.Equal(t, "ghcr.io/stevenzxs/frp-store:latest", body["dockerImage"])
	rows = body["rows"].([]any)
	require.Len(t, rows, 18)
	firstRow := rows[0].(map[string]any)
	require.Equal(t, "available", firstRow["availability"])
	require.Equal(t, "https://github.com/stevenzxs/frp-store/releases/latest/download/"+firstRow["fileName"].(string), firstRow["downloadUrl"])
	require.Equal(t, "latest", firstRow["version"])

	// 普通 tag 映射 unpublished 与特殊字符路径转义。
	httpCode, body = env.postJSON(t, adminToken, "/api/v2/admin/downloads/get", `{"releaseTag":"v0.2.0"}`)
	requireJSONSuccess(t, httpCode, body)
	require.Equal(t, "unpublished", body["releaseStatus"])
	firstRow = body["rows"].([]any)[0].(map[string]any)
	require.Equal(t, "unpublished", firstRow["availability"])
	require.Equal(t, "https://github.com/stevenzxs/frp-store/releases/download/v0.2.0/"+firstRow["fileName"].(string), firstRow["downloadUrl"])

	// 未知探测结果规范化为 unknown。
	httpCode, body = env.postJSON(t, adminToken, "/api/v2/admin/downloads/get", `{"releaseTag":"beta"}`)
	requireJSONSuccess(t, httpCode, body)
	require.Equal(t, "unknown", body["releaseStatus"])
	require.Equal(t, "unknown", body["rows"].([]any)[0].(map[string]any)["availability"])

	// 非法 tag 被拒绝。
	httpCode, body = env.postJSON(t, adminToken, "/api/v2/admin/downloads/get", `{"releaseTag":"bad/tag"}`)
	requireJSONStatus(t, httpCode, body, http.StatusBadRequest, pb.RespCode_RESP_CODE_INVALID)

	// RuntimeConfig.AgentReleaseTag 作为默认 tag 生效。
	runtimeCfg := env.instance.GetRuntimeConfig()
	runtimeCfg.AgentReleaseTag = "v0.3.0"
	env.instance.SetRuntimeConfig(runtimeCfg)
	httpCode, body = env.postJSON(t, adminToken, "/api/v2/admin/downloads/get", "{}")
	requireJSONSuccess(t, httpCode, body)
	require.Equal(t, "v0.3.0", body["releaseTag"])
	require.Equal(t, "alpha", body["defaultReleaseTag"])
	httpCode, body = env.postJSON(t, adminToken, "/api/v2/admin/downloads/get", `{"releaseTag":"latest"}`)
	requireJSONSuccess(t, httpCode, body)
	require.Equal(t, "latest", body["releaseTag"])

	// 未被授予 admin:download:list 的角色访问 403；显式授权后即可访问。
	userRoleID := env.roleID(t, defs.RoleUser)
	httpCode, body = env.postJSON(t, adminToken, "/api/v2/admin/roles/menu-permissions/save",
		fmt.Sprintf(`{"roleId":"%d","codes":["console:dashboard","admin:download:list"]}`, userRoleID))
	requireJSONSuccess(t, httpCode, body)
	httpCode, body = env.postJSON(t, env.token(3), "/api/v2/admin/downloads/get", "{}")
	requireJSONSuccess(t, httpCode, body)
	require.Equal(t, "v0.3.0", body["releaseTag"])
}

func TestAdminDownloadsProbeDisabled(t *testing.T) {
	probeCalls := 0
	env := setupAdminDownloadsEnv(t, func(context.Context, string, string) string {
		probeCalls++
		return "published"
	})
	cfg := env.instance.GetConfig()
	cfg.App.ReleaseProbe = false
	env.instance.SetConfig(cfg)

	httpCode, body := env.postJSON(t, env.token(1), "/api/v2/admin/downloads/get", "{}")
	requireJSONSuccess(t, httpCode, body)
	require.Equal(t, 0, probeCalls)
	require.Equal(t, "unknown", body["releaseStatus"])
	require.Equal(t, "unknown", body["rows"].([]any)[0].(map[string]any)["availability"])
}

func TestAdminMenuSeedReinsertsDownloadMenu(t *testing.T) {
	env := newAdminTestEnv(t)
	countMenus := func() int64 {
		var count int64
		require.NoError(t, env.db.Model(&models.Menu{}).
			Where("type = ? AND code = ?", defs.MenuTypeMenu, "admin:download:list").Count(&count).Error)
		return count
	}
	require.EqualValues(t, 1, countMenus())
	require.NoError(t, env.db.Where("type = ? AND code = ?", defs.MenuTypeMenu, "admin:download:list").Delete(&models.Menu{}).Error)
	require.EqualValues(t, 0, countMenus())
	// 模拟已有 DB 重启后再次执行幂等种子：新菜单会被自动补入。
	require.NoError(t, models.SeedAdminData(env.db))
	require.EqualValues(t, 1, countMenus())
	require.NoError(t, env.db.Model(&models.Menu{}).Where("code = ?", "admin:download:list").First(&models.Menu{}).Error)
}
