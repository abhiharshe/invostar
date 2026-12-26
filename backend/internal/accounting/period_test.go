package accounting

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/invostar/invostar/pkg/authctx"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
)

// ---- pure unit tests ----

func TestBuildClosingLines(t *testing.T) {
	rev, cogs, exp, re := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	svc := NewService()

	// revenue is a credit balance (net -1000); expenses are debit balances.
	lines := BuildClosingLines([]uuid.UUID{rev, cogs, exp}, []decimal.Decimal{dec("-1000"), dec("400"), dec("100")}, re)
	if _, _, err := svc.ValidateBalanced(lines); err != nil {
		t.Fatalf("profit closing not balanced: %v", err)
	}
	by := map[uuid.UUID]JournalLine{}
	for _, l := range lines {
		by[l.AccountID] = l
	}
	if !by[rev].Debit.Equal(dec("1000")) || !by[cogs].Credit.Equal(dec("400")) || !by[exp].Credit.Equal(dec("100")) {
		t.Fatalf("unexpected nominal lines: %+v", lines)
	}
	if !by[re].Credit.Equal(dec("500")) || !by[re].Debit.IsZero() {
		t.Fatalf("profit should credit retained earnings 500, got %+v", by[re])
	}

	// loss
	lines = BuildClosingLines([]uuid.UUID{rev, exp}, []decimal.Decimal{dec("-100"), dec("350.005")}, re)
	if _, _, err := svc.ValidateBalanced(lines); err != nil {
		t.Fatalf("loss closing not balanced: %v", err)
	}
	for _, l := range lines {
		if l.AccountID == re && !l.Debit.Equal(dec("250.01")) {
			t.Fatalf("loss should debit retained earnings 250.01, got %+v", l)
		}
	}

	// nothing to close, and break-even (no retained earnings line)
	if got := BuildClosingLines(nil, nil, re); got != nil {
		t.Fatalf("expected nil, got %+v", got)
	}
	lines = BuildClosingLines([]uuid.UUID{rev, exp}, []decimal.Decimal{dec("-100"), dec("100")}, re)
	if len(lines) != 2 {
		t.Fatalf("break-even should have no retained earnings line: %+v", lines)
	}
}

// ---- Postgres tests ----

func mustExec(t *testing.T, ctx context.Context, tx pgx.Tx, sql string, args ...any) {
	t.Helper()
	if _, err := tx.Exec(ctx, sql, args...); err != nil {
		t.Fatalf("exec %q: %v", sql, err)
	}
}

func d(s string) time.Time {
	v, err := time.Parse("2006-01-02", s)
	if err != nil {
		panic(err)
	}
	return v
}

func insertYear(t *testing.T, ctx context.Context, tx pgx.Tx, orgID uuid.UUID, code, start, end, status string) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := tx.QueryRow(ctx, `INSERT INTO fiscal_years (organization_id, name, code, start_date, end_date, status)
		VALUES ($1, $2, $2, $3, $4, $5) RETURNING id`, orgID, code, start, end, status).Scan(&id); err != nil {
		t.Fatalf("insert fiscal year: %v", err)
	}
	return id
}

func insertPeriod(t *testing.T, ctx context.Context, tx pgx.Tx, orgID, fyID uuid.UUID, n int, name, start, end, status string) {
	t.Helper()
	mustExec(t, ctx, tx, `INSERT INTO fiscal_periods (organization_id, fiscal_year_id, period_number, name, start_date, end_date, status)
		VALUES ($1,$2,$3,$4,$5,$6,$7)`, orgID, fyID, n, name, start, end, status)
}

func postSimple(svc *Service, ctx context.Context, tx pgx.Tx, orgID uuid.UUID, date string, opts PostOptions) error {
	_, err := svc.PostSettlementAtTx(ctx, tx, orgID, "manual", uuid.New(), "t", nil, AcctCash, AcctPOSRevenue, dec("10"), d(date), opts)
	return err
}

