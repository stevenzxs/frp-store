package admin

import (
	"bytes"
	"crypto/rand"
	"encoding/csv"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/VaalaCat/frp-panel/common"
	"github.com/VaalaCat/frp-panel/defs"
	"github.com/VaalaCat/frp-panel/models"
	"github.com/VaalaCat/frp-panel/pb"
	"github.com/VaalaCat/frp-panel/services/app"
	"gorm.io/gorm"
)

func okStatus() *pb.Status {
	return &pb.Status{Code: pb.RespCode_RESP_CODE_SUCCESS, Message: "ok"}
}

func ms(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.UnixMilli()
}

func msPtr(t *time.Time) int64 {
	if t == nil || t.IsZero() {
		return 0
	}
	return t.UnixMilli()
}

func conflictErr(msg string) error {
	return &app.RespError{Code: pb.RespCode_RESP_CODE_ALREADY_EXISTS, Message: msg}
}

func versionConflictErr(msg string) error {
	return &app.RespError{Code: pb.RespCode_RESP_CODE_CONFLICT, Message: msg}
}

func notFoundErr(msg string) error {
	return &app.RespError{Code: pb.RespCode_RESP_CODE_NOT_FOUND, Message: msg}
}

func invalidErr(msg string) error {
	return &app.RespError{Code: pb.RespCode_RESP_CODE_INVALID, Message: msg}
}

func forbiddenErr(msg string) error {
	return &app.RespError{Code: pb.RespCode_RESP_CODE_FORBIDDEN, Message: msg}
}

func normalizePage(page, pageSize int32) (int, int) {
	p, s := int(page), int(pageSize)
	if p < 1 {
		p = 1
	}
	if s < 1 {
		s = 20
	}
	if s > 1000 {
		s = 1000
	}
	return p, s
}

func dbOf(ctx *app.Context) *gorm.DB {
	return ctx.GetApp().GetDBManager().GetDefaultDB().WithContext(ctx.GetCtx())
}

func currentUserID(ctx *app.Context) int {
	if u := currentUser(ctx); u != nil {
		return u.GetUserID()
	}
	return 0
}

func currentUser(ctx *app.Context) models.UserInfo {
	return common.GetUserInfo(ctx)
}

func isAdminRoleKey(roleKey string) bool {
	if defs.IsAdminRoleKey(roleKey) {
		return true
	}
	return roleKey != "" && roleKey != defs.RoleUser && roleKey != defs.RoleGuest
}

func legacyRoleFor(roleKey string) string {
	if isAdminRoleKey(roleKey) {
		return defs.UserRole_Admin
	}
	return defs.UserRole_Normal
}

func userStatusToDB(status string) (int, error) {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "active":
		return models.STATUS_NORMAL, nil
	case "pending":
		return models.STATUS_PENDING, nil
	case "disabled":
		return models.STATUS_BANED, nil
	default:
		return 0, fmt.Errorf("invalid user status: %s", status)
	}
}

func userStatusFromDB(status int) string {
	switch status {
	case models.STATUS_NORMAL:
		return "active"
	case models.STATUS_PENDING:
		return "pending"
	case models.STATUS_BANED:
		return "disabled"
	default:
		return "pending"
	}
}

func roleNameMap(db *gorm.DB) map[string]string {
	result := map[string]string{}
	for _, seed := range defs.AdminRoleSeeds {
		result[seed.Key] = seed.Name
	}
	if db.Migrator().HasTable(&models.Role{}) {
		var roles []models.Role
		if err := db.Find(&roles).Error; err == nil {
			for _, role := range roles {
				result[role.Key] = role.Name
			}
		}
	}
	return result
}

func userNameMap(db *gorm.DB) map[int]*models.UserEntity {
	result := map[int]*models.UserEntity{}
	var users []*models.UserEntity
	if err := db.Unscoped().Find(&users).Error; err == nil {
		for _, user := range users {
			if user != nil {
				result[user.UserID] = user
			}
		}
	}
	return result
}

func adminUserItem(user *models.UserEntity, roleNames map[string]string) *pb.AdminUserItem {
	if user == nil {
		return &pb.AdminUserItem{}
	}
	roleKey := user.GetRoleKey()
	roleName := roleNames[roleKey]
	if roleName == "" {
		roleName = defs.RoleNameFor(roleKey)
	}
	return &pb.AdminUserItem{
		Id:          int64(user.UserID),
		Username:    user.UserName,
		Email:       user.Email,
		Role:        roleKey,
		RoleName:    roleName,
		Status:      userStatusFromDB(user.Status),
		CreatedAt:   ms(user.CreatedAt),
		LastLoginAt: msPtr(user.LastLoginAt),
	}
}

