<template>
  <BaseDrawer
    :model-value="modelValue"
    size="xl"
    title="Receipts & Returns"
    :subtitle="order ? order.order_number : 'Find a sale to view or refund it'"
    @update:model-value="emit('update:modelValue', $event)"
  >
    <p v-if="error" role="alert" class="px-4 py-2 rounded-md border border-status-danger/40 bg-status-danger/10 text-xs font-medium text-neutral-800 dark:text-neutral-200">
      {{ error }}
    </p>

    <!-- History -->
    <template v-if="!order">
      <form class="flex gap-2" @submit.prevent="loadOrders">
        <BaseInput v-model="search" placeholder="Receipt number or customer" prefix-icon="ri-search-line" />
        <BaseButton type="submit" variant="secondary">Search</BaseButton>
      </form>
      <BaseSkeleton v-if="isLoading" class="h-8 w-full" />
      <p v-else-if="orders.length === 0" class="text-xs text-neutral-500 dark:text-neutral-400">No sales found.</p>
      <button
        v-for="o in orders"
        v-else
        :key="o.id"
        type="button"
        class="w-full flex items-center justify-between gap-4 p-4 rounded-md border border-neutral-200 dark:border-neutral-800 text-left text-xs hover:border-primary transition-colors"
        @click="openOrder(o.id)"
      >
        <span class="flex flex-col gap-2">
          <span class="font-medium text-neutral-900 dark:text-neutral-100">{{ o.order_number }}</span>
          <span class="text-neutral-500 dark:text-neutral-400">{{ o.customer_name }} · {{ new Date(o.created_at).toLocaleString() }}</span>
        </span>
        <span class="flex flex-col items-end gap-2 font-mono">
          <span class="text-neutral-900 dark:text-neutral-100">{{ money(o.total_amount) }}</span>
          <span v-if="Number(o.returned_amount) > 0" class="text-status-danger">-{{ money(o.returned_amount) }}</span>
        </span>
      </button>
    </template>

    <!-- One sale -->
    <template v-else>
      <div class="flex items-center justify-between gap-2">
        <BaseButton variant="ghost" size="sm" icon="ri-arrow-left-line" @click="order = null">All receipts</BaseButton>
        <BaseButton variant="secondary" size="sm" icon="ri-chat-3-line" @click="discussOpen = true">Discuss Order</BaseButton>
      </div>

      <div
        v-for="line in order.items"
        :key="line.id"
        class="flex flex-col gap-2 p-4 rounded-md border border-neutral-200 dark:border-neutral-800 text-xs"
      >
        <div class="flex justify-between gap-4">
          <span class="font-medium text-neutral-900 dark:text-neutral-100">{{ line.product_name }}</span>
          <span class="font-mono text-neutral-900 dark:text-neutral-100">{{ money(line.charged_total) }}</span>
        </div>
        <span class="text-neutral-500 dark:text-neutral-400">
          Sold {{ Number(line.quantity) }} {{ line.uom_code }}<template v-if="Number(line.returned_quantity) > 0"> · returned {{ Number(line.returned_quantity) }}</template>
        </span>
        <div v-if="canReturn && remaining(line) > 0" class="flex items-end gap-2">
          <BaseInput v-model="quantities[line.id]" type="number" label="Return quantity" :placeholder="`Up to ${remaining(line)}`" />
          <BaseSelect v-model="actions[line.id]" label="Goods" :options="actionOptions" :searchable="false" />
        </div>
      </div>

      <template v-if="anyReturnable">
        <BaseSelect v-model="refundMethod" label="Refund by" :options="refundOptions" :searchable="false" />
        <BaseInput v-model="reason" label="Reason" placeholder="Why is it coming back?" required />
        <p v-if="!register.hasOpenSession" class="text-xs text-status-danger">Open a shift to refund.</p>
      </template>
    </template>

    <template v-if="anyReturnable" #footer>
      <span class="mr-auto text-xs font-medium text-neutral-700 dark:text-neutral-300">
        Refund <span class="font-mono">{{ money(refundEstimate) }}</span>
      </span>
      <BaseButton :disabled="!canSubmit" :loading="isSubmitting" icon="ri-refund-2-line" @click="submitReturn">Refund</BaseButton>
    </template>

    <DiscussTransactionDrawer
      v-if="order"
      v-model="discussOpen"
      reference-type="pos_order"
      :reference-id="order.id"
      :title="order.order_number"
    />
  </BaseDrawer>
</template>

<script setup lang="ts">
import { useBrandingStore } from '~/stores/branding'
import { computed, ref, watch } from 'vue'
import BaseButton from '~/components/common/BaseButton.vue'
import BaseDrawer from '~/components/common/BaseDrawer.vue'
import BaseInput from '~/components/common/BaseInput.vue'
import BaseSelect, { type SelectOption } from '~/components/common/BaseSelect.vue'
import BaseSkeleton from '~/components/common/BaseSkeleton.vue'
import DiscussTransactionDrawer from '~/components/support/DiscussTransactionDrawer.vue'
import { useApi } from '~/composables/useApi'
import { usePermissions } from '~/composables/usePermissions'
import { useToast } from '~/composables/useToast'
import { useRegisterStore } from '~/stores/register'
import { fromCents, proportionCents, toCents } from '~/utils/money'
import { newUuid } from '~/utils/posApi'

