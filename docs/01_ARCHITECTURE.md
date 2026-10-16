# 🏛️ Invostar — System Architecture Specification

This document details the software architecture, design patterns, and engineering principles for the **Invostar** platform.

---

## 1. High-Level Architecture Overview

Invostar is architected as a **modular service-oriented monolith** (Modular Monolith) with strict internal domain boundaries. This structure provides the simplicity and operational velocity of a single deployable unit while maintaining clean decoupling that allows individual domains to be extracted into standalone microservices if needed as scale demands.

```mermaid
graph TD
    ClientWeb["Web Browser / PWA (Cashier Counter & Admin)"]
    DesktopApp["Future Desktop / Tablet Wrapper (Tauri / Electron)"]
    
    subgraph Edge ["Edge / Ingress Layer"]
        Nginx["Reverse Proxy (Nginx / Caddy / Cloudflare)"]
    end
    
    subgraph FrontendApp ["Nuxt.js 3 SSR & Client"]
        NuxtSSR["Nuxt Server (SSR & Static Assets)"]
        PiniaState["Client-Side Pinia Stores (POS, Cart, Auth)"]
    end
    
    subgraph BackendApp ["Go (Golang) Application Engine"]
        HTTPRouter["HTTP / REST API (Chi Router)"]
        WSHub["WebSocket Event Hub (Live Stock & POS Sync)"]
        
        subgraph Domains ["Core Domain Services"]
            AuthDomain["Auth & RBAC Domain"]
            OrgDomain["Organization & Location Domain"]
            CatalogDomain["Catalog & Barcode Domain"]
            InventoryDomain["Inventory & Multi-Warehouse Domain"]
            POSDomain["POS Counter & Session Domain"]
            InvoicingDomain["B2B Billing & Invoicing Domain"]
            ProcureDomain["Procurement & GRN Domain"]
            LedgerDomain["Double-Entry Accounting Domain"]
            TaxDomain["Dynamic Multi-Tax Domain"]
        end
    end
    
    subgraph DataLayer ["Persistence & Messaging (Docker)"]
        Postgres[(PostgreSQL 16+ Primary)]
        Redis[(Redis 7+ Pub/Sub & Cache)]
    end
    
    ClientWeb --> Nginx
    DesktopApp --> Nginx
    Nginx --> NuxtSSR
    Nginx --> HTTPRouter
    Nginx --> WSHub
    
    HTTPRouter --> Domains
    WSHub --> Domains
    Domains --> Postgres
    Domains --> Redis
```

---

## 2. Go Backend Architecture (Clean Architecture / Hexagonal)

The backend follows the **Clean Architecture** pattern (Ports and Adapters). Dependencies strictly point inwards:
$$\text{Transport (HTTP/WS)} \longrightarrow \text{Application Services / Use Cases} \longrightarrow \text{Domain Models / Repositories}$$

### Layer Definitions

```
backend/internal/
├── domain/                    # Enterprise business rules & entities (pure Go, zero external dependencies)
│   ├── product.go
│   ├── stock.go
│   ├── order.go
│   ├── journal.go
│   └── errors.go
├── ports/                     # Interfaces defining contracts
│   ├── repositories.go        # Secondary ports (DB access)
│   └── services.go            # Primary ports (Use case interfaces)
├── service/                   # Application use-case implementations
│   ├── pos_service.go
│   ├── inventory_service.go
│   └── ledger_service.go
├── repository/postgres/       # Secondary adapters (PostgreSQL implementation using pgx)
│   ├── product_repo.go
│   ├── stock_repo.go
│   └── journal_repo.go
└── transport/http/            # Primary adapters (HTTP handlers, middleware, DTO validation)
    ├── handler_pos.go
    ├── handler_inventory.go
    └── middleware_auth.go
```

### Invariants:
1. **Domain layer has no SQL or HTTP knowledge:** Domain entities only contain core business logic, validation rules, and domain events.
2. **Transactional Units of Work:** Complex operations involving multiple entities (e.g. POS checkout affecting stock and creating journal entries) are executed inside an explicit database transaction managed by the service layer.
3. **Pessimistic Concurrency for Inventory:** Critical inventory stock decrements use `SELECT ... FOR UPDATE` to avoid race conditions and negative inventory balances during concurrent checkouts.

