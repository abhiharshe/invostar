package whatsapp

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

type SendMessageRequest struct {
	RecipientPhone string   `json:"recipient_phone"`
	TemplateName   string   `json:"template_name,omitempty"`
	TemplateParams []string `json:"template_params,omitempty"`
	CustomText     string   `json:"custom_text,omitempty"`
	MediaURL       string   `json:"media_url,omitempty"`
	ReferenceType  string   `json:"reference_type,omitempty"`
	ReferenceID    string   `json:"reference_id,omitempty"`
}

// MetaWebhookPayload models Meta's inbound message webhook JSON.
type MetaWebhookPayload struct {
	Object string `json:"object"`
	Entry  []struct {
		ID      string `json:"id"`
		Changes []struct {
			Value struct {
				MessagingProduct string `json:"messaging_product"`
				Contacts         []struct {
					Profile struct {
						Name string `json:"name"`
					} `json:"profile"`
					WAID string `json:"wa_id"`
				} `json:"contacts"`
				Messages []struct {
					From      string `json:"from"`
					ID        string `json:"id"`
					Timestamp string `json:"timestamp"`
					Text      struct {
						Body string `json:"body"`
					} `json:"text"`
				} `json:"messages"`
			} `json:"value"`
			Field string `json:"field"`
		} `json:"changes"`
	} `json:"entry"`
}

// Handler handles WhatsApp Cloud API HTTP and webhook routes.
type Handler struct {
	db       *pgxpool.Pool
	service  *Service
	mockMu   sync.RWMutex
	messages map[string]*WhatsAppMessage
}

// NewHandler constructs a WhatsApp HTTP handler.
func NewHandler(db *pgxpool.Pool) *Handler {
	svc := NewService("invostar_wa_verify_secret_2026")
	h := &Handler{
		db:       db,
		service:  svc,
		messages: make(map[string]*WhatsAppMessage),
	}
	h.seedMockMessages()
	return h
}

// Routes registers the WhatsApp API routes.
func (h *Handler) Routes() chi.Router {
	r := chi.NewRouter()

	r.Get("/webhook", h.VerifyWebhook)
	r.Post("/webhook", h.HandleWebhook)
	r.Get("/templates", h.GetTemplates)
	r.Get("/messages", h.GetMessages)
	r.Post("/send", h.SendMessage)

	return r
}

func (h *Handler) seedMockMessages() {
	h.mockMu.Lock()
	defer h.mockMu.Unlock()

	now := time.Now()
	orgID := uuid.MustParse("a1000000-0000-0000-0000-000000000001")
	branchID := uuid.MustParse("b1000000-0000-0000-0000-000000000001")

	m1 := &WhatsAppMessage{
		ID:             uuid.MustParse("71000000-0000-0000-0000-000000000001"),
		OrganizationID: orgID,
		BranchID:       &branchID,
		Direction:      DirectionOutbound,
		RecipientPhone: "+15551234567",
		SenderPhone:    "+15559876543",
		WAMessageID:    "wamid.HBgLMTE1NTUxMjM0NTY3FQIAERgSMTAwMDAwMDAwMDAwMDAwMDAA",
		TemplateName:   "pos_digital_receipt",
		MessageBody:    "Hello John, thank you for shopping at Invostar Flagship! Your receipt #POS-2026-10492 for $142.50 is ready. Items: 3.",
		Status:         StatusDelivered,
		CreatedAt:      now.Add(-2 * time.Hour),
		UpdatedAt:      now.Add(-2 * time.Hour),
	}

	m2 := &WhatsAppMessage{
		ID:             uuid.MustParse("71000000-0000-0000-0000-000000000002"),
		OrganizationID: orgID,
		BranchID:       &branchID,
		Direction:      DirectionInbound,
		RecipientPhone: "+15559876543",
		SenderPhone:    "+15551234567",
		WAMessageID:    "wamid.HBgLMTE1NTUxMjM0NTY3FQIAERgSMTAwMDAwMDAwMDAwMDAwMDBB",
		MessageBody:    "Thanks! Can I also get the warranty details for the coffee beans grinder?",
		Status:         StatusRead,
		CreatedAt:      now.Add(-90 * time.Minute),
		UpdatedAt:      now.Add(-90 * time.Minute),
	}

	m3 := &WhatsAppMessage{
		ID:             uuid.MustParse("71000000-0000-0000-0000-000000000003"),
		OrganizationID: orgID,
		BranchID:       &branchID,
		Direction:      DirectionOutbound,
		RecipientPhone: "+15559998877",
		SenderPhone:    "+15559876543",
		WAMessageID:    "wamid.HBgLMTE1NTk5OTg4NzdFQIAERgSMTAwMDAwMDAwMDAwMDAwMDCC",
		TemplateName:   "b2b_invoice_dispatch",
		MessageBody:    "Dear Apex Retailers, Tax Invoice #INV-2026-0089 from Invostar has been issued for $4,200.00. Due date: 15-Nov-2026.",
		Status:         StatusRead,
		CreatedAt:      now.Add(-30 * time.Minute),
		UpdatedAt:      now.Add(-28 * time.Minute),
	}

	h.messages[m1.ID.String()] = m1
	h.messages[m2.ID.String()] = m2
	h.messages[m3.ID.String()] = m3
}

