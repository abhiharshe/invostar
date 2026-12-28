package procurement

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/invostar/invostar/internal/testdb"
)

func TestPurchaseOrderRefusesMissingAndForeignReferences(t *testing.T) {
	pool := testdb.NewPool(t)
	org, other := testdb.NewOrg(t, pool), testdb.NewOrg(t, pool)
	router := NewHandler(pool).Routes()
	vendor, otherVendor := org.NewVendor(t), other.NewVendor(t)
	variant, uom := org.NewVariant(t, "PO-REF")
	otherVariant, otherUOM := other.NewVariant(t, "PO-REF-OTHER")

	body := func(field string, value any) map[string]any {
		b := map[string]any{"vendor_id": vendor, "warehouse_id": org.WarehouseID, "status": "draft"}
		line := map[string]any{"variant_id": variant, "uom_id": uom, "quantity_ordered": 2, "unit_cost": 10}
		target := b
		if _, ok := line[field]; ok {
			target = line
		}
		if value == nil {
			delete(target, field)
		} else if field != "" {
			target[field] = value
		}
		b["items"] = []map[string]any{maps.Clone(line)}
		return b
	}
	count := func() (n int) {
		t.Helper()
		if err := pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM purchase_orders WHERE organization_id = $1`, org.ID).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	rr := doJSON(t, router, http.MethodPost, "/purchase-orders", body("", ""), org)
	if rr.Code != http.StatusCreated {
		t.Fatalf("valid order: %d %s", rr.Code, rr.Body.String())
	}
	draft := "/purchase-orders/" + dataOf(t, rr)["id"].(string)

	cases := []struct {
		name, field string
		value       any
		status      int
		code        string
		createOnly  bool // an edit keeps the stored vendor and warehouse
	}{
		{"no vendor", "vendor_id", nil, 422, "VENDOR_REQUIRED", true},
		{"foreign vendor", "vendor_id", otherVendor, 422, "VENDOR_NOT_FOUND", false},
		{"no warehouse", "warehouse_id", nil, 422, "WAREHOUSE_REQUIRED", true},
		{"foreign warehouse", "warehouse_id", other.WarehouseID, 422, "WAREHOUSE_NOT_FOUND", false},
		{"no variant", "variant_id", nil, 422, "VARIANT_REQUIRED", false},
		{"foreign variant", "variant_id", otherVariant, 422, "VARIANT_NOT_FOUND", false},
		{"unknown variant", "variant_id", uuid.New(), 422, "VARIANT_NOT_FOUND", false},
		{"foreign unit", "uom_id", otherUOM, 422, "UOM_NOT_FOUND", false},
		{"zero quantity", "quantity_ordered", 0, 400, "INVALID_QUANTITY", false},
		{"negative cost", "unit_cost", -1, 400, "INVALID_COST", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			for _, call := range [][2]string{{http.MethodPost, "/purchase-orders"}, {http.MethodPut, draft}} {
				if c.createOnly && call[0] == http.MethodPut {
					continue
				}
				rr := doJSON(t, router, call[0], call[1], body(c.field, c.value), org)
				var res struct{ Error struct{ Code string } }
				_ = json.Unmarshal(rr.Body.Bytes(), &res)
				if rr.Code != c.status || res.Error.Code != c.code {
					t.Errorf("%s: want %d %s, got %d %s", call[0], c.status, c.code, rr.Code, rr.Body.String())
				}
			}
		})
	}
	if n := count(); n != 1 {
		t.Errorf("refused orders were saved: %d orders, want 1", n)
	}

	// Without a unit the line is in the product's own base unit.
	rr = doJSON(t, router, http.MethodPost, "/purchase-orders", body("uom_id", nil), org)
	if rr.Code != http.StatusCreated {
		t.Fatalf("no unit: %d %s", rr.Code, rr.Body.String())
	}
	var saved uuid.UUID
	if err := pool.QueryRow(context.Background(), `SELECT uom_id FROM purchase_order_items WHERE purchase_order_id = $1`, dataOf(t, rr)["id"]).Scan(&saved); err != nil {
		t.Fatal(err)
	}
	if saved.String() != uom.String() {
		t.Errorf("unit = %s, want the base unit %s", saved, uom)
	}
}
