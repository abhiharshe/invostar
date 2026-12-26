package catalog

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/invostar/invostar/internal/tax"
	"github.com/invostar/invostar/pkg/authctx"
	"github.com/invostar/invostar/pkg/cache"
	"github.com/invostar/invostar/pkg/database"
	"github.com/invostar/invostar/pkg/rbac"
	"github.com/invostar/invostar/pkg/response"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
)

var ErrNotFound = errors.New("product not found")

// Handler handles catalog, products, variants, UOM packaging conversions, and barcode lookups.
type Handler struct {
	db             *pgxpool.Pool
	cache          *cache.Cache
	authMiddleware func(http.Handler) http.Handler

	// In-memory fallback repository when running without live Postgres
	mockMu         sync.RWMutex
	mockCategories map[string]*CategoryDetail
	mockProducts   map[string]*ProductDetail
	mockBarcodes   map[string]*BarcodeLookupResult
	mockGroups     map[string]*ProductGroupDetail
}

// NewHandler creates a new catalog Handler.
func NewHandler(db *pgxpool.Pool, cacheClient *cache.Cache, authMiddleware ...func(http.Handler) http.Handler) *Handler {
	var mw func(http.Handler) http.Handler
	if len(authMiddleware) > 0 {
		mw = authMiddleware[0]
	}
	h := &Handler{
		db:             db,
		cache:          cacheClient,
		authMiddleware: mw,
		mockCategories: make(map[string]*CategoryDetail),
		mockProducts:   make(map[string]*ProductDetail),
		mockBarcodes:   make(map[string]*BarcodeLookupResult),
		mockGroups:     make(map[string]*ProductGroupDetail),
	}
	h.seedMockData()
	return h
}

// Routes mounts catalog endpoints on a Chi sub-router.
func (h *Handler) Routes() http.Handler {
	r := chi.NewRouter()

	if h.authMiddleware != nil {
		r.Use(h.authMiddleware)
	}

	r.Use(authctx.RequireOrganization)

	need := rbac.RequirePermission

	// Catalog Reference Lookups (open to every signed-in user: pickers across the app use them)
	r.Get("/categories", h.ListCategories)
	r.Get("/categories/{id}", h.GetCategory)
	r.Get("/brands", h.ListBrands)
	r.Get("/uoms", h.ListUOMs)

	// Read Operations
	view := need(rbac.CatalogProductView)
	r.With(view).Get("/products", h.ListProducts)
	r.With(view).Get("/products/{id}", h.GetProduct)
	r.With(view).Get("/barcode/{code}", h.LookupBarcode)
	r.With(view).Get("/import/template", h.DownloadImportTemplate)
	r.With(view).Get("/groups", h.ListProductGroups)
	r.With(view).Get("/groups/{id}", h.GetProductGroup)

	// Mutating Operations
	create, edit, del := need(rbac.CatalogProductCreate), need(rbac.CatalogProductEdit), need(rbac.CatalogProductDelete)
	r.With(create).Post("/categories", h.CreateCategory)
	r.With(edit).Put("/categories/{id}", h.UpdateCategory)
	r.With(del).Delete("/categories/{id}", h.DeleteCategory)

	r.With(create).Post("/products", h.CreateProduct)
	r.With(create).Post("/import", h.ImportProducts)
	r.With(edit).Put("/products/{id}", h.UpdateProduct)
	r.With(edit).Post("/products/{id}/uoms", h.UpsertProductUOM)
	r.With(edit).Delete("/products/{id}/uoms/{uomId}", h.DeleteProductUOM)
	r.With(del).Delete("/products/{id}", h.DeleteProduct)
	r.With(create).Post("/products/{id}/variants", h.CreateVariants)
	r.With(edit).Put("/products/{id}/variants/{variantId}", h.UpdateVariant)
	r.With(del).Delete("/products/{id}/variants/{variantId}", h.DeactivateVariant)

	r.With(create).Post("/groups", h.CreateProductGroup)
	r.With(edit).Put("/groups/{id}", h.UpdateProductGroup)
	r.With(del).Delete("/groups/{id}", h.DeleteProductGroup)

	return r
}

// CategoryItem represents a product category record.
type CategoryItem struct {
	ID               uuid.UUID  `json:"id"`
	ParentCategoryID *uuid.UUID `json:"parent_category_id,omitempty"`
	Name             string     `json:"name"`
	Code             string     `json:"code"`
	IsActive         bool       `json:"is_active"`
}

// CategoryDetail represents category with optional parent details, product count, and timestamps.
type CategoryDetail struct {
	ID               uuid.UUID  `json:"id"`
	OrganizationID   uuid.UUID  `json:"organization_id"`
	ParentCategoryID *uuid.UUID `json:"parent_category_id,omitempty"`
	ParentName       string     `json:"parent_name,omitempty"`
	Name             string     `json:"name"`
	Code             string     `json:"code"`
	IsActive         bool       `json:"is_active"`
	ProductCount     int        `json:"product_count"`
	CreatedAt        time.Time  `json:"created_at"`
}

// CreateCategoryRequest is the payload to create a new category.
type CreateCategoryRequest struct {
	ParentCategoryID *uuid.UUID `json:"parent_category_id"`
	Name             string     `json:"name"`
	Code             string     `json:"code"`
	IsActive         *bool      `json:"is_active"`
}

// UpdateCategoryRequest is the payload to update an existing category.
type UpdateCategoryRequest struct {
	ParentCategoryID *uuid.UUID `json:"parent_category_id"`
	Name             string     `json:"name"`
	Code             string     `json:"code"`
	IsActive         *bool      `json:"is_active"`
}

// BrandItem represents a product brand master record.
type BrandItem struct {
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"`
	Code        string    `json:"code"`
	Description string    `json:"description,omitempty"`
	IsActive    bool      `json:"is_active"`
}

// UOMDetail represents an organization Unit of Measure from migration 000002.
type UOMDetail struct {
	ID                uuid.UUID `json:"id"`
	CategoryID        uuid.UUID `json:"category_id"`
	CategoryName      string    `json:"category_name"`
	Name              string    `json:"name"`
	Code              string    `json:"code"`
	IsBaseForCategory bool      `json:"is_base_for_category"`
	IsDiscrete        bool      `json:"is_discrete"`
	DecimalPrecision  int       `json:"decimal_precision"`
}

// WarehouseStockBreakdown represents stock per warehouse for a product detail view.
type WarehouseStockBreakdown struct {
	WarehouseID      uuid.UUID       `json:"warehouse_id"`
	WarehouseName    string          `json:"warehouse_name"`
	WarehouseCode    string          `json:"warehouse_code"`
	BranchID         *uuid.UUID      `json:"branch_id,omitempty"`
	BranchName       string          `json:"branch_name"`
	VariantID        uuid.UUID       `json:"variant_id"`
	SKU              string          `json:"sku"`
	VariantName      string          `json:"variant_name"`
	QuantityOnHand   decimal.Decimal `json:"quantity_on_hand"`
	QuantityReserved decimal.Decimal `json:"quantity_reserved"`
	AvailableStock   decimal.Decimal `json:"available_stock"`
	ReorderPoint     decimal.Decimal `json:"reorder_point"`
}

// ProductDetail represents the rich product view with variants and UOM packaging.
type ProductDetail struct {
	ID             uuid.UUID                 `json:"id"`
	OrganizationID uuid.UUID                 `json:"organization_id"`
	CategoryID     *uuid.UUID                `json:"category_id,omitempty"`
	CategoryName   string                    `json:"category_name,omitempty"`
	BrandID        *uuid.UUID                `json:"brand_id,omitempty"`
	BrandName      string                    `json:"brand_name,omitempty"`
	Name           string                    `json:"name"`
	Description    string                    `json:"description,omitempty"`
	ProductType    string                    `json:"product_type"`       // 'standard', 'service', 'composite'
	TaxRate        *decimal.Decimal          `json:"tax_rate,omitempty"` // percent; absent when no tax category is set
	BaseUOM        string                    `json:"base_uom"`
	IsActive       bool                      `json:"is_active"`
	Variants       []VariantDetail           `json:"variants"`
	UOMConversions []PackagingUOMDetail      `json:"uom_conversions"`
	WarehouseStock []WarehouseStockBreakdown `json:"warehouse_stock,omitempty"`
	TotalStock     decimal.Decimal           `json:"total_stock"`
	OrgTotalStock  decimal.Decimal           `json:"org_total_stock"`
	CreatedAt      time.Time                 `json:"created_at"`
}

// VariantDetail represents a sellable SKU.
type VariantDetail struct {
	ID              uuid.UUID       `json:"id"`
	SKU             string          `json:"sku"`
	VariantName     string          `json:"variant_name"`
	RetailPrice     decimal.Decimal `json:"retail_price"`
	WholesalePrice  decimal.Decimal `json:"wholesale_price"`
	CostPrice       decimal.Decimal `json:"cost_price"`
	MinSellingPrice decimal.Decimal `json:"min_selling_price"`
	Attributes      map[string]any  `json:"attributes"`
	Barcodes        []string        `json:"barcodes"`
	StockOnHand     decimal.Decimal `json:"stock_on_hand"`
	Inactive        bool            `json:"inactive"` // taken off sale; kept for past documents
}

// PackagingUOMDetail defines alternate packaging units for cashier or purchasing.
type PackagingUOMDetail struct {
	ID               uuid.UUID        `json:"id,omitempty"`
	UOMID            uuid.UUID        `json:"uom_id"`
	UOMCode          string           `json:"uom_code"`
	UOMName          string           `json:"uom_name"`
	ConversionFactor decimal.Decimal  `json:"conversion_factor"`
	CustomPrice      *decimal.Decimal `json:"custom_price,omitempty"`
	Barcode          string           `json:"barcode,omitempty"`
}

// BarcodeLookupResult is returned instantly to POS terminal upon barcode scan.
type BarcodeLookupResult struct {
	ProductID        uuid.UUID       `json:"product_id"`
	VariantID        uuid.UUID       `json:"variant_id"`
	ProductName      string          `json:"product_name"`
	VariantName      string          `json:"variant_name"`
	SKU              string          `json:"sku"`
	ScannedBarcode   string          `json:"scanned_barcode"`
	BaseUOM          string          `json:"base_uom"`
	TransactionUOM   string          `json:"transaction_uom"`
	ConversionFactor decimal.Decimal `json:"conversion_factor"`
	RetailPrice      decimal.Decimal `json:"retail_price"`
	WholesalePrice   decimal.Decimal `json:"wholesale_price"`
	CostPrice        decimal.Decimal `json:"cost_price"`
	AvailableStock   decimal.Decimal `json:"available_stock"`
	// NeedsVariant marks a pack barcode shared by several variants: the cashier has to choose one.
	NeedsVariant bool `json:"needs_variant,omitempty"`
}

// CreateProductRequest is the payload for creating a product and initial variant.
type CreateProductRequest struct {
	Name           string               `json:"name"`
	Description    string               `json:"description"`
	ProductType    string               `json:"product_type"`       // 'standard', 'service', 'composite'
	CategoryID     *uuid.UUID           `json:"category_id"`
	BrandID        *uuid.UUID           `json:"brand_id"`
	BaseUOM        string               `json:"base_uom"` // 'PCS', 'KG', etc.
	SKU            string               `json:"sku"`
	VariantName    string               `json:"variant_name"`
	RetailPrice    decimal.Decimal      `json:"retail_price"`
	WholesalePrice decimal.Decimal      `json:"wholesale_price"`
	CostPrice      decimal.Decimal      `json:"cost_price"`
	InitialStock   decimal.Decimal      `json:"initial_stock"`
	WarehouseID    *uuid.UUID           `json:"warehouse_id"`
	Barcodes       []string             `json:"barcodes"`
	UOMConversions []PackagingUOMDetail `json:"uom_conversions"`
}

