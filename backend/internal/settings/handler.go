package settings

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/invostar/invostar/pkg/authctx"
	"github.com/invostar/invostar/pkg/password"
	"github.com/invostar/invostar/pkg/rbac"
	"github.com/invostar/invostar/pkg/response"
)

type Handler struct {
	db             *pgxpool.Pool
	authMiddleware func(http.Handler) http.Handler
	backupLock     sync.Mutex // one database dump at a time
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

	// Reads of the shared lookups (organization, branches, warehouses, registers, units) stay open
	// to every signed-in user of the organization: the POS, sales, inventory and procurement
	// screens fill their pickers from them. Everything that changes configuration, roles or
	// users, and the admin-only reads, is gated by the registry keys in pkg/rbac.
	need := rbac.RequirePermission
	needAny := rbac.RequireAnyPermission

	// Organization Profile
	r.Get("/organization", h.GetOrganization)
	r.With(need(rbac.SettingsGeneralManage)).Put("/organization", h.UpdateOrganization)

	// Branding and locale, read by the app shell and every print view
	r.Get("/branding", h.GetBranding)
	r.With(need(rbac.SettingsGeneralManage)).Put("/branding", h.UpdateBranding)
	r.With(need(rbac.SettingsGeneralManage)).Put("/branding/logos/{kind}", h.PutLogo)
	r.With(need(rbac.SettingsGeneralManage)).Delete("/branding/logos/{kind}", h.DeleteLogo)

	// Branches
	r.Get("/branches", h.ListBranches)
	r.With(need(rbac.SettingsBranchManage)).Post("/branches", h.CreateBranch)
	r.With(need(rbac.SettingsBranchManage)).Put("/branches/{id}", h.UpdateBranch)
	r.With(need(rbac.SettingsBranchManage)).Delete("/branches/{id}", h.DeleteBranch)

	// Warehouses
	r.Get("/warehouses", h.ListWarehouses)
	r.With(need(rbac.SettingsWarehouseManage)).Post("/warehouses", h.CreateWarehouse)
	r.With(need(rbac.SettingsWarehouseManage)).Put("/warehouses/{id}", h.UpdateWarehouse)
	r.With(need(rbac.SettingsWarehouseManage)).Delete("/warehouses/{id}", h.DeleteWarehouse)

	// Registers / POS Terminals
	r.Get("/registers", h.ListRegisters)
	r.With(need(rbac.SettingsRegisterManage)).Post("/registers", h.CreateRegister)
	r.With(need(rbac.SettingsRegisterManage)).Put("/registers/{id}", h.UpdateRegister)
	r.With(need(rbac.SettingsRegisterManage)).Delete("/registers/{id}", h.DeleteRegister)

	// Dynamic RBAC Roles & Permissions (the user form lists roles, so user managers may read them)
	r.With(needAny(rbac.RbacRoleManage, rbac.RbacUserManage)).Get("/roles", h.ListRoles)
	r.With(need(rbac.RbacRoleManage)).Post("/roles", h.CreateRole)
	r.With(need(rbac.RbacRoleManage)).Put("/roles/{id}", h.UpdateRole)
	r.With(need(rbac.RbacRoleManage)).Delete("/roles/{id}", h.DeleteRole)
	r.With(need(rbac.RbacRoleManage)).Get("/permissions", h.ListPermissions)

	// Staff / Users Management
	r.With(need(rbac.RbacUserManage)).Get("/users", h.ListUsers)
	r.With(need(rbac.RbacUserManage)).Post("/users", h.CreateUser)
	r.With(need(rbac.RbacUserManage)).Put("/users/{id}", h.UpdateUser)
	r.With(need(rbac.RbacUserManage)).Delete("/users/{id}", h.DeleteUser)

	// Units of Measure (UOM)
	r.Get("/uoms", h.ListUOMs)
	r.With(need(rbac.SettingsUomManage)).Post("/uoms", h.CreateUOM)
	r.With(need(rbac.SettingsUomManage)).Put("/uoms/{id}", h.UpdateUOM)
	r.With(need(rbac.SettingsUomManage)).Delete("/uoms/{id}", h.DeleteUOM)

	// Fiscal Years & Periods
	r.With(needAny(rbac.AccountingFiscalYearManage, rbac.AccountingPeriodLock)).Get("/fiscal-years", h.ListFiscalYears)
	r.With(need(rbac.AccountingFiscalYearManage)).Post("/fiscal-years", h.CreateFiscalYear)
	r.With(need(rbac.AccountingPeriodLock)).Patch("/fiscal-periods/{id}/lock", h.TogglePeriodLock)

	// System Preferences & 4-tier Settings
	r.With(need(rbac.SettingsGeneralManage)).Get("/system", h.GetSystemSettings)
	r.With(need(rbac.SettingsGeneralManage)).Put("/system", h.UpdateSystemSettings)

	// Database backup (every row of the database, so superadmin only; see backup.go)
	r.With(h.requireSuperadmin).Get("/database/backup", h.GetBackupStatus)
	r.With(h.requireSuperadmin).Post("/database/backup", h.DownloadBackup)

	// Security Audit Logs
	r.With(need(rbac.AuditLogView)).Get("/audit-logs", h.ListAuditLogs)

	return r
}

// -----------------------------------------------------------------------------
// 1. Organization Profile
// -----------------------------------------------------------------------------

func (h *Handler) GetOrganization(w http.ResponseWriter, r *http.Request) {
	id, ok := authctx.FromContext(r.Context())
	if !ok || id.OrganizationID == uuid.Nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing organization identity")
		return
	}

	var org struct {
		ID                   string          `json:"id"`
		Name                 string          `json:"name"`
		Code                 string          `json:"code"`
		TaxID                string          `json:"tax_id"`
		CurrencyCode         string          `json:"currency_code"`
		Timezone             string          `json:"timezone"`
		FiscalYearStartMonth int             `json:"fiscal_year_start_month"`
		Settings             json.RawMessage `json:"settings"`
		IsActive             bool            `json:"is_active"`
		CreatedAt            time.Time       `json:"created_at"`
		UpdatedAt            time.Time       `json:"updated_at"`
	}

	err := h.db.QueryRow(r.Context(), `
		SELECT id, name, code, currency_code,
		       COALESCE(settings->>'tax_id', ''),
		       COALESCE(settings->>'timezone', 'UTC'),
		       fiscal_year_start_month, settings, is_active, created_at, updated_at
		FROM organizations
		WHERE id = $1
	`, id.OrganizationID).Scan(
		&org.ID, &org.Name, &org.Code, &org.CurrencyCode,
		&org.TaxID, &org.Timezone, &org.FiscalYearStartMonth, &org.Settings, &org.IsActive,
		&org.CreatedAt, &org.UpdatedAt,
	)

	if err != nil {
		slog.Error("Failed to fetch organization", slog.String("error", err.Error()))
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "Organization not found")
		return
	}

	response.JSON(w, http.StatusOK, org)
}

