package crm

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/invostar/invostar/internal/accounting"
	"github.com/invostar/invostar/internal/billing"
	"github.com/invostar/invostar/pkg/response"
	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"
)

type ProformaInvoice struct {
	ID                uuid.UUID       `json:"id"`
	OrganizationID    uuid.UUID       `json:"organization_id"`
	BranchID          uuid.UUID       `json:"branch_id"`
	BranchName        string          `json:"branch_name,omitempty"`
	ProformaNumber    string          `json:"proforma_number"`
	QuotationID       *uuid.UUID      `json:"quotation_id,omitempty"`
	QuotationNumber   *string         `json:"quotation_number,omitempty"`
	CustomerID        uuid.UUID       `json:"customer_id"`
	CustomerName      string          `json:"customer_name,omitempty"`
	CurrencyCode      string          `json:"currency_code,omitempty"`
	SubtotalAmount    decimal.Decimal `json:"subtotal_amount"`
	TaxAmount         decimal.Decimal `json:"tax_amount"`
	TotalAmount       decimal.Decimal `json:"total_amount"`
	AdvancePaidAmount decimal.Decimal `json:"advance_paid_amount"`
	BalanceDue        decimal.Decimal `json:"balance_due"`
	Status            string          `json:"status"` // 'issued', 'partially_paid', 'fully_paid', 'finalized'
	CreatedAt         time.Time       `json:"created_at"`

	// Only on the single-document read, taken from the linked quotation for printing.
	DiscountAmount decimal.Decimal `json:"discount_amount"`
	Notes          *string         `json:"notes,omitempty"`
	Items          []QuotationItem `json:"items,omitempty"`
}

func writeValidityError(w http.ResponseWriter, err error, attrs ...any) {
	var ce billing.ClientError
	if errors.As(err, &ce) {
		response.Error(w, ce.HTTPStatus(), ce.ErrorCode(), ce.Error())
		return
	}
	slog.Error("checking quotation validity", append([]any{"error", err}, attrs...)...)
	response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to read quotation")
}

func (h *Handler) ConvertQuotationToProforma(w http.ResponseWriter, r *http.Request) {
	orgID, ok := h.getOrgID(w, r)
	if !ok {
		return
	}
	if h.db == nil {
		response.Error(w, http.StatusServiceUnavailable, "NO_DATABASE", "Database connection required")
		return
	}

	qid, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_ID", "Invalid quotation ID")
		return
	}

	ctx := r.Context()
	tx, err := h.db.Begin(ctx)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to begin transaction")
		return
	}
	defer tx.Rollback(ctx)

	var branchID, custID uuid.UUID
	var subtotal, tax, total decimal.Decimal
	var status string
	err = tx.QueryRow(ctx, `
		SELECT branch_id, customer_id, subtotal_amount, tax_amount, total_amount, status
		FROM quotations
		WHERE organization_id = $1 AND id = $2
		FOR UPDATE
	`, orgID, qid).Scan(&branchID, &custID, &subtotal, &tax, &total, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "Quotation not found")
		return
	}
	if err != nil {
		slog.Error("loading quotation for proforma", "error", err, "quotation_id", qid, "organization_id", orgID)
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to read quotation")
		return
	}
	if status == "converted" {
		response.Error(w, http.StatusConflict, "ALREADY_CONVERTED", "This quotation has already been converted")
		return
	}
	if status == "rejected" || status == "expired" {
		response.Error(w, http.StatusConflict, "QUOTATION_CLOSED", "A "+status+" quotation cannot be converted; reopen it first")
		return
	}

	if err := billing.CheckQuotationValidityTx(ctx, tx, orgID, qid); err != nil {
		writeValidityError(w, err, "quotation_id", qid, "organization_id", orgID)
		return
	}

	seq, err := accounting.NextDocumentSequenceTx(ctx, tx, orgID, accounting.SeqProforma)
	if err != nil {
		slog.Error("numbering proforma invoice", "error", err, "organization_id", orgID)
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to number proforma invoice")
		return
	}
	proformaNumber := fmt.Sprintf("PI-%s-%04d", time.Now().Format("20060102"), seq)

	var pi ProformaInvoice
	err = tx.QueryRow(ctx, `
		INSERT INTO proforma_invoices (
			organization_id, branch_id, proforma_number, quotation_id, customer_id,
			subtotal_amount, tax_amount, total_amount, advance_paid_amount, status
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, 0.00, 'issued')
		RETURNING id, organization_id, branch_id, proforma_number, quotation_id, customer_id,
		          subtotal_amount, tax_amount, total_amount, advance_paid_amount, status, created_at
	`, orgID, branchID, proformaNumber, qid, custID, subtotal, tax, total).Scan(
		&pi.ID, &pi.OrganizationID, &pi.BranchID, &pi.ProformaNumber, &pi.QuotationID, &pi.CustomerID,
		&pi.SubtotalAmount, &pi.TaxAmount, &pi.TotalAmount, &pi.AdvancePaidAmount, &pi.Status, &pi.CreatedAt,
	)
	if err != nil {
		slog.Error("creating proforma invoice", "error", err, "organization_id", orgID)
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to create proforma invoice")
		return
	}

	if _, err := tx.Exec(ctx, `UPDATE quotations SET status = 'converted' WHERE id = $1 AND organization_id = $2`, qid, orgID); err != nil {
		slog.Error("marking quotation converted", "error", err, "quotation_id", qid, "organization_id", orgID)
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to update quotation status")
		return
	}

	if err := tx.Commit(ctx); err != nil {
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to commit conversion")
		return
	}

	pi.BalanceDue = pi.TotalAmount.Sub(pi.AdvancePaidAmount)
	response.JSON(w, http.StatusCreated, pi)
}

