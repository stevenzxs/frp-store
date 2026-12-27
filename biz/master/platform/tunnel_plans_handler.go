package platform

import (
	"github.com/VaalaCat/frp-panel/defs"
	"github.com/VaalaCat/frp-panel/pb"
	"github.com/VaalaCat/frp-panel/services/app"
	"github.com/VaalaCat/frp-panel/services/trafficquota"
)

// GetTunnelPlansHandler 返回控制台创建隧道/购买流量包可选的档位与限制，登录用户可读。
func GetTunnelPlansHandler(c *app.Context, _ *pb.GetTunnelPlansRequest) (*pb.GetTunnelPlansResponse, error) {
	cycleDays := trafficquota.DefaultCycleDays
	if c != nil && c.GetApp() != nil {
		cycleDays = trafficquota.CycleDays(c.GetApp().GetConfig().App.TrafficCycleDays)
	}
	resp := &pb.GetTunnelPlansResponse{
		Status:           &pb.Status{Code: pb.RespCode_RESP_CODE_SUCCESS, Message: "ok"},
		QuotaCycleDays:   int32(cycleDays),
		MinPackageBytes:  defs.MinTrafficPackageBytes,
		MaxPackageBytes:  defs.MaxTrafficPackageBytes,
		MaxBandwidthMbps: defs.MaxBandwidthLimitMbps,
		Note:             "流量包永久有效、可跨周期结转；当前支付尚未接入，控制台购买后直接到账。",
	}
	for _, option := range defs.TrafficBandwidthOptions() {
		resp.BandwidthOptions = append(resp.BandwidthOptions, &pb.TunnelPlanBandwidthOption{Mbps: option.Mbps, Label: option.Label})
	}
	for _, option := range defs.TrafficQuotaOptions() {
		resp.QuotaOptions = append(resp.QuotaOptions, &pb.TunnelPlanQuotaOption{Bytes: option.Bytes, Gb: option.GB, Label: option.Label})
	}
	for _, option := range defs.TrafficPackageOptions() {
		resp.PackageOptions = append(resp.PackageOptions, &pb.TunnelTrafficPackageOption{Id: option.ID, Bytes: option.Bytes, Gb: option.GB, Label: option.Label})
	}
	return resp, nil
}
