package admin

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/mail"
	"strings"
	"time"

	"github.com/VaalaCat/frp-panel/models"
	"github.com/VaalaCat/frp-panel/pb"
	"github.com/VaalaCat/frp-panel/services/app"
	"github.com/VaalaCat/frp-panel/services/dao"
	"github.com/VaalaCat/frp-panel/services/mailer"
)

// TestEmailSender 允许测试替换测试邮件发送实现，避免真正联网。
var TestEmailSender = mailer.SendTestEmail

func effectiveGeneral(cfg models.RuntimeConfig) models.GeneralSettings {
	if cfg.General == nil {
		return models.DefaultGeneralSettings()
	}
	out := *cfg.General
	if out.DefaultTheme != "dark" && out.DefaultTheme != "system" {
		out.DefaultTheme = "light"
	}
	return out
}

func effectiveSecurity(cfg models.RuntimeConfig) models.SecuritySettings {
	if cfg.Security == nil {
		return models.DefaultSecuritySettings()
	}
	out := *cfg.Security
	if out.KeyRotationDays <= 0 {
		out.KeyRotationDays = 90
	}
	if out.LoginFailureLimit <= 0 {
		out.LoginFailureLimit = 5
	}
	if out.LoginLockMinutes <= 0 {
		out.LoginLockMinutes = 15
	}
	return out
}

func normalizeSmtpEncryption(smtp *models.SmtpConfig) string {
	if smtp != nil {
		switch strings.ToLower(strings.TrimSpace(smtp.Encryption)) {
		case "ssl_tls", "starttls", "none":
			return strings.ToLower(strings.TrimSpace(smtp.Encryption))
		}
	}
	return "ssl_tls"
}

func effectiveRegisterEmailCodeEnabled(smtp *models.SmtpConfig) bool {
	if smtp == nil || smtp.RegisterEmailCodeEnabled == nil {
		return true
	}
	return *smtp.RegisterEmailCodeEnabled
}

func effectiveSmtpPort(smtp *models.SmtpConfig) int32 {
	if smtp == nil || smtp.Port == 0 {
		return 465
	}
	return int32(smtp.Port)
}

func buildAdminSettingsResponse(cfg models.RuntimeConfig) *pb.AdminSettingsResponse {
	general := effectiveGeneral(cfg)
	security := effectiveSecurity(cfg)
	smtp := cfg.Smtp
	resp := &pb.AdminSettingsResponse{
		Status: okStatus(),
		General: &pb.AdminGeneralSettings{
			DefaultTheme: general.DefaultTheme,
			ShowFooter:   general.ShowFooter,
			Watermark:    general.Watermark,
		},
		Email: &pb.AdminEmailSettings{
			SmtpHost:                 "",
			SmtpPort:                 effectiveSmtpPort(smtp),
			FromEmail:                "",
			AuthCode:                 "",
			AuthCodeConfigured:       smtp != nil && smtp.Password != "",
			Encryption:               normalizeSmtpEncryption(smtp),
			RegisterEmailCodeEnabled: effectiveRegisterEmailCodeEnabled(smtp),
		},
		Security: &pb.AdminSecuritySettings{
			TwoFactorEnabled:  security.TwoFactorEnabled,
			LastKeyRotatedAt:  security.LastKeyRotatedAt,
			KeyRotationDays:   security.KeyRotationDays,
			LoginFailureLimit: security.LoginFailureLimit,
			LoginLockMinutes:  security.LoginLockMinutes,
		},
	}
	if smtp != nil {
		resp.Email.SmtpHost = smtp.Host
		resp.Email.FromEmail = smtp.FromAddress
	}
	return resp
}

// GetAdminSettings 返回管理后台系统设置，授权码永不回显。
func GetAdminSettings(ctx *app.Context, _ *pb.GetAdminSettingsRequest) (*pb.AdminSettingsResponse, error) {
	return buildAdminSettingsResponse(ctx.GetApp().GetRuntimeConfig()), nil
}

func validateEncryption(value string) bool {
	return value == "ssl_tls" || value == "starttls" || value == "none"
}

