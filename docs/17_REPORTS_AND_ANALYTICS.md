# 📊 Invostar — Reports, Business Intelligence & Analytics Engine

This document specifies the reporting architecture, visual dashboard presentation, interactive data exploration, export formats, asynchronous batch report generation, and the comprehensive catalogue of financial, inventory, POS, tax, and audit reports for **Invostar**.

---

## 1. Reporting Engine Architecture

Invostar's analytics engine is designed to handle both immediate low-latency operational reporting (e.g., Cashier Z-Reports, real-time inventory checks) and resource-intensive analytical processing (e.g., historical sales trends, multi-year P&L, aged receivables, batch expiry analysis).

```mermaid
graph TD
    subgraph PresentationLayer ["1. Presentation Layer (Nuxt 3 & Tailwind)"]
        KPI["Real-Time KPI Cards (Sparklines & Badges)"]
        Charts["Interactive Data Visuals (ApexCharts / Chart.js)"]
        Grid["Tabular Data Grid (Sorting, Pagination, Column Toggles)"]
        FilterBar["Multi-Dimension Filter Bar (Date, Branch, Category, User)"]
    end

    subgraph ServiceLayer ["2. Microservices Ingress & Gateway"]
        SyncAPI["Synchronous Report Endpoint (< 2,000 records)"]
        AsyncAPI["Asynchronous Job Dispatcher (> 2,000 records / Heavy)"]
    end

    subgraph ProcessingPipeline ["3. Processing & Export Pipeline"]
        Postgres[(PostgreSQL 16+ Read Replicas & CTEs)]
        RedisCache[(Redis Query & Summary Cache)]
        AsyncWorker["Background Worker (Go Service)"]
        ExportEngine["Export Engine (PDF, XLSX, CSV, ESC/POS)"]
    end

    subgraph OutputChannels ["4. Output Delivery"]
        BrowserUI["In-Browser Interactive View"]
        PDFExport["Executive Branded PDF (#766a7a)"]
        ExcelExport["Multi-Sheet Excel (.xlsx) with Formulas"]
        CSVStream["Streaming Plain CSV"]
        ThermalSlip["ESC/POS Thermal Slip (X/Z Reports)"]
        WSNotify["WebSocket Job Notification (Download Link)"]
    end

    FilterBar --> SyncAPI
    FilterBar --> AsyncAPI
    SyncAPI --> Postgres
    SyncAPI --> RedisCache
    SyncAPI --> BrowserUI

    AsyncAPI --> AsyncWorker
    AsyncWorker --> Postgres
    AsyncWorker --> ExportEngine
    ExportEngine --> PDFExport
    ExportEngine --> ExcelExport
    ExportEngine --> CSVStream
    ExportEngine --> ThermalSlip
    AsyncWorker --> WSNotify
```

---

## 2. Report Presentation & User Experience

### 2.1 Visual Dashboard & Metric Cards
The analytics frontend is built in Nuxt 3 with Tailwind CSS using the Invostar design system tokens:
- **Primary Brand Styling:** Headers, active indicators, and chart primary series utilize `#766a7a` (Slate Mauve), `#5f5462` (Hover), and `#f3f0f5` (Surface tint).
- **KPI Metric Cards:** High-impact metric widgets displaying:
  - Metric headline (e.g., **Net Sales**, **Gross Margin %**, **Uncollected AR**, **Cash Shortage/Overage**).
  - Period comparison delta with color-coded trend indicators (`#10b981` positive, `#ef4444` negative).
  - Micro-sparkline displaying daily trend trajectory over the selected period.
- **Interactive Visualizations:**
  - Responsive SVG/Canvas rendering via ApexCharts.
  - Crosshair tooltips displaying exact monetary values (`shopspring/decimal` formatted).
  - Click-through drill-down capability (e.g., clicking on a daily bar chart navigates to the itemized POS ticket register for that day).

### 2.2 Global Filter & Segmentation Matrix
Every report provides a standardized contextual filter drawer:
1. **Date Range Presets:** `Today`, `Yesterday`, `This Week (Mon-Sun)`, `Last Week`, `This Month (MTD)`, `Last Month`, `Quarter-to-Date (QTD)`, `Financial Year (YTD)`, and `Custom Date Range`.
2. **Branch & Warehouse Selector:** Multi-select dropdown restricted by user RBAC branch assignment (Admins see all branches; cashier/store manager restricted to assigned branches).
3. **Cashier / User Selector:** Filter transactions by cashier or sales representative.
4. **Customer / Vendor Selector:** Filter accounts receivable, invoices, purchase orders, or bills by counterparty.
5. **Product Taxonomy:** Filter by Department, Category, Brand, Supplier, or individual SKU/Barcode.
6. **Payment Tender Type:** Filter by Cash, Card, UPI/QR, Store Credit, Bank Transfer, or Split Tender.

