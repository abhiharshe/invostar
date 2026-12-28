package reports

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

func TestSalesMetricsCalculation(t *testing.T) {
	svc := NewService()

	grossSales := decimal.NewFromFloat(10000.00)
	discounts := decimal.NewFromFloat(500.00)
	tax := decimal.NewFromFloat(800.00)
	cogs := decimal.NewFromFloat(6000.00)
	unitsSold := decimal.NewFromFloat(200.00)
	txCount := int64(50)

	summary := svc.CalculateSalesMetrics(grossSales, discounts, decimal.Zero, tax, cogs, unitsSold, txCount)

	// Net Sales = 10000 - 500 = 9500
	if !summary.NetSales.Equal(decimal.NewFromFloat(9500.00)) {
		t.Fatalf("expected NetSales 9500.00, got %s", summary.NetSales)
	}

	// Gross Profit = 9500 - 6000 = 3500
	if !summary.GrossProfit.Equal(decimal.NewFromFloat(3500.00)) {
		t.Fatalf("expected GrossProfit 3500.00, got %s", summary.GrossProfit)
	}

	// Margin % = (3500 / 9500) * 100 = 36.84%
	expectedMargin := decimal.NewFromFloat(36.84)
	if !summary.GrossMarginPct.Equal(expectedMargin) {
		t.Fatalf("expected GrossMarginPct 36.84, got %s", summary.GrossMarginPct)
	}

	// ATV = 9500 / 50 = 190.00
	if !summary.AverageTransactionValue.Equal(decimal.NewFromFloat(190.00)) {
		t.Fatalf("expected ATV 190.00, got %s", summary.AverageTransactionValue)
	}

	// UPT = 200 / 50 = 4.00
	if !summary.UnitsPerTransaction.Equal(decimal.NewFromFloat(4.00)) {
		t.Fatalf("expected UPT 4.00, got %s", summary.UnitsPerTransaction)
	}
}

func TestCashierZReportSettlement(t *testing.T) {
	svc := NewService()
	shiftID := uuid.New()
	opened := time.Now().Add(-8 * time.Hour)
	closed := time.Now()

	floatAmt := decimal.NewFromFloat(200.00)
	cashSales := decimal.NewFromFloat(800.00)
	cashIn := decimal.NewFromFloat(50.00)
	cashOut := decimal.NewFromFloat(30.00)
	cashRefunds := decimal.NewFromFloat(20.00)
	// Expected = 200 + 800 + 50 - 30 - 20 = 1000.00
	actualCounted := decimal.NewFromFloat(995.00) // Shortage of $5.00

	zrep := svc.CalculateCashierZReport(
		shiftID, "John Doe", "REG-01", opened, closed,
		floatAmt, cashSales, cashIn, cashOut, cashRefunds, actualCounted,
		map[string]decimal.Decimal{"Card": decimal.NewFromFloat(1200.00)},
		decimal.NewFromFloat(2000.00), decimal.NewFromFloat(100.00), decimal.NewFromFloat(50.00),
		1, decimal.NewFromFloat(15.00),
	)

	if !zrep.ExpectedCash.Equal(decimal.NewFromFloat(1000.00)) {
		t.Fatalf("expected 1000.00 cash, got %s", zrep.ExpectedCash)
	}

	// Variance = 995 - 1000 = -5.00
	if !zrep.Variance.Equal(decimal.NewFromFloat(-5.00)) {
		t.Fatalf("expected -5.00 variance, got %s", zrep.Variance)
	}

	// Test thermal slip generation
	slip := svc.GenerateThermalZReport(zrep, "Invostar Test Branch", "USD")
	if !strings.Contains(slip, "CASHIER SHIFT Z-REPORT") {
		t.Fatalf("thermal slip missing title header")
	}
	if !strings.Contains(slip, "VARIANCE (OVER/SHORT):") {
		t.Fatalf("thermal slip missing variance line")
	}
}

