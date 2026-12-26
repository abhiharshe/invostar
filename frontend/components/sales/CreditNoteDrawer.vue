<template>
  <BaseDrawer
    :model-value="modelValue"
    title="Issue Credit Note"
    :subtitle="invoice ? `Against ${invoice.invoice_number} for ${invoice.customer_name}` : ''"
    size="xl"
    @update:model-value="(v: boolean) => $emit('update:modelValue', v)"
  >
    <form class="space-y-6 p-4" @submit.prevent="submit">
      <p v-if="error" role="alert" class="text-xs text-status-danger" data-testid="cn-error">{{ error }}</p>

      <label class="block">
        <span :class="labelClass">Credit Reason</span>
        <input v-model="reason" type="text" placeholder="e.g. Damaged on delivery, or price adjustment" :class="inputClass">
      </label>

      <div class="flex items-center gap-2">
        <button
          v-for="m in kinds"
          :key="m.id"
          type="button"
          :class="[
            'px-4 py-2 rounded-md text-xs font-medium transition-colors',
            kind === m.id
              ? 'bg-primary text-white'
              : 'bg-neutral-100 dark:bg-neutral-800 text-neutral-600 dark:text-neutral-400 hover:bg-neutral-200 dark:hover:bg-neutral-700',
          ]"
          @click="kind = m.id"
        >
          {{ m.label }}
        </button>
      </div>

      <!-- Item returns -->
      <div v-if="kind === 'items'" class="overflow-x-auto">
        <p v-if="loading" class="text-xs text-neutral-500">Loading invoice lines...</p>
        <table v-else class="w-full text-left text-xs">
          <thead class="text-neutral-600 dark:text-neutral-400 border-b border-neutral-200 dark:border-neutral-800">
            <tr>
              <th class="py-2 pr-4 font-medium">Item</th>
              <th class="py-2 pr-4 font-medium text-right">Sold</th>
              <th class="py-2 pr-4 font-medium text-right">Returnable</th>
              <th class="py-2 pr-4 font-medium text-right">Return Qty</th>
              <th class="py-2 pr-4 font-medium">Goods</th>
              <th class="py-2 font-medium text-right">{{ withCurrency('Credit', invoice?.currency_code) }}</th>
            </tr>
          </thead>
          <tbody class="text-neutral-700 dark:text-neutral-300">
            <tr v-for="l in lines" :key="l.id" class="border-b border-neutral-100 dark:border-neutral-800/60">
              <td class="py-2 pr-4">
                <div class="font-medium text-neutral-900 dark:text-neutral-100">{{ l.product_name }}</div>
                <div class="font-mono text-neutral-500">{{ l.sku }}</div>
              </td>
              <td class="py-2 pr-4 text-right font-mono">{{ Number(l.quantity) }}</td>
              <td class="py-2 pr-4 text-right font-mono">{{ remainingQuantity(l) }}</td>
              <td class="py-2 pr-4 text-right">
                <input
                  v-model.number="qty[l.id]"
                  type="number"
                  step="any"
                  min="0"
                  :max="remainingQuantity(l)"
                  :disabled="remainingQuantity(l) === 0"
                  :class="inputClass"
                  data-testid="cn-qty"
                >
              </td>
              <td class="py-2 pr-4">
                <select v-model="action[l.id]" :disabled="!qty[l.id]" :class="inputClass" data-testid="cn-action">
                  <option value="restock">Restock (resellable)</option>
                  <option value="quarantine_damaged">Quarantine (damaged)</option>
                  <option value="write_off">Write off</option>
                </select>
              </td>
              <td class="py-2 text-right font-mono">{{ money(fromCents(lineAmounts(l).totalCents), invoice?.currency_code) }}</td>
            </tr>
          </tbody>
        </table>
        <p class="mt-2 text-xs text-neutral-500">
          Only restocked goods go back on the shelf. Quarantined and written-off goods leave stock and cost unchanged.
        </p>
      </div>

      <!-- Amount-only adjustment -->
      <label v-else class="block">
        <span :class="labelClass">{{ withCurrency('Credit Amount', invoice?.currency_code) }}</span>
        <input v-model.number="amount" type="number" step="0.01" min="0" :class="inputClass" data-testid="cn-amount">
      </label>

      <!-- Settlement -->
      <div class="space-y-4 border-t border-neutral-200 dark:border-neutral-800 pt-4">
        <span :class="labelClass">Settlement</span>
        <div class="space-y-2">
          <label v-for="s in settlements" :key="s.id" class="flex items-start gap-2 text-xs text-neutral-700 dark:text-neutral-300">
            <input v-model="mode" type="radio" :value="s.id" class="mt-2 text-primary focus:ring-primary" :data-testid="`cn-mode-${s.id}`">
            <span>
              <span class="font-medium text-neutral-900 dark:text-neutral-100">{{ s.label }}</span>
              <span class="block text-neutral-500">{{ s.hint }}</span>
            </span>
          </label>
        </div>
        <label v-if="mode === 'refund'" class="block">
          <span :class="labelClass">Refund Paid By</span>
          <select v-model="refundMethod" :class="inputClass" data-testid="cn-refund-method">
            <option value="bank_transfer">Bank transfer</option>
            <option value="cash">Cash</option>
          </select>
        </label>

        <div class="space-y-2 text-xs font-mono">
          <div class="flex justify-between text-neutral-900 dark:text-neutral-100">
            <span>Credit total:</span><span data-testid="cn-total">{{ money(fromCents(totalCents), invoice?.currency_code) }}</span>
          </div>
          <div class="flex justify-between text-neutral-600 dark:text-neutral-400">
            <span>Reduces invoice balance:</span><span>{{ money(fromCents(split.allocatedCents), invoice?.currency_code) }}</span>
          </div>
          <div v-if="split.refundCents > 0" class="flex justify-between text-neutral-600 dark:text-neutral-400">
            <span>Refunded to customer:</span><span>{{ money(fromCents(split.refundCents), invoice?.currency_code) }}</span>
          </div>
          <div v-if="split.storeCreditCents > 0" class="flex justify-between text-neutral-600 dark:text-neutral-400">
            <span>Held as store credit:</span><span>{{ money(fromCents(split.storeCreditCents), invoice?.currency_code) }}</span>
          </div>
        </div>
      </div>
    </form>

    <template #footer>
      <div class="flex items-center justify-end gap-2 w-full">
        <BaseButton variant="secondary" size="sm" @click="$emit('update:modelValue', false)">
          Cancel
        </BaseButton>
        <BaseButton variant="primary" size="sm" :loading="saving" :disabled="totalCents <= 0" @click="submit">
          <i class="ri-check-line mr-2" />
          Issue Credit Note
        </BaseButton>
      </div>
    </template>
  </BaseDrawer>
