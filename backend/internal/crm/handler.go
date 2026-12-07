package crm

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/invostar/invostar/pkg/authctx"
	"github.com/invostar/invostar/pkg/rbac"
	"github.com/invostar/invostar/pkg/response"
)

type Handler struct {
	db             *pgxpool.Pool
	authMiddleware func(http.Handler) http.Handler
}

func NewHandler(db *pgxpool.Pool, authMiddleware func(http.Handler) http.Handler) *Handler {
	return &Handler{
		db:             db,
		authMiddleware: authMiddleware,
	}
}

func (h *Handler) Routes() chi.Router {
	r := chi.NewRouter()

	if h.authMiddleware != nil {
		r.Use(h.authMiddleware)
	}
	r.Use(authctx.RequireOrganization)

	need := rbac.RequirePermission

	// Metrics
	r.With(need(rbac.CrmCustomerView)).Get("/metrics", h.GetCRMMetrics)

	// Customer Management
	r.With(need(rbac.CrmCustomerView)).Get("/customers", h.ListCustomers)
	r.With(need(rbac.CrmCustomerManage)).Post("/customers", h.CreateCustomer)
	r.With(need(rbac.CrmCustomerView)).Get("/customers/{id}", h.GetCustomer)
	r.With(need(rbac.CrmCustomerManage)).Put("/customers/{id}", h.UpdateCustomer)
	r.With(need(rbac.CrmCustomerManage)).Delete("/customers/{id}", h.DeleteCustomer)

	// Quotations & Estimates
	r.With(need(rbac.InvoicingQuoteView)).Get("/quotations", h.ListQuotations)
	r.With(need(rbac.InvoicingQuoteCreate)).Post("/quotations", h.CreateQuotation)
	r.With(need(rbac.InvoicingQuoteView)).Get("/quotations/{id}", h.GetQuotation)
	r.With(need(rbac.InvoicingQuoteUpdate)).Put("/quotations/{id}", h.UpdateQuotation)
	r.With(need(rbac.InvoicingQuoteUpdate)).Patch("/quotations/{id}/status", h.UpdateQuotationStatus)
	r.With(need(rbac.InvoicingProformaManage)).Post("/quotations/{id}/convert-proforma", h.ConvertQuotationToProforma)
	r.With(need(rbac.InvoicingInvoiceCreate)).Post("/quotations/{id}/convert-invoice", h.ConvertQuotationToInvoice)

	// Proforma Invoices
	r.With(need(rbac.InvoicingInvoiceView)).Get("/proforma", h.ListProformas)
	r.With(need(rbac.InvoicingProformaManage)).Post("/proforma", h.CreateProforma)
	r.With(need(rbac.InvoicingInvoiceView)).Get("/proforma/{id}", h.GetProforma)
	r.With(need(rbac.InvoicingProformaManage)).Post("/proforma/{id}/advance-payment", h.RecordAdvancePayment)
	r.With(need(rbac.InvoicingProformaManage)).Post("/proforma/{id}/finalize", h.FinalizeProforma)

	return r
}

// -----------------------------------------------------------------------------
// DTOs & Models
// -----------------------------------------------------------------------------

type Customer struct {
	ID                 uuid.UUID              `json:"id"`
	OrganizationID     uuid.UUID              `json:"organization_id"`
	CustomerType       string                 `json:"customer_type"` // 'individual', 'business'
	Name               string                 `json:"name"`
	Phone              *string                `json:"phone,omitempty"`
	Email              *string                `json:"email,omitempty"`
	TaxID              *string                `json:"tax_id,omitempty"`
	CreditLimit        float64                `json:"credit_limit"`
	CurrentBalance     float64                `json:"current_balance"`
	CreditUsagePercent float64                `json:"credit_usage_percent"`
	PaymentTermsDays   int                    `json:"payment_terms_days"`
	BillingAddress     map[string]interface{} `json:"billing_address,omitempty"`
	ShippingAddress    map[string]interface{} `json:"shipping_address,omitempty"`
	IsTaxExempt        bool                   `json:"is_tax_exempt"`
	IsActive           bool                   `json:"is_active"`
	CreatedAt          time.Time              `json:"created_at"`
	UpdatedAt          time.Time              `json:"updated_at"`
}

type CreateCustomerRequest struct {
	CustomerType     string                 `json:"customer_type"`
	Name             string                 `json:"name"`
	Phone            *string                `json:"phone,omitempty"`
	Email            *string                `json:"email,omitempty"`
	TaxID            *string                `json:"tax_id,omitempty"`
	CreditLimit      float64                `json:"credit_limit"`
	PaymentTermsDays int                    `json:"payment_terms_days"`
	BillingAddress   map[string]interface{} `json:"billing_address,omitempty"`
	ShippingAddress  map[string]interface{} `json:"shipping_address,omitempty"`
	IsTaxExempt      bool                   `json:"is_tax_exempt"`
}

type UpdateCustomerRequest struct {
	CustomerType     string                 `json:"customer_type"`
	Name             string                 `json:"name"`
	Phone            *string                `json:"phone,omitempty"`
	Email            *string                `json:"email,omitempty"`
	TaxID            *string                `json:"tax_id,omitempty"`
	CreditLimit      float64                `json:"credit_limit"`
	PaymentTermsDays int                    `json:"payment_terms_days"`
	BillingAddress   map[string]interface{} `json:"billing_address,omitempty"`
	ShippingAddress  map[string]interface{} `json:"shipping_address,omitempty"`
	IsTaxExempt      bool                   `json:"is_tax_exempt"`
	IsActive         bool                   `json:"is_active"`
}

type Quotation struct {
	ID              uuid.UUID       `json:"id"`
	OrganizationID  uuid.UUID       `json:"organization_id"`
	BranchID        uuid.UUID       `json:"branch_id"`
	BranchName      string          `json:"branch_name,omitempty"`
	QuotationNumber string          `json:"quotation_number"`
	CustomerID      uuid.UUID       `json:"customer_id"`
	CustomerName    string          `json:"customer_name,omitempty"`
	CustomerEmail   *string         `json:"customer_email,omitempty"`
	CustomerPhone   *string         `json:"customer_phone,omitempty"`
	ValidUntil      string          `json:"valid_until"`
	SubtotalAmount  float64         `json:"subtotal_amount"`
	DiscountAmount  float64         `json:"discount_amount"`
	TaxAmount       float64         `json:"tax_amount"`
	TotalAmount     float64         `json:"total_amount"`
	Status          string          `json:"status"` // 'draft', 'sent', 'accepted', 'rejected', 'converted'
	Notes           *string         `json:"notes,omitempty"`
	Items           []QuotationItem `json:"items,omitempty"`
	CreatedAt       time.Time       `json:"created_at"`
}

