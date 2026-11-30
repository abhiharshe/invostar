# 📑 Invostar — B2B Invoicing, Procurement & Credit/Debit Notes Specification

This document details the commercial B2B sales cycle, procurement operations, partial/full payment tracking, credit and debit notes, and double-entry accounting integration for **Invostar**.

---

## 1. System Philosophy: Dual Sales & Commercial Operations

While Invostar's Web POS caters to high-speed walk-in B2C retail counter checkouts, the **B2B Billing & Procurement Engine** provides an enterprise commercial workflow tailored for wholesale distributors, B2B suppliers, manufacturers, and multi-location merchant networks:

```mermaid
graph TD
    subgraph B2BSalesCycle ["B2B Commercial Sales Lifecycle"]
        Quote["1. Quotation / Estimate (Price Proposal & Terms)"]
        Proforma["2. Proforma Invoice (Advance Payment Demand)"]
        TaxInvoice["3. Commercial Tax Invoice (Posts to AR & Revenue)"]
        DeliveryChallan["4. Delivery Challan (Warehouse Dispatch Note)"]
        CustPayments["5. Customer Payments (Full, Partial & Installments)"]
        CreditNote["6. Credit Note (Sales Return / Pricing Adjustment)"]

        Quote -->|Convert| Proforma
        Quote -->|Direct Convert| TaxInvoice
        Proforma -->|Deposit Received| TaxInvoice
        TaxInvoice --> DeliveryChallan
        TaxInvoice --> CustPayments
        TaxInvoice --> CreditNote
    end

    subgraph ProcurementCycle ["Vendor Procurement & Landed Cost Lifecycle"]
        PO["1. Purchase Order (Vendor Agreement)"]
        GRN["2. Goods Received Note (GRN - Physical Intake)"]
        LandedCost["3. Landed Cost Allocation (Freight & Customs)"]
        VendorBill["4. Vendor Bill (Posts to Accounts Payable)"]
        BillPayments["5. Vendor Bill Payments (Full & Partial Settlements)"]
        DebitNote["6. Debit Note (Purchase Return / Dispute Deduction)"]

        PO --> GRN
        GRN --> LandedCost
        LandedCost --> VendorBill
        VendorBill --> BillPayments
        VendorBill --> DebitNote
    end
```

---

## 2. B2B Sales Workflow Progression

### 2.1 Sales Quotations & Formal Estimates
- **Purpose:** Non-binding commercial proposals detailing products, tiered wholesale packaging pricing (Cartons, Pallets), volume discounts, credit terms, and delivery schedules.
- **Key Fields:** `quotation_number`, `customer_id`, `valid_until` (e.g. 30 days), line items with packaging UOM and conversion factors, freight estimates, and sales notes.
- **Status Lifecycle:** `draft` $\rightarrow$ `sent` $\rightarrow$ `accepted` / `rejected` $\rightarrow$ `converted`.
- **One-Click Actions:**
  - *Convert to Proforma Invoice* (if advance deposit is required).
  - *Convert to Tax Invoice* (if customer has approved terms and order is ready).

---

### 2.2 Proforma Invoices (Advance Payment Requests)
- **Purpose:** Formal billing notice requested before goods are manufactured or released from the warehouse.
- **Advance Payment Accounting:**
  - Deposits received against proforma invoices post to customer liability accounts (**Unearned Revenue / Customer Deposits - Account `2030`**) rather than recognized revenue.
- **Status Lifecycle:** `issued` $\rightarrow$ `partially_paid` $\rightarrow$ `fully_paid` $\rightarrow$ `finalized`.
- Upon final fulfillment, the proforma automatically converts into a commercial Tax Invoice, and unearned customer deposits are allocated to settle the final invoice balance.

---

### 2.3 Commercial Tax Invoices
- **Purpose:** Legally binding commercial invoice establishing Accounts Receivable (AR) and revenue recognition.
- **Credit Terms & Due Dates:**
  - Configurable terms per client: `Net 0` (Immediate), `Net 15`, `Net 30`, `Net 60`, or `Net 90`.
  - Automatically calculates `due_date = invoice_date + payment_terms_days`.
