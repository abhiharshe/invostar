# 🤖 Invostar — Agent Guidelines & Project Operating System

Welcome to the **Invostar** codebase. This document serves as the primary system instruction and operational guide for all AI agents, engineers, and automated tools contributing to this repository.

---

## 1. Project Mission & Core Tenets

Invostar is a high-performance, modular ERP application designed for retail, wholesale, and multi-location commercial operations. It unifies:
1. **High-Speed Web POS:** Rapid cashier checkout with USB/Bluetooth barcode scanner integration, cart parking, hotkeys, and ESC/POS thermal printing.
2. **Multi-Store & Multi-Warehouse Inventory:** Real-time stock visibility across branches, inter-warehouse transit tracking, batch/expiry control, and stock adjustments.
3. **B2B Billing & Invoicing:** Estimates, Sales Orders, Tax Invoices, Delivery Challans, and Credit Notes.
4. **Procurement & Landed Cost:** Vendor purchase orders, Goods Received Notes (GRN), and freight/customs landed cost allocations.
5. **Dynamic Multi-Tax Engine:** Configurable for VAT, GST (split CGST/SGST/IGST), US/Canadian sales taxes, compound taxes, and inclusive/exclusive price calculations.
6. **Double-Entry Accounting Ledger:** Automated balanced journal entries originating from all financial and inventory transactions, with real-time financial reporting (P&L, Balance Sheet, Trial Balance).
7. **Dynamic RBAC:** Runtime creation of custom roles with granular `<domain>:<resource>:<action>` permissions and multi-branch scoping.
8. **WhatsApp Cloud API Integration:** Automated digital POS e-receipts, tax invoices, payment links, and two-way customer support chat.
9. **Internal Team Chat & Support Desk:** Real-time branch staff messaging, transaction-linked discussion threads, and a support ticket escalation engine.

---

## 2. Brand Identity & Design System Constraints

All frontend UI code must strictly adhere to the Invostar brand specifications:

- **Primary Color:** `#766a7a` (Slate Mauve / Invostar Plum)
- **Primary Hover / Active:** `#5f5462`
- **Primary Tint / Surface:** `#f3f0f5` (Used for active tabs, selected rows, soft badges)
- **Primary Contrast Text:** `#ffffff` (On `#766a7a` buttons and headers)
- **Theme Support:** Native Light, Dark, and System modes (`@nuxtjs/color-mode`)
- **Canvas Background:** Pure White `#ffffff` (Light) / `bg-neutral-900` (Dark)
- **App Background / Sidebar:** Off-White `#f8f9fa` (Light) / `bg-neutral-950` (Dark)
- **Text Color Hierarchy:** Strictly `text-neutral-*` (`text-neutral-900` headings, `text-neutral-700` body, `text-neutral-500` muted metadata)
- **Typography:** Strictly two typefaces (Heading and Body). Bold (`font-bold`) and extra bold (`font-extrabold`) weights are **forbidden**; only `font-normal`, `font-medium`, and `font-semibold` are permitted.
- **Iconography:** Exclusively **Remix-Icons (`ri-*`)** (`remixicon` / `@remixicon/vue`). No other icon libraries or custom SVGs.
- **Spacing Scale Invariant:** Padding, margins, gaps, and spacing strictly restricted to multiples of 2 up to max 8 (`p-0`, `p-2`, `p-4`, `p-6`, `p-8`). Zero custom pixel styles (`p-[..px]`).
- **Borders & Dividers:** `border-neutral-200 dark:border-neutral-800`
- **Status Indicators:**
  - Success: `#10b981` (Paid, In-Stock, Shift Active, Resolved)
  - Warning: `#f59e0b` (Low Stock, Draft Invoice, Unreconciled, In Progress)
  - Danger / Void: `#ef4444` (Out of Stock, Voided Cart, Cash Shortage, Urgent)

---

## 3. Technology Stack

- **Backend:** Go (Golang) 1.22+ Microservices Ecosystem
  - Structure: Clean Architecture / Domain-Driven Design (`cmd/` microservices, `internal/` domains, `pkg/` shared libraries)
  - Ingress: API Gateway with JWT verification, rate limiting, and reverse proxy routing
  - Inter-Service RPC: gRPC with Protocol Buffers (`proto/`) & REST
  - Event Bus: Asynchronous messaging via RabbitMQ, NATS, or Redis Streams
  - Database Driver: `jackc/pgx/v5` with connection pooling
  - Migrations: `golang-migrate`