</template>

<script setup lang="ts">
import { useBrandingStore } from '~/stores/branding'
import { computed, reactive, ref, watch } from 'vue'
import { useApi } from '~/composables/useApi'
import { useToast } from '~/composables/useToast'
import {
  creditLineAmounts, remainingQuantity, splitSettlement,
  type CreditableLine, type InventoryAction, type SettlementMode,
} from '~/utils/creditNote'
import { fromCents, toCents } from '~/utils/money'

const money = useBrandingStore().formatMoney
const withCurrency = useBrandingStore().withCurrency

interface InvoiceLine extends CreditableLine {
  id: string
  variant_id: string
  sku: string
  product_name: string
}

const props = defineProps<{
  modelValue: boolean
  invoice: { id: string; invoice_number: string; customer_name: string; balance_due: string; currency_code?: string } | null
}>()
const emit = defineEmits<{
  (e: 'update:modelValue', open: boolean): void
  (e: 'saved'): void
}>()

const api = useApi()
const toast = useToast()

const labelClass = 'block text-xs font-medium text-neutral-700 dark:text-neutral-300 mb-2'
const inputClass = 'w-full px-4 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-xs font-mono text-neutral-900 dark:text-neutral-100 focus:outline-hidden focus:border-primary disabled:opacity-40'

