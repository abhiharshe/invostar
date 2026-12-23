package billing

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"

	"github.com/google/uuid"
	"github.com/invostar/invostar/internal/inventory"
	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"
)

// Stock movement for B2B invoices, following the POS counter's rules (internal/pos): services move
// nothing, composites that auto-explode move their components, and a shortage is refused unless
// pos.prevent_negative_stock is off.

type stockMove struct {
	variantID uuid.UUID
	qty       decimal.Decimal
	unitCost  decimal.Decimal
}

// explodeStock returns what baseQty of a variant takes off the shelf.
func explodeStock(ctx context.Context, tx pgx.Tx, orgID, variantID uuid.UUID, baseQty decimal.Decimal) ([]stockMove, error) {
	var productID uuid.UUID
	var productType string
	var cost decimal.Decimal
	if err := tx.QueryRow(ctx, `
		SELECT p.id, p.product_type, v.cost_price
		FROM product_variants v JOIN products p ON p.id = v.product_id AND p.organization_id = v.organization_id
		WHERE v.id = $1 AND v.organization_id = $2
	`, variantID, orgID).Scan(&productID, &productType, &cost); err != nil {
		return nil, fmt.Errorf("loading variant for stock movement: %w", err)
	}
	if productType == "service" {
		return nil, nil
	}

	var groupID uuid.UUID
	err := tx.QueryRow(ctx, `
		SELECT id FROM product_groups
		WHERE organization_id = $1 AND product_id = $2 AND is_active = TRUE AND auto_explode_in_pos = TRUE
	`, orgID, productID).Scan(&groupID)
	if errors.Is(err, pgx.ErrNoRows) {
		return []stockMove{{variantID: variantID, qty: baseQty, unitCost: cost}}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("checking product group: %w", err)
	}

	rows, err := tx.Query(ctx, `
		SELECT gi.component_variant_id, gi.quantity, v.cost_price
		FROM product_group_items gi
		JOIN product_variants v ON v.id = gi.component_variant_id AND v.organization_id = gi.organization_id
		WHERE gi.product_group_id = $1 AND gi.organization_id = $2
	`, groupID, orgID)
	if err != nil {
		return nil, fmt.Errorf("loading group components: %w", err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (stockMove, error) {
		var m stockMove
		var perUnit decimal.Decimal
		err := row.Scan(&m.variantID, &perUnit, &m.unitCost)
		m.qty = baseQty.Mul(perUnit)
		return m, err
	})
}

// sortedMoves merges moves of the same variant and orders them so stock rows are always locked in
// the same order.
func sortedMoves(moves []stockMove) []stockMove {
	byVariant := map[uuid.UUID]stockMove{}
	for _, m := range moves {
		if have, ok := byVariant[m.variantID]; ok {
			m.qty = m.qty.Add(have.qty)
		}
		byVariant[m.variantID] = m
	}
	out := make([]stockMove, 0, len(byVariant))
	for _, m := range byVariant {
		out = append(out, m)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].variantID.String() < out[j].variantID.String() })
	return out
}

