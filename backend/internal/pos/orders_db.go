package pos

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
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
	"github.com/invostar/invostar/internal/inventory"
	"github.com/invostar/invostar/pkg/authctx"
	"github.com/invostar/invostar/pkg/database"
	"github.com/invostar/invostar/pkg/response"
	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"
)

// syncNamespace derives a stable UUID from client sync ids that are not UUIDs themselves
// (older offline queues used ids like "sync-1700000000-ab12c").
var syncNamespace = uuid.MustParse("6f1d2c9e-4a57-4b0e-9a64-0c3a8b1f5d27")

func syncUUID(syncID string) uuid.UUID {
	if u, err := uuid.Parse(syncID); err == nil {
		return u
	}
	return uuid.NewSHA1(syncNamespace, []byte(syncID))
}

// stockDeduction is the base-UOM quantity to remove from one variant for an order.
type stockDeduction struct {
	variantID uuid.UUID
	qty       decimal.Decimal
	unitCost  decimal.Decimal
}

// resolvedLine is an order line after tenant-scoped catalog lookup.
type resolvedLine struct {
	item    OrderItemPayload
	uomID   uuid.UUID
	baseQty decimal.Decimal
	stock   []lineStock
}

func validateOrderRequest(req CreateOrderRequest) (change decimal.Decimal, err error) {
	bad := func(code, msg string) (decimal.Decimal, error) {
		return decimal.Zero, newAPIError(http.StatusBadRequest, code, msg)
	}
	if len(req.Items) == 0 {
		return bad("EMPTY_CART", "Cart must contain at least one line item")
	}
	if len(req.Payments) == 0 {
		return bad("MISSING_PAYMENT", "Payment tender details are required")
	}
	if req.TotalDue.IsNegative() || req.TaxAmount.IsNegative() || req.Subtotal.IsNegative() || req.DiscountAmount.IsNegative() {
		return bad("INVALID_AMOUNT", "Order amounts cannot be negative")
	}
	for i, it := range req.Items {
		switch {
		case !it.Quantity.GreaterThan(decimal.Zero):
			return bad("INVALID_QUANTITY", fmt.Sprintf("Line %d: quantity must be positive", i+1))
		case !it.ConversionFactor.GreaterThan(decimal.Zero):
			return bad("INVALID_UOM_FACTOR", fmt.Sprintf("Line %d: conversion factor must be positive", i+1))
		case it.UnitPrice.IsNegative() || it.DiscountAmount.IsNegative() || it.TaxAmount.IsNegative() || it.LineTotal.IsNegative():
			return bad("INVALID_AMOUNT", fmt.Sprintf("Line %d: amounts cannot be negative", i+1))
		}
	}

	totalPaid, cashTendered := decimal.Zero, decimal.Zero
	for _, p := range req.Payments {
		if !p.Amount.GreaterThan(decimal.Zero) || strings.TrimSpace(p.PaymentMethod) == "" || len(p.PaymentMethod) > 50 {
			return bad("INVALID_PAYMENT", "Each payment needs a method and a positive amount")
		}
		totalPaid = totalPaid.Add(p.Amount)
		if p.PaymentMethod == "cash" {
			cashTendered = cashTendered.Add(p.Amount)
		}
	}
	if totalPaid.LessThan(req.TotalDue) {
		return bad("INSUFFICIENT_PAYMENT", fmt.Sprintf("Payments %s do not cover the total %s", totalPaid, req.TotalDue))
	}
	change = totalPaid.Sub(req.TotalDue)
	if change.GreaterThan(cashTendered) {
		return bad("INVALID_CHANGE", "Change can only be given against cash tendered")
	}
	return change, nil
}

