package catalog

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/invostar/invostar/internal/testdb"
	"github.com/invostar/invostar/pkg/authctx"
)

func TestProductListTaxRatePostgres(t *testing.T) {
	pool := testdb.NewPool(t)
	org := testdb.NewOrg(t, pool)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	mustExec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("seeding: %v", err)
		}
	}
	uomCategory, uomID, taxCategory := uuid.New(), uuid.New(), uuid.New()
	mustExec(`INSERT INTO uom_categories (id, organization_id, name) VALUES ($1, $2, 'Count')`, uomCategory, org.ID)
	mustExec(`INSERT INTO uoms (id, organization_id, category_id, name, code, is_base_for_category) VALUES ($1, $2, $3, 'Piece', 'PCS', TRUE)`, uomID, org.ID, uomCategory)
	mustExec(`INSERT INTO tax_categories (id, organization_id, name, code) VALUES ($1, $2, 'VAT 15', 'VAT15')`, taxCategory, org.ID)
	mustExec(`INSERT INTO tax_rates (organization_id, tax_category_id, name, code, rate) VALUES ($1, $2, 'VAT', 'VAT', 15)`, org.ID, taxCategory)
	mustExec(`INSERT INTO products (organization_id, name, base_uom_id, tax_category_id) VALUES ($1, 'Taxed', $2, $3)`, org.ID, uomID, taxCategory)
	mustExec(`INSERT INTO products (organization_id, name, base_uom_id) VALUES ($1, 'Uncategorised', $2)`, org.ID, uomID)

	id := org.Identity()
	id.IsSuperadmin = true
	req := httptest.NewRequest(http.MethodGet, "/products", nil)
	rec := httptest.NewRecorder()
	NewHandler(pool, nil, authctx.StaticIdentityMiddleware(id)).Routes().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body.String())
	}

	var body struct {
		Data []struct {
			Name    string  `json:"name"`
			TaxRate *string `json:"tax_rate"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decoding: %v", err)
	}
	got := map[string]string{}
	for _, p := range body.Data {
		got[p.Name] = "unset"
		if p.TaxRate != nil {
			got[p.Name] = *p.TaxRate
		}
	}
	if got["Taxed"] != "15" || got["Uncategorised"] != "unset" {
		t.Fatalf("tax rates = %v", got)
	}
}
