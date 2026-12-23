package support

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
	"github.com/jackc/pgx/v5"

	"github.com/invostar/invostar/internal/accounting"
	"github.com/invostar/invostar/pkg/response"
)

// ticketError is a failure the client should see as is (4xx); anything else is a 500.
type ticketError struct {
	Status  int
	Code    string
	Message string
}

func (e *ticketError) Error() string { return e.Message }

func writeTicketError(w http.ResponseWriter, err error, what string) {
	var te *ticketError
	if errors.As(err, &te) {
		response.Error(w, te.Status, te.Code, te.Message)
		return
	}
	slog.Error(what, "error", err)
	response.Error(w, http.StatusInternalServerError, "DB_ERROR", "A database error occurred")
}

// Assignee is a staff member a ticket can be assigned to.
type Assignee struct {
	ID       uuid.UUID `json:"id"`
	FullName string    `json:"full_name"`
}

// AssignTicketRequest assigns a ticket to a user, or unassigns it when assigned_user_id is null.
type AssignTicketRequest struct {
	AssignedUserID *uuid.UUID `json:"assigned_user_id"`
}

const ticketSelect = `
	SELECT t.id, t.organization_id, t.branch_id, t.ticket_number, t.title, t.description, t.category, t.source,
	       t.priority, t.status, COALESCE(t.reporter_name, ru.full_name, ''), COALESCE(t.customer_phone, ''),
	       t.assigned_user_id, COALESCE(au.full_name, ''), t.customer_id, COALESCE(t.sla_due_at, t.created_at),
	       t.resolved_at, t.created_at, t.updated_at,
	       (SELECT COUNT(*) FROM ticket_comments c WHERE c.ticket_id = t.id)
	FROM support_tickets t
	LEFT JOIN users au ON au.id = t.assigned_user_id
	LEFT JOIN users ru ON ru.id = t.reporter_user_id`

type rowScanner interface{ Scan(dest ...any) error }

func scanTicket(row rowScanner) (*SupportTicket, error) {
	var t SupportTicket
	var priority, status string
	if err := row.Scan(&t.ID, &t.OrganizationID, &t.BranchID, &t.TicketNumber, &t.Title, &t.Description, &t.Category,
		&t.Source, &priority, &status, &t.ReporterName, &t.CustomerPhone, &t.AssignedUserID, &t.AssignedTo,
		&t.CustomerID, &t.SLADueAt, &t.ResolvedAt, &t.CreatedAt, &t.UpdatedAt, &t.CommentsCount); err != nil {
		return nil, err
	}
	t.Priority, t.Status = TicketPriority(priority), TicketStatus(status)
	return &t, nil
}

func validPriority(p TicketPriority) bool {
	switch p {
	case PriorityUrgent, PriorityHigh, PriorityMedium, PriorityLow:
		return true
	}
	return false
}

func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

// q is satisfied by pgx.Tx and *pgxpool.Pool.
type dbQuerier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// requireInOrg verifies a referenced row belongs to the caller's organization.
func requireInOrg(ctx context.Context, q dbQuerier, table string, id, orgID uuid.UUID, field, extra string) error {
	var ok bool
	// table and extra are compile-time constants from the callers below, never request input.
	err := q.QueryRow(ctx, fmt.Sprintf(`SELECT EXISTS (SELECT 1 FROM %s WHERE id = $1 AND organization_id = $2%s)`, table, extra), id, orgID).Scan(&ok)
	if err != nil {
		return err
	}
	if !ok {
		return &ticketError{http.StatusBadRequest, "INVALID_REFERENCE", field + " does not exist in this organization"}
	}
	return nil
}

func requireAssignee(ctx context.Context, q dbQuerier, id, orgID uuid.UUID) error {
	return requireInOrg(ctx, q, "users", id, orgID, "assigned_user_id", " AND is_active")
}

