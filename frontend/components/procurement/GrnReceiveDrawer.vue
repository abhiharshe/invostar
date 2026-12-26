<template>
  <BaseDrawer
    :model-value="modelValue"
    title="Goods Received Note & Landed Cost"
    :subtitle="po ? `Purchase Order ${po.po_number} • ${po.vendor_name || 'Vendor'}` : ''"
    size="xl"
    @update:model-value="(v: boolean) => $emit('update:modelValue', v)"
  >
    <div v-if="loading" class="p-6 space-y-4 animate-pulse">
      <div class="h-6 bg-neutral-200 dark:bg-neutral-800 rounded-sm w-1/3" />
      <div class="h-40 bg-neutral-200 dark:bg-neutral-800 rounded-sm w-full" />
    </div>

    <form v-else-if="po" class="space-y-6 text-xs" @submit.prevent="submit">
      <p v-if="error" role="alert" class="text-xs text-status-danger">{{ error }}</p>

      <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
        <label class="block">
          <span :class="labelClass">{{ withCurrency('Ocean / Freight Cost', po?.currency_code) }}</span>
          <input v-model.number="freightCost" type="number" step="0.01" min="0" :class="inputClass">
        </label>
        <label class="block">
          <span :class="labelClass">{{ withCurrency('Customs & Duties', po?.currency_code) }}</span>
          <input v-model.number="customsCost" type="number" step="0.01" min="0" :class="inputClass">
        </label>
      </div>

      <div class="border border-neutral-200 dark:border-neutral-800 rounded-lg overflow-x-auto">
        <table class="w-full text-left border-collapse">
          <thead class="bg-neutral-50 dark:bg-neutral-800 text-neutral-500 font-medium">
            <tr>
              <th class="py-2 px-3">Item / SKU</th>
              <th class="py-2 px-2 text-right">Remaining</th>
              <th class="py-2 px-2 w-24 text-right">Receive Qty</th>
              <th class="py-2 px-2 w-24 text-right">Rejected</th>
              <th class="py-2 px-2 w-32">Batch / Lot #</th>
              <th class="py-2 px-2 w-36">Expiry Date</th>
              <th class="py-2 px-2">Rejection Reason</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-neutral-100 dark:divide-neutral-800">
            <tr v-if="lines.length === 0">
              <td colspan="7" class="py-6 text-center text-neutral-400">No line items found on this purchase order.</td>
            </tr>
            <tr v-for="l in lines" :key="l.variant_id">
              <td class="py-2 px-3">
                <div class="font-medium text-neutral-900 dark:text-neutral-100">{{ l.product_name || l.sku }}</div>
                <div class="font-mono text-neutral-500">{{ l.sku }} &bull; {{ l.uom_code }}</div>
              </td>
              <td class="py-2 px-2 text-right font-mono text-neutral-600 dark:text-neutral-400">
                {{ l.remaining.toFixed(2) }}
              </td>
              <td class="py-2 px-2">
                <input
                  v-model.number="l.quantity_received"
                  type="number"
                  min="0"
                  step="0.01"
                  :class="inputClass + ' text-right'"
                >
              </td>
              <td class="py-2 px-2">
                <input
                  v-model.number="l.quantity_rejected"
                  type="number"
                  min="0"
                  step="0.01"
                  :class="inputClass + ' text-right'"
                >
              </td>
              <td class="py-2 px-2">
                <input v-model="l.batch_number" type="text" placeholder="LOT-..." :class="inputClass">
              </td>
              <td class="py-2 px-2">
                <input v-model="l.expiry_date" type="date" :class="inputClass">
              </td>
              <td class="py-2 px-2">
                <input
                  v-model="l.rejection_reason"
                  type="text"
                  :disabled="!l.quantity_rejected"
                  placeholder="Damaged / expired..."
                  :class="inputClass"
                >
              </td>
            </tr>
          </tbody>
        </table>
      </div>

      <div class="p-4 rounded-lg bg-primary-surface dark:bg-neutral-800/80 border border-primary/20 space-y-1 font-mono">
        <div class="flex justify-between">
          <span class="text-neutral-500">Total Accepted Units:</span>
          <span class="font-medium">{{ totalAccepted.toFixed(2) }}</span>
        </div>
        <div class="flex justify-between">
          <span class="text-neutral-500">Total Rejected Units:</span>
          <span class="font-medium text-status-danger">{{ totalRejected.toFixed(2) }}</span>
        </div>
        <div class="flex justify-between">
          <span class="text-neutral-500">Allocated Landed Freight/Duties:</span>
          <span class="font-medium">{{ money(((freightCost || 0) + (customsCost || 0)), po?.currency_code) }}</span>
        </div>
      </div>
    </form>

    <template #footer>
      <div class="flex items-center justify-between w-full">
        <BaseButton variant="outline" size="sm" @click="$emit('update:modelValue', false)">
          Cancel
        </BaseButton>
        <BaseButton
          variant="primary"
          size="sm"
          :loading="saving"
          :disabled="totalAccepted <= 0 && totalRejected <= 0"
          @click="submit"
        >
          <i class="ri-check-line mr-2" />
          Confirm Goods Intake & Post
        </BaseButton>
      </div>
    </template>
  </BaseDrawer>