### 2.3 Export Engine & Formats
1. **Executive Branded PDF:**
   - Designed for board, executive, and tax authority consumption.
   - Clean slate styling with `#766a7a` table header rows, alternating zebra stripes (`#f8f9fa`), company registration details, VAT/GST numbers, currency symbols, and dynamic page numbering (`Page X of Y`).
2. **Multi-Sheet Excel Workbook (`.xlsx`):**
   - Built using Go streaming Excel generators (`excelize`).
   - Formatted numeric columns with native Excel currency and percentage formatting.
   - Summary sheets include native Excel sum formulas (`=SUM(E2:E104)`) rather than static text.
   - Header rows frozen with auto-filtering enabled.
3. **High-Volume CSV Streaming:**
   - Ideal for large data dumps ($>50,000$ rows) into data lakes or external BI tools (PowerBI, Tableau).
   - Zero-memory streaming using HTTP chunked transfer encoding directly from PostgreSQL cursor rows.
4. **ESC/POS Thermal Slip (80mm / 58mm):**
   - Specialized format for Cashier X-Reports (mid-shift check) and Z-Reports (shift end settlement).
   - Formatted in monospaced ASCII text for direct dispatch to counter receipt printers.

### 2.4 Asynchronous Background Worker for Heavy Reports
- Reports exceeding 2,000 rows or requiring complex multi-table joins across full financial years are automatically offloaded to asynchronous background jobs.
- The UI displays a non-blocking toast: *"Report generation started in background. You will be notified when ready."*
- Redis Streams queue the task to worker processes.
- The user can continue working; upon completion, a WebSocket push notification alerts the user with a download link.
- Export artifacts are saved to temporary storage with a 24-hour expiration TTL.

---

## 3. Comprehensive Report Catalogue

The Invostar reporting suite is categorized into 7 core operational and financial domains:

```mermaid
mindmap
  root((Invostar Reports Suite))
    Sales & POS
      Daily Sales Summary
      Cashier X and Z Reports
      Payment Tender Breakdown
      POS Sales Returns & Refunds
      Hourly Traffic Heatmap
      Item Margin & Profitability
    B2B Accounts Receivable
      Aged Receivables 30/60/90+
      Customer Statement of Account
      Quote to Invoice Funnel
      Credit Note Register
    Procurement & Accounts Payable
      Vendor Bill Aging
      Vendor Statement of Account
      3-Way Match Discrepancies
      Landed Cost Impact Report
      Debit Note Register
    Inventory & Warehouse
      Stock Valuation WAC & FIFO
      Stock Ledger & Bin Card
      Low Stock & Reorder Alerts
      Batch & Expiry Aging
      Inter-Branch Transit Variances
      Shrinkage & Wastage Audit
      ABC Inventory Analysis
    Tax & Compliance
      Output vs Input Net Tax
      Jurisdiction Tax Breakdown
      HSN / SAC Invoice Register
    Financial & Double-Entry
      Trial Balance
      Profit & Loss Statement
      Balance Sheet
      General Ledger Detail
      Cash Flow Statement
      Drawer & Bank Reconciliation
    Audit & Security
      Manager Override Log
      Cash Drawer No-Sale Pop Log
      Login Lockout & Brute Force
      Active User Sessions & IPs
```

---

## 4. Sales & POS Reports

### 4.1 Daily Sales Summary Report
- **Purpose:** Consolidated daily revenue overview for business owners and store managers.
- **Key Metrics:** Gross Sales, Discounts Given, Net Sales, Tax Collected, Cost of Goods Sold (COGS), Gross Profit, Margin %, Total Transactions, Average Basket Value (ATV), Items Per Basket (UPT).
- **Grouping:** By Day, Week, Month, or Store Branch.

### 4.2 Cashier Shift X & Z Reports
- **Purpose:** Operational audit of cash register shifts.
  - **X-Report:** Mid-shift interim read (non-resetting).
  - **Z-Report:** End-of-shift final settlement slip (closes register shift and generates closing journal entry).
