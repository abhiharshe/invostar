# Handoff

## Current: `feat/year-end-close-button` (2026-12-29), stacked on `fix/report-periods`, pushed, no PR yet
Close Year button on the Fiscal Years settings page; months of a closed year cannot be reopened.

## `fix/report-periods` (2026-12-28), stacked on PR #6's branch, pushed, no PR yet
Balance sheet "As of" date, P&L fiscal year picker, "Today's POS Orders" home card, and save buttons that wait for prices. Details at the top of `PROJECT_STATE.md`. PR #6 is unchanged and waiting for the user to merge.
Next: debit note tax, blocked on the accountant's answer (own account for purchase tax, or keep it in the inventory value).

## PR #6 open (2026-12-26), `feat/separate-procurement-pages` into `invostar-v2`
- **Branches:** `invostar-v2` is the default branch. The old `main` (NestJS/Next.js billing app) is kept as the tag `archive/old-billing-app`. All other merged branches were deleted. After PR #6 merges, delete `feat/separate-procurement-pages` and the local `backup/before-recommit`.
- **PRs 1-5 merged:** colour schemes and team chat removal, POS calculator, year-end close guards, database backup, product variants and POS scan fix.
- **Verified:** `make test-backend-db` 31 packages ok (`-race`), Vitest 134/134, `nuxt build` ok, Playwright 41/41 on isolated stacks with a production build.
- **Dev DB** `db_invostar` is at migration 28, the latest. There is no migration 18.
- **Run backend DB tests with** `TEST_PG_URL=postgres://ninethree@localhost:5432 make test-backend-db DB_SSLMODE=disable`: the inline comment on `.env` line 43 breaks `TestDatabaseBackupPostgres` under `make`.
- Open items are in `PROJECT_STATE.md`.

Everything below is history: branch names, commit states and migration numbers there are out of date.

## Earlier: everything COMMITTED (2026-12-23) on `feat/sales-proforma-quotes`, not pushed
Supersedes the "UNCOMMITTED" note below for this branch. Playwright 39/39 after fixing outdated specs (`b0d3aa2`). Dev DB `db_invostar` is still at migration 13; code needs 25. `make test-backend-db` ok, Vitest 73/73.

## Earlier: review fixes done, UNCOMMITTED (2026-12-23) on `feat/sales-proforma-quotes`
Fixed duplicate invoicing, WebSocket DM leak, base-currency postings and batch restore (see "Review fixes" at the top of `PROJECT_STATE.md`).
Verified: `make test-backend-db` ok, Vitest 73/73, `nuxt build` ok, `000025` down/up. Not run: Playwright.
Before running locally: `make migrate-up`. A second pass fixed the other review findings; what is left (8.6 PDF/scheduler, missing UI, statement credit notes) is in `PROJECT_STATE.md`.

## Earlier: All Follow-Ups Complete (2026-12-23) on `feat/sales-proforma-quotes`
Completed all remaining `[~]` follow-ups across the backend:
- **9.8 (POS order branch scoping):** `pos/orders_list.go` & `pos/orders_db.go` enforce `o.branch_id = id.BranchID` when set (404 on cross-branch `GetOrder`, optional `?branch_id=` filter when unscoped).
- **9.7 (Fixed asset disposal posting):** `POST /api/v1/accounting/fixed-assets/{id}/dispose` (`accounting/fixed_asset_dispose.go`, tested in `fixed_asset_dispose_db_test.go` for gain `4070`, loss `6060`, double-dispose `409`, cross-tenant `404`).
- **8.3 (Low-stock auto-reorder → Draft PO):** `POST /api/v1/procurement/purchase-orders/auto-reorder` (`procurement/auto_reorder.go`, tested in `auto_reorder_db_test.go`, grouped by warehouse using `NextDocumentSequenceTx`).
- **5.2 (Reports demo-data fallbacks):** Removed DB-mode demo fallbacks in `reports/handler.go` (`GetDashboard` `top_products`, `GetLowStockReport`, `GetABCClassification`) and wired `GetBatchExpiryReport` to `stock_batches`.
- **8.6 (Invoice email & async report exports):** Added `POST /api/v1/billing/invoices/{id}/email` (`billing/email.go`) and `POST /api/v1/reports/export/email` (`reports/export_email.go`) enqueuing via `mailer.Enqueue` into `email_outbox`.
- **Verified:** `make test-backend-db` 29/29 packages ok (`-race`), Vitest 11/11 (73/73), `nuxt build` ok.

