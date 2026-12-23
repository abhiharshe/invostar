package pos

import (
	"context"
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
	"github.com/invostar/invostar/internal/inventory"
	"github.com/invostar/invostar/pkg/authctx"
	"github.com/invostar/invostar/pkg/database"
	"github.com/invostar/invostar/pkg/response"
	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"
)

// What happens to returned goods. Only a restock puts them back into stock.
const (
	actionRestock    = "restock"
	actionQuarantine = "quarantine_damaged"
	actionWriteOff   = "write_off"
)

// ReturnRequest asks to refund some units of a completed sale. Amounts are never taken from the
// client: they are derived from what was charged on the original lines.
type ReturnRequest struct {
	RequestID    uuid.UUID           `json:"request_id"` // makes retries safe
	SessionID    uuid.UUID           `json:"session_id"` // the open shift paying the refund
	RefundMethod string              `json:"refund_method"`
	Reason       string              `json:"reason"`
	Items        []ReturnItemRequest `json:"items"`
}

type ReturnItemRequest struct {
	OrderItemID     uuid.UUID       `json:"order_item_id"`
	Quantity        decimal.Decimal `json:"quantity"`
	InventoryAction string          `json:"inventory_action"`
}

// ReturnDetail is the recorded return.
type ReturnDetail struct {
	ID           uuid.UUID       `json:"id"`
	ReturnNumber string          `json:"return_number"`
	OrderID      uuid.UUID       `json:"order_id"`
	RefundAmount decimal.Decimal `json:"refund_amount"`
	TaxAmount    decimal.Decimal `json:"tax_amount"`
	RefundMethod string          `json:"refund_method"`
	Reason       string          `json:"reason"`
	CreatedAt    time.Time       `json:"created_at"`
}

// lineStock is the stock one sale line consumed, in base units, for the whole line.
type lineStock struct {
	VariantID uuid.UUID       `json:"variant_id"`
	Quantity  decimal.Decimal `json:"quantity"`
	UnitCost  decimal.Decimal `json:"unit_cost"`
}

// soldLine is an order line with what it was actually charged and what has come back already.
type soldLine struct {
	id        uuid.UUID
	variantID uuid.UUID
	uomID     uuid.UUID
	factor    decimal.Decimal
	quantity  decimal.Decimal
	unitPrice decimal.Decimal
	total     decimal.Decimal // share of the order total, tax included
	tax       decimal.Decimal
	returned  decimal.Decimal
	stock     []byte
}

// prorate splits total over the weights so the rounded shares always add up to total.
func prorate(total decimal.Decimal, weights []decimal.Decimal) []decimal.Decimal {
	sum := decimal.Zero
	for _, w := range weights {
		sum = sum.Add(w)
	}
	shares := make([]decimal.Decimal, len(weights))
	soFar, allocated := decimal.Zero, decimal.Zero
	for i, w := range weights {
		if !sum.IsPositive() {
			continue
		}
		soFar = soFar.Add(w)
		upTo := total.Mul(soFar).Div(sum).Round(2)
		shares[i] = upTo.Sub(allocated)
		allocated = upTo
	}
	return shares
}

// slice is the part of amount that belongs to returning qty more units after `before` of `of`
// units. Working from cumulative totals means partial returns add up exactly to amount.
func slice(amount, before, qty, of decimal.Decimal) decimal.Decimal {
	upTo := func(n decimal.Decimal) decimal.Decimal { return amount.Mul(n).Div(of).Round(2) }
	return upTo(before.Add(qty)).Sub(upTo(before))
}

