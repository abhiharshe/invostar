package procurement

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/invostar/invostar/internal/accounting"
	"github.com/invostar/invostar/pkg/response"
	"github.com/shopspring/decimal"
)

// AutoReorderRequest configures draft PO generation from low-stock items.
type AutoReorderRequest struct {
	VendorID    *uuid.UUID `json:"vendor_id,omitempty"`
	WarehouseID *uuid.UUID `json:"warehouse_id,omitempty"`
}

type autoReorderRow struct {
	warehouseID uuid.UUID
	variantID   uuid.UUID
	uomID       uuid.UUID
	reorderQty  decimal.Decimal
	unitCost    decimal.Decimal
}

type autoReorderPOResult struct {
	ID          uuid.UUID       `json:"id"`
	PONumber    string          `json:"po_number"`
	WarehouseID uuid.UUID       `json:"warehouse_id"`
	VendorID    uuid.UUID       `json:"vendor_id"`
	LineCount   int             `json:"line_count"`
	TotalAmount decimal.Decimal `json:"total_amount"`
	Status      string          `json:"status"`
}

// AutoReorderDraftPOs generates draft Purchase Orders grouped by warehouse for all stock_levels
// rows where quantity_on_hand <= reorder_point and reorder_quantity > 0.
func (h *Handler) AutoReorderDraftPOs(w http.ResponseWriter, r *http.Request) {
	if h.db == nil {
		response.Error(w, http.StatusNotImplemented, "NOT_AVAILABLE", "Auto-reorder requires a database")
		return
	}
	var req AutoReorderRequest
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&req)
	}

	orgID := getOrganizationID(r)
	ctx := r.Context()
	tx, err := h.db.Begin(ctx)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "TX_ERROR", "Failed to start transaction")
		return
	}
	defer tx.Rollback(ctx)

	// One run at a time per organization, so two cannot both find nothing on order.
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, "auto_reorder:"+orgID.String()); err != nil {
		slog.Error("locking auto-reorder", "error", err, "organization_id", orgID)
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to start auto-reorder")
		return
	}

	var vendorID uuid.UUID
	if req.VendorID != nil && *req.VendorID != uuid.Nil {
		err = tx.QueryRow(ctx, `
			SELECT id FROM vendors WHERE id = $1 AND organization_id = $2
		`, *req.VendorID, orgID).Scan(&vendorID)
		if err != nil {
			response.Error(w, http.StatusUnprocessableEntity, "VENDOR_NOT_FOUND", "Vendor not found in organization")
			return
		}
	} else {
		err = tx.QueryRow(ctx, `
			SELECT id FROM vendors
			WHERE organization_id = $1 AND is_active = TRUE
			ORDER BY created_at ASC LIMIT 1
		`, orgID).Scan(&vendorID)
		if err != nil {
			response.Error(w, http.StatusUnprocessableEntity, "VENDOR_NOT_FOUND", "No active vendor available for auto-reorder")
			return
		}
	}

	query := `
		SELECT s.warehouse_id, s.variant_id, p.base_uom_id, s.reorder_quantity, COALESCE(pv.cost_price, 0)
		FROM stock_levels s
		JOIN product_variants pv ON pv.id = s.variant_id AND pv.organization_id = s.organization_id
		JOIN products p ON p.id = pv.product_id AND p.organization_id = s.organization_id
		WHERE s.organization_id = $1
		  AND s.quantity_on_hand <= s.reorder_point
		  AND s.reorder_quantity > 0
		  AND NOT EXISTS (
		      SELECT 1 FROM purchase_orders po
		      JOIN purchase_order_items poi ON poi.purchase_order_id = po.id
		      WHERE po.organization_id = s.organization_id AND po.warehouse_id = s.warehouse_id
		        AND poi.variant_id = s.variant_id AND po.status IN ('draft', 'approved', 'partially_received')
		        AND poi.quantity_ordered > poi.quantity_received)
	`
	args := []any{orgID}
	if req.WarehouseID != nil && *req.WarehouseID != uuid.Nil {
		query += " AND s.warehouse_id = $2"
		args = append(args, *req.WarehouseID)
	}
	query += " ORDER BY s.warehouse_id, pv.sku"

	rows, err := tx.Query(ctx, query, args...)
	if err != nil {
		slog.Error("querying low-stock items for auto-reorder", "error", err, "organization_id", orgID)
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to query low-stock items")
		return
	}
	byWarehouse := make(map[uuid.UUID][]autoReorderRow)
	whOrder := make([]uuid.UUID, 0)
	for rows.Next() {
		var row autoReorderRow
		if err := rows.Scan(&row.warehouseID, &row.variantID, &row.uomID, &row.reorderQty, &row.unitCost); err != nil {
			rows.Close()
			slog.Error("scanning low-stock row", "error", err)
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to read low-stock items")
			return
		}
		if _, exists := byWarehouse[row.warehouseID]; !exists {
			whOrder = append(whOrder, row.warehouseID)
		}
		byWarehouse[row.warehouseID] = append(byWarehouse[row.warehouseID], row)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to read low-stock items")
		return
	}

	if len(whOrder) == 0 {
		response.JSON(w, http.StatusOK, map[string]any{
			"created":         false,
			"count":           0,
			"purchase_orders": []autoReorderPOResult{},
			"message":         "No low-stock items require reordering",
		})
		return
	}

	baseCurrency, err := accounting.BaseCurrency(ctx, tx, orgID)
	if err != nil {
		slog.Error("loading base currency for auto-reorder", "error", err, "organization_id", orgID)
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to load the organization currency")
		return
	}
	deliveryDate := time.Now().UTC().AddDate(0, 0, 7)
	year := time.Now().UTC().Year()
	results := make([]autoReorderPOResult, 0, len(whOrder))

	for _, whID := range whOrder {
		items := byWarehouse[whID]
		seq, err := accounting.NextDocumentSequenceTx(ctx, tx, orgID, "purchase_order")
		if err != nil {
			slog.Error("allocating PO sequence for auto-reorder", "error", err)
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to allocate PO number")
			return
		}
		poNumber := fmt.Sprintf("PO-%d-%04d", year, seq)
		poID := uuid.New()

		subtotal := decimal.Zero
		for _, it := range items {
			subtotal = subtotal.Add(it.reorderQty.Mul(it.unitCost).Round(2))
		}
		total := subtotal

		if _, err := tx.Exec(ctx, `
			INSERT INTO purchase_orders (
				id, organization_id, vendor_id, warehouse_id, po_number,
				expected_delivery_date, subtotal_amount, tax_amount, total_amount,
				currency_code, exchange_rate, status, created_at
			) VALUES ($1,$2,$3,$4,$5,$6,$7,0,$8,$9,1,'draft',NOW())
		`, poID, orgID, vendorID, whID, poNumber, deliveryDate, subtotal, total, baseCurrency); err != nil {
			slog.Error("inserting auto-reorder draft PO", "error", err)
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to create draft purchase order")
			return
		}

		for _, it := range items {
			lineTotal := it.reorderQty.Mul(it.unitCost).Round(2)
			if _, err := tx.Exec(ctx, `
				INSERT INTO purchase_order_items (
					id, purchase_order_id, variant_id, uom_id, uom_conversion_factor,
					quantity_ordered, quantity_received, unit_cost, line_total, created_at
				) VALUES ($1,$2,$3,$4,1,$5,0,$6,$7,NOW())
			`, uuid.New(), poID, it.variantID, it.uomID, it.reorderQty, it.unitCost, lineTotal); err != nil {
				slog.Error("inserting auto-reorder PO line", "error", err)
				response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to create draft purchase order line")
				return
			}
		}

		results = append(results, autoReorderPOResult{
			ID:          poID,
			PONumber:    poNumber,
			WarehouseID: whID,
			VendorID:    vendorID,
			LineCount:   len(items),
			TotalAmount: total,
			Status:      "draft",
		})
	}

	if err := tx.Commit(ctx); err != nil {
		response.Error(w, http.StatusInternalServerError, "COMMIT_ERROR", "Failed to commit auto-reorder purchase orders")
		return
	}

	response.JSON(w, http.StatusCreated, map[string]any{
		"created":         true,
		"count":           len(results),
		"purchase_orders": results,
	})
}
