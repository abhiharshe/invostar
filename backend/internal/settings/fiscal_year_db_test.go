package settings_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/invostar/invostar/internal/settings"
	"github.com/invostar/invostar/internal/testdb"
	"github.com/invostar/invostar/pkg/authctx"
)

func TestFiscalYearCreateAndListPostgres(t *testing.T) {
	pool := testdb.NewPool(t)
	org := testdb.NewOrg(t, pool)
	other := testdb.NewOrg(t, pool)
	router := settings.NewHandler(pool, nil).Routes()

	call := func(o testdb.Org, method string, body any) *httptest.ResponseRecorder {
		var buf bytes.Buffer
		if body != nil {
			_ = json.NewEncoder(&buf).Encode(body)
		}
		req := httptest.NewRequest(method, "/fiscal-years", &buf)
		id := o.Identity()
		id.IsSuperadmin = true
		req = req.WithContext(authctx.WithIdentity(req.Context(), id))
		rr := httptest.NewRecorder()
		router.ServeHTTP(rr, req)
		return rr
	}
	create := func(o testdb.Org, name, start, end string, code int) {
		t.Helper()
		rr := call(o, http.MethodPost, map[string]string{"name": name, "start_date": start, "end_date": end})
		if rr.Code != code {
			t.Fatalf("create %q %s..%s: want %d, got %d %s", name, start, end, code, rr.Code, rr.Body.String())
		}
	}

	create(org, "FY 2026", "2026-01-01", "2026-12-31", http.StatusCreated)
	create(org, "FY 2027-28", "2027-04-01", "2028-03-31", http.StatusCreated)
	create(org, "Overlap", "2026-07-01", "2027-06-30", http.StatusConflict)
	create(org, "Short", "2030-01-01", "2030-06-30", http.StatusUnprocessableEntity)
	create(org, "  ", "2031-01-01", "2031-12-31", http.StatusUnprocessableEntity)
	create(other, "FY 2026", "2026-01-01", "2026-12-31", http.StatusCreated)

	rr := call(org, http.MethodGet, nil)
	var out struct {
		Data []struct {
			Name     string `json:"name"`
			IsClosed bool   `json:"is_closed"`
			Periods  []struct {
				Status string `json:"status"`
			} `json:"periods"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &out); err != nil || rr.Code != http.StatusOK {
		t.Fatalf("list: %d %v %s", rr.Code, err, rr.Body.String())
	}
	if len(out.Data) != 2 || out.Data[0].Name != "FY 2027-28" || out.Data[0].IsClosed || len(out.Data[0].Periods) != 12 {
		t.Fatalf("list returned: %+v", out.Data)
	}
}

func TestPeriodsOfAClosedYearCannotBeChanged(t *testing.T) {
	pool := testdb.NewPool(t)
	org, other := testdb.NewOrg(t, pool), testdb.NewOrg(t, pool)
	router := settings.NewHandler(pool, nil).Routes()
	ctx := context.Background()
	period := func(year, status string) (id string) {
		t.Helper()
		if err := pool.QueryRow(ctx, `
			WITH y AS (INSERT INTO fiscal_years (organization_id, name, code, start_date, end_date, status)
				VALUES ($1, $2::text, $2::text, ($2::text || '-01-01')::date, ($2::text || '-12-31')::date, $3) RETURNING id)
			INSERT INTO fiscal_periods (organization_id, fiscal_year_id, period_number, name, start_date, end_date, status)
			SELECT $1, id, 1, 'January', ($2::text || '-01-01')::date, ($2::text || '-01-31')::date, 'hard_closed' FROM y RETURNING id`,
			org.ID, year, status).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	check := func(o testdb.Org, id string, code int, wantStatus string) {
		t.Helper()
		req := httptest.NewRequest(http.MethodPatch, "/fiscal-periods/"+id+"/lock", strings.NewReader(`{"status":"open"}`))
		identity := o.Identity()
		identity.IsSuperadmin = true
		rr := httptest.NewRecorder()
		router.ServeHTTP(rr, req.WithContext(authctx.WithIdentity(req.Context(), identity)))
		var status string
		if err := pool.QueryRow(ctx, `SELECT status FROM fiscal_periods WHERE id = $1`, id).Scan(&status); err != nil {
			t.Fatal(err)
		}
		if rr.Code != code || status != wantStatus {
			t.Errorf("got %d and period %q, want %d and %q: %s", rr.Code, status, code, wantStatus, rr.Body.String())
		}
	}
	closed, open := period("2020", "closed"), period("2021", "open")
	check(org, closed, http.StatusConflict, "hard_closed")
	check(other, open, http.StatusNotFound, "hard_closed")
	check(org, open, http.StatusOK, "open")
}
