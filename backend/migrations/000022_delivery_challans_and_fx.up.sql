-- Delivery Challans
CREATE TABLE IF NOT EXISTS delivery_challans (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    branch_id UUID NOT NULL REFERENCES branches(id) ON DELETE RESTRICT,
    warehouse_id UUID NOT NULL REFERENCES warehouses(id) ON DELETE RESTRICT,
    challan_number VARCHAR(100) NOT NULL,
    customer_id UUID NOT NULL REFERENCES customers(id) ON DELETE RESTRICT,
    invoice_id UUID REFERENCES invoices(id) ON DELETE SET NULL,
    driver_name VARCHAR(150),
    vehicle_number VARCHAR(80),
    dispatch_date DATE NOT NULL DEFAULT CURRENT_DATE,
    delivered_at TIMESTAMPTZ,
    recipient_name VARCHAR(150),
    acknowledgement_notes TEXT,
    status VARCHAR(50) NOT NULL DEFAULT 'draft', -- 'draft', 'dispatched', 'delivered', 'cancelled'
    notes TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(organization_id, challan_number)
);

CREATE TABLE IF NOT EXISTS delivery_challan_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    challan_id UUID NOT NULL REFERENCES delivery_challans(id) ON DELETE CASCADE,
    variant_id UUID NOT NULL REFERENCES product_variants(id) ON DELETE RESTRICT,
    uom_id UUID NOT NULL REFERENCES uoms(id) ON DELETE RESTRICT,
    quantity NUMERIC(15, 4) NOT NULL,
    notes TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_delivery_challans_org_created ON delivery_challans (organization_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_delivery_challan_items_challan ON delivery_challan_items (challan_id);

-- Multi-Currency FX columns on B2B Sales & Procurement documents
ALTER TABLE quotations ADD COLUMN IF NOT EXISTS currency_code VARCHAR(3) NOT NULL DEFAULT 'USD';
ALTER TABLE quotations ADD COLUMN IF NOT EXISTS exchange_rate NUMERIC(15, 6) NOT NULL DEFAULT 1.000000;

ALTER TABLE invoices ADD COLUMN IF NOT EXISTS currency_code VARCHAR(3) NOT NULL DEFAULT 'USD';
ALTER TABLE invoices ADD COLUMN IF NOT EXISTS exchange_rate NUMERIC(15, 6) NOT NULL DEFAULT 1.000000;

ALTER TABLE purchase_orders ADD COLUMN IF NOT EXISTS currency_code VARCHAR(3) NOT NULL DEFAULT 'USD';
ALTER TABLE purchase_orders ADD COLUMN IF NOT EXISTS exchange_rate NUMERIC(15, 6) NOT NULL DEFAULT 1.000000;

ALTER TABLE vendor_bills ADD COLUMN IF NOT EXISTS currency_code VARCHAR(3) NOT NULL DEFAULT 'USD';
ALTER TABLE vendor_bills ADD COLUMN IF NOT EXISTS exchange_rate NUMERIC(15, 6) NOT NULL DEFAULT 1.000000;

ALTER TABLE invoice_payments ADD COLUMN IF NOT EXISTS settlement_exchange_rate NUMERIC(15, 6);
ALTER TABLE invoice_payments ADD COLUMN IF NOT EXISTS realized_fx_gain_loss NUMERIC(15, 2) NOT NULL DEFAULT 0.00;

ALTER TABLE vendor_bill_payments ADD COLUMN IF NOT EXISTS settlement_exchange_rate NUMERIC(15, 6);
ALTER TABLE vendor_bill_payments ADD COLUMN IF NOT EXISTS realized_fx_gain_loss NUMERIC(15, 2) NOT NULL DEFAULT 0.00;
