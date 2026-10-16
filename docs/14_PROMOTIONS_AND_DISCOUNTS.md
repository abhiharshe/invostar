# 🏷️ Invostar — Promotions, Coupons & Discount Engine Specification

This document details the architecture, mathematical evaluation models, and rule execution for **Discounts, Coupons, Combos, and Buy-X-Get-Y (BXGY)** promotions in Invostar.

---

## 1. Engine Capabilities & Promotion Types

The promotion engine operates in real-time across both the **POS Billing Counter** and the **B2B Invoicing** channels.

```
┌────────────────────────────────────────────────────────┐
│               INVOSTAR PROMOTIONS ENGINE               │
├──────────────────────────┬─────────────────────────────┤
│ 1. Direct Item Discounts │ Percentage / Flat on SKU    │
│ 2. Cart-Level Thresholds │ $10 Off Orders Over $100    │
│ 3. Coupon Codes          │ 'SAVE20', Single / Multi-Use│
│ 4. Buy-X-Get-Y (BXGY)    │ Buy 2 Get 1 Free / 50% Off  │
│ 5. Combo / Bundle Deals  │ Tee + Jeans = $60 Combo     │
│ 6. Volume Tiered Pricing │ 1-4: $15, 5-9: $13, 10+: $11│
└──────────────────────────┴─────────────────────────────┘
```

---

## 2. Detailed Promotion Models

### 2.1 Buy-X-Get-Y (BXGY) & "Buy Some Get Some"
BXGY promotions encourage higher basket size by rewarding customers when a threshold quantity is reached:

| Mode | Trigger Condition (Buy X) | Reward Condition (Get Y) | Calculation Rule |
| :--- | :--- | :--- | :--- |
| **Buy 2 Get 1 Free** (Same Item) | Buy 2 units of SKU-A | Get 1 unit of SKU-A at 100% discount | Sets price of every 3rd qualifying unit to \$0.00 |
| **Buy X Get Y Discounted** (Different Item) | Buy 1 unit of Suit Jacket | Get 1 Silk Tie at 50% discount | Line discount of 50% applied to 1 Tie per Suit |
| **Category Basket BXGY** | Buy any 3 items from "Apparel" | Get the cheapest item free | Sorts qualifying cart lines by price ascending; discounts lowest line by 100% |

#### Evaluation Algorithm:
$$\text{Free Sets} = \left\lfloor \frac{\text{Total Qualifying Items}}{X + Y} \right\rfloor$$
- *Example:* Customer brings 7 T-Shirts under "Buy 2 Get 1 Free" ($X=2, Y=1$):
  $$\text{Free Sets} = \left\lfloor \frac{7}{2 + 1} \right\rfloor = \left\lfloor 2.33 \right\rfloor = 2 \text{ free shirts}$$
  Customer pays for 5 shirts; 2 shirts are discounted to \$0.00.

---

### 2.2 Coupon Codes & Redemption Limits
Coupons can be entered on the POS billing counter or B2B sales screen:
- **Public Coupons:** General marketing codes (e.g. `WELCOME10`, `BLACKFRIDAY`).
- **Single-Use Customer Vouchers:** Generated uniquely for loyalty rewards or customer compensation; automatically deactivated upon redemption.
- **Constraints:**
  - Minimum Cart Subtotal threshold (e.g. Valid only on orders $> \$75.00$).
  - Per-Customer Usage Limit (e.g. Max 1 redemption per registered phone number).
  - Maximum Discount Cap (e.g. 20% off, capped at a maximum of \$50 discount).

---

### 2.3 Bundle & Combo Pricing
Bundles define a set of distinct products sold together for a fixed promotional price:
- *Example:* "Summer Wardrobe Combo" = 1 T-Shirt (\$25) + 1 Shorts (\$30) + 1 Sunglasses (\$15) = \$70 standard.
- *Combo Price:* \$54.99.
- *Ledger & Stock Implication:* Inventory is decremented for each individual component variant; revenue is proportionately allocated across components based on their standard list price to maintain accurate gross margin reporting.

---

