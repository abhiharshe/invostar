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
          :disabled="filteredTransfers.length === 0"
          @click="exportTransfers"
        >
          Export Transfers
        </BaseButton>
        <BaseButton
          v-if="can('inventory:transfer:create')"
          variant="primary"
          size="sm"
          icon="ri-exchange-line"
          @click="openCreateDrawer"
        >
          New Stock Transfer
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

    <!-- Transfer Status Filter Tabs & Branch Scope -->
    <div class="flex flex-col lg:flex-row lg:items-center justify-between gap-4 border-b border-neutral-200 dark:border-neutral-800 pb-4">
      <div class="flex flex-wrap items-center gap-2">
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

      <div class="flex flex-wrap items-center gap-4">
        <BaseToggle
          v-if="authStore.activeBranch?.id"
          v-model="scopeToActiveBranch"
          :label="`Branch Transfers (${authStore.branchName})`"
        />
        <BaseButton
          variant="outline"
          size="sm"
          icon="ri-refresh-line"
          :loading="isLoading"
          @click="fetchTransfers"
        >
          Refresh
        </BaseButton>
      </div>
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
              <th class="py-4 px-6 font-medium">Items &amp; Volume</th>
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
                <button
                  type="button"
                  class="hover:text-[#766a7a] cursor-pointer text-left"
                  @click="viewDetails(t)"
                >
                  {{ t.transfer_number }}
                </button>
              </td>

              <!-- Source Warehouse -->
              <td class="py-4 px-6 text-neutral-700 dark:text-neutral-300">
                <div class="flex items-center gap-2">
                  <i class="ri-building-line text-neutral-400" />
                  <div>
                    <span class="block font-medium text-neutral-900 dark:text-neutral-100">{{ t.source_warehouse_name }}</span>
                    <span v-if="t.source_warehouse_code" class="text-xs font-mono text-neutral-400 block">{{ t.source_warehouse_code }}</span>
                  </div>
                </div>
              </td>

              <!-- Destination Warehouse -->
              <td class="py-4 px-6 text-neutral-700 dark:text-neutral-300">
                <div class="flex items-center gap-2">
                  <i class="ri-store-2-line text-[#766a7a]" />
                  <div>
                    <span class="block font-medium text-neutral-900 dark:text-neutral-100">{{ t.destination_warehouse_name }}</span>
                    <span v-if="t.destination_warehouse_code" class="text-xs font-mono text-neutral-400 block">{{ t.destination_warehouse_code }}</span>
                  </div>
                </div>
              </td>

              <!-- Items & Volume -->
              <td class="py-4 px-6">
                <span class="font-medium text-neutral-900 dark:text-neutral-100 block">
                  {{ t.items?.length || 0 }} SKU {{ (t.items?.length || 0) === 1 ? 'line' : 'lines' }}
                </span>
                <span v-if="t.items?.[0]" class="text-neutral-400 text-xs block">
                  {{ t.items[0].sku }} ({{ t.items[0].quantity_dispatched }} {{ t.items[0].uom_code }})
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
                    v-if="t.status === 'draft' && can('inventory:transfer:approve')"
                    variant="outline"
                    size="sm"
                    icon="ri-truck-line"
                    :loading="activeActionId === t.id"
                    @click="handleDispatch(t)"
                  >
                    Dispatch
                  </BaseButton>

                  <BaseButton
                    v-else-if="t.status === 'dispatched' && can('inventory:transfer:receive')"
                    variant="primary"
                    size="sm"
                    icon="ri-inbox-archive-line"
                    @click="openReceiveDrawer(t)"
                  >
                    Receive Stock
                  </BaseButton>

                  <BaseButton
                    variant="ghost"
                    size="sm"
                    icon="ri-file-text-line"
                    @click="viewDetails(t)"
                  >
                    Details
                  </BaseButton>
                  <BaseButton
                    v-can="'chat:message:view'"
                    variant="ghost"
                    size="sm"
                    icon="ri-chat-3-line"
                    @click="openDiscussTransfer(t)"
                  >
                    Discuss
                  </BaseButton>
                </div>
              </td>
            </tr>

            <tr v-if="filteredTransfers.length === 0">
              <td colspan="7" class="py-8 text-center text-neutral-400">
                <i class="ri-exchange-line text-3xl mb-2 block" />
                <span>No stock transfer records in this category or branch scope.</span>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </BaseCard>

    <!-- Create Transfer Slide-Over Drawer -->
    <div v-if="isCreateDrawerOpen" class="fixed inset-0 z-50 overflow-hidden">
      <div class="absolute inset-0 bg-neutral-900/40 backdrop-blur-xs" @click="isCreateDrawerOpen = false" />
      <div class="fixed inset-y-0 right-0 max-w-full flex pl-8">
        <div class="w-screen max-w-xl bg-white dark:bg-neutral-900 border-l border-neutral-200 dark:border-neutral-800 shadow-xl p-6 flex flex-col justify-between">
          <!-- Header -->
          <div class="flex items-center justify-between border-b border-neutral-200 dark:border-neutral-800 pb-4">
            <div>
              <h3 class="text-base font-semibold text-neutral-900 dark:text-neutral-100">
                New Stock Transfer Order
              </h3>
              <p class="text-xs text-neutral-500 dark:text-neutral-400 mt-2">
                Move inventory between active warehouses with in-transit audit tracking
              </p>
            </div>
            <button
              type="button"
              class="p-2 text-neutral-400 hover:text-neutral-700 dark:hover:text-neutral-200 cursor-pointer"
              @click="isCreateDrawerOpen = false"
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

            <div
              v-if="activeWarehouses.length < 2"
              class="p-4 rounded-lg bg-amber-50 dark:bg-amber-950/30 border border-amber-200 dark:border-amber-900/50 text-xs text-amber-700 dark:text-amber-300 flex items-center justify-between gap-4"
            >
              <span>At least 2 active warehouses are needed to create an inter-warehouse stock transfer.</span>
              <NuxtLink
                to="/settings/warehouses"
                class="font-semibold underline shrink-0"
              >
                Manage Warehouses
              </NuxtLink>
            </div>

            <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
              <BaseSelect
                v-model="createForm.source_warehouse_id"
                label="Originating Source Warehouse"
                :options="sourceWarehouseOptions"
                placeholder="Select source..."
                required
              />

              <BaseSelect
                v-model="createForm.destination_warehouse_id"
                label="Destination Target Warehouse"
                :options="destinationWarehouseOptions"
                placeholder="Select destination..."
                required
              />
            </div>

            <!-- Transfer Items Builder -->
            <div class="space-y-4">
              <div class="flex items-center justify-between">
                <span class="text-xs font-semibold uppercase tracking-wider text-neutral-500">
                  Items to Dispatch
                </span>
                <BaseButton
                  variant="outline"
                  size="sm"
                  icon="ri-add-line"
                  @click="addTransferLine"
                >
                  Add Line
                </BaseButton>
              </div>

              <div
                v-for="(line, idx) in createForm.items"
                :key="idx"
                class="p-4 rounded-lg bg-neutral-50 dark:bg-neutral-800/40 border border-neutral-200 dark:border-neutral-800 space-y-4"
              >
                <div class="flex items-center justify-between">
                  <span class="text-xs font-medium text-neutral-500">Line {{ idx + 1 }}</span>
                  <button
                    v-if="createForm.items.length > 1"
                    type="button"
                    class="p-2 rounded text-neutral-400 hover:text-rose-600 cursor-pointer"
                    title="Remove line item"
                    @click="removeTransferLine(idx)"
                  >
                    <i class="ri-delete-bin-line text-sm" />
                  </button>
                </div>

                <BaseSelect
                  v-model="line.variant_id"
                  label="SKU / Product Variant"
                  :options="variantSelectOptions"
                  placeholder="Search SKU or product name..."
                  required
                  @update:model-value="() => syncLineUom(line)"
                />

                <div class="grid grid-cols-2 gap-4">
                  <BaseSelect
                    v-model="line.uom_code"
                    label="Unit of Measure"
                    :options="getUomOptionsForVariant(line.variant_id)"
                    :searchable="false"
                  />
                  <BaseInput
                    v-model="line.quantity_dispatched"
                    type="number"
                    label="Quantity to Move"
                    placeholder="e.g. 10"
                    required
                  />
                </div>
              </div>
            </div>

            <BaseInput
              v-model="createForm.notes"
              label="Transfer Notes &amp; Dispatch Reference"
              placeholder="e.g. Weekly store replenishment shipment"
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
              variant="primary"
              size="sm"
              :loading="isSubmitting"
              :disabled="activeWarehouses.length < 2"
              icon="ri-save-line"
              @click="submitTransfer"
            >
              Create Draft Transfer
            </BaseButton>
          </div>
        </div>
      </div>
    </div>

    <!-- Receive Stock Verification Slide-Over Drawer -->
    <div v-if="isReceiveDrawerOpen && receiveTargetTransfer" class="fixed inset-0 z-50 overflow-hidden">
      <div class="absolute inset-0 bg-neutral-900/40 backdrop-blur-xs" @click="isReceiveDrawerOpen = false" />
      <div class="fixed inset-y-0 right-0 max-w-full flex pl-8">
        <div class="w-screen max-w-lg bg-white dark:bg-neutral-900 border-l border-neutral-200 dark:border-neutral-800 shadow-xl p-6 flex flex-col justify-between">
          <div class="flex items-center justify-between border-b border-neutral-200 dark:border-neutral-800 pb-4">
            <div>
              <h3 class="text-base font-semibold text-neutral-900 dark:text-neutral-100">
                Receive Stock — {{ receiveTargetTransfer.transfer_number }}
              </h3>
              <p class="text-xs text-neutral-500 dark:text-neutral-400 mt-2">
                Confirm arrived counts at {{ receiveTargetTransfer.destination_warehouse_name }}
              </p>
            </div>
            <button
              type="button"
              class="p-2 text-neutral-400 hover:text-neutral-700 dark:hover:text-neutral-200 cursor-pointer"
              @click="isReceiveDrawerOpen = false"
            >
              <i class="ri-close-line text-lg" />
            </button>
          </div>

          <div class="py-6 space-y-4 overflow-y-auto flex-1">
            <div
              v-if="drawerError"
              class="p-4 rounded-md bg-rose-50 dark:bg-rose-950/30 border border-rose-200 dark:border-rose-900/50 text-xs text-rose-700 dark:text-rose-300"
            >
              {{ drawerError }}
            </div>

            <div
              v-if="hasReceiveDiscrepancy"
              class="p-4 rounded-lg bg-amber-50 dark:bg-amber-950/30 border border-amber-200 dark:border-amber-900/50 text-xs text-amber-700 dark:text-amber-300 flex items-center gap-2"
            >
              <i class="ri-error-warning-line text-base shrink-0" />
              <span>Received count differs from dispatched quantity. Order will be flagged as Discrepancy.</span>
            </div>

            <div
              v-for="item in receiveForm.items"
              :key="item.variant_id"
              class="p-4 rounded-lg border border-neutral-200 dark:border-neutral-800 space-y-2"
            >
              <div class="flex items-center justify-between text-xs">
                <div>
                  <span class="font-semibold text-neutral-900 dark:text-neutral-100 block">
                    {{ item.product_name || item.variant_name }}
                  </span>
                  <span class="font-mono text-neutral-400 block">
                    {{ item.sku }} &bull; Dispatched: {{ item.quantity_dispatched }} {{ item.uom_code }}
                  </span>
                </div>
                <BaseBadge
                  v-if="Number(item.quantity_received) !== Number(item.quantity_dispatched)"
                  variant="warning"
                  size="sm"
                >
                  Variance
                </BaseBadge>
              </div>

              <BaseInput
                v-model="item.quantity_received"
                type="number"
                :label="`Quantity Received (${item.uom_code})`"
                required
              />
            </div>

            <BaseInput
              v-model="receiveForm.notes"
              label="Receipt Inspection Notes"
              placeholder="e.g. All cartons sealed, or 1 unit damaged in transit"
            />
          </div>

          <div class="border-t border-neutral-200 dark:border-neutral-800 pt-4 flex items-center justify-end gap-2">
            <BaseButton variant="outline" size="sm" @click="isReceiveDrawerOpen = false">
              Cancel
            </BaseButton>
            <BaseButton
              variant="primary"
              size="sm"
              :loading="isSubmitting"
              icon="ri-inbox-archive-line"
              @click="submitReceive"
            >
              Confirm Receipt
            </BaseButton>
          </div>
        </div>
      </div>
    </div>

    <!-- Transfer Details Slide-Over Drawer -->
    <div v-if="isDetailDrawerOpen && detailTransfer" class="fixed inset-0 z-50 overflow-hidden">
      <div class="absolute inset-0 bg-neutral-900/40 backdrop-blur-xs" @click="isDetailDrawerOpen = false" />
      <div class="fixed inset-y-0 right-0 max-w-full flex pl-8">
        <div class="w-screen max-w-lg bg-white dark:bg-neutral-900 border-l border-neutral-200 dark:border-neutral-800 shadow-xl p-6 flex flex-col justify-between">
          <div class="flex items-center justify-between border-b border-neutral-200 dark:border-neutral-800 pb-4">
            <div>
              <div class="flex items-center gap-2">
                <h3 class="text-base font-semibold font-mono text-neutral-900 dark:text-neutral-100">
                  {{ detailTransfer.transfer_number }}
                </h3>
                <BaseBadge :variant="getStatusVariant(detailTransfer.status)" size="sm" dot>
                  {{ formatStatus(detailTransfer.status) }}
                </BaseBadge>
              </div>
              <p class="text-xs text-neutral-500 dark:text-neutral-400 mt-2">
                Initiated {{ formatDate(detailTransfer.created_at) }}
              </p>
            </div>
            <button
              type="button"
              class="p-2 text-neutral-400 hover:text-neutral-700 dark:hover:text-neutral-200 cursor-pointer"
              @click="isDetailDrawerOpen = false"
            >
              <i class="ri-close-line text-lg" />
            </button>
          </div>

          <div class="py-6 space-y-6 overflow-y-auto flex-1">
            <div class="p-4 rounded-lg bg-neutral-50 dark:bg-neutral-800/40 border border-neutral-200 dark:border-neutral-800 grid grid-cols-2 gap-4 text-xs">
              <div>
                <span class="text-neutral-400 block">Source Warehouse</span>
                <span class="font-semibold text-neutral-900 dark:text-neutral-100 block mt-0">
                  {{ detailTransfer.source_warehouse_name }}
                </span>
                <span v-if="detailTransfer.source_warehouse_code" class="font-mono text-neutral-400 block">
                  {{ detailTransfer.source_warehouse_code }}
                </span>
              </div>
              <div>
                <span class="text-neutral-400 block">Destination Warehouse</span>
                <span class="font-semibold text-neutral-900 dark:text-neutral-100 block mt-0">
                  {{ detailTransfer.destination_warehouse_name }}
                </span>
                <span v-if="detailTransfer.destination_warehouse_code" class="font-mono text-neutral-400 block">
                  {{ detailTransfer.destination_warehouse_code }}
                </span>
              </div>
              <div v-if="detailTransfer.dispatched_at">
                <span class="text-neutral-400 block">Dispatched At</span>
                <span class="text-neutral-800 dark:text-neutral-200">{{ formatDate(detailTransfer.dispatched_at) }}</span>
              </div>
              <div v-if="detailTransfer.received_at">
                <span class="text-neutral-400 block">Received At</span>
                <span class="text-neutral-800 dark:text-neutral-200">{{ formatDate(detailTransfer.received_at) }}</span>
              </div>
            </div>

            <div v-if="detailTransfer.notes" class="text-xs text-neutral-600 dark:text-neutral-400">
              <span class="font-semibold text-neutral-900 dark:text-neutral-100 block mb-2">Notes</span>
              <p>{{ detailTransfer.notes }}</p>
            </div>

            <div class="space-y-2">
              <h4 class="text-xs font-semibold uppercase tracking-wider text-neutral-500">
                Transfer Line Items
              </h4>
              <div class="border border-neutral-200 dark:border-neutral-800 rounded-lg overflow-hidden">
                <table class="w-full text-left text-xs">
                  <thead class="bg-neutral-50 dark:bg-neutral-800/60 border-b border-neutral-200 dark:border-neutral-800 text-neutral-500">
                    <tr>
                      <th class="py-2 px-4 font-medium">SKU / Item</th>
                      <th class="py-2 px-4 font-medium text-right">Dispatched</th>
                      <th class="py-2 px-4 font-medium text-right">Received</th>
                    </tr>
                  </thead>
                  <tbody class="divide-y divide-neutral-200 dark:divide-neutral-800">
                    <tr v-for="item in detailTransfer.items" :key="item.variant_id">
                      <td class="py-2 px-4">
                        <span class="font-medium text-neutral-900 dark:text-neutral-100 block">
                          {{ item.product_name || item.variant_name }}
                        </span>
                        <span class="font-mono text-neutral-400">{{ item.sku }}</span>
                      </td>
                      <td class="py-2 px-4 text-right font-medium text-neutral-900 dark:text-neutral-100">
                        {{ item.quantity_dispatched }} {{ item.uom_code }}
                      </td>
                      <td class="py-2 px-4 text-right font-medium text-emerald-600 dark:text-emerald-400">
                        {{ item.quantity_received }} {{ item.uom_code }}
                      </td>
                    </tr>
                  </tbody>
                </table>
              </div>
            </div>
          </div>

          <div class="border-t border-neutral-200 dark:border-neutral-800 pt-4 flex items-center justify-end gap-2">
            <BaseButton
              variant="outline"
              size="sm"
              icon="ri-history-line"
              @click="router.push(`/inventory/ledger?warehouse_id=${detailTransfer.source_warehouse_id}`)"
            >
              View Stock Ledger
            </BaseButton>
            <BaseButton variant="primary" size="sm" @click="isDetailDrawerOpen = false">
              Close
            </BaseButton>
          </div>
        </div>
      </div>
    </div>

    <DiscussTransactionDrawer
      v-model="discussOpen"
      reference-type="stock_transfer"
      :reference-id="discussId"
      :title="discussTitle"
    />
  </div>
