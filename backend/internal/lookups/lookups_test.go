package lookups

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/invostar/invostar/internal/testdb"
	"github.com/invostar/invostar/pkg/authctx"
	"github.com/invostar/invostar/pkg/rbac"
	"github.com/invostar/invostar/pkg/rbac/rbactest"
	"github.com/invostar/invostar/pkg/response"
)

// Spelled out rather than derived from resources, so loosening a permission fails here.
func TestRoutePermissions(t *testing.T) {
	rbactest.Routes{
		Gated: map[string][]string{
			"GET /products":        {rbac.CatalogProductView},
			"GET /variants":        {rbac.CatalogProductView},
			"GET /customers":       {rbac.CrmCustomerView},
			"GET /vendors":         {rbac.ProcurementVendorView},
			"GET /roles":           {rbac.RbacRoleManage, rbac.RbacUserManage},
			"GET /assignees":       {rbac.TicketsTicketView},
			"GET /tax-categories":  {rbac.TaxRateView},
			"GET /tax-groups":      {rbac.TaxRateView},
			"GET /accounts":        {rbac.AccountingJournalView},
			"GET /fiscal-years":    {rbac.AccountingReportFinancial},
			"GET /invoices":        {rbac.InvoicingInvoiceView},
			"GET /purchase-orders": {rbac.ProcurementPoView},
		},
		Open: []string{"GET /categories", "GET /brands", "GET /uoms", "GET /branches", "GET /warehouses", "GET /registers", "GET /promotions"},
	}.Check(t, NewHandler(nil).Routes())
}

func TestBuildQueryRejectsBadInput(t *testing.T) {
	byName := map[string]resource{}
	for _, r := range resources {
		byName[r.name] = r
	}
	for _, tc := range []struct{ resource, query string }{
		{"customers", "ids=nope"},
		{"customers", "codes=X"}, // customers have no code
		{"warehouses", "branch_id=nope"},
		{"warehouses", "exclude=nope"},
		{"warehouses", "ids=" + strings.Repeat(uuid.NewString()+",", maxKeys+1)},
	} {
		params, _ := url.ParseQuery(tc.query)
		if _, err := buildQuery(byName[tc.resource], uuid.New(), params); err == nil {
			t.Errorf("%s?%.40s: accepted, want an error", tc.resource, tc.query)
		}
	}
	q, err := buildQuery(byName["customers"], uuid.New(), url.Values{"per_page": {"9999"}, "page": {"-3"}})
	if err != nil || q.perPage != maxPerPage || q.page != 1 {
		t.Errorf("page %d per_page %d err %v, want 1, %d, nil", q.page, q.perPage, err, maxPerPage)
	}
}