// UpdateAdminSettings 按变更段校验权限并保存系统设置，立即热生效。
func UpdateAdminSettings(ctx *app.Context, req *pb.UpdateAdminSettingsRequest) (*pb.AdminSettingsResponse, error) {
	currentCfg := ctx.GetApp().GetRuntimeConfig()
	currentGeneral := effectiveGeneral(currentCfg)
	currentSecurity := effectiveSecurity(currentCfg)

	currentSmtp := models.SmtpConfig{
		Port:                     int(effectiveSmtpPort(currentCfg.Smtp)),
		Encryption:               normalizeSmtpEncryption(currentCfg.Smtp),
		RegisterEmailCodeEnabled: boolPtr(effectiveRegisterEmailCodeEnabled(currentCfg.Smtp)),
	}
	if currentCfg.Smtp != nil {
		currentSmtp = *currentCfg.Smtp
		currentSmtp.Port = int(effectiveSmtpPort(currentCfg.Smtp))
		currentSmtp.Encryption = normalizeSmtpEncryption(currentCfg.Smtp)
		regEnabled := effectiveRegisterEmailCodeEnabled(currentCfg.Smtp)
		currentSmtp.RegisterEmailCodeEnabled = &regEnabled
	}

	candidateGeneral := currentGeneral
	generalChanged := false
	if req.GetGeneral() != nil {
		input := req.GetGeneral()
		theme := strings.ToLower(strings.TrimSpace(input.GetDefaultTheme()))
		if theme == "" {
			theme = currentGeneral.DefaultTheme
		}
		if theme != "light" && theme != "dark" && theme != "system" {
			return nil, invalidErr("default_theme must be light, dark or system")
		}
		candidateGeneral = models.GeneralSettings{
			DefaultTheme: theme,
			ShowFooter:   input.GetShowFooter(),
			Watermark:    input.GetWatermark(),
		}
		generalChanged = candidateGeneral != currentGeneral
	}

	candidateSmtp := currentSmtp
	emailChanged := false
	if req.GetEmail() != nil {
		input := req.GetEmail()
		host := strings.TrimSpace(input.GetSmtpHost())
		port := int(input.GetSmtpPort())
		if port == 0 {
			port = 465
		}
		if port < 1 || port > 65535 {
			return nil, invalidErr("smtp_port must be between 1 and 65535")
		}
		from := strings.TrimSpace(input.GetFromEmail())
		if host != "" && (from == "" || !strings.Contains(from, "@")) {
			return nil, invalidErr("from_email is required and must be valid when smtp_host is set")
		}
		if from != "" && !strings.Contains(from, "@") {
			return nil, invalidErr("invalid from_email")
		}
		encryption := strings.ToLower(strings.TrimSpace(input.GetEncryption()))
		if encryption == "" {
			encryption = "ssl_tls"
		}
		if !validateEncryption(encryption) {
			return nil, invalidErr("encryption must be ssl_tls, starttls or none")
		}
		authCode := input.GetAuthCode()
		registerEnabled := input.GetRegisterEmailCodeEnabled()

		currentEmail := buildAdminSettingsResponse(currentCfg).GetEmail()
		candidateSmtp.Host = host
		candidateSmtp.Port = port
		candidateSmtp.FromAddress = from
		candidateSmtp.Encryption = encryption
		candidateSmtp.UseTLS = encryption == "ssl_tls"
		candidateSmtp.RegisterEmailCodeEnabled = boolPtr(registerEnabled)
		if strings.TrimSpace(authCode) != "" {
			candidateSmtp.Password = authCode
		}
		if strings.TrimSpace(candidateSmtp.Username) == "" && from != "" {
			candidateSmtp.Username = from
		}
		emailChanged = host != currentEmail.GetSmtpHost() ||
			int32(port) != currentEmail.GetSmtpPort() ||
			from != currentEmail.GetFromEmail() ||
			encryption != currentEmail.GetEncryption() ||
			registerEnabled != currentEmail.GetRegisterEmailCodeEnabled() ||
			strings.TrimSpace(authCode) != ""
	}

	candidateSecurity := currentSecurity
	securityChanged := false
	if req.GetSecurity() != nil {
		input := req.GetSecurity()
		candidateSecurity.TwoFactorEnabled = input.GetTwoFactorEnabled()
		rawKeyDays, rawFailureLimit, rawLockMinutes := input.GetKeyRotationDays(), input.GetLoginFailureLimit(), input.GetLoginLockMinutes()
		if rawKeyDays != 0 || rawFailureLimit != 0 || rawLockMinutes != 0 {
			if rawKeyDays < 1 || rawKeyDays > 3650 {
				return nil, invalidErr("key_rotation_days must be between 1 and 3650")
			}
			if rawFailureLimit < 1 || rawFailureLimit > 100 {
				return nil, invalidErr("login_failure_limit must be between 1 and 100")
			}
			if rawLockMinutes < 1 || rawLockMinutes > 1440 {
				return nil, invalidErr("login_lock_minutes must be between 1 and 1440")
			}
			candidateSecurity.KeyRotationDays = rawKeyDays
			candidateSecurity.LoginFailureLimit = rawFailureLimit
			candidateSecurity.LoginLockMinutes = rawLockMinutes
		}
		// 密钥轮换时间仅由 rotate-key 更新，忽略请求中的值。
		candidateSecurity.LastKeyRotatedAt = currentSecurity.LastKeyRotatedAt
		securityChanged = candidateSecurity.TwoFactorEnabled != currentSecurity.TwoFactorEnabled ||
			candidateSecurity.KeyRotationDays != currentSecurity.KeyRotationDays ||
			candidateSecurity.LoginFailureLimit != currentSecurity.LoginFailureLimit ||
			candidateSecurity.LoginLockMinutes != currentSecurity.LoginLockMinutes
	}

	// 启用 2FA 前必须已配置 SMTP 主机与发件邮箱。
	if candidateSecurity.TwoFactorEnabled {
		if strings.TrimSpace(candidateSmtp.Host) == "" || strings.TrimSpace(candidateSmtp.FromAddress) == "" ||
			!strings.Contains(candidateSmtp.FromAddress, "@") {
			return nil, invalidErr("SMTP must be configured before enabling two-factor authentication")
		}
	}

	if generalChanged || securityChanged {
		if err := requireAdminPermission(ctx, "system:setting:update-general"); err != nil {
			return nil, err
		}
	}
	if emailChanged {
		if err := requireAdminPermission(ctx, "system:setting:update-email"); err != nil {
			return nil, err
		}
	}

	updatedCfg := currentCfg.Clone()
	if req.GetGeneral() != nil {
		general := candidateGeneral
		updatedCfg.General = &general
	}
	if req.GetSecurity() != nil {
		security := candidateSecurity
		updatedCfg.Security = &security
	}
	if req.GetEmail() != nil {
		if strings.TrimSpace(candidateSmtp.Host) == "" {
			updatedCfg.Smtp = nil
		} else {
			smtpCopy := candidateSmtp
			updatedCfg.Smtp = &smtpCopy
		}
	}
	if err := dao.NewMutation(ctx).SaveRuntimeConfig(ctx.GetCtx(), updatedCfg); err != nil {
		return nil, err
	}
	ctx.GetApp().SetRuntimeConfig(updatedCfg)
	return buildAdminSettingsResponse(updatedCfg), nil
}

