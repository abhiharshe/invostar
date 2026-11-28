-- 000008_standardize_chart_of_accounts.down.sql
-- Intentionally a no-op: the up migration only renames and adds accounts, and journal lines may
-- already reference them. Reverting would risk corrupting posted ledger history.
SELECT 1;
