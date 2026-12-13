package models

import "time"

// EmailVerificationCode 保存注册邮箱验证码的哈希与限频状态。
type EmailVerificationCode struct {
	Email      string    `gorm:"primaryKey;size:255"`
	CodeHash   string    `gorm:"type:varchar(64);not null"`
	ExpiresAt  time.Time `gorm:"not null"`
	Attempts   int       `gorm:"not null;default:0"`
	LastSentAt time.Time `gorm:"not null"`
	CreatedAt  time.Time
}

func (*EmailVerificationCode) TableName() string { return "email_verification_codes" }
