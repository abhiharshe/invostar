package procurement

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/invostar/invostar/internal/accounting"
	"github.com/invostar/invostar/internal/inventory"
	"github.com/invostar/invostar/pkg/authctx"
	"github.com/invostar/invostar/pkg/rbac"
	"github.com/invostar/invostar/pkg/response"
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

// PurchaseOrder represents a commercial purchase agreement with a supplier.
type PurchaseOrder struct {
	ID                   uuid.UUID           `json:"id"`
	OrganizationID       uuid.UUID           `json:"organization_id"`
	VendorID             uuid.UUID           `json:"vendor_id"`
	VendorName           string              `json:"vendor_name"`
	WarehouseID          uuid.UUID           `json:"warehouse_id"`
	PONumber             string              `json:"po_number"`
	ExpectedDeliveryDate *time.Time          `json:"expected_delivery_date,omitempty"`
	SubtotalAmount       decimal.Decimal     `json:"subtotal_amount"`
	TaxAmount            decimal.Decimal     `json:"tax_amount"`
	TotalAmount          decimal.Decimal     `json:"total_amount"`
	CurrencyCode         string              `json:"currency_code"`
	ExchangeRate         decimal.Decimal     `json:"exchange_rate"`
	Status               string              `json:"status"` // draft, approved, partially_received, received, cancelled
	Items                []PurchaseOrderItem `json:"items"`
	CreatedAt            time.Time           `json:"created_at"`
}

// PurchaseOrderItem represents a line item within a purchase order.
type PurchaseOrderItem struct {
	ID                  uuid.UUID       `json:"id"`
	PurchaseOrderID     uuid.UUID       `json:"purchase_order_id"`
	VariantID           uuid.UUID       `json:"variant_id"`
	SKU                 string          `json:"sku"`
	ProductName         string          `json:"product_name"`
	UOMID               uuid.UUID       `json:"uom_id"`
	UOMCode             string          `json:"uom_code"`
	UOMConversionFactor decimal.Decimal `json:"uom_conversion_factor"`
	QuantityOrdered     decimal.Decimal `json:"quantity_ordered"`
	QuantityReceived    decimal.Decimal `json:"quantity_received"`
	UnitCost            decimal.Decimal `json:"unit_cost"`
	LineTotal           decimal.Decimal `json:"line_total"`
}

// GoodsReceivedNote (GRN) represents physical inventory delivery intake.
type GoodsReceivedNote struct {
	ID                 uuid.UUID       `json:"id"`
	OrganizationID     uuid.UUID       `json:"organization_id"`
	PurchaseOrderID    uuid.UUID       `json:"purchase_order_id"`
	WarehouseID        uuid.UUID       `json:"warehouse_id"`
	GRNNumber          string          `json:"grn_number"`
	VendorName         string          `json:"vendor_name,omitempty"`
	// The purchase order's: landed costs are entered in its currency.
	CurrencyCode       string          `json:"currency_code,omitempty"`
	ExchangeRate       decimal.Decimal `json:"exchange_rate"`
	LandedCostFreight  decimal.Decimal `json:"landed_cost_freight"`
	LandedCostCustoms  decimal.Decimal `json:"landed_cost_customs"`
	Status             string          `json:"status"` // verified
	ReceivedAt         time.Time       `json:"received_at"`
	Items              []GRNItem       `json:"items"`
}

// GRNItem represents an individual received item with landed cost valuation.
type GRNItem struct {
	ID                   uuid.UUID       `json:"id"`
	GRNID                uuid.UUID       `json:"grn_id"`
	VariantID            uuid.UUID       `json:"variant_id"`
	SKU                  string          `json:"sku"`
	ProductName          string          `json:"product_name"`
	UOMID                uuid.UUID       `json:"uom_id"`
	UOMCode              string          `json:"uom_code"`
	UOMConversionFactor  decimal.Decimal `json:"uom_conversion_factor"`
	QuantityReceived     decimal.Decimal `json:"quantity_received"`
	QuantityRejected     decimal.Decimal `json:"quantity_rejected"`
	RejectionReason      string          `json:"rejection_reason,omitempty"`
	BaseQuantityReceived decimal.Decimal `json:"base_quantity_received"`
	BatchNumber          string          `json:"batch_number,omitempty"`
	ExpiryDate           *time.Time      `json:"expiry_date,omitempty"`
	BaseUnitCost         decimal.Decimal `json:"base_unit_cost"`
	AllocatedLandedCost  decimal.Decimal `json:"allocated_landed_cost"`
	UnitCostFinal        decimal.Decimal `json:"unit_cost_final"` // BaseUnitCost + (AllocatedLandedCost / QuantityReceived)
}

// VendorBill represents Accounts Payable liability.
type VendorBill struct {
	ID              uuid.UUID           `json:"id"`
	OrganizationID  uuid.UUID           `json:"organization_id"`
	VendorID        uuid.UUID           `json:"vendor_id"`
	VendorName      string              `json:"vendor_name"`
	PurchaseOrderID *uuid.UUID          `json:"purchase_order_id,omitempty"`
	BillNumber      string              `json:"bill_number"`
	DueDate         time.Time           `json:"due_date"`
	TotalAmount     decimal.Decimal     `json:"total_amount"`
	PaidAmount      decimal.Decimal     `json:"paid_amount"`
	BalanceDue      decimal.Decimal     `json:"balance_due"`
	CurrencyCode    string              `json:"currency_code"`
	ExchangeRate    decimal.Decimal     `json:"exchange_rate"`
	Status          string              `json:"status"` // unpaid, partially_paid, paid
	IsFlagged       bool                `json:"is_flagged"`
	VarianceNotes   string              `json:"variance_notes,omitempty"`
	Payments        []VendorBillPayment `json:"payments,omitempty"`
	CreatedAt       time.Time           `json:"created_at"`
}

// VendorBillPayment represents cash disbursement to supplier.
type VendorBillPayment struct {
	ID            uuid.UUID       `json:"id"`
	VendorBillID  uuid.UUID       `json:"vendor_bill_id"`
	PaymentNumber string          `json:"payment_number"`
	PaymentDate   time.Time       `json:"payment_date"`
	Amount        decimal.Decimal `json:"amount"`
	PaymentMethod string          `json:"payment_method"` // bank_transfer, cheque
	ReferenceCode string          `json:"reference_code,omitempty"`
	Notes         string          `json:"notes,omitempty"`
}

// DebitNote represents purchase returns or vendor disputes.
type DebitNote struct {
	ID              uuid.UUID       `json:"id"`
	OrganizationID  uuid.UUID       `json:"organization_id"`
	VendorBillID    uuid.UUID       `json:"vendor_bill_id"`
	VendorID        uuid.UUID       `json:"vendor_id"`
	VendorName      string          `json:"vendor_name"`
	DebitNoteNumber string          `json:"debit_note_number"`
	CurrencyCode    string          `json:"currency_code,omitempty"` // the bill's
	TotalAmount     decimal.Decimal `json:"total_amount"`
	Reason          string          `json:"reason"`
	Status          string          `json:"status"` // issued, applied_to_bill, refunded
	CreatedAt       time.Time       `json:"created_at"`
}

// DTO Requests
type CreatePORequest struct {
	VendorID             uuid.UUID          `json:"vendor_id"`
	VendorName           string             `json:"vendor_name"`
	WarehouseID          uuid.UUID          `json:"warehouse_id"`
	ExpectedDeliveryDays int                `json:"expected_delivery_days"`
	CurrencyCode         string             `json:"currency_code,omitempty"`
	ExchangeRate         decimal.Decimal    `json:"exchange_rate,omitempty"`
	Status               string             `json:"status,omitempty"`
	Items                []CreatePOLineItem `json:"items"`
}

type CreatePOLineItem struct {
	VariantID           uuid.UUID       `json:"variant_id"`
	SKU                 string          `json:"sku"`
	ProductName         string          `json:"product_name"`
	UOMID               uuid.UUID       `json:"uom_id"`
	UOMCode             string          `json:"uom_code"`
	UOMConversionFactor decimal.Decimal `json:"uom_conversion_factor"`
	QuantityOrdered     decimal.Decimal `json:"quantity_ordered"`
	UnitCost            decimal.Decimal `json:"unit_cost"`
}

type ReceiveGRNRequest struct {
	LandedCostFreight decimal.Decimal     `json:"landed_cost_freight"`
	LandedCostCustoms decimal.Decimal     `json:"landed_cost_customs"`
	Items             []ReceiveGRNLineItem `json:"items"`
}

type ReceiveGRNLineItem struct {
	VariantID        uuid.UUID       `json:"variant_id"`
	QuantityReceived decimal.Decimal `json:"quantity_received"`
	QuantityRejected decimal.Decimal `json:"quantity_rejected"`
	RejectionReason  string          `json:"rejection_reason,omitempty"`
	BatchNumber      string          `json:"batch_number,omitempty"`
	ExpiryDate       string          `json:"expiry_date,omitempty"`
}

type CreateVendorBillRequest struct {
	PurchaseOrderID  *uuid.UUID             `json:"purchase_order_id,omitempty"`
	VendorID         uuid.UUID              `json:"vendor_id"`
	VendorName       string                 `json:"vendor_name"`
	BillNumber       string                 `json:"bill_number"`
	PaymentTermsDays int                    `json:"payment_terms_days"`
	TotalAmount      decimal.Decimal        `json:"total_amount"`
	CurrencyCode     string                 `json:"currency_code,omitempty"`
	ExchangeRate     decimal.Decimal        `json:"exchange_rate,omitempty"`
	BilledItems      []VendorBillBilledItem `json:"billed_items"`
}

type VendorBillBilledItem struct {
	VariantID uuid.UUID       `json:"variant_id"`
	Quantity  decimal.Decimal `json:"quantity"`
	UnitPrice decimal.Decimal `json:"unit_price"`
}

type RecordVendorPaymentRequest struct {
	Amount        decimal.Decimal `json:"amount"`
	PaymentMethod string          `json:"payment_method"`
	ReferenceCode string          `json:"reference_code,omitempty"`
	Notes         string          `json:"notes,omitempty"`
	ExchangeRate  decimal.Decimal `json:"exchange_rate,omitempty"`
}

type CreateDebitNoteRequest struct {
	TotalAmount       decimal.Decimal `json:"total_amount"`
	Reason            string          `json:"reason"`
	AllocateToBill    bool            `json:"allocate_to_bill"`
}

