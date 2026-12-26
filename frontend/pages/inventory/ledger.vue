<template>
  <div class="space-y-6">
    <!-- Page Header -->
    <BasePageHeader
      title="Immutable Stock Movement Ledger"
      subtitle="Chronological audit trail of every stock receipt, transfer dispatch, POS deduction, and count adjustment"
      :breadcrumbs="[
        { label: 'Inventory', to: '/inventory' },
        { label: 'Stock Ledger' },
      ]"
    >
      <template #actions>
        <BaseButton
          variant="outline"
          size="sm"
          icon="ri-stack-line"
          @click="router.push('/inventory/stock')"
        >
          Stock Balances
        </BaseButton>
        <BaseButton
          variant="outline"
          size="sm"
          icon="ri-download-2-line"
          :disabled="entries.length === 0"
          @click="exportLedger"
        >
          Export Ledger
        </BaseButton>
      </template>
    </BasePageHeader>

    <!-- Error / Status Banner -->
    <div
      v-if="errorBanner"
      class="p-4 rounded-lg border bg-rose-50 dark:bg-rose-950/30 border-rose-200 dark:border-rose-900/50 text-rose-700 dark:text-rose-300 flex items-center justify-between gap-4 text-xs"
    >
      <div class="flex items-center gap-2">
        <i class="ri-error-warning-line text-base shrink-0" />
        <span>{{ errorBanner }}</span>
      </div>
      <button
        type="button"
        class="p-2 rounded-md hover:bg-neutral-200/50 dark:hover:bg-neutral-800/50 cursor-pointer"
        @click="errorBanner = ''"
      >
        <i class="ri-close-line text-sm" />
      </button>
    </div>

    <!-- Active Deep-Link SKU Filter Chip -->
    <div
      v-if="selectedVariantId"
      class="p-4 rounded-lg bg-primary-surface dark:bg-primary/20 border border-primary/20 flex items-center justify-between gap-4 text-xs"
    >
      <div class="flex items-center gap-2 text-neutral-800 dark:text-neutral-200">
        <i class="ri-filter-3-line text-primary" />
        <span>
          Filtered by SKU / Variant:
          <span class="font-semibold font-mono">{{ selectedVariantLabel }}</span>
        </span>
      </div>
      <BaseButton
        variant="outline"
        size="sm"
        icon="ri-close-line"
        @click="clearVariantFilter"
      >
        Clear SKU Filter
      </BaseButton>
    </div>

    <!-- Ledger Filters & Table -->
    <BaseCard :padded="false">
      <div class="p-4 flex flex-col xl:flex-row xl:items-center justify-between gap-4 border-b border-neutral-200 dark:border-neutral-800">
        <div class="w-full xl:w-72">
          <BaseInput
            v-model="searchQuery"
            placeholder="Search SKU, product, warehouse..."
            prefix-icon="ri-search-line"
            @input="handleSearch"
          />
        </div>

        <div class="flex flex-wrap items-center gap-4 w-full xl:w-auto justify-end">
          <BaseToggle
            v-if="authStore.activeBranch?.id"
            v-model="scopeToActiveBranch"
            :label="`Active Branch (${authStore.branchName})`"
          />

          <div class="w-56">
            <BaseSelect
              v-model="selectedWarehouseId"
              :options="warehouseOptions"
              placeholder="All Warehouses"
              @update:model-value="fetchLedger"
            />
          </div>

          <div class="w-44">
            <BaseSelect
              v-model="selectedReferenceType"
              :options="referenceTypeOptions"
              :searchable="false"
              placeholder="All Movements"
              @update:model-value="fetchLedger"
            />
          </div>

          <div class="w-32">
            <BaseSelect
              v-model="selectedLimit"
              :options="limitOptions"
              :searchable="false"
              @update:model-value="fetchLedger"
            />
          </div>

          <BaseButton
            variant="outline"
            size="sm"
            icon="ri-refresh-line"
            :loading="isLoading"
            @click="fetchLedger"
          >
            Refresh
          </BaseButton>
        </div>
      </div>

      <!-- Loading Skeleton -->
      <div v-if="isLoading" class="p-6">
        <BaseSkeleton variant="table-row" :count="5" />
      </div>

      <!-- Ledger Table -->
      <div v-else class="overflow-x-auto">
        <table class="w-full text-left text-xs">
          <thead class="bg-neutral-50 dark:bg-neutral-800/60 border-b border-neutral-200 dark:border-neutral-800 text-neutral-500 uppercase tracking-wider">
            <tr>
              <th class="py-4 px-6 font-medium">Timestamp</th>
              <th class="py-4 px-6 font-medium">Warehouse &amp; Branch</th>
              <th class="py-4 px-6 font-medium">SKU &amp; Product</th>
              <th class="py-4 px-6 font-medium">Movement Type</th>
              <th class="py-4 px-6 font-medium text-right">Qty Change</th>
              <th class="py-4 px-6 font-medium text-right">Balance After</th>
              <th class="py-4 px-6 font-medium text-right">Unit Cost</th>
              <th class="py-4 px-6 font-medium">Reference ID</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-neutral-200 dark:divide-neutral-800">
            <tr
              v-for="entry in entries"
              :key="entry.id"
              class="hover:bg-neutral-50 dark:hover:bg-neutral-800/30 transition-colors"
            >
              <td class="py-4 px-6 text-neutral-500 dark:text-neutral-400 whitespace-nowrap">
                {{ formatDateTime(entry.created_at) }}
              </td>

              <td class="py-4 px-6">
                <span class="font-medium text-neutral-900 dark:text-neutral-100 block">
                  {{ entry.warehouse_name }}
                </span>
                <span class="text-neutral-400 block">
                  {{ entry.branch_name || 'Unassigned' }}
                  <template v-if="entry.warehouse_code"> &bull; {{ entry.warehouse_code }}</template>
                </span>
              </td>

              <td class="py-4 px-6">
                <span class="font-semibold text-neutral-900 dark:text-neutral-100 block">
                  {{ entry.product_name || 'Catalog Item' }}
                </span>
                <span class="font-mono text-neutral-400 block">
                  {{ entry.sku }}
                  <template v-if="entry.variant_name"> ({{ entry.variant_name }})</template>
                </span>
              </td>

              <td class="py-4 px-6">
                <BaseBadge :variant="movementBadgeVariant(entry.reference_type)" size="sm" dot>
                  {{ formatMovementType(entry.reference_type) }}
                </BaseBadge>
              </td>

              <td class="py-4 px-6 text-right font-mono font-semibold">
                <span
                  :class="
                    Number(entry.quantity_change) >= 0
                      ? 'text-emerald-600 dark:text-emerald-400'
                      : 'text-rose-600 dark:text-rose-400'
                  "
                >
                  {{ formatSignedQty(entry.quantity_change) }} {{ entry.base_uom || '' }}
                </span>
              </td>

              <td class="py-4 px-6 text-right font-mono font-medium text-neutral-900 dark:text-neutral-100">
                {{ entry.balance_after }} {{ entry.base_uom || '' }}
              </td>

              <td class="py-4 px-6 text-right font-mono text-neutral-500 dark:text-neutral-400">
                {{ money(entry.unit_cost) }}
              </td>

              <td class="py-4 px-6 font-mono text-neutral-400">
                {{ shortUuid(entry.reference_id) }}
              </td>
            </tr>

            <tr v-if="entries.length === 0">
              <td colspan="8" class="py-8 text-center text-neutral-400">
                <i class="ri-history-line text-3xl mb-2 block" />
                <span>No ledger movements found matching current filters.</span>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </BaseCard>
  </div>