// UpdateProductRequest is the payload for updating product details & pricing.
type UpdateProductRequest struct {
	Name           string           `json:"name"`
	Description    *string          `json:"description"`
	ProductType    *string          `json:"product_type"`
	CategoryID     *uuid.UUID       `json:"category_id"`
	ClearCategory  bool             `json:"clear_category"`
	BrandID        *uuid.UUID       `json:"brand_id"`
	ClearBrand     bool             `json:"clear_brand"`
	BaseUOM        string           `json:"base_uom"`
	IsActive       *bool            `json:"is_active"`
	VariantID      *uuid.UUID       `json:"variant_id"`
	SKU            string           `json:"sku"`
	VariantName    string           `json:"variant_name"`
	RetailPrice    *decimal.Decimal `json:"retail_price"`
	WholesalePrice *decimal.Decimal `json:"wholesale_price"`
	CostPrice      *decimal.Decimal `json:"cost_price"`
	Barcodes       []string         `json:"barcodes"`
}

// UpsertProductUOMRequest defines a packaging conversion attached to a product.
type UpsertProductUOMRequest struct {
	UOMID            *uuid.UUID       `json:"uom_id"`
	UOMCode          string           `json:"uom_code"`
	ConversionFactor decimal.Decimal  `json:"conversion_factor"`
	CustomPrice      *decimal.Decimal `json:"custom_price"`
	Barcode          string           `json:"barcode"`
}

// ListCategories returns product categories for the authenticated organization.
// Supports ?include_inactive=true and ?search=
func (h *Handler) ListCategories(w http.ResponseWriter, r *http.Request) {
	includeInactive := strings.EqualFold(r.URL.Query().Get("include_inactive"), "true")
	search := strings.TrimSpace(r.URL.Query().Get("search"))

	if h.db != nil {
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()

		orgID, err := authctx.RequireOrganizationID(ctx)
		if err != nil {
			response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant context")
			return
		}

		query := `
			SELECT c.id, c.organization_id, c.parent_category_id, COALESCE(p.name, '') AS parent_name,
			       c.name, c.code, c.is_active,
			       (SELECT COUNT(*) FROM products pr WHERE pr.category_id = c.id) AS product_count,
			       c.created_at
			FROM categories c
			LEFT JOIN categories p ON p.id = c.parent_category_id
			WHERE c.organization_id = $1
		`
		args := []interface{}{orgID}
		argIdx := 2

		if !includeInactive {
			query += " AND c.is_active = TRUE"
		}

		if search != "" {
			query += fmt.Sprintf(" AND (c.name ILIKE $%d OR c.code ILIKE $%d)", argIdx, argIdx)
			args = append(args, "%"+search+"%")
			argIdx++
		}

		query += " ORDER BY c.name ASC"

		rows, err := h.db.Query(ctx, query, args...)
		if err != nil {
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", fmt.Sprintf("Failed to list categories: %v", err))
			return
		}
		defer rows.Close()

		list := []CategoryDetail{}
		for rows.Next() {
			var c CategoryDetail
			if err := rows.Scan(
				&c.ID, &c.OrganizationID, &c.ParentCategoryID, &c.ParentName,
				&c.Name, &c.Code, &c.IsActive, &c.ProductCount, &c.CreatedAt,
			); err == nil {
				list = append(list, c)
			}
		}
		response.JSON(w, http.StatusOK, list)
		return
	}

	h.mockMu.RLock()
	defer h.mockMu.RUnlock()

	list := []CategoryDetail{}
	for _, c := range h.mockCategories {
		if !includeInactive && !c.IsActive {
			continue
		}
		if search != "" && !strings.Contains(strings.ToLower(c.Name), strings.ToLower(search)) && !strings.Contains(strings.ToLower(c.Code), strings.ToLower(search)) {
			continue
		}
		list = append(list, *c)
	}
	response.JSON(w, http.StatusOK, list)
}

// GetCategory returns a single category by ID.
func (h *Handler) GetCategory(w http.ResponseWriter, r *http.Request) {
	categoryIDStr := chi.URLParam(r, "id")
	categoryID, err := uuid.Parse(categoryIDStr)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_ID", "Invalid category ID")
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

		var c CategoryDetail
		err = h.db.QueryRow(ctx, `
			SELECT c.id, c.organization_id, c.parent_category_id, COALESCE(p.name, '') AS parent_name,
			       c.name, c.code, c.is_active,
			       (SELECT COUNT(*) FROM products pr WHERE pr.category_id = c.id) AS product_count,
			       c.created_at
			FROM categories c
			LEFT JOIN categories p ON p.id = c.parent_category_id
			WHERE c.id = $1 AND c.organization_id = $2
		`, categoryID, orgID).Scan(
			&c.ID, &c.OrganizationID, &c.ParentCategoryID, &c.ParentName,
			&c.Name, &c.Code, &c.IsActive, &c.ProductCount, &c.CreatedAt,
		)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				response.Error(w, http.StatusNotFound, "NOT_FOUND", "Category not found")
				return
			}
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", fmt.Sprintf("Failed to get category: %v", err))
			return
		}
		response.JSON(w, http.StatusOK, c)
		return
	}

	h.mockMu.RLock()
	defer h.mockMu.RUnlock()

	c, ok := h.mockCategories[categoryID.String()]
	if !ok {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "Category not found")
		return
	}
	response.JSON(w, http.StatusOK, *c)
}

// CreateCategory inserts a new product category.
func (h *Handler) CreateCategory(w http.ResponseWriter, r *http.Request) {
	var req CreateCategoryRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_JSON", "Malformed request body")
		return
	}

	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		response.Error(w, http.StatusBadRequest, "VALIDATION_ERROR", "Category name is required")
		return
	}

	req.Code = strings.ToUpper(strings.TrimSpace(req.Code))
	if req.Code == "" {
		slug := strings.ReplaceAll(strings.ToUpper(req.Name), " ", "-")
		if len(slug) > 10 {
			slug = slug[:10]
		}
		req.Code = fmt.Sprintf("CAT-%s-%s", slug, uuid.New().String()[:4])
	}

	isActive := true
	if req.IsActive != nil {
		isActive = *req.IsActive
	}

	newID := uuid.New()

	if h.db != nil {
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()

		orgID, err := authctx.RequireOrganizationID(ctx)
		if err != nil {
			response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant context")
			return
		}

		var parentName string
		if req.ParentCategoryID != nil && *req.ParentCategoryID != uuid.Nil {
			err := h.db.QueryRow(ctx, `
				SELECT name FROM categories WHERE id = $1 AND organization_id = $2
			`, *req.ParentCategoryID, orgID).Scan(&parentName)
			if err != nil {
				response.Error(w, http.StatusBadRequest, "INVALID_PARENT_CATEGORY", "Parent category does not exist in this organization")
				return
			}
		}

		var createdAt time.Time
		err = h.db.QueryRow(ctx, `
			INSERT INTO categories (id, organization_id, parent_category_id, name, code, is_active, created_at)
			VALUES ($1, $2, $3, $4, $5, $6, NOW())
			RETURNING created_at
		`, newID, orgID, req.ParentCategoryID, req.Name, req.Code, isActive).Scan(&createdAt)

		if err != nil {
			if strings.Contains(err.Error(), "duplicate key") || strings.Contains(err.Error(), "unique constraint") {
				response.Error(w, http.StatusConflict, "DUPLICATE_CODE", "A category with this code already exists")
				return
			}
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", fmt.Sprintf("Failed to create category: %v", err))
			return
		}

		created := CategoryDetail{
			ID:               newID,
			OrganizationID:   orgID,
			ParentCategoryID: req.ParentCategoryID,
			ParentName:       parentName,
			Name:             req.Name,
			Code:             req.Code,
			IsActive:         isActive,
			ProductCount:     0,
			CreatedAt:        createdAt,
		}
		response.JSON(w, http.StatusCreated, created)
		return
	}

	h.mockMu.Lock()
	defer h.mockMu.Unlock()

	for _, c := range h.mockCategories {
		if strings.EqualFold(c.Code, req.Code) {
			response.Error(w, http.StatusConflict, "DUPLICATE_CODE", "A category with this code already exists")
			return
		}
	}

	var parentName string
	if req.ParentCategoryID != nil {
		if parent, ok := h.mockCategories[req.ParentCategoryID.String()]; ok {
			parentName = parent.Name
		} else {
			response.Error(w, http.StatusBadRequest, "INVALID_PARENT_CATEGORY", "Parent category does not exist")
			return
		}
	}

	orgID := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	created := &CategoryDetail{
		ID:               newID,
		OrganizationID:   orgID,
		ParentCategoryID: req.ParentCategoryID,
		ParentName:       parentName,
		Name:             req.Name,
		Code:             req.Code,
		IsActive:         isActive,
		ProductCount:     0,
		CreatedAt:        time.Now(),
	}
	h.mockCategories[newID.String()] = created
	response.JSON(w, http.StatusCreated, *created)
}

// UpdateCategory updates an existing product category.
func (h *Handler) UpdateCategory(w http.ResponseWriter, r *http.Request) {
	categoryIDStr := chi.URLParam(r, "id")
	categoryID, err := uuid.Parse(categoryIDStr)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_ID", "Invalid category ID")
		return
	}

	var req UpdateCategoryRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_JSON", "Malformed request body")
		return
	}

	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		response.Error(w, http.StatusBadRequest, "VALIDATION_ERROR", "Category name is required")
		return
	}

	req.Code = strings.ToUpper(strings.TrimSpace(req.Code))
	if req.Code == "" {
		response.Error(w, http.StatusBadRequest, "VALIDATION_ERROR", "Category code is required")
		return
	}

	if req.ParentCategoryID != nil && *req.ParentCategoryID == categoryID {
		response.Error(w, http.StatusBadRequest, "INVALID_PARENT_CATEGORY", "A category cannot be its own parent")
		return
	}

	isActive := true
	if req.IsActive != nil {
		isActive = *req.IsActive
	}

	if h.db != nil {
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()

		orgID, err := authctx.RequireOrganizationID(ctx)
		if err != nil {
			response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant context")
			return
		}

		var parentName string
		if req.ParentCategoryID != nil && *req.ParentCategoryID != uuid.Nil {
			err := h.db.QueryRow(ctx, `
				SELECT name FROM categories WHERE id = $1 AND organization_id = $2
			`, *req.ParentCategoryID, orgID).Scan(&parentName)
			if err != nil {
				response.Error(w, http.StatusBadRequest, "INVALID_PARENT_CATEGORY", "Parent category does not exist in this organization")
				return
			}
		}

		res, err := h.db.Exec(ctx, `
			UPDATE categories
			SET name = $1, code = $2, parent_category_id = $3, is_active = $4
			WHERE id = $5 AND organization_id = $6
		`, req.Name, req.Code, req.ParentCategoryID, isActive, categoryID, orgID)

		if err != nil {
			if strings.Contains(err.Error(), "duplicate key") || strings.Contains(err.Error(), "unique constraint") {
				response.Error(w, http.StatusConflict, "DUPLICATE_CODE", "A category with this code already exists")
				return
			}
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", fmt.Sprintf("Failed to update category: %v", err))
			return
		}

		if res.RowsAffected() == 0 {
			response.Error(w, http.StatusNotFound, "NOT_FOUND", "Category not found")
			return
		}

		var updated CategoryDetail
		_ = h.db.QueryRow(ctx, `
			SELECT c.id, c.organization_id, c.parent_category_id, COALESCE(p.name, '') AS parent_name,
			       c.name, c.code, c.is_active,
			       (SELECT COUNT(*) FROM products pr WHERE pr.category_id = c.id) AS product_count,
			       c.created_at
			FROM categories c
			LEFT JOIN categories p ON p.id = c.parent_category_id
			WHERE c.id = $1 AND c.organization_id = $2
		`, categoryID, orgID).Scan(
			&updated.ID, &updated.OrganizationID, &updated.ParentCategoryID, &updated.ParentName,
			&updated.Name, &updated.Code, &updated.IsActive, &updated.ProductCount, &updated.CreatedAt,
		)

		response.JSON(w, http.StatusOK, updated)
		return
	}

	h.mockMu.Lock()
	defer h.mockMu.Unlock()

	c, ok := h.mockCategories[categoryID.String()]
	if !ok {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "Category not found")
		return
	}

	for id, other := range h.mockCategories {
		if id != categoryID.String() && strings.EqualFold(other.Code, req.Code) {
			response.Error(w, http.StatusConflict, "DUPLICATE_CODE", "A category with this code already exists")
			return
		}
	}

	var parentName string
	if req.ParentCategoryID != nil {
		if parent, ok := h.mockCategories[req.ParentCategoryID.String()]; ok {
			parentName = parent.Name
		} else {
			response.Error(w, http.StatusBadRequest, "INVALID_PARENT_CATEGORY", "Parent category does not exist")
			return
		}
	}

	c.Name = req.Name
	c.Code = req.Code
	c.ParentCategoryID = req.ParentCategoryID
	c.ParentName = parentName
	c.IsActive = isActive

	response.JSON(w, http.StatusOK, *c)
}

