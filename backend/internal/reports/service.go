package reports

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// SalesSummary represents aggregated sales metrics.
type SalesSummary struct {
	GrossSales              decimal.Decimal `json:"gross_sales"`
	DiscountAmount          decimal.Decimal `json:"discount_amount"`
	ReturnsAmount           decimal.Decimal `json:"returns_amount"` // refunds and credit notes, before tax
	NetSales                decimal.Decimal `json:"net_sales"`
	TaxAmount               decimal.Decimal `json:"tax_amount"`
	TotalRevenue            decimal.Decimal `json:"total_revenue"`
	COGSAmount              decimal.Decimal `json:"cogs_amount"`
	GrossProfit             decimal.Decimal `json:"gross_profit"`
	GrossMarginPct          decimal.Decimal `json:"gross_margin_pct"`
	TransactionCount        int64           `json:"transaction_count"`
	TotalUnitsSold          decimal.Decimal `json:"total_units_sold"`
	AverageTransactionValue decimal.Decimal `json:"average_transaction_value"` // ATV
	UnitsPerTransaction     decimal.Decimal `json:"units_per_transaction"`      // UPT
	POSOrderCount           int64           `json:"pos_order_count"`           // the counts above include invoices
	POSAverageOrderValue    decimal.Decimal `json:"pos_average_order_value"`   // before tax and returns, like ATV
}

// CashierZReport represents end-of-shift register settlement.
type CashierZReport struct {
	ShiftID            uuid.UUID                  `json:"shift_id"`
	CashierName        string                     `json:"cashier_name"`
	RegisterName       string                     `json:"register_name"`
	OpenedAt           time.Time                  `json:"opened_at"`
	ClosedAt           *time.Time                 `json:"closed_at"` // nil while the shift is open
	Status             string                     `json:"status"`
	OpeningFloat       decimal.Decimal            `json:"opening_float"`
	CashSales          decimal.Decimal            `json:"cash_sales"`
	CashIn             decimal.Decimal            `json:"cash_in"`
	CashOut            decimal.Decimal            `json:"cash_out"`
	CashRefunds        decimal.Decimal            `json:"cash_refunds"`
	ExpectedCash       decimal.Decimal            `json:"expected_cash"`
	ActualCashCounted  *decimal.Decimal           `json:"actual_cash_counted"`
	Variance           *decimal.Decimal           `json:"variance"` // Positive = overage, Negative = shortage
	TenderTotals       map[string]decimal.Decimal `json:"tender_totals"`
	TotalGrossSales    decimal.Decimal            `json:"total_gross_sales"`
	TotalTaxCollected  decimal.Decimal            `json:"total_tax_collected"`
	TotalDiscountGiven decimal.Decimal            `json:"total_discount_given"`
	VoidCount          int64                      `json:"void_count"`
	TotalVoidAmount    decimal.Decimal            `json:"total_void_amount"`
}

// AgingBuckets tracks overdue periods for AR and AP.
type AgingBuckets struct {
	Current          decimal.Decimal `json:"current"`           // 0-30 days
	Days31to60       decimal.Decimal `json:"days_31_to_60"`     // 31-60 days
	Days61to90       decimal.Decimal `json:"days_61_to_90"`     // 61-90 days
	Days90Plus       decimal.Decimal `json:"days_90_plus"`      // > 90 days
	TotalOutstanding decimal.Decimal `json:"total_outstanding"`
}

// CustomerAgingRow represents an accounts receivable line for a B2B customer.
type CustomerAgingRow struct {
	CustomerID       uuid.UUID    `json:"customer_id"`
	CustomerName     string       `json:"customer_name"`
	CreditLimit      decimal.Decimal `json:"credit_limit"`
	Buckets          AgingBuckets `json:"buckets"`
	OldestInvoiceDate *time.Time  `json:"oldest_invoice_date,omitempty"`
}

