# 🖥️ Invostar — Frontend Architecture & Nuxt 3 Directory Structure

This document details the frontend architecture, directory organization, component hierarchy, Pinia state stores, and composables for the **Invostar** Nuxt 3 web application.

---

## 1. Frontend Scope & Design System

The frontend provides two core operational environments:
1. **The High-Speed POS Counter:** A fullscreen, keyboard-first, distraction-free cashier interface optimized for high-throughput retail checkout.
2. **The Back-Office ERP Portal:** A rich, responsive management portal for multi-store inventory, B2B invoicing, double-entry accounting, dynamic RBAC management, WhatsApp messaging, and real-time internal team collaboration & support ticketing.

### Design System Tokens & Guidelines
- **Primary Brand:** `#766a7a` (Invostar Plum / Slate Mauve), Hover `#5f5462`, Surface Tint `#f3f0f5`
- **Theme Modes:** Native Light, Dark, and System (`@nuxtjs/color-mode`)
- **Typography:** Strictly two fonts (Heading & Body). No bold or extra bold weights (`font-normal`, `font-medium`, `font-semibold` only)
- **Text Colors:** Strictly `text-neutral-*` (`text-neutral-900` headings, `text-neutral-700` body, `text-neutral-500` muted metadata)
- **Iconography:** Exclusively **Remix-Icons (`ri-*`)**
- **Spacing Scale:** Strict multiples of 2 up to max 8 (`p-0`, `p-2`, `p-4`, `p-6`, `p-8`); zero arbitrary pixels
- **CRUD Operations:** Avoid modal popups; use dedicated full-page routes or slide-over drawers; delete actions always trigger confirm dialogs
- *For complete UI/UX specifications, see [05_UI_UX_AND_DESIGN_SYSTEM.md](./05_UI_UX_AND_DESIGN_SYSTEM.md).*

---

## 2. Directory Layout (`frontend/`)

