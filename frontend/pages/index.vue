<template>
  <div class="space-y-6">
    <!-- Page Header -->
    <BasePageHeader
      title="Executive Overview"
      subtitle="Real-time multi-branch retail & enterprise operational metrics"
    >
      <template #actions>
        <BaseButton
          v-if="can('reports:analytics:view')"
          variant="outline"
          size="sm"
          icon="ri-download-2-line"
          @click="exportMetrics"
        >
          Export Summary
        </BaseButton>
        <NuxtLink v-if="can('pos:cart:view')" to="/pos">
          <BaseButton
            variant="filled"
            size="sm"
            icon="ri-shopping-cart-2-line"
          >
            Launch POS Cashier
          </BaseButton>
        </NuxtLink>
      </template>
    </BasePageHeader>

    <!-- KPI Metric Cards Grid -->
    <div class="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-4">
      <BaseCard
        v-for="kpi in kpis"
        :key="kpi.label"
        class="transition-all hover:border-neutral-300 dark:hover:border-neutral-700"
        padding="true"
      >
        <div class="flex items-center justify-between">
          <span class="text-xs font-medium text-neutral-500 dark:text-neutral-400">
            {{ kpi.label }}
          </span>
          <div :class="['w-8 h-8 rounded-lg flex items-center justify-center', kpi.iconBg]">
            <i :class="[kpi.icon, kpi.iconColor, 'text-base']" />
          </div>
        </div>

        <div class="mt-4 flex flex-col items-baseline justify-between">
          <h3 class="text-2xl font-semibold text-neutral-900 dark:text-neutral-100">
            {{ kpi.value }}
          </h3>
          <BaseBadge
            :variant="kpi.trendVariant"
            size="sm"
            :icon="kpi.trendIcon"
          >
            {{ kpi.trendText }}
          </BaseBadge>
        </div>

        <p class="mt-2 text-xs text-neutral-400 dark:text-neutral-500">
          {{ kpi.context }}
        </p>
      </BaseCard>
    </div>

    <!-- Quick Operations & Recent Register Activity -->
    <div class="grid grid-cols-1 lg:grid-cols-3 gap-6">
      <!-- Recent Sales / Transactions Table (Span 2) -->
      <BaseCard
        title="Live Branch Transactions"
        subtitle="Recent point-of-sale checkouts and commercial sales orders"
        class="lg:col-span-2"
        :padded="false"
      >
        <template #actions>
          <NuxtLink
            to="/sales"
            class="text-xs font-medium text-primary hover:underline flex items-center gap-2"
          >
            <span>View All</span>
            <i class="ri-arrow-right-line" />
          </NuxtLink>
        </template>

        <div class="overflow-x-auto">
          <table class="w-full text-left text-xs">
            <thead class="bg-neutral-50 dark:bg-neutral-800/60 border-b border-neutral-200 dark:border-neutral-800 text-neutral-500 uppercase tracking-wider">
              <tr>
                <th class="py-4 px-6 font-medium">Txn #</th>
                <th class="py-4 px-6 font-medium">Customer / Guest</th>
                <th class="py-4 px-6 font-medium">Channel</th>
                <th class="py-4 px-6 font-medium text-right">Amount</th>
                <th class="py-4 px-6 font-medium">Status</th>
                <th class="py-4 px-6 font-medium text-right">Actions</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-neutral-200 dark:divide-neutral-800">
              <tr
                v-for="tx in recentTransactions"
                :key="tx.id"
                class="hover:bg-neutral-50 dark:hover:bg-neutral-800/30 transition-colors"
              >
                <td class="py-4 px-6 font-medium text-neutral-900 dark:text-neutral-100">
                  {{ tx.number }}
                </td>
                <td class="py-4 px-6 text-neutral-700 dark:text-neutral-300">
                  {{ tx.customer }}
                </td>
                <td class="py-4 px-6">
                  <span class="inline-flex items-center gap-2 text-neutral-600 dark:text-neutral-400">
                    <i :class="tx.channelIcon" class="text-xs" />
                    <span>{{ tx.channel }}</span>
                  </span>
                </td>
                <td class="py-4 px-6 font-medium text-right text-neutral-900 dark:text-neutral-100">
                  {{ tx.amount }}
                </td>
                <td class="py-4 px-6">
                  <BaseBadge :variant="tx.statusVariant" size="sm">
                    {{ tx.status }}
                  </BaseBadge>
                </td>
                <td class="py-4 px-6 text-right">
                  <BaseTableActions
                    :show-view="true"
                    :show-edit="false"
                    :show-print="true"
                    :show-delete="true"
                    :extra-actions="txActions"
                    @view="handleViewTx(tx)"
                    @print="handlePrintReceipt(tx)"
                    @delete="handleVoidTx(tx)"
                  />
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </BaseCard>

      <!-- Quick Shortcuts & System Status (Span 1) -->
      <div class="space-y-6">
        <!-- Quick Action Links -->
        <BaseCard title="Quick Actions" subtitle="Frequently used branch workflows">
          <div class="space-y-2">
            <NuxtLink
              v-for="action in quickActions"
              :key="action.title"
              :to="action.to"
              class="flex items-center justify-between p-4 rounded-lg border border-neutral-200 dark:border-neutral-800 hover:border-primary/40 hover:bg-neutral-50 dark:hover:bg-neutral-800/40 transition-colors group"
            >
              <div class="flex items-center gap-4">
                <div class="w-8 h-8 rounded-md bg-neutral-100 dark:bg-neutral-800 flex items-center justify-center text-neutral-600 dark:text-neutral-300 group-hover:bg-primary-tint group-hover:text-primary transition-colors">
                  <i :class="[action.icon, 'text-base']" />
                </div>
                <div>
                  <h4 class="text-xs font-semibold text-neutral-900 dark:text-neutral-100 group-hover:text-primary transition-colors">
                    {{ action.title }}
                  </h4>
                  <p class="text-xs text-neutral-400 dark:text-neutral-500">
                    {{ action.description }}
                  </p>
                </div>
              </div>
              <i class="ri-arrow-right-s-line text-neutral-400 group-hover:translate-x-1 group-hover:text-primary transition-all" />
            </NuxtLink>
          </div>
        </BaseCard>

        <!-- Hardware & Register Status -->
        <BaseCard title="Peripheral & Cloud Status">
          <div class="space-y-4">
            <div
              v-for="peripheral in peripherals"
              :key="peripheral.name"
              class="flex items-center justify-between text-xs"
            >
              <div class="flex items-center gap-2">
                <i :class="[peripheral.icon, 'text-base text-neutral-400']" />
                <span class="font-normal text-neutral-700 dark:text-neutral-300">
                  {{ peripheral.name }}
                </span>
              </div>
              <BaseBadge :variant="peripheral.statusVariant" size="sm" dot>
                {{ peripheral.status }}
              </BaseBadge>
            </div>
          </div>
        </BaseCard>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, onMounted } from 'vue'
