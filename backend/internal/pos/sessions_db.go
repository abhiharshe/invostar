package pos

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/invostar/invostar/pkg/authctx"
	"github.com/invostar/invostar/pkg/database"
	"github.com/invostar/invostar/pkg/response"
	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"
)

// sessionRow is a pos_sessions row joined with its register and cashier.
type sessionRow struct {
	ID           uuid.UUID
	RegisterID   uuid.UUID
	CashierID    uuid.UUID
	Status       string
	OpeningFloat decimal.Decimal
	OpenedAt     time.Time
	ClosedAt     *time.Time
	Counted      decimal.NullDecimal
	Variance     decimal.NullDecimal
	RegisterName string
	RegisterCode string
	BranchID     uuid.UUID
	WarehouseID  uuid.UUID
	CashierName  string
}

// loadSession fetches a session scoped to the organization. A session from another organization
// is indistinguishable from a missing one (404). With forUpdate the row is locked.
func loadSession(ctx context.Context, q querier, orgID, sessionID uuid.UUID, forUpdate bool) (*sessionRow, error) {
	sql := `
		SELECT s.id, s.register_id, s.cashier_user_id, s.status, s.opening_float, s.opened_at, s.closed_at,
		       s.closing_cash_counted, s.variance, r.name, r.code, r.branch_id, r.warehouse_id, COALESCE(u.full_name, '')
		FROM pos_sessions s
		JOIN registers r ON r.id = s.register_id AND r.organization_id = s.organization_id
		LEFT JOIN users u ON u.id = s.cashier_user_id
		WHERE s.id = $1 AND s.organization_id = $2`
	if forUpdate {
		sql += ` FOR UPDATE OF s`
	}
	var s sessionRow
	err := q.QueryRow(ctx, sql, sessionID, orgID).Scan(
		&s.ID, &s.RegisterID, &s.CashierID, &s.Status, &s.OpeningFloat, &s.OpenedAt, &s.ClosedAt,
		&s.Counted, &s.Variance, &s.RegisterName, &s.RegisterCode, &s.BranchID, &s.WarehouseID, &s.CashierName)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, newAPIError(http.StatusNotFound, "NOT_FOUND", "Cashier session not found")
	}
	if err != nil {
		return nil, fmt.Errorf("loading cashier session: %w", err)
	}
	return &s, nil
}

// sessionTotals computes running totals from persisted orders and safe drops. Cash is net of
// change given, because change is deducted from the cash payment when the order is stored.
func sessionTotals(ctx context.Context, q querier, orgID, sessionID uuid.UUID) (cashSales, cardSales, drops, cashRefunds decimal.Decimal, err error) {
	err = q.QueryRow(ctx, `
		SELECT
		  COALESCE((SELECT SUM(p.amount) FROM pos_order_payments p JOIN pos_orders o ON o.id = p.pos_order_id
		            WHERE o.session_id = $1 AND o.organization_id = $2 AND o.status = 'completed' AND p.payment_method = 'cash'), 0),
		  COALESCE((SELECT SUM(p.amount) FROM pos_order_payments p JOIN pos_orders o ON o.id = p.pos_order_id
		            WHERE o.session_id = $1 AND o.organization_id = $2 AND o.status = 'completed' AND p.payment_method <> 'cash'), 0),
		  COALESCE((SELECT SUM(amount) FROM pos_safe_drops WHERE session_id = $1 AND organization_id = $2), 0),
		  COALESCE((SELECT SUM(total_refund_amount) FROM pos_returns
		            WHERE session_id = $1 AND organization_id = $2 AND refund_method = 'cash'), 0)
	`, sessionID, orgID).Scan(&cashSales, &cardSales, &drops, &cashRefunds)
	if err != nil {
		err = fmt.Errorf("computing session totals: %w", err)
	}
	return
}

