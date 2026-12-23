<template>
  <div
    v-if="modelValue && po"
    class="fixed inset-0 z-50 flex items-center justify-center bg-neutral-900/60 backdrop-blur-xs p-4"
  >
    <div class="w-full max-w-2xl rounded-xl bg-white dark:bg-neutral-900 border border-neutral-200 dark:border-neutral-800 shadow-2xl overflow-hidden flex flex-col">
      <div class="px-4 py-2 bg-neutral-800 text-white flex items-center justify-between text-xs font-medium">
        <span>Purchase Order Preview (A4 / Letter)</span>
        <button type="button" @click="$emit('update:modelValue', false)">
          <i class="ri-close-line text-base" />
        </button>
      </div>

      <div id="po-print" class="p-8 overflow-y-auto max-h-[75vh] space-y-6 text-neutral-800 dark:text-neutral-200 bg-white dark:bg-neutral-950">
        <div
          v-if="po.status === 'cancelled'"
          class="p-4 rounded-lg border-2 border-status-danger text-center text-base font-semibold uppercase tracking-widest text-status-danger"
        >
          Cancelled
        </div>

        <div class="p-6 rounded-lg bg-primary text-white flex items-start justify-between">
          <div>
            <div class="text-xl font-semibold font-heading tracking-wider">PURCHASE ORDER</div>
            <div class="text-xs text-white/80 mt-2">Authorized Vendor Supply Order</div>
          </div>
          <div class="text-right">
            <div class="text-lg font-semibold font-mono">{{ po.po_number }}</div>
            <div class="text-xs text-white/80 uppercase mt-2">Status: {{ po.status.replace('_', ' ') }}</div>
          </div>
        </div>

        <div class="grid grid-cols-2 gap-6 text-xs">
          <div>
            <div class="font-semibold text-neutral-400 uppercase tracking-wider mb-1">Supplier / Vendor</div>
            <div class="text-sm font-semibold text-neutral-900 dark:text-neutral-100">{{ po.vendor_name || 'Vendor' }}</div>
          </div>
          <div class="text-right space-y-1">
            <div><span class="text-neutral-500">Order Date:</span> <span class="font-medium">{{ formatDate(po.created_at) }}</span></div>
            <div><span class="text-neutral-500">Expected Delivery:</span> <span class="font-medium">{{ formatDate(po.expected_delivery_date) }}</span></div>
          </div>
        </div>

        <table class="w-full text-left border-collapse text-xs">
          <thead>
            <tr class="border-y border-neutral-200 dark:border-neutral-800 text-neutral-500 uppercase">
              <th class="py-2 pr-4">Item / SKU</th>
              <th class="py-2 px-2">UOM</th>
              <th class="py-2 px-2 text-right">Qty</th>
              <th class="py-2 px-2 text-right">Unit Cost</th>
              <th class="py-2 pl-2 text-right">Line Total</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-neutral-100 dark:divide-neutral-800">
            <tr v-for="it in po.items || []" :key="it.id">
              <td class="py-2 pr-4">
                <div class="font-medium text-neutral-900 dark:text-neutral-100">{{ it.product_name || it.sku }}</div>
                <div class="font-mono text-neutral-500">{{ it.sku }}</div>
              </td>
              <td class="py-2 px-2 font-mono uppercase">{{ it.uom_code || 'PCS' }}</td>
              <td class="py-2 px-2 text-right font-mono">{{ Number(it.quantity_ordered).toFixed(2) }}</td>
              <td class="py-2 px-2 text-right font-mono">${{ money(it.unit_cost) }}</td>
              <td class="py-2 pl-2 text-right font-mono font-medium">${{ money(it.line_total) }}</td>
            </tr>
          </tbody>
        </table>

        <div class="flex justify-end">
          <div class="w-64 space-y-2 text-xs font-mono">
            <div class="flex justify-between text-neutral-500">
              <span>Subtotal:</span><span>${{ money(po.subtotal_amount) }}</span>
            </div>
            <div class="flex justify-between text-neutral-500">
              <span>Estimated Tax:</span><span>${{ money(po.tax_amount) }}</span>
            </div>
            <div class="border-t border-neutral-200 dark:border-neutral-800 pt-2 flex justify-between text-sm font-semibold text-neutral-900 dark:text-neutral-100">
              <span>Total:</span><span class="text-primary">${{ money(po.total_amount) }}</span>
            </div>
          </div>
        </div>
      </div>

      <div class="p-4 bg-white dark:bg-neutral-900 border-t border-neutral-200 dark:border-neutral-800 flex items-center justify-between">
        <button
          type="button"
          class="px-4 py-2 rounded-md border border-neutral-300 dark:border-neutral-700 text-xs font-medium hover:bg-neutral-100 dark:hover:bg-neutral-800 transition-colors"
          @click="printDoc"
        >
          <i class="ri-printer-line mr-2" />
          Print Purchase Order
        </button>
        <button
          type="button"
          class="px-4 py-2 rounded-md bg-neutral-800 dark:bg-neutral-700 text-white text-xs font-medium transition-colors"
          @click="$emit('update:modelValue', false)"
        >
          Close
        </button>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import type { PODetail } from './PoDetailDrawer.vue'

defineProps<{
  modelValue: boolean
  po: PODetail | null
}>()

defineEmits<{
  (e: 'update:modelValue', v: boolean): void
}>()

function money(val?: string | number) {
  return Number(val || 0).toFixed(2)
}

function formatDate(d?: string) {
  if (!d) return '-'
  return new Date(d).toLocaleDateString([], { year: 'numeric', month: 'short', day: 'numeric' })
}

function printDoc() {
  if (typeof window !== 'undefined') window.print()
}
</script>

<style>
@media print {
  body:has(#po-print) * { visibility: hidden; }
  #po-print, #po-print * { visibility: visible; }
  #po-print { position: absolute; inset: 0; max-height: none; overflow: visible; }
}
</style>
