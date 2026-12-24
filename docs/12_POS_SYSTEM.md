# 💳 Invostar — High-Speed Web POS & Barcode Counter Specification

This document provides the technical requirements, hardware protocols, keyboard shortcuts, and checkout workflows for the **Invostar Web POS**.

---

## 1. Ergonomic Design & Color Palette

The POS screen is designed for high-throughput retail environments (supermarkets, apparel stores, wholesale counters) where transactions must complete in seconds.

- **Branding Tokens:**
  - Header / Accent: `#766a7a`
  - Active Line / Selected Item: `#f3f0f5`
  - High-Contrast Totals: `#0f172a` text on white canvas
  - Quick Payment Buttons: `#766a7a` primary, `#10b981` exact cash
  - Void / Cancel: `#ef4444`

```
┌────────────────────────────────────────────────────────────────────────┐
│ INVOSTAR POS  [Main Store #1]  Register: REG-01  Cashier: Alex [F10]    │ #766a7a
├──────────────────────────────────────┬─────────────────────────────────┤
│ SEARCH: [ Scan Barcode / SKU ] [F1]   │ TICKET #1042        Parked (2)  │
├──────────────────────────────────────┼─────────────────────────────────┤
│ CATEGORIES: [Beverages] [Snacks] ... │ 1. Classic Tee (XL)     $25.00  │
│                                      │    SKU: TS-01-XL  Qty: 2  $50.00│
│ [Item Tile 1]  [Item Tile 2]         │ 2. Denim Jeans (32)     $45.00  │
│ [Item Tile 3]  [Item Tile 4]         │    SKU: DJ-32-BL  Qty: 1  $45.00│
│                                      ├─────────────────────────────────┤
│                                      │ Subtotal:                $95.00 │
│                                      │ Tax (VAT 10%):            $9.50 │
│                                      │ Total Due:              $104.50 │
│                                      ├─────────────────────────────────┤
│                                      │ [F8 Park]   [F4 Disc]  [F9 PAY] │
└──────────────────────────────────────┴─────────────────────────────────┘
```

---

## 2. Hardware Barcode Scanner Integration (Wedge Mode)

### 2.1 The Scanner Wedge Challenge
Standard USB and Bluetooth 1D/2D barcode scanners operate as **Human Interface Devices (HID Keyboard Wedge)**:
- They send characters to the browser as simulated keyboard events followed by an `Enter` key.
- If an input field is not focused, the characters might be lost.
- If an input field *is* focused, the barcode might accidentally be typed into a quantity or price field.

### 2.2 Global Burst-Detection Algorithm
Invostar implements an intelligent global window keydown listener in `useBarcodeScanner.ts`:
1. **Timing Window:** Human typists average $100\text{ms}$–$200\text{ms}$ between keystrokes. Barcode scanners blast characters at $5\text{ms}$–$30\text{ms}$ per character.
2. **Buffer Collection:** Keystrokes arriving within a threshold ($\Delta t < 40\text{ms}$) are intercepted and appended to an internal buffer.
3. **Termination:** Upon receiving the `Enter` key (`keyCode: 13`), if the accumulated buffer length $\ge 4$ characters, it is recognized as a valid barcode scan.
4. **Action:** The event is prevented from bubbling to prevent form submission, the buffer is dispatched to the active cart store (`posCart.addItemByBarcode(code)`), and an audio feedback beep is triggered.

```typescript
// Algorithm snippet in frontend/composables/useBarcodeScanner.ts
let barcodeBuffer = '';
let lastKeyTime = 0;
const SCAN_TIMEOUT_MS = 40; // Max time between scanner characters

export function useBarcodeScanner(onScan: (barcode: string) => void) {
  const handleKeyDown = (e: KeyboardEvent) => {
    const now = Date.now();
    
    // Ignore function keys, modifier keys
    if (e.key.length > 1 && e.key !== 'Enter') return;

    if (now - lastKeyTime > SCAN_TIMEOUT_MS) {
      barcodeBuffer = ''; // Reset buffer if delay exceeds threshold
    }
    lastKeyTime = now;

    if (e.key === 'Enter') {
      if (barcodeBuffer.length >= 4) {
        e.preventDefault();
        e.stopPropagation();
        onScan(barcodeBuffer);
        barcodeBuffer = '';
      }
    } else {
      barcodeBuffer += e.key;
    }
  };

  onMounted(() => window.addEventListener('keydown', handleKeyDown, true));
  onUnmounted(() => window.removeEventListener('keydown', handleKeyDown, true));
}
```

