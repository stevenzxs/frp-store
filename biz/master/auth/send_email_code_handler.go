package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"net/mail"
	"strconv"
	"strings"
	"time"

	"github.com/VaalaCat/frp-panel/models"
	"github.com/VaalaCat/frp-panel/pb"
	"github.com/VaalaCat/frp-panel/services/app"
	"github.com/VaalaCat/frp-panel/services/cache"
	"github.com/VaalaCat/frp-panel/services/dao"
	"github.com/VaalaCat/frp-panel/services/mailer"
	"gorm.io/gorm"
)

const (
	emailCodeTTL        = 5 * time.Minute
	emailCodeCooldown   = time.Minute
	emailCodeIPWindow   = time.Hour
	emailCodeIPMaxSends = 20
)

var errEmailCodeIPRateLimited = errors.New("too many verification codes requested from this address, please try again later")

var sendVerificationCode = mailer.SendVerificationCode

func hashEmailCode(code string) string {
	sum := sha256.Sum256([]byte(code))
	return hex.EncodeToString(sum[:])
}

// GetRegisterStatusHandler 告知注册页当前是否必须提供邮箱验证码。
func GetRegisterStatusHandler(c *app.Context, _ *pb.GetRegisterStatusRequest) (*pb.GetRegisterStatusResponse, error) {
	userCount, err := dao.NewQuery(c).AdminCountUsers()
	if err != nil {
		return nil, err
	}
	smtpCfg := c.GetApp().GetRuntimeConfig().Smtp
	required := userCount > 0 || (smtpCfg != nil && smtpCfg.Host != "")
	return &pb.GetRegisterStatusResponse{
		Status:       &pb.Status{Code: pb.RespCode_RESP_CODE_SUCCESS, Message: "ok"},
		CodeRequired: &required,
	}, nil
}

func allowEmailSendByIP(c *app.Context) bool {
	store := cache.Get()
	if store == nil {
		return true
	}
	ip := c.GetGinCtx().ClientIP()
	key := []byte("email-code-ip:" + ip)
	raw, err := store.Get(key)
	if err != nil {
		_ = store.Set(key, []byte("1"), int(emailCodeIPWindow.Seconds()))
		return true
	}
	var count int
	if _, scanErr := fmt.Sscanf(string(raw), "%d", &count); scanErr != nil {
		count = 0
	}
	if count >= emailCodeIPMaxSends {
		return false
	}
	_ = store.Set(key, []byte(strconv.Itoa(count+1)), int(emailCodeIPWindow.Seconds()))
	return true
}

// SendEmailCodeHandler 向未注册邮箱发送注册验证码，对已注册邮箱返回相同成功响应以避免账号枚举。
func SendEmailCodeHandler(c *app.Context, req *pb.SendEmailCodeRequest) (*pb.SendEmailCodeResponse, error) {
	email := strings.ToLower(strings.TrimSpace(req.GetEmail()))
	if _, err := mail.ParseAddress(email); err != nil {
		return nil, fmt.Errorf("invalid email address")
	}
	if !allowEmailSendByIP(c) {
		return nil, errEmailCodeIPRateLimited
	}

	var existing models.User
	dbErr := c.GetApp().GetDBManager().GetDefaultDB().WithContext(c.GetCtx()).
		Where("email = ?", email).First(&existing).Error
	if dbErr == nil {
		return okEmailCodeResponse(), nil
	}
	if dbErr != nil && !errors.Is(dbErr, gorm.ErrRecordNotFound) {
		return nil, dbErr
	}

	smtpCfg := c.GetApp().GetRuntimeConfig().Smtp
	if smtpCfg == nil || smtpCfg.Host == "" {
		return nil, fmt.Errorf("email service is not configured")
	}

	n, err := rand.Int(rand.Reader, big.NewInt(1000000))
	if err != nil {
		return nil, err
	}
	code := fmt.Sprintf("%06d", n.Int64())
	now := time.Now()
	if err := dao.NewMutation(c).SaveEmailCode(email, hashEmailCode(code), emailCodeTTL, emailCodeCooldown, now); err != nil {
		return nil, err
	}
	if err := sendVerificationCode(c.GetCtx(), *smtpCfg, email, code); err != nil {
		// 发送失败时清理刚写入的验证码，避免占用发送冷却。
		_ = c.GetApp().GetDBManager().GetDefaultDB().WithContext(context.WithoutCancel(c.GetCtx())).
			Where("email = ?", email).Delete(&models.EmailVerificationCode{}).Error
		return nil, fmt.Errorf("failed to send verification email")
	}
	return okEmailCodeResponse(), nil
}

func okEmailCodeResponse() *pb.SendEmailCodeResponse {
	return &pb.SendEmailCodeResponse{
		Status: &pb.Status{Code: pb.RespCode_RESP_CODE_SUCCESS, Message: "ok"},
	}
}