- **Frontend:** Nuxt.js 3 (Vue 3, TypeScript, Vite)
  - Styling: Tailwind CSS v4+ configured with CSS-first `@theme` tokens
  - Icons: Remix-Icons exclusively (`remixicon` / `@remixicon/vue`)
  - State Management: Pinia (Dedicated stores for `posCart`, `auth`, `permissions`, `chat`, `tickets`, `register`)
  - Component Standards: Searchable & paginated API dropdowns, skeleton loaders, full-page/drawer CRUD (no modal popups for CRUD), confirm dialogs on delete.
- **Database:** PostgreSQL 16+
  - Strict ACID guarantees, row-level locks for inventory operations (`SELECT ... FOR UPDATE`), decimal types for currency.
- **Cache & Real-Time Broker:** Redis 7+ (Session cache, POS quick catalog, WebSocket Pub/Sub)
- **Infrastructure & Dev:** Docker, Docker Compose, GNU Make

---

## 4. Architectural Rules & Invariants

### 4.1 Multi-Tenant & Multi-Location Isolation
- Every database table related to business operations **must** contain an `organization_id` foreign key.
- Operational branch records **must** contain a `branch_id` and/or `warehouse_id`.
- **Zero Cross-Tenant Leakage:** All SQL queries and repository methods must enforce `organization_id = $1` in `WHERE` clauses.

### 4.2 Dynamic RBAC Enforcement
- Roles are created and managed dynamically at runtime by organization admins.
- Permissions follow the standard `<domain>:<resource>:<action>` format.
- Authorization must be verified in the backend via middleware (`rbac.RequirePermission(...)`) and in the frontend via `v-can` directives or `usePermissions().can(...)`.

### 4.3 Financial Precision & Rounding
- **Never use floating point numbers (`float32`, `float64`, JavaScript `Number`) for monetary values or inventory quantities.**
- In Go: Use `shopspring/decimal`.
- In PostgreSQL: Use `NUMERIC(15, 4)` for unit prices, tax rates, and quantities; `NUMERIC(15, 2)` for final invoice totals.
- All monetary calculations must specify an explicit rounding mode (Half-Up standard).

### 4.4 Double-Entry Accounting Invariant
- Every completed POS checkout, finalized invoice, customer payment, vendor payment, or inventory adjustment must generate a balanced journal entry:
  $$\sum \text{Debits} = \sum \text{Credits}$$
- Once posted, journal entries are **immutable**. Corrections must be made via explicit reversing or adjustment entries.

### 4.5 High-Speed POS & Barcode Scanner Operation
- Barcode scanners operate in **Keyboard Wedge Mode** (emulating keystrokes followed by `Enter`).
- The frontend implements a dedicated buffer detector that flags keystrokes arriving within $<40\text{ms}$ as hardware scanner input, regardless of which element currently has focus.
- Keyboard hotkeys (`F1`–`F12`, `Esc`, `Enter`) must work seamlessly without conflicting with browser defaults.

---

## 5. Coding Standards

### 5.1 Go Backend
- Follow Clean Architecture within each microservice: `cmd/<service>`, `internal/<domain>`, `pkg/<shared>`.
- Keep dependencies lean. Avoid bloated monolithic frameworks when standard library + lightweight routers (`chi`) suffice.
- Always wrap errors with context: `fmt.Errorf("processing pos checkout: %w", err)`.
- Use structured logging (`log/slog`) with correlation IDs.
- Unit tests must accompany every service method under `*_test.go`.

### 5.2 Nuxt.js / Vue 3 Frontend
- Strictly use Vue 3 `<script setup lang="ts">`.
- Avoid `any` types; define comprehensive TypeScript interfaces for all DTOs and API payloads.
- All network calls must go through the typed `useApi` composable with centralized error toasts.

---

## 6. Project Documentation Sitemap