type QuotationItem struct {
	ID                  uuid.UUID `json:"id"`
	QuotationID         uuid.UUID `json:"quotation_id"`
	VariantID           uuid.UUID `json:"variant_id"`
	SKU                 string    `json:"sku,omitempty"`
	VariantName         string    `json:"variant_name,omitempty"`
	UOMID               uuid.UUID `json:"uom_id"`
	UOMCode             string    `json:"uom_code,omitempty"`
	UOMConversionFactor float64   `json:"uom_conversion_factor"`
	Quantity            float64   `json:"quantity"`
	UnitPrice           float64   `json:"unit_price"`
	DiscountAmount      float64   `json:"discount_amount"`
	TaxAmount           float64   `json:"tax_amount"`
	LineTotal           float64   `json:"line_total"`
}

type CreateQuotationRequest struct {
	BranchID       uuid.UUID                    `json:"branch_id"`
	CustomerID     uuid.UUID                    `json:"customer_id"`
	ValidUntil     string                       `json:"valid_until"` // YYYY-MM-DD
	Notes          *string                      `json:"notes,omitempty"`
	DiscountAmount float64                      `json:"discount_amount"`
	TaxAmount      float64                      `json:"tax_amount"`
	Items          []CreateQuotationItemRequest `json:"items"`
}

type CreateQuotationItemRequest struct {
	VariantID           uuid.UUID `json:"variant_id"`
	UOMID               uuid.UUID `json:"uom_id"`
	UOMConversionFactor float64   `json:"uom_conversion_factor"`
	Quantity            float64   `json:"quantity"`
	UnitPrice           float64   `json:"unit_price"`
	DiscountAmount      float64   `json:"discount_amount"`
	TaxAmount           float64   `json:"tax_amount"`
}

type ProformaInvoice struct {
	ID                uuid.UUID `json:"id"`
	OrganizationID    uuid.UUID `json:"organization_id"`
	BranchID          uuid.UUID `json:"branch_id"`
	BranchName        string    `json:"branch_name,omitempty"`
	ProformaNumber    string    `json:"proforma_number"`
	QuotationID       *uuid.UUID `json:"quotation_id,omitempty"`
	QuotationNumber   *string   `json:"quotation_number,omitempty"`
	CustomerID        uuid.UUID `json:"customer_id"`
	CustomerName      string    `json:"customer_name,omitempty"`
	SubtotalAmount    float64   `json:"subtotal_amount"`
	TaxAmount         float64   `json:"tax_amount"`
	TotalAmount       float64   `json:"total_amount"`
	AdvancePaidAmount float64   `json:"advance_paid_amount"`
	BalanceDue        float64   `json:"balance_due"`
	Status            string    `json:"status"` // 'issued', 'partially_paid', 'fully_paid', 'finalized'
	CreatedAt         time.Time `json:"created_at"`
}

type CRMMetrics struct {
	TotalCustomers          int     `json:"total_customers"`
	BusinessCustomers       int     `json:"business_customers"`
	IndividualCustomers     int     `json:"individual_customers"`
	TotalCreditLimit        float64 `json:"total_credit_limit"`
	TotalOutstandingBalance float64 `json:"total_outstanding_balance"`
	CreditWarningCount      int     `json:"credit_warning_count"`
	ActiveQuotationsCount   int     `json:"active_quotations_count"`
	TotalQuotedAmount       float64 `json:"total_quoted_amount"`
}

// -----------------------------------------------------------------------------
// CRM Metrics Handlers
// -----------------------------------------------------------------------------

func (h *Handler) GetCRMMetrics(w http.ResponseWriter, r *http.Request) {
	orgID, ok := h.getOrgID(w, r)
	if !ok {
		return
	}

	metrics := CRMMetrics{}

	if h.db == nil {
		response.JSON(w, http.StatusOK, metrics)
		return
	}

	// Query Customer metrics
	err := h.db.QueryRow(r.Context(), `
		SELECT 
			COUNT(*),
			COALESCE(COUNT(*) FILTER (WHERE customer_type = 'business'), 0),
			COALESCE(COUNT(*) FILTER (WHERE customer_type = 'individual'), 0),
			COALESCE(SUM(credit_limit), 0.0),
			COALESCE(SUM(current_balance), 0.0),
			COALESCE(COUNT(*) FILTER (WHERE credit_limit > 0 AND (current_balance / credit_limit) >= 0.8), 0)
		FROM customers
		WHERE organization_id = $1 AND is_active = TRUE
	`, orgID).Scan(
		&metrics.TotalCustomers,
		&metrics.BusinessCustomers,
		&metrics.IndividualCustomers,
		&metrics.TotalCreditLimit,
		&metrics.TotalOutstandingBalance,
		&metrics.CreditWarningCount,
	)
	if err != nil && err != pgx.ErrNoRows {
		slog.Error("Failed to fetch CRM customer metrics", "error", err)
	}

	// Query Quotation metrics
	err = h.db.QueryRow(r.Context(), `
		SELECT 
			COALESCE(COUNT(*), 0),
			COALESCE(SUM(total_amount), 0.0)
		FROM quotations
		WHERE organization_id = $1 AND status IN ('draft', 'sent', 'accepted')
	`, orgID).Scan(
		&metrics.ActiveQuotationsCount,
		&metrics.TotalQuotedAmount,
	)
	if err != nil && err != pgx.ErrNoRows {
		slog.Error("Failed to fetch CRM quotation metrics", "error", err)
	}

	response.JSON(w, http.StatusOK, metrics)
}

// -----------------------------------------------------------------------------
// Customer Management Handlers
// -----------------------------------------------------------------------------

