package promotions

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/shopspring/decimal"
)

// Engine evaluates cart line items against active promotions, rules, and coupon codes.
type Engine struct{}

// NewEngine creates a new promotion calculation engine.
func NewEngine() *Engine {
	return &Engine{}
}

// EvaluateCart executes rule checking and calculates discounts for a given shopping cart.
func (e *Engine) EvaluateCart(
	req ValidateCartPromotionsRequest,
	activePromos []PromotionDetail,
	coupon *Coupon,
) ValidateCartPromotionsResponse {
	now := time.Now().UTC()

	// Compute verified subtotal from line items
	computedSubtotal := decimal.Zero
	for _, item := range req.Items {
		itemTotal := item.Quantity.Mul(item.UnitPrice)
		computedSubtotal = computedSubtotal.Add(itemTotal)
	}
	if req.Subtotal.IsPositive() {
		computedSubtotal = req.Subtotal
	}

	res := ValidateCartPromotionsResponse{
		OriginalSubtotal: computedSubtotal,
		TotalDiscount:    decimal.Zero,
		FinalSubtotal:    computedSubtotal,
		AppliedDiscounts: make([]AppliedDiscount, 0),
		CouponValid:      false,
	}

	// 1. Coupon code validation
	var couponPromoID *string
	if req.CouponCode != "" {
		codeNorm := strings.ToUpper(strings.TrimSpace(req.CouponCode))
		if coupon == nil || !strings.EqualFold(coupon.Code, codeNorm) {
			res.CouponMessage = fmt.Sprintf("Coupon code '%s' not found", codeNorm)
		} else if !coupon.IsActive {
			res.CouponMessage = fmt.Sprintf("Coupon code '%s' is inactive", codeNorm)
		} else if coupon.MaxTotalUses != nil && coupon.CurrentUsageCount >= *coupon.MaxTotalUses {
			res.CouponMessage = fmt.Sprintf("Coupon code '%s' has reached maximum usage limit", codeNorm)
		} else {
			res.CouponValid = true
			res.CouponMessage = fmt.Sprintf("Coupon code '%s' applied successfully", codeNorm)
			cID := coupon.PromotionID.String()
			couponPromoID = &cID
		}
	}

	// 2. Sort promotions by priority descending
	sort.Slice(activePromos, func(i, j int) bool {
		return activePromos[i].Priority > activePromos[j].Priority
	})

	remainingSubtotal := computedSubtotal

	// 3. Evaluate each promotion
	for _, promo := range activePromos {
		// Must be active and within campaign dates
		if !promo.IsActive {
			continue
		}
		if now.Before(promo.StartAt) || now.After(promo.EndAt) {
			continue
		}

		// Branch scope check
		if promo.BranchID != nil && req.BranchID != nil && *promo.BranchID != *req.BranchID {
			continue
		}

		// If this promotion has coupons attached, only apply if coupon was validated
		if len(promo.Coupons) > 0 {
			if couponPromoID == nil || *couponPromoID != promo.ID.String() {
				continue
			}
		}

		appliedAnyForPromo := false

		// Evaluate Rules
		for _, rule := range promo.Rules {
			// Subtotal minimum requirement
			if computedSubtotal.LessThan(rule.MinOrderSubtotal) {
				continue
			}

			switch promo.PromotionType {
			case "percentage_discount":
				if rule.DiscountPercentage != nil && rule.DiscountPercentage.IsPositive() {
					pct := rule.DiscountPercentage.Div(decimal.NewFromInt(100))
					discountAmt := computedSubtotal.Mul(pct).Round(2)

					if rule.MaxDiscountCap != nil && rule.MaxDiscountCap.IsPositive() && discountAmt.GreaterThan(*rule.MaxDiscountCap) {
						discountAmt = *rule.MaxDiscountCap
					}
					if discountAmt.GreaterThan(remainingSubtotal) {
						discountAmt = remainingSubtotal
					}

					if discountAmt.IsPositive() {
						res.AppliedDiscounts = append(res.AppliedDiscounts, AppliedDiscount{
							PromotionID:   promo.ID,
							PromotionName: promo.Name,
							CouponCode:    req.CouponCode,
							DiscountType:  "percentage_discount",
							Amount:        discountAmt,
							Description:   fmt.Sprintf("%s%% off order (max $%s)", rule.DiscountPercentage.String(), formatCap(rule.MaxDiscountCap)),
						})
						res.TotalDiscount = res.TotalDiscount.Add(discountAmt)
						remainingSubtotal = remainingSubtotal.Sub(discountAmt)
						appliedAnyForPromo = true
					}
				}

			case "flat_discount":
				if rule.DiscountFlatAmount != nil && rule.DiscountFlatAmount.IsPositive() {
					discountAmt := *rule.DiscountFlatAmount
					if discountAmt.GreaterThan(remainingSubtotal) {
						discountAmt = remainingSubtotal
					}

					if discountAmt.IsPositive() {
						res.AppliedDiscounts = append(res.AppliedDiscounts, AppliedDiscount{
							PromotionID:   promo.ID,
							PromotionName: promo.Name,
							CouponCode:    req.CouponCode,
							DiscountType:  "flat_discount",
							Amount:        discountAmt,
							Description:   fmt.Sprintf("$%s flat order discount", discountAmt.StringFixed(2)),
						})
						res.TotalDiscount = res.TotalDiscount.Add(discountAmt)
						remainingSubtotal = remainingSubtotal.Sub(discountAmt)
						appliedAnyForPromo = true
					}
				}

			case "bxgy":
				// Buy X Get Y logic
				if rule.BuyQuantity == nil || *rule.BuyQuantity <= 0 {
					continue
				}
				getQtyRule := 1
				if rule.GetQuantity != nil && *rule.GetQuantity > 0 {
					getQtyRule = *rule.GetQuantity
				}
				getDiscountPct := decimal.NewFromInt(100) // Default 100% free
				if rule.GetDiscountPercentage != nil && rule.GetDiscountPercentage.IsPositive() {
					getDiscountPct = *rule.GetDiscountPercentage
				}

				sameTargetPool := (rule.BuyVariantID == nil && rule.GetVariantID == nil && rule.BuyCategoryID == nil && rule.GetCategoryID == nil) ||
					(rule.BuyVariantID != nil && rule.GetVariantID != nil && *rule.BuyVariantID == *rule.GetVariantID) ||
					(rule.BuyCategoryID != nil && rule.GetCategoryID != nil && *rule.BuyCategoryID == *rule.GetCategoryID)

				if sameTargetPool {
					// Count total qualifying items in cart
					var totalPoolQty decimal.Decimal
					for _, item := range req.Items {
						match := false
						if rule.BuyVariantID != nil && item.VariantID == rule.BuyVariantID.String() {
							match = true
						} else if rule.BuyCategoryID != nil && item.CategoryID != nil && *item.CategoryID == rule.BuyCategoryID.String() {
							match = true
						} else if rule.BuyVariantID == nil && rule.BuyCategoryID == nil {
							match = true
						}
						if match {
							totalPoolQty = totalPoolQty.Add(item.Quantity)
						}
					}

					setReq := decimal.NewFromInt(int64(*rule.BuyQuantity + getQtyRule))
					if totalPoolQty.GreaterThanOrEqual(setReq) {
						timesQualified := totalPoolQty.Div(setReq).Floor().IntPart()
						freeUnitsToAllocate := decimal.NewFromInt(timesQualified * int64(getQtyRule))

						// Apply free units to matching items in the pool
						for _, item := range req.Items {
							if freeUnitsToAllocate.IsZero() {
								break
							}
							match := false
							if rule.BuyVariantID != nil && item.VariantID == rule.BuyVariantID.String() {
								match = true
							} else if rule.BuyCategoryID != nil && item.CategoryID != nil && *item.CategoryID == rule.BuyCategoryID.String() {
								match = true
							} else if rule.BuyVariantID == nil && rule.BuyCategoryID == nil {
								match = true
							}

							if match {
								unitsToDiscount := decimal.Min(freeUnitsToAllocate, item.Quantity)
								discountAmt := unitsToDiscount.Mul(item.UnitPrice).Mul(getDiscountPct.Div(decimal.NewFromInt(100))).Round(2)
								if discountAmt.GreaterThan(remainingSubtotal) {
									discountAmt = remainingSubtotal
								}
								if discountAmt.IsPositive() {
									res.AppliedDiscounts = append(res.AppliedDiscounts, AppliedDiscount{
										PromotionID:   promo.ID,
										PromotionName: promo.Name,
										CouponCode:    req.CouponCode,
										DiscountType:  "bxgy",
										TargetItem:    item.Name,
										Amount:        discountAmt,
										Description:   fmt.Sprintf("Buy %d Get %d (applied to %s)", *rule.BuyQuantity, getQtyRule, item.Name),
									})
									res.TotalDiscount = res.TotalDiscount.Add(discountAmt)
									remainingSubtotal = remainingSubtotal.Sub(discountAmt)
									freeUnitsToAllocate = freeUnitsToAllocate.Sub(unitsToDiscount)
									appliedAnyForPromo = true
								}
							}
						}
					}
				} else {
					// Separate Buy and Get pools (e.g. Buy Laptop, Get Mouse free)
					var totalBuyQty decimal.Decimal
					for _, item := range req.Items {
						if (rule.BuyVariantID != nil && item.VariantID == rule.BuyVariantID.String()) ||
							(rule.BuyCategoryID != nil && item.CategoryID != nil && *item.CategoryID == rule.BuyCategoryID.String()) {
							totalBuyQty = totalBuyQty.Add(item.Quantity)
						}
					}

					buyReq := decimal.NewFromInt(int64(*rule.BuyQuantity))
					if totalBuyQty.GreaterThanOrEqual(buyReq) {
						timesQualified := totalBuyQty.Div(buyReq).Floor().IntPart()
						eligibleFreeUnits := decimal.NewFromInt(timesQualified * int64(getQtyRule))

						for _, item := range req.Items {
							if eligibleFreeUnits.IsZero() {
								break
							}
							if (rule.GetVariantID != nil && item.VariantID == rule.GetVariantID.String()) ||
								(rule.GetCategoryID != nil && item.CategoryID != nil && *item.CategoryID == rule.GetCategoryID.String()) {
								unitsToDiscount := decimal.Min(eligibleFreeUnits, item.Quantity)
								discountAmt := unitsToDiscount.Mul(item.UnitPrice).Mul(getDiscountPct.Div(decimal.NewFromInt(100))).Round(2)
								if discountAmt.GreaterThan(remainingSubtotal) {
									discountAmt = remainingSubtotal
								}
								if discountAmt.IsPositive() {
									res.AppliedDiscounts = append(res.AppliedDiscounts, AppliedDiscount{
										PromotionID:   promo.ID,
										PromotionName: promo.Name,
										CouponCode:    req.CouponCode,
										DiscountType:  "bxgy",
										TargetItem:    item.Name,
										Amount:        discountAmt,
										Description:   fmt.Sprintf("Buy %d Get %d (applied to %s)", *rule.BuyQuantity, getQtyRule, item.Name),
									})
									res.TotalDiscount = res.TotalDiscount.Add(discountAmt)
									remainingSubtotal = remainingSubtotal.Sub(discountAmt)
									eligibleFreeUnits = eligibleFreeUnits.Sub(unitsToDiscount)
									appliedAnyForPromo = true
								}
							}
						}
					}
				}
			}
		}

		// If this promotion was exclusive and applied, stop further promotions
		if appliedAnyForPromo && promo.IsExclusive {
			break
		}
	}

	if remainingSubtotal.IsNegative() {
		res.FinalSubtotal = decimal.Zero
	} else {
		res.FinalSubtotal = remainingSubtotal
	}

	return res
}

func formatCap(cap *decimal.Decimal) string {
	if cap == nil || cap.IsZero() {
		return "no cap"
	}
	return cap.StringFixed(2)
}
