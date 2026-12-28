---
name: invostar-frontend-ui
description: >-
  Rules, constraints, and component patterns for Nuxt 3 (Vue 3, TypeScript, Vite) and
  Tailwind CSS v4 in Invostar: theme tokens, text/spacing/typography invariants, Remix icons,
  BaseDrawer CRUD, useApi, permissions. Use when authoring pages, components or styles.
---

# Invostar Frontend UI/UX Skill

Use whenever creating or changing Vue components, Nuxt pages, Tailwind styles, or UI workflows.

---

## 1. Brand tokens: use the `@theme` tokens, never raw hex

`frontend/assets/css/main.css` defines the tokens. Use the generated utilities. The values below are the plum preset; organizations can switch scheme (`data-theme` on `<html>`, see `utils/theme.ts`), so a hex in markup breaks theming:

| Purpose | Value | Use |
|---|---|---|
| Primary | `#766a7a` | `bg-primary`, `text-primary`, `border-primary`, `ring-primary` |
| Primary hover/active | `#5f5462` | `hover:bg-primary-hover` |
| Primary tint/surface | `#f3f0f5` | `bg-primary-surface` (selected rows, active tabs, soft badges) |
| Accent on dark surfaces | `#a093a4` | `dark:border-primary-soft` (`text-primary` already lightens in dark mode) |
| Text on primary | `#ffffff` | `text-primary-contrast` |
| Success / Warning / Danger | `#10b981` / `#f59e0b` / `#ef4444` | `text-status-success`, `bg-status-warning`, `text-status-danger` … |

Do not write `bg-[#766a7a]`: arbitrary values are banned everywhere else in this design system and bypass the token. If a token you need is missing, add it to `@theme` rather than inlining.

Surfaces: canvas `bg-white dark:bg-neutral-900`; app background / sidebar `bg-[#f8f9fa]`-equivalent (see `main.css` body) / `dark:bg-neutral-950`; borders `border-neutral-200 dark:border-neutral-800`. Light, Dark and System modes via `@nuxtjs/color-mode`: every new surface needs its `dark:` variant.

## 2. Text colours: strictly `text-neutral-*`

- H1/H2: `text-neutral-900 dark:text-neutral-100`; H3/H4: `text-neutral-800 dark:text-neutral-200`
- Body/table data: `text-neutral-700 dark:text-neutral-300`; labels/column heads: `text-neutral-600 dark:text-neutral-400`
- Muted/SKU/meta: `text-neutral-500 dark:text-neutral-400`
- Never `text-gray-*`, `slate`, `zinc`, or hex. Status hues (`text-emerald-700` etc.) only inside status badges (prefer `BaseBadge`).

## 3. Typography

Two families only (`font-heading`, `font-sans`; both Inter today). Allowed weights: `font-normal`, `font-medium`, `font-semibold`. **Forbidden:** `font-bold`, `font-extrabold`, `font-black` (CSS also caps them to 600, but do not rely on it; code review rejects them).

## 4. Spacing: only 0, 2, 4, 6, 8

For `p* m* gap* space-*` use only `0 2 4 6 8` (`p-4`, `gap-2`, `mt-6`…). Forbidden: odd steps (`p-1 p-3 p-5 p-7`), anything above 8 (`p-10`, `gap-12`), and arbitrary pixels (`p-[14px]`, `w-[320px]`). For sizing use Tailwind scale or `max-w-*` utilities, not arbitrary px.

## 5. Icons

Remix Icons only (`ri-*-line`; `-fill` for active). No other icon set, no hand-written SVG.

## 6. Components and patterns

Reuse `components/common/` atoms: `BaseButton BaseInput BaseSelect BaseLookupSelect BaseTextarea BaseToggle BaseCheckbox BaseRadio BaseCard BaseBadge BaseSkeleton BaseDrawer BaseModal BaseConfirmDialog BaseDropdown BaseTableActions BaseAccordion BaseBreadcrumbs BasePageHeader`. Do not hand-roll equivalents.

1. **CRUD = `BaseDrawer`** (props `v-model`, `title`, `subtitle`; slots `default`/`footer`/`header`) or a full page. **Never `BaseModal` for create/edit.** Modals are only for delete confirmation, blind drops and payment-split calculators.
2. **Delete = `BaseConfirmDialog`** before any `DELETE`. Row actions: visible Show/Edit/Delete/Print icons; everything else (WhatsApp, Void, Duplicate, Export) in the `ri-more-fill` dropdown (`BaseTableActions`).
3. **Loading = `BaseSkeleton`** shaped like the content. No blank screens, no spinner-only pages.
4. **Entity pickers = `BaseLookupSelect`** (`resource`, optional `filters`, `static-options`, `value-field`, `@select` for the chosen record). It searches and pages on the server through `/api/v1/lookups/{resource}`; never fetch a whole list to fill a dropdown. Defaults and single records: `useLookupApi()` (`first`, `byId`, `list`, `defaultWarehouseId`), called in setup. New source: add a row in `backend/internal/lookups/resources.go` and its name to `LookupResource`. `BaseSelect` is for fixed choices only (status, currency, payment method). No raw `<select>` for business entities.
5. **Network = `useApi` only** (`api.get/post/put/delete`, returns `{success,data,meta,error}`; it adds Bearer + `X-Branch-ID` and handles refresh). Surface failures with a toast. **Do not add mock fallback data or silent `catch`**: a populated screen that is really mock data is a correctness bug in an ERP. (Legacy pages still have some; remove when touching them.)
6. **Permissions:** gate buttons with `v-can` / `usePermissions().can('domain:resource:action')`, using exactly the strings in the backend seed. Hiding is UX only; the server must also enforce (`invostar-rbac`).
7. **TypeScript:** `<script setup lang="ts">`, interfaces for every DTO, no `any` (`useApi` still exports `ApiResponse<T = any>`; always pass `T`). Money/quantity values arrive as strings or decimals: never do arithmetic with JS `Number` on stored amounts; use integer minor units or a decimal helper, and display-format only at the edge.
8. **Hotkeys:** `useKeybindings()`; show `<kbd>` hints. POS hotkeys per `invostar-pos-barcode`.
9. **Layout:** use `layouts/default.vue` (AppSidebar) for the app. The one deliberate exception is System Settings: every `pages/settings/*` page uses `layouts/settings.vue`, which replaces the app sidebar with `components/layout/SettingsSidebar.vue` (its own grouped, permission-filtered menu plus a "Back to app" link); the app sidebar has a single System Settings link. Do not add other per-section sidebars (`inventory.vue` is still being removed).

## 7. Self-check before finishing a UI change

Grep your diff for: `font-bold|font-extrabold|font-black`, `text-gray|text-slate|text-zinc`, `\b(p|m|gap)-(1|3|5|7|9|1[0-9])\b`, `\[[0-9]+px\]`, `bg-\[#`, `<select`, `BaseModal` used for a form, `alert(`, `console.error` as the only error handling.
