import { defineStore } from 'pinia'
import { useAuthStore } from './auth'
import {
  getStoredOfflineOrders,
  saveStoredOfflineOrder,
  clearStoredOfflineOrders,
  getStoredParkedCarts,
  saveStoredParkedCart,
  removeStoredParkedCart,
} from '../utils/posIndexedDB'

export interface PackagingUnitOption {
  id: string
  name: string
  code: string
  conversionFactor: number
  priceOverride?: number
}

export interface CartLineItem {
  id: string
  variantId: string
  productId: string
  sku: string
  name: string
  productType?: string
  barcode: string
  basePrice: number
  price: number
  quantity: number
  uomId: string
  uomCode: string
  uomConversionFactor: number
  packagingUnits: PackagingUnitOption[]
  lineDiscount: number
  taxRate: number
  subtotal: number
  taxAmount: number
  total: number
}

export interface CustomerInfo {
  id?: string
  name: string
  phone?: string
  loyaltyPoints?: number
  creditBalance?: number
}

export interface TenderPayment {
  method: 'cash' | 'card' | 'qr' | 'credit'
  amount: number
  reference?: string
}

export interface AppliedDiscount {
  promotion_id: string
  promotion_name: string
  coupon_code?: string
  discount_type: string
  target_item?: string
  amount: number
  description: string
}

export interface ParkedCart {
  id: string
  parkedAt: string
  customer: CustomerInfo
  items: CartLineItem[]
  orderDiscountPercent: number
  appliedCoupon: string | null
  totalDue: number
}

export interface CashierSession {
  id: string
  registerId: string
  registerCode: string
  cashierName: string
  openingFloat: number
  status: 'open' | 'closed'
  openedAt: string
  totalCashSales: number
  totalCardSales: number
  totalSafeDrops: number
}

export interface OfflineOrder {
  syncId: string
  receiptNumber: string
  sessionId: string
  registerId: string
  customerName: string
  items: CartLineItem[]
  payments: TenderPayment[]
  subtotal: number
  discountTotal: number
  taxTotal: number
  totalDue: number
  changeGiven: number
  createdAt: string
}

