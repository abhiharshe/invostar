DROP INDEX IF EXISTS idx_pos_orders_org_created;
DROP INDEX IF EXISTS idx_pos_return_items_order_item;
DROP INDEX IF EXISTS idx_pos_return_items_return;
DROP INDEX IF EXISTS idx_pos_returns_session;
DROP INDEX IF EXISTS idx_pos_returns_org_order;
DROP INDEX IF EXISTS uq_pos_returns_org_request;
ALTER TABLE pos_order_items DROP COLUMN IF EXISTS stock_deductions;
ALTER TABLE pos_returns DROP COLUMN IF EXISTS created_by_user_id;
ALTER TABLE pos_returns DROP COLUMN IF EXISTS request_id;