func TestPeriodLock_SoftHardNoneAndClosedYear(t *testing.T) {
	tx, ctx, orgID := testTx(t)
	svc := NewService()

	// No fiscal rows at all: nothing is locked.
	if err := postSimple(svc, ctx, tx, orgID, "2025-03-10", PostOptions{}); err != nil {
		t.Fatalf("no periods configured must allow posting: %v", err)
	}

	fy := insertYear(t, ctx, tx, orgID, "FY2025", "2025-01-01", "2025-12-31", "open")
	insertPeriod(t, ctx, tx, orgID, fy, 1, "Jan 2025", "2025-01-01", "2025-01-31", "open")
	insertPeriod(t, ctx, tx, orgID, fy, 2, "Feb 2025", "2025-02-01", "2025-02-28", "soft_closed")
	insertPeriod(t, ctx, tx, orgID, fy, 3, "Mar 2025", "2025-03-01", "2025-03-31", "hard_closed")

	if err := postSimple(svc, ctx, tx, orgID, "2025-01-15", PostOptions{}); err != nil {
		t.Fatalf("open period must allow posting: %v", err)
	}
	// Date outside every period but inside the open year is allowed.
	if err := postSimple(svc, ctx, tx, orgID, "2025-06-15", PostOptions{}); err != nil {
		t.Fatalf("date with no period row must be allowed: %v", err)
	}

	// soft_closed: rejected by default, allowed with the option.
	err := postSimple(svc, ctx, tx, orgID, "2025-02-10", PostOptions{})
	if !errors.Is(err, ErrPeriodClosed) {
		t.Fatalf("soft_closed without option: want ErrPeriodClosed, got %v", err)
	}
	if want := "Feb 2025"; !bytes.Contains([]byte(err.Error()), []byte(want)) || !bytes.Contains([]byte(err.Error()), []byte("2025-02-10")) {
		t.Fatalf("error should name the period and date, got %q", err)
	}
	// A failed check inside a tx must not poison it: use a savepoint-free follow-up.
	if err := postSimple(svc, ctx, tx, orgID, "2025-02-10", PostOptions{AllowSoftClosed: true}); err != nil {
		t.Fatalf("soft_closed with AllowSoftClosed must post: %v", err)
	}

	// hard_closed: rejected always.
	for _, opts := range []PostOptions{{}, {AllowSoftClosed: true}} {
		if err := postSimple(svc, ctx, tx, orgID, "2025-03-10", opts); !errors.Is(err, ErrPeriodClosed) {
			t.Fatalf("hard_closed (opts %+v): want ErrPeriodClosed, got %v", opts, err)
		}
	}

	// Legacy status values are honoured as their canonical equivalents.
	mustExec(t, ctx, tx, `ALTER TABLE fiscal_periods DROP CONSTRAINT IF EXISTS chk_fiscal_period_status`)
	mustExec(t, ctx, tx, `UPDATE fiscal_periods SET status='locked' WHERE fiscal_year_id=$1 AND period_number=1`, fy)
	if err := postSimple(svc, ctx, tx, orgID, "2025-01-15", PostOptions{}); !errors.Is(err, ErrPeriodClosed) {
		t.Fatalf("legacy 'locked' should behave as soft_closed, got %v", err)
	}

	// Another organization is unaffected.
	var other uuid.UUID
	if err := tx.QueryRow(ctx, `INSERT INTO organizations (name, code) VALUES ('Other', $1) RETURNING id`, "PT-"+uuid.NewString()).Scan(&other); err != nil {
		t.Fatal(err)
	}
	for _, a := range StandardChart {
		mustExec(t, ctx, tx, `INSERT INTO accounts (organization_id, account_number, name, account_type) VALUES ($1,$2,$3,$4)`, other, a.Number, a.Name, string(a.Type))
	}
	if err := postSimple(svc, ctx, tx, other, "2025-03-10", PostOptions{}); err != nil {
		t.Fatalf("other tenant must not see this org's locks: %v", err)
	}

	// Closed fiscal year rejects even with AllowSoftClosed, and even where no period row exists.
	mustExec(t, ctx, tx, `UPDATE fiscal_years SET status='closed' WHERE id=$1`, fy)
	for _, date := range []string{"2025-01-20", "2025-06-15", "2025-12-31"} {
		if err := postSimple(svc, ctx, tx, orgID, date, PostOptions{AllowSoftClosed: true}); !errors.Is(err, ErrPeriodClosed) {
			t.Fatalf("closed year %s: want ErrPeriodClosed, got %v", date, err)
		}
	}
	if err := postSimple(svc, ctx, tx, orgID, "2026-01-01", PostOptions{}); err != nil {
		t.Fatalf("date after the closed year must post: %v", err)
	}
}

