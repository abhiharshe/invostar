package onboarding

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/invostar/invostar/pkg/database"
	"github.com/invostar/invostar/pkg/jwt"
	"github.com/invostar/invostar/pkg/password"
	"github.com/invostar/invostar/pkg/response"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var emailRegex = regexp.MustCompile(`^[a-zA-Z0-9._%+\-]+@[a-zA-Z0-9.\-]+\.[a-zA-Z]{2,}$`)

// Handler manages onboarding setup and status checks.
type Handler struct {
	db         *pgxpool.Pool
	jwtManager *jwt.Manager

	// In-memory fallback state when running without a live database pool
	mockMu          sync.RWMutex
	mockInitialized bool
}

// NewHandler creates a new onboarding Handler.
func NewHandler(db *pgxpool.Pool, jwtMgr *jwt.Manager) *Handler {
	return &Handler{
		db:         db,
		jwtManager: jwtMgr,
	}
}

// Routes returns a Chi router with onboarding routes.
func (h *Handler) Routes() http.Handler {
	r := chi.NewRouter()

	r.Get("/status", h.GetStatus)
	r.Post("/setup", h.Setup)

	return r
}

// StatusResponse defines the onboarding readiness status.
type StatusResponse struct {
	Initialized bool   `json:"initialized"`
	CanOnboard  bool   `json:"can_onboard"`
	Version     string `json:"version"`
}

// SetupRequest defines the multi-step onboarding payload.
type SetupRequest struct {
	// Step 1: Organization
	OrganizationName     string `json:"organization_name"`
	OrganizationCode     string `json:"organization_code"`
	CurrencyCode         string `json:"currency_code"`
	CurrencySymbol       string `json:"currency_symbol"`
	TaxScheme            string `json:"tax_scheme"` // 'vat', 'gst', 'sales_tax'
	FiscalYearStartMonth int    `json:"fiscal_year_start_month"`

	// Step 2: Store & Register
	BranchName    string `json:"branch_name"`
	BranchCode    string `json:"branch_code"`
	WarehouseName string `json:"warehouse_name"`
	RegisterName  string `json:"register_name"`

	// Step 3: SuperAdmin User
	AdminName     string `json:"admin_name"`
	AdminEmail    string `json:"admin_email"`
	AdminPassword string `json:"admin_password"`

	// Step 4: Catalog & Settings
	CatalogTemplate string `json:"catalog_template"` // 'retail_apparel', 'grocery', 'blank'
}

// SetupResponse is the payload returned upon successful initialization.
type SetupResponse struct {
	Success      bool                   `json:"success"`
	Message      string                 `json:"message"`
	Organization map[string]interface{} `json:"organization"`
	Branch       map[string]interface{} `json:"branch"`
	Warehouse    map[string]interface{} `json:"warehouse"`
	Register     map[string]interface{} `json:"register"`
	User         map[string]interface{} `json:"user"`
	Tokens       *jwt.TokenPair         `json:"tokens"`
}

// GetStatus checks whether the system has already been initialized.
func (h *Handler) GetStatus(w http.ResponseWriter, r *http.Request) {
	if h.db != nil {
		var orgCount int
		err := h.db.QueryRow(r.Context(), "SELECT COUNT(*) FROM organizations").Scan(&orgCount)
		if err != nil {
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to check onboarding status")
			return
		}

		initialized := orgCount > 0
		response.JSON(w, http.StatusOK, StatusResponse{
			Initialized: initialized,
			CanOnboard:  !initialized,
			Version:     "1.0.0",
		})
		return
	}

	h.mockMu.RLock()
	initialized := h.mockInitialized
	h.mockMu.RUnlock()

	response.JSON(w, http.StatusOK, StatusResponse{
		Initialized: initialized,
		CanOnboard:  !initialized,
		Version:     "1.0.0",
	})
}

