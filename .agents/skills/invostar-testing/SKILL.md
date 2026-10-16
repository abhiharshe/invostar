---
name: invostar-testing
description: >-
  Testing guidelines, execution commands, and verification procedures for the Invostar
  monorepo. Use when writing Go unit/integration tests, Vitest composable tests,
  or Playwright E2E cashier flows.
---

# Invostar Testing & Verification Skill

Use this skill when authoring tests, verifying bug fixes, asserting database consistency, or checking test coverage in Invostar.

---

## 1. Test Command Runbook

Run these commands from the workspace root:

```bash
# Run all Go backend unit and integration tests
cd backend && go test -v -race ./...

# Run a specific Go test package
cd backend && go test -v ./internal/service -run TestCalculateTax

# Run Frontend unit and store tests (Vitest)
cd frontend && pnpm test:unit

# Run Playwright End-to-End tests
cd frontend && pnpm test:e2e
```

---

## 2. Go Backend Testing Rules

1. **Table-Driven Tests:** All calculation services (Tax, POS Cart, Currency, Pricing tiers) must use table-driven tests testing:
   - Happy paths (standard flat rates, multi-item checkouts).
   - Edge cases (0% tax, zero quantity, 100% discount, minimum selling price guardrails).
   - Boundary rounding cases (\$0.005 rounds to \$0.01 under Half-Up).
2. **Transactional Database Rollbacks:**
   - In integration tests, wrap test fixtures inside `tx, _ := pool.Begin(...)` and defer `tx.Rollback(...)` so tests never pollute the database.
3. **Asserting Decimal Equality:**
   - Never use `assert.Equal(t, a, b)` on decimal objects; use `assert.True(t, a.Equal(b))`.

---

## 3. Nuxt 3 & Vitest Store Testing Rules

1. **Pinia Store Isolation:**
   - In `beforeEach`, always execute:
     ```typescript
     setActivePinia(createPinia());
     ```
2. **Simulating Barcode Scanners in Vitest:**
   - Dispatch `KeyboardEvent` with rapid `timeStamp` increments ($\le 30\text{ms}$) followed by `Enter` to test scanner burst detection.
3. **Mocking Hardware Outputs:**
   - Mock `window.navigator.usb` and `window.print` to assert correct ESC/POS byte buffers or print triggers without physical hardware.

