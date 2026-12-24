---
name: invostar-b2b-procurement
description: >-
  Workflows, mathematical formulas, and double-entry ledger rules for B2B commercial invoicing,
  vendor procurement, 3-way matching, landed cost allocation, partial payments, credit/debit notes,
  and multi-currency forex settlements in Invostar.
---

# Invostar B2B Invoicing, Procurement & Landed Cost Skill

Use this skill when implementing services, calculations, API handlers, or database operations related to B2B sales cycles, purchase orders, goods intake, vendor bills, and currency exchange.

---

## 1. Commercial Sales Lifecycle & State Transitions

1. **Quotation / Formal Estimate:**
   - Status: `draft` $\rightarrow$ `sent` $\rightarrow$ `accepted` / `rejected` $\rightarrow$ `converted`.
   - Line items record packaging UOM and conversion factors.
   - Non-binding: Does not affect accounts receivable or inventory balances.
2. **Proforma Invoice (Advance Payment Demand):**
   - Issued to request advance deposits before production or dispatch.
   - Payments recorded as unearned customer deposits until final tax invoice generation.
3. **Commercial Tax Invoice:**
   - Establishes customer Accounts Receivable balance and statutory tax liability.
   - Posts a balanced entry in the same transaction as the invoice insert:
     - **Debit:** Accounts Receivable (Total)
     - **Credit:** B2B Sales Revenue (Subtotal minus Discounts)
     - **Credit:** Sales-tax payable (Tax Amount; skip the line if zero)
   - Accounts come from the single standard chart (`accounting.Acct*` constants: AR 1200, B2B revenue 4020, sales-tax payable 2110). See `invostar-accounting-ledger` §2; never hardcode a literal number.
4. **Delivery Challans:**
   - Physical dispatch note with driver and vehicle metadata.
   - Decrements warehouse inventory if not already deducted upon invoice issuance.

---

## 2. Procurement & 3-Way Matching Algorithm

To prevent vendor overbilling and unauthorized purchase intake, vendor bills must be validated using **3-Way Matching**:

$$\text{3-Way Match} = \text{Purchase Order (PO)} \cap \text{Goods Received Note (GRN)} \cap \text{Vendor Bill}$$

### Matching Invariants:
1. **Quantity Verification:** Billed Quantity $\le$ Physically Received GRN Quantity. (Billing unreceived goods requires supervisor override).
2. **Price Tolerance:** Unit Price on Vendor Bill must match agreed PO Contract Rate within configured tolerance (e.g., $\le 0.5\%$).
3. **Tax Rate Verification:** Tax category on bill must match configured system tax rules.
4. **Discrepancy Flags:** Discrepancies generate a hold status (`held_for_review`), requiring purchasing manager approval before payment scheduling.

---

## 3. Landed Cost Allocation Formulas

Freight, customs duties, port handling, and shipping insurance inflate the true cost basis of inventory.

### Allocation Methods:
1. **By Value (Default):**
   $$\text{Landed Cost Share}_i = \text{Total Surcharges} \times \frac{\text{Line Subtotal}_i}{\sum \text{All Lines Subtotal}}$$
2. **By Physical Weight:**
   $$\text{Landed Cost Share}_i = \text{Total Surcharges} \times \frac{\text{Line Weight}_i}{\sum \text{All Lines Weight}}$$

$$\text{Effective Unit Cost} = \text{Base Purchase Price} + \frac{\text{Allocated Landed Cost}_i}{\text{Received Quantity}_i}$$

---

## 4. Partial & Installment Payments Allocation

- Customers and organizations frequently settle invoices across multiple partial installments.
- Open balance formula:
  $$\text{Balance Due} = \text{Grand Total} - \sum \text{Completed Payments} - \sum \text{Applied Credit Notes}$$
- When a payment is recorded:
  - If $\text{Amount} < \text{Balance Due}$: Invoice status remains `partially_paid`.
  - If $\text{Amount} \ge \text{Balance Due}$: Invoice status transitions to `paid`.
  - Overpayments are recorded as unallocated customer credit balance for future invoices.

---

## 5. Credit & Debit Notes

1. **Credit Note (Sales Return / Pricing Adjustment):**
   - Linked to original Tax Invoice.
   - Reverses sales revenue and output tax liability.
   - If goods are restocked: restores the inventory asset and reverses COGS (accounts per `invostar-accounting-ledger` §2).
   - Customer can allocate credit to future open invoices or request a cash/bank refund.
2. **Debit Note (Purchase Return / Vendor Deduction):**
   - Linked to original Vendor Bill.
   - Reduces Accounts Payable liability to the vendor.
   - Decrements inventory asset balance or writes off expense.

---

## 6. Multi-Currency & Realized FX Gain/Loss

1. **Dual Currency Storage:**
   - Every invoice and bill records `currency_code`, `exchange_rate`, line amounts in transaction currency, and base currency equivalents (`base_total_amount = total_amount * exchange_rate`).
2. **Settlement Currency Fluctuations:**
   $$\Delta \text{FX} = \text{Payment in Base Currency} - \text{Invoice Value in Base Currency}$$
   - If $\Delta \text{FX} > 0$ on Customer AR: Credit a Realized FX Gain account.
   - If $\Delta \text{FX} < 0$ on Customer AR: Debit a Realized FX Loss account.
   - FX gain/loss accounts exist in the chart (`AcctFXGain` 4080, `AcctFXLoss` 6040), but nothing posts to them yet. Multi-currency (`currency_code`/`exchange_rate`) is still a backlog item (TASKS 6.8): ask before building on it.

---

## 7. Money rules specific to this module

- Quantities and unit prices `NUMERIC(15,4)`, totals `NUMERIC(15,2)`; all `decimal.Decimal` with explicit Half-Up rounding.
- Invoice/GRN/payment status changes and balance updates use `SELECT … FOR UPDATE` on the parent row inside the transaction (existing handlers do this; keep it).
- Never hard-delete financial documents; void/cancel with a reversing journal (cancel endpoint is still TASKS 6.7).

