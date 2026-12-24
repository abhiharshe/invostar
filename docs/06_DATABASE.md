# 🗄️ Invostar — Master Database Architecture & Complete Schema Blueprint

This document serves as the **single source of truth** for the entire PostgreSQL 16+ relational database schema, table definitions, foreign key relationships, indexes, and concurrency constraints across all **Invostar** microservices.

---

## 1. Principles & Architectural Invariants

1. **Strict Multi-Tenant Isolation:**
   - Every operational and master table contains an indexed `organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE`.
   - All tenant queries **must** parameterize `WHERE organization_id = $1`.
2. **Dual Sales Architecture:**
   - **B2C POS Orders (`pos_orders`):** High-speed counter checkout, guest/walk-in friendly (`customer_id` is nullable `NULL`), instant split tender, and real-time stock deductions.
   - **B2B Commercial Invoicing (`quotations` $\rightarrow$ `proforma_invoices` $\rightarrow$ `invoices`):** Formal business sales cycle with credit terms (Net 30/60), delivery challans, and customer accounts receivable.
3. **Multi-Tier UOM & Conversion Integrity:**
   - Products specify a single **Base UOM** (Stocking UOM) used for all internal stock balances (`stock_levels`) and ledger accounting (`stock_ledger_entries`).
   - Transactions (POS lines, Invoices, GRNs) record the packaging UOM and conversion factor, automatically translating into Base UOM quantities.
4. **Append-Only Immutable Ledgers:**
   - **Double-Entry Financial Ledger (`journal_entries`, `journal_lines`):** Debits must strictly equal Credits ($\sum \text{Debits} \equiv \sum \text{Credits}$). Never updated or deleted; reversing entries are mandatory for corrections.
   - **Inventory Ledger (`stock_ledger_entries`):** Every quantity addition, deduction, or transfer is recorded with an immutable balance-after stamp.
5. **Dynamic RBAC & Branch Scoping:**
   - Roles are created dynamically at runtime; users can be assigned different roles across different branches (`branch_id` in `user_roles`).
6. **Financial Precision:**
   - No floating-point types (`float4`, `float8`).
   - `NUMERIC(15, 4)` for unit prices, costs, tax rates, conversion factors, and stock quantities.
   - `NUMERIC(15, 2)` for transaction monetary totals.
7. **Pessimistic Concurrency for Inventory:**
   - Stock decrements utilize row-level locking (`SELECT ... FOR UPDATE` on `stock_levels`) to eliminate race conditions and overselling.

---

## 2. Global Entity-Relationship Architecture

```mermaid
erDiagram
    %% Core Tenancy & Hierarchy
    ORGANIZATIONS ||--o{ BRANCHES : owns
    ORGANIZATIONS ||--o{ WAREHOUSES : owns
    BRANCHES ||--o{ REGISTERS : operates
    ORGANIZATIONS ||--o{ USERS : employs
    
    %% Dynamic RBAC
    ORGANIZATIONS ||--o{ ROLES : defines
    PERMISSIONS ||--o{ ROLE_PERMISSIONS : contains
    ROLES ||--o{ ROLE_PERMISSIONS : assigned_to
    USERS ||--o{ USER_ROLES : has
    ROLES ||--o{ USER_ROLES : grants
    BRANCHES ||--o{ USER_ROLES : scopes
    USERS ||--o{ PASSWORD_RESETS : requests
    USERS ||--o{ USER_SESSIONS : establishes
    ORGANIZATIONS ||--o{ AUTH_LOGS : records
    
    %% UOM & Catalog
    ORGANIZATIONS ||--o{ UOM_CATEGORIES : classifies
    UOM_CATEGORIES ||--o{ UOMS : defines
    ORGANIZATIONS ||--o{ PRODUCTS : catalogs
    PRODUCTS ||--o{ PRODUCT_VARIANTS : has
    PRODUCT_VARIANTS ||--o{ BARCODES : identified_by
    PRODUCTS ||--o{ PRODUCT_UOM_CONVERSIONS : packaging_units
    
    %% Inventory
    WAREHOUSES ||--o{ STOCK_LEVELS : holds
    PRODUCT_VARIANTS ||--o{ STOCK_LEVELS : stocked_as
    PRODUCT_VARIANTS ||--o{ STOCK_LEDGER_ENTRIES : audit_trail
    WAREHOUSES ||--o{ STOCK_TRANSFERS : dispatches_receives
    
    %% Promotions & Tax
    ORGANIZATIONS ||--o{ TAX_CATEGORIES : defines
    TAX_CATEGORIES ||--o{ TAX_RATES : contains
    ORGANIZATIONS ||--o{ PROMOTIONS : runs
    PROMOTIONS ||--o{ PROMOTION_RULES : specifies
    PROMOTIONS ||--o{ COUPONS : issues
    
    %% B2C Sales (POS)
    REGISTERS ||--o{ POS_SESSIONS : tracks
    POS_SESSIONS ||--o{ POS_ORDERS : records
    POS_ORDERS ||--o{ POS_ORDER_ITEMS : contains
    POS_ORDERS ||--o{ POS_ORDER_PAYMENTS : tenders
    POS_ORDERS ||--o{ POS_RETURNS : refunds
    POS_RETURNS ||--o{ POS_RETURN_ITEMS : itemizes
    
    %% B2B Sales
    CUSTOMERS ||--o{ QUOTATIONS : requests
    QUOTATIONS ||--o{ PROFORMA_INVOICES : advances
    PROFORMA_INVOICES ||--o{ INVOICES : finalizes
    INVOICES ||--o{ INVOICE_ITEMS : contains
    INVOICES ||--o{ INVOICE_PAYMENTS : settles
    INVOICES ||--o{ CREDIT_NOTES : returns
    CREDIT_NOTES ||--o{ CREDIT_NOTE_ITEMS : itemizes
    
    %% Procurement
    VENDORS ||--o{ PURCHASE_ORDERS : receives
    PURCHASE_ORDERS ||--o{ GOODS_RECEIVED_NOTES : receives_stock
    PURCHASE_ORDERS ||--o{ VENDOR_BILLS : bills
    VENDOR_BILLS ||--o{ VENDOR_BILL_PAYMENTS : settles
    VENDOR_BILLS ||--o{ DEBIT_NOTES : debits
    DEBIT_NOTES ||--o{ DEBIT_NOTE_ITEMS : itemizes
    
    %% Financial Ledger & Fiscal Years
    ORGANIZATIONS ||--o{ FISCAL_YEARS : defines
    FISCAL_YEARS ||--o{ FISCAL_PERIODS : divides
    ORGANIZATIONS ||--o{ ACCOUNTS : defines
    JOURNAL_ENTRIES ||--o{ JOURNAL_LINES : balances
    ACCOUNTS ||--o{ JOURNAL_LINES : tracks
    
    %% Communications & Support
    ORGANIZATIONS ||--o{ WHATSAPP_CHANNELS : connects
    WHATSAPP_CHANNELS ||--o{ WHATSAPP_MESSAGES : dispatches_ingests
    ORGANIZATIONS ||--o{ CHAT_CHANNELS : opens
    CHAT_CHANNELS ||--o{ CHAT_MESSAGES : sends
    ORGANIZATIONS ||--o{ SUPPORT_TICKETS : manages
    SUPPORT_TICKETS ||--o{ TICKET_COMMENTS : records
    
    %% Dynamic Settings & Configuration
    ORGANIZATIONS ||--o{ SYSTEM_SETTINGS : configures
    SYSTEM_SETTINGS ||--o{ SETTINGS_AUDIT_LOGS : audits
    
    %% Multi-Currency & Forex
    ORGANIZATIONS ||--o{ CURRENCIES : defines
    CURRENCIES ||--o{ CURRENCY_EXCHANGE_RATES : converts
    
    %% Fixed Assets & Depreciation
    ORGANIZATIONS ||--o{ FIXED_ASSETS : owns
    FIXED_ASSETS ||--o{ ASSET_DEPRECIATION_ENTRIES : depreciates
    
    %% Offline POS Sync
    REGISTERS ||--o{ POS_OFFLINE_SYNC_LOGS : syncs
```

