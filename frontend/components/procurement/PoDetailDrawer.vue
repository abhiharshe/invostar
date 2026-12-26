<template>
  <BaseDrawer
    :model-value="modelValue"
    :title="po ? `Purchase Order ${po.po_number}` : 'Purchase Order Detail'"
    :subtitle="po ? `${po.vendor_name || 'Vendor'} • Created ${formatDate(po.created_at)}` : ''"
    size="xl"
    @update:model-value="(v: boolean) => $emit('update:modelValue', v)"
  >
    <div v-if="loading" class="p-6 space-y-4 animate-pulse">
      <div class="h-6 bg-neutral-200 dark:bg-neutral-800 rounded-sm w-1/3" />
      <div class="h-32 bg-neutral-200 dark:bg-neutral-800 rounded-sm w-full" />
    </div>

    <div v-else-if="po" class="p-6 space-y-6 text-xs">
      <div class="grid grid-cols-2 sm:grid-cols-4 gap-4 p-4 rounded-lg bg-neutral-50 dark:bg-neutral-800/50 border border-neutral-200 dark:border-neutral-800">
        <div>
          <div class="text-neutral-500 mb-1">Status</div>
          <BaseBadge :variant="statusVariant(po.status)" size="sm">
            {{ po.status.replace('_', ' ') }}
          </BaseBadge>
        </div>
        <div>
          <div class="text-neutral-500 mb-1">Expected Delivery</div>
          <div class="font-medium text-neutral-900 dark:text-neutral-100">
            {{ formatDate(po.expected_delivery_date) }}
          </div>
        </div>
        <div>
          <div class="text-neutral-500 mb-1">Subtotal / Tax</div>
          <div class="font-mono text-neutral-900 dark:text-neutral-100">
            {{ money(po.subtotal_amount, po.currency_code) }} / {{ money(po.tax_amount, po.currency_code) }}
          </div>
        </div>
        <div>
          <div class="text-neutral-500 mb-1">Grand Total</div>
          <div class="font-mono font-semibold text-primary text-sm">
            {{ money(po.total_amount, po.currency_code) }}
          </div>
        </div>
      </div>

      <div class="border border-neutral-200 dark:border-neutral-800 rounded-lg overflow-hidden">
        <table class="w-full text-left border-collapse">
          <thead class="bg-neutral-50 dark:bg-neutral-800 text-neutral-500 font-medium">
            <tr>
              <th class="py-2 px-4">Item / SKU</th>
              <th class="py-2 px-4">UOM</th>
              <th class="py-2 px-4 text-right">Ordered</th>
              <th class="py-2 px-4 text-right">Received</th>
              <th class="py-2 px-4 text-right">Unit Cost</th>
              <th class="py-2 px-4 text-right">Line Total</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-neutral-100 dark:divide-neutral-800">
            <tr v-if="!po.items || po.items.length === 0">
              <td colspan="6" class="py-6 text-center text-neutral-400">No line items</td>
            </tr>
            <tr v-for="it in po.items" :key="it.id">
              <td class="py-2 px-4">
                <div class="font-medium text-neutral-900 dark:text-neutral-100">{{ it.product_name || it.sku }}</div>
                <div class="font-mono text-neutral-500">{{ it.sku }}</div>
              </td>
              <td class="py-2 px-4 font-mono uppercase">{{ it.uom_code || 'PCS' }}</td>
              <td class="py-2 px-4 text-right font-mono">{{ Number(it.quantity_ordered).toFixed(2) }}</td>
              <td class="py-2 px-4 text-right font-mono">
                <span :class="Number(it.quantity_received) >= Number(it.quantity_ordered) ? 'text-emerald-600 dark:text-emerald-400' : 'text-amber-600 dark:text-amber-400'">
                  {{ Number(it.quantity_received || 0).toFixed(2) }}
                </span>
              </td>
              <td class="py-2 px-4 text-right font-mono">{{ money(it.unit_cost, po.currency_code) }}</td>
              <td class="py-2 px-4 text-right font-mono font-medium text-neutral-900 dark:text-neutral-100">{{ money(it.line_total, po.currency_code) }}</td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>

    <template #footer>
      <div v-if="po" class="flex flex-wrap items-center justify-between gap-2 w-full">
        <div class="flex flex-wrap items-center gap-2">
          <BaseButton variant="secondary" size="sm" @click="$emit('print', po)">
            <i class="ri-printer-line mr-2" />
            Print / PDF
          </BaseButton>
          <BaseButton
            v-if="po.status === 'draft'"
            v-can="'procurement:po:create'"
            variant="secondary"
            size="sm"
            @click="$emit('edit', po)"
          >
            <i class="ri-edit-line mr-2" />
            Edit Draft
          </BaseButton>
          <BaseButton
            v-if="po.status === 'draft'"
            v-can="'procurement:po:approve'"
            variant="primary"
            size="sm"
            :loading="updatingStatus"
            @click="$emit('status', po, 'approved')"
          >
            <i class="ri-check-double-line mr-2" />
            Approve PO
          </BaseButton>
          <BaseButton
            v-if="po.status === 'approved' || po.status === 'partially_received'"
            v-can="'procurement:grn:create'"
            variant="primary"
            size="sm"
            @click="$emit('receive', po)"
          >
            <i class="ri-inbox-archive-line mr-2" />
            Receive GRN
          </BaseButton>
          <BaseButton
            v-if="(po.status === 'draft' || po.status === 'approved') && !hasReceipts"
            v-can="'procurement:po:approve'"
            variant="danger"
            size="sm"
            :loading="updatingStatus"
            @click="$emit('status', po, 'cancelled')"
          >
            <i class="ri-close-circle-line mr-2" />
            Cancel PO
          </BaseButton>
          <BaseButton
            v-if="po.status === 'cancelled'"
            v-can="'procurement:po:approve'"
            variant="secondary"
            size="sm"
            :loading="updatingStatus"
            @click="$emit('status', po, 'draft')"
          >
            <i class="ri-restart-line mr-2" />
            Reopen Draft
          </BaseButton>
        </div>

        <BaseButton variant="outline" size="sm" @click="$emit('update:modelValue', false)">
          Close
        </BaseButton>
      </div>
    </template>
  </BaseDrawer>
