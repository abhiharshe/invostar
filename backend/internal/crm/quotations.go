package crm

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"

	"github.com/invostar/invostar/internal/accounting"
	"github.com/invostar/invostar/internal/billing"
	"github.com/invostar/invostar/pkg/authctx"
	"github.com/invostar/invostar/pkg/response"
)

// quoteError is a failure the client should see as is (4xx); anything else is a 500.
type quoteError struct {
	Status  int
	Code    string
	Message string
}

func (e *quoteError) Error() string { return e.Message }

func writeQuoteError(w http.ResponseWriter, err error, what string, attrs ...any) {
	var qe *quoteError
	if errors.As(err, &qe) {
		response.Error(w, qe.Status, qe.Code, qe.Message)
		return
	}
	slog.Error(what, append([]any{"error", err}, attrs...)...)
	response.Error(w, http.StatusInternalServerError, "DB_ERROR", "A database error occurred")
}

type quotationTotals struct {
	Subtotal, Discount, Tax, Total decimal.Decimal
}

// quotationTotals validates a quotation request and derives its amounts.
// Subtotal is the gross of the lines; the discount and tax are the header totals the form sends.
func totalsFor(req *CreateQuotationRequest) (quotationTotals, error) {
	bad := func(msg string) error {
		return &quoteError{http.StatusBadRequest, "VALIDATION_ERROR", msg}
	}
	if len(req.Items) == 0 {
		return quotationTotals{}, bad("Add at least one line")
	}
	if req.DiscountAmount.IsNegative() || req.TaxAmount.IsNegative() {
		return quotationTotals{}, bad("Discount and tax cannot be negative")
	}
	gross := decimal.Zero
	for i, it := range req.Items {
		n := i + 1
		switch {
		case !it.Quantity.IsPositive():
			return quotationTotals{}, bad("Every line needs a quantity above zero (line " + itoa(n) + ")")
		case it.UnitPrice.IsNegative():
			return quotationTotals{}, bad("A unit price cannot be negative (line " + itoa(n) + ")")
		case it.DiscountAmount.IsNegative() || it.TaxAmount.IsNegative():
			return quotationTotals{}, bad("A line discount or tax cannot be negative (line " + itoa(n) + ")")
		}
		gross = gross.Add(it.Quantity.Mul(it.UnitPrice))
	}
	subtotal := gross.Round(2)
	if req.DiscountAmount.GreaterThan(subtotal) {
		return quotationTotals{}, bad("The discount cannot exceed the subtotal")
	}
	discount, tax := req.DiscountAmount.Round(2), req.TaxAmount.Round(2)
	return quotationTotals{subtotal, discount, tax, subtotal.Sub(discount).Add(tax)}, nil
}

func itoa(n int) string { return decimal.NewFromInt(int64(n)).String() }

// checkQuotationParties makes sure the customer and branch belong to the organization.
func checkQuotationParties(ctx context.Context, tx pgx.Tx, orgID, customerID, branchID uuid.UUID) error {
	var ok bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM customers WHERE id = $1 AND organization_id = $2)`, customerID, orgID).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return &quoteError{http.StatusBadRequest, "VALIDATION_ERROR", "Customer not found"}
	}
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM branches WHERE id = $1 AND organization_id = $2)`, branchID, orgID).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return &quoteError{http.StatusBadRequest, "VALIDATION_ERROR", "Branch not found"}
	}
	return nil
}

// insertQuotationItemsTx writes every line or returns an error; a line that cannot be saved fails the whole quotation.
func insertQuotationItemsTx(ctx context.Context, tx pgx.Tx, orgID, quotationID uuid.UUID, items []CreateQuotationItemRequest) ([]QuotationItem, error) {
	saved := make([]QuotationItem, 0, len(items))
	for i, it := range items {
		var ok bool
		if err := tx.QueryRow(ctx, `
			SELECT EXISTS (SELECT 1 FROM product_variants WHERE id = $1 AND organization_id = $3)
			   AND EXISTS (SELECT 1 FROM uoms WHERE id = $2 AND organization_id = $3)
		`, it.VariantID, it.UOMID, orgID).Scan(&ok); err != nil {
			return nil, err
		}
		if !ok {
			return nil, &quoteError{http.StatusBadRequest, "VALIDATION_ERROR", "Product or unit not found (line " + itoa(i+1) + ")"}
		}
		factor := it.UOMConversionFactor
		if !factor.IsPositive() {
			factor = decimal.NewFromInt(1)
		}
		lineTotal := it.Quantity.Mul(it.UnitPrice).Sub(it.DiscountAmount).Add(it.TaxAmount).Round(2)

		var qi QuotationItem
		if err := tx.QueryRow(ctx, `
			INSERT INTO quotation_items (
				quotation_id, variant_id, uom_id, uom_conversion_factor,
				quantity, unit_price, discount_amount, tax_amount, line_total
			) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
			RETURNING id, quotation_id, variant_id, uom_id, uom_conversion_factor,
			          quantity, unit_price, discount_amount, tax_amount, line_total
		`, quotationID, it.VariantID, it.UOMID, factor,
			it.Quantity, it.UnitPrice, it.DiscountAmount, it.TaxAmount, lineTotal,
		).Scan(
			&qi.ID, &qi.QuotationID, &qi.VariantID, &qi.UOMID, &qi.UOMConversionFactor,
			&qi.Quantity, &qi.UnitPrice, &qi.DiscountAmount, &qi.TaxAmount, &qi.LineTotal,
		); err != nil {
			return nil, err
		}
		saved = append(saved, qi)
	}
	return saved, nil
}