// Handler manages procurement operations.
type Handler struct {
	db              *pgxpool.Pool
	authMiddleware  func(http.Handler) http.Handler
	mockMu          sync.RWMutex
	mockPOs         map[string]*PurchaseOrder
	mockGRNs        map[string]*GoodsReceivedNote
	mockVendorBills map[string]*VendorBill
	mockDebitNotes  map[string]*DebitNote
}

// NewHandler constructs the procurement handler.
func NewHandler(db *pgxpool.Pool, authMiddleware ...func(http.Handler) http.Handler) *Handler {
	var mw func(http.Handler) http.Handler
	if len(authMiddleware) > 0 {
		mw = authMiddleware[0]
	}
	h := &Handler{
		db:              db,
		authMiddleware:  mw,
		mockPOs:         make(map[string]*PurchaseOrder),
		mockGRNs:        make(map[string]*GoodsReceivedNote),
		mockVendorBills: make(map[string]*VendorBill),
		mockDebitNotes:  make(map[string]*DebitNote),
	}
	h.seedSampleData()
	return h
}

func (h *Handler) seedSampleData() {
	orgID := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	vendorID := uuid.MustParse("c2000000-0000-0000-0000-000000000001")
	whID := uuid.MustParse("a1000000-0000-0000-0000-000000000001")
	poID := uuid.MustParse("b2000000-0000-0000-0000-000000000001")

	deliveryDate := time.Now().AddDate(0, 0, 7)
	po := &PurchaseOrder{
		ID:                   poID,
		OrganizationID:       orgID,
		VendorID:             vendorID,
		VendorName:           "Highland Fabrics & Apparel Mills",
		WarehouseID:          whID,
		PONumber:             "PO-2026-0001",
		ExpectedDeliveryDate: &deliveryDate,
		SubtotalAmount:       decimal.NewFromFloat(8000.00),
		TaxAmount:            decimal.NewFromFloat(800.00),
		TotalAmount:          decimal.NewFromFloat(8800.00),
		Status:               "approved",
		CreatedAt:            time.Now().AddDate(0, 0, -5),
		Items: []PurchaseOrderItem{
			{
				ID:                  uuid.New(),
				PurchaseOrderID:     poID,
				VariantID:           uuid.MustParse("f1000000-0000-0000-0000-000000000001"),
				SKU:                 "AP-TEE-BLK-XL",
				ProductName:         "Classic Crewneck Tee - XL (Raw Mills Supply)",
				UOMID:               uuid.MustParse("d1000000-0000-0000-0000-000000000004"),
				UOMCode:             "CTN",
				UOMConversionFactor: decimal.NewFromInt(144),
				QuantityOrdered:     decimal.NewFromInt(50),
				QuantityReceived:    decimal.Zero,
				UnitCost:            decimal.NewFromFloat(160.00),
				LineTotal:           decimal.NewFromFloat(8000.00),
			},
		},
	}
	h.mockPOs[po.ID.String()] = po

	// Seed Sample Vendor Bill
	billID := uuid.MustParse("e2000000-0000-0000-0000-000000000001")
	h.mockVendorBills[billID.String()] = &VendorBill{
		ID:              billID,
		OrganizationID:  orgID,
		VendorID:        vendorID,
		VendorName:      "Highland Fabrics & Apparel Mills",
		PurchaseOrderID: &poID,
		BillNumber:      "BILL-2026-8819",
		DueDate:         time.Now().AddDate(0, 0, 30),
		TotalAmount:     decimal.NewFromFloat(8800.00),
		PaidAmount:      decimal.NewFromFloat(4000.00),
		BalanceDue:      decimal.NewFromFloat(4800.00),
		Status:          "partially_paid",
		IsFlagged:       false,
		CreatedAt:       time.Now().AddDate(0, 0, -2),
	}
}

// Routes mounts the procurement endpoints.
func (h *Handler) Routes() chi.Router {
	r := chi.NewRouter()

	if h.authMiddleware != nil {
		r.Use(h.authMiddleware)
	}
	r.Use(authctx.RequireOrganization)

	need := rbac.RequirePermission

	r.With(need(rbac.ProcurementPoView)).Get("/purchase-orders", h.ListPurchaseOrders)
	r.With(need(rbac.ProcurementPoCreate)).Post("/purchase-orders", h.CreatePurchaseOrder)
	r.With(need(rbac.ProcurementPoCreate)).Post("/purchase-orders/auto-reorder", h.AutoReorderDraftPOs)
	r.With(need(rbac.ProcurementPoView)).Get("/purchase-orders/{id}", h.GetPurchaseOrder)
	r.With(need(rbac.ProcurementPoCreate)).Put("/purchase-orders/{id}", h.UpdatePurchaseOrder)
	r.With(need(rbac.ProcurementPoApprove)).Patch("/purchase-orders/{id}/status", h.UpdatePOStatus)
	r.With(need(rbac.ProcurementGrnCreate)).Post("/purchase-orders/{id}/grn", h.ReceiveGRN)

	r.With(need(rbac.ProcurementGrnView)).Get("/grns", h.ListGRNs)

	r.With(need(rbac.ProcurementBillView)).Get("/vendor-bills", h.ListVendorBills)
	r.With(need(rbac.ProcurementBillRecord)).Post("/vendor-bills", h.CreateVendorBill)
	r.With(need(rbac.ProcurementBillRecord)).Post("/vendor-bills/{id}/payments", h.RecordVendorPayment)
	r.With(need(rbac.ProcurementDebitNoteCreate)).Post("/vendor-bills/{id}/debit-notes", h.CreateDebitNote)

	r.With(need(rbac.ProcurementBillView)).Get("/debit-notes", h.ListDebitNotes)
	r.With(need(rbac.ProcurementVendorView)).Get("/vendors", h.ListVendors)
	r.With(need(rbac.ProcurementVendorManage)).Post("/vendors", h.CreateVendor)
	r.With(need(rbac.ProcurementVendorManage)).Put("/vendors/{id}", h.UpdateVendor)
	r.With(need(rbac.ProcurementVendorManage)).Delete("/vendors/{id}", h.DeactivateVendor)

	return r
}

// Vendor represents a supplier record for dropdowns and purchasing.
type Vendor struct {
	ID               uuid.UUID `json:"id"`
	OrganizationID   uuid.UUID `json:"organization_id"`
	Name             string    `json:"name"`
	ContactPerson    string    `json:"contact_person,omitempty"`
	Phone            string    `json:"phone,omitempty"`
	Email            string    `json:"email,omitempty"`
	TaxID            string    `json:"tax_id,omitempty"`
	PaymentTermsDays int       `json:"payment_terms_days"`
	Address          string    `json:"address,omitempty"`
	IsActive         bool      `json:"is_active"`
}

// ListVendors returns suppliers registered for the organization.
func (h *Handler) ListVendors(w http.ResponseWriter, r *http.Request) {
	if h.db != nil {
		orgID := getOrganizationID(r)
		rows, err := h.db.Query(r.Context(), `
			SELECT id, organization_id, name, COALESCE(contact_person, ''), COALESCE(phone, ''),
			       COALESCE(email, ''), COALESCE(tax_id, ''), payment_terms_days,
			       COALESCE(address->>'text', ''), is_active
			FROM vendors
			WHERE organization_id = $1
			ORDER BY name ASC
		`, orgID)
		if err == nil {
			defer rows.Close()
			var list []Vendor
			for rows.Next() {
				var v Vendor
				if err := rows.Scan(&v.ID, &v.OrganizationID, &v.Name, &v.ContactPerson, &v.Phone, &v.Email, &v.TaxID, &v.PaymentTermsDays, &v.Address, &v.IsActive); err == nil {
					list = append(list, v)
				}
			}
			if list == nil {
				list = []Vendor{}
			}
			response.JSON(w, http.StatusOK, list)
			return
		}
	}

	list := []Vendor{
		{ID: uuid.MustParse("00000000-0000-0000-0000-000000000001"), Name: "Highland Fabrics & Apparel Mills", PaymentTermsDays: 30, IsActive: true},
		{ID: uuid.MustParse("00000000-0000-0000-0000-000000000002"), Name: "Artisan Gourmet Supply Co.", PaymentTermsDays: 15, IsActive: true},
		{ID: uuid.MustParse("00000000-0000-0000-0000-000000000003"), Name: "Pacific Freight Logistix", PaymentTermsDays: 30, IsActive: true},
	}
	response.JSON(w, http.StatusOK, list)
}

// ListPurchaseOrders returns all purchase orders.
func (h *Handler) ListPurchaseOrders(w http.ResponseWriter, r *http.Request) {
	if h.db != nil {
		orgID := getOrganizationID(r)
		statusFilter := r.URL.Query().Get("status")
		vendorFilter := r.URL.Query().Get("vendor_id")
		warehouseFilter := r.URL.Query().Get("warehouse_id")

		query := `
			SELECT po.id, po.organization_id, po.vendor_id, COALESCE(v.name, 'Vendor') as vendor_name,
			       po.warehouse_id, po.po_number, po.expected_delivery_date, po.subtotal_amount,
			       po.tax_amount, po.total_amount, po.currency_code, po.exchange_rate,
			       po.status, po.created_at
			FROM purchase_orders po
			LEFT JOIN vendors v ON v.id = po.vendor_id
			WHERE po.organization_id = $1
		`
		args := []interface{}{orgID}
		argIdx := 2

		if statusFilter != "" {
			query += fmt.Sprintf(" AND po.status = $%d", argIdx)
			args = append(args, statusFilter)
			argIdx++
		}
		if vendorFilter != "" {
			if vUUID, err := uuid.Parse(vendorFilter); err == nil {
				query += fmt.Sprintf(" AND po.vendor_id = $%d", argIdx)
				args = append(args, vUUID)
				argIdx++
			}
		}
		if warehouseFilter != "" {
			if whUUID, err := uuid.Parse(warehouseFilter); err == nil {
				query += fmt.Sprintf(" AND po.warehouse_id = $%d", argIdx)
				args = append(args, whUUID)
				argIdx++
			}
		}

		query += " ORDER BY po.created_at DESC"

		rows, err := h.db.Query(r.Context(), query, args...)
		if err != nil {
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to query purchase orders")
			return
		}
		defer rows.Close()

		orders := make([]*PurchaseOrder, 0)
		for rows.Next() {
			var po PurchaseOrder
			var expectedDelivery *time.Time
			err := rows.Scan(
				&po.ID, &po.OrganizationID, &po.VendorID, &po.VendorName,
				&po.WarehouseID, &po.PONumber, &expectedDelivery, &po.SubtotalAmount,
				&po.TaxAmount, &po.TotalAmount, &po.CurrencyCode, &po.ExchangeRate,
				&po.Status, &po.CreatedAt,
			)
			if err != nil {
				response.Error(w, http.StatusInternalServerError, "SCAN_ERROR", "Failed to scan purchase order")
				return
			}
			po.ExpectedDeliveryDate = expectedDelivery
			po.Items = []PurchaseOrderItem{}
			orders = append(orders, &po)
		}
		response.JSON(w, http.StatusOK, orders)
		return
	}

	h.mockMu.RLock()
	defer h.mockMu.RUnlock()

	list := make([]*PurchaseOrder, 0, len(h.mockPOs))
	for _, po := range h.mockPOs {
		list = append(list, po)
	}

	response.JSON(w, http.StatusOK, list)
}