## Earlier: Tasks 8.1 & 8.7 DONE (2026-12-23) on `feat/sales-proforma-quotes`
- **Task 8.1 (Backend RBAC audit):** Verified all 12 domain modules (`accounting`, `billing`, `catalog`, `crm`, `inventory`, `pos`, `procurement`, `promotions`, `reports`, `settings`, `support`, `tax`) enforce `rbac.RequirePermission(...)` and are asserted by `routes_permissions_test.go` via `pkg/rbac/rbactest`.
- **Task 8.7 (Batch/Lot buckets & FEFO/FIFO deduction):** Migration `000024_stock_batches`; `backend/internal/inventory/batches.go` (`UpsertBatchTx`, `DeductBatchesFEFOTx`, `GET /inventory/batches` gated by `inventory:stock:view`); wired into `procurement.ReceiveGRN`, `inventory.DispatchTransfer`, negative `applyAdjustmentTx`, `pos/orders_db.go`, and `billing/stock.go`. Added expiry alerts banner and per-row FEFO batch drill-down `BaseDrawer` in `frontend/pages/inventory/stock.vue`. Fixed `authctx.RequireOrganizationID` in `batches.go` and `testdb.NewPool` in `batches_db_test.go`.
- **Verified:** `make test-backend-db` 29 packages ok (`-race`), Vitest 11/11 (73/73), `nuxt build` ok.
- **Remaining `[~]` partial follow-ups:** `5.2` (remaining reports demo-data fallbacks), `8.3` (low-stock auto-reorder → Draft PO generator), `8.6` (B2B invoice PDF email & scheduled exports), `9.7` (asset disposal posting), `9.8` (POS order branch scoping).

## Earlier: WhatsApp Business API Removed (2026-12-23) & Task 7.5 DONE
Removed `backend/internal/whatsapp`, `frontend/pages/whatsapp`, `docs/18_WHATSAPP_INTEGRATION.md`, `whatsapp:*` RBAC permissions/seeds, `WHATSAPP_*` env vars, and all WhatsApp UI/doc references (migration `000023_drop_whatsapp` drops `whatsapp_messages` & `whatsapp_channels`).
Priority 7 is now 100% complete. Next serial task: **Task 8.7 (Inventory Batch/Lot Stock Buckets & FEFO/FIFO Outbound Deduction)** (or **Task 8.1** verification).

## Earlier: Task 7.4 DONE (2026-12-23) on `feat/sales-proforma-quotes`
Implemented `support/ws.go` (`/api/v1/support/ws?token=<jwt>` + Redis Pub/Sub `invostar:support:events`, wired in `cmd/gateway/main.go`, `?token=` support for `Upgrade: websocket` in `auth.AuthMiddleware`) broadcasting `chat:message:receive`, `chat:typing:indicator`, `user:presence:update`, and `ticket:status:changed`. Created Pinia `stores/chat.ts` and `stores/tickets.ts`, wired `support/index.vue` and `AppSidebar.vue` live unread badge. Tested in `support/ws_test.go` and `tests/unit/chatStore.spec.ts`. Next serial task: **Task 7.5 (Contextual "Discuss Transaction" Threads)**.

