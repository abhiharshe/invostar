<template>
  <div class="space-y-6">
    <!-- Page Header -->
    <BasePageHeader
      title="Multi-Warehouse Stock Balances"
      subtitle="Real-time multi-location inventory levels, reserved stock, and physical audit adjustments"
      :breadcrumbs="[
        { label: 'Inventory', to: '/inventory' },
        { label: 'Stock Balances' },
      ]"
    >
      <template #actions>
        <BaseButton
          variant="outline"
          size="sm"
          icon="ri-history-line"
          @click="router.push('/inventory/ledger')"
        >
          View Ledger
        </BaseButton>
        <BaseButton
          variant="outline"
          size="sm"
          icon="ri-download-2-line"
          :disabled="filteredStock.length === 0"
          @click="exportStock"
        >
          Export Matrix
        </BaseButton>
        <BaseButton
          v-if="can('inventory:adjust:create')"
          variant="primary"
          size="sm"
          icon="ri-equalizer-line"
          @click="openHeaderAdjustDrawer"
        >
          Record Stock Adjustment
        </BaseButton>
      </template>
    </BasePageHeader>

    <!-- Feedback Banner -->
    <div
      v-if="feedbackBanner"
      :class="[
        'p-4 rounded-lg border flex items-center justify-between gap-4 text-xs',
        feedbackBanner.type === 'success'
          ? 'bg-emerald-50 dark:bg-emerald-950/30 border-emerald-200 dark:border-emerald-900/50 text-emerald-700 dark:text-emerald-300'
          : 'bg-rose-50 dark:bg-rose-950/30 border-rose-200 dark:border-rose-900/50 text-rose-700 dark:text-rose-300',
      ]"
    >
      <div class="flex items-center gap-2">
        <i
          :class="[
            feedbackBanner.type === 'success' ? 'ri-checkbox-circle-line' : 'ri-error-warning-line',
            'text-base shrink-0',
          ]"
        />
        <span>{{ feedbackBanner.message }}</span>
      </div>
      <button
        type="button"
        class="p-2 rounded-md hover:bg-neutral-200/50 dark:hover:bg-neutral-800/50 transition-colors cursor-pointer"
        @click="feedbackBanner = null"
      >
        <i class="ri-close-line text-sm" />
      </button>
    </div>

    <!-- Expiry Alerts Banner -->
    <div
      v-if="expiredBatchCount > 0 || expiringSoonBatchCount > 0"
      class="p-4 rounded-lg border flex flex-col sm:flex-row sm:items-center justify-between gap-4 text-xs bg-amber-50 dark:bg-amber-950/30 border-amber-200 dark:border-amber-900/50 text-amber-800 dark:text-amber-200"
    >
      <div class="flex items-center gap-2">
        <i class="ri-alarm-warning-line text-base shrink-0" />
        <span>
          <template v-if="expiredBatchCount > 0">
            <span class="font-semibold">{{ expiredBatchCount }}</span> expired batch lot{{ expiredBatchCount === 1 ? '' : 's' }}
          </template>
          <template v-if="expiredBatchCount > 0 && expiringSoonBatchCount > 0"> and </template>
          <template v-if="expiringSoonBatchCount > 0">
            <span class="font-semibold">{{ expiringSoonBatchCount }}</span> lot{{ expiringSoonBatchCount === 1 ? '' : 's' }} expiring within 30 days
          </template>
        </span>
      </div>
      <BaseButton
        variant="outline"
        size="sm"
        icon="ri-stack-line"
        @click="openExpiringBatchesDrawer"
      >
        View Expiring Lots
      </BaseButton>
    </div>

    <!-- Stock KPI Summary Cards -->
    <div class="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-4">
      <BaseCard>
        <span class="text-xs font-medium text-neutral-500 dark:text-neutral-400">Total Units on Hand</span>
        <div class="mt-2 text-2xl font-semibold text-neutral-900 dark:text-neutral-100">
          {{ totalOnHand }}
        </div>
        <span class="text-xs text-neutral-400 mt-2 block">
          {{ scopeToActiveBranch && authStore.activeBranch?.id ? `In ${authStore.branchName}` : 'Across all warehouses' }}
        </span>
      </BaseCard>

      <BaseCard>
        <span class="text-xs font-medium text-neutral-500 dark:text-neutral-400">Low Stock Reorders</span>
        <div class="mt-2 text-2xl font-semibold text-amber-600 dark:text-amber-400">
          {{ lowStockCount }} Items
        </div>
        <span class="text-xs text-neutral-400 mt-2 block">At or below reorder threshold</span>
      </BaseCard>

      <BaseCard>
        <span class="text-xs font-medium text-neutral-500 dark:text-neutral-400">Reserved for Orders</span>
        <div class="mt-2 text-2xl font-semibold text-neutral-900 dark:text-neutral-100">
          {{ totalReserved }}
        </div>
        <span class="text-xs text-neutral-400 mt-2 block">Committed to active orders</span>
      </BaseCard>

      <BaseCard>
        <span class="text-xs font-medium text-neutral-500 dark:text-neutral-400">Available to Sell</span>
        <div class="mt-2 text-2xl font-semibold text-emerald-600 dark:text-emerald-400">
          {{ totalAvailable }}
        </div>
        <span class="text-xs text-neutral-400 mt-2 block">Ready for cashier checkout</span>
      </BaseCard>
    </div>

    <!-- Filters & Search Toolbar -->
    <BaseCard :padded="false">
      <div class="p-4 flex flex-col xl:flex-row xl:items-center justify-between gap-4 border-b border-neutral-200 dark:border-neutral-800">
        <div class="w-full xl:w-80">
          <BaseInput
            v-model="searchQuery"
            placeholder="Search by SKU, item, or warehouse..."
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

          <div class="w-60">
            <BaseSelect
              v-model="selectedWarehouseId"
              :options="warehouseFilterOptions"
              placeholder="All Warehouses"
              @update:model-value="fetchStockMatrix"
            />
          </div>

          <BaseToggle
            v-model="onlyLowStock"
            label="Low Stock Only"
          />

          <BaseButton
            variant="outline"
            size="sm"
            icon="ri-refresh-line"
            :loading="isLoading"
            @click="fetchStockMatrix"
          >
            Refresh
          </BaseButton>
        </div>
      </div>

      <!-- Loading Skeleton -->
      <div v-if="isLoading" class="p-6">
        <BaseSkeleton variant="table-row" :count="4" />
      </div>

      <!-- Stock Balances Table -->
      <div v-else class="overflow-x-auto">
        <table class="w-full text-left text-xs">
          <thead class="bg-neutral-50 dark:bg-neutral-800/60 border-b border-neutral-200 dark:border-neutral-800 text-neutral-500 uppercase tracking-wider">
            <tr>
              <th class="py-4 px-6 font-medium">Warehouse &amp; Branch</th>
              <th class="py-4 px-6 font-medium">SKU &amp; Item Name</th>
              <th class="py-4 px-6 font-medium text-right">On Hand</th>
              <th class="py-4 px-6 font-medium text-right">Reserved</th>
              <th class="py-4 px-6 font-medium text-right">Available</th>
              <th class="py-4 px-6 font-medium text-right">Reorder Point</th>
              <th class="py-4 px-6 font-medium">Status</th>
              <th class="py-4 px-6 font-medium text-right">Action</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-neutral-200 dark:divide-neutral-800">
            <tr
              v-for="item in filteredStock"
              :key="`${item.warehouse_id}:${item.variant_id}`"
              class="hover:bg-neutral-50 dark:hover:bg-neutral-800/30 transition-colors"
            >
              <!-- Warehouse -->
              <td class="py-4 px-6 font-medium text-neutral-900 dark:text-neutral-100">
                <div class="flex items-center gap-2">
                  <i class="ri-building-2-line text-neutral-400" />
                  <div>
                    <span class="block">{{ item.warehouse_name }}</span>
                    <span class="text-xs font-normal text-neutral-400 block">
                      {{ item.branch_name || 'Unassigned' }}
                      <template v-if="item.warehouse_code"> &bull; {{ item.warehouse_code }}</template>
                    </span>
                  </div>
                </div>
              </td>

              <!-- SKU & Product -->
              <td class="py-4 px-6">
                <span class="font-semibold text-neutral-900 dark:text-neutral-100 block">
                  {{ item.product_name }}
                </span>
                <span class="text-neutral-400 font-mono text-xs block">
                  {{ item.sku }} ({{ item.variant_name }})
                </span>
              </td>

              <!-- On Hand -->
              <td class="py-4 px-6 text-right font-medium text-neutral-900 dark:text-neutral-100">
                {{ item.quantity_on_hand }} {{ item.base_uom }}
              </td>

              <!-- Reserved -->
              <td class="py-4 px-6 text-right text-neutral-500 dark:text-neutral-400">
                {{ item.quantity_reserved }}
              </td>

              <!-- Available -->
              <td class="py-4 px-6 text-right font-semibold text-emerald-600 dark:text-emerald-400">
                {{ item.available_stock }}
              </td>

              <!-- Reorder Point -->
              <td class="py-4 px-6 text-right text-neutral-400">
                {{ item.reorder_point }}
              </td>

              <!-- Status Badge -->
              <td class="py-4 px-6">
                <BaseBadge
                  :variant="item.is_low_stock ? 'warning' : 'success'"
                  size="sm"
                  dot
                >
                  {{ item.is_low_stock ? 'Low Stock' : 'In Stock' }}
                </BaseBadge>
              </td>

              <!-- Actions -->
              <td class="py-4 px-6 text-right">
                <div class="flex items-center justify-end gap-2">
                  <BaseButton
                    variant="ghost"
                    size="sm"
                    icon="ri-stack-line"
                    @click="openBatchesDrawer(item)"
                  >
                    Batches
                  </BaseButton>
                  <BaseButton
                    variant="ghost"
                    size="sm"
                    icon="ri-history-line"
                    @click="openSkuLedger(item)"
                  >
                    Ledger
                  </BaseButton>
                  <BaseButton
                    v-if="can('inventory:adjust:create')"
                    variant="outline"
                    size="sm"
                    icon="ri-equalizer-line"
                    @click="openQuickAdjust(item)"
                  >
                    Adjust
                  </BaseButton>
                </div>
              </td>
            </tr>

            <tr v-if="filteredStock.length === 0">
              <td colspan="8" class="py-8 text-center text-neutral-400">
                <i class="ri-inbox-line text-3xl mb-2 block" />
                <span>No stock records matching current branch or filter criteria.</span>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </BaseCard>

    <!-- Slide-Over Stock Adjustment Drawer -->
    <div v-if="isAdjustmentDrawerOpen" class="fixed inset-0 z-50 overflow-hidden">
      <div class="absolute inset-0 bg-neutral-900/40 backdrop-blur-xs" @click="isAdjustmentDrawerOpen = false" />
      <div class="fixed inset-y-0 right-0 max-w-full flex pl-8">
        <div class="w-screen max-w-md bg-white dark:bg-neutral-900 border-l border-neutral-200 dark:border-neutral-800 shadow-xl p-6 flex flex-col justify-between">
          <!-- Header -->
          <div class="flex items-center justify-between border-b border-neutral-200 dark:border-neutral-800 pb-4">
            <div>
              <h3 class="text-base font-semibold text-neutral-900 dark:text-neutral-100">
                Record Stock Adjustment
              </h3>
              <p class="text-xs text-neutral-500 dark:text-neutral-400 mt-2">
                Adjust physical stock with row-level locking and immutable ledger audit
              </p>
            </div>
            <button
              type="button"
              class="p-2 text-neutral-400 hover:text-neutral-700 dark:hover:text-neutral-200 cursor-pointer"
              @click="isAdjustmentDrawerOpen = false"
            >
              <i class="ri-close-line text-lg" />
            </button>
          </div>

          <!-- Form Body -->
          <div class="py-6 space-y-4 overflow-y-auto flex-1">
            <div
              v-if="drawerError"
              class="p-4 rounded-md bg-rose-50 dark:bg-rose-950/30 border border-rose-200 dark:border-rose-900/50 text-xs text-rose-700 dark:text-rose-300"
            >
              {{ drawerError }}
            </div>

            <BaseSelect
              v-model="adjustmentForm.warehouse_id"
              label="Target Warehouse Location"
              :options="adjustmentWarehouseOptions"
              placeholder="Select warehouse..."
              required
            />

            <BaseSelect
              v-model="adjustmentForm.variant_id"
              label="Product SKU / Variant"
              :options="variantSelectOptions"
              placeholder="Search SKU or product name..."
              required
            />

            <div class="p-4 rounded-lg bg-neutral-50 dark:bg-neutral-800/60 border border-neutral-200 dark:border-neutral-800 text-xs flex items-center justify-between">
              <div>
                <span class="text-neutral-400 block">Current On-Hand Balance</span>
                <span class="font-semibold text-neutral-900 dark:text-neutral-100 text-sm">
                  {{ selectedPairStock ? `${selectedPairStock.quantity_on_hand} ${selectedPairStock.base_uom}` : '0 (No stock row yet)' }}
                </span>
              </div>
              <div class="text-right">
                <span class="text-neutral-400 block">Available</span>
                <span class="font-semibold text-emerald-600 dark:text-emerald-400 text-sm">
                  {{ selectedPairStock ? selectedPairStock.available_stock : '0' }}
                </span>
              </div>
            </div>

            <BaseSelect
              v-model="adjustmentForm.reason_code"
              label="Adjustment Reason Code"
              :options="reasonCodeOptions"
              :searchable="false"
              required
            />

            <BaseInput
              v-model="adjustmentForm.quantity"
              type="number"
              label="Adjustment Quantity Delta"
              placeholder="e.g. -5 for damage, 10 for surplus"
              required
              hint="Negative deducts stock; positive adds stock"
            />

            <BaseInput
              v-model="adjustmentForm.notes"
              label="Audit Notes &amp; Authorization"
              placeholder="e.g. Cycle count variance verified by branch manager"
            />
          </div>

          <!-- Footer -->
          <div class="border-t border-neutral-200 dark:border-neutral-800 pt-4 flex items-center justify-end gap-2">
            <BaseButton
              variant="outline"
              size="sm"
              @click="isAdjustmentDrawerOpen = false"
            >
              Cancel
            </BaseButton>
            <BaseButton
              variant="primary"
              size="sm"
              :loading="isAdjusting"
              icon="ri-check-line"
              @click="submitAdjustment"
            >
              Post Adjustment
            </BaseButton>
          </div>
        </div>
      </div>
    </div>

    <!-- Batch & Expiry Lots Drawer -->
    <BaseDrawer
      v-model="isBatchesDrawerOpen"
      :title="batchesDrawerTitle"
      :subtitle="batchesDrawerSubtitle"
      size="lg"
    >
      <div v-if="isBatchesLoading" class="space-y-2">
        <BaseSkeleton variant="table-row" :count="3" />
      </div>

      <div v-else-if="batchesError" class="p-4 rounded-lg bg-rose-50 dark:bg-rose-950/30 border border-rose-200 dark:border-rose-900/50 text-xs text-rose-700 dark:text-rose-300">
        {{ batchesError }}
      </div>

      <div v-else-if="selectedBatches.length === 0" class="py-8 text-center text-xs text-neutral-500 dark:text-neutral-400">
        <i class="ri-stack-line text-3xl mb-2 block" />
        <span>No active batch lots found.</span>
      </div>

      <div v-else class="overflow-x-auto border border-neutral-200 dark:border-neutral-800 rounded-lg">
        <table class="w-full text-left text-xs">
          <thead class="bg-neutral-50 dark:bg-neutral-800/60 border-b border-neutral-200 dark:border-neutral-800 text-neutral-600 dark:text-neutral-400 uppercase tracking-wider">
            <tr>
              <th class="py-2 px-4 font-medium">Batch #</th>
              <th v-if="isExpiringView" class="py-2 px-4 font-medium">Item / Warehouse</th>
              <th class="py-2 px-4 font-medium">Expiry</th>
              <th class="py-2 px-4 font-medium text-right">Qty</th>
              <th class="py-2 px-4 font-medium text-right">Unit Cost</th>
              <th class="py-2 px-4 font-medium">Status</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-neutral-200 dark:divide-neutral-800">
            <tr
              v-for="batch in selectedBatches"
              :key="batch.id"
              class="hover:bg-neutral-50 dark:hover:bg-neutral-800/30 transition-colors"
            >
              <td class="py-2 px-4 font-mono font-medium text-neutral-900 dark:text-neutral-100">
                {{ batch.batch_number }}
              </td>
              <td v-if="isExpiringView" class="py-2 px-4 text-neutral-700 dark:text-neutral-300">
                <span class="font-medium block">{{ batch.product_name || batch.sku }}</span>
                <span class="text-neutral-500 dark:text-neutral-400 block">{{ batch.warehouse_name }}</span>
              </td>
              <td class="py-2 px-4 text-neutral-700 dark:text-neutral-300">
                {{ formatBatchDate(batch.expiry_date) }}
              </td>
              <td class="py-2 px-4 text-right font-medium text-neutral-900 dark:text-neutral-100">
                {{ batch.quantity_on_hand }}
              </td>
              <td class="py-2 px-4 text-right text-neutral-700 dark:text-neutral-300">
                {{ money(batch.unit_cost) }}
              </td>
              <td class="py-2 px-4">
                <BaseBadge
                  :variant="batch.is_expired ? 'danger' : batch.is_expiring_soon ? 'warning' : 'success'"
                  size="sm"
                  dot
                >
                  {{ batch.is_expired ? 'Expired' : batch.is_expiring_soon ? `Expiring (${batch.days_to_expiry}d)` : 'OK' }}
                </BaseBadge>
              </td>
            </tr>
          </tbody>
        </table>
      </div>

      <template #footer>
        <BaseButton variant="outline" size="sm" @click="isBatchesDrawerOpen = false">
          Close
        </BaseButton>
      </template>
    </BaseDrawer>
  </div>
