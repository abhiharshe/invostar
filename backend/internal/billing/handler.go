package billing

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

// Quotation represents a non-binding sales quotation / estimate.
type Quotation struct {
	ID              uuid.UUID       `json:"id"`
	OrganizationID  uuid.UUID       `json:"organization_id"`
	BranchID        uuid.UUID       `json:"branch_id"`
	QuotationNumber string          `json:"quotation_number"`
	CustomerID      uuid.UUID       `json:"customer_id"`
	CustomerName    string          `json:"customer_name"`
	ValidUntil      time.Time       `json:"valid_until"`
	SubtotalAmount  decimal.Decimal `json:"subtotal_amount"`
	DiscountAmount  decimal.Decimal `json:"discount_amount"`
	TaxAmount       decimal.Decimal `json:"tax_amount"`
	TotalAmount     decimal.Decimal `json:"total_amount"`
	Status          string          `json:"status"` // draft, sent, accepted, rejected, converted
	Notes           string          `json:"notes,omitempty"`
	Items           []QuotationItem `json:"items"`
	CreatedAt       time.Time       `json:"created_at"`
}

// QuotationItem represents a line item in a sales quotation.
type QuotationItem struct {
	ID                  uuid.UUID       `json:"id"`
	QuotationID         uuid.UUID       `json:"quotation_id"`
	VariantID           uuid.UUID       `json:"variant_id"`
	SKU                 string          `json:"sku"`
	ProductName         string          `json:"product_name"`
	UOMID               uuid.UUID       `json:"uom_id"`
	UOMCode             string          `json:"uom_code"`
	UOMConversionFactor decimal.Decimal `json:"uom_conversion_factor"`
	Quantity            decimal.Decimal `json:"quantity"`
	UnitPrice           decimal.Decimal `json:"unit_price"`
	DiscountAmount      decimal.Decimal `json:"discount_amount"`
	TaxAmount           decimal.Decimal `json:"tax_amount"`
	LineTotal           decimal.Decimal `json:"line_total"`
}

// Invoice represents a commercial B2B Tax Invoice.
type Invoice struct {
	ID               uuid.UUID        `json:"id"`
	OrganizationID   uuid.UUID        `json:"organization_id"`
	BranchID         uuid.UUID        `json:"branch_id"`
	WarehouseID      uuid.UUID        `json:"warehouse_id"`
	ProformaID       *uuid.UUID       `json:"proforma_id,omitempty"`
	InvoiceNumber    string           `json:"invoice_number"`
	CustomerID       uuid.UUID        `json:"customer_id"`
	CustomerName     string           `json:"customer_name"`
	CustomerTaxID    string           `json:"customer_tax_id,omitempty"`
	PaymentTermsDays int              `json:"payment_terms_days"`
	DueDate          time.Time        `json:"due_date"`
	SubtotalAmount   decimal.Decimal  `json:"subtotal_amount"`
	DiscountAmount   decimal.Decimal  `json:"discount_amount"`
	TaxAmount        decimal.Decimal  `json:"tax_amount"`
	TotalAmount      decimal.Decimal  `json:"total_amount"`
	PaidAmount       decimal.Decimal  `json:"paid_amount"`
	BalanceDue       decimal.Decimal  `json:"balance_due"`
	Status           string           `json:"status"` // issued, partially_paid, paid, overdue, cancelled
	Notes            string           `json:"notes,omitempty"`
	Items            []InvoiceItem    `json:"items"`
	Payments         []InvoicePayment `json:"payments,omitempty"`
	CreatedAt        time.Time        `json:"created_at"`
}

// InvoiceItem represents a line item on a commercial Tax Invoice.
type InvoiceItem struct {
	ID                  uuid.UUID       `json:"id"`
	InvoiceID           uuid.UUID       `json:"invoice_id"`
	VariantID           uuid.UUID       `json:"variant_id"`
	SKU                 string          `json:"sku"`
	ProductName         string          `json:"product_name"`
	UOMID               uuid.UUID       `json:"uom_id"`
	UOMCode             string          `json:"uom_code"`
	UOMConversionFactor decimal.Decimal `json:"uom_conversion_factor"`
	Quantity            decimal.Decimal `json:"quantity"`
	BaseQuantity        decimal.Decimal `json:"base_quantity"`
	UnitPrice           decimal.Decimal `json:"unit_price"`
	DiscountAmount      decimal.Decimal `json:"discount_amount"`
	TaxAmount           decimal.Decimal `json:"tax_amount"`
	LineTotal           decimal.Decimal `json:"line_total"`
}

