package tax

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/invostar/invostar/pkg/authctx"
	"github.com/invostar/invostar/pkg/rbac"
	"github.com/invostar/invostar/pkg/response"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
)

func getOrganizationID(r *http.Request) uuid.UUID {
	if id, ok := authctx.FromContext(r.Context()); ok && id.OrganizationID != uuid.Nil {
		return id.OrganizationID
	}
	// No identity: never default to a real tenant. Routers reject such requests earlier
	// (authctx.RequireOrganization); uuid.Nil matches no row.
	return uuid.Nil
}

type CalculateRequest struct {
	Amount             decimal.Decimal `json:"amount"`
	Mode               TaxPricingMode  `json:"mode"` // exclusive or inclusive
	TaxGroupCode       string          `json:"tax_group_code"`
	IsCustomerExempt   bool            `json:"is_customer_exempt"`
	OriginCountry      string          `json:"origin_country"`
	DestinationCountry string          `json:"destination_country"`
	OriginState        string          `json:"origin_state"`
	DestinationState   string          `json:"destination_state"`
}

// Handler manages tax configurations and calculation endpoints.
type Handler struct {
	db             *pgxpool.Pool
	authMiddleware func(http.Handler) http.Handler
	engine         *Engine
	mockMu         sync.RWMutex
	mockCategories map[string]TaxCategory
	mockRates      map[string]TaxRate
	mockGroups     map[string]TaxGroup
}

// NewHandler constructs a Tax handler.
func NewHandler(db *pgxpool.Pool, authMiddleware ...func(http.Handler) http.Handler) *Handler {
	var mw func(http.Handler) http.Handler
	if len(authMiddleware) > 0 {
		mw = authMiddleware[0]
	}
	h := &Handler{
		db:             db,
		authMiddleware: mw,
		engine:         NewEngine(),
		mockCategories: make(map[string]TaxCategory),
		mockRates:      make(map[string]TaxRate),
		mockGroups:     make(map[string]TaxGroup),
	}
	h.seedDefaultTaxRules()
	return h
}