func TestPostJournalEntryTx_DelegatesWithTodayAndLock(t *testing.T) {
	tx, ctx, orgID := testTx(t)
	svc := NewService()
	today := time.Now().UTC()
	fy := insertYear(t, ctx, tx, orgID, "FYNOW", today.AddDate(0, 0, -30).Format("2006-01-02"), today.AddDate(0, 0, 30).Format("2006-01-02"), "open")
	insertPeriod(t, ctx, tx, orgID, fy, 1, "Now", today.AddDate(0, 0, -30).Format("2006-01-02"), today.AddDate(0, 0, 30).Format("2006-01-02"), "hard_closed")

	ref := uuid.New()
	if _, err := svc.PostSettlementTx(ctx, tx, orgID, "payment", ref, "x", nil, AcctCash, AcctPOSRevenue, dec("5")); !errors.Is(err, ErrPeriodClosed) {
		t.Fatalf("legacy PostSettlementTx must be protected by the lock, got %v", err)
	}
	if n := countEntries(t, ctx, tx, orgID, ref); n != 0 {
		t.Fatalf("rejected posting wrote %d entries", n)
	}
	mustExec(t, ctx, tx, `UPDATE fiscal_periods SET status='open' WHERE fiscal_year_id=$1`, fy)
	if _, err := svc.PostSettlementTx(ctx, tx, orgID, "payment", ref, "x", nil, AcctCash, AcctPOSRevenue, dec("5")); err != nil {
		t.Fatal(err)
	}
	var got time.Time
	if err := tx.QueryRow(ctx, `SELECT entry_date FROM journal_entries WHERE reference_id=$1`, ref).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if got.Format("2006-01-02") != today.Format("2006-01-02") {
		t.Fatalf("legacy entry date = %s, want today %s", got.Format("2006-01-02"), today.Format("2006-01-02"))
	}
}

