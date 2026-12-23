package inventory

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/invostar/invostar/internal/accounting"
	"github.com/invostar/invostar/pkg/authctx"
	"github.com/invostar/invostar/pkg/database"
	"github.com/invostar/invostar/pkg/rbac"
	"github.com/invostar/invostar/pkg/response"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
)

var (
	ErrInsufficientStock = errors.New("insufficient available stock on hand")
	ErrTransferNotFound  = errors.New("stock transfer not found")
	ErrTransferNotDraft  = errors.New("only draft transfers can be dispatched")
	ErrTransferNotSent   = errors.New("only dispatched transfers can be received")
	ErrInvalidWarehouse  = errors.New("warehouse not found or inactive in organization")
	ErrInvalidVariant    = errors.New("product variant SKU not found in organization")
	ErrInvalidQuantity   = errors.New("quantity must be greater than zero")
)

// Handler manages multi-warehouse stock balances, ledger audit, and transfers.
type Handler struct {
	db             *pgxpool.Pool
	authMiddleware func(http.Handler) http.Handler

	// In-memory mock storage for standalone execution
	mockMu          sync.RWMutex
	mockStock       map[string]*StockLevelRecord
	mockLedger      []*StockLedgerRecord
	mockTransfers   map[string]*StockTransferRecord
	mockAdjustments []*StockAdjustmentRecord
}

// NewHandler creates a new inventory Handler.
func NewHandler(db *pgxpool.Pool, authMiddleware ...func(http.Handler) http.Handler) *Handler {
	var mw func(http.Handler) http.Handler
	if len(authMiddleware) > 0 {
		mw = authMiddleware[0]
	}
	h := &Handler{
		db:             db,
		authMiddleware: mw,
		mockStock:      make(map[string]*StockLevelRecord),
		mockTransfers:  make(map[string]*StockTransferRecord),
	}
	h.seedMockInventory()
	return h
}

// Routes mounts inventory routes on Chi.
func (h *Handler) Routes() http.Handler {
	r := chi.NewRouter()

	if h.authMiddleware != nil {
		r.Use(h.authMiddleware)
	}

	r.Use(authctx.RequireOrganization)

	need := rbac.RequirePermission

	// Read routes
	r.With(need(rbac.InventoryStockView)).Get("/stock-matrix", h.GetStockMatrix)
	r.With(need(rbac.InventoryStockView)).Get("/batches", h.ListBatches)
	r.With(need(rbac.InventoryLedgerView)).Get("/ledger", h.GetLedger)
	r.With(rbac.RequireAnyPermission(rbac.InventoryStockView, rbac.InventoryTransferCreate, rbac.InventoryTransferApprove, rbac.InventoryTransferReceive)).Get("/transfers", h.ListTransfers)

	// Mutating routes
	r.With(need(rbac.InventoryAdjustCreate)).Post("/adjustments", h.CreateAdjustment)
	r.With(need(rbac.InventoryStocktakeManage)).Get("/stocktakes", h.ListStocktakes)
	r.With(need(rbac.InventoryStocktakeManage)).Get("/stocktakes/{id}", h.GetStocktake)
	r.With(need(rbac.InventoryStocktakeManage)).Post("/stocktakes", h.CreateStocktake)
	r.With(need(rbac.InventoryStocktakeManage)).Put("/stocktakes/{id}/counts", h.SaveStocktakeCounts)
	r.With(need(rbac.InventoryStocktakeManage)).Post("/stocktakes/{id}/submit", h.SubmitStocktake)
	r.With(need(rbac.InventoryStocktakeManage)).Post("/stocktakes/{id}/approve", h.ApproveStocktake)
	r.With(need(rbac.InventoryStocktakeManage)).Post("/stocktakes/{id}/cancel", h.CancelStocktake)
	r.With(need(rbac.InventoryTransferCreate)).Post("/transfers", h.CreateTransfer)
	r.With(need(rbac.InventoryTransferApprove)).Post("/transfers/{id}/dispatch", h.DispatchTransfer)
	r.With(need(rbac.InventoryTransferReceive)).Post("/transfers/{id}/receive", h.ReceiveTransfer)

	return r
}

// StockLevelRecord represents real-time stock balance in a warehouse.
type StockLevelRecord struct {
	WarehouseID      uuid.UUID       `json:"warehouse_id"`
	WarehouseName    string          `json:"warehouse_name"`
	WarehouseCode    string          `json:"warehouse_code,omitempty"`
	BranchID         *uuid.UUID      `json:"branch_id,omitempty"`
	BranchName       string          `json:"branch_name,omitempty"`
	VariantID        uuid.UUID       `json:"variant_id"`
	ProductID        uuid.UUID       `json:"product_id,omitempty"`
	SKU              string          `json:"sku"`
	ProductName      string          `json:"product_name"`
	VariantName      string          `json:"variant_name"`
	BaseUOM          string          `json:"base_uom"`
	CostPrice        decimal.Decimal `json:"cost_price"`
	QuantityOnHand   decimal.Decimal `json:"quantity_on_hand"`
	QuantityReserved decimal.Decimal `json:"quantity_reserved"`
	AvailableStock   decimal.Decimal `json:"available_stock"`
	ReorderPoint     decimal.Decimal `json:"reorder_point"`
	ReorderQuantity  decimal.Decimal `json:"reorder_quantity"`
	IsLowStock       bool            `json:"is_low_stock"`
}

// StockLedgerRecord represents an immutable audit entry for every inventory movement.
type StockLedgerRecord struct {
	ID             uuid.UUID       `json:"id"`
	WarehouseID    uuid.UUID       `json:"warehouse_id"`
	WarehouseName  string          `json:"warehouse_name"`
	WarehouseCode  string          `json:"warehouse_code,omitempty"`
	BranchID       *uuid.UUID      `json:"branch_id,omitempty"`
	BranchName     string          `json:"branch_name,omitempty"`
	VariantID      uuid.UUID       `json:"variant_id"`
	SKU            string          `json:"sku"`
	ProductName    string          `json:"product_name,omitempty"`
	VariantName    string          `json:"variant_name,omitempty"`
	BaseUOM        string          `json:"base_uom,omitempty"`
	QuantityChange decimal.Decimal `json:"quantity_change"`
	BalanceAfter   decimal.Decimal `json:"balance_after"`
	UnitCost       decimal.Decimal `json:"unit_cost"`
	ReferenceType  string          `json:"reference_type"` // 'pos_sale', 'invoice', 'purchase_grn', 'transfer_out', 'transfer_in', 'adjustment'
	ReferenceID    uuid.UUID       `json:"reference_id"`
	CreatedAt      time.Time       `json:"created_at"`
}

// StockTransferRecord represents an inter-warehouse transfer order.
type StockTransferRecord struct {
	ID                       uuid.UUID            `json:"id"`
	TransferNumber           string               `json:"transfer_number"`
	SourceWarehouseID        uuid.UUID            `json:"source_warehouse_id"`
	SourceWarehouseName      string               `json:"source_warehouse_name"`
	SourceWarehouseCode      string               `json:"source_warehouse_code,omitempty"`
	SourceBranchID           *uuid.UUID           `json:"source_branch_id,omitempty"`
	DestinationWarehouseID   uuid.UUID            `json:"destination_warehouse_id"`
	DestinationWarehouseName string               `json:"destination_warehouse_name"`
	DestinationWarehouseCode string               `json:"destination_warehouse_code,omitempty"`
	DestinationBranchID      *uuid.UUID           `json:"destination_branch_id,omitempty"`
	Status                   string               `json:"status"` // 'draft', 'dispatched', 'received', 'discrepancy', 'cancelled'
	Notes                    string               `json:"notes,omitempty"`
	Items                    []TransferItemDetail `json:"items"`
	CreatedAt                time.Time            `json:"created_at"`
	DispatchedAt             *time.Time           `json:"dispatched_at,omitempty"`
	ReceivedAt               *time.Time           `json:"received_at,omitempty"`
}

// TransferItemDetail is an item row on a transfer order.
type TransferItemDetail struct {
	VariantID           uuid.UUID       `json:"variant_id"`
	SKU                 string          `json:"sku"`
	ProductName         string          `json:"product_name,omitempty"`
	VariantName         string          `json:"variant_name"`
	QuantityDispatched  decimal.Decimal `json:"quantity_dispatched"`
	QuantityReceived    decimal.Decimal `json:"quantity_received"`
	UOMCode             string          `json:"uom_code"`
	UOMConversionFactor decimal.Decimal `json:"uom_conversion_factor,omitempty"`
}

// StockAdjustmentRecord represents a physical adjustment entry.
type StockAdjustmentRecord struct {
	ID               uuid.UUID       `json:"id"`
	AdjustmentNumber string          `json:"adjustment_number"`
	WarehouseID      uuid.UUID       `json:"warehouse_id"`
	ReasonCode       string          `json:"reason_code"` // 'damaged', 'expired', 'theft', 'shrinkage', 'count_variance', 'surplus'
	VariantID        uuid.UUID       `json:"variant_id"`
	QuantityAdjusted decimal.Decimal `json:"quantity_adjusted"`
	BalanceAfter     decimal.Decimal `json:"balance_after,omitempty"`
	Notes            string          `json:"notes,omitempty"`
	CreatedAt        time.Time       `json:"created_at"`
}

