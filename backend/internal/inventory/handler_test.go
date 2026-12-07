package inventory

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
	"github.com/invostar/invostar/internal/auth"
	"github.com/invostar/invostar/internal/testdb"
	"github.com/invostar/invostar/pkg/authctx"
	"github.com/invostar/invostar/pkg/jwt"
	"github.com/shopspring/decimal"
)

func TestGetStockMatrix(t *testing.T) {
	h := NewHandler(nil, mockAuth)
	router := h.Routes()

	req := httptest.NewRequest(http.MethodGet, "/stock-matrix", nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", rr.Code, rr.Body.String())
	}

	var res map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &res); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	data := res["data"].([]interface{})
	if len(data) < 2 {
		t.Errorf("expected at least 2 seeded stock balances, got %d", len(data))
	}
}

func TestStockAdjustmentAndOverdraftPrevention(t *testing.T) {
	h := NewHandler(nil, mockAuth)
	router := h.Routes()

	whID := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	varID := uuid.MustParse("11111111-1111-1111-1111-111111111111")

	// Case 1: Valid Adjustment (-10 units for damaged goods)
	payload := CreateAdjustmentRequest{
		WarehouseID:      whID,
		VariantID:        varID,
		QuantityAdjusted: decimal.NewFromInt(-10),
		ReasonCode:       "damaged",
		Notes:            "Water leak damage on shelf B",
	}

	body, _ := json.Marshal(payload)
	req := httptest.NewRequest(http.MethodPost, "/adjustments", bytes.NewReader(body))
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusCreated {
		t.Fatalf("expected status 201 Created, got %d: %s", rr.Code, rr.Body.String())
	}

	// Verify ledger contains the movement
	ledgerReq := httptest.NewRequest(http.MethodGet, "/ledger", nil)
	ledgerRr := httptest.NewRecorder()
	router.ServeHTTP(ledgerRr, ledgerReq)

	var ledgerRes map[string]interface{}
	_ = json.Unmarshal(ledgerRr.Body.Bytes(), &ledgerRes)
	ledgerData := ledgerRes["data"].([]interface{})
	if len(ledgerData) == 0 {
		t.Error("expected stock movement in ledger, got empty")
	}

	// Case 2: Overdraft Prevention (attempting to adjust by -500 when only 110 remains)
	overdraftPayload := CreateAdjustmentRequest{
		WarehouseID:      whID,
		VariantID:        varID,
		QuantityAdjusted: decimal.NewFromInt(-500),
		ReasonCode:       "theft",
	}

	overdraftBody, _ := json.Marshal(overdraftPayload)
	overdraftReq := httptest.NewRequest(http.MethodPost, "/adjustments", bytes.NewReader(overdraftBody))
	overdraftRr := httptest.NewRecorder()
	router.ServeHTTP(overdraftRr, overdraftReq)

	if overdraftRr.Code != http.StatusConflict {
		t.Errorf("expected 409 Conflict for overdraft adjustment, got %d", overdraftRr.Code)
	}
}