### 2.4 Volume / Tiered Pricing
Automatically adjusts unit prices based on the quantity purchased in the active ticket:
- $1-4 \text{ units}: \$20.00 / \text{unit}$
- $5-9 \text{ units}: \$18.00 / \text{unit}$ ($10\% \text{ savings}$)
- $10+ \text{ units}: \$15.00 / \text{unit}$ ($25\% \text{ savings}$)

---

## 3. Stacking Rules & Conflict Resolution

When multiple promotions could apply to a single cart:
1. **Priority Ordering:** Promotions have an explicit numeric `priority` ($1 = \text{Highest}$).
2. **Exclusivity Flag (`is_exclusive`):** If a high-priority promotion is marked exclusive (e.g. Black Friday Sitewide 30%), no additional coupon codes or item discounts may be stacked.
3. **Coupon Stacking Policy:** Organization settings dictate whether coupons stack on top of automatic BXGY promotions or only apply to non-promotional items.
4. **Minimum Price Floor Guardrail:** A promotion can never reduce an item's selling price below its `cost_price` or `min_selling_price` unless a manager enters an override PIN.

---

## 4. Database Schema Blueprint

```sql
-- Promotional campaigns
CREATE TABLE promotions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    branch_id UUID REFERENCES branches(id) ON DELETE CASCADE, -- NULL = All branches
    name VARCHAR(255) NOT NULL,
    promotion_type VARCHAR(50) NOT NULL,        -- 'percentage_discount', 'flat_discount', 'bxgy', 'combo', 'tiered_volume'
    priority INT NOT NULL DEFAULT 10,
    is_exclusive BOOLEAN NOT NULL DEFAULT FALSE,
    start_at TIMESTAMPTZ NOT NULL,
    end_at TIMESTAMPTZ NOT NULL,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Specific rules and parameters for the promotion
CREATE TABLE promotion_rules (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    promotion_id UUID NOT NULL REFERENCES promotions(id) ON DELETE CASCADE,
    min_order_subtotal NUMERIC(15, 2) NOT NULL DEFAULT 0.00,
    discount_percentage NUMERIC(7, 4),          -- e.g. 15.0000 for 15%
    discount_flat_amount NUMERIC(15, 2),        -- e.g. 10.00
    max_discount_cap NUMERIC(15, 2),            -- Optional ceiling
    
    -- BXGY Specific Parameters
    buy_quantity INT,                           -- 'X'
    get_quantity INT,                           -- 'Y'
    get_discount_percentage NUMERIC(7, 4),      -- 100% for Free, 50% for half-off
    buy_variant_id UUID REFERENCES product_variants(id),
    get_variant_id UUID REFERENCES product_variants(id),
    buy_category_id UUID REFERENCES categories(id),
    get_category_id UUID REFERENCES categories(id)
);

-- Coupon Codes
CREATE TABLE coupons (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    promotion_id UUID NOT NULL REFERENCES promotions(id) ON DELETE CASCADE,
    code VARCHAR(50) NOT NULL,                  -- e.g. 'SUMMER2026'
    max_total_uses INT,                         -- NULL = Unlimited
    max_uses_per_customer INT NOT NULL DEFAULT 1,
    current_usage_count INT NOT NULL DEFAULT 0,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(organization_id, code)
);

-- Redemption log to enforce limits
CREATE TABLE coupon_redemptions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    coupon_id UUID NOT NULL REFERENCES coupons(id) ON DELETE CASCADE,
    order_id UUID NOT NULL,                     -- pos_order_id or invoice_id
    customer_id UUID REFERENCES customers(id),
    customer_phone VARCHAR(50),
    discount_amount NUMERIC(15, 2) NOT NULL,
    redeemed_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
```

---

## 5. POS Checkout UX & Visual Indicators

1. **Automatic Badge:** When a BXGY threshold is reached in the cart, a soft purple badge (`#f3f0f5` background, `#766a7a` text) appears on the line: `🎉 BXGY Promo Applied: 1 Free Item`.
2. **Coupon Input:** Cashier presses `F4` (or clicks "Apply Coupon"), inputs the code; the cart recalculates subtotal, discounts, and taxes instantaneously.
3. **Printed Receipt Breakdown:** Receipt displays the original list price, promotion line deduction, and net total so the customer clearly sees their savings.