const money = useBrandingStore().formatMoney

interface OrderSummary {
  id: string
  order_number: string
  customer_name: string
  total_amount: string
  returned_amount: string
  created_at: string
}

interface OrderLine {
  id: string
  product_name: string
  uom_code: string
  quantity: string
  returned_quantity: string
  charged_total: string
}

interface OrderDetail {
  id: string
  order_number: string
  items: OrderLine[]
}

const props = defineProps<{ modelValue: boolean }>()
const emit = defineEmits<{
  (e: 'update:modelValue', value: boolean): void
  (e: 'returned'): void
}>()

const api = useApi()
const toast = useToast()
const register = useRegisterStore()
const { can } = usePermissions()
const canReturn = computed(() => can('pos:return:process'))

const actionOptions: SelectOption[] = [
  { value: 'restock', label: 'Back to stock' },
  { value: 'quarantine_damaged', label: 'Damaged' },
  { value: 'write_off', label: 'Write off' },
]
const refundOptions: SelectOption[] = [
  { value: 'cash', label: 'Cash from drawer' },
  { value: 'card', label: 'Card' },
  { value: 'qr', label: 'QR / UPI' },
]

const search = ref('')
const discussOpen = ref(false)
const orders = ref<OrderSummary[]>([])
const order = ref<OrderDetail | null>(null)
const isLoading = ref(false)
const isSubmitting = ref(false)
const error = ref('')
const quantities = ref<Record<string, string>>({})
const actions = ref<Record<string, string>>({})
const refundMethod = ref('cash')
const reason = ref('')

const remaining = (line: OrderLine) => Number(line.quantity) - Number(line.returned_quantity)

const anyReturnable = computed(() => canReturn.value && !!order.value?.items.some(l => remaining(l) > 0))

const selected = computed(() =>
  (order.value?.items ?? []).flatMap((line) => {
    const quantity = Number(quantities.value[line.id] || 0)
    return quantity > 0 ? [{ line, quantity }] : []
  }),
)

const refundEstimate = computed(() => fromCents(selected.value.reduce(
  (sum, { line, quantity }) => sum + proportionCents(toCents(Number(line.charged_total)), Number(line.returned_quantity), quantity, Number(line.quantity)),
  0,
)))

const canSubmit = computed(() =>
  register.hasOpenSession
  && reason.value.trim() !== ''
  && selected.value.length > 0
  && selected.value.every(s => s.quantity <= remaining(s.line)),
)

// An unchanged form keeps its request id, so resending after a lost reply cannot refund twice.
let requestId = ''
watch([quantities, actions, refundMethod, reason, order], () => { requestId = '' }, { deep: true })

async function loadOrders(): Promise<void> {
  isLoading.value = true
  error.value = ''
  const res = await api.get<OrderSummary[]>(`/pos/orders?per_page=20&search=${encodeURIComponent(search.value.trim())}`)
  if (res.success) {
    orders.value = res.data ?? []
  } else {
    orders.value = []
    error.value = res.error?.message ?? 'Could not load the receipts.'
  }
  isLoading.value = false
}

async function openOrder(id: string): Promise<void> {
  error.value = ''
  const res = await api.get<OrderDetail>(`/pos/orders/${id}`)
  if (!res.success || !res.data) {
    error.value = res.error?.message ?? 'Could not load the receipt.'
    return
  }
  quantities.value = {}
  actions.value = Object.fromEntries(res.data.items.map(l => [l.id, 'restock']))
  reason.value = ''
  refundMethod.value = 'cash'
  order.value = res.data
}

async function submitReturn(): Promise<void> {
  if (!order.value || !canSubmit.value || isSubmitting.value) return
  isSubmitting.value = true
  error.value = ''
  requestId ||= newUuid()
  const orderId = order.value.id
  const res = await api.post<{ return_number: string; refund_amount: string }>(`/pos/orders/${orderId}/return`, {
    request_id: requestId,
    session_id: register.session.id,
    refund_method: refundMethod.value,
    reason: reason.value.trim(),
    items: selected.value.map(s => ({ order_item_id: s.line.id, quantity: s.quantity, inventory_action: actions.value[s.line.id] })),
  })
  isSubmitting.value = false
  if (!res.success || !res.data) {
    error.value = res.error?.message ?? 'The return was not recorded.'
    return
  }
  toast.success(`Refunded ${money(res.data.refund_amount)} (${res.data.return_number}).`)
  emit('returned')
  await register.loadActiveSession()
  await openOrder(orderId)
}

watch(() => props.modelValue, (open) => {
  if (open) {
    order.value = null
    loadOrders()
  }
})
</script>