func (h *Handler) listTicketsDB(w http.ResponseWriter, r *http.Request) {
	orgID := getOrganizationID(r)
	qp := r.URL.Query()

	args := []any{orgID}
	where := []string{"t.organization_id = $1"}
	add := func(cond string, v any) {
		args = append(args, v)
		where = append(where, fmt.Sprintf(cond, len(args)))
	}
	for col, key := range map[string]string{"t.status": "status", "t.priority": "priority", "t.category": "category", "t.source": "source"} {
		if v := qp.Get(key); v != "" {
			add(col+" = $%d", v)
		}
	}
	switch a := qp.Get("assigned_to"); a {
	case "":
	case "unassigned":
		where = append(where, "t.assigned_user_id IS NULL")
	case "me":
		add("t.assigned_user_id = $%d", getUserID(r))
	default:
		id, err := uuid.Parse(a)
		if err != nil {
			response.Error(w, http.StatusBadRequest, "INVALID_FILTER", "assigned_to must be a user id, 'me' or 'unassigned'")
			return
		}
		add("t.assigned_user_id = $%d", id)
	}
	if s := strings.TrimSpace(qp.Get("q")); s != "" {
		add(`(t.title ILIKE $%[1]d OR t.description ILIKE $%[1]d OR t.ticket_number ILIKE $%[1]d OR COALESCE(t.reporter_name, '') ILIKE $%[1]d)`, "%"+escapeLike(s)+"%")
	}

	rows, err := h.db.Query(r.Context(), ticketSelect+" WHERE "+strings.Join(where, " AND ")+" ORDER BY t.created_at DESC LIMIT 500", args...)
	if err != nil {
		writeTicketError(w, err, "support: list tickets")
		return
	}
	defer rows.Close()
	list := make([]*SupportTicket, 0)
	for rows.Next() {
		t, err := scanTicket(rows)
		if err != nil {
			writeTicketError(w, err, "support: scan ticket")
			return
		}
		list = append(list, t)
	}
	if err := rows.Err(); err != nil {
		writeTicketError(w, err, "support: list tickets")
		return
	}
	response.JSON(w, http.StatusOK, list)
}

func (h *Handler) listAssigneesDB(w http.ResponseWriter, r *http.Request) {
	rows, err := h.db.Query(r.Context(), `SELECT id, full_name FROM users WHERE organization_id = $1 AND is_active ORDER BY full_name`, getOrganizationID(r))
	if err != nil {
		writeTicketError(w, err, "support: list assignees")
		return
	}
	defer rows.Close()
	list := make([]Assignee, 0)
	for rows.Next() {
		var a Assignee
		if err := rows.Scan(&a.ID, &a.FullName); err != nil {
			writeTicketError(w, err, "support: scan assignee")
			return
		}
		list = append(list, a)
	}
	if err := rows.Err(); err != nil {
		writeTicketError(w, err, "support: list assignees")
		return
	}
	response.JSON(w, http.StatusOK, list)
}