</template>

<script setup lang="ts">
import { useBrandingStore } from '~/stores/branding'
import { ref, computed, reactive, watch, onMounted } from 'vue'
import { useRouter } from '#imports'
import { useApi } from '~/composables/useApi'
import { useAuthStore } from '~/stores/auth'
import { usePermissions } from '~/composables/usePermissions'
import BasePageHeader from '~/components/common/BasePageHeader.vue'
import BaseButton from '~/components/common/BaseButton.vue'
import BaseCard from '~/components/common/BaseCard.vue'
import BaseInput from '~/components/common/BaseInput.vue'
import BaseSelect, { type SelectOption } from '~/components/common/BaseSelect.vue'
import BaseToggle from '~/components/common/BaseToggle.vue'
import BaseBadge from '~/components/common/BaseBadge.vue'
import BaseSkeleton from '~/components/common/BaseSkeleton.vue'
import BaseDrawer from '~/components/common/BaseDrawer.vue'

const money = useBrandingStore().formatMoney

interface StockBatchDto {
  id: string
  warehouse_id: string
  warehouse_name?: string
  variant_id: string
  sku?: string
  product_name?: string
  batch_number: string
  expiry_date?: string | null
  quantity_on_hand: string
  unit_cost: string
  days_to_expiry?: number | null
  is_expired: boolean
  is_expiring_soon: boolean
}

