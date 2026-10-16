-- ==============================================================================
-- Migration: 000004_accounting_comms.down.sql
-- Description: Revert Migration 000004
-- ==============================================================================

-- Drop foreign keys linking earlier tables
ALTER TABLE vendor_bill_payments DROP CONSTRAINT IF EXISTS fk_vendor_bill_payments_bank_account;
ALTER TABLE invoice_payments DROP CONSTRAINT IF EXISTS fk_invoice_payments_bank_account;
ALTER TABLE pos_returns DROP CONSTRAINT IF EXISTS fk_pos_returns_journal_entry;
ALTER TABLE tax_rates DROP CONSTRAINT IF EXISTS fk_tax_rates_account;
ALTER TABLE fiscal_years DROP CONSTRAINT IF EXISTS fk_fy_closing_entry;

-- Support Tickets & Chat
DROP TABLE IF EXISTS ticket_comments CASCADE;
DROP TABLE IF EXISTS support_tickets CASCADE;
DROP TABLE IF EXISTS chat_messages CASCADE;
DROP TABLE IF EXISTS chat_channel_members CASCADE;
DROP TABLE IF EXISTS chat_channels CASCADE;

-- WhatsApp
DROP TABLE IF EXISTS whatsapp_messages CASCADE;
DROP TABLE IF EXISTS whatsapp_channels CASCADE;

-- Offline POS Sync
DROP TABLE IF EXISTS pos_offline_sync_logs CASCADE;

-- Fixed Assets
DROP TABLE IF EXISTS asset_depreciation_entries CASCADE;
DROP TABLE IF EXISTS fixed_assets CASCADE;

-- Ledger & Accounting
DROP TABLE IF EXISTS fiscal_year_reopen_logs CASCADE;
DROP TABLE IF EXISTS journal_lines CASCADE;
DROP TABLE IF EXISTS journal_entries CASCADE;
DROP TABLE IF EXISTS accounts CASCADE;
DROP TABLE IF EXISTS fiscal_periods CASCADE;
DROP TABLE IF EXISTS fiscal_years CASCADE;