// DeleteCategory removes a product category if it has no child categories and no linked products.
func (h *Handler) DeleteCategory(w http.ResponseWriter, r *http.Request) {
	categoryIDStr := chi.URLParam(r, "id")
	categoryID, err := uuid.Parse(categoryIDStr)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_ID", "Invalid category ID")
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

		var childCount int
		err = h.db.QueryRow(ctx, `
			SELECT COUNT(*) FROM categories
			WHERE parent_category_id = $1 AND organization_id = $2
		`, categoryID, orgID).Scan(&childCount)
		if err != nil {
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", fmt.Sprintf("Failed to check child categories: %v", err))
			return
		}
		if childCount > 0 {
			response.Error(w, http.StatusConflict, "CATEGORY_HAS_CHILDREN", fmt.Sprintf("Cannot delete category with %d child subcategories. Please reassign or delete subcategories first.", childCount))
			return
		}

		var productCount int
		err = h.db.QueryRow(ctx, `
			SELECT COUNT(*) FROM products
			WHERE category_id = $1 AND organization_id = $2
		`, categoryID, orgID).Scan(&productCount)
		if err != nil {
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", fmt.Sprintf("Failed to check linked products: %v", err))
			return
		}
		if productCount > 0 {
			response.Error(w, http.StatusConflict, "CATEGORY_IN_USE", fmt.Sprintf("Cannot delete category linked to %d products. Please reassign or remove products first.", productCount))
			return
		}

		res, err := h.db.Exec(ctx, `
			DELETE FROM categories
			WHERE id = $1 AND organization_id = $2
		`, categoryID, orgID)
		if err != nil {
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", fmt.Sprintf("Failed to delete category: %v", err))
			return
		}

		if res.RowsAffected() == 0 {
			response.Error(w, http.StatusNotFound, "NOT_FOUND", "Category not found")
			return
		}

		response.JSON(w, http.StatusOK, map[string]string{
			"message": "Category successfully deleted",
		})
		return
	}

	h.mockMu.Lock()
	defer h.mockMu.Unlock()

	c, ok := h.mockCategories[categoryID.String()]
	if !ok {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "Category not found")
		return
	}

	for _, other := range h.mockCategories {
		if other.ParentCategoryID != nil && *other.ParentCategoryID == categoryID {
			response.Error(w, http.StatusConflict, "CATEGORY_HAS_CHILDREN", "Cannot delete category that has child categories")
			return
		}
	}

	if c.ProductCount > 0 {
		response.Error(w, http.StatusConflict, "CATEGORY_IN_USE", "Cannot delete category linked to products")
		return
	}
	for _, p := range h.mockProducts {
		if p.CategoryID != nil && *p.CategoryID == categoryID {
			response.Error(w, http.StatusConflict, "CATEGORY_IN_USE", "Cannot delete category linked to products")
			return
		}
	}

	delete(h.mockCategories, categoryID.String())
	response.JSON(w, http.StatusOK, map[string]string{
		"message": "Category successfully deleted",
	})
}

// ListBrands returns active brands for the authenticated organization.
func (h *Handler) ListBrands(w http.ResponseWriter, r *http.Request) {
	if h.db != nil {
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()

		orgID, err := authctx.RequireOrganizationID(ctx)
		if err != nil {
			response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant context")
			return
		}

		rows, err := h.db.Query(ctx, `
			SELECT id, name, code, COALESCE(description, ''), is_active
			FROM brands
			WHERE organization_id = $1 AND is_active = TRUE
			ORDER BY name ASC
		`, orgID)
		if err != nil {
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", fmt.Sprintf("Failed to list brands: %v", err))
			return
		}
		defer rows.Close()

		list := []BrandItem{}
		for rows.Next() {
			var b BrandItem
			if err := rows.Scan(&b.ID, &b.Name, &b.Code, &b.Description, &b.IsActive); err == nil {
				list = append(list, b)
			}
		}
		response.JSON(w, http.StatusOK, list)
		return
	}

	response.JSON(w, http.StatusOK, []BrandItem{
		{ID: uuid.MustParse("b2000000-0000-0000-0000-000000000001"), Name: "Invostar Basics", Code: "BRD-INV", IsActive: true},
		{ID: uuid.MustParse("b2000000-0000-0000-0000-000000000002"), Name: "Artisan Roasters", Code: "BRD-ART", IsActive: true},
	})
}

// ListUOMs returns all Units of Measure for the organization.
func (h *Handler) ListUOMs(w http.ResponseWriter, r *http.Request) {
	if h.db != nil {
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()

		orgID, err := authctx.RequireOrganizationID(ctx)
		if err != nil {
			response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant context")
			return
		}

		rows, err := h.db.Query(ctx, `
			SELECT u.id, u.category_id, c.name, u.name, u.code, u.is_base_for_category,
			       c.is_discrete, c.decimal_precision
			FROM uoms u
			JOIN uom_categories c ON c.id = u.category_id
			WHERE u.organization_id = $1
			ORDER BY c.name ASC, u.is_base_for_category DESC, u.code ASC
		`, orgID)
		if err != nil {
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", fmt.Sprintf("Failed to list UOMs: %v", err))
			return
		}
		defer rows.Close()

		list := []UOMDetail{}
		for rows.Next() {
			var u UOMDetail
			if err := rows.Scan(
				&u.ID, &u.CategoryID, &u.CategoryName, &u.Name, &u.Code,
				&u.IsBaseForCategory, &u.IsDiscrete, &u.DecimalPrecision,
			); err == nil {
				list = append(list, u)
			}
		}
		response.JSON(w, http.StatusOK, list)
		return
	}

	catCount := uuid.MustParse("a1000000-0000-0000-0000-000000000001")
	catWeight := uuid.MustParse("a1000000-0000-0000-0000-000000000002")
	response.JSON(w, http.StatusOK, []UOMDetail{
		{ID: uuid.New(), CategoryID: catCount, CategoryName: "Count / Quantity", Name: "Piece", Code: "PCS", IsBaseForCategory: true, IsDiscrete: true, DecimalPrecision: 0},
		{ID: uuid.New(), CategoryID: catCount, CategoryName: "Count / Quantity", Name: "Box", Code: "BOX", IsBaseForCategory: false, IsDiscrete: true, DecimalPrecision: 0},
		{ID: uuid.New(), CategoryID: catCount, CategoryName: "Count / Quantity", Name: "Carton", Code: "CTN", IsBaseForCategory: false, IsDiscrete: true, DecimalPrecision: 0},
		{ID: uuid.New(), CategoryID: catWeight, CategoryName: "Weight", Name: "Kilogram", Code: "KG", IsBaseForCategory: true, IsDiscrete: false, DecimalPrecision: 3},
		{ID: uuid.New(), CategoryID: catWeight, CategoryName: "Weight", Name: "Gram", Code: "G", IsBaseForCategory: false, IsDiscrete: false, DecimalPrecision: 3},
	})
}

