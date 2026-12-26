<template>
  <div>
    <div class="p-4 flex items-center justify-between gap-4 border-b border-neutral-200 dark:border-neutral-800">
      <p class="text-xs text-neutral-500">
        Track physical goods dispatch, driver/vehicle details, and recipient delivery acknowledgements.
      </p>
      <BaseButton variant="primary" size="sm" @click="openCreate">
        <i class="ri-truck-line mr-2" />
        New Delivery Challan
      </BaseButton>
    </div>

    <div class="overflow-x-auto">
      <table class="w-full text-left text-xs">
        <thead class="bg-neutral-50 dark:bg-neutral-800/60 border-b border-neutral-200 dark:border-neutral-800 text-neutral-500 uppercase tracking-wider">
          <tr>
            <th class="py-4 px-6 font-medium">Challan #</th>
            <th class="py-4 px-6 font-medium">Customer</th>
            <th class="py-4 px-6 font-medium">Invoice #</th>
            <th class="py-4 px-6 font-medium">Driver / Vehicle</th>
            <th class="py-4 px-6 font-medium">Dispatch Date</th>
            <th class="py-4 px-6 font-medium">Status</th>
            <th class="py-4 px-6 font-medium text-right">Actions</th>
          </tr>
        </thead>
        <tbody class="divide-y divide-neutral-200 dark:divide-neutral-800">
          <tr v-if="loading">
            <td colspan="7" class="py-4 px-6"><BaseSkeleton variant="table-row" :count="5" /></td>
          </tr>
          <tr v-else-if="filtered.length === 0">
            <td colspan="7" class="py-8 text-center text-neutral-400">
                <i class="ri-truck-line text-3xl mb-2 block" />
                <span>No delivery challans found.</span>
              </td>
          </tr>
          <tr
            v-for="dc in filtered"
            :key="dc.id"
            class="hover:bg-neutral-50 dark:hover:bg-neutral-800/30 transition-colors"
          >
            <td class="py-4 px-6 font-mono font-semibold text-neutral-900 dark:text-neutral-100 whitespace-nowrap">{{ dc.challan_number }}</td>
            <td class="py-4 px-6 font-medium text-neutral-900 dark:text-neutral-100">{{ dc.customer_name }}</td>
            <td class="py-4 px-6 font-mono text-neutral-500">{{ dc.invoice_number || '-' }}</td>
            <td class="py-4 px-6 text-neutral-600 dark:text-neutral-400">
              <span v-if="dc.driver_name || dc.vehicle_number">
                {{ dc.driver_name || '-' }} <span v-if="dc.vehicle_number" class="font-mono">({{ dc.vehicle_number }})</span>
              </span>
              <span v-else class="text-neutral-400">-</span>
            </td>
            <td class="py-4 px-6 text-neutral-500">{{ formatDate(dc.dispatch_date) }}</td>
            <td class="py-4 px-6">
              <BaseBadge :variant="badgeVariant(dc.status)" size="sm" dot>{{ dc.status }}</BaseBadge>
              <span v-if="dc.recipient_name" class="block text-xs text-neutral-400 mt-1">
                Rcvd: {{ dc.recipient_name }}
              </span>
            </td>
            <td class="py-4 px-6 text-right">
              <div class="flex items-center justify-end gap-2">
                <button
                  v-if="dc.status === 'draft'"
                  type="button"
                  class="px-2 py-1 rounded bg-primary-surface text-primary hover:bg-primary hover:text-white dark:bg-primary/20 dark:hover:bg-primary text-xs font-medium transition-colors"
                  @click="dispatchChallan(dc)"
                >
                  Dispatch
                </button>
                <button
                  v-if="dc.status === 'dispatched'"
                  type="button"
                  class="px-2 py-1 rounded bg-emerald-50 text-emerald-700 hover:bg-emerald-100 dark:bg-emerald-950/40 dark:text-emerald-400 text-xs font-medium transition-colors"
                  @click="openDeliver(dc)"
                >
                  Mark Delivered
                </button>
                <button
                  v-if="dc.status === 'draft' || dc.status === 'dispatched'"
                  type="button"
                  class="px-2 py-1 rounded bg-rose-50 text-rose-700 hover:bg-rose-100 dark:bg-rose-950/40 dark:text-rose-400 text-xs font-medium transition-colors"
                  @click="cancelChallan(dc)"
                >
                  Cancel
                </button>
              </div>
            </td>
          </tr>
        </tbody>
      </table>
    </div>

    <!-- Create Delivery Challan Drawer -->
    <BaseDrawer
      v-model="showCreate"
      title="New Delivery Challan"
      subtitle="Link an invoice or add items for physical dispatch"
      size="lg"
    >
      <form class="space-y-4 text-xs" @submit.prevent="submitCreate">
        <p v-if="formError" role="alert" class="text-xs text-status-danger">{{ formError }}</p>

        <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
          <label class="block">
            <span :class="labelClass">Customer *</span>
            <select v-model="form.customer_id" required :class="inputClass">
              <option value="" disabled>Select customer...</option>
              <option v-for="c in customers" :key="c.id" :value="c.id">{{ c.name }}</option>
            </select>
          </label>
          <label class="block">
            <span :class="labelClass">Link Commercial Invoice (Optional)</span>
            <select v-model="form.invoice_id" :class="inputClass">
              <option value="">None (manual items)</option>
              <option v-for="inv in customerInvoices" :key="inv.id" :value="inv.id">
                {{ inv.invoice_number }} ({{ money(inv.total_amount, inv.currency_code) }})
              </option>
            </select>
          </label>
          <label class="block">
            <span :class="labelClass">Driver Name</span>
            <input v-model="form.driver_name" type="text" placeholder="e.g. Alex Driver" :class="inputClass">
          </label>
          <label class="block">
            <span :class="labelClass">Vehicle Number</span>
            <input v-model="form.vehicle_number" type="text" placeholder="e.g. TRK-404" :class="inputClass">
          </label>
          <label class="block">
            <span :class="labelClass">Dispatch Date</span>
            <input v-model="form.dispatch_date" type="date" :class="inputClass">
          </label>
          <label class="block">
            <span :class="labelClass">Notes</span>
            <input v-model="form.notes" type="text" placeholder="Gate pass / handling notes" :class="inputClass">
          </label>
        </div>

        <div v-if="!form.invoice_id" class="space-y-2">
          <div class="flex items-center justify-between">
            <span class="font-semibold text-neutral-700 dark:text-neutral-300">Challan Items</span>
            <BaseButton type="button" variant="secondary" size="sm" @click="addLine">
              <i class="ri-add-line mr-1" /> Add Item
            </BaseButton>
          </div>
          <div v-for="(it, idx) in form.items" :key="idx" class="grid grid-cols-12 gap-2 items-center">
            <select v-model="it.variant_id" class="col-span-7" :class="inputClass">
              <option value="" disabled>Select product...</option>
              <option v-for="p in productChoices" :key="p.value" :value="p.value">{{ p.label }}</option>
            </select>
            <input v-model.number="it.quantity" type="number" min="1" step="1" class="col-span-3 text-right" :class="inputClass">
            <button v-if="form.items.length > 1" type="button" class="col-span-2 text-rose-500" @click="form.items.splice(idx, 1)">
              <i class="ri-delete-bin-line" />
            </button>
          </div>
        </div>
      </form>

      <template #footer>
        <div class="flex justify-end gap-2 w-full">
          <BaseButton variant="secondary" size="sm" @click="showCreate = false">Cancel</BaseButton>
          <BaseButton variant="primary" size="sm" :loading="saving" @click="submitCreate">
            Create Challan
          </BaseButton>
        </div>
      </template>
    </BaseDrawer>

    <!-- Deliver Acknowledgement Drawer -->
    <BaseDrawer
      v-model="showDeliver"
      title="Delivery Acknowledgement"
      :subtitle="deliverTarget ? `Challan ${deliverTarget.challan_number}` : ''"
      size="md"
    >
      <form class="space-y-4 text-xs" @submit.prevent="submitDeliver">
        <p v-if="formError" role="alert" class="text-xs text-status-danger">{{ formError }}</p>
        <label class="block">
          <span :class="labelClass">Recipient Name *</span>
          <input v-model="deliverForm.recipient_name" type="text" required placeholder="Person who signed for goods" :class="inputClass">
        </label>
        <label class="block">
          <span :class="labelClass">Acknowledgement Notes</span>
          <input v-model="deliverForm.acknowledgement_notes" type="text" placeholder="Condition / remarks" :class="inputClass">
        </label>
      </form>
      <template #footer>
        <div class="flex justify-end gap-2 w-full">
          <BaseButton variant="secondary" size="sm" @click="showDeliver = false">Cancel</BaseButton>
          <BaseButton variant="primary" size="sm" :loading="saving" @click="submitDeliver">
            Confirm Delivery
          </BaseButton>
        </div>
      </template>
    </BaseDrawer>
  </div>