- **Status Progression:**
  ```
  issued  ──>  partially_paid  ──>  paid
    │
    └─── If past due_date ───> overdue
    │
    └─── If cancelled before dispatch ───> cancelled
  ```
- **Line Item UOM Mapping:** Line items record packaging units (e.g. 20 Cartons) and auto-translate into Base UOM quantities (e.g. 480 Pieces) for warehouse inventory deduction.

---

### 2.4 Customer Payments: Full & Partial Tracking
Enterprise B2B buyers frequently settle invoices through partial installments, split payments, or unified bank wire transfers covering multiple invoices:

```mermaid
sequenceDiagram
    autonumber
    actor Customer as B2B Customer
    participant API as Billing Service
    participant DB as PostgreSQL (invoices & invoice_payments)
    participant Ledger as Accounting Ledger

    Customer->>API: Submits Partial Payment ($4,000 against $10,000 Invoice)
    API->>DB: INSERT INTO invoice_payments (amount: $4000, method: 'bank_transfer')
    API->>DB: UPDATE invoices SET paid_amount = 4000, balance_due = 6000, status = 'partially_paid'
    API->>Ledger: Post Balanced Journal Entry (Debit Bank 1020, Credit AR 1030)
    API-->>Customer: Returns Updated Invoice Statement (Balance Due: $6,000)

    Customer->>API: Submits Final Payment ($6,000)
    API->>DB: INSERT INTO invoice_payments (amount: $6000, method: 'cheque')
    API->>DB: UPDATE invoices SET paid_amount = 10000, balance_due = 0, status = 'paid'
    API->>Ledger: Post Balanced Journal Entry (Debit Bank 1020, Credit AR 1030)
    API-->>Customer: Returns Fully Paid Tax Invoice Receipt
```

#### Payment Allocation Rules:
1. **Invoice Balance Invariant:**
   $$\text{balance\_due} = \text{total\_amount} - \text{paid\_amount} - \text{allocated\_credit\_notes}$$
2. **Multi-Invoice Single Wire Settlement:** A customer wires \$25,000 covering three past invoices. The finance clerk selects the invoices; the payment engine automatically applies funds based on FIFO aging (oldest invoice first) or custom manual allocation.
3. **Overpayment Protection:** Payments exceeding `balance_due` are flagged. Excess funds can either be refunded or allocated as unapplied customer credit on the client's Statement of Account.

---

### 2.5 Credit Notes (Sales Returns & Price Adjustments)
- **Trigger Events:**
  - Goods returned by customer due to transit damage, defect, or wrong specification.
  - Price discrepancy resolution (billing rate adjustment after invoice issuance).
  - Goodwill discount or promotional rebate applied retroactively.
- **Credit Note Settlement Options:**
  1. **Allocate to Invoice:** Directly reduces the `balance_due` of the originating invoice or other unpaid open invoices.
  2. **Customer Store Credit:** Retained on customer account as credit towards future orders.
  3. **Direct Bank / Cash Refund:** Disburses cash or bank wire back to the customer.
- **Inventory Restocking:** If items are physically returned, the clerk designates whether items are returned to sellable stock (`restock`) or quarantined as damaged (`quarantine_damaged`).

---

## 3. Procurement & Vendor Payables Workflow

### 3.1 Vendor Purchase Orders (PO)
- Issued to suppliers specifying required variants, packaging purchase UOMs (e.g. Pallets), negotiated unit cost, promised delivery dates, and vendor payment terms.
- Statuses: `draft` $\rightarrow$ `approved` $\rightarrow$ `partially_received` $\rightarrow$ `received` $\rightarrow$ `cancelled`.