Detailed documentation is maintained in the `docs/` directory:
- [docs/00_INDEX.md](docs/00_INDEX.md): Master documentation index and reading order.
- [docs/01_ARCHITECTURE.md](docs/01_ARCHITECTURE.md): System design, data flow, and domain boundaries.
- [docs/02_MONOREPO_LAYOUT.md](docs/02_MONOREPO_LAYOUT.md): Monorepo root directory organization, Docker Compose, and tooling.
- [docs/03_BACKEND_STRUCTURE.md](docs/03_BACKEND_STRUCTURE.md): Go microservices architecture, gRPC contracts, and shared libraries.
- [docs/04_FRONTEND_STRUCTURE.md](docs/04_FRONTEND_STRUCTURE.md): Nuxt 3 directory organization, stores, composables, and components.
- [docs/05_UI_UX_AND_DESIGN_SYSTEM.md](docs/05_UI_UX_AND_DESIGN_SYSTEM.md): UI/UX guidelines, theme modes, typography, Remix-icons, spacing scale, component specs, and keyboard ergonomics.
- [docs/06_DATABASE.md](docs/06_DATABASE.md): Master PostgreSQL schema blueprint (all 16 domains), dual sales models, and indexes.
- [docs/07_SEEDER_AND_ONBOARDING.md](docs/07_SEEDER_AND_ONBOARDING.md): Onboarding wizard, multi-tier seeders, and database reset options.
- [docs/08_RBAC_SYSTEM.md](docs/08_RBAC_SYSTEM.md): Dynamic role creation, permission matrix, and multi-branch scoping.
- [docs/09_SYSTEM_SECURITY.md](docs/09_SYSTEM_SECURITY.md): System security, Zero-Trust, login attempt lockouts, single-device sessions, rate limiting, and caching.
- [docs/10_SYSTEM_SETTINGS.md](docs/10_SYSTEM_SETTINGS.md): Dynamic system settings, installation bootstrap vs runtime forms, 4-tier inheritance, and Pub/Sub cache invalidation.
- [docs/11_UOM_SYSTEM.md](docs/11_UOM_SYSTEM.md): Multi-tier Unit of Measure (UOM) engine, conversion matrices, and packaging unit pricing.
- [docs/12_POS_SYSTEM.md](docs/12_POS_SYSTEM.md): Barcode scanner integration, guest checkout, keyboard shortcuts, and ESC/POS thermal printing.
- [docs/13_B2B_INVOICING_AND_PROCUREMENT.md](docs/13_B2B_INVOICING_AND_PROCUREMENT.md): Commercial B2B sales cycle, purchase orders, GRN with landed cost, full/partial payments, and credit/debit notes.
- [docs/14_PROMOTIONS_AND_DISCOUNTS.md](docs/14_PROMOTIONS_AND_DISCOUNTS.md): Promotions, coupons, combos, and Buy-X-Get-Y (BXGY) algorithms.
- [docs/15_TAX_ENGINE.md](docs/15_TAX_ENGINE.md): Dynamic Multi-Tax calculation specification (VAT, GST, compound taxes).
- [docs/16_FINANCIAL_YEAR_MANAGEMENT.md](docs/16_FINANCIAL_YEAR_MANAGEMENT.md): Fiscal years, accounting period locks (soft/hard close), automated year-end closing entries, and fiscal sequence resets.
- [docs/17_REPORTS_AND_ANALYTICS.md](docs/17_REPORTS_AND_ANALYTICS.md): Business intelligence dashboards, filter matrix, exports (PDF, Excel, CSV, Thermal), async generator, and 7 report domains.
- [docs/18_WHATSAPP_INTEGRATION.md](docs/18_WHATSAPP_INTEGRATION.md): WhatsApp Cloud API, digital receipts, e-invoices, and two-way chat.
- [docs/19_INTERNAL_CHAT_AND_TICKETS.md](docs/19_INTERNAL_CHAT_AND_TICKETS.md): Real-time team messaging, transaction threads, and support ticketing.
- [docs/20_TESTING.md](docs/20_TESTING.md): Testing strategy, coverage standards, and CI pipelines.
- [docs/21_DEVELOPMENT_AND_DEPLOYMENT.md](docs/21_DEVELOPMENT_AND_DEPLOYMENT.md): Local development runbook, Docker Compose environment, production deployment, and Makefile.
- [PROJECT_STATE.md]: The current project state & status, bugs, missing features, new requrirements, in-complete and complete tasks etc
---

## 7. AI Skills Available in this Project

Project-specific AI skills are housed in `.claude/skills/` (real files, no symlinks):
- `invostar-architecture`: Architectural guidelines for Go + Nuxt 3 Clean Architecture and microservices.
- `invostar-frontend-ui`: Strict UI/UX, Remix-icons, Tailwind v4, spacing multiple-of-2, and component guardrails.
- `invostar-pos-barcode`: High-Speed Web POS, scanner wedge listener, offline survivability, and ESC/POS thermal receipts.
- `invostar-b2b-procurement`: Commercial B2B sales cycle, 3-way matching, landed cost, and forex accounting.
- `invostar-accounting-ledger`: Double-entry accounting principles, COA design, and automatic journal triggers.
- `invostar-database-pgx`: PostgreSQL 16+ pgx/v5 repository patterns, tenant isolation, and row-level locking.
- `invostar-testing`: Test execution runbook, test fixtures, and mock strategies for backend and frontend.
- `invostar-backend-module`: Step-by-step recipe and known pitfalls for adding Go endpoints/domains.
- `invostar-rbac`: Permission registry, backend/frontend enforcement, and current enforcement gaps.
- `invostar-git-workflow`: Branching, Conventional Commits, docs synchronization, and agent git safety rules.
- `karpathy-guidelines`: General behavior rules (state assumptions, simplicity, surgical changes, verifiable goals). See `CLAUDE.md` for precedence.
