package tax

import (
	"testing"

	"github.com/shopspring/decimal"
)

func TestEffectiveRate(t *testing.T) {
	rate := func(v string, compound bool) TaxRate {
		return TaxRate{Rate: decimal.RequireFromString(v), IsCompound: compound}
	}
	tests := []struct {
		name  string
		rates []TaxRate
		want  string
	}{
		{"no rates", nil, "0"},
		{"single", []TaxRate{rate("15", false)}, "15"},
		{"split rates add up", []TaxRate{rate("9", false), rate("9", false)}, "18"},
		{"compound applies on price plus tax", []TaxRate{rate("2", true), rate("10", false)}, "12.2"},
		{"fractional rate kept", []TaxRate{rate("8.875", false)}, "8.875"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := EffectiveRate(tt.rates); !got.Equal(decimal.RequireFromString(tt.want)) {
				t.Fatalf("EffectiveRate = %s, want %s", got, tt.want)
			}
		})
	}
}
