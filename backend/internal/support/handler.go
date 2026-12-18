package support

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/invostar/invostar/pkg/authctx"
	"github.com/invostar/invostar/pkg/rbac"
	"github.com/invostar/invostar/pkg/response"
	"github.com/jackc/pgx/v5/pgxpool"
)

type CreateTicketRequest struct {
	Title         string         `json:"title"`
	Description   string         `json:"description"`
	Category      string         `json:"category"`
	Source        string         `json:"source"`
	Priority      TicketPriority `json:"priority"`
	ReporterName  string         `json:"reporter_name"`
	CustomerPhone string         `json:"customer_phone,omitempty"`
	AssignedTo    string         `json:"assigned_to,omitempty"` // mock mode only; Postgres mode uses assigned_user_id
	// Optional links, each verified to belong to the caller's organization.
	AssignedUserID *uuid.UUID `json:"assigned_user_id,omitempty"`
	BranchID       *uuid.UUID `json:"branch_id,omitempty"`
	CustomerID     *uuid.UUID `json:"customer_id,omitempty"`
}

type UpdateTicketStatusRequest struct {
	Status TicketStatus `json:"status"`
}

type PostCommentRequest struct {
	AuthorName     string `json:"author_name"`
	CommentText    string `json:"comment_text"`
	IsInternalNote bool   `json:"is_internal_note"`
}

type SendChatMessageRequest struct {
	SenderName  string `json:"sender_name"`
	SenderRole  string `json:"sender_role"`
	MessageText string `json:"message_text"`
	Attachment  string `json:"attachment,omitempty"`
}

// Handler handles HTTP requests for Support Tickets and Internal Chat.
type Handler struct {
	db             *pgxpool.Pool
	authMiddleware func(http.Handler) http.Handler
	service        *Service
	mockMu         sync.RWMutex
	tickets        map[string]*SupportTicket
	comments       map[string][]*TicketComment
	channels       map[string]*ChatChannel
	channelMsgs    map[string][]*ChatMessage
}

// NewHandler constructs a support and collaboration HTTP handler with seeded mock data.
func NewHandler(db *pgxpool.Pool, authMiddleware ...func(http.Handler) http.Handler) *Handler {
	var mw func(http.Handler) http.Handler
	if len(authMiddleware) > 0 {
		mw = authMiddleware[0]
	}
	h := &Handler{
		db:             db,
		authMiddleware: mw,
		service:        NewService(),
		tickets:        make(map[string]*SupportTicket),
		comments:       make(map[string][]*TicketComment),
		channels:       make(map[string]*ChatChannel),
		channelMsgs:    make(map[string][]*ChatMessage),
	}
	h.seedMockSupport()
	return h
}

func getOrganizationID(r *http.Request) uuid.UUID {
	if id, ok := authctx.FromContext(r.Context()); ok && id.OrganizationID != uuid.Nil {
		return id.OrganizationID
	}
	// No identity: never default to a real tenant. Routers reject such requests earlier
	// (authctx.RequireOrganization); uuid.Nil matches no row.
	return uuid.Nil
}

func getUserID(r *http.Request) uuid.UUID {
	if id, ok := authctx.FromContext(r.Context()); ok && id.UserID != uuid.Nil {
		return id.UserID
	}
	return uuid.Nil
}

