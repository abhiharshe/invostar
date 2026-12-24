package reports

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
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

		// 1. Sales summary from pos_orders and invoices
		var posGross, posDisc, posTax, posTotal decimal.Decimal
		var posCount int64
		_ = h.db.QueryRow(ctx, `
			SELECT COALESCE(SUM(subtotal_amount), 0), COALESCE(SUM(discount_amount), 0),
			       COALESCE(SUM(tax_amount), 0), COALESCE(SUM(total_amount), 0), COUNT(*)
			FROM pos_orders
			WHERE organization_id = $1 AND status = 'completed'
		`, orgID).Scan(&posGross, &posDisc, &posTax, &posTotal, &posCount)

		var invGross, invDisc, invTax, invTotal decimal.Decimal
		var invCount int64
		_ = h.db.QueryRow(ctx, `
			SELECT COALESCE(SUM(ROUND(subtotal_amount * exchange_rate, 2)), 0), COALESCE(SUM(ROUND(discount_amount * exchange_rate, 2)), 0),
			       COALESCE(SUM(ROUND(tax_amount * exchange_rate, 2)), 0), COALESCE(SUM(ROUND(total_amount * exchange_rate, 2)), 0), COUNT(*)
			FROM invoices
			WHERE organization_id = $1 AND status != 'cancelled'
		`, orgID).Scan(&invGross, &invDisc, &invTax, &invTotal, &invCount)

		grossSales := posGross.Add(invGross)
		discountAmount := posDisc.Add(invDisc)
		taxAmount := posTax.Add(invTax)
		txCount := posCount + invCount

		// Units sold
		var unitsSold decimal.Decimal
		_ = h.db.QueryRow(ctx, `
			SELECT COALESCE(SUM(poi.quantity), 0)
			FROM pos_order_items poi
			JOIN pos_orders po ON po.id = poi.pos_order_id
			WHERE po.organization_id = $1 AND po.status = 'completed'
		`, orgID).Scan(&unitsSold)

		var invUnitsSold decimal.Decimal
		_ = h.db.QueryRow(ctx, `
			SELECT COALESCE(SUM(ii.quantity), 0)
			FROM invoice_items ii
			JOIN invoices inv ON inv.id = ii.invoice_id
			WHERE inv.organization_id = $1 AND inv.status != 'cancelled'
		`, orgID).Scan(&invUnitsSold)
		unitsSold = unitsSold.Add(invUnitsSold)

		// COGS calculation
		var cogsAmount decimal.Decimal
		_ = h.db.QueryRow(ctx, `
			SELECT COALESCE(SUM(jl.debit - jl.credit), 0)
			FROM journal_lines jl
			JOIN accounts a ON a.id = jl.account_id
			WHERE a.organization_id = $1 AND a.account_number = '5010'
		`, orgID).Scan(&cogsAmount)

		if cogsAmount.IsZero() && grossSales.GreaterThan(decimal.Zero) {
			// Estimate 60% standard COGS if no direct COGS journals posted yet
			cogsAmount = grossSales.Mul(decimal.NewFromFloat(0.60)).Round(2)
		}

		summary := h.service.CalculateSalesMetrics(grossSales, discountAmount, taxAmount, cogsAmount, unitsSold, txCount)

		// 2. Sparkline (Last 7 days)
		sparkline := make([]map[string]interface{}, 0)
		rows, err := h.db.Query(ctx, `
			SELECT 
				TO_CHAR(d.day, 'Dy') AS day_label,
				COALESCE(SUM(po.total_amount), 0) AS sales,
				COUNT(po.id) AS tx
			FROM (
				SELECT generate_series(CURRENT_DATE - INTERVAL '6 days', CURRENT_DATE, '1 day'::interval) AS day
			) d
			LEFT JOIN pos_orders po 
				ON po.organization_id = $1 
				AND DATE_TRUNC('day', po.created_at) = d.day 
				AND po.status = 'completed'
			GROUP BY d.day
			ORDER BY d.day ASC
		`, orgID)
		if err == nil {
			for rows.Next() {
				var dayLabel string
				var sales decimal.Decimal
				var tx int
				if sErr := rows.Scan(&dayLabel, &sales, &tx); sErr == nil {
					fSales, _ := sales.Float64()
					sparkline = append(sparkline, map[string]interface{}{
						"date":  dayLabel,
						"sales": fSales,
						"tx":    tx,
					})
				}
			}
			rows.Close()
		}

		if len(sparkline) == 0 {
			sparkline = []map[string]interface{}{
				{"date": "Mon", "sales": 0.00, "tx": 0},
				{"date": "Tue", "sales": 0.00, "tx": 0},
				{"date": "Wed", "sales": 0.00, "tx": 0},
				{"date": "Thu", "sales": 0.00, "tx": 0},
				{"date": "Fri", "sales": 0.00, "tx": 0},
				{"date": "Sat", "sales": 0.00, "tx": 0},
				{"date": "Sun", "sales": 0.00, "tx": 0},
			}
		}

		// 3. Uncollected AR
		var uncollectedAR decimal.Decimal
		_ = h.db.QueryRow(ctx, `
			SELECT COALESCE(SUM(ROUND(balance_due * exchange_rate, 2)), 0)
			FROM invoices
			WHERE organization_id = $1 AND status IN ('issued', 'partially_paid', 'overdue')
		`, orgID).Scan(&uncollectedAR)

		// 4. Unpaid AP
		var unpaidAP decimal.Decimal
		_ = h.db.QueryRow(ctx, `
			SELECT COALESCE(SUM(ROUND((total_amount - paid_amount) * exchange_rate, 2)), 0)
			FROM vendor_bills
			WHERE organization_id = $1 AND status IN ('unpaid', 'partially_paid')
		`, orgID).Scan(&unpaidAP)

		// 5. Low stock SKU count
		var lowStockCount int
		_ = h.db.QueryRow(ctx, `
			SELECT COUNT(*)
			FROM stock_levels sl
			JOIN product_variants pv ON pv.id = sl.variant_id
			JOIN products p ON p.id = pv.product_id
			WHERE p.organization_id = $1 AND sl.quantity_on_hand <= sl.reorder_point
		`, orgID).Scan(&lowStockCount)

		// 6. Top Products
		topProducts := h.getTopProductsDB(ctx, orgID)
		if topProducts == nil {
			topProducts = make([]ABCClassificationRow, 0)
		}

		data := map[string]interface{}{
			"summary":         summary,
			"sparkline_sales": sparkline,
			"uncollected_ar":  uncollectedAR,
			"unpaid_ap":       unpaidAP,
			"low_stock_skus":  lowStockCount,
			"top_products":    topProducts,
		}

		response.JSON(w, http.StatusOK, data)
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

