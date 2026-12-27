package user

import (
	"context"
	"testing"

	"github.com/VaalaCat/frp-panel/defs"
	"github.com/VaalaCat/frp-panel/models"
	"github.com/VaalaCat/frp-panel/pb"
	"github.com/VaalaCat/frp-panel/services/app"
	"github.com/VaalaCat/frp-panel/services/dao"
	"github.com/VaalaCat/frp-panel/utils"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"
	"gorm.io/gorm"
)

func TestChangePasswordHandler(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = sqlDB.Close() })
	require.NoError(t, db.AutoMigrate(&models.User{}, &models.UserPasswordHistory{}))
	manager := models.NewDBManager(defs.DBTypeSQLite3)
	manager.SetDB(defs.DBTypeSQLite3, defs.DBRoleDefault, db)
	instance := app.NewApp()
	instance.SetDBManager(manager)

	createAlice := func(t *testing.T) (*app.Context, func(string) bool) {
		t.Helper()
		require.NoError(t, db.Exec("DELETE FROM users").Error)
		require.NoError(t, db.Exec("DELETE FROM user_password_histories").Error)
		require.NoError(t, dao.NewMutation(app.NewContext(context.Background(), instance)).CreateUser(&models.UserEntity{
			UserID: 1, TenantID: 1, UserName: "alice", Email: "alice@example.com", Password: mustHash("old-pass12"),
			Role: defs.UserRole_Normal, RoleKey: defs.RoleUser, Status: models.STATUS_NORMAL,
		}))
		user, err := dao.NewQuery(app.NewContext(context.Background(), instance)).GetUserByUserID(1)
		require.NoError(t, err)
		ctx := app.NewContext(context.WithValue(context.Background(), defs.UserInfoKey, user), instance)
		return ctx, func(password string) bool {
			var stored models.User
			require.NoError(t, db.Where("user_id = ?", 1).First(&stored).Error)
			ok, _, err := dao.NewQuery(app.NewContext(context.Background(), instance)).CheckUserPassword("alice", password)
			require.NoError(t, err)
			return ok
		}
	}

	t.Run("wrong current password rejected", func(t *testing.T) {
		ctx, matches := createAlice(t)
		_, err := ChangePasswordHandler(ctx, &pb.ChangePasswordRequest{
			CurrentPassword: proto.String("wrong-pass"), NewPassword: proto.String("NewPass123!"),
		})
		require.ErrorContains(t, err, "current password is incorrect")
		require.True(t, matches("old-pass12"))
		require.False(t, matches("NewPass123!"))
	})

	t.Run("weak new password rejected", func(t *testing.T) {
		ctx, matches := createAlice(t)
		_, err := ChangePasswordHandler(ctx, &pb.ChangePasswordRequest{
			CurrentPassword: proto.String("old-pass12"), NewPassword: proto.String("short"),
		})
		require.ErrorContains(t, err, "at least 8 characters")
		_, err = ChangePasswordHandler(ctx, &pb.ChangePasswordRequest{
			CurrentPassword: proto.String("old-pass12"), NewPassword: proto.String("onlyletters"),
		})
		require.Error(t, err)
		require.True(t, matches("old-pass12"))
	})

	t.Run("success updates password and preserves other fields", func(t *testing.T) {
		ctx, matches := createAlice(t)
		resp, err := ChangePasswordHandler(ctx, &pb.ChangePasswordRequest{
			CurrentPassword: proto.String("old-pass12"), NewPassword: proto.String("NewPass123!"),
		})
		require.NoError(t, err)
		require.Equal(t, pb.RespCode_RESP_CODE_SUCCESS, resp.GetStatus().GetCode())
		require.True(t, matches("NewPass123!"))
		require.False(t, matches("old-pass12"))
		var stored models.User
		require.NoError(t, db.Where("user_id = ?", 1).First(&stored).Error)
		require.Equal(t, "alice", stored.UserName)
		require.Equal(t, "alice@example.com", stored.Email)
		require.Equal(t, defs.RoleUser, stored.RoleKey)
		var history int64
		require.NoError(t, db.Model(&models.UserPasswordHistory{}).Where("user_id = ?", 1).Count(&history).Error)
		require.EqualValues(t, 1, history)
	})
}

func mustHash(password string) string {
	hashed, err := utils.HashPassword(password)
	if err != nil {
		panic(err)
	}
	return hashed
}
