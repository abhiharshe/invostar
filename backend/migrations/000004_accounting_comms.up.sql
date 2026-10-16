-- ==============================================================================
-- Migration: 000004_accounting_comms.up.sql
-- Description: Financial Years, Double-Entry Chart of Accounts, Journal Entries,
--              Fixed Assets, Offline POS Sync Logs, WhatsApp Channels, and Real-Time Chat & Support Tickets
-- ==============================================================================

-- ------------------------------------------------------------------------------
-- Domain 13: Double-Entry Accounting Ledger & Financial Years
-- ------------------------------------------------------------------------------

-- 13.1 Financial Years (Fiscal Calendars)
CREATE TABLE IF NOT EXISTS fiscal_years (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    name VARCHAR(100) NOT NULL,
    code VARCHAR(20) NOT NULL,
    start_date DATE NOT NULL,
    end_date DATE NOT NULL,
    status VARCHAR(50) NOT NULL DEFAULT 'upcoming',       -- 'upcoming', 'open', 'closed'
    is_current BOOLEAN NOT NULL DEFAULT FALSE,
    closed_at TIMESTAMPTZ,
    closed_by_user_id UUID REFERENCES users(id),
    closing_journal_entry_id UUID,                       -- Foreign key added below
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(organization_id, code),
    CONSTRAINT chk_fy_dates CHECK (end_date > start_date)
);

-- 13.2 Monthly / Quarterly Fiscal Periods
CREATE TABLE IF NOT EXISTS fiscal_periods (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    fiscal_year_id UUID NOT NULL REFERENCES fiscal_years(id) ON DELETE CASCADE,
    period_number SMALLINT NOT NULL,
    name VARCHAR(50) NOT NULL,
    start_date DATE NOT NULL,
    end_date DATE NOT NULL,
    status VARCHAR(50) NOT NULL DEFAULT 'open',          -- 'open', 'locked', 'closed'
    locked_at TIMESTAMPTZ,
    locked_by_user_id UUID REFERENCES users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(fiscal_year_id, period_number)
);

-- 13.3 Chart of Accounts
CREATE TABLE IF NOT EXISTS accounts (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    account_number VARCHAR(50) NOT NULL,                 -- e.g. '1010', '2110', '4010'
    name VARCHAR(255) NOT NULL,
    account_type VARCHAR(50) NOT NULL,                  -- 'asset', 'liability', 'equity', 'revenue', 'expense'
    parent_account_id UUID REFERENCES accounts(id) ON DELETE RESTRICT,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(organization_id, account_number)
);

-- 13.4 Balanced Journal Entry Header
CREATE TABLE IF NOT EXISTS journal_entries (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    entry_number VARCHAR(100) NOT NULL,
    entry_date DATE NOT NULL,
    reference_type VARCHAR(50) NOT NULL,                -- 'pos_order', 'invoice', 'payment', 'inventory_valuation', 'year_end_close'
    reference_id UUID NOT NULL,
    narration TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(organization_id, entry_number)
);

-- 13.5 Balanced Journal Lines (Debits and Credits)
CREATE TABLE IF NOT EXISTS journal_lines (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    journal_entry_id UUID NOT NULL REFERENCES journal_entries(id) ON DELETE CASCADE,
    account_id UUID NOT NULL REFERENCES accounts(id) ON DELETE RESTRICT,
    branch_id UUID REFERENCES branches(id) ON DELETE SET NULL,
    debit NUMERIC(15, 2) NOT NULL DEFAULT 0.00,
    credit NUMERIC(15, 2) NOT NULL DEFAULT 0.00,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_debit_credit_exclusive CHECK (
        (debit > 0 AND credit = 0) OR (credit > 0 AND debit = 0)
    )
);

-- 13.6 Fiscal Year Reopen Logs
CREATE TABLE IF NOT EXISTS fiscal_year_reopen_logs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    fiscal_year_id UUID NOT NULL REFERENCES fiscal_years(id) ON DELETE CASCADE,
    reopened_by_user_id UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    reason TEXT NOT NULL,
    ip_address VARCHAR(50),
    reopened_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Complete Cross-Domain Foreign Keys
ALTER TABLE fiscal_years ADD CONSTRAINT fk_fy_closing_entry
    FOREIGN KEY (closing_journal_entry_id) REFERENCES journal_entries(id) ON DELETE SET NULL;

ALTER TABLE tax_rates ADD CONSTRAINT fk_tax_rates_account
    FOREIGN KEY (ledger_account_id) REFERENCES accounts(id) ON DELETE SET NULL;

ALTER TABLE pos_returns ADD CONSTRAINT fk_pos_returns_journal_entry
    FOREIGN KEY (journal_entry_id) REFERENCES journal_entries(id) ON DELETE SET NULL;