func (h *Handler) createTicketDB(w http.ResponseWriter, r *http.Request, req CreateTicketRequest) {
	orgID, userID := getOrganizationID(r), getUserID(r)
	ctx := r.Context()

	tx, err := h.db.Begin(ctx)
	if err != nil {
		writeTicketError(w, err, "support: begin create ticket")
		return
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	if req.AssignedUserID != nil {
		if err := requireAssignee(ctx, tx, *req.AssignedUserID, orgID); err != nil {
			writeTicketError(w, err, "support: verify assignee")
			return
		}
	}
	if req.BranchID != nil {
		if err := requireInOrg(ctx, tx, "branches", *req.BranchID, orgID, "branch_id", ""); err != nil {
			writeTicketError(w, err, "support: verify branch")
			return
		}
	}
	if req.CustomerID != nil {
		if err := requireInOrg(ctx, tx, "customers", *req.CustomerID, orgID, "customer_id", ""); err != nil {
			writeTicketError(w, err, "support: verify customer")
			return
		}
	}

	now := time.Now()
	seq, err := accounting.NextDocumentSequenceTx(ctx, tx, orgID, "support_ticket")
	if err != nil {
		writeTicketError(w, err, "support: ticket number")
		return
	}
	// ticket_number is unique across all organizations, so it carries a short org-derived tag.
	number := fmt.Sprintf("TCK-%s-%s-%04d", now.Format("20060102"), strings.ToUpper(orgID.String()[:4]), seq)
	status := StatusNew
	if req.AssignedUserID != nil {
		status = StatusAssigned
	}
	reporterUser := &userID
	if userID == uuid.Nil {
		reporterUser = nil
	}

	var id uuid.UUID
	err = tx.QueryRow(ctx, `
		INSERT INTO support_tickets (organization_id, branch_id, ticket_number, title, description, category, source,
			priority, status, reporter_user_id, reporter_name, customer_id, customer_phone, assigned_user_id, sla_due_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,NULLIF($11,''),$12,NULLIF($13,''),$14,$15) RETURNING id`,
		orgID, req.BranchID, number, req.Title, req.Description, req.Category, req.Source, string(req.Priority), string(status),
		reporterUser, req.ReporterName, req.CustomerID, req.CustomerPhone, req.AssignedUserID,
		h.service.CalculateSLADueDate(now, req.Priority)).Scan(&id)
	if err != nil {
		writeTicketError(w, err, "support: insert ticket")
		return
	}
	ticket, err := scanTicket(tx.QueryRow(ctx, ticketSelect+" WHERE t.id = $1 AND t.organization_id = $2", id, orgID))
	if err != nil {
		writeTicketError(w, err, "support: reload ticket")
		return
	}
	if err := tx.Commit(ctx); err != nil {
		writeTicketError(w, err, "support: commit ticket")
		return
	}
	response.JSON(w, http.StatusCreated, ticket)
}

func (h *Handler) ticketDetailsDB(w http.ResponseWriter, r *http.Request) {
	orgID := getOrganizationID(r)
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "ticket not found")
		return
	}
	ticket, err := scanTicket(h.db.QueryRow(r.Context(), ticketSelect+" WHERE t.id = $1 AND t.organization_id = $2", id, orgID))
	if errors.Is(err, pgx.ErrNoRows) {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "ticket not found")
		return
	}
	if err != nil {
		writeTicketError(w, err, "support: get ticket")
		return
	}
	rows, err := h.db.Query(r.Context(), `
		SELECT c.id, c.ticket_id, COALESCE(c.author_name, u.full_name, ''), c.comment_text, c.is_internal_note, c.created_at
		FROM ticket_comments c LEFT JOIN users u ON u.id = c.author_user_id
		WHERE c.ticket_id = $1 ORDER BY c.created_at ASC`, id)
	if err != nil {
		writeTicketError(w, err, "support: get comments")
		return
	}
	defer rows.Close()
	comments := make([]*TicketComment, 0)
	for rows.Next() {
		var c TicketComment
		if err := rows.Scan(&c.ID, &c.TicketID, &c.AuthorName, &c.CommentText, &c.IsInternalNote, &c.CreatedAt); err != nil {
			writeTicketError(w, err, "support: scan comment")
			return
		}
		comments = append(comments, &c)
	}
	if err := rows.Err(); err != nil {
		writeTicketError(w, err, "support: get comments")
		return
	}
	response.JSON(w, http.StatusOK, map[string]interface{}{"ticket": ticket, "comments": comments})
}

// mutateTicketDB loads the ticket FOR UPDATE inside a transaction, lets fn change it, and returns
// the reloaded ticket.
func (h *Handler) mutateTicketDB(w http.ResponseWriter, r *http.Request, what string, fn func(ctx context.Context, tx pgx.Tx, current *SupportTicket) error) {
	orgID := getOrganizationID(r)
	ctx := r.Context()
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "ticket not found")
		return
	}
	tx, err := h.db.Begin(ctx)
	if err != nil {
		writeTicketError(w, err, what)
		return
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	var curStatus string
	var curAssignee *uuid.UUID
	err = tx.QueryRow(ctx, `SELECT status, assigned_user_id FROM support_tickets WHERE id = $1 AND organization_id = $2 FOR UPDATE`, id, orgID).Scan(&curStatus, &curAssignee)
	if errors.Is(err, pgx.ErrNoRows) {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "ticket not found")
		return
	}
	if err != nil {
		writeTicketError(w, err, what)
		return
	}
	if err := fn(ctx, tx, &SupportTicket{ID: id, OrganizationID: orgID, Status: TicketStatus(curStatus), AssignedUserID: curAssignee}); err != nil {
		writeTicketError(w, err, what)
		return
	}
	ticket, err := scanTicket(tx.QueryRow(ctx, ticketSelect+" WHERE t.id = $1 AND t.organization_id = $2", id, orgID))
	if err != nil {
		writeTicketError(w, err, what)
		return
	}
	if err := tx.Commit(ctx); err != nil {
		writeTicketError(w, err, what)
		return
	}
	response.JSON(w, http.StatusOK, ticket)
}

