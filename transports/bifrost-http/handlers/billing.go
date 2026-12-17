package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strconv"
	"strings"
	"time"

	"github.com/bytedance/sonic"
	"github.com/fasthttp/router"
	"github.com/maximhq/bifrost/core/schemas"
	"github.com/maximhq/bifrost/framework/configstore"
	"github.com/maximhq/bifrost/framework/configstore/tables"
	"github.com/maximhq/bifrost/framework/webhooks"
	"github.com/maximhq/bifrost/transports/v2/bifrost-http/lib"
	"github.com/valyala/fasthttp"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// BillingHandler exposes the billing MVP: redemption codes, manual top-ups,
// subscription plans and orders, plus customer balance. Balance is enforced as a
// lifetime budget row linked to the customer (see balanceBudget), so spend
// deducts from it and a zero balance blocks inference.
type BillingHandler struct {
	store configstore.ConfigStore
	gov   GovernanceManager
	hooks *webhooks.Dispatcher
}

func NewBillingHandler(store configstore.ConfigStore) *BillingHandler {
	return &BillingHandler{store: store}
}

// SetGovernanceManager wires the manager used to reload a customer into the hot
// enforcement map after its balance changes. Without it, balance edits still
// persist but only take effect for the running process on next reload.
func (h *BillingHandler) SetGovernanceManager(gov GovernanceManager) {
	h.gov = gov
}

// SetWebhookDispatcher wires the dispatcher used to fan billing events out to
// registered webhook endpoints. Optional: without it, no events are emitted.
func (h *BillingHandler) SetWebhookDispatcher(d *webhooks.Dispatcher) {
	h.hooks = d
}

// emitBillingEvent fires a billing webhook to subscribed endpoints, best-effort.
func (h *BillingHandler) emitBillingEvent(event tables.WebhookEvent, data map[string]any) {
	if h.hooks == nil {
		return
	}
	h.hooks.NotifyBillingEvent(context.Background(), event, data)
}

func (h *BillingHandler) RegisterRoutes(r *router.Router, middlewares ...schemas.BifrostHTTPMiddleware) {
	r.GET("/api/billing/redemptions", lib.ChainMiddlewares(h.listRedemptions, middlewares...))
	r.POST("/api/billing/redemptions", lib.ChainMiddlewares(h.createRedemptions, middlewares...))
	r.DELETE("/api/billing/redemptions/{id}", lib.ChainMiddlewares(h.deleteRedemption, middlewares...))
	r.POST("/api/billing/redemptions/redeem", lib.ChainMiddlewares(h.redeem, middlewares...))
	r.GET("/api/billing/topups", lib.ChainMiddlewares(h.listTopUps, middlewares...))
	r.POST("/api/billing/topups", lib.ChainMiddlewares(h.createTopUp, middlewares...))
	r.GET("/api/billing/plans", lib.ChainMiddlewares(h.listPlans, middlewares...))
	r.POST("/api/billing/plans", lib.ChainMiddlewares(h.createPlan, middlewares...))
	r.DELETE("/api/billing/plans/{id}", lib.ChainMiddlewares(h.deletePlan, middlewares...))
	r.GET("/api/billing/subscriptions", lib.ChainMiddlewares(h.listSubscriptions, middlewares...))
	r.POST("/api/billing/subscriptions", lib.ChainMiddlewares(h.createSubscription, middlewares...))
	r.GET("/api/billing/export.csv", lib.ChainMiddlewares(h.exportUsageCSV, middlewares...))
	// key-check is the one deliberately public route: a customer pastes their own
	// key to self-verify it, so no auth middleware is chained.
	r.GET("/api/billing/key-check", lib.ChainMiddlewares(h.keyCheck))
}

func (h *BillingHandler) db() (*gorm.DB, error) {
	if h.store == nil {
		return nil, errors.New("config store is not available")
	}
	return h.store.DB(), nil
}