func (h *Handler) seedDefaultTaxRules() {
	orgID := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	catStandardID := uuid.MustParse("10000000-0000-0000-0000-000000000001")
	catReducedID := uuid.MustParse("10000000-0000-0000-0000-000000000002")

	// Categories
	catStandard := TaxCategory{
		ID:             catStandardID,
		OrganizationID: orgID,
		Name:           "Standard Goods & Services",
		Code:           "STANDARD_RATE",
		Description:    "Standard commercial tax rate (18% GST / 10% VAT)",
		IsActive:       true,
	}
	catReduced := TaxCategory{
		ID:             catReducedID,
		OrganizationID: orgID,
		Name:           "Essential Goods",
		Code:           "REDUCED_RATE",
		Description:    "Reduced 5% rate for food & essentials",
		IsActive:       true,
	}
	h.mockCategories[catStandard.Code] = catStandard
	h.mockCategories[catReduced.Code] = catReduced

	// Rates
	cgst9 := TaxRate{
		ID:             uuid.MustParse("20000000-0000-0000-0000-000000000001"),
		OrganizationID: orgID,
		TaxCategoryID:  catStandardID,
		Name:           "Central GST (CGST 9%)",
		Code:           "CGST_9",
		Rate:           decimal.NewFromFloat(9.0),
		IsCompound:     false,
	}
	sgst9 := TaxRate{
		ID:             uuid.MustParse("20000000-0000-0000-0000-000000000002"),
		OrganizationID: orgID,
		TaxCategoryID:  catStandardID,
		Name:           "State GST (SGST 9%)",
		Code:           "SGST_9",
		Rate:           decimal.NewFromFloat(9.0),
		IsCompound:     false,
	}
	igst18 := TaxRate{
		ID:             uuid.MustParse("20000000-0000-0000-0000-000000000003"),
		OrganizationID: orgID,
		TaxCategoryID:  catStandardID,
		Name:           "Integrated GST (IGST 18%)",
		Code:           "IGST_18",
		Rate:           decimal.NewFromFloat(18.0),
		IsCompound:     false,
	}
	vat10 := TaxRate{
		ID:             uuid.MustParse("20000000-0000-0000-0000-000000000004"),
		OrganizationID: orgID,
		TaxCategoryID:  catStandardID,
		Name:           "Value Added Tax (VAT 10%)",
		Code:           "VAT_10",
		Rate:           decimal.NewFromFloat(10.0),
		IsCompound:     false,
	}
	cessCompound := TaxRate{
		ID:               uuid.MustParse("20000000-0000-0000-0000-000000000005"),
		OrganizationID:   orgID,
		TaxCategoryID:    catStandardID,
		Name:             "Luxury Cess (12% Compound)",
		Code:             "CESS_12",
		Rate:             decimal.NewFromFloat(12.0),
		IsCompound:       true,
		CompoundPriority: 1,
	}

	h.mockRates[cgst9.Code] = cgst9
	h.mockRates[sgst9.Code] = sgst9
	h.mockRates[igst18.Code] = igst18
	h.mockRates[vat10.Code] = vat10
	h.mockRates[cessCompound.Code] = cessCompound

	// Groups
	h.mockGroups["INTRA_STATE"] = TaxGroup{
		ID:                 uuid.MustParse("30000000-0000-0000-0000-000000000001"),
		OrganizationID:     orgID,
		Name:               "Domestic Intra-State (CGST 9% + SGST 9%)",
		Code:               "INTRA_STATE",
		IsInclusiveDefault: false,
		Rates: []TaxGroupItem{
			{TaxRateID: cgst9.ID, Rate: cgst9, SequenceOrder: 1},
			{TaxRateID: sgst9.ID, Rate: sgst9, SequenceOrder: 2},
		},
	}

	h.mockGroups["INTER_STATE"] = TaxGroup{
		ID:                 uuid.MustParse("30000000-0000-0000-0000-000000000002"),
		OrganizationID:     orgID,
		Name:               "Inter-State Trade (IGST 18%)",
		Code:               "INTER_STATE",
		IsInclusiveDefault: false,
		Rates: []TaxGroupItem{
			{TaxRateID: igst18.ID, Rate: igst18, SequenceOrder: 1},
		},
	}

	h.mockGroups["VAT_STANDARD"] = TaxGroup{
		ID:                 uuid.MustParse("30000000-0000-0000-0000-000000000003"),
		OrganizationID:     orgID,
		Name:               "Standard VAT 10%",
		Code:               "VAT_STANDARD",
		IsInclusiveDefault: true,
		Rates: []TaxGroupItem{
			{TaxRateID: vat10.ID, Rate: vat10, SequenceOrder: 1},
		},
	}

	h.mockGroups["COMPOUND_LUXURY"] = TaxGroup{
		ID:                 uuid.MustParse("30000000-0000-0000-0000-000000000004"),
		OrganizationID:     orgID,
		Name:               "VAT 10% + Luxury Cess 12% Compound",
		Code:               "COMPOUND_LUXURY",
		IsInclusiveDefault: false,
		Rates: []TaxGroupItem{
			{TaxRateID: vat10.ID, Rate: vat10, SequenceOrder: 1},
			{TaxRateID: cessCompound.ID, Rate: cessCompound, SequenceOrder: 2},
		},
	}
}

