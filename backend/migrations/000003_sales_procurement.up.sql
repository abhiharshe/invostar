-- ==============================================================================
-- Migration: 000003_sales_procurement.up.sql
-- Description: Dynamic Multi-Tax Engine, Promotions & BXGY, Customers & Vendors,
--              B2C POS Checkouts & Returns, B2B Invoicing Cycle, and Procurement (PO, GRN, Bills)
-- ==============================================================================

-- ------------------------------------------------------------------------------
-- Domain 7: Dynamic Multi-Tax Engine
-- ------------------------------------------------------------------------------

-- 7.1 Tax Categories
CREATE TABLE IF NOT EXISTS tax_categories (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    name VARCHAR(100) NOT NULL,
    code VARCHAR(50) NOT NULL,
    description TEXT,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(organization_id, code)
);

-- 7.2 Individual Tax Rates (Supports Split GST, VAT, compound rates)
CREATE TABLE IF NOT EXISTS tax_rates (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    tax_category_id UUID NOT NULL REFERENCES tax_categories(id) ON DELETE CASCADE,
    name VARCHAR(100) NOT NULL,
    code VARCHAR(50) NOT NULL,
    rate NUMERIC(7, 4) NOT NULL,                         -- e.g. 9.0000 for 9%
    is_compound BOOLEAN NOT NULL DEFAULT FALSE,
    compound_priority INT NOT NULL DEFAULT 0,
    ledger_account_id UUID,                              -- Foreign key to accounts table linked in migration 000004
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(organization_id, code)
);

-- 7.3 Tax Groups
CREATE TABLE IF NOT EXISTS tax_groups (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    name VARCHAR(100) NOT NULL,
    code VARCHAR(50) NOT NULL,
    is_inclusive_default BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(organization_id, code)
);

CREATE TABLE IF NOT EXISTS tax_group_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tax_group_id UUID NOT NULL REFERENCES tax_groups(id) ON DELETE CASCADE,
    tax_rate_id UUID NOT NULL REFERENCES tax_rates(id) ON DELETE RESTRICT,
    sequence_order INT NOT NULL DEFAULT 1,
    UNIQUE(tax_group_id, tax_rate_id)
);

-- Add Tax Category Foreign Key on Products
ALTER TABLE products ADD CONSTRAINT fk_products_tax_category
    FOREIGN KEY (tax_category_id) REFERENCES tax_categories(id) ON DELETE SET NULL;

-- ------------------------------------------------------------------------------
-- Domain 8: Promotions, Coupons & Buy-X-Get-Y (BXGY) Engine
-- ------------------------------------------------------------------------------

CREATE TABLE IF NOT EXISTS promotions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    branch_id UUID REFERENCES branches(id) ON DELETE CASCADE,
    name VARCHAR(255) NOT NULL,
    promotion_type VARCHAR(50) NOT NULL,                 -- 'percentage_discount', 'flat_discount', 'bxgy', 'combo', 'tiered_volume'
    priority INT NOT NULL DEFAULT 10,
    is_exclusive BOOLEAN NOT NULL DEFAULT FALSE,
    start_at TIMESTAMPTZ NOT NULL,
    end_at TIMESTAMPTZ NOT NULL,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS promotion_rules (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    promotion_id UUID NOT NULL REFERENCES promotions(id) ON DELETE CASCADE,
    min_order_subtotal NUMERIC(15, 2) NOT NULL DEFAULT 0.00,
    discount_percentage NUMERIC(7, 4),
    discount_flat_amount NUMERIC(15, 2),
    max_discount_cap NUMERIC(15, 2),
    buy_quantity INT,
    get_quantity INT,
    get_discount_percentage NUMERIC(7, 4),
    buy_variant_id UUID REFERENCES product_variants(id),
    get_variant_id UUID REFERENCES product_variants(id),
    buy_category_id UUID REFERENCES categories(id),
    get_category_id UUID REFERENCES categories(id)
);

CREATE TABLE IF NOT EXISTS coupons (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    promotion_id UUID NOT NULL REFERENCES promotions(id) ON DELETE CASCADE,
    code VARCHAR(50) NOT NULL,
    max_total_uses INT,
    max_uses_per_customer INT NOT NULL DEFAULT 1,
    current_usage_count INT NOT NULL DEFAULT 0,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(organization_id, code)
);

-- ------------------------------------------------------------------------------
-- Domain 9: Customers & Vendors Master (CRM)
-- ------------------------------------------------------------------------------