// ListProducts returns catalog products with variants, barcodes, UOM packaging, and branch-aware stock totals.
func (h *Handler) ListProducts(w http.ResponseWriter, r *http.Request) {
	query := strings.TrimSpace(strings.ToLower(r.URL.Query().Get("q")))
	categoryFilter := strings.TrimSpace(r.URL.Query().Get("category"))
	categoryIDParam := strings.TrimSpace(r.URL.Query().Get("category_id"))
	branchParam := strings.TrimSpace(r.URL.Query().Get("branch_id"))
	warehouseParam := strings.TrimSpace(r.URL.Query().Get("warehouse_id"))
	statusFilter := strings.TrimSpace(strings.ToLower(r.URL.Query().Get("status")))

	var branchUUID, warehouseUUID *uuid.UUID
	if branchParam != "" {
		if parsed, err := uuid.Parse(branchParam); err == nil && parsed != uuid.Nil {
			branchUUID = &parsed
		}
	}
	if warehouseParam != "" {
		if parsed, err := uuid.Parse(warehouseParam); err == nil && parsed != uuid.Nil {
			warehouseUUID = &parsed
		}
	}

	if h.db != nil {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()

		orgID, err := authctx.RequireOrganizationID(ctx)
		if err != nil {
			response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant context")
			return
		}

		where := []string{"p.organization_id = $1"}
		args := []any{orgID}
		argIdx := 2

		switch statusFilter {
		case "all":
			// include active and archived
		case "archived", "inactive":
			where = append(where, "p.is_active = FALSE")
		default:
			where = append(where, "p.is_active = TRUE")
		}

		if categoryIDParam != "" {
			if cid, err := uuid.Parse(categoryIDParam); err == nil && cid != uuid.Nil {
				where = append(where, fmt.Sprintf("p.category_id = $%d", argIdx))
				args = append(args, cid)
				argIdx++
			}
		} else if categoryFilter != "" {
			if cid, err := uuid.Parse(categoryFilter); err == nil && cid != uuid.Nil {
				where = append(where, fmt.Sprintf("p.category_id = $%d", argIdx))
				args = append(args, cid)
				argIdx++
			} else {
				where = append(where, fmt.Sprintf("(LOWER(COALESCE(c.name, 'General')) = LOWER($%d) OR LOWER(COALESCE(c.code, '')) = LOWER($%d))", argIdx, argIdx))
				args = append(args, categoryFilter)
				argIdx++
			}
		}

		if query != "" {
			where = append(where, fmt.Sprintf(`(
				LOWER(p.name) LIKE $%d
				OR LOWER(COALESCE(p.description, '')) LIKE $%d
				OR LOWER(COALESCE(c.name, '')) LIKE $%d
				OR LOWER(COALESCE(br.name, '')) LIKE $%d
				OR EXISTS (
					SELECT 1 FROM product_variants pv
					LEFT JOIN barcodes pb ON pb.variant_id = pv.id AND pb.organization_id = p.organization_id
					WHERE pv.product_id = p.id AND pv.organization_id = p.organization_id
					  AND (
						LOWER(pv.sku) LIKE $%d
						OR LOWER(pv.variant_name) LIKE $%d
						OR LOWER(COALESCE(pb.barcode, '')) LIKE $%d
					  )
				)
			)`, argIdx, argIdx, argIdx, argIdx, argIdx, argIdx, argIdx))
			args = append(args, "%"+query+"%")
			argIdx++
		}

		sqlQuery := fmt.Sprintf(`
			SELECT p.id, p.organization_id, p.category_id, COALESCE(c.name, 'General'),
			       p.brand_id, COALESCE(br.name, ''), p.name, COALESCE(p.description, ''),
			       COALESCE(p.product_type, 'standard'),
			       u.code, p.is_active, p.created_at
			FROM products p
			LEFT JOIN categories c ON c.id = p.category_id
			LEFT JOIN brands br ON br.id = p.brand_id
			JOIN uoms u ON u.id = p.base_uom_id
			WHERE %s
			ORDER BY p.created_at DESC
			LIMIT 100
		`, strings.Join(where, " AND "))

		rows, err := h.db.Query(ctx, sqlQuery, args...)
		if err != nil {
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", fmt.Sprintf("Failed to list products: %v", err))
			return
		}
		defer rows.Close()

		results := []*ProductDetail{}
		productMap := make(map[uuid.UUID]*ProductDetail)
		productIDs := []uuid.UUID{}

		for rows.Next() {
			var p ProductDetail
			if err := rows.Scan(
				&p.ID, &p.OrganizationID, &p.CategoryID, &p.CategoryName,
				&p.BrandID, &p.BrandName, &p.Name, &p.Description,
				&p.ProductType,
				&p.BaseUOM, &p.IsActive, &p.CreatedAt,
			); err == nil {
				p.Variants = []VariantDetail{}
				p.UOMConversions = []PackagingUOMDetail{}
				results = append(results, &p)
				productMap[p.ID] = &p
				productIDs = append(productIDs, p.ID)
			}
		}

		if len(productIDs) > 0 {
			if err := h.hydrateProductsRelations(ctx, orgID, productIDs, productMap, branchUUID, warehouseUUID, false); err != nil {
				response.Error(w, http.StatusInternalServerError, "DB_ERROR", fmt.Sprintf("Failed to hydrate catalog details: %v", err))
				return
			}
		}

		response.JSONWithMeta(w, http.StatusOK, results, &response.Meta{
			Total: int64(len(results)),
		})
		return
	}

	// Mock Fallback
	h.mockMu.RLock()
	defer h.mockMu.RUnlock()

	matched := []*ProductDetail{}
	for _, p := range h.mockProducts {
		if statusFilter != "all" {
			if (statusFilter == "archived" || statusFilter == "inactive") && p.IsActive {
				continue
			}
			if statusFilter == "" && !p.IsActive {
				continue
			}
		}
		if categoryFilter != "" && !strings.EqualFold(p.CategoryName, categoryFilter) {
			continue
		}
		if query != "" {
			matchText := strings.Contains(strings.ToLower(p.Name), query) ||
				strings.Contains(strings.ToLower(p.Description), query) ||
				strings.Contains(strings.ToLower(p.CategoryName), query) ||
				strings.Contains(strings.ToLower(p.BrandName), query)
			if !matchText {
				for _, v := range p.Variants {
					if strings.Contains(strings.ToLower(v.SKU), query) {
						matchText = true
						break
					}
					for _, bc := range v.Barcodes {
						if strings.Contains(strings.ToLower(bc), query) {
							matchText = true
							break
						}
					}
				}
			}
			if !matchText {
				continue
			}
		}
		matched = append(matched, p)
	}

	response.JSONWithMeta(w, http.StatusOK, matched, &response.Meta{
		Total: int64(len(matched)),
	})
}

// CreateProduct creates a new catalog product, variant, primary barcode, and optional initial stock.
func (h *Handler) CreateProduct(w http.ResponseWriter, r *http.Request) {
	var req CreateProductRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_JSON", "Malformed request body")
		return
	}

	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		response.Error(w, http.StatusBadRequest, "VALIDATION_ERROR", "Product name is required")
		return
	}
	req.SKU = strings.TrimSpace(req.SKU)
	if req.SKU == "" {
		req.SKU = fmt.Sprintf("SKU-%d", time.Now().UnixNano()%1000000)
	}
	req.BaseUOM = strings.TrimSpace(req.BaseUOM)
	if req.BaseUOM == "" {
		req.BaseUOM = "PCS"
	}
	req.VariantName = strings.TrimSpace(req.VariantName)
	if req.VariantName == "" {
		req.VariantName = "Standard"
	}

	productType := strings.ToLower(strings.TrimSpace(req.ProductType))
	if productType == "" {
		productType = "standard"
	}
	if productType != "standard" && productType != "service" && productType != "composite" {
		productType = "standard"
	}

	productID := uuid.New()
	variantID := uuid.New()

	if h.db != nil {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()

		id, hasAuth := authctx.FromContext(ctx)
		if !hasAuth || id.OrganizationID == uuid.Nil {
			response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant context")
			return
		}
		orgID := id.OrganizationID

		err := database.WithTransaction(ctx, h.db, func(tx pgx.Tx) error {
			// Case-insensitive Base UOM lookup
			var baseUOMID uuid.UUID
			err := tx.QueryRow(ctx, `
				SELECT id FROM uoms WHERE organization_id = $1 AND UPPER(code) = UPPER($2) LIMIT 1
			`, orgID, req.BaseUOM).Scan(&baseUOMID)
			if err != nil {
				err = tx.QueryRow(ctx, `
					SELECT id FROM uoms WHERE organization_id = $1 ORDER BY is_base_for_category DESC, created_at ASC LIMIT 1
				`, orgID).Scan(&baseUOMID)
				if err != nil {
					return fmt.Errorf("resolving base UOM for organization: %w", err)
				}
			}

			// Validate category & brand belong to tenant if supplied
			if req.CategoryID != nil && *req.CategoryID != uuid.Nil {
				var exists bool
				if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM categories WHERE id = $1 AND organization_id = $2)`, *req.CategoryID, orgID).Scan(&exists); err != nil || !exists {
					req.CategoryID = nil
				}
			} else {
				req.CategoryID = nil
			}
			if req.BrandID != nil && *req.BrandID != uuid.Nil {
				var exists bool
				if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM brands WHERE id = $1 AND organization_id = $2)`, *req.BrandID, orgID).Scan(&exists); err != nil || !exists {
					req.BrandID = nil
				}
			} else {
				req.BrandID = nil
			}

			// Insert Product
			_, err = tx.Exec(ctx, `
				INSERT INTO products (id, organization_id, category_id, brand_id, name, description, product_type, base_uom_id, is_active)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8, TRUE)
			`, productID, orgID, req.CategoryID, req.BrandID, req.Name, req.Description, productType, baseUOMID)
			if err != nil {
				return fmt.Errorf("inserting product: %w", err)
			}

			// Insert Primary Variant
			_, err = tx.Exec(ctx, `
				INSERT INTO product_variants (
					id, organization_id, product_id, sku, variant_name,
					retail_price, wholesale_price, cost_price
				) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
			`, variantID, orgID, productID, req.SKU, req.VariantName, req.RetailPrice, req.WholesalePrice, req.CostPrice)
			if err != nil {
				return fmt.Errorf("inserting variant: %w", err)
			}

			// Insert Barcodes
			for idx, bc := range req.Barcodes {
				bc = strings.TrimSpace(bc)
				if bc != "" {
					_, err = tx.Exec(ctx, `
						INSERT INTO barcodes (organization_id, variant_id, barcode, barcode_type, is_primary)
						VALUES ($1, $2, $3, 'EAN13', $4)
						ON CONFLICT (organization_id, barcode) DO NOTHING
					`, orgID, variantID, bc, idx == 0)
					if err != nil {
						return fmt.Errorf("inserting barcode: %w", err)
					}
				}
			}

			// Insert Optional UOM Packaging Conversions
			for _, conv := range req.UOMConversions {
				if !conv.ConversionFactor.IsPositive() {
					continue
				}
				uomID := conv.UOMID
				if uomID == uuid.Nil && strings.TrimSpace(conv.UOMCode) != "" {
					_ = tx.QueryRow(ctx, `
						SELECT id FROM uoms WHERE organization_id = $1 AND UPPER(code) = UPPER($2) LIMIT 1
					`, orgID, strings.TrimSpace(conv.UOMCode)).Scan(&uomID)
				}
				if uomID == uuid.Nil {
					continue
				}
				_, err = tx.Exec(ctx, `
					INSERT INTO product_uom_conversions (
						organization_id, product_id, uom_id, conversion_factor, custom_retail_price, barcode
					) VALUES ($1, $2, $3, $4, $5, NULLIF($6, ''))
					ON CONFLICT (product_id, uom_id) DO UPDATE
					SET conversion_factor = EXCLUDED.conversion_factor,
					    custom_retail_price = EXCLUDED.custom_retail_price,
					    barcode = EXCLUDED.barcode
				`, orgID, productID, uomID, conv.ConversionFactor, conv.CustomPrice, strings.TrimSpace(conv.Barcode))
				if err != nil {
					return fmt.Errorf("inserting uom conversion: %w", err)
				}
			}

			// Deposit Initial Stock if > 0 and item is physical
			if productType != "service" && req.InitialStock.IsPositive() {
				var targetWarehouseID uuid.UUID
				if req.WarehouseID != nil && *req.WarehouseID != uuid.Nil {
					_ = tx.QueryRow(ctx, `
						SELECT id FROM warehouses WHERE id = $1 AND organization_id = $2 AND is_active = TRUE
					`, *req.WarehouseID, orgID).Scan(&targetWarehouseID)
				}
				if targetWarehouseID == uuid.Nil && id.BranchID != nil && *id.BranchID != uuid.Nil {
					_ = tx.QueryRow(ctx, `
						SELECT id FROM warehouses
						WHERE organization_id = $1 AND branch_id = $2 AND is_active = TRUE
						ORDER BY created_at ASC LIMIT 1
					`, orgID, *id.BranchID).Scan(&targetWarehouseID)
				}
				if targetWarehouseID == uuid.Nil {
					_ = tx.QueryRow(ctx, `
						SELECT id FROM warehouses
						WHERE organization_id = $1 AND is_active = TRUE
						ORDER BY created_at ASC LIMIT 1
					`, orgID).Scan(&targetWarehouseID)
				}

				if targetWarehouseID != uuid.Nil {
					var newBalance decimal.Decimal
					err = tx.QueryRow(ctx, `
						INSERT INTO stock_levels (organization_id, warehouse_id, variant_id, quantity_on_hand)
						VALUES ($1, $2, $3, $4)
						ON CONFLICT (warehouse_id, variant_id) DO UPDATE
						SET quantity_on_hand = stock_levels.quantity_on_hand + EXCLUDED.quantity_on_hand, updated_at = NOW()
						RETURNING quantity_on_hand
					`, orgID, targetWarehouseID, variantID, req.InitialStock).Scan(&newBalance)
					if err != nil {
						return fmt.Errorf("initializing stock level: %w", err)
					}

					_, err = tx.Exec(ctx, `
						INSERT INTO stock_ledger_entries (
							organization_id, warehouse_id, variant_id, quantity_change, balance_after,
							unit_cost, reference_type, reference_id
						) VALUES ($1, $2, $3, $4, $5, $6, 'adjustment', $7)
					`, orgID, targetWarehouseID, variantID, req.InitialStock, newBalance, req.CostPrice, productID)
					if err != nil {
						return fmt.Errorf("inserting initial stock ledger entry: %w", err)
					}
				}
			}

			return nil
		})
		if err != nil {
			status := http.StatusInternalServerError
			if strings.Contains(err.Error(), "unique") || strings.Contains(err.Error(), "duplicate") {
				status = http.StatusConflict
			}
			response.Error(w, status, "CREATE_PRODUCT_FAILED", err.Error())
			return
		}

		created, err := h.loadProductByID(ctx, orgID, productID, id.BranchID, req.WarehouseID)
		if err != nil {
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", fmt.Sprintf("Product created but failed to reload: %v", err))
			return
		}
		response.JSON(w, http.StatusCreated, created)
		return
	}

	// Update Mock Store
	mockStock := req.InitialStock
	if productType == "service" {
		mockStock = decimal.Zero
	}
	newProduct := &ProductDetail{
		ID:            productID,
		Name:          req.Name,
		Description:   req.Description,
		ProductType:   productType,
		CategoryName:  "General",
		BaseUOM:       req.BaseUOM,
		IsActive:      true,
		TotalStock:    mockStock,
		OrgTotalStock: mockStock,
		CreatedAt:     time.Now().UTC(),
		Variants: []VariantDetail{
			{
				ID:             variantID,
				SKU:            req.SKU,
				VariantName:    req.VariantName,
				RetailPrice:    req.RetailPrice,
				WholesalePrice: req.WholesalePrice,
				CostPrice:      req.CostPrice,
				Barcodes:       req.Barcodes,
				StockOnHand:    mockStock,
			},
		},
		UOMConversions: req.UOMConversions,
	}

	h.mockMu.Lock()
	h.mockProducts[productID.String()] = newProduct
	for _, bc := range req.Barcodes {
		h.mockBarcodes[bc] = &BarcodeLookupResult{
			ProductID:        productID,
			VariantID:        variantID,
			ProductName:      req.Name,
			VariantName:      req.VariantName,
			SKU:              req.SKU,
			ScannedBarcode:   bc,
			BaseUOM:          req.BaseUOM,
			TransactionUOM:   req.BaseUOM,
			ConversionFactor: decimal.NewFromInt(1),
			RetailPrice:      req.RetailPrice,
			WholesalePrice:   req.WholesalePrice,
			CostPrice:        req.CostPrice,
			AvailableStock:   req.InitialStock,
		}
	}
	h.mockMu.Unlock()

	response.JSON(w, http.StatusCreated, newProduct)
}