func TestStockTransferLifecycle(t *testing.T) {
	h := NewHandler(nil, mockAuth)
	router := h.Routes()

	whSource := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	whDest := uuid.MustParse("00000000-0000-0000-0000-000000000002")
	varID := uuid.MustParse("11111111-1111-1111-1111-111111111111")

	// 1. Create Draft Transfer
	createPayload := CreateTransferRequest{
		SourceWarehouseID:      whSource,
		DestinationWarehouseID: whDest,
		Notes:                  "Inter-branch replenishment",
		Items: []TransferItemDetail{
			{
				VariantID:          varID,
				SKU:                "TSHIRT-BLK-M",
				VariantName:        "Black / Medium",
				QuantityDispatched: decimal.NewFromInt(20),
				UOMCode:            "pcs",
			},
		},
	}

	body, _ := json.Marshal(createPayload)
	req := httptest.NewRequest(http.MethodPost, "/transfers", bytes.NewReader(body))
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusCreated {
		t.Fatalf("expected status 201 for transfer creation, got %d: %s", rr.Code, rr.Body.String())
	}

	var res map[string]interface{}
	_ = json.Unmarshal(rr.Body.Bytes(), &res)
	created := res["data"].(map[string]interface{})
	transferID := created["id"].(string)

	// 2. Dispatch Transfer
	dispatchReq := httptest.NewRequest(http.MethodPost, "/transfers/"+transferID+"/dispatch", nil)
	dispatchRr := httptest.NewRecorder()
	router.ServeHTTP(dispatchRr, dispatchReq)

	if dispatchRr.Code != http.StatusOK {
		t.Fatalf("expected status 200 for dispatch, got %d: %s", dispatchRr.Code, dispatchRr.Body.String())
	}

	// 3. Receive Transfer at Destination
	receiveReq := httptest.NewRequest(http.MethodPost, "/transfers/"+transferID+"/receive", nil)
	receiveRr := httptest.NewRecorder()
	router.ServeHTTP(receiveRr, receiveReq)

	if receiveRr.Code != http.StatusOK {
		t.Fatalf("expected status 200 for receive, got %d: %s", receiveRr.Code, receiveRr.Body.String())
	}

	var receiveRes map[string]interface{}
	_ = json.Unmarshal(receiveRr.Body.Bytes(), &receiveRes)
	receivedTransfer := receiveRes["data"].(map[string]interface{})
	if receivedTransfer["status"] != "received" {
		t.Errorf("expected status 'received', got %v", receivedTransfer["status"])
	}
}

func TestStockMatrixAndLedgerFilters(t *testing.T) {
	h := NewHandler(nil, mockAuth)
	router := h.Routes()

	// 1. Low-stock filter
	lowReq := httptest.NewRequest(http.MethodGet, "/stock-matrix?low_stock=true", nil)
	lowRr := httptest.NewRecorder()
	router.ServeHTTP(lowRr, lowReq)
	if lowRr.Code != http.StatusOK {
		t.Fatalf("expected 200 on low_stock filter, got %d", lowRr.Code)
	}
	var lowRes struct {
		Data []StockLevelRecord `json:"data"`
	}
	_ = json.Unmarshal(lowRr.Body.Bytes(), &lowRes)
	if len(lowRes.Data) != 1 || lowRes.Data[0].SKU != "TSHIRT-BLK-M" {
		t.Errorf("expected 1 low-stock item (TSHIRT-BLK-M), got %+v", lowRes.Data)
	}

	// 2. Branch filter
	branchID := "b2000000-0000-0000-0000-000000000002"
	brReq := httptest.NewRequest(http.MethodGet, "/stock-matrix?branch_id="+branchID, nil)
	brRr := httptest.NewRecorder()
	router.ServeHTTP(brRr, brReq)
	var brRes struct {
		Data []StockLevelRecord `json:"data"`
	}
	_ = json.Unmarshal(brRr.Body.Bytes(), &brRes)
	if len(brRes.Data) != 1 || brRes.Data[0].WarehouseName != "Downtown Store Warehouse" {
		t.Errorf("expected Downtown Store Warehouse stock for branch filter, got %+v", brRes.Data)
	}

	// 3. Create adjustment and filter ledger
	whID := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	varID := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	adjBody, _ := json.Marshal(CreateAdjustmentRequest{
		WarehouseID:      whID,
		VariantID:        varID,
		QuantityAdjusted: decimal.NewFromInt(5),
		ReasonCode:       "count_variance",
	})
	adjReq := httptest.NewRequest(http.MethodPost, "/adjustments", bytes.NewReader(adjBody))
	adjRr := httptest.NewRecorder()
	router.ServeHTTP(adjRr, adjReq)
	if adjRr.Code != http.StatusCreated {
		t.Fatalf("expected 201 on adjustment, got %d", adjRr.Code)
	}

	ledReq := httptest.NewRequest(http.MethodGet, "/ledger?reference_type=adjustment&warehouse_id="+whID.String(), nil)
	ledRr := httptest.NewRecorder()
	router.ServeHTTP(ledRr, ledReq)
	if ledRr.Code != http.StatusOK {
		t.Fatalf("expected 200 on ledger filter, got %d", ledRr.Code)
	}
	var ledRes struct {
		Data []StockLedgerRecord `json:"data"`
	}
	_ = json.Unmarshal(ledRr.Body.Bytes(), &ledRes)
	if len(ledRes.Data) != 1 || !ledRes.Data[0].QuantityChange.Equal(decimal.NewFromInt(5)) {
		t.Errorf("expected 1 adjustment ledger entry of +5, got %+v", ledRes.Data)
	}
}

