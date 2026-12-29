package reports

// Database queries shared by the report endpoints and their exports. Every figure comes from the
// organization's own records: no rows means an empty result, and a failed query is returned as an
// error, never replaced by sample or estimated numbers.

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/invostar/invostar/internal/accounting"
	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"
)

// returnsSQL lists the organization's ($1) POS returns and credit notes in base currency: the day, the
// total including tax, and the tax. Rounding matches the credit note's journal entry. An amount-only
// credit note has no lines and so no tax, as in the journal.
const returnsSQL = `
	SELECT pr.created_at::date AS day, pr.total_refund_amount AS total,
	       COALESCE((SELECT SUM(i.refund_tax_amount) FROM pos_return_items i WHERE i.pos_return_id = pr.id), 0) AS tax
	FROM pos_returns pr
	WHERE pr.organization_id = $1
	UNION ALL
	SELECT cn.created_at::date, ROUND(cn.total_amount * inv.exchange_rate, 2),
	       ROUND(COALESCE((SELECT SUM(i.tax_amount) FROM credit_note_items i WHERE i.credit_note_id = cn.id), 0) * inv.exchange_rate, 2)
	FROM credit_notes cn
	JOIN invoices inv ON inv.id = cn.invoice_id AND inv.organization_id = $1
	WHERE cn.organization_id = $1 AND inv.status != 'cancelled'`

// loadSalesSummary totals completed POS orders and non-cancelled invoices, less POS returns and
// credit notes, for all time or for today. A return counts on the day it is made, as in the journal.
// Cost of goods sold is what the journal holds, so it is zero until a cost is posted.
func (h *Handler) loadSalesSummary(ctx context.Context, orgID uuid.UUID, todayOnly bool) (SalesSummary, error) {
	var gross, discount, returned, tax, units, cogs, posAverage decimal.Decimal
	var count, posCount int64
	err := h.db.QueryRow(ctx, `
		WITH sales AS (
			SELECT id, 'pos' AS source, subtotal_amount AS gross, discount_amount AS discount, tax_amount AS tax
			FROM pos_orders
			WHERE organization_id = $1 AND status = 'completed' AND (NOT $2 OR created_at::date = CURRENT_DATE)
			UNION ALL
			SELECT id, 'invoice', ROUND(subtotal_amount * exchange_rate, 2), ROUND(discount_amount * exchange_rate, 2),
			       ROUND(tax_amount * exchange_rate, 2)
			FROM invoices
			WHERE organization_id = $1 AND status != 'cancelled' AND (NOT $2 OR created_at::date = CURRENT_DATE)
		), returns AS (`+returnsSQL+`)
		SELECT COALESCE(SUM(gross), 0), COALESCE(SUM(discount), 0),
		       COALESCE((SELECT SUM(total - tax) FROM returns WHERE NOT $2 OR day = CURRENT_DATE), 0),
		       COALESCE(SUM(tax), 0) - COALESCE((SELECT SUM(tax) FROM returns WHERE NOT $2 OR day = CURRENT_DATE), 0), COUNT(*),
		       COALESCE((SELECT SUM(i.quantity) FROM pos_order_items i JOIN sales s ON s.source = 'pos' AND s.id = i.pos_order_id), 0)
		     + COALESCE((SELECT SUM(i.quantity) FROM invoice_items i JOIN sales s ON s.source = 'invoice' AND s.id = i.invoice_id), 0),
		       COALESCE((
		           SELECT SUM(jl.debit - jl.credit)
		           FROM journal_lines jl
		           JOIN accounts a ON a.id = jl.account_id
		           JOIN journal_entries je ON je.id = jl.journal_entry_id
		           WHERE a.organization_id = $1 AND je.organization_id = $1 AND a.account_number = '5010'
		             AND je.reference_type <> $3
		             AND (NOT $2 OR je.entry_date = CURRENT_DATE)
		       ), 0),
		       COUNT(*) FILTER (WHERE source = 'pos'),
		       COALESCE(ROUND(AVG(gross - discount) FILTER (WHERE source = 'pos'), 2), 0)
		FROM sales
	`, orgID, todayOnly, accounting.RefTypeYearEndClose).Scan(&gross, &discount, &returned, &tax, &count, &units, &cogs, &posCount, &posAverage)
	if err != nil {
		return SalesSummary{}, fmt.Errorf("summing sales: %w", err)
	}
	summary := h.service.CalculateSalesMetrics(gross, discount, returned, tax, cogs, units, count)
	summary.POSOrderCount, summary.POSAverageOrderValue = posCount, posAverage
	return summary, nil
}

