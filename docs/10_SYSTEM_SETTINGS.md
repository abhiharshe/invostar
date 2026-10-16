# ⚙️ Invostar — Dynamic System Settings & Configuration Architecture

This document specifies the dynamic settings engine, installation bootstrap parameters, hierarchical inheritance cascade, and runtime business logic configuration for **Invostar**.

---

## 1. Product Philosophy: Commercial Packaged Architecture

As a commercial, packaged ERP and Point of Sale solution sold for self-hosted deployment, enterprise private cloud, or multi-tenant SaaS, Invostar strictly separates **installation-time infrastructure parameters** from **runtime business settings**:

```mermaid
graph TD
    subgraph InstallationBootstrap ["1. Installation & Infrastructure Bootstrap (Static)"]
        Env[".env / Deployment Manifests"]
        DBConn["Database Connection (DATABASE_URL)"]
        RedisConn["Redis Broker Connection (REDIS_URL)"]
        AppKey["Master Encryption Secret (APP_KEY - AES-256)"]
        LicenseKey["Commercial License / Instance ID"]
        PortDomain["HTTP/gRPC Ports & Public Base URL"]
    end

    subgraph DynamicEngine ["2. Dynamic Business Configuration Engine (Runtime Forms)"]
        AdminUI["Back-Office Administration Settings UI"]
        DBStore[("PostgreSQL 16+ (system_settings Table)")]
        RedisCache[("Redis L2 Cache + Pub/Sub Invalidation")]
        L1Cache["In-Memory L1 Cache in Microservices"]
    end

    subgraph RuntimeConsumers ["3. Dynamic Runtime Consumers (Zero Restart Required)"]
        POSClient["POS Billing Counter & Cashier Hardware"]
        BillingEngine["B2B Invoicing & Numbering Sequences"]
        StockEngine["Inventory Valuation & Negative Stock Locks"]
        LedgerEngine["Double-Entry Account Mappings"]
        CommsEngine["WhatsApp Cloud API & Hardware Printers"]
    end

    Env --> DBConn & RedisConn & AppKey & LicenseKey & PortDomain
    AdminUI -->|Saves Form| DBStore
    DBStore -->|Triggers Invalidation| RedisCache
    RedisCache -->|Pub/Sub Event| L1Cache
    L1Cache --> POSClient & BillingEngine & StockEngine & LedgerEngine & CommsEngine
```

### The Invariant Rules:
1. **Zero-Code Configuration for Business Logic:** No business logic, operational behavior, numbering format, or cashier policy is hardcoded in source code or static environment variables.
2. **Form-Driven Customization:** Every business rule is managed dynamically through administrative UI forms and validated against strict typed schemas.
3. **Hot Configuration (Zero Service Restarts):** Modifying any business setting takes effect immediately across all active POS terminals, background workers, and microservice nodes via real-time cache invalidation.
4. **Static Installation Scoping:** Only infrastructure bootstrap parameters (database strings, Redis URLs, master encryption keys, and ports) are configured at installation time.

---

## 2. Hierarchical Scope & Resolution Cascade

Settings operate on a 4-tier inheritance hierarchy, allowing parent configurations to provide defaults while child locations or terminals customize specific behavior:

```
Level 1: System Built-In Defaults (Hardcoded Fallback)
   ↓
Level 2: Organization / Tenant Level (Company-Wide Policies)
   ↓
Level 3: Branch / Store Level (Branch Overrides)
   ↓
Level 4: POS Register / Device Level (Hardware & Terminal Overrides)
```

### Resolution Flow:
When a service or UI component requests a setting value (e.g., `pos.auto_print_receipt`):
```go
// Resolution precedence:
func (s *SettingsService) Get(ctx context.Context, orgID uuid.UUID, branchID *uuid.UUID, registerID *uuid.UUID, key string) (SettingValue, error) {
    // 1. Check Register-level override (if registerID != nil)
    if registerID != nil {
        if val, ok := s.lookup(ctx, orgID, branchID, registerID, key); ok {
            return val, nil
        }
    }
    // 2. Check Branch-level override (if branchID != nil)
    if branchID != nil {
        if val, ok := s.lookup(ctx, orgID, branchID, nil, key); ok {
            return val, nil
        }
    }
    // 3. Check Organization-level setting
    if val, ok := s.lookup(ctx, orgID, nil, nil, key); ok {
        return val, nil
    }
    // 4. Fallback to System Built-in Default
    return s.registry.GetDefault(key), nil
}
```

