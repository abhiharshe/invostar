package accounting_test

import (
	"context"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/invostar/invostar/internal/accounting"
	"github.com/invostar/invostar/internal/testdb"
	"github.com/shopspring/decimal"
)

// External test package: testdb imports accounting, so these tests cannot live in package accounting.

func d(s string) decimal.Decimal { return decimal.RequireFromString(s) }

func TestBuildSaleReturnLines(t *testing.T) {
	ar, rev, tax := uuid.New(), uuid.New(), uuid.New()
	lines, err := accounting.BuildSaleReturnLines(ar, rev, tax, d("105"), d("5"))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := accounting.NewService().ValidateBalanced(lines); err != nil {
		t.Fatalf("not balanced: %v", err)
	}
	got := map[uuid.UUID][2]string{}
	for _, l := range lines {
		got[l.AccountID] = [2]string{l.Debit.String(), l.Credit.String()}
	}
	want := map[uuid.UUID][2]string{ar: {"0", "105"}, rev: {"100", "0"}, tax: {"5", "0"}}
	if len(got) != 3 || got[ar] != want[ar] || got[rev] != want[rev] || got[tax] != want[tax] {
		t.Fatalf("got %v want %v", got, want)
	}

	if _, err := accounting.BuildSaleReturnLines(ar, rev, tax, d("0"), d("0")); err == nil {
		t.Fatal("zero total must be rejected")
	}
	if _, err := accounting.BuildSaleReturnLines(ar, rev, uuid.Nil, d("10"), d("1")); err == nil {
		t.Fatal("tax without a tax account must be rejected")
	}
}

func TestPostSaleReturnTx_PostsBalancedReversal(t *testing.T) {
	tx, org := testdb.NewTx(t)
	ctx := context.Background()
	ref := uuid.New()

	entry, err := accounting.NewService().PostSaleReturnTx(ctx, tx, org.ID, "credit_note", ref, "return", &org.BranchID,
		accounting.AcctReceivable, accounting.AcctB2BRevenue, d("105"), d("5"))
	if err != nil || entry == nil {
		t.Fatalf("entry=%v err=%v", entry, err)
	}
	rows, err := tx.Query(ctx, `
		SELECT a.account_number, jl.debit, jl.credit FROM journal_lines jl
		JOIN journal_entries je ON je.id = jl.journal_entry_id JOIN accounts a ON a.id = jl.account_id
		WHERE je.organization_id=$1 AND je.reference_id=$2`, org.ID, ref)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	got := map[string][2]string{}
	var dr, cr decimal.Decimal
	for rows.Next() {
		var n string
		var debit, credit decimal.Decimal
		if err := rows.Scan(&n, &debit, &credit); err != nil {
			t.Fatal(err)
		}
		got[n] = [2]string{debit.String(), credit.String()}
		dr, cr = dr.Add(debit), cr.Add(credit)
	}
	if !dr.Equal(cr) || !dr.Equal(d("105")) {
		t.Fatalf("debit %s credit %s", dr, cr)
	}
	if got[accounting.AcctReceivable] != [2]string{"0", "105"} || got[accounting.AcctB2BRevenue] != [2]string{"100", "0"} ||
		got[accounting.AcctSalesTaxPayable] != [2]string{"5", "0"} {
		t.Fatalf("unexpected lines: %v", got)
	}
}

