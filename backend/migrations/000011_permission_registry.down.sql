-- 000011_permission_registry (down): restore the legacy credit-note key and remove permissions
-- introduced by this migration. Grants backfilled onto pre-existing keys are not reverted
-- (they cannot be told apart from grants an administrator made by hand).

UPDATE permissions
   SET code = 'invoicing:credit_note', domain = 'invoicing', resource = 'credit_note', action = 'create'
 WHERE code = 'invoicing:credit_note:create'
   AND NOT EXISTS (SELECT 1 FROM permissions WHERE code = 'invoicing:credit_note');

-- Permissions that did not exist before migration 000011 (cascades to role_permissions).
DELETE FROM permissions WHERE code IN (
    'pos:order:view',
    'pos:order:create',
    'promotions:promotion:manage',
    'inventory:ledger:view',
    'inventory:stocktake:manage',
    'inventory:reorder:manage',
    'invoicing:quote:view',
    'invoicing:quote:update',
    'invoicing:invoice:view',
    'invoicing:invoice:cancel',
    'invoicing:proforma:manage',
    'invoicing:delivery_challan:manage',
    'crm:customer:view',
    'crm:customer:manage',
    'procurement:vendor:view',
    'procurement:vendor:manage',
    'procurement:po:view',
    'procurement:grn:view',
    'procurement:bill:view',
    'procurement:debit_note:create',
    'tax:rate:view',
    'tax:rate:manage',
    'accounting:account:manage',
    'accounting:asset:view',
    'accounting:asset:manage',
    'accounting:fiscal_year:manage',
    'chat:message:view',
    'chat:message:send',
    'settings:uom:manage',
    'settings:branch:manage',
    'settings:warehouse:manage',
    'settings:register:manage',
    'audit:log:view'
);
