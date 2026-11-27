---
name: invostar-accounting-ledger
description: >-
  Double-entry rules, the real (and currently inconsistent) chart-of-accounts codes, journal
  posting patterns and fiscal-year closing for Invostar. Use when writing or reviewing anything
  that posts journal entries, reads account balances, or builds financial reports.
---

# Invostar Accounting & General Ledger Skill

## 1. Invariants

1. Σ debit = Σ credit for every `journal_entries` row. Compute this in code before inserting and **fail the transaction if it does not balance**; the DB does not check it (it only enforces per-line `debit>0 XOR credit>0`, so **never insert a zero-amount line**: skip it).
2. Posted entries are immutable. Corrections = a new reversing entry referencing the original (`reference_type`/`reference_id`). The DB has no immutability trigger; the application must never `UPDATE`/`DELETE` journal rows.
3. Balances are derived by aggregating `journal_lines`; never store or edit a balance. (`accounting/handler.go` still has an in-memory `CurrentBalance` mock; do not extend it.)
4. Amounts are `NUMERIC(15,2)` and `decimal.Decimal` with explicit Half-Up rounding. Lines in one entry must sum exactly after rounding: put any rounding remainder on the largest line.
5. A financial event and its journal are **one transaction**. If the journal cannot be written (missing account, closed period) the whole business operation fails. Do not copy the existing `_ = tx.QueryRow(...)` / `if jErr == nil` pattern in `pos/handler.go` and `billing/handler.go`: it silently commits a sale with no journal.
6. Check the fiscal period lock (`fiscal_periods` soft/hard close) before posting. No handler does this yet (PROJECT_STATE.md §7.5); new posting code should.

Entry numbers are unique per org (`UNIQUE(organization_id, entry_number)`). The existing `COUNT(*)+1` numbering races under concurrency; prefer a sequence or retry on unique violation.

## 2. ⚠️ Chart-of-accounts drift: read before hardcoding any account number

Accounts are rows in `accounts(organization_id, account_number, name, account_type)`; code looks them up by number. **Three sources disagree**, so an org gets different accounts depending on how it was created (verified by reading the code, not by running it):

| Role | `onboarding/handler.go` (`seedChartOfAccounts`) | `seeds/02_essential_seed.sql` | Code that looks it up |
|---|---|---|---|
| Cash | 1010 | 1010 | pos 1010; billing payments 1010 |
| Bank / undeposited | 1020 "Undeposited POS Receipts" | 1020 "Operating Checking (Bank)" | billing payments 1020 |
| Accounts receivable | **1030** | **1200** | billing invoices/payments use **1200** |
| Inventory | **1200** | **1300** | none (no inventory journal exists) |
| Accounts payable | 2010 | 2010 | (procurement) |
| Sales-tax payable | **2020** | **2110** | pos & billing look up **2110** |
| Equity / retained earnings | 3010, 3020 | 3010 only (no 3020) | docs say year-end close posts to 3020 |
| POS revenue | 4010 | 4010 | pos 4010 |
| B2B revenue | 4020 | 4020 | billing 4020 |
| COGS | 5010 | 5010 | reports 5010 |
| Accum. depreciation / Depreciation exp. | none | none | accounting uses **1590 / 6050** |

Consequences today: an onboarded org has no `2110`, so POS/billing silently fold tax into revenue; billing debits `1200`, which onboarding defines as *Inventory*; asset depreciation and year-end close reference accounts neither seed creates. The skills and docs previously quoted yet other codes (1040, 1210, 1310, 2110…): **ignore those**.

**Rules until this is resolved (open decision for the user):**
- Do not invent new account numbers or silently "fix" one source in isolation. Ask which set is canonical, then change all three places plus the lookups in one PR with a migration for existing orgs.
- New code must resolve accounts through **one helper** (e.g. `accounting.AccountID(ctx, tx, orgID, role)`) that returns an error when the account is missing, not a zero UUID.
- When asked for a number, state which source you are quoting.

## 3. Account types and normal balances

`asset`/`expense` normal debit; `liability`/`equity`/`revenue` normal credit. Ranges: 1xxx assets, 2xxx liabilities, 3xxx equity, 4xxx revenue, 5xxx COGS, 6xxx expenses (TASKS.md also references 4070 disposal gain / 6060 disposal loss, 4080 FX gain, 6040 FX loss; none are seeded).

## 4. Posting patterns (use roles, then map to the codes in §2)

**POS sale** (total T = net N + tax X; cost C):
Dr Cash (or per-tender account) T · Cr POS Revenue N · Cr Sales-tax payable X · Dr COGS C · Cr Inventory C.
(Today only the first three are posted; COGS/inventory is not. PROJECT_STATE.md tracks it.)

**B2B tax invoice:** Dr AR T · Cr B2B Revenue N · Cr Sales-tax payable X. **Payment:** Dr Cash/Bank · Cr AR.

**GRN (goods in):** Dr Inventory (incl. allocated landed cost) · Dr Input-tax receivable (if tracked) · Cr Accounts Payable.

**Stock write-off / shrinkage:** Dr Shrinkage expense · Cr Inventory. Stock gain is the reverse. (Not wired yet: TASKS 8.3.)

**POS return / credit note:** reverse the original revenue/tax lines; if restocked, Dr Inventory · Cr COGS.

**Depreciation:** Dr Depreciation Expense · Cr Accumulated Depreciation (monthly, straight-line or declining balance).

## 5. Year-end close

Net income = Σ revenue − Σ (COGS + expenses). Close revenue (Dr), expenses/COGS (Cr), and post the difference to Retained Earnings (3020: Cr if profit, Dr if loss) in one closing entry (`reference_type = 'year_end_close'`), then set the fiscal year to `closed`. Reopening writes a `fiscal_year_reopen_logs` row with reason and IP.

## 6. Test checklist for any posting code

Σdebit = Σcredit asserted; zero-amount lines absent; missing account → transaction fails and nothing is written; reversal nets the original to zero; closed-period posting rejected. See `invostar-testing`.
