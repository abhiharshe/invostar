package inventory

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/invostar/invostar/pkg/authctx"
	"github.com/invostar/invostar/pkg/response"
	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"
)

// StockBatch represents a lot/batch stock bucket within a warehouse.
type StockBatch struct {
	ID             uuid.UUID       `json:"id"`
	OrganizationID uuid.UUID       `json:"organization_id"`
	WarehouseID    uuid.UUID       `json:"warehouse_id"`
	WarehouseName  string          `json:"warehouse_name,omitempty"`
	VariantID      uuid.UUID       `json:"variant_id"`
	SKU            string          `json:"sku,omitempty"`
	ProductName    string          `json:"product_name,omitempty"`
	BatchNumber    string          `json:"batch_number"`
	ExpiryDate     *time.Time      `json:"expiry_date,omitempty"`
	QuantityOnHand decimal.Decimal `json:"quantity_on_hand"`
	UnitCost       decimal.Decimal `json:"unit_cost"`
	DaysToExpiry   *int            `json:"days_to_expiry,omitempty"`
	IsExpired      bool            `json:"is_expired"`
	IsExpiringSoon bool            `json:"is_expiring_soon"`
	CreatedAt      time.Time       `json:"created_at"`
}

// UpsertBatchTx adds qtyDelta (usually positive) to a warehouse+variant batch bucket.
func UpsertBatchTx(
	ctx context.Context,
	tx pgx.Tx,
	orgID, warehouseID, variantID uuid.UUID,
	batchNumber string,
	expiryDate *time.Time,
	qtyDelta, unitCost decimal.Decimal,
) error {
	bn := strings.TrimSpace(batchNumber)
	if bn == "" {
		return nil
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO stock_batches (
			organization_id, warehouse_id, variant_id, batch_number,
			expiry_date, quantity_on_hand, unit_cost, created_at, updated_at
		) VALUES ($1, $2, $3, $4, $5, GREATEST($6, 0), $7, NOW(), NOW())
		ON CONFLICT (organization_id, warehouse_id, variant_id, batch_number)
		DO UPDATE SET
			quantity_on_hand = GREATEST(stock_batches.quantity_on_hand + EXCLUDED.quantity_on_hand, 0),
			expiry_date = COALESCE(EXCLUDED.expiry_date, stock_batches.expiry_date),
			unit_cost = CASE WHEN EXCLUDED.unit_cost > 0 THEN EXCLUDED.unit_cost ELSE stock_batches.unit_cost END,
			updated_at = NOW()
	`, orgID, warehouseID, variantID, bn, expiryDate, qtyDelta, unitCost); err != nil {
		return fmt.Errorf("upserting stock batch %s: %w", bn, err)
	}
	return nil
}

// DeductBatchesFEFOTx deducts qty across available batch buckets using FEFO
// (earliest expiry_date first), falling back to FIFO (oldest created_at first) for non-expiring lots.
// Unbatched legacy stock is tolerated: if batch rows hold less than qty, all available batch rows
// are depleted to zero without failing the caller's transaction.
// sourceID is the document taking the stock; RestoreBatchesTx uses it to put the lots back.
func DeductBatchesFEFOTx(
	ctx context.Context,
	tx pgx.Tx,
	orgID, warehouseID, variantID uuid.UUID,
	qty decimal.Decimal,
	sourceID uuid.UUID,
) error {
	if !qty.IsPositive() {
		return nil
	}
	rows, err := tx.Query(ctx, `
		SELECT id, quantity_on_hand
		FROM stock_batches
		WHERE organization_id = $1 AND warehouse_id = $2 AND variant_id = $3
		  AND quantity_on_hand > 0
		ORDER BY expiry_date ASC NULLS LAST, created_at ASC, id ASC
		FOR UPDATE
	`, orgID, warehouseID, variantID)
	if err != nil {
		return fmt.Errorf("loading batches for FEFO deduction: %w", err)
	}
	type batchRow struct {
		id  uuid.UUID
		qty decimal.Decimal
	}
	var batches []batchRow
	for rows.Next() {
		var b batchRow
		if err := rows.Scan(&b.id, &b.qty); err != nil {
			rows.Close()
			return fmt.Errorf("scanning batch row: %w", err)
		}
		batches = append(batches, b)
	}
	rows.Close()

	remaining := qty
	for _, b := range batches {
		if !remaining.IsPositive() {
			break
		}
		take := b.qty
		if remaining.LessThan(take) {
			take = remaining
		}
		if _, err := tx.Exec(ctx, `
			UPDATE stock_batches
			SET quantity_on_hand = quantity_on_hand - $1, updated_at = NOW()
			WHERE id = $2
		`, take, b.id); err != nil {
			return fmt.Errorf("deducting stock batch %s: %w", b.id, err)
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO stock_batch_movements (organization_id, source_id, variant_id, batch_number, expiry_date, unit_cost, quantity)
			SELECT organization_id, $2, variant_id, batch_number, expiry_date, unit_cost, $3
			FROM stock_batches WHERE id = $1
		`, b.id, sourceID, take); err != nil {
			return fmt.Errorf("recording batch movement: %w", err)
		}
		remaining = remaining.Sub(take)
	}
	return nil
}

