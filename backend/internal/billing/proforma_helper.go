package billing

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/invostar/invostar/internal/accounting"
	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"
)

// ClientError is a structured 4xx error returned by IssueInvoiceFromQuotationTx.
type ClientError interface {
	error
	HTTPStatus() int
	ErrorCode() string
}

func (e *refError) HTTPStatus() int {
	if e.Status == 0 {
		return http.StatusUnprocessableEntity
	}
	return e.Status
}

func (e *refError) ErrorCode() string {
	return e.Code
}

// IssueInvoiceFromQuotationTx creates a commercial tax invoice from a quotation's lines inside
// the caller's transaction, deducts warehouse stock, and posts the sale + COGS journals.
// When proformaID is non-nil, advancePaid is netted into paid_amount/balance_due and the
// quotation is permitted to already have status='converted' (from ConvertQuotationToProforma).
func IssueInvoiceFromQuotationTx(
	ctx context.Context,
	tx pgx.Tx,
	orgID, warehouseID, qID uuid.UUID,
	proformaID *uuid.UUID,
	advancePaid decimal.Decimal,
	notes string,
) (*Invoice, error) {
	var (
		branchID     uuid.UUID
		customerID   uuid.UUID
		quotationNum string
		subtotal     decimal.Decimal
		discount     decimal.Decimal
		taxAmt       decimal.Decimal
		totalAmt     decimal.Decimal
		qStatus      string
		termsDays    int
		currencyCode string
		rate         decimal.Decimal
	)
	err := tx.QueryRow(ctx, `
		SELECT q.branch_id, q.customer_id, q.quotation_number, q.subtotal_amount,
		       q.discount_amount, q.tax_amount, q.total_amount, q.status,
		       COALESCE(c.payment_terms_days, 30), q.currency_code, q.exchange_rate
		FROM quotations q
		JOIN customers c ON c.id = q.customer_id AND c.organization_id = q.organization_id
		WHERE q.id = $1 AND q.organization_id = $2
		FOR UPDATE OF q
	`, qID, orgID).Scan(&branchID, &customerID, &quotationNum, &subtotal, &discount, &taxAmt, &totalAmt, &qStatus, &termsDays, &currencyCode, &rate)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, &refError{Status: http.StatusNotFound, Code: "NOT_FOUND", Message: "Quotation not found"}
	}
	if err != nil {
		return nil, fmt.Errorf("loading quotation: %w", err)
	}
	if qStatus == "rejected" || qStatus == "expired" {
		return nil, &refError{Status: http.StatusConflict, Code: "QUOTATION_CLOSED", Message: "A " + qStatus + " quotation cannot be invoiced"}
	}
	if proformaID == nil && qStatus == "converted" {
		return nil, &refError{Status: http.StatusConflict, Code: "ALREADY_CONVERTED", Message: "This quotation has already been converted to an invoice"}
	}

	// A proforma was made while the quotation was valid; only a direct conversion checks the date.
	if proformaID == nil {
		if err := CheckQuotationValidityTx(ctx, tx, orgID, qID); err != nil {
			return nil, err
		}
	}

	if err := requireUninvoiced(ctx, tx, orgID, qID); err != nil {
		return nil, err
	}

	resolvedWarehouse, err := resolveWarehouse(ctx, tx, orgID, warehouseID)
	if err != nil {
		return nil, err
	}

	if qStatus != "converted" {
		if _, err := tx.Exec(ctx, `UPDATE quotations SET status = 'converted' WHERE id = $1 AND organization_id = $2`, qID, orgID); err != nil {
			return nil, fmt.Errorf("updating quotation status: %w", err)
		}
	}

	seq, err := accounting.NextDocumentSequenceTx(ctx, tx, orgID, accounting.SeqInvoice)
	if err != nil {
		return nil, fmt.Errorf("numbering invoice: %w", err)
	}
	invoiceNumber := fmt.Sprintf("INV-%s-%04d", time.Now().Format("20060102"), seq)
	if termsDays <= 0 {
		termsDays = 30
	}
	dueDate := time.Now().UTC().AddDate(0, 0, termsDays)

	advancePaid = advancePaid.Round(2)
	if advancePaid.IsNegative() {
		advancePaid = decimal.Zero
	}
	balanceDue := totalAmt.Sub(advancePaid).Round(2)
	invStatus := "issued"
	if balanceDue.LessThanOrEqual(decimal.Zero) {
		balanceDue = decimal.Zero
		invStatus = "paid"
	} else if advancePaid.GreaterThan(decimal.Zero) {
		invStatus = "partially_paid"
	}

	if notes == "" {
		notes = fmt.Sprintf("Converted from Quotation %s", quotationNum)
	}

	invID := uuid.New()
	if _, err := tx.Exec(ctx, `
		INSERT INTO invoices (
			id, organization_id, branch_id, warehouse_id, proforma_id, invoice_number, customer_id,
			payment_terms_days, due_date, subtotal_amount, discount_amount, tax_amount,
			total_amount, paid_amount, balance_due, status, notes, currency_code, exchange_rate,
			quotation_id, created_at
		) VALUES (
			$1, $2, $3, $4, $5, $6, $7,
			$8, $9, $10, $11, $12,
			$13, $14, $15, $16, $17, $18, $19,
			$20, NOW()
		)
	`, invID, orgID, branchID, resolvedWarehouse, proformaID, invoiceNumber, customerID,
		termsDays, dueDate, subtotal, discount, taxAmt,
		totalAmt, advancePaid, balanceDue, invStatus, notes, currencyCode, rate, qID); err != nil {
		return nil, fmt.Errorf("inserting invoice: %w", err)
	}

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
		return nil, fmt.Errorf("copying quotation items: %w", err)
	}

	jBranch := branchID
	if _, err := ledger.PostSaleTx(ctx, tx, orgID, "invoice", invID,
		fmt.Sprintf("Commercial Tax Invoice #%s", invoiceNumber), &jBranch,
		accounting.AcctReceivable, accounting.AcctB2BRevenue, totalAmt.Mul(rate).Round(2), taxAmt.Mul(rate).Round(2)); err != nil {
		if errors.Is(err, accounting.ErrPeriodClosed) {
			return nil, &refError{Status: http.StatusConflict, Code: "PERIOD_CLOSED", Message: "The accounting period for today is closed, so the invoice cannot be issued"}
		}
		return nil, fmt.Errorf("posting invoice journal: %w", err)
	}

	cogsTotal, err := issueInvoiceStockTx(ctx, tx, orgID, branchID, resolvedWarehouse, invID)
	if err != nil {
		return nil, err
	}

	if _, err := ledger.PostCOGSAtTx(ctx, tx, orgID, "invoice_cogs", invID,
		fmt.Sprintf("COGS for Commercial Tax Invoice #%s", invoiceNumber), &jBranch,
		cogsTotal, false, time.Now().UTC(), accounting.PostOptions{}); err != nil {
		if errors.Is(err, accounting.ErrPeriodClosed) {
			return nil, &refError{Status: http.StatusConflict, Code: "PERIOD_CLOSED", Message: "The accounting period for today is closed, so COGS cannot be posted"}
		}
		return nil, fmt.Errorf("posting invoice COGS journal: %w", err)
	}

	return &Invoice{
		ID:               invID,
		OrganizationID:   orgID,
		BranchID:         branchID,
		WarehouseID:      resolvedWarehouse,
		ProformaID:       proformaID,
		InvoiceNumber:    invoiceNumber,
		CustomerID:       customerID,
		PaymentTermsDays: termsDays,
		DueDate:          dueDate,
		SubtotalAmount:   subtotal,
		DiscountAmount:   discount,
		TaxAmount:        taxAmt,
		TotalAmount:      totalAmt,
		PaidAmount:       advancePaid,
		BalanceDue:       balanceDue,
		CurrencyCode:     currencyCode,
		ExchangeRate:     rate,
		Status:           invStatus,
		Notes:            notes,
		Items:            []InvoiceItem{},
		Payments:         []InvoicePayment{},
		CreatedAt:        time.Now().UTC(),
	}, nil
}

// requireUninvoiced refuses a quotation that already has a commercial invoice.
func requireUninvoiced(ctx context.Context, tx pgx.Tx, orgID, qID uuid.UUID) error {
	var exists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM invoices WHERE organization_id = $1 AND quotation_id = $2)`, orgID, qID).Scan(&exists); err != nil {
		return fmt.Errorf("checking for an existing invoice: %w", err)
	}
	if exists {
		return &refError{Status: http.StatusConflict, Code: "ALREADY_CONVERTED", Message: "This quotation has already been converted to an invoice"}
	}
	return nil
}
