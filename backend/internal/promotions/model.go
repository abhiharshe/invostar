package promotions

import (
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// Promotion represents a campaign or discount rule in Domain 8.
type Promotion struct {
	ID             uuid.UUID  `json:"id"`
	OrganizationID uuid.UUID  `json:"organization_id"`
	BranchID       *uuid.UUID `json:"branch_id,omitempty"`
	BranchName     string     `json:"branch_name,omitempty"`
	Name           string     `json:"name"`
	PromotionType  string     `json:"promotion_type"` // 'percentage_discount', 'flat_discount', 'bxgy', 'combo', 'tiered_volume'
	Priority       int        `json:"priority"`
	IsExclusive    bool       `json:"is_exclusive"`
	StartAt        time.Time  `json:"start_at"`
	EndAt          time.Time  `json:"end_at"`
	IsActive       bool       `json:"is_active"`
	CreatedAt      time.Time  `json:"created_at"`
}

// PromotionRule specifies the algorithmic criteria and rewards for a promotion.
type PromotionRule struct {
	ID                    uuid.UUID        `json:"id"`
	PromotionID           uuid.UUID        `json:"promotion_id"`
	MinOrderSubtotal      decimal.Decimal  `json:"min_order_subtotal"`
	DiscountPercentage    *decimal.Decimal `json:"discount_percentage,omitempty"`
	DiscountFlatAmount    *decimal.Decimal `json:"discount_flat_amount,omitempty"`
	MaxDiscountCap        *decimal.Decimal `json:"max_discount_cap,omitempty"`
	BuyQuantity           *int             `json:"buy_quantity,omitempty"`
	GetQuantity           *int             `json:"get_quantity,omitempty"`
	GetDiscountPercentage *decimal.Decimal `json:"get_discount_percentage,omitempty"`
	BuyVariantID          *uuid.UUID       `json:"buy_variant_id,omitempty"`
	BuyVariantName        string           `json:"buy_variant_name,omitempty"`
	GetVariantID          *uuid.UUID       `json:"get_variant_id,omitempty"`
	GetVariantName        string           `json:"get_variant_name,omitempty"`
	BuyCategoryID         *uuid.UUID       `json:"buy_category_id,omitempty"`
	BuyCategoryName       string           `json:"buy_category_name,omitempty"`
	GetCategoryID         *uuid.UUID       `json:"get_category_id,omitempty"`
	GetCategoryName       string           `json:"get_category_name,omitempty"`
}

// Coupon represents a claimable promotion code.
type Coupon struct {
	ID                 uuid.UUID  `json:"id"`
	OrganizationID     uuid.UUID  `json:"organization_id"`
	PromotionID        uuid.UUID  `json:"promotion_id"`
	PromotionName      string     `json:"promotion_name,omitempty"`
	Code               string     `json:"code"`
	MaxTotalUses       *int       `json:"max_total_uses,omitempty"`
	MaxUsesPerCustomer int        `json:"max_uses_per_customer"`
	CurrentUsageCount  int        `json:"current_usage_count"`
	IsActive           bool       `json:"is_active"`
	CreatedAt          time.Time  `json:"created_at"`
}

// PromotionDetail contains the full promotion with its associated rules and coupons.
type PromotionDetail struct {
	Promotion
	Rules   []PromotionRule `json:"rules"`
	Coupons []Coupon        `json:"coupons,omitempty"`
}

// CreatePromotionRequest payload for creating a promotion and initial rule.
type CreatePromotionRequest struct {
	BranchID              *uuid.UUID       `json:"branch_id,omitempty"`
	Name                  string           `json:"name"`
	PromotionType         string           `json:"promotion_type"` // 'percentage_discount', 'flat_discount', 'bxgy', 'tiered_volume'
	Priority              int              `json:"priority"`
	IsExclusive           bool             `json:"is_exclusive"`
	StartAt               time.Time        `json:"start_at"`
	EndAt                 time.Time        `json:"end_at"`
	IsActive              *bool            `json:"is_active,omitempty"`
	CouponCode            string           `json:"coupon_code,omitempty"`
	MaxCouponUses         *int             `json:"max_coupon_uses,omitempty"`
	MinOrderSubtotal      decimal.Decimal  `json:"min_order_subtotal"`
	DiscountPercentage    *decimal.Decimal `json:"discount_percentage,omitempty"`
	DiscountFlatAmount    *decimal.Decimal `json:"discount_flat_amount,omitempty"`
	MaxDiscountCap        *decimal.Decimal `json:"max_discount_cap,omitempty"`
	BuyQuantity           *int             `json:"buy_quantity,omitempty"`
	GetQuantity           *int             `json:"get_quantity,omitempty"`
	GetDiscountPercentage *decimal.Decimal `json:"get_discount_percentage,omitempty"`
	BuyVariantID          *uuid.UUID       `json:"buy_variant_id,omitempty"`
	GetVariantID          *uuid.UUID       `json:"get_variant_id,omitempty"`
	BuyCategoryID         *uuid.UUID       `json:"buy_category_id,omitempty"`
	GetCategoryID         *uuid.UUID       `json:"get_category_id,omitempty"`
}

// UpdatePromotionRequest payload for modifying a promotion.
type UpdatePromotionRequest struct {
	BranchID              *uuid.UUID       `json:"branch_id,omitempty"`
	Name                  string           `json:"name"`
	PromotionType         string           `json:"promotion_type"`
	Priority              int              `json:"priority"`
	IsExclusive           bool             `json:"is_exclusive"`
	StartAt               time.Time        `json:"start_at"`
	EndAt                 time.Time        `json:"end_at"`
	IsActive              *bool            `json:"is_active,omitempty"`
	MinOrderSubtotal      decimal.Decimal  `json:"min_order_subtotal"`
	DiscountPercentage    *decimal.Decimal `json:"discount_percentage,omitempty"`
	DiscountFlatAmount    *decimal.Decimal `json:"discount_flat_amount,omitempty"`
	MaxDiscountCap        *decimal.Decimal `json:"max_discount_cap,omitempty"`
	BuyQuantity           *int             `json:"buy_quantity,omitempty"`
	GetQuantity           *int             `json:"get_quantity,omitempty"`
	GetDiscountPercentage *decimal.Decimal `json:"get_discount_percentage,omitempty"`
	BuyVariantID          *uuid.UUID       `json:"buy_variant_id,omitempty"`
	GetVariantID          *uuid.UUID       `json:"get_variant_id,omitempty"`
	BuyCategoryID         *uuid.UUID       `json:"buy_category_id,omitempty"`
	GetCategoryID         *uuid.UUID       `json:"get_category_id,omitempty"`
}

// CreateCouponRequest payload for adding a coupon to an existing promotion.
type CreateCouponRequest struct {
	PromotionID        uuid.UUID `json:"promotion_id"`
	Code               string    `json:"code"`
	MaxTotalUses       *int      `json:"max_total_uses,omitempty"`
	MaxUsesPerCustomer int       `json:"max_uses_per_customer"`
	IsActive           *bool     `json:"is_active,omitempty"`
}

// CartItemInput represents an item in the cart submitted for promotion evaluation.
type CartItemInput struct {
	VariantID  string          `json:"variant_id"`
	CategoryID *string         `json:"category_id,omitempty"`
	Name       string          `json:"name"`
	Quantity   decimal.Decimal `json:"quantity"`
	UnitPrice  decimal.Decimal `json:"unit_price"`
	LineTotal  decimal.Decimal `json:"line_total"`
}

// ValidateCartPromotionsRequest is the payload sent by POS or sales invoicing to calculate discounts.
type ValidateCartPromotionsRequest struct {
	BranchID   *uuid.UUID      `json:"branch_id,omitempty"`
	CustomerID *uuid.UUID      `json:"customer_id,omitempty"`
	CouponCode string          `json:"coupon_code,omitempty"`
	Items      []CartItemInput `json:"items"`
	Subtotal   decimal.Decimal `json:"subtotal"`
}

// AppliedDiscount specifies an individual discount item applied to the order or line item.
type AppliedDiscount struct {
	PromotionID   uuid.UUID       `json:"promotion_id"`
	PromotionName string          `json:"promotion_name"`
	CouponCode    string          `json:"coupon_code,omitempty"`
	DiscountType  string          `json:"discount_type"` // 'order_discount', 'bxgy', 'line_item'
	TargetItem    string          `json:"target_item,omitempty"`
	Amount        decimal.Decimal `json:"amount"`
	Description   string          `json:"description"`
}

// ValidateCartPromotionsResponse is returned to cashier / checkout screen.
type ValidateCartPromotionsResponse struct {
	OriginalSubtotal decimal.Decimal   `json:"original_subtotal"`
	TotalDiscount    decimal.Decimal   `json:"total_discount"`
	FinalSubtotal    decimal.Decimal   `json:"final_subtotal"`
	AppliedDiscounts []AppliedDiscount `json:"applied_discounts"`
	CouponValid      bool              `json:"coupon_valid"`
	CouponMessage    string            `json:"coupon_message,omitempty"`
}