// InvoicePayment represents a partial or full payment allocated to an invoice.
type InvoicePayment struct {
	ID             uuid.UUID       `json:"id"`
	OrganizationID uuid.UUID       `json:"organization_id"`
	InvoiceID      uuid.UUID       `json:"invoice_id"`
	PaymentNumber  string          `json:"payment_number"`
	PaymentDate    time.Time       `json:"payment_date"`
	Amount         decimal.Decimal `json:"amount"`
	PaymentMethod  string          `json:"payment_method"` // bank_transfer, cheque, card, cash
	ReferenceCode  string          `json:"reference_code,omitempty"`
	Notes          string          `json:"notes,omitempty"`
	CreatedAt      time.Time       `json:"created_at"`
}

// CreditNote represents a credit note issued for returns or pricing adjustments.
type CreditNote struct {
	ID                 uuid.UUID        `json:"id"`
	OrganizationID     uuid.UUID        `json:"organization_id"`
	InvoiceID          uuid.UUID        `json:"invoice_id"`
	CustomerID         uuid.UUID        `json:"customer_id"`
	CustomerName       string           `json:"customer_name"`
	CreditNoteNumber   string           `json:"credit_note_number"`
	TotalAmount        decimal.Decimal  `json:"total_amount"`
	AllocatedToInvoice decimal.Decimal  `json:"allocated_to_invoice"`
	RefundedAmount     decimal.Decimal  `json:"refunded_amount"`
	Status             string           `json:"status"` // issued, allocated, refunded
	Reason             string           `json:"reason"`
	Items              []CreditNoteItem `json:"items,omitempty"`
	CreatedAt          time.Time        `json:"created_at"`
}

// CreditNoteItem represents an item returned or adjusted under a credit note.
type CreditNoteItem struct {
	ID              uuid.UUID       `json:"id"`
	CreditNoteID    uuid.UUID       `json:"credit_note_id"`
	InvoiceItemID   *uuid.UUID      `json:"invoice_item_id,omitempty"`
	VariantID       uuid.UUID       `json:"variant_id"`
	Quantity        decimal.Decimal `json:"quantity"`
	UnitPrice       decimal.Decimal `json:"unit_price"`
	TaxAmount       decimal.Decimal `json:"tax_amount"`
	LineTotal       decimal.Decimal `json:"line_total"`
	InventoryAction string          `json:"inventory_action"` // restock, quarantine_damaged, write_off
}

// CreateInvoiceRequest is the payload to generate a new commercial tax invoice.
type CreateInvoiceRequest struct {
	BranchID         uuid.UUID               `json:"branch_id"`
	WarehouseID      uuid.UUID               `json:"warehouse_id"`
	CustomerID       uuid.UUID               `json:"customer_id"`
	CustomerName     string                  `json:"customer_name"`
	CustomerTaxID    string                  `json:"customer_tax_id,omitempty"`
	PaymentTermsDays int                     `json:"payment_terms_days"`
	Notes            string                  `json:"notes,omitempty"`
	Items            []CreateInvoiceLineItem `json:"items"`
}

type CreateInvoiceLineItem struct {
	VariantID           uuid.UUID       `json:"variant_id"`
	SKU                 string          `json:"sku"`
	ProductName         string          `json:"product_name"`
	UOMID               uuid.UUID       `json:"uom_id"`
	UOMCode             string          `json:"uom_code"`
	UOMConversionFactor decimal.Decimal `json:"uom_conversion_factor"`
	Quantity            decimal.Decimal `json:"quantity"`
	UnitPrice           decimal.Decimal `json:"unit_price"`
	DiscountAmount      decimal.Decimal `json:"discount_amount"`
	TaxRatePercent      decimal.Decimal `json:"tax_rate_percent"`
}

// RecordPaymentRequest is the payload to record customer settlement.
type RecordPaymentRequest struct {
	Amount        decimal.Decimal `json:"amount"`
	PaymentMethod string          `json:"payment_method"`
	ReferenceCode string          `json:"reference_code,omitempty"`
	Notes         string          `json:"notes,omitempty"`
}

