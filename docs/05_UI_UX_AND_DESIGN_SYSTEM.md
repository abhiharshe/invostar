# 🎨 Invostar — Frontend UI/UX, Theme, Branding & Component Design System

This document specifies the official UI/UX design guidelines, branding tokens, Tailwind CSS v4 architecture, typography, spacing invariants, component library specifications, keyboard ergonomics, and table action patterns for the **Invostar** Nuxt.js 3 frontend application.

---

## 1. Design System Philosophy & Core Constraints

Invostar is an enterprise-grade ERP and high-speed POS platform. The interface must balance **visual elegance**, **information density**, and **lightning-fast operator throughput**. Every screen is engineered around four guiding principles:

1. **Strict Spatial Rhythm:** Spacing, padding, margins, and gaps are restricted strictly to multiples of 2 up to a maximum of 8 (`0`, `2`, `4`, `6`, `8`). Arbitrary pixel values are strictly forbidden.
2. **Restrained Typography & Weight:** Maximum of two typefaces (Heading and Body). Bold (`font-bold`) and extra bold (`font-extrabold`/`font-black`) weights are completely prohibited. All UI typography uses `font-normal`, `font-medium`, or `font-semibold`.
3. **Monolithic Iconography:** Exclusively **Remix-Icons (`ri-*`)**. No other icon libraries or custom SVGs are permitted.
4. **Modal Fatigue Elimination:** Standard CRUD workflows avoid modal popups. Complex creation and editing workflows utilize dedicated full-page views or slide-over drawers; modals are reserved exclusively for lightweight confirmations and quick lookups.

---

## 2. Branding & Color Architecture

### 2.1 Theme Support (Light, Dark & System)
Invostar natively supports **Light**, **Dark**, and **System** (OS `prefers-color-scheme`) modes managed via `@nuxtjs/color-mode` using the `class` strategy.

```mermaid
graph LR
    OSPref["System Preference (OS)"] -->|Auto Detect| ModeResolver["Color Mode Resolver"]
    UserPref["User Manual Toggle"] -->|Override| ModeResolver
    ModeResolver --> LightDOM["document.documentElement.classList.remove('dark')"]
    ModeResolver --> DarkDOM["document.documentElement.classList.add('dark')"]
```

### 2.2 Brand Palette Tokens

**Colour schemes.** The plum values below are the system preset. Settings → System Preferences → Appearance lets a settings manager pick a preset (plum, blue, teal, indigo, slate, navy, violet, berry, cyan, bronze, graphite) or a custom primary colour, plus a default light/dark/system mode, stored per organization in `organizations.settings` through `/settings/branding`. The scheme is applied as `data-theme` on `<html>` and remembered in the `invostar_theme` cookie for server rendering and the sign-in pages. A person's own light/dark choice wins over the default. A custom colour must give white text at least 4:1 contrast. Adding a preset means editing `main.css`, `utils/theme.ts` and the allowlist in `internal/settings/branding.go`. Status colours and printed receipts do not change.

All brand colors are integrated with Tailwind CSS v4 variables:

| Token Name | Hex Code | Purpose & Usage |
| :--- | :--- | :--- |
| **Primary Brand (Plum)** | `#766a7a` | Primary buttons, active tabs, brand headers, key accents |
| **Primary Hover / Active** | `#5f5462` | Hover state for primary buttons, active pressed state |
| **Primary Tint / Soft Surface** | `#f3f0f5` | Selected rows, soft pill backgrounds, active navigation |
| **Primary Contrast Text** | `#ffffff` | Text rendered on `#766a7a` and `#5f5462` surfaces |
| **Success / Valid** | `#10b981` | Paid status, in-stock badge, shift active, settled |
| **Warning / Attention** | `#f59e0b` | Low stock, draft invoice, pending approval, review mode |
| **Danger / Destructive** | `#ef4444` | Voided cart, out of stock, deletion dialogs, cash shortage |

### 2.3 Strict Text Color Hierarchy: `text-neutral-*`
To ensure visual consistency across all pages and modes, all standard textual content **must** strictly use the `text-neutral-*` palette:

