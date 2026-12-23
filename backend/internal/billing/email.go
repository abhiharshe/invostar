package billing

import (
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/invostar/invostar/pkg/mailer"
	"github.com/invostar/invostar/pkg/response"
	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"
)

// EmailInvoiceRequest configures an outgoing B2B invoice email queued via the outbox.
type EmailInvoiceRequest struct {
	To      string `json:"to,omitempty"`
	Message string `json:"message,omitempty"`
}

// EmailInvoice queues a formatted invoice summary email in email_outbox.
func (h *Handler) EmailInvoice(w http.ResponseWriter, r *http.Request) {
	if h.db == nil {
		response.Error(w, http.StatusNotImplemented, "NOT_AVAILABLE", "Email delivery requires a database")
		return
	}
	invID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_ID", "Invalid invoice ID")
		return
	}
	var req EmailInvoiceRequest
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&req)
	}

	orgID := getOrganizationID(r)
	ctx := r.Context()

	var (
		invNumber    string
		customerName string
		customerMail string
		currencyCode string
		status       string
		dueDate      time.Time
		totalAmount  decimal.Decimal
		balanceDue   decimal.Decimal
	)
	err = h.db.QueryRow(ctx, `
		SELECT i.invoice_number, COALESCE(c.name, 'Customer'), COALESCE(c.email, ''),
		       COALESCE(i.currency_code, 'USD'), i.status, i.due_date, i.total_amount, i.balance_due
		FROM invoices i
		LEFT JOIN customers c ON c.id = i.customer_id AND c.organization_id = i.organization_id
		WHERE i.id = $1 AND i.organization_id = $2
	`, invID, orgID).Scan(
		&invNumber, &customerName, &customerMail,
		&currencyCode, &status, &dueDate, &totalAmount, &balanceDue,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "Invoice not found")
		return
	}
	if err != nil {
		slog.Error("loading invoice for email", "error", err, "invoice_id", invID)
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to load invoice")
		return
	}

	// Only the address on the customer's record, so this cannot be used to mail anyone else.
	to := strings.TrimSpace(customerMail)
	if to == "" {
		response.Error(w, http.StatusUnprocessableEntity, "RECIPIENT_REQUIRED", "Add an email address to the customer first")
		return
	}
	if asked := strings.TrimSpace(req.To); asked != "" && !strings.EqualFold(asked, to) {
		response.Error(w, http.StatusUnprocessableEntity, "RECIPIENT_NOT_ALLOWED", "Invoices are sent only to the email address on the customer's record")
		return
	}

	subject := fmt.Sprintf("Invoice %s (%s %s)", invNumber, currencyCode, totalAmount.StringFixed(2))
	customNote := strings.TrimSpace(req.Message)

	var textBuf strings.Builder
	fmt.Fprintf(&textBuf, "Hello %s,\n\n", customerName)
	if customNote != "" {
		fmt.Fprintf(&textBuf, "%s\n\n", customNote)
	}
	fmt.Fprintf(&textBuf, "Invoice: %s\nStatus: %s\nDue Date: %s\nTotal: %s %s\nBalance Due: %s %s\n\nThank you for your business.\n",
		invNumber, status, dueDate.Format("2006-01-02"), currencyCode, totalAmount.StringFixed(2), currencyCode, balanceDue.StringFixed(2))

	htmlBody := fmt.Sprintf(
		"<p>Hello %s,</p>%s<p><strong>Invoice:</strong> %s<br/><strong>Status:</strong> %s<br/><strong>Due Date:</strong> %s<br/><strong>Total:</strong> %s %s<br/><strong>Balance Due:</strong> %s %s</p><p>Thank you for your business.</p>",
		html.EscapeString(customerName),
		func() string {
			if customNote == "" {
				return ""
			}
			return "<p>" + html.EscapeString(customNote) + "</p>"
		}(),
		html.EscapeString(invNumber),
		html.EscapeString(status),
		dueDate.Format("2006-01-02"),
		html.EscapeString(currencyCode),
		totalAmount.StringFixed(2),
		html.EscapeString(currencyCode),
		balanceDue.StringFixed(2),
	)

	if err := mailer.Enqueue(ctx, h.db, orgID, "invoice_email", mailer.Message{
		To:      []string{to},
		Subject: subject,
		Text:    textBuf.String(),
		HTML:    htmlBody,
	}); err != nil {
		slog.Error("enqueuing invoice email", "error", err, "invoice_id", invID)
		response.Error(w, http.StatusInternalServerError, "MAIL_ERROR", "Failed to queue invoice email")
		return
	}

	response.JSON(w, http.StatusAccepted, map[string]any{
		"queued":         true,
		"invoice_number": invNumber,
		"to":             to,
	})
}