## Earlier: Task 7.3 DONE (2026-12-23) on `feat/sales-proforma-quotes`
Implemented `support/chat.go`: `POST /support/channels` (branch, department, 1-on-1 `direct` DM with existing-DM reuse, transaction), `POST /support/channels/{id}/read` (`last_read_at` upsert), `GET /support/channels` (accurate per-user `unread_count` + private channel access), and `attachments` JSONB on `chat_messages` (also fixed `users.name` -> `users.full_name`). Wired Create Channel / DM drawer, read marking, and attachment support in `frontend/pages/support/index.vue` (removed hardcoded mock channels/messages). Tested in `support/chat_db_test.go`. Next serial task: **Task 7.4 (Real-Time WebSocket Hub & Pinia `chat` / `tickets` Stores)**.

## Earlier: Task 6.8 DONE (2026-12-23) on `feat/sales-proforma-quotes`
Migration `000022_delivery_challans_and_fx` (`delivery_challans`, `delivery_challan_items`, `currency_code`/`exchange_rate` on quotations/invoices/POs/vendor bills, `settlement_exchange_rate`/`realized_fx_gain_loss` on payments). Implemented `billing/challans.go` (`GET/POST /challans`, `GET /challans/{id}`, `POST .../dispatch`, `.../deliver`, `.../cancel`), `accounting/fx.go` (`PostFXSettlementTx` posting `4080` FX Gain / `6040` FX Loss), and `DeliveryChallansTab.vue` + FX currency/rate fields & gain/loss previews in `sales/index.vue`, `procurement/index.vue`, `VendorBillDrawer.vue`. Tested in `billing/challans_fx_db_test.go`, `procurement/fx_db_test.go`. Priority 6 is now 100% complete; next serial task is **Task 7.3 (Chat Channels CRUD, Direct Messages & Unread Tracking)** (Task 7.2 is blocked on Meta WhatsApp Business API activation).

## Earlier: Task 6.6 DONE (2026-12-23) on `feat/sales-proforma-quotes`
Migration `000021_grn_rejected_qty` (`grn_items.quantity_rejected`, `rejection_reason`). Backend `ReceiveGRN` handles per-line received/rejected quantities, batch/expiry (`YYYY-MM-DD` / RFC3339), `partially_received` vs `received` PO status, and `stock_ledger_entries` (`grn`). Frontend `GrnReceiveDrawer.vue` replaces the single-quantity GRN drawer. Tested in `procurement/grn_partial_db_test.go`, Vitest 71/71, Nuxt build ok. Next serial task: Task 6.8 (Delivery Challans & Multi-Currency FX Support).

## Earlier: Task 6.5 DONE (2026-12-23) on `feat/sales-proforma-quotes`
Backend `procurement/po_lifecycle.go`: `PUT /procurement/purchase-orders/{id}` (edit draft PO), `PATCH /procurement/purchase-orders/{id}/status` (`draft`/`approved`/`cancelled` with receipt guard and `audit_logs`), `status` on `POST /purchase-orders`, and `PO_NOT_APPROVED` guard on `ReceiveGRN`. Frontend `PoDetailDrawer.vue`, `PoPrintModal.vue`, and Draft/Edit support in `procurement/index.vue`. Verified: `make test-backend-db` 30 packages ok, Vitest 71/71, Nuxt build ok.

## Earlier: Tasks 6.1 (part 2) & 6.2 (store credit) DONE (2026-12-22) on `feat/sales-proforma-quotes`
Reworked CRM proforma backend (`crm/proforma.go`, `billing/proforma_helper.go`, `SeqProforma`): decimal amounts, `FOR UPDATE` locks, advance payment journal (`Dr Cash/Bank, Cr AR`), and `FinalizeProforma` via `billing.IssueInvoiceFromQuotationTx` (invoice lines, stock deduction, sale + COGS journals). Added `store_credit` payment method in `billing/payments.go` (`recordInvoicePaymentTx`) and `store_credit_balance` on `crm.Customer`, plus Proforma Invoices tab, Advance modal, Finalize action, and Store Credit payment option in `sales/index.vue` and `AllocatePaymentDrawer.vue`. Verified: `make test-backend-db` 30 packages ok, Vitest 71/71, Nuxt build ok.

