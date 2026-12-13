package dao

import (
	"errors"
	"fmt"
	"time"

	"github.com/VaalaCat/frp-panel/models"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type UserDomainQuery interface {
	GetConsoleDomain(models.UserInfo, string) (*models.UserDomain, error)
	ListConsoleDomains(models.UserInfo) ([]*models.UserDomain, error)
	FindActiveConsoleDomain(tenantID int, hostname string, now time.Time) (*models.UserDomain, error)
}

type UserDomainMutation interface {
	UpsertConsoleDomain(models.UserInfo, string, string, time.Time) (*models.UserDomain, error)
	UpdateConsoleDomainVerify(tx *gorm.DB, user models.UserInfo, id, status, errMsg string, now time.Time) error
	DeleteConsoleDomain(models.UserInfo, string) error
}

type userDomainQuery struct{ *queryImpl }
type userDomainMutation struct{ *mutationImpl }

func newUserDomainQuery(base *queryImpl) UserDomainQuery          { return &userDomainQuery{base} }
func newUserDomainMutation(base *mutationImpl) UserDomainMutation { return &userDomainMutation{base} }

func (q *userDomainQuery) GetConsoleDomain(user models.UserInfo, id string) (*models.UserDomain, error) {
	if user == nil || !user.Valid() || id == "" {
		return nil, fmt.Errorf("invalid console domain query")
	}
	var domain models.UserDomain
	if err := applyOwnerScope(q.db().WithContext(requestDBContext(q.ctx)), user).
		Where("domain_id = ?", id).First(&domain).Error; err != nil {
		return nil, err
	}
	return &domain, nil
}

func (q *userDomainQuery) ListConsoleDomains(user models.UserInfo) ([]*models.UserDomain, error) {
	if user == nil || !user.Valid() {
		return nil, fmt.Errorf("invalid console domain list user")
	}
	var domains []*models.UserDomain
	err := applyOwnerScope(q.db().WithContext(requestDBContext(q.ctx)).Model(&models.UserDomain{}), user).
		Order("hostname ASC").Find(&domains).Error
	return domains, err
}

func (q *userDomainQuery) FindActiveConsoleDomain(tenantID int, hostname string, now time.Time) (*models.UserDomain, error) {
	var domain models.UserDomain
	err := q.db().WithContext(requestDBContext(q.ctx)).
		Where("tenant_id = ? AND hostname = ?", tenantID, hostname).
		Where("bound_proxy_id IS NOT NULL OR verify_status = ? OR txt_expires_at > ?", models.DomainVerifyVerified, now).
		First(&domain).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &domain, err
}

func (m *userDomainMutation) UpsertConsoleDomain(user models.UserInfo, rawHostname, token string, now time.Time) (*models.UserDomain, error) {
	hostname, err := models.NormalizeConsoleHostname(rawHostname)
	if err != nil {
		return nil, err
	}
	if user == nil || !user.Valid() || token == "" {
		return nil, fmt.Errorf("invalid console domain upsert")
	}
	db := m.ctx.GetApp().GetDBManager().GetDefaultDB().WithContext(requestDBContext(m.ctx))
	var saved *models.UserDomain
	err = db.Transaction(func(tx *gorm.DB) error {
		var existing models.UserDomain
		findErr := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("tenant_id = ? AND hostname = ?", user.GetTenantID(), hostname).First(&existing).Error
		switch {
		case findErr == nil:
			if existing.BoundProxyID != nil || existing.VerifyStatus == models.DomainVerifyVerified || existing.TxtExpiresAt.After(now) {
				if existing.OwnerUserID != user.GetUserID() {
					return fmt.Errorf("hostname is already claimed by another user")
				}
				if existing.VerifyStatus == models.DomainVerifyVerified || existing.BoundProxyID != nil {
					saved = &existing
					return nil
				}
			}
			updates := map[string]any{
				"owner_user_id":     user.GetUserID(),
				"verify_status":     models.DomainVerifyPending,
				"txt_token":         token,
				"txt_expires_at":    now.Add(24 * time.Hour),
				"verified_at":       nil,
				"last_check_status": "unchecked",
				"last_checked_at":   nil,
				"last_error":        "",
			}
			if err := tx.Model(&existing).Updates(updates).Error; err != nil {
				return err
			}
			saved = &existing
			return tx.First(&existing, "domain_id = ?", existing.DomainID).Error
		case errors.Is(findErr, gorm.ErrRecordNotFound):
			record := &models.UserDomain{
				DomainID: uuid.NewString(), TenantID: user.GetTenantID(), OwnerUserID: user.GetUserID(),
				Hostname: hostname, VerifyStatus: models.DomainVerifyPending, TxtToken: token,
				TxtExpiresAt: now.Add(24 * time.Hour), LastCheckStatus: "unchecked",
			}
			if err := tx.Create(record).Error; err != nil {
				return err
			}
			saved = record
			return nil
		default:
			return findErr
		}
	})
	if err != nil {
		return nil, err
	}
	return saved, nil
}

func (m *userDomainMutation) UpdateConsoleDomainVerify(tx *gorm.DB, user models.UserInfo, id, status, errMsg string, now time.Time) error {
	if tx == nil {
		tx = m.ctx.GetApp().GetDBManager().GetDefaultDB().WithContext(requestDBContext(m.ctx))
	}
	updates := map[string]any{"last_checked_at": now, "last_error": errMsg}
	if status == models.DomainVerifyVerified {
		updates["verify_status"] = models.DomainVerifyVerified
		updates["verified_at"] = now
		updates["last_error"] = ""
	} else {
		updates["verify_status"] = models.DomainVerifyFailed
	}
	return applyOwnerScope(tx.Model(&models.UserDomain{}), user).Where("domain_id = ?", id).Updates(updates).Error
}

func clearUserDomainsForProxies(tx *gorm.DB, tenantID int, proxyIDs []string) error {
	if len(proxyIDs) == 0 {
		return nil
	}
	return tx.Model(&models.UserDomain{}).
		Where("tenant_id = ? AND bound_proxy_id IN ?", tenantID, proxyIDs).
		Update("bound_proxy_id", nil).Error
}

func (m *userDomainMutation) DeleteConsoleDomain(user models.UserInfo, id string) error {
	if user == nil || !user.Valid() || id == "" {
		return fmt.Errorf("invalid console domain deletion")
	}
	db := m.ctx.GetApp().GetDBManager().GetDefaultDB().WithContext(requestDBContext(m.ctx))
	result := applyOwnerScope(db, user).Where("domain_id = ? AND bound_proxy_id IS NULL", id).Delete(&models.UserDomain{})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected > 0 {
		return nil
	}
	// 区分不存在/无权访问与已绑定域名，保留原有错误语义。
	if _, err := NewQuery(m.ctx).GetConsoleDomain(user, id); err != nil {
		return err
	}
	return fmt.Errorf("domain is still bound to a tunnel; delete the tunnel first")
}
