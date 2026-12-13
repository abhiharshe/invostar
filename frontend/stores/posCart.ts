import { defineStore } from 'pinia'
import { useAuthStore } from './auth'
import { useRegisterStore } from './register'
import { authHeaders, failureOf, type ApiEnvelope } from '../utils/posApi'
import { fromCents, roundMoney, sumCents, toCents } from '../utils/money'
import { lineAmounts, priceCart } from '../utils/cartPricing'
import { useToast } from '../composables/useToast'
import {
  getStoredOfflineOrders,
  saveStoredOfflineOrder,
  removeStoredOfflineOrder,
  getStoredParkedCarts,
  saveStoredParkedCart,
  removeStoredParkedCart,
} from '../utils/posIndexedDB'

/** Applied to products that have no tax category configured. */
export const DEFAULT_TAX_RATE = 10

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

export interface OfflineOrder {
  syncId: string
  receiptNumber: string
  sessionId: string
  registerId: string
  customerId?: string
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

// ---------------------------------------------------------------------------------------------
// API plumbing (the store talks to the POS API with the global $fetch so it can run in tests)
// ---------------------------------------------------------------------------------------------

interface OrderApiResult {
  id: string
  order_number: string
  receipt_hash?: string
}

interface SyncApiResult {
  processed_count: number
  failed?: Array<{ sync_id: string; code: string; message: string }>
}

export interface CheckoutResult {
  success: boolean
  receiptNumber: string
  changeDue: number
  isOffline: boolean
  receiptHash?: string
  error?: string
}

const UUID_PATTERN = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i

export function isUuid(value: string | undefined | null): boolean {
  return !!value && UUID_PATTERN.test(value)
}

function newUuid(): string {
  if (typeof globalThis.crypto?.randomUUID === 'function') {
    return globalThis.crypto.randomUUID()
  }
  return 'xxxxxxxx-xxxx-4xxx-yxxx-xxxxxxxxxxxx'.replace(/[xy]/g, (c) => {
    const r = Math.floor(Math.random() * 16)
    return (c === 'x' ? r : (r & 0x3) | 0x8).toString(16)
  })
}

/** One order as the API expects it, used for both live checkout and offline sync. */
function buildOrderBody(o: OfflineOrder) {
  return {
    register_id: o.registerId,
    session_id: o.sessionId,
    customer_id: o.customerId || undefined,
    customer_name: o.customerName,
    sync_id: o.syncId,
    receipt_number: o.receiptNumber || undefined,
    created_at: o.createdAt,
    items: o.items.map(it => ({
      variant_id: it.variantId,
      sku: it.sku,
      product_name: it.name,
      variant_name: it.name,
      quantity: it.quantity,
      uom_code: it.uomCode || 'PCS',
      conversion_factor: it.uomConversionFactor || 1,
      unit_price: roundMoney(it.price),
      discount_amount: roundMoney(it.lineDiscount),
      tax_rate: (it.taxRate ?? 0) / 100,
      tax_amount: roundMoney(it.taxAmount),
      line_total: roundMoney(it.total),
    })),
    payments: o.payments.map(p => ({
      payment_method: p.method,
      amount: roundMoney(p.amount),
      reference_code: p.reference || '',
    })),
    subtotal: roundMoney(o.subtotal),
    tax_amount: roundMoney(o.taxTotal),
    discount_amount: roundMoney(o.discountTotal),
    total_due: roundMoney(o.totalDue),
  }
}

export const usePosCartStore = defineStore('posCart', () => {
  const register = useRegisterStore()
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
    const [priced] = priceCart([item], 0, 0).lines
    item.subtotal = fromCents(lineAmounts(item).netCents)
    item.taxAmount = fromCents(priced.taxCents)
    item.total = fromCents(priced.totalCents)
  }

  // Computed Totals (worked out in integer cents, see utils/cartPricing)
  const pricing = computed(() => priceCart(items.value, orderDiscountPercent.value, promotionalDiscountAmount.value))
  const subtotal = computed(() => fromCents(pricing.value.subtotalCents))
  const discountTotal = computed(() => fromCents(pricing.value.discountCents))
  const taxTotal = computed(() => fromCents(pricing.value.taxCents))
  const totalDue = computed(() => fromCents(pricing.value.totalCents))

  const paidCents = computed(() => sumCents(payments.value.map(p => p.amount)))
  const totalPaid = computed(() => fromCents(paidCents.value))
  const remainingDue = computed(() => fromCents(Math.max(0, pricing.value.totalCents - paidCents.value)))
  const changeDue = computed(() => fromCents(Math.max(0, paidCents.value - pricing.value.totalCents)))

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
    taxRate?: number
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
        taxRate: product.taxRate ?? DEFAULT_TAX_RATE,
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
        subtotal: fromCents(sumCents(items.value.map(it => it.subtotal))),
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
    if (toCents(amount) <= 0) return
    payments.value.push({ method, amount: roundMoney(amount), reference })
  }

  function removePayment(index: number) {
    if (index >= 0 && index < payments.value.length) {
      payments.value.splice(index, 1)
    }
  }

  function clearPayments() {
    payments.value = []
  }