func TestPostSaleAtTx_HonorsDate(t *testing.T) {
	tx, ctx, orgID := testTx(t)
	svc := NewService()
	ref := uuid.New()
	entry, err := svc.PostSaleAtTx(ctx, tx, orgID, "invoice", ref, "backdated", nil, AcctReceivable, AcctB2BRevenue, dec("115"), dec("15"), d("2024-02-29"), PostOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if entry.EntryDate.Format("2006-01-02") != "2024-02-29" {
		t.Fatalf("returned entry date = %s", entry.EntryDate)
	}
	var got time.Time
	if err := tx.QueryRow(ctx, `SELECT entry_date FROM journal_entries WHERE reference_id=$1`, ref).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if got.Format("2006-01-02") != "2024-02-29" {
		t.Fatalf("stored entry_date = %s, want 2024-02-29", got.Format("2006-01-02"))
	}

	// PostSaleAtTx obeys the lock too.
	fy := insertYear(t, ctx, tx, orgID, "FY2023", "2023-01-01", "2023-12-31", "closed")
	_ = fy
	if _, err := svc.PostSaleAtTx(ctx, tx, orgID, "invoice", uuid.New(), "x", nil, AcctReceivable, AcctB2BRevenue, dec("10"), dec("0"), d("2023-05-05"), PostOptions{}); !errors.Is(err, ErrPeriodClosed) {
		t.Fatalf("want ErrPeriodClosed, got %v", err)
	}
}

// ---- year-end close ----

func accountNet(t *testing.T, ctx context.Context, tx pgx.Tx, orgID uuid.UUID, acct, from, to string) decimal.Decimal {
	t.Helper()
	var net decimal.Decimal
	if err := tx.QueryRow(ctx, `
		SELECT COALESCE(SUM(jl.debit) - SUM(jl.credit), 0)
		FROM journal_lines jl JOIN journal_entries je ON je.id = jl.journal_entry_id
		JOIN accounts a ON a.id = jl.account_id
		WHERE je.organization_id = $1 AND a.account_number = $2 AND je.entry_date BETWEEN $3 AND $4`,
		orgID, acct, from, to).Scan(&net); err != nil {
		t.Fatal(err)
	}
	return net
}

func postPair(t *testing.T, svc *Service, ctx context.Context, tx pgx.Tx, orgID uuid.UUID, date, drAcct, crAcct, amt string) {
	t.Helper()
	if _, err := svc.PostSettlementAtTx(ctx, tx, orgID, "manual", uuid.New(), "seed", nil, drAcct, crAcct, dec(amt), d(date), PostOptions{}); err != nil {
		t.Fatalf("seed posting %s/%s: %v", drAcct, crAcct, err)
	}
}

func TestCloseFiscalYearTx_ProfitCloses(t *testing.T) {
	tx, ctx, orgID := testTx(t)
	svc := NewService()
	fy := insertYear(t, ctx, tx, orgID, "FY2025", "2025-01-01", "2025-12-31", "open")
	insertPeriod(t, ctx, tx, orgID, fy, 1, "H1", "2025-01-01", "2025-06-30", "open")
	insertPeriod(t, ctx, tx, orgID, fy, 2, "H2", "2025-07-01", "2025-12-31", "soft_closed")

	postPair(t, svc, ctx, tx, orgID, "2025-03-01", AcctCash, AcctPOSRevenue, "1000") // revenue
	postPair(t, svc, ctx, tx, orgID, "2025-04-01", AcctCOGS, AcctInventory, "400")   // COGS
	postPair(t, svc, ctx, tx, orgID, "2025-05-01", AcctRent, AcctCash, "100")        // expense
	postPair(t, svc, ctx, tx, orgID, "2026-02-01", AcctCash, AcctPOSRevenue, "77")   // next year: untouched

	closed, err := svc.CloseFiscalYearTx(ctx, tx, orgID, fy, uuid.New())
	if err != nil {
		t.Fatalf("close: %v", err)
	}
	if closed.Status != "closed" || closed.ClosingJournalEntryID == nil {
		t.Fatalf("unexpected closed year: %+v", closed)
	}

	for _, acct := range []string{AcctPOSRevenue, AcctCOGS, AcctRent} {
		if n := accountNet(t, ctx, tx, orgID, acct, "2025-01-01", "2025-12-31"); !n.IsZero() {
			t.Errorf("account %s not zeroed after close: %s", acct, n)
		}
	}
	if n := accountNet(t, ctx, tx, orgID, AcctRetainedEarnings, "2025-01-01", "2025-12-31"); !n.Equal(dec("-500")) {
		t.Errorf("retained earnings net (Dr-Cr) = %s, want -500 (credit 500)", n)
	}
	if n := accountNet(t, ctx, tx, orgID, AcctPOSRevenue, "2026-01-01", "2026-12-31"); !n.Equal(dec("-77")) {
		t.Errorf("next year's revenue touched: %s", n)
	}

	var date time.Time
	var refType string
	var refID uuid.UUID
	var dr, cr decimal.Decimal
	if err := tx.QueryRow(ctx, `SELECT je.entry_date, je.reference_type, je.reference_id,
			(SELECT SUM(debit) FROM journal_lines WHERE journal_entry_id=je.id), (SELECT SUM(credit) FROM journal_lines WHERE journal_entry_id=je.id)
		FROM journal_entries je WHERE je.id=$1`, *closed.ClosingJournalEntryID).Scan(&date, &refType, &refID, &dr, &cr); err != nil {
		t.Fatal(err)
	}
	if date.Format("2006-01-02") != "2025-12-31" || refType != "year_end_close" || refID != fy || !dr.Equal(cr) || !dr.Equal(dec("1000")) {
		t.Fatalf("closing entry date=%s type=%s ref=%s dr=%s cr=%s", date, refType, refID, dr, cr)
	}

	var status string
	var closingID *uuid.UUID
	var closedAt *time.Time
	if err := tx.QueryRow(ctx, `SELECT status, closing_journal_entry_id, closed_at FROM fiscal_years WHERE id=$1`, fy).Scan(&status, &closingID, &closedAt); err != nil {
		t.Fatal(err)
	}
	if status != "closed" || closingID == nil || *closingID != *closed.ClosingJournalEntryID || closedAt == nil {
		t.Fatalf("persisted year: status=%s closing=%v closedAt=%v", status, closingID, closedAt)
	}
	var notHard int
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM fiscal_periods WHERE fiscal_year_id=$1 AND status <> 'hard_closed'`, fy).Scan(&notHard); err != nil || notHard != 0 {
		t.Fatalf("periods not hard_closed: %d (%v)", notHard, err)
	}

	// Second close is refused; the year now rejects postings.
	if _, err := svc.CloseFiscalYearTx(ctx, tx, orgID, fy, uuid.New()); !errors.Is(err, ErrFiscalYearAlreadyClosed) {
		t.Fatalf("second close: want ErrFiscalYearAlreadyClosed, got %v", err)
	}
	if err := postSimple(svc, ctx, tx, orgID, "2025-08-01", PostOptions{AllowSoftClosed: true}); !errors.Is(err, ErrPeriodClosed) {
		t.Fatalf("closed year must reject posting, got %v", err)
	}
	// Unknown / foreign year.
	if _, err := svc.CloseFiscalYearTx(ctx, tx, orgID, uuid.New(), uuid.New()); !errors.Is(err, ErrFiscalYearNotFound) {
		t.Fatalf("unknown year: got %v", err)
	}
}

func TestCloseFiscalYearTx_LossDebitsRetainedEarnings(t *testing.T) {
	tx, ctx, orgID := testTx(t)
	svc := NewService()
	fy := insertYear(t, ctx, tx, orgID, "FY2025", "2025-01-01", "2025-12-31", "open")
	postPair(t, svc, ctx, tx, orgID, "2025-03-01", AcctCash, AcctPOSRevenue, "300")
	postPair(t, svc, ctx, tx, orgID, "2025-04-01", AcctRent, AcctCash, "450.50")

	closed, err := svc.CloseFiscalYearTx(ctx, tx, orgID, fy, uuid.New())
	if err != nil || closed.ClosingJournalEntryID == nil {
		t.Fatalf("close: %v %+v", err, closed)
	}
	if n := accountNet(t, ctx, tx, orgID, AcctRetainedEarnings, "2025-01-01", "2025-12-31"); !n.Equal(dec("150.50")) {
		t.Errorf("retained earnings net (Dr-Cr) = %s, want 150.50 debit", n)
	}
	for _, acct := range []string{AcctPOSRevenue, AcctRent} {
		if n := accountNet(t, ctx, tx, orgID, acct, "2025-01-01", "2025-12-31"); !n.IsZero() {
			t.Errorf("account %s not zeroed: %s", acct, n)
		}
	}
}

func TestCloseFiscalYearTx_NothingToCloseAndBypassOwnLocks(t *testing.T) {
	tx, ctx, orgID := testTx(t)
	svc := NewService()

	empty := insertYear(t, ctx, tx, orgID, "FY2022", "2022-01-01", "2022-12-31", "open")
	closed, err := svc.CloseFiscalYearTx(ctx, tx, orgID, empty, uuid.New())
	if err != nil || closed.Status != "closed" || closed.ClosingJournalEntryID != nil {
		t.Fatalf("empty year should close without an entry: %v %+v", err, closed)
	}

	// Own year: a hard_closed period containing year-end must not block the closing entry.
	fy := insertYear(t, ctx, tx, orgID, "FY2023", "2023-01-01", "2023-12-31", "open")
	insertPeriod(t, ctx, tx, orgID, fy, 12, "Dec 2023", "2023-12-01", "2023-12-31", "hard_closed")
	postPair(t, svc, ctx, tx, orgID, "2023-06-01", AcctCash, AcctPOSRevenue, "20")
	if c, err := svc.CloseFiscalYearTx(ctx, tx, orgID, fy, uuid.New()); err != nil || c.ClosingJournalEntryID == nil {
		t.Fatalf("closing entry must bypass the year's own locks: %v", err)
	}

	// Another closed year overlapping the end date still blocks the closing entry.
	fy2 := insertYear(t, ctx, tx, orgID, "FY2024", "2024-01-01", "2024-12-31", "open")
	postPair(t, svc, ctx, tx, orgID, "2024-06-01", AcctCash, AcctPOSRevenue, "20")
	insertYear(t, ctx, tx, orgID, "FYOVERLAP", "2024-12-01", "2025-02-28", "closed")
	if _, err := svc.CloseFiscalYearTx(ctx, tx, orgID, fy2, uuid.New()); !errors.Is(err, ErrPeriodClosed) {
		t.Fatalf("closing entry must obey other closed years' locks, got %v", err)
	}
}

// ---- HTTP: committed data in a throwaway org, cleaned up afterwards ----

func httpFixture(t *testing.T) (*pgxpool.Pool, uuid.UUID, *Service) {
	t.Helper()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("DATABASE_URL not set: skipping Postgres handler test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatalf("DATABASE_URL is set but pool creation failed: %v", err)
	}
	t.Cleanup(pool.Close)
	if err := pool.Ping(ctx); err != nil {
		t.Fatalf("DATABASE_URL is set but database is unreachable: %v", err)
	}
	var orgID uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO organizations (name, code) VALUES ('Period HTTP Test Org', $1) RETURNING id`,
		"PH-"+uuid.NewString()).Scan(&orgID); err != nil {
		t.Fatalf("creating org: %v", err)
	}
	t.Cleanup(func() {
		c := context.Background()
		_, _ = pool.Exec(c, `UPDATE fiscal_years SET closing_journal_entry_id = NULL WHERE organization_id = $1`, orgID)
		_, _ = pool.Exec(c, `DELETE FROM journal_lines WHERE journal_entry_id IN (SELECT id FROM journal_entries WHERE organization_id = $1)`, orgID)
		_, _ = pool.Exec(c, `DELETE FROM journal_entries WHERE organization_id = $1`, orgID)
		_, _ = pool.Exec(c, `DELETE FROM fiscal_periods WHERE organization_id = $1`, orgID)
		_, _ = pool.Exec(c, `DELETE FROM fiscal_years WHERE organization_id = $1`, orgID)
		_, _ = pool.Exec(c, `DELETE FROM accounts WHERE organization_id = $1`, orgID)
		_, _ = pool.Exec(c, `DELETE FROM organizations WHERE id = $1`, orgID)
	})
	for _, a := range StandardChart {
		if _, err := pool.Exec(ctx, `INSERT INTO accounts (organization_id, account_number, name, account_type) VALUES ($1,$2,$3,$4)`,
			orgID, a.Number, a.Name, string(a.Type)); err != nil {
			t.Fatalf("seeding account %s: %v", a.Number, err)
		}
	}
	return pool, orgID, NewService()
}