import BasePageHeader from '~/components/common/BasePageHeader.vue'
import BaseButton from '~/components/common/BaseButton.vue'
import BaseCard from '~/components/common/BaseCard.vue'
import BaseBadge from '~/components/common/BaseBadge.vue'
import BaseTableActions from '~/components/common/BaseTableActions.vue'
import type { DropdownItem } from '~/components/common/BaseDropdown.vue'
import { usePermissions } from '~/composables/usePermissions'

const api = useApi()
const { can } = usePermissions()

interface KPI {
  label: string
  value: string
  trendText: string
  trendVariant: 'success' | 'warning' | 'danger' | 'neutral' | 'primary'
  trendIcon: string
  context: string
  icon: string
  iconBg: string
  iconColor: string
}

const kpis = ref<KPI[]>([
  {
    label: "Today's Gross Sales",
    value: '$14,892.40',
    trendText: '+18.4%',
    trendVariant: 'success',
    trendIcon: 'ri-arrow-up-line',
    context: 'vs. $12,580 yesterday',
    icon: 'ri-money-dollar-circle-line',
    iconBg: 'bg-emerald-50 dark:bg-emerald-950/40',
    iconColor: 'text-emerald-600 dark:text-emerald-400',
  },
  {
    label: 'POS Register Orders',
    value: '184 Checkouts',
    trendText: '+12%',
    trendVariant: 'success',
    trendIcon: 'ri-arrow-up-line',
    context: 'Avg basket: $80.93',
    icon: 'ri-shopping-bag-3-line',
    iconBg: 'bg-primary-tint dark:bg-primary/20',
    iconColor: 'text-primary dark:text-neutral-100',
  },
  {
    label: 'Low Stock Alerts',
    value: '6 Items',
    trendText: 'Reorder Soon',
    trendVariant: 'warning',
    trendIcon: 'ri-alert-line',
    context: 'Below minimum reorder point',
    icon: 'ri-box-3-line',
    iconBg: 'bg-amber-50 dark:bg-amber-950/40',
    iconColor: 'text-amber-600 dark:text-amber-400',
  },
  {
    label: 'Unreconciled Invoices',
    value: '3 Pending',
    trendText: '$4,120.00',
    trendVariant: 'neutral',
    trendIcon: 'ri-time-line',
    context: 'Due within 7 days',
    icon: 'ri-file-text-line',
    iconBg: 'bg-neutral-100 dark:bg-neutral-800',
    iconColor: 'text-neutral-600 dark:text-neutral-400',
  },
])

