-- ==============================================================================
-- Migration: 000002_catalog_inventory.down.sql
-- Description: Revert Migration 000002
-- ==============================================================================

DROP TABLE IF EXISTS stock_adjustment_items CASCADE;
DROP TABLE IF EXISTS stock_adjustments CASCADE;
DROP TABLE IF EXISTS stock_transfer_items CASCADE;
DROP TABLE IF EXISTS stock_transfers CASCADE;
DROP TABLE IF EXISTS stock_ledger_entries CASCADE;
DROP TABLE IF EXISTS stock_levels CASCADE;

DROP TABLE IF EXISTS barcodes CASCADE;
DROP TABLE IF EXISTS product_variants CASCADE;
DROP TABLE IF EXISTS product_uom_conversions CASCADE;
DROP TABLE IF EXISTS products CASCADE;
DROP TABLE IF EXISTS brands CASCADE;
DROP TABLE IF EXISTS categories CASCADE;

DROP TABLE IF EXISTS uoms CASCADE;
DROP TABLE IF EXISTS uom_categories CASCADE;

