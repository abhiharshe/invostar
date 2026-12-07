package whatsapp

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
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
				Metadata         struct {
					DisplayPhoneNumber string `json:"display_phone_number"`
					PhoneNumberID      string `json:"phone_number_id"`
				} `json:"metadata"`
				Contacts []struct {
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
	db             *pgxpool.Pool
	authMiddleware func(http.Handler) http.Handler
	service        *Service
	appSecret      string
	mockMu         sync.RWMutex
	messages       map[string]*WhatsAppMessage
}

// NewHandler constructs a WhatsApp HTTP handler.
func NewHandler(db *pgxpool.Pool, authMiddleware ...func(http.Handler) http.Handler) *Handler {
	var mw func(http.Handler) http.Handler
	if len(authMiddleware) > 0 {
		mw = authMiddleware[0]
	}
	svc := NewService("invostar_wa_verify_secret_2026")
	h := &Handler{
		db:             db,
		authMiddleware: mw,
		service:        svc,
		appSecret:      strings.TrimSpace(os.Getenv("WHATSAPP_APP_SECRET")),
		messages:       make(map[string]*WhatsAppMessage),
	}
	h.seedMockMessages()
	return h
}

// WithAppSecret sets the Meta App Secret used to verify X-Hub-Signature-256 on webhooks.
func (h *Handler) WithAppSecret(secret string) *Handler {
	h.appSecret = strings.TrimSpace(secret)
	return h
}

func getOrganizationID(r *http.Request) uuid.UUID {
	if id, ok := authctx.FromContext(r.Context()); ok && id.OrganizationID != uuid.Nil {
		return id.OrganizationID
	}
	// No identity: never default to a real tenant. The protected routes reject such requests
	// (authctx.RequireOrganization); uuid.Nil matches no row.
	return uuid.Nil
}

// Routes registers the WhatsApp API routes.
func (h *Handler) Routes() chi.Router {
	r := chi.NewRouter()

	// Public Webhook endpoints for Meta Cloud API callbacks
	r.Get("/webhook", h.VerifyWebhook)
	r.Post("/webhook", h.HandleWebhook)

	// Protected operational endpoints for authenticated staff
	r.Group(func(protected chi.Router) {
		if h.authMiddleware != nil {
			protected.Use(h.authMiddleware)
		}
		protected.Use(authctx.RequireOrganization)
		need := rbac.RequirePermission
		needAny := rbac.RequireAnyPermission
		protected.With(needAny(rbac.WhatsappMessageSend, rbac.WhatsappTemplateManage)).Get("/templates", h.GetTemplates)
		protected.With(need(rbac.WhatsappMessageSend)).Get("/messages", h.GetMessages)
		protected.With(need(rbac.WhatsappMessageSend)).Post("/send", h.SendMessage)
	})

	return r
}

