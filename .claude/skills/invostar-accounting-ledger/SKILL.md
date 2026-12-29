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
6. The fiscal period lock is enforced inside `PostJournalEntryAtTx` (`CheckPeriodOpenTx`). Post only through it or the helpers built on it.

Entry numbers are unique per org (`UNIQUE(organization_id, entry_number)`). The counter segment comes from `accounting.NextDocumentSequenceTx(ctx, tx, orgID, accounting.SeqJournalEntry)` (table `document_counters`, migration `000012`; atomic upsert, row lock held to commit, so it serializes per org+type). Use it for any new document number instead of `COUNT(*)+1`.

## 2. Chart of accounts (single source of truth)

The standard chart lives in **`backend/internal/accounting/chart.go`** (`StandardChart` + `Acct*` constants). Onboarding seeds from it, `seeds/02_essential_seed.sql` mirrors it (a unit test, `TestSeedEssentialMatchesStandardChart`, fails if they diverge), and migration `000008_standardize_chart_of_accounts` aligned existing orgs. Accounts are rows in `accounts(organization_id, account_number, name, account_type)`.

| Role | Constant | No. | Role | Constant | No. |
|---|---|---|---|---|---|
| Cash on hand | `AcctCash` | 1010 | POS revenue | `AcctPOSRevenue` | 4010 |
| Bank | `AcctBank` | 1020 | B2B revenue | `AcctB2BRevenue` | 4020 |
| Accounts receivable | `AcctReceivable` | 1200 | Realized FX gain | `AcctFXGain` | 4080 |
| Inventory | `AcctInventory` | 1300 | COGS | `AcctCOGS` | 5010 |
| Accumulated depreciation | `AcctAccumDepreciation` | 1590 | Rent | `AcctRent` | 6010 |
| Accounts payable | `AcctPayable` | 2010 | Utilities | `AcctUtilities` | 6020 |
| Sales-tax payable | `AcctSalesTaxPayable` | 2110 | Realized FX loss | `AcctFXLoss` | 6040 |
| Owner capital | `AcctOwnerCapital` | 3010 | Depreciation expense | `AcctDepreciationExpense` | 6050 |
| Retained earnings | `AcctRetainedEarnings` | 3020 | | | |

Rules:
- Never write a literal account number in handler SQL. Use the `Acct*` constants and resolve the ID with `Service.GetAccountID`, which **returns an error** when the account is missing. Treat that error as a failed transaction, not a skipped line.
- To add or change an account: edit `StandardChart`, mirror it in `02_essential_seed.sql`, add a migration for existing orgs (insert-if-missing; rename only where the old name matches exactly; never delete accounts that have journal lines), then run the chart tests.
- Fixed-asset depreciation does not use literal numbers: it reads `asset_account_id`, `depreciation_expense_account_id`, `accumulated_depreciation_account_id` from the `fixed_assets` row.
- Legacy: older orgs may still have inactive `1030`/`2020` (retired by migration 000008 when unused). Do not post to them.
- **Posting helpers (use these, do not hand-roll inserts):** `accounting.BuildSaleLines` / `BuildSettlementLines` / `BuildSaleReturnLines` (pure, unit-tested) and `Service.PostSaleTx` / `PostSettlementTx` / `PostSaleReturnTx` (credit notes: Dr revenue, Dr tax payable, Cr AR) (resolve accounts by number via `GetAccountID`, validate balance, write the entry inside the caller's `tx`). A missing account, unbalanced lines or bad amount returns an error, so the business document rolls back with it. Revenue is derived as `total - tax`; never recompute it from subtotal/discount (billing did, and posted unbalanced entries whenever a discount was present). Billing invoices, payments, credit notes and quotation conversion and the POS checkout use them. GRNs, vendor payments, debit notes, stock adjustments and POS returns post journals too; a vendor bill posts only its FX difference, and stock transfers post nothing.
- **Period locks and closing (migration 000010):** every posting goes through `PostJournalEntryAtTx`, which calls `CheckPeriodOpenTx` first (`open` ok; `soft_closed` needs `accounting:period:lock` via `PostOptions`; `hard_closed` always rejected; no covering period means no lock). Use the `...AtTx` variants when the entry date is not today (offline sync). `CloseFiscalYearTx` posts one balanced `year_end_close` entry to `3020`. The chart also has `4070` gain / `6060` loss on asset disposal and `6030` inventory shrinkage. A year closes only after it has ended and after all earlier years are closed; `year_end_close` entries cannot be posted or reversed by users.
- Any report that sums revenue, COGS or expense accounts must leave out `accounting.RefTypeYearEndClose` entries, or a closed year nets to zero.
- The P&L report takes `?fiscal_year_id=` and the balance sheet `?as_of=YYYY-MM-DD`. Known gap: balance sheet equity is assets less liabilities, not read from the equity accounts.

## 3. Account types and normal balances

`asset`/`expense` normal debit; `liability`/`equity`/`revenue` normal credit. Ranges: 1xxx assets, 2xxx liabilities, 3xxx equity, 4xxx revenue, 5xxx COGS, 6xxx expenses .

## 4. Posting patterns (use roles, then map to the constants in §2)

**POS sale** (total T = net N + tax X; cost C):
Dr Cash (or per-tender account) T · Cr POS Revenue N · Cr Sales-tax payable X · Dr COGS C · Cr Inventory C.
(All five are posted, in one entry. Cash tender goes to Cash, everything else to Bank.)

**B2B tax invoice:** Dr AR T · Cr B2B Revenue N · Cr Sales-tax payable X. **Payment:** Dr Cash/Bank · Cr AR.

**GRN (goods in):** Dr Inventory (incl. allocated landed cost) · Dr Input-tax receivable (if tracked) · Cr Accounts Payable.

**Stock write-off / shrinkage:** Dr Shrinkage expense · Cr Inventory. Stock gain is the reverse. (Not wired yet: TASKS 8.3.)

**POS return / credit note:** reverse the original revenue/tax lines; if restocked, Dr Inventory · Cr COGS.

**Depreciation:** Dr Depreciation Expense · Cr Accumulated Depreciation (monthly, straight-line or declining balance).

## 5. Year-end close

Net income = Σ revenue − Σ (COGS + expenses). Close revenue (Dr), expenses/COGS (Cr), and post the difference to Retained Earnings (3020: Cr if profit, Dr if loss) in one closing entry (`reference_type = 'year_end_close'`), then set the fiscal year to `closed`. Reopening writes a `fiscal_year_reopen_logs` row with reason and IP.

## 6. Test checklist for any posting code

Σdebit = Σcredit asserted; zero-amount lines absent; missing account → transaction fails and nothing is written; reversal nets the original to zero; closed-period posting rejected. See `invostar-testing`.
