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
          icon="ri-download-2-line"
          @click="exportStock"
        >
          Export Matrix
        </BaseButton>
        <BaseButton
          variant="filled"
          size="sm"
          icon="ri-equalizer-line"
          @click="isAdjustmentModalOpen = true"
        >
          Record Stock Adjustment
        </BaseButton>
      </template>
    </BasePageHeader>

    <!-- Stock KPI Summary Cards -->
    <div class="grid grid-cols-1 sm:grid-cols-4 gap-4">
      <BaseCard>
        <span class="text-xs font-medium text-neutral-500 dark:text-neutral-400">Total Units on Hand</span>
        <div class="mt-2 text-2xl font-semibold text-neutral-900 dark:text-neutral-100">
          {{ totalOnHand }}
        </div>
        <span class="text-xs text-neutral-400 mt-1 block">Across all warehouses</span>
      </BaseCard>

      <BaseCard>
        <span class="text-xs font-medium text-neutral-500 dark:text-neutral-400">Low Stock Reorders</span>
        <div class="mt-2 text-2xl font-semibold text-amber-600 dark:text-amber-400">
          {{ lowStockCount }} Items
        </div>
        <span class="text-xs text-neutral-400 mt-1 block">At or below reorder threshold</span>
      </BaseCard>

      <BaseCard>
        <span class="text-xs font-medium text-neutral-500 dark:text-neutral-400">Reserved for Orders</span>
        <div class="mt-2 text-2xl font-semibold text-neutral-900 dark:text-neutral-100">
          {{ totalReserved }}
        </div>
        <span class="text-xs text-neutral-400 mt-1 block">Committed to active orders</span>
      </BaseCard>

      <BaseCard>
        <span class="text-xs font-medium text-neutral-500 dark:text-neutral-400">Available to Sell</span>
        <div class="mt-2 text-2xl font-semibold text-emerald-600 dark:text-emerald-400">
          {{ totalAvailable }}
        </div>
        <span class="text-xs text-neutral-400 mt-1 block">Ready for cashier checkout</span>
      </BaseCard>
    </div>

    <!-- Filters & Search Toolbar -->
    <BaseCard :padded="false">
      <div class="p-4 flex flex-col sm:flex-row items-center justify-between gap-4 border-b border-neutral-200 dark:border-neutral-800">
        <div class="w-full sm:w-80">
          <BaseInput
            v-model="searchQuery"
            placeholder="Search by SKU, item, or warehouse..."
            prefix-icon="ri-search-line"
          />
        </div>

        <div class="flex items-center gap-4 w-full sm:w-auto justify-end">
          <select
            v-model="selectedWarehouse"
            class="rounded-md border border-neutral-200 dark:border-neutral-800 bg-white dark:bg-neutral-900 px-4 py-2 text-xs text-neutral-700 dark:text-neutral-300 outline-none focus:border-primary"
          >
            <option value="">All Warehouses</option>
            <option value="Main Central Warehouse">Main Central Warehouse</option>
            <option value="Downtown Store Warehouse">Downtown Store Warehouse</option>
          </select>

          <!-- Low Stock Only Toggle -->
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
              <th class="py-4 px-6 font-medium">Warehouse</th>
              <th class="py-4 px-6 font-medium">SKU & Item Name</th>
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
                  <span>{{ item.warehouse_name }}</span>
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

              <!-- Quick Action -->
              <td class="py-4 px-6 text-right">
                <BaseButton
                  variant="outline"
                  size="sm"
                  icon="ri-equalizer-line"
                  @click="openQuickAdjust(item)"
                >
                  Adjust
                </BaseButton>
              </td>
            </tr>

            <tr v-if="filteredStock.length === 0">
              <td colspan="8" class="py-8 text-center text-neutral-400">
                <i class="ri-inbox-line text-3xl mb-2 block" />
                <span>No stock records matching current filters.</span>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </BaseCard>

    <!-- Stock Adjustment Modal -->
    <BaseModal
      v-model="isAdjustmentModalOpen"
      title="Record Stock Adjustment"
      subtitle="Adjust stock balances for shrinkage, damage, theft, or audit count variances"
      size="md"
    >
      <div class="space-y-4">
        <div class="p-4 rounded-lg bg-neutral-50 dark:bg-neutral-800/60 border border-neutral-200 dark:border-neutral-800 text-xs">
          <span class="font-semibold text-neutral-900 dark:text-neutral-100 block">
            Target Item: {{ selectedItem ? selectedItem.product_name : 'Selected Inventory SKU' }}
          </span>
          <span class="text-neutral-400">
            Location: {{ selectedItem ? selectedItem.warehouse_name : 'Warehouse Location' }}
          </span>
        </div>

        <div>
          <label class="block text-sm font-medium text-neutral-700 dark:text-neutral-300 mb-2">
            Adjustment Reason Code <span class="text-rose-500">*</span>
          </label>
          <select
            v-model="adjustmentForm.reason_code"
            class="w-full rounded-md border border-neutral-200 dark:border-neutral-800 bg-white dark:bg-neutral-900 px-4 py-2 text-sm text-neutral-900 dark:text-neutral-100 outline-none focus:border-primary"
          >
            <option value="damaged">Damaged / Broken Goods</option>
            <option value="expired">Expired / Past Shelf-Life</option>
            <option value="theft">Theft / Unaccounted Shrinkage</option>
            <option value="count_variance">Physical Inventory Audit Variance</option>
            <option value="surplus">Surplus Intake Found</option>
          </select>
        </div>

        <BaseInput
          v-model="adjustmentForm.quantity"
          type="number"
          label="Adjustment Quantity Delta"
          placeholder="e.g. -5 for damage, +10 for surplus"
          required
          hint="Use negative values to deduct (shrinkage/damage), positive to add"
        />

        <BaseInput
          v-model="adjustmentForm.notes"
          label="Audit Notes & Authorization"
          placeholder="e.g. Water leak on aisle 4 authorized by manager"
        />
      </div>

      <template #footer>
        <BaseButton
          variant="outline"
          size="sm"
          @click="isAdjustmentModalOpen = false"
        >
          Cancel
        </BaseButton>
        <BaseButton
          variant="filled"
          size="sm"
          :loading="isAdjusting"
          icon="ri-check-line"
          @click="submitAdjustment"
        >
          Post Adjustment
        </BaseButton>
      </template>
    </BaseModal>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, reactive, onMounted } from 'vue'