CREATE TABLE IF NOT EXISTS customers (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    customer_type VARCHAR(50) NOT NULL DEFAULT 'individual', -- 'individual', 'business'
    name VARCHAR(255) NOT NULL,
    phone VARCHAR(50),
    email VARCHAR(255),
    tax_id VARCHAR(50),
    credit_limit NUMERIC(15, 2) NOT NULL DEFAULT 0.00,
    current_balance NUMERIC(15, 2) NOT NULL DEFAULT 0.00,
    payment_terms_days INT NOT NULL DEFAULT 0,
    billing_address JSONB,
    shipping_address JSONB,
    is_tax_exempt BOOLEAN NOT NULL DEFAULT FALSE,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS vendors (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    name VARCHAR(255) NOT NULL,
    contact_person VARCHAR(255),
    phone VARCHAR(50),
    email VARCHAR(255),
    tax_id VARCHAR(50),
    payment_terms_days INT NOT NULL DEFAULT 30,
    bank_details JSONB,
    address JSONB,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS coupon_redemptions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    coupon_id UUID NOT NULL REFERENCES coupons(id) ON DELETE CASCADE,
    order_id UUID NOT NULL,
    customer_id UUID REFERENCES customers(id),
    customer_phone VARCHAR(50),
    discount_amount NUMERIC(15, 2) NOT NULL,
    redeemed_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- ------------------------------------------------------------------------------
-- Domain 10: B2C High-Speed Retail POS Counter
-- ------------------------------------------------------------------------------

CREATE TABLE IF NOT EXISTS pos_sessions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    register_id UUID NOT NULL REFERENCES registers(id) ON DELETE RESTRICT,
    cashier_user_id UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    opened_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    closed_at TIMESTAMPTZ,
    opening_float NUMERIC(15, 2) NOT NULL DEFAULT 0.00,
    closing_cash_counted NUMERIC(15, 2),
    closing_cash_expected NUMERIC(15, 2),
    variance NUMERIC(15, 2),
    status VARCHAR(50) NOT NULL DEFAULT 'open',          -- 'open', 'closed'
    notes TEXT
);

CREATE TABLE IF NOT EXISTS pos_orders (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    branch_id UUID NOT NULL REFERENCES branches(id) ON DELETE RESTRICT,
    warehouse_id UUID NOT NULL REFERENCES warehouses(id) ON DELETE RESTRICT,
    session_id UUID NOT NULL REFERENCES pos_sessions(id) ON DELETE RESTRICT,
    order_number VARCHAR(100) NOT NULL,
    customer_id UUID REFERENCES customers(id),           -- NULL = Walk-in Guest Customer
    subtotal_amount NUMERIC(15, 2) NOT NULL DEFAULT 0.00,
    discount_amount NUMERIC(15, 2) NOT NULL DEFAULT 0.00,
    tax_amount NUMERIC(15, 2) NOT NULL DEFAULT 0.00,
    total_amount NUMERIC(15, 2) NOT NULL DEFAULT 0.00,
    paid_amount NUMERIC(15, 2) NOT NULL DEFAULT 0.00,
    change_amount NUMERIC(15, 2) NOT NULL DEFAULT 0.00,
    status VARCHAR(50) NOT NULL DEFAULT 'completed',     -- 'completed', 'voided', 'refunded'
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(organization_id, order_number)
);

CREATE TABLE IF NOT EXISTS pos_order_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    pos_order_id UUID NOT NULL REFERENCES pos_orders(id) ON DELETE CASCADE,
    variant_id UUID NOT NULL REFERENCES product_variants(id) ON DELETE RESTRICT,
    uom_id UUID NOT NULL REFERENCES uoms(id) ON DELETE RESTRICT,
    uom_conversion_factor NUMERIC(15, 6) NOT NULL DEFAULT 1.0,
    quantity NUMERIC(15, 4) NOT NULL,
    base_quantity NUMERIC(15, 4) NOT NULL,
    unit_price NUMERIC(15, 4) NOT NULL,
    line_discount NUMERIC(15, 2) NOT NULL DEFAULT 0.00,
    tax_amount NUMERIC(15, 2) NOT NULL DEFAULT 0.00,
    line_total NUMERIC(15, 2) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS pos_order_payments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    pos_order_id UUID NOT NULL REFERENCES pos_orders(id) ON DELETE CASCADE,
    payment_method VARCHAR(50) NOT NULL,                 -- 'cash', 'card', 'qr_upi', 'store_credit'
    amount NUMERIC(15, 2) NOT NULL,
    tendered_amount NUMERIC(15, 2) NOT NULL,
    reference_code VARCHAR(100),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS pos_returns (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    branch_id UUID NOT NULL REFERENCES branches(id) ON DELETE RESTRICT,
    warehouse_id UUID NOT NULL REFERENCES warehouses(id) ON DELETE RESTRICT,
    session_id UUID NOT NULL REFERENCES pos_sessions(id) ON DELETE RESTRICT,
    return_number VARCHAR(100) NOT NULL,
    original_pos_order_id UUID REFERENCES pos_orders(id) ON DELETE SET NULL,
    customer_id UUID REFERENCES customers(id),
    total_refund_amount NUMERIC(15, 2) NOT NULL,
    refund_method VARCHAR(50) NOT NULL,
    exchange_order_id UUID REFERENCES pos_orders(id),
    reason VARCHAR(100) NOT NULL,
    manager_auth_user_id UUID REFERENCES users(id),
    journal_entry_id UUID,                              -- Linked in migration 000004
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(organization_id, return_number)
);

CREATE TABLE IF NOT EXISTS pos_return_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    pos_return_id UUID NOT NULL REFERENCES pos_returns(id) ON DELETE CASCADE,
    original_order_item_id UUID REFERENCES pos_order_items(id) ON DELETE SET NULL,
    variant_id UUID NOT NULL REFERENCES product_variants(id) ON DELETE RESTRICT,
    uom_id UUID NOT NULL REFERENCES uoms(id) ON DELETE RESTRICT,
    uom_conversion_factor NUMERIC(15, 6) NOT NULL DEFAULT 1.0,
    quantity_returned NUMERIC(15, 4) NOT NULL,
    base_quantity_returned NUMERIC(15, 4) NOT NULL,
    refund_unit_price NUMERIC(15, 4) NOT NULL,
    refund_tax_amount NUMERIC(15, 2) NOT NULL DEFAULT 0.00,
    refund_line_total NUMERIC(15, 2) NOT NULL,
    inventory_action VARCHAR(50) NOT NULL DEFAULT 'restock', -- 'restock', 'quarantine_damaged', 'write_off'
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- ------------------------------------------------------------------------------
-- Domain 11: B2B Commercial Sales, Invoicing & Delivery
-- ------------------------------------------------------------------------------

-- 11.1 Quotations / Estimates
CREATE TABLE IF NOT EXISTS quotations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    branch_id UUID NOT NULL REFERENCES branches(id) ON DELETE RESTRICT,
    quotation_number VARCHAR(100) NOT NULL,
    customer_id UUID NOT NULL REFERENCES customers(id) ON DELETE RESTRICT,
    valid_until DATE NOT NULL,
    subtotal_amount NUMERIC(15, 2) NOT NULL DEFAULT 0.00,
    discount_amount NUMERIC(15, 2) NOT NULL DEFAULT 0.00,
    tax_amount NUMERIC(15, 2) NOT NULL DEFAULT 0.00,
    total_amount NUMERIC(15, 2) NOT NULL DEFAULT 0.00,
    status VARCHAR(50) NOT NULL DEFAULT 'draft',         -- 'draft', 'sent', 'accepted', 'rejected', 'converted'
    notes TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(organization_id, quotation_number)
);