---

## 3. Keyboard Shortcut Map (Keyboard-First POS)

Cashiers can operate the entire checkout process without touching the mouse:

| Key | Action | Behavior |
| :--- | :--- | :--- |
| **`F1`** | Focus Product Search | Immediately focuses search bar for manual SKU/name entry |
| **`F2`** | Edit Item Quantity | Modifies the quantity of the currently selected cart line |
| **`F3`** | Edit Line Price | Manager-permitted price override |
| **`F4`** | Apply Discount | Opens discount modal (percentage or fixed amount) |
| **`F5`** | Refresh Catalog Cache | Syncs offline product prices from server |
| **`F7`** | Quick Customer Lookup | Focuses customer phone number / loyalty search |
| **`F8`** | Hold / Park Cart | Parks current ticket and opens a fresh blank order |
| **`F9`** | Pay / Checkout | Opens the Multi-Tender Payment Dialog |
| **`F10`**| View Parked Carts | Displays modal of held tickets to resume |
| **`Esc`** | Cancel / Close Modal | Dismisses current open modal or clears current search |
| **`Delete`** | Remove Line Item | Removes currently selected product from cart |

---

## 4. Frictionless Guest Checkout (Zero Customer Restriction)

A primary bottleneck in retail POS systems is forced customer data collection. Invostar enforces a **frictionless guest-first rule**:
- **Default State:** Every new POS cart defaults to **`Guest / Walk-In Customer`**.
- **Zero Required Fields:** Cashiers can scan barcodes and press `F9` (Pay) immediately without entering a customer name, phone number, or email.
- **Optional Customer Attachment (`F7`):** If a customer wishes to earn loyalty points, use store credit, or receive a **WhatsApp digital receipt**, the cashier can press `F7` to search by phone number or scan a customer loyalty barcode. Attaching a customer is completely non-blocking.

---

## 5. Packaging UOM Selection in Cart

Products with multiple packaging conversions display an interactive UOM badge on the cart line:
- Cashier can click the unit pill (e.g. `[PCS ▾]`) or press a shortcut to toggle packaging units: `Piece` $\leftrightarrow$ `Box (12 pcs)` $\leftrightarrow$ `Carton (144 pcs)`.
- **Instant Price Recalculation:** The line total updates immediately based on the selected UOM's explicit price override or conversion multiplier.
- **Inventory Safeguard:** The inventory service automatically translates the transaction into the Base Stocking UOM to ensure exact stock ledger deductions.

---

## 6. Live Promotions, Coupons & BXGY Badges

1. **Automatic BXGY Triggers:** When items in the cart satisfy a promotion (e.g., customer adds 3 qualifying sodas under "Buy 2 Get 1 Free"), the cart line automatically renders a green/purple discount badge: `🎉 Promo Applied: 1 Free Unit (-$2.50)`.
2. **Coupon Code Input (`F4`):** Cashier opens the discount dialog, types an active coupon code (e.g., `SAVE15`), and the cart immediately reflects the order-level discount and recalculated tax bases.
3. **Price Floor Guardrails:** If a discount breaches the item's minimum price floor, the POS prompts for manager authorization.

---

## 7. Multi-Cart Parking (Hold & Recall)

In busy retail counters, a customer may realize they forgot an item and walk away to find it. The cashier cannot make the queue wait:
- **Park Cart (`F8`):** The entire active ticket (items, customer details, applied discounts) is saved to local Pinia state and browser `IndexedDB`.
- **Blank Ticket:** A new clean ticket is mounted immediately for the next customer.
- **Recall Cart (`F10`):** Parked orders show timestamp, item count, and customer name. Clicking any parked order restores it into the active workspace.

---

## 8. Multi-Tender Split Payment Modal

When `F9` (Pay) is triggered:
1. Displays **Total Due**, **Amount Paid**, and **Remaining Balance**.
2. **Payment Tenders:**
   - **Cash:** Includes quick-cash denomination buttons:
     - Exact Amount
     - Round up to nearest \$10, \$20, \$50, \$100
     - Shows dynamic **Change Due** in large green typography.
   - **Credit/Debit Card:** Integrates card terminal or records transaction reference code.
   - **Dynamic QR Code:** Generates a real-time payment QR code (e.g., UPI or digital wallet) on screen.
   - **Customer Credit:** Deducts balance from customer's account if credit limits permit.