definePageMeta({
  layout: 'default',
})

const router = useRouter()
const api = useApi()
const authStore = useAuthStore()
const { can } = usePermissions()

const isLoading = ref(true)
const isAdjusting = ref(false)
const isAdjustmentDrawerOpen = ref(false)
const scopeToActiveBranch = ref(true)

const feedbackBanner = ref<{ type: 'success' | 'error'; message: string } | null>(null)
const drawerError = ref('')

const searchQuery = ref('')
const selectedWarehouseId = ref<string | number>('')
const onlyLowStock = ref(false)

const stockItems = ref<any[]>([])
const warehouses = ref<any[]>([])
const catalogProducts = ref<any[]>([])
const expiringBatches = ref<StockBatchDto[]>([])

const isBatchesDrawerOpen = ref(false)
const isBatchesLoading = ref(false)
const isExpiringView = ref(false)
const batchesError = ref('')
const batchesDrawerTitle = ref('Batch & Expiry Lots')
const batchesDrawerSubtitle = ref('Sorted by FEFO (earliest expiry first)')
const selectedBatches = ref<StockBatchDto[]>([])

const expiredBatchCount = computed(() => expiringBatches.value.filter((b) => b.is_expired).length)
const expiringSoonBatchCount = computed(() => expiringBatches.value.filter((b) => b.is_expiring_soon).length)

