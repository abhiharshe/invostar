---
name: invostar-frontend-ui
description: >-
  Rules, constraints, and component implementation patterns for Nuxt 3 (Vue 3, TypeScript, Vite)
  and Tailwind CSS v4+. Use when authoring frontend pages, Vue components, design system atoms,
  or refactoring UI code in Invostar.
---

# Invostar Frontend UI/UX & Design System Skill

Use this skill whenever creating, modifying, or refactoring Vue components, Nuxt 3 pages, Tailwind CSS styles, or user interaction workflows.

---

## 1. Non-Negotiable Brand & Color Constraints

All UI code must strictly adhere to the Invostar brand specifications:

- **Primary Color:** `#766a7a` (Slate Mauve / Invostar Plum)
  - Classes: `bg-[#766a7a]`, `text-[#766a7a]`, `border-[#766a7a]`, `focus:ring-[#766a7a]`
- **Primary Hover / Active:** `#5f5462` (`hover:bg-[#5f5462]`, `active:bg-[#5f5462]`)
- **Primary Tint / Soft Surface:** `#f3f0f5` (Selected rows, active tabs, soft pill badges)
- **Primary Contrast Text:** `#ffffff` (`text-white` on primary buttons and headers)
- **Theme Support:** Native Light, Dark, and System modes (`@nuxtjs/color-mode`)
  - Canvas: Pure White `#ffffff` (Light) / `bg-neutral-900` (Dark)
  - Page Background / Sidebar: Off-White `#f8f9fa` (Light) / `bg-neutral-950` (Dark)
  - Borders: `border-neutral-200 dark:border-neutral-800`

---

## 2. Text Color Invariant: Strictly `text-neutral-*`

Never use `text-gray-*`, `text-slate-*`, `text-zinc-*`, or arbitrary hex codes (`text-[#...]`) for typography. Use only:

- **Page Titles & H1/H2:** `text-neutral-900 dark:text-neutral-100`
- **Section Headers & H3/H4:** `text-neutral-800 dark:text-neutral-200`
- **Body Text & Table Data:** `text-neutral-700 dark:text-neutral-300`
- **Labels & Column Headers:** `text-neutral-600 dark:text-neutral-400`
- **Muted Metadata & SKUs:** `text-neutral-500 dark:text-neutral-400`
- **Placeholders:** `placeholder:text-neutral-400 dark:placeholder:text-neutral-500`

*(Status text colors like `text-emerald-700`, `text-amber-700`, `text-rose-700` are permitted ONLY inside status badges).*

---

## 3. Typography & Weight Constraints

1. **Two Fonts Only:** Heading font for `H1`–`H4` (`font-heading`); Body font for all other text (`font-sans`).
2. **Weight Restrictions:**
   - Permitted: `font-normal` (400), `font-medium` (500), `font-semibold` (600).
   - **FORBIDDEN:** Bold (`font-bold`) ❌, Extra Bold (`font-extrabold`) ❌, Black (`font-black`) ❌.

---

## 4. Spacing Scale Invariant: Multiples of 2, Max Up to 8

All padding (`p`), margins (`m`), gaps (`gap`), and space-between (`space`) utilities are strictly restricted to:

$$\{ 0, 2, 4, 6, 8 \}$$

- **Allowed:** `p-0`, `p-2`, `p-4`, `p-6`, `p-8` (and corresponding `px-*`, `py-*`, `m-*`, `gap-*`).
- **FORBIDDEN:** Odd numbers like `p-1`, `p-3`, `p-5`, `p-7`, `m-1`, `m-3`, `gap-3`, `gap-5`.
- **FORBIDDEN:** Numbers exceeding 8 like `p-10`, `p-12`, `p-16`, `m-10`, `gap-10`.
- **FORBIDDEN:** Arbitrary pixel classes (`p-[14px]`, `m-[7px]`, `w-[320px]`).

---

## 5. Iconography: Remix-Icons Only

All icons must come exclusively from Remix-Icons (`ri-*`). No Heroicons, Lucide, FontAwesome, or custom inline SVGs:
- Default variant: `-line` (e.g. `ri-dashboard-line`, `ri-barcode-line`).
- Active/selected state: `-fill` (e.g. `ri-dashboard-fill`).

---

## 6. Component Guidelines & Interaction Patterns

1. **Loading States (Skeletons Only):**
   - Never show blank views or spinner-only pages. Use content-shaped skeleton blocks (`animate-pulse bg-neutral-200 dark:bg-neutral-800 rounded`).
2. **Searchable API Select Dropdowns (`BaseSelect`):**
   - Standard HTML `<select>` is prohibited for business entities.
   - Dropdowns must be searchable with $300\text{ms}$ debounce and infinite scroll pagination via backend APIs.
3. **No Modal Popups for CRUD:**
   - Entity creation and editing must use dedicated full-page routes (`/pages/entity/new`) or slide-over drawers (`AppDrawer`).
   - Modals are reserved strictly for Deletion Confirmations, Cashier Blind Drops, and Payment Split calculators.
4. **Table Actions Standard:**
   - Directly visible action icons on each row: **Show** (`ri-eye-line`), **Edit** (`ri-edit-line`), **Delete** (`ri-delete-bin-line`), **Print** (`ri-printer-line`).
   - Any additional actions (WhatsApp, Duplicate, Void, Export) **must** reside inside a 3-dots dropdown menu (`ri-more-fill`).
5. **Mandatory Deletion Confirmation:**
   - Clicking `ri-delete-bin-line` must always open `BaseConfirmDialog` requiring explicit user confirmation before triggering `DELETE /api/v1/...`.
6. **Keyboard Shortcuts:**
   - Use `useKeybindings()` to capture hotkeys (`Cmd+K`, `Cmd+S`, `F1`–`F12`) and always display visual `<kbd>` badges.