// Routes registers Support Ticket and Internal Chat endpoints.
func (h *Handler) Routes() chi.Router {
	r := chi.NewRouter()

	if h.authMiddleware != nil {
		r.Use(h.authMiddleware)
	}
	r.Use(authctx.RequireOrganization)

	need := rbac.RequirePermission

	r.With(need(rbac.TicketsTicketView)).Get("/assignees", h.GetAssignees)
	r.With(need(rbac.TicketsTicketView)).Get("/tickets", h.GetTickets)
	r.With(need(rbac.TicketsTicketView)).Post("/tickets", h.CreateTicket)
	r.With(need(rbac.TicketsTicketView)).Get("/tickets/{id}", h.GetTicketDetails)
	r.With(need(rbac.TicketsTicketManage)).Patch("/tickets/{id}/status", h.UpdateTicketStatus)
	r.With(need(rbac.TicketsTicketManage)).Patch("/tickets/{id}/assign", h.AssignTicket)
	r.With(need(rbac.TicketsTicketView)).Post("/tickets/{id}/comments", h.PostComment)

	r.With(need(rbac.ChatMessageView)).Get("/channels", h.GetChannels)
	r.With(need(rbac.ChatMessageView)).Get("/channels/{id}/messages", h.GetChannelMessages)
	r.With(need(rbac.ChatMessageSend)).Post("/channels/{id}/messages", h.SendChannelMessage)

	return r
}

func (h *Handler) seedMockSupport() {
	h.mockMu.Lock()
	defer h.mockMu.Unlock()

	now := time.Now()
	orgID := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	branchID := uuid.MustParse("b1000000-0000-0000-0000-000000000001")

	// 1. Support Tickets
	t1ID := uuid.MustParse("81000000-0000-0000-0000-000000000001")
	t1 := &SupportTicket{
		ID:             t1ID,
		OrganizationID: orgID,
		BranchID:       &branchID,
		TicketNumber:   "TCK-20261018-001",
		Title:          "Thermal Printer ESC/POS Paper Jam on POS Register 01",
		Description:    "Cashier reports 80mm thermal receipt cutter jammed during peak lunch hour rush.",
		Category:       "pos_hardware",
		Source:         "internal_staff",
		Priority:       PriorityUrgent,
		Status:         StatusInProgress,
		ReporterName:   "Sarah Jenkins (Cashier)",
		AssignedTo:     "Alex Rivera (Store IT)",
		SLADueAt:       h.service.CalculateSLADueDate(now.Add(-10*time.Minute), PriorityUrgent),
		CreatedAt:      now.Add(-10 * time.Minute),
		UpdatedAt:      now.Add(-5 * time.Minute),
		CommentsCount:  2,
	}

	t2ID := uuid.MustParse("81000000-0000-0000-0000-000000000002")
	t2 := &SupportTicket{
		ID:             t2ID,
		OrganizationID: orgID,
		BranchID:       &branchID,
		TicketNumber:   "TCK-20261018-002",
		Title:          "Customer Inquiry: Payment Confirmation for INV-2026-0089",
		Description:    "Apex Retailers asking via WhatsApp whether their wire payment was credited to account.",
		Category:       "billing",
		Source:         "whatsapp",
		Priority:       PriorityMedium,
		Status:         StatusAssigned,
		ReporterName:   "WhatsApp Inbound",
		CustomerPhone:  "+15559998877",
		AssignedTo:     "Elena Rostova (Accountant)",
		SLADueAt:       h.service.CalculateSLADueDate(now.Add(-2*time.Hour), PriorityMedium),
		CreatedAt:      now.Add(-2 * time.Hour),
		UpdatedAt:      now.Add(-1 * time.Hour),
		CommentsCount:  1,
	}

	h.tickets[t1ID.String()] = t1
	h.tickets[t2ID.String()] = t2

	// Comments for T1
	h.comments[t1ID.String()] = []*TicketComment{
		{
			ID:             uuid.New(),
			TicketID:       t1ID,
			AuthorName:     "Sarah Jenkins",
			CommentText:    "Cutter jammed right after receipt #10492 printed.",
			IsInternalNote: false,
			CreatedAt:      now.Add(-9 * time.Minute),
		},
		{
			ID:             uuid.New(),
			TicketID:       t1ID,
			AuthorName:     "Alex Rivera",
			CommentText:    "Internal Note: Bringing a replacement thermal head from backup closet.",
			IsInternalNote: true,
			CreatedAt:      now.Add(-4 * time.Minute),
		},
	}

	// 2. Chat Channels
	c1ID := uuid.MustParse("91000000-0000-0000-0000-000000000001")
	c2ID := uuid.MustParse("91000000-0000-0000-0000-000000000002")
	c3ID := uuid.MustParse("91000000-0000-0000-0000-000000000003")

	h.channels[c1ID.String()] = &ChatChannel{
		ID:          c1ID,
		Name:        "#downtown-flagship-staff",
		ChannelType: ChannelBranch,
		UnreadCount: 0,
		CreatedAt:   now.Add(-72 * time.Hour),
	}
	h.channels[c2ID.String()] = &ChatChannel{
		ID:          c2ID,
		Name:        "#accounting-and-finance",
		ChannelType: ChannelDepartment,
		UnreadCount: 1,
		CreatedAt:   now.Add(-72 * time.Hour),
	}
	h.channels[c3ID.String()] = &ChatChannel{
		ID:            c3ID,
		Name:          "Thread: Stock Transfer TR-2026-0014",
		ChannelType:   ChannelTransaction,
		ReferenceType: "stock_transfer",
		UnreadCount:   0,
		CreatedAt:     now.Add(-5 * time.Hour),
	}

	// Messages for C1 (#downtown-flagship-staff)
	h.channelMsgs[c1ID.String()] = []*ChatMessage{
		{
			ID:          uuid.New(),
			ChannelID:   c1ID,
			SenderName:  "Marcus Vance",
			SenderRole:  "Store Manager",
			MessageText: "Good morning team! Remember we have a fresh delivery of artisan coffee arriving at 2 PM.",
			CreatedAt:   now.Add(-4 * time.Hour),
		},
		{
			ID:          uuid.New(),
			ChannelID:   c1ID,
			SenderName:  "Sarah Jenkins",
			SenderRole:  "Cashier",
			MessageText: "Got it! Register 01 float has been counted and locked in.",
			CreatedAt:   now.Add(-3 * time.Hour),
		},
	}
}