// UpdateQuotation replaces the lines and amounts of a draft or sent quotation.
// The customer and branch stay as they were; an accepted, rejected, expired or converted quotation is final.
func (h *Handler) UpdateQuotation(w http.ResponseWriter, r *http.Request) {
	orgID, ok := h.getOrgID(w, r)
	if !ok {
		return
	}
	qid, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_ID", "Invalid quotation ID")
		return
	}
	var req CreateQuotationRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_BODY", "Malformed request payload")
		return
	}
	if req.ValidUntil != "" {
		if _, err := time.Parse("2006-01-02", req.ValidUntil); err != nil {
			response.Error(w, http.StatusBadRequest, "VALIDATION_ERROR", "Valid until must be a date (YYYY-MM-DD)")
			return
		}
	}
	totals, err := totalsFor(&req)
	if err != nil {
		writeQuoteError(w, err, "validating quotation update")
		return
	}

	ctx := r.Context()
	tx, err := h.db.Begin(ctx)
	if err != nil {
		writeQuoteError(w, err, "starting quotation update", "organization_id", orgID)
		return
	}
	defer tx.Rollback(ctx)

	var status, number string
	err = tx.QueryRow(ctx, `SELECT status, quotation_number FROM quotations WHERE id = $1 AND organization_id = $2 FOR UPDATE`, qid, orgID).Scan(&status, &number)
	if errors.Is(err, pgx.ErrNoRows) {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "Quotation not found")
		return
	}
	if err != nil {
		writeQuoteError(w, err, "locking quotation", "quotation_id", qid, "organization_id", orgID)
		return
	}
	if status != "draft" && status != "sent" {
		response.Error(w, http.StatusConflict, "NOT_EDITABLE", "Only a draft or sent quotation can be edited (this one is "+status+")")
		return
	}

	cc := strings.ToUpper(strings.TrimSpace(req.CurrencyCode))
	if cc == "" {
		if cc, err = accounting.BaseCurrency(ctx, tx, orgID); err != nil {
			writeQuoteError(w, err, "loading quotation currency", "organization_id", orgID)
			return
		}
	}
	xr := req.ExchangeRate
	if xr.LessThanOrEqual(decimal.Zero) {
		xr = decimal.NewFromInt(1)
	}
	xr = xr.Round(6)

	if _, err := tx.Exec(ctx, `
		UPDATE quotations
		SET valid_until = COALESCE(NULLIF($3, '')::date, valid_until),
		    subtotal_amount = $4, discount_amount = $5, tax_amount = $6, total_amount = $7,
		    currency_code = $8, exchange_rate = $9, notes = $10
		WHERE id = $1 AND organization_id = $2
	`, qid, orgID, req.ValidUntil, totals.Subtotal, totals.Discount, totals.Tax, totals.Total, cc, xr, req.Notes); err != nil {
		writeQuoteError(w, err, "updating quotation", "quotation_id", qid, "organization_id", orgID)
		return
	}
	if _, err := tx.Exec(ctx, `DELETE FROM quotation_items WHERE quotation_id = $1`, qid); err != nil {
		writeQuoteError(w, err, "clearing quotation lines", "quotation_id", qid, "organization_id", orgID)
		return
	}
	if _, err := insertQuotationItemsTx(ctx, tx, orgID, qid, req.Items); err != nil {
		writeQuoteError(w, err, "saving quotation lines", "quotation_id", qid, "organization_id", orgID)
		return
	}

	id, _ := authctx.FromContext(ctx)
	if _, err := tx.Exec(ctx, `
		INSERT INTO audit_logs (organization_id, branch_id, actor_user_id, action, resource_type, resource_id, metadata)
		VALUES ($1, (SELECT branch_id FROM quotations WHERE id = $3), (SELECT id FROM users WHERE id = $2 AND organization_id = $1),
		        'quotation.edit', 'quotation', $3,
		        jsonb_build_object('quotation_number', $4::text, 'status', $5::text, 'new_total', $6::text))
	`, orgID, id.UserID, qid, number, status, totals.Total.StringFixed(2)); err != nil {
		writeQuoteError(w, err, "writing quotation audit log", "quotation_id", qid, "organization_id", orgID)
		return
	}
	if err := tx.Commit(ctx); err != nil {
		writeQuoteError(w, err, "committing quotation update", "quotation_id", qid, "organization_id", orgID)
		return
	}
	response.JSON(w, http.StatusOK, map[string]string{"message": "Quotation updated successfully"})
}

