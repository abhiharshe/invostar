package reports

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/invostar/invostar/internal/accounting"
	"github.com/invostar/invostar/pkg/authctx"
	"github.com/invostar/invostar/pkg/rbac"
	"github.com/invostar/invostar/pkg/response"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
)

// Handler handles HTTP requests for reporting and analytics.
type Handler struct {
	db             *pgxpool.Pool
	service        *Service
	mockMu         sync.RWMutex
	salesSummary   SalesSummary
	cashierZ       CashierZReport
	arAging        []CustomerAgingRow
	apAging        []VendorAgingRow
	threeWay       []ThreeWayMatchRow
	valuation      []InventoryValuationRow
	lowStock       []LowStockRow
	batchExpiry    []BatchExpiryRow
	abcRows        []ABCClassificationRow
	taxLiability   NetTaxLiabilityReport
	pnlReport      ProfitAndLossReport
	balanceSheet   BalanceSheetReport
	overrides      []ManagerOverrideRow
	authMiddleware func(http.Handler) http.Handler
}

// NewHandler constructs a reports handler with populated initial mock data.
func NewHandler(db *pgxpool.Pool, authMiddleware ...func(http.Handler) http.Handler) *Handler {
	var mw func(http.Handler) http.Handler
	if len(authMiddleware) > 0 {
		mw = authMiddleware[0]
	}
	svc := NewService()
	h := &Handler{
		db:             db,
		authMiddleware: mw,
		service:        svc,
	}
	h.seedMockAnalytics()
	return h
}

// reportDBError logs a failed report query and answers with a safe 500. Reports must not hide a
// failure behind empty or demo numbers.
func reportDBError(w http.ResponseWriter, what string, err error, orgID uuid.UUID) {
	slog.Error(what, "error", err, "organization_id", orgID)
	response.Error(w, http.StatusInternalServerError, "DB_ERROR", "The report could not be produced")
}

func getOrganizationID(r *http.Request) uuid.UUID {
	if id, ok := authctx.FromContext(r.Context()); ok && id.OrganizationID != uuid.Nil {
		return id.OrganizationID
	}
	// No identity: never default to a real tenant. Routers reject such requests earlier
	// (authctx.RequireOrganization); uuid.Nil matches no row.
	return uuid.Nil
}

// Routes registers reporting endpoints.
func (h *Handler) Routes() chi.Router {
	r := chi.NewRouter()

	if h.authMiddleware != nil {
		r.Use(h.authMiddleware)
	}
	r.Use(authctx.RequireOrganization)

	need := rbac.RequirePermission
	needAny := rbac.RequireAnyPermission

	r.With(need(rbac.ReportsAnalyticsView)).Get("/dashboard", h.GetDashboardMetrics)
	r.With(need(rbac.ReportsAnalyticsView)).Get("/sales/daily", h.GetDailySales)
	r.With(needAny(rbac.ReportsAnalyticsView, rbac.PosSessionClose)).Get("/sales/cashier-z", h.GetCashierZReport)
	r.With(need(rbac.ReportsAnalyticsView)).Get("/sales/tender", h.GetTenderBreakdown)
	r.With(need(rbac.ReportsAnalyticsView)).Get("/sales/returns", h.GetReturnsReport)
	r.With(need(rbac.ReportsAnalyticsView)).Get("/sales/hourly-heatmap", h.GetHourlyHeatmap)
	r.With(need(rbac.ReportsAnalyticsView)).Get("/ar/aging", h.GetARAging)
	r.With(need(rbac.ReportsAnalyticsView)).Get("/ar/statement", h.GetCustomerStatement)
	r.With(need(rbac.ReportsAnalyticsView)).Get("/ar/funnel", h.GetSalesFunnel)
	r.With(need(rbac.ReportsAnalyticsView)).Get("/ap/aging", h.GetAPAging)
	r.With(need(rbac.ReportsAnalyticsView)).Get("/ap/3-way-match", h.Get3WayMatchDiscrepancies)
	r.With(need(rbac.ReportsAnalyticsView)).Get("/inventory/valuation", h.GetInventoryValuation)
	r.With(need(rbac.ReportsAnalyticsView)).Get("/inventory/low-stock", h.GetLowStockReport)
	r.With(need(rbac.ReportsAnalyticsView)).Get("/inventory/batch-expiry", h.GetBatchExpiryReport)
	r.With(need(rbac.ReportsAnalyticsView)).Get("/inventory/abc", h.GetABCClassification)
	r.With(need(rbac.ReportsAnalyticsView)).Get("/tax/net-liability", h.GetTaxNetLiability)
	r.With(need(rbac.AccountingReportFinancial)).Get("/financial/pnl", h.GetProfitAndLoss)
	r.With(need(rbac.AccountingReportFinancial)).Get("/financial/balance-sheet", h.GetBalanceSheet)
	r.With(need(rbac.AuditLogView)).Get("/audit/overrides", h.GetManagerOverrides)
	r.With(need(rbac.AuditLogView)).Get("/audit/cash-drawer", h.GetCashDrawerPops)
	r.With(need(rbac.ReportsAnalyticsView)).Get("/export", h.ExportReport)
	r.With(need(rbac.ReportsAnalyticsView)).Post("/export/email", h.EmailReportExport)

	return r
}

