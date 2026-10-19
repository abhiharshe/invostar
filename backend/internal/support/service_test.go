package support

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestSLACalculation(t *testing.T) {
	svc := NewService()
	start := time.Date(2026, 10, 18, 12, 0, 0, 0, time.UTC)

	// Urgent: 30 minutes
	urgentDue := svc.CalculateSLADueDate(start, PriorityUrgent)
	if !urgentDue.Equal(start.Add(30 * time.Minute)) {
		t.Fatalf("expected urgent SLA to be 30 mins, got %s", urgentDue)
	}

	// High: 2 hours
	highDue := svc.CalculateSLADueDate(start, PriorityHigh)
	if !highDue.Equal(start.Add(2 * time.Hour)) {
		t.Fatalf("expected high SLA to be 2 hours, got %s", highDue)
	}

	// Medium: 8 hours
	medDue := svc.CalculateSLADueDate(start, PriorityMedium)
	if !medDue.Equal(start.Add(8 * time.Hour)) {
		t.Fatalf("expected medium SLA to be 8 hours, got %s", medDue)
	}

	// Low: 24 hours
	lowDue := svc.CalculateSLADueDate(start, PriorityLow)
	if !lowDue.Equal(start.Add(24 * time.Hour)) {
		t.Fatalf("expected low SLA to be 24 hours, got %s", lowDue)
	}
}

func TestStatusTransitions(t *testing.T) {
	svc := NewService()

	// Valid transitions
	if err := svc.ValidateStatusTransition(StatusNew, StatusAssigned); err != nil {
		t.Fatalf("expected new -> assigned to be valid, got: %v", err)
	}
	if err := svc.ValidateStatusTransition(StatusAssigned, StatusInProgress); err != nil {
		t.Fatalf("expected assigned -> in_progress to be valid, got: %v", err)
	}
	if err := svc.ValidateStatusTransition(StatusInProgress, StatusResolved); err != nil {
		t.Fatalf("expected in_progress -> resolved to be valid, got: %v", err)
	}
	if err := svc.ValidateStatusTransition(StatusResolved, StatusClosed); err != nil {
		t.Fatalf("expected resolved -> closed to be valid, got: %v", err)
	}

	// Invalid transitions
	if err := svc.ValidateStatusTransition(StatusNew, StatusResolved); err == nil {
		t.Fatalf("expected new -> resolved to be forbidden")
	}
	if err := svc.ValidateStatusTransition(StatusClosed, StatusNew); err == nil {
		t.Fatalf("expected closed -> new to be forbidden")
	}
}

func TestSLAOverdueCheck(t *testing.T) {
	svc := NewService()
	now := time.Now()

	ticket := SupportTicket{
		ID:       uuid.New(),
		Status:   StatusInProgress,
		SLADueAt: now.Add(-10 * time.Minute), // Due 10 minutes ago
	}

	if !svc.IsSLAOverdue(ticket, now) {
		t.Fatalf("expected ticket to be marked as overdue")
	}

	// Resolved tickets are never marked overdue
	ticket.Status = StatusResolved
	if svc.IsSLAOverdue(ticket, now) {
		t.Fatalf("resolved ticket should not be marked overdue")
	}
}

