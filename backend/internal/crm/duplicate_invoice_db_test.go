package crm

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

func (f *quoteFixture) stock(qty int) {
	f.t.Helper()
	if _, err := f.pool.Exec(context.Background(), `INSERT INTO stock_levels (organization_id, warehouse_id, variant_id, quantity_on_hand)
		VALUES ($1,$2,$3,$4)`, f.org.ID, f.org.WarehouseID, f.vari, qty); err != nil {
		f.t.Fatal(err)
	}
}

func (f *quoteFixture) invoiceCount() int {
	f.t.Helper()
	var n int
	if err := f.pool.QueryRow(context.Background(), `SELECT count(*) FROM invoices WHERE organization_id=$1`, f.org.ID).Scan(&n); err != nil {
		f.t.Fatal(err)
	}
	return n
}

func (f *quoteFixture) proforma(qid uuid.UUID, customer uuid.UUID) (int, json.RawMessage) {
	return f.call(f.org, http.MethodPost, "/proforma", map[string]any{
		"branch_id": f.org.BranchID, "customer_id": customer, "quotation_id": qid, "total_amount": 1,
	})
}

func TestAQuotationIsNeverInvoicedTwice(t *testing.T) {
	f := newQuoteFixture(t)
	f.stock(10)
	qid := f.create(f.line("2", "100"))

	if code, data := f.proforma(qid, f.org.NewCustomer(t)); code != http.StatusUnprocessableEntity {
		t.Errorf("proforma for another customer: %d %s", code, data)
	}
	code, data := f.proforma(qid, f.cust)
	if code != http.StatusCreated {
		t.Fatalf("proforma: %d %s", code, data)
	}
	var pi ProformaInvoice
	if err := json.Unmarshal(data, &pi); err != nil {
		t.Fatal(err)
	}
	// Amounts come from the quotation, not the request.
	if !pi.TotalAmount.Equal(decimal.NewFromInt(195)) {
		t.Errorf("proforma total = %s, want 195", pi.TotalAmount)
	}
	if code, data := f.proforma(qid, f.cust); code != http.StatusConflict {
		t.Errorf("second proforma: %d %s", code, data)
	}
	if code, data := f.call(f.org, http.MethodPost, "/quotations/"+qid.String()+"/convert-invoice", nil); code != http.StatusConflict {
		t.Errorf("convert-invoice after proforma: %d %s", code, data)
	}
	if code, data := f.call(f.org, http.MethodPost, "/proforma/"+pi.ID.String()+"/finalize", nil); code != http.StatusOK {
		t.Fatalf("finalize: %d %s", code, data)
	}
	if n := f.invoiceCount(); n != 1 {
		t.Errorf("invoices = %d, want 1", n)
	}
}

func TestConvertInvoiceEndpointRunsOnce(t *testing.T) {
	f := newQuoteFixture(t)
	f.stock(10)
	qid := f.create(f.line("2", "100"))
	path := "/quotations/" + qid.String() + "/convert-invoice"
	if code, data := f.call(f.org, http.MethodPost, path, nil); code != http.StatusCreated && code != http.StatusOK {
		t.Fatalf("convert: %d %s", code, data)
	}
	if code, data := f.call(f.org, http.MethodPost, path, nil); code != http.StatusConflict {
		t.Errorf("second convert: %d %s", code, data)
	}
	if code, data := f.proforma(qid, f.cust); code != http.StatusConflict {
		t.Errorf("proforma after convert: %d %s", code, data)
	}
	if n := f.invoiceCount(); n != 1 {
		t.Errorf("invoices = %d, want 1", n)
	}
}

func TestForeignCurrencyQuotationKeepsItsRateThroughProforma(t *testing.T) {
	f := newQuoteFixture(t)
	ctx := context.Background()
	f.stock(10)
	qid := f.create(f.line("2", "100")) // 195
	if _, err := f.pool.Exec(ctx, `UPDATE quotations SET currency_code='EUR', exchange_rate=2 WHERE id=$1`, qid); err != nil {
		t.Fatal(err)
	}
	_, data := f.call(f.org, http.MethodPost, "/quotations/"+qid.String()+"/convert-proforma", nil)
	var pi ProformaInvoice
	if err := json.Unmarshal(data, &pi); err != nil {
		t.Fatal(err)
	}
	base := "/proforma/" + pi.ID.String()
	if code, data := f.call(f.org, http.MethodPost, base+"/advance-payment", map[string]any{"amount": 50, "payment_method": "cash"}); code != http.StatusOK {
		t.Fatalf("advance: %d %s", code, data)
	}
	if code, data := f.call(f.org, http.MethodPost, base+"/finalize", nil); code != http.StatusOK {
		t.Fatalf("finalize: %d %s", code, data)
	}
	var cur string
	var rate, ar decimal.Decimal
	if err := f.pool.QueryRow(ctx, `SELECT currency_code, exchange_rate FROM invoices WHERE organization_id=$1`, f.org.ID).Scan(&cur, &rate); err != nil {
		t.Fatal(err)
	}
	if cur != "EUR" || !rate.Equal(decimal.NewFromInt(2)) {
		t.Errorf("invoice currency = %s @ %s, want EUR @ 2", cur, rate)
	}
	if err := f.pool.QueryRow(ctx, `SELECT COALESCE(SUM(l.debit-l.credit),0) FROM journal_lines l
		JOIN journal_entries e ON e.id=l.journal_entry_id JOIN accounts a ON a.id=l.account_id
		WHERE e.organization_id=$1 AND a.account_number='1200'`, f.org.ID).Scan(&ar); err != nil {
		t.Fatal(err)
	}
	if !ar.Equal(decimal.NewFromInt(290)) { // (195 - 50) * 2
		t.Errorf("AR = %s, want 290", ar)
	}
}
