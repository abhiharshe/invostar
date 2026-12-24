package catalog

import (
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ProductGroup represents the combo, kit, or assembly header.
type ProductGroup struct {
	ID                 uuid.UUID       `json:"id"`
	OrganizationID     uuid.UUID       `json:"organization_id"`
	ProductID          uuid.UUID       `json:"product_id"`
	ProductName        string          `json:"product_name,omitempty"`
	ProductSKU         string          `json:"product_sku,omitempty"`
	Name               string          `json:"name"`
	Description        string          `json:"description,omitempty"`
	GroupType          string          `json:"group_type"` // 'combo', 'bundle', 'assembly'
	PricingType        string          `json:"pricing_type"` // 'fixed', 'sum'
	DiscountPercentage decimal.Decimal `json:"discount_percentage"`
	AutoExplodeInPOS   bool            `json:"auto_explode_in_pos"`
	IsActive           bool            `json:"is_active"`
	TotalComponents    int             `json:"total_components,omitempty"`
	CalculatedCost     decimal.Decimal `json:"calculated_cost,omitempty"`
	CalculatedPrice    decimal.Decimal `json:"calculated_price,omitempty"`
	MaxAssemblableQty  decimal.Decimal `json:"max_assemblable_qty,omitempty"`
	CreatedAt          time.Time       `json:"created_at"`
	UpdatedAt          time.Time       `json:"updated_at"`
}

// ProductGroupItem represents an individual component within a product group recipe/BOM.
type ProductGroupItem struct {
	ID                   uuid.UUID       `json:"id"`
	OrganizationID       uuid.UUID       `json:"organization_id"`
	ProductGroupID       uuid.UUID       `json:"product_group_id"`
	ComponentProductID   uuid.UUID       `json:"component_product_id"`
	ComponentProductName string          `json:"component_product_name,omitempty"`
	ComponentVariantID   uuid.UUID       `json:"component_variant_id"`
	ComponentVariantName string          `json:"component_variant_name,omitempty"`
	ComponentSKU         string          `json:"component_sku,omitempty"`
	Quantity             decimal.Decimal `json:"quantity"`
	UOMID                *uuid.UUID      `json:"uom_id,omitempty"`
	UOMCode              string          `json:"uom_code,omitempty"`
	UnitCostSharePct     decimal.Decimal `json:"unit_cost_share_pct"`
	IsOptional           bool            `json:"is_optional"`
	SortOrder            int             `json:"sort_order"`
	ComponentCostPrice   decimal.Decimal `json:"component_cost_price,omitempty"`
	ComponentRetailPrice decimal.Decimal `json:"component_retail_price,omitempty"`
	ComponentStockOnHand decimal.Decimal `json:"component_stock_on_hand,omitempty"`
	CreatedAt            time.Time       `json:"created_at"`
	UpdatedAt            time.Time       `json:"updated_at"`
}

// ProductGroupDetail represents the complete product group with all component items.
type ProductGroupDetail struct {
	ProductGroup
	Items []ProductGroupItem `json:"items"`
}

// CreateProductGroupRequest is the payload to create a new product group.
type CreateProductGroupRequest struct {
	ProductID          *uuid.UUID                `json:"product_id,omitempty"`
	Name               string                    `json:"name"`
	Description        string                    `json:"description,omitempty"`
	SKU                string                    `json:"sku,omitempty"`
	CategoryID         *uuid.UUID                `json:"category_id,omitempty"`
	GroupType          string                    `json:"group_type"`   // 'combo', 'bundle', 'assembly'
	PricingType        string                    `json:"pricing_type"` // 'fixed', 'sum'
	FixedRetailPrice   *decimal.Decimal          `json:"fixed_retail_price,omitempty"`
	DiscountPercentage decimal.Decimal           `json:"discount_percentage"`
	AutoExplodeInPOS   bool                      `json:"auto_explode_in_pos"`
	IsActive           *bool                     `json:"is_active,omitempty"`
	Items              []ProductGroupItemRequest `json:"items"`
}

// UpdateProductGroupRequest is the payload to update an existing product group.
type UpdateProductGroupRequest struct {
	Name               string                    `json:"name"`
	Description        string                    `json:"description,omitempty"`
	GroupType          string                    `json:"group_type"`
	PricingType        string                    `json:"pricing_type"`
	FixedRetailPrice   *decimal.Decimal          `json:"fixed_retail_price,omitempty"`
	DiscountPercentage decimal.Decimal           `json:"discount_percentage"`
	AutoExplodeInPOS   bool                      `json:"auto_explode_in_pos"`
	IsActive           *bool                     `json:"is_active,omitempty"`
	Items              []ProductGroupItemRequest `json:"items,omitempty"`
}

// ProductGroupItemRequest defines a single component item payload.
type ProductGroupItemRequest struct {
	ComponentProductID uuid.UUID       `json:"component_product_id"`
	ComponentVariantID uuid.UUID       `json:"component_variant_id"`
	Quantity           decimal.Decimal `json:"quantity"`
	UOMID              *uuid.UUID      `json:"uom_id,omitempty"`
	UnitCostSharePct   decimal.Decimal `json:"unit_cost_share_pct"`
	IsOptional         bool            `json:"is_optional"`
	SortOrder          int             `json:"sort_order"`
}
