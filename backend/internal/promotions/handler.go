package promotions

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/invostar/invostar/pkg/authctx"
	"github.com/invostar/invostar/pkg/database"
	"github.com/invostar/invostar/pkg/rbac"
	"github.com/invostar/invostar/pkg/response"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
)

// Handler handles promotions, discount rules, coupons, and cart evaluation.
type Handler struct {
	db             *pgxpool.Pool
	authMiddleware func(http.Handler) http.Handler
	engine         *Engine

	mockMu         sync.RWMutex
	mockPromotions map[string]*PromotionDetail
	mockCoupons    map[string]*Coupon
}

// NewHandler creates a new promotions Handler.
func NewHandler(db *pgxpool.Pool, authMiddleware ...func(http.Handler) http.Handler) *Handler {
	var mw func(http.Handler) http.Handler
	if len(authMiddleware) > 0 {
		mw = authMiddleware[0]
	}
	h := &Handler{
		db:             db,
		authMiddleware: mw,
		engine:         NewEngine(),
		mockPromotions: make(map[string]*PromotionDetail),
		mockCoupons:    make(map[string]*Coupon),
	}
	h.seedMockPromotions()
	return h
}

// Routes mounts promotions and coupons endpoints.
func (h *Handler) Routes() http.Handler {
	r := chi.NewRouter()

	if h.authMiddleware != nil {
		r.Use(h.authMiddleware)
	}

	// Read & Evaluation Endpoints
	r.Get("/", h.ListPromotions)
	r.Get("/{id}", h.GetPromotion)
	r.Get("/coupons", h.ListCoupons)
	r.Post("/evaluate", h.EvaluateCart)

	// Mutating Operations
	if h.authMiddleware != nil {
		r.With(rbac.RequirePermission(rbac.PromotionsPromotionManage)).Post("/", h.CreatePromotion)
		r.With(rbac.RequirePermission(rbac.PromotionsPromotionManage)).Put("/{id}", h.UpdatePromotion)
		r.With(rbac.RequirePermission(rbac.PromotionsPromotionManage)).Delete("/{id}", h.DeletePromotion)
		r.With(rbac.RequirePermission(rbac.PromotionsPromotionManage)).Post("/coupons", h.CreateCoupon)
		r.With(rbac.RequirePermission(rbac.PromotionsPromotionManage)).Delete("/coupons/{id}", h.DeleteCoupon)
	} else {
		r.Post("/", h.CreatePromotion)
		r.Put("/{id}", h.UpdatePromotion)
		r.Delete("/{id}", h.DeletePromotion)
		r.Post("/coupons", h.CreateCoupon)
		r.Delete("/coupons/{id}", h.DeleteCoupon)
	}

	return r
}

// ListPromotions lists promotions with search and type filters.
func (h *Handler) ListPromotions(w http.ResponseWriter, r *http.Request) {
	search := strings.TrimSpace(r.URL.Query().Get("search"))
	promoType := strings.TrimSpace(r.URL.Query().Get("type"))
	isActiveStr := strings.TrimSpace(r.URL.Query().Get("is_active"))

	if h.db != nil {
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()

		orgID, err := authctx.RequireOrganizationID(ctx)
		if err != nil {
			response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant context")
			return
		}

		query := `
			SELECT
				p.id, p.organization_id, p.branch_id, COALESCE(b.name, '') AS branch_name,
				p.name, p.promotion_type, p.priority, p.is_exclusive,
				p.start_at, p.end_at, p.is_active, p.created_at
			FROM promotions p
			LEFT JOIN branches b ON b.id = p.branch_id
			WHERE p.organization_id = $1
		`
		args := []any{orgID}
		argIdx := 2

		if search != "" {
			query += fmt.Sprintf(" AND p.name ILIKE $%d", argIdx)
			args = append(args, "%"+search+"%")
			argIdx++
		}
		if promoType != "" {
			query += fmt.Sprintf(" AND p.promotion_type = $%d", argIdx)
			args = append(args, promoType)
			argIdx++
		}
		if isActiveStr != "" {
			isActive := strings.EqualFold(isActiveStr, "true")
			query += fmt.Sprintf(" AND p.is_active = $%d", argIdx)
			args = append(args, isActive)
			argIdx++
		}

		query += " ORDER BY p.priority DESC, p.created_at DESC"

		rows, err := h.db.Query(ctx, query, args...)
		if err != nil {
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", fmt.Sprintf("Querying promotions: %v", err))
			return
		}
		defer rows.Close()

		promos := make([]Promotion, 0)
		for rows.Next() {
			var p Promotion
			if err := rows.Scan(
				&p.ID, &p.OrganizationID, &p.BranchID, &p.BranchName,
				&p.Name, &p.PromotionType, &p.Priority, &p.IsExclusive,
				&p.StartAt, &p.EndAt, &p.IsActive, &p.CreatedAt,
			); err != nil {
				response.Error(w, http.StatusInternalServerError, "SCAN_ERROR", fmt.Sprintf("Scanning promotion: %v", err))
				return
			}
			promos = append(promos, p)
		}

		response.JSON(w, http.StatusOK, promos)
		return
	}

	// In-Memory Mock Store Fallback
	h.mockMu.RLock()
	defer h.mockMu.RUnlock()

	result := make([]Promotion, 0)
	for _, p := range h.mockPromotions {
		if search != "" && !strings.Contains(strings.ToLower(p.Name), strings.ToLower(search)) {
			continue
		}
		if promoType != "" && !strings.EqualFold(p.PromotionType, promoType) {
			continue
		}
		if isActiveStr != "" && p.IsActive != strings.EqualFold(isActiveStr, "true") {
			continue
		}
		result = append(result, p.Promotion)
	}

	response.JSON(w, http.StatusOK, result)
}