// GetProduct returns full product details by UUID, including warehouse stock distribution.
func (h *Handler) GetProduct(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")

	if h.db != nil {
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()

		orgID, err := authctx.RequireOrganizationID(ctx)
		if err != nil {
			response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant context")
			return
		}

		productID, err := uuid.Parse(idStr)
		if err != nil || productID == uuid.Nil {
			response.Error(w, http.StatusBadRequest, "INVALID_ID", "Invalid product UUID")
			return
		}

		var branchUUID, warehouseUUID *uuid.UUID
		if bp := strings.TrimSpace(r.URL.Query().Get("branch_id")); bp != "" {
			if p, err := uuid.Parse(bp); err == nil && p != uuid.Nil {
				branchUUID = &p
			}
		}
		if wp := strings.TrimSpace(r.URL.Query().Get("warehouse_id")); wp != "" {
			if p, err := uuid.Parse(wp); err == nil && p != uuid.Nil {
				warehouseUUID = &p
			}
		}

		product, err := h.loadProductByID(ctx, orgID, productID, branchUUID, warehouseUUID)
		if err != nil {
			if errors.Is(err, ErrNotFound) || errors.Is(err, pgx.ErrNoRows) {
				response.Error(w, http.StatusNotFound, "NOT_FOUND", "Product not found")
				return
			}
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", fmt.Sprintf("Failed to load product: %v", err))
			return
		}
		response.JSON(w, http.StatusOK, product)
		return
	}

	h.mockMu.RLock()
	product, found := h.mockProducts[idStr]
	h.mockMu.RUnlock()

	if !found {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "Product not found")
		return
	}

	response.JSON(w, http.StatusOK, product)
}

// UpdateProduct updates product metadata, variants, barcodes, and prices.
func (h *Handler) UpdateProduct(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")

	var req UpdateProductRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_JSON", "Malformed request body")
		return
	}

	if h.db != nil {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()

		orgID, err := authctx.RequireOrganizationID(ctx)
		if err != nil {
			response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant context")
			return
		}

		productID, err := uuid.Parse(idStr)
		if err != nil || productID == uuid.Nil {
			response.Error(w, http.StatusBadRequest, "INVALID_ID", "Invalid product UUID")
			return
		}

		err = database.WithTransaction(ctx, h.db, func(tx pgx.Tx) error {
			var existingName string
			err := tx.QueryRow(ctx, `
				SELECT name FROM products WHERE id = $1 AND organization_id = $2 FOR UPDATE
			`, productID, orgID).Scan(&existingName)
			if err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return ErrNotFound
				}
				return err
			}

			// Optional base_uom_id resolution
			var newBaseUOMID *uuid.UUID
			if strings.TrimSpace(req.BaseUOM) != "" {
				var uomID uuid.UUID
				if err := tx.QueryRow(ctx, `
					SELECT id FROM uoms WHERE organization_id = $1 AND UPPER(code) = UPPER($2) LIMIT 1
				`, orgID, strings.TrimSpace(req.BaseUOM)).Scan(&uomID); err == nil {
					newBaseUOMID = &uomID
				}
			}

			if req.ClearCategory {
				_, err = tx.Exec(ctx, `UPDATE products SET category_id = NULL, updated_at = NOW() WHERE id = $1 AND organization_id = $2`, productID, orgID)
				if err != nil {
					return err
				}
			} else if req.CategoryID != nil && *req.CategoryID != uuid.Nil {
				_, err = tx.Exec(ctx, `UPDATE products SET category_id = $1, updated_at = NOW() WHERE id = $2 AND organization_id = $3`, *req.CategoryID, productID, orgID)
				if err != nil {
					return err
				}
			}

			if req.ClearBrand {
				_, err = tx.Exec(ctx, `UPDATE products SET brand_id = NULL, updated_at = NOW() WHERE id = $1 AND organization_id = $2`, productID, orgID)
				if err != nil {
					return err
				}
			} else if req.BrandID != nil && *req.BrandID != uuid.Nil {
				_, err = tx.Exec(ctx, `UPDATE products SET brand_id = $1, updated_at = NOW() WHERE id = $2 AND organization_id = $3`, *req.BrandID, productID, orgID)
				if err != nil {
					return err
				}
			}

			if req.ProductType != nil {
				pt := strings.ToLower(strings.TrimSpace(*req.ProductType))
				if pt == "standard" || pt == "service" || pt == "composite" {
					_, err = tx.Exec(ctx, `UPDATE products SET product_type = $1, updated_at = NOW() WHERE id = $2 AND organization_id = $3`, pt, productID, orgID)
					if err != nil {
						return err
					}
				}
			}

			_, err = tx.Exec(ctx, `
				UPDATE products
				SET name = COALESCE(NULLIF($1, ''), name),
				    description = COALESCE($2, description),
				    base_uom_id = COALESCE($3, base_uom_id),
				    is_active = COALESCE($4, is_active),
				    updated_at = NOW()
				WHERE id = $5 AND organization_id = $6
			`, strings.TrimSpace(req.Name), req.Description, newBaseUOMID, req.IsActive, productID, orgID)
			if err != nil {
				return fmt.Errorf("updating product: %w", err)
			}

			// Locate target variant to update
			var targetVariantID uuid.UUID
			if req.VariantID != nil && *req.VariantID != uuid.Nil {
				_ = tx.QueryRow(ctx, `
					SELECT id FROM product_variants WHERE id = $1 AND product_id = $2 AND organization_id = $3
				`, *req.VariantID, productID, orgID).Scan(&targetVariantID)
			}
			if targetVariantID == uuid.Nil {
				_ = tx.QueryRow(ctx, `
					SELECT id FROM product_variants WHERE product_id = $1 AND organization_id = $2 ORDER BY created_at ASC LIMIT 1
				`, productID, orgID).Scan(&targetVariantID)
			}

			if targetVariantID != uuid.Nil {
				_, err = tx.Exec(ctx, `
					UPDATE product_variants
					SET sku = COALESCE(NULLIF($1, ''), sku),
					    variant_name = COALESCE(NULLIF($2, ''), variant_name),
					    retail_price = COALESCE($3, retail_price),
					    wholesale_price = COALESCE($4, wholesale_price),
					    cost_price = COALESCE($5, cost_price),
					    updated_at = NOW()
					WHERE id = $6 AND organization_id = $7
				`, strings.TrimSpace(req.SKU), strings.TrimSpace(req.VariantName), req.RetailPrice, req.WholesalePrice, req.CostPrice, targetVariantID, orgID)
				if err != nil {
					return fmt.Errorf("updating product variant: %w", err)
				}

				if req.Barcodes != nil {
					if _, err := tx.Exec(ctx, `DELETE FROM barcodes WHERE variant_id = $1 AND organization_id = $2`, targetVariantID, orgID); err != nil {
						return fmt.Errorf("clearing old barcodes: %w", err)
					}
					for idx, bc := range req.Barcodes {
						bc = strings.TrimSpace(bc)
						if bc != "" {
							_, err := tx.Exec(ctx, `
								INSERT INTO barcodes (organization_id, variant_id, barcode, barcode_type, is_primary)
								VALUES ($1, $2, $3, 'EAN13', $4)
								ON CONFLICT (organization_id, barcode) DO NOTHING
							`, orgID, targetVariantID, bc, idx == 0)
							if err != nil {
								return fmt.Errorf("updating barcodes: %w", err)
							}
						}
					}
				}
			}

			return nil
		})
		if err != nil {
			if errors.Is(err, ErrNotFound) {
				response.Error(w, http.StatusNotFound, "NOT_FOUND", "Product not found")
				return
			}
			status := http.StatusInternalServerError
			if strings.Contains(err.Error(), "unique") || strings.Contains(err.Error(), "duplicate") {
				status = http.StatusConflict
			}
			response.Error(w, status, "UPDATE_FAILED", err.Error())
			return
		}

		updated, err := h.loadProductByID(ctx, orgID, productID, nil, nil)
		if err != nil {
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", fmt.Sprintf("Failed to reload updated product: %v", err))
			return
		}
		response.JSON(w, http.StatusOK, updated)
		return
	}

	h.mockMu.Lock()
	defer h.mockMu.Unlock()

	product, found := h.mockProducts[idStr]
	if !found {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "Product not found")
		return
	}

	if strings.TrimSpace(req.Name) != "" {
		product.Name = strings.TrimSpace(req.Name)
	}
	if req.Description != nil {
		product.Description = *req.Description
	}
	if req.IsActive != nil {
		product.IsActive = *req.IsActive
	}
	if req.ProductType != nil {
		pt := strings.ToLower(strings.TrimSpace(*req.ProductType))
		if pt == "standard" || pt == "service" || pt == "composite" {
			product.ProductType = pt
		}
	}
	if len(product.Variants) > 0 {
		if strings.TrimSpace(req.SKU) != "" {
			product.Variants[0].SKU = strings.TrimSpace(req.SKU)
		}
		if req.RetailPrice != nil {
			product.Variants[0].RetailPrice = *req.RetailPrice
		}
		if req.WholesalePrice != nil {
			product.Variants[0].WholesalePrice = *req.WholesalePrice
		}
		if req.CostPrice != nil {
			product.Variants[0].CostPrice = *req.CostPrice
		}
		if req.Barcodes != nil {
			product.Variants[0].Barcodes = req.Barcodes
		}
	}

	response.JSON(w, http.StatusOK, product)
}

