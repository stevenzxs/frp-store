package admin

import (
	"errors"
	"fmt"
	"strings"

	"github.com/VaalaCat/frp-panel/defs"
	"github.com/VaalaCat/frp-panel/models"
	"github.com/VaalaCat/frp-panel/pb"
	"github.com/VaalaCat/frp-panel/services/app"
	"github.com/VaalaCat/frp-panel/utils"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type adminUserFilter struct {
	Keyword string
	Role    string
	Status  string
}

func normalizeAdminUserFilter(keyword, role, status string) adminUserFilter {
	return adminUserFilter{
		Keyword: strings.TrimSpace(keyword),
		Role:    strings.TrimSpace(role),
		Status:  strings.TrimSpace(status),
	}
}

func applyAdminUserFilter(db *gorm.DB, filter adminUserFilter) (*gorm.DB, error) {
	query := db.Model(&models.User{})
	if filter.Keyword != "" {
		like := "%" + filter.Keyword + "%"
		query = query.Where("user_name LIKE ? OR email LIKE ?", like, like)
	}
	switch filter.Role {
	case "", "all":
	case defs.RoleSuperAdmin:
		query = query.Where("role_key = ? OR (role_key = ? AND role = ?)", defs.RoleSuperAdmin, "", defs.UserRole_Admin)
	case defs.RoleUser:
		query = query.Where("role_key = ? OR (role_key = ? AND role = ?)", defs.RoleUser, "", defs.UserRole_Normal)
	default:
		query = query.Where("role_key = ?", filter.Role)
	}
	switch strings.ToLower(filter.Status) {
	case "", "all":
	case "active":
		query = query.Where("status = ?", models.STATUS_NORMAL)
	case "pending":
		query = query.Where("status = ?", models.STATUS_PENDING)
	case "disabled":
		query = query.Where("status = ?", models.STATUS_BANED)
	default:
		return nil, invalidErr("invalid user status filter: " + filter.Status)
	}
	return query, nil
}

func findAdminUsers(db *gorm.DB, filter adminUserFilter, page, size int, paginate bool) ([]*models.UserEntity, int64, error) {
	query, err := applyAdminUserFilter(db, filter)
	if err != nil {
		return nil, 0, err
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if paginate {
		query = query.Offset((page - 1) * size).Limit(size)
	}
	users := make([]*models.UserEntity, 0)
	if err := query.Order("user_id ASC").Find(&users).Error; err != nil {
		return nil, 0, err
	}
	return users, total, nil
}

// ListAdminUsers 分页查询用户并支持关键字、角色、状态筛选。
func ListAdminUsers(ctx *app.Context, req *pb.ListAdminUsersRequest) (*pb.ListAdminUsersResponse, error) {
	page, size := normalizePage(req.GetPage(), req.GetPageSize())
	db := dbOf(ctx)
	filter := normalizeAdminUserFilter(req.GetKeyword(), req.GetRole(), req.GetStatus())
	users, total, err := findAdminUsers(db, filter, page, size, true)
	if err != nil {
		return nil, err
	}
	roleNames := roleNameMap(db)
	items := make([]*pb.AdminUserItem, 0, len(users))
	for _, user := range users {
		items = append(items, adminUserItem(user, roleNames))
	}
	return &pb.ListAdminUsersResponse{Status: okStatus(), Users: items, Total: total}, nil
}

func loadRoleForAssign(db *gorm.DB, roleKey string) (*models.Role, error) {
	roleKey = strings.TrimSpace(roleKey)
	if roleKey == "" {
		return nil, invalidErr("role is required")
	}
	if db.Migrator().HasTable(&models.Role{}) {
		var role models.Role
		if err := db.Where("`key` = ?", roleKey).First(&role).Error; err == nil {
			return &role, nil
		} else if !errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, err
		}
	}
	if defs.IsSystemRoleKey(roleKey) {
		return &models.Role{Key: roleKey, Name: defs.RoleNameFor(roleKey), Status: defs.RoleStatusActive, IsSystem: true}, nil
	}
	return nil, notFoundErr("role not found: " + roleKey)
}

func checkUserUnique(db *gorm.DB, username, email string, excludeID int) error {
	var count int64
	if username != "" {
		q := db.Unscoped().Model(&models.User{}).Where("user_name = ?", username)
		if excludeID > 0 {
			q = q.Where("user_id <> ?", excludeID)
		}
		if err := q.Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			return conflictErr("username already exists")
		}
	}
	if email != "" {
		q := db.Unscoped().Model(&models.User{}).Where("email = ?", email)
		if excludeID > 0 {
			q = q.Where("user_id <> ?", excludeID)
		}
		if err := q.Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			return conflictErr("email already exists")
		}
	}
	return nil
}