---

## 3. Complete Domain-by-Domain Schema Definitions

```sql
-- Enable necessary PostgreSQL extensions
CREATE EXTENSION IF NOT EXISTS "pgcrypto";
```

### Domain 1: Multi-Tenant Organization & Location Hierarchy

```sql
-- 1.1 Organizations (Tenants)
CREATE TABLE organizations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name VARCHAR(255) NOT NULL,
    code VARCHAR(50) NOT NULL UNIQUE,
    currency_code VARCHAR(3) NOT NULL DEFAULT 'USD',
    fiscal_year_start_month SMALLINT NOT NULL DEFAULT 1,
    settings JSONB NOT NULL DEFAULT '{}'::jsonb,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 1.2 Branches (Retail Stores, Sales Offices)
CREATE TABLE branches (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    name VARCHAR(255) NOT NULL,
    code VARCHAR(50) NOT NULL,
    phone VARCHAR(50),
    email VARCHAR(255),
    address JSONB,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(organization_id, code)
);

-- 1.3 Warehouses (Storage facilities, Distribution Centers, In-Store Stockrooms)
CREATE TABLE warehouses (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    branch_id UUID REFERENCES branches(id) ON DELETE SET NULL,
    name VARCHAR(255) NOT NULL,
    code VARCHAR(50) NOT NULL,
    address JSONB,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(organization_id, code)
);

-- 1.4 POS Registers (Physical Billing Terminals)
CREATE TABLE registers (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    branch_id UUID NOT NULL REFERENCES branches(id) ON DELETE CASCADE,
    warehouse_id UUID NOT NULL REFERENCES warehouses(id) ON DELETE RESTRICT,
    name VARCHAR(100) NOT NULL,
    code VARCHAR(50) NOT NULL,
    default_printer_config JSONB,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(branch_id, code)
);
```

---

### Domain 2: Dynamic RBAC & User Identity

```sql
-- 2.1 Users
CREATE TABLE users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    email VARCHAR(255) NOT NULL,
    password_hash VARCHAR(255) NOT NULL,
    full_name VARCHAR(255) NOT NULL,
    phone VARCHAR(50),
    is_superadmin BOOLEAN NOT NULL DEFAULT FALSE,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    failed_login_attempts INT NOT NULL DEFAULT 0,        -- Consecutive failed login counter
    locked_until TIMESTAMPTZ,                            -- Account lockout expiration timestamp
    last_login_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(organization_id, email)
);

-- 2.2 Permissions Master Registry (System Seeds)
CREATE TABLE permissions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code VARCHAR(100) NOT NULL UNIQUE,          -- e.g. 'pos:cart:discount'
    domain VARCHAR(50) NOT NULL,                 -- e.g. 'pos'
    resource VARCHAR(50) NOT NULL,               -- e.g. 'cart'
    action VARCHAR(50) NOT NULL,                 -- e.g. 'discount'
    name VARCHAR(255) NOT NULL,
    description TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 2.3 Roles (Dynamically created per Organization)
CREATE TABLE roles (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    name VARCHAR(100) NOT NULL,                  -- e.g. 'Senior Cashier', 'Warehouse Supervisor'
    description TEXT,
    is_system BOOLEAN NOT NULL DEFAULT FALSE,    -- Protect core system roles from deletion
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(organization_id, name)
);

-- 2.4 Role Permissions
CREATE TABLE role_permissions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    role_id UUID NOT NULL REFERENCES roles(id) ON DELETE CASCADE,
    permission_id UUID NOT NULL REFERENCES permissions(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(role_id, permission_id)
);

-- 2.5 User Roles (Multi-Scope: Global or Scoped to specific Branch)
CREATE TABLE user_roles (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    role_id UUID NOT NULL REFERENCES roles(id) ON DELETE CASCADE,
    branch_id UUID REFERENCES branches(id) ON DELETE CASCADE, -- NULL = Organization-wide scope!
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(organization_id, user_id, role_id, branch_id)
);

-- 2.6 Password Resets (Secure single-use SHA-256 token hashes with 15-min TTL)
CREATE TABLE password_resets (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash VARCHAR(64) NOT NULL UNIQUE,             -- SHA-256 hash of random token
    expires_at TIMESTAMPTZ NOT NULL,
    used_at TIMESTAMPTZ,
    ip_address VARCHAR(50),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 2.7 User Sessions & Single-Device Enforcement
CREATE TABLE user_sessions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    session_token_hash VARCHAR(64) NOT NULL UNIQUE,     -- SHA-256 hash of session JTI
    device_name VARCHAR(100),                            -- e.g. 'Chrome on macOS', 'iPad POS Terminal 1'
    device_fingerprint VARCHAR(100),
    ip_address VARCHAR(50),
    user_agent TEXT,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    last_activity_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    expires_at TIMESTAMPTZ NOT NULL,
    revoked_at TIMESTAMPTZ,
    revocation_reason VARCHAR(100),                      -- 'new_device_login', 'user_logout', 'password_reset', 'admin_forced'
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 2.8 Authentication & Security Logs
CREATE TABLE auth_logs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    user_id UUID REFERENCES users(id) ON DELETE SET NULL,
    event_type VARCHAR(50) NOT NULL,                    -- 'login_success', 'login_failed_password', 'login_locked_out', 'logout', 'password_reset_request', 'password_reset_success', 'mfa_failed', 'session_revoked'
    ip_address VARCHAR(50) NOT NULL,
    user_agent TEXT,
    device_fingerprint VARCHAR(100),
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,        -- Country, failure reason, attempts count
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
```

---

### Domain 3: Multi-Tier Unit of Measurement (UOM) Engine

```sql
-- 3.1 UOM Classification Categories
CREATE TABLE uom_categories (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    name VARCHAR(100) NOT NULL,                  -- 'Count', 'Weight', 'Volume', 'Length'
    is_discrete BOOLEAN NOT NULL DEFAULT TRUE,   -- TRUE: discrete items (pcs), FALSE: continuous (kg, L)
    decimal_precision SMALLINT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(organization_id, name)
);

-- 3.2 Master Units of Measurement
CREATE TABLE uoms (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    category_id UUID NOT NULL REFERENCES uom_categories(id) ON DELETE RESTRICT,
    name VARCHAR(100) NOT NULL,                  -- e.g. 'Kilogram', 'Piece', 'Box', 'Carton'
    code VARCHAR(20) NOT NULL,                   -- e.g. 'KG', 'PCS', 'BOX', 'CTN'
    is_base_for_category BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(organization_id, code)
);
```

---

### Domain 4: Product Catalog, Variants, Barcodes & Pricing