// GetPromotion returns single promotion details with its rules and coupons.
func (h *Handler) GetPromotion(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	promoID, err := uuid.Parse(idStr)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_ID", "Invalid promotion ID")
		return
	}

	if h.db != nil {
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()

		orgID, err := authctx.RequireOrganizationID(ctx)
		if err != nil {
			response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant context")
			return
		}

		detail, err := h.loadPromotionDetail(ctx, orgID, promoID)
		if err != nil {
			if err == pgx.ErrNoRows {
				response.Error(w, http.StatusNotFound, "NOT_FOUND", "Promotion not found")
				return
			}
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", fmt.Sprintf("Loading promotion: %v", err))
			return
		}

		response.JSON(w, http.StatusOK, detail)
		return
	}

	// In-Memory Mock Store Fallback
	h.mockMu.RLock()
	defer h.mockMu.RUnlock()

	promo, found := h.mockPromotions[promoID.String()]
	if !found {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "Promotion not found")
		return
	}

	response.JSON(w, http.StatusOK, promo)
}

// CreatePromotion creates a new promotion campaign and initial rule.
func (h *Handler) CreatePromotion(w http.ResponseWriter, r *http.Request) {
	var req CreatePromotionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_JSON", "Malformed request body")
		return
	}

	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		response.Error(w, http.StatusBadRequest, "VALIDATION_ERROR", "Promotion name is required")
		return
	}

	promoType := strings.ToLower(strings.TrimSpace(req.PromotionType))
	if promoType == "" {
		promoType = "percentage_discount"
	}

	if req.StartAt.IsZero() {
		req.StartAt = time.Now().UTC()
	}
	if req.EndAt.IsZero() {
		req.EndAt = req.StartAt.Add(30 * 24 * time.Hour)
	}

	isActive := true
	if req.IsActive != nil {
		isActive = *req.IsActive
	}

	promoID := uuid.New()
	ruleID := uuid.New()

	if h.db != nil {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()

		orgID, err := authctx.RequireOrganizationID(ctx)
		if err != nil {
			response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant context")
			return
		}

		err = database.WithTransaction(ctx, h.db, func(tx pgx.Tx) error {
			// Insert Promotion
			_, err := tx.Exec(ctx, `
				INSERT INTO promotions (
					id, organization_id, branch_id, name, promotion_type,
					priority, is_exclusive, start_at, end_at, is_active
				) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
			`, promoID, orgID, req.BranchID, req.Name, promoType,
				req.Priority, req.IsExclusive, req.StartAt, req.EndAt, isActive)
			if err != nil {
				return fmt.Errorf("inserting promotion: %w", err)
			}

			// Insert Rule
			_, err = tx.Exec(ctx, `
				INSERT INTO promotion_rules (
					id, promotion_id, min_order_subtotal, discount_percentage,
					discount_flat_amount, max_discount_cap, buy_quantity,
					get_quantity, get_discount_percentage, buy_variant_id,
					get_variant_id, buy_category_id, get_category_id
				) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
			`, ruleID, promoID, req.MinOrderSubtotal, req.DiscountPercentage,
				req.DiscountFlatAmount, req.MaxDiscountCap, req.BuyQuantity,
				req.GetQuantity, req.GetDiscountPercentage, req.BuyVariantID,
				req.GetVariantID, req.BuyCategoryID, req.GetCategoryID)
			if err != nil {
				return fmt.Errorf("inserting promotion rule: %w", err)
			}

			// Optional Coupon Code
			couponCode := strings.ToUpper(strings.TrimSpace(req.CouponCode))
			if couponCode != "" {
				_, err = tx.Exec(ctx, `
					INSERT INTO coupons (
						id, organization_id, promotion_id, code, max_total_uses,
						max_uses_per_customer, current_usage_count, is_active
					) VALUES (gen_random_uuid(), $1, $2, $3, $4, 1, 0, TRUE)
					ON CONFLICT (organization_id, code) DO NOTHING
				`, orgID, promoID, couponCode, req.MaxCouponUses)
				if err != nil {
					return fmt.Errorf("inserting coupon code: %w", err)
				}
			}

			return nil
		})

		if err != nil {
			response.Error(w, http.StatusInternalServerError, "CREATE_PROMO_FAILED", err.Error())
			return
		}

		detail, err := h.loadPromotionDetail(ctx, orgID, promoID)
		if err != nil {
			response.Error(w, http.StatusInternalServerError, "RELOAD_ERROR", fmt.Sprintf("Failed to reload promotion: %v", err))
			return
		}

		response.JSON(w, http.StatusCreated, detail)
		return
	}

	// In-Memory Mock Store Fallback
	h.mockMu.Lock()
	defer h.mockMu.Unlock()

	orgID := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	newPromo := &PromotionDetail{
		Promotion: Promotion{
			ID:             promoID,
			OrganizationID: orgID,
			BranchID:       req.BranchID,
			Name:           req.Name,
			PromotionType:  promoType,
			Priority:       req.Priority,
			IsExclusive:    req.IsExclusive,
			StartAt:        req.StartAt,
			EndAt:          req.EndAt,
			IsActive:       isActive,
			CreatedAt:      time.Now().UTC(),
		},
		Rules: []PromotionRule{
			{
				ID:                    ruleID,
				PromotionID:           promoID,
				MinOrderSubtotal:      req.MinOrderSubtotal,
				DiscountPercentage:    req.DiscountPercentage,
				DiscountFlatAmount:    req.DiscountFlatAmount,
				MaxDiscountCap:        req.MaxDiscountCap,
				BuyQuantity:           req.BuyQuantity,
				GetQuantity:           req.GetQuantity,
				GetDiscountPercentage: req.GetDiscountPercentage,
				BuyVariantID:          req.BuyVariantID,
				GetVariantID:          req.GetVariantID,
				BuyCategoryID:         req.BuyCategoryID,
				GetCategoryID:         req.GetCategoryID,
			},
		},
		Coupons: make([]Coupon, 0),
	}

	couponCode := strings.ToUpper(strings.TrimSpace(req.CouponCode))
	if couponCode != "" {
		couponID := uuid.New()
		coupon := &Coupon{
			ID:                 couponID,
			OrganizationID:     orgID,
			PromotionID:        promoID,
			PromotionName:      req.Name,
			Code:               couponCode,
			MaxTotalUses:       req.MaxCouponUses,
			MaxUsesPerCustomer: 1,
			CurrentUsageCount:  0,
			IsActive:           true,
			CreatedAt:          time.Now().UTC(),
		}
		newPromo.Coupons = append(newPromo.Coupons, *coupon)
		h.mockCoupons[couponCode] = coupon
	}

	h.mockPromotions[promoID.String()] = newPromo
	response.JSON(w, http.StatusCreated, newPromo)
}