CREATE TABLE IF NOT EXISTS quotation_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    quotation_id UUID NOT NULL REFERENCES quotations(id) ON DELETE CASCADE,
    variant_id UUID NOT NULL REFERENCES product_variants(id) ON DELETE RESTRICT,
    uom_id UUID NOT NULL REFERENCES uoms(id) ON DELETE RESTRICT,
    uom_conversion_factor NUMERIC(15, 6) NOT NULL DEFAULT 1.0,
    quantity NUMERIC(15, 4) NOT NULL,
    unit_price NUMERIC(15, 4) NOT NULL,
    discount_amount NUMERIC(15, 2) NOT NULL DEFAULT 0.00,
    tax_amount NUMERIC(15, 2) NOT NULL DEFAULT 0.00,
    line_total NUMERIC(15, 2) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 11.2 Proforma Invoices
CREATE TABLE IF NOT EXISTS proforma_invoices (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    branch_id UUID NOT NULL REFERENCES branches(id) ON DELETE RESTRICT,
    proforma_number VARCHAR(100) NOT NULL,
    quotation_id UUID REFERENCES quotations(id),
    customer_id UUID NOT NULL REFERENCES customers(id) ON DELETE RESTRICT,
    subtotal_amount NUMERIC(15, 2) NOT NULL DEFAULT 0.00,
    tax_amount NUMERIC(15, 2) NOT NULL DEFAULT 0.00,
    total_amount NUMERIC(15, 2) NOT NULL DEFAULT 0.00,
    advance_paid_amount NUMERIC(15, 2) NOT NULL DEFAULT 0.00,
    status VARCHAR(50) NOT NULL DEFAULT 'issued',         -- 'issued', 'partially_paid', 'fully_paid', 'finalized'
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(organization_id, proforma_number)
);