const adjustmentForm = reactive({
  warehouse_id: '' as string | number,
  variant_id: '' as string | number,
  reason_code: 'count_variance' as string | number,
  quantity: '-1',
  notes: '',
})

const reasonCodeOptions: SelectOption[] = [
  { value: 'count_variance', label: 'Physical Inventory Audit Variance' },
  { value: 'damaged', label: 'Damaged / Broken Goods' },
  { value: 'expired', label: 'Expired / Past Shelf-Life' },
  { value: 'theft', label: 'Theft / Unaccounted Loss' },
  { value: 'shrinkage', label: 'Operational Shrinkage' },
  { value: 'surplus', label: 'Surplus Intake Found' },
]

const warehouseFilterOptions = computed<SelectOption[]>(() => {
  const activeBranchId = authStore.activeBranch?.id
  const activeList = warehouses.value.filter((w) => w.is_active !== false)
  const scopedList = scopeToActiveBranch.value && activeBranchId
    ? activeList.filter((w) => w.branch_id === activeBranchId)
    : activeList

  return [
    {
      value: '',
      label: scopeToActiveBranch.value && activeBranchId
        ? `All ${authStore.branchName} Warehouses`
        : 'All Organization Warehouses',
    },
    ...scopedList.map((w) => ({
      value: w.id,
      label: w.name,
      sublabel: `${w.code} • ${w.branch_name || 'Unassigned'}`,
    })),
  ]
})

