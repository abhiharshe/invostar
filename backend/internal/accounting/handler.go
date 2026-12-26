package accounting

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/invostar/invostar/pkg/authctx"
	"github.com/invostar/invostar/pkg/rbac"
	"github.com/invostar/invostar/pkg/response"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
)

func getOrganizationID(r *http.Request) uuid.UUID {
	if id, ok := authctx.FromContext(r.Context()); ok && id.OrganizationID != uuid.Nil {
		return id.OrganizationID
	}
	// No identity: never default to a real tenant. Routers reject such requests earlier
	// (authctx.RequireOrganization); uuid.Nil matches no row.
	return uuid.Nil
}

type PostJournalEntryRequest struct {
	EntryDate     time.Time                `json:"entry_date"`
	ReferenceType string                   `json:"reference_type"`
	ReferenceID   *uuid.UUID               `json:"reference_id,omitempty"`
	Narration     string                   `json:"narration"`
	Lines         []PostJournalLineRequest `json:"lines"`
}

type PostJournalLineRequest struct {
	AccountID     uuid.UUID       `json:"account_id"`
	AccountNumber string          `json:"account_number"`
	AccountName   string          `json:"account_name"`
	Debit         decimal.Decimal `json:"debit"`
	Credit        decimal.Decimal `json:"credit"`
}

type ReverseEntryRequest struct {
	Reason string `json:"reason"`
	// EntryDate optionally dates the reversal; zero means today (UTC). The period lock applies.
	EntryDate time.Time `json:"entry_date"`
}

// postOptionsFor lets callers holding accounting:period:lock (or superadmins) post into
// soft-closed periods. Hard-closed periods and closed years are never overridable.
func postOptionsFor(r *http.Request) PostOptions {
	return PostOptions{AllowSoftClosed: authctx.HasPermission(r.Context(), PermPeriodLock)}
}

// Handler handles HTTP requests for double-entry accounting.
type Handler struct {
	db             *pgxpool.Pool
	authMiddleware func(http.Handler) http.Handler
	service        *Service
	mockMu         sync.RWMutex
	mockAccounts   map[string]*Account
	mockEntries    map[string]*JournalEntry
	mockYears      map[string]*FiscalYear
	mockAssets     map[string]*FixedAsset
}

// NewHandler constructs an accounting handler.
func NewHandler(db *pgxpool.Pool, authMiddleware ...func(http.Handler) http.Handler) *Handler {
	var mw func(http.Handler) http.Handler
	if len(authMiddleware) > 0 {
		mw = authMiddleware[0]
	}
	h := &Handler{
		db:             db,
		authMiddleware: mw,
		service:        NewService(),
		mockAccounts:   make(map[string]*Account),
		mockEntries:    make(map[string]*JournalEntry),
		mockYears:      make(map[string]*FiscalYear),
		mockAssets:     make(map[string]*FixedAsset),
	}
	h.seedDefaultCOA()
	return h
}

