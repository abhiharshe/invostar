package decimal_test

import (
	"testing"

	"github.com/invostar/invostar/pkg/decimal"
	sdecimal "github.com/shopspring/decimal"
)

func TestRoundingModes(t *testing.T) {
	val := decimal.FromString("12.3456789")

	r2 := decimal.Round2(val)
	if !r2.Equal(sdecimal.NewFromFloat(12.35)) {
		t.Errorf("expected 12.35, got %s", r2)
	}

	r4 := decimal.Round4(val)
	if !r4.Equal(sdecimal.NewFromFloat(12.3457)) {
		t.Errorf("expected 12.3457, got %s", r4)
	}

	r6 := decimal.Round6(val)
	if !r6.Equal(sdecimal.NewFromFloat(12.345679)) {
		t.Errorf("expected 12.345679, got %s", r6)
	}
}

func TestSafeDiv(t *testing.T) {
	a := decimal.FromFloat(100)
	b := decimal.Zero

	res := decimal.SafeDiv(a, b)
	if !res.IsZero() {
		t.Errorf("expected 0 on division by zero, got %s", res)
	}

	b = decimal.FromFloat(4)
	res = decimal.SafeDiv(a, b)
	if !res.Equal(sdecimal.NewFromFloat(25)) {
		t.Errorf("expected 25, got %s", res)
	}
}

func TestCalculateTaxExclusive(t *testing.T) {
	amount := decimal.FromFloat(100.00)
	taxRate := decimal.FromFloat(15.0) // 15%

	tax, total := decimal.CalculateTaxExclusive(amount, taxRate)
	if !tax.Equal(sdecimal.NewFromFloat(15.00)) {
		t.Errorf("expected tax=15.00, got %s", tax)
	}
	if !total.Equal(sdecimal.NewFromFloat(115.00)) {
		t.Errorf("expected total=115.00, got %s", total)
	}
}

func TestCalculateTaxInclusive(t *testing.T) {
	total := decimal.FromFloat(115.00)
	taxRate := decimal.FromFloat(15.0)

	base, tax := decimal.CalculateTaxInclusive(total, taxRate)
	if !base.Equal(sdecimal.NewFromFloat(100.00)) {
		t.Errorf("expected base=100.00, got %s", base)
	}
	if !tax.Equal(sdecimal.NewFromFloat(15.00)) {
		t.Errorf("expected tax=15.00, got %s", tax)
	}
}

func TestFormatMoney(t *testing.T) {
	amount := decimal.FromFloat(149.9)
	formatted := decimal.FormatMoney(amount, "$")
	if formatted != "$149.90" {
		t.Errorf("expected '$149.90', got '%s'", formatted)
	}
}

