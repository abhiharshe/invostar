package whatsapp

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
)

var (
	ErrInvalidPhone    = errors.New("invalid E.164 phone number format")
	ErrTemplateNotFound = errors.New("template not found")
	ErrMissingParams   = errors.New("missing template parameters")
)

var phoneRegex = regexp.MustCompile(`^\+[1-9]\d{7,14}$`)

// MessageDirection indicates inbound vs outbound.
type MessageDirection string

const (
	DirectionOutbound MessageDirection = "outbound"
	DirectionInbound  MessageDirection = "inbound"
)

// MessageStatus tracks delivery lifecycle.
type MessageStatus string

const (
	StatusQueued    MessageStatus = "queued"
	StatusSent      MessageStatus = "sent"
	StatusDelivered MessageStatus = "delivered"
	StatusRead      MessageStatus = "read"
	StatusFailed    MessageStatus = "failed"
)

// TemplateDefinition represents a Meta-approved HSM message template.
type TemplateDefinition struct {
	Name        string   `json:"name"`
	Category    string   `json:"category"` // UTILITY, MARKETING, AUTHENTICATION
	Language    string   `json:"language"`
	BodyPattern string   `json:"body_pattern"`
	ParamCount  int      `json:"param_count"`
	HasButtons  bool     `json:"has_buttons"`
	Buttons     []string `json:"buttons,omitempty"`
}

// WhatsAppMessage represents a sent or received message.
type WhatsAppMessage struct {
	ID             uuid.UUID        `json:"id"`
	OrganizationID uuid.UUID        `json:"organization_id"`
	BranchID       *uuid.UUID       `json:"branch_id,omitempty"`
	Direction      MessageDirection `json:"direction"`
	RecipientPhone string           `json:"recipient_phone"`
	SenderPhone    string           `json:"sender_phone"`
	WAMessageID    string           `json:"wa_message_id"`
	TemplateName   string           `json:"template_name,omitempty"`
	MessageBody    string           `json:"message_body"`
	MediaURL       string           `json:"media_url,omitempty"`
	ReferenceType  string           `json:"reference_type,omitempty"` // pos_order, invoice, support_ticket
	ReferenceID    *uuid.UUID       `json:"reference_id,omitempty"`
	Status         MessageStatus    `json:"status"`
	ErrorMessage   string           `json:"error_message,omitempty"`
	CreatedAt      time.Time        `json:"created_at"`
	UpdatedAt      time.Time        `json:"updated_at"`
}

// WebhookVerification represents Meta webhook handshake query params.
type WebhookVerification struct {
	Mode        string `json:"hub.mode"`
	Challenge   string `json:"hub.challenge"`
	VerifyToken string `json:"hub.verify_token"`
}

// Service provides logic for formatting WhatsApp messages and handling webhooks.
type Service struct {
	verifyToken string
	templates   map[string]TemplateDefinition
}

// NewService constructs a WhatsApp service with pre-approved HSM templates.
func NewService(verifyToken string) *Service {
	if verifyToken == "" {
		verifyToken = "invostar_wa_verify_secret_2026"
	}

	templates := map[string]TemplateDefinition{
		"pos_digital_receipt": {
			Name:        "pos_digital_receipt",
			Category:    "UTILITY",
			Language:    "en_US",
			BodyPattern: "Hello {{1}}, thank you for shopping at {{2}}! Your receipt #{{3}} for {{4}} is ready. Items: {{5}}.",
			ParamCount:  5,
			HasButtons:  true,
			Buttons:     []string{"Download PDF", "Contact Support"},
		},
		"b2b_invoice_dispatch": {
			Name:        "b2b_invoice_dispatch",
			Category:    "UTILITY",
			Language:    "en_US",
			BodyPattern: "Dear {{1}}, Tax Invoice #{{2}} from {{3}} has been issued for {{4}}. Due date: {{5}}.",
			ParamCount:  5,
			HasButtons:  true,
			Buttons:     []string{"Pay Online", "View Invoice"},
		},
		"order_delivery_update": {
			Name:        "order_delivery_update",
			Category:    "UTILITY",
			Language:    "en_US",
			BodyPattern: "Hi {{1}}, your order #{{2}} is out for delivery with driver {{3}}. Tracking: {{4}}.",
			ParamCount:  4,
			HasButtons:  false,
		},
		"payment_reminder": {
			Name:        "payment_reminder",
			Category:    "UTILITY",
			Language:    "en_US",
			BodyPattern: "Friendly reminder from {{1}}: Invoice #{{2}} for {{3}} is due on {{4}}. Click below to settle.",
			ParamCount:  4,
			HasButtons:  true,
			Buttons:     []string{"Settle Payment"},
		},
	}

	return &Service{
		verifyToken: verifyToken,
		templates:   templates,
	}
}

// ValidateE164 validates phone numbers in standard international E.164 format (+1234567890).
func (s *Service) ValidateE164(phone string) (string, error) {
	trimmed := strings.TrimSpace(phone)
	if !strings.HasPrefix(trimmed, "+") {
		trimmed = "+" + trimmed
	}
	if !phoneRegex.MatchString(trimmed) {
		return "", fmt.Errorf("%w: %s (must be +[country_code][number])", ErrInvalidPhone, phone)
	}
	return trimmed, nil
}

// VerifyWebhook validates the Meta webhook challenge token.
func (s *Service) VerifyWebhook(mode, token, challenge string) (string, bool) {
	if mode == "subscribe" && token == s.verifyToken {
		return challenge, true
	}
	return "", false
}

// FormatTemplate interpolates variables into the HSM template pattern.
func (s *Service) FormatTemplate(templateName string, params []string) (string, error) {
	tpl, exists := s.templates[templateName]
	if !exists {
		return "", fmt.Errorf("%w: %s", ErrTemplateNotFound, templateName)
	}

	if len(params) < tpl.ParamCount {
		return "", fmt.Errorf("%w: template %s requires %d params, provided %d", ErrMissingParams, templateName, tpl.ParamCount, len(params))
	}

	res := tpl.BodyPattern
	for i, param := range params {
		placeholder := fmt.Sprintf("{{%d}}", i+1)
		res = strings.ReplaceAll(res, placeholder, param)
	}

	return res, nil
}

// GetTemplates returns all registered HSM templates.
func (s *Service) GetTemplates() []TemplateDefinition {
	res := make([]TemplateDefinition, 0, len(s.templates))
	for _, t := range s.templates {
		res = append(res, t)
	}
	return res
}

