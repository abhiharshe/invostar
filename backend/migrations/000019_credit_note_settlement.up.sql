-- Credit note settlement: how the credit was settled and what stayed with the customer.
-- settlement_mode: 'allocate' (against the invoice balance, any excess becomes store credit),
-- 'store_credit' (whole amount held for the customer), 'refund' (balance paid back in cash/bank).
ALTER TABLE credit_notes ADD COLUMN IF NOT EXISTS settlement_mode VARCHAR(20) NOT NULL DEFAULT 'allocate';
ALTER TABLE credit_notes ADD COLUMN IF NOT EXISTS refund_method VARCHAR(20);
ALTER TABLE credit_notes ADD COLUMN IF NOT EXISTS store_credit_amount NUMERIC(15, 2) NOT NULL DEFAULT 0.00;

-- Credit held for the customer (memo balance; AR already carries the matching credit).
ALTER TABLE customers ADD COLUMN IF NOT EXISTS store_credit_balance NUMERIC(15, 2) NOT NULL DEFAULT 0.00;