3. Split amounts are supported (e.g., \$50 Cash + \$54.50 Card).

---

## 6. ESC/POS Thermal Receipt Printing

Invostar supports direct 80mm and 58mm thermal receipts using the industry-standard **ESC/POS** byte protocol:

### Receipt Layout Specification
```
                 INVOSTAR RETAIL
             Downtown Flagship Store
              123 Commercial Avenue
                Tel: +1-555-0199
================================================
Receipt: #ORD-20261015-0042
Date: 2026-10-15 11:42:09      Cashier: Alex
Register: REG-01              Branch: Main Store
================================================
ITEM                   QTY    PRICE       TOTAL
------------------------------------------------
Classic Cotton Tee       2    25.00       50.00
Denim Jeans (32)         1    45.00       45.00
------------------------------------------------
Subtotal:                                 95.00
Discount:                                  0.00
VAT (10%):                                 9.50
------------------------------------------------
TOTAL DUE:                              $104.50
================================================
PAYMENT SUMMARY:
Cash Tendered:                          $100.00
Card (Visa *4242):                        $4.50
Change Given:                             $0.00
================================================
Tax Details:
Tax Code        Net        Tax        Gross
VAT 10%       95.00       9.50       104.50
------------------------------------------------
            THANK YOU FOR SHOPPING!
          Please retain for exchanges
             || | |||| |||||| |||| | ||
                 ORD-20261015-0042
```

### Hardware Output Channels
1. **Network / Ethernet ESC/POS Printer:** Sends raw bytes directly via TCP socket from backend or client proxy.
2. **WebUSB / WebSerial:** Direct browser-to-USB thermal printer connection via modern Chrome/Edge APIs.
3. **Browser Standard Print Dialog:** Formatted HTML receipt fallback.
4. **Cash Drawer Kick:** Emits standard ESC/POS impulse command `ESC p 0 25 250` (`0x1B, 0x70, 0x00, 0x19, 0xFA`) via printer's RJ11 port.

---

## 7. Shift Management & Day-End Z-Report

1. **Shift Opening:** Cashier enters opening cash drawer float (e.g. \$150.00).
2. **During Shift:** Cashier records cash drops (safe transfers) and paid-out petty expenses.
3. **Shift Closing (Z-Report):**
   - Cashier enters physical cash counted.
   - System calculates expected cash:
     $$\text{Expected} = \text{Opening Float} + \text{Cash Sales} - \text{Cash Refunds} - \text{Safe Drops}$$
   - Computes **Variance** (Overage / Shortage).
   - Generates immutable Z-Report and automatically flags discrepancies to the store manager.

---

## 8. POS Sales Returns, Item Exchanges & Refund Processing

Invostar supports fast, fraud-resistant returns and exchanges directly at the cashier counter:

```mermaid
graph TD
    StartReturn["Customer Initiates Return at POS"] --> HasReceipt{Has Original Receipt?}
    
    HasReceipt -->|Yes (Scanned Barcode / F6 Search)| LoadOrder["Load Original pos_order & Line Items"]
    HasReceipt -->|No (Lost Receipt / Guest)| StepUpAuth["Prompt Manager Step-Up PIN (F3 Override)"]
    StepUpAuth --> ResolveLowestPrice["Resolve Lowest 30-Day Variant Price"]
    
    LoadOrder & ResolveLowestPrice --> SelectItems["Select Return Items, Quantities & Reason Codes"]
    SelectItems --> ChooseDisposition{"Inventory Condition / Disposition"}
    
    ChooseDisposition -->|Sellable Condition| RestockWH["Auto-Restock to Warehouse Stock Levels"]
    ChooseDisposition -->|Defective / Damaged| QuarantineWH["Route to Damaged Quarantine Stockroom"]
    ChooseDisposition -->|Scrap / Spoiled| WriteOffLoss["Post Inventory Shrinkage Loss"]
    
    RestockWH & QuarantineWH & WriteOffLoss --> RefundTender{"Select Refund Tender"}
    RefundTender --> CashRefund["Cash Refund (Register Drawer Kick)"]
    RefundTender --> CardReversal["EMV Terminal Card Token Reversal"]
    RefundTender --> StoreCredit["Issue Digital Store Credit Voucher (WhatsApp/Barcode)"]
    RefundTender --> CrossSale["Add Exchange Items to Active Cart (Pay Difference)"]
    
    CashRefund & CardReversal & StoreCredit & CrossSale --> PrintSlip["Print Thermal Return Slip + Auto-Post Reversing Journal"]
```

