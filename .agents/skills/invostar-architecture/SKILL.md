---
name: invostar-architecture
description: >-
  Architectural guidelines and engineering patterns for the Invostar project.
  Use when creating or refactoring Go backend services, Nuxt.js 3 frontend components,
  enforcing multi-tenant data boundaries, or applying the Invostar design system (#766a7a).
---

# Invostar Architecture & Design Guidelines

This skill guides AI agents in implementing features, services, and UI within the **Invostar** project.

---

## 1. Brand Tokens & Design System Constraints

When authoring Vue components, Tailwind CSS classes, or UI templates, you **must** use the Invostar design tokens:

- **Primary Brand Color:** `#766a7a` (Invostar Plum / Slate Mauve). In Tailwind: `bg-[#766a7a]`, `text-[#766a7a]`, `border-[#766a7a]`.
- **Primary Hover:** `#5f5462` (`hover:bg-[#5f5462]`).
- **Primary Surface / Tint:** `#f3f0f5` (Use for selected table rows, active tab pills, badge backgrounds).
- **Text On Primary:** `#ffffff` (`text-white`).
- **Canvas / Background:** `#ffffff` for primary content cards, `#f8f9fa` for sidebars and background panels.
- **Typography:** `#0f172a` for primary text and headings; `#64748b` for secondary labels, SKUs, and breadcrumbs.
- **Dividers & Outlines:** `#e2e8f0`.

---

## 2. Go Backend: Clean Architecture Rules

Dependencies must strictly point **inwards**:

```
Transport (HTTP / WS)
    ↓
Service / Use Case (Business Logic & Transactions)
    ↓
Domain & Ports (Pure Go Interfaces & Entities)
    ↑
Repository (PostgreSQL Implementation with pgx)
```

### Guidelines for Go Code:
1. **Domain Layer (`internal/domain/`):**
   - Pure Go structs without database tags or HTTP dependencies.
   - Domain errors (`ErrNotFound`, `ErrInsufficientStock`, `ErrInvalidPayment`).
2. **Ports Layer (`internal/ports/`):**
   - Define interfaces for repositories and external services (e.g., `ProductRepository`, `StockRepository`, `ReceiptPrinter`).
3. **Service Layer (`internal/service/`):**
   - Coordinates use cases, manages database transactions (`txManager.WithTx(ctx, ...)`), and enforces tenant scoping.
4. **Repository Layer (`internal/repository/postgres/`):**
   - Implements ports interfaces using `pgxpool`.
   - **Crucial:** Always include `WHERE organization_id = $1` in all SELECT, UPDATE, and DELETE queries.
5. **No Panics:** Return explicit errors wrapped with context: `fmt.Errorf("fetching stock balance: %w", err)`.
6. **Financial Precision:** Use `shopspring/decimal` for money and inventory quantities. Never use `float64`.

---

## 3. Nuxt 3 Frontend Guidelines

1. **Composition API & Script Setup:**
   - Every `.vue` file must use `<script setup lang="ts">`.
   - Explicitly type all props, emits, and composable returns.
2. **Composables Pattern:**
   - Put reusable hardware or API logic in `frontend/composables/` (e.g. `useApi.ts`, `useBarcodeScanner.ts`, `useReceiptPrinter.ts`).
3. **State Management with Pinia:**
   - Group state into domain stores: `posCart`, `auth`, `register`, `settings`.
   - Keep actions focused and reactive.
4. **Accessibility & Cashier Ergonomics:**
   - Ensure POS components can be operated entirely via keyboard shortcuts.
   - Maintain visible focus rings and distinct active states.