func (h *Handler) seedDefaultCOA() {
	orgID := uuid.MustParse("00000000-0000-0000-0000-000000000001")

	// Standard COA Blueprint
	chart := []Account{
		{ID: uuid.MustParse("a1000000-0000-0000-0000-000000001010"), OrganizationID: orgID, AccountNumber: "1010", Name: "Cash on Hand / Register Drawer", AccountType: TypeAsset, CurrentBalance: decimal.NewFromFloat(15000.00), IsActive: true},
		{ID: uuid.MustParse("a1000000-0000-0000-0000-000000001020"), OrganizationID: orgID, AccountNumber: "1020", Name: "Operating Bank Account (Chase)", AccountType: TypeAsset, CurrentBalance: decimal.NewFromFloat(85000.00), IsActive: true},
		{ID: uuid.MustParse("a1000000-0000-0000-0000-000000001030"), OrganizationID: orgID, AccountNumber: "1030", Name: "Accounts Receivable (B2B Trade Debtors)", AccountType: TypeAsset, CurrentBalance: decimal.NewFromFloat(32400.00), IsActive: true},
		{ID: uuid.MustParse("a1000000-0000-0000-0000-000000001040"), OrganizationID: orgID, AccountNumber: "1040", Name: "Inventory Asset (Merchandise)", AccountType: TypeAsset, CurrentBalance: decimal.NewFromFloat(65000.00), IsActive: true},
		{ID: uuid.MustParse("a1000000-0000-0000-0000-000000001510"), OrganizationID: orgID, AccountNumber: "1510", Name: "POS Hardware & Registers", AccountType: TypeAsset, CurrentBalance: decimal.NewFromFloat(12000.00), IsActive: true},
		{ID: uuid.MustParse("a1000000-0000-0000-0000-000000001590"), OrganizationID: orgID, AccountNumber: "1590", Name: "Accumulated Depreciation", AccountType: TypeAsset, CurrentBalance: decimal.NewFromFloat(-2400.00), IsActive: true},

		{ID: uuid.MustParse("a1000000-0000-0000-0000-000000002010"), OrganizationID: orgID, AccountNumber: "2010", Name: "Accounts Payable (Trade Creditors)", AccountType: TypeLiability, CurrentBalance: decimal.NewFromFloat(28000.00), IsActive: true},
		{ID: uuid.MustParse("a1000000-0000-0000-0000-000000002020"), OrganizationID: orgID, AccountNumber: "2020", Name: "Tax Output Payable (VAT / GST)", AccountType: TypeLiability, CurrentBalance: decimal.NewFromFloat(9400.00), IsActive: true},
		{ID: uuid.MustParse("a1000000-0000-0000-0000-000000002030"), OrganizationID: orgID, AccountNumber: "2030", Name: "Unearned Revenue / Customer Deposits", AccountType: TypeLiability, CurrentBalance: decimal.NewFromFloat(4500.00), IsActive: true},

		{ID: uuid.MustParse("a1000000-0000-0000-0000-000000003010"), OrganizationID: orgID, AccountNumber: "3010", Name: "Owner Equity / Common Stock", AccountType: TypeEquity, CurrentBalance: decimal.NewFromFloat(100000.00), IsActive: true},
		{ID: uuid.MustParse("a1000000-0000-0000-0000-000000003020"), OrganizationID: orgID, AccountNumber: "3020", Name: "Retained Earnings", AccountType: TypeEquity, CurrentBalance: decimal.NewFromFloat(45100.00), IsActive: true},

		{ID: uuid.MustParse("a1000000-0000-0000-0000-000000004010"), OrganizationID: orgID, AccountNumber: "4010", Name: "Sales Revenue (Retail POS & B2B)", AccountType: TypeRevenue, CurrentBalance: decimal.NewFromFloat(125000.00), IsActive: true},
		{ID: uuid.MustParse("a1000000-0000-0000-0000-000000005010"), OrganizationID: orgID, AccountNumber: "5010", Name: "Cost of Goods Sold (COGS)", AccountType: TypeExpense, CurrentBalance: decimal.NewFromFloat(68000.00), IsActive: true},
		{ID: uuid.MustParse("a1000000-0000-0000-0000-000000006010"), OrganizationID: orgID, AccountNumber: "6010", Name: "Store Facility Lease & Rent", AccountType: TypeExpense, CurrentBalance: decimal.NewFromFloat(12000.00), IsActive: true},
		{ID: uuid.MustParse("a1000000-0000-0000-0000-000000006050"), OrganizationID: orgID, AccountNumber: "6050", Name: "Depreciation Expense", AccountType: TypeExpense, CurrentBalance: decimal.NewFromFloat(2400.00), IsActive: true},
	}

	for _, a := range chart {
		h.mockAccounts[a.AccountNumber] = &a
	}

	// Seed Sample Journal Entry
	jID := uuid.MustParse("b1000000-0000-0000-0000-000000000001")
	h.mockEntries[jID.String()] = &JournalEntry{
		ID:             jID,
		OrganizationID: orgID,
		EntryNumber:    "JRN-2026-0001",
		EntryDate:      time.Now().AddDate(0, 0, -2),
		ReferenceType:  "pos_order",
		ReferenceID:    uuid.New(),
		Narration:      "Daily POS register checkout settlement for REG-01",
		TotalDebit:     decimal.NewFromFloat(550.00),
		TotalCredit:    decimal.NewFromFloat(550.00),
		CreatedAt:      time.Now().AddDate(0, 0, -2),
		Lines: []JournalLine{
			{ID: uuid.New(), EntryID: jID, AccountID: h.mockAccounts["1010"].ID, AccountNumber: "1010", AccountName: "Cash on Hand", Debit: decimal.NewFromFloat(550.00), Credit: decimal.Zero},
			{ID: uuid.New(), EntryID: jID, AccountID: h.mockAccounts["4010"].ID, AccountNumber: "4010", AccountName: "Sales Revenue", Debit: decimal.Zero, Credit: decimal.NewFromFloat(500.00)},
			{ID: uuid.New(), EntryID: jID, AccountID: h.mockAccounts["2020"].ID, AccountNumber: "2020", AccountName: "Tax Output Payable", Debit: decimal.Zero, Credit: decimal.NewFromFloat(50.00)},
		},
	}

	// Seed Fiscal Year
	fyID := uuid.MustParse("c1000000-0000-0000-0000-000000000001")
	h.mockYears[fyID.String()] = &FiscalYear{
		ID:             fyID,
		OrganizationID: orgID,
		Name:           "Fiscal Year 2026",
		Code:           "FY-2026",
		StartDate:      time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		EndDate:        time.Date(2026, 12, 31, 23, 59, 59, 0, time.UTC),
		Status:         "open",
		IsCurrent:      true,
	}

	// Seed Fixed Asset
	faID := uuid.MustParse("d1000000-0000-0000-0000-000000000001")
	h.mockAssets[faID.String()] = &FixedAsset{
		ID:               faID,
		OrganizationID:   orgID,
		AssetCode:        "AST-POS-01",
		Name:             "Epson OmniLink Thermal POS Station & Touch Display",
		Category:         "pos_hardware",
		PurchaseDate:     time.Date(2025, 1, 15, 0, 0, 0, 0, time.UTC),
		PurchaseCost:     decimal.NewFromFloat(3600.00),
		SalvageValue:     decimal.NewFromFloat(360.00),
		UsefulLifeMonths: 36,
		AccumulatedDepr:  decimal.NewFromFloat(1080.00),
		CurrentBookValue: decimal.NewFromFloat(2520.00),
		Status:           "active",
	}
}