const recentTransactions = ref([
  {
    id: '1',
    number: 'POS-2026-0891',
    customer: 'Walk-in Guest',
    channel: 'Web POS Register 1',
    channelIcon: 'ri-computer-line',
    amount: '$142.50',
    status: 'Completed',
    statusVariant: 'success' as const,
  },
  {
    id: '2',
    number: 'INV-2026-0042',
    customer: 'Apex Logistics LLC',
    channel: 'B2B Sales Portal',
    channelIcon: 'ri-building-line',
    amount: '$3,890.00',
    status: 'Awaiting Payment',
    statusVariant: 'warning' as const,
  },
  {
    id: '3',
    number: 'POS-2026-0890',
    customer: 'Marcus Brody',
    channel: 'Web POS Register 2',
    channelIcon: 'ri-computer-line',
    amount: '$64.20',
    status: 'Completed',
    statusVariant: 'success' as const,
  },
  {
    id: '4',
    number: 'POS-2026-0889',
    customer: 'Walk-in Guest',
    channel: 'Web POS Register 1',
    channelIcon: 'ri-computer-line',
    amount: '$218.00',
    status: 'Completed',
    statusVariant: 'success' as const,
  },
])

const txActions: DropdownItem[] = [
  {
    label: 'Send WhatsApp E-Receipt',
    icon: 'ri-whatsapp-line',
    action: () => alert('Sending digital receipt via WhatsApp...'),
  },
  {
    label: 'View Journal Entry',
    icon: 'ri-booklet-line',
    action: () => navigateTo('/accounting'),
  },
  {
    label: 'Issue Credit Note',
    icon: 'ri-refund-2-line',
    action: () => navigateTo('/sales'),
  },
]

const quickActions = [
  {
    title: 'New B2B Tax Invoice',
    description: 'Commercial invoice with payment terms',
    to: '/sales?action=new',
    icon: 'ri-file-add-line',
  },
  {
    title: 'Create Purchase Order',
    description: 'Procure stock from approved vendors',
    to: '/procurement?action=new',
    icon: 'ri-truck-line',
  },
  {
    title: 'Inter-Branch Stock Transfer',
    description: 'Transfer items between warehouses',
    to: '/inventory/transfers?action=new',
    icon: 'ri-exchange-line',
  },
  {
    title: 'Platform Onboarding Wizard',
    description: 'First-time organization & hardware setup',
    to: '/onboarding',
    icon: 'ri-rocket-line',
  },
]

const peripherals = [
  {
    name: 'Thermal Receipt Printer (ESC/POS)',
    icon: 'ri-printer-line',
    status: 'Ready',
    statusVariant: 'success' as const,
  },
  {
    name: 'Hardware Barcode Wedge',
    icon: 'ri-barcode-line',
    status: 'Listening',
    statusVariant: 'success' as const,
  },
  {
    name: 'PostgreSQL 16 Multi-Tenant DB',
    icon: 'ri-database-2-line',
    status: 'Synced',
    statusVariant: 'success' as const,
  },
  {
    name: 'WhatsApp Cloud API Gateway',
    icon: 'ri-cloud-line',
    status: 'Active',
    statusVariant: 'success' as const,
  },
]

