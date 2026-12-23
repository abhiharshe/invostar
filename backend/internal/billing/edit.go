package billing

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/invostar/invostar/internal/accounting"
	"github.com/invostar/invostar/pkg/authctx"
	"github.com/invostar/invostar/pkg/response"
	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"
)

// buildInvoiceLines turns request lines into invoice lines and totals. Shared by create and edit so
// both price a line identically. A bad line is a 400 refError.
func buildInvoiceLines(invoiceID uuid.UUID, reqItems []CreateInvoiceLineItem) (items []InvoiceItem, subtotal, discountTotal, taxTotal decimal.Decimal, err *refError) {
	items = make([]InvoiceItem, len(reqItems))
	for i, it := range reqItems {
		if !it.Quantity.IsPositive() {
			return nil, subtotal, discountTotal, taxTotal, &refError{Status: http.StatusBadRequest, Code: "INVALID_QUANTITY", Message: "Every line needs a positive quantity"}
		}
		if !it.UOMConversionFactor.IsPositive() {
			it.UOMConversionFactor = decimal.NewFromInt(1)
		}
		lineGross := it.UnitPrice.Mul(it.Quantity)
		lineSubtotal := lineGross.Sub(it.DiscountAmount)
		lineTax := lineSubtotal.Mul(it.TaxRatePercent).Div(decimal.NewFromInt(100))
		lineTotal := lineSubtotal.Add(lineTax)

		subtotal = subtotal.Add(lineSubtotal)
		discountTotal = discountTotal.Add(it.DiscountAmount)
		taxTotal = taxTotal.Add(lineTax)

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
			BaseQuantity:        it.Quantity.Mul(it.UOMConversionFactor),
			UnitPrice:           it.UnitPrice,
			DiscountAmount:      it.DiscountAmount,
			TaxAmount:           lineTax,
			LineTotal:           lineTotal,
		}
	}
	return items, subtotal, discountTotal, taxTotal, nil
}

func insertInvoiceItemsTx(ctx context.Context, tx pgx.Tx, items []InvoiceItem) error {
	for _, item := range items {
		if _, err := tx.Exec(ctx, `
			INSERT INTO invoice_items (
				id, invoice_id, variant_id, uom_id, uom_conversion_factor,
				quantity, base_quantity, unit_price, discount_amount, tax_amount,
				line_total, created_at
			) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, NOW())
		`, item.ID, item.InvoiceID, item.VariantID, item.UOMID, item.UOMConversionFactor,
			item.Quantity, item.BaseQuantity, item.UnitPrice, item.DiscountAmount, item.TaxAmount,
			item.LineTotal); err != nil {
			return err
		}
	}
	return nil
}