// Routes mounts accounting endpoints.
func (h *Handler) Routes() chi.Router {
	r := chi.NewRouter()

	if h.authMiddleware != nil {
		r.Use(h.authMiddleware)
	}
	r.Use(authctx.RequireOrganization)

	need := rbac.RequirePermission

	r.With(need(rbac.AccountingJournalView)).Get("/accounts", h.ListAccounts)
	r.With(need(rbac.AccountingAccountManage)).Post("/accounts", h.CreateAccount)

	r.With(need(rbac.AccountingJournalView)).Get("/journal-entries", h.ListJournalEntries)
	r.With(need(rbac.AccountingJournalPost)).Post("/journal-entries", h.PostJournalEntry)
	r.With(need(rbac.AccountingJournalPost)).Post("/journal-entries/{id}/reverse", h.ReverseJournalEntry)

	r.With(need(rbac.AccountingReportFinancial)).Get("/trial-balance", h.GetTrialBalance)

	r.With(need(rbac.AccountingJournalView)).Get("/fiscal-years", h.ListFiscalYears)
	r.With(need(rbac.AccountingFiscalYearManage)).Post("/fiscal-years/{id}/close", h.CloseFiscalYear)

	r.With(need(rbac.AccountingAssetView)).Get("/fixed-assets", h.ListFixedAssets)
	r.With(need(rbac.AccountingAssetManage)).Post("/fixed-assets", h.CreateFixedAsset)
	r.With(need(rbac.AccountingAssetManage)).Post("/fixed-assets/{id}/depreciate", h.DepreciateFixedAsset)
	r.With(need(rbac.AccountingAssetManage)).Post("/fixed-assets/{id}/dispose", h.DisposeFixedAsset)

	return r
}

// ListAccounts returns the full Chart of Accounts.
func (h *Handler) ListAccounts(w http.ResponseWriter, r *http.Request) {
	if h.db != nil {
		orgID := getOrganizationID(r)
		ctx := r.Context()

		rows, err := h.db.Query(ctx, `
			SELECT a.id, a.organization_id, a.account_number, a.name, a.account_type,
			       a.parent_account_id, a.is_active,
			       COALESCE(
			           CASE 
			               WHEN a.account_type IN ('asset', 'expense') THEN SUM(jl.debit - jl.credit)
			               ELSE SUM(jl.credit - jl.debit)
			           END, 0.00
			       ) as current_balance
			FROM accounts a
			LEFT JOIN journal_lines jl ON jl.account_id = a.id
			WHERE a.organization_id = $1
			GROUP BY a.id, a.organization_id, a.account_number, a.name, a.account_type, a.parent_account_id, a.is_active
			ORDER BY a.account_number ASC
		`, orgID)
		if err != nil {
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to query accounts")
			return
		}
		defer rows.Close()

		list := make([]*Account, 0)
		for rows.Next() {
			var a Account
			if err := rows.Scan(
				&a.ID, &a.OrganizationID, &a.AccountNumber, &a.Name, &a.AccountType,
				&a.ParentID, &a.IsActive, &a.CurrentBalance,
			); err == nil {
				list = append(list, &a)
			}
		}
		response.JSON(w, http.StatusOK, list)
		return
	}

	h.mockMu.RLock()
	defer h.mockMu.RUnlock()

	list := make([]*Account, 0, len(h.mockAccounts))
	for _, a := range h.mockAccounts {
		list = append(list, a)
	}

	response.JSON(w, http.StatusOK, list)
}

// CreateAccount adds a new account to the ledger.
func (h *Handler) CreateAccount(w http.ResponseWriter, r *http.Request) {
	var a Account
	if err := json.NewDecoder(r.Body).Decode(&a); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_JSON", "Malformed request body")
		return
	}

	if h.db != nil {
		orgID := getOrganizationID(r)
		ctx := r.Context()

		if a.ID == uuid.Nil {
			a.ID = uuid.New()
		}
		a.OrganizationID = orgID
		a.IsActive = true
		a.CurrentBalance = decimal.Zero

		_, err := h.db.Exec(ctx, `
			INSERT INTO accounts (id, organization_id, account_number, name, account_type, parent_account_id, is_active)
			VALUES ($1, $2, $3, $4, $5, $6, $7)
		`, a.ID, orgID, a.AccountNumber, a.Name, a.AccountType, a.ParentID, a.IsActive)
		if err != nil {
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", fmt.Sprintf("Failed to create account: %v", err))
			return
		}

		response.JSON(w, http.StatusCreated, a)
		return
	}

	a.ID = uuid.New()
	a.OrganizationID = uuid.MustParse("00000000-0000-0000-0000-000000000001")
	a.IsActive = true
	a.CurrentBalance = decimal.Zero

	h.mockMu.Lock()
	h.mockAccounts[a.AccountNumber] = &a
	h.mockMu.Unlock()

	response.JSON(w, http.StatusCreated, a)
}