const adjustmentWarehouseOptions = computed<SelectOption[]>(() => {
  const activeBranchId = authStore.activeBranch?.id
  const active = warehouses.value.filter((w) => w.is_active !== false)
  const sorted = [...active].sort((a, b) => {
    const aMatch = activeBranchId && a.branch_id === activeBranchId ? 0 : 1
    const bMatch = activeBranchId && b.branch_id === activeBranchId ? 0 : 1
    return aMatch - bMatch || String(a.name).localeCompare(String(b.name))
  })
  return sorted.map((w) => ({
    value: w.id,
    label: w.name,
    sublabel: `${w.code} • ${w.branch_name || 'Unassigned'}`,
  }))
})

const variantSelectOptions = computed<SelectOption[]>(() => {
  const map = new Map<string, SelectOption>()

  for (const prod of catalogProducts.value) {
    for (const v of prod.variants || []) {
      map.set(v.id, {
        value: v.id,
        label: `${v.sku} — ${prod.name}`,
        sublabel: `${v.variant_name || 'Standard'} • Base UOM: ${prod.base_uom || 'PCS'}`,
      })
    }
  }

  for (const st of stockItems.value) {
    if (!map.has(st.variant_id)) {
      map.set(st.variant_id, {
        value: st.variant_id,
        label: `${st.sku} — ${st.product_name}`,
        sublabel: `${st.variant_name || 'Standard'} • On hand: ${st.quantity_on_hand} ${st.base_uom}`,
      })
    }
  }

  return Array.from(map.values())
})

