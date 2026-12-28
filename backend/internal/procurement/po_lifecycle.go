package procurement

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/invostar/invostar/pkg/authctx"
	"github.com/invostar/invostar/pkg/response"
	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"
)

// UpdatePurchaseOrder edits a draft purchase order's vendor, warehouse, delivery date, and line items.
func (h *Handler) UpdatePurchaseOrder(w http.ResponseWriter, r *http.Request) {
	if h.db == nil {
		response.Error(w, http.StatusServiceUnavailable, "NO_DATABASE", "Database connection required")
		return
	}
	poID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_ID", "Invalid PO ID format")
		return
	}

	var req CreatePORequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_JSON", "Malformed request body")
		return
	}
	if len(req.Items) == 0 {
		response.Error(w, http.StatusBadRequest, "EMPTY_ITEMS", "PO must have at least one line item")
		return
	}

	orgID := getOrganizationID(r)
	ctx := r.Context()

	tx, err := h.db.Begin(ctx)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "TX_ERROR", "Failed to start database transaction")
		return
	}
	defer tx.Rollback(ctx)

	var (
		status       string
		poNumber     string
		curVendorID  uuid.UUID
		curWareID    uuid.UUID
		createdAt    time.Time
		currency     string
		rate         decimal.Decimal
	)
	err = tx.QueryRow(ctx, `
		SELECT status, po_number, vendor_id, warehouse_id, created_at, currency_code, exchange_rate
		FROM purchase_orders
		WHERE id = $1 AND organization_id = $2
		FOR UPDATE
	`, poID, orgID).Scan(&status, &poNumber, &curVendorID, &curWareID, &createdAt, &currency, &rate)
	if errors.Is(err, pgx.ErrNoRows) {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "Purchase order not found")
		return
	}
	if err != nil {
		slog.Error("loading PO for edit", "error", err, "po_id", poID, "organization_id", orgID)
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to load purchase order")
		return
	}
	if status != "draft" {
		response.Error(w, http.StatusConflict, "PO_NOT_DRAFT", "Only draft purchase orders can be edited")
		return
	}

	if c := strings.ToUpper(strings.TrimSpace(req.CurrencyCode)); c != "" {
		if len(c) != 3 {
			response.Error(w, http.StatusBadRequest, "INVALID_CURRENCY", "currency_code must be a 3-letter ISO code")
			return
		}
		currency = c
	}
	if req.ExchangeRate.IsPositive() {
		rate = req.ExchangeRate.Round(6)
	}

	vendorID := req.VendorID
	if vendorID == uuid.Nil {
		vendorID = curVendorID
	}
	warehouseID := req.WarehouseID
	if warehouseID == uuid.Nil {
		warehouseID = curWareID
	}

	if err := checkPOParties(ctx, tx, orgID, vendorID, warehouseID); err != nil {
		writePOError(w, err, orgID)
		return
	}

	subtotal := decimal.Zero
	items := make([]PurchaseOrderItem, len(req.Items))
	for i, it := range req.Items {
		line, err := resolvePOLine(ctx, tx, orgID, poID, it)
		if err != nil {
			writePOError(w, err, orgID)
			return
		}
		line.LineTotal = line.UnitCost.Mul(line.QuantityOrdered).Round(2)
		subtotal = subtotal.Add(line.LineTotal)
		items[i] = line
	}

	tax := subtotal.Mul(decimal.NewFromFloat(0.10)).Round(2)
	total := subtotal.Add(tax).Round(2)

	var deliveryDate *time.Time
	if req.ExpectedDeliveryDays > 0 {
		d := time.Now().AddDate(0, 0, req.ExpectedDeliveryDays)
		deliveryDate = &d
	}

	if _, err := tx.Exec(ctx, `DELETE FROM purchase_order_items WHERE purchase_order_id = $1`, poID); err != nil {
		slog.Error("clearing PO items for update", "error", err, "po_id", poID)
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to update PO items")
		return
	}
	for _, it := range items {
		if _, err := tx.Exec(ctx, `
			INSERT INTO purchase_order_items (
				id, purchase_order_id, variant_id, uom_id, uom_conversion_factor,
				quantity_ordered, quantity_received, unit_cost, line_total, created_at
			) VALUES ($1, $2, $3, $4, $5, $6, 0, $7, $8, NOW())
		`, it.ID, poID, it.VariantID, it.UOMID, it.UOMConversionFactor, it.QuantityOrdered, it.UnitCost, it.LineTotal); err != nil {
			slog.Error("inserting updated PO line", "error", err, "po_id", poID)
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to save updated PO items")
			return
		}
	}

	if _, err := tx.Exec(ctx, `
		UPDATE purchase_orders
		SET vendor_id = $3, warehouse_id = $4,
		    expected_delivery_date = COALESCE($5, expected_delivery_date),
		    subtotal_amount = $6, tax_amount = $7, total_amount = $8,
		    currency_code = $9, exchange_rate = $10
		WHERE id = $1 AND organization_id = $2
	`, poID, orgID, vendorID, warehouseID, deliveryDate, subtotal, tax, total, currency, rate); err != nil {
		slog.Error("updating PO header", "error", err, "po_id", poID)
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to update purchase order")
		return
	}

	if err := tx.Commit(ctx); err != nil {
		response.Error(w, http.StatusInternalServerError, "COMMIT_ERROR", "Failed to commit purchase order update")
		return
	}

	var vendorName string
	_ = h.db.QueryRow(ctx, `SELECT name FROM vendors WHERE id = $1`, vendorID).Scan(&vendorName)

	response.JSON(w, http.StatusOK, &PurchaseOrder{
		ID:                   poID,
		OrganizationID:       orgID,
		VendorID:             vendorID,
		VendorName:           vendorName,
		WarehouseID:          warehouseID,
		PONumber:             poNumber,
		ExpectedDeliveryDate: deliveryDate,
		SubtotalAmount:       subtotal,
		TaxAmount:            tax,
		TotalAmount:          total,
		CurrencyCode:         currency,
		ExchangeRate:         rate,
		Status:               status,
		Items:                items,
		CreatedAt:            createdAt,
	})
}

