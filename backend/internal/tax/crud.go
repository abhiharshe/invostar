package tax

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/invostar/invostar/pkg/response"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/shopspring/decimal"
)

var maxTaxRate = decimal.NewFromInt(100)

func pgCode(err error, code string) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == code
}

// pgFKViolation matches foreign_key_violation (23503) and restrict_violation (23001, raised by
// ON DELETE RESTRICT).
func pgFKViolation(err error) bool { return pgCode(err, "23503") || pgCode(err, "23001") }

func idParam(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_ID", "Invalid id")
		return uuid.Nil, false
	}
	return id, true
}

// UpdateRate edits a tax rate of the caller's organization.
func (h *Handler) UpdateRate(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	var in TaxRate
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_JSON", "Malformed request body")
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		response.Error(w, http.StatusBadRequest, "VALIDATION", "Name is required")
		return
	}
	if in.Rate.IsNegative() || in.Rate.GreaterThan(maxTaxRate) {
		response.Error(w, http.StatusBadRequest, "VALIDATION", "Rate must be between 0 and 100")
		return
	}

	if h.db == nil {
		h.mockMu.Lock()
		defer h.mockMu.Unlock()
		for code, cur := range h.mockRates {
			if cur.ID == id {
				cur.Name, cur.Rate, cur.IsCompound, cur.CompoundPriority = in.Name, in.Rate, in.IsCompound, in.CompoundPriority
				h.mockRates[code] = cur
				response.JSON(w, http.StatusOK, cur)
				return
			}
		}
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "Tax rate not found")
		return
	}

	orgID := getOrganizationID(r)
	ctx := r.Context()
	// Foreign references must belong to the same organization.
	if in.TaxCategoryID != uuid.Nil {
		var n int
		if err := h.db.QueryRow(ctx, `SELECT COUNT(*) FROM tax_categories WHERE id=$1 AND organization_id=$2`, in.TaxCategoryID, orgID).Scan(&n); err != nil || n == 0 {
			response.Error(w, http.StatusUnprocessableEntity, "CATEGORY_NOT_FOUND", "Tax category not found")
			return
		}
	}
	if in.LedgerAccountID != nil {
		var n int
		if err := h.db.QueryRow(ctx, `SELECT COUNT(*) FROM accounts WHERE id=$1 AND organization_id=$2`, *in.LedgerAccountID, orgID).Scan(&n); err != nil || n == 0 {
			response.Error(w, http.StatusUnprocessableEntity, "ACCOUNT_NOT_FOUND", "Ledger account not found")
			return
		}
	}

	var out TaxRate
	err := h.db.QueryRow(ctx, `
		UPDATE tax_rates
		SET name = $3, rate = $4, is_compound = $5, compound_priority = $6,
		    tax_category_id = COALESCE($7, tax_category_id), ledger_account_id = $8
		WHERE id = $1 AND organization_id = $2
		RETURNING id, organization_id, tax_category_id, name, code, rate, is_compound, compound_priority, ledger_account_id
	`, id, orgID, in.Name, in.Rate, in.IsCompound, in.CompoundPriority, nilIfZero(in.TaxCategoryID), in.LedgerAccountID).Scan(
		&out.ID, &out.OrganizationID, &out.TaxCategoryID, &out.Name, &out.Code, &out.Rate,
		&out.IsCompound, &out.CompoundPriority, &out.LedgerAccountID)
	if errors.Is(err, pgx.ErrNoRows) {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "Tax rate not found")
		return
	}
	if err != nil {
		slog.Error("update tax rate", slog.String("error", err.Error()))
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to update tax rate")
		return
	}
	response.JSON(w, http.StatusOK, out)
}

func nilIfZero(id uuid.UUID) *uuid.UUID {
	if id == uuid.Nil {
		return nil
	}
	return &id
}

// DeleteRate removes a tax rate that no tax group uses (409 otherwise).
func (h *Handler) DeleteRate(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	if h.db == nil {
		h.mockMu.Lock()
		defer h.mockMu.Unlock()
		for _, g := range h.mockGroups {
			for _, it := range g.Rates {
				if it.TaxRateID == id {
					response.Error(w, http.StatusConflict, "TAX_RATE_IN_USE", "This rate belongs to a tax group; remove it from the group first")
					return
				}
			}
		}
		for code, cur := range h.mockRates {
			if cur.ID == id {
				delete(h.mockRates, code)
				response.JSON(w, http.StatusOK, map[string]string{"message": "Tax rate deleted"})
				return
			}
		}
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "Tax rate not found")
		return
	}

	// tax_group_items.tax_rate_id is ON DELETE RESTRICT, so Postgres refuses an in-use rate (23503).
	tag, err := h.db.Exec(r.Context(), `DELETE FROM tax_rates WHERE id = $1 AND organization_id = $2`, id, getOrganizationID(r))
	if err != nil {
		if pgFKViolation(err) {
			response.Error(w, http.StatusConflict, "TAX_RATE_IN_USE", "This rate belongs to a tax group; remove it from the group first")
			return
		}
		slog.Error("delete tax rate", slog.String("error", err.Error()))
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to delete tax rate")
		return
	}
	if tag.RowsAffected() == 0 {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "Tax rate not found")
		return
	}
	response.JSON(w, http.StatusOK, map[string]string{"message": "Tax rate deleted"})
}