## Earlier: Task 6.1 part 1 (quotation editing) UNCOMMITTED on `feat/sales-proforma-quotes` (2026-12-17)
Stacked on `test/accounting-e2e` (`55a5407`). Backend `crm/quotations.go` + billing convert guard, sales page Edit/Reject/Expire/Reopen/print preview. Part 2 (proforma tab) is blocked on a design call: CRM proforma finalize/advance paths post no journal or stock and have no lines. Proposed fix: advance payment = Dr cash/bank, Cr AR (prepayment netted against the later invoice, no new account); finalize builds the invoice through billing from the quotation's lines. Proformas without a quotation have no lines to invoice.

## Earlier: Task 5.4 accounting e2e done, UNCOMMITTED on `test/accounting-e2e` (2026-12-17)
Stacked on `test/reports-integration` (committed `77e752f`). New `frontend/tests/e2e/accounting_ledger.spec.ts` passes with `crm_sales.spec.ts` (10/10) on an isolated stack (stopped, DB dropped). Next serialized: 6.1 (proforma tab, quotation edit, print). Push still blocked (origin repo not found).

## Earlier: Task 5.2 part 1 (reports integration tests) UNCOMMITTED on `test/reports-integration` (2026-12-17)
Branch is stacked on `fix/sales-invoice-lines`. `reports/reports_db_test.go` + fixes so five financial reports stop returning demo data in DB mode; input-tax SQL fixed. `make test-backend-db` 30 packages ok; tenancy mutation check fails as it should. Remaining 5.2 work and unchecked reports are listed in `PROJECT_STATE.md`. Push is blocked: GitHub says the `origin` repository does not exist.

## Earlier: System Settings now has its own sidebar and layout, UNCOMMITTED on `fix/sales-invoice-lines` (2026-12-17)
`components/layout/SettingsSidebar.vue`, rewritten `layouts/settings.vue`, all `pages/settings/*` use it, app sidebar keeps one System Settings link. e2e `settings_layout.spec.ts` + `settings_rbac.spec.ts` 8/8 on an isolated stack. Auth fix is committed as `eb0dc40`.

## Earlier: Task 6.7 closed (2026-12-17); WhatsApp send deferred
Committed on `fix/sales-invoice-lines`: `b9e4fe6`, `8b635cc`, `051925b` (edit), `f945cbf` (allocation); void is `7438d67` on `feat/invoice-cancel`.
Send via WhatsApp skipped by the user: Meta WhatsApp Business activation/terms for India are changing and need payment. Marked DEFERRED in `PROJECT_STATE.md`.
Next in the plan: nothing left (9.9, 8.2, 6.7 done). Branches are stacked and unpushed.

## Earlier: Task 6.7 multi-invoice payment allocation done, UNCOMMITTED on `fix/sales-invoice-lines` (2026-12-17)
Backend `billing/payments.go` (shared `recordInvoicePaymentTx`, `POST /billing/payments/allocate`), `AllocatePaymentDrawer.vue`, `utils/allocation.ts`; fixed invoice list dropping `customer_id`/`notes` (Edit opened on the wrong customer).
Verified: `make test-backend-db` ok (mutation check fails as it should), Vitest 59, build ok, `crm_sales.spec.ts` 9/9 and payment/journal rows checked on an isolated stack (stopped, DB dropped).
Left in 6.7: Send via WhatsApp. Awaiting "commit this".

