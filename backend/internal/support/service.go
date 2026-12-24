package support

import (
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
)

var (
	ErrInvalidStatusTransition = errors.New("invalid support ticket status transition")
	ErrTicketNotFound          = errors.New("support ticket not found")
	ErrChannelNotFound         = errors.New("chat channel not found")
	ErrEmptyMessage            = errors.New("message cannot be empty")
)

// TicketStatus represents the support ticket lifecycle state.
type TicketStatus string

const (
	StatusNew             TicketStatus = "new"
	StatusAssigned        TicketStatus = "assigned"
	StatusInProgress      TicketStatus = "in_progress"
	StatusPendingCustomer TicketStatus = "pending_customer"
	StatusPendingInternal TicketStatus = "pending_internal"
	StatusResolved        TicketStatus = "resolved"
	StatusClosed          TicketStatus = "closed"
)

// TicketPriority represents the urgency and SLA window.
type TicketPriority string

const (
	PriorityUrgent TicketPriority = "urgent" // 30 min SLA
	PriorityHigh   TicketPriority = "high"   // 2 hour SLA
	PriorityMedium TicketPriority = "medium" // 8 hour SLA
	PriorityLow    TicketPriority = "low"    // 24 hour SLA
)

// ChannelType represents chat room scope.
type ChannelType string

const (
	ChannelBranch      ChannelType = "branch"
	ChannelDepartment  ChannelType = "department"
	ChannelDirect      ChannelType = "direct"
	ChannelTransaction ChannelType = "transaction"
)

// SupportTicket represents an operational escalation or customer inquiry.
type SupportTicket struct {
	ID             uuid.UUID      `json:"id"`
	OrganizationID uuid.UUID      `json:"organization_id"`
	BranchID       *uuid.UUID     `json:"branch_id,omitempty"`
	TicketNumber   string         `json:"ticket_number"`
	Title          string         `json:"title"`
	Description    string         `json:"description"`
	Category       string         `json:"category"` // pos_hardware, inventory, billing, customer
	Source         string         `json:"source"`   // internal_staff, whatsapp, email
	Priority       TicketPriority `json:"priority"`
	Status         TicketStatus   `json:"status"`
	ReporterName   string         `json:"reporter_name"`
	CustomerPhone  string         `json:"customer_phone,omitempty"`
	AssignedTo     string         `json:"assigned_to,omitempty"` // assignee display name
	AssignedUserID *uuid.UUID     `json:"assigned_user_id,omitempty"`
	CustomerID     *uuid.UUID     `json:"customer_id,omitempty"`
	SLADueAt       time.Time      `json:"sla_due_at"`
	ResolvedAt     *time.Time     `json:"resolved_at,omitempty"`
	CreatedAt      time.Time      `json:"created_at"`
	UpdatedAt      time.Time      `json:"updated_at"`
	CommentsCount  int            `json:"comments_count"`
}

// TicketComment represents a public reply or internal staff note.
type TicketComment struct {
	ID             uuid.UUID `json:"id"`
	TicketID       uuid.UUID `json:"ticket_id"`
	AuthorName     string    `json:"author_name"`
	CommentText    string    `json:"comment_text"`
	IsInternalNote bool      `json:"is_internal_note"` // Hidden from customer portal/email
	CreatedAt      time.Time `json:"created_at"`
}

type ChatAttachment struct {
	Name      string `json:"name"`
	URL       string `json:"url"`
	MimeType  string `json:"mime_type,omitempty"`
	SizeBytes int64  `json:"size_bytes,omitempty"`
}

// ChatChannel represents a store room, department room, or transaction thread.
type ChatChannel struct {
	ID            uuid.UUID   `json:"id"`
	BranchID      *uuid.UUID  `json:"branch_id,omitempty"`
	Name          string      `json:"name"`
	ChannelType   ChannelType `json:"channel_type"`
	ReferenceType string      `json:"reference_type,omitempty"` // invoice, stock_transfer, pos_order
	ReferenceID   *uuid.UUID  `json:"reference_id,omitempty"`
	IsPrivate     bool        `json:"is_private"`
	UnreadCount   int         `json:"unread_count"`
	CreatedAt     time.Time   `json:"created_at"`
}

// ChatMessage represents a real-time message inside a channel.
type ChatMessage struct {
	ID          uuid.UUID        `json:"id"`
	ChannelID   uuid.UUID        `json:"channel_id"`
	SenderID    uuid.UUID        `json:"sender_id,omitempty"`
	SenderName  string           `json:"sender_name"`
	SenderRole  string           `json:"sender_role"`
	MessageText string           `json:"message_text"`
	Attachment  string           `json:"attachment,omitempty"`
	Attachments []ChatAttachment `json:"attachments"`
	CreatedAt   time.Time        `json:"created_at"`
}

// Service provides ticketing state machine logic and chat workflows.
type Service struct{}

// NewService constructs a support and collaboration service.
func NewService() *Service {
	return &Service{}
}

// CalculateSLADueDate computes the SLA target deadline based on priority.
func (s *Service) CalculateSLADueDate(from time.Time, priority TicketPriority) time.Time {
	switch priority {
	case PriorityUrgent:
		return from.Add(30 * time.Minute)
	case PriorityHigh:
		return from.Add(2 * time.Hour)
	case PriorityMedium:
		return from.Add(8 * time.Hour)
	case PriorityLow:
		return from.Add(24 * time.Hour)
	default:
		return from.Add(8 * time.Hour)
	}
}

// ValidateStatusTransition verifies valid state transitions in the ticketing state machine.
func (s *Service) ValidateStatusTransition(current, next TicketStatus) error {
	if current == next {
		return nil
	}

	validTransitions := map[TicketStatus][]TicketStatus{
		StatusNew:             {StatusAssigned, StatusInProgress, StatusClosed},
		StatusAssigned:        {StatusInProgress, StatusPendingCustomer, StatusPendingInternal, StatusResolved, StatusClosed},
		StatusInProgress:      {StatusPendingCustomer, StatusPendingInternal, StatusResolved, StatusClosed},
		StatusPendingCustomer: {StatusInProgress, StatusResolved, StatusClosed},
		StatusPendingInternal: {StatusInProgress, StatusResolved, StatusClosed},
		StatusResolved:        {StatusClosed, StatusInProgress}, // Reopen or finalize close
		StatusClosed:          {StatusInProgress},               // Reopen
	}

	allowed, exists := validTransitions[current]
	if !exists {
		return fmt.Errorf("%w: unknown state %s", ErrInvalidStatusTransition, current)
	}

	for _, a := range allowed {
		if a == next {
			return nil
		}
	}

	return fmt.Errorf("%w: cannot transition from %s to %s", ErrInvalidStatusTransition, current, next)
}

// IsSLAOverdue checks if ticket resolution has breached the SLA timestamp.
func (s *Service) IsSLAOverdue(ticket SupportTicket, checkTime time.Time) bool {
	if ticket.Status == StatusResolved || ticket.Status == StatusClosed {
		return false
	}
	return checkTime.After(ticket.SLADueAt)
}
