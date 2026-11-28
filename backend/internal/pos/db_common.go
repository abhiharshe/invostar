package pos

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/invostar/invostar/pkg/response"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// apiError is a client-facing failure raised inside a database transaction. Returning it from
// the transaction function rolls everything back and maps to a specific HTTP response.
type apiError struct {
	Status  int
	Code    string
	Message string
}

func (e *apiError) Error() string { return e.Code + ": " + e.Message }

func newAPIError(status int, code, message string) *apiError {
	return &apiError{Status: status, Code: code, Message: message}
}

// writeDBError sends an apiError as-is and anything else as a generic 500 (details are logged,
// never returned to the client).
func writeDBError(w http.ResponseWriter, logMsg string, err error) {
	var ae *apiError
	if errors.As(err, &ae) {
		response.Error(w, ae.Status, ae.Code, ae.Message)
		return
	}
	slog.Error(logMsg, "error", err)
	response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "The request failed and no changes were saved")
}

// isUniqueViolation reports whether err is a Postgres unique-constraint violation.
func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

// querier is satisfied by both *pgxpool.Pool and pgx.Tx.
type querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}