// UpdatePOStatus transitions a purchase order between draft, approved, and cancelled.
func (h *Handler) UpdatePOStatus(w http.ResponseWriter, r *http.Request) {
	if h.db == nil {
		response.Error(w, http.StatusServiceUnavailable, "NO_DATABASE", "Database connection required")
		return
	}
	poID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_ID", "Invalid PO ID format")
		return
	}

	var req struct {
		Status string `json:"status"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_JSON", "Malformed request body")
		return
	}
	switch req.Status {
	case "draft", "approved", "cancelled":
	default:
		response.Error(w, http.StatusBadRequest, "INVALID_STATUS", "Status must be draft, approved, or cancelled")
		return
	}

	orgID := getOrganizationID(r)
	ctx := r.Context()

	tx, err := h.db.Begin(ctx)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "TX_ERROR", "Failed to start database transaction")
		return
	}
	defer tx.Rollback(ctx)

	var currentStatus, poNumber string
	err = tx.QueryRow(ctx, `
		SELECT status, po_number
		FROM purchase_orders
		WHERE id = $1 AND organization_id = $2
		FOR UPDATE
	`, poID, orgID).Scan(&currentStatus, &poNumber)
	if errors.Is(err, pgx.ErrNoRows) {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "Purchase order not found")
		return
	}
	if err != nil {
		slog.Error("loading PO status", "error", err, "po_id", poID, "organization_id", orgID)
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to load purchase order")
		return
	}

	allowed := (currentStatus == "draft" && (req.Status == "approved" || req.Status == "cancelled")) ||
		(currentStatus == "approved" && req.Status == "cancelled") ||
		(currentStatus == "cancelled" && req.Status == "draft")
	if !allowed {
		response.Error(w, http.StatusConflict, "INVALID_TRANSITION", "Cannot transition PO from "+currentStatus+" to "+req.Status)
		return
	}

	if req.Status == "cancelled" {
		var hasReceipts bool
		if err := tx.QueryRow(ctx, `
			SELECT EXISTS (SELECT 1 FROM goods_received_notes WHERE purchase_order_id = $1 AND organization_id = $2)
			    OR EXISTS (SELECT 1 FROM purchase_order_items WHERE purchase_order_id = $1 AND quantity_received > 0)
		`, poID, orgID).Scan(&hasReceipts); err != nil {
			slog.Error("checking PO receipts before cancel", "error", err, "po_id", poID)
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to verify PO receipts")
			return
		}
		if hasReceipts {
			response.Error(w, http.StatusConflict, "PO_HAS_RECEIPTS", "Cannot cancel a purchase order that already has goods received")
			return
		}
	}

	if _, err := tx.Exec(ctx, `UPDATE purchase_orders SET status = $3 WHERE id = $1 AND organization_id = $2`, poID, orgID, req.Status); err != nil {
		slog.Error("updating PO status", "error", err, "po_id", poID)
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to update purchase order status")
		return
	}

	var userID uuid.UUID
	if id, ok := authctx.FromContext(ctx); ok {
		userID = id.UserID
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO audit_logs (organization_id, actor_user_id, action, resource_type, resource_id, metadata)
		VALUES ($1, (SELECT id FROM users WHERE id = $2 AND organization_id = $1), 'po.status_change', 'purchase_order', $3,
		        jsonb_build_object('po_number', $4::text, 'from', $5::text, 'to', $6::text))
	`, orgID, userID, poID, poNumber, currentStatus, req.Status); err != nil {
		slog.Error("writing PO status audit log", "error", err, "po_id", poID)
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to write audit log")
		return
	}

	if err := tx.Commit(ctx); err != nil {
		response.Error(w, http.StatusInternalServerError, "COMMIT_ERROR", "Failed to commit status update")
		return
	}

	response.JSON(w, http.StatusOK, map[string]any{
		"id":     poID,
		"status": req.Status,
	})
}