// UpdateGroup edits a tax group and replaces its rate list atomically.
func (h *Handler) UpdateGroup(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	var in TaxGroup
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_JSON", "Malformed request body")
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		response.Error(w, http.StatusBadRequest, "VALIDATION", "Name is required")
		return
	}

	if h.db == nil {
		h.mockMu.Lock()
		defer h.mockMu.Unlock()
		for code, cur := range h.mockGroups {
			if cur.ID == id {
				cur.Name, cur.IsInclusiveDefault = in.Name, in.IsInclusiveDefault
				if in.Rates != nil {
					cur.Rates = in.Rates
				}
				h.mockGroups[code] = cur
				response.JSON(w, http.StatusOK, cur)
				return
			}
		}
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "Tax group not found")
		return
	}

	orgID := getOrganizationID(r)
	ctx := r.Context()
	tx, err := h.db.Begin(ctx)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "TX_ERROR", "Failed to start transaction")
		return
	}
	defer tx.Rollback(ctx)

	tag, err := tx.Exec(ctx, `
		UPDATE tax_groups SET name = $3, is_inclusive_default = $4
		WHERE id = $1 AND organization_id = $2
	`, id, orgID, in.Name, in.IsInclusiveDefault)
	if err != nil {
		slog.Error("update tax group", slog.String("error", err.Error()))
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to update tax group")
		return
	}
	if tag.RowsAffected() == 0 {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "Tax group not found")
		return
	}

	if in.Rates != nil {
		if _, err := tx.Exec(ctx, `DELETE FROM tax_group_items WHERE tax_group_id = $1`, id); err != nil {
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to update tax group rates")
			return
		}
		seen := map[uuid.UUID]bool{}
		for idx, item := range in.Rates {
			if seen[item.TaxRateID] {
				response.Error(w, http.StatusBadRequest, "VALIDATION", "A rate can appear only once in a group")
				return
			}
			seen[item.TaxRateID] = true
			seq := item.SequenceOrder
			if seq <= 0 {
				seq = idx + 1
			}
			// Insert only if the rate belongs to this organization.
			res, err := tx.Exec(ctx, `
				INSERT INTO tax_group_items (id, tax_group_id, tax_rate_id, sequence_order)
				SELECT $1, $2, tr.id, $4 FROM tax_rates tr WHERE tr.id = $3 AND tr.organization_id = $5
			`, uuid.New(), id, item.TaxRateID, seq, orgID)
			if err != nil {
				response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to link tax rate to group")
				return
			}
			if res.RowsAffected() == 0 {
				response.Error(w, http.StatusUnprocessableEntity, "RATE_NOT_FOUND", "Tax rate not found")
				return
			}
		}
	}

	if err := tx.Commit(ctx); err != nil {
		response.Error(w, http.StatusInternalServerError, "COMMIT_ERROR", "Failed to commit tax group update")
		return
	}
	response.JSON(w, http.StatusOK, map[string]string{"message": "Tax group updated"})
}

// DeleteGroup removes a tax group and its rate links. Nothing else holds a foreign key to
// tax_groups (documents store resolved amounts, not a group reference), so it is never "in use".
func (h *Handler) DeleteGroup(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	if h.db == nil {
		h.mockMu.Lock()
		defer h.mockMu.Unlock()
		for code, cur := range h.mockGroups {
			if cur.ID == id {
				delete(h.mockGroups, code)
				response.JSON(w, http.StatusOK, map[string]string{"message": "Tax group deleted"})
				return
			}
		}
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "Tax group not found")
		return
	}
	tag, err := h.db.Exec(r.Context(), `DELETE FROM tax_groups WHERE id = $1 AND organization_id = $2`, id, getOrganizationID(r))
	if err != nil {
		if pgFKViolation(err) {
			response.Error(w, http.StatusConflict, "TAX_GROUP_IN_USE", "This tax group is still referenced")
			return
		}
		slog.Error("delete tax group", slog.String("error", err.Error()))
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to delete tax group")
		return
	}
	if tag.RowsAffected() == 0 {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "Tax group not found")
		return
	}
	response.JSON(w, http.StatusOK, map[string]string{"message": "Tax group deleted"})
}
