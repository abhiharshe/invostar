<template>
  <div class="space-y-6">
    <BasePageHeader
      title="Physical Stocktake"
      subtitle="Blind cycle counts per warehouse with manager-approved variance adjustments"
      :breadcrumbs="[
        { label: 'Inventory', to: '/inventory' },
        { label: 'Stocktake' },
      ]"
    >
      <template #actions>
        <BaseButton variant="outline" size="sm" icon="ri-refresh-line" :loading="isLoading" @click="fetchSessions">
          Refresh
        </BaseButton>
        <BaseButton
          v-if="can('inventory:stocktake:manage')"
          variant="primary"
          size="sm"
          icon="ri-clipboard-line"
          @click="openCreateDrawer"
        >
          New Stocktake
        </BaseButton>
      </template>
    </BasePageHeader>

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
        <i :class="[feedbackBanner.type === 'success' ? 'ri-checkbox-circle-line' : 'ri-error-warning-line', 'text-base shrink-0']" />
        <span>{{ feedbackBanner.message }}</span>
      </div>
      <button type="button" class="p-2 rounded-md hover:bg-neutral-200/50 dark:hover:bg-neutral-800/50 cursor-pointer" @click="feedbackBanner = null">
        <i class="ri-close-line text-sm" />
      </button>
    </div>

    <div class="flex flex-wrap items-center gap-2 border-b border-neutral-200 dark:border-neutral-800 pb-4">
      <button
        v-for="tab in filterTabs"
        :key="tab.id"
        type="button"
        :class="[
          'px-4 py-2 text-xs font-medium rounded-md transition-colors cursor-pointer',
          activeTab === tab.id
            ? 'bg-primary-surface text-primary font-semibold dark:bg-primary/20 dark:text-neutral-100'
            : 'text-neutral-500 hover:text-neutral-800 dark:hover:text-neutral-200',
        ]"
        @click="activeTab = tab.id"
      >
        {{ tab.label }}
      </button>
    </div>

    <BaseCard :padded="false">
      <div v-if="isLoading" class="p-6">
        <BaseSkeleton variant="table-row" :count="4" />
      </div>
      <div v-else class="overflow-x-auto">
        <table class="w-full text-left text-xs">
          <thead class="bg-neutral-50 dark:bg-neutral-800/60 border-b border-neutral-200 dark:border-neutral-800 text-neutral-500 uppercase tracking-wider">
            <tr>
              <th class="py-4 px-6 font-medium">Session #</th>
              <th class="py-4 px-6 font-medium">Warehouse</th>
              <th class="py-4 px-6 font-medium">Counted</th>
              <th class="py-4 px-6 font-medium">Status</th>
              <th class="py-4 px-6 font-medium">Started</th>
              <th class="py-4 px-6 font-medium text-right">Actions</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-neutral-200 dark:divide-neutral-800">
            <tr v-for="s in filteredSessions" :key="s.id" class="hover:bg-neutral-50 dark:hover:bg-neutral-800/30 transition-colors">
              <td class="py-4 px-6 font-mono font-semibold text-neutral-900 dark:text-neutral-100">{{ s.session_number }}</td>
              <td class="py-4 px-6 text-neutral-700 dark:text-neutral-300">
                {{ s.warehouse_name }}
                <span class="block text-neutral-500">{{ s.warehouse_code }}</span>
              </td>
              <td class="py-4 px-6 text-neutral-700 dark:text-neutral-300">{{ s.counted_count }} / {{ s.line_count }}</td>
              <td class="py-4 px-6">
                <BaseBadge :variant="statusVariant(s.status)" size="sm" :label="statusLabel(s.status)" />
              </td>
              <td class="py-4 px-6 text-neutral-500">{{ formatDate(s.created_at) }}</td>
              <td class="py-4 px-6 text-right">
                <BaseButton variant="outline" size="sm" icon="ri-eye-line" @click="openSession(s.id)">
                  {{ s.status === 'counting' ? 'Count' : s.status === 'submitted' ? 'Review' : 'View' }}
                </BaseButton>
              </td>
            </tr>
            <tr v-if="filteredSessions.length === 0">
              <td colspan="6" class="py-8 px-6 text-center text-neutral-500">No stocktake sessions found.</td>
            </tr>
          </tbody>
        </table>
      </div>
    </BaseCard>

    <!-- Create drawer -->
    <BaseDrawer
      v-model="isCreateOpen"
      title="New Stocktake"
      subtitle="Snapshots current stock for the warehouse. Counters will not see expected quantities."
      size="md"
    >
      <div class="space-y-4">
        <div v-if="drawerError" class="p-4 rounded-lg border border-rose-200 dark:border-rose-900/50 bg-rose-50 dark:bg-rose-950/30 text-xs text-rose-700 dark:text-rose-300">
          {{ drawerError }}
        </div>
        <BaseSelect v-model="createForm.warehouse_id" label="Warehouse" :options="warehouseOptions" required />
        <BaseInput v-model="createForm.notes" label="Notes" placeholder="e.g. Monthly cycle count, aisle 3" />
        <p class="text-xs text-neutral-500">
          While a stocktake is open, manual stock adjustments for this warehouse are blocked. Sales, receipts and
          transfers continue; the reviewer sees live stock next to the snapshot.
        </p>
      </div>
      <template #footer>
        <BaseButton variant="outline" size="sm" @click="isCreateOpen = false">Cancel</BaseButton>
        <BaseButton variant="primary" size="sm" icon="ri-play-line" :loading="isSubmitting" @click="createSession">Start Count</BaseButton>
      </template>
    </BaseDrawer>

    <!-- Count / review drawer -->
    <BaseDrawer
      v-model="isDetailOpen"
      :title="detail ? `${detail.session_number} · ${detail.warehouse_name}` : 'Stocktake'"
      :subtitle="detail ? statusLabel(detail.status) : ''"
      size="xl"
    >
      <div v-if="detail" class="space-y-4">
        <div v-if="drawerError" class="p-4 rounded-lg border border-rose-200 dark:border-rose-900/50 bg-rose-50 dark:bg-rose-950/30 text-xs text-rose-700 dark:text-rose-300">
          {{ drawerError }}
        </div>

        <p v-if="detail.status === 'counting'" class="text-xs text-neutral-500">
          Blind count: expected quantities are hidden. Enter what you physically count, then save and submit for review.
        </p>
        <p v-else-if="detail.status === 'submitted'" class="text-xs text-neutral-500">
          Review variances (counted minus snapshot). Approving posts a stock adjustment and balanced journal for each
          non-zero variance. Live stock that differs from the snapshot is flagged as drift.
        </p>

        <BaseInput
          v-if="detail.status === 'counting'"
          v-model="skuFilter"
          label="Filter"
          placeholder="SKU or product name"
          prefix-icon="ri-search-line"
        />

        <div class="overflow-x-auto border border-neutral-200 dark:border-neutral-800 rounded-lg">
          <table class="w-full text-left text-xs">
            <thead class="bg-neutral-50 dark:bg-neutral-800/60 border-b border-neutral-200 dark:border-neutral-800 text-neutral-500 uppercase tracking-wider">
              <tr>
                <th class="py-4 px-4 font-medium">Item</th>
                <th v-if="showExpected" class="py-4 px-4 font-medium text-right">Expected</th>
                <th class="py-4 px-4 font-medium text-right">Counted</th>
                <th v-if="showExpected" class="py-4 px-4 font-medium text-right">Variance</th>
                <th v-if="showExpected" class="py-4 px-4 font-medium text-right">Value</th>
                <th v-if="showExpected" class="py-4 px-4 font-medium text-right">Live now</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-neutral-200 dark:divide-neutral-800">
              <tr v-for="l in visibleLines" :key="l.variant_id">
                <td class="py-4 px-4">
                  <span class="block font-mono font-semibold text-neutral-900 dark:text-neutral-100">{{ l.sku }}</span>
                  <span class="text-neutral-500">{{ l.product_name }} · {{ l.base_uom }}</span>
                </td>
                <td v-if="showExpected" class="py-4 px-4 text-right text-neutral-700 dark:text-neutral-300">{{ l.expected_qty }}</td>
                <td class="py-4 px-4 text-right">
                  <input
                    v-if="detail.status === 'counting'"
                    v-model="draftCounts[l.variant_id]"
                    inputmode="decimal"
                    class="w-24 text-right rounded-md border border-neutral-200 dark:border-neutral-800 bg-white dark:bg-neutral-900 text-neutral-900 dark:text-neutral-100 px-2 py-2 text-xs"
                    placeholder="—"
                  >
                  <span v-else class="text-neutral-700 dark:text-neutral-300">{{ l.counted_qty ?? 'not counted' }}</span>
                </td>
                <td v-if="showExpected" :class="['py-4 px-4 text-right font-medium', varianceClass(l.variance_qty)]">
                  {{ l.variance_qty ?? '—' }}
                </td>
                <td v-if="showExpected" :class="['py-4 px-4 text-right', varianceClass(l.variance_value)]">{{ l.variance_value == null ? '—' : money(l.variance_value) }}</td>
                <td class="py-4 px-4 text-right" v-if="showExpected">
                  <span class="text-neutral-700 dark:text-neutral-300">{{ l.current_qty }}</span>
                  <BaseBadge v-if="hasDrift(l)" variant="warning" size="sm" label="drift" class="ml-2" />
                </td>
              </tr>
              <tr v-if="visibleLines.length === 0">
                <td :colspan="showExpected ? 6 : 2" class="py-8 px-4 text-center text-neutral-500">No items.</td>
              </tr>
            </tbody>
          </table>
        </div>

        <div v-if="detail.status === 'counting'" class="space-y-2">
          <p class="text-xs text-neutral-500">Count an item that is not listed by adding its variant ID below.</p>
          <div class="flex items-end gap-2">
            <div class="flex-1"><BaseInput v-model="extraVariantId" label="Variant ID" placeholder="variant UUID" /></div>
            <BaseButton variant="outline" size="sm" icon="ri-add-line" @click="addExtraLine">Add</BaseButton>
          </div>
        </div>

        <BaseInput v-if="detail.status === 'submitted'" v-model="reviewNotes" label="Review notes" placeholder="Optional note kept on the session" />
        <p v-if="detail.review_notes" class="text-xs text-neutral-500">Review notes: {{ detail.review_notes }}</p>
      </div>

      <template #footer>
        <BaseButton variant="outline" size="sm" @click="isDetailOpen = false">Close</BaseButton>
        <template v-if="detail && can('inventory:stocktake:manage')">
          <BaseButton
            v-if="detail.status === 'counting' || detail.status === 'submitted'"
            variant="outline"
            size="sm"
            icon="ri-close-circle-line"
            :loading="isSubmitting"
            @click="confirmCancel = true"
          >
            Cancel Stocktake
          </BaseButton>
          <BaseButton v-if="detail.status === 'counting'" variant="outline" size="sm" icon="ri-save-line" :loading="isSubmitting" @click="saveCounts">
            Save Counts
          </BaseButton>
          <BaseButton v-if="detail.status === 'counting'" variant="primary" size="sm" icon="ri-send-plane-line" :loading="isSubmitting" @click="submitSession">
            Submit for Review
          </BaseButton>
          <BaseButton v-if="detail.status === 'submitted'" variant="primary" size="sm" icon="ri-check-double-line" :loading="isSubmitting" @click="confirmApprove = true">
            Approve &amp; Post Adjustments
          </BaseButton>
        </template>
      </template>
    </BaseDrawer>

    <!-- Confirm drawers (no modal popups) -->
    <BaseDrawer v-model="confirmApprove" title="Approve stocktake" subtitle="This posts stock adjustments and journals and cannot be undone" size="sm">
      <p class="text-xs text-neutral-700 dark:text-neutral-300">
        {{ varianceCount }} item(s) with a non-zero variance will be adjusted in one transaction. If any adjustment
        would make stock negative, nothing is posted.
      </p>
      <template #footer>
        <BaseButton variant="outline" size="sm" @click="confirmApprove = false">Back</BaseButton>
        <BaseButton variant="primary" size="sm" :loading="isSubmitting" @click="approveSession">Confirm Approve</BaseButton>
      </template>
    </BaseDrawer>
    <BaseDrawer v-model="confirmCancel" title="Cancel stocktake" subtitle="No stock or journals are changed" size="sm">
      <p class="text-xs text-neutral-700 dark:text-neutral-300">
        The counts will be discarded and manual adjustments for this warehouse are unblocked.
      </p>
      <template #footer>
        <BaseButton variant="outline" size="sm" @click="confirmCancel = false">Back</BaseButton>
        <BaseButton variant="primary" size="sm" :loading="isSubmitting" @click="cancelSession">Cancel Stocktake</BaseButton>
      </template>
    </BaseDrawer>
  </div>