func sessionDetail(ctx context.Context, q querier, orgID uuid.UUID, s *sessionRow) (*CashierSessionDetail, error) {
	cash, card, drops, refunds, err := sessionTotals(ctx, q, orgID, s.ID)
	if err != nil {
		return nil, err
	}
	out := &CashierSessionDetail{
		ID: s.ID, RegisterID: s.RegisterID, RegisterName: s.RegisterName, CashierID: s.CashierID,
		CashierName: s.CashierName, Status: s.Status, OpeningFloat: s.OpeningFloat,
		TotalCashSales: cash, TotalCardSales: card, TotalSafeDrops: drops, TotalRefunds: refunds,
		OpenedAt: s.OpenedAt, ClosedAt: s.ClosedAt,
	}
	if s.Counted.Valid {
		out.CountedCash = s.Counted.Decimal
	}
	if s.Variance.Valid {
		out.Variance = s.Variance.Decimal
	}
	return out, nil
}

// requireOwner allows only the cashier who opened the session (or a superadmin).
func requireOwner(id authctx.Identity, s *sessionRow) error {
	if id.IsSuperadmin || id.UserID == s.CashierID {
		return nil
	}
	return newAPIError(http.StatusForbidden, "SESSION_NOT_OWNED", "This shift belongs to another cashier")
}

func identityOrFail(w http.ResponseWriter, r *http.Request) (authctx.Identity, uuid.UUID, bool) {
	id, ok := authctx.FromContext(r.Context())
	if !ok || id.OrganizationID == uuid.Nil || id.UserID == uuid.Nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication required")
		return id, uuid.Nil, false
	}
	return id, id.OrganizationID, true
}

