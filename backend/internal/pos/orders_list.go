package pos

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/invostar/invostar/pkg/response"
	"github.com/shopspring/decimal"
)

// OrderSummary is one row of the order history.
type OrderSummary struct {
	ID             uuid.UUID       `json:"id"`
	OrderNumber    string          `json:"order_number"`
	CustomerName   string          `json:"customer_name"`
	TotalAmount    decimal.Decimal `json:"total_amount"`
	ReturnedAmount decimal.Decimal `json:"returned_amount"`
	Status         string          `json:"status"`
	CreatedAt      time.Time       `json:"created_at"`
}

const (
	defaultOrdersPerPage = 20
	maxOrdersPerPage     = 100
)

// ListOrders returns the organization's POS orders, newest first. `search` matches the order
// number or the customer name.
func (h *Handler) ListOrders(w http.ResponseWriter, r *http.Request) {
	if h.db == nil {
		response.Error(w, http.StatusNotImplemented, "NOT_AVAILABLE", "Order history needs a database")
		return
	}
	id, orgID, ok := identityOrFail(w, r)
	if !ok {
		return
	}
	page, perPage := 1, defaultOrdersPerPage
	if n, err := strconv.Atoi(r.URL.Query().Get("page")); err == nil && n > 0 {
		page = n
	}
	if n, err := strconv.Atoi(r.URL.Query().Get("per_page")); err == nil && n > 0 {
		perPage = min(n, maxOrdersPerPage)
	}

	where := "o.organization_id = $1"
	args := []any{orgID}
	argIdx := 2
	if id.BranchID != nil && *id.BranchID != uuid.Nil {
		where += fmt.Sprintf(" AND o.branch_id = $%d", argIdx)
		args = append(args, *id.BranchID)
		argIdx++
	} else if br := strings.TrimSpace(r.URL.Query().Get("branch_id")); br != "" {
		if parsed, err := uuid.Parse(br); err == nil && parsed != uuid.Nil {
			where += fmt.Sprintf(" AND o.branch_id = $%d", argIdx)
			args = append(args, parsed)
			argIdx++
		}
	}
	if search := strings.TrimSpace(r.URL.Query().Get("search")); search != "" {
		escaped := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(search)
		where += fmt.Sprintf(" AND (o.order_number ILIKE $%d OR c.name ILIKE $%d)", argIdx, argIdx)
		args = append(args, "%"+escaped+"%")
		argIdx++
	}
	from := "FROM pos_orders o LEFT JOIN customers c ON c.id = o.customer_id AND c.organization_id = o.organization_id WHERE " + where

	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	var total int64
	if err := h.db.QueryRow(ctx, "SELECT COUNT(*) "+from, args...).Scan(&total); err != nil {
		writeDBError(w, "counting pos orders", err)
		return
	}

	sql := fmt.Sprintf(`
		SELECT o.id, o.order_number, COALESCE(c.name, 'Guest / Walk-In Customer'), o.total_amount,
		       COALESCE((SELECT SUM(pr.total_refund_amount) FROM pos_returns pr
		                 WHERE pr.original_pos_order_id = o.id AND pr.organization_id = o.organization_id), 0),
		       o.status, o.created_at
		%s ORDER BY o.created_at DESC, o.id LIMIT %d OFFSET %d`, from, perPage, (page-1)*perPage)
	rows, err := h.db.Query(ctx, sql, args...)
	if err != nil {
		writeDBError(w, "listing pos orders", err)
		return
	}
	defer rows.Close()

	orders := []OrderSummary{}
	for rows.Next() {
		var o OrderSummary
		if err := rows.Scan(&o.ID, &o.OrderNumber, &o.CustomerName, &o.TotalAmount, &o.ReturnedAmount, &o.Status, &o.CreatedAt); err != nil {
			writeDBError(w, "scanning pos order", err)
			return
		}
		orders = append(orders, o)
	}
	if err := rows.Err(); err != nil {
		writeDBError(w, "reading pos orders", err)
		return
	}

	response.JSONWithMeta(w, http.StatusOK, orders, &response.Meta{
		Page: page, PerPage: perPage, Total: total, TotalPages: int((total + int64(perPage) - 1) / int64(perPage)),
	})
}