// UpdatePromotion updates an existing promotion campaign and its rules.
func (h *Handler) UpdatePromotion(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	promoID, err := uuid.Parse(idStr)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_ID", "Invalid promotion ID")
		return
	}

	var req UpdatePromotionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_JSON", "Malformed request body")
		return
	}

	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		response.Error(w, http.StatusBadRequest, "VALIDATION_ERROR", "Promotion name is required")
		return
	}

	promoType := strings.ToLower(strings.TrimSpace(req.PromotionType))
	if promoType == "" {
		promoType = "percentage_discount"
	}

	if h.db != nil {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()

		orgID, err := authctx.RequireOrganizationID(ctx)
		if err != nil {
			response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant context")
			return
		}

		err = database.WithTransaction(ctx, h.db, func(tx pgx.Tx) error {
			cmd, err := tx.Exec(ctx, `
				UPDATE promotions
				SET name = $1, promotion_type = $2, priority = $3,
				    is_exclusive = $4, start_at = $5, end_at = $6,
				    is_active = COALESCE($7, is_active), branch_id = $8
				WHERE id = $9 AND organization_id = $10
			`, req.Name, promoType, req.Priority, req.IsExclusive,
				req.StartAt, req.EndAt, req.IsActive, req.BranchID,
				promoID, orgID)
			if err != nil {
				return fmt.Errorf("updating promotion: %w", err)
			}
			if cmd.RowsAffected() == 0 {
				return pgx.ErrNoRows
			}

			// Update or insert rule
			_, err = tx.Exec(ctx, `
				UPDATE promotion_rules
				SET min_order_subtotal = $1, discount_percentage = $2,
				    discount_flat_amount = $3, max_discount_cap = $4,
				    buy_quantity = $5, get_quantity = $6,
				    get_discount_percentage = $7, buy_variant_id = $8,
				    get_variant_id = $9, buy_category_id = $10,
				    get_category_id = $11
				WHERE promotion_id = $12
			`, req.MinOrderSubtotal, req.DiscountPercentage,
				req.DiscountFlatAmount, req.MaxDiscountCap,
				req.BuyQuantity, req.GetQuantity,
				req.GetDiscountPercentage, req.BuyVariantID,
				req.GetVariantID, req.BuyCategoryID,
				req.GetCategoryID, promoID)
			if err != nil {
				return fmt.Errorf("updating promotion rules: %w", err)
			}

			return nil
		})

		if err != nil {
			if err == pgx.ErrNoRows {
				response.Error(w, http.StatusNotFound, "NOT_FOUND", "Promotion not found")
				return
			}
			response.Error(w, http.StatusInternalServerError, "UPDATE_PROMO_FAILED", err.Error())
			return
		}

		detail, err := h.loadPromotionDetail(ctx, orgID, promoID)
		if err != nil {
			response.Error(w, http.StatusInternalServerError, "RELOAD_ERROR", fmt.Sprintf("Failed to reload promotion: %v", err))
			return
		}

		response.JSON(w, http.StatusOK, detail)
		return
	}

	// In-Memory Mock Store Fallback
	h.mockMu.Lock()
	defer h.mockMu.Unlock()

	promo, found := h.mockPromotions[promoID.String()]
	if !found {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "Promotion not found")
		return
	}

	promo.Name = req.Name
	promo.PromotionType = promoType
	promo.Priority = req.Priority
	promo.IsExclusive = req.IsExclusive
	promo.StartAt = req.StartAt
	promo.EndAt = req.EndAt
	if req.IsActive != nil {
		promo.IsActive = *req.IsActive
	}
	promo.BranchID = req.BranchID

	if len(promo.Rules) > 0 {
		promo.Rules[0].MinOrderSubtotal = req.MinOrderSubtotal
		promo.Rules[0].DiscountPercentage = req.DiscountPercentage
		promo.Rules[0].DiscountFlatAmount = req.DiscountFlatAmount
		promo.Rules[0].MaxDiscountCap = req.MaxDiscountCap
		promo.Rules[0].BuyQuantity = req.BuyQuantity
		promo.Rules[0].GetQuantity = req.GetQuantity
		promo.Rules[0].GetDiscountPercentage = req.GetDiscountPercentage
		promo.Rules[0].BuyVariantID = req.BuyVariantID
		promo.Rules[0].GetVariantID = req.GetVariantID
		promo.Rules[0].BuyCategoryID = req.BuyCategoryID
		promo.Rules[0].GetCategoryID = req.GetCategoryID
	}

	response.JSON(w, http.StatusOK, promo)
}