// VendorAgingRow represents an accounts payable line for a supplier.
type VendorAgingRow struct {
	VendorID     uuid.UUID    `json:"vendor_id"`
	VendorName   string       `json:"vendor_name"`
	PaymentTerms string       `json:"payment_terms"`
	Buckets      AgingBuckets `json:"buckets"`
	EarliestDueDate *time.Time `json:"earliest_due_date,omitempty"`
}

// BillMatchRow compares one vendor bill with its purchase order and goods receipts. Amounts are in
// the bill's currency.
type BillMatchRow struct {
	PONumber      string          `json:"po_number"`
	GRNNumber     string          `json:"grn_number"` // empty when nothing has been received
	BillNumber    string          `json:"bill_number"`
	VendorName    string          `json:"vendor_name"`
	CurrencyCode  string          `json:"currency_code"`
	OrderedTotal  decimal.Decimal `json:"ordered_total"`
	ReceivedValue decimal.Decimal `json:"received_value"`
	BilledTotal   decimal.Decimal `json:"billed_total"`
	Status        string          `json:"status"` // FLAGGED, NOT_RECEIVED, NOT_FLAGGED
	Notes         string          `json:"notes"`
}

// ThreeWayMatchRow represents audit discrepancy between PO, GRN, and Vendor Bill.
type ThreeWayMatchRow struct {
	PONumber       string          `json:"po_number"`
	GRNNumber      string          `json:"grn_number"`
	BillNumber     string          `json:"bill_number"`
	VendorName     string          `json:"vendor_name"`
	SKU            string          `json:"sku"`
	POQty          decimal.Decimal `json:"po_qty"`
	GRNQty         decimal.Decimal `json:"grn_qty"`
	BillQty        decimal.Decimal `json:"bill_qty"`
	POUnitPrice    decimal.Decimal `json:"po_unit_price"`
	BillUnitPrice  decimal.Decimal `json:"bill_unit_price"`
	QtyVariance    decimal.Decimal `json:"qty_variance"`    // BillQty - GRNQty
	PriceVariance  decimal.Decimal `json:"price_variance"`  // BillUnitPrice - POUnitPrice
	Status         string          `json:"status"`          // "MATCHED", "QTY_DISCREPANCY", "PRICE_DISCREPANCY"
}

// InventoryValuationRow represents warehouse stock valuation.
type InventoryValuationRow struct {
	SKU                string          `json:"sku"`
	Barcode            string          `json:"barcode"`
	ProductName        string          `json:"product_name"`
	Category           string          `json:"category"`
	WarehouseName      string          `json:"warehouse_name"`
	OnHandQty          decimal.Decimal `json:"on_hand_qty"`
	UnitCostWAC        decimal.Decimal `json:"unit_cost_wac"`
	UnitCostFIFO       decimal.Decimal `json:"unit_cost_fifo"`
	TotalValuationWAC  decimal.Decimal `json:"total_valuation_wac"`
	TotalValuationFIFO decimal.Decimal `json:"total_valuation_fifo"`
}

// LowStockRow represents an item that has breached its reorder threshold.
type LowStockRow struct {
	SKU                 string          `json:"sku"`
	ProductName         string          `json:"product_name"`
	BranchName          string          `json:"branch_name"`
	OnHandQty           decimal.Decimal `json:"on_hand_qty"`
	InTransitQty        decimal.Decimal `json:"in_transit_qty"`
	ReservedQty         decimal.Decimal `json:"reserved_qty"`
	AvailableQty        decimal.Decimal `json:"available_qty"`
	ReorderPoint        decimal.Decimal `json:"reorder_point"`
	OptimalReorderQty   decimal.Decimal `json:"optimal_reorder_qty"`
	SuggestedReorderQty decimal.Decimal `json:"suggested_reorder_qty"`
	SupplierName        string          `json:"supplier_name"`
}

// BatchExpiryRow tracks lot / batch shelf life and expiration risk.
type BatchExpiryRow struct {
	SKU             string          `json:"sku"`
	ProductName     string          `json:"product_name"`
	BatchNumber     string          `json:"batch_number"`
	ExpirationDate  time.Time       `json:"expiration_date"`
	DaysToExpiry    int64           `json:"days_to_expiry"`
	OnHandQty       decimal.Decimal `json:"on_hand_qty"`
	BatchValue      decimal.Decimal `json:"batch_value"`
	Status          string          `json:"status"` // EXPIRED, CRITICAL, WARNING, HEALTHY
}

