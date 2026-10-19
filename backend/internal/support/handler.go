package support

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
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
	AssignedTo    string         `json:"assigned_to,omitempty"`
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
	db          *pgxpool.Pool
	service     *Service
	mockMu      sync.RWMutex
	tickets     map[string]*SupportTicket
	comments    map[string][]*TicketComment
	channels    map[string]*ChatChannel
	channelMsgs map[string][]*ChatMessage
}

// NewHandler constructs a support and collaboration HTTP handler with seeded mock data.
func NewHandler(db *pgxpool.Pool) *Handler {
	h := &Handler{
		db:          db,
		service:     NewService(),
		tickets:     make(map[string]*SupportTicket),
		comments:    make(map[string][]*TicketComment),
		channels:    make(map[string]*ChatChannel),
		channelMsgs: make(map[string][]*ChatMessage),
	}
	h.seedMockSupport()
	return h
}

// Routes registers Support Ticket and Internal Chat endpoints.
func (h *Handler) Routes() chi.Router {
	r := chi.NewRouter()

	r.Get("/tickets", h.GetTickets)
	r.Post("/tickets", h.CreateTicket)
	r.Get("/tickets/{id}", h.GetTicketDetails)
	r.Patch("/tickets/{id}/status", h.UpdateTicketStatus)
	r.Post("/tickets/{id}/comments", h.PostComment)

	r.Get("/channels", h.GetChannels)
	r.Get("/channels/{id}/messages", h.GetChannelMessages)
	r.Post("/channels/{id}/messages", h.SendChannelMessage)

	return r
}

func (h *Handler) seedMockSupport() {
	h.mockMu.Lock()
	defer h.mockMu.Unlock()

	now := time.Now()
	orgID := uuid.MustParse("a1000000-0000-0000-0000-000000000001")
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

// GetTickets lists tickets with optional query filters.
func (h *Handler) GetTickets(w http.ResponseWriter, r *http.Request) {
	h.mockMu.RLock()
	defer h.mockMu.RUnlock()

	statusFilter := r.URL.Query().Get("status")
	priorityFilter := r.URL.Query().Get("priority")

	list := make([]*SupportTicket, 0, len(h.tickets))
	for _, t := range h.tickets {
		if statusFilter != "" && string(t.Status) != statusFilter {
			continue
		}
		if priorityFilter != "" && string(t.Priority) != priorityFilter {
			continue
		}
		list = append(list, t)
	}

	response.JSON(w, http.StatusOK, list)
}

// CreateTicket creates a new support escalation.
func (h *Handler) CreateTicket(w http.ResponseWriter, r *http.Request) {
	var req CreateTicketRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid request body: "+err.Error())
		return
	}

	if req.Title == "" || req.Description == "" {
		response.Error(w, http.StatusBadRequest, "REQUIRED_FIELDS", "title and description are required")
		return
	}

	if req.Priority == "" {
		req.Priority = PriorityMedium
	}

	h.mockMu.Lock()
	defer h.mockMu.Unlock()

	now := time.Now()
	orgID := uuid.MustParse("a1000000-0000-0000-0000-000000000001")
	ticketNumber := fmt.Sprintf("TCK-%s-%03d", now.Format("20060102"), len(h.tickets)+1)

	ticket := &SupportTicket{
		ID:             uuid.New(),
		OrganizationID: orgID,
		TicketNumber:   ticketNumber,
		Title:          req.Title,
		Description:    req.Description,
		Category:       req.Category,
		Source:         req.Source,
		Priority:       req.Priority,
		Status:         StatusNew,
		ReporterName:   req.ReporterName,
		CustomerPhone:  req.CustomerPhone,
		AssignedTo:     req.AssignedTo,
		SLADueAt:       h.service.CalculateSLADueDate(now, req.Priority),
		CreatedAt:      now,
		UpdatedAt:      now,
		CommentsCount:  0,
	}

	h.tickets[ticket.ID.String()] = ticket
	h.comments[ticket.ID.String()] = make([]*TicketComment, 0)

	response.JSON(w, http.StatusCreated, ticket)
}

// GetTicketDetails returns ticket information and comments thread.
func (h *Handler) GetTicketDetails(w http.ResponseWriter, r *http.Request) {
	ticketID := chi.URLParam(r, "id")

	h.mockMu.RLock()
	defer h.mockMu.RUnlock()

	ticket, exists := h.tickets[ticketID]
	if !exists {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "ticket not found")
		return
	}

	comments := h.comments[ticketID]
	if comments == nil {
		comments = make([]*TicketComment, 0)
	}

	data := map[string]interface{}{
		"ticket":   ticket,
		"comments": comments,
	}

	response.JSON(w, http.StatusOK, data)
}

// UpdateTicketStatus transitions the state machine.
func (h *Handler) UpdateTicketStatus(w http.ResponseWriter, r *http.Request) {
	ticketID := chi.URLParam(r, "id")

	var req UpdateTicketStatusRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid request body: "+err.Error())
		return
	}

	h.mockMu.Lock()
	defer h.mockMu.Unlock()

	ticket, exists := h.tickets[ticketID]
	if !exists {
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
	}

	response.JSON(w, http.StatusOK, ticket)
}

// PostComment appends a comment or internal note to a ticket.
func (h *Handler) PostComment(w http.ResponseWriter, r *http.Request) {
	ticketID := chi.URLParam(r, "id")

	var req PostCommentRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid request body: "+err.Error())
		return
	}

	if req.CommentText == "" {
		response.Error(w, http.StatusBadRequest, "EMPTY_COMMENT", "comment text is required")
		return
	}

	h.mockMu.Lock()
	defer h.mockMu.Unlock()

	ticket, exists := h.tickets[ticketID]
	if !exists {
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

// GetChannels returns list of active team chat channels.
func (h *Handler) GetChannels(w http.ResponseWriter, r *http.Request) {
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

	h.mockMu.Lock()
	defer h.mockMu.Unlock()

	cID, err := uuid.Parse(channelID)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_CHANNEL_ID", "invalid channel UUID")
		return
	}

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