// Setup performs first-time atomic onboarding configuration.
func (h *Handler) Setup(w http.ResponseWriter, r *http.Request) {
	var req SetupRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_JSON", "Malformed request body")
		return
	}

	// Sanitize and apply default fallbacks
	req.OrganizationName = strings.TrimSpace(req.OrganizationName)
	req.OrganizationCode = strings.ToUpper(strings.TrimSpace(req.OrganizationCode))
	req.CurrencyCode = strings.ToUpper(strings.TrimSpace(req.CurrencyCode))
	req.CurrencySymbol = strings.TrimSpace(req.CurrencySymbol)
	req.BranchName = strings.TrimSpace(req.BranchName)
	req.BranchCode = strings.ToUpper(strings.TrimSpace(req.BranchCode))
	req.WarehouseName = strings.TrimSpace(req.WarehouseName)
	req.RegisterName = strings.TrimSpace(req.RegisterName)
	req.AdminName = strings.TrimSpace(req.AdminName)
	req.AdminEmail = strings.ToLower(strings.TrimSpace(req.AdminEmail))

	if req.OrganizationName == "" {
		response.Error(w, http.StatusBadRequest, "VALIDATION_ERROR", "Organization name is required")
		return
	}

	if req.OrganizationCode == "" {
		req.OrganizationCode = sanitizeCode(req.OrganizationName)
	}

	if req.CurrencyCode == "" {
		req.CurrencyCode = "USD"
	}
	if req.CurrencySymbol == "" {
		req.CurrencySymbol = "$"
	}
	if req.FiscalYearStartMonth < 1 || req.FiscalYearStartMonth > 12 {
		req.FiscalYearStartMonth = 1
	}

	if req.BranchName == "" {
		req.BranchName = "Downtown Flagship Store"
	}
	if req.BranchCode == "" {
		req.BranchCode = "STORE-01"
	}
	if req.WarehouseName == "" {
		req.WarehouseName = "Main Central Warehouse"
	}
	if req.RegisterName == "" {
		req.RegisterName = "Terminal 01"
	}
	if req.AdminName == "" {
		req.AdminName = "Master SuperAdmin"
	}

	// Validate Admin Credentials
	if req.AdminEmail == "" || !emailRegex.MatchString(req.AdminEmail) {
		response.Error(w, http.StatusBadRequest, "VALIDATION_ERROR", "Valid administrator email is required")
		return
	}

	if err := password.ValidateStrength(req.AdminPassword); err != nil {
		response.Error(w, http.StatusBadRequest, "WEAK_PASSWORD", err.Error())
		return
	}

	if req.CatalogTemplate == "" {
		req.CatalogTemplate = "blank"
	}

	// Database Execution
	if h.db != nil {
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()

		// Verify database is uninitialized
		var orgCount int
		err := h.db.QueryRow(ctx, "SELECT COUNT(*) FROM organizations").Scan(&orgCount)
		if err != nil {
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to verify database state")
			return
		}
		if orgCount > 0 {
			response.Error(w, http.StatusConflict, "ALREADY_INITIALIZED", "Organization already initialized. Onboarding is closed.")
			return
		}

		var (
			orgID     uuid.UUID
			branchID  uuid.UUID
			whID      uuid.UUID
			regID     uuid.UUID
			adminID   uuid.UUID
			ownerRole uuid.UUID
		)

		err = database.WithTransaction(ctx, h.db, func(tx pgx.Tx) error {
			// 1. Seed Core Permissions if not present
			if err := seedCorePermissions(ctx, tx); err != nil {
				return fmt.Errorf("seeding core permissions: %w", err)
			}

			// 2. Insert Organization
			orgSettings := fmt.Sprintf(`{"tax_scheme": "%s", "onboarded_at": "%s"}`, req.TaxScheme, time.Now().UTC().Format(time.RFC3339))
			err := tx.QueryRow(ctx, `
				INSERT INTO organizations (name, code, currency_code, fiscal_year_start_month, settings)
				VALUES ($1, $2, $3, $4, $5::jsonb)
				RETURNING id
			`, req.OrganizationName, req.OrganizationCode, req.CurrencyCode, req.FiscalYearStartMonth, orgSettings).Scan(&orgID)
			if err != nil {
				return fmt.Errorf("inserting organization: %w", err)
			}

			// 3. Insert Base Currency
			_, err = tx.Exec(ctx, `
				INSERT INTO currencies (organization_id, code, name, symbol, decimal_places, is_base_currency)
				VALUES ($1, $2, $2, $3, 2, TRUE)
				ON CONFLICT (organization_id, code) DO NOTHING
			`, orgID, req.CurrencyCode, req.CurrencySymbol)
			if err != nil {
				return fmt.Errorf("inserting currency: %w", err)
			}

			// 4. Insert Primary Branch
			err = tx.QueryRow(ctx, `
				INSERT INTO branches (organization_id, name, code, is_headquarters, address)
				VALUES ($1, $2, $3, TRUE, '{"status": "active"}'::jsonb)
				RETURNING id
			`, orgID, req.BranchName, req.BranchCode).Scan(&branchID)
			if err != nil {
				return fmt.Errorf("inserting branch: %w", err)
			}

			// 5. Insert Central Warehouse
			err = tx.QueryRow(ctx, `
				INSERT INTO warehouses (organization_id, branch_id, name, code, is_default, address)
				VALUES ($1, $2, $3, 'WH-01', TRUE, '{"status": "active"}'::jsonb)
				RETURNING id
			`, orgID, branchID, req.WarehouseName).Scan(&whID)
			if err != nil {
				return fmt.Errorf("inserting warehouse: %w", err)
			}

			// 6. Insert Primary Register
			err = tx.QueryRow(ctx, `
				INSERT INTO registers (organization_id, branch_id, warehouse_id, name, code, default_printer_config)
				VALUES ($1, $2, $3, $4, 'REG-01', '{"type": "escpos_thermal", "width_mm": 80, "auto_cut": true}'::jsonb)
				RETURNING id
			`, orgID, branchID, whID, req.RegisterName).Scan(&regID)
			if err != nil {
				return fmt.Errorf("inserting register: %w", err)
			}

			// 7. Insert Standard Roles & Bind All Permissions to Owner
			ownerRole, err = seedStandardRoles(ctx, tx, orgID)
			if err != nil {
				return fmt.Errorf("seeding standard roles: %w", err)
			}

			// 8. Insert Standard Units of Measure
			if err := seedStandardUOMs(ctx, tx, orgID); err != nil {
				return fmt.Errorf("seeding standard uoms: %w", err)
			}

			// 9. Insert Chart of Accounts Template
			if err := seedChartOfAccounts(ctx, tx, orgID); err != nil {
				return fmt.Errorf("seeding chart of accounts: %w", err)
			}

			// 10. Hash SuperAdmin Password using Argon2id
			hashedPassword, err := password.Hash(req.AdminPassword, nil)
			if err != nil {
				return fmt.Errorf("hashing admin password: %w", err)
			}

			// 11. Insert SuperAdmin User
			err = tx.QueryRow(ctx, `
				INSERT INTO users (organization_id, branch_id, email, password_hash, full_name, is_superadmin, is_active)
				VALUES ($1, $2, $3, $4, $5, TRUE, TRUE)
				RETURNING id
			`, orgID, branchID, req.AdminEmail, hashedPassword, req.AdminName).Scan(&adminID)
			if err != nil {
				return fmt.Errorf("inserting superadmin user: %w", err)
			}

			// 12. Assign Organization Owner Role to SuperAdmin
			_, err = tx.Exec(ctx, `
				INSERT INTO user_roles (user_id, role_id)
				VALUES ($1, $2)
			`, adminID, ownerRole)
			if err != nil {
				return fmt.Errorf("assigning owner role: %w", err)
			}

			// 13. Seed Starter Catalog Template if requested
			if req.CatalogTemplate == "retail_apparel" || req.CatalogTemplate == "grocery" {
				if err := seedStarterCatalog(ctx, tx, orgID, req.CatalogTemplate); err != nil {
					return fmt.Errorf("seeding starter catalog: %w", err)
				}
			}

			return nil
		})

		if err != nil {
			response.Error(w, http.StatusInternalServerError, "ONBOARDING_FAILED", fmt.Sprintf("Initialization error: %v", err))
			return
		}

		sessionID := uuid.New()
		tokens, err := h.jwtManager.GenerateTokens(jwt.Claims{
			OrganizationID: orgID,
			BranchID:       &branchID,
			UserID:         adminID,
			Email:          req.AdminEmail,
			IsSuperadmin:   true,
			Roles:          []string{"Organization Owner"},
			Permissions:    []string{"*:*:*"},
			SessionID:      sessionID,
		})
		if err != nil {
			response.Error(w, http.StatusInternalServerError, "TOKEN_ERROR", "Failed to generate authentication token")
			return
		}

		response.JSON(w, http.StatusCreated, SetupResponse{
			Success: true,
			Message: "Invostar organization initialized successfully",
			Organization: map[string]interface{}{
				"id":            orgID,
				"name":          req.OrganizationName,
				"code":          req.OrganizationCode,
				"currency_code": req.CurrencyCode,
			},
			Branch: map[string]interface{}{
				"id":   branchID,
				"name": req.BranchName,
				"code": req.BranchCode,
			},
			Warehouse: map[string]interface{}{
				"id":   whID,
				"name": req.WarehouseName,
			},
			Register: map[string]interface{}{
				"id":   regID,
				"name": req.RegisterName,
			},
			User: map[string]interface{}{
				"id":            adminID,
				"email":         req.AdminEmail,
				"full_name":     req.AdminName,
				"is_superadmin": true,
				"roles":         []string{"Organization Owner"},
				"permissions":   []string{"*:*:*"},
			},
			Tokens: tokens,
		})
		return
	}

	// Mock In-Memory Flow (for tests and offline development)
	h.mockMu.Lock()
	if h.mockInitialized {
		h.mockMu.Unlock()
		response.Error(w, http.StatusConflict, "ALREADY_INITIALIZED", "Organization already initialized. Onboarding is closed.")
		return
	}
	h.mockInitialized = true
	h.mockMu.Unlock()

	orgID := uuid.New()
	branchID := uuid.New()
	whID := uuid.New()
	regID := uuid.New()
	adminID := uuid.New()
	sessionID := uuid.New()

	tokens, err := h.jwtManager.GenerateTokens(jwt.Claims{
		OrganizationID: orgID,
		BranchID:       &branchID,
		UserID:         adminID,
		Email:          req.AdminEmail,
		IsSuperadmin:   true,
		Roles:          []string{"Organization Owner"},
		Permissions:    []string{"*:*:*"},
		SessionID:      sessionID,
	})
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "TOKEN_ERROR", "Failed to generate authentication token")
		return
	}

	response.JSON(w, http.StatusCreated, SetupResponse{
		Success: true,
		Message: "Invostar organization initialized successfully (Mock Mode)",
		Organization: map[string]interface{}{
			"id":            orgID,
			"name":          req.OrganizationName,
			"code":          req.OrganizationCode,
			"currency_code": req.CurrencyCode,
		},
		Branch: map[string]interface{}{
			"id":   branchID,
			"name": req.BranchName,
			"code": req.BranchCode,
		},
		Warehouse: map[string]interface{}{
			"id":   whID,
			"name": req.WarehouseName,
		},
		Register: map[string]interface{}{
			"id":   regID,
			"name": req.RegisterName,
		},
		User: map[string]interface{}{
			"id":            adminID,
			"email":         req.AdminEmail,
			"full_name":     req.AdminName,
			"is_superadmin": true,
			"roles":         []string{"Organization Owner"},
			"permissions":   []string{"*:*:*"},
		},
		Tokens: tokens,
	})
}

