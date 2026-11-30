-- 000012_document_counters.up.sql
-- Per-organization, per-document-type counters used to number invoices, payments, credit notes,
-- quotations and journal entries. Replaces `SELECT COUNT(*) + 1`, which let two concurrent
-- transactions read the same count. Callers do INSERT ... ON CONFLICT DO UPDATE ... RETURNING
-- inside their transaction (accounting.NextDocumentSequenceTx): the row lock serializes
-- concurrent numbering and is released at commit/rollback, so numbers are unique per org+type.
-- Idempotent: safe to re-apply.

CREATE TABLE IF NOT EXISTS document_counters (
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    doc_type        VARCHAR(50) NOT NULL,
    last_value      BIGINT NOT NULL DEFAULT 0 CHECK (last_value >= 0),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (organization_id, doc_type)
);

-- Seed each counter at the current row count so the sequence continues where COUNT(*)+1 left off.
INSERT INTO document_counters (organization_id, doc_type, last_value)
SELECT organization_id, 'invoice', COUNT(*) FROM invoices GROUP BY organization_id
ON CONFLICT (organization_id, doc_type) DO NOTHING;

INSERT INTO document_counters (organization_id, doc_type, last_value)
SELECT organization_id, 'invoice_payment', COUNT(*) FROM invoice_payments GROUP BY organization_id
ON CONFLICT (organization_id, doc_type) DO NOTHING;

INSERT INTO document_counters (organization_id, doc_type, last_value)
SELECT organization_id, 'credit_note', COUNT(*) FROM credit_notes GROUP BY organization_id
ON CONFLICT (organization_id, doc_type) DO NOTHING;

INSERT INTO document_counters (organization_id, doc_type, last_value)
SELECT organization_id, 'quotation', COUNT(*) FROM quotations GROUP BY organization_id
ON CONFLICT (organization_id, doc_type) DO NOTHING;

INSERT INTO document_counters (organization_id, doc_type, last_value)
SELECT organization_id, 'journal_entry', COUNT(*) FROM journal_entries GROUP BY organization_id
ON CONFLICT (organization_id, doc_type) DO NOTHING;