// CreateAdjustmentRequest defines payload to adjust stock.
type CreateAdjustmentRequest struct {
	WarehouseID      uuid.UUID       `json:"warehouse_id"`
	VariantID        uuid.UUID       `json:"variant_id"`
	QuantityAdjusted decimal.Decimal `json:"quantity_adjusted"` // Positive (surplus) or Negative (shrinkage/damage)
	ReasonCode       string          `json:"reason_code"`
	Notes            string          `json:"notes"`
}

// CreateTransferRequest defines payload to create an inter-warehouse transfer.
type CreateTransferRequest struct {
	SourceWarehouseID      uuid.UUID            `json:"source_warehouse_id"`
	DestinationWarehouseID uuid.UUID            `json:"destination_warehouse_id"`
	Notes                  string               `json:"notes"`
	Items                  []TransferItemDetail `json:"items"`
}

// ReceiveTransferItemInput defines optional per-line received count overrides.
type ReceiveTransferItemInput struct {
	VariantID        uuid.UUID       `json:"variant_id"`
	QuantityReceived decimal.Decimal `json:"quantity_received"`
}

// ReceiveTransferRequest defines optional payload when receiving an in-transit transfer.
type ReceiveTransferRequest struct {
	Items []ReceiveTransferItemInput `json:"items,omitempty"`
	Notes string                     `json:"notes,omitempty"`
}

