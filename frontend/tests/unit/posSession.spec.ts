import { describe, it, expect, beforeEach, vi } from 'vitest'
import { setActivePinia, createPinia } from 'pinia'
import { usePosCartStore } from '../../stores/posCart'
import { useRegisterStore } from '../../stores/register'
import { useAuthStore } from '../../stores/auth'
import { getStoredOfflineOrders, resetStorageForTesting } from '../../utils/posIndexedDB'

const UUID_RE = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i
const REGISTER_ID = '7a3f6a52-6c1f-4f0e-9d0e-0d3d6f1c0001'
const SESSION_ID = '0b9f2c47-5a1e-4c55-8a39-2f7e1d9b0002'

function apiSession(overrides: Record<string, unknown> = {}) {
  return {
    id: SESSION_ID,
    register_id: REGISTER_ID,
    register_name: 'Till 1',
    cashier_name: 'Test Cashier',
    status: 'open',
    opening_float: '100',
    total_cash_sales: '0',
    total_card_sales: '0',
    total_safe_drops: '0',
    counted_cash: '0',
    variance: '0',
    opened_at: '2026-11-28T08:00:00Z',
    ...overrides,
  }
}

function fetchError(status: number, code: string, message: string) {
  return Object.assign(new Error(message), {
    statusCode: status,
    response: { status, _data: { success: false, error: { code, message } } },
  })
}

// Cart changes also call the promotions API through $fetch, so pick calls by URL.
function callsTo(fetchMock: ReturnType<typeof vi.fn>, url: string) {
  return fetchMock.mock.calls.filter(c => c[0] === url)
}

function networkError() {
  return Object.assign(new Error('fetch failed'), {})
}

function addSampleItem(cart: ReturnType<typeof usePosCartStore>) {
  cart.addItem({
    variantId: 'cb36fb15-5591-40df-a35d-83c2b97d5459',
    productId: 'p1',
    sku: 'AP-01',
    name: 'Item 1',
    barcode: '111111',
    basePrice: 50,
  })
  cart.addPayment('cash', 55)
}

async function withOpenSession(cart: ReturnType<typeof usePosCartStore>) {
  ;(globalThis as any).$fetch = vi.fn().mockResolvedValue({ success: true, data: apiSession() })
  await useRegisterStore().openSession(REGISTER_ID, 100)
}

describe('POS shift (cashier session)', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    resetStorageForTesting()
    vi.clearAllMocks()
  })

  it('starts with no open shift', () => {
    const cart = usePosCartStore()
    expect(useRegisterStore().hasOpenSession).toBe(false)
    expect(useRegisterStore().session.id).toBe('')
  })

  it('opens a shift through the API and stores the real ids', async () => {
    const cart = usePosCartStore()
    const fetchMock = vi.fn().mockResolvedValue({ success: true, data: apiSession() })
    ;(globalThis as any).$fetch = fetchMock

    await useRegisterStore().openSession(REGISTER_ID, 100)

    expect(fetchMock).toHaveBeenCalledWith(
      '/api/v1/pos/sessions/open',
      expect.objectContaining({ method: 'POST', body: { register_id: REGISTER_ID, opening_float: 100 } }),
    )
    expect(useRegisterStore().hasOpenSession).toBe(true)
    expect(useRegisterStore().session.id).toBe(SESSION_ID)
    expect(useRegisterStore().session.registerId).toBe(REGISTER_ID)
    expect(useRegisterStore().session.openingFloat).toBe(100)
  })

  it('surfaces the server message when opening a shift fails and stays closed', async () => {
    const cart = usePosCartStore()
    ;(globalThis as any).$fetch = vi.fn().mockRejectedValue(fetchError(409, 'SESSION_ALREADY_OPEN', 'This register already has an open shift'))

    await expect(useRegisterStore().openSession(REGISTER_ID, 100)).rejects.toThrow('This register already has an open shift')
    expect(useRegisterStore().hasOpenSession).toBe(false)
  })

  it('loads the active shift on startup, and treats 404 as no shift', async () => {
    const cart = usePosCartStore()
    ;(globalThis as any).$fetch = vi.fn().mockResolvedValue({ success: true, data: apiSession({ total_cash_sales: '45.5' }) })
    await useRegisterStore().loadActiveSession()
    expect(useRegisterStore().hasOpenSession).toBe(true)
    expect(useRegisterStore().session.totalCashSales).toBe(45.5)

    ;(globalThis as any).$fetch = vi.fn().mockRejectedValue(fetchError(404, 'NO_ACTIVE_SESSION', 'No active cashier session found'))
    await useRegisterStore().loadActiveSession()
    expect(useRegisterStore().hasOpenSession).toBe(false)
  })

  it('records a safe drop through the API and takes totals from the server', async () => {
    const cart = usePosCartStore()
    await withOpenSession(cart)
    const fetchMock = vi.fn().mockResolvedValue({ success: true, data: apiSession({ total_safe_drops: '20' }) })
    ;(globalThis as any).$fetch = fetchMock

    await useRegisterStore().recordSafeDrop(20)

    expect(fetchMock).toHaveBeenCalledWith(
      '/api/v1/pos/sessions/safe-drop',
      expect.objectContaining({ body: { session_id: SESSION_ID, amount: 20, reason: undefined } }),
    )
    expect(useRegisterStore().session.totalSafeDrops).toBe(20)
  })

  it('closes the shift and returns the server variance', async () => {
    const cart = usePosCartStore()
    await withOpenSession(cart)
    ;(globalThis as any).$fetch = vi.fn().mockResolvedValue({
      success: true,
      data: apiSession({ status: 'closed', counted_cash: '85', variance: '-5', total_cash_sales: '10', total_safe_drops: '20' }),
    })

    const summary = await useRegisterStore().closeSession(85)

    expect(useRegisterStore().hasOpenSession).toBe(false)
    expect(summary.expectedCash).toBe(90)
    expect(summary.variance).toBe(-5)
    expect(summary.countedCash).toBe(85)
  })
})

