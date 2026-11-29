package models

import "time"

// CoreProfile is independent of proxy configuration: projecting upstream
// capabilities must never delete the full inbound/user/route intent.
type CoreProfile struct {
	NodeUUID    string     `json:"node_uuid" gorm:"primaryKey;type:varchar(36)"`
	Core        string     `json:"core" gorm:"primaryKey;type:varchar(16)"`
	Mode        string     `json:"mode"`
	Version     string     `json:"version"`
	AutoUpgrade bool       `json:"auto_upgrade"`
	OperationID string     `json:"operation_id"`
	StatusJSON  string     `json:"-" gorm:"type:longtext"`
	ReportedAt  *time.Time `json:"reported_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

func (CoreProfile) TableName() string { return "nodemgt_core_profiles" }