// ListJournalEntries returns all posted journal entries.
func (h *Handler) ListJournalEntries(w http.ResponseWriter, r *http.Request) {
	if h.db != nil {
		orgID := getOrganizationID(r)
		ctx := r.Context()

		rows, err := h.db.Query(ctx, `
			SELECT je.id, je.organization_id, je.entry_number, je.entry_date, je.reference_type,
			       je.reference_id, COALESCE(je.narration, ''), je.created_at
			FROM journal_entries je
			WHERE je.organization_id = $1
			ORDER BY je.entry_date DESC, je.created_at DESC
		`, orgID)
		if err != nil {
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to query journal entries")
			return
		}
		defer rows.Close()

		entries := make([]*JournalEntry, 0)
		for rows.Next() {
			var je JournalEntry
			if err := rows.Scan(
				&je.ID, &je.OrganizationID, &je.EntryNumber, &je.EntryDate, &je.ReferenceType,
				&je.ReferenceID, &je.Narration, &je.CreatedAt,
			); err == nil {
				entries = append(entries, &je)
			}
		}
		rows.Close()

		for i := range entries {
			lRows, err := h.db.Query(ctx, `
				SELECT jl.id, jl.journal_entry_id, jl.account_id, COALESCE(a.account_number, ''),
				       COALESCE(a.name, ''), jl.debit, jl.credit
				FROM journal_lines jl
				JOIN accounts a ON a.id = jl.account_id
				WHERE jl.journal_entry_id = $1
				ORDER BY jl.debit DESC, jl.credit DESC
			`, entries[i].ID)
			if err == nil {
				lines := make([]JournalLine, 0)
				totDebit := decimal.Zero
				totCredit := decimal.Zero
				for lRows.Next() {
					var l JournalLine
					if err := lRows.Scan(&l.ID, &l.EntryID, &l.AccountID, &l.AccountNumber, &l.AccountName, &l.Debit, &l.Credit); err == nil {
						totDebit = totDebit.Add(l.Debit)
						totCredit = totCredit.Add(l.Credit)
						lines = append(lines, l)
					}
				}
				lRows.Close()
				entries[i].Lines = lines
				entries[i].TotalDebit = totDebit
				entries[i].TotalCredit = totCredit
			}
		}

		response.JSON(w, http.StatusOK, entries)
		return
	}

	h.mockMu.RLock()
	defer h.mockMu.RUnlock()

	list := make([]*JournalEntry, 0, len(h.mockEntries))
	for _, e := range h.mockEntries {
		list = append(list, e)
	}

	response.JSON(w, http.StatusOK, list)
}

// PostJournalEntry validates and posts an immutable, balanced journal entry.
func (h *Handler) PostJournalEntry(w http.ResponseWriter, r *http.Request) {
	var req PostJournalEntryRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_JSON", "Malformed request body")
		return
	}

	entryID := uuid.New()
	lines := make([]JournalLine, len(req.Lines))

	for i, l := range req.Lines {
		lines[i] = JournalLine{
			ID:            uuid.New(),
			EntryID:       entryID,
			AccountID:     l.AccountID,
			AccountNumber: l.AccountNumber,
			AccountName:   l.AccountName,
			Debit:         l.Debit,
			Credit:        l.Credit,
		}
	}

	// Validate double-entry equality
	totalDebit, totalCredit, err := h.service.ValidateBalanced(lines)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "UNBALANCED_ENTRY", err.Error())
		return
	}

	entryDate := req.EntryDate
	if entryDate.IsZero() {
		entryDate = time.Now().UTC()
	}

	refID := uuid.New()
	if req.ReferenceID != nil && *req.ReferenceID != uuid.Nil {
		refID = *req.ReferenceID
	}

	refType := req.ReferenceType
	if refType == refTypeYearEndClose {
		response.Error(w, http.StatusUnprocessableEntity, "REFERENCE_TYPE_RESERVED", "Year-end closing entries are created by closing the fiscal year")
		return
	}
	if refType == "" {
		refType = "manual"
	}

	if h.db != nil {
		orgID := getOrganizationID(r)
		ctx := r.Context()

		tx, err := h.db.Begin(ctx)
		if err != nil {
			response.Error(w, http.StatusInternalServerError, "TX_ERROR", "Failed to start transaction")
			return
		}
		defer tx.Rollback(ctx)

		// Resolve account IDs if not supplied in req.Lines
		for i := range lines {
			if lines[i].AccountID == uuid.Nil && lines[i].AccountNumber != "" {
				accID, aErr := h.service.GetAccountID(ctx, tx, orgID, lines[i].AccountNumber)
				if aErr == nil {
					lines[i].AccountID = accID
				}
			}
		}

		entry, err := h.service.PostJournalEntryAtTx(ctx, tx, orgID, refType, refID, req.Narration, nil, lines, entryDate, postOptionsFor(r))
		if err != nil {
			if errors.Is(err, ErrPeriodClosed) {
				response.Error(w, http.StatusConflict, "PERIOD_CLOSED", err.Error())
				return
			}
			response.Error(w, http.StatusBadRequest, "POST_FAILED", err.Error())
			return
		}

		if err := tx.Commit(ctx); err != nil {
			response.Error(w, http.StatusInternalServerError, "COMMIT_ERROR", "Failed to commit journal entry")
			return
		}

		response.JSON(w, http.StatusCreated, entry)
		return
	}

	entry := &JournalEntry{
		ID:             entryID,
		OrganizationID: uuid.MustParse("00000000-0000-0000-0000-000000000001"),
		EntryNumber:    fmt.Sprintf("JRN-%s-%04d", time.Now().Format("20060102"), len(h.mockEntries)+1),
		EntryDate:      entryDate,
		ReferenceType:  refType,
		ReferenceID:    refID,
		Narration:      req.Narration,
		TotalDebit:     totalDebit,
		TotalCredit:    totalCredit,
		Lines:          lines,
		CreatedAt:      time.Now().UTC(),
	}

	h.mockMu.Lock()
	h.mockEntries[entry.ID.String()] = entry

	// Update account balances
	for _, l := range lines {
		if acc, found := h.mockAccounts[l.AccountNumber]; found {
			if acc.AccountType == TypeAsset || acc.AccountType == TypeExpense {
				acc.CurrentBalance = acc.CurrentBalance.Add(l.Debit).Sub(l.Credit)
			} else {
				acc.CurrentBalance = acc.CurrentBalance.Add(l.Credit).Sub(l.Debit)
			}
		}
	}
	h.mockMu.Unlock()

	response.JSON(w, http.StatusCreated, entry)
}

