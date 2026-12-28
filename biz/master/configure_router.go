package master

import (
	"embed"

	adminHandler "github.com/VaalaCat/frp-panel/biz/master/admin"
	"github.com/VaalaCat/frp-panel/biz/master/agent"
	"github.com/VaalaCat/frp-panel/biz/master/auth"
	consoleHandler "github.com/VaalaCat/frp-panel/biz/master/console"
	frpclient "github.com/VaalaCat/frp-panel/biz/master/frp/client"
	frpproxy "github.com/VaalaCat/frp-panel/biz/master/frp/client/proxy"
	frpvisitor "github.com/VaalaCat/frp-panel/biz/master/frp/client/visitor"
	frpserver "github.com/VaalaCat/frp-panel/biz/master/frp/server"
	"github.com/VaalaCat/frp-panel/biz/master/platform"
	"github.com/VaalaCat/frp-panel/biz/master/shell"
	"github.com/VaalaCat/frp-panel/biz/master/streamlog"
	"github.com/VaalaCat/frp-panel/biz/master/tunnel"
	"github.com/VaalaCat/frp-panel/biz/master/user"
	wgHandler "github.com/VaalaCat/frp-panel/biz/master/wg"
	"github.com/VaalaCat/frp-panel/biz/master/worker"
	"github.com/VaalaCat/frp-panel/middleware"
	"github.com/VaalaCat/frp-panel/services/app"
	"github.com/gin-gonic/gin"
)

func NewRouter(fs embed.FS, appInstance app.Application) *gin.Engine {
	router := gin.Default()
	HandleStaticFile(fs, router)
	ConfigureRouter(appInstance, router)
	return router
}