// Routes mounts the tax engine HTTP endpoints.
func (h *Handler) Routes() chi.Router {
	r := chi.NewRouter()

	if h.authMiddleware != nil {
		r.Use(h.authMiddleware)
	}
	r.Use(authctx.RequireOrganization)

	need := rbac.RequirePermission

	r.With(need(rbac.TaxRateView)).Get("/categories", h.ListCategories)
	r.With(need(rbac.TaxRateManage)).Post("/categories", h.CreateCategory)

	r.With(need(rbac.TaxRateView)).Get("/rates", h.ListRates)
	r.With(need(rbac.TaxRateManage)).Post("/rates", h.CreateRate)
	r.With(need(rbac.TaxRateManage)).Put("/rates/{id}", h.UpdateRate)
	r.With(need(rbac.TaxRateManage)).Delete("/rates/{id}", h.DeleteRate)

	r.With(need(rbac.TaxRateView)).Get("/groups", h.ListGroups)
	r.With(need(rbac.TaxRateManage)).Post("/groups", h.CreateGroup)
	r.With(need(rbac.TaxRateManage)).Put("/groups/{id}", h.UpdateGroup)
	r.With(need(rbac.TaxRateManage)).Delete("/groups/{id}", h.DeleteGroup)

	r.With(need(rbac.TaxRateView)).Post("/calculate", h.Calculate)

	return r
}

// ListCategories returns all tax categories.
func (h *Handler) ListCategories(w http.ResponseWriter, r *http.Request) {
	if h.db != nil {
		orgID := getOrganizationID(r)
		rows, err := h.db.Query(r.Context(), `
			SELECT id, organization_id, name, code, COALESCE(description, ''), is_active
			FROM tax_categories
			WHERE organization_id = $1
			ORDER BY name ASC
		`, orgID)
		if err != nil {
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to query tax categories")
			return
		}
		defer rows.Close()

		list := make([]TaxCategory, 0)
		for rows.Next() {
			var c TaxCategory
			if err := rows.Scan(&c.ID, &c.OrganizationID, &c.Name, &c.Code, &c.Description, &c.IsActive); err == nil {
				list = append(list, c)
			}
		}
		response.JSON(w, http.StatusOK, list)
		return
	}

	h.mockMu.RLock()
	defer h.mockMu.RUnlock()

	list := make([]TaxCategory, 0, len(h.mockCategories))
	for _, c := range h.mockCategories {
		list = append(list, c)
	}
	response.JSON(w, http.StatusOK, list)
}

// CreateCategory adds a new tax bracket category.
func (h *Handler) CreateCategory(w http.ResponseWriter, r *http.Request) {
	var cat TaxCategory
	if err := json.NewDecoder(r.Body).Decode(&cat); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_JSON", "Malformed request body")
		return
	}

	if h.db != nil {
		orgID := getOrganizationID(r)
		if cat.ID == uuid.Nil {
			cat.ID = uuid.New()
		}
		cat.OrganizationID = orgID
		cat.IsActive = true

		_, err := h.db.Exec(r.Context(), `
			INSERT INTO tax_categories (id, organization_id, name, code, description, is_active)
			VALUES ($1, $2, $3, $4, $5, $6)
		`, cat.ID, orgID, cat.Name, cat.Code, cat.Description, cat.IsActive)
		if err != nil {
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", fmt.Sprintf("Failed to create tax category: %v", err))
			return
		}

		response.JSON(w, http.StatusCreated, cat)
		return
	}

	cat.ID = uuid.New()
	cat.OrganizationID = uuid.MustParse("00000000-0000-0000-0000-000000000001")
	cat.IsActive = true

	h.mockMu.Lock()
	h.mockCategories[cat.Code] = cat
	h.mockMu.Unlock()

	response.JSON(w, http.StatusCreated, cat)
}

// ListRates returns individual statutory tax rates.
func (h *Handler) ListRates(w http.ResponseWriter, r *http.Request) {
	if h.db != nil {
		orgID := getOrganizationID(r)
		rows, err := h.db.Query(r.Context(), `
			SELECT id, organization_id, tax_category_id, name, code, rate, is_compound, compound_priority, ledger_account_id
			FROM tax_rates
			WHERE organization_id = $1
			ORDER BY name ASC
		`, orgID)
		if err != nil {
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to query tax rates")
			return
		}
		defer rows.Close()

		list := make([]TaxRate, 0)
		for rows.Next() {
			var rate TaxRate
			if err := rows.Scan(
				&rate.ID, &rate.OrganizationID, &rate.TaxCategoryID, &rate.Name,
				&rate.Code, &rate.Rate, &rate.IsCompound, &rate.CompoundPriority,
				&rate.LedgerAccountID,
			); err == nil {
				list = append(list, rate)
			}
		}
		response.JSON(w, http.StatusOK, list)
		return
	}

	h.mockMu.RLock()
	defer h.mockMu.RUnlock()

	list := make([]TaxRate, 0, len(h.mockRates))
	for _, rate := range h.mockRates {
		list = append(list, rate)
	}
	response.JSON(w, http.StatusOK, list)
}