func TestStockTransferPartialReceiveDiscrepancy(t *testing.T) {
	h := NewHandler(nil, mockAuth)
	router := h.Routes()

	whSource := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	whDest := uuid.MustParse("00000000-0000-0000-0000-000000000002")
	varID := uuid.MustParse("11111111-1111-1111-1111-111111111111")

	createBody, _ := json.Marshal(CreateTransferRequest{
		SourceWarehouseID:      whSource,
		DestinationWarehouseID: whDest,
		Items: []TransferItemDetail{{
			VariantID:          varID,
			SKU:                "TSHIRT-BLK-M",
			VariantName:        "Black / Medium",
			QuantityDispatched: decimal.NewFromInt(10),
			UOMCode:            "pcs",
		}},
	})
	createReq := httptest.NewRequest(http.MethodPost, "/transfers", bytes.NewReader(createBody))
	createRr := httptest.NewRecorder()
	router.ServeHTTP(createRr, createReq)
	if createRr.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d", createRr.Code)
	}
	var createRes struct {
		Data StockTransferRecord `json:"data"`
	}
	_ = json.Unmarshal(createRr.Body.Bytes(), &createRes)
	tid := createRes.Data.ID.String()

	// Dispatch
	dispReq := httptest.NewRequest(http.MethodPost, "/transfers/"+tid+"/dispatch", nil)
	dispRr := httptest.NewRecorder()
	router.ServeHTTP(dispRr, dispReq)
	if dispRr.Code != http.StatusOK {
		t.Fatalf("expected 200 on dispatch, got %d", dispRr.Code)
	}

	// Receive partial 7 instead of 10
	recBody, _ := json.Marshal(ReceiveTransferRequest{
		Notes: "3 units damaged on truck",
		Items: []ReceiveTransferItemInput{{
			VariantID:        varID,
			QuantityReceived: decimal.NewFromInt(7),
		}},
	})
	recReq := httptest.NewRequest(http.MethodPost, "/transfers/"+tid+"/receive", bytes.NewReader(recBody))
	recRr := httptest.NewRecorder()
	router.ServeHTTP(recRr, recReq)
	if recRr.Code != http.StatusOK {
		t.Fatalf("expected 200 on partial receive, got %d: %s", recRr.Code, recRr.Body.String())
	}
	var recRes struct {
		Data StockTransferRecord `json:"data"`
	}
	_ = json.Unmarshal(recRr.Body.Bytes(), &recRes)
	if recRes.Data.Status != "discrepancy" {
		t.Errorf("expected discrepancy status, got %s", recRes.Data.Status)
	}
}

