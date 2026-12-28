import { computed, ref } from 'vue'
import { useApi } from '~/composables/useApi'

/** Every source the lookup API serves; see backend/internal/lookups/resources.go. */
export type LookupResource =
  | 'products' | 'variants' | 'categories' | 'brands' | 'uoms'
  | 'customers' | 'vendors' | 'branches' | 'warehouses' | 'registers'
  | 'roles' | 'assignees' | 'tax-categories' | 'tax-groups' | 'accounts'
  | 'fiscal-years' | 'promotions' | 'invoices' | 'purchase-orders'

export interface LookupOption<D = Record<string, unknown>> {
  id: string
  label: string
  sublabel?: string
  code?: string
  data?: D
}

/** What `variants` options carry for order, transfer and purchase lines. Money and factors are strings. */
export interface VariantLookupData {
  product_id: string
  product_name: string
  variant_name: string
  sku: string
  uom_id: string
  uom_code: string
  retail_price: string
  cost_price: string
  units: { uom_id: string; code: string; factor: string }[]
}

export interface CustomerLookupData {
  customer_type: string
  tax_id?: string | null
  payment_terms_days: number
  store_credit_balance: string
}

/** Extra parameters: `exclude` (ids) everywhere, plus the resource's own filters. Empty values are dropped. */
export type LookupFilters = Record<string, string | number | boolean | null | undefined>

const PER_PAGE = 20
const SEARCH_DELAY_MS = 300

function lookupUrl(resource: LookupResource, params: LookupFilters): string {
  const query = new URLSearchParams()
  for (const [key, value] of Object.entries(params)) {
    if (value !== undefined && value !== null && value !== '') query.set(key, String(value))
  }
  return `/lookups/${resource}?${query}`
}

/** One-off reads, for forms that start on a default record or need a field of a known one. */
export function useLookupApi() {
  const api = useApi()

  async function list<D>(resource: LookupResource, params: LookupFilters = {}): Promise<LookupOption<D>[]> {
    const res = await api.get<LookupOption<D>[]>(lookupUrl(resource, params))
    return res.success && Array.isArray(res.data) ? res.data : []
  }

  async function first<D>(resource: LookupResource, filters: LookupFilters = {}): Promise<LookupOption<D> | undefined> {
    return (await list<D>(resource, { ...filters, per_page: 1 }))[0]
  }

  /** The branch's own warehouse when it has one, else the organization's primary. */
  async function defaultWarehouseId(branchId?: string): Promise<string> {
    const own = branchId ? await first('warehouses', { branch_id: branchId }) : undefined
    return (own ?? await first('warehouses'))?.id ?? ''
  }

  return {
    list,
    first,
    defaultWarehouseId,
    byId: async <D>(resource: LookupResource, id: string) => (await list<D>(resource, { ids: id }))[0],
  }
}

/** State of one dropdown: searched on the server, loaded a page at a time. */
export function useLookup(resource: LookupResource, filters: () => LookupFilters = () => ({})) {
  const api = useApi()
  const options = ref<LookupOption[]>([])
  const loading = ref(false)
  const error = ref('')
  const page = ref(0)
  const totalPages = ref(0)
  const hasMore = computed(() => page.value < totalPages.value)

  let query = ''
  let timer: ReturnType<typeof setTimeout> | undefined
  // Only the newest request may write: a slow answer for an old search must not replace a newer one.
  let latest = 0

  async function load(target: number) {
    const request = ++latest
    loading.value = true
    error.value = ''
    const res = await api.get<LookupOption[]>(
      lookupUrl(resource, { ...filters(), q: query.trim(), page: target, per_page: PER_PAGE }),
    )
    if (request !== latest) return
    loading.value = false
    if (!res.success || !Array.isArray(res.data)) {
      error.value = res.error?.message || 'Could not load the options'
      return
    }
    const known = new Set(target === 1 ? [] : options.value.map(o => o.id))
    options.value = [...(target === 1 ? [] : options.value), ...res.data.filter(o => !known.has(o.id))]
    page.value = target
    totalPages.value = res.meta?.total_pages ?? 0
  }

  function reset() {
    options.value = []
    page.value = 0
    totalPages.value = 0
  }

  /** Starts over with an empty search. */
  function open() {
    clearTimeout(timer)
    query = ''
    reset()
    return load(1)
  }

  function search(text: string) {
    clearTimeout(timer)
    query = text
    latest++ // whatever is in flight answers an older question
    loading.value = true
    reset()
    timer = setTimeout(() => load(1), SEARCH_DELAY_MS)
  }

  async function loadMore() {
    if (!loading.value && hasMore.value) await load(page.value + 1)
  }

  function dispose() {
    clearTimeout(timer)
    latest++
  }

  return { options, loading, error, hasMore, open, search, loadMore, dispose }
}
