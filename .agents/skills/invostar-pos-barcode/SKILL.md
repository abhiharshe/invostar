---
name: invostar-pos-barcode
description: >-
  Workflows, hardware protocols, and implementation guidelines for the Invostar
  High-Speed Web POS, USB/Bluetooth barcode scanner wedge listener, keyboard shortcuts,
  and ESC/POS thermal receipt printing.
---

# Invostar POS & Barcode Scanner Integration Skill

Use this skill when developing, refactoring, or testing the Point of Sale (POS) counter, barcode scanning listeners, keybindings, cart calculations, or receipt printing.

---

## 1. Barcode Scanner Keyboard Wedge Handling

Most retail 1D/2D barcode scanners emulate keyboard typing followed by an `Enter` character.

### Algorithm Rules:
1. Listen on `window.addEventListener('keydown', handleKeyDown, true)` using the **capturing phase** to intercept scanner events before active input elements swallow them.
2. Track timestamp delta between keystrokes:
   - If $\Delta t \le 40\text{ms}$, append character to `barcodeBuffer`.
   - If $\Delta t > 40\text{ms}$, reset `barcodeBuffer` to the new character (signifying human typing).
3. On `Enter` key:
   - If `barcodeBuffer.length >= 4`, it is a valid scan.
   - Call `e.preventDefault()` and `e.stopPropagation()`.
   - Dispatch to `posCart.addItemByBarcode(barcodeBuffer)`.
   - Clear the buffer.

---

## 2. Cashier Hotkey Map

Implement shortcuts using `useKeybindings.ts`:

- `F1`: Focus search input.
- `F2`: Edit selected line quantity.
- `F4`: Apply line or cart discount.
- `F8`: Park/Hold current ticket.
- `F9`: Trigger Payment Modal.
- `F10`: Open Parked Carts drawer.
- `Esc`: Close open modal / cancel action.

**Important:** Always call `e.preventDefault()` for registered `F1`–`F12` keys to prevent browser default behaviors (e.g., F1 Opening Chrome Help).

---

## 3. Cart State Invariants (`posCart` Pinia Store)

1. **Item Merging:** If a scanned barcode matches an existing variant in the cart and no custom line-item discount is applied, increment `quantity` by 1 instead of adding a redundant row.
2. **Precision:** Compute line subtotals with exact cents:
   $$\text{Subtotal} = \text{round}((\text{Unit Price} \times \text{Quantity}) - \text{Line Discount})$$
3. **Parked Carts:** Must store full order snapshots including items, timestamp, cashier ID, and customer ID.

---

## 4. ESC/POS Printing & Cash Drawer Kick

When formatting thermal receipts:
1. Initialize printer: `0x1B, 0x40` (`ESC @`).
2. Center align header: `0x1B, 0x61, 0x01` (`ESC a 1`).
3. Set double height for total: `0x1B, 0x21, 0x10`.
4. Cut paper: `0x1D, 0x56, 0x41, 0x00` (`GS V 65 0`).
5. **Cash Drawer Pulse:** `0x1B, 0x70, 0x00, 0x19, 0xFA` (`ESC p 0 25 250`).