| Hierarchy Level | Light Mode Class | Dark Mode Class | Usage Example |
| :--- | :--- | :--- | :--- |
| **Page Titles & H1-H2** | `text-neutral-900` | `dark:text-neutral-100` | Main headers, modal titles, invoice numbers |
| **Card Headers & H3-H4** | `text-neutral-800` | `dark:text-neutral-200` | Section headings, panel titles |
| **Body & Primary Data** | `text-neutral-700` | `dark:text-neutral-300` | Table cell data, descriptions, form field values |
| **Labels & Form Titles** | `text-neutral-600` | `dark:text-neutral-400` | Input labels, column headers, breadcrumbs |
| **Muted Metadata** | `text-neutral-500` | `dark:text-neutral-400` | SKUs, barcode sub-text, timestamps, hints |
| **Placeholder Text** | `placeholder:text-neutral-400` | `dark:placeholder:text-neutral-500` | Input box search hints |
| **Disabled Text** | `text-neutral-400` | `dark:text-neutral-600` | Inactive buttons, disabled inputs |

> [!CAUTION]
> **Text Color Rule:** Never use `text-gray-*`, `text-slate-*`, `text-zinc-*`, or arbitrary hex values (`text-[#...]`) for text. Strictly use `text-neutral-*`. Status colors (`text-emerald-*`, `text-rose-*`, `text-amber-*`) are allowed **only** inside status badge components.

---

## 3. Typography Specification

### 3.1 Two-Font Architecture
Invostar strictly enforces a **two-font system**:
1. **Heading Font:** Used exclusively for `H1`, `H2`, `H3`, `H4`, metric summary numbers, and brand headlines.
2. **Body Font:** Used for all body copy, data tables, navigation, form inputs, buttons, and metadata.

> [!IMPORTANT]
> **Configurable Font Placeholders (User to specify):**
> - **Heading Font:** `[USER_TO_SPECIFY_HEADING_FONT]` *(Recommended: Plus Jakarta Sans / Space Grotesk / Inter Display)*
> - **Body Font:** `[USER_TO_SPECIFY_BODY_FONT]` *(Recommended: Inter / Geist / Outfit)*

*(Monospace typography is restricted strictly to ESC/POS thermal receipt print previews, barcode numbers, and code blocks using standard `font-mono`).*

### 3.2 Font Weight Restrictions
To maintain a refined, clean enterprise appearance:
- **Allowed Font Weights:**
  - `font-normal` (Weight 400) — Default body copy, descriptions, table data cells.
  - `font-medium` (Weight 500) — Form input labels, table column headers, secondary action buttons, tabs.
  - `font-semibold` (Weight 600) — Page headings, card titles, primary button text, KPI metric values.
- **STRICTLY PROHIBITED:**
  - `font-bold` (700) ❌
  - `font-extrabold` (800) ❌
  - `font-black` (900) ❌

---

## 4. Spacing, Sizing & Layout Invariants

### 4.1 Multiples of 2, Maximum of 8 Invariant
All padding, margins, gaps, and space-between utilities **must** follow the even-number scale from `0` to `8`:

$$\text{Allowed Scale} \in \{ 0, 2, 4, 6, 8 \}$$

| Utility Class Group | Allowed Classes Only | Pixel Equivalent | Standard Usage |
| :--- | :--- | :--- | :--- |
| **Zero Spacing** | `p-0`, `m-0`, `gap-0` | `0px` | Resetting browser defaults |
| **Tight Spacing (2)** | `p-2`, `m-2`, `gap-2`, `space-x-2` | `8px` (`0.5rem`) | Button padding, icon spacing, table cell padding (dense) |
| **Default Spacing (4)** | `p-4`, `m-4`, `gap-4`, `space-x-4` | `16px` (`1.0rem`) | Card padding, form field gaps, table cell padding |
| **Medium Spacing (6)** | `p-6`, `m-6`, `gap-6`, `space-x-6` | `24px` (`1.5rem`) | Large card padding, section separators, grid layout gaps |
| **Max Spacing (8)** | `p-8`, `m-8`, `gap-8`, `space-x-8` | `32px` (`2.0rem`) | Page container padding, modal container padding |

