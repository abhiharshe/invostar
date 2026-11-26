package accounting

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/invostar/invostar/pkg/authctx"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
)

func TestAccountingHandlerMock(t *testing.T) {
	h := NewHandler(nil)
	router := h.Routes()

	// 1. List Accounts
	reqList := httptest.NewRequest(http.MethodGet, "/accounts", nil)
	rrList := httptest.NewRecorder()
	router.ServeHTTP(rrList, reqList)
	if rrList.Code != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d", rrList.Code)
	}

	// 2. Post Unbalanced Entry (Should fail 400)
	unbalancedReq := PostJournalEntryRequest{
		Narration: "Unbalanced test",
		Lines: []PostJournalLineRequest{
			{AccountNumber: "1010", Debit: decimal.NewFromFloat(100.00), Credit: decimal.Zero},
			{AccountNumber: "4010", Debit: decimal.Zero, Credit: decimal.NewFromFloat(50.00)},
		},
	}
	body, _ := json.Marshal(unbalancedReq)
	reqUnbalanced := httptest.NewRequest(http.MethodPost, "/journal-entries", bytes.NewReader(body))
	rrUnbalanced := httptest.NewRecorder()
	router.ServeHTTP(rrUnbalanced, reqUnbalanced)
	if rrUnbalanced.Code != http.StatusBadRequest {
		t.Errorf("expected 400 Bad Request on unbalanced entry, got %d", rrUnbalanced.Code)
	}

	// 3. Post Balanced Entry (Should succeed 201)
	balancedReq := PostJournalEntryRequest{
		Narration: "Balanced test",
		Lines: []PostJournalLineRequest{
			{AccountNumber: "1010", Debit: decimal.NewFromFloat(100.00), Credit: decimal.Zero},
			{AccountNumber: "4010", Debit: decimal.Zero, Credit: decimal.NewFromFloat(100.00)},
		},
	}
	bBody, _ := json.Marshal(balancedReq)
	reqBalanced := httptest.NewRequest(http.MethodPost, "/journal-entries", bytes.NewReader(bBody))
	rrBalanced := httptest.NewRecorder()
	router.ServeHTTP(rrBalanced, reqBalanced)
	if rrBalanced.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created on balanced entry, got %d: %s", rrBalanced.Code, rrBalanced.Body.String())
	}
}

