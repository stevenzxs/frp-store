package dao

import (
	"context"
	"encoding/json"

	"github.com/VaalaCat/frp-panel/models"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	clientIPHeadersSettingKey = "client_ip_headers"
	agentReleaseTagSettingKey = "agent_release_tag"
	geoIPDBURLSettingKey      = "geoip_db_url"
	smtpConfigSettingKey      = "smtp_config"
	generalSettingsKey        = "general_settings"
	securitySettingsKey       = "security_settings"
	jwtSigningKeySettingKey   = "jwt_signing_key"
	jwtKeyVersionSettingKey   = "jwt_key_version"
	permissionVersionKey      = "permission_version"
)

// SystemSettingQuery 读取系统设置。
type SystemSettingQuery interface {
	// GetRuntimeConfig 加载运行时配置。
	GetRuntimeConfig(ctx context.Context) (cfg models.RuntimeConfig, err error)
}

// SystemSettingMutation 写入系统设置。
type SystemSettingMutation interface {
	// SaveRuntimeConfig 保存运行时配置。
	SaveRuntimeConfig(ctx context.Context, cfg models.RuntimeConfig) (err error)
}

type systemSettingQuery struct{ *queryImpl }
type systemSettingMutation struct{ *mutationImpl }

// GetRuntimeConfig 读取并解码运行时设置。
func (q *systemSettingQuery) GetRuntimeConfig(ctx context.Context) (models.RuntimeConfig, error) {
	// 1. 一次查询读取已知设置。
	var rows []models.SystemSetting
	if err := q.db().WithContext(ctx).Where(clause.IN{
		Column: clause.Column{Name: "key"},
		Values: []any{clientIPHeadersSettingKey, agentReleaseTagSettingKey, geoIPDBURLSettingKey, smtpConfigSettingKey, generalSettingsKey, securitySettingsKey, jwtSigningKeySettingKey, jwtKeyVersionSettingKey, permissionVersionKey},
	}).Find(&rows).Error; err != nil {
		return models.RuntimeConfig{}, err
	}

	// 2. 独立解码每个设置，损坏的值使用零值。
	var cfg models.RuntimeConfig
	for _, row := range rows {
		var err error
		switch row.Key {
		case clientIPHeadersSettingKey:
			var headers []string
			if err = json.Unmarshal([]byte(row.Value), &headers); err == nil {
				cfg.ClientIPHeaders = headers
			}
		case agentReleaseTagSettingKey:
			err = json.Unmarshal([]byte(row.Value), &cfg.AgentReleaseTag)
		case geoIPDBURLSettingKey:
			err = json.Unmarshal([]byte(row.Value), &cfg.GeoIPDBURL)
		case smtpConfigSettingKey:
			var smtp models.SmtpConfig
			if err = json.Unmarshal([]byte(row.Value), &smtp); err == nil {
				cfg.Smtp = &smtp
			}
		case generalSettingsKey:
			var general models.GeneralSettings
			if err = json.Unmarshal([]byte(row.Value), &general); err == nil {
				cfg.General = &general
			}
		case securitySettingsKey:
			var security models.SecuritySettings
			if err = json.Unmarshal([]byte(row.Value), &security); err == nil {
				cfg.Security = &security
			}
		case jwtSigningKeySettingKey:
			err = json.Unmarshal([]byte(row.Value), &cfg.JWTSigningKey)
		case jwtKeyVersionSettingKey:
			err = json.Unmarshal([]byte(row.Value), &cfg.JWTKeyVersion)
		case permissionVersionKey:
			err = json.Unmarshal([]byte(row.Value), &cfg.PermissionVersion)
		}
		if err != nil {
			q.ctx.Logger().WithError(err).WithField("key", row.Key).Warn("cannot decode system setting")
		}
	}
	return cfg, nil
}

// SaveRuntimeConfig 编码并保存运行时设置。
func (m *systemSettingMutation) SaveRuntimeConfig(ctx context.Context, cfg models.RuntimeConfig) error {
	// 1. 将各项设置分别编码为 JSON。
	headers, err := json.Marshal(cfg.ClientIPHeaders)
	if err != nil {
		return err
	}
	tag, err := json.Marshal(cfg.AgentReleaseTag)
	if err != nil {
		return err
	}
	geoIPDBURL, err := json.Marshal(cfg.GeoIPDBURL)
	if err != nil {
		return err
	}

	// 2. 在同一个事务中插入或更新设置；未配置 SMTP 时移除旧配置。
	return m.ctx.GetApp().GetDBManager().GetDefaultDB().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		rows := []models.SystemSetting{
			{Key: clientIPHeadersSettingKey, Value: string(headers)},
			{Key: agentReleaseTagSettingKey, Value: string(tag)},
			{Key: geoIPDBURLSettingKey, Value: string(geoIPDBURL)},
		}
		var clearKeys []string
		if cfg.General != nil {
			encoded, err := json.Marshal(cfg.General)
			if err != nil {
				return err
			}
			rows = append(rows, models.SystemSetting{Key: generalSettingsKey, Value: string(encoded)})
		} else {
			clearKeys = append(clearKeys, generalSettingsKey)
		}
		if cfg.Security != nil {
			encoded, err := json.Marshal(cfg.Security)
			if err != nil {
				return err
			}
			rows = append(rows, models.SystemSetting{Key: securitySettingsKey, Value: string(encoded)})
		} else {
			clearKeys = append(clearKeys, securitySettingsKey)
		}
		if cfg.JWTSigningKey != "" {
			encoded, err := json.Marshal(cfg.JWTSigningKey)
			if err != nil {
				return err
			}
			rows = append(rows, models.SystemSetting{Key: jwtSigningKeySettingKey, Value: string(encoded)})
		} else {
			clearKeys = append(clearKeys, jwtSigningKeySettingKey)
		}
		if cfg.JWTKeyVersion > 0 {
			encoded, err := json.Marshal(cfg.JWTKeyVersion)
			if err != nil {
				return err
			}
			rows = append(rows, models.SystemSetting{Key: jwtKeyVersionSettingKey, Value: string(encoded)})
		} else {
			clearKeys = append(clearKeys, jwtKeyVersionSettingKey)
		}
		if cfg.PermissionVersion > 0 {
			encoded, err := json.Marshal(cfg.PermissionVersion)
			if err != nil {
				return err
			}
			rows = append(rows, models.SystemSetting{Key: permissionVersionKey, Value: string(encoded)})
		} else {
			clearKeys = append(clearKeys, permissionVersionKey)
		}
		if cfg.Smtp != nil && cfg.Smtp.Host != "" {
			encoded, err := json.Marshal(cfg.Smtp)
			if err != nil {
				return err
			}
			rows = append(rows, models.SystemSetting{Key: smtpConfigSettingKey, Value: string(encoded)})
		} else {
			clearKeys = append(clearKeys, smtpConfigSettingKey)
		}
		if len(clearKeys) > 0 {
			if err := tx.Where("key IN ?", clearKeys).Delete(&models.SystemSetting{}).Error; err != nil {
				return err
			}
		}
		return tx.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "key"}},
			DoUpdates: clause.AssignmentColumns([]string{"value", "updated_at"}),
		}).Create(&rows).Error
	})
}