// DeletePromotion deactivates or removes a promotion.
func (h *Handler) DeletePromotion(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	promoID, err := uuid.Parse(idStr)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_ID", "Invalid promotion ID")
		return
	}

	if h.db != nil {
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()

		orgID, err := authctx.RequireOrganizationID(ctx)
		if err != nil {
			response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant context")
			return
		}

		cmd, err := h.db.Exec(ctx, `DELETE FROM promotions WHERE id = $1 AND organization_id = $2`, promoID, orgID)
		if err != nil {
			response.Error(w, http.StatusInternalServerError, "DELETE_ERROR", fmt.Sprintf("Failed to delete promotion: %v", err))
			return
		}
		if cmd.RowsAffected() == 0 {
			response.Error(w, http.StatusNotFound, "NOT_FOUND", "Promotion not found")
			return
		}

		response.JSON(w, http.StatusOK, map[string]string{
			"message": "Promotion deleted successfully",
		})
		return
	}

	// In-Memory Mock Store Fallback
	h.mockMu.Lock()
	defer h.mockMu.Unlock()

	if _, found := h.mockPromotions[promoID.String()]; !found {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "Promotion not found")
		return
	}

	delete(h.mockPromotions, promoID.String())
	response.JSON(w, http.StatusOK, map[string]string{
		"message": "Promotion deleted successfully",
	})
}