### 4.2 Prohibited Spacing Patterns
- ❌ **No Odd Numbers:** `p-1`, `p-3`, `p-5`, `p-7`, `m-1`, `m-3`, `gap-3`, `gap-5` are strictly prohibited.
- ❌ **No Values Exceeding 8:** `p-10`, `p-12`, `p-16`, `m-10`, `m-12`, `gap-10` are strictly prohibited. If larger containers need boundaries, use Tailwind max-width classes (`max-w-7xl`, `max-w-5xl`) centered with `mx-auto`.
- ❌ **Zero Arbitrary Pixels:** `p-[12px]`, `m-[18px]`, `gap-[14px]`, `top-[22px]` are strictly prohibited.
- ❌ **No Inline Styles:** `style="margin: 10px;"` is strictly prohibited.

---

## 5. Iconography Standard: Remix-Icons Only

All frontend icons **must** originate exclusively from the **Remix-Icon** library (`remixicon` / `@remixicon/vue`):

- **Default Icon Variant:** Always use the `-line` outline variant (e.g., `ri-dashboard-line`, `ri-barcode-line`, `ri-shopping-cart-line`) for a clean, non-cluttered interface.
- **Active / Emphasized Variant:** Use the `-fill` variant (e.g., `ri-dashboard-fill`, `ri-star-fill`, `ri-checkbox-circle-fill`) only for active navigation states, selected favorites, or filled status badges.
- **Icon Sizing:** Icons scale with text size classes:
  - Small / Dense: `text-sm` (`ri-* text-sm` / 16px)
  - Default / Buttons: `text-base` (`ri-* text-base` / 18px)
  - Headers / Cards: `text-lg` (`ri-* text-lg` / 20px)
  - Hero / Empty States: `text-xl` or `text-2xl` (24px - 32px)

---

## 6. Motion & Micro-Interactions: Subtle Animations

Animations in Invostar are purely functional, subtle, and fast. Long, distracting, or playful bouncy animations are strictly forbidden.

### 6.1 Permitted Transitions
- **Hover & Focus Transitions:** `transition-colors duration-150 ease-in-out` on buttons, table rows, and links.
- **Dropdown & Popover Reveals:** `transition-all duration-150 ease-out` with subtle opacity and slight translation (`opacity-0 translate-y-2` $\rightarrow$ `opacity-100 translate-y-0`).
- **Collapsible Accordions:** `transition-all duration-200 ease-in-out` on height/max-height.
- **Icon Rotations:** `transition-transform duration-200 ease-in-out` (e.g., `group-hover:rotate-180` or `aria-expanded:rotate-180` on chevrons).

### 6.2 Accessibility Requirement
Every transition must respect user preferences for reduced motion:
```html
<div class="transition-colors duration-150 motion-reduce:transition-none">
  <!-- Interactive element -->
</div>
```

---

## 7. Loading States: Skeleton Effects

Spinners must never be used for content loading. When fetching data, pages must render content-shaped **Skeleton Screens** that mirror the final loaded layout:

```html
<!-- Table Row Skeleton -->
<tr class="animate-pulse border-b border-neutral-200 dark:border-neutral-800">
  <td class="p-4"><div class="h-4 w-24 bg-neutral-200 dark:bg-neutral-800 rounded"></div></td>
  <td class="p-4"><div class="h-4 w-48 bg-neutral-200 dark:bg-neutral-800 rounded"></div></td>
  <td class="p-4"><div class="h-4 w-16 bg-neutral-200 dark:bg-neutral-800 rounded"></div></td>
  <td class="p-4"><div class="h-4 w-20 bg-neutral-200 dark:bg-neutral-800 rounded"></div></td>
</tr>

<!-- Metric Card Skeleton -->
<div class="p-4 rounded-lg border border-neutral-200 dark:border-neutral-800 bg-white dark:bg-neutral-900 animate-pulse">
  <div class="h-3 w-24 bg-neutral-200 dark:bg-neutral-800 rounded mb-2"></div>
  <div class="h-6 w-32 bg-neutral-200 dark:bg-neutral-800 rounded mb-4"></div>
  <div class="h-8 w-full bg-neutral-100 dark:bg-neutral-800/50 rounded"></div>
</div>
```