-- 11.3 Commercial Tax Invoices
CREATE TABLE IF NOT EXISTS invoices (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    branch_id UUID NOT NULL REFERENCES branches(id) ON DELETE RESTRICT,
    warehouse_id UUID NOT NULL REFERENCES warehouses(id) ON DELETE RESTRICT,
    proforma_id UUID REFERENCES proforma_invoices(id),
    invoice_number VARCHAR(100) NOT NULL,
    customer_id UUID NOT NULL REFERENCES customers(id) ON DELETE RESTRICT,
    payment_terms_days INT NOT NULL DEFAULT 30,
    due_date DATE NOT NULL,
    subtotal_amount NUMERIC(15, 2) NOT NULL DEFAULT 0.00,
    discount_amount NUMERIC(15, 2) NOT NULL DEFAULT 0.00,
    tax_amount NUMERIC(15, 2) NOT NULL DEFAULT 0.00,
    total_amount NUMERIC(15, 2) NOT NULL DEFAULT 0.00,
    paid_amount NUMERIC(15, 2) NOT NULL DEFAULT 0.00,
    balance_due NUMERIC(15, 2) NOT NULL DEFAULT 0.00,
    status VARCHAR(50) NOT NULL DEFAULT 'issued',         -- 'issued', 'paid', 'partially_paid', 'overdue', 'cancelled'
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(organization_id, invoice_number)
);

CREATE TABLE IF NOT EXISTS invoice_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    invoice_id UUID NOT NULL REFERENCES invoices(id) ON DELETE CASCADE,
    variant_id UUID NOT NULL REFERENCES product_variants(id) ON DELETE RESTRICT,
    uom_id UUID NOT NULL REFERENCES uoms(id) ON DELETE RESTRICT,
    uom_conversion_factor NUMERIC(15, 6) NOT NULL DEFAULT 1.0,
    quantity NUMERIC(15, 4) NOT NULL,
    base_quantity NUMERIC(15, 4) NOT NULL,
    unit_price NUMERIC(15, 4) NOT NULL,
    discount_amount NUMERIC(15, 2) NOT NULL DEFAULT 0.00,
    tax_amount NUMERIC(15, 2) NOT NULL DEFAULT 0.00,
    line_total NUMERIC(15, 2) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 11.4 B2B Invoice Payments
CREATE TABLE IF NOT EXISTS invoice_payments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    invoice_id UUID NOT NULL REFERENCES invoices(id) ON DELETE CASCADE,
    payment_number VARCHAR(100) NOT NULL,
    payment_date DATE NOT NULL DEFAULT CURRENT_DATE,
    amount NUMERIC(15, 2) NOT NULL,
    payment_method VARCHAR(50) NOT NULL,
    reference_code VARCHAR(100),
    bank_account_id UUID,                                -- General ledger bank account linked in 000004
    notes TEXT,
    received_by_user_id UUID REFERENCES users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(organization_id, payment_number)
);

-- 11.5 Credit Notes
CREATE TABLE IF NOT EXISTS credit_notes (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    invoice_id UUID NOT NULL REFERENCES invoices(id) ON DELETE RESTRICT,
    customer_id UUID NOT NULL REFERENCES customers(id) ON DELETE RESTRICT,
    credit_note_number VARCHAR(100) NOT NULL,
    total_amount NUMERIC(15, 2) NOT NULL,
    allocated_to_invoice NUMERIC(15, 2) NOT NULL DEFAULT 0.00,
    refunded_amount NUMERIC(15, 2) NOT NULL DEFAULT 0.00,
    status VARCHAR(50) NOT NULL DEFAULT 'issued',         -- 'issued', 'allocated', 'refunded'
    reason TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(organization_id, credit_note_number)
);

