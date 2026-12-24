-- ==============================================================================
-- Migration: 000005_product_groups.up.sql
-- Domain: Catalog & Bill of Materials (BOM) / Product Groups / Combos
-- ==============================================================================

-- 1. Product Groups (Header for Combos, Bundles, Kits & Assemblies)
CREATE TABLE IF NOT EXISTS product_groups (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    product_id UUID NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    name VARCHAR(255) NOT NULL,
    description TEXT,
    group_type VARCHAR(50) NOT NULL DEFAULT 'combo', -- 'combo', 'bundle', 'assembly'
    pricing_type VARCHAR(50) NOT NULL DEFAULT 'fixed', -- 'fixed' (uses parent product retail price), 'sum' (sum of component prices)
    discount_percentage NUMERIC(5, 2) NOT NULL DEFAULT 0.00,
    auto_explode_in_pos BOOLEAN NOT NULL DEFAULT TRUE, -- deduct component stock automatically during sale
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(organization_id, product_id)
);

-- 2. Product Group Items (Components / Bill of Materials Lines)
CREATE TABLE IF NOT EXISTS product_group_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    product_group_id UUID NOT NULL REFERENCES product_groups(id) ON DELETE CASCADE,
    component_product_id UUID NOT NULL REFERENCES products(id) ON DELETE RESTRICT,
    component_variant_id UUID NOT NULL REFERENCES product_variants(id) ON DELETE RESTRICT,
    quantity NUMERIC(15, 4) NOT NULL DEFAULT 1.0000,
    uom_id UUID REFERENCES uoms(id) ON DELETE SET NULL,
    unit_cost_share_pct NUMERIC(5, 2) NOT NULL DEFAULT 0.00,
    is_optional BOOLEAN NOT NULL DEFAULT FALSE,
    sort_order INT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(product_group_id, component_variant_id)
);

-- ------------------------------------------------------------------------------
-- Performance Indexes for Product Groups & BOM Queries
-- ------------------------------------------------------------------------------

CREATE INDEX IF NOT EXISTS idx_product_groups_org ON product_groups (organization_id, is_active);
CREATE INDEX IF NOT EXISTS idx_product_groups_product ON product_groups (organization_id, product_id);
CREATE INDEX IF NOT EXISTS idx_product_group_items_group ON product_group_items (product_group_id, sort_order ASC);
CREATE INDEX IF NOT EXISTS idx_product_group_items_variant ON product_group_items (organization_id, component_variant_id);
CREATE INDEX IF NOT EXISTS idx_product_group_items_product ON product_group_items (organization_id, component_product_id);
