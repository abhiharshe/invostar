package billing

import (
	"context"
	"net/http"
	"testing"

	"github.com/invostar/invostar/internal/accounting"
	"github.com/invostar/invostar/internal/testdb"
	"github.com/shopspring/decimal"
)

func (f *billingFixture) void(t *testing.T, invID string) (int, string) {
	t.Helper()
	rr := f.call(t, http.MethodPost, "/invoices/"+invID+"/cancel", nil)
	if rr.Code == http.StatusOK {
		return rr.Code, ""
	}
	return rr.Code, errCode(t, rr)
}

func (f *billingFixture) invoiceState(t *testing.T, invID string) (status string, balance decimal.Decimal) {
	t.Helper()
	if err := f.pool.QueryRow(context.Background(), `SELECT status, balance_due FROM invoices WHERE id=$1`, invID).Scan(&status, &balance); err != nil {
		t.Fatal(err)
	}
	return
}

func (f *billingFixture) entryCount(t *testing.T) int {
	t.Helper()
	return f.count(t, `SELECT COUNT(*) FROM journal_entries WHERE organization_id=$1`, f.orgID)
}

// netByAccount sums debit - credit over every entry that references the invoice.
func (f *billingFixture) netByAccount(t *testing.T, invID string) map[string]decimal.Decimal {
	t.Helper()
	net := map[string]decimal.Decimal{}
	for _, ref := range []string{"invoice", "invoice_cogs", "invoice_cancel", "invoice_cogs_cancel", "invoice_edit", "invoice_cogs_edit"} {
		for _, l := range f.journalFor(t, ref, invID) {
			net[l.acct] = net[l.acct].Add(l.debit).Sub(l.credit)
		}
	}
	return net
}

func TestCancelInvoiceReversesItsJournals(t *testing.T) {
	f := newBillingFixture(t)
	if _, err := f.pool.Exec(context.Background(), `UPDATE product_variants SET cost_price = 20 WHERE id = $1`, f.variantID); err != nil {
		t.Fatal(err)
	}
	invID := f.issue(t)
	// A later cost change must not change what gets reversed.
	if _, err := f.pool.Exec(context.Background(), `UPDATE product_variants SET cost_price = 35 WHERE id = $1`, f.variantID); err != nil {
		t.Fatal(err)
	}

	if code, e := f.void(t, invID); code != http.StatusOK {
		t.Fatalf("void: %d %s", code, e)
	}
	status, balance := f.invoiceState(t, invID)
	if status != "cancelled" || !balance.IsZero() {
		t.Fatalf("status=%s balance=%s", status, balance)
	}
	wantLines(t, f.journalFor(t, "invoice_cancel", invID), map[string][2]string{
		accounting.AcctB2BRevenue:      {"250", "0"},
		accounting.AcctSalesTaxPayable: {"12.50", "0"},
		accounting.AcctReceivable:      {"0", "262.50"},
	})
	wantLines(t, f.journalFor(t, "invoice_cogs_cancel", invID), map[string][2]string{
		accounting.AcctInventory: {"100", "0"},
		accounting.AcctCOGS:      {"0", "100"},
	})
	for acct, net := range f.netByAccount(t, invID) {
		if !net.IsZero() {
			t.Errorf("account %s nets to %s after void", acct, net)
		}
	}
	if n := f.count(t, `SELECT COUNT(*) FROM audit_logs WHERE organization_id=$1 AND action='invoice.cancel' AND resource_id=$2`, f.orgID, invID); n != 1 {
		t.Fatalf("audit rows = %d", n)
	}

	entries := f.entryCount(t)
	if code, e := f.void(t, invID); code != http.StatusConflict || e != "ALREADY_CANCELLED" {
		t.Fatalf("second void: %d %s", code, e)
	}
	if n := f.entryCount(t); n != entries {
		t.Fatalf("second void posted journals: %d -> %d", entries, n)
	}

	rr := f.call(t, http.MethodPost, "/invoices/"+invID+"/payments", RecordPaymentRequest{Amount: decimal.NewFromInt(10), PaymentMethod: "cash"})
	if rr.Code != http.StatusConflict || errCode(t, rr) != "INVOICE_CANCELLED" {
		t.Fatalf("payment on void invoice: %d %s", rr.Code, rr.Body.String())
	}
	rr = f.creditNote(t, invID, CreateCreditNoteRequest{Reason: "x", Amount: decimal.NewFromInt(10)})
	if rr.Code != http.StatusConflict || errCode(t, rr) != "INVOICE_CANCELLED" {
		t.Fatalf("credit note on void invoice: %d %s", rr.Code, rr.Body.String())
	}
}

func TestCancelInvoiceRefusals(t *testing.T) {
	f := newBillingFixture(t)

	refused := func(t *testing.T, invID string, orgStatus int, want string) {
		t.Helper()
		entries := f.entryCount(t)
		before, _ := f.invoiceState(t, invID)
		if code, e := f.void(t, invID); code != orgStatus || e != want {
			t.Fatalf("want %d %s, got %d %s", orgStatus, want, code, e)
		}
		if after, _ := f.invoiceState(t, invID); after != before {
			t.Fatalf("status changed %s -> %s", before, after)
		}
		if n := f.entryCount(t); n != entries {
			t.Fatalf("journals written: %d -> %d", entries, n)
		}
	}

	t.Run("part paid", func(t *testing.T) {
		invID := f.issue(t)
		rr := f.call(t, http.MethodPost, "/invoices/"+invID+"/payments", RecordPaymentRequest{Amount: decimal.NewFromInt(10), PaymentMethod: "cash"})
		if rr.Code != http.StatusOK {
			t.Fatalf("payment: %d %s", rr.Code, rr.Body.String())
		}
		refused(t, invID, http.StatusConflict, "HAS_PAYMENTS")
	})

	t.Run("credit noted", func(t *testing.T) {
		invID := f.issue(t)
		if rr := f.creditNote(t, invID, CreateCreditNoteRequest{Reason: "x", Amount: decimal.NewFromInt(10)}); rr.Code != http.StatusCreated {
			t.Fatalf("credit note: %d %s", rr.Code, rr.Body.String())
		}
		refused(t, invID, http.StatusConflict, "HAS_CREDIT_NOTES")
	})

	t.Run("other organization", func(t *testing.T) {
		invID := f.issue(t)
		other := testdb.NewOrg(t, f.pool)
		rr := f.callAs(t, other.ID, http.MethodPost, "/invoices/"+invID+"/cancel", nil)
		if rr.Code != http.StatusNotFound {
			t.Fatalf("want 404, got %d %s", rr.Code, rr.Body.String())
		}
		if status, _ := f.invoiceState(t, invID); status != "issued" {
			t.Fatalf("status = %s", status)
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
		refused(t, invID, http.StatusConflict, "PERIOD_CLOSED")
	})
}