func (h *Handler) ListCustomers(w http.ResponseWriter, r *http.Request) {
	orgID, ok := h.getOrgID(w, r)
	if !ok {
		return
	}

	if h.db == nil {
		response.JSON(w, http.StatusOK, []Customer{})
		return
	}

	search := strings.TrimSpace(r.URL.Query().Get("search"))
	custType := strings.TrimSpace(r.URL.Query().Get("type"))

	query := `
		SELECT id, organization_id, customer_type, name, phone, email, tax_id,
		       credit_limit, current_balance, payment_terms_days,
		       COALESCE(billing_address, '{}'::jsonb), COALESCE(shipping_address, '{}'::jsonb),
		       is_tax_exempt, is_active, created_at, updated_at
		FROM customers
		WHERE organization_id = $1
	`
	args := []interface{}{orgID}
	argIdx := 2

	if search != "" {
		query += fmt.Sprintf(" AND (name ILIKE $%d OR phone ILIKE $%d OR email ILIKE $%d OR tax_id ILIKE $%d)", argIdx, argIdx, argIdx, argIdx)
		args = append(args, "%"+search+"%")
		argIdx++
	}

	if custType != "" && custType != "all" {
		query += fmt.Sprintf(" AND customer_type = $%d", argIdx)
		args = append(args, custType)
		argIdx++
	}

	query += " ORDER BY created_at DESC"

	rows, err := h.db.Query(r.Context(), query, args...)
	if err != nil {
		slog.Error("Failed to list customers", "error", err)
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to retrieve customers")
		return
	}
	defer rows.Close()

	list := make([]Customer, 0)
	for rows.Next() {
		var c Customer
		var billAddrBytes, shipAddrBytes []byte
		err := rows.Scan(
			&c.ID, &c.OrganizationID, &c.CustomerType, &c.Name, &c.Phone, &c.Email, &c.TaxID,
			&c.CreditLimit, &c.CurrentBalance, &c.PaymentTermsDays,
			&billAddrBytes, &shipAddrBytes,
			&c.IsTaxExempt, &c.IsActive, &c.CreatedAt, &c.UpdatedAt,
		)
		if err != nil {
			slog.Error("Failed to scan customer row", "error", err)
			continue
		}
		if len(billAddrBytes) > 0 {
			_ = json.Unmarshal(billAddrBytes, &c.BillingAddress)
		}
		if len(shipAddrBytes) > 0 {
			_ = json.Unmarshal(shipAddrBytes, &c.ShippingAddress)
		}
		if c.CreditLimit > 0 {
			c.CreditUsagePercent = (c.CurrentBalance / c.CreditLimit) * 100
		}
		list = append(list, c)
	}

	response.JSON(w, http.StatusOK, list)
}

func (h *Handler) CreateCustomer(w http.ResponseWriter, r *http.Request) {
	orgID, ok := h.getOrgID(w, r)
	if !ok {
		return
	}

	var req CreateCustomerRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_BODY", "Malformed request payload")
		return
	}

	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		response.Error(w, http.StatusBadRequest, "VALIDATION_ERROR", "Customer name is required")
		return
	}

	if req.CustomerType == "" {
		req.CustomerType = "individual"
	}

	billAddrJSON, _ := json.Marshal(req.BillingAddress)
	shipAddrJSON, _ := json.Marshal(req.ShippingAddress)

	var c Customer
	var billAddrBytes, shipAddrBytes []byte

	err := h.db.QueryRow(r.Context(), `
		INSERT INTO customers (
			organization_id, customer_type, name, phone, email, tax_id,
			credit_limit, current_balance, payment_terms_days,
			billing_address, shipping_address, is_tax_exempt, is_active
		) VALUES ($1, $2, $3, $4, $5, $6, $7, 0.00, $8, $9, $10, $11, TRUE)
		RETURNING id, organization_id, customer_type, name, phone, email, tax_id,
		          credit_limit, current_balance, payment_terms_days,
		          billing_address, shipping_address, is_tax_exempt, is_active, created_at, updated_at
	`, orgID, req.CustomerType, req.Name, req.Phone, req.Email, req.TaxID,
		req.CreditLimit, req.PaymentTermsDays, billAddrJSON, shipAddrJSON, req.IsTaxExempt,
	).Scan(
		&c.ID, &c.OrganizationID, &c.CustomerType, &c.Name, &c.Phone, &c.Email, &c.TaxID,
		&c.CreditLimit, &c.CurrentBalance, &c.PaymentTermsDays,
		&billAddrBytes, &shipAddrBytes,
		&c.IsTaxExempt, &c.IsActive, &c.CreatedAt, &c.UpdatedAt,
	)

	if err != nil {
		slog.Error("Failed to create customer", "error", err)
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to create customer")
		return
	}

	if len(billAddrBytes) > 0 {
		_ = json.Unmarshal(billAddrBytes, &c.BillingAddress)
	}
	if len(shipAddrBytes) > 0 {
		_ = json.Unmarshal(shipAddrBytes, &c.ShippingAddress)
	}

	response.JSON(w, http.StatusCreated, c)
}

func (h *Handler) GetCustomer(w http.ResponseWriter, r *http.Request) {
	orgID, ok := h.getOrgID(w, r)
	if !ok {
		return
	}

	customerIDStr := chi.URLParam(r, "id")
	custID, err := uuid.Parse(customerIDStr)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_ID", "Invalid customer ID format")
		return
	}

	var c Customer
	var billAddrBytes, shipAddrBytes []byte

	err = h.db.QueryRow(r.Context(), `
		SELECT id, organization_id, customer_type, name, phone, email, tax_id,
		       credit_limit, current_balance, payment_terms_days,
		       COALESCE(billing_address, '{}'::jsonb), COALESCE(shipping_address, '{}'::jsonb),
		       is_tax_exempt, is_active, created_at, updated_at
		FROM customers
		WHERE organization_id = $1 AND id = $2
	`, orgID, custID).Scan(
		&c.ID, &c.OrganizationID, &c.CustomerType, &c.Name, &c.Phone, &c.Email, &c.TaxID,
		&c.CreditLimit, &c.CurrentBalance, &c.PaymentTermsDays,
		&billAddrBytes, &shipAddrBytes,
		&c.IsTaxExempt, &c.IsActive, &c.CreatedAt, &c.UpdatedAt,
	)

	if err == pgx.ErrNoRows {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "Customer not found")
		return
	} else if err != nil {
		slog.Error("Failed to get customer", "error", err)
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to get customer")
		return
	}

	if len(billAddrBytes) > 0 {
		_ = json.Unmarshal(billAddrBytes, &c.BillingAddress)
	}
	if len(shipAddrBytes) > 0 {
		_ = json.Unmarshal(shipAddrBytes, &c.ShippingAddress)
	}
	if c.CreditLimit > 0 {
		c.CreditUsagePercent = (c.CurrentBalance / c.CreditLimit) * 100
	}

	response.JSON(w, http.StatusOK, c)
}