// CreateCreditNoteRequest is the payload to issue a credit note.
type CreateCreditNoteRequest struct {
	Reason             string                  `json:"reason"`
	AllocateToInvoice  bool                    `json:"allocate_to_invoice"`
	Items              []CreateCreditLineItem  `json:"items"`
}

type CreateCreditLineItem struct {
	InvoiceItemID   *uuid.UUID      `json:"invoice_item_id,omitempty"`
	VariantID       uuid.UUID       `json:"variant_id"`
	Quantity        decimal.Decimal `json:"quantity"`
	UnitPrice       decimal.Decimal `json:"unit_price"`
	TaxAmount       decimal.Decimal `json:"tax_amount"`
	InventoryAction string          `json:"inventory_action"`
}

// Handler manages HTTP requests for B2B billing and commercial sales.
type Handler struct {
	db              *pgxpool.Pool
	mockMu          sync.RWMutex
	mockInvoices    map[string]*Invoice
	mockQuotations  map[string]*Quotation
	mockCreditNotes map[string]*CreditNote
}

// NewHandler constructs a billing handler.
func NewHandler(db *pgxpool.Pool) *Handler {
	h := &Handler{
		db:              db,
		mockInvoices:    make(map[string]*Invoice),
		mockQuotations:  make(map[string]*Quotation),
		mockCreditNotes: make(map[string]*CreditNote),
	}
	h.seedSampleData()
	return h
}

func (h *Handler) seedSampleData() {
	custID := uuid.MustParse("c1000000-0000-0000-0000-000000000001")
	orgID := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	branchID := uuid.MustParse("b1000000-0000-0000-0000-000000000001")
	whID := uuid.MustParse("a1000000-0000-0000-0000-000000000001")
	invID1 := uuid.MustParse("e1000000-0000-0000-0000-000000000001")

	// Sample Initial Invoice
	inv1 := &Invoice{
		ID:               invID1,
		OrganizationID:   orgID,
		BranchID:         branchID,
		WarehouseID:      whID,
		InvoiceNumber:    "INV-2026-0001",
		CustomerID:       custID,
		CustomerName:     "Apex Commercial Logistics",
		CustomerTaxID:    "US-TAX-89218",
		PaymentTermsDays: 30,
		DueDate:          time.Now().AddDate(0, 0, 30),
		SubtotalAmount:   decimal.NewFromFloat(5000.00),
		DiscountAmount:   decimal.NewFromFloat(200.00),
		TaxAmount:        decimal.NewFromFloat(480.00),
		TotalAmount:      decimal.NewFromFloat(5280.00),
		PaidAmount:       decimal.NewFromFloat(2000.00),
		BalanceDue:       decimal.NewFromFloat(3280.00),
		Status:           "partially_paid",
		Notes:            "Payment via Wire Transfer Net-30",
		CreatedAt:        time.Now().AddDate(0, 0, -5),
		Items: []InvoiceItem{
			{
				ID:                  uuid.New(),
				InvoiceID:           invID1,
				VariantID:           uuid.MustParse("f1000000-0000-0000-0000-000000000001"),
				SKU:                 "AP-TEE-BLK-XL",
				ProductName:         "Classic Crewneck Tee - XL (Wholesale Pack)",
				UOMID:               uuid.MustParse("d1000000-0000-0000-0000-000000000003"),
				UOMCode:             "BOX",
				UOMConversionFactor: decimal.NewFromInt(12),
				Quantity:            decimal.NewFromInt(20),
				BaseQuantity:        decimal.NewFromInt(240),
				UnitPrice:           decimal.NewFromFloat(250.00),
				DiscountAmount:      decimal.NewFromFloat(200.00),
				TaxAmount:           decimal.NewFromFloat(480.00),
				LineTotal:           decimal.NewFromFloat(5280.00),
			},
		},
		Payments: []InvoicePayment{
			{
				ID:             uuid.New(),
				OrganizationID: orgID,
				InvoiceID:      invID1,
				PaymentNumber:  "PAY-2026-0001",
				PaymentDate:    time.Now().AddDate(0, 0, -2),
				Amount:         decimal.NewFromFloat(2000.00),
				PaymentMethod:  "bank_transfer",
				ReferenceCode:  "WIRE-REF-99214A",
				CreatedAt:      time.Now().AddDate(0, 0, -2),
			},
		},
	}

	h.mockInvoices[inv1.ID.String()] = inv1

	// Sample Quotation
	qtID := uuid.MustParse("a2000000-0000-0000-0000-000000000001")
	h.mockQuotations[qtID.String()] = &Quotation{
		ID:              qtID,
		OrganizationID:  orgID,
		BranchID:        branchID,
		QuotationNumber: "QT-2026-0042",
		CustomerID:      custID,
		CustomerName:    "Apex Commercial Logistics",
		ValidUntil:      time.Now().AddDate(0, 0, 14),
		SubtotalAmount:  decimal.NewFromFloat(3200.00),
		DiscountAmount:  decimal.Zero,
		TaxAmount:       decimal.NewFromFloat(320.00),
		TotalAmount:     decimal.NewFromFloat(3520.00),
		Status:          "sent",
		Notes:           "Bulk shipment quotation valid for 14 calendar days",
		CreatedAt:       time.Now().AddDate(0, 0, -3),
		Items: []QuotationItem{
			{
				ID:                  uuid.New(),
				QuotationID:         qtID,
				VariantID:           uuid.MustParse("f1000000-0000-0000-0000-000000000002"),
				SKU:                 "BV-COL-500ML",
				ProductName:         "Cold-Pressed Sparkling Cola (Pallet)",
				UOMID:               uuid.MustParse("d1000000-0000-0000-0000-000000000004"),
				UOMCode:             "PALLET",
				UOMConversionFactor: decimal.NewFromInt(1440),
				Quantity:            decimal.NewFromInt(2),
				UnitPrice:           decimal.NewFromFloat(1600.00),
				DiscountAmount:      decimal.Zero,
				TaxAmount:           decimal.NewFromFloat(320.00),
				LineTotal:           decimal.NewFromFloat(3520.00),
			},
		},
	}
}

