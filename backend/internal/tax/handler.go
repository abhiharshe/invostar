package tax

import (
	"encoding/json"
	"net/http"
	"sync"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/invostar/invostar/pkg/response"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
)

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
	engine         *Engine
	mockMu         sync.RWMutex
	mockCategories map[string]TaxCategory
	mockRates      map[string]TaxRate
	mockGroups     map[string]TaxGroup
}

// NewHandler constructs a Tax handler.
func NewHandler(db *pgxpool.Pool) *Handler {
	h := &Handler{
		db:             db,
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

	r.Get("/categories", h.ListCategories)
	r.Post("/categories", h.CreateCategory)

	r.Get("/rates", h.ListRates)
	r.Post("/rates", h.CreateRate)

	r.Get("/groups", h.ListGroups)
	r.Post("/groups", h.CreateGroup)

	r.Post("/calculate", h.Calculate)

	return r
}

// ListCategories returns all tax categories.
func (h *Handler) ListCategories(w http.ResponseWriter, r *http.Request) {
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

	rate.ID = uuid.New()
	rate.OrganizationID = uuid.MustParse("00000000-0000-0000-0000-000000000001")

	h.mockMu.Lock()
	h.mockRates[rate.Code] = rate
	h.mockMu.Unlock()

	response.JSON(w, http.StatusCreated, rate)
}

// ListGroups returns all tax groups.
func (h *Handler) ListGroups(w http.ResponseWriter, r *http.Request) {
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

	h.mockMu.RLock()
	defer h.mockMu.RUnlock()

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