// GetStockMatrix returns real-time multi-warehouse stock balances.
func (h *Handler) GetStockMatrix(w http.ResponseWriter, r *http.Request) {
	warehouseParam := strings.TrimSpace(r.URL.Query().Get("warehouse_id"))
	branchParam := strings.TrimSpace(r.URL.Query().Get("branch_id"))
	queryParam := strings.TrimSpace(strings.ToLower(r.URL.Query().Get("q")))
	lowStockParam := strings.TrimSpace(strings.ToLower(r.URL.Query().Get("low_stock")))
	onlyLowStock := lowStockParam == "true" || lowStockParam == "1"

	var warehouseUUID, branchUUID *uuid.UUID
	if warehouseParam != "" {
		if parsed, err := uuid.Parse(warehouseParam); err == nil && parsed != uuid.Nil {
			warehouseUUID = &parsed
		}
	}
	if branchParam != "" {
		if parsed, err := uuid.Parse(branchParam); err == nil && parsed != uuid.Nil {
			branchUUID = &parsed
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

		where := []string{"s.organization_id = $1", "p.is_active = TRUE"}
		args := []any{orgID}
		argIdx := 2

		if warehouseUUID != nil {
			where = append(where, fmt.Sprintf("w.id = $%d", argIdx))
			args = append(args, *warehouseUUID)
			argIdx++
		}
		if branchUUID != nil {
			where = append(where, fmt.Sprintf("w.branch_id = $%d", argIdx))
			args = append(args, *branchUUID)
			argIdx++
		}
		if queryParam != "" {
			where = append(where, fmt.Sprintf(`(
				LOWER(v.sku) LIKE $%d
				OR LOWER(p.name) LIKE $%d
				OR LOWER(v.variant_name) LIKE $%d
				OR LOWER(w.name) LIKE $%d
				OR LOWER(w.code) LIKE $%d
			)`, argIdx, argIdx, argIdx, argIdx, argIdx))
			args = append(args, "%"+queryParam+"%")
			argIdx++
		}
		if onlyLowStock {
			where = append(where, "s.quantity_on_hand <= s.reorder_point")
		}

		sqlQuery := fmt.Sprintf(`
			SELECT w.id, w.name, w.code, w.branch_id, COALESCE(b.name, 'Unassigned'),
			       v.id, p.id, v.sku, p.name, v.variant_name, u.code, v.cost_price,
			       s.quantity_on_hand, s.quantity_reserved, s.reorder_point, s.reorder_quantity
			FROM stock_levels s
			JOIN warehouses w ON w.id = s.warehouse_id AND w.organization_id = s.organization_id
			LEFT JOIN branches b ON b.id = w.branch_id
			JOIN product_variants v ON v.id = s.variant_id AND v.organization_id = s.organization_id
			JOIN products p ON p.id = v.product_id AND p.organization_id = s.organization_id
			JOIN uoms u ON u.id = p.base_uom_id
			WHERE %s
			ORDER BY b.name ASC NULLS LAST, w.name ASC, p.name ASC, v.sku ASC
		`, strings.Join(where, " AND "))

		rows, err := h.db.Query(ctx, sqlQuery, args...)
		if err != nil {
			slog.Error("querying stock matrix", "error", err)
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to query stock matrix")
			return
		}
		defer rows.Close()

		results := []StockLevelRecord{}
		for rows.Next() {
			var rec StockLevelRecord
			if err := rows.Scan(
				&rec.WarehouseID, &rec.WarehouseName, &rec.WarehouseCode, &rec.BranchID, &rec.BranchName,
				&rec.VariantID, &rec.ProductID, &rec.SKU, &rec.ProductName, &rec.VariantName, &rec.BaseUOM, &rec.CostPrice,
				&rec.QuantityOnHand, &rec.QuantityReserved, &rec.ReorderPoint, &rec.ReorderQuantity,
			); err == nil {
				rec.AvailableStock = rec.QuantityOnHand.Sub(rec.QuantityReserved)
				rec.IsLowStock = rec.QuantityOnHand.LessThanOrEqual(rec.ReorderPoint)
				results = append(results, rec)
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

	list := []StockLevelRecord{}
	for _, rec := range h.mockStock {
		item := *rec
		item.AvailableStock = item.QuantityOnHand.Sub(item.QuantityReserved)
		item.IsLowStock = item.QuantityOnHand.LessThanOrEqual(item.ReorderPoint)

		if warehouseUUID != nil && item.WarehouseID != *warehouseUUID {
			continue
		}
		if branchUUID != nil && (item.BranchID == nil || *item.BranchID != *branchUUID) {
			continue
		}
		if onlyLowStock && !item.IsLowStock {
			continue
		}
		if queryParam != "" {
			if !strings.Contains(strings.ToLower(item.SKU), queryParam) &&
				!strings.Contains(strings.ToLower(item.ProductName), queryParam) &&
				!strings.Contains(strings.ToLower(item.VariantName), queryParam) &&
				!strings.Contains(strings.ToLower(item.WarehouseName), queryParam) {
				continue
			}
		}
		list = append(list, item)
	}

	sort.Slice(list, func(i, j int) bool {
		if list[i].WarehouseName == list[j].WarehouseName {
			return list[i].SKU < list[j].SKU
		}
		return list[i].WarehouseName < list[j].WarehouseName
	})

	response.JSONWithMeta(w, http.StatusOK, list, &response.Meta{
		Total: int64(len(list)),
	})
}

// GetLedger returns append-only stock movement logs.
func (h *Handler) GetLedger(w http.ResponseWriter, r *http.Request) {
	warehouseParam := strings.TrimSpace(r.URL.Query().Get("warehouse_id"))
	branchParam := strings.TrimSpace(r.URL.Query().Get("branch_id"))
	variantParam := strings.TrimSpace(r.URL.Query().Get("variant_id"))
	refTypeParam := strings.TrimSpace(strings.ToLower(r.URL.Query().Get("reference_type")))
	queryParam := strings.TrimSpace(strings.ToLower(r.URL.Query().Get("q")))

	limit := 100
	if rawLimit := strings.TrimSpace(r.URL.Query().Get("limit")); rawLimit != "" {
		if parsed, err := strconv.Atoi(rawLimit); err == nil && parsed > 0 {
			if parsed > 500 {
				parsed = 500
			}
			limit = parsed
		}
	}

	var warehouseUUID, branchUUID, variantUUID *uuid.UUID
	if warehouseParam != "" {
		if parsed, err := uuid.Parse(warehouseParam); err == nil && parsed != uuid.Nil {
			warehouseUUID = &parsed
		}
	}
	if branchParam != "" {
		if parsed, err := uuid.Parse(branchParam); err == nil && parsed != uuid.Nil {
			branchUUID = &parsed
		}
	}
	if variantParam != "" {
		if parsed, err := uuid.Parse(variantParam); err == nil && parsed != uuid.Nil {
			variantUUID = &parsed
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

		where := []string{"l.organization_id = $1"}
		args := []any{orgID}
		argIdx := 2

		if warehouseUUID != nil {
			where = append(where, fmt.Sprintf("l.warehouse_id = $%d", argIdx))
			args = append(args, *warehouseUUID)
			argIdx++
		}
		if branchUUID != nil {
			where = append(where, fmt.Sprintf("w.branch_id = $%d", argIdx))
			args = append(args, *branchUUID)
			argIdx++
		}
		if variantUUID != nil {
			where = append(where, fmt.Sprintf("l.variant_id = $%d", argIdx))
			args = append(args, *variantUUID)
			argIdx++
		}
		if refTypeParam != "" && refTypeParam != "all" {
			where = append(where, fmt.Sprintf("LOWER(l.reference_type) = $%d", argIdx))
			args = append(args, refTypeParam)
			argIdx++
		}
		if queryParam != "" {
			where = append(where, fmt.Sprintf(`(
				LOWER(v.sku) LIKE $%d
				OR LOWER(p.name) LIKE $%d
				OR LOWER(v.variant_name) LIKE $%d
				OR LOWER(w.name) LIKE $%d
				OR LOWER(l.reference_type) LIKE $%d
			)`, argIdx, argIdx, argIdx, argIdx, argIdx))
			args = append(args, "%"+queryParam+"%")
			argIdx++
		}

		args = append(args, limit)
		sqlQuery := fmt.Sprintf(`
			SELECT l.id, l.warehouse_id, w.name, w.code, w.branch_id, COALESCE(b.name, 'Unassigned'),
			       l.variant_id, v.sku, p.name, v.variant_name, u.code,
			       l.quantity_change, l.balance_after, l.unit_cost, l.reference_type, l.reference_id, l.created_at
			FROM stock_ledger_entries l
			JOIN warehouses w ON w.id = l.warehouse_id AND w.organization_id = l.organization_id
			LEFT JOIN branches b ON b.id = w.branch_id
			JOIN product_variants v ON v.id = l.variant_id AND v.organization_id = l.organization_id
			JOIN products p ON p.id = v.product_id AND p.organization_id = l.organization_id
			JOIN uoms u ON u.id = p.base_uom_id
			WHERE %s
			ORDER BY l.created_at DESC
			LIMIT $%d
		`, strings.Join(where, " AND "), argIdx)

		rows, err := h.db.Query(ctx, sqlQuery, args...)
		if err != nil {
			slog.Error("querying stock ledger", "error", err)
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to query stock ledger")
			return
		}
		defer rows.Close()

		results := []StockLedgerRecord{}
		for rows.Next() {
			var entry StockLedgerRecord
			if err := rows.Scan(
				&entry.ID, &entry.WarehouseID, &entry.WarehouseName, &entry.WarehouseCode, &entry.BranchID, &entry.BranchName,
				&entry.VariantID, &entry.SKU, &entry.ProductName, &entry.VariantName, &entry.BaseUOM,
				&entry.QuantityChange, &entry.BalanceAfter, &entry.UnitCost, &entry.ReferenceType, &entry.ReferenceID, &entry.CreatedAt,
			); err == nil {
				results = append(results, entry)
			}
		}

		response.JSONWithMeta(w, http.StatusOK, results, &response.Meta{
			Total: int64(len(results)),
		})
		return
	}

	h.mockMu.RLock()
	defer h.mockMu.RUnlock()

	results := []*StockLedgerRecord{}
	for _, rec := range h.mockLedger {
		if warehouseUUID != nil && rec.WarehouseID != *warehouseUUID {
			continue
		}
		if branchUUID != nil && (rec.BranchID == nil || *rec.BranchID != *branchUUID) {
			continue
		}
		if variantUUID != nil && rec.VariantID != *variantUUID {
			continue
		}
		if refTypeParam != "" && refTypeParam != "all" && !strings.EqualFold(rec.ReferenceType, refTypeParam) {
			continue
		}
		if queryParam != "" {
			if !strings.Contains(strings.ToLower(rec.SKU), queryParam) &&
				!strings.Contains(strings.ToLower(rec.ProductName), queryParam) &&
				!strings.Contains(strings.ToLower(rec.WarehouseName), queryParam) &&
				!strings.Contains(strings.ToLower(rec.ReferenceType), queryParam) {
				continue
			}
		}
		results = append(results, rec)
	}

	sort.Slice(results, func(i, j int) bool {
		return results[i].CreatedAt.After(results[j].CreatedAt)
	})
	if len(results) > limit {
		results = results[:limit]
	}

	response.JSONWithMeta(w, http.StatusOK, results, &response.Meta{
		Total: int64(len(results)),
	})
}

// CreateAdjustment handles physical count adjustments with row locking and audit logging.
func (h *Handler) CreateAdjustment(w http.ResponseWriter, r *http.Request) {
	var req CreateAdjustmentRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_JSON", "Malformed request body")
		return
	}

	if req.WarehouseID == uuid.Nil || req.VariantID == uuid.Nil {
		response.Error(w, http.StatusBadRequest, "VALIDATION_ERROR", "WarehouseID and VariantID are required")
		return
	}
	if req.QuantityAdjusted.IsZero() {
		response.Error(w, http.StatusBadRequest, "VALIDATION_ERROR", "Quantity adjusted cannot be zero")
		return
	}
	req.ReasonCode = strings.TrimSpace(req.ReasonCode)
	if req.ReasonCode == "" {
		req.ReasonCode = "count_variance"
	}

	adjID := uuid.New()
	adjNumber := fmt.Sprintf("ADJ-%d", time.Now().UnixNano()%1000000)

	// Live Postgres Transaction with SELECT FOR UPDATE
	if h.db != nil {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()

		id, hasAuth := authctx.FromContext(ctx)
		if !hasAuth || id.OrganizationID == uuid.Nil {
			response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant context")
			return
		}
		orgID := id.OrganizationID

		var finalBalance decimal.Decimal
		err := database.WithTransaction(ctx, h.db, func(tx pgx.Tx) error {
			if blocked, err := warehouseHasOpenStocktake(ctx, tx, orgID, req.WarehouseID); err != nil {
				return err
			} else if blocked {
				return ErrStocktakeInProgress
			}
			bal, err := applyAdjustmentTx(ctx, tx, orgID, id.UserID, adjustmentInput{
				AdjID: adjID, AdjNumber: adjNumber, WarehouseID: req.WarehouseID, VariantID: req.VariantID,
				Quantity: req.QuantityAdjusted, ReasonCode: req.ReasonCode, Notes: req.Notes,
			})
			if err != nil {
				return err
			}
			finalBalance = bal
			return nil
		})

		if err != nil {
			switch {
			case errors.Is(err, ErrInsufficientStock):
				response.Error(w, http.StatusConflict, "INSUFFICIENT_STOCK", err.Error())
			case errors.Is(err, ErrStocktakeInProgress):
				response.Error(w, http.StatusConflict, "STOCKTAKE_IN_PROGRESS", err.Error())
			case errors.Is(err, ErrInvalidWarehouse):
				response.Error(w, http.StatusNotFound, "WAREHOUSE_NOT_FOUND", err.Error())
			case errors.Is(err, ErrInvalidVariant):
				response.Error(w, http.StatusNotFound, "VARIANT_NOT_FOUND", err.Error())
			default:
				slog.Error("adjusting stock", "error", err)
				response.Error(w, http.StatusInternalServerError, "ADJUSTMENT_FAILED", "Failed to adjust stock")
			}
			return
		}

		response.JSON(w, http.StatusCreated, &StockAdjustmentRecord{
			ID:               adjID,
			AdjustmentNumber: adjNumber,
			WarehouseID:      req.WarehouseID,
			ReasonCode:       req.ReasonCode,
			VariantID:        req.VariantID,
			QuantityAdjusted: req.QuantityAdjusted,
			BalanceAfter:     finalBalance,
			Notes:            req.Notes,
			CreatedAt:        time.Now().UTC(),
		})
		return
	}

	// Update Mock Storage
	h.mockMu.Lock()
	defer h.mockMu.Unlock()

	stockKey := fmt.Sprintf("%s:%s", req.WarehouseID, req.VariantID)
	rec, found := h.mockStock[stockKey]
	var currentStock decimal.Decimal
	whName := "Main Central Warehouse"
	whCode := "WH-MAIN01"
	var branchID *uuid.UUID
	branchName := ""
	sku := "SKU-ITEM"
	productName := "Stock Item"
	variantName := "Standard"
	baseUOM := "pcs"
	unitCost := decimal.Zero

	if found {
		currentStock = rec.QuantityOnHand
		whName = rec.WarehouseName
		whCode = rec.WarehouseCode
		branchID = rec.BranchID
		branchName = rec.BranchName
		sku = rec.SKU
		productName = rec.ProductName
		variantName = rec.VariantName
		baseUOM = rec.BaseUOM
		unitCost = rec.CostPrice
	}
	newBalance := currentStock.Add(req.QuantityAdjusted)
	if newBalance.IsNegative() {
		response.Error(w, http.StatusConflict, "INSUFFICIENT_STOCK", "Adjustment would result in negative inventory")
		return
	}

	if found {
		rec.QuantityOnHand = newBalance
	} else {
		h.mockStock[stockKey] = &StockLevelRecord{
			WarehouseID:    req.WarehouseID,
			WarehouseName:  whName,
			WarehouseCode:  whCode,
			BranchID:       branchID,
			BranchName:     branchName,
			VariantID:      req.VariantID,
			SKU:            sku,
			ProductName:    productName,
			VariantName:    variantName,
			BaseUOM:        baseUOM,
			CostPrice:      unitCost,
			QuantityOnHand: newBalance,
		}
	}

	// Append to Ledger
	h.mockLedger = append(h.mockLedger, &StockLedgerRecord{
		ID:             uuid.New(),
		WarehouseID:    req.WarehouseID,
		WarehouseName:  whName,
		WarehouseCode:  whCode,
		BranchID:       branchID,
		BranchName:     branchName,
		VariantID:      req.VariantID,
		SKU:            sku,
		ProductName:    productName,
		VariantName:    variantName,
		BaseUOM:        baseUOM,
		QuantityChange: req.QuantityAdjusted,
		BalanceAfter:   newBalance,
		UnitCost:       unitCost,
		ReferenceType:  "adjustment",
		ReferenceID:    adjID,
		CreatedAt:      time.Now().UTC(),
	})

	adjRecord := &StockAdjustmentRecord{
		ID:               adjID,
		AdjustmentNumber: adjNumber,
		WarehouseID:      req.WarehouseID,
		ReasonCode:       req.ReasonCode,
		VariantID:        req.VariantID,
		QuantityAdjusted: req.QuantityAdjusted,
		BalanceAfter:     newBalance,
		Notes:            req.Notes,
		CreatedAt:        time.Now().UTC(),
	}
	h.mockAdjustments = append(h.mockAdjustments, adjRecord)

	response.JSON(w, http.StatusCreated, adjRecord)
}

// ListTransfers returns inter-warehouse transfer orders.
func (h *Handler) ListTransfers(w http.ResponseWriter, r *http.Request) {
	statusFilter := strings.TrimSpace(strings.ToLower(r.URL.Query().Get("status")))
	branchParam := strings.TrimSpace(r.URL.Query().Get("branch_id"))
	warehouseParam := strings.TrimSpace(r.URL.Query().Get("warehouse_id"))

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

		where := []string{"st.organization_id = $1"}
		args := []any{orgID}
		argIdx := 2

		if statusFilter != "" && statusFilter != "all" {
			where = append(where, fmt.Sprintf("LOWER(st.status) = $%d", argIdx))
			args = append(args, statusFilter)
			argIdx++
		}
		if branchUUID != nil {
			where = append(where, fmt.Sprintf("(sw.branch_id = $%d OR dw.branch_id = $%d)", argIdx, argIdx))
			args = append(args, *branchUUID)
			argIdx++
		}
		if warehouseUUID != nil {
			where = append(where, fmt.Sprintf("(st.source_warehouse_id = $%d OR st.destination_warehouse_id = $%d)", argIdx, argIdx))
			args = append(args, *warehouseUUID)
			argIdx++
		}

		sqlQuery := fmt.Sprintf(`
			SELECT st.id, st.transfer_number,
			       st.source_warehouse_id, sw.name, sw.code, sw.branch_id,
			       st.destination_warehouse_id, dw.name, dw.code, dw.branch_id,
			       st.status, COALESCE(st.notes, ''), st.created_at, st.dispatched_at, st.received_at
			FROM stock_transfers st
			JOIN warehouses sw ON sw.id = st.source_warehouse_id AND sw.organization_id = st.organization_id
			JOIN warehouses dw ON dw.id = st.destination_warehouse_id AND dw.organization_id = st.organization_id
			WHERE %s
			ORDER BY st.created_at DESC
			LIMIT 100
		`, strings.Join(where, " AND "))

		rows, err := h.db.Query(ctx, sqlQuery, args...)
		if err != nil {
			slog.Error("listing stock transfers", "error", err)
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to list stock transfers")
			return
		}
		defer rows.Close()

		results := []*StockTransferRecord{}
		transferMap := make(map[uuid.UUID]*StockTransferRecord)
		transferIDs := []uuid.UUID{}

		for rows.Next() {
			var tr StockTransferRecord
			if err := rows.Scan(
				&tr.ID, &tr.TransferNumber,
				&tr.SourceWarehouseID, &tr.SourceWarehouseName, &tr.SourceWarehouseCode, &tr.SourceBranchID,
				&tr.DestinationWarehouseID, &tr.DestinationWarehouseName, &tr.DestinationWarehouseCode, &tr.DestinationBranchID,
				&tr.Status, &tr.Notes, &tr.CreatedAt, &tr.DispatchedAt, &tr.ReceivedAt,
			); err == nil {
				tr.Items = []TransferItemDetail{}
				results = append(results, &tr)
				transferMap[tr.ID] = &tr
				transferIDs = append(transferIDs, tr.ID)
			}
		}

		if len(transferIDs) > 0 {
			if err := h.hydrateTransferItems(ctx, orgID, transferIDs, transferMap); err != nil {
				slog.Error("loading transfer items", "error", err)
				response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to load transfer items")
				return
			}
		}

		response.JSONWithMeta(w, http.StatusOK, results, &response.Meta{
			Total: int64(len(results)),
		})
		return
	}

	h.mockMu.RLock()
	defer h.mockMu.RUnlock()

	list := []*StockTransferRecord{}
	for _, t := range h.mockTransfers {
		if statusFilter != "" && statusFilter != "all" && !strings.EqualFold(t.Status, statusFilter) {
			continue
		}
		if branchUUID != nil {
			matchSource := t.SourceBranchID != nil && *t.SourceBranchID == *branchUUID
			matchDest := t.DestinationBranchID != nil && *t.DestinationBranchID == *branchUUID
			if !matchSource && !matchDest {
				continue
			}
		}
		if warehouseUUID != nil && t.SourceWarehouseID != *warehouseUUID && t.DestinationWarehouseID != *warehouseUUID {
			continue
		}
		list = append(list, t)
	}

	sort.Slice(list, func(i, j int) bool {
		return list[i].CreatedAt.After(list[j].CreatedAt)
	})

	response.JSONWithMeta(w, http.StatusOK, list, &response.Meta{
		Total: int64(len(list)),
	})
}

// CreateTransfer creates a draft stock transfer between warehouses.
func (h *Handler) CreateTransfer(w http.ResponseWriter, r *http.Request) {
	var req CreateTransferRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_JSON", "Malformed request body")
		return
	}

	if req.SourceWarehouseID == uuid.Nil || req.DestinationWarehouseID == uuid.Nil {
		response.Error(w, http.StatusBadRequest, "VALIDATION_ERROR", "Source and destination warehouses are required")
		return
	}
	if req.SourceWarehouseID == req.DestinationWarehouseID {
		response.Error(w, http.StatusBadRequest, "VALIDATION_ERROR", "Source and destination warehouses must be different")
		return
	}
	if len(req.Items) == 0 {
		response.Error(w, http.StatusBadRequest, "VALIDATION_ERROR", "At least one item must be added to transfer")
		return
	}

	transferID := uuid.New()
	transferNumber := fmt.Sprintf("TRF-%d", time.Now().UnixNano()%1000000)

	if h.db != nil {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()

		orgID, err := authctx.RequireOrganizationID(ctx)
		if err != nil {
			response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant context")
			return
		}

		err = database.WithTransaction(ctx, h.db, func(tx pgx.Tx) error {
			// Verify source and destination warehouses belong to organization
			var srcOK, dstOK bool
			_ = tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM warehouses WHERE id = $1 AND organization_id = $2 AND is_active = TRUE)`, req.SourceWarehouseID, orgID).Scan(&srcOK)
			_ = tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM warehouses WHERE id = $1 AND organization_id = $2 AND is_active = TRUE)`, req.DestinationWarehouseID, orgID).Scan(&dstOK)
			if !srcOK || !dstOK {
				return ErrInvalidWarehouse
			}

			// Insert transfer header
			if _, err := tx.Exec(ctx, `
				INSERT INTO stock_transfers (
					id, organization_id, transfer_number, source_warehouse_id, destination_warehouse_id, status, notes
				) VALUES ($1, $2, $3, $4, $5, 'draft', NULLIF($6, ''))
			`, transferID, orgID, transferNumber, req.SourceWarehouseID, req.DestinationWarehouseID, strings.TrimSpace(req.Notes)); err != nil {
				return fmt.Errorf("inserting stock transfer header: %w", err)
			}

			for _, item := range req.Items {
				if !item.QuantityDispatched.IsPositive() {
					return ErrInvalidQuantity
				}

				var variantID, productID, baseUOMID uuid.UUID
				var baseUOMCode string
				if item.VariantID != uuid.Nil {
					err = tx.QueryRow(ctx, `
						SELECT pv.id, p.id, p.base_uom_id, u.code
						FROM product_variants pv
						JOIN products p ON p.id = pv.product_id AND p.organization_id = pv.organization_id
						JOIN uoms u ON u.id = p.base_uom_id
						WHERE pv.id = $1 AND pv.organization_id = $2
					`, item.VariantID, orgID).Scan(&variantID, &productID, &baseUOMID, &baseUOMCode)
				} else if strings.TrimSpace(item.SKU) != "" {
					err = tx.QueryRow(ctx, `
						SELECT pv.id, p.id, p.base_uom_id, u.code
						FROM product_variants pv
						JOIN products p ON p.id = pv.product_id AND p.organization_id = pv.organization_id
						JOIN uoms u ON u.id = p.base_uom_id
						WHERE pv.organization_id = $1 AND LOWER(pv.sku) = LOWER($2)
						LIMIT 1
					`, orgID, strings.TrimSpace(item.SKU)).Scan(&variantID, &productID, &baseUOMID, &baseUOMCode)
				} else {
					return ErrInvalidVariant
				}
				if err != nil {
					if errors.Is(err, pgx.ErrNoRows) {
						return ErrInvalidVariant
					}
					return fmt.Errorf("resolving transfer variant: %w", err)
				}

				uomID := baseUOMID
				convFactor := decimal.NewFromInt(1)
				requestedUOM := strings.TrimSpace(item.UOMCode)
				if requestedUOM != "" && !strings.EqualFold(requestedUOM, baseUOMCode) {
					var matchedUOMID uuid.UUID
					var matchedFactor decimal.Decimal
					err = tx.QueryRow(ctx, `
						SELECT u.id, COALESCE(puc.conversion_factor, 1.0)
						FROM uoms u
						LEFT JOIN product_uom_conversions puc ON puc.uom_id = u.id AND puc.product_id = $3 AND puc.organization_id = u.organization_id
						WHERE u.organization_id = $1 AND UPPER(u.code) = UPPER($2)
						LIMIT 1
					`, orgID, requestedUOM, productID).Scan(&matchedUOMID, &matchedFactor)
					if err == nil && matchedUOMID != uuid.Nil && matchedFactor.IsPositive() {
						uomID = matchedUOMID
						convFactor = matchedFactor
					}
				}

				if _, err := tx.Exec(ctx, `
					INSERT INTO stock_transfer_items (
						stock_transfer_id, variant_id, uom_id, uom_conversion_factor, quantity_dispatched, quantity_received
					) VALUES ($1, $2, $3, $4, $5, 0)
				`, transferID, variantID, uomID, convFactor, item.QuantityDispatched); err != nil {
					return fmt.Errorf("inserting stock transfer item: %w", err)
				}
			}

			return nil
		})

		if err != nil {
			switch {
			case errors.Is(err, ErrInvalidWarehouse):
				response.Error(w, http.StatusNotFound, "WAREHOUSE_NOT_FOUND", err.Error())
			case errors.Is(err, ErrInvalidVariant):
				response.Error(w, http.StatusNotFound, "VARIANT_NOT_FOUND", err.Error())
			case errors.Is(err, ErrInvalidQuantity):
				response.Error(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
			default:
				slog.Error("creating transfer", "error", err)
				response.Error(w, http.StatusInternalServerError, "TRANSFER_CREATE_FAILED", "Failed to create transfer")
			}
			return
		}

		created, err := h.loadTransferByID(ctx, orgID, transferID)
		if err != nil {
			slog.Error("reloading created transfer", "error", err)
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Transfer created but failed to reload")
			return
		}
		response.JSON(w, http.StatusCreated, created)
		return
	}

	newTransfer := &StockTransferRecord{
		ID:                       transferID,
		TransferNumber:           transferNumber,
		SourceWarehouseID:        req.SourceWarehouseID,
		SourceWarehouseName:      "Main Central Warehouse",
		DestinationWarehouseID:   req.DestinationWarehouseID,
		DestinationWarehouseName: "Downtown Store Warehouse",
		Status:                   "draft",
		Notes:                    req.Notes,
		Items:                    req.Items,
		CreatedAt:                time.Now().UTC(),
	}

	h.mockMu.Lock()
	h.mockTransfers[transferID.String()] = newTransfer
	h.mockMu.Unlock()

	response.JSON(w, http.StatusCreated, newTransfer)
}

// DispatchTransfer transitions transfer from 'draft' to 'dispatched' and decrements source stock.
func (h *Handler) DispatchTransfer(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")

	if h.db != nil {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()

		id, hasAuth := authctx.FromContext(ctx)
		if !hasAuth || id.OrganizationID == uuid.Nil {
			response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant context")
			return
		}
		orgID := id.OrganizationID

		transferID, err := uuid.Parse(idStr)
		if err != nil || transferID == uuid.Nil {
			response.Error(w, http.StatusBadRequest, "INVALID_ID", "Invalid transfer UUID")
			return
		}

		err = database.WithTransaction(ctx, h.db, func(tx pgx.Tx) error {
			var srcWarehouseID uuid.UUID
			var status string
			err := tx.QueryRow(ctx, `
				SELECT source_warehouse_id, status
				FROM stock_transfers
				WHERE id = $1 AND organization_id = $2
				FOR UPDATE
			`, transferID, orgID).Scan(&srcWarehouseID, &status)
			if err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return ErrTransferNotFound
				}
				return err
			}
			if status != "draft" {
				return ErrTransferNotDraft
			}

			rows, err := tx.Query(ctx, `
				SELECT sti.variant_id, pv.sku, sti.quantity_dispatched, sti.uom_conversion_factor, pv.cost_price
				FROM stock_transfer_items sti
				JOIN product_variants pv ON pv.id = sti.variant_id AND pv.organization_id = $2
				WHERE sti.stock_transfer_id = $1
				ORDER BY sti.variant_id ASC
			`, transferID, orgID)
			if err != nil {
				return err
			}

			type dispatchLine struct {
				variantID uuid.UUID
				sku       string
				baseQty   decimal.Decimal
				unitCost  decimal.Decimal
			}
			lines := []dispatchLine{}
			for rows.Next() {
				var vID uuid.UUID
				var sku string
				var qtyDispatched, factor, costPrice decimal.Decimal
				if err := rows.Scan(&vID, &sku, &qtyDispatched, &factor, &costPrice); err == nil {
					if factor.LessThanOrEqual(decimal.Zero) {
						factor = decimal.NewFromInt(1)
					}
					lines = append(lines, dispatchLine{
						variantID: vID,
						sku:       sku,
						baseQty:   qtyDispatched.Mul(factor),
						unitCost:  costPrice,
					})
				}
			}
			rows.Close()

			for _, line := range lines {
				var onHand, reserved decimal.Decimal
				err := tx.QueryRow(ctx, `
					SELECT quantity_on_hand, quantity_reserved
					FROM stock_levels
					WHERE organization_id = $1 AND warehouse_id = $2 AND variant_id = $3
					FOR UPDATE
				`, orgID, srcWarehouseID, line.variantID).Scan(&onHand, &reserved)
				if err != nil {
					if errors.Is(err, pgx.ErrNoRows) {
						return fmt.Errorf("%w: SKU %s has no stock at source warehouse", ErrInsufficientStock, line.sku)
					}
					return err
				}

				available := onHand.Sub(reserved)
				if available.LessThan(line.baseQty) {
					return fmt.Errorf("%w: SKU %s (available %s, requested %s)", ErrInsufficientStock, line.sku, available.String(), line.baseQty.String())
				}

				newBalance := onHand.Sub(line.baseQty)
				if _, err := tx.Exec(ctx, `
					UPDATE stock_levels
					SET quantity_on_hand = $1, updated_at = NOW()
					WHERE organization_id = $2 AND warehouse_id = $3 AND variant_id = $4
				`, newBalance, orgID, srcWarehouseID, line.variantID); err != nil {
					return fmt.Errorf("decrementing source stock: %w", err)
				}

				if _, err := tx.Exec(ctx, `
					INSERT INTO stock_ledger_entries (
						organization_id, warehouse_id, variant_id, quantity_change, balance_after,
						unit_cost, reference_type, reference_id
					) VALUES ($1, $2, $3, $4, $5, $6, 'transfer_out', $7)
				`, orgID, srcWarehouseID, line.variantID, line.baseQty.Neg(), newBalance, line.unitCost, transferID); err != nil {
					return fmt.Errorf("recording transfer_out ledger entry: %w", err)
				}
				if err := DeductBatchesFEFOTx(ctx, tx, orgID, srcWarehouseID, line.variantID, line.baseQty, transferID); err != nil {
					return err
				}
			}

			var dispatchedBy *uuid.UUID
			if id.UserID != uuid.Nil {
				var userExists bool
				if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM users WHERE id = $1 AND organization_id = $2)`, id.UserID, orgID).Scan(&userExists); err == nil && userExists {
					uid := id.UserID
					dispatchedBy = &uid
				}
			}

			if _, err := tx.Exec(ctx, `
				UPDATE stock_transfers
				SET status = 'dispatched', dispatched_at = NOW(), dispatched_by_user_id = $1, updated_at = NOW()
				WHERE id = $2 AND organization_id = $3
			`, dispatchedBy, transferID, orgID); err != nil {
				return fmt.Errorf("marking transfer dispatched: %w", err)
			}

			return nil
		})

		if err != nil {
			switch {
			case errors.Is(err, ErrTransferNotFound):
				response.Error(w, http.StatusNotFound, "NOT_FOUND", err.Error())
			case errors.Is(err, ErrTransferNotDraft):
				response.Error(w, http.StatusConflict, "INVALID_STATUS", err.Error())
			case errors.Is(err, ErrInsufficientStock):
				response.Error(w, http.StatusConflict, "INSUFFICIENT_STOCK", err.Error())
			default:
				slog.Error("dispatching transfer", "error", err)
				response.Error(w, http.StatusInternalServerError, "DISPATCH_FAILED", "Failed to dispatch transfer")
			}
			return
		}

		updated, err := h.loadTransferByID(ctx, orgID, transferID)
		if err != nil {
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Dispatched transfer but failed to reload")
			return
		}
		response.JSON(w, http.StatusOK, updated)
		return
	}

	h.mockMu.Lock()
	defer h.mockMu.Unlock()

	transfer, found := h.mockTransfers[idStr]
	if !found {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "Stock transfer not found")
		return
	}
	if transfer.Status != "draft" {
		response.Error(w, http.StatusConflict, "INVALID_STATUS", "Only draft transfers can be dispatched")
		return
	}

	// Verify sufficient source stock before decrementing
	for _, item := range transfer.Items {
		sourceKey := fmt.Sprintf("%s:%s", transfer.SourceWarehouseID, item.VariantID)
		rec, exists := h.mockStock[sourceKey]
		if exists && rec.QuantityOnHand.Sub(rec.QuantityReserved).LessThan(item.QuantityDispatched) {
			response.Error(w, http.StatusConflict, "INSUFFICIENT_STOCK", fmt.Sprintf("Insufficient available stock for %s", item.SKU))
			return
		}
	}

	// Decrement source warehouse stock & append ledger entry
	for _, item := range transfer.Items {
		sourceKey := fmt.Sprintf("%s:%s", transfer.SourceWarehouseID, item.VariantID)
		rec, exists := h.mockStock[sourceKey]
		if exists {
			rec.QuantityOnHand = rec.QuantityOnHand.Sub(item.QuantityDispatched)
			h.mockLedger = append(h.mockLedger, &StockLedgerRecord{
				ID:             uuid.New(),
				WarehouseID:    transfer.SourceWarehouseID,
				WarehouseName:  rec.WarehouseName,
				WarehouseCode:  rec.WarehouseCode,
				BranchID:       rec.BranchID,
				BranchName:     rec.BranchName,
				VariantID:      item.VariantID,
				SKU:            item.SKU,
				ProductName:    rec.ProductName,
				VariantName:    rec.VariantName,
				BaseUOM:        rec.BaseUOM,
				QuantityChange: item.QuantityDispatched.Neg(),
				BalanceAfter:   rec.QuantityOnHand,
				UnitCost:       rec.CostPrice,
				ReferenceType:  "transfer_out",
				ReferenceID:    transfer.ID,
				CreatedAt:      time.Now().UTC(),
			})
		}
	}

	now := time.Now().UTC()
	transfer.Status = "dispatched"
	transfer.DispatchedAt = &now

	response.JSON(w, http.StatusOK, transfer)
}

// ReceiveTransfer transitions transfer to 'received' or 'discrepancy' and increments destination stock.
func (h *Handler) ReceiveTransfer(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")

	var req ReceiveTransferRequest
	if r.Body != nil {
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
			response.Error(w, http.StatusBadRequest, "INVALID_JSON", "Malformed request body")
			return
		}
	}

	overrideByVariant := make(map[uuid.UUID]decimal.Decimal)
	for _, it := range req.Items {
		if it.QuantityReceived.IsNegative() {
			response.Error(w, http.StatusBadRequest, "VALIDATION_ERROR", "Received quantity cannot be negative")
			return
		}
		overrideByVariant[it.VariantID] = it.QuantityReceived
	}

	if h.db != nil {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()

		id, hasAuth := authctx.FromContext(ctx)
		if !hasAuth || id.OrganizationID == uuid.Nil {
			response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant context")
			return
		}
		orgID := id.OrganizationID

		transferID, err := uuid.Parse(idStr)
		if err != nil || transferID == uuid.Nil {
			response.Error(w, http.StatusBadRequest, "INVALID_ID", "Invalid transfer UUID")
			return
		}

		err = database.WithTransaction(ctx, h.db, func(tx pgx.Tx) error {
			var dstWarehouseID uuid.UUID
			var status, existingNotes string
			err := tx.QueryRow(ctx, `
				SELECT destination_warehouse_id, status, COALESCE(notes, '')
				FROM stock_transfers
				WHERE id = $1 AND organization_id = $2
				FOR UPDATE
			`, transferID, orgID).Scan(&dstWarehouseID, &status, &existingNotes)
			if err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return ErrTransferNotFound
				}
				return err
			}
			if status != "dispatched" {
				return ErrTransferNotSent
			}

			rows, err := tx.Query(ctx, `
				SELECT sti.id, sti.variant_id, sti.quantity_dispatched, sti.uom_conversion_factor, pv.cost_price
				FROM stock_transfer_items sti
				JOIN product_variants pv ON pv.id = sti.variant_id AND pv.organization_id = $2
				WHERE sti.stock_transfer_id = $1
				ORDER BY sti.variant_id ASC
			`, transferID, orgID)
			if err != nil {
				return err
			}

			type receiveLine struct {
				itemID        uuid.UUID
				variantID     uuid.UUID
				qtyDispatched decimal.Decimal
				factor        decimal.Decimal
				unitCost      decimal.Decimal
			}
			lines := []receiveLine{}
			for rows.Next() {
				var l receiveLine
				if err := rows.Scan(&l.itemID, &l.variantID, &l.qtyDispatched, &l.factor, &l.unitCost); err == nil {
					if l.factor.LessThanOrEqual(decimal.Zero) {
						l.factor = decimal.NewFromInt(1)
					}
					lines = append(lines, l)
				}
			}
			rows.Close()

			hasDiscrepancy := false
			for _, line := range lines {
				qtyReceived := line.qtyDispatched
				if override, ok := overrideByVariant[line.variantID]; ok {
					qtyReceived = override
				}
				if !qtyReceived.Equal(line.qtyDispatched) {
					hasDiscrepancy = true
				}

				if _, err := tx.Exec(ctx, `
					UPDATE stock_transfer_items SET quantity_received = $1 WHERE id = $2
				`, qtyReceived, line.itemID); err != nil {
					return fmt.Errorf("updating received quantity: %w", err)
				}

				baseReceived := qtyReceived.Mul(line.factor)
				if baseReceived.IsPositive() {
					if _, err := tx.Exec(ctx, `
						INSERT INTO stock_levels (organization_id, warehouse_id, variant_id, quantity_on_hand)
						VALUES ($1, $2, $3, 0)
						ON CONFLICT (warehouse_id, variant_id) DO NOTHING
					`, orgID, dstWarehouseID, line.variantID); err != nil {
						return fmt.Errorf("initializing destination stock row: %w", err)
					}

					var currentDest decimal.Decimal
					if err := tx.QueryRow(ctx, `
						SELECT quantity_on_hand FROM stock_levels
						WHERE organization_id = $1 AND warehouse_id = $2 AND variant_id = $3
						FOR UPDATE
					`, orgID, dstWarehouseID, line.variantID).Scan(&currentDest); err != nil {
						return fmt.Errorf("locking destination stock row: %w", err)
					}

					newBalance := currentDest.Add(baseReceived)
					if _, err := tx.Exec(ctx, `
						UPDATE stock_levels
						SET quantity_on_hand = $1, updated_at = NOW()
						WHERE organization_id = $2 AND warehouse_id = $3 AND variant_id = $4
					`, newBalance, orgID, dstWarehouseID, line.variantID); err != nil {
						return fmt.Errorf("incrementing destination stock: %w", err)
					}

					if _, err := tx.Exec(ctx, `
						INSERT INTO stock_ledger_entries (
							organization_id, warehouse_id, variant_id, quantity_change, balance_after,
							unit_cost, reference_type, reference_id
						) VALUES ($1, $2, $3, $4, $5, $6, 'transfer_in', $7)
					`, orgID, dstWarehouseID, line.variantID, baseReceived, newBalance, line.unitCost, transferID); err != nil {
						return fmt.Errorf("recording transfer_in ledger entry: %w", err)
					}
					if err := RestoreBatchesTx(ctx, tx, orgID, dstWarehouseID, line.variantID, baseReceived, transferID); err != nil {
						return err
					}
				}
			}

			finalStatus := "received"
			if hasDiscrepancy {
				finalStatus = "discrepancy"
			}

			finalNotes := existingNotes
			if trimmedNote := strings.TrimSpace(req.Notes); trimmedNote != "" {
				if finalNotes == "" {
					finalNotes = trimmedNote
				} else {
					finalNotes = finalNotes + " | Receipt: " + trimmedNote
				}
			}

			var receivedBy *uuid.UUID
			if id.UserID != uuid.Nil {
				var userExists bool
				if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM users WHERE id = $1 AND organization_id = $2)`, id.UserID, orgID).Scan(&userExists); err == nil && userExists {
					uid := id.UserID
					receivedBy = &uid
				}
			}

			if _, err := tx.Exec(ctx, `
				UPDATE stock_transfers
				SET status = $1, received_at = NOW(), received_by_user_id = $2,
				    notes = NULLIF($3, ''), updated_at = NOW()
				WHERE id = $4 AND organization_id = $5
			`, finalStatus, receivedBy, finalNotes, transferID, orgID); err != nil {
				return fmt.Errorf("marking transfer received: %w", err)
			}

			return nil
		})

		if err != nil {
			switch {
			case errors.Is(err, ErrTransferNotFound):
				response.Error(w, http.StatusNotFound, "NOT_FOUND", err.Error())
			case errors.Is(err, ErrTransferNotSent):
				response.Error(w, http.StatusConflict, "INVALID_STATUS", err.Error())
			default:
				slog.Error("receiving transfer", "error", err)
				response.Error(w, http.StatusInternalServerError, "RECEIVE_FAILED", "Failed to receive transfer")
			}
			return
		}

		updated, err := h.loadTransferByID(ctx, orgID, transferID)
		if err != nil {
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Received transfer but failed to reload")
			return
		}
		response.JSON(w, http.StatusOK, updated)
		return
	}

	h.mockMu.Lock()
	defer h.mockMu.Unlock()

	transfer, found := h.mockTransfers[idStr]
	if !found {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "Stock transfer not found")
		return
	}
	if transfer.Status != "dispatched" {
		response.Error(w, http.StatusConflict, "INVALID_STATUS", "Only dispatched transfers can be received")
		return
	}

	hasDiscrepancy := false
	now := time.Now().UTC()

	// Increment destination warehouse stock & append ledger entry
	for i, item := range transfer.Items {
		qtyReceived := item.QuantityDispatched
		if override, ok := overrideByVariant[item.VariantID]; ok {
			qtyReceived = override
		} else if !item.QuantityReceived.IsZero() {
			qtyReceived = item.QuantityReceived
		}
		transfer.Items[i].QuantityReceived = qtyReceived

		if !qtyReceived.Equal(item.QuantityDispatched) {
			hasDiscrepancy = true
		}

		destKey := fmt.Sprintf("%s:%s", transfer.DestinationWarehouseID, item.VariantID)
		destRec, exists := h.mockStock[destKey]
		var newBalance decimal.Decimal
		if exists {
			destRec.QuantityOnHand = destRec.QuantityOnHand.Add(qtyReceived)
			newBalance = destRec.QuantityOnHand
		} else {
			newBalance = qtyReceived
			destRec = &StockLevelRecord{
				WarehouseID:    transfer.DestinationWarehouseID,
				WarehouseName:  transfer.DestinationWarehouseName,
				WarehouseCode:  transfer.DestinationWarehouseCode,
				BranchID:       transfer.DestinationBranchID,
				VariantID:      item.VariantID,
				SKU:            item.SKU,
				ProductName:    item.VariantName,
				VariantName:    item.VariantName,
				BaseUOM:        item.UOMCode,
				QuantityOnHand: newBalance,
			}
			h.mockStock[destKey] = destRec
		}

		if qtyReceived.IsPositive() {
			h.mockLedger = append(h.mockLedger, &StockLedgerRecord{
				ID:             uuid.New(),
				WarehouseID:    transfer.DestinationWarehouseID,
				WarehouseName:  destRec.WarehouseName,
				WarehouseCode:  destRec.WarehouseCode,
				BranchID:       destRec.BranchID,
				BranchName:     destRec.BranchName,
				VariantID:      item.VariantID,
				SKU:            item.SKU,
				ProductName:    destRec.ProductName,
				VariantName:    destRec.VariantName,
				BaseUOM:        item.UOMCode,
				QuantityChange: qtyReceived,
				BalanceAfter:   newBalance,
				UnitCost:       destRec.CostPrice,
				ReferenceType:  "transfer_in",
				ReferenceID:    transfer.ID,
				CreatedAt:      now,
			})
		}
	}

	if trimmedNote := strings.TrimSpace(req.Notes); trimmedNote != "" {
		if transfer.Notes == "" {
			transfer.Notes = trimmedNote
		} else {
			transfer.Notes = transfer.Notes + " | Receipt: " + trimmedNote
		}
	}

	if hasDiscrepancy {
		transfer.Status = "discrepancy"
	} else {
		transfer.Status = "received"
	}
	transfer.ReceivedAt = &now

	response.JSON(w, http.StatusOK, transfer)
}

