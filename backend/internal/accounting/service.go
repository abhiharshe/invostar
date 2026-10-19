package accounting

import (
	"fmt"
	"time"

	"github.com/google/uuid"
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
}

// FixedAsset represents capitalized long-term physical property.
type FixedAsset struct {
	ID                 uuid.UUID       `json:"id"`
	OrganizationID     uuid.UUID       `json:"organization_id"`
	AssetCode          string          `json:"asset_code"`
	Name               string          `json:"name"`
	Category           string          `json:"category"` // pos_hardware, store_fixtures, vehicles
	PurchaseDate       time.Time       `json:"purchase_date"`
	PurchaseCost       decimal.Decimal `json:"purchase_cost"`
	SalvageValue       decimal.Decimal `json:"salvage_value"`
	UsefulLifeMonths   int             `json:"useful_life_months"`
	AccumulatedDepr    decimal.Decimal `json:"accumulated_depreciation"`
	CurrentBookValue   decimal.Decimal `json:"current_book_value"`
	Status             string          `json:"status"` // active, fully_depreciated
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