- **Content:**
  - Shift Start Time, Cashier Name, Register ID, Opening Float.
  - Expected Cash = Opening Float + Cash Sales + Cash In - Cash Out - Cash Refunds.
  - Actual Counted Cash (entered by cashier during blind drop).
  - Cash Overage / Shortage variance.
  - Non-cash tender totals (Credit Card, Debit Card, UPI/QR, Store Credit, Gift Card).
  - Voids, price overrides, and cancelled carts audit summary.

### 4.3 Payment Tender Breakdown Report
- **Purpose:** Reconciliation of payment channels against merchant bank settlements.
- **Columns:** Tender Method, Transaction Count, Gross Collected, Refunded Amount, Net Collected, Processing Fees / MDR % (if configured), Net Bank Deposit.

### 4.4 POS Returns, Exchanges & Refunds Report
- **Purpose:** Monitor product return rates, reasons, and tender refund drains.
- **Columns:** Return Slip #, Original Receipt #, Customer Name / Guest, Return Timestamp, Items Returned, Restocked Qty, Quarantined Qty, Refund Method (Cash, Card Reversal, Store Credit), Authorizing Manager, Return Reason Code.

### 4.5 Hourly Store Traffic & Sales Heatmap
- **Purpose:** Staffing optimization and peak hour identification.
- **Visual:** 24x7 matrix heatmap showing sales volume and transaction count per hour of day across days of the week.

### 4.6 Product Profitability & Sales Margin Analysis
- **Purpose:** Identify high-margin bestsellers vs loss leaders.
- **Columns:** SKU, Barcode, Product Name, Category, Units Sold, Total Revenue, Total Cost (WAC), Gross Profit Amount, Margin % ($(\text{Revenue} - \text{COGS}) / \text{Revenue} \times 100$).

---

## 5. B2B Accounts Receivable (AR) Reports

### 5.1 Aged Receivables Report (Aging Summary & Detailed)
- **Purpose:** Monitor unpaid customer tax invoices and credit risk exposure.
- **Aging Buckets:** Current (0–30 Days), 31–60 Days, 61–90 Days, 91–120 Days, Over 120 Days.
- **Columns:** Customer Name, Credit Limit, Total Outstanding, Current, 30 Days, 60 Days, 90 Days, 120+ Days, Oldest Invoice Date, Payment Terms.
- **Drill-Down:** Clicking on customer row expands to list specific open tax invoices with invoice numbers, issue dates, due dates, and remaining balances.

### 5.2 Customer Statement of Account (Customer Ledger)
- **Purpose:** Comprehensive statement sent to B2B customers for monthly reconciliation.
- **Content:**
  - Opening Balance at start of date range.
  - Chronological transaction register: Date, Reference # (Invoice, Payment, Credit Note), Description, Debit (Invoice amount), Credit (Payment/Credit Note), Running Balance Due.
  - Closing Outstanding Balance.
  - Remittance Bank Account Details.

### 5.3 Quotation-to-Invoice Conversion Funnel
- **Purpose:** Sales pipeline performance tracking for sales representatives.
- **Funnel Stages:** Quotations Created $\rightarrow$ Quotations Approved $\rightarrow$ Proforma Invoices Raised $\rightarrow$ Commercial Tax Invoices Issued $\rightarrow$ Fully Paid.
- **Metrics:** Win Rate %, Average Days to Close, Pipeline Value by Salesperson.

### 5.4 Credit Note Register
- **Purpose:** Complete log of sales credits, return allowances, and price correction write-downs.
- **Columns:** Credit Note #, Date, Customer Name, Original Tax Invoice #, Reason Code, Taxable Amount, Tax Reversal, Total Credit Amount, Allocation Status (Allocated to Invoice vs Unapplied Balance).

---

## 6. Procurement & Accounts Payable (AP) Reports

### 6.1 Vendor Bill Aging Report
- **Purpose:** Cash outflow forecasting and payment scheduling to vendors.
- **Aging Buckets:** Not Yet Due, 1–30 Days Past Due, 31–60 Days, 61–90 Days, Over 90 Days.
- **Columns:** Vendor Name, Payment Terms, Total Outstanding Balance, Current, Past Due Buckets, Early Payment Discount Expiry Date.

### 6.2 Vendor Statement of Account
- **Purpose:** Reconciliation against supplier monthly statements.
- **Content:** Chronological ledger of Vendor Bills, Payments, Debit Notes, and net outstanding balance payable to the vendor.