## Earlier: Task 6.7 invoice edit (PUT) done, UNCOMMITTED on `fix/sales-invoice-lines` (2026-12-17)
Backend `billing/edit.go` (+ shared `buildInvoiceLines`), cancel/restock now net across edits; sales page Edit button; tests `edit_db_test.go`, Vitest 56, e2e `crm_sales` test 8.
Verified: `make test-backend-db` all ok, both new mutation checks fail as they should, build ok, `crm_sales.spec.ts` 8/8 and ledger/stock rows checked on an isolated stack (stopped, DB dropped).
Left in 6.7: multi-invoice allocation, WhatsApp send. Awaiting "commit this".

## Earlier: sales form product picker + B2B stock deduction committed as `b9e4fe6` (picker) and `8b635cc` (stock) on `fix/sales-invoice-lines` (2026-12-14)
Verified: `make test-backend-db` (30 packages), Vitest 55, frontend build, `crm_sales.spec.ts` 7/7 and invoice creation on an isolated stack.
No migration. Left in 6.7: invoice edit, multi-invoice allocation, WhatsApp send.

## Earlier: Task 6.7 PART 1 (void + payment history) committed as `7438d67` on `feat/invoice-cancel` (2026-12-14)
Verified: `make test-backend-db`, Vitest 51, frontend build, browser check of void/history/refusal on an isolated stack.
`crm_sales.spec.ts`: 5 pass, 2 fail (tests 5 and 7: quotation form sends a hardcoded variant ID; they passed only on mock data).
Left: invoice edit (PUT), multi-invoice allocation, WhatsApp send. Open findings are under Task 6.7 in `PROJECT_STATE.md`.

## Earlier: Task 8.2 DONE, committed as `c266878` on `feat/pos-returns` (2026-12-13)
Verified: `make test-backend-db` (30 packages), Vitest 51, frontend build, Playwright POS 8/8 on an isolated stack.
Before running locally: apply migration `000014` to `db_invostar` (`make migrate-up`) and restart the gateway.
Next: 6.7 (branch `feat/invoice-cancel`).

## Earlier: Task 9.9 DONE, committed as `4fed9bc` on `feat/pos-followups` (2026-12-13)
Plan: `/Users/ninethree/.claude/plans/glowing-jumping-shell-of-ab441694-1ede-4ebf-81f5-3fe56a3b6bd1.md`. Next: 8.2 (branch `feat/pos-returns`), then 6.7.
Rules: one part at a time, no subagents; one commit per finished task; no push or merge; never commit `HANDOFF.md` or `.agents/`.
Verified: Vitest, `npm run build`, `make test-backend-db` (30 packages), Playwright POS 7/7 on an isolated stack.

Noticed, not in scope:
- Products without a tax category charge a 10% default; product forms cannot assign a category.
- Coupon codes can also set a manual percent (`applyCoupon(code, percent)`) on top of the promotion discount.
- Checkout queues offline only when there is no HTTP response; if the API is down behind the proxy (502/503), the sale is refused, not queued.
- No service worker: with no network at all the POS page itself cannot reload.
- Cumulative credit notes are not capped at the invoice total; POS order reads are not branch-scoped.

---

# Previous: Task 9.8 tenancy + route permissions

Branch `fix/tenancy-cleanups`: **committed** as `793b6ae`, `d57b43f`, `6e63aad` (not pushed).

## Goal
Finish PROJECT_STATE Task 9.8: remove the default-org fallback, then apply the permission registry
(`backend/pkg/rbac/permissions.go`) to every module's routes.

