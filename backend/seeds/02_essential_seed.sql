-- ==============================================================================
-- Seeder: 02_essential_seed.sql (Tier 2: Essential Organization Onboarding)
-- Description: Baseline Organization, Branch, Warehouse, Register, Standard UOMs,
--              Chart of Accounts, Roles, and Master SuperAdmin User
-- ==============================================================================

DO $$
DECLARE
    v_org_id UUID;
    v_branch_id UUID;
    v_wh_id UUID;
    v_reg_id UUID;
    v_admin_user_id UUID;
    v_owner_role_id UUID;
    v_mgr_role_id UUID;
    v_cashier_role_id UUID;
    v_wh_role_id UUID;
    v_acct_role_id UUID;
    v_cat_count_id UUID;
    v_cat_weight_id UUID;
    v_cat_volume_id UUID;
    v_tax_cat_id UUID;
    v_perm RECORD;
BEGIN
    -- 1. Create Baseline Organization
    INSERT INTO organizations (name, code, currency_code, fiscal_year_start_month, settings)
    VALUES ('Invostar Commercial Group', 'INVO-MAIN', 'USD', 1, '{"company_type": "retail_wholesale"}'::jsonb)
    ON CONFLICT (code) DO UPDATE SET name = EXCLUDED.name
    RETURNING id INTO v_org_id;

    -- 2. Create Base Currencies
    INSERT INTO currencies (organization_id, code, name, symbol, decimal_places, is_base_currency)
    VALUES 
        (v_org_id, 'USD', 'US Dollar', '$', 2, TRUE),
        (v_org_id, 'EUR', 'Euro', '€', 2, FALSE),
        (v_org_id, 'GBP', 'British Pound', '£', 2, FALSE)
    ON CONFLICT (organization_id, code) DO NOTHING;

    -- 3. Create Primary Branch
    INSERT INTO branches (organization_id, name, code, phone, email, address)
    VALUES (v_org_id, 'Downtown Flagship Store', 'BR-DT01', '+1-555-0199', 'store01@invostar.local', 
            '{"street": "100 Market St", "city": "Metropolis", "country": "USA"}'::jsonb)
    ON CONFLICT (organization_id, code) DO UPDATE SET name = EXCLUDED.name
    RETURNING id INTO v_branch_id;

    -- 4. Create Main Central Warehouse
    INSERT INTO warehouses (organization_id, branch_id, name, code, address)
    VALUES (v_org_id, v_branch_id, 'Main Central Warehouse', 'WH-MAIN01', 
            '{"street": "500 Logistics Blvd", "city": "Metropolis", "country": "USA"}'::jsonb)
    ON CONFLICT (organization_id, code) DO UPDATE SET name = EXCLUDED.name
    RETURNING id INTO v_wh_id;

    -- 5. Create First POS Register
    INSERT INTO registers (organization_id, branch_id, warehouse_id, name, code, default_printer_config)
    VALUES (v_org_id, v_branch_id, v_wh_id, 'Terminal 01 (Main Counter)', 'REG-01', 
            '{"type": "escpos_thermal", "width_mm": 80, "auto_cut": true}'::jsonb)
    ON CONFLICT (branch_id, code) DO UPDATE SET name = EXCLUDED.name
    RETURNING id INTO v_reg_id;

    -- 6. Standard UOM Categories & Units
    INSERT INTO uom_categories (organization_id, name, is_discrete, decimal_precision)
    VALUES (v_org_id, 'Count / Quantity', TRUE, 0)
    ON CONFLICT (organization_id, name) DO UPDATE SET is_discrete = EXCLUDED.is_discrete
    RETURNING id INTO v_cat_count_id;

    INSERT INTO uom_categories (organization_id, name, is_discrete, decimal_precision)
    VALUES (v_org_id, 'Weight', FALSE, 3)
    ON CONFLICT (organization_id, name) DO UPDATE SET is_discrete = EXCLUDED.is_discrete
    RETURNING id INTO v_cat_weight_id;

    INSERT INTO uom_categories (organization_id, name, is_discrete, decimal_precision)
    VALUES (v_org_id, 'Volume', FALSE, 2)
    ON CONFLICT (organization_id, name) DO UPDATE SET is_discrete = EXCLUDED.is_discrete
    RETURNING id INTO v_cat_volume_id;

    -- Standard Units
    INSERT INTO uoms (organization_id, category_id, name, code, is_base_for_category)
    VALUES 
        (v_org_id, v_cat_count_id, 'Piece', 'PCS', TRUE),
        (v_org_id, v_cat_count_id, 'Box', 'BOX', FALSE),
        (v_org_id, v_cat_count_id, 'Carton', 'CTN', FALSE),
        (v_org_id, v_cat_weight_id, 'Kilogram', 'KG', TRUE),
        (v_org_id, v_cat_weight_id, 'Gram', 'G', FALSE),
        (v_org_id, v_cat_volume_id, 'Liter', 'L', TRUE),
        (v_org_id, v_cat_volume_id, 'Milliliter', 'ML', FALSE)
    ON CONFLICT (organization_id, code) DO NOTHING;

    -- 7. Standard Tax Category & Rate
    INSERT INTO tax_categories (organization_id, name, code, description)
    VALUES (v_org_id, 'Standard VAT 15%', 'VAT15', 'Standard 15% Value Added Tax')
    ON CONFLICT (organization_id, code) DO UPDATE SET name = EXCLUDED.name
    RETURNING id INTO v_tax_cat_id;

    INSERT INTO tax_rates (organization_id, tax_category_id, name, code, rate, is_compound)
    VALUES (v_org_id, v_tax_cat_id, 'Standard VAT Rate 15%', 'VAT-15-RATE', 15.0000, FALSE)
    ON CONFLICT (organization_id, code) DO NOTHING;

    -- 8. Chart of Accounts Baseline
    -- MUST mirror accounting.StandardChart (backend/internal/accounting/chart.go);
    -- TestSeedEssentialMatchesStandardChart fails if they drift.
    INSERT INTO accounts (organization_id, account_number, name, account_type)
    VALUES
        (v_org_id, '1010', 'Cash on Hand (POS Register Drawer)', 'asset'),
        (v_org_id, '1020', 'Operating Checking Account (Bank)', 'asset'),
        (v_org_id, '1200', 'Accounts Receivable (Trade Debtors)', 'asset'),
        (v_org_id, '1300', 'Merchandise Inventory Asset', 'asset'),
        (v_org_id, '1590', 'Accumulated Depreciation', 'asset'),
        (v_org_id, '2010', 'Accounts Payable (Trade Creditors)', 'liability'),
        (v_org_id, '2110', 'Sales Tax / VAT Payable (Output Tax)', 'liability'),
        (v_org_id, '3010', 'Owner Capital', 'equity'),
        (v_org_id, '3020', 'Retained Earnings', 'equity'),
        (v_org_id, '4010', 'Retail POS Sales Revenue', 'revenue'),
        (v_org_id, '4020', 'B2B Commercial Sales Revenue', 'revenue'),
        (v_org_id, '4070', 'Gain on Asset Disposal', 'revenue'),
        (v_org_id, '4080', 'Realized Foreign Exchange Gain', 'revenue'),
        (v_org_id, '5010', 'Cost of Goods Sold (COGS)', 'expense'),
        (v_org_id, '6010', 'Store Rent Expense', 'expense'),
        (v_org_id, '6020', 'Utilities & Power Expense', 'expense'),
        (v_org_id, '6030', 'Inventory Shrinkage & Damage', 'expense'),
        (v_org_id, '6040', 'Realized Foreign Exchange Loss', 'expense'),
        (v_org_id, '6050', 'Depreciation Expense', 'expense'),
        (v_org_id, '6060', 'Loss on Asset Disposal', 'expense')
    ON CONFLICT (organization_id, account_number) DO NOTHING;

    -- 9. Dynamic Roles Definition
    INSERT INTO roles (organization_id, name, description, is_system)
    VALUES 
        (v_org_id, 'Organization Owner', 'SuperAdmin with unrestricted access across all domains', TRUE),
        (v_org_id, 'Store Manager', 'Branch management, price overrides, cashier reconciliation', TRUE),
        (v_org_id, 'Cashier', 'POS checkout counter billing, shifts, and customer returns', TRUE),
        (v_org_id, 'Warehouse Supervisor', 'Inventory levels, stock transfers, and GRN receipts', TRUE),
        (v_org_id, 'Staff Accountant', 'General ledger, journal entries, tax, and financial reporting', TRUE)
    ON CONFLICT (organization_id, name) DO UPDATE SET description = EXCLUDED.description;

    SELECT id INTO v_owner_role_id FROM roles WHERE organization_id = v_org_id AND name = 'Organization Owner';
    SELECT id INTO v_mgr_role_id FROM roles WHERE organization_id = v_org_id AND name = 'Store Manager';
    SELECT id INTO v_cashier_role_id FROM roles WHERE organization_id = v_org_id AND name = 'Cashier';

    -- Grant All Permissions to Organization Owner Role
    FOR v_perm IN SELECT id FROM permissions LOOP
        INSERT INTO role_permissions (role_id, permission_id)
        VALUES (v_owner_role_id, v_perm.id)
        ON CONFLICT (role_id, permission_id) DO NOTHING;
    END LOOP;

    -- Grant POS and Return Permissions to Cashier Role
    FOR v_perm IN SELECT id FROM permissions WHERE code LIKE 'pos:%' LOOP
        INSERT INTO role_permissions (role_id, permission_id)
        VALUES (v_cashier_role_id, v_perm.id)
        ON CONFLICT (role_id, permission_id) DO NOTHING;
    END LOOP;

    -- 10. SuperAdmin User Creation (Password: 'Invostar@2026')
    INSERT INTO users (organization_id, email, password_hash, full_name, phone, is_superadmin)
    VALUES (v_org_id, 'admin@invostar.local', 
            '$argon2id$v=19$m=65536,t=1,p=4$fEo1hPM6uhqyu4YfLoA7vg$aA5KNQrfeDEi8BZfrg6PWudSDsqm6Ope3IdUy67M7sc', 
            'Master SuperAdmin', '+1-555-0100', TRUE)
    ON CONFLICT (organization_id, email) DO UPDATE SET is_superadmin = TRUE
    RETURNING id INTO v_admin_user_id;

    -- Grant Owner Role to SuperAdmin User (Organization Scope: branch_id is NULL)
    IF NOT EXISTS (
        SELECT 1 FROM user_roles
        WHERE organization_id = v_org_id
          AND user_id = v_admin_user_id
          AND role_id = v_owner_role_id
          AND branch_id IS NULL
    ) THEN
        INSERT INTO user_roles (organization_id, user_id, role_id, branch_id)
        VALUES (v_org_id, v_admin_user_id, v_owner_role_id, NULL);
    END IF;

    -- 11. Baseline System Settings
    INSERT INTO system_settings (organization_id, setting_key, setting_value, data_type, category)
    VALUES 
        (v_org_id, 'general.company_name', '"Invostar Commercial Group"'::jsonb, 'string', 'general'),
        (v_org_id, 'pos.prevent_negative_stock', 'true'::jsonb, 'boolean', 'pos'),
        (v_org_id, 'pos.auto_print_receipt', 'true'::jsonb, 'boolean', 'pos'),
        (v_org_id, 'pos.barcode_scanner_delay_ms', '40'::jsonb, 'number', 'pos'),
        (v_org_id, 'billing.default_payment_terms_days', '30'::jsonb, 'number', 'billing')
    ON CONFLICT (
        organization_id,
        COALESCE(branch_id, '00000000-0000-0000-0000-000000000000'::uuid),
        COALESCE(register_id, '00000000-0000-0000-0000-000000000000'::uuid),
        setting_key
    ) DO NOTHING;

END $$;