func (h *Handler) ListProformas(w http.ResponseWriter, r *http.Request) {
	orgID, ok := h.getOrgID(w, r)
	if !ok {
		return
	}
	if h.db == nil {
		response.JSON(w, http.StatusOK, []ProformaInvoice{})
		return
	}

	rows, err := h.db.Query(r.Context(), `
		SELECT pi.id, pi.organization_id, pi.branch_id, b.name, pi.proforma_number,
		       pi.quotation_id, q.quotation_number,
		       pi.customer_id, c.name,
		       pi.subtotal_amount, pi.tax_amount, pi.total_amount, pi.advance_paid_amount,
		       pi.status, pi.created_at,
		       COALESCE(q.currency_code, (SELECT o.currency_code FROM organizations o WHERE o.id = pi.organization_id))
		FROM proforma_invoices pi
		JOIN customers c ON pi.customer_id = c.id AND c.organization_id = pi.organization_id
		JOIN branches b ON pi.branch_id = b.id AND b.organization_id = pi.organization_id
		LEFT JOIN quotations q ON pi.quotation_id = q.id AND q.organization_id = pi.organization_id
		WHERE pi.organization_id = $1
		ORDER BY pi.created_at DESC
	`, orgID)
	if err != nil {
		slog.Error("querying proforma invoices", "error", err, "organization_id", orgID)
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to retrieve proforma invoices")
		return
	}
	defer rows.Close()

	list := make([]ProformaInvoice, 0)
	for rows.Next() {
		var pi ProformaInvoice
		if err := rows.Scan(
			&pi.ID, &pi.OrganizationID, &pi.BranchID, &pi.BranchName, &pi.ProformaNumber,
			&pi.QuotationID, &pi.QuotationNumber,
			&pi.CustomerID, &pi.CustomerName,
			&pi.SubtotalAmount, &pi.TaxAmount, &pi.TotalAmount, &pi.AdvancePaidAmount,
			&pi.Status, &pi.CreatedAt, &pi.CurrencyCode,
		); err != nil {
			slog.Error("scanning proforma invoice row", "error", err)
			continue
		}
		pi.BalanceDue = pi.TotalAmount.Sub(pi.AdvancePaidAmount)
		if pi.BalanceDue.IsNegative() {
			pi.BalanceDue = decimal.Zero
		}
		list = append(list, pi)
	}

	response.JSON(w, http.StatusOK, list)
}