</template>

<script setup lang="ts">
import { useBrandingStore } from '~/stores/branding'
import { ref, computed, watch, onMounted } from 'vue'
import { useRoute, useRouter } from '#imports'
import { useApi } from '~/composables/useApi'
import { useAuthStore } from '~/stores/auth'
import BasePageHeader from '~/components/common/BasePageHeader.vue'
import BaseButton from '~/components/common/BaseButton.vue'
import BaseCard from '~/components/common/BaseCard.vue'
import BaseInput from '~/components/common/BaseInput.vue'
import BaseSelect, { type SelectOption } from '~/components/common/BaseSelect.vue'
import BaseBadge from '~/components/common/BaseBadge.vue'
import BaseSkeleton from '~/components/common/BaseSkeleton.vue'
import BaseToggle from '~/components/common/BaseToggle.vue'

const money = useBrandingStore().formatMoney

definePageMeta({
  layout: 'default',
})

const route = useRoute()
const router = useRouter()
const api = useApi()
const authStore = useAuthStore()

const isLoading = ref(true)
const errorBanner = ref('')

const searchQuery = ref('')
const scopeToActiveBranch = ref(true)
const selectedWarehouseId = ref<string | number>('')
const selectedVariantId = ref('')
const selectedReferenceType = ref<string | number>('all')
const selectedLimit = ref<string | number>('100')