// CreatePurchaseOrder registers a new PO to a vendor.
func (h *Handler) CreatePurchaseOrder(w http.ResponseWriter, r *http.Request) {
	var req CreatePORequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_JSON", "Malformed request body")
		return
	}

	if len(req.Items) == 0 {
		response.Error(w, http.StatusBadRequest, "EMPTY_ITEMS", "PO must have at least one line item")
		return
	}

	if h.db != nil {
		orgID := getOrganizationID(r)
		ctx := r.Context()

		tx, err := h.db.Begin(ctx)
		if err != nil {
			response.Error(w, http.StatusInternalServerError, "TX_ERROR", "Failed to start database transaction")
			return
		}
		defer tx.Rollback(ctx)

		if req.VendorID == uuid.Nil {
			_ = tx.QueryRow(ctx, `SELECT id FROM vendors WHERE organization_id = $1 LIMIT 1`, orgID).Scan(&req.VendorID)
			if req.VendorID == uuid.Nil {
				_ = tx.QueryRow(ctx, `SELECT id FROM vendors LIMIT 1`).Scan(&req.VendorID)
			}
		}
		if req.WarehouseID == uuid.Nil {
			_ = tx.QueryRow(ctx, `SELECT id FROM warehouses WHERE organization_id = $1 AND is_active = TRUE ORDER BY created_at ASC LIMIT 1`, orgID).Scan(&req.WarehouseID)
			if req.WarehouseID == uuid.Nil {
				_ = tx.QueryRow(ctx, `SELECT id FROM warehouses LIMIT 1`).Scan(&req.WarehouseID)
			}
		}

		seq, err := accounting.NextDocumentSequenceTx(ctx, tx, orgID, "purchase_order")
		if err != nil {
			slog.Error("allocating PO sequence", "error", err)
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to allocate purchase order number")
			return
		}
		poNumber := fmt.Sprintf("PO-%s-%04d-%s", time.Now().Format("20060102"), seq, strings.ToUpper(uuid.New().String()[:4]))

		poID := uuid.New()
		subtotal := decimal.Zero
		items := make([]PurchaseOrderItem, len(req.Items))

		for i, it := range req.Items {
			if it.VariantID == uuid.Nil {
				_ = tx.QueryRow(ctx, `SELECT id FROM product_variants LIMIT 1`).Scan(&it.VariantID)
			}
			if it.UOMID == uuid.Nil {
				_ = tx.QueryRow(ctx, `SELECT id FROM uoms LIMIT 1`).Scan(&it.UOMID)
			}
			lineTotal := it.UnitCost.Mul(it.QuantityOrdered)
			subtotal = subtotal.Add(lineTotal)

			convFactor := it.UOMConversionFactor
			if convFactor.LessThanOrEqual(decimal.Zero) {
				convFactor = decimal.NewFromInt(1)
			}

			items[i] = PurchaseOrderItem{
				ID:                  uuid.New(),
				PurchaseOrderID:     poID,
				VariantID:           it.VariantID,
				SKU:                 it.SKU,
				ProductName:         it.ProductName,
				UOMID:               it.UOMID,
				UOMCode:             it.UOMCode,
				UOMConversionFactor: convFactor,
				QuantityOrdered:     it.QuantityOrdered,
				QuantityReceived:    decimal.Zero,
				UnitCost:            it.UnitCost,
				LineTotal:           lineTotal,
			}
		}

		tax := subtotal.Mul(decimal.NewFromFloat(0.10)) // standard 10%
		total := subtotal.Add(tax)

		var deliveryDate *time.Time
		if req.ExpectedDeliveryDays > 0 {
			d := time.Now().AddDate(0, 0, req.ExpectedDeliveryDays)
			deliveryDate = &d
		}

		initialStatus := "approved"
		if req.Status != "" {
			if req.Status != "draft" && req.Status != "approved" {
				response.Error(w, http.StatusBadRequest, "INVALID_STATUS", "Initial PO status must be draft or approved")
				return
			}
			initialStatus = req.Status
		}

		currencyCode := strings.ToUpper(strings.TrimSpace(req.CurrencyCode))
		if currencyCode == "" {
			base, baseErr := accounting.BaseCurrency(ctx, tx, orgID)
			if baseErr != nil {
				slog.Error("loading purchase order currency", "error", baseErr, "organization_id", orgID)
				response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to load the organization currency")
				return
			}
			currencyCode = base
		}
		exchangeRate := req.ExchangeRate
		if exchangeRate.LessThanOrEqual(decimal.Zero) {
			exchangeRate = decimal.NewFromInt(1)
		}
		exchangeRate = exchangeRate.Round(6)

		_, err = tx.Exec(ctx, `
			INSERT INTO purchase_orders (
				id, organization_id, vendor_id, warehouse_id, po_number,
				expected_delivery_date, subtotal_amount, tax_amount, total_amount,
				currency_code, exchange_rate, status, created_at
			) VALUES (
				$1, $2, $3, $4, $5,
				$6, $7, $8, $9,
				$10, $11, $12, NOW()
			)
		`, poID, orgID, req.VendorID, req.WarehouseID, poNumber,
		   deliveryDate, subtotal, tax, total, currencyCode, exchangeRate, initialStatus)
		if err != nil {
			slog.Error("inserting purchase order", "error", err)
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to insert purchase order")
			return
		}

		for _, it := range items {
			_, err = tx.Exec(ctx, `
				INSERT INTO purchase_order_items (
					id, purchase_order_id, variant_id, uom_id, uom_conversion_factor,
					quantity_ordered, quantity_received, unit_cost, line_total, created_at
				) VALUES (
					$1, $2, $3, $4, $5,
					$6, $7, $8, $9, NOW()
				)
			`, it.ID, poID, it.VariantID, it.UOMID, it.UOMConversionFactor,
			   it.QuantityOrdered, decimal.Zero, it.UnitCost, it.LineTotal)
			if err != nil {
				slog.Error("inserting PO line item", "error", err)
				response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to insert PO line item")
				return
			}
		}

		if err := tx.Commit(ctx); err != nil {
			response.Error(w, http.StatusInternalServerError, "COMMIT_ERROR", "Failed to commit PO transaction")
			return
		}

		var vendorName string
		_ = h.db.QueryRow(ctx, `SELECT name FROM vendors WHERE id = $1`, req.VendorID).Scan(&vendorName)
		if vendorName == "" {
			vendorName = req.VendorName
		}

		po := &PurchaseOrder{
			ID:                   poID,
			OrganizationID:       orgID,
			VendorID:             req.VendorID,
			VendorName:           vendorName,
			WarehouseID:          req.WarehouseID,
			PONumber:             poNumber,
			ExpectedDeliveryDate: deliveryDate,
			SubtotalAmount:       subtotal,
			TaxAmount:            tax,
			TotalAmount:          total,
			CurrencyCode:         currencyCode,
			ExchangeRate:         exchangeRate,
			Status:               initialStatus,
			Items:                items,
			CreatedAt:            time.Now().UTC(),
		}

		response.JSON(w, http.StatusCreated, po)
		return
	}

	poID := uuid.New()
	subtotal := decimal.Zero
	items := make([]PurchaseOrderItem, len(req.Items))

	for i, it := range req.Items {
		lineTotal := it.UnitCost.Mul(it.QuantityOrdered)
		subtotal = subtotal.Add(lineTotal)

		items[i] = PurchaseOrderItem{
			ID:                  uuid.New(),
			PurchaseOrderID:     poID,
			VariantID:           it.VariantID,
			SKU:                 it.SKU,
			ProductName:         it.ProductName,
			UOMID:               it.UOMID,
			UOMCode:             it.UOMCode,
			UOMConversionFactor: it.UOMConversionFactor,
			QuantityOrdered:     it.QuantityOrdered,
			QuantityReceived:    decimal.Zero,
			UnitCost:            it.UnitCost,
			LineTotal:           lineTotal,
		}
	}

	tax := subtotal.Mul(decimal.NewFromFloat(0.10)) // standard 10%
	total := subtotal.Add(tax)

	var deliveryDate *time.Time
	if req.ExpectedDeliveryDays > 0 {
		d := time.Now().AddDate(0, 0, req.ExpectedDeliveryDays)
		deliveryDate = &d
	}

	po := &PurchaseOrder{
		ID:                   poID,
		OrganizationID:       uuid.MustParse("00000000-0000-0000-0000-000000000001"),
		VendorID:             req.VendorID,
		VendorName:           req.VendorName,
		WarehouseID:          req.WarehouseID,
		PONumber:             fmt.Sprintf("PO-%s-%04d", time.Now().Format("20060102"), len(h.mockPOs)+1),
		ExpectedDeliveryDate: deliveryDate,
		SubtotalAmount:       subtotal,
		TaxAmount:            tax,
		TotalAmount:          total,
		Status:               "approved",
		Items:                items,
		CreatedAt:            time.Now().UTC(),
	}

	h.mockMu.Lock()
	h.mockPOs[po.ID.String()] = po
	h.mockMu.Unlock()

	response.JSON(w, http.StatusCreated, po)
}

