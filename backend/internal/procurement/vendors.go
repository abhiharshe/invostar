package procurement

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/invostar/invostar/pkg/response"
	"github.com/jackc/pgx/v5"
)

// VendorRequest is the create/update payload for a vendor (supplier).
type VendorRequest struct {
	Name             string `json:"name"`
	ContactPerson    string `json:"contact_person"`
	Phone            string `json:"phone"`
	Email            string `json:"email"`
	TaxID            string `json:"tax_id"`
	PaymentTermsDays *int   `json:"payment_terms_days"`
	Address          string `json:"address"`
	IsActive         *bool  `json:"is_active"`
}

const vendorSelectCols = `id, organization_id, name, COALESCE(contact_person, ''), COALESCE(phone, ''),
	COALESCE(email, ''), COALESCE(tax_id, ''), payment_terms_days, COALESCE(address->>'text', ''), is_active`

func scanVendor(row pgx.Row) (Vendor, error) {
	var v Vendor
	err := row.Scan(&v.ID, &v.OrganizationID, &v.Name, &v.ContactPerson, &v.Phone, &v.Email,
		&v.TaxID, &v.PaymentTermsDays, &v.Address, &v.IsActive)
	return v, err
}

// validate trims fields and returns a client-safe message when the payload is invalid.
func (req *VendorRequest) validate() string {
	req.Name = strings.TrimSpace(req.Name)
	req.ContactPerson = strings.TrimSpace(req.ContactPerson)
	req.Phone = strings.TrimSpace(req.Phone)
	req.Email = strings.TrimSpace(req.Email)
	req.TaxID = strings.TrimSpace(req.TaxID)
	req.Address = strings.TrimSpace(req.Address)
	switch {
	case req.Name == "":
		return "Vendor name is required"
	case len(req.Name) > 255 || len(req.ContactPerson) > 255 || len(req.Email) > 255:
		return "Name, contact person and email must be 255 characters or fewer"
	case len(req.Phone) > 50 || len(req.TaxID) > 50:
		return "Phone and tax ID must be 50 characters or fewer"
	case req.Email != "" && (!strings.Contains(req.Email, "@") || strings.ContainsAny(req.Email, " ")):
		return "Email address is not valid"
	case req.PaymentTermsDays != nil && (*req.PaymentTermsDays < 0 || *req.PaymentTermsDays > 365):
		return "Payment terms must be between 0 and 365 days"
	}
	return ""
}

func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// addressJSON stores the free-text address as {"text": "..."} (column is JSONB).
func addressJSON(s string) any {
	if s == "" {
		return nil
	}
	b, _ := json.Marshal(map[string]string{"text": s})
	return string(b)
}

// CreateVendor registers a new supplier for the caller's organization.
func (h *Handler) CreateVendor(w http.ResponseWriter, r *http.Request) {
	var req VendorRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_JSON", "Malformed request body")
		return
	}
	if msg := req.validate(); msg != "" {
		response.Error(w, http.StatusBadRequest, "VALIDATION_ERROR", msg)
		return
	}
	if h.db == nil {
		response.Error(w, http.StatusServiceUnavailable, "DB_UNAVAILABLE", "Vendor management requires a database")
		return
	}
	terms := 30
	if req.PaymentTermsDays != nil {
		terms = *req.PaymentTermsDays
	}
	orgID := getOrganizationID(r)

	row := h.db.QueryRow(r.Context(), `
		INSERT INTO vendors (organization_id, name, contact_person, phone, email, tax_id, payment_terms_days, address)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8::jsonb)
		RETURNING `+vendorSelectCols,
		orgID, req.Name, nullIfEmpty(req.ContactPerson), nullIfEmpty(req.Phone), nullIfEmpty(req.Email),
		nullIfEmpty(req.TaxID), terms, addressJSON(req.Address))
	v, err := scanVendor(row)
	if err != nil {
		slog.Error("creating vendor", "error", err)
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to create vendor")
		return
	}
	response.JSON(w, http.StatusCreated, v)
}

// UpdateVendor edits a supplier belonging to the caller's organization.
func (h *Handler) UpdateVendor(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_ID", "Invalid vendor ID format")
		return
	}
	var req VendorRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_JSON", "Malformed request body")
		return
	}
	if msg := req.validate(); msg != "" {
		response.Error(w, http.StatusBadRequest, "VALIDATION_ERROR", msg)
		return
	}
	if h.db == nil {
		response.Error(w, http.StatusServiceUnavailable, "DB_UNAVAILABLE", "Vendor management requires a database")
		return
	}
	orgID := getOrganizationID(r)

	// PaymentTermsDays / IsActive are optional: NULL keeps the stored value.
	row := h.db.QueryRow(r.Context(), `
		UPDATE vendors SET
			name = $3, contact_person = $4, phone = $5, email = $6, tax_id = $7,
			payment_terms_days = COALESCE($8, payment_terms_days),
			address = $9::jsonb,
			is_active = COALESCE($10, is_active),
			updated_at = NOW()
		WHERE id = $1 AND organization_id = $2
		RETURNING `+vendorSelectCols,
		id, orgID, req.Name, nullIfEmpty(req.ContactPerson), nullIfEmpty(req.Phone), nullIfEmpty(req.Email),
		nullIfEmpty(req.TaxID), req.PaymentTermsDays, addressJSON(req.Address), req.IsActive)
	v, err := scanVendor(row)
	if errors.Is(err, pgx.ErrNoRows) {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "Vendor not found")
		return
	}
	if err != nil {
		slog.Error("updating vendor", "error", err)
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to update vendor")
		return
	}
	response.JSON(w, http.StatusOK, v)
}

// DeactivateVendor soft-deletes a supplier (history on POs and bills must remain intact).
func (h *Handler) DeactivateVendor(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_ID", "Invalid vendor ID format")
		return
	}
	if h.db == nil {
		response.Error(w, http.StatusServiceUnavailable, "DB_UNAVAILABLE", "Vendor management requires a database")
		return
	}
	row := h.db.QueryRow(r.Context(), `
		UPDATE vendors SET is_active = FALSE, updated_at = NOW()
		WHERE id = $1 AND organization_id = $2
		RETURNING `+vendorSelectCols, id, getOrganizationID(r))
	v, err := scanVendor(row)
	if errors.Is(err, pgx.ErrNoRows) {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "Vendor not found")
		return
	}
	if err != nil {
		slog.Error("deactivating vendor", "error", err)
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to deactivate vendor")
		return
	}
	response.JSON(w, http.StatusOK, v)
}