</template>

<script setup lang="ts">
import { useBrandingStore } from '~/stores/branding'
import { ref, reactive, computed, onMounted } from 'vue'
import { useApi } from '~/composables/useApi'
import { usePermissions } from '~/composables/usePermissions'
import BasePageHeader from '~/components/common/BasePageHeader.vue'
import BaseButton from '~/components/common/BaseButton.vue'
import BaseCard from '~/components/common/BaseCard.vue'
import BaseInput from '~/components/common/BaseInput.vue'
import BaseSelect, { type SelectOption } from '~/components/common/BaseSelect.vue'
import BaseBadge from '~/components/common/BaseBadge.vue'
import BaseSkeleton from '~/components/common/BaseSkeleton.vue'
import BaseDrawer from '~/components/common/BaseDrawer.vue'

const money = useBrandingStore().formatMoney

definePageMeta({ layout: 'default' })

const api = useApi()
const { can } = usePermissions()

const isLoading = ref(true)
const isSubmitting = ref(false)
const feedbackBanner = ref<{ type: 'success' | 'error'; message: string } | null>(null)
const drawerError = ref('')
const activeTab = ref('all')

const sessions = ref<any[]>([])
const warehouses = ref<any[]>([])
const detail = ref<any | null>(null)

const isCreateOpen = ref(false)
const isDetailOpen = ref(false)
const confirmApprove = ref(false)
const confirmCancel = ref(false)