func boolPtr(v bool) *bool {
	return &v
}

// TestAdminEmail 使用已保存的 SMTP 配置发送测试邮件。
func TestAdminEmail(ctx *app.Context, req *pb.TestAdminEmailRequest) (*pb.TestAdminEmailResponse, error) {
	if err := requireAdminPermission(ctx, "system:setting:test-email"); err != nil {
		return nil, err
	}
	to := strings.TrimSpace(req.GetTo())
	if to == "" {
		user := currentUser(ctx)
		if user != nil {
			to = strings.TrimSpace(user.GetEmail())
		}
	}
	if to == "" {
		return nil, invalidErr("recipient email is required")
	}
	parsed, err := mail.ParseAddress(to)
	if err != nil || parsed.Address != to || !strings.Contains(to, "@") {
		return nil, invalidErr("invalid recipient email address")
	}
	smtpCfg := ctx.GetApp().GetRuntimeConfig().Smtp
	if smtpCfg == nil || strings.TrimSpace(smtpCfg.Host) == "" || strings.TrimSpace(smtpCfg.FromAddress) == "" {
		return nil, invalidErr("smtp is not configured")
	}
	if err := TestEmailSender(ctx.GetCtx(), *smtpCfg, to); err != nil {
		return nil, fmt.Errorf("failed to send test email: %w", err)
	}
	return &pb.TestAdminEmailResponse{
		Status:  okStatus(),
		Message: "test email sent to " + to,
	}, nil
}

// RotateAdminKey 生成新密钥并递增 JWT 密钥版本，使旧会话立即失效。
func RotateAdminKey(ctx *app.Context, _ *pb.RotateAdminKeyRequest) (*pb.RotateAdminKeyResponse, error) {
	if err := requireAdminPermission(ctx, "system:setting:rotate-key"); err != nil {
		return nil, err
	}
	newKey, err := randomHex(32)
	if err != nil {
		return nil, err
	}
	digest := sha256.Sum256([]byte(newKey))
	signingKey := hex.EncodeToString(digest[:])
	now := time.Now().UnixMilli()

	updatedCfg := ctx.GetApp().GetRuntimeConfig().Clone()
	security := effectiveSecurity(updatedCfg)
	security.LastKeyRotatedAt = now
	updatedCfg.Security = &security
	updatedCfg.JWTSigningKey = signingKey
	version := updatedCfg.JWTKeyVersion
	if version < 1 {
		version = 1
	}
	updatedCfg.JWTKeyVersion = version + 1
	if err := dao.NewMutation(ctx).SaveRuntimeConfig(ctx.GetCtx(), updatedCfg); err != nil {
		return nil, err
	}
	ctx.GetApp().SetRuntimeConfig(updatedCfg)
	return &pb.RotateAdminKeyResponse{
		Status:    okStatus(),
		NewKey:    newKey,
		RotatedAt: now,
	}, nil
}