// requireAdmin gates the money-management endpoints. Redeem stays open because it
// is the customer-facing operation; everything that creates money (top-ups,
// codes, plans) or spends a customer's balance for them (subscriptions) must be
// an authenticated admin (IsLocalAdminContextKey) or an auth-disabled deployment
// where the network is trusted by configuration (isAuthBypassed).
func requireAdmin(ctx *fasthttp.RequestCtx) bool {
	if localAdmin, _ := ctx.UserValue(schemas.IsLocalAdminContextKey).(bool); localAdmin {
		return true
	}
	if isAuthBypassed(ctx) {
		return true
	}
	SendError(ctx, fasthttp.StatusForbidden, "Only administrators can perform billing management operations")
	return false
}

// billingActor reports whether the caller is an admin and, when not, the user id
// the auth middleware placed on the context. Customer-scoped operations use it to
// reject a non-admin trying to act on a customer_id they are not: an OSS
// deployment has no user-to-customer directory, so a body customer_id from a
// non-admin is untrustworthy and is refused rather than guessed.
func billingActor(ctx *fasthttp.RequestCtx) (admin bool, userID string) {
	admin, _ = ctx.UserValue(schemas.IsLocalAdminContextKey).(bool)
	if !admin && isAuthBypassed(ctx) {
		admin = true
	}
	userID, _ = ctx.UserValue(schemas.BifrostContextKeyUserID).(string)
	return admin, userID
}

// billingIdempotencyKey returns the caller's Idempotency-Key header, or empty.
func billingIdempotencyKey(ctx *fasthttp.RequestCtx) string {
	return strings.TrimSpace(string(ctx.Request.Header.Peek("Idempotency-Key")))
}

const (
	billingDefaultPageSize = 100
	billingMaxPageSize     = 500
)

// billingPagination reads limit/offset from the query string and clamps them so a
// growing ledger table cannot be dumped in one unbounded response.
func billingPagination(ctx *fasthttp.RequestCtx) (limit, offset int) {
	limit = billingDefaultPageSize
	if v := ctx.QueryArgs().Peek("limit"); len(v) > 0 {
		if n, err := strconv.Atoi(string(v)); err == nil && n > 0 {
			limit = n
		}
	}
	if limit > billingMaxPageSize {
		limit = billingMaxPageSize
	}
	if v := ctx.QueryArgs().Peek("offset"); len(v) > 0 {
		if n, err := strconv.Atoi(string(v)); err == nil && n > 0 {
			offset = n
		}
	}
	return limit, offset
}

// billingIdempotentReplay checks whether this key+operation was served before and
// replays the stored response. A false return means the caller should proceed.
func (h *BillingHandler) billingIdempotentReplay(ctx *fasthttp.RequestCtx, key, operation string) bool {
	if key == "" {
		return false
	}
	db, err := h.db()
	if err != nil {
		return false
	}
	var rec tables.TableBillingIdempotency
	err = db.WithContext(context.Background()).
		Where("key = ? AND operation = ?", key, operation).First(&rec).Error
	if err != nil {
		return false
	}
	ctx.Response.Header.Set("Idempotency-Replayed", "true")
	SendJSON(ctx, json.RawMessage(rec.ResponseJSON))
	return true
}

// billingIdempotentRecord persists the response body for a key+operation so a
// retry replays it. A unique-index race with a concurrent first attempt resolves
// as replay-on-next-retry; the current response is still returned.
func (h *BillingHandler) billingIdempotentRecord(key, operation, response string) {
	if key == "" {
		return
	}
	db, err := h.db()
	if err != nil {
		return
	}
	rec := tables.TableBillingIdempotency{
		ID:           uuid.NewString(),
		Key:          key,
		Operation:    operation,
		ResponseJSON: response,
		CreatedAt:    time.Now().UTC(),
	}
	if err := db.WithContext(context.Background()).Create(&rec).Error; err != nil {
		log.Printf("[billing] idempotency record for key %s op %s failed: %v", key, operation, err)
	}
}