// loadSoldLines returns the order's lines. Charged amounts are the order's total and tax shared
// out in proportion to the stored lines, so refunds can never exceed what the customer paid,
// even for orders whose lines were stored before order discounts were spread over them.
func loadSoldLines(ctx context.Context, q querier, orderID uuid.UUID, orderTotal, orderTax decimal.Decimal) ([]soldLine, error) {
	rows, err := q.Query(ctx, `
		SELECT i.id, i.variant_id, i.uom_id, i.uom_conversion_factor, i.quantity, i.unit_price, i.line_total, i.tax_amount,
		       COALESCE((SELECT SUM(ri.quantity_returned) FROM pos_return_items ri WHERE ri.original_order_item_id = i.id), 0),
		       i.stock_deductions
		FROM pos_order_items i
		WHERE i.pos_order_id = $1
		ORDER BY i.created_at, i.id`, orderID)
	if err != nil {
		return nil, fmt.Errorf("loading sold lines: %w", err)
	}
	defer rows.Close()

	var lines []soldLine
	var totals, taxes []decimal.Decimal
	for rows.Next() {
		var l soldLine
		if err := rows.Scan(&l.id, &l.variantID, &l.uomID, &l.factor, &l.quantity, &l.unitPrice, &l.total, &l.tax, &l.returned, &l.stock); err != nil {
			return nil, fmt.Errorf("scanning sold line: %w", err)
		}
		lines = append(lines, l)
		totals = append(totals, l.total)
		taxes = append(taxes, l.tax)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("reading sold lines: %w", err)
	}
	chargedTotals, chargedTaxes := prorate(orderTotal, totals), prorate(orderTax, taxes)
	for i := range lines {
		lines[i].total = chargedTotals[i]
		lines[i].tax = decimal.Min(chargedTaxes[i], chargedTotals[i])
	}
	return lines, nil
}

func validateReturn(req ReturnRequest) error {
	bad := func(code, msg string) error { return newAPIError(http.StatusBadRequest, code, msg) }
	switch {
	case req.RequestID == uuid.Nil:
		return bad("MISSING_REQUEST_ID", "A return needs a request_id")
	case req.RefundMethod != "cash" && req.RefundMethod != "card" && req.RefundMethod != "qr":
		return bad("INVALID_REFUND_METHOD", "Refund method must be cash, card or qr")
	case strings.TrimSpace(req.Reason) == "" || len(req.Reason) > 100:
		return bad("INVALID_REASON", "Give a reason of up to 100 characters")
	case len(req.Items) == 0:
		return bad("EMPTY_RETURN", "Choose at least one item to return")
	}
	seen := map[uuid.UUID]bool{}
	for _, it := range req.Items {
		if !it.Quantity.IsPositive() {
			return bad("INVALID_QUANTITY", "Return quantities must be positive")
		}
		if it.InventoryAction != actionRestock && it.InventoryAction != actionQuarantine && it.InventoryAction != actionWriteOff {
			return bad("INVALID_INVENTORY_ACTION", "Inventory action must be restock, quarantine_damaged or write_off")
		}
		if seen[it.OrderItemID] {
			return bad("DUPLICATE_ITEM", "List each order line once")
		}
		seen[it.OrderItemID] = true
	}
	return nil
}

func loadReturn(ctx context.Context, q querier, orgID, returnID uuid.UUID) (*ReturnDetail, error) {
	d := &ReturnDetail{ID: returnID}
	err := q.QueryRow(ctx, `
		SELECT pr.return_number, pr.original_pos_order_id, pr.total_refund_amount,
		       COALESCE((SELECT SUM(refund_tax_amount) FROM pos_return_items WHERE pos_return_id = pr.id), 0),
		       pr.refund_method, pr.reason, pr.created_at
		FROM pos_returns pr WHERE pr.id = $1 AND pr.organization_id = $2`, returnID, orgID).Scan(
		&d.ReturnNumber, &d.OrderID, &d.RefundAmount, &d.TaxAmount, &d.RefundMethod, &d.Reason, &d.CreatedAt)
	if err != nil {
		return nil, fmt.Errorf("loading return: %w", err)
	}
	return d, nil
}

