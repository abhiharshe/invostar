package catalog

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/invostar/invostar/pkg/authctx"
	"github.com/invostar/invostar/pkg/database"
	"github.com/invostar/invostar/pkg/response"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/shopspring/decimal"
)

const maxVariantsPerRequest = 100

// NewVariantInput is one combination to add to a product, for example Colour=Red, Size=M.
type NewVariantInput struct {
	SKU            string            `json:"sku"`
	VariantName    string            `json:"variant_name"`
	Attributes     map[string]string `json:"attributes"`
	RetailPrice    decimal.Decimal   `json:"retail_price"`
	WholesalePrice decimal.Decimal   `json:"wholesale_price"`
	CostPrice      decimal.Decimal   `json:"cost_price"`
	Barcode        string            `json:"barcode"`
}

// CreateVariantsRequest adds several variants at once. ReplaceDefault also deactivates the
// option-less "Standard" variant a product starts with, unless it still holds stock.
type CreateVariantsRequest struct {
	Variants       []NewVariantInput `json:"variants"`
	ReplaceDefault bool              `json:"replace_default"`
}

// UpdateVariantRequest changes one variant; omitted fields keep their value.
type UpdateVariantRequest struct {
	SKU            *string          `json:"sku"`
	VariantName    *string          `json:"variant_name"`
	RetailPrice    *decimal.Decimal `json:"retail_price"`
	WholesalePrice *decimal.Decimal `json:"wholesale_price"`
	CostPrice      *decimal.Decimal `json:"cost_price"`
	Barcodes       *[]string        `json:"barcodes"`
	IsActive       *bool            `json:"is_active"`
}

// variantError is a client-facing failure: returning it rolls the transaction back.
type variantError struct {
	status        int
	code, message string
}

func (e *variantError) Error() string { return e.message }

var (
	errVariantProductNotFound = &variantError{http.StatusNotFound, "NOT_FOUND", "Product not found"}
	errVariantNotFound        = &variantError{http.StatusNotFound, "NOT_FOUND", "Variant not found"}
	errVariantHasStock        = &variantError{http.StatusConflict, "VARIANT_HAS_STOCK", "This variant still has stock. Move or adjust it to zero before deactivating."}
	errLastActiveVariant      = &variantError{http.StatusConflict, "LAST_VARIANT", "A product needs at least one active variant. Archive the product instead."}
)

// CreateVariants adds variants to an existing product.
func (h *Handler) CreateVariants(w http.ResponseWriter, r *http.Request) {
	var req CreateVariantsRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_JSON", "Malformed request body")
		return
	}
	if msg := normalizeNewVariants(req.Variants); msg != "" {
		response.Error(w, http.StatusBadRequest, "VALIDATION_ERROR", msg)
		return
	}

	h.changeVariants(w, r, http.StatusCreated, func(ctx context.Context, tx pgx.Tx, orgID, productID uuid.UUID) error {
		for _, v := range req.Variants {
			attrs, err := json.Marshal(v.Attributes)
			if err != nil {
				return err
			}
			if len(v.Attributes) > 0 {
				var taken bool
				if err := tx.QueryRow(ctx, `
					SELECT EXISTS (SELECT 1 FROM product_variants
					WHERE organization_id = $1 AND product_id = $2 AND attributes = $3::jsonb)
				`, orgID, productID, string(attrs)).Scan(&taken); err != nil {
					return err
				}
				if taken {
					return &variantError{http.StatusConflict, "DUPLICATE_VARIANT", "The combination " + v.VariantName + " already exists on this product"}
				}
			}

			var variantID uuid.UUID
			// clock_timestamp keeps the entered order; NOW() is the same for the whole transaction.
			if err := tx.QueryRow(ctx, `
				INSERT INTO product_variants (organization_id, product_id, sku, variant_name, attributes,
					retail_price, wholesale_price, cost_price, created_at)
				VALUES ($1, $2, $3, $4, $5::jsonb, $6, $7, $8, clock_timestamp())
				RETURNING id
			`, orgID, productID, v.SKU, v.VariantName, string(attrs), v.RetailPrice, v.WholesalePrice, v.CostPrice).Scan(&variantID); err != nil {
				if isUniqueViolation(err) {
					return &variantError{http.StatusConflict, "DUPLICATE_SKU", "SKU " + v.SKU + " is already in use"}
				}
				return err
			}
			if v.Barcode != "" {
				if err := insertVariantBarcodes(ctx, tx, orgID, variantID, []string{v.Barcode}); err != nil {
					return err
				}
			}
		}

		if req.ReplaceDefault {
			if _, err := tx.Exec(ctx, `
				UPDATE product_variants v SET is_active = FALSE, updated_at = NOW()
				WHERE v.organization_id = $1 AND v.product_id = $2
				  AND v.variant_name = 'Standard' AND v.attributes = '{}'::jsonb
				  AND NOT EXISTS (SELECT 1 FROM stock_levels s WHERE s.organization_id = $1 AND s.variant_id = v.id
				                  AND (s.quantity_on_hand <> 0 OR s.quantity_reserved <> 0))
			`, orgID, productID); err != nil {
				return err
			}
		}
		return nil
	})
}

