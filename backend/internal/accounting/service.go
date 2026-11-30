package accounting

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"
)

type AccountType string

const (
	TypeAsset     AccountType = "asset"
	TypeLiability AccountType = "liability"
	TypeEquity    AccountType = "equity"
	TypeRevenue   AccountType = "revenue"
	TypeExpense   AccountType = "expense"
)

// Account represents a ledger account in the Chart of Accounts (COA).
type Account struct {
	ID             uuid.UUID       `json:"id"`
	OrganizationID uuid.UUID       `json:"organization_id"`
	AccountNumber  string          `json:"account_number"`
	Name           string          `json:"name"`
	AccountType    AccountType     `json:"account_type"`
	ParentID       *uuid.UUID      `json:"parent_id,omitempty"`
	CurrentBalance decimal.Decimal `json:"current_balance"`
	IsActive       bool            `json:"is_active"`
}

// JournalEntry is an immutable, balanced transaction record.
type JournalEntry struct {
	ID             uuid.UUID       `json:"id"`
	OrganizationID uuid.UUID       `json:"organization_id"`
	EntryNumber    string          `json:"entry_number"`
	EntryDate      time.Time       `json:"entry_date"`
	ReferenceType  string          `json:"reference_type"` // pos_order, invoice, payment, grn, year_end_close, manual
	ReferenceID    uuid.UUID       `json:"reference_id"`
	Narration      string          `json:"narration"`
	TotalDebit     decimal.Decimal `json:"total_debit"`
	TotalCredit    decimal.Decimal `json:"total_credit"`
	Lines          []JournalLine   `json:"lines"`
	CreatedAt      time.Time       `json:"created_at"`
}

// JournalLine represents an individual debit or credit posting.
type JournalLine struct {
	ID            uuid.UUID       `json:"id"`
	EntryID       uuid.UUID       `json:"entry_id"`
	AccountID     uuid.UUID       `json:"account_id"`
	AccountNumber string          `json:"account_number"`
	AccountName   string          `json:"account_name"`
	Debit         decimal.Decimal `json:"debit"`
	Credit        decimal.Decimal `json:"credit"`
}

// FiscalYear represents a financial accounting year.
type FiscalYear struct {
	ID             uuid.UUID  `json:"id"`
	OrganizationID uuid.UUID  `json:"organization_id"`
	Name           string     `json:"name"`
	Code           string     `json:"code"`
	StartDate      time.Time  `json:"start_date"`
	EndDate        time.Time  `json:"end_date"`
	Status         string     `json:"status"` // open, closed
	IsCurrent      bool       `json:"is_current"`
	ClosedAt       *time.Time `json:"closed_at,omitempty"`
	// ClosingJournalEntryID is the year_end_close entry (nil when there was nothing to close).
	ClosingJournalEntryID *uuid.UUID `json:"closing_journal_entry_id,omitempty"`
}

// FixedAsset represents capitalized long-term physical property.
type FixedAsset struct {
	ID               uuid.UUID       `json:"id"`
	OrganizationID   uuid.UUID       `json:"organization_id"`
	AssetCode        string          `json:"asset_code"`
	Name             string          `json:"name"`
	Category         string          `json:"category"` // pos_hardware, store_fixtures, vehicles
	PurchaseDate     time.Time       `json:"purchase_date"`
	PurchaseCost     decimal.Decimal `json:"purchase_cost"`
	SalvageValue     decimal.Decimal `json:"salvage_value"`
	UsefulLifeMonths int             `json:"useful_life_months"`
	AccumulatedDepr  decimal.Decimal `json:"accumulated_depreciation"`
	CurrentBookValue decimal.Decimal `json:"current_book_value"`
	Status           string          `json:"status"` // active, fully_depreciated
}

