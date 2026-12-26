<template>
  <BaseDrawer
    :model-value="modelValue"
    title="Issue Debit Note"
    :subtitle="bill ? `Against bill ${bill.bill_number} - ${bill.vendor_name}` : ''"
    size="md"
    @update:model-value="$emit('update:modelValue', $event)"
  >
    <form v-if="bill" class="space-y-4" @submit.prevent="submit">
      <p v-if="errorMsg" class="text-xs font-medium text-rose-600 dark:text-rose-400">
        {{ errorMsg }}
      </p>

      <div class="p-4 rounded-lg bg-neutral-50 dark:bg-neutral-800/50 border border-neutral-200 dark:border-neutral-700 text-xs space-y-2">
        <div class="flex justify-between">
          <span class="text-neutral-500">Bill Total</span>
          <span class="font-mono text-neutral-900 dark:text-neutral-100">{{ money(bill.total_amount, bill.currency_code) }}</span>
        </div>
        <div class="flex justify-between">
          <span class="text-neutral-500">Balance Due</span>
          <span class="font-mono text-neutral-900 dark:text-neutral-100">{{ money(bill.balance_due, bill.currency_code) }}</span>
        </div>
      </div>

      <div>
        <label class="text-xs font-medium text-neutral-700 dark:text-neutral-300 block mb-2">{{ withCurrency('Debit Amount', bill?.currency_code) }} *</label>
        <input v-model.number="amount" type="number" min="0.01" step="0.01" required :class="[inputClass, 'font-mono']" />
      </div>

      <div>
        <label class="text-xs font-medium text-neutral-700 dark:text-neutral-300 block mb-2">Reason *</label>
        <textarea v-model="reason" rows="3" required placeholder="Returned damaged goods, price dispute..." :class="inputClass" />
      </div>

      <label class="flex items-center gap-2 text-xs text-neutral-700 dark:text-neutral-300">
        <input v-model="allocate" type="checkbox" />
        Apply to this bill now (reduces the balance due)
      </label>
    </form>

    <template #footer>
      <div class="flex items-center justify-between w-full">
        <BaseButton variant="outline" size="sm" @click="$emit('update:modelValue', false)">Cancel</BaseButton>
        <BaseButton variant="primary" size="sm" :loading="isSaving" :disabled="!amount || amount <= 0 || !reason.trim()" @click="submit">
          <i class="ri-check-line mr-2" />
          Issue Debit Note
        </BaseButton>
      </div>
    </template>
  </BaseDrawer>
</template>

<script setup lang="ts">
import { useBrandingStore } from '~/stores/branding'
import { ref, watch } from 'vue'
import { useApi } from '~/composables/useApi'
import BaseDrawer from '~/components/common/BaseDrawer.vue'
import BaseButton from '~/components/common/BaseButton.vue'

const money = useBrandingStore().formatMoney
const withCurrency = useBrandingStore().withCurrency

interface BillRef { id: string; bill_number: string; vendor_name: string; total_amount: string; balance_due: string; currency_code?: string }

const props = defineProps<{ modelValue: boolean; bill: BillRef | null }>()
const emit = defineEmits<{
  (e: 'update:modelValue', v: boolean): void
  (e: 'saved', dn: any): void
}>()

const api = useApi()
const isSaving = ref(false)
const errorMsg = ref('')
const amount = ref<number | undefined>(undefined)
const reason = ref('')
const allocate = ref(true)
const inputClass =
  'w-full px-4 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-xs text-neutral-900 dark:text-neutral-100 focus:outline-hidden focus:border-primary'

watch(
  () => props.modelValue,
  (open) => {
    if (!open) return
    errorMsg.value = ''
    amount.value = undefined
    reason.value = ''
    allocate.value = true
  },
  { immediate: true },
)

async function submit() {
  if (!props.bill || !amount.value || amount.value <= 0 || !reason.value.trim() || isSaving.value) return
  isSaving.value = true
  errorMsg.value = ''
  try {
    const res = await api.post<any>(`/procurement/vendor-bills/${props.bill.id}/debit-notes`, {
      total_amount: Number(amount.value).toFixed(2),
      reason: reason.value.trim(),
      allocate_to_bill: allocate.value,
    })
    if (res?.success && res.data) {
      emit('saved', res.data)
      emit('update:modelValue', false)
    } else {
      errorMsg.value = res?.error?.message || 'Could not issue the debit note.'
    }
  } finally {
    isSaving.value = false
  }
}
</script>
