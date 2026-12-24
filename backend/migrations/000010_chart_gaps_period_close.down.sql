-- 000010_chart_gaps_period_close.down.sql
-- Intentionally keeps the added accounts (journal lines may already reference them) and only
-- drops the status constraint. Status values stay on the standardized set.
ALTER TABLE fiscal_periods DROP CONSTRAINT IF EXISTS chk_fiscal_period_status;