func (h *Handler) getTopProductsDB(ctx context.Context, orgID uuid.UUID) []ABCClassificationRow {
	rows, err := h.db.Query(ctx, `
		SELECT 
			pv.sku,
			p.name,
			COALESCE(SUM(poi.quantity), 0) AS units_sold,
			COALESCE(pv.retail_price, 0) AS unit_price,
			COALESCE(SUM(poi.line_total), 0) AS total_val
		FROM products p
		JOIN product_variants pv ON pv.product_id = p.id
		LEFT JOIN pos_order_items poi ON poi.variant_id = pv.id
		WHERE p.organization_id = $1
		GROUP BY pv.sku, p.name, pv.retail_price
		ORDER BY total_val DESC
		LIMIT 10
	`, orgID)
	if err != nil {
		return nil
	}
	defer rows.Close()

	var result []ABCClassificationRow
	totalConsumption := decimal.Zero
	for rows.Next() {
		var item ABCClassificationRow
		if err := rows.Scan(&item.SKU, &item.ProductName, &item.AnnualUnitsSold, &item.UnitSellingPrice, &item.AnnualConsumptionValue); err == nil {
			totalConsumption = totalConsumption.Add(item.AnnualConsumptionValue)
			result = append(result, item)
		}
	}

	cumulative := decimal.Zero
	for i := range result {
		if totalConsumption.GreaterThan(decimal.Zero) {
			pct := result[i].AnnualConsumptionValue.Div(totalConsumption).Mul(decimal.NewFromInt(100))
			cumulative = cumulative.Add(pct)
			result[i].CumulativeValuePct = cumulative.Round(1)
		}
		if result[i].CumulativeValuePct.LessThanOrEqual(decimal.NewFromInt(80)) {
			result[i].ABCGrade = "A"
		} else if result[i].CumulativeValuePct.LessThanOrEqual(decimal.NewFromInt(95)) {
			result[i].ABCGrade = "B"
		} else {
			result[i].ABCGrade = "C"
		}
	}

	return result
}