// GetTickets lists tickets with optional filters: status, priority, category, source, assigned_to
// (a user id, "me" or "unassigned") and q (free-text search).
func (h *Handler) GetTickets(w http.ResponseWriter, r *http.Request) {
	if h.db != nil {
		h.listTicketsDB(w, r)
		return
	}
	h.mockMu.RLock()
	defer h.mockMu.RUnlock()

	qp := r.URL.Query()
	statusFilter, priorityFilter := qp.Get("status"), qp.Get("priority")
	categoryFilter, sourceFilter, assignedFilter := qp.Get("category"), qp.Get("source"), qp.Get("assigned_to")
	search := strings.ToLower(strings.TrimSpace(qp.Get("q")))
	orgID := getOrganizationID(r)

	list := make([]*SupportTicket, 0, len(h.tickets))
	for _, t := range h.tickets {
		if t.OrganizationID != orgID {
			continue
		}
		if statusFilter != "" && statusFilter != "all" && string(t.Status) != statusFilter {
			continue
		}
		if priorityFilter != "" && priorityFilter != "all" && string(t.Priority) != priorityFilter {
			continue
		}
		if categoryFilter != "" && t.Category != categoryFilter {
			continue
		}
		if sourceFilter != "" && t.Source != sourceFilter {
			continue
		}
		switch assignedFilter {
		case "":
		case "unassigned":
			if t.AssignedUserID != nil || t.AssignedTo != "" {
				continue
			}
		case "me":
			if t.AssignedUserID == nil || *t.AssignedUserID != getUserID(r) {
				continue
			}
		default:
			if t.AssignedUserID == nil || t.AssignedUserID.String() != assignedFilter {
				continue
			}
		}
		if search != "" && !strings.Contains(strings.ToLower(t.Title+" "+t.Description+" "+t.TicketNumber+" "+t.ReporterName), search) {
			continue
		}
		list = append(list, t)
	}

	response.JSON(w, http.StatusOK, list)
}

