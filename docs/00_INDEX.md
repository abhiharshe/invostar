# 📁 Invostar — Master Documentation Index

Welcome to the **Invostar** documentation repository. All architectural blueprints, functional specifications, and operational runbooks are organized sequentially below:

---

## Master Table of Contents

| Order | Document | Purpose & Scope |
| :---: | :--- | :--- |
| **01** | **[01_ARCHITECTURE.md](./01_ARCHITECTURE.md)** | High-level system design, Clean Architecture, Nuxt 3 client/SSR, and real-time event flow. |
| **02** | **[02_MONOREPO_LAYOUT.md](./02_MONOREPO_LAYOUT.md)** | Monorepo root directory structure, Docker Compose topology, service ingress, and Makefile targets. |
| **03** | **[03_BACKEND_STRUCTURE.md](./03_BACKEND_STRUCTURE.md)** | Go microservices decomposition (`gateway`, `auth`, `catalog`, `inventory`, `pos`, etc.), gRPC, and shared libraries. |
| **04** | **[04_FRONTEND_STRUCTURE.md](./04_FRONTEND_STRUCTURE.md)** | Nuxt.js 3 + Tailwind CSS directory layout, Pinia stores, composables, and `v-can` permission directives. |
| **05** | **[05_UI_UX_AND_DESIGN_SYSTEM.md](./05_UI_UX_AND_DESIGN_SYSTEM.md)** | UI/UX guidelines, theme modes, typography, Remix-icons, spacing scale, component specs, and keyboard ergonomics. |
| **06** | **[06_DATABASE.md](./06_DATABASE.md)** | **Master Database Specification:** Complete PostgreSQL 16+ relational schema (all 16 domains), dual sales models, and indexes. |
| **07** | **[07_SEEDER_AND_ONBOARDING.md](./07_SEEDER_AND_ONBOARDING.md)** | Onboarding wizard, 3-tier system seeders, demo retail catalog, and database reset with safety guardrails. |
| **08** | **[08_RBAC_SYSTEM.md](./08_RBAC_SYSTEM.md)** | Dynamic role creation at runtime, granular `<domain>:<resource>:<action>` permissions, and branch scoping. |
| **09** | **[09_SYSTEM_SECURITY.md](./09_SYSTEM_SECURITY.md)** | Security architecture, Zero-Trust, login attempt lockouts, single-device sessions, password reset, rate limiting, and caching. |
| **10** | **[10_SYSTEM_SETTINGS.md](./10_SYSTEM_SETTINGS.md)** | Dynamic system settings, installation bootstrap vs runtime forms, 4-tier inheritance cascade, and Pub/Sub cache invalidation. |
| **11** | **[11_UOM_SYSTEM.md](./11_UOM_SYSTEM.md)** | Multi-tier Unit of Measure (UOM) engine, packaging conversion matrices, discrete vs continuous units, and pricing. |
| **12** | **[12_POS_SYSTEM.md](./12_POS_SYSTEM.md)** | High-speed POS billing counter, guest checkout, scanner wedge listener, hotkeys, returns & exchanges, and ESC/POS receipts. |
| **13** | **[13_B2B_INVOICING_AND_PROCUREMENT.md](./13_B2B_INVOICING_AND_PROCUREMENT.md)** | Commercial B2B cycle (Quotes, Proformas, Invoices, Delivery Challans, Payments), Procurement (POs, GRN, Landed Cost), and Credit/Debit Notes. |
| **14** | **[14_PROMOTIONS_AND_DISCOUNTS.md](./14_PROMOTIONS_AND_DISCOUNTS.md)** | Promotions engine, coupons, combos, volume tiered pricing, and Buy-X-Get-Y (BXGY) algorithms. |
| **15** | **[15_TAX_ENGINE.md](./15_TAX_ENGINE.md)** | Dynamic Multi-Tax calculation engine (VAT, split GST, compound taxes, inclusive/exclusive reverse math). |
| **16** | **[16_FINANCIAL_YEAR_MANAGEMENT.md](./16_FINANCIAL_YEAR_MANAGEMENT.md)** | Fiscal years, accounting period locking (soft/hard close), automated year-end closing entries, and fiscal sequence resets. |
| **17** | **[17_REPORTS_AND_ANALYTICS.md](./17_REPORTS_AND_ANALYTICS.md)** | Visual analytics dashboards, multi-parameter filters, export formats (PDF, Excel, CSV, Thermal), async generator, and 7 report domains. |
| **18** | **[18_WHATSAPP_INTEGRATION.md](./18_WHATSAPP_INTEGRATION.md)** | Meta WhatsApp Cloud API integration, automated e-receipts, tax invoices, and two-way customer support chat. |
| **19** | **[19_INTERNAL_CHAT_AND_TICKETS.md](./19_INTERNAL_CHAT_AND_TICKETS.md)** | Real-time WebSocket team chat, branch channels, contextual transaction threads, and support ticketing desk. |
| **20** | **[20_TESTING.md](./20_TESTING.md)** | Testing strategy, Go table-driven tests, PostgreSQL transaction rollbacks, Vitest composables, and Playwright E2E. |
| **21** | **[21_DEVELOPMENT_AND_DEPLOYMENT.md](./21_DEVELOPMENT_AND_DEPLOYMENT.md)** | Local development runbook, Docker Compose environment, production deployment, `.env` variables, and Makefile targets. |
| **—**  | **[DEPLOYMENT.md](../DEPLOYMENT.md)** | **Master Enterprise Production Deployment Runbook:** Topologies, host hardening, kernel tuning, SSL/TLS, PITR, and incident playbooks. |