describe('POS shift saved on the device', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    resetStorageForTesting()
    localStorage.clear()
    vi.clearAllMocks()
  })

  function signIn(userId = 'u1') {
    useAuthStore().user = {
      id: userId, organization_id: 'org1', email: 'c@example.com', full_name: 'Cashier',
      is_superadmin: false, roles: [], permissions: [],
    }
  }

  // A reload is a fresh Pinia: only what was saved on the device survives.
  async function reload(failure: Error, userId = 'u1') {
    setActivePinia(createPinia())
    signIn(userId)
    ;(globalThis as any).$fetch = vi.fn().mockRejectedValue(failure)
    await useRegisterStore().loadActiveSession()
    return useRegisterStore()
  }

  async function openShiftAsCashier() {
    signIn()
    await withOpenSession(usePosCartStore())
  }

  it('restores the shift after a reload when the server cannot be reached', async () => {
    await openShiftAsCashier()

    const register = await reload(networkError())

    expect(register.hasOpenSession).toBe(true)
    expect(register.session.id).toBe(SESSION_ID)
    expect(register.session.registerId).toBe(REGISTER_ID)
    expect(register.sessionError).toBe('fetch failed')
  })

  it('keeps sale totals made since the shift was opened', async () => {
    await openShiftAsCashier()
    useRegisterStore().addSaleTotals(55, 10)

    const register = await reload(fetchError(502, 'BAD_GATEWAY', 'Bad gateway'))

    expect(register.session.totalCashSales).toBe(55)
    expect(register.session.totalCardSales).toBe(10)
  })

  it('never gives one cashier the shift saved by another', async () => {
    await openShiftAsCashier()

    const register = await reload(networkError(), 'u2')

    expect(register.hasOpenSession).toBe(false)
  })

  it('does not restore when the server refuses the request', async () => {
    await openShiftAsCashier()

    const register = await reload(fetchError(403, 'FORBIDDEN', 'Not allowed'))

    expect(register.hasOpenSession).toBe(false)
  })

  it('forgets the shift once the server says there is none', async () => {
    await openShiftAsCashier()
    await reload(fetchError(404, 'NO_ACTIVE_SESSION', 'No active cashier session found'))

    const register = await reload(networkError())

    expect(register.hasOpenSession).toBe(false)
  })

  it('forgets the shift once it is closed', async () => {
    await openShiftAsCashier()
    ;(globalThis as any).$fetch = vi.fn().mockResolvedValue({ success: true, data: apiSession({ status: 'closed' }) })
    await useRegisterStore().closeSession(100)

    const register = await reload(networkError())

    expect(register.hasOpenSession).toBe(false)
  })
})