// CreateAdminUser 创建用户；未提供密码时生成 14 位强密码并在响应中返回一次。
func CreateAdminUser(ctx *app.Context, req *pb.CreateAdminUserRequest) (*pb.CreateAdminUserResponse, error) {
	db := dbOf(ctx)
	username := strings.TrimSpace(req.GetUsername())
	email := strings.ToLower(strings.TrimSpace(req.GetEmail()))
	if username == "" || email == "" {
		return nil, invalidErr("username and email are required")
	}
	if !strings.Contains(email, "@") {
		return nil, invalidErr("invalid email address")
	}
	role, err := loadRoleForAssign(db, req.GetRole())
	if err != nil {
		return nil, err
	}
	status := strings.TrimSpace(req.GetStatus())
	if status == "" {
		status = "active"
	}
	dbStatus, err := userStatusToDB(status)
	if err != nil {
		return nil, invalidErr(err.Error())
	}
	if err := checkUserUnique(db, username, email, 0); err != nil {
		return nil, err
	}
	password := req.GetPassword()
	temporaryPassword := ""
	if password == "" {
		generated, err := generateStrongPassword()
		if err != nil {
			return nil, err
		}
		password = generated
		temporaryPassword = generated
	} else if err := validatePasswordBasic(password); err != nil {
		return nil, invalidErr(err.Error())
	}
	hashed, err := utils.HashPassword(password)
	if err != nil {
		return nil, err
	}
	user := &models.UserEntity{
		TenantID: func() int {
			if u := currentUser(ctx); u != nil {
				return u.GetTenantID()
			}
			return 0
		}(),
		UserName: username,
		Email:    email,
		Password: hashed,
		Status:   dbStatus,
		Role:     legacyRoleFor(role.Key),
		RoleKey:  role.Key,
		Token:    uuid.NewString(),
	}
	if err := db.Create(&models.User{UserEntity: user}).Error; err != nil {
		return nil, conflictErr("username or email already exists")
	}
	roleNames := roleNameMap(db)
	return &pb.CreateAdminUserResponse{
		Status:            okStatus(),
		User:              adminUserItem(user, roleNames),
		TemporaryPassword: temporaryPassword,
	}, nil
}

func loadUserByID(db *gorm.DB, id int64) (*models.UserEntity, error) {
	if id <= 0 {
		return nil, invalidErr("user id is required")
	}
	var user models.User
	if err := db.First(&user, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, notFoundErr("user not found")
		}
		return nil, err
	}
	return user.UserEntity, nil
}

func superAdminCondition(query *gorm.DB) *gorm.DB {
	return query.Where("role_key = ? OR (role_key = ? AND role = ?)", defs.RoleSuperAdmin, "", defs.UserRole_Admin)
}

func countOtherActiveSuperAdmins(db *gorm.DB, excludeID int) (int64, error) {
	var count int64
	query := superAdminCondition(db.Model(&models.User{}).Where("status = ?", models.STATUS_NORMAL))
	if excludeID > 0 {
		query = query.Where("user_id <> ?", excludeID)
	}
	err := query.Count(&count).Error
	return count, err
}

func userIsSuperAdmin(user *models.UserEntity) bool {
	if user == nil {
		return false
	}
	roleKey := user.GetRoleKey()
	return roleKey == defs.RoleSuperAdmin || (user.Role == defs.UserRole_Admin && (user.RoleKey == "" || user.RoleKey == defs.RoleSuperAdmin))
}

