import { describe, it, expect, beforeEach, vi } from 'vitest'
import { setActivePinia, createPinia } from 'pinia'
import { usePosCartStore } from '../../stores/posCart'
import { useRegisterStore } from '../../stores/register'
import { getStoredOfflineOrders, resetStorageForTesting } from '../../utils/posIndexedDB'

// Checkout requires an open shift; these tests are about checkout itself, so start with one.
function giveOpenShift() {
  useRegisterStore().session = {
    id: '0b9f2c47-5a1e-4c55-8a39-2f7e1d9b0002',
    registerId: '7a3f6a52-6c1f-4f0e-9d0e-0d3d6f1c0001',
    registerCode: 'REG-01',
    cashierName: 'Test Cashier',
    openingFloat: 100,
    status: 'open',
    openedAt: new Date().toISOString(),
    totalCashSales: 0,
    totalCardSales: 0,
    totalSafeDrops: 0,
    totalCashRefunds: 0,
  }
}

describe('usePosCartStore', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    resetStorageForTesting()
    vi.clearAllMocks()
  })

  it('initializes with empty cart and default customer', () => {
    const cart = usePosCartStore()
    expect(cart.items).toHaveLength(0)
    expect(cart.customer.name).toBe('Guest / Walk-In Customer')
    expect(cart.subtotal).toBe(0)
    expect(cart.totalDue).toBe(0)
  })

  it('adds items and calculates subtotal, tax, and total due correctly', () => {
    const cart = usePosCartStore()

    cart.addItem({
      variantId: 'v1001',
      productId: 'p1001',
      sku: 'TEE-BLK-M',
      name: 'Black Crewneck Tee',
      barcode: '8901234567890',
      basePrice: 20.00,
    }, 'PCS', 2)

    expect(cart.items).toHaveLength(1)
    expect(cart.items[0].quantity).toBe(2)
    expect(cart.items[0].price).toBe(20.00)
    expect(cart.items[0].subtotal).toBe(40.00)
    expect(cart.subtotal).toBe(40.00)

    // Standard 10% VAT
    expect(cart.taxTotal).toBe(4.00)
    expect(cart.totalDue).toBe(44.00)
  })

  it('updates quantities and recalculates lines accurately', () => {
    const cart = usePosCartStore()

    cart.addItem({
      variantId: 'v1001',
      productId: 'p1001',
      sku: 'TEE-BLK-M',
      name: 'Black Crewneck Tee',
      barcode: '8901234567890',
      basePrice: 20.00,
    })

    cart.updateQuantity(0, 5)
    expect(cart.items[0].quantity).toBe(5)
    expect(cart.subtotal).toBe(100.00)
    expect(cart.totalDue).toBe(110.00) // $100 + 10% VAT

    // Removing when quantity set to 0
    cart.updateQuantity(0, 0)
    expect(cart.items).toHaveLength(0)
    expect(cart.subtotal).toBe(0)
  })

  it('handles UOM packaging switching and bundle overrides', () => {
    const cart = usePosCartStore()

    cart.addItem({
      variantId: 'v1002',
      productId: 'p1002',
      sku: 'SODA-CAN',
      name: 'Sparkling Soda 330ml',
      barcode: '8909999111122',
      basePrice: 2.00,
      packagingUnits: [
        { id: 'uom-pcs', name: 'Piece', code: 'PCS', conversionFactor: 1, priceOverride: 2.00 },
        { id: 'uom-box', name: 'Box (6 pcs)', code: 'BOX', conversionFactor: 6, priceOverride: 10.00 },
      ],
    }, 'PCS', 1)

    expect(cart.items[0].price).toBe(2.00)

    // Switch to BOX
    cart.updateUOM(0, 'BOX')
    expect(cart.items[0].uomCode).toBe('BOX')
    expect(cart.items[0].price).toBe(10.00)
    expect(cart.subtotal).toBe(10.00)
  })

  it('evaluates promotions and applies promotional discount', async () => {
    const cart = usePosCartStore()

    // Mock promotion engine API response
    ;(globalThis as any).$fetch = vi.fn().mockResolvedValue({
      success: true,
      data: {
        original_subtotal: 100,
        total_discount: 15,
        final_subtotal: 85,
        applied_discounts: [
          {
            promotion_id: 'promo-1',
            promotion_name: 'Summer Markdown 15%',
            discount_type: 'percentage_discount',
            amount: 15,
            description: '15% off summer apparel',
          },
        ],
        coupon_valid: true,
        coupon_message: 'Coupon promo applied',
      },
    })

    cart.addItem({
      variantId: 'v1001',
      productId: 'p1001',
      sku: 'HOODIE-GRY',
      name: 'Classic Gray Hoodie',
      barcode: '8901111222233',
      basePrice: 50.00,
    }, 'PCS', 2)

    await cart.evaluatePromotions()

    expect(cart.promotionalDiscountAmount).toBe(15)
    expect(cart.discountTotal).toBe(15)
    expect(cart.subtotal).toBe(100)
    // Base after discount: $100 - $15 = $85
    // 10% tax on $85 = $8.50
    expect(cart.taxTotal).toBe(8.50)
    expect(cart.totalDue).toBe(93.50)
    expect(cart.appliedDiscounts).toHaveLength(1)
  })

  it('supports coupon code validation, application, and removal', async () => {
    const cart = usePosCartStore()

    ;(globalThis as any).$fetch = vi.fn().mockResolvedValue({
      success: true,
      data: {
        original_subtotal: 100,
        total_discount: 10,
        final_subtotal: 90,
        applied_discounts: [],
        coupon_valid: true,
        coupon_message: 'Coupon WELCOME10 applied successfully',
      },
    })

    cart.addItem({
      variantId: 'v1001',
      productId: 'p1001',
      sku: 'AP-01',
      name: 'Item 1',
      barcode: '111111',
      basePrice: 100.00,
    })

    const valid = await cart.applyCoupon('WELCOME10')
    expect(valid).toBe(true)
    expect(cart.appliedCoupon).toBe('WELCOME10')
    expect(cart.couponValid).toBe(true)

    // Remove coupon
    ;(globalThis as any).$fetch = vi.fn().mockResolvedValue({
      success: true,
      data: {
        original_subtotal: 100,
        total_discount: 0,
        final_subtotal: 100,
        applied_discounts: [],
        coupon_valid: false,
      },
    })

    await cart.removeCoupon()
    expect(cart.appliedCoupon).toBeNull()
    expect(cart.couponValid).toBe(false)
  })

  it('uses each product tax rate and pays an exact split without leftover cents', () => {
    const cart = usePosCartStore()
    cart.addItem({ variantId: 'a', productId: 'a', sku: 'A', name: 'A', barcode: '1', basePrice: 0.1, taxRate: 0 }, 'PCS', 3)
    cart.addItem({ variantId: 'b', productId: 'b', sku: 'B', name: 'B', barcode: '2', basePrice: 10, taxRate: 15 })
    expect(cart.taxTotal).toBe(1.5)
    expect(cart.totalDue).toBe(11.8)

    cart.addPayment('cash', 0.1)
    cart.addPayment('cash', 0.2)
    cart.addPayment('card', 11.5)
    expect(cart.totalPaid).toBe(11.8)
    expect(cart.remainingDue).toBe(0)
    expect(cart.changeDue).toBe(0)
  })

  it('handles cart parking and recall operations seamlessly', () => {
    const cart = usePosCartStore()

    cart.addItem({
      variantId: 'v1001',
      productId: 'p1001',
      sku: 'AP-01',
      name: 'Item 1',
      barcode: '111111',
      basePrice: 50.00,
    })

    expect(cart.items).toHaveLength(1)

    const parked = cart.parkActiveCart()
    expect(parked).not.toBeNull()
    expect(cart.parkedCarts).toHaveLength(1)
    expect(cart.items).toHaveLength(0) // Active cart cleared

    // Recall
    const recalled = cart.recallParkedCart(parked!.id)
    expect(recalled).toBe(true)
    expect(cart.items).toHaveLength(1)
    expect(cart.parkedCarts).toHaveLength(0)
  })

  it('supports split tender payments and computes change accurately', () => {
    const cart = usePosCartStore()

    cart.addItem({
      variantId: 'v1001',
      productId: 'p1001',
      sku: 'AP-01',
      name: 'Item 1',
      barcode: '111111',
      basePrice: 100.00,
    })

    // Total due is $110.00 ($100 subtotal + $10 VAT)
    expect(cart.totalDue).toBe(110.00)

    cart.addPayment('cash', 60.00)
    expect(cart.totalPaid).toBe(60.00)
    expect(cart.remainingDue).toBe(50.00)
    expect(cart.changeDue).toBe(0.00)

    cart.addPayment('card', 60.00, 'AUTH-998822')
    expect(cart.totalPaid).toBe(120.00)
    expect(cart.remainingDue).toBe(0.00)
    expect(cart.changeDue).toBe(10.00)
  })

  it('handles offline checkout and queues order for sync and persistent storage', async () => {
    const cart = usePosCartStore()
    giveOpenShift()
    cart.isOnline = false

    cart.addItem({
      variantId: 'v1001',
      productId: 'p1001',
      sku: 'AP-01',
      name: 'Item 1',
      barcode: '111111',
      basePrice: 50.00,
    })
    cart.addPayment('cash', 55.00)

    const result = await cart.completeCheckout()
    expect(result.success).toBe(true)
    expect(result.isOffline).toBe(true)
    expect(result.receiptNumber).toContain('OFF-')
    expect(cart.offlineQueue).toHaveLength(1)
    expect(cart.items).toHaveLength(0)

    // Verify order is persisted in IndexedDB / storage
    const stored = await getStoredOfflineOrders()
    expect(stored).toHaveLength(1)
    expect(stored[0].receiptNumber).toBe(result.receiptNumber)
  })

  it('hydrates offline orders from persistent storage across store reinitializations', async () => {
    const cart1 = usePosCartStore()
    giveOpenShift(cart1)
    cart1.isOnline = false

    cart1.addItem({
      variantId: 'v1001',
      productId: 'p1001',
      sku: 'AP-01',
      name: 'Item 1',
      barcode: '111111',
      basePrice: 50.00,
    })
    cart1.addPayment('cash', 55.00)
    await cart1.completeCheckout()

    // Simulate page reload by resetting active pinia
    setActivePinia(createPinia())
    const cart2 = usePosCartStore()
    expect(cart2.offlineQueue).toHaveLength(0)

    await cart2.loadOfflineQueue()
    expect(cart2.offlineQueue).toHaveLength(1)
    expect(cart2.offlineQueue[0].items[0].sku).toBe('AP-01')
  })

  it('syncs offline queue with backend and clears persistent storage', async () => {
    const cart = usePosCartStore()
    giveOpenShift()
    cart.isOnline = false

    cart.addItem({
      variantId: 'v1001',
      productId: 'p1001',
      sku: 'AP-01',
      name: 'Item 1',
      barcode: '111111',
      basePrice: 50.00,
    })
    cart.addPayment('cash', 55.00)
    await cart.completeCheckout()

    expect(cart.offlineQueue).toHaveLength(1)

    ;(globalThis as any).$fetch = vi.fn().mockResolvedValue({
      success: true,
      data: {
        processed_count: 1,
      },
    })

    const syncRes = await cart.syncOfflineQueue()
    expect(syncRes.synced).toBe(1)
    expect(cart.offlineQueue).toHaveLength(0)

    const stored = await getStoredOfflineOrders()
    expect(stored).toHaveLength(0)
  })

  it('handles online checkout and sends order to POS API', async () => {
    const cart = usePosCartStore()
    giveOpenShift()
    cart.isOnline = true

    const fetchMock = vi.fn().mockResolvedValue({
      success: true,
      data: {
        id: 'ord-12345',
        order_number: 'POS-20261123-9999',
      },
    })
    ;(globalThis as any).$fetch = fetchMock

    cart.addItem({
      variantId: 'v1001',
      productId: 'p1001',
      sku: 'AP-01',
      name: 'Item 1',
      barcode: '111111',
      basePrice: 50.00,
    })
    cart.addPayment('cash', 55.00)

    const result = await cart.completeCheckout()
    expect(result.success).toBe(true)
    expect(result.isOffline).toBe(false)
    expect(result.receiptNumber).toBe('POS-20261123-9999')
    expect(fetchMock).toHaveBeenCalledWith(
      '/api/v1/pos/orders',
      expect.objectContaining({
        method: 'POST',
        body: expect.objectContaining({
          subtotal: 50,
          customer_name: 'Guest / Walk-In Customer',
          items: expect.arrayContaining([
            expect.objectContaining({
              sku: 'AP-01',
              unit_price: 50,
            }),
          ]),
        }),
      }),
    )
    expect(cart.items).toHaveLength(0)
    expect(cart.payments).toHaveLength(0)
  })
})
