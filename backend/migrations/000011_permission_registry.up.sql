-- 000011_permission_registry: complete permission registry and system-role grants.
-- Idempotent and safe on populated databases. Mirrors rbac.Registry / rbac.SystemRoles
-- (backend/pkg/rbac). Never removes grants and never touches non-system roles.
-- NOTE: JWTs already issued carry the old permission codes until the user logs in again or refreshes.

DO $mig$
DECLARE
    v_old UUID;
    v_new UUID;
    v_pair TEXT[];
BEGIN
    -- 1. Rename the two non-standard keys, keeping the row id so existing role_permissions survive.
    --    If the new key already exists, merge the links onto it and delete the old row.
    FOREACH v_pair SLICE 1 IN ARRAY ARRAY[
        ARRAY['promotions:manage', 'promotions:promotion:manage'],
        ARRAY['invoicing:credit_note', 'invoicing:credit_note:create']
    ] LOOP
        SELECT id INTO v_old FROM permissions WHERE code = v_pair[1];
        CONTINUE WHEN v_old IS NULL;
        SELECT id INTO v_new FROM permissions WHERE code = v_pair[2];
        IF v_new IS NULL THEN
            UPDATE permissions
               SET code = v_pair[2],
                   domain = split_part(v_pair[2], ':', 1),
                   resource = split_part(v_pair[2], ':', 2),
                   action = split_part(v_pair[2], ':', 3)
             WHERE id = v_old;
        ELSE
            INSERT INTO role_permissions (role_id, permission_id)
            SELECT role_id, v_new FROM role_permissions WHERE permission_id = v_old
            ON CONFLICT (role_id, permission_id) DO NOTHING;
            DELETE FROM permissions WHERE id = v_old;
        END IF;
    END LOOP;
END
$mig$;

