package admin

import (
	"sort"
	"time"

	"github.com/VaalaCat/frp-panel/models"
	"github.com/VaalaCat/frp-panel/pb"
	"github.com/VaalaCat/frp-panel/services/app"
)

func nodeHealthRisk(status string) int {
	switch status {
	case "offline":
		return 0
	case "maintenance":
		return 1
	case "online":
		return 2
	default:
		return 3
	}
}

type trafficAggRow struct {
	Day        string `gorm:"column:day"`
	TrafficIn  int64  `gorm:"column:traffic_in"`
	TrafficOut int64  `gorm:"column:traffic_out"`
}

// GetAdminOverview 返回管理后台概览统计、流量趋势、近期隧道与节点健康度。
func GetAdminOverview(ctx *app.Context, req *pb.GetAdminOverviewRequest) (*pb.GetAdminOverviewResponse, error) {
	adminUser := currentUser(ctx)
	if adminUser == nil {
		return nil, forbiddenErr("permission denied")
	}
	rangeDays := int(req.GetRangeDays())
	if rangeDays == 0 {
		rangeDays = 7
	}
	if rangeDays < 1 || rangeDays > 90 {
		return nil, invalidErr("range_days must be between 1 and 90")
	}
	now := time.Now().UTC()
	db := dbOf(ctx)

	// 1. 节点统计与健康度（离线优先展示）。
	nodeItems, err := collectAdminNodes(ctx, "", "")
	if err != nil {
		return nil, err
	}
	resp := &pb.GetAdminOverviewResponse{
		Status:       okStatus(),
		CapturedAtMs: now.UnixMilli(),
		NodesTotal:   int64(len(nodeItems)),
	}
	for _, item := range nodeItems {
		switch item.Status {
		case "online":
			resp.NodesOnline++
		case "maintenance":
			resp.NodesMaintenance++
		default:
			resp.NodesOffline++
		}
	}
	sortedNodes := make([]*pb.AdminNodeItem, len(nodeItems))
	copy(sortedNodes, nodeItems)
	sort.SliceStable(sortedNodes, func(i, j int) bool {
		ri, rj := nodeHealthRisk(sortedNodes[i].Status), nodeHealthRisk(sortedNodes[j].Status)
		if ri != rj {
			return ri < rj
		}
		if sortedNodes[i].LoadPercent != sortedNodes[j].LoadPercent {
			return sortedNodes[i].LoadPercent > sortedNodes[j].LoadPercent
		}
		return sortedNodes[i].Name < sortedNodes[j].Name
	})
	limit := min(10, len(sortedNodes))
	for _, item := range sortedNodes[:limit] {
		resp.NodeHealth = append(resp.NodeHealth, &pb.NodeHealthItem{
			NodeId:      item.Id,
			Name:        item.Name,
			Region:      item.Region,
			Status:      item.Status,
			LoadPercent: item.LoadPercent,
			LastSeenAt:  item.LastSeenAt,
		})
	}

	// 2. 隧道统计与近期隧道。
	views, err := loadAdminTunnelViews(ctx, adminUser)
	if err != nil {
		return nil, err
	}
	for _, view := range views {
		switch view.Item.Status {
		case "running":
			resp.TunnelsRunning++
		case "pending_update", "pending_connect":
			resp.TunnelsPending++
		case "node_offline", "apply_failed":
			resp.TunnelsError++
		}
	}
	sort.SliceStable(views, func(i, j int) bool {
		if views[i].Item.UpdatedAt != views[j].Item.UpdatedAt {
			return views[i].Item.UpdatedAt > views[j].Item.UpdatedAt
		}
		return views[i].Item.Id < views[j].Item.Id
	})
	for i := 0; i < len(views) && i < 5; i++ {
		resp.RecentTunnels = append(resp.RecentTunnels, views[i].Item)
	}

	// 3. 用户统计：总数、本月新增（UTC）与管理员数量。
	var users []*models.UserEntity
	if err := db.Find(&users).Error; err != nil {
		return nil, err
	}
	resp.UsersTotal = int64(len(users))
	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	for _, user := range users {
		if !user.CreatedAt.IsZero() && !user.CreatedAt.UTC().Before(monthStart) {
			resp.UsersNewThisMonth++
		}
		if user.IsAdmin() {
			resp.UsersAdmin++
		}
	}

	// 4. 今日流量与最近 rangeDays 天 UTC 趋势。
	today := now.Format(time.DateOnly)
	startDay := now.AddDate(0, 0, -(rangeDays - 1)).Format(time.DateOnly)
	dayTotals := map[string][2]int64{}
	if logDB := ctx.GetApp().GetDBManager().GetLogDB(); logDB != nil && logDB.Migrator().HasTable(&models.FRPTraffic{}) {
		processSamples := logDB.Model(&models.FRPTraffic{}).
			Where("day BETWEEN ? AND ?", startDay, today).
			Select("day, proxy_name, proxy_type, MAX(traffic_in) AS bytes_in, MAX(traffic_out) AS bytes_out").
			Group("day, process_id, proxy_name, proxy_type")
		var rows []trafficAggRow
		if err := logDB.Table("(?) AS process_samples", processSamples).
			Select("day, SUM(bytes_in) AS traffic_in, SUM(bytes_out) AS traffic_out").
			Group("day").Scan(&rows).Error; err != nil {
			return nil, err
		}
		for _, row := range rows {
			dayTotals[row.Day] = [2]int64{row.TrafficIn, row.TrafficOut}
		}
	}
	for offset := -(rangeDays - 1); offset <= 0; offset++ {
		day := now.AddDate(0, 0, offset).Format(time.DateOnly)
		totals := dayTotals[day]
		resp.TrafficSeries = append(resp.TrafficSeries, &pb.TrafficTrendBucket{
			Day: day, TrafficIn: totals[0], TrafficOut: totals[1],
		})
	}
	todayTotals := dayTotals[today]
	resp.TodayTrafficInBytes = todayTotals[0]
	resp.TodayTrafficOutBytes = todayTotals[1]
	resp.TodayTrafficTotalBytes = todayTotals[0] + todayTotals[1]
	return resp, nil
}
