package models

import (
	"encoding/json"
	"time"
)

// SystemSetting 保存一项系统设置的 JSON 值。
type SystemSetting struct {
	Key       string `gorm:"primaryKey;size:64"`
	Value     string `gorm:"type:text"`
	UpdatedAt time.Time
}

// TableName 返回系统设置表名。
func (*SystemSetting) TableName() string {
	// 1. 使用核心库中的系统设置表。
	return "system_settings"
}

// SmtpConfig 保存用于发送注册验证码的 SMTP 配置。
type SmtpConfig struct {
	Host                     string `json:"host"`
	Port                     int    `json:"port"`
	Username                 string `json:"username"`
	Password                 string `json:"password"`
	FromAddress              string `json:"from_address"`
	UseTLS                   bool   `json:"use_tls"`
	Encryption               string `json:"encryption"`
	RegisterEmailCodeEnabled *bool  `json:"register_email_code_enabled,omitempty"`
}

// RuntimeConfig 保存 Master 可以即时应用的设置。
type RuntimeConfig struct {
	ClientIPHeaders   []string          `json:"client_ip_headers"`
	AgentReleaseTag   string            `json:"agent_release_tag"`
	GeoIPDBURL        string            `json:"geoip_db_url"`
	Smtp              *SmtpConfig       `json:"smtp,omitempty"`
	General           *GeneralSettings  `json:"general,omitempty"`
	Security          *SecuritySettings `json:"security,omitempty"`
	JWTSigningKey     string            `json:"jwt_signing_key,omitempty"`
	JWTKeyVersion     int32             `json:"jwt_key_version,omitempty"`
	PermissionVersion int32             `json:"permission_version,omitempty"`
}

// Clone 返回运行时配置的独立副本。
func (c RuntimeConfig) Clone() RuntimeConfig {
	// 1. 以 JSON 往返复制配置及列表。
	data, _ := json.Marshal(c)
	var cloned RuntimeConfig
	_ = json.Unmarshal(data, &cloned)
	return cloned
}