func (h *Handler) UpdateOrganization(w http.ResponseWriter, r *http.Request) {
	id, ok := authctx.FromContext(r.Context())
	if !ok || id.OrganizationID == uuid.Nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing organization identity")
		return
	}

	var req struct {
		Name                 string `json:"name"`
		TaxID                string `json:"tax_id"`
		CurrencyCode         string `json:"currency_code"`
		Timezone             string `json:"timezone"`
		FiscalYearStartMonth int    `json:"fiscal_year_start_month"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_PAYLOAD", "Malformed request body")
		return
	}

	if req.FiscalYearStartMonth < 1 || req.FiscalYearStartMonth > 12 {
		req.FiscalYearStartMonth = 1
	}
	_, err := h.db.Exec(r.Context(), `
		UPDATE organizations
		SET name = COALESCE(NULLIF($1, ''), name),
		    currency_code = COALESCE(NULLIF($2, ''), currency_code),
		    fiscal_year_start_month = $3,
		    settings = COALESCE(settings, '{}'::jsonb) || jsonb_strip_nulls(jsonb_build_object('tax_id', $4::text, 'timezone', NULLIF($5::text, ''))),
		    updated_at = NOW()
		WHERE id = $6
	`, req.Name, req.CurrencyCode, req.FiscalYearStartMonth, req.TaxID, req.Timezone, id.OrganizationID)

	if err != nil {
		slog.Error("Failed to update organization", slog.String("error", err.Error()))
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to update organization")
		return
	}

	response.JSON(w, http.StatusOK, map[string]string{"message": "Organization updated successfully"})
}

// rejectPrimary writes a response and returns true when the row is the organization's
// main branch or warehouse, or when that cannot be determined. table is a literal from
// this file, never user input. is_primary is set only at organization creation.
func (h *Handler) rejectPrimary(w http.ResponseWriter, r *http.Request, table, rowID string, orgID uuid.UUID, message string) bool {
	var isPrimary bool
	err := h.db.QueryRow(r.Context(),
		`SELECT is_primary FROM `+table+` WHERE id = $1 AND organization_id = $2`,
		rowID, orgID).Scan(&isPrimary)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "Record not found")
	case err != nil:
		slog.Error("Failed to check main record", slog.String("table", table), slog.String("error", err.Error()))
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Could not verify the record")
	case isPrimary:
		response.Error(w, http.StatusConflict, "PRIMARY_PROTECTED", message)
	default:
		return false
	}
	return true
}

// -----------------------------------------------------------------------------
// 2. Branches
// -----------------------------------------------------------------------------

func (h *Handler) ListBranches(w http.ResponseWriter, r *http.Request) {
	id, ok := authctx.FromContext(r.Context())
	if !ok || id.OrganizationID == uuid.Nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing organization identity")
		return
	}

	rows, err := h.db.Query(r.Context(), `
		SELECT id, name, code, COALESCE(phone, ''), COALESCE(email, ''), address, is_active, is_primary, created_at
		FROM branches
		WHERE organization_id = $1
		ORDER BY created_at ASC
	`, id.OrganizationID)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	defer rows.Close()

	type Branch struct {
		ID        string          `json:"id"`
		Name      string          `json:"name"`
		Code      string          `json:"code"`
		Phone     string          `json:"phone"`
		Email     string          `json:"email"`
		Address   json.RawMessage `json:"address"`
		IsActive  bool            `json:"is_active"`
		IsPrimary bool            `json:"is_primary"`
		CreatedAt time.Time       `json:"created_at"`
	}

	branches := []Branch{}
	for rows.Next() {
		var b Branch
		if err := rows.Scan(&b.ID, &b.Name, &b.Code, &b.Phone, &b.Email, &b.Address, &b.IsActive, &b.IsPrimary, &b.CreatedAt); err == nil {
			branches = append(branches, b)
		}
	}

	response.JSON(w, http.StatusOK, branches)
}

func (h *Handler) CreateBranch(w http.ResponseWriter, r *http.Request) {
	id, ok := authctx.FromContext(r.Context())
	if !ok || id.OrganizationID == uuid.Nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing organization identity")
		return
	}

	var req struct {
		Name    string          `json:"name"`
		Code    string          `json:"code"`
		Phone   string          `json:"phone"`
		Email   string          `json:"email"`
		Address json.RawMessage `json:"address"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_PAYLOAD", "Malformed request body")
		return
	}

	if req.Name == "" || req.Code == "" {
		response.Error(w, http.StatusBadRequest, "VALIDATION_FAILED", "Branch name and code are required")
		return
	}

	var newID string
	err := h.db.QueryRow(r.Context(), `
		INSERT INTO branches (organization_id, name, code, phone, email, address, is_active)
		VALUES ($1, $2, $3, $4, $5, $6, TRUE)
		RETURNING id
	`, id.OrganizationID, req.Name, strings.ToUpper(req.Code), req.Phone, req.Email, req.Address).Scan(&newID)

	if err != nil {
		slog.Error("Failed to create branch", slog.String("error", err.Error()))
		response.Error(w, http.StatusConflict, "DUPLICATE_CODE", "Branch with this code already exists")
		return
	}

	response.JSON(w, http.StatusCreated, map[string]interface{}{
		"id":      newID,
		"message": "Branch created successfully",
	})
}

func (h *Handler) UpdateBranch(w http.ResponseWriter, r *http.Request) {
	id, ok := authctx.FromContext(r.Context())
	if !ok || id.OrganizationID == uuid.Nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing organization identity")
		return
	}
	branchID := chi.URLParam(r, "id")

	var req struct {
		Name     string          `json:"name"`
		Phone    string          `json:"phone"`
		Email    string          `json:"email"`
		Address  json.RawMessage `json:"address"`
		IsActive bool            `json:"is_active"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_PAYLOAD", "Malformed request body")
		return
	}

	if !req.IsActive && h.rejectPrimary(w, r, "branches", branchID, id.OrganizationID, "The main branch cannot be deactivated") {
		return
	}

	_, err := h.db.Exec(r.Context(), `
		UPDATE branches
		SET name = COALESCE(NULLIF($1, ''), name),
		    phone = $2,
		    email = $3,
		    address = COALESCE($4, address),
		    is_active = $5,
		    updated_at = NOW()
		WHERE id = $6 AND organization_id = $7
	`, req.Name, req.Phone, req.Email, req.Address, req.IsActive, branchID, id.OrganizationID)

	if err != nil {
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}

	response.JSON(w, http.StatusOK, map[string]string{"message": "Branch updated successfully"})
}

func (h *Handler) DeleteBranch(w http.ResponseWriter, r *http.Request) {
	id, ok := authctx.FromContext(r.Context())
	if !ok || id.OrganizationID == uuid.Nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing organization identity")
		return
	}
	branchID := chi.URLParam(r, "id")

	if h.rejectPrimary(w, r, "branches", branchID, id.OrganizationID, "The main branch cannot be deleted or deactivated") {
		return
	}

	// Soft delete / deactivate
	_, err := h.db.Exec(r.Context(), `
		UPDATE branches SET is_active = FALSE, updated_at = NOW()
		WHERE id = $1 AND organization_id = $2
	`, branchID, id.OrganizationID)

	if err != nil {
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}

	response.JSON(w, http.StatusOK, map[string]string{"message": "Branch deactivated successfully"})
}

// -----------------------------------------------------------------------------
// 3. Warehouses
// -----------------------------------------------------------------------------

func (h *Handler) ListWarehouses(w http.ResponseWriter, r *http.Request) {
	id, ok := authctx.FromContext(r.Context())
	if !ok || id.OrganizationID == uuid.Nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing organization identity")
		return
	}

	rows, err := h.db.Query(r.Context(), `
		SELECT w.id, w.name, w.code, COALESCE(w.branch_id::text, ''), COALESCE(b.name, 'Unassigned'), w.is_active, w.is_primary, w.created_at
		FROM warehouses w
		LEFT JOIN branches b ON b.id = w.branch_id
		WHERE w.organization_id = $1
		ORDER BY w.created_at ASC
	`, id.OrganizationID)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	defer rows.Close()

	type Warehouse struct {
		ID         string    `json:"id"`
		Name       string    `json:"name"`
		Code       string    `json:"code"`
		BranchID   string    `json:"branch_id"`
		BranchName string    `json:"branch_name"`
		IsActive   bool      `json:"is_active"`
		IsPrimary  bool      `json:"is_primary"`
		CreatedAt  time.Time `json:"created_at"`
	}

	list := []Warehouse{}
	for rows.Next() {
		var item Warehouse
		if err := rows.Scan(&item.ID, &item.Name, &item.Code, &item.BranchID, &item.BranchName, &item.IsActive, &item.IsPrimary, &item.CreatedAt); err == nil {
			list = append(list, item)
		}
	}

	response.JSON(w, http.StatusOK, list)
}

func (h *Handler) CreateWarehouse(w http.ResponseWriter, r *http.Request) {
	id, ok := authctx.FromContext(r.Context())
	if !ok || id.OrganizationID == uuid.Nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing organization identity")
		return
	}

	var req struct {
		Name     string  `json:"name"`
		Code     string  `json:"code"`
		BranchID *string `json:"branch_id"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_PAYLOAD", "Malformed request body")
		return
	}

	var newID string
	err := h.db.QueryRow(r.Context(), `
		INSERT INTO warehouses (organization_id, name, code, branch_id, is_active)
		VALUES ($1, $2, $3, $4, TRUE)
		RETURNING id
	`, id.OrganizationID, req.Name, strings.ToUpper(req.Code), req.BranchID).Scan(&newID)

	if err != nil {
		response.Error(w, http.StatusConflict, "DUPLICATE_CODE", "Warehouse with this code already exists")
		return
	}

	response.JSON(w, http.StatusCreated, map[string]interface{}{"id": newID, "message": "Warehouse created"})
}

