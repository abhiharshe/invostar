# 📅 Invostar — Financial Year & Accounting Period Management

This document details the configuration, period locking, automated year-end closing, and transaction sequencing for **Financial Years (Fiscal Years)** in Invostar.

---

## 1. Principles & Objectives

In commercial ERP and double-entry accounting systems, financial activity must be segregated into discrete, auditable timeframes:
1. **Multi-Jurisdiction Fiscal Calendars:** Support for various regional fiscal year cycles:
   - **Calendar Year (Jan 1 – Dec 31):** United States, UAE, European Union.
   - **April Cycle (Apr 1 – Mar 31):** India, United Kingdom, Canada, Japan.
   - **July Cycle (Jul 1 – Jun 30):** Australia, Egypt, Pakistan.
   - **Custom 4-4-5 Retail Calendars:** 52/53-week retail accounting cycles.
2. **Period Locking (Soft & Hard Closes):** Prevent retroactive posting, back-dating, or tampering with reconciled past months.
3. **Automated Year-End Closing (Closing the Books):** Automated zeroing out of all nominal accounts (Revenues and Expenses) and transferring Net Income / Net Loss to **Retained Earnings** on the Balance Sheet.
4. **Fiscal-Year-Aware Document Sequencing:** Automatic reset or tracking of document numbers per fiscal year (e.g. `INV/2026-27/0001`, `POS-STORE1-26-0001`).

---

## 2. Fiscal Year & Period Lifecycle

```mermaid
stateDiagram-v2
    [*] --> Upcoming : Created in Advance
    Upcoming --> Open : Start Date Reached / Activated
    
    state Open {
        [*] --> Month_Open
        Month_Open --> Month_Locked : Soft Close (End-of-Month Review)
        Month_Locked --> Month_Open : Auditor Re-Open
        Month_Locked --> Month_Closed : Reconciliation Finalized
    }
    
    Open --> PreClosingReview : End Date Reached
    PreClosingReview --> Closed : Execute Year-End Closing Entry
    Closed --> Reopened : Exceptional Auditor Override (Audit Logged)
    Reopened --> Closed : Re-Close
```

### Period Status Definitions:
- **`Upcoming`:** Defined for future budgeting; no transactions can be posted.
- **`Open`:** Standard operational state. POS checkout, B2B invoices, and expenses can post freely.
- **`Locked (Soft Close)`:** Used at the end of each calendar month. Cashiers and operational staff cannot create transactions dated in this period. Only authorized accountants can post adjusting entries.
- **`Closed (Hard Close)`:** Year-end closing entry has posted. All revenue/expense balances transferred to Retained Earnings. Absolutely no postings or modifications allowed.

---

## 3. Automated Year-End Closing Process (Closing the Books)

At the end of a financial year, organizations must "close their books" to start the new year with fresh revenue and expense figures:

**Enforced today:** the year's end date must have passed (in UTC and in the organization's time zone), every earlier year must already be closed, and the closing entry cannot be reversed or created by hand. The pre-flight checks in the diagram below are not implemented.

```mermaid
graph TD
    subgraph PreClosing ["1. Pre-Flight Validation Checks"]
        C1["Verify Ledger Debits == Credits"]
        C2["Ensure Zero Unposted Draft Invoices"]
        C3["Reconcile Physical Inventory Audits"]
        C4["Reconcile Bank & Cash Drawer Accounts"]
    end

    subgraph ClosingEngine ["2. Automated Closing Entry Generator"]
        CalcNet["Compute Net Income = Total Revenue - Total Expenses"]
        ZeroRevenue["Debit All Revenue Accounts (4000s) to 0.00"]
        ZeroExpenses["Credit All COGS (5000s) & Expense Accounts (6000s) to 0.00"]
        PostRetained["Post Net Balance to 3020 Retained Earnings (Equity)"]
    end

    subgraph PostClosing ["3. Fiscal Lock & Roll-Forward"]
        LockYear["Mark Fiscal Year as CLOSED (Immutable)"]
        RollBS["Roll Forward Balance Sheet Accounts (Assets, Liabilities, Equity)"]
        ActivateNew["Set New Fiscal Year to OPEN"]
    end

    PreClosing --> ClosingEngine
    ClosingEngine --> PostClosing
```

