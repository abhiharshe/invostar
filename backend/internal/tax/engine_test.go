package tax

import (
	"testing"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

func TestExclusiveSplitTax(t *testing.T) {
	engine := NewEngine()

	cgst := TaxRate{
		ID:         uuid.New(),
		Name:       "CGST 9%",
		Code:       "CGST_9",
		Rate:       decimal.NewFromFloat(9.0),
		IsCompound: false,
	}
	sgst := TaxRate{
		ID:         uuid.New(),
		Name:       "SGST 9%",
		Code:       "SGST_9",
		Rate:       decimal.NewFromFloat(9.0),
		IsCompound: false,
	}

	group := TaxGroup{
		ID:   uuid.New(),
		Name: "GST 18%",
		Code: "GST_18",
		Rates: []TaxGroupItem{
			{TaxRateID: cgst.ID, Rate: cgst, SequenceOrder: 1},
			{TaxRateID: sgst.ID, Rate: sgst, SequenceOrder: 2},
		},
	}

	res := engine.Calculate(decimal.NewFromFloat(100.00), group, ModeExclusive)

	if !res.TaxableAmount.Equal(decimal.NewFromFloat(100.00)) {
		t.Errorf("expected taxable amount 100, got %s", res.TaxableAmount)
	}
	if !res.TotalTax.Equal(decimal.NewFromFloat(18.00)) {
		t.Errorf("expected total tax 18, got %s", res.TotalTax)
	}
	if !res.TotalAmount.Equal(decimal.NewFromFloat(118.00)) {
		t.Errorf("expected total amount 118, got %s", res.TotalAmount)
	}
	if len(res.Components) != 2 {
		t.Fatalf("expected 2 components, got %d", len(res.Components))
	}
	if !res.Components[0].Amount.Equal(decimal.NewFromFloat(9.00)) {
		t.Errorf("expected CGST 9, got %s", res.Components[0].Amount)
	}
	if !res.Components[1].Amount.Equal(decimal.NewFromFloat(9.00)) {
		t.Errorf("expected SGST 9, got %s", res.Components[1].Amount)
	}
}

func TestInclusiveTaxReverseCalculation(t *testing.T) {
	engine := NewEngine()

	vat := TaxRate{
		ID:         uuid.New(),
		Name:       "VAT 10%",
		Code:       "VAT_10",
		Rate:       decimal.NewFromFloat(10.0),
		IsCompound: false,
	}

	group := TaxGroup{
		ID:   uuid.New(),
		Name: "Standard VAT",
		Code: "VAT_10",
		Rates: []TaxGroupItem{
			{TaxRateID: vat.ID, Rate: vat, SequenceOrder: 1},
		},
	}

	// Gross $110.00 retail price tag with 10% VAT inclusive
	res := engine.Calculate(decimal.NewFromFloat(110.00), group, ModeInclusive)

	if !res.TaxableAmount.Equal(decimal.NewFromFloat(100.00)) {
		t.Errorf("expected taxable base 100, got %s", res.TaxableAmount)
	}
	if !res.TotalTax.Equal(decimal.NewFromFloat(10.00)) {
		t.Errorf("expected total tax 10, got %s", res.TotalTax)
	}
	if !res.TotalAmount.Equal(decimal.NewFromFloat(110.00)) {
		t.Errorf("expected total amount 110, got %s", res.TotalAmount)
	}
}

func TestCompoundCascadingTax(t *testing.T) {
	engine := NewEngine()

	vat := TaxRate{
		ID:         uuid.New(),
		Name:       "Base VAT 10%",
		Code:       "VAT_10",
		Rate:       decimal.NewFromFloat(10.0),
		IsCompound: false,
	}
	cess := TaxRate{
		ID:               uuid.New(),
		Name:             "Luxury Cess 12%",
		Code:             "CESS_12",
		Rate:             decimal.NewFromFloat(12.0),
		IsCompound:       true,
		CompoundPriority: 1,
	}

	group := TaxGroup{
		ID:   uuid.New(),
		Name: "Compound Luxury Group",
		Code: "LUX_COMP",
		Rates: []TaxGroupItem{
			{TaxRateID: vat.ID, Rate: vat, SequenceOrder: 1},
			{TaxRateID: cess.ID, Rate: cess, SequenceOrder: 2},
		},
	}

	// Subtotal $100.00
	// Base VAT: 10% of $100 = $10.00
	// Compound Cess: 12% of ($100 + $10) = 12% of $110 = $13.20
	// Total Tax: $10.00 + $13.20 = $23.20
	// Grand Total: $123.20
	res := engine.Calculate(decimal.NewFromFloat(100.00), group, ModeExclusive)

	if !res.TotalTax.Equal(decimal.NewFromFloat(23.20)) {
		t.Errorf("expected compound total tax 23.20, got %s", res.TotalTax)
	}
	if !res.TotalAmount.Equal(decimal.NewFromFloat(123.20)) {
		t.Errorf("expected grand total 123.20, got %s", res.TotalAmount)
	}
}

func TestJurisdictionResolution(t *testing.T) {
	engine := NewEngine()

	// 1. Customer Exemption
	if engine.ResolveJurisdiction(true, "USA", "USA", "CA", "CA") != "EXEMPT" {
		t.Errorf("expected EXEMPT for tax exempt customer")
	}

	// 2. Zero-Rated Export
	if engine.ResolveJurisdiction(false, "USA", "CAN", "NY", "ON") != "ZERO_EXPORT" {
		t.Errorf("expected ZERO_EXPORT for cross-border export")
	}

	// 3. Inter-State
	if engine.ResolveJurisdiction(false, "IND", "IND", "MH", "KA") != "INTER_STATE" {
		t.Errorf("expected INTER_STATE for cross-state transaction")
	}

	// 4. Intra-State
	if engine.ResolveJurisdiction(false, "IND", "IND", "MH", "MH") != "INTRA_STATE" {
		t.Errorf("expected INTRA_STATE for same-state transaction")
	}
}