// TrialBalanceItem summarizes balance positions for financial statements.
type TrialBalanceItem struct {
	AccountNumber string          `json:"account_number"`
	Name          string          `json:"name"`
	AccountType   AccountType     `json:"account_type"`
	DebitTotal    decimal.Decimal `json:"debit_total"`
	CreditTotal   decimal.Decimal `json:"credit_total"`
}

// Service contains double-entry accounting business logic.
type Service struct{}

// NewService constructs an accounting service.
func NewService() *Service {
	return &Service{}
}

// ValidateBalanced enforces the double-entry invariant: sum(Debits) == sum(Credits).
func (s *Service) ValidateBalanced(lines []JournalLine) (decimal.Decimal, decimal.Decimal, error) {
	if len(lines) < 2 {
		return decimal.Zero, decimal.Zero, fmt.Errorf("journal entry must contain at least two line items")
	}

	totalDebit := decimal.Zero
	totalCredit := decimal.Zero

	for i, line := range lines {
		if line.Debit.GreaterThan(decimal.Zero) && line.Credit.GreaterThan(decimal.Zero) {
			return decimal.Zero, decimal.Zero, fmt.Errorf("line %d cannot contain both debit and credit amounts", i+1)
		}
		if line.Debit.IsZero() && line.Credit.IsZero() {
			return decimal.Zero, decimal.Zero, fmt.Errorf("line %d must have either a debit or credit amount", i+1)
		}

		totalDebit = totalDebit.Add(line.Debit)
		totalCredit = totalCredit.Add(line.Credit)
	}

	// Round to 2 decimal places to ensure exact currency matching
	totalDebit = totalDebit.Round(2)
	totalCredit = totalCredit.Round(2)

	if !totalDebit.Equal(totalCredit) {
		return totalDebit, totalCredit, fmt.Errorf("unbalanced journal entry: debits %s != credits %s", totalDebit, totalCredit)
	}

	return totalDebit, totalCredit, nil
}

// CreateReversingEntry generates an exact reversing journal entry for an existing entry.
func (s *Service) CreateReversingEntry(original JournalEntry, reason string) (JournalEntry, error) {
	entryID := uuid.New()
	reversingLines := make([]JournalLine, len(original.Lines))

	for i, l := range original.Lines {
		reversingLines[i] = JournalLine{
			ID:            uuid.New(),
			EntryID:       entryID,
			AccountID:     l.AccountID,
			AccountNumber: l.AccountNumber,
			AccountName:   l.AccountName,
			Debit:         l.Credit, // Flip debit and credit
			Credit:        l.Debit,
		}
	}

	reversing := JournalEntry{
		ID:             entryID,
		OrganizationID: original.OrganizationID,
		EntryNumber:    fmt.Sprintf("REV-%s", original.EntryNumber),
		EntryDate:      time.Now().UTC(),
		ReferenceType:  "reversal",
		ReferenceID:    original.ID,
		Narration:      fmt.Sprintf("Reversal of %s: %s", original.EntryNumber, reason),
		TotalDebit:     original.TotalCredit,
		TotalCredit:    original.TotalDebit,
		Lines:          reversingLines,
		CreatedAt:      time.Now().UTC(),
	}

	return reversing, nil
}

// CalculateStraightLineDepreciation calculates the monthly depreciation amount.
func (s *Service) CalculateStraightLineDepreciation(asset FixedAsset) decimal.Decimal {
	if asset.UsefulLifeMonths <= 0 || asset.CurrentBookValue.LessThanOrEqual(asset.SalvageValue) {
		return decimal.Zero
	}

	depreciableBase := asset.PurchaseCost.Sub(asset.SalvageValue)
	monthlyDepr := depreciableBase.Div(decimal.NewFromInt(int64(asset.UsefulLifeMonths))).Round(2)

	// Guard: cannot depreciate below salvage value
	maxAllowed := asset.CurrentBookValue.Sub(asset.SalvageValue)
	if monthlyDepr.GreaterThan(maxAllowed) {
		monthlyDepr = maxAllowed
	}

	return monthlyDepr
}

