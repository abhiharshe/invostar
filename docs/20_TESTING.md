# 🧪 Invostar — Quality Assurance & Testing Strategy

This document outlines the testing methodology, automated test suites, tooling, and quality gates for the **Invostar** platform.

---

## 1. Testing Pyramid & Quality Gates

Given that Invostar manages financial ledgers, inventory assets, and checkout transactions, test coverage must be most rigorous on core business calculations.

```
       / \
      / E2E \         Playwright (Cashier checkout flow, barcode scan, print trigger)
     /-------\
    /  Integ  \       Go Database Tests (PostgreSQL transactions, locks, RLS)
   /-----------\
  /    Unit     \     Go Unit Tests (Ledger balance, Tax math) + Vitest (Pinia, Composables)
 /---------------\
```

### Coverage Minimums
| Domain | Coverage Target | Critical Invariant |
| :--- | :--- | :--- |
| **Accounting Ledger** | $\mathbf{\ge 95\%}$ | Every journal entry has $\sum \text{Debit} \equiv \sum \text{Credit}$ |
| **Tax Engine** | $\mathbf{\ge 95\%}$ | Exact 2-decimal rounded tax matches expected split |
| **Inventory Stock Ledger** | $\mathbf{\ge 90\%}$ | No negative stock under concurrent transactions |
| **POS Checkout Service** | $\mathbf{\ge 90\%}$ | Multi-tender sum $\equiv$ Order Total Due |
| **Frontend POS Store** | $\mathbf{\ge 85\%}$ | Cart line item math, park/recall accuracy |

---

## 2. Go Backend Testing

### 2.1 Table-Driven Unit Tests
All core algorithms (tax computation, currency rounding, barcode check-digit verification) use Go's standard table-driven test pattern:

```go
// Example: internal/service/tax_calculator_test.go
func TestCalculateTax_InclusiveAndExclusive(t *testing.T) {
    tests := []struct {
        name         string
        unitPrice    decimal.Decimal
        quantity     decimal.Decimal
        taxRate      decimal.Decimal
        isInclusive  bool
        expectedBase decimal.Decimal
        expectedTax  decimal.Decimal
    }{
        {
            name:         "Standard 10% Exclusive",
            unitPrice:    decimal.NewFromFloat(100.00),
            quantity:     decimal.NewFromFloat(2.0),
            taxRate:      decimal.NewFromFloat(10.0),
            isInclusive:  false,
            expectedBase: decimal.NewFromFloat(200.00),
            expectedTax:  decimal.NewFromFloat(20.00),
        },
        {
            name:         "Retail 10% Inclusive",
            unitPrice:    decimal.NewFromFloat(110.00),
            quantity:     decimal.NewFromFloat(1.0),
            taxRate:      decimal.NewFromFloat(10.0),
            isInclusive:  true,
            expectedBase: decimal.NewFromFloat(100.00),
            expectedTax:  decimal.NewFromFloat(10.00),
        },
    }

    for _, tt := range tests {
        t.Run(tt.name, func(t *testing.T) {
            calc := NewTaxCalculator()
            base, tax, err := calc.Compute(tt.unitPrice, tt.quantity, tt.taxRate, tt.isInclusive)
            require.NoError(t, err)
            assert.True(t, base.Equal(tt.expectedBase), "Base mismatch: got %v, want %v", base, tt.expectedBase)
            assert.True(t, tax.Equal(tt.expectedTax), "Tax mismatch: got %v, want %v", tax, tt.expectedTax)
        })
    }
}
```

### 2.2 Transactional Integration Tests (PostgreSQL)
Integration tests verify repository operations, foreign key constraints, and transactional rollbacks against a dedicated test PostgreSQL instance:
1. Each test suite runs in an isolated transaction that rolls back at completion:
   ```go
   func WithTx(t *testing.T, pool *pgxpool.Pool, fn func(tx pgx.Tx)) {
       tx, err := pool.Begin(context.Background())
       require.NoError(t, err)
       defer tx.Rollback(context.Background())
       fn(tx)
   }
   ```
2. **Concurrency Verification:** Multiple goroutines simulate simultaneous checkouts on an item with limited stock to confirm that `SELECT ... FOR UPDATE` prevents overselling.

---

## 3. Frontend Testing (Vitest & Vue Test Utils)

