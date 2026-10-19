package accounting

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/invostar/invostar/pkg/response"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
)

type PostJournalEntryRequest struct {
	EntryDate     time.Time               `json:"entry_date"`
	ReferenceType string                  `json:"reference_type"`
	ReferenceID   *uuid.UUID              `json:"reference_id,omitempty"`
	Narration     string                  `json:"narration"`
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
}

// Handler handles HTTP requests for double-entry accounting.
type Handler struct {
	db          *pgxpool.Pool
	service     *Service
	mockMu      sync.RWMutex
	mockAccounts map[string]*Account
	mockEntries map[string]*JournalEntry
	mockYears   map[string]*FiscalYear
	mockAssets  map[string]*FixedAsset
}

// NewHandler constructs an accounting handler.
func NewHandler(db *pgxpool.Pool) *Handler {
	h := &Handler{
		db:           db,
		service:      NewService(),
		mockAccounts: make(map[string]*Account),
		mockEntries:  make(map[string]*JournalEntry),
		mockYears:    make(map[string]*FiscalYear),
		mockAssets:   make(map[string]*FixedAsset),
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

	r.Get("/accounts", h.ListAccounts)
	r.Post("/accounts", h.CreateAccount)

	r.Get("/journal-entries", h.ListJournalEntries)
	r.Post("/journal-entries", h.PostJournalEntry)
	r.Post("/journal-entries/{id}/reverse", h.ReverseJournalEntry)

	r.Get("/trial-balance", h.GetTrialBalance)

	r.Get("/fiscal-years", h.ListFiscalYears)
	r.Post("/fiscal-years/{id}/close", h.CloseFiscalYear)

	r.Get("/fixed-assets", h.ListFixedAssets)
	r.Post("/fixed-assets/{id}/depreciate", h.DepreciateFixedAsset)

	return r
}

// ListAccounts returns the full Chart of Accounts.
func (h *Handler) ListAccounts(w http.ResponseWriter, r *http.Request) {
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
	if req.ReferenceID != nil {
		refID = *req.ReferenceID
	}

	entry := &JournalEntry{
		ID:             entryID,
		OrganizationID: uuid.MustParse("00000000-0000-0000-0000-000000000001"),
		EntryNumber:    fmt.Sprintf("JRN-%s-%04d", time.Now().Format("20060102"), len(h.mockEntries)+1),
		EntryDate:      entryDate,
		ReferenceType:  req.ReferenceType,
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