ALTER TABLE invoice_payments ADD CONSTRAINT fk_invoice_payments_bank_account
    FOREIGN KEY (bank_account_id) REFERENCES accounts(id) ON DELETE SET NULL;

ALTER TABLE vendor_bill_payments ADD CONSTRAINT fk_vendor_bill_payments_bank_account
    FOREIGN KEY (bank_account_id) REFERENCES accounts(id) ON DELETE SET NULL;

-- ------------------------------------------------------------------------------
-- Domain 18: Fixed Assets & Depreciation Engine
-- ------------------------------------------------------------------------------

CREATE TABLE IF NOT EXISTS fixed_assets (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    branch_id UUID REFERENCES branches(id) ON DELETE SET NULL,
    asset_code VARCHAR(50) NOT NULL,
    name VARCHAR(255) NOT NULL,
    category VARCHAR(50) NOT NULL,                       -- 'pos_hardware', 'store_fixtures', 'vehicles', 'machinery'
    purchase_date DATE NOT NULL,
    purchase_cost NUMERIC(15, 2) NOT NULL,
    salvage_value NUMERIC(15, 2) NOT NULL DEFAULT 0.00,
    useful_life_months INT NOT NULL,
    depreciation_method VARCHAR(20) NOT NULL DEFAULT 'straight_line', -- 'straight_line', 'declining_balance'
    asset_account_id UUID NOT NULL REFERENCES accounts(id) ON DELETE RESTRICT,
    depreciation_expense_account_id UUID NOT NULL REFERENCES accounts(id) ON DELETE RESTRICT,
    accumulated_depreciation_account_id UUID NOT NULL REFERENCES accounts(id) ON DELETE RESTRICT,
    current_book_value NUMERIC(15, 2) NOT NULL,
    status VARCHAR(20) NOT NULL DEFAULT 'active',        -- 'active', 'fully_depreciated', 'disposed', 'written_off'
    disposal_date DATE,
    disposal_proceeds NUMERIC(15, 2),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(organization_id, asset_code)
);

CREATE TABLE IF NOT EXISTS asset_depreciation_entries (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    fixed_asset_id UUID NOT NULL REFERENCES fixed_assets(id) ON DELETE CASCADE,
    fiscal_year_id UUID NOT NULL REFERENCES fiscal_years(id) ON DELETE RESTRICT,
    period_month INT NOT NULL,
    depreciation_date DATE NOT NULL,
    depreciation_amount NUMERIC(15, 2) NOT NULL,
    accumulated_depreciation_to_date NUMERIC(15, 2) NOT NULL,
    ending_book_value NUMERIC(15, 2) NOT NULL,
    journal_entry_id UUID REFERENCES journal_entries(id) ON DELETE RESTRICT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(fixed_asset_id, fiscal_year_id, period_month)
);

-- ------------------------------------------------------------------------------
-- Domain 19: Offline POS Sync & Reconciliation Logs
-- ------------------------------------------------------------------------------

CREATE TABLE IF NOT EXISTS pos_offline_sync_logs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    branch_id UUID NOT NULL REFERENCES branches(id) ON DELETE CASCADE,
    register_id UUID NOT NULL REFERENCES registers(id) ON DELETE CASCADE,
    sync_id UUID NOT NULL,
    offline_receipt_number VARCHAR(100) NOT NULL,
    pos_order_id UUID REFERENCES pos_orders(id) ON DELETE SET NULL,
    client_created_at TIMESTAMPTZ NOT NULL,
    synced_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    status VARCHAR(20) NOT NULL DEFAULT 'success',       -- 'success', 'variance_logged', 'overdraft_flagged'
    inventory_variance_qty NUMERIC(15, 4) DEFAULT 0.0000,
    variance_reason TEXT,
    resolved_by_user_id UUID REFERENCES users(id) ON DELETE SET NULL,
    UNIQUE(organization_id, sync_id)
);

-- ------------------------------------------------------------------------------
-- Domain 14: WhatsApp Cloud API Integration
-- ------------------------------------------------------------------------------

