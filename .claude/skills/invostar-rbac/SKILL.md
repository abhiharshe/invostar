---
name: invostar-rbac
description: >-
  How permissions work in Invostar end to end: seeded registry, JWT claims, backend
  rbac.RequirePermission, frontend v-can/usePermissions, and the known enforcement gaps.
  Use when adding or protecting any route, button, role or permission string.
---

# Invostar RBAC Skill

## 1. How it works (verified in code)

- **Registry:** permissions are rows seeded in `backend/seeds/01_system_seed.sql`, format `<domain>:<resource>:<action>` (e.g. `catalog:product:edit`). Roles are per-org rows (`roles`, `role_permissions`, `user_roles`), created at runtime from the Settings UI; system roles have `is_system`.
- **Identity:** `auth` middleware puts `authctx.Identity{OrganizationID, UserID, BranchID, IsSuperadmin, Roles, Permissions}` on the request context. `Permissions` come from the JWT claims (`internal/auth/handler.go`), so a role change only takes effect when the user's token is refreshed/re-issued. Superadmin has `*:*:*` and bypasses checks.
- **Backend check:** `rbac.RequirePermission("x:y:z")` (`backend/pkg/rbac/rbac.go`) → 401 if no identity, 403 with `required_permission` in details otherwise. `rbac.Match` supports `*`, `*:*:*`, `domain:*` and per-segment wildcards.
- **Frontend check:** `usePermissions().can('x:y:z')` / `v-can="'x:y:z'"` (same matching rules). UX only.

## 2. Permission strings that exist today (seed 01)

`pos:{cart:view,cart:discount,cart:price_override,cart:void,cart:park,session:open,session:close,session:safe_drop,return:process}` · `catalog:{product:view,create,edit,delete; price:view_cost,edit}` · `inventory:{stock:view; transfer:create,approve,receive; adjust:create}` · `invoicing:{quote:create; invoice:create,approve; credit_note; payment:record}` · `procurement:{po:create,approve; grn:create; bill:record}` · `accounting:{journal:view,post; period:lock; report:financial}` · `chat:{channel:create; broadcast:send}` · `tickets:{ticket:view,manage}` · `whatsapp:{message:send; template:manage}` · `rbac:{role:manage; user:manage}` · `settings:general:manage` · `reports:analytics:view`.

**Do not invent strings.** The registry is `backend/pkg/rbac/permissions.go` (typed constants + `Registry`, 76 keys), mirrored in `seeds/01_system_seed.sql` and migration `000011`; parity tests fail on drift. Use the constants (`rbac.RequirePermission(rbac.PromotionsPromotionManage)`), not string literals, and see docs/08 section 8 to add one. A string missing from the registry can never be granted to a custom role, so only superadmin would pass. (`promotions:manage` was renamed to `promotions:promotion:manage` and `invoicing:credit_note` to `invoicing:credit_note:create`.)

## 3. Enforcement status (PROJECT_STATE.md §7.1, TASKS 8.1)

- Enforced server-side on every domain router (`catalog`, `inventory`, `promotions`, `pos`, `settings`, `billing`, `procurement`, `accounting`, `tax`, `reports`, `crm`, `support`, `whatsapp`): each `Routes()` mounts `authctx.RequireOrganization` and `rbac.RequirePermission` / `RequireAnyPermission` with registry constants, and `routes_permissions_test.go` (`pkg/rbac/rbactest`) fails on any route that is not classified Gated, Open or Public. Open reads are deliberate (shared lookups, promotions). When you add a route, add it to that test. Remaining gaps: frontend `v-can` keys vs registry, `CreateRole` escalation check.
- Seeded strings that map to these domains: use them (`invoicing:invoice:create`, `procurement:po:create`, `accounting:journal:post`, `reports:analytics:view`, `settings:general:manage`, `rbac:user:manage`…). Where no string exists for an action (e.g. tax-rate edit, CRM customer delete), add one to the seed rather than reusing an unrelated key.

## 4. Adding a protected action: checklist

1. Pick/define the permission in `01_system_seed.sql`; assign to the right system roles (Manager/Cashier/…) in the same seed; add a migration to backfill existing orgs.
2. Backend: wrap the route with `rbac.RequirePermission(...)`. Reads of sensitive data (costs, financial reports) too.
3. Frontend: `v-can`/`can()` on the button/menu/route using the **identical string**; hide nav items in `AppSidebar` the same way.
4. Branch scoping: roles can be branch-scoped; handlers that list or mutate branch data must also filter by the caller's allowed branches (`X-Branch-ID` is sent by `useApi`; PROJECT_STATE §7.7 notes it is not consistently enforced).
5. Sensitive overrides (discount over limit, void, price override, unreceipted return) need manager step-up (PIN) plus an `audit_logs` row.
6. Tests: 403 for a user lacking the permission, 200 with it, wildcard match, cross-tenant isolation (`invostar-testing`).

## 5. Never

- Trust a permission or org id sent by the client.
- Check permissions only in the frontend.
- Bypass `RequirePermission` for "internal" routes.
- Grant `*:*:*` to any seeded non-superadmin role.