func (h *BillingHandler) listRedemptions(ctx *fasthttp.RequestCtx) {
	if !requireAdmin(ctx) {
		return
	}
	db, err := h.db()
	if err != nil {
		SendError(ctx, fasthttp.StatusServiceUnavailable, err.Error())
		return
	}
	limit, offset := billingPagination(ctx)
	var rows []tables.TableRedemption
	if err := db.WithContext(context.Background()).Order("created_at DESC").Limit(limit).Offset(offset).Find(&rows).Error; err != nil {
		SendError(ctx, fasthttp.StatusInternalServerError, err.Error())
		return
	}
	SendJSON(ctx, rows)
}

type createRedemptionsRequest struct {
	Amount float64 `json:"amount"`
	Count  int     `json:"count"`
	Note   string  `json:"note"`
}

func (h *BillingHandler) createRedemptions(ctx *fasthttp.RequestCtx) {
	if !requireAdmin(ctx) {
		return
	}
	db, err := h.db()
	if err != nil {
		SendError(ctx, fasthttp.StatusServiceUnavailable, err.Error())
		return
	}
	var req createRedemptionsRequest
	if err := sonic.Unmarshal(ctx.PostBody(), &req); err != nil {
		SendError(ctx, fasthttp.StatusBadRequest, "invalid request payload")
		return
	}
	if req.Amount <= 0 {
		SendError(ctx, fasthttp.StatusBadRequest, "amount must be greater than 0")
		return
	}
	if req.Count <= 0 {
		req.Count = 1
	}
	if req.Count > 100 {
		SendError(ctx, fasthttp.StatusBadRequest, "count must be 100 or less")
		return
	}
	now := time.Now().UTC()
	created := make([]tables.TableRedemption, 0, req.Count)
	for i := 0; i < req.Count; i++ {
		created = append(created, tables.TableRedemption{
			ID:        uuid.NewString(),
			Code:      newRedemptionCode(),
			Amount:    req.Amount,
			Status:    "active",
			Note:      req.Note,
			CreatedAt: now,
		})
	}
	if err := db.WithContext(context.Background()).Create(&created).Error; err != nil {
		SendError(ctx, fasthttp.StatusInternalServerError, err.Error())
		return
	}
	SendJSON(ctx, created)
}

func (h *BillingHandler) deleteRedemption(ctx *fasthttp.RequestCtx) {
	if !requireAdmin(ctx) {
		return
	}
	db, err := h.db()
	if err != nil {
		SendError(ctx, fasthttp.StatusServiceUnavailable, err.Error())
		return
	}
	id := ctx.UserValue("id").(string)
	if err := db.WithContext(context.Background()).Delete(&tables.TableRedemption{}, "id = ?", id).Error; err != nil {
		SendError(ctx, fasthttp.StatusInternalServerError, err.Error())
		return
	}
	SendJSON(ctx, map[string]any{"ok": true})
}

type redeemRequest struct {
	Code       string `json:"code"`
	CustomerID string `json:"customer_id"`
}