---

## 8. CRUD Architecture: Eliminating Modal Fatigue

In enterprise systems, large data entry forms inside modal popups create cramped viewports, broken tab orders, and modal fatigue.

### 8.1 Standard CRUD Workflow Pattern
- **Create & Edit Operations:**
  - **Full-Page Route:** Used for complex entities (e.g. Products with variants `/inventory/products/new`, B2B Invoices `/billing/invoices/new`, Purchase Orders `/purchases/orders/new`).
  - **Slide-Over Drawer (`AppDrawer`):** Used for medium-complexity entities (e.g. adding a customer, adjusting stock level, editing role permissions).
  - **Inline Row Editing:** Used for fast single-attribute updates in data tables (e.g. updating a barcode or retail price directly in the row).
- **When Modals ARE Permitted:**
  - Deletion Confirmation Dialogs (`BaseConfirmDialog`).
  - Cashier blind drop & shift closing count.
  - Multi-tender split payment calculator at the POS counter.
  - Short prompts explicitly requested by the user.

---

## 9. Standardized UI Component Specifications

All views in Invostar are constructed from the centralized atomic component library housed in `components/common/`:

```mermaid
graph TD
    subgraph ComponentLibrary ["Invostar Atomic Component Library"]
        Atoms["1. Atoms (Button, Input, Checkbox, Radio, Toggle, Link)"]
        Molecules["2. Molecules (Select, Dropdown, Textarea, Breadcrumbs)"]
        Organisms["3. Organisms (Card, Accordion, Modal, PageHeader, ConfirmDialog)"]
    end
```

### 9.1 `BaseButton`
- **Variants:**
  - `filled` (Primary): `bg-[#766a7a] hover:bg-[#5f5462] text-white font-semibold rounded-md p-2 px-4 shadow-sm`
  - `outline`: `border border-neutral-300 dark:border-neutral-700 bg-transparent hover:bg-neutral-100 dark:hover:bg-neutral-800 text-neutral-800 dark:text-neutral-200 font-medium rounded-md p-2 px-4`
  - `ghost`: `bg-transparent hover:bg-neutral-100 dark:hover:bg-neutral-800 text-neutral-700 dark:text-neutral-300 font-medium rounded-md p-2`
  - `danger`: `bg-rose-600 hover:bg-rose-700 text-white font-semibold rounded-md p-2 px-4 shadow-sm`
- **Icon Support:** Left or right icon slot using Remix-Icons (`ri-*`).
- **Loading State:** Disables click and renders an animated pulse with text preservation.

### 9.2 `BaseInput` & `BaseTextarea`
- **Classes:** `w-full rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-900 p-2 text-neutral-900 dark:text-neutral-100 placeholder:text-neutral-400 focus:border-[#766a7a] focus:ring-1 focus:ring-[#766a7a] text-sm font-normal`
- **Features:** Integrated label (`font-medium text-neutral-700 dark:text-neutral-300`), error message (`text-xs text-rose-600`), and optional prefix/suffix icon slots (`ri-search-line`, `ri-barcode-line`).

### 9.3 `BaseLookupSelect` (Searchable & Paginated API Dropdown) & `BaseSelect`
Standard HTML `<select>` elements are **strictly prohibited** for enterprise entities. Records use `BaseLookupSelect`; `BaseSelect` is for fixed choices (status, currency):
- **API Driven:** Fetches options lazily (`/api/v1/lookups/customers?page=1&per_page=20&q=...`).
- **Searchable:** Built-in search bar with $300\text{ms}$ debounce.
- **Infinite Scroll / Pagination:** Loads the next page of results as the user scrolls to the bottom of the list.
- **Keyboard Navigation:** Arrow Up/Down to highlight, Enter to select, Esc to close.

### 9.4 `BaseToggle`, `BaseCheckbox` & `BaseRadio`
- **Toggle (Switch):** Accessible track (`bg-neutral-200 dark:bg-neutral-700` $\rightarrow$ `bg-[#766a7a]`) with smooth circular thumb translation.
- **Checkbox:** Styled container with Remix checkmark `ri-check-line` and indeterminate dash `ri-subtract-line`.
- **Radio:** Styled circular container with inner filled dot.

