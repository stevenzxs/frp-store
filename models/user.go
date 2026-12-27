package models

import (
	"fmt"
	"time"

	"github.com/VaalaCat/frp-panel/defs"
	"gorm.io/gorm"
)

type User struct {
	*UserEntity
}

type UserInfo interface {
	GetUserID() int
	GetUserIDStr() string
	GetUserName() string
	GetEmail() string
	GetHashedPassword() string
	GetStatus() int
	GetRole() string
	GetRoleKey() string
	GetToken() string
	GetTenantID() int
	GetSafeUserInfo() UserEntity
	IsAdmin() bool
	Valid() bool
}

var _ UserInfo = (*UserEntity)(nil)

type UserEntity struct {
	UserID           int        `json:"user_id" gorm:"primaryKey"`
	UserName         string     `json:"user_name" gorm:"type:varchar(255);uniqueIndex;not null"`
	Password         string     `json:"password"`
	Email            string     `json:"email" gorm:"type:varchar(255);uniqueIndex;not null"`
	Status           int        `json:"status"`
	Role             string     `json:"role"`
	RoleKey          string     `json:"role_key" gorm:"column:role_key;size:64;index"`
	TenantID         int        `json:"tenant_id"`
	Token            string     `json:"token"`
	LastLoginAt      *time.Time `json:"last_login_at"`
	LoginFailedCount int        `json:"login_failed_count"`
	LockedUntil      *time.Time `json:"locked_until"`
	CreatedAt        time.Time
	UpdatedAt        time.Time
	DeletedAt        gorm.DeletedAt `gorm:"index"`

	Groups []*UserGroup `json:"groups,omitempty" gorm:"many2many:user_group_memberships;"`
}

func (u *UserEntity) GetUserID() int {
	return u.UserID
}

func (u *UserEntity) GetUserIDStr() string {
	return fmt.Sprint(u.UserID)
}

func (u *UserEntity) GetUserName() string {
	return u.UserName
}

func (u *UserEntity) GetEmail() string {
	return u.Email
}

func (u *UserEntity) GetHashedPassword() string {
	return u.Password
}

func (u *UserEntity) GetStatus() int {
	return u.Status
}

func (u *UserEntity) GetRole() string {
	return u.Role
}

func (u *UserEntity) GetRoleKey() string {
	return defs.RoleKeyForUser(u.RoleKey, u.Role)
}

func (u *UserEntity) GetTenantID() int {
	return u.TenantID
}

func (u *UserEntity) GetToken() string {
	return u.Token
}

func (u *UserEntity) GetSafeUserInfo() UserEntity {
	return UserEntity{
		UserID:   u.UserID,
		UserName: u.UserName,
		Email:    u.Email,
		Status:   u.Status,
		Role:     u.Role,
		RoleKey:  u.GetRoleKey(),
	}
}

func (u *UserEntity) Valid() bool {
	if u == nil {
		return false
	}
	if u.Status == STATUS_BANED {
		return false
	}
	return true
}

func (u *UserEntity) IsAdmin() bool {
	if u == nil {
		return false
	}
	if u.Role == defs.UserRole_Admin {
		return true
	}
	roleKey := u.GetRoleKey()
	if defs.IsAdminRoleKey(roleKey) {
		return true
	}
	// 自定义角色只要不是普通用户/访客即按管理员类角色处理。
	return roleKey != "" && roleKey != defs.RoleUser && roleKey != defs.RoleGuest
}

func (u *User) TableName() string {
	return "users"
}

func (u *UserEntity) TableName() string {
	return "users"
}
