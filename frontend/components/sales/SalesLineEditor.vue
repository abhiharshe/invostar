<template>
  <div class="p-4 rounded-lg border border-neutral-200 dark:border-neutral-800 bg-neutral-50 dark:bg-neutral-800/30 space-y-2">
    <div class="grid grid-cols-1 sm:grid-cols-3 gap-2">
      <div class="sm:col-span-2" data-testid="line-product">
        <BaseSelect
          :model-value="line.variant_id || null"
          label="Product / SKU"
          placeholder="Search products..."
          :options="options"
          required
          @update:model-value="(id: string | number) => $emit('select', String(id))"
          @search="(query: string) => $emit('search', query)"
        />
      </div>
      <label class="block">
        <span class="block text-xs font-medium text-neutral-700 dark:text-neutral-300 mb-2">Unit</span>
        <select
          :value="line.uom_id"
          :disabled="line.units.length === 0"
          :class="inputClass"
          @change="onUnit"
        >
          <option v-for="u in line.units" :key="u.code" :value="u.uom_id">{{ u.code }}</option>
        </select>
      </label>
    </div>

    <div class="grid grid-cols-2 sm:grid-cols-4 gap-2 items-end">
      <label class="block">
        <span :class="labelClass">Qty</span>
        <input v-model.number="line.quantity" type="number" step="any" min="0.0001" required :class="inputClass">
      </label>
      <label class="block">
        <span :class="labelClass">{{ withCurrency('Unit Price', currency) }}</span>
        <input v-model.number="line.unit_price" type="number" step="0.01" min="0" required :class="inputClass">
      </label>
      <label class="block">
        <span :class="labelClass">{{ withCurrency('Discount', currency) }}</span>
        <input v-model.number="line.discount_amount" type="number" step="0.01" min="0" :class="inputClass">
      </label>
      <div class="flex items-center justify-between gap-2">
        <div>
          <span :class="labelClass">Total (incl. {{ line.tax_rate_percent }}% tax)</span>
          <span class="block py-2 text-xs font-mono font-medium text-neutral-800 dark:text-neutral-200">
            {{ money(lineAmounts(line).total, currency) }}
          </span>
        </div>
        <button
          v-if="canRemove"
          type="button"
          class="p-2 text-neutral-400 hover:text-status-danger transition-colors"
          title="Remove item"
          @click="$emit('remove')"
        >
          <i class="ri-delete-bin-line text-base" />
        </button>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useBrandingStore } from '~/stores/branding'
import BaseSelect, { type SelectOption } from '~/components/common/BaseSelect.vue'
import { applyUnit, lineAmounts, type SalesLine } from '~/utils/salesLines'

const money = useBrandingStore().formatMoney
const withCurrency = useBrandingStore().withCurrency

const props = defineProps<{
  line: SalesLine
  options: SelectOption[]
  canRemove: boolean
  currency?: string
}>()

defineEmits<{
  (e: 'select', variantId: string): void
  (e: 'search', query: string): void
  (e: 'remove'): void
}>()

const labelClass = 'block text-xs font-medium text-neutral-700 dark:text-neutral-300 mb-2'
const inputClass = 'w-full px-4 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 bg-white dark:bg-neutral-800 text-xs font-mono text-neutral-900 dark:text-neutral-100 focus:outline-hidden focus:border-primary'

function onUnit(event: Event) {
  applyUnit(props.line, (event.target as HTMLSelectElement).value)
}
</script>
