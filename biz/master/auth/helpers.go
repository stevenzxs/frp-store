package auth

import (
	"fmt"
	"strings"

	"github.com/VaalaCat/frp-panel/conf"
	"github.com/VaalaCat/frp-panel/models"
	"github.com/VaalaCat/frp-panel/services/app"
)

func runtimeSecurity(c *app.Context) models.SecuritySettings {
	cfg := c.GetApp().GetRuntimeConfig().Security
	if cfg == nil {
		return models.DefaultSecuritySettings()
	}
	out := *cfg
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

func runtimeGeneral(c *app.Context) models.GeneralSettings {
	cfg := c.GetApp().GetRuntimeConfig().General
	if cfg == nil {
		return models.DefaultGeneralSettings()
	}
	out := *cfg
	if out.DefaultTheme != "dark" && out.DefaultTheme != "system" {
		out.DefaultTheme = "light"
	}
	return out
}

func smtpConfigured(c *app.Context) bool {
	smtp := c.GetApp().GetRuntimeConfig().Smtp
	return smtp != nil && strings.TrimSpace(smtp.Host) != "" && strings.TrimSpace(smtp.FromAddress) != ""
}

func registerEmailCodeRequired(c *app.Context, userCount int64) bool {
	if userCount == 0 {
		// 首次初始化管理员默认无需邮箱验证码；仅当显式开启配置开关时强制校验。
		return c.GetApp().GetConfig().App.RequireEmailCodeForFirstAdmin
	}
	smtp := c.GetApp().GetRuntimeConfig().Smtp
	return smtp == nil || smtp.RegisterEmailCodeEnabled == nil || *smtp.RegisterEmailCodeEnabled
}

func validatePasswordPolicy(password string) error {
	if len(password) < 8 {
		return fmt.Errorf("password must be at least 8 characters")
	}
	hasLetter, hasDigit := false, false
	for _, r := range password {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z':
			hasLetter = true
		case r >= '0' && r <= '9':
			hasDigit = true
		}
	}
	if !hasLetter || !hasDigit {
		return fmt.Errorf("password must contain letters and digits")
	}
	return nil
}

func isAdminUserInfo(user models.UserInfo) bool {
	if user == nil {
		return false
	}
	return user.IsAdmin()
}

func jwtSecret(c *app.Context) string {
	return conf.ActiveJWTSecret(c.GetApp().GetConfig(), c.GetApp().GetRuntimeConfig().JWTSigningKey)
}

func jwtKeyVersion(c *app.Context) int32 {
	version := c.GetApp().GetRuntimeConfig().JWTKeyVersion
	if version < 1 {
		version = 1
	}
	return version
}