func (h *Handler) UpdateWarehouse(w http.ResponseWriter, r *http.Request) {
	id, ok := authctx.FromContext(r.Context())
	if !ok || id.OrganizationID == uuid.Nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing organization identity")
		return
	}
	whID := chi.URLParam(r, "id")

	var req struct {
		Name     string  `json:"name"`
		BranchID *string `json:"branch_id"`
		IsActive bool    `json:"is_active"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_PAYLOAD", "Malformed request body")
		return
	}

	if !req.IsActive && h.rejectPrimary(w, r, "warehouses", whID, id.OrganizationID, "The main warehouse cannot be deactivated") {
		return
	}

	_, err := h.db.Exec(r.Context(), `
		UPDATE warehouses
		SET name = COALESCE(NULLIF($1, ''), name),
		    branch_id = $2,
		    is_active = $3,
		    updated_at = NOW()
		WHERE id = $4 AND organization_id = $5
	`, req.Name, req.BranchID, req.IsActive, whID, id.OrganizationID)

	if err != nil {
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}

	response.JSON(w, http.StatusOK, map[string]string{"message": "Warehouse updated"})
}

func (h *Handler) DeleteWarehouse(w http.ResponseWriter, r *http.Request) {
	id, ok := authctx.FromContext(r.Context())
	if !ok || id.OrganizationID == uuid.Nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing organization identity")
		return
	}
	whID := chi.URLParam(r, "id")

	if h.rejectPrimary(w, r, "warehouses", whID, id.OrganizationID, "The main warehouse cannot be deleted or deactivated") {
		return
	}

	_, err := h.db.Exec(r.Context(), `
		UPDATE warehouses SET is_active = FALSE, updated_at = NOW()
		WHERE id = $1 AND organization_id = $2
	`, whID, id.OrganizationID)

	if err != nil {
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}

	response.JSON(w, http.StatusOK, map[string]string{"message": "Warehouse deactivated"})
}

// -----------------------------------------------------------------------------
// 4. POS Registers / Terminals
// -----------------------------------------------------------------------------

func (h *Handler) ListRegisters(w http.ResponseWriter, r *http.Request) {
	id, ok := authctx.FromContext(r.Context())
	if !ok || id.OrganizationID == uuid.Nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing organization identity")
		return
	}

	rows, err := h.db.Query(r.Context(), `
		SELECT r.id, r.name, r.code, r.branch_id, b.name, r.warehouse_id, w.name,
		       COALESCE(r.default_printer_config, '{}'::jsonb), r.is_active, r.created_at
		FROM registers r
		JOIN branches b ON b.id = r.branch_id
		JOIN warehouses w ON w.id = r.warehouse_id
		WHERE r.organization_id = $1
		ORDER BY r.created_at ASC
	`, id.OrganizationID)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	defer rows.Close()

	type Register struct {
		ID            string          `json:"id"`
		Name          string          `json:"name"`
		Code          string          `json:"code"`
		BranchID      string          `json:"branch_id"`
		BranchName    string          `json:"branch_name"`
		WarehouseID   string          `json:"warehouse_id"`
		WarehouseName string          `json:"warehouse_name"`
		PrinterConfig json.RawMessage `json:"default_printer_config"`
		IsActive      bool            `json:"is_active"`
		CreatedAt     time.Time       `json:"created_at"`
	}

	list := []Register{}
	for rows.Next() {
		var item Register
		if err := rows.Scan(&item.ID, &item.Name, &item.Code, &item.BranchID, &item.BranchName, &item.WarehouseID, &item.WarehouseName, &item.PrinterConfig, &item.IsActive, &item.CreatedAt); err == nil {
			list = append(list, item)
		}
	}

	response.JSON(w, http.StatusOK, list)
}

func (h *Handler) CreateRegister(w http.ResponseWriter, r *http.Request) {
	id, ok := authctx.FromContext(r.Context())
	if !ok || id.OrganizationID == uuid.Nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing organization identity")
		return
	}

	var req struct {
		Name          string          `json:"name"`
		Code          string          `json:"code"`
		BranchID      string          `json:"branch_id"`
		WarehouseID   string          `json:"warehouse_id"`
		PrinterConfig json.RawMessage `json:"default_printer_config"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_PAYLOAD", "Malformed request body")
		return
	}

	if req.PrinterConfig == nil {
		req.PrinterConfig = json.RawMessage(`{"type":"webusb","paper_width":"80mm","auto_cut":true}`)
	}

	var newID string
	err := h.db.QueryRow(r.Context(), `
		INSERT INTO registers (organization_id, branch_id, warehouse_id, name, code, default_printer_config, is_active)
		VALUES ($1, $2, $3, $4, $5, $6, TRUE)
		RETURNING id
	`, id.OrganizationID, req.BranchID, req.WarehouseID, req.Name, strings.ToUpper(req.Code), req.PrinterConfig).Scan(&newID)

	if err != nil {
		response.Error(w, http.StatusConflict, "DUPLICATE_CODE", "Register code already exists in this branch")
		return
	}

	response.JSON(w, http.StatusCreated, map[string]interface{}{"id": newID, "message": "POS terminal created"})
}