func (h *Handler) updateStatusDB(w http.ResponseWriter, r *http.Request, req UpdateTicketStatusRequest) {
	var ticketID, orgID uuid.UUID
	var ticketNum string
	h.mutateTicketDB(w, r, "support: update status", func(ctx context.Context, tx pgx.Tx, cur *SupportTicket) error {
		if err := h.service.ValidateStatusTransition(cur.Status, req.Status); err != nil {
			return &ticketError{http.StatusBadRequest, "INVALID_TRANSITION", err.Error()}
		}
		_, err := tx.Exec(ctx, `
			UPDATE support_tickets SET status = $3::varchar, updated_at = NOW(),
				resolved_at = CASE WHEN $3::varchar IN ('resolved','closed') THEN COALESCE(resolved_at, NOW()) ELSE NULL END
			WHERE id = $1 AND organization_id = $2`, cur.ID, cur.OrganizationID, string(req.Status))
		if err == nil {
			ticketID, orgID, ticketNum = cur.ID, cur.OrganizationID, cur.TicketNumber
		}
		return err
	})
	if ticketID != uuid.Nil {
		h.hub.Broadcast(r.Context(), WSEvent{
			Type:           "ticket:status:changed",
			OrganizationID: orgID,
			TicketID:       &ticketID,
			Payload: map[string]any{
				"id":            ticketID,
				"ticket_number": ticketNum,
				"status":        req.Status,
			},
		})
	}
}

func (h *Handler) assignDB(w http.ResponseWriter, r *http.Request, req AssignTicketRequest) {
	h.mutateTicketDB(w, r, "support: assign ticket", func(ctx context.Context, tx pgx.Tx, cur *SupportTicket) error {
		next := cur.Status
		if req.AssignedUserID != nil {
			if err := requireAssignee(ctx, tx, *req.AssignedUserID, cur.OrganizationID); err != nil {
				return err
			}
			if cur.Status == StatusNew {
				next = StatusAssigned
			}
		} else if cur.Status == StatusAssigned {
			next = StatusNew
		}
		_, err := tx.Exec(ctx, `UPDATE support_tickets SET assigned_user_id = $3, status = $4, updated_at = NOW() WHERE id = $1 AND organization_id = $2`,
			cur.ID, cur.OrganizationID, req.AssignedUserID, string(next))
		return err
	})
}

func (h *Handler) postCommentDB(w http.ResponseWriter, r *http.Request, req PostCommentRequest) {
	orgID, userID := getOrganizationID(r), getUserID(r)
	ctx := r.Context()
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "ticket not found")
		return
	}
	tx, err := h.db.Begin(ctx)
	if err != nil {
		writeTicketError(w, err, "support: begin comment")
		return
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	var exists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM support_tickets WHERE id = $1 AND organization_id = $2)`, id, orgID).Scan(&exists); err != nil {
		writeTicketError(w, err, "support: verify ticket")
		return
	}
	if !exists {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "ticket not found")
		return
	}
	author := &userID
	if userID == uuid.Nil {
		author = nil
	}
	var c TicketComment
	err = tx.QueryRow(ctx, `
		INSERT INTO ticket_comments (ticket_id, author_user_id, author_name, comment_text, is_internal_note)
		VALUES ($1, $2, NULLIF($3, ''), $4, $5)
		RETURNING id, ticket_id, COALESCE(author_name, ''), comment_text, is_internal_note, created_at`,
		id, author, req.AuthorName, req.CommentText, req.IsInternalNote).
		Scan(&c.ID, &c.TicketID, &c.AuthorName, &c.CommentText, &c.IsInternalNote, &c.CreatedAt)
	if err != nil {
		writeTicketError(w, err, "support: insert comment")
		return
	}
	if _, err := tx.Exec(ctx, `UPDATE support_tickets SET updated_at = NOW() WHERE id = $1 AND organization_id = $2`, id, orgID); err != nil {
		writeTicketError(w, err, "support: touch ticket")
		return
	}
	if err := tx.Commit(ctx); err != nil {
		writeTicketError(w, err, "support: commit comment")
		return
	}
	response.JSON(w, http.StatusCreated, c)
}

func decodeBody(w http.ResponseWriter, r *http.Request, dst any) bool {
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid request body")
		return false
	}
	return true
}