const selectedPairStock = computed(() => {
  if (!adjustmentForm.warehouse_id || !adjustmentForm.variant_id) return null
  return stockItems.value.find(
    (s) => s.warehouse_id === adjustmentForm.warehouse_id && s.variant_id === adjustmentForm.variant_id
  ) || null
})

function showBanner(type: 'success' | 'error', message: string) {
  feedbackBanner.value = { type, message }
}

async function fetchLookups() {
  const [whRes, prodRes] = await Promise.all([
    api.get<any[]>('/settings/warehouses'),
    api.get<any[]>('/catalog/products?status=active'),
  ])
  if (whRes?.success && Array.isArray(whRes.data)) {
    warehouses.value = whRes.data
  }
  if (prodRes?.success && Array.isArray(prodRes.data)) {
    catalogProducts.value = prodRes.data
  }
}

async function fetchStockMatrix() {
  isLoading.value = true
  try {
    const params = new URLSearchParams()
    if (selectedWarehouseId.value) params.set('warehouse_id', String(selectedWarehouseId.value))
    if (scopeToActiveBranch.value && authStore.activeBranch?.id) {
      params.set('branch_id', authStore.activeBranch.id)
    }
    if (onlyLowStock.value) params.set('low_stock', 'true')
    if (searchQuery.value.trim()) params.set('q', searchQuery.value.trim())

    const res = await api.get<any[]>(`/inventory/stock-matrix?${params.toString()}`)
    if (res?.success) {
      stockItems.value = res.data || []
    } else if (res?.error) {
      showBanner('error', res.error.message || 'Failed to load stock matrix')
    }
  } catch (err) {
    console.error('Failed to load stock matrix:', err)
    showBanner('error', 'Network error loading stock balances')
  } finally {
    isLoading.value = false
  }
}