func (h *Handler) UpdateRegister(w http.ResponseWriter, r *http.Request) {
	id, ok := authctx.FromContext(r.Context())
	if !ok || id.OrganizationID == uuid.Nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing organization identity")
		return
	}
	regID := chi.URLParam(r, "id")

	var req struct {
		Name          string          `json:"name"`
		WarehouseID   string          `json:"warehouse_id"`
		PrinterConfig json.RawMessage `json:"default_printer_config"`
		IsActive      bool            `json:"is_active"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_PAYLOAD", "Malformed request body")
		return
	}

	_, err := h.db.Exec(r.Context(), `
		UPDATE registers
		SET name = COALESCE(NULLIF($1, ''), name),
		    warehouse_id = COALESCE(NULLIF($2, '')::uuid, warehouse_id),
		    default_printer_config = COALESCE($3, default_printer_config),
		    is_active = $4
		WHERE id = $5 AND organization_id = $6
	`, req.Name, req.WarehouseID, req.PrinterConfig, req.IsActive, regID, id.OrganizationID)

	if err != nil {
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}

	response.JSON(w, http.StatusOK, map[string]string{"message": "Register updated"})
}

func (h *Handler) DeleteRegister(w http.ResponseWriter, r *http.Request) {
	id, ok := authctx.FromContext(r.Context())
	if !ok || id.OrganizationID == uuid.Nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing organization identity")
		return
	}
	regID := chi.URLParam(r, "id")

	_, err := h.db.Exec(r.Context(), `
		UPDATE registers SET is_active = FALSE WHERE id = $1 AND organization_id = $2
	`, regID, id.OrganizationID)

	if err != nil {
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}

	response.JSON(w, http.StatusOK, map[string]string{"message": "Register deactivated"})
}

// -----------------------------------------------------------------------------
// 5. Dynamic RBAC: Roles & Permissions
// -----------------------------------------------------------------------------

func (h *Handler) ListPermissions(w http.ResponseWriter, r *http.Request) {
	if h.db == nil {
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "database pool not initialized")
		return
	}
	rows, err := h.db.Query(r.Context(), `
		SELECT id, code, domain, resource, action, name, COALESCE(description, '')
		FROM permissions
		ORDER BY domain ASC, code ASC
	`)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	defer rows.Close()

	type Perm struct {
		ID          string `json:"id"`
		Code        string `json:"code"`
		Domain      string `json:"domain"`
		Resource    string `json:"resource"`
		Action      string `json:"action"`
		Name        string `json:"name"`
		Description string `json:"description"`
	}

	perms := []Perm{}
	for rows.Next() {
		var p Perm
		if err := rows.Scan(&p.ID, &p.Code, &p.Domain, &p.Resource, &p.Action, &p.Name, &p.Description); err == nil {
			perms = append(perms, p)
		}
	}

	response.JSON(w, http.StatusOK, perms)
}

func (h *Handler) ListRoles(w http.ResponseWriter, r *http.Request) {
	id, ok := authctx.FromContext(r.Context())
	if !ok || id.OrganizationID == uuid.Nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing organization identity")
		return
	}

	rows, err := h.db.Query(r.Context(), `
		SELECT r.id, r.name, COALESCE(r.description, ''), r.is_system, r.is_active,
		       COUNT(rp.permission_id) AS permissions_count,
		       COALESCE(ARRAY_AGG(p.code) FILTER (WHERE p.code IS NOT NULL), '{}') AS permissions
		FROM roles r
		LEFT JOIN role_permissions rp ON rp.role_id = r.id
		LEFT JOIN permissions p ON p.id = rp.permission_id
		WHERE r.organization_id = $1
		GROUP BY r.id, r.name, r.description, r.is_system, r.is_active
		ORDER BY r.is_system DESC, r.name ASC
	`, id.OrganizationID)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	defer rows.Close()

	type RoleInfo struct {
		ID               string   `json:"id"`
		Name             string   `json:"name"`
		Description      string   `json:"description"`
		IsSystem         bool     `json:"is_system"`
		IsActive         bool     `json:"is_active"`
		PermissionsCount int      `json:"permissions_count"`
		Permissions      []string `json:"permissions"`
	}

	roles := []RoleInfo{}
	for rows.Next() {
		var role RoleInfo
		if err := rows.Scan(&role.ID, &role.Name, &role.Description, &role.IsSystem, &role.IsActive, &role.PermissionsCount, &role.Permissions); err == nil {
			roles = append(roles, role)
		}
	}

	response.JSON(w, http.StatusOK, roles)
}

func validateGrantablePermissions(id authctx.Identity, requested []string) (string, bool) {
	if id.IsSuperadmin {
		return "", true
	}
	for _, perm := range requested {
		if !rbac.Match(perm, id.Permissions) {
			return perm, false
		}
	}
	return "", true
}

func (h *Handler) CreateRole(w http.ResponseWriter, r *http.Request) {
	id, ok := authctx.FromContext(r.Context())
	if !ok || id.OrganizationID == uuid.Nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing organization identity")
		return
	}

	var req struct {
		Name        string   `json:"name"`
		Description string   `json:"description"`
		Permissions []string `json:"permissions"` // array of permission codes
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_PAYLOAD", "Malformed request body")
		return
	}

	if req.Name == "" {
		response.Error(w, http.StatusBadRequest, "VALIDATION_FAILED", "Role name is required")
		return
	}

	if disallowed, ok := validateGrantablePermissions(id, req.Permissions); !ok {
		response.Error(w, http.StatusForbidden, "FORBIDDEN", "Cannot grant a permission you do not hold", map[string]string{
			"disallowed_permission": disallowed,
		})
		return
	}

	tx, err := h.db.Begin(r.Context())
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "TX_ERROR", err.Error())
		return
	}
	defer tx.Rollback(r.Context())

	var roleID string
	err = tx.QueryRow(r.Context(), `
		INSERT INTO roles (organization_id, name, description, is_system, is_active)
		VALUES ($1, $2, $3, FALSE, TRUE)
		RETURNING id
	`, id.OrganizationID, req.Name, req.Description).Scan(&roleID)

	if err != nil {
		response.Error(w, http.StatusConflict, "DUPLICATE_ROLE", "A role with this name already exists")
		return
	}

	// Assign permissions
	if len(req.Permissions) > 0 {
		_, err = tx.Exec(r.Context(), `
			INSERT INTO role_permissions (role_id, permission_id)
			SELECT $1, p.id
			FROM permissions p
			WHERE p.code = ANY($2)
			ON CONFLICT DO NOTHING
		`, roleID, req.Permissions)
		if err != nil {
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to assign permissions to role")
			return
		}
	}

	if err := tx.Commit(r.Context()); err != nil {
		response.Error(w, http.StatusInternalServerError, "TX_COMMIT", err.Error())
		return
	}

	response.JSON(w, http.StatusCreated, map[string]interface{}{
		"id":      roleID,
		"message": "Custom role created successfully",
	})
}

func (h *Handler) UpdateRole(w http.ResponseWriter, r *http.Request) {
	id, ok := authctx.FromContext(r.Context())
	if !ok || id.OrganizationID == uuid.Nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing organization identity")
		return
	}
	roleID := chi.URLParam(r, "id")

	var req struct {
		Name        string   `json:"name"`
		Description string   `json:"description"`
		IsActive    bool     `json:"is_active"`
		Permissions []string `json:"permissions"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_PAYLOAD", "Malformed request body")
		return
	}

	if disallowed, ok := validateGrantablePermissions(id, req.Permissions); !ok {
		response.Error(w, http.StatusForbidden, "FORBIDDEN", "Cannot grant a permission you do not hold", map[string]string{
			"disallowed_permission": disallowed,
		})
		return
	}

	tx, err := h.db.Begin(r.Context())
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "TX_ERROR", err.Error())
		return
	}
	defer tx.Rollback(r.Context())

	// System roles cannot be renamed or deactivated
	var isSystem bool
	err = tx.QueryRow(r.Context(), `
		SELECT is_system FROM roles WHERE id = $1 AND organization_id = $2
	`, roleID, id.OrganizationID).Scan(&isSystem)
	if err != nil {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "Role not found")
		return
	}

	if !isSystem {
		_, err = tx.Exec(r.Context(), `
			UPDATE roles
			SET name = COALESCE(NULLIF($1, ''), name),
			    description = $2,
			    is_active = $3,
			    updated_at = NOW()
			WHERE id = $4 AND organization_id = $5
		`, req.Name, req.Description, req.IsActive, roleID, id.OrganizationID)
		if err != nil {
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", err.Error())
			return
		}
	}

	// Update permissions mapping
	_, err = tx.Exec(r.Context(), `DELETE FROM role_permissions WHERE role_id = $1`, roleID)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}

	if len(req.Permissions) > 0 {
		_, err = tx.Exec(r.Context(), `
			INSERT INTO role_permissions (role_id, permission_id)
			SELECT $1, p.id
			FROM permissions p
			WHERE p.code = ANY($2)
		`, roleID, req.Permissions)
		if err != nil {
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", err.Error())
			return
		}
	}

	if err := tx.Commit(r.Context()); err != nil {
		response.Error(w, http.StatusInternalServerError, "TX_COMMIT", err.Error())
		return
	}

	response.JSON(w, http.StatusOK, map[string]string{"message": "Role updated successfully"})
}

