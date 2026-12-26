package billing

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// CheckQuotationValidityTx refuses a quotation whose validity date has passed. One the customer
// accepted was agreed in time, so it stays convertible. A missing quotation is left to the caller.
func CheckQuotationValidityTx(ctx context.Context, tx pgx.Tx, orgID, quotationID uuid.UUID) error {
	var lapsed bool
	err := tx.QueryRow(ctx, `
		SELECT status <> 'accepted' AND valid_until < CURRENT_DATE
		FROM quotations WHERE id = $1 AND organization_id = $2
	`, quotationID, orgID).Scan(&lapsed)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("checking quotation validity: %w", err)
	}
	if lapsed {
		return &refError{Status: http.StatusConflict, Code: "QUOTATION_EXPIRED", Message: "This quotation is past its valid-until date. Expire it, reopen it and set a new date."}
	}
	return nil
}
