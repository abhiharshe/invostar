-- The settings UOM screen reads and writes symbol / base flag / conversion / precision / active,
-- but 000002 only created (name, code, is_base_for_category). Add the missing columns and backfill
-- them from the existing ones so rows created by catalog/seed code keep working.
ALTER TABLE uoms ADD COLUMN IF NOT EXISTS symbol VARCHAR(20);
ALTER TABLE uoms ADD COLUMN IF NOT EXISTS is_base_unit BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE uoms ADD COLUMN IF NOT EXISTS conversion_rate NUMERIC(18, 6) NOT NULL DEFAULT 1;
ALTER TABLE uoms ADD COLUMN IF NOT EXISTS decimal_places INT NOT NULL DEFAULT 0;
ALTER TABLE uoms ADD COLUMN IF NOT EXISTS is_discrete BOOLEAN NOT NULL DEFAULT TRUE;
ALTER TABLE uoms ADD COLUMN IF NOT EXISTS is_active BOOLEAN NOT NULL DEFAULT TRUE;

UPDATE uoms SET symbol = code WHERE symbol IS NULL;
UPDATE uoms SET is_base_unit = is_base_for_category WHERE is_base_for_category AND NOT is_base_unit;
