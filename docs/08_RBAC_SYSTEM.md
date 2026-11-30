# 🛡️ Invostar — Dynamic Role-Based Access Control (RBAC) Specification

This document details the architecture, relational schema, permission hierarchy, and enforcement mechanisms for the **Dynamic RBAC System** in Invostar.

---

## 1. System Vision & Dynamic Philosophy

In modern multi-store and enterprise retail, static hardcoded roles (`admin`, `cashier`) fail to accommodate real-world business structures.

Invostar implements **Dynamic RBAC**:
1. **Dynamic Roles:** Organizations can create, modify, clone, and delete custom roles at runtime (e.g., `"Senior Cashier"`, `"Night Warehouse Lead"`, `"Assistant Store Manager"`, `"Support Lead"`).
2. **Granular Permission Registry:** Permissions are fine-grained strings formatted as `<domain>:<resource>:<action>`.
3. **Multi-Scope Hierarchy:** A single user can hold different roles across different locations (e.g., a user is a *Store Manager* in Branch A, but only a *Cashier* in Branch B, or an *Auditor* organization-wide).
4. **Immediate Invalidation:** When a role's permissions are modified, token claims and cache layers are updated or invalidated instantly without requiring user re-login.

---

## 2. Permission Taxonomy & Registry

Permissions are defined in a structured hierarchy:

```
<domain>:<resource>:<action>
```

### Comprehensive Permission Matrix:

| Domain | Resource | Permission Code | Description |
| :--- | :--- | :--- | :--- |
| **POS** | Cart | `pos:cart:view` | Access the POS billing screen |
| | | `pos:cart:discount` | Apply line-item or cart-level discounts |
| | | `pos:cart:price_override` | Override standard selling price (Manager authorization) |
| | | `pos:cart:void` | Void items or cancel active transactions |
| | | `pos:cart:park` | Park and recall customer orders |
| | Session | `pos:session:open` | Open register and enter opening cash float |
| | | `pos:session:close` | Perform end-of-day Z-Report reconciliation |
| | | `pos:session:safe_drop` | Perform mid-shift cash drops to safe |
| **Catalog** | Products | `catalog:product:view` | View product lists and pricing |
| | | `catalog:product:create` | Add new products and variants |
| | | `catalog:product:edit` | Edit descriptions, categories, and barcodes |
| | | `catalog:product:delete` | Archive or delete products |
| | Pricing | `catalog:price:view_cost` | View confidential item cost price and margins |
| | | `catalog:price:edit` | Update retail and wholesale price tiers |
| **Inventory** | Stock | `inventory:stock:view` | View warehouse stock on hand |
| | Transfers | `inventory:transfer:create` | Request stock transfer between warehouses |
| | | `inventory:transfer:approve`| Authorize dispatch of in-transit transfer |
| | | `inventory:transfer:receive`| Confirm receipt and report discrepancy |
| | Adjustments | `inventory:adjust:create` | Create shrinkage, damage, or audit adjustment |
| **Invoicing** | Invoices | `invoicing:invoice:create` | Generate B2B tax invoices |
| | | `invoicing:invoice:approve`| Finalize and issue invoices |
| | | `invoicing:credit_note:create` | Issue sales return credit notes |
| **Accounting** | Ledger | `accounting:journal:view` | Inspect general ledger entries |
| | | `accounting:journal:post` | Create manual adjusting journal entries |
| | Reports | `accounting:report:financial`| View P&L, Balance Sheet, and Trial Balance |
| **Collaboration**| Chat | `chat:channel:create` | Create new department/store chat channels |
| | | `chat:broadcast:send` | Send urgent broadcast announcements |
| | Tickets | `tickets:ticket:view` | Access support tickets |
| | | `tickets:ticket:manage` | Assign, prioritize, and close support tickets |
| **WhatsApp** | Messages | `whatsapp:message:send` | Dispatch manual WhatsApp messages or invoices |
| | Templates | `whatsapp:template:manage` | Configure Meta WhatsApp HSM templates |
| **RBAC** | Roles | `rbac:role:manage` | Create, edit, and assign roles and permissions |

> **Source of truth:** the code registry `backend/pkg/rbac/permissions.go` (`Registry`, 76 keys), mirrored in `backend/seeds/01_system_seed.sql` and migration `000011_permission_registry`; unit tests fail if they drift. The matrix above is the original subset: the registry also defines procurement, CRM, tax, reports, settings, audit, chat, promotions and further accounting/inventory/invoicing/POS keys (`pos:order:view`, `pos:order:create`, `accounting:period:lock`, ...). Two keys were renamed to the standard three-part form: `promotions:manage` -> `promotions:promotion:manage`, `invoicing:credit_note` -> `invoicing:credit_note:create`.

---

## 3. Database Schema Blueprint

