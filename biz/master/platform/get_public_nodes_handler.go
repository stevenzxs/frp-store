package platform

import (
	"time"

	"github.com/VaalaCat/frp-panel/pb"
	"github.com/VaalaCat/frp-panel/services/app"
	"github.com/VaalaCat/frp-panel/services/dao"
)

// GetPublicNodesHandler 返回绑定了网关的中转节点脱敏列表，所有登录用户可读。
func GetPublicNodesHandler(c *app.Context, _ *pb.GetPlatformInfoRequest) (*pb.PublicNodesResponse, error) {
	nodes, err := dao.NewQuery(c).ListPublicNodes()
	if err != nil {
		return nil, err
	}
	connections := c.GetApp().GetControlConnections()
	now := time.Now()
	items := make([]*pb.PublicNodeItem, 0, len(nodes))
	for _, node := range nodes {
		online := connections != nil && connections.AgentConnection(node.AgentID).GetOnline()
		if !online && !node.LastSeenAt.IsZero() {
			online = now.Sub(node.LastSeenAt) <= 2*time.Minute
		}
		var seenAt int64
		if !node.LastSeenAt.IsZero() {
			seenAt = node.LastSeenAt.UnixMilli()
		}
		items = append(items, &pb.PublicNodeItem{
			// 控制台按 nodeId 创建隧道/过滤与检查域名 DNS，统一返回共享网关的 frp_server_id。
			Id:            node.ServerID,
			Name:          node.Name,
			Online:        online,
			PublicHosts:   node.PublicHosts,
			ServerCount:   int64(node.ServerCount),
			LastSeenAt:    seenAt,
			Shared:        node.Shared,
			Protocols:     node.Protocols,
			PortRange:     node.PortRange,
			BandwidthMbps: node.BandwidthMbps,
			Note:          node.Note,
		})
	}
	return &pb.PublicNodesResponse{
		Status: &pb.Status{Code: pb.RespCode_RESP_CODE_SUCCESS, Message: "ok"},
		Nodes:  items,
	}, nil
}