func (h *Handler) loadTransferByID(ctx context.Context, orgID, transferID uuid.UUID) (*StockTransferRecord, error) {
	var tr StockTransferRecord
	err := h.db.QueryRow(ctx, `
		SELECT st.id, st.transfer_number,
		       st.source_warehouse_id, sw.name, sw.code, sw.branch_id,
		       st.destination_warehouse_id, dw.name, dw.code, dw.branch_id,
		       st.status, COALESCE(st.notes, ''), st.created_at, st.dispatched_at, st.received_at
		FROM stock_transfers st
		JOIN warehouses sw ON sw.id = st.source_warehouse_id AND sw.organization_id = st.organization_id
		JOIN warehouses dw ON dw.id = st.destination_warehouse_id AND dw.organization_id = st.organization_id
		WHERE st.id = $1 AND st.organization_id = $2
	`, transferID, orgID).Scan(
		&tr.ID, &tr.TransferNumber,
		&tr.SourceWarehouseID, &tr.SourceWarehouseName, &tr.SourceWarehouseCode, &tr.SourceBranchID,
		&tr.DestinationWarehouseID, &tr.DestinationWarehouseName, &tr.DestinationWarehouseCode, &tr.DestinationBranchID,
		&tr.Status, &tr.Notes, &tr.CreatedAt, &tr.DispatchedAt, &tr.ReceivedAt,
	)
	if err != nil {
		return nil, err
	}
	tr.Items = []TransferItemDetail{}
	tMap := map[uuid.UUID]*StockTransferRecord{tr.ID: &tr}
	if err := h.hydrateTransferItems(ctx, orgID, []uuid.UUID{tr.ID}, tMap); err != nil {
		return nil, err
	}
	return &tr, nil
}

