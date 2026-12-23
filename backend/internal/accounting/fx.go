package accounting

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"
)

// PostFXSettlementTx posts a customer/vendor settlement in base currency, booking any realized
// FX gain (AcctFXGain 4080) or loss (AcctFXLoss 6040) when settlementRate != docRate.
//
// For AR (isReceivable=true):
//   baseSettled = amount * settlementRate
//   baseBooked  = amount * docRate
//   fxGainLoss  = baseSettled - baseBooked  (>0 gain, <0 loss)
//   Dr settleAcct baseSettled | Cr controlAcct baseBooked | Cr FXGain (or Dr FXLoss)
//
// For AP (isReceivable=false):
//   baseSettled = amount * settlementRate
//   baseBooked  = amount * docRate
//   fxGainLoss  = baseBooked - baseSettled  (>0 gain, <0 loss)
//   Dr controlAcct baseBooked | Cr settleAcct baseSettled | Cr FXGain (or Dr FXLoss)
func (s *Service) PostFXSettlementTx(
	ctx context.Context,
	tx pgx.Tx,
	orgID uuid.UUID,
	refType string,
	refID uuid.UUID,
	narration string,
	branchID *uuid.UUID,
	settleAcctNo, controlAcctNo string,
	amount, docRate, settlementRate decimal.Decimal,
	isReceivable bool,
) (decimal.Decimal, error) {
	if docRate.LessThanOrEqual(decimal.Zero) {
		docRate = decimal.NewFromInt(1)
	}
	if settlementRate.LessThanOrEqual(decimal.Zero) {
		settlementRate = docRate
	}

	baseBooked := amount.Mul(docRate).Round(2)
	baseSettled := amount.Mul(settlementRate).Round(2)

	if baseBooked.Equal(baseSettled) {
		debitNo, creditNo := settleAcctNo, controlAcctNo
		if !isReceivable {
			debitNo, creditNo = controlAcctNo, settleAcctNo
		}
		if _, err := s.PostSettlementTx(ctx, tx, orgID, refType, refID, narration, branchID, debitNo, creditNo, baseSettled); err != nil {
			return decimal.Zero, err
		}
		return decimal.Zero, nil
	}

	settleID, err := s.GetAccountID(ctx, tx, orgID, settleAcctNo)
	if err != nil {
		return decimal.Zero, err
	}
	controlID, err := s.GetAccountID(ctx, tx, orgID, controlAcctNo)
	if err != nil {
		return decimal.Zero, err
	}

	var fxGainLoss decimal.Decimal
	if isReceivable {
		fxGainLoss = baseSettled.Sub(baseBooked)
	} else {
		fxGainLoss = baseBooked.Sub(baseSettled)
	}

	var lines []JournalLine
	if isReceivable {
		lines = append(lines,
			JournalLine{AccountID: settleID, Debit: baseSettled, Credit: decimal.Zero},
			JournalLine{AccountID: controlID, Debit: decimal.Zero, Credit: baseBooked},
		)
	} else {
		lines = append(lines,
			JournalLine{AccountID: controlID, Debit: baseBooked, Credit: decimal.Zero},
			JournalLine{AccountID: settleID, Debit: decimal.Zero, Credit: baseSettled},
		)
	}

	if fxGainLoss.GreaterThan(decimal.Zero) {
		gainID, err := s.GetAccountID(ctx, tx, orgID, AcctFXGain)
		if err != nil {
			return decimal.Zero, fmt.Errorf("fx gain account: %w", err)
		}
		lines = append(lines, JournalLine{AccountID: gainID, Debit: decimal.Zero, Credit: fxGainLoss})
	} else {
		lossID, err := s.GetAccountID(ctx, tx, orgID, AcctFXLoss)
		if err != nil {
			return decimal.Zero, fmt.Errorf("fx loss account: %w", err)
		}
		lines = append(lines, JournalLine{AccountID: lossID, Debit: fxGainLoss.Abs(), Credit: decimal.Zero})
	}

	if _, err := s.PostJournalEntryAtTx(ctx, tx, orgID, refType, refID, narration, branchID, lines, time.Now().UTC(), PostOptions{}); err != nil {
		return decimal.Zero, err
	}
	return fxGainLoss, nil
}
