import { describe, it, expect, beforeEach, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { useTicketsStore } from '~/stores/tickets'
import type { Ticket } from '~/utils/supportTypes'

vi.mock('~/composables/useApi', () => ({ useApi: () => ({}) }))

describe('useTicketsStore live events', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
  })

  it('applies ticket:status:changed and ignores malformed frames', () => {
    const store = useTicketsStore()
    store.tickets = [{ id: 't1', status: 'new' } as Ticket]

    store.handleWSEvent('not json')
    store.handleWSEvent(JSON.stringify({ type: 'ticket:status:changed', payload: { id: 't1', status: 'resolved' } }))

    expect(store.tickets[0].status).toBe('resolved')
  })
})