-- 2. Insert every registry permission that is missing.
INSERT INTO permissions (code, domain, resource, action, name, description)
VALUES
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
    ('catalog:product:view', 'catalog', 'product', 'view', 'View Product Catalog', 'Browse products, variants, SKUs, and retail pricing'),
    ('catalog:product:create', 'catalog', 'product', 'create', 'Create Products', 'Add new products, variants, barcodes, and UOM conversions'),
    ('catalog:product:edit', 'catalog', 'product', 'edit', 'Edit Products', 'Modify product details, categories, and barcodes'),
    ('catalog:product:delete', 'catalog', 'product', 'delete', 'Archive / Delete Products', 'Remove or disable products from catalog'),
    ('catalog:price:view_cost', 'catalog', 'price', 'view_cost', 'View Cost Prices', 'Access confidential vendor purchase costs and gross margins'),
    ('catalog:price:edit', 'catalog', 'price', 'edit', 'Edit Price Tiers', 'Update retail, wholesale, and minimum selling price tiers'),
    ('promotions:promotion:manage', 'promotions', 'promotion', 'manage', 'Manage Promotions and Coupons', 'Create, edit and delete promotions, discount rules and coupons'),
    ('inventory:stock:view', 'inventory', 'stock', 'view', 'View Stock Balances', 'Inspect warehouse stock levels on hand and reserved'),
    ('inventory:transfer:create', 'inventory', 'transfer', 'create', 'Create Stock Transfers', 'Initiate inter-warehouse inventory transit requests'),
    ('inventory:transfer:approve', 'inventory', 'transfer', 'approve', 'Approve Stock Transfers', 'Authorize and dispatch in-transit warehouse shipments'),
    ('inventory:transfer:receive', 'inventory', 'transfer', 'receive', 'Receive Stock Transfers', 'Confirm receipt and record destination inventory counts'),
    ('inventory:adjust:create', 'inventory', 'adjust', 'create', 'Create Stock Adjustments', 'Record shrinkage, damage, spoilage, or audit variances'),
    ('inventory:ledger:view', 'inventory', 'ledger', 'view', 'View Stock Ledger', 'Inspect the stock movement ledger and valuation history'),
    ('inventory:stocktake:manage', 'inventory', 'stocktake', 'manage', 'Manage Stocktakes', 'Run cycle counts and physical stocktakes and post count variances'),
    ('inventory:reorder:manage', 'inventory', 'reorder', 'manage', 'Manage Reorder Rules', 'Configure reorder points, minimum levels and replenishment rules'),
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
    ('crm:customer:view', 'crm', 'customer', 'view', 'View Customers', 'Browse customer accounts and CRM metrics'),
    ('crm:customer:manage', 'crm', 'customer', 'manage', 'Manage Customers', 'Create, edit and delete customer accounts'),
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
    ('tax:rate:view', 'tax', 'rate', 'view', 'View Tax Setup', 'Browse tax categories, rates and groups'),
    ('tax:rate:manage', 'tax', 'rate', 'manage', 'Manage Tax Setup', 'Create and edit tax categories, rates and groups'),
    ('accounting:journal:view', 'accounting', 'journal', 'view', 'View General Ledger', 'Inspect automated and manual double-entry journal entries'),
    ('accounting:journal:post', 'accounting', 'journal', 'post', 'Post Manual Journals', 'Create manual adjusting or reversing journal entries'),
    ('accounting:period:lock', 'accounting', 'period', 'lock', 'Lock Fiscal Periods', 'Perform soft and hard period lock closes'),
    ('accounting:report:financial', 'accounting', 'report', 'financial', 'View Financial Statements', 'Generate P&L, Balance Sheet, and Trial Balance'),
    ('accounting:account:manage', 'accounting', 'account', 'manage', 'Manage Chart of Accounts', 'Create and edit ledger accounts'),
    ('accounting:asset:view', 'accounting', 'asset', 'view', 'View Fixed Assets', 'Browse the fixed asset register and depreciation'),
    ('accounting:asset:manage', 'accounting', 'asset', 'manage', 'Manage Fixed Assets', 'Post depreciation and dispose fixed assets'),
    ('accounting:fiscal_year:manage', 'accounting', 'fiscal_year', 'manage', 'Manage Fiscal Years', 'Create and close fiscal years'),
    ('chat:channel:create', 'chat', 'channel', 'create', 'Create Chat Channels', 'Open department, branch, or transaction chat rooms'),
    ('chat:broadcast:send', 'chat', 'broadcast', 'send', 'Send Announcements', 'Broadcast high-priority alerts to store staff'),
    ('chat:message:view', 'chat', 'message', 'view', 'View Chat Messages', 'Read team chat channels and messages'),
    ('chat:message:send', 'chat', 'message', 'send', 'Send Chat Messages', 'Post messages to team chat channels'),
    ('tickets:ticket:view', 'tickets', 'ticket', 'view', 'View Support Tickets', 'Access internal and customer support escalations'),
    ('tickets:ticket:manage', 'tickets', 'ticket', 'manage', 'Manage Support Tickets', 'Assign, update priority, and resolve support tickets'),
    ('whatsapp:message:send', 'whatsapp', 'message', 'send', 'Send WhatsApp Messages', 'Dispatch receipts, e-invoices, and chat messages'),
    ('whatsapp:template:manage', 'whatsapp', 'template', 'manage', 'Manage HSM Templates', 'Configure and verify WhatsApp notification templates'),
    ('rbac:role:manage', 'rbac', 'role', 'manage', 'Manage Roles & Permissions', 'Create dynamic roles and configure permission matrices'),
    ('rbac:user:manage', 'rbac', 'user', 'manage', 'Manage User Accounts', 'Invite, activate, lock, or reset user credentials'),
    ('settings:general:manage', 'settings', 'general', 'manage', 'Manage System Settings', 'Configure tenant-wide, branch, and register settings'),
    ('settings:uom:manage', 'settings', 'uom', 'manage', 'Manage Units of Measure', 'Create units of measure and conversion ratios'),
    ('settings:branch:manage', 'settings', 'branch', 'manage', 'Manage Branches', 'Create, edit and deactivate branches'),
    ('settings:warehouse:manage', 'settings', 'warehouse', 'manage', 'Manage Warehouses', 'Create, edit and deactivate warehouses'),
    ('settings:register:manage', 'settings', 'register', 'manage', 'Manage POS Registers', 'Create, edit and deactivate POS registers and printer profiles'),
    ('audit:log:view', 'audit', 'log', 'view', 'View Audit Logs', 'Inspect the security and configuration audit trail and POS override reports'),
    ('reports:analytics:view', 'reports', 'analytics', 'view', 'View Business Analytics', 'Access executive dashboards, sales KPIs, and audit trails')
