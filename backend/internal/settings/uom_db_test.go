package settings_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/invostar/invostar/internal/settings"
	"github.com/invostar/invostar/internal/testdb"
	"github.com/invostar/invostar/pkg/authctx"
)

func TestUOMCRUDPostgres(t *testing.T) {
	pool := testdb.NewPool(t)
	org := testdb.NewOrg(t, pool)
	other := testdb.NewOrg(t, pool)
	ctx := context.Background()
	router := settings.NewHandler(pool, nil).Routes()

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

	rr := call(org, http.MethodPost, "/uoms", map[string]any{"category_name": "Weight", "name": "Kilogram", "symbol": "kg", "is_base_unit": true, "conversion_rate": 1, "decimal_places": 3})
	if rr.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rr.Code, rr.Body.String())
	}
	var created struct{ ID string }
	_ = json.Unmarshal(rr.Body.Bytes(), &struct {
		Data *struct{ ID string } `json:"data"`
	}{&created})
	if created.ID == "" {
		var env struct {
			Data struct {
				ID string `json:"id"`
			} `json:"data"`
		}
		_ = json.Unmarshal(rr.Body.Bytes(), &env)
		created.ID = env.Data.ID
	}
	if _, err := uuid.Parse(created.ID); err != nil {
		t.Fatalf("no id in %s", rr.Body.String())
	}

	if rr := call(org, http.MethodGet, "/uoms", nil); rr.Code != http.StatusOK || !bytes.Contains(rr.Body.Bytes(), []byte(`"kg"`)) {
		t.Fatalf("list: %d %s", rr.Code, rr.Body.String())
	}
	if rr := call(org, http.MethodPost, "/uoms", map[string]any{"category_name": "Weight", "name": "Dup", "symbol": "kg"}); rr.Code != http.StatusConflict {
		t.Fatalf("duplicate symbol: %d", rr.Code)
	}

	upd := map[string]any{"name": "Kilo", "symbol": "kgs", "is_base_unit": true, "conversion_rate": 1, "decimal_places": 2, "is_discrete": false}
	if rr := call(org, http.MethodPut, "/uoms/"+created.ID, upd); rr.Code != http.StatusOK {
		t.Fatalf("update: %d %s", rr.Code, rr.Body.String())
	}
	var name string
	if err := pool.QueryRow(ctx, `SELECT name FROM uoms WHERE id=$1`, created.ID).Scan(&name); err != nil || name != "Kilo" {
		t.Fatalf("name = %q err=%v", name, err)
	}

	// Cross-tenant: 404 and nothing changes.
	upd["name"] = "hijack"
	if rr := call(other, http.MethodPut, "/uoms/"+created.ID, upd); rr.Code != http.StatusNotFound {
		t.Fatalf("cross-tenant update: %d", rr.Code)
	}
	if rr := call(other, http.MethodDelete, "/uoms/"+created.ID, nil); rr.Code != http.StatusNotFound {
		t.Fatalf("cross-tenant delete: %d", rr.Code)
	}
	if err := pool.QueryRow(ctx, `SELECT name FROM uoms WHERE id=$1`, created.ID).Scan(&name); err != nil || name != "Kilo" {
		t.Fatalf("other tenant changed/removed the unit: %q %v", name, err)
	}

	// A unit used by a product is refused with 409; an unused one deletes.
	_, usedUOM := org.NewVariant(t, "UOM-SKU-1")
	if rr := call(org, http.MethodDelete, "/uoms/"+usedUOM.String(), nil); rr.Code != http.StatusConflict {
		t.Fatalf("in-use delete: %d %s", rr.Code, rr.Body.String())
	}
	if rr := call(org, http.MethodDelete, "/uoms/"+created.ID, nil); rr.Code != http.StatusOK {
		t.Fatalf("free delete: %d %s", rr.Code, rr.Body.String())
	}
}