// Routes mounts the billing endpoints.
func (h *Handler) Routes() chi.Router {
	r := chi.NewRouter()

	r.Get("/invoices", h.ListInvoices)
	r.Post("/invoices", h.CreateInvoice)
	r.Get("/invoices/{id}", h.GetInvoice)
	r.Post("/invoices/{id}/payments", h.RecordPayment)
	r.Post("/invoices/{id}/credit-notes", h.CreateCreditNote)
	r.Get("/invoices/{id}/pdf-data", h.GetInvoicePdfData)

	r.Get("/quotations", h.ListQuotations)
	r.Post("/quotations", h.CreateQuotation)
	r.Post("/quotations/{id}/convert", h.ConvertQuotationToInvoice)

	r.Get("/credit-notes", h.ListCreditNotes)

	return r
}

// ListInvoices returns all commercial tax invoices.
func (h *Handler) ListInvoices(w http.ResponseWriter, r *http.Request) {
	h.mockMu.RLock()
	defer h.mockMu.RUnlock()

	statusFilter := r.URL.Query().Get("status")
	list := make([]*Invoice, 0, len(h.mockInvoices))

	for _, inv := range h.mockInvoices {
		if statusFilter != "" && inv.Status != statusFilter {
			continue
		}
		list = append(list, inv)
	}

	response.JSON(w, http.StatusOK, list)
}