```mermaid
erDiagram
    ORGANIZATIONS ||--o{ ROLES : defines
    PERMISSIONS ||--o{ ROLE_PERMISSIONS : contains
    ROLES ||--o{ ROLE_PERMISSIONS : assigned_to
    USERS ||--o{ USER_ROLES : has
    ROLES ||--o{ USER_ROLES : grants
    BRANCHES ||--o{ USER_ROLES : scopes
```

```sql
-- System-wide master permission registry (immutable seeds)
CREATE TABLE permissions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code VARCHAR(100) NOT NULL UNIQUE,       -- e.g. 'pos:cart:discount'
    domain VARCHAR(50) NOT NULL,              -- e.g. 'pos'
    resource VARCHAR(50) NOT NULL,            -- e.g. 'cart'
    action VARCHAR(50) NOT NULL,              -- e.g. 'discount'
    name VARCHAR(255) NOT NULL,
    description TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Dynamically defined roles per organization
CREATE TABLE roles (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    name VARCHAR(100) NOT NULL,               -- e.g. 'Floor Supervisor'
    description TEXT,
    is_system BOOLEAN NOT NULL DEFAULT FALSE, -- Protect default roles from deletion
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(organization_id, name)
);

-- Role-to-Permission mapping
CREATE TABLE role_permissions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    role_id UUID NOT NULL REFERENCES roles(id) ON DELETE CASCADE,
    permission_id UUID NOT NULL REFERENCES permissions(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(role_id, permission_id)
);

-- User assignment with multi-branch scoping
CREATE TABLE user_roles (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    role_id UUID NOT NULL REFERENCES roles(id) ON DELETE CASCADE,
    branch_id UUID REFERENCES branches(id) ON DELETE CASCADE, -- NULL means Organization-wide!
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(organization_id, user_id, role_id, branch_id)
);
```

---

## 4. Enforcement Architecture

### 4.1 Backend Enforcement (Go API Gateway & Microservices)
1. **Context Extraction:** Upon validating the JWT, the API Gateway or auth middleware queries Redis for the active user's permissions:
   - Key: `rbac:perms:{organization_id}:{user_id}:{branch_id}`
   - Value: Compressed Bitset or JSON array of permission codes.
2. **Route Middleware:**
   ```go
   // Example in Go router
   r.With(rbac.RequirePermission("pos:cart:discount")).Post("/api/v1/pos/cart/discount", h.ApplyDiscount)
   r.With(rbac.RequirePermission("accounting:journal:post")).Post("/api/v1/accounting/journals", h.PostJournal)
   ```
3. **Manager Override Flow (Step-Up Authorization):**
   - If a cashier attempts an action without permission (e.g., a discount $>10\%$ or line void), the POS screen displays a **"Manager Authorization Required"** prompt.
   - A manager enters their PIN or swipes their card.
   - A short-lived step-up token ($5\text{ minute TTL}$) authorizes the single action and logs an audit trail.

---

### 4.2 Frontend Enforcement (Nuxt 3)

1. **Pinia Store (`stores/permissions.ts`):**
   ```typescript
   export const usePermissionsStore = defineStore('permissions', () => {
     const permissions = ref<Set<string>>(new Set());

     const has = (perm: string): boolean => {
       return permissions.value.has(perm) || permissions.value.has('*');
     };

     return { permissions, has };
   });
   ```

2. **Custom Vue Directive (`v-can`):**
   ```vue
   <!-- frontend/plugins/v-can.ts -->
   <button v-can="'pos:cart:price_override'" class="btn-warning">
     Override Price
   </button>
   ```

3. **Page Route Middleware:**
   ```typescript
   // pages/accounting/ledger.vue
   definePageMeta({
     middleware: ['auth', 'require-permission'],
     permission: 'accounting:journal:view'
   });
   ```

---

## 5. Audit Logging for Permission Changes

Any creation of a role, modification of permissions, or assignment of a role to a user writes an immutable record to `audit_logs`:
- Timestamp, Actor User ID, Target Role/User ID, Previous Permissions, New Permissions, IP Address.

---

## 6. Settings & RBAC REST API Reference

> **Note (2026-11-30):** the permission codes in this table are the original design and several are **not** in the registry (for example `settings:system:manage`, `users:role:manage`, `system:audit:view`, `accounting:fiscal:manage`, `pos:register:manage`, `catalog:uom:manage`). The settings routes are not yet protected server-side; when they are (Task 9.8), they will use the registry keys (`settings:general:manage`, `rbac:role:manage`, `rbac:user:manage`, `audit:log:view`, `accounting:fiscal_year:manage`, `settings:register:manage`, `settings:uom:manage`, ...) and this table will be updated to match.

All routes are mounted under `/api/v1/settings` and require authenticated session context:

