---
name: invostar-accounting-ledger
description: >-
  Rules, account hierarchies, and automated journal entry patterns for the
  Invostar Double-Entry Accounting Engine. Use when writing ledger services,
  financial reports, or linking business operations to journal entries.
---

# Invostar Accounting & General Ledger Skill

Use this skill when developing accounting services, Chart of Accounts (COA) templates, automated journal entry generators, or financial statements (P&L, Balance Sheet, Trial Balance).

---

## 1. Accounting Invariants

1. **Balance Guarantee:** Every journal entry must have balanced debits and credits:
   $$\sum \text{Debit Amounts} \equiv \sum \text{Credit Amounts}$$
2. **Immutability:** Once committed, a journal entry cannot be edited or deleted. Corrections require an explicit reversing journal entry referencing the original transaction.
3. **No Direct Account Mutation:** Account balances are never edited directly; they are calculated by aggregating posted journal lines.

---

## 2. Standard Chart of Accounts (COA) Blueprint

| Range | Type | Normal Balance | Purpose & Sub-Accounts |
| :--- | :--- | :--- | :--- |
| **1000–1999** | **Assets** | Debit | `1010` Cash on Hand (Register Drawer), `1020` Bank Accounts, `1210` Merchandise Inventory, `1310` Accounts Receivable |
| **2000–2999** | **Liabilities** | Credit | `2010` Accounts Payable, `2110` Sales Tax / VAT Payable, `2210` Customer Store Credit Liability |
| **3000–3999** | **Equity** | Credit | `3010` Owner's Capital, `3020` Retained Earnings |
| **4000–4999** | **Revenue** | Credit | `4010` Retail POS Sales, `4020` Wholesale B2B Sales, `4090` Sales Discounts Allowed (Contra-Revenue) |
| **5000–5999** | **Cost of Goods Sold** | Debit | `5010` Cost of Goods Sold - Retail, `5020` Shipping Inward & Freight |
| **6000–6999** | **Expenses** | Debit | `6010` Inventory Shrinkage & Damage, `6020` Merchant Card Fees, `6030` Rent & Utilities |

---

## 3. Automated Journal Entry Generators

### 3.1 POS Checkout Transaction
When a POS order of \$104.50 (\$95 subtotal + \$9.50 VAT) with \$40 item cost of goods is completed:

| Account Code | Account Name | Debit | Credit |
| :--- | :--- | :--- | :--- |
| `1010` | Cash on Hand (Register 01) | \$104.50 | - |
| `4010` | Retail POS Sales | - | \$95.00 |
| `2110` | Output VAT Payable | - | \$9.50 |
| `5010` | Cost of Goods Sold | \$40.00 | - |
| `1210` | Merchandise Inventory Asset | - | \$40.00 |
| **Total** | | **\$144.50** | **\$144.50** |

---

### 3.2 Inventory Shrinkage / Damage Adjustment
When \$150 worth of expired or damaged inventory is written off:

| Account Code | Account Name | Debit | Credit |
| :--- | :--- | :--- | :--- |
| `6010` | Inventory Shrinkage & Damage | \$150.00 | - |
| `1210` | Merchandise Inventory Asset | - | \$150.00 |
| **Total** | | **\$150.00** | **\$150.00** |

---

### 3.3 Supplier Goods Received Note (GRN)
When goods arrive from a vendor on credit terms:

| Account Code | Account Name | Debit | Credit |
| :--- | :--- | :--- | :--- |
| `1210` | Merchandise Inventory Asset | \$1,000.00 | - |
| `1320` | Input Tax Credit Receivable | \$100.00 | - |
| `2010` | Accounts Payable (Vendor) | - | \$1,100.00 |
| **Total** | | **\$1,100.00** | **\$1,100.00** |

---

## 4. Financial Year-End Closing Entry (Closing Books)

At fiscal year end, nominal accounts (Revenues 4000s and Expenses/COGS 5000s–6000s) must be closed into **Retained Earnings (`3020`)**:

1. **Calculate Net Income:** $\text{Net Income} = \sum \text{Revenues} - \sum \text{Expenses}$.
2. **Debit** all revenue accounts to bring their balances to zero.
3. **Credit** all expense and COGS accounts to bring their balances to zero.
4. **Credit** Retained Earnings (`3020`) if Net Income $> 0$, or **Debit** Retained Earnings if Net Loss $< 0$.
5. Lock the fiscal year to `closed` to forbid further postings.

