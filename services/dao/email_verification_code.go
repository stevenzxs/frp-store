package dao

import (
	"errors"
	"strings"
	"time"

	"github.com/VaalaCat/frp-panel/models"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const maxEmailCodeAttempts = 5

var (
	ErrEmailCodeCooldown = errors.New("email verification code sent too frequently")
	ErrEmailCodeInvalid  = errors.New("invalid or expired email verification code")
)

type EmailCodeQuery interface {
	HasActiveEmailCode(email string, cooldown time.Duration, now time.Time) (bool, error)
}

type EmailCodeMutation interface {
	SaveEmailCode(email, codeHash string, ttl, cooldown time.Duration, now time.Time) error
	ConsumeEmailCode(email, codeHash string, now time.Time) error
}

type emailCodeQuery struct{ *queryImpl }
type emailCodeMutation struct{ *mutationImpl }

func newEmailCodeQuery(base *queryImpl) EmailCodeQuery          { return &emailCodeQuery{base} }
func newEmailCodeMutation(base *mutationImpl) EmailCodeMutation { return &emailCodeMutation{base} }

func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

func (q *emailCodeQuery) HasActiveEmailCode(email string, cooldown time.Duration, now time.Time) (bool, error) {
	var row models.EmailVerificationCode
	err := q.db().WithContext(requestDBContext(q.ctx)).
		Where("email = ? AND last_sent_at > ?", normalizeEmail(email), now.Add(-cooldown)).
		First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return false, nil
	}
	return err == nil, err
}

func (m *emailCodeMutation) SaveEmailCode(email, codeHash string, ttl, cooldown time.Duration, now time.Time) error {
	db := m.ctx.GetApp().GetDBManager().GetDefaultDB().WithContext(requestDBContext(m.ctx))
	email = normalizeEmail(email)
	return db.Transaction(func(tx *gorm.DB) error {
		var row models.EmailVerificationCode
		err := tx.Where("email = ?", email).First(&row).Error
		if err == nil && now.Sub(row.LastSentAt) < cooldown {
			return ErrEmailCodeCooldown
		}
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		record := models.EmailVerificationCode{
			Email:      email,
			CodeHash:   codeHash,
			ExpiresAt:  now.Add(ttl),
			Attempts:   0,
			LastSentAt: now,
		}
		return tx.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "email"}},
			DoUpdates: clause.AssignmentColumns([]string{"code_hash", "expires_at", "attempts", "last_sent_at"}),
		}).Create(&record).Error
	})
}

func (m *emailCodeMutation) ConsumeEmailCode(email, codeHash string, now time.Time) error {
	db := m.ctx.GetApp().GetDBManager().GetDefaultDB().WithContext(requestDBContext(m.ctx))
	email = normalizeEmail(email)
	// 错误次数需要在事务内提交，不能在回调里返回业务错误触发回滚。
	committed := false
	err := db.Transaction(func(tx *gorm.DB) error {
		var row models.EmailVerificationCode
		if err := tx.Where("email = ?", email).First(&row).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil
			}
			return err
		}
		if now.After(row.ExpiresAt) || row.Attempts >= maxEmailCodeAttempts {
			return nil
		}
		if row.CodeHash != codeHash {
			return tx.Model(&row).UpdateColumn("attempts", row.Attempts+1).Error
		}
		committed = true
		return tx.Delete(&row).Error
	})
	if err != nil {
		return err
	}
	if !committed {
		return ErrEmailCodeInvalid
	}
	return nil
}
