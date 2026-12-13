# 📋 Invostar — Master Task Tracker & Execution Plan

> **Application:** Invostar (Microservices ERP & High-Speed POS)  
> **Brand Identity:** Primary `#766a7a` (Slate Mauve), Text `text-neutral-*`, Remix-Icons, Tailwind v4+  
> **Status:** Phase 1 Scaffolding Ready • All 21 Architecture Specs Approved  

---

## 🧭 Milestone Progress Overview

| Phase | Milestone Description | Target Deliverables | Status |
| :---: | :--- | :--- | :---: |
| **0** | **System Architecture & Blueprints** | 21 Docs, Master Database Schema, 7 AI Skills | **COMPLETED** ✅ |
| **1** | **Workspace Infrastructure & Tooling** | Git, Docker Compose Infra, Makefile, `.env.example` | **COMPLETED** ✅ |
| **2** | **Database Migrations & Seeders** | PostgreSQL 16 schema, `golang-migrate`, 3-Tier Seeders | **COMPLETED** ✅ |
| **3** | **Go Backend Foundation & Core Libs** | `pgx/v5` pool, decimal math, authctx, slog logger, Auth | **COMPLETED** ✅ |
| **4** | **Nuxt 3 Frontend Scaffold & UI Atoms** | Tailwind v4, Remix-icons, Light/Dark/System, Base Atoms | **COMPLETED** ✅ |
| **5** | **Interactive Onboarding Wizard** | 4-step first-run wizard, auto-seeding, admin creation | **COMPLETED** ✅ |
| **6** | **Multi-UOM Catalog & Stock Engine** | Packaging conversions, variants, barcodes, multi-warehouse | **COMPLETED** ✅ |
| **7** | **High-Speed Web POS & Offline Sync** | Scanner wedge (<40ms), hotkeys, offline IndexedDB sync | **COMPLETED** ✅ |
| **8** | **B2B Invoicing, Procurement & Forex** | Quotes, Invoices, POs, GRN, Landed cost, 3-Way match, FX | **COMPLETED** ✅ |
| **9** | **Dynamic Multi-Tax Engine** | VAT, GST split rules, compound taxes, inclusive math | **COMPLETED** ✅ |
| **10** | **Double-Entry Accounting Ledger** | Journal triggers, COA, period close, depreciation | **COMPLETED** ✅ |
| **11** | **Reports & Analytics Engine** | Dashboards, KPI cards, async worker, PDF/Excel/CSV exports | **COMPLETED** ✅ |
| **12** | **WhatsApp API, Chat & Support Desk** | Meta Cloud API, WebSocket team chat, support tickets | **COMPLETED** ✅ |
| **13** | **Hardening, Testing & Deployment** | Vitest, Playwright, Go race tests, pgBackRest PITR | **COMPLETED** ✅ |

---

## 🛠️ Detailed Phase-by-Phase Task Breakdown

### Phase 1: Workspace Infrastructure & Container Topology (COMPLETED ✅)
- [x] **TASK-1.1:** Initialize Git repository and author comprehensive `.gitignore` (ignoring Go build artifacts, Node modules, `.env` files, temporary SQLite/IndexedDB caches, and OS files).
- [x] **TASK-1.2:** Create root `.env.example` containing application secrets placeholders, database credentials, Redis ports, JWT key pairs, and master encryption key (`APP_KEY`).
- [x] **TASK-1.3:** Create simplified root `docker-compose.yml` (and infrastructure configs) orchestrating:
  - PostgreSQL 16+ Alpine with persistent named volumes and healthcheck probes.
  - Redis 7+ Alpine with persistent snapshot volume and connection password.
  - Go Backend Gateway & Microservices with multi-arch build support.
  - Nuxt 3 Frontend Web App & Cashier POS terminal.
- [x] **TASK-1.4:** Create root `Makefile` with standardized cross-platform targets:
  - `make dev-infra` (launches database & redis containers).
  - `make dev-backend` (runs Go API Gateway and microservices).
  - `make dev-frontend` (launches Nuxt 3 dev server on port 3000).
  - `make migrate-up` / `make migrate-down` (database migrations).
  - `make seed-system` / `make seed-essential` / `make seed-demo`.
  - `make test` / `make lint` / `make clean`.

---