// ListCoupons lists all coupon codes for the organization.
func (h *Handler) ListCoupons(w http.ResponseWriter, r *http.Request) {
	if h.db != nil {
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()

		orgID, err := authctx.RequireOrganizationID(ctx)
		if err != nil {
			response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant context")
			return
		}

		rows, err := h.db.Query(ctx, `
			SELECT
				c.id, c.organization_id, c.promotion_id, p.name AS promotion_name,
				c.code, c.max_total_uses, c.max_uses_per_customer,
				c.current_usage_count, c.is_active, c.created_at
			FROM coupons c
			JOIN promotions p ON p.id = c.promotion_id
			WHERE c.organization_id = $1
			ORDER BY c.created_at DESC
		`, orgID)
		if err != nil {
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", fmt.Sprintf("Querying coupons: %v", err))
			return
		}
		defer rows.Close()

		coupons := make([]Coupon, 0)
		for rows.Next() {
			var c Coupon
			if err := rows.Scan(
				&c.ID, &c.OrganizationID, &c.PromotionID, &c.PromotionName,
				&c.Code, &c.MaxTotalUses, &c.MaxUsesPerCustomer,
				&c.CurrentUsageCount, &c.IsActive, &c.CreatedAt,
			); err != nil {
				response.Error(w, http.StatusInternalServerError, "SCAN_ERROR", fmt.Sprintf("Scanning coupon: %v", err))
				return
			}
			coupons = append(coupons, c)
		}

		response.JSON(w, http.StatusOK, coupons)
		return
	}

	// In-Memory Mock Store Fallback
	h.mockMu.RLock()
	defer h.mockMu.RUnlock()

	coupons := make([]Coupon, 0)
	for _, c := range h.mockCoupons {
		coupons = append(coupons, *c)
	}
	response.JSON(w, http.StatusOK, coupons)
}

// CreateCoupon generates a new coupon code for a promotion.
func (h *Handler) CreateCoupon(w http.ResponseWriter, r *http.Request) {
	var req CreateCouponRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_JSON", "Malformed request body")
		return
	}

	code := strings.ToUpper(strings.TrimSpace(req.Code))
	if code == "" {
		response.Error(w, http.StatusBadRequest, "VALIDATION_ERROR", "Coupon code is required")
		return
	}

	isActive := true
	if req.IsActive != nil {
		isActive = *req.IsActive
	}

	maxUsesPerCust := req.MaxUsesPerCustomer
	if maxUsesPerCust <= 0 {
		maxUsesPerCust = 1
	}

	couponID := uuid.New()

	if h.db != nil {
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()

		orgID, err := authctx.RequireOrganizationID(ctx)
		if err != nil {
			response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant context")
			return
		}

		_, err = h.db.Exec(ctx, `
			INSERT INTO coupons (
				id, organization_id, promotion_id, code,
				max_total_uses, max_uses_per_customer, current_usage_count, is_active
			) VALUES ($1, $2, $3, $4, $5, $6, 0, $7)
		`, couponID, orgID, req.PromotionID, code, req.MaxTotalUses, maxUsesPerCust, isActive)
		if err != nil {
			if strings.Contains(err.Error(), "unique") || strings.Contains(err.Error(), "duplicate") {
				response.Error(w, http.StatusConflict, "DUPLICATE_CODE", "A coupon with this code already exists")
				return
			}
			response.Error(w, http.StatusInternalServerError, "CREATE_COUPON_FAILED", err.Error())
			return
		}

		response.JSON(w, http.StatusCreated, Coupon{
			ID:                 couponID,
			OrganizationID:     orgID,
			PromotionID:        req.PromotionID,
			Code:               code,
			MaxTotalUses:       req.MaxTotalUses,
			MaxUsesPerCustomer: maxUsesPerCust,
			CurrentUsageCount:  0,
			IsActive:           isActive,
			CreatedAt:          time.Now().UTC(),
		})
		return
	}

	// In-Memory Mock Store Fallback
	h.mockMu.Lock()
	defer h.mockMu.Unlock()

	if _, exists := h.mockCoupons[code]; exists {
		response.Error(w, http.StatusConflict, "DUPLICATE_CODE", "A coupon with this code already exists")
		return
	}

	orgID := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	coupon := &Coupon{
		ID:                 couponID,
		OrganizationID:     orgID,
		PromotionID:        req.PromotionID,
		PromotionName:      "Campaign Promo",
		Code:               code,
		MaxTotalUses:       req.MaxTotalUses,
		MaxUsesPerCustomer: maxUsesPerCust,
		CurrentUsageCount:  0,
		IsActive:           isActive,
		CreatedAt:          time.Now().UTC(),
	}
	h.mockCoupons[code] = coupon
	response.JSON(w, http.StatusCreated, coupon)
}

