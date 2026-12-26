<template>
  <BaseDrawer
    :model-value="modelValue"
    title="Record Vendor Bill"
    subtitle="Log a supplier invoice as an account payable. Linking a purchase order enables 3-way match variance flagging."
    size="xl"
    @update:model-value="$emit('update:modelValue', $event)"
  >
    <form class="space-y-6" @submit.prevent="submit">
      <p v-if="errorMsg" class="text-xs font-medium text-rose-600 dark:text-rose-400">
        {{ errorMsg }}
      </p>

      <div class="grid grid-cols-1 md:grid-cols-2 gap-4">
        <div>
          <label class="text-xs font-medium text-neutral-700 dark:text-neutral-300 block mb-2">Supplier / Vendor *</label>
          <select v-model="form.vendor_id" required :class="inputClass" @change="onVendorChange">
            <option value="" disabled>Select supplier</option>
            <option v-for="v in vendors" :key="v.id" :value="v.id">{{ v.name }}</option>
          </select>
        </div>
        <div>
          <label class="text-xs font-medium text-neutral-700 dark:text-neutral-300 block mb-2">Linked Purchase Order</label>
          <select v-model="form.purchase_order_id" :disabled="!form.vendor_id" :class="inputClass" @change="onPoChange">
            <option value="">None (no 3-way match)</option>
            <option v-for="po in vendorPOs" :key="po.id" :value="po.id">
              {{ po.po_number }} ({{ po.status }})
            </option>
          </select>
        </div>
        <div>
          <label class="text-xs font-medium text-neutral-700 dark:text-neutral-300 block mb-2">Supplier Bill Number</label>
          <input v-model="form.bill_number" type="text" maxlength="50" placeholder="Auto-generated if blank" :class="inputClass" />
        </div>
        <div>
          <label class="text-xs font-medium text-neutral-700 dark:text-neutral-300 block mb-2">Payment Terms (days)</label>
          <input v-model.number="form.payment_terms_days" type="number" min="0" max="365" step="1" :class="[inputClass, 'font-mono']" />
        </div>
        <div>
          <label class="text-xs font-medium text-neutral-700 dark:text-neutral-300 block mb-2">Currency</label>
          <select v-model="form.currency_code" :class="inputClass">
            <option v-for="c in currencyOptions" :key="c" :value="c">{{ c }}</option>
          </select>
        </div>
        <div>
          <label class="text-xs font-medium text-neutral-700 dark:text-neutral-300 block mb-2">Exchange Rate (to Base)</label>
          <input v-model.number="form.exchange_rate" type="number" min="0.000001" step="0.000001" :class="[inputClass, 'font-mono']" />
        </div>
      </div>

      <div v-if="form.purchase_order_id" class="space-y-4">
        <h4 class="text-xs font-semibold text-neutral-900 dark:text-neutral-100 uppercase tracking-wider">
          Billed Items (compared against the PO and received quantities)
        </h4>
        <p v-if="isLoadingPo" class="text-xs text-neutral-400">Loading purchase order lines...</p>
        <div v-else class="border border-neutral-200 dark:border-neutral-800 rounded-lg overflow-hidden">
          <table class="w-full text-left text-xs border-collapse">
            <thead class="bg-neutral-50 dark:bg-neutral-800 text-neutral-500 font-medium">
              <tr>
                <th class="py-2 px-4">Item</th>
                <th class="py-2 px-4 w-32 text-right">PO Cost</th>
                <th class="py-2 px-4 w-32 text-right">Billed Qty</th>
                <th class="py-2 px-4 w-32 text-right">Billed Price</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-neutral-100 dark:divide-neutral-800">
              <tr v-for="line in lines" :key="line.variant_id">
                <td class="py-2 px-4 text-neutral-900 dark:text-neutral-100">
                  {{ line.product_name }}
                  <span class="text-neutral-400 font-mono">{{ line.sku }}</span>
                </td>
                <td class="py-2 px-4 text-right font-mono text-neutral-500">{{ money(line.po_cost, form.currency_code) }}</td>
                <td class="py-2 px-4">
                  <input v-model.number="line.quantity" type="number" min="0" step="any" :class="[inputClass, 'font-mono text-right']" @input="syncTotal" />
                </td>
                <td class="py-2 px-4">
                  <input v-model.number="line.unit_price" type="number" min="0" step="0.01" :class="[inputClass, 'font-mono text-right']" @input="syncTotal" />
                </td>
              </tr>
              <tr v-if="lines.length === 0">
                <td colspan="4" class="py-4 px-4 text-center text-neutral-400">This purchase order has no lines.</td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>

      <div class="flex justify-end">
        <div class="w-72">
          <label class="text-xs font-medium text-neutral-700 dark:text-neutral-300 block mb-2">{{ withCurrency('Bill Total', form.currency_code) }} *</label>
          <input v-model.number="form.total_amount" type="number" min="0.01" step="0.01" required :class="[inputClass, 'font-mono text-right']" />
          <p class="text-2xs text-neutral-400 mt-2">Enter the invoice total including tax, exactly as printed on the supplier bill.</p>
        </div>
      </div>
    </form>

    <template #footer>
      <div class="flex items-center justify-between w-full">
        <BaseButton variant="outline" size="sm" @click="$emit('update:modelValue', false)">Cancel</BaseButton>
        <BaseButton variant="primary" size="sm" :loading="isSaving" :disabled="!canSubmit" @click="submit">
          <i class="ri-check-line mr-2" />
          Record Bill
        </BaseButton>
      </div>
    </template>
  </BaseDrawer>
