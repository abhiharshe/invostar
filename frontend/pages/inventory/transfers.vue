<template>
  <div class="space-y-6">
    <!-- Page Header -->
    <BasePageHeader
      title="Inter-Warehouse Stock Transfers"
      subtitle="Initiate, track in-transit shipments, and reconcile inventory transfers between branches"
      :breadcrumbs="[
        { label: 'Inventory', to: '/inventory' },
        { label: 'Stock Transfers' },
      ]"
    >
      <template #actions>
        <BaseButton
          variant="outline"
          size="sm"
          icon="ri-download-2-line"
          @click="exportTransfers"
        >
          Export Transfers
        </BaseButton>
        <BaseButton
          variant="filled"
          size="sm"
          icon="ri-exchange-line"
          @click="isCreateDrawerOpen = true"
        >
          New Stock Transfer
        </BaseButton>
      </template>
    </BasePageHeader>

    <!-- Transfer Status Filter Tabs -->
    <div class="flex items-center gap-2 border-b border-neutral-200 dark:border-neutral-800 pb-2">
      <button
        v-for="tab in filterTabs"
        :key="tab.id"
        type="button"
        :class="[
          'px-4 py-2 text-xs font-medium rounded-md transition-colors cursor-pointer',
          activeTab === tab.id
            ? 'bg-primary-tint text-primary font-semibold dark:bg-primary/20 dark:text-neutral-100'
            : 'text-neutral-500 hover:text-neutral-800 dark:hover:text-neutral-200',
        ]"
        @click="activeTab = tab.id"
      >
        {{ tab.label }}
      </button>
    </div>

    <!-- Transfers Table Card -->
    <BaseCard :padded="false">
      <!-- Loading Skeleton -->
      <div v-if="isLoading" class="p-6">
        <BaseSkeleton variant="table-row" :count="4" />
      </div>

      <!-- Transfers Data Grid -->
      <div v-else class="overflow-x-auto">
        <table class="w-full text-left text-xs">
          <thead class="bg-neutral-50 dark:bg-neutral-800/60 border-b border-neutral-200 dark:border-neutral-800 text-neutral-500 uppercase tracking-wider">
            <tr>
              <th class="py-4 px-6 font-medium">Transfer #</th>
              <th class="py-4 px-6 font-medium">Source Location</th>
              <th class="py-4 px-6 font-medium">Destination Location</th>
              <th class="py-4 px-6 font-medium">Items & Volume</th>
              <th class="py-4 px-6 font-medium">Status</th>
              <th class="py-4 px-6 font-medium">Initiated Date</th>
              <th class="py-4 px-6 font-medium text-right">Actions</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-neutral-200 dark:divide-neutral-800">
            <tr
              v-for="t in filteredTransfers"
              :key="t.id"
              class="hover:bg-neutral-50 dark:hover:bg-neutral-800/30 transition-colors"
            >
              <!-- Transfer Number -->
              <td class="py-4 px-6 font-mono font-semibold text-neutral-900 dark:text-neutral-100">
                {{ t.transfer_number }}
              </td>

              <!-- Source Warehouse -->
              <td class="py-4 px-6 text-neutral-700 dark:text-neutral-300">
                <div class="flex items-center gap-2">
                  <i class="ri-building-line text-neutral-400" />
                  <span>{{ t.source_warehouse_name }}</span>
                </div>
              </td>

              <!-- Destination Warehouse -->
              <td class="py-4 px-6 text-neutral-700 dark:text-neutral-300">
                <div class="flex items-center gap-2">
                  <i class="ri-store-2-line text-primary" />
                  <span>{{ t.destination_warehouse_name }}</span>
                </div>
              </td>

              <!-- Items & Volume -->
              <td class="py-4 px-6">
                <span class="font-medium text-neutral-900 dark:text-neutral-100 block">
                  {{ t.items?.length || 0 }} SKU lines
                </span>
                <span class="text-neutral-400 text-xs block">
                  {{ t.items?.[0]?.sku }} ({{ t.items?.[0]?.quantity_dispatched }} {{ t.items?.[0]?.uom_code }})
                </span>
              </td>

              <!-- Status Badge -->
              <td class="py-4 px-6">
                <BaseBadge :variant="getStatusVariant(t.status)" size="sm" dot>
                  {{ formatStatus(t.status) }}
                </BaseBadge>
              </td>

              <!-- Date -->
              <td class="py-4 px-6 text-neutral-500 dark:text-neutral-400">
                {{ formatDate(t.created_at) }}
              </td>

              <!-- Actions -->
              <td class="py-4 px-6 text-right">
                <div class="flex items-center justify-end gap-2">
                  <BaseButton
                    v-if="t.status === 'draft'"
                    variant="outline"
                    size="sm"
                    icon="ri-truck-line"
                    @click="handleDispatch(t)"
                  >
                    Dispatch
                  </BaseButton>

                  <BaseButton
                    v-else-if="t.status === 'dispatched'"
                    variant="filled"
                    size="sm"
                    icon="ri-inbox-archive-line"
                    @click="handleReceive(t)"
                  >
                    Receive Stock
                  </BaseButton>

                  <BaseButton
                    v-else
                    variant="ghost"
                    size="sm"
                    icon="ri-file-text-line"
                    @click="viewDetails(t)"
                  >
                    Details
                  </BaseButton>
                </div>
              </td>
            </tr>

            <tr v-if="filteredTransfers.length === 0">
              <td colspan="7" class="py-8 text-center text-neutral-400">
                <i class="ri-exchange-line text-3xl mb-2 block" />
                <span>No stock transfer records in this category.</span>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </BaseCard>

    <!-- Create Transfer Slide-Over / Drawer -->
    <div
      v-show="isCreateDrawerOpen"
      class="fixed inset-0 z-50 overflow-hidden"
    >
      <div class="absolute inset-0 bg-neutral-900/40 backdrop-blur-xs" @click="isCreateDrawerOpen = false" />
      <div class="fixed inset-y-0 right-0 max-w-full flex pl-10">
        <div class="w-screen max-w-md bg-white dark:bg-neutral-900 border-l border-neutral-200 dark:border-neutral-800 shadow-xl p-6 flex flex-col justify-between">
          <!-- Header -->
          <div class="flex items-center justify-between border-b border-neutral-200 dark:border-neutral-800 pb-4">
            <div>
              <h3 class="text-base font-semibold text-neutral-900 dark:text-neutral-100">
                New Stock Transfer Order
              </h3>
              <p class="text-xs text-neutral-500 dark:text-neutral-400 mt-1">
                Move inventory between warehouses with in-transit tracking
              </p>
            </div>
            <button
              type="button"
              class="p-2 text-neutral-400 hover:text-neutral-700 dark:hover:text-neutral-200"
              @click="isCreateDrawerOpen = false"
            >
              <i class="ri-close-line text-lg" />
            </button>
          </div>

          <!-- Form Body -->
          <div class="py-6 space-y-4 overflow-y-auto flex-1">
            <div>
              <label class="block text-sm font-medium text-neutral-700 dark:text-neutral-300 mb-2">
                Originating Source Warehouse
              </label>
              <select
                v-model="createForm.source_warehouse_id"
                class="w-full rounded-md border border-neutral-200 dark:border-neutral-800 bg-white dark:bg-neutral-900 px-4 py-2 text-sm text-neutral-900 dark:text-neutral-100 outline-none focus:border-primary"
              >
                <option value="00000000-0000-0000-0000-000000000001">Main Central Warehouse (WH-01)</option>
                <option value="00000000-0000-0000-0000-000000000002">Downtown Store Warehouse (WH-02)</option>
              </select>
            </div>

            <div>
              <label class="block text-sm font-medium text-neutral-700 dark:text-neutral-300 mb-2">
                Destination Target Warehouse
              </label>
              <select
                v-model="createForm.destination_warehouse_id"
                class="w-full rounded-md border border-neutral-200 dark:border-neutral-800 bg-white dark:bg-neutral-900 px-4 py-2 text-sm text-neutral-900 dark:text-neutral-100 outline-none focus:border-primary"
              >
                <option value="00000000-0000-0000-0000-000000000002">Downtown Store Warehouse (WH-02)</option>
                <option value="00000000-0000-0000-0000-000000000001">Main Central Warehouse (WH-01)</option>
              </select>
            </div>

            <div class="p-4 rounded-lg bg-neutral-50 dark:bg-neutral-800/40 border border-neutral-200 dark:border-neutral-800 space-y-2">
              <span class="text-xs font-semibold text-neutral-800 dark:text-neutral-200 block">
                Item to Dispatch
              </span>
              <BaseInput
                v-model="createForm.item_sku"
                label="SKU Code"
                placeholder="TSHIRT-BLK-M"
              />
              <BaseInput
                v-model="createForm.quantity"
                type="number"
                label="Quantity to Move"
                placeholder="20"
              />
            </div>

            <BaseInput
              v-model="createForm.notes"
              label="Transfer Notes & Dispatch Reference"
              placeholder="e.g. Regular weekly retail stock replenishment"
            />
          </div>

          <!-- Footer -->
          <div class="border-t border-neutral-200 dark:border-neutral-800 pt-4 flex items-center justify-end gap-2">
            <BaseButton
              variant="outline"
              size="sm"
              @click="isCreateDrawerOpen = false"
            >
              Cancel
            </BaseButton>
            <BaseButton
              variant="filled"
              size="sm"
              :loading="isSubmitting"
              icon="ri-save-line"
              @click="submitTransfer"
            >
              Create Draft Transfer
            </BaseButton>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, reactive, onMounted } from 'vue'