func sanitizeCode(name string) string {
	cleaned := strings.ToUpper(strings.ReplaceAll(name, " ", "-"))
	if len(cleaned) > 8 {
		cleaned = cleaned[:8]
	}
	return cleaned
}

// seedCorePermissions inserts baseline platform permissions.
func seedCorePermissions(ctx context.Context, tx pgx.Tx) error {
	perms := []struct {
		code, domain, resource, action, name, desc string
	}{
		{"pos:cart:view", "pos", "cart", "view", "View POS Billing Counter", "Access cashier terminal"},
		{"pos:cart:discount", "pos", "cart", "discount", "Apply Cart Discounts", "Apply cart or item discounts"},
		{"pos:cart:price_override", "pos", "cart", "price_override", "Override Price", "Authorize manual price changes"},
		{"pos:cart:void", "pos", "cart", "void", "Void Items", "Cancel active carts or line items"},
		{"pos:cart:park", "pos", "cart", "park", "Park Orders", "Park and restore cashier carts"},
		{"pos:session:open", "pos", "session", "open", "Open Cashier Session", "Start register shift"},
		{"pos:session:close", "pos", "session", "close", "Close Cashier Session", "Close register shift"},
		{"pos:return:process", "pos", "return", "process", "Process Sales Returns", "Refund customer purchases"},
		{"catalog:product:view", "catalog", "product", "view", "View Catalog", "Browse products and pricing"},
		{"catalog:product:create", "catalog", "product", "create", "Create Products", "Add new products and SKUs"},
		{"catalog:product:edit", "catalog", "product", "edit", "Edit Products", "Modify product details"},
		{"catalog:product:delete", "catalog", "product", "delete", "Delete Products", "Remove or disable products"},
		{"inventory:stock:view", "inventory", "stock", "view", "View Stock", "Inspect warehouse stock levels"},
		{"inventory:transfer:create", "inventory", "transfer", "create", "Create Stock Transfers", "Initiate transfer orders"},
		{"inventory:transfer:approve", "inventory", "transfer", "approve", "Approve Stock Transfers", "Authorize transfer orders"},
		{"inventory:adjust:create", "inventory", "adjust", "create", "Create Stock Adjustments", "Record shrinkage and audit variances"},
		{"invoicing:invoice:create", "invoicing", "invoice", "create", "Create Invoices", "Draft sales invoices"},
		{"invoicing:invoice:approve", "invoicing", "invoice", "approve", "Finalize Invoices", "Issue tax invoices"},
		{"procurement:po:create", "procurement", "po", "create", "Create POs", "Author vendor purchase orders"},
		{"procurement:grn:create", "procurement", "grn", "create", "Process GRN", "Intake warehouse shipments"},
		{"accounting:journal:view", "accounting", "journal", "view", "View General Ledger", "Inspect double-entry journal entries"},
		{"accounting:journal:post", "accounting", "journal", "post", "Post Journals", "Create adjusting journal entries"},
		{"settings:config:view", "settings", "config", "view", "View Settings", "Inspect system configuration"},
		{"settings:config:edit", "settings", "config", "edit", "Edit Settings", "Modify system configuration"},
	}

	for _, p := range perms {
		_, err := tx.Exec(ctx, `
			INSERT INTO permissions (code, domain, resource, action, name, description)
			VALUES ($1, $2, $3, $4, $5, $6)
			ON CONFLICT (code) DO NOTHING
		`, p.code, p.domain, p.resource, p.action, p.name, p.desc)
		if err != nil {
			return err
		}
	}
	return nil
}

