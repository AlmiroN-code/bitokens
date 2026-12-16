package handlers

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/bytedance/sonic"
	"github.com/fasthttp/router"
	"github.com/maximhq/bifrost/core/schemas"
	"github.com/maximhq/bifrost/framework/configstore"
	"github.com/maximhq/bifrost/framework/configstore/tables"
	"github.com/maximhq/bifrost/transports/v2/bifrost-http/lib"
	"github.com/valyala/fasthttp"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// BillingHandler exposes the billing MVP: redemption codes, manual top-ups,
// subscription plans and orders, plus customer balance. Balance is a separate
// ledger and is NOT yet wired into budget enforcement.
type BillingHandler struct {
	store configstore.ConfigStore
}

func NewBillingHandler(store configstore.ConfigStore) *BillingHandler {
	return &BillingHandler{store: store}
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
}

func (h *BillingHandler) db() (*gorm.DB, error) {
	if h.store == nil {
		return nil, errors.New("config store is not available")
	}
	return h.store.DB(), nil
}

func (h *BillingHandler) listRedemptions(ctx *fasthttp.RequestCtx) {
	db, err := h.db()
	if err != nil {
		SendError(ctx, fasthttp.StatusServiceUnavailable, err.Error())
		return
	}
	var rows []tables.TableRedemption
	if err := db.WithContext(context.Background()).Order("created_at DESC").Find(&rows).Error; err != nil {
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
	bg := context.Background()
	var result tables.TableRedemption
	err = db.WithContext(bg).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("code = ?", req.Code).First(&result).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return fmt.Errorf("redemption code not found")
			}
			return err
		}
		if result.Status != "active" {
			return fmt.Errorf("redemption code is %s", result.Status)
		}
		if result.ExpiresAt != nil && result.ExpiresAt.Before(time.Now().UTC()) {
			return fmt.Errorf("redemption code has expired")
		}
		now := time.Now().UTC()
		customerID := req.CustomerID
		if err := tx.Model(&tables.TableRedemption{}).Where("id = ?", result.ID).Updates(map[string]any{
			"status":      "used",
			"redeemed_by": customerID,
			"redeemed_at": now,
		}).Error; err != nil {
			return err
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
	SendJSON(ctx, result)
}

func (h *BillingHandler) listTopUps(ctx *fasthttp.RequestCtx) {
	db, err := h.db()
	if err != nil {
		SendError(ctx, fasthttp.StatusServiceUnavailable, err.Error())
		return
	}
	q := db.WithContext(context.Background()).Order("created_at DESC")
	if cid := string(ctx.QueryArgs().Peek("customer_id")); cid != "" {
		q = q.Where("customer_id = ?", cid)
	}
	var rows []tables.TableTopUp
	if err := q.Find(&rows).Error; err != nil {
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
	SendJSON(ctx, entry)
}

func (h *BillingHandler) listPlans(ctx *fasthttp.RequestCtx) {
	db, err := h.db()
	if err != nil {
		SendError(ctx, fasthttp.StatusServiceUnavailable, err.Error())
		return
	}
	var rows []tables.TableSubscriptionPlan
	if err := db.WithContext(context.Background()).Order("created_at DESC").Find(&rows).Error; err != nil {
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
	db, err := h.db()
	if err != nil {
		SendError(ctx, fasthttp.StatusServiceUnavailable, err.Error())
		return
	}
	q := db.WithContext(context.Background()).Order("created_at DESC")
	if cid := string(ctx.QueryArgs().Peek("customer_id")); cid != "" {
		q = q.Where("customer_id = ?", cid)
	}
	var rows []tables.TableSubscriptionOrder
	if err := q.Find(&rows).Error; err != nil {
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
	bg := context.Background()
	var order tables.TableSubscriptionOrder
	err = db.WithContext(bg).Transaction(func(tx *gorm.DB) error {
		var plan tables.TableSubscriptionPlan
		if err := tx.Where("id = ?", req.PlanID).First(&plan).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return fmt.Errorf("plan not found")
			}
			return err
		}
		if !plan.Enabled {
			return fmt.Errorf("plan is disabled")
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
	SendJSON(ctx, order)
}

// creditBalance adds amount to a customer's balance and stamps the update time.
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