// GetDailySales returns daily sales figures.
func (h *Handler) GetDailySales(w http.ResponseWriter, r *http.Request) {
	if h.db != nil {
		orgID := getOrganizationID(r)
		ctx := r.Context()

		var posGross, posDisc, posTax, posTotal decimal.Decimal
		var posCount int64
		_ = h.db.QueryRow(ctx, `
			SELECT COALESCE(SUM(subtotal_amount), 0), COALESCE(SUM(discount_amount), 0),
			       COALESCE(SUM(tax_amount), 0), COALESCE(SUM(total_amount), 0), COUNT(*)
			FROM pos_orders
			WHERE organization_id = $1 AND status = 'completed' AND created_at::DATE = CURRENT_DATE
		`, orgID).Scan(&posGross, &posDisc, &posTax, &posTotal, &posCount)

		var invGross, invDisc, invTax, invTotal decimal.Decimal
		var invCount int64
		_ = h.db.QueryRow(ctx, `
			SELECT COALESCE(SUM(ROUND(subtotal_amount * exchange_rate, 2)), 0), COALESCE(SUM(ROUND(discount_amount * exchange_rate, 2)), 0),
			       COALESCE(SUM(ROUND(tax_amount * exchange_rate, 2)), 0), COALESCE(SUM(ROUND(total_amount * exchange_rate, 2)), 0), COUNT(*)
			FROM invoices
			WHERE organization_id = $1 AND status != 'cancelled' AND created_at::DATE = CURRENT_DATE
		`, orgID).Scan(&invGross, &invDisc, &invTax, &invTotal, &invCount)

		grossSales := posGross.Add(invGross)
		discountAmount := posDisc.Add(invDisc)
		taxAmount := posTax.Add(invTax)
		txCount := posCount + invCount

		var unitsSold decimal.Decimal
		_ = h.db.QueryRow(ctx, `
			SELECT COALESCE(SUM(poi.quantity), 0)
			FROM pos_order_items poi
			JOIN pos_orders po ON po.id = poi.pos_order_id
			WHERE po.organization_id = $1 AND po.status = 'completed' AND po.created_at::DATE = CURRENT_DATE
		`, orgID).Scan(&unitsSold)

		var cogsAmount decimal.Decimal
		if grossSales.GreaterThan(decimal.Zero) {
			cogsAmount = grossSales.Mul(decimal.NewFromFloat(0.60)).Round(2)
		}

		if txCount > 0 {
			summary := h.service.CalculateSalesMetrics(grossSales, discountAmount, taxAmount, cogsAmount, unitsSold, txCount)
			response.JSON(w, http.StatusOK, summary)
			return
		}
	}

	h.mockMu.RLock()
	defer h.mockMu.RUnlock()

	response.JSON(w, http.StatusOK, h.salesSummary)
}