func (h *Handler) seedMockAnalytics() {
	h.mockMu.Lock()
	defer h.mockMu.Unlock()

	// Sales metrics
	h.salesSummary = h.service.CalculateSalesMetrics(
		decimal.NewFromFloat(148500.00),
		decimal.NewFromFloat(3200.00),
		decimal.Zero,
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
			decimal.NewFromFloat(50.00), decimal.NewFromFloat(45.00), decimal.NewFromFloat(50.00),
			decimal.NewFromFloat(8.50), decimal.NewFromFloat(8.50),
		),
		h.service.Calculate3WayMatch(
			"PO-2026-0048", "GRN-2026-0044", "BILL-2026-0026",
			"Sunrise Packagers", "SKU-ORG-008",
			decimal.NewFromFloat(200.00), decimal.NewFromFloat(200.00), decimal.NewFromFloat(200.00),
			decimal.NewFromFloat(4.00), decimal.NewFromFloat(4.50),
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
			OnHandQty:          decimal.NewFromFloat(310.00),
			UnitCostWAC:        decimal.NewFromFloat(8.20),
			UnitCostFIFO:       decimal.NewFromFloat(8.50),
			TotalValuationWAC:  decimal.NewFromFloat(2542.00),
			TotalValuationFIFO: decimal.NewFromFloat(2635.00),
		},
	}

	// Low Stock
	h.lowStock = []LowStockRow{
		{
			SKU:                 "SKU-DRY-012",
			ProductName:         "Whole Wheat Fusilli Pasta 500g",
			BranchName:          "Downtown Flagship Store",
			OnHandQty:           decimal.NewFromFloat(12.00),
			InTransitQty:        decimal.NewFromFloat(50.00),
			ReservedQty:         decimal.Zero,
			AvailableQty:        decimal.NewFromFloat(12.00),
			ReorderPoint:        decimal.NewFromFloat(25.00),
			OptimalReorderQty:   decimal.NewFromFloat(100.00),
			SuggestedReorderQty: decimal.NewFromFloat(88.00),
			SupplierName:        "Global Imports Wholesale",
		},
		{
			SKU:                 "SKU-DAI-007",
			ProductName:         "A2 Organic Whole Milk 1L",
			BranchName:          "Downtown Flagship Store",
			OnHandQty:           decimal.NewFromFloat(8.00),
			InTransitQty:        decimal.Zero,
			ReservedQty:         decimal.Zero,
			AvailableQty:        decimal.NewFromFloat(8.00),
			ReorderPoint:        decimal.NewFromFloat(30.00),
			OptimalReorderQty:   decimal.NewFromFloat(60.00),
			SuggestedReorderQty: decimal.NewFromFloat(52.00),
			SupplierName:        "Local Dairy Co-op",
		},
	}

	// Batch Expiry
	h.batchExpiry = []BatchExpiryRow{
		{
			SKU:            "SKU-BAK-003",
			ProductName:    "Fresh Sourdough Loaf 500g",
			BatchNumber:    "LOT-2026-B101",
			ExpirationDate: now.Add(-2 * 24 * time.Hour),
			DaysToExpiry:   -2,
			OnHandQty:      decimal.NewFromFloat(6.00),
			BatchValue:     decimal.NewFromFloat(33.00),
			Status:         "EXPIRED",
		},
		{
			SKU:            "SKU-DAI-002",
			ProductName:    "Greek Style Natural Yogurt 1L",
			BatchNumber:    "LOT-2026-B108",
			ExpirationDate: now.Add(18 * 24 * time.Hour),
			DaysToExpiry:   18,
			OnHandQty:      decimal.NewFromFloat(45.00),
			BatchValue:     decimal.NewFromFloat(247.50),
			Status:         "CRITICAL",
		},
		{
			SKU:            "SKU-BEV-001",
			ProductName:    "Artisan Coffee Beans 1kg",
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
			ProductName:            "Artisan Coffee Beans 1kg",
			AnnualUnitsSold:        decimal.NewFromFloat(3450.00),
			UnitSellingPrice:       decimal.NewFromFloat(28.00),
			AnnualConsumptionValue: decimal.NewFromFloat(96600.00),
			CumulativeValuePct:     decimal.NewFromFloat(65.10),
			ABCGrade:               "A",
		},
		{
			SKU:                    "SKU-SNK-004",
			ProductName:            "Organic Almond Granola Bars",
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
		"Store Rent & Utilities":         decimal.NewFromFloat(12500.00),
		"Staff Salaries & Wages":         decimal.NewFromFloat(18400.00),
		"Payment Gateway & Bank Fees":    decimal.NewFromFloat(1650.00),
		"Depreciation (Fixed Assets)":    decimal.NewFromFloat(2200.00),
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
		"1010 - Operating Cash in Drawers":  decimal.NewFromFloat(4500.00),
		"1020 - Primary Operating Bank":     decimal.NewFromFloat(68450.00),
		"1110 - Accounts Receivable (AR)":   decimal.NewFromFloat(27800.00),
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
	if h.db != nil {
		orgID := getOrganizationID(r)
		ctx := r.Context()

		summary, err := h.loadSalesSummary(ctx, orgID, false)
		if err != nil {
			reportDBError(w, "loading dashboard sales", err, orgID)
			return
		}

		// Last 7 days, POS and invoices together, less what was refunded or credited on the day.
		rows, err := h.db.Query(ctx, `
			SELECT TO_CHAR(d.day, 'Dy'), COALESCE(SUM(s.total), 0), COUNT(s.total) FILTER (WHERE s.is_sale)
			FROM generate_series(CURRENT_DATE - 6, CURRENT_DATE, '1 day'::interval) AS d(day)
			LEFT JOIN (
				SELECT created_at::date AS day, total_amount AS total, TRUE AS is_sale
				FROM pos_orders WHERE organization_id = $1 AND status = 'completed'
				UNION ALL
				SELECT created_at::date, ROUND(total_amount * exchange_rate, 2), TRUE
				FROM invoices WHERE organization_id = $1 AND status != 'cancelled'
				UNION ALL
				SELECT r.day, -r.total, FALSE FROM (`+returnsSQL+`) r
			) s ON s.day = d.day::date
			GROUP BY d.day
			ORDER BY d.day
		`, orgID)
		if err != nil {
			reportDBError(w, "querying weekly sales", err, orgID)
			return
		}
		defer rows.Close()
		sparkline := []map[string]interface{}{}
		for rows.Next() {
			var day string
			var sales decimal.Decimal
			var tx int
			if err := rows.Scan(&day, &sales, &tx); err != nil {
				reportDBError(w, "reading weekly sales", err, orgID)
				return
			}
			f, _ := sales.Float64()
			sparkline = append(sparkline, map[string]interface{}{"date": day, "sales": f, "tx": tx})
		}
		if err := rows.Err(); err != nil {
			reportDBError(w, "reading weekly sales", err, orgID)
			return
		}

		var uncollectedAR, unpaidAP decimal.Decimal
		var openARAccounts, lowStockCount int
		if err := h.db.QueryRow(ctx, `
			SELECT
			  COALESCE((SELECT SUM(ROUND(balance_due * exchange_rate, 2)) FROM invoices
			            WHERE organization_id = $1 AND status IN ('issued', 'partially_paid', 'overdue')), 0),
			  (SELECT COUNT(DISTINCT customer_id) FROM invoices
			   WHERE organization_id = $1 AND status IN ('issued', 'partially_paid', 'overdue') AND balance_due > 0),
			  COALESCE((SELECT SUM(ROUND((total_amount - paid_amount) * exchange_rate, 2)) FROM vendor_bills
			            WHERE organization_id = $1 AND status IN ('unpaid', 'partially_paid')), 0),
			  (SELECT COUNT(*) FROM stock_levels sl
			   JOIN product_variants pv ON pv.id = sl.variant_id
			   JOIN products p ON p.id = pv.product_id
			   WHERE p.organization_id = $1 AND sl.quantity_on_hand <= sl.reorder_point)
		`, orgID).Scan(&uncollectedAR, &openARAccounts, &unpaidAP, &lowStockCount); err != nil {
			reportDBError(w, "loading dashboard balances", err, orgID)
			return
		}

		topProducts, err := h.loadTopProducts(ctx, orgID)
		if err != nil {
			reportDBError(w, "loading top products", err, orgID)
			return
		}

		response.JSON(w, http.StatusOK, map[string]interface{}{
			"summary":          summary,
			"sparkline_sales":  sparkline,
			"uncollected_ar":   uncollectedAR,
			"open_ar_accounts": openARAccounts,
			"unpaid_ap":        unpaidAP,
			"low_stock_skus":   lowStockCount,
			"top_products":     topProducts,
		})
		return
	}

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
	if h.db != nil {
		orgID := getOrganizationID(r)
		data, err := h.loadSalesSummary(r.Context(), orgID, true)
		if err != nil {
			reportDBError(w, "loading daily sales", err, orgID)
			return
		}
		response.JSON(w, http.StatusOK, data)
		return
	}

	h.mockMu.RLock()
	defer h.mockMu.RUnlock()

	response.JSON(w, http.StatusOK, h.salesSummary)
}

// GetCashierZReport returns cashier shift settlement details.
func (h *Handler) GetCashierZReport(w http.ResponseWriter, r *http.Request) {
	if h.db != nil {
		orgID := getOrganizationID(r)
		data, err := h.loadZReport(r.Context(), orgID)
		if err != nil {
			reportDBError(w, "loading Z-report", err, orgID)
			return
		}
		response.JSON(w, http.StatusOK, data)
		return
	}

	h.mockMu.RLock()
	defer h.mockMu.RUnlock()

	response.JSON(w, http.StatusOK, h.cashierZ)
}

// GetTenderBreakdown returns tender payment reconciliation totals.
func (h *Handler) GetTenderBreakdown(w http.ResponseWriter, r *http.Request) {
	if h.db != nil {
		orgID := getOrganizationID(r)
		data, err := h.loadTenders(r.Context(), orgID, nil)
		if err != nil {
			reportDBError(w, "loading tenders", err, orgID)
			return
		}
		response.JSON(w, http.StatusOK, data)
		return
	}

	h.mockMu.RLock()
	defer h.mockMu.RUnlock()

	response.JSON(w, http.StatusOK, h.cashierZ.TenderTotals)
}

// GetReturnsReport returns return slip records.
func (h *Handler) GetReturnsReport(w http.ResponseWriter, r *http.Request) {
	if h.db != nil {
		orgID := getOrganizationID(r)
		ctx := r.Context()

		rows, err := h.db.Query(ctx, `
			SELECT 
				pr.return_number,
				COALESCE(po.order_number, 'N/A'),
				COALESCE(c.name, 'Walk-in Guest'),
				(SELECT COUNT(*) FROM pos_return_items pri WHERE pri.pos_return_id = pr.id),
				pr.total_refund_amount,
				pr.refund_method,
				pr.reason,
				pr.created_at
			FROM pos_returns pr
			LEFT JOIN pos_orders po ON po.id = pr.original_pos_order_id
			LEFT JOIN customers c ON c.id = pr.customer_id
			WHERE pr.organization_id = $1
			ORDER BY pr.created_at DESC
			LIMIT 50
		`, orgID)
		if err != nil {
			reportDBError(w, "querying returns", err, orgID)
			return
		}
		defer rows.Close()
		list := []map[string]interface{}{}
		for rows.Next() {
				var returnNo, orderNo, customer, method, reason string
				var count int
				var amt decimal.Decimal
				var createdAt time.Time
			if err := rows.Scan(&returnNo, &orderNo, &customer, &count, &amt, &method, &reason, &createdAt); err != nil {
				reportDBError(w, "reading returns", err, orgID)
				return
			}
			fAmt, _ := amt.Float64()
			list = append(list, map[string]interface{}{
				"slip_no":       returnNo,
				"receipt_no":    orderNo,
				"customer":      customer,
				"items_count":   count,
				"refund_amount": fAmt,
				"refund_tender": method,
				"reason":        reason,
				"created_at":    createdAt,
			})
		}
		if err := rows.Err(); err != nil {
			reportDBError(w, "reading returns", err, orgID)
			return
		}
		response.JSON(w, http.StatusOK, list)
		return
	}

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

// GetHourlyHeatmap returns POS sales by hour of day. A refund reduces the hour of the original sale, so
// the figures show which hours bring in sales that last; the count is still the sales made.
func (h *Handler) GetHourlyHeatmap(w http.ResponseWriter, r *http.Request) {
	if h.db != nil {
		orgID := getOrganizationID(r)
		ctx := r.Context()

		rows, err := h.db.Query(ctx, `
			SELECT 
				TO_CHAR(o.created_at, 'HH24:00') AS hr,
				COALESCE(SUM(o.total_amount - COALESCE(r.refunded, 0)), 0) AS total_sales,
				COUNT(*) AS tx_count
			FROM pos_orders o
			LEFT JOIN (
				SELECT original_pos_order_id, SUM(total_refund_amount) AS refunded
				FROM pos_returns
				WHERE organization_id = $1
				GROUP BY original_pos_order_id
			) r ON r.original_pos_order_id = o.id
			WHERE o.organization_id = $1 AND o.status = 'completed'
			GROUP BY hr
			ORDER BY hr ASC
		`, orgID)
		if err != nil {
			reportDBError(w, "querying hourly sales", err, orgID)
			return
		}
		defer rows.Close()
		heatmap := []map[string]interface{}{}
		for rows.Next() {
			var hr string
			var sales decimal.Decimal
			var count int
			if err := rows.Scan(&hr, &sales, &count); err != nil {
				reportDBError(w, "reading hourly sales", err, orgID)
				return
			}
			fSales, _ := sales.Float64()
			heatmap = append(heatmap, map[string]interface{}{"hour": hr, "sales": fSales, "count": count})
		}
		if err := rows.Err(); err != nil {
			reportDBError(w, "reading hourly sales", err, orgID)
			return
		}
		response.JSON(w, http.StatusOK, heatmap)
		return
	}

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
	if h.db != nil {
		orgID := getOrganizationID(r)
		data, err := h.loadARAging(r.Context(), orgID)
		if err != nil {
			reportDBError(w, "loading AR aging", err, orgID)
			return
		}
		response.JSON(w, http.StatusOK, data)
		return
	}

	h.mockMu.RLock()
	defer h.mockMu.RUnlock()

	response.JSON(w, http.StatusOK, h.arAging)
}

// GetCustomerStatement returns customer chronological ledger.
func (h *Handler) GetCustomerStatement(w http.ResponseWriter, r *http.Request) {
	if h.db != nil {
		orgID := getOrganizationID(r)
		ctx := r.Context()

		var custID uuid.UUID
		var custName string
		if raw := r.URL.Query().Get("customer_id"); raw != "" {
			id, err := uuid.Parse(raw)
			if err != nil {
				response.Error(w, http.StatusBadRequest, "INVALID_ID", "Invalid customer ID format")
				return
			}
			err = h.db.QueryRow(ctx, `SELECT id, name FROM customers WHERE id = $1 AND organization_id = $2`, id, orgID).Scan(&custID, &custName)
			if errors.Is(err, pgx.ErrNoRows) {
				response.Error(w, http.StatusNotFound, "NOT_FOUND", "Customer not found")
				return
			}
			if err != nil {
				reportDBError(w, "loading statement customer", err, orgID)
				return
			}
		} else {
			// No customer chosen: the organization's oldest one, or an empty statement if it has none.
			err := h.db.QueryRow(ctx, `SELECT id, name FROM customers WHERE organization_id = $1 ORDER BY created_at, id LIMIT 1`, orgID).Scan(&custID, &custName)
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				reportDBError(w, "loading statement customer", err, orgID)
				return
			}
		}

		txs := []map[string]interface{}{}
		running := decimal.Zero
		if custID != uuid.Nil {
			rows, err := h.db.Query(ctx, `
				SELECT created_at, 'INVOICE', invoice_number, ROUND(total_amount * exchange_rate, 2), 0::numeric
				FROM invoices
				WHERE organization_id = $1 AND customer_id = $2 AND status != 'cancelled'
				UNION ALL
				SELECT ip.payment_date::timestamptz, 'PAYMENT', ip.payment_number, 0::numeric, ROUND(ip.amount * inv.exchange_rate, 2)
				FROM invoice_payments ip
				JOIN invoices inv ON inv.id = ip.invoice_id
				WHERE inv.organization_id = $1 AND inv.customer_id = $2 AND inv.status != 'cancelled'
				ORDER BY 1 ASC
			`, orgID, custID)
			if err != nil {
				reportDBError(w, "querying customer statement", err, orgID)
				return
			}
			defer rows.Close()
			for rows.Next() {
				var date time.Time
				var txType, ref string
				var debit, credit decimal.Decimal
				if err := rows.Scan(&date, &txType, &ref, &debit, &credit); err != nil {
					reportDBError(w, "reading customer statement", err, orgID)
					return
				}
				running = running.Add(debit).Sub(credit)
				fDeb, _ := debit.Float64()
				fCred, _ := credit.Float64()
				fRun, _ := running.Float64()
				txs = append(txs, map[string]interface{}{
					"date": date.Format("2006-01-02"), "type": txType, "ref": ref,
					"debit": fDeb, "credit": fCred, "balance": fRun,
				})
			}
			if err := rows.Err(); err != nil {
				reportDBError(w, "reading customer statement", err, orgID)
				return
			}
		}
		fClose, _ := running.Float64()
		response.JSON(w, http.StatusOK, map[string]interface{}{
			"customer_name":   custName,
			"opening_balance": 0.00,
			"transactions":    txs,
			"closing_balance": fClose,
		})
		return
	}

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
	if h.db != nil {
		orgID := getOrganizationID(r)
		ctx := r.Context()

		var qCount, qConvCount, invCount, invPaidCount int64
		var qVal, qConvVal, invVal, invPaidVal decimal.Decimal

		if err := h.db.QueryRow(ctx, `
			SELECT q.n, q.total, q.conv_n, q.conv_total, i.n, i.total, i.paid_n, i.paid_total
			FROM (
				SELECT COUNT(*) AS n, COALESCE(SUM(ROUND(total_amount * exchange_rate, 2)), 0) AS total,
				       COUNT(*) FILTER (WHERE status IN ('accepted', 'converted')) AS conv_n,
				       COALESCE(SUM(ROUND(total_amount * exchange_rate, 2)) FILTER (WHERE status IN ('accepted', 'converted')), 0) AS conv_total
				FROM quotations WHERE organization_id = $1
			) q, (
				SELECT COUNT(*) AS n, COALESCE(SUM(ROUND(total_amount * exchange_rate, 2)), 0) AS total,
				       COUNT(*) FILTER (WHERE status = 'paid') AS paid_n,
				       COALESCE(SUM(ROUND(total_amount * exchange_rate, 2)) FILTER (WHERE status = 'paid'), 0) AS paid_total
				FROM invoices WHERE organization_id = $1 AND status != 'cancelled'
			) i
		`, orgID).Scan(&qCount, &qVal, &qConvCount, &qConvVal, &invCount, &invVal, &invPaidCount, &invPaidVal); err != nil {
			reportDBError(w, "querying sales funnel", err, orgID)
			return
		}

		funnel := []map[string]interface{}{}
		if qCount > 0 || invCount > 0 {
			// Conversion is relative to the number of quotations; without any there is none to show.
			stage := func(name string, n int64, value decimal.Decimal) map[string]interface{} {
				var pct interface{}
				if qCount > 0 {
					pct = math.Round(float64(n)/float64(qCount)*1000) / 10
				}
				f, _ := value.Float64()
				return map[string]interface{}{"stage": name, "count": n, "value": f, "conversion_pct": pct}
			}
			funnel = append(funnel,
				stage("Quotations Created", qCount, qVal),
				stage("Quotations Approved", qConvCount, qConvVal),
				stage("Invoices Issued", invCount, invVal),
				stage("Fully Paid", invPaidCount, invPaidVal))
		}
		response.JSON(w, http.StatusOK, funnel)
		return
	}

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
	if h.db != nil {
		orgID := getOrganizationID(r)
		ctx := r.Context()

		rows, err := h.db.Query(ctx, `
			SELECT 
				v.id,
				v.name,
				COALESCE(v.payment_terms_days, 30),
				MIN(vb.due_date) AS earliest_due,
				COALESCE(SUM(CASE WHEN CURRENT_DATE - vb.due_date <= 30 THEN ROUND((vb.total_amount - vb.paid_amount) * vb.exchange_rate, 2) ELSE 0 END), 0) AS cur_bucket,
				COALESCE(SUM(CASE WHEN CURRENT_DATE - vb.due_date > 30 AND CURRENT_DATE - vb.due_date <= 60 THEN ROUND((vb.total_amount - vb.paid_amount) * vb.exchange_rate, 2) ELSE 0 END), 0) AS b31_60,
				COALESCE(SUM(CASE WHEN CURRENT_DATE - vb.due_date > 60 AND CURRENT_DATE - vb.due_date <= 90 THEN ROUND((vb.total_amount - vb.paid_amount) * vb.exchange_rate, 2) ELSE 0 END), 0) AS b61_90,
				COALESCE(SUM(CASE WHEN CURRENT_DATE - vb.due_date > 90 THEN ROUND((vb.total_amount - vb.paid_amount) * vb.exchange_rate, 2) ELSE 0 END), 0) AS b90_plus,
				COALESCE(SUM(ROUND((vb.total_amount - vb.paid_amount) * vb.exchange_rate, 2)), 0) AS total_outstanding
			FROM vendors v
			JOIN vendor_bills vb ON vb.vendor_id = v.id
			WHERE vb.organization_id = $1 AND vb.status IN ('unpaid', 'partially_paid') AND (vb.total_amount - vb.paid_amount) > 0
			GROUP BY v.id, v.name, v.payment_terms_days
			ORDER BY total_outstanding DESC
		`, orgID)
		if err != nil {
			reportDBError(w, "querying AP aging", err, orgID)
			return
		}
		defer rows.Close()
		list := []VendorAgingRow{}
		for rows.Next() {
			var vend VendorAgingRow
			var terms int
			var earliest time.Time
			b := &vend.Buckets
			if err := rows.Scan(&vend.VendorID, &vend.VendorName, &terms, &earliest,
				&b.Current, &b.Days31to60, &b.Days61to90, &b.Days90Plus, &b.TotalOutstanding); err != nil {
				reportDBError(w, "reading AP aging", err, orgID)
				return
			}
			vend.PaymentTerms = fmt.Sprintf("Net %d", terms)
			vend.EarliestDueDate = &earliest
			list = append(list, vend)
		}
		if err := rows.Err(); err != nil {
			reportDBError(w, "reading AP aging", err, orgID)
			return
		}
		response.JSON(w, http.StatusOK, list)
		return
	}

	h.mockMu.RLock()
	defer h.mockMu.RUnlock()

	response.JSON(w, http.StatusOK, h.apAging)
}

// Get3WayMatchDiscrepancies returns PO vs GRN vs Bill variance audit.
func (h *Handler) Get3WayMatchDiscrepancies(w http.ResponseWriter, r *http.Request) {
	if h.db != nil {
		orgID := getOrganizationID(r)

		// Billed quantities are not stored per line, so the price and quantity check is the one made
		// when the bill was entered (is_flagged); received value is at the order's unit cost, before tax.
		rows, err := h.db.Query(r.Context(), `
			SELECT po.po_number,
			       COALESCE((SELECT string_agg(g.grn_number, ', ' ORDER BY g.received_at) FROM goods_received_notes g
			                 WHERE g.purchase_order_id = po.id AND g.organization_id = $1), ''),
			       vb.bill_number, v.name, vb.currency_code, po.total_amount,
			       COALESCE((SELECT ROUND(SUM(i.quantity_received * i.unit_cost), 2) FROM purchase_order_items i
			                 WHERE i.purchase_order_id = po.id), 0),
			       vb.total_amount, vb.is_flagged, COALESCE(vb.variance_notes, '')
			FROM vendor_bills vb
			JOIN vendors v ON v.id = vb.vendor_id
			JOIN purchase_orders po ON po.id = vb.purchase_order_id AND po.organization_id = $1
			WHERE vb.organization_id = $1
			ORDER BY vb.is_flagged DESC, vb.created_at DESC
			LIMIT 100
		`, orgID)
		if err != nil {
			reportDBError(w, "querying 3-way match", err, orgID)
			return
		}
		defer rows.Close()
		list := []BillMatchRow{}
		for rows.Next() {
			var m BillMatchRow
			var flagged bool
			if err := rows.Scan(&m.PONumber, &m.GRNNumber, &m.BillNumber, &m.VendorName, &m.CurrencyCode,
				&m.OrderedTotal, &m.ReceivedValue, &m.BilledTotal, &flagged, &m.Notes); err != nil {
				reportDBError(w, "reading 3-way match", err, orgID)
				return
			}
			switch {
			case flagged:
				m.Status = "FLAGGED"
			case m.GRNNumber == "":
				m.Status = "NOT_RECEIVED"
			default:
				m.Status = "NOT_FLAGGED"
			}
			list = append(list, m)
		}
		if err := rows.Err(); err != nil {
			reportDBError(w, "reading 3-way match", err, orgID)
			return
		}
		response.JSON(w, http.StatusOK, list)
		return
	}

	h.mockMu.RLock()
	defer h.mockMu.RUnlock()

	response.JSON(w, http.StatusOK, h.threeWay)
}

// GetInventoryValuation returns WAC and FIFO inventory valuation.
func (h *Handler) GetInventoryValuation(w http.ResponseWriter, r *http.Request) {
	if h.db != nil {
		orgID := getOrganizationID(r)
		data, err := h.loadValuation(r.Context(), orgID)
		if err != nil {
			reportDBError(w, "loading valuation", err, orgID)
			return
		}
		response.JSON(w, http.StatusOK, data)
		return
	}

	h.mockMu.RLock()
	defer h.mockMu.RUnlock()

	response.JSON(w, http.StatusOK, h.valuation)
}

// GetLowStockReport returns items below reorder points.
func (h *Handler) GetLowStockReport(w http.ResponseWriter, r *http.Request) {
	if h.db != nil {
		orgID := getOrganizationID(r)
		ctx := r.Context()

		rows, err := h.db.Query(ctx, `
			SELECT 
				pv.sku,
				p.name,
				b.name,
				sl.quantity_on_hand,
				COALESCE(sl.quantity_reserved, 0),
				sl.reorder_point,
				sl.reorder_quantity
			FROM stock_levels sl
			JOIN product_variants pv ON pv.id = sl.variant_id
			JOIN products p ON p.id = pv.product_id
			JOIN warehouses w ON w.id = sl.warehouse_id
			JOIN branches b ON b.id = w.branch_id
			WHERE p.organization_id = $1 AND sl.quantity_on_hand <= sl.reorder_point
			ORDER BY sl.quantity_on_hand ASC
		`, orgID)
		if err != nil {
			reportDBError(w, "querying low stock", err, orgID)
			return
		}
		defer rows.Close()
		list := []LowStockRow{}
		for rows.Next() {
			var row LowStockRow
			if err := rows.Scan(&row.SKU, &row.ProductName, &row.BranchName, &row.OnHandQty, &row.ReservedQty,
				&row.ReorderPoint, &row.OptimalReorderQty); err != nil {
				reportDBError(w, "reading low stock", err, orgID)
				return
			}
			row.AvailableQty = row.OnHandQty.Sub(row.ReservedQty)
			row.SuggestedReorderQty = decimal.Max(row.ReorderPoint.Sub(row.AvailableQty), decimal.Zero)
			list = append(list, row)
		}
		if err := rows.Err(); err != nil {
			reportDBError(w, "reading low stock", err, orgID)
			return
		}
		response.JSON(w, http.StatusOK, list)
		return
	}

	h.mockMu.RLock()
	defer h.mockMu.RUnlock()

	response.JSON(w, http.StatusOK, h.lowStock)
}

// GetBatchExpiryReport returns lot expiration schedules.
func (h *Handler) GetBatchExpiryReport(w http.ResponseWriter, r *http.Request) {
	if h.db != nil {
		orgID := getOrganizationID(r)
		rows, err := h.db.Query(r.Context(), `
			SELECT sb.batch_number, COALESCE(pv.sku, ''), COALESCE(p.name, ''),
			       COALESCE(sb.expiry_date, CURRENT_DATE), sb.quantity_on_hand, sb.unit_cost
			FROM stock_batches sb
			JOIN product_variants pv ON pv.id = sb.variant_id AND pv.organization_id = sb.organization_id
			JOIN products p ON p.id = pv.product_id AND p.organization_id = sb.organization_id
			WHERE sb.organization_id = $1 AND sb.quantity_on_hand > 0 AND sb.expiry_date IS NOT NULL
			ORDER BY sb.expiry_date ASC
		`, orgID)
		if err != nil {
			reportDBError(w, "querying batch expiry report", err, orgID)
			return
		}
		defer rows.Close()
		out := make([]map[string]interface{}, 0)
		today := time.Now().UTC().Truncate(24 * time.Hour)
		for rows.Next() {
			var batchNo, sku, productName string
			var expiry time.Time
			var qty, unitCost decimal.Decimal
			if err := rows.Scan(&batchNo, &sku, &productName, &expiry, &qty, &unitCost); err != nil {
				reportDBError(w, "reading batch expiry report", err, orgID)
				return
			}
			days := int(expiry.UTC().Truncate(24*time.Hour).Sub(today).Hours() / 24)
			status := "OK"
			if days < 0 {
				status = "EXPIRED"
			} else if days <= 30 {
				status = "EXPIRING_SOON"
			}
			out = append(out, map[string]interface{}{
				"batch_number":    batchNo,
				"sku":             sku,
				"product_name":    productName,
				"expiry_date":     expiry.Format("2006-01-02"),
				"days_to_expiry":  days,
				"quantity":        qty,
				"unit_cost":       unitCost,
				"valuation_at_risk": qty.Mul(unitCost).Round(2),
				"status":          status,
			})
		}
		if err := rows.Err(); err != nil {
			reportDBError(w, "reading batch expiry report", err, orgID)
			return
		}
		response.JSON(w, http.StatusOK, out)
		return
	}

	h.mockMu.RLock()
	defer h.mockMu.RUnlock()

	response.JSON(w, http.StatusOK, h.batchExpiry)
}

// GetABCClassification returns Pareto 80/20 inventory ranking.
func (h *Handler) GetABCClassification(w http.ResponseWriter, r *http.Request) {
	if h.db != nil {
		orgID := getOrganizationID(r)
		data, err := h.loadTopProducts(r.Context(), orgID)
		if err != nil {
			reportDBError(w, "loading ABC classification", err, orgID)
			return
		}
		response.JSON(w, http.StatusOK, data)
		return
	}

	h.mockMu.RLock()
	defer h.mockMu.RUnlock()

	response.JSON(w, http.StatusOK, h.abcRows)
}

// GetTaxNetLiability returns Output tax vs Input tax credit calculation.
func (h *Handler) GetTaxNetLiability(w http.ResponseWriter, r *http.Request) {
	if h.db != nil {
		orgID := getOrganizationID(r)
		ctx := r.Context()

		var outPosTax, outInvTax, outReversed, inTax, inReversed decimal.Decimal
		if err := h.db.QueryRow(ctx, `SELECT COALESCE(SUM(tax_amount), 0) FROM pos_orders WHERE organization_id = $1 AND status = 'completed'`, orgID).Scan(&outPosTax); err != nil {
			reportDBError(w, "summing POS tax", err, orgID)
			return
		}
		if err := h.db.QueryRow(ctx, `SELECT COALESCE(SUM(ROUND(tax_amount * exchange_rate, 2)), 0) FROM invoices WHERE organization_id = $1 AND status != 'cancelled'`, orgID).Scan(&outInvTax); err != nil {
			reportDBError(w, "summing invoice tax", err, orgID)
			return
		}
		if err := h.db.QueryRow(ctx, `SELECT COALESCE(SUM(r.tax), 0) FROM (`+returnsSQL+`) r`, orgID).Scan(&outReversed); err != nil {
			reportDBError(w, "summing refunded tax", err, orgID)
			return
		}
		// Input tax: tax on purchase orders that are approved or received (not drafts or cancelled).
		if err := h.db.QueryRow(ctx, `
			SELECT COALESCE(SUM(ROUND(tax_amount * exchange_rate, 2)), 0)
			FROM purchase_orders
			WHERE organization_id = $1 AND status IN ('approved', 'partially_received', 'received')
		`, orgID).Scan(&inTax); err != nil {
			reportDBError(w, "summing input tax", err, orgID)
			return
		}
		// Only tax recorded on a debit note's lines is reversed. An amount-only note has no tax split,
		// and its journal entry posts none, so none is estimated here.
		if err := h.db.QueryRow(ctx, `
			SELECT COALESCE(SUM(ROUND(n.tax * vb.exchange_rate, 2)), 0)
			FROM (
				SELECT dn.vendor_bill_id, SUM(i.tax_amount) AS tax
				FROM debit_notes dn
				JOIN debit_note_items i ON i.debit_note_id = dn.id
				WHERE dn.organization_id = $1
				GROUP BY dn.id, dn.vendor_bill_id
			) n
			JOIN vendor_bills vb ON vb.id = n.vendor_bill_id AND vb.organization_id = $1
		`, orgID).Scan(&inReversed); err != nil {
			reportDBError(w, "summing debit note tax", err, orgID)
			return
		}

		response.JSON(w, http.StatusOK, h.service.CalculateNetTaxLiability(
			"All time", outPosTax, outInvTax, outReversed, inTax, inReversed))
		return
	}

	h.mockMu.RLock()
	defer h.mockMu.RUnlock()

	response.JSON(w, http.StatusOK, h.taxLiability)
}

// GetProfitAndLoss returns income statement report. Year-end closing entries are left out: they move
// a year's profit to retained earnings and would bring every closed year to zero. ?fiscal_year_id= limits it to entries dated in that year.
func (h *Handler) GetProfitAndLoss(w http.ResponseWriter, r *http.Request) {
	if h.db != nil {
		orgID := getOrganizationID(r)
		ctx := r.Context()

		// Nil bounds mean all time.
		period := "All time"
		var from, to *time.Time
		if raw := r.URL.Query().Get("fiscal_year_id"); raw != "" {
			yearID, err := uuid.Parse(raw)
			if err != nil {
				response.Error(w, http.StatusBadRequest, "INVALID_ID", "Invalid fiscal year ID")
				return
			}
			err = h.db.QueryRow(ctx, `SELECT name, start_date, end_date FROM fiscal_years WHERE id = $1 AND organization_id = $2`,
				yearID, orgID).Scan(&period, &from, &to)
			if errors.Is(err, pgx.ErrNoRows) {
				response.Error(w, http.StatusNotFound, "NOT_FOUND", "Fiscal year not found")
				return
			}
			if err != nil {
				reportDBError(w, "loading fiscal year", err, orgID)
				return
			}
		}

		var rev, cogs decimal.Decimal
		if err := h.db.QueryRow(ctx, `
			SELECT COALESCE(SUM(jl.credit - jl.debit), 0)
			FROM journal_lines jl
			JOIN accounts a ON a.id = jl.account_id
			JOIN journal_entries je ON je.id = jl.journal_entry_id
			WHERE a.organization_id = $1 AND je.reference_type <> $2
			  AND ($3::date IS NULL OR je.entry_date BETWEEN $3 AND $4)
			  AND a.account_type = 'revenue'
		`, orgID, accounting.RefTypeYearEndClose, from, to).Scan(&rev); err != nil {
			reportDBError(w, "summing revenue", err, orgID)
			return
		}
		if err := h.db.QueryRow(ctx, `
			SELECT COALESCE(SUM(jl.debit - jl.credit), 0)
			FROM journal_lines jl
			JOIN accounts a ON a.id = jl.account_id
			JOIN journal_entries je ON je.id = jl.journal_entry_id
			WHERE a.organization_id = $1 AND je.reference_type <> $2
			  AND ($3::date IS NULL OR je.entry_date BETWEEN $3 AND $4)
			  AND a.account_number LIKE '5%'
		`, orgID, accounting.RefTypeYearEndClose, from, to).Scan(&cogs); err != nil {
			reportDBError(w, "summing COGS", err, orgID)
			return
		}

		opexMap := make(map[string]decimal.Decimal)
		rows, err := h.db.Query(ctx, `
			SELECT a.name, COALESCE(SUM(jl.debit - jl.credit), 0)
			FROM journal_lines jl
			JOIN accounts a ON a.id = jl.account_id
			JOIN journal_entries je ON je.id = jl.journal_entry_id
			WHERE a.organization_id = $1 AND je.reference_type <> $2
			  AND ($3::date IS NULL OR je.entry_date BETWEEN $3 AND $4)
			  AND a.account_type = 'expense' AND a.account_number NOT LIKE '5%'
			GROUP BY a.name
		`, orgID, accounting.RefTypeYearEndClose, from, to)
		if err != nil {
			reportDBError(w, "summing operating expenses", err, orgID)
			return
		}
		defer rows.Close()
		for rows.Next() {
			var name string
			var amt decimal.Decimal
			if err := rows.Scan(&name, &amt); err != nil {
				reportDBError(w, "reading operating expenses", err, orgID)
				return
			}
			opexMap[name] = amt
		}
		if err := rows.Err(); err != nil {
			reportDBError(w, "reading operating expenses", err, orgID)
			return
		}

		response.JSON(w, http.StatusOK, h.service.CalculateProfitAndLoss(
			period, rev, decimal.Zero, decimal.Zero, cogs, decimal.Zero, decimal.Zero, opexMap, decimal.Zero))
		return
	}

	h.mockMu.RLock()
	defer h.mockMu.RUnlock()

	response.JSON(w, http.StatusOK, h.pnlReport)
}

// GetBalanceSheet returns the balance sheet financial statement. ?as_of=YYYY-MM-DD leaves out entries
// dated after that day; without it every posted entry counts.
func (h *Handler) GetBalanceSheet(w http.ResponseWriter, r *http.Request) {
	if h.db != nil {
		orgID := getOrganizationID(r)
		ctx := r.Context()

		asOf := time.Now().UTC()
		var cutoff *time.Time
		if raw := r.URL.Query().Get("as_of"); raw != "" {
			day, err := time.Parse(time.DateOnly, raw)
			if err != nil {
				response.Error(w, http.StatusBadRequest, "INVALID_DATE", "as_of must be a date (YYYY-MM-DD)")
				return
			}
			asOf, cutoff = day, &day
		}

		curAssets := make(map[string]decimal.Decimal)
		nonCurAssets := make(map[string]decimal.Decimal)
		curLiab := make(map[string]decimal.Decimal)
		nonCurLiab := make(map[string]decimal.Decimal)

		rows, err := h.db.Query(ctx, `
			SELECT a.account_number, a.name, a.account_type,
			       COALESCE(SUM(CASE
			           WHEN a.account_type IN ('asset', 'expense') THEN (jl.debit - jl.credit)
			           ELSE (jl.credit - jl.debit)
			       END), 0) AS balance
			FROM accounts a
			LEFT JOIN (journal_lines jl JOIN journal_entries je ON je.id = jl.journal_entry_id)
			       ON jl.account_id = a.id AND ($2::date IS NULL OR je.entry_date <= $2)
			WHERE a.organization_id = $1
			GROUP BY a.id, a.account_number, a.name, a.account_type
		`, orgID, cutoff)
		if err != nil {
			reportDBError(w, "querying balance sheet", err, orgID)
			return
		}
		defer rows.Close()
		var totalAsset, totalLiab decimal.Decimal
		for rows.Next() {
			var num, name, accType string
			var bal decimal.Decimal
			if err := rows.Scan(&num, &name, &accType, &bal); err != nil {
				reportDBError(w, "reading balance sheet", err, orgID)
				return
			}
			lbl := fmt.Sprintf("%s - %s", num, name)
			switch accType {
			case "asset":
				totalAsset = totalAsset.Add(bal)
				if num < "1500" {
					curAssets[lbl] = bal
				} else {
					nonCurAssets[lbl] = bal
				}
			case "liability":
				totalLiab = totalLiab.Add(bal)
				if num < "2500" {
					curLiab[lbl] = bal
				} else {
					nonCurLiab[lbl] = bal
				}
			}
		}
		if err := rows.Err(); err != nil {
			reportDBError(w, "reading balance sheet", err, orgID)
			return
		}

		// Equity is still the balancing figure (assets less liabilities), not read from the equity
		// and revenue/expense accounts; see PROJECT_STATE.md.
		response.JSON(w, http.StatusOK, h.service.CalculateBalanceSheet(
			asOf, curAssets, nonCurAssets, decimal.Zero, curLiab, nonCurLiab,
			decimal.Zero, decimal.Zero, totalAsset.Sub(totalLiab)))
		return
	}

	h.mockMu.RLock()
	defer h.mockMu.RUnlock()

	response.JSON(w, http.StatusOK, h.balanceSheet)
}

// GetManagerOverrides returns cashier counter override audit trail.
func (h *Handler) GetManagerOverrides(w http.ResponseWriter, r *http.Request) {
	// The POS does not record override events yet, so there are none to report.
	if h.db != nil {
		response.JSON(w, http.StatusOK, []ManagerOverrideRow{})
		return
	}

	h.mockMu.RLock()
	defer h.mockMu.RUnlock()

	response.JSON(w, http.StatusOK, h.overrides)
}

// GetCashDrawerPops returns no-sale drawer kick log.
func (h *Handler) GetCashDrawerPops(w http.ResponseWriter, r *http.Request) {
	// Drawer openings are not recorded yet, so there are none to report.
	if h.db != nil {
		response.JSON(w, http.StatusOK, []map[string]interface{}{})
		return
	}

	now := time.Now()
	pops := []map[string]interface{}{
		{
			"timestamp": now.Add(-90 * time.Minute),
			"branch":    "Downtown Flagship Store",
			"register":  "POS Register 01",
			"cashier":   "Sarah Jenkins",
			"trigger":   "F12 Hotkey",
			"reason":    "Customer Change Making ($50 bill broken)",
		},
		{
			"timestamp": now.Add(-5 * time.Hour),
			"branch":    "Downtown Flagship Store",
			"register":  "POS Register 02",
			"cashier":   "David Lin",
			"trigger":   "Manager Manual Pop",
			"reason":    "Mid-day Cash Drop inspection",
		},
	}
	response.JSON(w, http.StatusOK, pops)
}

// exportData gathers what a CSV or thermal export prints: the organization's own records, or the
// built-in samples when the handler runs without a database (unit tests only).
type exportData struct {
	summary   SalesSummary
	arAging   []CustomerAgingRow
	valuation []InventoryValuationRow
	shift     *CashierZReport
	storeName string
	currency  string
}

func (h *Handler) loadExportData(ctx context.Context, orgID uuid.UUID, reportType string) (exportData, error) {
	if h.db == nil {
		h.mockMu.RLock()
		defer h.mockMu.RUnlock()
		shift := h.cashierZ
		return exportData{h.salesSummary, h.arAging, h.valuation, &shift, "Invostar", "USD"}, nil
	}

	var d exportData
	var err error
	switch reportType {
	case "cashier-z":
		if d.shift, err = h.loadZReport(ctx, orgID); err != nil {
			return d, err
		}
		if err = h.db.QueryRow(ctx, `SELECT name FROM organizations WHERE id = $1`, orgID).Scan(&d.storeName); err != nil {
			return d, fmt.Errorf("loading organization name: %w", err)
		}
		d.currency, err = accounting.BaseCurrency(ctx, h.db, orgID)
	case "ar-aging":
		d.arAging, err = h.loadARAging(ctx, orgID)
	case "inventory-valuation":
		d.valuation, err = h.loadValuation(ctx, orgID)
	default:
		d.summary, err = h.loadSalesSummary(ctx, orgID, false)
	}
	return d, err
}

// ExportReport generates CSV, ESC/POS thermal text, or JSON.
func (h *Handler) ExportReport(w http.ResponseWriter, r *http.Request) {
	reportType := r.URL.Query().Get("type")
	format := r.URL.Query().Get("format")
	if format == "" {
		format = "csv"
	}
	thermal := format == "thermal" && reportType == "cashier-z"

	if !thermal && format != "csv" {
		response.JSON(w, http.StatusOK, map[string]string{
			"message": "Export initiated",
			"type":    reportType,
			"format":  format,
		})
		return
	}

	orgID := getOrganizationID(r)
	data, err := h.loadExportData(r.Context(), orgID, reportType)
	if err != nil {
		reportDBError(w, "loading export data", err, orgID)
		return
	}

	if thermal {
		if data.shift == nil {
			response.Error(w, http.StatusNotFound, "NO_SHIFT", "No cashier shift has been opened yet")
			return
		}
		slip := h.service.GenerateThermalZReport(*data.shift, data.storeName, data.currency)
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Content-Disposition", "attachment; filename=\"cashier-z-slip.txt\"")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(slip))
		return
	}

	var headers []string
	var rows [][]string

	switch reportType {
	case "ar-aging":
		headers = []string{"Customer Name", "Credit Limit", "Current (0-30d)", "31-60d", "61-90d", "90d+", "Total Outstanding"}
		for _, c := range data.arAging {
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
		headers = []string{"SKU", "Barcode", "Product Name", "Category", "Warehouse", "On Hand Qty", "Unit Cost", "Total Value"}
		for _, v := range data.valuation {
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
		sum := data.summary
		headers = []string{"Metric", "Value"}
		rows = [][]string{
			{"Gross Sales", sum.GrossSales.StringFixed(2)},
			{"Discounts", sum.DiscountAmount.StringFixed(2)},
			{"Returns and Credit Notes", sum.ReturnsAmount.StringFixed(2)},
			{"Net Sales", sum.NetSales.StringFixed(2)},
			{"Tax Collected", sum.TaxAmount.StringFixed(2)},
			{"Total Revenue", sum.TotalRevenue.StringFixed(2)},
			{"Cost of Goods Sold (COGS)", sum.COGSAmount.StringFixed(2)},
			{"Gross Profit", sum.GrossProfit.StringFixed(2)},
			{"Gross Margin %", sum.GrossMarginPct.StringFixed(2) + "%"},
			{"Transactions", fmt.Sprintf("%d", sum.TransactionCount)},
			{"Average Basket Value (ATV)", sum.AverageTransactionValue.StringFixed(2)},
			{"Units Per Basket (UPT)", sum.UnitsPerTransaction.StringFixed(2)},
		}
	}

	csvBytes, err := h.service.GenerateCSVExport(headers, rows)
	if err != nil {
		slog.Error("generating csv export", "error", err, "organization_id", orgID)
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "The export could not be produced")
		return
	}

	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"report-%s.csv\"", reportType))
	w.WriteHeader(http.StatusOK)
	w.Write(csvBytes)
}