  // Finalize Sale & Checkout
  async function completeCheckout(): Promise<CheckoutResult> {
    const finalChange = changeDue.value
    if (!register.hasOpenSession) {
      return { success: false, receiptNumber: '', changeDue: finalChange, isOffline: false, error: 'Open a shift before selling.' }
    }

    const cashCents = sumCents(payments.value.filter(p => p.method === 'cash').map(p => p.amount))
    const netCash = fromCents(Math.max(0, cashCents - toCents(finalChange)))
    const cardPaid = fromCents(sumCents(payments.value.filter(p => p.method !== 'cash').map(p => p.amount)))

    // The sync id is generated once per sale and reused if the sale has to be queued, so the
    // server can recognise a retry of a sale it already recorded and never double-count it.
    const order: OfflineOrder = {
      syncId: newUuid(),
      receiptNumber: '',
      sessionId: register.session.id,
      registerId: register.session.registerId,
      customerId: customer.value.id || undefined,
      customerName: customer.value.name,
      // Each line is sent as charged: its share of order-wide discounts and the tax on the rest.
      items: items.value.map((it, i) => {
        const line = pricing.value.lines[i]
        return {
          ...JSON.parse(JSON.stringify(it)),
          lineDiscount: fromCents(line.discountCents),
          taxAmount: fromCents(line.taxCents),
          total: fromCents(line.totalCents),
        }
      }),
      payments: JSON.parse(JSON.stringify(payments.value)),
      subtotal: subtotal.value,
      discountTotal: discountTotal.value,
      taxTotal: taxTotal.value,
      totalDue: totalDue.value,
      changeGiven: finalChange,
      createdAt: new Date().toISOString(),
    }

    const recordSale = () => {
      register.addSaleTotals(netCash, cardPaid)
      clearCart()
    }

    const queueOffline = async (): Promise<CheckoutResult> => {
      const day = new Date().toISOString().slice(0, 10).replace(/-/g, '')
      order.receiptNumber = `OFF-${register.session.registerCode || 'REG'}-${day}-${Math.floor(100 + Math.random() * 900)}`
      offlineQueue.value.push(order)
      await saveStoredOfflineOrder(order)
      recordSale()
      return { success: true, receiptNumber: order.receiptNumber, changeDue: finalChange, isOffline: true }
    }

    if (!isOnline.value) {
      return queueOffline()
    }

    try {
      const res = await $fetch<ApiEnvelope<OrderApiResult>>('/api/v1/pos/orders', {
        method: 'POST',
        headers: authHeaders(),
        body: buildOrderBody(order),
      })
      if (!res?.data?.order_number) {
        return { success: false, receiptNumber: '', changeDue: finalChange, isOffline: false, error: 'The server did not confirm the sale. Nothing was cleared; try again.' }
      }
      recordSale()
      return {
        success: true,
        receiptNumber: res.data.order_number,
        receiptHash: res.data.receipt_hash,
        changeDue: finalChange,
        isOffline: false,
      }
    } catch (err) {
      const f = failureOf(err)
      if (f.status === undefined) {
        // No answer from the server at all: keep the sale safely queued instead of losing it.
        return queueOffline()
      }
      // The server answered and refused the sale: keep the cart so the cashier can fix and retry.
      return { success: false, receiptNumber: '', changeDue: finalChange, isOffline: false, error: f.message }
    }
  }

  function warnStillQueued(count: number): void {
    useToast().warning(`${count} offline sale(s) could not be synced and are still queued.`)
  }

  async function syncOfflineQueue(): Promise<{ synced: number; failed: number }> {
    if (offlineQueue.value.length === 0) {
      await loadOfflineQueue()
    }
    const queued = offlineQueue.value
    if (queued.length === 0) {
      return { synced: 0, failed: 0 }
    }

    // Orders captured before real shifts existed carry placeholder ids the API can never accept.
    const sendable = queued.filter(o => isUuid(o.sessionId) && isUuid(o.registerId))
    if (sendable.length === 0) {
      warnStillQueued(queued.length)
      return { synced: 0, failed: queued.length }
    }

    let result: SyncApiResult | undefined
    try {
      const res = await $fetch<ApiEnvelope<SyncApiResult>>('/api/v1/pos/sync/batch', {
        method: 'POST',
        headers: authHeaders(),
        body: { orders: sendable.map(buildOrderBody) },
      })
      result = res?.data
    } catch {
      result = undefined
    }
    if (!result) {
      // The request itself failed: keep everything queued for the next attempt.
      warnStillQueued(queued.length)
      return { synced: 0, failed: queued.length }
    }

    const rejected = new Set((result.failed ?? []).map(f => f.sync_id))
    const accepted = sendable.filter(o => !rejected.has(o.syncId))
    for (const o of accepted) {
      await removeStoredOfflineOrder(o.syncId)
    }
    const acceptedIds = new Set(accepted.map(o => o.syncId))
    offlineQueue.value = queued.filter(o => !acceptedIds.has(o.syncId))
    if (accepted.length > 0) {
      useToast().success(`${accepted.length} offline sale(s) synced.`)
    }
    if (offlineQueue.value.length > 0) {
      warnStillQueued(offlineQueue.value.length)
    }
    return { synced: accepted.length, failed: offlineQueue.value.length }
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
    completeCheckout,
    syncOfflineQueue,
    loadOfflineQueue,
    loadParkedCarts,
  }
})

