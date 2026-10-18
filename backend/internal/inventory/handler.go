package inventory

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/invostar/invostar/pkg/authctx"
	"github.com/invostar/invostar/pkg/database"
	"github.com/invostar/invostar/pkg/response"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
)

var (
	ErrInsufficientStock = errors.New("insufficient available stock on hand")
	ErrTransferNotDraft  = errors.New("only draft transfers can be dispatched")
	ErrTransferNotSent   = errors.New("only dispatched transfers can be received")
)

// Handler manages multi-warehouse stock balances, ledger audit, and transfers.
type Handler struct {
	db *pgxpool.Pool

	// In-memory mock storage for standalone execution
	mockMu          sync.RWMutex
	mockStock       map[string]*StockLevelRecord
	mockLedger      []*StockLedgerRecord
	mockTransfers   map[string]*StockTransferRecord
	mockAdjustments []*StockAdjustmentRecord
}

// NewHandler creates a new inventory Handler.
func NewHandler(db *pgxpool.Pool) *Handler {
	h := &Handler{
		db:            db,
		mockStock:     make(map[string]*StockLevelRecord),
		mockTransfers: make(map[string]*StockTransferRecord),
	}
	h.seedMockInventory()
	return h
}

// Routes mounts inventory routes on Chi.
func (h *Handler) Routes() http.Handler {
	r := chi.NewRouter()

	r.Get("/stock-matrix", h.GetStockMatrix)
	r.Get("/ledger", h.GetLedger)
	r.Post("/adjustments", h.CreateAdjustment)
	r.Get("/transfers", h.ListTransfers)
	r.Post("/transfers", h.CreateTransfer)
	r.Post("/transfers/{id}/dispatch", h.DispatchTransfer)
	r.Post("/transfers/{id}/receive", h.ReceiveTransfer)

	return r
}

// StockLevelRecord represents real-time stock balance in a warehouse.
type StockLevelRecord struct {
	WarehouseID      uuid.UUID       `json:"warehouse_id"`
	WarehouseName    string          `json:"warehouse_name"`
	VariantID        uuid.UUID       `json:"variant_id"`
	SKU              string          `json:"sku"`
	ProductName      string          `json:"product_name"`
	VariantName      string          `json:"variant_name"`
	BaseUOM          string          `json:"base_uom"`
	QuantityOnHand   decimal.Decimal `json:"quantity_on_hand"`
	QuantityReserved decimal.Decimal `json:"quantity_reserved"`
	AvailableStock   decimal.Decimal `json:"available_stock"`
	ReorderPoint     decimal.Decimal `json:"reorder_point"`
	IsLowStock       bool            `json:"is_low_stock"`
}

// StockLedgerRecord represents an immutable audit entry for every inventory movement.
type StockLedgerRecord struct {
	ID             uuid.UUID       `json:"id"`
	WarehouseID    uuid.UUID       `json:"warehouse_id"`
	WarehouseName  string          `json:"warehouse_name"`
	VariantID      uuid.UUID       `json:"variant_id"`
	SKU            string          `json:"sku"`
	QuantityChange decimal.Decimal `json:"quantity_change"`
	BalanceAfter   decimal.Decimal `json:"balance_after"`
	UnitCost       decimal.Decimal `json:"unit_cost"`
	ReferenceType  string          `json:"reference_type"` // 'pos_sale', 'purchase_grn', 'transfer_out', 'transfer_in', 'adjustment'
	ReferenceID    uuid.UUID       `json:"reference_id"`
	CreatedAt      time.Time       `json:"created_at"`
}

// StockTransferRecord represents an inter-warehouse transfer order.
type StockTransferRecord struct {
	ID                     uuid.UUID           `json:"id"`
	TransferNumber         string              `json:"transfer_number"`
	SourceWarehouseID      uuid.UUID           `json:"source_warehouse_id"`
	SourceWarehouseName    string              `json:"source_warehouse_name"`
	DestinationWarehouseID uuid.UUID           `json:"destination_warehouse_id"`
	DestinationWarehouseName string            `json:"destination_warehouse_name"`
	Status                 string              `json:"status"` // 'draft', 'dispatched', 'received', 'discrepancy'
	Notes                  string              `json:"notes,omitempty"`
	Items                  []TransferItemDetail `json:"items"`
	CreatedAt              time.Time           `json:"created_at"`
	DispatchedAt           *time.Time          `json:"dispatched_at,omitempty"`
	ReceivedAt             *time.Time          `json:"received_at,omitempty"`
}