// DeleteCoupon removes a coupon code.
func (h *Handler) DeleteCoupon(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	couponID, err := uuid.Parse(idStr)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_ID", "Invalid coupon ID")
		return
	}

	if h.db != nil {
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()

		orgID, err := authctx.RequireOrganizationID(ctx)
		if err != nil {
			response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant context")
			return
		}

		cmd, err := h.db.Exec(ctx, `DELETE FROM coupons WHERE id = $1 AND organization_id = $2`, couponID, orgID)
		if err != nil {
			response.Error(w, http.StatusInternalServerError, "DELETE_ERROR", err.Error())
			return
		}
		if cmd.RowsAffected() == 0 {
			response.Error(w, http.StatusNotFound, "NOT_FOUND", "Coupon not found")
			return
		}

		response.JSON(w, http.StatusOK, map[string]string{
			"message": "Coupon deleted successfully",
		})
		return
	}

	// In-Memory Mock Store Fallback
	h.mockMu.Lock()
	defer h.mockMu.Unlock()

	for code, c := range h.mockCoupons {
		if c.ID == couponID {
			delete(h.mockCoupons, code)
			response.JSON(w, http.StatusOK, map[string]string{
				"message": "Coupon deleted successfully",
			})
			return
		}
	}

	response.Error(w, http.StatusNotFound, "NOT_FOUND", "Coupon not found")
}

// EvaluateCart executes the promotion engine against a cart and coupon code.
func (h *Handler) EvaluateCart(w http.ResponseWriter, r *http.Request) {
	var req ValidateCartPromotionsRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_JSON", "Malformed request body")
		return
	}

	if h.db != nil {
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()

		orgID, err := authctx.RequireOrganizationID(ctx)
		if err != nil {
			response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant context")
			return
		}

		activePromos, coupon, err := h.loadActivePromosAndCoupon(ctx, orgID, req.CouponCode)
		if err != nil {
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", fmt.Sprintf("Loading active promotions: %v", err))
			return
		}

		result := h.engine.EvaluateCart(req, activePromos, coupon)
		response.JSON(w, http.StatusOK, result)
		return
	}

	// In-Memory Mock Store Fallback
	h.mockMu.RLock()
	defer h.mockMu.RUnlock()

	activePromos := make([]PromotionDetail, 0)
	for _, p := range h.mockPromotions {
		if p.IsActive {
			activePromos = append(activePromos, *p)
		}
	}

	var coupon *Coupon
	if req.CouponCode != "" {
		coupon = h.mockCoupons[strings.ToUpper(strings.TrimSpace(req.CouponCode))]
	}

	result := h.engine.EvaluateCart(req, activePromos, coupon)
	response.JSON(w, http.StatusOK, result)
}

// Helper: loadPromotionDetail loads a single promotion and its rules/coupons from database
func (h *Handler) loadPromotionDetail(ctx context.Context, orgID, promoID uuid.UUID) (*PromotionDetail, error) {
	var detail PromotionDetail
	err := h.db.QueryRow(ctx, `
		SELECT
			p.id, p.organization_id, p.branch_id, COALESCE(b.name, '') AS branch_name,
			p.name, p.promotion_type, p.priority, p.is_exclusive,
			p.start_at, p.end_at, p.is_active, p.created_at
		FROM promotions p
		LEFT JOIN branches b ON b.id = p.branch_id
		WHERE p.id = $1 AND p.organization_id = $2
	`, promoID, orgID).Scan(
		&detail.ID, &detail.OrganizationID, &detail.BranchID, &detail.BranchName,
		&detail.Name, &detail.PromotionType, &detail.Priority, &detail.IsExclusive,
		&detail.StartAt, &detail.EndAt, &detail.IsActive, &detail.CreatedAt,
	)
	if err != nil {
		return nil, err
	}

	// Load Rules
	ruleRows, err := h.db.Query(ctx, `
		SELECT
			pr.id, pr.promotion_id, pr.min_order_subtotal,
			pr.discount_percentage, pr.discount_flat_amount, pr.max_discount_cap,
			pr.buy_quantity, pr.get_quantity, pr.get_discount_percentage,
			pr.buy_variant_id, COALESCE(bv.variant_name, '') AS buy_variant_name,
			pr.get_variant_id, COALESCE(gv.variant_name, '') AS get_variant_name,
			pr.buy_category_id, COALESCE(bc.name, '') AS buy_category_name,
			pr.get_category_id, COALESCE(gc.name, '') AS get_category_name
		FROM promotion_rules pr
		LEFT JOIN product_variants bv ON bv.id = pr.buy_variant_id
		LEFT JOIN product_variants gv ON gv.id = pr.get_variant_id
		LEFT JOIN categories bc ON bc.id = pr.buy_category_id
		LEFT JOIN categories gc ON gc.id = pr.get_category_id
		WHERE pr.promotion_id = $1
	`, promoID)
	if err == nil {
		defer ruleRows.Close()
		detail.Rules = make([]PromotionRule, 0)
		for ruleRows.Next() {
			var r PromotionRule
			if err := ruleRows.Scan(
				&r.ID, &r.PromotionID, &r.MinOrderSubtotal,
				&r.DiscountPercentage, &r.DiscountFlatAmount, &r.MaxDiscountCap,
				&r.BuyQuantity, &r.GetQuantity, &r.GetDiscountPercentage,
				&r.BuyVariantID, &r.BuyVariantName,
				&r.GetVariantID, &r.GetVariantName,
				&r.BuyCategoryID, &r.BuyCategoryName,
				&r.GetCategoryID, &r.GetCategoryName,
			); err == nil {
				detail.Rules = append(detail.Rules, r)
			}
		}
	}

	// Load Coupons
	couponRows, err := h.db.Query(ctx, `
		SELECT
			id, organization_id, promotion_id, code,
			max_total_uses, max_uses_per_customer, current_usage_count,
			is_active, created_at
		FROM coupons
		WHERE promotion_id = $1 AND organization_id = $2
	`, promoID, orgID)
	if err == nil {
		defer couponRows.Close()
		detail.Coupons = make([]Coupon, 0)
		for couponRows.Next() {
			var c Coupon
			if err := couponRows.Scan(
				&c.ID, &c.OrganizationID, &c.PromotionID, &c.Code,
				&c.MaxTotalUses, &c.MaxUsesPerCustomer, &c.CurrentUsageCount,
				&c.IsActive, &c.CreatedAt,
			); err == nil {
				detail.Coupons = append(detail.Coupons, c)
			}
		}
	}

	return &detail, nil
}