```sql
-- 4.1 Product Categories
CREATE TABLE categories (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    parent_category_id UUID REFERENCES categories(id) ON DELETE RESTRICT,
    name VARCHAR(255) NOT NULL,
    code VARCHAR(50) NOT NULL,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(organization_id, code)
);

-- 4.2 Product Master
CREATE TABLE products (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    category_id UUID REFERENCES categories(id) ON DELETE SET NULL,
    name VARCHAR(255) NOT NULL,
    description TEXT,
    product_type VARCHAR(50) NOT NULL DEFAULT 'standard', -- 'standard', 'variant_parent', 'composite', 'service'
    base_uom_id UUID NOT NULL REFERENCES uoms(id),        -- Base Stocking Unit (Strict inventory tracker)
    tax_category_id UUID,                                -- Reference to tax_categories
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 4.3 Product-Specific Packaging UOM Conversions
CREATE TABLE product_uom_conversions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    product_id UUID NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    uom_id UUID NOT NULL REFERENCES uoms(id) ON DELETE RESTRICT,
    conversion_factor NUMERIC(15, 6) NOT NULL,           -- How many base units are contained in this packaging UOM
    is_default_purchase BOOLEAN NOT NULL DEFAULT FALSE,
    is_default_sales BOOLEAN NOT NULL DEFAULT FALSE,
    custom_retail_price NUMERIC(15, 4),                  -- Optional explicit price override
    custom_wholesale_price NUMERIC(15, 4),
    barcode VARCHAR(100),                                -- Specific barcode for this packaging pack
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(product_id, uom_id)
);

-- 4.4 Product Variants (Sellable SKUs)
CREATE TABLE product_variants (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    product_id UUID NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    sku VARCHAR(100) NOT NULL,
    variant_name VARCHAR(255) NOT NULL,
    retail_price NUMERIC(15, 4) NOT NULL DEFAULT 0.0000,
    wholesale_price NUMERIC(15, 4) NOT NULL DEFAULT 0.0000,
    cost_price NUMERIC(15, 4) NOT NULL DEFAULT 0.0000,
    min_selling_price NUMERIC(15, 4) NOT NULL DEFAULT 0.0000,
    attributes JSONB NOT NULL DEFAULT '{}'::jsonb,       -- e.g. {"size": "XL", "color": "Navy"}
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(organization_id, sku)
);

-- 4.5 Barcodes Mapping (Supports multiple barcodes per variant, e.g. EAN-13, UPC, custom)
CREATE TABLE barcodes (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    variant_id UUID NOT NULL REFERENCES product_variants(id) ON DELETE CASCADE,
    barcode VARCHAR(100) NOT NULL,
    barcode_type VARCHAR(50) NOT NULL DEFAULT 'EAN13',    -- 'EAN13', 'CODE128', 'UPC', 'QR'
    is_primary BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(organization_id, barcode)
);
```

---

### Domain 5: Inventory Control, Transfers & Stock Ledger

```sql
-- 5.1 Real-Time Stock Balances (Strictly in Product Base UOM)
CREATE TABLE stock_levels (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    warehouse_id UUID NOT NULL REFERENCES warehouses(id) ON DELETE CASCADE,
    variant_id UUID NOT NULL REFERENCES product_variants(id) ON DELETE CASCADE,
    quantity_on_hand NUMERIC(15, 4) NOT NULL DEFAULT 0.0000,
    quantity_reserved NUMERIC(15, 4) NOT NULL DEFAULT 0.0000,
    reorder_point NUMERIC(15, 4) NOT NULL DEFAULT 0.0000,
    reorder_quantity NUMERIC(15, 4) NOT NULL DEFAULT 0.0000,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(warehouse_id, variant_id)
);

-- 5.2 Append-Only Stock Ledger Entries (Immutable Audit History in Base UOM)
CREATE TABLE stock_ledger_entries (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    warehouse_id UUID NOT NULL REFERENCES warehouses(id) ON DELETE RESTRICT,
    variant_id UUID NOT NULL REFERENCES product_variants(id) ON DELETE RESTRICT,
    batch_number VARCHAR(100),
    expiry_date DATE,
    quantity_change NUMERIC(15, 4) NOT NULL,             -- Positive for incoming, negative for outgoing
    balance_after NUMERIC(15, 4) NOT NULL,
    unit_cost NUMERIC(15, 4) NOT NULL,
    reference_type VARCHAR(50) NOT NULL,                 -- 'pos_sale', 'invoice', 'purchase_grn', 'transfer_out', 'transfer_in', 'adjustment'
    reference_id UUID NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 5.3 Inter-Warehouse Stock Transfers
CREATE TABLE stock_transfers (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    transfer_number VARCHAR(100) NOT NULL,
    source_warehouse_id UUID NOT NULL REFERENCES warehouses(id) ON DELETE RESTRICT,
    destination_warehouse_id UUID NOT NULL REFERENCES warehouses(id) ON DELETE RESTRICT,
    status VARCHAR(50) NOT NULL DEFAULT 'draft',         -- 'draft', 'dispatched', 'received', 'discrepancy', 'cancelled'
    dispatched_at TIMESTAMPTZ,
    received_at TIMESTAMPTZ,
    dispatched_by_user_id UUID REFERENCES users(id),
    received_by_user_id UUID REFERENCES users(id),
    notes TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(organization_id, transfer_number),
    CONSTRAINT chk_different_warehouses CHECK (source_warehouse_id <> destination_warehouse_id)
);

-- 5.4 Stock Transfer Line Items
CREATE TABLE stock_transfer_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    stock_transfer_id UUID NOT NULL REFERENCES stock_transfers(id) ON DELETE CASCADE,
    variant_id UUID NOT NULL REFERENCES product_variants(id) ON DELETE RESTRICT,
    uom_id UUID NOT NULL REFERENCES uoms(id) ON DELETE RESTRICT,
    uom_conversion_factor NUMERIC(15, 6) NOT NULL DEFAULT 1.0,
    quantity_dispatched NUMERIC(15, 4) NOT NULL,
    quantity_received NUMERIC(15, 4) NOT NULL DEFAULT 0.0000,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 5.5 Stock Adjustments (Damage, Shrinkage, Audit Reconciliation)
CREATE TABLE stock_adjustments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    warehouse_id UUID NOT NULL REFERENCES warehouses(id) ON DELETE RESTRICT,
    adjustment_number VARCHAR(100) NOT NULL,
    reason_code VARCHAR(50) NOT NULL,                    -- 'damaged', 'expired', 'theft', 'shrinkage', 'count_variance'
    authorized_by_user_id UUID NOT NULL REFERENCES users(id),
    notes TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(organization_id, adjustment_number)
);

CREATE TABLE stock_adjustment_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    adjustment_id UUID NOT NULL REFERENCES stock_adjustments(id) ON DELETE CASCADE,
    variant_id UUID NOT NULL REFERENCES product_variants(id) ON DELETE RESTRICT,
    quantity_adjusted NUMERIC(15, 4) NOT NULL,           -- Positive or negative in Base UOM
    unit_cost NUMERIC(15, 4) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
```

---

### Domain 6: Dynamic Multi-Tax Engine

