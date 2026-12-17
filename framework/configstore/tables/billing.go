package tables

import "time"

// TableRedemption is a redeemable code that credits a fixed amount to a
// customer's balance when used. Mirrors New API's redemption codes.
type TableRedemption struct {
	ID         string     `gorm:"primaryKey;type:varchar(255)" json:"id"`
	Code       string     `gorm:"type:varchar(255);not null;uniqueIndex:idx_billing_redemptions_code" json:"code"`
	Amount     float64    `gorm:"type:numeric;not null" json:"amount"`
	Status     string     `gorm:"type:varchar(32);not null;default:active;index" json:"status"` // active | used | expired
	RedeemedBy *string    `gorm:"type:varchar(255);index" json:"redeemed_by,omitempty"`
	RedeemedAt *time.Time `json:"redeemed_at,omitempty"`
	ExpiresAt  *time.Time `json:"expires_at,omitempty"`
	Note       string     `gorm:"type:text" json:"note,omitempty"`
	CreatedAt  time.Time  `gorm:"index;not null" json:"created_at"`
}

func (TableRedemption) TableName() string { return "billing_redemptions" }

// TableTopUp is a ledger entry recording a balance credit for a customer.
type TableTopUp struct {
	ID           string    `gorm:"primaryKey;type:varchar(255)" json:"id"`
	CustomerID   string    `gorm:"type:varchar(255);not null;index" json:"customer_id"`
	Amount       float64   `gorm:"type:numeric;not null" json:"amount"`
	Method       string    `gorm:"type:varchar(32);not null;default:manual" json:"method"` // manual | redemption | subscription
	RedemptionID *string   `gorm:"type:varchar(255)" json:"redemption_id,omitempty"`
	Note         string    `gorm:"type:text" json:"note,omitempty"`
	CreatedAt    time.Time `gorm:"index;not null" json:"created_at"`
}

func (TableTopUp) TableName() string { return "billing_topups" }

// TableSubscriptionPlan describes a purchasable subscription that grants a
// quota amount to the customer's balance each period.
type TableSubscriptionPlan struct {
	ID          string    `gorm:"primaryKey;type:varchar(255)" json:"id"`
	Name        string    `gorm:"type:varchar(255);not null" json:"name"`
	Amount      float64   `gorm:"type:numeric;not null" json:"amount"`       // price
	Period      string    `gorm:"type:varchar(32);not null" json:"period"`   // day | month | year
	QuotaAmount float64   `gorm:"type:numeric;not null" json:"quota_amount"` // credited per period
	Enabled     bool      `gorm:"default:true" json:"enabled"`
	CreatedAt   time.Time `gorm:"index;not null" json:"created_at"`
}

func (TableSubscriptionPlan) TableName() string { return "billing_subscription_plans" }

// TableSubscriptionOrder is a customer's subscription to a plan.
type TableSubscriptionOrder struct {
	ID        string     `gorm:"primaryKey;type:varchar(255)" json:"id"`
	CustomerID string    `gorm:"type:varchar(255);not null;index" json:"customer_id"`
	PlanID    string     `gorm:"type:varchar(255);not null;index" json:"plan_id"`
	Status    string     `gorm:"type:varchar(32);not null;default:active;index" json:"status"` // pending | active | expired
	StartedAt *time.Time `json:"started_at,omitempty"`
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
	CreatedAt time.Time  `gorm:"index;not null" json:"created_at"`
}

func (TableSubscriptionOrder) TableName() string { return "billing_subscription_orders" }

// TableBillingIdempotency records the outcome of a mutating billing request keyed
// by a client-supplied Idempotency-Key, so a retried request (timeout, double
// click, network replay) returns the original result instead of crediting or
// charging twice. Scoped per operation so the same key can be reused across
// different endpoints without collision.
type TableBillingIdempotency struct {
	ID           string    `gorm:"primaryKey;type:varchar(255)" json:"id"`
	Key          string    `gorm:"type:varchar(255);not null;uniqueIndex:idx_billing_idem_key_op" json:"key"`
	Operation    string    `gorm:"type:varchar(64);not null;uniqueIndex:idx_billing_idem_key_op" json:"operation"`
	ResponseJSON string    `gorm:"type:text;not null" json:"response_json"`
	CreatedAt    time.Time `gorm:"index;not null" json:"created_at"`
}

func (TableBillingIdempotency) TableName() string { return "billing_idempotency" }