// CreateInvoice registers a new B2B commercial invoice.
func (h *Handler) CreateInvoice(w http.ResponseWriter, r *http.Request) {
	var req CreateInvoiceRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_JSON", "Malformed request body")
		return
	}

	if len(req.Items) == 0 {
		response.Error(w, http.StatusBadRequest, "EMPTY_ITEMS", "Invoice must contain at least one line item")
		return
	}

	invoiceID := uuid.New()
	subtotal := decimal.Zero
	discountTotal := decimal.Zero
	taxTotal := decimal.Zero

	items := make([]InvoiceItem, len(req.Items))
	for i, it := range req.Items {
		lineGross := it.UnitPrice.Mul(it.Quantity)
		lineSubtotal := lineGross.Sub(it.DiscountAmount)
		lineTax := lineSubtotal.Mul(it.TaxRatePercent).Div(decimal.NewFromInt(100))
		lineTotal := lineSubtotal.Add(lineTax)

		subtotal = subtotal.Add(lineSubtotal)
		discountTotal = discountTotal.Add(it.DiscountAmount)
		taxTotal = taxTotal.Add(lineTax)

		baseQty := it.Quantity.Mul(it.UOMConversionFactor)

		items[i] = InvoiceItem{
			ID:                  uuid.New(),
			InvoiceID:           invoiceID,
			VariantID:           it.VariantID,
			SKU:                 it.SKU,
			ProductName:         it.ProductName,
			UOMID:               it.UOMID,
			UOMCode:             it.UOMCode,
			UOMConversionFactor: it.UOMConversionFactor,
			Quantity:            it.Quantity,
			BaseQuantity:        baseQty,
			UnitPrice:           it.UnitPrice,
			DiscountAmount:      it.DiscountAmount,
			TaxAmount:           lineTax,
			LineTotal:           lineTotal,
		}
	}

	totalAmount := subtotal.Add(taxTotal)
	dueDate := time.Now().AddDate(0, 0, req.PaymentTermsDays)
	if req.PaymentTermsDays <= 0 {
		dueDate = time.Now()
	}

	invoice := &Invoice{
		ID:               invoiceID,
		OrganizationID:   uuid.MustParse("00000000-0000-0000-0000-000000000001"),
		BranchID:         req.BranchID,
		WarehouseID:      req.WarehouseID,
		InvoiceNumber:    fmt.Sprintf("INV-%s-%04d", time.Now().Format("20060102"), len(h.mockInvoices)+1),
		CustomerID:       req.CustomerID,
		CustomerName:     req.CustomerName,
		CustomerTaxID:    req.CustomerTaxID,
		PaymentTermsDays: req.PaymentTermsDays,
		DueDate:          dueDate,
		SubtotalAmount:   subtotal,
		DiscountAmount:   discountTotal,
		TaxAmount:        taxTotal,
		TotalAmount:      totalAmount,
		PaidAmount:       decimal.Zero,
		BalanceDue:       totalAmount,
		Status:           "issued",
		Notes:            req.Notes,
		Items:            items,
		Payments:         []InvoicePayment{},
		CreatedAt:        time.Now().UTC(),
	}

	h.mockMu.Lock()
	h.mockInvoices[invoice.ID.String()] = invoice
	h.mockMu.Unlock()

	response.JSON(w, http.StatusCreated, invoice)
}

// GetInvoice returns invoice details by ID.
func (h *Handler) GetInvoice(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")

	h.mockMu.RLock()
	inv, found := h.mockInvoices[idStr]
	h.mockMu.RUnlock()

	if !found {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "Invoice not found")
		return
	}

	response.JSON(w, http.StatusOK, inv)
}

// RecordPayment records a full or partial customer settlement against open balance.
func (h *Handler) RecordPayment(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")

	var req RecordPaymentRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_JSON", "Malformed request body")
		return
	}

	if req.Amount.LessThanOrEqual(decimal.Zero) {
		response.Error(w, http.StatusBadRequest, "INVALID_AMOUNT", "Payment amount must be greater than zero")
		return
	}

	h.mockMu.Lock()
	defer h.mockMu.Unlock()

	inv, found := h.mockInvoices[idStr]
	if !found {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "Invoice not found")
		return
	}

	if inv.Status == "paid" || inv.BalanceDue.LessThanOrEqual(decimal.Zero) {
		response.Error(w, http.StatusBadRequest, "ALREADY_PAID", "Invoice is already fully settled")
		return
	}

	if req.Amount.GreaterThan(inv.BalanceDue) {
		response.Error(w, http.StatusBadRequest, "EXCEEDS_BALANCE", fmt.Sprintf("Payment amount %s exceeds balance due %s", req.Amount, inv.BalanceDue))
		return
	}

	payment := InvoicePayment{
		ID:             uuid.New(),
		OrganizationID: inv.OrganizationID,
		InvoiceID:      inv.ID,
		PaymentNumber:  fmt.Sprintf("PAY-%s-%04d", time.Now().Format("20060102"), len(inv.Payments)+1),
		PaymentDate:    time.Now().UTC(),
		Amount:         req.Amount,
		PaymentMethod:  req.PaymentMethod,
		ReferenceCode:  req.ReferenceCode,
		Notes:          req.Notes,
		CreatedAt:      time.Now().UTC(),
	}

	inv.Payments = append(inv.Payments, payment)
	inv.PaidAmount = inv.PaidAmount.Add(req.Amount)
	inv.BalanceDue = inv.TotalAmount.Sub(inv.PaidAmount)

	if inv.BalanceDue.LessThanOrEqual(decimal.Zero) {
		inv.Status = "paid"
		inv.BalanceDue = decimal.Zero
	} else {
		inv.Status = "partially_paid"
	}

	response.JSON(w, http.StatusOK, map[string]interface{}{
		"invoice": inv,
		"payment": payment,
	})
}