### 8.1 Return Ingestion Pathways
1. **Receipted Returns (Standard):**
   - Cashier scans the barcode printed at the bottom of the original receipt (`ORD-20261015-0042`) or presses `F6` to search by receipt number, customer phone number, or last 4 digits of payment card.
   - The UI loads all line items, purchased quantities, applied discounts, and tax rates.
2. **Unreceipted / Guest Returns:**
   - Permitted only with **Manager Step-Up Authorization** (PIN or RFID badge).
   - The item selling price automatically resolves to the lowest promotional price within the last 30 days to protect store margins against price fluctuation fraud.

### 8.2 Line Item Validation & Reason Codes
- **Return Quantity Guardrail:** The system enforces that $\text{Return Qty} \le \text{Purchased Qty} - \text{Prior Returns}$. Over-returning is strictly blocked.
- **Mandatory Reason Codes:**
  - `defective` (Manufacturing defect)
  - `wrong_size` (Apparel / footwear exchange)
  - `customer_dissatisfaction` (Customer changed mind)
  - `expired_spoiled` (Perishable goods)

### 8.3 Inventory Restocking & Quality Disposition
For every returned item line, the cashier or supervisor selects the condition:
- **Restock to Inventory (`restock`):** The Base UOM quantity is immediately restored to the active store warehouse (`stock_levels.quantity_on_hand`), and an immutable `stock_ledger_entries` movement is posted.
- **Quarantine Damaged (`quarantine_damaged`):** Transferred into a secondary damaged stockroom, preparing it for vendor RMA claim or supplier debit note.
- **Immediate Write-off (`write_off`):** Stock quantity is discarded, and an inventory shrinkage journal entry is posted to the General Ledger.

### 8.4 Refund Tender Options & Cart Exchanges
1. **Cash Refund:** Deducts cash from the active cashier session's drawer and sends the ESC/POS drawer kick pulse.
2. **Card Reversal:** Dispatches a refund command via the integrated EMV terminal using the original payment transaction token (`txn_ref_code`) without asking the customer for their card number.
3. **Store Credit / Digital Voucher:** Generates a unique single-use store credit voucher with a scannable barcode; dispatches voucher code directly to the customer's WhatsApp.
4. **Immediate Counter Exchange (Cross-Sale):**
   - The cashier adds new items to the active cart while processing the return.
   - The cart displays positive (new items) and negative (returned items) lines simultaneously.
   - If the new item is more expensive, the customer pays the difference; if less expensive, change/store credit is issued.

### 8.5 Automated Accounting Ledger Reversal
Every finalized return creates an immutable, balanced reversing journal entry:
$$\sum \text{Debits} = \sum \text{Credits}$$

```
Debit:  4010 Sales Revenue             $45.00  (Reverses gross revenue)
Debit:  2020 Tax Output Payable (VAT)   $4.50  (Reverses tax liability)
Credit: 1010 Cash on Hand / Card / Credit      $49.50  (Funds refunded to customer)

-- If inventory was restocked to warehouse:
Debit:  1040 Inventory Asset           $22.00  (Restores inventory valuation)
Credit: 5010 Cost of Goods Sold (COGS)         $22.00  (Reverses cost of goods sold)
```

---

## 9. Offline POS Survivability & Background Sync Engine

Physical checkout counters cannot cease operation during internet dropouts or local network partition events. Invostar provides an **Offline-First Local Survivability Architecture** that enables uninterrupted barcode scanning, cash tendering, and thermal receipt printing when completely disconnected from the backend.