// validatePasswordBasic 校验至少 8 位并同时包含字母与数字。
func validatePasswordBasic(password string) error {
	if len(password) < 8 {
		return fmt.Errorf("password must be at least 8 characters")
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
		return fmt.Errorf("password must contain letters and digits")
	}
	return nil
}

// validateStrongPassword 校验管理员自定义重置密码：至少 8 位且包含大小写字母、数字与符号。
func validateStrongPassword(password string) error {
	if len(password) < 8 {
		return fmt.Errorf("password must be at least 8 characters")
	}
	var upper, lower, digit, symbol bool
	for _, r := range password {
		switch {
		case r >= 'a' && r <= 'z':
			lower = true
		case r >= 'A' && r <= 'Z':
			upper = true
		case r >= '0' && r <= '9':
			digit = true
		default:
			symbol = true
		}
	}
	if !upper || !lower || !digit || !symbol {
		return fmt.Errorf("password must contain uppercase letters, lowercase letters, digits and symbols")
	}
	return nil
}

const (
	passwordUpperChars  = "ABCDEFGHJKLMNPQRSTUVWXYZ"
	passwordLowerChars  = "abcdefghijkmnopqrstuvwxyz"
	passwordDigitChars  = "23456789"
	passwordSymbolChars = "!@#$%^&*()-_=+"
)

// generateStrongPassword 生成 14 位随机强密码，保证包含各类字符。
func generateStrongPassword() (string, error) {
	const length = 14
	pool := passwordUpperChars + passwordLowerChars + passwordDigitChars + passwordSymbolChars
	buf := make([]byte, 0, length)
	pick := func(chars string) (byte, error) {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(chars))))
		if err != nil {
			return 0, err
		}
		return chars[n.Int64()], nil
	}
	for _, chars := range []string{passwordUpperChars, passwordLowerChars, passwordDigitChars, passwordSymbolChars} {
		c, err := pick(chars)
		if err != nil {
			return "", err
		}
		buf = append(buf, c)
	}
	for len(buf) < length {
		c, err := pick(pool)
		if err != nil {
			return "", err
		}
		buf = append(buf, c)
	}
	// Fisher-Yates 打乱，避免固定字符位置。
	for i := len(buf) - 1; i > 0; i-- {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(i+1)))
		if err != nil {
			return "", err
		}
		j := int(n.Int64())
		buf[i], buf[j] = buf[j], buf[i]
	}
	return string(buf), nil
}

func randomHex(nBytes int) (string, error) {
	buf := make([]byte, nBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	const hexChars = "0123456789abcdef"
	out := make([]byte, nBytes*2)
	for i, b := range buf {
		out[i*2] = hexChars[b>>4]
		out[i*2+1] = hexChars[b&0x0f]
	}
	return string(out), nil
}

func recordPasswordHistory(tx *gorm.DB, userID int, oldHash string) error {
	if oldHash == "" || !tx.Migrator().HasTable(&models.UserPasswordHistory{}) {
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
	if len(stale) == 0 {
		return nil
	}
	ids := make([]int64, len(stale))
	for i, row := range stale {
		ids[i] = row.ID
	}
	return tx.Where("id IN ?", ids).Delete(&models.UserPasswordHistory{}).Error
}

func recentPasswordHashes(db *gorm.DB, userID int, currentHash string) []string {
	hashes := []string{}
	if currentHash != "" {
		hashes = append(hashes, currentHash)
	}
	if db.Migrator().HasTable(&models.UserPasswordHistory{}) {
		var rows []models.UserPasswordHistory
		if err := db.Where("user_id = ?", userID).Order("id DESC").Limit(3).Find(&rows).Error; err == nil {
			for _, row := range rows {
				hashes = append(hashes, row.PasswordHash)
			}
		}
	}
	return hashes
}

func csvString(rows [][]string) (string, error) {
	var buf bytes.Buffer
	writer := csv.NewWriter(&buf)
	for _, row := range rows {
		if err := writer.Write(row); err != nil {
			return "", err
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return "", err
	}
	return buf.String(), nil
}

func formatTimeMs(value int64) string {
	if value <= 0 {
		return ""
	}
	return time.UnixMilli(value).UTC().Format("2006-01-02 15:04:05")
}

func filenameWithTime(prefix string) string {
	return fmt.Sprintf("%s_%s.csv", prefix, time.Now().UTC().Format("20060102_150405"))
}

func truncateRunes(s string, max int) string {
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	runes := []rune(s)
	return string(runes[:max])
}

var errNotFound = errors.New("record not found")
