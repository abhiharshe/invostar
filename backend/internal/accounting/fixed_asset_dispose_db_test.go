package accounting_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/invostar/invostar/internal/accounting"
	"github.com/invostar/invostar/internal/testdb"
	"github.com/invostar/invostar/pkg/authctx"
	"github.com/shopspring/decimal"
)

func TestDisposeFixedAssetPostgres(t *testing.T) {
	pool := testdb.NewPool(t)
	org := testdb.NewOrg(t, pool)
	ctx := context.Background()

	h := accounting.NewHandler(pool, authctx.StaticIdentityMiddleware(authctx.Identity{IsSuperadmin: true, OrganizationID: org.ID, UserID: uuid.New()}))
	router := h.Routes()

	var assetAccID, bankAccID, accumID, deprExpID uuid.UUID
	if err := pool.QueryRow(ctx, `SELECT id FROM accounts WHERE organization_id = $1 AND account_number = '1510'`, org.ID).Scan(&assetAccID); err != nil {
		// Fallback to any asset account if 1510 is not in standard chart.
		if err := pool.QueryRow(ctx, `SELECT id FROM accounts WHERE organization_id = $1 AND account_type = 'asset' AND account_number <> '1010' ORDER BY account_number LIMIT 1`, org.ID).Scan(&assetAccID); err != nil {
			t.Fatal(err)
		}
	}
	if err := pool.QueryRow(ctx, `SELECT id FROM accounts WHERE organization_id = $1 AND account_number = $2`, org.ID, accounting.AcctBank).Scan(&bankAccID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT id FROM accounts WHERE organization_id = $1 AND account_number = $2`, org.ID, accounting.AcctAccumDepreciation).Scan(&accumID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT id FROM accounts WHERE organization_id = $1 AND account_number = $2`, org.ID, accounting.AcctDepreciationExpense).Scan(&deprExpID); err != nil {
		t.Fatal(err)
	}

	// Seed asset with cost 1000, current book value 600 (accum depr 400).
	gainID := uuid.New()
	if _, err := pool.Exec(ctx, `
		INSERT INTO fixed_assets (id, organization_id, asset_code, name, category, purchase_date, purchase_cost,
		       salvage_value, useful_life_months, asset_account_id, depreciation_expense_account_id,
		       accumulated_depreciation_account_id, current_book_value, status)
		VALUES ($1,$2,'FA-GAIN','Delivery Van','Vehicles','2025-01-01',1000,0,60,$3,$4,$5,600,'active')
	`, gainID, org.ID, assetAccID, deprExpID, accumID); err != nil {
		t.Fatal(err)
	}

	// Dispose for 750 proceeds -> gain of 150.
	body, _ := json.Marshal(map[string]any{
		"disposal_date":       "2026-12-23",
		"proceeds_amount":     "750.00",
		"proceeds_account_id": bankAccID.String(),
		"notes":               "sold at auction",
	})
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, httptest.NewRequest(http.MethodPost, "/fixed-assets/"+gainID.String()+"/dispose", bytes.NewReader(body)))
	if rr.Code != http.StatusOK {
		t.Fatalf("dispose gain: want 200, got %d: %s", rr.Code, rr.Body.String())
	}

	// Assert journal balances and posts gain 4070 = 150.
	var totalDr, totalCr decimal.Decimal
	if err := pool.QueryRow(ctx, `
		SELECT COALESCE(SUM(jl.debit),0), COALESCE(SUM(jl.credit),0)
		FROM journal_lines jl
		JOIN journal_entries je ON je.id = jl.journal_entry_id
		WHERE je.organization_id = $1 AND je.reference_type = 'asset_disposal' AND je.reference_id = $2
	`, org.ID, gainID).Scan(&totalDr, &totalCr); err != nil {
		t.Fatal(err)
	}
	if !totalDr.Equal(decimal.NewFromInt(1150)) || !totalCr.Equal(decimal.NewFromInt(1150)) {
		t.Fatalf("expected balanced 1150/1150 journal, got Dr=%s Cr=%s", totalDr, totalCr)
	}

	var gainCredit decimal.Decimal
	if err := pool.QueryRow(ctx, `
		SELECT jl.credit
		FROM journal_lines jl
		JOIN journal_entries je ON je.id = jl.journal_entry_id
		JOIN accounts a ON a.id = jl.account_id
		WHERE je.organization_id = $1 AND je.reference_id = $2 AND a.account_number = $3
	`, org.ID, gainID, accounting.AcctGainOnAssetDisposal).Scan(&gainCredit); err != nil {
		t.Fatalf("expected gain line on 4070: %v", err)
	}
	if !gainCredit.Equal(decimal.NewFromInt(150)) {
		t.Fatalf("expected gain credit 150, got %s", gainCredit)
	}

	// Second disposal on same asset must return 409.
	rr2 := httptest.NewRecorder()
	router.ServeHTTP(rr2, httptest.NewRequest(http.MethodPost, "/fixed-assets/"+gainID.String()+"/dispose", bytes.NewReader(body)))
	if rr2.Code != http.StatusConflict {
		t.Fatalf("double dispose: want 409, got %d", rr2.Code)
	}

	// Cross-tenant disposal returns 404.
	otherOrg := testdb.NewOrg(t, pool)
	otherRouter := accounting.NewHandler(pool, authctx.StaticIdentityMiddleware(authctx.Identity{IsSuperadmin: true, OrganizationID: otherOrg.ID, UserID: uuid.New()})).Routes()
	rrOther := httptest.NewRecorder()
	otherRouter.ServeHTTP(rrOther, httptest.NewRequest(http.MethodPost, "/fixed-assets/"+gainID.String()+"/dispose", bytes.NewReader(body)))
	if rrOther.Code != http.StatusNotFound {
		t.Fatalf("cross-tenant dispose: want 404, got %d", rrOther.Code)
	}

	// Seed second asset disposed for 0 proceeds (write-off loss of 400 on 6060).
	lossID := uuid.New()
	if _, err := pool.Exec(ctx, `
		INSERT INTO fixed_assets (id, organization_id, asset_code, name, category, purchase_date, purchase_cost,
		       salvage_value, useful_life_months, asset_account_id, depreciation_expense_account_id,
		       accumulated_depreciation_account_id, current_book_value, status)
		VALUES ($1,$2,'FA-LOSS','Old Laptop','IT','2025-01-01',1000,0,36,$3,$4,$5,400,'active')
	`, lossID, org.ID, assetAccID, deprExpID, accumID); err != nil {
		t.Fatal(err)
	}
	lossBody, _ := json.Marshal(map[string]any{"disposal_date": "2026-12-23", "proceeds_amount": "0"})
	rrLoss := httptest.NewRecorder()
	router.ServeHTTP(rrLoss, httptest.NewRequest(http.MethodPost, "/fixed-assets/"+lossID.String()+"/dispose", bytes.NewReader(lossBody)))
	if rrLoss.Code != http.StatusOK {
		t.Fatalf("dispose loss: want 200, got %d: %s", rrLoss.Code, rrLoss.Body.String())
	}
	var lossDebit decimal.Decimal
	if err := pool.QueryRow(ctx, `
		SELECT jl.debit
		FROM journal_lines jl
		JOIN journal_entries je ON je.id = jl.journal_entry_id
		JOIN accounts a ON a.id = jl.account_id
		WHERE je.organization_id = $1 AND je.reference_id = $2 AND a.account_number = $3
	`, org.ID, lossID, accounting.AcctLossOnAssetDisposal).Scan(&lossDebit); err != nil {
		t.Fatalf("expected loss line on 6060: %v", err)
	}
	if !lossDebit.Equal(decimal.NewFromInt(400)) {
		t.Fatalf("expected loss debit 400, got %s", lossDebit)
	}
}
