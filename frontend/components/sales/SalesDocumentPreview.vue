<template>
  <div
    v-if="document"
    class="fixed inset-0 z-50 flex items-center justify-center bg-neutral-900/60 backdrop-blur-xs p-4"
    @click.self="emit('close')"
  >
    <div class="w-full max-w-2xl rounded-xl bg-white dark:bg-neutral-900 border border-neutral-200 dark:border-neutral-800 shadow-2xl overflow-hidden flex flex-col">
      <div class="px-4 py-2 bg-neutral-800 text-white flex items-center justify-between text-xs font-medium">
        <span>{{ document.title }} Preview</span>
        <button type="button" title="Close" @click="emit('close')">
          <i class="ri-close-line text-base" />
        </button>
      </div>
      <div data-print-area :data-testid="testid" class="p-8 overflow-y-auto max-h-[75vh] space-y-6 text-neutral-800 dark:text-neutral-200 bg-white dark:bg-neutral-950">
        <div class="p-6 rounded-lg bg-primary text-white flex items-start justify-between">
          <DocumentBrand />
          <div class="text-right">
            <span class="text-xs uppercase tracking-widest text-white/70 block">{{ document.title }}</span>
            <span class="text-xl font-mono font-semibold">{{ document.number }}</span>
            <div v-for="line in document.meta" :key="line" class="text-xs text-white/80 mt-2">{{ line }}</div>
          </div>
        </div>
        <div class="p-4 rounded-lg border border-neutral-200 dark:border-neutral-800 text-xs">
          <span class="font-semibold text-neutral-500 uppercase tracking-wider block mb-2">Prepared For:</span>
          <div class="text-sm font-semibold text-neutral-900 dark:text-neutral-100">{{ document.customer }}</div>
          <div v-if="document.branch" class="text-neutral-500 mt-2">Branch: {{ document.branch }}</div>
        </div>
        <div v-if="document.items.length" class="border border-neutral-200 dark:border-neutral-800 rounded-lg overflow-hidden">
          <table class="w-full text-left text-xs">
            <thead class="bg-neutral-100 dark:bg-neutral-800 border-b border-neutral-200 dark:border-neutral-700 text-neutral-600 dark:text-neutral-300">
              <tr>
                <th class="py-2 px-4 font-semibold">Description</th>
                <th class="py-2 px-4 font-semibold">SKU</th>
                <th class="py-2 px-4 font-semibold text-center">Qty / UOM</th>
                <th class="py-2 px-4 font-semibold text-right">Unit Price</th>
                <th class="py-2 px-4 font-semibold text-right">Line Total</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-neutral-200 dark:divide-neutral-800">
              <tr v-for="it in document.items" :key="it.id">
                <td class="py-2 px-4 font-medium text-neutral-900 dark:text-neutral-100">
                  {{ it.product_name }}
                  <span v-if="it.variant_name && it.variant_name !== 'Standard'" class="block font-normal text-neutral-500">{{ it.variant_name }}</span>
                </td>
                <td class="py-2 px-4 font-mono text-neutral-500">{{ it.sku }}</td>
                <td class="py-2 px-4 text-center font-mono">{{ it.quantity }} ({{ it.uom_code }})</td>
                <td class="py-2 px-4 text-right font-mono">{{ money(it.unit_price, document.currency) }}</td>
                <td class="py-2 px-4 text-right font-mono font-medium">{{ money(it.line_total, document.currency) }}</td>
              </tr>
            </tbody>
          </table>
        </div>
        <div class="ml-auto max-w-xs space-y-2 text-xs">
          <div
            v-for="row in document.totals"
            :key="row.label"
            class="flex justify-between"
            :class="row.strong ? 'text-base font-semibold text-primary pt-2 border-t border-neutral-200 dark:border-neutral-800' : 'text-neutral-500'"
          >
            <span>{{ row.label }}:</span>
            <span class="font-mono">{{ money(row.amount, document.currency) }}</span>
          </div>
        </div>
        <div v-if="document.notes" class="text-xs text-neutral-500 border-t border-neutral-200 dark:border-neutral-800 pt-4">
          <span class="font-semibold uppercase tracking-wider block mb-2">Terms &amp; Notes</span>
          {{ document.notes }}
        </div>
        <p v-if="document.footnote" class="text-xs text-neutral-500">{{ document.footnote }}</p>
      </div>
      <div class="px-4 py-2 bg-neutral-50 dark:bg-neutral-800/80 border-t border-neutral-200 dark:border-neutral-800 flex justify-end gap-2">
        <BaseButton variant="secondary" size="sm" @click="emit('close')">Close</BaseButton>
        <BaseButton variant="primary" size="sm" :data-testid="printTestid" @click="print">
          <i class="ri-printer-line mr-2" />
          Print
        </BaseButton>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import BaseButton from '~/components/common/BaseButton.vue'
import DocumentBrand from '~/components/common/DocumentBrand.vue'
import { useBrandingStore } from '~/stores/branding'

export interface PreviewLine {
  id: string
  product_name?: string
  variant_name?: string
  sku: string
  quantity: number
  uom_code: string
  unit_price: number
  line_total: number
}

export interface SalesDocument {
  title: string
  number: string
  meta: string[]
  customer: string
  branch?: string
  currency?: string
  items: PreviewLine[]
  totals: { label: string; amount: number | string; strong?: boolean }[]
  notes?: string | null
  footnote?: string
}

defineProps<{ document: SalesDocument | null; testid: string; printTestid: string }>()
const emit = defineEmits<{ (e: 'close'): void }>()
const money = useBrandingStore().formatMoney

function print() {
  window.print()
}
</script>