</template>

<script setup lang="ts">
import { useBrandingStore } from '~/stores/branding'
import { computed } from 'vue'

export interface PODetailItem {
  id: string
  variant_id: string
  sku: string
  product_name: string
  uom_id?: string
  uom_code: string
  uom_conversion_factor?: string
  quantity_ordered: string
  quantity_received: string
  unit_cost: string
  line_total: string
}

export interface PODetail {
  id: string
  vendor_id?: string
  vendor_name?: string
  warehouse_id?: string
  po_number: string
  currency_code?: string
  expected_delivery_date?: string
  subtotal_amount?: string
  tax_amount?: string
  total_amount: string
  status: string
  created_at?: string
  items?: PODetailItem[]
}

const props = defineProps<{
  modelValue: boolean
  po: PODetail | null
  loading?: boolean
  updatingStatus?: boolean
}>()

defineEmits<{
  (e: 'update:modelValue', v: boolean): void
  (e: 'edit' | 'print' | 'receive', po: PODetail): void
  (e: 'status', po: PODetail, status: 'draft' | 'approved' | 'cancelled'): void
}>()

const hasReceipts = computed(() =>
  (props.po?.items || []).some(it => Number(it.quantity_received || 0) > 0),
)

const money = useBrandingStore().formatMoney

function formatDate(d?: string) {
  if (!d) return '-'
  return new Date(d).toLocaleDateString([], { year: 'numeric', month: 'short', day: 'numeric' })
}

function statusVariant(status: string) {
  if (status === 'received') return 'success'
  if (status === 'approved' || status === 'partially_received') return 'primary'
  if (status === 'cancelled') return 'danger'
  return 'neutral'
}
</script>