func Test3WayMatchAlgorithm(t *testing.T) {
	svc := NewService()

	// 1. Fully matched case
	matched := svc.Calculate3WayMatch(
		"PO-1", "GRN-1", "BILL-1", "Supplier A", "SKU-1",
		decimal.NewFromFloat(10), decimal.NewFromFloat(10), decimal.NewFromFloat(10),
		decimal.NewFromFloat(25.00), decimal.NewFromFloat(25.00),
	)
	if matched.Status != "MATCHED" {
		t.Fatalf("expected status MATCHED, got %s", matched.Status)
	}

	// 2. Quantity discrepancy case
	qtyDisc := svc.Calculate3WayMatch(
		"PO-2", "GRN-2", "BILL-2", "Supplier B", "SKU-2",
		decimal.NewFromFloat(20), decimal.NewFromFloat(18), decimal.NewFromFloat(20), // Billed 20, GRN only 18
		decimal.NewFromFloat(10.00), decimal.NewFromFloat(10.00),
	)
	if qtyDisc.Status != "QTY_DISCREPANCY" {
		t.Fatalf("expected status QTY_DISCREPANCY, got %s", qtyDisc.Status)
	}
	if !qtyDisc.QtyVariance.Equal(decimal.NewFromFloat(2.00)) {
		t.Fatalf("expected QtyVariance 2.00, got %s", qtyDisc.QtyVariance)
	}

	// 3. Price discrepancy case
	priceDisc := svc.Calculate3WayMatch(
		"PO-3", "GRN-3", "BILL-3", "Supplier C", "SKU-3",
		decimal.NewFromFloat(15), decimal.NewFromFloat(15), decimal.NewFromFloat(15),
		decimal.NewFromFloat(30.00), decimal.NewFromFloat(32.50), // Price inflated
	)
	if priceDisc.Status != "PRICE_DISCREPANCY" {
		t.Fatalf("expected status PRICE_DISCREPANCY, got %s", priceDisc.Status)
	}
	if !priceDisc.PriceVariance.Equal(decimal.NewFromFloat(2.50)) {
		t.Fatalf("expected PriceVariance 2.50, got %s", priceDisc.PriceVariance)
	}
}

func TestFinancialStatements(t *testing.T) {
	svc := NewService()

	// Test Profit and Loss
	opex := map[string]decimal.Decimal{
		"Rent": decimal.NewFromFloat(2000.00),
		"Wage": decimal.NewFromFloat(3000.00),
	}
	pnl := svc.CalculateProfitAndLoss(
		"2026-Q1",
		decimal.NewFromFloat(20000.00),
		decimal.NewFromFloat(1000.00), // Net sales = 19000
		decimal.NewFromFloat(5000.00),
		decimal.NewFromFloat(10000.00),
		decimal.NewFromFloat(500.00),
		decimal.NewFromFloat(4500.00), // COGS = 5000+10000+500-4500 = 11000
		opex,                          // OPEX = 5000
		decimal.NewFromFloat(500.00),  // Tax
	)

	// Gross Profit = 19000 - 11000 = 8000
	if !pnl.GrossProfit.Equal(decimal.NewFromFloat(8000.00)) {
		t.Fatalf("expected GrossProfit 8000, got %s", pnl.GrossProfit)
	}
	// EBIT = 8000 - 5000 = 3000
	if !pnl.OperatingProfitEBIT.Equal(decimal.NewFromFloat(3000.00)) {
		t.Fatalf("expected EBIT 3000, got %s", pnl.OperatingProfitEBIT)
	}
	// Net Profit = 3000 - 500 = 2500
	if !pnl.NetProfit.Equal(decimal.NewFromFloat(2500.00)) {
		t.Fatalf("expected NetProfit 2500, got %s", pnl.NetProfit)
	}

	// Test Balance Sheet Equation
	curAssets := map[string]decimal.Decimal{"Bank": decimal.NewFromFloat(50000.00)}
	nonCurAssets := map[string]decimal.Decimal{"Machinery": decimal.NewFromFloat(20000.00)}
	curLiab := map[string]decimal.Decimal{"AP": decimal.NewFromFloat(15000.00)}
	nonCurLiab := map[string]decimal.Decimal{"Loan": decimal.NewFromFloat(10000.00)}
	// Assets = 50000 + (20000 - 2000) = 68000
	// Liab = 15000 + 10000 = 25000
	// Equity = 30000 + 10000 + 3000 = 43000
	// Liab + Equity = 25000 + 43000 = 68000 (Balanced!)
	bs := svc.CalculateBalanceSheet(
		time.Now(),
		curAssets,
		nonCurAssets,
		decimal.NewFromFloat(2000.00),
		curLiab,
		nonCurLiab,
		decimal.NewFromFloat(30000.00),
		decimal.NewFromFloat(10000.00),
		decimal.NewFromFloat(3000.00),
	)

	if !bs.IsBalanced {
		t.Fatalf("balance sheet should be balanced: Assets=%s, Liab+Equity=%s", bs.TotalAssets, bs.TotalLiabilitiesAndEquity)
	}
}

func TestCSVExportGeneration(t *testing.T) {
	svc := NewService()
	headers := []string{"SKU", "Name", "Price"}
	rows := [][]string{
		{"SKU-001", "Coffee", "15.00"},
		{"SKU-002", "Tea", "8.50"},
	}

	csvData, err := svc.GenerateCSVExport(headers, rows)
	if err != nil {
		t.Fatalf("unexpected error generating csv: %v", err)
	}

	csvStr := string(csvData)
	if !strings.Contains(csvStr, "SKU,Name,Price") {
		t.Fatalf("csv missing headers")
	}
	if !strings.Contains(csvStr, "SKU-001,Coffee,15.00") {
		t.Fatalf("csv missing row 1")
	}
}