func ConfigureRouter(appInstance app.Application, router *gin.Engine) {
	router.POST("/auth", auth.MakeGinHandlerFunc(appInstance, auth.HandleLogin))

	api := router.Group("/api", middleware.TraceID())
	api.POST("/v2/agent/cert", app.Wrapper(appInstance, agent.GetAgentCert))
	api.POST("/v2/auth/login", app.Wrapper(appInstance, auth.LoginHandler))
	api.POST("/v2/auth/register", app.Wrapper(appInstance, auth.RegisterHandler))
	api.POST("/v2/auth/send-email-code", app.Wrapper(appInstance, auth.SendEmailCodeHandler))
	api.POST("/v2/auth/forgot-password", app.Wrapper(appInstance, auth.ForgotPasswordHandler))
	api.GET("/v2/auth/register-status", app.Wrapper(appInstance, auth.GetRegisterStatusHandler))
	api.GET("/v2/auth/logout", auth.RemoveJWTHandler(appInstance))

	v2 := api.Group("/v2", middleware.JWTAuth(appInstance), middleware.AuthCtx(appInstance), middleware.RBAC(appInstance))
	agentRouter := v2.Group("/agent")
	agentRouter.GET("/:agentID/log", streamlog.GetLogHandler(appInstance))
	agentRouter.GET("/:agentID/pty", shell.PTYHandler(appInstance))
	agentRouter.GET("/:agentID/tunnel/dial", tunnel.DialHandler(appInstance))
	agentRouter.POST("/create", app.Wrapper(appInstance, agent.CreateAgent))
	agentRouter.POST("/delete", app.Wrapper(appInstance, agent.DeleteAgent))
	agentRouter.POST("/status", app.Wrapper(appInstance, agent.GetAgentStatus))
	agentRouter.POST("/get", app.Wrapper(appInstance, agent.GetAgent))
	agentRouter.POST("/metrics", app.Wrapper(appInstance, agent.GetAgentMetrics))
	agentRouter.POST("/list", app.Wrapper(appInstance, agent.ListAgents))
	agentRouter.POST("/start", app.Wrapper(appInstance, agent.StartAgent))
	agentRouter.POST("/upgrade", app.Wrapper(appInstance, agent.UpgradeAgent))
	agentRouter.POST("/install_workerd", app.Wrapper(appInstance, agent.InstallAgentWorkerd))
	agentRouter.POST("/stop", app.Wrapper(appInstance, agent.StopAgent))
	v2.POST("/frp/traffic/history", app.Wrapper(appInstance, frpserver.GetFRPTraffic))
	frpClientRouter := v2.Group("/frp/client")
	frpClientRouter.POST("/create", app.Wrapper(appInstance, frpclient.CreateFRPClient))
	frpClientRouter.POST("/get", app.Wrapper(appInstance, frpclient.GetFRPClient))
	frpClientRouter.POST("/validate_raw_config", app.Wrapper(appInstance, frpclient.ValidateFRPClientRawConfig))
	frpClientRouter.POST("/build_config", app.Wrapper(appInstance, frpclient.BuildFRPClientConfig))
	frpClientRouter.POST("/config_conversion/preview", app.Wrapper(appInstance, frpclient.PreviewFRPClientConfigConversion))
	frpClientRouter.POST("/config_conversion/convert", app.Wrapper(appInstance, frpclient.ConvertFRPClientConfigMode))
	frpClientRouter.POST("/common_config/update", app.Wrapper(appInstance, frpclient.UpdateFRPClientCommonConfig))
	frpClientRouter.POST("/proxy/validate_raw_config", app.Wrapper(appInstance, frpproxy.ValidateFRPClientProxyRawConfig))
	frpClientRouter.POST("/proxy/config_conversion/preview", app.Wrapper(appInstance, frpproxy.PreviewFRPClientProxyConfig))
	frpClientRouter.POST("/proxy/create", app.Wrapper(appInstance, frpproxy.CreateFRPClientProxy))
	frpClientRouter.POST("/proxy/get", app.Wrapper(appInstance, frpproxy.GetFRPClientProxy))
	frpClientRouter.POST("/proxy/list", app.Wrapper(appInstance, frpproxy.ListFRPClientProxies))
	frpClientRouter.POST("/proxy/update", app.Wrapper(appInstance, frpproxy.UpdateFRPClientProxy))
	frpClientRouter.POST("/proxy/delete", app.Wrapper(appInstance, frpproxy.DeleteFRPClientProxy))
	frpClientRouter.POST("/visitor/create", app.Wrapper(appInstance, frpvisitor.CreateFRPClientVisitor))
	frpClientRouter.POST("/visitor/get", app.Wrapper(appInstance, frpvisitor.GetFRPClientVisitor))
	frpClientRouter.POST("/visitor/list", app.Wrapper(appInstance, frpvisitor.ListFRPClientVisitors))
	frpClientRouter.POST("/visitor/update", app.Wrapper(appInstance, frpvisitor.UpdateFRPClientVisitor))
	frpClientRouter.POST("/visitor/delete", app.Wrapper(appInstance, frpvisitor.DeleteFRPClientVisitor))
	frpClientRouter.POST("/runtime", app.Wrapper(appInstance, frpclient.GetFRPClientRuntime))
	frpClientRouter.POST("/list", app.Wrapper(appInstance, frpclient.ListFRPClients))
	frpClientRouter.POST("/update", app.Wrapper(appInstance, frpclient.UpdateFRPClient))
	frpClientRouter.POST("/delete", app.Wrapper(appInstance, frpclient.DeleteFRPClient))
	frpServerRouter := v2.Group("/frp/server")
	frpServerRouter.POST("/create", app.Wrapper(appInstance, frpserver.CreateFRPServer))
	frpServerRouter.POST("/get", app.Wrapper(appInstance, frpserver.GetFRPServer))
	frpServerRouter.POST("/validate_raw_config", app.Wrapper(appInstance, frpserver.ValidateFRPServerRawConfig))
	frpServerRouter.POST("/build_config", app.Wrapper(appInstance, frpserver.BuildFRPServerConfig))
	frpServerRouter.POST("/config_conversion/preview", app.Wrapper(appInstance, frpserver.PreviewFRPServerConfigConversion))
	frpServerRouter.POST("/config_conversion/convert", app.Wrapper(appInstance, frpserver.ConvertFRPServerConfigMode))
	frpServerRouter.POST("/structured_config/update", app.Wrapper(appInstance, frpserver.UpdateFRPServerStructuredConfig))
	frpServerRouter.POST("/runtime", app.Wrapper(appInstance, frpserver.GetFRPServerRuntime))
	frpServerRouter.POST("/list", app.Wrapper(appInstance, frpserver.ListFRPServers))
	frpServerRouter.POST("/update", app.Wrapper(appInstance, frpserver.UpdateFRPServer))
	frpServerRouter.POST("/delete", app.Wrapper(appInstance, frpserver.DeleteFRPServer))
	workerRouter := v2.Group("/worker")
	workerRouter.POST("/ingress/create", app.Wrapper(appInstance, frpproxy.CreateWorkerIngress))
	workerRouter.POST("/ingress/list", app.Wrapper(appInstance, frpproxy.ListWorkerIngresses))
	workerRouter.POST("/create", app.Wrapper(appInstance, worker.CreateWorkerV2))
	workerRouter.POST("/get", app.Wrapper(appInstance, worker.GetWorkerV2))
	workerRouter.POST("/runtime/get", app.Wrapper(appInstance, worker.GetWorkerRuntime))
	workerRouter.POST("/list", app.Wrapper(appInstance, worker.ListWorkersV2))
	workerRouter.POST("/update", app.Wrapper(appInstance, worker.UpdateWorkerV2))
	workerRouter.POST("/redeploy", app.Wrapper(appInstance, worker.RedeployWorkerV2))
	workerRouter.POST("/delete", app.Wrapper(appInstance, worker.DeleteWorkerV2))

	wgRouter := v2.Group("/wg")
	{
		// network
		wgRouter.POST("/network/create", app.Wrapper(appInstance, wgHandler.WithResourceUUIDs(wgHandler.CreateNetwork)))
		wgRouter.POST("/network/delete", app.Wrapper(appInstance, wgHandler.WithResourceUUIDs(wgHandler.DeleteNetwork)))
		wgRouter.POST("/network/update", app.Wrapper(appInstance, wgHandler.WithResourceUUIDs(wgHandler.UpdateNetwork)))
		wgRouter.POST("/network/get", app.Wrapper(appInstance, wgHandler.WithResourceUUIDs(wgHandler.GetNetwork)))
		wgRouter.POST("/network/list", app.Wrapper(appInstance, wgHandler.WithResourceUUIDs(wgHandler.ListNetworks)))
		wgRouter.POST("/network/topology", app.Wrapper(appInstance, wgHandler.WithResourceUUIDs(wgHandler.GetNetworkTopology)))
		wgRouter.POST("/route_events", app.Wrapper(appInstance, wgHandler.WithResourceUUIDs(wgHandler.ListRouteEvents)))
		wgRouter.POST("/diagnose", app.Wrapper(appInstance, wgHandler.WithResourceUUIDs(wgHandler.DiagnoseNetwork)))

		// endpoint
		wgRouter.POST("/endpoint/create", app.Wrapper(appInstance, wgHandler.WithResourceUUIDs(wgHandler.CreateEndpoint)))
		wgRouter.POST("/endpoint/delete", app.Wrapper(appInstance, wgHandler.WithResourceUUIDs(wgHandler.DeleteEndpoint)))
		wgRouter.POST("/endpoint/update", app.Wrapper(appInstance, wgHandler.WithResourceUUIDs(wgHandler.UpdateEndpoint)))
		wgRouter.POST("/endpoint/get", app.Wrapper(appInstance, wgHandler.WithResourceUUIDs(wgHandler.GetEndpoint)))
		wgRouter.POST("/endpoint/list", app.Wrapper(appInstance, wgHandler.WithResourceUUIDs(wgHandler.ListEndpoints)))

		// link
		wgRouter.POST("/link/create", app.Wrapper(appInstance, wgHandler.WithResourceUUIDs(wgHandler.CreateWireGuardLink)))
		wgRouter.POST("/link/delete", app.Wrapper(appInstance, wgHandler.WithResourceUUIDs(wgHandler.DeleteWireGuardLink)))
		wgRouter.POST("/link/update", app.Wrapper(appInstance, wgHandler.WithResourceUUIDs(wgHandler.UpdateWireGuardLink)))
		wgRouter.POST("/link/get", app.Wrapper(appInstance, wgHandler.WithResourceUUIDs(wgHandler.GetWireGuardLink)))
		wgRouter.POST("/link/list", app.Wrapper(appInstance, wgHandler.WithResourceUUIDs(wgHandler.ListWireGuardLinks)))

		// wireguard
		wgRouter.POST("/create", app.Wrapper(appInstance, wgHandler.WithResourceUUIDs(wgHandler.CreateWireGuard)))
		wgRouter.POST("/delete", app.Wrapper(appInstance, wgHandler.WithResourceUUIDs(wgHandler.DeleteWireGuard)))
		wgRouter.POST("/update", app.Wrapper(appInstance, wgHandler.WithResourceUUIDs(wgHandler.UpdateWireGuard)))
		wgRouter.POST("/restart", app.Wrapper(appInstance, wgHandler.WithResourceUUIDs(wgHandler.RestartWireGuard)))
		wgRouter.POST("/get", app.Wrapper(appInstance, wgHandler.WithResourceUUIDs(wgHandler.GetWireGuard)))
		wgRouter.POST("/list", app.Wrapper(appInstance, wgHandler.WithResourceUUIDs(wgHandler.ListWireGuards)))
		wgRouter.POST("/runtime/get", app.Wrapper(appInstance, wgHandler.WithResourceUUIDs(wgHandler.GetWireGuardRuntimeInfo)))
		wgRouter.POST("/next_address", app.Wrapper(appInstance, wgHandler.WithResourceUUIDs(wgHandler.GetNextAddress)))
		wgRouter.POST("/external_device_conf", app.Wrapper(appInstance, wgHandler.WithResourceUUIDs(wgHandler.GetExternalDeviceConf)))
		wgRouter.POST("/rotate_key", app.Wrapper(appInstance, wgHandler.WithResourceUUIDs(wgHandler.RotateWireGuardKey)))
	}

	userRouter := v2.Group("/user")
	{
		userRouter.POST("/get", app.Wrapper(appInstance, user.GetUserInfoHandler))
		userRouter.POST("/update", app.Wrapper(appInstance, user.UpdateUserInfoHander))
		userRouter.POST("/change-password", app.WrapperAdmin(appInstance, user.ChangePasswordHandler))
		userRouter.POST("/sign-token", app.Wrapper(appInstance, user.SignTokenHandler))
	}
	adminRouter := v2.Group("/admin", middleware.AdminPermission(appInstance))
	{
		adminRouter.POST("/permissions/catalog", app.WrapperAdmin(appInstance, adminHandler.GetAdminPermissionCatalog))
		adminRouter.POST("/overview/get", app.WrapperAdmin(appInstance, adminHandler.GetAdminOverview))
		adminRouter.POST("/options/get", app.WrapperAdmin(appInstance, adminHandler.GetAdminOptions))

		adminRouter.POST("/nodes/list", app.WrapperAdmin(appInstance, adminHandler.ListAdminNodes))
		adminRouter.POST("/nodes/create", app.WrapperAdmin(appInstance, adminHandler.CreateAdminNode))
		adminRouter.POST("/nodes/update", app.WrapperAdmin(appInstance, adminHandler.UpdateAdminNode))
		adminRouter.POST("/nodes/check", app.WrapperAdmin(appInstance, adminHandler.CheckAdminNode))
		adminRouter.POST("/nodes/delete", app.WrapperAdmin(appInstance, adminHandler.DeleteAdminNode))
		adminRouter.POST("/nodes/export", app.WrapperAdmin(appInstance, adminHandler.ExportAdminNodes))
		adminRouter.POST("/nodes/install", app.WrapperAdmin(appInstance, adminHandler.InstallAdminNode))
		adminRouter.POST("/nodes/install/status", app.WrapperAdmin(appInstance, adminHandler.GetAdminNodeInstallStatus))
		adminRouter.POST("/nodes/gateway/ensure", app.WrapperAdmin(appInstance, adminHandler.EnsureAdminNodeGateway))
		adminRouter.POST("/downloads/get", app.WrapperAdmin(appInstance, adminHandler.GetAdminDownloads))

		adminRouter.POST("/tunnels/list", app.WrapperAdmin(appInstance, adminHandler.ListAdminTunnels))
		adminRouter.POST("/tunnels/create", app.WrapperAdmin(appInstance, adminHandler.CreateAdminTunnel))
		adminRouter.POST("/tunnels/update", app.WrapperAdmin(appInstance, adminHandler.UpdateAdminTunnel))
		adminRouter.POST("/tunnels/toggle", app.WrapperAdmin(appInstance, adminHandler.ToggleAdminTunnel))
		adminRouter.POST("/tunnels/delete", app.WrapperAdmin(appInstance, adminHandler.DeleteAdminTunnel))
		adminRouter.POST("/tunnels/export", app.WrapperAdmin(appInstance, adminHandler.ExportAdminTunnels))
		adminRouter.POST("/tunnels/traffic-packages/grant", app.WrapperAdmin(appInstance, adminHandler.GrantAdminTrafficPackage))

		adminRouter.POST("/domains/list", app.WrapperAdmin(appInstance, adminHandler.ListAdminDomains))
		adminRouter.POST("/domains/create", app.WrapperAdmin(appInstance, adminHandler.CreateAdminDomain))
		adminRouter.POST("/domains/verify", app.WrapperAdmin(appInstance, adminHandler.VerifyAdminDomain))
		adminRouter.POST("/domains/check-dns", app.WrapperAdmin(appInstance, adminHandler.CheckAdminDomainDNS))
		adminRouter.POST("/domains/delete", app.WrapperAdmin(appInstance, adminHandler.DeleteAdminDomain))
		adminRouter.POST("/domains/export", app.WrapperAdmin(appInstance, adminHandler.ExportAdminDomains))

		adminRouter.POST("/users/list", app.WrapperAdmin(appInstance, adminHandler.ListAdminUsers))
		adminRouter.POST("/users/create", app.WrapperAdmin(appInstance, adminHandler.CreateAdminUser))
		adminRouter.POST("/users/update", app.WrapperAdmin(appInstance, adminHandler.UpdateAdminUser))
		adminRouter.POST("/users/toggle-status", app.WrapperAdmin(appInstance, adminHandler.ToggleAdminUserStatus))
		adminRouter.POST("/users/delete", app.WrapperAdmin(appInstance, adminHandler.DeleteAdminUser))
		adminRouter.POST("/users/reset-password", app.WrapperAdmin(appInstance, adminHandler.ResetAdminUserPassword))
		adminRouter.POST("/users/export", app.WrapperAdmin(appInstance, adminHandler.ExportAdminUsers))

		adminRouter.POST("/roles/list", app.WrapperAdmin(appInstance, adminHandler.ListAdminRoles))
		adminRouter.POST("/roles/create", app.WrapperAdmin(appInstance, adminHandler.CreateAdminRole))
		adminRouter.POST("/roles/update", app.WrapperAdmin(appInstance, adminHandler.UpdateAdminRole))
		adminRouter.POST("/roles/delete", app.WrapperAdmin(appInstance, adminHandler.DeleteAdminRole))
		adminRouter.POST("/roles/menu-permissions/get", app.WrapperAdmin(appInstance, adminHandler.GetRoleMenuPermissions))
		adminRouter.POST("/roles/menu-permissions/save", app.WrapperAdmin(appInstance, adminHandler.SaveRoleMenuPermissions))
		adminRouter.POST("/roles/button-permissions/get", app.WrapperAdmin(appInstance, adminHandler.GetRoleButtonPermissions))
		adminRouter.POST("/roles/button-permissions/save", app.WrapperAdmin(appInstance, adminHandler.SaveRoleButtonPermissions))
		adminRouter.POST("/roles/button-permissions/reset", app.WrapperAdmin(appInstance, adminHandler.ResetRoleButtonPermissions))

		adminRouter.POST("/menus/list", app.WrapperAdmin(appInstance, adminHandler.ListAdminMenus))
		adminRouter.POST("/menus/create", app.WrapperAdmin(appInstance, adminHandler.CreateAdminMenu))
		adminRouter.POST("/menus/update", app.WrapperAdmin(appInstance, adminHandler.UpdateAdminMenu))
		adminRouter.POST("/menus/delete", app.WrapperAdmin(appInstance, adminHandler.DeleteAdminMenu))

		adminRouter.POST("/settings/get", app.WrapperAdmin(appInstance, adminHandler.GetAdminSettings))
		adminRouter.POST("/settings/update", app.WrapperAdmin(appInstance, adminHandler.UpdateAdminSettings))
		adminRouter.POST("/settings/test-email", app.WrapperAdmin(appInstance, adminHandler.TestAdminEmail))
		adminRouter.POST("/settings/rotate-key", app.WrapperAdmin(appInstance, adminHandler.RotateAdminKey))
	}
	deviceConsoleRouter := v2.Group("/console/devices")
	{
		deviceConsoleRouter.POST("/list", app.Wrapper(appInstance, consoleHandler.ListConsoleDevices))
		deviceConsoleRouter.POST("/create", app.Wrapper(appInstance, consoleHandler.CreateConsoleDevice))
		deviceConsoleRouter.POST("/credential", app.Wrapper(appInstance, consoleHandler.GetConsoleDeviceCredential))
		deviceConsoleRouter.POST("/revoke", app.Wrapper(appInstance, consoleHandler.RevokeConsoleDevice))
		deviceConsoleRouter.POST("/delete", app.Wrapper(appInstance, consoleHandler.DeleteConsoleDevice))
	}
	tunnelConsoleRouter := v2.Group("/console/tunnels")
	{
		tunnelConsoleRouter.POST("/list", app.Wrapper(appInstance, consoleHandler.ListConsoleTunnels))
		tunnelConsoleRouter.POST("/get", app.Wrapper(appInstance, consoleHandler.GetConsoleTunnel))
		tunnelConsoleRouter.POST("/create", app.Wrapper(appInstance, consoleHandler.CreateConsoleTunnel))
		tunnelConsoleRouter.POST("/update", app.Wrapper(appInstance, consoleHandler.UpdateConsoleTunnel))
		tunnelConsoleRouter.POST("/stop", app.Wrapper(appInstance, consoleHandler.SetConsoleTunnelStopped))
		tunnelConsoleRouter.POST("/start", app.Wrapper(appInstance, consoleHandler.SetConsoleTunnelStopped))
		tunnelConsoleRouter.POST("/delete", app.Wrapper(appInstance, consoleHandler.DeleteConsoleTunnel))
		tunnelConsoleRouter.POST("/traffic-packages/purchase", app.Wrapper(appInstance, consoleHandler.PurchaseConsoleTrafficPackage))
	}
	domainConsoleRouter := v2.Group("/console/domains")
	{
		domainConsoleRouter.POST("/list", app.Wrapper(appInstance, consoleHandler.ListConsoleDomains))
		domainConsoleRouter.POST("/create", app.Wrapper(appInstance, consoleHandler.CreateConsoleDomain))
		domainConsoleRouter.POST("/verify", app.Wrapper(appInstance, consoleHandler.VerifyConsoleDomain))
		domainConsoleRouter.POST("/check-dns", app.Wrapper(appInstance, consoleHandler.CheckConsoleDomainDNS))
		domainConsoleRouter.POST("/delete", app.Wrapper(appInstance, consoleHandler.DeleteConsoleDomain))
	}
	platformRouter := v2.Group("/platform")
	{
		platformRouter.GET("/baseinfo", platform.GetPlatformInfo(appInstance))
		platformRouter.GET("/overview", platform.GetOverview(appInstance))
		platformRouter.GET("/overview/traffic", platform.GetOverviewTraffic(appInstance))
		platformRouter.GET("/public-nodes", app.Wrapper(appInstance, platform.GetPublicNodesHandler))
		platformRouter.GET("/tunnel_plans", app.Wrapper(appInstance, platform.GetTunnelPlansHandler))
		platformRouter.GET("/runtime-config", middleware.AuthAdmin, platform.GetRuntimeConfig(appInstance))
		platformRouter.PUT("/runtime-config", middleware.AuthAdmin, platform.UpdateRuntimeConfig(appInstance))
	}

}
