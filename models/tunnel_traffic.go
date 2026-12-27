package models

import "time"

// TunnelTrafficPackage 记录管理员发放或控制台购买的流量包流水。
type TunnelTrafficPackage struct {
	ID             uint      `gorm:"primaryKey"`
	ProxyID        string    `gorm:"column:proxy_id;type:varchar(36);not null;index"`
	FRPClientID    string    `gorm:"column:frp_client_id;type:varchar(36);not null;index"`
	TenantID       int       `gorm:"not null;index"`
	OwnerUserID    int       `gorm:"not null;index"`
	Bytes          int64     `gorm:"not null"`
	Source         string    `gorm:"type:varchar(32);not null"`
	OperatorUserID int       `gorm:"not null;default:0"`
	Note           string    `gorm:"type:text"`
	CreatedAt      time.Time `gorm:"index"`
}

func (*TunnelTrafficPackage) TableName() string { return "tunnel_traffic_packages" }

// TunnelTrafficMeter 保存 Master 侧按上报进程、代理、协议与日期维护的出站计数基线。
type TunnelTrafficMeter struct {
	FRPServerID    string `gorm:"type:varchar(36);primaryKey"`
	ProcessID      string `gorm:"type:varchar(36);primaryKey"`
	ProxyID        string `gorm:"column:proxy_id;type:varchar(36);primaryKey"`
	ProxyType      string `gorm:"type:varchar(16);primaryKey"`
	Day            string `gorm:"type:varchar(10);primaryKey"`
	LastTrafficOut int64  `gorm:"not null;default:0"`
	Sequence       uint64 `gorm:"not null;default:0"`
	UpdatedAt      time.Time
}

func (*TunnelTrafficMeter) TableName() string { return "tunnel_traffic_meters" }
