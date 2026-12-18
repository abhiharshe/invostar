ALTER TABLE customers DROP COLUMN IF EXISTS store_credit_balance;
ALTER TABLE credit_notes DROP COLUMN IF EXISTS store_credit_amount;
ALTER TABLE credit_notes DROP COLUMN IF EXISTS refund_method;
ALTER TABLE credit_notes DROP COLUMN IF EXISTS settlement_mode;
