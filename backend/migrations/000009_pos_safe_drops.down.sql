-- 000009_pos_safe_drops.down.sql
DROP INDEX IF EXISTS idx_pos_order_items_order;
DROP INDEX IF EXISTS idx_pos_order_payments_order;
DROP INDEX IF EXISTS idx_pos_sessions_cashier_open;
DROP INDEX IF EXISTS uq_pos_sessions_one_open_per_register;
DROP TABLE IF EXISTS pos_safe_drops;
