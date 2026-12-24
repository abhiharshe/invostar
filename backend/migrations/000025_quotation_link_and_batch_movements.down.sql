DROP TABLE IF EXISTS stock_batch_movements;
DROP INDEX IF EXISTS uq_invoices_quotation;
ALTER TABLE invoices DROP COLUMN IF EXISTS quotation_id;
