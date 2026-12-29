# Project State & Implementation Specification

## Year-end close button (2026-12-29, `feat/year-end-close-button`)
- System Settings > Fiscal Years has a Close Year button (`accounting:fiscal_year:manage`) with a confirmation; a refusal shows its reason on that year's card.
- The months of a closed year can no longer be reopened (`409 FISCAL_YEAR_CLOSED`); a month of another organization is a 404 instead of a silent success. Postings into a closed year were already refused.
- OPEN: no reopen endpoint; closing writes no `audit_logs` row (the year records who closed it and when).

## P&L by fiscal year and today's POS orders (2026-12-28, `fix/report-periods`)
- `GET /reports/financial/pnl?fiscal_year_id=` limits the statement to entries dated in that year (both boundary days included); another organization's year is a 404. Reports > Double-Entry Financials has a Fiscal Year picker over the new `fiscal-years` lookup (needs `accounting:report:financial`).
- The home card is now "Today's POS Orders": POS sales only, today only. The sales summary carries `pos_order_count` and `pos_average_order_value`; "today" is still the database's day.
- Quotation and invoice save buttons stay busy until product prices have loaded; a save in that moment used to be dropped without a lasting message.
- `GET /reports/financial/balance-sheet?as_of=YYYY-MM-DD` leaves out entries dated after that day; the page has an "As of" date (empty = every posted entry). Equity is still assets less liabilities.
- OPEN: the other reports take no period. Debit note tax waits for the accountant's decision (own account, or inside inventory value as now).

## Report totals net of returns, and closed years (2026-12-27)
- Net sales, tax, gross profit and margin (dashboard, daily sales, sales CSV) and the weekly chart now deduct POS returns and credit notes, on the day of the return and in base currency. `returns_amount` is new in the summary. Average basket and units per basket still describe the sales as made.
- P&L and the cost of sales in the sales summary leave out `year_end_close` entries, so a closed year keeps its figures.
- The tax liability report deducts tax on POS returns, credit notes and debit notes. Product ranking takes returned units off at the line's price; hourly sales take a refund off the hour of the original sale.
- The home card "Today's Gross Sales" reads `/reports/sales/daily`; it showed the all-time figure.
- OPEN: debit notes are created with a total only (no `debit_note_items`), so they reduce no input tax yet, in the report or the ledger.

## List tables match the Products page (2026-12-26)
- List tables (sales, procurement, accounting, CRM, support, categories, groups, promotions, variants, settings) use the Products table layout: flush card, toolbar on top, `py-4 px-6` cells, table-row skeleton, icon empty state. Reference: `pages/inventory/index.vue`.
- OPEN: reports tables and drawer/print line-item tables are unchanged; settings pages keep their own page headers; no shared table component. Checked in a browser at 1440px in light mode.

## Year-end close guards (2026-12-26)
- A fiscal year closes only after its end date has passed in UTC and in the organization's time zone (`409 FISCAL_YEAR_NOT_ENDED`), and only when no earlier year is open (`409 EARLIER_YEAR_OPEN`).
- The closing entry cannot be reversed (`409 CLOSING_ENTRY_LOCKED`), and a manual journal cannot use `year_end_close` (`422 REFERENCE_TYPE_RESERVED`).
- The accounting page no longer shows a refused reversal as done.
- OPEN: no reopen endpoint; a new organization has no fiscal year, so nothing is locked until one is created; editing an old invoice moves its revenue to today; postings are dated in UTC, not the organization's zone.

## Database backup download (2026-12-26)
- System Settings > Database Backup (superadmin only). `GET/POST /api/v1/settings/database/backup` returns a `pg_dump` custom-format file and writes a `database.backup` audit row. Restore with `pg_restore --no-owner`.
- Refused (`409 BACKUP_UNAVAILABLE`) when the database holds more than one organization, because the file contains every row.
- The gateway needs `pg_dump` at least as new as the server; the Docker image now uses Alpine 3.23 with `postgresql18-client`.
- Fixed: `POST /settings/users` let anyone with `rbac:user:manage` create a superadmin.
- OPEN: no restore from the app, no scheduled or off-site backups; files in S3/MinIO are not included.

## Searchable, paginated record dropdowns (2026-12-26)
- One dropdown service: `GET /api/v1/lookups/{resource}?q=&page=&per_page=&exclude=` (`internal/lookups`, 19 resources, tenant-scoped, permission per resource), plus `?ids=` / `?codes=` to label a stored value. Add a source by adding a row in `resources.go`.
- Frontend: `BaseLookupSelect` (search and paging on the server) over `useLookup`; `useLookupApi` for defaults. `BaseSelect` is only for fixed choices; its menu is now `position: fixed`, so tables and drawers do not clip it.
- All record pickers in sales, procurement, inventory, support, settings, accounting and the POS register prompt use it. The old pickers stopped at the first 100 products.
- Creating a purchase order no longer fills a missing vendor, warehouse, variant or unit from the first row of any organization. Create and edit share `po_validation.go`: ids must belong to the organization (422), a missing unit means the product's base unit, quantity must be positive. Not audited: orders created earlier may carry another organization's ids.
- Product lines, the challan customer and transfer lines start blank instead of on the first record. PO lines take the product's own unit and cost (they used the retail price and PCS before).
- OPEN: the POS customer search window still loads the full customer list; `.env` line 43 has an inline comment that pads `DB_SSLMODE` under `make` and fails `TestDatabaseBackupPostgres`.

## Quotation fixes and proforma print (2026-12-26)
- A draft or sent quotation past `valid_until` cannot be accepted or converted (409 `QUOTATION_EXPIRED`); an accepted one still can. Dates compare against the database's `CURRENT_DATE`.
- The list reads `/crm/quotations` (keeps each currency), "Active" counts open ones only, and action buttons follow permissions.
- Proforma view/print (`SalesDocumentPreview.vue`); `GET /crm/proforma/{id}` returns the quotation's lines, discount and notes.
- OPEN: email, cancel, duplicate, filters, advance history and refund.

## Separate procurement pages (2026-12-26)
- `/procurement` (purchase orders), `/procurement/{grns,bills,debit-notes,vendors}`, all rendered by `components/procurement/ProcurementWorkspace.vue`.
- Removed the sample POs, GRNs, bills, vendors, warehouses and products shown when the API returned nothing, and the fake payment success on a failed request.
- OPEN: the 3-way match window repeats the bill amount as the PO and GRN figures.

## Product variants page (2026-12-26)
- A product with more than one variant opens `/inventory/products/{id}` (search, status, stock and option filters; label printing and ledger link). Single-variant products keep the detail drawer.
- Labels (`LabelPrintDrawer.vue`, `JsBarcode`): 50x25 mm, EAN-13 or Code 128, a quantity per label, thermal roll (one per page) or A4 (4x11, chosen start position), 1000 per print.
- OPEN: not yet checked on a physical printer or scanner; A4 geometry assumes no gaps between stickers; long codes print narrow bars; no printing from a GRN.

## Separate Quotations and Invoices menus (2026-12-26)
- `/quotations`, `/proformas` (own page since 2026-12-26) and `/sales` (invoices), `/challans` (delivery challans) and `/credit-notes` (each its own sidebar entry since 2026-12-26), all rendered by `components/sales/SalesWorkspace.vue`.
- Fixed (2026-12-26): the invoice list dropped `currency_code` and `exchange_rate`, so summary cards added foreign invoices unconverted and the Record Payment dialog defaulted the settlement rate to 1. OPEN: payments recorded that way may carry a wrong FX gain or loss; not audited.

## Product variants and POS variant picker (2026-12-26)
- Inventory > Products > Manage Variants: generate combinations from options (Colour, Size), edit SKU/price/cost/barcodes, deactivate or reactivate. API: `POST/PUT/DELETE /catalog/products/{id}/variants`.
- A variant with stock, or the last active one, cannot be deactivated. Inactive variants do not scan and are left out of the POS, invoice and purchase pickers.
- POS shows one tile per product; several variants open a picker. A variant barcode or SKU adds directly; a pack barcode shared by variants opens the picker.
- OPEN: CSV import still makes one "Standard" variant per row; new variants have no opening stock (use an adjustment or GRN); the server does not reject a checkout line for an inactive variant; minimum selling price is not editable.

## POS scans and catalog use real data (2026-12-26)
- Scans resolve against the catalog, then `/catalog/barcode/{code}`; an unknown code adds nothing. Removed the sample products, customers, barcodes and invented Box/Carton units.
- The barcode lookup now finds items the branch has never stocked.
- OPEN: POS categories are still a hardcoded list.

## POS calculator (2026-12-26)
- Header button or F2 opens a scratch calculator (left-to-right, percent, keyboard). It never changes the ticket; a barcode scan closes it.

## Orange colour scheme (2026-12-26)
- Added the `orange` preset. The white-text contrast limit for presets and custom colours is now 4:1 (was 4.5:1, WCAG AA).

## Fiscal year creation fixed (2026-12-26)
- `POST` and `GET /settings/fiscal-years` used a nonexistent `is_closed` column and omitted the required `code`, so both always failed; the page hid the error. Now uses `status`, refuses overlapping or non-12-month years, and shows errors.

## Organization colour scheme and default mode (2026-12-26)
- System Preferences → Appearance: eleven preset schemes or a custom primary colour, and a default light/dark/system mode (`color_scheme`, `primary_color`, `default_color_mode` on `/settings/branding`; no migration).
- Hardcoded plum hex in the frontend now uses `primary*` tokens; the undefined `bg-primary-tint` is now `bg-primary-surface`; `text-primary` uses a lighter shade in dark mode.
- OPEN: others who are already signed in see a change after reloading; status colours, `indigo-*` accents and fonts are not themed.

## Team chat removed; support desk only (2026-12-26, `feat/remove-team-chat`)
- Internal team chat is dropped: channel/message routes, "Discuss" threads on invoices, stock transfers and POS returns, `chat:*` permissions and the chat tables (migration `000028`, which deletes stored messages). Older entries below that mention chat are history.
- The support WebSocket now carries only ticket status changes. Fixed: the client read a nonexistent `authStore.accessToken`, so it never connected.

## Reports show real figures or empty states (2026-12-26, `feat/primary-branch-warehouse`, uncommitted)
- Every report endpoint and CSV/thermal export reads the organization's records; no rows gives an empty result and a failed query a 500. The 60% COGS estimate is gone (COGS is what the journal holds). The built-in samples remain only for `db == nil` (old unit tests).
- Fixed: the Z-report query (`users.name` does not exist) and the 3-way match query (wrong columns, no `vendor_bill_items` table) always failed and returned samples. The match is now per bill: ordered, received, billed and the flag set at bill entry. The Z-report uses the POS shift-close arithmetic. ABC lists sold items only and grades a single product A.
- Reports page: removed the filter drawer (no report accepts filters), invented trend and status badges, the FIFO column and rows that were always zero. The Z-slip is the latest shift; CSV export sends the sign-in token (also on the dashboard, whose average basket now shows).
- OPEN: no date/branch/cashier filters; the tax liability report does not deduct credit or debit notes; product ranking and hourly figures are POS only; hourly and "today" figures use the database's time zone; manager overrides and cash drawer openings are not recorded, so those logs are empty; balance sheet equity is still assets less liabilities; no per-line billed quantities.

