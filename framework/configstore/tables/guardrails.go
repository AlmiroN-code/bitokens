package tables

import "time"

type TableGuardrailRule struct {
	ID          uint      `gorm:"primaryKey;autoIncrement" json:"id"`
	Name        string    `gorm:"uniqueIndex;not null" json:"name"`
	Description string    `json:"description"`
	Enabled     bool      `gorm:"default:true" json:"enabled"`
	Phase       string    `gorm:"default:input" json:"phase"`
	Action      string    `gorm:"default:block" json:"action"`
	Pattern     string    `gorm:"type:text" json:"pattern"`
	IsRegex     bool      `gorm:"default:false" json:"is_regex"`
	CaseSensitive bool    `gorm:"default:false" json:"case_sensitive"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func (TableGuardrailRule) TableName() string { return "guardrail_rules" }

type TableGuardrailIncident struct {
	ID          uint      `gorm:"primaryKey;autoIncrement" json:"id"`
	RuleID      *uint     `gorm:"index" json:"rule_id,omitempty"`
	RuleName    string    `json:"rule_name"`
	Phase       string    `json:"phase"`
	Action      string    `json:"action"`
	RequestID   string    `gorm:"index" json:"request_id"`
	Provider    string    `json:"provider"`
	Model       string    `json:"model"`
	MatchedText string    `gorm:"type:text" json:"matched_text"`
	CreatedAt   time.Time `gorm:"index" json:"created_at"`
}

func (TableGuardrailIncident) TableName() string { return "guardrail_incidents" }