// UpdateVariant changes a variant's SKU, name, prices, barcodes or active state.
func (h *Handler) UpdateVariant(w http.ResponseWriter, r *http.Request) {
	var req UpdateVariantRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_JSON", "Malformed request body")
		return
	}
	for _, s := range []*string{req.SKU, req.VariantName} {
		if s != nil {
			if *s = strings.TrimSpace(*s); *s == "" {
				response.Error(w, http.StatusBadRequest, "VALIDATION_ERROR", "SKU and variant name cannot be empty")
				return
			}
		}
	}
	for _, d := range []*decimal.Decimal{req.RetailPrice, req.WholesalePrice, req.CostPrice} {
		if d != nil && d.IsNegative() {
			response.Error(w, http.StatusBadRequest, "VALIDATION_ERROR", "Prices cannot be negative")
			return
		}
	}
	h.editVariant(w, r, req)
}

// DeactivateVariant takes a variant off sale. The row stays, so past documents keep it.
func (h *Handler) DeactivateVariant(w http.ResponseWriter, r *http.Request) {
	inactive := false
	h.editVariant(w, r, UpdateVariantRequest{IsActive: &inactive})
}

func (h *Handler) editVariant(w http.ResponseWriter, r *http.Request, req UpdateVariantRequest) {
	variantID, err := uuid.Parse(chi.URLParam(r, "variantId"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_ID", "Invalid variant ID")
		return
	}

	h.changeVariants(w, r, http.StatusOK, func(ctx context.Context, tx pgx.Tx, orgID, productID uuid.UUID) error {
		var active bool
		if err := tx.QueryRow(ctx, `
			SELECT is_active FROM product_variants WHERE id = $1 AND product_id = $2 AND organization_id = $3 FOR UPDATE
		`, variantID, productID, orgID).Scan(&active); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return errVariantNotFound
			}
			return err
		}

		if active && req.IsActive != nil && !*req.IsActive {
			var hasStock, hasOther bool
			if err := tx.QueryRow(ctx, `
				SELECT EXISTS (SELECT 1 FROM stock_levels WHERE organization_id = $1 AND variant_id = $2
				               AND (quantity_on_hand <> 0 OR quantity_reserved <> 0)),
				       EXISTS (SELECT 1 FROM product_variants WHERE organization_id = $1 AND product_id = $3
				               AND id <> $2 AND is_active)
			`, orgID, variantID, productID).Scan(&hasStock, &hasOther); err != nil {
				return err
			}
			if hasStock {
				return errVariantHasStock
			}
			if !hasOther {
				return errLastActiveVariant
			}
		}

		if _, err := tx.Exec(ctx, `
			UPDATE product_variants
			SET sku = COALESCE($1, sku), variant_name = COALESCE($2, variant_name),
			    retail_price = COALESCE($3, retail_price), wholesale_price = COALESCE($4, wholesale_price),
			    cost_price = COALESCE($5, cost_price), is_active = COALESCE($6, is_active), updated_at = NOW()
			WHERE id = $7 AND organization_id = $8
		`, req.SKU, req.VariantName, req.RetailPrice, req.WholesalePrice, req.CostPrice, req.IsActive, variantID, orgID); err != nil {
			if isUniqueViolation(err) {
				return &variantError{http.StatusConflict, "DUPLICATE_SKU", "That SKU is already in use"}
			}
			return err
		}

		if req.Barcodes != nil {
			if _, err := tx.Exec(ctx, `DELETE FROM barcodes WHERE organization_id = $1 AND variant_id = $2`, orgID, variantID); err != nil {
				return err
			}
			return insertVariantBarcodes(ctx, tx, orgID, variantID, *req.Barcodes)
		}
		return nil
	})
}