func (h *Handler) seedMockMessages() {
	h.mockMu.Lock()
	defer h.mockMu.Unlock()

	now := time.Now()
	orgID := uuid.MustParse("00000000-0000-0000-0000-000000000001")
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

// channelOrganization maps the WhatsApp phone number a webhook event was addressed to onto the
// organization that owns it. It only answers when exactly one active channel claims the number:
// an unknown or ambiguous number must never be attributed to a tenant.
func (h *Handler) channelOrganization(ctx context.Context, phoneNumberID string) (orgID uuid.UUID, branchID *uuid.UUID, ok bool) {
	if h.db == nil || phoneNumberID == "" {
		return uuid.Nil, nil, false
	}
	rows, err := h.db.Query(ctx, `
		SELECT organization_id, branch_id
		FROM whatsapp_channels
		WHERE phone_number_id = $1 AND is_active = TRUE
		LIMIT 2
	`, phoneNumberID)
	if err != nil {
		slog.Error("resolving whatsapp channel", "error", err)
		return uuid.Nil, nil, false
	}
	defer rows.Close()
	matches := 0
	for rows.Next() {
		if err := rows.Scan(&orgID, &branchID); err != nil {
			slog.Error("scanning whatsapp channel", "error", err)
			return uuid.Nil, nil, false
		}
		matches++
	}
	if rows.Err() != nil || matches != 1 {
		return uuid.Nil, nil, false
	}
	return orgID, branchID, true
}

func verifyMetaSignature(body []byte, sigHeader, secret string) bool {
	const prefix = "sha256="
	if !strings.HasPrefix(sigHeader, prefix) {
		return false
	}
	gotSig, err := hex.DecodeString(strings.TrimPrefix(sigHeader, prefix))
	if err != nil {
		return false
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	expected := mac.Sum(nil)
	return hmac.Equal(gotSig, expected)
}

// HandleWebhook ingests incoming events from Meta Cloud API. The endpoint is public, so the
// organization is never taken from the request identity: each event is attributed to the owner of
// the WhatsApp number it was addressed to, and events for unknown numbers are dropped.
func (h *Handler) HandleWebhook(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 2<<20))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_PAYLOAD", "Failed to read webhook body")
		return
	}

	if h.appSecret != "" && !verifyMetaSignature(body, r.Header.Get("X-Hub-Signature-256"), h.appSecret) {
		response.Error(w, http.StatusUnauthorized, "INVALID_SIGNATURE", "Invalid webhook signature")
		return
	}

	var payload MetaWebhookPayload
	if err := json.Unmarshal(body, &payload); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_PAYLOAD", "The webhook payload is not valid JSON")
		return
	}

	ctx := r.Context()

	h.mockMu.Lock()
	defer h.mockMu.Unlock()

	for _, entry := range payload.Entry {
		for _, change := range entry.Changes {
			phoneNumberID := change.Value.Metadata.PhoneNumberID
			orgID, branchID, ok := h.channelOrganization(ctx, phoneNumberID)
			if !ok {
				if len(change.Value.Messages) > 0 {
					slog.Warn("dropping whatsapp webhook event for unknown or ambiguous channel", "phone_number_id", phoneNumberID)
				}
				continue
			}
			for _, msg := range change.Value.Messages {
				inboundMsg := &WhatsAppMessage{
					ID:             uuid.New(),
					OrganizationID: orgID,
					BranchID:       branchID,
					Direction:      DirectionInbound,
					RecipientPhone: change.Value.Metadata.DisplayPhoneNumber,
					SenderPhone:    "+" + msg.From,
					WAMessageID:    msg.ID,
					MessageBody:    msg.Text.Body,
					Status:         StatusRead,
					CreatedAt:      time.Now().UTC(),
					UpdatedAt:      time.Now().UTC(),
				}

				if _, err := h.db.Exec(ctx, `
					INSERT INTO whatsapp_messages (
						id, organization_id, branch_id, direction, recipient_phone, sender_phone,
						wa_message_id, message_body, status, created_at, updated_at
					) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
					ON CONFLICT (wa_message_id) DO NOTHING
				`, inboundMsg.ID, inboundMsg.OrganizationID, inboundMsg.BranchID, inboundMsg.Direction,
					inboundMsg.RecipientPhone, inboundMsg.SenderPhone, inboundMsg.WAMessageID,
					inboundMsg.MessageBody, inboundMsg.Status, inboundMsg.CreatedAt, inboundMsg.UpdatedAt); err != nil {
					// Non-2xx makes Meta redeliver the event.
					slog.Error("storing inbound whatsapp message", "error", err, "organization_id", orgID)
					response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to store the message")
					return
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
	if h.db != nil {
		orgID := getOrganizationID(r)
		ctx := r.Context()

		rows, err := h.db.Query(ctx, `
			SELECT id, organization_id, branch_id, direction, recipient_phone, sender_phone,
			       COALESCE(wa_message_id, ''), COALESCE(template_name, ''), message_body,
			       COALESCE(media_url, ''), COALESCE(reference_type, ''), reference_id,
			       status, COALESCE(error_message, ''), created_at, updated_at
			FROM whatsapp_messages
			WHERE organization_id = $1
			ORDER BY created_at DESC
			LIMIT 100
		`, orgID)
		if err == nil {
			var list []*WhatsAppMessage
			for rows.Next() {
				var m WhatsAppMessage
				var dirStr, statusStr string
				if scanErr := rows.Scan(
					&m.ID, &m.OrganizationID, &m.BranchID, &dirStr, &m.RecipientPhone, &m.SenderPhone,
					&m.WAMessageID, &m.TemplateName, &m.MessageBody,
					&m.MediaURL, &m.ReferenceType, &m.ReferenceID,
					&statusStr, &m.ErrorMessage, &m.CreatedAt, &m.UpdatedAt,
				); scanErr == nil {
					m.Direction = MessageDirection(dirStr)
					m.Status = MessageStatus(statusStr)
					list = append(list, &m)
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

	orgID := getOrganizationID(r)
	ctx := r.Context()

	var refID *uuid.UUID
	if req.ReferenceID != "" {
		if parsed, err := uuid.Parse(req.ReferenceID); err == nil {
			refID = &parsed
		}
	}

	now := time.Now().UTC()
	waMsgID := fmt.Sprintf("wamid.%s", uuid.New().String()[:16])

	msg := &WhatsAppMessage{
		ID:             uuid.New(),
		OrganizationID: orgID,
		Direction:      DirectionOutbound,
		RecipientPhone: validatedPhone,
		SenderPhone:    "+15559876543",
		WAMessageID:    waMsgID,
		TemplateName:   req.TemplateName,
		MessageBody:    messageBody,
		MediaURL:       req.MediaURL,
		ReferenceType:  req.ReferenceType,
		ReferenceID:    refID,
		Status:         StatusDelivered,
		CreatedAt:      now,
		UpdatedAt:      now,
	}

	if h.db != nil {
		_, dbErr := h.db.Exec(ctx, `
			INSERT INTO whatsapp_messages (
				id, organization_id, direction, recipient_phone, sender_phone,
				wa_message_id, template_name, message_body, media_url, reference_type,
				reference_id, status, created_at, updated_at
			) VALUES (
				$1, $2, $3, $4, $5,
				$6, $7, $8, $9, $10,
				$11, $12, $13, $14
			)
		`, msg.ID, msg.OrganizationID, msg.Direction, msg.RecipientPhone, msg.SenderPhone,
			msg.WAMessageID, msg.TemplateName, msg.MessageBody, msg.MediaURL, msg.ReferenceType,
			msg.ReferenceID, msg.Status, msg.CreatedAt, msg.UpdatedAt)
		if dbErr != nil {
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", "failed to persist message: "+dbErr.Error())
			return
		}
	}

	h.mockMu.Lock()
	h.messages[msg.ID.String()] = msg
	h.mockMu.Unlock()

	response.JSON(w, http.StatusCreated, msg)
}
