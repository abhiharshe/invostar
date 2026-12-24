package accounting

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
)

func dec(s string) decimal.Decimal { return decimal.RequireFromString(s) }

func TestBuildSaleLines(t *testing.T) {
	debit, rev, tax := uuid.New(), uuid.New(), uuid.New()

	tests := []struct {
		name      string
		total     string
		taxAmt    string
		taxAcct   uuid.UUID
		wantLines int
		wantDebit string
		wantRev   string // "" = no revenue line
		wantTax   string // "" = no tax line
		wantErr   bool
	}{
		{name: "tax and revenue split", total: "104.50", taxAmt: "9.50", taxAcct: tax, wantLines: 3, wantDebit: "104.50", wantRev: "95", wantTax: "9.5"},
		{name: "no tax gives two lines", total: "50.00", taxAmt: "0", taxAcct: tax, wantLines: 2, wantDebit: "50", wantRev: "50"},
		{name: "no tax account needed when tax is zero", total: "50.00", taxAmt: "0", taxAcct: uuid.Nil, wantLines: 2, wantDebit: "50", wantRev: "50"},
		{name: "half-up rounding", total: "10.005", taxAmt: "0.005", taxAcct: tax, wantLines: 3, wantDebit: "10.01", wantRev: "10", wantTax: "0.01"},
		{name: "tax equals total skips zero revenue line", total: "5.00", taxAmt: "5.00", taxAcct: tax, wantLines: 2, wantDebit: "5", wantTax: "5"},
		{name: "zero total rejected", total: "0", taxAmt: "0", taxAcct: tax, wantErr: true},
		{name: "negative total rejected", total: "-1", taxAmt: "0", taxAcct: tax, wantErr: true},
		{name: "negative tax rejected", total: "10", taxAmt: "-1", taxAcct: tax, wantErr: true},
		{name: "tax above total rejected", total: "10", taxAmt: "11", taxAcct: tax, wantErr: true},
		{name: "tax without tax account rejected", total: "10", taxAmt: "1", taxAcct: uuid.Nil, wantErr: true},
	}

	svc := NewService()
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			lines, err := BuildSaleLines(debit, rev, tc.taxAcct, dec(tc.total), dec(tc.taxAmt))
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error, got lines %+v", lines)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(lines) != tc.wantLines {
				t.Fatalf("want %d lines, got %d: %+v", tc.wantLines, len(lines), lines)
			}
			if _, _, err := svc.ValidateBalanced(lines); err != nil {
				t.Fatalf("lines not balanced: %v", err)
			}

			byAcct := map[uuid.UUID]JournalLine{}
			for _, l := range lines {
				byAcct[l.AccountID] = l
			}
			if got := byAcct[debit].Debit; !got.Equal(dec(tc.wantDebit)) {
				t.Errorf("debit line = %s, want %s", got, tc.wantDebit)
			}
			if tc.wantRev == "" {
				if _, ok := byAcct[rev]; ok {
					t.Errorf("unexpected revenue line")
				}
			} else if got := byAcct[rev].Credit; !got.Equal(dec(tc.wantRev)) {
				t.Errorf("revenue credit = %s, want %s", got, tc.wantRev)
			}
			if tc.wantTax == "" {
				if _, ok := byAcct[tax]; ok {
					t.Errorf("unexpected tax line")
				}
			} else if got := byAcct[tax].Credit; !got.Equal(dec(tc.wantTax)) {
				t.Errorf("tax credit = %s, want %s", got, tc.wantTax)
			}
		})
	}
}

func TestBuildSettlementLines(t *testing.T) {
	d, c := uuid.New(), uuid.New()
	lines, err := BuildSettlementLines(d, c, dec("40.005"))
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 2 || !lines[0].Debit.Equal(dec("40.01")) || !lines[1].Credit.Equal(dec("40.01")) {
		t.Fatalf("unexpected lines: %+v", lines)
	}
	for _, bad := range []string{"0", "-5"} {
		if _, err := BuildSettlementLines(d, c, dec(bad)); err == nil {
			t.Errorf("amount %s should be rejected", bad)
		}
	}
}

