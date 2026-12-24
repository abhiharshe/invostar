package billing

import (
	"context"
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

const statusCancelled = "cancelled"

// CancelInvoice voids an invoice that has no payments and no credit notes. In one transaction it
// reverses the journals the invoice posted, returns the stock it took out, sets the balance to
// zero and writes an audit row.
func (h *Handler) CancelInvoice(w http.ResponseWriter, r *http.Request) {
	invID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_ID", "Invalid invoice ID format")
		return
	}
	if h.db == nil {
		response.Error(w, http.StatusServiceUnavailable, "NO_DATABASE", "Voiding invoices needs a database")
		return
	}

	orgID := getOrganizationID(r)
	ctx := r.Context()
	fail := func(what string, err error) {
		slog.Error(what, "error", err, "invoice_id", invID, "organization_id", orgID)
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to void the invoice")
	}

	tx, err := h.db.Begin(ctx)
	if err != nil {
		fail("begin invoice cancellation", err)
		return
	}
	defer tx.Rollback(ctx)

	var (
		number      string
		status      string
		paid        decimal.Decimal
		total       decimal.Decimal
		branchID    uuid.UUID
		warehouseID uuid.UUID
	)
	// The row lock serialises this with payments and credit notes on the same invoice.
	err = tx.QueryRow(ctx, `
		SELECT invoice_number, status, paid_amount, total_amount, branch_id, warehouse_id
		FROM invoices WHERE id = $1 AND organization_id = $2
		FOR UPDATE
	`, invID, orgID).Scan(&number, &status, &paid, &total, &branchID, &warehouseID)
	if errors.Is(err, pgx.ErrNoRows) {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "Invoice not found")
		return
	}
	if err != nil {
		fail("loading invoice to void", err)
		return
	}
	if status == statusCancelled {
		response.Error(w, http.StatusConflict, "ALREADY_CANCELLED", "This invoice is already void")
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
	// paid_amount also covers proforma advances, which have no invoice_payments row.
	if hasPayments || paid.IsPositive() {
		response.Error(w, http.StatusConflict, "HAS_PAYMENTS", "An invoice with payments cannot be voided; issue a credit note instead")
		return
	}
	if hasCreditNotes {
		response.Error(w, http.StatusConflict, "HAS_CREDIT_NOTES", "An invoice with credit notes cannot be voided")
		return
	}

	for _, rev := range []struct {
		originals []string
		reversal  string
		label     string
	}{
		{[]string{"invoice", "invoice_edit"}, "invoice_cancel", "Void of Invoice"},
		{[]string{"invoice_cogs", "invoice_cogs_edit"}, "invoice_cogs_cancel", "COGS reversal for void of Invoice"},
	} {
		if err := reverseJournalTx(ctx, tx, orgID, invID, branchID, rev.originals, rev.reversal,
			fmt.Sprintf("%s #%s", rev.label, number)); err != nil {
			if errors.Is(err, accounting.ErrPeriodClosed) {
				response.Error(w, http.StatusConflict, "PERIOD_CLOSED", "The accounting period for today is closed, so the invoice cannot be voided")
				return
			}
			slog.Error("reversing invoice journal", "error", err, "invoice_id", invID, "organization_id", orgID)
			response.Error(w, http.StatusInternalServerError, "JOURNAL_POST_FAILED", "Failed to reverse the invoice in the ledger; the invoice was not voided")
			return
		}
	}

	if err := restoreInvoiceStockTx(ctx, tx, orgID, warehouseID, invID, "invoice_cancel"); err != nil {
		fail("restoring invoice stock", err)
		return
	}

	if _, err := tx.Exec(ctx, `
		UPDATE invoices SET status = $1, balance_due = 0 WHERE id = $2 AND organization_id = $3
	`, statusCancelled, invID, orgID); err != nil {
		fail("marking invoice cancelled", err)
		return
	}

	var userID uuid.UUID
	if id, ok := authctx.FromContext(ctx); ok {
		userID = id.UserID
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO audit_logs (organization_id, branch_id, actor_user_id, action, resource_type, resource_id, metadata)
		VALUES ($1, $2, (SELECT id FROM users WHERE id = $3 AND organization_id = $1), 'invoice.cancel', 'invoice', $4,
		        jsonb_build_object('invoice_number', $5::text, 'total_amount', $6::text))
	`, orgID, branchID, userID, invID, number, total.StringFixed(2)); err != nil {
		fail("writing void audit log", err)
		return
	}

	if err := tx.Commit(ctx); err != nil {
		fail("committing invoice cancellation", err)
		return
	}

	response.JSON(w, http.StatusOK, map[string]any{"id": invID, "status": statusCancelled, "balance_due": decimal.Zero})
}

// reverseJournalTx posts the mirror image of what the document currently has booked: the net per
// account of every entry recorded under refTypes for refID. Reversing the net (not the original
// alone) keeps a void correct after an edit, and matches what was booked even if prices or costs
// have changed since. A document that posted nothing (for example one created by the CRM
// conversion) has nothing to reverse.
func reverseJournalTx(ctx context.Context, tx pgx.Tx, orgID, refID, branchID uuid.UUID, refTypes []string, reversalType, narration string) error {
	rows, err := tx.Query(ctx, `
		SELECT jl.account_id, SUM(jl.debit) - SUM(jl.credit)
		FROM journal_entries je
		JOIN journal_lines jl ON jl.journal_entry_id = je.id
		WHERE je.organization_id = $1 AND je.reference_type = ANY($2) AND je.reference_id = $3
		GROUP BY jl.account_id
		HAVING SUM(jl.debit) <> SUM(jl.credit)
		ORDER BY jl.account_id
	`, orgID, refTypes, refID)
	if err != nil {
		return fmt.Errorf("loading %s journal: %w", refTypes[0], err)
	}
	lines, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (accounting.JournalLine, error) {
		var l accounting.JournalLine
		var net decimal.Decimal
		if err := row.Scan(&l.AccountID, &net); err != nil {
			return l, err
		}
		// A net debit is cancelled by a credit and the other way round.
		if net.IsPositive() {
			l.Credit = net
		} else {
			l.Debit = net.Neg()
		}
		return l, nil
	})
	if err != nil {
		return fmt.Errorf("reading %s journal: %w", refTypes[0], err)
	}
	if len(lines) == 0 {
		return nil
	}
	_, err = ledger.PostJournalEntryAtTx(ctx, tx, orgID, reversalType, refID, narration, &branchID,
		lines, time.Now().UTC(), accounting.PostOptions{})
	return err
}