func (h *BillingHandler) redeem(ctx *fasthttp.RequestCtx) {
	db, err := h.db()
	if err != nil {
		SendError(ctx, fasthttp.StatusServiceUnavailable, err.Error())
		return
	}
	var req redeemRequest
	if err := sonic.Unmarshal(ctx.PostBody(), &req); err != nil {
		SendError(ctx, fasthttp.StatusBadRequest, "invalid request payload")
		return
	}
	req.Code = strings.TrimSpace(req.Code)
	if req.Code == "" || req.CustomerID == "" {
		SendError(ctx, fasthttp.StatusBadRequest, "code and customer_id are required")
		return
	}
	// OSS has no trustworthy mapping from an authenticated session to a customer,
	// so a non-admin must never be able to credit an arbitrary customer_id.
	if admin, _ := billingActor(ctx); !admin {
		SendError(ctx, fasthttp.StatusForbidden, "Only administrators can redeem codes for a customer")
		return
	}
	idemKey := billingIdempotencyKey(ctx)
	if h.billingIdempotentReplay(ctx, idemKey, "redeem") {
		return
	}
	bg := context.Background()
	var result tables.TableRedemption
	err = db.WithContext(bg).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("code = ?", req.Code).First(&result).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return fmt.Errorf("redemption code not found")
			}
			return err
		}
		if result.ExpiresAt != nil && result.ExpiresAt.Before(time.Now().UTC()) {
			return fmt.Errorf("redemption code has expired")
		}
		now := time.Now().UTC()
		customerID := req.CustomerID
		// Claim the code with a conditional update so two concurrent redeems of the
		// same code cannot both pass the status check and both credit the balance.
		// The row count is the arbitration: exactly one caller flips active->used.
		claim := tx.Model(&tables.TableRedemption{}).
			Where("id = ? AND status = ?", result.ID, "active").
			Updates(map[string]any{
				"status":      "used",
				"redeemed_by": customerID,
				"redeemed_at": now,
			})
		if claim.Error != nil {
			return claim.Error
		}
		if claim.RowsAffected != 1 {
			return fmt.Errorf("redemption code is no longer active")
		}
		if err := creditBalance(tx, customerID, result.Amount, "redemption", &result.ID, "Redemption "+result.Code); err != nil {
			return err
		}
		result.Status = "used"
		result.RedeemedBy = &customerID
		result.RedeemedAt = &now
		return nil
	})
	if err != nil {
		SendError(ctx, fasthttp.StatusBadRequest, err.Error())
		return
	}
	h.reloadCustomer(req.CustomerID)
	if body, mErr := sonic.Marshal(result); mErr == nil {
		h.billingIdempotentRecord(idemKey, "redeem", string(body))
	}
	h.emitBillingEvent(tables.WebhookEventBillingRedemption, map[string]any{
		"customer_id":     req.CustomerID,
		"redemption_id":   result.ID,
		"redemption_code": result.Code,
		"amount":          result.Amount,
		"redeemed_by":     result.RedeemedBy,
		"redeemed_at":     result.RedeemedAt,
	})
	SendJSON(ctx, result)
}

func (h *BillingHandler) listTopUps(ctx *fasthttp.RequestCtx) {
	if !requireAdmin(ctx) {
		return
	}
	db, err := h.db()
	if err != nil {
		SendError(ctx, fasthttp.StatusServiceUnavailable, err.Error())
		return
	}
	q := db.WithContext(context.Background()).Order("created_at DESC")
	if cid := string(ctx.QueryArgs().Peek("customer_id")); cid != "" {
		q = q.Where("customer_id = ?", cid)
	}
	limit, offset := billingPagination(ctx)
	var rows []tables.TableTopUp
	if err := q.Limit(limit).Offset(offset).Find(&rows).Error; err != nil {
		SendError(ctx, fasthttp.StatusInternalServerError, err.Error())
		return
	}
	SendJSON(ctx, rows)
}

type createTopUpRequest struct {
	CustomerID string  `json:"customer_id"`
	Amount     float64 `json:"amount"`
	Note       string  `json:"note"`
}

func (h *BillingHandler) createTopUp(ctx *fasthttp.RequestCtx) {
	if !requireAdmin(ctx) {
		return
	}
	db, err := h.db()
	if err != nil {
		SendError(ctx, fasthttp.StatusServiceUnavailable, err.Error())
		return
	}
	var req createTopUpRequest
	if err := sonic.Unmarshal(ctx.PostBody(), &req); err != nil {
		SendError(ctx, fasthttp.StatusBadRequest, "invalid request payload")
		return
	}
	if req.CustomerID == "" {
		SendError(ctx, fasthttp.StatusBadRequest, "customer_id is required")
		return
	}
	if req.Amount == 0 {
		SendError(ctx, fasthttp.StatusBadRequest, "amount must be non-zero")
		return
	}
	idemKey := billingIdempotencyKey(ctx)
	if h.billingIdempotentReplay(ctx, idemKey, "topup") {
		return
	}
	bg := context.Background()
	var entry tables.TableTopUp
	err = db.WithContext(bg).Transaction(func(tx *gorm.DB) error {
		if err := creditBalance(tx, req.CustomerID, req.Amount, "manual", nil, req.Note); err != nil {
			return err
		}
		entry = tables.TableTopUp{
			ID:         uuid.NewString(),
			CustomerID: req.CustomerID,
			Amount:     req.Amount,
			Method:     "manual",
			Note:       req.Note,
			CreatedAt:  time.Now().UTC(),
		}
		return tx.Create(&entry).Error
	})
	if err != nil {
		SendError(ctx, fasthttp.StatusBadRequest, err.Error())
		return
	}
	h.reloadCustomer(req.CustomerID)
	if body, mErr := sonic.Marshal(entry); mErr == nil {
		h.billingIdempotentRecord(idemKey, "topup", string(body))
	}
	h.emitBillingEvent(tables.WebhookEventBillingTopUp, map[string]any{
		"customer_id": entry.CustomerID,
		"amount":      entry.Amount,
		"method":      entry.Method,
		"note":        entry.Note,
		"topup_id":    entry.ID,
	})
	SendJSON(ctx, entry)
}