// UpdateInvoice replaces the lines, customer, terms and notes of an invoice nothing has been paid
// or credited against. In one transaction it reverses what the invoice booked (journals and
// stock), saves the new lines, and posts and issues them again, so the ledger and stock always
// match the document. The number, branch and creation date stay.
func (h *Handler) UpdateInvoice(w http.ResponseWriter, r *http.Request) {
	invID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_ID", "Invalid invoice ID format")
		return
	}
	var req CreateInvoiceRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_JSON", "Malformed request body")
		return
	}
	if len(req.Items) == 0 {
		response.Error(w, http.StatusBadRequest, "EMPTY_ITEMS", "Invoice must contain at least one line item")
		return
	}
	if h.db == nil {
		response.Error(w, http.StatusServiceUnavailable, "NO_DATABASE", "Editing invoices needs a database")
		return
	}

	orgID := getOrganizationID(r)
	ctx := r.Context()
	fail := func(what string, err error) {
		slog.Error(what, "error", err, "invoice_id", invID, "organization_id", orgID)
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to update the invoice")
	}

	items, subtotal, discountTotal, taxTotal, lineErr := buildInvoiceLines(invID, req.Items)
	if lineErr != nil {
		writeLookupError(w, lineErr, "validating invoice lines")
		return
	}
	totalAmount := subtotal.Add(taxTotal)

	tx, err := h.db.Begin(ctx)
	if err != nil {
		fail("begin invoice update", err)
		return
	}
	defer tx.Rollback(ctx)

	var (
		number       string
		status       string
		paid         decimal.Decimal
		oldTotal     decimal.Decimal
		branchID     uuid.UUID
		oldWarehouse uuid.UUID
		createdAt    time.Time
	)
	// The row lock serialises the edit with payments, credit notes and a void.
	err = tx.QueryRow(ctx, `
		SELECT invoice_number, status, paid_amount, total_amount, branch_id, warehouse_id, created_at
		FROM invoices WHERE id = $1 AND organization_id = $2
		FOR UPDATE
	`, invID, orgID).Scan(&number, &status, &paid, &oldTotal, &branchID, &oldWarehouse, &createdAt)
	if errors.Is(err, pgx.ErrNoRows) {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "Invoice not found")
		return
	}
	if err != nil {
		fail("loading invoice to update", err)
		return
	}
	if status == statusCancelled {
		response.Error(w, http.StatusConflict, "ALREADY_CANCELLED", "A void invoice cannot be edited")
		return
	}
	var hasPayments, hasCreditNotes bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM invoice_payments WHERE invoice_id = $1 AND organization_id = $2),
		       EXISTS (SELECT 1 FROM credit_notes WHERE invoice_id = $1 AND organization_id = $2)
	`, invID, orgID).Scan(&hasPayments, &hasCreditNotes); err != nil {
		fail("checking payments and credit notes", err)
		return
	}
	if hasPayments || paid.IsPositive() {
		response.Error(w, http.StatusConflict, "HAS_PAYMENTS", "An invoice with payments cannot be edited; void it after refunding, or issue a credit note")
		return
	}
	if hasCreditNotes {
		response.Error(w, http.StatusConflict, "HAS_CREDIT_NOTES", "An invoice with credit notes cannot be edited")
		return
	}

	// The branch never changes. The warehouse and customer may, and default to what the invoice has.
	if req.CustomerID == uuid.Nil {
		err = tx.QueryRow(ctx, `SELECT customer_id FROM invoices WHERE id = $1 AND organization_id = $2`, invID, orgID).Scan(&req.CustomerID)
		if err != nil {
			fail("loading invoice customer", err)
			return
		}
	}
	if req.WarehouseID == uuid.Nil {
		req.WarehouseID = oldWarehouse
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

	closed := func(err error) bool {
		if errors.Is(err, accounting.ErrPeriodClosed) {
			response.Error(w, http.StatusConflict, "PERIOD_CLOSED", "The accounting period for today is closed, so the invoice cannot be edited")
			return true
		}
		return false
	}
	ledgerFail := func(err error) {
		slog.Error("reposting invoice journal", "error", err, "invoice_id", invID, "organization_id", orgID)
		response.Error(w, http.StatusInternalServerError, "JOURNAL_POST_FAILED", "Failed to update the invoice in the ledger; the invoice was not changed")
	}

	// 1. Take the old booking back out.
	for _, rev := range []struct {
		originals []string
		reversal  string
		label     string
	}{
		{[]string{"invoice", "invoice_edit"}, "invoice_edit", "Edit of Invoice"},
		{[]string{"invoice_cogs", "invoice_cogs_edit"}, "invoice_cogs_edit", "COGS reversal for edit of Invoice"},
	} {
		if err := reverseJournalTx(ctx, tx, orgID, invID, branchID, rev.originals, rev.reversal,
			fmt.Sprintf("%s #%s", rev.label, number)); err != nil {
			if !closed(err) {
				ledgerFail(err)
			}
			return
		}
	}
	if err := restoreInvoiceStockTx(ctx, tx, orgID, oldWarehouse, invID, "invoice_edit"); err != nil {
		fail("restoring invoice stock", err)
		return
	}

	// 2. Replace the lines and the header.
	if _, err := tx.Exec(ctx, `DELETE FROM invoice_items WHERE invoice_id = $1`, invID); err != nil {
		fail("removing old invoice lines", err)
		return
	}
	if err := insertInvoiceItemsTx(ctx, tx, items); err != nil {
		fail("inserting invoice lines", err)
		return
	}
	dueDate := createdAt.AddDate(0, 0, req.PaymentTermsDays)
	if req.PaymentTermsDays <= 0 {
		dueDate = createdAt
	}
	currencyCode, exchangeRate, err := resolveCurrencyAndRate(ctx, tx, orgID, req.CurrencyCode, req.ExchangeRate)
	if err != nil {
		writeLookupError(w, err, "resolving invoice currency", "organization_id", orgID)
		return
	}
	if _, err := tx.Exec(ctx, `
		UPDATE invoices SET customer_id = $3, warehouse_id = $4, payment_terms_days = $5, due_date = $6,
		       subtotal_amount = $7, discount_amount = $8, tax_amount = $9, total_amount = $10,
		       balance_due = $10, currency_code = $11, exchange_rate = $12, notes = $13
		WHERE id = $1 AND organization_id = $2
	`, invID, orgID, req.CustomerID, req.WarehouseID, req.PaymentTermsDays, dueDate,
		subtotal, discountTotal, taxTotal, totalAmount, currencyCode, exchangeRate, req.Notes); err != nil {
		fail("updating invoice", err)
		return
	}

	// 3. Book and issue the new lines.
	jBranch := &branchID
	baseTotal := totalAmount.Mul(exchangeRate).Round(2)
	baseTax := taxTotal.Mul(exchangeRate).Round(2)
	if _, err := ledger.PostSaleTx(ctx, tx, orgID, "invoice", invID,
		fmt.Sprintf("Commercial Tax Invoice #%s (edited)", number), jBranch,
		accounting.AcctReceivable, accounting.AcctB2BRevenue, baseTotal, baseTax); err != nil {
		if !closed(err) {
			ledgerFail(err)
		}
		return
	}
	cogsTotal, err := issueInvoiceStockTx(ctx, tx, orgID, branchID, req.WarehouseID, invID)
	if err != nil {
		writeLookupError(w, err, "issuing invoice stock", "invoice_id", invID, "organization_id", orgID)
		return
	}
	if _, err := ledger.PostCOGSAtTx(ctx, tx, orgID, "invoice_cogs", invID,
		fmt.Sprintf("COGS for Commercial Tax Invoice #%s (edited)", number), jBranch,
		cogsTotal, false, time.Now().UTC(), accounting.PostOptions{}); err != nil {
		if !closed(err) {
			ledgerFail(err)
		}
		return
	}

	var userID uuid.UUID
	if id, ok := authctx.FromContext(ctx); ok {
		userID = id.UserID
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO audit_logs (organization_id, branch_id, actor_user_id, action, resource_type, resource_id, metadata)
		VALUES ($1, $2, (SELECT id FROM users WHERE id = $3 AND organization_id = $1), 'invoice.edit', 'invoice', $4,
		        jsonb_build_object('invoice_number', $5::text, 'old_total', $6::text, 'new_total', $7::text))
	`, orgID, branchID, userID, invID, number, oldTotal.StringFixed(2), totalAmount.StringFixed(2)); err != nil {
		fail("writing edit audit log", err)
		return
	}

	if err := tx.Commit(ctx); err != nil {
		fail("committing invoice update", err)
		return
	}
	response.JSON(w, http.StatusOK, map[string]any{
		"id": invID, "invoice_number": number, "status": status,
		"subtotal_amount": subtotal, "discount_amount": discountTotal, "tax_amount": taxTotal,
		"total_amount": totalAmount, "balance_due": totalAmount,
	})
}