### 3.2 Goods Received Notes (GRN) & Physical Stock Intake
- Generated by warehouse staff upon unloading delivery shipments.
- Captures physical count, batch/lot numbers, and product expiry dates.
- Increments Base UOM stock on hand (`stock_levels.quantity_on_hand`) and logs an immutable `stock_ledger_entries` audit record.

### 3.3 Landed Cost Allocation Engine
For imported or freight-shipped inventory, purchase price alone does not reflect true product asset value. Invostar allocates additional landed costs (ocean freight, customs duty, port clearance, transit insurance) across line items:

$$\text{Unit Cost Final} = \text{Base Unit Cost} + \left( \frac{\text{Line Total}}{\sum \text{Order Total}} \times \text{Landed Costs} \right)$$

This updated unit valuation establishes the accurate baseline for inventory valuation (Weighted Average Cost / FIFO).

---

### 3.4 Vendor Bills (Accounts Payable) & 3-Way Matching
- Generated upon receiving the vendor's commercial invoice.
- **3-Way Matching Verification:**
  $$\text{Purchase Order (Terms)} \longleftrightarrow \text{GRN (Received Quantities)} \longleftrightarrow \text{Vendor Bill (Billed Amounts)}$$
- If billed quantity exceeds GRN received quantity, or if billed price exceeds PO price by $>1\%$, the bill is flagged for supervisor approval before payment can be scheduled.

---

### 3.5 Debit Notes (Purchase Returns & Vendor Disputes)
- **Trigger Events:**
  - Damaged or rejected goods returned to supplier after GRN inspection.
  - Supplier overcharged relative to negotiated PO contract.
  - Vendor agreed volume rebate / co-op marketing deduction.
- **Accounting Impact:** Directly reduces Accounts Payable liability to the vendor (`vendor_bills.paid_amount` or unallocated vendor debit balance).

---

### 3.6 Full & Partial Vendor Bill Payments
- Finance managers schedule vendor disbursements based on Accounts Payable (AP) Aging reports ($0-30$, $31-60$, $90+$ days).
- Supports partial disbursements (e.g. paying 50% upon shipment and 50% upon inspection).
- Records payment instrument details: Bank wire reference / UTR, physical cheque number, or corporate credit card.

---

## 4. Double-Entry Accounting Ledger Postings

All B2B and procurement transactions generate balanced, immutable journal entries.

> **Status (2026-11-30):** **Tax Invoice Issued** (also when created by converting a quotation), **Customer Payment** and **Credit Note** are posted today, atomically with the document (`accounting.PostSaleTx` / `PostSettlementTx` / `PostSaleReturnTx`; a missing account or unbalanced entry rolls the document back with 500 `JOURNAL_POST_FAILED`). Credit notes do not yet reverse inventory/COGS. The remaining rows are the target design and are **not posted yet** (Task 9.6); they also still use account numbers that are not in the standard chart (`1030`, `1040`, `2015`, `1045`, `2020`). Account numbers come from `accounting.StandardChart` (see `docs/06_DATABASE.md`).

| Business Event | Debited Account | Credited Account |
| :--- | :--- | :--- |
| **Tax Invoice Issued** *(implemented)* | `1200 Accounts Receivable` | `4020 B2B Sales Revenue`<br>`2110 Sales Tax Payable` |
| **Partial / Full Customer Payment** *(implemented)* | `1010 Cash` (cash) or `1020 Bank` (bank transfer / cheque) | `1200 Accounts Receivable` |
| **Credit Note Issued** *(implemented: revenue/tax/AR part)* | `4020 B2B Sales Revenue` (total - tax)<br>`2110 Sales Tax Payable` (tax) | `1200 Accounts Receivable` (total) |
| **Credit Note Restock** *(target, not posted)* | `1300 Inventory` | `5010 Cost of Goods Sold (COGS)` |
| **GRN Verified (Inventory Intake)** | `1040 Inventory Asset` | `2015 Unbilled GRN Clearing Account` |
| **Vendor Bill Finalized** | `2015 Unbilled GRN Clearing Account`<br>`1045 Landed Cost Clearing` | `2010 Accounts Payable` |
| **Vendor Bill Payment Disbursed** | `2010 Accounts Payable` | `1020 Bank Clearing` |
| **Debit Note Issued to Vendor** | `2010 Accounts Payable` | `1040 Inventory Asset` (or Expense) |