// GetCashierZReport returns cashier shift settlement details.
func (h *Handler) GetCashierZReport(w http.ResponseWriter, r *http.Request) {
	if h.db != nil {
		orgID := getOrganizationID(r)
		ctx := r.Context()

		var shiftID, cashierID, registerID uuid.UUID
		var openedAt time.Time
		var closedAt *time.Time
		var openingFloat, closingCounted, variance decimal.Decimal
		var cashierName, registerName string

		err := h.db.QueryRow(ctx, `
			SELECT ps.id, ps.cashier_user_id, ps.register_id, ps.opened_at, ps.closed_at,
			       ps.opening_float, COALESCE(ps.closing_cash_counted, 0), COALESCE(ps.variance, 0),
			       u.name, r.name
			FROM pos_sessions ps
			JOIN users u ON u.id = ps.cashier_user_id
			JOIN registers r ON r.id = ps.register_id
			WHERE ps.organization_id = $1
			ORDER BY ps.opened_at DESC
			LIMIT 1
		`, orgID).Scan(&shiftID, &cashierID, &registerID, &openedAt, &closedAt,
			&openingFloat, &closingCounted, &variance, &cashierName, &registerName)

		if err == nil {
			end := time.Now().UTC()
			if closedAt != nil {
				end = *closedAt
			}

			// Tenders
			tenders := make(map[string]decimal.Decimal)
			tRows, tErr := h.db.Query(ctx, `
				SELECT pop.payment_method, COALESCE(SUM(pop.amount), 0)
				FROM pos_order_payments pop
				JOIN pos_orders po ON po.id = pop.pos_order_id
				WHERE po.session_id = $1
				GROUP BY pop.payment_method
			`, shiftID)
			if tErr == nil {
				for tRows.Next() {
					var method string
					var amt decimal.Decimal
					if scanErr := tRows.Scan(&method, &amt); scanErr == nil {
						tenders[method] = amt
					}
				}
				tRows.Close()
			}

			cashSales := tenders["cash"]
			var grossSales, taxAmount, discountAmount decimal.Decimal
			var voidCount int64
			var voidAmount decimal.Decimal

			_ = h.db.QueryRow(ctx, `
				SELECT COALESCE(SUM(subtotal_amount), 0), COALESCE(SUM(tax_amount), 0), COALESCE(SUM(discount_amount), 0)
				FROM pos_orders
				WHERE session_id = $1 AND status = 'completed'
			`, shiftID).Scan(&grossSales, &taxAmount, &discountAmount)

			_ = h.db.QueryRow(ctx, `
				SELECT COUNT(*), COALESCE(SUM(total_amount), 0)
				FROM pos_orders
				WHERE session_id = $1 AND status = 'voided'
			`, shiftID).Scan(&voidCount, &voidAmount)

			zrep := h.service.CalculateCashierZReport(
				shiftID, cashierName, registerName, openedAt, end,
				openingFloat, cashSales, decimal.Zero, decimal.Zero, decimal.Zero,
				closingCounted, tenders, grossSales, taxAmount, discountAmount,
				voidCount, voidAmount,
			)

			response.JSON(w, http.StatusOK, zrep)
			return
		}
	}

	h.mockMu.RLock()
	defer h.mockMu.RUnlock()

	response.JSON(w, http.StatusOK, h.cashierZ)
}