func (h *BillingHandler) listPlans(ctx *fasthttp.RequestCtx) {
	db, err := h.db()
	if err != nil {
		SendError(ctx, fasthttp.StatusServiceUnavailable, err.Error())
		return
	}
	limit, offset := billingPagination(ctx)
	var rows []tables.TableSubscriptionPlan
	if err := db.WithContext(context.Background()).Order("created_at DESC").Limit(limit).Offset(offset).Find(&rows).Error; err != nil {
		SendError(ctx, fasthttp.StatusInternalServerError, err.Error())
		return
	}
	SendJSON(ctx, rows)
}

type planRequest struct {
	Name        string  `json:"name"`
	Amount      float64 `json:"amount"`
	Period      string  `json:"period"`
	QuotaAmount float64 `json:"quota_amount"`
	Enabled     *bool   `json:"enabled"`
}

func (h *BillingHandler) createPlan(ctx *fasthttp.RequestCtx) {
	if !requireAdmin(ctx) {
		return
	}
	db, err := h.db()
	if err != nil {
		SendError(ctx, fasthttp.StatusServiceUnavailable, err.Error())
		return
	}
	var req planRequest
	if err := sonic.Unmarshal(ctx.PostBody(), &req); err != nil {
		SendError(ctx, fasthttp.StatusBadRequest, "invalid request payload")
		return
	}
	if strings.TrimSpace(req.Name) == "" {
		SendError(ctx, fasthttp.StatusBadRequest, "name is required")
		return
	}
	switch req.Period {
	case "day", "month", "year":
	default:
		SendError(ctx, fasthttp.StatusBadRequest, "period must be day, month or year")
		return
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	plan := tables.TableSubscriptionPlan{
		ID:          uuid.NewString(),
		Name:        req.Name,
		Amount:      req.Amount,
		Period:      req.Period,
		QuotaAmount: req.QuotaAmount,
		Enabled:     enabled,
		CreatedAt:   time.Now().UTC(),
	}
	if err := db.WithContext(context.Background()).Create(&plan).Error; err != nil {
		SendError(ctx, fasthttp.StatusInternalServerError, err.Error())
		return
	}
	SendJSON(ctx, plan)
}

func (h *BillingHandler) deletePlan(ctx *fasthttp.RequestCtx) {
	if !requireAdmin(ctx) {
		return
	}
	db, err := h.db()
	if err != nil {
		SendError(ctx, fasthttp.StatusServiceUnavailable, err.Error())
		return
	}
	id := ctx.UserValue("id").(string)
	if err := db.WithContext(context.Background()).Delete(&tables.TableSubscriptionPlan{}, "id = ?", id).Error; err != nil {
		SendError(ctx, fasthttp.StatusInternalServerError, err.Error())
		return
	}
	SendJSON(ctx, map[string]any{"ok": true})
}

func (h *BillingHandler) listSubscriptions(ctx *fasthttp.RequestCtx) {
	if !requireAdmin(ctx) {
		return
	}
	db, err := h.db()
	if err != nil {
		SendError(ctx, fasthttp.StatusServiceUnavailable, err.Error())
		return
	}
	limit, offset := billingPagination(ctx)
	q := db.WithContext(context.Background()).Order("created_at DESC")
	if cid := string(ctx.QueryArgs().Peek("customer_id")); cid != "" {
		q = q.Where("customer_id = ?", cid)
	}
	var rows []tables.TableSubscriptionOrder
	if err := q.Limit(limit).Offset(offset).Find(&rows).Error; err != nil {
		SendError(ctx, fasthttp.StatusInternalServerError, err.Error())
		return
	}
	SendJSON(ctx, rows)
}

type createSubscriptionRequest struct {
	CustomerID string `json:"customer_id"`
	PlanID     string `json:"plan_id"`
}

func (h *BillingHandler) createSubscription(ctx *fasthttp.RequestCtx) {
	if !requireAdmin(ctx) {
		return
	}
	db, err := h.db()
	if err != nil {
		SendError(ctx, fasthttp.StatusServiceUnavailable, err.Error())
		return
	}
	var req createSubscriptionRequest
	if err := sonic.Unmarshal(ctx.PostBody(), &req); err != nil {
		SendError(ctx, fasthttp.StatusBadRequest, "invalid request payload")
		return
	}
	if req.CustomerID == "" || req.PlanID == "" {
		SendError(ctx, fasthttp.StatusBadRequest, "customer_id and plan_id are required")
		return
	}
	idemKey := billingIdempotencyKey(ctx)
	if h.billingIdempotentReplay(ctx, idemKey, "subscribe") {
		return
	}
	bg := context.Background()
	var order tables.TableSubscriptionOrder
	var plan tables.TableSubscriptionPlan
	err = db.WithContext(bg).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("id = ?", req.PlanID).First(&plan).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return fmt.Errorf("plan not found")
			}
			return err
		}
		if !plan.Enabled {
			return fmt.Errorf("plan is disabled")
		}
		// The plan is bought out of the customer's prepaid balance: charge the
		// price before activating, so an underfunded customer cannot get a free
		// subscription. debitBalance fails atomically if the balance is short.
		if err := debitBalance(tx, req.CustomerID, plan.Amount, "Subscription "+plan.Name); err != nil {
			return err
		}
		now := time.Now().UTC()
		expires := addPeriod(now, plan.Period)
		order = tables.TableSubscriptionOrder{
			ID:         uuid.NewString(),
			CustomerID: req.CustomerID,
			PlanID:     plan.ID,
			Status:     "active",
			StartedAt:  &now,
			ExpiresAt:  &expires,
			CreatedAt:  now,
		}
		return tx.Create(&order).Error
	})
	if err != nil {
		SendError(ctx, fasthttp.StatusBadRequest, err.Error())
		return
	}
	h.reloadCustomer(req.CustomerID)
	if body, mErr := sonic.Marshal(order); mErr == nil {
		h.emitBillingEvent(tables.WebhookEventBillingSubscription, map[string]any{
			"customer_id":     order.CustomerID,
			"plan_id":         order.PlanID,
			"subscription_id": order.ID,
			"amount":          plan.Amount,
			"period":          plan.Period,
		})
		h.billingIdempotentRecord(idemKey, "subscribe", string(body))
	}
	SendJSON(ctx, order)
}