---

## 3. Dynamic Settings Taxonomy & Form Specifications

All dynamic settings are organized into clear administrative forms within the Invostar Back-Office:

### 3.1 Form 1: General & Localization (`general.*`)
| Setting Key | Data Type | Default | Description | Scope |
| :--- | :---: | :---: | :--- | :---: |
| `general.company_name` | String | `"Invostar Enterprise"` | Registered legal business name | Org |
| `general.trade_name` | String | `"Invostar Store"` | Customer-facing trade / brand name | Org / Branch |
| `general.tax_id` | String | `""` | Tax identification number (VAT / GSTIN / TIN) | Org / Branch |
| `general.default_currency` | String | `"USD"` | ISO 4217 3-letter currency code | Org |
| `general.currency_symbol` | String | `"$"` | Symbol displayed in UI and printed slips | Org |
| `general.currency_symbol_position` | Enum | `"prefix"` | `"prefix"` ($100) or `"suffix"` (100 €) | Org |
| `general.decimal_places_currency` | Integer | `2` | Currency decimal precision (2 or 4) | Org |
| `general.decimal_places_quantity` | Integer | `2` | Quantity decimal precision (0, 2, or 4) | Org |
| `general.timezone` | String | `"UTC"` | IANA Timezone (e.g. `"America/New_York"`, `"Asia/Kolkata"`) | Org / Branch |
| `general.date_format` | Enum | `"YYYY-MM-DD"` | `"YYYY-MM-DD"`, `"DD/MM/YYYY"`, or `"MM/DD/YYYY"` | Org |
| `general.time_format` | Enum | `"24h"` | `"12h"` (AM/PM) or `"24h"` | Org |
| `general.logo_url` | String | `"/images/logo.png"` | Organization branding logo for screens and headers | Org / Branch |

---

### 3.2 Form 2: POS Billing & Cashier Ergonomics (`pos.*`)
| Setting Key | Data Type | Default | Description | Scope |
| :--- | :---: | :---: | :--- | :---: |
| `pos.allow_negative_stock` | Boolean | `false` | Allow checkout if stock on hand is $\le 0$ | Org / Branch |
| `pos.auto_print_receipt` | Boolean | `true` | Automatically trigger print upon payment | Branch / Register |
| `pos.auto_open_cash_drawer` | Boolean | `true` | Send ESC/POS drawer kick pulse on cash tender | Branch / Register |
| `pos.default_customer_mode` | Enum | `"guest_walk_in"` | `"guest_walk_in"`, `"prompt"`, or `"mandatory"` | Org / Branch |
| `pos.quick_cash_denominations` | JSON Array | `[10, 20, 50, 100, 500]` | Preset quick cash buttons in tender modal | Org / Branch |
| `pos.max_cart_parks` | Integer | `5` | Maximum parked / held carts per terminal | Org / Register |
| `pos.scanner_burst_threshold_ms` | Integer | `40` | Keystroke arrival speed threshold for hardware barcode scanner | Register |
| `pos.scanner_auto_submit_enter` | Boolean | `true` | Automatically add scanned barcode to cart on `Enter` | Register |
| `pos.receipt_paper_width` | Enum | `"80mm"` | `"80mm"` (48 columns) or `"58mm"` (32 columns) | Register |
| `pos.receipt_header_text` | String | `"Thank you for shopping with us!"` | Custom header printed on thermal slips | Branch / Register |
| `pos.receipt_footer_text` | String | `"Items once sold can be exchanged in 7 days"` | Return policy / footer notice | Branch / Register |
| `pos.display_barcode_on_receipt` | Boolean | `true` | Print order barcode / QR code at receipt bottom | Register |
| `pos.sound_effects_enabled` | Boolean | `true` | Audio beeps for successful scan, error, payment | Register |