// GetAccountID retrieves an account's UUID by account number for the organization.
func (s *Service) GetAccountID(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, accountNumber string) (uuid.UUID, error) {
	var id uuid.UUID
	err := tx.QueryRow(ctx, `SELECT id FROM accounts WHERE organization_id = $1 AND account_number = $2 LIMIT 1`, orgID, accountNumber).Scan(&id)
	if err != nil {
		return uuid.Nil, fmt.Errorf("account %s not found for organization: %w", accountNumber, err)
	}
	return id, nil
}

// PostJournalEntryTx writes a balanced journal entry dated today (UTC) with default options.
// It delegates to PostJournalEntryAtTx, so the fiscal period lock applies to every caller.
func (s *Service) PostJournalEntryTx(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, refType string, refID uuid.UUID, narration string, branchID *uuid.UUID, lines []JournalLine) (*JournalEntry, error) {
	return s.PostJournalEntryAtTx(ctx, tx, orgID, refType, refID, narration, branchID, lines, time.Now().UTC(), PostOptions{})
}

// PostJournalEntryAtTx writes a balanced journal entry and its lines, dated entryDate, inside an
// existing database transaction. It enforces the fiscal period lock first (see CheckPeriodOpenTx):
// a hard-closed period, a soft-closed period without opts.AllowSoftClosed, or a closed fiscal year
// returns an error wrapping ErrPeriodClosed and writes nothing.
func (s *Service) PostJournalEntryAtTx(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, refType string, refID uuid.UUID, narration string, branchID *uuid.UUID, lines []JournalLine, entryDate time.Time, opts PostOptions) (*JournalEntry, error) {
	totalDebit, totalCredit, err := s.ValidateBalanced(lines)
	if err != nil {
		return nil, err
	}
	if entryDate.IsZero() {
		entryDate = time.Now().UTC()
	}
	dateStr := entryDate.Format("2006-01-02")
	if err := s.CheckPeriodOpenTx(ctx, tx, orgID, dateStr, opts); err != nil {
		return nil, err
	}

	entryID := uuid.New()
	var count int
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM journal_entries WHERE organization_id = $1`, orgID).Scan(&count); err != nil {
		return nil, fmt.Errorf("counting journal entries: %w", err)
	}
	entryNumber := fmt.Sprintf("JRN-%s-%04d-%s", entryDate.Format("20060102"), count+1, strings.ToUpper(uuid.New().String()[:4]))

	_, err = tx.Exec(ctx, `
		INSERT INTO journal_entries (
			id, organization_id, entry_number, entry_date, reference_type,
			reference_id, narration, created_at
		) VALUES (
			$1, $2, $3, $7::date, $4,
			$5, $6, NOW()
		)
	`, entryID, orgID, entryNumber, refType, refID, narration, dateStr)
	if err != nil {
		return nil, fmt.Errorf("inserting journal entry: %w", err)
	}

	for i := range lines {
		lineID := uuid.New()
		lines[i].ID = lineID
		lines[i].EntryID = entryID

		_, err = tx.Exec(ctx, `
			INSERT INTO journal_lines (
				id, journal_entry_id, account_id, branch_id, debit, credit, created_at
			) VALUES (
				$1, $2, $3, $4, $5, $6, NOW()
			)
		`, lineID, entryID, lines[i].AccountID, branchID, lines[i].Debit, lines[i].Credit)
		if err != nil {
			return nil, fmt.Errorf("inserting journal line: %w", err)
		}
	}

	return &JournalEntry{
		ID:             entryID,
		OrganizationID: orgID,
		EntryNumber:    entryNumber,
		EntryDate:      entryDate,
		ReferenceType:  refType,
		ReferenceID:    refID,
		Narration:      narration,
		TotalDebit:     totalDebit,
		TotalCredit:    totalCredit,
		Lines:          lines,
		CreatedAt:      time.Now().UTC(),
	}, nil
}