// creditBalance adds amount to a customer's balance, raises the linked lifetime
// budget's MaxLimit by the same amount (so the enforcement path can spend it),
// and stamps the update time. All three writes share the caller's transaction.
func creditBalance(tx *gorm.DB, customerID string, amount float64, method string, redemptionID *string, note string) error {
	now := time.Now().UTC()
	res := tx.Model(&tables.TableCustomer{}).Where("id = ?", customerID).Updates(map[string]any{
		"balance":            gorm.Expr("balance + ?", amount),
		"balance_updated_at": now,
	})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return fmt.Errorf("customer not found")
	}
	if err := raiseBalanceBudget(tx, customerID, amount); err != nil {
		return err
	}
	entry := tables.TableTopUp{
		ID:           uuid.NewString(),
		CustomerID:   customerID,
		Amount:       amount,
		Method:       method,
		RedemptionID: redemptionID,
		Note:         note,
		CreatedAt:    now,
	}
	return tx.Create(&entry).Error
}

// raiseBalanceBudget finds the customer's balance budget and raises its MaxLimit
// by amount, creating it on first use. The balance budget is the customer's one
// lifetime budget: ResetDuration is empty, so budgetResetTarget never fires and
// usage accumulates against MaxLimit until the balance is topped up again. That
// budget row is what the governance enforcement path charges against, so this is
// what makes topped-up funds spendable; TableCustomer.balance is only a display
// cache of the same money.
func raiseBalanceBudget(tx *gorm.DB, customerID string, amount float64) error {
	var budget tables.TableBudget
	err := tx.Where("customer_id = ? AND reset_duration = ?", customerID, "").First(&budget).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		budget = tables.TableBudget{
			ID:            uuid.NewString(),
			MaxLimit:      amount,
			ResetDuration: "",
			LastReset:     time.Now().UTC(),
			CurrentUsage:  0,
			CustomerID:    &customerID,
		}
		return tx.Create(&budget).Error
	}
	if err != nil {
		return err
	}
	return tx.Model(&tables.TableBudget{}).Where("id = ?", budget.ID).
		Update("max_limit", gorm.Expr("max_limit + ?", amount)).Error
}