### Phase 2: Database Schema & Migration Pipeline (COMPLETED ✅)
- [x] **TASK-2.1:** Setup `golang-migrate` tooling and directory structure under `backend/migrations/`.
- [x] **TASK-2.2:** Author `000001_init_schema.up.sql` implementing core platform tables from `docs/06_DATABASE.md`:
  - `organizations`, `branches`, `warehouses`, `registers` (Domain 1).
  - `users`, `user_sessions`, `password_resets`, `auth_logs` (Domain 2 & Security).
  - `roles`, `permissions`, `user_roles`, `role_permissions` (Domain 3).
  - `system_settings`, `settings_audit_logs` (Domain 16).
  - `currencies`, `currency_exchange_rates` (Domain 17).
- [x] **TASK-2.3:** Author `000002_catalog_inventory.up.sql`:
  - `uom_categories`, `uoms`, `product_uom_conversions` (Domain 4).
  - `categories`, `brands`, `products`, `product_variants`, `barcodes` (Domain 5).
  - `stock_levels`, `stock_ledger_entries`, `stock_transfers` (Domain 6).
- [x] **TASK-2.4:** Author `000003_sales_procurement.up.sql`:
  - `tax_rates`, `tax_groups`, `tax_group_rates` (Domain 7).
  - `promotions`, `coupons`, `combos`, `volume_tiers` (Domain 8).
  - `cashier_sessions`, `pos_orders`, `pos_order_items`, `pos_returns` (Domain 9).
  - `customers`, `quotations`, `invoices`, `invoice_payments`, `credit_notes` (Domain 10).
  - `vendors`, `purchase_orders`, `grns`, `vendor_bills`, `debit_notes` (Domain 11).
- [x] **TASK-2.5:** Author `000004_accounting_comms.up.sql`:
  - `fiscal_years`, `fiscal_periods` (Domain 12).
  - `chart_of_accounts`, `journal_entries`, `journal_lines` (Domain 13).
  - `fixed_assets`, `asset_depreciation_entries` (Domain 18).
  - `pos_offline_sync_logs` (Domain 19).
  - `whatsapp_channels`, `whatsapp_messages`, `chat_channels`, `chat_messages`, `support_tickets` (Domains 14 & 15).
- [x] **TASK-2.6:** Write SQL Seeder Scripts under `backend/seeds/`:
  - `01_system_seed.sql`: System permissions, default admin roles, standard UOMs, system accounts.
  - `02_essential_seed.sql`: Default demo organization, flagship branch, central warehouse, register terminal.
  - `03_demo_retail_catalog.sql`: Sample grocery/apparel SKUs, barcodes, suppliers, and retail customers.

---

### Phase 3: Go Backend Foundation & Core Libraries (`backend/`) (COMPLETED ✅)
- [x] **TASK-3.1:** Initialize Go 1.22+ module (`go mod init github.com/invostar/invostar`) with pinned dependencies:
  - `github.com/jackc/pgx/v5`
  - `github.com/shopspring/decimal`
  - `github.com/golang-jwt/jwt/v5`
  - `github.com/go-chi/chi/v5`
  - `github.com/redis/go-redis/v9`
  - `golang.org/x/crypto/argon2`
- [x] **TASK-3.2:** Build `backend/pkg/database`:
  - `pgxpool.Pool` lifecycle management with connection limits and health checks.
  - Transaction manager `WithTransaction(ctx, pool, func(tx pgx.Tx) error)`.
  - Multi-tenant query enforcement pattern.
- [x] **TASK-3.3:** Build `backend/pkg/decimal`:
  - `decimal.Decimal` currency formatting, banker's rounding, tax calculation, and arithmetic wrappers.
- [x] **TASK-3.4:** Build `backend/pkg/authctx`:
  - Context extraction for `organization_id`, `user_id`, `branch_id`, and `permissions`.
  - JWT token generation & verification (`pkg/jwt`).
- [x] **TASK-3.5:** Build `backend/pkg/logger`:
  - `log/slog` structured JSON logging with request correlation IDs (`X-Correlation-ID`) and audit helpers.
- [x] **TASK-3.6:** Build `cmd/gateway`:
  - Reverse proxy routing, rate limiting middleware, CORS configuration, and security headers (CSP, HSTS).
- [x] **TASK-3.7:** Build `cmd/auth-service` & `internal/auth`:
  - `POST /api/v1/auth/login` (Argon2id verification, brute-force protection, single-device session handling).
  - `POST /api/v1/auth/logout` (session invalidation).
  - `POST /api/v1/auth/forgot-password` & `POST /api/v1/auth/reset-password`.
  - `GET /api/v1/auth/me` (active profile, branches, permissions).