func (h *Handler) DeleteRole(w http.ResponseWriter, r *http.Request) {
	id, ok := authctx.FromContext(r.Context())
	if !ok || id.OrganizationID == uuid.Nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing organization identity")
		return
	}
	roleID := chi.URLParam(r, "id")

	var isSystem bool
	err := h.db.QueryRow(r.Context(), `
		SELECT is_system FROM roles WHERE id = $1 AND organization_id = $2
	`, roleID, id.OrganizationID).Scan(&isSystem)
	if err != nil {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "Role not found")
		return
	}

	if isSystem {
		response.Error(w, http.StatusForbidden, "SYSTEM_ROLE", "System roles cannot be deleted")
		return
	}

	_, err = h.db.Exec(r.Context(), `DELETE FROM roles WHERE id = $1 AND organization_id = $2`, roleID, id.OrganizationID)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}

	response.JSON(w, http.StatusOK, map[string]string{"message": "Role deleted successfully"})
}

// -----------------------------------------------------------------------------
// 6. Users / Staff Management
// -----------------------------------------------------------------------------

func (h *Handler) ListUsers(w http.ResponseWriter, r *http.Request) {
	id, ok := authctx.FromContext(r.Context())
	if !ok || id.OrganizationID == uuid.Nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing organization identity")
		return
	}

	rows, err := h.db.Query(r.Context(), `
		SELECT u.id, u.email, u.full_name, COALESCE(u.phone, ''), u.is_superadmin, u.is_active,
		       u.last_login_at, u.created_at,
		       COALESCE(ARRAY_AGG(DISTINCT r.name) FILTER (WHERE r.name IS NOT NULL), '{}') AS roles,
		       COALESCE(ARRAY_AGG(DISTINCT ur.role_id::text) FILTER (WHERE ur.role_id IS NOT NULL), '{}') AS role_ids,
		       COALESCE(ur.branch_id::text, '') AS branch_id
		FROM users u
		LEFT JOIN user_roles ur ON ur.user_id = u.id
		LEFT JOIN roles r ON r.id = ur.role_id
		WHERE u.organization_id = $1
		GROUP BY u.id, u.email, u.full_name, u.phone, u.is_superadmin, u.is_active, u.last_login_at, u.created_at, ur.branch_id
		ORDER BY u.created_at ASC
	`, id.OrganizationID)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	defer rows.Close()

	type UserInfo struct {
		ID           string     `json:"id"`
		Email        string     `json:"email"`
		FullName     string     `json:"full_name"`
		Phone        string     `json:"phone"`
		IsSuperadmin bool       `json:"is_superadmin"`
		IsActive     bool       `json:"is_active"`
		LastLoginAt  *time.Time `json:"last_login_at"`
		CreatedAt    time.Time  `json:"created_at"`
		Roles        []string   `json:"roles"`
		RoleIDs      []string   `json:"role_ids"`
		BranchID     string     `json:"branch_id"`
	}

	users := []UserInfo{}
	for rows.Next() {
		var u UserInfo
		if err := rows.Scan(&u.ID, &u.Email, &u.FullName, &u.Phone, &u.IsSuperadmin, &u.IsActive, &u.LastLoginAt, &u.CreatedAt, &u.Roles, &u.RoleIDs, &u.BranchID); err == nil {
			users = append(users, u)
		}
	}

	response.JSON(w, http.StatusOK, users)
}

func (h *Handler) CreateUser(w http.ResponseWriter, r *http.Request) {
	id, ok := authctx.FromContext(r.Context())
	if !ok || id.OrganizationID == uuid.Nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing organization identity")
		return
	}

	var req struct {
		Email        string  `json:"email"`
		Password     string  `json:"password"`
		FullName     string  `json:"full_name"`
		Phone        string  `json:"phone"`
		RoleID       string  `json:"role_id"`
		BranchID     *string `json:"branch_id"`
		IsSuperadmin bool    `json:"is_superadmin"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_PAYLOAD", "Malformed request body")
		return
	}

	if req.Email == "" || req.FullName == "" || req.Password == "" {
		response.Error(w, http.StatusBadRequest, "VALIDATION_FAILED", "Email, full name, and password are required")
		return
	}

	if req.IsSuperadmin && !id.IsSuperadmin {
		response.Error(w, http.StatusForbidden, "FORBIDDEN", "Only a superadmin can create a superadmin")
		return
	}

	pwdHash, err := password.Hash(req.Password, nil)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "HASH_ERROR", "Failed to hash password")
		return
	}

	tx, err := h.db.Begin(r.Context())
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "TX_ERROR", err.Error())
		return
	}
	defer tx.Rollback(r.Context())

	var newUserID string
	err = tx.QueryRow(r.Context(), `
		INSERT INTO users (organization_id, email, password_hash, full_name, phone, is_superadmin, is_active)
		VALUES ($1, $2, $3, $4, $5, $6, TRUE)
		RETURNING id
	`, id.OrganizationID, strings.ToLower(strings.TrimSpace(req.Email)), pwdHash, req.FullName, req.Phone, req.IsSuperadmin).Scan(&newUserID)

	if err != nil {
		response.Error(w, http.StatusConflict, "DUPLICATE_EMAIL", "A user with this email already exists")
		return
	}

	// Assign role if provided
	if req.RoleID != "" {
		_, err = tx.Exec(r.Context(), `
			INSERT INTO user_roles (organization_id, user_id, role_id, branch_id)
			VALUES ($1, $2, $3, $4)
			ON CONFLICT DO NOTHING
		`, id.OrganizationID, newUserID, req.RoleID, req.BranchID)
		if err != nil {
			response.Error(w, http.StatusInternalServerError, "ROLE_ASSIGN_ERROR", err.Error())
			return
		}
	}

	if err := tx.Commit(r.Context()); err != nil {
		response.Error(w, http.StatusInternalServerError, "TX_COMMIT", err.Error())
		return
	}

	response.JSON(w, http.StatusCreated, map[string]interface{}{
		"id":      newUserID,
		"message": "Staff user created successfully",
	})
}

func (h *Handler) UpdateUser(w http.ResponseWriter, r *http.Request) {
	id, ok := authctx.FromContext(r.Context())
	if !ok || id.OrganizationID == uuid.Nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing organization identity")
		return
	}
	targetUserID := chi.URLParam(r, "id")

	var req struct {
		FullName string  `json:"full_name"`
		Phone    string  `json:"phone"`
		IsActive bool    `json:"is_active"`
		RoleID   string  `json:"role_id"`
		BranchID *string `json:"branch_id"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_PAYLOAD", "Malformed request body")
		return
	}

	tx, err := h.db.Begin(r.Context())
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "TX_ERROR", err.Error())
		return
	}
	defer tx.Rollback(r.Context())

	_, err = tx.Exec(r.Context(), `
		UPDATE users
		SET full_name = COALESCE(NULLIF($1, ''), full_name),
		    phone = $2,
		    is_active = $3,
		    updated_at = NOW()
		WHERE id = $4 AND organization_id = $5
	`, req.FullName, req.Phone, req.IsActive, targetUserID, id.OrganizationID)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}

	if req.RoleID != "" {
		_, _ = tx.Exec(r.Context(), `DELETE FROM user_roles WHERE user_id = $1 AND organization_id = $2`, targetUserID, id.OrganizationID)
		_, err = tx.Exec(r.Context(), `
			INSERT INTO user_roles (organization_id, user_id, role_id, branch_id)
			VALUES ($1, $2, $3, $4)
		`, id.OrganizationID, targetUserID, req.RoleID, req.BranchID)
		if err != nil {
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", err.Error())
			return
		}
	}

	if err := tx.Commit(r.Context()); err != nil {
		response.Error(w, http.StatusInternalServerError, "TX_COMMIT", err.Error())
		return
	}

	response.JSON(w, http.StatusOK, map[string]string{"message": "User updated successfully"})
}

