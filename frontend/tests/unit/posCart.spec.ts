import { describe, it, expect, beforeEach } from 'vitest'
import { setActivePinia, createPinia } from 'pinia'
import { usePosCartStore } from '../../stores/posCart'

describe('POS Cart Pinia Store Unit Tests', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
  })

  it('initializes with empty cart items and default guest customer', () => {
    const store = usePosCartStore()
    expect(store.items.length).toBe(0)
    expect(store.customer.name).toBe('Guest / Walk-In Customer')
    expect(store.totalDue).toBe(0)
  })

  it('adds items and calculates subtotal, tax and total correctly', () => {
    const store = usePosCartStore()

    store.addItem({
      variantId: 'v1',
      productId: 'p1',
      sku: 'SKU-COF-01',
      name: 'Roasted Coffee Beans 1kg',
      barcode: '890103000001',
      basePrice: 15.00,
    })

    expect(store.items.length).toBe(1)
    expect(store.items[0].quantity).toBe(1)
    expect(store.items[0].subtotal).toBe(15.00)
    // 5% default tax
    expect(store.taxTotal).toBe(0.75)
    expect(store.totalDue).toBe(15.75)
  })

  it('increments quantity when the same item is added again', () => {
    const store = usePosCartStore()

    const product = {
      variantId: 'v1',
      productId: 'p1',
      sku: 'SKU-COF-01',
      name: 'Roasted Coffee Beans 1kg',
      barcode: '890103000001',
      basePrice: 15.00,
    }

    store.addItem(product)
    store.addItem(product)

    expect(store.items.length).toBe(1)
    expect(store.items[0].quantity).toBe(2)
    expect(store.items[0].subtotal).toBe(30.00)
    expect(store.totalDue).toBe(31.50)
  })

  it('applies line discounts accurately', () => {
    const store = usePosCartStore()

    store.addItem({
      variantId: 'v1',
      productId: 'p1',
      sku: 'SKU-COF-01',
      name: 'Roasted Coffee Beans 1kg',
      barcode: '890103000001',
      basePrice: 20.00,
    })

    // 10% discount on first line item
    store.updateLineDiscount(0, 10)

    expect(store.items[0].lineDiscount).toBe(10)
    expect(store.items[0].subtotal).toBe(18.00) // 20 - 10% = 18.00
  })

  it('parks and recalls multiple carts seamlessly', () => {
    const store = usePosCartStore()

    store.addItem({
      variantId: 'v1',
      productId: 'p1',
      sku: 'SKU-COF-01',
      name: 'Roasted Coffee Beans 1kg',
      barcode: '890103000001',
      basePrice: 25.00,
    })

    expect(store.items.length).toBe(1)

    // Park cart
    const parked = store.parkCurrentCart()
    expect(parked).toBe(true)
    expect(store.items.length).toBe(0)
    expect(store.parkedCarts.length).toBe(1)

    // Recall parked cart
    const parkedId = store.parkedCarts[0].id
    store.recallCart(parkedId)
    expect(store.items.length).toBe(1)
    expect(store.parkedCarts.length).toBe(0)
    expect(store.items[0].sku).toBe('SKU-COF-01')
  })
})