// changeVariants runs one variant change with the product row locked, then returns the product.
func (h *Handler) changeVariants(w http.ResponseWriter, r *http.Request, status int,
	change func(ctx context.Context, tx pgx.Tx, orgID, productID uuid.UUID) error) {
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	orgID, err := authctx.RequireOrganizationID(ctx)
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant context")
		return
	}
	productID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_ID", "Invalid product ID")
		return
	}
	if h.db == nil {
		response.Error(w, http.StatusServiceUnavailable, "NO_DATABASE", "Variants need a database")
		return
	}

	err = database.WithTransaction(ctx, h.db, func(tx pgx.Tx) error {
		var locked uuid.UUID
		if err := tx.QueryRow(ctx, `SELECT id FROM products WHERE id = $1 AND organization_id = $2 FOR UPDATE`,
			productID, orgID).Scan(&locked); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return errVariantProductNotFound
			}
			return err
		}
		return change(ctx, tx, orgID, productID)
	})
	if err != nil {
		var ve *variantError
		if errors.As(err, &ve) {
			response.Error(w, ve.status, ve.code, ve.message)
			return
		}
		slog.ErrorContext(ctx, "variant change failed", "product_id", productID, "error", err)
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Could not save the variants")
		return
	}

	// Scans are cached; drop them so a deactivated or repriced variant takes effect at once.
	if h.cache != nil {
		if err := h.cache.DeletePrefix(ctx, "barcode:"+orgID.String()+":"); err != nil {
			slog.WarnContext(ctx, "could not clear barcode cache", "error", err)
		}
	}

	product, err := h.loadProductByID(ctx, orgID, productID, nil, nil)
	if err != nil {
		slog.ErrorContext(ctx, "reload after variant change failed", "product_id", productID, "error", err)
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Saved, but the product could not be reloaded")
		return
	}
	response.JSON(w, status, product)
}

// normalizeNewVariants trims the input in place and returns a message for the first problem.
func normalizeNewVariants(variants []NewVariantInput) string {
	if len(variants) == 0 || len(variants) > maxVariantsPerRequest {
		return "Send between 1 and 100 variants"
	}
	for i := range variants {
		v := &variants[i]
		v.SKU, v.VariantName, v.Barcode = strings.TrimSpace(v.SKU), strings.TrimSpace(v.VariantName), strings.TrimSpace(v.Barcode)
		if v.SKU == "" || v.VariantName == "" {
			return "Every variant needs a SKU and a name"
		}
		if v.RetailPrice.IsNegative() || v.WholesalePrice.IsNegative() || v.CostPrice.IsNegative() {
			return "Prices cannot be negative"
		}
		if v.Attributes == nil {
			v.Attributes = map[string]string{}
		}
	}
	return ""
}

func insertVariantBarcodes(ctx context.Context, tx pgx.Tx, orgID, variantID uuid.UUID, codes []string) error {
	primary := true
	for _, code := range codes {
		if code = strings.TrimSpace(code); code == "" {
			continue
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO barcodes (organization_id, variant_id, barcode, barcode_type, is_primary)
			VALUES ($1, $2, $3, 'EAN13', $4)
		`, orgID, variantID, code, primary); err != nil {
			if isUniqueViolation(err) {
				return &variantError{http.StatusConflict, "DUPLICATE_BARCODE", "Barcode " + code + " is already in use"}
			}
			return err
		}
		primary = false
	}
	return nil
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}
