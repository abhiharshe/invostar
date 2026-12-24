---
name: invostar-database-pgx
description: >-
  Database engineering rules, SQL query patterns, and concurrency best practices
  for PostgreSQL 16+ using jackc/pgx/v5 in Go. Use when writing repositories,
  database migrations, transaction blocks, or concurrency locks in Invostar.
---

# Invostar Database & pgx/v5 Engineering Skill

Use this skill whenever authoring Go database repositories, running SQL queries, creating migrations, or managing connection pools.

---

## 1. Multi-Tenant Isolation Invariant

Every SQL query interacting with operational or master tenant data **must strictly parameterize `organization_id`**:

```go
// CORRECT: Enforces tenant isolation
const query = `
    SELECT id, sku, name, barcode, retail_price 
    FROM product_variants 
    WHERE organization_id = $1 AND barcode = $2 AND is_active = TRUE;
`
row := pool.QueryRow(ctx, query, orgID, barcode)

// DANGEROUS / FORBIDDEN: Lacks organization_id check!
const badQuery = `SELECT * FROM product_variants WHERE barcode = $1` // NEVER DO THIS
```

---

## 2. Financial Precision & Numeric Data Types

1. **In Go Structs:** Always use `decimal.Decimal` from `github.com/shopspring/decimal`.
   - Never use `float32`, `float64`, or native JavaScript numbers for monetary values or inventory quantities.
2. **In PostgreSQL Columns:**
   - Unit prices, costs, tax rates, UOM conversion factors, stock quantities: `NUMERIC(15, 4)`
   - Final invoice totals, payment amounts, and ledger journal lines: `NUMERIC(15, 2)`
   - Foreign exchange rates: `NUMERIC(15, 6)`
3. **Asserting Equality in Go:**
   - Use `valA.Equal(valB)` rather than `valA == valB`.

---

## 3. Transaction Management & Atomic Rollbacks

Multi-table operations (e.g. POS checkout creating order + decrementing stock + posting journal lines) must run inside a single atomic database transaction.

> **Illustrative only.** The repository objects below (`stockRepo`, `orderRepo`, `ledgerRepo`) do not exist; real handlers run SQL on `tx` directly inside `handler.go` (see `invostar-backend-module`). What matters is the shape: one `tx`, `defer tx.Rollback`, **every error checked** (existing handlers wrongly discard some with `_ =`), commit last. Never run a `tx.Exec` while a `tx.Query` `rows` cursor on that `tx` is still open: collect rows, close, then write.

```go
func (s *POSService) CompleteCheckout(ctx context.Context, orgID uuid.UUID, req CheckoutRequest) error {
    tx, err := s.pool.Begin(ctx)
    if err != nil {
        return fmt.Errorf("starting checkout transaction: %w", err)
    }
    defer tx.Rollback(ctx) // Safe: no-op if tx.Commit() succeeds

    // 1. Lock and decrement inventory row
    if err := s.stockRepo.DecrementWithLock(ctx, tx, orgID, req.WarehouseID, req.Items); err != nil {
        return fmt.Errorf("deducting stock: %w", err)
    }

    // 2. Insert POS Order and Items
    if err := s.orderRepo.CreateTx(ctx, tx, orgID, req); err != nil {
        return fmt.Errorf("recording pos order: %w", err)
    }

    // 3. Post Balanced Journal Entry
    if err := s.ledgerRepo.PostJournalTx(ctx, tx, orgID, req.JournalPayload); err != nil {
        return fmt.Errorf("posting ledger entry: %w", err)
    }

    return tx.Commit(ctx)
}
```

---

## 4. Concurrency & Row-Level Locking (`SELECT ... FOR UPDATE`)

To prevent race conditions during high-speed concurrent cashier checkouts or stock transfers, acquire an exclusive row-level lock before decrementing stock:

```sql
-- Step 1: Acquire exclusive row lock
SELECT quantity_on_hand, quantity_reserved 
FROM stock_levels 
WHERE organization_id = $1 AND warehouse_id = $2 AND variant_id = $3 
FOR UPDATE;

-- Step 2: Atomic update inside the same transaction
UPDATE stock_levels 
SET quantity_on_hand = quantity_on_hand - $4,
    updated_at = NOW() 
WHERE organization_id = $1 AND warehouse_id = $2 AND variant_id = $3;
```

---

## 5. Idempotent Migrations (`golang-migrate`)

All schema changes are tracked via paired SQL migration files in `backend/migrations/`:
- `0000XX_name.up.sql`: Adds tables, columns, indexes.
- `0000XX_name.down.sql`: Safely reverts changes (`DROP TABLE IF EXISTS ...`).

### Guidelines:
1. Always create foreign keys with explicit `ON DELETE` rules (`CASCADE`, `RESTRICT`, or `SET NULL`).
2. Add covering indexes for foreign keys and filter matrices used in reports (`WHERE organization_id = $1`).
3. Use `IF NOT EXISTS` for extensions, tables, and types.