// GetPurchaseOrder returns PO details.
func (h *Handler) GetPurchaseOrder(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")

	if h.db != nil {
		poID, err := uuid.Parse(idStr)
		if err != nil {
			response.Error(w, http.StatusBadRequest, "INVALID_ID", "Invalid PO ID format")
			return
		}

		orgID := getOrganizationID(r)
		ctx := r.Context()

		var po PurchaseOrder
		var expectedDelivery *time.Time
		err = h.db.QueryRow(ctx, `
			SELECT po.id, po.organization_id, po.vendor_id, COALESCE(v.name, 'Vendor') as vendor_name,
			       po.warehouse_id, po.po_number, po.expected_delivery_date, po.subtotal_amount,
			       po.tax_amount, po.total_amount, po.currency_code, po.exchange_rate,
			       po.status, po.created_at
			FROM purchase_orders po
			LEFT JOIN vendors v ON v.id = po.vendor_id
			WHERE po.id = $1 AND po.organization_id = $2
		`, poID, orgID).Scan(
			&po.ID, &po.OrganizationID, &po.VendorID, &po.VendorName,
			&po.WarehouseID, &po.PONumber, &expectedDelivery, &po.SubtotalAmount,
			&po.TaxAmount, &po.TotalAmount, &po.CurrencyCode, &po.ExchangeRate,
			&po.Status, &po.CreatedAt,
		)
		if err != nil {
			response.Error(w, http.StatusNotFound, "NOT_FOUND", "Purchase order not found")
			return
		}
		po.ExpectedDeliveryDate = expectedDelivery

		// Query items
		rows, err := h.db.Query(ctx, `
			SELECT poi.id, poi.purchase_order_id, poi.variant_id, COALESCE(pv.sku, '') as sku,
			       COALESCE(p.name, '') as product_name, poi.uom_id, COALESCE(u.code, 'PCS') as uom_code,
			       poi.uom_conversion_factor, poi.quantity_ordered, poi.quantity_received,
			       poi.unit_cost, poi.line_total
			FROM purchase_order_items poi
			LEFT JOIN product_variants pv ON pv.id = poi.variant_id
			LEFT JOIN products p ON p.id = pv.product_id
			LEFT JOIN uoms u ON u.id = poi.uom_id
			WHERE poi.purchase_order_id = $1
			ORDER BY poi.created_at ASC
		`, poID)
		if err != nil {
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to query PO items")
			return
		}
		defer rows.Close()

		items := make([]PurchaseOrderItem, 0)
		for rows.Next() {
			var it PurchaseOrderItem
			if err := rows.Scan(
				&it.ID, &it.PurchaseOrderID, &it.VariantID, &it.SKU,
				&it.ProductName, &it.UOMID, &it.UOMCode,
				&it.UOMConversionFactor, &it.QuantityOrdered, &it.QuantityReceived,
				&it.UnitCost, &it.LineTotal,
			); err == nil {
				items = append(items, it)
			}
		}
		po.Items = items

		response.JSON(w, http.StatusOK, po)
		return
	}

	h.mockMu.RLock()
	po, found := h.mockPOs[idStr]
	h.mockMu.RUnlock()

	if !found {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "Purchase order not found")
		return
	}

	response.JSON(w, http.StatusOK, po)
}