// CreateCreditNote issues a credit note against an invoice.
func (h *Handler) CreateCreditNote(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")

	var req CreateCreditNoteRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_JSON", "Malformed request body")
		return
	}

	h.mockMu.Lock()
	defer h.mockMu.Unlock()

	inv, found := h.mockInvoices[idStr]
	if !found {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "Invoice not found")
		return
	}

	creditNoteID := uuid.New()
	totalCredit := decimal.Zero
	items := make([]CreditNoteItem, len(req.Items))

	for i, it := range req.Items {
		lineTotal := it.UnitPrice.Mul(it.Quantity).Add(it.TaxAmount)
		totalCredit = totalCredit.Add(lineTotal)

		action := it.InventoryAction
		if action == "" {
			action = "restock"
		}

		items[i] = CreditNoteItem{
			ID:              uuid.New(),
			CreditNoteID:    creditNoteID,
			InvoiceItemID:   it.InvoiceItemID,
			VariantID:       it.VariantID,
			Quantity:        it.Quantity,
			UnitPrice:       it.UnitPrice,
			TaxAmount:       it.TaxAmount,
			LineTotal:       lineTotal,
			InventoryAction: action,
		}
	}

	if totalCredit.GreaterThan(inv.TotalAmount) {
		response.Error(w, http.StatusBadRequest, "EXCEEDS_INVOICE", "Credit note amount exceeds total invoice value")
		return
	}

	allocatedToInvoice := decimal.Zero
	if req.AllocateToInvoice {
		allocatedToInvoice = totalCredit
		if allocatedToInvoice.GreaterThan(inv.BalanceDue) {
			allocatedToInvoice = inv.BalanceDue
		}
		inv.BalanceDue = inv.BalanceDue.Sub(allocatedToInvoice)
		if inv.BalanceDue.LessThanOrEqual(decimal.Zero) {
			inv.BalanceDue = decimal.Zero
			inv.Status = "paid"
		}
	}

	cn := &CreditNote{
		ID:                 creditNoteID,
		OrganizationID:     inv.OrganizationID,
		InvoiceID:          inv.ID,
		CustomerID:         inv.CustomerID,
		CustomerName:       inv.CustomerName,
		CreditNoteNumber:   fmt.Sprintf("CRN-%s-%04d", time.Now().Format("20060102"), len(h.mockCreditNotes)+1),
		TotalAmount:        totalCredit,
		AllocatedToInvoice: allocatedToInvoice,
		RefundedAmount:     totalCredit.Sub(allocatedToInvoice),
		Status:             "issued",
		Reason:             req.Reason,
		Items:              items,
		CreatedAt:          time.Now().UTC(),
	}

	h.mockCreditNotes[cn.ID.String()] = cn

	response.JSON(w, http.StatusCreated, cn)
}

// GetInvoicePdfData returns layout metadata for branded PDF printing.
func (h *Handler) GetInvoicePdfData(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")

	h.mockMu.RLock()
	inv, found := h.mockInvoices[idStr]
	h.mockMu.RUnlock()

	if !found {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "Invoice not found")
		return
	}

	pdfData := map[string]interface{}{
		"brand": map[string]interface{}{
			"company_name": "Invostar Retail & Wholesale Corp.",
			"primary_color": "#766a7a",
			"tax_id": "US-VAT-9021-99",
			"address": "123 Commercial Boulevard, Suite 500, New York, NY 10001",
			"phone": "+1 (555) 019-2830",
			"bank_details": map[string]string{
				"bank_name": "JPMorgan Chase Commercial",
				"account_name": "Invostar Wholesale Operating",
				"account_number": "98234-8821-002",
				"routing_swift": "CHASUS33",
			},
		},
		"invoice": inv,
	}

	response.JSON(w, http.StatusOK, pdfData)
}

