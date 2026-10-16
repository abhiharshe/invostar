-- ==============================================================================
-- Migration: 000003_sales_procurement.down.sql
-- Description: Revert Migration 000003
-- ==============================================================================

-- Remove Tax Category Foreign Key on Products
ALTER TABLE products DROP CONSTRAINT IF EXISTS fk_products_tax_category;

-- Procurement
DROP TABLE IF EXISTS debit_note_items CASCADE;
DROP TABLE IF EXISTS debit_notes CASCADE;
DROP TABLE IF EXISTS vendor_bill_payments CASCADE;
DROP TABLE IF EXISTS vendor_bills CASCADE;
DROP TABLE IF EXISTS grn_items CASCADE;
DROP TABLE IF EXISTS goods_received_notes CASCADE;
DROP TABLE IF EXISTS purchase_order_items CASCADE;
DROP TABLE IF EXISTS purchase_orders CASCADE;

-- B2B Sales
DROP TABLE IF EXISTS credit_note_items CASCADE;
DROP TABLE IF EXISTS credit_notes CASCADE;
DROP TABLE IF EXISTS invoice_payments CASCADE;
DROP TABLE IF EXISTS invoice_items CASCADE;
DROP TABLE IF EXISTS invoices CASCADE;
DROP TABLE IF EXISTS proforma_invoices CASCADE;
DROP TABLE IF EXISTS quotation_items CASCADE;
DROP TABLE IF EXISTS quotations CASCADE;

-- B2C POS
DROP TABLE IF EXISTS pos_return_items CASCADE;
DROP TABLE IF EXISTS pos_returns CASCADE;
DROP TABLE IF EXISTS pos_order_payments CASCADE;
DROP TABLE IF EXISTS pos_order_items CASCADE;
DROP TABLE IF EXISTS pos_orders CASCADE;
DROP TABLE IF EXISTS pos_sessions CASCADE;

-- CRM & Promotions
DROP TABLE IF EXISTS coupon_redemptions CASCADE;
DROP TABLE IF EXISTS vendors CASCADE;
DROP TABLE IF EXISTS customers CASCADE;
DROP TABLE IF EXISTS coupons CASCADE;
DROP TABLE IF EXISTS promotion_rules CASCADE;
DROP TABLE IF EXISTS promotions CASCADE;

-- Taxes
DROP TABLE IF EXISTS tax_group_items CASCADE;
DROP TABLE IF EXISTS tax_groups CASCADE;
DROP TABLE IF EXISTS tax_rates CASCADE;
DROP TABLE IF EXISTS tax_categories CASCADE;