func (h *Handler) DeleteUser(w http.ResponseWriter, r *http.Request) {
	id, ok := authctx.FromContext(r.Context())
	if !ok || id.OrganizationID == uuid.Nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing organization identity")
		return
	}
	targetUserID := chi.URLParam(r, "id")

	// Disallow self-deletion
	if targetUserID == id.UserID.String() {
		response.Error(w, http.StatusBadRequest, "CANNOT_DELETE_SELF", "You cannot deactivate your own account")
		return
	}

	_, err := h.db.Exec(r.Context(), `
		UPDATE users SET is_active = FALSE, updated_at = NOW()
		WHERE id = $1 AND organization_id = $2
	`, targetUserID, id.OrganizationID)

	if err != nil {
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}

	response.JSON(w, http.StatusOK, map[string]string{"message": "User deactivated successfully"})
}

// -----------------------------------------------------------------------------
// 7. Units of Measure (UOM)
// -----------------------------------------------------------------------------

func (h *Handler) ListUOMs(w http.ResponseWriter, r *http.Request) {
	id, ok := authctx.FromContext(r.Context())
	if !ok || id.OrganizationID == uuid.Nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing organization identity")
		return
	}

	rows, err := h.db.Query(r.Context(), `
		SELECT u.id, u.name, COALESCE(u.symbol, u.code), u.is_base_unit, u.conversion_rate, u.decimal_places,
		       u.is_discrete, u.is_active, c.id, c.name
		FROM uoms u
		JOIN uom_categories c ON c.id = u.category_id
		WHERE u.organization_id = $1
		ORDER BY c.name ASC, u.is_base_unit DESC, u.name ASC
	`, id.OrganizationID)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	defer rows.Close()

	type UOMItem struct {
		ID             string  `json:"id"`
		Name           string  `json:"name"`
		Symbol         string  `json:"symbol"`
		IsBaseUnit     bool    `json:"is_base_unit"`
		ConversionRate float64 `json:"conversion_rate"`
		DecimalPlaces  int     `json:"decimal_places"`
		IsDiscrete     bool    `json:"is_discrete"`
		IsActive       bool    `json:"is_active"`
		CategoryID     string  `json:"category_id"`
		CategoryName   string  `json:"category_name"`
	}

	list := []UOMItem{}
	for rows.Next() {
		var u UOMItem
		if err := rows.Scan(&u.ID, &u.Name, &u.Symbol, &u.IsBaseUnit, &u.ConversionRate, &u.DecimalPlaces, &u.IsDiscrete, &u.IsActive, &u.CategoryID, &u.CategoryName); err == nil {
			list = append(list, u)
		}
	}

	response.JSON(w, http.StatusOK, list)
}

func (h *Handler) CreateUOM(w http.ResponseWriter, r *http.Request) {
	id, ok := authctx.FromContext(r.Context())
	if !ok || id.OrganizationID == uuid.Nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing organization identity")
		return
	}

	var req struct {
		CategoryID     string  `json:"category_id"`
		CategoryName   string  `json:"category_name"`
		Name           string  `json:"name"`
		Symbol         string  `json:"symbol"`
		IsBaseUnit     bool    `json:"is_base_unit"`
		ConversionRate float64 `json:"conversion_rate"`
		DecimalPlaces  int     `json:"decimal_places"`
		IsDiscrete     bool    `json:"is_discrete"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_PAYLOAD", "Malformed request body")
		return
	}

	tx, err := h.db.Begin(r.Context())
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "TX_ERROR", err.Error())
		return
	}
	defer tx.Rollback(r.Context())

	// Ensure category exists or create it
	catID := req.CategoryID
	if catID == "" && req.CategoryName != "" {
		err = tx.QueryRow(r.Context(), `
			INSERT INTO uom_categories (organization_id, name)
			VALUES ($1, $2)
			ON CONFLICT (organization_id, name) DO UPDATE SET name = EXCLUDED.name
			RETURNING id
		`, id.OrganizationID, req.CategoryName).Scan(&catID)
		if err != nil {
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", err.Error())
			return
		}
	}

	if catID == "" {
		response.Error(w, http.StatusBadRequest, "MISSING_CATEGORY", "Category is required")
		return
	}

	if req.ConversionRate <= 0 {
		req.ConversionRate = 1.0
	}
	if strings.TrimSpace(req.Name) == "" || strings.TrimSpace(req.Symbol) == "" {
		response.Error(w, http.StatusBadRequest, "VALIDATION", "Name and symbol are required")
		return
	}

	// uoms.code is NOT NULL and unique per organization; the symbol doubles as the code.
	var newID string
	err = tx.QueryRow(r.Context(), `
		INSERT INTO uoms (organization_id, category_id, name, code, symbol, is_base_unit, is_base_for_category, conversion_rate, decimal_places, is_discrete, is_active)
		VALUES ($1, $2, $3, $4, $4, $5, $5, $6, $7, $8, TRUE)
		RETURNING id
	`, id.OrganizationID, catID, req.Name, strings.TrimSpace(req.Symbol), req.IsBaseUnit, req.ConversionRate, req.DecimalPlaces, req.IsDiscrete).Scan(&newID)

	if err != nil {
		if isPgCode(err, "23505") {
			response.Error(w, http.StatusConflict, "DUPLICATE_UOM", "A unit with this symbol already exists")
			return
		}
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}

	if err := tx.Commit(r.Context()); err != nil {
		response.Error(w, http.StatusInternalServerError, "TX_COMMIT", err.Error())
		return
	}

	response.JSON(w, http.StatusCreated, map[string]interface{}{"id": newID, "message": "UOM created successfully"})
}

func isPgCode(err error, code string) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == code
}

// UpdateUOM edits a unit of measure of the caller's organization. The category cannot change.
func (h *Handler) UpdateUOM(w http.ResponseWriter, r *http.Request) {
	id, ok := authctx.FromContext(r.Context())
	if !ok || id.OrganizationID == uuid.Nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing organization identity")
		return
	}
	uomID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_ID", "Invalid unit id")
		return
	}
	var req struct {
		Name           string  `json:"name"`
		Symbol         string  `json:"symbol"`
		IsBaseUnit     bool    `json:"is_base_unit"`
		ConversionRate float64 `json:"conversion_rate"`
		DecimalPlaces  int     `json:"decimal_places"`
		IsDiscrete     bool    `json:"is_discrete"`
		IsActive       *bool   `json:"is_active"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_PAYLOAD", "Malformed request body")
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	req.Symbol = strings.TrimSpace(req.Symbol)
	if req.Name == "" || req.Symbol == "" {
		response.Error(w, http.StatusBadRequest, "VALIDATION", "Name and symbol are required")
		return
	}
	if req.ConversionRate <= 0 {
		response.Error(w, http.StatusBadRequest, "VALIDATION", "Conversion rate must be positive")
		return
	}
	if req.DecimalPlaces < 0 || req.DecimalPlaces > 6 {
		response.Error(w, http.StatusBadRequest, "VALIDATION", "Decimal places must be between 0 and 6")
		return
	}

	tag, err := h.db.Exec(r.Context(), `
		UPDATE uoms
		SET name = $3, code = $4, symbol = $4, is_base_unit = $5, is_base_for_category = $5,
		    conversion_rate = $6, decimal_places = $7, is_discrete = $8,
		    is_active = COALESCE($9, is_active)
		WHERE id = $1 AND organization_id = $2
	`, uomID, id.OrganizationID, req.Name, req.Symbol, req.IsBaseUnit, req.ConversionRate, req.DecimalPlaces, req.IsDiscrete, req.IsActive)
	if err != nil {
		if isPgCode(err, "23505") {
			response.Error(w, http.StatusConflict, "DUPLICATE_UOM", "A unit with this symbol already exists")
			return
		}
		slog.Error("Failed to update uom", slog.String("error", err.Error()))
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to update unit of measure")
		return
	}
	if tag.RowsAffected() == 0 {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "Unit of measure not found")
		return
	}
	response.JSON(w, http.StatusOK, map[string]string{"message": "UOM updated successfully"})
}

