-- ==============================================================================
-- Seeder: 02_essential_seed.sql (Tier 2: Essential Organization Onboarding)
-- Description: Baseline Organization, Branch, Warehouse, Register, Standard UOMs,
--              Chart of Accounts, Roles, and Master SuperAdmin User
-- ==============================================================================

DO $$
DECLARE
    org_id UUID;
    branch_id UUID;
    wh_id UUID;
    reg_id UUID;
    admin_user_id UUID;
    owner_role_id UUID;
    mgr_role_id UUID;
    cashier_role_id UUID;
    wh_role_id UUID;
    acct_role_id UUID;
    cat_count_id UUID;
    cat_weight_id UUID;
    cat_volume_id UUID;
    tax_cat_id UUID;
    perm RECORD;
BEGIN
    -- 1. Create Baseline Organization
    INSERT INTO organizations (name, code, currency_code, fiscal_year_start_month, settings)
    VALUES ('Invostar Commercial Group', 'INVO-MAIN', 'USD', 1, '{"company_type": "retail_wholesale"}'::jsonb)
    ON CONFLICT (code) DO UPDATE SET name = EXCLUDED.name
    RETURNING id INTO org_id;

    -- 2. Create Base Currencies
    INSERT INTO currencies (organization_id, code, name, symbol, decimal_places, is_base_currency)
    VALUES 
        (org_id, 'USD', 'US Dollar', '$', 2, TRUE),
        (org_id, 'EUR', 'Euro', '€', 2, FALSE),
        (org_id, 'GBP', 'British Pound', '£', 2, FALSE)
    ON CONFLICT (organization_id, code) DO NOTHING;

    -- 3. Create Primary Branch
    INSERT INTO branches (organization_id, name, code, phone, email, address)
    VALUES (org_id, 'Downtown Flagship Store', 'BR-DT01', '+1-555-0199', 'store01@invostar.local', 
            '{"street": "100 Market St", "city": "Metropolis", "country": "USA"}'::jsonb)
    ON CONFLICT (organization_id, code) DO UPDATE SET name = EXCLUDED.name
    RETURNING id INTO branch_id;

    -- 4. Create Main Central Warehouse
    INSERT INTO warehouses (organization_id, branch_id, name, code, address)
    VALUES (org_id, branch_id, 'Main Central Warehouse', 'WH-MAIN01', 
            '{"street": "500 Logistics Blvd", "city": "Metropolis", "country": "USA"}'::jsonb)
    ON CONFLICT (organization_id, code) DO UPDATE SET name = EXCLUDED.name
    RETURNING id INTO wh_id;

    -- 5. Create First POS Register
    INSERT INTO registers (organization_id, branch_id, warehouse_id, name, code, default_printer_config)
    VALUES (org_id, branch_id, wh_id, 'Terminal 01 (Main Counter)', 'REG-01', 
            '{"type": "escpos_thermal", "width_mm": 80, "auto_cut": true}'::jsonb)
    ON CONFLICT (branch_id, code) DO UPDATE SET name = EXCLUDED.name
    RETURNING id INTO reg_id;

    -- 6. Standard UOM Categories & Units
    INSERT INTO uom_categories (organization_id, name, is_discrete, decimal_precision)
    VALUES (org_id, 'Count / Quantity', TRUE, 0)
    ON CONFLICT (organization_id, name) DO UPDATE SET is_discrete = EXCLUDED.is_discrete
    RETURNING id INTO cat_count_id;

    INSERT INTO uom_categories (organization_id, name, is_discrete, decimal_precision)
    VALUES (org_id, 'Weight', FALSE, 3)
    ON CONFLICT (organization_id, name) DO UPDATE SET is_discrete = EXCLUDED.is_discrete
    RETURNING id INTO cat_weight_id;

    INSERT INTO uom_categories (organization_id, name, is_discrete, decimal_precision)
    VALUES (org_id, 'Volume', FALSE, 2)
    ON CONFLICT (organization_id, name) DO UPDATE SET is_discrete = EXCLUDED.is_discrete
    RETURNING id INTO cat_volume_id;

    -- Standard Units
    INSERT INTO uoms (organization_id, category_id, name, code, is_base_for_category)
    VALUES 
        (org_id, cat_count_id, 'Piece', 'PCS', TRUE),
        (org_id, cat_count_id, 'Box', 'BOX', FALSE),
        (org_id, cat_count_id, 'Carton', 'CTN', FALSE),
        (org_id, cat_weight_id, 'Kilogram', 'KG', TRUE),
        (org_id, cat_weight_id, 'Gram', 'G', FALSE),
        (org_id, cat_volume_id, 'Liter', 'L', TRUE),
        (org_id, cat_volume_id, 'Milliliter', 'ML', FALSE)
    ON CONFLICT (organization_id, code) DO NOTHING;

    -- 7. Standard Tax Category & Rate
    INSERT INTO tax_categories (organization_id, name, code, description)
    VALUES (org_id, 'Standard VAT 15%', 'VAT15', 'Standard 15% Value Added Tax')
    ON CONFLICT (organization_id, code) DO UPDATE SET name = EXCLUDED.name
    RETURNING id INTO tax_cat_id;

    INSERT INTO tax_rates (organization_id, tax_category_id, name, code, rate, is_compound)
    VALUES (org_id, tax_cat_id, 'Standard VAT Rate 15%', 'VAT-15-RATE', 15.0000, FALSE)
    ON CONFLICT (organization_id, code) DO NOTHING;

    -- 8. Chart of Accounts Baseline
    INSERT INTO accounts (organization_id, account_number, name, account_type)
    VALUES 
        (org_id, '1010', 'Cash on Hand (POS Register Drawer)', 'asset'),
        (org_id, '1020', 'Operating Checking Account (Bank)', 'asset'),
        (org_id, '1200', 'Accounts Receivable (Trade Debtors)', 'asset'),
        (org_id, '1300', 'Merchandise Inventory Asset', 'asset'),
        (org_id, '2010', 'Accounts Payable (Trade Creditors)', 'liability'),
        (org_id, '2110', 'Sales Tax / VAT Payable (Output Tax)', 'liability'),
        (org_id, '3010', 'Owner Equity & Retained Earnings', 'equity'),
        (org_id, '4010', 'Retail POS Sales Revenue', 'revenue'),
        (org_id, '4020', 'B2B Commercial Sales Revenue', 'revenue'),
        (org_id, '5010', 'Cost of Goods Sold (COGS)', 'expense'),
        (org_id, '6010', 'Store Operating & Utility Expenses', 'expense')
    ON CONFLICT (organization_id, account_number) DO NOTHING;

    -- 9. Dynamic Roles Definition
    INSERT INTO roles (organization_id, name, description, is_system)
    VALUES 
        (org_id, 'Organization Owner', 'SuperAdmin with unrestricted access across all domains', TRUE),
        (org_id, 'Store Manager', 'Branch management, price overrides, cashier reconciliation', TRUE),
        (org_id, 'Cashier', 'POS checkout counter billing, shifts, and customer returns', TRUE),
        (org_id, 'Warehouse Supervisor', 'Inventory levels, stock transfers, and GRN receipts', TRUE),
        (org_id, 'Staff Accountant', 'General ledger, journal entries, tax, and financial reporting', TRUE)
    ON CONFLICT (organization_id, name) DO UPDATE SET description = EXCLUDED.description;

    SELECT id INTO owner_role_id FROM roles WHERE organization_id = org_id AND name = 'Organization Owner';
    SELECT id INTO mgr_role_id FROM roles WHERE organization_id = org_id AND name = 'Store Manager';
    SELECT id INTO cashier_role_id FROM roles WHERE organization_id = org_id AND name = 'Cashier';

    -- Grant All Permissions to Organization Owner Role
    FOR perm IN SELECT id FROM permissions LOOP
        INSERT INTO role_permissions (role_id, permission_id)
        VALUES (owner_role_id, perm.id)
        ON CONFLICT (role_id, permission_id) DO NOTHING;
    END LOOP;

    -- Grant POS and Return Permissions to Cashier Role
    FOR perm IN SELECT id FROM permissions WHERE code LIKE 'pos:%' LOOP
        INSERT INTO role_permissions (role_id, permission_id)
        VALUES (cashier_role_id, perm.id)
        ON CONFLICT (role_id, permission_id) DO NOTHING;
    END LOOP;

    -- 10. SuperAdmin User Creation (Password: 'Invostar@2026')
    -- Bcrypt hash generated for 'Invostar@2026' with cost 10
    INSERT INTO users (organization_id, email, password_hash, full_name, phone, is_superadmin)
    VALUES (org_id, 'admin@invostar.local', 
            '$argon2id$v=19$m=65536,t=1,p=4$fEo1hPM6uhqyu4YfLoA7vg$aA5KNQrfeDEi8BZfrg6PWudSDsqm6Ope3IdUy67M7sc', 
            'Master SuperAdmin', '+1-555-0100', TRUE)
    ON CONFLICT (organization_id, email) DO UPDATE SET is_superadmin = TRUE
    RETURNING id INTO admin_user_id;

    -- Grant Owner Role to SuperAdmin User (Organization Scope: branch_id is NULL)
    INSERT INTO user_roles (organization_id, user_id, role_id, branch_id)
    VALUES (org_id, admin_user_id, owner_role_id, NULL)
    ON CONFLICT (organization_id, user_id, role_id, branch_id) DO NOTHING;

    -- 11. Baseline System Settings
    INSERT INTO system_settings (organization_id, setting_key, setting_value, data_type, category)
    VALUES 
        (org_id, 'general.company_name', '"Invostar Commercial Group"'::jsonb, 'string', 'general'),
        (org_id, 'pos.prevent_negative_stock', 'true'::jsonb, 'boolean', 'pos'),
        (org_id, 'pos.auto_print_receipt', 'true'::jsonb, 'boolean', 'pos'),
        (org_id, 'pos.barcode_scanner_delay_ms', '40'::jsonb, 'number', 'pos'),
        (org_id, 'billing.default_payment_terms_days', '30'::jsonb, 'number', 'billing')
    ON CONFLICT ON CONSTRAINT uq_system_settings_hierarchy DO NOTHING;

END $$;