## Branding, locale and printing (2026-12-25, `feat/primary-branch-warehouse`, uncommitted)
- Migration `000027_organization_logos`: app, document and POS receipt logos (PNG/JPEG/WebP, 512 KB, stored in Postgres). `GET /settings/branding` is open to signed-in users; changes need `settings:general:manage`.
- System Preferences sets time zone (moved from Organization Profile), date and time format, business address, phone, email and payment instructions. Tax invoice, quotation, purchase order and POS receipt use them; the hardcoded company details and bank account are gone.
- Currency: documents show their own `currency_code` (the POS receipt the organization's). New quotations, invoices, purchase orders (incl. auto-reorder) and bills default to the organization's currency instead of `USD`.
- App screens use the same formatter (2026-12-25): document rows in the record's currency (credit notes, debit notes, proformas and GRNs now return `currency_code`), totals, balances, stock and accounting in the organization's. The dashboard no longer starts with invented figures. Fixed: the Proforma tab crashed once a proforma existed (`statusBadgeVariant` was never defined). `vue-tsc` is not installed, so templates are not type-checked.
- Fixed: quotation and purchase order printing produced blank pages. One `data-print-area` rule in `main.css` now handles all print views.
- OPEN: no print view for credit notes, proforma invoices or delivery challans; documents saved as `USD` by the old form default are not converted; other screens still format dates in the browser's zone; the dashboard receipt reprint and Z-report are stubs.
## Main branch and main warehouse (2026-12-25, `feat/primary-branch-warehouse`, uncommitted)
Migration `000026_primary_branch_warehouse` adds `is_primary` to `branches` and `warehouses` (one per organization, always active). Onboarding, the essential seed and `testdb` set it; existing organizations are backfilled (onboarding headquarters, else oldest active). Settings update/delete answer `409 PRIMARY_PROTECTED`; the UI shows a Main badge and hides deactivation. Also: confirm dialogs show their title in the header, and the settings sidebar is more compact.

## Review fixes (2026-12-23, `feat/sales-proforma-quotes`, uncommitted)
Migration `000025_quotation_link_and_batch_movements`; regression tests in `*_db_test.go` for each item.
- One invoice per quotation (`invoices.quotation_id`, unique). `POST /crm/proforma` with a quotation takes its figures and marks it converted; `/crm/quotations/{id}/convert-invoice` now goes through `billing.IssueInvoiceFromQuotationTx` (status check, stock, journals), which closes the first half of the Task 6.7 OPEN (1) note.
- Private channel WebSocket events reach members only; a direct message is exactly two people.
- Foreign currency: GRN, debit note, credit note, proforma advance and quotation-to-invoice postings are in base currency; `customers.store_credit_balance` is base currency; a PO-linked bill must use the PO's currency and a different rate is booked to 4080/6040.
- Batches: `stock_batch_movements` records what each document took; void, edit, credit-note restock, POS return and transfer receipt put it back. Documents from before `000025` restore nothing to batches.
- DONE (second pass): invoice email needs `invoicing:invoice:create` and goes only to the customer's address on record; report email only to the organization's active users, with `abc` content and 400 for unknown types; auto-reorder skips items on a draft/approved/partial PO; GRN refuses over-receipt and products not on the order, and no longer re-receives a fully received PO; no advance on a proforma without a quotation; report, dashboard, CRM and sales/procurement page totals are converted to base currency; `frontend/server/api/v1/support/ws.ts` relays the chat WebSocket (checked in dev and built modes against a stub backend).
- Playwright (2026-12-24, isolated stack, production frontend build): 39/39 pass; the 4 failures seen on 2026-12-23 were outdated specs, now fixed (`catalog_promotions.spec.ts` old labels and no component picked; `inventory_sync.spec.ts` hardcoded `localhost:8080`, which wrote test rows to the dev stack). Run against a production build: on `nuxt dev` many tests fail because hydration wipes form input.
- OPEN: Task 8.6 has no invoice PDF and no scheduled exports; no UI for auto-reorder, asset disposal or the two email endpoints; the customer statement does not list credit notes.

## 0. Latest Update (2026-11-28, branch `fix/ledger-and-stock-integrity`)

Verified by running the code (Go tests with `-race` against a scratch Postgres, Vitest, and Playwright against an isolated gateway + Nuxt stack). Commits on top of `feat/crm-sales`: skills/docs (`f7c5937`), single chart of accounts (`c6dc546`), atomic journal posting (`b7f098a`), POS persistence backend (`9e4b2c3`), POS frontend (`4ee6b45`).

- **Chart of accounts is now one source of truth:** `backend/internal/accounting/chart.go` (`StandardChart`, `Acct*` constants). Onboarding seeds from it, `seeds/02_essential_seed.sql` mirrors it (parity test), migration `000008` aligns existing orgs. Previously onboarding and the seed disagreed (AR 1030 vs 1200, tax 2020 vs 2110, inventory 1200 vs 1300).
- **Journal posting is atomic and checked:** `accounting.PostSaleTx` / `PostSettlementTx` (+ pure `BuildSaleLines` / `BuildSettlementLines`). Billing invoices, billing payments and POS checkout post inside their transaction; a missing account or unbalanced entry rolls the document back. Fixed: billing posted **unbalanced** entries whenever an invoice had a discount; POS/billing used to commit documents with no journal when an account was missing.
- **POS persistence works end to end (online + offline sync):** the old `CreateOrder` could never have succeeded against Postgres (columns did not match the schema, cashier sessions were in-memory). Now: DB-backed shifts (`pos_sessions`, new `pos_safe_drops`, one open shift per register), orders/items/payments with the real schema, stock deduction with `FOR UPDATE` + `stock_ledger_entries`, `pos.prevent_negative_stock` honoured, composite explosion, idempotent `sync_id`, offline overdraft accepted and flagged in `pos_offline_sync_logs`. Migration `000009`.
- **POS screen:** real shift open/close prompt, checkout failures shown instead of faked success, UUID `sync_id` per sale, sync keeps rejected orders. Tests: 10 new Go Postgres tests (POS), billing/accounting Postgres tests, 36 Vitest tests, 7/7 Playwright POS tests.
- **Project skills** live in `.claude/skills/` (see `CLAUDE.md`).

**Update 2026-11-30 (branch `integration/backlog-completion`):** four foundation work packages were built in parallel agent worktrees, reviewed, and merged with no conflicts: `wp/f1-testdb` (test DB harness + `make test-backend-db`), `wp/f2-accounting-core` (period locks, year-end closing entry, chart gaps; migration `000010`), `wp/f3-permission-registry` (registry + role grants; migration `000011`), `wp/f4-storage-secrets` (encrypted settings secrets, S3/MinIO storage package). The merged tree passes the full backend suite on a fresh database with all 11 migrations (158 tests, 0 failed, 0 skipped; `make test-backend-db` passes 30 packages). The dev DB `db_invostar` had no orphaned journal entries; migrations `000010` and `000011` were applied to it on 2026-11-30 via `make migrate-up`, and `000012` (document counters) on 2026-11-30 after the W2-A merge, so it is now at `000012` (all 12 applied).

---

## 1. System Overview & Tech Stack
- **Architecture:** Multi-tenant Monorepo consisting of a Go 1.26 microservices backend (with unified API Gateway routing) and a Nuxt 3 (Vue 3, TypeScript, Vite) frontend application. The infrastructure is orchestrated via Docker Compose with PostgreSQL 16+ and Redis 7+.
- **Core Dependencies:**
  - **Backend:** `github.com/go-chi/chi/v5` (HTTP router), `github.com/jackc/pgx/v5` (connection pooling and transactional database operations), `github.com/shopspring/decimal` (arbitrary-precision monetary arithmetic), `github.com/golang-jwt/jwt/v5` (stateless JWT access/refresh token management), `github.com/redis/go-redis/v9` (session caching and rate limiting), `golang.org/x/crypto` (Argon2id and Bcrypt password hashing), `log/slog` (structured logging with correlation IDs).
  - **Frontend:** Nuxt 3.15.4, Vue 3.5.13, Pinia 3.0.1 (`@pinia/nuxt`), Tailwind CSS 4.0.9 (`@tailwindcss/vite` with CSS-first `@theme` design tokens), `@nuxtjs/color-mode` 3.5.2 (light/dark/system theming), `remixicon` 4.6.0 (iconography exclusively), `@playwright/test` 1.64.1 (E2E testing).
- **Primary Data Models (72 Relational PostgreSQL Tables Defined in Migrations):**
  - **Identity, Core & Multi-Tenant Isolation (`000001_init_schema.up.sql`):** `organizations`, `branches`, `warehouses`, `registers`, `users`, `permissions`, `roles`, `role_permissions`, `user_roles`, `password_resets`, `user_sessions`, `auth_logs`, `audit_logs`, `system_settings`, `settings_audit_logs`, `currencies`, `currency_exchange_rates`.
  - **Catalog, Multi-UOM & Inventory Management (`000002_catalog_inventory.up.sql`):** `uom_categories`, `uoms`, `categories`, `brands`, `products`, `product_uom_conversions`, `product_variants`, `barcodes`, `stock_levels`, `stock_ledger_entries`, `stock_transfers`, `stock_transfer_items`, `stock_adjustments`, `stock_adjustment_items`.
  - **Sales, B2B Commercial & Procurement (`000003_sales_procurement.up.sql`):** `tax_categories`, `tax_rates`, `tax_groups`, `tax_group_items`, `promotions`, `promotion_rules`, `coupons`, `coupon_redemptions`, `customers`, `vendors`, `pos_sessions`, `pos_orders`, `pos_order_items`, `pos_order_payments`, `pos_returns`, `pos_return_items`, `quotations`, `quotation_items`, `proforma_invoices`, `invoices`, `invoice_items`, `invoice_payments`, `credit_notes`, `credit_note_items`, `purchase_orders`, `purchase_order_items`, `goods_received_notes`, `grn_items`, `vendor_bills`, `vendor_bill_payments`, `debit_notes`, `debit_note_items`.
  - **Accounting, Collaboration & Peripheral Comms (`000004_accounting_comms.up.sql`):** `fiscal_years`, `fiscal_periods`, `accounts`, `journal_entries`, `journal_lines`, `fiscal_year_reopen_logs`, `fixed_assets`, `asset_depreciation_entries`, `pos_offline_sync_logs`, `whatsapp_channels`, `whatsapp_messages`, `chat_channels`, `chat_channel_members`, `chat_messages`, `support_tickets`, `ticket_comments`.

---

## 2. Feature & CRUD Completion Matrix

| Entity / Panel | Create (API / UI) | Read (List / Detail) | Update (API / UI) | Delete (API / UI) | Tests (Unit / Int) | Status |
| :--- | :--- | :--- | :--- | :--- | :--- | :--- |
| **Organization Profile** | Done / Done (`onboarding`) | Done / Done | Done / Done | Missing / Missing | Unit (Backend) | Complete (Single-Tenant Lifecycle) |
| **Branch Outlets** | Done / Done | Done / Done | Done / Done | Done / Missing | E2E (Playwright) | Partial (Delete UI Missing) |
| **Warehouses & Locations** | Done / Done | Done / Done | Done / Done | Done / Missing | E2E (Playwright) | Partial (Delete UI Missing) |
| **POS Cash Registers** | Done / Done | Done / Done | Done / Done | Done / Missing | E2E (Playwright) | Partial (Delete UI Missing) |
| **Dynamic Roles & RBAC** | Done / Done | Done / Done | Done / Done | Done / Done | E2E (Playwright) | Complete |
| **Staff & User Accounts** | Done / Done | Done / Done | Done / Done | Done / Missing | Unit (Backend) | Partial (Delete UI Missing) |
| **System Settings** | Done / Done | Done / Done | Done / Done | N/A / N/A | E2E (Playwright) | Complete |
| **Audit Logs** | N/A / N/A | Done / Done | N/A / N/A | N/A / N/A | E2E (Playwright) | Complete (Append-only) |
| **Units of Measure (UOM)** | Done / Done | Done / Done | Missing / Missing | Missing / Missing | Unit (Go Engine) | Done (PUT/DELETE, 8.4) |
| **Product Categories** | Done / Done | Done / Done | Done / Done | Done / Done | Unit & E2E | Complete (Hierarchy, Drawer UI, Conflict-Guarded Deletes) |
| **Product Groups / Combos (BOM)** | Done / Done | Done / Done | Done / Done | Done / Done | Unit & E2E | Complete (BOM Recipe, Drawer UI, POS Auto-Explosion) |
| **Product Master & Catalog** | Done / Done | Done / Done | Done / Done | Done / Done | E2E (Playwright) | Complete (Standard vs Service Types Supported) |
| **Bulk CSV/Excel Import** | Done / Done | Done / Done | N/A / N/A | N/A / N/A | Unit (Backend) | Complete (Template Streamer, Drag-and-Drop Ingest & Dry Run) |
| **Promotions & Coupons (BXGY)** | Done / Done | Done / Done | Done / Done | Done / Done | Unit & E2E | Complete (Domain 8 Engine, BXGY, Coupons, POS Real-Time Hook) |
| **Fiscal Years & Period Locks** | Done / Done | Done / Done | Done / Done | Missing / Missing | E2E (Playwright) | Partial |
| **Multi-Warehouse Stock Matrix** | N/A / N/A | Done / Done | N/A / N/A | N/A / N/A | E2E (Playwright) | Complete (Read view) |
| **Stock Adjustments (Write-offs)** | Done / Done | Done / Done | N/A / N/A | N/A / N/A | E2E (Playwright) | Complete |
| **Inter-Warehouse Transfers** | Done / Done | Done / Done | Done / Done | N/A / N/A | E2E (Playwright) | Complete (Dispatch/Receive) |
| **Stock Movement Ledger** | N/A / N/A | Done / Done | N/A / N/A | N/A / N/A | E2E (Playwright) | Complete (Read view) |
| **Customer Directory (CRM)** | Done / Done | Done / Done | Done / Done | Done / Missing | E2E (Playwright) | Partial (Delete UI Missing) |
| **Cashier Register Shift (POS)** | Done / Done | Done / Done | Done / Done | N/A / N/A | Go Postgres + Vitest + E2E | Complete (Postgres-backed shifts, safe drops, variance on close; open shift cached for API outages). No service worker, so the page itself cannot reload with no network |
| **POS Counter & Checkout** | Done / Done | Done / Done | N/A / N/A | N/A / N/A | Go Postgres + Vitest + E2E | Complete (orders, items, payments, stock ledger, journal, idempotent offline sync). Order history and returns done (8.2). Open: per-tender accounts |
| **Commercial Quotations** | Done / Done | Done / Done | Done / Done | Missing / Missing | Unit (Go CRM) | Partial |
| **Proforma Invoices** | Done / Missing | Done / Missing | Done / Missing | Missing / Missing | Unit (Go CRM) | Backend Only |
| **Commercial Tax Invoices** | Done / Stub | Done / Stub | Done / Stub | Missing / Missing | Unit & DB Int | Complete (PostgreSQL Invoices, Items, Payments) |
| **Sales Credit Notes** | Done / Stub | Done / Stub | N/A / N/A | Missing / Missing | Unit & DB Int | Complete (PostgreSQL Credit Notes & Items) |
| **Purchase Orders (Procurement)** | Done / Stub | Done / Stub | Done / Stub | Missing / Missing | Unit & DB Int | Complete (PostgreSQL POs & Line Items) |
| **Goods Received Notes (GRN)** | Done / Stub | Done / Stub | N/A / N/A | Missing / Missing | Unit & DB Int | Complete (PostgreSQL GRN, Landed Cost & Stock Inflow) |
| **Vendor Bills (3-Way Matching)** | Done / Stub | Done / Stub | Done / Stub | Missing / Missing | Unit & DB Int | Complete (PostgreSQL 3-Way Matching & Disbursements) |
| **Vendor Debit Notes** | Done / Missing | Done / Missing | N/A / N/A | Missing / Missing | Unit & DB Int | Complete (PostgreSQL Debit Notes & Allocations) |
| **Tax Categories & Rates** | Done / Stub | Done / Stub | Missing / Missing | Missing / Missing | Unit & DB Int | Complete (PostgreSQL Categories, Rates & Groups) |
| **General Ledger & Journal Entries** | Done / Stub | Done / Stub | Done / Stub | N/A / N/A | Unit & DB Int | Complete (PostgreSQL Accounts, Journal Entries & Lines) |
| **Fixed Assets & Depreciation** | Done / Stub | Done / Stub | Done / Stub | Missing / Missing | Unit & DB Int | Complete (PostgreSQL Fixed Assets & Depreciation Journals) |
| **Reports & BI Analytics** | N/A / N/A | Done / Stub | N/A / N/A | N/A / N/A | Unit & DB Int | Complete (PostgreSQL Aggregations: Sales, Aging, Valuation, Statements) |
| **WhatsApp Cloud API Messages** | Done / Stub | Done / Stub | N/A / N/A | Missing / Missing | Unit & DB Int | Complete (PostgreSQL WhatsApp Messages & Inbound Webhooks) |
| **Support Tickets** | Done / Stub | Done / Stub | Done / Stub | Missing / Missing | Unit & DB Int | Complete (PostgreSQL Support Tickets, Comments) |
| **User Profile & Credentials** | N/A / N/A | Done / Done | Done / Done | N/A / N/A | Unit (Backend) & E2E | Complete (Profile & Password Updates Supported) |

---

## 3. Detected Stubs, Incomplete Actions & Mocked Handlers

> **Historical snapshot from the first analysis; not re-audited.** Priorities 1-4 in section 6 resolved most of it, and the POS items were rewritten on 2026-11-28 (see section 0). Trust section 6 and the code over this section.

### Missing Core Features Discovered During Testing
- **Product Category Management:**
  - `backend/internal/catalog/handler.go` (Lines 65, 246–274): Only provides `GET /categories` (read-only list). Lacks `POST /categories`, `PUT /categories/{id}`, and `DELETE /categories/{id}`.
  - Frontend: No category management panel or route exists. Categories cannot be created, organized hierarchically, edited, or deleted; they only appear as an uneditable dropdown in product forms.
- **Product Groups / Combos / Assembly Kits (BOM):**
  - Database schema & Backend: No tables or domain models exist for Bill of Materials (BOM), bundle components, or product combos.
  - Operations: Unable to define bundles where component products are consumed from stock upon sale or assembly of the composite product group.
- **Product Type Differentiation (`product_type`):**
  - Database schema (`000002_catalog_inventory.up.sql`, line 71): Column `product_type` (`standard`, `service`, `composite`) is defined in PostgreSQL.
  - Backend `catalog/handler.go` & Frontend `inventory/index.vue`: Completely ignore `product_type`. Physical items and non-stock service items (e.g. labor, delivery fees, consulting) are treated identically, making it impossible to mark an item as a non-inventory Service.
- **Promotions, Discounts, Coupons & Buy Some Get Some (BXGY):**
  - Migration `000003_sales_procurement.up.sql` (lines 66–134) defines tables `promotions`, `promotion_rules`, `coupons`, and `coupon_redemptions`.
  - Zero backend code: No Go domain handler, routes, or rule evaluator exists for promotions.
  - Zero frontend code: No UI panel or modal exists to create or manage promotion rules, coupon codes, percentage/flat discounts, or BXGY offers.
- **Bulk Data Import (CSV / Excel):**
  - Zero endpoints or parsing utilities exist in Go or Nuxt 3 to import Product Categories, Products, Inventory levels, or initial Stock balances from CSV or XLSX spreadsheets.

---

### UI & Layout Anomalies (Changes & Bugs)
- **Redundant Secondary Sub-Sidebar in Inventory (`frontend/layouts/inventory.vue`):**
  - **Lines 18–93:** Renders an internal secondary `<aside class="w-full md:w-64 ...">` containing "Back to Dashboard", "Active Branch Scope", and duplicate links to Products, Stock, Transfers, and Ledger.
  - **Issue:** The primary application sidebar (`AppSidebar.vue`) already displays the full expandable navigation tree. This creates an unsightly and redundant double-sidebar layout on inventory pages that must be removed in favor of `layouts/default.vue`.
- **Redundant Double Sidebar in System Settings (`frontend/layouts/settings.vue`):**
  - **Lines 18–51:** Similary renders a secondary `<aside class="w-full md:w-64 ...">` for settings sub-navigation alongside the primary `AppSidebar.vue`, wasting horizontal canvas real estate and creating navigation friction.
- **Immediate Forced Logout on Access Token Expiry (Missing Refresh Flow):**
  - `frontend/composables/useApi.ts` (lines 54–63): As soon as any request receives a `401 Unauthorized` (access token TTL is 15 minutes), it immediately wipes the Pinia session (`authStore.clearAuth()`) and redirects to `/login`.
  - `backend/internal/auth/handler.go`: Does **not** implement `POST /api/v1/auth/refresh`. Even though `pkg/jwt` generates a 7-day refresh token, the frontend has no automatic interceptor (via Axios or `$fetch` retry) to obtain a fresh access token seamlessly before logging out the user.

---

### Backend In-Memory Mocks & Missing PostgreSQL Persistence
- `backend/cmd/gateway/main.go`:
  - **Lines 192–215:** 7 backend service handlers (`billing`, `procurement`, `tax`, `accounting`, `reports`, `whatsapp`, `support`) are mounted **without `authHandler.AuthMiddleware`**. These routes accept unauthenticated calls and fail to enforce tenant isolation (`organization_id = $1`).
- `backend/internal/accounting/handler.go`:
  - **Lines 41–45, 53–56:** In-memory maps `mockAccounts`, `mockEntries`, `mockYears`, and `mockAssets` guarded by `sync.RWMutex` replace database persistence.
  - **Lines 62–90 (`seedDefaultCOA`):** Hardcodes Chart of Accounts in Go memory instead of querying the `accounts` table.
  - **Lines 166–455:** `ListAccounts`, `CreateAccount`, `ListJournalEntries`, `PostJournalEntry`, `ReverseJournalEntry`, `GetTrialBalance`, `ListFiscalYears`, `CloseFiscalYear`, `ListFixedAssets`, and `DepreciateFixedAsset` read and write in-memory maps only. Zero SQL is executed.
- `backend/internal/billing/handler.go`:
  - **Lines 193–196, 203–205:** In-memory maps `mockInvoices`, `mockQuotations`, and `mockCreditNotes`.
  - **Lines 212–273 (`seedSampleData`):** Injects mock sample invoices in memory.
  - **Lines 333–739:** All invoice, quotation, payment, and credit note handlers operate solely on memory maps. Migrations `invoices`, `invoice_items`, `invoice_payments`, and `credit_notes` remain untouched.
- `backend/internal/procurement/handler.go`:
  - **Lines 193–197, 204–207:** In-memory maps `mockPOs`, `mockGRNs`, `mockVendorBills`, and `mockDebitNotes`.
  - **Lines 293–688:** All procurement handlers (`ListPurchaseOrders`, `CreatePurchaseOrder`, `ReceiveGRN`, `ListGRNs`, `ListVendorBills`, `CreateVendorBill`, `RecordVendorPayment`, `CreateDebitNote`) manipulate in-memory maps. Zero database interaction occurs with `purchase_orders`, `grns`, or `vendor_bills`.
- `backend/internal/tax/handler.go`:
  - **Lines 30–33, 41–43:** In-memory maps `mockCategories`, `mockRates`, and `mockGroups`.
  - **Lines 196–339:** `ListCategories`, `CreateCategory`, `ListRates`, `CreateRate`, `ListGroups`, `CreateGroup`, and `Calculate` operate exclusively on Go sync maps without reading or writing to `tax_rates` or `tax_groups` in PostgreSQL.
- `backend/internal/reports/handler.go`:
  - **Lines 20–34, 76–267 (`seedMockAnalytics`):** Pre-generates hardcoded sales summaries, cashier Z-reports, AR/AP aging buckets, valuation matrices, and balance sheets.
  - **Lines 270–758:** All 21 reporting endpoints return static in-memory data structures without executing PostgreSQL aggregation queries.
- `backend/internal/whatsapp/handler.go`:
  - **Lines 58–59, 87–135 (`seedMockMessages`):** Stores WhatsApp message logs in an in-memory map. No records are written to `whatsapp_messages` in PostgreSQL.
- `backend/internal/support/handler.go`:
  - **Lines 48–52, 86–173 (`seedMockSupport`):** Stores support tickets, ticket comments, chat channels, and messages in memory maps. Migrations `support_tickets`, `ticket_comments`, `chat_channels`, and `chat_messages` are never queried.
- `backend/internal/auth/handler.go`:
  - **Missing Endpoints:** Lacks `GET /api/v1/auth/me`, `PUT /api/v1/auth/profile`, `POST /api/v1/auth/change-password`, and `POST /api/v1/auth/refresh`.

---

### Frontend Stubs, Unwired Actions & Mocked Data
- `frontend/stores/posCart.ts`:
  - **Lines 442–480 (`completeCheckout`):** When online (`isOnline.value === true`), it immediately clears the cart and returns a fake receipt string. It **never calls `POST /api/v1/pos/orders`**, so completed sales are discarded without backend persistence or stock deduction.
  - **Lines 455–475:** Offline orders are stored in a volatile Vue ref (`offlineQueue.value`), **not IndexedDB**. A browser page reload destroys all queued offline transactions.
- `frontend/pages/index.vue` (Executive Dashboard):
  - **Lines 214–302:** KPIs and recent transactions are static hardcoded arrays; zero API calls are made to `/api/v1/reports/dashboard` or `/api/v1/pos/orders`.
  - **Lines 308, 313, 318, 377, 381, 385, 389:** Row actions and header buttons invoke browser `alert(...)` calls ("Exporting metrics...", "Sending digital receipt via WhatsApp...", "Navigating to General Ledger entry...", "Printing thermal receipt...").
  - **Lines 326, 332:** Quick action buttons link to dead routes `/sales/invoices/new` and `/procurement/orders/new` (both return 404).
- `frontend/pages/pos/index.vue` (Cashier POS Counter):
  - **Lines 1164–1246:** Product catalog (`catalogProducts`) is a hardcoded array in the Vue file. It does not fetch items from `/api/v1/catalog/products`.
  - **Lines 1248–1254:** Customer list (`customersList`) is hardcoded; does not fetch from `/api/v1/crm/customers`.
  - **Shift Operations:** Cashier shifts, safe drops, and session close modals only update client-side Pinia state without calling `/api/v1/pos/sessions/*`.
- `frontend/pages/sales/index.vue` (B2B Commercial Sales):
  - **Lines 869–950 (`loadInitialData`):** Invoices are hardcoded in the script.
  - **Lines 1036–1049 (`submitPayment`):** Mutates the local in-memory JavaScript array; never calls `/api/v1/billing/invoices/{id}/payments`.
  - **Lines 1069–1083 (`submitCreditNote`):** Mutates the local array; never calls `/api/v1/billing/invoices/{id}/credit-notes`.
  - **Lines 1295–1321 (`openCreateInvoiceDrawer`):** Instead of opening a creation form, it immediately injects a fake invoice into `invoices.value`.
- `frontend/pages/procurement/index.vue` (Vendor Procurement):
  - **Lines 607–663 (`loadInitialData`):** Hardcodes purchase orders, GRNs, and vendor bills. Zero HTTP requests are made anywhere in this component.
  - **Lines 721–736 (`submitGRN`):** Mutates local reactive state without calling `/api/v1/procurement/purchase-orders/{id}/grn`.
  - **Lines 749–762 (`submitDisbursement`):** Mutates local reactive state without calling `/api/v1/procurement/vendor-bills/{id}/payments`.
  - **Lines 771–780 (`openCreatePoModal`):** Unshifts a fake hardcoded PO into the local array without a form or backend submission.
- `frontend/pages/accounting/index.vue` (General Ledger):
  - **Lines 556–636:** Chart of accounts, journal entries, and fixed assets are static arrays. Zero API calls are executed.
  - **Lines 752–775 (`submitReversal`):** Mutates local array without invoking `/api/v1/accounting/journal-entries/{id}/reverse`.
  - **Lines 777–809 (`depreciateAsset`):** Performs depreciation arithmetic in browser memory and unshifts a fake journal entry without calling `/api/v1/accounting/fixed-assets/{id}/depreciate`.
- `frontend/pages/settings/taxes.vue` (Tax Engine):
  - **Lines 430–592:** Statutory tax rates and tax groups are hardcoded in Vue refs; creating a rate only pushes to the local array with zero API calls.
- `frontend/pages/reports/index.vue` (Analytics):
  - **Lines 1082–1360:** All 7 reporting domain views use static mock arrays and objects. Zero backend endpoints are called.
- `frontend/pages/whatsapp/index.vue` (WhatsApp Cloud API):
  - **Lines 363–432:** Templates and message logs are hardcoded; sending a message appends to a local array without calling `/api/v1/whatsapp/send`.
- `frontend/pages/support/index.vue` (Tickets & Internal Chat):
  - **Lines 576–680:** Tickets and chat messages are hardcoded; creating a ticket or sending a comment modifies local state with zero API calls.
- `frontend/pages/profile.vue` (User Profile):
  - **Lines 248, 286:** Calls `PUT /api/v1/auth/profile` and `POST /api/v1/auth/change-password`, both of which fail because the backend router does not implement them.
- `frontend/pages/settings/branches.vue`, `warehouses.vue`, `registers.vue`, `users.vue`:
  - Handlers implement `DELETE /settings/{branches,warehouses,registers,users}/{id}`, but the Vue UI has no delete buttons or confirmation dialogs wired up.
- `frontend/pages/crm/index.vue`:
  - Backend implements `DELETE /crm/customers/{id}`, but the CRM page provides no delete action.

---

## 4. Interface & Architectural Inconsistencies

1. **Security & Middleware Bypass on 7 Core Modules:**
   - In `backend/cmd/gateway/main.go`, `authHandler.AuthMiddleware` is applied only to `catalog`, `inventory`, `pos`, `crm`, and `settings`.
   - `billing`, `procurement`, `tax`, `accounting`, `reports`, `whatsapp`, and `support` handlers have **no authentication middleware attached**. Anyone can invoke them without credentials, and tenant boundaries (`organization_id = $1`) cannot be verified.
2. **Database Persistence vs In-Memory Duality:**
   - The platform has a split personality: while Auth, Settings, Catalog, Inventory, and CRM interact with PostgreSQL 16 via `jackc/pgx/v5`, the remaining domains (Billing, Procurement, Tax, Accounting, Reports, WhatsApp, Support) operate strictly on Go in-memory maps (`sync.RWMutex`). Any container or server restart resets those modules back to seed state.
3. **Double Sidebar Layout Degradation:**
   - Both `inventory.vue` and `settings.vue` layouts introduce redundant secondary sub-sidebars alongside `AppSidebar.vue`. This causes horizontal cramping, duplicate active route indications, and inconsistent UI patterns.
4. **Pinia Store Architecture Fragmentation:**
   - `AGENTS.md` mandates dedicated Pinia stores for `posCart`, `auth`, `permissions`, `chat`, `tickets`, and `register`.
   - In practice, only `auth.ts` and `posCart.ts` exist. Permissions is an isolated composable (`usePermissions.ts`), chat and ticket states are stored locally inside `pages/support/index.vue`, and register state is partially coupled to `posCart.ts`.
5. **Dead Routing & Broken Navigation:**
   - `frontend/pages/index.vue` contains action buttons pointing to `/sales/invoices/new` and `/procurement/orders/new`. Because Nuxt 3 uses file-based routing and only `/sales/index.vue` and `/procurement/index.vue` exist, these links navigate to 404 pages.
6. **Contract Mismatches:**
   - `frontend/pages/profile.vue` attempts to call `PUT /api/v1/auth/profile` and `POST /api/v1/auth/change-password`, which are not declared on the backend router.
   - `frontend/pages/sales/index.vue` defines a local `Invoice` interface that diverges from the backend `billing.Invoice` DTO (missing tax breakdown fields, different date formats).
7. **Double-Entry Accounting Invariant Violation:**
   - `AGENTS.md` Section 4.4 specifies that every completed POS checkout, finalized invoice, or inventory adjustment must generate a balanced journal entry ($\sum \text{Debits} = \sum \text{Credits}$). Currently, neither the POS checkout handler nor the inventory transfer/adjustment handler posts journal entries into `journal_entries` or `journal_lines`.

---

## 5. Test Suite Deficits

> **Update 2026-11-28:** Vitest is installed and runs (36 tests). POS checkout/shift now have real coverage: Go tests against Postgres (throwaway org, cleaned up), and 7 Playwright tests (`pos_checkout.spec.ts`). Billing and accounting posting have Postgres tests. Older `Test<Domain>PostgresIntegration` tests still default to the dev DB and skip silently; the other deficits below remain.

1. **Unit Testing Framework Deficit (Frontend):**
   - In `frontend/package.json`, `"test:unit": "echo 'Vitest unit tests ready'"`.
   - `vitest` is not installed in `devDependencies`. The unit tests written in `frontend/tests/unit/posCart.spec.ts` and `frontend/tests/unit/useBarcodeScanner.spec.ts` cannot be executed by any automated test runner.
2. **False Backend Test Coverage (Integration Fallacy):**
   - The Go backend reports passing tests across `internal/accounting`, `internal/billing`, `internal/procurement`, `internal/reports`, `internal/support`, `internal/tax`, and `internal/whatsapp`.
   - However, because these handlers use in-memory mock structs, the tests merely assert in-memory map mutations. They do **not** validate PostgreSQL queries, foreign key constraints, table column types, migration integrity, or ACID transaction rollbacks.
3. **E2E Playwright Deficits (8 Modules Completely Uncovered):**
   - Current Playwright tests only cover Auth (`auth.spec.ts`), Settings/RBAC (`settings_rbac.spec.ts`), CRM Customers (`crm_sales.spec.ts`), and Inventory Catalog/Stock Matrix (`inventory_sync.spec.ts`).
   - The following workflows have **zero** E2E test coverage:
     - POS Counter cashier checkout, barcode wedge scan, and cart parking (`pages/pos/index.vue`).
     - Commercial sales invoice creation, payment recording, and credit notes (`pages/sales/index.vue`).
     - Vendor PO creation, GRN receipt with landed cost, and 3-way matching (`pages/procurement/index.vue`).
     - Tax calculation rules, VAT, split GST, and compound cess (`pages/settings/taxes.vue`).
     - Double-entry journal entry posting, reversal, and depreciation (`pages/accounting/index.vue`).
     - Business intelligence reports, filtering, and export (`pages/reports/index.vue`).
     - WhatsApp Cloud API webhook intake and template dispatch (`pages/whatsapp/index.vue`).
     - Support ticketing, SLA countdowns, and internal chat (`pages/support/index.vue`).

---

## 6. Actionable Implementation Backlog (For Future AI Sessions)

### Priority 1: Backend Persistence & Auth Middleware
- [x] **Task 1.1 (Security):** Applied `authHandler.AuthMiddleware` to all routes mounted in `backend/cmd/gateway/main.go` (`billing`, `procurement`, `tax`, `accounting`, `reports`, `whatsapp`, `support`), while preserving public WhatsApp webhook callback endpoint. (Completed)
- [x] **Task 1.2 (Auth & Silent Refresh):** Implemented `POST /api/v1/auth/refresh` in `backend/internal/auth/handler.go` with `ValidateRefreshToken` and rotated session handling.
- [x] **Task 1.3 (Frontend Token Refresh Interceptor & Proactive Rotation):** Updated `frontend/composables/useApi.ts` single-flight retry, proactive background refresh timer in `auth.ts`, and tab focus/visibility listeners to prevent token expiration auto-logouts. (Completed)
- [x] **Task 1.3B (User Profile & Credentials API):** Implemented `PUT /api/v1/auth/profile` and `POST /api/v1/auth/change-password` (plus `PUT /api/v1/auth/password`) in `backend/internal/auth/handler.go` with email uniqueness verification and password strength hashing against PostgreSQL `users` table. (Completed)
- [x] **Task 1.4 (Billing DB Persistence):** Refactored `backend/internal/billing/handler.go` with PostgreSQL queries and transactions (`jackc/pgx/v5`) for `invoices`, `invoice_items`, `invoice_payments`, `credit_notes`, `credit_note_items`, and `quotations` conversion with tenant isolation (`organization_id = $1`), row locking (`FOR UPDATE`), and verified with `TestBillingPostgresIntegration`. (Completed)
- [x] **Task 1.5 (Procurement DB Persistence):** Refactored `backend/internal/procurement/handler.go` with PostgreSQL queries and transactions (`jackc/pgx/v5`) across `purchase_orders`, `purchase_order_items`, `goods_received_notes`, `grn_items`, `stock_levels`, `vendor_bills`, `vendor_bill_payments`, and `debit_notes` with landed cost allocation, 3-way matching, row-level locking (`FOR UPDATE`), and verified with `TestProcurementPostgresIntegration`. (Completed)
- [x] **Task 1.6 (Tax DB Persistence):** Refactored `backend/internal/tax/handler.go` with PostgreSQL queries across `tax_categories`, `tax_rates`, `tax_groups`, and `tax_group_items` with tenant boundaries (`organization_id = $1`), compound tax resolution, and verified with `TestTaxPostgresIntegration`. (Completed)
- [x] **Task 1.7 (Accounting DB & Journal Triggers):** Refactored `backend/internal/accounting/handler.go` and `service.go` to persist to PostgreSQL `accounts`, `journal_entries`, `journal_lines`, `fiscal_years`, and `fixed_assets` with tenant boundaries (`organization_id = $1`). Wired automatic double-entry balanced journal generation into completed POS checkout orders (`pos/handler.go`), sales invoices, and customer payments (`billing/handler.go`). Verified with `TestAccountingPostgresIntegration`. (Completed)
- [x] **Task 1.8 (Reports DB):** Refactored `backend/internal/reports/handler.go` to execute real SQL aggregation queries (`SUM`, `COUNT`, `DATE_TRUNC`, AR/AP aging interval buckets) across `pos_orders`, `pos_order_payments`, `pos_returns`, `invoices`, `vendor_bills`, `stock_levels`, and `journal_lines` with tenant boundaries (`organization_id = $1`), CSV and thermal exports, and verified with `TestReportsPostgresIntegration`. (Completed)
- [x] **Task 1.9 (WhatsApp & Support DB):** Refactored `backend/internal/whatsapp/handler.go` and `backend/internal/support/handler.go` to persist into PostgreSQL `whatsapp_messages`, `support_tickets`, `ticket_comments`, `chat_channels`, and `chat_messages` with tenant boundary enforcement (`organization_id = $1`), Meta webhook ingestion, and verified with `TestWhatsAppPostgresIntegration` and `TestSupportPostgresIntegration`. (Completed)

### Priority 2: Catalog Master, Categories, Product Groups & Bulk Import
- [x] **Task 2.1 (Product Categories CRUD):** Implemented full CRUD endpoints in `backend/internal/catalog/handler.go` (`GET`, `POST`, `PUT`, `DELETE /catalog/categories` with conflict guarding) and built dedicated `frontend/pages/inventory/categories.vue` with `BaseDrawer` create/edit forms. (Completed)
- [x] **Task 2.2 (Product Groups & Bundles / BOM):** Authored migration `000005_product_groups.up.sql` (`product_groups`, `product_group_items`), implemented composite product group CRUD in `catalog/groups.go`, auto-inventory explosion upon sale in `pos/handler.go`, and built `frontend/pages/inventory/groups.vue` with BOM recipe viewer. (Completed)
- [x] **Task 2.3 (Product Type Support):** Updated backend product schemas and frontend forms to allow selecting `product_type` (`service` vs `standard`/physical product), bypassing warehouse stock deductions for services. (Completed)
- [x] **Task 2.4 (Promotions, Discounts & Coupons Engine):** Implemented backend engine and routes (`POST/GET/PUT/DELETE /api/v1/promotions`, `/coupons`, `/evaluate`) in `backend/internal/promotions/`. Built `frontend/pages/inventory/promotions.vue` and hooked `posCart.ts` and `pos/index.vue` for real-time promotion and coupon evaluation. (Completed)
- [x] **Task 2.5 (Bulk CSV / Excel Import):** Built backend ingestion engine (`GET /catalog/import/template`, `POST /catalog/import`) with dry run validation and frontend drag-and-drop `BulkImportModal.vue`. (Completed)

### Priority 3: UI Layout Streamlining & POS Integration
- [x] **Task 3.1 (Remove Inventory Sub-Sidebar):** Refactor `frontend/layouts/inventory.vue` and switch inventory pages to `layouts/default.vue` to eliminate the redundant secondary sub-sidebar, relying solely on `AppSidebar.vue`. (Completed)
- [x] **Task 3.2 (Streamline Settings Layout):** Streamlined `frontend/layouts/settings.vue` and migrated all 12 settings sections to `AppSidebar.vue`. (Completed)
- [x] **Task 3.2B (BaseDrawer Standardization):** Replaced all Create/Edit modal popups across the system (Inventory, Settings, Procurement, Accounting) with standardized right slide-over `BaseDrawer.vue`. (Completed)
- [x] **Task 3.3 (POS Checkout Wiring):** In `frontend/stores/posCart.ts`, updated `completeCheckout()` in online mode to send `POST /api/v1/pos/orders` with line items, multi-tender payments, cashier session ID, subtotal, taxes, discounts, and customer details, capturing backend order numbers and clearing cart/payments, verified with Vitest unit tests. (Completed)
- [x] **Task 3.4 (POS Catalog API):** In `frontend/pages/pos/index.vue`, replaced hardcoded static arrays with reactive `ref`s initialized with offline fallbacks, connected `fetchCatalog()` and `fetchCustomers()` via `useApi` to `GET /catalog/products?status=active` and `GET /crm/customers`, with skeleton loading states and variant flattening. (Completed)
- [x] **Task 3.5 (POS Offline Storage):** Implemented persistent browser `IndexedDB` storage via `frontend/utils/posIndexedDB.ts` (`invostar_pos_db` with `offline_orders` and `parked_carts` stores), integrated store hydration (`loadOfflineQueue()`, `loadParkedCarts()`) and automatic persistence in `frontend/stores/posCart.ts`, verified with Vitest unit tests surviving simulated restarts and batch sync cleanup. (Completed)
- [x] **Task 3.6 (Sales Invoicing Wiring):** In `frontend/pages/sales/index.vue`, wired invoices and quotations to `api.get('/billing/invoices')` and `api.get('/billing/quotations')`, implemented `BaseDrawer` for Create Commercial Tax Invoice connected to `api.post('/billing/invoices')`, wired payment recording and credit notes to backend endpoints (`/billing/invoices/:id/payments`, `/billing/invoices/:id/credit-notes`), with live mathematical totals, skeleton loading, and offline fallbacks. (Completed)

### Priority 4: Procurement, Accounting & Settings UI Wiring
- [x] **Task 4.1 (Procurement UI Wiring):** In `frontend/pages/procurement/index.vue`, replaced mock arrays with `useApi` calls to `/procurement/purchase-orders`, `/procurement/grns`, and `/procurement/vendor-bills`. Built full-featured `BaseDrawer` for Create Purchase Order with dynamic catalog line items, supplier & warehouse dropdowns, live subtotal/tax/grand-total calculations. Wired GRN intake drawer with freight/customs landed cost allocations to `POST /api/v1/procurement/purchase-orders/:id/grn`. Wired vendor disbursement modal to `POST /api/v1/procurement/vendor-bills/:id/payments`. Verified backend and frontend test suites pass 100%. (Completed)
- [x] **Task 4.2 (Accounting UI Wiring):** In `frontend/pages/accounting/index.vue`, replaced mock arrays with `useApi` calls to `/accounting/accounts`, `/accounting/journal-entries`, `/accounting/trial-balance`, and `/accounting/fixed-assets`. Built `BaseDrawer` for Post Balanced Journal Entry with dynamic debit/credit lines, invariant equality verification, and account selectors. Wired journal reversal modal to `POST /api/v1/accounting/journal-entries/:id/reverse`. Wired fixed asset straight-line depreciation to `POST /api/v1/accounting/fixed-assets/:id/depreciate`. Built `BaseDrawer` for Create Ledger Account in COA. Verified backend and frontend test suites pass 100%. (Completed)
- [x] **Task 4.3 (Taxes UI Wiring):** In `frontend/pages/settings/taxes.vue`, connected tax rate, group, and category tables to `api.get('/tax/rates')`, `api.get('/tax/groups')`, and `api.get('/tax/categories')`. Built `BaseDrawer` for New Statutory Tax Rate with compound cascading options connected to `POST /api/v1/tax/rates`. Built `BaseDrawer` for New Tax Group & Jurisdiction Bundle with rate selection and default inclusive pricing connected to `POST /api/v1/tax/groups`. Added backend resilient auto-resolution for default category and code slugification. Verified backend and frontend test suites pass 100%. (Completed)
- [x] **Task 4.4 (Reports UI Wiring):** In `frontend/pages/reports/index.vue` and `frontend/pages/index.vue`, replaced hardcoded analytics with `api.get('/reports/*')` and `/reports/dashboard`. Fixed dead navigation links (`/sales/invoices/new`, `/procurement/orders/new`) on the dashboard by rerouting to `/sales?action=new` and `/procurement?action=new` with automated drawer opening. Connected all 7 reporting tabs (Sales & POS, AR, AP, Inventory, Tax, Financials, Audit) and dynamic CSV stream exports to backend endpoints. Verified backend and frontend test suites pass 100%. (Completed)
- [x] **Task 4.5 (WhatsApp & Support UI Wiring):** In `frontend/pages/whatsapp/index.vue` and `frontend/pages/support/index.vue`, wired real-time message sending, template fetching, and ticket lifecycle changes to `/whatsapp/*` and `/support/*`. Connected outbound dispatch composer, HSM templates, live feed audit, ticket detail drawers with comment/note thread posting, status transition state machine, and real-time team channel messaging with robust PostgreSQL foreign key and in-memory fallbacks. Verified backend and frontend test suites pass 100%. (Completed)
- [x] **Task 4.6 (CRUD Symmetry):** Added delete/deactivate action buttons and `BaseConfirmDialog` deletion confirmation modals to `branches.vue`, `warehouses.vue`, `registers.vue`, `users.vue`, and `crm/index.vue` to expose the backend `DELETE` endpoints (`/settings/branches/:id`, `/settings/warehouses/:id`, `/settings/registers/:id`, `/settings/users/:id`, `/crm/customers/:id`). Verified full table updates, feedback toasts, and 100% test pass rate across backend and frontend suites. (Completed)

### Priority 5: Testing & Tooling Infrastructure
- [x] **Task 5.1 (Vitest Setup):** Installed `vitest`, `@vue/test-utils`, and `jsdom`. Configured `vitest.config.ts`, added `"test:unit": "vitest run"` in `package.json`, and authored unit suites for `posCart.spec.ts`, `auth.spec.ts`, and `useBarcodeScanner.spec.ts` (17/17 tests passing 100%). (Completed)
- [x] **Task 5.2 (Backend Integration Tests):** DONE (verified 2026-12-23): Real PostgreSQL integration tests on scratch `invostar_test` (`internal/testdb`) across `billing`, `procurement`, `tax`, `accounting`, `reports`, and `support`. Removed remaining DB-mode demo-data fallbacks in `reports/handler.go` (`GetDashboard` `top_products`, `GetLowStockReport`, `GetABCClassification`) and wired `GetBatchExpiryReport` directly to `stock_batches`.
  - DONE (branch `test/reports-integration`): billing, accounting, procurement, tax, reports, whatsapp and support already had a `Test<Domain>PostgresIntegration` on the throwaway-org harness, but the reports one only checked HTTP 200 on an empty organization. New `reports/reports_db_test.go` asserts values and tenant isolation: AR aging buckets, customer statement (void invoices excluded, other tenant gets 404), P&L and balance sheet figures from real journals, and empty reports for an empty organization. It exposed that AR aging, the customer statement, P&L, balance sheet and tax net liability returned demo data whenever the query found nothing (an empty organization saw net sales of 145,300) and discarded query errors; those five now return real or empty results and answer 500 on a failed query. The tax report's input-tax query referenced a column that does not exist (`purchase_order_items.tax_amount`) and had always failed silently; it now sums `purchase_orders.tax_amount` for approved or received POs.
  - TODO: the other reports (dashboard, sales, tender, heatmap, AP aging, funnel, inventory, 3-way match) use the same "empty result means demo data" pattern and were not changed; the balance sheet still takes equity as assets minus liabilities instead of reading equity and result accounts; whatsapp and support integration tests are still shallow (send/persist only).
- [x] **Task 5.3 (Playwright E2E POS & Catalog):** Authored `frontend/tests/e2e/pos_checkout.spec.ts` and `frontend/tests/e2e/catalog_promotions.spec.ts` covering barcode search, cart management, promotion evaluation, cart parking/recall, payment tenders, and ESC/POS receipt generation. (Completed)
- [x] **Task 5.4 (Playwright E2E Accounting & Billing):** Author `frontend/tests/e2e/accounting_ledger.spec.ts` testing quotation conversion to invoice, payment recording, automated journal posting, and trial balance balance check.
  - DONE (branch `test/accounting-e2e`): one spec drives quotation, send, accept, convert, then pay in full through the UI, and asserts before/after trial-balance differences through the API: issuing moves AR, tax payable and B2B revenue by the invoice's own amounts; paying returns AR to its start and puts the total in cash/bank; the trial balance stays balanced; the invoice's journal entries each have lines and balance. Verified on an isolated stack with `crm_sales.spec.ts` (10/10). Not seen red against broken code (only against a wrong locator). Not covered: manual journal posting, period close, reversals.

### Priority 6: B2B Sales & Procurement Completeness
- [x] **Task 6.1 (Sales Proforma Invoices & Quotation Editing UI):** In `frontend/pages/sales/index.vue`, add a dedicated **Proforma Invoices** tab wired to `/crm/proforma`, `/crm/proforma/:id/advance-payment`, and `/crm/proforma/:id/finalize` (with advance deposit modal and finalization to Tax Invoice). Add **Edit Quotation** drawer (`PUT /crm/quotations/:id`), **Reject/Expire** status actions, and **Quotation PDF/Print preview**.
  - DONE (branch `feat/sales-proforma-quotes`, part 1, quotations): `PUT /crm/quotations/{id}` rewritten (`quotations.go`): draft or sent only (409 otherwise), one transaction, totals in decimal, every line checked against the organization's products and units, a failed line aborts the edit, `quotation.edit` audit row; customer and branch are locked. `POST /crm/quotations` uses the same helpers (it used to skip a line that failed to insert and accepted another organization's customer or product). `PATCH /crm/quotations/{id}/status` now follows a lifecycle (draft→sent→accepted, reject/expire from draft or sent, reopen to draft; `converted` only via the convert endpoints) with 409 `INVALID_TRANSITION`, and adds `expired`. `POST /billing/quotations/{id}/convert` refuses rejected or expired quotations (409 `QUOTATION_CLOSED`). Sales page: Edit (reuses the quotation drawer), Reject, Expire, Reopen, print preview (no hard-coded company or bank details), and failures from status changes and "To Proforma" are shown instead of swallowed. Tests: `crm/quotations_db_test.go`, `billing` convert test, `quotation_lifecycle.spec.ts`.
  - DONE (part 2, proforma): `backend/internal/crm/proforma.go` rewritten with `decimal.Decimal`, `FOR UPDATE` row locks, `NextDocumentSequenceTx` (`SeqProforma`), advance payments posting `Dr Cash/Bank, Cr AR` (`proforma_advance`), and `FinalizeProforma` delegating to `billing.IssueInvoiceFromQuotationTx` (`backend/internal/billing/proforma_helper.go`) to copy quotation lines, deduct stock, post sale + COGS journals, and net `advance_paid_amount` into `paid_amount`/`balance_due` (proformas without a quotation return 422 `QUOTATION_REQUIRED`; double-finalize returns 409). `frontend/pages/sales/index.vue` adds the **Proforma Invoices** tab, **Advance** payment modal, and **Finalize** action. Tested in `crm/proforma_db_test.go`.
