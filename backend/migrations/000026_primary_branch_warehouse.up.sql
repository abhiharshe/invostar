-- Each organization has one main branch and one main warehouse, which stay active.
ALTER TABLE branches ADD COLUMN IF NOT EXISTS is_primary BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE warehouses ADD COLUMN IF NOT EXISTS is_primary BOOLEAN NOT NULL DEFAULT FALSE;

-- Existing organizations: take the onboarding headquarters, else the oldest active row.
UPDATE branches SET is_primary = TRUE, is_active = TRUE, updated_at = NOW()
WHERE id IN (
    SELECT DISTINCT ON (organization_id) id
    FROM branches
    ORDER BY organization_id,
             COALESCE(address->>'is_headquarters' = 'true', FALSE) DESC,
             is_active DESC, created_at, id
);

UPDATE warehouses SET is_primary = TRUE, is_active = TRUE, updated_at = NOW()
WHERE id IN (
    SELECT DISTINCT ON (w.organization_id) w.id
    FROM warehouses w
    LEFT JOIN branches b ON b.id = w.branch_id AND b.organization_id = w.organization_id
    ORDER BY w.organization_id,
             COALESCE(w.address->>'is_default' = 'true', FALSE) DESC,
             w.is_active DESC,
             COALESCE(b.is_primary, FALSE) DESC,
             w.created_at, w.id
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_branches_primary ON branches (organization_id) WHERE is_primary;
CREATE UNIQUE INDEX IF NOT EXISTS uq_warehouses_primary ON warehouses (organization_id) WHERE is_primary;

ALTER TABLE branches ADD CONSTRAINT chk_branches_primary_active CHECK (NOT is_primary OR is_active);
ALTER TABLE warehouses ADD CONSTRAINT chk_warehouses_primary_active CHECK (NOT is_primary OR is_active);
