package reports

import (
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

// Handler handles HTTP requests for reporting and analytics.
type Handler struct {
	db          *pgxpool.Pool
	service     *Service
	mockMu      sync.RWMutex
	salesSummary SalesSummary
	cashierZ    CashierZReport
	arAging     []CustomerAgingRow
	apAging     []VendorAgingRow
	threeWay    []ThreeWayMatchRow
	valuation   []InventoryValuationRow
	lowStock    []LowStockRow
	batchExpiry []BatchExpiryRow
	abcRows     []ABCClassificationRow
	taxLiability NetTaxLiabilityReport
	pnlReport   ProfitAndLossReport
	balanceSheet BalanceSheetReport
	overrides   []ManagerOverrideRow
}

// NewHandler constructs a reports handler with populated initial mock data.
func NewHandler(db *pgxpool.Pool) *Handler {
	svc := NewService()
	h := &Handler{
		db:      db,
		service: svc,
	}
	h.seedMockAnalytics()
	return h
}

// Routes registers reporting endpoints.
func (h *Handler) Routes() chi.Router {
	r := chi.NewRouter()

	r.Get("/dashboard", h.GetDashboardMetrics)
	r.Get("/sales/daily", h.GetDailySales)
	r.Get("/sales/cashier-z", h.GetCashierZReport)
	r.Get("/sales/tender", h.GetTenderBreakdown)
	r.Get("/sales/returns", h.GetReturnsReport)
	r.Get("/sales/hourly-heatmap", h.GetHourlyHeatmap)
	r.Get("/ar/aging", h.GetARAging)
	r.Get("/ar/statement", h.GetCustomerStatement)
	r.Get("/ar/funnel", h.GetSalesFunnel)
	r.Get("/ap/aging", h.GetAPAging)
	r.Get("/ap/3-way-match", h.Get3WayMatchDiscrepancies)
	r.Get("/inventory/valuation", h.GetInventoryValuation)
	r.Get("/inventory/low-stock", h.GetLowStockReport)
	r.Get("/inventory/batch-expiry", h.GetBatchExpiryReport)
	r.Get("/inventory/abc", h.GetABCClassification)
	r.Get("/tax/net-liability", h.GetTaxNetLiability)
	r.Get("/financial/pnl", h.GetProfitAndLoss)
	r.Get("/financial/balance-sheet", h.GetBalanceSheet)
	r.Get("/audit/overrides", h.GetManagerOverrides)
	r.Get("/audit/cash-drawer", h.GetCashDrawerPops)
	r.Get("/export", h.ExportReport)

	return r
}

func (h *Handler) seedMockAnalytics() {
	h.mockMu.Lock()
	defer h.mockMu.Unlock()

	// Sales metrics
	h.salesSummary = h.service.CalculateSalesMetrics(
		decimal.NewFromFloat(148500.00),
		decimal.NewFromFloat(3200.00),
		decimal.NewFromFloat(7265.00),
		decimal.NewFromFloat(89400.00),
		decimal.NewFromFloat(2840.00),
		642,
	)

	// Cashier Z-Report
	tenders := map[string]decimal.Decimal{
		"Cash":          decimal.NewFromFloat(1420.00),
		"Credit Card":   decimal.NewFromFloat(2850.50),
		"Dynamic QR":    decimal.NewFromFloat(680.00),
		"Store Credit":  decimal.NewFromFloat(120.00),
		"Bank Transfer": decimal.NewFromFloat(500.00),
	}
	shiftID := uuid.MustParse("e1000000-0000-0000-0000-000000000001")
	now := time.Now()
	h.cashierZ = h.service.CalculateCashierZReport(
		shiftID,
		"Sarah Jenkins",
		"POS Register 01",
		now.Add(-8*time.Hour),
		now,
		decimal.NewFromFloat(200.00),  // float
		decimal.NewFromFloat(1420.00), // cash sales
		decimal.NewFromFloat(50.00),   // cash in
		decimal.NewFromFloat(20.00),   // cash out
		decimal.NewFromFloat(0.00),    // refunds
		decimal.NewFromFloat(1650.00), // counted
		tenders,
		decimal.NewFromFloat(5570.50),
		decimal.NewFromFloat(278.50),
		decimal.NewFromFloat(50.00),
		3,
		decimal.NewFromFloat(45.00),
	)

	// AR Aging
	cust1ID := uuid.MustParse("c1000000-0000-0000-0000-000000000001")
	cust2ID := uuid.MustParse("c1000000-0000-0000-0000-000000000002")
	cust3ID := uuid.MustParse("c1000000-0000-0000-0000-000000000003")
	t1 := now.Add(-45 * 24 * time.Hour)
	t2 := now.Add(-75 * 24 * time.Hour)

	h.arAging = []CustomerAgingRow{
		{
			CustomerID:   cust1ID,
			CustomerName: "Apex Retailers Ltd",
			CreditLimit:  decimal.NewFromFloat(25000.00),
			Buckets: h.service.CalculateAgingBuckets(
				decimal.NewFromFloat(4200.00),
				decimal.NewFromFloat(1800.00),
				decimal.Zero,
				decimal.Zero,
			),
			OldestInvoiceDate: &t1,
		},
		{
			CustomerID:   cust2ID,
			CustomerName: "Metro Hospitality Group",
			CreditLimit:  decimal.NewFromFloat(50000.00),
			Buckets: h.service.CalculateAgingBuckets(
				decimal.NewFromFloat(8500.00),
				decimal.NewFromFloat(6200.00),
				decimal.NewFromFloat(3100.00),
				decimal.Zero,
			),
			OldestInvoiceDate: &t2,
		},
		{
			CustomerID:   cust3ID,
			CustomerName: "Green Valley Organics",
			CreditLimit:  decimal.NewFromFloat(15000.00),
			Buckets: h.service.CalculateAgingBuckets(
				decimal.NewFromFloat(2400.00),
				decimal.Zero,
				decimal.Zero,
				decimal.Zero,
			),
			OldestInvoiceDate: nil,
		},
	}

	// AP Aging
	vend1ID := uuid.MustParse("d1000000-0000-0000-0000-000000000001")
	vend2ID := uuid.MustParse("d1000000-0000-0000-0000-000000000002")
	d1 := now.Add(15 * 24 * time.Hour)
	d2 := now.Add(-10 * 24 * time.Hour)

	h.apAging = []VendorAgingRow{
		{
			VendorID:     vend1ID,
			VendorName:   "Global Imports Wholesale",
			PaymentTerms: "Net 30",
			Buckets: h.service.CalculateAgingBuckets(
				decimal.NewFromFloat(12400.00),
				decimal.Zero,
				decimal.Zero,
				decimal.Zero,
			),
			EarliestDueDate: &d1,
		},
		{
			VendorID:     vend2ID,
			VendorName:   "Pacific Coast Logistics",
			PaymentTerms: "Net 15",
			Buckets: h.service.CalculateAgingBuckets(
				decimal.NewFromFloat(3100.00),
				decimal.NewFromFloat(1850.00),
				decimal.Zero,
				decimal.Zero,
			),
			EarliestDueDate: &d2,
		},
	}

	// 3-Way Match Discrepancies
	h.threeWay = []ThreeWayMatchRow{
		h.service.Calculate3WayMatch(
			"PO-2026-0042", "GRN-2026-0038", "BILL-2026-0019",
			"Global Imports Wholesale", "SKU-BEV-001",
			decimal.NewFromFloat(100.00), decimal.NewFromFloat(100.00), decimal.NewFromFloat(100.00),
			decimal.NewFromFloat(15.00), decimal.NewFromFloat(15.00),
		),
		h.service.Calculate3WayMatch(
			"PO-2026-0045", "GRN-2026-0040", "BILL-2026-0022",
			"Pacific Coast Logistics", "SKU-SNK-004",
			decimal.NewFromFloat(50.00), decimal.NewFromFloat(45.00), decimal.NewFromFloat(50.00), // Billed 50, received 45
			decimal.NewFromFloat(8.50), decimal.NewFromFloat(8.50),
		),
		h.service.Calculate3WayMatch(
			"PO-2026-0048", "GRN-2026-0044", "BILL-2026-0026",
			"Sunrise Packagers", "SKU-ORG-008",
			decimal.NewFromFloat(200.00), decimal.NewFromFloat(200.00), decimal.NewFromFloat(200.00),
			decimal.NewFromFloat(4.00), decimal.NewFromFloat(4.50), // Price increase from $4.00 to $4.50
		),
	}

	// Inventory Valuation
	h.valuation = []InventoryValuationRow{
		{
			SKU:                "SKU-BEV-001",
			Barcode:            "890103000001",
			ProductName:        "Artisan Roasted Coffee Beans 1kg",
			Category:           "Beverages",
			WarehouseName:      "Central Distribution Hub",
			OnHandQty:          decimal.NewFromFloat(480.00),
			UnitCostWAC:        decimal.NewFromFloat(14.50),
			UnitCostFIFO:       decimal.NewFromFloat(15.00),
			TotalValuationWAC:  decimal.NewFromFloat(6960.00),
			TotalValuationFIFO: decimal.NewFromFloat(7200.00),
		},
		{
			SKU:                "SKU-SNK-004",
			Barcode:            "890103000004",
			ProductName:        "Organic Almond Granola Bars 12pk",
			Category:           "Snacks",
			WarehouseName:      "Central Distribution Hub",
			OnHandQty:          decimal.NewFromFloat(320.00),
			UnitCostWAC:        decimal.NewFromFloat(7.80),
			UnitCostFIFO:       decimal.NewFromFloat(8.00),
			TotalValuationWAC:  decimal.NewFromFloat(2496.00),
			TotalValuationFIFO: decimal.NewFromFloat(2560.00),
		},
		{
			SKU:                "SKU-ORG-008",
			Barcode:            "890103000008",
			ProductName:        "Cold Pressed Olive Oil 500ml",
			Category:           "Pantry",
			WarehouseName:      "Downtown Flagship Store",
			OnHandQty:          decimal.NewFromFloat(150.00),
			UnitCostWAC:        decimal.NewFromFloat(11.20),
			UnitCostFIFO:       decimal.NewFromFloat(11.50),
			TotalValuationWAC:  decimal.NewFromFloat(1680.00),
			TotalValuationFIFO: decimal.NewFromFloat(1725.00),
		},
	}

	// Low stock
	h.lowStock = []LowStockRow{
		{
			SKU:                 "SKU-SNK-004",
			ProductName:         "Organic Almond Granola Bars 12pk",
			BranchName:          "Downtown Flagship Store",
			OnHandQty:           decimal.NewFromFloat(8.00),
			InTransitQty:        decimal.NewFromFloat(20.00),
			ReservedQty:         decimal.NewFromFloat(2.00),
			AvailableQty:        decimal.NewFromFloat(6.00),
			ReorderPoint:        decimal.NewFromFloat(15.00),
			OptimalReorderQty:   decimal.NewFromFloat(50.00),
			SuggestedReorderQty: decimal.NewFromFloat(42.00),
			SupplierName:        "Pacific Coast Logistics",
		},
		{
			SKU:                 "SKU-BEV-002",
			ProductName:         "Sparkling Mineral Water 750ml",
			BranchName:          "Uptown Express Branch",
			OnHandQty:           decimal.NewFromFloat(4.00),
			InTransitQty:        decimal.Zero,
			ReservedQty:         decimal.Zero,
			AvailableQty:        decimal.NewFromFloat(4.00),
			ReorderPoint:        decimal.NewFromFloat(24.00),
			OptimalReorderQty:   decimal.NewFromFloat(60.00),
			SuggestedReorderQty: decimal.NewFromFloat(56.00),
			SupplierName:        "Global Imports Wholesale",
		},
	}

	// Batch Expiry
	h.batchExpiry = []BatchExpiryRow{
		{
			SKU:            "SKU-DRY-012",
			ProductName:    "Fresh Sourdough Loaf 500g",
			BatchNumber:    "LOT-2026-B101",
			ExpirationDate: now.Add(-2 * 24 * time.Hour),
			DaysToExpiry:   -2,
			OnHandQty:      decimal.NewFromFloat(12.00),
			BatchValue:     decimal.NewFromFloat(42.00),
			Status:         "EXPIRED",
		},
		{
			SKU:            "SKU-DRY-014",
			ProductName:    "Greek Style Natural Yogurt 1L",
			BatchNumber:    "LOT-2026-B108",
			ExpirationDate: now.Add(18 * 24 * time.Hour),
			DaysToExpiry:   18,
			OnHandQty:      decimal.NewFromFloat(35.00),
			BatchValue:     decimal.NewFromFloat(175.00),
			Status:         "CRITICAL",
		},
		{
			SKU:            "SKU-BEV-001",
			ProductName:    "Artisan Roasted Coffee Beans 1kg",
			BatchNumber:    "LOT-2026-B114",
			ExpirationDate: now.Add(120 * 24 * time.Hour),
			DaysToExpiry:   120,
			OnHandQty:      decimal.NewFromFloat(480.00),
			BatchValue:     decimal.NewFromFloat(6960.00),
			Status:         "HEALTHY",
		},
	}

	// ABC Classification
	h.abcRows = []ABCClassificationRow{
		{
			SKU:                    "SKU-BEV-001",
			ProductName:            "Artisan Roasted Coffee Beans 1kg",
			AnnualUnitsSold:        decimal.NewFromFloat(5200.00),
			UnitSellingPrice:       decimal.NewFromFloat(24.00),
			AnnualConsumptionValue: decimal.NewFromFloat(124800.00),
			CumulativeValuePct:     decimal.NewFromFloat(68.50),
			ABCGrade:               "A",
		},
		{
			SKU:                    "SKU-SNK-004",
			ProductName:            "Organic Almond Granola Bars 12pk",
			AnnualUnitsSold:        decimal.NewFromFloat(2800.00),
			UnitSellingPrice:       decimal.NewFromFloat(12.50),
			AnnualConsumptionValue: decimal.NewFromFloat(35000.00),
			CumulativeValuePct:     decimal.NewFromFloat(87.70),
			ABCGrade:               "B",
		},
		{
			SKU:                    "SKU-ORG-008",
			ProductName:            "Cold Pressed Olive Oil 500ml",
			AnnualUnitsSold:        decimal.NewFromFloat(1100.00),
			UnitSellingPrice:       decimal.NewFromFloat(18.00),
			AnnualConsumptionValue: decimal.NewFromFloat(19800.00),
			CumulativeValuePct:     decimal.NewFromFloat(98.60),
			ABCGrade:               "C",
		},
	}

	// Net Tax Liability
	h.taxLiability = h.service.CalculateNetTaxLiability(
		"Current Month (MTD)",
		decimal.NewFromFloat(7265.00),
		decimal.NewFromFloat(3450.00),
		decimal.NewFromFloat(120.00),
		decimal.NewFromFloat(4850.00),
		decimal.NewFromFloat(95.00),
	)

	// Profit and Loss
	opex := map[string]decimal.Decimal{
		"Store Rent & Utilities":        decimal.NewFromFloat(12500.00),
		"Staff Salaries & Wages":        decimal.NewFromFloat(18400.00),
		"Payment Gateway & Bank Fees":   decimal.NewFromFloat(1650.00),
		"Depreciation (Fixed Assets)":   decimal.NewFromFloat(2200.00),
		"Inventory Shrinkage & Spoilage": decimal.NewFromFloat(850.00),
	}
	h.pnlReport = h.service.CalculateProfitAndLoss(
		"Q3 2026",
		decimal.NewFromFloat(148500.00),
		decimal.NewFromFloat(3200.00),
		decimal.NewFromFloat(45000.00),
		decimal.NewFromFloat(78000.00),
		decimal.NewFromFloat(4200.00),
		decimal.NewFromFloat(37800.00), // closing inv
		opex,
		decimal.NewFromFloat(4100.00), // tax & interest
	)

	// Balance Sheet
	curAssets := map[string]decimal.Decimal{
		"1010 - Operating Cash in Drawers": decimal.NewFromFloat(4500.00),
		"1020 - Primary Operating Bank":    decimal.NewFromFloat(68450.00),
		"1110 - Accounts Receivable (AR)":  decimal.NewFromFloat(27800.00),
		"1210 - Finished Merchandise Stock": decimal.NewFromFloat(37800.00),
	}
	nonCurAssets := map[string]decimal.Decimal{
		"1510 - Store Fixtures & Displays": decimal.NewFromFloat(42000.00),
		"1520 - POS Hardware & Terminals":  decimal.NewFromFloat(16500.00),
	}
	curLiab := map[string]decimal.Decimal{
		"2010 - Accounts Payable (AP)":  decimal.NewFromFloat(17350.00),
		"2110 - Sales Tax / VAT Payable": decimal.NewFromFloat(5670.00),
	}
	nonCurLiab := map[string]decimal.Decimal{
		"2510 - Equipment Long-Term Loan": decimal.NewFromFloat(25000.00),
	}
	h.balanceSheet = h.service.CalculateBalanceSheet(
		now,
		curAssets,
		nonCurAssets,
		decimal.NewFromFloat(6600.00), // accum depreciation
		curLiab,
		nonCurLiab,
		decimal.NewFromFloat(80000.00), // share capital
		decimal.NewFromFloat(35430.00), // retained earnings
		decimal.NewFromFloat(32200.00), // current net earnings
	)

	// Manager Overrides
	h.overrides = []ManagerOverrideRow{
		{
			ID:             uuid.MustParse("f1000000-0000-0000-0000-000000000001"),
			Timestamp:      now.Add(-2 * time.Hour),
			BranchName:     "Downtown Flagship Store",
			RegisterName:   "POS Register 01",
			CashierName:    "Sarah Jenkins",
			ManagerName:    "Marcus Vance",
			EventType:      "PRICE_OVERRIDE",
			OldValue:       "$24.00",
			NewValue:       "$20.00",
			FinancialDelta: decimal.NewFromFloat(-4.00),
			Reason:         "Customer match damaged box discount",
		},
		{
			ID:             uuid.MustParse("f1000000-0000-0000-0000-000000000002"),
			Timestamp:      now.Add(-4 * time.Hour),
			BranchName:     "Downtown Flagship Store",
			RegisterName:   "POS Register 02",
			CashierName:    "David Lin",
			ManagerName:    "Marcus Vance",
			EventType:      "CART_VOID",
			OldValue:       "$142.50",
			NewValue:       "$0.00",
			FinancialDelta: decimal.NewFromFloat(-142.50),
			Reason:         "Customer card declined, walked out",
		},
	}
}

// GetDashboardMetrics returns high-level executive KPIs and charts.
func (h *Handler) GetDashboardMetrics(w http.ResponseWriter, r *http.Request) {
	h.mockMu.RLock()
	defer h.mockMu.RUnlock()

	data := map[string]interface{}{
		"summary": h.salesSummary,
		"sparkline_sales": []map[string]interface{}{
			{"date": "Mon", "sales": 18200.00, "tx": 78},
			{"date": "Tue", "sales": 19450.00, "tx": 84},
			{"date": "Wed", "sales": 21300.00, "tx": 92},
			{"date": "Thu", "sales": 20800.00, "tx": 88},
			{"date": "Fri", "sales": 26500.00, "tx": 115},
			{"date": "Sat", "sales": 28900.00, "tx": 128},
			{"date": "Sun", "sales": 13350.00, "tx": 57},
		},
		"uncollected_ar": h.arAging[0].Buckets.TotalOutstanding.Add(h.arAging[1].Buckets.TotalOutstanding),
		"unpaid_ap":      h.apAging[0].Buckets.TotalOutstanding.Add(h.apAging[1].Buckets.TotalOutstanding),
		"low_stock_skus": len(h.lowStock),
		"top_products":   h.abcRows,
	}

	response.JSON(w, http.StatusOK, data)
}

// GetDailySales returns daily sales figures.
func (h *Handler) GetDailySales(w http.ResponseWriter, r *http.Request) {
	h.mockMu.RLock()
	defer h.mockMu.RUnlock()

	response.JSON(w, http.StatusOK, h.salesSummary)
}

// GetCashierZReport returns cashier shift settlement details.
func (h *Handler) GetCashierZReport(w http.ResponseWriter, r *http.Request) {
	h.mockMu.RLock()
	defer h.mockMu.RUnlock()

	response.JSON(w, http.StatusOK, h.cashierZ)
}

// GetTenderBreakdown returns tender payment reconciliation totals.
func (h *Handler) GetTenderBreakdown(w http.ResponseWriter, r *http.Request) {
	h.mockMu.RLock()
	defer h.mockMu.RUnlock()

	response.JSON(w, http.StatusOK, h.cashierZ.TenderTotals)
}

// GetReturnsReport returns return slip records.
func (h *Handler) GetReturnsReport(w http.ResponseWriter, r *http.Request) {
	h.mockMu.RLock()
	defer h.mockMu.RUnlock()

	returns := []map[string]interface{}{
		{
			"slip_no":       "RET-2026-0012",
			"receipt_no":    "POS-2026-10492",
			"customer":      "Walk-in Guest",
			"items_count":   1,
			"refund_amount": 24.00,
			"refund_tender": "Cash",
			"reason":        "Wrong flavor purchased",
			"created_at":    time.Now().Add(-1 * time.Hour),
		},
	}
	response.JSON(w, http.StatusOK, returns)
}

// GetHourlyHeatmap returns sales by hour of day.
func (h *Handler) GetHourlyHeatmap(w http.ResponseWriter, r *http.Request) {
	heatmap := []map[string]interface{}{
		{"hour": "09:00", "sales": 1250.00, "count": 14},
		{"hour": "10:00", "sales": 2400.00, "count": 28},
		{"hour": "11:00", "sales": 3800.00, "count": 42},
		{"hour": "12:00", "sales": 5600.00, "count": 65},
		{"hour": "13:00", "sales": 5100.00, "count": 58},
		{"hour": "14:00", "sales": 3200.00, "count": 36},
		{"hour": "15:00", "sales": 2900.00, "count": 31},
		{"hour": "16:00", "sales": 4100.00, "count": 47},
		{"hour": "17:00", "sales": 6200.00, "count": 72},
		{"hour": "18:00", "sales": 5800.00, "count": 68},
		{"hour": "19:00", "sales": 3400.00, "count": 39},
		{"hour": "20:00", "sales": 1600.00, "count": 18},
	}
	response.JSON(w, http.StatusOK, heatmap)
}

// GetARAging returns Accounts Receivable aged buckets.
func (h *Handler) GetARAging(w http.ResponseWriter, r *http.Request) {
	h.mockMu.RLock()
	defer h.mockMu.RUnlock()

	response.JSON(w, http.StatusOK, h.arAging)
}

// GetCustomerStatement returns customer chronological ledger.
func (h *Handler) GetCustomerStatement(w http.ResponseWriter, r *http.Request) {
	statement := map[string]interface{}{
		"customer_name":   "Apex Retailers Ltd",
		"opening_balance": 1800.00,
		"transactions": []map[string]interface{}{
			{"date": "2026-09-01", "type": "INVOICE", "ref": "INV-2026-0089", "debit": 4200.00, "credit": 0.00, "balance": 6000.00},
			{"date": "2026-09-15", "type": "PAYMENT", "ref": "PMT-2026-0044", "debit": 0.00, "credit": 1800.00, "balance": 4200.00},
		},
		"closing_balance": 4200.00,
	}
	response.JSON(w, http.StatusOK, statement)
}

// GetSalesFunnel returns quote-to-invoice funnel.
func (h *Handler) GetSalesFunnel(w http.ResponseWriter, r *http.Request) {
	funnel := []map[string]interface{}{
		{"stage": "Quotations Created", "count": 45, "value": 240000.00, "conversion_pct": 100},
		{"stage": "Quotations Approved", "count": 32, "value": 185000.00, "conversion_pct": 71.1},
		{"stage": "Invoices Issued", "count": 28, "value": 162000.00, "conversion_pct": 62.2},
		{"stage": "Fully Paid", "count": 22, "value": 128500.00, "conversion_pct": 48.8},
	}
	response.JSON(w, http.StatusOK, funnel)
}

// GetAPAging returns Accounts Payable aged buckets.
func (h *Handler) GetAPAging(w http.ResponseWriter, r *http.Request) {
	h.mockMu.RLock()
	defer h.mockMu.RUnlock()

	response.JSON(w, http.StatusOK, h.apAging)
}

// Get3WayMatchDiscrepancies returns PO vs GRN vs Bill variance audit.
func (h *Handler) Get3WayMatchDiscrepancies(w http.ResponseWriter, r *http.Request) {
	h.mockMu.RLock()
	defer h.mockMu.RUnlock()

	response.JSON(w, http.StatusOK, h.threeWay)
}

// GetInventoryValuation returns WAC and FIFO inventory valuation.
func (h *Handler) GetInventoryValuation(w http.ResponseWriter, r *http.Request) {
	h.mockMu.RLock()
	defer h.mockMu.RUnlock()

	response.JSON(w, http.StatusOK, h.valuation)
}

// GetLowStockReport returns items below reorder points.
func (h *Handler) GetLowStockReport(w http.ResponseWriter, r *http.Request) {
	h.mockMu.RLock()
	defer h.mockMu.RUnlock()

	response.JSON(w, http.StatusOK, h.lowStock)
}

// GetBatchExpiryReport returns lot expiration schedules.
func (h *Handler) GetBatchExpiryReport(w http.ResponseWriter, r *http.Request) {
	h.mockMu.RLock()
	defer h.mockMu.RUnlock()

	response.JSON(w, http.StatusOK, h.batchExpiry)
}

// GetABCClassification returns Pareto 80/20 inventory ranking.
func (h *Handler) GetABCClassification(w http.ResponseWriter, r *http.Request) {
	h.mockMu.RLock()
	defer h.mockMu.RUnlock()

	response.JSON(w, http.StatusOK, h.abcRows)
}

// GetTaxNetLiability returns Output tax vs Input tax credit calculation.
func (h *Handler) GetTaxNetLiability(w http.ResponseWriter, r *http.Request) {
	h.mockMu.RLock()
	defer h.mockMu.RUnlock()

	response.JSON(w, http.StatusOK, h.taxLiability)
}

// GetProfitAndLoss returns income statement report.
func (h *Handler) GetProfitAndLoss(w http.ResponseWriter, r *http.Request) {
	h.mockMu.RLock()
	defer h.mockMu.RUnlock()

	response.JSON(w, http.StatusOK, h.pnlReport)
}

// GetBalanceSheet returns the balance sheet financial statement.
func (h *Handler) GetBalanceSheet(w http.ResponseWriter, r *http.Request) {
	h.mockMu.RLock()
	defer h.mockMu.RUnlock()

	response.JSON(w, http.StatusOK, h.balanceSheet)
}

// GetManagerOverrides returns cashier counter override audit trail.
func (h *Handler) GetManagerOverrides(w http.ResponseWriter, r *http.Request) {
	h.mockMu.RLock()
	defer h.mockMu.RUnlock()

	response.JSON(w, http.StatusOK, h.overrides)
}

// GetCashDrawerPops returns no-sale drawer kick log.
func (h *Handler) GetCashDrawerPops(w http.ResponseWriter, r *http.Request) {
	now := time.Now()
	pops := []map[string]interface{}{
		{
			"timestamp":  now.Add(-90 * time.Minute),
			"branch":     "Downtown Flagship Store",
			"register":   "POS Register 01",
			"cashier":    "Sarah Jenkins",
			"trigger":    "F12 Hotkey",
			"reason":     "Customer Change Making ($50 bill broken)",
		},
		{
			"timestamp":  now.Add(-5 * time.Hour),
			"branch":     "Downtown Flagship Store",
			"register":   "POS Register 02",
			"cashier":    "David Lin",
			"trigger":    "Manager Manual Pop",
			"reason":     "Mid-day Cash Drop inspection",
		},
	}
	response.JSON(w, http.StatusOK, pops)
}

// ExportReport generates CSV, ESC/POS thermal text, or JSON.
func (h *Handler) ExportReport(w http.ResponseWriter, r *http.Request) {
	h.mockMu.RLock()
	defer h.mockMu.RUnlock()

	reportType := r.URL.Query().Get("type")
	format := r.URL.Query().Get("format")
	if format == "" {
		format = "csv"
	}

	if format == "thermal" && reportType == "cashier-z" {
		slip := h.service.GenerateThermalZReport(h.cashierZ, "Invostar Retail Flagship")
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Content-Disposition", "attachment; filename=\"cashier-z-slip.txt\"")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(slip))
		return
	}

	if format == "csv" {
		var headers []string
		var rows [][]string

		switch reportType {
		case "ar-aging":
			headers = []string{"Customer Name", "Credit Limit", "Current (0-30d)", "31-60d", "61-90d", "90d+", "Total Outstanding"}
			for _, c := range h.arAging {
				rows = append(rows, []string{
					c.CustomerName,
					c.CreditLimit.StringFixed(2),
					c.Buckets.Current.StringFixed(2),
					c.Buckets.Days31to60.StringFixed(2),
					c.Buckets.Days61to90.StringFixed(2),
					c.Buckets.Days90Plus.StringFixed(2),
					c.Buckets.TotalOutstanding.StringFixed(2),
				})
			}
		case "inventory-valuation":
			headers = []string{"SKU", "Barcode", "Product Name", "Category", "Warehouse", "On Hand Qty", "Unit Cost (WAC)", "Total Value (WAC)"}
			for _, v := range h.valuation {
				rows = append(rows, []string{
					v.SKU,
					v.Barcode,
					v.ProductName,
					v.Category,
					v.WarehouseName,
					v.OnHandQty.StringFixed(2),
					v.UnitCostWAC.StringFixed(2),
					v.TotalValuationWAC.StringFixed(2),
				})
			}
		default: // Sales summary default
			headers = []string{"Metric", "Value"}
			rows = [][]string{
				{"Gross Sales", h.salesSummary.GrossSales.StringFixed(2)},
				{"Discounts", h.salesSummary.DiscountAmount.StringFixed(2)},
				{"Net Sales", h.salesSummary.NetSales.StringFixed(2)},
				{"Tax Collected", h.salesSummary.TaxAmount.StringFixed(2)},
				{"Total Revenue", h.salesSummary.TotalRevenue.StringFixed(2)},
				{"Cost of Goods Sold (COGS)", h.salesSummary.COGSAmount.StringFixed(2)},
				{"Gross Profit", h.salesSummary.GrossProfit.StringFixed(2)},
				{"Gross Margin %", h.salesSummary.GrossMarginPct.StringFixed(2) + "%"},
				{"Transactions", fmt.Sprintf("%d", h.salesSummary.TransactionCount)},
				{"Average Basket Value (ATV)", h.salesSummary.AverageTransactionValue.StringFixed(2)},
				{"Units Per Basket (UPT)", h.salesSummary.UnitsPerTransaction.StringFixed(2)},
			}
		}

		csvBytes, err := h.service.GenerateCSVExport(headers, rows)
		if err != nil {
			response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "generating csv export: "+err.Error())
			return
		}

		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"report-%s.csv\"", reportType))
		w.WriteHeader(http.StatusOK)
		w.Write(csvBytes)
		return
	}

	response.JSON(w, http.StatusOK, map[string]string{
		"message": "Export initiated",
		"type":    reportType,
		"format":  format,
	})
}
