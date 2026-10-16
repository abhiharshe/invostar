# 💬 Invostar — Real-Time Internal Chat & Support Ticket System

This document specifies the architecture, real-time messaging protocol, and ticketing workflows for the **Internal Team Chat** and **Support Ticket System** within Invostar.

---

## 1. System Scope & Core Value

Multi-store retail and warehouse operations suffer from fragmented communications (staff texting over personal apps, lost paper notes, verbal disputes over stock transfers).

Invostar provides an **embedded collaboration hub**:
1. **Real-Time Internal Team Chat:** Instant communication between cashiers, store managers, warehouse pickers, and back-office accountants.
2. **Contextual Transaction Threads:** The ability to open a live chat thread directly attached to any specific POS order, Stock Transfer, or Vendor Invoice.
3. **Enterprise Support Ticket Desk:** A full-featured ticketing system handling both **internal operational escalations** (e.g. POS printer failure, stock shortage dispute) and **external customer support queries** (arriving via WhatsApp or Email).

---

## 2. Real-Time Team Chat Architecture

```mermaid
graph TD
    subgraph Clients ["Web & POS Clients (Nuxt 3)"]
        CashierPOS["Cashier POS Terminal"]
        ManagerWeb["Store Manager Portal"]
        WarehouseTab["Warehouse Tablet"]
    end

    subgraph CollabService ["Collaboration Microservice (Go)"]
        WSHub["WebSocket Connection Broker"]
        ChatEngine["Chat & Channel Engine"]
        TicketEngine["Ticketing & SLA State Machine"]
    end

    subgraph BrokerAndDB ["Persistence & Pub/Sub"]
        RedisPubSub["Redis Pub/Sub (Cross-Node WS Sync)"]
        Postgres[(PostgreSQL 16+)]
    end

    CashierPOS <-->|WebSocket| WSHub
    ManagerWeb <-->|WebSocket| WSHub
    WarehouseTab <-->|WebSocket| WSHub

    WSHub <--> RedisPubSub
    WSHub --> ChatEngine
    WSHub --> TicketEngine

    ChatEngine --> Postgres
    TicketEngine --> Postgres
```

---

## 3. Chat Channels & Contextual Discussions

### 3.1 Channel Types
1. **Branch / Store Channels (Auto-Provisioned):** Every branch automatically has a channel (e.g. `#downtown-branch-staff`) where all active staff are subscribed.
2. **Departmental Channels:** Dedicated rooms such as `#accounting-team`, `#inventory-supervisors`, `#procurement`.
3. **Direct Messages (1-on-1):** Private real-time messaging between any two authenticated staff members.
4. **Contextual Transaction Threads (Embedded Chat):**
   - When inspecting a Stock Transfer Order or a disputed POS Order, staff can click **"Discuss Transaction"**.
   - Spawns a dedicated thread linked to `reference_type: 'stock_transfer'` and `reference_id: <transfer_id>`.
   - Any warehouse staff or store manager inspecting that transfer sees the exact discussion history.

### 3.2 Real-Time WebSocket Protocol
- Connection endpoint: `ws://api.invostar.local/api/v1/collaboration/ws?token=<jwt>`
- Events:
  - `chat:message:send` / `chat:message:receive`
  - `chat:typing:indicator` (shows `"Alex is typing..."`)
  - `user:presence:update` (Online, Away, Shift Off)
  - `ticket:status:changed` (Triggers real-time notification badge)

---

## 4. Support Ticket Desk & Workflows

### 4.1 Ticket Categories & Sources

```
┌────────────────────────────────────────────────────────┐
│                   SUPPORT TICKET INBOX                 │
├──────────────────────────┬─────────────────────────────┤
│  INTERNAL ESCALATIONS    │  CUSTOMER TICKETS           │
│  - POS Hardware Glitch   │  - WhatsApp Inbound Query   │
│  - Cash Float Discrepancy│  - Billing / Invoice Dispute│
│  - Warehouse Damaged GRN │  - Product Return Request   │
└──────────────────────────┴─────────────────────────────┘
```

