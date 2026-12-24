import { defineStore } from 'pinia'
import { authHeaders, failureOf, type ApiEnvelope } from '../utils/posApi'
import { fromCents, roundMoney, toCents } from '../utils/money'
import { cacheShift, readCachedShift } from '../utils/shiftCache'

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
  totalCashRefunds: number
}

export interface ShiftSummary {
  openingFloat: number
  totalCashSales: number
  totalCardSales: number
  totalSafeDrops: number
  totalCashRefunds: number
  countedCash: number
  expectedCash: number
  variance: number
}

interface ApiSession {
  id: string
  register_id: string
  register_name?: string
  cashier_name?: string
  status: 'open' | 'closed'
  opening_float: number | string
  total_cash_sales: number | string
  total_card_sales: number | string
  total_safe_drops: number | string
  total_cash_refunds?: number | string
  counted_cash?: number | string
  variance?: number | string
  opened_at: string
}

function emptySession(): CashierSession {
  return {
    id: '',
    registerId: '',
    registerCode: '',
    cashierName: '',
    openingFloat: 0,
    status: 'closed',
    openedAt: '',
    totalCashSales: 0,
    totalCardSales: 0,
    totalSafeDrops: 0,
    totalCashRefunds: 0,
  }
}

function mapSession(d: ApiSession): CashierSession {
  return {
    id: d.id,
    registerId: d.register_id,
    registerCode: d.register_name || '',
    cashierName: d.cashier_name || '',
    openingFloat: Number(d.opening_float),
    status: d.status,
    openedAt: d.opened_at,
    totalCashSales: Number(d.total_cash_sales),
    totalCardSales: Number(d.total_card_sales),
    totalSafeDrops: Number(d.total_safe_drops),
    totalCashRefunds: Number(d.total_cash_refunds ?? 0),
  }
}

/** Cash that should be in the drawer: float plus cash sales, less cash refunds and safe drops. */
function drawerCash(s: CashierSession): number {
  return fromCents(toCents(s.openingFloat) + toCents(s.totalCashSales) - toCents(s.totalCashRefunds ?? 0) - toCents(s.totalSafeDrops))
}

/** The cashier's shift on this register. */
export const useRegisterStore = defineStore('register', () => {
  // No shift is open until the cashier opens one (or the server reports an active one).
  const session = ref<CashierSession>(emptySession())
  const sessionError = ref<string>('')
  const hasOpenSession = computed(() => session.value.status === 'open' && !!session.value.id)
  const expectedCash = computed(() => drawerCash(session.value))

  // Cashier Session Operations (all persisted by the POS API)
  async function loadActiveSession(): Promise<void> {
    sessionError.value = ''
    try {
      const res = await $fetch<ApiEnvelope<ApiSession>>('/api/v1/pos/sessions/active', { headers: authHeaders() })
      session.value = res?.data ? mapSession(res.data) : emptySession()
      cacheShift(session.value)
    } catch (err) {
      const f = failureOf(err)
      if (f.status === 404) {
        session.value = emptySession()
        cacheShift(session.value)
        return
      }
      // Network or server trouble: keep the shift we already know about, or the one saved on
      // this device after a reload, and tell the page. A 4xx is an answer, not an outage.
      const unreachable = f.status === undefined || f.status >= 500
      if (unreachable && !hasOpenSession.value) {
        session.value = readCachedShift() ?? session.value
      }
      sessionError.value = f.message
    }
  }

  async function openSession(registerId: string, floatAmount: number): Promise<void> {
    try {
      const res = await $fetch<ApiEnvelope<ApiSession>>('/api/v1/pos/sessions/open', {
        method: 'POST',
        headers: authHeaders(),
        body: { register_id: registerId, opening_float: roundMoney(floatAmount) },
      })
      if (!res?.data) throw new Error('Unexpected response while opening the shift')
      session.value = mapSession(res.data)
      cacheShift(session.value)
    } catch (err) {
      throw new Error(failureOf(err).message)
    }
  }

  async function closeSession(countedCash: number): Promise<ShiftSummary> {
    try {
      const res = await $fetch<ApiEnvelope<ApiSession>>('/api/v1/pos/sessions/close', {
        method: 'POST',
        headers: authHeaders(),
        body: { session_id: session.value.id, counted_cash: roundMoney(countedCash) },
      })
      if (!res?.data) throw new Error('Unexpected response while closing the shift')
      const closed = mapSession(res.data)
      session.value = closed
      cacheShift(closed)
      return {
        openingFloat: closed.openingFloat,
        totalCashSales: closed.totalCashSales,
        totalCardSales: closed.totalCardSales,
        totalSafeDrops: closed.totalSafeDrops,
        totalCashRefunds: closed.totalCashRefunds,
        countedCash: Number(res.data.counted_cash ?? countedCash),
        expectedCash: drawerCash(closed),
        variance: Number(res.data.variance ?? 0),
      }
    } catch (err) {
      throw new Error(failureOf(err).message)
    }
  }

  async function recordSafeDrop(amount: number, reason?: string): Promise<void> {
    try {
      const res = await $fetch<ApiEnvelope<ApiSession>>('/api/v1/pos/sessions/safe-drop', {
        method: 'POST',
        headers: authHeaders(),
        body: { session_id: session.value.id, amount: roundMoney(amount), reason },
      })
      if (!res?.data) throw new Error('Unexpected response while recording the safe drop')
      session.value = mapSession(res.data)
      cacheShift(session.value)
    } catch (err) {
      throw new Error(failureOf(err).message)
    }
  }

  /** Keeps the shift totals current between server refreshes. */
  function addSaleTotals(cash: number, card: number): void {
    session.value.totalCashSales = fromCents(toCents(session.value.totalCashSales) + toCents(cash))
    session.value.totalCardSales = fromCents(toCents(session.value.totalCardSales) + toCents(card))
    cacheShift(session.value)
  }

  return {
    session,
    sessionError,
    hasOpenSession,
    expectedCash,
    loadActiveSession,
    openSession,
    closeSession,
    recordSafeDrop,
    addSaleTotals,
  }
})
