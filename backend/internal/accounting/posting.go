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

// BuildSaleLines returns the balanced journal lines for a sale or invoice:
//
//	Dr debitAcct   total
//	Cr revenueAcct total - tax   (skipped if zero)
//	Cr taxAcct     tax           (skipped if zero)
//
// Revenue is derived from total and tax, so the entry balances by construction
// regardless of how discounts were applied upstream. Amounts are rounded to
// 2 decimal places (half away from zero, i.e. Half-Up for positive amounts).
func BuildSaleLines(debitAcct, revenueAcct, taxAcct uuid.UUID, total, tax decimal.Decimal) ([]JournalLine, error) {
	total = total.Round(2)
	tax = tax.Round(2)

	if total.LessThanOrEqual(decimal.Zero) {
		return nil, fmt.Errorf("sale total must be positive, got %s", total)
	}
	if tax.IsNegative() {
		return nil, fmt.Errorf("sale tax cannot be negative, got %s", tax)
	}
	if tax.GreaterThan(total) {
		return nil, fmt.Errorf("sale tax %s exceeds total %s", tax, total)
	}
	if tax.GreaterThan(decimal.Zero) && taxAcct == uuid.Nil {
		return nil, errors.New("sale has tax but no tax account was supplied")
	}

	lines := []JournalLine{{AccountID: debitAcct, Debit: total, Credit: decimal.Zero}}
	if revenue := total.Sub(tax); revenue.GreaterThan(decimal.Zero) {
		lines = append(lines, JournalLine{AccountID: revenueAcct, Debit: decimal.Zero, Credit: revenue})
	}
	if tax.GreaterThan(decimal.Zero) {
		lines = append(lines, JournalLine{AccountID: taxAcct, Debit: decimal.Zero, Credit: tax})
	}
	return lines, nil
}

// BuildSettlementLines returns the two balanced lines for moving an amount between accounts
// (for example a customer payment: Dr cash/bank, Cr accounts receivable).
func BuildSettlementLines(debitAcct, creditAcct uuid.UUID, amount decimal.Decimal) ([]JournalLine, error) {
	amount = amount.Round(2)
	if amount.LessThanOrEqual(decimal.Zero) {
		return nil, fmt.Errorf("settlement amount must be positive, got %s", amount)
	}
	return []JournalLine{
		{AccountID: debitAcct, Debit: amount, Credit: decimal.Zero},
		{AccountID: creditAcct, Debit: decimal.Zero, Credit: amount},
	}, nil
}

// PostSaleTx resolves the accounts by number and posts a balanced sale entry inside tx.
// Any missing account is an error, so the caller's transaction must roll back instead of
// committing a business document without its journal. A zero-total sale posts nothing
// and returns (nil, nil).
func (s *Service) PostSaleTx(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, refType string, refID uuid.UUID,
	narration string, branchID *uuid.UUID, debitAcctNo, revenueAcctNo string, total, tax decimal.Decimal) (*JournalEntry, error) {
	return s.PostSaleAtTx(ctx, tx, orgID, refType, refID, narration, branchID, debitAcctNo, revenueAcctNo, total, tax, time.Now().UTC(), PostOptions{})
}

// PostSaleAtTx is PostSaleTx with an explicit entry date and posting options.
func (s *Service) PostSaleAtTx(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, refType string, refID uuid.UUID,
	narration string, branchID *uuid.UUID, debitAcctNo, revenueAcctNo string, total, tax decimal.Decimal,
	entryDate time.Time, opts PostOptions) (*JournalEntry, error) {

	if total.Round(2).IsZero() {
		return nil, nil
	}

	debitID, err := s.GetAccountID(ctx, tx, orgID, debitAcctNo)
	if err != nil {
		return nil, err
	}
	revenueID, err := s.GetAccountID(ctx, tx, orgID, revenueAcctNo)
	if err != nil {
		return nil, err
	}
	taxID := uuid.Nil
	if tax.Round(2).GreaterThan(decimal.Zero) {
		if taxID, err = s.GetAccountID(ctx, tx, orgID, AcctSalesTaxPayable); err != nil {
			return nil, err
		}
	}

	lines, err := BuildSaleLines(debitID, revenueID, taxID, total, tax)
	if err != nil {
		return nil, fmt.Errorf("building %s journal lines: %w", refType, err)
	}
	return s.PostJournalEntryAtTx(ctx, tx, orgID, refType, refID, narration, branchID, lines, entryDate, opts)
}