func (h *Handler) UpdateCustomer(w http.ResponseWriter, r *http.Request) {
	orgID, ok := h.getOrgID(w, r)
	if !ok {
		return
	}

	customerIDStr := chi.URLParam(r, "id")
	custID, err := uuid.Parse(customerIDStr)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_ID", "Invalid customer ID format")
		return
	}

	var req UpdateCustomerRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_BODY", "Malformed request payload")
		return
	}

	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		response.Error(w, http.StatusBadRequest, "VALIDATION_ERROR", "Customer name is required")
		return
	}

	billAddrJSON, _ := json.Marshal(req.BillingAddress)
	shipAddrJSON, _ := json.Marshal(req.ShippingAddress)

	var c Customer
	var billAddrBytes, shipAddrBytes []byte

	err = h.db.QueryRow(r.Context(), `
		UPDATE customers
		SET customer_type = $3,
		    name = $4,
		    phone = $5,
		    email = $6,
		    tax_id = $7,
		    credit_limit = $8,
		    payment_terms_days = $9,
		    billing_address = $10,
		    shipping_address = $11,
		    is_tax_exempt = $12,
		    is_active = $13,
		    updated_at = NOW()
		WHERE organization_id = $1 AND id = $2
		RETURNING id, organization_id, customer_type, name, phone, email, tax_id,
		          credit_limit, current_balance, payment_terms_days,
		          billing_address, shipping_address, is_tax_exempt, is_active, created_at, updated_at
	`, orgID, custID, req.CustomerType, req.Name, req.Phone, req.Email, req.TaxID,
		req.CreditLimit, req.PaymentTermsDays, billAddrJSON, shipAddrJSON, req.IsTaxExempt, req.IsActive,
	).Scan(
		&c.ID, &c.OrganizationID, &c.CustomerType, &c.Name, &c.Phone, &c.Email, &c.TaxID,
		&c.CreditLimit, &c.CurrentBalance, &c.PaymentTermsDays,
		&billAddrBytes, &shipAddrBytes,
		&c.IsTaxExempt, &c.IsActive, &c.CreatedAt, &c.UpdatedAt,
	)

	if err == pgx.ErrNoRows {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "Customer not found")
		return
	} else if err != nil {
		slog.Error("Failed to update customer", "error", err)
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to update customer")
		return
	}

	if len(billAddrBytes) > 0 {
		_ = json.Unmarshal(billAddrBytes, &c.BillingAddress)
	}
	if len(shipAddrBytes) > 0 {
		_ = json.Unmarshal(shipAddrBytes, &c.ShippingAddress)
	}
	if c.CreditLimit > 0 {
		c.CreditUsagePercent = (c.CurrentBalance / c.CreditLimit) * 100
	}

	response.JSON(w, http.StatusOK, c)
}

func (h *Handler) DeleteCustomer(w http.ResponseWriter, r *http.Request) {
	orgID, ok := h.getOrgID(w, r)
	if !ok {
		return
	}

	customerIDStr := chi.URLParam(r, "id")
	custID, err := uuid.Parse(customerIDStr)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_ID", "Invalid customer ID format")
		return
	}

	res, err := h.db.Exec(r.Context(), `
		UPDATE customers SET is_active = FALSE, updated_at = NOW()
		WHERE organization_id = $1 AND id = $2
	`, orgID, custID)

	if err != nil {
		slog.Error("Failed to deactivate customer", "error", err)
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to delete customer")
		return
	}

	if res.RowsAffected() == 0 {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "Customer not found")
		return
	}

	response.JSON(w, http.StatusOK, map[string]string{"message": "Customer deactivated successfully"})
}

// -----------------------------------------------------------------------------
// Quotations & Estimates Handlers
// -----------------------------------------------------------------------------

func (h *Handler) ListQuotations(w http.ResponseWriter, r *http.Request) {
	orgID, ok := h.getOrgID(w, r)
	if !ok {
		return
	}

	if h.db == nil {
		response.JSON(w, http.StatusOK, []Quotation{})
		return
	}

	statusFilter := strings.TrimSpace(r.URL.Query().Get("status"))
	search := strings.TrimSpace(r.URL.Query().Get("search"))

	query := `
		SELECT q.id, q.organization_id, q.branch_id, b.name, q.quotation_number,
		       q.customer_id, c.name, c.email, c.phone, q.valid_until::text,
		       q.subtotal_amount, q.discount_amount, q.tax_amount, q.total_amount,
		       q.status, q.notes, q.created_at
		FROM quotations q
		JOIN customers c ON q.customer_id = c.id
		JOIN branches b ON q.branch_id = b.id
		WHERE q.organization_id = $1
	`
	args := []interface{}{orgID}
	argIdx := 2

	if statusFilter != "" && statusFilter != "all" {
		query += fmt.Sprintf(" AND q.status = $%d", argIdx)
		args = append(args, statusFilter)
		argIdx++
	}

	if search != "" {
		query += fmt.Sprintf(" AND (q.quotation_number ILIKE $%d OR c.name ILIKE $%d)", argIdx, argIdx)
		args = append(args, "%"+search+"%")
		argIdx++
	}

	query += " ORDER BY q.created_at DESC"

	rows, err := h.db.Query(r.Context(), query, args...)
	if err != nil {
		slog.Error("Failed to query quotations", "error", err)
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to retrieve quotations")
		return
	}
	defer rows.Close()

	list := make([]Quotation, 0)
	for rows.Next() {
		var q Quotation
		err := rows.Scan(
			&q.ID, &q.OrganizationID, &q.BranchID, &q.BranchName, &q.QuotationNumber,
			&q.CustomerID, &q.CustomerName, &q.CustomerEmail, &q.CustomerPhone, &q.ValidUntil,
			&q.SubtotalAmount, &q.DiscountAmount, &q.TaxAmount, &q.TotalAmount,
			&q.Status, &q.Notes, &q.CreatedAt,
		)
		if err != nil {
			slog.Error("Failed to scan quotation row", "error", err)
			continue
		}
		list = append(list, q)
	}

	response.JSON(w, http.StatusOK, list)
}

