<template>
  <BaseDrawer
    :model-value="modelValue"
    title="Allocate Customer Payment"
    subtitle="Split one receipt across several open invoices of the same customer"
    size="xl"
    @update:model-value="(v: boolean) => $emit('update:modelValue', v)"
  >
    <form class="space-y-6 p-4" @submit.prevent="submit">
      <p v-if="error" role="alert" class="text-xs text-status-danger">{{ error }}</p>

      <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
        <div>
          <span :class="labelClass">Customer *</span>
          <BaseLookupSelect
            v-model="customerId"
            resource="customers"
            placeholder="Select customer account..."
            data-testid="alloc-customer"
            required
            @select="onCustomer"
          />
        </div>
        <label class="block">
          <span :class="labelClass">Payment Instrument</span>
          <select v-model="method" :class="inputClass">
            <option value="bank_transfer">Wire / ACH Bank Transfer</option>
            <option value="cheque">Physical Cheque</option>
            <option value="card">Corporate Card</option>
            <option value="cash">Cash Settlement</option>
            <option value="store_credit">Store Credit</option>
          </select>
          <span v-if="selectedCustomerStoreCredit > 0" class="block mt-1 text-xs text-emerald-600 dark:text-emerald-400 font-mono">
            Available Store Credit: {{ money(selectedCustomerStoreCredit) }}
          </span>
        </label>
        <label class="block">
          <span :class="labelClass">Reference / UTR Code</span>
          <input v-model="reference" type="text" placeholder="e.g. UTR-98214A" :class="inputClass">
        </label>
        <label class="block">
          <span :class="labelClass">{{ withCurrency('Amount Received', sharedCurrency) }}</span>
          <div class="flex gap-2">
            <input v-model.number="receipt" type="number" step="0.01" min="0" :class="inputClass" data-testid="alloc-receipt">
            <BaseButton type="button" variant="secondary" size="sm" :disabled="!receipt || open.length === 0" @click="fill">
              Fill oldest first
            </BaseButton>
          </div>
        </label>
      </div>

      <div v-if="customerId && open.length === 0" class="text-xs text-neutral-500 dark:text-neutral-400">
        This customer has no open invoices.
      </div>
      <div v-else-if="open.length > 0" class="overflow-x-auto">
        <table class="w-full text-left text-xs">
          <thead class="text-neutral-600 dark:text-neutral-400 border-b border-neutral-200 dark:border-neutral-800">
            <tr>
              <th class="py-2 pr-4 font-medium">Invoice</th>
              <th class="py-2 pr-4 font-medium">Due</th>
              <th class="py-2 pr-4 font-medium text-right">Balance Due</th>
              <th class="py-2 font-medium text-right">{{ withCurrency('Pay', sharedCurrency) }}</th>
            </tr>
          </thead>
          <tbody class="text-neutral-700 dark:text-neutral-300">
            <tr v-for="i in open" :key="i.id" class="border-b border-neutral-100 dark:border-neutral-800/60">
              <td class="py-2 pr-4 font-mono">{{ i.invoice_number }}</td>
              <td class="py-2 pr-4">{{ i.due_date.slice(0, 10) }}</td>
              <td class="py-2 pr-4 text-right font-mono">{{ money(i.balance_due, i.currency_code) }}</td>
              <td class="py-2 text-right">
                <input
                  v-model.number="amounts[i.id]"
                  type="number"
                  step="0.01"
                  min="0"
                  :max="Number(i.balance_due)"
                  :class="inputClass"
                  data-testid="alloc-amount"
                >
              </td>
            </tr>
          </tbody>
        </table>

        <div class="mt-4 space-y-2 text-xs font-mono">
          <div class="flex justify-between text-neutral-600 dark:text-neutral-400">
            <span>Allocated:</span><span>{{ money(fromCents(allocatedCents), sharedCurrency) }}</span>
          </div>
          <div v-if="receipt" class="flex justify-between" :class="unallocatedCents === 0 ? 'text-neutral-600 dark:text-neutral-400' : 'text-status-warning'">
            <span>Not yet allocated:</span><span>{{ money(fromCents(unallocatedCents), sharedCurrency) }}</span>
          </div>
        </div>
      </div>
    </form>

    <template #footer>
      <div class="flex items-center justify-end gap-2 w-full">
        <BaseButton variant="secondary" size="sm" @click="$emit('update:modelValue', false)">
          Cancel
        </BaseButton>
        <BaseButton variant="primary" size="sm" :loading="saving" :disabled="allocatedCents === 0" @click="submit">
          <i class="ri-check-line mr-2" />
          Record Payment
        </BaseButton>
      </div>
    </template>
  </BaseDrawer>