// DeleteUOM removes a unit of measure that nothing references. Every referencing table
// (products, conversions, stock, documents) holds a RESTRICT foreign key, so an in-use unit is
// refused by Postgres (23503) and reported as 409; deactivate it instead.
func (h *Handler) DeleteUOM(w http.ResponseWriter, r *http.Request) {
	id, ok := authctx.FromContext(r.Context())
	if !ok || id.OrganizationID == uuid.Nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing organization identity")
		return
	}
	uomID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_ID", "Invalid unit id")
		return
	}
	tag, err := h.db.Exec(r.Context(), `DELETE FROM uoms WHERE id = $1 AND organization_id = $2`, uomID, id.OrganizationID)
	if err != nil {
		if isPgCode(err, "23503") || isPgCode(err, "23001") {
			response.Error(w, http.StatusConflict, "UOM_IN_USE", "This unit is used by products, conversions or documents; deactivate it instead")
			return
		}
		slog.Error("Failed to delete uom", slog.String("error", err.Error()))
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to delete unit of measure")
		return
	}
	if tag.RowsAffected() == 0 {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "Unit of measure not found")
		return
	}
	response.JSON(w, http.StatusOK, map[string]string{"message": "UOM deleted successfully"})
}

// -----------------------------------------------------------------------------
// 8. Fiscal Years & Accounting Periods
// -----------------------------------------------------------------------------

func (h *Handler) ListFiscalYears(w http.ResponseWriter, r *http.Request) {
	id, ok := authctx.FromContext(r.Context())
	if !ok || id.OrganizationID == uuid.Nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing organization identity")
		return
	}

	rows, err := h.db.Query(r.Context(), `
		SELECT fy.id, fy.name, fy.start_date, fy.end_date, fy.status = 'closed',
		       COALESCE(JSONB_AGG(JSONB_BUILD_OBJECT(
		           'id', fp.id,
		           'period_number', fp.period_number,
		           'name', fp.name,
		           'start_date', fp.start_date,
		           'end_date', fp.end_date,
		           'status', fp.status
		       ) ORDER BY fp.period_number ASC) FILTER (WHERE fp.id IS NOT NULL), '[]'::jsonb) AS periods
		FROM fiscal_years fy
		LEFT JOIN fiscal_periods fp ON fp.fiscal_year_id = fy.id
		WHERE fy.organization_id = $1
		GROUP BY fy.id, fy.name, fy.start_date, fy.end_date, fy.status
		ORDER BY fy.start_date DESC
	`, id.OrganizationID)
	if err != nil {
		fiscalYearDBError(w, "list fiscal years", err)
		return
	}
	defer rows.Close()

	type FiscalYear struct {
		ID        string          `json:"id"`
		Name      string          `json:"name"`
		StartDate time.Time       `json:"start_date"`
		EndDate   time.Time       `json:"end_date"`
		IsClosed  bool            `json:"is_closed"`
		Periods   json.RawMessage `json:"periods"`
	}

	list := []FiscalYear{}
	for rows.Next() {
		var fy FiscalYear
		if err := rows.Scan(&fy.ID, &fy.Name, &fy.StartDate, &fy.EndDate, &fy.IsClosed, &fy.Periods); err != nil {
			fiscalYearDBError(w, "read fiscal years", err)
			return
		}
		list = append(list, fy)
	}
	if err := rows.Err(); err != nil {
		fiscalYearDBError(w, "read fiscal years", err)
		return
	}

	response.JSON(w, http.StatusOK, list)
}

func (h *Handler) CreateFiscalYear(w http.ResponseWriter, r *http.Request) {
	id, ok := authctx.FromContext(r.Context())
	if !ok || id.OrganizationID == uuid.Nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing organization identity")
		return
	}

	var req struct {
		Name      string `json:"name"`
		StartDate string `json:"start_date"` // YYYY-MM-DD
		EndDate   string `json:"end_date"`   // YYYY-MM-DD
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_PAYLOAD", "Malformed request body")
		return
	}

	startDate, err := time.Parse("2006-01-02", req.StartDate)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_DATE", "start_date must be YYYY-MM-DD")
		return
	}
	endDate, err := time.Parse("2006-01-02", req.EndDate)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_DATE", "end_date must be YYYY-MM-DD")
		return
	}

	req.Name = strings.TrimSpace(req.Name)
	invalid := map[string]string{}
	if req.Name == "" || len([]rune(req.Name)) > 100 {
		invalid["name"] = "Enter a label of up to 100 characters"
	}
	// The year is split into 12 monthly periods, so it has to be exactly that long.
	if !endDate.Equal(startDate.AddDate(1, 0, -1)) {
		invalid["end_date"] = "A fiscal year must end 12 months after it starts, less one day"
	}
	if len(invalid) > 0 {
		response.ValidationError(w, invalid)
		return
	}

	tx, err := h.db.Begin(r.Context())
	if err != nil {
		fiscalYearDBError(w, "create fiscal year", err)
		return
	}
	defer tx.Rollback(r.Context())

	// Posting looks years up by date, so two must never cover the same day. Locking the
	// organization stops two requests passing this check together.
	var overlapping string
	if _, err = tx.Exec(r.Context(), `SELECT 1 FROM organizations WHERE id = $1 FOR NO KEY UPDATE`, id.OrganizationID); err != nil {
		fiscalYearDBError(w, "create fiscal year", err)
		return
	}
	err = tx.QueryRow(r.Context(), `
		SELECT name FROM fiscal_years
		WHERE organization_id = $1 AND start_date <= $3 AND end_date >= $2
		LIMIT 1
	`, id.OrganizationID, startDate, endDate).Scan(&overlapping)
	if err == nil {
		response.Error(w, http.StatusConflict, "FISCAL_YEAR_OVERLAP", "These dates overlap "+overlapping)
		return
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		fiscalYearDBError(w, "create fiscal year", err)
		return
	}

	// The start date is unique once overlaps are refused, so it makes a stable code.
	var fyID string
	err = tx.QueryRow(r.Context(), `
		INSERT INTO fiscal_years (organization_id, name, code, start_date, end_date, status)
		VALUES ($1, $2, $3, $4, $5, 'open')
		RETURNING id
	`, id.OrganizationID, req.Name, "FY-"+req.StartDate, startDate, endDate).Scan(&fyID)
	if err != nil {
		fiscalYearDBError(w, "create fiscal year", err)
		return
	}

	// Auto-generate 12 monthly periods
	curStart := startDate
	for p := 1; p <= 12; p++ {
		curEnd := curStart.AddDate(0, 1, -1)
		periodName := fmt.Sprintf("%s - Month %d", curStart.Format("Jan 2006"), p)
		_, err = tx.Exec(r.Context(), `
			INSERT INTO fiscal_periods (organization_id, fiscal_year_id, period_number, name, start_date, end_date, status)
			VALUES ($1, $2, $3, $4, $5, $6, 'open')
		`, id.OrganizationID, fyID, p, periodName, curStart, curEnd)
		if err != nil {
			fiscalYearDBError(w, "create accounting periods", err)
			return
		}
		curStart = curStart.AddDate(0, 1, 0)
	}

	if err := tx.Commit(r.Context()); err != nil {
		fiscalYearDBError(w, "create fiscal year", err)
		return
	}

	response.JSON(w, http.StatusCreated, map[string]interface{}{"id": fyID, "message": "Fiscal year created with 12 monthly periods"})
}

func fiscalYearDBError(w http.ResponseWriter, what string, err error) {
	slog.Error("settings: "+what+" failed", slog.String("error", err.Error()))
	response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Could not "+what)
}