</template>

<script setup lang="ts">
import { useBrandingStore } from '~/stores/branding'
import { computed, onMounted, reactive, ref } from 'vue'
import { useApi } from '~/composables/useApi'
import { useToast } from '~/composables/useToast'

const money = useBrandingStore().formatMoney

interface ChallanRow {
  id: string
  challan_number: string
  customer_id: string
  customer_name: string
  invoice_number?: string
  driver_name?: string
  vehicle_number?: string
  dispatch_date: string
  recipient_name?: string
  status: string
}

const props = defineProps<{
  search: string
  customers: { id: string; name: string }[]
  invoices: { id: string; invoice_number: string; customer_id?: string; total_amount: string; status: string }[]
  productChoices: { value: string; label: string }[]
}>()

const api = useApi()
const toast = useToast()

const labelClass = 'block text-xs font-medium text-neutral-700 dark:text-neutral-300 mb-2'
const inputClass = 'w-full px-3 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-xs text-neutral-900 dark:text-neutral-100 focus:outline-hidden focus:border-primary'

const challans = ref<ChallanRow[]>([])
const loading = ref(false)
const saving = ref(false)
const showCreate = ref(false)
const showDeliver = ref(false)
const deliverTarget = ref<ChallanRow | null>(null)
const formError = ref('')