// ListQuotations returns all quotations.
func (h *Handler) ListQuotations(w http.ResponseWriter, r *http.Request) {
	h.mockMu.RLock()
	defer h.mockMu.RUnlock()

	list := make([]*Quotation, 0, len(h.mockQuotations))
	for _, q := range h.mockQuotations {
		list = append(list, q)
	}

	response.JSON(w, http.StatusOK, list)
}

// CreateQuotation creates a new sales proposal.
func (h *Handler) CreateQuotation(w http.ResponseWriter, r *http.Request) {
	var req Quotation
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_JSON", "Malformed request body")
		return
	}

	req.ID = uuid.New()
	req.OrganizationID = uuid.MustParse("00000000-0000-0000-0000-000000000001")
	req.QuotationNumber = fmt.Sprintf("QT-%s-%04d", time.Now().Format("20060102"), len(h.mockQuotations)+1)
	req.Status = "draft"
	req.CreatedAt = time.Now().UTC()

	h.mockMu.Lock()
	h.mockQuotations[req.ID.String()] = &req
	h.mockMu.Unlock()

	response.JSON(w, http.StatusCreated, req)
}

// ConvertQuotationToInvoice turns an accepted quote into a commercial tax invoice.
func (h *Handler) ConvertQuotationToInvoice(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")

	h.mockMu.Lock()
	defer h.mockMu.Unlock()

	q, found := h.mockQuotations[idStr]
	if !found {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "Quotation not found")
		return
	}

	q.Status = "converted"

	invID := uuid.New()
	invoiceItems := make([]InvoiceItem, len(q.Items))
	for i, it := range q.Items {
		invoiceItems[i] = InvoiceItem{
			ID:                  uuid.New(),
			InvoiceID:           invID,
			VariantID:           it.VariantID,
			SKU:                 it.SKU,
			ProductName:         it.ProductName,
			UOMID:               it.UOMID,
			UOMCode:             it.UOMCode,
			UOMConversionFactor: it.UOMConversionFactor,
			Quantity:            it.Quantity,
			BaseQuantity:        it.Quantity.Mul(it.UOMConversionFactor),
			UnitPrice:           it.UnitPrice,
			DiscountAmount:      it.DiscountAmount,
			TaxAmount:           it.TaxAmount,
			LineTotal:           it.LineTotal,
		}
	}

	inv := &Invoice{
		ID:               invID,
		OrganizationID:   q.OrganizationID,
		BranchID:         q.BranchID,
		WarehouseID:      uuid.MustParse("a1000000-0000-0000-0000-000000000001"),
		InvoiceNumber:    fmt.Sprintf("INV-%s-%04d", time.Now().Format("20060102"), len(h.mockInvoices)+1),
		CustomerID:       q.CustomerID,
		CustomerName:     q.CustomerName,
		PaymentTermsDays: 30,
		DueDate:          time.Now().AddDate(0, 0, 30),
		SubtotalAmount:   q.SubtotalAmount,
		DiscountAmount:   q.DiscountAmount,
		TaxAmount:        q.TaxAmount,
		TotalAmount:      q.TotalAmount,
		PaidAmount:       decimal.Zero,
		BalanceDue:       q.TotalAmount,
		Status:           "issued",
		Notes:            fmt.Sprintf("Converted from Quotation %s", q.QuotationNumber),
		Items:            invoiceItems,
		Payments:         []InvoicePayment{},
		CreatedAt:        time.Now().UTC(),
	}

	h.mockInvoices[inv.ID.String()] = inv

	response.JSON(w, http.StatusCreated, inv)
}

// ListCreditNotes returns all credit notes.
func (h *Handler) ListCreditNotes(w http.ResponseWriter, r *http.Request) {
	h.mockMu.RLock()
	defer h.mockMu.RUnlock()

	list := make([]*CreditNote, 0, len(h.mockCreditNotes))
	for _, cn := range h.mockCreditNotes {
		list = append(list, cn)
	}

	response.JSON(w, http.StatusOK, list)
}
