-- 000009_pos_safe_drops.up.sql
-- Persist cashier safe drops and guarantee one open shift per register.

CREATE TABLE IF NOT EXISTS pos_safe_drops (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    session_id UUID NOT NULL REFERENCES pos_sessions(id) ON DELETE CASCADE,
    amount NUMERIC(15, 2) NOT NULL CHECK (amount > 0),
    reason TEXT,
    created_by_user_id UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_pos_safe_drops_session ON pos_safe_drops (session_id);
CREATE INDEX IF NOT EXISTS idx_pos_safe_drops_org ON pos_safe_drops (organization_id, created_at DESC);

-- At most one open session per register.
CREATE UNIQUE INDEX IF NOT EXISTS uq_pos_sessions_one_open_per_register
    ON pos_sessions (register_id) WHERE status = 'open';

-- Lookups used by the POS handlers.
CREATE INDEX IF NOT EXISTS idx_pos_sessions_cashier_open ON pos_sessions (organization_id, cashier_user_id) WHERE status = 'open';
CREATE INDEX IF NOT EXISTS idx_pos_order_payments_order ON pos_order_payments (pos_order_id);
CREATE INDEX IF NOT EXISTS idx_pos_order_items_order ON pos_order_items (pos_order_id);
