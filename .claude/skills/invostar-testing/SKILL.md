---
name: invostar-testing
description: >-
  Testing runbook and rules for Invostar: Go unit and Postgres integration tests, Vitest
  store/composable tests, Playwright E2E, and what "verified" means. Use when writing tests,
  verifying a fix, or claiming a feature works.
---

# Invostar Testing & Verification Skill

## 1. Commands (npm, not pnpm; the repo uses `package-lock.json`)

```bash
# Backend: everything, race detector (`make test-backend` = `go test -v -race ./...`)
cd backend && go test -race ./...
# One package / one test
cd backend && go test -race ./internal/billing -run TestBillingPostgresIntegration -v

# Frontend unit (Vitest) and E2E (Playwright)
cd frontend && npm run test:unit
cd frontend && npm run test:e2e            # needs the app running; see below
```

Infra: `make dev-infra` (Redis), PostgreSQL runs on the host, migrations `make migrate-up`, seeds `make seed`. Playwright's `baseURL` defaults to `http://localhost` (override with `PLAYWRIGHT_TEST_BASE_URL`, e.g. `http://localhost:3000`); it runs serially with 1 worker. E2E logs in as the seeded SuperAdmin from `02_essential_seed.sql`.

## 2. Be honest about what a green run proves

- **Use `backend/internal/testdb` for every new Postgres test** (`testdb.NewPool(t)`, `testdb.NewOrg(t, pool)` for a throwaway org with the standard chart, `testdb.NewTx(t)` for a rolled-back transaction). It refuses non-local hosts and the dev database `db_invostar`, skips when `DATABASE_URL` is unset, fails when it is set but unreachable, and fails the test if the org leaves rows behind. **Run the full suite with `make test-backend-db`** (override `TEST_PG_URL=postgres://localhost:5432` for your local role): it creates a scratch DB, applies every migration and seed, runs `go test -race`, and always drops it.
- **Older Postgres integration tests (`Test<Domain>PostgresIntegration`) skip silently** (`t.Skipf`) when the DB is unreachable or has no organization, and some **default to the developer's live DB** (`postgres://ninethree:@localhost:5432/db_invostar`) when `DATABASE_URL` is unset, so a plain `go test ./...` writes to dev data. The billing one deletes its invoices but not their journal entries (orphans accumulate). For a run that must not touch dev data, create a scratch DB (`CREATE DATABASE invostar_scratch`, apply `migrations/*.up.sql` then `seeds/01..03`), set `DATABASE_URL` to it, and drop it afterwards. A green `go test` can mean *nothing hit Postgres*. When you rely on one, run with `-v` and confirm it did not print `SKIP`; say so in your report.
- The older ones look up an existing org and do **not** roll back. Do not make a new integration test mutate data it cannot clean up, and never point `DATABASE_URL` at anything but a local dev DB. Preferred pattern for new tests (see `accounting/posting_test.go`, `billing/posting_integration_test.go`, `pos/orders_db_test.go`): run only when `DATABASE_URL` is set, **fail** (not skip) if it is set but unreachable, and either work inside a transaction that is rolled back or create a dedicated throwaway org and delete its rows on cleanup.
- Handler tests with in-memory mocks assert map mutations only; they do **not** validate SQL, constraints or transactions. Do not claim a SQL change is tested because those pass.
- Frontend "tests pass" does not mean the page works: for UI changes run the app and exercise the golden path (use the `run` skill) and the edge case, then report.

## 3. Go rules