// preventNegativeStock resolves pos.prevent_negative_stock (register, then branch, then
// organization override). It defaults to true, the safe choice, when no setting exists.
func preventNegativeStock(ctx context.Context, q querier, orgID, branchID, registerID uuid.UUID) (bool, error) {
	var raw []byte
	err := q.QueryRow(ctx, `
		SELECT setting_value FROM system_settings
		WHERE organization_id = $1 AND setting_key = 'pos.prevent_negative_stock'
		  AND (register_id = $3 OR (register_id IS NULL AND branch_id = $2) OR (register_id IS NULL AND branch_id IS NULL))
		ORDER BY (register_id IS NOT NULL) DESC, (branch_id IS NOT NULL) DESC
		LIMIT 1`, orgID, branchID, registerID).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return true, nil
	}
	if err != nil {
		return true, fmt.Errorf("reading pos.prevent_negative_stock: %w", err)
	}
	var v bool
	if err := json.Unmarshal(raw, &v); err != nil {
		return true, nil
	}
	return v, nil
}

// resolveLines validates every variant inside the tenant, picks the UOM, and builds the stock
// deduction plan. Composite products with auto-explode deduct their components instead of
// themselves; services deduct nothing. Quantities for the same variant are aggregated.
func resolveLines(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, items []OrderItemPayload) ([]resolvedLine, []stockDeduction, error) {
	lines := make([]resolvedLine, 0, len(items))
	plan := map[uuid.UUID]*stockDeduction{}
	add := func(variantID uuid.UUID, qty, cost decimal.Decimal) {
		line := &lines[len(lines)-1]
		line.stock = append(line.stock, lineStock{VariantID: variantID, Quantity: qty, UnitCost: cost})
		if p, ok := plan[variantID]; ok {
			p.qty = p.qty.Add(qty)
			return
		}
		plan[variantID] = &stockDeduction{variantID: variantID, qty: qty, unitCost: cost}
	}

	for i, it := range items {
		var productID, baseUOM uuid.UUID
		var productType string
		var cost decimal.Decimal
		err := tx.QueryRow(ctx, `
			SELECT p.id, p.product_type, p.base_uom_id, v.cost_price
			FROM product_variants v JOIN products p ON p.id = v.product_id AND p.organization_id = v.organization_id
			WHERE v.id = $1 AND v.organization_id = $2`, it.VariantID, orgID).Scan(&productID, &productType, &baseUOM, &cost)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil, newAPIError(http.StatusBadRequest, "UNKNOWN_VARIANT", fmt.Sprintf("Line %d: product variant not found", i+1))
		}
		if err != nil {
			return nil, nil, fmt.Errorf("resolving variant: %w", err)
		}

		uomID := baseUOM
		if code := strings.TrimSpace(it.UOMCode); code != "" {
			var found uuid.UUID
			if err := tx.QueryRow(ctx, `SELECT id FROM uoms WHERE organization_id = $1 AND code = $2`, orgID, code).Scan(&found); err == nil {
				uomID = found
			} else if !errors.Is(err, pgx.ErrNoRows) {
				return nil, nil, fmt.Errorf("resolving uom: %w", err)
			}
		}
		baseQty := it.Quantity.Mul(it.ConversionFactor)
		lines = append(lines, resolvedLine{item: it, uomID: uomID, baseQty: baseQty})

		if productType == "service" {
			continue
		}

		var groupID uuid.UUID
		err = tx.QueryRow(ctx, `
			SELECT id FROM product_groups
			WHERE organization_id = $1 AND product_id = $2 AND is_active = TRUE AND auto_explode_in_pos = TRUE`,
			orgID, productID).Scan(&groupID)
		if err == nil {
			// Read every component first, then close the cursor, before running further statements.
			rows, qErr := tx.Query(ctx, `
				SELECT gi.component_variant_id, gi.quantity, v.cost_price
				FROM product_group_items gi
				JOIN product_variants v ON v.id = gi.component_variant_id AND v.organization_id = gi.organization_id
				WHERE gi.product_group_id = $1 AND gi.organization_id = $2`, groupID, orgID)
			if qErr != nil {
				return nil, nil, fmt.Errorf("loading group components: %w", qErr)
			}
			type comp struct {
				variantID uuid.UUID
				qty, cost decimal.Decimal
			}
			var comps []comp
			for rows.Next() {
				var c comp
				if sErr := rows.Scan(&c.variantID, &c.qty, &c.cost); sErr != nil {
					rows.Close()
					return nil, nil, fmt.Errorf("scanning group component: %w", sErr)
				}
				comps = append(comps, c)
			}
			rows.Close()
			if rErr := rows.Err(); rErr != nil {
				return nil, nil, fmt.Errorf("reading group components: %w", rErr)
			}
			for _, c := range comps {
				add(c.variantID, baseQty.Mul(c.qty), c.cost)
			}
			continue
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return nil, nil, fmt.Errorf("checking product group: %w", err)
		}
		add(it.VariantID, baseQty, cost)
	}

	out := make([]stockDeduction, 0, len(plan))
	for _, p := range plan {
		out = append(out, *p)
	}
	// Lock stock rows in a stable order so concurrent checkouts cannot deadlock.
	sort.Slice(out, func(i, j int) bool { return out[i].variantID.String() < out[j].variantID.String() })
	return lines, out, nil
}

