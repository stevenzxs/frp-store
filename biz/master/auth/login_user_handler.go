package auth

import (
	"errors"
	"math"
	"strings"
	"time"

	"github.com/VaalaCat/frp-panel/conf"
	"github.com/VaalaCat/frp-panel/defs"
	"github.com/VaalaCat/frp-panel/middleware"
	"github.com/VaalaCat/frp-panel/models"
	"github.com/VaalaCat/frp-panel/pb"
	"github.com/VaalaCat/frp-panel/services/app"
	"github.com/VaalaCat/frp-panel/services/dao"
	"github.com/VaalaCat/frp-panel/utils"
	"github.com/VaalaCat/frp-panel/utils/logger"
	"gorm.io/gorm"
)

// LoginHandler 校验账号密码、登录失败锁定与管理员双因子验证码，并签发会话令牌。
func LoginHandler(ctx *app.Context, req *pb.LoginRequest) (*pb.LoginResponse, error) {
	username := strings.TrimSpace(req.GetUsername())
	password := req.GetPassword()
	db := ctx.GetApp().GetDBManager().GetDefaultDB().WithContext(ctx.GetCtx())

	var user models.User
	if err := db.Where("user_name = ? OR email = ?", username, username).First(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return invalidLoginResponse(), nil
		}
		return nil, err
	}
	if user.UserEntity == nil {
		return invalidLoginResponse(), nil
	}

	security := runtimeSecurity(ctx)
	now := time.Now()
	if user.LockedUntil != nil && user.LockedUntil.After(now) {
		remaining := int(math.Ceil(user.LockedUntil.Sub(now).Minutes()))
		if remaining < 1 {
			remaining = 1
		}
		return &pb.LoginResponse{
			Status: &pb.Status{
				Code:    pb.RespCode_RESP_CODE_FORBIDDEN,
				Message: "account is temporarily locked, please try again in " + itoa(remaining) + " minutes",
			},
		}, nil
	}
	if user.Status != models.STATUS_NORMAL {
		// 非启用状态统一返回与密码错误一致的文案，避免账号状态枚举。
		return invalidLoginResponse(), nil
	}
	if !utils.CheckPasswordHash(password, user.Password) {
		failures := user.LoginFailedCount
		if user.LockedUntil != nil && !user.LockedUntil.After(now) {
			failures = 0
		}
		failures++
		updates := map[string]any{"login_failed_count": failures, "locked_until": nil}
		if failures >= int(security.LoginFailureLimit) {
			updates["locked_until"] = now.Add(time.Duration(security.LoginLockMinutes) * time.Minute)
		}
		if err := db.Model(&models.User{}).Where("user_id = ?", user.UserID).Updates(updates).Error; err != nil {
			logger.Logger(ctx).WithError(err).Error("update login failure count failed")
		}
		return invalidLoginResponse(), nil
	}

	if security.TwoFactorEnabled && isAdminUserInfo(&user) {
		code := strings.TrimSpace(req.GetEmailCode())
		if code == "" {
			required := true
			return &pb.LoginResponse{
				Status:            &pb.Status{Code: pb.RespCode_RESP_CODE_SUCCESS, Message: "ok"},
				TwoFactorRequired: &required,
			}, nil
		}
		if err := dao.NewMutation(ctx).ConsumeEmailCode(user.Email, hashEmailCode(code), time.Now()); err != nil {
			return &pb.LoginResponse{
				Status: &pb.Status{Code: pb.RespCode_RESP_CODE_INVALID, Message: "invalid or expired email verification code"},
			}, nil
		}
	}

	if err := db.Model(&models.User{}).Where("user_id = ?", user.UserID).Updates(map[string]any{
		"login_failed_count": 0,
		"locked_until":       nil,
		"last_login_at":      now,
	}).Error; err != nil {
		logger.Logger(ctx).WithError(err).Error("reset login failure count failed")
	}
	user.LoginFailedCount = 0
	user.LockedUntil = nil
	user.LastLoginAt = &now

	userCount, err := dao.NewQuery(ctx).AdminCountUsers()
	if err != nil {
		logger.Logger(ctx).WithError(err).Error("get user count failed")
	}
	if userCount == 1 && user.Role != defs.UserRole_Admin {
		user.Role = defs.UserRole_Admin
		user.RoleKey = defs.RoleSuperAdmin
		if err := dao.NewMutation(ctx).AdminUpdateUser(&models.UserEntity{UserID: user.GetUserID()}, user.UserEntity); err != nil {
			logger.Logger(ctx).WithError(err).Error("promote first admin failed")
		}
	}

	cfg := ctx.GetApp().GetConfig()
	tokenStr, err := conf.GetJWTWithSecretAndPayload(jwtSecret(ctx), user.GetUserID(), map[string]interface{}{
		defs.TokenPayloadKey_Permissions: conf.AllPermission(),
		defs.TokenPayloadKey_KeyVersion:  jwtKeyVersion(ctx),
	}, int64(cfg.App.CookieAge))
	if err != nil {
		return nil, err
	}

	ginCtx := ctx.GetGinCtx()
	// remember=false 时使用会话 Cookie（浏览器关闭失效），但仍通过响应头/响应体返回 token。
	maxAge := 0
	if req.GetRemember() {
		maxAge = cfg.App.CookieAge
	}
	middleware.PushTokenStrWithMaxAge(ginCtx, ctx.GetApp(), tokenStr, maxAge)

	return &pb.LoginResponse{
		Status: &pb.Status{Code: pb.RespCode_RESP_CODE_SUCCESS, Message: "ok"},
		Token:  &tokenStr,
	}, nil
}

func itoa(v int) string {
	if v == 0 {
		return "0"
	}
	neg := v < 0
	if neg {
		v = -v
	}
	var buf [20]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

func invalidLoginResponse() *pb.LoginResponse {
	return &pb.LoginResponse{
		Status: &pb.Status{Code: pb.RespCode_RESP_CODE_INVALID, Message: "invalid username or password"},
	}
}
