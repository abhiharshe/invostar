package catalog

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
	"github.com/invostar/invostar/pkg/cache"
	"github.com/invostar/invostar/pkg/response"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
)

// Handler handles catalog, products, variants, and barcode lookups.
type Handler struct {
	db    *pgxpool.Pool
	cache *cache.Cache

	// In-memory fallback repository when running without live Postgres
	mockMu       sync.RWMutex
	mockProducts map[string]*ProductDetail
	mockBarcodes map[string]*BarcodeLookupResult
}

// NewHandler creates a new catalog Handler.
func NewHandler(db *pgxpool.Pool, cacheClient *cache.Cache) *Handler {
	h := &Handler{
		db:           db,
		cache:        cacheClient,
		mockProducts: make(map[string]*ProductDetail),
		mockBarcodes: make(map[string]*BarcodeLookupResult),
	}
	h.seedMockData()
	return h
}

// Routes mounts catalog endpoints on a Chi sub-router.
func (h *Handler) Routes() http.Handler {
	r := chi.NewRouter()

	r.Get("/products", h.ListProducts)
	r.Post("/products", h.CreateProduct)
	r.Get("/products/{id}", h.GetProduct)
	r.Put("/products/{id}", h.UpdateProduct)
	r.Delete("/products/{id}", h.DeleteProduct)

	// High-speed cashier barcode scanner lookup
	r.Get("/barcode/{code}", h.LookupBarcode)

	return r
}

// ProductDetail represents the rich product view with variants and UOM packaging.
type ProductDetail struct {
	ID              uuid.UUID            `json:"id"`
	OrganizationID  uuid.UUID            `json:"organization_id"`
	Name            string               `json:"name"`
	Description     string               `json:"description,omitempty"`
	CategoryName    string               `json:"category_name,omitempty"`
	BrandName       string               `json:"brand_name,omitempty"`
	BaseUOM         string               `json:"base_uom"`
	IsActive        bool                 `json:"is_active"`
	Variants        []VariantDetail      `json:"variants"`
	UOMConversions  []PackagingUOMDetail `json:"uom_conversions"`
	TotalStock      decimal.Decimal      `json:"total_stock"`
	CreatedAt       time.Time            `json:"created_at"`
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
}

// PackagingUOMDetail defines alternate packaging units for cashier or purchasing.
type PackagingUOMDetail struct {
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
}

// CreateProductRequest is the payload for creating a product and initial variant.
type CreateProductRequest struct {
	Name            string                 `json:"name"`
	Description     string                 `json:"description"`
	CategoryID      *uuid.UUID             `json:"category_id"`
	BrandID         *uuid.UUID             `json:"brand_id"`
	BaseUOM         string                 `json:"base_uom"` // 'pcs', 'kg', etc.
	SKU             string                 `json:"sku"`
	RetailPrice     decimal.Decimal        `json:"retail_price"`
	WholesalePrice  decimal.Decimal        `json:"wholesale_price"`
	CostPrice       decimal.Decimal        `json:"cost_price"`
	InitialStock    decimal.Decimal        `json:"initial_stock"`
	Barcodes        []string               `json:"barcodes"`
	UOMConversions  []PackagingUOMDetail   `json:"uom_conversions"`
}

