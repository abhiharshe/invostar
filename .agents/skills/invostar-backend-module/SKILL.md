---
name: invostar-backend-module
description: >-
  Step-by-step recipe for adding or changing a Go backend endpoint or domain in Invostar:
  handler skeleton, route wiring and middleware, tenant-scoped SQL, response envelope, transactions,
  migrations and the pitfalls found in existing handlers. Use for any backend feature work.
---

# Invostar Backend Module Recipe

Companion to `invostar-architecture` (what the system is), `invostar-database-pgx` (SQL rules) and `invostar-rbac` (permissions). This skill is the "how do I add an endpoint" checklist, derived from the existing handlers (`promotions`, `catalog`, `billing`, `pos`).

## 1. Shape of a domain package

`backend/internal/<domain>/handler.go`:

```go
type Handler struct {
    db             *pgxpool.Pool
    authMiddleware func(http.Handler) http.Handler
}

func NewHandler(db *pgxpool.Pool, authMiddleware ...func(http.Handler) http.Handler) *Handler { … }

func (h *Handler) Routes() http.Handler {
    r := chi.NewRouter()
    r.Use(h.authMiddleware)                       // always; see §2
    r.Get("/", h.List)
    r.With(rbac.RequirePermission("domain:resource:create")).Post("/", h.Create)
    …
    return r
}
```

Mounted in `cmd/gateway/main.go`: `r.Mount("/api/v1/<domain>", xHandler.Routes())`, passing `authHandler.AuthMiddleware`. A new domain = new package + one `NewHandler`/`Mount` pair there.

## 2. Handler checklist (every endpoint)

1. **Identity first.** `orgID, err := authctx.RequireOrganizationID(ctx)` → 401 on error. Use `authctx.FromContext` for user/branch/permissions. Never read `organization_id` from the body, query string or a header.
2. **Permission.** Every mutating route and every sensitive read has `rbac.RequirePermission(...)` in `Routes()` (§ `invostar-rbac`). Do not rely on `v-can` alone.
3. **Decode + validate.** `json.NewDecoder(r.Body).Decode(&req)`; on bad JSON → `response.Error(w, 400, "INVALID_JSON", …)`; on field problems → `response.ValidationError(w, map[string]string{…})`. Decimal fields as `decimal.Decimal`; reject negatives where meaningless.
4. **Context with timeout** for DB work (`context.WithTimeout(r.Context(), 5*time.Second)`; longer for reports/imports).
5. **SQL:** parameterized only (`$1…`), `organization_id = $1` on every table touched, including joined tables and subqueries, and on `UPDATE`/`DELETE`. For dynamic filters build `AND col = $N` with an incrementing index (see `promotions.ListPromotions`); never concatenate user input.
6. **Writes:** `tx, err := h.db.Begin(ctx)`; `defer tx.Rollback(ctx)`; do all related writes (document + lines + stock + journal); `tx.Commit(ctx)` last. Lock rows you will read-modify-write with `SELECT … FOR UPDATE` (stock levels, invoice/bill balances).
7. **Not found / cross-tenant:** return 404 when `WHERE id=$1 AND organization_id=$2` finds nothing; never 403 or 200 with another org's data.
8. **Respond with the envelope:** `response.JSON(w, status, data)`, `response.JSONWithMeta(w, 200, rows, &response.Meta{Page, PerPage, Total, TotalPages})` for lists, `response.Error(w, status, "CODE", "message")`. Lists support `page`, `per_page`, `search`, and domain filters; cap `per_page`.
9. **Audit** sensitive actions (voids, price overrides, role changes, period locks) into `audit_logs`.
10. **Log** with `slog` + correlation ID; return a safe message to the client.

## 3. Pitfalls in existing code: do not copy