// sortedStock orders restocked variants the same way checkout locks them.
func sortedStock(m map[uuid.UUID]*lineStock) []lineStock {
	out := make([]lineStock, 0, len(m))
	for _, s := range m {
		out = append(out, *s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].VariantID.String() < out[j].VariantID.String() })
	return out
}

// deductStock locks the stock row, applies the deduction, and appends a ledger entry. It returns
// how much of qty could not be covered by stock on hand (the overdraft).
func deductStock(ctx context.Context, tx pgx.Tx, orgID, warehouseID, orderID uuid.UUID, d stockDeduction, allowNegative bool) (decimal.Decimal, error) {
	if _, err := tx.Exec(ctx, `
		INSERT INTO stock_levels (organization_id, warehouse_id, variant_id, quantity_on_hand)
		VALUES ($1, $2, $3, 0) ON CONFLICT (warehouse_id, variant_id) DO NOTHING`, orgID, warehouseID, d.variantID); err != nil {
		return decimal.Zero, fmt.Errorf("initializing stock level: %w", err)
	}
	var onHand decimal.Decimal
	if err := tx.QueryRow(ctx, `
		SELECT quantity_on_hand FROM stock_levels
		WHERE organization_id = $1 AND warehouse_id = $2 AND variant_id = $3 FOR UPDATE`,
		orgID, warehouseID, d.variantID).Scan(&onHand); err != nil {
		return decimal.Zero, fmt.Errorf("locking stock level: %w", err)
	}

	newBalance := onHand.Sub(d.qty)
	overdraft := decimal.Zero
	if newBalance.IsNegative() {
		if !allowNegative {
			return decimal.Zero, newAPIError(http.StatusConflict, "INSUFFICIENT_STOCK",
				fmt.Sprintf("Insufficient stock for variant %s: %s on hand, %s requested", d.variantID, onHand, d.qty))
		}
		overdraft = decimal.Min(d.qty, newBalance.Neg())
	}

	if _, err := tx.Exec(ctx, `
		UPDATE stock_levels SET quantity_on_hand = $1, updated_at = NOW()
		WHERE organization_id = $2 AND warehouse_id = $3 AND variant_id = $4`,
		newBalance, orgID, warehouseID, d.variantID); err != nil {
		return decimal.Zero, fmt.Errorf("updating stock level: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO stock_ledger_entries (organization_id, warehouse_id, variant_id, quantity_change, balance_after, unit_cost, reference_type, reference_id)
		VALUES ($1, $2, $3, $4, $5, $6, 'pos_sale', $7)`,
		orgID, warehouseID, d.variantID, d.qty.Neg(), newBalance, d.unitCost, orderID); err != nil {
		return decimal.Zero, fmt.Errorf("writing stock ledger: %w", err)
	}
	if err := inventory.DeductBatchesFEFOTx(ctx, tx, orgID, warehouseID, d.variantID, d.qty, orderID); err != nil {
		return decimal.Zero, err
	}
	return overdraft, nil
}

// createOrderTx performs the whole checkout inside tx. offline orders (from sync) are accepted
// even when their session is closed and when they overdraw stock; the overdraft is flagged in
// pos_offline_sync_logs for reconciliation. The bool result is true when the sync id had already
// been processed and the existing order was returned unchanged.
func (h *Handler) createOrderTx(ctx context.Context, tx pgx.Tx, id authctx.Identity, req CreateOrderRequest, offline bool) (*POSOrderDetail, bool, error) {
	orgID := id.OrganizationID
	change, err := validateOrderRequest(req)
	if err != nil {
		return nil, false, err
	}

	var syncID uuid.UUID
	if req.SyncID != "" {
		syncID = syncUUID(req.SyncID)
		// Serialize concurrent submissions of the same sync id, then return the original order.
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, orgID.String()+syncID.String()); err != nil {
			return nil, false, fmt.Errorf("locking sync id: %w", err)
		}
		var existing *uuid.UUID
		err := tx.QueryRow(ctx, `SELECT pos_order_id FROM pos_offline_sync_logs WHERE organization_id = $1 AND sync_id = $2`, orgID, syncID).Scan(&existing)
		if err == nil && existing != nil {
			detail, err := loadOrderDetail(ctx, tx, orgID, *existing)
			return detail, true, err
		}
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, false, fmt.Errorf("checking sync id: %w", err)
		}
	} else if offline {
		return nil, false, newAPIError(http.StatusBadRequest, "MISSING_SYNC_ID", "Offline orders must carry a sync_id")
	}

	session, err := loadSession(ctx, tx, orgID, req.SessionID, true)
	if err != nil {
		return nil, false, err
	}
	if !offline {
		if err := requireOwner(id, session); err != nil {
			return nil, false, err
		}
		if session.Status != "open" {
			return nil, false, newAPIError(http.StatusConflict, "SESSION_CLOSED", "This shift is closed; open a new shift to sell")
		}
	}
	if req.RegisterID != uuid.Nil && req.RegisterID != session.RegisterID {
		return nil, false, newAPIError(http.StatusBadRequest, "REGISTER_MISMATCH", "The session does not belong to this register")
	}
	if req.CustomerID != nil {
		var ok bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM customers WHERE id = $1 AND organization_id = $2)`, *req.CustomerID, orgID).Scan(&ok); err != nil {
			return nil, false, fmt.Errorf("checking customer: %w", err)
		}
		if !ok {
			return nil, false, newAPIError(http.StatusBadRequest, "INVALID_CUSTOMER", "Customer not found")
		}
	}

	lines, plan, err := resolveLines(ctx, tx, orgID, req.Items)
	if err != nil {
		return nil, false, err
	}

	orderID := uuid.New()
	createdAt := time.Now().UTC()
	if offline && req.CreatedAt != nil {
		createdAt = req.CreatedAt.UTC()
	}
	orderNumber := fmt.Sprintf("POS-%s-%s", createdAt.Format("20060102"), strings.ToUpper(strings.ReplaceAll(orderID.String(), "-", "")[:6]))

	totalPaid := decimal.Zero
	for _, p := range req.Payments {
		totalPaid = totalPaid.Add(p.Amount)
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO pos_orders (
			id, organization_id, branch_id, warehouse_id, session_id, order_number, customer_id,
			subtotal_amount, discount_amount, tax_amount, total_amount, paid_amount, change_amount, status, created_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,'completed',$14)`,
		orderID, orgID, session.BranchID, session.WarehouseID, session.ID, orderNumber, req.CustomerID,
		req.Subtotal.Round(2), req.DiscountAmount.Round(2), req.TaxAmount.Round(2), req.TotalDue.Round(2),
		totalPaid.Round(2), change.Round(2), createdAt); err != nil {
		return nil, false, fmt.Errorf("inserting pos order: %w", err)
	}

	for _, l := range lines {
		// An empty list (a service) is stored as [], so NULL only ever means "not recorded".
		used, err := json.Marshal(append([]lineStock{}, l.stock...))
		if err != nil {
			return nil, false, fmt.Errorf("encoding line stock: %w", err)
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO pos_order_items (pos_order_id, variant_id, uom_id, uom_conversion_factor, quantity, base_quantity,
			                             unit_price, line_discount, tax_amount, line_total, stock_deductions)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`,
			orderID, l.item.VariantID, l.uomID, l.item.ConversionFactor, l.item.Quantity, l.baseQty,
			l.item.UnitPrice, l.item.DiscountAmount.Round(2), l.item.TaxAmount.Round(2), l.item.LineTotal.Round(2), used); err != nil {
			return nil, false, fmt.Errorf("inserting pos order item: %w", err)
		}
	}

	// Change is handed back out of cash, so cash payments store the amount actually kept.
	changeLeft := change
	cashPaid := decimal.Zero
	bankPaid := decimal.Zero
	for _, p := range req.Payments {
		applied := p.Amount
		if p.PaymentMethod == "cash" && changeLeft.GreaterThan(decimal.Zero) {
			take := decimal.Min(changeLeft, p.Amount)
			applied = p.Amount.Sub(take)
			changeLeft = changeLeft.Sub(take)
		}
		if p.PaymentMethod == "cash" {
			cashPaid = cashPaid.Add(applied)
		} else {
			bankPaid = bankPaid.Add(applied)
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO pos_order_payments (pos_order_id, payment_method, amount, tendered_amount, reference_code)
			VALUES ($1,$2,$3,$4,NULLIF($5,''))`,
			orderID, p.PaymentMethod, applied.Round(2), p.Amount.Round(2), p.ReferenceCode); err != nil {
			return nil, false, fmt.Errorf("inserting pos payment: %w", err)
		}
	}

	prevent, err := preventNegativeStock(ctx, tx, orgID, session.BranchID, session.RegisterID)
	if err != nil {
		return nil, false, err
	}
	allowNegative := offline || !prevent
	overdraft := decimal.Zero
	totalCOGS := decimal.Zero
	for _, d := range plan {
		od, err := deductStock(ctx, tx, orgID, session.WarehouseID, orderID, d, allowNegative)
		if err != nil {
			return nil, false, err
		}
		overdraft = overdraft.Add(od)
		totalCOGS = totalCOGS.Add(d.qty.Mul(d.unitCost))
	}

	if _, err := ledger.PostPOSSaleAtTx(ctx, tx, orgID, "pos_order", orderID,
		fmt.Sprintf("POS Checkout Sale Order #%s", orderNumber), &session.BranchID,
		cashPaid, bankPaid, req.TotalDue, req.TaxAmount, totalCOGS, createdAt, accounting.PostOptions{}); err != nil {
		slog.Error("posting pos sale journal entry", "error", err, "order_id", orderID, "organization_id", orgID)
		return nil, false, newAPIError(http.StatusInternalServerError, "JOURNAL_POST_FAILED", "Failed to post the sale to the ledger; the sale was not saved")
	}

	if req.SyncID != "" {
		status, reason := "success", ""
		if overdraft.GreaterThan(decimal.Zero) && offline {
			status, reason = "overdraft_flagged", "Offline sale exceeded stock on hand at sync time"
		}
		receipt := strings.TrimSpace(req.ReceiptNumber)
		if receipt == "" {
			receipt = orderNumber
		}
		clientAt := createdAt
		if req.CreatedAt != nil {
			clientAt = req.CreatedAt.UTC()
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO pos_offline_sync_logs (organization_id, branch_id, register_id, sync_id, offline_receipt_number, pos_order_id,
			                                   client_created_at, status, inventory_variance_qty, variance_reason)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,NULLIF($10,''))`,
			orgID, session.BranchID, session.RegisterID, syncID, receipt, orderID, clientAt, status, overdraft, reason); err != nil {
			return nil, false, fmt.Errorf("recording sync log: %w", err)
		}
	}

	detail, err := loadOrderDetail(ctx, tx, orgID, orderID)
	return detail, false, err
}