</template>

<script setup lang="ts">
import { ref, reactive, computed, watch, onMounted } from 'vue'
import { useRoute, useRouter } from '#imports'
import { useApi } from '~/composables/useApi'
import { useAuthStore } from '~/stores/auth'
import { usePermissions } from '~/composables/usePermissions'
import BasePageHeader from '~/components/common/BasePageHeader.vue'
import BaseButton from '~/components/common/BaseButton.vue'
import BaseCard from '~/components/common/BaseCard.vue'
import BaseInput from '~/components/common/BaseInput.vue'
import BaseSelect, { type SelectOption } from '~/components/common/BaseSelect.vue'
import BaseBadge from '~/components/common/BaseBadge.vue'
import BaseSkeleton from '~/components/common/BaseSkeleton.vue'
import BaseToggle from '~/components/common/BaseToggle.vue'
import DiscussTransactionDrawer from '~/components/support/DiscussTransactionDrawer.vue'

definePageMeta({
  layout: 'default',
})

const route = useRoute()
const router = useRouter()
const api = useApi()
const authStore = useAuthStore()
const { can } = usePermissions()

const isLoading = ref(true)
const isSubmitting = ref(false)
const activeActionId = ref('')
const scopeToActiveBranch = ref(true)
const activeTab = ref('all')
const discussOpen = ref(false)
const discussId = ref('')
const discussTitle = ref('')