</template>

<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { useApi } from '~/composables/useApi'
import { useBrandingStore } from '~/stores/branding'
import BaseDrawer from '~/components/common/BaseDrawer.vue'
import BaseButton from '~/components/common/BaseButton.vue'
import { fromCents, toCents } from '~/utils/money'


interface VendorOpt { id: string; name: string; payment_terms_days?: number }
interface PoOpt { id: string; po_number: string; vendor_id?: string; status: string }
interface BillLine { variant_id: string; sku: string; product_name: string; po_cost: string; quantity: number; unit_price: number }

const props = defineProps<{ modelValue: boolean; vendors: VendorOpt[]; purchaseOrders: PoOpt[] }>()
const emit = defineEmits<{
  (e: 'update:modelValue', v: boolean): void
  (e: 'saved', bill: any): void
}>()

const api = useApi()
const branding = useBrandingStore()
const money = branding.formatMoney
const withCurrency = branding.withCurrency
const currencyOptions = computed(() => [
  ...new Set([branding.data.currency_code, 'USD', 'EUR', 'GBP', 'INR', 'AED', 'CAD', 'AUD', 'SGD', 'JPY'].filter(Boolean)),
])
const isSaving = ref(false)
const isLoadingPo = ref(false)
const errorMsg = ref('')
const lines = ref<BillLine[]>([])
const inputClass =
  'w-full px-4 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-xs text-neutral-900 dark:text-neutral-100 focus:outline-hidden focus:border-primary'

const form = reactive({
  vendor_id: '', purchase_order_id: '', bill_number: '', payment_terms_days: 30,
  currency_code: '', exchange_rate: 1, total_amount: undefined as number | undefined,
})

const vendorPOs = computed(() => props.purchaseOrders.filter((p) => p.vendor_id === form.vendor_id))
const canSubmit = computed(() => !!form.vendor_id && !!form.total_amount && form.total_amount > 0)

watch(
  () => props.modelValue,
  (open) => {
    if (!open) return
    errorMsg.value = ''
    lines.value = []
    Object.assign(form, {
      vendor_id: '', purchase_order_id: '', bill_number: '', payment_terms_days: 30,
      currency_code: branding.data.currency_code, exchange_rate: 1, total_amount: undefined,
    })
  },
  { immediate: true },
)

function onVendorChange() {
  const v = props.vendors.find((x) => x.id === form.vendor_id)
  if (v?.payment_terms_days) form.payment_terms_days = v.payment_terms_days
  form.purchase_order_id = ''
  lines.value = []
}

function syncTotal() {
  const cents = lines.value.reduce((acc, l) => acc + toCents((l.quantity || 0) * (l.unit_price || 0)), 0)
  form.total_amount = cents > 0 ? fromCents(cents) : undefined
}

async function onPoChange() {
  lines.value = []
  if (!form.purchase_order_id) return
  isLoadingPo.value = true
  try {
    const res = await api.get<any>(`/procurement/purchase-orders/${form.purchase_order_id}`)
    if (res?.success && res.data) {
      // A bill against a PO is in the PO's currency.
      form.currency_code = res.data.currency_code || 'USD'
      form.exchange_rate = Number(res.data.exchange_rate || 1)
      lines.value = (res.data.items || []).map((it: any): BillLine => ({
        variant_id: it.variant_id,
        sku: it.sku,
        product_name: it.product_name,
        po_cost: String(it.unit_cost),
        quantity: Number(it.quantity_received) > 0 ? Number(it.quantity_received) : Number(it.quantity_ordered),
        unit_price: Number(it.unit_cost),
      }))
      syncTotal()
    } else {
      errorMsg.value = res?.error?.message || 'Could not load the purchase order.'
    }
  } finally {
    isLoadingPo.value = false
  }
}

async function submit() {
  if (!canSubmit.value || isSaving.value) return
  isSaving.value = true
  errorMsg.value = ''
  try {
    const payload = {
      vendor_id: form.vendor_id,
      purchase_order_id: form.purchase_order_id || undefined,
      bill_number: form.bill_number.trim(),
      payment_terms_days: Number(form.payment_terms_days) || 0,
      currency_code: form.currency_code || undefined,
      exchange_rate: Number(form.exchange_rate || 1),
      total_amount: Number(form.total_amount).toFixed(2),
      billed_items: lines.value.map((l) => ({
        variant_id: l.variant_id,
        quantity: String(l.quantity || 0),
        unit_price: Number(l.unit_price || 0).toFixed(2),
      })),
    }
    const res = await api.post<any>('/procurement/vendor-bills', payload)
    if (res?.success && res.data) {
      emit('saved', res.data)
      emit('update:modelValue', false)
    } else {
      errorMsg.value = res?.error?.message || 'Could not record the vendor bill.'
    }
  } finally {
    isSaving.value = false
  }
}
</script>