// CreateRate defines a new statutory rate.
func (h *Handler) CreateRate(w http.ResponseWriter, r *http.Request) {
	var rate TaxRate
	if err := json.NewDecoder(r.Body).Decode(&rate); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_JSON", "Malformed request body")
		return
	}

	if h.db != nil {
		orgID := getOrganizationID(r)
		if rate.ID == uuid.Nil {
			rate.ID = uuid.New()
		}
		rate.OrganizationID = orgID

		// The category must belong to the caller's organization. A missing one falls back to this
		// organization's oldest category, never to another tenant's.
		if rate.TaxCategoryID == uuid.Nil {
			err := h.db.QueryRow(r.Context(), `SELECT id FROM tax_categories WHERE organization_id = $1 ORDER BY created_at ASC LIMIT 1`, orgID).Scan(&rate.TaxCategoryID)
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				slog.Error("resolve default tax category", slog.String("error", err.Error()))
				response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to create tax rate")
				return
			}
		} else {
			var ok bool
			if err := h.db.QueryRow(r.Context(), `SELECT EXISTS (SELECT 1 FROM tax_categories WHERE id = $1 AND organization_id = $2)`, rate.TaxCategoryID, orgID).Scan(&ok); err != nil {
				slog.Error("check tax category", slog.String("error", err.Error()))
				response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to create tax rate")
				return
			}
			if !ok {
				rate.TaxCategoryID = uuid.Nil
			}
		}
		if rate.TaxCategoryID == uuid.Nil {
			response.Error(w, http.StatusUnprocessableEntity, "TAX_CATEGORY_NOT_FOUND", "Create a tax category first, or choose one that belongs to your organization")
			return
		}
		if rate.Code == "" {
			clean := strings.ToUpper(strings.ReplaceAll(rate.Name, " ", "_"))
			rate.Code = fmt.Sprintf("%s_%s", clean, strings.ToUpper(uuid.New().String()[:4]))
		}

		_, err := h.db.Exec(r.Context(), `
			INSERT INTO tax_rates (id, organization_id, tax_category_id, name, code, rate, is_compound, compound_priority, ledger_account_id)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		`, rate.ID, orgID, rate.TaxCategoryID, rate.Name, rate.Code, rate.Rate, rate.IsCompound, rate.CompoundPriority, rate.LedgerAccountID)
		if err != nil {
			slog.Error("create tax rate", slog.String("error", err.Error()))
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to create tax rate")
			return
		}

		response.JSON(w, http.StatusCreated, rate)
		return
	}

	rate.ID = uuid.New()
	rate.OrganizationID = uuid.MustParse("00000000-0000-0000-0000-000000000001")

	h.mockMu.Lock()
	h.mockRates[rate.Code] = rate
	h.mockMu.Unlock()

	response.JSON(w, http.StatusCreated, rate)
}