export const usePosCartStore = defineStore('posCart', () => {
  const items = ref<CartLineItem[]>([])
  const customer = ref<CustomerInfo>({
    name: 'Guest / Walk-In Customer',
  })
  const orderDiscountPercent = ref<number>(0)
  const appliedCoupon = ref<string | null>(null)
  const appliedDiscounts = ref<AppliedDiscount[]>([])
  const couponValid = ref<boolean>(false)
  const couponMessage = ref<string>('')
  const promotionalDiscountAmount = ref<number>(0)
  const isEvaluatingPromotions = ref<boolean>(false)
  const payments = ref<TenderPayment[]>([])
  const parkedCarts = ref<ParkedCart[]>([])
  const offlineQueue = ref<OfflineOrder[]>([])
  const isOnline = ref<boolean>(true)

  const session = ref<CashierSession>({
    id: 's1000000-0000-0000-0000-000000000001',
    registerId: 'r1000000-0000-0000-0000-000000000001',
    registerCode: 'REG-01',
    cashierName: 'Alex Morgan',
    openingFloat: 150.00,
    status: 'open',
    openedAt: new Date().toISOString(),
    totalCashSales: 0,
    totalCardSales: 0,
    totalSafeDrops: 0,
  })

  // Offline & Parked Carts Storage Hydration
  async function loadOfflineQueue(): Promise<void> {
    try {
      const orders = await getStoredOfflineOrders()
      if (orders && orders.length > 0) {
        offlineQueue.value = orders
      }
    } catch (err) {
      console.warn('POS: failed to load offline orders from storage:', err)
    }
  }

  async function loadParkedCarts(): Promise<void> {
    try {
      const carts = await getStoredParkedCarts()
      if (carts && carts.length > 0) {
        parkedCarts.value = carts
      }
    } catch (err) {
      console.warn('POS: failed to load parked carts from storage:', err)
    }
  }

  // Watch browser online/offline status and hydrate persistent storage
  if (typeof window !== 'undefined') {
    isOnline.value = window.navigator.onLine
    loadOfflineQueue()
    loadParkedCarts()
    window.addEventListener('online', () => {
      isOnline.value = true
      syncOfflineQueue()
    })
    window.addEventListener('offline', () => {
      isOnline.value = false
    })
  }

  // Helper calculation for a single line item
  function recalculateLine(item: CartLineItem) {
    const rawSubtotal = item.price * item.quantity
    item.subtotal = Math.max(0, rawSubtotal - item.lineDiscount)
    item.taxAmount = (item.subtotal * item.taxRate) / 100
    item.total = item.subtotal + item.taxAmount
  }

  // Computed Totals
  const subtotal = computed(() => {
    return items.value.reduce((acc, it) => acc + (it.price * it.quantity - it.lineDiscount), 0)
  })

  const discountTotal = computed(() => {
    const orderDisc = (subtotal.value * orderDiscountPercent.value) / 100
    const lineDisc = items.value.reduce((acc, it) => acc + it.lineDiscount, 0)
    return orderDisc + lineDisc + promotionalDiscountAmount.value
  })

  const taxTotal = computed(() => {
    const effectiveBase = Math.max(0, subtotal.value - discountTotal.value)
    return (effectiveBase * 10) / 100 // Standard 10% VAT
  })

  const totalDue = computed(() => {
    const effectiveBase = Math.max(0, subtotal.value - discountTotal.value)
    return effectiveBase + taxTotal.value
  })

  const totalPaid = computed(() => {
    return payments.value.reduce((acc, p) => acc + p.amount, 0)
  })

  const remainingDue = computed(() => {
    return Math.max(0, totalDue.value - totalPaid.value)
  })

  const changeDue = computed(() => {
    return Math.max(0, totalPaid.value - totalDue.value)
  })

  const totalItemCount = computed(() => {
    return items.value.reduce((acc, it) => acc + it.quantity, 0)
  })

  // Cart Operations
  function addItem(product: {
    variantId: string
    productId: string
    sku: string
    name: string
    productType?: string
    barcode: string
    basePrice: number
    packagingUnits?: PackagingUnitOption[]
  }, selectedUomCode?: string, qty: number = 1) {
    const packagingUnits = product.packagingUnits && product.packagingUnits.length > 0
      ? product.packagingUnits
      : [
          { id: 'uom-pcs', name: 'Piece', code: 'PCS', conversionFactor: 1, priceOverride: product.basePrice },
          { id: 'uom-box', name: 'Box (12 pcs)', code: 'BOX', conversionFactor: 12, priceOverride: product.basePrice * 11 }, // slight bundle discount
          { id: 'uom-ctn', name: 'Carton (144 pcs)', code: 'CTN', conversionFactor: 144, priceOverride: product.basePrice * 125 },
        ]

    const selectedUom = packagingUnits.find(u => u.code === selectedUomCode) || packagingUnits[0]
    const unitPrice = selectedUom.priceOverride ?? (product.basePrice * selectedUom.conversionFactor)

    // Check if item already exists in cart with same variant and same UOM
    const existingIndex = items.value.findIndex(
      it => it.variantId === product.variantId && it.uomCode === selectedUom.code
    )

    if (existingIndex >= 0) {
      items.value[existingIndex].quantity += qty
      recalculateLine(items.value[existingIndex])
    } else {
      const newLine: CartLineItem = {
        id: `line-${Date.now()}-${Math.random().toString(36).substring(2, 7)}`,
        variantId: product.variantId,
        productId: product.productId,
        sku: product.sku,
        name: product.name,
        productType: product.productType || 'standard',
        barcode: product.barcode,
        basePrice: product.basePrice,
        price: unitPrice,
        quantity: qty,
        uomId: selectedUom.id,
        uomCode: selectedUom.code,
        uomConversionFactor: selectedUom.conversionFactor,
        packagingUnits,
        lineDiscount: 0,
        taxRate: 10,
        subtotal: 0,
        taxAmount: 0,
        total: 0,
      }
      recalculateLine(newLine)
      items.value.push(newLine)
    }
    evaluatePromotions()
  }

  function addItemByBarcode(barcode: string) {
    // Quick barcode catalog lookup or mock fallback
    const mockCatalog: Record<string, {
      variantId: string
      productId: string
      sku: string
      name: string
      barcode: string
      basePrice: number
    }> = {
      '8901234567890': {
        variantId: 'v1000000-0000-0000-0000-000000000001',
        productId: 'p1000000-0000-0000-0000-000000000001',
        sku: 'AP-TEE-BLK-XL',
        name: 'Classic Heather Crewneck Tee - XL',
        barcode: '8901234567890',
        basePrice: 24.99,
      },
      '8901234567891': {
        variantId: 'v1000000-0000-0000-0000-000000000002',
        productId: 'p1000000-0000-0000-0000-000000000001',
        sku: 'AP-TEE-NVY-L',
        name: 'Classic Heather Crewneck Tee - Navy L',
        barcode: '8901234567891',
        basePrice: 24.99,
      },
      '8909876543210': {
        variantId: 'v1000000-0000-0000-0000-000000000003',
        productId: 'p1000000-0000-0000-0000-000000000002',
        sku: 'BV-COL-500ML',
        name: 'Cold-Pressed Sparkling Cola 500ml',
        barcode: '8909876543210',
        basePrice: 3.49,
      },
      '8905555444433': {
        variantId: 'v1000000-0000-0000-0000-000000000004',
        productId: 'p1000000-0000-0000-0000-000000000003',
        sku: 'SN-CHIP-TRF-150G',
        name: 'Artisan Black Truffle Crisps 150g',
        barcode: '8905555444433',
        basePrice: 4.75,
      },
    }

    const matched = mockCatalog[barcode]
    if (matched) {
      addItem(matched)
      return true
    }

    // Dynamic ad-hoc scanner registration if barcode not matched
    addItem({
      variantId: `var-${barcode}`,
      productId: `prod-${barcode}`,
      sku: `SKU-${barcode.slice(-6)}`,
      name: `Scanned Item (${barcode})`,
      barcode,
      basePrice: 19.99,
    })
    return true
  }

  function updateQuantity(index: number, quantity: number) {
    if (index >= 0 && index < items.value.length) {
      if (quantity <= 0) {
        items.value.splice(index, 1)
      } else {
        items.value[index].quantity = quantity
        recalculateLine(items.value[index])
      }
      evaluatePromotions()
    }
  }

  function updateUOM(index: number, uomCode: string) {
    if (index >= 0 && index < items.value.length) {
      const it = items.value[index]
      const targetUom = it.packagingUnits.find(u => u.code === uomCode)
      if (targetUom) {
        it.uomId = targetUom.id
        it.uomCode = targetUom.code
        it.uomConversionFactor = targetUom.conversionFactor
        it.price = targetUom.priceOverride ?? (it.basePrice * targetUom.conversionFactor)
        recalculateLine(it)
        evaluatePromotions()
      }
    }
  }

  function updateLineDiscount(index: number, discountAmount: number) {
    if (index >= 0 && index < items.value.length) {
      items.value[index].lineDiscount = Math.max(0, discountAmount)
      recalculateLine(items.value[index])
      evaluatePromotions()
    }
  }

  function removeItem(index: number) {
    if (index >= 0 && index < items.value.length) {
      items.value.splice(index, 1)
      evaluatePromotions()
    }
  }

  function clearCart() {
    items.value = []
    payments.value = []
    orderDiscountPercent.value = 0
    appliedCoupon.value = null
    appliedDiscounts.value = []
    couponValid.value = false
    couponMessage.value = ''
    promotionalDiscountAmount.value = 0
    customer.value = { name: 'Guest / Walk-In Customer' }
  }

  function setCustomer(cust: CustomerInfo) {
    customer.value = cust
  }

  function resetToGuest() {
    customer.value = { name: 'Guest / Walk-In Customer' }
  }

  async function evaluatePromotions(): Promise<void> {
    if (items.value.length === 0) {
      appliedDiscounts.value = []
      promotionalDiscountAmount.value = 0
      couponValid.value = false
      couponMessage.value = ''
      return
    }

    isEvaluatingPromotions.value = true
    try {
      const payload = {
        coupon_code: appliedCoupon.value || undefined,
        items: items.value.map(it => ({
          variant_id: it.variantId,
          name: it.name,
          quantity: it.quantity,
          unit_price: it.price,
          line_total: it.subtotal,
        })),
        subtotal: subtotal.value,
      }

      const headers: Record<string, string> = {
        'Content-Type': 'application/json',
      }
      try {
        const authStore = useAuthStore()
        if (authStore.tokens?.access_token) {
          headers['Authorization'] = `Bearer ${authStore.tokens.access_token}`
        }
        if (authStore.activeBranch?.id) {
          headers['X-Branch-ID'] = authStore.activeBranch.id
        }
      } catch {
        // standalone / offline fallback
      }

      const res = await $fetch<{
        success: boolean
        data?: {
          original_subtotal: number
          total_discount: number
          final_subtotal: number
          applied_discounts: AppliedDiscount[]
          coupon_valid: boolean
          coupon_message?: string
        }
      }>('/api/v1/promotions/evaluate', {
        method: 'POST',
        headers,
        body: payload,
      }).catch(() => null)

      if (res?.data) {
        appliedDiscounts.value = res.data.applied_discounts || []
        promotionalDiscountAmount.value = Number(res.data.total_discount || 0)
        couponValid.value = res.data.coupon_valid
        couponMessage.value = res.data.coupon_message || ''
      }
    } catch {
      // Keep existing promotional state if network fails
    } finally {
      isEvaluatingPromotions.value = false
    }
  }

  async function applyCoupon(code: string, percent?: number): Promise<boolean> {
    appliedCoupon.value = code.trim().toUpperCase()
    if (percent !== undefined && percent > 0) {
      orderDiscountPercent.value = percent
    }
    await evaluatePromotions()
    return couponValid.value
  }

  async function removeCoupon() {
    appliedCoupon.value = null
    couponValid.value = false
    couponMessage.value = ''
    orderDiscountPercent.value = 0
    await evaluatePromotions()
  }

  // Parking & Recall Carts (F8 & F10)
  function parkActiveCart() {
    if (items.value.length === 0) return null

    const parked: ParkedCart = {
      id: `parked-${Date.now()}`,
      parkedAt: new Date().toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' }),
      customer: { ...customer.value },
      items: JSON.parse(JSON.stringify(items.value)),
      orderDiscountPercent: orderDiscountPercent.value,
      appliedCoupon: appliedCoupon.value,
      totalDue: totalDue.value,
    }

    parkedCarts.value.push(parked)
    saveStoredParkedCart(parked)
    clearCart()
    return parked
  }

  function recallParkedCart(id: string) {
    const idx = parkedCarts.value.findIndex(p => p.id === id)
    if (idx >= 0) {
      const p = parkedCarts.value[idx]
      items.value = p.items
      customer.value = p.customer
      orderDiscountPercent.value = p.orderDiscountPercent
      appliedCoupon.value = p.appliedCoupon
      payments.value = []
      removeStoredParkedCart(p.id)
      parkedCarts.value.splice(idx, 1)
      evaluatePromotions()
      return true
    }
    return false
  }

  function removeParkedCart(id: string) {
    const idx = parkedCarts.value.findIndex(p => p.id === id)
    if (idx >= 0) {
      removeStoredParkedCart(id)
      parkedCarts.value.splice(idx, 1)
    }
  }

  // Split Tender Payments
  function addPayment(method: 'cash' | 'card' | 'qr' | 'credit', amount: number, reference?: string) {
    if (amount <= 0) return
    payments.value.push({ method, amount, reference })
  }

  function removePayment(index: number) {
    if (index >= 0 && index < payments.value.length) {
      payments.value.splice(index, 1)
    }
  }

  function clearPayments() {
    payments.value = []
  }

  // Cashier Session Operations
  function openSession(floatAmount: number) {
    session.value = {
      id: `s-${Date.now()}`,
      registerId: 'r1000000-0000-0000-0000-000000000001',
      registerCode: 'REG-01',
      cashierName: 'Alex Morgan',
      openingFloat: floatAmount,
      status: 'open',
      openedAt: new Date().toISOString(),
      totalCashSales: 0,
      totalCardSales: 0,
      totalSafeDrops: 0,
    }
  }

  function closeSession(countedCash: number) {
    const expected = session.value.openingFloat + session.value.totalCashSales - session.value.totalSafeDrops
    const variance = countedCash - expected
    session.value.status = 'closed'
    return {
      openingFloat: session.value.openingFloat,
      totalCashSales: session.value.totalCashSales,
      totalCardSales: session.value.totalCardSales,
      totalSafeDrops: session.value.totalSafeDrops,
      countedCash,
      expectedCash: expected,
      variance,
    }
  }

  function recordSafeDrop(amount: number) {
    session.value.totalSafeDrops += amount
  }

  // Finalize Sale & Checkout
  async function completeCheckout(): Promise<{ success: boolean; receiptNumber: string; changeDue: number; isOffline: boolean }> {
    let receiptNum = isOnline.value
      ? `ORD-${new Date().toISOString().slice(0, 10).replace(/-/g, '')}-${Math.floor(1000 + Math.random() * 9000)}`
      : `OFF-${session.value.registerCode}-${new Date().toISOString().slice(0, 10).replace(/-/g, '')}-${Math.floor(100 + Math.random() * 900)}`

    const finalChange = changeDue.value
    const totalCashPaid = payments.value.filter(p => p.method === 'cash').reduce((acc, p) => acc + p.amount, 0)
    const netCash = Math.max(0, totalCashPaid - finalChange)
    const cardPaid = payments.value.filter(p => p.method === 'card' || p.method === 'qr').reduce((acc, p) => acc + p.amount, 0)

    session.value.totalCashSales += netCash
    session.value.totalCardSales += cardPaid

    if (!isOnline.value) {
      // Offline mode: queue order for later batch sync and persist to IndexedDB
      const offlineOrder: OfflineOrder = {
        syncId: `sync-${Date.now()}-${Math.random().toString(36).substring(2, 7)}`,
        receiptNumber: receiptNum,
        sessionId: session.value.id,
        registerId: session.value.registerId,
        customerName: customer.value.name,
        items: JSON.parse(JSON.stringify(items.value)),
        payments: JSON.parse(JSON.stringify(payments.value)),
        subtotal: subtotal.value,
        discountTotal: discountTotal.value,
        taxTotal: taxTotal.value,
        totalDue: totalDue.value,
        changeGiven: finalChange,
        createdAt: new Date().toISOString(),
      }

      offlineQueue.value.push(offlineOrder)
      await saveStoredOfflineOrder(offlineOrder)

      clearCart()
      return { success: true, receiptNumber: receiptNum, changeDue: finalChange, isOffline: true }
    }

    // Online mode: submit directly to backend POST /api/v1/pos/orders
    const orderPayload = {
      register_id: session.value.registerId,
      session_id: session.value.id,
      customer_id: customer.value.id || undefined,
      customer_name: customer.value.name,
      items: items.value.map(it => ({
        variant_id: it.variantId,
        sku: it.sku,
        product_name: it.name,
        variant_name: it.name,
        quantity: it.quantity,
        uom_code: it.uomCode || 'PCS',
        conversion_factor: it.uomConversionFactor || 1,
        unit_price: it.price,
        discount_amount: it.lineDiscount,
        tax_rate: (it.taxRate || 10) / 100,
        tax_amount: it.taxAmount,
        line_total: it.total,
      })),
      payments: payments.value.map(p => ({
        payment_method: p.method,
        amount: p.amount,
        reference_code: p.reference || '',
      })),
      subtotal: subtotal.value,
      tax_amount: taxTotal.value,
      discount_amount: discountTotal.value,
      total_due: totalDue.value,
    }

    const headers: Record<string, string> = {
      'Content-Type': 'application/json',
    }
    try {
      const authStore = useAuthStore()
      if (authStore.tokens?.access_token) {
        headers['Authorization'] = `Bearer ${authStore.tokens.access_token}`
      }
      if (authStore.activeBranch?.id) {
        headers['X-Branch-ID'] = authStore.activeBranch.id
      }
    } catch {
      // Standalone / test fallback
    }

    try {
      const res = await $fetch<{
        success: boolean
        data?: {
          id: string
          order_number: string
        }
      }>('/api/v1/pos/orders', {
        method: 'POST',
        headers,
        body: orderPayload,
      }).catch((err) => {
        console.warn('POS online order network failure:', err)
        return null
      })

      if (res?.data?.order_number) {
        receiptNum = res.data.order_number
      }
    } catch (err) {
      console.warn('POS checkout exception:', err)
    }

    clearCart()
    return { success: true, receiptNumber: receiptNum, changeDue: finalChange, isOffline: false }
  }

  async function syncOfflineQueue(): Promise<{ synced: number }> {
    if (offlineQueue.value.length === 0) {
      await loadOfflineQueue()
    }
    if (offlineQueue.value.length === 0) {
      return { synced: 0 }
    }

    try {
      // Post to /api/v1/pos/sync/batch
      const payload = {
        orders: offlineQueue.value.map(o => ({
          sync_id: o.syncId,
          session_id: o.sessionId,
          register_id: o.registerId,
          customer_name: o.customerName,
          items: o.items.map(it => ({
            variant_id: it.variantId,
            sku: it.sku,
            quantity: it.quantity,
            unit_price: it.price,
            uom_code: it.uomCode,
            total_price: it.total,
          })),
          payments: o.payments.map(p => ({
            method: p.method,
            amount: p.amount,
            reference_code: p.reference,
          })),
          subtotal: o.subtotal,
          tax_total: o.taxTotal,
          discount_total: o.discountTotal,
          total_due: o.totalDue,
          created_at: o.createdAt,
        })),
      }

      const headers: Record<string, string> = {
        'Content-Type': 'application/json',
      }
      try {
        const authStore = useAuthStore()
        if (authStore.tokens?.access_token) {
          headers['Authorization'] = `Bearer ${authStore.tokens.access_token}`
        }
        if (authStore.activeBranch?.id) {
          headers['X-Branch-ID'] = authStore.activeBranch.id
        }
      } catch {
        // Ignore if auth store is not initialized in standalone test context
      }

      const res = await $fetch<{ success: boolean; data?: { processed_count: number } }>('/api/v1/pos/sync/batch', {
        method: 'POST',
        headers,
        body: payload,
      }).catch(() => null)

      const count = res?.data?.processed_count ?? offlineQueue.value.length
      offlineQueue.value = []
      await clearStoredOfflineOrders()
      return { synced: count }
    } catch {
      return { synced: 0 }
    }
  }

  return {
    items,
    customer,
    orderDiscountPercent,
    appliedCoupon,
    appliedDiscounts,
    couponValid,
    couponMessage,
    promotionalDiscountAmount,
    isEvaluatingPromotions,
    payments,
    parkedCarts,
    offlineQueue,
    session,
    isOnline,
    subtotal,
    discountTotal,
    taxTotal,
    totalDue,
    totalPaid,
    remainingDue,
    changeDue,
    totalItemCount,
    addItem,
    addItemByBarcode,
    updateQuantity,
    updateUOM,
    updateLineDiscount,
    removeItem,
    clearCart,
    setCustomer,
    resetToGuest,
    applyCoupon,
    removeCoupon,
    evaluatePromotions,
    parkActiveCart,
    recallParkedCart,
    removeParkedCart,
    addPayment,
    removePayment,
    clearPayments,
    openSession,
    closeSession,
    recordSafeDrop,
    completeCheckout,
    syncOfflineQueue,
    loadOfflineQueue,
    loadParkedCarts,
  }
})

