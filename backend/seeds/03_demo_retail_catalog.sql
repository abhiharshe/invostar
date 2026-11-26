-- ==============================================================================
-- Seeder: 03_demo_retail_catalog.sql (Tier 3: Demo Retail & Wholesale Catalog)
-- Description: Sample categories, brands, products, variants, barcodes,
--              packaging conversions, stock levels, customers, vendors, and promotions
-- ==============================================================================

DO $$
DECLARE
    v_org_id UUID;
    v_wh_id UUID;
    v_uom_pcs_id UUID;
    v_uom_box_id UUID;
    v_cat_apparel_id UUID;
    v_cat_beverage_id UUID;
    v_cat_electronics_id UUID;
    v_cat_groceries_id UUID;
    v_brand_starbrew_id UUID;
    v_brand_aerofit_id UUID;
    v_brand_novatech_id UUID;
    v_tax_cat_id UUID;
    v_prod_coffee_id UUID;
    v_prod_tshirt_id UUID;
    v_prod_jeans_id UUID;
    v_prod_headphones_id UUID;
    v_var_coffee_id UUID;
    v_var_tshirt_s_id UUID;
    v_var_tshirt_m_id UUID;
    v_var_tshirt_l_id UUID;
    v_var_tshirt_xl_id UUID;
    v_var_jeans_id UUID;
    v_var_headphones_id UUID;
    v_promo_id UUID;