func TestPostSaleReturnTx_MissingAccountWritesNothing(t *testing.T) {
	for _, missing := range []string{accounting.AcctReceivable, accounting.AcctB2BRevenue, accounting.AcctSalesTaxPayable} {
		t.Run(missing, func(t *testing.T) {
			tx, org := testdb.NewTx(t)
			ctx := context.Background()
			if _, err := tx.Exec(ctx, `DELETE FROM accounts WHERE organization_id=$1 AND account_number=$2`, org.ID, missing); err != nil {
				t.Fatal(err)
			}
			ref := uuid.New()
			if e, err := accounting.NewService().PostSaleReturnTx(ctx, tx, org.ID, "credit_note", ref, "x", nil,
				accounting.AcctReceivable, accounting.AcctB2BRevenue, d("110"), d("10")); err == nil {
				t.Fatalf("expected error, got %+v", e)
			}
			var n int
			if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM journal_entries WHERE organization_id=$1 AND reference_id=$2`, org.ID, ref).Scan(&n); err != nil || n != 0 {
				t.Fatalf("rows written despite error: n=%d err=%v", n, err)
			}
		})
	}
}

func TestNextDocumentSequence_PerOrgPerTypeAndRollback(t *testing.T) {
	pool := testdb.NewPool(t)
	a, b := testdb.NewOrg(t, pool), testdb.NewOrg(t, pool)
	ctx := context.Background()

	next := func(org testdb.Org, typ string) int64 {
		t.Helper()
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		n, err := accounting.NextDocumentSequenceTx(ctx, tx, org.ID, typ)
		if err != nil {
			t.Fatal(err)
		}
		if err := tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if next(a, accounting.SeqInvoice) != 1 || next(a, accounting.SeqInvoice) != 2 {
		t.Fatal("org A invoice sequence should be 1, 2")
	}
	if next(b, accounting.SeqInvoice) != 1 {
		t.Fatal("org B must have its own sequence starting at 1")
	}
	if next(a, accounting.SeqCreditNote) != 1 {
		t.Fatal("each document type has its own sequence")
	}

	// A rolled-back transaction hands its number back.
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if n, err := accounting.NextDocumentSequenceTx(ctx, tx, a.ID, accounting.SeqInvoice); err != nil || n != 3 {
		t.Fatalf("n=%d err=%v", n, err)
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	if n := next(a, accounting.SeqInvoice); n != 3 {
		t.Fatalf("rolled-back number should be reused, got %d", n)
	}
}

// seqPart extracts the counter segment from numbers shaped PREFIX-YYYYMMDD-NNNN[-XXXX].
func seqPart(t *testing.T, number string) int {
	t.Helper()
	parts := strings.Split(number, "-")
	if len(parts) < 3 {
		t.Fatalf("unexpected number format %q", number)
	}
	n, err := strconv.Atoi(parts[2])
	if err != nil {
		t.Fatalf("number %q: %v", number, err)
	}
	return n
}

func TestPostJournalEntry_ConcurrentNumbersAreUnique(t *testing.T) {
	pool := testdb.NewPool(t)
	org := testdb.NewOrg(t, pool)
	ctx := context.Background()
	svc := accounting.NewService()

	const workers = 24
	var wg sync.WaitGroup
	numbers := make([]string, workers)
	errs := make([]error, workers)
	start := make(chan struct{})
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			tx, err := pool.Begin(ctx)
			if err != nil {
				errs[i] = err
				return
			}
			defer tx.Rollback(ctx)
			e, err := svc.PostSettlementTx(ctx, tx, org.ID, "payment", uuid.New(), "concurrent", nil, accounting.AcctCash, accounting.AcctReceivable, d("10"))
			if err != nil {
				errs[i] = err
				return
			}
			numbers[i] = e.EntryNumber
			errs[i] = tx.Commit(ctx)
		}(i)
	}
	close(start)
	wg.Wait()

	seen := map[int]string{}
	for i := 0; i < workers; i++ {
		if errs[i] != nil {
			t.Fatalf("worker %d: %v", i, errs[i])
		}
		n := seqPart(t, numbers[i])
		if prev, dup := seen[n]; dup {
			t.Fatalf("duplicate journal sequence %d: %s and %s", n, prev, numbers[i])
		}
		seen[n] = numbers[i]
	}
	for n := 1; n <= workers; n++ {
		if _, ok := seen[n]; !ok {
			t.Fatalf("sequence has a gap at %d: %v", n, seen)
		}
	}
}