func (h *Handler) hydrateTransferItems(
	ctx context.Context,
	orgID uuid.UUID,
	transferIDs []uuid.UUID,
	transferMap map[uuid.UUID]*StockTransferRecord,
) error {
	rows, err := h.db.Query(ctx, `
		SELECT sti.stock_transfer_id, sti.variant_id, pv.sku, p.name, pv.variant_name,
		       sti.quantity_dispatched, sti.quantity_received, u.code, sti.uom_conversion_factor
		FROM stock_transfer_items sti
		JOIN stock_transfers st ON st.id = sti.stock_transfer_id AND st.organization_id = $1
		JOIN product_variants pv ON pv.id = sti.variant_id AND pv.organization_id = $1
		JOIN products p ON p.id = pv.product_id AND p.organization_id = $1
		JOIN uoms u ON u.id = sti.uom_id
		WHERE sti.stock_transfer_id = ANY($2)
		ORDER BY sti.created_at ASC
	`, orgID, transferIDs)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var txID uuid.UUID
		var item TransferItemDetail
		if err := rows.Scan(
			&txID, &item.VariantID, &item.SKU, &item.ProductName, &item.VariantName,
			&item.QuantityDispatched, &item.QuantityReceived, &item.UOMCode, &item.UOMConversionFactor,
		); err == nil {
			if tr, ok := transferMap[txID]; ok {
				tr.Items = append(tr.Items, item)
			}
		}
	}
	return nil
}