ON CONFLICT (code) DO NOTHING;

-- 3. Organization Owner: every permission, in every organization.
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM roles r
CROSS JOIN permissions p
WHERE r.is_system = TRUE AND r.name = 'Organization Owner'
ON CONFLICT (role_id, permission_id) DO NOTHING;

-- 4. Other system roles: backfill the documented grants (additive only).
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM (VALUES
    ('Store Manager', 'pos:cart:view'),
    ('Store Manager', 'pos:cart:discount'),
    ('Store Manager', 'pos:cart:price_override'),
    ('Store Manager', 'pos:cart:void'),
    ('Store Manager', 'pos:cart:park'),
    ('Store Manager', 'pos:session:open'),
    ('Store Manager', 'pos:session:close'),
    ('Store Manager', 'pos:session:safe_drop'),
    ('Store Manager', 'pos:return:process'),
    ('Store Manager', 'pos:order:view'),
    ('Store Manager', 'pos:order:create'),
    ('Store Manager', 'catalog:product:view'),
    ('Store Manager', 'catalog:product:create'),
    ('Store Manager', 'catalog:product:edit'),
    ('Store Manager', 'catalog:price:view_cost'),
    ('Store Manager', 'catalog:price:edit'),
    ('Store Manager', 'promotions:promotion:manage'),
    ('Store Manager', 'inventory:stock:view'),
    ('Store Manager', 'inventory:transfer:create'),
    ('Store Manager', 'inventory:transfer:approve'),
    ('Store Manager', 'inventory:transfer:receive'),
    ('Store Manager', 'inventory:adjust:create'),
    ('Store Manager', 'inventory:ledger:view'),
    ('Store Manager', 'inventory:stocktake:manage'),
    ('Store Manager', 'inventory:reorder:manage'),
    ('Store Manager', 'invoicing:quote:view'),
    ('Store Manager', 'invoicing:quote:create'),
    ('Store Manager', 'invoicing:quote:update'),
    ('Store Manager', 'invoicing:invoice:view'),
    ('Store Manager', 'invoicing:invoice:create'),
    ('Store Manager', 'invoicing:invoice:approve'),
    ('Store Manager', 'invoicing:invoice:cancel'),
    ('Store Manager', 'invoicing:credit_note:create'),
    ('Store Manager', 'invoicing:payment:record'),
    ('Store Manager', 'invoicing:proforma:manage'),
    ('Store Manager', 'invoicing:delivery_challan:manage'),
    ('Store Manager', 'crm:customer:view'),
    ('Store Manager', 'crm:customer:manage'),
    ('Store Manager', 'procurement:vendor:view'),
    ('Store Manager', 'procurement:po:view'),
    ('Store Manager', 'procurement:po:create'),
    ('Store Manager', 'procurement:grn:view'),
    ('Store Manager', 'procurement:bill:view'),
    ('Store Manager', 'tax:rate:view'),
    ('Store Manager', 'reports:analytics:view'),
    ('Store Manager', 'audit:log:view'),
    ('Store Manager', 'chat:channel:create'),
    ('Store Manager', 'chat:broadcast:send'),
    ('Store Manager', 'chat:message:view'),
    ('Store Manager', 'chat:message:send'),
    ('Store Manager', 'tickets:ticket:view'),
    ('Store Manager', 'tickets:ticket:manage'),
    ('Store Manager', 'whatsapp:message:send'),
    ('Cashier', 'pos:cart:view'),
    ('Cashier', 'pos:cart:discount'),
    ('Cashier', 'pos:cart:price_override'),
    ('Cashier', 'pos:cart:void'),
    ('Cashier', 'pos:cart:park'),
    ('Cashier', 'pos:session:open'),
    ('Cashier', 'pos:session:close'),
    ('Cashier', 'pos:session:safe_drop'),
    ('Cashier', 'pos:return:process'),
    ('Cashier', 'pos:order:view'),
    ('Cashier', 'pos:order:create'),
    ('Cashier', 'catalog:product:view'),
    ('Cashier', 'inventory:stock:view'),
    ('Cashier', 'tax:rate:view'),
    ('Cashier', 'crm:customer:view'),
    ('Cashier', 'chat:message:view'),
    ('Cashier', 'chat:message:send'),
    ('Warehouse Supervisor', 'inventory:stock:view'),
    ('Warehouse Supervisor', 'inventory:transfer:create'),
    ('Warehouse Supervisor', 'inventory:transfer:approve'),
    ('Warehouse Supervisor', 'inventory:transfer:receive'),
    ('Warehouse Supervisor', 'inventory:adjust:create'),
    ('Warehouse Supervisor', 'inventory:ledger:view'),
    ('Warehouse Supervisor', 'inventory:stocktake:manage'),
    ('Warehouse Supervisor', 'inventory:reorder:manage'),
    ('Warehouse Supervisor', 'catalog:product:view'),
    ('Warehouse Supervisor', 'catalog:product:create'),
    ('Warehouse Supervisor', 'catalog:product:edit'),
    ('Warehouse Supervisor', 'procurement:vendor:view'),
    ('Warehouse Supervisor', 'procurement:po:view'),
    ('Warehouse Supervisor', 'procurement:po:create'),
    ('Warehouse Supervisor', 'procurement:grn:view'),
    ('Warehouse Supervisor', 'procurement:grn:create'),
    ('Warehouse Supervisor', 'chat:message:view'),
    ('Warehouse Supervisor', 'chat:message:send'),
    ('Warehouse Supervisor', 'tickets:ticket:view'),
    ('Staff Accountant', 'accounting:journal:view'),
    ('Staff Accountant', 'accounting:journal:post'),
    ('Staff Accountant', 'accounting:period:lock'),
    ('Staff Accountant', 'accounting:report:financial'),
    ('Staff Accountant', 'accounting:account:manage'),
    ('Staff Accountant', 'accounting:asset:view'),
    ('Staff Accountant', 'accounting:asset:manage'),
    ('Staff Accountant', 'accounting:fiscal_year:manage'),
    ('Staff Accountant', 'invoicing:quote:view'),
    ('Staff Accountant', 'invoicing:invoice:view'),
    ('Staff Accountant', 'invoicing:credit_note:create'),
    ('Staff Accountant', 'invoicing:payment:record'),
    ('Staff Accountant', 'procurement:vendor:view'),
    ('Staff Accountant', 'procurement:po:view'),
    ('Staff Accountant', 'procurement:grn:view'),
    ('Staff Accountant', 'procurement:bill:view'),
    ('Staff Accountant', 'procurement:bill:record'),
    ('Staff Accountant', 'procurement:debit_note:create'),
    ('Staff Accountant', 'tax:rate:view'),
    ('Staff Accountant', 'tax:rate:manage'),
    ('Staff Accountant', 'reports:analytics:view'),
    ('Staff Accountant', 'audit:log:view'),
    ('Staff Accountant', 'catalog:product:view'),
    ('Staff Accountant', 'catalog:price:view_cost'),
    ('Staff Accountant', 'inventory:stock:view'),
    ('Staff Accountant', 'inventory:ledger:view'),
    ('Staff Accountant', 'crm:customer:view'),
    ('Staff Accountant', 'chat:message:view'),
    ('Staff Accountant', 'chat:message:send')
) AS g(role_name, code)
JOIN roles r ON r.name = g.role_name AND r.is_system = TRUE
JOIN permissions p ON p.code = g.code
ON CONFLICT (role_id, permission_id) DO NOTHING;
