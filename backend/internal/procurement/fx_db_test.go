package procurement

import (
	"context"
	"net/http"
	"testing"

	"github.com/invostar/invostar/internal/testdb"
	"github.com/shopspring/decimal"
)

func TestVendorBillFXGainPostgres(t *testing.T) {
	pool := testdb.NewPool(t)
	org := testdb.NewOrg(t, pool)
	router := NewHandler(pool).Routes()
	vID := org.NewVendor(t)

	// Create EUR vendor bill of 100 EUR @ 1.200000 (120.00 base AP).
	rr := doJSON(t, router, http.MethodPost, "/vendor-bills", map[string]any{
		"vendor_id":     vID,
		"total_amount":  100,
		"currency_code": "EUR",
		"exchange_rate": 1.20,
	}, org)
	if rr.Code != http.StatusCreated {
		t.Fatalf("create EUR vendor bill: %d %s", rr.Code, rr.Body.String())
	}
	billID := dataOf(t, rr)["id"].(string)

	// Pay 100 EUR @ 1.10 -> paid 110.00 base vs 120.00 booked -> +10.00 FX Gain (4080).
	rr = doJSON(t, router, http.MethodPost, "/vendor-bills/"+billID+"/payments", map[string]any{
		"amount":         100,
		"payment_method": "bank_transfer",
		"exchange_rate":  1.10,
	}, org)
	if rr.Code != http.StatusOK {
		t.Fatalf("pay EUR vendor bill: %d %s", rr.Code, rr.Body.String())
	}

	var gainSum, fxCol decimal.Decimal
	ctx := context.Background()
	if err := pool.QueryRow(ctx, `
		SELECT COALESCE(SUM(jl.credit - jl.debit), 0)
		FROM journal_lines jl
		JOIN journal_entries je ON je.id = jl.journal_entry_id
		JOIN accounts a ON a.id = jl.account_id
		WHERE je.organization_id = $1 AND a.account_number = '4080'
	`, org.ID).Scan(&gainSum); err != nil || !gainSum.Equal(decimal.NewFromInt(10)) {
		t.Errorf("FX Gain (4080): got %s err=%v (want 10)", gainSum, err)
	}
	if err := pool.QueryRow(ctx, `SELECT realized_fx_gain_loss FROM vendor_bill_payments WHERE vendor_bill_id = $1`, billID).Scan(&fxCol); err != nil || !fxCol.Equal(decimal.NewFromInt(10)) {
		t.Errorf("realized_fx_gain_loss column: got %s err=%v (want 10)", fxCol, err)
	}
}