### 9.5 `BaseCard`
- **Classes:** `rounded-lg border border-neutral-200 dark:border-neutral-800 bg-white dark:bg-neutral-900 shadow-sm p-4` (or `p-6` for wide dashboard cards).
- **Slots:** `#header`, `#default`, `#footer`.

### 9.6 `BaseAccordion`
- **Classes:** Expandable section with bordered divider, header row, and animated chevron `ri-arrow-down-s-line` rotating $180^\circ$ upon expansion.

### 9.7 `BaseBreadcrumbs`
- **Path Separation:** `Home` $\rightarrow$ `Inventory` $\rightarrow$ `Products` separated by `ri-arrow-right-s-line text-neutral-400`.
- **Styling:** Last item rendered in `text-neutral-900 dark:text-neutral-100 font-medium`; parent links rendered in `text-neutral-500 hover:text-neutral-700 font-normal`.

### 9.8 `BasePageHeader`
- **Standardized Header:**
  - Left side: Title (`text-xl font-semibold text-neutral-900 dark:text-neutral-100`) + Subtitle/Description (`text-sm font-normal text-neutral-500`).
  - Right side: Action button bar (e.g. `New Product`, `Export`, `Filter`).

---

## 10. Table Action Standards

To keep data grids dense, readable, and free of cluttered button bars, table rows follow a strict action standard:

```mermaid
graph LR
    TableRow["Table Row Actions Cell"]
    
    subgraph VisibleActions ["Directly Visible Actions"]
        Show["1. Show / View (ri-eye-line)"]
        Edit["2. Edit (ri-edit-line)"]
        Delete["3. Delete (ri-delete-bin-line)"]
        Print["4. Print (ri-printer-line)"]
    end
    
    subgraph MoreDropdown ["3-Dots Action Dropdown (ri-more-fill)"]
        Dots["Three Dots Button (...)"]
        Dots --> Opt1["Duplicate Record"]
        Dots --> Opt2["Send via WhatsApp"]
        Dots --> Opt3["Export PDF / Excel"]
        Dots --> Opt4["Void / Cancel"]
        Dots --> Opt5["View Audit Logs"]
    end
    
    TableRow --> VisibleActions
    TableRow --> Dots
```

### 10.1 Visible Action Buttons
Only the following four primary actions may appear directly as icon buttons on a table row:
1. **Show / View:** `<button title="View Details"><i class="ri-eye-line text-neutral-600 hover:text-neutral-900"></i></button>`
2. **Edit:** `<button title="Edit"><i class="ri-edit-line text-neutral-600 hover:text-[#766a7a]"></i></button>`
3. **Delete:** `<button title="Delete"><i class="ri-delete-bin-line text-neutral-600 hover:text-rose-600"></i></button>` *(Always triggers confirm dialog)*
4. **Print:** `<button title="Print"><i class="ri-printer-line text-neutral-600 hover:text-neutral-900"></i></button>`

### 10.2 Three-Dots Dropdown (`ri-more-fill` / `ri-more-2-fill`)
**Any other action** (e.g., *Duplicate*, *Send WhatsApp*, *Cancel Order*, *Download Slip*, *Audit History*, *Generate Delivery Challan*) **must** be placed inside a contextual dropdown menu triggered by a 3-dots icon button (`ri-more-fill`).

---

## 11. Deletion & Destruction: Mandatory Confirmation Dialog

No record or transactional entity may ever be deleted immediately upon clicking the trash icon.

```mermaid
sequenceDiagram
    autonumber
    actor User as Operator / Manager
    participant Table as Table Row
    participant Modal as BaseConfirmDialog
    participant API as Backend Service

    User->>Table: Clicks Delete Icon (ri-delete-bin-line)
    Table->>Modal: Open Confirm Dialog (Entity ID, Name)
    Note over Modal: Trap Focus, Display Warning & Impact
    User->>Modal: Clicks "Cancel"
    Modal->>Table: Dismiss (No Action Taken)
    User->>Table: Clicks Delete Icon Again
    Table->>Modal: Open Confirm Dialog
    User->>Modal: Clicks "Delete Record" (Red Button)
    Modal->>API: DELETE /api/v1/resource/:id
    API-->>Modal: 200 OK (Deleted)
    Modal->>Table: Close & Refresh Table with Success Toast
```

