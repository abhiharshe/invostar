# 🚀 Invostar — Database Seeder, Onboarding & Reset Specification

This document details the first-time onboarding wizard, system seeders, demo data generators, and database reset mechanisms for **Invostar**.

---

## 1. Onboarding Architecture & Lifecycle

When Invostar is deployed for the first time, the database is in an uninitialized state. The application provides two onboarding pathways:
1. **Interactive Web Onboarding Wizard:** For non-technical administrators configuring an organization via browser.
2. **CLI & Automated Seeders:** For DevOps, automated CI/CD pipelines, Docker initializations, and local development.

```mermaid
stateDiagram-v2
    [*] --> Uninitialized : Fresh Database Migration
    Uninitialized --> OnboardingWizard : Admin opens Web UI
    Uninitialized --> CLISeed : make seed-essential / Docker Init
    
    state OnboardingWizard {
        Step1_Company : 1. Company Profile & Currency
        Step2_Tax : 2. Tax Jurisdiction (VAT/GST/Sales)
        Step3_Location : 3. First Store & Warehouse
        Step4_COA : 4. Chart of Accounts Template
        Step5_UOM : 5. Standard Units of Measurement
        Step6_Admin : 6. Master SuperAdmin Credentials
        
        Step1_Company --> Step2_Tax
        Step2_Tax --> Step3_Location
        Step3_Location --> Step4_COA
        Step4_COA --> Step5_UOM
        Step5_UOM --> Step6_Admin
    }
    
    OnboardingWizard --> ActiveProduction : Setup Finalized
    CLISeed --> ActiveProduction : Automated Setup
    
    ActiveProduction --> DatabaseReset : Admin / Dev Reset Triggered
    DatabaseReset --> ActiveProduction : Reset to Clean Defaults
```

---

## 2. Seed Data Taxonomy

Invostar categorizes seeds into **three distinct tiers**:

| Seed Tier | Command | Purpose | Production Safe? |
| :--- | :--- | :--- | :--- |
| **Tier 1: Master System Seeds** | `make seed-system` | Core immutable permissions registry, system roles, standard UOM categories, and system tax templates. | **Yes** (Required for app to boot) |
| **Tier 2: Essential Onboarding Seeds** | `make seed-essential` | Creates Organization, primary Branch, Warehouse, POS Register, Chart of Accounts, and SuperAdmin user. | **Yes** (Initial setup only) |
| **Tier 3: Demo Retail Catalog** | `make seed-demo` | Seeds sample product variants, barcodes, UOM conversions, promotions, sample customers, suppliers, and historical POS orders. | **No** (Strictly for development / demo) |

---

## 3. Detailed Seed Contents

### 3.1 Tier 1: Master System Seeds
- **Master Permission Registry:** 40+ fine-grained permissions (`pos:cart:discount`, `inventory:transfer:approve`, `accounting:journal:post`, `tickets:manage`, `whatsapp:send`).
- **Standard UOM Categories & Units:**
  - `Count / Quantity`: Piece (pcs), Dozen (doz), Box (bx), Pack (pk), Carton (ctn).
  - `Weight`: Gram (g), Kilogram (kg), Ton (t), Pound (lb), Ounce (oz).
  - `Volume`: Milliliter (ml), Liter (L), Gallon (gal).
  - `Length`: Centimeter (cm), Meter (m), Foot (ft), Inch (in).
- **Default Chart of Accounts Blueprints:**
  - Standard Retail / POS Template.
  - Wholesale / B2B Commercial Template.
- **Tax Jurisdiction Templates:**
  - Standard Flat VAT (5%, 10%, 15%, 20%).
  - Indian GST (Intra-state CGST+SGST, Inter-state IGST).
  - US/Canada Multi-Level Sales Tax.

### 3.2 Tier 2: Essential Organization Seeds (Onboarding)
- **Organization:** `Invostar Commercial Group`
- **Default Currency:** `USD` (or configured via wizard)
- **Primary Store:** `Downtown Flagship Store (Code: STORE-01)`
- **Primary Warehouse:** `Main Distribution Warehouse (Code: WH-MAIN)`
- **First POS Register:** `Terminal 01 (Code: REG-01)`
- **Dynamic Roles:** `Organization Owner`, `Store Manager`, `Cashier`, `Warehouse Supervisor`, `Staff Accountant`.
- **Master Admin User:** `admin@invostar.local` / `Invostar@2026`
- **Default Dynamic Settings (`system_settings`):** Seeds baseline defaults for currency formatting, negative stock prevention, auto-print receipts, sequence numbering patterns (`INV/{FY}/...`), and Chart of Accounts system mappings (see [10_SYSTEM_SETTINGS.md](./10_SYSTEM_SETTINGS.md)).

### 3.3 Tier 3: Demo Retail Catalog Seeds
- **Categories:** Apparel, Beverages, Electronics, Groceries.
- **Products with Multi-UOM:**
  - *Product:* "Organic Arabica Coffee 500g" (Base: Bag, Purchase: Box of 10 Bags, Carton of 40 Bags).
  - *Product:* "Classic Cotton Crewneck T-Shirt" (Sizes: S, M, L, XL; Barcodes: `890103001245`–`48`).
  - *Product:* "Slim Denim Jeans 32" (Barcode: `890204005678`).
- **Promotions:** "Buy 2 T-Shirts Get 1 50% Off", Coupon `WELCOME10` ($10 off orders $> \$50$).
- **Customer Profiles:** Regular retail customers + `Guest / Walk-In Customer` default record.

---

## 4. Database Reset Specifications

### 4.1 Reset Levels
1. **Clean Reset (`make db-reset-clean`):**
   - Truncates all transactional data (`pos_orders`, `stock_ledger_entries`, `invoices`, `journal_entries`, `chat_messages`, `support_tickets`).
   - Keeps Organization structure, Chart of Accounts, Products, UOMs, and Users intact.
   - Clears active POS floats and sets inventory stock levels back to zero.
2. **Complete Factory Purge (`make db-reset-factory`):**
   - Drops all tables and re-runs all sequential PostgreSQL migrations (`migrate-up`).
   - Re-applies Tier 1 (System Seeds) and Tier 2 (Essential Onboarding Seeds).
   - Leaves database in a fresh, first-day state.
3. **Demo Reset (`make db-reset-demo`):**
   - Drops all tables, re-migrates, and applies Tier 1 + Tier 2 + Tier 3 (Full Demo Catalog).

### 4.2 Production Safety Guardrails
To prevent catastrophic accidental data loss:
- The reset command strictly checks `APP_ENV`.
- If `APP_ENV=production`, the command terminates immediately with code `1`:
  ```text
  FATAL: Database reset is strictly prohibited in 'production' environment!
  ```
- In non-production environments, an interactive confirmation prompt (`Type 'RESET' to continue:`) is required unless `--force` is explicitly supplied.

---

## 5. CLI Commands & Makefile Targets

```makefile
# Run Tier 1 + Tier 2 essential seeds
seed-essential:
	go run backend/cmd/seed/main.go --mode=essential

# Run demo catalog with sample products, barcodes, and orders
seed-demo:
	go run backend/cmd/seed/main.go --mode=demo

# Reset database back to clean defaults (factory fresh)
db-reset:
	go run backend/cmd/seed/main.go --mode=reset-factory

# Reset transactional data only (preserve catalog and users)
db-reset-transactions:
	go run backend/cmd/seed/main.go --mode=reset-transactions
```

