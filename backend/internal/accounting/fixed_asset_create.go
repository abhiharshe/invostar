package accounting

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/invostar/invostar/pkg/response"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/shopspring/decimal"
)

// CreateFixedAssetRequest registers a new fixed asset.
//
// AssetAccountID is the balance-sheet account that carries the asset's cost. When
// FundingAccountID (cash, bank or payable) is supplied the acquisition is posted in the same
// transaction as Dr AssetAccount / Cr FundingAccount for the purchase cost. When it is omitted
// the asset is only registered (opening balance / already capitalised elsewhere) and NO journal
// entry is posted. Depreciation accounts default to the standard chart (6050 / 1590).
type CreateFixedAssetRequest struct {
	AssetCode        string          `json:"asset_code"`
	Name             string          `json:"name"`
	Category         string          `json:"category"`
	PurchaseDate     string          `json:"purchase_date"` // YYYY-MM-DD
	PurchaseCost     decimal.Decimal `json:"purchase_cost"`
	SalvageValue     decimal.Decimal `json:"salvage_value"`
	UsefulLifeMonths int             `json:"useful_life_months"`
	AssetAccountID   uuid.UUID       `json:"asset_account_id"`
	FundingAccountID *uuid.UUID      `json:"funding_account_id,omitempty"`
}

// CreateFixedAsset registers a fixed asset (and optionally posts its acquisition journal).
func (h *Handler) CreateFixedAsset(w http.ResponseWriter, r *http.Request) {
	var req CreateFixedAssetRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_JSON", "Malformed request body")
		return
	}
	req.AssetCode = strings.TrimSpace(req.AssetCode)
	req.Name = strings.TrimSpace(req.Name)
	req.Category = strings.TrimSpace(req.Category)
	if req.AssetCode == "" || req.Name == "" || req.Category == "" {
		response.Error(w, http.StatusBadRequest, "VALIDATION", "Asset code, name and category are required")
		return
	}
	purchaseDate, err := time.Parse("2006-01-02", req.PurchaseDate)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "VALIDATION", "purchase_date must be YYYY-MM-DD")
		return
	}
	req.PurchaseCost = req.PurchaseCost.Round(2)
	req.SalvageValue = req.SalvageValue.Round(2)
	if !req.PurchaseCost.IsPositive() {
		response.Error(w, http.StatusBadRequest, "VALIDATION", "Purchase cost must be positive")
		return
	}
	if req.SalvageValue.IsNegative() || req.SalvageValue.GreaterThan(req.PurchaseCost) {
		response.Error(w, http.StatusBadRequest, "VALIDATION", "Salvage value must be between 0 and the purchase cost")
		return
	}
	if req.UsefulLifeMonths <= 0 {
		response.Error(w, http.StatusBadRequest, "VALIDATION", "Useful life must be at least 1 month")
		return
	}

	if h.db == nil {
		fa := &FixedAsset{
			ID: uuid.New(), OrganizationID: getOrganizationID(r), AssetCode: req.AssetCode, Name: req.Name,
			Category: req.Category, PurchaseDate: purchaseDate, PurchaseCost: req.PurchaseCost,
			SalvageValue: req.SalvageValue, UsefulLifeMonths: req.UsefulLifeMonths,
			AccumulatedDepr: decimal.Zero, CurrentBookValue: req.PurchaseCost, Status: "active",
		}
		h.mockMu.Lock()
		h.mockAssets[fa.ID.String()] = fa
		h.mockMu.Unlock()
		response.JSON(w, http.StatusCreated, map[string]any{"asset": fa, "acquisition_posted": false})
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

	// Both accounts must be this organization's, active, and the cost account an asset account.
	var acctType string
	err = tx.QueryRow(ctx, `SELECT account_type FROM accounts WHERE id = $1 AND organization_id = $2`, req.AssetAccountID, orgID).Scan(&acctType)
	if err != nil || acctType != string(TypeAsset) {
		response.Error(w, http.StatusUnprocessableEntity, "ASSET_ACCOUNT_INVALID", "Asset account must be one of your asset accounts")
		return
	}
	if req.FundingAccountID != nil {
		var n int
		if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM accounts WHERE id = $1 AND organization_id = $2`, *req.FundingAccountID, orgID).Scan(&n); err != nil || n == 0 || *req.FundingAccountID == req.AssetAccountID {
			response.Error(w, http.StatusUnprocessableEntity, "FUNDING_ACCOUNT_INVALID", "Funding account not found")
			return
		}
	}
	deprExpID, err := h.service.GetAccountID(ctx, tx, orgID, AcctDepreciationExpense)
	if err != nil {
		response.Error(w, http.StatusUnprocessableEntity, "ACCOUNT_NOT_FOUND", "Depreciation expense account is missing from the chart of accounts")
		return
	}
	accumID, err := h.service.GetAccountID(ctx, tx, orgID, AcctAccumDepreciation)
	if err != nil {
		response.Error(w, http.StatusUnprocessableEntity, "ACCOUNT_NOT_FOUND", "Accumulated depreciation account is missing from the chart of accounts")
		return
	}

	assetID := uuid.New()
	_, err = tx.Exec(ctx, `
		INSERT INTO fixed_assets (id, organization_id, asset_code, name, category, purchase_date, purchase_cost,
		       salvage_value, useful_life_months, asset_account_id, depreciation_expense_account_id,
		       accumulated_depreciation_account_id, current_book_value, status)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$7,'active')
	`, assetID, orgID, req.AssetCode, req.Name, req.Category, purchaseDate, req.PurchaseCost,
		req.SalvageValue, req.UsefulLifeMonths, req.AssetAccountID, deprExpID, accumID)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			response.Error(w, http.StatusConflict, "DUPLICATE_ASSET_CODE", "An asset with this code already exists")
			return
		}
		slog.Error("create fixed asset", slog.String("error", err.Error()))
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to create fixed asset")
		return
	}

	var entry *JournalEntry
	if req.FundingAccountID != nil {
		lines := []JournalLine{
			{AccountID: req.AssetAccountID, Debit: req.PurchaseCost, Credit: decimal.Zero},
			{AccountID: *req.FundingAccountID, Debit: decimal.Zero, Credit: req.PurchaseCost},
		}
		narration := "Acquisition of fixed asset " + req.Name + " (" + req.AssetCode + ")"
		entry, err = h.service.PostJournalEntryAtTx(ctx, tx, orgID, "asset_acquisition", assetID, narration, nil, lines, purchaseDate, postOptionsFor(r))
		if err != nil {
			if errors.Is(err, ErrPeriodClosed) {
				response.Error(w, http.StatusConflict, "PERIOD_CLOSED", err.Error())
				return
			}
			response.Error(w, http.StatusBadRequest, "POST_FAILED", err.Error())
			return
		}
	}

	if err := tx.Commit(ctx); err != nil {
		response.Error(w, http.StatusInternalServerError, "COMMIT_ERROR", "Failed to commit fixed asset")
		return
	}

	asset := FixedAsset{
		ID: assetID, OrganizationID: orgID, AssetCode: req.AssetCode, Name: req.Name, Category: req.Category,
		PurchaseDate: purchaseDate, PurchaseCost: req.PurchaseCost, SalvageValue: req.SalvageValue,
		UsefulLifeMonths: req.UsefulLifeMonths, AccumulatedDepr: decimal.Zero,
		CurrentBookValue: req.PurchaseCost, Status: "active",
	}
	response.JSON(w, http.StatusCreated, map[string]any{"asset": asset, "entry": entry, "acquisition_posted": entry != nil})
}