func (h *Handler) CreateQuotation(w http.ResponseWriter, r *http.Request) {
	orgID, ok := h.getOrgID(w, r)
	if !ok {
		return
	}

	var req CreateQuotationRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_BODY", "Malformed request payload")
		return
	}

	if req.CustomerID == uuid.Nil {
		response.Error(w, http.StatusBadRequest, "VALIDATION_ERROR", "Customer is required")
		return
	}
	if req.BranchID == uuid.Nil {
		response.Error(w, http.StatusBadRequest, "VALIDATION_ERROR", "Branch is required")
		return
	}
	if req.ValidUntil == "" {
		req.ValidUntil = time.Now().AddDate(0, 1, 0).Format("2006-01-02")
	}

	// Calculate totals from line items
	var subtotal float64
	for _, it := range req.Items {
		lineTotal := (it.Quantity * it.UnitPrice) - it.DiscountAmount + it.TaxAmount
		subtotal += (it.Quantity * it.UnitPrice)
		_ = lineTotal
	}
	grandTotal := subtotal - req.DiscountAmount + req.TaxAmount

	tx, err := h.db.Begin(r.Context())
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to begin transaction")
		return
	}
	defer tx.Rollback(r.Context())

	// Generate Quotation Number QT-YYYYMMDD-XXXX
	quotationNumber := fmt.Sprintf("QT-%s-%s", time.Now().Format("20060102"), strings.ToUpper(uuid.New().String()[:6]))

	var q Quotation
	err = tx.QueryRow(r.Context(), `
		INSERT INTO quotations (
			organization_id, branch_id, quotation_number, customer_id, valid_until,
			subtotal_amount, discount_amount, tax_amount, total_amount, status, notes
		) VALUES ($1, $2, $3, $4, $5::date, $6, $7, $8, $9, 'draft', $10)
		RETURNING id, organization_id, branch_id, quotation_number, customer_id, valid_until::text,
		          subtotal_amount, discount_amount, tax_amount, total_amount, status, notes, created_at
	`, orgID, req.BranchID, quotationNumber, req.CustomerID, req.ValidUntil,
		subtotal, req.DiscountAmount, req.TaxAmount, grandTotal, req.Notes,
	).Scan(
		&q.ID, &q.OrganizationID, &q.BranchID, &q.QuotationNumber, &q.CustomerID, &q.ValidUntil,
		&q.SubtotalAmount, &q.DiscountAmount, &q.TaxAmount, &q.TotalAmount, &q.Status, &q.Notes, &q.CreatedAt,
	)

	if err != nil {
		slog.Error("Failed to insert quotation header", "error", err)
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to create quotation")
		return
	}

	// Insert items
	q.Items = make([]QuotationItem, 0, len(req.Items))
	for _, it := range req.Items {
		lineTotal := (it.Quantity * it.UnitPrice) - it.DiscountAmount + it.TaxAmount
		convFactor := it.UOMConversionFactor
		if convFactor <= 0 {
			convFactor = 1.0
		}

		var qi QuotationItem
		err = tx.QueryRow(r.Context(), `
			INSERT INTO quotation_items (
				quotation_id, variant_id, uom_id, uom_conversion_factor,
				quantity, unit_price, discount_amount, tax_amount, line_total
			) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
			RETURNING id, quotation_id, variant_id, uom_id, uom_conversion_factor,
			          quantity, unit_price, discount_amount, tax_amount, line_total
		`, q.ID, it.VariantID, it.UOMID, convFactor,
			it.Quantity, it.UnitPrice, it.DiscountAmount, it.TaxAmount, lineTotal,
		).Scan(
			&qi.ID, &qi.QuotationID, &qi.VariantID, &qi.UOMID, &qi.UOMConversionFactor,
			&qi.Quantity, &qi.UnitPrice, &qi.DiscountAmount, &qi.TaxAmount, &qi.LineTotal,
		)
		if err != nil {
			slog.Error("Failed to insert quotation line item", "error", err)
			continue
		}
		q.Items = append(q.Items, qi)
	}

	if err := tx.Commit(r.Context()); err != nil {
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to commit quotation")
		return
	}

	response.JSON(w, http.StatusCreated, q)
}

func (h *Handler) GetQuotation(w http.ResponseWriter, r *http.Request) {
	orgID, ok := h.getOrgID(w, r)
	if !ok {
		return
	}

	quotationIDStr := chi.URLParam(r, "id")
	qid, err := uuid.Parse(quotationIDStr)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_ID", "Invalid quotation ID")
		return
	}

	var q Quotation
	err = h.db.QueryRow(r.Context(), `
		SELECT q.id, q.organization_id, q.branch_id, b.name, q.quotation_number,
		       q.customer_id, c.name, c.email, c.phone, q.valid_until::text,
		       q.subtotal_amount, q.discount_amount, q.tax_amount, q.total_amount,
		       q.status, q.notes, q.created_at
		FROM quotations q
		JOIN customers c ON q.customer_id = c.id
		JOIN branches b ON q.branch_id = b.id
		WHERE q.organization_id = $1 AND q.id = $2
	`, orgID, qid).Scan(
		&q.ID, &q.OrganizationID, &q.BranchID, &q.BranchName, &q.QuotationNumber,
		&q.CustomerID, &q.CustomerName, &q.CustomerEmail, &q.CustomerPhone, &q.ValidUntil,
		&q.SubtotalAmount, &q.DiscountAmount, &q.TaxAmount, &q.TotalAmount,
		&q.Status, &q.Notes, &q.CreatedAt,
	)

	if err == pgx.ErrNoRows {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "Quotation not found")
		return
	} else if err != nil {
		slog.Error("Failed to get quotation", "error", err)
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to load quotation")
		return
	}

	// Fetch items
	rows, err := h.db.Query(r.Context(), `
		SELECT qi.id, qi.quotation_id, qi.variant_id, pv.sku, pv.variant_name,
		       qi.uom_id, u.code, qi.uom_conversion_factor,
		       qi.quantity, qi.unit_price, qi.discount_amount, qi.tax_amount, qi.line_total
		FROM quotation_items qi
		JOIN product_variants pv ON qi.variant_id = pv.id
		JOIN uoms u ON qi.uom_id = u.id
		WHERE qi.quotation_id = $1
		ORDER BY qi.created_at ASC
	`, q.ID)
	if err == nil {
		defer rows.Close()
		q.Items = make([]QuotationItem, 0)
		for rows.Next() {
			var qi QuotationItem
			if err := rows.Scan(
				&qi.ID, &qi.QuotationID, &qi.VariantID, &qi.SKU, &qi.VariantName,
				&qi.UOMID, &qi.UOMCode, &qi.UOMConversionFactor,
				&qi.Quantity, &qi.UnitPrice, &qi.DiscountAmount, &qi.TaxAmount, &qi.LineTotal,
			); err == nil {
				q.Items = append(q.Items, qi)
			}
		}
	}

	response.JSON(w, http.StatusOK, q)
}

func (h *Handler) UpdateQuotation(w http.ResponseWriter, r *http.Request) {
	orgID, ok := h.getOrgID(w, r)
	if !ok {
		return
	}

	quotationIDStr := chi.URLParam(r, "id")
	qid, err := uuid.Parse(quotationIDStr)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_ID", "Invalid quotation ID")
		return
	}

	var req CreateQuotationRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_BODY", "Malformed request payload")
		return
	}

	var subtotal float64
	for _, it := range req.Items {
		subtotal += (it.Quantity * it.UnitPrice)
	}
	grandTotal := subtotal - req.DiscountAmount + req.TaxAmount

	tx, err := h.db.Begin(r.Context())
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to start transaction")
		return
	}
	defer tx.Rollback(r.Context())

	res, err := tx.Exec(r.Context(), `
		UPDATE quotations
		SET valid_until = $3::date,
		    subtotal_amount = $4,
		    discount_amount = $5,
		    tax_amount = $6,
		    total_amount = $7,
		    notes = $8
		WHERE organization_id = $1 AND id = $2 AND status = 'draft'
	`, orgID, qid, req.ValidUntil, subtotal, req.DiscountAmount, req.TaxAmount, grandTotal, req.Notes)

	if err != nil {
		slog.Error("Failed to update quotation header", "error", err)
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to update quotation")
		return
	}
	if res.RowsAffected() == 0 {
		response.Error(w, http.StatusBadRequest, "NOT_EDITABLE", "Quotation is either not found or not in draft status")
		return
	}

	// Delete and recreate line items
	_, _ = tx.Exec(r.Context(), "DELETE FROM quotation_items WHERE quotation_id = $1", qid)
	for _, it := range req.Items {
		lineTotal := (it.Quantity * it.UnitPrice) - it.DiscountAmount + it.TaxAmount
		convFactor := it.UOMConversionFactor
		if convFactor <= 0 {
			convFactor = 1.0
		}
		_, _ = tx.Exec(r.Context(), `
			INSERT INTO quotation_items (
				quotation_id, variant_id, uom_id, uom_conversion_factor,
				quantity, unit_price, discount_amount, tax_amount, line_total
			) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		`, qid, it.VariantID, it.UOMID, convFactor,
			it.Quantity, it.UnitPrice, it.DiscountAmount, it.TaxAmount, lineTotal)
	}

	if err := tx.Commit(r.Context()); err != nil {
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to commit update")
		return
	}

	response.JSON(w, http.StatusOK, map[string]string{"message": "Quotation updated successfully"})
}