CREATE TABLE IF NOT EXISTS whatsapp_channels (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    branch_id UUID REFERENCES branches(id) ON DELETE SET NULL,
    phone_number_id VARCHAR(100) NOT NULL,
    waba_id VARCHAR(100) NOT NULL,
    display_phone VARCHAR(50) NOT NULL,
    access_token TEXT NOT NULL,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS whatsapp_messages (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    branch_id UUID REFERENCES branches(id) ON DELETE SET NULL,
    direction VARCHAR(10) NOT NULL,                      -- 'outbound', 'inbound'
    recipient_phone VARCHAR(50) NOT NULL,
    sender_phone VARCHAR(50) NOT NULL,
    wa_message_id VARCHAR(255) UNIQUE,
    template_name VARCHAR(100),
    message_body TEXT NOT NULL,
    media_url TEXT,
    reference_type VARCHAR(50),                          -- 'pos_order', 'invoice', 'support_ticket'
    reference_id UUID,
    status VARCHAR(50) NOT NULL DEFAULT 'queued',        -- 'queued', 'sent', 'delivered', 'read', 'failed'
    error_message TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- ------------------------------------------------------------------------------
-- Domain 15: Real-Time Team Chat & Support Ticketing
-- ------------------------------------------------------------------------------

CREATE TABLE IF NOT EXISTS chat_channels (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    branch_id UUID REFERENCES branches(id) ON DELETE CASCADE,
    name VARCHAR(100),
    channel_type VARCHAR(50) NOT NULL,                   -- 'branch', 'department', 'direct', 'transaction'
    reference_type VARCHAR(50),                          -- 'stock_transfer', 'pos_order', 'invoice'
    reference_id UUID,
    is_private BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS chat_channel_members (
    channel_id UUID NOT NULL REFERENCES chat_channels(id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    joined_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    last_read_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY(channel_id, user_id)
);

CREATE TABLE IF NOT EXISTS chat_messages (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    channel_id UUID NOT NULL REFERENCES chat_channels(id) ON DELETE CASCADE,
    sender_id UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    message_text TEXT NOT NULL,
    attachments JSONB NOT NULL DEFAULT '[]'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS support_tickets (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    branch_id UUID REFERENCES branches(id) ON DELETE SET NULL,
    ticket_number VARCHAR(50) NOT NULL UNIQUE,
    title VARCHAR(255) NOT NULL,
    description TEXT NOT NULL,
    category VARCHAR(50) NOT NULL,                        -- 'pos_hardware', 'inventory', 'billing', 'customer'
    source VARCHAR(50) NOT NULL,                          -- 'internal_staff', 'whatsapp', 'email'
    priority VARCHAR(50) NOT NULL DEFAULT 'medium',       -- 'low', 'medium', 'high', 'urgent'
    status VARCHAR(50) NOT NULL DEFAULT 'new',            -- 'new', 'assigned', 'in_progress', 'resolved', 'closed'
    reporter_user_id UUID REFERENCES users(id),
    customer_id UUID REFERENCES customers(id),
    customer_phone VARCHAR(50),
    assigned_user_id UUID REFERENCES users(id),
    sla_due_at TIMESTAMPTZ,
    resolved_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS ticket_comments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    ticket_id UUID NOT NULL REFERENCES support_tickets(id) ON DELETE CASCADE,
    author_user_id UUID REFERENCES users(id),
    comment_text TEXT NOT NULL,
    is_internal_note BOOLEAN NOT NULL DEFAULT FALSE,
    attachments JSONB NOT NULL DEFAULT '[]'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- ------------------------------------------------------------------------------
-- Performance Indexes for Domains 13, 14, 15, 18, 19
-- ------------------------------------------------------------------------------

CREATE INDEX IF NOT EXISTS idx_accounts_org ON accounts (organization_id, account_number);
CREATE INDEX IF NOT EXISTS idx_journal_entries_date ON journal_entries (organization_id, entry_date);
CREATE INDEX IF NOT EXISTS idx_journal_entries_ref ON journal_entries (organization_id, reference_type, reference_id);
CREATE INDEX IF NOT EXISTS idx_journal_lines_account ON journal_lines (account_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_journal_lines_entry ON journal_lines (journal_entry_id);

CREATE INDEX IF NOT EXISTS idx_fixed_assets_status ON fixed_assets (organization_id, status);
CREATE INDEX IF NOT EXISTS idx_asset_deprec_asset ON asset_depreciation_entries (fixed_asset_id, depreciation_date DESC);

CREATE INDEX IF NOT EXISTS idx_pos_offline_sync ON pos_offline_sync_logs (organization_id, register_id, synced_at DESC);

CREATE INDEX IF NOT EXISTS idx_whatsapp_messages_status ON whatsapp_messages (organization_id, status);
CREATE INDEX IF NOT EXISTS idx_whatsapp_messages_ref ON whatsapp_messages (reference_type, reference_id);

CREATE INDEX IF NOT EXISTS idx_chat_messages_channel ON chat_messages (channel_id, created_at ASC);
CREATE INDEX IF NOT EXISTS idx_support_tickets_status ON support_tickets (organization_id, status, priority);
CREATE INDEX IF NOT EXISTS idx_ticket_comments_ticket ON ticket_comments (ticket_id, created_at ASC);