// ReverseJournalEntry issues an immutable reversing journal entry.
func (h *Handler) ReverseJournalEntry(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")

	var req ReverseEntryRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_JSON", "Malformed request body")
		return
	}

	if h.db != nil {
		origID, err := uuid.Parse(idStr)
		if err != nil {
			response.Error(w, http.StatusBadRequest, "INVALID_ID", "Invalid entry ID")
			return
		}

		orgID := getOrganizationID(r)
		ctx := r.Context()

		tx, err := h.db.Begin(ctx)
		if err != nil {
			response.Error(w, http.StatusInternalServerError, "TX_ERROR", "Failed to start transaction")
			return
		}
		defer tx.Rollback(ctx)

		var orig JournalEntry
		err = tx.QueryRow(ctx, `
			SELECT id, organization_id, entry_number, entry_date, reference_type, reference_id, narration, created_at
			FROM journal_entries
			WHERE id = $1 AND organization_id = $2
		`, origID, orgID).Scan(
			&orig.ID, &orig.OrganizationID, &orig.EntryNumber, &orig.EntryDate,
			&orig.ReferenceType, &orig.ReferenceID, &orig.Narration, &orig.CreatedAt,
		)
		if err != nil {
			response.Error(w, http.StatusNotFound, "NOT_FOUND", "Journal entry not found")
			return
		}

		// The closing entry is what makes a closed year's figures; reversing it would leave the
		// year marked closed with its profit moved back out of retained earnings.
		if orig.ReferenceType == refTypeYearEndClose {
			response.Error(w, http.StatusConflict, "CLOSING_ENTRY_LOCKED", "A year-end closing entry cannot be reversed")
			return
		}

		rows, err := tx.Query(ctx, `
			SELECT account_id, debit, credit
			FROM journal_lines
			WHERE journal_entry_id = $1
		`, origID)
		if err != nil {
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to load original lines")
			return
		}
		defer rows.Close()

		reversingLines := make([]JournalLine, 0)
		for rows.Next() {
			var accID uuid.UUID
			var d, c decimal.Decimal
			if err := rows.Scan(&accID, &d, &c); err == nil {
				reversingLines = append(reversingLines, JournalLine{
					AccountID: accID,
					Debit:     c, // flip debit and credit
					Credit:    d,
				})
			}
		}
		rows.Close()

		narration := fmt.Sprintf("Reversal of %s: %s", orig.EntryNumber, req.Reason)
		revDate := req.EntryDate
		if revDate.IsZero() {
			revDate = time.Now().UTC()
		}
		revEntry, err := h.service.PostJournalEntryAtTx(ctx, tx, orgID, "reversal", orig.ID, narration, nil, reversingLines, revDate, postOptionsFor(r))
		if err != nil {
			if errors.Is(err, ErrPeriodClosed) {
				response.Error(w, http.StatusConflict, "PERIOD_CLOSED", err.Error())
				return
			}
			response.Error(w, http.StatusBadRequest, "REVERSAL_FAILED", err.Error())
			return
		}

		if err := tx.Commit(ctx); err != nil {
			response.Error(w, http.StatusInternalServerError, "COMMIT_ERROR", "Failed to commit reversal")
			return
		}

		response.JSON(w, http.StatusCreated, revEntry)
		return
	}

	h.mockMu.Lock()
	defer h.mockMu.Unlock()

	orig, found := h.mockEntries[idStr]
	if !found {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "Journal entry not found")
		return
	}

	reversing, err := h.service.CreateReversingEntry(*orig, req.Reason)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "REVERSAL_FAILED", err.Error())
		return
	}

	h.mockEntries[reversing.ID.String()] = &reversing

	// Update account balances with reversing lines
	for _, l := range reversing.Lines {
		if acc, found := h.mockAccounts[l.AccountNumber]; found {
			if acc.AccountType == TypeAsset || acc.AccountType == TypeExpense {
				acc.CurrentBalance = acc.CurrentBalance.Add(l.Debit).Sub(l.Credit)
			} else {
				acc.CurrentBalance = acc.CurrentBalance.Add(l.Credit).Sub(l.Debit)
			}
		}
	}

	response.JSON(w, http.StatusCreated, reversing)
}