func (h *Handler) UpdateQuotationStatus(w http.ResponseWriter, r *http.Request) {
	orgID, ok := h.getOrgID(w, r)
	if !ok {
		return
	}

	quotationIDStr := chi.URLParam(r, "id")
	qid, err := uuid.Parse(quotationIDStr)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_ID", "Invalid quotation ID")
		return
	}

	var req struct {
		Status string `json:"status"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_BODY", "Malformed payload")
		return
	}

	validStatuses := map[string]bool{"draft": true, "sent": true, "accepted": true, "rejected": true, "converted": true}
	if !validStatuses[req.Status] {
		response.Error(w, http.StatusBadRequest, "INVALID_STATUS", "Invalid quotation status")
		return
	}

	res, err := h.db.Exec(r.Context(), `
		UPDATE quotations SET status = $3
		WHERE organization_id = $1 AND id = $2
	`, orgID, qid, req.Status)

	if err != nil {
		slog.Error("Failed to update quotation status", "error", err)
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to update quotation status")
		return
	}
	if res.RowsAffected() == 0 {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "Quotation not found")
		return
	}

	response.JSON(w, http.StatusOK, map[string]string{"message": "Status updated successfully", "status": req.Status})
}

func (h *Handler) ConvertQuotationToProforma(w http.ResponseWriter, r *http.Request) {
	orgID, ok := h.getOrgID(w, r)
	if !ok {
		return
	}

	quotationIDStr := chi.URLParam(r, "id")
	qid, err := uuid.Parse(quotationIDStr)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_ID", "Invalid quotation ID")
		return
	}

	tx, err := h.db.Begin(r.Context())
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to begin transaction")
		return
	}
	defer tx.Rollback(r.Context())

	var branchID, custID uuid.UUID
	var subtotal, tax, total float64
	var status string

	err = tx.QueryRow(r.Context(), `
		SELECT branch_id, customer_id, subtotal_amount, tax_amount, total_amount, status
		FROM quotations
		WHERE organization_id = $1 AND id = $2
	`, orgID, qid).Scan(&branchID, &custID, &subtotal, &tax, &total, &status)

	if err == pgx.ErrNoRows {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "Quotation not found")
		return
	} else if err != nil {
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to read quotation")
		return
	}

	proformaNumber := fmt.Sprintf("PI-%s-%s", time.Now().Format("20060102"), strings.ToUpper(uuid.New().String()[:6]))

	var pi ProformaInvoice
	err = tx.QueryRow(r.Context(), `
		INSERT INTO proforma_invoices (
			organization_id, branch_id, proforma_number, quotation_id, customer_id,
			subtotal_amount, tax_amount, total_amount, advance_paid_amount, status
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, 0.00, 'issued')
		RETURNING id, organization_id, branch_id, proforma_number, quotation_id, customer_id,
		          subtotal_amount, tax_amount, total_amount, advance_paid_amount, status, created_at
	`, orgID, branchID, proformaNumber, qid, custID, subtotal, tax, total).Scan(
		&pi.ID, &pi.OrganizationID, &pi.BranchID, &pi.ProformaNumber, &pi.QuotationID, &pi.CustomerID,
		&pi.SubtotalAmount, &pi.TaxAmount, &pi.TotalAmount, &pi.AdvancePaidAmount, &pi.Status, &pi.CreatedAt,
	)

	if err != nil {
		slog.Error("Failed to create proforma invoice", "error", err)
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to create proforma invoice")
		return
	}

	// Update quotation status to converted
	_, _ = tx.Exec(r.Context(), "UPDATE quotations SET status = 'converted' WHERE id = $1", qid)

	if err := tx.Commit(r.Context()); err != nil {
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to commit conversion")
		return
	}

	pi.BalanceDue = pi.TotalAmount - pi.AdvancePaidAmount
	response.JSON(w, http.StatusCreated, pi)
}

func (h *Handler) ConvertQuotationToInvoice(w http.ResponseWriter, r *http.Request) {
	orgID, ok := h.getOrgID(w, r)
	if !ok {
		return
	}

	quotationIDStr := chi.URLParam(r, "id")
	qid, err := uuid.Parse(quotationIDStr)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_ID", "Invalid quotation ID")
		return
	}

	// Fetch default warehouse for branch
	tx, err := h.db.Begin(r.Context())
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to begin transaction")
		return
	}
	defer tx.Rollback(r.Context())

	var branchID, custID uuid.UUID
	var subtotal, discount, tax, total float64
	var termsDays int

	err = tx.QueryRow(r.Context(), `
		SELECT q.branch_id, q.customer_id, q.subtotal_amount, q.discount_amount, q.tax_amount, q.total_amount, c.payment_terms_days
		FROM quotations q
		JOIN customers c ON q.customer_id = c.id
		WHERE q.organization_id = $1 AND q.id = $2
	`, orgID, qid).Scan(&branchID, &custID, &subtotal, &discount, &tax, &total, &termsDays)

	if err == pgx.ErrNoRows {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "Quotation not found")
		return
	} else if err != nil {
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to read quotation")
		return
	}

	// Get primary warehouse
	var warehouseID uuid.UUID
	err = tx.QueryRow(r.Context(), `
		SELECT id FROM warehouses WHERE organization_id = $1 AND branch_id = $2 LIMIT 1
	`, orgID, branchID).Scan(&warehouseID)
	if err != nil {
		// Fallback to any warehouse in organization
		_ = tx.QueryRow(r.Context(), `SELECT id FROM warehouses WHERE organization_id = $1 LIMIT 1`, orgID).Scan(&warehouseID)
	}

	invoiceNumber := fmt.Sprintf("INV-%s-%s", time.Now().Format("20060102"), strings.ToUpper(uuid.New().String()[:6]))
	dueDate := time.Now().AddDate(0, 0, termsDays)

	var invoiceID uuid.UUID
	err = tx.QueryRow(r.Context(), `
		INSERT INTO invoices (
			organization_id, branch_id, warehouse_id, invoice_number, customer_id,
			payment_terms_days, due_date, subtotal_amount, discount_amount, tax_amount,
			total_amount, paid_amount, balance_due, status
		) VALUES ($1, $2, $3, $4, $5, $6, $7::date, $8, $9, $10, $11, 0.00, $11, 'issued')
		RETURNING id
	`, orgID, branchID, warehouseID, invoiceNumber, custID,
		termsDays, dueDate.Format("2006-01-02"), subtotal, discount, tax, total,
	).Scan(&invoiceID)

	if err != nil {
		slog.Error("Failed to insert invoice", "error", err)
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to create invoice from quotation")
		return
	}

	// Copy items from quotation_items to invoice_items
	_, err = tx.Exec(r.Context(), `
		INSERT INTO invoice_items (
			invoice_id, variant_id, uom_id, uom_conversion_factor,
			quantity, base_quantity, unit_price, discount_amount, tax_amount, line_total
		)
		SELECT $1, variant_id, uom_id, uom_conversion_factor,
		       quantity, (quantity * uom_conversion_factor), unit_price, discount_amount, tax_amount, line_total
		FROM quotation_items
		WHERE quotation_id = $2
	`, invoiceID, qid)

	if err != nil {
		slog.Error("Failed to copy quotation items to invoice items", "error", err)
	}

	// Update quotation status
	_, _ = tx.Exec(r.Context(), "UPDATE quotations SET status = 'converted' WHERE id = $1", qid)

	// Update customer balance
	_, _ = tx.Exec(r.Context(), "UPDATE customers SET current_balance = current_balance + $2 WHERE id = $1", custID, total)

	if err := tx.Commit(r.Context()); err != nil {
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to commit invoice conversion")
		return
	}

	response.JSON(w, http.StatusCreated, map[string]interface{}{
		"invoice_id":     invoiceID,
		"invoice_number": invoiceNumber,
		"total_amount":   total,
		"balance_due":    total,
		"status":         "issued",
	})
}

// -----------------------------------------------------------------------------
// Proforma Invoices Handlers
// -----------------------------------------------------------------------------

func (h *Handler) ListProformas(w http.ResponseWriter, r *http.Request) {
	orgID, ok := h.getOrgID(w, r)
	if !ok {
		return
	}

	if h.db == nil {
		response.JSON(w, http.StatusOK, []ProformaInvoice{})
		return
	}

	query := `
		SELECT pi.id, pi.organization_id, pi.branch_id, b.name, pi.proforma_number,
		       pi.quotation_id, q.quotation_number,
		       pi.customer_id, c.name,
		       pi.subtotal_amount, pi.tax_amount, pi.total_amount, pi.advance_paid_amount,
		       pi.status, pi.created_at
		FROM proforma_invoices pi
		JOIN customers c ON pi.customer_id = c.id
		JOIN branches b ON pi.branch_id = b.id
		LEFT JOIN quotations q ON pi.quotation_id = q.id
		WHERE pi.organization_id = $1
		ORDER BY pi.created_at DESC
	`

	rows, err := h.db.Query(r.Context(), query, orgID)
	if err != nil {
		slog.Error("Failed to query proforma invoices", "error", err)
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to retrieve proforma invoices")
		return
	}
	defer rows.Close()

	list := make([]ProformaInvoice, 0)
	for rows.Next() {
		var pi ProformaInvoice
		err := rows.Scan(
			&pi.ID, &pi.OrganizationID, &pi.BranchID, &pi.BranchName, &pi.ProformaNumber,
			&pi.QuotationID, &pi.QuotationNumber,
			&pi.CustomerID, &pi.CustomerName,
			&pi.SubtotalAmount, &pi.TaxAmount, &pi.TotalAmount, &pi.AdvancePaidAmount,
			&pi.Status, &pi.CreatedAt,
		)
		if err != nil {
			slog.Error("Failed to scan proforma invoice row", "error", err)
			continue
		}
		pi.BalanceDue = pi.TotalAmount - pi.AdvancePaidAmount
		list = append(list, pi)
	}

	response.JSON(w, http.StatusOK, list)
}

func (h *Handler) CreateProforma(w http.ResponseWriter, r *http.Request) {
	orgID, ok := h.getOrgID(w, r)
	if !ok {
		return
	}

	var req struct {
		BranchID       uuid.UUID  `json:"branch_id"`
		CustomerID     uuid.UUID  `json:"customer_id"`
		QuotationID    *uuid.UUID `json:"quotation_id,omitempty"`
		SubtotalAmount float64    `json:"subtotal_amount"`
		TaxAmount      float64    `json:"tax_amount"`
		TotalAmount    float64    `json:"total_amount"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_BODY", "Malformed payload")
		return
	}

	if req.CustomerID == uuid.Nil || req.BranchID == uuid.Nil {
		response.Error(w, http.StatusBadRequest, "VALIDATION_ERROR", "Customer and Branch are required")
		return
	}

	proformaNumber := fmt.Sprintf("PI-%s-%s", time.Now().Format("20060102"), strings.ToUpper(uuid.New().String()[:6]))

	var pi ProformaInvoice
	err := h.db.QueryRow(r.Context(), `
		INSERT INTO proforma_invoices (
			organization_id, branch_id, proforma_number, quotation_id, customer_id,
			subtotal_amount, tax_amount, total_amount, advance_paid_amount, status
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, 0.00, 'issued')
		RETURNING id, organization_id, branch_id, proforma_number, quotation_id, customer_id,
		          subtotal_amount, tax_amount, total_amount, advance_paid_amount, status, created_at
	`, orgID, req.BranchID, proformaNumber, req.QuotationID, req.CustomerID,
		req.SubtotalAmount, req.TaxAmount, req.TotalAmount,
	).Scan(
		&pi.ID, &pi.OrganizationID, &pi.BranchID, &pi.ProformaNumber, &pi.QuotationID, &pi.CustomerID,
		&pi.SubtotalAmount, &pi.TaxAmount, &pi.TotalAmount, &pi.AdvancePaidAmount, &pi.Status, &pi.CreatedAt,
	)

	if err != nil {
		slog.Error("Failed to create proforma", "error", err)
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to create proforma invoice")
		return
	}

	pi.BalanceDue = pi.TotalAmount - pi.AdvancePaidAmount
	response.JSON(w, http.StatusCreated, pi)
}