func (h *Handler) TogglePeriodLock(w http.ResponseWriter, r *http.Request) {
	id, ok := authctx.FromContext(r.Context())
	if !ok || id.OrganizationID == uuid.Nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing organization identity")
		return
	}
	periodID := chi.URLParam(r, "id")

	var req struct {
		Status string `json:"status"` // 'open', 'soft_closed', 'hard_closed'
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_PAYLOAD", "Malformed request body")
		return
	}

	if req.Status != "open" && req.Status != "soft_closed" && req.Status != "hard_closed" {
		response.Error(w, http.StatusBadRequest, "INVALID_STATUS", "Status must be open, soft_closed, or hard_closed")
		return
	}

	// The months of a closed year stay hard-closed; FOR SHARE makes a close in progress finish first.
	tag, err := h.db.Exec(r.Context(), `
		WITH y AS (
			SELECT fy.id FROM fiscal_years fy
			WHERE fy.organization_id = $3 AND fy.status <> 'closed'
			  AND fy.id = (SELECT fiscal_year_id FROM fiscal_periods WHERE id = $2 AND organization_id = $3)
			FOR SHARE
		)
		UPDATE fiscal_periods p SET status = $1 FROM y
		WHERE p.fiscal_year_id = y.id AND p.id = $2 AND p.organization_id = $3
	`, req.Status, periodID, id.OrganizationID)
	if err != nil {
		fiscalYearDBError(w, "update the accounting period", err)
		return
	}
	if tag.RowsAffected() == 0 {
		var exists bool
		if err := h.db.QueryRow(r.Context(), `SELECT EXISTS (SELECT 1 FROM fiscal_periods WHERE id = $1 AND organization_id = $2)`,
			periodID, id.OrganizationID).Scan(&exists); err != nil {
			fiscalYearDBError(w, "read the accounting period", err)
			return
		}
		if exists {
			response.Error(w, http.StatusConflict, "FISCAL_YEAR_CLOSED", "The fiscal year is closed, so its months cannot be changed")
		} else {
			response.Error(w, http.StatusNotFound, "NOT_FOUND", "Accounting period not found")
		}
		return
	}

	response.JSON(w, http.StatusOK, map[string]string{"message": "Period status updated successfully"})
}

// -----------------------------------------------------------------------------
// 9. System Preferences & 4-tier Settings
// -----------------------------------------------------------------------------

func (h *Handler) GetSystemSettings(w http.ResponseWriter, r *http.Request) {
	id, ok := authctx.FromContext(r.Context())
	if !ok || id.OrganizationID == uuid.Nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing organization identity")
		return
	}

	rows, err := h.db.Query(r.Context(), `
		SELECT setting_key, setting_value, data_type, category, is_secret
		FROM system_settings
		WHERE organization_id = $1 AND branch_id IS NULL AND register_id IS NULL
		ORDER BY category ASC, setting_key ASC
	`, id.OrganizationID)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	defer rows.Close()

	type SettingItem struct {
		Key      string          `json:"setting_key"`
		Value    json.RawMessage `json:"setting_value"`
		DataType string          `json:"data_type"`
		Category string          `json:"category"`
		IsSecret bool            `json:"is_secret"`
		HasValue bool            `json:"has_value"`
	}

	settings := []SettingItem{}
	for rows.Next() {
		var s SettingItem
		if err := rows.Scan(&s.Key, &s.Value, &s.DataType, &s.Category, &s.IsSecret); err == nil {
			s.Value, s.HasValue = maskSecretValue(s.IsSecret, s.Value)
			settings = append(settings, s)
		}
	}

	response.JSON(w, http.StatusOK, settings)
}

func (h *Handler) UpdateSystemSettings(w http.ResponseWriter, r *http.Request) {
	id, ok := authctx.FromContext(r.Context())
	if !ok || id.OrganizationID == uuid.Nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing organization identity")
		return
	}

	var req map[string]struct {
		Value    json.RawMessage `json:"value"`
		DataType string          `json:"data_type"`
		Category string          `json:"category"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_PAYLOAD", "Malformed request body")
		return
	}

	secretKeys, err := secretKeySet(r.Context(), h.db, id.OrganizationID)
	if err != nil {
		slog.Error("settings: load secret keys failed", slog.String("error", err.Error()))
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Could not save settings")
		return
	}

	b := &pgx.Batch{}
	queued := 0
	for key, item := range req {
		value, isSecret, keep, serr := prepareSecretWrite(secretKeys, key, item.Value)
		if serr != nil {
			slog.Error("settings: secret write rejected", slog.String("key", key), slog.String("error", serr.Error()))
			if errors.Is(serr, ErrSecretsUnavailable) {
				response.Error(w, http.StatusServiceUnavailable, "SECRETS_UNAVAILABLE", "Secret storage is not configured on the server (APP_KEY)")
			} else {
				response.Error(w, http.StatusBadRequest, "INVALID_SECRET", "Secret settings must be strings")
			}
			return
		}
		if keep {
			continue
		}
		queued++
		dataType := item.DataType
		if dataType == "" {
			dataType = "string"
		}
		category := item.Category
		if category == "" {
			category = "general"
		}

		b.Queue(`
			INSERT INTO system_settings (organization_id, setting_key, setting_value, data_type, category, is_secret)
			VALUES ($1, $2, $3, $4, $5, $6)
			ON CONFLICT (organization_id, COALESCE(branch_id, '00000000-0000-0000-0000-000000000000'::uuid), COALESCE(register_id, '00000000-0000-0000-0000-000000000000'::uuid), setting_key)
			DO UPDATE SET setting_value = EXCLUDED.setting_value, is_secret = system_settings.is_secret OR EXCLUDED.is_secret, updated_at = NOW()
		`, id.OrganizationID, key, value, dataType, category, isSecret)
	}

	br := h.db.SendBatch(r.Context(), b)
	defer br.Close()

	for i := 0; i < queued; i++ {
		if _, err := br.Exec(); err != nil {
			slog.Error("settings: batch write failed", slog.String("error", err.Error()))
			response.Error(w, http.StatusInternalServerError, "BATCH_ERROR", "Could not save settings")
			return
		}
	}

	response.JSON(w, http.StatusOK, map[string]string{"message": "System settings updated successfully"})
}

// -----------------------------------------------------------------------------
// 10. Security Audit Logs
// -----------------------------------------------------------------------------

func (h *Handler) ListAuditLogs(w http.ResponseWriter, r *http.Request) {
	id, ok := authctx.FromContext(r.Context())
	if !ok || id.OrganizationID == uuid.Nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing organization identity")
		return
	}

	rows, err := h.db.Query(r.Context(), `
		SELECT sal.id, COALESCE(u.full_name, 'System'), sal.action, sal.entity_type,
		       COALESCE(sal.entity_id::text, ''), sal.ip_address, sal.created_at
		FROM settings_audit_logs sal
		LEFT JOIN users u ON u.id = sal.user_id
		WHERE sal.organization_id = $1
		ORDER BY sal.created_at DESC
		LIMIT 100
	`, id.OrganizationID)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	defer rows.Close()

	type AuditLogItem struct {
		ID         string    `json:"id"`
		UserName   string    `json:"user_name"`
		Action     string    `json:"action"`
		EntityType string    `json:"entity_type"`
		EntityID   string    `json:"entity_id"`
		IPAddress  *string   `json:"ip_address"`
		CreatedAt  time.Time `json:"created_at"`
	}

	logs := []AuditLogItem{}
	for rows.Next() {
		var l AuditLogItem
		if err := rows.Scan(&l.ID, &l.UserName, &l.Action, &l.EntityType, &l.EntityID, &l.IPAddress, &l.CreatedAt); err == nil {
			logs = append(logs, l)
		}
	}

	response.JSON(w, http.StatusOK, logs)
}