// debitBalance charges amount against a customer's balance and lowers the linked
// lifetime budget's MaxLimit by the same amount, so a subscription purchase is
// paid for out of the prepaid balance and the enforcement path sees the reduced
// ceiling. The customer update is conditional on sufficient funds, so two
// concurrent purchases cannot overdraw the balance. Returns an error when the
// balance is short. All writes share the caller's transaction.
func debitBalance(tx *gorm.DB, customerID string, amount float64, note string) error {
	if amount <= 0 {
		return fmt.Errorf("charge amount must be positive")
	}
	now := time.Now().UTC()
	res := tx.Model(&tables.TableCustomer{}).
		Where("id = ? AND balance >= ?", customerID, amount).
		Updates(map[string]any{
			"balance":            gorm.Expr("balance - ?", amount),
			"balance_updated_at": now,
		})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return fmt.Errorf("insufficient balance")
	}
	if err := raiseBalanceBudget(tx, customerID, -amount); err != nil {
		return err
	}
	entry := tables.TableTopUp{
		ID:         uuid.NewString(),
		CustomerID: customerID,
		Amount:     -amount,
		Method:     "subscription",
		Note:       note,
		CreatedAt:  now,
	}
	return tx.Create(&entry).Error
}

// reloadCustomer refreshes the customer in the governance hot map so a balance
// change is visible to enforcement without a process restart. Best-effort: a
// missing manager or reload error is logged, not surfaced to the caller, since
// exportUsageCSV streams the billing ledger as CSV so an operator can reconcile
// prepaid balances in a spreadsheet. Filters: customer_id, from, to (RFC3339).
func (h *BillingHandler) exportUsageCSV(ctx *fasthttp.RequestCtx) {
	if !requireAdmin(ctx) {
		return
	}
	db, err := h.db()
	if err != nil {
		SendError(ctx, fasthttp.StatusServiceUnavailable, err.Error())
		return
	}
	q := db.WithContext(context.Background()).Model(&tables.TableTopUp{}).Order("created_at ASC")
	if cid := strings.TrimSpace(string(ctx.QueryArgs().Peek("customer_id"))); cid != "" {
		q = q.Where("customer_id = ?", cid)
	}
	if from := strings.TrimSpace(string(ctx.QueryArgs().Peek("from"))); from != "" {
		ts, err := time.Parse(time.RFC3339, from)
		if err != nil {
			SendError(ctx, fasthttp.StatusBadRequest, "from must be RFC3339")
			return
		}
		q = q.Where("created_at >= ?", ts.UTC())
	}
	if to := strings.TrimSpace(string(ctx.QueryArgs().Peek("to"))); to != "" {
		ts, err := time.Parse(time.RFC3339, to)
		if err != nil {
			SendError(ctx, fasthttp.StatusBadRequest, "to must be RFC3339")
			return
		}
		q = q.Where("created_at <= ?", ts.UTC())
	}
	var rows []tables.TableTopUp
	if err := q.Find(&rows).Error; err != nil {
		SendError(ctx, fasthttp.StatusInternalServerError, err.Error())
		return
	}
	var buf bytes.Buffer
	buf.WriteString("customer_id,amount,method,note,redemption_id,created_at\n")
	for _, r := range rows {
		buf.WriteString(csvEscape(r.CustomerID))
		buf.WriteByte(',')
		buf.WriteString(strconv.FormatFloat(r.Amount, 'f', -1, 64))
		buf.WriteByte(',')
		buf.WriteString(csvEscape(r.Method))
		buf.WriteByte(',')
		buf.WriteString(csvEscape(r.Note))
		buf.WriteByte(',')
		if r.RedemptionID != nil {
			buf.WriteString(csvEscape(*r.RedemptionID))
		}
		buf.WriteByte(',')
		buf.WriteString(csvEscape(r.CreatedAt.UTC().Format(time.RFC3339)))
		buf.WriteByte('\n')
	}
	ctx.SetContentType("text/csv; charset=utf-8")
	ctx.Response.Header.Set("Content-Disposition", `attachment; filename="billing_usage.csv"`)
	ctx.SetBody(buf.Bytes())
}

