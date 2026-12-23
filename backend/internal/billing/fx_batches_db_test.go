package billing

import (
	"context"
	"net/http"
	"testing"

	"github.com/shopspring/decimal"
)

func (f *billingFixture) eurInvoice(t *testing.T) string {
	t.Helper()
	id := f.invoice(t) // 262.50
	rr := f.call(t, http.MethodPut, "/invoices/"+id, CreateInvoiceRequest{
		BranchID: f.branchID, WarehouseID: f.warehouse, CustomerID: f.customerID, CurrencyCode: "EUR", ExchangeRate: dec("2"),
		Items: []CreateInvoiceLineItem{{VariantID: f.variantID, UOMID: f.uomID, UOMConversionFactor: dec("1"), Quantity: dec("1"), UnitPrice: dec("100")}},
	})
	if rr.Code != http.StatusOK {
		t.Fatalf("make EUR invoice: %d %s", rr.Code, rr.Body.String())
	}
	return id
}

func (f *billingFixture) account(t *testing.T, number string) decimal.Decimal {
	t.Helper()
	var n decimal.Decimal
	if err := f.pool.QueryRow(context.Background(), `SELECT COALESCE(SUM(l.debit-l.credit),0) FROM journal_lines l
		JOIN journal_entries e ON e.id=l.journal_entry_id JOIN accounts a ON a.id=l.account_id
		WHERE e.organization_id=$1 AND a.account_number=$2`, f.orgID, number).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestForeignCurrencyCreditNotesAndStoreCredit(t *testing.T) {
	f := newBillingFixture(t)
	first := f.eurInvoice(t) // 100 EUR = 200 base

	rr := f.creditNote(t, first, CreateCreditNoteRequest{Reason: "Goodwill", Amount: dec("60"), SettlementMode: "store_credit"})
	if rr.Code != http.StatusCreated {
		t.Fatalf("credit note: %d %s", rr.Code, rr.Body.String())
	}
	if got := f.account(t, "1200"); !got.Equal(dec("80")) { // 200 - 60*2
		t.Errorf("AR after credit = %s, want 80", got)
	}
	if got := f.storeCredit(t); !got.Equal(dec("120")) { // store credit is base currency
		t.Errorf("store credit = %s, want 120", got)
	}

	second := f.eurInvoice(t)
	rr = f.call(t, http.MethodPost, "/invoices/"+second+"/payments", RecordPaymentRequest{Amount: dec("40"), PaymentMethod: "store_credit"})
	if rr.Code != http.StatusOK {
		t.Fatalf("spend: %d %s", rr.Code, rr.Body.String())
	}
	if got := f.storeCredit(t); !got.Equal(dec("40")) { // 120 - 40*2
		t.Errorf("store credit after spend = %s, want 40", got)
	}

	rr = f.creditNote(t, second, CreateCreditNoteRequest{Reason: "Refund", Amount: dec("100"), SettlementMode: "refund", RefundMethod: "cash"})
	if rr.Code != http.StatusCreated {
		t.Fatalf("refund: %d %s", rr.Code, rr.Body.String())
	}
	if got := f.account(t, "1010"); !got.Equal(dec("-80")) { // 40 EUR paid back at 2
		t.Errorf("cash after refund = %s, want -80", got)
	}
}

func TestVoidAndRestockReturnGoodsToTheirBatch(t *testing.T) {
	f := newBillingFixture(t)
	ctx := context.Background()
	if _, err := f.pool.Exec(ctx, `INSERT INTO stock_batches (organization_id, warehouse_id, variant_id, batch_number, expiry_date, quantity_on_hand)
		VALUES ($1,$2,$3,'LOT-A',CURRENT_DATE+30,8)`, f.orgID, f.warehouse, f.variantID); err != nil {
		t.Fatal(err)
	}
	lot := func(want string) {
		t.Helper()
		var q decimal.Decimal
		if err := f.pool.QueryRow(ctx, `SELECT quantity_on_hand FROM stock_batches WHERE organization_id=$1 AND batch_number='LOT-A'`, f.orgID).Scan(&q); err != nil {
			t.Fatal(err)
		}
		if !q.Equal(dec(want)) {
			t.Errorf("LOT-A = %s, want %s", q, want)
		}
	}

	id := f.invoice(t) // 5 units
	lot("3")
	if rr := f.creditNote(t, id, CreateCreditNoteRequest{Reason: "Return", Items: f.lines("2", "50", "restock")}); rr.Code != http.StatusCreated {
		t.Fatalf("credit note: %d %s", rr.Code, rr.Body.String())
	}
	lot("5")

	other := f.invoice(t) // takes 5 again
	lot("0")
	if rr := f.call(t, http.MethodPost, "/invoices/"+other+"/cancel", map[string]any{"reason": "mistake"}); rr.Code != http.StatusOK {
		t.Fatalf("cancel: %d %s", rr.Code, rr.Body.String())
	}
	lot("5")
}
