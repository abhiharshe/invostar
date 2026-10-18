package uom

import (
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

var (
	ErrZeroConversionFactor = errors.New("conversion factor must be strictly greater than zero")
	ErrNegativeQuantity     = errors.New("quantity must be non-negative")
	ErrDiscreteFractional   = errors.New("fractional quantities are not permitted for discrete count units")
	ErrExceedsPrecision     = errors.New("quantity decimal places exceed unit precision limit")
	ErrIncompatibleCategory = errors.New("cannot convert between units of different physical categories")
)

// Category represents a physical measurement category (Count, Weight, Volume, Length).
type Category struct {
	ID               uuid.UUID `json:"id"`
	OrganizationID   uuid.UUID `json:"organization_id"`
	Name             string    `json:"name"`
	IsDiscrete       bool      `json:"is_discrete"`
	DecimalPrecision int32     `json:"decimal_precision"`
}

// Unit represents a specific unit of measure (e.g. Piece, Box, Kilogram).
type Unit struct {
	ID                 uuid.UUID `json:"id"`
	OrganizationID     uuid.UUID `json:"organization_id"`
	CategoryID         uuid.UUID `json:"category_id"`
	Name               string    `json:"name"`
	Code               string    `json:"code"`
	IsBaseForCategory  bool      `json:"is_base_for_category"`
	ConversionFactor   decimal.Decimal `json:"conversion_factor"` // Factor to base unit of category
}

// ProductConversion defines a packaging conversion specific to a product variant.
type ProductConversion struct {
	ID                   uuid.UUID        `json:"id"`
	OrganizationID       uuid.UUID        `json:"organization_id"`
	ProductID            uuid.UUID        `json:"product_id"`
	UOMID                uuid.UUID        `json:"uom_id"`
	ConversionFactor     decimal.Decimal  `json:"conversion_factor"` // How many Base Stocking Units are in this packaging UOM
	IsDefaultPurchase    bool             `json:"is_default_purchase"`
	IsDefaultSales       bool             `json:"is_default_sales"`
	CustomRetailPrice    *decimal.Decimal `json:"custom_retail_price,omitempty"`
	CustomWholesalePrice *decimal.Decimal `json:"custom_wholesale_price,omitempty"`
	Barcode              string           `json:"barcode,omitempty"`
}

// Engine encapsulates mathematical transformations across units of measurement.
type Engine struct{}

// NewEngine creates an initialized UOM engine.
func NewEngine() *Engine {
	return &Engine{}
}

// ConvertToBase translates a transaction quantity in packaging UOM into Base Stocking UOM:
// BaseQty = TxQty * ConversionFactor
func (e *Engine) ConvertToBase(txQty decimal.Decimal, conversionFactor decimal.Decimal) (decimal.Decimal, error) {
	if txQty.IsNegative() {
		return decimal.Zero, ErrNegativeQuantity
	}
	if conversionFactor.LessThanOrEqual(decimal.Zero) {
		return decimal.Zero, ErrZeroConversionFactor
	}

	return txQty.Mul(conversionFactor), nil
}

// ConvertFromBase translates an inventory quantity in Base Stocking UOM into transaction packaging UOM:
// TxQty = BaseQty / ConversionFactor
func (e *Engine) ConvertFromBase(baseQty decimal.Decimal, conversionFactor decimal.Decimal, precision int32) (decimal.Decimal, error) {
	if baseQty.IsNegative() {
		return decimal.Zero, ErrNegativeQuantity
	}
	if conversionFactor.LessThanOrEqual(decimal.Zero) {
		return decimal.Zero, ErrZeroConversionFactor
	}

	raw := baseQty.Div(conversionFactor)
	return raw.Round(precision), nil
}

// CalculatePrice resolves unit price for a packaging UOM:
// If customPrice is provided, it is used (bulk discounting);
// Otherwise proportional pricing: BasePrice * ConversionFactor
func (e *Engine) CalculatePrice(basePrice decimal.Decimal, conversionFactor decimal.Decimal, customPrice *decimal.Decimal) decimal.Decimal {
	if customPrice != nil && customPrice.IsPositive() {
		return *customPrice
	}
	return basePrice.Mul(conversionFactor).Round(4)
}

// ValidateQuantity ensures quantity adheres to discrete integer and precision constraints.
func (e *Engine) ValidateQuantity(qty decimal.Decimal, isDiscrete bool, maxPrecision int32) error {
	if qty.IsNegative() {
		return ErrNegativeQuantity
	}

	if isDiscrete {
		if !qty.Equal(qty.Floor()) {
			return ErrDiscreteFractional
		}
		return nil
	}

	// Check if decimal scale exceeds allowed precision limit
	if qty.Exponent() < -maxPrecision {
		// Verify if trailing digits are non-zero
		truncated := qty.Round(maxPrecision)
		if !qty.Equal(truncated) {
			return fmt.Errorf("%w: max allowed is %d", ErrExceedsPrecision, maxPrecision)
		}
	}

	return nil
}