const form = reactive({
  customer_id: '',
  invoice_id: '',
  driver_name: '',
  vehicle_number: '',
  dispatch_date: new Date().toISOString().slice(0, 10),
  notes: '',
  items: [{ variant_id: '', quantity: 1 }],
})

const deliverForm = reactive({
  recipient_name: '',
  acknowledgement_notes: '',
})

const customerInvoices = computed(() =>
  props.invoices.filter(i => i.status !== 'cancelled' && (!form.customer_id || i.customer_id === form.customer_id)),
)

const filtered = computed(() => {
  const q = props.search.toLowerCase().trim()
  return challans.value.filter(
    c => !q || c.challan_number.toLowerCase().includes(q) || c.customer_name.toLowerCase().includes(q) || (c.invoice_number || '').toLowerCase().includes(q),
  )
})

async function fetchChallans() {
  loading.value = true
  try {
    const res = await api.get<ChallanRow[]>('/billing/challans')
    if (res.success && Array.isArray(res.data)) challans.value = res.data
  } finally {
    loading.value = false
  }
}

function openCreate() {
  formError.value = ''
  form.customer_id = props.customers[0]?.id || ''
  form.invoice_id = ''
  form.driver_name = ''
  form.vehicle_number = ''
  form.notes = ''
  form.items = [{ variant_id: props.productChoices[0]?.value || '', quantity: 1 }]
  showCreate.value = true
}

function addLine() {
  form.items.push({ variant_id: props.productChoices[0]?.value || '', quantity: 1 })
}

async function submitCreate() {
  formError.value = ''
  saving.value = true
  try {
    const payload: Record<string, any> = {
      customer_id: form.customer_id,
      driver_name: form.driver_name || undefined,
      vehicle_number: form.vehicle_number || undefined,
      dispatch_date: form.dispatch_date || undefined,
      notes: form.notes || undefined,
    }
    if (form.invoice_id) {
      payload.invoice_id = form.invoice_id
    } else {
      payload.items = form.items.filter(it => it.variant_id && it.quantity > 0)
    }
    const res = await api.post('/billing/challans', payload)
    if (!res.success) {
      formError.value = res.error?.message || 'Failed to create delivery challan'
      return
    }
    toast.success('Delivery challan created')
    showCreate.value = false
    await fetchChallans()
  } finally {
    saving.value = false
  }
}

async function dispatchChallan(dc: ChallanRow) {
  const res = await api.post(`/billing/challans/${dc.id}/dispatch`, {})
  if (!res.success) {
    toast.error(res.error?.message || 'Failed to dispatch challan')
    return
  }
  toast.success(`Challan ${dc.challan_number} dispatched`)
  await fetchChallans()
}

function openDeliver(dc: ChallanRow) {
  deliverTarget.value = dc
  deliverForm.recipient_name = ''
  deliverForm.acknowledgement_notes = ''
  formError.value = ''
  showDeliver.value = true
}

async function submitDeliver() {
  if (!deliverTarget.value) return
  saving.value = true
  formError.value = ''
  try {
    const res = await api.post(`/billing/challans/${deliverTarget.value.id}/deliver`, deliverForm)
    if (!res.success) {
      formError.value = res.error?.message || 'Failed to mark delivered'
      return
    }
    toast.success(`Challan ${deliverTarget.value.challan_number} delivered`)
    showDeliver.value = false
    await fetchChallans()
  } finally {
    saving.value = false
  }
}

async function cancelChallan(dc: ChallanRow) {
  const res = await api.post(`/billing/challans/${dc.id}/cancel`, {})
  if (!res.success) {
    toast.error(res.error?.message || 'Failed to cancel challan')
    return
  }
  toast.success(`Challan ${dc.challan_number} cancelled`)
  await fetchChallans()
}

function formatDate(d?: string) {
  if (!d) return '-'
  return new Date(d).toLocaleDateString([], { year: 'numeric', month: 'short', day: 'numeric' })
}

function badgeVariant(status: string) {
  if (status === 'delivered') return 'success'
  if (status === 'dispatched') return 'primary'
  if (status === 'cancelled') return 'danger'
  return 'neutral'
}

onMounted(fetchChallans)
</script>