CREATE TABLE IF NOT EXISTS credit_note_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    credit_note_id UUID NOT NULL REFERENCES credit_notes(id) ON DELETE CASCADE,
    invoice_item_id UUID REFERENCES invoice_items(id),
    variant_id UUID NOT NULL REFERENCES product_variants(id) ON DELETE RESTRICT,
    quantity NUMERIC(15, 4) NOT NULL,
    unit_price NUMERIC(15, 4) NOT NULL,
    tax_amount NUMERIC(15, 2) NOT NULL DEFAULT 0.00,
    line_total NUMERIC(15, 2) NOT NULL,
    inventory_action VARCHAR(50) NOT NULL DEFAULT 'restock',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- ------------------------------------------------------------------------------
-- Domain 12: Procurement, GRN, Landed Costs & Vendor Bills
-- ------------------------------------------------------------------------------

-- 12.1 Purchase Orders
CREATE TABLE IF NOT EXISTS purchase_orders (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    vendor_id UUID NOT NULL REFERENCES vendors(id) ON DELETE RESTRICT,
    warehouse_id UUID NOT NULL REFERENCES warehouses(id) ON DELETE RESTRICT,
    po_number VARCHAR(100) NOT NULL,
    expected_delivery_date DATE,
    subtotal_amount NUMERIC(15, 2) NOT NULL DEFAULT 0.00,
    tax_amount NUMERIC(15, 2) NOT NULL DEFAULT 0.00,
    total_amount NUMERIC(15, 2) NOT NULL DEFAULT 0.00,
    status VARCHAR(50) NOT NULL DEFAULT 'draft',         -- 'draft', 'approved', 'partially_received', 'received', 'cancelled'
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(organization_id, po_number)
);

CREATE TABLE IF NOT EXISTS purchase_order_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    purchase_order_id UUID NOT NULL REFERENCES purchase_orders(id) ON DELETE CASCADE,
    variant_id UUID NOT NULL REFERENCES product_variants(id) ON DELETE RESTRICT,
    uom_id UUID NOT NULL REFERENCES uoms(id) ON DELETE RESTRICT,
    uom_conversion_factor NUMERIC(15, 6) NOT NULL DEFAULT 1.0,
    quantity_ordered NUMERIC(15, 4) NOT NULL,
    quantity_received NUMERIC(15, 4) NOT NULL DEFAULT 0.0000,
    unit_cost NUMERIC(15, 4) NOT NULL,
    line_total NUMERIC(15, 2) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 12.2 Goods Received Notes (GRN)
CREATE TABLE IF NOT EXISTS goods_received_notes (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    purchase_order_id UUID NOT NULL REFERENCES purchase_orders(id) ON DELETE RESTRICT,
    warehouse_id UUID NOT NULL REFERENCES warehouses(id) ON DELETE RESTRICT,
    grn_number VARCHAR(100) NOT NULL,
    received_by_user_id UUID NOT NULL REFERENCES users(id),
    landed_cost_freight NUMERIC(15, 2) NOT NULL DEFAULT 0.00,
    landed_cost_customs NUMERIC(15, 2) NOT NULL DEFAULT 0.00,
    status VARCHAR(50) NOT NULL DEFAULT 'verified',
    received_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(organization_id, grn_number)
);

CREATE TABLE IF NOT EXISTS grn_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    grn_id UUID NOT NULL REFERENCES goods_received_notes(id) ON DELETE CASCADE,
    variant_id UUID NOT NULL REFERENCES product_variants(id) ON DELETE RESTRICT,
    uom_id UUID NOT NULL REFERENCES uoms(id) ON DELETE RESTRICT,
    uom_conversion_factor NUMERIC(15, 6) NOT NULL DEFAULT 1.0,
    quantity_received NUMERIC(15, 4) NOT NULL,
    base_quantity_received NUMERIC(15, 4) NOT NULL,
    batch_number VARCHAR(100),
    expiry_date DATE,
    unit_cost_final NUMERIC(15, 4) NOT NULL,             -- Includes landed cost allocation
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 12.3 Vendor Bills
CREATE TABLE IF NOT EXISTS vendor_bills (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    vendor_id UUID NOT NULL REFERENCES vendors(id) ON DELETE RESTRICT,
    purchase_order_id UUID REFERENCES purchase_orders(id),
    bill_number VARCHAR(100) NOT NULL,
    due_date DATE NOT NULL,
    total_amount NUMERIC(15, 2) NOT NULL,
    paid_amount NUMERIC(15, 2) NOT NULL DEFAULT 0.00,
    status VARCHAR(50) NOT NULL DEFAULT 'unpaid',        -- 'unpaid', 'partially_paid', 'paid'
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(organization_id, bill_number)
);

