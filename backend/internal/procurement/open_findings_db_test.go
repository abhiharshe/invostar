package procurement

import (
	"context"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/invostar/invostar/internal/testdb"
	"github.com/shopspring/decimal"
)

func TestReceiptsCannotExceedTheOrder(t *testing.T) {
	pool := testdb.NewPool(t)
	org := testdb.NewOrg(t, pool)
	router := NewHandler(pool).Routes()
	vendor := org.NewVendor(t)
	variant, uom := org.NewVariant(t, "CAP-1")
	line := map[string]any{"variant_id": variant, "uom_id": uom, "uom_conversion_factor": 1, "quantity_ordered": 6, "unit_cost": 10}
	second := map[string]any{"variant_id": variant, "uom_id": uom, "uom_conversion_factor": 1, "quantity_ordered": 4, "unit_cost": 10}
	rr := doJSON(t, router, http.MethodPost, "/purchase-orders", map[string]any{
		"vendor_id": vendor, "warehouse_id": org.WarehouseID, "items": []any{line, second},
	}, org)
	if rr.Code != http.StatusCreated {
		t.Fatalf("create PO: %d %s", rr.Code, rr.Body.String())
	}
	po := dataOf(t, rr)["id"].(string)
	grn := func(items []any, want int) {
		t.Helper()
		body := map[string]any{}
		if items != nil {
			body["items"] = items
		}
		if rr := doJSON(t, router, http.MethodPost, "/purchase-orders/"+po+"/grn", body, org); rr.Code != want {
			t.Errorf("GRN %v: %d, want %d: %s", items, rr.Code, want, rr.Body.String())
		}
	}
	received := func(want int64) {
		t.Helper()
		var q decimal.Decimal
		if err := pool.QueryRow(context.Background(), `SELECT COALESCE(SUM(quantity_on_hand),0) FROM stock_levels WHERE organization_id=$1`, org.ID).Scan(&q); err != nil {
			t.Fatal(err)
		}
		if !q.Equal(decimal.NewFromInt(want)) {
			t.Errorf("stock = %s, want %d", q, want)
		}
	}
	got := func(v any, qty int) []any { return []any{map[string]any{"variant_id": v, "quantity_received": qty}} }

	grn(got(variant, 11), http.StatusUnprocessableEntity)
	grn(got(uuid.New(), 1), http.StatusUnprocessableEntity) // not on the order
	grn(got(variant, 8), http.StatusCreated)                // spans both lines
	received(8)
	grn(got(variant, 3), http.StatusUnprocessableEntity)
	grn(nil, http.StatusCreated) // the outstanding 2
	received(10)
	grn(nil, http.StatusBadRequest) // nothing outstanding
	received(10)
	var status string
	if err := pool.QueryRow(context.Background(), `SELECT status FROM purchase_orders WHERE id=$1`, po).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != "received" {
		t.Errorf("status = %s, want received", status)
	}
}

func TestAutoReorderSkipsItemsAlreadyOnOrder(t *testing.T) {
	pool := testdb.NewPool(t)
	org := testdb.NewOrg(t, pool)
	router := NewHandler(pool).Routes()
	org.NewVendor(t)
	variant, _ := org.NewVariant(t, "AUTO-TWICE")
	if _, err := pool.Exec(context.Background(), `INSERT INTO stock_levels (organization_id, warehouse_id, variant_id, quantity_on_hand, reorder_point, reorder_quantity)
		VALUES ($1,$2,$3,0,5,10)`, org.ID, org.WarehouseID, variant); err != nil {
		t.Fatal(err)
	}
	for i, want := range []int{http.StatusCreated, http.StatusOK} {
		if rr := doJSON(t, router, http.MethodPost, "/purchase-orders/auto-reorder", map[string]any{}, org); rr.Code != want {
			t.Errorf("run %d: %d, want %d: %s", i+1, rr.Code, want, rr.Body.String())
		}
	}
}