// ListGroups returns all tax groups.
func (h *Handler) ListGroups(w http.ResponseWriter, r *http.Request) {
	if h.db != nil {
		orgID := getOrganizationID(r)
		ctx := r.Context()

		rows, err := h.db.Query(ctx, `
			SELECT id, organization_id, name, code, is_inclusive_default
			FROM tax_groups
			WHERE organization_id = $1
			ORDER BY name ASC
		`, orgID)
		if err != nil {
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to query tax groups")
			return
		}
		defer rows.Close()

		groups := make([]TaxGroup, 0)
		for rows.Next() {
			var g TaxGroup
			if err := rows.Scan(&g.ID, &g.OrganizationID, &g.Name, &g.Code, &g.IsInclusiveDefault); err == nil {
				groups = append(groups, g)
			}
		}
		rows.Close()

		for i := range groups {
			iRows, err := h.db.Query(ctx, `
				SELECT tgi.tax_rate_id, tgi.sequence_order,
				       tr.id, tr.organization_id, tr.tax_category_id, tr.name, tr.code,
				       tr.rate, tr.is_compound, tr.compound_priority, tr.ledger_account_id
				FROM tax_group_items tgi
				JOIN tax_rates tr ON tr.id = tgi.tax_rate_id
				WHERE tgi.tax_group_id = $1
				ORDER BY tgi.sequence_order ASC
			`, groups[i].ID)
			if err == nil {
				rates := make([]TaxGroupItem, 0)
				for iRows.Next() {
					var item TaxGroupItem
					if err := iRows.Scan(
						&item.TaxRateID, &item.SequenceOrder,
						&item.Rate.ID, &item.Rate.OrganizationID, &item.Rate.TaxCategoryID,
						&item.Rate.Name, &item.Rate.Code, &item.Rate.Rate,
						&item.Rate.IsCompound, &item.Rate.CompoundPriority, &item.Rate.LedgerAccountID,
					); err == nil {
						rates = append(rates, item)
					}
				}
				iRows.Close()
				groups[i].Rates = rates
			}
		}

		response.JSON(w, http.StatusOK, groups)
		return
	}

	h.mockMu.RLock()
	defer h.mockMu.RUnlock()

	list := make([]TaxGroup, 0, len(h.mockGroups))
	for _, g := range h.mockGroups {
		list = append(list, g)
	}
	response.JSON(w, http.StatusOK, list)
}

// CreateGroup defines a new tax group.
func (h *Handler) CreateGroup(w http.ResponseWriter, r *http.Request) {
	var group TaxGroup
	if err := json.NewDecoder(r.Body).Decode(&group); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_JSON", "Malformed request body")
		return
	}

	if h.db != nil {
		orgID := getOrganizationID(r)
		ctx := r.Context()

		if group.ID == uuid.Nil {
			group.ID = uuid.New()
		}
		group.OrganizationID = orgID
		if group.Code == "" {
			clean := strings.ToUpper(strings.ReplaceAll(group.Name, " ", "_"))
			group.Code = fmt.Sprintf("%s_%s", clean, strings.ToUpper(uuid.New().String()[:4]))
		}

		tx, err := h.db.Begin(ctx)
		if err != nil {
			response.Error(w, http.StatusInternalServerError, "TX_ERROR", "Failed to start transaction")
			return
		}
		defer tx.Rollback(ctx)

		_, err = tx.Exec(ctx, `
			INSERT INTO tax_groups (id, organization_id, name, code, is_inclusive_default)
			VALUES ($1, $2, $3, $4, $5)
		`, group.ID, orgID, group.Name, group.Code, group.IsInclusiveDefault)
		if err != nil {
			slog.Error("create tax group", slog.String("error", err.Error()))
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to create tax group")
			return
		}

		for idx, item := range group.Rates {
			seq := item.SequenceOrder
			if seq <= 0 {
				seq = idx + 1
			}
			itemID := uuid.New()
			// Only this organization's rates may join the group.
			res, err := tx.Exec(ctx, `
				INSERT INTO tax_group_items (id, tax_group_id, tax_rate_id, sequence_order)
				SELECT $1, $2, tr.id, $4 FROM tax_rates tr WHERE tr.id = $3 AND tr.organization_id = $5
			`, itemID, group.ID, item.TaxRateID, seq, orgID)
			if err != nil {
				slog.Error("link tax rate to group", slog.String("error", err.Error()))
				response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to create tax group")
				return
			}
			if res.RowsAffected() == 0 {
				response.Error(w, http.StatusUnprocessableEntity, "RATE_NOT_FOUND", "Tax rate not found")
				return
			}
		}

		if err := tx.Commit(ctx); err != nil {
			response.Error(w, http.StatusInternalServerError, "COMMIT_ERROR", "Failed to commit tax group transaction")
			return
		}

		response.JSON(w, http.StatusCreated, group)
		return
	}

	group.ID = uuid.New()
	group.OrganizationID = uuid.MustParse("00000000-0000-0000-0000-000000000001")

	h.mockMu.Lock()
	h.mockGroups[group.Code] = group
	h.mockMu.Unlock()

	response.JSON(w, http.StatusCreated, group)
}

