package tables

import "time"

type TableAuditLog struct {
	ID           int64     `gorm:"primaryKey;autoIncrement" json:"id"`
	Timestamp    time.Time `gorm:"index;not null" json:"timestamp"`
	Actor        string    `gorm:"type:varchar(255);index" json:"actor"`
	ActorType    string    `gorm:"type:varchar(32)" json:"actor_type"`
	Action       string    `gorm:"type:varchar(128);index" json:"action"`
	ResourceType string    `gorm:"type:varchar(64);index" json:"resource_type"`
	ResourceID   string    `gorm:"type:varchar(255);index" json:"resource_id"`
	ResourceName string    `gorm:"type:text" json:"resource_name"`
	Status       string    `gorm:"type:varchar(32);index" json:"status"`
	Details      string    `gorm:"type:text" json:"details"`
	Changes      string    `gorm:"type:text" json:"changes"`
	Method       string    `gorm:"type:varchar(16)" json:"method"`
	Path         string    `gorm:"type:text" json:"path"`
	StatusCode   int       `json:"status_code"`
	IP           string    `gorm:"type:varchar(64)" json:"ip"`
	UserAgent    string    `gorm:"type:text" json:"user_agent"`
}

func (TableAuditLog) TableName() string { return "audit_logs" }
