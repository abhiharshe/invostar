-- ==============================================================================
-- Seeder: 01_system_seed.sql (Tier 1: Master System Registry)
-- Description: Core immutable permissions registry required for platform boot.
-- MUST mirror rbac.Registry (backend/pkg/rbac/permissions.go);
-- TestRegistryMatchesSystemSeed fails if they drift. One row per line.
-- ==============================================================================

INSERT INTO permissions (code, domain, resource, action, name, description)
VALUES
    -- POS Billing Counter
    ('pos:cart:view', 'pos', 'cart', 'view', 'View POS Billing Counter', 'Access the high-speed cashier checkout terminal'),
    ('pos:cart:discount', 'pos', 'cart', 'discount', 'Apply Cart Discounts', 'Apply percentage or flat amount discounts to cart or items'),
    ('pos:cart:price_override', 'pos', 'cart', 'price_override', 'Override Selling Price', 'Authorize manual price changes during cashier checkout'),
    ('pos:cart:void', 'pos', 'cart', 'void', 'Void Items / Cancel Cart', 'Cancel active cashier carts or void specific line items'),
    ('pos:cart:park', 'pos', 'cart', 'park', 'Park and Recall Orders', 'Temporarily suspend and restore cashier cart sessions'),
    ('pos:session:open', 'pos', 'session', 'open', 'Open Cashier Session', 'Start register shift and submit opening cash float'),
    ('pos:session:close', 'pos', 'session', 'close', 'Close Cashier Session', 'Close register shift and generate Z-Report cash count'),
    ('pos:session:safe_drop', 'pos', 'session', 'safe_drop', 'Execute Cash Safe Drop', 'Record mid-shift cash drop to store vault'),
    ('pos:return:process', 'pos', 'return', 'process', 'Process Sales Returns', 'Refund customer purchases or process exchange items'),
    ('pos:order:view', 'pos', 'order', 'view', 'View POS Orders', 'Open completed POS orders and receipts'),
    ('pos:order:create', 'pos', 'order', 'create', 'Complete POS Checkout', 'Submit POS orders and sync offline order batches'),

    -- Catalog & Product Master
    ('catalog:product:view', 'catalog', 'product', 'view', 'View Product Catalog', 'Browse products, variants, SKUs, and retail pricing'),
    ('catalog:product:create', 'catalog', 'product', 'create', 'Create Products', 'Add new products, variants, barcodes, and UOM conversions'),
    ('catalog:product:edit', 'catalog', 'product', 'edit', 'Edit Products', 'Modify product details, categories, and barcodes'),
    ('catalog:product:delete', 'catalog', 'product', 'delete', 'Archive / Delete Products', 'Remove or disable products from catalog'),
    ('catalog:price:view_cost', 'catalog', 'price', 'view_cost', 'View Cost Prices', 'Access confidential vendor purchase costs and gross margins'),
    ('catalog:price:edit', 'catalog', 'price', 'edit', 'Edit Price Tiers', 'Update retail, wholesale, and minimum selling price tiers'),

    -- Promotions
    ('promotions:promotion:manage', 'promotions', 'promotion', 'manage', 'Manage Promotions and Coupons', 'Create, edit and delete promotions, discount rules and coupons'),

    -- Inventory Control
    ('inventory:stock:view', 'inventory', 'stock', 'view', 'View Stock Balances', 'Inspect warehouse stock levels on hand and reserved'),
    ('inventory:transfer:create', 'inventory', 'transfer', 'create', 'Create Stock Transfers', 'Initiate inter-warehouse inventory transit requests'),
    ('inventory:transfer:approve', 'inventory', 'transfer', 'approve', 'Approve Stock Transfers', 'Authorize and dispatch in-transit warehouse shipments'),
    ('inventory:transfer:receive', 'inventory', 'transfer', 'receive', 'Receive Stock Transfers', 'Confirm receipt and record destination inventory counts'),
    ('inventory:adjust:create', 'inventory', 'adjust', 'create', 'Create Stock Adjustments', 'Record shrinkage, damage, spoilage, or audit variances'),
    ('inventory:ledger:view', 'inventory', 'ledger', 'view', 'View Stock Ledger', 'Inspect the stock movement ledger and valuation history'),
    ('inventory:stocktake:manage', 'inventory', 'stocktake', 'manage', 'Manage Stocktakes', 'Run cycle counts and physical stocktakes and post count variances'),
    ('inventory:reorder:manage', 'inventory', 'reorder', 'manage', 'Manage Reorder Rules', 'Configure reorder points, minimum levels and replenishment rules'),

    -- B2B Sales & Invoicing
    ('invoicing:quote:view', 'invoicing', 'quote', 'view', 'View Quotations', 'Browse B2B quotations and estimates'),
    ('invoicing:quote:create', 'invoicing', 'quote', 'create', 'Create B2B Quotations', 'Author estimates and quotations for commercial clients'),
    ('invoicing:quote:update', 'invoicing', 'quote', 'update', 'Edit Quotations', 'Edit quotations and change their status'),
    ('invoicing:invoice:view', 'invoicing', 'invoice', 'view', 'View Invoices', 'Browse sales invoices, credit notes and invoice PDF data'),
    ('invoicing:invoice:create', 'invoicing', 'invoice', 'create', 'Create Invoices', 'Draft commercial sales invoices and proformas'),
    ('invoicing:invoice:approve', 'invoicing', 'invoice', 'approve', 'Finalize Invoices', 'Issue formal tax invoices and post to receivables'),
    ('invoicing:invoice:cancel', 'invoicing', 'invoice', 'cancel', 'Cancel Invoices', 'Cancel or void issued sales invoices'),
    ('invoicing:credit_note:create', 'invoicing', 'credit_note', 'create', 'Issue Credit Notes', 'Approve customer credit notes and price adjustments'),
    ('invoicing:payment:record', 'invoicing', 'payment', 'record', 'Record Payments', 'Log full or partial invoice customer settlements'),
    ('invoicing:proforma:manage', 'invoicing', 'proforma', 'manage', 'Manage Proforma Invoices', 'Create and finalize proforma invoices and record advance payments'),
    ('invoicing:delivery_challan:manage', 'invoicing', 'delivery_challan', 'manage', 'Manage Delivery Challans', 'Create and manage delivery challans against invoices'),

    -- CRM
    ('crm:customer:view', 'crm', 'customer', 'view', 'View Customers', 'Browse customer accounts and CRM metrics'),
    ('crm:customer:manage', 'crm', 'customer', 'manage', 'Manage Customers', 'Create, edit and delete customer accounts'),

    -- Procurement & Vendors
    ('procurement:vendor:view', 'procurement', 'vendor', 'view', 'View Vendors', 'Browse the vendor directory'),
    ('procurement:vendor:manage', 'procurement', 'vendor', 'manage', 'Manage Vendors', 'Create, edit and deactivate vendors'),
    ('procurement:po:view', 'procurement', 'po', 'view', 'View Purchase Orders', 'Browse vendor purchase orders'),
    ('procurement:po:create', 'procurement', 'po', 'create', 'Create Purchase Orders', 'Generate vendor purchase orders'),
    ('procurement:po:approve', 'procurement', 'po', 'approve', 'Approve Purchase Orders', 'Authorize purchase orders for vendor dispatch'),
    ('procurement:grn:view', 'procurement', 'grn', 'view', 'View GRNs', 'Browse goods received notes'),
    ('procurement:grn:create', 'procurement', 'grn', 'create', 'Process GRN Intake', 'Verify warehouse intake and allocate landed costs'),
    ('procurement:bill:view', 'procurement', 'bill', 'view', 'View Vendor Bills', 'Browse vendor bills, payments and debit notes'),
    ('procurement:bill:record', 'procurement', 'bill', 'record', 'Process Vendor Bills', 'Log accounts payable vendor bills and debit notes'),
    ('procurement:debit_note:create', 'procurement', 'debit_note', 'create', 'Issue Debit Notes', 'Issue vendor debit notes against bills'),

    -- Tax
    ('tax:rate:view', 'tax', 'rate', 'view', 'View Tax Setup', 'Browse tax categories, rates and groups'),
    ('tax:rate:manage', 'tax', 'rate', 'manage', 'Manage Tax Setup', 'Create and edit tax categories, rates and groups'),

    -- Double-Entry Accounting
    ('accounting:journal:view', 'accounting', 'journal', 'view', 'View General Ledger', 'Inspect automated and manual double-entry journal entries'),
    ('accounting:journal:post', 'accounting', 'journal', 'post', 'Post Manual Journals', 'Create manual adjusting or reversing journal entries'),
    ('accounting:period:lock', 'accounting', 'period', 'lock', 'Lock Fiscal Periods', 'Perform soft and hard period lock closes'),
    ('accounting:report:financial', 'accounting', 'report', 'financial', 'View Financial Statements', 'Generate P&L, Balance Sheet, and Trial Balance'),
    ('accounting:account:manage', 'accounting', 'account', 'manage', 'Manage Chart of Accounts', 'Create and edit ledger accounts'),
    ('accounting:asset:view', 'accounting', 'asset', 'view', 'View Fixed Assets', 'Browse the fixed asset register and depreciation'),
    ('accounting:asset:manage', 'accounting', 'asset', 'manage', 'Manage Fixed Assets', 'Post depreciation and dispose fixed assets'),
    ('accounting:fiscal_year:manage', 'accounting', 'fiscal_year', 'manage', 'Manage Fiscal Years', 'Create and close fiscal years'),

    -- Collaboration & Support Desk
    ('chat:channel:create', 'chat', 'channel', 'create', 'Create Chat Channels', 'Open department, branch, or transaction chat rooms'),
    ('chat:broadcast:send', 'chat', 'broadcast', 'send', 'Send Announcements', 'Broadcast high-priority alerts to store staff'),
    ('chat:message:view', 'chat', 'message', 'view', 'View Chat Messages', 'Read team chat channels and messages'),
    ('chat:message:send', 'chat', 'message', 'send', 'Send Chat Messages', 'Post messages to team chat channels'),
    ('tickets:ticket:view', 'tickets', 'ticket', 'view', 'View Support Tickets', 'Access internal and customer support escalations'),
    ('tickets:ticket:manage', 'tickets', 'ticket', 'manage', 'Manage Support Tickets', 'Assign, update priority, and resolve support tickets'),

    -- WhatsApp Cloud API
    ('whatsapp:message:send', 'whatsapp', 'message', 'send', 'Send WhatsApp Messages', 'Dispatch receipts, e-invoices, and chat messages'),
    ('whatsapp:template:manage', 'whatsapp', 'template', 'manage', 'Manage HSM Templates', 'Configure and verify WhatsApp notification templates'),

    -- RBAC, Settings & Audit
    ('rbac:role:manage', 'rbac', 'role', 'manage', 'Manage Roles & Permissions', 'Create dynamic roles and configure permission matrices'),
    ('rbac:user:manage', 'rbac', 'user', 'manage', 'Manage User Accounts', 'Invite, activate, lock, or reset user credentials'),
    ('settings:general:manage', 'settings', 'general', 'manage', 'Manage System Settings', 'Configure tenant-wide, branch, and register settings'),
    ('settings:uom:manage', 'settings', 'uom', 'manage', 'Manage Units of Measure', 'Create units of measure and conversion ratios'),
    ('settings:branch:manage', 'settings', 'branch', 'manage', 'Manage Branches', 'Create, edit and deactivate branches'),
    ('settings:warehouse:manage', 'settings', 'warehouse', 'manage', 'Manage Warehouses', 'Create, edit and deactivate warehouses'),
    ('settings:register:manage', 'settings', 'register', 'manage', 'Manage POS Registers', 'Create, edit and deactivate POS registers and printer profiles'),
    ('audit:log:view', 'audit', 'log', 'view', 'View Audit Logs', 'Inspect the security and configuration audit trail and POS override reports'),

    -- Reports
    ('reports:analytics:view', 'reports', 'analytics', 'view', 'View Business Analytics', 'Access executive dashboards, sales KPIs, and audit trails')
ON CONFLICT (code) DO NOTHING;