### 6.3 3-Way Matching Discrepancy Report
- **Purpose:** Internal audit control comparing **Purchase Order (PO)** vs **Goods Received Note (GRN)** vs **Vendor Bill**.
- **Flags:**
  - *Quantity Variance:* Billed quantity exceeds physically received GRN quantity.
  - *Price Variance:* Unit price on Vendor Bill exceeds agreed unit price on PO.
  - *Tax Variance:* Tax rate on bill does not match configured system tax rate.

### 6.4 Landed Cost Allocation Impact Report
- **Purpose:** Analyze how freight, customs duty, and handling surcharges inflate unit inventory valuations.
- **Columns:** GRN #, Vendor, Line Item SKU, Base Purchase Price, Freight Allocated, Customs Duty Allocated, Handling Allocated, Final Effective Cost per Unit, Variance % over Base Price.

### 6.5 Debit Note Register
- **Purpose:** Track purchase returns and debit claims against vendor balances.
- **Columns:** Debit Note #, Date, Vendor Name, Reference Vendor Bill #, Return Qty, Tax Reversal, Total Claim Amount, Status (Applied to Bill vs Awaiting Vendor Refund).

---

## 7. Inventory & Warehouse Reports

### 7.1 Inventory Valuation Report (WAC & FIFO)
- **Purpose:** Official inventory asset balance for balance sheet and insurance audits.
- **Columns:** SKU, Barcode, Product Name, Category, Location / Warehouse, Current On-Hand Qty, Unit Cost (Weighted Average Cost / FIFO Layer), Total Inventory Value ($\text{Qty} \times \text{Unit Cost}$).
- **Aggregation:** Grouped and subtotalled by Branch/Warehouse and Product Category.

### 7.2 Stock Movement Ledger / Bin Card History
- **Purpose:** Forensic audit of every physical inventory movement for any SKU.
- **Columns:** Timestamp, Transaction Type (`POS Sale`, `POS Return`, `PO Receipt (GRN)`, `Transfer Out`, `Transfer In`, `Stock Adjustment`, `Wastage Write-Off`), Reference Document #, Quantity In, Quantity Out, Balance On-Hand, Unit Cost, Total Value, Operator / User.

### 7.3 Low Stock & Automated Reorder Trigger Report
- **Purpose:** Procurement alert report preventing stockouts.
- **Columns:** SKU, Product Name, Branch / Warehouse, Current On-Hand, In-Transit Stock, Reserved Stock, Available Stock, Reorder Point (Min Level), Optimal Reorder Qty (Max Level), Primary Supplier, Lead Time (Days), Suggested Order Qty.

### 7.4 Batch & Expiry Aging Analysis
- **Purpose:** Perishable goods, pharmaceuticals, and FMCG shelf-life monitoring.
- **Buckets:** Expired, Expiring in $\le 30$ Days, 31–60 Days, 61–90 Days, $> 90$ Days.
- **Columns:** SKU, Product Name, Batch / Lot Number, Manufacturing Date, Expiration Date, Days Remaining to Expiry, Current On-Hand Qty, Batch Inventory Value, Quarantine Status.

### 7.5 Inter-Branch In-Transit Variance Report
- **Purpose:** Loss prevention during warehouse-to-store stock transfers.
- **Columns:** Transfer Order #, Source Warehouse, Destination Branch, Dispatch Date, Receive Date, Dispatched Qty, Received Qty, Variance (Loss/Shrinkage Qty), Variance Value, Transit Status (`Dispatched`, `Partially Received`, `Discrepancy Logged`).

### 7.6 Shrinkage, Wastage & Adjustment Audit Report
- **Purpose:** Loss tracking across physical cycle counts and damaged goods write-offs.
- **Columns:** Adjustment #, Date, Branch, SKU, Product Name, Reason Code (`Broken/Damaged`, `Expired`, `Theft/Shrinkage`, `Inventory Count Correction`), Quantity Adjusted, Unit Cost, Total Loss Value, Posted Ledger Account (e.g. `5200 - Inventory Shrinkage Expense`), Authorizing Manager.

### 7.7 ABC Inventory Classification Report
- **Purpose:** Strategic inventory optimization based on the Pareto Principle (80/20 rule).
  - **Category A:** Top 80% of revenue/consumption value (typically 10-20% of SKUs).
  - **Category B:** Next 15% of revenue/consumption value (typically 30% of SKUs).
  - **Category C:** Bottom 5% of revenue/consumption value (typically 50% of SKUs).
- **Columns:** SKU, Product Name, Annual Units Sold, Unit Selling Price, Annual Consumption Value, Cumulative Value %, ABC Grade, Recommended Cycle Count Frequency.

