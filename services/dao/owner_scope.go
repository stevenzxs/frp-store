package dao

import (
	"github.com/VaalaCat/frp-panel/models"
	"gorm.io/gorm"
)

// applyOwnerScope 限制普通用户只能访问本人租户下的资源；管理员可查看全站数据。
func applyOwnerScope(db *gorm.DB, user models.UserInfo) *gorm.DB {
	if user != nil && user.IsAdmin() {
		return db
	}
	return db.Where("tenant_id = ? AND owner_user_id = ?", user.GetTenantID(), user.GetUserID())
}

// applyJoinedOwnerScope 用于 JOIN 查询中按表别名限制属主（如 frp_clients）。
func applyJoinedOwnerScope(db *gorm.DB, user models.UserInfo, table string) *gorm.DB {
	if user != nil && user.IsAdmin() {
		return db
	}
	return db.Where(table+".tenant_id = ? AND "+table+".owner_user_id = ?", user.GetTenantID(), user.GetUserID())
}
