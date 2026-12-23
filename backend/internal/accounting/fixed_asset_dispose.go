package accounting

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/invostar/invostar/pkg/response"
	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"
)

// DisposeFixedAssetRequest describes the sale, retirement, or write-off of a fixed asset.
type DisposeFixedAssetRequest struct {
	DisposalDate      string          `json:"disposal_date"` // YYYY-MM-DD (defaults to today UTC)
	ProceedsAmount    decimal.Decimal `json:"proceeds_amount"`
	ProceedsAccountID *uuid.UUID      `json:"proceeds_account_id,omitempty"`
	Notes             string          `json:"notes,omitempty"`
}

// DisposeFixedAsset retires or sells an active fixed asset and posts the balanced disposal journal:
//   Dr Cash/Bank/Proceeds account  (proceeds_amount, if > 0)
//   Dr Accumulated Depreciation    (accumulated_depr, if > 0)
//   Dr Loss on Asset Disposal 6060 (if proceeds < net book value)
//   Cr Fixed Asset Cost account    (purchase_cost)
//   Cr Gain on Asset Disposal 4070 (if proceeds > net book value)
func (h *Handler) DisposeFixedAsset(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	assetID, err := uuid.Parse(idStr)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_ID", "Invalid asset ID")
		return
	}

	var req DisposeFixedAssetRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_JSON", "Malformed request body")
		return
	}
	req.ProceedsAmount = req.ProceedsAmount.Round(2)
	if req.ProceedsAmount.IsNegative() {
		response.Error(w, http.StatusBadRequest, "VALIDATION", "Proceeds amount cannot be negative")
		return
	}
	disposalDate := time.Now().UTC().Truncate(24 * time.Hour)
	if d := strings.TrimSpace(req.DisposalDate); d != "" {
		parsed, err := time.Parse("2006-01-02", d)
		if err != nil {
			response.Error(w, http.StatusBadRequest, "VALIDATION", "disposal_date must be YYYY-MM-DD")
			return
		}
		disposalDate = parsed
	}

	if h.db == nil {
		response.Error(w, http.StatusNotImplemented, "NOT_AVAILABLE", "Asset disposal requires a database")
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

	var (
		assetCode        string
		name             string
		purchaseCost     decimal.Decimal
		currentBookValue decimal.Decimal
		status           string
		assetAccID       uuid.UUID
		accumDeprAccID   uuid.UUID
	)
	err = tx.QueryRow(ctx, `
		SELECT asset_code, name, purchase_cost, current_book_value, status,
		       asset_account_id, accumulated_depreciation_account_id
		FROM fixed_assets
		WHERE id = $1 AND organization_id = $2
		FOR UPDATE
	`, assetID, orgID).Scan(
		&assetCode, &name, &purchaseCost, &currentBookValue, &status,
		&assetAccID, &accumDeprAccID,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "Fixed asset not found")
		return
	}
	if err != nil {
		slog.Error("loading fixed asset for disposal", "error", err, "asset_id", assetID)
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to load fixed asset")
		return
	}
	if status != "active" {
		response.Error(w, http.StatusConflict, "ASSET_ALREADY_DISPOSED", "Only active fixed assets can be disposed")
		return
	}

	purchaseCost = purchaseCost.Round(2)
	currentBookValue = currentBookValue.Round(2)
	accumDepr := purchaseCost.Sub(currentBookValue).Round(2)
	if accumDepr.IsNegative() {
		accumDepr = decimal.Zero
		currentBookValue = purchaseCost
	}

	lines := make([]JournalLine, 0, 4)

	if req.ProceedsAmount.IsPositive() {
		var proceedsAccID uuid.UUID
		if req.ProceedsAccountID != nil && *req.ProceedsAccountID != uuid.Nil {
			var exists bool
			if err := tx.QueryRow(ctx, `
				SELECT EXISTS(SELECT 1 FROM accounts WHERE id = $1 AND organization_id = $2)
			`, *req.ProceedsAccountID, orgID).Scan(&exists); err != nil || !exists {
				response.Error(w, http.StatusUnprocessableEntity, "PROCEEDS_ACCOUNT_INVALID", "Proceeds account not found in organization")
				return
			}
			proceedsAccID = *req.ProceedsAccountID
		} else {
			proceedsAccID, err = h.service.GetAccountID(ctx, tx, orgID, AcctCash)
			if err != nil {
				response.Error(w, http.StatusUnprocessableEntity, "ACCOUNT_NOT_FOUND", "Cash account is missing from the chart of accounts")
				return
			}
		}
		lines = append(lines, JournalLine{AccountID: proceedsAccID, Debit: req.ProceedsAmount, Credit: decimal.Zero})
	}

	if accumDepr.IsPositive() {
		lines = append(lines, JournalLine{AccountID: accumDeprAccID, Debit: accumDepr, Credit: decimal.Zero})
	}

	gainLoss := req.ProceedsAmount.Sub(currentBookValue).Round(2)
	if gainLoss.IsPositive() {
		gainAccID, err := h.service.GetAccountID(ctx, tx, orgID, AcctGainOnAssetDisposal)
		if err != nil {
			response.Error(w, http.StatusUnprocessableEntity, "ACCOUNT_NOT_FOUND", "Gain on asset disposal account (4070) is missing from the chart of accounts")
			return
		}
		lines = append(lines, JournalLine{AccountID: gainAccID, Debit: decimal.Zero, Credit: gainLoss})
	} else if gainLoss.IsNegative() {
		lossAccID, err := h.service.GetAccountID(ctx, tx, orgID, AcctLossOnAssetDisposal)
		if err != nil {
			response.Error(w, http.StatusUnprocessableEntity, "ACCOUNT_NOT_FOUND", "Loss on asset disposal account (6060) is missing from the chart of accounts")
			return
		}
		lines = append(lines, JournalLine{AccountID: lossAccID, Debit: gainLoss.Abs(), Credit: decimal.Zero})
	}

	if purchaseCost.IsPositive() {
		lines = append(lines, JournalLine{AccountID: assetAccID, Debit: decimal.Zero, Credit: purchaseCost})
	}

	narration := "Disposal of fixed asset " + name + " (" + assetCode + ")"
	if n := strings.TrimSpace(req.Notes); n != "" {
		narration += " - " + n
	}

	entry, err := h.service.PostJournalEntryAtTx(ctx, tx, orgID, "asset_disposal", assetID, narration, nil, lines, disposalDate, postOptionsFor(r))
	if err != nil {
		if errors.Is(err, ErrPeriodClosed) {
			response.Error(w, http.StatusConflict, "PERIOD_CLOSED", err.Error())
			return
		}
		response.Error(w, http.StatusBadRequest, "POST_FAILED", err.Error())
		return
	}

	if _, err := tx.Exec(ctx, `
		UPDATE fixed_assets
		SET status = 'disposed', current_book_value = 0, updated_at = NOW()
		WHERE id = $1 AND organization_id = $2
	`, assetID, orgID); err != nil {
		slog.Error("updating disposed fixed asset", "error", err, "asset_id", assetID)
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to update fixed asset status")
		return
	}

	if err := tx.Commit(ctx); err != nil {
		response.Error(w, http.StatusInternalServerError, "COMMIT_ERROR", "Failed to commit fixed asset disposal")
		return
	}

	response.JSON(w, http.StatusOK, map[string]any{
		"asset_id":        assetID,
		"status":          "disposed",
		"proceeds_amount": req.ProceedsAmount,
		"net_book_value":  currentBookValue,
		"gain_loss":       gainLoss,
		"entry":           entry,
	})
}
