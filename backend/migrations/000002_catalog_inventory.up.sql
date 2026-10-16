-- ==============================================================================
-- Migration: 000002_catalog_inventory.up.sql
-- Description: Multi-Tier UOM Engine, Product Catalog, Variants, Barcodes,
--              Multi-Warehouse Stock Levels, Stock Ledger, and Transfers
-- ==============================================================================

-- ------------------------------------------------------------------------------
-- Domain 4: Multi-Tier Unit of Measurement (UOM) Engine
-- ------------------------------------------------------------------------------

-- 4.1 UOM Classification Categories
CREATE TABLE IF NOT EXISTS uom_categories (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    name VARCHAR(100) NOT NULL,
    is_discrete BOOLEAN NOT NULL DEFAULT TRUE,
    decimal_precision SMALLINT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(organization_id, name)
);

-- 4.2 Master Units of Measurement
CREATE TABLE IF NOT EXISTS uoms (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    category_id UUID NOT NULL REFERENCES uom_categories(id) ON DELETE RESTRICT,
    name VARCHAR(100) NOT NULL,
    code VARCHAR(20) NOT NULL,
    is_base_for_category BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(organization_id, code)
);

-- ------------------------------------------------------------------------------
-- Domain 5: Product Catalog, Brands, Variants, Barcodes & Packaging Units
-- ------------------------------------------------------------------------------

-- 5.1 Product Categories (Hierarchical with self-referencing parent)
CREATE TABLE IF NOT EXISTS categories (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    parent_category_id UUID REFERENCES categories(id) ON DELETE RESTRICT,
    name VARCHAR(255) NOT NULL,
    code VARCHAR(50) NOT NULL,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(organization_id, code)
);

-- 5.2 Brands Master
CREATE TABLE IF NOT EXISTS brands (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    name VARCHAR(100) NOT NULL,
    code VARCHAR(50) NOT NULL,
    description TEXT,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(organization_id, code)
);

-- 5.3 Product Master (Base Stocking Entity)
CREATE TABLE IF NOT EXISTS products (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    category_id UUID REFERENCES categories(id) ON DELETE SET NULL,
    brand_id UUID REFERENCES brands(id) ON DELETE SET NULL,
    name VARCHAR(255) NOT NULL,
    description TEXT,
    product_type VARCHAR(50) NOT NULL DEFAULT 'standard', -- 'standard', 'variant_parent', 'composite', 'service'
    base_uom_id UUID NOT NULL REFERENCES uoms(id),
    tax_category_id UUID,                                -- Reference added in migration 000003
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 5.4 Packaging UOM Conversions per Product
CREATE TABLE IF NOT EXISTS product_uom_conversions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    product_id UUID NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    uom_id UUID NOT NULL REFERENCES uoms(id) ON DELETE RESTRICT,
    conversion_factor NUMERIC(15, 6) NOT NULL,           -- Ratio of base units in this packaging UOM
    is_default_purchase BOOLEAN NOT NULL DEFAULT FALSE,
    is_default_sales BOOLEAN NOT NULL DEFAULT FALSE,
    custom_retail_price NUMERIC(15, 4),
    custom_wholesale_price NUMERIC(15, 4),
    barcode VARCHAR(100),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(product_id, uom_id)
);

-- 5.5 Product Variants (Sellable SKUs)
CREATE TABLE IF NOT EXISTS product_variants (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    product_id UUID NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    sku VARCHAR(100) NOT NULL,
    variant_name VARCHAR(255) NOT NULL,
    retail_price NUMERIC(15, 4) NOT NULL DEFAULT 0.0000,
    wholesale_price NUMERIC(15, 4) NOT NULL DEFAULT 0.0000,
    cost_price NUMERIC(15, 4) NOT NULL DEFAULT 0.0000,
    min_selling_price NUMERIC(15, 4) NOT NULL DEFAULT 0.0000,
    attributes JSONB NOT NULL DEFAULT '{}'::jsonb,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(organization_id, sku)
);

-- 5.6 Barcodes Mapping
CREATE TABLE IF NOT EXISTS barcodes (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    variant_id UUID NOT NULL REFERENCES product_variants(id) ON DELETE CASCADE,
    barcode VARCHAR(100) NOT NULL,
    barcode_type VARCHAR(50) NOT NULL DEFAULT 'EAN13',
    is_primary BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(organization_id, barcode)
);

-- ------------------------------------------------------------------------------
-- Domain 6: Multi-Warehouse Inventory Control, Stock Ledger & Transfers
-- ------------------------------------------------------------------------------

-- 6.1 Real-Time Stock Balances (Always tracked in Product Base UOM)
CREATE TABLE IF NOT EXISTS stock_levels (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    warehouse_id UUID NOT NULL REFERENCES warehouses(id) ON DELETE CASCADE,
    variant_id UUID NOT NULL REFERENCES product_variants(id) ON DELETE CASCADE,
    quantity_on_hand NUMERIC(15, 4) NOT NULL DEFAULT 0.0000,
    quantity_reserved NUMERIC(15, 4) NOT NULL DEFAULT 0.0000,
    reorder_point NUMERIC(15, 4) NOT NULL DEFAULT 0.0000,
    reorder_quantity NUMERIC(15, 4) NOT NULL DEFAULT 0.0000,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(warehouse_id, variant_id)
);

