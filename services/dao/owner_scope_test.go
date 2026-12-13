package dao

import (
	"testing"

	"github.com/VaalaCat/frp-panel/defs"
	"github.com/VaalaCat/frp-panel/models"
	"github.com/VaalaCat/frp-panel/pb"
	"github.com/stretchr/testify/require"
)

func TestAdminScopeSeesAllUsersData(t *testing.T) {
	ctx, normal := newDaoTestCtx(t)
	db := ctx.GetApp().GetDBManager().GetDefaultDB()
	require.NoError(t, db.AutoMigrate(&models.Agent{}, &models.FRPServer{}, &models.FRPClient{}, &models.FRPClientProxy{}, &models.FRPClientVisitor{}, &models.Worker{}, &models.Network{}, &models.WireGuard{}, &models.FRPTraffic{}))
	ctx.GetApp().GetDBManager().SetDB(defs.DBTypeSQLite3, defs.DBRoleLogDB, db)

	// 用户 1 与用户 2 各有一个节点、网关、连接器和一条流量记录。
	for _, uid := range []int{1, 2} {
		require.NoError(t, db.Create(&models.Agent{AgentID: uidStr(uid), Name: "agent", TenantID: 1, OwnerUserID: uid, Version: 1}).Error)
		require.NoError(t, db.Create(&models.FRPServer{FRPServerID: "srv-" + uidStr(uid), Name: "srv", TenantID: 1, OwnerUserID: uid, Version: 1}).Error)
		require.NoError(t, db.Create(&models.FRPClient{FRPClientID: "cli-" + uidStr(uid), Name: "cli", TenantID: 1, OwnerUserID: uid, Version: 1}).Error)
		require.NoError(t, db.Create(&models.FRPTraffic{
			FRPServerID: "srv-" + uidStr(uid), ProcessID: "proc-" + uidStr(uid), ProxyName: "p", ProxyType: "tcp",
			Day: "2026-12-01", TenantID: 1, OwnerUserID: uid, TrafficIn: int64(uid * 100), TrafficOut: 10,
		}).Error)
	}

	admin := &models.UserEntity{UserID: 99, TenantID: 1, Role: defs.UserRole_Admin}

	// 1. 普通用户只能看到自己的节点、网关与连接器。
	agents, _, err := NewQuery(ctx).ListAgents(normal, 1, 20, "", false, nil)
	require.NoError(t, err)
	require.Len(t, agents, 1)
	servers, _, err := NewQuery(ctx).ListFRPServers(normal, 1, 20, "", nil, nil, nil)
	require.NoError(t, err)
	require.Len(t, servers, 1)
	clients, _, err := NewQuery(ctx).ListFRPClients(normal, 1, 20, "", nil, nil, nil)
	require.NoError(t, err)
	require.Len(t, clients, 1)

	// 2. 管理员可以看到所有用户的节点、网关、连接器与仪表盘统计。
	adminAgents, _, err := NewQuery(ctx).ListAgents(admin, 1, 20, "", false, nil)
	require.NoError(t, err)
	require.Len(t, adminAgents, 2)
	adminServers, _, err := NewQuery(ctx).ListFRPServers(admin, 1, 20, "", nil, nil, nil)
	require.NoError(t, err)
	require.Len(t, adminServers, 2)
	adminClients, _, err := NewQuery(ctx).ListFRPClients(admin, 1, 20, "", nil, nil, nil)
	require.NoError(t, err)
	require.Len(t, adminClients, 2)

	overview, err := NewQuery(ctx).GetOverviewResources(admin)
	require.NoError(t, err)
	require.Len(t, overview.Agents, 2)
	require.Len(t, overview.Servers, 2)
	require.Len(t, overview.Clients, 2)

	traffic, err := NewQuery(ctx).GetOverviewTraffic(admin, "2026-12-01", "2026-12-07")
	require.NoError(t, err)
	require.Len(t, traffic.Buckets, 1)
	require.Equal(t, int64(300), traffic.Buckets[0].TrafficIn)

	// 3. 管理员可以更新和删除普通用户的节点、网关与连接器，普通用户不能操作他人资源。
	otherAgent := &models.Agent{AgentID: "a1", Name: "renamed-by-admin"}
	require.NoError(t, NewMutation(ctx).UpdateAgentState(admin, 1, &models.Agent{AgentID: "a1", DesiredState: pb.AgentDesiredState_AGENT_DESIRED_STATE_STOPPED}))
	require.Error(t, NewMutation(ctx).UpdateAgentState(otherUser(), 1, &models.Agent{AgentID: "a1", DesiredState: pb.AgentDesiredState_AGENT_DESIRED_STATE_RUNNING}))
	_ = otherAgent
	require.NoError(t, NewMutation(ctx).DeleteFRPServer(admin, "srv-a2", 1))
	_, err = NewQuery(ctx).GetFRPServer(normal, "srv-a2")
	require.Error(t, err)
	require.NoError(t, NewMutation(ctx).DeleteFRPClient(admin, "cli-a2", 1))
	require.NoError(t, NewMutation(ctx).DeleteAgent(admin, "a2", 1))
}

func otherUser() models.UserInfo {
	return &models.UserEntity{UserID: 2, TenantID: 1, Role: defs.UserRole_Normal}
}

func uidStr(id int) string {
	if id == 1 {
		return "a1"
	}
	return "a2"
}