---

## 5. B2B Document Numbering & Branded PDF Output

Numbers (`INV-`, `PAY-`, `CRN-`, `QT-`, `JRN-`) take their counter segment from `document_counters` (one row per organization and document type, incremented with an atomic upsert inside the document's own transaction), so concurrent creation cannot hand out the same number; see `accounting.NextDocumentSequenceTx`.

All B2B documents generate professional, client-ready PDFs matching the Invostar design system:
- **Branded Header:** Company logo, legal registered trade name, tax ID (VAT / GSTIN), contact address in `#766a7a` header band.
- **Client Metadata:** Customer legal trade name, billing & shipping addresses, customer tax ID.
- **Structured Financial Summary:** Subtotal, line discounts, itemized tax breakdown (CGST/SGST/VAT), grand total, payments received, and **Balance Due** highlighted in bold slate black (`#0f172a`).
- **Payment Wire Details:** Bank name, Account Name, IBAN / SWIFT code, and instant payment QR code.
- **Delivery Challan:** Includes driver name, vehicle registration number, and recipient acknowledgement signature box.

---

## 6. Multi-Currency, Forex (FX) & Exchange Rate Engine

For cross-border commercial transactions and import/export operations, Invostar supports full multi-currency quoting, billing, and settlements:

```mermaid
graph LR
    Quote["Foreign Quotation (EUR)"] --> Invoice["Tax Invoice Issued (€10,000 @ 1.05 = $10,500)"]
    Invoice --> AR["Accounts Receivable Posted ($10,500 Base)"]
    Payment["Customer Payment Received (€10,000 @ 1.08 = $10,800)"]
    Payment --> Bank["Bank Cleared ($10,800 Base)"]
    Payment --> FXGain["Realized FX Gain ($300) Posted to Ledger"]
    AR --> Payment
```

### 6.1 Dual Currency Architecture
Every commercial document records amounts in two simultaneous currencies:
1. **Transaction Currency (`currency_code`):** The contractual currency agreed with the counterparty (e.g. `EUR`, `GBP`, `JPY`).
2. **Organization Base Currency:** The home reporting currency of the legal entity (e.g. `USD`, `INR`, `AED`).
3. **Spot Exchange Rate (`exchange_rate NUMERIC(15, 6)`):** Captures the exact exchange rate at document creation time. Line items store both `unit_price` and `base_unit_price`.

### 6.2 Realized FX Gain/Loss on Settlement
Currency fluctuations between invoice issuance date and customer payment date are automatically reconciled by the accounting engine:

$$\Delta \text{FX} = \text{Payment Received in Base Currency} - \text{Invoice Value in Base Currency}$$

| Settlement Outcome | Ledger Impact | Journal Entry |
| :--- | :--- | :--- |
| **Favorable (FX Gain)**<br>Currency strengthened | Increases overall company profit | **Debit:** Bank Clearing (`1020`)<br>**Credit:** Accounts Receivable (`1030`)<br>**Credit:** `4080 Realized Foreign Exchange Gain` |
| **Unfavorable (FX Loss)**<br>Currency weakened | Operational foreign exchange expense | **Debit:** Bank Clearing (`1020`)<br>**Debit:** `6040 Realized Foreign Exchange Loss`<br>**Credit:** Accounts Receivable (`1030`) |

### 6.3 Month-End Unrealized FX Revaluation
At the close of each accounting period, open foreign AR and AP balances are revalued against the ending spot rate (Mark-to-Market). The engine posts automated adjusting entries to `2080 - Unrealized Foreign Exchange Liability` or `1080 - Unrealized Foreign Exchange Asset`, reversing them automatically at the start of the next fiscal period.