// ABCClassificationRow represents Pareto 80/20 inventory ranking.
type ABCClassificationRow struct {
	SKU                    string          `json:"sku"`
	ProductName            string          `json:"product_name"`
	AnnualUnitsSold        decimal.Decimal `json:"annual_units_sold"`
	UnitSellingPrice       decimal.Decimal `json:"unit_selling_price"`
	AnnualConsumptionValue decimal.Decimal `json:"annual_consumption_value"`
	CumulativeValuePct     decimal.Decimal `json:"cumulative_value_pct"`
	ABCGrade               string          `json:"abc_grade"` // "A", "B", "C"
}

// NetTaxLiabilityReport tracks sales output tax versus purchase input tax.
type NetTaxLiabilityReport struct {
	Period               string          `json:"period"`
	OutputTaxSales       decimal.Decimal `json:"output_tax_sales"`
	OutputTaxInvoices    decimal.Decimal `json:"output_tax_invoices"`
	OutputTaxReversals   decimal.Decimal `json:"output_tax_reversals"`
	TotalOutputTax       decimal.Decimal `json:"total_output_tax"`
	InputTaxPurchases    decimal.Decimal `json:"input_tax_purchases"`
	InputTaxReversals    decimal.Decimal `json:"input_tax_reversals"`
	TotalInputTaxCredit  decimal.Decimal `json:"total_input_tax_credit"`
	NetTaxPayable        decimal.Decimal `json:"net_tax_payable"` // Output - Input (Negative = Credit Carried Forward)
}

// ProfitAndLossReport represents income statement financial performance.
type ProfitAndLossReport struct {
	Period              string          `json:"period"`
	GrossSalesRevenue   decimal.Decimal `json:"gross_sales_revenue"`
	SalesDiscounts      decimal.Decimal `json:"sales_discounts"`
	NetSalesRevenue     decimal.Decimal `json:"net_sales_revenue"`
	OpeningInventory    decimal.Decimal `json:"opening_inventory"`
	Purchases           decimal.Decimal `json:"purchases"`
	InwardFreightLanded decimal.Decimal `json:"inward_freight_landed"`
	ClosingInventory    decimal.Decimal `json:"closing_inventory"`
	TotalCOGS           decimal.Decimal `json:"total_cogs"`
	GrossProfit         decimal.Decimal `json:"gross_profit"`
	OperatingExpenses   map[string]decimal.Decimal `json:"operating_expenses"`
	TotalOPEX           decimal.Decimal `json:"total_opex"`
	OperatingProfitEBIT decimal.Decimal `json:"operating_profit_ebit"`
	TaxesAndInterest    decimal.Decimal `json:"taxes_and_interest"`
	NetProfit           decimal.Decimal `json:"net_profit"`
}

// BalanceSheetReport represents financial position enforcing Assets = Liabilities + Equity.
type BalanceSheetReport struct {
	AsOfDate                 time.Time                  `json:"as_of_date"`
	CurrentAssets            map[string]decimal.Decimal `json:"current_assets"`
	TotalCurrentAssets       decimal.Decimal            `json:"total_current_assets"`
	NonCurrentAssets         map[string]decimal.Decimal `json:"non_current_assets"`
	AccumulatedDepreciation  decimal.Decimal            `json:"accumulated_depreciation"`
	TotalNonCurrentAssets    decimal.Decimal            `json:"total_non_current_assets"`
	TotalAssets              decimal.Decimal            `json:"total_assets"`

	CurrentLiabilities       map[string]decimal.Decimal `json:"current_liabilities"`
	TotalCurrentLiabilities  decimal.Decimal            `json:"total_current_liabilities"`
	NonCurrentLiabilities    map[string]decimal.Decimal `json:"non_current_liabilities"`
	TotalLiabilities         decimal.Decimal            `json:"total_liabilities"`

	ShareCapital             decimal.Decimal            `json:"share_capital"`
	RetainedEarnings         decimal.Decimal            `json:"retained_earnings"`
	CurrentYearEarnings      decimal.Decimal            `json:"current_year_earnings"`
	TotalEquity              decimal.Decimal            `json:"total_equity"`

	TotalLiabilitiesAndEquity decimal.Decimal           `json:"total_liabilities_and_equity"`
	IsBalanced               bool                       `json:"is_balanced"`
}

