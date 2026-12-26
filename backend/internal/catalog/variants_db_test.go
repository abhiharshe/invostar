package catalog_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/invostar/invostar/internal/catalog"
	"github.com/invostar/invostar/internal/testdb"
	"github.com/invostar/invostar/pkg/authctx"
)

type variantProduct struct {
	Data struct {
		Variants []struct {
			ID         string            `json:"id"`
			SKU        string            `json:"sku"`
			Name       string            `json:"variant_name"`
			Attributes map[string]string `json:"attributes"`
			Barcodes   []string          `json:"barcodes"`
			Inactive   bool              `json:"inactive"`
		} `json:"variants"`
	} `json:"data"`
	Error struct {
		Code string `json:"code"`
	} `json:"error"`
}

func TestProductVariantsPostgres(t *testing.T) {
	pool := testdb.NewPool(t)
	org := testdb.NewOrg(t, pool)
	other := testdb.NewOrg(t, pool)
	router := catalog.NewHandler(pool, nil).Routes()

	defaultID, _ := org.NewVariant(t, "TSHIRT")
	var productID string
	if err := pool.QueryRow(context.Background(), `SELECT product_id FROM product_variants WHERE id = $1`, defaultID).Scan(&productID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(context.Background(), `UPDATE product_variants SET variant_name = 'Standard' WHERE id = $1`, defaultID); err != nil {
		t.Fatal(err)
	}

	call := func(o testdb.Org, method, path, body string) (int, variantProduct) {
		t.Helper()
		id := o.Identity()
		id.IsSuperadmin = true
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		rr := httptest.NewRecorder()
		router.ServeHTTP(rr, req.WithContext(authctx.WithIdentity(req.Context(), id)))
		var out variantProduct
		if err := json.Unmarshal(rr.Body.Bytes(), &out); err != nil {
			t.Fatalf("%s %s: %v: %s", method, path, err, rr.Body.String())
		}
		return rr.Code, out
	}

	base := "/products/" + productID + "/variants"
	create := `{"replace_default":true,"variants":[
		{"sku":"TSHIRT-RED-M","variant_name":"Red / M","attributes":{"Colour":"Red","Size":"M"},"retail_price":"10","barcode":"5000000000017"},
		{"sku":"TSHIRT-RED-L","variant_name":"Red / L","attributes":{"Colour":"Red","Size":"L"},"retail_price":"11"}]}`

	if code, _ := call(other, http.MethodPost, base, create); code != http.StatusNotFound {
		t.Fatalf("another organization added variants: %d", code)
	}
	code, out := call(org, http.MethodPost, base, create)
	if code != http.StatusCreated || len(out.Data.Variants) != 3 {
		t.Fatalf("create: %d %+v", code, out)
	}
	v := out.Data.Variants
	if v[0].SKU != "TSHIRT-RED-M" || v[1].SKU != "TSHIRT-RED-L" || v[0].Attributes["Size"] != "M" || len(v[0].Barcodes) != 1 {
		t.Fatalf("order, attributes or barcode wrong: %+v", v)
	}
	if !v[2].Inactive {
		t.Fatalf("the Standard variant should be deactivated: %+v", v[2])
	}

	// Conflicts save nothing.
	for body, want := range map[string]string{
		`{"variants":[{"sku":"X1","variant_name":"Red / M","attributes":{"Colour":"Red","Size":"M"}}]}`:                "DUPLICATE_VARIANT",
		`{"variants":[{"sku":"TSHIRT-RED-M","variant_name":"Blue","attributes":{"Colour":"Blue"}}]}`:                   "DUPLICATE_SKU",
		`{"variants":[{"sku":"X2","variant_name":"Green"},{"sku":"X3","variant_name":"G","barcode":"5000000000017"}]}`: "DUPLICATE_BARCODE",
	} {
		if code, out := call(org, http.MethodPost, base, body); code != http.StatusConflict || out.Error.Code != want {
			t.Fatalf("want %s, got %d %s", want, code, out.Error.Code)
		}
	}
	var count int
	if err := pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM product_variants WHERE product_id = $1`, productID).Scan(&count); err != nil || count != 3 {
		t.Fatalf("a failed request left variants behind: %d %v", count, err)
	}

	m, l := v[0].ID, v[1].ID
	if _, err := pool.Exec(context.Background(),
		`INSERT INTO stock_levels (organization_id, warehouse_id, variant_id, quantity_on_hand) VALUES ($1,$2,$3,5)`,
		org.ID, org.WarehouseID, m); err != nil {
		t.Fatal(err)
	}
	if code, out := call(org, http.MethodDelete, base+"/"+m, ""); code != http.StatusConflict || out.Error.Code != "VARIANT_HAS_STOCK" {
		t.Fatalf("deactivated a variant with stock: %d %s", code, out.Error.Code)
	}
	if code, _ := call(other, http.MethodPut, base+"/"+l, `{"retail_price":"1"}`); code != http.StatusNotFound {
		t.Fatalf("another organization edited a variant: %d", code)
	}
	if code, out := call(org, http.MethodPut, base+"/"+l, `{"barcodes":["5000000000024"]}`); code != http.StatusOK {
		t.Fatalf("edit: %d %+v", code, out)
	}
	if code, _ := call(org, http.MethodGet, "/barcode/5000000000024", ""); code != http.StatusOK {
		t.Fatalf("new barcode does not scan: %d", code)
	}
	if code, _ := call(org, http.MethodDelete, base+"/"+l, ""); code != http.StatusOK {
		t.Fatalf("deactivate: %d", code)
	}
	if code, _ := call(org, http.MethodGet, "/barcode/5000000000024", ""); code != http.StatusNotFound {
		t.Fatalf("an inactive variant still scans: %d", code)
	}
	if _, err := pool.Exec(context.Background(), `DELETE FROM stock_levels WHERE variant_id = $1`, m); err != nil {
		t.Fatal(err)
	}
	if code, out := call(org, http.MethodDelete, base+"/"+m, ""); code != http.StatusConflict || out.Error.Code != "LAST_VARIANT" {
		t.Fatalf("deactivated the last variant: %d %s", code, out.Error.Code)
	}
}