func (h *Handler) seedMockInventory() {
	br1ID := uuid.MustParse("b1000000-0000-0000-0000-000000000001")
	br2ID := uuid.MustParse("b2000000-0000-0000-0000-000000000002")
	wh1ID := uuid.MustParse("00000000-0000-0000-0000-000000000001") // Central Warehouse
	wh2ID := uuid.MustParse("00000000-0000-0000-0000-000000000002") // Downtown Store WH
	var1ID := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	var2ID := uuid.MustParse("22222222-2222-2222-2222-222222222222")

	key1 := fmt.Sprintf("%s:%s", wh1ID, var1ID)
	key2 := fmt.Sprintf("%s:%s", wh2ID, var1ID)
	key3 := fmt.Sprintf("%s:%s", wh1ID, var2ID)

	h.mockStock[key1] = &StockLevelRecord{
		WarehouseID:      wh1ID,
		WarehouseName:    "Main Central Warehouse",
		WarehouseCode:    "WH-MAIN01",
		BranchID:         &br1ID,
		BranchName:       "Downtown Flagship Store",
		VariantID:        var1ID,
		SKU:              "TSHIRT-BLK-M",
		ProductName:      "Classic Cotton Crewneck T-Shirt",
		VariantName:      "Black / Medium",
		BaseUOM:          "pcs",
		CostPrice:        decimal.NewFromFloat(11.00),
		QuantityOnHand:   decimal.NewFromInt(120),
		QuantityReserved: decimal.NewFromInt(10),
		ReorderPoint:     decimal.NewFromInt(25),
		ReorderQuantity:  decimal.NewFromInt(50),
	}

	h.mockStock[key2] = &StockLevelRecord{
		WarehouseID:      wh2ID,
		WarehouseName:    "Downtown Store Warehouse",
		WarehouseCode:    "WH-DT02",
		BranchID:         &br2ID,
		BranchName:       "Midtown Branch",
		VariantID:        var1ID,
		SKU:              "TSHIRT-BLK-M",
		ProductName:      "Classic Cotton Crewneck T-Shirt",
		VariantName:      "Black / Medium",
		BaseUOM:          "pcs",
		CostPrice:        decimal.NewFromFloat(11.00),
		QuantityOnHand:   decimal.NewFromInt(15), // Low stock alert!
		QuantityReserved: decimal.Zero,
		ReorderPoint:     decimal.NewFromInt(20),
		ReorderQuantity:  decimal.NewFromInt(40),
	}

	h.mockStock[key3] = &StockLevelRecord{
		WarehouseID:      wh1ID,
		WarehouseName:    "Main Central Warehouse",
		WarehouseCode:    "WH-MAIN01",
		BranchID:         &br1ID,
		BranchName:       "Downtown Flagship Store",
		VariantID:        var2ID,
		SKU:              "COFFEE-500G",
		ProductName:      "Organic Arabica Coffee 500g",
		VariantName:      "500g Bag",
		BaseUOM:          "g",
		CostPrice:        decimal.NewFromFloat(8.20),
		QuantityOnHand:   decimal.NewFromInt(25000), // 25kg
		QuantityReserved: decimal.Zero,
		ReorderPoint:     decimal.NewFromInt(5000),
		ReorderQuantity:  decimal.NewFromInt(10000),
	}

	// Seed Sample Transfer
	trfID := uuid.New()
	h.mockTransfers[trfID.String()] = &StockTransferRecord{
		ID:                       trfID,
		TransferNumber:           "TRF-2026-0012",
		SourceWarehouseID:        wh1ID,
		SourceWarehouseName:      "Main Central Warehouse",
		SourceWarehouseCode:      "WH-MAIN01",
		SourceBranchID:           &br1ID,
		DestinationWarehouseID:   wh2ID,
		DestinationWarehouseName: "Downtown Store Warehouse",
		DestinationWarehouseCode: "WH-DT02",
		DestinationBranchID:      &br2ID,
		Status:                   "dispatched",
		Notes:                    "Replenishment of fast-moving apparel",
		CreatedAt:                time.Now().Add(-6 * time.Hour),
		Items: []TransferItemDetail{
			{
				VariantID:           var1ID,
				SKU:                 "TSHIRT-BLK-M",
				ProductName:         "Classic Cotton Crewneck T-Shirt",
				VariantName:         "Black / Medium",
				QuantityDispatched:  decimal.NewFromInt(30),
				QuantityReceived:    decimal.Zero,
				UOMCode:             "pcs",
				UOMConversionFactor: decimal.NewFromInt(1),
			},
		},
	}
}