// ManagerOverrideRow audits cashier counter overrides.
type ManagerOverrideRow struct {
	ID             uuid.UUID       `json:"id"`
	Timestamp      time.Time       `json:"timestamp"`
	BranchName     string          `json:"branch_name"`
	RegisterName   string          `json:"register_name"`
	CashierName    string          `json:"cashier_name"`
	ManagerName    string          `json:"manager_name"`
	EventType      string          `json:"event_type"`
	OldValue       string          `json:"old_value"`
	NewValue       string          `json:"new_value"`
	FinancialDelta decimal.Decimal `json:"financial_delta"`
	Reason         string          `json:"reason"`
}

// Service provides computational methods for analytics and reports.
type Service struct{}

// NewService constructs a reports service.
func NewService() *Service {
	return &Service{}
}

// CalculateSalesMetrics computes net sales, margin %, ATV, and UPT. returns is before tax, and tax is
// already net of the tax refunded. ATV and UPT describe the sales as made, so returns leave them alone.
func (s *Service) CalculateSalesMetrics(
	grossSales, discounts, returns, tax, cogs, unitsSold decimal.Decimal,
	txCount int64,
) SalesSummary {
	sold := grossSales.Sub(discounts)
	netSales := sold.Sub(returns)
	totalRevenue := netSales.Add(tax)
	grossProfit := netSales.Sub(cogs)

	var marginPct decimal.Decimal
	if !netSales.IsZero() {
		marginPct = grossProfit.Div(netSales).Mul(decimal.NewFromInt(100)).Round(2)
	}

	var atv decimal.Decimal
	var upt decimal.Decimal
	if txCount > 0 {
		countDec := decimal.NewFromInt(txCount)
		atv = sold.Div(countDec).Round(2)
		upt = unitsSold.Div(countDec).Round(2)
	}

	return SalesSummary{
		GrossSales:              grossSales.Round(2),
		DiscountAmount:          discounts.Round(2),
		ReturnsAmount:           returns.Round(2),
		NetSales:                netSales.Round(2),
		TaxAmount:               tax.Round(2),
		TotalRevenue:            totalRevenue.Round(2),
		COGSAmount:              cogs.Round(2),
		GrossProfit:             grossProfit.Round(2),
		GrossMarginPct:          marginPct,
		TransactionCount:        txCount,
		TotalUnitsSold:          unitsSold.Round(2),
		AverageTransactionValue: atv,
		UnitsPerTransaction:     upt,
	}
}

// CalculateCashierZReport balances shift cash drops and calculates variance.
func (s *Service) CalculateCashierZReport(
	shiftID uuid.UUID,
	cashier, register string,
	openedAt, closedAt time.Time,
	openingFloat, cashSales, cashIn, cashOut, cashRefunds, actualCashCounted decimal.Decimal,
	tenders map[string]decimal.Decimal,
	grossSales, tax, discounts decimal.Decimal,
	voidCount int64,
	voidAmount decimal.Decimal,
) CashierZReport {
	// ExpectedCash = OpeningFloat + CashSales + CashIn - CashOut - CashRefunds
	expectedCash := openingFloat.Add(cashSales).Add(cashIn).Sub(cashOut).Sub(cashRefunds)
	variance := actualCashCounted.Sub(expectedCash).Round(2)
	counted := actualCashCounted.Round(2)

	return CashierZReport{
		ShiftID:            shiftID,
		CashierName:        cashier,
		RegisterName:       register,
		OpenedAt:           openedAt,
		ClosedAt:           &closedAt,
		Status:             "closed",
		OpeningFloat:       openingFloat.Round(2),
		CashSales:          cashSales.Round(2),
		CashIn:             cashIn.Round(2),
		CashOut:            cashOut.Round(2),
		CashRefunds:        cashRefunds.Round(2),
		ExpectedCash:       expectedCash.Round(2),
		ActualCashCounted:  &counted,
		Variance:           &variance,
		TenderTotals:       tenders,
		TotalGrossSales:    grossSales.Round(2),
		TotalTaxCollected:  tax.Round(2),
		TotalDiscountGiven: discounts.Round(2),
		VoidCount:          voidCount,
		TotalVoidAmount:    voidAmount.Round(2),
	}
}

