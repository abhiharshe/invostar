# 🌟 Invostar — Project Scope, Features & Roadmap

> **Application:** Invostar  
> **Tagline:** Microservices-Based ERP, High-Speed Web POS, Multi-Location Inventory, Dynamic RBAC, Multi-UOM, Promotions, WhatsApp Messaging & Double-Entry Accounting.  
> **Brand Colors:** Primary `#766a7a` (Slate Mauve), Background `#ffffff` (Light) / `bg-neutral-900` (Dark), Text `text-neutral-*`.  
> **Tech Stack:** Go (Golang) Microservices • Nuxt.js 3 + Tailwind CSS v4+ Frontend • Remix-Icons • PostgreSQL • Redis • Docker.

---

## 1. What is Invostar?

**Invostar** is a modern, scalable, microservices-powered commercial ERP and Point of Sale (POS) platform designed for retail chains, wholesale distributors, and multi-location commercial enterprises.

It unifies **two distinct sales channels** under one roof:
1. **Direct B2C POS Counter:** Lightning-fast walk-in checkout with zero customer restrictions (guest-first), barcode scanner wedge integration, multi-UOM pack sales, real-time BXGY promotions, thermal receipts, and automated WhatsApp e-receipts.
2. **B2B Commercial Invoicing:** Comprehensive business sales cycle (`Quotation / Estimate` $\rightarrow$ `Proforma Invoice` $\rightarrow$ `Tax Invoice`) with customer credit accounts (Net 30/60), delivery challans, and accounts receivable tracking.

---

## 2. Core Pillars & Architecture Goals

- **Microservices-Based Scalability:** Decoupled Go microservices communicating via high-performance gRPC and asynchronous event messaging for horizontal scale.
- **Dual Sales Workflows (B2C POS vs B2B Invoicing):** Tailored experiences for fast walk-in retail transactions versus formal B2B sales cycles.
- **Frictionless Guest-First POS:** Completely unrestricted counter checkout—cashiers scan and tender payments without requiring customer details, while allowing optional 1-click customer attachment for WhatsApp receipts.
- **Multi-Tier UOM & Packaging Engine:** Seamless conversion between Base/Stocking units, Purchase packaging (e.g. Pallets/Cartons), and Sales packaging (e.g. Boxes/Pieces).
- **Comprehensive Promotions & BXGY Engine:** Real-time discounts, coupon codes, combos, volume tiered pricing, and "Buy X Get Y" offers.
- **Dynamic RBAC & Security:** Roles are dynamically created and managed at runtime with granular `<domain>:<resource>:<action>` permissions and branch-level scoping.
- **Unified Customer Communication:** Native WhatsApp Cloud API integration for instant e-receipts, tax invoices, delivery updates, and two-way customer support.
- **Embedded Team Collaboration:** Real-time internal chat for branch staff and transaction-linked discussions, paired with a complete support ticket desk.
- **Strict Financial & Audit Rigor:** Every financial event posts to a balanced double-entry ledger ($\text{Debits} \equiv \text{Credits}$); all stock movements are tracked in an append-only ledger.
- **Dynamic Tax Compliance:** Configurable calculation engine supporting Flat VAT, split GST (CGST/SGST/IGST), US/Canadian sales taxes, compound taxes, and tax-inclusive/exclusive pricing.

---

## 3. Comprehensive Feature Breakdown

### 3.1 Onboarding Wizard & Database Seeder Engine
- **Interactive First-Time Onboarding:** Web wizard guiding new companies through currency selection, tax jurisdiction, branch/warehouse creation, Chart of Accounts template, and standard UOM package.
- **Multi-Tier Seeders:**
  - `seed-system`: Master permission registry, system roles, standard UOM categories, and default tax groups.
  - `seed-essential`: Tenant organization, initial store, warehouse, register, COA, and SuperAdmin user.
  - `seed-demo`: Rich retail catalog (apparel, beverages, electronics), barcodes, promotions, sample customers, and suppliers.
- **Database Reset Options:** Clean reset (wipes transactions, preserves master catalog) or full factory reset with safety guardrails (strictly prohibited in production).

