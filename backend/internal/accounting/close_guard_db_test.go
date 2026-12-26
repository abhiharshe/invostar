package accounting

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/invostar/invostar/pkg/authctx"
)

func day(t time.Time) string { return t.Format("2006-01-02") }

// A year can be closed only after its end date has passed both in UTC (the date postings carry
// today) and in the organization's own time zone.
func TestCloseFiscalYearTx_RefusesBeforeYearHasEnded(t *testing.T) {
	now := time.Now().UTC()
	earlier := func(a, b time.Time) time.Time {
		if day(b) < day(a) {
			return b
		}
		return a
	}
	cases := []struct {
		name, zone string
		offset     time.Duration // of the zone actually applied
	}{
		{"utc", "UTC", 0},
		{"unset means UTC", "", 0},
		{"ahead of UTC", "Pacific/Kiritimati", 14 * time.Hour},
		{"behind UTC", "Etc/GMT+12", -12 * time.Hour},
		{"unrecognised zone is treated as the latest one", "Not/AZone", -12 * time.Hour},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			tx, ctx, orgID := testTx(t)
			svc := NewService()
			mustExec(t, ctx, tx, `UPDATE organizations SET settings = jsonb_build_object('timezone', $1::text) WHERE id = $2`, c.zone, orgID)
			today := earlier(now, now.Add(c.offset))
			start := day(today.AddDate(-1, 0, 1))

			// Ends today: the day is not over, so sales can still be dated in it.
			running := insertYear(t, ctx, tx, orgID, "RUNNING", start, day(today), "open")
			if _, err := svc.CloseFiscalYearTx(ctx, tx, orgID, running, uuid.New()); !errors.Is(err, ErrFiscalYearNotEnded) {
				t.Fatalf("year ending %s: want ErrFiscalYearNotEnded, got %v", day(today), err)
			}
			if err := postSimple(svc, ctx, tx, orgID, day(today), PostOptions{}); err != nil {
				t.Fatalf("a refused close must leave the year open: %v", err)
			}

			mustExec(t, ctx, tx, `UPDATE fiscal_years SET end_date = $1 WHERE id = $2`, day(today.AddDate(0, 0, -1)), running)
			if _, err := svc.CloseFiscalYearTx(ctx, tx, orgID, running, uuid.New()); err != nil {
				t.Fatalf("year that ended yesterday must close: %v", err)
			}
		})
	}
}

func TestCloseFiscalYearTx_RequiresEarlierYearsClosedFirst(t *testing.T) {
	tx, ctx, orgID := testTx(t)
	svc := NewService()
	first := insertYear(t, ctx, tx, orgID, "FY2023", "2023-01-01", "2023-12-31", "open")
	second := insertYear(t, ctx, tx, orgID, "FY2024", "2024-01-01", "2024-12-31", "open")
	postPair(t, svc, ctx, tx, orgID, "2024-05-01", AcctCash, AcctPOSRevenue, "50")

	if _, err := svc.CloseFiscalYearTx(ctx, tx, orgID, second, uuid.New()); !errors.Is(err, ErrEarlierFiscalYearOpen) {
		t.Fatalf("closing FY2024 before FY2023: want ErrEarlierFiscalYearOpen, got %v", err)
	}
	if n := accountNet(t, ctx, tx, orgID, AcctRetainedEarnings, "2024-01-01", "2024-12-31"); !n.IsZero() {
		t.Fatalf("a refused close posted to retained earnings: %s", n)
	}
	for _, id := range []uuid.UUID{first, second} {
		if _, err := svc.CloseFiscalYearTx(ctx, tx, orgID, id, uuid.New()); err != nil {
			t.Fatalf("closing in order: %v", err)
		}
	}
}

func TestCloseGuardsHandler_HTTP(t *testing.T) {
	pool, orgID, _ := httpFixture(t)
	ctx := context.Background()
	year := func(code, start, end string) uuid.UUID {
		var id uuid.UUID
		if err := pool.QueryRow(ctx, `INSERT INTO fiscal_years (organization_id, name, code, start_date, end_date, status)
			VALUES ($1,$2,$2,$3,$4,'open') RETURNING id`, orgID, code, start, end).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	past := year("FY2024", "2024-01-01", "2024-12-31")
	later := year("FY2025", "2025-01-01", "2025-12-31")
	future := year("FY2999", "2999-01-01", "2999-12-31")

	h := NewHandler(pool)
	id := authctx.Identity{OrganizationID: orgID, UserID: uuid.New(), Permissions: []string{
		"accounting:fiscal_year:manage", "accounting:period:lock", "accounting:journal:post"}}
	refused := func(method, path string, body any, status int, code string) {
		t.Helper()
		if rr := serve(t, h, id, method, path, body); rr.Code != status || errCode(t, rr) != code {
			t.Fatalf("%s %s: want %d %s, got %d %s", method, path, status, code, rr.Code, rr.Body.String())
		}
	}
	closePath := func(fy uuid.UUID) string { return "/fiscal-years/" + fy.String() + "/close" }

	refused(http.MethodPost, closePath(later), nil, http.StatusConflict, "EARLIER_YEAR_OPEN")
	refused(http.MethodPost, closePath(future), nil, http.StatusConflict, "FISCAL_YEAR_NOT_ENDED")

	lines := []PostJournalLineRequest{
		{AccountNumber: AcctCash, Debit: dec("10")},
		{AccountNumber: AcctPOSRevenue, Credit: dec("10")},
	}
	if rr := serve(t, h, id, http.MethodPost, "/journal-entries", PostJournalEntryRequest{EntryDate: d("2024-06-01"), Narration: "n", Lines: lines}); rr.Code != http.StatusCreated {
		t.Fatalf("seed journal: %d %s", rr.Code, rr.Body.String())
	}
	// A hand-made entry must not be able to pass itself off as a closing entry.
	refused(http.MethodPost, "/journal-entries", PostJournalEntryRequest{EntryDate: d("2024-06-01"), ReferenceType: "year_end_close", Narration: "n", Lines: lines},
		http.StatusUnprocessableEntity, "REFERENCE_TYPE_RESERVED")

	if rr := serve(t, h, id, http.MethodPost, closePath(past), nil); rr.Code != http.StatusOK {
		t.Fatalf("close FY2024: %d %s", rr.Code, rr.Body.String())
	}
	var closingID uuid.UUID
	if err := pool.QueryRow(ctx, `SELECT closing_journal_entry_id FROM fiscal_years WHERE id = $1`, past).Scan(&closingID); err != nil {
		t.Fatal(err)
	}
	refused(http.MethodPost, "/journal-entries/"+closingID.String()+"/reverse", ReverseEntryRequest{Reason: "undo"},
		http.StatusConflict, "CLOSING_ENTRY_LOCKED")
}