-- 6.2 Append-Only Stock Ledger Entries (Immutable Audit Trail)
CREATE TABLE IF NOT EXISTS stock_ledger_entries (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    warehouse_id UUID NOT NULL REFERENCES warehouses(id) ON DELETE RESTRICT,
    variant_id UUID NOT NULL REFERENCES product_variants(id) ON DELETE RESTRICT,
    batch_number VARCHAR(100),
    expiry_date DATE,
    quantity_change NUMERIC(15, 4) NOT NULL,
    balance_after NUMERIC(15, 4) NOT NULL,
    unit_cost NUMERIC(15, 4) NOT NULL,
    reference_type VARCHAR(50) NOT NULL,                 -- 'pos_sale', 'invoice', 'purchase_grn', 'transfer_out', 'transfer_in', 'adjustment'
    reference_id UUID NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 6.3 Inter-Warehouse Stock Transfers
CREATE TABLE IF NOT EXISTS stock_transfers (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    transfer_number VARCHAR(100) NOT NULL,
    source_warehouse_id UUID NOT NULL REFERENCES warehouses(id) ON DELETE RESTRICT,
    destination_warehouse_id UUID NOT NULL REFERENCES warehouses(id) ON DELETE RESTRICT,
    status VARCHAR(50) NOT NULL DEFAULT 'draft',         -- 'draft', 'dispatched', 'received', 'discrepancy', 'cancelled'
    dispatched_at TIMESTAMPTZ,
    received_at TIMESTAMPTZ,
    dispatched_by_user_id UUID REFERENCES users(id),
    received_by_user_id UUID REFERENCES users(id),
    notes TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(organization_id, transfer_number),
    CONSTRAINT chk_different_warehouses CHECK (source_warehouse_id <> destination_warehouse_id)
);

-- 6.4 Stock Transfer Items
CREATE TABLE IF NOT EXISTS stock_transfer_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    stock_transfer_id UUID NOT NULL REFERENCES stock_transfers(id) ON DELETE CASCADE,
    variant_id UUID NOT NULL REFERENCES product_variants(id) ON DELETE RESTRICT,
    uom_id UUID NOT NULL REFERENCES uoms(id) ON DELETE RESTRICT,
    uom_conversion_factor NUMERIC(15, 6) NOT NULL DEFAULT 1.0,
    quantity_dispatched NUMERIC(15, 4) NOT NULL,
    quantity_received NUMERIC(15, 4) NOT NULL DEFAULT 0.0000,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 6.5 Stock Adjustments (Damage, Shrinkage, Audit Reconciliation)
CREATE TABLE IF NOT EXISTS stock_adjustments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    warehouse_id UUID NOT NULL REFERENCES warehouses(id) ON DELETE RESTRICT,
    adjustment_number VARCHAR(100) NOT NULL,
    reason_code VARCHAR(50) NOT NULL,                    -- 'damaged', 'expired', 'theft', 'shrinkage', 'count_variance'
    authorized_by_user_id UUID NOT NULL REFERENCES users(id),
    notes TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(organization_id, adjustment_number)
);

CREATE TABLE IF NOT EXISTS stock_adjustment_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    adjustment_id UUID NOT NULL REFERENCES stock_adjustments(id) ON DELETE CASCADE,
    variant_id UUID NOT NULL REFERENCES product_variants(id) ON DELETE RESTRICT,
    quantity_adjusted NUMERIC(15, 4) NOT NULL,
    unit_cost NUMERIC(15, 4) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- ------------------------------------------------------------------------------
-- Performance Indexes for Domains 4, 5, 6
-- ------------------------------------------------------------------------------

CREATE INDEX IF NOT EXISTS idx_uoms_category ON uoms (category_id);

CREATE INDEX IF NOT EXISTS idx_categories_org ON categories (organization_id);
CREATE INDEX IF NOT EXISTS idx_brands_org ON brands (organization_id);
CREATE INDEX IF NOT EXISTS idx_products_org_cat ON products (organization_id, category_id);

CREATE INDEX IF NOT EXISTS idx_barcodes_lookup ON barcodes (organization_id, barcode);
CREATE INDEX IF NOT EXISTS idx_product_variants_sku ON product_variants (organization_id, sku);
CREATE INDEX IF NOT EXISTS idx_product_variants_product ON product_variants (product_id);
CREATE INDEX IF NOT EXISTS idx_product_uom_conv ON product_uom_conversions (product_id, uom_id);

CREATE INDEX IF NOT EXISTS idx_stock_levels_wh_variant ON stock_levels (warehouse_id, variant_id);
CREATE INDEX IF NOT EXISTS idx_stock_ledger_history ON stock_ledger_entries (warehouse_id, variant_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_stock_ledger_ref ON stock_ledger_entries (organization_id, reference_type, reference_id);

CREATE INDEX IF NOT EXISTS idx_stock_transfers_org ON stock_transfers (organization_id, status);
CREATE INDEX IF NOT EXISTS idx_stock_transfer_items_tx ON stock_transfer_items (stock_transfer_id);

CREATE INDEX IF NOT EXISTS idx_stock_adjustments_org ON stock_adjustments (organization_id, created_at DESC);

