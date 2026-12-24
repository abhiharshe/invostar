package pos

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/invostar/invostar/internal/accounting"
	"github.com/invostar/invostar/pkg/authctx"
	"github.com/invostar/invostar/pkg/rbac"
	"github.com/invostar/invostar/pkg/response"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
)

// Handler manages cashier sessions, checkout processing, and offline sync.
type Handler struct {
	db             *pgxpool.Pool
	authMiddleware func(http.Handler) http.Handler

	// In-memory mock storage for standalone execution
	mockMu       sync.RWMutex
	mockSessions map[string]*CashierSessionDetail
	mockOrders   map[string]*POSOrderDetail
	mockSynced   map[string]bool // Idempotency tracker for sync_id
}

// NewHandler creates a new POS Handler.
func NewHandler(db *pgxpool.Pool, authMiddleware ...func(http.Handler) http.Handler) *Handler {
	var mw func(http.Handler) http.Handler
	if len(authMiddleware) > 0 {
		mw = authMiddleware[0]
	}
	h := &Handler{
		db:             db,
		authMiddleware: mw,
		mockSessions:   make(map[string]*CashierSessionDetail),
		mockOrders:     make(map[string]*POSOrderDetail),
		mockSynced:     make(map[string]bool),
	}
	h.seedMockSession()
	return h
}

// Routes mounts POS endpoints on Chi.
func (h *Handler) Routes() http.Handler {
	r := chi.NewRouter()

	if h.authMiddleware != nil {
		r.Use(h.authMiddleware)
	}
	r.Use(authctx.RequireOrganization)

	need := rbac.RequirePermission
	r.With(need(rbac.PosSessionOpen)).Post("/sessions/open", h.OpenSession)
	r.With(need(rbac.PosSessionClose)).Post("/sessions/close", h.CloseSession)
	r.With(need(rbac.PosSessionSafeDrop)).Post("/sessions/safe-drop", h.SafeDrop)
	r.With(need(rbac.PosCartView)).Get("/sessions/active", h.GetActiveSession)

	r.With(need(rbac.PosOrderCreate)).Post("/orders", h.CreateOrder)
	r.With(need(rbac.PosOrderView)).Get("/orders", h.ListOrders)
	r.With(need(rbac.PosOrderView)).Get("/orders/{id}", h.GetOrder)
	r.With(need(rbac.PosReturnProcess)).Post("/orders/{id}/return", h.CreateReturn)

	// Offline batch synchronization endpoint
	r.With(need(rbac.PosOrderCreate)).Post("/sync/batch", h.SyncBatch)

	return r
}

// CashierSessionDetail represents a register shift session.
type CashierSessionDetail struct {
	ID             uuid.UUID       `json:"id"`
	RegisterID     uuid.UUID       `json:"register_id"`
	RegisterName   string          `json:"register_name"`
	CashierID      uuid.UUID       `json:"cashier_id"`
	CashierName    string          `json:"cashier_name"`
	Status         string          `json:"status"` // 'open', 'closed'
	OpeningFloat   decimal.Decimal `json:"opening_float"`
	TotalCashSales decimal.Decimal `json:"total_cash_sales"`
	TotalCardSales decimal.Decimal `json:"total_card_sales"`
	TotalSafeDrops decimal.Decimal `json:"total_safe_drops"`
	TotalRefunds   decimal.Decimal `json:"total_cash_refunds"` // cash paid out of the drawer
	CountedCash    decimal.Decimal `json:"counted_cash"`
	Variance       decimal.Decimal `json:"variance"`
	OpenedAt       time.Time       `json:"opened_at"`
	ClosedAt       *time.Time      `json:"closed_at,omitempty"`
}