// moveStock changes one warehouse's stock by delta and records it in the stock ledger.
func moveStock(ctx context.Context, tx pgx.Tx, orgID, warehouseID uuid.UUID, m stockMove, delta decimal.Decimal, refType string, refID, batchSource uuid.UUID) (decimal.Decimal, error) {
	var balance decimal.Decimal
	// The upsert locks the row until commit.
	if err := tx.QueryRow(ctx, `
		INSERT INTO stock_levels (organization_id, warehouse_id, variant_id, quantity_on_hand)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (warehouse_id, variant_id)
		DO UPDATE SET quantity_on_hand = stock_levels.quantity_on_hand + EXCLUDED.quantity_on_hand, updated_at = NOW()
		RETURNING quantity_on_hand
	`, orgID, warehouseID, m.variantID, delta).Scan(&balance); err != nil {
		return decimal.Zero, fmt.Errorf("updating stock level: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO stock_ledger_entries (organization_id, warehouse_id, variant_id, quantity_change, balance_after, unit_cost, reference_type, reference_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
	`, orgID, warehouseID, m.variantID, delta, balance, m.unitCost, refType, refID); err != nil {
		return decimal.Zero, fmt.Errorf("writing stock ledger: %w", err)
	}
	if delta.IsNegative() {
		if err := inventory.DeductBatchesFEFOTx(ctx, tx, orgID, warehouseID, m.variantID, delta.Abs(), batchSource); err != nil {
			return decimal.Zero, err
		}
	} else if err := inventory.RestoreBatchesTx(ctx, tx, orgID, warehouseID, m.variantID, delta, batchSource); err != nil {
		return decimal.Zero, err
	}
	return balance, nil
}

// preventNegativeStock reads the branch, then organization, setting; it defaults to true.
func preventNegativeStock(ctx context.Context, tx pgx.Tx, orgID, branchID uuid.UUID) (bool, error) {
	var raw []byte
	err := tx.QueryRow(ctx, `
		SELECT setting_value FROM system_settings
		WHERE organization_id = $1 AND setting_key = 'pos.prevent_negative_stock'
		  AND register_id IS NULL AND (branch_id = $2 OR branch_id IS NULL)
		ORDER BY (branch_id IS NOT NULL) DESC
		LIMIT 1
	`, orgID, branchID).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return true, nil
	}
	if err != nil {
		return true, fmt.Errorf("reading pos.prevent_negative_stock: %w", err)
	}
	var v bool
	if json.Unmarshal(raw, &v) != nil {
		return true, nil
	}
	return v, nil
}

// issueInvoiceStockTx takes the invoice's saved lines out of its warehouse and returns their cost.
// A shortage returns a *refError (409) and the caller's transaction must roll back.
func issueInvoiceStockTx(ctx context.Context, tx pgx.Tx, orgID, branchID, warehouseID, invoiceID uuid.UUID) (decimal.Decimal, error) {
	rows, err := tx.Query(ctx, `SELECT variant_id, base_quantity FROM invoice_items WHERE invoice_id = $1`, invoiceID)
	if err != nil {
		return decimal.Zero, fmt.Errorf("loading invoice lines: %w", err)
	}
	lines, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (stockMove, error) {
		var m stockMove
		err := row.Scan(&m.variantID, &m.qty)
		return m, err
	})
	if err != nil {
		return decimal.Zero, fmt.Errorf("reading invoice lines: %w", err)
	}

	var moves []stockMove
	for _, l := range lines {
		if !l.qty.IsPositive() {
			return decimal.Zero, &refError{Status: http.StatusBadRequest, Code: "INVALID_QUANTITY", Message: "Every line needs a positive quantity"}
		}
		exploded, err := explodeStock(ctx, tx, orgID, l.variantID, l.qty)
		if err != nil {
			return decimal.Zero, err
		}
		moves = append(moves, exploded...)
	}

	prevent, err := preventNegativeStock(ctx, tx, orgID, branchID)
	if err != nil {
		return decimal.Zero, err
	}
	cost := decimal.Zero
	for _, m := range sortedMoves(moves) {
		balance, err := moveStock(ctx, tx, orgID, warehouseID, m, m.qty.Neg(), "invoice_sale", invoiceID, invoiceID)
		if err != nil {
			return decimal.Zero, err
		}
		if prevent && balance.IsNegative() {
			var sku string
			if err := tx.QueryRow(ctx, `SELECT sku FROM product_variants WHERE id = $1 AND organization_id = $2`, m.variantID, orgID).Scan(&sku); err != nil {
				return decimal.Zero, fmt.Errorf("naming short variant: %w", err)
			}
			return decimal.Zero, &refError{Status: http.StatusConflict, Code: "INSUFFICIENT_STOCK",
				Message: fmt.Sprintf("Not enough stock of %s: %s on hand, %s needed", sku, balance.Add(m.qty), m.qty)}
		}
		cost = cost.Add(m.qty.Mul(m.unitCost))
	}
	return cost, nil
}

// restoreInvoiceStockTx returns what the invoice still holds out of its warehouse: the net of its
// ledger rows, so an invoice that was edited (sale, edit return, sale again) gives back only the
// current quantities. reason names the new ledger rows (invoice_cancel or invoice_edit).
// Invoices issued before stock was deducted have no rows, so nothing is added for them.
func restoreInvoiceStockTx(ctx context.Context, tx pgx.Tx, orgID, warehouseID, invoiceID uuid.UUID, reason string) error {
	rows, err := tx.Query(ctx, `
		SELECT variant_id, -SUM(quantity_change), MAX(unit_cost)
		FROM stock_ledger_entries
		WHERE organization_id = $1 AND reference_type IN ('invoice_sale', 'invoice_edit') AND reference_id = $2
		GROUP BY variant_id
		HAVING SUM(quantity_change) <> 0
	`, orgID, invoiceID)
	if err != nil {
		return fmt.Errorf("loading invoice stock: %w", err)
	}
	moves, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (stockMove, error) {
		var m stockMove
		err := row.Scan(&m.variantID, &m.qty, &m.unitCost)
		return m, err
	})
	if err != nil {
		return fmt.Errorf("reading invoice stock: %w", err)
	}
	for _, m := range sortedMoves(moves) {
		if _, err := moveStock(ctx, tx, orgID, warehouseID, m, m.qty, reason, invoiceID, invoiceID); err != nil {
			return err
		}
	}
	return nil
}
