-- POS returns: retry key, who processed the return, and the stock each sale line consumed.
ALTER TABLE pos_returns ADD COLUMN IF NOT EXISTS request_id UUID;
ALTER TABLE pos_returns ADD COLUMN IF NOT EXISTS created_by_user_id UUID REFERENCES users(id) ON DELETE SET NULL;

-- [{"variant_id","quantity","unit_cost"}] in base units for the whole line. Needed to restock
-- composite products correctly. NULL on lines sold before this migration.
ALTER TABLE pos_order_items ADD COLUMN IF NOT EXISTS stock_deductions JSONB;

CREATE UNIQUE INDEX IF NOT EXISTS uq_pos_returns_org_request ON pos_returns (organization_id, request_id);
CREATE INDEX IF NOT EXISTS idx_pos_returns_org_order ON pos_returns (organization_id, original_pos_order_id);
CREATE INDEX IF NOT EXISTS idx_pos_returns_session ON pos_returns (session_id);
CREATE INDEX IF NOT EXISTS idx_pos_return_items_return ON pos_return_items (pos_return_id);
CREATE INDEX IF NOT EXISTS idx_pos_return_items_order_item ON pos_return_items (original_order_item_id);
CREATE INDEX IF NOT EXISTS idx_pos_orders_org_created ON pos_orders (organization_id, created_at DESC);