---

### 3.3 Form 3: Cashier Controls & Fraud Prevention (`pos.security.*`)
| Setting Key | Data Type | Default | Description | Scope |
| :--- | :---: | :---: | :--- | :---: |
| `pos.security.require_manager_for_void` | Boolean | `true` | Step-up PIN required to void cart or items | Org / Branch |
| `pos.security.require_manager_for_price_override` | Boolean | `true` | Step-up PIN required to edit selling price | Org / Branch |
| `pos.security.manager_discount_threshold_pct` | Decimal | `10.0` | Discounts above this % require manager PIN | Org / Branch |
| `pos.security.require_manager_for_no_sale_drawer` | Boolean | `true` | Step-up PIN required to open drawer without sale | Org / Branch |
| `pos.security.step_up_token_ttl_seconds` | Integer | `120` | Lifetime of manager authorization token | Org |
| `pos.security.cashier_idle_lock_seconds` | Integer | `300` | Lock register screen after idle period (0 to disable) | Register |
| `pos.security.max_failed_pin_attempts` | Integer | `3` | Lock register after consecutive invalid PINs | Register |

---

### 3.4 Form 4: Sales, Invoicing & Numbering Sequences (`billing.*`)
| Setting Key | Data Type | Default | Description | Scope |
| :--- | :---: | :---: | :--- | :---: |
| `billing.quotation_sequence_pattern` | String | `"QT/{YYYY}/{SEQ:5}"` | Dynamic numbering pattern for estimates | Org / Branch |
| `billing.proforma_sequence_pattern` | String | `"PI/{YYYY}/{SEQ:5}"` | Dynamic numbering pattern for proformas | Org / Branch |
| `billing.invoice_sequence_pattern` | String | `"INV/{FY}/{BRANCH}/{SEQ:6}"` | Dynamic pattern for B2B tax invoices | Org / Branch |
| `billing.pos_order_sequence_pattern` | String | `"POS/{BRANCH}/{REG}/{SEQ:6}"` | Dynamic pattern for POS receipts | Branch / Register |
| `billing.challan_sequence_pattern` | String | `"DC/{YYYY}/{SEQ:5}"` | Numbering pattern for Delivery Challans | Org / Branch |
| `billing.credit_note_sequence_pattern` | String | `"CN/{YYYY}/{SEQ:5}"` | Numbering pattern for Credit Notes | Org / Branch |
| `billing.default_payment_terms_days` | Integer | `30` | Default credit term for new B2B accounts | Org |
| `billing.quotation_validity_days` | Integer | `30` | Days before quotation auto-expires | Org |
| `billing.enable_delivery_challan` | Boolean | `true` | Require delivery challan before dispatch | Org |
| `billing.invoice_terms_and_conditions` | Text | `"Payment due within terms. Goods remain property of seller until paid."` | Text printed on B2B invoices | Org / Branch |
| `billing.bank_details_payload` | JSON | `{}` | Bank account, IBAN, Swift code for B2B PDF | Org / Branch |

---

### 3.5 Form 5: Multi-Warehouse & Inventory Controls (`inventory.*`)
| Setting Key | Data Type | Default | Description | Scope |
| :--- | :---: | :---: | :--- | :---: |
| `inventory.costing_method` | Enum | `"weighted_average_cost"` | `"weighted_average_cost"` or `"fifo"` | Org |
| `inventory.default_low_stock_threshold` | Decimal | `10.0` | Default alert threshold for new variants | Org / Branch |
| `inventory.transit_variance_tolerance_pct` | Decimal | `0.0` | Discrepancy % before supervisor approval | Org |
| `inventory.auto_replenishment_trigger` | Boolean | `false` | Auto-generate draft PO on low stock | Org / Branch |
| `inventory.default_damage_warehouse_id` | UUID | `null` | Warehouse destination for damaged stock | Org / Branch |
| `inventory.allow_inter_branch_transfers` | Boolean | `true` | Allow branches to request direct transfers | Org |

---