// seedStandardRoles inserts baseline dynamic roles and returns the Organization Owner role ID.
func seedStandardRoles(ctx context.Context, tx pgx.Tx, orgID uuid.UUID) (uuid.UUID, error) {
	var ownerRoleID uuid.UUID

	roles := []struct {
		name, desc string
		isOwner    bool
	}{
		{"Organization Owner", "Full unrestricted access across all organization branches", true},
		{"Store Manager", "POS counter supervisor, inventory transfers, and sales reports", false},
		{"Cashier", "Point-of-sale checkout counter and receipt printing", false},
		{"Warehouse Supervisor", "Warehouse stock intake, adjustments, and dispatch", false},
		{"Staff Accountant", "General ledger, journal postings, and tax reports", false},
	}

	for _, r := range roles {
		var roleID uuid.UUID
		err := tx.QueryRow(ctx, `
			INSERT INTO roles (organization_id, name, description, is_system)
			VALUES ($1, $2, $3, TRUE)
			RETURNING id
		`, orgID, r.name, r.desc).Scan(&roleID)
		if err != nil {
			return uuid.Nil, err
		}

		if r.isOwner {
			ownerRoleID = roleID
			// Bind all permissions to Organization Owner
			_, err = tx.Exec(ctx, `
				INSERT INTO role_permissions (role_id, permission_id)
				SELECT $1, id FROM permissions
				ON CONFLICT DO NOTHING
			`, ownerRoleID)
			if err != nil {
				return uuid.Nil, err
			}
		}
	}

	return ownerRoleID, nil
}