```sql
-- 6.1 Tax Categories
CREATE TABLE tax_categories (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    name VARCHAR(100) NOT NULL,                          -- e.g. 'Standard 15%', 'Reduced 5%', 'Exempt'
    code VARCHAR(50) NOT NULL,
    description TEXT,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(organization_id, code)
);

-- 6.2 Individual Tax Rates (Supports Single, Split GST, Compound Taxes)
CREATE TABLE tax_rates (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    tax_category_id UUID NOT NULL REFERENCES tax_categories(id) ON DELETE CASCADE,
    name VARCHAR(100) NOT NULL,                          -- e.g. 'Output CGST 9%', 'Output SGST 9%', 'VAT 15%'
    code VARCHAR(50) NOT NULL,
    rate NUMERIC(7, 4) NOT NULL,                         -- e.g. 9.0000 for 9%
    is_compound BOOLEAN NOT NULL DEFAULT FALSE,          -- Compound tax on top of prior tax bases
    compound_priority INT NOT NULL DEFAULT 0,
    ledger_account_id UUID,                              -- Foreign key to accounts table (Output tax liability)
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(organization_id, code)
);

-- 6.3 Tax Groups (Bundling Split Taxes, e.g. Intra-State GST 18% = 9% CGST + 9% SGST)
CREATE TABLE tax_groups (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    name VARCHAR(100) NOT NULL,
    code VARCHAR(50) NOT NULL,
    is_inclusive_default BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(organization_id, code)
);

CREATE TABLE tax_group_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tax_group_id UUID NOT NULL REFERENCES tax_groups(id) ON DELETE CASCADE,
    tax_rate_id UUID NOT NULL REFERENCES tax_rates(id) ON DELETE RESTRICT,
    sequence_order INT NOT NULL DEFAULT 1,
    UNIQUE(tax_group_id, tax_rate_id)
);

-- Complete foreign key constraint on products
ALTER TABLE products ADD CONSTRAINT fk_products_tax_category
    FOREIGN KEY (tax_category_id) REFERENCES tax_categories(id) ON DELETE SET NULL;
```

---

### Domain 7: Promotions, Coupons & Buy-X-Get-Y (BXGY)

```sql
-- 7.1 Promotional Campaigns
CREATE TABLE promotions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    branch_id UUID REFERENCES branches(id) ON DELETE CASCADE, -- NULL = All branches
    name VARCHAR(255) NOT NULL,
    promotion_type VARCHAR(50) NOT NULL,                 -- 'percentage_discount', 'flat_discount', 'bxgy', 'combo', 'tiered_volume'
    priority INT NOT NULL DEFAULT 10,
    is_exclusive BOOLEAN NOT NULL DEFAULT FALSE,
    start_at TIMESTAMPTZ NOT NULL,
    end_at TIMESTAMPTZ NOT NULL,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 7.2 Specific Criteria and BXGY Parameters
CREATE TABLE promotion_rules (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    promotion_id UUID NOT NULL REFERENCES promotions(id) ON DELETE CASCADE,
    min_order_subtotal NUMERIC(15, 2) NOT NULL DEFAULT 0.00,
    discount_percentage NUMERIC(7, 4),
    discount_flat_amount NUMERIC(15, 2),
    max_discount_cap NUMERIC(15, 2),
    
    -- BXGY Specific Parameters
    buy_quantity INT,                                    -- 'Buy X'
    get_quantity INT,                                    -- 'Get Y'
    get_discount_percentage NUMERIC(7, 4),               -- 100% for Free, 50% for half-off
    buy_variant_id UUID REFERENCES product_variants(id),
    get_variant_id UUID REFERENCES product_variants(id),
    buy_category_id UUID REFERENCES categories(id),
    get_category_id UUID REFERENCES categories(id)
);

-- 7.3 Coupon Codes
CREATE TABLE coupons (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    promotion_id UUID NOT NULL REFERENCES promotions(id) ON DELETE CASCADE,
    code VARCHAR(50) NOT NULL,                           -- e.g. 'SAVE20'
    max_total_uses INT,                                  -- NULL = Unlimited
    max_uses_per_customer INT NOT NULL DEFAULT 1,
    current_usage_count INT NOT NULL DEFAULT 0,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(organization_id, code)
);
```

---

### Domain 8: Customers & Vendors Master (CRM)

```sql
-- 8.1 Customers (B2C & B2B Commercial Clients)
CREATE TABLE customers (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    customer_type VARCHAR(50) NOT NULL DEFAULT 'individual', -- 'individual', 'business'
    name VARCHAR(255) NOT NULL,
    phone VARCHAR(50),
    email VARCHAR(255),
    tax_id VARCHAR(50),                                  -- VAT / GST Number
    credit_limit NUMERIC(15, 2) NOT NULL DEFAULT 0.00,
    current_balance NUMERIC(15, 2) NOT NULL DEFAULT 0.00,
    payment_terms_days INT NOT NULL DEFAULT 0,           -- 0 = Cash on delivery, 30 = Net 30
    billing_address JSONB,
    shipping_address JSONB,
    is_tax_exempt BOOLEAN NOT NULL DEFAULT FALSE,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 8.2 Vendors / Suppliers
CREATE TABLE vendors (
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

-- Coupon redemption tracking (tied to customer or phone)
CREATE TABLE coupon_redemptions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    coupon_id UUID NOT NULL REFERENCES coupons(id) ON DELETE CASCADE,
    order_id UUID NOT NULL,
    customer_id UUID REFERENCES customers(id),
    customer_phone VARCHAR(50),
    discount_amount NUMERIC(15, 2) NOT NULL,
    redeemed_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
```

---

### Domain 9: B2C High-Speed Retail POS Billing Counter

```sql
-- 9.1 POS Cashier Shift Sessions
CREATE TABLE pos_sessions (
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

-- 9.1b Safe drops and one-open-shift rule (migration 000009)
CREATE TABLE pos_safe_drops (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    session_id UUID NOT NULL REFERENCES pos_sessions(id) ON DELETE CASCADE,
    amount NUMERIC(15, 2) NOT NULL CHECK (amount > 0),
    reason TEXT,
    created_by_user_id UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE UNIQUE INDEX uq_pos_sessions_one_open_per_register ON pos_sessions (register_id) WHERE status = 'open';

-- 9.2 POS Orders (Guest Customer Unrestricted: customer_id is NULLABLE)
CREATE TABLE pos_orders (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    branch_id UUID NOT NULL REFERENCES branches(id) ON DELETE RESTRICT,
    warehouse_id UUID NOT NULL REFERENCES warehouses(id) ON DELETE RESTRICT,
    session_id UUID NOT NULL REFERENCES pos_sessions(id) ON DELETE RESTRICT,
    order_number VARCHAR(100) NOT NULL,
    customer_id UUID REFERENCES customers(id),           -- NULL = Guest / Walk-In Customer!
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

-- 9.3 POS Order Line Items (with UOM conversions)
CREATE TABLE pos_order_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    pos_order_id UUID NOT NULL REFERENCES pos_orders(id) ON DELETE CASCADE,
    variant_id UUID NOT NULL REFERENCES product_variants(id) ON DELETE RESTRICT,
    uom_id UUID NOT NULL REFERENCES uoms(id) ON DELETE RESTRICT,
    uom_conversion_factor NUMERIC(15, 6) NOT NULL DEFAULT 1.0,
    quantity NUMERIC(15, 4) NOT NULL,                    -- Quantity sold in traded UOM
    base_quantity NUMERIC(15, 4) NOT NULL,               -- Quantity deducted from stock in Base UOM
    unit_price NUMERIC(15, 4) NOT NULL,
    line_discount NUMERIC(15, 2) NOT NULL DEFAULT 0.00,
    tax_amount NUMERIC(15, 2) NOT NULL DEFAULT 0.00,
    line_total NUMERIC(15, 2) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 9.4 Multi-Tender Payment Splits
CREATE TABLE pos_order_payments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    pos_order_id UUID NOT NULL REFERENCES pos_orders(id) ON DELETE CASCADE,
    payment_method VARCHAR(50) NOT NULL,                 -- 'cash', 'card', 'qr_upi', 'store_credit'
    amount NUMERIC(15, 2) NOT NULL,
    tendered_amount NUMERIC(15, 2) NOT NULL,
    reference_code VARCHAR(100),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 9.5 POS Sales Returns & Customer Refunds
CREATE TABLE pos_returns (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    branch_id UUID NOT NULL REFERENCES branches(id) ON DELETE RESTRICT,
    warehouse_id UUID NOT NULL REFERENCES warehouses(id) ON DELETE RESTRICT,
    session_id UUID NOT NULL REFERENCES pos_sessions(id) ON DELETE RESTRICT,
    return_number VARCHAR(100) NOT NULL,
    original_pos_order_id UUID REFERENCES pos_orders(id) ON DELETE SET NULL, -- NULL = Unreceipted return
    customer_id UUID REFERENCES customers(id),
    total_refund_amount NUMERIC(15, 2) NOT NULL,
    refund_method VARCHAR(50) NOT NULL,                  -- 'cash', 'card_reversal', 'store_credit', 'exchange'
    exchange_order_id UUID REFERENCES pos_orders(id),   -- Linked exchange order if cross-sale
    reason VARCHAR(100) NOT NULL,                        -- 'defective', 'wrong_size', 'customer_dissatisfaction', 'unreceipted_exchange'
    manager_auth_user_id UUID REFERENCES users(id),      -- Store manager override credentials
    journal_entry_id UUID,                              -- Linked automatic reversing journal entry
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(organization_id, return_number)
);

CREATE TABLE pos_return_items (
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
```