---

## 3. Nuxt.js 3 Frontend Architecture

The frontend is structured to serve two distinct personas with distinct UX requirements:
1. **The POS Billing Operator:** Real-time, keyboard-optimized, high-contrast, distraction-free fullscreen UI where every millisecond counts.
2. **The Back-Office Administrator / Accountant:** Rich data tables, multi-step forms, document generation (PDF), and analytical reporting charts.

### Client-Side State Architecture

```mermaid
graph LR
    subgraph Hardware ["Hardware Layer"]
        BarcodeScanner["USB / Bluetooth Scanner"]
        ThermalPrinter["ESC/POS Printer"]
    end
    
    subgraph Composables ["Nuxt Composables"]
        useBarcode["useBarcodeScanner()"]
        usePrinter["useReceiptPrinter()"]
        useApi["useApi()"]
        useHotkeys["useKeybindings()"]
    end
    
    subgraph Stores ["Pinia Reactive State"]
        posCart["posCart Store (Active & Parked Carts)"]
        authStore["auth Store (Token, Permissions, Branch)"]
        registerStore["registerStore (Active Float, Cashier Shift)"]
    end
    
    subgraph Views ["Vue 3 Components"]
        POSView["POS View (#766a7a)"]
        PaymentModal["Multi-Tender Payment Modal"]
    end
    
    BarcodeScanner --> useBarcode
    useBarcode --> posCart
    useHotkeys --> POSView
    posCart --> POSView
    POSView --> PaymentModal
    PaymentModal --> usePrinter
    usePrinter --> ThermalPrinter
```

---

## 4. Multi-Tenant & Multi-Branch Data Isolation

Invostar uses a **shared-database, shared-schema with discriminator columns** model:
- Every table is stamped with `organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE`.
- Branch-specific operational tables are stamped with `branch_id UUID REFERENCES branches(id)`.
- Warehouse-specific stock tables are stamped with `warehouse_id UUID REFERENCES warehouses(id)`.

### Row-Level Security (RLS) & Application Scoping
To guarantee safety against cross-tenant data leaks:
1. **Context Injection:** The Go authentication middleware extracts `organization_id` and the user's authorized `branch_ids` from the verified JWT / session.
2. **Scoped Repositories:** All repository queries accept `ctx context.Context` which contains the tenant scope and automatically parameterizes queries with `organization_id = $1`.

---

## 5. Event Flow & Real-Time Sync

To ensure inventory balances on the back-office dashboard reflect live POS counter sales across multiple branches, an internal event bus with Redis Pub/Sub is utilized:

```mermaid
sequenceDiagram
    autonumber
    actor Cashier
    participant POS as POS Web App
    participant API as Go Backend API
    participant DB as PostgreSQL
    participant Redis as Redis Pub/Sub
    participant Admin as Back-Office Dashboard
    
    Cashier->>POS: Scans Barcode & Completes Payment
    POS->>API: POST /api/v1/pos/checkout
    activate API
    API->>DB: Begin DB Transaction
    API->>DB: Deduct Stock (SELECT FOR UPDATE)
    API->>DB: Insert POS Order & Items
    API->>DB: Insert Balanced Journal Entries
    API->>DB: Commit DB Transaction
    API->>Redis: Publish Event 'stock:updated' (warehouse_id, sku, qty)
    API-->>POS: 201 Created (Order ID & Receipt Payload)
    deactivate API
    POS->>POS: Print ESC/POS Receipt
    
    Redis-->>Admin: WebSocket Push 'stock:updated'
    Admin->>Admin: Update Low-Stock Badges & Graphs in Real-Time
```

---

## 6. High Availability & Scalability Path

- **Stateless API:** The Go backend contains no sticky in-memory state. Multiple instances can run behind an Nginx or HAProxy load balancer.
- **Connection Pooling:** PostgreSQL connections are managed via `pgxpool` with strict max limits and timeouts.
- **Read Replicas:** High-volume reporting queries (Balance Sheet, P&L, Inventory Valuation) can be routed to PostgreSQL read replicas without impacting POS checkout write throughput.