// OrderItemPayload represents a line item within a POS checkout.
type OrderItemPayload struct {
	VariantID        uuid.UUID       `json:"variant_id"`
	SKU              string          `json:"sku"`
	ProductName      string          `json:"product_name"`
	VariantName      string          `json:"variant_name,omitempty"`
	Quantity         decimal.Decimal `json:"quantity"`
	UOMCode          string          `json:"uom_code"`
	ConversionFactor decimal.Decimal `json:"conversion_factor"`
	UnitPrice        decimal.Decimal `json:"unit_price"`
	DiscountAmount   decimal.Decimal `json:"discount_amount"`
	TaxRate          decimal.Decimal `json:"tax_rate"` // e.g. 0.10 for 10% VAT
	TaxAmount        decimal.Decimal `json:"tax_amount"`
	LineTotal        decimal.Decimal `json:"line_total"`

	// Set on stored orders only, for returns.
	ID               *uuid.UUID       `json:"id,omitempty"`
	ReturnedQuantity *decimal.Decimal `json:"returned_quantity,omitempty"`
	ChargedTotal     *decimal.Decimal `json:"charged_total,omitempty"` // the line's share of what was paid
}

// PaymentPayload represents a tender slice in multi-tender payment.
type PaymentPayload struct {
	PaymentMethod string          `json:"payment_method"` // 'cash', 'card', 'qr_code', 'customer_credit'
	Amount        decimal.Decimal `json:"amount"`
	ReferenceCode string          `json:"reference_code,omitempty"`
}

// CreateOrderRequest represents POS counter checkout payload.
type CreateOrderRequest struct {
	RegisterID     uuid.UUID          `json:"register_id"`
	SessionID      uuid.UUID          `json:"session_id"`
	CustomerID     *uuid.UUID         `json:"customer_id,omitempty"`
	CustomerName   string             `json:"customer_name"`
	Items          []OrderItemPayload `json:"items"`
	Payments       []PaymentPayload   `json:"payments"`
	Subtotal       decimal.Decimal    `json:"subtotal"`
	TaxAmount      decimal.Decimal    `json:"tax_amount"`
	DiscountAmount decimal.Decimal    `json:"discount_amount"`
	TotalDue       decimal.Decimal    `json:"total_due"`
	SyncID         string             `json:"sync_id,omitempty"`        // For offline idempotency
	ReceiptNumber  string             `json:"receipt_number,omitempty"` // Offline receipt number, kept in the sync log
	CreatedAt      *time.Time         `json:"created_at,omitempty"`
}

// POSOrderDetail is the completed sale record returned to terminal for thermal receipt.
type POSOrderDetail struct {
	ID             uuid.UUID          `json:"id"`
	OrderNumber    string             `json:"order_number"`
	RegisterID     uuid.UUID          `json:"register_id"`
	RegisterCode   string             `json:"register_code"`
	CashierName    string             `json:"cashier_name"`
	CustomerName   string             `json:"customer_name"`
	Subtotal       decimal.Decimal    `json:"subtotal"`
	TaxAmount      decimal.Decimal    `json:"tax_amount"`
	DiscountAmount decimal.Decimal    `json:"discount_amount"`
	TotalDue       decimal.Decimal    `json:"total_due"`
	ChangeGiven    decimal.Decimal    `json:"change_given"`
	Items          []OrderItemPayload `json:"items"`
	Payments       []PaymentPayload   `json:"payments"`
	CreatedAt      time.Time          `json:"created_at"`
	ReceiptHash    string             `json:"receipt_hash"`
}

// OpenSessionRequest opens a cashier register shift.
type OpenSessionRequest struct {
	RegisterID   uuid.UUID       `json:"register_id"`
	OpeningFloat decimal.Decimal `json:"opening_float"`
	Notes        string          `json:"notes,omitempty"`
}

// CloseSessionRequest closes shift and submits counted cash.
type CloseSessionRequest struct {
	SessionID   uuid.UUID       `json:"session_id"`
	CountedCash decimal.Decimal `json:"counted_cash"`
	Notes       string          `json:"notes,omitempty"`
}

// SafeDropRequest records mid-shift cash drop to store safe.
type SafeDropRequest struct {
	SessionID uuid.UUID       `json:"session_id"`
	Amount    decimal.Decimal `json:"amount"`
	Reason    string          `json:"reason,omitempty"`
}

// BatchSyncRequest encapsulates offline queue payload.
type BatchSyncRequest struct {
	Orders []CreateOrderRequest `json:"orders"`
}

