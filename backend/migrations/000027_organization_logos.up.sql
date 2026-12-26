-- Logos shown in the app and on printed documents. Small raster images, so they live in the
-- database next to their tenant; no object store is needed to print a receipt.
CREATE TABLE IF NOT EXISTS organization_logos (
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    kind VARCHAR(20) NOT NULL CHECK (kind IN ('app', 'document', 'receipt')),
    content_type VARCHAR(50) NOT NULL,
    data BYTEA NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (organization_id, kind)
);