func (h *Handler) CreateProforma(w http.ResponseWriter, r *http.Request) {
	orgID, ok := h.getOrgID(w, r)
	if !ok {
		return
	}

	var req struct {
		BranchID       uuid.UUID       `json:"branch_id"`
		CustomerID     uuid.UUID       `json:"customer_id"`
		QuotationID    *uuid.UUID      `json:"quotation_id,omitempty"`
		SubtotalAmount decimal.Decimal `json:"subtotal_amount"`
		TaxAmount      decimal.Decimal `json:"tax_amount"`
		TotalAmount    decimal.Decimal `json:"total_amount"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_BODY", "Malformed payload")
		return
	}
	if req.CustomerID == uuid.Nil || req.BranchID == uuid.Nil {
		response.Error(w, http.StatusBadRequest, "VALIDATION_ERROR", "Customer and Branch are required")
		return
	}
	if h.db == nil {
		response.Error(w, http.StatusServiceUnavailable, "NO_DATABASE", "Database connection required")
		return
	}
	if req.QuotationID == nil && req.TotalAmount.LessThanOrEqual(decimal.Zero) {
		response.Error(w, http.StatusBadRequest, "VALIDATION_ERROR", "Total amount must be greater than zero")
		return
	}

	ctx := r.Context()
	tx, err := h.db.Begin(ctx)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to start transaction")
		return
	}
	defer tx.Rollback(ctx)

	var okRef bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM branches WHERE id = $1 AND organization_id = $2 AND is_active = TRUE)`, req.BranchID, orgID).Scan(&okRef); err != nil || !okRef {
		response.Error(w, http.StatusUnprocessableEntity, "BRANCH_NOT_FOUND", "The selected branch does not exist or is inactive")
		return
	}
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM customers WHERE id = $1 AND organization_id = $2)`, req.CustomerID, orgID).Scan(&okRef); err != nil || !okRef {
		response.Error(w, http.StatusUnprocessableEntity, "CUSTOMER_NOT_FOUND", "The selected customer does not exist")
		return
	}
	// A proforma for a quotation is that quotation's conversion: the figures come from it, and
	// marking it converted stops it being invoiced a second time.
	if req.QuotationID != nil {
		var branchID, custID uuid.UUID
		var status string
		err := tx.QueryRow(ctx, `
			SELECT branch_id, customer_id, subtotal_amount, tax_amount, total_amount, status
			FROM quotations WHERE id = $1 AND organization_id = $2
			FOR UPDATE
		`, *req.QuotationID, orgID).Scan(&branchID, &custID, &req.SubtotalAmount, &req.TaxAmount, &req.TotalAmount, &status)
		if errors.Is(err, pgx.ErrNoRows) {
			response.Error(w, http.StatusUnprocessableEntity, "QUOTATION_NOT_FOUND", "The selected quotation does not exist")
			return
		}
		if err != nil {
			slog.Error("loading quotation for proforma", "error", err, "organization_id", orgID)
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to read quotation")
			return
		}
		if custID != req.CustomerID {
			response.Error(w, http.StatusUnprocessableEntity, "CUSTOMER_MISMATCH", "The quotation belongs to a different customer")
			return
		}
		switch status {
		case "converted":
			response.Error(w, http.StatusConflict, "ALREADY_CONVERTED", "This quotation has already been converted")
			return
		case "rejected", "expired":
			response.Error(w, http.StatusConflict, "QUOTATION_CLOSED", "A "+status+" quotation cannot be converted; reopen it first")
			return
		}
		if err := billing.CheckQuotationValidityTx(ctx, tx, orgID, *req.QuotationID); err != nil {
			writeValidityError(w, err, "quotation_id", *req.QuotationID, "organization_id", orgID)
			return
		}
		req.BranchID = branchID
		if _, err := tx.Exec(ctx, `UPDATE quotations SET status = 'converted' WHERE id = $1 AND organization_id = $2`, *req.QuotationID, orgID); err != nil {
			slog.Error("marking quotation converted", "error", err, "organization_id", orgID)
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to update quotation status")
			return
		}
	}

	seq, err := accounting.NextDocumentSequenceTx(ctx, tx, orgID, accounting.SeqProforma)
	if err != nil {
		slog.Error("numbering proforma", "error", err, "organization_id", orgID)
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to number proforma invoice")
		return
	}
	proformaNumber := fmt.Sprintf("PI-%s-%04d", time.Now().Format("20060102"), seq)

	var pi ProformaInvoice
	err = tx.QueryRow(ctx, `
		INSERT INTO proforma_invoices (
			organization_id, branch_id, proforma_number, quotation_id, customer_id,
			subtotal_amount, tax_amount, total_amount, advance_paid_amount, status
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, 0.00, 'issued')
		RETURNING id, organization_id, branch_id, proforma_number, quotation_id, customer_id,
		          subtotal_amount, tax_amount, total_amount, advance_paid_amount, status, created_at
	`, orgID, req.BranchID, proformaNumber, req.QuotationID, req.CustomerID,
		req.SubtotalAmount.Round(2), req.TaxAmount.Round(2), req.TotalAmount.Round(2),
	).Scan(
		&pi.ID, &pi.OrganizationID, &pi.BranchID, &pi.ProformaNumber, &pi.QuotationID, &pi.CustomerID,
		&pi.SubtotalAmount, &pi.TaxAmount, &pi.TotalAmount, &pi.AdvancePaidAmount, &pi.Status, &pi.CreatedAt,
	)
	if err != nil {
		slog.Error("creating proforma", "error", err, "organization_id", orgID)
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to create proforma invoice")
		return
	}

	if err := tx.Commit(ctx); err != nil {
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to commit proforma invoice")
		return
	}

	pi.BalanceDue = pi.TotalAmount.Sub(pi.AdvancePaidAmount)
	response.JSON(w, http.StatusCreated, pi)
}

func (h *Handler) GetProforma(w http.ResponseWriter, r *http.Request) {
	orgID, ok := h.getOrgID(w, r)
	if !ok {
		return
	}
	if h.db == nil {
		response.Error(w, http.StatusServiceUnavailable, "NO_DATABASE", "Database connection required")
		return
	}

	pid, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_ID", "Invalid proforma ID")
		return
	}

	var pi ProformaInvoice
	err = h.db.QueryRow(r.Context(), `
		SELECT pi.id, pi.organization_id, pi.branch_id, b.name, pi.proforma_number,
		       pi.quotation_id, q.quotation_number,
		       pi.customer_id, c.name,
		       pi.subtotal_amount, pi.tax_amount, pi.total_amount, pi.advance_paid_amount,
		       pi.status, pi.created_at,
		       COALESCE(q.currency_code, (SELECT o.currency_code FROM organizations o WHERE o.id = pi.organization_id)),
		       COALESCE(q.discount_amount, 0), q.notes
		FROM proforma_invoices pi
		JOIN customers c ON pi.customer_id = c.id AND c.organization_id = pi.organization_id
		JOIN branches b ON pi.branch_id = b.id AND b.organization_id = pi.organization_id
		LEFT JOIN quotations q ON pi.quotation_id = q.id AND q.organization_id = pi.organization_id
		WHERE pi.organization_id = $1 AND pi.id = $2
	`, orgID, pid).Scan(
		&pi.ID, &pi.OrganizationID, &pi.BranchID, &pi.BranchName, &pi.ProformaNumber,
		&pi.QuotationID, &pi.QuotationNumber,
		&pi.CustomerID, &pi.CustomerName,
		&pi.SubtotalAmount, &pi.TaxAmount, &pi.TotalAmount, &pi.AdvancePaidAmount,
		&pi.Status, &pi.CreatedAt, &pi.CurrencyCode, &pi.DiscountAmount, &pi.Notes,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "Proforma invoice not found")
		return
	}
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to get proforma invoice")
		return
	}

	pi.BalanceDue = pi.TotalAmount.Sub(pi.AdvancePaidAmount)
	if pi.BalanceDue.IsNegative() {
		pi.BalanceDue = decimal.Zero
	}
	if pi.QuotationID != nil {
		pi.Items, err = h.quotationItems(r.Context(), orgID, *pi.QuotationID)
		if err != nil {
			slog.Error("loading proforma lines", "error", err, "proforma_id", pid, "organization_id", orgID)
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to get proforma invoice")
			return
		}
	}
	response.JSON(w, http.StatusOK, pi)
}

func (h *Handler) RecordAdvancePayment(w http.ResponseWriter, r *http.Request) {
	orgID, ok := h.getOrgID(w, r)
	if !ok {
		return
	}

	pid, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_ID", "Invalid proforma ID")
		return
	}

	var req struct {
		Amount        decimal.Decimal `json:"amount"`
		PaymentMethod string          `json:"payment_method"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Amount.Round(2).LessThanOrEqual(decimal.Zero) {
		response.Error(w, http.StatusBadRequest, "INVALID_AMOUNT", "Payment amount must be greater than zero")
		return
	}
	req.Amount = req.Amount.Round(2)
	method := strings.TrimSpace(req.PaymentMethod)
	if method == "" {
		method = "bank_transfer"
	}
	switch method {
	case "cash", "bank_transfer", "cheque", "card":
	default:
		response.Error(w, http.StatusBadRequest, "INVALID_PAYMENT_METHOD", "payment_method must be cash, bank_transfer, cheque or card")
		return
	}
	if h.db == nil {
		response.Error(w, http.StatusServiceUnavailable, "NO_DATABASE", "Database connection required")
		return
	}

	ctx := r.Context()
	tx, err := h.db.Begin(ctx)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to start transaction")
		return
	}
	defer tx.Rollback(ctx)

	var (
		branchID       uuid.UUID
		proformaNumber string
		totalAmount    decimal.Decimal
		currentAdvance decimal.Decimal
		status         string
		rate           decimal.Decimal
		quotationID    *uuid.UUID
	)
	err = tx.QueryRow(ctx, `
		SELECT p.branch_id, p.proforma_number, p.total_amount, p.advance_paid_amount, p.status, COALESCE(q.exchange_rate, 1), p.quotation_id
		FROM proforma_invoices p
		LEFT JOIN quotations q ON q.id = p.quotation_id AND q.organization_id = p.organization_id
		WHERE p.organization_id = $1 AND p.id = $2
		FOR UPDATE OF p
	`, orgID, pid).Scan(&branchID, &proformaNumber, &totalAmount, &currentAdvance, &status, &rate, &quotationID)
	if errors.Is(err, pgx.ErrNoRows) {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "Proforma invoice not found")
		return
	}
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to read proforma")
		return
	}
	if status == "finalized" {
		response.Error(w, http.StatusConflict, "ALREADY_FINALIZED", "This proforma invoice has already been finalized")
		return
	}

	if quotationID == nil {
		response.Error(w, http.StatusUnprocessableEntity, "QUOTATION_REQUIRED", "A proforma without a quotation cannot be finalized, so it cannot take an advance")
		return
	}

	newAdvance := currentAdvance.Add(req.Amount).Round(2)
	if newAdvance.GreaterThan(totalAmount) {
		response.Error(w, http.StatusBadRequest, "EXCEEDS_PROFORMA_TOTAL", fmt.Sprintf("Advance payment %s exceeds remaining balance %s", req.Amount.StringFixed(2), totalAmount.Sub(currentAdvance).StringFixed(2)))
		return
	}

	newStatus := "partially_paid"
	if newAdvance.GreaterThanOrEqual(totalAmount) {
		newStatus = "fully_paid"
	}

	if _, err := tx.Exec(ctx, `
		UPDATE proforma_invoices
		SET advance_paid_amount = $3, status = $4
		WHERE organization_id = $1 AND id = $2
	`, orgID, pid, newAdvance, newStatus); err != nil {
		slog.Error("updating proforma advance payment", "error", err, "proforma_id", pid, "organization_id", orgID)
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to update proforma")
		return
	}

	// Prepayment: Dr Cash/Bank, Cr AR. When finalized into a tax invoice, the invoice posts
	// Dr AR (full total) / Cr Revenue + Tax, leaving net AR equal to balance_due.
	settleAcct := accounting.AcctCash
	if method == "bank_transfer" || method == "cheque" {
		settleAcct = accounting.AcctBank
	}
	ledger := accounting.NewService()
	if _, err := ledger.PostSettlementTx(ctx, tx, orgID, "proforma_advance", pid,
		fmt.Sprintf("Advance Payment for Proforma #%s", proformaNumber), &branchID,
		settleAcct, accounting.AcctReceivable, req.Amount.Mul(rate).Round(2)); err != nil {
		if errors.Is(err, accounting.ErrPeriodClosed) {
			response.Error(w, http.StatusConflict, "PERIOD_CLOSED", "The accounting period for today is closed, so the advance payment cannot be recorded")
			return
		}
		slog.Error("posting proforma advance journal", "error", err, "proforma_id", pid, "organization_id", orgID)
		response.Error(w, http.StatusInternalServerError, "JOURNAL_POST_FAILED", "Failed to post the advance payment to the ledger")
		return
	}

	if err := tx.Commit(ctx); err != nil {
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to commit advance payment")
		return
	}

	response.JSON(w, http.StatusOK, map[string]interface{}{
		"proforma_id":         pid,
		"advance_paid_amount": newAdvance,
		"balance_due":         totalAmount.Sub(newAdvance),
		"status":              newStatus,
	})
}