// stockToRestore is what returning qty more units of the line puts back into stock.
func stockToRestore(ctx context.Context, tx pgx.Tx, orgID, orderID uuid.UUID, l soldLine, qty decimal.Decimal) ([]lineStock, error) {
	share := func(whole decimal.Decimal) decimal.Decimal {
		upTo := func(n decimal.Decimal) decimal.Decimal { return whole.Mul(n).Div(l.quantity).Round(4) }
		return upTo(l.returned.Add(qty)).Sub(upTo(l.returned))
	}
	if l.stock != nil {
		var sold []lineStock
		if err := json.Unmarshal(l.stock, &sold); err != nil {
			return nil, fmt.Errorf("reading line stock: %w", err)
		}
		for i := range sold {
			sold[i].Quantity = share(sold[i].Quantity)
		}
		return sold, nil
	}

	// Sold before lines recorded their stock: the order's ledger tells whether this variant
	// itself left stock. A composite or service sale has no such row.
	var cost decimal.Decimal
	err := tx.QueryRow(ctx, `
		SELECT unit_cost FROM stock_ledger_entries
		WHERE organization_id = $1 AND reference_type = 'pos_sale' AND reference_id = $2 AND variant_id = $3
		LIMIT 1`, orgID, orderID, l.variantID).Scan(&cost)
	if errors.Is(err, pgx.ErrNoRows) {
		var isService bool
		if err := tx.QueryRow(ctx, `
			SELECT p.product_type = 'service' FROM product_variants v JOIN products p ON p.id = v.product_id
			WHERE v.id = $1 AND v.organization_id = $2`, l.variantID, orgID).Scan(&isService); err != nil {
			return nil, fmt.Errorf("checking product type: %w", err)
		}
		if isService {
			return nil, nil
		}
		return nil, newAPIError(http.StatusUnprocessableEntity, "CANNOT_RESTOCK",
			"This line cannot be restocked automatically; record it as damaged or written off")
	}
	if err != nil {
		return nil, fmt.Errorf("reading sale ledger: %w", err)
	}
	return []lineStock{{VariantID: l.variantID, Quantity: qty.Mul(l.factor), UnitCost: cost}}, nil
}

