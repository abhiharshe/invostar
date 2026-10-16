# 📏 Invostar — Unit of Measurement (UOM) & Conversion Specification

This document details the multi-tier **Unit of Measurement (UOM)** architecture, conversion formulas, fractional quantity handling, and operational workflows for inventory, purchasing, POS, and B2B sales in **Invostar**.

---

## 1. Core Principles & Architecture

Businesses rarely purchase, store, and sell products in the identical unit:
- A distributor purchases soda by the **Pallet (50 Cartons)**.
- The warehouse stores inventory by the **Carton (24 Cans)**.
- The POS cashier sells soda by the individual **Can (Piece)** or by a **6-Pack**.

Invostar implements a **Multi-UOM Architecture**:
1. **Base UOM (Stocking UOM):** The atomic unit in which warehouse stock balances and the double-entry stock ledger are strictly tracked.
2. **Purchase UOM:** The default unit used on vendor Purchase Orders and Goods Received Notes (GRN).
3. **Sales UOM:** The default unit offered on the POS counter and B2B commercial invoices.
4. **Product-Specific Conversion Matrix:** Each product can define custom conversion multipliers between units.

```mermaid
graph LR
    subgraph Procurement ["Procurement (Purchase UOM)"]
        PO["Vendor PO / GRN (e.g. 5 Cartons)"]
    end

    subgraph InventoryCore ["Inventory Engine (Base Stocking UOM)"]
        Conversion["Conversion: 1 Carton = 24 Pieces"]
        StockLedger["Stock Balance (120 Pieces)"]
    end

    subgraph Sales ["Sales Channels (Sales UOM)"]
        POS["POS Counter (Sold by Piece or 6-Pack)"]
        B2B["B2B Invoice (Sold by Carton or Box)"]
    end

    PO --> Conversion
    Conversion --> StockLedger
    StockLedger --> POS
    StockLedger --> B2B
```

---

## 2. UOM Categories & Standard Units

UOMs are grouped into categories to prevent illogical conversions (e.g. converting Liters directly to Meters without a density factor):

| Category | Base Unit | Supported Standard Units | Type | Decimal Precision |
| :--- | :--- | :--- | :--- | :--- |
| **Count / Quantity** | `Piece (pcs)` | Piece (pcs), Dozen (doz = 12), Box (bx), Pack (pk), Carton (ctn), Pallet (plt) | Discrete | 0 (Integers only) |
| **Weight** | `Gram (g)` | Milligram (mg), Gram (g), Kilogram (kg), Ton (t), Pound (lb), Ounce (oz) | Continuous | 3–4 Decimals |
| **Volume** | `Milliliter (ml)`| Milliliter (ml), Liter (L), Gallon (gal), Fluid Ounce (fl oz) | Continuous | 3–4 Decimals |
| **Length / Area** | `Meter (m)` | Millimeter (mm), Centimeter (cm), Meter (m), Foot (ft), Inch (in), Sq Meter (m²) | Continuous | 2–3 Decimals |

---

## 3. Product-Specific Conversion Matrix & Math

### 3.1 Conversion Formula
Every secondary UOM has a `conversion_factor` relative to the product's **Base UOM**:

$$\text{Quantity in Base UOM} = \text{Quantity in Transaction UOM} \times \text{conversion\_factor}$$

$$\text{Quantity in Transaction UOM} = \frac{\text{Quantity in Base UOM}}{\text{conversion\_factor}}$$

### 3.2 Real-World Product Examples

#### Example A: Discrete Retail (T-Shirts)
- **Base Stocking UOM:** `Piece (pcs)`
- **Conversions:**
  - `Box`: `conversion_factor = 12.0` (1 Box = 12 Pieces)
  - `Carton`: `conversion_factor = 144.0` (1 Carton = 12 Boxes = 144 Pieces)

*Transaction Impact:*
- Cashier sells $2 \text{ Boxes}$ on POS $\rightarrow$ Inventory is atomically decremented by $2 \times 12 = 24 \text{ Pieces}$.
- Vendor delivers $3 \text{ Cartons}$ on GRN $\rightarrow$ Inventory is incremented by $3 \times 144 = 432 \text{ Pieces}$.

#### Example B: Continuous Bulk Grocery (Organic Coffee Beans)
- **Base Stocking UOM:** `Gram (g)`
- **Conversions:**
  - `Small Bag (250g)`: `conversion_factor = 250.0`
  - `Large Bag (1kg)`: `conversion_factor = 1000.0`
  - `Burlap Sack (25kg)`: `conversion_factor = 25000.0`

---

## 4. Pricing Strategies Across UOMs

When an item is sold in a non-base UOM, Invostar supports two pricing modes:

1. **Calculated Pricing (Proportional):**
   $$\text{Unit Price}_{\text{UOM}} = \text{Base Price} \times \text{conversion\_factor}$$
2. **Explicit Override Pricing (Bulk Discounting):**
   - Individual Piece: \$10.00
   - Box of 12 Pieces: \$105.00 (Customer saves \$15 compared to buying 12 individual pieces).
   - The system allows defining custom `retail_price` and `wholesale_price` directly on the `product_uom_conversions` record.

---

## 5. Database Schema Blueprint

```sql
-- UOM Classification Categories
CREATE TABLE uom_categories (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    name VARCHAR(100) NOT NULL,                  -- 'Count', 'Weight', 'Volume', 'Length'
    is_discrete BOOLEAN NOT NULL DEFAULT TRUE,   -- TRUE: integers only (pcs); FALSE: fractions (kg, L)
    decimal_precision SMALLINT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(organization_id, name)
);

-- Master Units of Measurement
CREATE TABLE uoms (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    category_id UUID NOT NULL REFERENCES uom_categories(id) ON DELETE RESTRICT,
    name VARCHAR(100) NOT NULL,                  -- e.g. 'Kilogram', 'Piece', 'Box'
    code VARCHAR(20) NOT NULL,                   -- e.g. 'KG', 'PCS', 'BOX'
    is_base_for_category BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(organization_id, code)
);

-- Product-specific UOM Conversions
CREATE TABLE product_uom_conversions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    product_id UUID NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    uom_id UUID NOT NULL REFERENCES uoms(id) ON DELETE RESTRICT,
    conversion_factor NUMERIC(15, 6) NOT NULL,  -- How many base units are in this UOM
    is_default_purchase BOOLEAN NOT NULL DEFAULT FALSE,
    is_default_sales BOOLEAN NOT NULL DEFAULT FALSE,
    custom_retail_price NUMERIC(15, 4),         -- Optional explicit price override
    custom_wholesale_price NUMERIC(15, 4),
    barcode VARCHAR(100),                       -- Dedicated barcode for this UOM pack!
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(product_id, uom_id)
);
```

---

## 6. Channel Integration Workflows

### 6.1 POS Billing Counter Integration
- Scanned barcodes can map directly to a packaging UOM (e.g. scanning a 6-pack can barcode automatically adds 1 unit of `6-Pack` with factor 6).
- The cashier can click the UOM badge on any cart item line to switch between available packaging units (`Piece` $\leftrightarrow$ `Box` $\leftrightarrow$ `Carton`), instantly recalculating prices and stock availability.

### 6.2 Procurement & Goods Received Notes (GRN)
- Purchase Orders allow ordering in vendor units (e.g. `Pallet` or `Carton`).
- Upon GRN confirmation, the inventory service translates all quantities into Base Stocking UOM before committing to `stock_levels` and `stock_ledger_entries`.

### 6.3 B2B Invoicing
- Invoices display the traded UOM, unit price per UOM, and total packaging quantity while silently deducting the exact base unit equivalents in the background.