// Helper: loadActivePromosAndCoupon loads all currently valid promotions and optional requested coupon
func (h *Handler) loadActivePromosAndCoupon(ctx context.Context, orgID uuid.UUID, couponCode string) ([]PromotionDetail, *Coupon, error) {
	now := time.Now().UTC()

	// Load active promotions
	rows, err := h.db.Query(ctx, `
		SELECT
			p.id, p.organization_id, p.branch_id, COALESCE(b.name, '') AS branch_name,
			p.name, p.promotion_type, p.priority, p.is_exclusive,
			p.start_at, p.end_at, p.is_active, p.created_at
		FROM promotions p
		LEFT JOIN branches b ON b.id = p.branch_id
		WHERE p.organization_id = $1 AND p.is_active = TRUE
		  AND p.start_at <= $2 AND p.end_at >= $2
		ORDER BY p.priority DESC, p.created_at DESC
	`, orgID, now)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()

	promoIDs := make([]uuid.UUID, 0)
	promoMap := make(map[uuid.UUID]*PromotionDetail)

	for rows.Next() {
		var p PromotionDetail
		if err := rows.Scan(
			&p.ID, &p.OrganizationID, &p.BranchID, &p.BranchName,
			&p.Name, &p.PromotionType, &p.Priority, &p.IsExclusive,
			&p.StartAt, &p.EndAt, &p.IsActive, &p.CreatedAt,
		); err == nil {
			p.Rules = make([]PromotionRule, 0)
			p.Coupons = make([]Coupon, 0)
			promoIDs = append(promoIDs, p.ID)
			promoMap[p.ID] = &p
		}
	}

	// Load Rules for active promotions
	if len(promoIDs) > 0 {
		ruleRows, err := h.db.Query(ctx, `
			SELECT
				pr.id, pr.promotion_id, pr.min_order_subtotal,
				pr.discount_percentage, pr.discount_flat_amount, pr.max_discount_cap,
				pr.buy_quantity, pr.get_quantity, pr.get_discount_percentage,
				pr.buy_variant_id, pr.get_variant_id, pr.buy_category_id, pr.get_category_id
			FROM promotion_rules pr
			WHERE pr.promotion_id = ANY($1)
		`, promoIDs)
		if err == nil {
			defer ruleRows.Close()
			for ruleRows.Next() {
				var r PromotionRule
				if err := ruleRows.Scan(
					&r.ID, &r.PromotionID, &r.MinOrderSubtotal,
					&r.DiscountPercentage, &r.DiscountFlatAmount, &r.MaxDiscountCap,
					&r.BuyQuantity, &r.GetQuantity, &r.GetDiscountPercentage,
					&r.BuyVariantID, &r.GetVariantID, &r.BuyCategoryID, &r.GetCategoryID,
				); err == nil {
					if promo, ok := promoMap[r.PromotionID]; ok {
						promo.Rules = append(promo.Rules, r)
					}
				}
			}
		}
	}

	// Load requested coupon if code supplied
	var coupon *Coupon
	if couponCode != "" {
		codeNorm := strings.ToUpper(strings.TrimSpace(couponCode))
		var c Coupon
		err := h.db.QueryRow(ctx, `
			SELECT
				id, organization_id, promotion_id, code,
				max_total_uses, max_uses_per_customer, current_usage_count,
				is_active, created_at
			FROM coupons
			WHERE organization_id = $1 AND code = $2
			LIMIT 1
		`, orgID, codeNorm).Scan(
			&c.ID, &c.OrganizationID, &c.PromotionID, &c.Code,
			&c.MaxTotalUses, &c.MaxUsesPerCustomer, &c.CurrentUsageCount,
			&c.IsActive, &c.CreatedAt,
		)
		if err == nil {
			coupon = &c
		}
	}

	result := make([]PromotionDetail, 0, len(promoMap))
	for _, p := range promoMap {
		result = append(result, *p)
	}

	return result, coupon, nil
}

