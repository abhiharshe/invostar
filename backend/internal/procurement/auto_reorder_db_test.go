package procurement

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/invostar/invostar/internal/testdb"
	"github.com/invostar/invostar/pkg/authctx"
	"github.com/shopspring/decimal"
)

func TestAutoReorderDraftPOs(t *testing.T) {
	pool := testdb.NewPool(t)
	org := testdb.NewOrg(t, pool)
	ctx := context.Background()

	vendorID := uuid.New()
	if _, err := pool.Exec(ctx, `
		INSERT INTO vendors (id, organization_id, name, is_active) VALUES ($1, $2, 'Auto Vendor', TRUE)
	`, vendorID, org.ID); err != nil {
		t.Fatal(err)
	}

	variantID, _ := org.NewVariant(t, "AUTO-LOW-1")
	if _, err := pool.Exec(ctx, `UPDATE product_variants SET cost_price = 12.50 WHERE id = $1`, variantID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO stock_levels (organization_id, warehouse_id, variant_id, quantity_on_hand, reorder_point, reorder_quantity)
		VALUES ($1, $2, $3, 2, 10, 20)
	`, org.ID, org.WarehouseID, variantID); err != nil {
		t.Fatal(err)
	}

	h := NewHandler(pool, authctx.StaticIdentityMiddleware(authctx.Identity{IsSuperadmin: true, OrganizationID: org.ID, UserID: uuid.New()}))
	router := h.Routes()

	body, _ := json.Marshal(map[string]any{"vendor_id": vendorID.String()})
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, httptest.NewRequest(http.MethodPost, "/purchase-orders/auto-reorder", bytes.NewReader(body)))
	if rr.Code != http.StatusCreated {
		t.Fatalf("auto-reorder: want 201, got %d: %s", rr.Code, rr.Body.String())
	}

	var resp struct {
		Data struct {
			Created        bool                  `json:"created"`
			Count          int                   `json:"count"`
			PurchaseOrders []autoReorderPOResult `json:"purchase_orders"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if !resp.Data.Created || resp.Data.Count != 1 {
		t.Fatalf("expected 1 draft PO created, got %+v", resp.Data)
	}
	po := resp.Data.PurchaseOrders[0]
	if po.Status != "draft" || !po.TotalAmount.Equal(decimal.NewFromInt(250)) {
		t.Fatalf("unexpected draft PO: %+v", po)
	}

	// Cross-tenant isolation: another org sees no low-stock items (or no vendor -> 422).
	otherOrg := testdb.NewOrg(t, pool)
	otherRouter := NewHandler(pool, authctx.StaticIdentityMiddleware(authctx.Identity{IsSuperadmin: true, OrganizationID: otherOrg.ID, UserID: uuid.New()})).Routes()
	rrOther := httptest.NewRecorder()
	otherRouter.ServeHTTP(rrOther, httptest.NewRequest(http.MethodPost, "/purchase-orders/auto-reorder", bytes.NewReader(body)))
	if rrOther.Code != http.StatusUnprocessableEntity {
		t.Fatalf("cross-tenant vendor should return 422, got %d", rrOther.Code)
	}
}
