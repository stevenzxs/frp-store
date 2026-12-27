package user

import (
	"errors"
	"fmt"
	"time"

	"github.com/VaalaCat/frp-panel/common"
	"github.com/VaalaCat/frp-panel/models"
	"github.com/VaalaCat/frp-panel/pb"
	"github.com/VaalaCat/frp-panel/services/app"
	"github.com/VaalaCat/frp-panel/utils"
	"gorm.io/gorm"
)

var (
	errCurrentPasswordMismatch = errors.New("current password is incorrect")
	errWeakNewPassword         = errors.New("new password must be at least 8 characters and contain letters and digits")
)

// ChangePasswordHandler 处理用户自助修改密码，走双协议响应。
func ChangePasswordHandler(c *app.Context, req *pb.ChangePasswordRequest) (*pb.ChangePasswordResponse, error) {
	userInfo := common.GetUserInfo(c)
	if userInfo == nil || !userInfo.Valid() {
		return nil, &app.RespError{Code: pb.RespCode_RESP_CODE_UNAUTHORIZED, Message: "invalid authorization"}
	}
	if !utils.CheckPasswordHash(req.GetCurrentPassword(), userInfo.GetHashedPassword()) {
		return nil, errCurrentPasswordMismatch
	}
	newPassword := req.GetNewPassword()
	if err := ValidateUserPasswordPolicy(newPassword); err != nil {
		return nil, errWeakNewPassword
	}
	hashed, err := utils.HashPassword(newPassword)
	if err != nil {
		return nil, err
	}
	db := c.GetApp().GetDBManager().GetDefaultDB().WithContext(c.GetCtx())
	err = db.Transaction(func(tx *gorm.DB) error {
		oldHash := userInfo.GetHashedPassword()
		if tx.Migrator().HasTable(&models.UserPasswordHistory{}) {
			if err := RecordPasswordHistory(tx, userInfo.GetUserID(), oldHash); err != nil {
				return err
			}
		}
		return tx.Model(&models.User{}).Where("user_id = ?", userInfo.GetUserID()).Update("password", hashed).Error
	})
	if err != nil {
		return nil, err
	}
	return &pb.ChangePasswordResponse{
		Status: &pb.Status{Code: pb.RespCode_RESP_CODE_SUCCESS, Message: "ok"},
	}, nil
}

// ValidateUserPasswordPolicy 校验新密码至少 8 位且同时包含字母与数字。
func ValidateUserPasswordPolicy(password string) error {
	if len(password) < 8 {
		return errWeakNewPassword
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
		return errWeakNewPassword
	}
	return nil
}

// RecordPasswordHistory 保存最近三条历史密码哈希，供管理员自定义重置时校验重复。
func RecordPasswordHistory(tx *gorm.DB, userID int, oldHash string) error {
	if oldHash == "" {
		return nil
	}
	if err := tx.Create(&models.UserPasswordHistory{
		UserID:       int64(userID),
		PasswordHash: oldHash,
		CreatedAt:    time.Now(),
	}).Error; err != nil {
		return err
	}
	var stale []models.UserPasswordHistory
	if err := tx.Where("user_id = ?", userID).Order("id DESC").Offset(3).Limit(100).Find(&stale).Error; err != nil {
		return err
	}
	if len(stale) > 0 {
		ids := make([]int64, 0, len(stale))
		for _, row := range stale {
			ids = append(ids, row.ID)
		}
		return tx.Where("id IN ?", ids).Delete(&models.UserPasswordHistory{}).Error
	}
	return nil
}

func fmtPasswordError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, errWeakNewPassword) {
		return fmt.Errorf("password must be at least 8 characters and contain letters and digits")
	}
	return err
}
