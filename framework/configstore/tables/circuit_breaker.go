package tables

import "time"

type TableCircuitBreakerRule struct {
	ID                     uint       `gorm:"primaryKey;autoIncrement" json:"id"`
	Name                   string     `gorm:"type:varchar(255);not null" json:"name"`
	Provider               string     `gorm:"type:varchar(128);index" json:"provider"`
	Model                  string     `gorm:"type:varchar(255);index" json:"model"`
	Enabled                bool       `gorm:"default:true" json:"enabled"`
	FailureThreshold       int        `gorm:"default:5" json:"failure_threshold"`
	SuccessThreshold       int        `gorm:"default:2" json:"success_threshold"`
	TimeoutSeconds         int        `gorm:"default:30" json:"timeout_seconds"`
	HalfOpenMaxRequests    int        `gorm:"default:1" json:"half_open_max_requests"`
	WindowSeconds          int        `gorm:"default:60" json:"window_seconds"`
	AutoRecover            bool       `gorm:"default:true" json:"auto_recover"`
	Description            string     `gorm:"type:text" json:"description"`
	CreatedAt              time.Time  `json:"created_at"`
	UpdatedAt              time.Time  `json:"updated_at"`
	LastStateChangeAt      *time.Time `json:"last_state_change_at"`
}

func (TableCircuitBreakerRule) TableName() string { return "circuit_breaker_rules" }

type TableCircuitBreakerState struct {
	ID               uint       `gorm:"primaryKey;autoIncrement" json:"id"`
	RuleID           uint       `gorm:"uniqueIndex;not null" json:"rule_id"`
	Provider         string     `gorm:"type:varchar(128);index" json:"provider"`
	Model            string     `gorm:"type:varchar(255);index" json:"model"`
	State            string     `gorm:"type:varchar(32);index;default:closed" json:"state"`
	FailureCount     int        `gorm:"default:0" json:"failure_count"`
	SuccessCount     int        `gorm:"default:0" json:"success_count"`
	ConsecutiveFails int        `gorm:"default:0" json:"consecutive_fails"`
	TrippedAt        *time.Time `json:"tripped_at"`
	OpenedAt         *time.Time `json:"opened_at"`
	RetryAfter       *time.Time `json:"retry_after"`
	LastFailureAt    *time.Time `json:"last_failure_at"`
	LastSuccessAt    *time.Time `json:"last_success_at"`
	LastError        string     `gorm:"type:text" json:"last_error"`
	TotalRequests    int64      `gorm:"default:0" json:"total_requests"`
	TotalFailures    int64      `gorm:"default:0" json:"total_failures"`
	TotalRejected    int64      `gorm:"default:0" json:"total_rejected"`
	CreatedAt        time.Time  `json:"created_at"`
	UpdatedAt        time.Time  `json:"updated_at"`
}

func (TableCircuitBreakerState) TableName() string { return "circuit_breaker_states" }

type TableCircuitBreakerEvent struct {
	ID         uint      `gorm:"primaryKey;autoIncrement" json:"id"`
	RuleID     uint      `gorm:"index" json:"rule_id"`
	Provider   string    `gorm:"type:varchar(128);index" json:"provider"`
	Model      string    `gorm:"type:varchar(255);index" json:"model"`
	FromState  string    `gorm:"type:varchar(32)" json:"from_state"`
	ToState    string    `gorm:"type:varchar(32);index" json:"to_state"`
	Reason     string    `gorm:"type:text" json:"reason"`
	ErrorMessage string  `gorm:"type:text" json:"error_message"`
	Timestamp  time.Time `gorm:"index;not null" json:"timestamp"`
}

func (TableCircuitBreakerEvent) TableName() string { return "circuit_breaker_events" }