func ensureSuperAdminRemains(db *gorm.DB, user *models.UserEntity, nextRoleKey string, nextStatus int) error {
	if !userIsSuperAdmin(user) {
		return nil
	}
	if nextRoleKey == defs.RoleSuperAdmin && nextStatus == models.STATUS_NORMAL {
		return nil
	}
	others, err := countOtherActiveSuperAdmins(db, user.UserID)
	if err != nil {
		return err
	}
	if others == 0 {
		return invalidErr("cannot demote or disable the last super_admin")
	}
	return nil
}

// UpdateAdminUser 修改用户信息、角色与状态。
func UpdateAdminUser(ctx *app.Context, req *pb.UpdateAdminUserRequest) (*pb.UpdateAdminUserResponse, error) {
	db := dbOf(ctx)
	user, err := loadUserByID(db, req.GetId())
	if err != nil {
		return nil, err
	}
	updates := map[string]any{}
	username := strings.TrimSpace(req.GetUsername())
	email := strings.ToLower(strings.TrimSpace(req.GetEmail()))
	if username != "" && username != user.UserName {
		updates["user_name"] = username
	}
	if email != "" && email != user.Email {
		if !strings.Contains(email, "@") {
			return nil, invalidErr("invalid email address")
		}
		updates["email"] = email
	}
	if username != "" || email != "" {
		checkName := ""
		checkEmail := ""
		if username != "" && username != user.UserName {
			checkName = username
		}
		if email != "" && email != user.Email {
			checkEmail = email
		}
		if err := checkUserUnique(db, checkName, checkEmail, user.UserID); err != nil {
			return nil, err
		}
	}
	nextRoleKey := user.GetRoleKey()
	if roleKey := strings.TrimSpace(req.GetRole()); roleKey != "" {
		role, err := loadRoleForAssign(db, roleKey)
		if err != nil {
			return nil, err
		}
		nextRoleKey = role.Key
		updates["role_key"] = role.Key
		updates["role"] = legacyRoleFor(role.Key)
	}
	nextStatus := user.Status
	if status := strings.TrimSpace(req.GetStatus()); status != "" {
		dbStatus, err := userStatusToDB(status)
		if err != nil {
			return nil, invalidErr(err.Error())
		}
		nextStatus = dbStatus
		updates["status"] = dbStatus
	}
	if err := ensureSuperAdminRemains(db, user, nextRoleKey, nextStatus); err != nil {
		return nil, err
	}
	if len(updates) > 0 {
		if err := db.Model(&models.User{}).Where("user_id = ?", user.UserID).Updates(updates).Error; err != nil {
			return nil, conflictErr("username or email already exists")
		}
	}
	updated, err := loadUserByID(db, int64(user.UserID))
	if err != nil {
		return nil, err
	}
	return &pb.UpdateAdminUserResponse{Status: okStatus(), User: adminUserItem(updated, roleNameMap(db))}, nil
}

// ToggleAdminUserStatus 按 active/pending/disabled 更新用户状态。
func ToggleAdminUserStatus(ctx *app.Context, req *pb.ToggleAdminUserStatusRequest) (*pb.ToggleAdminUserStatusResponse, error) {
	db := dbOf(ctx)
	user, err := loadUserByID(db, req.GetId())
	if err != nil {
		return nil, err
	}
	status := strings.TrimSpace(req.GetStatus())
	dbStatus, err := userStatusToDB(status)
	if err != nil {
		return nil, invalidErr(err.Error())
	}
	if err := ensureSuperAdminRemains(db, user, user.GetRoleKey(), dbStatus); err != nil {
		return nil, err
	}
	if dbStatus != models.STATUS_NORMAL && user.UserID == currentUserID(ctx) {
		return nil, invalidErr("cannot disable the current login user")
	}
	if err := db.Model(&models.User{}).Where("user_id = ?", user.UserID).Update("status", dbStatus).Error; err != nil {
		return nil, err
	}
	updated, err := loadUserByID(db, int64(user.UserID))
	if err != nil {
		return nil, err
	}
	return &pb.ToggleAdminUserStatusResponse{Status: okStatus(), User: adminUserItem(updated, roleNameMap(db))}, nil
}