function openDiscussTransfer(t: any) {
  discussId.value = t.id
  discussTitle.value = t.transfer_number || 'Stock Transfer'
  discussOpen.value = true
}

const feedbackBanner = ref<{ type: 'success' | 'error'; message: string } | null>(null)
const drawerError = ref('')

const isCreateDrawerOpen = ref(false)
const isReceiveDrawerOpen = ref(false)
const isDetailDrawerOpen = ref(false)

const transfers = ref<any[]>([])
const warehouses = ref<any[]>([])
const catalogProducts = ref<any[]>([])
const stockMatrix = ref<any[]>([])

const receiveTargetTransfer = ref<any | null>(null)
const detailTransfer = ref<any | null>(null)

interface DraftTransferLine {
  variant_id: string | number
  uom_code: string | number
  quantity_dispatched: string
}

const filterTabs = [
  { id: 'all', label: 'All Transfers' },
  { id: 'draft', label: 'Drafts' },
  { id: 'dispatched', label: 'In-Transit' },
  { id: 'received', label: 'Received' },
  { id: 'discrepancy', label: 'Discrepancies' },
]

const createForm = reactive({
  source_warehouse_id: '' as string | number,
  destination_warehouse_id: '' as string | number,
  notes: '',
  items: [] as DraftTransferLine[],
})