func TestInventoryAuthAndRBACGuards(t *testing.T) {
	jwtMgr := jwt.New(jwt.Config{
		Secret:    "test-secret-at-least-32-characters-long!",
		AccessTTL: 15 * time.Minute,
	})
	authH := auth.NewHandler(nil, nil, jwtMgr)
	h := NewHandler(nil, authH.AuthMiddleware)
	router := h.Routes()

	// 1. Unauthenticated blocked with 401
	unauthReq := httptest.NewRequest(http.MethodGet, "/stock-matrix", nil)
	unauthRr := httptest.NewRecorder()
	router.ServeHTTP(unauthRr, unauthReq)
	if unauthRr.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for unauthenticated stock-matrix, got %d", unauthRr.Code)
	}

	// 2. Read-only inventory user can GET, gets 403 on POST /adjustments
	viewerTokens, _ := jwtMgr.GenerateTokens(jwt.Claims{
		OrganizationID: uuid.New(),
		UserID:         uuid.New(),
		Email:          "viewer@invostar.local",
		Permissions:    []string{"inventory:stock:view"},
	})
	getReq := httptest.NewRequest(http.MethodGet, "/stock-matrix", nil)
	getReq.Header.Set("Authorization", "Bearer "+viewerTokens.AccessToken)
	getRr := httptest.NewRecorder()
	router.ServeHTTP(getRr, getReq)
	if getRr.Code != http.StatusOK {
		t.Fatalf("expected 200 for viewer stock-matrix, got %d", getRr.Code)
	}

	adjBody, _ := json.Marshal(CreateAdjustmentRequest{
		WarehouseID:      uuid.MustParse("00000000-0000-0000-0000-000000000001"),
		VariantID:        uuid.MustParse("11111111-1111-1111-1111-111111111111"),
		QuantityAdjusted: decimal.NewFromInt(1),
	})
	adjReq := httptest.NewRequest(http.MethodPost, "/adjustments", bytes.NewReader(adjBody))
	adjReq.Header.Set("Authorization", "Bearer "+viewerTokens.AccessToken)
	adjRr := httptest.NewRecorder()
	router.ServeHTTP(adjRr, adjReq)
	if adjRr.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for viewer POST /adjustments, got %d", adjRr.Code)
	}

	// 3. Warehouse Supervisor with inventory:* succeeds
	supTokens, _ := jwtMgr.GenerateTokens(jwt.Claims{
		OrganizationID: uuid.New(),
		UserID:         uuid.New(),
		Email:          "supervisor@invostar.local",
		Permissions:    []string{"inventory:*"},
	})
	supReq := httptest.NewRequest(http.MethodPost, "/adjustments", bytes.NewReader(adjBody))
	supReq.Header.Set("Authorization", "Bearer "+supTokens.AccessToken)
	supRr := httptest.NewRecorder()
	router.ServeHTTP(supRr, supReq)
	if supRr.Code != http.StatusCreated {
		t.Fatalf("expected 201 for supervisor POST /adjustments, got %d: %s", supRr.Code, supRr.Body.String())
	}
}