let searchTimer: ReturnType<typeof setTimeout> | null = null
function handleSearch() {
  if (searchTimer) clearTimeout(searchTimer)
  searchTimer = setTimeout(() => {
    fetchStockMatrix()
  }, 300)
}

const filteredStock = computed(() => {
  const q = searchQuery.value.trim().toLowerCase()
  return stockItems.value.filter((item) => {
    const matchQuery =
      !q ||
      String(item.sku || '').toLowerCase().includes(q) ||
      String(item.product_name || '').toLowerCase().includes(q) ||
      String(item.warehouse_name || '').toLowerCase().includes(q) ||
      String(item.branch_name || '').toLowerCase().includes(q)

    const matchWarehouse = !selectedWarehouseId.value || item.warehouse_id === selectedWarehouseId.value
    const matchLow = !onlyLowStock.value || item.is_low_stock

    return matchQuery && matchWarehouse && matchLow
  })
})

const totalOnHand = computed(() => {
  return filteredStock.value.reduce((acc, curr) => acc + (Number(curr.quantity_on_hand) || 0), 0)
})

const totalReserved = computed(() => {
  return filteredStock.value.reduce((acc, curr) => acc + (Number(curr.quantity_reserved) || 0), 0)
})

const totalAvailable = computed(() => {
  return filteredStock.value.reduce((acc, curr) => acc + (Number(curr.available_stock) || 0), 0)
})

const lowStockCount = computed(() => {
  return filteredStock.value.filter((i) => i.is_low_stock).length
})

function openQuickAdjust(item: any) {
  drawerError.value = ''
  adjustmentForm.warehouse_id = item.warehouse_id
  adjustmentForm.variant_id = item.variant_id
  adjustmentForm.reason_code = 'count_variance'
  adjustmentForm.quantity = '-1'
  adjustmentForm.notes = ''
  isAdjustmentDrawerOpen.value = true
}

function openHeaderAdjustDrawer() {
  drawerError.value = ''
  const defaultWh =
    (selectedWarehouseId.value ? String(selectedWarehouseId.value) : '') ||
    adjustmentWarehouseOptions.value[0]?.value ||
    ''
  adjustmentForm.warehouse_id = defaultWh
  adjustmentForm.variant_id = variantSelectOptions.value[0]?.value || ''
  adjustmentForm.reason_code = 'count_variance'
  adjustmentForm.quantity = '1'
  adjustmentForm.notes = ''
  isAdjustmentDrawerOpen.value = true
}

function openSkuLedger(item: any) {
  router.push(`/inventory/ledger?warehouse_id=${item.warehouse_id}&variant_id=${item.variant_id}`)
}

function formatBatchDate(iso?: string | null): string {
  if (!iso) return 'No Expiry'
  return iso.slice(0, 10)
}

async function fetchExpiringBatches() {
  try {
    const res = await api.get<StockBatchDto[]>('/inventory/batches?expiring_days=30')
    if (res?.success && Array.isArray(res.data)) {
      expiringBatches.value = res.data
    }
  } catch {
    // Non-blocking alert banner
  }
}

async function openBatchesDrawer(item: any) {
  isExpiringView.value = false
  batchesDrawerTitle.value = `Batches — ${item.sku}`
  batchesDrawerSubtitle.value = `${item.product_name} at ${item.warehouse_name} (FEFO order)`
  batchesError.value = ''
  selectedBatches.value = []
  isBatchesDrawerOpen.value = true
  isBatchesLoading.value = true
  try {
    const params = new URLSearchParams({
      warehouse_id: String(item.warehouse_id),
      variant_id: String(item.variant_id),
    })
    const res = await api.get<StockBatchDto[]>(`/inventory/batches?${params.toString()}`)
    if (res?.success && Array.isArray(res.data)) {
      selectedBatches.value = res.data
    } else {
      batchesError.value = res?.error?.message || 'Failed to load batch lots'
    }
  } catch {
    batchesError.value = 'Network error loading batch lots'
  } finally {
    isBatchesLoading.value = false
  }
}