</template>

<script setup lang="ts">
import { useBrandingStore } from '~/stores/branding'
import { computed, reactive, ref, watch } from 'vue'
import { useApi } from '~/composables/useApi'
import type { LookupOption } from '~/composables/useLookup'
import { useToast } from '~/composables/useToast'
import { autoAllocate, openInvoices, type OpenInvoice } from '~/utils/allocation'
import { fromCents, toCents } from '~/utils/money'

const money = useBrandingStore().formatMoney
const withCurrency = useBrandingStore().withCurrency

type ListedInvoice = OpenInvoice & { customer_id?: string; currency_code?: string }

const props = defineProps<{
  modelValue: boolean
  invoices: ListedInvoice[]
}>()
const emit = defineEmits<{
  (e: 'update:modelValue', open: boolean): void
  (e: 'saved'): void
}>()

const api = useApi()
const toast = useToast()

const labelClass = 'block text-xs font-medium text-neutral-700 dark:text-neutral-300 mb-2'
const inputClass = 'w-full px-4 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-xs font-mono text-neutral-900 dark:text-neutral-100 focus:outline-hidden focus:border-primary'

const customerId = ref('')
const method = ref('bank_transfer')
const reference = ref('')
const receipt = ref<number | undefined>(undefined)
const amounts = reactive<Record<string, number | undefined>>({})
const error = ref('')
const saving = ref(false)

const open = computed(() => openInvoices(props.invoices.filter(i => i.customer_id === customerId.value)))
// Sums across invoices carry a symbol only when the invoices agree on one.
const sharedCurrency = computed(() => {
  const codes = new Set(open.value.map(i => i.currency_code))
  return codes.size === 1 ? [...codes][0] : undefined
})
const selectedCustomerStoreCredit = ref(0)
const allocatedCents = computed(() => Object.values(amounts).reduce<number>((sum, a) => sum + toCents(a || 0), 0))
const unallocatedCents = computed(() => toCents(receipt.value || 0) - allocatedCents.value)

function clear() {
  for (const key of Object.keys(amounts)) delete amounts[key]
  error.value = ''
}

function onCustomer(option?: LookupOption) {
  clear()
  selectedCustomerStoreCredit.value = Number(option?.data?.store_credit_balance || 0)
}

function fill() {
  clear()
  const { shares } = autoAllocate(open.value, toCents(receipt.value || 0))
  for (const [id, cents] of Object.entries(shares)) amounts[id] = fromCents(cents)
}

watch(() => props.modelValue, (isOpen) => {
  if (!isOpen) return
  customerId.value = ''
  selectedCustomerStoreCredit.value = 0
  reference.value = ''
  receipt.value = undefined
  clear()
})

async function submit() {
  const allocations = open.value
    .filter(i => toCents(amounts[i.id] || 0) > 0)
    .map(i => ({ invoice_id: i.id, amount: fromCents(toCents(amounts[i.id] || 0)) }))
  if (!customerId.value || allocations.length === 0) return
  if (receipt.value && unallocatedCents.value !== 0) {
    error.value = 'Allocate the whole amount received, or clear the amount received field'
    return
  }
  saving.value = true
  error.value = ''
  const res = await api.post('/billing/payments/allocate', {
    customer_id: customerId.value,
    payment_method: method.value,
    reference_code: reference.value || undefined,
    allocations,
  })
  saving.value = false
  if (!res.success) {
    error.value = res.error?.message || 'The payment was not recorded'
    return
  }
  emit('update:modelValue', false)
  toast.success(`Payment of ${money(fromCents(allocatedCents.value), sharedCurrency.value)} recorded across ${allocations.length} invoice${allocations.length === 1 ? '' : 's'}`)
  emit('saved')
}
</script>
