package accounting

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// BaseCurrency is the organization's accounting currency: what a new document is priced in
// when the client names no currency of its own.
func BaseCurrency(ctx context.Context, q interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}, orgID uuid.UUID) (string, error) {
	var code string
	if err := q.QueryRow(ctx,
		`SELECT COALESCE(NULLIF(currency_code, ''), 'USD') FROM organizations WHERE id = $1`, orgID).Scan(&code); err != nil {
		return "", fmt.Errorf("loading base currency: %w", err)
	}
	return code, nil
}