func TestStockAdjustmentPostsBalancedJournalAndRollsBackOnMissingAccount(t *testing.T) {
	pool := testdb.NewPool(t)
	org := testdb.NewOrg(t, pool)
	variantID, _ := org.NewVariant(t, "ADJ-SKU-1")
	if _, err := pool.Exec(context.Background(), `UPDATE product_variants SET cost_price = 12 WHERE id = $1`, variantID); err != nil {
		t.Fatal(err)
	}

	h := NewHandler(pool, func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(authctx.WithIdentity(r.Context(), authctx.Identity{
				IsSuperadmin:   true,
				OrganizationID: org.ID,
				UserID:         uuid.New(),
			})))
		})
	})
	router := h.Routes()

	postAdj := func(qty int64, reason string) *httptest.ResponseRecorder {
		body, _ := json.Marshal(CreateAdjustmentRequest{
			WarehouseID:      org.WarehouseID,
			VariantID:        variantID,
			QuantityAdjusted: decimal.NewFromInt(qty),
			ReasonCode:       reason,
		})
		req := httptest.NewRequest(http.MethodPost, "/adjustments", bytes.NewReader(body))
		rr := httptest.NewRecorder()
		router.ServeHTTP(rr, req)
		return rr
	}

	// +5 units at 12 = 60 -> Dr 1300 Inventory 60 / Cr 6030 Shrinkage 60.
	if rr := postAdj(5, "count_surplus"); rr.Code != http.StatusCreated {
		t.Fatalf("positive adjustment: want 201, got %d: %s", rr.Code, rr.Body.String())
	}
	var invDr, shrinkCr decimal.Decimal
	if err := pool.QueryRow(context.Background(), `
		SELECT
			COALESCE(SUM(jl.debit) FILTER (WHERE a.account_number = $2), 0),
			COALESCE(SUM(jl.credit) FILTER (WHERE a.account_number = $3), 0)
		FROM journal_entries je
		JOIN journal_lines jl ON jl.journal_entry_id = je.id
		JOIN accounts a ON a.id = jl.account_id
		WHERE je.organization_id = $1 AND je.reference_type = 'stock_adjustment'`,
		org.ID, accounting.AcctInventory, accounting.AcctInventoryShrinkage).Scan(&invDr, &shrinkCr); err != nil {
		t.Fatal(err)
	}
	if !invDr.Equal(decimal.NewFromInt(60)) || !shrinkCr.Equal(decimal.NewFromInt(60)) {
		t.Fatalf("positive adj journal: want Dr 1300=60 / Cr 6030=60, got %s / %s", invDr, shrinkCr)
	}

	// -2 units at 12 = 24 -> Dr 6030 Shrinkage 24 / Cr 1300 Inventory 24.
	if rr := postAdj(-2, "damaged"); rr.Code != http.StatusCreated {
		t.Fatalf("negative adjustment: want 201, got %d: %s", rr.Code, rr.Body.String())
	}
	var shrinkDr, invCr decimal.Decimal
	if err := pool.QueryRow(context.Background(), `
		SELECT
			COALESCE(SUM(jl.debit) FILTER (WHERE a.account_number = $2), 0),
			COALESCE(SUM(jl.credit) FILTER (WHERE a.account_number = $3), 0)
		FROM journal_entries je
		JOIN journal_lines jl ON jl.journal_entry_id = je.id
		JOIN accounts a ON a.id = jl.account_id
		WHERE je.organization_id = $1 AND je.reference_type = 'stock_adjustment'`,
		org.ID, accounting.AcctInventoryShrinkage, accounting.AcctInventory).Scan(&shrinkDr, &invCr); err != nil {
		t.Fatal(err)
	}
	if !shrinkDr.Equal(decimal.NewFromInt(24)) || !invCr.Equal(decimal.NewFromInt(24)) {
		t.Fatalf("negative adj journal: want Dr 6030=24 / Cr 1300=24, got %s / %s", shrinkDr, invCr)
	}

	// Removing shrinkage account on a fresh org rolls back adjustment and preserves stock_levels.
	org2 := testdb.NewOrg(t, pool)
	v2, _ := org2.NewVariant(t, "ADJ-SKU-2")
	if _, err := pool.Exec(context.Background(), `UPDATE product_variants SET cost_price = 12 WHERE id = $1`, v2); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(context.Background(), `DELETE FROM accounts WHERE organization_id = $1 AND account_number = $2`, org2.ID, accounting.AcctInventoryShrinkage); err != nil {
		t.Fatal(err)
	}
	h2 := NewHandler(pool, func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(authctx.WithIdentity(r.Context(), authctx.Identity{
				IsSuperadmin:   true,
				OrganizationID: org2.ID,
				UserID:         uuid.New(),
			})))
		})
	})
	body2, _ := json.Marshal(CreateAdjustmentRequest{
		WarehouseID:      org2.WarehouseID,
		VariantID:        v2,
		QuantityAdjusted: decimal.NewFromInt(1),
		ReasonCode:       "count_surplus",
	})
	req2 := httptest.NewRequest(http.MethodPost, "/adjustments", bytes.NewReader(body2))
	rr2 := httptest.NewRecorder()
	h2.Routes().ServeHTTP(rr2, req2)
	if rr2.Code != http.StatusInternalServerError {
		t.Fatalf("missing account adjustment: want 500, got %d: %s", rr2.Code, rr2.Body.String())
	}
	var ledgerCount int
	if err := pool.QueryRow(context.Background(), `
		SELECT COUNT(*) FROM stock_ledger_entries WHERE organization_id = $1
	`, org2.ID).Scan(&ledgerCount); err != nil {
		t.Fatal(err)
	}
	if ledgerCount != 0 {
		t.Fatalf("expected 0 stock_ledger_entries after rollback, got %d", ledgerCount)
	}
}

