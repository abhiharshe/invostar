package uom

import (
	"testing"

	"github.com/shopspring/decimal"
)

func TestConvertToBase(t *testing.T) {
	engine := NewEngine()

	tests := []struct {
		name             string
		txQty            string
		conversionFactor string
		expectedBase     string
		expectErr        bool
	}{
		{
			name:             "Discrete: 5 Boxes of 12 pieces",
			txQty:            "5",
			conversionFactor: "12",
			expectedBase:     "60",
			expectErr:        false,
		},
		{
			name:             "Discrete: 2 Cartons of 144 pieces",
			txQty:            "2",
			conversionFactor: "144",
			expectedBase:     "288",
			expectErr:        false,
		},
		{
			name:             "Continuous: 2.5 Bags of 250 grams",
			txQty:            "2.5",
			conversionFactor: "250",
			expectedBase:     "625",
			expectErr:        false,
		},
		{
			name:             "Negative Quantity rejected",
			txQty:            "-1",
			conversionFactor: "12",
			expectedBase:     "0",
			expectErr:        true,
		},
		{
			name:             "Zero conversion factor rejected",
			txQty:            "5",
			conversionFactor: "0",
			expectedBase:     "0",
			expectErr:        true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			txQty, _ := decimal.NewFromString(tt.txQty)
			factor, _ := decimal.NewFromString(tt.conversionFactor)

			res, err := engine.ConvertToBase(txQty, factor)
			if tt.expectErr {
				if err == nil {
					t.Fatalf("expected error, got nil")
				}
				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			expected, _ := decimal.NewFromString(tt.expectedBase)
			if !res.Equal(expected) {
				t.Errorf("expected %s, got %s", expected.String(), res.String())
			}
		})
	}
}

func TestConvertFromBase(t *testing.T) {
	engine := NewEngine()

	tests := []struct {
		name             string
		baseQty          string
		conversionFactor string
		precision        int32
		expectedTx       string
	}{
		{
			name:             "60 pieces into boxes of 12",
			baseQty:          "60",
			conversionFactor: "12",
			precision:        0,
			expectedTx:       "5",
		},
		{
			name:             "1000 grams into bags of 250 grams",
			baseQty:          "1000",
			conversionFactor: "250",
			precision:        2,
			expectedTx:       "4",
		},
		{
			name:             "10 pieces into boxes of 12 (fractional)",
			baseQty:          "10",
			conversionFactor: "12",
			precision:        2,
			expectedTx:       "0.83",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			baseQty, _ := decimal.NewFromString(tt.baseQty)
			factor, _ := decimal.NewFromString(tt.conversionFactor)

			res, err := engine.ConvertFromBase(baseQty, factor, tt.precision)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			expected, _ := decimal.NewFromString(tt.expectedTx)
			if !res.Equal(expected) {
				t.Errorf("expected %s, got %s", expected.String(), res.String())
			}
		})
	}
}

func TestCalculatePrice(t *testing.T) {
	engine := NewEngine()

	basePrice := decimal.NewFromFloat(10.00) // $10 per piece
	factor := decimal.NewFromInt(12)         // 12 pieces per box

	// Case 1: Proportional Pricing
	proportional := engine.CalculatePrice(basePrice, factor, nil)
	expectedProportional := decimal.NewFromFloat(120.00)
	if !proportional.Equal(expectedProportional) {
		t.Errorf("expected proportional price %s, got %s", expectedProportional.String(), proportional.String())
	}

	// Case 2: Custom Override Pricing (Bulk Discount)
	customOverride := decimal.NewFromFloat(105.00)
	overridePrice := engine.CalculatePrice(basePrice, factor, &customOverride)
	if !overridePrice.Equal(customOverride) {
		t.Errorf("expected override price %s, got %s", customOverride.String(), overridePrice.String())
	}
}

func TestValidateQuantity(t *testing.T) {
	engine := NewEngine()

	// Discrete: Piece
	intQty := decimal.NewFromInt(5)
	if err := engine.ValidateQuantity(intQty, true, 0); err != nil {
		t.Errorf("expected valid discrete integer, got err: %v", err)
	}

	fractionalQty := decimal.NewFromFloat(2.5)
	if err := engine.ValidateQuantity(fractionalQty, true, 0); err != ErrDiscreteFractional {
		t.Errorf("expected ErrDiscreteFractional, got %v", err)
	}

	// Continuous: Weight (precision 3)
	validWeight := decimal.NewFromFloat(1.234)
	if err := engine.ValidateQuantity(validWeight, false, 3); err != nil {
		t.Errorf("expected valid weight, got err: %v", err)
	}

	invalidWeight, _ := decimal.NewFromString("1.23456")
	if err := engine.ValidateQuantity(invalidWeight, false, 3); err == nil {
		t.Error("expected precision error for excessive decimals, got nil")
	}
}

