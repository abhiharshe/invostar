package procurement

import (
	"context"
	"net/http"
	"testing"

	"github.com/invostar/invostar/internal/testdb"
)

func TestAPurchaseOrderWithoutACurrencyUsesTheOrganizations(t *testing.T) {
	pool := testdb.NewPool(t)
	org := testdb.NewOrg(t, pool)
	ctx := context.Background()
	if _, err := pool.Exec(ctx, `UPDATE organizations SET currency_code = 'INR' WHERE id = $1`, org.ID); err != nil {
		t.Fatal(err)
	}
	variant, uom := org.NewVariant(t, "CUR-PO")
	rr := doJSON(t, NewHandler(pool).Routes(), http.MethodPost, "/purchase-orders", map[string]any{
		"vendor_id": org.NewVendor(t), "warehouse_id": org.WarehouseID, "status": "draft",
		"items": []map[string]any{{"variant_id": variant, "uom_id": uom, "quantity_ordered": 1, "unit_cost": 10}},
	}, org)
	if rr.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rr.Code, rr.Body.String())
	}
	var cur string
	if err := pool.QueryRow(ctx, `SELECT currency_code FROM purchase_orders WHERE id = $1`, dataOf(t, rr)["id"]).Scan(&cur); err != nil {
		t.Fatal(err)
	}
	if cur != "INR" {
		t.Errorf("currency = %s, want INR", cur)
	}
}