---

### Domain 10: B2B Commercial Sales, Invoicing & Delivery

```sql
-- 10.1 B2B Quotations / Estimates
CREATE TABLE quotations (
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

CREATE TABLE quotation_items (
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

-- 10.2 B2B Proforma Invoices (Advance payment request)
CREATE TABLE proforma_invoices (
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

-- 10.3 B2B Final Tax Invoices (Posts to Accounts Receivable and General Ledger)
CREATE TABLE invoices (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    branch_id UUID NOT NULL REFERENCES branches(id) ON DELETE RESTRICT,
    warehouse_id UUID NOT NULL REFERENCES warehouses(id) ON DELETE RESTRICT,
    proforma_id UUID REFERENCES proforma_invoices(id),
    invoice_number VARCHAR(100) NOT NULL,
    customer_id UUID NOT NULL REFERENCES customers(id) ON DELETE RESTRICT,
    payment_terms_days INT NOT NULL DEFAULT 30,          -- Net 30, Net 60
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

CREATE TABLE invoice_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    invoice_id UUID NOT NULL REFERENCES invoices(id) ON DELETE CASCADE,
    variant_id UUID NOT NULL REFERENCES product_variants(id) ON DELETE RESTRICT,
    uom_id UUID NOT NULL REFERENCES uoms(id) ON DELETE RESTRICT,
    uom_conversion_factor NUMERIC(15, 6) NOT NULL DEFAULT 1.0,
    quantity NUMERIC(15, 4) NOT NULL,
    base_quantity NUMERIC(15, 4) NOT NULL,               -- Quantity deducted from inventory in Base UOM
    unit_price NUMERIC(15, 4) NOT NULL,
    discount_amount NUMERIC(15, 2) NOT NULL DEFAULT 0.00,
    tax_amount NUMERIC(15, 2) NOT NULL DEFAULT 0.00,
    line_total NUMERIC(15, 2) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 10.4 B2B Invoice Payments (Full & Partial Payment Tracking)
CREATE TABLE invoice_payments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    invoice_id UUID NOT NULL REFERENCES invoices(id) ON DELETE CASCADE,
    payment_number VARCHAR(100) NOT NULL,
    payment_date DATE NOT NULL DEFAULT CURRENT_DATE,
    amount NUMERIC(15, 2) NOT NULL,
    payment_method VARCHAR(50) NOT NULL,                 -- 'bank_transfer', 'cheque', 'credit_card', 'cash'
    reference_code VARCHAR(100),                         -- Cheque #, UTR, Bank transaction ref
    bank_account_id UUID,                                -- General ledger bank account
    notes TEXT,
    received_by_user_id UUID REFERENCES users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(organization_id, payment_number)
);

-- 10.5 Credit Notes (Sales Returns & Price Adjustments)
CREATE TABLE credit_notes (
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

CREATE TABLE credit_note_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    credit_note_id UUID NOT NULL REFERENCES credit_notes(id) ON DELETE CASCADE,
    invoice_item_id UUID REFERENCES invoice_items(id),
    variant_id UUID NOT NULL REFERENCES product_variants(id) ON DELETE RESTRICT,
    quantity NUMERIC(15, 4) NOT NULL,
    unit_price NUMERIC(15, 4) NOT NULL,
    tax_amount NUMERIC(15, 2) NOT NULL DEFAULT 0.00,
    line_total NUMERIC(15, 2) NOT NULL,
    inventory_action VARCHAR(50) NOT NULL DEFAULT 'restock', -- 'restock', 'scrap'
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
```

---

### Domain 11: Procurement, GRN & Landed Costs

```sql
-- 11.1 Vendor Purchase Orders
CREATE TABLE purchase_orders (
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

CREATE TABLE purchase_order_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    purchase_order_id UUID NOT NULL REFERENCES purchase_orders(id) ON DELETE CASCADE,
    variant_id UUID NOT NULL REFERENCES product_variants(id) ON DELETE RESTRICT,
    uom_id UUID NOT NULL REFERENCES uoms(id) ON DELETE RESTRICT, -- Purchase UOM (Carton, Box)
    uom_conversion_factor NUMERIC(15, 6) NOT NULL DEFAULT 1.0,
    quantity_ordered NUMERIC(15, 4) NOT NULL,
    quantity_received NUMERIC(15, 4) NOT NULL DEFAULT 0.0000,
    unit_cost NUMERIC(15, 4) NOT NULL,
    line_total NUMERIC(15, 2) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 11.2 Goods Received Notes (GRN - Physical Warehouse Stock Intake)
CREATE TABLE goods_received_notes (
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

CREATE TABLE grn_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    grn_id UUID NOT NULL REFERENCES goods_received_notes(id) ON DELETE CASCADE,
    variant_id UUID NOT NULL REFERENCES product_variants(id) ON DELETE RESTRICT,
    uom_id UUID NOT NULL REFERENCES uoms(id) ON DELETE RESTRICT,
    uom_conversion_factor NUMERIC(15, 6) NOT NULL DEFAULT 1.0,
    quantity_received NUMERIC(15, 4) NOT NULL,
    base_quantity_received NUMERIC(15, 4) NOT NULL,      -- Added to inventory stock_levels in Base UOM
    batch_number VARCHAR(100),
    expiry_date DATE,
    unit_cost_final NUMERIC(15, 4) NOT NULL,             -- Includes landed cost allocation
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 11.3 Vendor Bills (Accounts Payable)
CREATE TABLE vendor_bills (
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

-- 11.4 Vendor Bill Payments (Accounts Payable Settlements)
CREATE TABLE vendor_bill_payments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    vendor_bill_id UUID NOT NULL REFERENCES vendor_bills(id) ON DELETE CASCADE,
    payment_number VARCHAR(100) NOT NULL,
    payment_date DATE NOT NULL DEFAULT CURRENT_DATE,
    amount NUMERIC(15, 2) NOT NULL,
    payment_method VARCHAR(50) NOT NULL,                 -- 'bank_wire', 'cheque', 'ach', 'corporate_card'
    reference_code VARCHAR(100),
    bank_account_id UUID,
    notes TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(organization_id, payment_number)
);

-- 11.5 Debit Notes (Purchase Returns & Vendor Adjustments)
CREATE TABLE debit_notes (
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

CREATE TABLE debit_note_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    debit_note_id UUID NOT NULL REFERENCES debit_notes(id) ON DELETE CASCADE,
    variant_id UUID NOT NULL REFERENCES product_variants(id) ON DELETE RESTRICT,
    quantity NUMERIC(15, 4) NOT NULL,
    unit_cost NUMERIC(15, 4) NOT NULL,
    tax_amount NUMERIC(15, 2) NOT NULL DEFAULT 0.00,
    line_total NUMERIC(15, 2) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
```

