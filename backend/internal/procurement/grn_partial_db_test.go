package procurement

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/invostar/invostar/internal/testdb"
	"github.com/shopspring/decimal"
)

func TestPartialGRNBatchExpiryAndRejection(t *testing.T) {
	pool := testdb.NewPool(t)
	org := testdb.NewOrg(t, pool)
	router := NewHandler(pool).Routes()

	vID := org.NewVendor(t)
	varA, uomA := org.NewVariant(t, "GRN-A")
	var varB string
	if err := pool.QueryRow(context.Background(), `
		INSERT INTO product_variants (organization_id, product_id, sku, variant_name, cost_price, retail_price)
		SELECT organization_id, product_id, 'GRN-B', 'Variant B', 40, 60
		FROM product_variants WHERE id = $1
		RETURNING id
	`, varA).Scan(&varB); err != nil {
		t.Fatalf("creating second variant: %v", err)
	}
	uomB := uomA

	// Create 2-line approved PO: 10 of A @ 20, 5 of B @ 40.
	rr := doJSON(t, router, http.MethodPost, "/purchase-orders", map[string]any{
		"vendor_id":    vID,
		"warehouse_id": org.WarehouseID,
		"items": []map[string]any{
			{"variant_id": varA, "uom_id": uomA, "quantity_ordered": 10, "unit_cost": 20},
			{"variant_id": varB, "uom_id": uomB, "quantity_ordered": 5, "unit_cost": 40},
		},
	}, org)
	if rr.Code != http.StatusCreated {
		t.Fatalf("create PO: %d %s", rr.Code, rr.Body.String())
	}
	poID := dataOf(t, rr)["id"].(string)

	// Invalid expiry date or empty receipt rejected with 400.
	if rr := doJSON(t, router, http.MethodPost, "/purchase-orders/"+poID+"/grn", map[string]any{
		"items": []map[string]any{{"variant_id": varA, "quantity_received": 1, "expiry_date": "not-a-date"}},
	}, org); rr.Code != http.StatusBadRequest {
		t.Errorf("bad expiry: want 400, got %d", rr.Code)
	}
	if rr := doJSON(t, router, http.MethodPost, "/purchase-orders/"+poID+"/grn", map[string]any{
		"items": []map[string]any{{"variant_id": varA, "quantity_received": 0, "quantity_rejected": 0}},
	}, org); rr.Code != http.StatusBadRequest {
		t.Errorf("empty receipt: want 400, got %d", rr.Code)
	}

	// Partial GRN: 4 accepted + 1 rejected on A, nothing on B.
	rr = doJSON(t, router, http.MethodPost, "/purchase-orders/"+poID+"/grn", map[string]any{
		"landed_cost_freight": 20,
		"items": []map[string]any{
			{
				"variant_id":        varA,
				"quantity_received": 4,
				"quantity_rejected": 1,
				"rejection_reason":  "Damaged carton",
				"batch_number":      "LOT-A1",
				"expiry_date":       "2027-12-31",
			},
		},
	}, org)
	if rr.Code != http.StatusCreated {
		t.Fatalf("partial GRN: %d %s", rr.Code, rr.Body.String())
	}
	var grnRes struct {
		Data GoodsReceivedNote `json:"data"`
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &grnRes)
	if len(grnRes.Data.Items) != 1 || !grnRes.Data.Items[0].QuantityRejected.Equal(decimal.NewFromInt(1)) || grnRes.Data.Items[0].BatchNumber != "LOT-A1" {
		t.Fatalf("unexpected GRN item: %+v", grnRes.Data.Items)
	}

	ctx := context.Background()
	var poStatus string
	if err := pool.QueryRow(ctx, `SELECT status FROM purchase_orders WHERE id = $1`, poID).Scan(&poStatus); err != nil || poStatus != "partially_received" {
		t.Errorf("PO status after partial GRN: got %q err=%v (want partially_received)", poStatus, err)
	}
	var stockA decimal.Decimal
	if err := pool.QueryRow(ctx, `SELECT quantity_on_hand FROM stock_levels WHERE warehouse_id = $1 AND variant_id = $2`, org.WarehouseID, varA).Scan(&stockA); err != nil || !stockA.Equal(decimal.NewFromInt(4)) {
		t.Errorf("stock A after partial GRN: got %s err=%v (want 4)", stockA, err)
	}
	var ledgerCount int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM stock_ledger_entries WHERE organization_id = $1 AND reference_type = 'grn' AND reference_id = $2`, org.ID, grnRes.Data.ID).Scan(&ledgerCount); err != nil || ledgerCount != 1 {
		t.Errorf("stock ledger entries for GRN: got %d err=%v (want 1)", ledgerCount, err)
	}

	// Second GRN completes remaining quantities for A and B.
	rr = doJSON(t, router, http.MethodPost, "/purchase-orders/"+poID+"/grn", map[string]any{
		"items": []map[string]any{
			{"variant_id": varA, "quantity_received": 6, "batch_number": "LOT-A2"},
			{"variant_id": varB, "quantity_received": 5, "batch_number": "LOT-B1"},
		},
	}, org)
	if rr.Code != http.StatusCreated {
		t.Fatalf("final GRN: %d %s", rr.Code, rr.Body.String())
	}
	if err := pool.QueryRow(ctx, `SELECT status FROM purchase_orders WHERE id = $1`, poID).Scan(&poStatus); err != nil || poStatus != "received" {
		t.Errorf("PO status after final GRN: got %q err=%v (want received)", poStatus, err)
	}
	if err := pool.QueryRow(ctx, `SELECT quantity_on_hand FROM stock_levels WHERE warehouse_id = $1 AND variant_id = $2`, org.WarehouseID, varA).Scan(&stockA); err != nil || !stockA.Equal(decimal.NewFromInt(10)) {
		t.Errorf("stock A after final GRN: got %s err=%v (want 10)", stockA, err)
	}
}