### The Year-End Closing Journal Entry Example:
Assume for Fiscal Year 2026, the company generated:
- Total Sales Revenue: \$500,000.00 (Credit Balance)
- Cost of Goods Sold: \$280,000.00 (Debit Balance)
- Operating Expenses (Rent, Salaries, Utilities): \$120,000.00 (Debit Balance)
- **Net Profit:** $\$500,000 - \$280,000 - \$120,000 = \$100,000.00$

The system automatically generates an immutable Year-End Closing Journal Entry:

| Account Code | Account Name | Debit | Credit | Notes |
| :--- | :--- | :--- | :--- | :--- |
| `4010` | Retail POS Sales | \$350,000.00 | - | Zeroes out revenue account |
| `4020` | Wholesale B2B Sales | \$150,000.00 | - | Zeroes out revenue account |
| `5010` | Cost of Goods Sold | - | \$280,000.00 | Zeroes out COGS account |
| `6010` | Rent & Utilities Expense | - | \$70,000.00 | Zeroes out expense account |
| `6020` | Staff Salaries Expense | - | \$50,000.00 | Zeroes out expense account |
| `3020` | **Retained Earnings (Equity)** | - | **\$100,000.00** | Transferred to Permanent Equity |
| **Total** | | **\$500,000.00** | **\$500,000.00** | **Balanced Entry ($\sum D \equiv \sum C$)** |

**Outcome:** On Day 1 of the new Fiscal Year, all revenue and expense accounts begin at **\$0.00**, while the Balance Sheet reflects accumulated historical profits in Retained Earnings.

---

## 4. Document Sequencing per Financial Year

Invoice, Order, and Voucher numbering can reset or track sequentially per financial year:

- **Format String:** `{PREFIX}/{BRANCH_CODE}/{FY_CODE}/{SEQUENCE:05d}`
- **Examples:**
  - B2B Tax Invoice: `INV/BR01/26-27/00001`
  - POS Receipt: `POS/REG01/26-27/00042`
  - Credit Note: `CN/26-27/00005`
  - Journal Voucher: `JV/26-27/00102`
- When a new financial year activates, the sequence number automatically restarts from `1` (or custom starting integer), preserving legal sequential numbering per fiscal period.

---

## 5. Database Schema Blueprint

```sql
-- Fiscal Year Definitions
CREATE TABLE fiscal_years (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    name VARCHAR(100) NOT NULL,                  -- e.g. 'FY 2026-2027', 'Calendar Year 2026'
    code VARCHAR(20) NOT NULL,                   -- e.g. 'FY26-27', 'CY2026'
    start_date DATE NOT NULL,
    end_date DATE NOT NULL,
    status VARCHAR(50) NOT NULL DEFAULT 'upcoming', -- 'upcoming', 'open', 'closed'
    is_current BOOLEAN NOT NULL DEFAULT FALSE,
    closed_at TIMESTAMPTZ,
    closed_by_user_id UUID REFERENCES users(id),
    closing_journal_entry_id UUID REFERENCES journal_entries(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(organization_id, code),
    CONSTRAINT chk_fy_dates CHECK (end_date > start_date)
);

-- Monthly / Quarterly Accounting Periods within a Fiscal Year
CREATE TABLE fiscal_periods (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    fiscal_year_id UUID NOT NULL REFERENCES fiscal_years(id) ON DELETE CASCADE,
    period_number SMALLINT NOT NULL,             -- 1 to 12 (or 13)
    name VARCHAR(50) NOT NULL,                   -- e.g. 'April 2026', 'Q1-2026'
    start_date DATE NOT NULL,
    end_date DATE NOT NULL,
    status VARCHAR(50) NOT NULL DEFAULT 'open',  -- 'open', 'locked', 'closed'
    locked_at TIMESTAMPTZ,
    locked_by_user_id UUID REFERENCES users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(fiscal_year_id, period_number)
);

-- Audit log for emergency period reopening
CREATE TABLE fiscal_year_reopen_logs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    fiscal_year_id UUID NOT NULL REFERENCES fiscal_years(id) ON DELETE CASCADE,
    reopened_by_user_id UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    reason TEXT NOT NULL,
    ip_address VARCHAR(50),
    reopened_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
```

