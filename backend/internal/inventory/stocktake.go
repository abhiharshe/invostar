package inventory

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
	"github.com/invostar/invostar/pkg/authctx"
	"github.com/invostar/invostar/pkg/database"
	"github.com/invostar/invostar/pkg/response"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/shopspring/decimal"
)

// Physical stocktake / cycle count (Task 8.3).
//
// Lifecycle: counting -> submitted -> approved, with cancel allowed from counting or submitted.
//
// Freeze semantics (deliberately narrow):
//   - BLOCKED while a session is counting or submitted: manual POST /inventory/adjustments for
//     that warehouse (409 STOCKTAKE_IN_PROGRESS), and a second session for the same warehouse
//     (unique partial index, 409 STOCKTAKE_ALREADY_OPEN).
//   - NOT blocked: sales, POS, GRN receipts and transfers keep moving stock. Blocking them would
//     stop trading. The reviewer sees the live quantity next to the snapshot ("drift") after
//     submit, and approval posts the reviewed variance (counted - snapshot) on top of live stock.
//   - Uncounted lines are not adjusted. Counting an item that was not in the snapshot adds it with
//     an expected quantity of zero.
//   - If applying a variance would drive any item negative the whole approval rolls back (409
//     STOCKTAKE_NEGATIVE_STOCK) and the session stays submitted; nothing is partially posted.
var (
	ErrStocktakeInProgress = errors.New("a stocktake is open for this warehouse; manual adjustments are blocked until it is approved or cancelled")
	ErrStocktakeNotFound   = errors.New("stocktake session not found")
	ErrStocktakeState      = errors.New("stocktake session is not in the required state")
)

const seqStocktake = "stocktake"

// StocktakeLine is one item row. Expected quantity and variance stay hidden while the session is
// in the counting state (blind count).
type StocktakeLine struct {
	VariantID     uuid.UUID        `json:"variant_id"`
	SKU           string           `json:"sku"`
	ProductName   string           `json:"product_name"`
	VariantName   string           `json:"variant_name"`
	BaseUOM       string           `json:"base_uom"`
	UnitCost      decimal.Decimal  `json:"unit_cost"`
	CountedQty    *decimal.Decimal `json:"counted_qty"`
	ExpectedQty   *decimal.Decimal `json:"expected_qty,omitempty"`
	VarianceQty   *decimal.Decimal `json:"variance_qty,omitempty"`
	VarianceValue *decimal.Decimal `json:"variance_value,omitempty"`
	CurrentQty    *decimal.Decimal `json:"current_qty,omitempty"`
	PostedQty     *decimal.Decimal `json:"posted_qty,omitempty"`
}

// StocktakeSession is a session header with optional lines.
type StocktakeSession struct {
	ID            uuid.UUID       `json:"id"`
	SessionNumber string          `json:"session_number"`
	WarehouseID   uuid.UUID       `json:"warehouse_id"`
	WarehouseName string          `json:"warehouse_name"`
	WarehouseCode string          `json:"warehouse_code"`
	Status        string          `json:"status"`
	Notes         string          `json:"notes,omitempty"`
	ReviewNotes   string          `json:"review_notes,omitempty"`
	LineCount     int             `json:"line_count"`
	CountedCount  int             `json:"counted_count"`
	CreatedAt     time.Time       `json:"created_at"`
	SubmittedAt   *time.Time      `json:"submitted_at,omitempty"`
	ApprovedAt    *time.Time      `json:"approved_at,omitempty"`
	CancelledAt   *time.Time      `json:"cancelled_at,omitempty"`
	Lines         []StocktakeLine `json:"lines,omitempty"`
}