// loadOrderDetail rebuilds the receipt for an order, scoped to the organization.
func loadOrderDetail(ctx context.Context, q querier, orgID, orderID uuid.UUID) (*POSOrderDetail, error) {
	o := &POSOrderDetail{ID: orderID}
	err := q.QueryRow(ctx, `
		SELECT o.order_number, s.register_id, r.code, COALESCE(u.full_name, ''), COALESCE(c.name, ''),
		       o.subtotal_amount, o.tax_amount, o.discount_amount, o.total_amount, o.change_amount, o.created_at
		FROM pos_orders o
		JOIN pos_sessions s ON s.id = o.session_id
		JOIN registers r ON r.id = s.register_id
		LEFT JOIN users u ON u.id = s.cashier_user_id
		LEFT JOIN customers c ON c.id = o.customer_id
		WHERE o.id = $1 AND o.organization_id = $2`, orderID, orgID).Scan(
		&o.OrderNumber, &o.RegisterID, &o.RegisterCode, &o.CashierName, &o.CustomerName,
		&o.Subtotal, &o.TaxAmount, &o.DiscountAmount, &o.TotalDue, &o.ChangeGiven, &o.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, newAPIError(http.StatusNotFound, "NOT_FOUND", "Order receipt not found")
	}
	if err != nil {
		return nil, fmt.Errorf("loading order: %w", err)
	}
	if o.CustomerName == "" {
		o.CustomerName = "Guest / Walk-In Customer"
	}

	itemRows, err := q.Query(ctx, `
		SELECT i.variant_id, v.sku, p.name, v.variant_name, i.quantity, COALESCE(u.code, ''), i.uom_conversion_factor,
		       i.unit_price, i.line_discount, i.tax_amount, i.line_total, i.id,
		       COALESCE((SELECT SUM(ri.quantity_returned) FROM pos_return_items ri WHERE ri.original_order_item_id = i.id), 0)
		FROM pos_order_items i
		JOIN product_variants v ON v.id = i.variant_id
		JOIN products p ON p.id = v.product_id
		LEFT JOIN uoms u ON u.id = i.uom_id
		WHERE i.pos_order_id = $1 ORDER BY i.created_at, i.id`, orderID)
	if err != nil {
		return nil, fmt.Errorf("loading order items: %w", err)
	}
	for itemRows.Next() {
		var it OrderItemPayload
		if err := itemRows.Scan(&it.VariantID, &it.SKU, &it.ProductName, &it.VariantName, &it.Quantity, &it.UOMCode,
			&it.ConversionFactor, &it.UnitPrice, &it.DiscountAmount, &it.TaxAmount, &it.LineTotal, &it.ID, &it.ReturnedQuantity); err != nil {
			itemRows.Close()
			return nil, fmt.Errorf("scanning order item: %w", err)
		}
		o.Items = append(o.Items, it)
	}
	itemRows.Close()
	if err := itemRows.Err(); err != nil {
		return nil, fmt.Errorf("reading order items: %w", err)
	}
	charged, err := loadSoldLines(ctx, q, orderID, o.TotalDue, o.TaxAmount)
	if err != nil {
		return nil, err
	}
	chargedByID := make(map[uuid.UUID]decimal.Decimal, len(charged))
	for _, l := range charged {
		chargedByID[l.id] = l.total
	}
	for i := range o.Items {
		total := chargedByID[*o.Items[i].ID]
		o.Items[i].ChargedTotal = &total
	}

	payRows, err := q.Query(ctx, `
		SELECT payment_method, tendered_amount, COALESCE(reference_code, '')
		FROM pos_order_payments WHERE pos_order_id = $1 ORDER BY created_at, id`, orderID)
	if err != nil {
		return nil, fmt.Errorf("loading order payments: %w", err)
	}
	for payRows.Next() {
		var p PaymentPayload
		if err := payRows.Scan(&p.PaymentMethod, &p.Amount, &p.ReferenceCode); err != nil {
			payRows.Close()
			return nil, fmt.Errorf("scanning order payment: %w", err)
		}
		o.Payments = append(o.Payments, p)
	}
	payRows.Close()
	if err := payRows.Err(); err != nil {
		return nil, fmt.Errorf("reading order payments: %w", err)
	}

	sum := sha256.Sum256([]byte(fmt.Sprintf("%s|%s|%d", o.OrderNumber, o.TotalDue.StringFixed(2), o.CreatedAt.Unix())))
	o.ReceiptHash = hex.EncodeToString(sum[:])
	return o, nil
}

