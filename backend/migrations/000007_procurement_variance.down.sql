-- 000007_procurement_variance.down.sql
ALTER TABLE vendor_bills DROP COLUMN IF EXISTS variance_notes;
ALTER TABLE vendor_bills DROP COLUMN IF EXISTS is_flagged;
