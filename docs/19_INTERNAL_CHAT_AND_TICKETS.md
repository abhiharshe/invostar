# 🎫 Invostar — Support Ticket System

This document specifies the workflows for the **Support Ticket System**. Internal team chat was dropped on 2026-12-26 (migration `000028`); the file name is kept so existing links work.

Live ticket status changes are pushed over a WebSocket at `/api/v1/support/ws?token=<jwt>` (event `ticket:status:changed`, permission `tickets:ticket:view`, Redis Pub/Sub across nodes).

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