// DeleteProduct archives a product so historical orders retain intact snapshots.
func (h *Handler) DeleteProduct(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")

	if h.db != nil {
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()

		orgID, err := authctx.RequireOrganizationID(ctx)
		if err != nil {
			response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant context")
			return
		}

		productID, err := uuid.Parse(idStr)
		if err != nil || productID == uuid.Nil {
			response.Error(w, http.StatusBadRequest, "INVALID_ID", "Invalid product UUID")
			return
		}

		cmdTag, err := h.db.Exec(ctx, `
			UPDATE products SET is_active = FALSE, updated_at = NOW()
			WHERE id = $1 AND organization_id = $2
		`, productID, orgID)
		if err != nil {
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", fmt.Sprintf("Failed to archive product: %v", err))
			return
		}
		if cmdTag.RowsAffected() == 0 {
			response.Error(w, http.StatusNotFound, "NOT_FOUND", "Product not found")
			return
		}

		response.JSON(w, http.StatusOK, map[string]string{
			"message": "Product archived successfully",
		})
		return
	}

	h.mockMu.Lock()
	defer h.mockMu.Unlock()

	if _, found := h.mockProducts[idStr]; !found {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "Product not found")
		return
	}
	delete(h.mockProducts, idStr)

	response.JSON(w, http.StatusOK, map[string]string{
		"message": "Product archived successfully",
	})
}

