package accounting

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"
)

// RefTypeYearEndClose marks the entry CloseFiscalYearTx posts; users cannot post or reverse it.
// It moves the year's profit to retained earnings, so reports of revenue, cost and expenses leave it out.
const RefTypeYearEndClose = "year_end_close"

var (
	// ErrFiscalYearNotFound: no such fiscal year for the organization.
	ErrFiscalYearNotFound = errors.New("fiscal year not found")
	// ErrFiscalYearAlreadyClosed: the year is already closed (close is not repeatable).
	ErrFiscalYearAlreadyClosed = errors.New("fiscal year already closed")
	// ErrFiscalYearNotEnded: the year's end date has not passed yet.
	ErrFiscalYearNotEnded = errors.New("fiscal year has not ended")
	// ErrEarlierFiscalYearOpen: years must be closed oldest first.
	ErrEarlierFiscalYearOpen = errors.New("an earlier fiscal year is still open")
)

// BuildClosingLines zeroes nominal accounts and moves the net result to retained earnings.
// nets is debit minus credit per revenue/expense account: a debit balance (expense) is credited,
// a credit balance (revenue) is debited. The balancing difference goes to retainedID: Cr on profit,
// Dr on loss. Accounts with a zero net are skipped. Returns nil when there is nothing to close.
func BuildClosingLines(accountIDs []uuid.UUID, nets []decimal.Decimal, retainedID uuid.UUID) []JournalLine {
	var lines []JournalLine
	debits, credits := decimal.Zero, decimal.Zero
	for i, id := range accountIDs {
		n := nets[i].Round(2)
		switch {
		case n.IsPositive():
			lines = append(lines, JournalLine{AccountID: id, Debit: decimal.Zero, Credit: n})
			credits = credits.Add(n)
		case n.IsNegative():
			lines = append(lines, JournalLine{AccountID: id, Debit: n.Neg(), Credit: decimal.Zero})
			debits = debits.Add(n.Neg())
		}
	}
	if len(lines) == 0 {
		return nil
	}
	if diff := debits.Sub(credits); diff.IsPositive() { // profit
		lines = append(lines, JournalLine{AccountID: retainedID, Debit: decimal.Zero, Credit: diff})
	} else if diff.IsNegative() { // loss
		lines = append(lines, JournalLine{AccountID: retainedID, Debit: diff.Neg(), Credit: decimal.Zero})
	}
	return lines
}

