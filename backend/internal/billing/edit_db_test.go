package billing

import (
	"context"
	"net/http"
	"testing"

	"github.com/invostar/invostar/internal/accounting"
	"github.com/invostar/invostar/internal/testdb"
	"github.com/shopspring/decimal"
)

// editBody is the invoice from f.issue (5 x 50 at 5% tax) with a new quantity and price.
func (f *billingFixture) editBody(qty, price int64) CreateInvoiceRequest {
	return CreateInvoiceRequest{
		WarehouseID: f.warehouse, CustomerID: f.customerID, PaymentTermsDays: 30, Notes: "edited",
		Items: []CreateInvoiceLineItem{{
			VariantID: f.variantID, SKU: "SKU-1", ProductName: "Item", UOMID: f.uomID, UOMCode: "PCS",
			UOMConversionFactor: decimal.NewFromInt(1), Quantity: decimal.NewFromInt(qty),
			UnitPrice: decimal.NewFromInt(price), TaxRatePercent: decimal.NewFromInt(5),
		}},
	}
}

func (f *billingFixture) edit(t *testing.T, invID string, body CreateInvoiceRequest) (int, string) {
	t.Helper()
	rr := f.call(t, http.MethodPut, "/invoices/"+invID, body)
	if rr.Code == http.StatusOK {
		return rr.Code, ""
	}
	return rr.Code, errCode(t, rr)
}

func TestEditInvoiceRebooksJournalsAndStock(t *testing.T) {
	f := newBillingFixture(t)
	f.exec(t, `UPDATE product_variants SET cost_price = 20 WHERE id = $1`, f.variantID)
	invID := f.issue(t) // 5 x 50, total 262.50, stock 995

	if code, e := f.edit(t, invID, f.editBody(3, 60)); code != http.StatusOK { // 180 + 9 tax = 189
		t.Fatalf("edit: %d %s", code, e)
	}

	var total, balance, tax decimal.Decimal
	var notes string
	var status string
	if err := f.pool.QueryRow(context.Background(), `SELECT total_amount, balance_due, tax_amount, notes, status FROM invoices WHERE id=$1`, invID).
		Scan(&total, &balance, &tax, &notes, &status); err != nil {
		t.Fatal(err)
	}
	if !total.Equal(decimal.NewFromInt(189)) || !balance.Equal(total) || !tax.Equal(decimal.NewFromInt(9)) || notes != "edited" || status != "issued" {
		t.Fatalf("invoice = total %s balance %s tax %s notes %q status %s", total, balance, tax, notes, status)
	}
	var lines int
	var qty decimal.Decimal
	if err := f.pool.QueryRow(context.Background(), `SELECT COUNT(*), COALESCE(SUM(quantity),0) FROM invoice_items WHERE invoice_id=$1`, invID).Scan(&lines, &qty); err != nil {
		t.Fatal(err)
	}
	if lines != 1 || !qty.Equal(decimal.NewFromInt(3)) {
		t.Fatalf("lines = %d qty %s", lines, qty)
	}
	f.wantOnHand(t, f.variantID, 997)

	// What the ledger holds now is exactly the new invoice, and nothing is left from the old one.
	net := f.netByAccount(t, invID)
	want := map[string]string{
		accounting.AcctReceivable:      "189",
		accounting.AcctB2BRevenue:      "-180",
		accounting.AcctSalesTaxPayable: "-9",
		accounting.AcctCOGS:            "60",
		accounting.AcctInventory:       "-60",
	}
	for acct, w := range want {
		if !net[acct].Equal(decimal.RequireFromString(w)) {
			t.Errorf("account %s nets to %s, want %s", acct, net[acct], w)
		}
	}
	if n := f.count(t, `SELECT COUNT(*) FROM audit_logs WHERE organization_id=$1 AND action='invoice.edit' AND resource_id=$2`, f.orgID, invID); n != 1 {
		t.Fatalf("audit rows = %d", n)
	}

	// A void after an edit reverses the edited invoice, not the original one.
	if code, e := f.void(t, invID); code != http.StatusOK {
		t.Fatalf("void after edit: %d %s", code, e)
	}
	for acct, n := range f.netByAccount(t, invID) {
		if !n.IsZero() {
			t.Errorf("account %s nets to %s after edit then void", acct, n)
		}
	}
	f.wantOnHand(t, f.variantID, 1000)

	if code, e := f.edit(t, invID, f.editBody(1, 10)); code != http.StatusConflict || e != "ALREADY_CANCELLED" {
		t.Fatalf("edit of void invoice: %d %s", code, e)
	}
}