// GetTrialBalance produces a trial balance report.
func (h *Handler) GetTrialBalance(w http.ResponseWriter, r *http.Request) {
	if h.db != nil {
		orgID := getOrganizationID(r)
		ctx := r.Context()

		rows, err := h.db.Query(ctx, `
			SELECT a.account_number, a.name, a.account_type,
			       COALESCE(SUM(jl.debit), 0.00) as total_debit,
			       COALESCE(SUM(jl.credit), 0.00) as total_credit
			FROM accounts a
			LEFT JOIN journal_lines jl ON jl.account_id = a.id
			WHERE a.organization_id = $1
			GROUP BY a.account_number, a.name, a.account_type
			ORDER BY a.account_number ASC
		`, orgID)
		if err != nil {
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to generate trial balance")
			return
		}
		defer rows.Close()

		items := make([]TrialBalanceItem, 0)
		totalDebit := decimal.Zero
		totalCredit := decimal.Zero

		for rows.Next() {
			var it TrialBalanceItem
			var d, c decimal.Decimal
			if err := rows.Scan(&it.AccountNumber, &it.Name, &it.AccountType, &d, &c); err == nil {
				var netDebit, netCredit decimal.Decimal
				if it.AccountType == TypeAsset || it.AccountType == TypeExpense {
					diff := d.Sub(c)
					if diff.GreaterThanOrEqual(decimal.Zero) {
						netDebit = diff
					} else {
						netCredit = diff.Abs()
					}
				} else {
					diff := c.Sub(d)
					if diff.GreaterThanOrEqual(decimal.Zero) {
						netCredit = diff
					} else {
						netDebit = diff.Abs()
					}
				}
				it.DebitTotal = netDebit
				it.CreditTotal = netCredit
				totalDebit = totalDebit.Add(netDebit)
				totalCredit = totalCredit.Add(netCredit)
				items = append(items, it)
			}
		}

		response.JSON(w, http.StatusOK, map[string]interface{}{
			"items":        items,
			"total_debit":  totalDebit,
			"total_credit": totalCredit,
			"is_balanced":  totalDebit.Equal(totalCredit),
		})
		return
	}

	h.mockMu.RLock()
	defer h.mockMu.RUnlock()

	items := make([]TrialBalanceItem, 0, len(h.mockAccounts))
	totalDebit := decimal.Zero
	totalCredit := decimal.Zero

	for _, a := range h.mockAccounts {
		var debit, credit decimal.Decimal
		if a.AccountType == TypeAsset || a.AccountType == TypeExpense {
			if a.CurrentBalance.GreaterThanOrEqual(decimal.Zero) {
				debit = a.CurrentBalance
			} else {
				credit = a.CurrentBalance.Abs()
			}
		} else {
			if a.CurrentBalance.GreaterThanOrEqual(decimal.Zero) {
				credit = a.CurrentBalance
			} else {
				debit = a.CurrentBalance.Abs()
			}
		}

		totalDebit = totalDebit.Add(debit)
		totalCredit = totalCredit.Add(credit)

		items = append(items, TrialBalanceItem{
			AccountNumber: a.AccountNumber,
			Name:          a.Name,
			AccountType:   a.AccountType,
			DebitTotal:    debit,
			CreditTotal:   credit,
		})
	}

	response.JSON(w, http.StatusOK, map[string]interface{}{
		"items":        items,
		"total_debit":  totalDebit,
		"total_credit": totalCredit,
		"is_balanced":  totalDebit.Equal(totalCredit),
	})
}

// ListFiscalYears returns fiscal calendars.
func (h *Handler) ListFiscalYears(w http.ResponseWriter, r *http.Request) {
	if h.db != nil {
		orgID := getOrganizationID(r)
		rows, err := h.db.Query(r.Context(), `
			SELECT id, organization_id, name, code, start_date, end_date, status, is_current, closed_at, closing_journal_entry_id
			FROM fiscal_years
			WHERE organization_id = $1
			ORDER BY start_date DESC
		`, orgID)
		if err != nil {
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to query fiscal years")
			return
		}
		defer rows.Close()

		list := make([]*FiscalYear, 0)
		for rows.Next() {
			var fy FiscalYear
			if err := rows.Scan(
				&fy.ID, &fy.OrganizationID, &fy.Name, &fy.Code,
				&fy.StartDate, &fy.EndDate, &fy.Status, &fy.IsCurrent, &fy.ClosedAt, &fy.ClosingJournalEntryID,
			); err == nil {
				list = append(list, &fy)
			}
		}
		response.JSON(w, http.StatusOK, list)
		return
	}

	h.mockMu.RLock()
	defer h.mockMu.RUnlock()

	list := make([]*FiscalYear, 0, len(h.mockYears))
	for _, y := range h.mockYears {
		list = append(list, y)
	}

	response.JSON(w, http.StatusOK, list)
}