### 3.2 Units of Measurement (UOM) & Conversions
- Categorization: Count/Quantity (Discrete), Weight (Continuous), Volume (Continuous), Length/Area (Continuous).
- Three-level unit mapping: Base Stocking UOM, Purchase UOM, and Sales UOM.
- Product-specific conversion multipliers (e.g. $1 \text{ Carton} = 10 \text{ Boxes} = 240 \text{ Pieces}$).
- Automatic inventory translation: GRN receiving and POS/B2B sales in packaging units automatically decrement exact Base UOM quantities from warehouse stock levels.
- Flexible pricing: Proportional pricing or custom price overrides per packaging UOM.

### 3.3 Promotions, Discounts & Coupon Engine
- **Promotion Types:**
  - Percentage and flat line-item or cart-level discounts.
  - Coupon codes (Public promo codes or single-use unique vouchers with usage caps and minimum cart thresholds).
  - **Buy-X-Get-Y (BXGY):** Buy 2 Get 1 Free, Buy X Get Y at 50% discount, or "Buy any 3 items in Category, get cheapest free".
  - Bundle & Combo deals (fixed bundle price with proportional ledger allocation).
  - Volume / Tiered pricing (automatic bulk discounts based on quantity).
- Rule engine: Priority ranking, stacking exclusivity rules, and minimum profit margin guardrails.

### 3.4 B2C High-Speed Web POS Billing Counter
- **Frictionless Guest Checkout:**
  - Completely unrestricted guest mode by default—cashiers can scan items and press Pay without filling out any customer fields.
  - Optional customer lookup (`F7`) by phone or barcode for loyalty points and WhatsApp digital receipts.
- **Cashier Ergonomics:**
  - Hardware barcode scanner wedge integration ($<40\text{ms}$ burst detection).
  - Keyboard shortcut navigation (`F1` Search, `F2` Quantity, `F4` Discount/Coupon, `F8` Hold, `F9` Pay, `Esc` Cancel).
  - Multi-UOM switcher directly on cart lines (`Piece` $\leftrightarrow$ `Box` $\leftrightarrow$ `Carton`).
  - Real-time BXGY promo badges and coupon validation.
  - Multi-cart parking and instant recall.
  - Multi-tender split payment modal (Cash, Card, Dynamic QR Code, Store Credit) and quick-cash denomination buttons.
  - ESC/POS thermal receipt printing (80mm & 58mm) and cash drawer kick-out.
  - Cashier Shift lifecycle: Opening float, safe drops, and end-of-shift X/Z Reports.
- **POS Sales Returns, Exchanges & Refunds:**
  - Receipt barcode lookup with original pricing, discounts, and tax preservation.
  - Manager step-up authorization for unreceipted returns.
  - Restocking vs damaged/quarantine disposition routing.
  - Multi-tender refund options: original tender reversal, cash payout, store credit vouchers, and counter item exchanges.
  - Dedicated thermal Return Slips and automated reversing journal entries.
- **Offline POS Survivability & Background Sync:**
  - Client-side IndexedDB / SQLite local caching of store catalog, barcodes, and active promotions.
  - Offline sequential receipt generation (`OFF-REG01-YYYYMMDD-SEQ`) with SHA-256 hash chaining.
  - Unrestricted cash tendering and mock/fallback card terminal integration.
  - Background sync queue with idempotency keys and automatic inventory overdraft reconciliation.

### 3.5 B2B Commercial Invoicing & Sales Cycle
- Complete B2B document progression:
  1. **Quotation / Estimate:** Formal pricing proposals with expiry dates and terms.
  2. **Proforma Invoice:** Advance payment requests before dispatching goods.
  3. **Tax Invoice:** Final commercial invoice establishing customer accounts receivable, payment terms (Net 15/30/60), and general ledger revenue.
  4. **Delivery Challans & Credit Notes:** Goods delivery tracking, sales return adjustments, and price correction write-downs.
- **Full & Partial Payments:** Tracking multiple installments, milestone payments, and unallocated deposits against open tax invoices.
- **Multi-Currency & Forex (FX) Engine:** Quoting, invoicing, and settlements across global currencies; dual-currency ledger tracking and automated realized FX gain/loss journal entries.
- Branded PDF generation (`#766a7a` header, logo, bank details, QR code).