func TestAccountingPostgresIntegration(t *testing.T) {
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		dbURL = "postgres://ninethree:@localhost:5432/db_invostar?sslmode=disable"
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		t.Skipf("skipping Postgres integration test: pool error: %v", err)
	}
	defer pool.Close()

	if err := pool.Ping(ctx); err != nil {
		t.Skipf("skipping Postgres integration test: ping failed: %v", err)
	}

	var orgID, acc1010, acc4010, acc1510, acc1590, acc6050 uuid.UUID
	err = pool.QueryRow(ctx, "SELECT id FROM organizations LIMIT 1").Scan(&orgID)
	if err != nil {
		t.Skipf("skipping Postgres integration test: no organizations found: %v", err)
	}

	_ = pool.QueryRow(ctx, "SELECT id FROM accounts WHERE organization_id = $1 AND account_number = '1010'", orgID).Scan(&acc1010)
	_ = pool.QueryRow(ctx, "SELECT id FROM accounts WHERE organization_id = $1 AND account_number = '4010'", orgID).Scan(&acc4010)
	_ = pool.QueryRow(ctx, "SELECT id FROM accounts WHERE organization_id = $1 AND account_number = '1300'", orgID).Scan(&acc1510)
	_ = pool.QueryRow(ctx, "SELECT id FROM accounts WHERE organization_id = $1 AND account_number = '2010'", orgID).Scan(&acc1590)
	_ = pool.QueryRow(ctx, "SELECT id FROM accounts WHERE organization_id = $1 AND account_number = '6010'", orgID).Scan(&acc6050)

	if acc1010 == uuid.Nil || acc4010 == uuid.Nil {
		t.Skip("skipping Postgres integration test: accounts 1010 and 4010 not found")
	}

	h := NewHandler(pool)
	router := h.Routes()

	testAuth := authctx.Identity{
		OrganizationID: orgID,
		UserID:         uuid.New(),
	}

	// 1. Post a balanced journal entry directly to PostgreSQL
	postReq := PostJournalEntryRequest{
		EntryDate:     time.Now().UTC(),
		ReferenceType: "manual",
		Narration:     "Postgres Integration Capital Injection",
		Lines: []PostJournalLineRequest{
			{AccountID: acc1010, AccountNumber: "1010", AccountName: "Cash", Debit: decimal.NewFromFloat(500.00), Credit: decimal.Zero},
			{AccountID: acc4010, AccountNumber: "4010", AccountName: "Sales", Debit: decimal.Zero, Credit: decimal.NewFromFloat(500.00)},
		},
	}
	pBody, _ := json.Marshal(postReq)
	reqPost := httptest.NewRequest(http.MethodPost, "/journal-entries", bytes.NewReader(pBody))
	reqPost = reqPost.WithContext(authctx.WithIdentity(reqPost.Context(), testAuth))
	rrPost := httptest.NewRecorder()
	router.ServeHTTP(rrPost, reqPost)

	if rrPost.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created from PostJournalEntry, got %d: %s", rrPost.Code, rrPost.Body.String())
	}

	var postRes map[string]interface{}
	_ = json.Unmarshal(rrPost.Body.Bytes(), &postRes)
	createdEntry := postRes["data"].(map[string]interface{})
	entryID := createdEntry["id"].(string)

	defer func() {
		// Cleanup created test records
		_, _ = pool.Exec(context.Background(), "DELETE FROM journal_lines WHERE journal_entry_id IN (SELECT id FROM journal_entries WHERE reference_id = $1)", uuid.MustParse(entryID))
		_, _ = pool.Exec(context.Background(), "DELETE FROM journal_entries WHERE reference_id = $1", uuid.MustParse(entryID))
		_, _ = pool.Exec(context.Background(), "DELETE FROM journal_lines WHERE journal_entry_id = $1", entryID)
		_, _ = pool.Exec(context.Background(), "DELETE FROM journal_entries WHERE id = $1", entryID)
	}()

	// 2. Fetch Journal Entries from PostgreSQL
	reqList := httptest.NewRequest(http.MethodGet, "/journal-entries", nil)
	reqList = reqList.WithContext(authctx.WithIdentity(reqList.Context(), testAuth))
	rrList := httptest.NewRecorder()
	router.ServeHTTP(rrList, reqList)
	if rrList.Code != http.StatusOK {
		t.Fatalf("expected 200 OK from ListJournalEntries, got %d", rrList.Code)
	}

	// 3. Reverse the Journal Entry in PostgreSQL
	revReq := ReverseEntryRequest{Reason: "Integration test reversal"}
	revBody, _ := json.Marshal(revReq)
	reqRev := httptest.NewRequest(http.MethodPost, "/journal-entries/"+entryID+"/reverse", bytes.NewReader(revBody))
	reqRev = reqRev.WithContext(authctx.WithIdentity(reqRev.Context(), testAuth))
	rrRev := httptest.NewRecorder()
	router.ServeHTTP(rrRev, reqRev)

	if rrRev.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created from ReverseJournalEntry, got %d: %s", rrRev.Code, rrRev.Body.String())
	}

	// 4. Verify Trial Balance in PostgreSQL
	reqTB := httptest.NewRequest(http.MethodGet, "/trial-balance", nil)
	reqTB = reqTB.WithContext(authctx.WithIdentity(reqTB.Context(), testAuth))
	rrTB := httptest.NewRecorder()
	router.ServeHTTP(rrTB, reqTB)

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
	_, err = pool.Exec(ctx, `
		INSERT INTO fixed_assets (
			id, organization_id, asset_code, name, category, purchase_date,
			purchase_cost, salvage_value, useful_life_months, current_book_value,
			status, asset_account_id, depreciation_expense_account_id, accumulated_depreciation_account_id
		) VALUES (
			$1, $2, 'AST-INT-001', 'Test POS Register Machine', 'pos_hardware', CURRENT_DATE,
			1200.00, 0.00, 12, 1200.00,
			'active', $3, $4, $5
		)
	`, testAssetID, orgID, acc1510, acc6050, acc1590)
	if err == nil {
		defer func() {
			_, _ = pool.Exec(context.Background(), "DELETE FROM journal_lines WHERE journal_entry_id IN (SELECT id FROM journal_entries WHERE reference_id = $1)", testAssetID)
			_, _ = pool.Exec(context.Background(), "DELETE FROM journal_entries WHERE reference_id = $1", testAssetID)
			_, _ = pool.Exec(context.Background(), "DELETE FROM fixed_assets WHERE id = $1", testAssetID)
		}()

		reqDepr := httptest.NewRequest(http.MethodPost, "/fixed-assets/"+testAssetID.String()+"/depreciate", nil)
		reqDepr = reqDepr.WithContext(authctx.WithIdentity(reqDepr.Context(), testAuth))
		rrDepr := httptest.NewRecorder()
		router.ServeHTTP(rrDepr, reqDepr)

		if rrDepr.Code != http.StatusOK {
			t.Errorf("expected 200 OK from DepreciateFixedAsset, got %d: %s", rrDepr.Code, rrDepr.Body.String())
		}
	}
}
