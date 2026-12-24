package accounting

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Fiscal period status values (fiscal_periods.status).
const (
	PeriodOpen       = "open"
	PeriodSoftClosed = "soft_closed"
	PeriodHardClosed = "hard_closed"
)

// PermPeriodLock is the permission that may post into a soft-closed period.
const PermPeriodLock = "accounting:period:lock"

// ErrPeriodClosed is returned (wrapped, with the date and period name) when an entry is dated
// inside a locked fiscal period or a closed fiscal year. Test with errors.Is.
var ErrPeriodClosed = errors.New("fiscal period is closed")

// PostOptions tunes a single posting call.
type PostOptions struct {
	// AllowSoftClosed lets the entry post into a soft_closed period. It never overrides
	// hard_closed periods or closed fiscal years.
	AllowSoftClosed bool

	// bypassYearID skips the period/year checks for that fiscal year only; used by the
	// year-end closing entry, which is posted before the year's locks are set.
	bypassYearID uuid.UUID
}

// CheckPeriodOpenTx verifies that an entry dated dateStr (YYYY-MM-DD) may be posted for orgID.
// No fiscal year or period covering the date means no lock. The covering fiscal year row is
// locked FOR SHARE so a concurrent CloseFiscalYear (FOR UPDATE) cannot interleave with the post.
func (s *Service) CheckPeriodOpenTx(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, dateStr string, opts PostOptions) error {
	yrows, err := tx.Query(ctx, `
		SELECT id, name, status FROM fiscal_years
		WHERE organization_id = $1 AND $2::date BETWEEN start_date AND end_date
		ORDER BY start_date FOR SHARE`, orgID, dateStr)
	if err != nil {
		return fmt.Errorf("checking fiscal year lock: %w", err)
	}
	type yr struct {
		id           uuid.UUID
		name, status string
	}
	var years []yr
	for yrows.Next() {
		var y yr
		if err := yrows.Scan(&y.id, &y.name, &y.status); err != nil {
			yrows.Close()
			return fmt.Errorf("scanning fiscal year: %w", err)
		}
		years = append(years, y)
	}
	yrows.Close()
	if err := yrows.Err(); err != nil {
		return fmt.Errorf("checking fiscal year lock: %w", err)
	}
	for _, y := range years {
		if y.status == "closed" && y.id != opts.bypassYearID {
			return fmt.Errorf("%w: %s falls in closed fiscal year %q", ErrPeriodClosed, dateStr, y.name)
		}
	}

	prows, err := tx.Query(ctx, `
		SELECT fiscal_year_id, name, status FROM fiscal_periods
		WHERE organization_id = $1 AND $2::date BETWEEN start_date AND end_date`, orgID, dateStr)
	if err != nil {
		return fmt.Errorf("checking fiscal period lock: %w", err)
	}
	defer prows.Close()
	for prows.Next() {
		var yearID uuid.UUID
		var name, status string
		if err := prows.Scan(&yearID, &name, &status); err != nil {
			return fmt.Errorf("scanning fiscal period: %w", err)
		}
		if yearID == opts.bypassYearID {
			continue
		}
		switch status {
		case PeriodHardClosed, "closed":
			return fmt.Errorf("%w: %s falls in hard-closed period %q", ErrPeriodClosed, dateStr, name)
		case PeriodSoftClosed, "locked":
			if !opts.AllowSoftClosed {
				return fmt.Errorf("%w: %s falls in soft-closed period %q", ErrPeriodClosed, dateStr, name)
			}
		}
	}
	return prows.Err()
}
