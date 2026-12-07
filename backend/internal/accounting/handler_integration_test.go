package accounting_test

// This file is an external test package (accounting_test) because the shared testdb helper
// imports accounting for its chart of accounts; an in-package test would create an import cycle.

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/invostar/invostar/internal/accounting"
	"github.com/invostar/invostar/internal/testdb"
	"github.com/invostar/invostar/pkg/authctx"
	"github.com/shopspring/decimal"
)

func TestAccountingPostgresIntegration(t *testing.T) {
	pool := testdb.NewPool(t)
	org := testdb.NewOrg(t, pool)
	ctx := context.Background()

	acc1010 := org.AccountID(t, accounting.AcctCash)
	acc4010 := org.AccountID(t, accounting.AcctPOSRevenue)
	acc1510 := org.AccountID(t, accounting.AcctInventory)
	acc1590 := org.AccountID(t, accounting.AcctAccumDepreciation)
	acc6050 := org.AccountID(t, accounting.AcctDepreciationExpense)

	router := accounting.NewHandler(pool).Routes()
	withOrg := func(r *http.Request) *http.Request {
		return r.WithContext(authctx.WithIdentity(r.Context(), func() authctx.Identity { id := org.Identity(); id.IsSuperadmin = true; return id }()))
	}

	// 1. Post a balanced journal entry directly to PostgreSQL
	postReq := accounting.PostJournalEntryRequest{
		EntryDate:     time.Now().UTC(),
		ReferenceType: "manual",
		Narration:     "Postgres Integration Capital Injection",
		Lines: []accounting.PostJournalLineRequest{
			{AccountID: acc1010, AccountNumber: "1010", AccountName: "Cash", Debit: decimal.NewFromFloat(500.00), Credit: decimal.Zero},
			{AccountID: acc4010, AccountNumber: "4010", AccountName: "Sales", Debit: decimal.Zero, Credit: decimal.NewFromFloat(500.00)},
		},
	}
	pBody, _ := json.Marshal(postReq)
	rrPost := httptest.NewRecorder()
	router.ServeHTTP(rrPost, withOrg(httptest.NewRequest(http.MethodPost, "/journal-entries", bytes.NewReader(pBody))))
	if rrPost.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created from PostJournalEntry, got %d: %s", rrPost.Code, rrPost.Body.String())
	}

	var postRes map[string]interface{}
	_ = json.Unmarshal(rrPost.Body.Bytes(), &postRes)
	entryID := postRes["data"].(map[string]interface{})["id"].(string)

	// 2. Fetch Journal Entries from PostgreSQL
	rrList := httptest.NewRecorder()
	router.ServeHTTP(rrList, withOrg(httptest.NewRequest(http.MethodGet, "/journal-entries", nil)))
	if rrList.Code != http.StatusOK {
		t.Fatalf("expected 200 OK from ListJournalEntries, got %d", rrList.Code)
	}

	// 3. Reverse the Journal Entry in PostgreSQL
	revBody, _ := json.Marshal(accounting.ReverseEntryRequest{Reason: "Integration test reversal"})
	rrRev := httptest.NewRecorder()
	router.ServeHTTP(rrRev, withOrg(httptest.NewRequest(http.MethodPost, "/journal-entries/"+entryID+"/reverse", bytes.NewReader(revBody))))
	if rrRev.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created from ReverseJournalEntry, got %d: %s", rrRev.Code, rrRev.Body.String())
	}

	// 4. Verify Trial Balance in PostgreSQL
	rrTB := httptest.NewRecorder()
	router.ServeHTTP(rrTB, withOrg(httptest.NewRequest(http.MethodGet, "/trial-balance", nil)))
	if rrTB.Code != http.StatusOK {
		t.Fatalf("expected 200 OK from GetTrialBalance, got %d", rrTB.Code)
	}
	var tbRes map[string]interface{}
	_ = json.Unmarshal(rrTB.Body.Bytes(), &tbRes)
	tbData := tbRes["data"].(map[string]interface{})
	if tbData["is_balanced"] != true {
		t.Errorf("expected trial balance to be balanced, got %v", tbData["is_balanced"])
	}

	// 5. Create a Fixed Asset in PostgreSQL and test DepreciateFixedAsset
	testAssetID := uuid.New()
	if _, err := pool.Exec(ctx, `
		INSERT INTO fixed_assets (
			id, organization_id, asset_code, name, category, purchase_date,
			purchase_cost, salvage_value, useful_life_months, current_book_value,
			status, asset_account_id, depreciation_expense_account_id, accumulated_depreciation_account_id
		) VALUES (
			$1, $2, 'AST-INT-001', 'Test POS Register Machine', 'pos_hardware', CURRENT_DATE,
			1200.00, 0.00, 12, 1200.00,
			'active', $3, $4, $5
		)
	`, testAssetID, org.ID, acc1510, acc6050, acc1590); err != nil {
		t.Fatalf("inserting fixed asset: %v", err)
	}

	rrDepr := httptest.NewRecorder()
	router.ServeHTTP(rrDepr, withOrg(httptest.NewRequest(http.MethodPost, "/fixed-assets/"+testAssetID.String()+"/depreciate", nil)))
	if rrDepr.Code != http.StatusOK {
		t.Errorf("expected 200 OK from DepreciateFixedAsset, got %d: %s", rrDepr.Code, rrDepr.Body.String())
	}
}