// PostSettlementTx resolves two accounts by number and posts Dr debitAcctNo / Cr creditAcctNo
// for amount inside tx. A missing account is an error.
func (s *Service) PostSettlementTx(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, refType string, refID uuid.UUID,
	narration string, branchID *uuid.UUID, debitAcctNo, creditAcctNo string, amount decimal.Decimal) (*JournalEntry, error) {
	return s.PostSettlementAtTx(ctx, tx, orgID, refType, refID, narration, branchID, debitAcctNo, creditAcctNo, amount, time.Now().UTC(), PostOptions{})
}

// PostSettlementAtTx is PostSettlementTx with an explicit entry date and posting options.
func (s *Service) PostSettlementAtTx(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, refType string, refID uuid.UUID,
	narration string, branchID *uuid.UUID, debitAcctNo, creditAcctNo string, amount decimal.Decimal,
	entryDate time.Time, opts PostOptions) (*JournalEntry, error) {

	debitID, err := s.GetAccountID(ctx, tx, orgID, debitAcctNo)
	if err != nil {
		return nil, err
	}
	creditID, err := s.GetAccountID(ctx, tx, orgID, creditAcctNo)
	if err != nil {
		return nil, err
	}
	lines, err := BuildSettlementLines(debitID, creditID, amount)
	if err != nil {
		return nil, fmt.Errorf("building %s journal lines: %w", refType, err)
	}
	return s.PostJournalEntryAtTx(ctx, tx, orgID, refType, refID, narration, branchID, lines, entryDate, opts)
}

// BuildSaleReturnLines returns the balanced lines that reverse a sale (credit note / sales return):
//
//	Dr revenueAcct total - tax   (skipped if zero)
//	Dr taxAcct     tax           (skipped if zero)
//	Cr creditAcct  total         (accounts receivable)
//
// It is BuildSaleLines with every side flipped, so the same validation applies.
func BuildSaleReturnLines(creditAcct, revenueAcct, taxAcct uuid.UUID, total, tax decimal.Decimal) ([]JournalLine, error) {
	lines, err := BuildSaleLines(creditAcct, revenueAcct, taxAcct, total, tax)
	if err != nil {
		return nil, err
	}
	for i := range lines {
		lines[i].Debit, lines[i].Credit = lines[i].Credit, lines[i].Debit
	}
	return lines, nil
}

// PostSaleReturnTx resolves the accounts by number and posts a balanced sale-reversal entry
// (Dr revenue, Dr sales tax payable, Cr creditAcctNo) inside tx. A missing account is an error, so
// the caller's transaction must roll back instead of committing a credit note without its journal.
// A zero total posts nothing and returns (nil, nil).
func (s *Service) PostSaleReturnTx(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, refType string, refID uuid.UUID,
	narration string, branchID *uuid.UUID, creditAcctNo, revenueAcctNo string, total, tax decimal.Decimal) (*JournalEntry, error) {
	return s.PostSaleReturnAtTx(ctx, tx, orgID, refType, refID, narration, branchID, creditAcctNo, revenueAcctNo, total, tax, time.Now().UTC(), PostOptions{})
}

// PostSaleReturnAtTx is PostSaleReturnTx with an explicit entry date and posting options.
func (s *Service) PostSaleReturnAtTx(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, refType string, refID uuid.UUID,
	narration string, branchID *uuid.UUID, creditAcctNo, revenueAcctNo string, total, tax decimal.Decimal,
	entryDate time.Time, opts PostOptions) (*JournalEntry, error) {

	if total.Round(2).IsZero() {
		return nil, nil
	}
	creditID, err := s.GetAccountID(ctx, tx, orgID, creditAcctNo)
	if err != nil {
		return nil, err
	}
	revenueID, err := s.GetAccountID(ctx, tx, orgID, revenueAcctNo)
	if err != nil {
		return nil, err
	}
	taxID := uuid.Nil
	if tax.Round(2).GreaterThan(decimal.Zero) {
		if taxID, err = s.GetAccountID(ctx, tx, orgID, AcctSalesTaxPayable); err != nil {
			return nil, err
		}
	}
	lines, err := BuildSaleReturnLines(creditID, revenueID, taxID, total, tax)
	if err != nil {
		return nil, fmt.Errorf("building %s journal lines: %w", refType, err)
	}
	return s.PostJournalEntryAtTx(ctx, tx, orgID, refType, refID, narration, branchID, lines, entryDate, opts)
}

