package tables

import "time"

type TableAlertChannel struct {
	ID                  uint                   `gorm:"primaryKey;autoIncrement" json:"id"`
	Name                string                 `gorm:"type:varchar(255);uniqueIndex;not null" json:"name"`
	Type                string                 `gorm:"type:varchar(32);not null" json:"type"`
	Enabled             bool                   `gorm:"default:true" json:"enabled"`
	ConfigJSON          string                 `gorm:"type:text" json:"-"`
	MinSeverity         string                 `gorm:"type:varchar(16);default:info" json:"min_severity"`
	LastSuccessAt       *time.Time             `json:"last_success_at"`
	LastFailureAt       *time.Time             `json:"last_failure_at"`
	LastError           string                 `gorm:"type:text" json:"last_error"`
	CreatedAt           time.Time              `json:"created_at"`
	UpdatedAt           time.Time              `json:"updated_at"`
	Config              map[string]any         `gorm:"-" json:"config,omitempty"`
}

func (TableAlertChannel) TableName() string { return "alert_channels" }

type TableAlertRule struct {
	ID              uint       `gorm:"primaryKey;autoIncrement" json:"id"`
	Name            string     `gorm:"type:varchar(255);not null" json:"name"`
	Description     string     `gorm:"type:text" json:"description"`
	Metric          string     `gorm:"type:varchar(128);index;not null" json:"metric"`
	Condition       string     `gorm:"type:varchar(16);default:gt" json:"condition"`
	Threshold       float64    `gorm:"default:0" json:"threshold"`
	WindowSeconds   int        `gorm:"default:60" json:"window_seconds"`
	Severity        string     `gorm:"type:varchar(16);default:warning" json:"severity"`
	Enabled         bool       `gorm:"default:true" json:"enabled"`
	CooldownSeconds int        `gorm:"default:300" json:"cooldown_seconds"`
	ChannelIDsJSON  string     `gorm:"type:text" json:"-"`
	Provider        string     `gorm:"type:varchar(128)" json:"provider"`
	Model           string     `gorm:"type:varchar(255)" json:"model"`
	LastTriggeredAt *time.Time `json:"last_triggered_at"`
	LastState       string     `gorm:"type:varchar(16);default:ok" json:"last_state"`
	LastValue       *float64   `json:"last_value"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
	ChannelIDs      []uint     `gorm:"-" json:"channel_ids,omitempty"`
}

func (TableAlertRule) TableName() string { return "alert_rules" }

type TableAlertHistory struct {
	ID          uint       `gorm:"primaryKey;autoIncrement" json:"id"`
	RuleID      *uint      `gorm:"index" json:"rule_id"`
	RuleName    string     `gorm:"type:varchar(255);index" json:"rule_name"`
	ChannelID   *uint      `gorm:"index" json:"channel_id"`
	ChannelName string     `gorm:"type:varchar(255)" json:"channel_name"`
	ChannelType string     `gorm:"type:varchar(32)" json:"channel_type"`
	Severity    string     `gorm:"type:varchar(16);index" json:"severity"`
	Status      string     `gorm:"type:varchar(16);index" json:"status"`
	Metric      string     `gorm:"type:varchar(128)" json:"metric"`
	Value       *float64   `json:"value"`
	Threshold   *float64   `json:"threshold"`
	Title       string     `gorm:"type:varchar(255)" json:"title"`
	Message     string     `gorm:"type:text" json:"message"`
	Provider    string     `gorm:"type:varchar(128)" json:"provider"`
	Model       string     `gorm:"type:varchar(255)" json:"model"`
	Error       string     `gorm:"type:text" json:"error"`
	TriggeredAt time.Time  `gorm:"index;not null" json:"triggered_at"`
	DeliveredAt *time.Time `json:"delivered_at"`
}

func (TableAlertHistory) TableName() string { return "alert_history" }
