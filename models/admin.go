package models

import (
	"time"
)

type Role struct {
	ID          int64     `gorm:"primaryKey;autoIncrement" json:"id"`
	Name        string    `gorm:"size:64;uniqueIndex;not null" json:"name"`
	Key         string    `gorm:"column:key;size:64;uniqueIndex;not null" json:"key"`
	Description string    `gorm:"type:text" json:"description"`
	Status      string    `gorm:"size:16;not null;default:'active'" json:"status"`
	IsSystem    bool      `gorm:"not null;default:false" json:"is_system"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func (*Role) TableName() string { return "roles" }

type Menu struct {
	ID         int64     `gorm:"primaryKey;autoIncrement" json:"id"`
	Name       string    `gorm:"size:128;not null" json:"name"`
	Code       string    `gorm:"size:128;not null;uniqueIndex:idx_menu_type_code" json:"code"`
	Type       string    `gorm:"size:16;not null;uniqueIndex:idx_menu_type_code" json:"type"`
	ParentCode string    `gorm:"size:128;index" json:"parent_code"`
	Path       string    `gorm:"size:256" json:"path"`
	Icon       string    `gorm:"size:64" json:"icon"`
	Sort       int32     `gorm:"not null;default:0" json:"sort"`
	Status     string    `gorm:"size:16;not null;default:'enabled'" json:"status"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

func (*Menu) TableName() string { return "menus" }

type RoleMenuPermission struct {
	RoleKey  string `gorm:"column:role_key;primaryKey;size:64" json:"role_key"`
	MenuCode string `gorm:"column:menu_code;primaryKey;size:128" json:"menu_code"`
}

func (*RoleMenuPermission) TableName() string { return "role_menu_permissions" }

type RoleButtonPermission struct {
	RoleKey        string `gorm:"column:role_key;primaryKey;size:64" json:"role_key"`
	PermissionCode string `gorm:"column:permission_code;primaryKey;size:128" json:"permission_code"`
}

func (*RoleButtonPermission) TableName() string { return "role_button_permissions" }

type UserPasswordHistory struct {
	ID           int64     `gorm:"primaryKey;autoIncrement" json:"id"`
	UserID       int64     `gorm:"index;not null" json:"user_id"`
	PasswordHash string    `gorm:"size:255;not null" json:"password_hash"`
	CreatedAt    time.Time `json:"created_at"`
}

func (*UserPasswordHistory) TableName() string { return "user_password_histories" }

type GeneralSettings struct {
	DefaultTheme string `json:"default_theme"`
	ShowFooter   bool   `json:"show_footer"`
	Watermark    bool   `json:"watermark"`
}

type SecuritySettings struct {
	TwoFactorEnabled  bool  `json:"two_factor_enabled"`
	LastKeyRotatedAt  int64 `json:"last_key_rotated_at"`
	KeyRotationDays   int32 `json:"key_rotation_days"`
	LoginFailureLimit int32 `json:"login_failure_limit"`
	LoginLockMinutes  int32 `json:"login_lock_minutes"`
}

func DefaultGeneralSettings() GeneralSettings {
	return GeneralSettings{DefaultTheme: "light", ShowFooter: true, Watermark: false}
}

func DefaultSecuritySettings() SecuritySettings {
	return SecuritySettings{
		TwoFactorEnabled:  false,
		LastKeyRotatedAt:  0,
		KeyRotationDays:   90,
		LoginFailureLimit: 5,
		LoginLockMinutes:  15,
	}
}