// ---- Postgres tests: run only when DATABASE_URL is set; fail loudly if it is set but unusable.
// Each test works inside a transaction that is rolled back, so no data is left behind.

func testTx(t *testing.T) (pgx.Tx, context.Context, uuid.UUID) {
	t.Helper()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("DATABASE_URL not set: skipping Postgres posting test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	t.Cleanup(cancel)

	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatalf("DATABASE_URL is set but pool creation failed: %v", err)
	}
	t.Cleanup(pool.Close)
	if err := pool.Ping(ctx); err != nil {
		t.Fatalf("DATABASE_URL is set but database is unreachable: %v", err)
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	t.Cleanup(func() { _ = tx.Rollback(context.Background()) })

	var orgID uuid.UUID
	if err := tx.QueryRow(ctx, `INSERT INTO organizations (name, code) VALUES ('Posting Test Org', $1) RETURNING id`,
		"PT-"+uuid.NewString()).Scan(&orgID); err != nil {
		t.Fatalf("creating test org: %v", err)
	}
	for _, a := range StandardChart {
		if _, err := tx.Exec(ctx, `INSERT INTO accounts (organization_id, account_number, name, account_type) VALUES ($1,$2,$3,$4)`,
			orgID, a.Number, a.Name, string(a.Type)); err != nil {
			t.Fatalf("seeding account %s: %v", a.Number, err)
		}
	}
	return tx, ctx, orgID
}

func countEntries(t *testing.T, ctx context.Context, tx pgx.Tx, orgID, refID uuid.UUID) int {
	t.Helper()
	var n int
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM journal_entries WHERE organization_id=$1 AND reference_id=$2`, orgID, refID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestPostSaleTx_PostsBalancedEntry(t *testing.T) {
	tx, ctx, orgID := testTx(t)
	svc := NewService()
	ref := uuid.New()

	entry, err := svc.PostSaleTx(ctx, tx, orgID, "invoice", ref, "test sale", nil, AcctReceivable, AcctB2BRevenue, dec("262.50"), dec("12.50"))
	if err != nil || entry == nil {
		t.Fatalf("PostSaleTx: entry=%v err=%v", entry, err)
	}

	var debit, credit decimal.Decimal
	var lines int
	if err := tx.QueryRow(ctx, `
		SELECT COALESCE(SUM(jl.debit),0), COALESCE(SUM(jl.credit),0), COUNT(*)
		FROM journal_lines jl JOIN journal_entries je ON je.id = jl.journal_entry_id
		WHERE je.organization_id = $1 AND je.reference_id = $2`, orgID, ref).Scan(&debit, &credit, &lines); err != nil {
		t.Fatal(err)
	}
	if lines != 3 || !debit.Equal(dec("262.50")) || !credit.Equal(dec("262.50")) {
		t.Fatalf("lines=%d debit=%s credit=%s, want 3 lines, 262.50/262.50", lines, debit, credit)
	}
}

func TestPostSaleTx_MissingAccountFailsAndWritesNothing(t *testing.T) {
	cases := []struct {
		name, missing string
		tax           string
	}{
		{"missing tax account", AcctSalesTaxPayable, "10"},
		{"missing revenue account", AcctB2BRevenue, "0"},
		{"missing receivable account", AcctReceivable, "0"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tx, ctx, orgID := testTx(t)
			if _, err := tx.Exec(ctx, `DELETE FROM accounts WHERE organization_id=$1 AND account_number=$2`, orgID, tc.missing); err != nil {
				t.Fatal(err)
			}
			ref := uuid.New()
			entry, err := NewService().PostSaleTx(ctx, tx, orgID, "invoice", ref, "x", nil, AcctReceivable, AcctB2BRevenue, dec("110"), dec(tc.tax))
			if err == nil {
				t.Fatalf("expected an error for %s, got entry %+v", tc.name, entry)
			}
			if n := countEntries(t, ctx, tx, orgID, ref); n != 0 {
				t.Fatalf("journal rows written despite error: %d", n)
			}
		})
	}
}

func TestPostSaleTx_ZeroTotalPostsNothing(t *testing.T) {
	tx, ctx, orgID := testTx(t)
	ref := uuid.New()
	entry, err := NewService().PostSaleTx(ctx, tx, orgID, "pos_order", ref, "free item", nil, AcctCash, AcctPOSRevenue, decimal.Zero, decimal.Zero)
	if err != nil || entry != nil {
		t.Fatalf("want (nil,nil) for zero-total sale, got entry=%v err=%v", entry, err)
	}
	if n := countEntries(t, ctx, tx, orgID, ref); n != 0 {
		t.Fatalf("expected no journal rows, got %d", n)
	}
}

func TestPostSettlementTx_PostsCashAgainstReceivable(t *testing.T) {
	tx, ctx, orgID := testTx(t)
	ref := uuid.New()
	if _, err := NewService().PostSettlementTx(ctx, tx, orgID, "payment", ref, "pay", nil, AcctBank, AcctReceivable, dec("75.25")); err != nil {
		t.Fatalf("PostSettlementTx: %v", err)
	}
	var bank, ar decimal.Decimal
	if err := tx.QueryRow(ctx, `
		SELECT COALESCE(SUM(CASE WHEN a.account_number=$3 THEN jl.debit END),0),
		       COALESCE(SUM(CASE WHEN a.account_number=$4 THEN jl.credit END),0)
		FROM journal_lines jl
		JOIN journal_entries je ON je.id=jl.journal_entry_id
		JOIN accounts a ON a.id=jl.account_id
		WHERE je.organization_id=$1 AND je.reference_id=$2`, orgID, ref, AcctBank, AcctReceivable).Scan(&bank, &ar); err != nil {
		t.Fatal(err)
	}
	if !bank.Equal(dec("75.25")) || !ar.Equal(dec("75.25")) {
		t.Fatalf("bank debit=%s ar credit=%s, want 75.25 each", bank, ar)
	}

	// Cash has no postings, so it can be removed to simulate a missing account.
	if _, err := tx.Exec(ctx, `DELETE FROM accounts WHERE organization_id=$1 AND account_number=$2`, orgID, AcctCash); err != nil {
		t.Fatal(err)
	}
	ref2 := uuid.New()
	if _, err := NewService().PostSettlementTx(ctx, tx, orgID, "payment", ref2, "pay", nil, AcctCash, AcctReceivable, dec("1")); err == nil {
		t.Fatal("expected error when cash account is missing")
	}
	if n := countEntries(t, ctx, tx, orgID, ref2); n != 0 {
		t.Fatalf("journal rows written despite error: %d", n)
	}
}

func TestBuildPOSSaleLines(t *testing.T) {
	cash, bank, rev, tax, cogs, inv := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()

	lines, err := BuildPOSSaleLines(cash, bank, rev, tax, cogs, inv, dec("40"), dec("70"), dec("110"), dec("10"), dec("55"))
	if err != nil {
		t.Fatalf("BuildPOSSaleLines: %v", err)
	}
	if len(lines) != 6 {
		t.Fatalf("expected 6 lines (cash, bank, rev, tax, cogs, inv), got %d", len(lines))
	}
	drSum, crSum := decimal.Zero, decimal.Zero
	for _, l := range lines {
		drSum = drSum.Add(l.Debit)
		crSum = crSum.Add(l.Credit)
	}
	if !drSum.Equal(dec("165")) || !crSum.Equal(dec("165")) {
		t.Fatalf("expected balanced 165/165, got dr=%s cr=%s", drSum, crSum)
	}

	// Zero COGS omits COGS/Inventory lines.
	linesNoCOGS, err := BuildPOSSaleLines(uuid.Nil, bank, rev, uuid.Nil, uuid.Nil, uuid.Nil, dec("0"), dec("100"), dec("100"), dec("0"), dec("0"))
	if err != nil {
		t.Fatalf("BuildPOSSaleLines(no cogs): %v", err)
	}
	if len(linesNoCOGS) != 2 {
		t.Fatalf("expected 2 lines (bank, rev), got %d", len(linesNoCOGS))
	}
}

func TestPostPOSSaleAndCOGSPostgresTx(t *testing.T) {
	tx, ctx, orgID := testTx(t)
	svc := NewService()

	// Split tender POS sale with COGS and custom offline entry date.
	offlineDate := time.Date(2026, 4, 15, 10, 30, 0, 0, time.UTC)
	ref1 := uuid.New()
	entry, err := svc.PostPOSSaleAtTx(ctx, tx, orgID, "pos_order", ref1, "Split POS sale", nil,
		dec("30.00"), dec("80.00"), dec("110.00"), dec("10.00"), dec("45.00"), offlineDate, PostOptions{})
	if err != nil {
		t.Fatalf("PostPOSSaleAtTx: %v", err)
	}
	if entry == nil || !entry.EntryDate.Equal(offlineDate) {
		t.Fatalf("expected entry date %v, got %+v", offlineDate, entry)
	}
	if count := countEntries(t, ctx, tx, orgID, ref1); count != 1 {
		t.Fatalf("expected 1 journal entry, got %d", count)
	}

	// Verify cash/bank/COGS/Inventory amounts.
	var cashDeb, bankDeb, cogsDeb, invCred decimal.Decimal
	err = tx.QueryRow(ctx, `
		SELECT
			COALESCE(SUM(jl.debit) FILTER (WHERE a.account_number = $2), 0),
			COALESCE(SUM(jl.debit) FILTER (WHERE a.account_number = $3), 0),
			COALESCE(SUM(jl.debit) FILTER (WHERE a.account_number = $4), 0),
			COALESCE(SUM(jl.credit) FILTER (WHERE a.account_number = $5), 0)
		FROM journal_lines jl
		JOIN accounts a ON a.id = jl.account_id
		WHERE jl.journal_entry_id = $1`,
		entry.ID, AcctCash, AcctBank, AcctCOGS, AcctInventory).Scan(&cashDeb, &bankDeb, &cogsDeb, &invCred)
	if err != nil {
		t.Fatalf("querying pos lines: %v", err)
	}
	if !cashDeb.Equal(dec("30")) || !bankDeb.Equal(dec("80")) || !cogsDeb.Equal(dec("45")) || !invCred.Equal(dec("45")) {
		t.Fatalf("unexpected amounts cash=%s bank=%s cogs=%s inv=%s", cashDeb, bankDeb, cogsDeb, invCred)
	}

	// Zero COGS skips posting.
	nilCOGS, err := svc.PostCOGSAtTx(ctx, tx, orgID, "invoice", uuid.New(), "Zero COGS", nil, decimal.Zero, false, offlineDate, PostOptions{})
	if err != nil || nilCOGS != nil {
		t.Fatalf("expected (nil, nil) for zero COGS, got (%+v, %v)", nilCOGS, err)
	}

	// Reverse COGS for credit note restock posts Dr Inventory / Cr COGS.
	revEntry, err := svc.PostCOGSAtTx(ctx, tx, orgID, "credit_note_restock", uuid.New(), "Restock", nil, dec("25.50"), true, offlineDate, PostOptions{})
	if err != nil {
		t.Fatalf("PostCOGSAtTx(reverse): %v", err)
	}
	var invDeb, cogsCred decimal.Decimal
	err = tx.QueryRow(ctx, `
		SELECT
			COALESCE(SUM(jl.debit) FILTER (WHERE a.account_number = $2), 0),
			COALESCE(SUM(jl.credit) FILTER (WHERE a.account_number = $3), 0)
		FROM journal_lines jl
		JOIN accounts a ON a.id = jl.account_id
		WHERE jl.journal_entry_id = $1`,
		revEntry.ID, AcctInventory, AcctCOGS).Scan(&invDeb, &cogsCred)
	if err != nil {
		t.Fatalf("querying reverse cogs lines: %v", err)
	}
	if !invDeb.Equal(dec("25.50")) || !cogsCred.Equal(dec("25.50")) {
		t.Fatalf("expected Dr Inventory 25.50 / Cr COGS 25.50, got %s / %s", invDeb, cogsCred)
	}
}