---

### Domain 12: Double-Entry Accounting Ledger & Financial Years

```sql
-- 12.1 Financial Years (Fiscal Calendars)
CREATE TABLE fiscal_years (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    name VARCHAR(100) NOT NULL,                          -- e.g. 'FY 2026-2027', 'Calendar Year 2026'
    code VARCHAR(20) NOT NULL,                           -- e.g. 'FY26-27', 'CY2026'
    start_date DATE NOT NULL,
    end_date DATE NOT NULL,
    status VARCHAR(50) NOT NULL DEFAULT 'upcoming',       -- 'upcoming', 'open', 'closed'
    is_current BOOLEAN NOT NULL DEFAULT FALSE,
    closed_at TIMESTAMPTZ,
    closed_by_user_id UUID REFERENCES users(id),
    closing_journal_entry_id UUID,                       -- Linked to closing journal entry
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(organization_id, code),
    CONSTRAINT chk_fy_dates CHECK (end_date > start_date)
);

-- 12.2 Monthly / Quarterly Fiscal Periods
CREATE TABLE fiscal_periods (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    fiscal_year_id UUID NOT NULL REFERENCES fiscal_years(id) ON DELETE CASCADE,
    period_number SMALLINT NOT NULL,                     -- 1 to 12 (or 13)
    name VARCHAR(50) NOT NULL,                           -- e.g. 'April 2026', 'Q1-2026'
    start_date DATE NOT NULL,
    end_date DATE NOT NULL,
    status VARCHAR(50) NOT NULL DEFAULT 'open',          -- 'open', 'locked', 'closed'
    locked_at TIMESTAMPTZ,
    locked_by_user_id UUID REFERENCES users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(fiscal_year_id, period_number)
);

-- 12.3 Chart of Accounts
CREATE TABLE accounts (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    account_number VARCHAR(50) NOT NULL,                 -- e.g. '1010', '2110', '4010'
    name VARCHAR(255) NOT NULL,
    account_type VARCHAR(50) NOT NULL,                  -- 'asset', 'liability', 'equity', 'revenue', 'expense'
    parent_account_id UUID REFERENCES accounts(id) ON DELETE RESTRICT,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(organization_id, account_number)
);

-- Complete foreign key constraint on tax_rates
ALTER TABLE tax_rates ADD CONSTRAINT fk_tax_rates_account
    FOREIGN KEY (ledger_account_id) REFERENCES accounts(id) ON DELETE SET NULL;

-- 12.4 Balanced Journal Entry Header
CREATE TABLE journal_entries (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    entry_number VARCHAR(100) NOT NULL,
    entry_date DATE NOT NULL,
    reference_type VARCHAR(50) NOT NULL,                -- 'pos_order', 'invoice', 'payment', 'inventory_valuation', 'year_end_close'
    reference_id UUID NOT NULL,
    narration TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(organization_id, entry_number)
);

-- Complete foreign key on fiscal_years for closing entry
ALTER TABLE fiscal_years ADD CONSTRAINT fk_fy_closing_entry
    FOREIGN KEY (closing_journal_entry_id) REFERENCES journal_entries(id) ON DELETE SET NULL;

-- 12.5 Balanced Journal Lines (Debits and Credits)
CREATE TABLE journal_lines (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    journal_entry_id UUID NOT NULL REFERENCES journal_entries(id) ON DELETE CASCADE,
    account_id UUID NOT NULL REFERENCES accounts(id) ON DELETE RESTRICT,
    branch_id UUID REFERENCES branches(id) ON DELETE SET NULL,
    debit NUMERIC(15, 2) NOT NULL DEFAULT 0.00,
    credit NUMERIC(15, 2) NOT NULL DEFAULT 0.00,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_debit_credit_exclusive CHECK (
        (debit > 0 AND credit = 0) OR (credit > 0 AND debit = 0)
    )
);

-- 12.6 Fiscal Year Reopen Logs (Auditor Audit Trail)
CREATE TABLE fiscal_year_reopen_logs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    fiscal_year_id UUID NOT NULL REFERENCES fiscal_years(id) ON DELETE CASCADE,
    reopened_by_user_id UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    reason TEXT NOT NULL,
    ip_address VARCHAR(50),
    reopened_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
```

---

### Domain 13: WhatsApp Cloud API Integration

```sql
-- 13.1 WhatsApp Business Accounts & Connected Phone Channels
CREATE TABLE whatsapp_channels (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    branch_id UUID REFERENCES branches(id) ON DELETE SET NULL,
    phone_number_id VARCHAR(100) NOT NULL,
    waba_id VARCHAR(100) NOT NULL,                       -- WhatsApp Business Account ID
    display_phone VARCHAR(50) NOT NULL,
    access_token TEXT NOT NULL,                           -- Encrypted system user token
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 13.2 Tracked WhatsApp Outbound and Inbound Messages
CREATE TABLE whatsapp_messages (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    branch_id UUID REFERENCES branches(id) ON DELETE SET NULL,
    direction VARCHAR(10) NOT NULL,                      -- 'outbound', 'inbound'
    recipient_phone VARCHAR(50) NOT NULL,
    sender_phone VARCHAR(50) NOT NULL,
    wa_message_id VARCHAR(255) UNIQUE,                   -- Meta message ID
    template_name VARCHAR(100),
    message_body TEXT NOT NULL,
    media_url TEXT,
    reference_type VARCHAR(50),                          -- 'pos_order', 'invoice', 'support_ticket'
    reference_id UUID,
    status VARCHAR(50) NOT NULL DEFAULT 'queued',        -- 'queued', 'sent', 'delivered', 'read', 'failed'
    error_message TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
```

---

### Domain 14: Real-Time Team Chat & Support Ticketing

