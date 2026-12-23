package accounting

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Document types for NextDocumentSequenceTx (rows of document_counters).
const (
	SeqJournalEntry   = "journal_entry"
	SeqInvoice        = "invoice"
	SeqInvoicePayment = "invoice_payment"
	SeqCreditNote     = "credit_note"
	SeqQuotation       = "quotation"
	SeqProforma        = "proforma"
	SeqDeliveryChallan = "delivery_challan"
	SeqPOSReturn       = "pos_return"
)

// NextDocumentSequenceTx returns the next number (1, 2, 3, ...) for an organization and document
// type, atomically, inside tx. The upsert takes a row lock on the counter that is held until tx
// commits or rolls back, so concurrent transactions are serialized and can never be handed the
// same value; a rolled-back transaction gives its value back (no gaps). Call it as late as
// possible in the transaction to keep that lock short.
func NextDocumentSequenceTx(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, docType string) (int64, error) {
	if orgID == uuid.Nil {
		return 0, errors.New("document sequence requires an organization")
	}
	var next int64
	err := tx.QueryRow(ctx, `
		INSERT INTO document_counters (organization_id, doc_type, last_value)
		VALUES ($1, $2, 1)
		ON CONFLICT (organization_id, doc_type)
		DO UPDATE SET last_value = document_counters.last_value + 1, updated_at = NOW()
		RETURNING last_value
	`, orgID, docType).Scan(&next)
	if err != nil {
		return 0, fmt.Errorf("next %s sequence: %w", docType, err)
	}
	return next, nil
}