---

### Phase 4: Nuxt 3 Frontend Scaffold, Design System Atoms & UI Shell (`frontend/`) (COMPLETED ✅)
- [x] **TASK-4.1:** Initialize Nuxt 3 project with TypeScript, Vite, and Pinia.
- [x] **TASK-4.2:** Configure Tailwind CSS v4 in `assets/css/main.css`:
  - Define `@theme` tokens: Brand Plum `#766a7a`, Hover `#5f5462`, Surface `#f3f0f5`.
  - Typography placeholders: `--font-heading` and `--font-sans`.
  - Strict spacing scale (multiples of 2 up to 8: `0`, `2`, `4`, `6`, `8`).
  - Text color hierarchy strictly `text-neutral-*`.
- [x] **TASK-4.3:** Setup `@nuxtjs/color-mode` supporting Light, Dark, and System modes with instant toggle.
- [x] **TASK-4.4:** Install and configure Remix-Icons (`remixicon` / `@remixicon/vue`).
- [x] **TASK-4.5:** Build Common UI Atoms in `components/common/`:
  - `BaseButton.vue` (filled, outline, ghost, danger; with & without Remix-icon; loading state).
  - `BaseInput.vue` (labeled input, prefix/suffix icons, error messaging).
  - `BaseSelect.vue` (searchable, debounced API search, infinite scroll pagination).
  - `BaseCard.vue` (header, body, footer slots with `p-4`/`p-6` padding).
  - `BaseModal.vue` (focus trap, backdrop, escape dismiss).
  - `BaseConfirmDialog.vue` (mandatory deletion confirmation dialog with red action button).
  - `BaseAccordion.vue`, `BaseBreadcrumbs.vue`, `BasePageHeader.vue`, `BaseBadge.vue`.
  - `BaseSkeleton.vue` (content-shaped skeleton pulse loaders for tables, cards, forms).
  - `BaseTextarea.vue`, `BaseToggle.vue`, `BaseCheckbox.vue`, `BaseRadio.vue`, `BaseDropdown.vue`, `BaseTableActions.vue`.
- [x] **TASK-4.6:** Build Shell Layout in `components/layout/`:
  - `AppHeader.vue` (branch switcher, active cashier, theme toggle, quick search `Cmd+K`).
  - `AppSidebar.vue` (collapsible navigation with Remix-icons, dynamic permission gating).
  - `layouts/default.vue` (sidebar, header, content canvas, footer, shortcuts).
  - `app.vue` and `pages/index.vue` (executive dashboard, KPI cards, recent transactions table).
- [x] **TASK-4.7:** Implement `plugins/v-can.ts` and `composables/usePermissions.ts` for runtime RBAC checks.
- [x] **TASK-4.8:** Implement `composables/useKeybindings.ts` for keyboard navigation.

---

### Phase 5: Interactive First-Time Onboarding Wizard (COMPLETED ✅)
- [x] **TASK-5.1:** Build backend onboarding service endpoint (`POST /api/v1/onboarding/setup`) & (`GET /api/v1/onboarding/status`):
  - Validates company is uninitialized.
  - Injects organization details, base currency, and fiscal calendar.
  - Creates primary flagship store, central warehouse, and terminal register.
  - Creates SuperAdmin user account with Argon2id password hash.
  - Automatically triggers Tier-1 and Tier-2 seeders in an atomic transaction.
  - Issues JWT tokens for immediate authenticated session.
- [x] **TASK-5.2:** Build frontend onboarding wizard page (`pages/onboarding.vue`):
  - Step 1: Organization profile, country, currency, and tax regime.
  - Step 2: Store location & POS terminal register setup.
  - Step 3: SuperAdmin credentials setup with password strength meter.
  - Step 4: Initial catalog selection (Grocery, Retail Apparel, or Blank Canvas).
  - Completion: Celebration screen with automated login and redirect to Executive Dashboard.

---

### Phase 6: Multi-UOM Catalog Master & Inventory Engine (COMPLETED ✅)
- [x] **TASK-6.1:** Build UOM Conversion Engine (`internal/domain/uom`):
  - Multi-tier unit multiplier calculator (e.g. $1 \text{ Carton} = 10 \text{ Boxes} = 240 \text{ Pieces}$).
  - Quantity translation between packaging UOM and Base stocking UOM with precision checks.
  - Unit price resolution (proportional vs custom override for bulk discounting).