---

## 8. Tax & Compliance Reports

### 8.1 Net Tax Liability Report (Output Tax vs Input Tax)
- **Purpose:** Monthly / quarterly tax filing computation for government authorities.
- **Formula:**
  $$\text{Net Tax Payable} = \text{Total Output Tax (Sales)} - \text{Total Input Tax Credit (Purchases)}$$
- **Breakdown:**
  - **Output Tax:** POS Sales Tax, B2B Invoice Tax, Less POS Return Tax Credit, Less Credit Note Tax Reversal.
  - **Input Tax Credit (ITC):** Vendor Bill Taxes, Less Debit Note Tax Reversals.
  - **Net Balance:** Payable to Tax Authority or Refundable Credit Carried Forward.

### 8.2 Jurisdiction & Tax Rate Breakdown Report
- **Purpose:** Detailed tax split across multi-tier tax jurisdictions.
- **Format:**
  - **VAT Engine:** Standard Rate (e.g., 5%, 15%), Reduced Rate, Zero-Rated, Exempt.
  - **GST Engine:** SGST (State), CGST (Central), IGST (Integrated Interstate).
  - **US/Canada Engine:** State/Provincial Tax, County/City Surtaxes.
- **Columns:** Tax Component Code, Rate %, Taxable Net Amount, Total Tax Collected on Sales, Total Tax Paid on Purchases, Net Remittance.

### 8.3 HSN / SAC Summary & Tax Invoice Register
- **Purpose:** Official statutory sales register required for electronic tax filing.
- **Columns:** Invoice #, Invoice Date, Customer GSTIN/VATIN, Place of Supply, HSN/SAC Code, Product Description, UOM, Total Quantity, Taxable Value, CGST Amount, SGST Amount, IGST Amount, Total Invoice Amount.

---

## 9. Double-Entry Financial Reports

All financial reports are powered directly by posted journal entries in the double-entry accounting ledger:

$$\sum \text{Debits} = \sum \text{Credits}$$

### 9.1 Trial Balance Report
- **Purpose:** High-level mathematical verification of ledger balance across all Chart of Accounts (COA).
- **Structure:**
  - Account Code & Account Name (Hierarchical Level 1–4).
  - Opening Balance (Debit / Credit).
  - Net Movement for Selected Period (Debit / Credit).
  - Closing Balance (Debit / Credit).
  - Grand Total Row: Must verify that $\text{Total Debits} \equiv \text{Total Credits}$.
- **Interactive Drill-Down:** Clicking any account navigates directly to that account's General Ledger detail.

### 9.2 Profit & Loss Statement (Income Statement)
- **Purpose:** Measure operational business profitability over a specified period.
- **Structure:**
  ```text
  + Gross Revenue / Sales (POS Sales + B2B Invoices)
  - Less: Sales Returns, Allowances & Cash Discounts
  ======================================================
  = Net Revenue
  - Less: Cost of Goods Sold (COGS)
    + Opening Finished Inventory
    + Purchases (GRNs / Vendor Bills)
    + Inward Freight & Landed Costs
    - Closing Inventory
  ======================================================
  = Gross Profit
  - Less: Operating Expenses (OPEX)
    - Store Rent & Utilities
    - Cashier & Staff Salaries
    - Payment Processing Fees
    - Inventory Shrinkage & Spoilage Write-Offs
    - Depreciation
  ======================================================
  = Operating Profit (EBIT)
  + Non-Operating Income
  - Interest & Tax Expenses
  ======================================================
  = Net Profit / (Loss)
  ```

### 9.3 Balance Sheet
- **Purpose:** Financial snapshot of the organization's assets, liabilities, and equity at a specific point in time.
- **Equation Enforced:**
  $$\text{Assets} = \text{Liabilities} + \text{Equity}$$
- **Sections:**
  - **Current Assets:** Cash in Register Drawers, Petty Cash, Operating Bank Accounts, Accounts Receivable (AR), Inventory on Hand, Prepaid Expenses.
  - **Non-Current Assets:** Store Fixtures, POS Hardware, Warehouse Equipment, Vehicles, Accumulated Depreciation.
  - **Current Liabilities:** Accounts Payable (AP), Outstanding Tax Payable (VAT/GST), Short-Term Bank Facilities, Accrued Expenses, Customer Store Credit Balances.
  - **Non-Current Liabilities:** Long-term loans.
  - **Equity:** Share Capital, Retained Earnings from Prior Years, Current Year Net Profit/Loss.