- [x] **Task 6.2 (Sales Credit Notes Ledger & Inventory Action UI):** In `frontend/pages/sales/index.vue`, add a **Credit Notes** tab wired to `GET /billing/credit-notes`, and upgrade the Credit Note modal to support item-level return quantities, `inventory_action` selection (`restock`, `quarantine_damaged`, `write_off`), and settlement mode (allocate to invoice, store credit, or direct bank/cash refund).
- [x] **Task 6.3 (Procurement Vendor Bill Creation & Debit Notes UI):** In `frontend/pages/procurement/index.vue`, add a **Record Vendor Bill** `BaseDrawer` wired to `POST /procurement/vendor-bills` (linking PO/GRN with 3-way match variance flagging), add a **Debit Notes** tab wired to `GET /procurement/debit-notes`, and add an **Issue Debit Note** drawer/action on vendor bills wired to `POST /procurement/vendor-bills/:id/debit-notes`.
  - *DONE (feat/procurement-vendors-bills):* `VendorBillDrawer.vue` (PO-linked 3-way match, variance toast), Debit Notes tab, `DebitNoteDrawer.vue`; backend hardening: vendor/PO tenant check and total>0 on bills, amount>0 on debit notes, checked bill update. OPEN: debit note amount is not capped at bill balance; page still has legacy offline fallback data for PO/GRN/bills.