// OpenSession opens a new cashier session.
func (h *Handler) OpenSession(w http.ResponseWriter, r *http.Request) {
	var req OpenSessionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_JSON", "Malformed request body")
		return
	}
	if h.db != nil {
		h.openSessionDB(w, r, req)
		return
	}

	sessionID := uuid.New()
	newSession := &CashierSessionDetail{
		ID:           sessionID,
		RegisterID:   req.RegisterID,
		RegisterName: "Terminal 01 (Main Counter)",
		CashierID:    uuid.New(),
		CashierName:  "Alex Vance",
		Status:       "open",
		OpeningFloat: req.OpeningFloat,
		OpenedAt:     time.Now().UTC(),
	}

	h.mockMu.Lock()
	h.mockSessions[sessionID.String()] = newSession
	h.mockMu.Unlock()

	response.JSON(w, http.StatusCreated, newSession)
}

// CloseSession closes active shift, computes cash variance, and generates Z-Report.
func (h *Handler) CloseSession(w http.ResponseWriter, r *http.Request) {
	var req CloseSessionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_JSON", "Malformed request body")
		return
	}
	if h.db != nil {
		h.closeSessionDB(w, r, req)
		return
	}

	h.mockMu.Lock()
	defer h.mockMu.Unlock()

	session, found := h.mockSessions[req.SessionID.String()]
	if !found {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "Cashier session not found")
		return
	}

	expectedCash := session.OpeningFloat.Add(session.TotalCashSales).Sub(session.TotalSafeDrops)
	variance := req.CountedCash.Sub(expectedCash)
	now := time.Now().UTC()

	session.Status = "closed"
	session.CountedCash = req.CountedCash
	session.Variance = variance
	session.ClosedAt = &now

	response.JSON(w, http.StatusOK, session)
}

// SafeDrop registers mid-shift cash transfer from register drawer to vault.
func (h *Handler) SafeDrop(w http.ResponseWriter, r *http.Request) {
	var req SafeDropRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_JSON", "Malformed request body")
		return
	}
	if h.db != nil {
		h.safeDropDB(w, r, req)
		return
	}

	h.mockMu.Lock()
	defer h.mockMu.Unlock()

	session, found := h.mockSessions[req.SessionID.String()]
	if !found {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "Cashier session not found")
		return
	}

	session.TotalSafeDrops = session.TotalSafeDrops.Add(req.Amount)
	response.JSON(w, http.StatusOK, session)
}

// GetActiveSession returns the current active register shift.
func (h *Handler) GetActiveSession(w http.ResponseWriter, r *http.Request) {
	if h.db != nil {
		h.activeSessionDB(w, r)
		return
	}
	h.mockMu.RLock()
	defer h.mockMu.RUnlock()

	for _, s := range h.mockSessions {
		if s.Status == "open" {
			response.JSON(w, http.StatusOK, s)
			return
		}
	}

	response.Error(w, http.StatusNotFound, "NO_ACTIVE_SESSION", "No active cashier session found")
}

// ledger posts balanced journal entries for completed sales (stateless).
var ledger = accounting.NewService()