const entries = ref<any[]>([])
const warehouses = ref<any[]>([])

const referenceTypeOptions: SelectOption[] = [
  { value: 'all', label: 'All Movement Types' },
  { value: 'adjustment', label: 'Stock Adjustments' },
  { value: 'transfer_out', label: 'Transfer Dispatches (Out)' },
  { value: 'transfer_in', label: 'Transfer Receipts (In)' },
  { value: 'pos_sale', label: 'POS Checkout Sales' },
  { value: 'purchase_grn', label: 'Purchase GRN Receipts' },
  { value: 'invoice', label: 'B2B Tax Invoices' },
]

const limitOptions: SelectOption[] = [
  { value: '50', label: '50 rows' },
  { value: '100', label: '100 rows' },
  { value: '250', label: '250 rows' },
  { value: '500', label: '500 rows' },
]

const warehouseOptions = computed<SelectOption[]>(() => {
  const activeBranchId = authStore.activeBranch?.id
  const active = warehouses.value.filter((w) => w.is_active !== false)
  const list = scopeToActiveBranch.value && activeBranchId
    ? active.filter((w) => w.branch_id === activeBranchId)
    : active

  return [
    {
      value: '',
      label: scopeToActiveBranch.value && activeBranchId
        ? `All ${authStore.branchName} Warehouses`
        : 'All Warehouses',
    },
    ...list.map((w) => ({
      value: w.id,
      label: w.name,
      sublabel: `${w.code} • ${w.branch_name || 'Unassigned'}`,
    })),
  ]
})

const selectedVariantLabel = computed(() => {
  const hit = entries.value.find((e) => e.variant_id === selectedVariantId.value)
  if (hit) {
    return `${hit.sku} — ${hit.product_name || ''}`.trim()
  }
  return selectedVariantId.value
})

function movementBadgeVariant(refType: string): 'success' | 'warning' | 'danger' | 'primary' | 'neutral' {
  switch (String(refType).toLowerCase()) {
    case 'transfer_in':
    case 'purchase_grn':
      return 'success'
    case 'transfer_out':
    case 'pos_sale':
    case 'invoice':
      return 'warning'
    case 'adjustment':
      return 'primary'
    default:
      return 'neutral'
  }
}

function formatMovementType(refType: string): string {
  switch (String(refType).toLowerCase()) {
    case 'adjustment':
      return 'Adjustment'
    case 'transfer_out':
      return 'Transfer Out'
    case 'transfer_in':
      return 'Transfer In'
    case 'pos_sale':
      return 'POS Sale'
    case 'purchase_grn':
      return 'Purchase GRN'
    case 'invoice':
      return 'Tax Invoice'
    default:
      return refType
  }
}

function formatSignedQty(qty: string | number): string {
  const num = Number(qty)
  if (Number.isNaN(num)) return String(qty)
  return num > 0 ? `+${qty}` : String(qty)
}

function formatMoney(val: unknown): string {
  return (Number(val) || 0).toFixed(2)
}

function formatDateTime(dt: string): string {
  if (!dt) return '—'
  return new Date(dt).toLocaleString(undefined, {
    month: 'short',
    day: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
  })
}

function shortUuid(id: string): string {
  if (!id) return '—'
  return id.slice(0, 8).toUpperCase()
}

async function fetchWarehouses() {
  const res = await api.get<any[]>('/settings/warehouses')
  if (res?.success && Array.isArray(res.data)) {
    warehouses.value = res.data
    if (selectedWarehouseId.value && scopeToActiveBranch.value && authStore.activeBranch?.id) {
      const targetWh = warehouses.value.find((w) => w.id === selectedWarehouseId.value)
      if (targetWh && targetWh.branch_id !== authStore.activeBranch.id) {
        scopeToActiveBranch.value = false
      }
    }
  }
}

