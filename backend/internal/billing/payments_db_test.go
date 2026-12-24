package billing

import (
	"context"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/invostar/invostar/internal/accounting"
	"github.com/invostar/invostar/internal/testdb"
	"github.com/shopspring/decimal"
)

type alloc struct {
	InvoiceID string `json:"invoice_id"`
	Amount    string `json:"amount"`
}

func (f *billingFixture) allocate(t *testing.T, customer uuid.UUID, allocs ...alloc) (int, string) {
	t.Helper()
	rr := f.call(t, http.MethodPost, "/payments/allocate", map[string]any{
		"customer_id": customer, "payment_method": "bank_transfer", "reference_code": "WIRE-1", "allocations": allocs,
	})
	if rr.Code == http.StatusOK {
		return rr.Code, ""
	}
	return rr.Code, errCode(t, rr)
}

func (f *billingFixture) invoicePaid(t *testing.T, invID string) (paid, balance decimal.Decimal, status string) {
	t.Helper()
	if err := f.pool.QueryRow(context.Background(), `SELECT paid_amount, balance_due, status FROM invoices WHERE id=$1`, invID).Scan(&paid, &balance, &status); err != nil {
		t.Fatal(err)
	}
	return
}

func TestAllocatePaymentAcrossInvoices(t *testing.T) {
	f := newBillingFixture(t)
	a, b := f.issue(t), f.issue(t) // 262.50 each

	if code, e := f.allocate(t, f.customerID, alloc{a, "262.50"}, alloc{b, "100"}); code != http.StatusOK {
		t.Fatalf("allocate: %d %s", code, e)
	}
	if paid, bal, st := f.invoicePaid(t, a); !paid.Equal(decimal.RequireFromString("262.50")) || !bal.IsZero() || st != "paid" {
		t.Fatalf("invoice a: paid %s balance %s %s", paid, bal, st)
	}
	if paid, bal, st := f.invoicePaid(t, b); !paid.Equal(decimal.NewFromInt(100)) || !bal.Equal(decimal.RequireFromString("162.50")) || st != "partially_paid" {
		t.Fatalf("invoice b: paid %s balance %s %s", paid, bal, st)
	}
	if n := f.count(t, `SELECT COUNT(*) FROM invoice_payments WHERE organization_id=$1 AND reference_code='WIRE-1'`, f.orgID); n != 2 {
		t.Fatalf("payment rows = %d", n)
	}
	// Bank received 362.50 and receivables fell by the same amount.
	var bank, ar decimal.Decimal
	if err := f.pool.QueryRow(context.Background(), `
		SELECT COALESCE(SUM(CASE WHEN a.account_number=$2 THEN jl.debit-jl.credit END),0),
		       COALESCE(SUM(CASE WHEN a.account_number=$3 THEN jl.credit-jl.debit END),0)
		FROM journal_entries je JOIN journal_lines jl ON jl.journal_entry_id=je.id JOIN accounts a ON a.id=jl.account_id
		WHERE je.organization_id=$1 AND je.reference_type='payment'`, f.orgID, accounting.AcctBank, accounting.AcctReceivable).Scan(&bank, &ar); err != nil {
		t.Fatal(err)
	}
	if want := decimal.RequireFromString("362.50"); !bank.Equal(want) || !ar.Equal(want) {
		t.Fatalf("bank %s, receivable credit %s, want %s", bank, ar, want)
	}
}

func TestAllocatePaymentIsAllOrNothing(t *testing.T) {
	f := newBillingFixture(t)
	a, b := f.issue(t), f.issue(t)

	var other uuid.UUID
	if err := f.pool.QueryRow(context.Background(), `INSERT INTO customers (organization_id, name) VALUES ($1,'Other') RETURNING id`, f.orgID).Scan(&other); err != nil {
		t.Fatal(err)
	}
	cancelled := f.issue(t)
	if code, e := f.void(t, cancelled); code != http.StatusOK {
		t.Fatalf("void: %d %s", code, e)
	}

	refused := func(t *testing.T, customer uuid.UUID, wantStatus int, wantCode string, allocs ...alloc) {
		t.Helper()
		payments, entries := f.count(t, `SELECT COUNT(*) FROM invoice_payments WHERE organization_id=$1`, f.orgID), f.entryCount(t)
		if code, e := f.allocate(t, customer, allocs...); code != wantStatus || e != wantCode {
			t.Fatalf("want %d %s, got %d %s", wantStatus, wantCode, code, e)
		}
		if n := f.count(t, `SELECT COUNT(*) FROM invoice_payments WHERE organization_id=$1`, f.orgID); n != payments {
			t.Fatalf("payments written: %d -> %d", payments, n)
		}
		if n := f.entryCount(t); n != entries {
			t.Fatalf("journals written: %d -> %d", entries, n)
		}
		for _, id := range []string{a, b} {
			if paid, _, st := f.invoicePaid(t, id); !paid.IsZero() || st != "issued" {
				t.Fatalf("invoice %s changed: paid %s %s", id, paid, st)
			}
		}
	}

	// The second invoice cannot take its share, so the first must not keep its payment either.
	refused(t, f.customerID, http.StatusBadRequest, "EXCEEDS_BALANCE", alloc{a, "100"}, alloc{b, "9999"})
	refused(t, f.customerID, http.StatusBadRequest, "DUPLICATE_INVOICE", alloc{a, "10"}, alloc{a, "10"})
	refused(t, f.customerID, http.StatusBadRequest, "INVALID_AMOUNT", alloc{a, "10"}, alloc{b, "0"})
	refused(t, f.customerID, http.StatusBadRequest, "EMPTY_ALLOCATIONS")
	refused(t, other, http.StatusUnprocessableEntity, "CUSTOMER_MISMATCH", alloc{a, "10"})
	refused(t, f.customerID, http.StatusConflict, "INVOICE_CANCELLED", alloc{a, "10"}, alloc{cancelled, "10"})
	refused(t, f.customerID, http.StatusNotFound, "NOT_FOUND", alloc{a, "10"}, alloc{uuid.NewString(), "10"})

	otherOrg := testdb.NewOrg(t, f.pool)
	rr := f.callAs(t, otherOrg.ID, http.MethodPost, "/payments/allocate", map[string]any{
		"customer_id": f.customerID, "payment_method": "cash", "allocations": []alloc{{a, "10"}},
	})
	if rr.Code != http.StatusNotFound {
		t.Fatalf("other organization: want 404, got %d %s", rr.Code, rr.Body.String())
	}
}
