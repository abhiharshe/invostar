package tax

import (
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// TaxPricingMode indicates whether a price is tax inclusive or exclusive.
type TaxPricingMode string

const (
	ModeExclusive TaxPricingMode = "exclusive"
	ModeInclusive TaxPricingMode = "inclusive"
)

// TaxCategory groups products under a statutory tax bracket.
type TaxCategory struct {
	ID             uuid.UUID `json:"id"`
	OrganizationID uuid.UUID `json:"organization_id"`
	Name           string    `json:"name"`
	Code           string    `json:"code"`
	Description    string    `json:"description,omitempty"`
	IsActive       bool      `json:"is_active"`
}

// TaxRate represents a specific statutory tax percentage rate.
type TaxRate struct {
	ID               uuid.UUID       `json:"id"`
	OrganizationID   uuid.UUID       `json:"organization_id"`
	TaxCategoryID    uuid.UUID       `json:"tax_category_id"`
	Name             string          `json:"name"`
	Code             string          `json:"code"`
	Rate             decimal.Decimal `json:"rate"` // e.g. 9.0000 for 9%
	IsCompound       bool            `json:"is_compound"`
	CompoundPriority int             `json:"compound_priority"`
	LedgerAccountID  *uuid.UUID      `json:"ledger_account_id,omitempty"`
}

// TaxGroup bundles multiple tax rates together (e.g. CGST 9% + SGST 9%).
type TaxGroup struct {
	ID                 uuid.UUID      `json:"id"`
	OrganizationID     uuid.UUID      `json:"organization_id"`
	Name               string         `json:"name"`
	Code               string         `json:"code"`
	IsInclusiveDefault bool           `json:"is_inclusive_default"`
	Rates              []TaxGroupItem `json:"rates"`
}

type TaxGroupItem struct {
	TaxRateID     uuid.UUID `json:"tax_rate_id"`
	Rate          TaxRate   `json:"rate"`
	SequenceOrder int       `json:"sequence_order"`
}

// TaxComponentResult is the individual breakdown for a specific tax code.
type TaxComponentResult struct {
	Name       string          `json:"name"`
	Code       string          `json:"code"`
	Rate       decimal.Decimal `json:"rate"`
	Amount     decimal.Decimal `json:"amount"`
	IsCompound bool            `json:"is_compound"`
}

// TaxCalculationResult holds the final computed tax details for an item or invoice.
type TaxCalculationResult struct {
	TaxableAmount decimal.Decimal      `json:"taxable_amount"`
	TotalTax      decimal.Decimal      `json:"total_tax"`
	TotalAmount   decimal.Decimal      `json:"total_amount"`
	Mode          TaxPricingMode       `json:"mode"`
	Components    []TaxComponentResult `json:"components"`
}

// Engine implements dynamic multi-tax calculation rules.
type Engine struct{}

// NewEngine creates a new Tax Engine instance.
func NewEngine() *Engine {
	return &Engine{}
}

// Calculate computes taxes for a given line amount and tax group according to pricing mode.
func (e *Engine) Calculate(amount decimal.Decimal, group TaxGroup, mode TaxPricingMode) TaxCalculationResult {
	if len(group.Rates) == 0 {
		return TaxCalculationResult{
			TaxableAmount: amount.Round(2),
			TotalTax:      decimal.Zero,
			TotalAmount:   amount.Round(2),
			Mode:          mode,
			Components:    []TaxComponentResult{},
		}
	}

	if mode == ModeInclusive {
		return e.calculateInclusive(amount, group)
	}

	return e.calculateExclusive(amount, group)
}

// calculateExclusive computes taxes added on top of a net subtotal.
func (e *Engine) calculateExclusive(subtotal decimal.Decimal, group TaxGroup) TaxCalculationResult {
	taxableAmount := subtotal.Round(2)
	totalTax := decimal.Zero
	components := make([]TaxComponentResult, 0, len(group.Rates))

	runningBase := taxableAmount

	// First pass: standard non-compound rates
	for _, item := range group.Rates {
		if item.Rate.IsCompound {
			continue
		}
		compAmount := taxableAmount.Mul(item.Rate.Rate).Div(decimal.NewFromInt(100)).Round(2)
		totalTax = totalTax.Add(compAmount)
		components = append(components, TaxComponentResult{
			Name:       item.Rate.Name,
			Code:       item.Rate.Code,
			Rate:       item.Rate.Rate,
			Amount:     compAmount,
			IsCompound: false,
		})
	}

	// Second pass: compound rates calculated on top of subtotal + prior taxes
	for _, item := range group.Rates {
		if !item.Rate.IsCompound {
			continue
		}
		compBase := runningBase.Add(totalTax)
		compAmount := compBase.Mul(item.Rate.Rate).Div(decimal.NewFromInt(100)).Round(2)
		totalTax = totalTax.Add(compAmount)
		components = append(components, TaxComponentResult{
			Name:       item.Rate.Name,
			Code:       item.Rate.Code,
			Rate:       item.Rate.Rate,
			Amount:     compAmount,
			IsCompound: true,
		})
	}

	totalAmount := taxableAmount.Add(totalTax)

	return TaxCalculationResult{
		TaxableAmount: taxableAmount,
		TotalTax:      totalTax,
		TotalAmount:   totalAmount,
		Mode:          ModeExclusive,
		Components:    components,
	}
}

// calculateInclusive decomposes a gross retail price into net taxable base and tax components.
// Base = Gross / (1 + (R_total / 100))
func (e *Engine) calculateInclusive(gross decimal.Decimal, group TaxGroup) TaxCalculationResult {
	totalRate := decimal.Zero
	for _, item := range group.Rates {
		totalRate = totalRate.Add(item.Rate.Rate)
	}

	divisor := decimal.NewFromInt(1).Add(totalRate.Div(decimal.NewFromInt(100)))
	taxableAmount := gross.Div(divisor).Round(2)
	totalTax := gross.Sub(taxableAmount).Round(2)

	components := make([]TaxComponentResult, 0, len(group.Rates))
	componentSum := decimal.Zero

	for _, item := range group.Rates {
		var compAmount decimal.Decimal
		if totalRate.GreaterThan(decimal.Zero) {
			compAmount = taxableAmount.Mul(item.Rate.Rate).Div(decimal.NewFromInt(100)).Round(2)
		} else {
			compAmount = decimal.Zero
		}
		componentSum = componentSum.Add(compAmount)
		components = append(components, TaxComponentResult{
			Name:       item.Rate.Name,
			Code:       item.Rate.Code,
			Rate:       item.Rate.Rate,
			Amount:     compAmount,
			IsCompound: item.Rate.IsCompound,
		})
	}

	// Rounding discrepancy adjustment:
	// If the sum of split components has a 1-cent difference with totalTax, attribute to primary component
	roundingDiff := totalTax.Sub(componentSum)
	if !roundingDiff.IsZero() && len(components) > 0 {
		components[0].Amount = components[0].Amount.Add(roundingDiff)
	}

	return TaxCalculationResult{
		TaxableAmount: taxableAmount,
		TotalTax:      totalTax,
		TotalAmount:   gross.Round(2),
		Mode:          ModeInclusive,
		Components:    components,
	}
}

// EffectiveRate is the single percentage equivalent to applying rates on top of a net price:
// non-compound rates add up, then each compound rate applies to the price plus the tax so far.
// Compound rates must already be in priority order.
func EffectiveRate(rates []TaxRate) decimal.Decimal {
	total := decimal.Zero
	for _, r := range rates {
		if !r.IsCompound {
			total = total.Add(r.Rate)
		}
	}
	hundred := decimal.NewFromInt(100)
	for _, r := range rates {
		if r.IsCompound {
			total = total.Add(hundred.Add(total).Mul(r.Rate).Div(hundred))
		}
	}
	return total
}

// ResolveJurisdiction determines the appropriate TaxGroup code based on customer and geography.
func (e *Engine) ResolveJurisdiction(
	isCustomerExempt bool,
	originCountry, destCountry string,
	originState, destState string,
) string {
	if isCustomerExempt {
		return "EXEMPT"
	}

	// International export is zero-rated
	if originCountry != "" && destCountry != "" && originCountry != destCountry {
		return "ZERO_EXPORT"
	}

	// Inter-state trade (e.g. IGST or cross-state rules)
	if originState != "" && destState != "" && originState != destState {
		return "INTER_STATE"
	}

	// Standard Intra-state / Domestic
	return "INTRA_STATE"
}

