package billing

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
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
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
)

// ledger posts balanced journal entries for invoices and payments (stateless).
var ledger = accounting.NewService()

func getOrganizationID(r *http.Request) uuid.UUID {
	if id, ok := authctx.FromContext(r.Context()); ok && id.OrganizationID != uuid.Nil {
		return id.OrganizationID
	}
	// No identity: never default to a real tenant. Routers reject such requests earlier
	// (authctx.RequireOrganization); uuid.Nil matches no row.
	return uuid.Nil
}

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
	CurrencyCode     string           `json:"currency_code"`
	ExchangeRate     decimal.Decimal  `json:"exchange_rate"`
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
	// CreditedQuantity is what credit notes already returned against this line (detail view only).
	CreditedQuantity decimal.Decimal `json:"credited_quantity"`
}

// InvoicePayment represents a partial or full payment allocated to an invoice.
type InvoicePayment struct {
	ID             uuid.UUID       `json:"id"`
	OrganizationID uuid.UUID       `json:"organization_id"`
	InvoiceID      uuid.UUID       `json:"invoice_id"`
	PaymentNumber  string          `json:"payment_number"`
	PaymentDate    time.Time       `json:"payment_date"`
	Amount                 decimal.Decimal  `json:"amount"`
	PaymentMethod          string           `json:"payment_method"` // bank_transfer, cheque, card, cash, store_credit
	ReferenceCode          string           `json:"reference_code,omitempty"`
	Notes                  string           `json:"notes,omitempty"`
	SettlementExchangeRate *decimal.Decimal `json:"settlement_exchange_rate,omitempty"`
	RealizedFXGainLoss     decimal.Decimal  `json:"realized_fx_gain_loss"`
	CreatedAt              time.Time        `json:"created_at"`
}

// CreditNote represents a credit note issued for returns or pricing adjustments.
type CreditNote struct {
	ID                 uuid.UUID        `json:"id"`
	OrganizationID     uuid.UUID        `json:"organization_id"`
	InvoiceID          uuid.UUID        `json:"invoice_id"`
	CustomerID         uuid.UUID        `json:"customer_id"`
	CustomerName       string           `json:"customer_name"`
	InvoiceNumber      string           `json:"invoice_number,omitempty"`
	CurrencyCode       string           `json:"currency_code,omitempty"` // the invoice's
	CreditNoteNumber   string           `json:"credit_note_number"`
	TotalAmount        decimal.Decimal  `json:"total_amount"`
	AllocatedToInvoice decimal.Decimal  `json:"allocated_to_invoice"`
	RefundedAmount     decimal.Decimal  `json:"refunded_amount"`
	StoreCreditAmount  decimal.Decimal  `json:"store_credit_amount"`
	SettlementMode     string           `json:"settlement_mode"`         // allocate, store_credit, refund
	RefundMethod       string           `json:"refund_method,omitempty"` // cash, bank_transfer
	Status             string           `json:"status"`                  // issued, allocated, refunded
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
	SKU             string          `json:"sku,omitempty"`
	ProductName     string          `json:"product_name,omitempty"`
}

// CreateInvoiceRequest is the payload to generate a new commercial tax invoice.
type CreateInvoiceRequest struct {
	BranchID         uuid.UUID               `json:"branch_id"`
	WarehouseID      uuid.UUID               `json:"warehouse_id"`
	CustomerID       uuid.UUID               `json:"customer_id"`
	CustomerName     string                  `json:"customer_name"`
	CustomerTaxID    string                  `json:"customer_tax_id,omitempty"`
	PaymentTermsDays int                     `json:"payment_terms_days"`
	CurrencyCode     string                  `json:"currency_code,omitempty"`
	ExchangeRate     decimal.Decimal         `json:"exchange_rate,omitempty"`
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
	ExchangeRate  decimal.Decimal `json:"exchange_rate,omitempty"`
}

// CreateCreditNoteRequest is the payload to issue a credit note.
type CreateCreditNoteRequest struct {
	InvoiceID         uuid.UUID              `json:"invoice_id,omitempty"`
	Reason            string                 `json:"reason"`
	AllocateToInvoice bool                   `json:"allocate_to_invoice"`
	// SettlementMode is allocate, store_credit or refund. Empty falls back to allocate when
	// AllocateToInvoice is set and store_credit otherwise (the old behaviour).
	SettlementMode string `json:"settlement_mode,omitempty"`
	// RefundMethod (cash or bank_transfer) is required when the note refunds money.
	RefundMethod string `json:"refund_method,omitempty"`
	Amount            decimal.Decimal        `json:"amount,omitempty"`
	Items             []CreateCreditLineItem `json:"items"`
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
	authMiddleware  func(http.Handler) http.Handler
	mockMu          sync.RWMutex
	mockInvoices    map[string]*Invoice
	mockQuotations  map[string]*Quotation
	mockCreditNotes map[string]*CreditNote
}