const createForm = reactive({ warehouse_id: '' as string | number, notes: '' })
const draftCounts = reactive<Record<string, string>>({})
const skuFilter = ref('')
const extraVariantId = ref('')
const reviewNotes = ref('')

const filterTabs = [
  { id: 'all', label: 'All' },
  { id: 'counting', label: 'Counting' },
  { id: 'submitted', label: 'Awaiting Approval' },
  { id: 'approved', label: 'Approved' },
  { id: 'cancelled', label: 'Cancelled' },
]

const warehouseOptions = computed<SelectOption[]>(() =>
  warehouses.value
    .filter((w) => w.is_active !== false)
    .map((w) => ({ value: w.id, label: w.name, sublabel: w.code })),
)

const filteredSessions = computed(() =>
  activeTab.value === 'all' ? sessions.value : sessions.value.filter((s) => s.status === activeTab.value),
)

const showExpected = computed(() => !!detail.value && detail.value.status !== 'counting')

const visibleLines = computed(() => {
  const lines: any[] = detail.value?.lines || []
  const q = skuFilter.value.trim().toLowerCase()
  if (!q || detail.value?.status !== 'counting') return lines
  return lines.filter((l) => `${l.sku} ${l.product_name}`.toLowerCase().includes(q))
})

const varianceCount = computed(
  () => (detail.value?.lines || []).filter((l: any) => l.variance_qty != null && Number(l.variance_qty) !== 0).length,
)