// CreateOrder finalizes a point-of-sale checkout order.
func (h *Handler) CreateOrder(w http.ResponseWriter, r *http.Request) {
	var req CreateOrderRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_JSON", "Malformed request body")
		return
	}

	if len(req.Items) == 0 {
		response.Error(w, http.StatusBadRequest, "EMPTY_CART", "Cart must contain at least one line item")
		return
	}
	if len(req.Payments) == 0 {
		response.Error(w, http.StatusBadRequest, "MISSING_PAYMENT", "Payment tender details are required")
		return
	}

	if h.db != nil {
		h.createOrderDB(w, r, req)
		return
	}

	// Idempotency check for synced/offline transactions
	if req.SyncID != "" {
		h.mockMu.RLock()
		if h.mockSynced[req.SyncID] {
			h.mockMu.RUnlock()
			response.JSON(w, http.StatusOK, map[string]string{
				"message": "Transaction already synchronized",
				"sync_id": req.SyncID,
			})
			return
		}
		h.mockMu.RUnlock()
	}

	orderID := uuid.New()
	orderNumber := fmt.Sprintf("POS-%s-%04d", time.Now().Format("20060102"), time.Now().UnixNano()%10000)
	customerName := strings.TrimSpace(req.CustomerName)
	if customerName == "" {
		customerName = "Guest / Walk-In Customer"
	}

	// Compute change given
	var totalPaid decimal.Decimal
	var cashPaid decimal.Decimal
	for _, p := range req.Payments {
		totalPaid = totalPaid.Add(p.Amount)
		if p.PaymentMethod == "cash" {
			cashPaid = cashPaid.Add(p.Amount)
		}
	}
	changeGiven := decimal.Zero
	if totalPaid.GreaterThan(req.TotalDue) {
		changeGiven = totalPaid.Sub(req.TotalDue)
	}

	createdAt := time.Now().UTC()
	if req.CreatedAt != nil {
		createdAt = *req.CreatedAt
	}

	receiptHash := fmt.Sprintf("HASH-%x", time.Now().UnixNano())
	orderRecord := &POSOrderDetail{
		ID:             orderID,
		OrderNumber:    orderNumber,
		RegisterID:     req.RegisterID,
		RegisterCode:   "REG-01",
		CashierName:    "Alex Vance",
		CustomerName:   customerName,
		Subtotal:       req.Subtotal,
		TaxAmount:      req.TaxAmount,
		DiscountAmount: req.DiscountAmount,
		TotalDue:       req.TotalDue,
		ChangeGiven:    changeGiven,
		Items:          req.Items,
		Payments:       req.Payments,
		CreatedAt:      createdAt,
		ReceiptHash:    receiptHash,
	}

	h.mockMu.Lock()
	h.mockOrders[orderID.String()] = orderRecord
	if req.SyncID != "" {
		h.mockSynced[req.SyncID] = true
	}

	// Update running cash session totals
	for _, s := range h.mockSessions {
		if s.Status == "open" {
			s.TotalCashSales = s.TotalCashSales.Add(cashPaid.Sub(changeGiven))
			s.TotalCardSales = s.TotalCardSales.Add(totalPaid.Sub(cashPaid))
		}
	}
	h.mockMu.Unlock()

	response.JSON(w, http.StatusCreated, orderRecord)
}

// GetOrder returns receipt details by ID.
func (h *Handler) GetOrder(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")

	if h.db != nil {
		orderID, err := uuid.Parse(idStr)
		if err != nil {
			response.Error(w, http.StatusBadRequest, "INVALID_ID", "Invalid order id")
			return
		}
		h.getOrderDB(w, r, orderID)
		return
	}

	h.mockMu.RLock()
	order, found := h.mockOrders[idStr]
	h.mockMu.RUnlock()

	if !found {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "Order receipt not found")
		return
	}

	response.JSON(w, http.StatusOK, order)
}

// SyncBatch processes an array of queued offline POS orders.
func (h *Handler) SyncBatch(w http.ResponseWriter, r *http.Request) {
	var req BatchSyncRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_JSON", "Malformed request body")
		return
	}
	if h.db != nil {
		h.syncBatchDB(w, r, req)
		return
	}

	processedCount := 0
	for _, o := range req.Orders {
		h.mockMu.Lock()
		if o.SyncID != "" && h.mockSynced[o.SyncID] {
			h.mockMu.Unlock()
			continue
		}
		if o.SyncID != "" {
			h.mockSynced[o.SyncID] = true
		}
		h.mockMu.Unlock()
		processedCount++
	}

	response.JSON(w, http.StatusOK, map[string]interface{}{
		"success":         true,
		"processed_count": processedCount,
		"total_received":  len(req.Orders),
		"synced_at":       time.Now().UTC(),
	})
}

func (h *Handler) seedMockSession() {
	sessID := uuid.MustParse("00000000-0000-0000-0000-000000000010")
	h.mockSessions[sessID.String()] = &CashierSessionDetail{
		ID:             sessID,
		RegisterID:     uuid.MustParse("00000000-0000-0000-0000-000000000001"),
		RegisterName:   "Terminal 01 (Main Counter)",
		CashierID:      uuid.MustParse("11111111-1111-1111-1111-111111111111"),
		CashierName:    "Alex Vance",
		Status:         "open",
		OpeningFloat:   decimal.NewFromInt(150),
		TotalCashSales: decimal.NewFromFloat(420.50),
		TotalCardSales: decimal.NewFromFloat(680.00),
		TotalSafeDrops: decimal.NewFromInt(200),
		CountedCash:    decimal.Zero,
		Variance:       decimal.Zero,
		OpenedAt:       time.Now().Add(-4 * time.Hour),
	}
}
