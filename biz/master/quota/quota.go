package quota

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/VaalaCat/frp-panel/biz/master/frp/client/proxy"
	"github.com/VaalaCat/frp-panel/conf"
	"github.com/VaalaCat/frp-panel/defs"
	"github.com/VaalaCat/frp-panel/models"
	"github.com/VaalaCat/frp-panel/pb"
	"github.com/VaalaCat/frp-panel/services/app"
	"github.com/VaalaCat/frp-panel/services/dao"
	"github.com/VaalaCat/frp-panel/services/mailer"
	"github.com/VaalaCat/frp-panel/services/trafficquota"
	"github.com/VaalaCat/frp-panel/utils/logger"
	"github.com/sirupsen/logrus"
)

// EmailSender 可被测试替换，默认复用现有 SMTP 邮件发送实现。
var EmailSender = mailer.SendMail

// EmailDispatch 默认异步执行邮件发送；测试可替换为同步执行以稳定断言。
var EmailDispatch = func(send func()) {
	go send()
}

// CycleDays 返回当前生效的流量周期天数（默认 30）。
func CycleDays(ctx *app.Context) int {
	if ctx == nil || ctx.GetApp() == nil {
		return trafficquota.DefaultCycleDays
	}
	return trafficquota.CycleDays(ctx.GetApp().GetConfig().App.TrafficCycleDays)
}

// Dispatch 在配额事务提交后统一通知 Agent、记录审计日志并发送状态转换邮件。
func Dispatch(ctx *app.Context, result *dao.QuotaMutationResult) {
	if result == nil {
		return
	}
	if len(result.Changes) > 0 {
		proxy.NotifyFRPServiceChanges(ctx, result.Changes)
	}
	for _, transition := range result.Transitions {
		logTransitionAudit(ctx, transition)
		scheduleTransitionEmail(ctx, transition)
	}
}

// ApplyTrafficReport 应用 Agent 上报的出站流量到配额账本。
func ApplyTrafficReport(ctx *app.Context, server *models.FRPServer, req *pb.ReportFRPTrafficRequest) error {
	result, err := dao.NewMutation(ctx).ApplyTunnelTrafficQuota(server, req, time.Now().UTC(), CycleDays(ctx))
	if err != nil {
		return err
	}
	Dispatch(ctx, result)
	return nil
}

// RunQuotaMaintenance 扫描周期推进与配额用尽状态。
func RunQuotaMaintenance(ctx *app.Context, now time.Time) error {
	result, err := dao.NewMutation(ctx).ApplyQuotaTick(now.UTC(), CycleDays(ctx))
	if err != nil {
		return err
	}
	Dispatch(ctx, result)
	return nil
}

// RunTicker 在 Master 生命周期内周期性执行配额维护任务。
func RunTicker(root context.Context, appInstance app.Application) {
	intervalSeconds := appInstance.GetConfig().App.TrafficQuotaCheckIntervalSeconds
	if intervalSeconds <= 0 {
		intervalSeconds = defs.DefaultQuotaCheckSecond
	}
	interval := time.Duration(intervalSeconds) * time.Second
	tick := func() {
		if root.Err() != nil {
			return
		}
		ctx := app.NewContext(root, appInstance)
		if err := RunQuotaMaintenance(ctx, time.Now()); err != nil && root.Err() == nil {
			logger.Logger(root).WithError(err).Warn("traffic quota maintenance failed")
		}
	}
	tick()
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-root.Done():
			return
		case <-ticker.C:
			tick()
		}
	}
}

// GrantTrafficPackage 发放/购买流量包并记录审计日志。
func GrantTrafficPackage(ctx *app.Context, tenantID int, proxyID string, bytes int64, source string, operatorUserID int, note string) (*dao.QuotaMutationResult, error) {
	result, err := dao.NewMutation(ctx).GrantTunnelTrafficPackage(tenantID, proxyID, bytes, source, operatorUserID, note, time.Now().UTC(), CycleDays(ctx))
	if err != nil {
		return nil, err
	}
	action := "traffic_package_grant"
	if source == defs.TrafficPackageSourceConsolePurchase {
		action = "traffic_package_purchase"
	}
	name := ""
	if result.Proxy != nil {
		name = result.Proxy.Name
	}
	logger.Logger(ctx).WithFields(logrus.Fields{
		"action":              action,
		"tenant_id":           tenantID,
		"frp_client_proxy_id": proxyID,
		"tunnel_name":         name,
		"bytes":               bytes,
		"source":              source,
		"operator_user_id":    operatorUserID,
		"note":                note,
	}).Info("tunnel traffic quota audit")
	Dispatch(ctx, result)
	return result, nil
}