// CalculateAgingBuckets classifies invoices/bills into aged buckets based on elapsed days.
func (s *Service) CalculateAgingBuckets(current, days30, days60, days90 decimal.Decimal) AgingBuckets {
	total := current.Add(days30).Add(days60).Add(days90)
	return AgingBuckets{
		Current:          current.Round(2),
		Days31to60:       days30.Round(2),
		Days61to90:       days60.Round(2),
		Days90Plus:       days90.Round(2),
		TotalOutstanding: total.Round(2),
	}
}

// Calculate3WayMatch verifies variances between Purchase Orders, Receipts, and Bills.
func (s *Service) Calculate3WayMatch(
	poNum, grnNum, billNum, vendor, sku string,
	poQty, grnQty, billQty, poPrice, billPrice decimal.Decimal,
) ThreeWayMatchRow {
	qtyVariance := billQty.Sub(grnQty)
	priceVariance := billPrice.Sub(poPrice)

	status := "MATCHED"
	if !qtyVariance.IsZero() {
		status = "QTY_DISCREPANCY"
	} else if !priceVariance.IsZero() {
		status = "PRICE_DISCREPANCY"
	}

	return ThreeWayMatchRow{
		PONumber:      poNum,
		GRNNumber:     grnNum,
		BillNumber:    billNum,
		VendorName:    vendor,
		SKU:           sku,
		POQty:         poQty.Round(2),
		GRNQty:        grnQty.Round(2),
		BillQty:       billQty.Round(2),
		POUnitPrice:   poPrice.Round(2),
		BillUnitPrice: billPrice.Round(2),
		QtyVariance:   qtyVariance.Round(2),
		PriceVariance: priceVariance.Round(2),
		Status:        status,
	}
}

// CalculateNetTaxLiability computes output tax minus input tax credits.
func (s *Service) CalculateNetTaxLiability(
	period string,
	salesTax, invoiceTax, salesReversals decimal.Decimal,
	purchaseTax, purchaseReversals decimal.Decimal,
) NetTaxLiabilityReport {
	totalOutput := salesTax.Add(invoiceTax).Sub(salesReversals)
	totalInput := purchaseTax.Sub(purchaseReversals)
	netPayable := totalOutput.Sub(totalInput)

	return NetTaxLiabilityReport{
		Period:              period,
		OutputTaxSales:      salesTax.Round(2),
		OutputTaxInvoices:   invoiceTax.Round(2),
		OutputTaxReversals:  salesReversals.Round(2),
		TotalOutputTax:      totalOutput.Round(2),
		InputTaxPurchases:   purchaseTax.Round(2),
		InputTaxReversals:   purchaseReversals.Round(2),
		TotalInputTaxCredit: totalInput.Round(2),
		NetTaxPayable:       netPayable.Round(2),
	}
}