describe('POS checkout against the real API', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    resetStorageForTesting()
    vi.clearAllMocks()
  })

  it('refuses to check out without an open shift and sends nothing', async () => {
    const cart = usePosCartStore()
    const fetchMock = vi.fn()
    ;(globalThis as any).$fetch = fetchMock
    addSampleItem(cart)

    const res = await cart.completeCheckout()

    expect(res.success).toBe(false)
    expect(res.error).toMatch(/shift/i)
    expect(callsTo(fetchMock, '/api/v1/pos/orders')).toHaveLength(0)
    expect(cart.items).toHaveLength(1)
    expect(cart.payments).toHaveLength(1)
  })

  it('sends real session ids, a UUID sync id and the API field names', async () => {
    const cart = usePosCartStore()
    await withOpenSession(cart)
    const fetchMock = vi.fn().mockResolvedValue({ success: true, data: { id: 'o1', order_number: 'POS-20261128-AB12CD', receipt_hash: 'abc' } })
    ;(globalThis as any).$fetch = fetchMock
    addSampleItem(cart)

    const res = await cart.completeCheckout()
    expect(res.success).toBe(true)
    expect(res.receiptNumber).toBe('POS-20261128-AB12CD')

    const body = callsTo(fetchMock, '/api/v1/pos/orders')[0][1].body
    expect(body.session_id).toBe(SESSION_ID)
    expect(body.register_id).toBe(REGISTER_ID)
    expect(body.sync_id).toMatch(UUID_RE)
    expect(body.payments[0]).toEqual({ payment_method: 'cash', amount: 55, reference_code: '' })
    expect(body.items[0]).toEqual(expect.objectContaining({ conversion_factor: 1, unit_price: 50, tax_amount: 5, line_total: 55 }))
  })

  it('rounds money to cents so float artifacts cannot trip payment validation', async () => {
    const cart = usePosCartStore()
    await withOpenSession(cart)
    const fetchMock = vi.fn().mockResolvedValue({ success: true, data: { id: 'o1', order_number: 'POS-X' } })
    ;(globalThis as any).$fetch = fetchMock
    cart.addItem({ variantId: 'cb36fb15-5591-40df-a35d-83c2b97d5459', productId: 'p1', sku: 'S', name: 'N', barcode: '1', basePrice: 0.1 }, 'PCS', 3)
    cart.addPayment('cash', 1)

    await cart.completeCheckout()

    const body = callsTo(fetchMock, '/api/v1/pos/orders')[0][1].body
    for (const v of [body.subtotal, body.tax_amount, body.total_due, body.payments[0].amount]) {
      expect(Math.round(v * 100)).toBeCloseTo(v * 100, 9)
    }
  })

  it('keeps the cart and payments and reports the error when the server rejects the sale', async () => {
    const cart = usePosCartStore()
    await withOpenSession(cart)
    ;(globalThis as any).$fetch = vi.fn().mockRejectedValue(fetchError(409, 'INSUFFICIENT_STOCK', 'Insufficient stock for variant X'))
    addSampleItem(cart)
    const cashBefore = useRegisterStore().session.totalCashSales

    const res = await cart.completeCheckout()

    expect(res.success).toBe(false)
    expect(res.error).toBe('Insufficient stock for variant X')
    expect(cart.items).toHaveLength(1)
    expect(cart.payments).toHaveLength(1)
    expect(cart.offlineQueue).toHaveLength(0)
    expect(useRegisterStore().session.totalCashSales).toBe(cashBefore)
  })

  it('queues the sale under the same sync id when the network fails, so a retry cannot duplicate it', async () => {
    const cart = usePosCartStore()
    await withOpenSession(cart)
    const fetchMock = vi.fn().mockRejectedValue(networkError())
    ;(globalThis as any).$fetch = fetchMock
    addSampleItem(cart)

    const res = await cart.completeCheckout()

    expect(res.success).toBe(true)
    expect(res.isOffline).toBe(true)
    expect(res.receiptNumber).toMatch(/^OFF-/)
    expect(cart.items).toHaveLength(0)
    expect(cart.offlineQueue).toHaveLength(1)
    expect(cart.offlineQueue[0].syncId).toBe(callsTo(fetchMock, '/api/v1/pos/orders')[0][1].body.sync_id)
    expect(cart.offlineQueue[0].sessionId).toBe(SESSION_ID)
    expect(await getStoredOfflineOrders()).toHaveLength(1)
  })

  it('updates local shift totals only after the sale is accepted', async () => {
    const cart = usePosCartStore()
    await withOpenSession(cart)
    ;(globalThis as any).$fetch = vi.fn().mockResolvedValue({ success: true, data: { id: 'o1', order_number: 'POS-X' } })
    addSampleItem(cart)

    await cart.completeCheckout()

    expect(useRegisterStore().session.totalCashSales).toBe(55)
  })
})