```sql
-- 14.1 Internal Chat Channels (Store rooms, department rooms, transaction threads)
CREATE TABLE chat_channels (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    branch_id UUID REFERENCES branches(id) ON DELETE CASCADE,
    name VARCHAR(100),                                   -- e.g. 'Downtown Staff', NULL for DMs
    channel_type VARCHAR(50) NOT NULL,                   -- 'branch', 'department', 'direct', 'transaction'
    reference_type VARCHAR(50),                          -- 'stock_transfer', 'pos_order', 'invoice'
    reference_id UUID,
    is_private BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 14.2 Channel Members
CREATE TABLE chat_channel_members (
    channel_id UUID NOT NULL REFERENCES chat_channels(id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    joined_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    last_read_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY(channel_id, user_id)
);

-- 14.3 Real-Time Chat Messages
CREATE TABLE chat_messages (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    channel_id UUID NOT NULL REFERENCES chat_channels(id) ON DELETE CASCADE,
    sender_id UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    message_text TEXT NOT NULL,
    attachments JSONB NOT NULL DEFAULT '[]'::jsonb,       -- Photos, PDF receipts
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 14.4 Support Tickets (Internal Operational Escalations & Customer Issues)
CREATE TABLE support_tickets (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    branch_id UUID REFERENCES branches(id) ON DELETE SET NULL,
    ticket_number VARCHAR(50) NOT NULL UNIQUE,            -- e.g. 'TCK-20261015-001'
    title VARCHAR(255) NOT NULL,
    description TEXT NOT NULL,
    category VARCHAR(50) NOT NULL,                        -- 'pos_hardware', 'inventory', 'billing', 'customer'
    source VARCHAR(50) NOT NULL,                          -- 'internal_staff', 'whatsapp', 'email'
    priority VARCHAR(50) NOT NULL DEFAULT 'medium',       -- 'low', 'medium', 'high', 'urgent'
    status VARCHAR(50) NOT NULL DEFAULT 'new',            -- 'new', 'assigned', 'in_progress', 'resolved', 'closed'
    reporter_user_id UUID REFERENCES users(id),           -- If reported by internal employee
    customer_id UUID REFERENCES customers(id),            -- If customer ticket
    customer_phone VARCHAR(50),
    assigned_user_id UUID REFERENCES users(id),
    sla_due_at TIMESTAMPTZ,
    resolved_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 14.5 Ticket Comments & Internal Notes
CREATE TABLE ticket_comments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    ticket_id UUID NOT NULL REFERENCES support_tickets(id) ON DELETE CASCADE,
    author_user_id UUID REFERENCES users(id),
    comment_text TEXT NOT NULL,
    is_internal_note BOOLEAN NOT NULL DEFAULT FALSE,      -- Internal notes hidden from customer WhatsApp
    attachments JSONB NOT NULL DEFAULT '[]'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
```

---

### Domain 15: System Audit Trails & Security Logging

```sql
-- 15.1 Immutable Audit Logs (Role modifications, manager step-up overrides, voids)
CREATE TABLE audit_logs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    branch_id UUID REFERENCES branches(id) ON DELETE SET NULL,
    actor_user_id UUID REFERENCES users(id) ON DELETE SET NULL,
    action VARCHAR(100) NOT NULL,                        -- 'role_updated', 'manager_override_void', 'period_locked'
    resource_type VARCHAR(100) NOT NULL,
    resource_id UUID NOT NULL,
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    ip_address VARCHAR(50),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
```

---

### Domain 16: Dynamic System Settings & Configuration

```sql
-- 16.1 Hierarchical Dynamic System Settings
CREATE TABLE system_settings (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    branch_id UUID REFERENCES branches(id) ON DELETE CASCADE,
    register_id UUID REFERENCES registers(id) ON DELETE CASCADE,
    
    setting_key VARCHAR(100) NOT NULL,
    setting_value JSONB NOT NULL,
    data_type VARCHAR(20) NOT NULL,                      -- 'string', 'number', 'boolean', 'json', 'encrypted'
    category VARCHAR(50) NOT NULL,                       -- 'general', 'pos', 'billing', 'inventory', 'tax', 'accounting', 'hardware', 'integrations', 'security'
    
    is_secret BOOLEAN NOT NULL DEFAULT FALSE,           -- If TRUE, setting_value contains AES-256-GCM ciphertext
    is_overridable BOOLEAN NOT NULL DEFAULT TRUE,       -- If FALSE, child scopes cannot override organization setting
    
    updated_by_user_id UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    
    -- Hierarchical uniqueness guarantee
    CONSTRAINT uq_system_settings_hierarchy UNIQUE (
        organization_id, 
        COALESCE(branch_id, '00000000-0000-0000-0000-000000000000'::uuid), 
        COALESCE(register_id, '00000000-0000-0000-0000-000000000000'::uuid), 
        setting_key
    )
);

-- 16.2 Settings Change Audit Trail
CREATE TABLE settings_audit_logs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    setting_id UUID REFERENCES system_settings(id) ON DELETE SET NULL,
    setting_key VARCHAR(100) NOT NULL,
    scope_level VARCHAR(20) NOT NULL,                   -- 'organization', 'branch', 'register'
    scope_id UUID,
    
    previous_value JSONB,
    new_value JSONB,
    actor_user_id UUID REFERENCES users(id) ON DELETE SET NULL,
    ip_address VARCHAR(50),
    user_agent TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
```

---

### Domain 17: Multi-Currency & Forex (FX) Exchange Rates

```sql
-- 17.1 Supported Currencies
CREATE TABLE currencies (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    code VARCHAR(3) NOT NULL,                            -- 'USD', 'EUR', 'GBP', 'INR', 'AED', 'SAR'
    name VARCHAR(50) NOT NULL,
    symbol VARCHAR(10) NOT NULL,                         -- '$', '€', '£', '₹', 'د.إ'
    decimal_places INT NOT NULL DEFAULT 2,               -- 2 for USD/EUR, 3 for KWD/BHD, 0 for JPY
    is_base_currency BOOLEAN NOT NULL DEFAULT FALSE,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(organization_id, code)
);

-- 17.2 Spot Exchange Rate History
CREATE TABLE currency_exchange_rates (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    from_currency_id UUID NOT NULL REFERENCES currencies(id) ON DELETE RESTRICT,
    to_currency_id UUID NOT NULL REFERENCES currencies(id) ON DELETE RESTRICT,
    rate NUMERIC(15, 6) NOT NULL,                        -- e.g. 1.085000 EUR to USD
    effective_date DATE NOT NULL,
    source VARCHAR(50) NOT NULL DEFAULT 'manual',        -- 'manual', 'ecb', 'open_exchange_rates'
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(organization_id, from_currency_id, to_currency_id, effective_date)
);
```

---

### Domain 18: Fixed Assets & Depreciation Engine

```sql
-- 18.1 Fixed Asset Register
CREATE TABLE fixed_assets (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    branch_id UUID REFERENCES branches(id) ON DELETE SET NULL,
    asset_code VARCHAR(50) NOT NULL,                     -- e.g. 'AST-POS-001'
    name VARCHAR(255) NOT NULL,
    category VARCHAR(50) NOT NULL,                       -- 'pos_hardware', 'store_fixtures', 'vehicles', 'machinery'
    
    purchase_date DATE NOT NULL,
    purchase_cost NUMERIC(15, 2) NOT NULL,
    salvage_value NUMERIC(15, 2) NOT NULL DEFAULT 0.00,
    useful_life_months INT NOT NULL,                     -- e.g. 36 months (3 years)
    depreciation_method VARCHAR(20) NOT NULL DEFAULT 'straight_line', -- 'straight_line', 'declining_balance'
    
    -- Chart of Accounts Linkages
    asset_account_id UUID NOT NULL REFERENCES chart_of_accounts(id) ON DELETE RESTRICT,
    depreciation_expense_account_id UUID NOT NULL REFERENCES chart_of_accounts(id) ON DELETE RESTRICT,
    accumulated_depreciation_account_id UUID NOT NULL REFERENCES chart_of_accounts(id) ON DELETE RESTRICT,
    
    current_book_value NUMERIC(15, 2) NOT NULL,
    status VARCHAR(20) NOT NULL DEFAULT 'active',        -- 'active', 'fully_depreciated', 'disposed', 'written_off'
    disposal_date DATE,
    disposal_proceeds NUMERIC(15, 2),
    
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(organization_id, asset_code)
);

-- 18.2 Monthly Depreciation Posting Logs
CREATE TABLE asset_depreciation_entries (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    fixed_asset_id UUID NOT NULL REFERENCES fixed_assets(id) ON DELETE CASCADE,
    fiscal_year_id UUID NOT NULL REFERENCES fiscal_years(id) ON DELETE RESTRICT,
    period_month INT NOT NULL,                           -- 1 to 12
    depreciation_date DATE NOT NULL,
    
    depreciation_amount NUMERIC(15, 2) NOT NULL,
    accumulated_depreciation_to_date NUMERIC(15, 2) NOT NULL,
    ending_book_value NUMERIC(15, 2) NOT NULL,
    
    journal_entry_id UUID REFERENCES journal_entries(id) ON DELETE RESTRICT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(fixed_asset_id, fiscal_year_id, period_month)
);
```