func (h *Handler) GetProforma(w http.ResponseWriter, r *http.Request) {
	orgID, ok := h.getOrgID(w, r)
	if !ok {
		return
	}

	proformaIDStr := chi.URLParam(r, "id")
	pid, err := uuid.Parse(proformaIDStr)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_ID", "Invalid proforma ID")
		return
	}

	var pi ProformaInvoice
	err = h.db.QueryRow(r.Context(), `
		SELECT pi.id, pi.organization_id, pi.branch_id, b.name, pi.proforma_number,
		       pi.quotation_id, q.quotation_number,
		       pi.customer_id, c.name,
		       pi.subtotal_amount, pi.tax_amount, pi.total_amount, pi.advance_paid_amount,
		       pi.status, pi.created_at
		FROM proforma_invoices pi
		JOIN customers c ON pi.customer_id = c.id
		JOIN branches b ON pi.branch_id = b.id
		LEFT JOIN quotations q ON pi.quotation_id = q.id
		WHERE pi.organization_id = $1 AND pi.id = $2
	`, orgID, pid).Scan(
		&pi.ID, &pi.OrganizationID, &pi.BranchID, &pi.BranchName, &pi.ProformaNumber,
		&pi.QuotationID, &pi.QuotationNumber,
		&pi.CustomerID, &pi.CustomerName,
		&pi.SubtotalAmount, &pi.TaxAmount, &pi.TotalAmount, &pi.AdvancePaidAmount,
		&pi.Status, &pi.CreatedAt,
	)

	if err == pgx.ErrNoRows {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "Proforma invoice not found")
		return
	} else if err != nil {
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to get proforma invoice")
		return
	}

	pi.BalanceDue = pi.TotalAmount - pi.AdvancePaidAmount
	response.JSON(w, http.StatusOK, pi)
}