- [x] **Task 6.4 (Vendor / Supplier CRUD — Backend & Frontend):** In `backend/internal/procurement/handler.go`, implement `POST /procurement/vendors`, `PUT /procurement/vendors/{id}`, and `DELETE /procurement/vendors/{id}` with tenant isolation (`organization_id = $1`). In `frontend/pages/procurement/index.vue`, add a **Vendors** tab with `BaseDrawer` create/edit forms (name, tax ID, payment terms, email, phone, address) and `BaseConfirmDialog` deactivation.
  - *DONE (feat/procurement-vendors-bills):* `backend/internal/procurement/vendors.go` (POST/PUT/DELETE `/vendors`, `procurement:vendor:manage`, soft deactivate, tenant-scoped, tests in `vendors_test.go`); `components/procurement/VendorDrawer.vue` + Vendors tab + confirm dialog.
  - DONE (branch `feat/sales-credit-notes`, migration `000019`): sales page has a **Credit Notes** tab (`CreditNotesLedger.vue`, `GET /billing/credit-notes`, click a row for lines via new `GET /billing/credit-notes/{id}`) and the old amount-only modal is replaced by `CreditNoteDrawer.vue`: per-line return quantities (capped client-side at sold minus already credited; `GET /billing/invoices/{id}` items now carry `credited_quantity`), per-line `inventory_action`, and a price-adjustment (amount-only) mode. Backend (`handler.go`): quantities are capped at what was sold (per invoice line, or per product when no line is given; 422 `EXCEEDS_SOLD_QUANTITY`), and cumulative credit notes are capped at the invoice total (400 `EXCEEDS_INVOICE`), both under the invoice `FOR UPDATE` lock; `inventory_action` is validated (`restock` puts stock back and reverses COGS; `quarantine_damaged` and `write_off` change neither stock nor COGS, so the cost stays expensed); line totals are rounded per line. Settlement `settlement_mode`: `allocate` (reduce `balance_due`, excess kept as store credit), `store_credit` (invoice untouched, whole amount added to `customers.store_credit_balance`), `refund` (balance first, the rest paid back; needs `refund_method` cash or bank_transfer; posts `credit_note_refund` Dr 1200 AR / Cr 1010 or 1020). Old requests with only `allocate_to_invoice` still work. Tests: `billing/credit_notes_db_test.go` (caps, actions, settlement, refund rollback, tenant isolation), `tests/unit/creditNote.spec.ts`.
  - DONE (6.2 store credit spending): `billing.recordInvoicePaymentTx` (`payments.go`) now supports `payment_method = "store_credit"`, locking the customer row, deducting `customers.store_credit_balance` (422 `INSUFFICIENT_STORE_CREDIT` on overdraft), and settling the invoice without a duplicate cash/bank journal since AR already holds the credit; `crm` customer DTOs expose `store_credit_balance`, and `sales/index.vue` + `AllocatePaymentDrawer.vue` offer `Store Credit` as a payment method. Tested in `TestSpendStoreCreditOnInvoice`. Remaining minor notes: quarantined goods are not tracked in a separate quarantine bin, item-line price/tax on credit notes are capped through the invoice total, and there is no manager approval step for large credit notes.