func (h *Handler) createOrderDB(w http.ResponseWriter, r *http.Request, req CreateOrderRequest) {
	id, _, ok := identityOrFail(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()

	var detail *POSOrderDetail
	var duplicate bool
	err := database.WithTransaction(ctx, h.db, func(tx pgx.Tx) error {
		var err error
		detail, duplicate, err = h.createOrderTx(ctx, tx, id, req, false)
		return err
	})
	if err != nil {
		writeDBError(w, "completing pos checkout", err)
		return
	}
	status := http.StatusCreated
	if duplicate {
		status = http.StatusOK
	}
	response.JSON(w, status, detail)
}

func (h *Handler) getOrderDB(w http.ResponseWriter, r *http.Request, orderID uuid.UUID) {
	id, orgID, ok := identityOrFail(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	if id.BranchID != nil && *id.BranchID != uuid.Nil {
		var exists bool
		err := h.db.QueryRow(ctx, `
			SELECT EXISTS(
				SELECT 1 FROM pos_orders
				WHERE id = $1 AND organization_id = $2 AND branch_id = $3
			)`, orderID, orgID, *id.BranchID).Scan(&exists)
		if err != nil {
			writeDBError(w, "checking pos order branch", err)
			return
		}
		if !exists {
			response.Error(w, http.StatusNotFound, "NOT_FOUND", "Order receipt not found")
			return
		}
	}
	detail, err := loadOrderDetail(ctx, h.db, orgID, orderID)
	if err != nil {
		writeDBError(w, "loading pos order", err)
		return
	}
	response.JSON(w, http.StatusOK, detail)
}

type syncFailure struct {
	SyncID  string `json:"sync_id"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

// syncBatchDB processes each offline order in its own transaction so one bad order never blocks
// the rest. Already-processed sync ids count as processed (the client can drop them).
func (h *Handler) syncBatchDB(w http.ResponseWriter, r *http.Request, req BatchSyncRequest) {
	id, _, ok := identityOrFail(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()

	created, duplicates := 0, 0
	failed := []syncFailure{}
	for _, o := range req.Orders {
		var duplicate bool
		err := database.WithTransaction(ctx, h.db, func(tx pgx.Tx) error {
			var err error
			_, duplicate, err = h.createOrderTx(ctx, tx, id, o, true)
			return err
		})
		if err != nil {
			f := syncFailure{SyncID: o.SyncID, Code: "SYNC_FAILED", Message: "Order could not be processed"}
			var ae *apiError
			if errors.As(err, &ae) {
				f.Code, f.Message = ae.Code, ae.Message
			} else {
				slog.Error("syncing offline pos order", "error", err, "sync_id", o.SyncID)
			}
			failed = append(failed, f)
			continue
		}
		if duplicate {
			duplicates++
		} else {
			created++
		}
	}

	response.JSON(w, http.StatusOK, map[string]any{
		"processed_count": created + duplicates,
		"created_count":   created,
		"duplicate_count": duplicates,
		"failed":          failed,
		"message":         fmt.Sprintf("%d synced, %d already synced, %d failed", created, duplicates, len(failed)),
	})
}