describe('POS offline sync', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    resetStorageForTesting()
    vi.clearAllMocks()
  })

  async function queueTwoOfflineSales(cart: ReturnType<typeof usePosCartStore>) {
    await withOpenSession(cart)
    cart.isOnline = false
    addSampleItem(cart)
    await cart.completeCheckout()
    addSampleItem(cart)
    await cart.completeCheckout()
    expect(cart.offlineQueue).toHaveLength(2)
  }

  it('sends the API field names and real ids', async () => {
    const cart = usePosCartStore()
    await queueTwoOfflineSales(cart)
    const fetchMock = vi.fn().mockResolvedValue({ success: true, data: { processed_count: 2, failed: [] } })
    ;(globalThis as any).$fetch = fetchMock

    await cart.syncOfflineQueue()

    const order = callsTo(fetchMock, '/api/v1/pos/sync/batch')[0][1].body.orders[0]
    expect(order.session_id).toBe(SESSION_ID)
    expect(order.sync_id).toMatch(UUID_RE)
    expect(order.payments[0].payment_method).toBe('cash')
    expect(order.items[0]).toEqual(expect.objectContaining({ conversion_factor: 1, tax_amount: 5, line_total: 55 }))
    expect(order.tax_amount).toBe(5)
    expect(order.discount_amount).toBe(0)
    expect(order.total_due).toBe(55)
    expect(order.receipt_number).toMatch(/^OFF-/)
  })

  it('removes only the orders the server accepted and keeps the failed ones', async () => {
    const cart = usePosCartStore()
    await queueTwoOfflineSales(cart)
    const [first, second] = cart.offlineQueue
    ;(globalThis as any).$fetch = vi.fn().mockResolvedValue({
      success: true,
      data: { processed_count: 1, failed: [{ sync_id: second.syncId, code: 'INVALID_PAYMENT', message: 'bad' }] },
    })

    const res = await cart.syncOfflineQueue()

    expect(res).toEqual({ synced: 1, failed: 1 })
    expect(cart.offlineQueue.map(o => o.syncId)).toEqual([second.syncId])
    const stored = await getStoredOfflineOrders()
    expect(stored.map(o => o.syncId)).toEqual([second.syncId])
    expect(stored.map(o => o.syncId)).not.toContain(first.syncId)
  })

  it('keeps every queued order when the request itself fails', async () => {
    const cart = usePosCartStore()
    await queueTwoOfflineSales(cart)
    ;(globalThis as any).$fetch = vi.fn().mockRejectedValue(networkError())

    const res = await cart.syncOfflineQueue()

    expect(res).toEqual({ synced: 0, failed: 2 })
    expect(cart.offlineQueue).toHaveLength(2)
    expect(await getStoredOfflineOrders()).toHaveLength(2)
  })

  it('does not send legacy queued orders whose ids are not UUIDs and keeps them', async () => {
    const cart = usePosCartStore()
    await withOpenSession(cart)
    cart.offlineQueue.push({
      syncId: 'sync-123-abc', receiptNumber: 'OFF-OLD', sessionId: 's1000000-0000-0000-0000-000000000001',
      registerId: 'r1000000-0000-0000-0000-000000000001', customerName: 'Guest', items: [], payments: [],
      subtotal: 1, discountTotal: 0, taxTotal: 0, totalDue: 1, changeGiven: 0, createdAt: new Date().toISOString(),
    })
    const fetchMock = vi.fn().mockResolvedValue({ success: true, data: { processed_count: 0, failed: [] } })
    ;(globalThis as any).$fetch = fetchMock

    const res = await cart.syncOfflineQueue()

    expect(callsTo(fetchMock, '/api/v1/pos/sync/batch')).toHaveLength(0)
    expect(res).toEqual({ synced: 0, failed: 1 })
    expect(cart.offlineQueue).toHaveLength(1)
  })
})
