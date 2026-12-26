<template>
  <BaseModal
    :model-value="choices.length > 0"
    :title="choices[0]?.productName ?? 'Choose a variant'"
    :subtitle="uomCode ? `Choose the variant for this ${uomCode}` : 'Choose a variant to add to the ticket'"
    size="lg"
    @update:model-value="emit('close')"
  >
    <div class="grid grid-cols-2 sm:grid-cols-3 gap-4" data-testid="variant-picker">
      <button
        v-for="v in choices"
        :key="v.variantId"
        type="button"
        class="flex flex-col gap-2 text-left p-4 rounded-lg border border-neutral-200 dark:border-neutral-800 hover:border-primary transition-colors cursor-pointer"
        @click="emit('select', v)"
      >
        <span class="text-sm font-semibold text-neutral-900 dark:text-neutral-100">{{ v.variantName || 'Standard' }}</span>
        <span class="text-xs font-mono text-neutral-500 dark:text-neutral-400">{{ v.sku }}</span>
        <span class="text-sm font-mono text-neutral-900 dark:text-neutral-100">{{ money(priceOf(v)) }}</span>
        <span class="text-xs text-neutral-500 dark:text-neutral-400">{{ v.stock }} in stock</span>
      </button>
    </div>
  </BaseModal>
</template>

<script setup lang="ts">
import BaseModal from '~/components/common/BaseModal.vue'
import { useBrandingStore } from '~/stores/branding'
import type { POSProductItem } from '~/utils/posCatalog'

const props = defineProps<{ choices: POSProductItem[]; uomCode?: string }>()
const emit = defineEmits<{ (e: 'select', item: POSProductItem): void; (e: 'close'): void }>()

const money = useBrandingStore().formatMoney

/** The price of the unit being added: the pack price after a pack barcode. */
function priceOf(v: POSProductItem): number {
  const unit = v.packagingUnits.find((u) => u.code === props.uomCode)
  return unit ? (unit.priceOverride ?? v.basePrice * unit.conversionFactor) : v.basePrice
}
</script>