// loadTopProducts ranks the variants sold at the POS by sales value, with Pareto grades. Returned units
// come off at the line's own price, and a product returned in full is left out. A product
// is grade A while the value ranked above it is under 80% of the total, B under 95%, then C.
func (h *Handler) loadTopProducts(ctx context.Context, orgID uuid.UUID) ([]ABCClassificationRow, error) {
	rows, err := h.db.Query(ctx, `
		WITH returned AS (
			SELECT ri.original_order_item_id AS item_id, SUM(ri.quantity_returned) AS quantity
			FROM pos_return_items ri
			JOIN pos_returns pr ON pr.id = ri.pos_return_id
			WHERE pr.organization_id = $1
			GROUP BY ri.original_order_item_id
		), kept AS (
			SELECT i.pos_order_id, i.variant_id, i.quantity - COALESCE(r.quantity, 0) AS quantity,
			       ROUND(i.line_total * (1 - COALESCE(r.quantity / NULLIF(i.quantity, 0), 0)), 2) AS line_total
			FROM pos_order_items i
			JOIN pos_orders o ON o.id = i.pos_order_id AND o.organization_id = $1
			LEFT JOIN returned r ON r.item_id = i.id
		)
		SELECT pv.sku, p.name, SUM(i.quantity), COALESCE(pv.retail_price, 0), SUM(i.line_total) AS total_value,
		       SUM(SUM(i.line_total)) OVER () AS all_value
		FROM kept i
		JOIN pos_orders o ON o.id = i.pos_order_id
		JOIN product_variants pv ON pv.id = i.variant_id
		JOIN products p ON p.id = pv.product_id
		WHERE o.organization_id = $1 AND o.status = 'completed' AND p.organization_id = $1
		GROUP BY pv.id, pv.sku, p.name, pv.retail_price
		HAVING SUM(i.quantity) > 0
		ORDER BY total_value DESC, p.name
		LIMIT 10
	`, orgID)
	if err != nil {
		return nil, fmt.Errorf("querying top products: %w", err)
	}
	defer rows.Close()

	hundred := decimal.NewFromInt(100)
	result := []ABCClassificationRow{}
	running := decimal.Zero
	for rows.Next() {
		var item ABCClassificationRow
		var all decimal.Decimal
		if err := rows.Scan(&item.SKU, &item.ProductName, &item.AnnualUnitsSold, &item.UnitSellingPrice, &item.AnnualConsumptionValue, &all); err != nil {
			return nil, fmt.Errorf("reading top products: %w", err)
		}
		before := decimal.Zero
		if all.IsPositive() {
			before = running.Mul(hundred).Div(all)
			running = running.Add(item.AnnualConsumptionValue)
			item.CumulativeValuePct = running.Mul(hundred).Div(all).Round(1)
		}
		switch {
		case before.LessThan(decimal.NewFromInt(80)):
			item.ABCGrade = "A"
		case before.LessThan(decimal.NewFromInt(95)):
			item.ABCGrade = "B"
		default:
			item.ABCGrade = "C"
		}
		result = append(result, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("reading top products: %w", err)
	}
	return result, nil
}

// loadZReport settles the organization's most recently opened shift, or returns nil when no shift
// has ever been opened. The cash arithmetic matches closing a shift in the POS.
func (h *Handler) loadZReport(ctx context.Context, orgID uuid.UUID) (*CashierZReport, error) {
	var (
		shiftID                   uuid.UUID
		openedAt                  time.Time
		closedAt                  *time.Time
		openingFloat              decimal.Decimal
		counted, expected, diff   decimal.NullDecimal
		status, cashier, register string
	)
	err := h.db.QueryRow(ctx, `
		SELECT ps.id, ps.status, ps.opened_at, ps.closed_at, ps.opening_float,
		       ps.closing_cash_counted, ps.closing_cash_expected, ps.variance, u.full_name, r.name
		FROM pos_sessions ps
		JOIN users u ON u.id = ps.cashier_user_id
		JOIN registers r ON r.id = ps.register_id
		WHERE ps.organization_id = $1
		ORDER BY ps.opened_at DESC
		LIMIT 1
	`, orgID).Scan(&shiftID, &status, &openedAt, &closedAt, &openingFloat, &counted, &expected, &diff, &cashier, &register)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("loading latest shift: %w", err)
	}

	tenders, err := h.loadTenders(ctx, orgID, &shiftID)
	if err != nil {
		return nil, err
	}

	var drops, refunds, gross, tax, discount, voidAmount decimal.Decimal
	var voidCount int64
	err = h.db.QueryRow(ctx, `
		SELECT
		  COALESCE((SELECT SUM(amount) FROM pos_safe_drops WHERE session_id = $1 AND organization_id = $2), 0),
		  COALESCE((SELECT SUM(total_refund_amount) FROM pos_returns
		            WHERE session_id = $1 AND organization_id = $2 AND refund_method = 'cash'), 0),
		  COALESCE(SUM(subtotal_amount) FILTER (WHERE status = 'completed'), 0),
		  COALESCE(SUM(tax_amount) FILTER (WHERE status = 'completed'), 0),
		  COALESCE(SUM(discount_amount) FILTER (WHERE status = 'completed'), 0),
		  COUNT(*) FILTER (WHERE status = 'voided'),
		  COALESCE(SUM(total_amount) FILTER (WHERE status = 'voided'), 0)
		FROM pos_orders
		WHERE session_id = $1 AND organization_id = $2
	`, shiftID, orgID).Scan(&drops, &refunds, &gross, &tax, &discount, &voidCount, &voidAmount)
	if err != nil {
		return nil, fmt.Errorf("totalling shift: %w", err)
	}

	end := time.Time{}
	if closedAt != nil {
		end = *closedAt
	}
	rep := h.service.CalculateCashierZReport(shiftID, cashier, register, openedAt, end,
		openingFloat, tenders["cash"], decimal.Zero, drops, refunds, counted.Decimal,
		tenders, gross, tax, discount, voidCount, voidAmount)
	rep.Status = status
	rep.ClosedAt = closedAt
	// A closed shift reports what was recorded when it closed; an open one has not been counted.
	if expected.Valid {
		rep.ExpectedCash = expected.Decimal
	}
	rep.ActualCashCounted, rep.Variance = nil, nil
	if counted.Valid {
		rep.ActualCashCounted = &counted.Decimal
	}
	if diff.Valid {
		rep.Variance = &diff.Decimal
	}
	return &rep, nil
}