### 3.1 Composable Unit Tests
Tests in `frontend/tests/unit/`:
- `useBarcodeScanner.spec.ts`: Simulates rapid keystroke arrival ($<40\text{ms}$) vs normal typing to verify burst detection and buffer dispatch.
- `posCart.spec.ts`: Tests cart line item addition, quantity updates, line discount application, and ticket parking/restoration.

```typescript
// Example: frontend/tests/unit/posCart.spec.ts
import { setActivePinia, createPinia } from 'pinia';
import { usePosCartStore } from '~/stores/posCart';
import { describe, beforeEach, it, expect } from 'vitest';

describe('POS Cart Store', () => {
  beforeEach(() => {
    setActivePinia(createPinia());
  });

  it('increments quantity when existing item is added', () => {
    const cart = usePosCartStore();
    cart.addItem({ id: 'item-1', name: 'Coffee', price: 3.50, sku: 'COF-01' });
    cart.addItem({ id: 'item-1', name: 'Coffee', price: 3.50, sku: 'COF-01' });
    
    expect(cart.items.length).toBe(1);
    expect(cart.items[0].quantity).toBe(2);
    expect(cart.subtotal).toBe(7.00);
  });

  it('parks and restores tickets without data loss', () => {
    const cart = usePosCartStore();
    cart.addItem({ id: 'item-1', name: 'Coffee', price: 3.50, sku: 'COF-01' });
    const parkedId = cart.parkCurrentCart();
    
    expect(cart.items.length).toBe(0);
    expect(cart.parkedCarts.length).toBe(1);
    
    cart.resumeCart(parkedId);
    expect(cart.items.length).toBe(1);
    expect(cart.items[0].sku).toBe('COF-01');
  });
});
```

---

## 4. End-to-End (E2E) Testing with Playwright

Playwright tests run in headless Chromium/Firefox/WebKit to validate complete real-world cashier and admin journeys:

1. **Test Suite: `auth.spec.ts` (Group 1: Authentication & User Profile Security):**
   - Unauthenticated route guard and login redirection (`/` -> `/login`).
   - Staff Email vs Cashier PIN authentication modes.
   - Credentials validation and inline error alerts.
   - Password reset flow with NIST password strength score evaluation.
   - User profile update and session logout.

2. **Test Suite: `crm_sales.spec.ts` (Group 3: CRM & B2B Commercial Sales):**
   - Customer Directory Hub, KPI summary metrics, and account segmentation filters.
   - Creation of B2B corporate customers with Tax ID, Net 30 payment terms, and credit limits.
   - Drawer-based customer profile modification (credit limit and billing/shipping addresses).
   - Commercial Quotations authoring with line item math and validity periods.
   - Quotation status lifecycle transitions (`draft` -> `sent` -> `accepted`).
   - Conversion of accepted Quotations directly into Commercial Tax Invoices with balance tracking.

3. **Test Suite: `pos-checkout.spec.ts`:**
   - Cashier logs in and enters opening float (\$100).
   - Simulates hardware scanner typing `890103001245` followed by `Enter`.
   - Verifies item tile appears in ticket with correct price and tax.
   - Presses `F9` to trigger Payment Modal.
   - Selects "Cash" tender, clicks "\$50" button.
   - Verifies change amount calculated correctly.
   - Submits checkout and verifies print trigger payload received.
   - Confirms cart resets to empty state for next customer.

4. **Test Suite: `stock-transfer.spec.ts`:**
   - Admin creates a stock transfer order from Warehouse A to Warehouse B.
   - Verifies Warehouse A's quantity on hand decrements and "In-Transit" increments.
   - Simulates receiving in Warehouse B and verifies stock levels update across both locations.

---

## 5. Performance & Load Testing (k6)

To ensure the POS never lags during peak holiday sales:
- **Benchmark:** 200 concurrent cashier checkout transactions per second across 50 simulated stores.
- **Latency SLO:**
  - $p_{95} \le 150\text{ms}$ for POS checkout endpoint.
  - $p_{99} \le 300\text{ms}$.
  - $0\%$ database deadlocks or unhandled transaction rollback errors.

---

## 6. Commands to Run Test Suites

```bash
# Run all Go backend unit and integration tests
make test-backend

# Run Go tests with race detector and coverage
make test-backend-coverage

# Run Frontend unit tests (Vitest)
make test-frontend

# Run End-to-End browser tests (Playwright)
make test-e2e
```