// Calculate computes exact multi-tax figures.
func (h *Handler) Calculate(w http.ResponseWriter, r *http.Request) {
	var req CalculateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_JSON", "Malformed request body")
		return
	}

	// Resolve group code if not explicitly given or jurisdiction resolution requested
	groupCode := req.TaxGroupCode
	if groupCode == "" {
		groupCode = h.engine.ResolveJurisdiction(
			req.IsCustomerExempt,
			req.OriginCountry, req.DestinationCountry,
			req.OriginState, req.DestinationState,
		)
	}

	if groupCode == "EXEMPT" || groupCode == "ZERO_EXPORT" {
		response.JSON(w, http.StatusOK, TaxCalculationResult{
			TaxableAmount: req.Amount.Round(2),
			TotalTax:      decimal.Zero,
			TotalAmount:   req.Amount.Round(2),
			Mode:          req.Mode,
			Components:    []TaxComponentResult{},
		})
		return
	}

	if h.db != nil {
		orgID := getOrganizationID(r)
		ctx := r.Context()

		var g TaxGroup
		err := h.db.QueryRow(ctx, `
			SELECT id, organization_id, name, code, is_inclusive_default
			FROM tax_groups
			WHERE code = $1 AND organization_id = $2
		`, groupCode, orgID).Scan(&g.ID, &g.OrganizationID, &g.Name, &g.Code, &g.IsInclusiveDefault)
		if err == nil {
			iRows, err := h.db.Query(ctx, `
				SELECT tgi.tax_rate_id, tgi.sequence_order,
				       tr.id, tr.organization_id, tr.tax_category_id, tr.name, tr.code,
				       tr.rate, tr.is_compound, tr.compound_priority, tr.ledger_account_id
				FROM tax_group_items tgi
				JOIN tax_rates tr ON tr.id = tgi.tax_rate_id
				WHERE tgi.tax_group_id = $1
				ORDER BY tgi.sequence_order ASC
			`, g.ID)
			if err == nil {
				rates := make([]TaxGroupItem, 0)
				for iRows.Next() {
					var item TaxGroupItem
					if err := iRows.Scan(
						&item.TaxRateID, &item.SequenceOrder,
						&item.Rate.ID, &item.Rate.OrganizationID, &item.Rate.TaxCategoryID,
						&item.Rate.Name, &item.Rate.Code, &item.Rate.Rate,
						&item.Rate.IsCompound, &item.Rate.CompoundPriority, &item.Rate.LedgerAccountID,
					); err == nil {
						rates = append(rates, item)
					}
				}
				iRows.Close()
				g.Rates = rates
			}

			mode := req.Mode
			if mode == "" {
				if g.IsInclusiveDefault {
					mode = ModeInclusive
				} else {
					mode = ModeExclusive
				}
			}

			result := h.engine.Calculate(req.Amount, g, mode)
			response.JSON(w, http.StatusOK, result)
			return
		}
	}

	h.mockMu.RLock()
	defer h.mockMu.RUnlock()

	group, found := h.mockGroups[groupCode]
	if !found {
		// Fallback to standard VAT
		group = h.mockGroups["VAT_STANDARD"]
	}

	mode := req.Mode
	if mode == "" {
		if group.IsInclusiveDefault {
			mode = ModeInclusive
		} else {
			mode = ModeExclusive
		}
	}

	result := h.engine.Calculate(req.Amount, group, mode)
	response.JSON(w, http.StatusOK, result)
}
