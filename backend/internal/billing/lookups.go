package billing

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/google/uuid"
	"github.com/invostar/invostar/pkg/response"
	"github.com/jackc/pgx/v5"
)

// rowQuerier is satisfied by *pgxpool.Pool and pgx.Tx.
type rowQuerier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// refError is a client-facing problem with a referenced record (missing, or not in the caller's
// organization). It maps to a 4xx and never carries database text.
type refError struct {
	Status  int // zero means 422
	Code    string
	Message string
}

func (e *refError) Error() string { return e.Code + ": " + e.Message }

// writeLookupError answers a failed lookup: a refError becomes a 422 with its own safe message;
// anything else is a database failure that is logged here and answered with a generic 500.
func writeLookupError(w http.ResponseWriter, err error, what string, args ...any) {
	var re *refError
	if errors.As(err, &re) {
		status := re.Status
		if status == 0 {
			status = http.StatusUnprocessableEntity
		}
		response.Error(w, status, re.Code, re.Message)
		return
	}
	slog.Error(what, append(args, "error", err)...)
	response.Error(w, http.StatusInternalServerError, "DB_ERROR", "A database error occurred")
}

// resolveBranch returns the requested branch if it is an active branch of the organization. With
// id == uuid.Nil it returns the organization's oldest active branch (ties broken by id), and a
// refError if the organization has none. It never returns another tenant's row.
func resolveBranch(ctx context.Context, q rowQuerier, orgID, id uuid.UUID) (uuid.UUID, error) {
	return resolveOwned(ctx, q, orgID, id, "branches", "BRANCH", "branch")
}

// resolveWarehouse is resolveBranch for warehouses.
func resolveWarehouse(ctx context.Context, q rowQuerier, orgID, id uuid.UUID) (uuid.UUID, error) {
	return resolveOwned(ctx, q, orgID, id, "warehouses", "WAREHOUSE", "warehouse")
}

// resolveOwned is shared by resolveBranch/resolveWarehouse. table and codes are package constants,
// never user input.
func resolveOwned(ctx context.Context, q rowQuerier, orgID, id uuid.UUID, table, codePrefix, label string) (uuid.UUID, error) {
	var found uuid.UUID
	var err error
	if id != uuid.Nil {
		err = q.QueryRow(ctx, `SELECT id FROM `+table+` WHERE id = $1 AND organization_id = $2 AND is_active = TRUE`, id, orgID).Scan(&found)
		if errors.Is(err, pgx.ErrNoRows) {
			return uuid.Nil, &refError{Code: codePrefix + "_NOT_FOUND", Message: "The selected " + label + " does not exist or is not active"}
		}
	} else {
		err = q.QueryRow(ctx, `SELECT id FROM `+table+` WHERE organization_id = $1 AND is_active = TRUE ORDER BY created_at ASC, id ASC LIMIT 1`, orgID).Scan(&found)
		if errors.Is(err, pgx.ErrNoRows) {
			return uuid.Nil, &refError{Code: "NO_" + codePrefix, Message: "No active " + label + " is configured; create one first"}
		}
	}
	if err != nil {
		return uuid.Nil, err
	}
	return found, nil
}

// requireCustomer checks that the customer belongs to the organization.
func requireCustomer(ctx context.Context, q rowQuerier, orgID, id uuid.UUID) error {
	var found uuid.UUID
	err := q.QueryRow(ctx, `SELECT id FROM customers WHERE id = $1 AND organization_id = $2`, id, orgID).Scan(&found)
	if errors.Is(err, pgx.ErrNoRows) {
		return &refError{Code: "CUSTOMER_NOT_FOUND", Message: "The selected customer does not exist"}
	}
	return err
}

// resolveLineRefs validates a document line's variant and UOM against the organization. The
// variant is required (a line without a product cannot be guessed). A missing UOM defaults to the
// variant's product base UOM, which is tenant-scoped and deterministic.
func resolveLineRefs(ctx context.Context, q rowQuerier, orgID, variantID, uomID uuid.UUID) (uuid.UUID, error) {
	if variantID == uuid.Nil {
		return uuid.Nil, &refError{Code: "VARIANT_REQUIRED", Message: "Every line item needs a product variant"}
	}
	var baseUOM uuid.UUID
	err := q.QueryRow(ctx, `
		SELECT p.base_uom_id
		FROM product_variants v
		JOIN products p ON p.id = v.product_id AND p.organization_id = v.organization_id
		WHERE v.id = $1 AND v.organization_id = $2`, variantID, orgID).Scan(&baseUOM)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, &refError{Code: "VARIANT_NOT_FOUND", Message: "A line item references a product variant that does not exist"}
	}
	if err != nil {
		return uuid.Nil, err
	}
	if uomID == uuid.Nil {
		return baseUOM, nil
	}
	var found uuid.UUID
	err = q.QueryRow(ctx, `SELECT id FROM uoms WHERE id = $1 AND organization_id = $2`, uomID, orgID).Scan(&found)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, &refError{Code: "UOM_NOT_FOUND", Message: "A line item references a unit of measure that does not exist"}
	}
	if err != nil {
		return uuid.Nil, err
	}
	return found, nil
}