import { useApi } from '~/composables/useApi'
import BasePageHeader from '~/components/common/BasePageHeader.vue'
import BaseButton from '~/components/common/BaseButton.vue'
import BaseCard from '~/components/common/BaseCard.vue'
import BaseInput from '~/components/common/BaseInput.vue'
import BaseToggle from '~/components/common/BaseToggle.vue'
import BaseBadge from '~/components/common/BaseBadge.vue'
import BaseSkeleton from '~/components/common/BaseSkeleton.vue'
import BaseModal from '~/components/common/BaseModal.vue'

const api = useApi()

const isLoading = ref(true)
const isAdjusting = ref(false)
const isAdjustmentModalOpen = ref(false)

const searchQuery = ref('')
const selectedWarehouse = ref('')
const onlyLowStock = ref(false)
const selectedItem = ref<any>(null)

const stockItems = ref<any[]>([])

const adjustmentForm = reactive({
  reason_code: 'damaged',
  quantity: '-5',
  notes: '',
})

async function fetchStockMatrix() {
  isLoading.value = true
  try {
    const res = await api.get<any>('/inventory/stock-matrix')
    stockItems.value = res?.data || []
  } catch (err) {
    console.error('Failed to load stock matrix:', err)
  } finally {
    isLoading.value = false
  }
}

const filteredStock = computed(() => {
  return stockItems.value.filter((item) => {
    const matchQuery =
      !searchQuery.value ||
      item.sku.toLowerCase().includes(searchQuery.value.toLowerCase()) ||
      item.product_name.toLowerCase().includes(searchQuery.value.toLowerCase()) ||
      item.warehouse_name.toLowerCase().includes(searchQuery.value.toLowerCase())

    const matchWarehouse =
      !selectedWarehouse.value || item.warehouse_name === selectedWarehouse.value

    const matchLow = !onlyLowStock.value || item.is_low_stock

    return matchQuery && matchWarehouse && matchLow
  })
})

const totalOnHand = computed(() => {
  return stockItems.value.reduce((acc, curr) => acc + (Number(curr.quantity_on_hand) || 0), 0)
})

const totalReserved = computed(() => {
  return stockItems.value.reduce((acc, curr) => acc + (Number(curr.quantity_reserved) || 0), 0)
})

const totalAvailable = computed(() => {
  return stockItems.value.reduce((acc, curr) => acc + (Number(curr.available_stock) || 0), 0)
})

const lowStockCount = computed(() => {
  return stockItems.value.filter((i) => i.is_low_stock).length
})

function openQuickAdjust(item: any) {
  selectedItem.value = item
  isAdjustmentModalOpen.value = true
}

async function submitAdjustment() {
  if (!selectedItem.value) return
  isAdjusting.value = true
  try {
    const payload = {
      warehouse_id: selectedItem.value.warehouse_id,
      variant_id: selectedItem.value.variant_id,
      quantity_adjusted: adjustmentForm.quantity,
      reason_code: adjustmentForm.reason_code,
      notes: adjustmentForm.notes,
    }
    await api.post('/inventory/adjustments', payload)
    isAdjustmentModalOpen.value = false
    await fetchStockMatrix()
  } catch (err: any) {
    alert(err?.data?.message || 'Failed to post adjustment')
  } finally {
    isAdjusting.value = false
  }
}

function exportStock() {
  alert('Exporting stock matrix to CSV/Excel...')
}

onMounted(() => {
  fetchStockMatrix()
})
</script>