---

### Domain 19: Offline POS Sync & Reconciliation Logs

```sql
-- 19.1 Offline POS Sync Batches and Ingestion Logs
CREATE TABLE pos_offline_sync_logs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    branch_id UUID NOT NULL REFERENCES branches(id) ON DELETE CASCADE,
    register_id UUID NOT NULL REFERENCES registers(id) ON DELETE CASCADE,
    
    sync_id UUID NOT NULL,                               -- Client-generated UUID (Idempotency Key)
    offline_receipt_number VARCHAR(100) NOT NULL,
    pos_order_id UUID REFERENCES pos_orders(id) ON DELETE SET NULL,
    
    client_created_at TIMESTAMPTZ NOT NULL,
    synced_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    
    status VARCHAR(20) NOT NULL DEFAULT 'success',       -- 'success', 'variance_logged', 'overdraft_flagged'
    inventory_variance_qty NUMERIC(15, 4) DEFAULT 0.0000,
    variance_reason TEXT,
    resolved_by_user_id UUID REFERENCES users(id) ON DELETE SET NULL,
    
    UNIQUE(organization_id, sync_id)
);
```

---

## 4. Performance Indexes Strategy

To guarantee lightning-fast barcode lookups ($<10\text{ms}$), immediate POS checkout writes, and tenant isolation:

```sql
-- 1. Barcode Scanner Wedge Lookup Index
CREATE INDEX idx_barcodes_lookup ON barcodes (organization_id, barcode);

-- 2. SKU and Product Variant Index
CREATE INDEX idx_product_variants_sku ON product_variants (organization_id, sku);
CREATE INDEX idx_product_variants_product ON product_variants (product_id);

-- 3. Inventory Stock Level Index (Critical for POS SELECT ... FOR UPDATE)
CREATE INDEX idx_stock_levels_wh_variant ON stock_levels (warehouse_id, variant_id);

-- 4. Stock Ledger Entries Time-Series Index
CREATE INDEX idx_stock_ledger_history ON stock_ledger_entries (warehouse_id, variant_id, created_at DESC);

-- 5. Dynamic RBAC Lookup Index
CREATE INDEX idx_user_roles_lookup ON user_roles (organization_id, user_id, branch_id);

-- 6. POS Order Date & Cashier Session Index
CREATE INDEX idx_pos_orders_session ON pos_orders (session_id);
CREATE INDEX idx_pos_orders_created ON pos_orders (organization_id, branch_id, created_at DESC);

-- 7. B2B Invoices Customer & Due Date Index
CREATE INDEX idx_invoices_customer ON invoices (customer_id, status);
CREATE INDEX idx_invoices_due_date ON invoices (organization_id, due_date) WHERE status = 'issued';

-- 8. General Ledger Journal Lines Account Index
CREATE INDEX idx_journal_lines_account ON journal_lines (account_id, created_at DESC);
CREATE INDEX idx_journal_entries_date ON journal_entries (organization_id, entry_date);

-- 9. Real-Time Chat Message Channel Index
CREATE INDEX idx_chat_messages_channel ON chat_messages (channel_id, created_at ASC);

-- 10. Support Tickets Queue & Status Index
CREATE INDEX idx_support_tickets_status ON support_tickets (organization_id, status, priority);

-- 11. Dynamic System Settings Lookup Index
CREATE INDEX idx_system_settings_lookup ON system_settings (organization_id, branch_id, register_id, setting_key);
CREATE INDEX idx_system_settings_category ON system_settings (organization_id, category);

-- 12. Authentication & User Sessions Performance Index
CREATE INDEX idx_user_sessions_lookup ON user_sessions (user_id, is_active);
CREATE INDEX idx_password_resets_token ON password_resets (token_hash, expires_at);
CREATE INDEX idx_auth_logs_security ON auth_logs (organization_id, user_id, created_at DESC);
CREATE INDEX idx_auth_logs_ip ON auth_logs (ip_address, created_at DESC);

-- 13. POS Returns & Refund Search Index
CREATE INDEX idx_pos_returns_order ON pos_returns (original_pos_order_id);
CREATE INDEX idx_pos_returns_created ON pos_returns (organization_id, branch_id, created_at DESC);

-- 14. B2B Payments & Debit Notes Index
CREATE INDEX idx_invoice_payments_invoice ON invoice_payments (invoice_id, payment_date DESC);
CREATE INDEX idx_vendor_bill_payments_bill ON vendor_bill_payments (vendor_bill_id, payment_date DESC);
CREATE INDEX idx_debit_notes_bill ON debit_notes (vendor_bill_id);

-- 15. Multi-Currency Exchange Rates Index
CREATE INDEX idx_fx_rates_lookup ON currency_exchange_rates (organization_id, from_currency_id, to_currency_id, effective_date DESC);

-- 16. Fixed Assets & Depreciation Index
CREATE INDEX idx_fixed_assets_status ON fixed_assets (organization_id, status);
CREATE INDEX idx_asset_deprec_asset ON asset_depreciation_entries (fixed_asset_id, depreciation_date DESC);

-- 17. Offline POS Sync Logs Index
CREATE INDEX idx_pos_offline_sync ON pos_offline_sync_logs (organization_id, register_id, synced_at DESC);
```

---

## 5. Concurrency & Stock Locking Implementation

During high-speed cashier checkouts:

```sql
-- Inside a database transaction (Isolation Level: READ COMMITTED / SERIALIZABLE):
SELECT quantity_on_hand, quantity_reserved 
FROM stock_levels 
WHERE warehouse_id = $1 AND variant_id = $2 
FOR UPDATE;

-- Atomic deduction:
UPDATE stock_levels 
SET quantity_on_hand = quantity_on_hand - $3,
    updated_at = NOW()
WHERE warehouse_id = $1 AND variant_id = $2;
```

If `quantity_on_hand - $3 < 0` and the organization configuration prohibits negative stock, the transaction immediately rolls back with domain error `ErrInsufficientStock`.

---

## Migration & Chart-of-Accounts Notes (2026-11-28)

- `000008_standardize_chart_of_accounts`: aligns every organization with the standard chart (see below). Idempotent; renames only where the old name matches exactly, adds missing accounts, and deactivates the legacy onboarding accounts `1030`/`2020` only when they have no journal lines. `down` is intentionally a no-op.
- `000009_pos_safe_drops`: adds `pos_safe_drops`, a partial unique index allowing one open `pos_sessions` row per register, and lookup indexes for POS orders.
- **Standard chart** (single source: `backend/internal/accounting/chart.go`; mirrored in `seeds/02_essential_seed.sql`): `1010` Cash, `1020` Bank, `1200` Accounts Receivable, `1300` Inventory, `1590` Accumulated Depreciation, `2010` Accounts Payable, `2110` Sales Tax Payable, `3010` Owner Capital, `3020` Retained Earnings, `4010` POS Revenue, `4020` B2B Revenue, `4080` Realized FX Gain, `5010` COGS, `6010` Rent, `6020` Utilities, `6040` Realized FX Loss, `6050` Depreciation Expense. Other account numbers quoted elsewhere in these docs (for example `1030`, `1040`, `1210`, `2020`) are historical and are not in the chart.