```
frontend/
├── app.vue                         # Root Nuxt layout provider & global toast container
├── nuxt.config.ts                  # Modules, runtime config, Tailwind & Pinia setup
├── tailwind.config.ts              # Custom Invostar theme tokens (#766a7a)
├── tsconfig.json
├── package.json
│
├── assets/
│   └── css/
│       ├── main.css                # Base Tailwind styles, custom scrollbars, typography
│       └── pos.css                 # Touch-friendly & high-density layout styles for POS
│
├── components/
│   ├── common/                     # Reusable design system atoms & molecules
│   │   ├── BaseButton.vue          # Themed buttons (primary, outline, ghost, danger)
│   │   ├── BaseInput.vue           # Labeled text/number inputs with validation
│   │   ├── BaseModal.vue           # Accessible dialog modals
│   │   ├── BaseTable.vue           # Paginated data table with sorting and filtering
│   │   ├── BaseBadge.vue           # Status pill badges (paid, low-stock, open, resolved)
│   │   └── BaseDropdown.vue        # Contextual actions dropdown
│   │
│   ├── layout/                     # Application shell components
│   │   ├── AppHeader.vue           # Top bar: branch switcher, active user, chat badge
│   │   ├── AppSidebar.vue          # Left navigation bar with domain icons
│   │   ├── PosHeader.vue           # Specialized minimalist header for POS billing counter
│   │   └── NotificationDrawer.vue  # WhatsApp alerts and system notification drawer
│   │
│   ├── pos/                        # High-Speed POS Billing Counter components
│   │   ├── PosItemGrid.vue         # Visual touch catalog with category filters
│   │   ├── PosCart.vue             # Active cart ticket with line-item discounts
│   │   ├── PosPaymentModal.vue     # Multi-tender split payment modal
│   │   ├── PosParkedCartsModal.vue # Hold / resume cart manager
│   │   └── PosShiftModal.vue       # Cashier opening float & Z-report closing
│   │
│   ├── inventory/                  # Inventory & Warehouse components
│   │   ├── StockLevelTable.vue     # Multi-warehouse stock grid
│   │   ├── TransferOrderModal.vue  # Inter-warehouse transfer form
│   │   └── BarcodeLabelModal.vue   # Barcode sticker generation & print preview
│   │
│   ├── accounting/                 # Financial Ledger components
│   │   ├── ChartOfAccountsTree.vue # Hierarchical COA tree viewer
│   │   └── JournalEntryForm.vue    # Balanced debit/credit manual journal entry
│   │
│   ├── rbac/                       # Dynamic Role & Permission Management components
│   │   ├── RolePermissionMatrix.vue# Interactive permission checkbox tree
│   │   ├── RoleCreateModal.vue     # Dynamic role creation modal
│   │   └── UserRoleAssignModal.vue # Assigning roles to users per organization/branch
│   │
│   ├── chat/                       # Real-Time Team Collaboration components
│   │   ├── ChatChannelList.vue     # Store/Branch channels & Direct Messages list
│   │   ├── ChatMessageThread.vue   # Real-time message stream with attachments
│   │   ├── ChatComposer.vue        # Rich-text & image attachment message input
│   │   └── ContextChatThread.vue   # Transaction-linked chat (on an Order or Transfer)
│   │
│   ├── tickets/                    # Support Ticket components
│   │   ├── TicketListTable.vue     # Filterable support tickets (Status, Priority, Assignee)
│   │   ├── TicketDetailView.vue    # Conversation thread, internal notes & SLA status
│   │   └── TicketCreateModal.vue   # Internal escalation or customer ticket modal
│   │
│   └── whatsapp/                   # WhatsApp Messaging components
│       ├── WhatsAppSendModal.vue   # One-click document dispatch (Invoices, Receipts)
│       ├── WhatsAppTemplatePicker.vue # Pre-approved Meta HSM template picker
│       └── WhatsAppChatThread.vue  # Customer support WhatsApp conversation viewer
│
├── composables/                    # Vue composables (state & hardware hooks)
│   ├── useApi.ts                   # Typed HTTP fetch wrapper with JWT and tenant injection
│   ├── usePermissions.ts           # Dynamic RBAC checker (can('pos:cart:discount'))
│   ├── useBarcodeScanner.ts        # Fast USB/Bluetooth keyboard wedge listener (<40ms)
│   ├── useReceiptPrinter.ts        # ESC/POS printer driver (WebUSB, Network, Print API)
│   ├── useKeybindings.ts           # Global keyboard shortcut registry (F1-F12 hotkeys)
│   ├── useChat.ts                  # Real-time WebSocket hook for team chat & presence
│   ├── useTickets.ts               # Ticket status transitions and assignment actions
│   └── useWhatsApp.ts              # WhatsApp document dispatching and webhook updates
│
├── stores/                         # Pinia reactive state stores
│   ├── auth.ts                     # User profile, tokens, active organization & branch
│   ├── permissions.ts              # Set of dynamic permission codes assigned to active user
│   ├── posCart.ts                  # Active cart lines, discounts, parked tickets
│   ├── register.ts                 # POS register session, active terminal ID, cash float
│   ├── chat.ts                     # Active channels, unread counts, real-time message cache
│   ├── tickets.ts                  # Support ticket queues, active ticket detail
│   └── settings.ts                 # Tax rules, printer configurations, currency formatting
│
├── layouts/                        # Application layout templates
│   ├── default.vue                 # Standard ERP back-office shell with sidebar & header
│   ├── auth.vue                    # Centered, distraction-free branding card layout for authentication
│   └── settings.vue                # System Settings layout: its own SettingsSidebar (components/layout) replaces the app sidebar on every /settings page
│
├── middleware/                     # Nuxt route guards
│   └── auth.global.ts              # Protects routes, redirects unauthenticated users to /login
│
├── pages/                          # File-system routing
│   ├── index.vue                   # Executive ERP overview dashboard
│   ├── login.vue                   # Cashier PIN & staff email authentication
│   ├── forgot-password.vue         # Password recovery token request
│   ├── reset-password.vue          # NIST SP 800-63B password reset with strength meter
│   ├── profile.vue                 # User credentials, single-device session security & password change
│   │
│   ├── pos/                        # Dedicated fullscreen POS billing counter
│   │   └── index.vue
│   │
│   ├── inventory/
│   │   ├── index.vue               # Stock across all warehouses
│   │   ├── products.vue            # Product catalog & variants
│   │   └── transfers.vue           # Stock movement & in-transit orders
│   │
│   ├── billing/
│   │   ├── invoices.vue            # B2B Tax invoices
│   │   └── quotations.vue          # Estimates and quotes
│   │
│   ├── purchases/
│   │   ├── index.vue               # Purchase orders & vendor bills
│   │   └── grn.vue                 # Goods Received Notes
│   │
│   ├── accounting/
│   │   ├── ledger.vue              # General ledger
│   │   ├── trial-balance.vue       # Trial balance
│   │   └── profit-loss.vue         # P&L statement
│   │
│   ├── collaboration/              # Team Communication & Support Hub
│   │   ├── chat.vue                # Real-time internal team messaging
│   │   └── tickets/
│   │       ├── index.vue           # Ticket management table
│   │       └── [id].vue            # Ticket detail & internal escalation thread
│   │
│   ├── communication/
│   │   └── whatsapp.vue            # WhatsApp messaging center & message logs
│   │
│   └── settings/
│       ├── index.vue               # Settings hub directory & quick navigation cards
│       ├── organization.vue        # Legal trade profile, tax IDs & operating timezone
│       ├── branches.vue            # Store branches, retail outlets & POS stations
│       ├── warehouses.vue          # Stock storage facilities & branch linkages
│       ├── registers.vue           # POS terminals & ESC/POS thermal printer hardware profiles
│       ├── roles.vue               # Dynamic RBAC roles & interactive permission matrix
│       ├── users.vue               # Staff directory, branch access & role assignments
│       ├── uom.vue                 # Unit of measure engine & packaging conversions
│       ├── fiscal-years.vue        # Fiscal year definitions & monthly accounting period locks
│       ├── system.vue              # 4-tier configuration parameters & feature toggles
│       ├── audit-logs.vue          # Security mutation ledger & tamper-evident audit trail
│       └── taxes.vue               # Dynamic Multi-Tax rates & calculation rules
│
├── plugins/                        # Nuxt plugins
│   ├── v-can.ts                    # Custom Vue directive for permission checks (`v-can="'pos:discount'"`)
│   └── websocket.client.ts         # Global WebSocket broker connection for live updates
│
└── types/                          # Shared TypeScript interface definitions
    ├── api.ts                      # Paginated responses & error payloads
    ├── auth.ts                     # User, Role, Dynamic Permission, Tenant
    ├── catalog.ts                  # Product, Variant, SKU, UOM
    ├── pos.ts                      # Cart, LineItem, Tender, PaymentSplit
    ├── inventory.ts                # StockBalance, TransferOrder
    ├── accounting.ts               # Account, JournalEntry
    ├── chat.ts                     # Channel, ChatMessage, Presence
    ├── ticket.ts                   # SupportTicket, TicketComment, SLAStatus
    └── whatsapp.ts                 # WhatsAppMessage, Template, DeliveryStatus
```

---

## 3. Dynamic Permission Directives & Guards

### Custom Directive: `v-can`
To render UI elements conditionally based on dynamic permissions:

```vue
<!-- Only users with 'pos:cart:discount' permission can see this button -->
<button v-can="'pos:cart:discount'" @click="openDiscountModal">
  Apply Discount (F4)
</button>
```

### Script Setup Check with `usePermissions()`:
```typescript
const { can } = usePermissions();

if (!can('inventory:transfer:approve')) {
  showToast({ title: 'Unauthorized', message: 'You cannot approve transfers', type: 'error' });
  return;
}
```

