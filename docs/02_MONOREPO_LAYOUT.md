# 🌐 Invostar — Monorepo Architecture & Directory Layout

This document details the high-level monorepo organization, containerization topology, and shared tooling across the **Invostar** project.

---

## 1. Monorepo Philosophy & Layout

Invostar is architected as a modular monorepo supporting a **microservices-based Go backend** and a **Nuxt.js 3 frontend**, orchestrated via Docker Compose.

```
invostar/
├── .agents/                        # AI agent guidelines, custom skills & workflows
│   └── skills/                     # Domain skills (architecture, POS, accounting, testing)
├── docs/                           # Architecture, specifications, and runbooks (00 to 21)
│   ├── 00_INDEX.md                 # Master documentation index
│   ├── 01_ARCHITECTURE.md          # High-level system design and topology
│   ├── 02_MONOREPO_LAYOUT.md       # Monorepo directory blueprint (this document)
│   ├── 03_BACKEND_STRUCTURE.md     # Go microservices architecture and service packages
│   ├── 04_FRONTEND_STRUCTURE.md    # Nuxt.js 3 frontend structure and state model
│   ├── 05_UI_UX_AND_DESIGN_SYSTEM.md # UI/UX guidelines, theme, Remix-icons & components
│   ├── 06_DATABASE.md              # Master PostgreSQL relational schema and migrations
│   ├── 07_SEEDER_AND_ONBOARDING.md # Onboarding wizard, multi-tier seeders and reset
│   ├── 08_RBAC_SYSTEM.md           # Dynamic roles and granular permission matrix
│   ├── 09_SYSTEM_SECURITY.md       # Security architecture, sessions, rate limits & caching
│   ├── 10_SYSTEM_SETTINGS.md       # Dynamic settings engine, forms & cascade resolution
│   ├── 11_UOM_SYSTEM.md            # Multi-tier Unit of Measure and conversion engine
│   ├── 12_POS_SYSTEM.md            # POS counter, barcode scanner wedge, returns & receipts
│   ├── 13_B2B_INVOICING_AND_PROCUREMENT.md # B2B Sales, POs, GRN, Landed cost & Notes
│   ├── 14_PROMOTIONS_AND_DISCOUNTS.md # Promotions, coupons, combos and BXGY offers
│   ├── 15_TAX_ENGINE.md            # Dynamic Multi-Tax engine specification
│   ├── 16_FINANCIAL_YEAR_MANAGEMENT.md # Fiscal years, period locks and closing
│   ├── 17_REPORTS_AND_ANALYTICS.md # Analytics dashboards, exports & 7 report domains
│   ├── 18_WHATSAPP_INTEGRATION.md  # WhatsApp Cloud API messaging and e-invoices
│   ├── 19_INTERNAL_CHAT_AND_TICKETS.md # Real-time team chat and support ticketing system
│   ├── 20_TESTING.md               # Test suites, fixtures, and QA guidelines
│   └── 21_DEVELOPMENT_AND_DEPLOYMENT.md # Dev environment, production deploy & Makefile
│
├── backend/                        # Go (Golang) Microservices Ecosystem
│   ├── cmd/                        # Service entrypoints
│   │   ├── gateway/                # API Gateway & Reverse Proxy
│   │   ├── auth-service/           # Auth, Identity & Dynamic RBAC
│   │   ├── org-service/            # Organizations, Branches, Warehouses & Registers
│   │   ├── catalog-service/        # Products, Variants, SKUs & Barcodes
│   │   ├── inventory-service/      # Stock levels, In-transit transfers & Adjustments
│   │   ├── pos-service/            # Cashier sessions, Shifts, Carts & Checkout
│   │   ├── billing-service/        # B2B Invoices, Quotes, Orders & Challans
│   │   ├── procurement-service/    # Vendor POs, GRN & Landed Costs
│   │   ├── tax-service/            # Dynamic Multi-Tax Engine
│   │   ├── accounting-service/     # Chart of Accounts, Journal entries & Reports
│   │   ├── notification-service/   # WhatsApp Cloud API, Email & SMS
│   │   └── collaboration-service/  # Internal team chat (WS) & Support tickets
│   ├── pkg/                        # Shared Go libraries (decimal, eventbus, authctx)
│   ├── proto/                      # Protocol Buffer definitions for gRPC inter-service RPC
│   ├── migrations/                 # Database schema migrations
│   ├── go.mod
│   └── go.sum
│
├── frontend/                       # Nuxt.js 3 + Tailwind CSS Web & POS Application
│   ├── app.vue
│   ├── nuxt.config.ts
│   ├── tailwind.config.ts          # Invostar design tokens (#766a7a, slate palette)
│   ├── assets/                     # Global CSS, brand styling, typography
│   ├── components/                 # Atomic UI, POS, Chat, Tickets, Inventory, Ledger
│   ├── composables/                # Typed fetch, Barcode listener, Hotkeys, Permissions
│   ├── stores/                     # Pinia state (auth, posCart, chat, tickets, settings)
│   ├── pages/                      # Nuxt routing (POS, ERP, Chat, Tickets, Settings)
│   ├── package.json
│   └── tsconfig.json
│
├── docker/                         # Docker configuration and Compose manifests
│   ├── docker-compose.yml          # Core multi-service development stack
│   ├── docker-compose.infra.yml    # Database, Redis, and Message Broker only
│   ├── Dockerfile.gateway          # API Gateway container
│   ├── Dockerfile.service          # Generic Go microservice multi-stage builder
│   └── Dockerfile.frontend         # Nuxt 3 SSR container
│
├── AGENTS.md                       # AI agent instructions and project invariants
├── ROADMAP.md                      # High-level product features and milestones
├── Makefile                        # Unified command runner (dev, test, lint, migrate)
└── .env.example                    # Sample environment configurations
```

