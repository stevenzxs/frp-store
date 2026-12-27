package auth

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/VaalaCat/frp-panel/defs"
	"github.com/VaalaCat/frp-panel/models"
	"github.com/VaalaCat/frp-panel/pb"
	"github.com/VaalaCat/frp-panel/services/app"
	"github.com/VaalaCat/frp-panel/services/dao"
	"github.com/VaalaCat/frp-panel/utils"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

func RegisterHandler(c *app.Context, req *pb.RegisterRequest) (*pb.RegisterResponse, error) {
	username := strings.TrimSpace(req.GetUsername())
	password := req.GetPassword()
	email := strings.ToLower(strings.TrimSpace(req.GetEmail()))

	if username == "" || password == "" || email == "" {
		return nil, fmt.Errorf("invalid username or password or email")
	}
	if confirm := req.GetConfirmPassword(); confirm != "" && confirm != password {
		return nil, fmt.Errorf("passwords do not match")
	}
	if err := validatePasswordPolicy(password); err != nil {
		return nil, err
	}

	userCount, err := dao.NewQuery(c).AdminCountUsers()
	if err != nil {
		return nil, err
	}

	if !c.GetApp().GetConfig().App.EnableRegister && userCount > 0 {
		return nil, fmt.Errorf("register is disabled")
	}

	if err := dao.NewQuery(c).CheckUserNameAndEmail(username, email); err == nil {
		return nil, fmt.Errorf("username or email already exists")
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}

	if userCount == 0 && c.GetApp().GetConfig().App.RequireEmailCodeForFirstAdmin && !smtpConfigured(c) {
		return nil, fmt.Errorf("email service is not configured; cannot require email verification code for the first admin")
	}
	if registerEmailCodeRequired(c, userCount) {
		code := strings.TrimSpace(req.GetEmailCode())
		if code == "" {
			return nil, fmt.Errorf("email_code is required")
		}
		if err := dao.NewMutation(c).ConsumeEmailCode(email, hashEmailCode(code), time.Now()); err != nil {
			return nil, fmt.Errorf("invalid or expired email_code")
		}
	}

	hashedPassword, err := utils.HashPassword(password)
	if err != nil {
		return nil, err
	}

	newUser := &models.UserEntity{
		UserName: username,
		Password: hashedPassword,
		Email:    email,
		Status:   models.STATUS_NORMAL,
		Role:     defs.UserRole_Normal,
		RoleKey:  defs.RoleUser,
		Token:    uuid.New().String(),
	}

	if userCount == 0 {
		newUser.Role = defs.UserRole_Admin
		newUser.RoleKey = defs.RoleSuperAdmin
	}

	if err := dao.NewMutation(c).CreateUser(newUser); err != nil {
		return nil, err
	}

	return &pb.RegisterResponse{
		Status: &pb.Status{Code: pb.RespCode_RESP_CODE_SUCCESS, Message: "ok"},
	}, nil
}