type stocktakeQuerier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// warehouseHasOpenStocktake reports whether a counting/submitted session exists for the warehouse.
func warehouseHasOpenStocktake(ctx context.Context, q stocktakeQuerier, orgID, warehouseID uuid.UUID) (bool, error) {
	var open bool
	err := q.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM stocktake_sessions
		WHERE organization_id = $1 AND warehouse_id = $2 AND status IN ('counting', 'submitted'))
	`, orgID, warehouseID).Scan(&open)
	return open, err
}

func stocktakeIdentity(w http.ResponseWriter, r *http.Request) (authctx.Identity, bool) {
	id, ok := authctx.FromContext(r.Context())
	if !ok || id.OrganizationID == uuid.Nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant context")
		return id, false
	}
	return id, true
}

func stocktakeNeedsDB(w http.ResponseWriter) {
	response.Error(w, http.StatusServiceUnavailable, "DATABASE_REQUIRED", "Stocktake requires the database")
}

func nilIfUUID(id uuid.UUID) any {
	if id == uuid.Nil {
		return nil
	}
	return id
}

func writeStocktakeError(w http.ResponseWriter, err error, action string) {
	switch {
	case errors.Is(err, ErrStocktakeNotFound):
		response.Error(w, http.StatusNotFound, "STOCKTAKE_NOT_FOUND", err.Error())
	case errors.Is(err, ErrStocktakeState):
		response.Error(w, http.StatusConflict, "STOCKTAKE_INVALID_STATE", err.Error())
	case errors.Is(err, ErrInvalidWarehouse):
		response.Error(w, http.StatusNotFound, "WAREHOUSE_NOT_FOUND", err.Error())
	case errors.Is(err, ErrInvalidVariant):
		response.Error(w, http.StatusNotFound, "VARIANT_NOT_FOUND", err.Error())
	case errors.Is(err, ErrInsufficientStock):
		response.Error(w, http.StatusConflict, "STOCKTAKE_NEGATIVE_STOCK", err.Error())
	default:
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" && strings.Contains(pgErr.ConstraintName, "stocktake_one_open") {
			response.Error(w, http.StatusConflict, "STOCKTAKE_ALREADY_OPEN", "An open stocktake already exists for this warehouse")
			return
		}
		slog.Error("stocktake "+action, "error", err)
		response.Error(w, http.StatusInternalServerError, "STOCKTAKE_FAILED", "Failed to "+action+" stocktake")
	}
}

// lockSession loads the session header FOR UPDATE inside tx, scoped to the organization, and
// requires one of the allowed statuses.
func lockSession(ctx context.Context, tx pgx.Tx, orgID, id uuid.UUID, allowed ...string) (string, uuid.UUID, string, error) {
	var status, number string
	var warehouseID uuid.UUID
	err := tx.QueryRow(ctx, `
		SELECT status, warehouse_id, session_number FROM stocktake_sessions
		WHERE id = $1 AND organization_id = $2 FOR UPDATE
	`, id, orgID).Scan(&status, &warehouseID, &number)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", uuid.Nil, "", ErrStocktakeNotFound
	}
	if err != nil {
		return "", uuid.Nil, "", err
	}
	for _, a := range allowed {
		if status == a {
			return status, warehouseID, number, nil
		}
	}
	return status, warehouseID, number, fmt.Errorf("%w: session is %s", ErrStocktakeState, status)
}

const stocktakeHeaderSelect = `
	SELECT s.id, s.session_number, s.warehouse_id, w.name, w.code, s.status,
	       COALESCE(s.notes, ''), COALESCE(s.review_notes, ''), s.created_at, s.submitted_at, s.approved_at, s.cancelled_at,
	       (SELECT COUNT(*) FROM stocktake_lines l WHERE l.session_id = s.id),
	       (SELECT COUNT(*) FROM stocktake_lines l WHERE l.session_id = s.id AND l.counted_qty IS NOT NULL)
	FROM stocktake_sessions s
	JOIN warehouses w ON w.id = s.warehouse_id AND w.organization_id = s.organization_id`

func scanStocktakeHeader(row pgx.Row) (StocktakeSession, error) {
	var s StocktakeSession
	err := row.Scan(&s.ID, &s.SessionNumber, &s.WarehouseID, &s.WarehouseName, &s.WarehouseCode, &s.Status,
		&s.Notes, &s.ReviewNotes, &s.CreatedAt, &s.SubmittedAt, &s.ApprovedAt, &s.CancelledAt,
		&s.LineCount, &s.CountedCount)
	return s, err
}

func loadStocktake(ctx context.Context, q stocktakeQuerier, orgID, id uuid.UUID) (*StocktakeSession, error) {
	s, err := scanStocktakeHeader(q.QueryRow(ctx, stocktakeHeaderSelect+` WHERE s.id = $1 AND s.organization_id = $2`, id, orgID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrStocktakeNotFound
	}
	if err != nil {
		return nil, err
	}
	rows, err := q.Query(ctx, `
		SELECT l.variant_id, v.sku, p.name, v.variant_name, u.code, l.unit_cost,
		       l.expected_qty, l.counted_qty, l.posted_qty, st.quantity_on_hand
		FROM stocktake_lines l
		JOIN product_variants v ON v.id = l.variant_id AND v.organization_id = l.organization_id
		JOIN products p ON p.id = v.product_id AND p.organization_id = l.organization_id
		JOIN uoms u ON u.id = p.base_uom_id
		LEFT JOIN stock_levels st ON st.warehouse_id = $3 AND st.variant_id = l.variant_id AND st.organization_id = l.organization_id
		WHERE l.session_id = $1 AND l.organization_id = $2
		ORDER BY p.name, v.sku
	`, id, orgID, s.WarehouseID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	blind := s.Status == "counting"
	for rows.Next() {
		var l StocktakeLine
		var expected decimal.Decimal
		var live *decimal.Decimal
		if err := rows.Scan(&l.VariantID, &l.SKU, &l.ProductName, &l.VariantName, &l.BaseUOM, &l.UnitCost,
			&expected, &l.CountedQty, &l.PostedQty, &live); err != nil {
			return nil, err
		}
		if !blind {
			l.ExpectedQty = &expected
			if live == nil {
				z := decimal.Zero
				live = &z
			}
			l.CurrentQty = live
			if l.CountedQty != nil {
				v := l.CountedQty.Sub(expected)
				val := v.Mul(l.UnitCost).Round(2)
				l.VarianceQty, l.VarianceValue = &v, &val
			}
		}
		s.Lines = append(s.Lines, l)
	}
	return &s, rows.Err()
}

// ListStocktakes returns session headers, newest first.
func (h *Handler) ListStocktakes(w http.ResponseWriter, r *http.Request) {
	id, ok := stocktakeIdentity(w, r)
	if !ok {
		return
	}
	if h.db == nil {
		stocktakeNeedsDB(w)
		return
	}
	where := []string{"s.organization_id = $1"}
	args := []any{id.OrganizationID}
	if st := strings.TrimSpace(r.URL.Query().Get("status")); st != "" {
		args = append(args, st)
		where = append(where, fmt.Sprintf("s.status = $%d", len(args)))
	}
	if wh, err := uuid.Parse(strings.TrimSpace(r.URL.Query().Get("warehouse_id"))); err == nil {
		args = append(args, wh)
		where = append(where, fmt.Sprintf("s.warehouse_id = $%d", len(args)))
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	rows, err := h.db.Query(ctx, stocktakeHeaderSelect+` WHERE `+strings.Join(where, " AND ")+` ORDER BY s.created_at DESC LIMIT 200`, args...)
	if err != nil {
		writeStocktakeError(w, err, "list")
		return
	}
	defer rows.Close()
	out := []StocktakeSession{}
	for rows.Next() {
		s, err := scanStocktakeHeader(rows)
		if err != nil {
			writeStocktakeError(w, err, "list")
			return
		}
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		writeStocktakeError(w, err, "list")
		return
	}
	response.JSONWithMeta(w, http.StatusOK, out, &response.Meta{Total: int64(len(out))})
}

// GetStocktake returns one session with lines (blind while counting).
func (h *Handler) GetStocktake(w http.ResponseWriter, r *http.Request) {
	id, ok := stocktakeIdentity(w, r)
	if !ok {
		return
	}
	if h.db == nil {
		stocktakeNeedsDB(w)
		return
	}
	sid, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusNotFound, "STOCKTAKE_NOT_FOUND", ErrStocktakeNotFound.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	s, err := loadStocktake(ctx, h.db, id.OrganizationID, sid)
	if err != nil {
		writeStocktakeError(w, err, "load")
		return
	}
	response.JSON(w, http.StatusOK, s)
}

// CreateStocktakeRequest opens a session for one warehouse.
type CreateStocktakeRequest struct {
	WarehouseID uuid.UUID `json:"warehouse_id"`
	Notes       string    `json:"notes"`
}

// CreateStocktake opens a session and snapshots expected quantities for the warehouse.
func (h *Handler) CreateStocktake(w http.ResponseWriter, r *http.Request) {
	id, ok := stocktakeIdentity(w, r)
	if !ok {
		return
	}
	var req CreateStocktakeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_JSON", "Malformed request body")
		return
	}
	if req.WarehouseID == uuid.Nil {
		response.Error(w, http.StatusBadRequest, "VALIDATION_ERROR", "warehouse_id is required")
		return
	}
	if h.db == nil {
		stocktakeNeedsDB(w)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	orgID := id.OrganizationID
	sid := uuid.New()
	err := database.WithTransaction(ctx, h.db, func(tx pgx.Tx) error {
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM warehouses WHERE id = $1 AND organization_id = $2 AND is_active = TRUE)`,
			req.WarehouseID, orgID).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return ErrInvalidWarehouse
		}
		seq, err := accounting.NextDocumentSequenceTx(ctx, tx, orgID, seqStocktake)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO stocktake_sessions (id, organization_id, warehouse_id, session_number, notes, created_by)
			VALUES ($1, $2, $3, $4, NULLIF($5, ''), $6)
		`, sid, orgID, req.WarehouseID, fmt.Sprintf("STK-%06d", seq), strings.TrimSpace(req.Notes), nilIfUUID(id.UserID)); err != nil {
			return err
		}
		// Snapshot expected quantities in one statement (a consistent view of the warehouse).
		_, err = tx.Exec(ctx, `
			INSERT INTO stocktake_lines (organization_id, session_id, variant_id, expected_qty, unit_cost)
			SELECT s.organization_id, $3, s.variant_id, s.quantity_on_hand, v.cost_price
			FROM stock_levels s
			JOIN product_variants v ON v.id = s.variant_id AND v.organization_id = s.organization_id
			JOIN products p ON p.id = v.product_id AND p.organization_id = s.organization_id
			WHERE s.organization_id = $1 AND s.warehouse_id = $2 AND p.is_active = TRUE
		`, orgID, req.WarehouseID, sid)
		return err
	})
	if err != nil {
		writeStocktakeError(w, err, "create")
		return
	}
	s, err := loadStocktake(ctx, h.db, orgID, sid)
	if err != nil {
		writeStocktakeError(w, err, "load")
		return
	}
	response.JSON(w, http.StatusCreated, s)
}

// StocktakeCountItem is one counted quantity.
type StocktakeCountItem struct {
	VariantID  uuid.UUID       `json:"variant_id"`
	CountedQty decimal.Decimal `json:"counted_qty"`
}

// SaveStocktakeCounts records (or overwrites) counted quantities while the session is counting.
func (h *Handler) SaveStocktakeCounts(w http.ResponseWriter, r *http.Request) {
	id, ok := stocktakeIdentity(w, r)
	if !ok {
		return
	}
	var req struct {
		Items []StocktakeCountItem `json:"items"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_JSON", "Malformed request body")
		return
	}
	if len(req.Items) == 0 {
		response.Error(w, http.StatusBadRequest, "VALIDATION_ERROR", "items must not be empty")
		return
	}
	for _, it := range req.Items {
		if it.VariantID == uuid.Nil || it.CountedQty.IsNegative() {
			response.Error(w, http.StatusBadRequest, "VALIDATION_ERROR", "each item needs a variant_id and a non-negative counted_qty")
			return
		}
	}
	if h.db == nil {
		stocktakeNeedsDB(w)
		return
	}
	sid, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusNotFound, "STOCKTAKE_NOT_FOUND", ErrStocktakeNotFound.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	orgID := id.OrganizationID
	err = database.WithTransaction(ctx, h.db, func(tx pgx.Tx) error {
		if _, _, _, err := lockSession(ctx, tx, orgID, sid, "counting"); err != nil {
			return err
		}
		for _, it := range req.Items {
			tag, err := tx.Exec(ctx, `
				INSERT INTO stocktake_lines (organization_id, session_id, variant_id, expected_qty, counted_qty, unit_cost)
				SELECT $1, $2, v.id, 0, $4, v.cost_price FROM product_variants v WHERE v.id = $3 AND v.organization_id = $1
				ON CONFLICT (session_id, variant_id)
				DO UPDATE SET counted_qty = EXCLUDED.counted_qty, updated_at = NOW()
			`, orgID, sid, it.VariantID, it.CountedQty)
			if err != nil {
				return err
			}
			if tag.RowsAffected() == 0 {
				return ErrInvalidVariant
			}
		}
		return nil
	})
	if err != nil {
		writeStocktakeError(w, err, "save counts for")
		return
	}
	s, err := loadStocktake(ctx, h.db, orgID, sid)
	if err != nil {
		writeStocktakeError(w, err, "load")
		return
	}
	response.JSON(w, http.StatusOK, s)
}