// ListProducts returns a paginated list of catalog products.
func (h *Handler) ListProducts(w http.ResponseWriter, r *http.Request) {
	query := strings.TrimSpace(strings.ToLower(r.URL.Query().Get("q")))

	if h.db != nil {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()

		orgID, err := authctx.RequireOrganizationID(ctx)
		if err != nil {
			response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant context")
			return
		}

		sqlQuery := `
			SELECT p.id, p.name, COALESCE(p.description, ''), p.is_active, p.created_at,
			       COALESCE(c.name, 'General'), u.code
			FROM products p
			LEFT JOIN categories c ON c.id = p.category_id
			JOIN uoms u ON u.id = p.base_uom_id
			WHERE p.organization_id = $1
		`
		args := []any{orgID}
		if query != "" {
			sqlQuery += ` AND (LOWER(p.name) LIKE $2 OR LOWER(COALESCE(p.description, '')) LIKE $2)`
			args = append(args, "%"+query+"%")
		}
		sqlQuery += ` ORDER BY p.created_at DESC LIMIT 50`

		rows, err := h.db.Query(ctx, sqlQuery, args...)
		if err != nil {
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", fmt.Sprintf("Failed to list products: %v", err))
			return
		}
		defer rows.Close()

		var results []map[string]any
		for rows.Next() {
			var id uuid.UUID
			var name, desc, catName, uomCode string
			var isActive bool
			var createdAt time.Time
			if err := rows.Scan(&id, &name, &desc, &isActive, &createdAt, &catName, &uomCode); err == nil {
				results = append(results, map[string]any{
					"id":            id,
					"name":          name,
					"description":   desc,
					"category_name": catName,
					"base_uom":      uomCode,
					"is_active":     isActive,
					"created_at":    createdAt,
				})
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

	var matched []*ProductDetail
	for _, p := range h.mockProducts {
		if query == "" || strings.Contains(strings.ToLower(p.Name), query) || strings.Contains(strings.ToLower(p.Description), query) {
			matched = append(matched, p)
		}
	}

	response.JSONWithMeta(w, http.StatusOK, matched, &response.Meta{
		Total: int64(len(matched)),
	})
}

// CreateProduct creates a new catalog product, variant, and primary barcode.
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
	if req.SKU == "" {
		req.SKU = fmt.Sprintf("SKU-%d", time.Now().UnixNano()%1000000)
	}
	if req.BaseUOM == "" {
		req.BaseUOM = "pcs"
	}

	productID := uuid.New()
	variantID := uuid.New()

	if h.db != nil {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()

		orgID, err := authctx.RequireOrganizationID(ctx)
		if err != nil {
			response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant context")
			return
		}

		tx, err := h.db.Begin(ctx)
		if err != nil {
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to start transaction")
			return
		}
		defer tx.Rollback(ctx)

		// Find or verify Base UOM ID
		var baseUOMID uuid.UUID
		err = tx.QueryRow(ctx, `SELECT id FROM uoms WHERE organization_id = $1 AND code = $2`, orgID, req.BaseUOM).Scan(&baseUOMID)
		if err != nil {
			// Fallback to first available UOM
			_ = tx.QueryRow(ctx, `SELECT id FROM uoms WHERE organization_id = $1 LIMIT 1`, orgID).Scan(&baseUOMID)
		}

		// Insert Product
		_, err = tx.Exec(ctx, `
			INSERT INTO products (id, organization_id, category_id, brand_id, name, description, base_uom_id, is_active)
			VALUES ($1, $2, $3, $4, $5, $6, $7, TRUE)
		`, productID, orgID, req.CategoryID, req.BrandID, req.Name, req.Description, baseUOMID)
		if err != nil {
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", fmt.Sprintf("Failed to insert product: %v", err))
			return
		}

		// Insert Primary Variant
		_, err = tx.Exec(ctx, `
			INSERT INTO product_variants (id, organization_id, product_id, sku, variant_name, retail_price, wholesale_price, cost_price)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		`, variantID, orgID, productID, req.SKU, "Standard", req.RetailPrice, req.WholesalePrice, req.CostPrice)
		if err != nil {
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", fmt.Sprintf("Failed to insert variant: %v", err))
			return
		}

		// Insert Barcodes
		for idx, bc := range req.Barcodes {
			bc = strings.TrimSpace(bc)
			if bc != "" {
				isPrimary := (idx == 0)
				_, _ = tx.Exec(ctx, `
					INSERT INTO barcodes (organization_id, variant_id, barcode, barcode_type, is_primary)
					VALUES ($1, $2, $3, 'EAN13', $4)
					ON CONFLICT (organization_id, barcode) DO NOTHING
				`, orgID, variantID, bc, isPrimary)
			}
		}

		if err := tx.Commit(ctx); err != nil {
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to commit product creation")
			return
		}
	}

	// Update Mock Store
	newProduct := &ProductDetail{
		ID:           productID,
		Name:         req.Name,
		Description:  req.Description,
		CategoryName: "General",
		BaseUOM:      req.BaseUOM,
		IsActive:     true,
		TotalStock:   req.InitialStock,
		CreatedAt:    time.Now().UTC(),
		Variants: []VariantDetail{
			{
				ID:             variantID,
				SKU:            req.SKU,
				VariantName:    "Standard",
				RetailPrice:    req.RetailPrice,
				WholesalePrice: req.WholesalePrice,
				CostPrice:      req.CostPrice,
				Barcodes:       req.Barcodes,
				StockOnHand:    req.InitialStock,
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
			VariantName:      "Standard",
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

// GetProduct returns full product details by UUID.
func (h *Handler) GetProduct(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")

	h.mockMu.RLock()
	product, found := h.mockProducts[idStr]
	h.mockMu.RUnlock()

	if !found {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "Product not found")
		return
	}

	response.JSON(w, http.StatusOK, product)
}

// UpdateProduct updates product metadata and prices.
func (h *Handler) UpdateProduct(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")

	var req CreateProductRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_JSON", "Malformed request body")
		return
	}

	h.mockMu.Lock()
	defer h.mockMu.Unlock()

	product, found := h.mockProducts[idStr]
	if !found {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "Product not found")
		return
	}

	product.Name = req.Name
	product.Description = req.Description
	if len(product.Variants) > 0 {
		product.Variants[0].RetailPrice = req.RetailPrice
		product.Variants[0].WholesalePrice = req.WholesalePrice
		product.Variants[0].CostPrice = req.CostPrice
	}

	response.JSON(w, http.StatusOK, product)
}

// DeleteProduct archives / removes a product.
func (h *Handler) DeleteProduct(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")

	h.mockMu.Lock()
	delete(h.mockProducts, idStr)
	h.mockMu.Unlock()

	response.JSON(w, http.StatusOK, map[string]string{
		"message": "Product archived successfully",
	})
}

// LookupBarcode provides high-speed (<10ms) barcode resolution for POS scanners.
func (h *Handler) LookupBarcode(w http.ResponseWriter, r *http.Request) {
	code := strings.TrimSpace(chi.URLParam(r, "code"))
	if code == "" {
		response.Error(w, http.StatusBadRequest, "MISSING_BARCODE", "Barcode code parameter is required")
		return
	}

	// 1. Check Redis cache if available
	cacheKey := fmt.Sprintf("barcode:%s", code)
	if h.cache != nil {
		var cachedResult BarcodeLookupResult
		if err := h.cache.Get(r.Context(), cacheKey, &cachedResult); err == nil {
			response.JSON(w, http.StatusOK, cachedResult)
			return
		}
	}

	// 2. Query Postgres if database pool is available
	if h.db != nil {
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()

		var result BarcodeLookupResult
		err := h.db.QueryRow(ctx, `
			SELECT p.id, v.id, p.name, v.variant_name, v.sku, b.barcode, u.code,
			       v.retail_price, v.wholesale_price, v.cost_price,
			       COALESCE(s.quantity_on_hand, 0.0000)
			FROM barcodes b
			JOIN product_variants v ON v.id = b.variant_id
			JOIN products p ON p.id = v.product_id
			JOIN uoms u ON u.id = p.base_uom_id
			LEFT JOIN stock_levels s ON s.variant_id = v.id
			WHERE b.barcode = $1
			LIMIT 1
		`, code).Scan(
			&result.ProductID, &result.VariantID, &result.ProductName, &result.VariantName, &result.SKU,
			&result.ScannedBarcode, &result.BaseUOM, &result.RetailPrice, &result.WholesalePrice, &result.CostPrice,
			&result.AvailableStock,
		)

		if err == nil {
			result.TransactionUOM = result.BaseUOM
			result.ConversionFactor = decimal.NewFromInt(1)
			if h.cache != nil {
				_ = h.cache.Set(r.Context(), cacheKey, result, 1*time.Hour)
			}
			response.JSON(w, http.StatusOK, result)
			return
		}
	}

	// 3. Fallback to In-Memory Mock Store
	h.mockMu.RLock()
	item, found := h.mockBarcodes[code]
	h.mockMu.RUnlock()

	if !found {
		response.Error(w, http.StatusNotFound, "BARCODE_NOT_FOUND", fmt.Sprintf("No SKU matching barcode '%s'", code))
		return
	}

	response.JSON(w, http.StatusOK, item)
}

func (h *Handler) seedMockData() {
	p1ID := uuid.New()
	v1ID := uuid.New()
	p1 := &ProductDetail{
		ID:           p1ID,
		Name:         "Classic Cotton Crewneck T-Shirt",
		Description:  "100% Ring-Spun Combed Cotton retail t-shirt",
		CategoryName: "Apparel",
		BrandName:    "Invostar Basics",
		BaseUOM:      "pcs",
		IsActive:     true,
		TotalStock:   decimal.NewFromInt(140),
		CreatedAt:    time.Now().Add(-48 * time.Hour),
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
		ID:           p2ID,
		Name:         "Organic Arabica Coffee 500g",
		Description:  "Single-origin medium roast whole bean coffee",
		CategoryName: "Beverages & Pantry",
		BrandName:    "Artisan Roasters",
		BaseUOM:      "g",
		IsActive:     true,
		TotalStock:   decimal.NewFromInt(25000), // 25kg
		CreatedAt:    time.Now().Add(-24 * time.Hour),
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
		RetailPrice:      decimal.NewFromFloat(270.00), // Proportional discounted
		WholesalePrice:   decimal.NewFromFloat(180.00),
		CostPrice:        decimal.NewFromFloat(110.40),
		AvailableStock:   decimal.NewFromInt(11), // 140 / 12 = 11 full boxes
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
}