async function fetchLedger() {
  isLoading.value = true
  errorBanner.value = ''
  try {
    const params = new URLSearchParams()
    if (scopeToActiveBranch.value && authStore.activeBranch?.id) {
      params.set('branch_id', authStore.activeBranch.id)
    }
    if (selectedWarehouseId.value) params.set('warehouse_id', String(selectedWarehouseId.value))
    if (selectedVariantId.value) params.set('variant_id', selectedVariantId.value)
    if (selectedReferenceType.value && selectedReferenceType.value !== 'all') {
      params.set('reference_type', String(selectedReferenceType.value))
    }
    if (searchQuery.value.trim()) params.set('q', searchQuery.value.trim())
    if (selectedLimit.value) params.set('limit', String(selectedLimit.value))

    const res = await api.get<any[]>(`/inventory/ledger?${params.toString()}`)
    if (res?.success) {
      entries.value = res.data || []
    } else if (res?.error) {
      errorBanner.value = res.error.message || 'Failed to load stock movement ledger'
    }
  } catch (err) {
    console.error('Failed to load stock ledger:', err)
    errorBanner.value = 'Network error loading stock ledger entries'
  } finally {
    isLoading.value = false
  }
}

let searchTimer: ReturnType<typeof setTimeout> | null = null
function handleSearch() {
  if (searchTimer) clearTimeout(searchTimer)
  searchTimer = setTimeout(() => {
    fetchLedger()
  }, 300)
}

function clearVariantFilter() {
  selectedVariantId.value = ''
  const nextQuery = { ...route.query }
  delete nextQuery.variant_id
  router.replace({ query: nextQuery })
  fetchLedger()
}

function escapeCsvCell(val: unknown): string {
  const str = String(val ?? '')
  if (str.includes(',') || str.includes('"') || str.includes('\n')) {
    return `"${str.replaceAll('"', '""')}"`
  }
  return str
}

function exportLedger() {
  if (entries.value.length === 0) return
  const headers = [
    'Timestamp',
    'Warehouse',
    'Warehouse Code',
    'Branch',
    'SKU',
    'Product Name',
    'Variant',
    'Movement Type',
    'Quantity Change',
    'Balance After',
    'Base UOM',
    'Unit Cost',
    'Reference ID',
  ]
  const rows = entries.value.map((e) => [
    e.created_at,
    e.warehouse_name,
    e.warehouse_code || '',
    e.branch_name || 'Unassigned',
    e.sku,
    e.product_name || '',
    e.variant_name || '',
    formatMovementType(e.reference_type),
    e.quantity_change,
    e.balance_after,
    e.base_uom || '',
    formatMoney(e.unit_cost),
    e.reference_id,
  ])
  const csv = [headers, ...rows].map((r) => r.map(escapeCsvCell).join(',')).join('\n')
  const blob = new Blob([csv], { type: 'text/csv;charset=utf-8;' })
  const url = URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = url
  link.download = `invostar-stock-ledger-${new Date().toISOString().slice(0, 10)}.csv`
  document.body.appendChild(link)
  link.click()
  document.body.removeChild(link)
  URL.revokeObjectURL(url)
}

watch(
  () => [scopeToActiveBranch.value, authStore.activeBranch?.id],
  () => {
    if (selectedWarehouseId.value && scopeToActiveBranch.value && authStore.activeBranch?.id) {
      const stillInBranch = warehouses.value.some(
        (w) => w.id === selectedWarehouseId.value && w.branch_id === authStore.activeBranch?.id
      )
      if (!stillInBranch) {
        selectedWarehouseId.value = ''
      }
    }
    fetchLedger()
  }
)

onMounted(async () => {
  if (typeof route.query.warehouse_id === 'string' && route.query.warehouse_id) {
    selectedWarehouseId.value = route.query.warehouse_id
  }
  if (typeof route.query.variant_id === 'string' && route.query.variant_id) {
    selectedVariantId.value = route.query.variant_id
    scopeToActiveBranch.value = false
  }
  if (typeof route.query.reference_type === 'string' && route.query.reference_type) {
    selectedReferenceType.value = route.query.reference_type
  }

  await Promise.all([fetchWarehouses(), fetchLedger()])
})
</script>