1. **Table-driven tests** for all calculation code (tax, totals, UOM, promotions, depreciation, landed cost): happy path, zero/boundary (0 qty, 0% tax, 100% discount), and Half-Up rounding boundaries (`0.005 → 0.01`).
2. **Decimals:** compare with `a.Equal(b)` (or `a.String()`), never `==` or `assert.Equal` on `decimal.Decimal`.
3. **Every new/changed handler** gets: success, validation failure, **cross-tenant access returns 404/empty (never another org's row)**, and **permission denied (403)** cases. Build the request context with `authctx.WithIdentity(ctx, authctx.Identity{OrganizationID:…, Permissions:…})`.
4. **Money flows** (checkout, invoice, payment, GRN, adjustment, return): assert Σdebit = Σcredit on the journal, stock quantity change, and that a mid-transaction failure leaves nothing partially written.
5. Race detector stays on.

## 4. Vitest rules

- `setActivePinia(createPinia())` in `beforeEach`.
- Barcode scanner simulation: dispatch `KeyboardEvent`s with ≤ 30 ms spacing then `Enter`; assert a slower burst is treated as typing.
- Mock `navigator.usb` / `window.print` for receipt output; stub `useApi` rather than `$fetch`.
- Existing suites: `tests/unit/posCart.spec.ts`, `auth.spec.ts`, `useBarcodeScanner.spec.ts`; IndexedDB queue is covered via the store tests.

## 5. Playwright rules

- Specs live in `frontend/tests/e2e/` (`auth`, `settings_rbac`, `crm_sales`, `inventory_sync`, `catalog_promotions`, `pos_checkout`). Reuse their `login` helper pattern.
- Use unique suffixed names per run (`createCustomer(page, Date.now())`) so reruns don't collide.
- Not yet covered (add when touching): sales invoicing/payments, procurement/GRN, accounting ledger, tax, reports, WhatsApp, support.

## 6. Definition of done for a feature

Unit tests for the logic + handler tests (incl. tenant and permission cases) + a Playwright path if UI changed + `go test -race ./...` and `npm run test:unit` green, with any `SKIP` called out + docs updated (`invostar-git-workflow`).

## 7. Check that new tests can fail

A test written after (or alongside) the code has never been seen red. For money, stock and tenant paths, temporarily break the behavior (skip the stock deduction, drop an `organization_id` filter), confirm the matching tests fail, then restore. Back up the files first and re-run the suite after restoring.

## 8. Running Playwright against an isolated stack (does not touch dev data or your dev server)

```bash
# 1. scratch DB with the full schema and seeds
createdb -h localhost invostar_e2e   # or psql -c "CREATE DATABASE invostar_e2e"
for f in backend/migrations/0*.up.sql; do psql -h localhost -d invostar_e2e -q -f $f; done
for f in backend/seeds/0{1,2,3}_*.sql; do psql -h localhost -d invostar_e2e -q -f $f; done
# 2. gateway on its own port, 3. Nuxt dev on its own port pointing at it
(cd backend && go build -o /tmp/inv-gateway ./cmd/gateway)
APP_ENV=development APP_PORT=8081 DATABASE_URL="postgres://localhost:5432/invostar_e2e?sslmode=disable" REDIS_HOST=localhost \
  JWT_SECRET=dev-secret-0123456789 JWT_REFRESH_SECRET=dev-refresh-0123456789 CORS_ALLOWED_ORIGINS=http://localhost:3100 /tmp/inv-gateway &
(cd frontend && NUXT_API_PROXY_TARGET=http://localhost:8081 npx nuxt dev --port 3100 &)
# 4. run
(cd frontend && PLAYWRIGHT_TEST_BASE_URL=http://localhost:3100 npx playwright test tests/e2e/pos_checkout.spec.ts)
```
Login: `admin@invostar.local` / `Invostar@2026` (seed 02). Stop the servers, drop the DB, and remove any extra git worktree afterwards.

Spec hygiene learned the hard way: wait for `networkidle` before typing into the login form (Nuxt dev hydration wipes early input); do not use `text=` / `button:has-text()` locators that also match hidden `v-show` modals (they are in the DOM); match real button labels (they drift: "Exact Cash", "Resume"); when a UI test passes, still verify the database rows it should have created. To know whether a failing test is yours, run the original spec against a `git worktree` of `HEAD` on another port.