// quotationMoves lists where a quotation may go from each status.
// "converted" is never a target here: only the convert endpoints set it, and it is final.
var quotationMoves = map[string][]string{
	"draft":    {"sent", "rejected", "expired"},
	"sent":     {"accepted", "rejected", "expired", "draft"},
	"rejected": {"draft"},
	"expired":  {"draft"},
}

// UpdateQuotationStatus moves a quotation along its lifecycle: draft, sent, accepted, rejected or expired.
func (h *Handler) UpdateQuotationStatus(w http.ResponseWriter, r *http.Request) {
	orgID, ok := h.getOrgID(w, r)
	if !ok {
		return
	}
	qid, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_ID", "Invalid quotation ID")
		return
	}
	var req struct {
		Status string `json:"status"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_BODY", "Malformed payload")
		return
	}
	switch req.Status {
	case "draft", "sent", "accepted", "rejected", "expired":
	default:
		response.Error(w, http.StatusBadRequest, "INVALID_STATUS", "Invalid quotation status")
		return
	}

	ctx := r.Context()
	tx, err := h.db.Begin(ctx)
	if err != nil {
		writeQuoteError(w, err, "starting quotation status change", "organization_id", orgID)
		return
	}
	defer tx.Rollback(ctx)

	var current string
	err = tx.QueryRow(ctx, `SELECT status FROM quotations WHERE id = $1 AND organization_id = $2 FOR UPDATE`, qid, orgID).Scan(&current)
	if errors.Is(err, pgx.ErrNoRows) {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "Quotation not found")
		return
	}
	if err != nil {
		writeQuoteError(w, err, "locking quotation", "quotation_id", qid, "organization_id", orgID)
		return
	}
	if !canMoveQuotation(current, req.Status) {
		response.Error(w, http.StatusConflict, "INVALID_TRANSITION", "A "+current+" quotation cannot become "+req.Status)
		return
	}
	// Accepting after the date would get around the validity check on conversion.
	if req.Status == "accepted" {
		if err := billing.CheckQuotationValidityTx(ctx, tx, orgID, qid); err != nil {
			writeValidityError(w, err, "quotation_id", qid, "organization_id", orgID)
			return
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE quotations SET status = $3 WHERE id = $1 AND organization_id = $2`, qid, orgID, req.Status); err != nil {
		writeQuoteError(w, err, "changing quotation status", "quotation_id", qid, "organization_id", orgID)
		return
	}
	if err := tx.Commit(ctx); err != nil {
		writeQuoteError(w, err, "committing quotation status", "quotation_id", qid, "organization_id", orgID)
		return
	}
	response.JSON(w, http.StatusOK, map[string]string{"message": "Status updated successfully", "status": req.Status})
}

func canMoveQuotation(from, to string) bool {
	for _, t := range quotationMoves[from] {
		if t == to {
			return true
		}
	}
	return false
}

// quotationItems reads a quotation's lines, scoped to its organization.
func (h *Handler) quotationItems(ctx context.Context, orgID, quotationID uuid.UUID) ([]QuotationItem, error) {
	rows, err := h.db.Query(ctx, `
		SELECT qi.id, qi.quotation_id, qi.variant_id, pv.sku, pv.variant_name, p.name,
		       qi.uom_id, u.code, qi.uom_conversion_factor,
		       qi.quantity, qi.unit_price, qi.discount_amount, qi.tax_amount, qi.line_total
		FROM quotation_items qi
		JOIN quotations q ON q.id = qi.quotation_id AND q.organization_id = $1
		JOIN product_variants pv ON qi.variant_id = pv.id
		JOIN products p ON p.id = pv.product_id
		JOIN uoms u ON qi.uom_id = u.id
		WHERE qi.quotation_id = $2
		ORDER BY qi.created_at ASC
	`, orgID, quotationID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]QuotationItem, 0)
	for rows.Next() {
		var it QuotationItem
		if err := rows.Scan(
			&it.ID, &it.QuotationID, &it.VariantID, &it.SKU, &it.VariantName, &it.ProductName,
			&it.UOMID, &it.UOMCode, &it.UOMConversionFactor,
			&it.Quantity, &it.UnitPrice, &it.DiscountAmount, &it.TaxAmount, &it.LineTotal,
		); err != nil {
			return nil, err
		}
		items = append(items, it)
	}
	return items, rows.Err()
}
