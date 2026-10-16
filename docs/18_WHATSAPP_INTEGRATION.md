# 💬 Invostar — WhatsApp Cloud API Integration Specification

This document details the architecture, workflows, webhook handlers, and template management for **WhatsApp messaging** within Invostar.

---

## 1. Objectives & Capabilities

Invostar integrates natively with the **Meta WhatsApp Cloud API (Graph API v20.0+)** to automate transactional customer communications and provide a two-way customer support desk.

### Core Capabilities:
1. **Digital POS Receipts:** Cashier clicks "Send to WhatsApp" or system auto-sends an e-receipt link/PDF to customer's mobile number upon checkout completion.
2. **B2B Invoicing & Payment Links:** One-click dispatch of branded Tax Invoices (PDF) and secure online payment links to clients.
3. **Logistics & Delivery Challans:** Real-time dispatch alerts to customers with delivery challan details and driver tracking.
4. **Vendor Purchase Orders:** Automated dispatch of Purchase Order documents directly to vendor sales reps.
5. **Two-Way Customer Support & Inbound Webhooks:** Inbound WhatsApp messages from customers automatically create or append to **Support Tickets** in the collaboration hub, allowing staff to converse without leaving Invostar.

---

## 2. WhatsApp Notification Architecture

```mermaid
graph TD
    subgraph Invostar ["Invostar Platform"]
        POS["POS / Invoicing Service"]
        NotifSvc["Notification Microservice"]
        CollabSvc["Collaboration / Ticket Service"]
        Queue["RabbitMQ / Redis Queue ('whatsapp:outbound')"]
    end

    subgraph MetaCloud ["Meta WhatsApp Cloud API"]
        GraphAPI["Meta Graph API (POST /messages)"]
        Webhook["Meta Webhook (POST /webhook)"]
    end

    subgraph Recipients ["End Users"]
        Customer["Customer WhatsApp App"]
        Vendor["Vendor WhatsApp App"]
    end

    POS -->|Emit 'order.completed'| Queue
    Queue --> NotifSvc
    NotifSvc -->|Outbound HSM Template| GraphAPI
    GraphAPI --> Customer
    GraphAPI --> Vendor

    Customer -->|Customer Replies| Webhook
    Webhook --> NotifSvc
    NotifSvc -->|Inbound Message| CollabSvc
    CollabSvc -->|Display in Support Ticket Inbox| POS
```

---

## 3. Pre-Approved WhatsApp Message Templates (HSM)

For outbound business-initiated messages outside a 24-hour service window, Meta requires pre-approved **Highly Structured Message (HSM)** templates:

### 3.1 Template: `pos_digital_receipt`
- **Category:** `UTILITY`
- **Header:** `Document (Receipt PDF attachment)`
- **Body Text:**
  ```text
  Hello {{1}}, thank you for shopping at {{2}}!
  Your receipt #{{3}} for {{4}} is attached below.
  Items purchased: {{5}}
  We appreciate your business!
  ```
- **Interactive Quick Reply Buttons:**
  - `[📄 Download PDF]` (URL button)
  - `[💬 Contact Support]` (Triggers inbound support chat)

### 3.2 Template: `b2b_invoice_dispatch`
- **Category:** `UTILITY`
- **Header:** `Document (Tax Invoice PDF)`
- **Body Text:**
  ```text
  Dear {{1}}, Tax Invoice #{{2}} from {{3}} has been issued for the amount of {{4}}.
  Due date: {{5}}.
  ```
- **Interactive Buttons:**
  - `[💳 Pay Online]` (URL with payment gateway link)
  - `[📄 View Invoice]` (Direct PDF link)

---

## 4. Webhook Ingestion & Two-Way Customer Chat

When a customer replies to an invoice or sends a message to the store's business phone number:

1. **Webhook Verification (`GET /api/v1/whatsapp/webhook`):**
   - Validates `hub.mode`, `hub.challenge`, and `hub.verify_token`.
2. **Event Processing (`POST /api/v1/whatsapp/webhook`):**
   - Receives payload:
     ```json
     {
       "object": "whatsapp_business_account",
       "entry": [{
         "changes": [{
           "value": {
             "messaging_product": "whatsapp",
             "contacts": [{"profile": {"name": "Jane Doe"}, "wa_id": "15551234567"}],
             "messages": [{
               "from": "15551234567",
               "id": "wamid.HBgL...",
               "timestamp": "1729000000",
               "text": {"body": "Hi, I have a question about invoice #INV-1042"}
             }]
           }
         }]
       }]
     }
     ```
3. **Routing to Support Tickets:**
   - The Notification Service extracts the sender phone number and looks up the Customer profile.
   - If an open support ticket exists for this customer, the message is appended to the thread.
   - If no open ticket exists, a new **Support Ticket** is spawned with source `WHATSAPP` and assigned to the store support queue.
   - The staff's response in the ticket UI is dispatched back via Meta Graph API as a session message.

---

## 5. Database Schema Blueprint

```sql
-- Tracked outbound and inbound WhatsApp messages
CREATE TABLE whatsapp_messages (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    branch_id UUID REFERENCES branches(id) ON DELETE SET NULL,
    direction VARCHAR(10) NOT NULL,            -- 'outbound', 'inbound'
    recipient_phone VARCHAR(50) NOT NULL,
    sender_phone VARCHAR(50) NOT NULL,
    wa_message_id VARCHAR(255) UNIQUE,         -- Meta message ID
    template_name VARCHAR(100),
    message_body TEXT NOT NULL,
    media_url TEXT,
    reference_type VARCHAR(50),                -- 'pos_order', 'invoice', 'support_ticket'
    reference_id UUID,
    status VARCHAR(50) NOT NULL DEFAULT 'queued', -- 'queued', 'sent', 'delivered', 'read', 'failed'
    error_message TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Configured Meta WhatsApp Business Phone Numbers
CREATE TABLE whatsapp_channels (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    branch_id UUID REFERENCES branches(id) ON DELETE SET NULL,
    phone_number_id VARCHAR(100) NOT NULL,
    waba_id VARCHAR(100) NOT NULL,             -- WhatsApp Business Account ID
    display_phone VARCHAR(50) NOT NULL,
    access_token TEXT NOT NULL,                 -- Encrypted system user token
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
```

---

## 6. Resilience & SMS/Email Fallback

If Meta's API returns an error indicating that the customer's phone number is not registered on WhatsApp (Error Code `131026`):
- The notification worker catches the error.
- The notification worker automatically falls back to **SMS (Twilio/AWS SNS)** or **Email (SMTP/SendGrid)** with the invoice link, ensuring zero lost revenue or customer confusion.