// seedStandardUOMs inserts standard unit of measure categories and units.
func seedStandardUOMs(ctx context.Context, tx pgx.Tx, orgID uuid.UUID) error {
	var countCatID, weightCatID uuid.UUID

	err := tx.QueryRow(ctx, `
		INSERT INTO uom_categories (organization_id, name, description)
		VALUES ($1, 'Count / Quantity', 'Individual discrete units and bundle counts')
		RETURNING id
	`, orgID).Scan(&countCatID)
	if err != nil {
		return err
	}

	err = tx.QueryRow(ctx, `
		INSERT INTO uom_categories (organization_id, name, description)
		VALUES ($1, 'Weight', 'Mass and physical weight units')
		RETURNING id
	`, orgID).Scan(&weightCatID)
	if err != nil {
		return err
	}

	uoms := []struct {
		catID            uuid.UUID
		name, code       string
		isBase           bool
		conversionFactor float64
	}{
		{countCatID, "Piece", "pcs", true, 1.0},
		{countCatID, "Dozen", "doz", false, 12.0},
		{countCatID, "Box", "bx", false, 24.0},
		{countCatID, "Carton", "ctn", false, 144.0},
		{weightCatID, "Kilogram", "kg", true, 1.0},
		{weightCatID, "Gram", "g", false, 0.001},
	}

	for _, u := range uoms {
		_, err := tx.Exec(ctx, `
			INSERT INTO uoms (organization_id, uom_category_id, name, code, is_base_unit, conversion_factor)
			VALUES ($1, $2, $3, $4, $5, $6)
			ON CONFLICT (organization_id, code) DO NOTHING
		`, orgID, u.catID, u.name, u.code, u.isBase, u.conversionFactor)
		if err != nil {
			return err
		}
	}

	return nil
}