// DeleteAdminUser 软删除用户；禁止删除当前登录用户与最后一个超级管理员。
func DeleteAdminUser(ctx *app.Context, req *pb.DeleteAdminUserRequest) (*pb.DeleteAdminUserResponse, error) {
	db := dbOf(ctx)
	user, err := loadUserByID(db, req.GetId())
	if err != nil {
		return nil, err
	}
	if user.UserID == currentUserID(ctx) {
		return nil, invalidErr("cannot delete the current login user")
	}
	if userIsSuperAdmin(user) {
		others, err := countOtherActiveSuperAdmins(db, user.UserID)
		if err != nil {
			return nil, err
		}
		if others == 0 {
			return nil, invalidErr("cannot delete the last super_admin")
		}
	}
	if err := db.Delete(&models.User{}, user.UserID).Error; err != nil {
		return nil, err
	}
	return &pb.DeleteAdminUserResponse{Status: okStatus()}, nil
}

// ResetAdminUserPassword 随机生成或自定义重置用户密码，校验最近三次历史。
func ResetAdminUserPassword(ctx *app.Context, req *pb.ResetAdminUserPasswordRequest) (*pb.ResetAdminUserPasswordResponse, error) {
	db := dbOf(ctx)
	user, err := loadUserByID(db, req.GetId())
	if err != nil {
		return nil, err
	}
	mode := strings.ToLower(strings.TrimSpace(req.GetPasswordMode()))
	temporaryPassword := ""
	var newPassword string
	switch mode {
	case "random":
		generated, err := generateStrongPassword()
		if err != nil {
			return nil, err
		}
		newPassword = generated
		temporaryPassword = generated
	case "custom":
		newPassword = req.GetPassword()
		if err := validateStrongPassword(newPassword); err != nil {
			return nil, invalidErr(err.Error())
		}
		for _, hash := range recentPasswordHashes(db, user.UserID, user.Password) {
			if hash != "" && utils.CheckPasswordHash(newPassword, hash) {
				return nil, invalidErr("new password must differ from the last 3 passwords")
			}
		}
	default:
		return nil, invalidErr("password_mode must be random or custom")
	}
	hashed, err := utils.HashPassword(newPassword)
	if err != nil {
		return nil, err
	}
	err = db.Transaction(func(tx *gorm.DB) error {
		if err := recordPasswordHistory(tx, user.UserID, user.Password); err != nil {
			return err
		}
		return tx.Model(&models.User{}).Where("user_id = ?", user.UserID).Updates(map[string]any{
			"password":           hashed,
			"login_failed_count": 0,
			"locked_until":       nil,
		}).Error
	})
	if err != nil {
		return nil, err
	}
	return &pb.ResetAdminUserPasswordResponse{
		Status:            okStatus(),
		TemporaryPassword: temporaryPassword,
	}, nil
}

func userStatusLabel(status int) string {
	switch status {
	case models.STATUS_NORMAL:
		return "启用"
	case models.STATUS_PENDING:
		return "待激活"
	case models.STATUS_BANED:
		return "已禁用"
	default:
		return "待激活"
	}
}

// ExportAdminUsers 按筛选条件导出用户 CSV。
func ExportAdminUsers(ctx *app.Context, req *pb.ListAdminUsersRequest) (*pb.ExportAdminDataResponse, error) {
	db := dbOf(ctx)
	filter := normalizeAdminUserFilter(req.GetKeyword(), req.GetRole(), req.GetStatus())
	users, _, err := findAdminUsers(db, filter, 1, 0, false)
	if err != nil {
		return nil, err
	}
	roleNames := roleNameMap(db)
	rows := [][]string{{"用户名", "邮箱", "角色", "状态", "注册时间", "最后登录"}}
	for _, user := range users {
		item := adminUserItem(user, roleNames)
		rows = append(rows, []string{
			item.Username,
			item.Email,
			item.RoleName,
			userStatusLabel(user.Status),
			formatTimeMs(item.CreatedAt),
			formatTimeMs(item.LastLoginAt),
		})
	}
	content, err := csvString(rows)
	if err != nil {
		return nil, fmt.Errorf("encode csv: %w", err)
	}
	return &pb.ExportAdminDataResponse{Status: okStatus(), Filename: filenameWithTime("users"), Content: content}, nil
}