// CloseFiscalYear closes the fiscal year and logs year-end closing entry.
func (h *Handler) CloseFiscalYear(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")

	if h.db != nil {
		fyID, err := uuid.Parse(idStr)
		if err != nil {
			response.Error(w, http.StatusBadRequest, "INVALID_ID", "Invalid fiscal year ID")
			return
		}

		orgID := getOrganizationID(r)
		var userID uuid.UUID
		if id, ok := authctx.FromContext(r.Context()); ok {
			userID = id.UserID
		}

		ctx := r.Context()
		tx, err := h.db.Begin(ctx)
		if err != nil {
			response.Error(w, http.StatusInternalServerError, "TX_ERROR", "Failed to start transaction")
			return
		}
		defer tx.Rollback(ctx)

		fy, err := h.service.CloseFiscalYearTx(ctx, tx, orgID, fyID, userID)
		switch {
		case errors.Is(err, ErrFiscalYearNotFound):
			response.Error(w, http.StatusNotFound, "NOT_FOUND", "Fiscal year not found")
			return
		case errors.Is(err, ErrFiscalYearAlreadyClosed):
			response.Error(w, http.StatusConflict, "FISCAL_YEAR_CLOSED", "Fiscal year is already closed")
			return
		case errors.Is(err, ErrFiscalYearNotEnded):
			response.Error(w, http.StatusConflict, "FISCAL_YEAR_NOT_ENDED", err.Error())
			return
		case errors.Is(err, ErrEarlierFiscalYearOpen):
			response.Error(w, http.StatusConflict, "EARLIER_YEAR_OPEN", err.Error())
			return
		case errors.Is(err, ErrPeriodClosed):
			response.Error(w, http.StatusConflict, "PERIOD_CLOSED", err.Error())
			return
		case err != nil:
			response.Error(w, http.StatusInternalServerError, "CLOSE_FAILED", "Failed to close fiscal year")
			return
		}
		if err := tx.Commit(ctx); err != nil {
			response.Error(w, http.StatusInternalServerError, "COMMIT_ERROR", "Failed to commit fiscal year close")
			return
		}

		response.JSON(w, http.StatusOK, fy)
		return
	}

	h.mockMu.Lock()
	defer h.mockMu.Unlock()

	fy, found := h.mockYears[idStr]
	if !found {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "Fiscal year not found")
		return
	}

	now := time.Now().UTC()
	fy.Status = "closed"
	fy.ClosedAt = &now

	response.JSON(w, http.StatusOK, fy)
}

// ListFixedAssets returns fixed asset register.
func (h *Handler) ListFixedAssets(w http.ResponseWriter, r *http.Request) {
	if h.db != nil {
		orgID := getOrganizationID(r)
		rows, err := h.db.Query(r.Context(), `
			SELECT id, organization_id, asset_code, name, category, purchase_date,
			       purchase_cost, salvage_value, useful_life_months,
			       (purchase_cost - current_book_value) as accumulated_depreciation,
			       current_book_value, status
			FROM fixed_assets
			WHERE organization_id = $1
			ORDER BY created_at DESC
		`, orgID)
		if err != nil {
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to query fixed assets")
			return
		}
		defer rows.Close()

		list := make([]*FixedAsset, 0)
		for rows.Next() {
			var fa FixedAsset
			if err := rows.Scan(
				&fa.ID, &fa.OrganizationID, &fa.AssetCode, &fa.Name, &fa.Category,
				&fa.PurchaseDate, &fa.PurchaseCost, &fa.SalvageValue, &fa.UsefulLifeMonths,
				&fa.AccumulatedDepr, &fa.CurrentBookValue, &fa.Status,
			); err == nil {
				list = append(list, &fa)
			}
		}
		response.JSON(w, http.StatusOK, list)
		return
	}

	h.mockMu.RLock()
	defer h.mockMu.RUnlock()

	list := make([]*FixedAsset, 0, len(h.mockAssets))
	for _, a := range h.mockAssets {
		list = append(list, a)
	}

	response.JSON(w, http.StatusOK, list)
}