const receiveForm = reactive({
  notes: '',
  items: [] as Array<{
    variant_id: string
    sku: string
    product_name: string
    variant_name: string
    uom_code: string
    quantity_dispatched: string
    quantity_received: string
  }>,
})

const activeWarehouses = computed(() => warehouses.value.filter((w) => w.is_active !== false))

const sourceWarehouseOptions = computed<SelectOption[]>(() => {
  const activeBranchId = authStore.activeBranch?.id
  const sorted = [...activeWarehouses.value].sort((a, b) => {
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

const destinationWarehouseOptions = computed<SelectOption[]>(() => {
  return activeWarehouses.value
    .filter((w) => w.id !== createForm.source_warehouse_id)
    .map((w) => ({
      value: w.id,
      label: w.name,
      sublabel: `${w.code} • ${w.branch_name || 'Unassigned'}`,
    }))
})

const stockByWarehouseVariant = computed(() => {
  const map = new Map<string, any>()
  for (const s of stockMatrix.value) {
    map.set(`${s.warehouse_id}:${s.variant_id}`, s)
  }
  return map
})

const variantSelectOptions = computed<SelectOption[]>(() => {
  const options: SelectOption[] = []
  const seen = new Set<string>()
  const srcId = String(createForm.source_warehouse_id || '')

  for (const prod of catalogProducts.value) {
    for (const v of prod.variants || []) {
      seen.add(v.id)
      const stockRow = srcId ? stockByWarehouseVariant.value.get(`${srcId}:${v.id}`) : null
      const availText = stockRow ? ` • Source avail: ${stockRow.available_stock} ${prod.base_uom}` : ''
      options.push({
        value: v.id,
        label: `${v.sku} — ${prod.name}`,
        sublabel: `${v.variant_name || 'Standard'} (${prod.base_uom})${availText}`,
      })
    }
  }

  for (const st of stockMatrix.value) {
    if (!seen.has(st.variant_id)) {
      seen.add(st.variant_id)
      options.push({
        value: st.variant_id,
        label: `${st.sku} — ${st.product_name}`,
        sublabel: `${st.variant_name || 'Standard'} (${st.base_uom})`,
      })
    }
  }

  return options
})

const variantCatalogMap = computed(() => {
  const map = new Map<string, any>()
  for (const prod of catalogProducts.value) {
    for (const v of prod.variants || []) {
      map.set(v.id, { product: prod, variant: v })
    }
  }
  return map
})

const hasReceiveDiscrepancy = computed(() => {
  return receiveForm.items.some(
    (item) => Number(item.quantity_received) !== Number(item.quantity_dispatched)
  )
})

function showBanner(type: 'success' | 'error', message: string) {
  feedbackBanner.value = { type, message }
}

function getUomOptionsForVariant(variantId: string | number): SelectOption[] {
  const entry = variantId ? variantCatalogMap.value.get(String(variantId)) : null
  if (!entry) {
    const stockFallback = stockMatrix.value.find((s) => s.variant_id === variantId)
    const code = stockFallback?.base_uom || 'PCS'
    return [{ value: code, label: `${code} (Base)` }]
  }
  const prod = entry.product
  const opts: SelectOption[] = [
    { value: prod.base_uom, label: `${prod.base_uom} (Base Unit)` },
  ]
  for (const conv of prod.uom_conversions || []) {
    opts.push({
      value: conv.uom_code,
      label: `${conv.uom_code} (×${conv.conversion_factor} ${prod.base_uom})`,
    })
  }
  return opts
}

function syncLineUom(line: DraftTransferLine) {
  const opts = getUomOptionsForVariant(line.variant_id)
  line.uom_code = opts[0]?.value || 'PCS'
}

function addTransferLine() {
  const defaultVariant = variantSelectOptions.value[0]?.value || ''
  const line: DraftTransferLine = {
    variant_id: defaultVariant,
    uom_code: 'PCS',
    quantity_dispatched: '1',
  }
  syncLineUom(line)
  createForm.items.push(line)
}

function removeTransferLine(index: number) {
  if (createForm.items.length <= 1) return
  createForm.items.splice(index, 1)
}

async function fetchLookups() {
  const [whRes, prodRes, stockRes] = await Promise.all([
    api.get<any[]>('/settings/warehouses'),
    api.get<any[]>('/catalog/products?status=active'),
    api.get<any[]>('/inventory/stock-matrix'),
  ])
  if (whRes?.success && Array.isArray(whRes.data)) warehouses.value = whRes.data
  if (prodRes?.success && Array.isArray(prodRes.data)) catalogProducts.value = prodRes.data
  if (stockRes?.success && Array.isArray(stockRes.data)) stockMatrix.value = stockRes.data
}

async function fetchTransfers() {
  isLoading.value = true
  try {
    const params = new URLSearchParams()
    if (scopeToActiveBranch.value && authStore.activeBranch?.id) {
      params.set('branch_id', authStore.activeBranch.id)
    }
    const qs = params.toString() ? `?${params.toString()}` : ''
    const res = await api.get<any[]>(`/inventory/transfers${qs}`)
    if (res?.success) {
      transfers.value = res.data || []
    } else if (res?.error) {
      showBanner('error', res.error.message || 'Failed to load stock transfers')
    }
  } catch (err) {
    console.error('Failed to fetch transfers:', err)
    showBanner('error', 'Network error while fetching stock transfers')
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

function openCreateDrawer() {
  drawerError.value = ''
  const active = activeWarehouses.value
  const activeBranchId = authStore.activeBranch?.id
  const branchWh = activeBranchId ? active.find((w) => w.branch_id === activeBranchId) : undefined
  const srcId = branchWh?.id || active[0]?.id || ''
  const dstId = active.find((w) => w.id !== srcId)?.id || ''

  createForm.source_warehouse_id = srcId
  createForm.destination_warehouse_id = dstId
  createForm.notes = ''
  createForm.items = []
  addTransferLine()
  isCreateDrawerOpen.value = true
}

async function handleDispatch(t: any) {
  activeActionId.value = t.id
  try {
    const res = await api.post<any>(`/inventory/transfers/${t.id}/dispatch`, {})
    if (!res?.success) {
      showBanner('error', res?.error?.message || 'Failed to dispatch transfer order')
      return
    }
    showBanner('success', `${t.transfer_number} dispatched cleanly. Source stock decremented.`)
    await Promise.all([fetchTransfers(), fetchLookups()])
  } catch (err: any) {
    showBanner('error', err?.message || 'Failed to dispatch transfer')
  } finally {
    activeActionId.value = ''
  }
}

function openReceiveDrawer(t: any) {
  drawerError.value = ''
  receiveTargetTransfer.value = t
  receiveForm.notes = ''
  receiveForm.items = (t.items || []).map((it: any) => ({
    variant_id: it.variant_id,
    sku: it.sku,
    product_name: it.product_name || '',
    variant_name: it.variant_name || '',
    uom_code: it.uom_code || 'PCS',
    quantity_dispatched: String(it.quantity_dispatched ?? 0),
    quantity_received: String(it.quantity_dispatched ?? 0),
  }))
  isReceiveDrawerOpen.value = true
}

async function submitReceive() {
  if (!receiveTargetTransfer.value) return
  drawerError.value = ''

  for (const it of receiveForm.items) {
    const val = Number(it.quantity_received)
    if (Number.isNaN(val) || val < 0) {
      drawerError.value = `Received quantity for ${it.sku} must be zero or positive.`
      return
    }
  }

  isSubmitting.value = true
  try {
    const payload = {
      notes: receiveForm.notes.trim(),
      items: receiveForm.items.map((it) => ({
        variant_id: it.variant_id,
        quantity_received: String(it.quantity_received),
      })),
    }
    const res = await api.post<any>(`/inventory/transfers/${receiveTargetTransfer.value.id}/receive`, payload)
    if (!res?.success) {
      drawerError.value = res?.error?.message || 'Failed to receive transfer'
      return
    }
    const updatedStatus = res.data?.status
    const trfNo = receiveTargetTransfer.value.transfer_number
    isReceiveDrawerOpen.value = false
    showBanner(
      'success',
      updatedStatus === 'discrepancy'
        ? `${trfNo} received with quantity variance (flagged as Discrepancy).`
        : `${trfNo} received cleanly. Destination stock incremented.`
    )
    await Promise.all([fetchTransfers(), fetchLookups()])
  } catch (err: any) {
    drawerError.value = err?.message || 'Failed to receive transfer'
  } finally {
    isSubmitting.value = false
  }
}

function viewDetails(t: any) {
  detailTransfer.value = t
  isDetailDrawerOpen.value = true
}

async function submitTransfer() {
  drawerError.value = ''
  if (!createForm.source_warehouse_id || !createForm.destination_warehouse_id) {
    drawerError.value = 'Both source and destination warehouses are required.'
    return
  }
  if (createForm.source_warehouse_id === createForm.destination_warehouse_id) {
    drawerError.value = 'Source and destination warehouses must be different.'
    return
  }
  if (createForm.items.length === 0) {
    drawerError.value = 'Add at least one SKU line item to transfer.'
    return
  }

  const formattedItems = []
  for (const line of createForm.items) {
    if (!line.variant_id) {
      drawerError.value = 'Select a product variant for every transfer line.'
      return
    }
    const qty = Number(line.quantity_dispatched)
    if (!qty || qty <= 0) {
      drawerError.value = 'Every line item quantity must be greater than zero.'
      return
    }
    const catalogEntry = variantCatalogMap.value.get(String(line.variant_id))
    formattedItems.push({
      variant_id: String(line.variant_id),
      sku: catalogEntry?.variant?.sku || '',
      variant_name: catalogEntry?.variant?.variant_name || '',
      quantity_dispatched: String(line.quantity_dispatched),
      uom_code: String(line.uom_code || 'PCS'),
    })
  }

  isSubmitting.value = true
  try {
    const payload = {
      source_warehouse_id: String(createForm.source_warehouse_id),
      destination_warehouse_id: String(createForm.destination_warehouse_id),
      notes: createForm.notes.trim(),
      items: formattedItems,
    }
    const res = await api.post<any>('/inventory/transfers', payload)
    if (!res?.success) {
      drawerError.value = res?.error?.message || 'Failed to create transfer order'
      return
    }
    isCreateDrawerOpen.value = false
    showBanner('success', `Draft transfer ${res.data?.transfer_number || ''} created.`)
    await fetchTransfers()
  } catch (err: any) {
    drawerError.value = err?.message || 'Failed to create transfer order'
  } finally {
    isSubmitting.value = false
  }
}

function escapeCsvCell(val: unknown): string {
  const str = String(val ?? '')
  if (str.includes(',') || str.includes('"') || str.includes('\n')) {
    return `"${str.replaceAll('"', '""')}"`
  }
  return str
}

function exportTransfers() {
  if (filteredTransfers.value.length === 0) return
  const headers = [
    'Transfer Number',
    'Source Warehouse',
    'Destination Warehouse',
    'Status',
    'SKU Lines',
    'Created At',
    'Dispatched At',
    'Received At',
    'Notes',
  ]
  const rows = filteredTransfers.value.map((t) => [
    t.transfer_number,
    t.source_warehouse_name,
    t.destination_warehouse_name,
    formatStatus(t.status),
    (t.items || []).map((i: any) => `${i.sku}:${i.quantity_dispatched} ${i.uom_code}`).join('; '),
    t.created_at || '',
    t.dispatched_at || '',
    t.received_at || '',
    t.notes || '',
  ])
  const csv = [headers, ...rows].map((r) => r.map(escapeCsvCell).join(',')).join('\n')
  const blob = new Blob([csv], { type: 'text/csv;charset=utf-8;' })
  const url = URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = url
  link.download = `invostar-stock-transfers-${new Date().toISOString().slice(0, 10)}.csv`
  document.body.appendChild(link)
  link.click()
  document.body.removeChild(link)
  URL.revokeObjectURL(url)
}

watch(
  () => createForm.source_warehouse_id,
  (newSource) => {
    if (newSource && createForm.destination_warehouse_id === newSource) {
      createForm.destination_warehouse_id =
        activeWarehouses.value.find((w) => w.id !== newSource)?.id || ''
    }
  }
)

watch(
  () => [scopeToActiveBranch.value, authStore.activeBranch?.id],
  () => {
    fetchTransfers()
  }
)

onMounted(async () => {
  await Promise.all([fetchLookups(), fetchTransfers()])
  if (route.query.action === 'new' && can('inventory:transfer:create')) {
    openCreateDrawer()
    router.replace({ query: {} })
  }
})
</script>