### 3.6 Form 6: Multi-Tax Engine Controls (`tax.*`)
| Setting Key | Data Type | Default | Description | Scope |
| :--- | :---: | :---: | :--- | :---: |
| `tax.pricing_mode` | Enum | `"exclusive"` | Item prices entered as `"exclusive"` or `"inclusive"` | Org |
| `tax.rounding_strategy` | Enum | `"round_per_line_half_up"` | `"round_per_line_half_up"`, `"round_invoice_total"`, `"round_to_nearest_five_cents"` | Org |
| `tax.default_tax_category_id` | UUID | `null` | Default tax category assigned to new items | Org |
| `tax.display_tax_breakdown_on_receipt` | Boolean | `true` | Print separate CGST/SGST/VAT components on slip | Org / Branch |
| `tax.enable_compound_taxes` | Boolean | `false` | Support compounding tax rules | Org |

---

### 3.7 Form 7: Double-Entry Accounting Ledger Mappings (`accounting.*`)
| Setting Key | Data Type | Default | Description | Scope |
| :--- | :---: | :---: | :--- | :---: |
| `accounting.auto_post_journal_entries` | Boolean | `true` | Post balanced entries immediately on transaction | Org |
| `accounting.default_cash_account_id` | UUID | `null` | System Account: Cash on Hand (`1010`) | Org / Branch |
| `accounting.default_bank_account_id` | UUID | `null` | System Account: Bank Clearing (`1020`) | Org / Branch |
| `accounting.default_ar_account_id` | UUID | `null` | System Account: Accounts Receivable (`1030`) | Org |
| `accounting.default_inventory_asset_account_id` | UUID | `null` | System Account: Inventory Asset (`1040`) | Org |
| `accounting.default_ap_account_id` | UUID | `null` | System Account: Accounts Payable (`2010`) | Org |
| `accounting.default_tax_payable_account_id` | UUID | `null` | System Account: Tax Output Payable (`2020`) | Org |
| `accounting.default_retained_earnings_account_id` | UUID | `null` | System Account: Retained Earnings (`3020`) | Org |
| `accounting.default_sales_revenue_account_id` | UUID | `null` | System Account: POS & Invoiced Revenue (`4010`) | Org |
| `accounting.default_sales_discount_account_id` | UUID | `null` | System Account: Sales Discounts (`4020`) | Org |
| `accounting.default_cogs_account_id` | UUID | `null` | System Account: Cost of Goods Sold (`5010`) | Org |
| `accounting.default_inventory_shrinkage_account_id` | UUID | `null` | System Account: Stock Damage/Shrinkage (`5020`) | Org |
| `accounting.default_rounding_variance_account_id` | UUID | `null` | System Account: Cash Over / Short (`6030`) | Org |

---

### 3.8 Form 8: Hardware & Peripherals (`hardware.*`)
Configured specifically per **POS Register Terminal**:
| Setting Key | Data Type | Default | Description | Scope |
| :--- | :---: | :---: | :--- | :---: |
| `hardware.printer_connection_type` | Enum | `"web_print"` | `"esc_pos_network"`, `"esc_pos_usb_raw"`, `"esc_pos_bluetooth"`, `"web_print"` | Register |
| `hardware.printer_network_host` | String | `""` | LAN IP or Hostname (e.g. `192.168.1.150`) | Register |
| `hardware.printer_network_port` | Integer | `9100` | Port for Network ESC/POS thermal printers | Register |
| `hardware.printer_encoding` | Enum | `"CP437"` | Character code page (`"CP437"`, `"CP850"`, `"UTF-8"`) | Register |
| `hardware.cash_drawer_pulse_command` | String | `"27,112,0,25,250"` | Decimal byte sequence for ESC/POS drawer kick | Register |
| `hardware.barcode_label_printer_type` | Enum | `"tsc_tspl"` | Label printer protocol (`"tsc_tspl"`, `"zebra_zpl"`) | Register |
| `hardware.customer_facing_display_enabled` | Boolean | `false` | Enable secondary screen / pole display | Register |
| `hardware.customer_facing_display_url` | String | `"/pos/cfd"` | URL rendered on secondary HDMI monitor | Register |