// CreateTicket creates a new support escalation.
func (h *Handler) CreateTicket(w http.ResponseWriter, r *http.Request) {
	var req CreateTicketRequest
	if !decodeBody(w, r, &req) {
		return
	}

	if req.Title == "" || req.Description == "" {
		response.Error(w, http.StatusBadRequest, "REQUIRED_FIELDS", "title and description are required")
		return
	}

	if req.Priority == "" {
		req.Priority = PriorityMedium
	}
	if !validPriority(req.Priority) {
		response.Error(w, http.StatusBadRequest, "INVALID_PRIORITY", "priority must be urgent, high, medium or low")
		return
	}
	if req.Category == "" {
		req.Category = "customer"
	}
	if req.Source == "" {
		req.Source = "internal_staff"
	}
	if h.db != nil {
		h.createTicketDB(w, r, req)
		return
	}

	now := time.Now().UTC()
	h.mockMu.Lock()
	defer h.mockMu.Unlock()

	ticket := &SupportTicket{
		ID:             uuid.New(),
		OrganizationID: getOrganizationID(r),
		BranchID:       req.BranchID,
		TicketNumber:   fmt.Sprintf("TCK-%s-%03d", now.Format("20060102"), len(h.tickets)+1),
		Title:          req.Title,
		Description:    req.Description,
		Category:       req.Category,
		Source:         req.Source,
		Priority:       req.Priority,
		Status:         StatusNew,
		ReporterName:   req.ReporterName,
		CustomerPhone:  req.CustomerPhone,
		AssignedTo:     req.AssignedTo,
		AssignedUserID: req.AssignedUserID,
		CustomerID:     req.CustomerID,
		SLADueAt:       h.service.CalculateSLADueDate(now, req.Priority),
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	if ticket.AssignedUserID != nil {
		ticket.Status = StatusAssigned
	}

	h.tickets[ticket.ID.String()] = ticket
	h.comments[ticket.ID.String()] = make([]*TicketComment, 0)

	response.JSON(w, http.StatusCreated, ticket)
}

// GetTicketDetails returns ticket information and comments thread.
func (h *Handler) GetTicketDetails(w http.ResponseWriter, r *http.Request) {
	if h.db != nil {
		h.ticketDetailsDB(w, r)
		return
	}
	ticketID := chi.URLParam(r, "id")

	h.mockMu.RLock()
	defer h.mockMu.RUnlock()

	ticket, exists := h.tickets[ticketID]
	if !exists || ticket.OrganizationID != getOrganizationID(r) {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "ticket not found")
		return
	}

	comments := h.comments[ticketID]
	if comments == nil {
		comments = make([]*TicketComment, 0)
	}

	response.JSON(w, http.StatusOK, map[string]interface{}{"ticket": ticket, "comments": comments})
}

// UpdateTicketStatus transitions the state machine.
func (h *Handler) UpdateTicketStatus(w http.ResponseWriter, r *http.Request) {
	var req UpdateTicketStatusRequest
	if !decodeBody(w, r, &req) {
		return
	}
	if h.db != nil {
		h.updateStatusDB(w, r, req)
		return
	}

	h.mockMu.Lock()
	defer h.mockMu.Unlock()

	ticket, exists := h.tickets[chi.URLParam(r, "id")]
	if !exists || ticket.OrganizationID != getOrganizationID(r) {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "ticket not found")
		return
	}

	if err := h.service.ValidateStatusTransition(ticket.Status, req.Status); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_TRANSITION", err.Error())
		return
	}

	ticket.Status = req.Status
	ticket.UpdatedAt = time.Now()
	if req.Status == StatusResolved || req.Status == StatusClosed {
		now := time.Now()
		ticket.ResolvedAt = &now
	} else {
		ticket.ResolvedAt = nil
	}

	response.JSON(w, http.StatusOK, ticket)
}

