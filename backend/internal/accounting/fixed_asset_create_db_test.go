package accounting_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/invostar/invostar/internal/accounting"
	"github.com/invostar/invostar/internal/testdb"
	"github.com/invostar/invostar/pkg/authctx"
)

func TestCreateFixedAssetPostgres(t *testing.T) {
	pool := testdb.NewPool(t)
	org := testdb.NewOrg(t, pool)
	other := testdb.NewOrg(t, pool)
	ctx := context.Background()
	router := accounting.NewHandler(pool).Routes()

	post := func(o testdb.Org, body any) *httptest.ResponseRecorder {
		var buf bytes.Buffer
		_ = json.NewEncoder(&buf).Encode(body)
		req := httptest.NewRequest(http.MethodPost, "/fixed-assets", &buf)
		id := o.Identity()
		id.IsSuperadmin = true
		req = req.WithContext(authctx.WithIdentity(req.Context(), id))
		rr := httptest.NewRecorder()
		router.ServeHTTP(rr, req)
		return rr
	}

	assetAcc := org.AccountID(t, accounting.AcctAccumDepreciation) // an asset-type account in the standard chart
	bank := org.AccountID(t, accounting.AcctBank)
	base := func() map[string]any {
		return map[string]any{
			"asset_code": "FA-1", "name": "Delivery Van", "category": "vehicles", "purchase_date": "2026-03-01",
			"purchase_cost": "12000.50", "salvage_value": "1000", "useful_life_months": 60,
			"asset_account_id": assetAcc.String(),
		}
	}
	countEntries := func() int {
		var n int
		_ = pool.QueryRow(ctx, `SELECT COUNT(*) FROM journal_entries WHERE organization_id=$1 AND reference_type='asset_acquisition'`, org.ID).Scan(&n)
		return n
	}

	// Without a funding account: registered, no journal.
	rr := post(org, base())
	if rr.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rr.Code, rr.Body.String())
	}
	if countEntries() != 0 || !bytes.Contains(rr.Body.Bytes(), []byte(`"acquisition_posted":false`)) {
		t.Fatalf("unfunded asset must not post a journal: %s", rr.Body.String())
	}
	// Duplicate code -> 409.
	if rr := post(org, base()); rr.Code != http.StatusConflict {
		t.Fatalf("duplicate code: %d", rr.Code)
	}

	// With funding: asset row + balanced Dr asset / Cr bank for the cost.
	b := base()
	b["asset_code"], b["funding_account_id"] = "FA-2", bank.String()
	if rr := post(org, b); rr.Code != http.StatusCreated {
		t.Fatalf("funded create: %d %s", rr.Code, rr.Body.String())
	}
	var dr, cr string
	if err := pool.QueryRow(ctx, `
		SELECT COALESCE(SUM(l.debit),0)::text, COALESCE(SUM(l.credit),0)::text
		FROM journal_entries je JOIN journal_lines l ON l.journal_entry_id = je.id
		WHERE je.organization_id=$1 AND je.reference_type='asset_acquisition'`, org.ID).Scan(&dr, &cr); err != nil {
		t.Fatal(err)
	}
	if dr != "12000.50" || cr != "12000.50" {
		t.Fatalf("acquisition journal dr=%s cr=%s", dr, cr)
	}

	// A foreign tenant's account is refused and nothing is written (atomic).
	foreign := other.AccountID(t, accounting.AcctBank)
	b = base()
	b["asset_code"], b["funding_account_id"] = "FA-3", foreign.String()
	if rr := post(org, b); rr.Code != http.StatusUnprocessableEntity {
		t.Fatalf("foreign funding account: %d", rr.Code)
	}
	b = base()
	b["asset_code"], b["asset_account_id"] = "FA-4", other.AccountID(t, accounting.AcctAccumDepreciation).String()
	if rr := post(org, b); rr.Code != http.StatusUnprocessableEntity {
		t.Fatalf("foreign asset account: %d", rr.Code)
	}
	var n int
	_ = pool.QueryRow(ctx, `SELECT COUNT(*) FROM fixed_assets WHERE organization_id=$1`, org.ID).Scan(&n)
	if n != 2 {
		t.Fatalf("fixed assets = %d, want 2", n)
	}

	// Non-asset account as cost account and bad numbers are refused.
	b = base()
	b["asset_code"], b["asset_account_id"] = "FA-5", org.AccountID(t, accounting.AcctPayable).String()
	if rr := post(org, b); rr.Code != http.StatusUnprocessableEntity {
		t.Fatalf("liability as asset account: %d", rr.Code)
	}
	b = base()
	b["asset_code"], b["salvage_value"] = "FA-6", "99999"
	if rr := post(org, b); rr.Code != http.StatusBadRequest {
		t.Fatalf("salvage > cost: %d", rr.Code)
	}
}
