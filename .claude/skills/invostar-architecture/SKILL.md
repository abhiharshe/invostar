---
name: invostar-architecture
description: >-
  Architecture map and engineering rules for Invostar: the real Go modular-monolith layout
  (cmd/gateway + internal/<domain>), multi-tenant boundaries, and Nuxt 3 conventions.
  Use when adding or refactoring backend domains, wiring routes, or deciding where code belongs.
---

# Invostar Architecture Skill

Read AGENTS.md first for non-negotiables. This skill describes **what the code actually is today** and the rules for extending it. For handler/route/SQL recipes see `invostar-backend-module`; for permissions see `invostar-rbac`.

---

## 1. What the system really is (verified against the code)

- **Modular monolith, not microservices.** `backend/cmd/gateway/main.go` constructs every domain handler in one process and mounts it under `/api/v1/<domain>`. `docs/03` and AGENTS.md describe gRPC/message-bus microservices; that is the *aspiration*, not the current code. `cmd/auth-service` is unused. Do **not** introduce gRPC, RabbitMQ/NATS or new `cmd/*` services unless the user asks. (Open decision: PROJECT_STATE.md §8.1.)
- Go module `github.com/invostar/invostar`, `go 1.26`. Router: `chi`. DB: `pgxpool` directly.
- Domains under `backend/internal/`: `accounting auth billing catalog crm domain/uom inventory onboarding pos procurement promotions reports settings support tax whatsapp`.
- Shared libs under `backend/pkg/`: `authctx cache database decimal jwt logger password ratelimit rbac response`.
- Migrations: `backend/migrations/0000NN_name.{up,down}.sql`. Seeds: `backend/seeds/0{1,2,3}_*.sql` plus `internal/onboarding/handler.go` (which also seeds data; the default chart of accounts is defined once in `internal/accounting/chart.go`, see `invostar-accounting-ledger`).

## 2. Layering: follow the existing shape, move toward the clean one

Today most domains are `handler.go` (HTTP + SQL together). A few have an extracted piece (`accounting/service.go`, `promotions/engine.go`, `catalog/groups.go`, `domain/uom`).

When adding code:
1. **Pure business math/rules → its own file or package with no HTTP/SQL** (like `promotions/engine.go`, `domain/uom`). This is where table-driven unit tests live.
2. **HTTP + SQL stays in `handler.go`** for the domain unless the file is already huge; then split by sub-resource (`groups.go`, `import.go` is the precedent), not by technical layer.
3. Do **not** create `internal/ports`, `internal/service`, `internal/repository` trees on your own. That layout is not used anywhere; introducing it for one feature fragments the codebase. Propose it to the user as a refactor instead.
4. Cross-domain effects (e.g. POS sale posts a journal and decrements stock) happen **inside one DB transaction** in the originating handler. Do not call another domain's HTTP endpoint.

## 3. Invariants (all enforced in review)

- Every business query filters `organization_id = $n` (taken from `authctx`, never from the request body/query).
- Money and quantities are `decimal.Decimal` in Go and `NUMERIC` in SQL. No `float64`, no JS `Number` math on money. (Known existing violations: see PROJECT_STATE.md; do not copy them. `decimal.NewFromFloat` on literals is a smell.)
- Errors wrapped with context (`fmt.Errorf("doing x: %w", err)`); no `_ =` discarding errors from `tx.Exec`/`tx.QueryRow` inside a transaction. A swallowed error inside a financial transaction produces a committed order with a missing journal.
- Logging via `log/slog` with the correlation ID.
- No `mock*` maps or `seedMock*` fallbacks in new code. Persistence is Postgres. (Several handlers still carry legacy mock fallbacks; do not extend them.)

## 4. Frontend map

Nuxt 3, `<script setup lang="ts">`, Pinia, Tailwind v4. Existing pieces to reuse before writing new ones:
- `composables/`: `useApi`, `usePermissions`, `useKeybindings`, `useBarcodeScanner`, `useSidebar`.
- `stores/`: only `auth.ts` and `posCart.ts` exist today (AGENTS.md lists more; PROJECT_STATE.md §8.3 tracks that decision).
- `components/common/Base*.vue` atoms (see `invostar-frontend-ui`).
- Network calls only through `useApi`. Layouts: use `default`; do not add per-section sidebars.

## 5. Before you finish any change

1. Tenant filter on every new query? Permission middleware on every mutating route?
2. Money as decimal end to end?
3. New table/column needs a migration pair; new permission needs a seed row (`invostar-rbac`).
4. Tests added (`invostar-testing`), and TASKS.md / PROJECT_STATE.md / `docs/` updated (`invostar-git-workflow`).