## Done (verified: `TEST_PG_URL=postgres://ninethree@localhost:5432 make test-backend-db` -> 30 packages ok, race, scratch DB, all 12 migrations)
1. **Default-org fallback removed** (`getOrganizationID` returns `uuid.Nil`) in accounting, billing, procurement, reports, support, tax, whatsapp. New `authctx.RequireOrganization` (+ `StaticIdentityMiddleware` for tests) in `backend/pkg/authctx/require_org.go`. Every router mounts it; per-module `anonymous_test.go` walks all routes and expects 401.
2. **WhatsApp webhook** (public) now attributes messages to the single active `whatsapp_channels` row matching `metadata.phone_number_id`; unknown/ambiguous numbers dropped (200); insert failure -> 500. Tests: `internal/whatsapp/webhook_db_test.go`.
3. **Route permissions applied** to: settings, billing, procurement, accounting, tax, reports, crm, support, whatsapp (protected group). Mapping lives in each `Routes()` (`need(rbac.X)` / `needAny(...)`) and is asserted by `routes_permissions_test.go` in each package, using the new helper `backend/pkg/rbac/rbactest` (every route must be classified Gated/Open/Public; checks 403 with no/unrelated perm, pass with listed perm).
   - Settings reads of organization/branches/warehouses/registers/uoms stay OPEN (POS, sales, inventory, procurement pickers use them).
   - `POST /accounting/fiscal-years/{id}/close` needs `accounting:fiscal_year:manage`; handler still checks `accounting:period:lock` for soft-closed periods.
   - `/reports/dashboard` now needs `reports:analytics:view` (home page calls it for everyone; try/catch leaves placeholders).
4. Existing mock/integration tests now authenticate as `IsSuperadmin: true` (mockauth_test.go per module); `period_test.go` close test holds both keys; foreign-tenant identity copies the permissions.
5. `PROJECT_STATE.md` 9.8 updated for items 1-2 only.

## Progress log (update after every chunk)
- Chunk 1 DONE: **POS routes gated** (`internal/pos/handler.go`: fail-open `guard` removed, `RequireOrganization` added, keys: sessions open/close/safe-drop -> PosSession*, `GET /sessions/active` -> PosCartView, `POST /orders` + `/sync/batch` -> PosOrderCreate, `GET /orders/{id}` -> PosOrderView); `routes_permissions_test.go` + `mockauth_test.go` added; full suite 30 packages ok.
- Chunk 2 DONE: **promotions + inventory** fail-open `else` branches removed, `RequireOrganization` added, inventory reads gated (stock-matrix -> InventoryStockView, ledger -> InventoryLedgerView, transfers list -> any of stock view/transfer create/approve/receive), promotions reads left Open on purpose (POS evaluate; no view key). Route tests + mockauth added. Full suite after chunk 2: 30 packages ok.

- Chunk 3 DONE: **catalog** gated (reads of products/groups/barcode/template need `catalog:product:view`; category/brand/uom lookups open; fail-open else removed); route test + mockauth added; `TestCatalogAuthAndRBACGuards` cashier token now holds `catalog:product:view` like the real Cashier role. Full suite: 30 packages ok.
- Chunk 4 DONE: docs synced (`PROJECT_STATE.md` 9.8 route-permissions DONE + OPEN list; `invostar-rbac` skill enforcement status).
- Chunk 5 DONE: `docs/08_RBAC_SYSTEM.md` Section 6 updated to match `backend/pkg/rbac/permissions.go` and `internal/settings/handler.go`.
- Chunk 6 DONE: Frontend `AppSidebar.vue`, `AppHeader.vue`, and `pages/index.vue` aligned with the RBAC registry keys; `/reports/dashboard`, `/pos/orders`, and `/billing/invoices` skipped on home page when caller lacks permission. Vitest 4/4 files (36/36 tests) ok.
- Chunk 7 DONE: `CreateRole` and `UpdateRole` in `internal/settings/handler.go` now reject granting any permission the non-superadmin caller does not hold (`validateGrantablePermissions` + `403 FORBIDDEN`); tested in `TestRolePrivilegeEscalationGuard` (`go test -count=1 ./internal/settings/...` ok).
- Chunk 8 DONE: Remaining Task 9.8 items completed:
  - Replaced all 5 `COUNT(*)+1` numbering queries in `internal/procurement/handler.go` (`purchase_order`, `grn`, `vendor_bill`, `vendor_bill_payment`, `debit_note`) with atomic `accounting.NextDocumentSequenceTx`.
  - Sanitized `500` DB error responses in `internal/procurement/handler.go` and `internal/inventory/handler.go` (logged via `slog.Error`, generic client message).
  - Added Meta `X-Hub-Signature-256` HMAC-SHA256 verification (`WHATSAPP_APP_SECRET` / `WithAppSecret`) in `internal/whatsapp/handler.go` (`TestWebhookSignatureVerification`).
  - Added migration `000013_whatsapp_channel_unique_phone_id.{up,down}.sql` enforcing unique active `whatsapp_channels.phone_number_id` across tenants (`TestWebhookAttributesMessagesToTheChannelOwner`).