import { useApi } from '~/composables/useApi'
import BasePageHeader from '~/components/common/BasePageHeader.vue'
import BaseButton from '~/components/common/BaseButton.vue'
import BaseCard from '~/components/common/BaseCard.vue'
import BaseInput from '~/components/common/BaseInput.vue'
import BaseBadge from '~/components/common/BaseBadge.vue'
import BaseSkeleton from '~/components/common/BaseSkeleton.vue'

const api = useApi()

const isLoading = ref(true)
const isSubmitting = ref(false)
const isCreateDrawerOpen = ref(false)
const activeTab = ref('all')

const transfers = ref<any[]>([])

const filterTabs = [
  { id: 'all', label: 'All Transfers' },
  { id: 'draft', label: 'Drafts' },
  { id: 'dispatched', label: 'In-Transit' },
  { id: 'received', label: 'Received' },
  { id: 'discrepancy', label: 'Discrepancies' },
]

const createForm = reactive({
  source_warehouse_id: '00000000-0000-0000-0000-000000000001',
  destination_warehouse_id: '00000000-0000-0000-0000-000000000002',
  item_sku: 'TSHIRT-BLK-M',
  quantity: '25',
  notes: '',
})

async function fetchTransfers() {
  isLoading.value = true
  try {
    const res = await api.get<any>('/inventory/transfers')
    transfers.value = res?.data || []
  } catch (err) {
    console.error('Failed to fetch transfers:', err)
  } finally {
    isLoading.value = false
  }
}