// NewHandler constructs a billing handler.
func NewHandler(db *pgxpool.Pool, authMiddleware ...func(http.Handler) http.Handler) *Handler {
	var mw func(http.Handler) http.Handler
	if len(authMiddleware) > 0 {
		mw = authMiddleware[0]
	}
	h := &Handler{
		db:              db,
		authMiddleware:  mw,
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

	if h.authMiddleware != nil {
		r.Use(h.authMiddleware)
	}
	r.Use(authctx.RequireOrganization)

	need := rbac.RequirePermission

	r.With(need(rbac.InvoicingInvoiceView)).Get("/invoices", h.ListInvoices)
	r.With(need(rbac.InvoicingInvoiceCreate)).Post("/invoices", h.CreateInvoice)
	r.With(need(rbac.InvoicingInvoiceView)).Get("/invoices/{id}", h.GetInvoice)
	r.With(need(rbac.InvoicingInvoiceCreate)).Put("/invoices/{id}", h.UpdateInvoice)
	r.With(need(rbac.InvoicingPaymentRecord)).Post("/invoices/{id}/payments", h.RecordPayment)
	r.With(need(rbac.InvoicingInvoiceCancel)).Post("/invoices/{id}/cancel", h.CancelInvoice)
	r.With(need(rbac.InvoicingCreditNoteCreate)).Post("/invoices/{id}/credit-notes", h.CreateCreditNote)
	r.With(need(rbac.InvoicingPaymentRecord)).Post("/payments/allocate", h.AllocatePayment)
	r.With(need(rbac.InvoicingInvoiceView)).Get("/invoices/{id}/pdf-data", h.GetInvoicePdfData)
	r.With(need(rbac.InvoicingInvoiceCreate)).Post("/invoices/{id}/email", h.EmailInvoice)

	r.With(need(rbac.InvoicingQuoteView)).Get("/quotations", h.ListQuotations)
	r.With(need(rbac.InvoicingQuoteCreate)).Post("/quotations", h.CreateQuotation)
	r.With(need(rbac.InvoicingInvoiceCreate)).Post("/quotations/{id}/convert", h.ConvertQuotationToInvoice)

	r.With(need(rbac.InvoicingInvoiceView)).Get("/credit-notes", h.ListCreditNotes)
	r.With(need(rbac.InvoicingInvoiceView)).Get("/credit-notes/{id}", h.GetCreditNote)
	r.With(need(rbac.InvoicingCreditNoteCreate)).Post("/credit-notes", h.CreateCreditNote)

	r.With(need(rbac.InvoicingInvoiceView)).Get("/challans", h.ListChallans)
	r.With(need(rbac.InvoicingInvoiceCreate)).Post("/challans", h.CreateChallan)
	r.With(need(rbac.InvoicingInvoiceView)).Get("/challans/{id}", h.GetChallan)
	r.With(need(rbac.InvoicingInvoiceCreate)).Post("/challans/{id}/dispatch", h.DispatchChallan)
	r.With(need(rbac.InvoicingInvoiceCreate)).Post("/challans/{id}/deliver", h.DeliverChallan)
	r.With(need(rbac.InvoicingInvoiceCancel)).Post("/challans/{id}/cancel", h.CancelChallan)

	return r
}

// ListInvoices returns all commercial tax invoices.
func (h *Handler) ListInvoices(w http.ResponseWriter, r *http.Request) {
	if h.db != nil {
		orgID := getOrganizationID(r)
		statusFilter := r.URL.Query().Get("status")
		customerFilter := r.URL.Query().Get("customer_id")
		branchFilter := r.URL.Query().Get("branch_id")

		query := `
			SELECT i.id, i.organization_id, i.branch_id, i.warehouse_id, i.proforma_id,
			       i.invoice_number, i.customer_id, COALESCE(c.name, 'Customer') as customer_name,
			       COALESCE(c.tax_id, '') as customer_tax_id, i.payment_terms_days, i.due_date,
			       i.subtotal_amount, i.discount_amount, i.tax_amount, i.total_amount,
			       i.paid_amount, i.balance_due, i.currency_code, i.exchange_rate,
			       i.status, COALESCE(i.notes, '') as notes, i.created_at
			FROM invoices i
			LEFT JOIN customers c ON c.id = i.customer_id
			WHERE i.organization_id = $1
		`
		args := []interface{}{orgID}
		argIdx := 2

		if statusFilter != "" {
			query += fmt.Sprintf(" AND i.status = $%d", argIdx)
			args = append(args, statusFilter)
			argIdx++
		}
		if customerFilter != "" {
			if custUUID, err := uuid.Parse(customerFilter); err == nil {
				query += fmt.Sprintf(" AND i.customer_id = $%d", argIdx)
				args = append(args, custUUID)
				argIdx++
			}
		}
		if branchFilter != "" {
			if brUUID, err := uuid.Parse(branchFilter); err == nil {
				query += fmt.Sprintf(" AND i.branch_id = $%d", argIdx)
				args = append(args, brUUID)
				argIdx++
			}
		}

		query += " ORDER BY i.created_at DESC"

		rows, err := h.db.Query(r.Context(), query, args...)
		if err != nil {
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to query invoices")
			return
		}
		defer rows.Close()

		invoices := make([]*Invoice, 0)
		for rows.Next() {
			var inv Invoice
			var dueDate time.Time
			err := rows.Scan(
				&inv.ID, &inv.OrganizationID, &inv.BranchID, &inv.WarehouseID, &inv.ProformaID,
				&inv.InvoiceNumber, &inv.CustomerID, &inv.CustomerName, &inv.CustomerTaxID,
				&inv.PaymentTermsDays, &dueDate, &inv.SubtotalAmount, &inv.DiscountAmount,
				&inv.TaxAmount, &inv.TotalAmount, &inv.PaidAmount, &inv.BalanceDue,
				&inv.CurrencyCode, &inv.ExchangeRate, &inv.Status, &inv.Notes, &inv.CreatedAt,
			)
			if err != nil {
				response.Error(w, http.StatusInternalServerError, "SCAN_ERROR", "Failed to scan invoice")
				return
			}
			inv.DueDate = dueDate
			inv.Items = []InvoiceItem{}
			inv.Payments = []InvoicePayment{}
			invoices = append(invoices, &inv)
		}

		response.JSON(w, http.StatusOK, invoices)
		return
	}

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
	items, subtotal, discountTotal, taxTotal, lineErr := buildInvoiceLines(invoiceID, req.Items)
	if lineErr != nil {
		writeLookupError(w, lineErr, "validating invoice lines")
		return
	}

	totalAmount := subtotal.Add(taxTotal)
	dueDate := time.Now().AddDate(0, 0, req.PaymentTermsDays)
	if req.PaymentTermsDays <= 0 {
		dueDate = time.Now()
	}

	orgID := getOrganizationID(r)

	if h.db != nil {
		ctx := r.Context()
		tx, err := h.db.Begin(ctx)
		if err != nil {
			slog.Error("begin invoice transaction", "error", err, "organization_id", orgID)
			response.Error(w, http.StatusInternalServerError, "TX_ERROR", "Failed to start database transaction")
			return
		}
		defer tx.Rollback(ctx)

		// Every referenced record must belong to the caller's organization; defaults are
		// deterministic (oldest active) and a missing one is a 422, never a guess.
		if req.BranchID, err = resolveBranch(ctx, tx, orgID, req.BranchID); err != nil {
			writeLookupError(w, err, "resolving invoice branch", "organization_id", orgID)
			return
		}
		if req.WarehouseID, err = resolveWarehouse(ctx, tx, orgID, req.WarehouseID); err != nil {
			writeLookupError(w, err, "resolving invoice warehouse", "organization_id", orgID)
			return
		}
		if err := requireCustomer(ctx, tx, orgID, req.CustomerID); err != nil {
			writeLookupError(w, err, "resolving invoice customer", "organization_id", orgID)
			return
		}
		for i := range items {
			if items[i].UOMID, err = resolveLineRefs(ctx, tx, orgID, items[i].VariantID, items[i].UOMID); err != nil {
				writeLookupError(w, err, "resolving invoice line references", "organization_id", orgID)
				return
			}
		}

		seq, err := accounting.NextDocumentSequenceTx(ctx, tx, orgID, accounting.SeqInvoice)
		if err != nil {
			slog.Error("numbering invoice", "error", err, "organization_id", orgID)
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to number the invoice")
			return
		}
		invoiceNumber := fmt.Sprintf("INV-%s-%04d-%s", time.Now().Format("20060102"), seq, strings.ToUpper(uuid.New().String()[:4]))

		currencyCode, exchangeRate, err := resolveCurrencyAndRate(ctx, tx, orgID, req.CurrencyCode, req.ExchangeRate)
		if err != nil {
			writeLookupError(w, err, "resolving invoice currency", "organization_id", orgID)
			return
		}

		_, err = tx.Exec(ctx, `
			INSERT INTO invoices (
				id, organization_id, branch_id, warehouse_id, invoice_number, customer_id,
				payment_terms_days, due_date, subtotal_amount, discount_amount, tax_amount,
				total_amount, paid_amount, balance_due, currency_code, exchange_rate,
				status, notes, created_at
			) VALUES (
				$1, $2, $3, $4, $5, $6,
				$7, $8, $9, $10, $11,
				$12, $13, $14, $15, $16,
				$17, $18, NOW()
			)
		`, invoiceID, orgID, req.BranchID, req.WarehouseID, invoiceNumber, req.CustomerID,
		   req.PaymentTermsDays, dueDate, subtotal, discountTotal, taxTotal,
		   totalAmount, decimal.Zero, totalAmount, currencyCode, exchangeRate,
		   "issued", req.Notes)
		if err != nil {
			slog.Error("inserting invoice", "error", err, "invoice_id", invoiceID, "organization_id", orgID)
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to save the invoice")
			return
		}

		if err := insertInvoiceItemsTx(ctx, tx, items); err != nil {
			slog.Error("inserting invoice line items", "error", err, "invoice_id", invoiceID, "organization_id", orgID)
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to save the invoice line items")
			return
		}

		// Double-entry posting is part of the same transaction: if the journal cannot be
		// written (missing account, unbalanced lines) the invoice must not be committed.
		var jBranch *uuid.UUID
		if req.BranchID != uuid.Nil {
			jBranch = &req.BranchID
		}
		baseTotal := totalAmount.Mul(exchangeRate).Round(2)
		baseTax := taxTotal.Mul(exchangeRate).Round(2)
		if _, err := ledger.PostSaleTx(ctx, tx, orgID, "invoice", invoiceID,
			fmt.Sprintf("Commercial Tax Invoice #%s", invoiceNumber), jBranch,
			accounting.AcctReceivable, accounting.AcctB2BRevenue, baseTotal, baseTax); err != nil {
			slog.Error("posting invoice journal entry", "error", err, "invoice_id", invoiceID, "organization_id", orgID)
			response.Error(w, http.StatusInternalServerError, "JOURNAL_POST_FAILED", "Failed to post the invoice to the ledger; the invoice was not saved")
			return
		}
		cogsTotal, err := issueInvoiceStockTx(ctx, tx, orgID, req.BranchID, req.WarehouseID, invoiceID)
		if err != nil {
			writeLookupError(w, err, "issuing invoice stock", "invoice_id", invoiceID, "organization_id", orgID)
			return
		}
		if _, err := ledger.PostCOGSAtTx(ctx, tx, orgID, "invoice_cogs", invoiceID,
			fmt.Sprintf("COGS for Commercial Tax Invoice #%s", invoiceNumber), jBranch,
			cogsTotal, false, time.Now().UTC(), accounting.PostOptions{}); err != nil {
			slog.Error("posting invoice COGS journal entry", "error", err, "invoice_id", invoiceID, "organization_id", orgID)
			response.Error(w, http.StatusInternalServerError, "JOURNAL_POST_FAILED", "Failed to post the invoice COGS to the ledger; the invoice was not saved")
			return
		}

		if err := tx.Commit(ctx); err != nil {
			slog.Error("committing invoice", "error", err, "invoice_id", invoiceID, "organization_id", orgID)
			response.Error(w, http.StatusInternalServerError, "COMMIT_ERROR", "Failed to commit the invoice")
			return
		}

		invoice := &Invoice{
			ID:               invoiceID,
			OrganizationID:   orgID,
			BranchID:         req.BranchID,
			WarehouseID:      req.WarehouseID,
			InvoiceNumber:    invoiceNumber,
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
			CurrencyCode:     currencyCode,
			ExchangeRate:     exchangeRate,
			Status:           "issued",
			Notes:            req.Notes,
			Items:            items,
			Payments:         []InvoicePayment{},
			CreatedAt:        time.Now().UTC(),
		}

		response.JSON(w, http.StatusCreated, invoice)
		return
	}

	invoice := &Invoice{
		ID:               invoiceID,
		OrganizationID:   orgID,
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

	if h.db != nil {
		invID, err := uuid.Parse(idStr)
		if err != nil {
			response.Error(w, http.StatusBadRequest, "INVALID_ID", "Invalid invoice ID format")
			return
		}

		orgID := getOrganizationID(r)
		ctx := r.Context()

		var inv Invoice
		var dueDate time.Time
		err = h.db.QueryRow(ctx, `
			SELECT i.id, i.organization_id, i.branch_id, i.warehouse_id, i.proforma_id,
			       i.invoice_number, i.customer_id, COALESCE(c.name, 'Customer') as customer_name,
			       COALESCE(c.tax_id, '') as customer_tax_id, i.payment_terms_days, i.due_date,
			       i.subtotal_amount, i.discount_amount, i.tax_amount, i.total_amount,
			       i.paid_amount, i.balance_due, i.currency_code, i.exchange_rate,
			       i.status, COALESCE(i.notes, '') as notes, i.created_at
			FROM invoices i
			LEFT JOIN customers c ON c.id = i.customer_id
			WHERE i.id = $1 AND i.organization_id = $2
		`, invID, orgID).Scan(
			&inv.ID, &inv.OrganizationID, &inv.BranchID, &inv.WarehouseID, &inv.ProformaID,
			&inv.InvoiceNumber, &inv.CustomerID, &inv.CustomerName, &inv.CustomerTaxID,
			&inv.PaymentTermsDays, &dueDate, &inv.SubtotalAmount, &inv.DiscountAmount,
			&inv.TaxAmount, &inv.TotalAmount, &inv.PaidAmount, &inv.BalanceDue,
			&inv.CurrencyCode, &inv.ExchangeRate, &inv.Status, &inv.Notes, &inv.CreatedAt,
		)
		if err != nil {
			response.Error(w, http.StatusNotFound, "NOT_FOUND", "Invoice not found")
			return
		}
		inv.DueDate = dueDate

		// Fetch items
		itemRows, err := h.db.Query(ctx, `
			SELECT it.id, it.invoice_id, it.variant_id, COALESCE(pv.sku, '') as sku,
			       COALESCE(p.name, 'Item') as product_name, it.uom_id, COALESCE(u.code, 'UNIT') as uom_code,
			       it.uom_conversion_factor, it.quantity, it.base_quantity, it.unit_price,
			       it.discount_amount, it.tax_amount, it.line_total,
			       COALESCE((SELECT SUM(cni.quantity) FROM credit_note_items cni
			                 JOIN credit_notes cn ON cn.id = cni.credit_note_id
			                 WHERE cn.organization_id = $2 AND cni.invoice_item_id = it.id), 0)
			FROM invoice_items it
			LEFT JOIN product_variants pv ON pv.id = it.variant_id
			LEFT JOIN products p ON p.id = pv.product_id
			LEFT JOIN uoms u ON u.id = it.uom_id
			WHERE it.invoice_id = $1
			ORDER BY it.created_at ASC
		`, invID, orgID)
		inv.Items = make([]InvoiceItem, 0)
		if err == nil {
			defer itemRows.Close()
			for itemRows.Next() {
				var item InvoiceItem
				if err := itemRows.Scan(
					&item.ID, &item.InvoiceID, &item.VariantID, &item.SKU,
					&item.ProductName, &item.UOMID, &item.UOMCode,
					&item.UOMConversionFactor, &item.Quantity, &item.BaseQuantity,
					&item.UnitPrice, &item.DiscountAmount, &item.TaxAmount, &item.LineTotal,
					&item.CreditedQuantity,
				); err == nil {
					inv.Items = append(inv.Items, item)
				}
			}
		}

		// Fetch payments
		payRows, err := h.db.Query(ctx, `
			SELECT id, organization_id, invoice_id, payment_number, payment_date,
			       amount, payment_method, COALESCE(reference_code, '') as reference_code,
			       COALESCE(notes, '') as notes, settlement_exchange_rate, realized_fx_gain_loss, created_at
			FROM invoice_payments
			WHERE invoice_id = $1 AND organization_id = $2
			ORDER BY payment_date DESC, created_at DESC
		`, invID, orgID)
		inv.Payments = make([]InvoicePayment, 0)
		if err == nil {
			defer payRows.Close()
			for payRows.Next() {
				var pay InvoicePayment
				var payDate time.Time
				if err := payRows.Scan(
					&pay.ID, &pay.OrganizationID, &pay.InvoiceID, &pay.PaymentNumber,
					&payDate, &pay.Amount, &pay.PaymentMethod, &pay.ReferenceCode,
					&pay.Notes, &pay.SettlementExchangeRate, &pay.RealizedFXGainLoss, &pay.CreatedAt,
				); err == nil {
					pay.PaymentDate = payDate
					inv.Payments = append(inv.Payments, pay)
				}
			}
		}

		response.JSON(w, http.StatusOK, inv)
		return
	}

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

	if h.db != nil {
		invID, err := uuid.Parse(idStr)
		if err != nil {
			response.Error(w, http.StatusBadRequest, "INVALID_ID", "Invalid invoice ID format")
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

		res, err := recordInvoicePaymentTx(ctx, tx, orgID, invID, req)
		if err != nil {
			writeLookupError(w, err, "recording payment", "invoice_id", invID, "organization_id", orgID)
			return
		}
		payment, newPaid, newBalance, newStatus := res.payment, res.paid, res.balance, res.status

		if err := tx.Commit(ctx); err != nil {
			response.Error(w, http.StatusInternalServerError, "COMMIT_ERROR", "Failed to commit payment")
			return
		}

		response.JSON(w, http.StatusOK, map[string]interface{}{
			"payment":     payment,
			"invoice_id":  invID,
			"paid_amount": newPaid,
			"balance_due": newBalance,
			"status":      newStatus,
		})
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

	if h.db != nil {
		var invID uuid.UUID
		var err error
		if idStr != "" {
			invID, err = uuid.Parse(idStr)
			if err != nil {
				response.Error(w, http.StatusBadRequest, "INVALID_ID", "Invalid invoice ID format")
				return
			}
		} else if req.InvoiceID != uuid.Nil {
			invID = req.InvoiceID
		} else {
			response.Error(w, http.StatusBadRequest, "MISSING_INVOICE_ID", "Invoice ID is required")
			return
		}

		orgID := getOrganizationID(r)
		ctx := r.Context()

		settlementMode, refundMethod, vErr := normalizeCreditSettlement(req)
		if vErr != nil {
			response.Error(w, http.StatusBadRequest, vErr.code, vErr.msg)
			return
		}
		for _, it := range req.Items {
			if it.InventoryAction != "" && !validInventoryActions[it.InventoryAction] {
				response.Error(w, http.StatusBadRequest, "INVALID_INVENTORY_ACTION", "inventory_action must be restock, quarantine_damaged or write_off")
				return
			}
		}

		tx, err := h.db.Begin(ctx)
		if err != nil {
			response.Error(w, http.StatusInternalServerError, "TX_ERROR", "Failed to start database transaction")
			return
		}
		defer tx.Rollback(ctx)

		var (
			totalAmount decimal.Decimal
			balanceDue  decimal.Decimal
			customerID  uuid.UUID
			status      string
			branchID    uuid.UUID
			warehouseID uuid.UUID
		)
		var docRate decimal.Decimal
		err = tx.QueryRow(ctx, `
			SELECT total_amount, balance_due, customer_id, status, branch_id, warehouse_id, exchange_rate
			FROM invoices
			WHERE id = $1 AND organization_id = $2
			FOR UPDATE
		`, invID, orgID).Scan(&totalAmount, &balanceDue, &customerID, &status, &branchID, &warehouseID, &docRate)
		if errors.Is(err, pgx.ErrNoRows) {
			response.Error(w, http.StatusNotFound, "NOT_FOUND", "Invoice not found")
			return
		}
		if err != nil {
			slog.Error("loading invoice for credit note", "error", err, "invoice_id", invID, "organization_id", orgID)
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", "A database error occurred")
			return
		}

		if status == statusCancelled {
			response.Error(w, http.StatusConflict, "INVOICE_CANCELLED", "This invoice is void and cannot be credited")
			return
		}

		creditNoteID := uuid.New()
		totalCredit := decimal.Zero
		creditTax := decimal.Zero
		if len(req.Items) == 0 && req.Amount.GreaterThan(decimal.Zero) {
			totalCredit = req.Amount
		}
		items := make([]CreditNoteItem, len(req.Items))
		requested := map[string]decimal.Decimal{}

		for i, it := range req.Items {
			if it.Quantity.LessThanOrEqual(decimal.Zero) || it.UnitPrice.IsNegative() || it.TaxAmount.IsNegative() {
				response.Error(w, http.StatusBadRequest, "INVALID_LINE", "Credit note lines need a positive quantity and non-negative price and tax")
				return
			}
			// Variant and invoice line must belong to this organization / this invoice.
			if _, err := resolveLineRefs(ctx, tx, orgID, it.VariantID, uuid.Nil); err != nil {
				writeLookupError(w, err, "resolving credit note line references", "invoice_id", invID, "organization_id", orgID)
				return
			}
			if it.InvoiceItemID != nil {
				var ok bool
				if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM invoice_items WHERE id = $1 AND invoice_id = $2 AND variant_id = $3)`, *it.InvoiceItemID, invID, it.VariantID).Scan(&ok); err != nil {
					writeLookupError(w, err, "checking credit note invoice line", "invoice_id", invID, "organization_id", orgID)
					return
				}
				if !ok {
					response.Error(w, http.StatusUnprocessableEntity, "INVOICE_ITEM_NOT_FOUND", "A credit note line references an invoice line that is not on this invoice")
					return
				}
			}
			// A line may not return more than was sold, counting earlier credit notes and the
			// other lines of this request. The invoice row lock serialises concurrent notes.
			capKey := it.VariantID.String()
			if it.InvoiceItemID != nil {
				capKey = it.InvoiceItemID.String()
			}
			sold, credited, err := creditableQuantity(ctx, tx, orgID, invID, it.VariantID, it.InvoiceItemID)
			if err != nil {
				slog.Error("checking credit note quantity", "error", err, "invoice_id", invID, "organization_id", orgID)
				response.Error(w, http.StatusInternalServerError, "DB_ERROR", "A database error occurred")
				return
			}
			if sold.IsZero() {
				response.Error(w, http.StatusUnprocessableEntity, "INVOICE_ITEM_NOT_FOUND", "A credit note line references a product that is not on this invoice")
				return
			}
			requested[capKey] = requested[capKey].Add(it.Quantity)
			if credited.Add(requested[capKey]).GreaterThan(sold) {
				response.Error(w, http.StatusUnprocessableEntity, "EXCEEDS_SOLD_QUANTITY",
					fmt.Sprintf("Cannot credit more than was sold: %s sold, %s already credited", sold.String(), credited.String()))
				return
			}
			lineTotal := it.UnitPrice.Mul(it.Quantity).Round(2).Add(it.TaxAmount.Round(2))
			totalCredit = totalCredit.Add(lineTotal)
			creditTax = creditTax.Add(it.TaxAmount.Round(2))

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

		if totalCredit.Round(2).LessThanOrEqual(decimal.Zero) {
			response.Error(w, http.StatusBadRequest, "INVALID_AMOUNT", "Credit note amount must be greater than zero")
			return
		}
		var alreadyCredited decimal.Decimal
		if err := tx.QueryRow(ctx, `SELECT COALESCE(SUM(total_amount), 0) FROM credit_notes WHERE invoice_id = $1 AND organization_id = $2`, invID, orgID).Scan(&alreadyCredited); err != nil {
			slog.Error("summing credit notes", "error", err, "invoice_id", invID, "organization_id", orgID)
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", "A database error occurred")
			return
		}
		if alreadyCredited.Add(totalCredit).GreaterThan(totalAmount) {
			response.Error(w, http.StatusBadRequest, "EXCEEDS_INVOICE",
				fmt.Sprintf("Credit note amount exceeds the invoice total: %s invoiced, %s already credited", totalAmount.StringFixed(2), alreadyCredited.StringFixed(2)))
			return
		}

		allocatedToInvoice, refundAmount, storeCredit := splitCreditSettlement(settlementMode, totalCredit, balanceDue)
		if refundAmount.GreaterThan(decimal.Zero) && refundMethod == "" {
			response.Error(w, http.StatusBadRequest, "REFUND_METHOD_REQUIRED", "refund_method (cash or bank_transfer) is required when the credit note refunds money")
			return
		}
		if allocatedToInvoice.GreaterThan(decimal.Zero) {
			newBalance := balanceDue.Sub(allocatedToInvoice)
			newStatus := status
			if newBalance.LessThanOrEqual(decimal.Zero) {
				newBalance = decimal.Zero
				newStatus = "paid"
			}
			_, err = tx.Exec(ctx, `UPDATE invoices SET balance_due = $1, status = $2 WHERE id = $3 AND organization_id = $4`, newBalance, newStatus, invID, orgID)
			if err != nil {
				slog.Error("updating invoice balance for credit note", "error", err, "invoice_id", invID, "organization_id", orgID)
				response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to update invoice balance")
				return
			}
		}
		// Invoice amounts are in its own currency; the ledger and store credit are in base.
		inBase := func(d decimal.Decimal) decimal.Decimal { return d.Mul(docRate).Round(2) }
		if storeCredit.GreaterThan(decimal.Zero) {
			if _, err := tx.Exec(ctx, `UPDATE customers SET store_credit_balance = store_credit_balance + $1, updated_at = NOW() WHERE id = $2 AND organization_id = $3`, inBase(storeCredit), customerID, orgID); err != nil {
				slog.Error("adding store credit", "error", err, "invoice_id", invID, "organization_id", orgID)
				response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to record the customer's store credit")
				return
			}
		}
		cnStatus := "issued"
		if refundAmount.GreaterThan(decimal.Zero) && refundAmount.Equal(totalCredit) {
			cnStatus = "refunded"
		} else if allocatedToInvoice.Equal(totalCredit) {
			cnStatus = "allocated"
		}

		seq, err := accounting.NextDocumentSequenceTx(ctx, tx, orgID, accounting.SeqCreditNote)
		if err != nil {
			slog.Error("numbering credit note", "error", err, "invoice_id", invID, "organization_id", orgID)
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to number the credit note")
			return
		}
		cnNumber := fmt.Sprintf("CRN-%s-%04d-%s", time.Now().Format("20060102"), seq, strings.ToUpper(uuid.New().String()[:4]))

		_, err = tx.Exec(ctx, `
			INSERT INTO credit_notes (
				id, organization_id, invoice_id, customer_id, credit_note_number,
				total_amount, allocated_to_invoice, refunded_amount, store_credit_amount,
				settlement_mode, refund_method, status, reason, created_at
			) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, NULLIF($11, ''), $12, $13, NOW())
		`, creditNoteID, orgID, invID, customerID, cnNumber, totalCredit, allocatedToInvoice, refundAmount, storeCredit,
			settlementMode, refundMethod, cnStatus, req.Reason)
		if err != nil {
			slog.Error("inserting credit note", "error", err, "invoice_id", invID, "organization_id", orgID)
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to save the credit note")
			return
		}

		restockCOGS := decimal.Zero
		for _, item := range items {
			_, err = tx.Exec(ctx, `
				INSERT INTO credit_note_items (
					id, credit_note_id, invoice_item_id, variant_id,
					quantity, unit_price, tax_amount, line_total, inventory_action, created_at
				) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, NOW())
			`, item.ID, creditNoteID, item.InvoiceItemID, item.VariantID,
			   item.Quantity, item.UnitPrice, item.TaxAmount, item.LineTotal, item.InventoryAction)
			if err != nil {
				slog.Error("inserting credit note item", "error", err, "credit_note_id", creditNoteID, "organization_id", orgID)
				response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to save the credit note items")
				return
			}
			if item.InventoryAction == "restock" {
				itemCost, err := restockCreditNoteItemTx(ctx, tx, orgID, warehouseID, invID, creditNoteID, item)
				if err != nil {
					slog.Error("restocking credit note item", "error", err, "credit_note_id", creditNoteID, "organization_id", orgID)
					response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to restock returned credit note items")
					return
				}
				restockCOGS = restockCOGS.Add(itemCost)
			}
		}

		// Reverse the sale in the same transaction: Dr revenue, Dr sales tax payable, Cr AR.
		// A missing account or unbalanced entry rolls the credit note back (see CreateInvoice).
		// Amount-only notes carry no tax split, so they reverse revenue in full.
		if _, err := ledger.PostSaleReturnTx(ctx, tx, orgID, "credit_note", creditNoteID,
			fmt.Sprintf("Credit Note #%s", cnNumber), &branchID,
			accounting.AcctReceivable, accounting.AcctB2BRevenue, inBase(totalCredit), inBase(creditTax)); err != nil {
			slog.Error("posting credit note journal entry", "error", err, "credit_note_id", creditNoteID, "organization_id", orgID)
			response.Error(w, http.StatusInternalServerError, "JOURNAL_POST_FAILED", "Failed to post the credit note to the ledger; the credit note was not saved")
			return
		}
		if _, err := ledger.PostCOGSAtTx(ctx, tx, orgID, "credit_note_restock", creditNoteID,
			fmt.Sprintf("COGS Reversal (Restock) for Credit Note #%s", cnNumber), &branchID,
			restockCOGS, true, time.Now().UTC(), accounting.PostOptions{}); err != nil {
			slog.Error("posting credit note restock COGS journal", "error", err, "credit_note_id", creditNoteID, "organization_id", orgID)
			response.Error(w, http.StatusInternalServerError, "JOURNAL_POST_FAILED", "Failed to post the credit note restock COGS to the ledger")
			return
		}
		// A refund pays money out: Dr AR / Cr cash or bank. AR was already credited for the
		// whole note above, so this leaves AR equal to what the customer still owes.
		if refundAmount.GreaterThan(decimal.Zero) {
			payAcct := accounting.AcctBank
			if refundMethod == "cash" {
				payAcct = accounting.AcctCash
			}
			if _, err := ledger.PostSettlementTx(ctx, tx, orgID, "credit_note_refund", creditNoteID,
				fmt.Sprintf("Refund for Credit Note #%s", cnNumber), &branchID,
				accounting.AcctReceivable, payAcct, inBase(refundAmount)); err != nil {
				slog.Error("posting credit note refund journal", "error", err, "credit_note_id", creditNoteID, "organization_id", orgID)
				response.Error(w, http.StatusInternalServerError, "JOURNAL_POST_FAILED", "Failed to post the credit note refund to the ledger; the credit note was not saved")
				return
			}
		}

		if err := tx.Commit(ctx); err != nil {
			slog.Error("committing credit note", "error", err, "credit_note_id", creditNoteID, "organization_id", orgID)
			response.Error(w, http.StatusInternalServerError, "COMMIT_ERROR", "Failed to commit the credit note")
			return
		}

		var custName string
		if err := h.db.QueryRow(ctx, `SELECT name FROM customers WHERE id = $1 AND organization_id = $2`, customerID, orgID).Scan(&custName); err != nil {
			slog.Warn("loading customer name for credit note", "error", err, "credit_note_id", creditNoteID)
		}

		cn := &CreditNote{
			ID:                 creditNoteID,
			OrganizationID:     orgID,
			InvoiceID:          invID,
			CustomerID:         customerID,
			CustomerName:       custName,
			CreditNoteNumber:   cnNumber,
			TotalAmount:        totalCredit,
			AllocatedToInvoice: allocatedToInvoice,
			RefundedAmount:     refundAmount,
			StoreCreditAmount:  storeCredit,
			SettlementMode:     settlementMode,
			RefundMethod:       refundMethod,
			Status:             cnStatus,
			Reason:             req.Reason,
			Items:              items,
			CreatedAt:          time.Now().UTC(),
		}

		response.JSON(w, http.StatusCreated, cn)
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
	if len(req.Items) == 0 && req.Amount.GreaterThan(decimal.Zero) {
		totalCredit = req.Amount
	}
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
	if h.db != nil {
		orgID := getOrganizationID(r)
		rows, err := h.db.Query(r.Context(), `
			SELECT q.id, q.organization_id, q.branch_id, q.quotation_number, q.customer_id,
			       COALESCE(c.name, 'Customer') as customer_name, q.valid_until,
			       q.subtotal_amount, q.discount_amount, q.tax_amount, q.total_amount,
			       q.status, COALESCE(q.notes, '') as notes, q.created_at
			FROM quotations q
			LEFT JOIN customers c ON c.id = q.customer_id
			WHERE q.organization_id = $1
			ORDER BY q.created_at DESC
		`, orgID)
		if err != nil {
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to query quotations")
			return
		}
		defer rows.Close()

		quotations := make([]*Quotation, 0)
		for rows.Next() {
			var q Quotation
			var validUntil time.Time
			if err := rows.Scan(
				&q.ID, &q.OrganizationID, &q.BranchID, &q.QuotationNumber, &q.CustomerID,
				&q.CustomerName, &validUntil, &q.SubtotalAmount, &q.DiscountAmount,
				&q.TaxAmount, &q.TotalAmount, &q.Status, &q.Notes, &q.CreatedAt,
			); err == nil {
				q.ValidUntil = validUntil
				q.Items = []QuotationItem{}
				quotations = append(quotations, &q)
			}
		}
		response.JSON(w, http.StatusOK, quotations)
		return
	}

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

	orgID := getOrganizationID(r)
	req.ID = uuid.New()
	req.OrganizationID = orgID
	req.Status = "draft"
	req.CreatedAt = time.Now().UTC()

	if h.db != nil {
		ctx := r.Context()
		if req.ValidUntil.IsZero() {
			req.ValidUntil = time.Now().AddDate(0, 0, 14)
		}

		tx, err := h.db.Begin(ctx)
		if err != nil {
			slog.Error("begin quotation transaction", "error", err, "organization_id", orgID)
			response.Error(w, http.StatusInternalServerError, "TX_ERROR", "Failed to start database transaction")
			return
		}
		defer tx.Rollback(ctx)

		if req.BranchID, err = resolveBranch(ctx, tx, orgID, req.BranchID); err != nil {
			writeLookupError(w, err, "resolving quotation branch", "organization_id", orgID)
			return
		}
		if err := requireCustomer(ctx, tx, orgID, req.CustomerID); err != nil {
			writeLookupError(w, err, "resolving quotation customer", "organization_id", orgID)
			return
		}
		for i := range req.Items {
			if req.Items[i].UOMID, err = resolveLineRefs(ctx, tx, orgID, req.Items[i].VariantID, req.Items[i].UOMID); err != nil {
				writeLookupError(w, err, "resolving quotation line references", "organization_id", orgID)
				return
			}
		}

		seq, err := accounting.NextDocumentSequenceTx(ctx, tx, orgID, accounting.SeqQuotation)
		if err != nil {
			slog.Error("numbering quotation", "error", err, "organization_id", orgID)
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to number the quotation")
			return
		}
		req.QuotationNumber = fmt.Sprintf("QT-%s-%04d", time.Now().Format("20060102"), seq)

		_, err = tx.Exec(ctx, `
			INSERT INTO quotations (
				id, organization_id, branch_id, quotation_number, customer_id,
				valid_until, subtotal_amount, discount_amount, tax_amount, total_amount,
				status, notes, created_at
			) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, NOW())
		`, req.ID, orgID, req.BranchID, req.QuotationNumber, req.CustomerID,
		   req.ValidUntil, req.SubtotalAmount, req.DiscountAmount, req.TaxAmount, req.TotalAmount,
		   req.Status, req.Notes)
		if err != nil {
			slog.Error("inserting quotation", "error", err, "quotation_id", req.ID, "organization_id", orgID)
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to save the quotation")
			return
		}

		for _, item := range req.Items {
			_, err = tx.Exec(ctx, `
				INSERT INTO quotation_items (
					id, quotation_id, variant_id, uom_id, uom_conversion_factor,
					quantity, unit_price, discount_amount, tax_amount, line_total, created_at
				) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, NOW())
			`, uuid.New(), req.ID, item.VariantID, item.UOMID, item.UOMConversionFactor,
			   item.Quantity, item.UnitPrice, item.DiscountAmount, item.TaxAmount, item.LineTotal)
			if err != nil {
				slog.Error("inserting quotation line item", "error", err, "quotation_id", req.ID, "organization_id", orgID)
				response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to save the quotation line items")
				return
			}
		}

		if err := tx.Commit(ctx); err != nil {
			slog.Error("committing quotation", "error", err, "quotation_id", req.ID, "organization_id", orgID)
			response.Error(w, http.StatusInternalServerError, "COMMIT_ERROR", "Failed to commit the quotation")
			return
		}

		response.JSON(w, http.StatusCreated, req)
		return
	}

	req.QuotationNumber = fmt.Sprintf("QT-%s-%04d", time.Now().Format("20060102"), len(h.mockQuotations)+1)

	h.mockMu.Lock()
	h.mockQuotations[req.ID.String()] = &req
	h.mockMu.Unlock()

	response.JSON(w, http.StatusCreated, req)
}

// ConvertQuotationToInvoice turns an accepted quote into a commercial tax invoice.
func (h *Handler) ConvertQuotationToInvoice(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")

	if h.db != nil {
		qID, err := uuid.Parse(idStr)
		if err != nil {
			response.Error(w, http.StatusBadRequest, "INVALID_ID", "Invalid quotation ID")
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
			branchID       uuid.UUID
			customerID     uuid.UUID
			quotationNum   string
			subtotal       decimal.Decimal
			discount       decimal.Decimal
			taxAmt         decimal.Decimal
			totalAmt       decimal.Decimal
			status         string
			currencyCode   string
			rate           decimal.Decimal
		)
		err = tx.QueryRow(ctx, `
			SELECT branch_id, customer_id, quotation_number, subtotal_amount,
			       discount_amount, tax_amount, total_amount, status, currency_code, exchange_rate
			FROM quotations
			WHERE id = $1 AND organization_id = $2
			FOR UPDATE
		`, qID, orgID).Scan(&branchID, &customerID, &quotationNum, &subtotal, &discount, &taxAmt, &totalAmt, &status, &currencyCode, &rate)
		if errors.Is(err, pgx.ErrNoRows) {
			response.Error(w, http.StatusNotFound, "NOT_FOUND", "Quotation not found")
			return
		}
		if err != nil {
			slog.Error("loading quotation for conversion", "error", err, "quotation_id", qID, "organization_id", orgID)
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", "A database error occurred")
			return
		}
		if status == "converted" {
			response.Error(w, http.StatusConflict, "ALREADY_CONVERTED", "This quotation has already been converted to an invoice")
			return
		}
		if status == "rejected" || status == "expired" {
			response.Error(w, http.StatusConflict, "QUOTATION_CLOSED", "A "+status+" quotation cannot be converted; reopen it first")
			return
		}

		if err := CheckQuotationValidityTx(ctx, tx, orgID, qID); err != nil {
			writeLookupError(w, err, "converting quotation", "quotation_id", qID, "organization_id", orgID)
			return
		}
		if err := requireUninvoiced(ctx, tx, orgID, qID); err != nil {
			writeLookupError(w, err, "converting quotation", "quotation_id", qID, "organization_id", orgID)
			return
		}

		// Update quotation status
		_, err = tx.Exec(ctx, `UPDATE quotations SET status = 'converted' WHERE id = $1 AND organization_id = $2`, qID, orgID)
		if err != nil {
			slog.Error("updating quotation status", "error", err, "quotation_id", qID, "organization_id", orgID)
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to update quotation status")
			return
		}

		// Oldest active warehouse of this organization; a 422 when there is none.
		warehouseID, err := resolveWarehouse(ctx, tx, orgID, uuid.Nil)
		if err != nil {
			writeLookupError(w, err, "resolving warehouse for quotation conversion", "organization_id", orgID)
			return
		}

		seq, err := accounting.NextDocumentSequenceTx(ctx, tx, orgID, accounting.SeqInvoice)
		if err != nil {
			slog.Error("numbering converted invoice", "error", err, "quotation_id", qID, "organization_id", orgID)
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to number the invoice")
			return
		}
		invoiceNumber := fmt.Sprintf("INV-%s-%04d", time.Now().Format("20060102"), seq)
		dueDate := time.Now().AddDate(0, 0, 30)

		invID := uuid.New()
		notes := fmt.Sprintf("Converted from Quotation %s", quotationNum)

		_, err = tx.Exec(ctx, `
			INSERT INTO invoices (
				id, organization_id, branch_id, warehouse_id, invoice_number, customer_id,
				payment_terms_days, due_date, subtotal_amount, discount_amount, tax_amount,
				total_amount, paid_amount, balance_due, status, notes, currency_code, exchange_rate,
				quotation_id, created_at
			) VALUES (
				$1, $2, $3, $4, $5, $6,
				30, $7, $8, $9, $10,
				$11, 0.00, $11, 'issued', $12, $13, $14,
				$15, NOW()
			)
		`, invID, orgID, branchID, warehouseID, invoiceNumber, customerID,
		   dueDate, subtotal, discount, taxAmt, totalAmt, notes, currencyCode, rate, qID)
		if err != nil {
			slog.Error("creating invoice from quotation", "error", err, "quotation_id", qID, "organization_id", orgID)
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to create the invoice from the quotation")
			return
		}

		// Copy items from quotation_items to invoice_items. Any failure aborts the conversion.
		if _, err := tx.Exec(ctx, `
			INSERT INTO invoice_items (
				id, invoice_id, variant_id, uom_id, uom_conversion_factor,
				quantity, base_quantity, unit_price, discount_amount, tax_amount,
				line_total, created_at
			)
			SELECT gen_random_uuid(), $1, qi.variant_id, qi.uom_id, qi.uom_conversion_factor,
			       qi.quantity, qi.quantity * qi.uom_conversion_factor, qi.unit_price,
			       qi.discount_amount, qi.tax_amount, qi.line_total, NOW()
			FROM quotation_items qi
			WHERE qi.quotation_id = $2
		`, invID, qID); err != nil {
			slog.Error("copying quotation items to invoice", "error", err, "quotation_id", qID, "organization_id", orgID)
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to copy the quotation line items")
			return
		}

		// The converted invoice is a receivable like any other: post it in the same transaction.
		jBranch := branchID
		if _, err := ledger.PostSaleTx(ctx, tx, orgID, "invoice", invID,
			fmt.Sprintf("Commercial Tax Invoice #%s", invoiceNumber), &jBranch,
			accounting.AcctReceivable, accounting.AcctB2BRevenue, totalAmt.Mul(rate).Round(2), taxAmt.Mul(rate).Round(2)); err != nil {
			slog.Error("posting converted invoice journal entry", "error", err, "invoice_id", invID, "organization_id", orgID)
			response.Error(w, http.StatusInternalServerError, "JOURNAL_POST_FAILED", "Failed to post the invoice to the ledger; the quotation was not converted")
			return
		}
		cogsTotal, err := issueInvoiceStockTx(ctx, tx, orgID, branchID, warehouseID, invID)
		if err != nil {
			writeLookupError(w, err, "issuing converted invoice stock", "invoice_id", invID, "organization_id", orgID)
			return
		}
		if _, err := ledger.PostCOGSAtTx(ctx, tx, orgID, "invoice_cogs", invID,
			fmt.Sprintf("COGS for Commercial Tax Invoice #%s", invoiceNumber), &jBranch,
			cogsTotal, false, time.Now().UTC(), accounting.PostOptions{}); err != nil {
			slog.Error("posting converted invoice COGS journal entry", "error", err, "invoice_id", invID, "organization_id", orgID)
			response.Error(w, http.StatusInternalServerError, "JOURNAL_POST_FAILED", "Failed to post the converted invoice COGS to the ledger")
			return
		}

		if err := tx.Commit(ctx); err != nil {
			slog.Error("committing quotation conversion", "error", err, "quotation_id", qID, "organization_id", orgID)
			response.Error(w, http.StatusInternalServerError, "COMMIT_ERROR", "Failed to commit the invoice conversion")
			return
		}

		var custName string
		if err := h.db.QueryRow(ctx, `SELECT name FROM customers WHERE id = $1 AND organization_id = $2`, customerID, orgID).Scan(&custName); err != nil {
			slog.Warn("loading customer name for converted invoice", "error", err, "invoice_id", invID)
		}

		invoice := &Invoice{
			ID:               invID,
			OrganizationID:   orgID,
			BranchID:         branchID,
			WarehouseID:      warehouseID,
			CurrencyCode:     currencyCode,
			ExchangeRate:     rate,
			InvoiceNumber:    invoiceNumber,
			CustomerID:       customerID,
			CustomerName:     custName,
			PaymentTermsDays: 30,
			DueDate:          dueDate,
			SubtotalAmount:   subtotal,
			DiscountAmount:   discount,
			TaxAmount:        taxAmt,
			TotalAmount:      totalAmt,
			PaidAmount:       decimal.Zero,
			BalanceDue:       totalAmt,
			Status:           "issued",
			Notes:            notes,
			Items:            []InvoiceItem{},
			Payments:         []InvoicePayment{},
			CreatedAt:        time.Now().UTC(),
		}

		response.JSON(w, http.StatusCreated, invoice)
		return
	}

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

// restockCreditNoteItemTx puts a returned line back on the shelf and returns its cost.
func restockCreditNoteItemTx(ctx context.Context, tx pgx.Tx, orgID, warehouseID, invoiceID, creditNoteID uuid.UUID, item CreditNoteItem) (decimal.Decimal, error) {
	convFactor := decimal.NewFromInt(1)
	if item.InvoiceItemID != nil {
		if err := tx.QueryRow(ctx, `
			SELECT uom_conversion_factor FROM invoice_items WHERE id = $1
		`, *item.InvoiceItemID).Scan(&convFactor); err != nil {
			return decimal.Zero, fmt.Errorf("loading invoice item conversion factor: %w", err)
		}
	}

	moves, err := explodeStock(ctx, tx, orgID, item.VariantID, item.Quantity.Mul(convFactor))
	if err != nil {
		return decimal.Zero, err
	}
	cost := decimal.Zero
	for _, m := range sortedMoves(moves) {
		if _, err := moveStock(ctx, tx, orgID, warehouseID, m, m.qty, "credit_note", creditNoteID, invoiceID); err != nil {
			return decimal.Zero, err
		}
		cost = cost.Add(m.qty.Mul(m.unitCost))
	}
	return cost, nil
}

// ListCreditNotes returns all credit notes.
func (h *Handler) ListCreditNotes(w http.ResponseWriter, r *http.Request) {
	if h.db != nil {
		orgID := getOrganizationID(r)
		rows, err := h.db.Query(r.Context(), `
			SELECT cn.id, cn.organization_id, cn.invoice_id, cn.customer_id,
			       COALESCE(c.name, 'Customer') as customer_name, cn.credit_note_number,
			       cn.total_amount, cn.allocated_to_invoice, cn.refunded_amount,
			       cn.status, COALESCE(cn.reason, '') as reason, cn.created_at,
			       COALESCE(i.invoice_number, ''), cn.store_credit_amount, cn.settlement_mode,
			       COALESCE(cn.refund_method, ''), COALESCE(i.currency_code, '')
			FROM credit_notes cn
			LEFT JOIN customers c ON c.id = cn.customer_id AND c.organization_id = cn.organization_id
			LEFT JOIN invoices i ON i.id = cn.invoice_id AND i.organization_id = cn.organization_id
			WHERE cn.organization_id = $1
			ORDER BY cn.created_at DESC
		`, orgID)
		if err != nil {
			slog.Error("querying credit notes", "error", err, "organization_id", orgID)
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", "A database error occurred")
			return
		}
		defer rows.Close()

		cns := make([]*CreditNote, 0)
		for rows.Next() {
			var cn CreditNote
			if err := rows.Scan(
				&cn.ID, &cn.OrganizationID, &cn.InvoiceID, &cn.CustomerID,
				&cn.CustomerName, &cn.CreditNoteNumber, &cn.TotalAmount,
				&cn.AllocatedToInvoice, &cn.RefundedAmount, &cn.Status,
				&cn.Reason, &cn.CreatedAt, &cn.InvoiceNumber, &cn.StoreCreditAmount,
				&cn.SettlementMode, &cn.RefundMethod, &cn.CurrencyCode,
			); err == nil {
				cn.Items = []CreditNoteItem{}
				cns = append(cns, &cn)
			}
		}
		if err := rows.Err(); err != nil {
			slog.Error("listing credit notes", "error", err, "organization_id", orgID)
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", "A database error occurred")
			return
		}
		response.JSON(w, http.StatusOK, cns)
		return
	}

	h.mockMu.RLock()
	defer h.mockMu.RUnlock()

	list := make([]*CreditNote, 0, len(h.mockCreditNotes))
	for _, cn := range h.mockCreditNotes {
		list = append(list, cn)
	}

	response.JSON(w, http.StatusOK, list)
}

var validInventoryActions = map[string]bool{"restock": true, "quarantine_damaged": true, "write_off": true}

type creditValidationError struct{ code, msg string }

// normalizeCreditSettlement resolves the settlement mode and refund method of a request.
func normalizeCreditSettlement(req CreateCreditNoteRequest) (mode, method string, verr *creditValidationError) {
	mode = req.SettlementMode
	if mode == "" {
		mode = "store_credit"
		if req.AllocateToInvoice {
			mode = "allocate"
		}
	}
	switch mode {
	case "allocate", "store_credit", "refund":
	default:
		return "", "", &creditValidationError{"INVALID_SETTLEMENT_MODE", "settlement_mode must be allocate, store_credit or refund"}
	}
	method = req.RefundMethod
	if method != "" && method != "cash" && method != "bank_transfer" {
		return "", "", &creditValidationError{"INVALID_REFUND_METHOD", "refund_method must be cash or bank_transfer"}
	}
	if mode != "refund" {
		method = ""
	}
	return mode, method, nil
}

// splitCreditSettlement divides a credit note total between the invoice balance, a cash/bank
// refund and customer store credit. Allocation never exceeds what the invoice still owes, so a
// refund (or store credit) only ever covers money the customer actually paid.
//
//	allocate:     balance first, the excess is kept as store credit
//	refund:       balance first, the excess is paid back
//	store_credit: nothing touches the invoice; the whole amount is held for the customer
func splitCreditSettlement(mode string, total, balanceDue decimal.Decimal) (allocated, refund, storeCredit decimal.Decimal) {
	if mode == "store_credit" {
		return decimal.Zero, decimal.Zero, total
	}
	allocated = decimal.Min(total, decimal.Max(balanceDue, decimal.Zero))
	rest := total.Sub(allocated)
	if mode == "refund" {
		return allocated, rest, decimal.Zero
	}
	return allocated, decimal.Zero, rest
}

// creditableQuantity returns how much of a line (or, without an invoice line, of a product on
// the invoice) was sold and how much earlier credit notes already returned.
func creditableQuantity(ctx context.Context, tx pgx.Tx, orgID, invID, variantID uuid.UUID, invoiceItemID *uuid.UUID) (sold, credited decimal.Decimal, err error) {
	if invoiceItemID != nil {
		err = tx.QueryRow(ctx, `
			SELECT ii.quantity,
			       COALESCE((SELECT SUM(cni.quantity) FROM credit_note_items cni
			                 JOIN credit_notes cn ON cn.id = cni.credit_note_id
			                 WHERE cn.invoice_id = $2 AND cn.organization_id = $3 AND cni.invoice_item_id = ii.id), 0)
			FROM invoice_items ii WHERE ii.id = $1 AND ii.invoice_id = $2
		`, *invoiceItemID, invID, orgID).Scan(&sold, &credited)
		return
	}
	err = tx.QueryRow(ctx, `
		SELECT COALESCE((SELECT SUM(quantity) FROM invoice_items WHERE invoice_id = $1 AND variant_id = $2), 0),
		       COALESCE((SELECT SUM(cni.quantity) FROM credit_note_items cni
		                 JOIN credit_notes cn ON cn.id = cni.credit_note_id
		                 WHERE cn.invoice_id = $1 AND cn.organization_id = $3 AND cni.variant_id = $2), 0)
	`, invID, variantID, orgID).Scan(&sold, &credited)
	return
}

// GetCreditNote returns one credit note with its lines. Another tenant's note is a 404.
func (h *Handler) GetCreditNote(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_ID", "Invalid credit note ID format")
		return
	}
	if h.db == nil {
		h.mockMu.RLock()
		defer h.mockMu.RUnlock()
		if cn, ok := h.mockCreditNotes[id.String()]; ok {
			response.JSON(w, http.StatusOK, cn)
			return
		}
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "Credit note not found")
		return
	}
	orgID := getOrganizationID(r)
	ctx := r.Context()
	var cn CreditNote
	err = h.db.QueryRow(ctx, `
		SELECT cn.id, cn.organization_id, cn.invoice_id, cn.customer_id,
		       COALESCE(c.name, 'Customer'), cn.credit_note_number,
		       cn.total_amount, cn.allocated_to_invoice, cn.refunded_amount,
		       cn.status, COALESCE(cn.reason, ''), cn.created_at,
		       COALESCE(i.invoice_number, ''), cn.store_credit_amount, cn.settlement_mode,
		       COALESCE(cn.refund_method, ''), COALESCE(i.currency_code, '')
		FROM credit_notes cn
		LEFT JOIN customers c ON c.id = cn.customer_id AND c.organization_id = cn.organization_id
		LEFT JOIN invoices i ON i.id = cn.invoice_id AND i.organization_id = cn.organization_id
		WHERE cn.id = $1 AND cn.organization_id = $2
	`, id, orgID).Scan(&cn.ID, &cn.OrganizationID, &cn.InvoiceID, &cn.CustomerID,
		&cn.CustomerName, &cn.CreditNoteNumber, &cn.TotalAmount, &cn.AllocatedToInvoice,
		&cn.RefundedAmount, &cn.Status, &cn.Reason, &cn.CreatedAt, &cn.InvoiceNumber,
		&cn.StoreCreditAmount, &cn.SettlementMode, &cn.RefundMethod, &cn.CurrencyCode)
	if errors.Is(err, pgx.ErrNoRows) {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "Credit note not found")
		return
	}
	if err != nil {
		slog.Error("loading credit note", "error", err, "credit_note_id", id, "organization_id", orgID)
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "A database error occurred")
		return
	}
	rows, err := h.db.Query(ctx, `
		SELECT cni.id, cni.credit_note_id, cni.invoice_item_id, cni.variant_id, cni.quantity, cni.unit_price,
		       cni.tax_amount, cni.line_total, cni.inventory_action, COALESCE(pv.sku, ''), COALESCE(p.name, '')
		FROM credit_note_items cni
		LEFT JOIN product_variants pv ON pv.id = cni.variant_id AND pv.organization_id = $2
		LEFT JOIN products p ON p.id = pv.product_id
		WHERE cni.credit_note_id = $1 ORDER BY cni.created_at, cni.id
	`, cn.ID, orgID)
	if err != nil {
		slog.Error("loading credit note items", "error", err, "credit_note_id", id, "organization_id", orgID)
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "A database error occurred")
		return
	}
	defer rows.Close()
	cn.Items = []CreditNoteItem{}
	for rows.Next() {
		var it CreditNoteItem
		if err := rows.Scan(&it.ID, &it.CreditNoteID, &it.InvoiceItemID, &it.VariantID, &it.Quantity,
			&it.UnitPrice, &it.TaxAmount, &it.LineTotal, &it.InventoryAction, &it.SKU, &it.ProductName); err != nil {
			slog.Error("scanning credit note item", "error", err, "credit_note_id", id, "organization_id", orgID)
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", "A database error occurred")
			return
		}
		cn.Items = append(cn.Items, it)
	}
	if err := rows.Err(); err != nil {
		slog.Error("reading credit note items", "error", err, "credit_note_id", id, "organization_id", orgID)
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "A database error occurred")
		return
	}
	response.JSON(w, http.StatusOK, cn)
}