func (h *Handler) openSessionDB(w http.ResponseWriter, r *http.Request, req OpenSessionRequest) {
	id, orgID, ok := identityOrFail(w, r)
	if !ok {
		return
	}
	if req.OpeningFloat.IsNegative() {
		response.Error(w, http.StatusBadRequest, "INVALID_FLOAT", "Opening float cannot be negative")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	var detail *CashierSessionDetail
	err := database.WithTransaction(ctx, h.db, func(tx pgx.Tx) error {
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM registers WHERE id = $1 AND organization_id = $2 AND is_active = TRUE)`,
			req.RegisterID, orgID).Scan(&exists); err != nil {
			return fmt.Errorf("checking register: %w", err)
		}
		if !exists {
			return newAPIError(http.StatusNotFound, "REGISTER_NOT_FOUND", "Register not found or inactive")
		}

		var sessionID uuid.UUID
		err := tx.QueryRow(ctx, `
			INSERT INTO pos_sessions (organization_id, register_id, cashier_user_id, opening_float, notes)
			VALUES ($1, $2, $3, $4, $5) RETURNING id`,
			orgID, req.RegisterID, id.UserID, req.OpeningFloat.Round(2), req.Notes).Scan(&sessionID)
		if isUniqueViolation(err) {
			return newAPIError(http.StatusConflict, "SESSION_ALREADY_OPEN", "This register already has an open shift")
		}
		if err != nil {
			return fmt.Errorf("inserting session: %w", err)
		}

		s, err := loadSession(ctx, tx, orgID, sessionID, false)
		if err != nil {
			return err
		}
		detail, err = sessionDetail(ctx, tx, orgID, s)
		return err
	})
	if err != nil {
		writeDBError(w, "opening cashier session", err)
		return
	}
	response.JSON(w, http.StatusCreated, detail)
}

func (h *Handler) closeSessionDB(w http.ResponseWriter, r *http.Request, req CloseSessionRequest) {
	id, orgID, ok := identityOrFail(w, r)
	if !ok {
		return
	}
	if req.CountedCash.IsNegative() {
		response.Error(w, http.StatusBadRequest, "INVALID_COUNT", "Counted cash cannot be negative")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	var detail *CashierSessionDetail
	err := database.WithTransaction(ctx, h.db, func(tx pgx.Tx) error {
		s, err := loadSession(ctx, tx, orgID, req.SessionID, true)
		if err != nil {
			return err
		}
		if err := requireOwner(id, s); err != nil {
			return err
		}
		if s.Status != "open" {
			return newAPIError(http.StatusConflict, "SESSION_CLOSED", "This shift is already closed")
		}

		cash, _, drops, refunds, err := sessionTotals(ctx, tx, orgID, s.ID)
		if err != nil {
			return err
		}
		expected := s.OpeningFloat.Add(cash).Sub(refunds).Sub(drops).Round(2)
		counted := req.CountedCash.Round(2)
		if _, err := tx.Exec(ctx, `
			UPDATE pos_sessions
			SET status = 'closed', closed_at = NOW(), closing_cash_counted = $1, closing_cash_expected = $2,
			    variance = $3, notes = COALESCE(NULLIF($4, ''), notes)
			WHERE id = $5 AND organization_id = $6`,
			counted, expected, counted.Sub(expected), req.Notes, s.ID, orgID); err != nil {
			return fmt.Errorf("closing session: %w", err)
		}

		closed, err := loadSession(ctx, tx, orgID, s.ID, false)
		if err != nil {
			return err
		}
		detail, err = sessionDetail(ctx, tx, orgID, closed)
		return err
	})
	if err != nil {
		writeDBError(w, "closing cashier session", err)
		return
	}
	response.JSON(w, http.StatusOK, detail)
}

func (h *Handler) safeDropDB(w http.ResponseWriter, r *http.Request, req SafeDropRequest) {
	id, orgID, ok := identityOrFail(w, r)
	if !ok {
		return
	}
	if !req.Amount.GreaterThan(decimal.Zero) {
		response.Error(w, http.StatusBadRequest, "INVALID_AMOUNT", "Safe drop amount must be positive")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	var detail *CashierSessionDetail
	err := database.WithTransaction(ctx, h.db, func(tx pgx.Tx) error {
		s, err := loadSession(ctx, tx, orgID, req.SessionID, true)
		if err != nil {
			return err
		}
		if err := requireOwner(id, s); err != nil {
			return err
		}
		if s.Status != "open" {
			return newAPIError(http.StatusConflict, "SESSION_CLOSED", "This shift is already closed")
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO pos_safe_drops (organization_id, session_id, amount, reason, created_by_user_id)
			VALUES ($1, $2, $3, $4, $5)`, orgID, s.ID, req.Amount.Round(2), req.Reason, id.UserID); err != nil {
			return fmt.Errorf("recording safe drop: %w", err)
		}
		detail, err = sessionDetail(ctx, tx, orgID, s)
		return err
	})
	if err != nil {
		writeDBError(w, "recording safe drop", err)
		return
	}
	response.JSON(w, http.StatusOK, detail)
}

func (h *Handler) activeSessionDB(w http.ResponseWriter, r *http.Request) {
	id, orgID, ok := identityOrFail(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	sql := `SELECT id FROM pos_sessions WHERE organization_id = $1 AND cashier_user_id = $2 AND status = 'open'`
	args := []any{orgID, id.UserID}
	if reg := r.URL.Query().Get("register_id"); reg != "" {
		regID, err := uuid.Parse(reg)
		if err != nil {
			response.Error(w, http.StatusBadRequest, "INVALID_ID", "Invalid register_id")
			return
		}
		sql += ` AND register_id = $3`
		args = append(args, regID)
	}
	sql += ` ORDER BY opened_at DESC LIMIT 1`

	var sessionID uuid.UUID
	if err := h.db.QueryRow(ctx, sql, args...).Scan(&sessionID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			response.Error(w, http.StatusNotFound, "NO_ACTIVE_SESSION", "No active cashier session found")
			return
		}
		writeDBError(w, "finding active session", err)
		return
	}
	s, err := loadSession(ctx, h.db, orgID, sessionID, false)
	if err == nil {
		var detail *CashierSessionDetail
		if detail, err = sessionDetail(ctx, h.db, orgID, s); err == nil {
			response.JSON(w, http.StatusOK, detail)
			return
		}
	}
	writeDBError(w, "loading active session", err)
}
