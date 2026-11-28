-- 000008_standardize_chart_of_accounts.up.sql
-- Align every existing organization with accounting.StandardChart
-- (backend/internal/accounting/chart.go). Idempotent; never deletes accounts.

-- 1. Orgs created by onboarding named 1200 "Merchandise Inventory", but billing has always
--    posted Accounts Receivable to 1200 and nothing posts inventory there. Rename to match usage.
UPDATE accounts SET name = 'Accounts Receivable (Trade Debtors)'
WHERE account_number = '1200' AND name = 'Merchandise Inventory';

-- 2. Normalize legacy names from the two old seeders.
UPDATE accounts SET name = 'Operating Checking Account (Bank)'
WHERE account_number = '1020' AND name = 'Undeposited POS Receipts';
UPDATE accounts SET name = 'Owner Capital'
WHERE account_number = '3010' AND name = 'Owner Equity & Retained Earnings';
UPDATE accounts SET name = 'Store Rent Expense'
WHERE account_number = '6010' AND name = 'Store Operating & Utility Expenses';

-- 3. Add any standard account an organization is missing.
INSERT INTO accounts (organization_id, account_number, name, account_type, is_active)
SELECT o.id, v.account_number, v.name, v.account_type, TRUE
FROM organizations o
CROSS JOIN (VALUES
    ('1010', 'Cash on Hand (POS Register Drawer)',   'asset'),
    ('1020', 'Operating Checking Account (Bank)',    'asset'),
    ('1200', 'Accounts Receivable (Trade Debtors)',  'asset'),
    ('1300', 'Merchandise Inventory Asset',          'asset'),
    ('1590', 'Accumulated Depreciation',             'asset'),
    ('2010', 'Accounts Payable (Trade Creditors)',   'liability'),
    ('2110', 'Sales Tax / VAT Payable (Output Tax)', 'liability'),
    ('3010', 'Owner Capital',                        'equity'),
    ('3020', 'Retained Earnings',                    'equity'),
    ('4010', 'Retail POS Sales Revenue',             'revenue'),
    ('4020', 'B2B Commercial Sales Revenue',         'revenue'),
    ('4080', 'Realized Foreign Exchange Gain',       'revenue'),
    ('5010', 'Cost of Goods Sold (COGS)',            'expense'),
    ('6010', 'Store Rent Expense',                   'expense'),
    ('6020', 'Utilities & Power Expense',            'expense'),
    ('6040', 'Realized Foreign Exchange Loss',       'expense'),
    ('6050', 'Depreciation Expense',                 'expense')
) AS v(account_number, name, account_type)
ON CONFLICT (organization_id, account_number) DO NOTHING;

-- 4. Retire the two legacy onboarding accounts that nothing posts to, only if they are unused.
UPDATE accounts a SET is_active = FALSE
WHERE ((a.account_number = '1030' AND a.name = 'Accounts Receivable (A/R)')
    OR (a.account_number = '2020' AND a.name = 'Sales Tax / VAT Payable'))
  AND NOT EXISTS (SELECT 1 FROM journal_lines jl WHERE jl.account_id = a.id);