---

## 6. Enforcement & Security Controls

1. **Transaction Date Validation Middleware:**
   - Every transaction payload (POS checkout, Invoice, Purchase, Stock Adjustment, Manual Journal) is validated against `fiscal_periods`:
   ```go
   // Go backend validation
   period, err := fiscalRepo.GetPeriodForDate(ctx, txDate)
   if err != nil {
       return fmt.Errorf("no active fiscal period for date %s: %w", txDate, err)
   }
   if period.Status == "locked" && !userHasPermission(ctx, "accounting:period:post_locked") {
       return ErrPeriodLocked
   }
   if period.Status == "closed" {
       return ErrFiscalYearClosed
   }
   ```
2. **Reopening Permissions:**
   - Closing a year requires: `accounting:fiscal_year:close`.
   - Reopening an already closed year is restricted to Organization Owners/Auditors with: `accounting:fiscal_year:reopen` and requires a mandatory written justification.

---

## 7. Fixed Asset Management & Automated Depreciation Routine

Retail and commercial enterprises maintain substantial investments in physical operating assets (POS hardware terminals, barcode scanners, warehouse forklift equipment, delivery vans, store displays, cold storage refrigeration). Invostar provides a built-in **Fixed Asset Sub-Ledger** that automates asset tracking and periodic depreciation.

```mermaid
graph TD
    AssetPurchase["Asset Purchase / Capitalization ($12,000 POS Terminals)"] --> Capitalize["Debit: 1510 Store Equipment Asset / Credit: 2010 AP"]
    Capitalize --> MonthlyCron["Automated Monthly Depreciation Batch Job (Last Day of Month)"]
    MonthlyCron --> DeprecEntry["Debit: 6050 Depreciation Expense ($200)<br>Credit: 1590 Accumulated Depreciation ($200)"]
    DeprecEntry --> Disclose["Balance Sheet Shows Net Book Value = Cost - Accum. Depreciation"]
    Disclose --> Disposal["Asset Disposal / Scrap / Resale"]
    Disposal --> GainLoss["Post Gain (4070) or Loss (6060) on Asset Disposal"]
```

### 7.1 Depreciation Methods Supported
1. **Straight-Line Method (SLM - Default):**
   $$\text{Monthly Depreciation} = \frac{\text{Purchase Cost} - \text{Estimated Salvage Value}}{\text{Useful Life in Months}}$$
2. **Written-Down Value (WDV / Declining Balance):**
   $$\text{Monthly Depreciation} = \text{Current Net Book Value} \times \frac{\text{Annual Depreciation Rate}}{12}$$

### 7.2 Automated Monthly Depreciation Routine
- **Execution Schedule:** An automated background worker triggers on the final calendar day of each month at 23:59:00 UTC.
- **Processing Rule:** Scans all active assets where `status = 'active'` and `current_book_value > salvage_value`.
- **Automated Journal Posting:**
  ```text
  Debit:  6050 Depreciation Expense         $200.00  (Operating Expense)
  Credit: 1590 Accumulated Depreciation              $200.00  (Contra-Asset)
  ```
- **Period Guard:** If the corresponding fiscal period is in a `locked` or `closed` status, the depreciation batch alerts the Finance Manager to run the catch-up depreciation in the current open period.

### 7.3 Asset Disposal & Retirement Accounting
When an asset is retired, sold second-hand, or written off due to irreparable damage:
- **Net Book Value (NBV):** $\text{NBV} = \text{Original Acquisition Cost} - \sum \text{Accumulated Depreciation}$.
- **Disposal Journal Entry:**
  ```text
  -- Example: Asset bought for $10,000 with $7,000 accumulated depreciation sold for $3,500 cash:
  Debit:  1020 Bank / Cash Received         $3,500.00  (Cash Proceeds)
  Debit:  1590 Accumulated Depreciation     $7,000.00  (Clears contra-asset balance)
  Credit: 1510 Store Equipment Asset                  $10,000.00 (Clears original asset cost)
  Credit: 4070 Gain on Asset Disposal                   $500.00  (Net Gain to P&L)
  ```
  *(If sold for less than NBV, the shortfall is debited to `6060 Loss on Asset Disposal`).*