// restock puts goods back into the warehouse and writes the ledger entry.
func restock(ctx context.Context, tx pgx.Tx, orgID, warehouseID, orderID, returnID uuid.UUID, s lineStock) error {
	var balance decimal.Decimal
	if err := tx.QueryRow(ctx, `
		INSERT INTO stock_levels (organization_id, warehouse_id, variant_id, quantity_on_hand)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (warehouse_id, variant_id)
		DO UPDATE SET quantity_on_hand = stock_levels.quantity_on_hand + EXCLUDED.quantity_on_hand, updated_at = NOW()
		RETURNING quantity_on_hand`, orgID, warehouseID, s.VariantID, s.Quantity).Scan(&balance); err != nil {
		return fmt.Errorf("restocking: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO stock_ledger_entries (organization_id, warehouse_id, variant_id, quantity_change, balance_after, unit_cost, reference_type, reference_id)
		VALUES ($1, $2, $3, $4, $5, $6, 'pos_return', $7)`,
		orgID, warehouseID, s.VariantID, s.Quantity, balance, s.UnitCost, returnID); err != nil {
		return fmt.Errorf("writing return stock ledger: %w", err)
	}
	if err := inventory.RestoreBatchesTx(ctx, tx, orgID, warehouseID, s.VariantID, s.Quantity, orderID); err != nil {
		return err
	}
	return nil
}

// createReturnTx records a return: refund, stock and journals, all or nothing. The bool result
// is true when the request id had already been processed.
func (h *Handler) createReturnTx(ctx context.Context, tx pgx.Tx, id authctx.Identity, orderID uuid.UUID, req ReturnRequest) (*ReturnDetail, bool, error) {
	orgID := id.OrganizationID
	if err := validateReturn(req); err != nil {
		return nil, false, err
	}

	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, orgID.String()+req.RequestID.String()); err != nil {
		return nil, false, fmt.Errorf("locking request id: %w", err)
	}
	var existingID, existingOrder uuid.UUID
	err := tx.QueryRow(ctx, `SELECT id, original_pos_order_id FROM pos_returns WHERE organization_id = $1 AND request_id = $2`,
		orgID, req.RequestID).Scan(&existingID, &existingOrder)
	if err == nil {
		if existingOrder != orderID {
			return nil, false, newAPIError(http.StatusConflict, "REQUEST_ID_REUSED", "This request_id belongs to another return")
		}
		d, err := loadReturn(ctx, tx, orgID, existingID)
		return d, true, err
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, false, fmt.Errorf("checking request id: %w", err)
	}

	// Locking the order serializes returns against it, so units cannot be refunded twice.
	var orderNumber, status string
	var customerID *uuid.UUID
	var orderTotal, orderTax decimal.Decimal
	err = tx.QueryRow(ctx, `
		SELECT order_number, status, customer_id, total_amount, tax_amount
		FROM pos_orders WHERE id = $1 AND organization_id = $2 FOR UPDATE`, orderID, orgID).Scan(
		&orderNumber, &status, &customerID, &orderTotal, &orderTax)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, false, newAPIError(http.StatusNotFound, "NOT_FOUND", "Order not found")
	}
	if err != nil {
		return nil, false, fmt.Errorf("locking order: %w", err)
	}
	if status != "completed" {
		return nil, false, newAPIError(http.StatusConflict, "ORDER_NOT_RETURNABLE", "Only completed sales can be returned")
	}

	session, err := loadSession(ctx, tx, orgID, req.SessionID, true)
	if err != nil {
		return nil, false, err
	}
	if err := requireOwner(id, session); err != nil {
		return nil, false, err
	}
	if session.Status != "open" {
		return nil, false, newAPIError(http.StatusConflict, "SESSION_CLOSED", "This shift is closed; open a new shift to refund")
	}

	sold, err := loadSoldLines(ctx, tx, orderID, orderTotal, orderTax)
	if err != nil {
		return nil, false, err
	}
	byID := make(map[uuid.UUID]soldLine, len(sold))
	for _, l := range sold {
		byID[l.id] = l
	}

	type refundLine struct {
		sold       soldLine
		qty        decimal.Decimal
		total, tax decimal.Decimal
		action     string
	}
	refunds := make([]refundLine, 0, len(req.Items))
	refundTotal, refundTax := decimal.Zero, decimal.Zero
	for _, it := range req.Items {
		l, ok := byID[it.OrderItemID]
		if !ok {
			return nil, false, newAPIError(http.StatusBadRequest, "UNKNOWN_ITEM", "That line is not part of this order")
		}
		qty := it.Quantity.Round(4)
		if qty.GreaterThan(l.quantity.Sub(l.returned)) {
			return nil, false, newAPIError(http.StatusConflict, "RETURN_EXCEEDS_SOLD",
				fmt.Sprintf("Only %s can still be returned on that line", l.quantity.Sub(l.returned)))
		}
		r := refundLine{sold: l, qty: qty, action: it.InventoryAction,
			total: slice(l.total, l.returned, qty, l.quantity), tax: slice(l.tax, l.returned, qty, l.quantity)}
		r.tax = decimal.Min(r.tax, r.total)
		refunds = append(refunds, r)
		refundTotal, refundTax = refundTotal.Add(r.total), refundTax.Add(r.tax)
	}

	now := time.Now().UTC()
	seq, err := accounting.NextDocumentSequenceTx(ctx, tx, orgID, accounting.SeqPOSReturn)
	if err != nil {
		return nil, false, err
	}
	returnID := uuid.New()
	returnNumber := fmt.Sprintf("RET-%s-%04d", now.Format("20060102"), seq)
	if _, err := tx.Exec(ctx, `
		INSERT INTO pos_returns (id, organization_id, branch_id, warehouse_id, session_id, return_number, original_pos_order_id,
		                         customer_id, total_refund_amount, refund_method, reason, request_id, created_by_user_id, created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)`,
		returnID, orgID, session.BranchID, session.WarehouseID, session.ID, returnNumber, orderID,
		customerID, refundTotal, req.RefundMethod, strings.TrimSpace(req.Reason), req.RequestID, id.UserID, now); err != nil {
		return nil, false, fmt.Errorf("inserting return: %w", err)
	}

	cogs := decimal.Zero
	restore := map[uuid.UUID]*lineStock{}
	for _, r := range refunds {
		if _, err := tx.Exec(ctx, `
			INSERT INTO pos_return_items (pos_return_id, original_order_item_id, variant_id, uom_id, uom_conversion_factor,
			                              quantity_returned, base_quantity_returned, refund_unit_price, refund_tax_amount,
			                              refund_line_total, inventory_action)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`,
			returnID, r.sold.id, r.sold.variantID, r.sold.uomID, r.sold.factor, r.qty, r.qty.Mul(r.sold.factor),
			r.total.Div(r.qty).Round(4), r.tax, r.total, r.action); err != nil {
			return nil, false, fmt.Errorf("inserting return item: %w", err)
		}
		if r.action != actionRestock {
			continue
		}
		parts, err := stockToRestore(ctx, tx, orgID, orderID, r.sold, r.qty)
		if err != nil {
			return nil, false, err
		}
		for _, p := range parts {
			if !p.Quantity.IsPositive() {
				continue
			}
			cogs = cogs.Add(p.Quantity.Mul(p.UnitCost))
			if have, ok := restore[p.VariantID]; ok {
				have.Quantity = have.Quantity.Add(p.Quantity)
				continue
			}
			restore[p.VariantID] = &p
		}
	}
	// Same lock order as checkout, so the two cannot deadlock.
	for _, s := range sortedStock(restore) {
		if err := restock(ctx, tx, orgID, session.WarehouseID, orderID, returnID, s); err != nil {
			return nil, false, err
		}
	}

	refundAccount := accounting.AcctBank
	if req.RefundMethod == "cash" {
		refundAccount = accounting.AcctCash
	}
	narration := fmt.Sprintf("POS Return %s for Order #%s", returnNumber, orderNumber)
	entry, err := ledger.PostSaleReturnAtTx(ctx, tx, orgID, "pos_return", returnID, narration, &session.BranchID,
		refundAccount, accounting.AcctPOSRevenue, refundTotal, refundTax, now, accounting.PostOptions{})
	if err == nil {
		_, err = ledger.PostCOGSAtTx(ctx, tx, orgID, "pos_return_restock", returnID, narration, &session.BranchID,
			cogs, true, now, accounting.PostOptions{})
	}
	if err != nil {
		slog.Error("posting pos return journal", "error", err, "return_id", returnID, "organization_id", orgID)
		return nil, false, newAPIError(http.StatusInternalServerError, "JOURNAL_POST_FAILED", "Failed to post the return to the ledger; nothing was refunded")
	}
	if entry != nil {
		if _, err := tx.Exec(ctx, `UPDATE pos_returns SET journal_entry_id = $1 WHERE id = $2 AND organization_id = $3`, entry.ID, returnID, orgID); err != nil {
			return nil, false, fmt.Errorf("linking return journal: %w", err)
		}
	}

	d, err := loadReturn(ctx, tx, orgID, returnID)
	return d, false, err
}

// CreateReturn refunds units of a POS sale.
func (h *Handler) CreateReturn(w http.ResponseWriter, r *http.Request) {
	orderID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_ID", "Invalid order id")
		return
	}
	var req ReturnRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_JSON", "Malformed request body")
		return
	}
	if h.db == nil {
		response.Error(w, http.StatusNotImplemented, "NOT_AVAILABLE", "Returns need a database")
		return
	}
	id, _, ok := identityOrFail(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()

	var detail *ReturnDetail
	var duplicate bool
	err = database.WithTransaction(ctx, h.db, func(tx pgx.Tx) error {
		var err error
		detail, duplicate, err = h.createReturnTx(ctx, tx, id, orderID, req)
		return err
	})
	if err != nil {
		writeDBError(w, "processing pos return", err)
		return
	}
	status := http.StatusCreated
	if duplicate {
		status = http.StatusOK
	}
	response.JSON(w, status, detail)
}