---

### 3.9 Form 9: Integrations & Encrypted Secrets (`integrations.*`)
Values marked **Encrypted** are protected using AES-256-GCM column encryption at rest:
| Setting Key | Data Type | Is Secret? | Description | Scope |
| :--- | :---: | :---: | :--- | :---: |
| `integrations.whatsapp_enabled` | Boolean | No | Enable automated WhatsApp notifications | Org |
| `integrations.whatsapp_phone_number_id` | String | No | Meta WhatsApp Cloud API Phone Number ID | Org |
| `integrations.whatsapp_waba_id` | String | No | Meta WhatsApp Business Account ID | Org |
| `integrations.whatsapp_system_user_token` | Encrypted | **Yes** | Permanent Meta System User Bearer Token | Org |
| `integrations.whatsapp_auto_send_pos_receipt` | Boolean | No | Send e-receipt on customer phone match | Org / Branch |
| `integrations.whatsapp_auto_send_b2b_invoice` | Boolean | No | Send PDF invoice upon issuance | Org |
| `integrations.smtp_host` | String | No | Outbound Mail Server Host | Org |
| `integrations.smtp_port` | Integer | No | SMTP Port (587 / 465 / 25) | Org |
| `integrations.smtp_username` | String | No | SMTP Login Username | Org |
| `integrations.smtp_password` | Encrypted | **Yes** | SMTP Account Password | Org |
| `integrations.smtp_encryption` | Enum | No | `"STARTTLS"`, `"TLS"`, or `"none"` | Org |
| `integrations.payment_terminal_provider` | Enum | No | `"stripe_terminal"`, `"square_pos"`, `"wise_pos"` | Branch / Register |
| `integrations.payment_terminal_api_key` | Encrypted | **Yes** | Merchant API Key for Card Terminal | Branch / Register |

---

### 3.10 Form 10: Enterprise Security, Sessions & Rate Limiting (`security.*`)
| Setting Key | Data Type | Default | Description | Scope |
| :--- | :---: | :---: | :--- | :---: |
| `security.max_failed_login_attempts` | Integer | `5` | Failed attempts before account lockout | Org |
| `security.lockout_duration_minutes` | Integer | `15` | Duration of temporary account lock | Org |
| `security.password_min_length` | Integer | `10` | Minimum character length for user passwords | Org |
| `security.password_require_mixed_case` | Boolean | `true` | Require both uppercase and lowercase letters | Org |
| `security.password_require_digits` | Boolean | `true` | Require at least 1 numeric digit | Org |
| `security.password_require_symbols` | Boolean | `true` | Require at least 1 special character | Org |
| `security.password_zxcvbn_min_score` | Integer | `3` | Minimum entropy score (0 to 4) | Org |
| `security.password_check_pwned_blacklist` | Boolean | `true` | Check against 100k breached password list | Org |
| `security.password_reset_token_ttl_minutes` | Integer | `15` | Lifetime of single-use password reset token | Org |
| `security.single_session_enforcement` | Boolean | `true` | Revoke older sessions upon new device login | Org / Role |
| `security.session_idle_timeout_minutes` | Integer | `60` | Web session idle screen lock period | Org / Branch |
| `security.mfa_enforced_for_admins` | Boolean | `true` | Mandatory TOTP 2FA for Admin & Accounting | Org |
| `security.rate_limit_gateway_per_min` | Integer | `1000` | Ingress API Gateway requests per minute per IP | Org |
| `security.rate_limit_auth_per_min` | Integer | `5` | Login & reset endpoint requests per minute | Org |
| `security.rate_limit_pos_per_min` | Integer | `300` | High-throughput burst quota per POS terminal | Branch / Register |

---

## 4. Relational Database Schema & Data Integrity

The settings subsystem uses a typed, hierarchical schema supporting granular scoping, JSON validation, and encryption:

```sql
-- Dynamic System Settings Table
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

-- Settings Change Audit Trail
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

-- Performance Indexes
CREATE INDEX idx_system_settings_lookup 
ON system_settings (organization_id, branch_id, register_id, setting_key);

CREATE INDEX idx_system_settings_category 
ON system_settings (organization_id, category);
```