func (h *Handler) RecordAdvancePayment(w http.ResponseWriter, r *http.Request) {
	orgID, ok := h.getOrgID(w, r)
	if !ok {
		return
	}

	proformaIDStr := chi.URLParam(r, "id")
	pid, err := uuid.Parse(proformaIDStr)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_ID", "Invalid proforma ID")
		return
	}

	var req struct {
		Amount float64 `json:"amount"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Amount <= 0 {
		response.Error(w, http.StatusBadRequest, "INVALID_AMOUNT", "Payment amount must be greater than zero")
		return
	}

	var totalAmount, currentAdvance float64
	err = h.db.QueryRow(r.Context(), `
		SELECT total_amount, advance_paid_amount
		FROM proforma_invoices
		WHERE organization_id = $1 AND id = $2
	`, orgID, pid).Scan(&totalAmount, &currentAdvance)

	if err == pgx.ErrNoRows {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "Proforma invoice not found")
		return
	} else if err != nil {
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to read proforma")
		return
	}

	newAdvance := currentAdvance + req.Amount
	status := "partially_paid"
	if newAdvance >= totalAmount {
		status = "fully_paid"
	}

	_, err = h.db.Exec(r.Context(), `
		UPDATE proforma_invoices
		SET advance_paid_amount = $3, status = $4
		WHERE organization_id = $1 AND id = $2
	`, orgID, pid, newAdvance, status)

	if err != nil {
		slog.Error("Failed to record advance payment", "error", err)
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to update proforma")
		return
	}

	response.JSON(w, http.StatusOK, map[string]interface{}{
		"proforma_id":         pid,
		"advance_paid_amount": newAdvance,
		"balance_due":         totalAmount - newAdvance,
		"status":              status,
	})
}

func (h *Handler) FinalizeProforma(w http.ResponseWriter, r *http.Request) {
	orgID, ok := h.getOrgID(w, r)
	if !ok {
		return
	}

	proformaIDStr := chi.URLParam(r, "id")
	pid, err := uuid.Parse(proformaIDStr)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_ID", "Invalid proforma ID")
		return
	}

	tx, err := h.db.Begin(r.Context())
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to start transaction")
		return
	}
	defer tx.Rollback(r.Context())

	var branchID, custID uuid.UUID
	var subtotal, tax, total, advancePaid float64
	var termsDays int

	err = tx.QueryRow(r.Context(), `
		SELECT pi.branch_id, pi.customer_id, pi.subtotal_amount, pi.tax_amount, pi.total_amount, pi.advance_paid_amount, c.payment_terms_days
		FROM proforma_invoices pi
		JOIN customers c ON pi.customer_id = c.id
		WHERE pi.organization_id = $1 AND pi.id = $2
	`, orgID, pid).Scan(&branchID, &custID, &subtotal, &tax, &total, &advancePaid, &termsDays)

	if err == pgx.ErrNoRows {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "Proforma not found")
		return
	} else if err != nil {
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to read proforma")
		return
	}

	// Primary warehouse
	var warehouseID uuid.UUID
	_ = tx.QueryRow(r.Context(), `SELECT id FROM warehouses WHERE organization_id = $1 LIMIT 1`, orgID).Scan(&warehouseID)

	invoiceNumber := fmt.Sprintf("INV-%s-%s", time.Now().Format("20060102"), strings.ToUpper(uuid.New().String()[:6]))
	dueDate := time.Now().AddDate(0, 0, termsDays)
	balanceDue := total - advancePaid
	status := "issued"
	if balanceDue <= 0 {
		status = "paid"
	} else if advancePaid > 0 {
		status = "partially_paid"
	}

	var invoiceID uuid.UUID
	err = tx.QueryRow(r.Context(), `
		INSERT INTO invoices (
			organization_id, branch_id, warehouse_id, proforma_id, invoice_number, customer_id,
			payment_terms_days, due_date, subtotal_amount, discount_amount, tax_amount,
			total_amount, paid_amount, balance_due, status
		) VALUES ($1, $2, $3, $4, $5, $6, $7::date, $8, 0.00, $9, $10, $11, $12, $13)
		RETURNING id
	`, orgID, branchID, warehouseID, pid, invoiceNumber, custID,
		termsDays, dueDate.Format("2006-01-02"), subtotal, tax, total, advancePaid, balanceDue, status,
	).Scan(&invoiceID)

	if err != nil {
		slog.Error("Failed to convert proforma to invoice", "error", err)
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to create commercial invoice")
		return
	}

	// Update proforma status to finalized
	_, _ = tx.Exec(r.Context(), "UPDATE proforma_invoices SET status = 'finalized' WHERE id = $1", pid)

	// Update customer balance for remaining amount
	if balanceDue > 0 {
		_, _ = tx.Exec(r.Context(), "UPDATE customers SET current_balance = current_balance + $2 WHERE id = $1", custID, balanceDue)
	}

	if err := tx.Commit(r.Context()); err != nil {
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to commit finalization")
		return
	}

	response.JSON(w, http.StatusOK, map[string]interface{}{
		"invoice_id":     invoiceID,
		"invoice_number": invoiceNumber,
		"total_amount":   total,
		"paid_amount":    advancePaid,
		"balance_due":    balanceDue,
		"status":         status,
	})
}

// -----------------------------------------------------------------------------
// Context Helper
// -----------------------------------------------------------------------------

func (h *Handler) getOrgID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, ok := authctx.FromContext(r.Context())
	if !ok || id.OrganizationID == uuid.Nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing authentication context")
		return uuid.Nil, false
	}
	return id.OrganizationID, true
}
