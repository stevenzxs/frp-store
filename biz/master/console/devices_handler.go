package console

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/VaalaCat/frp-panel/common"
	"github.com/VaalaCat/frp-panel/models"
	"github.com/VaalaCat/frp-panel/pb"
	"github.com/VaalaCat/frp-panel/services/app"
	"github.com/VaalaCat/frp-panel/services/dao"
	"github.com/google/uuid"
)

func newDeviceSecret() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

func toConsoleDevice(ctx *app.Context, agent *models.Agent, tunnelCount int64) *pb.ConsoleDeviceItem {
	var seenAt int64
	if !agent.LastSeenAt.IsZero() {
		seenAt = agent.LastSeenAt.UnixMilli()
	}
	online := false
	if connections := ctx.GetApp().GetControlConnections(); connections != nil {
		online = connections.AgentConnection(agent.AgentID).GetOnline()
	}
	return &pb.ConsoleDeviceItem{
		AgentId:     agent.AgentID,
		Name:        agent.Name,
		Online:      online,
		LastSeenAt:  seenAt,
		TunnelCount: tunnelCount,
		Version:     agent.Version,
	}
}

func countAgentTunnels(ctx *app.Context, agentID string) (int64, error) {
	var count int64
	err := ctx.GetApp().GetDBManager().GetDefaultDB().Model(&models.FRPClientProxy{}).
		Joins("JOIN frp_clients ON frp_clients.frp_client_id = frp_client_proxies.frp_client_id").
		Where("frp_clients.agent_id = ?", agentID).Count(&count).Error
	return count, err
}

func ListConsoleDevices(ctx *app.Context, _ *pb.ListConsoleDevicesRequest) (*pb.ListConsoleDevicesResponse, error) {
	user := common.GetUserInfo(ctx)
	agents, _, err := dao.NewQuery(ctx).ListAgents(user, 1, 100, "", false, nil)
	if err != nil {
		return nil, err
	}
	items := make([]*pb.ConsoleDeviceItem, 0, len(agents))
	for _, agent := range agents {
		count, err := countAgentTunnels(ctx, agent.AgentID)
		if err != nil {
			return nil, err
		}
		items = append(items, toConsoleDevice(ctx, agent, count))
	}
	return &pb.ListConsoleDevicesResponse{
		Status:  &pb.Status{Code: pb.RespCode_RESP_CODE_SUCCESS, Message: "ok"},
		Devices: items,
	}, nil
}

func CreateConsoleDevice(ctx *app.Context, req *pb.CreateConsoleDeviceRequest) (*pb.CreateConsoleDeviceResponse, error) {
	user := common.GetUserInfo(ctx)
	name := strings.TrimSpace(req.GetName())
	if user == nil || !user.Valid() || name == "" || utf8.RuneCountInString(name) > 255 {
		return nil, fmt.Errorf("invalid device name")
	}
	secret, err := newDeviceSecret()
	if err != nil {
		return nil, err
	}
	agent := &models.Agent{AgentID: uuid.NewString(), Name: name, Secret: secret}
	if err := dao.NewMutation(ctx).CreateAgent(user, agent); err != nil {
		return nil, err
	}
	return &pb.CreateConsoleDeviceResponse{
		Status: &pb.Status{Code: pb.RespCode_RESP_CODE_SUCCESS, Message: "ok"},
		Device: toConsoleDevice(ctx, agent, 0),
		Secret: secret,
	}, nil
}

func GetConsoleDeviceCredential(ctx *app.Context, req *pb.GetConsoleDeviceCredentialRequest) (*pb.GetConsoleDeviceCredentialResponse, error) {
	agent, err := dao.NewQuery(ctx).GetAgent(common.GetUserInfo(ctx), req.GetAgentId())
	if err != nil {
		return nil, err
	}
	return &pb.GetConsoleDeviceCredentialResponse{
		Status: &pb.Status{Code: pb.RespCode_RESP_CODE_SUCCESS, Message: "ok"},
		Secret: agent.Secret,
	}, nil
}

func RevokeConsoleDevice(ctx *app.Context, req *pb.RevokeConsoleDeviceRequest) (*pb.RevokeConsoleDeviceResponse, error) {
	user := common.GetUserInfo(ctx)
	secret, err := newDeviceSecret()
	if err != nil {
		return nil, err
	}
	if err := dao.NewMutation(ctx).RotateAgentSecret(user, req.GetAgentId(), req.GetExpectedVersion(), secret); err != nil {
		return nil, err
	}
	if connections := ctx.GetApp().GetControlConnections(); connections != nil {
		connections.Get(req.GetAgentId()).Terminate(fmt.Errorf("agent credential revoked"))
	}
	return &pb.RevokeConsoleDeviceResponse{
		Status: &pb.Status{Code: pb.RespCode_RESP_CODE_SUCCESS, Message: "ok"},
		Secret: secret,
	}, nil
}

func DeleteConsoleDevice(ctx *app.Context, req *pb.DeleteConsoleDeviceRequest) (*pb.DeleteConsoleDeviceResponse, error) {
	if err := dao.NewMutation(ctx).DeleteAgent(common.GetUserInfo(ctx), req.GetAgentId(), req.GetExpectedVersion()); err != nil {
		return nil, err
	}
	if connections := ctx.GetApp().GetControlConnections(); connections != nil {
		connections.Get(req.GetAgentId()).Terminate(fmt.Errorf("agent deleted"))
	}
	return &pb.DeleteConsoleDeviceResponse{
		Status: &pb.Status{Code: pb.RespCode_RESP_CODE_SUCCESS, Message: "ok"},
	}, nil
}