// seedMockPromotions populates in-memory campaigns for testing and offline runs.
func (h *Handler) seedMockPromotions() {
	orgID := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	now := time.Now().UTC()

	// 1. Percentage discount: 10% off orders over $50 (Coupon: WELCOME10)
	promo1ID := uuid.MustParse("e1000000-0000-0000-0000-000000000001")
	rule1ID := uuid.MustParse("e2000000-0000-0000-0000-000000000001")
	pct10 := decimal.NewFromFloat(10.00)
	cap20 := decimal.NewFromFloat(20.00)

	coupon1 := Coupon{
		ID:                 uuid.MustParse("e3000000-0000-0000-0000-000000000001"),
		OrganizationID:     orgID,
		PromotionID:        promo1ID,
		PromotionName:      "Welcome 10% Off",
		Code:               "WELCOME10",
		MaxUsesPerCustomer: 1,
		IsActive:           true,
		CreatedAt:          now.Add(-24 * time.Hour),
	}

	h.mockPromotions[promo1ID.String()] = &PromotionDetail{
		Promotion: Promotion{
			ID:             promo1ID,
			OrganizationID: orgID,
			Name:           "Welcome 10% Off",
			PromotionType:  "percentage_discount",
			Priority:       10,
			IsExclusive:    true,
			StartAt:        now.Add(-72 * time.Hour),
			EndAt:          now.Add(365 * 24 * time.Hour),
			IsActive:       true,
			CreatedAt:      now.Add(-72 * time.Hour),
		},
		Rules: []PromotionRule{
			{
				ID:                 rule1ID,
				PromotionID:        promo1ID,
				MinOrderSubtotal:   decimal.NewFromFloat(50.00),
				DiscountPercentage: &pct10,
				MaxDiscountCap:     &cap20,
			},
		},
		Coupons: []Coupon{coupon1},
	}
	h.mockCoupons["WELCOME10"] = &coupon1

	// 2. Flat discount: $5 off any purchase over $30
	promo2ID := uuid.MustParse("e1000000-0000-0000-0000-000000000002")
	rule2ID := uuid.MustParse("e2000000-0000-0000-0000-000000000002")
	flat5 := decimal.NewFromFloat(5.00)

	h.mockPromotions[promo2ID.String()] = &PromotionDetail{
		Promotion: Promotion{
			ID:             promo2ID,
			OrganizationID: orgID,
			Name:           "Storewide $5 Instant Savings",
			PromotionType:  "flat_discount",
			Priority:       5,
			IsExclusive:    false,
			StartAt:        now.Add(-72 * time.Hour),
			EndAt:          now.Add(365 * 24 * time.Hour),
			IsActive:       true,
			CreatedAt:      now.Add(-72 * time.Hour),
		},
		Rules: []PromotionRule{
			{
				ID:                 rule2ID,
				PromotionID:        promo2ID,
				MinOrderSubtotal:   decimal.NewFromFloat(30.00),
				DiscountFlatAmount: &flat5,
			},
		},
	}

	// 3. Buy 2 Get 1 Free (BXGY)
	promo3ID := uuid.MustParse("e1000000-0000-0000-0000-000000000003")
	rule3ID := uuid.MustParse("e2000000-0000-0000-0000-000000000003")
	buyQty := 2
	getQty := 1
	pct100 := decimal.NewFromFloat(100.00)

	h.mockPromotions[promo3ID.String()] = &PromotionDetail{
		Promotion: Promotion{
			ID:             promo3ID,
			OrganizationID: orgID,
			Name:           "Buy 2 Get 1 Free Deal",
			PromotionType:  "bxgy",
			Priority:       15,
			IsExclusive:    false,
			StartAt:        now.Add(-72 * time.Hour),
			EndAt:          now.Add(365 * 24 * time.Hour),
			IsActive:       true,
			CreatedAt:      now.Add(-72 * time.Hour),
		},
		Rules: []PromotionRule{
			{
				ID:                    rule3ID,
				PromotionID:           promo3ID,
				BuyQuantity:           &buyQty,
				GetQuantity:           &getQty,
				GetDiscountPercentage: &pct100,
			},
		},
	}
}
