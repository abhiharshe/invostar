package inventory

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/invostar/invostar/internal/testdb"
	"github.com/shopspring/decimal"
)

func TestTransferCarriesBatchesToTheDestination(t *testing.T) {
	pool := testdb.NewPool(t)
	org := testdb.NewOrg(t, pool)
	e := newStkEnv(t, pool, org)
	ctx := context.Background()
	variant := e.variant("BATCH-XFER")
	e.setStock(variant, 10, 5)

	var dst uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO warehouses (organization_id, branch_id, name, code) VALUES ($1,$2,'Second','W2') RETURNING id`,
		org.ID, org.BranchID).Scan(&dst); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO stock_batches (organization_id, warehouse_id, variant_id, batch_number, expiry_date, quantity_on_hand, unit_cost)
		VALUES ($1,$2,$3,'LOT-X',CURRENT_DATE+30,10,5)`, org.ID, org.WarehouseID, variant); err != nil {
		t.Fatal(err)
	}

	rr := e.do(http.MethodPost, "/transfers", map[string]any{
		"source_warehouse_id": org.WarehouseID, "destination_warehouse_id": dst,
		"items": []map[string]any{{"variant_id": variant, "quantity_dispatched": "4"}},
	})
	if rr.Code != http.StatusCreated {
		t.Fatalf("create transfer: %d %s", rr.Code, rr.Body.String())
	}
	var res struct{ Data struct{ ID string } }
	_ = json.Unmarshal(rr.Body.Bytes(), &res)
	for _, step := range []string{"dispatch", "receive"} {
		if rr = e.do(http.MethodPost, "/transfers/"+res.Data.ID+"/"+step, map[string]any{}); rr.Code != http.StatusOK {
			t.Fatalf("%s: %d %s", step, rr.Code, rr.Body.String())
		}
	}
	var q decimal.Decimal
	if err := pool.QueryRow(ctx, `SELECT quantity_on_hand FROM stock_batches WHERE warehouse_id=$1 AND batch_number='LOT-X' AND expiry_date = CURRENT_DATE+30`, dst).Scan(&q); err != nil {
		t.Fatalf("destination batch: %v", err)
	}
	if !q.Equal(decimal.NewFromInt(4)) {
		t.Errorf("destination batch = %s, want 4", q)
	}
}