func serve(t *testing.T, h *Handler, id authctx.Identity, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	req := httptest.NewRequest(method, path, &buf)
	req = req.WithContext(authctx.WithIdentity(req.Context(), id))
	rr := httptest.NewRecorder()
	h.Routes().ServeHTTP(rr, req)
	return rr
}

func errCode(t *testing.T, rr *httptest.ResponseRecorder) string {
	t.Helper()
	var env struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &env); err != nil {
		t.Fatalf("decoding error body %q: %v", rr.Body.String(), err)
	}
	return env.Error.Code
}

func TestManualJournalHandler_SoftClosedNeedsPeriodLockPermission(t *testing.T) {
	pool, orgID, _ := httpFixture(t)
	ctx := context.Background()
	var fy uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO fiscal_years (organization_id, name, code, start_date, end_date, status)
		VALUES ($1,'FY2025','FY2025','2025-01-01','2025-12-31','open') RETURNING id`, orgID).Scan(&fy); err != nil {
		t.Fatal(err)
	}
	for _, p := range []struct {
		n      int
		s, e   string
		status string
	}{{1, "2025-02-01", "2025-02-28", "soft_closed"}, {2, "2025-03-01", "2025-03-31", "hard_closed"}} {
		if _, err := pool.Exec(ctx, `INSERT INTO fiscal_periods (organization_id, fiscal_year_id, period_number, name, start_date, end_date, status)
			VALUES ($1,$2,$3,$4,$5,$6,$7)`, orgID, fy, p.n, "P"+p.status, p.s, p.e, p.status); err != nil {
			t.Fatal(err)
		}
	}
	h := NewHandler(pool)
	req := func(date string) PostJournalEntryRequest {
		return PostJournalEntryRequest{
			EntryDate: d(date), Narration: "manual",
			Lines: []PostJournalLineRequest{
				{AccountNumber: AcctCash, Debit: dec("25")},
				{AccountNumber: AcctPOSRevenue, Credit: dec("25")},
			},
		}
	}
	plain := authctx.Identity{OrganizationID: orgID, UserID: uuid.New(), Permissions: []string{"accounting:journal:post"}}
	locker := authctx.Identity{OrganizationID: orgID, UserID: uuid.New(), Permissions: []string{"accounting:journal:post", "accounting:period:lock"}}
	super := authctx.Identity{OrganizationID: orgID, UserID: uuid.New(), IsSuperadmin: true}

	if rr := serve(t, h, plain, http.MethodPost, "/journal-entries", req("2025-02-10")); rr.Code != http.StatusConflict || errCode(t, rr) != "PERIOD_CLOSED" {
		t.Fatalf("soft_closed without permission: want 409 PERIOD_CLOSED, got %d %s", rr.Code, rr.Body.String())
	}
	if rr := serve(t, h, locker, http.MethodPost, "/journal-entries", req("2025-02-10")); rr.Code != http.StatusCreated {
		t.Fatalf("soft_closed with period:lock: want 201, got %d %s", rr.Code, rr.Body.String())
	}
	if rr := serve(t, h, super, http.MethodPost, "/journal-entries", req("2025-02-11")); rr.Code != http.StatusCreated {
		t.Fatalf("soft_closed as superadmin: want 201, got %d %s", rr.Code, rr.Body.String())
	}
	// hard_closed: no permission helps.
	if rr := serve(t, h, locker, http.MethodPost, "/journal-entries", req("2025-03-10")); rr.Code != http.StatusConflict {
		t.Fatalf("hard_closed: want 409, got %d %s", rr.Code, rr.Body.String())
	}
	// Open date posts, and the stored entry date is the requested one.
	rr := serve(t, h, plain, http.MethodPost, "/journal-entries", req("2025-06-10"))
	if rr.Code != http.StatusCreated {
		t.Fatalf("open date: want 201, got %d %s", rr.Code, rr.Body.String())
	}
	var stored string
	if err := pool.QueryRow(ctx, `SELECT to_char(MAX(entry_date),'YYYY-MM-DD') FROM journal_entries WHERE organization_id=$1`, orgID).Scan(&stored); err != nil || stored != "2025-06-10" {
		t.Fatalf("stored max entry_date = %q (%v), want 2025-06-10", stored, err)
	}

	// Reversal obeys the lock: reversing into the hard-closed period is refused, today's date works.
	var entryID uuid.UUID
	if err := pool.QueryRow(ctx, `SELECT id FROM journal_entries WHERE organization_id=$1 ORDER BY entry_date LIMIT 1`, orgID).Scan(&entryID); err != nil {
		t.Fatal(err)
	}
	if rr := serve(t, h, locker, http.MethodPost, "/journal-entries/"+entryID.String()+"/reverse", ReverseEntryRequest{Reason: "r", EntryDate: d("2025-03-05")}); rr.Code != http.StatusConflict {
		t.Fatalf("reversal into hard_closed: want 409, got %d %s", rr.Code, rr.Body.String())
	}
	if rr := serve(t, h, plain, http.MethodPost, "/journal-entries/"+entryID.String()+"/reverse", ReverseEntryRequest{Reason: "r"}); rr.Code != http.StatusCreated {
		t.Fatalf("reversal today: want 201, got %d %s", rr.Code, rr.Body.String())
	}
}

func TestCloseFiscalYearHandler_HTTP(t *testing.T) {
	pool, orgID, svc := httpFixture(t)
	ctx := context.Background()
	var fy uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO fiscal_years (organization_id, name, code, start_date, end_date, status)
		VALUES ($1,'FY2025','FY2025','2025-01-01','2025-12-31','open') RETURNING id`, orgID).Scan(&fy); err != nil {
		t.Fatal(err)
	}
	for _, p := range [][]any{{AcctCash, AcctPOSRevenue, "800", "2025-02-01"}, {AcctRent, AcctCash, "300", "2025-03-01"}} {
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := svc.PostSettlementAtTx(ctx, tx, orgID, "manual", uuid.New(), "seed", nil, p[0].(string), p[1].(string), dec(p[2].(string)), d(p[3].(string)), PostOptions{}); err != nil {
			t.Fatal(err)
		}
		if err := tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
	}

	h := NewHandler(pool)
	// Closing a year needs the route key plus the period-lock key the handler checks for soft-closed periods.
	id := authctx.Identity{OrganizationID: orgID, UserID: uuid.New(), Permissions: []string{"accounting:fiscal_year:manage", "accounting:period:lock"}}
	rr := serve(t, h, id, http.MethodPost, "/fiscal-years/"+fy.String()+"/close", nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("close: want 200, got %d %s", rr.Code, rr.Body.String())
	}
	var env struct {
		Data FiscalYear `json:"data"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &env); err != nil {
		t.Fatal(err)
	}
	if env.Data.Status != "closed" || env.Data.ClosingJournalEntryID == nil || env.Data.ClosedAt == nil {
		t.Fatalf("response: %+v", env.Data)
	}
	var re decimal.Decimal
	if err := pool.QueryRow(ctx, `SELECT COALESCE(SUM(jl.credit - jl.debit),0) FROM journal_lines jl JOIN accounts a ON a.id=jl.account_id
		WHERE a.organization_id=$1 AND a.account_number=$2`, orgID, AcctRetainedEarnings).Scan(&re); err != nil || !re.Equal(dec("500")) {
		t.Fatalf("retained earnings credit = %s (%v), want 500", re, err)
	}

	if rr := serve(t, h, id, http.MethodPost, "/fiscal-years/"+fy.String()+"/close", nil); rr.Code != http.StatusConflict || errCode(t, rr) != "FISCAL_YEAR_CLOSED" {
		t.Fatalf("second close: want 409 FISCAL_YEAR_CLOSED, got %d %s", rr.Code, rr.Body.String())
	}
	if rr := serve(t, h, id, http.MethodPost, "/fiscal-years/"+uuid.NewString()+"/close", nil); rr.Code != http.StatusNotFound {
		t.Fatalf("unknown year: want 404, got %d", rr.Code)
	}
	// Cross-tenant: another org cannot close this org's year.
	var fy2 uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO fiscal_years (organization_id, name, code, start_date, end_date, status)
		VALUES ($1,'FY2026','FY2026','2026-01-01','2026-12-31','open') RETURNING id`, orgID).Scan(&fy2); err != nil {
		t.Fatal(err)
	}
	foreign := authctx.Identity{OrganizationID: uuid.New(), UserID: uuid.New(), Permissions: id.Permissions}
	if rr := serve(t, h, foreign, http.MethodPost, "/fiscal-years/"+fy2.String()+"/close", nil); rr.Code != http.StatusNotFound {
		t.Fatalf("cross-tenant close: want 404, got %d %s", rr.Code, rr.Body.String())
	}

	// Concurrent closes: exactly one wins.
	var fy3 uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO fiscal_years (organization_id, name, code, start_date, end_date, status)
		VALUES ($1,'FY2023','FY2023','2023-01-01','2023-12-31','open') RETURNING id`, orgID).Scan(&fy3); err != nil {
		t.Fatal(err)
	}
	codes := make(chan int, 4)
	for i := 0; i < 4; i++ {
		go func() { codes <- serve(t, h, id, http.MethodPost, "/fiscal-years/"+fy3.String()+"/close", nil).Code }()
	}
	ok, conflict := 0, 0
	for i := 0; i < 4; i++ {
		switch <-codes {
		case http.StatusOK:
			ok++
		case http.StatusConflict:
			conflict++
		}
	}
	if ok != 1 || conflict != 3 {
		t.Fatalf("concurrent close: ok=%d conflict=%d, want 1/3", ok, conflict)
	}
}