const filteredTransfers = computed(() => {
  if (activeTab.value === 'all') return transfers.value
  return transfers.value.filter((t) => t.status === activeTab.value)
})

function getStatusVariant(status: string): 'neutral' | 'warning' | 'success' | 'danger' {
  switch (status) {
    case 'draft':
      return 'neutral'
    case 'dispatched':
      return 'warning'
    case 'received':
      return 'success'
    case 'discrepancy':
      return 'danger'
    default:
      return 'neutral'
  }
}

function formatStatus(status: string): string {
  switch (status) {
    case 'dispatched':
      return 'In-Transit'
    case 'received':
      return 'Completed'
    case 'draft':
      return 'Draft Order'
    case 'discrepancy':
      return 'Discrepancy'
    default:
      return status
  }
}

function formatDate(dt: string): string {
  if (!dt) return '—'
  return new Date(dt).toLocaleDateString(undefined, {
    month: 'short',
    day: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
  })
}

async function handleDispatch(t: any) {
  try {
    await api.post(`/inventory/transfers/${t.id}/dispatch`, {})
    await fetchTransfers()
  } catch (err: any) {
    alert(err?.data?.message || 'Failed to dispatch transfer')
  }
}

async function handleReceive(t: any) {
  try {
    await api.post(`/inventory/transfers/${t.id}/receive`, {})
    await fetchTransfers()
  } catch (err: any) {
    alert(err?.data?.message || 'Failed to receive transfer')
  }
}

function viewDetails(t: any) {
  alert(`Viewing Transfer Order ${t.transfer_number}`)
}

async function submitTransfer() {
  isSubmitting.value = true
  try {
    const payload = {
      source_warehouse_id: createForm.source_warehouse_id,
      destination_warehouse_id: createForm.destination_warehouse_id,
      notes: createForm.notes,
      items: [
        {
          variant_id: '11111111-1111-1111-1111-111111111111',
          sku: createForm.item_sku,
          variant_name: 'Black / Medium',
          quantity_dispatched: createForm.quantity,
          uom_code: 'pcs',
        },
      ],
    }
    await api.post('/inventory/transfers', payload)
    isCreateDrawerOpen.value = false
    await fetchTransfers()
  } catch (err: any) {
    alert(err?.data?.message || 'Failed to create transfer order')
  } finally {
    isSubmitting.value = false
  }
}

function exportTransfers() {
  alert('Exporting transfer orders...')
}

onMounted(() => {
  fetchTransfers()
})
</script>