- `if h.db != nil { real } else { mock map }` branches and `seedMock*` data. New code requires a DB.
- `_ = tx.QueryRow(...).Scan(...)` / `_, _ = tx.Exec(...)` inside transactions (stock decrement in `pos/handler.go`; many `_ = h.db.QueryRow` defaults). Journal posting has been fixed to use `accounting.PostSaleTx`/`PostSettlementTx`; do the same for any new money path. Check every error; a failed stock update or missing account must roll back the whole transaction.
- `response.Error(..., fmt.Sprintf("…: %v", err))` echoing raw DB errors to clients. Log the error, send a generic message (constraint violations → 409 with a friendly code).
- Stock decrement in `pos/handler.go` (verified): `UPDATE stock_levels … WHERE variant_id=$2 AND organization_id=$3` with no `warehouse_id`, no `FOR UPDATE`/availability check, and the error discarded. It can hit every warehouse's row for that variant and allow negative stock. Always key on `(organization_id, warehouse_id, variant_id)`, lock, check availability (honour the negative-stock setting), and check the error.
- Running `tx.Exec` while a `tx.Query` `rows` cursor is still open on the same transaction (composite/BOM explosion in `pos/handler.go`). pgx returns "conn busy", and because the error is discarded the component stock is likely never deducted. Read all rows into a slice, `rows.Close()`, then execute writes.
- `decimal.NewFromFloat(...)` for real values; use `decimal.NewFromString` or decode into `decimal.Decimal`.
- `COUNT(*)+1` for document/journal numbers (races). Use `accounting.NextDocumentSequenceTx` (per-org per-type row in `document_counters`); billing and journals already do. Other modules (procurement, pos, inventory) may still use `COUNT(*)`.

## 4. Migrations and seeds

- Next migration is `backend/migrations/000008_<name>.{up,down}.sql` (check the highest existing number first; `make migrate-create name=…`). Both files, `IF NOT EXISTS` / `IF EXISTS`, explicit `ON DELETE`, index every FK and every `organization_id`-led filter. New business table ⇒ `organization_id UUID NOT NULL REFERENCES organizations(id)`.
- New permission ⇒ add to `seeds/01_system_seed.sql` (and decide which system roles get it). New default accounts/settings ⇒ every place that seeds them (the chart of accounts has one source, `accounting.StandardChart`; see `invostar-accounting-ledger`).
- Never edit an applied migration; add a new one.

## 5. Cross-domain effects (the "money paths")

POS checkout, B2B invoice/payment, GRN receive, stock adjustment/transfer, return/credit note each must, in **one transaction**: write the document, move stock (ledger row in `stock_ledger_entries` + `stock_levels` change, in base UOM via `domain/uom`), post the journal (`invostar-accounting-ledger`), and respect the fiscal-period lock. If you add a new money path, give it all four or state explicitly which are intentionally absent.

## 6. Done checklist

Tenant filter ✔ · permission ✔ · tx + locks ✔ · errors checked ✔ · decimals ✔ · migration pair ✔ · permission seed ✔ · tests (success, validation, cross-tenant 404, 403) ✔ · docs/TASKS/PROJECT_STATE updated ✔ (`invostar-testing`, `invostar-git-workflow`).
- **POS (`internal/pos`) is now the reference for a transactional money path**, in `sessions_db.go` / `orders_db.go`: sessions and orders persist to `pos_sessions`, `pos_orders`, `pos_order_items`, `pos_order_payments`, `pos_safe_drops`; branch and warehouse come from the register (never the client); stock is deducted in stable variant order with `FOR UPDATE`, a `stock_ledger_entries` row per deduction, and `pos.prevent_negative_stock` honoured (register > branch > org, default prevent); composites explode into components; services skip stock; the journal posts via `accounting.PostSaleTx`; `sync_id` makes checkout idempotent (advisory lock + `pos_offline_sync_logs`); offline sync accepts and flags overdrafts. Client-facing failures are `apiError`s returned from the transaction function so everything rolls back. The in-memory mock branch still exists when `h.db == nil` (old unit tests); do not extend it.
- Still open in POS: `GET /orders` list and returns/refunds (TASKS 8.2); card/QR tenders still debit the cash account (no per-tender account split); COGS/inventory journal lines are not posted; RBAC is only on the session mutations (`pos:session:*`), not on checkout, sync or reads.