function openExpiringBatchesDrawer() {
  isExpiringView.value = true
  batchesDrawerTitle.value = 'Expired & Expiring Batch Lots'
  batchesDrawerSubtitle.value = 'Lots expired or expiring within 30 days (FEFO order)'
  batchesError.value = ''
  selectedBatches.value = expiringBatches.value
  isBatchesDrawerOpen.value = true
}

async function submitAdjustment() {
  drawerError.value = ''
  if (!adjustmentForm.warehouse_id || !adjustmentForm.variant_id) {
    drawerError.value = 'Both warehouse location and product SKU are required.'
    return
  }
  const qty = Number(adjustmentForm.quantity)
  if (!qty || Number.isNaN(qty)) {
    drawerError.value = 'Adjustment quantity delta must be a non-zero number.'
    return
  }

  isAdjusting.value = true
  try {
    const payload = {
      warehouse_id: String(adjustmentForm.warehouse_id),
      variant_id: String(adjustmentForm.variant_id),
      quantity_adjusted: String(adjustmentForm.quantity),
      reason_code: String(adjustmentForm.reason_code || 'count_variance'),
      notes: adjustmentForm.notes.trim(),
    }
    const res = await api.post<any>('/inventory/adjustments', payload)
    if (!res?.success) {
      drawerError.value = res?.error?.message || 'Failed to record stock adjustment'
      return
    }
    isAdjustmentDrawerOpen.value = false
    const adjNum = res.data?.adjustment_number || 'Adjustment'
    const newBal = res.data?.balance_after ?? ''
    showBanner(
      'success',
      `${adjNum} posted (${qty > 0 ? `+${qty}` : qty}). New warehouse balance: ${newBal}.`
    )
    await fetchStockMatrix()
  } catch (err: any) {
    drawerError.value = err?.message || 'Failed to record adjustment'
  } finally {
    isAdjusting.value = false
  }
}

function escapeCsvCell(val: unknown): string {
  const str = String(val ?? '')
  if (str.includes(',') || str.includes('"') || str.includes('\n')) {
    return `"${str.replaceAll('"', '""')}"`
  }
  return str
}

function exportStock() {
  if (filteredStock.value.length === 0) return
  const headers = [
    'Warehouse',
    'Warehouse Code',
    'Branch',
    'SKU',
    'Product Name',
    'Variant',
    'Base UOM',
    'On Hand',
    'Reserved',
    'Available',
    'Reorder Point',
    'Low Stock',
  ]
  const rows = filteredStock.value.map((item) => [
    item.warehouse_name,
    item.warehouse_code || '',
    item.branch_name || 'Unassigned',
    item.sku,
    item.product_name,
    item.variant_name,
    item.base_uom,
    item.quantity_on_hand,
    item.quantity_reserved,
    item.available_stock,
    item.reorder_point,
    item.is_low_stock ? 'Yes' : 'No',
  ])
  const csv = [headers, ...rows].map((r) => r.map(escapeCsvCell).join(',')).join('\n')
  const blob = new Blob([csv], { type: 'text/csv;charset=utf-8;' })
  const url = URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = url
  link.download = `invostar-stock-matrix-${new Date().toISOString().slice(0, 10)}.csv`
  document.body.appendChild(link)
  link.click()
  document.body.removeChild(link)
  URL.revokeObjectURL(url)
}

watch(
  () => [scopeToActiveBranch.value, authStore.activeBranch?.id],
  () => {
    if (selectedWarehouseId.value) {
      const stillValid = warehouseFilterOptions.value.some((o) => o.value === selectedWarehouseId.value)
      if (!stillValid) selectedWarehouseId.value = ''
    }
    fetchStockMatrix()
  }
)

watch(onlyLowStock, () => {
  fetchStockMatrix()
})

onMounted(async () => {
  await Promise.all([fetchLookups(), fetchStockMatrix(), fetchExpiringBatches()])
})
</script>