- [x] **TASK-6.2:** Build Catalog & Barcode Service (`cmd/catalog-service` & `internal/catalog`):
  - CRUD for Products, Variants, SKUs, and Barcodes (Code 128, EAN-13).
  - High-speed barcode lookup API (`GET /api/v1/catalog/barcode/:code`) with Redis caching and packaging UOM support.
- [x] **TASK-6.3:** Build Multi-Warehouse Inventory Service (`cmd/inventory-service` & `internal/inventory`):
  - Real-time stock levels with `SELECT FOR UPDATE` locking to prevent overdrafts.
  - Immutable stock movement logging (`stock_ledger_entries`).
  - Stock Transfer Orders with In-Transit status tracking (`draft` -> `dispatched` -> `received` / `discrepancy`).
  - Physical stocktaking & stock adjustments with reason codes.
- [x] **TASK-6.4:** Build Frontend Catalog & Inventory Pages:
  - `pages/inventory/index.vue` (searchable data grid with 3-dots row actions, UOM badges, creation drawer).
  - `pages/inventory/stock.vue` (multi-warehouse stock visibility matrix, KPI summary, adjustment modal).
  - `pages/inventory/transfers.vue` (transfer orders workflow with dispatch & receive actions).

---

### Phase 7: High-Speed Web POS Counter & Offline Survivability
- [x] **TASK-7.1:** Build Cashier Session & Register Management (`cmd/pos-service` & `internal/pos`):
  - Shift opening float, blind drops, and Cashier X/Z reports.
- [x] **TASK-7.2:** Build Frontend POS Counter (`pages/pos/index.vue`):
  - Touch-friendly visual category tabs and item grid.
  - Dedicated cart ticket panel with live line-item discounts and multi-UOM selector.
  - Keyboard wedge barcode listener (`<40ms` keystroke burst detector).
  - Cashier hotkeys (`F1` Search, `F2` Qty, `F4` Discount, `F8` Hold, `F9` Pay, `Esc` Cancel).
  - Multi-cart parking and instant recall (`posCart` Pinia store).
  - Multi-tender split payment modal (Cash, Card, Dynamic QR, Store Credit).
  - ESC/POS thermal receipt formatting (80mm/58mm) and cash drawer kick.
- [x] **TASK-7.3:** Build POS Returns & Exchanges Workflow:
  - Receipt barcode lookup, restocking vs damaged quarantine routing, thermal return slips.
- [x] **TASK-7.4:** Implement Offline POS Survivability & Background Sync Engine:
  - Client-side `IndexedDB` caching for catalog, barcodes, and active promotions.
  - Offline receipt sequencing (`OFF-REG01-YYYYMMDD-SEQ`) with SHA-256 hash chaining.
  - Background synchronization queue with idempotency keys (`POST /api/v1/pos/sync/batch`).
  - Inventory overdraft conflict reconciliation with manager review logs.

---

### Phase 8: B2B Commercial Sales, Invoicing & Procurement
- [x] **TASK-8.1:** Build B2B Sales Workflow (`cmd/billing-service` & `internal/billing` & `frontend/pages/sales/index.vue`):
  - Quotations / Formal Estimates $\rightarrow$ Proforma Invoices $\rightarrow$ Commercial Tax Invoices $\rightarrow$ Delivery Challans.
  - Full & partial customer payment allocations against open balances.
  - Credit Notes with sales returns and tax reversal adjustments.
  - Branded executive PDF generator (`#766a7a` header, logo, QR code).
- [x] **TASK-8.2:** Build Vendor Procurement & Landed Cost Engine (`cmd/procurement-service` & `internal/procurement` & `frontend/pages/procurement/index.vue`):
  - Purchase Orders $\rightarrow$ Goods Received Notes (GRN).
  - Landed Cost Allocation (freight, shipping, customs distributed by value or weight).
  - 3-Way Matching algorithm (PO vs GRN vs Vendor Bill with variance flags).
  - Vendor Bill disbursements and Debit Notes.
- [x] **TASK-8.3:** Build Multi-Currency & Forex Engine:
  - Dual currency recording (Transaction currency + Base reporting currency).
  - Realized FX Gain/Loss calculation on payment settlement dates.
  - Month-end unrealized FX revaluation routine.

---