### 4.2 Ticket State Machine & SLA Rules

```mermaid
stateDiagram-v2
    [*] --> New
    New --> Assigned : Manager / Auto-Routing
    Assigned --> InProgress : Agent starts work
    InProgress --> PendingCustomer : Requesting info from customer
    InProgress --> PendingInternal : Requesting info from branch
    PendingCustomer --> InProgress : Customer replies via WhatsApp
    PendingInternal --> InProgress : Branch staff responds
    InProgress --> Resolved : Root cause fixed
    Resolved --> Closed : Confirmed by reporter
    Resolved --> InProgress : Reopened if issue persists
```

- **Priority Levels:**
  - `Urgent` (e.g. POS register offline during peak hours — $30\text{ min SLA}$)
  - `High` (e.g. Inter-store transfer blocked — $2\text{ hour SLA}$)
  - `Medium` (e.g. Price discrepancy on invoice — $8\text{ hour SLA}$)
  - `Low` (e.g. Feature request, general inquiry — $24\text{ hour SLA}$)
- **Internal Notes vs. Public Replies:**
  - Staff can post **Private Notes** (visible only to authenticated employees) to confer on root cause before sending a **Public Reply** to the customer over WhatsApp.

---

## 5. Database Schema Blueprint

```sql
-- Chat Channels (Store rooms, department rooms, direct chats)
CREATE TABLE chat_channels (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    branch_id UUID REFERENCES branches(id) ON DELETE CASCADE,
    name VARCHAR(100),                          -- e.g. 'Downtown Staff', NULL for DMs
    channel_type VARCHAR(50) NOT NULL,          -- 'branch', 'department', 'direct', 'transaction'
    reference_type VARCHAR(50),                 -- 'stock_transfer', 'pos_order', 'invoice'
    reference_id UUID,
    is_private BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Channel Members
CREATE TABLE chat_channel_members (
    channel_id UUID NOT NULL REFERENCES chat_channels(id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    joined_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    last_read_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY(channel_id, user_id)
);

-- Chat Messages
CREATE TABLE chat_messages (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    channel_id UUID NOT NULL REFERENCES chat_channels(id) ON DELETE CASCADE,
    sender_id UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    message_text TEXT NOT NULL,
    attachments JSONB NOT NULL DEFAULT '[]'::jsonb, -- Photos, PDF receipts
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Support Tickets
CREATE TABLE support_tickets (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    branch_id UUID REFERENCES branches(id) ON DELETE SET NULL,
    ticket_number VARCHAR(50) NOT NULL UNIQUE,   -- e.g. 'TCK-20261015-001'
    title VARCHAR(255) NOT NULL,
    description TEXT NOT NULL,
    category VARCHAR(50) NOT NULL,               -- 'pos_hardware', 'inventory', 'billing', 'customer'
    source VARCHAR(50) NOT NULL,                 -- 'internal_staff', 'whatsapp', 'email'
    priority VARCHAR(50) NOT NULL DEFAULT 'medium', -- 'low', 'medium', 'high', 'urgent'
    status VARCHAR(50) NOT NULL DEFAULT 'new',   -- 'new', 'assigned', 'in_progress', 'resolved', 'closed'
    reporter_user_id UUID REFERENCES users(id),  -- If reported by internal staff
    customer_id UUID REFERENCES customers(id),   -- If reported by external customer
    customer_phone VARCHAR(50),
    assigned_user_id UUID REFERENCES users(id),
    sla_due_at TIMESTAMPTZ,
    resolved_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Ticket Comments & Internal Notes
CREATE TABLE ticket_comments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    ticket_id UUID NOT NULL REFERENCES support_tickets(id) ON DELETE CASCADE,
    author_user_id UUID REFERENCES users(id),
    comment_text TEXT NOT NULL,
    is_internal_note BOOLEAN NOT NULL DEFAULT FALSE, -- Internal notes hidden from customer WhatsApp
    attachments JSONB NOT NULL DEFAULT '[]'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
```

