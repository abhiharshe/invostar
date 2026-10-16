package decimal

import (
	"fmt"

	"github.com/shopspring/decimal"
)

var (
	Zero    = decimal.NewFromInt(0)
	One     = decimal.NewFromInt(1)
	Hundred = decimal.NewFromInt(100)
)

// FromFloat creates a Decimal from float64 safely.
func FromFloat(f float64) decimal.Decimal {
	return decimal.NewFromFloat(f)
}

// FromString parses a numeric string into Decimal. Defaults to Zero on parse error.
func FromString(s string) decimal.Decimal {
	d, err := decimal.NewFromString(s)
	if err != nil {
		return Zero
	}
	return d
}

// Round2 rounds to 2 decimal places using standard Half-Up bankers/commercial rounding (e.g. monetary totals).
func Round2(d decimal.Decimal) decimal.Decimal {
	return d.Round(2)
}

// Round4 rounds to 4 decimal places (e.g. unit prices, tax rates, inventory quantities).
func Round4(d decimal.Decimal) decimal.Decimal {
	return d.Round(4)
}

// Round6 rounds to 6 decimal places (e.g. UOM conversion ratios, FX rates).
func Round6(d decimal.Decimal) decimal.Decimal {
	return d.Round(6)
}

// SafeDiv divides a by b, returning Zero if b is zero to eliminate runtime panics.
func SafeDiv(a, b decimal.Decimal) decimal.Decimal {
	if b.IsZero() {
		return Zero
	}
	return a.Div(b)
}

// CalculateTaxExclusive computes tax on top of an exclusive base amount.
// Returns (taxAmount, totalWithTax).
// Formula:
//   Tax = Round2(Amount * (TaxRate / 100))
//   Total = Amount + Tax
func CalculateTaxExclusive(amount, taxRate decimal.Decimal) (decimal.Decimal, decimal.Decimal) {
	taxPct := SafeDiv(taxRate, Hundred)
	taxAmount := Round2(amount.Mul(taxPct))
	total := amount.Add(taxAmount)
	return taxAmount, total
}

// CalculateTaxInclusive back-calculates tax from a gross retail price inclusive of tax.
// Returns (baseAmount, taxAmount).
// Formula:
//   Base = Round2(Total / (1 + (TaxRate / 100)))
//   Tax = Total - Base
func CalculateTaxInclusive(totalAmount, taxRate decimal.Decimal) (decimal.Decimal, decimal.Decimal) {
	taxPct := SafeDiv(taxRate, Hundred)
	divisor := One.Add(taxPct)
	baseAmount := Round2(SafeDiv(totalAmount, divisor))
	taxAmount := totalAmount.Sub(baseAmount)
	return baseAmount, taxAmount
}

// FormatMoney formats a 2-decimal rounded amount with symbol prefix or code.
func FormatMoney(amount decimal.Decimal, symbol string) string {
	rounded := Round2(amount)
	return fmt.Sprintf("%s%s", symbol, rounded.StringFixed(2))
}