- Chunk 9 DONE: **Task 9.5 (Dev DB hygiene)** completed:
  - Migrated all remaining `Test<Domain>PostgresIntegration` tests (`procurement`, `tax`, `reports`, `support`, `whatsapp`) onto `internal/testdb` (`NewPool` + `NewOrg`); `billing` and `accounting` were already migrated, so no test defaults to `db_invostar` anymore.
  - Added `tax_groups` to `testdb.deleteOrder` (`internal/testdb/org.go`) so org cleanup removes `tax_group_items` before cascading `tax_rates`.
  - Applied migration `000013` to dev DB `db_invostar` (`make migrate-up` -> `db_invostar` now at migration `000013`).
  - Verified: `TEST_PG_URL=postgres://ninethree@localhost:5432 make test-backend-db` -> 30 packages ok (race, scratch DB, all 13 migrations).
- Chunk 10 DONE: **Task 9.6 (Remaining journals)** completed (for all existing endpoints):
  - `internal/accounting/posting.go` (+ `posting_test.go`): added `BuildPOSSaleLines`, `PostPOSSaleAtTx`, `BuildCOGSLines`, `PostCOGSAtTx`.
  - `internal/pos/orders_db.go` (+ `orders_db_test.go`): wired `PostPOSSaleAtTx` with cash (`1010`) vs non-cash (`1020`) tender split, COGS (`5010`/`1300`) for physical items deducted, and client `created_at` date for offline sync.
  - `internal/billing/handler.go` (+ `posting_integration_test.go`): wired COGS (`5010`/`1300`) on `CreateInvoice` and `ConvertQuotationToInvoice`; wired stock restock + `stock_ledger_entries` + COGS reversal (`1300`/`5010`) on `CreateCreditNote` when `inventory_action == 'restock'`.
  - `internal/procurement/handler.go` (+ `handler_test.go`): wired `ReceiveGRN` (`1300`/`2010`), `RecordVendorPayment` (`2010`/`1020` or `1010`), and `CreateDebitNote` (`2010`/`1300`).
  - `internal/inventory/handler.go` (+ `handler_test.go`): wired `CreateAdjustment` (`6030`/`1300` shrinkage or `1300`/`6030` surplus).
  - Verified: `cd backend && go build ./... && go vet ./...` and `TEST_PG_URL=postgres://ninethree@localhost:5432 make test-backend-db` -> 30 packages ok with `-race`.

## Verify
- `cd backend && go build ./... && go vet ./...`
- `TEST_PG_URL=postgres://ninethree@localhost:5432 make test-backend-db` (from repo root; the Makefile default role `invostar` does not exist locally)
- Route-permission tests only: `cd backend && go test -count=1 -run TestRoutePermissions ./internal/...`

## Open problems / notes
- Before Task 9.5, integration tests could write to the dev DB `db_invostar`; leftover rows were not audited by me.
- Mock-mode seed data in several handlers still names org `...0001`; `auth/handler.go:478` too.
- `.claude/worktrees/` is now empty; `integration/backlog-completion` is pushed (origin) but no PR exists (`gh` is not installed).
- Dev DB `db_invostar` is at migration 000013.