// UpdateTunnelLimits 更新带宽上限/基础配额并记录审计日志。
func UpdateTunnelLimits(ctx *app.Context, tenantID int, proxyID string, expectedVersion int64, bandwidthLimitMbps *int, quotaBytes *int64) (*dao.QuotaMutationResult, error) {
	result, err := dao.NewMutation(ctx).UpdateTunnelLimits(tenantID, proxyID, expectedVersion, bandwidthLimitMbps, quotaBytes, time.Now().UTC(), CycleDays(ctx))
	if err != nil {
		return nil, err
	}
	name := ""
	var baseQuota int64
	if result.Proxy != nil {
		name = result.Proxy.Name
		baseQuota = result.Proxy.BaseQuotaBytes
	}
	fields := logrus.Fields{
		"action":              "tunnel_quota_update",
		"tenant_id":           tenantID,
		"frp_client_proxy_id": proxyID,
		"tunnel_name":         name,
		"quota_bytes":         baseQuota,
	}
	if bandwidthLimitMbps != nil {
		fields["bandwidth_limit_mbps"] = *bandwidthLimitMbps
	}
	if quotaBytes != nil {
		fields["quota_bytes"] = *quotaBytes
	}
	logger.Logger(ctx).WithFields(fields).Info("tunnel traffic quota audit")
	Dispatch(ctx, result)
	return result, nil
}

func logTransitionAudit(ctx *app.Context, transition dao.QuotaTransition) {
	action := "quota_blocked"
	if strings.HasPrefix(strings.ToLower(transition.Kind), "recovered") {
		action = "quota_recovered"
	}
	logger.Logger(ctx).WithFields(logrus.Fields{
		"action":                     action,
		"transition":                 transition.Kind,
		"reason":                     transition.Reason,
		"tenant_id":                  transition.TenantID,
		"owner_user_id":              transition.OwnerUserID,
		"frp_client_proxy_id":        transition.ProxyID,
		"tunnel_name":                transition.TunnelName,
		"base_quota_bytes":           transition.BaseQuotaBytes,
		"quota_cycle_used_out_bytes": transition.UsedOutBytes,
		"package_balance_bytes":      transition.PackageBalanceBytes,
		"remaining_bytes":            transition.RemainingBytes,
		"delta_bytes":                transition.DeltaBytes,
		"quota_blocked":              transition.QuotaBlocked,
		"manually_stopped":           transition.ManuallyStopped,
	}).Info("tunnel traffic quota audit")
}

func scheduleTransitionEmail(ctx *app.Context, transition dao.QuotaTransition) {
	appInstance := ctx.GetApp()
	cfg := appInstance.GetConfig()
	transitionCopy := transition
	EmailDispatch(func() {
		defer func() {
			if recovered := recover(); recovered != nil {
				logger.Logger(context.Background()).WithField("panic", fmt.Sprint(recovered)).
					WithField("frp_client_proxy_id", transitionCopy.ProxyID).
					Error("traffic quota email panic recovered")
			}
		}()
		sendTransitionEmail(appInstance, cfg, transitionCopy)
	})
}

func sendTransitionEmail(appInstance app.Application, cfg conf.Config, transition dao.QuotaTransition) {
	baseCtx := app.NewContext(context.Background(), appInstance)
	baseLogger := logger.Logger(baseCtx).WithFields(logrus.Fields{
		"frp_client_proxy_id": transition.ProxyID,
		"tunnel_name":         transition.TunnelName,
		"transition":          transition.Kind,
	})
	if !cfg.App.QuotaEmailNotify {
		baseLogger.Info("traffic quota email notification disabled, skip")
		return
	}
	smtp := appInstance.GetRuntimeConfig().Smtp
	if smtp == nil || strings.TrimSpace(smtp.Host) == "" || strings.TrimSpace(smtp.FromAddress) == "" {
		baseLogger.Info("smtp is not configured, skip traffic quota email")
		return
	}
	var user struct{ Email string }
	queryCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	err := appInstance.GetDBManager().GetDefaultDB().WithContext(queryCtx).
		Table("users").Select("email").
		Where("user_id = ? AND tenant_id = ? AND deleted_at IS NULL", transition.OwnerUserID, transition.TenantID).
		Take(&user).Error
	if err != nil {
		baseLogger.WithError(err).Info("tunnel owner has no email, skip traffic quota email")
		return
	}
	email := strings.TrimSpace(user.Email)
	if email == "" {
		baseLogger.Info("tunnel owner has empty email, skip traffic quota email")
		return
	}
	subject, body := BuildQuotaEmail(transition, ConsoleBaseURL(cfg))
	sendCtx, sendCancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer sendCancel()
	if err := EmailSender(sendCtx, *smtp, email, subject, body); err != nil {
		baseLogger.WithError(err).Warn("send traffic quota email failed")
		return
	}
	baseLogger.Info("traffic quota email sent")
}

