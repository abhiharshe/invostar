ALTER TABLE warehouses DROP CONSTRAINT IF EXISTS chk_warehouses_primary_active;
ALTER TABLE branches DROP CONSTRAINT IF EXISTS chk_branches_primary_active;
DROP INDEX IF EXISTS uq_warehouses_primary;
DROP INDEX IF EXISTS uq_branches_primary;
ALTER TABLE warehouses DROP COLUMN IF EXISTS is_primary;
ALTER TABLE branches DROP COLUMN IF EXISTS is_primary;
