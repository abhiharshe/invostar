package settings_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/invostar/invostar/internal/settings"
	"github.com/invostar/invostar/internal/testdb"
	"github.com/invostar/invostar/pkg/authctx"
)

func TestPrimaryBranchAndWarehouseProtectedPostgres(t *testing.T) {
	pool := testdb.NewPool(t)
	org := testdb.NewOrg(t, pool)
	other := testdb.NewOrg(t, pool)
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
	want := func(rr *httptest.ResponseRecorder, code int, what string) {
		t.Helper()
		if rr.Code != code {
			t.Fatalf("%s: want %d, got %d %s", what, code, rr.Code, rr.Body.String())
		}
	}

	for _, c := range []struct{ table, path, id string }{
		{"branches", "/branches/", org.BranchID.String()},
		{"warehouses", "/warehouses/", org.WarehouseID.String()},
	} {
		want(call(org, http.MethodDelete, c.path+c.id, nil), http.StatusConflict, c.table+" delete main")
		want(call(org, http.MethodPut, c.path+c.id, map[string]any{"name": "X", "is_active": false}), http.StatusConflict, c.table+" deactivate main")
		// An omitted is_active decodes as false and must not slip through.
		want(call(org, http.MethodPut, c.path+c.id, map[string]any{"name": "X"}), http.StatusConflict, c.table+" update without is_active")
		want(call(org, http.MethodPut, c.path+c.id, map[string]any{"name": "Renamed", "is_active": true}), http.StatusOK, c.table+" rename main")
		want(call(other, http.MethodDelete, c.path+c.id, nil), http.StatusNotFound, c.table+" cross-tenant delete")

		var name string
		var active, primary bool
		if err := pool.QueryRow(context.Background(), `SELECT name, is_active, is_primary FROM `+c.table+` WHERE id = $1 AND organization_id = $2`,
			c.id, org.ID).Scan(&name, &active, &primary); err != nil || name != "Renamed" || !active || !primary {
			t.Fatalf("%s: main row = %q active=%v primary=%v err=%v", c.table, name, active, primary, err)
		}

		rr := call(org, http.MethodPost, "/"+c.table, map[string]any{"name": "Second", "code": "SEC"})
		want(rr, http.StatusCreated, c.table+" create second")
		var env struct {
			Data struct {
				ID string `json:"id"`
			} `json:"data"`
		}
		if err := json.Unmarshal(rr.Body.Bytes(), &env); err != nil {
			t.Fatal(err)
		}
		want(call(org, http.MethodDelete, c.path+env.Data.ID, nil), http.StatusOK, c.table+" deactivate second")
	}
}