async function fetchDashboardData() {
  if (!can('reports:analytics:view')) return
  try {
    const res = await api.get<any>('/reports/dashboard')
    if (res?.success && res.data) {
      const d = res.data
      const summary = d.summary || {}
      if (summary.gross_sales !== undefined) {
        kpis.value[0].value = `$${parseFloat(summary.gross_sales).toLocaleString(undefined, { minimumFractionDigits: 2, maximumFractionDigits: 2 })}`
      }
      if (summary.transaction_count !== undefined) {
        kpis.value[1].value = `${summary.transaction_count} Checkouts`
        if (summary.average_order_value) {
          kpis.value[1].context = `Avg basket: $${parseFloat(summary.average_order_value).toFixed(2)}`
        }
      }
      if (d.low_stock_skus !== undefined) {
        kpis.value[2].value = `${d.low_stock_skus} Items`
      }
      if (d.uncollected_ar !== undefined) {
        kpis.value[3].value = `$${parseFloat(d.uncollected_ar).toLocaleString(undefined, { minimumFractionDigits: 2, maximumFractionDigits: 2 })}`
      }
    }
  } catch (err) {
    console.warn('Dashboard metrics fetch error, keeping offline fallbacks:', err)
  }
}

async function fetchRecentTransactions() {
  try {
    const [posRes, invRes] = await Promise.allSettled([
      can('pos:order:view') ? api.get<any[]>('/pos/orders') : Promise.resolve(null),
      can('invoicing:invoice:view') ? api.get<any[]>('/billing/invoices') : Promise.resolve(null),
    ])
    const list: any[] = []
    if (posRes.status === 'fulfilled' && posRes.value?.success && Array.isArray(posRes.value.data)) {
      posRes.value.data.slice(0, 4).forEach((po: any) => {
        list.push({
          id: po.id,
          number: po.order_number,
          customer: po.customer_name || 'Walk-in Guest',
          channel: 'Web POS Register',
          channelIcon: 'ri-computer-line',
          amount: `$${parseFloat(po.total_amount).toFixed(2)}`,
          status: po.status === 'completed' ? 'Completed' : po.status,
          statusVariant: po.status === 'completed' ? ('success' as const) : ('neutral' as const),
        })
      })
    }
    if (invRes.status === 'fulfilled' && invRes.value?.success && Array.isArray(invRes.value.data)) {
      invRes.value.data.slice(0, 4).forEach((inv: any) => {
        list.push({
          id: inv.id,
          number: inv.invoice_number,
          customer: inv.customer_name || 'Commercial Client',
          channel: 'B2B Sales Portal',
          channelIcon: 'ri-building-line',
          amount: `$${parseFloat(inv.total_amount).toFixed(2)}`,
          status: inv.status === 'paid' ? 'Paid' : inv.status === 'partially_paid' ? 'Partially Paid' : 'Awaiting Payment',
          statusVariant: inv.status === 'paid' ? ('success' as const) : ('warning' as const),
        })
      })
    }
    if (list.length > 0) {
      recentTransactions.value = list.slice(0, 6)
    }
  } catch (err) {
    console.warn('Recent transactions fetch error, keeping offline fallbacks:', err)
  }
}

function exportMetrics() {
  const apiBase = useRuntimeConfig().public.apiBase || '/api/v1'
  window.open(`${apiBase}/reports/export?type=sales-summary&format=csv`, '_blank')
}

function handleViewTx(tx: any) {
  if (tx.channel?.includes('POS')) {
    navigateTo('/reports')
  } else {
    navigateTo('/sales')
  }
}

function handlePrintReceipt(tx: any) {
  if (typeof window !== 'undefined') {
    window.print()
  }
}

function handleVoidTx(tx: any) {
  alert(`Void transaction request initiated for ${tx.number}`)
}

onMounted(() => {
  fetchDashboardData()
  fetchRecentTransactions()
})
</script>