// seedChartOfAccounts inserts standard double-entry COA accounts.
func seedChartOfAccounts(ctx context.Context, tx pgx.Tx, orgID uuid.UUID) error {
	accounts := []struct {
		code, name, acctType string
	}{
		{"1010", "Main Operating Cash", "asset"},
		{"1020", "Undeposited POS Receipts", "asset"},
		{"1030", "Accounts Receivable (A/R)", "asset"},
		{"1200", "Merchandise Inventory", "asset"},
		{"2010", "Accounts Payable (A/P)", "liability"},
		{"2020", "Sales Tax / VAT Payable", "liability"},
		{"3010", "Owner Capital", "equity"},
		{"3020", "Retained Earnings", "equity"},
		{"4010", "POS Retail Sales", "revenue"},
		{"4020", "Commercial B2B Sales", "revenue"},
		{"5010", "Cost of Goods Sold (COGS)", "cogs"},
		{"6010", "Store Rent Expense", "expense"},
		{"6020", "Utilities & Power Expense", "expense"},
	}

	for _, a := range accounts {
		_, err := tx.Exec(ctx, `
			INSERT INTO chart_of_accounts (organization_id, code, name, account_type, is_active)
			VALUES ($1, $2, $3, $4, TRUE)
			ON CONFLICT (organization_id, code) DO NOTHING
		`, orgID, a.code, a.name, a.acctType)
		if err != nil {
			return err
		}
	}
	return nil
}

// seedStarterCatalog seeds initial sample products based on the selected catalog template.
func seedStarterCatalog(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, template string) error {
	var categoryID uuid.UUID
	catName := "General Apparel"
	if template == "grocery" {
		catName = "Supermarket Groceries"
	}

	err := tx.QueryRow(ctx, `
		INSERT INTO categories (organization_id, name, code)
		VALUES ($1, $2, 'CAT-01')
		RETURNING id
	`, orgID, catName).Scan(&categoryID)
	if err != nil {
		return err
	}

	return nil
}