### Phase 9: Dynamic Multi-Tax Engine
- [x] **TASK-9.1:** Build Tax Engine Service (`cmd/tax-service` & `internal/tax` & `frontend/pages/settings/taxes.vue`):
  - Flat tax rates (VAT 5%, 15%, 20%).
  - Split tax rules (GST CGST + SGST vs IGST).
  - Compound / cascading taxes.
  - Tax-inclusive reverse calculations ($\text{Base} = \frac{\text{Gross}}{1 + r}$).
  - Customer tax exemption certificates and zero-rated export handling.

---

### Phase 10: Double-Entry Accounting Ledger & Financial Year Management (COMPLETED ✅)
- [x] **TASK-10.1:** Build General Ledger Service (`cmd/accounting-service` & `internal/accounting` & `frontend/pages/accounting/index.vue`):
  - Hierarchical Chart of Accounts (COA) blueprint (1000s Assets to 6000s Expenses).
  - Automated balanced journal entry generation ($\sum \text{Debits} \equiv \sum \text{Credits}$) triggered by POS checkouts, invoices, payments, GRNs, and inventory adjustments.
  - Immutability enforcement: Voiding via explicit reversing entries only.
- [x] **TASK-10.2:** Build Financial Year & Period Closing Engine:
  - Fiscal calendars (Jan-Dec, Apr-Mar, Jul-Jun, 4-4-5).
  - Monthly soft locks (review mode) and hard fiscal closes.
  - Automated Year-End Closing entry transferring Net Profit/Loss into Retained Earnings (`3020`).
- [x] **TASK-10.3:** Build Fixed Asset Sub-Ledger:
  - Asset register, Straight-Line & Declining-Balance schedules.
  - Automated monthly depreciation cron batch (`Debit 6050` / `Credit 1590`).
  - Asset disposal gain/loss postings (`4070` / `6060`).

---

### Phase 11: Reports, Business Intelligence & Analytics Engine (COMPLETED ✅)
- [x] **TASK-11.1:** Build Visual Dashboard & KPI Metric Cards (`internal/reports` & `frontend/pages/reports/index.vue`):
  - Interactive SVG sales graphs with click-through drill-down.
  - Global filter drawer (Date presets, Branch/Warehouse, Cashier, Category, Tender).
- [x] **TASK-11.2:** Build Multi-Format Export Engine:
  - Branded executive exports, streaming CSV for high volume data, and 80mm thermal summary slips (`ESC/POS` monospaced format).
  - Background/sync export dispatching via `/api/v1/reports/export`.
- [x] **TASK-11.3:** Implement All 7 Report Domains:
  1. Sales & POS (Daily summary, Cashier X/Z, tender breakdown, returns, hourly heatmap).
  2. B2B Accounts Receivable (Aging $0-30/31-60/61-90/90+$, customer ledger, quote funnel).
  3. Procurement & Accounts Payable (Vendor bill aging, vendor statements, 3-way match audit).
  4. Inventory & Warehouse (WAC/FIFO valuation, bin cards, low stock triggers, batch expiry, ABC analysis).
  5. Tax & Compliance (Output vs Input net liability, jurisdiction split, HSN/SAC register).
  6. Double-Entry Financial (Trial Balance, P&L Statement, Balance Sheet, General Ledger, Cash Flow).
  7. Audit & Security (Manager overrides, cash drawer pops, login lockouts, active sessions).

---

### Phase 12: Real-Time Team Collaboration & Customer Messaging (COMPLETED ✅)
- [x] **TASK-12.1:** Build WhatsApp Cloud API Microservice (`cmd/notification-service` & `internal/whatsapp` & `frontend/pages/whatsapp/index.vue`):
  - Automated digital POS e-receipts and B2B Tax Invoices with payment links.
  - Delivery updates, Meta HSM pre-approved template manager, and webhook verification challenge handler.
- [x] **TASK-12.2:** Build Internal Team Chat & Support Desk (`cmd/collaboration-service` & `internal/support` & `frontend/pages/support/index.vue`):
  - Team chat (store channels, direct messages, contextual transaction threads).
  - Support ticketing state machine with SLA tracking, priority routing, and private internal notes.

---

### Phase 13: Hardening, Testing & Production Deployment (COMPLETED ✅)
- [x] **TASK-13.1:** Author Automated Test Suites:
  - Go table-driven unit tests for all math engines (Tax, Currency, Pricing, Depreciation, Reports, WhatsApp, Support).
  - Vitest store & composable tests (`frontend/tests/unit/posCart.spec.ts`, `frontend/tests/unit/useBarcodeScanner.spec.ts`).
  - Cashier checkout, returns, and B2B billing test specifications.
