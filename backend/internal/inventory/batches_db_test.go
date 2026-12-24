package inventory

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/invostar/invostar/internal/testdb"
	"github.com/shopspring/decimal"
)

func TestBatches_UpsertAndFEFODeduction(t *testing.T) {
	pool := testdb.NewPool(t)
	org := testdb.NewOrg(t, pool)
	e := newStkEnv(t, pool, org)
	ctx := context.Background()

	variantID := e.variant("BATCH-FEFO-1")
	soon := time.Now().UTC().Truncate(24*time.Hour).AddDate(0, 0, 10)
	later := time.Now().UTC().Truncate(24*time.Hour).AddDate(0, 0, 90)
	expired := time.Now().UTC().Truncate(24*time.Hour).AddDate(0, 0, -5)

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)

	// Upsert three lots: later expiry, expired, soon expiry, and one non-expiring lot.
	if err := UpsertBatchTx(ctx, tx, org.ID, org.WarehouseID, variantID, "LOT-LATER", &later, decimal.NewFromInt(10), decimal.NewFromInt(5)); err != nil {
		t.Fatalf("upsert LOT-LATER: %v", err)
	}
	if err := UpsertBatchTx(ctx, tx, org.ID, org.WarehouseID, variantID, "LOT-EXPIRED", &expired, decimal.NewFromInt(4), decimal.NewFromInt(4)); err != nil {
		t.Fatalf("upsert LOT-EXPIRED: %v", err)
	}
	if err := UpsertBatchTx(ctx, tx, org.ID, org.WarehouseID, variantID, "LOT-SOON", &soon, decimal.NewFromInt(6), decimal.NewFromInt(6)); err != nil {
		t.Fatalf("upsert LOT-SOON: %v", err)
	}
	if err := UpsertBatchTx(ctx, tx, org.ID, org.WarehouseID, variantID, "LOT-NOEXP", nil, decimal.NewFromInt(5), decimal.NewFromInt(7)); err != nil {
		t.Fatalf("upsert LOT-NOEXP: %v", err)
	}
	// Upsert again on existing lot increments quantity.
	if err := UpsertBatchTx(ctx, tx, org.ID, org.WarehouseID, variantID, "LOT-SOON", nil, decimal.NewFromInt(2), decimal.Zero); err != nil {
		t.Fatalf("increment LOT-SOON: %v", err)
	}

	// Deduct 7 units -> should exhaust LOT-EXPIRED (4) first, then take 3 from LOT-SOON (leaving 5).
	if err := DeductBatchesFEFOTx(ctx, tx, org.ID, org.WarehouseID, variantID, decimal.NewFromInt(7), uuid.New()); err != nil {
		t.Fatalf("FEFO deduct 7: %v", err)
	}

	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}

	qtyByBatch := map[string]decimal.Decimal{}
	rows, err := pool.Query(ctx, `
		SELECT batch_number, quantity_on_hand FROM stock_batches
		WHERE organization_id = $1 AND variant_id = $2
	`, org.ID, variantID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var bn string
		var q decimal.Decimal
		if err := rows.Scan(&bn, &q); err != nil {
			t.Fatal(err)
		}
		qtyByBatch[bn] = q
	}

	if !qtyByBatch["LOT-EXPIRED"].IsZero() {
		t.Fatalf("expected LOT-EXPIRED to be 0, got %s", qtyByBatch["LOT-EXPIRED"])
	}
	if !qtyByBatch["LOT-SOON"].Equal(decimal.NewFromInt(5)) {
		t.Fatalf("expected LOT-SOON to be 5, got %s", qtyByBatch["LOT-SOON"])
	}
	if !qtyByBatch["LOT-LATER"].Equal(decimal.NewFromInt(10)) {
		t.Fatalf("expected LOT-LATER to be 10, got %s", qtyByBatch["LOT-LATER"])
	}
	if !qtyByBatch["LOT-NOEXP"].Equal(decimal.NewFromInt(5)) {
		t.Fatalf("expected LOT-NOEXP to be 5, got %s", qtyByBatch["LOT-NOEXP"])
	}

	// Check HTTP endpoint with expiring_days=30 (should return only LOT-SOON since LOT-EXPIRED is 0).
	rr := e.do(http.MethodGet, "/batches?expiring_days=30", nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("GET /batches?expiring_days=30 returned %d: %s", rr.Code, rr.Body.String())
	}
	var resp struct {
		Data []StockBatch `json:"data"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if len(resp.Data) != 1 || resp.Data[0].BatchNumber != "LOT-SOON" || !resp.Data[0].IsExpiringSoon {
		t.Fatalf("expected single expiring LOT-SOON, got %+v", resp.Data)
	}

	// Cross-tenant isolation: another org sees zero batches.
	otherOrg := testdb.NewOrg(t, pool)
	otherEnv := newStkEnv(t, pool, otherOrg)
	rrOther := otherEnv.do(http.MethodGet, "/batches", nil)
	if rrOther.Code != http.StatusOK {
		t.Fatalf("other org GET /batches returned %d", rrOther.Code)
	}
	var otherResp struct {
		Data []StockBatch `json:"data"`
	}
	if err := json.Unmarshal(rrOther.Body.Bytes(), &otherResp); err != nil {
		t.Fatal(err)
	}
	if len(otherResp.Data) != 0 {
		t.Fatalf("expected cross-tenant isolation (0 batches), got %d", len(otherResp.Data))
	}

	// Deducting more than available batches (legacy unbatched stock) should deplete remaining lots without error.
	tx2, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx2.Rollback(ctx)
	if err := DeductBatchesFEFOTx(ctx, tx2, org.ID, org.WarehouseID, variantID, decimal.NewFromInt(100), uuid.New()); err != nil {
		t.Fatalf("expected shortfall tolerance, got error: %v", err)
	}
	if err := tx2.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	var totalLeft decimal.Decimal
	if err := pool.QueryRow(ctx, `SELECT COALESCE(SUM(quantity_on_hand), 0) FROM stock_batches WHERE organization_id = $1 AND variant_id = $2`, org.ID, variantID).Scan(&totalLeft); err != nil {
		t.Fatal(err)
	}
	if !totalLeft.IsZero() {
		t.Fatalf("expected 0 remaining batch qty after shortfall deduction, got %s", totalLeft)
	}
}

func TestBatches_NegativeAdjustmentDeductsFEFO(t *testing.T) {
	pool := testdb.NewPool(t)
	org := testdb.NewOrg(t, pool)
	e := newStkEnv(t, pool, org)
	ctx := context.Background()

	variantID := e.variant("BATCH-ADJ-1")
	e.setStock(variantID, 10, 5)

	soon := time.Now().UTC().Truncate(24*time.Hour).AddDate(0, 0, 5)
	later := time.Now().UTC().Truncate(24*time.Hour).AddDate(0, 0, 60)

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := UpsertBatchTx(ctx, tx, org.ID, org.WarehouseID, variantID, "ADJ-SOON", &soon, decimal.NewFromInt(4), decimal.NewFromInt(5)); err != nil {
		t.Fatal(err)
	}
	if err := UpsertBatchTx(ctx, tx, org.ID, org.WarehouseID, variantID, "ADJ-LATER", &later, decimal.NewFromInt(6), decimal.NewFromInt(5)); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}

	rr := e.do(http.MethodPost, "/adjustments", map[string]any{
		"warehouse_id":      org.WarehouseID.String(),
		"variant_id":        variantID.String(),
		"quantity_adjusted": "-3",
		"reason_code":       "damaged",
		"notes":             "batch fefo test",
	})
	if rr.Code != http.StatusCreated && rr.Code != http.StatusOK {
		t.Fatalf("POST /adjustments returned %d: %s", rr.Code, rr.Body.String())
	}

	// GET /batches filtered by warehouse_id & variant_id should show ADJ-SOON=1, ADJ-LATER=6.
	rrList := e.do(http.MethodGet, "/batches?warehouse_id="+org.WarehouseID.String()+"&variant_id="+variantID.String(), nil)
	if rrList.Code != http.StatusOK {
		t.Fatalf("GET /batches returned %d: %s", rrList.Code, rrList.Body.String())
	}
	var resp struct {
		Data []StockBatch `json:"data"`
	}
	if err := json.Unmarshal(rrList.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if len(resp.Data) != 2 {
		t.Fatalf("expected 2 batches, got %d", len(resp.Data))
	}
	if resp.Data[0].BatchNumber != "ADJ-SOON" || !resp.Data[0].QuantityOnHand.Equal(decimal.NewFromInt(1)) {
		t.Fatalf("expected ADJ-SOON=1 first, got %s=%s", resp.Data[0].BatchNumber, resp.Data[0].QuantityOnHand)
	}
	if resp.Data[1].BatchNumber != "ADJ-LATER" || !resp.Data[1].QuantityOnHand.Equal(decimal.NewFromInt(6)) {
		t.Fatalf("expected ADJ-LATER=6 second, got %s=%s", resp.Data[1].BatchNumber, resp.Data[1].QuantityOnHand)
	}

	_ = uuid.Nil
}