// RestoreBatchesTx puts up to qty back into the lots that sourceID took, in warehouseID (the
// destination for a transfer receipt), earliest expiry first. Anything sourceID did not take from a
// lot stays unbatched.
func RestoreBatchesTx(
	ctx context.Context,
	tx pgx.Tx,
	orgID, warehouseID, variantID uuid.UUID,
	qty decimal.Decimal,
	sourceID uuid.UUID,
) error {
	if !qty.IsPositive() {
		return nil
	}
	rows, err := tx.Query(ctx, `
		SELECT batch_number, expiry_date, MAX(unit_cost), SUM(quantity)
		FROM stock_batch_movements
		WHERE organization_id = $1 AND source_id = $2 AND variant_id = $3
		GROUP BY batch_number, expiry_date
		HAVING SUM(quantity) > 0
		ORDER BY expiry_date ASC NULLS LAST, batch_number
	`, orgID, sourceID, variantID)
	if err != nil {
		return fmt.Errorf("loading batch movements: %w", err)
	}
	type lot struct {
		number         string
		expiry         *time.Time
		cost, quantity decimal.Decimal
	}
	lots, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (lot, error) {
		var l lot
		err := row.Scan(&l.number, &l.expiry, &l.cost, &l.quantity)
		return l, err
	})
	if err != nil {
		return fmt.Errorf("reading batch movements: %w", err)
	}

	remaining := qty
	for _, l := range lots {
		if !remaining.IsPositive() {
			break
		}
		put := decimal.Min(l.quantity, remaining)
		if err := UpsertBatchTx(ctx, tx, orgID, warehouseID, variantID, l.number, l.expiry, put, l.cost); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO stock_batch_movements (organization_id, source_id, variant_id, batch_number, expiry_date, unit_cost, quantity)
			VALUES ($1, $2, $3, $4, $5, $6, $7)
		`, orgID, sourceID, variantID, l.number, l.expiry, l.cost, put.Neg()); err != nil {
			return fmt.Errorf("recording batch restore: %w", err)
		}
		remaining = remaining.Sub(put)
	}
	return nil
}

// ListBatches handles GET /inventory/batches with optional warehouse_id, variant_id, expiring_days filters.
func (h *Handler) ListBatches(w http.ResponseWriter, r *http.Request) {
	if h.db == nil {
		response.JSON(w, http.StatusOK, []StockBatch{})
		return
	}
	orgID, err := authctx.RequireOrganizationID(r.Context())
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant context")
		return
	}
	q := r.URL.Query()

	sql := `
		SELECT sb.id, sb.organization_id, sb.warehouse_id, COALESCE(w.name, ''),
		       sb.variant_id, COALESCE(pv.sku, ''), COALESCE(p.name, ''),
		       sb.batch_number, sb.expiry_date, sb.quantity_on_hand, sb.unit_cost, sb.created_at
		FROM stock_batches sb
		JOIN warehouses w ON w.id = sb.warehouse_id AND w.organization_id = sb.organization_id
		JOIN product_variants pv ON pv.id = sb.variant_id AND pv.organization_id = sb.organization_id
		JOIN products p ON p.id = pv.product_id AND p.organization_id = sb.organization_id
		WHERE sb.organization_id = $1 AND sb.quantity_on_hand > 0
	`
	args := []any{orgID}
	idx := 2

	if wh := strings.TrimSpace(q.Get("warehouse_id")); wh != "" {
		if id, err := uuid.Parse(wh); err == nil {
			sql += fmt.Sprintf(" AND sb.warehouse_id = $%d", idx)
			args = append(args, id)
			idx++
		}
	}
	if v := strings.TrimSpace(q.Get("variant_id")); v != "" {
		if id, err := uuid.Parse(v); err == nil {
			sql += fmt.Sprintf(" AND sb.variant_id = $%d", idx)
			args = append(args, id)
			idx++
		}
	}
	if exp := strings.TrimSpace(q.Get("expiring_days")); exp != "" {
		if days, err := strconv.Atoi(exp); err == nil && days >= 0 {
			sql += fmt.Sprintf(" AND sb.expiry_date IS NOT NULL AND sb.expiry_date <= CURRENT_DATE + $%d::int", idx)
			args = append(args, days)
			idx++
		}
	}
	sql += " ORDER BY sb.expiry_date ASC NULLS LAST, sb.created_at ASC"

	rows, err := h.db.Query(r.Context(), sql, args...)
	if err != nil {
		slog.Error("listing stock batches", "error", err, "organization_id", orgID)
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to load stock batches")
		return
	}
	defer rows.Close()

	today := time.Now().UTC().Truncate(24 * time.Hour)
	out := make([]StockBatch, 0)
	for rows.Next() {
		var b StockBatch
		if err := rows.Scan(
			&b.ID, &b.OrganizationID, &b.WarehouseID, &b.WarehouseName,
			&b.VariantID, &b.SKU, &b.ProductName,
			&b.BatchNumber, &b.ExpiryDate, &b.QuantityOnHand, &b.UnitCost, &b.CreatedAt,
		); err != nil {
			slog.Error("scanning stock batch", "error", err)
			continue
		}
		if b.ExpiryDate != nil {
			days := int(b.ExpiryDate.UTC().Truncate(24*time.Hour).Sub(today).Hours() / 24)
			b.DaysToExpiry = &days
			b.IsExpired = days < 0
			b.IsExpiringSoon = days >= 0 && days <= 30
		}
		out = append(out, b)
	}
	response.JSON(w, http.StatusOK, out)
}