func (h *Handler) FinalizeProforma(w http.ResponseWriter, r *http.Request) {
	orgID, ok := h.getOrgID(w, r)
	if !ok {
		return
	}
	if h.db == nil {
		response.Error(w, http.StatusServiceUnavailable, "NO_DATABASE", "Database connection required")
		return
	}

	pid, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_ID", "Invalid proforma ID")
		return
	}

	var req struct {
		WarehouseID uuid.UUID `json:"warehouse_id"`
	}
	// Optional JSON body; ignore EOF when caller sends empty body.
	_ = json.NewDecoder(r.Body).Decode(&req)

	ctx := r.Context()
	tx, err := h.db.Begin(ctx)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to start transaction")
		return
	}
	defer tx.Rollback(ctx)

	var (
		proformaNumber string
		quotationID    *uuid.UUID
		advancePaid    decimal.Decimal
		status         string
	)
	err = tx.QueryRow(ctx, `
		SELECT proforma_number, quotation_id, advance_paid_amount, status
		FROM proforma_invoices
		WHERE organization_id = $1 AND id = $2
		FOR UPDATE
	`, orgID, pid).Scan(&proformaNumber, &quotationID, &advancePaid, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "Proforma not found")
		return
	}
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to read proforma")
		return
	}
	if status == "finalized" {
		response.Error(w, http.StatusConflict, "ALREADY_FINALIZED", "This proforma invoice has already been finalized")
		return
	}
	if quotationID == nil {
		response.Error(w, http.StatusUnprocessableEntity, "QUOTATION_REQUIRED", "Proforma invoice has no linked quotation lines to finalize into a commercial invoice")
		return
	}

	var sameCustomer bool
	if err := tx.QueryRow(ctx, `
		SELECT q.customer_id = p.customer_id FROM proforma_invoices p
		JOIN quotations q ON q.id = p.quotation_id AND q.organization_id = p.organization_id
		WHERE p.id = $1 AND p.organization_id = $2
	`, pid, orgID).Scan(&sameCustomer); err != nil {
		slog.Error("checking proforma quotation", "error", err, "proforma_id", pid, "organization_id", orgID)
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to read the linked quotation")
		return
	}
	if !sameCustomer {
		response.Error(w, http.StatusUnprocessableEntity, "CUSTOMER_MISMATCH", "The linked quotation belongs to a different customer")
		return
	}

	notes := fmt.Sprintf("Finalized from Proforma %s", proformaNumber)
	inv, err := billing.IssueInvoiceFromQuotationTx(ctx, tx, orgID, req.WarehouseID, *quotationID, &pid, advancePaid, notes)
	if err != nil {
		var ce billing.ClientError
		if errors.As(err, &ce) {
			response.Error(w, ce.HTTPStatus(), ce.ErrorCode(), ce.Error())
			return
		}
		slog.Error("finalizing proforma to invoice", "error", err, "proforma_id", pid, "organization_id", orgID)
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to create commercial invoice")
		return
	}

	if _, err := tx.Exec(ctx, `UPDATE proforma_invoices SET status = 'finalized' WHERE id = $1 AND organization_id = $2`, pid, orgID); err != nil {
		slog.Error("updating proforma status to finalized", "error", err, "proforma_id", pid, "organization_id", orgID)
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to finalize proforma")
		return
	}

	if err := tx.Commit(ctx); err != nil {
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to commit finalization")
		return
	}

	response.JSON(w, http.StatusOK, map[string]interface{}{
		"invoice_id":     inv.ID,
		"invoice_number": inv.InvoiceNumber,
		"total_amount":   inv.TotalAmount,
		"paid_amount":    inv.PaidAmount,
		"balance_due":    inv.BalanceDue,
		"status":         inv.Status,
	})
}