| Endpoint | Method | Permission Required | Description |
| :--- | :---: | :--- | :--- |
| `/api/v1/settings/organization` | `GET` | `settings:system:view` | Fetch active organization legal profile, tax ID, and timezone |
| `/api/v1/settings/organization` | `PUT` | `settings:system:manage` | Update organization trade details and tax settings |
| `/api/v1/settings/branches` | `GET`, `POST` | `settings:branch:view`, `settings:branch:manage` | List branches or register new store outlet |
| `/api/v1/settings/branches/{id}` | `PUT`, `DELETE` | `settings:branch:manage` | Update or soft-deactivate store branch |
| `/api/v1/settings/warehouses` | `GET`, `POST` | `inventory:stock:view`, `settings:branch:manage` | List warehouses or provision new stock facility |
| `/api/v1/settings/warehouses/{id}` | `PUT`, `DELETE` | `settings:branch:manage` | Update or soft-deactivate warehouse |
| `/api/v1/settings/registers` | `GET`, `POST` | `pos:register:view`, `pos:register:manage` | List POS terminals with ESC/POS printer profiles |
| `/api/v1/settings/registers/{id}` | `PUT`, `DELETE` | `pos:register:manage` | Update POS hardware settings or deactivate register |
| `/api/v1/settings/roles` | `GET`, `POST` | `users:role:view`, `users:role:manage` | List custom roles or build dynamic role with permission matrix |
| `/api/v1/settings/roles/{id}` | `PUT`, `DELETE` | `users:role:manage` | Modify permissions on role or delete non-system role |
| `/api/v1/settings/permissions` | `GET` | `users:role:view` | Return domain-grouped permission catalog for matrix selector |
| `/api/v1/settings/users` | `GET`, `POST` | `users:staff:view`, `users:staff:manage` | List staff accounts or onboard new user with branch & role assignment |
| `/api/v1/settings/users/{id}` | `PUT`, `DELETE` | `users:staff:manage` | Update user roles/branches or revoke system access |
| `/api/v1/settings/uoms` | `GET`, `POST` | `catalog:uom:view`, `catalog:uom:manage` | List units of measure or create conversion ratios |
| `/api/v1/settings/fiscal-years` | `GET`, `POST` | `accounting:fiscal:view`, `accounting:fiscal:manage` | List fiscal years or initialize new 12-month calendar |
| `/api/v1/settings/fiscal-periods/{id}/lock` | `PATCH` | `accounting:fiscal:manage` | Lock or unlock accounting period (OPEN, SOFT_LOCK, HARD_LOCK) |
| `/api/v1/settings/system` | `GET`, `PUT` | `settings:system:view`, `settings:system:manage` | Read or update 4-tier configuration parameters |
| `/api/v1/settings/audit-logs` | `GET` | `system:audit:view` | View security mutation ledger & configuration audit trail |

---

## 7. System Roles & Default Grants

Every organization gets five system roles (`is_system = TRUE`), created by seed 02, by onboarding and (for existing organizations) by migration `000011`. The grant table lives in code in `backend/pkg/rbac/roles.go` (`SystemRoles`); parity tests compare it with `seeds/02_essential_seed.sql` and the migration.

| Role | Intent | Grants |
| :--- | :--- | :--- |
| **Organization Owner** | Full unrestricted access | Every registry permission (`AllPermissions`) |
| **Store Manager** | POS supervision, inventory, sales reports | POS (incl. price override, void, returns, orders), catalog, inventory, reports, and the other keys listed in `roles.go` |
| **Cashier** | Checkout counter | POS session, cart, order and return permissions, product view |
| **Warehouse Supervisor** | Stock intake, adjustments, dispatch | Inventory, procurement receiving, product view |
| **Staff Accountant** | Ledger, tax, financial reports | Accounting, tax, reports, invoice/bill views |

The migration only adds grants and never removes them, and it never touches non-system (custom) roles. Superadmin users bypass checks with `*:*:*`.

---

## 8. Adding a Permission

1. Add the constant and a `Registry` entry (code, domain, resource, action, name, description) in `backend/pkg/rbac/permissions.go`. Names and descriptions must not contain a single quote (the seed parity test parses the SQL).
2. Add the row to `backend/seeds/01_system_seed.sql`.
3. Add it to the `SystemRoles` grants in `roles.go` for the roles that should hold it, and mirror the grants in `seeds/02_essential_seed.sql`.
4. Write a new numbered migration that inserts the permission and its system-role grants for existing organizations (copy the pattern in `000011_permission_registry`; insert-if-missing, never delete grants).
5. Protect the route with `rbac.RequirePermission(rbac.<Constant>)` (or `RequireAny` when several keys qualify) and gate the UI with `v-can` / `usePermissions().can('<same string>')`.
6. Run `make test-backend-db`; the registry, seed and migration parity tests must pass.

Note: permissions are carried in the JWT, so a user only receives a newly granted or renamed permission after logging in again or refreshing their token.

