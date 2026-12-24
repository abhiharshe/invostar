package procurement

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/invostar/invostar/internal/testdb"
	"github.com/shopspring/decimal"
)

func TestPOLifecyclePostgres(t *testing.T) {
	pool := testdb.NewPool(t)
	orgA := testdb.NewOrg(t, pool)
	orgB := testdb.NewOrg(t, pool)
	router := NewHandler(pool).Routes()

	vID := orgA.NewVendor(t)
	varID, uomID := orgA.NewVariant(t, "PO-LIFE")

	// 1. Create a draft PO.
	rr := doJSON(t, router, http.MethodPost, "/purchase-orders", map[string]any{
		"vendor_id":              vID,
		"warehouse_id":           orgA.WarehouseID,
		"expected_delivery_days": 7,
		"status":                 "draft",
		"items": []map[string]any{
			{
				"variant_id":       varID,
				"uom_id":           uomID,
				"quantity_ordered": 5,
				"unit_cost":        10,
			},
		},
	}, orgA)
	if rr.Code != http.StatusCreated {
		t.Fatalf("create draft PO: %d %s", rr.Code, rr.Body.String())
	}
	poID := dataOf(t, rr)["id"].(string)
	if got := dataOf(t, rr)["status"]; got != "draft" {
		t.Fatalf("expected draft status, got %v", got)
	}

	// 2. Receiving GRN on a draft PO is refused (409).
	if rr := doJSON(t, router, http.MethodPost, "/purchase-orders/"+poID+"/grn", map[string]any{
		"received_quantity": 5,
	}, orgA); rr.Code != http.StatusConflict {
		t.Errorf("GRN on draft PO: want 409, got %d %s", rr.Code, rr.Body.String())
	}

	// 3. Edit the draft PO (PUT).
	rr = doJSON(t, router, http.MethodPut, "/purchase-orders/"+poID, map[string]any{
		"vendor_id":              vID,
		"warehouse_id":           orgA.WarehouseID,
		"expected_delivery_days": 14,
		"items": []map[string]any{
			{
				"variant_id":       varID,
				"uom_id":           uomID,
				"quantity_ordered": 8,
				"unit_cost":        12.50,
			},
		},
	}, orgA)
	if rr.Code != http.StatusOK {
		t.Fatalf("update draft PO: %d %s", rr.Code, rr.Body.String())
	}
	var updated struct {
		Data PurchaseOrder `json:"data"`
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &updated)
	// 8 * 12.50 = 100.00 subtotal + 10.00 tax = 110.00 total.
	if !updated.Data.TotalAmount.Equal(decimal.NewFromInt(110)) || len(updated.Data.Items) != 1 || !updated.Data.Items[0].QuantityOrdered.Equal(decimal.NewFromInt(8)) {
		t.Fatalf("unexpected updated PO: %+v", updated.Data)
	}

	// 4. Cross-tenant edit/status are 404.
	if rr := doJSON(t, router, http.MethodPatch, "/purchase-orders/"+poID+"/status", map[string]any{"status": "approved"}, orgB); rr.Code != http.StatusNotFound {
		t.Errorf("cross-tenant status: want 404, got %d", rr.Code)
	}

	// 5. Approve the draft PO (PATCH status -> approved).
	rr = doJSON(t, router, http.MethodPatch, "/purchase-orders/"+poID+"/status", map[string]any{"status": "approved"}, orgA)
	if rr.Code != http.StatusOK || dataOf(t, rr)["status"] != "approved" {
		t.Fatalf("approve PO: %d %s", rr.Code, rr.Body.String())
	}

	// 6. Editing an approved PO is refused (409).
	if rr := doJSON(t, router, http.MethodPut, "/purchase-orders/"+poID, map[string]any{
		"vendor_id": vID, "warehouse_id": orgA.WarehouseID,
		"items": []map[string]any{{"variant_id": varID, "uom_id": uomID, "quantity_ordered": 1, "unit_cost": 10}},
	}, orgA); rr.Code != http.StatusConflict {
		t.Errorf("edit approved PO: want 409, got %d", rr.Code)
	}

	// 7. Cancel an approved PO (no receipts yet) -> Reopen -> Approve again.
	if rr := doJSON(t, router, http.MethodPatch, "/purchase-orders/"+poID+"/status", map[string]any{"status": "cancelled"}, orgA); rr.Code != http.StatusOK {
		t.Fatalf("cancel approved PO: %d %s", rr.Code, rr.Body.String())
	}
	if rr := doJSON(t, router, http.MethodPost, "/purchase-orders/"+poID+"/grn", map[string]any{"received_quantity": 1}, orgA); rr.Code != http.StatusConflict {
		t.Errorf("GRN on cancelled PO: want 409, got %d", rr.Code)
	}
	if rr := doJSON(t, router, http.MethodPatch, "/purchase-orders/"+poID+"/status", map[string]any{"status": "draft"}, orgA); rr.Code != http.StatusOK {
		t.Fatalf("reopen cancelled PO: %d %s", rr.Code, rr.Body.String())
	}
	if rr := doJSON(t, router, http.MethodPatch, "/purchase-orders/"+poID+"/status", map[string]any{"status": "approved"}, orgA); rr.Code != http.StatusOK {
		t.Fatalf("re-approve PO: %d %s", rr.Code, rr.Body.String())
	}

	// 8. Receive GRN, then verify cancelling after receipt is refused (409).
	if rr := doJSON(t, router, http.MethodPost, "/purchase-orders/"+poID+"/grn", map[string]any{
		"received_quantity": 8,
	}, orgA); rr.Code != http.StatusCreated {
		t.Fatalf("receive GRN: %d %s", rr.Code, rr.Body.String())
	}
	if rr := doJSON(t, router, http.MethodPatch, "/purchase-orders/"+poID+"/status", map[string]any{"status": "cancelled"}, orgA); rr.Code != http.StatusConflict {
		t.Errorf("cancel PO with receipts: want 409, got %d %s", rr.Code, rr.Body.String())
	}

	// Verify audit_logs recorded status changes.
	var auditCount int
	if err := pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM audit_logs WHERE organization_id = $1 AND resource_type = 'purchase_order' AND resource_id = $2`, orgA.ID, poID).Scan(&auditCount); err != nil || auditCount < 3 {
		t.Errorf("expected >= 3 PO audit rows, got %d (err=%v)", auditCount, err)
	}
}
