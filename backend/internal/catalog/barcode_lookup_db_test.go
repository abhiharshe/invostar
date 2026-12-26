package catalog_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/invostar/invostar/internal/catalog"
	"github.com/invostar/invostar/internal/testdb"
	"github.com/invostar/invostar/pkg/authctx"
)

// A product the branch has never stocked still scans, with zero available.
func TestBarcodeLookupWithoutBranchStockPostgres(t *testing.T) {
	pool := testdb.NewPool(t)
	org := testdb.NewOrg(t, pool)
	other := testdb.NewOrg(t, pool)
	router := catalog.NewHandler(pool, nil).Routes()

	variant, _ := org.NewVariant(t, "UNSTOCKED-1")
	variantID := variant.String()
	if _, err := pool.Exec(context.Background(),
		`INSERT INTO barcodes (organization_id, variant_id, barcode, barcode_type) VALUES ($1,$2,'4006381333931','EAN13')`,
		org.ID, variant); err != nil {
		t.Fatalf("seed barcode: %v", err)
	}

	lookup := func(o testdb.Org) *httptest.ResponseRecorder {
		id := o.Identity()
		id.IsSuperadmin = true
		id.BranchID = &o.BranchID
		req := httptest.NewRequest(http.MethodGet, "/barcode/4006381333931", nil)
		rr := httptest.NewRecorder()
		router.ServeHTTP(rr, req.WithContext(authctx.WithIdentity(req.Context(), id)))
		return rr
	}

	rr := lookup(org)
	var out struct {
		Data struct {
			VariantID string `json:"variant_id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &out); err != nil || rr.Code != http.StatusOK || out.Data.VariantID != variantID {
		t.Fatalf("lookup: %d %s", rr.Code, rr.Body.String())
	}
	if rr := lookup(other); rr.Code != http.StatusNotFound {
		t.Fatalf("another organization resolved the barcode: %d", rr.Code)
	}
}
