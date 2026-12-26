package reports

import (
	"encoding/json"
	"fmt"
	"html"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/invostar/invostar/pkg/mailer"
	"github.com/invostar/invostar/pkg/response"
	"github.com/shopspring/decimal"
)

// EmailReportExportRequest configures an async report export queued via email_outbox.
type EmailReportExportRequest struct {
	ReportType string `json:"report_type"` // low_stock, batch_expiry, abc
	To         string `json:"to"`
	Subject    string `json:"subject,omitempty"`
}

// EmailReportExport queues a report export email in email_outbox for async SMTP delivery.
func (h *Handler) EmailReportExport(w http.ResponseWriter, r *http.Request) {
	if h.db == nil {
		response.Error(w, http.StatusNotImplemented, "NOT_AVAILABLE", "Report email delivery requires a database")
		return
	}
	var req EmailReportExportRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_JSON", "Malformed request body")
		return
	}
	to := strings.TrimSpace(req.To)
	if to == "" {
		response.Error(w, http.StatusUnprocessableEntity, "RECIPIENT_REQUIRED", "Recipient email address is required")
		return
	}
	reportType := strings.TrimSpace(strings.ToLower(req.ReportType))
	if reportType == "" {
		reportType = "low_stock"
	}

	switch reportType {
	case "low_stock", "batch_expiry", "abc":
	default:
		response.Error(w, http.StatusBadRequest, "INVALID_REPORT_TYPE", "report_type must be low_stock, batch_expiry or abc")
		return
	}

	orgID := getOrganizationID(r)
	ctx := r.Context()

	// Report data stays in the organization: the recipient must be one of its active users.
	var isUser bool
	if err := h.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM users WHERE organization_id = $1 AND is_active = TRUE AND LOWER(email) = LOWER($2))`,
		orgID, to).Scan(&isUser); err != nil {
		reportDBError(w, "checking report recipient", err, orgID)
		return
	}
	if !isUser {
		response.Error(w, http.StatusUnprocessableEntity, "RECIPIENT_NOT_ALLOWED", "Reports can only be emailed to users of your organization")
		return
	}

	var textBuf strings.Builder
	var htmlRows strings.Builder
	fmt.Fprintf(&textBuf, "Invostar Report Export: %s\nGenerated: %s\n\n", reportType, time.Now().UTC().Format(time.RFC3339))

	switch reportType {
	case "low_stock":
		rows, err := h.db.Query(ctx, `
			SELECT pv.sku, p.name, sl.quantity_on_hand, sl.reorder_point, sl.reorder_quantity
			FROM stock_levels sl
			JOIN product_variants pv ON pv.id = sl.variant_id AND pv.organization_id = sl.organization_id
			JOIN products p ON p.id = pv.product_id AND p.organization_id = sl.organization_id
			WHERE sl.organization_id = $1 AND sl.quantity_on_hand <= sl.reorder_point
			ORDER BY pv.sku
		`, orgID)
		if err != nil {
			reportDBError(w, "querying low stock export", err, orgID)
			return
		}
		defer rows.Close()
		count := 0
		for rows.Next() {
			var sku, name string
			var onHand, rp, rq decimal.Decimal
			if err := rows.Scan(&sku, &name, &onHand, &rp, &rq); err != nil {
				continue
			}
			count++
			fmt.Fprintf(&textBuf, "- %s (%s): on hand %s / reorder point %s / reorder qty %s\n", sku, name, onHand, rp, rq)
			fmt.Fprintf(&htmlRows, "<li><strong>%s</strong> (%s): on hand %s / reorder point %s</li>", html.EscapeString(sku), html.EscapeString(name), onHand, rp)
		}
		if count == 0 {
			textBuf.WriteString("No low-stock items found.\n")
			htmlRows.WriteString("<li>No low-stock items found.</li>")
		}
	case "batch_expiry":
		rows, err := h.db.Query(ctx, `
			SELECT sb.batch_number, pv.sku, sb.expiry_date, sb.quantity_on_hand
			FROM stock_batches sb
			JOIN product_variants pv ON pv.id = sb.variant_id AND pv.organization_id = sb.organization_id
			WHERE sb.organization_id = $1 AND sb.quantity_on_hand > 0 AND sb.expiry_date IS NOT NULL
			ORDER BY sb.expiry_date ASC
		`, orgID)
		if err != nil {
			reportDBError(w, "querying batch expiry export", err, orgID)
			return
		}
		defer rows.Close()
		count := 0
		for rows.Next() {
			var batchNo, sku string
			var expiry time.Time
			var qty decimal.Decimal
			if err := rows.Scan(&batchNo, &sku, &expiry, &qty); err != nil {
				continue
			}
			count++
			fmt.Fprintf(&textBuf, "- Batch %s (%s): expires %s, qty %s\n", batchNo, sku, expiry.Format("2006-01-02"), qty)
			fmt.Fprintf(&htmlRows, "<li><strong>%s</strong> (%s): expires %s, qty %s</li>", html.EscapeString(batchNo), html.EscapeString(sku), expiry.Format("2006-01-02"), qty)
		}
		if count == 0 {
			textBuf.WriteString("No active expiring batches found.\n")
			htmlRows.WriteString("<li>No active expiring batches found.</li>")
		}
	case "abc":
		items, err := h.loadTopProducts(ctx, orgID)
		if err != nil {
			reportDBError(w, "querying ABC export", err, orgID)
			return
		}
		for _, it := range items {
			fmt.Fprintf(&textBuf, "- %s (%s): grade %s, sold %v, value %s\n", it.SKU, it.ProductName, it.ABCGrade, it.AnnualUnitsSold, it.AnnualConsumptionValue.StringFixed(2))
			fmt.Fprintf(&htmlRows, "<li><strong>%s</strong> (%s): grade %s, value %s</li>", html.EscapeString(it.SKU), html.EscapeString(it.ProductName), it.ABCGrade, it.AnnualConsumptionValue.StringFixed(2))
		}
		if len(items) == 0 {
			textBuf.WriteString("No sales to classify.\n")
			htmlRows.WriteString("<li>No sales to classify.</li>")
		}
	}

	subject := strings.TrimSpace(req.Subject)
	if subject == "" {
		subject = fmt.Sprintf("Invostar %s Report Export (%s)", reportType, time.Now().UTC().Format("2006-01-02"))
	}

	if err := mailer.Enqueue(ctx, h.db, orgID, "report_export", mailer.Message{
		To:      []string{to},
		Subject: subject,
		Text:    textBuf.String(),
		HTML:    fmt.Sprintf("<h3>Invostar Report Export: %s</h3><ul>%s</ul>", html.EscapeString(reportType), htmlRows.String()),
	}); err != nil {
		slog.Error("enqueuing report export email", "error", err, "report_type", reportType)
		response.Error(w, http.StatusInternalServerError, "MAIL_ERROR", "Failed to queue report export email")
		return
	}

	response.JSON(w, http.StatusAccepted, map[string]any{
		"queued":      true,
		"report_type": reportType,
		"to":          to,
	})
}