---

## 5. Multi-Tier Caching & Real-Time Event Invalidation

To ensure zero database query overhead during high-speed barcode scanning and checkout:

```
[POS UI / Microservice]
        │
        ├── 1. In-Memory L1 Cache (sync.Map in Go process, 0ms)
        │       └─ HIT: Return value immediately
        │
        └── 2. Redis L2 Cache (Shared Redis key, <1ms)
                └─ HIT: Populate L1 and return
                │
                └── 3. PostgreSQL Database (Master Source of Truth)
                        └─ Query, Populate L2 and L1, return
```

### Invalidation Mechanics (Pub/Sub):
When an administrator saves a configuration form:
1. `org-service` writes the updated value to `system_settings` and logs to `settings_audit_logs`.
2. `org-service` invalidates Redis key: `settings:{org_id}:{branch_id}:{register_id}`.
3. `org-service` publishes an event to Redis Pub/Sub:
   ```json
   {
       "event": "settings.invalidated",
       "organization_id": "9b1deb4d-3b7d-4bad-9bdd-2b0d7b3dcb6d",
       "branch_id": "...",
       "register_id": "...",
       "key": "pos.allow_negative_stock"
   }
   ```
4. All running Go microservices subscribe to `settings.invalidated` and immediately purge the key from their local L1 memory cache.
5. The Nuxt 3 frontend receives the WebSocket broadcast, triggering a reactive update in the Pinia `useSettingsStore()`.

---

## 6. Frontend Administration UI Layout

The administration settings are grouped in Nuxt 3 under `/admin/settings/`:

```
/admin/settings/
├── general           # Company details, currency, timezone, date formats, branding
├── pos               # Negative stock, receipt auto-print, cash drawer, quick-cash presets
├── pos/peripherals   # Register-specific printer IP, paper width, scanner settings
├── billing           # Sequence patterns (INV/{FY}/...), terms, bank details
├── inventory         # Valuation method (WAC/FIFO), low stock alerts, transit tolerance
├── tax               # Tax pricing mode (inclusive/exclusive), rounding algorithms
├── accounting        # System chart of accounts mapping matrix
├── whatsapp          # Meta Cloud API credentials, auto-dispatch triggers
└── security          # Login attempt lockout, password policies, single session, rate limits
```

Every form field includes:
* **Current Effective Value:** Displays whether the setting is inherited from the Organization or overridden locally.
* **Inheritance Toggle:** One-click *"Reset to Organization Default"*.
* **Permission Guard:** Protected via dynamic RBAC (e.g. `settings:pos:edit`, `settings:accounting:edit`).
* **Masked Sensitive Fields:** API keys and passwords displayed as `••••••••••••` with a secure *"Reveal / Update"* modal.

---

## 7. Go Implementation Pattern

```go
package settings

import (
    "context"
    "encoding/json"
    "fmt"
    "github.com/google/uuid"
)

// Resolver handles hierarchical resolution and typed decoding
type Resolver struct {
    repo     Repository
    cache    Cache
    notifier Notifier
}

func (r *Resolver) GetBool(ctx context.Context, orgID uuid.UUID, branchID, registerID *uuid.UUID, key string) (bool, error) {
    val, err := r.resolve(ctx, orgID, branchID, registerID, key)
    if err != nil {
        return false, err
    }
    var b bool
    if err := json.Unmarshal(val, &b); err != nil {
        return false, fmt.Errorf("decoding setting %s as bool: %w", key, err)
    }
    return b, nil
}

func (r *Resolver) GetString(ctx context.Context, orgID uuid.UUID, branchID, registerID *uuid.UUID, key string) (string, error) {
    val, err := r.resolve(ctx, orgID, branchID, registerID, key)
    if err != nil {
        return "", err
    }
    var s string
    if err := json.Unmarshal(val, &s); err != nil {
        return "", fmt.Errorf("decoding setting %s as string: %w", key, err)
    }
    return s, nil
}
```