// ReceiveGRN logs delivery intake with landed cost calculation.
func (h *Handler) ReceiveGRN(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")

	var req ReceiveGRNRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_JSON", "Malformed request body")
		return
	}

	if h.db != nil {
		poID, err := uuid.Parse(idStr)
		if err != nil {
			response.Error(w, http.StatusBadRequest, "INVALID_ID", "Invalid PO ID format")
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
			subtotalAmount decimal.Decimal
			warehouseID    uuid.UUID
			currentStatus  string
		)
		var poRate decimal.Decimal
err = tx.QueryRow(ctx, `
			SELECT subtotal_amount, warehouse_id, status, exchange_rate
			FROM purchase_orders
			WHERE id = $1 AND organization_id = $2
			FOR UPDATE
		`, poID, orgID).Scan(&subtotalAmount, &warehouseID, &currentStatus, &poRate)
		if err != nil {
			response.Error(w, http.StatusNotFound, "NOT_FOUND", "Purchase order not found")
			return
		}
		if currentStatus == "draft" || currentStatus == "cancelled" {
			response.Error(w, http.StatusConflict, "PO_NOT_APPROVED", "Only approved or partially received purchase orders can receive goods")
			return
		}

		// Retrieve PO items
		rows, err := tx.Query(ctx, `
			SELECT poi.id, poi.variant_id, COALESCE(pv.sku, '') as sku,
			       COALESCE(p.name, '') as product_name, poi.uom_id, COALESCE(u.code, 'PCS') as uom_code,
			       poi.uom_conversion_factor, poi.quantity_ordered, poi.quantity_received,
			       poi.unit_cost, poi.line_total
			FROM purchase_order_items poi
			LEFT JOIN product_variants pv ON pv.id = poi.variant_id
			LEFT JOIN products p ON p.id = pv.product_id
			LEFT JOIN uoms u ON u.id = poi.uom_id
			WHERE poi.purchase_order_id = $1
		`, poID)
		if err != nil {
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to query PO items")
			return
		}
		defer rows.Close()

		type poItemInfo struct {
			id               uuid.UUID
			variantID        uuid.UUID
			sku              string
			productName      string
			uomID            uuid.UUID
			uomCode          string
			convFactor       decimal.Decimal
			quantityOrdered  decimal.Decimal
			quantityReceived decimal.Decimal
			unitCost         decimal.Decimal
		}
		// poItems is the first line per variant; poLines is every line, since a variant can repeat.
		poItems := make(map[uuid.UUID]*poItemInfo)
		var poLines []*poItemInfo
		for rows.Next() {
			var it poItemInfo
			var dummyLineTotal decimal.Decimal
			if err := rows.Scan(
				&it.id, &it.variantID, &it.sku, &it.productName, &it.uomID, &it.uomCode,
				&it.convFactor, &it.quantityOrdered, &it.quantityReceived, &it.unitCost, &dummyLineTotal,
			); err == nil {
				poLines = append(poLines, &it)
				if poItems[it.variantID] == nil {
					poItems[it.variantID] = &it
				}
			}
		}
		rows.Close()
		outstanding := func(variantID uuid.UUID) decimal.Decimal {
			total := decimal.Zero
			for _, l := range poLines {
				if l.variantID == variantID {
					total = total.Add(decimal.Max(l.quantityOrdered.Sub(l.quantityReceived), decimal.Zero))
				}
			}
			return total
		}

		// No lines given: receive whatever is still outstanding.
		if len(req.Items) == 0 {
			for _, poi := range poLines {
				if remQty := poi.quantityOrdered.Sub(poi.quantityReceived); remQty.IsPositive() {
					req.Items = append(req.Items, ReceiveGRNLineItem{
						VariantID:        poi.variantID,
						QuantityReceived: remQty,
						BatchNumber:      "LOT-" + time.Now().Format("20060102"),
					})
				}
			}
		}

		if req.LandedCostFreight.IsNegative() || req.LandedCostCustoms.IsNegative() {
			response.Error(w, http.StatusBadRequest, "INVALID_AMOUNT", "Landed cost amounts cannot be negative")
			return
		}

		grnID := uuid.New()
		totalLandedCost := req.LandedCostFreight.Add(req.LandedCostCustoms)
		grnItems := make([]GRNItem, 0, len(req.Items))
		totalAcceptedSubtotal := decimal.Zero

		for _, it := range req.Items {
			if it.QuantityReceived.IsNegative() || it.QuantityRejected.IsNegative() {
				response.Error(w, http.StatusBadRequest, "INVALID_QUANTITY", "Received and rejected quantities cannot be negative")
				return
			}
			if it.QuantityReceived.IsZero() && it.QuantityRejected.IsZero() {
				continue
			}
			if it.VariantID == uuid.Nil && len(poItems) == 1 {
				for vid := range poItems {
					it.VariantID = vid
				}
			}

			var parsedExpiry *time.Time
			if strings.TrimSpace(it.ExpiryDate) != "" {
				tVal, err := time.Parse("2006-01-02", strings.TrimSpace(it.ExpiryDate))
				if err != nil {
					tVal, err = time.Parse(time.RFC3339, strings.TrimSpace(it.ExpiryDate))
				}
				if err != nil {
					response.Error(w, http.StatusBadRequest, "INVALID_EXPIRY_DATE", "expiry_date must be YYYY-MM-DD or RFC3339")
					return
				}
				parsedExpiry = &tVal
			}

			poItem, exists := poItems[it.VariantID]
			if !exists {
				response.Error(w, http.StatusUnprocessableEntity, "NOT_ON_ORDER", "A received product is not on this purchase order")
				return
			}
			if left := outstanding(it.VariantID); it.QuantityReceived.GreaterThan(left) {
				response.Error(w, http.StatusUnprocessableEntity, "EXCEEDS_ORDERED",
					fmt.Sprintf("Cannot receive more than was ordered: %s of %s still outstanding", left.String(), poItem.sku))
				return
			}
			baseUnitCost := poItem.unitCost
			sku := poItem.sku
			productName := poItem.productName
			uomID := poItem.uomID
			uomCode := poItem.uomCode
			convFactor := poItem.convFactor

			// Fill the variant's order lines in turn.
			remaining := it.QuantityReceived
			for _, l := range poLines {
				take := decimal.Min(remaining, l.quantityOrdered.Sub(l.quantityReceived))
				if l.variantID != it.VariantID || !take.IsPositive() {
					continue
				}
				l.quantityReceived = l.quantityReceived.Add(take)
				remaining = remaining.Sub(take)
				if _, err := tx.Exec(ctx, `UPDATE purchase_order_items SET quantity_received = $1 WHERE id = $2`, l.quantityReceived, l.id); err != nil {
					slog.Error("updating PO item quantity_received", "error", err, "po_item_id", l.id)
					response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to update PO item received quantity")
					return
				}
			}

			lineSubtotal := baseUnitCost.Mul(it.QuantityReceived)
			totalAcceptedSubtotal = totalAcceptedSubtotal.Add(lineSubtotal)
			baseQty := it.QuantityReceived.Mul(convFactor)

			grnItems = append(grnItems, GRNItem{
				ID:                   uuid.New(),
				GRNID:                grnID,
				VariantID:            it.VariantID,
				SKU:                  sku,
				ProductName:          productName,
				UOMID:                uomID,
				UOMCode:              uomCode,
				UOMConversionFactor:  convFactor,
				QuantityReceived:     it.QuantityReceived,
				QuantityRejected:     it.QuantityRejected,
				RejectionReason:      strings.TrimSpace(it.RejectionReason),
				BaseQuantityReceived: baseQty,
				BatchNumber:          strings.TrimSpace(it.BatchNumber),
				ExpiryDate:           parsedExpiry,
				BaseUnitCost:         baseUnitCost,
			})
		}

		if len(grnItems) == 0 {
			response.Error(w, http.StatusBadRequest, "EMPTY_RECEIPT", "At least one item must have a received or rejected quantity")
			return
		}

		allocBase := subtotalAmount
		if totalAcceptedSubtotal.GreaterThan(decimal.Zero) && totalAcceptedSubtotal.LessThan(subtotalAmount) {
			// Allocate landed costs across the accepted lines in this GRN proportional to their value.
			allocBase = totalAcceptedSubtotal
		}
		for i := range grnItems {
			it := &grnItems[i]
			if it.QuantityReceived.GreaterThan(decimal.Zero) && allocBase.GreaterThan(decimal.Zero) {
				lineSubtotal := it.BaseUnitCost.Mul(it.QuantityReceived)
				it.AllocatedLandedCost = lineSubtotal.Div(allocBase).Mul(totalLandedCost)
				it.UnitCostFinal = it.BaseUnitCost.Add(it.AllocatedLandedCost.Div(it.QuantityReceived))
			} else {
				it.UnitCostFinal = it.BaseUnitCost
			}
		}

		// Determine partial vs full PO receipt status.
		allReceived := len(poLines) > 0
		anyReceived := false
		for _, poi := range poLines {
			if poi.quantityReceived.GreaterThan(decimal.Zero) {
				anyReceived = true
			}
			if poi.quantityReceived.LessThan(poi.quantityOrdered) {
				allReceived = false
			}
		}
		nextPOStatus := currentStatus
		if allReceived {
			nextPOStatus = "received"
		} else if anyReceived {
			nextPOStatus = "partially_received"
		}
		if _, err := tx.Exec(ctx, `UPDATE purchase_orders SET status = $1 WHERE id = $2 AND organization_id = $3`, nextPOStatus, poID, orgID); err != nil {
			slog.Error("updating PO status after GRN", "error", err, "po_id", poID)
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to update PO status")
			return
		}

		// Determine user ID
		var userID uuid.UUID
		if id, ok := authctx.FromContext(ctx); ok && id.UserID != uuid.Nil {
			var exists bool
			_ = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM users WHERE id = $1 AND organization_id = $2)`, id.UserID, orgID).Scan(&exists)
			if exists {
				userID = id.UserID
			}
		}
		if userID == uuid.Nil {
			_ = tx.QueryRow(ctx, `SELECT id FROM users WHERE organization_id = $1 LIMIT 1`, orgID).Scan(&userID)
		}

		grnSeq, err := accounting.NextDocumentSequenceTx(ctx, tx, orgID, "grn")
		if err != nil {
			slog.Error("allocating GRN sequence", "error", err)
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to allocate GRN number")
			return
		}
		grnNumber := fmt.Sprintf("GRN-%s-%04d-%s", time.Now().Format("20060102"), grnSeq, strings.ToUpper(uuid.New().String()[:4]))

		_, err = tx.Exec(ctx, `
			INSERT INTO goods_received_notes (
				id, organization_id, purchase_order_id, warehouse_id, grn_number,
				received_by_user_id, landed_cost_freight, landed_cost_customs, status, received_at
			) VALUES (
				$1, $2, $3, $4, $5,
				$6, $7, $8, 'verified', NOW()
			)
		`, grnID, orgID, poID, warehouseID, grnNumber,
		   userID, req.LandedCostFreight, req.LandedCostCustoms)
		if err != nil {
			slog.Error("inserting GRN", "error", err)
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to insert GRN")
			return
		}

		grnTotalCost := decimal.Zero
		for _, it := range grnItems {
			_, err = tx.Exec(ctx, `
				INSERT INTO grn_items (
					id, grn_id, variant_id, uom_id, uom_conversion_factor,
					quantity_received, quantity_rejected, rejection_reason,
					base_quantity_received, batch_number, expiry_date,
					unit_cost_final, created_at
				) VALUES (
					$1, $2, $3, $4, $5,
					$6, $7, NULLIF($8, ''),
					$9, NULLIF($10, ''), $11,
					$12, NOW()
				)
			`, it.ID, grnID, it.VariantID, it.UOMID, it.UOMConversionFactor,
			   it.QuantityReceived, it.QuantityRejected, it.RejectionReason,
			   it.BaseQuantityReceived, it.BatchNumber, it.ExpiryDate,
			   it.UnitCostFinal)
			if err != nil {
				slog.Error("inserting GRN item", "error", err)
				response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to insert GRN item")
				return
			}

			if it.BaseQuantityReceived.GreaterThan(decimal.Zero) {
				var balanceAfter decimal.Decimal
				if err := tx.QueryRow(ctx, `
					INSERT INTO stock_levels (id, organization_id, warehouse_id, variant_id, quantity_on_hand, quantity_reserved, updated_at)
					VALUES (gen_random_uuid(), $1, $2, $3, $4, 0, NOW())
					ON CONFLICT (warehouse_id, variant_id)
					DO UPDATE SET quantity_on_hand = stock_levels.quantity_on_hand + EXCLUDED.quantity_on_hand, updated_at = NOW()
					RETURNING quantity_on_hand
				`, orgID, warehouseID, it.VariantID, it.BaseQuantityReceived).Scan(&balanceAfter); err != nil {
					slog.Error("updating stock level for GRN", "error", err, "variant_id", it.VariantID)
					response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to update warehouse stock")
					return
				}

				if _, err := tx.Exec(ctx, `
					INSERT INTO stock_ledger_entries (organization_id, warehouse_id, variant_id, quantity_change, balance_after, unit_cost, reference_type, reference_id)
					VALUES ($1, $2, $3, $4, $5, $6, 'grn', $7)
				`, orgID, warehouseID, it.VariantID, it.BaseQuantityReceived, balanceAfter, it.UnitCostFinal.Mul(poRate).Round(4), grnID); err != nil {
					slog.Error("writing stock ledger for GRN", "error", err, "variant_id", it.VariantID)
					response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to record stock ledger entry")
					return
				}

				batchNo := it.BatchNumber
				if batchNo == "" {
					batchNo = grnNumber
				}
				if err := inventory.UpsertBatchTx(ctx, tx, orgID, warehouseID, it.VariantID, batchNo, it.ExpiryDate, it.BaseQuantityReceived, it.UnitCostFinal.Mul(poRate).Round(4)); err != nil {
					slog.Error("upserting stock batch for GRN", "error", err, "variant_id", it.VariantID)
					response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to update stock batch")
					return
				}

				grnTotalCost = grnTotalCost.Add(it.BaseQuantityReceived.Mul(it.UnitCostFinal))
			}
		}

		grnTotalCost = grnTotalCost.Mul(poRate).Round(2)
		if grnTotalCost.GreaterThan(decimal.Zero) {
			if _, err := accounting.NewService().PostSettlementTx(ctx, tx, orgID, "grn", grnID,
				fmt.Sprintf("GRN #%s", grnNumber), nil,
				accounting.AcctInventory, accounting.AcctPayable, grnTotalCost); err != nil {
				slog.Error("posting GRN journal entry", "error", err, "grn_id", grnID, "organization_id", orgID)
				response.Error(w, http.StatusInternalServerError, "JOURNAL_POST_FAILED", "Failed to post GRN to the ledger; GRN intake was not saved")
				return
			}
		}

		if err := tx.Commit(ctx); err != nil {
			response.Error(w, http.StatusInternalServerError, "COMMIT_ERROR", "Failed to commit GRN intake")
			return
		}

		grn := &GoodsReceivedNote{
			ID:                grnID,
			OrganizationID:    orgID,
			PurchaseOrderID:   poID,
			WarehouseID:       warehouseID,
			GRNNumber:         grnNumber,
			ExchangeRate:      poRate,
			LandedCostFreight: req.LandedCostFreight,
			LandedCostCustoms: req.LandedCostCustoms,
			Status:            "verified",
			ReceivedAt:        time.Now().UTC(),
			Items:             grnItems,
		}

		response.JSON(w, http.StatusCreated, grn)
		return
	}

	h.mockMu.Lock()
	defer h.mockMu.Unlock()

	po, found := h.mockPOs[idStr]
	if !found {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "Purchase order not found")
		return
	}

	grnID := uuid.New()
	totalLandedCost := req.LandedCostFreight.Add(req.LandedCostCustoms)
	grnItems := make([]GRNItem, len(req.Items))

	for i, it := range req.Items {
		// Find matching PO item to retrieve base cost
		var baseUnitCost decimal.Decimal
		var sku, productName, uomCode string
		var uomID uuid.UUID
		var convFactor decimal.Decimal = decimal.NewFromInt(1)

		for j, poItem := range po.Items {
			if poItem.VariantID == it.VariantID {
				baseUnitCost = poItem.UnitCost
				sku = poItem.SKU
				productName = poItem.ProductName
				uomID = poItem.UOMID
				uomCode = poItem.UOMCode
				convFactor = poItem.UOMConversionFactor
				po.Items[j].QuantityReceived = po.Items[j].QuantityReceived.Add(it.QuantityReceived)
				break
			}
		}

		// Landed Cost Allocation: (Line Subtotal / PO Subtotal) * Total Landed Cost
		lineSubtotal := baseUnitCost.Mul(it.QuantityReceived)
		var allocatedLanded decimal.Decimal
		if po.SubtotalAmount.GreaterThan(decimal.Zero) {
			allocatedLanded = lineSubtotal.Div(po.SubtotalAmount).Mul(totalLandedCost)
		}

		unitLandedCost := decimal.Zero
		if it.QuantityReceived.GreaterThan(decimal.Zero) {
			unitLandedCost = allocatedLanded.Div(it.QuantityReceived)
		}

		unitCostFinal := baseUnitCost.Add(unitLandedCost)

		var parsedExp *time.Time
		if it.ExpiryDate != "" {
			if tVal, err := time.Parse("2006-01-02", it.ExpiryDate); err == nil {
				parsedExp = &tVal
			}
		}

		grnItems[i] = GRNItem{
			ID:                   uuid.New(),
			GRNID:                grnID,
			VariantID:            it.VariantID,
			SKU:                  sku,
			ProductName:          productName,
			UOMID:                uomID,
			UOMCode:              uomCode,
			UOMConversionFactor:  convFactor,
			QuantityReceived:     it.QuantityReceived,
			QuantityRejected:     it.QuantityRejected,
			RejectionReason:      it.RejectionReason,
			BaseQuantityReceived: it.QuantityReceived.Mul(convFactor),
			BatchNumber:          it.BatchNumber,
			ExpiryDate:           parsedExp,
			BaseUnitCost:         baseUnitCost,
			AllocatedLandedCost:  allocatedLanded,
			UnitCostFinal:        unitCostFinal,
		}
	}

	po.Status = "received"

	grn := &GoodsReceivedNote{
		ID:                grnID,
		OrganizationID:    po.OrganizationID,
		PurchaseOrderID:   po.ID,
		WarehouseID:       po.WarehouseID,
		GRNNumber:         fmt.Sprintf("GRN-%s-%04d", time.Now().Format("20060102"), len(h.mockGRNs)+1),
		LandedCostFreight: req.LandedCostFreight,
		LandedCostCustoms: req.LandedCostCustoms,
		Status:            "verified",
		ReceivedAt:        time.Now().UTC(),
		Items:             grnItems,
	}

	h.mockGRNs[grn.ID.String()] = grn

	response.JSON(w, http.StatusCreated, grn)
}

// ListGRNs returns all goods received notes.
func (h *Handler) ListGRNs(w http.ResponseWriter, r *http.Request) {
	if h.db != nil {
		orgID := getOrganizationID(r)
		poFilter := r.URL.Query().Get("purchase_order_id")

		query := `
			SELECT grn.id, grn.organization_id, grn.purchase_order_id, grn.warehouse_id,
			       grn.grn_number, COALESCE(v.name, 'Supplier') as vendor_name,
			       grn.landed_cost_freight, grn.landed_cost_customs,
			       grn.status, grn.received_at,
			       COALESCE(po.currency_code, ''), COALESCE(po.exchange_rate, 1)
			FROM goods_received_notes grn
			LEFT JOIN purchase_orders po ON po.id = grn.purchase_order_id AND po.organization_id = grn.organization_id
			LEFT JOIN vendors v ON v.id = po.vendor_id
			WHERE grn.organization_id = $1
		`
		args := []interface{}{orgID}
		if poFilter != "" {
			if pUUID, err := uuid.Parse(poFilter); err == nil {
				query += " AND grn.purchase_order_id = $2"
				args = append(args, pUUID)
			}
		}
		query += " ORDER BY grn.received_at DESC"

		rows, err := h.db.Query(r.Context(), query, args...)
		if err != nil {
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to query GRNs")
			return
		}
		defer rows.Close()

		list := make([]*GoodsReceivedNote, 0)
		for rows.Next() {
			var g GoodsReceivedNote
			if err := rows.Scan(
				&g.ID, &g.OrganizationID, &g.PurchaseOrderID, &g.WarehouseID,
				&g.GRNNumber, &g.VendorName, &g.LandedCostFreight, &g.LandedCostCustoms,
				&g.Status, &g.ReceivedAt, &g.CurrencyCode, &g.ExchangeRate,
			); err == nil {
				g.Items = []GRNItem{}
				list = append(list, &g)
			}
		}
		response.JSON(w, http.StatusOK, list)
		return
	}

	h.mockMu.RLock()
	defer h.mockMu.RUnlock()

	list := make([]*GoodsReceivedNote, 0, len(h.mockGRNs))
	for _, g := range h.mockGRNs {
		list = append(list, g)
	}

	response.JSON(w, http.StatusOK, list)
}

// CreateVendorBill creates an accounts payable bill with 3-Way Matching audit.
func (h *Handler) CreateVendorBill(w http.ResponseWriter, r *http.Request) {
	var req CreateVendorBillRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_JSON", "Malformed request body")
		return
	}

	if h.db != nil {
		orgID := getOrganizationID(r)
		ctx := r.Context()

		if !req.TotalAmount.GreaterThan(decimal.Zero) {
			response.Error(w, http.StatusBadRequest, "VALIDATION_ERROR", "Bill total must be greater than zero")
			return
		}
		var vendorOK bool
		if err := h.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM vendors WHERE id = $1 AND organization_id = $2)`,
			req.VendorID, orgID).Scan(&vendorOK); err != nil || !vendorOK {
			response.Error(w, http.StatusBadRequest, "INVALID_VENDOR", "Vendor not found")
			return
		}
		if req.PurchaseOrderID != nil {
			var poOK bool
			if err := h.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM purchase_orders WHERE id = $1 AND organization_id = $2 AND vendor_id = $3)`,
				*req.PurchaseOrderID, orgID, req.VendorID).Scan(&poOK); err != nil || !poOK {
				response.Error(w, http.StatusBadRequest, "INVALID_PO", "Purchase order not found for this vendor")
				return
			}
		}

		isFlagged := false
		varianceNotes := ""

		if req.PurchaseOrderID != nil {
			// Query PO items for 3-way matching
			pRows, err := h.db.Query(ctx, `
				SELECT variant_id, unit_cost, quantity_received
				FROM purchase_order_items
				WHERE purchase_order_id = $1
			`, *req.PurchaseOrderID)
			if err == nil {
				defer pRows.Close()
				type poCostQty struct {
					unitCost decimal.Decimal
					qtyRec   decimal.Decimal
				}
				poMap := make(map[uuid.UUID]poCostQty)
				for pRows.Next() {
					var vID uuid.UUID
					var uCost, qRec decimal.Decimal
					if err := pRows.Scan(&vID, &uCost, &qRec); err == nil {
						poMap[vID] = poCostQty{unitCost: uCost, qtyRec: qRec}
					}
				}

				for _, billedItem := range req.BilledItems {
					if poItem, found := poMap[billedItem.VariantID]; found {
						priceDiff := billedItem.UnitPrice.Sub(poItem.unitCost)
						if priceDiff.GreaterThan(poItem.unitCost.Mul(decimal.NewFromFloat(0.01))) {
							isFlagged = true
							varianceNotes = fmt.Sprintf("Price variance detected: Billed %s exceeds PO cost %s (> 1%% threshold)", billedItem.UnitPrice, poItem.unitCost)
						}
						if billedItem.Quantity.GreaterThan(poItem.qtyRec) && poItem.qtyRec.GreaterThan(decimal.Zero) {
							isFlagged = true
							varianceNotes += fmt.Sprintf(" Quantity variance: Billed %s exceeds Received %s.", billedItem.Quantity, poItem.qtyRec)
						}
					}
				}
			}
		}

		billNumber := req.BillNumber
		tx, txErr := h.db.Begin(ctx)
		if txErr != nil {
			slog.Error("starting vendor bill tx", "error", txErr)
			response.Error(w, http.StatusInternalServerError, "TX_ERROR", "Failed to start database transaction")
			return
		}
		defer tx.Rollback(ctx)

		if billNumber == "" {
			bSeq, seqErr := accounting.NextDocumentSequenceTx(ctx, tx, orgID, "vendor_bill")
			if seqErr != nil {
				slog.Error("allocating vendor bill sequence", "error", seqErr)
				response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to allocate vendor bill number")
				return
			}
			billNumber = fmt.Sprintf("BILL-%s-%04d", time.Now().Format("20060102"), bSeq)
		}

		days := req.PaymentTermsDays
		if days <= 0 {
			days = 30
		}
		dueDate := time.Now().AddDate(0, 0, days)

		billCurrency := strings.ToUpper(strings.TrimSpace(req.CurrencyCode))
		if billCurrency == "" {
			base, baseErr := accounting.BaseCurrency(ctx, tx, orgID)
			if baseErr != nil {
				slog.Error("loading vendor bill currency", "error", baseErr, "organization_id", orgID)
				response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to load the organization currency")
				return
			}
			billCurrency = base
		}
		billRate := req.ExchangeRate
		// A bill against a PO is in the PO's currency, at the PO's rate unless the bill states one.
		poBillRate := decimal.Zero
		if req.PurchaseOrderID != nil {
			var poCurrency string
			if err := tx.QueryRow(ctx, `SELECT currency_code, exchange_rate FROM purchase_orders WHERE id = $1 AND organization_id = $2`,
				*req.PurchaseOrderID, orgID).Scan(&poCurrency, &poBillRate); err != nil {
				slog.Error("loading PO currency for bill", "error", err, "po_id", *req.PurchaseOrderID, "organization_id", orgID)
				response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to load the purchase order")
				return
			}
			if req.CurrencyCode != "" && billCurrency != poCurrency {
				response.Error(w, http.StatusUnprocessableEntity, "CURRENCY_MISMATCH", "The bill must be in the purchase order's currency, "+poCurrency)
				return
			}
			billCurrency = poCurrency
			if billRate.LessThanOrEqual(decimal.Zero) {
				billRate = poBillRate
			}
		}
		if billRate.LessThanOrEqual(decimal.Zero) {
			billRate = decimal.NewFromInt(1)
		}
		billRate = billRate.Round(6)

		billID := uuid.New()
		_, err := tx.Exec(ctx, `
			INSERT INTO vendor_bills (
				id, organization_id, vendor_id, purchase_order_id, bill_number,
				due_date, total_amount, paid_amount, currency_code, exchange_rate,
				status, is_flagged, variance_notes, created_at
			) VALUES (
				$1, $2, $3, $4, $5,
				$6, $7, 0.00, $8, $9,
				'unpaid', $10, $11, NOW()
			)
		`, billID, orgID, req.VendorID, req.PurchaseOrderID, billNumber,
		   dueDate, req.TotalAmount, billCurrency, billRate, isFlagged, varianceNotes)
		if err != nil {
			slog.Error("inserting vendor bill", "error", err)
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to create vendor bill")
			return
		}

		// The goods receipt booked AP at the PO rate and payments clear it at the bill rate, so a
		// change between the two is an exchange difference, booked now.
		if req.PurchaseOrderID != nil {
			diff := req.TotalAmount.Mul(billRate).Round(2).Sub(req.TotalAmount.Mul(poBillRate).Round(2))
			debit, credit := accounting.AcctFXLoss, accounting.AcctPayable
			if diff.IsNegative() {
				debit, credit = accounting.AcctPayable, accounting.AcctFXGain
			}
			if !diff.IsZero() {
				if _, err := accounting.NewService().PostSettlementTx(ctx, tx, orgID, "vendor_bill_fx", billID,
					fmt.Sprintf("Exchange difference on Vendor Bill #%s", billNumber), nil, debit, credit, diff.Abs()); err != nil {
					slog.Error("posting vendor bill FX difference", "error", err, "bill_id", billID, "organization_id", orgID)
					response.Error(w, http.StatusInternalServerError, "JOURNAL_POST_FAILED", "Failed to post the exchange difference to the ledger")
					return
				}
			}
		}

		if commitErr := tx.Commit(ctx); commitErr != nil {
			slog.Error("committing vendor bill tx", "error", commitErr)
			response.Error(w, http.StatusInternalServerError, "COMMIT_ERROR", "Failed to commit vendor bill")
			return
		}

		var vendorName string
		_ = h.db.QueryRow(ctx, `SELECT name FROM vendors WHERE id = $1`, req.VendorID).Scan(&vendorName)
		if vendorName == "" {
			vendorName = req.VendorName
		}

		bill := &VendorBill{
			ID:              billID,
			OrganizationID:  orgID,
			VendorID:        req.VendorID,
			VendorName:      vendorName,
			PurchaseOrderID: req.PurchaseOrderID,
			BillNumber:      billNumber,
			DueDate:         dueDate,
			TotalAmount:     req.TotalAmount,
			PaidAmount:      decimal.Zero,
			BalanceDue:      req.TotalAmount,
			CurrencyCode:    billCurrency,
			ExchangeRate:    billRate,
			Status:          "unpaid",
			IsFlagged:       isFlagged,
			VarianceNotes:   varianceNotes,
			Payments:        []VendorBillPayment{},
			CreatedAt:       time.Now().UTC(),
		}

		response.JSON(w, http.StatusCreated, bill)
		return
	}

	h.mockMu.Lock()
	defer h.mockMu.Unlock()

	isFlagged := false
	varianceNotes := ""

	// Perform 3-Way Matching Verification if linked to a Purchase Order
	if req.PurchaseOrderID != nil {
		po, found := h.mockPOs[req.PurchaseOrderID.String()]
		if found {
			for _, billedItem := range req.BilledItems {
				for _, poItem := range po.Items {
					if poItem.VariantID == billedItem.VariantID {
						// Price match check: allow maximum 1% variance threshold
						priceDiff := billedItem.UnitPrice.Sub(poItem.UnitCost)
						if priceDiff.GreaterThan(poItem.UnitCost.Mul(decimal.NewFromFloat(0.01))) {
							isFlagged = true
							varianceNotes = fmt.Sprintf("Price variance detected: Billed %s exceeds PO cost %s (> 1%% threshold)", billedItem.UnitPrice, poItem.UnitCost)
						}

						// Quantity match check: billed cannot exceed received qty
						if billedItem.Quantity.GreaterThan(poItem.QuantityReceived) && poItem.QuantityReceived.GreaterThan(decimal.Zero) {
							isFlagged = true
							varianceNotes += fmt.Sprintf(" Quantity variance: Billed %s exceeds Received %s.", billedItem.Quantity, poItem.QuantityReceived)
						}
					}
				}
			}
		}
	}

	dueDate := time.Now().AddDate(0, 0, req.PaymentTermsDays)
	if req.PaymentTermsDays <= 0 {
		dueDate = time.Now().AddDate(0, 0, 30)
	}

	bill := &VendorBill{
		ID:              uuid.New(),
		OrganizationID:  uuid.MustParse("00000000-0000-0000-0000-000000000001"),
		VendorID:        req.VendorID,
		VendorName:      req.VendorName,
		PurchaseOrderID: req.PurchaseOrderID,
		BillNumber:      req.BillNumber,
		DueDate:         dueDate,
		TotalAmount:     req.TotalAmount,
		PaidAmount:      decimal.Zero,
		BalanceDue:      req.TotalAmount,
		Status:          "unpaid",
		IsFlagged:       isFlagged,
		VarianceNotes:   varianceNotes,
		Payments:        []VendorBillPayment{},
		CreatedAt:       time.Now().UTC(),
	}

	h.mockVendorBills[bill.ID.String()] = bill

	response.JSON(w, http.StatusCreated, bill)
}

// ListVendorBills returns all vendor bills.
func (h *Handler) ListVendorBills(w http.ResponseWriter, r *http.Request) {
	if h.db != nil {
		orgID := getOrganizationID(r)
		statusFilter := r.URL.Query().Get("status")
		vendorFilter := r.URL.Query().Get("vendor_id")

		query := `
			SELECT vb.id, vb.organization_id, vb.vendor_id, COALESCE(v.name, 'Vendor') as vendor_name,
			       vb.purchase_order_id, vb.bill_number, vb.due_date, vb.total_amount,
			       vb.paid_amount, vb.currency_code, vb.exchange_rate,
			       vb.status, vb.is_flagged, COALESCE(vb.variance_notes, ''),
			       vb.created_at
			FROM vendor_bills vb
			LEFT JOIN vendors v ON v.id = vb.vendor_id
			WHERE vb.organization_id = $1
		`
		args := []interface{}{orgID}
		argIdx := 2
		if statusFilter != "" {
			query += fmt.Sprintf(" AND vb.status = $%d", argIdx)
			args = append(args, statusFilter)
			argIdx++
		}
		if vendorFilter != "" {
			if vUUID, err := uuid.Parse(vendorFilter); err == nil {
				query += fmt.Sprintf(" AND vb.vendor_id = $%d", argIdx)
				args = append(args, vUUID)
				argIdx++
			}
		}
		query += " ORDER BY vb.created_at DESC"

		rows, err := h.db.Query(r.Context(), query, args...)
		if err != nil {
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to query vendor bills")
			return
		}
		defer rows.Close()

		list := make([]*VendorBill, 0)
		for rows.Next() {
			var vb VendorBill
			if err := rows.Scan(
				&vb.ID, &vb.OrganizationID, &vb.VendorID, &vb.VendorName,
				&vb.PurchaseOrderID, &vb.BillNumber, &vb.DueDate, &vb.TotalAmount,
				&vb.PaidAmount, &vb.CurrencyCode, &vb.ExchangeRate,
				&vb.Status, &vb.IsFlagged, &vb.VarianceNotes,
				&vb.CreatedAt,
			); err == nil {
				vb.BalanceDue = vb.TotalAmount.Sub(vb.PaidAmount)
				vb.Payments = []VendorBillPayment{}
				list = append(list, &vb)
			}
		}
		response.JSON(w, http.StatusOK, list)
		return
	}

	h.mockMu.RLock()
	defer h.mockMu.RUnlock()

	list := make([]*VendorBill, 0, len(h.mockVendorBills))
	for _, b := range h.mockVendorBills {
		list = append(list, b)
	}

	response.JSON(w, http.StatusOK, list)
}

// RecordVendorPayment registers cash or bank wire disbursement to vendor.
func (h *Handler) RecordVendorPayment(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")

	var req RecordVendorPaymentRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_JSON", "Malformed request body")
		return
	}

	if h.db != nil {
		billID, err := uuid.Parse(idStr)
		if err != nil {
			response.Error(w, http.StatusBadRequest, "INVALID_ID", "Invalid bill ID format")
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
			vendorID        uuid.UUID
			purchaseOrderID *uuid.UUID
			billNumber      string
			dueDate         time.Time
			totalAmount     decimal.Decimal
			paidAmount      decimal.Decimal
			docRate         decimal.Decimal
			status          string
			isFlagged       bool
			varianceNotes   *string
			createdAt       time.Time
		)
		err = tx.QueryRow(ctx, `
			SELECT vendor_id, purchase_order_id, bill_number, due_date, total_amount,
			       paid_amount, exchange_rate, status, is_flagged, variance_notes, created_at
			FROM vendor_bills
			WHERE id = $1 AND organization_id = $2
			FOR UPDATE
		`, billID, orgID).Scan(
			&vendorID, &purchaseOrderID, &billNumber, &dueDate, &totalAmount,
			&paidAmount, &docRate, &status, &isFlagged, &varianceNotes, &createdAt,
		)
		if err != nil {
			response.Error(w, http.StatusNotFound, "NOT_FOUND", "Vendor bill not found")
			return
		}

		balanceDue := totalAmount.Sub(paidAmount)
		if req.Amount.GreaterThan(balanceDue) {
			response.Error(w, http.StatusBadRequest, "EXCEEDS_BALANCE", fmt.Sprintf("Payment %s exceeds balance due %s", req.Amount, balanceDue))
			return
		}

		pSeq, err := accounting.NextDocumentSequenceTx(ctx, tx, orgID, "vendor_bill_payment")
		if err != nil {
			slog.Error("allocating vendor payment sequence", "error", err)
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to allocate payment number")
			return
		}
		paymentNumber := fmt.Sprintf("DISB-%s-%04d-%s", time.Now().Format("20060102"), pSeq, strings.ToUpper(uuid.New().String()[:4]))

		paymentID := uuid.New()
		paymentDate := time.Now().UTC()

		settleRate := req.ExchangeRate
		if settleRate.LessThanOrEqual(decimal.Zero) {
			settleRate = docRate
		}
		settleRate = settleRate.Round(6)

		creditAcct := accounting.AcctBank
		if strings.EqualFold(req.PaymentMethod, "cash") {
			creditAcct = accounting.AcctCash
		}
		fxGainLoss, err := accounting.NewService().PostFXSettlementTx(ctx, tx, orgID, "vendor_bill_payment", paymentID,
			fmt.Sprintf("Vendor Payment #%s", paymentNumber), nil,
			creditAcct, accounting.AcctPayable, req.Amount, docRate, settleRate, false)
		if err != nil {
			slog.Error("posting vendor payment journal entry", "error", err, "payment_id", paymentID, "organization_id", orgID)
			response.Error(w, http.StatusInternalServerError, "JOURNAL_POST_FAILED", "Failed to post vendor payment to the ledger")
			return
		}

		_, err = tx.Exec(ctx, `
			INSERT INTO vendor_bill_payments (
				id, organization_id, vendor_bill_id, payment_number, payment_date,
				amount, payment_method, reference_code, notes,
				settlement_exchange_rate, realized_fx_gain_loss, created_at
			) VALUES (
				$1, $2, $3, $4, $5,
				$6, $7, $8, $9,
				$10, $11, NOW()
			)
		`, paymentID, orgID, billID, paymentNumber, paymentDate,
		   req.Amount, req.PaymentMethod, req.ReferenceCode, req.Notes, settleRate, fxGainLoss)
		if err != nil {
			slog.Error("inserting vendor payment", "error", err)
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to insert vendor payment")
			return
		}

		newPaid := paidAmount.Add(req.Amount)
		newBalance := totalAmount.Sub(newPaid)
		newStatus := "partially_paid"
		if newBalance.LessThanOrEqual(decimal.Zero) {
			newStatus = "paid"
			newBalance = decimal.Zero
		}

		_, err = tx.Exec(ctx, `UPDATE vendor_bills SET paid_amount = $1, status = $2 WHERE id = $3`, newPaid, newStatus, billID)
		if err != nil {
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to update vendor bill status")
			return
		}

		if err := tx.Commit(ctx); err != nil {
			response.Error(w, http.StatusInternalServerError, "COMMIT_ERROR", "Failed to commit payment transaction")
			return
		}

		var vendorName string
		_ = h.db.QueryRow(ctx, `SELECT name FROM vendors WHERE id = $1`, vendorID).Scan(&vendorName)

		vNotes := ""
		if varianceNotes != nil {
			vNotes = *varianceNotes
		}

		bill := &VendorBill{
			ID:              billID,
			OrganizationID:  orgID,
			VendorID:        vendorID,
			VendorName:      vendorName,
			PurchaseOrderID: purchaseOrderID,
			BillNumber:      billNumber,
			DueDate:         dueDate,
			TotalAmount:     totalAmount,
			PaidAmount:      newPaid,
			BalanceDue:      newBalance,
			Status:          newStatus,
			IsFlagged:       isFlagged,
			VarianceNotes:   vNotes,
			CreatedAt:       createdAt,
		}

		payment := VendorBillPayment{
			ID:            paymentID,
			VendorBillID:  billID,
			PaymentNumber: paymentNumber,
			PaymentDate:   paymentDate,
			Amount:        req.Amount,
			PaymentMethod: req.PaymentMethod,
			ReferenceCode: req.ReferenceCode,
			Notes:         req.Notes,
		}

		response.JSON(w, http.StatusOK, map[string]interface{}{
			"bill":    bill,
			"payment": payment,
		})
		return
	}

	h.mockMu.Lock()
	defer h.mockMu.Unlock()

	bill, found := h.mockVendorBills[idStr]
	if !found {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "Vendor bill not found")
		return
	}

	if req.Amount.GreaterThan(bill.BalanceDue) {
		response.Error(w, http.StatusBadRequest, "EXCEEDS_BALANCE", fmt.Sprintf("Payment %s exceeds balance due %s", req.Amount, bill.BalanceDue))
		return
	}

	payment := VendorBillPayment{
		ID:            uuid.New(),
		VendorBillID:  bill.ID,
		PaymentNumber: fmt.Sprintf("DISB-%s-%04d", time.Now().Format("20060102"), len(bill.Payments)+1),
		PaymentDate:   time.Now().UTC(),
		Amount:        req.Amount,
		PaymentMethod: req.PaymentMethod,
		ReferenceCode: req.ReferenceCode,
		Notes:         req.Notes,
	}

	bill.Payments = append(bill.Payments, payment)
	bill.PaidAmount = bill.PaidAmount.Add(req.Amount)
	bill.BalanceDue = bill.TotalAmount.Sub(bill.PaidAmount)

	if bill.BalanceDue.LessThanOrEqual(decimal.Zero) {
		bill.Status = "paid"
		bill.BalanceDue = decimal.Zero
	} else {
		bill.Status = "partially_paid"
	}

	response.JSON(w, http.StatusOK, map[string]interface{}{
		"bill":    bill,
		"payment": payment,
	})
}

// CreateDebitNote issues a debit note against a vendor bill.
func (h *Handler) CreateDebitNote(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")

	var req CreateDebitNoteRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_JSON", "Malformed request body")
		return
	}

	if h.db != nil {
		billID, err := uuid.Parse(idStr)
		if err != nil {
			response.Error(w, http.StatusBadRequest, "INVALID_ID", "Invalid bill ID format")
			return
		}

		orgID := getOrganizationID(r)
		ctx := r.Context()

		if !req.TotalAmount.GreaterThan(decimal.Zero) {
			response.Error(w, http.StatusBadRequest, "VALIDATION_ERROR", "Debit note amount must be greater than zero")
			return
		}

		tx, err := h.db.Begin(ctx)
		if err != nil {
			response.Error(w, http.StatusInternalServerError, "TX_ERROR", "Failed to start database transaction")
			return
		}
		defer tx.Rollback(ctx)

		var (
			vendorID    uuid.UUID
			totalAmount decimal.Decimal
			paidAmount  decimal.Decimal
			status      string
			billRate    decimal.Decimal
		)
		err = tx.QueryRow(ctx, `
			SELECT vendor_id, total_amount, paid_amount, status, exchange_rate
			FROM vendor_bills
			WHERE id = $1 AND organization_id = $2
			FOR UPDATE
		`, billID, orgID).Scan(&vendorID, &totalAmount, &paidAmount, &status, &billRate)
		if err != nil {
			response.Error(w, http.StatusNotFound, "NOT_FOUND", "Vendor bill not found")
			return
		}

		dnSeq, err := accounting.NextDocumentSequenceTx(ctx, tx, orgID, "debit_note")
		if err != nil {
			slog.Error("allocating debit note sequence", "error", err)
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to allocate debit note number")
			return
		}
		debitNoteNumber := fmt.Sprintf("DBN-%s-%04d", time.Now().Format("20060102"), dnSeq)

		dnID := uuid.New()
		dnStatus := "issued"

		if req.AllocateToBill {
			newPaid := paidAmount.Add(req.TotalAmount)
			newBalance := totalAmount.Sub(newPaid)
			newBillStatus := status
			if newBalance.LessThanOrEqual(decimal.Zero) {
				newBalance = decimal.Zero
				newBillStatus = "paid"
			} else {
				newBillStatus = "partially_paid"
			}
			if _, err := tx.Exec(ctx, `UPDATE vendor_bills SET paid_amount = $1, status = $2 WHERE id = $3 AND organization_id = $4`, newPaid, newBillStatus, billID, orgID); err != nil {
				slog.Error("applying debit note to bill", "error", err)
				response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to apply debit note to bill")
				return
			}
			dnStatus = "applied_to_bill"
		}

		_, err = tx.Exec(ctx, `
			INSERT INTO debit_notes (
				id, organization_id, vendor_bill_id, vendor_id, debit_note_number,
				total_amount, reason, status, created_at
			) VALUES (
				$1, $2, $3, $4, $5,
				$6, $7, $8, NOW()
			)
		`, dnID, orgID, billID, vendorID, debitNoteNumber,
		   req.TotalAmount, req.Reason, dnStatus)
		if err != nil {
			slog.Error("inserting debit note", "error", err)
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to insert debit note")
			return
		}

		if req.TotalAmount.Round(2).GreaterThan(decimal.Zero) {
			if _, err := accounting.NewService().PostSettlementTx(ctx, tx, orgID, "debit_note", dnID,
				fmt.Sprintf("Vendor Debit Note #%s", debitNoteNumber), nil,
				accounting.AcctPayable, accounting.AcctInventory, req.TotalAmount.Mul(billRate).Round(2)); err != nil {
				slog.Error("posting debit note journal entry", "error", err, "debit_note_id", dnID, "organization_id", orgID)
				response.Error(w, http.StatusInternalServerError, "JOURNAL_POST_FAILED", "Failed to post debit note to the ledger")
				return
			}
		}

		if err := tx.Commit(ctx); err != nil {
			response.Error(w, http.StatusInternalServerError, "COMMIT_ERROR", "Failed to commit debit note transaction")
			return
		}

		var vendorName string
		_ = h.db.QueryRow(ctx, `SELECT name FROM vendors WHERE id = $1`, vendorID).Scan(&vendorName)

		dn := &DebitNote{
			ID:              dnID,
			OrganizationID:  orgID,
			VendorBillID:    billID,
			VendorID:        vendorID,
			VendorName:      vendorName,
			DebitNoteNumber: debitNoteNumber,
			TotalAmount:     req.TotalAmount,
			Reason:          req.Reason,
			Status:          dnStatus,
			CreatedAt:       time.Now().UTC(),
		}

		response.JSON(w, http.StatusCreated, dn)
		return
	}

	h.mockMu.Lock()
	defer h.mockMu.Unlock()

	bill, found := h.mockVendorBills[idStr]
	if !found {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "Vendor bill not found")
		return
	}

	dn := &DebitNote{
		ID:              uuid.New(),
		OrganizationID:  bill.OrganizationID,
		VendorBillID:    bill.ID,
		VendorID:        bill.VendorID,
		VendorName:      bill.VendorName,
		DebitNoteNumber: fmt.Sprintf("DBN-%s-%04d", time.Now().Format("20060102"), len(h.mockDebitNotes)+1),
		TotalAmount:     req.TotalAmount,
		Reason:          req.Reason,
		Status:          "issued",
		CreatedAt:       time.Now().UTC(),
	}

	if req.AllocateToBill {
		bill.BalanceDue = bill.BalanceDue.Sub(req.TotalAmount)
		if bill.BalanceDue.LessThanOrEqual(decimal.Zero) {
			bill.BalanceDue = decimal.Zero
			bill.Status = "paid"
		}
		dn.Status = "applied_to_bill"
	}

	h.mockDebitNotes[dn.ID.String()] = dn

	response.JSON(w, http.StatusCreated, dn)
}

// ListDebitNotes returns all debit notes.
func (h *Handler) ListDebitNotes(w http.ResponseWriter, r *http.Request) {
	if h.db != nil {
		orgID := getOrganizationID(r)
		rows, err := h.db.Query(r.Context(), `
			SELECT dn.id, dn.organization_id, dn.vendor_bill_id, dn.vendor_id,
			       COALESCE(v.name, 'Vendor') as vendor_name, dn.debit_note_number,
			       dn.total_amount, COALESCE(dn.reason, '') as reason, dn.status, dn.created_at,
			       COALESCE(vb.currency_code, '')
			FROM debit_notes dn
			LEFT JOIN vendor_bills vb ON vb.id = dn.vendor_bill_id AND vb.organization_id = dn.organization_id
			LEFT JOIN vendors v ON v.id = dn.vendor_id
			WHERE dn.organization_id = $1
			ORDER BY dn.created_at DESC
		`, orgID)
		if err != nil {
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to query debit notes")
			return
		}
		defer rows.Close()

		list := make([]*DebitNote, 0)
		for rows.Next() {
			var dn DebitNote
			if err := rows.Scan(
				&dn.ID, &dn.OrganizationID, &dn.VendorBillID, &dn.VendorID,
				&dn.VendorName, &dn.DebitNoteNumber, &dn.TotalAmount,
				&dn.Reason, &dn.Status, &dn.CreatedAt, &dn.CurrencyCode,
			); err == nil {
				list = append(list, &dn)
			}
		}
		response.JSON(w, http.StatusOK, list)
		return
	}

	h.mockMu.RLock()
	defer h.mockMu.RUnlock()

	list := make([]*DebitNote, 0, len(h.mockDebitNotes))
	for _, dn := range h.mockDebitNotes {
		list = append(list, dn)
	}

	response.JSON(w, http.StatusOK, list)
}

