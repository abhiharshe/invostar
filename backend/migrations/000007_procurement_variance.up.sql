-- 000007_procurement_variance.up.sql
ALTER TABLE vendor_bills ADD COLUMN IF NOT EXISTS is_flagged BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE vendor_bills ADD COLUMN IF NOT EXISTS variance_notes TEXT;
