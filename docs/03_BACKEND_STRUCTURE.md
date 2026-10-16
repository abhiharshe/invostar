# ⚙️ Invostar — Backend Microservices Architecture & Directory Structure

This document details the Go microservices architecture, package design, inter-service communication protocols, and shared libraries for the **Invostar** backend.

---

## 1. Microservices Decomposition & Service Responsibilities

To achieve horizontal scalability, high fault tolerance, and independent deployability, the backend is partitioned into dedicated domain microservices.

```
backend/
├── cmd/                            # Microservice execution entrypoints
│   ├── gateway/                    # Edge API Gateway & Ingress Reverse Proxy
│   ├── auth-service/               # Identity, Authentication & Dynamic RBAC
│   ├── org-service/                # Organization, Branch, Warehouse & Register Hierarchy
│   ├── catalog-service/            # Products, Variants, SKUs, Barcodes & UOMs
│   ├── inventory-service/          # Multi-Warehouse Stock, Transfers & Adjustments
│   ├── pos-service/                # POS Cashier Sessions, Shifts, Carts & Checkout
│   ├── billing-service/            # B2B Invoicing, Quotations, POs, GRN & Landed Costs
│   ├── tax-service/                # Dynamic Multi-Tax Rules & Calculation Engine
│   ├── accounting-service/         # Chart of Accounts, Double-Entry Ledger & Financial Reports
│   ├── notification-service/       # WhatsApp Cloud API, Email & SMS Notifications
│   └── collaboration-service/      # Real-Time Team Chat & Support Ticketing System
│
├── internal/                       # Private domain logic per service
│   ├── auth/                       # Auth domain use cases, entities, and SQL repos
│   ├── org/                        # Org domain
│   ├── catalog/                    # Catalog domain
│   ├── inventory/                  # Inventory domain
│   ├── pos/                        # POS billing counter domain
│   ├── billing/                    # Invoicing and procurement domain
│   ├── tax/                        # Dynamic tax engine domain
│   ├── accounting/                 # Double-entry ledger domain
│   ├── notification/               # WhatsApp dispatchers and webhook handlers
│   └── collaboration/              # WebSocket chat hubs and ticket state machine
│
├── pkg/                            # Shared enterprise libraries (cross-service)
│   ├── authctx/                    # Tenant, Branch, and User context extraction from tokens
│   ├── decimal/                    # shopspring/decimal financial rounding helpers
│   ├── eventbus/                   # Message broker abstraction (RabbitMQ / NATS / Redis Streams)
│   ├── logger/                     # Structured JSON logging with trace correlation IDs (slog)
│   ├── response/                   # Standardized API response envelopes and error payloads
│   ├── rbac/                       # Permission evaluation helpers and policy cache
│   ├── ratelimit/                  # Redis Sliding Window & Token Bucket rate limit middleware
│   ├── cache/                      # Multi-tier L1/L2 cache manager with Singleflight stampede guard
│   ├── password/                   # NIST SP 800-63B password validator, zxcvbn, and breach filter
│   └── database/                   # pgxpool connection manager and transaction runners
│
├── proto/                          # Protocol Buffer definitions for gRPC inter-service RPC
│   ├── auth/v1/auth.proto
│   ├── inventory/v1/inventory.proto
│   ├── tax/v1/tax.proto
│   └── accounting/v1/accounting.proto
│
├── migrations/                     # Database schema migrations (PostgreSQL)
│   ├── 000001_create_orgs.up.sql
│   ├── 000002_create_rbac.up.sql
│   ├── 000003_create_catalog.up.sql
│   ├── 000004_create_inventory.up.sql
│   ├── 000005_create_pos.up.sql
│   ├── 000006_create_accounting.up.sql
│   ├── 000007_create_collaboration.up.sql
│   └── ...
├── go.mod
└── go.sum
```

---

## 2. Service Catalog & Port Allocation