// PostComment appends a comment or internal note to a ticket.
func (h *Handler) PostComment(w http.ResponseWriter, r *http.Request) {
	var req PostCommentRequest
	if !decodeBody(w, r, &req) {
		return
	}
	if req.CommentText == "" {
		response.Error(w, http.StatusBadRequest, "EMPTY_COMMENT", "comment text is required")
		return
	}
	if h.db != nil {
		h.postCommentDB(w, r, req)
		return
	}

	ticketID := chi.URLParam(r, "id")
	h.mockMu.Lock()
	defer h.mockMu.Unlock()

	ticket, exists := h.tickets[ticketID]
	if !exists || ticket.OrganizationID != getOrganizationID(r) {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "ticket not found")
		return
	}

	comment := &TicketComment{
		ID:             uuid.New(),
		TicketID:       ticket.ID,
		AuthorName:     req.AuthorName,
		CommentText:    req.CommentText,
		IsInternalNote: req.IsInternalNote,
		CreatedAt:      time.Now(),
	}

	h.comments[ticketID] = append(h.comments[ticketID], comment)
	ticket.CommentsCount = len(h.comments[ticketID])
	ticket.UpdatedAt = time.Now()

	response.JSON(w, http.StatusCreated, comment)
}

// AssignTicket assigns a ticket to a staff member of the caller's organization, or unassigns it
// when assigned_user_id is null.
func (h *Handler) AssignTicket(w http.ResponseWriter, r *http.Request) {
	var req AssignTicketRequest
	if !decodeBody(w, r, &req) {
		return
	}
	if h.db != nil {
		h.assignDB(w, r, req)
		return
	}
	h.mockMu.Lock()
	defer h.mockMu.Unlock()
	ticket, exists := h.tickets[chi.URLParam(r, "id")]
	if !exists || ticket.OrganizationID != getOrganizationID(r) {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "ticket not found")
		return
	}
	ticket.AssignedUserID, ticket.AssignedTo = nil, ""
	if req.AssignedUserID != nil {
		ticket.AssignedUserID = req.AssignedUserID
		ticket.AssignedTo = "Staff " + req.AssignedUserID.String()[:8]
		if ticket.Status == StatusNew {
			ticket.Status = StatusAssigned
		}
	} else if ticket.Status == StatusAssigned {
		ticket.Status = StatusNew
	}
	ticket.UpdatedAt = time.Now()
	response.JSON(w, http.StatusOK, ticket)
}

// GetAssignees lists the active staff of the caller's organization a ticket can be assigned to.
func (h *Handler) GetAssignees(w http.ResponseWriter, r *http.Request) {
	if h.db != nil {
		h.listAssigneesDB(w, r)
		return
	}
	response.JSON(w, http.StatusOK, []Assignee{})
}

// GetChannels returns list of active team chat channels.
func (h *Handler) GetChannels(w http.ResponseWriter, r *http.Request) {
	if h.db != nil {
		orgID := getOrganizationID(r)
		ctx := r.Context()

		rows, err := h.db.Query(ctx, `
			SELECT id, name, channel_type, reference_type, reference_id, created_at
			FROM chat_channels
			WHERE organization_id = $1
			ORDER BY created_at ASC
		`, orgID)
		if err == nil {
			var list []*ChatChannel
			for rows.Next() {
				var c ChatChannel
				var cTypeStr string
				if scanErr := rows.Scan(&c.ID, &c.Name, &cTypeStr, &c.ReferenceType, &c.ReferenceID, &c.CreatedAt); scanErr == nil {
					c.ChannelType = ChannelType(cTypeStr)
					list = append(list, &c)
				}
			}
			rows.Close()
			if len(list) > 0 {
				response.JSON(w, http.StatusOK, list)
				return
			}
		}
	}

	h.mockMu.RLock()
	defer h.mockMu.RUnlock()

	list := make([]*ChatChannel, 0, len(h.channels))
	for _, c := range h.channels {
		list = append(list, c)
	}

	response.JSON(w, http.StatusOK, list)
}