// CalculateProfitAndLoss computes the complete P&L statement.
func (s *Service) CalculateProfitAndLoss(
	period string,
	grossRevenue, discounts decimal.Decimal,
	openingInv, purchases, landedCost, closingInv decimal.Decimal,
	operatingExpenses map[string]decimal.Decimal,
	taxAndInterest decimal.Decimal,
) ProfitAndLossReport {
	netRevenue := grossRevenue.Sub(discounts)
	totalCOGS := openingInv.Add(purchases).Add(landedCost).Sub(closingInv)
	grossProfit := netRevenue.Sub(totalCOGS)

	totalOpex := decimal.Zero
	for _, v := range operatingExpenses {
		totalOpex = totalOpex.Add(v)
	}

	ebit := grossProfit.Sub(totalOpex)
	netProfit := ebit.Sub(taxAndInterest)

	return ProfitAndLossReport{
		Period:              period,
		GrossSalesRevenue:   grossRevenue.Round(2),
		SalesDiscounts:      discounts.Round(2),
		NetSalesRevenue:     netRevenue.Round(2),
		OpeningInventory:    openingInv.Round(2),
		Purchases:           purchases.Round(2),
		InwardFreightLanded: landedCost.Round(2),
		ClosingInventory:    closingInv.Round(2),
		TotalCOGS:           totalCOGS.Round(2),
		GrossProfit:         grossProfit.Round(2),
		OperatingExpenses:   operatingExpenses,
		TotalOPEX:           totalOpex.Round(2),
		OperatingProfitEBIT: ebit.Round(2),
		TaxesAndInterest:    taxAndInterest.Round(2),
		NetProfit:           netProfit.Round(2),
	}
}

// CalculateBalanceSheet computes balance sheet position and checks equation: Assets == Liabilities + Equity.
func (s *Service) CalculateBalanceSheet(
	asOf time.Time,
	currentAssets map[string]decimal.Decimal,
	nonCurrentAssets map[string]decimal.Decimal,
	accumDepreciation decimal.Decimal,
	currentLiabilities map[string]decimal.Decimal,
	nonCurrentLiabilities map[string]decimal.Decimal,
	shareCapital, retainedEarnings, currentEarnings decimal.Decimal,
) BalanceSheetReport {
	totalCurrentAssets := decimal.Zero
	for _, v := range currentAssets {
		totalCurrentAssets = totalCurrentAssets.Add(v)
	}

	totalNonCurrentAssets := decimal.Zero
	for _, v := range nonCurrentAssets {
		totalNonCurrentAssets = totalNonCurrentAssets.Add(v)
	}
	netNonCurrent := totalNonCurrentAssets.Sub(accumDepreciation)
	totalAssets := totalCurrentAssets.Add(netNonCurrent)

	totalCurrentLiabilities := decimal.Zero
	for _, v := range currentLiabilities {
		totalCurrentLiabilities = totalCurrentLiabilities.Add(v)
	}

	totalNonCurrentLiabilities := decimal.Zero
	for _, v := range nonCurrentLiabilities {
		totalNonCurrentLiabilities = totalNonCurrentLiabilities.Add(v)
	}
	totalLiabilities := totalCurrentLiabilities.Add(totalNonCurrentLiabilities)

	totalEquity := shareCapital.Add(retainedEarnings).Add(currentEarnings)
	totalLiabAndEquity := totalLiabilities.Add(totalEquity)

	balanced := totalAssets.Equal(totalLiabAndEquity)

	return BalanceSheetReport{
		AsOfDate:                  asOf,
		CurrentAssets:             currentAssets,
		TotalCurrentAssets:        totalCurrentAssets.Round(2),
		NonCurrentAssets:          nonCurrentAssets,
		AccumulatedDepreciation:   accumDepreciation.Round(2),
		TotalNonCurrentAssets:     netNonCurrent.Round(2),
		TotalAssets:               totalAssets.Round(2),
		CurrentLiabilities:        currentLiabilities,
		TotalCurrentLiabilities:   totalCurrentLiabilities.Round(2),
		NonCurrentLiabilities:     nonCurrentLiabilities,
		TotalLiabilities:          totalLiabilities.Round(2),
		ShareCapital:              shareCapital.Round(2),
		RetainedEarnings:          retainedEarnings.Round(2),
		CurrentYearEarnings:       currentEarnings.Round(2),
		TotalEquity:               totalEquity.Round(2),
		TotalLiabilitiesAndEquity: totalLiabAndEquity.Round(2),
		IsBalanced:                balanced,
	}
}