func get(t *testing.T, h http.Handler, org testdb.Org, path string) (int, []Option, response.Meta) {
	t.Helper()
	id := org.Identity()
	id.IsSuperadmin = true
	req := httptest.NewRequest(http.MethodGet, path, nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req.WithContext(authctx.WithIdentity(req.Context(), id)))
	var body struct {
		Data []Option      `json:"data"`
		Meta response.Meta `json:"meta"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	return rec.Code, body.Data, body.Meta
}

func TestLookupsPostgres(t *testing.T) {
	pool := testdb.NewPool(t)
	org, other := testdb.NewOrg(t, pool), testdb.NewOrg(t, pool)
	h := NewHandler(pool).Routes()
	ctx := context.Background()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}

	// Every resource's SQL runs in each mode, whatever rows exist.
	for _, res := range resources {
		paths := []string{"?q=a+b", "?ids=" + uuid.NewString(), "?exclude=" + uuid.NewString()}
		if res.code != "" {
			paths = append(paths, "?codes=X")
		}
		for name, f := range res.filters {
			paths = append(paths, "?"+name+"="+map[filterKind]string{uuidFilter: uuid.NewString(), listFilter: "a,b", flagFilter: "true"}[f.kind])
		}
		for _, p := range paths {
			if code, _, _ := get(t, h, org, "/"+res.name+p); code != http.StatusOK {
				t.Errorf("/%s%s: status %d", res.name, p, code)
			}
		}
	}

	for i := 1; i <= 25; i++ {
		exec(`INSERT INTO customers (organization_id, name, phone, tax_id) VALUES ($1,$2,$3,'GST-1')`, org.ID, fmt.Sprintf("Acme %02d", i), fmt.Sprintf("555-%02d", i))
	}
	exec(`INSERT INTO customers (organization_id, name) VALUES ($1,'100% Cotton')`, org.ID)
	exec(`INSERT INTO customers (organization_id, name, is_active) VALUES ($1,'Acme Closed',FALSE)`, org.ID)
	foreign := other.NewCustomer(t)

	t.Run("pages do not overlap and cover everything", func(t *testing.T) {
		seen := map[uuid.UUID]bool{}
		for page := 1; page <= 3; page++ {
			_, opts, meta := get(t, h, org, fmt.Sprintf("/customers?q=acme&per_page=10&page=%d", page))
			if meta.Total != 25 || meta.TotalPages != 3 {
				t.Fatalf("meta %+v, want 25 rows on 3 pages", meta)
			}
			for _, o := range opts {
				seen[o.ID] = true
			}
		}
		if len(seen) != 25 {
			t.Errorf("saw %d distinct customers, want 25", len(seen))
		}
	})
	t.Run("search matches every word, in any field, literally", func(t *testing.T) {
		for q, want := range map[string]int{"acme+555-07": 1, "GST-1+07": 1, "acme+zzz": 0, "%25": 1, "_": 0} {
			if _, opts, _ := get(t, h, org, "/customers?q="+q); len(opts) != want {
				t.Errorf("q=%s: %d results, want %d", q, len(opts), want)
			}
		}
	})
	t.Run("another organization is never visible", func(t *testing.T) {
		if _, opts, _ := get(t, h, org, "/customers?q=Test"); len(opts) != 0 {
			t.Errorf("search returned %v", opts)
		}
		if _, opts, _ := get(t, h, org, "/customers?ids="+foreign.String()); len(opts) != 0 {
			t.Errorf("ids resolved a foreign customer: %v", opts)
		}
	})
	t.Run("inactive records resolve but are not offered", func(t *testing.T) {
		if _, opts, _ := get(t, h, org, "/customers?q=closed"); len(opts) != 0 {
			t.Errorf("offered %v", opts)
		}
		var id uuid.UUID
		if err := pool.QueryRow(ctx, `SELECT id FROM customers WHERE organization_id=$1 AND NOT is_active`, org.ID).Scan(&id); err != nil {
			t.Fatal(err)
		}
		if _, opts, _ := get(t, h, org, "/customers?ids="+id.String()); len(opts) != 1 || opts[0].Label != "Acme Closed" {
			t.Errorf("resolved %v", opts)
		}
	})
	t.Run("exclude, filters and codes", func(t *testing.T) {
		if _, opts, _ := get(t, h, org, "/warehouses?exclude="+org.WarehouseID.String()); len(opts) != 0 {
			t.Errorf("exclude kept %v", opts)
		}
		if _, opts, _ := get(t, h, org, "/warehouses?branch_id="+org.BranchID.String()); len(opts) != 0 {
			t.Errorf("the warehouse has no branch, got %v", opts)
		}
		_, opts, _ := get(t, h, org, "/accounts?codes=1010")
		if len(opts) != 1 || opts[0].Code != "1010" {
			t.Errorf("codes=1010 gave %v", opts)
		}
		_, opts, _ = get(t, h, org, "/accounts?type=liability&per_page=50")
		if len(opts) == 0 {
			t.Error("no liability accounts")
		}
		for _, o := range opts {
			if o.Sublabel != "liability" {
				t.Errorf("type=liability returned %s (%s)", o.Label, o.Sublabel)
			}
		}
	})
	t.Run("variants carry what order lines need", func(t *testing.T) {
		variantID, uomID := org.NewVariant(t, "RED-1")
		exec(`UPDATE product_variants SET cost_price = 12.5 WHERE id = $1`, variantID)
		exec(`INSERT INTO barcodes (organization_id, variant_id, barcode) VALUES ($1,$2,'890123')`, org.ID, variantID)
		_, opts, _ := get(t, h, org, "/variants?q=890123")
		if len(opts) != 1 || opts[0].ID != variantID {
			t.Fatalf("barcode search gave %v", opts)
		}
		var d struct {
			SKU     string            `json:"sku"`
			UOMID   uuid.UUID         `json:"uom_id"`
			UOMCode string            `json:"uom_code"`
			Cost    string            `json:"cost_price"`
			Units   []json.RawMessage `json:"units"`
		}
		if err := json.Unmarshal(opts[0].Data, &d); err != nil {
			t.Fatal(err)
		}
		if d.SKU != "RED-1" || d.UOMID != uomID || d.UOMCode != "PCS" || d.Cost != "12.5000" || d.Units == nil {
			t.Errorf("data %+v", d)
		}
	})
}
