-- Physical stocktake / cycle count sessions (Task 8.3).
-- A session snapshots expected quantities for one warehouse, collects blind counts, and on manager
-- approval posts stock adjustments (stock_ledger_entries + balanced journals) through the same path
-- as POST /inventory/adjustments.

CREATE TABLE IF NOT EXISTS stocktake_sessions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    warehouse_id UUID NOT NULL REFERENCES warehouses(id) ON DELETE RESTRICT,
    session_number VARCHAR(50) NOT NULL,
    status VARCHAR(20) NOT NULL DEFAULT 'counting'
        CHECK (status IN ('counting', 'submitted', 'approved', 'cancelled')),
    notes TEXT,
    review_notes TEXT,
    created_by UUID,
    submitted_by UUID,
    approved_by UUID,
    cancelled_by UUID,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    submitted_at TIMESTAMPTZ,
    approved_at TIMESTAMPTZ,
    cancelled_at TIMESTAMPTZ,
    UNIQUE (organization_id, session_number)
);

-- At most one live (counting or submitted) session per warehouse.
CREATE UNIQUE INDEX IF NOT EXISTS uq_stocktake_one_open_per_warehouse
    ON stocktake_sessions (warehouse_id) WHERE status IN ('counting', 'submitted');
CREATE INDEX IF NOT EXISTS idx_stocktake_sessions_org ON stocktake_sessions (organization_id, created_at DESC);

CREATE TABLE IF NOT EXISTS stocktake_lines (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    session_id UUID NOT NULL REFERENCES stocktake_sessions(id) ON DELETE CASCADE,
    variant_id UUID NOT NULL REFERENCES product_variants(id) ON DELETE RESTRICT,
    expected_qty NUMERIC(15, 4) NOT NULL,          -- snapshot of quantity_on_hand at session creation
    counted_qty NUMERIC(15, 4),                    -- NULL = not counted
    unit_cost NUMERIC(15, 4) NOT NULL,             -- variant cost at snapshot time
    posted_qty NUMERIC(15, 4),                     -- variance actually posted on approval
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_stocktake_counted_nonneg CHECK (counted_qty IS NULL OR counted_qty >= 0),
    UNIQUE (session_id, variant_id)
);
CREATE INDEX IF NOT EXISTS idx_stocktake_lines_session ON stocktake_lines (session_id);