function showBanner(type: 'success' | 'error', message: string) {
  feedbackBanner.value = { type, message }
}

function statusVariant(status: string): 'neutral' | 'warning' | 'success' | 'danger' {
  if (status === 'counting') return 'warning'
  if (status === 'submitted') return 'warning'
  if (status === 'approved') return 'success'
  return 'neutral'
}

function statusLabel(status: string): string {
  const map: Record<string, string> = {
    counting: 'Counting',
    submitted: 'Awaiting Approval',
    approved: 'Approved',
    cancelled: 'Cancelled',
  }
  return map[status] || status
}

function formatDate(dt: string): string {
  if (!dt) return '—'
  return new Date(dt).toLocaleDateString(undefined, { month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit' })
}

function varianceClass(v: string | null | undefined): string {
  if (v == null || Number(v) === 0) return 'text-neutral-500'
  return Number(v) < 0 ? 'text-rose-600 dark:text-rose-400' : 'text-emerald-600 dark:text-emerald-400'
}

function hasDrift(l: any): boolean {
  return l.current_qty != null && l.expected_qty != null && Number(l.current_qty) !== Number(l.expected_qty)
}

async function fetchSessions() {
  isLoading.value = true
  try {
    const res = await api.get<any[]>('/inventory/stocktakes')
    if (res?.success) sessions.value = res.data || []
    else showBanner('error', res?.error?.message || 'Failed to load stocktakes')
  } catch {
    showBanner('error', 'Network error while loading stocktakes')
  } finally {
    isLoading.value = false
  }
}

async function fetchWarehouses() {
  const res = await api.get<any[]>('/settings/warehouses')
  if (res?.success && Array.isArray(res.data)) warehouses.value = res.data
}

function openCreateDrawer() {
  drawerError.value = ''
  createForm.warehouse_id = warehouseOptions.value[0]?.value ?? ''
  createForm.notes = ''
  isCreateOpen.value = true
}

async function createSession() {
  drawerError.value = ''
  if (!createForm.warehouse_id) {
    drawerError.value = 'Select a warehouse.'
    return
  }
  isSubmitting.value = true
  try {
    const res = await api.post<any>('/inventory/stocktakes', {
      warehouse_id: createForm.warehouse_id,
      notes: createForm.notes.trim(),
    })
    if (!res?.success) {
      drawerError.value = res?.error?.message || 'Failed to start stocktake'
      return
    }
    isCreateOpen.value = false
    showBanner('success', `${res.data.session_number} started with ${res.data.line_count} item(s) to count.`)
    await fetchSessions()
    applyDetail(res.data)
    isDetailOpen.value = true
  } finally {
    isSubmitting.value = false
  }
}

function applyDetail(s: any) {
  detail.value = s
  for (const k of Object.keys(draftCounts)) delete draftCounts[k]
  for (const l of s.lines || []) {
    if (l.counted_qty != null) draftCounts[l.variant_id] = String(l.counted_qty)
  }
  reviewNotes.value = ''
}

async function openSession(id: string) {
  drawerError.value = ''
  skuFilter.value = ''
  const res = await api.get<any>(`/inventory/stocktakes/${id}`)
  if (!res?.success) {
    showBanner('error', res?.error?.message || 'Failed to load stocktake')
    return
  }
  applyDetail(res.data)
  isDetailOpen.value = true
}

function addExtraLine() {
  const id = extraVariantId.value.trim()
  if (!id || !detail.value) return
  if (!detail.value.lines.some((l: any) => l.variant_id === id)) {
    detail.value.lines.push({ variant_id: id, sku: id.slice(0, 8), product_name: 'Unlisted item', base_uom: '', counted_qty: null })
  }
  draftCounts[id] = draftCounts[id] ?? ''
  extraVariantId.value = ''
}

const QTY_RE = /^\d+(\.\d{1,4})?$/

function collectCounts(): { items: Array<{ variant_id: string; counted_qty: string }>; error: string } {
  const items: Array<{ variant_id: string; counted_qty: string }> = []
  for (const [variant_id, raw] of Object.entries(draftCounts)) {
    const v = String(raw ?? '').trim()
    if (v === '') continue
    if (!QTY_RE.test(v)) return { items, error: `"${v}" is not a valid quantity (up to 4 decimals, not negative).` }
    items.push({ variant_id, counted_qty: v })
  }
  return { items, error: '' }
}

async function saveCounts(): Promise<boolean> {
  if (!detail.value) return false
  drawerError.value = ''
  const { items, error } = collectCounts()
  if (error) {
    drawerError.value = error
    return false
  }
  if (items.length === 0) {
    drawerError.value = 'Enter at least one counted quantity.'
    return false
  }
  isSubmitting.value = true
  try {
    const res = await api.put<any>(`/inventory/stocktakes/${detail.value.id}/counts`, { items })
    if (!res?.success) {
      drawerError.value = res?.error?.message || 'Failed to save counts'
      return false
    }
    applyDetail(res.data)
    showBanner('success', 'Counts saved.')
    await fetchSessions()
    return true
  } finally {
    isSubmitting.value = false
  }
}

async function transition(action: 'submit' | 'approve' | 'cancel', body: any, successMsg: string) {
  if (!detail.value) return
  drawerError.value = ''
  isSubmitting.value = true
  try {
    const res = await api.post<any>(`/inventory/stocktakes/${detail.value.id}/${action}`, body)
    if (!res?.success) {
      confirmApprove.value = false
      confirmCancel.value = false
      drawerError.value = res?.error?.message || `Failed to ${action} stocktake`
      return
    }
    confirmApprove.value = false
    confirmCancel.value = false
    applyDetail(res.data)
    showBanner('success', successMsg)
    if (action !== 'submit') isDetailOpen.value = false
    await fetchSessions()
  } finally {
    isSubmitting.value = false
  }
}

async function submitSession() {
  if (!(await saveCountsIfDirty())) return
  await transition('submit', {}, 'Stocktake submitted for approval.')
}

async function saveCountsIfDirty(): Promise<boolean> {
  const { items } = collectCounts()
  return items.length === 0 ? true : await saveCounts()
}

async function approveSession() {
  await transition('approve', { review_notes: reviewNotes.value.trim() }, 'Stocktake approved. Stock adjustments and journals posted.')
}

async function cancelSession() {
  await transition('cancel', {}, 'Stocktake cancelled. No stock was changed.')
}

onMounted(async () => {
  await Promise.all([fetchSessions(), fetchWarehouses()])
})
</script>