// CloseFiscalYearTx closes a fiscal year inside tx: locks the year row, posts one closing entry
// (reference_type 'year_end_close', dated the year's end date) that zeroes every revenue and expense
// account for entries dated within the year and posts the net to retained earnings (3020), then sets
// the year closed with closing_journal_entry_id and hard-closes all its periods. With nothing to close
// the year is still closed, without an entry. A second close returns ErrFiscalYearAlreadyClosed.
// A year that has not ended returns ErrFiscalYearNotEnded, and one with an earlier year still open
// returns ErrEarlierFiscalYearOpen; both leave everything unchanged.
// Locks of other closed years still apply to the closing entry.
func (s *Service) CloseFiscalYearTx(ctx context.Context, tx pgx.Tx, orgID, fyID, userID uuid.UUID) (*FiscalYear, error) {
	var fy FiscalYear
	err := tx.QueryRow(ctx, `
		SELECT id, organization_id, name, code, start_date, end_date, status, is_current, closed_at, closing_journal_entry_id
		FROM fiscal_years WHERE id = $1 AND organization_id = $2 FOR UPDATE`, fyID, orgID).Scan(
		&fy.ID, &fy.OrganizationID, &fy.Name, &fy.Code, &fy.StartDate, &fy.EndDate,
		&fy.Status, &fy.IsCurrent, &fy.ClosedAt, &fy.ClosingJournalEntryID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrFiscalYearNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("locking fiscal year: %w", err)
	}
	if fy.Status == "closed" {
		return nil, ErrFiscalYearAlreadyClosed
	}
	if err := checkYearClosableTx(ctx, tx, orgID, fy); err != nil {
		return nil, err
	}

	rows, err := tx.Query(ctx, `
		SELECT a.id, SUM(jl.debit) - SUM(jl.credit)
		FROM journal_lines jl
		JOIN journal_entries je ON je.id = jl.journal_entry_id
		JOIN accounts a ON a.id = jl.account_id
		WHERE je.organization_id = $1 AND a.organization_id = $1
		  AND a.account_type IN ('revenue', 'expense')
		  AND je.entry_date BETWEEN $2 AND $3
		GROUP BY a.id, a.account_number
		HAVING SUM(jl.debit) - SUM(jl.credit) <> 0
		ORDER BY a.account_number`, orgID, fy.StartDate, fy.EndDate)
	if err != nil {
		return nil, fmt.Errorf("computing nominal balances: %w", err)
	}
	var ids []uuid.UUID
	var nets []decimal.Decimal
	for rows.Next() {
		var id uuid.UUID
		var net decimal.Decimal
		if err := rows.Scan(&id, &net); err != nil {
			rows.Close()
			return nil, fmt.Errorf("scanning nominal balance: %w", err)
		}
		ids = append(ids, id)
		nets = append(nets, net)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("computing nominal balances: %w", err)
	}

	var closingID *uuid.UUID
	if len(ids) > 0 {
		retainedID, err := s.GetAccountID(ctx, tx, orgID, AcctRetainedEarnings)
		if err != nil {
			return nil, err
		}
		lines := BuildClosingLines(ids, nets, retainedID)
		entry, err := s.PostJournalEntryAtTx(ctx, tx, orgID, RefTypeYearEndClose, fy.ID,
			fmt.Sprintf("Year-end closing entry for %s", fy.Name), nil, lines, fy.EndDate,
			PostOptions{bypassYearID: fy.ID})
		if err != nil {
			return nil, fmt.Errorf("posting closing entry: %w", err)
		}
		closingID = &entry.ID
	}

	now := time.Now().UTC()
	if _, err := tx.Exec(ctx, `
		UPDATE fiscal_years
		SET status = 'closed', closed_at = $1, closing_journal_entry_id = $2,
		    closed_by_user_id = (SELECT id FROM users WHERE id = $3), updated_at = NOW()
		WHERE id = $4 AND organization_id = $5`, now, closingID, userID, fy.ID, orgID); err != nil {
		return nil, fmt.Errorf("closing fiscal year: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		UPDATE fiscal_periods
		SET status = 'hard_closed', locked_at = $1, locked_by_user_id = (SELECT id FROM users WHERE id = $2)
		WHERE fiscal_year_id = $3 AND organization_id = $4`, now, userID, fy.ID, orgID); err != nil {
		return nil, fmt.Errorf("locking fiscal periods: %w", err)
	}

	fy.Status, fy.ClosedAt, fy.ClosingJournalEntryID = "closed", &now, closingID
	return &fy, nil
}

// checkYearClosableTx refuses a close that would lock dates still in use or skip an older year.
// The end date must be past both in UTC, which is the date postings carry, and in the
// organization's time zone. An unset zone means UTC; an unrecognised one is treated as UTC-12,
// the last to finish a day, so a bad setting can delay a close but never bring it forward.
func checkYearClosableTx(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, fy FiscalYear) error {
	var ended bool
	if err := tx.QueryRow(ctx, `
		SELECT $2::date < LEAST(
			(NOW() AT TIME ZONE 'UTC')::date,
			(NOW() AT TIME ZONE COALESCE(
				(SELECT z.name FROM pg_timezone_names z
				 WHERE z.name = COALESCE(NULLIF(o.settings->>'timezone', ''), 'UTC')),
				'Etc/GMT+12'))::date)
		FROM organizations o WHERE o.id = $1`, orgID, fy.EndDate).Scan(&ended); err != nil {
		return fmt.Errorf("checking fiscal year end date: %w", err)
	}
	if !ended {
		return fmt.Errorf("%w: %q ends on %s", ErrFiscalYearNotEnded, fy.Name, fy.EndDate.Format("2006-01-02"))
	}

	var earlier string
	err := tx.QueryRow(ctx, `
		SELECT name FROM fiscal_years
		WHERE organization_id = $1 AND end_date < $2 AND status <> 'closed'
		ORDER BY start_date LIMIT 1`, orgID, fy.StartDate).Scan(&earlier)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("checking earlier fiscal years: %w", err)
	}
	return fmt.Errorf("%w: close %q first", ErrEarlierFiscalYearOpen, earlier)
}