-- 12.4 Vendor Bill Payments
CREATE TABLE IF NOT EXISTS vendor_bill_payments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    vendor_bill_id UUID NOT NULL REFERENCES vendor_bills(id) ON DELETE CASCADE,
    payment_number VARCHAR(100) NOT NULL,
    payment_date DATE NOT NULL DEFAULT CURRENT_DATE,
    amount NUMERIC(15, 2) NOT NULL,
    payment_method VARCHAR(50) NOT NULL,
    reference_code VARCHAR(100),
    bank_account_id UUID,                                -- General ledger bank account linked in 000004
    notes TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(organization_id, payment_number)
);

-- 12.5 Debit Notes
CREATE TABLE IF NOT EXISTS debit_notes (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    vendor_bill_id UUID NOT NULL REFERENCES vendor_bills(id) ON DELETE RESTRICT,
    vendor_id UUID NOT NULL REFERENCES vendors(id) ON DELETE RESTRICT,
    debit_note_number VARCHAR(100) NOT NULL,
    total_amount NUMERIC(15, 2) NOT NULL,
    reason TEXT,
    status VARCHAR(50) NOT NULL DEFAULT 'issued',         -- 'issued', 'applied_to_bill', 'refunded'
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(organization_id, debit_note_number)
);

CREATE TABLE IF NOT EXISTS debit_note_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    debit_note_id UUID NOT NULL REFERENCES debit_notes(id) ON DELETE CASCADE,
    variant_id UUID NOT NULL REFERENCES product_variants(id) ON DELETE RESTRICT,
    quantity NUMERIC(15, 4) NOT NULL,
    unit_cost NUMERIC(15, 4) NOT NULL,
    tax_amount NUMERIC(15, 2) NOT NULL DEFAULT 0.00,
    line_total NUMERIC(15, 2) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- ------------------------------------------------------------------------------
-- Performance Indexes for Domains 7, 8, 9, 10, 11, 12
-- ------------------------------------------------------------------------------

CREATE INDEX IF NOT EXISTS idx_tax_rates_category ON tax_rates (tax_category_id);
CREATE INDEX IF NOT EXISTS idx_promotions_active ON promotions (organization_id, is_active, start_at, end_at);
CREATE INDEX IF NOT EXISTS idx_coupons_lookup ON coupons (organization_id, code, is_active);

CREATE INDEX IF NOT EXISTS idx_customers_org ON customers (organization_id, name);
CREATE INDEX IF NOT EXISTS idx_vendors_org ON vendors (organization_id, name);

CREATE INDEX IF NOT EXISTS idx_pos_orders_session ON pos_orders (session_id);
CREATE INDEX IF NOT EXISTS idx_pos_orders_created ON pos_orders (organization_id, branch_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_pos_order_items_order ON pos_order_items (pos_order_id);
CREATE INDEX IF NOT EXISTS idx_pos_returns_order ON pos_returns (original_pos_order_id);
CREATE INDEX IF NOT EXISTS idx_pos_returns_created ON pos_returns (organization_id, branch_id, created_at DESC);

CREATE INDEX IF NOT EXISTS idx_invoices_customer ON invoices (customer_id, status);
CREATE INDEX IF NOT EXISTS idx_invoices_due_date ON invoices (organization_id, due_date) WHERE status = 'issued';
CREATE INDEX IF NOT EXISTS idx_invoice_payments_invoice ON invoice_payments (invoice_id, payment_date DESC);
CREATE INDEX IF NOT EXISTS idx_credit_notes_invoice ON credit_notes (invoice_id);

CREATE INDEX IF NOT EXISTS idx_purchase_orders_vendor ON purchase_orders (vendor_id, status);
CREATE INDEX IF NOT EXISTS idx_grn_po ON goods_received_notes (purchase_order_id);
CREATE INDEX IF NOT EXISTS idx_vendor_bills_vendor ON vendor_bills (vendor_id, status);
CREATE INDEX IF NOT EXISTS idx_vendor_bill_payments_bill ON vendor_bill_payments (vendor_bill_id, payment_date DESC);
CREATE INDEX IF NOT EXISTS idx_debit_notes_bill ON debit_notes (vendor_bill_id);