// UpsertProductUOM adds or updates a packaging unit conversion for a product.
func (h *Handler) UpsertProductUOM(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")

	var req UpsertProductUOMRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_JSON", "Malformed request body")
		return
	}
	if !req.ConversionFactor.IsPositive() {
		response.Error(w, http.StatusBadRequest, "VALIDATION_ERROR", "Conversion factor must be greater than zero")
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

		productID, err := uuid.Parse(idStr)
		if err != nil || productID == uuid.Nil {
			response.Error(w, http.StatusBadRequest, "INVALID_ID", "Invalid product UUID")
			return
		}

		var exists bool
		if err := h.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM products WHERE id = $1 AND organization_id = $2)`, productID, orgID).Scan(&exists); err != nil || !exists {
			response.Error(w, http.StatusNotFound, "NOT_FOUND", "Product not found")
			return
		}

		var resolvedUOMID uuid.UUID
		if req.UOMID != nil && *req.UOMID != uuid.Nil {
			err = h.db.QueryRow(ctx, `SELECT id FROM uoms WHERE id = $1 AND organization_id = $2`, *req.UOMID, orgID).Scan(&resolvedUOMID)
		} else if strings.TrimSpace(req.UOMCode) != "" {
			err = h.db.QueryRow(ctx, `SELECT id FROM uoms WHERE organization_id = $1 AND UPPER(code) = UPPER($2) LIMIT 1`, orgID, strings.TrimSpace(req.UOMCode)).Scan(&resolvedUOMID)
		} else {
			err = errors.New("missing uom_id or uom_code")
		}
		if err != nil || resolvedUOMID == uuid.Nil {
			response.Error(w, http.StatusBadRequest, "INVALID_UOM", "Target Unit of Measure not found in organization")
			return
		}

		_, err = h.db.Exec(ctx, `
			INSERT INTO product_uom_conversions (
				organization_id, product_id, uom_id, conversion_factor, custom_retail_price, barcode
			) VALUES ($1, $2, $3, $4, $5, NULLIF($6, ''))
			ON CONFLICT (product_id, uom_id) DO UPDATE
			SET conversion_factor = EXCLUDED.conversion_factor,
			    custom_retail_price = EXCLUDED.custom_retail_price,
			    barcode = EXCLUDED.barcode
		`, orgID, productID, resolvedUOMID, req.ConversionFactor, req.CustomPrice, strings.TrimSpace(req.Barcode))
		if err != nil {
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", fmt.Sprintf("Failed to save UOM conversion: %v", err))
			return
		}

		updated, err := h.loadProductByID(ctx, orgID, productID, nil, nil)
		if err != nil {
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Saved conversion but failed to reload product")
			return
		}
		response.JSON(w, http.StatusOK, updated)
		return
	}

	h.mockMu.Lock()
	defer h.mockMu.Unlock()

	product, found := h.mockProducts[idStr]
	if !found {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "Product not found")
		return
	}

	code := strings.ToUpper(strings.TrimSpace(req.UOMCode))
	if code == "" {
		code = "PACK"
	}
	updatedConv := PackagingUOMDetail{
		UOMID:            uuid.New(),
		UOMCode:          code,
		UOMName:          fmt.Sprintf("%s (%s %s)", code, req.ConversionFactor.String(), product.BaseUOM),
		ConversionFactor: req.ConversionFactor,
		CustomPrice:      req.CustomPrice,
		Barcode:          strings.TrimSpace(req.Barcode),
	}

	replaced := false
	for i := range product.UOMConversions {
		if strings.EqualFold(product.UOMConversions[i].UOMCode, code) {
			product.UOMConversions[i] = updatedConv
			replaced = true
			break
		}
	}
	if !replaced {
		product.UOMConversions = append(product.UOMConversions, updatedConv)
	}

	response.JSON(w, http.StatusOK, product)
}

// DeleteProductUOM removes a packaging conversion from a product.
func (h *Handler) DeleteProductUOM(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	uomIDStr := chi.URLParam(r, "uomId")

	if h.db != nil {
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()

		orgID, err := authctx.RequireOrganizationID(ctx)
		if err != nil {
			response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant context")
			return
		}

		productID, err := uuid.Parse(idStr)
		if err != nil {
			response.Error(w, http.StatusBadRequest, "INVALID_ID", "Invalid product ID")
			return
		}
		uomID, err := uuid.Parse(uomIDStr)
		if err != nil {
			response.Error(w, http.StatusBadRequest, "INVALID_ID", "Invalid UOM ID")
			return
		}

		_, err = h.db.Exec(ctx, `
			DELETE FROM product_uom_conversions
			WHERE product_id = $1 AND uom_id = $2 AND organization_id = $3
		`, productID, uomID, orgID)
		if err != nil {
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", fmt.Sprintf("Failed to remove UOM conversion: %v", err))
			return
		}

		updated, err := h.loadProductByID(ctx, orgID, productID, nil, nil)
		if err != nil {
			response.Error(w, http.StatusNotFound, "NOT_FOUND", "Product not found")
			return
		}
		response.JSON(w, http.StatusOK, updated)
		return
	}

	h.mockMu.Lock()
	defer h.mockMu.Unlock()

	product, found := h.mockProducts[idStr]
	if !found {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "Product not found")
		return
	}

	filtered := []PackagingUOMDetail{}
	for _, conv := range product.UOMConversions {
		if conv.UOMID.String() != uomIDStr && !strings.EqualFold(conv.UOMCode, uomIDStr) {
			filtered = append(filtered, conv)
		}
	}
	product.UOMConversions = filtered

	response.JSON(w, http.StatusOK, product)
}

// LookupBarcode provides high-speed (<10ms) tenant-scoped barcode resolution for POS scanners.
func (h *Handler) LookupBarcode(w http.ResponseWriter, r *http.Request) {
	code := strings.TrimSpace(chi.URLParam(r, "code"))
	if code == "" {
		response.Error(w, http.StatusBadRequest, "MISSING_BARCODE", "Barcode code parameter is required")
		return
	}

	if h.db != nil {
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()

		id, ok := authctx.FromContext(ctx)
		if !ok || id.OrganizationID == uuid.Nil {
			response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant context")
			return
		}
		orgID := id.OrganizationID

		var warehouseUUID, branchUUID *uuid.UUID
		if wp := strings.TrimSpace(r.URL.Query().Get("warehouse_id")); wp != "" {
			if p, err := uuid.Parse(wp); err == nil && p != uuid.Nil {
				warehouseUUID = &p
			}
		} else if bp := strings.TrimSpace(r.URL.Query().Get("branch_id")); bp != "" {
			if p, err := uuid.Parse(bp); err == nil && p != uuid.Nil {
				branchUUID = &p
			}
		} else if id.BranchID != nil && *id.BranchID != uuid.Nil {
			branchUUID = id.BranchID
		}

		scopeKey := "org"
		if warehouseUUID != nil {
			scopeKey = "wh:" + warehouseUUID.String()
		} else if branchUUID != nil {
			scopeKey = "br:" + branchUUID.String()
		}

		cacheKey := fmt.Sprintf("barcode:%s:%s:%s", orgID.String(), scopeKey, code)
		if h.cache != nil {
			var cachedResult BarcodeLookupResult
			if err := h.cache.Get(ctx, cacheKey, &cachedResult); err == nil {
				response.JSON(w, http.StatusOK, cachedResult)
				return
			}
		}

		var result BarcodeLookupResult
		err := h.db.QueryRow(ctx, `
			SELECT p.id, v.id, p.name, v.variant_name, v.sku, b.barcode, u.code,
			       v.retail_price, v.wholesale_price, v.cost_price,
			       COALESCE(SUM(s.quantity_on_hand - s.quantity_reserved), 0.0000)
			FROM barcodes b
			JOIN product_variants v ON v.id = b.variant_id AND v.organization_id = b.organization_id
			JOIN products p ON p.id = v.product_id AND p.organization_id = b.organization_id
			JOIN uoms u ON u.id = p.base_uom_id
			LEFT JOIN (
				stock_levels s
				JOIN warehouses w ON w.id = s.warehouse_id
					AND ($3::uuid IS NULL OR w.id = $3)
					AND ($4::uuid IS NULL OR w.branch_id = $4)
			) ON s.variant_id = v.id AND s.organization_id = b.organization_id
			WHERE b.organization_id = $1
			  AND b.barcode = $2
			  AND p.is_active = TRUE
			  AND v.is_active = TRUE
			GROUP BY p.id, v.id, p.name, v.variant_name, v.sku, b.barcode, u.code,
			         v.retail_price, v.wholesale_price, v.cost_price
			LIMIT 1
		`, orgID, code, warehouseUUID, branchUUID).Scan(
			&result.ProductID, &result.VariantID, &result.ProductName, &result.VariantName, &result.SKU,
			&result.ScannedBarcode, &result.BaseUOM, &result.RetailPrice, &result.WholesalePrice, &result.CostPrice,
			&result.AvailableStock,
		)
		if err == nil {
			result.TransactionUOM = result.BaseUOM
			result.ConversionFactor = decimal.NewFromInt(1)
			if h.cache != nil {
				_ = h.cache.Set(ctx, cacheKey, result, 15*time.Minute)
			}
			response.JSON(w, http.StatusOK, result)
			return
		}

		// Check packaging UOM barcodes (Case / Box / Carton)
		err = h.db.QueryRow(ctx, `
			SELECT p.id, v.id, p.name, v.variant_name, v.sku, puc.barcode, bu.code, pu.code,
			       puc.conversion_factor, COALESCE(puc.custom_retail_price, v.retail_price * puc.conversion_factor),
			       COALESCE(puc.custom_wholesale_price, v.wholesale_price * puc.conversion_factor),
			       v.cost_price * puc.conversion_factor,
			       (SELECT COUNT(*) FROM product_variants x
			        WHERE x.product_id = p.id AND x.organization_id = $1 AND x.is_active) > 1,
			       COALESCE(SUM(s.quantity_on_hand - s.quantity_reserved), 0.0000)
			FROM product_uom_conversions puc
			JOIN products p ON p.id = puc.product_id AND p.organization_id = puc.organization_id
			JOIN product_variants v ON v.product_id = p.id AND v.organization_id = puc.organization_id
			JOIN uoms bu ON bu.id = p.base_uom_id
			JOIN uoms pu ON pu.id = puc.uom_id
			LEFT JOIN (
				stock_levels s
				JOIN warehouses w ON w.id = s.warehouse_id
					AND ($3::uuid IS NULL OR w.id = $3)
					AND ($4::uuid IS NULL OR w.branch_id = $4)
			) ON s.variant_id = v.id AND s.organization_id = puc.organization_id
			WHERE puc.organization_id = $1
			  AND puc.barcode = $2
			  AND p.is_active = TRUE
			  AND v.is_active = TRUE
			GROUP BY p.id, v.id, p.name, v.variant_name, v.sku, puc.barcode, bu.code, pu.code,
			         puc.conversion_factor, puc.custom_retail_price, puc.custom_wholesale_price,
			         v.retail_price, v.wholesale_price, v.cost_price, v.created_at
			ORDER BY v.created_at ASC
			LIMIT 1
		`, orgID, code, warehouseUUID, branchUUID).Scan(
			&result.ProductID, &result.VariantID, &result.ProductName, &result.VariantName, &result.SKU,
			&result.ScannedBarcode, &result.BaseUOM, &result.TransactionUOM, &result.ConversionFactor,
			&result.RetailPrice, &result.WholesalePrice, &result.CostPrice, &result.NeedsVariant, &result.AvailableStock,
		)
		if err == nil {
			if result.ConversionFactor.IsPositive() {
				result.AvailableStock = result.AvailableStock.Div(result.ConversionFactor).Floor()
			}
			if h.cache != nil {
				_ = h.cache.Set(ctx, cacheKey, result, 15*time.Minute)
			}
			response.JSON(w, http.StatusOK, result)
			return
		}

		response.Error(w, http.StatusNotFound, "BARCODE_NOT_FOUND", fmt.Sprintf("No SKU matching barcode '%s'", code))
		return
	}

	// Fallback to In-Memory Mock Store
	h.mockMu.RLock()
	item, found := h.mockBarcodes[code]
	h.mockMu.RUnlock()

	if !found {
		response.Error(w, http.StatusNotFound, "BARCODE_NOT_FOUND", fmt.Sprintf("No SKU matching barcode '%s'", code))
		return
	}

	response.JSON(w, http.StatusOK, item)
}

func (h *Handler) loadProductByID(
	ctx context.Context,
	orgID, productID uuid.UUID,
	branchUUID, warehouseUUID *uuid.UUID,
) (*ProductDetail, error) {
	var p ProductDetail
	err := h.db.QueryRow(ctx, `
		SELECT p.id, p.organization_id, p.category_id, COALESCE(c.name, 'General'),
		       p.brand_id, COALESCE(br.name, ''), p.name, COALESCE(p.description, ''),
		       COALESCE(p.product_type, 'standard'),
		       u.code, p.is_active, p.created_at
		FROM products p
		LEFT JOIN categories c ON c.id = p.category_id
		LEFT JOIN brands br ON br.id = p.brand_id
		JOIN uoms u ON u.id = p.base_uom_id
		WHERE p.id = $1 AND p.organization_id = $2
	`, productID, orgID).Scan(
		&p.ID, &p.OrganizationID, &p.CategoryID, &p.CategoryName,
		&p.BrandID, &p.BrandName, &p.Name, &p.Description,
		&p.ProductType,
		&p.BaseUOM, &p.IsActive, &p.CreatedAt,
	)
	if err != nil {
		return nil, err
	}

	p.Variants = []VariantDetail{}
	p.UOMConversions = []PackagingUOMDetail{}
	pMap := map[uuid.UUID]*ProductDetail{p.ID: &p}
	if err := h.hydrateProductsRelations(ctx, orgID, []uuid.UUID{p.ID}, pMap, branchUUID, warehouseUUID, true); err != nil {
		return nil, err
	}
	return &p, nil
}

func (h *Handler) hydrateProductsRelations(
	ctx context.Context,
	orgID uuid.UUID,
	productIDs []uuid.UUID,
	productMap map[uuid.UUID]*ProductDetail,
	branchUUID, warehouseUUID *uuid.UUID,
	includeWarehouseBreakdown bool,
) error {
	// 1. Load Variants
	vRows, err := h.db.Query(ctx, `
		SELECT id, product_id, sku, variant_name, retail_price, wholesale_price, cost_price, min_selling_price, COALESCE(attributes, '{}'::jsonb), NOT is_active
		FROM product_variants
		WHERE organization_id = $1 AND product_id = ANY($2)
		ORDER BY is_active DESC, created_at ASC, sku ASC
	`, orgID, productIDs)
	if err != nil {
		return err
	}

	variantIDs := []uuid.UUID{}
	variantProductMap := make(map[uuid.UUID]uuid.UUID)
	variantIndexMap := make(map[uuid.UUID]int)

	for vRows.Next() {
		var v VariantDetail
		var pID uuid.UUID
		var attrRaw []byte
		if err := vRows.Scan(
			&v.ID, &pID, &v.SKU, &v.VariantName,
			&v.RetailPrice, &v.WholesalePrice, &v.CostPrice, &v.MinSellingPrice, &attrRaw, &v.Inactive,
		); err == nil {
			v.Barcodes = []string{}
			v.Attributes = make(map[string]any)
			if len(attrRaw) > 0 {
				_ = json.Unmarshal(attrRaw, &v.Attributes)
			}
			if prod, ok := productMap[pID]; ok {
				idx := len(prod.Variants)
				prod.Variants = append(prod.Variants, v)
				variantIDs = append(variantIDs, v.ID)
				variantProductMap[v.ID] = pID
				variantIndexMap[v.ID] = idx
			}
		}
	}
	vRows.Close()

	// 2. Load Barcodes per Variant
	if len(variantIDs) > 0 {
		bRows, err := h.db.Query(ctx, `
			SELECT variant_id, barcode
			FROM barcodes
			WHERE organization_id = $1 AND variant_id = ANY($2)
			ORDER BY is_primary DESC, created_at ASC
		`, orgID, variantIDs)
		if err != nil {
			return err
		}
		for bRows.Next() {
			var vID uuid.UUID
			var code string
			if err := bRows.Scan(&vID, &code); err == nil {
				if pID, ok := variantProductMap[vID]; ok {
					idx := variantIndexMap[vID]
					productMap[pID].Variants[idx].Barcodes = append(productMap[pID].Variants[idx].Barcodes, code)
				}
			}
		}
		bRows.Close()

		// 3. Load Scoped Stock + Org-wide Total Stock per Variant
		sRows, err := h.db.Query(ctx, `
			SELECT sl.variant_id,
			       COALESCE(SUM(sl.quantity_on_hand) FILTER (
			           WHERE ($3::uuid IS NULL OR w.id = $3) AND ($4::uuid IS NULL OR w.branch_id = $4)
			       ), 0.0000) AS scoped_qty,
			       COALESCE(SUM(sl.quantity_on_hand), 0.0000) AS org_qty
			FROM stock_levels sl
			JOIN warehouses w ON w.id = sl.warehouse_id
			WHERE sl.organization_id = $1 AND sl.variant_id = ANY($2)
			GROUP BY sl.variant_id
		`, orgID, variantIDs, warehouseUUID, branchUUID)
		if err != nil {
			return err
		}
		for sRows.Next() {
			var vID uuid.UUID
			var scopedQty, orgQty decimal.Decimal
			if err := sRows.Scan(&vID, &scopedQty, &orgQty); err == nil {
				if pID, ok := variantProductMap[vID]; ok {
					idx := variantIndexMap[vID]
					prod := productMap[pID]
					prod.Variants[idx].StockOnHand = scopedQty
					prod.TotalStock = prod.TotalStock.Add(scopedQty)
					prod.OrgTotalStock = prod.OrgTotalStock.Add(orgQty)
				}
			}
		}
		sRows.Close()

		if includeWarehouseBreakdown {
			wRows, err := h.db.Query(ctx, `
				SELECT w.id, w.name, w.code, w.branch_id, COALESCE(b.name, 'Unassigned'),
				       v.id, v.sku, v.variant_name,
				       sl.quantity_on_hand, sl.quantity_reserved, sl.reorder_point
				FROM stock_levels sl
				JOIN warehouses w ON w.id = sl.warehouse_id
				LEFT JOIN branches b ON b.id = w.branch_id
				JOIN product_variants v ON v.id = sl.variant_id
				WHERE sl.organization_id = $1 AND sl.variant_id = ANY($2)
				ORDER BY b.name ASC NULLS LAST, w.name ASC, v.sku ASC
			`, orgID, variantIDs)
			if err != nil {
				return err
			}
			for wRows.Next() {
				var row WarehouseStockBreakdown
				if err := wRows.Scan(
					&row.WarehouseID, &row.WarehouseName, &row.WarehouseCode, &row.BranchID, &row.BranchName,
					&row.VariantID, &row.SKU, &row.VariantName,
					&row.QuantityOnHand, &row.QuantityReserved, &row.ReorderPoint,
				); err == nil {
					row.AvailableStock = row.QuantityOnHand.Sub(row.QuantityReserved)
					if pID, ok := variantProductMap[row.VariantID]; ok {
						productMap[pID].WarehouseStock = append(productMap[pID].WarehouseStock, row)
					}
				}
			}
			wRows.Close()
		}
	}

	// 4. Load UOM Conversions
	uRows, err := h.db.Query(ctx, `
		SELECT c.id, c.product_id, c.uom_id, u.code, u.name, c.conversion_factor,
		       c.custom_retail_price, COALESCE(c.barcode, '')
		FROM product_uom_conversions c
		JOIN uoms u ON u.id = c.uom_id
		WHERE c.organization_id = $1 AND c.product_id = ANY($2)
		ORDER BY c.conversion_factor ASC
	`, orgID, productIDs)
	if err != nil {
		return err
	}
	for uRows.Next() {
		var conv PackagingUOMDetail
		var pID uuid.UUID
		if err := uRows.Scan(
			&conv.ID, &pID, &conv.UOMID, &conv.UOMCode, &conv.UOMName,
			&conv.ConversionFactor, &conv.CustomPrice, &conv.Barcode,
		); err == nil {
			if prod, ok := productMap[pID]; ok {
				prod.UOMConversions = append(prod.UOMConversions, conv)
			}
		}
	}
	uRows.Close()

	return h.hydrateTaxRates(ctx, orgID, productIDs, productMap)
}

// hydrateTaxRates sets each product's combined rate from the rates of its tax category.
// A product without a category, or whose category has no rates, keeps a nil TaxRate.
func (h *Handler) hydrateTaxRates(ctx context.Context, orgID uuid.UUID, productIDs []uuid.UUID, productMap map[uuid.UUID]*ProductDetail) error {
	rows, err := h.db.Query(ctx, `
		SELECT p.id, r.rate, r.is_compound
		FROM products p
		JOIN tax_rates r ON r.tax_category_id = p.tax_category_id AND r.organization_id = p.organization_id
		WHERE p.organization_id = $1 AND p.id = ANY($2)
		ORDER BY p.id, r.compound_priority, r.code
	`, orgID, productIDs)
	if err != nil {
		return fmt.Errorf("loading tax rates: %w", err)
	}
	defer rows.Close()

	byProduct := make(map[uuid.UUID][]tax.TaxRate)
	for rows.Next() {
		var productID uuid.UUID
		var rate tax.TaxRate
		if err := rows.Scan(&productID, &rate.Rate, &rate.IsCompound); err != nil {
			return fmt.Errorf("scanning tax rate: %w", err)
		}
		byProduct[productID] = append(byProduct[productID], rate)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("reading tax rates: %w", err)
	}
	for productID, rates := range byProduct {
		if p, ok := productMap[productID]; ok {
			effective := tax.EffectiveRate(rates)
			p.TaxRate = &effective
		}
	}
	return nil
}

func (h *Handler) seedMockData() {
	c1ID := uuid.MustParse("c1000000-0000-0000-0000-000000000001")
	c2ID := uuid.MustParse("c1000000-0000-0000-0000-000000000002")
	c3ID := uuid.MustParse("c1000000-0000-0000-0000-000000000003")
	orgID := uuid.MustParse("00000000-0000-0000-0000-000000000001")

	h.mockCategories[c1ID.String()] = &CategoryDetail{
		ID:             c1ID,
		OrganizationID: orgID,
		Name:           "Apparel",
		Code:           "CAT-APP",
		IsActive:       true,
		ProductCount:   1,
		CreatedAt:      time.Now().Add(-100 * time.Hour),
	}
	h.mockCategories[c2ID.String()] = &CategoryDetail{
		ID:             c2ID,
		OrganizationID: orgID,
		Name:           "Beverages & Pantry",
		Code:           "CAT-BEV",
		IsActive:       true,
		ProductCount:   1,
		CreatedAt:      time.Now().Add(-100 * time.Hour),
	}
	h.mockCategories[c3ID.String()] = &CategoryDetail{
		ID:             c3ID,
		OrganizationID: orgID,
		Name:           "General",
		Code:           "CAT-GEN",
		IsActive:       true,
		ProductCount:   0,
		CreatedAt:      time.Now().Add(-100 * time.Hour),
	}

	p1ID := uuid.New()
	v1ID := uuid.New()
	p1 := &ProductDetail{
		ID:            p1ID,
		OrganizationID: orgID,
		CategoryID:    &c1ID,
		Name:          "Classic Cotton Crewneck T-Shirt",
		Description:   "100% Ring-Spun Combed Cotton retail t-shirt",
		ProductType:   "standard",
		CategoryName:  "Apparel",
		BrandName:     "Invostar Basics",
		BaseUOM:       "pcs",
		IsActive:      true,
		TotalStock:    decimal.NewFromInt(140),
		OrgTotalStock: decimal.NewFromInt(140),
		CreatedAt:     time.Now().Add(-48 * time.Hour),
		Variants: []VariantDetail{
			{
				ID:             v1ID,
				SKU:            "TSHIRT-BLK-M",
				VariantName:    "Black / Medium",
				RetailPrice:    decimal.NewFromFloat(24.50),
				WholesalePrice: decimal.NewFromFloat(16.00),
				CostPrice:      decimal.NewFromFloat(9.20),
				Barcodes:       []string{"890103001245"},
				StockOnHand:    decimal.NewFromInt(140),
			},
		},
		UOMConversions: []PackagingUOMDetail{
			{
				UOMID:            uuid.New(),
				UOMCode:          "bx",
				UOMName:          "Box (12 pcs)",
				ConversionFactor: decimal.NewFromInt(12),
				Barcode:          "890103009999",
			},
		},
	}

	p2ID := uuid.New()
	v2ID := uuid.New()
	p2 := &ProductDetail{
		ID:             p2ID,
		OrganizationID: orgID,
		CategoryID:     &c2ID,
		Name:           "Organic Arabica Coffee 500g",
		Description:   "Single-origin medium roast whole bean coffee",
		ProductType:   "standard",
		CategoryName:  "Beverages & Pantry",
		BrandName:     "Artisan Roasters",
		BaseUOM:       "g",
		IsActive:      true,
		TotalStock:    decimal.NewFromInt(25000), // 25kg
		OrgTotalStock: decimal.NewFromInt(25000),
		CreatedAt:     time.Now().Add(-24 * time.Hour),
		Variants: []VariantDetail{
			{
				ID:             v2ID,
				SKU:            "COFFEE-500G",
				VariantName:    "500g Bag",
				RetailPrice:    decimal.NewFromFloat(14.99),
				WholesalePrice: decimal.NewFromFloat(10.50),
				CostPrice:      decimal.NewFromFloat(6.00),
				Barcodes:       []string{"890204005678"},
				StockOnHand:    decimal.NewFromInt(50),
			},
		},
		UOMConversions: []PackagingUOMDetail{
			{
				UOMID:            uuid.New(),
				UOMCode:          "ctn",
				UOMName:          "Carton of 20 Bags",
				ConversionFactor: decimal.NewFromInt(10000),
				Barcode:          "890204008888",
			},
		},
	}

	h.mockProducts[p1ID.String()] = p1
	h.mockProducts[p2ID.String()] = p2

	// Primary Barcode
	h.mockBarcodes["890103001245"] = &BarcodeLookupResult{
		ProductID:        p1ID,
		VariantID:        v1ID,
		ProductName:      p1.Name,
		VariantName:      "Black / Medium",
		SKU:              "TSHIRT-BLK-M",
		ScannedBarcode:   "890103001245",
		BaseUOM:          "pcs",
		TransactionUOM:   "pcs",
		ConversionFactor: decimal.NewFromInt(1),
		RetailPrice:      decimal.NewFromFloat(24.50),
		WholesalePrice:   decimal.NewFromFloat(16.00),
		CostPrice:        decimal.NewFromFloat(9.20),
		AvailableStock:   decimal.NewFromInt(140),
	}

	// Box Packaging Barcode (12 pcs)
	h.mockBarcodes["890103009999"] = &BarcodeLookupResult{
		ProductID:        p1ID,
		VariantID:        v1ID,
		ProductName:      p1.Name,
		VariantName:      "Black / Medium [Box of 12]",
		SKU:              "TSHIRT-BLK-M",
		ScannedBarcode:   "890103009999",
		BaseUOM:          "pcs",
		TransactionUOM:   "bx",
		ConversionFactor: decimal.NewFromInt(12),
		RetailPrice:      decimal.NewFromFloat(270.00),
		WholesalePrice:   decimal.NewFromFloat(180.00),
		CostPrice:        decimal.NewFromFloat(110.40),
		AvailableStock:   decimal.NewFromInt(11),
	}

	h.mockBarcodes["890204005678"] = &BarcodeLookupResult{
		ProductID:        p2ID,
		VariantID:        v2ID,
		ProductName:      p2.Name,
		VariantName:      "500g Bag",
		SKU:              "COFFEE-500G",
		ScannedBarcode:   "890204005678",
		BaseUOM:          "g",
		TransactionUOM:   "bag",
		ConversionFactor: decimal.NewFromInt(500),
		RetailPrice:      decimal.NewFromFloat(14.99),
		WholesalePrice:   decimal.NewFromFloat(10.50),
		CostPrice:        decimal.NewFromFloat(6.00),
		AvailableStock:   decimal.NewFromInt(50),
	}

	// Seed a composite product and product group
	comboID := uuid.MustParse("d1000000-0000-0000-0000-000000000001")
	comboProdID := uuid.MustParse("d2000000-0000-0000-0000-000000000002")
	comboVarID := uuid.MustParse("d3000000-0000-0000-0000-000000000003")

	comboProduct := &ProductDetail{
		ID:             comboProdID,
		OrganizationID: orgID,
		Name:           "Breakfast & Merch Bundle",
		Description:    "Classic cotton t-shirt paired with artisan roasted brew",
		ProductType:    "composite",
		CategoryName:   "Combos & Bundles",
		BaseUOM:        "pcs",
		IsActive:       true,
		TotalStock:     decimal.Zero,
		OrgTotalStock:  decimal.Zero,
		CreatedAt:      time.Now().Add(-12 * time.Hour),
		Variants: []VariantDetail{
			{
				ID:             comboVarID,
				SKU:            "COMBO-BREW-TEE",
				VariantName:    "Standard Bundle",
				RetailPrice:    decimal.NewFromFloat(34.99),
				WholesalePrice: decimal.NewFromFloat(25.00),
				CostPrice:      decimal.NewFromFloat(15.20),
				Barcodes:       []string{"890999001122"},
			},
		},
	}
	h.mockProducts[comboProdID.String()] = comboProduct

	h.mockBarcodes["890999001122"] = &BarcodeLookupResult{
		ProductID:        comboProdID,
		VariantID:        comboVarID,
		ProductName:      comboProduct.Name,
		VariantName:      "Standard Bundle",
		SKU:              "COMBO-BREW-TEE",
		ScannedBarcode:   "890999001122",
		BaseUOM:          "pcs",
		TransactionUOM:   "pcs",
		ConversionFactor: decimal.NewFromInt(1),
		RetailPrice:      decimal.NewFromFloat(34.99),
		WholesalePrice:   decimal.NewFromFloat(25.00),
		CostPrice:        decimal.NewFromFloat(15.20),
		AvailableStock:   decimal.NewFromInt(50),
	}

	h.mockGroups[comboID.String()] = &ProductGroupDetail{
		ProductGroup: ProductGroup{
			ID:                 comboID,
			OrganizationID:     orgID,
			ProductID:          comboProdID,
			ProductName:        comboProduct.Name,
			ProductSKU:         "COMBO-BREW-TEE",
			Name:               "Breakfast & Merch Bundle",
			Description:        "Classic cotton t-shirt paired with artisan roasted brew",
			GroupType:          "combo",
			PricingType:        "fixed",
			DiscountPercentage: decimal.NewFromFloat(10.00),
			AutoExplodeInPOS:   true,
			IsActive:           true,
			TotalComponents:    2,
			CalculatedCost:     decimal.NewFromFloat(15.20),
			CalculatedPrice:    decimal.NewFromFloat(39.49),
			MaxAssemblableQty:  decimal.NewFromInt(50),
			CreatedAt:          time.Now().Add(-12 * time.Hour),
			UpdatedAt:          time.Now().Add(-12 * time.Hour),
		},
		Items: []ProductGroupItem{
			{
				ID:                   uuid.New(),
				OrganizationID:       orgID,
				ProductGroupID:       comboID,
				ComponentProductID:   p1ID,
				ComponentProductName: p1.Name,
				ComponentVariantID:   v1ID,
				ComponentVariantName: "Black / Medium",
				ComponentSKU:         "TSHIRT-BLK-M",
				Quantity:             decimal.NewFromInt(1),
				UnitCostSharePct:     decimal.NewFromFloat(60.00),
				SortOrder:            0,
				ComponentCostPrice:   decimal.NewFromFloat(9.20),
				ComponentRetailPrice: decimal.NewFromFloat(24.50),
				ComponentStockOnHand: decimal.NewFromInt(140),
				CreatedAt:            time.Now().Add(-12 * time.Hour),
				UpdatedAt:            time.Now().Add(-12 * time.Hour),
			},
			{
				ID:                   uuid.New(),
				OrganizationID:       orgID,
				ProductGroupID:       comboID,
				ComponentProductID:   p2ID,
				ComponentProductName: p2.Name,
				ComponentVariantID:   v2ID,
				ComponentVariantName: "500g Bag",
				ComponentSKU:         "COFFEE-500G",
				Quantity:             decimal.NewFromInt(1),
				UnitCostSharePct:     decimal.NewFromFloat(40.00),
				SortOrder:            1,
				ComponentCostPrice:   decimal.NewFromFloat(6.00),
				ComponentRetailPrice: decimal.NewFromFloat(14.99),
				ComponentStockOnHand: decimal.NewFromInt(50),
				CreatedAt:            time.Now().Add(-12 * time.Hour),
				UpdatedAt:            time.Now().Add(-12 * time.Hour),
			},
		},
	}
}