---

## 2. Infrastructure & Inter-Service Topology

```mermaid
graph TD
    Client["Browser / POS Terminal (Nuxt 3 Frontend)"]
    Gateway["API Gateway (Go Reverse Proxy / Ingress)"]

    subgraph CoreServices ["Go Microservices"]
        AuthSvc["Auth & Dynamic RBAC Service"]
        OrgSvc["Organization & Location Service"]
        CatalogSvc["Catalog & Barcode Service"]
        InvSvc["Inventory Service"]
        POSSvc["POS & Billing Service"]
        BillingSvc["Invoicing & Procurement Service"]
        TaxSvc["Tax Engine Service"]
        LedgerSvc["Accounting & Ledger Service"]
        NotifSvc["Notification Service (WhatsApp / Email)"]
        CollabSvc["Collaboration Service (Chat & Tickets)"]
    end

    subgraph Messaging ["Message Broker & Realtime"]
        EventBus["Message Broker (RabbitMQ / NATS / Redis Streams)"]
        WSHub["WebSocket Broker (Live Chat, Stock, POS sync)"]
    end

    subgraph Storage ["Persistence"]
        Postgres[(PostgreSQL 16+ Primary)]
        Redis[(Redis Cache & Session Store)]
    end

    Client --> Gateway
    Client <--> WSHub

    Gateway --> AuthSvc
    Gateway --> OrgSvc
    Gateway --> CatalogSvc
    Gateway --> InvSvc
    Gateway --> POSSvc
    Gateway --> BillingSvc
    Gateway --> TaxSvc
    Gateway --> LedgerSvc
    Gateway --> NotifSvc
    Gateway --> CollabSvc

    POSSvc --> EventBus
    InvSvc --> EventBus
    BillingSvc --> EventBus
    EventBus --> LedgerSvc
    EventBus --> NotifSvc
    EventBus --> WSHub

    CoreServices --> Postgres
    CoreServices --> Redis
    CollabSvc --> WSHub
```

---

## 3. Detailed Component Documentation

For in-depth service layouts, refer to the dedicated architecture specifications:
- **Backend Architecture & Microservices Layout:** [03_BACKEND_STRUCTURE.md](./03_BACKEND_STRUCTURE.md)
- **Frontend Nuxt 3 Application Layout:** [04_FRONTEND_STRUCTURE.md](./04_FRONTEND_STRUCTURE.md)
- **UI/UX & Component Design System:** [05_UI_UX_AND_DESIGN_SYSTEM.md](./05_UI_UX_AND_DESIGN_SYSTEM.md)
- **Master Database Specification:** [06_DATABASE.md](./06_DATABASE.md)
- **Dynamic RBAC Specification:** [08_RBAC_SYSTEM.md](./08_RBAC_SYSTEM.md)
- **System Security & Data Protection:** [09_SYSTEM_SECURITY.md](./09_SYSTEM_SECURITY.md)
- **Dynamic System Settings:** [10_SYSTEM_SETTINGS.md](./10_SYSTEM_SETTINGS.md)
- **WhatsApp Cloud API Integration:** [18_WHATSAPP_INTEGRATION.md](./18_WHATSAPP_INTEGRATION.md)
- **Team Chat & Support Tickets:** [19_INTERNAL_CHAT_AND_TICKETS.md](./19_INTERNAL_CHAT_AND_TICKETS.md)
- **Testing & Verification:** [20_TESTING.md](./20_TESTING.md)
- **Development & Deployment Operations:** [21_DEVELOPMENT_AND_DEPLOYMENT.md](./21_DEVELOPMENT_AND_DEPLOYMENT.md)
- **Master Documentation Index:** [00_INDEX.md](./00_INDEX.md)

