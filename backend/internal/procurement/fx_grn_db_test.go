package procurement

import (
	"context"
	"net/http"
	"testing"

	"github.com/invostar/invostar/internal/testdb"
	"github.com/shopspring/decimal"
)

func TestForeignCurrencyPurchaseBalancesInBaseCurrency(t *testing.T) {
	pool := testdb.NewPool(t)
	org := testdb.NewOrg(t, pool)
	router := NewHandler(pool).Routes()
	vendor := org.NewVendor(t)
	variant, uom := org.NewVariant(t, "FX-GRN")
	ctx := context.Background()

	call := func(method, path string, body any, want int) map[string]any {
		t.Helper()
		rr := doJSON(t, router, method, path, body, org)
		if rr.Code != want {
			t.Fatalf("%s %s: %d, want %d: %s", method, path, rr.Code, want, rr.Body.String())
		}
		if want >= 400 {
			return nil
		}
		return dataOf(t, rr)
	}
	balance := func(account string) decimal.Decimal {
		t.Helper()
		var n decimal.Decimal
		if err := pool.QueryRow(ctx, `SELECT COALESCE(SUM(l.debit-l.credit),0) FROM journal_lines l
			JOIN journal_entries e ON e.id=l.journal_entry_id JOIN accounts a ON a.id=l.account_id
			WHERE e.organization_id=$1 AND a.account_number=$2`, org.ID, account).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	want := func(account, amount string) {
		t.Helper()
		if got := balance(account); !got.Equal(decimal.RequireFromString(amount)) {
			t.Errorf("account %s = %s, want %s", account, got, amount)
		}
	}

	po := call(http.MethodPost, "/purchase-orders", map[string]any{
		"vendor_id": vendor, "warehouse_id": org.WarehouseID, "currency_code": "EUR", "exchange_rate": 2,
		"items": []map[string]any{{"variant_id": variant, "uom_id": uom, "uom_conversion_factor": 1, "quantity_ordered": 10, "unit_cost": 10}},
	}, http.StatusCreated)
	poID := po["id"].(string)
	call(http.MethodPost, "/purchase-orders/"+poID+"/grn", map[string]any{}, http.StatusCreated)

	// 100 EUR of goods at 2.0 is 200 in base currency.
	want("1300", "200")
	want("2010", "-200")
	var cost decimal.Decimal
	if err := pool.QueryRow(ctx, `SELECT unit_cost FROM stock_batches WHERE organization_id=$1`, org.ID).Scan(&cost); err != nil {
		t.Fatal(err)
	}
	if !cost.Equal(decimal.NewFromInt(20)) {
		t.Errorf("batch unit cost = %s, want 20", cost)
	}

	call(http.MethodPost, "/vendor-bills", map[string]any{
		"vendor_id": vendor, "purchase_order_id": poID, "total_amount": 100, "currency_code": "USD", "exchange_rate": 1,
	}, http.StatusUnprocessableEntity)

	// Billed at 2.5: the 50 difference is an FX loss, and AP rises to 250.
	bill := call(http.MethodPost, "/vendor-bills", map[string]any{
		"vendor_id": vendor, "purchase_order_id": poID, "total_amount": 100, "exchange_rate": 2.5,
	}, http.StatusCreated)
	if bill["currency_code"] != "EUR" {
		t.Errorf("bill currency = %v, want EUR from the PO", bill["currency_code"])
	}
	billID := bill["id"].(string)
	want("2010", "-250")
	want("6040", "50")

	call(http.MethodPost, "/vendor-bills/"+billID+"/debit-notes", map[string]any{"total_amount": 10, "reason": "damaged", "allocate_to_bill": true}, http.StatusCreated)
	want("2010", "-225")
	want("1300", "175")

	call(http.MethodPost, "/vendor-bills/"+billID+"/payments", map[string]any{"amount": 90, "payment_method": "bank_transfer"}, http.StatusOK)
	want("2010", "0")
}

func TestDraftPOEditKeepsCurrencyChanges(t *testing.T) {
	pool := testdb.NewPool(t)
	org := testdb.NewOrg(t, pool)
	router := NewHandler(pool).Routes()
	vendor := org.NewVendor(t)
	variant, uom := org.NewVariant(t, "FX-PO")
	body := map[string]any{
		"vendor_id": vendor, "warehouse_id": org.WarehouseID, "status": "draft",
		"items": []map[string]any{{"variant_id": variant, "uom_id": uom, "quantity_ordered": 1, "unit_cost": 10}},
	}
	rr := doJSON(t, router, http.MethodPost, "/purchase-orders", body, org)
	if rr.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rr.Code, rr.Body.String())
	}
	id := dataOf(t, rr)["id"].(string)
	body["currency_code"], body["exchange_rate"] = "EUR", 2
	if rr = doJSON(t, router, http.MethodPut, "/purchase-orders/"+id, body, org); rr.Code != http.StatusOK {
		t.Fatalf("edit: %d %s", rr.Code, rr.Body.String())
	}
	var cur string
	if err := pool.QueryRow(context.Background(), `SELECT currency_code FROM purchase_orders WHERE id=$1`, id).Scan(&cur); err != nil {
		t.Fatal(err)
	}
	if cur != "EUR" {
		t.Errorf("currency = %s, want EUR", cur)
	}
}