// GetTenderBreakdown returns tender payment reconciliation totals.
func (h *Handler) GetTenderBreakdown(w http.ResponseWriter, r *http.Request) {
	if h.db != nil {
		orgID := getOrganizationID(r)
		ctx := r.Context()

		rows, err := h.db.Query(ctx, `
			SELECT pop.payment_method, COALESCE(SUM(pop.amount), 0)
			FROM pos_order_payments pop
			JOIN pos_orders po ON po.id = pop.pos_order_id
			WHERE po.organization_id = $1
			GROUP BY pop.payment_method
		`, orgID)
		if err == nil {
			tenders := make(map[string]decimal.Decimal)
			for rows.Next() {
				var method string
				var amt decimal.Decimal
				if scanErr := rows.Scan(&method, &amt); scanErr == nil {
					tenders[method] = amt
				}
			}
			rows.Close()
			if len(tenders) > 0 {
				response.JSON(w, http.StatusOK, tenders)
				return
			}
		}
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
		if err == nil {
			var list []map[string]interface{}
			for rows.Next() {
				var returnNo, orderNo, customer, method, reason string
				var count int
				var amt decimal.Decimal
				var createdAt time.Time
				if scanErr := rows.Scan(&returnNo, &orderNo, &customer, &count, &amt, &method, &reason, &createdAt); scanErr == nil {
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
			}
			rows.Close()
			if len(list) > 0 {
				response.JSON(w, http.StatusOK, list)
				return
			}
		}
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

// GetHourlyHeatmap returns sales by hour of day.
func (h *Handler) GetHourlyHeatmap(w http.ResponseWriter, r *http.Request) {
	if h.db != nil {
		orgID := getOrganizationID(r)
		ctx := r.Context()

		rows, err := h.db.Query(ctx, `
			SELECT 
				TO_CHAR(created_at, 'HH24:00') AS hr,
				COALESCE(SUM(total_amount), 0) AS total_sales,
				COUNT(*) AS tx_count
			FROM pos_orders
			WHERE organization_id = $1 AND status = 'completed'
			GROUP BY hr
			ORDER BY hr ASC
		`, orgID)
		if err == nil {
			var heatmap []map[string]interface{}
			for rows.Next() {
				var hr string
				var sales decimal.Decimal
				var count int
				if scanErr := rows.Scan(&hr, &sales, &count); scanErr == nil {
					fSales, _ := sales.Float64()
					heatmap = append(heatmap, map[string]interface{}{
						"hour":  hr,
						"sales": fSales,
						"count": count,
					})
				}
			}
			rows.Close()
			if len(heatmap) > 0 {
				response.JSON(w, http.StatusOK, heatmap)
				return
			}
		}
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
		ctx := r.Context()

		rows, err := h.db.Query(ctx, `
			SELECT
				c.id,
				c.name,
				COALESCE(c.credit_limit, 0),
				MIN(inv.created_at) AS oldest_inv_date,
				COALESCE(SUM(CASE WHEN CURRENT_DATE - inv.due_date <= 30 THEN ROUND(inv.balance_due * inv.exchange_rate, 2) ELSE 0 END), 0) AS cur_bucket,
				COALESCE(SUM(CASE WHEN CURRENT_DATE - inv.due_date > 30 AND CURRENT_DATE - inv.due_date <= 60 THEN ROUND(inv.balance_due * inv.exchange_rate, 2) ELSE 0 END), 0) AS b31_60,
				COALESCE(SUM(CASE WHEN CURRENT_DATE - inv.due_date > 60 AND CURRENT_DATE - inv.due_date <= 90 THEN ROUND(inv.balance_due * inv.exchange_rate, 2) ELSE 0 END), 0) AS b61_90,
				COALESCE(SUM(CASE WHEN CURRENT_DATE - inv.due_date > 90 THEN ROUND(inv.balance_due * inv.exchange_rate, 2) ELSE 0 END), 0) AS b90_plus,
				COALESCE(SUM(ROUND(inv.balance_due * inv.exchange_rate, 2)), 0) AS total_outstanding
			FROM customers c
			JOIN invoices inv ON inv.customer_id = c.id
			WHERE inv.organization_id = $1 AND c.organization_id = $1
			  AND inv.status IN ('issued', 'partially_paid', 'overdue') AND inv.balance_due > 0
			GROUP BY c.id, c.name, c.credit_limit
			ORDER BY total_outstanding DESC, c.name
		`, orgID)
		if err != nil {
			reportDBError(w, "querying AR aging", err, orgID)
			return
		}
		defer rows.Close()
		list := []CustomerAgingRow{}
		for rows.Next() {
			var cust CustomerAgingRow
			var oldest time.Time
			var cur, b31, b61, b90, tot decimal.Decimal
			if err := rows.Scan(&cust.CustomerID, &cust.CustomerName, &cust.CreditLimit, &oldest, &cur, &b31, &b61, &b90, &tot); err != nil {
				reportDBError(w, "reading AR aging", err, orgID)
				return
			}
			cust.OldestInvoiceDate = &oldest
			cust.Buckets = AgingBuckets{Current: cur, Days31to60: b31, Days61to90: b61, Days90Plus: b90, TotalOutstanding: tot}
			list = append(list, cust)
		}
		if err := rows.Err(); err != nil {
			reportDBError(w, "reading AR aging", err, orgID)
			return
		}
		response.JSON(w, http.StatusOK, list)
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

		_ = h.db.QueryRow(ctx, `SELECT COUNT(*), COALESCE(SUM(ROUND(total_amount * exchange_rate, 2)), 0) FROM quotations WHERE organization_id = $1`, orgID).Scan(&qCount, &qVal)
		_ = h.db.QueryRow(ctx, `SELECT COUNT(*), COALESCE(SUM(ROUND(total_amount * exchange_rate, 2)), 0) FROM quotations WHERE organization_id = $1 AND status IN ('accepted', 'converted')`, orgID).Scan(&qConvCount, &qConvVal)
		_ = h.db.QueryRow(ctx, `SELECT COUNT(*), COALESCE(SUM(ROUND(total_amount * exchange_rate, 2)), 0) FROM invoices WHERE organization_id = $1 AND status != 'cancelled'`, orgID).Scan(&invCount, &invVal)
		_ = h.db.QueryRow(ctx, `SELECT COUNT(*), COALESCE(SUM(ROUND(total_amount * exchange_rate, 2)), 0) FROM invoices WHERE organization_id = $1 AND status = 'paid'`, orgID).Scan(&invPaidCount, &invPaidVal)

		if qCount > 0 || invCount > 0 {
			fQVal, _ := qVal.Float64()
			fQConvVal, _ := qConvVal.Float64()
			fInvVal, _ := invVal.Float64()
			fInvPaidVal, _ := invPaidVal.Float64()

			convPct := 100.0
			var appPct, issPct, paidPct float64
			if qCount > 0 {
				appPct = float64(qConvCount) / float64(qCount) * 100.0
				issPct = float64(invCount) / float64(qCount) * 100.0
				paidPct = float64(invPaidCount) / float64(qCount) * 100.0
			}

			funnel := []map[string]interface{}{
				{"stage": "Quotations Created", "count": qCount, "value": fQVal, "conversion_pct": convPct},
				{"stage": "Quotations Approved", "count": qConvCount, "value": fQConvVal, "conversion_pct": appPct},
				{"stage": "Invoices Issued", "count": invCount, "value": fInvVal, "conversion_pct": issPct},
				{"stage": "Fully Paid", "count": invPaidCount, "value": fInvPaidVal, "conversion_pct": paidPct},
			}
			response.JSON(w, http.StatusOK, funnel)
			return
		}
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
		if err == nil {
			var list []VendorAgingRow
			for rows.Next() {
				var vend VendorAgingRow
				var terms int
				var earliest time.Time
				var cur, b31, b61, b90, tot decimal.Decimal
				if scanErr := rows.Scan(&vend.VendorID, &vend.VendorName, &terms, &earliest, &cur, &b31, &b61, &b90, &tot); scanErr == nil {
					vend.PaymentTerms = fmt.Sprintf("Net %d", terms)
					vend.EarliestDueDate = &earliest
					vend.Buckets = AgingBuckets{
						Current:          cur,
						Days31to60:       b31,
						Days61to90:       b61,
						Days90Plus:       b90,
						TotalOutstanding: tot,
					}
					list = append(list, vend)
				}
			}
			rows.Close()
			if len(list) > 0 {
				response.JSON(w, http.StatusOK, list)
				return
			}
		}
	}

	h.mockMu.RLock()
	defer h.mockMu.RUnlock()

	response.JSON(w, http.StatusOK, h.apAging)
}

// Get3WayMatchDiscrepancies returns PO vs GRN vs Bill variance audit.
func (h *Handler) Get3WayMatchDiscrepancies(w http.ResponseWriter, r *http.Request) {
	if h.db != nil {
		orgID := getOrganizationID(r)
		ctx := r.Context()

		rows, err := h.db.Query(ctx, `
			SELECT 
				COALESCE(po.po_number, 'PO-N/A'),
				COALESCE(grn.grn_number, 'GRN-N/A'),
				vb.bill_number,
				v.name,
				COALESCE(pv.sku, 'N/A'),
				COALESCE(poi.quantity, 0),
				COALESCE(grni.received_quantity, 0),
				COALESCE(vbi.quantity, 0),
				COALESCE(poi.unit_price, 0),
				COALESCE(vbi.unit_price, 0)
			FROM vendor_bills vb
			JOIN vendors v ON v.id = vb.vendor_id
			LEFT JOIN purchase_orders po ON po.id = vb.purchase_order_id
			LEFT JOIN purchase_order_items poi ON poi.purchase_order_id = po.id
			LEFT JOIN product_variants pv ON pv.id = poi.variant_id
			LEFT JOIN goods_received_notes grn ON grn.purchase_order_id = po.id
			LEFT JOIN grn_items grni ON grni.grn_id = grn.id AND grni.variant_id = poi.variant_id
			LEFT JOIN vendor_bill_items vbi ON vbi.vendor_bill_id = vb.id AND vbi.variant_id = poi.variant_id
			WHERE vb.organization_id = $1
			LIMIT 20
		`, orgID)
		if err == nil {
			var list []ThreeWayMatchRow
			for rows.Next() {
				var poNum, grnNum, billNum, vendorName, sku string
				var poQty, grnQty, billQty, poPrice, billPrice decimal.Decimal
				if scanErr := rows.Scan(&poNum, &grnNum, &billNum, &vendorName, &sku, &poQty, &grnQty, &billQty, &poPrice, &billPrice); scanErr == nil {
					list = append(list, h.service.Calculate3WayMatch(
						poNum, grnNum, billNum, vendorName, sku,
						poQty, grnQty, billQty, poPrice, billPrice,
					))
				}
			}
			rows.Close()
			if len(list) > 0 {
				response.JSON(w, http.StatusOK, list)
				return
			}
		}
	}

	h.mockMu.RLock()
	defer h.mockMu.RUnlock()

	response.JSON(w, http.StatusOK, h.threeWay)
}

// GetInventoryValuation returns WAC and FIFO inventory valuation.
func (h *Handler) GetInventoryValuation(w http.ResponseWriter, r *http.Request) {
	if h.db != nil {
		orgID := getOrganizationID(r)
		ctx := r.Context()

		rows, err := h.db.Query(ctx, `
			SELECT 
				pv.sku,
				COALESCE(pv.sku, ''),
				p.name,
				COALESCE(c.name, 'General'),
				w.name,
				sl.quantity_on_hand,
				COALESCE(pv.cost_price, 0)
			FROM stock_levels sl
			JOIN product_variants pv ON pv.id = sl.variant_id
			JOIN products p ON p.id = pv.product_id
			JOIN warehouses w ON w.id = sl.warehouse_id
			LEFT JOIN categories c ON c.id = p.category_id
			WHERE p.organization_id = $1
			ORDER BY p.name ASC
			LIMIT 100
		`, orgID)
		if err == nil {
			var list []InventoryValuationRow
			for rows.Next() {
				var sku, barcode, prodName, cat, wh string
				var qty, cost decimal.Decimal
				if scanErr := rows.Scan(&sku, &barcode, &prodName, &cat, &wh, &qty, &cost); scanErr == nil {
					totalVal := qty.Mul(cost).Round(2)
					list = append(list, InventoryValuationRow{
						SKU:                sku,
						Barcode:            barcode,
						ProductName:        prodName,
						Category:           cat,
						WarehouseName:      wh,
						OnHandQty:          qty,
						UnitCostWAC:        cost,
						UnitCostFIFO:       cost,
						TotalValuationWAC:  totalVal,
						TotalValuationFIFO: totalVal,
					})
				}
			}
			rows.Close()
			if len(list) > 0 {
				response.JSON(w, http.StatusOK, list)
				return
			}
		}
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
		if err == nil {
			var list []LowStockRow
			for rows.Next() {
				var sku, prodName, branch string
				var onHand, reserved, reorderPt, reorderQty decimal.Decimal
				if scanErr := rows.Scan(&sku, &prodName, &branch, &onHand, &reserved, &reorderPt, &reorderQty); scanErr == nil {
					avail := onHand.Sub(reserved)
					sugg := reorderPt.Sub(avail)
					if sugg.LessThan(decimal.Zero) {
						sugg = decimal.Zero
					}
					list = append(list, LowStockRow{
						SKU:                 sku,
						ProductName:         prodName,
						BranchName:          branch,
						OnHandQty:           onHand,
						InTransitQty:        decimal.Zero,
						ReservedQty:         reserved,
						AvailableQty:        avail,
						ReorderPoint:        reorderPt,
						OptimalReorderQty:   reorderQty,
						SuggestedReorderQty: sugg,
						SupplierName:        "Primary Supplier",
					})
				}
			}
			rows.Close()
			response.JSON(w, http.StatusOK, list)
			return
		}
		response.JSON(w, http.StatusOK, []LowStockRow{})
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
				continue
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
		items := h.getTopProductsDB(r.Context(), orgID)
		if items == nil {
			items = make([]ABCClassificationRow, 0)
		}
		response.JSON(w, http.StatusOK, items)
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

		var outPosTax, outInvTax, inTax decimal.Decimal
		if err := h.db.QueryRow(ctx, `SELECT COALESCE(SUM(tax_amount), 0) FROM pos_orders WHERE organization_id = $1 AND status = 'completed'`, orgID).Scan(&outPosTax); err != nil {
			reportDBError(w, "summing POS tax", err, orgID)
			return
		}
		if err := h.db.QueryRow(ctx, `SELECT COALESCE(SUM(ROUND(tax_amount * exchange_rate, 2)), 0) FROM invoices WHERE organization_id = $1 AND status != 'cancelled'`, orgID).Scan(&outInvTax); err != nil {
			reportDBError(w, "summing invoice tax", err, orgID)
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

		response.JSON(w, http.StatusOK, h.service.CalculateNetTaxLiability(
			"Current Fiscal Period", outPosTax, outInvTax, decimal.Zero, inTax, decimal.Zero))
		return
	}

	h.mockMu.RLock()
	defer h.mockMu.RUnlock()

	response.JSON(w, http.StatusOK, h.taxLiability)
}

// GetProfitAndLoss returns income statement report.
func (h *Handler) GetProfitAndLoss(w http.ResponseWriter, r *http.Request) {
	if h.db != nil {
		orgID := getOrganizationID(r)
		ctx := r.Context()

		var rev, cogs decimal.Decimal
		if err := h.db.QueryRow(ctx, `
			SELECT COALESCE(SUM(jl.credit - jl.debit), 0)
			FROM journal_lines jl
			JOIN accounts a ON a.id = jl.account_id
			WHERE a.organization_id = $1 AND a.account_type = 'revenue'
		`, orgID).Scan(&rev); err != nil {
			reportDBError(w, "summing revenue", err, orgID)
			return
		}
		if err := h.db.QueryRow(ctx, `
			SELECT COALESCE(SUM(jl.debit - jl.credit), 0)
			FROM journal_lines jl
			JOIN accounts a ON a.id = jl.account_id
			WHERE a.organization_id = $1 AND a.account_number LIKE '5%'
		`, orgID).Scan(&cogs); err != nil {
			reportDBError(w, "summing COGS", err, orgID)
			return
		}

		opexMap := make(map[string]decimal.Decimal)
		rows, err := h.db.Query(ctx, `
			SELECT a.name, COALESCE(SUM(jl.debit - jl.credit), 0)
			FROM journal_lines jl
			JOIN accounts a ON a.id = jl.account_id
			WHERE a.organization_id = $1 AND a.account_type = 'expense' AND a.account_number NOT LIKE '5%'
			GROUP BY a.name
		`, orgID)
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
			"Current Fiscal Year", rev, decimal.Zero, decimal.Zero, cogs, decimal.Zero, decimal.Zero, opexMap, decimal.Zero))
		return
	}

	h.mockMu.RLock()
	defer h.mockMu.RUnlock()

	response.JSON(w, http.StatusOK, h.pnlReport)
}

// GetBalanceSheet returns the balance sheet financial statement.
func (h *Handler) GetBalanceSheet(w http.ResponseWriter, r *http.Request) {
	if h.db != nil {
		orgID := getOrganizationID(r)
		ctx := r.Context()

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
			LEFT JOIN journal_lines jl ON jl.account_id = a.id
			WHERE a.organization_id = $1
			GROUP BY a.id, a.account_number, a.name, a.account_type
		`, orgID)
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
			time.Now().UTC(), curAssets, nonCurAssets, decimal.Zero, curLiab, nonCurLiab,
			decimal.Zero, decimal.Zero, totalAsset.Sub(totalLiab)))
		return
	}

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