func TestEditInvoiceRefusals(t *testing.T) {
	f := newBillingFixture(t)

	// Every refusal leaves the invoice, its lines, the ledger and the stock exactly as they were.
	refused := func(t *testing.T, invID string, body CreateInvoiceRequest, wantStatus int, wantCode string) {
		t.Helper()
		entries, ledgerRows := f.entryCount(t), f.count(t, `SELECT COUNT(*) FROM stock_ledger_entries WHERE organization_id=$1`, f.orgID)
		onHand := f.onHand(t, f.variantID)
		var totalBefore decimal.Decimal
		if err := f.pool.QueryRow(context.Background(), `SELECT total_amount FROM invoices WHERE id=$1`, invID).Scan(&totalBefore); err != nil {
			t.Fatal(err)
		}
		if code, e := f.edit(t, invID, body); code != wantStatus || e != wantCode {
			t.Fatalf("want %d %s, got %d %s", wantStatus, wantCode, code, e)
		}
		var total decimal.Decimal
		var qty decimal.Decimal
		if err := f.pool.QueryRow(context.Background(), `SELECT i.total_amount, (SELECT SUM(quantity) FROM invoice_items WHERE invoice_id=i.id) FROM invoices i WHERE i.id=$1`, invID).Scan(&total, &qty); err != nil {
			t.Fatal(err)
		}
		if !total.Equal(totalBefore) || !qty.Equal(decimal.NewFromInt(5)) {
			t.Fatalf("invoice changed: total %s qty %s", total, qty)
		}
		if n := f.entryCount(t); n != entries {
			t.Fatalf("journals written: %d -> %d", entries, n)
		}
		if n := f.count(t, `SELECT COUNT(*) FROM stock_ledger_entries WHERE organization_id=$1`, f.orgID); n != ledgerRows {
			t.Fatalf("stock ledger rows: %d -> %d", ledgerRows, n)
		}
		if got := f.onHand(t, f.variantID); !got.Equal(onHand) {
			t.Fatalf("on hand %s -> %s", onHand, got)
		}
	}

	t.Run("part paid", func(t *testing.T) {
		invID := f.issue(t)
		if rr := f.call(t, http.MethodPost, "/invoices/"+invID+"/payments", RecordPaymentRequest{Amount: decimal.NewFromInt(10), PaymentMethod: "cash"}); rr.Code != http.StatusOK {
			t.Fatalf("payment: %d %s", rr.Code, rr.Body.String())
		}
		refused(t, invID, f.editBody(3, 60), http.StatusConflict, "HAS_PAYMENTS")
	})

	t.Run("credit noted", func(t *testing.T) {
		invID := f.issue(t)
		if rr := f.creditNote(t, invID, CreateCreditNoteRequest{Reason: "x", Amount: decimal.NewFromInt(10)}); rr.Code != http.StatusCreated {
			t.Fatalf("credit note: %d %s", rr.Code, rr.Body.String())
		}
		refused(t, invID, f.editBody(3, 60), http.StatusConflict, "HAS_CREDIT_NOTES")
	})

	t.Run("stock short for the new quantity", func(t *testing.T) {
		invID := f.issue(t)
		refused(t, invID, f.editBody(5000, 50), http.StatusConflict, "INSUFFICIENT_STOCK")
	})

	t.Run("no lines and bad quantity", func(t *testing.T) {
		invID := f.issue(t)
		empty := f.editBody(1, 1)
		empty.Items = nil
		refused(t, invID, empty, http.StatusBadRequest, "EMPTY_ITEMS")
		refused(t, invID, f.editBody(0, 50), http.StatusBadRequest, "INVALID_QUANTITY")
	})

	t.Run("other organization", func(t *testing.T) {
		invID := f.issue(t)
		other := testdb.NewOrg(t, f.pool)
		rr := f.callAs(t, other.ID, http.MethodPut, "/invoices/"+invID, f.editBody(3, 60))
		if rr.Code != http.StatusNotFound {
			t.Fatalf("want 404, got %d %s", rr.Code, rr.Body.String())
		}
	})

	t.Run("closed period", func(t *testing.T) {
		invID := f.issue(t)
		ctx := context.Background()
		var fy string
		if err := f.pool.QueryRow(ctx, `INSERT INTO fiscal_years (organization_id, name, code, start_date, end_date, status)
			VALUES ($1,'NOW','NOW',CURRENT_DATE - 30, CURRENT_DATE + 30,'open') RETURNING id`, f.orgID).Scan(&fy); err != nil {
			t.Fatal(err)
		}
		if _, err := f.pool.Exec(ctx, `INSERT INTO fiscal_periods (organization_id, fiscal_year_id, period_number, name, start_date, end_date, status)
			VALUES ($1,$2,1,'closed',CURRENT_DATE - 30, CURRENT_DATE + 30,'hard_closed')`, f.orgID, fy); err != nil {
			t.Fatal(err)
		}
		refused(t, invID, f.editBody(3, 60), http.StatusConflict, "PERIOD_CLOSED")
	})
}