### 3.6 Multi-Warehouse & Multi-Store Inventory
- Real-time stock visibility across all branches (*On Hand*, *Reserved*, *In-Transit*, *Available*).
- Inter-warehouse Stock Transfer Orders with in-transit tracking and discrepancy flagging.
- Physical stocktaking, cycle counting, and barcode audit reconciliation.
- Stock adjustments with reason codes (Damaged, Expired, Theft, Shrinkage, Internal Consumption).
- Automated low-stock alerts and reorder point triggers.
- Valuation methods: Weighted Average Cost (WAC) and FIFO tracking.

### 3.7 Dynamic RBAC & Security Hierarchy
- Multi-tier structure: `Organization` $\rightarrow$ `Branches / Retail Stores` $\rightarrow$ `Warehouses` $\rightarrow$ `POS Registers`.
- Dynamic role creation at runtime (e.g. *Senior Cashier*, *Floor Supervisor*, *Support Agent*).
- Granular permissions matrix (`<domain>:<resource>:<action>`).
- Multi-scope assignments (branch-specific roles vs organization-wide roles).
- Manager step-up authorization flow (PIN/Card swipe override for cashier discounts or voids).

### 3.8 WhatsApp Cloud API Messaging & Notifications
- Instant digital POS e-receipt sent to customer WhatsApp on checkout.
- Automated B2B Tax Invoice dispatch with branded PDF and direct payment links.
- Delivery challan dispatches with driver tracking alerts.
- Two-way customer support: Inbound WhatsApp messages route directly into the Support Ticket desk.
- Meta HSM pre-approved template manager with dynamic placeholders (`{{1}}`, `{{2}}`).
- Automatic fallback to SMS or Email if customer lacks WhatsApp.

### 3.9 Real-Time Team Chat & Support Ticket Desk
- **Internal Team Messaging:**
  - Real-time communication via WebSockets across all branches.
  - Channel types: Store/Branch channels, Department channels, and Direct 1-on-1 messages.
  - **Contextual Transaction Threads:** Live chat discussions attached directly to a specific POS order, Stock Transfer, or Vendor Invoice.
- **Enterprise Support Ticketing:**
  - Handles internal escalations (POS register hardware issue, stock variance) and customer tickets (WhatsApp inbound, return requests).
  - SLA tracking and priority levels (`Low`, `Medium`, `High`, `Urgent`).
  - Private internal team notes vs customer-visible public replies.

### 3.10 Procurement & Vendor Management
- Purchase workflow: `Purchase Requisition` $\rightarrow$ `Purchase Order (PO)` $\rightarrow$ `Goods Received Note (GRN)` $\rightarrow$ `Vendor Bill` $\rightarrow$ `Debit Note`.
- Landed cost allocation (freight, shipping, customs duty distributed across unit valuations).
- 3-Way Matching: Automated verification comparing PO agreed rates, GRN received quantities, and Vendor Bill line items.
- Vendor Bill Settlements: Full, partial, down-payment, and installment tracking against vendor balances.
- Debit Notes: Purchase returns and vendor pricing claim write-downs.
- Vendor statement of accounts and accounts payable aging.

### 3.11 Dynamic Multi-Tax Engine
- Flat tax rates (e.g. VAT 5%, 15%, 20%).
- Split tax rules (e.g. GST CGST + SGST for intra-state vs IGST for inter-state; Canadian GST + PST).
- Compound / cascading taxes (tax applied on top of subtotal + prior taxes).
- Tax-inclusive reverse calculations ($\text{Base} = \frac{\text{Gross}}{1 + r}$).
- Customer tax exemptions and zero-rated export handling.