### 11.1 Standard `BaseConfirmDialog` Properties
- **Warning Icon:** `ri-alert-line` or `ri-delete-bin-line` displayed in a soft red container (`bg-rose-100 text-rose-600 dark:bg-rose-950/50 dark:text-rose-400 p-2 rounded-full`).
- **Headline:** Clear question: *"Delete [Entity Name]?"*
- **Body Text:** Specific statement: *"Are you sure you want to delete '[Record Name / Reference]'? This action cannot be undone and will be logged in the audit trail."*
- **Action Buttons:**
  - `Cancel` (Default Focus): `BaseButton` with `outline` variant.
  - `Confirm Delete`: `BaseButton` with `danger` variant.

---

## 12. Keyboard Shortcuts & Ergonomics

To minimize cashier and accountant mouse travel, keyboard shortcuts are registered globally via `useKeybindings()`:

### 12.1 Global Application Shortcuts
| Shortcut | Action | Scope |
| :--- | :--- | :--- |
| `Cmd + K` / `Ctrl + K` | Open Global Command Palette / Fast Search | Everywhere |
| `Cmd + S` / `Ctrl + S` | Save active form / submit document | ERP Forms |
| `Cmd + N` / `Ctrl + N` | Create new entity (Invoice, Product, PO) | Active Section |
| `Cmd + P` / `Ctrl + P` | Print current document / report | Print Preview |
| `Esc` | Close active modal, drawer, or dropdown menu | Everywhere |

### 12.2 POS Counter Hotkeys (Dedicated Hardware Mapping)
| Key | Function | Cashier Action |
| :--- | :--- | :--- |
| `F1` | Catalog Search | Focus barcode/item search field |
| `F2` | Quantity Modifier | Focus quantity modifier on active cart item |
| `F4` | Discount / Coupon | Open line or cart discount prompt |
| `F7` | Customer Attachment | Search customer by phone or loyalty barcode |
| `F8` | Park / Recall Cart | Hold current cart ticket or resume parked cart |
| `F9` | Pay / Checkout | Open split tender payment modal |
| `F12`| Open Cash Drawer | Trigger hardware drawer pulse (Manager audit) |
| `Esc`| Void / Clear Cart | Clear current cart lines (Requires confirmation) |

### 12.3 Visual Shortcut Badges (`<kbd>`)
Whenever an action has an associated shortcut, display a subtle key badge next to the label:
```html
<button class="inline-flex items-center gap-2 ...">
  <span>Search Products</span>
  <kbd class="rounded bg-neutral-100 dark:bg-neutral-800 px-2 py-0.5 text-xs text-neutral-500 dark:text-neutral-400 border border-neutral-300 dark:border-neutral-700">F1</kbd>
</button>
```

---

## 13. Tailwind CSS v4 Configuration (`assets/css/main.css`)

Invostar utilizes Tailwind CSS v4's CSS-first theme engine:

```css
@import "tailwindcss";

@theme {
  /* Brand Plum Palette */
  --color-primary: #766a7a;
  --color-primary-hover: #5f5462;
  --color-primary-surface: #f3f0f5;
  --color-primary-contrast: #ffffff;

  /* Typography Placeholders */
  --font-heading: [USER_TO_SPECIFY_HEADING_FONT], system-ui, sans-serif;
  --font-sans: [USER_TO_SPECIFY_BODY_FONT], system-ui, sans-serif;
  --font-mono: "JetBrains Mono", ui-monospace, monospace;
}

/* Base resets & typography */
body {
  font-family: var(--font-sans);
  color: var(--color-neutral-900);
  background-color: #f8f9fa;
  margin: 0;
  padding: 0;
}

.dark body {
  color: var(--color-neutral-100);
  background-color: #09090b;
}

h1, h2, h3, h4, h5, h6 {
  font-family: var(--font-heading);
  letter-spacing: -0.015em;
}
```

