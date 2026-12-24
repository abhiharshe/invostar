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

// CreateRate must never attach a rate to another organization's tax category.
func TestCreateRateNeverUsesForeignCategory(t *testing.T) {
	pool := testdb.NewPool(t)
	owner := testdb.NewOrg(t, pool)
	empty := testdb.NewOrg(t, pool) // has no tax category of its own
	ctx := context.Background()
	router := tax.NewHandler(pool).Routes()

	var ownerCat uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO tax_categories (organization_id, name, code) VALUES ($1,'Std','STD') RETURNING id`, owner.ID).Scan(&ownerCat); err != nil {
		t.Fatal(err)
	}

	post := func(o testdb.Org, body map[string]any) *httptest.ResponseRecorder {
		var buf bytes.Buffer
		_ = json.NewEncoder(&buf).Encode(body)
		req := httptest.NewRequest(http.MethodPost, "/rates", &buf)
		id := o.Identity()
		id.IsSuperadmin = true
		req = req.WithContext(authctx.WithIdentity(req.Context(), id))
		rr := httptest.NewRecorder()
		router.ServeHTTP(rr, req)
		return rr
	}
	count := func(o testdb.Org) (n int) {
		_ = pool.QueryRow(ctx, `SELECT COUNT(*) FROM tax_rates WHERE organization_id = $1`, o.ID).Scan(&n)
		return
	}

	// No category given and none owned: refused, nothing written (used to borrow the owner's).
	if rr := post(empty, map[string]any{"name": "VAT", "rate": "10"}); rr.Code != http.StatusUnprocessableEntity {
		t.Fatalf("no own category: want 422, got %d %s", rr.Code, rr.Body.String())
	}
	// Explicit foreign category: refused.
	if rr := post(empty, map[string]any{"name": "VAT", "rate": "10", "tax_category_id": ownerCat}); rr.Code != http.StatusUnprocessableEntity {
		t.Fatalf("foreign category: want 422, got %d %s", rr.Code, rr.Body.String())
	}
	if n := count(empty); n != 0 {
		t.Fatalf("refused requests wrote %d rates", n)
	}
	// Owner's own category, explicit and defaulted, still works.
	if rr := post(owner, map[string]any{"name": "A", "rate": "5", "tax_category_id": ownerCat}); rr.Code != http.StatusCreated {
		t.Fatalf("own category: want 201, got %d %s", rr.Code, rr.Body.String())
	}
	if rr := post(owner, map[string]any{"name": "B", "rate": "7"}); rr.Code != http.StatusCreated {
		t.Fatalf("defaulted category: want 201, got %d %s", rr.Code, rr.Body.String())
	}
	if n := count(owner); n != 2 {
		t.Fatalf("owner rates = %d, want 2", n)
	}
}

// CreateGroup must refuse rates owned by another organization and leave nothing behind.
func TestCreateGroupRefusesForeignRates(t *testing.T) {
	pool := testdb.NewPool(t)
	owner := testdb.NewOrg(t, pool)
	other := testdb.NewOrg(t, pool)
	ctx := context.Background()
	router := tax.NewHandler(pool).Routes()

	mkRate := func(o testdb.Org, code string) uuid.UUID {
		var cat, rate uuid.UUID
		if err := pool.QueryRow(ctx, `INSERT INTO tax_categories (organization_id, name, code) VALUES ($1,'Std','STD') RETURNING id`, o.ID).Scan(&cat); err != nil {
			t.Fatal(err)
		}
		if err := pool.QueryRow(ctx, `INSERT INTO tax_rates (organization_id, tax_category_id, name, code, rate) VALUES ($1,$2,$3,$3,10) RETURNING id`, o.ID, cat, code).Scan(&rate); err != nil {
			t.Fatal(err)
		}
		return rate
	}
	ownRate, foreignRate := mkRate(owner, "OWN"), mkRate(other, "FOREIGN")

	post := func(rates ...uuid.UUID) *httptest.ResponseRecorder {
		items := make([]map[string]any, 0, len(rates))
		for _, r := range rates {
			items = append(items, map[string]any{"tax_rate_id": r})
		}
		var buf bytes.Buffer
		_ = json.NewEncoder(&buf).Encode(map[string]any{"name": "G", "code": "G", "rates": items})
		req := httptest.NewRequest(http.MethodPost, "/groups", &buf)
		id := owner.Identity()
		id.IsSuperadmin = true
		req = req.WithContext(authctx.WithIdentity(req.Context(), id))
		rr := httptest.NewRecorder()
		router.ServeHTTP(rr, req)
		return rr
	}

	if rr := post(ownRate, foreignRate); rr.Code != http.StatusUnprocessableEntity {
		t.Fatalf("foreign rate: want 422, got %d %s", rr.Code, rr.Body.String())
	}
	var groups, items int
	_ = pool.QueryRow(ctx, `SELECT COUNT(*) FROM tax_groups WHERE organization_id = $1`, owner.ID).Scan(&groups)
	_ = pool.QueryRow(ctx, `SELECT COUNT(*) FROM tax_group_items tgi JOIN tax_groups g ON g.id = tgi.tax_group_id WHERE g.organization_id = $1`, owner.ID).Scan(&items)
	if groups != 0 || items != 0 {
		t.Fatalf("refused request left %d groups and %d items", groups, items)
	}
	if rr := post(ownRate); rr.Code != http.StatusCreated {
		t.Fatalf("own rate: want 201, got %d %s", rr.Code, rr.Body.String())
	}
}