| Service | Port | Protocol | Primary Scope |
| :--- | :--- | :--- | :--- |
| **API Gateway** | `8080` | HTTP / WS | Ingress, Auth token validation, routing, rate limiting |
| **Auth & RBAC Service** | `8081` / `9081` | HTTP / gRPC | User identity, dynamic roles, permissions, JWT claims |
| **Org & Location Service** | `8082` / `9082` | HTTP / gRPC | Companies, Branches, Warehouses, Registers |
| **Catalog Service** | `8083` / `9083` | HTTP / gRPC | Product variants, barcodes, pricing tiers, UOMs |
| **Inventory Service** | `8084` / `9084` | HTTP / gRPC | Stock levels, in-transit transfers, adjustments, WAC |
| **POS & Billing Service** | `8085` / `9085` | HTTP / gRPC | Cashier shifts, cart hold/recall, checkout, receipts |
| **Invoicing & Procure Service** | `8086` / `9086` | HTTP / gRPC | B2B invoices, quotes, POs, GRN, landed costs |
| **Tax Service** | `8087` / `9087` | HTTP / gRPC | VAT/GST calculation, split tax, inclusive/exclusive math |
| **Accounting Service** | `8088` / `9088` | HTTP / gRPC | Chart of accounts, automated journal entries, P&L, BS |
| **Notification Service** | `8089` / `9089` | HTTP / gRPC | WhatsApp Cloud API, outbound templates, webhooks |
| **Collaboration Service** | `8090` / `9090` | HTTP / WS | Real-time internal team chat, support tickets |

---

## 3. Standard Internal Service Layout (Clean Architecture)

Every individual microservice implements a uniform internal structure to maintain consistency across the engineering team:

```
backend/internal/<domain>/
├── domain/                         # Pure business logic, entities, value objects & domain errors
│   ├── entity.go
│   └── errors.go
├── ports/                          # Input/output contracts
│   ├── repository.go               # Secondary port: Database storage interface
│   └── service.go                  # Primary port: Use-case interface
├── service/                        # Use-case business implementation
│   └── service.go
├── repository/postgres/            # Database adapter using pgxpool
│   ├── queries.go
│   └── repository.go
└── transport/
    ├── http/                       # REST endpoints and DTO validators
    │   ├── handler.go
    │   └── dto.go
    └── grpc/                       # gRPC server implementation (using proto contracts)
        └── server.go
```

---

## 4. Inter-Service Communication Patterns

### 4.1 Synchronous Communication: gRPC
When low-latency, strongly-typed synchronous queries are required (e.g. `pos-service` querying `tax-service` to compute line-item taxes during checkout):
- Services communicate via high-performance **gRPC** over HTTP/2 using Protocol Buffers.
- All requests carry metadata headers: `X-Organization-ID`, `X-Branch-ID`, `X-User-ID`, and `X-Correlation-ID`.

### 4.2 Asynchronous Event-Driven Architecture: Event Bus
Business operations emit immutable domain events onto the event bus (RabbitMQ, NATS, or Redis Streams). Downstream services consume these asynchronously to avoid tight coupling:

```mermaid
sequenceDiagram
    autonumber
    participant POS as POS Service
    participant EventBus as Message Broker
    participant Inv as Inventory Service
    participant Ledger as Accounting Service
    participant Notif as Notification Service (WhatsApp)
    participant Collab as Collaboration Service

    POS->>EventBus: Publish 'order.completed' (OrderID, Items, Total, CustomerPhone)
    
    par Async Consumers
        EventBus->>Inv: Consume 'order.completed' -> Decrement Stock Ledger
    and
        EventBus->>Ledger: Consume 'order.completed' -> Post Balanced Journal Entry
    and
        EventBus->>Notif: Consume 'order.completed' -> Send WhatsApp E-Receipt to Customer
    and
        EventBus->>Collab: Consume 'order.completed' -> Emit WebSocket update to Store Channel
    end
```

---

## 5. Shared Libraries (`backend/pkg/`)

1. **`pkg/authctx`:** Extracts and injects tenant isolation claims (`organization_id`, `branch_id`, `user_id`, permissions array) to and from Go `context.Context`.
2. **`pkg/decimal`:** Standardizes financial rounding (Half-Up) and prevents floating-point inaccuracies when calculating money and inventory stock.
3. **`pkg/rbac`:** Provides high-speed in-memory or Redis-backed permission checks (`rbac.HasPermission(ctx, "pos:cart:discount")`).
4. **`pkg/eventbus`:** Unified publisher and subscriber interfaces supporting retry policies, dead-letter queues, and trace context propagation.
5. **`pkg/logger`:** Structured JSON logger with automatic inclusion of `correlation_id`, `tenant_id`, and `service_name`.

