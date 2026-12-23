ALTER TABLE vendor_bill_payments DROP COLUMN IF EXISTS realized_fx_gain_loss;
ALTER TABLE vendor_bill_payments DROP COLUMN IF EXISTS settlement_exchange_rate;
ALTER TABLE invoice_payments DROP COLUMN IF EXISTS realized_fx_gain_loss;
ALTER TABLE invoice_payments DROP COLUMN IF EXISTS settlement_exchange_rate;

ALTER TABLE vendor_bills DROP COLUMN IF EXISTS exchange_rate;
ALTER TABLE vendor_bills DROP COLUMN IF EXISTS currency_code;
ALTER TABLE purchase_orders DROP COLUMN IF EXISTS exchange_rate;
ALTER TABLE purchase_orders DROP COLUMN IF EXISTS currency_code;
ALTER TABLE invoices DROP COLUMN IF EXISTS exchange_rate;
ALTER TABLE invoices DROP COLUMN IF EXISTS currency_code;
ALTER TABLE quotations DROP COLUMN IF EXISTS exchange_rate;
ALTER TABLE quotations DROP COLUMN IF EXISTS currency_code;

DROP TABLE IF EXISTS delivery_challan_items CASCADE;
DROP TABLE IF EXISTS delivery_challans CASCADE;
