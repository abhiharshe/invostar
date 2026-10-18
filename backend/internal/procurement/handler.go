package procurement

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/invostar/invostar/pkg/response"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
)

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
	BatchNumber      string          `json:"batch_number,omitempty"`
	ExpiryDate       *time.Time      `json:"expiry_date,omitempty"`
}

type CreateVendorBillRequest struct {
	PurchaseOrderID *uuid.UUID            `json:"purchase_order_id,omitempty"`
	VendorID        uuid.UUID             `json:"vendor_id"`
	VendorName      string                `json:"vendor_name"`
	BillNumber      string                `json:"bill_number"`
	PaymentTermsDays int                  `json:"payment_terms_days"`
	TotalAmount     decimal.Decimal       `json:"total_amount"`
	BilledItems     []VendorBillBilledItem `json:"billed_items"`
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
}

type CreateDebitNoteRequest struct {
	TotalAmount       decimal.Decimal `json:"total_amount"`
	Reason            string          `json:"reason"`
	AllocateToBill    bool            `json:"allocate_to_bill"`
}

// Handler manages procurement operations.
type Handler struct {
	db              *pgxpool.Pool
	mockMu          sync.RWMutex
	mockPOs         map[string]*PurchaseOrder
	mockGRNs        map[string]*GoodsReceivedNote
	mockVendorBills map[string]*VendorBill
	mockDebitNotes  map[string]*DebitNote
}

// NewHandler constructs the procurement handler.
func NewHandler(db *pgxpool.Pool) *Handler {
	h := &Handler{
		db:              db,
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

	r.Get("/purchase-orders", h.ListPurchaseOrders)
	r.Post("/purchase-orders", h.CreatePurchaseOrder)
	r.Get("/purchase-orders/{id}", h.GetPurchaseOrder)
	r.Post("/purchase-orders/{id}/grn", h.ReceiveGRN)

	r.Get("/grns", h.ListGRNs)

	r.Get("/vendor-bills", h.ListVendorBills)
	r.Post("/vendor-bills", h.CreateVendorBill)
	r.Post("/vendor-bills/{id}/payments", h.RecordVendorPayment)
	r.Post("/vendor-bills/{id}/debit-notes", h.CreateDebitNote)

	r.Get("/debit-notes", h.ListDebitNotes)

	return r
}

// ListPurchaseOrders returns all purchase orders.
func (h *Handler) ListPurchaseOrders(w http.ResponseWriter, r *http.Request) {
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
			BaseQuantityReceived: it.QuantityReceived.Mul(convFactor),
			BatchNumber:          it.BatchNumber,
			ExpiryDate:           it.ExpiryDate,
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
	h.mockMu.RLock()
	defer h.mockMu.RUnlock()

	list := make([]*DebitNote, 0, len(h.mockDebitNotes))
	for _, dn := range h.mockDebitNotes {
		list = append(list, dn)
	}

	response.JSON(w, http.StatusOK, list)
}

