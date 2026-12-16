package tables

import "time"

type TableKeyHealth struct {
	KeyID               string     `gorm:"primaryKey;type:varchar(255)" json:"key_id"`
	Provider            string     `gorm:"type:varchar(128);index" json:"provider"`
	State               string     `gorm:"type:varchar(32);index;default:healthy" json:"state"`
	FailureClass        string     `gorm:"type:varchar(32)" json:"failure_class"`
	LastError           string     `gorm:"type:text" json:"last_error"`
	ConsecutiveFailures int        `gorm:"default:0" json:"consecutive_failures"`
	CooldownUntil       *time.Time `json:"cooldown_until"`
	LastFailureAt       *time.Time `json:"last_failure_at"`
	LastSuccessAt       *time.Time `json:"last_success_at"`
	UpdatedAt           time.Time  `json:"updated_at"`
}

func (TableKeyHealth) TableName() string { return "key_health" }
