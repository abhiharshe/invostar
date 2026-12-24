-- 000010_chart_gaps_period_close.up.sql
-- 1. Chart gaps: inventory shrinkage, gain/loss on asset disposal (mirrors accounting.StandardChart).
-- 2. Standardize fiscal period status values and enforce them.
-- Idempotent: safe to apply on a fresh DB and on one that already ran 1-9, and to re-apply.

INSERT INTO accounts (organization_id, account_number, name, account_type)
SELECT o.id, v.account_number, v.name, v.account_type
FROM organizations o
CROSS JOIN (VALUES
    ('4070', 'Gain on Asset Disposal',       'revenue'),
    ('6030', 'Inventory Shrinkage & Damage', 'expense'),
    ('6060', 'Loss on Asset Disposal',       'expense')
) AS v(account_number, name, account_type)
ON CONFLICT (organization_id, account_number) DO NOTHING;

-- fiscal_periods.status: the schema comment in 000004 said open/locked/closed, but the
-- settings API writes open/soft_closed/hard_closed. The canonical set is:
--   open        postings allowed
--   soft_closed postings rejected unless the caller holds accounting:period:lock
--   hard_closed postings always rejected (set automatically when a fiscal year is closed)
UPDATE fiscal_periods SET status = 'soft_closed' WHERE status = 'locked';
UPDATE fiscal_periods SET status = 'hard_closed' WHERE status = 'closed';

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_fiscal_period_status') THEN
        ALTER TABLE fiscal_periods ADD CONSTRAINT chk_fiscal_period_status
            CHECK (status IN ('open', 'soft_closed', 'hard_closed'));
    END IF;
END $$;

COMMENT ON COLUMN fiscal_periods.status IS 'open | soft_closed | hard_closed';
