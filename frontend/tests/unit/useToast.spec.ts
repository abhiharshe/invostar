import { describe, it, expect, vi, afterEach } from 'vitest'
import { useToast } from '../../composables/useToast'

describe('useToast', () => {
  afterEach(() => vi.useRealTimers())

  it('shows a notice to every caller and removes it after a few seconds', () => {
    vi.useFakeTimers()
    useToast().success('Sale recorded')
    expect(useToast().toasts.value.map(t => t.message)).toEqual(['Sale recorded'])
    vi.advanceTimersByTime(4000)
    expect(useToast().toasts.value).toHaveLength(0)
  })
})