// VerifyWebhook satisfies Meta's GET verification handshake challenge.
func (h *Handler) VerifyWebhook(w http.ResponseWriter, r *http.Request) {
	mode := r.URL.Query().Get("hub.mode")
	token := r.URL.Query().Get("hub.verify_token")
	challenge := r.URL.Query().Get("hub.challenge")

	if validChallenge, ok := h.service.VerifyWebhook(mode, token, challenge); ok {
		w.Header().Set("Content-Type", "text/plain")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(validChallenge))
		return
	}

	response.Error(w, http.StatusForbidden, "FORBIDDEN", "webhook verification failed")
}

// HandleWebhook ingests incoming events from Meta Cloud API.
func (h *Handler) HandleWebhook(w http.ResponseWriter, r *http.Request) {
	var payload MetaWebhookPayload
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_PAYLOAD", "invalid meta webhook payload: "+err.Error())
		return
	}

	h.mockMu.Lock()
	defer h.mockMu.Unlock()

	orgID := uuid.MustParse("a1000000-0000-0000-0000-000000000001")

	// Parse incoming message events
	for _, entry := range payload.Entry {
		for _, change := range entry.Changes {
			for _, msg := range change.Value.Messages {
				inboundMsg := &WhatsAppMessage{
					ID:             uuid.New(),
					OrganizationID: orgID,
					Direction:      DirectionInbound,
					RecipientPhone: "+15559876543", // store number
					SenderPhone:    "+" + msg.From,
					WAMessageID:    msg.ID,
					MessageBody:    msg.Text.Body,
					Status:         StatusRead,
					CreatedAt:      time.Now(),
					UpdatedAt:      time.Now(),
				}
				h.messages[inboundMsg.ID.String()] = inboundMsg
			}
		}
	}

	// Meta webhook requires immediate 200 OK
	w.WriteHeader(http.StatusOK)
	w.Write([]byte("EVENT_RECEIVED"))
}

// GetTemplates returns all registered HSM templates.
func (h *Handler) GetTemplates(w http.ResponseWriter, r *http.Request) {
	templates := h.service.GetTemplates()
	response.JSON(w, http.StatusOK, templates)
}

// GetMessages lists logged messages.
func (h *Handler) GetMessages(w http.ResponseWriter, r *http.Request) {
	h.mockMu.RLock()
	defer h.mockMu.RUnlock()

	list := make([]*WhatsAppMessage, 0, len(h.messages))
	for _, m := range h.messages {
		list = append(list, m)
	}

	response.JSON(w, http.StatusOK, list)
}

// SendMessage sends an outbound WhatsApp message using an HSM template or freeform text.
func (h *Handler) SendMessage(w http.ResponseWriter, r *http.Request) {
	var req SendMessageRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid request body: "+err.Error())
		return
	}

	validatedPhone, err := h.service.ValidateE164(req.RecipientPhone)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_PHONE", err.Error())
		return
	}

	var messageBody string
	if req.TemplateName != "" {
		body, err := h.service.FormatTemplate(req.TemplateName, req.TemplateParams)
		if err != nil {
			response.Error(w, http.StatusBadRequest, "TEMPLATE_ERROR", err.Error())
			return
		}
		messageBody = body
	} else if req.CustomText != "" {
		messageBody = req.CustomText
	} else {
		response.Error(w, http.StatusBadRequest, "EMPTY_MESSAGE", "either template_name or custom_text must be provided")
		return
	}

	h.mockMu.Lock()
	defer h.mockMu.Unlock()

	orgID := uuid.MustParse("a1000000-0000-0000-0000-000000000001")
	var refID *uuid.UUID
	if req.ReferenceID != "" {
		if parsed, err := uuid.Parse(req.ReferenceID); err == nil {
			refID = &parsed
		}
	}

	msg := &WhatsAppMessage{
		ID:             uuid.New(),
		OrganizationID: orgID,
		Direction:      DirectionOutbound,
		RecipientPhone: validatedPhone,
		SenderPhone:    "+15559876543",
		WAMessageID:    fmt.Sprintf("wamid.%s", uuid.New().String()[:16]),
		TemplateName:   req.TemplateName,
		MessageBody:    messageBody,
		MediaURL:       req.MediaURL,
		ReferenceType:  req.ReferenceType,
		ReferenceID:    refID,
		Status:         StatusDelivered,
		CreatedAt:      time.Now(),
		UpdatedAt:      time.Now(),
	}

	h.messages[msg.ID.String()] = msg

	response.JSON(w, http.StatusCreated, msg)
}