// DepreciateFixedAsset posts straight-line monthly depreciation entry.
func (h *Handler) DepreciateFixedAsset(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")

	if h.db != nil {
		assetID, err := uuid.Parse(idStr)
		if err != nil {
			response.Error(w, http.StatusBadRequest, "INVALID_ID", "Invalid asset ID")
			return
		}

		orgID := getOrganizationID(r)
		ctx := r.Context()

		tx, err := h.db.Begin(ctx)
		if err != nil {
			response.Error(w, http.StatusInternalServerError, "TX_ERROR", "Failed to start transaction")
			return
		}
		defer tx.Rollback(ctx)

		var (
			assetCode        string
			name             string
			category         string
			purchaseDate     time.Time
			purchaseCost     decimal.Decimal
			salvageValue     decimal.Decimal
			usefulLifeMonths int
			currentBookValue decimal.Decimal
			status           string
			assetAccID       uuid.UUID
			deprExpenseAccID uuid.UUID
			accumDeprAccID   uuid.UUID
		)
		err = tx.QueryRow(ctx, `
			SELECT asset_code, name, category, purchase_date, purchase_cost,
			       salvage_value, useful_life_months, current_book_value, status,
			       asset_account_id, depreciation_expense_account_id, accumulated_depreciation_account_id
			FROM fixed_assets
			WHERE id = $1 AND organization_id = $2
			FOR UPDATE
		`, assetID, orgID).Scan(
			&assetCode, &name, &category, &purchaseDate, &purchaseCost,
			&salvageValue, &usefulLifeMonths, &currentBookValue, &status,
			&assetAccID, &deprExpenseAccID, &accumDeprAccID,
		)
		if err != nil {
			response.Error(w, http.StatusNotFound, "NOT_FOUND", "Fixed asset not found")
			return
		}

		asset := FixedAsset{
			ID:               assetID,
			OrganizationID:   orgID,
			AssetCode:        assetCode,
			Name:             name,
			Category:         category,
			PurchaseDate:     purchaseDate,
			PurchaseCost:     purchaseCost,
			SalvageValue:     salvageValue,
			UsefulLifeMonths: usefulLifeMonths,
			CurrentBookValue: currentBookValue,
			Status:           status,
		}

		monthlyDepr := h.service.CalculateStraightLineDepreciation(asset)
		if monthlyDepr.IsZero() {
			response.Error(w, http.StatusBadRequest, "FULLY_DEPRECIATED", "Asset is already fully depreciated or at salvage value")
			return
		}

		newBookValue := currentBookValue.Sub(monthlyDepr)
		newStatus := status
		if newBookValue.LessThanOrEqual(salvageValue) {
			newStatus = "fully_depreciated"
		}

		_, err = tx.Exec(ctx, `
			UPDATE fixed_assets
			SET current_book_value = $1, status = $2, updated_at = NOW()
			WHERE id = $3
		`, newBookValue, newStatus, assetID)
		if err != nil {
			response.Error(w, http.StatusInternalServerError, "DB_ERROR", "Failed to update fixed asset book value")
			return
		}

		// Post balanced depreciation journal entry:
		// Debit: Depreciation Expense (deprExpenseAccID)
		// Credit: Accumulated Depreciation (accumDeprAccID)
		lines := []JournalLine{
			{AccountID: deprExpenseAccID, Debit: monthlyDepr, Credit: decimal.Zero},
			{AccountID: accumDeprAccID, Debit: decimal.Zero, Credit: monthlyDepr},
		}

		narration := fmt.Sprintf("Monthly straight-line depreciation for %s (%s)", name, assetCode)
		entry, err := h.service.PostJournalEntryTx(ctx, tx, orgID, "depreciation", assetID, narration, nil, lines)
		if err != nil {
			response.Error(w, http.StatusInternalServerError, "POST_FAILED", err.Error())
			return
		}

		if err := tx.Commit(ctx); err != nil {
			response.Error(w, http.StatusInternalServerError, "COMMIT_ERROR", "Failed to commit depreciation")
			return
		}

		asset.AccumulatedDepr = purchaseCost.Sub(newBookValue)
		asset.CurrentBookValue = newBookValue
		asset.Status = newStatus

		response.JSON(w, http.StatusOK, map[string]interface{}{
			"asset": asset,
			"entry": entry,
		})
		return
	}

	h.mockMu.Lock()
	defer h.mockMu.Unlock()

	asset, found := h.mockAssets[idStr]
	if !found {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "Fixed asset not found")
		return
	}

	monthlyDepr := h.service.CalculateStraightLineDepreciation(*asset)
	if monthlyDepr.IsZero() {
		response.Error(w, http.StatusBadRequest, "FULLY_DEPRECIATED", "Asset is already fully depreciated or at salvage value")
		return
	}

	asset.AccumulatedDepr = asset.AccumulatedDepr.Add(monthlyDepr)
	asset.CurrentBookValue = asset.CurrentBookValue.Sub(monthlyDepr)
	if asset.CurrentBookValue.LessThanOrEqual(asset.SalvageValue) {
		asset.Status = "fully_depreciated"
	}

	// Generate automated balanced journal entry
	entryID := uuid.New()
	lines := []JournalLine{
		{ID: uuid.New(), EntryID: entryID, AccountID: h.mockAccounts["6050"].ID, AccountNumber: "6050", AccountName: "Depreciation Expense", Debit: monthlyDepr, Credit: decimal.Zero},
		{ID: uuid.New(), EntryID: entryID, AccountID: h.mockAccounts["1590"].ID, AccountNumber: "1590", AccountName: "Accumulated Depreciation", Debit: decimal.Zero, Credit: monthlyDepr},
	}

	entry := &JournalEntry{
		ID:             entryID,
		OrganizationID: asset.OrganizationID,
		EntryNumber:    fmt.Sprintf("DEP-%s-%04d", time.Now().Format("20060102"), len(h.mockEntries)+1),
		EntryDate:      time.Now().UTC(),
		ReferenceType:  "depreciation",
		ReferenceID:    asset.ID,
		Narration:      fmt.Sprintf("Monthly straight-line depreciation for %s (%s)", asset.Name, asset.AssetCode),
		TotalDebit:     monthlyDepr,
		TotalCredit:    monthlyDepr,
		Lines:          lines,
		CreatedAt:      time.Now().UTC(),
	}

	h.mockEntries[entry.ID.String()] = entry

	response.JSON(w, http.StatusOK, map[string]interface{}{
		"asset": asset,
		"entry": entry,
	})
}
