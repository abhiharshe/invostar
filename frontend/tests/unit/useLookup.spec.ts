import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

const get = vi.fn()
vi.mock('~/composables/useApi', () => ({ useApi: () => ({ get }) }))

import { useLookup, useLookupApi } from '~/composables/useLookup'

const page = (ids: string[], totalPages = 1) => ({
  success: true,
  data: ids.map(id => ({ id, label: `Label ${id}` })),
  meta: { total_pages: totalPages },
})
const params = (call: number) => new URL(get.mock.calls[call]![0], 'http://x').searchParams
const ids = (lookup: ReturnType<typeof useLookup>) => lookup.options.value.map(o => o.id)

describe('useLookup', () => {
  beforeEach(() => { get.mockReset(); vi.useFakeTimers() })
  afterEach(() => { vi.useRealTimers() })

  it('loads page by page and stops at the last one', async () => {
    get.mockResolvedValueOnce(page(['a', 'b'], 2)).mockResolvedValueOnce(page(['b', 'c'], 2))
    const lookup = useLookup('products')
    await lookup.open()
    expect(lookup.hasMore.value).toBe(true)
    await lookup.loadMore()
    expect(ids(lookup)).toEqual(['a', 'b', 'c']) // a row that moved between pages appears once
    expect(params(1).get('page')).toBe('2')
    expect(lookup.hasMore.value).toBe(false)
    await lookup.loadMore()
    expect(get).toHaveBeenCalledTimes(2)
  })

  it('sends one request after typing pauses, and searches on the server', async () => {
    get.mockResolvedValue(page(['a']))
    const lookup = useLookup('customers')
    lookup.search('a')
    lookup.search('ac')
    lookup.search('acme & co')
    await vi.advanceTimersByTimeAsync(299)
    expect(get).not.toHaveBeenCalled()
    await vi.advanceTimersByTimeAsync(1)
    expect(get).toHaveBeenCalledTimes(1)
    expect(params(0).get('q')).toBe('acme & co')
  })

  it('ignores a slow answer to an older search', async () => {
    let answerOld!: (v: unknown) => void
    get.mockReturnValueOnce(new Promise(r => { answerOld = r })).mockResolvedValueOnce(page(['new']))
    const lookup = useLookup('vendors')
    const opening = lookup.open()
    lookup.search('new')
    await vi.advanceTimersByTimeAsync(300)
    answerOld(page(['old']))
    await opening
    expect(ids(lookup)).toEqual(['new'])
  })

  it('reads filters at request time and drops empty ones', async () => {
    get.mockResolvedValue(page([]))
    let vendor = 'v1'
    const lookup = useLookup('purchase-orders', () => ({ vendor_id: vendor, exclude: '' }))
    await lookup.open()
    vendor = 'v2'
    await lookup.open()
    expect(params(0).get('vendor_id')).toBe('v1')
    expect(params(1).get('vendor_id')).toBe('v2')
    expect(params(1).has('exclude')).toBe(false)
  })

  it('reports a failed request instead of showing an empty list', async () => {
    get.mockResolvedValue({ success: false, error: { message: 'Forbidden' } })
    const lookup = useLookup('roles')
    await lookup.open()
    expect(lookup.error.value).toBe('Forbidden')
    expect(lookup.loading.value).toBe(false)
  })
})

describe('defaultWarehouseId', () => {
  beforeEach(() => { get.mockReset() })

  it('prefers the branch warehouse, then the primary one', async () => {
    get.mockResolvedValueOnce(page(['branch-wh']))
    expect(await useLookupApi().defaultWarehouseId('b1')).toBe('branch-wh')
    get.mockResolvedValueOnce(page([])).mockResolvedValueOnce(page(['primary']))
    expect(await useLookupApi().defaultWarehouseId('b2')).toBe('primary')
  })
})