const kinds = [
  { id: 'items', label: 'Return Items' },
  { id: 'amount', label: 'Price Adjustment' },
] as const
const settlements: { id: SettlementMode; label: string; hint: string }[] = [
  { id: 'allocate', label: 'Reduce the invoice balance', hint: 'Anything above the balance is kept as store credit.' },
  { id: 'store_credit', label: 'Hold as store credit', hint: 'The invoice stays as it is; the customer keeps the credit.' },
  { id: 'refund', label: 'Refund by bank or cash', hint: 'The balance is reduced first; only money already paid is refunded.' },
]

const reason = ref('')
const kind = ref<'items' | 'amount'>('items')
const amount = ref<number | undefined>(undefined)
const mode = ref<SettlementMode>('allocate')
const refundMethod = ref('bank_transfer')
const lines = ref<InvoiceLine[]>([])
const qty = reactive<Record<string, number | undefined>>({})
const action = reactive<Record<string, InventoryAction>>({})
const loading = ref(false)
const saving = ref(false)
const error = ref('')

function lineAmounts(l: InvoiceLine) {
  const q = Math.min(Number(qty[l.id] || 0), remainingQuantity(l))
  return creditLineAmounts(l, q)
}

const totalCents = computed(() => kind.value === 'items'
  ? lines.value.reduce((sum, l) => sum + lineAmounts(l).totalCents, 0)
  : toCents(amount.value || 0))
const split = computed(() => splitSettlement(mode.value, totalCents.value, toCents(Number(props.invoice?.balance_due || 0))))

watch(() => [props.modelValue, props.invoice?.id] as const, async ([isOpen, id]) => {
  if (!isOpen || !id) return
  reason.value = ''
  amount.value = undefined
  kind.value = 'items'
  mode.value = 'allocate'
  error.value = ''
  lines.value = []
  for (const k of Object.keys(qty)) delete qty[k]
  loading.value = true
  const res = await api.get<{ items?: InvoiceLine[] }>(`/billing/invoices/${id}`)
  loading.value = false
  if (props.invoice?.id !== id) return
  if (!res.success || !res.data) {
    error.value = res.error?.message || 'Could not load the invoice lines'
    return
  }
  lines.value = res.data.items ?? []
  for (const l of lines.value) action[l.id] = 'restock'
}, { immediate: true })

async function submit() {
  if (!props.invoice || totalCents.value <= 0) return
  error.value = ''
  const body: Record<string, unknown> = {
    reason: reason.value || (kind.value === 'items' ? 'Customer return' : 'Price adjustment'),
    settlement_mode: mode.value,
    refund_method: mode.value === 'refund' ? refundMethod.value : undefined,
    items: [],
  }
  if (kind.value === 'items') {
    body.items = lines.value
      .filter(l => Number(qty[l.id] || 0) > 0)
      .map((l) => {
        const q = Number(qty[l.id])
        const a = creditLineAmounts(l, q)
        return {
          invoice_item_id: l.id,
          variant_id: l.variant_id,
          quantity: q,
          unit_price: a.unitPrice,
          tax_amount: fromCents(a.taxCents),
          inventory_action: action[l.id] || 'restock',
        }
      })
  } else {
    body.amount = fromCents(totalCents.value)
  }
  saving.value = true
  const res = await api.post(`/billing/invoices/${props.invoice.id}/credit-notes`, body)
  saving.value = false
  if (!res.success) {
    error.value = res.error?.message || 'The credit note was not issued'
    return
  }
  emit('update:modelValue', false)
  toast.success(`Credit note issued for ${props.invoice.invoice_number}`)
  emit('saved')
}
</script>
