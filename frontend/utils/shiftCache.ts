// Remembers the open shift on this device so a reload without a server can keep selling.
// Entries are keyed by organization and user: one cashier never picks up another's shift.
import { useAuthStore } from '../stores/auth'
import type { CashierSession } from '../stores/register'

function cacheKey(): string | null {
  try {
    const user = useAuthStore().user
    return user?.id && user.organization_id ? `invostar_pos_shift:${user.organization_id}:${user.id}` : null
  } catch {
    return null
  }
}

/** Stores an open shift, or forgets the stored one when the shift is no longer open. */
export function cacheShift(session: CashierSession): void {
  const key = cacheKey()
  if (!key || typeof localStorage === 'undefined') return
  try {
    if (session.status === 'open' && session.id) {
      localStorage.setItem(key, JSON.stringify(session))
    } else {
      localStorage.removeItem(key)
    }
  } catch (err) {
    console.warn('POS: could not save the shift on this device:', err)
  }
}

export function readCachedShift(): CashierSession | null {
  const key = cacheKey()
  if (!key || typeof localStorage === 'undefined') return null
  try {
    const stored = JSON.parse(localStorage.getItem(key) ?? 'null') as CashierSession | null
    return stored?.id && stored.status === 'open' ? stored : null
  } catch (err) {
    console.warn('POS: could not read the saved shift:', err)
    return null
  }
}