```mermaid
graph TD
    subgraph ClientTerminal ["POS Terminal (Browser / Desktop)"]
        Scanner["Hardware Barcode Scanner"]
        Cart["posCart Pinia Store"]
        IDB[(IndexedDB Local Store)]
        SW["Service Worker Cache"]
        SyncQueue[(Offline Transaction Queue)]
        NetDetector["Online / Offline Event Listener"]
    end

    subgraph BackendGateway ["Invostar Microservices Gateway"]
        SyncAPI["POST /api/v1/pos/sync/batch"]
        POSSvc["POS Service"]
        InvSvc["Inventory Service"]
        LedgerSvc["Accounting Ledger Service"]
    end

    Scanner --> Cart
    Cart -->|Persist Locally| IDB
    SW -->|Serve Assets & Catalog| Cart
    Cart -->|Finalize Offline Sale| SyncQueue

    NetDetector -->|Online Detected| SyncQueue
    SyncQueue -->|Batch Flush (Idempotency Key)| SyncAPI
    SyncAPI --> POSSvc
    POSSvc --> InvSvc
    POSSvc --> LedgerSvc
```

### 9.1 Local Client Storage Architecture
- **Web Browser (PWA):** Powered by `IndexedDB` wrapped via `idb-keyval` or `Dexie.js`, coordinated with a Service Worker that intercepts API requests for the catalog and static assets.
- **Desktop Application (Tauri / Electron):** Embedded local `SQLite` database providing ultra-fast local disk access.
- **Pre-Cached Dataset (Synchronized on Cashier Login):**
  - Active store SKU catalog, variants, barcodes, and packaging UOM conversion rules.
  - Active promotions, volume discounts, coupons, and BXGY rules.
  - Active tax jurisdiction codes and rounding rules.
  - Customer directory and registered store accounts.
  - Cashier authorization credentials (Argon2id local hash check for manager step-up overrides).

### 9.2 Offline Sequential Receipt Generation
To guarantee invoice sequence integrity without a centralized database connection:
- **Receipt Numbering Format:** `OFF-[TERMINAL_CODE]-[YYYYMMDD]-[SEQUENCE]` (e.g. `OFF-REG01-20261015-0001`).
- **Cryptographic Hash Chaining:** Every offline sale computes a SHA-256 hash of `(prev_receipt_hash + receipt_id + total_amount + timestamp)`. This prevents client-side transaction fabrication or tampering during offline mode.

### 9.3 Permitted Offline Tenders & Fallbacks
1. **Cash Tendering:** 100% unrestricted with exact change calculations and thermal cash drawer kick.
2. **Customer Store Account:** Permitted up to the customer's offline credit limit pre-cached during the last sync.
3. **Card Reader Fallback (Store-and-Forward / Mock Mode):**
   - For environments without direct cloud EMV readers, the system records the transaction as `card_offline_pending` with authorization code entered manually from the standalone merchant bank terminal.
   - In test/development environments, a mock payment simulator completes the payment instantly.

### 9.4 Background Synchronization Protocol
- **Heartbeat & Liveness Probe:** A lightweight HTTP ping (`GET /api/v1/health`) executes every 5 seconds.
- **Visual Status Pill:**
  - 🟢 **Online:** Real-time WebSocket connection active.
  - 🟡 **Offline Mode:** Displays pending sync count (e.g., `Offline (7 sales queued)`).
  - 🔵 **Syncing:** Animated icon indicating background payload transmission.
- **Batch Upload API:**
  - Endpoint: `POST /api/v1/pos/sync/batch`
  - Payload contains an array of serialized sales orders, line items, tenders, and client timestamps.
  - **Idempotency Key:** Each transaction is tagged with a client-generated UUID (`sync_id`). If network drops mid-sync, resending the batch is safe. *Implemented as:* `pos_offline_sync_logs` has `UNIQUE(organization_id, sync_id)`; checkout takes a per-`sync_id` advisory lock, and a repeated id returns the original order (HTTP 200) without touching stock or the journal. Non-UUID ids from older queues are hashed to a stable UUID. Live (online) checkout uses the same `sync_id`, so a sale queued after a network failure cannot be double-counted.
  - **Result shape:** `{ processed_count, created_count, duplicate_count, failed: [{sync_id, code, message}] }`. Each order is processed in its own transaction; the client removes only accepted orders and keeps rejected ones queued.