// SubmitStocktake locks counting and reveals expected quantities and variances for review.
func (h *Handler) SubmitStocktake(w http.ResponseWriter, r *http.Request) {
	h.transitionStocktake(w, r, "submit")
}

// CancelStocktake abandons a counting or submitted session; no stock or journals are touched.
func (h *Handler) CancelStocktake(w http.ResponseWriter, r *http.Request) {
	h.transitionStocktake(w, r, "cancel")
}

func (h *Handler) transitionStocktake(w http.ResponseWriter, r *http.Request, action string) {
	id, ok := stocktakeIdentity(w, r)
	if !ok {
		return
	}
	if h.db == nil {
		stocktakeNeedsDB(w)
		return
	}
	sid, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusNotFound, "STOCKTAKE_NOT_FOUND", ErrStocktakeNotFound.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	orgID := id.OrganizationID
	err = database.WithTransaction(ctx, h.db, func(tx pgx.Tx) error {
		if action == "submit" {
			if _, _, _, err := lockSession(ctx, tx, orgID, sid, "counting"); err != nil {
				return err
			}
			var counted int
			if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM stocktake_lines WHERE session_id = $1 AND counted_qty IS NOT NULL`, sid).Scan(&counted); err != nil {
				return err
			}
			if counted == 0 {
				return fmt.Errorf("%w: no items have been counted", ErrStocktakeState)
			}
			_, err := tx.Exec(ctx, `UPDATE stocktake_sessions SET status = 'submitted', submitted_at = NOW(), submitted_by = $2 WHERE id = $1`, sid, nilIfUUID(id.UserID))
			return err
		}
		if _, _, _, err := lockSession(ctx, tx, orgID, sid, "counting", "submitted"); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `UPDATE stocktake_sessions SET status = 'cancelled', cancelled_at = NOW(), cancelled_by = $2 WHERE id = $1`, sid, nilIfUUID(id.UserID))
		return err
	})
	if err != nil {
		writeStocktakeError(w, err, action)
		return
	}
	s, err := loadStocktake(ctx, h.db, orgID, sid)
	if err != nil {
		writeStocktakeError(w, err, "load")
		return
	}
	response.JSON(w, http.StatusOK, s)
}

// ApproveStocktake posts every non-zero variance (counted - snapshot) as a stock adjustment with
// balanced journals through applyAdjustmentTx, all in one transaction. Stock rows are locked
// FOR UPDATE in variant order, so concurrent approvals/adjustments cannot deadlock or interleave.
func (h *Handler) ApproveStocktake(w http.ResponseWriter, r *http.Request) {
	id, ok := stocktakeIdentity(w, r)
	if !ok {
		return
	}
	var req struct {
		ReviewNotes string `json:"review_notes"`
	}
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&req) // body is optional
	}
	if h.db == nil {
		stocktakeNeedsDB(w)
		return
	}
	sid, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusNotFound, "STOCKTAKE_NOT_FOUND", ErrStocktakeNotFound.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	orgID := id.OrganizationID
	err = database.WithTransaction(ctx, h.db, func(tx pgx.Tx) error {
		_, warehouseID, number, err := lockSession(ctx, tx, orgID, sid, "submitted")
		if err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `
			SELECT l.variant_id, v.sku, l.counted_qty - l.expected_qty
			FROM stocktake_lines l
			JOIN product_variants v ON v.id = l.variant_id AND v.organization_id = l.organization_id
			WHERE l.session_id = $1 AND l.organization_id = $2
			  AND l.counted_qty IS NOT NULL AND l.counted_qty <> l.expected_qty
			ORDER BY l.variant_id
		`, sid, orgID)
		if err != nil {
			return err
		}
		type variance struct {
			variant uuid.UUID
			sku     string
			qty     decimal.Decimal
		}
		var vars []variance
		for rows.Next() {
			var v variance
			if err := rows.Scan(&v.variant, &v.sku, &v.qty); err != nil {
				rows.Close()
				return err
			}
			vars = append(vars, v)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		for i, v := range vars {
			reason := "count_variance"
			if v.qty.IsPositive() {
				reason = "count_surplus"
			}
			if _, err := applyAdjustmentTx(ctx, tx, orgID, id.UserID, adjustmentInput{
				AdjID:       uuid.New(),
				AdjNumber:   fmt.Sprintf("%s-%03d", number, i+1),
				WarehouseID: warehouseID,
				VariantID:   v.variant,
				Quantity:    v.qty,
				ReasonCode:  reason,
				Notes:       "Stocktake " + number,
			}); err != nil {
				if errors.Is(err, ErrInsufficientStock) {
					return fmt.Errorf("%w: applying %s %s would make stock negative", ErrInsufficientStock, v.sku, v.qty.String())
				}
				return err
			}
			if _, err := tx.Exec(ctx, `UPDATE stocktake_lines SET posted_qty = $3, updated_at = NOW() WHERE session_id = $1 AND variant_id = $2`,
				sid, v.variant, v.qty); err != nil {
				return err
			}
		}
		_, err = tx.Exec(ctx, `
			UPDATE stocktake_sessions SET status = 'approved', approved_at = NOW(), approved_by = $2, review_notes = NULLIF($3, '')
			WHERE id = $1
		`, sid, nilIfUUID(id.UserID), strings.TrimSpace(req.ReviewNotes))
		return err
	})
	if err != nil {
		writeStocktakeError(w, err, "approve")
		return
	}
	s, err := loadStocktake(ctx, h.db, orgID, sid)
	if err != nil {
		writeStocktakeError(w, err, "load")
		return
	}
	response.JSON(w, http.StatusOK, s)
}