// csvEscape quotes a CSV field when it contains a delimiter, quote or newline.
func csvEscape(v string) string {
	if !strings.ContainsAny(v, ",\"\n\r") {
		return v
	}
	return `"` + strings.ReplaceAll(v, `"`, `""`) + `"`
}

// the DB write already succeeded and the next reload picks it up.
func (h *BillingHandler) reloadCustomer(customerID string) {
	if h.gov == nil || customerID == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := h.gov.ReloadCustomer(ctx, customerID); err != nil {
		log.Printf("[billing] failed to reload customer %s into governance store: %v", customerID, err)
	}
}

func addPeriod(t time.Time, period string) time.Time {
	switch period {
	case "day":
		return t.AddDate(0, 0, 1)
	case "year":
		return t.AddDate(1, 0, 0)
	default:
		return t.AddDate(0, 1, 0)
	}
}

func newRedemptionCode() string {
	return strings.ToUpper(strings.ReplaceAll(uuid.NewString(), "-", ""))[:16]
}

// keyCheck is the public, unauthenticated self-service endpoint a customer uses
// to confirm their own key is live and how much budget it has left. It reveals
// nothing beyond the key holder already possesses: the key value is the secret,
// and only a non-sensitive status summary comes back.
func (h *BillingHandler) keyCheck(ctx *fasthttp.RequestCtx) {
	if h.store == nil {
		SendError(ctx, fasthttp.StatusServiceUnavailable, "config store is not available")
		return
	}
	key := strings.TrimSpace(string(ctx.QueryArgs().Peek("key")))
	if key == "" {
		SendError(ctx, fasthttp.StatusBadRequest, "key is required")
		return
	}
	vk, err := h.store.GetVirtualKeyByValue(context.Background(), key)
	if err != nil || vk == nil {
		SendError(ctx, fasthttp.StatusNotFound, "key not found")
		return
	}
	status := "active"
	if !vk.IsActiveValue() {
		status = "inactive"
	} else if vk.ExpiresAt != nil && vk.ExpiresAt.Before(time.Now().UTC()) {
		status = "expired"
	}
	resp := map[string]any{
		"valid":  status == "active",
		"status": status,
		"name":   vk.Name,
	}
	if vk.ExpiresAt != nil {
		resp["expires_at"] = vk.ExpiresAt.UTC().Format(time.RFC3339)
	}
	if len(vk.Budgets) > 0 {
		limit, used := 0.0, 0.0
		for _, b := range vk.Budgets {
			limit += b.MaxLimit
			used += b.CurrentUsage
		}
		resp["budget"] = map[string]any{
			"limit":     limit,
			"used":      used,
			"remaining": limit - used,
		}
	}
	SendJSON(ctx, resp)
}