// GetChannelMessages returns chat history for a channel.
func (h *Handler) GetChannelMessages(w http.ResponseWriter, r *http.Request) {
	channelID := chi.URLParam(r, "id")

	if h.db != nil {
		cID, err := uuid.Parse(channelID)
		if err == nil {
			ctx := r.Context()
			rows, err := h.db.Query(ctx, `
				SELECT cm.id, cm.channel_id, COALESCE(u.name, 'Staff'), COALESCE(u.role, 'member'),
				       cm.message_text, cm.created_at
				FROM chat_messages cm
				LEFT JOIN users u ON u.id = cm.sender_id
				WHERE cm.channel_id = $1
				ORDER BY cm.created_at ASC
			`, cID)
			if err == nil {
				var messages []*ChatMessage
				for rows.Next() {
					var msg ChatMessage
					if scanErr := rows.Scan(&msg.ID, &msg.ChannelID, &msg.SenderName, &msg.SenderRole, &msg.MessageText, &msg.CreatedAt); scanErr == nil {
						messages = append(messages, &msg)
					}
				}
				rows.Close()
				if len(messages) > 0 {
					response.JSON(w, http.StatusOK, messages)
					return
				}
			}
		}
	}

	h.mockMu.RLock()
	defer h.mockMu.RUnlock()

	messages := h.channelMsgs[channelID]
	if messages == nil {
		messages = make([]*ChatMessage, 0)
	}

	response.JSON(w, http.StatusOK, messages)
}

// SendChannelMessage sends a real-time message to a channel.
func (h *Handler) SendChannelMessage(w http.ResponseWriter, r *http.Request) {
	channelID := chi.URLParam(r, "id")

	var req SendChatMessageRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid request body: "+err.Error())
		return
	}

	if req.MessageText == "" {
		response.Error(w, http.StatusBadRequest, "EMPTY_MESSAGE", "message text is required")
		return
	}

	cID, err := uuid.Parse(channelID)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_CHANNEL_ID", "invalid channel UUID")
		return
	}

	if h.db != nil {
		orgID := getOrganizationID(r)
		ctx := r.Context()

		senderID := getUserID(r)
		if senderID == uuid.Nil {
			_ = h.db.QueryRow(ctx, `SELECT id FROM users WHERE organization_id = $1 LIMIT 1`, orgID).Scan(&senderID)
		}
		if senderID == uuid.Nil {
			goto mockChatFallback
		}

		now := time.Now().UTC()
		msgID := uuid.New()
		_, err = h.db.Exec(ctx, `
			INSERT INTO chat_messages (
				id, channel_id, sender_id, message_text, created_at, updated_at
			) VALUES ($1, $2, $3, $4, $5, $6)
		`, msgID, cID, senderID, req.MessageText, now, now)
		if err != nil {
			goto mockChatFallback
		}

		msg := &ChatMessage{
			ID:          msgID,
			ChannelID:   cID,
			SenderName:  req.SenderName,
			SenderRole:  req.SenderRole,
			MessageText: req.MessageText,
			Attachment:  req.Attachment,
			CreatedAt:   now,
		}
		response.JSON(w, http.StatusCreated, msg)
		return
	}

mockChatFallback:
	h.mockMu.Lock()
	defer h.mockMu.Unlock()

	msg := &ChatMessage{
		ID:          uuid.New(),
		ChannelID:   cID,
		SenderName:  req.SenderName,
		SenderRole:  req.SenderRole,
		MessageText: req.MessageText,
		Attachment:  req.Attachment,
		CreatedAt:   time.Now(),
	}

	h.channelMsgs[channelID] = append(h.channelMsgs[channelID], msg)

	response.JSON(w, http.StatusCreated, msg)
}
