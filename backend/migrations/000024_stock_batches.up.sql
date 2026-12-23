CREATE TABLE IF NOT EXISTS stock_batches (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    warehouse_id UUID NOT NULL REFERENCES warehouses(id) ON DELETE RESTRICT,
    variant_id UUID NOT NULL REFERENCES product_variants(id) ON DELETE RESTRICT,
    batch_number VARCHAR(100) NOT NULL,
    expiry_date DATE,
    quantity_on_hand NUMERIC(15, 4) NOT NULL DEFAULT 0.0000,
    unit_cost NUMERIC(15, 4) NOT NULL DEFAULT 0.0000,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(organization_id, warehouse_id, variant_id, batch_number)
);

CREATE INDEX IF NOT EXISTS idx_stock_batches_fefo
    ON stock_batches (organization_id, warehouse_id, variant_id, expiry_date ASC NULLS LAST, created_at ASC)
    WHERE quantity_on_hand > 0;

CREATE INDEX IF NOT EXISTS idx_stock_batches_expiry
    ON stock_batches (organization_id, expiry_date)
    WHERE quantity_on_hand > 0 AND expiry_date IS NOT NULL;