</template>

<script setup lang="ts">
import { useBrandingStore } from '~/stores/branding'
import { computed, ref, watch } from 'vue'
import { useApi } from '~/composables/useApi'
import { useToast } from '~/composables/useToast'
import type { PODetail } from './PoDetailDrawer.vue'

const money = useBrandingStore().formatMoney
const withCurrency = useBrandingStore().withCurrency

interface GrnLineState {
  variant_id: string
  sku: string
  product_name: string
  uom_code: string
  remaining: number
  quantity_received: number
  quantity_rejected: number
  rejection_reason: string
  batch_number: string
  expiry_date: string
}

const props = defineProps<{
  modelValue: boolean
  po: { id: string; po_number: string; vendor_name?: string } | null
}>()

const emit = defineEmits<{
  (e: 'update:modelValue', v: boolean): void
  (e: 'saved'): void
}>()

const api = useApi()
const toast = useToast()

const labelClass = 'block text-xs font-medium text-neutral-700 dark:text-neutral-300 mb-2'
const inputClass = 'w-full px-2 py-1.5 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-xs font-mono text-neutral-900 dark:text-neutral-100 focus:outline-hidden focus:border-primary'

const loading = ref(false)
const saving = ref(false)
const error = ref('')
const freightCost = ref(0)
const customsCost = ref(0)
const lines = ref<GrnLineState[]>([])

const totalAccepted = computed(() => lines.value.reduce((s, l) => s + (Number(l.quantity_received) || 0), 0))
const totalRejected = computed(() => lines.value.reduce((s, l) => s + (Number(l.quantity_rejected) || 0), 0))

watch(() => [props.modelValue, props.po?.id], async ([open, id]) => {
  if (!open || !id) return
  error.value = ''
  freightCost.value = 0
  customsCost.value = 0
  loading.value = true
  try {
    const res = await api.get<PODetail>(`/procurement/purchase-orders/${id}`)
    const defaultBatch = `LOT-${new Date().toISOString().slice(0, 10).replace(/-/g, '')}`
    lines.value = (res.data?.items || []).map((it) => {
      const rem = Math.max(0, Number(it.quantity_ordered) - Number(it.quantity_received || 0))
      return {
        variant_id: it.variant_id,
        sku: it.sku,
        product_name: it.product_name,
        uom_code: it.uom_code || 'PCS',
        remaining: rem,
        quantity_received: rem,
        quantity_rejected: 0,
        rejection_reason: '',
        batch_number: defaultBatch,
        expiry_date: '',
      }
    })
  } finally {
    loading.value = false
  }
})

async function submit() {
  if (!props.po) return
  const payloadItems = lines.value
    .filter(l => (Number(l.quantity_received) || 0) > 0 || (Number(l.quantity_rejected) || 0) > 0)
    .map(l => ({
      variant_id: l.variant_id,
      quantity_received: Number(l.quantity_received) || 0,
      quantity_rejected: Number(l.quantity_rejected) || 0,
      rejection_reason: l.rejection_reason || undefined,
      batch_number: l.batch_number || undefined,
      expiry_date: l.expiry_date || undefined,
    }))
  if (payloadItems.length === 0) {
    error.value = 'Enter at least one received or rejected quantity'
    return
  }

  saving.value = true
  error.value = ''
  try {
    const res = await api.post(`/procurement/purchase-orders/${props.po.id}/grn`, {
      landed_cost_freight: Number(freightCost.value) || 0,
      landed_cost_customs: Number(customsCost.value) || 0,
      items: payloadItems,
    })
    if (!res.success) {
      error.value = res.error?.message || 'Failed to record GRN intake'
      return
    }
    toast.success(`GRN recorded for ${props.po.po_number}`)
    emit('saved')
    emit('update:modelValue', false)
  } finally {
    saving.value = false
  }
}
</script>