// BuildPOSSaleLines returns the balanced journal lines for a POS sale, splitting
// tender proceeds between cash and non-cash (bank/card/QR) accounts and
// optionally recording COGS/Inventory movement in the same entry.
// Zero-amount lines are omitted.
func BuildPOSSaleLines(cashAcct, bankAcct, revenueAcct, taxAcct, cogsAcct, invAcct uuid.UUID,
	cashPaid, bankPaid, total, tax, cogs decimal.Decimal) ([]JournalLine, error) {
	cashPaid = cashPaid.Round(2)
	bankPaid = bankPaid.Round(2)
	total = total.Round(2)
	tax = tax.Round(2)
	cogs = cogs.Round(2)

	if total.LessThanOrEqual(decimal.Zero) {
		return nil, fmt.Errorf("pos sale total must be positive, got %s", total)
	}
	if cashPaid.IsNegative() || bankPaid.IsNegative() {
		return nil, fmt.Errorf("pos tender amounts cannot be negative (cash=%s bank=%s)", cashPaid, bankPaid)
	}
	if !cashPaid.Add(bankPaid).Equal(total) {
		return nil, fmt.Errorf("pos tender sum (%s + %s) does not equal total (%s)", cashPaid, bankPaid, total)
	}
	if tax.IsNegative() {
		return nil, fmt.Errorf("pos sale tax cannot be negative, got %s", tax)
	}
	if tax.GreaterThan(total) {
		return nil, fmt.Errorf("pos sale tax %s exceeds total %s", tax, total)
	}
	if cogs.IsNegative() {
		return nil, fmt.Errorf("pos cogs cannot be negative, got %s", cogs)
	}
	if cashPaid.GreaterThan(decimal.Zero) && cashAcct == uuid.Nil {
		return nil, errors.New("pos sale has cash tender but no cash account was supplied")
	}
	if bankPaid.GreaterThan(decimal.Zero) && bankAcct == uuid.Nil {
		return nil, errors.New("pos sale has non-cash tender but no bank account was supplied")
	}
	if tax.GreaterThan(decimal.Zero) && taxAcct == uuid.Nil {
		return nil, errors.New("pos sale has tax but no tax account was supplied")
	}
	if cogs.GreaterThan(decimal.Zero) && (cogsAcct == uuid.Nil || invAcct == uuid.Nil) {
		return nil, errors.New("pos sale has cogs but cogs/inventory account was not supplied")
	}

	var lines []JournalLine
	if cashPaid.GreaterThan(decimal.Zero) {
		lines = append(lines, JournalLine{AccountID: cashAcct, Debit: cashPaid, Credit: decimal.Zero})
	}
	if bankPaid.GreaterThan(decimal.Zero) {
		lines = append(lines, JournalLine{AccountID: bankAcct, Debit: bankPaid, Credit: decimal.Zero})
	}
	if revenue := total.Sub(tax); revenue.GreaterThan(decimal.Zero) {
		lines = append(lines, JournalLine{AccountID: revenueAcct, Debit: decimal.Zero, Credit: revenue})
	}
	if tax.GreaterThan(decimal.Zero) {
		lines = append(lines, JournalLine{AccountID: taxAcct, Debit: decimal.Zero, Credit: tax})
	}
	if cogs.GreaterThan(decimal.Zero) {
		lines = append(lines,
			JournalLine{AccountID: cogsAcct, Debit: cogs, Credit: decimal.Zero},
			JournalLine{AccountID: invAcct, Debit: decimal.Zero, Credit: cogs},
		)
	}
	return lines, nil
}