// GenerateThermalZReport generates an 80mm ESC/POS monospaced text slip for cashier settlement.
func (s *Service) GenerateThermalZReport(rep CashierZReport, storeName, currency string) string {
	var b strings.Builder
	width := 42
	line := strings.Repeat("=", width)
	dash := strings.Repeat("-", width)

	center := func(txt string) string {
		pad := (width - len(txt)) / 2
		if pad < 0 {
			pad = 0
		}
		return strings.Repeat(" ", pad) + txt
	}

	row := func(label, val string) {
		space := width - len(label) - len(val)
		if space < 1 {
			space = 1
		}
		b.WriteString(label + strings.Repeat(" ", space) + val + "\n")
	}
	money := func(label string, amount decimal.Decimal) {
		row(label, currency+" "+amount.StringFixed(2))
	}

	title := "FINAL SETTLEMENT"
	if rep.ClosedAt == nil {
		title = "SHIFT STILL OPEN"
	}
	b.WriteString(line + "\n")
	b.WriteString(center(strings.ToUpper(storeName)) + "\n")
	b.WriteString(center("CASHIER SHIFT Z-REPORT") + "\n")
	b.WriteString(center(title) + "\n")
	b.WriteString(line + "\n")
	row("Shift ID:", rep.ShiftID.String()[:8])
	row("Register:", rep.RegisterName)
	row("Cashier:", rep.CashierName)
	row("Opened:", rep.OpenedAt.Format("02-Jan-06 15:04"))
	if rep.ClosedAt != nil {
		row("Closed:", rep.ClosedAt.Format("02-Jan-06 15:04"))
	}
	b.WriteString(dash + "\n")
	money("Opening Float:", rep.OpeningFloat)
	money("Cash Sales:", rep.CashSales)
	money("Safe Drops:", rep.CashOut.Neg())
	money("Cash Refunds:", rep.CashRefunds.Neg())
	b.WriteString(dash + "\n")
	money("EXPECTED CASH:", rep.ExpectedCash)
	if rep.ActualCashCounted != nil {
		money("ACTUAL COUNTED:", *rep.ActualCashCounted)
	}
	if rep.Variance != nil {
		money("VARIANCE (OVER/SHORT):", *rep.Variance)
	}
	b.WriteString(dash + "\n")
	b.WriteString(center("NON-CASH TENDER BREAKDOWN") + "\n")
	tenders := make([]string, 0, len(rep.TenderTotals))
	for tender := range rep.TenderTotals {
		if !strings.EqualFold(tender, "cash") {
			tenders = append(tenders, tender)
		}
	}
	sort.Strings(tenders)
	for _, tender := range tenders {
		money(tender+":", rep.TenderTotals[tender])
	}
	b.WriteString(dash + "\n")
	money("Gross Sales:", rep.TotalGrossSales)
	money("Discounts Given:", rep.TotalDiscountGiven)
	money("Tax Collected:", rep.TotalTaxCollected)
	money(fmt.Sprintf("Voids (%d orders):", rep.VoidCount), rep.TotalVoidAmount)
	b.WriteString(line + "\n")
	b.WriteString(center("*** END OF Z-REPORT ***") + "\n")
	b.WriteString(line + "\n")

	return b.String()
}

// GenerateCSVExport converts 2D string slices into standard CSV.
func (s *Service) GenerateCSVExport(headers []string, rows [][]string) ([]byte, error) {
	buf := new(bytes.Buffer)
	writer := csv.NewWriter(buf)

	if err := writer.Write(headers); err != nil {
		return nil, fmt.Errorf("writing csv headers: %w", err)
	}

	for _, r := range rows {
		if err := writer.Write(r); err != nil {
			return nil, fmt.Errorf("writing csv row: %w", err)
		}
	}

	writer.Flush()
	if err := writer.Error(); err != nil {
		return nil, fmt.Errorf("flushing csv writer: %w", err)
	}

	return buf.Bytes(), nil
}

