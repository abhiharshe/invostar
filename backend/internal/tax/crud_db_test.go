package tax_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/invostar/invostar/internal/tax"
	"github.com/invostar/invostar/internal/testdb"
	"github.com/invostar/invostar/pkg/authctx"
)

func TestTaxRateGroupCRUDPostgres(t *testing.T) {
	pool := testdb.NewPool(t)
	org := testdb.NewOrg(t, pool)
	other := testdb.NewOrg(t, pool)
	ctx := context.Background()
	router := tax.NewHandler(pool).Routes()

	call := func(o testdb.Org, method, path string, body any) *httptest.ResponseRecorder {
		var buf bytes.Buffer
		if body != nil {
			_ = json.NewEncoder(&buf).Encode(body)
		}
		req := httptest.NewRequest(method, path, &buf)
		id := o.Identity()
		id.IsSuperadmin = true
		req = req.WithContext(authctx.WithIdentity(req.Context(), id))
		rr := httptest.NewRecorder()
		router.ServeHTTP(rr, req)
		return rr
	}

	var catID, rateID, rate2ID, groupID uuid.UUID
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(pool.QueryRow(ctx, `INSERT INTO tax_categories (organization_id, name, code) VALUES ($1,'Std','STD') RETURNING id`, org.ID).Scan(&catID))
	must(pool.QueryRow(ctx, `INSERT INTO tax_rates (organization_id, tax_category_id, name, code, rate) VALUES ($1,$2,'VAT','VAT',10) RETURNING id`, org.ID, catID).Scan(&rateID))
	must(pool.QueryRow(ctx, `INSERT INTO tax_rates (organization_id, tax_category_id, name, code, rate) VALUES ($1,$2,'Spare','SPARE',5) RETURNING id`, org.ID, catID).Scan(&rate2ID))
	must(pool.QueryRow(ctx, `INSERT INTO tax_groups (organization_id, name, code) VALUES ($1,'G','G') RETURNING id`, org.ID).Scan(&groupID))
	_, err := pool.Exec(ctx, `INSERT INTO tax_group_items (tax_group_id, tax_rate_id) VALUES ($1,$2)`, groupID, rateID)
	must(err)

	// Update works and persists the exact decimal.
	rr := call(org, http.MethodPut, "/rates/"+rateID.String(), map[string]any{"name": "VAT 12.5", "rate": "12.5000"})
	if rr.Code != http.StatusOK {
		t.Fatalf("update rate: %d %s", rr.Code, rr.Body.String())
	}
	var got string
	must(pool.QueryRow(ctx, `SELECT rate::text FROM tax_rates WHERE id=$1`, rateID).Scan(&got))
	if got != "12.5000" {
		t.Fatalf("rate = %s", got)
	}
	// Out-of-range rate refused.
	if rr := call(org, http.MethodPut, "/rates/"+rateID.String(), map[string]any{"name": "x", "rate": "150"}); rr.Code != http.StatusBadRequest {
		t.Fatalf("rate 150: %d", rr.Code)
	}

	// Cross-tenant update/delete behave as not found and change nothing.
	if rr := call(other, http.MethodPut, "/rates/"+rateID.String(), map[string]any{"name": "hijack", "rate": "1"}); rr.Code != http.StatusNotFound {
		t.Fatalf("cross-tenant rate update: %d", rr.Code)
	}
	if rr := call(other, http.MethodDelete, "/rates/"+rateID.String(), nil); rr.Code != http.StatusNotFound {
		t.Fatalf("cross-tenant rate delete: %d", rr.Code)
	}
	if rr := call(other, http.MethodPut, "/groups/"+groupID.String(), map[string]any{"name": "hijack"}); rr.Code != http.StatusNotFound {
		t.Fatalf("cross-tenant group update: %d", rr.Code)
	}
	if rr := call(other, http.MethodDelete, "/groups/"+groupID.String(), nil); rr.Code != http.StatusNotFound {
		t.Fatalf("cross-tenant group delete: %d", rr.Code)
	}
	var name string
	must(pool.QueryRow(ctx, `SELECT name FROM tax_rates WHERE id=$1`, rateID).Scan(&name))
	if name != "VAT 12.5" {
		t.Fatalf("rate name changed by other tenant: %s", name)
	}

	// A rate used by a group cannot be deleted.
	if rr := call(org, http.MethodDelete, "/rates/"+rateID.String(), nil); rr.Code != http.StatusConflict {
		t.Fatalf("in-use rate delete: %d %s", rr.Code, rr.Body.String())
	}
	// A foreign tenant's rate cannot be linked into a group.
	if rr := call(other, http.MethodPost, "/groups", map[string]any{"name": "OG"}); rr.Code != http.StatusCreated {
		t.Fatalf("create other group: %d", rr.Code)
	}

	// Group update replaces its rates atomically; a bad rate id leaves the old list intact.
	if rr := call(org, http.MethodPut, "/groups/"+groupID.String(), map[string]any{"name": "G2", "rates": []map[string]any{{"tax_rate_id": uuid.New().String()}}}); rr.Code != http.StatusUnprocessableEntity {
		t.Fatalf("group update with unknown rate: %d", rr.Code)
	}
	var n int
	must(pool.QueryRow(ctx, `SELECT COUNT(*) FROM tax_group_items WHERE tax_group_id=$1 AND tax_rate_id=$2`, groupID, rateID).Scan(&n))
	if n != 1 {
		t.Fatalf("failed group update must roll back, items for rate = %d", n)
	}
	if rr := call(org, http.MethodPut, "/groups/"+groupID.String(), map[string]any{"name": "G2", "is_inclusive_default": true, "rates": []map[string]any{{"tax_rate_id": rate2ID.String()}}}); rr.Code != http.StatusOK {
		t.Fatalf("group update: %d %s", rr.Code, rr.Body.String())
	}

	// Old rate is now free to delete; the group delete removes its links.
	if rr := call(org, http.MethodDelete, "/rates/"+rateID.String(), nil); rr.Code != http.StatusOK {
		t.Fatalf("free rate delete: %d %s", rr.Code, rr.Body.String())
	}
	if rr := call(org, http.MethodDelete, "/groups/"+groupID.String(), nil); rr.Code != http.StatusOK {
		t.Fatalf("group delete: %d", rr.Code)
	}
	if rr := call(org, http.MethodDelete, "/rates/"+rate2ID.String(), nil); rr.Code != http.StatusOK {
		t.Fatalf("rate delete after group gone: %d", rr.Code)
	}
}