### 9.5 Inventory Overdraft & Conflict Resolution
When offline sales are reconciled against real-time backend inventory:
- **Zero-Disruption Principle:** The physical checkout has already occurred and goods have left the counter; the backend **must not** reject synced sales due to low stock.
- **Overdraft Processing:** If stock is depleted, the backend posts a negative balance or an automated "Offline Adjustment Variance" entry.
- **Discrepancy Audit Log:** Sync discrepancies are recorded in `pos_offline_sync_logs` for store manager review, alerting the warehouse team of unexpected shrinkage or unrecorded receipts.
- **Preserved Accounting Timestamp:** Reconciled journal entries are posted with the **original client transaction timestamp** rather than the sync arrival time, preserving financial year and period lock integrity. *(Not yet implemented: the order's `created_at` keeps the client time, but the journal entry date is the sync date. Tracked as Task 9.6.)*

> **Implementation status (2026-11-28):** offline orders are accepted even when the shift has since closed and even when they overdraw stock; an overdraft is recorded as `status = overdraft_flagged` with `inventory_variance_qty` in `pos_offline_sync_logs`. Online checkout, by contrast, rejects an oversell with `409 INSUFFICIENT_STOCK` unless `pos.prevent_negative_stock` is `false` (resolved register, then branch, then organization; default `true`).

---

## 10. Shift & Checkout API Contract (as implemented)

All amounts are exact decimals; the organization and cashier always come from the authenticated identity, never from the request.

| Endpoint | Behavior |
| :--- | :--- |
| `POST /api/v1/pos/sessions/open` (`pos:session:open`) | Opens a shift for the caller on an active register of their organization. `409 SESSION_ALREADY_OPEN` if the register already has an open shift (enforced by a partial unique index). |
| `GET /api/v1/pos/sessions/active` | The caller's open shift (optionally `?register_id=`) with running totals computed from stored orders: cash sales (net of change), non-cash sales, safe drops. `404 NO_ACTIVE_SESSION` when none. |
| `POST /api/v1/pos/sessions/safe-drop` (`pos:session:safe_drop`) | Records a drop in `pos_safe_drops`; only the shift owner (or a superadmin) on an open shift. |
| `POST /api/v1/pos/sessions/close` (`pos:session:close`) | Expected cash = opening float + cash sales - cash refunds - safe drops; stores counted, expected and variance. `409 SESSION_CLOSED` if already closed. |
| `POST /api/v1/pos/orders` | One transaction: validates payments cover the total (change only against cash tendered) -> locks the session -> resolves every variant inside the tenant -> writes `pos_orders`, `pos_order_items` (base-UOM quantity), `pos_order_payments` (cash rows store the amount kept after change; `tendered_amount` keeps what was handed over) -> deducts stock in stable variant order with `SELECT ... FOR UPDATE` and one `stock_ledger_entries` row per deduction -> posts the journal (`PostSaleTx`: Dr cash, Cr POS revenue, Cr sales-tax payable) -> records the `sync_id`. Any failure rolls everything back. Branch and warehouse come from the register. |
| `GET /api/v1/pos/orders` (`pos:order:view`) | Order history, newest first: `page`, `per_page` (max 100), `search` (receipt number or customer). Includes `returned_amount`. |
| `GET /api/v1/pos/orders/{id}` (`pos:order:view`) | Receipt detail, scoped to the organization (`404` for another tenant's order). Each line has `id`, `returned_quantity` and `charged_total`. |
| `POST /api/v1/pos/orders/{id}/return` (`pos:return:process`) | Body: `request_id` (retry key), `session_id` (the caller's open shift), `refund_method` (`cash`, `card`, `qr`), `reason`, `items[{order_item_id, quantity, inventory_action}]`. Refunds are computed from what was charged; returned quantity can never exceed sold. `restock` puts stock back into the shift's warehouse (composites restore their components) and reverses COGS; `quarantine_damaged` and `write_off` do not. Posts Dr POS revenue, Dr sales-tax payable, Cr cash (1010) or bank (1020). The order stays `completed`. |
| `POST /api/v1/pos/sync/batch` | Offline orders; see section 9.4 and 9.5. |

Stock rules: service products deduct nothing; composite products with `auto_explode_in_pos` deduct their components (quantity x component quantity) instead of themselves; quantities for the same variant across lines are combined before locking.

Known limitations: order history and returns are organization-scoped, not branch-scoped; a composite line sold before migration `000014` cannot be restocked automatically; no exchanges and no refunds to store credit.

