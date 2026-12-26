<template>
  <div class="overflow-x-auto" data-testid="credit-notes-ledger">
    <p v-if="error" role="alert" class="p-4 text-xs text-status-danger">{{ error }}</p>
    <table class="w-full text-left text-xs">
      <thead class="bg-neutral-50 dark:bg-neutral-800/60 border-b border-neutral-200 dark:border-neutral-800 text-neutral-500 uppercase tracking-wider">
        <tr>
          <th class="py-4 px-6 font-medium">Credit Note #</th>
          <th class="py-4 px-6 font-medium">Invoice</th>
          <th class="py-4 px-6 font-medium">Customer</th>
          <th class="py-4 px-6 font-medium">Date</th>
          <th class="py-4 px-6 font-medium text-right">Total</th>
          <th class="py-4 px-6 font-medium">Settlement</th>
          <th class="py-4 px-6 font-medium">Status</th>
        </tr>
      </thead>
      <tbody class="divide-y divide-neutral-200 dark:divide-neutral-800">
        <template v-if="loading">
          <tr>
                <td colspan="7" class="py-4 px-6"><BaseSkeleton variant="table-row" :count="5" /></td>
              </tr>
        </template>
        <tr v-else-if="filtered.length === 0">
          <td colspan="7" class="py-8 text-center text-neutral-400">
                <i class="ri-refund-2-line text-3xl mb-2 block" />
                <span>No credit notes yet. Issue one from the Invoices page with the return arrow.</span>
              </td>
        </tr>
        <template v-for="cn in filtered" :key="cn.id">
          <tr
            class="hover:bg-neutral-50 dark:hover:bg-neutral-800/30 cursor-pointer"
            data-testid="credit-note-row"
            @click="toggle(cn)"
          >
            <td class="py-4 px-6 font-mono font-semibold text-neutral-900 dark:text-neutral-100 whitespace-nowrap">{{ cn.credit_note_number }}</td>
            <td class="py-4 px-6 font-mono text-neutral-700 dark:text-neutral-300">{{ cn.invoice_number || '-' }}</td>
            <td class="py-4 px-6 text-neutral-700 dark:text-neutral-300">{{ cn.customer_name }}</td>
            <td class="py-4 px-6 text-neutral-500">{{ cn.created_at.slice(0, 10) }}</td>
            <td class="py-4 px-6 text-right font-mono text-neutral-900 dark:text-neutral-100">{{ money(cn.total_amount, cn.currency_code) }}</td>
            <td class="py-4 px-6 text-neutral-700 dark:text-neutral-300">{{ settlementText(cn) }}</td>
            <td class="py-4 px-6">
              <BaseBadge :variant="cn.status === 'issued' ? 'warning' : 'success'" size="sm" dot>{{ cn.status }}</BaseBadge>
            </td>
          </tr>
          <tr v-if="openId === cn.id">
            <td colspan="7" class="py-4 px-6 bg-neutral-50 dark:bg-neutral-800/40">
              <p v-if="detailLoading" class="text-xs text-neutral-500">Loading lines...</p>
              <p v-else-if="detailError" role="alert" class="text-xs text-status-danger">{{ detailError }}</p>
              <div v-else class="space-y-2">
                <p v-if="cn.reason" class="text-xs text-neutral-700 dark:text-neutral-300">Reason: {{ cn.reason }}</p>
                <p v-if="!detail?.items?.length" class="text-xs text-neutral-500">Amount-only credit; no items returned.</p>
                <table v-else class="w-full text-left text-xs">
                  <thead class="text-neutral-500">
                    <tr>
                      <th class="py-2 pr-4 font-medium">Item</th>
                      <th class="py-2 pr-4 font-medium text-right">Qty</th>
                      <th class="py-2 pr-4 font-medium text-right">Unit</th>
                      <th class="py-2 pr-4 font-medium text-right">Tax</th>
                      <th class="py-2 pr-4 font-medium text-right">Total</th>
                      <th class="py-2 font-medium">Goods</th>
                    </tr>
                  </thead>
                  <tbody class="text-neutral-700 dark:text-neutral-300">
                    <tr v-for="it in detail.items" :key="it.id">
                      <td class="py-2 pr-4">
                        <span class="font-medium text-neutral-900 dark:text-neutral-100">{{ it.product_name || 'Item' }}</span>
                        <span class="font-mono text-neutral-500"> {{ it.sku }}</span>
                      </td>
                      <td class="py-2 pr-4 text-right font-mono">{{ Number(it.quantity) }}</td>
                      <td class="py-2 pr-4 text-right font-mono">{{ money(it.unit_price, cn.currency_code) }}</td>
                      <td class="py-2 pr-4 text-right font-mono">{{ money(it.tax_amount, cn.currency_code) }}</td>
                      <td class="py-2 pr-4 text-right font-mono">{{ money(it.line_total, cn.currency_code) }}</td>
                      <td class="py-2">{{ actionLabels[it.inventory_action] || it.inventory_action }}</td>
                    </tr>
                  </tbody>
                </table>
              </div>
            </td>
          </tr>
        </template>
      </tbody>
    </table>
  </div>