// loadTenders totals completed-order payments by method, for one shift or for all time.
func (h *Handler) loadTenders(ctx context.Context, orgID uuid.UUID, shiftID *uuid.UUID) (map[string]decimal.Decimal, error) {
	rows, err := h.db.Query(ctx, `
		SELECT p.payment_method, SUM(p.amount)
		FROM pos_order_payments p
		JOIN pos_orders o ON o.id = p.pos_order_id
		WHERE o.organization_id = $1 AND o.status = 'completed' AND ($2::uuid IS NULL OR o.session_id = $2)
		GROUP BY p.payment_method
	`, orgID, shiftID)
	if err != nil {
		return nil, fmt.Errorf("querying tenders: %w", err)
	}
	defer rows.Close()
	tenders := map[string]decimal.Decimal{}
	for rows.Next() {
		var method string
		var amount decimal.Decimal
		if err := rows.Scan(&method, &amount); err != nil {
			return nil, fmt.Errorf("reading tenders: %w", err)
		}
		tenders[method] = amount
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("reading tenders: %w", err)
	}
	return tenders, nil
}

// loadValuation values stock on hand at each variant's current cost price. There is no separate
// FIFO costing, so the FIFO fields repeat the cost-price figures.
func (h *Handler) loadValuation(ctx context.Context, orgID uuid.UUID) ([]InventoryValuationRow, error) {
	rows, err := h.db.Query(ctx, `
		SELECT pv.sku,
		       COALESCE((SELECT b.barcode FROM barcodes b WHERE b.variant_id = pv.id AND b.organization_id = $1
		                 ORDER BY b.is_primary DESC, b.created_at LIMIT 1), ''),
		       p.name, COALESCE(c.name, 'General'), w.name,
		       sl.quantity_on_hand, COALESCE(pv.cost_price, 0)
		FROM stock_levels sl
		JOIN product_variants pv ON pv.id = sl.variant_id
		JOIN products p ON p.id = pv.product_id
		JOIN warehouses w ON w.id = sl.warehouse_id
		LEFT JOIN categories c ON c.id = p.category_id
		WHERE p.organization_id = $1 AND sl.organization_id = $1
		ORDER BY p.name, pv.sku, w.name
	`, orgID)
	if err != nil {
		return nil, fmt.Errorf("querying valuation: %w", err)
	}
	defer rows.Close()
	list := []InventoryValuationRow{}
	for rows.Next() {
		var row InventoryValuationRow
		var cost decimal.Decimal
		if err := rows.Scan(&row.SKU, &row.Barcode, &row.ProductName, &row.Category, &row.WarehouseName, &row.OnHandQty, &cost); err != nil {
			return nil, fmt.Errorf("reading valuation: %w", err)
		}
		total := row.OnHandQty.Mul(cost).Round(2)
		row.UnitCostWAC, row.UnitCostFIFO = cost, cost
		row.TotalValuationWAC, row.TotalValuationFIFO = total, total
		list = append(list, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("reading valuation: %w", err)
	}
	return list, nil
}

// loadARAging ages each customer's open invoice balances by days past due.
func (h *Handler) loadARAging(ctx context.Context, orgID uuid.UUID) ([]CustomerAgingRow, error) {
	rows, err := h.db.Query(ctx, `
		SELECT
			c.id,
			c.name,
			COALESCE(c.credit_limit, 0),
			MIN(inv.created_at) AS oldest_inv_date,
			COALESCE(SUM(CASE WHEN CURRENT_DATE - inv.due_date <= 30 THEN ROUND(inv.balance_due * inv.exchange_rate, 2) ELSE 0 END), 0) AS cur_bucket,
			COALESCE(SUM(CASE WHEN CURRENT_DATE - inv.due_date > 30 AND CURRENT_DATE - inv.due_date <= 60 THEN ROUND(inv.balance_due * inv.exchange_rate, 2) ELSE 0 END), 0) AS b31_60,
			COALESCE(SUM(CASE WHEN CURRENT_DATE - inv.due_date > 60 AND CURRENT_DATE - inv.due_date <= 90 THEN ROUND(inv.balance_due * inv.exchange_rate, 2) ELSE 0 END), 0) AS b61_90,
			COALESCE(SUM(CASE WHEN CURRENT_DATE - inv.due_date > 90 THEN ROUND(inv.balance_due * inv.exchange_rate, 2) ELSE 0 END), 0) AS b90_plus,
			COALESCE(SUM(ROUND(inv.balance_due * inv.exchange_rate, 2)), 0) AS total_outstanding
		FROM customers c
		JOIN invoices inv ON inv.customer_id = c.id
		WHERE inv.organization_id = $1 AND c.organization_id = $1
		  AND inv.status IN ('issued', 'partially_paid', 'overdue') AND inv.balance_due > 0
		GROUP BY c.id, c.name, c.credit_limit
		ORDER BY total_outstanding DESC, c.name
	`, orgID)
	if err != nil {
		return nil, fmt.Errorf("querying AR aging: %w", err)
	}
	defer rows.Close()
	list := []CustomerAgingRow{}
	for rows.Next() {
		var cust CustomerAgingRow
		var oldest time.Time
		b := &cust.Buckets
		if err := rows.Scan(&cust.CustomerID, &cust.CustomerName, &cust.CreditLimit, &oldest,
			&b.Current, &b.Days31to60, &b.Days61to90, &b.Days90Plus, &b.TotalOutstanding); err != nil {
			return nil, fmt.Errorf("reading AR aging: %w", err)
		}
		cust.OldestInvoiceDate = &oldest
		list = append(list, cust)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("reading AR aging: %w", err)
	}
	return list, nil
}