### 3.12 Double-Entry Accounting Ledger & Financial Year Management
- Hierarchical Chart of Accounts: Assets (1000s), Liabilities (2000s), Equity (3000s), Revenue (4000s), COGS (5000s), Expenses (6000s).
- **Financial Year Lifecycle:** Support for multiple fiscal calendars (Jan-Dec, Apr-Mar, Jul-Jun, 4-4-5 retail).
- **Accounting Period Locks:** Soft monthly locks (review mode) and hard fiscal closes preventing retroactive postings.
- **Automated Year-End Closing Entry:** Automated zeroing of nominal accounts (Revenue & Expenses) and transferring Net Profit / Loss into **Retained Earnings (`3020`)**.
- **Fiscal Document Numbering:** Automatic sequence reset per financial year (e.g. `INV/26-27/0001`).
- Automated balanced journal entries triggered by POS sales, returns, purchases, payments, and stock write-offs.
- Financial Statements: Real-time Profit & Loss (P&L), Balance Sheet, Trial Balance, General Ledger.
- Accounts Receivable (AR) & Accounts Payable (AP) aging reports ($0-30$, $31-60$, $61-90$, $90+$ days).
- Cash drawer and bank account reconciliation.
- **Fixed Asset Management & Depreciation Engine:** Fixed asset capitalization, Straight-Line & Declining-Balance schedules, automated monthly depreciation batch entries (`6050 Deprec Expense` to `1590 Accum Deprec`), and asset disposal gain/loss tracking.

### 3.13 System Security, Session Guard & Performance Engine
- **Zero-Trust Perimeter:** TLS 1.3, internal mTLS service mesh, and hardened CSP/CSRF/HSTS headers.
- **Authentication & Weak Password Defense:** Salted Argon2id hashing, NIST SP 800-63B standards, zxcvbn entropy scoring ($\ge 3$), 100K breached password blacklist, and contextual user data rejection.
- **Login Attempt Restrictions & Brute-Force Shield:** Dual-layer Redis tracking (IP + account), progressive delays, and 5-attempt / 15-minute account lockouts with automated user alerts.
- **Forgot & Reset Password Lifecycle:** Cryptographically random single-use tokens (SHA-256 hash stored in DB, 15-minute TTL), timing-attack immunity, anti-enumeration masks, and automatic global session revocation upon reset.
- **Single-Device Session Enforcement:** Configurable single active session policy; logging in on a new device terminates previous sessions via Redis JTI blacklisting; strict physical POS register binding.
- **Authentication Audit Logs (`auth_logs`):** Full security event tracking with client IP, user agent, and device fingerprints; self-service active device dashboard.
- **Multi-Tier Rate Limiting:** Redis Token Bucket / Sliding Window algorithm with dedicated high-throughput burst allowances for POS cashiers ($300\text{ req/min}$) and strict thresholds on login/reset ($5\text{ req/min}$).
- **Multi-Tier Caching & Stampede Prevention:** Process-local L1 Go memory cache ($<1\mu\text{s}$) + distributed L2 Redis cluster ($<1\text{ms}$), Singleflight stampede prevention, and real-time Pub/Sub cache invalidation.
- **Strict Multi-Tenant Isolation & PCI-DSS Scope:** Compulsory query parameterization (`organization_id = $1`) with zero raw cardholder data storage (P2PE tokenized EMV terminals).
- **Column-Level Encryption:** Sensitive credentials (WhatsApp tokens, payment secrets, bank accounts) encrypted at rest via AES-256-GCM.
- **Tamper-Evident Audit Logging:** Append-only audit logs for all security, cash drawer, and financial overrides.
- **Disaster Recovery & Continuous Archiving:** Continuous 60-second WAL streaming (`pgBackRest`), nightly cold snapshots with client-side AES-256 encryption, Point-in-Time Recovery (PITR), and self-service tenant export/import tools.

### 3.14 Dynamic System Settings & Packaged Product Configuration
- **Commercial Packaged Model:** Strict separation of static installation infrastructure (`.env`, `DATABASE_URL`, `REDIS_URL`, master encryption keys) from business settings.
- **Form-Driven Runtime Configuration:** All operational rules (negative stock toggle, receipt auto-print, cash drawer pulses, quotation/invoice sequence patterns, tax rounding algorithms, system account mappings) managed dynamically through UI forms.
- **4-Tier Inheritance Cascade:** Built-in System Defaults $\rightarrow$ Organization Policies $\rightarrow$ Branch Overrides $\rightarrow$ Register/Terminal Hardware Overrides.
- **Zero-Restart Hot Updates:** Redis Pub/Sub invalidates local in-memory L1 caches in milliseconds, propagating setting changes live to cashier terminals and microservices without service restarts.
- **AES-256-GCM Encrypted Credentials:** Third-party API keys (WhatsApp Cloud API, payment gateways, SMTP passwords) securely encrypted at rest.