// PostPOSSaleAtTx resolves POS tender, revenue, tax, and optional COGS/inventory
// accounts and posts a single balanced POS sale journal entry inside tx.
func (s *Service) PostPOSSaleAtTx(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, refType string, refID uuid.UUID,
	narration string, branchID *uuid.UUID, cashPaid, bankPaid, total, tax, cogs decimal.Decimal,
	entryDate time.Time, opts PostOptions) (*JournalEntry, error) {

	if total.Round(2).IsZero() {
		return nil, nil
	}

	var (
		cashID, bankID, taxID, cogsID, invID uuid.UUID
		err                                  error
	)
	if cashPaid.Round(2).GreaterThan(decimal.Zero) {
		if cashID, err = s.GetAccountID(ctx, tx, orgID, AcctCash); err != nil {
			return nil, err
		}
	}
	if bankPaid.Round(2).GreaterThan(decimal.Zero) {
		if bankID, err = s.GetAccountID(ctx, tx, orgID, AcctBank); err != nil {
			return nil, err
		}
	}
	revenueID, err := s.GetAccountID(ctx, tx, orgID, AcctPOSRevenue)
	if err != nil {
		return nil, err
	}
	if tax.Round(2).GreaterThan(decimal.Zero) {
		if taxID, err = s.GetAccountID(ctx, tx, orgID, AcctSalesTaxPayable); err != nil {
			return nil, err
		}
	}
	if cogs.Round(2).GreaterThan(decimal.Zero) {
		if cogsID, err = s.GetAccountID(ctx, tx, orgID, AcctCOGS); err != nil {
			return nil, err
		}
		if invID, err = s.GetAccountID(ctx, tx, orgID, AcctInventory); err != nil {
			return nil, err
		}
	}

	lines, err := BuildPOSSaleLines(cashID, bankID, revenueID, taxID, cogsID, invID, cashPaid, bankPaid, total, tax, cogs)
	if err != nil {
		return nil, fmt.Errorf("building %s journal lines: %w", refType, err)
	}
	return s.PostJournalEntryAtTx(ctx, tx, orgID, refType, refID, narration, branchID, lines, entryDate, opts)
}

// BuildCOGSLines returns balanced COGS / Inventory journal lines. When reverse is
// false, it records cost of goods sold (Dr COGS / Cr Inventory); when reverse is
// true, it reverses COGS for restocked returns (Dr Inventory / Cr COGS).
func BuildCOGSLines(cogsAcct, invAcct uuid.UUID, amount decimal.Decimal, reverse bool) ([]JournalLine, error) {
	amount = amount.Round(2)
	if amount.LessThanOrEqual(decimal.Zero) {
		return nil, fmt.Errorf("cogs amount must be positive, got %s", amount)
	}
	if reverse {
		return []JournalLine{
			{AccountID: invAcct, Debit: amount, Credit: decimal.Zero},
			{AccountID: cogsAcct, Debit: decimal.Zero, Credit: amount},
		}, nil
	}
	return []JournalLine{
		{AccountID: cogsAcct, Debit: amount, Credit: decimal.Zero},
		{AccountID: invAcct, Debit: decimal.Zero, Credit: amount},
	}, nil
}

// PostCOGSAtTx posts a COGS/Inventory entry inside tx. Zero or negative amounts
// post nothing and return (nil, nil).
func (s *Service) PostCOGSAtTx(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, refType string, refID uuid.UUID,
	narration string, branchID *uuid.UUID, amount decimal.Decimal, reverse bool,
	entryDate time.Time, opts PostOptions) (*JournalEntry, error) {

	if amount.Round(2).LessThanOrEqual(decimal.Zero) {
		return nil, nil
	}
	cogsID, err := s.GetAccountID(ctx, tx, orgID, AcctCOGS)
	if err != nil {
		return nil, err
	}
	invID, err := s.GetAccountID(ctx, tx, orgID, AcctInventory)
	if err != nil {
		return nil, err
	}
	lines, err := BuildCOGSLines(cogsID, invID, amount, reverse)
	if err != nil {
		return nil, fmt.Errorf("building %s cogs lines: %w", refType, err)
	}
	return s.PostJournalEntryAtTx(ctx, tx, orgID, refType, refID, narration, branchID, lines, entryDate, opts)
}