// adjustmentInput is one signed stock adjustment line applied by applyAdjustmentTx.
type adjustmentInput struct {
	AdjID       uuid.UUID
	AdjNumber   string
	WarehouseID uuid.UUID
	VariantID   uuid.UUID
	Quantity    decimal.Decimal // positive = surplus, negative = shrinkage
	ReasonCode  string
	Notes       string
}

// applyAdjustmentTx is the single posting path for stock adjustments: it locks the stock row
// (FOR UPDATE), refuses to drive stock negative, writes the adjustment header/item, the immutable
// stock ledger entry and the balanced journal (1300 Inventory vs 6030 Shrinkage). The caller owns
// the transaction. It returns the new balance.
func applyAdjustmentTx(ctx context.Context, tx pgx.Tx, orgID, userID uuid.UUID, in adjustmentInput) (decimal.Decimal, error) {
	// Verify warehouse belongs to organization
	var whExists bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM warehouses WHERE id = $1 AND organization_id = $2 AND is_active = TRUE)
	`, in.WarehouseID, orgID).Scan(&whExists); err != nil || !whExists {
		return decimal.Zero, ErrInvalidWarehouse
	}

	// Verify variant belongs to organization and capture unit cost
	var unitCost decimal.Decimal
	if err := tx.QueryRow(ctx, `
		SELECT cost_price FROM product_variants WHERE id = $1 AND organization_id = $2
	`, in.VariantID, orgID).Scan(&unitCost); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return decimal.Zero, ErrInvalidVariant
		}
		return decimal.Zero, err
	}

	// Ensure stock_levels row exists before taking exclusive FOR UPDATE lock
	if _, err := tx.Exec(ctx, `
		INSERT INTO stock_levels (organization_id, warehouse_id, variant_id, quantity_on_hand)
		VALUES ($1, $2, $3, 0)
		ON CONFLICT (warehouse_id, variant_id) DO NOTHING
	`, orgID, in.WarehouseID, in.VariantID); err != nil {
		return decimal.Zero, fmt.Errorf("initializing stock level row: %w", err)
	}

	var currentStock decimal.Decimal
	if err := tx.QueryRow(ctx, `
		SELECT quantity_on_hand FROM stock_levels
		WHERE organization_id = $1 AND warehouse_id = $2 AND variant_id = $3
		FOR UPDATE
	`, orgID, in.WarehouseID, in.VariantID).Scan(&currentStock); err != nil {
		return decimal.Zero, fmt.Errorf("locking stock level: %w", err)
	}

	newBalance := currentStock.Add(in.Quantity)
	if newBalance.IsNegative() {
		return decimal.Zero, ErrInsufficientStock
	}

	if _, err := tx.Exec(ctx, `
		UPDATE stock_levels
		SET quantity_on_hand = $1, updated_at = NOW()
		WHERE organization_id = $2 AND warehouse_id = $3 AND variant_id = $4
	`, newBalance, orgID, in.WarehouseID, in.VariantID); err != nil {
		return decimal.Zero, fmt.Errorf("updating stock level: %w", err)
	}

	// Record adjustment header & item if authorized user exists in DB
	if userID != uuid.Nil {
		var userExists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM users WHERE id = $1 AND organization_id = $2)`, userID, orgID).Scan(&userExists); err == nil && userExists {
			if _, err := tx.Exec(ctx, `
				INSERT INTO stock_adjustments (
					id, organization_id, warehouse_id, adjustment_number, reason_code, authorized_by_user_id, notes
				) VALUES ($1, $2, $3, $4, $5, $6, NULLIF($7, ''))
			`, in.AdjID, orgID, in.WarehouseID, in.AdjNumber, in.ReasonCode, userID, strings.TrimSpace(in.Notes)); err != nil {
				return decimal.Zero, fmt.Errorf("inserting stock adjustment header: %w", err)
			}
			if _, err := tx.Exec(ctx, `
				INSERT INTO stock_adjustment_items (
					adjustment_id, variant_id, quantity_adjusted, unit_cost
				) VALUES ($1, $2, $3, $4)
			`, in.AdjID, in.VariantID, in.Quantity, unitCost); err != nil {
				return decimal.Zero, fmt.Errorf("inserting stock adjustment item: %w", err)
			}
		}
	}

	// Insert immutable stock ledger entry
	if _, err := tx.Exec(ctx, `
		INSERT INTO stock_ledger_entries (
			organization_id, warehouse_id, variant_id, quantity_change, balance_after,
			unit_cost, reference_type, reference_id
		) VALUES ($1, $2, $3, $4, $5, $6, 'adjustment', $7)
	`, orgID, in.WarehouseID, in.VariantID, in.Quantity, newBalance, unitCost, in.AdjID); err != nil {
		return decimal.Zero, fmt.Errorf("inserting stock ledger entry: %w", err)
	}
	if in.Quantity.IsNegative() {
		if err := DeductBatchesFEFOTx(ctx, tx, orgID, in.WarehouseID, in.VariantID, in.Quantity.Abs(), in.AdjID); err != nil {
			return decimal.Zero, err
		}
	}

	adjValue := in.Quantity.Abs().Mul(unitCost).Round(2)
	if adjValue.GreaterThan(decimal.Zero) {
		debitAcct, creditAcct := accounting.AcctInventory, accounting.AcctInventoryShrinkage
		if in.Quantity.IsNegative() {
			debitAcct, creditAcct = accounting.AcctInventoryShrinkage, accounting.AcctInventory
		}
		if _, err := accounting.NewService().PostSettlementTx(ctx, tx, orgID, "stock_adjustment", in.AdjID,
			fmt.Sprintf("Stock Adjustment %s (%s)", in.AdjNumber, in.ReasonCode), nil,
			debitAcct, creditAcct, adjValue); err != nil {
			return decimal.Zero, fmt.Errorf("posting stock adjustment journal: %w", err)
		}
	}
	return newBalance, nil
}