### 3.15 Reports, Business Intelligence & Analytics Engine
- **Visual Dashboards & Metric Cards:** Interactive KPI cards with period-over-period delta indicators, micro-sparklines, and ApexCharts graphs.
- **Multi-Dimension Filter Engine:** Date presets (`Today`, `MTD`, `YTD`, custom range), Branch/Warehouse selector, Cashier, Customer/Vendor, Category, and Payment Tender filters.
- **Multi-Format Export Engine:** Branded executive PDFs (`#766a7a`), multi-sheet Excel workbooks (`.xlsx`) with formulas, streaming CSVs for $>50\text{K}$ rows, and 80mm thermal summary slips.
- **Asynchronous Batch Processor:** Redis Streams queue with WebSocket progress and completion notifications for heavy reports.
- **7 Comprehensive Report Domains:** Sales & POS, B2B Accounts Receivable, Procurement & Accounts Payable, Inventory & Warehouse, Tax & Compliance, Double-Entry Financial, and Audit & Security.

---

## 4. Development Phases & Roadmap Milestones

### Phase 1: Foundation, Onboarding, Dynamic RBAC & System Settings
- Workspace scaffold: Docker Compose topology, API Gateway, and Go microservices skeletons.
- Nuxt 3 frontend initialized with Tailwind CSS (`#766a7a` theme).
- PostgreSQL schema setup: Organizations, Branches, Warehouses, Registers, Master Permissions, and Dynamic Settings.
- Onboarding wizard and Tier 1 / Tier 2 seeder engine with reset scripts.
- Dynamic RBAC engine: Role creation, permission tree, and token validation middleware.
- Dynamic Settings engine: 4-tier inheritance resolver, Redis Pub/Sub invalidation, and UI admin forms.

### Phase 2: Multi-UOM Catalog & Multi-Location Inventory
- Multi-UOM engine: Categories, conversion matrices, and packaging unit pricing.
- Product Master: Variants, SKUs, and barcode generator (EAN-13, Code 128).
- Multi-warehouse stock tracking strictly recorded in Base UOM.
- Inter-warehouse transfer orders (in-transit tracking) and inventory adjustments with audit trail.

### Phase 3: High-Speed Web POS & Promotions Engine
- Promotions engine: Line/Cart discounts, coupon validation, and Buy-X-Get-Y (BXGY) algorithms.
- Cashier POS screen layout with category tabs and cart ticket panel.
- Unrestricted Guest / Walk-In checkout with optional customer attachment (`F7`).
- Hardware barcode scanner wedge listener ($<40\text{ms}$) and keyboard hotkeys (`F1`–`F12`).
- Multi-cart parking and resumption.
- Multi-tender split payment modal, quick-cash calculator, and change display.
- ESC/POS thermal receipt printing and Cashier Shift Management (Opening Float, X/Z Reports).

### Phase 4: B2B Commercial Sales, Invoicing & Procurement
- Complete B2B Sales cycle: Quotations, Proforma Invoices, Final Tax Invoices, and Delivery Challans.
- Vendor purchase orders, Goods Received Notes (GRN), and landed cost allocations.
- Dynamic Multi-Tax engine (VAT, split GST, compound taxes, inclusive/exclusive pricing).

### Phase 5: WhatsApp Cloud API, Team Chat & Support Desk
- Notification microservice: WhatsApp Cloud API outbound templates and inbound webhook processor.
- Collaboration microservice: WebSocket-powered internal team chat, branch channels, and transaction threads.
- Support ticketing state machine with SLA tracking and customer/internal routing.

### Phase 6: Double-Entry Accounting, Financial Years & Reports
- Chart of Accounts configuration and ledger service.
- Financial Year management, period locking (soft close), and automated year-end closing to Retained Earnings.
- Automated journal entry triggers from POS checkout, invoices, payments, and inventory adjustments.
- Real-time financial reporting: Trial Balance, Balance Sheet, Profit & Loss (Income Statement), AR/AP Aging.

### Phase 7: Polish, Hardening & Future Form Factors
- Audit logs and transaction security controls.
- POS offline caching (IndexedDB) with background synchronization.
- Preparation for Desktop (Tauri / Electron) and PWA packaging.
- End-to-end integration testing and containerized production deployment.