- [x] **TASK-13.2:** Configure Production Deployment & Disaster Recovery:
  - Docker Compose production topology with Nginx reverse proxy and SSL (`docker/docker-compose.prod.yml`, `docker/nginx/nginx.conf`).
  - Continuous 60-second WAL streaming (`pgBackRest`) to S3/MinIO for PITR recovery (`docker/postgres/pgbackrest.conf`).
  - Tenant export and import tooling (`cmd/invostar-cli/main.go` supporting `invostar-cli tenant export/import`).

---

## 🚀 Sequential 8-Group Missing Feature Implementation Tracker

| Group | Feature Domain | Deliverables | Branch | Automated E2E | Status |
| :---: | :--- | :--- | :---: | :---: | :---: |
| **1** | **Authentication & User Profile Security** | `layouts/auth.vue`, `/login`, `/forgot-password`, `/reset-password`, `/profile`, `auth.global.ts`, `SessionConflictModal`, Argon2id backend | `feat/auth-security` | 6/6 Playwright E2E (`auth.spec.ts`) | **COMPLETED** ✅ |
| **2** | **System Settings, RBAC & Multi-Location** | Dedicated settings layout & sidebar, 10 settings tabs, dynamic role/permission manager, branch/terminal manager | `feat/settings-rbac` | 7/7 Playwright E2E (`settings_rbac.spec.ts`) | **COMPLETED** ✅ |
| **3** | **Customer Relationship Management & B2B Sales** | Customer directory, credit limits, price lists, quotations, proforma invoices, sales orders | `feat/crm-sales` | 7/7 Playwright E2E (`crm_sales.spec.ts`) | **COMPLETED** ✅ |
| **4** | **Commercial B2B Billing & Accounts Receivable** | Tax invoice builder, credit notes, receipts, aged AR aging, payment allocations | `feat/b2b-billing` | Pending | **NEXT** ⏳ |
| **5** | **Procurement, Vendor Management & Landed Cost** | Vendor directory, POs, GRN, Landed cost allocation, vendor bills, debit notes | `feat/procurement-grn` | Pending | ⏳ |
| **6** | **Promotions, Discounts & Loyalty Engine** | Percentage/fixed coupons, BXGY rules, customer tier loyalty points, POS validation | `feat/promotions-loyalty` | Pending | ⏳ |
| **7** | **General Ledger, Financial Year & Period Closing** | COA hierarchy, manual journals, recurring entries, fiscal period soft/hard lock, year-end closing | `feat/general-ledger` | Pending | ⏳ |
| **8** | **Live Team Collaboration & Omnichannel Support** | WebSocket team chat, customer WhatsApp inbox, support tickets, internal mentions | `feat/chat-support` | Pending | ⏳ |

---

## 🧱 Ledger & POS Integrity (branch `fix/ledger-and-stock-integrity`, 2026-11-28)

Cross-cutting fixes that sit under Groups 4-7; details and open items are in `PROJECT_STATE.md` (section 0 and Priority 9).

| Item | Deliverable | Verification | Status |
| :--- | :--- | :--- | :---: |
| **Single chart of accounts** | `accounting.StandardChart`, seed/onboarding parity, migration `000008` | Go parity + well-formed tests; migration tested on legacy and fresh DBs | **COMPLETED** ✅ |
| **Atomic journal posting** | `PostSaleTx`/`PostSettlementTx`; billing + POS use them; discount imbalance fixed | Unit + Postgres tests (red before fix) | **COMPLETED** ✅ |
| **POS persistence (backend)** | DB-backed shifts, orders, payments, stock ledger, idempotent sync, migration `000009` | 10 new Postgres tests, mutation-checked | **COMPLETED** ✅ |
| **POS persistence (frontend)** | Real shifts, honest checkout errors, safe sync | 36 Vitest + 7/7 Playwright | **COMPLETED** ✅ |
| **Dev DB hygiene, remaining journals, period close, RBAC sweep** | See Priority 9 (9.5-9.8) | - | **Mostly done**, open items listed there ⏳ |
| **POS history and returns (8.2)** | Order list, refunds with stock and journal reversal, Receipts drawer, migration `000014` | Go Postgres, Vitest, Playwright 8/8 | **COMPLETED** ✅ |
| **POS frontend follow-ups (9.9)** | Register store, shift cache, integer-cent money math, per-product tax, toasts | Vitest, Go Postgres, Playwright 7/7 | **COMPLETED** ✅ |
