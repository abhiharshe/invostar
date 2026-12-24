-- One commercial invoice per quotation, whichever route creates it.
ALTER TABLE invoices ADD COLUMN IF NOT EXISTS quotation_id UUID REFERENCES quotations(id) ON DELETE SET NULL;

UPDATE invoices SET quotation_id = linked.quotation_id
FROM (
    SELECT DISTINCT ON (src.quotation_id) src.invoice_id, src.quotation_id
    FROM (
        SELECT i.id AS invoice_id, p.quotation_id, i.created_at
        FROM invoices i
        JOIN proforma_invoices p ON p.id = i.proforma_id AND p.organization_id = i.organization_id
        WHERE p.quotation_id IS NOT NULL
        UNION ALL
        SELECT i.id, q.id, i.created_at
        FROM invoices i
        JOIN quotations q ON q.organization_id = i.organization_id
         AND i.notes = 'Converted from Quotation ' || q.quotation_number
    ) src
    ORDER BY src.quotation_id, src.created_at
) linked
WHERE invoices.id = linked.invoice_id;

CREATE UNIQUE INDEX IF NOT EXISTS uq_invoices_quotation
    ON invoices (organization_id, quotation_id) WHERE quotation_id IS NOT NULL;

-- Which lots each document took from, so voids, returns and transfer receipts can put them back.
-- quantity is positive when taken out of a lot and negative when returned.
CREATE TABLE IF NOT EXISTS stock_batch_movements (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    source_id UUID NOT NULL,
    variant_id UUID NOT NULL REFERENCES product_variants(id) ON DELETE CASCADE,
    batch_number VARCHAR(100) NOT NULL,
    expiry_date DATE,
    unit_cost NUMERIC(15, 4) NOT NULL DEFAULT 0,
    quantity NUMERIC(15, 4) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_stock_batch_movements_source
    ON stock_batch_movements (organization_id, source_id, variant_id);
CREATE INDEX IF NOT EXISTS idx_stock_batch_movements_variant
    ON stock_batch_movements (variant_id);