// ConsoleBaseURL 根据 Master 配置推导控制台地址，供邮件提示使用。
func ConsoleBaseURL(cfg conf.Config) string {
	if strings.TrimSpace(cfg.Master.PublicAPIURL) != "" {
		return strings.TrimRight(strings.TrimSpace(cfg.Master.PublicAPIURL), "/")
	}
	scheme := strings.TrimSpace(cfg.Master.APIScheme)
	if scheme == "" {
		scheme = "http"
	}
	host := strings.TrimSpace(cfg.Master.APIHost)
	if host == "" {
		host = strings.TrimSpace(cfg.Master.RPCHost)
	}
	if host == "" {
		host = "localhost"
	}
	if cfg.Master.APIPort > 0 {
		return fmt.Sprintf("%s://%s:%d", scheme, host, cfg.Master.APIPort)
	}
	return fmt.Sprintf("%s://%s", scheme, host)
}

func quotaReasonText(transition dao.QuotaTransition) (reason, state string) {
	switch transition.Kind {
	case trafficquota.TransitionBlocked:
		return "流量已用尽", "因每 30 天基础出站流量已用尽且流量包余额为 0，隧道已自动停用"
	case trafficquota.TransitionRecoveredPackage:
		return "流量包到账已恢复", "流量包已到账，剩余可用流量大于 0，隧道已自动恢复"
	case trafficquota.TransitionRecoveredCycle:
		return "新周期已开始已恢复", "新的 30 天周期已开始，基础额度已刷新，隧道已自动恢复"
	case trafficquota.TransitionRecoveredQuota:
		return "配额调整已恢复", "流量配额设置已调整，剩余可用流量大于 0，隧道已自动恢复"
	default:
		return transition.Reason, "隧道配额状态已更新"
	}
}

// BuildQuotaEmail 构造中文配额邮件主题与正文。
func BuildQuotaEmail(transition dao.QuotaTransition, consoleURL string) (subject, body string) {
	reason, state := quotaReasonText(transition)
	subject = fmt.Sprintf("【FRP Panel】%s - %s", reason, transition.TunnelName)
	line := func(s string) { body += s + "\r\n" }
	line("您好：")
	line("")
	line(fmt.Sprintf("隧道「%s」%s。", transition.TunnelName, state))
	line(fmt.Sprintf("原因：%s", reason))
	line(fmt.Sprintf("本周期出站用量：%s（%d 字节）", FormatBytes(transition.UsedOutBytes), transition.UsedOutBytes))
	line(fmt.Sprintf("每周期基础额度：%s", formatQuotaBytes(transition.BaseQuotaBytes)))
	line(fmt.Sprintf("流量包余额：%s（%d 字节，永久有效、可跨周期结转）", FormatBytes(transition.PackageBalanceBytes), transition.PackageBalanceBytes))
	line(fmt.Sprintf("当前剩余可用流量：%s", FormatBytes(transition.RemainingBytes)))
	if !transition.CycleEndsAt.IsZero() {
		line(fmt.Sprintf("本周期结束 / 下次重置时间：%s", transition.CycleEndsAt.UTC().Format("2006-01-02 15:04:05 MST")))
	}
	if transition.ManuallyStopped && transition.Kind != trafficquota.TransitionBlocked {
		line("提示：隧道当前为手动停用状态，配额恢复后仍需在控制台手动启动。")
	}
	if consoleURL != "" {
		line(fmt.Sprintf("提示：流量包可跨周期结转，您可登录控制台购买流量包或管理隧道：%s", consoleURL))
	} else {
		line("提示：流量包可跨周期结转，您可登录控制台购买流量包或管理隧道。")
	}
	line("")
	line("此邮件由系统自动发送，请勿直接回复。")
	return subject, body
}

func formatQuotaBytes(bytes int64) string {
	if bytes <= 0 {
		return "不限流量"
	}
	return FormatBytes(bytes)
}

// FormatBytes 将字节数格式化为人可读的 KB/MB/GB/TB 字符串。
func FormatBytes(bytes int64) string {
	if bytes < 0 {
		bytes = 0
	}
	const unit = 1024
	if bytes < unit {
		return fmt.Sprintf("%d B", bytes)
	}
	units := []string{"KB", "MB", "GB", "TB"}
	value := float64(bytes)
	index := -1
	for value >= unit && index < len(units)-1 {
		value /= unit
		index++
	}
	if value == float64(int64(value)) {
		return fmt.Sprintf("%d %s", int64(value), units[index])
	}
	return fmt.Sprintf("%.2f %s", value, units[index])
}