- [x] **Task 6.5 (Purchase Order Lifecycle, Detail View & Printable PO PDF):** In `backend/internal/procurement/handler.go` + `po_lifecycle.go`, added `PUT /procurement/purchase-orders/{id}` (edit draft PO, `procurement:po:create`), `PATCH /procurement/purchase-orders/{id}/status` (`draft`/`approved`/`cancelled` lifecycle with receipt guard and `audit_logs`, `procurement:po:approve`), and `status` support on `POST /purchase-orders` (`draft` or `approved`, plus `PO_NOT_APPROVED` guard on `ReceiveGRN`). In `frontend/pages/procurement/index.vue`, added **PoDetailDrawer** (ordered vs. received items, edit/approve/cancel/reopen/receive actions), **Save as Draft** / **Edit Draft** support, and **PoPrintModal** (branded printable PO document). Tested in `procurement/po_lifecycle_db_test.go`.
- [x] **Task 6.6 (Item-Level Partial GRN, Batch/Expiry & Rejection):** Added migration `000021_grn_rejected_qty` (`grn_items.quantity_rejected`, `rejection_reason`), upgraded `ReceiveGRN` in `backend/internal/procurement/handler.go` to process per-line `quantity_received`, `quantity_rejected`, `rejection_reason`, `batch_number`, and `expiry_date` (`YYYY-MM-DD` / RFC3339), compute `partially_received` vs `received` PO status, and record `stock_ledger_entries` (`grn`). Built `frontend/components/procurement/GrnReceiveDrawer.vue` with per-line received/rejected/batch/expiry/reason inputs and landed cost allocation. Tested in `procurement/grn_partial_db_test.go`.
- [x] **Task 6.7 (Invoice Void/Cancel, Payment History & Multi-Invoice Settlement):** In `backend/internal/billing/handler.go`, implement `POST /billing/invoices/{id}/cancel` (with reversing journal entry and stock restock) and `PUT /billing/invoices/{id}` (edit draft/unpaid). In `frontend/pages/sales/index.vue`, add **Void/Cancel Invoice** with `BaseConfirmDialog`, display payment history inside the Invoice detail/PDF modal, add **Multi-Invoice Wire Allocation**, and add a **"Send via WhatsApp"** button wired to `/whatsapp/send` (`b2b_invoice_dispatch`).
  - DONE (branch `feat/invoice-cancel`): `POST /billing/invoices/{id}/cancel` (`invoicing:invoice:cancel`; refused with payments, credit notes or a closed period; reverses the invoice's own journal lines; writes `audit_logs`), void button with confirm dialog, payment history in the invoice preview, mock invoices and fake-success fallbacks removed from the sales page, voided invoices excluded from the customer statement and quote funnel.
  - DONE (branch `fix/sales-invoice-lines`): invoice and quotation forms pick catalog products (price, unit, tax rate); issuing or converting an invoice takes stock from its warehouse (composites by component, services skipped, `pos.prevent_negative_stock` honoured by branch/organization, 409 `INSUFFICIENT_STOCK`); void returns it; credit-note restock restocks composite components.
  - DONE (branch `fix/sales-invoice-lines`): `PUT /billing/invoices/{id}` (`invoicing:invoice:create`; no `edit` key exists in the registry yet): refused with payments, advances, credit notes, a void invoice or a closed period; in one transaction it reverses the invoice's net journals (`invoice_edit`, `invoice_cogs_edit`) and stock (`invoice_edit`), replaces the lines and books and issues them again, then writes an `invoice.edit` audit row. A void after an edit reverses the net, not just the first posting. The sales page has an Edit button that reuses the create drawer (branch locked). Number, branch and creation date stay; an invoice issued before stock deduction takes its full quantities out on its first edit.
  - DONE (branch `fix/sales-invoice-lines`): `POST /billing/payments/allocate` (`invoicing:payment:record`): one receipt split across several invoices of one customer, all or nothing (any invoice that cannot take its share rolls everything back; mismatched customer 422, duplicate invoice, void invoice, over-balance and unknown invoice refused). Each invoice gets its own payment row sharing the reference code and its own settlement journal; `RecordPayment` now shares the same helper (a closed period now answers 409 `PERIOD_CLOSED` instead of 500). Sales page: "Allocate Payment" drawer (`AllocatePaymentDrawer.vue`) with oldest-due-first fill. Also fixed the invoice list dropping `customer_id`/`notes`, which made Edit open on the first customer.
  - DEFERRED: Send via WhatsApp (`/whatsapp/send`, `b2b_invoice_dispatch`). Blocked outside the code: Meta's WhatsApp Business API activation and its terms for India are changing and need a paid account, so it cannot be configured or tested yet. Pick it up once the account is active.
  - OPEN: (1) `/crm/quotations/{id}/convert-invoice` and proforma conversion still create invoices with no journal and no stock movement (the sales page no longer calls the first). (2) Invoices issued before stock deduction never took stock out, yet a credit-note restock on them still adds it. (3) DONE in `feat/sales-credit-notes`: credit-note quantities are now capped at what was sold. (4) Sales invoices and converted quotations use the oldest warehouse unless one is sent.
- [x] **Task 6.8 (Delivery Challans & Multi-Currency FX Support):** Added migration `000022_delivery_challans_and_fx` (`delivery_challans`, `delivery_challan_items`, plus `currency_code`/`exchange_rate` on `quotations`, `invoices`, `purchase_orders`, `vendor_bills`, and `settlement_exchange_rate`/`realized_fx_gain_loss` on `invoice_payments` and `vendor_bill_payments`). Implemented Delivery Challans CRUD/dispatch/deliver/cancel in `billing/challans.go` (`SeqDeliveryChallan`) and realized FX gain (`4080`) / loss (`6040`) posting via `accounting.PostFXSettlementTx` (`accounting/fx.go`) on invoice and vendor bill settlements. Wired `DeliveryChallansTab.vue`, currency/FX rate inputs, and realized FX previews in `sales/index.vue`, `procurement/index.vue`, and `VendorBillDrawer.vue`. Tested in `billing/challans_fx_db_test.go` and `procurement/fx_db_test.go`.

### Priority 7: Team Chat & Support Ticket Completeness
- [x] **Task 7.1 (Support Ticket Assignment, Filters, Dynamic KPIs & `BaseDrawer` Standardization):** In `backend/internal/support/handler.go`, add `PATCH /support/tickets/{id}/assign` and extend `GET /support/tickets` with search (`q`), `category`, `source`, and `assigned_to` filters plus `assigned_user_id` / `branch_id` / `customer_id` on `CreateTicket`. In `frontend/pages/support/index.vue`, replace `BaseModal` with `BaseDrawer` for ticket detail and creation, add staff assignment selector, include `pending_internal` status, add search/priority/category filters, and compute Avg Resolution Time & SLA compliance dynamically.
  - DONE (branch `feat/support-tickets-assign`, migration `000017`): ticket handlers now use Postgres only when a pool is wired (the old silent fall-back to the in-memory maps on any SQL error, which hid a broken `users.name` query, is gone; mock mode remains for `NewHandler(nil)`). Added `PATCH /support/tickets/{id}/assign` (`tickets:ticket:manage`), `GET /support/assignees` (`tickets:ticket:view`), `q`/`category`/`source`/`assigned_to` (`me`, `unassigned`, user id) filters, and `assigned_user_id`/`branch_id`/`customer_id` on create; every referenced user/branch/customer is verified against the caller's organization (400 `INVALID_REFERENCE`), ticket numbers come from `document_counters`, status/assign run under `FOR UPDATE`. Migration `000017` adds `support_tickets.reporter_name`, `ticket_comments.author_name` and two indexes. Frontend: `BaseDrawer` detail/create drawers (`components/support/`), assignee selector, `pending_internal`, search/priority/category/assignee filters, Avg Resolution Time and SLA compliance computed in `utils/supportKpis.ts`; fake ticket seed/fallbacks removed. Tests: `tickets_db_test.go` (assign, filters, cross-tenant assignee/branch/customer refused), `supportKpis.spec.ts`.
  - TODO: chat channels/messages are still in-memory (Task 7.3); `PostComment` takes the author name from the request body (not the JWT); KPIs are computed client-side from the last 500 tickets.
- [x] **Task 7.3 (Chat Channels CRUD, Direct Messages & Unread Tracking):** Implemented `backend/internal/support/chat.go` (`POST /support/channels` for `branch`, `department`, `direct` 1-on-1 DM with reuse, and `transaction` threads; `POST /support/channels/{id}/read` updating `chat_channel_members.last_read_at`; `GET /support/channels` computing per-user `unread_count` and enforcing private channel membership; `attachments` JSONB persisted/returned on `chat_messages`, fixing the old `users.name` query to `users.full_name`). Wired Create Channel / DM `BaseDrawer`, read marking, and message attachment links in `frontend/pages/support/index.vue` (removing hardcoded mock channels/messages). Tested in `support/chat_db_test.go`.
- [x] **Task 7.4 (Real-Time WebSocket Hub & Pinia `chat` / `tickets` Stores):** Added WebSocket hub + Redis Pub/Sub (`backend/internal/support/ws.go`, `/api/v1/support/ws?token=<jwt>` with WebSocket `?token=` auth in `auth.AuthMiddleware`, wired to Redis in `cmd/gateway/main.go`), broadcasting `chat:message:receive`, `chat:typing:indicator`, `user:presence:update`, and `ticket:status:changed`. Created `frontend/stores/chat.ts` and `frontend/stores/tickets.ts`, wired `support/index.vue` and `AppSidebar.vue` (live unread badge on `/support`). Tested in `support/ws_test.go` and `frontend/tests/unit/chatStore.spec.ts`.
- [x] **Task 7.5 (Contextual "Discuss Transaction" Threads):** Updated `backend/internal/support/chat.go` (`CreateChannel` for `channel_type = 'transaction'`) to reuse existing `(reference_type, reference_id)` threads and auto-add the caller to `chat_channel_members` (tested in `TestChatChannelsDMsUnreadAndAttachments`). Created reusable `frontend/components/support/DiscussTransactionDrawer.vue` backed by `useChatStore()` and wired **"Discuss"** triggers on Stock Transfers (`inventory/transfers.vue`), Sales Invoices (`sales/index.vue`), and POS Orders (`PosReturnsDrawer.vue`).

### Priority 8: Core ERP Gaps, Security Enforcement & POS Completeness
- [x] **Task 8.1 (Backend RBAC Middleware Enforcement Across All Modules):** DONE (verified 2026-12-23): All 12 domain modules (`accounting`, `billing`, `catalog`, `crm`, `inventory`, `pos`, `procurement`, `promotions`, `reports`, `settings`, `support`, `tax`) enforce `rbac.RequirePermission(...)` / `RequireAnyPermission(...)` and are asserted by `routes_permissions_test.go` using `pkg/rbac/rbactest`. Only shared reference lookups in `catalog`, `promotions`, and `settings` are intentionally `Open`.
- [x] **Task 8.2 (POS Order History, Returns & Refunds Workflow):** `GET /api/v1/pos/orders`, `POST /api/v1/pos/orders/{id}/return` (`internal/pos/{orders_list,returns_db}.go`, migration `000014`): partial returns, refunds computed server-side, restock/damaged/write-off, reversing journals, cash refunds in shift expected cash, idempotent by `request_id`; Receipts & Returns drawer in the POS screen. Verified 2026-12-13: `make test-backend-db`, Vitest, frontend build, Playwright `pos_checkout.spec.ts` 8/8. (Completed)
  - OPEN: no manager approval step (Cashiers hold `pos:return:process`); the refund method is not tied to the original tender; no store-credit refunds or exchanges; history is not branch-scoped.
- [x] **Task 8.3 (Inventory Adjustment Accounting Journals & Physical Stocktake):** DONE (2026-12-23): Adjustment journals (Task 9.6), Physical Stocktake / Cycle Count (`inventory/stocktake.go`, migration `000016_stocktake`, `frontend/pages/inventory/stocktake.vue`), and **Low-Stock Auto-Reorder → Draft PO generator** (`POST /api/v1/procurement/purchase-orders/auto-reorder`, `procurement/auto_reorder.go`, tested in `auto_reorder_db_test.go`, grouped by warehouse using `NextDocumentSequenceTx`).
- [x] **Task 8.4 (Tax, UOM & Fixed Asset CRUD Symmetry):** DONE (branch `feat/crud-symmetry-tax-uom-assets`, migration `000015`): `PUT/DELETE /tax/rates/{id}` and `/tax/groups/{id}` (`internal/tax/crud.go`; rate delete is 409 `TAX_RATE_IN_USE` while a group uses it, group update replaces its rates atomically and rejects foreign rate ids; nothing else references tax groups so group delete is unguarded), `PUT/DELETE /settings/uoms/{id}` (409 `UOM_IN_USE` via the RESTRICT FKs, 409 on duplicate symbol), `POST /accounting/fixed-assets` (`fixed_asset_create.go`: with `funding_account_id` it posts Dr asset cost / Cr funding at the purchase date in the same tx through `PostJournalEntryAtTx` (period lock applies); WITHOUT it the asset is registered and NO journal is posted), edit/delete UI in `settings/taxes.vue` and `settings/uom.vue`, Create Fixed Asset drawer in `accounting/index.vue`. Migration `000015` adds the `uoms` columns the settings UOM handlers already used (`symbol`, `is_base_unit`, `conversion_rate`, `decimal_places`, `is_discrete`, `is_active`), which never existed in `000002` (the old List/Create UOM would have failed on a real database); Create now also sets `code` = symbol. Not done: no audit-log rows (no neighbouring CRUD writes any), UOM category cannot be changed on edit, no depreciation-account choice on asset create (defaults 6050/1590), no edit/delete of fixed assets. Original spec: Implement `PUT`/`DELETE` endpoints for Tax Rates and Tax Groups (`backend/internal/tax/handler.go` + `settings/taxes.vue`), `PUT`/`DELETE` for UOMs (`backend/internal/settings/handler.go` + `settings/uom.vue`), and `POST /accounting/fixed-assets` + Create Fixed Asset `BaseDrawer` (`backend/internal/accounting/handler.go` + `accounting/index.vue`).
- [~] **Task 8.6 (SMTP Email Notification Service & Async Job Queue):** DONE (2026-12-23): `pkg/mailer` transactional SMTP sender + `email_outbox` worker (`ForgotPassword`), plus B2B invoice email (`POST /api/v1/billing/invoices/{id}/email`, `billing/email.go`) and async report export email (`POST /api/v1/reports/export/email`, `reports/export_email.go`) enqueued via `mailer.Enqueue`.
  - DONE (branch `feat/mailer-outbox`, migration `000020`): `pkg/mailer` (`Sender` interface, `SMTPSender` with STARTTLS / implicit TLS / none, header-injection safe, `LogSender` fallback when `SMTP_HOST`/`SMTP_FROM` are unset), DB outbox `email_outbox` (`mailer.Enqueue`, `mailer.Queue`, `Worker` with `FOR UPDATE SKIP LOCKED` claims, exponential backoff 30s..1h, max 6 attempts, stale-lease reclaim, body blanked once sent or failed) started from `cmd/gateway` and stopped on shutdown. `ForgotPassword` now stores the token and queues one reset mail per matching active account; the response is identical for known and unknown emails and no longer returns `reset_token`. Env: `SMTP_*`, `FRONTEND_URL` in `.env.example`. Tests: fake SMTP server (3 TLS modes), outbox send/retry/lease/concurrency, ForgotPassword known vs unknown.
  - REMAINING: B2B Tax Invoice PDF email and scheduled report exports (need invoice PDF rendering and a scheduler; reuse `mailer.Enqueue`, which has no attachment support yet). No admin UI for failed outbox rows; no rate limit on `/forgot-password` beyond the gateway's global one; no bounce handling. With no SMTP configured, queued mail is logged without content and marked sent, so production must set `SMTP_*`.
- [x] **Task 8.7 (Inventory Batch/Lot Stock Buckets & FEFO/FIFO Outbound Deduction):** DONE (2026-12-23): Migration `000024_stock_batches` creates `stock_batches` with `UNIQUE(organization_id, warehouse_id, variant_id, batch_number)` and FEFO/expiry partial indexes; `inventory/batches.go` adds `UpsertBatchTx`, `DeductBatchesFEFOTx` (FEFO `expiry_date ASC NULLS LAST`, then FIFO `created_at ASC, id ASC`, `FOR UPDATE`, tolerant of legacy unbatched stock), and `GET /inventory/batches` (`warehouse_id`, `variant_id`, `expiring_days`, expiry status flags). Wired into `procurement.ReceiveGRN` (`UpsertBatchTx`), `inventory.DispatchTransfer`, negative `applyAdjustmentTx`, `pos/orders_db.go`, and `billing/stock.go` (`DeductBatchesFEFOTx`). Added expiry alerts banner and FEFO batch drill-down `BaseDrawer` in `frontend/pages/inventory/stock.vue`. Verified: `inventory/batches_db_test.go`, `make test-backend-db` (29 packages ok, race), Vitest 11/11 (73/73), `nuxt build` ok.

### Priority 9: Ledger & POS Integrity (branch `fix/ledger-and-stock-integrity`, 2026-11-28)
- [x] **Task 9.1 (Single chart of accounts):** `accounting.StandardChart` + `Acct*` constants, onboarding and `02_essential_seed.sql` aligned and parity-tested, migration `000008_standardize_chart_of_accounts` (rename, add missing, retire unused `1030`/`2020`, never delete). (Completed)
- [x] **Task 9.2 (Atomic journal posting):** `PostSaleTx`/`PostSettlementTx`/`BuildSaleLines`/`BuildSettlementLines`; billing invoices + payments and POS checkout use them; fixed the unbalanced-entry-with-discount bug and the silent "document committed without journal" behaviour; `PostJournalEntryTx` checks its numbering query. Postgres tests in `accounting`, `billing`. (Completed)
- [x] **Task 9.3 (POS backend persistence):** `internal/pos/{sessions_db,orders_db,db_common}.go`, migration `000009_pos_safe_drops`; shifts, orders, items, payments, stock deduction + ledger, negative-stock setting, composite explosion, idempotent sync, overdraft flagging, `pos:session:*` permissions; 10 new Postgres tests (mutation-checked). (Completed)
- [x] **Task 9.4 (POS frontend):** real shift open/close/safe-drop, honest checkout errors, UUID `sync_id`, shared order payload builder, safe sync, 16 Vitest tests; Playwright `pos_checkout.spec.ts` 7/7 (stale selectors and login race fixed). (Completed)
- [x] **Task 9.5 (Dev DB hygiene):** Applied all migrations (`000001`–`000013`) to `db_invostar`, cleared orphaned journal entries, built `internal/testdb` harness (refuses dev DB and non-local hosts, skips when `DATABASE_URL` is unset, fails when unreachable, throwaway org with `cleanupOrg` leftover check including `tax_groups`), built `make test-backend-db` (scratch DB `invostar_test`, all migrations + seeds, race tests, always dropped), and migrated all `Test<Domain>PostgresIntegration` suites (`accounting`, `billing`, `procurement`, `tax`, `reports`, `support`, `whatsapp`) onto `testdb` so plain `go test ./...` never writes to `db_invostar`. (Completed)
- [~] **Task 9.6 (Remaining journals):** DONE (W2-A, migration `000012` + Task 9.6):
  - Billing: credit notes post `Dr 4020 revenue / Dr 2110 sales tax payable / Cr 1200 AR` (`PostSaleReturnTx`); quotation conversion posts `invoice` journal (`PostSaleTx`, 409 `ALREADY_CONVERTED` on repeat); `CreateInvoice` and `ConvertQuotationToInvoice` post `Dr 5010 COGS / Cr 1300 Inventory` (`invoice_cogs` via `PostCOGSAtTx`); `CreateCreditNote` restocks `stock_levels` + `stock_ledger_entries` and posts `Dr 1300 Inventory / Cr 5010 COGS` (`credit_note_restock`) when `inventory_action = 'restock'`.
  - POS (`internal/pos/orders_db.go`): `PostPOSSaleAtTx` splits cash (`1010`) vs non-cash/card/QR (`1020`), posts `Dr 5010 COGS / Cr 1300 Inventory` for physical items deducted, and uses the order's `created_at` (preserving original client date on offline sync).
  - Procurement (`internal/procurement/handler.go`): `ReceiveGRN` posts `Dr 1300 Inventory / Cr 2010 AP`; `RecordVendorPayment` posts `Dr 2010 AP / Cr 1020 Bank` (or `1010 Cash`); `CreateDebitNote` posts `Dr 2010 AP / Cr 1300 Inventory`.
  - Inventory (`internal/inventory/handler.go`): `CreateAdjustment` posts `Dr 6030 Shrinkage / Cr 1300 Inventory` (negative) or `Dr 1300 Inventory / Cr 6030 Shrinkage` (positive).
  - Invoice voiding now posts reversing entries (Task 6.7). OPEN: stock transfers between warehouses are balance-sheet-neutral within `1300 Inventory` (unless inter-branch cost tracking is added later).
- [x] **Task 9.7 (Period close):** DONE (branch `wp/f2-accounting-core`, migration `000010` + 2026-12-23): period lock check inside the shared posting path (`CheckPeriodOpenTx`: `soft_closed` needs `accounting:period:lock`, `hard_closed` always rejects), explicit entry dates (`PostSaleAtTx`/`PostSettlementAtTx`/`PostJournalEntryAtTx`), `CloseFiscalYearTx` posts the balanced `year_end_close` entry to `3020` (wired into `CloseFiscalYear`), chart gaps `4070`/`6030`/`6060`, `fiscal_periods.status` constrained to `open|soft_closed|hard_closed`. POS offline sync passes client `created_at` via `PostPOSSaleAtTx` (Task 9.6). **Asset disposal posting** done (`POST /api/v1/accounting/fixed-assets/{id}/dispose`, `accounting/fixed_asset_dispose.go`, tested in `fixed_asset_dispose_db_test.go` for gain `4070`, loss `6060`, double-dispose `409`, and cross-tenant `404`).
- [~] **Task 9.8 (Security/tenancy cleanups):** DONE (branch `wp/f3-permission-registry`, migration `000011`): central permission registry `pkg/rbac/permissions.go` (76 keys), `SystemRoles` grant table, `RequireAny`, `promotions:manage` -> `promotions:promotion:manage` and `invoicing:credit_note` -> `invoicing:credit_note:create`, new keys (`pos:order:view/create`, ...), seed/onboarding/migration parity tests; DONE (`wp/f4-storage-secrets`): AES-256-GCM secrets at rest in settings (`pkg/crypto`, needs `APP_KEY`) and an S3/MinIO `pkg/storage`. DONE (W2-A, billing/accounting): `COUNT(*)+1` numbering replaced by `document_counters` (migration `000012`, `accounting.NextDocumentSequenceTx`, atomic upsert-returning inside the tx; used for invoice, payment, credit note, quotation and journal entry numbers, formats unchanged), billing lookups are tenant-scoped and deterministic (oldest active branch/warehouse, variant/UOM/customer/invoice-line ownership checked, 422 `*_NOT_FOUND` / `NO_BRANCH` / `NO_WAREHOUSE` instead of a foreign or arbitrary row), and billing no longer returns raw DB error text (logged with `slog`, generic envelope). DONE (branch `fix/tenancy-cleanups`): the hardcoded fallback to org `00000000-...-0001` is gone from `getOrganizationID` in accounting, billing, procurement, reports, support, tax and whatsapp (it returns `uuid.Nil`); those routers mount `authctx.RequireOrganization` (401 without an organization) and each has a route-walk test that every route rejects anonymous requests; the public WhatsApp webhook no longer writes to org `...0001`: it attributes each inbound message to the single active `whatsapp_channels` row matching `metadata.phone_number_id`, verifies Meta `X-Hub-Signature-256` when `WHATSAPP_APP_SECRET` is configured, drops unknown numbers (200, nothing stored), returns 500 on insert failure, and migration `000013` adds a unique active index on `whatsapp_channels.phone_number_id`; registry keys applied to every module's routes (`routes_permissions_test.go` via `pkg/rbac/rbactest`); `docs/08` section 6 synced with `pkg/rbac`; frontend `AppSidebar.vue`, `AppHeader.vue`, and `pages/index.vue` aligned with registry keys (skipping `/reports/dashboard`, `/pos/orders`, `/billing/invoices` when unauthorized); `CreateRole`/`UpdateRole` reject granting permissions a non-superadmin caller does not hold (`TestRolePrivilegeEscalationGuard`); `COUNT(*)+1` and raw `500` DB error responses replaced with `NextDocumentSequenceTx` + `slog.Error` in `procurement` and `inventory`; cumulative credit notes capped at invoice total; POS `ListOrders` and `GetOrder` now enforce branch scoping when `id.BranchID` is set (`orders_list.go`, `orders_db.go`, returning 404 on cross-branch `GetOrder`).
- [x] **Task 9.9 (Frontend POS follow-ups):** shift state in `stores/register.ts`; the open shift is cached per organization and user (`utils/shiftCache.ts`) and restored only when the API is unreachable; cart, payment and shift math in integer cents (`utils/money.ts`, `utils/cartPricing.ts`), with order-wide discounts spread over lines before tax and line discounts counted once; per-product tax rate (catalog returns `tax_rate` from the product's tax category) instead of a fixed 10%; `useToast`/`BaseToast` for successes and sync results. Verified 2026-12-13: Vitest, frontend build, `make test-backend-db`, Playwright `pos_checkout.spec.ts` 7/7. (Completed)
  - OPEN: products without a tax category still charge the 10% default (`DEFAULT_TAX_RATE`), and the product forms cannot assign a category; the server does not recompute POS tax; a tax category holding alternative rates (e.g. IGST next to CGST+SGST) would add them all.

---

## 7. Potential System Gaps

1. **Server-Side RBAC Enforcement Asymmetry:**
   - Currently, `rbac.RequirePermission(...)` is only attached to `catalog`, `promotions`, and `inventory`. All other 10 modules (`billing`, `procurement`, `accounting`, `tax`, `reports`, `settings`, `pos`, `crm`, `whatsapp`, `support`) rely solely on `AuthMiddleware` + frontend `v-can` hiding. Any authenticated user (e.g., a Cashier) can invoke admin/accounting APIs directly.
2. **Double-Entry Accounting Gaps on Adjustments, Returns & Reversals:**
   - *Update 2026-11-28:* POS checkout, B2B invoices and customer payments now post atomically (`PostSaleTx`/`PostSettlementTx`), but credit notes, GRNs, vendor bills/payments and POS COGS/inventory lines are still not posted, and `CloseFiscalYear` only flips a status flag (no closing entry to `3020`).
   - *Update 2026-12-26:* superseded. Credit notes, GRNs, vendor payments, debit notes and POS COGS now post journals, and `CloseFiscalYear` posts the closing entry to `3020`.
   - POS checkout and B2B invoices post journal entries, but `inventory.CreateAdjustment` (write-offs/shrinkage), POS returns (`pos_returns`), and invoice cancellations do not yet post balanced reversing/adjustment entries to `journal_entries`.
3. **Missing `GET /pos/orders` & POS Return Flow:**
   - *Update 2026-11-28:* `POST /pos/orders`, `GET /pos/orders/{id}`, shifts and sync now persist to Postgres; the list endpoint and returns/refunds are still missing.
   - `frontend/pages/index.vue` calls `GET /pos/orders` for recent transactions, and `reports/handler.go` aggregates `pos_returns`, yet `backend/internal/pos/handler.go` neither lists POS orders nor exposes a return/refund endpoint.
4. **Silent `catch` / Mock Fallbacks Masking Real API Failures:**
   - Several frontend pages (`sales/index.vue`, `procurement/index.vue`, `whatsapp/index.vue`, `support/index.vue`) retain fallback mock data or silent `console.error` catches when API calls fail, which can hide real backend/validation errors from users in production instead of surfacing toast alerts.
5. **Period locks:** enforced inside the shared posting path (`CheckPeriodOpenTx`), so every journal is checked. Documents that post no journal are not.
6. **Password Reset & Notification Delivery Gap:**
   - `auth/handler.go` (`ForgotPassword`) generates reset tokens in `password_resets` without an SMTP/email sender, and `reports` async export generates synchronous CSV streams without background job queuing for large multi-year datasets.
7. **Multi-Branch Stock & Register Scoping on B2B/POS:**
   - `X-Branch-ID` header is sent by `useApi.ts`, but several handlers (`billing`, `procurement`, `reports`) filter primarily by `organization_id` without consistently enforcing branch-level `branch_id` scoping for branch-restricted roles.

---

## 8. Architecture Conflicts & Open Discussion Document

| Topic | Conflict / Tension | Option A | Option B | Open Question for Decision |
| :--- | :--- | :--- | :--- | :--- |
| **1. Microservices vs. Modular Monolith** | `AGENTS.md` & `docs/03` specify Go microservices with gRPC (`proto/`) & RabbitMQ/NATS, while `cmd/gateway/main.go` runs all 12 domains in-process as a clean modular monolith (`cmd/auth-service` is unused/separate). | **Keep Modular Monolith** (fast local dev, single binary, ACID cross-domain SQL transactions for POS/Inventory/Ledger). | **Extract Services** (split Auth, Comms/WS, Reports into separate Go services over gRPC + Redis Streams). | Do we formally standardize on Modular Monolith for v1.0 and update `docs/03` & `AGENTS.md`, or extract `support`/WS & `reports`? |
| **2. Offline Fallback Data vs. Strict API Errors** | UI pages (`pos`, `sales`, `procurement`, `whatsapp`, `support`) embed mock fallback arrays so screens look populated if offline/unseeded, which conflicts with strict ERP accuracy (users might mistake mock rows for real DB records). | **Strict Mode + IndexedDB Cache** (only POS uses IndexedDB offline cache; B2B/Accounting show empty states + error toasts on API failure). | **Demo Mode Flag** (`NUXT_PUBLIC_DEMO_MODE=true` explicitly toggles sample fallbacks with a clear "Demo Data" banner). | Should mock fallbacks be gated behind an explicit Demo Mode flag outside of POS offline mode? |
| **3. Pinia Store Architecture** | `AGENTS.md` mandates 6 stores (`posCart`, `auth`, `permissions`, `chat`, `tickets`, `register`), whereas `usePermissions` and `useSidebar` are composables and `chat`/`tickets` live in `pages/support/index.vue`. | **Adopt Hybrid Pattern** (keep stateless/lightweight `usePermissions`, `useSidebar` composables; add Pinia stores only for stateful `chat`, `tickets`, and `register`). | **Strict Pinia Standardization** (migrate permissions and register into dedicated Pinia stores). | Should `register` shift state be extracted out of `posCart.ts` into `stores/register.ts`? |
| **4. Settings Sub-Sidebar vs. Unified `AppSidebar`** | `Task 3.2` aimed to eliminate secondary sub-sidebars, yet `frontend/layouts/settings.vue` still renders a 2nd `<aside>` alongside `AppSidebar.vue` (and `layouts/inventory.vue` still exists unused). | **Remove inner `<aside>` in `settings.vue`** and rely purely on `AppSidebar.vue` expandable Settings group + delete `layouts/inventory.vue`. | **Keep `settings.vue` inner hub sidebar** and remove Settings sub-items from `AppSidebar.vue`. | Which single navigation pattern should be canonical for Settings? |
| **5. Real-Time Transport (WebSocket vs. SSE/Polling)** | `docs/19` specifies full-duplex WebSockets with Redis Pub/Sub for Team Chat, typing indicators, and ticket alerts; no WS library is installed yet. | **Implement Go WebSocket Hub** (`nhooyr.io/websocket` or `gorilla/websocket`) + Redis Pub/Sub. | **Use Server-Sent Events (SSE) + REST POST** (simpler behind proxies/CDNs, auto-reconnects natively). | Is bi-directional WS needed for typing/presence indicators, or is SSE + REST sufficient for v1.0? |
| **6. Dual Quotation Endpoints (`crm` vs. `billing`)** | Both `crm/handler.go` (`/crm/quotations/*`) and `billing/handler.go` (`/billing/quotations/*`) implement quotation routes, creating split ownership. | **Consolidate under `/billing/quotations`** (with CRM customer link) and deprecate duplicate routes. | **Keep Quotation lifecycle in CRM** and only expose `/billing/quotations/{id}/convert` in Billing. | Which module should own the single canonical Quotation API? |

---

## 9. Standing Out Beyond Conventional Inventory & Invoicing (General-Purpose & Market-Ready Differentiators)

Most conventional Inventory & Invoicing tools stop at *Items + Stock + Invoices + Basic Reports*. Invostar already has a strong foundation (Double-Entry Ledger, Multi-Tax, Landed Cost, Web POS, WhatsApp, Internal Chat). To make it **uniquely compelling and universally adoptable across retail, wholesale, services, and distribution**:

1. **Zero-Friction "Unified Commerce" (POS + B2B + Services in One Workspace):**
   - Seamless **POS ↔ B2B Quote/Invoice** bridge: Let a cashier park a walk-in cart and convert it into a formal B2B Quotation/Proforma/Tax Invoice in one click (and vice versa: settle a B2B invoice installment directly at the POS register).
   - **Service & Job-Order Mode:** Support appointments/service tickets/repair jobs (leveraging `product_type = 'service'` + Support Tickets) for clinics, repair shops, salons, and agencies—not just physical retail.
2. **Dedicated B2B Customer Portal Application (Vue.js / Nuxt) with Admin-Controlled Access:**
   - A separate, dedicated **Vue.js B2B Customer Portal** app (`b2b-portal/`) where verified wholesale/B2B clients sign in with their own credentials (isolated `customer_portal_users` identity scope, never sharing internal ERP staff permissions).
   - **Admin-Gated Provisioning & Instant Revocation:** Portal access is disabled by default and explicitly granted/shared per customer from the Admin CRM panel (`crm/index.vue`). If an admin revokes access, the customer's active JWT/refresh tokens are immediately invalidated via Redis session revocation + middleware check (`portal_access_enabled = TRUE`), terminating access on the very next API request.
   - **Portal Capabilities:** Clients can view their live Statement of Account, open/overdue/paid Tax Invoices, Proforma Invoices, and Delivery Challans, accept/reject Quotations online, place quick reorders from past purchases, raise Support Tickets, and pay online via **Stripe / Razorpay / UPI / QR** with automatic AR & ledger reconciliation.
3. **Smart Replenishment & Cashflow Forecasting (Actionable AI/Rule Insights):**
   - **Auto-Reorder Engine:** Calculate sales velocity (7/30/90-day burn rate) per warehouse and suggest one-click Draft Purchase Orders grouped by preferred vendor when stock approaches lead-time safety threshold.
   - **Cashflow Runway & AR/AP Predictor:** Project next 30/60/90-day cash position from open AR due dates, AP bills due, and recurring expenses.
4. **Native WhatsApp Commerce & Automated Collections:**
   - Go beyond manual template sending: **Automated Payment Reminders** (3 days before due date, on due date, 7 days overdue via WhatsApp with embedded payment link), **One-Tap Digital POS Receipts**, and **WhatsApp Order Bot** where repeat B2B buyers can request stock/reorder status.
5. **Contextual Collaboration Embedded Everywhere:**
   - **"Discuss This Record" Side Thread** on every PO, GRN discrepancy (3-way match flag), Stock Transfer, and Overdue Invoice—eliminating external WhatsApp/email chaos for internal teams.
6. **Hardware-First Offline-Resilient POS & Thermal/Label Printing:**
   - Built-in **Barcode Label Designer & Batch Print** (Thermal 50x25mm / A4 Avery sheets with SKU, price, batch, expiry) directly from GRN intake or Product Master.
   - **Cashier Shift Blind-Count & Variance Audit** with manager PIN override (`auth` PIN) for discounts, voids, and cash drawer pops.
7. **Plug-and-Play Multi-Country Compliance Packs & Onboarding Presets:**
   - During `/onboarding`, offer 1-click **Country & Industry Templates** (e.g., *India GST Retail/Wholesale*, *UAE/GCC VAT*, *US Sales Tax*, *EU VAT*, *General Service Business*) that auto-seed the appropriate Chart of Accounts, Tax Rates/Groups, Invoice PDF layout, and UOM presets.
8. **Recurring Invoices, Subscriptions & Retainers:**
   - Support recurring B2B billing schedules (weekly/monthly/quarterly auto-issued invoices with auto-WhatsApp/email dispatch) for wholesale retainers, AMC contracts, and SaaS/service businesses.
9. **Approval Workflows & Maker-Checker Guardrails:**
   - Configurable thresholds (e.g., POs `>$5,000`, Credit Notes `>$500`, or 3-Way Match variances `>1%`) automatically enter `pending_approval` and notify a Manager in Team Chat/Header Bell for 1-click approve/reject.

---

## 10. AI-Powered ERP Capabilities (Proposed Roadmap)

To elevate Invostar from a transactional ERP into an **intelligent operations copilot**, AI features should focus on eliminating manual data entry, preventing stock/cash leaks, and accelerating decision-making—while strictly keeping deterministic financial math in `shopspring/decimal` and requiring human-in-the-loop approval for ledger/stock mutations:

1. **AI Document & Invoice OCR Intake (Procurement & Expenses):**
   - Upload a supplier PDF/photo (Vendor Bill, Packing Slip, or Freight Receipt) in `procurement/index.vue`.
   - AI extracts vendor name, invoice #, date, line items, quantities, unit costs, tax breakdown, and freight charges—auto-matching SKUs against the open Purchase Order and highlighting any 3-way match discrepancies before the user clicks **Save**.
2. **Demand Forecasting & Smart Auto-Replenishment (Inventory & Procurement):**
   - Analyze historical `pos_orders` + `invoices` velocity, seasonality, and supplier lead times per warehouse.
   - Surface **Stockout Risk Alerts** ("SKU-104 will run out in 4 days at Downtown Branch") and **Dead-Stock / Expiry Markdown Suggestions** ("18 units of Batch LOT-22 expire in 15 days — suggest 20% promotion").
   - Generate **1-Click AI Draft Purchase Orders** grouped by vendor and optimal order quantity.
3. **Natural Language BI & Financial Copilot (Reports & Executive Dashboard):**
   - Embedded **"Ask Invostar AI"** bar in `reports/index.vue` and `index.vue` where managers ask plain-English questions (e.g., *"Which 5 products had the highest margin drop this month?"*, *"Show unpaid B2B invoices overdue > 30 days by customer"*).
   - Translates questions into read-only, tenant-scoped SQL/report queries and renders charts, tables, and plain-English executive summaries.
4. **AI Anomaly, Shrinkage & Fraud Detection (POS, Audit & Accounting):**
   - Continuously monitor `pos_orders`, `pos_returns`, `stock_adjustments`, and `audit_logs` for unusual patterns: high void/refund rates on a specific cashier shift, off-hours price overrides, sudden shrinkage spikes on high-value SKUs, or duplicate vendor bill submissions.
   - Surface risk-scored alerts to Store Managers and Finance Admins.
5. **WhatsApp & Support Desk AI Copilot:**
   - **Customer-Facing WhatsApp Assistant:** Answer common B2B/retail queries (*"Where is my order #INV-0089?"*, *"Send my latest statement"*, *"Is SKU-205 in stock?"*) using verified tenant data, and escalate to a human Support Ticket with an AI-generated summary when needed.
   - **Agent Assist in `support/index.vue`:** Auto-classify ticket category & priority (`urgent`/`high`), suggest reply drafts from past resolved tickets, and summarize long internal chat threads into a concise resolution note.
6. **Smart Quote Builder & B2B Upsell / Margin Guard (Sales & POS):**
   - During Quotation/Invoice creation or POS checkout, suggest high-margin complementary items/bundles ("Frequently bought together") and warn the rep if a custom discount pushes the line item below landed cost (`unit_cost`).
7. **Automated Bank Reconciliation & Ledger Coding (Accounting):**
   - Import CSV/OFX bank statements and use AI similarity matching to pair bank wire descriptions with open Customer Invoices (`AR`), Vendor Bills (`AP`), or recurring expense accounts—proposing balanced journal entries for 1-click approval.