// TransferItemDetail is an item row on a transfer order.
type TransferItemDetail struct {
	VariantID          uuid.UUID       `json:"variant_id"`
	SKU                string          `json:"sku"`
	VariantName        string          `json:"variant_name"`
	QuantityDispatched decimal.Decimal `json:"quantity_dispatched"`
	QuantityReceived   decimal.Decimal `json:"quantity_received"`
	UOMCode            string          `json:"uom_code"`
}

// StockAdjustmentRecord represents a physical adjustment entry.
type StockAdjustmentRecord struct {
	ID               uuid.UUID       `json:"id"`
	AdjustmentNumber string          `json:"adjustment_number"`
	WarehouseID      uuid.UUID       `json:"warehouse_id"`
	ReasonCode       string          `json:"reason_code"` // 'damaged', 'expired', 'theft', 'shrinkage', 'count_variance'
	VariantID        uuid.UUID       `json:"variant_id"`
	QuantityAdjusted decimal.Decimal `json:"quantity_adjusted"`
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

// GetStockMatrix returns real-time multi-warehouse stock balances.
func (h *Handler) GetStockMatrix(w http.ResponseWriter, r *http.Request) {
	if h.db != nil {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()

		orgID, err := authctx.RequireOrganizationID(ctx)
		if err != nil {
			response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant context")
			return
		}

		rows, err := h.db.Query(ctx, `
			SELECT w.id, w.name, v.id, v.sku, p.name, v.variant_name, u.code,
			       s.quantity_on_hand, s.quantity_reserved, s.reorder_point
			FROM stock_levels s
			JOIN warehouses w ON w.id = s.warehouse_id
			JOIN product_variants v ON v.id = s.variant_id
			JOIN products p ON p.id = v.product_id
			JOIN uoms u ON u.id = p.base_uom_id
			WHERE s.organization_id = $1
			ORDER BY w.name, p.name
		`, orgID)
		if err != nil {
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", fmt.Sprintf("Failed to query stock matrix: %v", err))
			return
		}
		defer rows.Close()

		var results []StockLevelRecord
		for rows.Next() {
			var r StockLevelRecord
			if err := rows.Scan(
				&r.WarehouseID, &r.WarehouseName, &r.VariantID, &r.SKU, &r.ProductName,
				&r.VariantName, &r.BaseUOM, &r.QuantityOnHand, &r.QuantityReserved, &r.ReorderPoint,
			); err == nil {
				r.AvailableStock = r.QuantityOnHand.Sub(r.QuantityReserved)
				r.IsLowStock = r.QuantityOnHand.LessThanOrEqual(r.ReorderPoint)
				results = append(results, r)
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

	var list []StockLevelRecord
	for _, rec := range h.mockStock {
		item := *rec
		item.AvailableStock = item.QuantityOnHand.Sub(item.QuantityReserved)
		item.IsLowStock = item.QuantityOnHand.LessThanOrEqual(item.ReorderPoint)
		list = append(list, item)
	}

	response.JSONWithMeta(w, http.StatusOK, list, &response.Meta{
		Total: int64(len(list)),
	})
}

// GetLedger returns append-only stock movement logs.
func (h *Handler) GetLedger(w http.ResponseWriter, r *http.Request) {
	h.mockMu.RLock()
	defer h.mockMu.RUnlock()

	response.JSONWithMeta(w, http.StatusOK, h.mockLedger, &response.Meta{
		Total: int64(len(h.mockLedger)),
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
	if req.ReasonCode == "" {
		req.ReasonCode = "count_variance"
	}

	adjID := uuid.New()
	adjNumber := fmt.Sprintf("ADJ-%d", time.Now().UnixNano()%1000000)

	// Live Postgres Transaction with SELECT FOR UPDATE
	if h.db != nil {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()

		orgID, err := authctx.RequireOrganizationID(ctx)
		if err != nil {
			response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant context")
			return
		}

		err = database.WithTransaction(ctx, h.db, func(tx pgx.Tx) error {
			// Lock row for update
			var currentStock decimal.Decimal
			err := tx.QueryRow(ctx, `
				SELECT quantity_on_hand FROM stock_levels
				WHERE organization_id = $1 AND warehouse_id = $2 AND variant_id = $3
				FOR UPDATE
			`, orgID, req.WarehouseID, req.VariantID).Scan(&currentStock)
			if err != nil {
				// Initialize stock level row if missing
				currentStock = decimal.Zero
				_, err = tx.Exec(ctx, `
					INSERT INTO stock_levels (organization_id, warehouse_id, variant_id, quantity_on_hand)
					VALUES ($1, $2, $3, 0)
					ON CONFLICT (warehouse_id, variant_id) DO NOTHING
				`, orgID, req.WarehouseID, req.VariantID)
				if err != nil {
					return err
				}
			}

			newBalance := currentStock.Add(req.QuantityAdjusted)
			if newBalance.IsNegative() {
				return ErrInsufficientStock
			}

			// Update stock level
			_, err = tx.Exec(ctx, `
				UPDATE stock_levels
				SET quantity_on_hand = $1, updated_at = NOW()
				WHERE organization_id = $2 AND warehouse_id = $3 AND variant_id = $4
			`, newBalance, orgID, req.WarehouseID, req.VariantID)
			if err != nil {
				return err
			}

			// Insert immutable stock ledger entry
			_, err = tx.Exec(ctx, `
				INSERT INTO stock_ledger_entries (
					organization_id, warehouse_id, variant_id, quantity_change, balance_after,
					unit_cost, reference_type, reference_id
				) VALUES ($1, $2, $3, $4, $5, 0.0000, 'adjustment', $6)
			`, orgID, req.WarehouseID, req.VariantID, req.QuantityAdjusted, newBalance, adjID)
			if err != nil {
				return err
			}

			return nil
		})

		if err != nil {
			if errors.Is(err, ErrInsufficientStock) {
				response.Error(w, http.StatusConflict, "INSUFFICIENT_STOCK", err.Error())
				return
			}
			response.Error(w, http.StatusInternalServerError, "ADJUSTMENT_FAILED", fmt.Sprintf("Failed to adjust stock: %v", err))
			return
		}
	}

	// Update Mock Storage
	h.mockMu.Lock()
	defer h.mockMu.Unlock()

	stockKey := fmt.Sprintf("%s:%s", req.WarehouseID, req.VariantID)
	rec, found := h.mockStock[stockKey]
	var currentStock decimal.Decimal
	if found {
		currentStock = rec.QuantityOnHand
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
			WarehouseName:  "Main Central Warehouse",
			VariantID:      req.VariantID,
			SKU:            "SKU-ITEM",
			ProductName:    "Stock Item",
			VariantName:    "Standard",
			BaseUOM:        "pcs",
			QuantityOnHand: newBalance,
		}
	}

	// Append to Ledger
	h.mockLedger = append(h.mockLedger, &StockLedgerRecord{
		ID:             uuid.New(),
		WarehouseID:    req.WarehouseID,
		WarehouseName:  "Main Central Warehouse",
		VariantID:      req.VariantID,
		SKU:            "SKU-ITEM",
		QuantityChange: req.QuantityAdjusted,
		BalanceAfter:   newBalance,
		UnitCost:       decimal.Zero,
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
		Notes:            req.Notes,
		CreatedAt:        time.Now().UTC(),
	}
	h.mockAdjustments = append(h.mockAdjustments, adjRecord)

	response.JSON(w, http.StatusCreated, adjRecord)
}

// ListTransfers returns inter-warehouse transfer orders.
func (h *Handler) ListTransfers(w http.ResponseWriter, r *http.Request) {
	h.mockMu.RLock()
	defer h.mockMu.RUnlock()

	var list []*StockTransferRecord
	for _, t := range h.mockTransfers {
		list = append(list, t)
	}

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

	// Decrement source warehouse stock for each item
	for _, item := range transfer.Items {
		sourceKey := fmt.Sprintf("%s:%s", transfer.SourceWarehouseID, item.VariantID)
		rec, found := h.mockStock[sourceKey]
		if found {
			rec.QuantityOnHand = rec.QuantityOnHand.Sub(item.QuantityDispatched)
		}
	}

	now := time.Now().UTC()
	transfer.Status = "dispatched"
	transfer.DispatchedAt = &now

	response.JSON(w, http.StatusOK, transfer)
}

// ReceiveTransfer transitions transfer to 'received' and increments destination stock.
func (h *Handler) ReceiveTransfer(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")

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

	// Increment destination warehouse stock
	for i, item := range transfer.Items {
		if item.QuantityReceived.IsZero() {
			transfer.Items[i].QuantityReceived = item.QuantityDispatched
		}
		if !transfer.Items[i].QuantityReceived.Equal(item.QuantityDispatched) {
			hasDiscrepancy = true
		}

		destKey := fmt.Sprintf("%s:%s", transfer.DestinationWarehouseID, item.VariantID)
		destRec, found := h.mockStock[destKey]
		if found {
			destRec.QuantityOnHand = destRec.QuantityOnHand.Add(transfer.Items[i].QuantityReceived)
		} else {
			h.mockStock[destKey] = &StockLevelRecord{
				WarehouseID:    transfer.DestinationWarehouseID,
				WarehouseName:  transfer.DestinationWarehouseName,
				VariantID:      item.VariantID,
				SKU:            item.SKU,
				ProductName:    item.VariantName,
				VariantName:    item.VariantName,
				BaseUOM:        item.UOMCode,
				QuantityOnHand: transfer.Items[i].QuantityReceived,
			}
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

func (h *Handler) seedMockInventory() {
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
		VariantID:        var1ID,
		SKU:              "TSHIRT-BLK-M",
		ProductName:      "Classic Cotton Crewneck T-Shirt",
		VariantName:      "Black / Medium",
		BaseUOM:          "pcs",
		QuantityOnHand:   decimal.NewFromInt(120),
		QuantityReserved: decimal.NewFromInt(10),
		ReorderPoint:     decimal.NewFromInt(25),
	}

	h.mockStock[key2] = &StockLevelRecord{
		WarehouseID:      wh2ID,
		WarehouseName:    "Downtown Store Warehouse",
		VariantID:        var1ID,
		SKU:              "TSHIRT-BLK-M",
		ProductName:      "Classic Cotton Crewneck T-Shirt",
		VariantName:      "Black / Medium",
		BaseUOM:          "pcs",
		QuantityOnHand:   decimal.NewFromInt(15), // Low stock alert!
		QuantityReserved: decimal.Zero,
		ReorderPoint:     decimal.NewFromInt(20),
	}

	h.mockStock[key3] = &StockLevelRecord{
		WarehouseID:      wh1ID,
		WarehouseName:    "Main Central Warehouse",
		VariantID:        var2ID,
		SKU:              "COFFEE-500G",
		ProductName:      "Organic Arabica Coffee 500g",
		VariantName:      "500g Bag",
		BaseUOM:          "g",
		QuantityOnHand:   decimal.NewFromInt(25000), // 25kg
		QuantityReserved: decimal.Zero,
		ReorderPoint:     decimal.NewFromInt(5000),
	}

	// Seed Sample Transfer
	trfID := uuid.New()
	h.mockTransfers[trfID.String()] = &StockTransferRecord{
		ID:                       trfID,
		TransferNumber:           "TRF-2026-0012",
		SourceWarehouseID:        wh1ID,
		SourceWarehouseName:      "Main Central Warehouse",
		DestinationWarehouseID:   wh2ID,
		DestinationWarehouseName: "Downtown Store Warehouse",
		Status:                   "dispatched",
		Notes:                    "Replenishment of fast-moving apparel",
		CreatedAt:                time.Now().Add(-6 * time.Hour),
		Items: []TransferItemDetail{
			{
				VariantID:          var1ID,
				SKU:                "TSHIRT-BLK-M",
				VariantName:        "Black / Medium",
				QuantityDispatched: decimal.NewFromInt(30),
				QuantityReceived:   decimal.Zero,
				UOMCode:            "pcs",
			},
		},
	}
}
