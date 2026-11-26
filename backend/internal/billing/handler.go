package billing

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/invostar/invostar/pkg/authctx"
	"github.com/invostar/invostar/pkg/response"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
)

func getOrganizationID(r *http.Request) uuid.UUID {
	if id, ok := authctx.FromContext(r.Context()); ok && id.OrganizationID != uuid.Nil {
		return id.OrganizationID
	}
	return uuid.MustParse("00000000-0000-0000-0000-000000000001")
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
	InvoiceID         uuid.UUID              `json:"invoice_id,omitempty"`
	Reason            string                 `json:"reason"`
	AllocateToInvoice bool                   `json:"allocate_to_invoice"`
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
	r.Post("/credit-notes", h.CreateCreditNote)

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
			       i.paid_amount, i.balance_due, i.status, COALESCE(i.notes, '') as notes, i.created_at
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
				&inv.Status, &inv.Notes, &inv.CreatedAt,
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

	orgID := getOrganizationID(r)

	if h.db != nil {
		ctx := r.Context()
		if req.BranchID == uuid.Nil {
			_ = h.db.QueryRow(ctx, `SELECT id FROM branches WHERE organization_id = $1 AND is_active = TRUE ORDER BY created_at ASC LIMIT 1`, orgID).Scan(&req.BranchID)
		}
		if req.WarehouseID == uuid.Nil {
			_ = h.db.QueryRow(ctx, `SELECT id FROM warehouses WHERE organization_id = $1 AND is_active = TRUE ORDER BY created_at ASC LIMIT 1`, orgID).Scan(&req.WarehouseID)
		}

		var count int
		_ = h.db.QueryRow(ctx, `SELECT COUNT(*) FROM invoices WHERE organization_id = $1`, orgID).Scan(&count)
		invoiceNumber := fmt.Sprintf("INV-%s-%04d-%s", time.Now().Format("20060102"), count+1, strings.ToUpper(uuid.New().String()[:4]))

		tx, err := h.db.Begin(ctx)
		if err != nil {
			response.Error(w, http.StatusInternalServerError, "TX_ERROR", "Failed to start database transaction")
			return
		}
		defer tx.Rollback(ctx)

		_, err = tx.Exec(ctx, `
			INSERT INTO invoices (
				id, organization_id, branch_id, warehouse_id, invoice_number, customer_id,
				payment_terms_days, due_date, subtotal_amount, discount_amount, tax_amount,
				total_amount, paid_amount, balance_due, status, notes, created_at
			) VALUES (
				$1, $2, $3, $4, $5, $6,
				$7, $8, $9, $10, $11,
				$12, $13, $14, $15, $16, NOW()
			)
		`, invoiceID, orgID, req.BranchID, req.WarehouseID, invoiceNumber, req.CustomerID,
		   req.PaymentTermsDays, dueDate, subtotal, discountTotal, taxTotal,
		   totalAmount, decimal.Zero, totalAmount, "issued", req.Notes)
		if err != nil {
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", fmt.Sprintf("Failed to insert invoice: %v", err))
			return
		}

		for _, item := range items {
			if item.UOMID == uuid.Nil {
				_ = tx.QueryRow(ctx, `SELECT id FROM uoms LIMIT 1`).Scan(&item.UOMID)
			}
			if item.VariantID == uuid.Nil {
				_ = tx.QueryRow(ctx, `SELECT id FROM product_variants LIMIT 1`).Scan(&item.VariantID)
			}
			_, err = tx.Exec(ctx, `
				INSERT INTO invoice_items (
					id, invoice_id, variant_id, uom_id, uom_conversion_factor,
					quantity, base_quantity, unit_price, discount_amount, tax_amount,
					line_total, created_at
				) VALUES (
					$1, $2, $3, $4, $5,
					$6, $7, $8, $9, $10,
					$11, NOW()
				)
			`, item.ID, invoiceID, item.VariantID, item.UOMID, item.UOMConversionFactor,
			   item.Quantity, item.BaseQuantity, item.UnitPrice, item.DiscountAmount, item.TaxAmount,
			   item.LineTotal)
			if err != nil {
				response.Error(w, http.StatusInternalServerError, "DB_ERROR", fmt.Sprintf("Failed to insert invoice line item: %v", err))
				return
			}
		}

		// Automatic Double-Entry Journal Posting for B2B Sales Invoice
		var arAccID, revAccID, taxAccID uuid.UUID
		_ = tx.QueryRow(ctx, `SELECT id FROM accounts WHERE organization_id = $1 AND account_number = '1200' LIMIT 1`, orgID).Scan(&arAccID)
		_ = tx.QueryRow(ctx, `SELECT id FROM accounts WHERE organization_id = $1 AND account_number = '4020' LIMIT 1`, orgID).Scan(&revAccID)
		if taxTotal.GreaterThan(decimal.Zero) {
			_ = tx.QueryRow(ctx, `SELECT id FROM accounts WHERE organization_id = $1 AND account_number = '2110' LIMIT 1`, orgID).Scan(&taxAccID)
		}

		if arAccID != uuid.Nil && revAccID != uuid.Nil {
			netRevenue := subtotal.Sub(discountTotal)
			if taxTotal.IsZero() || taxAccID == uuid.Nil {
				netRevenue = totalAmount
			}

			entryID := uuid.New()
			var jCount int
			_ = tx.QueryRow(ctx, `SELECT COUNT(*) FROM journal_entries WHERE organization_id = $1`, orgID).Scan(&jCount)
			jEntryNumber := fmt.Sprintf("JRN-%s-%04d-%s", time.Now().Format("20060102"), jCount+1, strings.ToUpper(uuid.New().String()[:4]))
			jNarration := fmt.Sprintf("Commercial Tax Invoice #%s", invoiceNumber)

			_, jErr := tx.Exec(ctx, `
				INSERT INTO journal_entries (
					id, organization_id, entry_number, entry_date, reference_type, reference_id, narration, created_at
				) VALUES (
					$1, $2, $3, CURRENT_DATE, 'invoice', $4, $5, NOW()
				)
			`, entryID, orgID, jEntryNumber, invoiceID, jNarration)
			if jErr == nil {
				// 1. Debit Accounts Receivable
				_, _ = tx.Exec(ctx, `
					INSERT INTO journal_lines (id, journal_entry_id, account_id, branch_id, debit, credit, created_at)
					VALUES (gen_random_uuid(), $1, $2, $3, $4, 0.00, NOW())
				`, entryID, arAccID, req.BranchID, totalAmount)

				// 2. Credit Sales Revenue
				_, _ = tx.Exec(ctx, `
					INSERT INTO journal_lines (id, journal_entry_id, account_id, branch_id, debit, credit, created_at)
					VALUES (gen_random_uuid(), $1, $2, $3, 0.00, $4, NOW())
				`, entryID, revAccID, req.BranchID, netRevenue)

				// 3. Credit Tax Output Payable (if tax > 0)
				if taxTotal.GreaterThan(decimal.Zero) && taxAccID != uuid.Nil {
					_, _ = tx.Exec(ctx, `
						INSERT INTO journal_lines (id, journal_entry_id, account_id, branch_id, debit, credit, created_at)
						VALUES (gen_random_uuid(), $1, $2, $3, 0.00, $4, NOW())
					`, entryID, taxAccID, req.BranchID, taxTotal)
				}
			}
		}

		if err := tx.Commit(ctx); err != nil {
			response.Error(w, http.StatusInternalServerError, "COMMIT_ERROR", fmt.Sprintf("Failed to commit invoice transaction: %v", err))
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
			       i.paid_amount, i.balance_due, i.status, COALESCE(i.notes, '') as notes, i.created_at
			FROM invoices i
			LEFT JOIN customers c ON c.id = i.customer_id
			WHERE i.id = $1 AND i.organization_id = $2
		`, invID, orgID).Scan(
			&inv.ID, &inv.OrganizationID, &inv.BranchID, &inv.WarehouseID, &inv.ProformaID,
			&inv.InvoiceNumber, &inv.CustomerID, &inv.CustomerName, &inv.CustomerTaxID,
			&inv.PaymentTermsDays, &dueDate, &inv.SubtotalAmount, &inv.DiscountAmount,
			&inv.TaxAmount, &inv.TotalAmount, &inv.PaidAmount, &inv.BalanceDue,
			&inv.Status, &inv.Notes, &inv.CreatedAt,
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
			       it.discount_amount, it.tax_amount, it.line_total
			FROM invoice_items it
			LEFT JOIN product_variants pv ON pv.id = it.variant_id
			LEFT JOIN products p ON p.id = pv.product_id
			LEFT JOIN uoms u ON u.id = it.uom_id
			WHERE it.invoice_id = $1
			ORDER BY it.created_at ASC
		`, invID)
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
				); err == nil {
					inv.Items = append(inv.Items, item)
				}
			}
		}

		// Fetch payments
		payRows, err := h.db.Query(ctx, `
			SELECT id, organization_id, invoice_id, payment_number, payment_date,
			       amount, payment_method, COALESCE(reference_code, '') as reference_code,
			       COALESCE(notes, '') as notes, created_at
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
					&pay.Notes, &pay.CreatedAt,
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

		var (
			totalAmount decimal.Decimal
			paidAmount  decimal.Decimal
			balanceDue  decimal.Decimal
			status      string
		)
		err = tx.QueryRow(ctx, `
			SELECT total_amount, paid_amount, balance_due, status
			FROM invoices
			WHERE id = $1 AND organization_id = $2
			FOR UPDATE
		`, invID, orgID).Scan(&totalAmount, &paidAmount, &balanceDue, &status)
		if err != nil {
			response.Error(w, http.StatusNotFound, "NOT_FOUND", "Invoice not found")
			return
		}

		if status == "paid" || balanceDue.LessThanOrEqual(decimal.Zero) {
			response.Error(w, http.StatusBadRequest, "ALREADY_PAID", "Invoice is already fully settled")
			return
		}

		if req.Amount.GreaterThan(balanceDue) {
			response.Error(w, http.StatusBadRequest, "EXCEEDS_BALANCE", fmt.Sprintf("Payment amount %s exceeds balance due %s", req.Amount, balanceDue))
			return
		}

		newPaid := paidAmount.Add(req.Amount)
		newBalance := totalAmount.Sub(newPaid)
		newStatus := "partially_paid"
		if newBalance.LessThanOrEqual(decimal.Zero) {
			newStatus = "paid"
			newBalance = decimal.Zero
		}

		var count int
		_ = tx.QueryRow(ctx, `SELECT COUNT(*) FROM invoice_payments WHERE organization_id = $1`, orgID).Scan(&count)
		paymentNumber := fmt.Sprintf("PAY-%s-%04d-%s", time.Now().Format("20060102"), count+1, strings.ToUpper(uuid.New().String()[:4]))

		paymentID := uuid.New()
		payment := InvoicePayment{
			ID:             paymentID,
			OrganizationID: orgID,
			InvoiceID:      invID,
			PaymentNumber:  paymentNumber,
			PaymentDate:    time.Now().UTC(),
			Amount:         req.Amount,
			PaymentMethod:  req.PaymentMethod,
			ReferenceCode:  req.ReferenceCode,
			Notes:          req.Notes,
			CreatedAt:      time.Now().UTC(),
		}

		_, err = tx.Exec(ctx, `
			INSERT INTO invoice_payments (
				id, organization_id, invoice_id, payment_number, payment_date,
				amount, payment_method, reference_code, notes, created_at
			) VALUES ($1, $2, $3, $4, CURRENT_DATE, $5, $6, $7, $8, NOW())
		`, payment.ID, orgID, invID, paymentNumber, req.Amount, req.PaymentMethod, req.ReferenceCode, req.Notes)
		if err != nil {
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", fmt.Sprintf("Failed to record payment: %v", err))
			return
		}

		_, err = tx.Exec(ctx, `
			UPDATE invoices
			SET paid_amount = $1, balance_due = $2, status = $3
			WHERE id = $4
		`, newPaid, newBalance, newStatus, invID)
		if err != nil {
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to update invoice balance")
			return
		}

		// Automatic Double-Entry Journal Posting for Invoice Payment Settlement
		var cashOrBankAccID, arAccID uuid.UUID
		accNum := "1010"
		if req.PaymentMethod == "bank_transfer" || req.PaymentMethod == "cheque" {
			accNum = "1020"
		}
		_ = tx.QueryRow(ctx, `SELECT id FROM accounts WHERE organization_id = $1 AND account_number = $2 LIMIT 1`, orgID, accNum).Scan(&cashOrBankAccID)
		_ = tx.QueryRow(ctx, `SELECT id FROM accounts WHERE organization_id = $1 AND account_number = '1200' LIMIT 1`, orgID).Scan(&arAccID)

		if cashOrBankAccID != uuid.Nil && arAccID != uuid.Nil {
			entryID := uuid.New()
			var jCount int
			_ = tx.QueryRow(ctx, `SELECT COUNT(*) FROM journal_entries WHERE organization_id = $1`, orgID).Scan(&jCount)
			jEntryNumber := fmt.Sprintf("JRN-%s-%04d-%s", time.Now().Format("20060102"), jCount+1, strings.ToUpper(uuid.New().String()[:4]))
			jNarration := fmt.Sprintf("Customer Payment #%s for Invoice", paymentNumber)

			_, jErr := tx.Exec(ctx, `
				INSERT INTO journal_entries (
					id, organization_id, entry_number, entry_date, reference_type, reference_id, narration, created_at
				) VALUES (
					$1, $2, $3, CURRENT_DATE, 'payment', $4, $5, NOW()
				)
			`, entryID, orgID, jEntryNumber, payment.ID, jNarration)
			if jErr == nil {
				// 1. Debit Cash/Bank
				_, _ = tx.Exec(ctx, `
					INSERT INTO journal_lines (id, journal_entry_id, account_id, debit, credit, created_at)
					VALUES (gen_random_uuid(), $1, $2, $3, 0.00, NOW())
				`, entryID, cashOrBankAccID, req.Amount)

				// 2. Credit Accounts Receivable
				_, _ = tx.Exec(ctx, `
					INSERT INTO journal_lines (id, journal_entry_id, account_id, debit, credit, created_at)
					VALUES (gen_random_uuid(), $1, $2, 0.00, $3, NOW())
				`, entryID, arAccID, req.Amount)
			}
		}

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
		)
		err = tx.QueryRow(ctx, `
			SELECT total_amount, balance_due, customer_id, status
			FROM invoices
			WHERE id = $1 AND organization_id = $2
			FOR UPDATE
		`, invID, orgID).Scan(&totalAmount, &balanceDue, &customerID, &status)
		if err != nil {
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

		if totalCredit.GreaterThan(totalAmount) {
			response.Error(w, http.StatusBadRequest, "EXCEEDS_INVOICE", "Credit note amount exceeds total invoice value")
			return
		}

		allocatedToInvoice := decimal.Zero
		if req.AllocateToInvoice {
			allocatedToInvoice = totalCredit
			if allocatedToInvoice.GreaterThan(balanceDue) {
				allocatedToInvoice = balanceDue
			}
			newBalance := balanceDue.Sub(allocatedToInvoice)
			newStatus := status
			if newBalance.LessThanOrEqual(decimal.Zero) {
				newBalance = decimal.Zero
				newStatus = "paid"
			}
			_, err = tx.Exec(ctx, `UPDATE invoices SET balance_due = $1, status = $2 WHERE id = $3`, newBalance, newStatus, invID)
			if err != nil {
				response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to update invoice balance")
				return
			}
		}

		var count int
		_ = tx.QueryRow(ctx, `SELECT COUNT(*) FROM credit_notes WHERE organization_id = $1`, orgID).Scan(&count)
		cnNumber := fmt.Sprintf("CRN-%s-%04d-%s", time.Now().Format("20060102"), count+1, strings.ToUpper(uuid.New().String()[:4]))

		_, err = tx.Exec(ctx, `
			INSERT INTO credit_notes (
				id, organization_id, invoice_id, customer_id, credit_note_number,
				total_amount, allocated_to_invoice, refunded_amount, status, reason, created_at
			) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, 'issued', $9, NOW())
		`, creditNoteID, orgID, invID, customerID, cnNumber, totalCredit, allocatedToInvoice, totalCredit.Sub(allocatedToInvoice), req.Reason)
		if err != nil {
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", fmt.Sprintf("Failed to insert credit note: %v", err))
			return
		}

		for _, item := range items {
			_, err = tx.Exec(ctx, `
				INSERT INTO credit_note_items (
					id, credit_note_id, invoice_item_id, variant_id,
					quantity, unit_price, tax_amount, line_total, inventory_action, created_at
				) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, NOW())
			`, item.ID, creditNoteID, item.InvoiceItemID, item.VariantID,
			   item.Quantity, item.UnitPrice, item.TaxAmount, item.LineTotal, item.InventoryAction)
			if err != nil {
				response.Error(w, http.StatusInternalServerError, "DB_ERROR", fmt.Sprintf("Failed to insert credit note item: %v", err))
				return
			}
		}

		if err := tx.Commit(ctx); err != nil {
			response.Error(w, http.StatusInternalServerError, "COMMIT_ERROR", "Failed to commit credit note transaction")
			return
		}

		var custName string
		_ = h.db.QueryRow(ctx, `SELECT name FROM customers WHERE id = $1`, customerID).Scan(&custName)

		cn := &CreditNote{
			ID:                 creditNoteID,
			OrganizationID:     orgID,
			InvoiceID:          invID,
			CustomerID:         customerID,
			CustomerName:       custName,
			CreditNoteNumber:   cnNumber,
			TotalAmount:        totalCredit,
			AllocatedToInvoice: allocatedToInvoice,
			RefundedAmount:     totalCredit.Sub(allocatedToInvoice),
			Status:             "issued",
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
		if req.BranchID == uuid.Nil {
			_ = h.db.QueryRow(ctx, `SELECT id FROM branches WHERE organization_id = $1 AND is_active = TRUE ORDER BY created_at ASC LIMIT 1`, orgID).Scan(&req.BranchID)
		}
		var count int
		_ = h.db.QueryRow(ctx, `SELECT COUNT(*) FROM quotations WHERE organization_id = $1`, orgID).Scan(&count)
		req.QuotationNumber = fmt.Sprintf("QT-%s-%04d", time.Now().Format("20060102"), count+1)

		if req.ValidUntil.IsZero() {
			req.ValidUntil = time.Now().AddDate(0, 0, 14)
		}

		tx, err := h.db.Begin(ctx)
		if err != nil {
			response.Error(w, http.StatusInternalServerError, "TX_ERROR", "Failed to start database transaction")
			return
		}
		defer tx.Rollback(ctx)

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
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", fmt.Sprintf("Failed to insert quotation: %v", err))
			return
		}

		for _, item := range req.Items {
			if item.UOMID == uuid.Nil {
				_ = tx.QueryRow(ctx, `SELECT id FROM uoms LIMIT 1`).Scan(&item.UOMID)
			}
			_, err = tx.Exec(ctx, `
				INSERT INTO quotation_items (
					id, quotation_id, variant_id, uom_id, uom_conversion_factor,
					quantity, unit_price, discount_amount, tax_amount, line_total, created_at
				) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, NOW())
			`, uuid.New(), req.ID, item.VariantID, item.UOMID, item.UOMConversionFactor,
			   item.Quantity, item.UnitPrice, item.DiscountAmount, item.TaxAmount, item.LineTotal)
			if err != nil {
				response.Error(w, http.StatusInternalServerError, "DB_ERROR", fmt.Sprintf("Failed to insert quotation line item: %v", err))
				return
			}
		}

		if err := tx.Commit(ctx); err != nil {
			response.Error(w, http.StatusInternalServerError, "COMMIT_ERROR", "Failed to commit quotation transaction")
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
		)
		err = tx.QueryRow(ctx, `
			SELECT branch_id, customer_id, quotation_number, subtotal_amount,
			       discount_amount, tax_amount, total_amount, status
			FROM quotations
			WHERE id = $1 AND organization_id = $2
			FOR UPDATE
		`, qID, orgID).Scan(&branchID, &customerID, &quotationNum, &subtotal, &discount, &taxAmt, &totalAmt, &status)
		if err != nil {
			response.Error(w, http.StatusNotFound, "NOT_FOUND", "Quotation not found")
			return
		}

		// Update quotation status
		_, err = tx.Exec(ctx, `UPDATE quotations SET status = 'converted' WHERE id = $1`, qID)
		if err != nil {
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to update quotation status")
			return
		}

		// Pick warehouse
		var warehouseID uuid.UUID
		_ = tx.QueryRow(ctx, `SELECT id FROM warehouses WHERE organization_id = $1 AND is_active = TRUE ORDER BY created_at ASC LIMIT 1`, orgID).Scan(&warehouseID)

		var count int
		_ = tx.QueryRow(ctx, `SELECT COUNT(*) FROM invoices WHERE organization_id = $1`, orgID).Scan(&count)
		invoiceNumber := fmt.Sprintf("INV-%s-%04d", time.Now().Format("20060102"), count+1)
		dueDate := time.Now().AddDate(0, 0, 30)

		invID := uuid.New()
		notes := fmt.Sprintf("Converted from Quotation %s", quotationNum)

		_, err = tx.Exec(ctx, `
			INSERT INTO invoices (
				id, organization_id, branch_id, warehouse_id, invoice_number, customer_id,
				payment_terms_days, due_date, subtotal_amount, discount_amount, tax_amount,
				total_amount, paid_amount, balance_due, status, notes, created_at
			) VALUES (
				$1, $2, $3, $4, $5, $6,
				30, $7, $8, $9, $10,
				$11, 0.00, $11, 'issued', $12, NOW()
			)
		`, invID, orgID, branchID, warehouseID, invoiceNumber, customerID,
		   dueDate, subtotal, discount, taxAmt, totalAmt, notes)
		if err != nil {
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", fmt.Sprintf("Failed to create invoice from quotation: %v", err))
			return
		}

		// Copy items from quotation_items to invoice_items
		qRows, err := tx.Query(ctx, `
			SELECT variant_id, uom_id, uom_conversion_factor, quantity, unit_price,
			       discount_amount, tax_amount, line_total
			FROM quotation_items
			WHERE quotation_id = $1
		`, qID)
		if err == nil {
			defer qRows.Close()
			for qRows.Next() {
				var (
					vID, uID uuid.UUID
					factor, qty, price, disc, tAmt, lTotal decimal.Decimal
				)
				if err := qRows.Scan(&vID, &uID, &factor, &qty, &price, &disc, &tAmt, &lTotal); err == nil {
					baseQty := qty.Mul(factor)
					_, _ = tx.Exec(ctx, `
						INSERT INTO invoice_items (
							id, invoice_id, variant_id, uom_id, uom_conversion_factor,
							quantity, base_quantity, unit_price, discount_amount, tax_amount,
							line_total, created_at
						) VALUES (
							$1, $2, $3, $4, $5,
							$6, $7, $8, $9, $10,
							$11, NOW()
						)
					`, uuid.New(), invID, vID, uID, factor, qty, baseQty, price, disc, tAmt, lTotal)
				}
			}
		}

		if err := tx.Commit(ctx); err != nil {
			response.Error(w, http.StatusInternalServerError, "COMMIT_ERROR", "Failed to commit invoice conversion")
			return
		}

		var custName string
		_ = h.db.QueryRow(ctx, `SELECT name FROM customers WHERE id = $1`, customerID).Scan(&custName)

		invoice := &Invoice{
			ID:               invID,
			OrganizationID:   orgID,
			BranchID:         branchID,
			WarehouseID:      warehouseID,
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

// ListCreditNotes returns all credit notes.
func (h *Handler) ListCreditNotes(w http.ResponseWriter, r *http.Request) {
	if h.db != nil {
		orgID := getOrganizationID(r)
		rows, err := h.db.Query(r.Context(), `
			SELECT cn.id, cn.organization_id, cn.invoice_id, cn.customer_id,
			       COALESCE(c.name, 'Customer') as customer_name, cn.credit_note_number,
			       cn.total_amount, cn.allocated_to_invoice, cn.refunded_amount,
			       cn.status, COALESCE(cn.reason, '') as reason, cn.created_at
			FROM credit_notes cn
			LEFT JOIN customers c ON c.id = cn.customer_id
			WHERE cn.organization_id = $1
			ORDER BY cn.created_at DESC
		`, orgID)
		if err != nil {
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to query credit notes")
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
				&cn.Reason, &cn.CreatedAt,
			); err == nil {
				cn.Items = []CreditNoteItem{}
				cns = append(cns, &cn)
			}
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
