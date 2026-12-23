package billing

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/invostar/invostar/internal/accounting"
	"github.com/invostar/invostar/pkg/response"
	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"
)

type paymentResult struct {
	payment InvoicePayment
	paid    decimal.Decimal
	balance decimal.Decimal
	status  string
}

// recordInvoicePaymentTx books one customer payment against one invoice inside the caller's
// transaction: locks the invoice, checks it can take the amount, writes the payment row, updates
// the balance and posts Dr cash/bank, Cr receivables. Client-facing problems are refErrors.
func recordInvoicePaymentTx(ctx context.Context, tx pgx.Tx, orgID, invID uuid.UUID, req RecordPaymentRequest) (*paymentResult, error) {
	var customerID uuid.UUID
	var total, paid, balance, docRate decimal.Decimal
	var status string
	err := tx.QueryRow(ctx, `
		SELECT customer_id, total_amount, paid_amount, balance_due, exchange_rate, status
		FROM invoices WHERE id = $1 AND organization_id = $2
		FOR UPDATE
	`, invID, orgID).Scan(&customerID, &total, &paid, &balance, &docRate, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, &refError{Status: http.StatusNotFound, Code: "NOT_FOUND", Message: "Invoice not found"}
	}
	if err != nil {
		return nil, fmt.Errorf("loading invoice for payment: %w", err)
	}
	if status == statusCancelled {
		return nil, &refError{Status: http.StatusConflict, Code: "INVOICE_CANCELLED", Message: "This invoice is void and cannot take payments"}
	}
	if status == "paid" || balance.LessThanOrEqual(decimal.Zero) {
		return nil, &refError{Status: http.StatusBadRequest, Code: "ALREADY_PAID", Message: "Invoice is already fully settled"}
	}
	if req.Amount.GreaterThan(balance) {
		return nil, &refError{Status: http.StatusBadRequest, Code: "EXCEEDS_BALANCE", Message: fmt.Sprintf("Payment amount %s exceeds balance due %s", req.Amount, balance)}
	}

	newPaid := paid.Add(req.Amount)
	newBalance := total.Sub(newPaid)
	newStatus := "partially_paid"
	if newBalance.LessThanOrEqual(decimal.Zero) {
		newStatus = "paid"
		newBalance = decimal.Zero
	}

	settleRate := req.ExchangeRate
	// Store credit moves no money, so it settles at the invoice's own rate.
	if settleRate.LessThanOrEqual(decimal.Zero) || req.PaymentMethod == "store_credit" {
		settleRate = docRate
	}
	settleRate = settleRate.Round(6)

	seq, err := accounting.NextDocumentSequenceTx(ctx, tx, orgID, accounting.SeqInvoicePayment)
	if err != nil {
		return nil, fmt.Errorf("numbering payment: %w", err)
	}
	number := fmt.Sprintf("PAY-%s-%04d-%s", time.Now().Format("20060102"), seq, strings.ToUpper(uuid.New().String()[:4]))
	payment := InvoicePayment{
		ID: uuid.New(), OrganizationID: orgID, InvoiceID: invID, PaymentNumber: number,
		PaymentDate: time.Now().UTC(), Amount: req.Amount, PaymentMethod: req.PaymentMethod,
		ReferenceCode: req.ReferenceCode, Notes: req.Notes, SettlementExchangeRate: &settleRate, CreatedAt: time.Now().UTC(),
	}

	var fxGainLoss decimal.Decimal
	if req.PaymentMethod != "store_credit" {
		settleAcct := accounting.AcctCash
		if req.PaymentMethod == "bank_transfer" || req.PaymentMethod == "cheque" {
			settleAcct = accounting.AcctBank
		}
		fxGainLoss, err = ledger.PostFXSettlementTx(ctx, tx, orgID, "payment", payment.ID,
			fmt.Sprintf("Customer Payment #%s for Invoice", number), nil,
			settleAcct, accounting.AcctReceivable, req.Amount, docRate, settleRate, true)
		if err != nil {
			if errors.Is(err, accounting.ErrPeriodClosed) {
				return nil, &refError{Status: http.StatusConflict, Code: "PERIOD_CLOSED", Message: "The accounting period for today is closed, so the payment cannot be recorded"}
			}
			slog.Error("posting payment journal entry", "error", err, "payment_id", payment.ID, "organization_id", orgID)
			return nil, &refError{Status: http.StatusInternalServerError, Code: "JOURNAL_POST_FAILED", Message: "Failed to post the payment to the ledger; the payment was not saved"}
		}
	} else {
		var creditBalance decimal.Decimal
		err := tx.QueryRow(ctx, `
			SELECT store_credit_balance
			FROM customers
			WHERE id = $1 AND organization_id = $2
			FOR UPDATE
		`, customerID, orgID).Scan(&creditBalance)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, &refError{Status: http.StatusNotFound, Code: "CUSTOMER_NOT_FOUND", Message: "Customer not found"}
		}
		if err != nil {
			return nil, fmt.Errorf("loading customer store credit: %w", err)
		}
		baseAmount := req.Amount.Mul(docRate).Round(2)
		if creditBalance.LessThan(baseAmount) {
			return nil, &refError{
				Status:  http.StatusUnprocessableEntity,
				Code:    "INSUFFICIENT_STORE_CREDIT",
				Message: fmt.Sprintf("Available store credit (%s) is less than payment amount (%s)", creditBalance.StringFixed(2), baseAmount.StringFixed(2)),
			}
		}
		if _, err := tx.Exec(ctx, `
			UPDATE customers
			SET store_credit_balance = store_credit_balance - $1, updated_at = NOW()
			WHERE id = $2 AND organization_id = $3
		`, baseAmount, customerID, orgID); err != nil {
			return nil, fmt.Errorf("deducting customer store credit: %w", err)
		}
	}
	payment.RealizedFXGainLoss = fxGainLoss

	if _, err := tx.Exec(ctx, `
		INSERT INTO invoice_payments (
			id, organization_id, invoice_id, payment_number, payment_date,
			amount, payment_method, reference_code, notes,
			settlement_exchange_rate, realized_fx_gain_loss, created_at
		) VALUES ($1, $2, $3, $4, CURRENT_DATE, $5, $6, $7, $8, $9, $10, NOW())
	`, payment.ID, orgID, invID, number, req.Amount, req.PaymentMethod, req.ReferenceCode, req.Notes, settleRate, fxGainLoss); err != nil {
		return nil, fmt.Errorf("inserting payment: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		UPDATE invoices SET paid_amount = $1, balance_due = $2, status = $3
		WHERE id = $4 AND organization_id = $5
	`, newPaid, newBalance, newStatus, invID, orgID); err != nil {
		return nil, fmt.Errorf("updating invoice balance: %w", err)
	}
	return &paymentResult{payment: payment, paid: newPaid, balance: newBalance, status: newStatus}, nil
}

// AllocatePaymentRequest splits one customer receipt (a wire, a cheque) across several invoices.
type AllocatePaymentRequest struct {
	CustomerID    uuid.UUID `json:"customer_id"`
	PaymentMethod string    `json:"payment_method"`
	ReferenceCode string    `json:"reference_code,omitempty"`
	Notes         string    `json:"notes,omitempty"`
	Allocations   []struct {
		InvoiceID uuid.UUID       `json:"invoice_id"`
		Amount    decimal.Decimal `json:"amount"`
	} `json:"allocations"`
}

// AllocatePayment records one receipt against several invoices of one customer. All or nothing:
// any invoice that cannot take its share rolls the whole receipt back. Each invoice gets its own
// payment row (so its history is complete) sharing the reference code.
func (h *Handler) AllocatePayment(w http.ResponseWriter, r *http.Request) {
	var req AllocatePaymentRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_JSON", "Malformed request body")
		return
	}
	if req.CustomerID == uuid.Nil {
		response.Error(w, http.StatusBadRequest, "CUSTOMER_REQUIRED", "Choose the customer the payment came from")
		return
	}
	if len(req.Allocations) == 0 {
		response.Error(w, http.StatusBadRequest, "EMPTY_ALLOCATIONS", "Allocate the payment to at least one invoice")
		return
	}
	if strings.TrimSpace(req.PaymentMethod) == "" {
		response.Error(w, http.StatusBadRequest, "PAYMENT_METHOD_REQUIRED", "Choose how the customer paid")
		return
	}
	seen := map[uuid.UUID]bool{}
	ids := make([]uuid.UUID, 0, len(req.Allocations))
	for _, a := range req.Allocations {
		if !a.Amount.IsPositive() {
			response.Error(w, http.StatusBadRequest, "INVALID_AMOUNT", "Every allocation must be greater than zero")
			return
		}
		if seen[a.InvoiceID] {
			response.Error(w, http.StatusBadRequest, "DUPLICATE_INVOICE", "An invoice can appear only once in an allocation")
			return
		}
		seen[a.InvoiceID] = true
		ids = append(ids, a.InvoiceID)
	}
	if h.db == nil {
		response.Error(w, http.StatusServiceUnavailable, "NO_DATABASE", "Allocating payments needs a database")
		return
	}

	orgID := getOrganizationID(r)
	ctx := r.Context()
	tx, err := h.db.Begin(ctx)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "TX_ERROR", "Failed to start database transaction")
		return
	}
	defer tx.Rollback(ctx)

	// Lock every invoice up front in a fixed order, so two overlapping allocations cannot deadlock.
	rows, err := tx.Query(ctx, `
		SELECT id, customer_id FROM invoices
		WHERE organization_id = $1 AND id = ANY($2)
		ORDER BY id FOR UPDATE
	`, orgID, ids)
	if err != nil {
		writeLookupError(w, err, "locking invoices to allocate", "organization_id", orgID)
		return
	}
	owners, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) ([2]uuid.UUID, error) {
		var o [2]uuid.UUID
		err := row.Scan(&o[0], &o[1])
		return o, err
	})
	if err != nil {
		writeLookupError(w, err, "reading invoices to allocate", "organization_id", orgID)
		return
	}
	if len(owners) != len(ids) {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "One of the invoices was not found")
		return
	}
	for _, o := range owners {
		if o[1] != req.CustomerID {
			response.Error(w, http.StatusUnprocessableEntity, "CUSTOMER_MISMATCH", "Every invoice must belong to the customer who paid")
			return
		}
	}

	// Apply in invoice order so the result is the same however the client ordered the list.
	sort.Slice(req.Allocations, func(i, j int) bool {
		return req.Allocations[i].InvoiceID.String() < req.Allocations[j].InvoiceID.String()
	})
	results := make([]map[string]any, 0, len(req.Allocations))
	total := decimal.Zero
	for _, a := range req.Allocations {
		res, err := recordInvoicePaymentTx(ctx, tx, orgID, a.InvoiceID, RecordPaymentRequest{
			Amount: a.Amount, PaymentMethod: req.PaymentMethod, ReferenceCode: req.ReferenceCode, Notes: req.Notes,
		})
		if err != nil {
			var re *refError
			if errors.As(err, &re) {
				response.Error(w, re.Status, re.Code, fmt.Sprintf("Invoice %s: %s", a.InvoiceID, re.Message))
				return
			}
			writeLookupError(w, err, "allocating payment", "invoice_id", a.InvoiceID, "organization_id", orgID)
			return
		}
		total = total.Add(a.Amount)
		results = append(results, map[string]any{
			"invoice_id": a.InvoiceID, "payment": res.payment,
			"paid_amount": res.paid, "balance_due": res.balance, "status": res.status,
		})
	}

	if err := tx.Commit(ctx); err != nil {
		response.Error(w, http.StatusInternalServerError, "COMMIT_ERROR", "Failed to commit the payment allocation")
		return
	}
	response.JSON(w, http.StatusOK, map[string]any{"total_amount": total, "allocations": results})
}