### 9.4 General Ledger Account Detail Report
- **Purpose:** Comprehensive transactional audit of every journal entry affecting an individual account.
- **Columns:** Posting Date, Journal Entry #, Transaction Type (`POS`, `Invoice`, `Bill`, `Transfer`, `Adjustment`), Document Reference #, Source Branch, Description / Memo, Debit, Credit, Running Cumulative Balance.

### 9.5 Cash Flow Statement (Direct & Indirect Methods)
- **Purpose:** Analyze liquidity and cash movements across operating, investing, and financing activities.
- **Categories:**
  1. *Cash from Operating Activities:* Cash received from POS and B2B customers, cash paid to suppliers, cash paid for operating expenses, tax paid.
  2. *Cash from Investing Activities:* Capital expenditure (purchase of store fixtures, POS terminals).
  3. *Cash from Financing Activities:* Owner equity injections, loan drawdowns, dividend payouts.
  4. *Net Change in Cash:* Reconciliation of opening vs closing cash and bank balances.

### 9.6 Cash Drawer & Bank Reconciliation Audit Report
- **Purpose:** Verify ledger bank accounts and till balances against external bank statements and register physical cash drops.
- **Sections:**
  - Balance per General Ledger.
  - Plus: Outstanding Deposits in Transit (Card batches not yet settled).
  - Less: Unpresented Checks / Disbursals.
  - Adjusted Bank Balance $\equiv$ Ending Bank Statement Balance.

---

## 10. Audit, Security & System Logs

### 10.1 Manager Override Audit Trail
- **Purpose:** Accountability for privileged cashier interventions at the checkout counter.
- **Columns:** Timestamp, Store Branch, Register ID, Cashier User, Authorizing Manager User, Override Event Type (`Price Override`, `Line Item Void`, `Cart Void`, `Line Discount > 20%`, `Unreceipted Return`, `Tax Exemption Override`), Old Value, New Value, Financial Impact ($\Delta \$$), Reason Code.

### 10.2 Cash Drawer No-Sale / Manual Pop Log
- **Purpose:** Track every instance where the cash drawer kicked open without a sale.
- **Columns:** Timestamp, Branch, Register #, Cashier Name, Trigger Type (Hardware Key, Hotkey `F12`, No-Sale Button), Reason Provided (`Change Making`, `Manager Cash Drop`, `Petty Cash Out`, `Inspection`).

### 10.3 Login Attempt, Lockout & Security Events Report
- **Purpose:** Security monitoring for unauthorized access and brute-force attacks.
- **Columns:** Timestamp, Username / Email, Origin IP Address, Geolocation / ISP, User-Agent, Result (`Success`, `Invalid Password`, `Account Locked (5 Attempts Exceeded)`, `Session Terminated due to Concurrent Login`), Action Taken.

### 10.4 Active User Session & Access Log
- **Purpose:** Active device tracking enforcing the single-device session invariant.
- **Columns:** User ID, Name, Role, Login Timestamp, Last Active Timestamp, Client IP, Device / Browser Fingerprint, Active Branch Scope, Action (`Terminate Session Remotely`).

---

## 11. Database Query & Performance Strategy

To ensure zero latency impact on high-speed POS checkouts, report queries follow strict database performance rules:

1. **Read Replicas & Connection Pooling:** Heavy analytical queries (P&L, Inventory Valuation, ABC Analysis) are routed to PostgreSQL read replicas via dedicated `pgxpool` connections with lower statement timeout thresholds.
2. **Covering Indexes:** Financial and inventory transactions utilize composite indexes matching the filter matrix:
   ```sql
   -- Optimized index for date-range and branch filtering on journal lines
   CREATE INDEX idx_journal_lines_report 
   ON journal_entry_lines (organization_id, account_id, branch_id) 
   INCLUDE (debit, credit);
   
   -- Optimized index for sales aggregation
   CREATE INDEX idx_pos_sales_report 
   ON pos_sales (organization_id, branch_id, completed_at) 
   INCLUDE (total_amount, tax_amount, discount_amount, cogs_amount);
   ```
3. **Pre-Aggregated Materialized Views (Nightly Rollups):** For multi-year historical dashboards, background cron jobs refresh daily summary materialized views (`mv_daily_sales_summary`, `mv_daily_inventory_balance`) at 00:05 UTC.
4. **Strict Multi-Tenant Isolation:** Every report query begins with `WHERE organization_id = $1` to guarantee complete tenant data privacy.

