-- ==============================================================================
-- Seeder: 01_system_seed.sql (Tier 1: Master System Registry)
-- Description: Core immutable permissions registry required for platform boot
-- ==============================================================================

INSERT INTO permissions (code, domain, resource, action, name, description)
VALUES
    -- POS Billing Counter Permissions
    ('pos:cart:view', 'pos', 'cart', 'view', 'View POS Billing Counter', 'Access the high-speed cashier checkout terminal'),
    ('pos:cart:discount', 'pos', 'cart', 'discount', 'Apply Cart Discounts', 'Apply percentage or flat amount discounts to cart or items'),
    ('pos:cart:price_override', 'pos', 'cart', 'price_override', 'Override Selling Price', 'Authorize manual price changes during cashier checkout'),
    ('pos:cart:void', 'pos', 'cart', 'void', 'Void Items / Cancel Cart', 'Cancel active cashier carts or void specific line items'),
    ('pos:cart:park', 'pos', 'cart', 'park', 'Park and Recall Orders', 'Temporarily suspend and restore cashier cart sessions'),
    ('pos:session:open', 'pos', 'session', 'open', 'Open Cashier Session', 'Start register shift and submit opening cash float'),
    ('pos:session:close', 'pos', 'session', 'close', 'Close Cashier Session', 'Close register shift and generate Z-Report cash count'),
    ('pos:session:safe_drop', 'pos', 'session', 'safe_drop', 'Execute Cash Safe Drop', 'Record mid-shift cash drop to store vault'),
    ('pos:return:process', 'pos', 'return', 'process', 'Process Sales Returns', 'Refund customer purchases or process exchange items'),

    -- Catalog & Product Master Permissions
    ('catalog:product:view', 'catalog', 'product', 'view', 'View Product Catalog', 'Browse products, variants, SKUs, and retail pricing'),
    ('catalog:product:create', 'catalog', 'product', 'create', 'Create Products', 'Add new products, variants, barcodes, and UOM conversions'),
    ('catalog:product:edit', 'catalog', 'product', 'edit', 'Edit Products', 'Modify product details, categories, and barcodes'),
    ('catalog:product:delete', 'catalog', 'product', 'delete', 'Archive / Delete Products', 'Remove or disable products from catalog'),
    ('catalog:price:view_cost', 'catalog', 'price', 'view_cost', 'View Cost Prices', 'Access confidential vendor purchase costs and gross margins'),
    ('catalog:price:edit', 'catalog', 'price', 'edit', 'Edit Price Tiers', 'Update retail, wholesale, and minimum selling price tiers'),

    -- Inventory Control Permissions
    ('inventory:stock:view', 'inventory', 'stock', 'view', 'View Stock Balances', 'Inspect warehouse stock levels on hand and reserved'),
    ('inventory:transfer:create', 'inventory', 'transfer', 'create', 'Create Stock Transfers', 'Initiate inter-warehouse inventory transit requests'),
    ('inventory:transfer:approve', 'inventory', 'transfer', 'approve', 'Approve Stock Transfers', 'Authorize and dispatch in-transit warehouse shipments'),
    ('inventory:transfer:receive', 'inventory', 'transfer', 'receive', 'Receive Stock Transfers', 'Confirm receipt and record destination inventory counts'),
    ('inventory:adjust:create', 'inventory', 'adjust', 'create', 'Create Stock Adjustments', 'Record shrinkage, damage, spoilage, or audit variances'),

    -- B2B Sales & Invoicing Permissions
    ('invoicing:quote:create', 'invoicing', 'quote', 'create', 'Create B2B Quotations', 'Author estimates and quotations for commercial clients'),
    ('invoicing:invoice:create', 'invoicing', 'invoice', 'create', 'Create Invoices', 'Draft commercial sales invoices and proformas'),
    ('invoicing:invoice:approve', 'invoicing', 'invoice', 'approve', 'Finalize Invoices', 'Issue formal tax invoices and post to receivables'),
    ('invoicing:credit_note', 'invoicing', 'credit_note', 'create', 'Issue Credit Notes', 'Approve customer credit notes and price adjustments'),
    ('invoicing:payment:record', 'invoicing', 'payment', 'record', 'Record Payments', 'Log full or partial invoice customer settlements'),

    -- Procurement & Vendor Permissions
    ('procurement:po:create', 'procurement', 'po', 'create', 'Create Purchase Orders', 'Generate vendor purchase orders'),
    ('procurement:po:approve', 'procurement', 'po', 'approve', 'Approve Purchase Orders', 'Authorize purchase orders for vendor dispatch'),
    ('procurement:grn:create', 'procurement', 'grn', 'create', 'Process GRN Intake', 'Verify warehouse intake and allocate landed costs'),
    ('procurement:bill:record', 'procurement', 'bill', 'record', 'Process Vendor Bills', 'Log accounts payable vendor bills and debit notes'),

    -- Double-Entry Accounting Ledger Permissions
    ('accounting:journal:view', 'accounting', 'journal', 'view', 'View General Ledger', 'Inspect automated and manual double-entry journal entries'),
    ('accounting:journal:post', 'accounting', 'journal', 'post', 'Post Manual Journals', 'Create manual adjusting or reversing journal entries'),
    ('accounting:period:lock', 'accounting', 'period', 'lock', 'Lock Fiscal Periods', 'Perform soft and hard period lock closes'),
    ('accounting:report:financial', 'accounting', 'report', 'financial', 'View Financial Statements', 'Generate P&L, Balance Sheet, and Trial Balance'),

    -- Collaboration & Support Desk Permissions
    ('chat:channel:create', 'chat', 'channel', 'create', 'Create Chat Channels', 'Open department, branch, or transaction chat rooms'),
    ('chat:broadcast:send', 'chat', 'broadcast', 'send', 'Send Announcements', 'Broadcast high-priority alerts to store staff'),
    ('tickets:ticket:view', 'tickets', 'ticket', 'view', 'View Support Tickets', 'Access internal and customer support escalations'),
    ('tickets:ticket:manage', 'tickets', 'ticket', 'manage', 'Manage Support Tickets', 'Assign, update priority, and resolve support tickets'),

    -- WhatsApp Cloud API Permissions
    ('whatsapp:message:send', 'whatsapp', 'message', 'send', 'Send WhatsApp Messages', 'Dispatch receipts, e-invoices, and chat messages'),
    ('whatsapp:template:manage', 'whatsapp', 'template', 'manage', 'Manage HSM Templates', 'Configure and verify WhatsApp notification templates'),

    -- Dynamic RBAC & System Settings Permissions
    ('rbac:role:manage', 'rbac', 'role', 'manage', 'Manage Roles & Permissions', 'Create dynamic roles and configure permission matrices'),
    ('rbac:user:manage', 'rbac', 'user', 'manage', 'Manage User Accounts', 'Invite, activate, lock, or reset user credentials'),
    ('settings:general:manage', 'settings', 'general', 'manage', 'Manage System Settings', 'Configure tenant-wide, branch, and register settings'),
    ('reports:analytics:view', 'reports', 'analytics', 'view', 'View Business Analytics', 'Access executive dashboards, sales KPIs, and audit trails')
ON CONFLICT (code) DO NOTHING;