BEGIN
    -- 1. Locate Organization & Warehouse
    SELECT id INTO v_org_id FROM organizations WHERE code = 'INVO-MAIN';
    SELECT id INTO v_wh_id FROM warehouses WHERE organization_id = v_org_id AND code = 'WH-MAIN01';
    SELECT id INTO v_uom_pcs_id FROM uoms WHERE organization_id = v_org_id AND code = 'PCS';
    SELECT id INTO v_uom_box_id FROM uoms WHERE organization_id = v_org_id AND code = 'BOX';
    SELECT id INTO v_tax_cat_id FROM tax_categories WHERE organization_id = v_org_id AND code = 'VAT15';

    -- 2. Create Categories
    INSERT INTO categories (organization_id, name, code)
    VALUES 
        (v_org_id, 'Apparel & Clothing', 'CAT-APP'),
        (v_org_id, 'Beverages & Coffee', 'CAT-BEV'),
        (v_org_id, 'Consumer Electronics', 'CAT-ELEC'),
        (v_org_id, 'Packaged Groceries', 'CAT-GROC')
    ON CONFLICT (organization_id, code) DO NOTHING;

    SELECT id INTO v_cat_apparel_id FROM categories WHERE organization_id = v_org_id AND code = 'CAT-APP';
    SELECT id INTO v_cat_beverage_id FROM categories WHERE organization_id = v_org_id AND code = 'CAT-BEV';
    SELECT id INTO v_cat_electronics_id FROM categories WHERE organization_id = v_org_id AND code = 'CAT-ELEC';
    SELECT id INTO v_cat_groceries_id FROM categories WHERE organization_id = v_org_id AND code = 'CAT-GROC';

    -- 3. Create Brands
    INSERT INTO brands (organization_id, name, code, description)
    VALUES 
        (v_org_id, 'StarBrew Organics', 'BRD-SBO', 'Artisanal organic coffee and beans'),
        (v_org_id, 'AeroFit Athletic', 'BRD-AFA', 'Performance casualwear and active apparel'),
        (v_org_id, 'NovaTech Audio', 'BRD-NTA', 'High-fidelity audio and wearable technology')
    ON CONFLICT (organization_id, code) DO NOTHING;

    SELECT id INTO v_brand_starbrew_id FROM brands WHERE organization_id = v_org_id AND code = 'BRD-SBO';
    SELECT id INTO v_brand_aerofit_id FROM brands WHERE organization_id = v_org_id AND code = 'BRD-AFA';
    SELECT id INTO v_brand_novatech_id FROM brands WHERE organization_id = v_org_id AND code = 'BRD-NTA';

    -- 4. Create Product 1: Organic Arabica Coffee 500g
    SELECT id INTO v_prod_coffee_id FROM products WHERE organization_id = v_org_id AND name = 'Organic Arabica Coffee 500g' LIMIT 1;
    IF v_prod_coffee_id IS NULL THEN
        INSERT INTO products (organization_id, category_id, brand_id, name, description, product_type, base_uom_id, tax_category_id)
        VALUES (v_org_id, v_cat_beverage_id, v_brand_starbrew_id, 'Organic Arabica Coffee 500g', 
                'Single origin medium roast whole bean coffee bag', 'standard', v_uom_pcs_id, v_tax_cat_id)
        RETURNING id INTO v_prod_coffee_id;
    END IF;

    INSERT INTO product_variants (organization_id, product_id, sku, variant_name, retail_price, wholesale_price, cost_price, min_selling_price)
    VALUES (v_org_id, v_prod_coffee_id, 'COF-ARA-500', 'Organic Arabica Coffee 500g Bag', 14.5000, 11.0000, 8.2000, 10.0000)
    ON CONFLICT (organization_id, sku) DO UPDATE SET variant_name = EXCLUDED.variant_name
    RETURNING id INTO v_var_coffee_id;

    INSERT INTO barcodes (organization_id, variant_id, barcode, barcode_type, is_primary)
    VALUES (v_org_id, v_var_coffee_id, '890103001001', 'EAN13', TRUE)
    ON CONFLICT (organization_id, barcode) DO NOTHING;

    -- Packaging Conversion: Box of 10 Bags
    INSERT INTO product_uom_conversions (organization_id, product_id, uom_id, conversion_factor, is_default_purchase, custom_retail_price, barcode)
    VALUES (v_org_id, v_prod_coffee_id, v_uom_box_id, 10.000000, TRUE, 135.0000, '890103001010')
    ON CONFLICT (product_id, uom_id) DO NOTHING;

    INSERT INTO stock_levels (organization_id, warehouse_id, variant_id, quantity_on_hand, reorder_point, reorder_quantity)
    VALUES (v_org_id, v_wh_id, v_var_coffee_id, 150.0000, 30.0000, 100.0000)
    ON CONFLICT (warehouse_id, variant_id) DO UPDATE SET quantity_on_hand = EXCLUDED.quantity_on_hand;

    -- 5. Create Product 2: Classic Cotton Crewneck T-Shirt (Multi-Variant: S, M, L, XL)
    SELECT id INTO v_prod_tshirt_id FROM products WHERE organization_id = v_org_id AND name = 'Classic Cotton Crewneck T-Shirt' LIMIT 1;
    IF v_prod_tshirt_id IS NULL THEN
        INSERT INTO products (organization_id, category_id, brand_id, name, description, product_type, base_uom_id, tax_category_id)
        VALUES (v_org_id, v_cat_apparel_id, v_brand_aerofit_id, 'Classic Cotton Crewneck T-Shirt', 
                '100% Ring-spun combed cotton heavyweight crewneck tee', 'variant_parent', v_uom_pcs_id, v_tax_cat_id)
        RETURNING id INTO v_prod_tshirt_id;
    END IF;

    -- Variant S
    INSERT INTO product_variants (organization_id, product_id, sku, variant_name, retail_price, wholesale_price, cost_price, min_selling_price, attributes)
    VALUES (v_org_id, v_prod_tshirt_id, 'TSH-BLK-S', 'Classic Crewneck T-Shirt - Black / Small', 24.0000, 18.0000, 11.0000, 16.0000, '{"size": "S", "color": "Black"}'::jsonb)
    ON CONFLICT (organization_id, sku) DO UPDATE SET variant_name = EXCLUDED.variant_name
    RETURNING id INTO v_var_tshirt_s_id;
    INSERT INTO barcodes (organization_id, variant_id, barcode, barcode_type, is_primary)
    VALUES (v_org_id, v_var_tshirt_s_id, '890103001245', 'EAN13', TRUE) ON CONFLICT (organization_id, barcode) DO NOTHING;
    INSERT INTO stock_levels (organization_id, warehouse_id, variant_id, quantity_on_hand, reorder_point, reorder_quantity)
    VALUES (v_org_id, v_wh_id, v_var_tshirt_s_id, 50.0000, 15.0000, 50.0000) ON CONFLICT (warehouse_id, variant_id) DO UPDATE SET quantity_on_hand = EXCLUDED.quantity_on_hand;

    -- Variant M
    INSERT INTO product_variants (organization_id, product_id, sku, variant_name, retail_price, wholesale_price, cost_price, min_selling_price, attributes)
    VALUES (v_org_id, v_prod_tshirt_id, 'TSH-BLK-M', 'Classic Crewneck T-Shirt - Black / Medium', 24.0000, 18.0000, 11.0000, 16.0000, '{"size": "M", "color": "Black"}'::jsonb)
    ON CONFLICT (organization_id, sku) DO UPDATE SET variant_name = EXCLUDED.variant_name
    RETURNING id INTO v_var_tshirt_m_id;
    INSERT INTO barcodes (organization_id, variant_id, barcode, barcode_type, is_primary)
    VALUES (v_org_id, v_var_tshirt_m_id, '890103001246', 'EAN13', TRUE) ON CONFLICT (organization_id, barcode) DO NOTHING;
    INSERT INTO stock_levels (organization_id, warehouse_id, variant_id, quantity_on_hand, reorder_point, reorder_quantity)
    VALUES (v_org_id, v_wh_id, v_var_tshirt_m_id, 75.0000, 20.0000, 60.0000) ON CONFLICT (warehouse_id, variant_id) DO UPDATE SET quantity_on_hand = EXCLUDED.quantity_on_hand;

    -- Variant L
    INSERT INTO product_variants (organization_id, product_id, sku, variant_name, retail_price, wholesale_price, cost_price, min_selling_price, attributes)
    VALUES (v_org_id, v_prod_tshirt_id, 'TSH-BLK-L', 'Classic Crewneck T-Shirt - Black / Large', 24.0000, 18.0000, 11.0000, 16.0000, '{"size": "L", "color": "Black"}'::jsonb)
    ON CONFLICT (organization_id, sku) DO UPDATE SET variant_name = EXCLUDED.variant_name
    RETURNING id INTO v_var_tshirt_l_id;
    INSERT INTO barcodes (organization_id, variant_id, barcode, barcode_type, is_primary)
    VALUES (v_org_id, v_var_tshirt_l_id, '890103001247', 'EAN13', TRUE) ON CONFLICT (organization_id, barcode) DO NOTHING;
    INSERT INTO stock_levels (organization_id, warehouse_id, variant_id, quantity_on_hand, reorder_point, reorder_quantity)
    VALUES (v_org_id, v_wh_id, v_var_tshirt_l_id, 60.0000, 15.0000, 50.0000) ON CONFLICT (warehouse_id, variant_id) DO UPDATE SET quantity_on_hand = EXCLUDED.quantity_on_hand;

    -- Variant XL
    INSERT INTO product_variants (organization_id, product_id, sku, variant_name, retail_price, wholesale_price, cost_price, min_selling_price, attributes)
    VALUES (v_org_id, v_prod_tshirt_id, 'TSH-BLK-XL', 'Classic Crewneck T-Shirt - Black / Extra Large', 26.0000, 19.5000, 12.0000, 17.0000, '{"size": "XL", "color": "Black"}'::jsonb)
    ON CONFLICT (organization_id, sku) DO UPDATE SET variant_name = EXCLUDED.variant_name
    RETURNING id INTO v_var_tshirt_xl_id;
    INSERT INTO barcodes (organization_id, variant_id, barcode, barcode_type, is_primary)
    VALUES (v_org_id, v_var_tshirt_xl_id, '890103001248', 'EAN13', TRUE) ON CONFLICT (organization_id, barcode) DO NOTHING;
    INSERT INTO stock_levels (organization_id, warehouse_id, variant_id, quantity_on_hand, reorder_point, reorder_quantity)
    VALUES (v_org_id, v_wh_id, v_var_tshirt_xl_id, 40.0000, 10.0000, 40.0000) ON CONFLICT (warehouse_id, variant_id) DO UPDATE SET quantity_on_hand = EXCLUDED.quantity_on_hand;

    -- 6. Create Product 3: Slim Denim Jeans 32
    SELECT id INTO v_prod_jeans_id FROM products WHERE organization_id = v_org_id AND name = 'Slim Denim Jeans 32' LIMIT 1;
    IF v_prod_jeans_id IS NULL THEN
        INSERT INTO products (organization_id, category_id, brand_id, name, description, product_type, base_uom_id, tax_category_id)
        VALUES (v_org_id, v_cat_apparel_id, v_brand_aerofit_id, 'Slim Denim Jeans 32', 
                'Stretch selvedge indigo denim jeans waist 32', 'standard', v_uom_pcs_id, v_tax_cat_id)
        RETURNING id INTO v_prod_jeans_id;
    END IF;

    INSERT INTO product_variants (organization_id, product_id, sku, variant_name, retail_price, wholesale_price, cost_price, min_selling_price)
    VALUES (v_org_id, v_prod_jeans_id, 'JNS-SLIM-32', 'Slim Denim Jeans Indigo 32', 49.0000, 36.0000, 22.5000, 32.0000)
    ON CONFLICT (organization_id, sku) DO UPDATE SET variant_name = EXCLUDED.variant_name
    RETURNING id INTO v_var_jeans_id;

    INSERT INTO barcodes (organization_id, variant_id, barcode, barcode_type, is_primary)
    VALUES (v_org_id, v_var_jeans_id, '890204005678', 'EAN13', TRUE)
    ON CONFLICT (organization_id, barcode) DO NOTHING;

    INSERT INTO stock_levels (organization_id, warehouse_id, variant_id, quantity_on_hand, reorder_point, reorder_quantity)
    VALUES (v_org_id, v_wh_id, v_var_jeans_id, 40.0000, 10.0000, 30.0000)
    ON CONFLICT (warehouse_id, variant_id) DO UPDATE SET quantity_on_hand = EXCLUDED.quantity_on_hand;

    -- 7. Create Product 4: Wireless Noise-Canceling Headphones
    SELECT id INTO v_prod_headphones_id FROM products WHERE organization_id = v_org_id AND name = 'Wireless Noise-Canceling Headphones' LIMIT 1;
    IF v_prod_headphones_id IS NULL THEN
        INSERT INTO products (organization_id, category_id, brand_id, name, description, product_type, base_uom_id, tax_category_id)
        VALUES (v_org_id, v_cat_electronics_id, v_brand_novatech_id, 'Wireless Noise-Canceling Headphones', 
                'Over-ear Bluetooth 5.3 ANC headphones with 40h battery life', 'standard', v_uom_pcs_id, v_tax_cat_id)
        RETURNING id INTO v_prod_headphones_id;
    END IF;

    INSERT INTO product_variants (organization_id, product_id, sku, variant_name, retail_price, wholesale_price, cost_price, min_selling_price)
    VALUES (v_org_id, v_prod_headphones_id, 'AUD-NC-001', 'NovaTech Studio Pro Wireless Headphones', 129.0000, 95.0000, 65.0000, 89.0000)
    ON CONFLICT (organization_id, sku) DO UPDATE SET variant_name = EXCLUDED.variant_name
    RETURNING id INTO v_var_headphones_id;

    INSERT INTO barcodes (organization_id, variant_id, barcode, barcode_type, is_primary)
    VALUES (v_org_id, v_var_headphones_id, '890305007890', 'EAN13', TRUE)
    ON CONFLICT (organization_id, barcode) DO NOTHING;

    INSERT INTO stock_levels (organization_id, warehouse_id, variant_id, quantity_on_hand, reorder_point, reorder_quantity)
    VALUES (v_org_id, v_wh_id, v_var_headphones_id, 25.0000, 5.0000, 20.0000)
    ON CONFLICT (warehouse_id, variant_id) DO UPDATE SET quantity_on_hand = EXCLUDED.quantity_on_hand;

    -- 8. Create Sample Customers (idempotent)
    IF NOT EXISTS (SELECT 1 FROM customers WHERE organization_id = v_org_id AND name = 'Walk-in Guest Customer') THEN
        INSERT INTO customers (organization_id, customer_type, name, phone, email, tax_id, credit_limit, payment_terms_days)
        VALUES (v_org_id, 'individual', 'Walk-in Guest Customer', NULL, NULL, NULL, 0.00, 0);
    END IF;
    IF NOT EXISTS (SELECT 1 FROM customers WHERE organization_id = v_org_id AND name = 'Apex Retail Partners LLC') THEN
        INSERT INTO customers (organization_id, customer_type, name, phone, email, tax_id, credit_limit, payment_terms_days)
        VALUES (v_org_id, 'business', 'Apex Retail Partners LLC', '+1-555-0344', 'purchasing@apexpartners.com', 'US-EIN-992384', 10000.00, 30);
    END IF;
    IF NOT EXISTS (SELECT 1 FROM customers WHERE organization_id = v_org_id AND name = 'Sarah Jenkins') THEN
        INSERT INTO customers (organization_id, customer_type, name, phone, email, tax_id, credit_limit, payment_terms_days)
        VALUES (v_org_id, 'individual', 'Sarah Jenkins', '+1-555-0211', 'sarah.j@example.com', NULL, 500.00, 0);
    END IF;

    -- 9. Create Sample Vendors (idempotent)
    IF NOT EXISTS (SELECT 1 FROM vendors WHERE organization_id = v_org_id AND name = 'RoastMasters Coffee Import Co') THEN
        INSERT INTO vendors (organization_id, name, contact_person, phone, email, tax_id, payment_terms_days)
        VALUES (v_org_id, 'RoastMasters Coffee Import Co', 'Marcus Vance', '+1-555-0812', 'orders@roastmasters.com', 'TX-77382', 30);
    END IF;
    IF NOT EXISTS (SELECT 1 FROM vendors WHERE organization_id = v_org_id AND name = 'Global Sourcing Apparel Ltd') THEN
        INSERT INTO vendors (organization_id, name, contact_person, phone, email, tax_id, payment_terms_days)
        VALUES (v_org_id, 'Global Sourcing Apparel Ltd', 'Elena Rostova', '+1-555-0943', 'b2b@globalsourcing.com', 'TX-99120', 45);
    END IF;

    -- 10. Create Sample Promotions & Coupons (idempotent)
    SELECT id INTO v_promo_id FROM promotions WHERE organization_id = v_org_id AND name = 'Welcome First Order Discount ($10 Off)' LIMIT 1;
    IF v_promo_id IS NULL THEN
        INSERT INTO promotions (organization_id, name, promotion_type, priority, start_at, end_at, is_active)
        VALUES (v_org_id, 'Welcome First Order Discount ($10 Off)', 'flat_discount', 10, NOW() - INTERVAL '1 day', NOW() + INTERVAL '365 days', TRUE)
        RETURNING id INTO v_promo_id;

        INSERT INTO promotion_rules (promotion_id, min_order_subtotal, discount_flat_amount)
        VALUES (v_promo_id, 50.00, 10.00);
    END IF;

    INSERT INTO coupons (organization_id, promotion_id, code, max_total_uses, max_uses_per_customer)
    VALUES (v_org_id, v_promo_id, 'WELCOME10', 500, 1)
    ON CONFLICT (organization_id, code) DO NOTHING;

END $$;