</template>

<script setup lang="ts">
import { useBrandingStore } from '~/stores/branding'
import { computed, onMounted, ref, watch } from 'vue'
import { useApi } from '~/composables/useApi'

interface CreditNoteLine {
  id: string
  variant_id: string
  sku?: string
  product_name?: string
  quantity: string
  unit_price: string
  tax_amount: string
  line_total: string
  inventory_action: string
}
interface CreditNote {
  currency_code?: string
  id: string
  credit_note_number: string
  invoice_number?: string
  customer_name: string
  total_amount: string
  allocated_to_invoice: string
  refunded_amount: string
  store_credit_amount: string
  settlement_mode: string
  refund_method?: string
  status: string
  reason?: string
  created_at: string
  items?: CreditNoteLine[]
}

const props = defineProps<{ search: string; refreshKey: number }>()

const api = useApi()
const actionLabels: Record<string, string> = {
  restock: 'Restocked',
  quarantine_damaged: 'Quarantined (damaged)',
  write_off: 'Written off',
}

const notes = ref<CreditNote[]>([])
const loading = ref(false)
const error = ref('')
const openId = ref('')
const detail = ref<CreditNote | null>(null)
const detailLoading = ref(false)
const detailError = ref('')

const filtered = computed(() => {
  const q = props.search.toLowerCase().trim()
  if (!q) return notes.value
  return notes.value.filter(n =>
    n.credit_note_number.toLowerCase().includes(q)
    || (n.invoice_number || '').toLowerCase().includes(q)
    || n.customer_name.toLowerCase().includes(q))
})

const money = useBrandingStore().formatMoney

function settlementText(cn: CreditNote): string {
  const parts: string[] = []
  if (Number(cn.allocated_to_invoice) > 0) parts.push(`${money(cn.allocated_to_invoice, cn.currency_code)} to invoice`)
  if (Number(cn.refunded_amount) > 0) parts.push(`${money(cn.refunded_amount, cn.currency_code)} refunded${cn.refund_method ? ` (${cn.refund_method.replace('_', ' ')})` : ''}`)
  if (Number(cn.store_credit_amount) > 0) parts.push(`${money(cn.store_credit_amount, cn.currency_code)} store credit`)
  return parts.join(', ') || '-'
}

async function load() {
  loading.value = true
  error.value = ''
  const res = await api.get<CreditNote[]>('/billing/credit-notes')
  loading.value = false
  if (!res.success || !Array.isArray(res.data)) {
    error.value = res.error?.message || 'Could not load credit notes'
    return
  }
  notes.value = res.data
}

async function toggle(cn: CreditNote) {
  if (openId.value === cn.id) {
    openId.value = ''
    return
  }
  openId.value = cn.id
  detail.value = null
  detailError.value = ''
  detailLoading.value = true
  const res = await api.get<CreditNote>(`/billing/credit-notes/${cn.id}`)
  if (openId.value !== cn.id) return
  detailLoading.value = false
  if (!res.success || !res.data) {
    detailError.value = res.error?.message || 'Could not load the credit note lines'
    return
  }
  detail.value = res.data
}

onMounted(load)
watch(() => props.refreshKey, load)
</script>
