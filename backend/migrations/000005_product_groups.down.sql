-- ==============================================================================
-- Migration: 000005_product_groups.down.sql
-- Domain: Catalog & Bill of Materials (BOM) / Product Groups / Combos
-- ==============================================================================

DROP TABLE IF EXISTS product_group_items CASCADE;
DROP TABLE IF EXISTS product_groups CASCADE;
